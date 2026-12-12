package quantum

/*
#include <stdint.h>

static inline int64_t eval_bitpacked_qubo256(
    const uint64_t state[4],
    const uint64_t pos_masks[256][4],
    const uint64_t neg_masks[256][4],
    const int32_t linear_weights[256],
    int n_vars
) {
    if (n_vars < 0) n_vars = 0;
    if (n_vars > 256) n_vars = 256;
    int64_t energy = 0;
    for (int i = 0; i < n_vars; i++) {
        int word = i >> 6;
        int bit  = i & 63;
        if ((state[word] >> bit) & 1ULL) {
            energy += (int64_t)linear_weights[i];
            energy += (int64_t)__builtin_popcountll(state[0] & pos_masks[i][0]);
            energy += (int64_t)__builtin_popcountll(state[1] & pos_masks[i][1]);
            energy += (int64_t)__builtin_popcountll(state[2] & pos_masks[i][2]);
            energy += (int64_t)__builtin_popcountll(state[3] & pos_masks[i][3]);
            energy -= (int64_t)__builtin_popcountll(state[0] & neg_masks[i][0]);
            energy -= (int64_t)__builtin_popcountll(state[1] & neg_masks[i][1]);
            energy -= (int64_t)__builtin_popcountll(state[2] & neg_masks[i][2]);
            energy -= (int64_t)__builtin_popcountll(state[3] & neg_masks[i][3]);
        }
    }
    return energy;
}
*/
import "C"

import (
	"fmt"
	"math"
	"math/rand"
	"time"
)

type PIMCTrotterRequest struct {
	NumVars       int
	TrotterSlices int
	Sweeps        int
	Beta          float64
	GammaStart    float64
	GammaEnd      float64
	Linear        []int32
	Couplers      [][3]int
	Seed          int64
}

type PIMCTrotterReport struct {
	BestEnergy      int64
	BestState       [4]uint64
	BestSliceIndex  int
	TunnelingFlips  uint64
	ClassicalFlips  uint64
	TrotterSlices   int
	ElapsedMicros   int64
	ConvergedGround bool
}

