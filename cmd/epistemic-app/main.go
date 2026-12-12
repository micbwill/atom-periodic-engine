package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"sync"

	"atom-periodic-engine/pkg/harvest"
	"atom-periodic-engine/pkg/lattice"
	"atom-periodic-engine/pkg/lineage"
	"atom-periodic-engine/pkg/wal"
)

var (
	runMu       sync.Mutex
	lastReport  harvest.FrontierReport
	lastLattice lattice.LatticeReport
)

func isReadOnlyRequest(r *http.Request, globalReadOnly bool) bool {
	if globalReadOnly || r.URL.Query().Get("demo") == "1" {
		return true
	}
	return r.Header.Get("X-Forwarded-For") != "" || r.Header.Get("CF-Connecting-IP") != ""
}

func main() {
	readOnly := flag.Bool("read-only", false, "Enforce read-only demo mode on all requests")
	port := flag.String("port", "7777", "Local port to bind")
	flag.Parse()

	_ = os.MkdirAll("./harvest_wal", 0755)
	eng, _ := wal.OpenAtomEngine("/tmp/app_frontier.wal", "./harvest_wal", 1<<18, 1<<20, -1)
	if eng != nil {
		defer eng.Close()
	}
	chain := lineage.NewSingleLineageChain([]byte("EPISYSDB-LOCAL-APP-GENESIS-V65"), 0x9E3779B97F4A7C15, 0xBF58476D1CE4E5B9)

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(dashboardHTML))
	})

	http.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		cur := harvest.LoadFrontierCursor("frontier_cursor.json")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"read_only":    isReadOnlyRequest(r, *readOnly),
			"cursor":       cur,
			"last_report":  lastReport,
			"last_lattice": lastLattice,
		})
	})

	http.HandleFunc("/api/trigger", func(w http.ResponseWriter, r *http.Request) {
		if isReadOnlyRequest(r, *readOnly) {
			http.Error(w, `{"error":"read-only demo mode: trigger disabled"}`, http.StatusForbidden)
			return
		}
		if !runMu.TryLock() {
			http.Error(w, `{"error":"branching harvest already in progress"}`, http.StatusConflict)
			return
		}
		defer runMu.Unlock()

		rep, err := harvest.RunBranchingHarvest(eng, chain, "frontier_cursor.json", 20)
		if err != nil {
			http.Error(w, fmt.Sprintf(`{"error":%q}`, err.Error()), http.StatusInternalServerError)
			return
		}
		lastReport = rep
		latRep, _ := lattice.DiscoverAndSynthesizeLattices(eng, chain, rep.DiscoveredCategories, rep.CrossRoutedRepos)
		lastLattice = latRep

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"harvest": rep,
			"lattice": latRep,
		})
	})

	fmt.Printf("Epistemic Foundry Control Surface listening on :%s\n", *port)
	_ = http.ListenAndServe(":"+*port, nil)
}
