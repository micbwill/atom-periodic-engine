package main

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"sync"
	"sync/atomic"

	"atom-periodic-engine/pkg/crypto"
	"atom-periodic-engine/pkg/federation"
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

	// 1. Ledger Overflow, Replay & 64-Goroutine Race Storm
	guard := ledger.NewDefenseGuard(map[uint32]uint64{1: math.MaxUint64 - 100, 2: 50}, 1000, math.MaxUint64)
	overflowErr := guard.ExecuteGuardedTransfer(1, 1, 2, math.MaxUint64-20)
	check("V1_Ledger_Uint64_Overflow", overflowErr != nil, fmt.Sprintf("blocked: %v", overflowErr))

	g2 := ledger.NewDefenseGuard(map[uint32]uint64{1: 1_000_000, 2: 0}, 500, 1_000_000)
	var wg sync.WaitGroup
	for w := 0; w < 64; w++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for n := 1; n <= 10; n++ {
				_ = g2.ExecuteGuardedTransfer(uint64(n), 1, 2, 10)
			}
		}(w)
	}
	wg.Wait()
	check("V1_Ledger_64Thread_ReplayStorm", g2.Balances[1]+g2.Balances[2] == 1_000_000 && g2.Balances[2] == 100,
		fmt.Sprintf("final_bal2=%d (exact 10 nonces)", g2.Balances[2]))

	// 2. ML-KEM-768 + AES-GCM 500-Trial Bit-Flip Fuzzing
	dk, ek, _ := crypto.GenerateMLKEM768Keypair()
	frame, _ := crypto.SealWithMLKEM768(ek, []byte("SOVEREIGN-CORE-PAYLOAD"))
	forgedCount := 0
	for t := 0; t < 500; t++ {
		bad := frame
		bad.SealedPayload = append([]byte(nil), frame.SealedPayload...)
		bad.KEMCiphertext = append([]byte(nil), frame.KEMCiphertext...)
		if t%2 == 0 {
			bad.SealedPayload[t%len(bad.SealedPayload)] ^= byte((t % 255) + 1)
		} else {
			bad.KEMCiphertext[t%len(bad.KEMCiphertext)] ^= byte((t % 255) + 1)
		}
		if _, err := crypto.OpenWithMLKEM768(dk, bad); err == nil {
			forgedCount++
		}
	}
	check("V2_MLKEM768_500_TamperTrials", forgedCount == 0, "0/500 forged decryptions")

	// 3. WAL Lineage Bit-Rot Rejection
	chain := lineage.NewSingleLineageChain([]byte("REDTEAM-WAL"), 0x1234, 0x5678)
	atoms, _ := chain.AtomizeAndCommit(nil, 0x0101, []byte("VALID-ATOM"))
	corrupt := atoms[0]
	corrupt.Payload[0] ^= 0xAA
	check("V3_WAL_Lineage_CRC32C_Tamper", chain.VerifyAndAppend(corrupt) != nil, "corrupt atom rejected")

	// 4. Quorum Split-Brain & Minority Partition
	qRep := federation.NewQuorumReplicator("m710q", []string{"http://127.0.0.1:1", "http://127.0.0.1:2"})
	acks, qErr := qRep.ReplicateWithQuorum(1, []byte("SPLIT-BRAIN-TEST"))
	check("V4_Quorum_Minority_Partition", qErr != nil && acks == 1, fmt.Sprintf("1/3 minority blocked: %v", qErr))

	// 5. Pathological Quantum Inputs (NaN, Inf, Bounds)
	_, bErr := quantum.RunPIMC1024WeightedMultiCore(quantum.PIMC1024Request{NumVars: 99999})
	fRep, fErr := quantum.SolveLargeFloatQUBO(quantum.FloatQUBORequest{
		NumVars:   64,
		Linear:    map[int]float64{0: math.NaN(), 1: math.Inf(1), 2: math.Inf(-1), 3: 1e300},
		Quadratic: map[[2]int]float64{{0, 1}: math.NaN(), {2, 3}: 1e300},
		Sweeps:    10,
	})
	check("V5_Quantum_Bounds_And_NaN_Inf", bErr != nil && fErr == nil && !math.IsNaN(fRep.BestEnergy),
		fmt.Sprintf("oob_blocked=true, extreme_float_energy=%.2f", fRep.BestEnergy))

	// 6. Lockstep MaxInt64 Velocity & Invalid Rollback
	simEng := sim.NewLockstepEngine(16, -500, 500, 25)
	simEng.Entities[0].VelX = math.MaxInt64 / 2
	simEng.Step()
	_, rbErr := simEng.RollbackToTick(999999)
	check("V6_Lockstep_Clamp_And_Rollback", simEng.Entities[0].PosX <= (500<<16) && rbErr != nil,
		fmt.Sprintf("clamped_posX=%d, invalid_tick_rejected=true", simEng.Entities[0].PosX>>16))

	// 7. Live :7777 Read-Only Proxy Spoof & Fuzz Probe
	req, _ := http.NewRequest("POST", "http://localhost:7777/api/trigger", nil)
	req.Header.Set("X-Forwarded-For", "203.0.113.42")
	resp, hErr := http.DefaultClient.Do(req)
	proxyBlocked := hErr == nil && resp.StatusCode == http.StatusForbidden
	if resp != nil {
		_ = resp.Body.Close()
	}
	check("V7_Live7777_Proxy_ReadOnly_Gate", proxyBlocked, "external X-Forwarded-For trigger returned 403 Forbidden")

	var rnd [16]byte
	_, _ = rand.Read(rnd[:])
	_ = wal.Atom{}
	summary, _ := json.Marshal(map[string]any{"passed": passed.Load(), "failed": failed.Load()})
	_ = os.WriteFile("REDTEAM_GAUNTLET_REPORT.json", summary, 0644)
	fmt.Printf("\n=== RED-TEAM GAUNTLET COMPLETE: %d PASSED / %d FAILED ===\n", passed.Load(), failed.Load())
	if failed.Load() > 0 {
		os.Exit(1)
	}
}
