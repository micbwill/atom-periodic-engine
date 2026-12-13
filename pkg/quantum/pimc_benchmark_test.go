package quantum_test

import (
	"math"
	"math/rand"
	"testing"

	"atom-periodic-engine/pkg/lineage"
	"atom-periodic-engine/pkg/quantum"
	"atom-periodic-engine/pkg/wal"
)

func pureGoDenseQUBOEval(state []uint8, linear []int32, matrix [][]int32) int64 {
	var e int64
	n := len(state)
	for i := 0; i < n; i++ {
		if state[i] == 1 {
			e += int64(linear[i])
			row := matrix[i]
			for j := i + 1; j < n; j++ {
				if state[j] == 1 {
					e += int64(row[j])
				}
			}
		}
	}
	return e
}

func runPureGoBaseline(numVars, slices, sweeps int, linear []int32, couplers [][3]int) int64 {
	matrix := make([][]int32, numVars)
	for i := range matrix {
		matrix[i] = make([]int32, numVars)
	}
	for _, c := range couplers {
		u, v, w := c[0], c[1], int32(c[2])
		if u > v {
			u, v = v, u
		}
		matrix[u][v] += w
	}
	rng := rand.New(rand.NewSource(0x51A7E256))
	replicas := make([][]uint8, slices)
	energies := make([]int64, slices)
	best := int64(math.MaxInt64)
	for m := 0; m < slices; m++ {
		replicas[m] = make([]uint8, numVars)
		for i := 0; i < numVars; i++ {
			if rng.Intn(2) == 1 {
				replicas[m][i] = 1
			}
		}
		energies[m] = pureGoDenseQUBOEval(replicas[m], linear, matrix)
		if energies[m] < best {
			best = energies[m]
		}
	}
	for s := 0; s < sweeps; s++ {
		for m := 0; m < slices; m++ {
			for i := 0; i < numVars; i++ {
				replicas[m][i] ^= 1
				ne := pureGoDenseQUBOEval(replicas[m], linear, matrix)
				if ne <= energies[m] {
					energies[m] = ne
					if ne < best {
						best = ne
					}
				} else {
					replicas[m][i] ^= 1
				}
			}
		}
	}
	return best
}

func buildQUBOProblem(n int) ([]int32, [][3]int) {
	linear := make([]int32, n)
	couplers := make([][3]int, 0, n*3)
	for i := 0; i < n; i++ {
		if i%2 == 0 {
			linear[i] = -2
		} else {
			linear[i] = 1
		}
		if i+1 < n {
			couplers = append(couplers, [3]int{i, i + 1, 3})
		}
		if i+8 < n {
			couplers = append(couplers, [3]int{i, i + 8, -1})
		}
	}
	return linear, couplers
}

func BenchmarkMultiScaleAppleForApple(b *testing.B) {
	for _, tc := range []struct {
		name string
		vars int
	}{
		{"64Qubit", 64},
		{"128Qubit", 128},
		{"256Qubit", 256},
	} {
		linear, couplers := buildQUBOProblem(tc.vars)
		req := quantum.PIMCTrotterRequest{
			NumVars: tc.vars, TrotterSlices: 16, Sweeps: 100,
			Beta: 2.0, GammaStart: 2.5, GammaEnd: 0.01,
			Linear: linear, Couplers: couplers, Seed: 0x51A7E256,
		}
		b.Run("C11_ZeroCGo_"+tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				rep, err := quantum.RunPIMCTrotter256QubitWithConfig(req)
				if err != nil {
					b.Fatal(err)
				}
				_ = rep.BestEnergy
			}
		})
		b.Run("PureGo_Dense_"+tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				_ = runPureGoBaseline(tc.vars, 16, 100, linear, couplers)
			}
		})
	}

	b.Run("Full_SAPI_WAL_Parity_64Q", func(b *testing.B) {
		cold := b.TempDir()
		eng, _ := wal.OpenAtomEngine(cold+"/bench.wal", cold, 1<<12, 1<<14, -1)
		defer eng.Close()
		chain := lineage.NewSingleLineageChain([]byte("BENCH-SAPI"), 0x9E3779B97F4A7C15, 0xBF58476D1CE4E5B9)
		prob := quantum.BuildCorridorQUBO("haida-gwaii-sandspit-microgrid", 64)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_, _ = quantum.SolveAndSealQUBO(eng, chain, "", "", prob)
		}
	})
}

func Benchmark1024QubitMultiCoreWeighted(b *testing.B) {
	const n = 1024
	linear := make([]int32, n)
	couplers := make([][3]int, 0, n*3)
	for i := 0; i < n; i++ {
		if i%2 == 0 {
			linear[i] = -5
		} else {
			linear[i] = 3
		}
		if i+1 < n {
			couplers = append(couplers, [3]int{i, i + 1, 7})
		}
		if i+16 < n {
			couplers = append(couplers, [3]int{i, i + 16, -4})
		}
	}
	req := quantum.PIMC1024Request{
		NumVars: n, TrotterSlices: 16, Sweeps: 100, Workers: 8,
		Beta: 2.0, GammaStart: 2.5, GammaEnd: 0.01,
		Linear: linear, Couplers: couplers, Seed: 0x51A7E256,
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rep, err := quantum.RunPIMC1024WeightedMultiCore(req)
		if err != nil {
			b.Fatal(err)
		}
		_ = rep.BestEnergy
	}
}
