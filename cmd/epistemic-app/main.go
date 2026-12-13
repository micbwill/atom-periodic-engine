package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"sync"
	"time"

	"atom-periodic-engine/pkg/crypto"
	"atom-periodic-engine/pkg/federation"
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

	_, ekBytes, _ := crypto.GenerateMLKEM768Keypair()
	lan := federation.NewLANDiscovery("m710q-east-van", ":"+*port, fmt.Sprintf("%x", ekBytes[:16]))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_ = lan.ListenBackground(ctx, "")
	_ = lan.BroadcastOnce("")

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
			"lan_peers":    lan.ActivePeers(),
		})
	})

	http.HandleFunc("/api/stream", func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")

		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			cur := harvest.LoadFrontierCursor("frontier_cursor.json")
			raw, _ := json.Marshal(map[string]any{
				"ts":        time.Now().UTC().Format(time.RFC3339),
				"run_count": cur.RunCount,
				"lan_peers": len(lan.ActivePeers()),
				"pqc_mode":  "ML-KEM-768+AVX2-PIMC",
			})
			_, _ = fmt.Fprintf(w, "data: %s\n\n", raw)
			flusher.Flush()
			select {
			case <-r.Context().Done():
				return
			case <-ticker.C:
			}
		}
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

		rep := harvest.RunFrontierRouter(eng, chain, harvest.DefaultFrontierEndpoints(), "frontier_cursor.json", nil, 1, 250*time.Millisecond)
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
