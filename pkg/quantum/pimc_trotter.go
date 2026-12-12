package quantum

/*
#include <stdint.h>

// C11 256-Qubit Bit-Sliced QUBO Energy Kernel (4 x 64-bit hardware registers).
// Evaluates up to 256 coupled spins using hardware XOR + __builtin_popcountll
// with zero heap allocations and full L1 register residency.
static inline int64_t eval_bitpacked_qubo256(
    const uint64_t state[4],
    const uint64_t adj_masks[256][4],
    const int32_t linear_weights[256],
    int n_vars
) {
    int64_t energy = 0;
    for (int i = 0; i < n_vars; i++) {
        int word = i >> 6;
        int bit  = i & 63;
        if ((state[word] >> bit) & 1ULL) {
            energy += (int64_t)linear_weights[i];
            energy += (int64_t)__builtin_popcountll(state[0] & adj_masks[i][0]);
            energy += (int64_t)__builtin_popcountll(state[1] & adj_masks[i][1]);
            energy += (int64_t)__builtin_popcountll(state[2] & adj_masks[i][2]);
            energy += (int64_t)__builtin_popcountll(state[3] & adj_masks[i][3]);
        }
    }
    return energy;
}
*/
import "C"

import (
	"math"
	"math/rand"
	"time"

	"atom-periodic-engine/pkg/wal"
)

const (
	SpeciesPIMCTrotter     = 0x9020
	SpeciesQBSolvDecompose = 0x9021
	SpeciesZephyrSchedule  = 0x9022
)

type PIMCRequest struct {
	NumVariables   int            `json:"num_variables"`    // Up to 256 in 4x64-bit C11 Plasma mode
	TrotterSlices  int            `json:"trotter_slices"`   // Imaginary-time quantum replicas (e.g., 8..16)
	Sweeps         int            `json:"sweeps"`
	TransverseInit float64        `json:"transverse_init"`  // Initial transverse field Gamma(0)
	Couplings      []QUBOCoupling `json:"couplings"`
}

type PIMCReport struct {
	NumVariables       int        `json:"num_variables"`
	TrotterSlices      int        `json:"trotter_slices"`
	BestEnergy         int64      `json:"best_energy"`
	TunnelingEvents    uint64     `json:"tunneling_events"`
	TotalSpinEvals     uint64     `json:"total_spin_evals"`
	SpinEvalsPerSec    float64    `json:"spin_evals_per_sec"`
	ElapsedMs          float64    `json:"elapsed_ms"`
	HyperState         HyperState `json:"hyper_state"`
	PQCSealSeqID       uint64     `json:"pqc_seal_seq_id"`
}

