package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"atom-periodic-engine/pkg/crypto"
	"atom-periodic-engine/pkg/federation"
	"atom-periodic-engine/pkg/ledger"
	"atom-periodic-engine/pkg/quantum"
	"atom-periodic-engine/pkg/sim"
)

func BenchmarkV2FullSpectrum(b *testing.B) {
	b.Run("PQC_MLKEM768_SealAndOpen_1KB", func(b *testing.B) {
		dk, ekBytes, _ := crypto.GenerateMLKEM768Keypair()
		payload := make([]byte, 1024)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			frame, err := crypto.SealWithMLKEM768(ekBytes, payload)
			if err != nil {
				b.Fatal(err)
			}
			if _, err := crypto.OpenWithMLKEM768(dk, frame); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("DefenseGuard_SettlementRouter_Tx", func(b *testing.B) {
		guard := ledger.NewDefenseGuard(map[uint32]uint64{1: 1_000_000_000, 2: 0}, 10_000_000, 1_000_000_000)
		router := ledger.NewSettlementRouter(guard)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_ = router.RouteAndClear(ledger.ClearingIntent{
				IntentID: "tx", Domain: "grid", Nonce: uint64(i + 1), FromAcct: 1, ToAcct: 2, Amount: 1,
			})
		}
	})

	b.Run("Lockstep_64Entities_Step", func(b *testing.B) {
		world := sim.NewLockstepEngine(64, -1000, 1000, 50)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_ = world.Step()
		}
	})

	b.Run("Quorum_3Node_LAN_WAL_Replicate", func(b *testing.B) {
		p2 := federation.NewQuorumReplicator("n2", nil)
		s2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
		defer s2.Close()
		s3 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
		defer s3.Close()
		_ = p2
		pri := federation.NewQuorumReplicator("n1", []string{s2.URL, s3.URL})
		data := make([]byte, 512)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_, _ = pri.ReplicateWithQuorum(uint64(i+1), data)
		}
	})

	b.Run("SubQUBO_2048Qubit_Float64_8Core", func(b *testing.B) {
		lin := make(map[int]float64, 2048)
		quad := make(map[[2]int]float64, 4096)
		for i := 0; i < 2048; i++ {
			lin[i] = -2.5
			if i+1 < 2048 {
				quad[[2]int{i, i + 1}] = 3.25
			}
		}
		req := quantum.FloatQUBORequest{NumVars: 2048, Linear: lin, Quadratic: quad, BlockSize: 1024, OuterRounds: 1, Sweeps: 30}
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_, _ = quantum.SolveLargeFloatQUBO(req)
		}
	})
}
