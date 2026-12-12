package sim_test

import (
	"testing"

	"atom-periodic-engine/pkg/sim"
	"atom-periodic-engine/pkg/wal"
)

func TestDeterministicWorldReproducibility(t *testing.T) {
	in := make([]wal.Atom, 32)
	for i := range in {
		in[i].SeqID = uint64(i + 1)
	}

	w1 := sim.NewDeterministicWorld(0x1337, 0.25)
	w2 := sim.NewDeterministicWorld(0x1337, 0.25)

	out1 := w1.Transmit(in, nil)
	out2 := w2.Transmit(in, nil)

	if len(out1) != len(out2) {
		t.Fatalf("seed divergence: len %d != %d", len(out1), len(out2))
	}
	for i := range out1 {
		if out1[i].SeqID != out2[i].SeqID {
			t.Fatalf("seed divergence at %d: %d != %d", i, out1[i].SeqID, out2[i].SeqID)
		}
	}
}
