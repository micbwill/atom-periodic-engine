package harvest

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"atom-periodic-engine/pkg/lineage"
	"atom-periodic-engine/pkg/wal"
)

const SpeciesFrontierArtifact = 0xAF30

type ArxivFeed struct {
	Entries []struct {
		ID         string `xml:"id"`
		Title      string `xml:"title"`
		Summary    string `xml:"summary"`
		Categories []struct {
			Term string `xml:"term,attr"`
		} `xml:"category"`
	} `xml:"entry"`
}

type FrontierEndpoints struct {
	ArxivBase, OpenAlexBase, CrossrefBase, SWHBase, GitHubAPIBase string
}

func DefaultFrontierEndpoints() FrontierEndpoints {
	return FrontierEndpoints{
		ArxivBase: "http://arxiv.org", OpenAlexBase: "https://openalex.org",
		CrossrefBase: "https://crossref.org", SWHBase: "https://softwareheritage.org",
		GitHubAPIBase: "https://github.com",
	}
}

type FrontierCursor struct {
	RunCount       int             `json:"run_count"`
	CategoryOffset map[string]int  `json:"category_offset"`
	Categories     []string        `json:"categories"`
	BranchQueue    []string        `json:"branch_queue"`
	SeenIDs        map[string]bool `json:"seen_ids"`
	TotalAtoms     int             `json:"total_atoms"`
}

func LoadFrontierCursor(path string) *FrontierCursor {
	cur := &FrontierCursor{
		CategoryOffset: map[string]int{},
		Categories:     []string{"quant-ph", "cs.OS", "cs.DB", "cs.DC", "cs.CR", "cs.HC"},
		SeenIDs:        map[string]bool{},
	}
	if raw, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(raw, cur)
		if cur.CategoryOffset == nil {
			cur.CategoryOffset = map[string]int{}
		}
		if cur.SeenIDs == nil {
			cur.SeenIDs = map[string]bool{}
		}
		if len(cur.Categories) == 0 {
			cur.Categories = []string{"quant-ph", "cs.OS", "cs.DB", "cs.DC", "cs.CR", "cs.HC"}
		}
	}
	return cur
}

func (c *FrontierCursor) Save(path string) {
	if path != "" {
		if raw, err := json.MarshalIndent(c, "", "  "); err == nil {
			_ = os.WriteFile(path, raw, 0644)
		}
	}
}

type FrontierReport struct {
	RunNumber, NewArxivPapers, SkippedDuplicates, APIEndpointsSealed int
	DiscoveredCategories, CrossRoutedRepos, SamplePaperTitles        []string
	TotalAtomsSealed, CumulativeAtoms, QueueDepth                    int
	ElapsedSec                                                       float64
	HeadSeq                                                          uint64
	HeadCRC32C                                                       string
}

var (
	codeLinkRegex = regexp.MustCompile(`https?://github\.com/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+`)
	arxivIDRegex  = regexp.MustCompile(`arXiv:(\d{4}\.\d{4,5})`)
)

