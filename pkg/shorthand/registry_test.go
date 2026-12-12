package shorthand_test

import (
	"testing"

	"atom-periodic-engine/pkg/shorthand"
)

func TestShorthandResolverAndCatalog(t *testing.T) {
	cat := shorthand.Catalog()
	if len(cat) < 14 {
		t.Fatalf("expected at least 14 shorthand entries, got %d", len(cat))
	}
	e, err := shorthand.Resolve("hg")
	if err != nil || e.Target != "ca.epistemic/haida-gwaii-sandspit-edge" {
		t.Fatalf("unexpected resolution for hg: %+v (err=%v)", e, err)
	}
}
