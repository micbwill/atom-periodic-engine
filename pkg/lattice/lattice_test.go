package lattice_test

import (
	"os"
	"testing"

	"atom-periodic-engine/pkg/lattice"
	"atom-periodic-engine/pkg/lineage"
	"atom-periodic-engine/pkg/wal"
)

func TestSupraMolecularLatticeDiscoveryAndFormalGate(t *testing.T) {
	cold := t.TempDir()
	hot := cold + "/hot.wal"
	eng, err := wal.OpenAtomEngine(hot, cold, 1<<12, 1<<14, -1)
	if err != nil {
		t.Fatalf("open wal: %v", err)
	}
	defer eng.Close()

	chain := lineage.NewSingleLineageChain([]byte("TEST-LATTICE-GENESIS"), 0x9E3779B97F4A7C15, 0xBF58476D1CE4E5B9)
	cats := []string{"cs.OS", "cs.AR", "cs.SE", "quant-ph", "math-ph", "cs.DC", "cs.DB", "cs.LO", "cs.CR", "cs.CV", "cs.MM"}
	repos := []string{"https://github.com", "https://github.com"}

	rep, err := lattice.DiscoverAndSynthesizeLattices(eng, chain, cats, repos)
	if err != nil {
		t.Fatalf("discover lattices: %v", err)
	}
	if rep.PromotedCount < 5 || rep.HeadSeq == 0 {
		t.Fatalf("expected 5 promoted supra-molecular lattices, got %+v", rep)
	}
	_ = os.Remove(hot)
	t.Logf("Tier-Above-Atom Lattice Synthesis Pass: Promoted=%d/%d | HeadSeq=%d | CRC=%s",
		rep.PromotedCount, rep.DiscoveredCount, rep.HeadSeq, rep.HeadCRC32C)
}
