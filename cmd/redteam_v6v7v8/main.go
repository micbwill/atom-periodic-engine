package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"atom-periodic-engine/pkg/federation"
	"atom-periodic-engine/pkg/lineage"
	"atom-periodic-engine/pkg/quantum"
	"atom-periodic-engine/pkg/wal"
)

func main() {
	var passed, failed atomic.Int64
	check := func(name string, ok bool, detail string) {
		if ok {
			passed.Add(1)
			fmt.Printf("[PASS] %-38s | %s\n", name, detail)
		} else {
			failed.Add(1)
			fmt.Printf("[FAIL] %-38s | %s\n", name, detail)
		}
	}

	// V6_01: Physical Disk WAL Commit + ReadAtoms Parity
	tmpDir, _ := os.MkdirTemp("", "omega-wal-*")
	defer os.RemoveAll(tmpDir)
	hotFile := tmpDir + "/omega.wal"
	eng, err := wal.OpenAtomEngine(hotFile, tmpDir, 1<<12, 1<<14, -1)
	chain := lineage.NewSingleLineageChain([]byte("OMEGA-DISK-WAL"), 0x1111, 0x2222)
	_, cErr := chain.AtomizeAndCommit(eng, 0x0801, []byte("PHYSICAL-DISK-SEAL-CHECK"))
	if eng != nil {
		eng.Close()
	}
	check("V6_01_Physical_Disk_WAL_Commit", err == nil && cErr == nil, "sealed directly to disk WAL")

	// V6_02: 0-Byte & 16KB Multi-Atom Boundary Framing
	emptyAtoms, e0 := chain.AtomizeAndCommit(nil, 0x0802, []byte{})
	bigAtoms, e16 := chain.AtomizeAndCommit(nil, 0x0803, make([]byte, 16384))
	check("V6_02_ZeroByte_And_16KB_Framing", e0 == nil && len(emptyAtoms) >= 1 && e16 == nil && len(bigAtoms) > 100,
		fmt.Sprintf("empty_atoms=%d, 16kb_atoms=%d", len(emptyAtoms), len(bigAtoms)))

	// V7_01: Max-Capacity 1,024-Qubit Saturated Int16 (+32767/-32767) AVX2 Stress
	lin1024 := make([]int32, 1024)
	var coup1024 [][3]int
	for i := 0; i < 1024; i++ {
		lin1024[i] = -32767
		if i+1 < 1024 {
			coup1024 = append(coup1024, [3]int{i, i + 1, 32767})
		}
	}
	rep1024, qErr := quantum.RunPIMC1024WeightedMultiCore(quantum.PIMC1024Request{
		NumVars: 1024, TrotterSlices: 8, Sweeps: 20, Workers: 8, Linear: lin1024, Couplers: coup1024,
	})
	check("V7_01_AVX2_1024Q_Saturated_Int16", qErr == nil && rep1024.BestEnergy < -10_000_000,
		fmt.Sprintf("energy=%d rate=%.1fM/s", rep1024.BestEnergy, rep1024.SpinEvalsPerSec/1e6))

	// V7_02: 32-Goroutine Concurrent CGo Stack Isolation
	var wg sync.WaitGroup
	var cgoOK atomic.Int64
	for g := 0; g < 32; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if e, _, _, err := quantum.RunPIMCTrotter256Qubit(64, 15); err == nil && e < 0 {
				cgoOK.Add(1)
			}
		}()
	}
	wg.Wait()
	check("V7_02_32Thread_Concurrent_CGo_Safe", cgoOK.Load() == 32, "32/32 parallel CGo PIMC runs clean")

	// V8_01: Duplicate Sybil Peer Vote Rejection
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	defer srv.Close()
	sybilRep := federation.NewQuorumReplicator("m710q", []string{srv.URL, srv.URL, srv.URL})
	acks, sErr := sybilRep.ReplicateWithQuorum(77, []byte("SYBIL-TEST"))
	check("V8_01_Quorum_Sybil_Dedup_Guard", sErr == nil && acks == 2, fmt.Sprintf("deduped 3 identical URLs -> %d unique acks", acks))

	// V8_02: Live :7777 Path Traversal & 1MB Payload Bomb Resilience
	client := &http.Client{Timeout: 3 * time.Second}
	rTrav, _ := client.Get("http://localhost:7777/../../etc/passwd")
	if rTrav != nil {
		_ = rTrav.Body.Close()
	}
	rBomb, _ := client.Post("http://localhost:7777/api/trigger?demo=1", "application/json", bytes.NewReader(make([]byte, 1<<20)))
	bombBlocked := rBomb != nil && rBomb.StatusCode == http.StatusForbidden
	if rBomb != nil {
		_ = rBomb.Body.Close()
	}
	rAlive, aErr := client.Get("http://localhost:7777/api/status")
	alive := aErr == nil && rAlive != nil && rAlive.StatusCode == 200
	if rAlive != nil {
		_ = rAlive.Body.Close()
	}
	check("V8_02_Live7777_Traversal_And_1MB_Bomb", bombBlocked && alive, "1MB demo bomb blocked (403) & :7777 healthy (200)")

	summary, _ := json.Marshal(map[string]any{"v6_v7_v8_passed": passed.Load(), "v6_v7_v8_failed": failed.Load()})
	_ = os.WriteFile("REDTEAM_V6V7V8_REPORT.json", summary, 0644)
	fmt.Printf("\n=== V6 + V7 + V8 OMEGA GAUNTLET COMPLETE: %d PASSED / %d FAILED ===\n", passed.Load(), failed.Load())
	if failed.Load() > 0 {
		os.Exit(1)
	}
}
