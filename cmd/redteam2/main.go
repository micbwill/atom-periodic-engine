package main

import (
	"bytes"
	"fmt"
	"math"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"atom-periodic-engine/pkg/crypto"
	"atom-periodic-engine/pkg/ledger"
	"atom-periodic-engine/pkg/lineage"
	"atom-periodic-engine/pkg/quantum"
	"atom-periodic-engine/pkg/sim"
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

	// 8. Concurrent DefenseGuard Race & Conservation Under 64-Goroutine Contention
	guard := ledger.NewDefenseGuard(map[uint32]uint64{1: 1_000_000, 2: 0}, 10000, 1_000_000)
	var wg sync.WaitGroup
	for w := 0; w < 32; w++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for n := 1; n <= 25; n++ {
				nonce := uint64(id*100 + n)
				_ = guard.ExecuteGuardedTransfer(nonce, 1, 2, 10)
			}
		}(w)
	}
	wg.Wait()
	check("A08_DefenseGuard_Concurrent_Lock", guard.Balances[1]+guard.Balances[2] == 1_000_000 && guard.Balances[2] == 8000,
		fmt.Sprintf("bal2=%d (expected 8000)", guard.Balances[2]))

	// 9. NaN / +Inf / -Inf Rejection in SolveLargeFloatQUBO
	_, nanErr := quantum.SolveLargeFloatQUBO(quantum.FloatQUBORequest{
		NumVars: 16, Linear: map[int]float64{0: math.NaN(), 1: math.Inf(1)}, Sweeps: 5,
	})
	check("A09_Quantum_NaN_Inf_Rejection", nanErr != nil, fmt.Sprintf("err=%v", nanErr))

	// 10. Signed Int64 Overflow Wrap-Around in LockstepEngine
	world := sim.NewLockstepEngine(2, -1000, 1000, 50)
	world.Entities[0].PosX = math.MaxInt64 - 10
	world.Entities[0].VelX = 50 << 16
	world.Step()
	check("A10_Lockstep_Int64_Overflow_Guard", world.Entities[0].PosX == (1000<<16),
		fmt.Sprintf("posX=%d (clamped to MaxBound)", world.Entities[0].PosX>>16))

	// 11. SingleLineageChain Sequence Gap & Replay Rejection
	chain := lineage.NewSingleLineageChain([]byte("PHASE2-CHAIN"), 0xAA, 0xBB)
	a1, _ := chain.AtomizeAndCommit(nil, 0x0101, []byte("ONE"))
	replayErr := chain.VerifyAndAppend(a1[0])
	gapAtom := a1[0]
	gapAtom.SeqID = 999
	gapErr := chain.VerifyAndAppend(gapAtom)
	check("A11_Lineage_Replay_And_Gap_Block", replayErr != nil && gapErr != nil, "replay & seq-gap blocked")

	// 12. TTLVault Zero-TTL Physical RAM Scrubbing
	vault := wal.NewTTLVault()
	secret := []byte("TOP-SECRET-BIOMETRIC-KEY-999")
	vault.Store("k0", secret, 0)
	vault.AdvanceEpoch(0)
	rec := vault.Records["k0"]
	check("A12_TTLVault_ZeroTTL_RAM_Scrub", rec.Purged && len(rec.Data) == 0, "purged immediately at epoch 0")

	// 13. ML-KEM-768 Cross-Key Implicit Rejection & Truncated Key Guard
	_, ekA, _ := crypto.GenerateMLKEM768Keypair()
	dkB, _, _ := crypto.GenerateMLKEM768Keypair()
	frameA, _ := crypto.SealWithMLKEM768(ekA, []byte("KEY-A-SECRET"))
	_, crossErr := crypto.OpenWithMLKEM768(dkB, frameA)
	_, truncErr := crypto.SealWithMLKEM768(ekA[:10], []byte("SHORT-KEY"))
	check("A13_MLKEM768_CrossKey_And_TruncKey", crossErr != nil && truncErr != nil, "cross-key & truncated key blocked")

	// 14. 50-Connection Live SSE + Malformed Trigger Flood on :7777
	client := &http.Client{Timeout: 2 * time.Second}
	var sseOK, fuzzBlocked atomic.Int64
	for i := 0; i < 25; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			r, err := client.Get("http://localhost:7777/api/stream")
			if err == nil && r.StatusCode == 200 {
				sseOK.Add(1)
				_ = r.Body.Close()
			}
		}()
		go func() {
			defer wg.Done()
			req, _ := http.NewRequest("POST", "http://localhost:7777/api/trigger?demo=1", bytes.NewReader([]byte("{corrupt")))
			r, err := client.Do(req)
			if err == nil && r.StatusCode == http.StatusForbidden {
				fuzzBlocked.Add(1)
				_ = r.Body.Close()
			}
		}()
	}
	wg.Wait()
	check("A14_Live7777_50Concurrent_SSE_Fuzz", sseOK.Load() == 25 && fuzzBlocked.Load() == 25,
		fmt.Sprintf("sse_ok=%d/25, demo_blocked=%d/25", sseOK.Load(), fuzzBlocked.Load()))

	fmt.Printf("\n=== PHASE 2 RED-TEAM COMPLETE: %d PASSED / %d FAILED ===\n", passed.Load(), failed.Load())
	if failed.Load() > 0 {
		os.Exit(1)
	}
}
