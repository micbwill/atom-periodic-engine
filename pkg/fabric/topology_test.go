package fabric_test

import (
	"testing"

	"atom-periodic-engine/pkg/fabric"
	"atom-periodic-engine/pkg/molecules"
)

func TestBCSovereignFabricTopology(t *testing.T) {
	syn := molecules.NewSynthesizer()
	fab, err := fabric.BuildBritishColumbiaFabric(syn)
	if err != nil {
		t.Fatal(err)
	}
	if len(fab.Clusters) != 3 || len(fab.Links) != 2 {
		t.Fatalf("unexpected fabric topology: %+v", fab)
	}
	raw, err := fab.TopologyJSON()
	if err != nil || len(raw) == 0 {
		t.Fatal("failed to serialize fabric topology JSON")
	}
	t.Logf("Verified Sovereign Fabric (%s) across %d clusters", fab.Name, len(fab.Clusters))
}
