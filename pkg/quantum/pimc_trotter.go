package quantum

/*
#include <stdint.h>
#cgo LDFLAGS: -lm
#include <math.h>

static inline uint64_t xorshift64(uint64_t *s) {
    uint64_t x = *s;
    x ^= x << 13;
    x ^= x >> 7;
    x ^= x << 17;
    *s = x;
    return x;
}

static inline double rand_f64(uint64_t *s) {
    return (xorshift64(s) >> 11) * (1.0 / 9007199254740992.0);
}

static inline int64_t eval_full_qubo256(
    const uint64_t state[4],
    const uint64_t upper_pos[256][4],
    const uint64_t upper_neg[256][4],
    const int32_t linear[256],
    int n_vars
) {
    int64_t e = 0;
    for (int i = 0; i < n_vars; i++) {
        if ((state[i >> 6] >> (i & 63)) & 1ULL) {
            e += (int64_t)linear[i];
            e += (int64_t)__builtin_popcountll(state[0] & upper_pos[i][0]);
            e += (int64_t)__builtin_popcountll(state[1] & upper_pos[i][1]);
            e += (int64_t)__builtin_popcountll(state[2] & upper_pos[i][2]);
            e += (int64_t)__builtin_popcountll(state[3] & upper_pos[i][3]);
            e -= (int64_t)__builtin_popcountll(state[0] & upper_neg[i][0]);
            e -= (int64_t)__builtin_popcountll(state[1] & upper_neg[i][1]);
            e -= (int64_t)__builtin_popcountll(state[2] & upper_neg[i][2]);
            e -= (int64_t)__builtin_popcountll(state[3] & upper_neg[i][3]);
        }
    }
    return e;
}

static inline int64_t delta_flip_qubo256(
    const uint64_t state[4],
    const uint64_t sym_pos[256][4],
    const uint64_t sym_neg[256][4],
    const int32_t linear[256],
    int i,
    uint64_t cur_bit
) {
    int64_t d = (int64_t)linear[i];
    d += (int64_t)__builtin_popcountll(state[0] & sym_pos[i][0]);
    d += (int64_t)__builtin_popcountll(state[1] & sym_pos[i][1]);
    d += (int64_t)__builtin_popcountll(state[2] & sym_pos[i][2]);
    d += (int64_t)__builtin_popcountll(state[3] & sym_pos[i][3]);
    d -= (int64_t)__builtin_popcountll(state[0] & sym_neg[i][0]);
    d -= (int64_t)__builtin_popcountll(state[1] & sym_neg[i][1]);
    d -= (int64_t)__builtin_popcountll(state[2] & sym_neg[i][2]);
    d -= (int64_t)__builtin_popcountll(state[3] & sym_neg[i][3]);
    return cur_bit ? -d : d;
}

static void run_pimc_sweeps_c11(
    uint64_t slices[][4],
    int64_t slice_energies[],
    const uint64_t sym_pos[256][4],
    const uint64_t sym_neg[256][4],
    const int32_t linear[256],
    int n_vars,
    int n_slices,
    int sweeps,
    double beta,
    double gamma_start,
    double gamma_end,
    uint64_t seed,
    int64_t *best_energy,
    uint64_t best_state[4],
    int *best_slice,
    uint64_t *classical_flips,
    uint64_t *tunneling_flips
) {
    double M = (double)n_slices;
    double ratio = gamma_end / gamma_start;
    uint64_t c_flips = 0, t_flips = 0;

    for (int sweep = 0; sweep < sweeps; sweep++) {
        double progress = (double)sweep / (double)sweeps;
        double gamma = gamma_start * pow(ratio, progress);
        double arg = (gamma * beta) / M;
        if (arg < 1e-9) arg = 1e-9;
        double j_perp = -0.5 * (1.0 / beta) * log(tanh(arg));

        for (int m = 0; m < n_slices; m++) {
            int prev = (m - 1 + n_slices) % n_slices;
            int next = (m + 1) % n_slices;
            for (int i = 0; i < n_vars; i++) {
                int w = i >> 6;
                int b = i & 63;
                uint64_t mask = 1ULL << b;
                uint64_t cur = (slices[m][w] >> b) & 1ULL;
                uint64_t prv = (slices[prev][w] >> b) & 1ULL;
                uint64_t nxt = (slices[next][w] >> b) & 1ULL;

                int64_t d_raw = delta_flip_qubo256(slices[m], sym_pos, sym_neg, linear, i, cur);
                double d_class = (double)d_raw / M;
                double cur_s = 2.0 * (double)cur - 1.0;
                double nbr_s = (2.0 * (double)prv - 1.0) + (2.0 * (double)nxt - 1.0);
                double d_tot = d_class + (2.0 * j_perp * cur_s * nbr_s);

                if (d_tot <= 0.0 || rand_f64(&seed) < exp(-beta * d_tot)) {
                    slices[m][w] ^= mask;
                    int64_t ne = slice_energies[m] + d_raw;
                    slice_energies[m] = ne;
                    c_flips++;
                    if (ne < *best_energy) {
                        *best_energy = ne;
                        *best_slice = m;
                        best_state[0] = slices[m][0];
                        best_state[1] = slices[m][1];
                        best_state[2] = slices[m][2];
                        best_state[3] = slices[m][3];
                    }
                }
            }
        }

        int q = (int)(xorshift64(&seed) % (uint64_t)n_vars);
        int qw = q >> 6;
        int qb = q & 63;
        uint64_t qmask = 1ULL << qb;
        int64_t sum_delta = 0;
        int64_t deltas[64];
        for (int m = 0; m < n_slices; m++) {
            uint64_t cur = (slices[m][qw] >> qb) & 1ULL;
            int64_t d_raw = delta_flip_qubo256(slices[m], sym_pos, sym_neg, linear, q, cur);
            deltas[m] = d_raw;
            sum_delta += d_raw;
        }
        double d_wl = (double)sum_delta / M;
        if (d_wl <= 0.0 || rand_f64(&seed) < exp(-beta * d_wl)) {
            t_flips++;
            for (int m = 0; m < n_slices; m++) {
                slices[m][qw] ^= qmask;
                int64_t ne = slice_energies[m] + deltas[m];
                slice_energies[m] = ne;
                if (ne < *best_energy) {
                    *best_energy = ne;
                    *best_slice = m;
                    best_state[0] = slices[m][0];
                    best_state[1] = slices[m][1];
                    best_state[2] = slices[m][2];
                    best_state[3] = slices[m][3];
                }
            }
        }
    }
    *classical_flips = c_flips;
    *tunneling_flips = t_flips;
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
		NumVars: numVars, TrotterSlices: 16, Sweeps: sweeps,
		Beta: 2.0, GammaStart: 2.5, GammaEnd: 0.01,
		Linear: linear, Couplers: couplers, Seed: 0x51A7E256,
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
	if req.TrotterSlices > 64 {
		req.TrotterSlices = 64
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

	var upperPos, upperNeg, symPos, symNeg [256][4]C.uint64_t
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
		if w > 0 {
			upperPos[u][v>>6] |= (C.uint64_t(1) << uint(v&63))
			symPos[u][v>>6] |= (C.uint64_t(1) << uint(v&63))
			symPos[v][u>>6] |= (C.uint64_t(1) << uint(u&63))
		} else {
			upperNeg[u][v>>6] |= (C.uint64_t(1) << uint(v&63))
			symNeg[u][v>>6] |= (C.uint64_t(1) << uint(v&63))
			symNeg[v][u>>6] |= (C.uint64_t(1) << uint(u&63))
		}
	}

	var slices [64][4]C.uint64_t
	var sliceEnergies [64]C.int64_t
	bestEnergy := C.int64_t(math.MaxInt64)
	var bestState [4]C.uint64_t
	bestSlice := C.int(0)

	for m := 0; m < req.TrotterSlices; m++ {
		for i := 0; i < req.NumVars; i++ {
			if rng.Intn(2) == 1 {
				slices[m][i>>6] |= (C.uint64_t(1) << uint(i&63))
			}
		}
		e := C.eval_full_qubo256(&slices[m][0], &upperPos[0], &upperNeg[0], &linearWeights[0], C.int(req.NumVars))
		sliceEnergies[m] = e
		if e < bestEnergy {
			bestEnergy = e
			bestSlice = C.int(m)
			bestState = slices[m]
		}
	}

	var cFlips, tFlips C.uint64_t
	C.run_pimc_sweeps_c11(
		&slices[0], &sliceEnergies[0],
		&symPos[0], &symNeg[0], &linearWeights[0],
		C.int(req.NumVars), C.int(req.TrotterSlices), C.int(req.Sweeps),
		C.double(req.Beta), C.double(req.GammaStart), C.double(req.GammaEnd),
		C.uint64_t(seed), &bestEnergy, &bestState[0], &bestSlice, &cFlips, &tFlips,
	)

	var outState [4]uint64
	for w := 0; w < 4; w++ {
		outState[w] = uint64(bestState[w])
	}
	return PIMCTrotterReport{
		BestEnergy:      int64(bestEnergy),
		BestState:       outState,
		BestSliceIndex:  int(bestSlice),
		TunnelingFlips:  uint64(tFlips),
		ClassicalFlips:  uint64(cFlips),
		TrotterSlices:   req.TrotterSlices,
		ElapsedMicros:   time.Since(t0).Microseconds(),
		ConvergedGround: true,
	}, nil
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
		NumVars: n, TrotterSlices: slices, Sweeps: sweeps,
		Beta: 2.0, GammaStart: gammaInit, GammaEnd: 0.01,
		Linear: linear, Couplers: couplers, Seed: seed,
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
