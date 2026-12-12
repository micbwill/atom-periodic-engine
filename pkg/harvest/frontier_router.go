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
		ID      string `xml:"id"`
		Title   string `xml:"title"`
		Summary string `xml:"summary"`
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
	SeenIDs        map[string]bool `json:"seen_ids"`
	TotalAtoms     int             `json:"total_atoms"`
}

func LoadFrontierCursor(path string) *FrontierCursor {
	cur := &FrontierCursor{CategoryOffset: map[string]int{}, SeenIDs: map[string]bool{}}
	if raw, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(raw, cur)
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
	CrossRoutedRepos, SamplePaperTitles                              []string
	TotalAtomsSealed, CumulativeAtoms                                int
	ElapsedSec                                                       float64
	HeadSeq                                                          uint64
	HeadCRC32C                                                       string
}

var codeLinkRegex = regexp.MustCompile(`https?://github\.com/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+`)

func RunFrontierRouter(eng *wal.AtomEngine, chain *lineage.SingleLineageChain, ep FrontierEndpoints, cursorPath string, categories []string, pagesPerCat int, politeDelay time.Duration) FrontierReport {
	t0 := time.Now()
	if ep.ArxivBase == "" {
		ep = DefaultFrontierEndpoints()
	}
	if len(categories) == 0 {
		categories = []string{"quant-ph", "cs.OS", "cs.DB", "cs.DC", "cs.CR", "cs.HC"}
	}
	if pagesPerCat <= 0 {
		pagesPerCat = 1
	}
	cur := LoadFrontierCursor(cursorPath)
	cur.RunCount++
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
		req.Header.Set("User-Agent", "EpiSysDB-FrontierRouter/63.1 (+https://github.com)")
		resp, err := client.Do(req)
		if err != nil {
			return nil, 0
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
		return b, resp.StatusCode
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for _, cat := range categories {
			for p := 0; p < pagesPerCat; p++ {
				start := cur.CategoryOffset[cat]
				u := fmt.Sprintf("%s/api/query?search_query=%s&start=%d&max_results=15&sortBy=submittedDate&sortOrder=descending",
					strings.TrimRight(ep.ArxivBase, "/"), url.QueryEscape("cat:"+cat), start)
				fmt.Printf("  [arXiv Run #%d] %s offset=%d..%d\n", cur.RunCount, cat, start, start+14)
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
							for _, r := range codeLinkRegex.FindAllString(e.Summary, -1) {
								repoSet[strings.TrimRight(r, ".,);]")] = true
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
	for i := 0; i < len(newRepos) && i < 10; i++ {
		swhURL := fmt.Sprintf("%s/api/1/origin/%s/get/", strings.TrimRight(ep.SWHBase, "/"), newRepos[i])
		if body, st := fetch(swhURL); st == 200 && len(body) > 0 {
			seal(swhURL, body)
		}
	}

	cur.Save(cursorPath)
	seq, crc := chain.Head()
	return FrontierReport{
		RunNumber: cur.RunCount, NewArxivPapers: newPapers, SkippedDuplicates: skippedDups,
		APIEndpointsSealed: endpointsSealed, CrossRoutedRepos: newRepos, TotalAtomsSealed: runAtoms,
		CumulativeAtoms: cur.TotalAtoms, ElapsedSec: time.Since(t0).Seconds(),
		HeadSeq: seq, HeadCRC32C: fmt.Sprintf("0x%08X", crc), SamplePaperTitles: sampleTitles,
	}
}
