package quantum

/*
#cgo CFLAGS: -O3 -mavx2
#cgo LDFLAGS: -lm
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <math.h>

static inline uint64_t xs64_1024(uint64_t *s) {
    uint64_t x = *s;
    x ^= x << 13;
    x ^= x >> 7;
    x ^= x << 17;
    *s = x;
    return x;
}

static inline double rf64_1024(uint64_t *s) {
    return (xs64_1024(s) >> 11) * (1.0 / 9007199254740992.0);
}

// Evaluates O(1) incremental delta-E for flipping spin i across 1,024 qubits (16 x uint64)
// and active signed int16 magnitude bit-planes.
static inline int64_t delta_flip_weighted1024(
    const uint64_t state[16],
    const uint64_t *pos_planes, // [active_bits][1024][16]
    const uint64_t *neg_planes, // [active_bits][1024][16]
    const int32_t linear[1024],
    int active_bits,
    int i,
    uint64_t cur_bit
) {
    int64_t d = (int64_t)linear[i];
    size_t row_off = (size_t)i * 16;
    size_t plane_stride = (size_t)1024 * 16;

    for (int b = 0; b < active_bits; b++) {
        const uint64_t *pp = pos_planes + (size_t)b * plane_stride + row_off;
        const uint64_t *np = neg_planes + (size_t)b * plane_stride + row_off;
        int64_t p_cnt = 0, n_cnt = 0;
        for (int w = 0; w < 16; w++) {
            p_cnt += __builtin_popcountll(state[w] & pp[w]);
            n_cnt += __builtin_popcountll(state[w] & np[w]);
        }
        d += (p_cnt - n_cnt) << b;
    }
    return cur_bit ? -d : d;
}

static void run_pimc_1024_worker(
    uint64_t slices[][16],
    int64_t slice_energies[],
    const uint64_t *pos_planes,
    const uint64_t *neg_planes,
    const int32_t linear[1024],
    int active_bits,
    int n_vars,
    int n_slices,
    int sweeps,
    double beta,
    double gamma_start,
    double gamma_end,
    uint64_t seed,
    int64_t *best_energy,
    uint64_t best_state[16],
    uint64_t *tunnel_flips
) {
    double M = (double)n_slices;
    double ratio = gamma_end / gamma_start;
    uint64_t t_flips = 0;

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

                int64_t d_raw = delta_flip_weighted1024(slices[m], pos_planes, neg_planes, linear, active_bits, i, cur);
                double d_class = (double)d_raw / M;
                double cur_s = 2.0 * (double)cur - 1.0;
                double nbr_s = (2.0 * (double)prv - 1.0) + (2.0 * (double)nxt - 1.0);
                double d_tot = d_class + (2.0 * j_perp * cur_s * nbr_s);

                if (d_tot <= 0.0 || rf64_1024(&seed) < exp(-beta * d_tot)) {
                    slices[m][w] ^= mask;
                    int64_t ne = slice_energies[m] + d_raw;
                    slice_energies[m] = ne;
                    if (ne < *best_energy) {
                        *best_energy = ne;
                        memcpy(best_state, slices[m], 16 * sizeof(uint64_t));
                    }
                }
            }
        }

        int q = (int)(xs64_1024(&seed) % (uint64_t)n_vars);
        int qw = q >> 6;
        int qb = q & 63;
        uint64_t qmask = 1ULL << qb;
        int64_t sum_delta = 0;
        int64_t deltas[32];
        for (int m = 0; m < n_slices; m++) {
            uint64_t cur = (slices[m][qw] >> qb) & 1ULL;
            int64_t d_raw = delta_flip_weighted1024(slices[m], pos_planes, neg_planes, linear, active_bits, q, cur);
            deltas[m] = d_raw;
            sum_delta += d_raw;
        }
        double d_wl = (double)sum_delta / M;
        if (d_wl <= 0.0 || rf64_1024(&seed) < exp(-beta * d_wl)) {
            t_flips++;
            for (int m = 0; m < n_slices; m++) {
                slices[m][qw] ^= qmask;
                int64_t ne = slice_energies[m] + deltas[m];
                slice_energies[m] = ne;
                if (ne < *best_energy) {
                    *best_energy = ne;
                    memcpy(best_state, slices[m], 16 * sizeof(uint64_t));
                }
            }
        }
    }
    *tunnel_flips = t_flips;
}
*/
import "C"

import (
	"fmt"
	"math"
	"math/rand"
	"runtime"
	"sync"
	"time"
)

type PIMC1024Request struct {
	NumVars       int
	TrotterSlices int
	Sweeps        int
	Workers       int
	Beta          float64
	GammaStart    float64
	GammaEnd      float64
	Linear        []int32
	Couplers      [][3]int // [u, v, int16_weight]
	Seed          int64
}

type PIMC1024Report struct {
	BestEnergy      int64
	BestState       [16]uint64
	WorkersUsed     int
	ActiveBitPlanes int
	TunnelingFlips  uint64
	TotalSpinEvals  uint64
	SpinEvalsPerSec float64
	ElapsedMs       float64
}

