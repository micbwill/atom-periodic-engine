package quantum_test

import (
	"testing"

	"atom-periodic-engine/pkg/quantum"
)

func TestSolveLargeFloatQUBO1536Vars(t *testing.T) {
	lin := make(map[int]float64, 1536)
	quad := make(map[[2]int]float64, 3072)
	for i := 0; i < 1536; i++ {
		if i%2 == 0 {
			lin[i] = -2.25
		} else {
			lin[i] = 0.75
		}
		if i+1 < 1536 {
			quad[[2]int{i, i + 1}] = 3.50
		}
	}
	res, err := quantum.SolveLargeFloatQUBO(quantum.FloatQUBORequest{
		NumVars: 1536, Linear: lin, Quadratic: quad, BlockSize: 1024, OuterRounds: 2, Sweeps: 30,
	})
	if err != nil || res.BestEnergy >= -1000.0 || res.BlocksSolved != 4 {
		t.Fatalf("unexpected 1536Q float report: %+v (err=%v)", res, err)
	}
	t.Logf("1,536-Qubit Float64 Sub-QUBO Pass: Energy=%.2f | Blocks=%d | Scale=%d",
		res.BestEnergy, res.BlocksSolved, res.PrecisionScale)
}
