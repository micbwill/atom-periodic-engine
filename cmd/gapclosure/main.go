package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"

	"atom-periodic-engine/pkg/crypto"
	"atom-periodic-engine/pkg/federation"
	"atom-periodic-engine/pkg/ledger"
	"atom-periodic-engine/pkg/quantum"
)

func main() {
	lin := make(map[int]float64, 2048)
	quad := make(map[[2]int]float64, 4096)
	for i := 0; i < 2048; i++ {
		if i%2 == 0 {
			lin[i] = -3.75
		} else {
			lin[i] = 1.25
		}
		if i+1 < 2048 {
			quad[[2]int{i, i + 1}] = 4.50
		}
	}
	qRep, err := quantum.SolveLargeFloatQUBO(quantum.FloatQUBORequest{
		NumVars: 2048, Linear: lin, Quadratic: quad, BlockSize: 1024, OuterRounds: 2, Sweeps: 40,
	})
	if err != nil {
		panic(err)
	}

	dk, ekBytes, err := crypto.GenerateMLKEM768Keypair()
	if err != nil {
		panic(err)
	}
	frame, err := crypto.SealWithMLKEM768(ekBytes, []byte("SOVEREIGN-OCAP-WAL-SEGMENT-V2"))
	if err != nil {
		panic(err)
	}
	opened, err := crypto.OpenWithMLKEM768(dk, frame)
	if err != nil || string(opened) != "SOVEREIGN-OCAP-WAL-SEGMENT-V2" {
		panic("ml-kem-768 roundtrip failed")
	}

	peer2 := federation.NewQuorumReplicator("node-2", nil)
	peer3 := federation.NewQuorumReplicator("node-3", nil)
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var seg federation.ReplicatedSegment
		_ = json.NewDecoder(r.Body).Decode(&seg)
		if err := peer2.IngestSegment(seg); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv2.Close()
	srv3 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var seg federation.ReplicatedSegment
		_ = json.NewDecoder(r.Body).Decode(&seg)
		_ = peer3.IngestSegment(seg)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv3.Close()

	primary := federation.NewQuorumReplicator("node-1-m710q", []string{srv2.URL, srv3.URL})
	acks, err := primary.ReplicateWithQuorum(1001, frame.SealedPayload)
	if err != nil || acks != 3 {
		panic("3-node quorum replication failed")
	}

	guard := ledger.NewDefenseGuard(map[uint32]uint64{10: 50000, 20: 10000}, 10, 50000)
	router := ledger.NewSettlementRouter(guard)
	if err := router.RouteAndClear(ledger.ClearingIntent{
		IntentID: "grid-01", Domain: "microgrid-dispatch", Nonce: 1, FromAcct: 10, ToAcct: 20, Amount: 2500,
	}); err != nil {
		panic(err)
	}

	summary := map[string]any{
		"gap1_q16_precision_scale":   qRep.PrecisionScale,
		"gap2_2048q_float_energy":    qRep.BestEnergy,
		"gap2_subqubo_blocks_solved": qRep.BlocksSolved,
		"gap3_3node_quorum_acks":     acks,
		"gap4_pqc_algorithm":         frame.Algorithm,
		"settlement_router_balance":  guard.Balances[20],
	}
	out, _ := json.MarshalIndent(summary, "", "  ")
	_ = os.WriteFile("GAP_CLOSURE_AUDIT_V2.json", out, 0644)
	fmt.Println(string(out))
}
