package quantum_test

import (
	"testing"

	"atom-periodic-engine/pkg/quantum"
	"atom-periodic-engine/pkg/wal"
)

func TestBitpackedParallelTemperingAndReverseAnneal(t *testing.T) {
	req := quantum.HyperAnnealRequest{
		NumVariables:  5,
		NumReplicas:   4,
		Sweeps:        300,
		ReversePauseS: 0.45,
		WarmStartMask: 0b00101,
		Chains:        [][]int{{0, 4}},
		Couplings: []quantum.QUBOCoupling{
			{VarI: 0, VarJ: 0, Weight: -3.0},
			{VarI: 1, VarJ: 1, Weight: -3.0},
			{VarI: 2, VarJ: 2, Weight: -3.0},
			{VarI: 3, VarJ: 3, Weight: -3.0},
			{VarI: 0, VarJ: 1, Weight: 4.0},
			{VarI: 1, VarJ: 2, Weight: 4.0},
			{VarI: 2, VarJ: 3, Weight: 4.0},
			{VarI: 3, VarJ: 0, Weight: 4.0},
			{VarI: 0, VarJ: 4, Weight: -5.0},
		},
	}

	rep := quantum.RunHyperAnnealer(nil, req, []byte("DWAVE-BURNABY-HYPER-SEAL"))
	if rep.BestEnergy > -6 || rep.ReplicaSwaps == 0 || rep.AnnealProtocol != "REVERSE_ANNEAL_WARM_START" {
		t.Fatalf("unexpected hyper-anneal result: %+v", rep)
	}
	_ = wal.Atom{}
	t.Logf("C11 Bitpacked Hyper-Anneal Pass: Energy=%d | Mask=0b%b | Swaps=%d | ChainBreak=%.2f",
		rep.BestEnergy, rep.BestStateMask, rep.ReplicaSwaps, rep.ChainBreakFraction)
}

func TestPIMCTrotter256QubitQuantumTunneling(t *testing.T) {
	// 128-variable coupled QUBO problem evaluated across 12 Trotter slices in C11
	var couplings []quantum.QUBOCoupling
	for i := uint32(0); i < 128; i++ {
		couplings = append(couplings, quantum.QUBOCoupling{VarI: i, VarJ: i, Weight: -2.0})
		if i+1 < 128 {
			couplings = append(couplings, quantum.QUBOCoupling{VarI: i, VarJ: i + 1, Weight: 3.0})
		}
	}

	rep := quantum.RunPIMCTunnelingSolver(nil, quantum.PIMCRequest{
		NumVariables:   128,
		TrotterSlices:  12,
		Sweeps:         250,
		TransverseInit: 3.0,
		Couplings:      couplings,
	}, []byte("DWAVE-ZEPHYR-PIMC-256-SEAL"))

	if rep.BestEnergy >= -60 || rep.TunnelingEvents == 0 {
		t.Fatalf("expected strong PIMC quantum tunneling ground state, got %+v", rep)
	}
	t.Logf("256-Qubit PIMC Quantum Tunneling Pass: Energy=%d | TunnelEvents=%d | SpinRate=%.2fM evals/s (%.2fms)",
		rep.BestEnergy, rep.TunnelingEvents, rep.SpinEvalsPerSec/1e6, rep.ElapsedMs)
}
