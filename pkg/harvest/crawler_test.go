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
