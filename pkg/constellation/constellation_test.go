package constellation_test

import (
	"os"
	"testing"

	"atom-periodic-engine/pkg/constellation"
	"atom-periodic-engine/pkg/lineage"
	"atom-periodic-engine/pkg/wal"
)

func TestTier4ConstellationFusionAndQuantumRouting(t *testing.T) {
	cold := t.TempDir()
	hot := cold + "/hot.wal"
	eng, err := wal.OpenAtomEngine(hot, cold, 1<<12, 1<<14, -1)
	if err != nil {
		t.Fatalf("open wal: %v", err)
	}
	defer eng.Close()

	chain := lineage.NewSingleLineageChain([]byte("TEST-TIER4-CONSTELLATION"), 0x9E3779B97F4A7C15, 0xBF58476D1CE4E5B9)
	rep, err := constellation.ExecuteTier4Constellation(eng, chain, 61103)
	if err != nil {
		t.Fatalf("execute tier4 constellation: %v", err)
	}
	if len(rep.ActiveNodes) != 5 || rep.HeadSeq == 0 {
		t.Fatalf("unexpected constellation report: %+v", rep)
	}
	_ = os.Remove(hot)
	t.Logf("Tier-4 Constellation Pass: Nodes=%d | QEnergy=%d | Tunnels=%d | Sig=%s | HeadSeq=%d | CRC=%s",
		len(rep.ActiveNodes), rep.QuantumEnergy, rep.QuantumTunneling, rep.FusedSignature, rep.HeadSeq, rep.HeadCRC32C)
}
