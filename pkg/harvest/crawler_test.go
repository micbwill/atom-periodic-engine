package harvest_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"atom-periodic-engine/pkg/harvest"
	"atom-periodic-engine/pkg/lineage"
)

func TestExternalAPICrawlerAndLineageSealing(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><body><h1>EpiSysDB Seed</h1><a href="/api/v1/telemetry">API</a></body></html>`))
	})
	mux.HandleFunc("/api/v1/telemetry", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"corridor":"haida-gwaii-sandspit","throughput_mops":53.13,"status":"nominal"}`))
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	chain := lineage.NewSingleLineageChain([]byte("CRAWLER-TEST-GENESIS"), 0x1111, 0x2222)
	rep, err := harvest.CrawlAndSeal(nil, chain, harvest.CrawlConfig{
		SeedURLs:     []string{srv.URL + "/"},
		MaxPages:     5,
		SameHostOnly: true,
	})
	if err != nil || rep.PagesCrawled != 2 || rep.TotalAtoms == 0 {
		t.Fatalf("expected 2 crawled endpoints sealed into Atoms, got %+v (err=%v)", rep, err)
	}
	t.Logf("External API & Crawler Pass: Crawled=%d | Atoms=%d | HeadCRC=%s",
		rep.PagesCrawled, rep.TotalAtoms, rep.HeadCRC32C)
}

func TestCrossFrontierArxivToSoftwareHeritageRouter(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/query", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/atom+xml")
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://w3.org">
  <entry>
    <id>http://arxiv.org</id>
    <title>256-Qubit Bit-Sliced PIMC</title>
    <summary>Code at https://github.com/micbwill/atom-periodic-engine/micbwill/atom-periodic-engine for testing.</summary>
  </entry>
</feed>`))
	})
	mux.HandleFunc("/works", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[{"title":"Deterministic io_uring Storage"}]}`))
	})
	mux.HandleFunc("/search/repositories", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[{"html_url":"https://github.com/micbwill/atom-periodic-engine/micbwill/atom-periodic-engine"}]}`))
	})
	mux.HandleFunc("/api/1/stat/counters/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"content":20000000000}`))
	})
	mux.HandleFunc("/api/1/origin/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"archived":true}`))
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	chain := lineage.NewSingleLineageChain([]byte("FRONTIER-TEST"), 0x1111, 0x2222)
	ep := harvest.FrontierEndpoints{
		ArxivBase: srv.URL, OpenAlexBase: srv.URL, CrossrefBase: srv.URL, SWHBase: srv.URL, GitHubAPIBase: srv.URL,
	}
	r1 := harvest.RunFrontierRouter(nil, chain, ep, "", []string{"quant-ph"}, 1, 0)
	if r1.NewArxivPapers != 1 || len(r1.CrossRoutedRepos) == 0 || r1.TotalAtomsSealed == 0 {
		t.Fatalf("unexpected frontier run 1: %+v", r1)
	}
	t.Logf("Cross-Frontier Router Pass: ArxivPapers=%d | CrossRoutedRepos=%v | Atoms=%d | HeadCRC=%s",
		r1.NewArxivPapers, r1.CrossRoutedRepos, r1.TotalAtomsSealed, r1.HeadCRC32C)
}