func RunPIMC1024WeightedMultiCore(req PIMC1024Request) (PIMC1024Report, error) {
	t0 := time.Now()
	if req.NumVars <= 0 || req.NumVars > 1024 {
		return PIMC1024Report{}, fmt.Errorf("pimc_1024: NumVars %d out of range [1..1024]", req.NumVars)
	}
	if req.TrotterSlices <= 0 {
		req.TrotterSlices = 16
	}
	if req.TrotterSlices > 32 {
		req.TrotterSlices = 32
	}
	if req.Sweeps <= 0 {
		req.Sweeps = 100
	}
	if req.Workers <= 0 {
		req.Workers = runtime.NumCPU()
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

	// Determine highest active magnitude bit across all signed int16 couplers
	maxAbs := 0
	for _, c := range req.Couplers {
		w := c[2]
		if w < 0 {
			w = -w
		}
		if w > 32767 {
			w = 32767
		}
		if w > maxAbs {
			maxAbs = w
		}
	}
	activeBits := 1
	for (1 << activeBits) <= maxAbs {
		activeBits++
	}
	if activeBits > 15 {
		activeBits = 15
	}

	planeStride := 1024 * 16
	posPlanes := make([]C.uint64_t, activeBits*planeStride)
	negPlanes := make([]C.uint64_t, activeBits*planeStride)
	var linear [1024]C.int32_t
	for i := 0; i < req.NumVars && i < len(req.Linear); i++ {
		linear[i] = C.int32_t(req.Linear[i])
	}

	// Build symmetric weighted bit-planes so delta_flip_weighted1024 runs in O(1)
	adjMap := make(map[[2]int]int, len(req.Couplers))
	for _, c := range req.Couplers {
		u, v, w := c[0], c[1], c[2]
		if u < 0 || u >= req.NumVars || v < 0 || v >= req.NumVars || u == v || w == 0 {
			continue
		}
		if u > v {
			u, v = v, u
		}
		adjMap[[2]int{u, v}] += w
	}
	for edge, w := range adjMap {
		if w == 0 {
			continue
		}
		u, v := edge[0], edge[1]
		absW := w
		isNeg := false
		if absW < 0 {
			absW = -absW
			isNeg = true
		}
		if absW > 32767 {
			absW = 32767
		}
		for b := 0; b < activeBits; b++ {
			if (absW>>b)&1 == 1 {
				offU := b*planeStride + u*16 + (v >> 6)
				offV := b*planeStride + v*16 + (u >> 6)
				if isNeg {
					negPlanes[offU] |= (C.uint64_t(1) << uint(v&63))
					negPlanes[offV] |= (C.uint64_t(1) << uint(u&63))
				} else {
					posPlanes[offU] |= (C.uint64_t(1) << uint(v&63))
					posPlanes[offV] |= (C.uint64_t(1) << uint(u&63))
				}
			}
		}
	}

	baseSeed := req.Seed
	if baseSeed == 0 {
		baseSeed = 0x51A7E256
	}

	var wg sync.WaitGroup
	var mu sync.Mutex
	globalBestE := int64(math.MaxInt64)
	var globalBestState [16]uint64
	var totalTunnels uint64

	for wID := 0; wID < req.Workers; wID++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			wSeed := uint64(baseSeed) ^ (uint64(worker+1) * 0x9E3779B97F4A7C15)
			rng := rand.New(rand.NewSource(int64(wSeed)))

			var slices [32][16]C.uint64_t
			var energies [32]C.int64_t
			localBestE := C.int64_t(math.MaxInt64)
			var localBestS [16]C.uint64_t

			for m := 0; m < req.TrotterSlices; m++ {
				var e int64
				for i := 0; i < req.NumVars; i++ {
					if rng.Intn(2) == 1 {
						slices[m][i>>6] |= (C.uint64_t(1) << uint(i&63))
						e += int64(linear[i])
					}
				}
				for edge, w := range adjMap {
					u, v := edge[0], edge[1]
					if ((slices[m][u>>6]>>uint(u&63))&1) == 1 && ((slices[m][v>>6]>>uint(v&63))&1) == 1 {
						e += int64(w)
					}
				}
				energies[m] = C.int64_t(e)
				if C.int64_t(e) < localBestE {
					localBestE = C.int64_t(e)
					localBestS = slices[m]
				}
			}

			var tFlips C.uint64_t
			C.run_pimc_1024_worker(
				&slices[0], &energies[0],
				&posPlanes[0], &negPlanes[0], &linear[0],
				C.int(activeBits), C.int(req.NumVars), C.int(req.TrotterSlices), C.int(req.Sweeps),
				C.double(req.Beta), C.double(req.GammaStart), C.double(req.GammaEnd),
				C.uint64_t(wSeed), &localBestE, &localBestS[0], &tFlips,
			)

			mu.Lock()
			totalTunnels += uint64(tFlips)
			if int64(localBestE) < globalBestE {
				globalBestE = int64(localBestE)
				for k := 0; k < 16; k++ {
					globalBestState[k] = uint64(localBestS[k])
				}
			}
			mu.Unlock()
		}(wID)
	}
	wg.Wait()

	elapsedMs := float64(time.Since(t0).Microseconds()) / 1000.0
	if elapsedMs <= 0 {
		elapsedMs = 0.001
	}
	totalEvals := uint64(req.Workers) * uint64(req.NumVars) * uint64(req.TrotterSlices) * uint64(req.Sweeps)
	return PIMC1024Report{
		BestEnergy:      globalBestE,
		BestState:       globalBestState,
		WorkersUsed:     req.Workers,
		ActiveBitPlanes: activeBits,
		TunnelingFlips:  totalTunnels,
		TotalSpinEvals:  totalEvals,
		SpinEvalsPerSec: float64(totalEvals) / (elapsedMs / 1000.0),
		ElapsedMs:       elapsedMs,
	}, nil
}