func containsStr(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

func RunFrontierRouter(eng *wal.AtomEngine, chain *lineage.SingleLineageChain, ep FrontierEndpoints, cursorPath string, categories []string, pagesPerCat int, politeDelay time.Duration) FrontierReport {
	t0 := time.Now()
	if ep.ArxivBase == "" {
		ep = DefaultFrontierEndpoints()
	}
	if pagesPerCat <= 0 {
		pagesPerCat = 1
	}
	cur := LoadFrontierCursor(cursorPath)
	cur.RunCount++
	for _, c := range categories {
		if !containsStr(cur.Categories, c) {
			cur.Categories = append(cur.Categories, c)
		}
	}

	client := &http.Client{Timeout: 8 * time.Second}
	var mu sync.Mutex
	repoSet := map[string]bool{}
	var sampleTitles []string
	newPapers, skippedDups, endpointsSealed, runAtoms := 0, 0, 0, 0

	seal := func(src string, body []byte) {
		if atoms, err := chain.AtomizeAndCommit(eng, SpeciesFrontierArtifact, append([]byte(src+"|"), body...)); err == nil && len(body) > 0 {
			mu.Lock()
			endpointsSealed++
			runAtoms += len(atoms)
			cur.TotalAtoms += len(atoms)
			mu.Unlock()
		}
	}
	fetch := func(target string) ([]byte, int) {
		req, err := http.NewRequest("GET", target, nil)
		if err != nil {
			return nil, 0
		}
		req.Header.Set("User-Agent", "EpiSysDB-RecursiveFrontier/64.0")
		resp, err := client.Do(req)
		if err != nil {
			return nil, 0
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
		return b, resp.StatusCode
	}

	activeCats := cur.Categories
	if len(activeCats) > 8 {
		off := ((cur.RunCount - 1) * 4) % len(activeCats)
		rot := append(append([]string{}, activeCats[off:]...), activeCats[:off]...)
		activeCats = rot[:8]
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for _, cat := range activeCats {
			for p := 0; p < pagesPerCat; p++ {
				start := cur.CategoryOffset[cat]
				u := fmt.Sprintf("%s/api/query?search_query=%s&start=%d&max_results=15&sortBy=submittedDate&sortOrder=descending",
					strings.TrimRight(ep.ArxivBase, "/"), url.QueryEscape("cat:"+cat), start)
				fmt.Printf("  [Branch Run #%d] %s offset=%d..%d (Cats=%d | Queue=%d)\n", cur.RunCount, cat, start, start+14, len(cur.Categories), len(cur.BranchQueue))
				if body, st := fetch(u); st == 200 && len(body) > 0 {
					seal(u, body)
					var feed ArxivFeed
					if xml.Unmarshal(body, &feed) == nil {
						mu.Lock()
						for _, e := range feed.Entries {
							if cur.SeenIDs[e.ID] {
								skippedDups++
								continue
							}
							cur.SeenIDs[e.ID] = true
							newPapers++
							if t := strings.Join(strings.Fields(e.Title), " "); t != "" && len(sampleTitles) < 15 {
								sampleTitles = append(sampleTitles, fmt.Sprintf("[%s] %s", cat, t))
							}
							for _, cTag := range e.Categories {
								term := strings.TrimSpace(cTag.Term)
								if term != "" && !strings.Contains(term, " ") && !containsStr(cur.Categories, term) && len(cur.Categories) < 64 {
									cur.Categories = append(cur.Categories, term)
								}
							}
							for _, r := range codeLinkRegex.FindAllString(e.Summary, -1) {
								repoSet[strings.TrimRight(r, ".,);]")] = true
							}
							for _, m := range arxivIDRegex.FindAllStringSubmatch(e.Summary, 3) {
								citeURL := fmt.Sprintf("%s/api/query?id_list=%s", strings.TrimRight(ep.ArxivBase, "/"), m[1])
								if !cur.SeenIDs["q:"+citeURL] && len(cur.BranchQueue) < 250 {
									cur.SeenIDs["q:"+citeURL] = true
									cur.BranchQueue = append(cur.BranchQueue, citeURL)
								}
							}
						}
						cur.CategoryOffset[cat] = start + len(feed.Entries)
						mu.Unlock()
					}
				}
				if politeDelay > 0 {
					time.Sleep(politeDelay)
				}
			}
		}
	}()

	pg := cur.RunCount
	urls := []string{
		fmt.Sprintf("%s/works?search=%s&per-page=10&page=%d", strings.TrimRight(ep.OpenAlexBase, "/"), url.QueryEscape("quantum annealing"), pg),
		fmt.Sprintf("%s/works?search=%s&per-page=10&page=%d", strings.TrimRight(ep.OpenAlexBase, "/"), url.QueryEscape("io_uring storage"), pg),
		fmt.Sprintf("%s/works?query=%s&rows=10&offset=%d", strings.TrimRight(ep.CrossrefBase, "/"), url.QueryEscape("bi-temporal database"), (pg-1)*10),
		fmt.Sprintf("%s/search/repositories?q=%s&per_page=10&page=%d", strings.TrimRight(ep.GitHubAPIBase, "/"), url.QueryEscape("io_uring"), pg),
		fmt.Sprintf("%s/search/repositories?q=%s&per_page=10&page=%d", strings.TrimRight(ep.GitHubAPIBase, "/"), url.QueryEscape("quantum-annealing"), pg),
		strings.TrimRight(ep.SWHBase, "/") + "/api/1/stat/counters/",
	}
	drain := len(cur.BranchQueue)
	if drain > 8 {
		drain = 8
	}
	if drain > 0 {
		urls = append(urls, cur.BranchQueue[:drain]...)
		cur.BranchQueue = cur.BranchQueue[drain:]
	}
	for _, u := range urls {
		wg.Add(1)
		go func(target string) {
			defer wg.Done()
			if body, st := fetch(target); st == 200 && len(body) > 0 {
				seal(target, body)
				mu.Lock()
				for _, r := range codeLinkRegex.FindAllString(string(body), -1) {
					repoSet[strings.TrimRight(r, ".,);]\"'")] = true
				}
				mu.Unlock()
			}
		}(u)
	}
	wg.Wait()

	var newRepos []string
	for r := range repoSet {
		if !cur.SeenIDs["repo:"+r] {
			cur.SeenIDs["repo:"+r] = true
			newRepos = append(newRepos, r)
		}
	}
	sort.Strings(newRepos)
	for i := 0; i < len(newRepos) && i < 12; i++ {
		repoURL := newRepos[i]
		ownerRepo := strings.TrimPrefix(strings.TrimPrefix(repoURL, "https://github.com"), "http://github.com")
		ghMeta := fmt.Sprintf("%s/repos/%s", strings.TrimRight(ep.GitHubAPIBase, "/"), ownerRepo)
		if body, st := fetch(ghMeta); st == 200 && len(body) > 0 {
			seal(ghMeta, body)
			for _, sub := range codeLinkRegex.FindAllString(string(body), 5) {
				sub = strings.TrimRight(sub, ".,);]\"'")
				if !cur.SeenIDs["repo:"+sub] && len(cur.BranchQueue) < 250 {
					cur.BranchQueue = append(cur.BranchQueue, fmt.Sprintf("%s/api/1/origin/%s/get/", strings.TrimRight(ep.SWHBase, "/"), sub))
				}
			}
		}
		swhURL := fmt.Sprintf("%s/api/1/origin/%s/get/", strings.TrimRight(ep.SWHBase, "/"), repoURL)
		if body, st := fetch(swhURL); st == 200 && len(body) > 0 {
			seal(swhURL, body)
		}
	}

	cur.Save(cursorPath)
	seq, crc := chain.Head()
	return FrontierReport{
		RunNumber: cur.RunCount, NewArxivPapers: newPapers, SkippedDuplicates: skippedDups,
		APIEndpointsSealed: endpointsSealed, DiscoveredCategories: cur.Categories,
		CrossRoutedRepos: newRepos, TotalAtomsSealed: runAtoms, CumulativeAtoms: cur.TotalAtoms,
		QueueDepth: len(cur.BranchQueue), ElapsedSec: time.Since(t0).Seconds(),
		HeadSeq: seq, HeadCRC32C: fmt.Sprintf("0x%08X", crc), SamplePaperTitles: sampleTitles,
	}
}
