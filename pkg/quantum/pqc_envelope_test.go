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