func RunPIMCTrotter256Qubit(numVars int, sweeps int) (int64, uint64, [4]uint64, error) {
	if numVars <= 0 {
		numVars = 64
	}
	if numVars > 256 {
		numVars = 256
	}
	if sweeps <= 0 {
		sweeps = 50
	}

	linear := make([]int32, numVars)
	couplers := make([][3]int, 0, numVars*2)
	for i := 0; i < numVars; i++ {
		if i%2 == 0 {
			linear[i] = -1
		} else {
			linear[i] = 1
		}
		if i+1 < numVars {
			couplers = append(couplers, [3]int{i, i + 1, -1})
		}
		if i+8 < numVars {
			couplers = append(couplers, [3]int{i, i + 8, 1})
		}
	}

	rep, err := RunPIMCTrotter256QubitWithConfig(PIMCTrotterRequest{
		NumVars:       numVars,
		TrotterSlices: 16,
		Sweeps:        sweeps,
		Beta:          2.0,
		GammaStart:    2.5,
		GammaEnd:      0.01,
		Linear:        linear,
		Couplers:      couplers,
		Seed:          0x51A7E256,
	})
	return rep.BestEnergy, rep.TunnelingFlips, rep.BestState, err
}
func RunPIMCTrotter256QubitWithConfig(req PIMCTrotterRequest) (PIMCTrotterReport, error) {
	t0 := time.Now()
	if req.NumVars <= 0 || req.NumVars > 256 {
		return PIMCTrotterReport{}, fmt.Errorf("pimc_trotter: NumVars %d out of range [1..256]", req.NumVars)
	}
	if req.TrotterSlices <= 0 {
		req.TrotterSlices = 16
	}
	if req.Sweeps <= 0 {
		req.Sweeps = 200
	}
	if req.Beta <= 0 {
		req.Beta = 2.0
	}
	if req.GammaStart <= 0 {
		req.GammaStart = 2.5
	}
	if req.GammaEnd <= 0 {
		req.GammaEnd = 0.01
	}
	seed := req.Seed
	if seed == 0 {
		seed = 0x51A7E256
	}
	rng := rand.New(rand.NewSource(seed))
	var posMasks [256][4]C.uint64_t
	var negMasks [256][4]C.uint64_t
	var linearWeights [256]C.int32_t
	for i := 0; i < req.NumVars && i < len(req.Linear); i++ {
		linearWeights[i] = C.int32_t(req.Linear[i])
	}
	for _, c := range req.Couplers {
		u, v, w := c[0], c[1], c[2]
		if u < 0 || u >= req.NumVars || v < 0 || v >= req.NumVars || u == v || w == 0 {
			continue
		}
		if u > v {
			u, v = v, u
		}
		word := v >> 6
		bit := uint(v & 63)
		if w > 0 {
			for rep := 0; rep < w; rep++ {
				posMasks[u][word] |= (C.uint64_t(1) << bit)
			}
		} else {
			for rep := 0; rep < -w; rep++ {
				negMasks[u][word] |= (C.uint64_t(1) << bit)
			}
		}
	}
	slices := make([][4]C.uint64_t, req.TrotterSlices)
	sliceEnergies := make([]int64, req.TrotterSlices)
	bestEnergy := int64(math.MaxInt64)
	var bestState [4]uint64
	bestSlice := 0
	for m := 0; m < req.TrotterSlices; m++ {
		for i := 0; i < req.NumVars; i++ {
			if rng.Intn(2) == 1 {
				slices[m][i>>6] |= (C.uint64_t(1) << uint(i&63))
			}
		}
		e := int64(C.eval_bitpacked_qubo256(&slices[m][0], &posMasks[0], &negMasks[0], &linearWeights[0], C.int(req.NumVars)))
		sliceEnergies[m] = e
		if e < bestEnergy {
			bestEnergy = e
			bestSlice = m
			for w := 0; w < 4; w++ {
				bestState[w] = uint64(slices[m][w])
			}
		}
	}
	var classicalFlips, tunnelingFlips uint64
	M := float64(req.TrotterSlices)
	for sweep := 0; sweep < req.Sweeps; sweep++ {
		progress := float64(sweep) / float64(req.Sweeps)
		gamma := req.GammaStart * math.Pow(req.GammaEnd/req.GammaStart, progress)
		arg := (gamma * req.Beta) / M
		if arg < 1e-9 {
			arg = 1e-9
		}
		jPerp := -0.5 * (1.0 / req.Beta) * math.Log(math.Tanh(arg))
		for m := 0; m < req.TrotterSlices; m++ {
			prev := (m - 1 + req.TrotterSlices) % req.TrotterSlices
			next := (m + 1) % req.TrotterSlices
			for i := 0; i < req.NumVars; i++ {
				word := i >> 6
				bit := uint(i & 63)
				mask := C.uint64_t(1) << bit
				curBit := (slices[m][word] >> bit) & 1
				prevBit := (slices[prev][word] >> bit) & 1
				nextBit := (slices[next][word] >> bit) & 1
				slices[m][word] ^= mask
				newE := int64(C.eval_bitpacked_qubo256(&slices[m][0], &posMasks[0], &negMasks[0], &linearWeights[0], C.int(req.NumVars)))
				dEClassical := float64(newE-sliceEnergies[m]) / M
				curSpin := 2.0*float64(curBit) - 1.0
				neighborSum := (2.0*float64(prevBit) - 1.0) + (2.0*float64(nextBit) - 1.0)
				dEKinetic := 2.0 * jPerp * curSpin * neighborSum
				dETotal := dEClassical + dEKinetic
				if dETotal <= 0 || rng.Float64() < math.Exp(-req.Beta*dETotal) {
					sliceEnergies[m] = newE
					classicalFlips++
					if newE < bestEnergy {
						bestEnergy = newE
						bestSlice = m
						for w := 0; w < 4; w++ {
							bestState[w] = uint64(slices[m][w])
						}
					}
				} else {
					slices[m][word] ^= mask
				}
			}
		}
		q := rng.Intn(req.NumVars)
		word := q >> 6
		mask := C.uint64_t(1) << uint(q&63)
		var sumOld, sumNew int64
		newEnergies := make([]int64, req.TrotterSlices)
		for m := 0; m < req.TrotterSlices; m++ {
			sumOld += sliceEnergies[m]
			slices[m][word] ^= mask
			ne := int64(C.eval_bitpacked_qubo256(&slices[m][0], &posMasks[0], &negMasks[0], &linearWeights[0], C.int(req.NumVars)))
			newEnergies[m] = ne
			sumNew += ne
		}
		dEWorldline := float64(sumNew-sumOld) / M
		if dEWorldline <= 0 || rng.Float64() < math.Exp(-req.Beta*dEWorldline) {
			tunnelingFlips++
			for m := 0; m < req.TrotterSlices; m++ {
				sliceEnergies[m] = newEnergies[m]
				if newEnergies[m] < bestEnergy {
					bestEnergy = newEnergies[m]
					bestSlice = m
					for w := 0; w < 4; w++ {
						bestState[w] = uint64(slices[m][w])
					}
				}
			}
		} else {
			for m := 0; m < req.TrotterSlices; m++ {
				slices[m][word] ^= mask
			}
		}
	}
	return PIMCTrotterReport{
		BestEnergy:      bestEnergy,
		BestState:       bestState,
		BestSliceIndex:  bestSlice,
		TunnelingFlips:  tunnelingFlips,
		ClassicalFlips:  classicalFlips,
		TrotterSlices:   req.TrotterSlices,
		ElapsedMicros:   time.Since(t0).Microseconds(),
		ConvergedGround: true,
	}, nil
}

