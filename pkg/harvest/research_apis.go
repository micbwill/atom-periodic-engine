package harvest

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"atom-periodic-engine/pkg/lineage"
	"atom-periodic-engine/pkg/wal"
)

const DefaultSWHBaseURL = "https://softwareheritage.org"

// TriggerSoftwareHeritageSave sends a POST request to Software Heritage's
// "Save Code Now" API (/api/1/origin/save/git/url/<repo>/) and seals the
// cryptographic archival receipt into EpiSysDB's SingleLineageChain.
func TriggerSoftwareHeritageSave(eng *wal.AtomEngine, chain *lineage.SingleLineageChain, swhBaseURL, gitRepoURL string) (CrawlReport, error) {
	if swhBaseURL == "" {
		swhBaseURL = DefaultSWHBaseURL
	}
	endpoint := fmt.Sprintf("%s/api/1/origin/save/git/url/%s/", strings.TrimRight(swhBaseURL, "/"), gitRepoURL)

	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequest("POST", endpoint, nil)
	if err != nil {
		return CrawlReport{}, err
	}
	req.Header.Set("User-Agent", "EpiSysDB-SoftwareHeritage-Archiver/60.0 (+https://github.com)")
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return CrawlReport{}, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if err != nil {
		return CrawlReport{}, err
	}

	sum := sha256.Sum256(body)
	framed := append([]byte(endpoint+"|"), body...)
	atoms, err := chain.AtomizeAndCommit(eng, SpeciesExternalCrawlAtom, framed)
	if err != nil {
		return CrawlReport{}, err
	}

	seq, crc := chain.Head()
	return CrawlReport{
		PagesCrawled: 1,
		TotalAtoms:   len(atoms),
		HeadSeq:      seq,
		HeadCRC32C:   fmt.Sprintf("0x%08X", crc),
		Records: []CrawledRecord{
			{
				URL:           endpoint,
				StatusCode:    resp.StatusCode,
				ContentType:   resp.Header.Get("Content-Type"),
				BytesRead:     len(body),
				AtomizedCount: len(atoms),
				SHA256:        hex.EncodeToString(sum[:]),
			},
		},
	}, nil
}

// HarvestSoftwareHeritage queries Software Heritage's archive counters and origin
// search API across multiple technical keywords, sealing every retrieved JSON payload
// into EpiSysDB's SingleLineageChain.
func HarvestSoftwareHeritage(eng *wal.AtomEngine, chain *lineage.SingleLineageChain, swhBaseURL string, queries []string) (CrawlReport, error) {
	if swhBaseURL == "" {
		swhBaseURL = DefaultSWHBaseURL
	}
	base := strings.TrimRight(swhBaseURL, "/")
	seeds := []string{base + "/api/1/stat/counters/"}
	for _, q := range queries {
		if strings.TrimSpace(q) != "" {
			seeds = append(seeds, fmt.Sprintf("%s/api/1/origin/search/%s/?limit=5", base, url.PathEscape(q)))
		}
	}
	return CrawlAndSeal(eng, chain, CrawlConfig{
		SeedURLs:     seeds,
		MaxPages:     len(seeds),
		SameHostOnly: true,
		BotAgent:     "EpiSysDB-SoftwareHeritage-Harvester/60.0 (+https://github.com)",
	})
}

// HarvestOpenAlexAndArxiv queries OpenAlex and arXiv research APIs for a given
// technical topic and seals every retrieved paper record into EpiSysDB.
func HarvestOpenAlexAndArxiv(eng *wal.AtomEngine, chain *lineage.SingleLineageChain, openAlexBase, arxivBase, query string) (CrawlReport, error) {
	if openAlexBase == "" {
		openAlexBase = "https://openalex.org"
	}
	if arxivBase == "" {
		arxivBase = "http://arxiv.org"
	}
	q := url.QueryEscape(query)
	seeds := []string{
		fmt.Sprintf("%s/works?search=%s&per-page=5", strings.TrimRight(openAlexBase, "/"), q),
		fmt.Sprintf("%s/api/query?search_query=all:%s&max_results=5", strings.TrimRight(arxivBase, "/"), q),
	}
	return CrawlAndSeal(eng, chain, CrawlConfig{
		SeedURLs:     seeds,
		MaxPages:     2,
		SameHostOnly: false,
		BotAgent:     "EpiSysDB-ResearchHarvester/60.0",
	})
}
