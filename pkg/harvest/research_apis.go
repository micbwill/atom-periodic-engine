package harvest

import (
	"fmt"
	"net/url"

	"atom-periodic-engine/pkg/lineage"
	"atom-periodic-engine/pkg/wal"
)

func TriggerSoftwareHeritageSave(eng *wal.AtomEngine, chain *lineage.SingleLineageChain, swhBaseURL, gitRepoURL string) (CrawlReport, error) {
	if swhBaseURL == "" {
		swhBaseURL = "https://softwareheritage.org"
	}
	endpoint := fmt.Sprintf("%s/api/1/origin/save/git/url/%s/", stringsTrimRight(swhBaseURL, "/"), gitRepoURL)
	return CrawlAndSeal(eng, chain, CrawlConfig{
		SeedURLs:     []string{endpoint},
		MaxPages:     1,
		SameHostOnly: true,
		BotAgent:     "EpiSysDB-SoftwareHeritage-Archiver/59.0",
	})
}

func HarvestOpenAlexAndArxiv(eng *wal.AtomEngine, chain *lineage.SingleLineageChain, openAlexBase, arxivBase, query string) (CrawlReport, error) {
	if openAlexBase == "" {
		openAlexBase = "https://openalex.org"
	}
	if arxivBase == "" {
		arxivBase = "http://arxiv.org"
	}
	q := url.QueryEscape(query)
	seeds := []string{
		fmt.Sprintf("%s/works?search=%s&per-page=5", stringsTrimRight(openAlexBase, "/"), q),
		fmt.Sprintf("%s/api/query?search_query=all:%s&max_results=5", stringsTrimRight(arxivBase, "/"), q),
	}
	return CrawlAndSeal(eng, chain, CrawlConfig{
		SeedURLs:     seeds,
		MaxPages:     2,
		SameHostOnly: false,
		BotAgent:     "EpiSysDB-ResearchHarvester/59.0",
	})
}

func stringsTrimRight(s, cut string) string {
	for len(s) > 0 && s[len(s)-1:] == cut {
		s = s[:len(s)-1]
	}
	return s
}