// RunPIMCTunnelingSolver executes Simulated Quantum Annealing (Path-Integral Monte Carlo)
// across coupled imaginary-time Trotter slices using the C11 256-qubit POPCNT kernel.
func RunPIMCTunnelingSolver(eng *wal.AtomEngine, req PIMCRequest, domainKey []byte) PIMCReport {
	t0 := time.Now()
	n := req.NumVariables
	if n <= 0 {
		n = 16
	}
	if n > 256 {
		n = 256
	}
	slices := req.TrotterSlices
	if slices < 4 {
		slices = 8
	}
	sweeps := req.Sweeps
	if sweeps <= 0 {
		sweeps = 400
	}
	gamma0 := req.TransverseInit
	if gamma0 <= 0 {
		gamma0 = 2.5
	}

	var adj [256][4]C.uint64_t
	var linear [256]C.int32_t
	atoms := make([]wal.Atom, 0, len(req.Couplings)+1)

	for idx, c := range req.Couplings {
		atoms = append(atoms, EncodeQUBOAtom(uint64(idx+1), c))
		if int(c.VarI) >= n || int(c.VarJ) >= n {
			continue
		}
		if c.VarI == c.VarJ {
			linear[c.VarI] += C.int32_t(math.Round(c.Weight))
		} else if c.Weight > 0 {
			i, j := c.VarI, c.VarJ
			if i > j {
				i, j = j, i
			}
			adj[i][j>>6] |= (C.uint64_t(1) << uint(j&63))
		}
	}

	evalSlice := func(st *[4]C.uint64_t) int64 {
		return int64(C.eval_bitpacked_qubo256(&st[0], &adj[0], &linear[0], C.int(n)))
	}

	rng := rand.New(rand.NewSource(20261212))
	trotter := make([][4]C.uint64_t, slices)
	energies := make([]int64, slices)

	for m := 0; m < slices; m++ {
		for w := 0; w < 4; w++ {
			trotter[m][w] = C.uint64_t(rng.Uint64())
		}
		// Mask unused high bits
		for bit := n; bit < 256; bit++ {
			trotter[m][bit>>6] &^= (C.uint64_t(1) << uint(bit&63))
		}
		energies[m] = evalSlice(&trotter[m])
	}

	bestEnergy := energies[0]
	var evalCount uint64 = uint64(slices)
	var tunnelEvents uint64
	const beta = 1.5

	for step := 0; step < sweeps; step++ {
		s := float64(step) / float64(sweeps)
		gamma := gamma0 * (1.0 - s)
		if gamma < 0.02 {
			gamma = 0.02
		}
		// Ferromagnetic inter-slice coupling J_perp = -0.5/beta * ln(tanh(beta * gamma / M))
		th := math.Tanh(beta * gamma / float64(slices))
		if th < 1e-6 {
			th = 1e-6
		}
		jPerp := -0.5 / beta * math.Log(th)

		for m := 0; m < slices; m++ {
			prevM := (m - 1 + slices) % slices
			nextM := (m + 1) % slices

			v := rng.Intn(n)
			wIdx := v >> 6
			mask := C.uint64_t(1) << uint(v&63)

			oldBit := (trotter[m][wIdx] >> uint(v&63)) & 1
			prevBit := (trotter[prevM][wIdx] >> uint(v&63)) & 1
			nextBit := (trotter[nextM][wIdx] >> uint(v&63)) & 1

			// Flip spin in Trotter slice m
			trotter[m][wIdx] ^= mask
			candE := evalSlice(&trotter[m])
			evalCount++

			// Transverse-field Trotter neighbor energy delta
			newBit := oldBit ^ 1
			oldAlign := int(1^(oldBit^prevBit)) + int(1^(oldBit^nextBit))
			newAlign := int(1^(newBit^prevBit)) + int(1^(newBit^nextBit))
			dTrotter := -jPerp * float64(newAlign-oldAlign)

			dTotal := (float64(candE-energies[m]) / float64(slices)) + dTrotter
			if dTotal <= 0 || rng.Float64() < math.Exp(-beta*dTotal) {
				energies[m] = candE
				if newAlign > oldAlign {
					tunnelEvents++
				}
				if candE < bestEnergy {
					bestEnergy = candE
				}
			} else {
				trotter[m][wIdx] ^= mask
			}
		}
	}

	seal := SealPostQuantumEnvelope(atoms, domainKey)
	if eng != nil {
		atoms = append(atoms, seal)
		_, _ = eng.AppendAtoms(atoms)
	}

	elapsed := time.Since(t0)
	sec := elapsed.Seconds()
	if sec <= 0 {
		sec = 1e-6
	}

	return PIMCReport{
		NumVariables:    n,
		TrotterSlices:   slices,
		BestEnergy:      bestEnergy,
		TunnelingEvents: tunnelEvents,
		TotalSpinEvals:  evalCount,
		SpinEvalsPerSec: float64(evalCount) / sec,
		ElapsedMs:       float64(elapsed.Microseconds()) / 1000.0,
		HyperState:      StatePlasmaSIMD,
		PQCSealSeqID:    seal.SeqID,
	}
}
