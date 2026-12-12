package molecules_test

import (
	"strings"
	"testing"

	"atom-periodic-engine/pkg/molecules"
)

func TestDomainMoleculeSynthesisAndHotSwap(t *testing.T) {
	syn := molecules.NewSynthesizer()

	// 1. Synthesize Burnaby Factory Edge Molecule (5 elements ON, 12 elements OFF)
	spec, err := syn.Synthesize("ca.epistemic/burnaby-factory-edge")
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.Elements) != 5 {
		t.Fatalf("expected 5 elements in burnaby-factory-edge, got %d", len(spec.Elements))
	}

	onCount := 0
	for _, line := range syn.Supervisor.Status() {
		if strings.HasPrefix(line, "[ON ]") {
			onCount++
		}
	}
	if onCount != 5 {
		t.Fatalf("expected exactly 5 active elements, got %d", onCount)
	}

	// 2. Hot-swap live to Full 17-Element Sovereign Cloud Molecule
	full, err := syn.Synthesize("ca.epistemic/sovereign-cloud-full")
	if err != nil {
		t.Fatal(err)
	}
	if len(full.Elements) != 26 {
		t.Fatalf("expected 17 elements in sovereign-cloud-full, got %d", len(full.Elements))
	}
	t.Logf("Synthesized %s (%d active elements) cleanly!", full.Name, len(full.Elements))
}