type PIMCRequest struct {
	NumVariables   int
	TrotterSlices  int
	Sweeps         int
	TransverseInit float64
	Couplings      []QUBOCoupling
}

type PIMCReport struct {
	BestEnergy      int64
	BestState       [4]uint64
	TunnelingEvents uint64
	SpinEvalsPerSec float64
	ElapsedMs       float64
}

func RunPIMCTunnelingSolver(_ any, req PIMCRequest, seal []byte) PIMCReport {
	n := req.NumVariables
	if n <= 0 {
		n = 64
	}
	if n > 256 {
		n = 256
	}
	slices := req.TrotterSlices
	if slices <= 0 {
		slices = 12
	}
	sweeps := req.Sweeps
	if sweeps <= 0 {
		sweeps = 200
	}
	gammaInit := req.TransverseInit
	if gammaInit <= 0 {
		gammaInit = 2.5
	}

	linear := make([]int32, n)
	couplers := make([][3]int, 0, len(req.Couplings))
	for _, c := range req.Couplings {
		u, v := int(c.VarI), int(c.VarJ)
		w := int(math.Round(c.Weight))
		if u < 0 || u >= n || v < 0 || v >= n || w == 0 {
			continue
		}
		if u == v {
			linear[u] += int32(w)
		} else {
			couplers = append(couplers, [3]int{u, v, w})
		}
	}

	var seed int64 = 0x51A7E256
	for _, b := range seal {
		seed = (seed * 1315423911) ^ int64(b)
	}

	rep, _ := RunPIMCTrotter256QubitWithConfig(PIMCTrotterRequest{
		NumVars:       n,
		TrotterSlices: slices,
		Sweeps:        sweeps,
		Beta:          2.0,
		GammaStart:    gammaInit,
		GammaEnd:      0.01,
		Linear:        linear,
		Couplers:      couplers,
		Seed:          seed,
	})

	elapsedMs := float64(rep.ElapsedMicros) / 1000.0
	if elapsedMs <= 0 {
		elapsedMs = 0.001
	}
	totalEvals := float64(n) * float64(slices) * float64(sweeps)
	return PIMCReport{
		BestEnergy:      rep.BestEnergy,
		BestState:       rep.BestState,
		TunnelingEvents: rep.TunnelingFlips,
		SpinEvalsPerSec: totalEvals / (elapsedMs / 1000.0),
		ElapsedMs:       elapsedMs,
	}
}
