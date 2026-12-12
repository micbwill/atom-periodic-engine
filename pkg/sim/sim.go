package sim

import (
	"math/rand"

	"atom-periodic-engine/pkg/wal"
)

type DeterministicWorld struct {
	Seed       int64
	TickNs     uint64
	DropProb   float64
	ReorderBuf []wal.Atom
	rng        *rand.Rand
}

func NewDeterministicWorld(seed int64, dropProb float64) *DeterministicWorld {
	return &DeterministicWorld{
		Seed:       seed,
		TickNs:     1_000_000,
		DropProb:   dropProb,
		ReorderBuf: make([]wal.Atom, 0, 64),
		rng:        rand.New(rand.NewSource(seed)),
	}
}

func (w *DeterministicWorld) AdvanceTick(deltaNs uint64) uint64 {
	w.TickNs += deltaNs
	return w.TickNs
}

func (w *DeterministicWorld) Transmit(in []wal.Atom, out []wal.Atom) []wal.Atom {
	out = out[:0]
	for i := range in {
		if w.DropProb > 0 && w.rng.Float64() < w.DropProb {
			continue
		}
		out = append(out, in[i])
	}
	if len(out) > 1 {
		w.rng.Shuffle(len(out), func(i, j int) {
			out[i], out[j] = out[j], out[i]
		})
	}
	return out
}
