package quantum

/*
#include <stdint.h>

static inline int64_t eval_bitpacked_qubo64(uint64_t state, const uint64_t *adj_masks, const int32_t *linear_weights, int n_vars) {
    int64_t energy = 0;
    for (int i = 0; i < n_vars; i++) {
        if ((state >> i) & 1ULL) {
            energy += (int64_t)linear_weights[i];
            uint64_t coupled = state & adj_masks[i];
            energy += (int64_t)__builtin_popcountll(coupled);
        }
    }
    return energy;
}
*/
import "C"

import (
	"math"
	"math/rand"

	"atom-periodic-engine/pkg/wal"
)

type HyperAnnealRequest struct {
	NumVariables  int            `json:"num_variables"`
	NumReplicas   int            `json:"num_replicas"`
	Sweeps        int            `json:"sweeps"`
	ReversePauseS float64        `json:"reverse_pause_s"`
	WarmStartMask uint64         `json:"warm_start_mask"`
	Chains        [][]int        `json:"chains"`
	Couplings     []QUBOCoupling `json:"couplings"`
}

type HyperAnnealReport struct {
	BestEnergy         int64      `json:"best_energy"`
	BestStateMask      uint64     `json:"best_state_mask"`
	ReplicasSimulated  int        `json:"replicas_simulated"`
	ReplicaSwaps       int        `json:"replica_swaps"`
	ChainBreakFraction float64    `json:"chain_break_fraction"`
	AnnealProtocol     string     `json:"anneal_protocol"`
	HyperState         HyperState `json:"hyper_state"`
	PQCSealSeqID       uint64     `json:"pqc_seal_seq_id"`
}

func EvaluateBitpacked64(state uint64, adjMasks []uint64, linear []int32, nVars int) int64 {
	if nVars <= 0 || nVars > 64 {
		return 0
	}
	return int64(C.eval_bitpacked_qubo64(
		C.uint64_t(state),
		(*C.uint64_t)(&adjMasks[0]),
		(*C.int32_t)(&linear[0]),
		C.int(nVars),
	))
}

func VerifyPegasusChains(stateMask uint64, chains [][]int) float64 {
	if len(chains) == 0 {
		return 0.0
	}
	broken := 0
	for _, chain := range chains {
		if len(chain) <= 1 {
			continue
		}
		firstBit := (stateMask >> uint(chain[0])) & 1
		for _, q := range chain[1:] {
			if ((stateMask >> uint(q)) & 1) != firstBit {
				broken++
				break
			}
		}
	}
	return float64(broken) / float64(len(chains))
}

func RunHyperAnnealer(eng *wal.AtomEngine, req HyperAnnealRequest, domainKey []byte) HyperAnnealReport {
	n := req.NumVariables
	if n <= 0 {
		n = 8
	}
	if n > 64 {
		n = 64
	}
	replicas := req.NumReplicas
	if replicas < 2 {
		replicas = 4
	}
	sweeps := req.Sweeps
	if sweeps <= 0 {
		sweeps = 500
	}

	adj := make([]uint64, 64)
	linear := make([]int32, 64)
	atoms := make([]wal.Atom, 0, len(req.Couplings)+1)

	for idx, c := range req.Couplings {
		atoms = append(atoms, EncodeQUBOAtom(uint64(idx+1), c))
		if int(c.VarI) >= n || int(c.VarJ) >= n {
			continue
		}
		if c.VarI == c.VarJ {
			linear[c.VarI] += int32(math.Round(c.Weight))
		} else if c.Weight > 0 {
			i, j := c.VarI, c.VarJ
			if i > j {
				i, j = j, i
			}
			adj[i] |= (1 << j)
		}
	}

	rng := rand.New(rand.NewSource(20261212))
	states := make([]uint64, replicas)
	energies := make([]int64, replicas)
	temps := make([]float64, replicas)

	protocol := "PARALLEL_TEMPERING_FORWARD"
	if req.ReversePauseS > 0.0 && req.ReversePauseS < 1.0 {
		protocol = "REVERSE_ANNEAL_WARM_START"
	}

	for r := 0; r < replicas; r++ {
		temps[r] = 0.25 + float64(r)*0.75
		if protocol == "REVERSE_ANNEAL_WARM_START" {
			st := req.WarmStartMask
			flips := int(float64(n) * (1.0 - req.ReversePauseS) * 0.5)
			for f := 0; f < flips; f++ {
				st ^= (1 << uint(rng.Intn(n)))
			}
			states[r] = st
		} else {
			states[r] = rng.Uint64() & ((uint64(1) << uint(n)) - 1)
		}
		energies[r] = EvaluateBitpacked64(states[r], adj, linear, n)
	}

	bestState := states[0]
	bestEnergy := energies[0]
	swaps := 0

	for s := 0; s < sweeps; s++ {
		for r := 0; r < replicas; r++ {
			bit := uint(rng.Intn(n))
			cand := states[r] ^ (uint64(1) << bit)
			candE := EvaluateBitpacked64(cand, adj, linear, n)
			delta := float64(candE - energies[r])
			if delta <= 0 || rng.Float64() < math.Exp(-delta/temps[r]) {
				states[r] = cand
				energies[r] = candE
				if candE < bestEnergy {
					bestEnergy = candE
					bestState = cand
				}
			}
		}
		if s%10 == 0 {
			for r := 0; r < replicas-1; r++ {
				dBeta := (1.0 / temps[r]) - (1.0 / temps[r+1])
				dE := float64(energies[r+1] - energies[r])
				if dBeta*dE >= 0 || rng.Float64() < math.Exp(dBeta*dE) {
					states[r], states[r+1] = states[r+1], states[r]
					energies[r], energies[r+1] = energies[r+1], energies[r]
					swaps++
				}
			}
		}
	}

	seal := SealPostQuantumEnvelope(atoms, domainKey)
	if eng != nil {
		atoms = append(atoms, seal)
		_, _ = eng.AppendAtoms(atoms)
	}

	return HyperAnnealReport{
		BestEnergy:         bestEnergy,
		BestStateMask:      bestState,
		ReplicasSimulated:  replicas,
		ReplicaSwaps:       swaps,
		ChainBreakFraction: VerifyPegasusChains(bestState, req.Chains),
		AnnealProtocol:     protocol,
		HyperState:         StatePlasmaSIMD,
		PQCSealSeqID:       seal.SeqID,
	}
}
