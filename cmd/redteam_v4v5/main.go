package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sync"
	"sync/atomic"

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

	// V4_01: Fork / Equivocation PrevCRC32C Mismatch Rejection
	c1 := lineage.NewSingleLineageChain([]byte("FORK-TEST"), 0x11, 0x22)
	c2 := lineage.NewSingleLineageChain([]byte("FORK-TEST"), 0x11, 0x22)
	_, _ = c1.AtomizeAndCommit(nil, 0x0101, []byte("BRANCH-A"))
	bAtoms, _ := c2.AtomizeAndCommit(nil, 0x0101, []byte("BRANCH-B-DIVERGENT"))
	check("V4_01_Lineage_Fork_Equivocation", c1.VerifyAndAppend(bAtoms[0]) != nil, "divergent fork atom rejected")

	// V4_02: GCM Nonce Truncation & Empty Payload Anti-Panic
	dk, ek, _ := crypto.GenerateMLKEM768Keypair()
	frame, _ := crypto.SealWithMLKEM768(ek, []byte("APEX-DATA"))
	badNonce := frame
	badNonce.Nonce = []byte{0x01, 0x02}
	_, nErr := crypto.OpenWithMLKEM768(dk, badNonce)
	check("V4_02_MLKEM768_Truncated_Nonce_Guard", nErr != nil, fmt.Sprintf("safe error (no panic): %v", nErr))

	// V4_03: Exact Volume Ceiling Boundary Drain Attack
	g := ledger.NewDefenseGuard(map[uint32]uint64{1: 5000, 2: 0}, 100, 1000)
	e1 := g.ExecuteGuardedTransfer(1, 1, 2, 600)
	e2 := g.ExecuteGuardedTransfer(2, 1, 2, 400) // Hits exact 1000 ceiling
	e3 := g.ExecuteGuardedTransfer(3, 1, 2, 1)   // 1001 > 1000 must trip
	check("V4_03_Ledger_Exact_Ceiling_Tripwire", e1 == nil && e2 == nil && e3 != nil && g.Tripped,
		"tripped at 1001 > 1000 exact boundary")

	// V5_01: Subnormal Float & Zero-Weight Degenerate QUBO
	subRep, subErr := quantum.SolveLargeFloatQUBO(quantum.FloatQUBORequest{
		NumVars:   32,
		Linear:    map[int]float64{0: math.SmallestNonzeroFloat64, 1: -math.SmallestNonzeroFloat64, 2: math.Copysign(0, -1)},
		Quadratic: map[[2]int]float64{{0, 1}: math.SmallestNonzeroFloat64},
		Sweeps:    10,
	})
	check("V5_01_Quantum_Subnormal_And_NegZero", subErr == nil && !math.IsNaN(subRep.BestEnergy),
		fmt.Sprintf("energy=%g scale=%d", subRep.BestEnergy, subRep.PrecisionScale))

	// V5_02: Saturating MinInt64 Negative Underflow Guard in LockstepEngine
	world := sim.NewLockstepEngine(2, -1000, 1000, 50)
	world.Entities[0].PosX = math.MinInt64 + 10
	world.Entities[0].VelX = -50 << 16
	world.Step()
	check("V5_02_Lockstep_MinInt64_Underflow", world.Entities[0].PosX == (-1000<<16),
		fmt.Sprintf("posX=%d (clamped to MinBound)", world.Entities[0].PosX>>16))

	// V5_03: 100-Goroutine Concurrent TTL Store / Epoch Scrub / Override Storm
	vault := wal.NewTTLVault()
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(2)
		go func(id int) {
			defer wg.Done()
			k := fmt.Sprintf("rec-%d", id)
			vault.Store(k, []byte("EPHEMERAL-SECRET"), 1)
			_ = vault.ApplyHumanOverride(k, "op-van", "emergency-access")
		}(i)
		go func() {
			defer wg.Done()
			vault.AdvanceEpoch(1)
		}()
	}
	wg.Wait()
	vault.AdvanceEpoch(5)
	check("V5_03_TTLVault_100Thread_ChaosStorm", vault.PurgeCount == 50 && vault.Overrides == 50,
		fmt.Sprintf("purged=%d/50 overrides=%d/50", vault.PurgeCount, vault.Overrides))

	summary, _ := json.Marshal(map[string]any{"v4_v5_passed": passed.Load(), "v4_v5_failed": failed.Load()})
	_ = os.WriteFile("REDTEAM_V4V5_REPORT.json", summary, 0644)
	fmt.Printf("\n=== V4 + V5 APEX GAUNTLET COMPLETE: %d PASSED / %d FAILED ===\n", passed.Load(), failed.Load())
	if failed.Load() > 0 {
		os.Exit(1)
	}
}
