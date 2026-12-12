package agentbus_test

import (
	"path/filepath"
	"testing"

	"atom-periodic-engine/pkg/agentbus"
	"atom-periodic-engine/pkg/wal"
)

func TestAgenticRDHumanInTheLoopGate(t *testing.T) {
	dir := t.TempDir()
	eng, err := wal.OpenAtomEngine(filepath.Join(dir, "hot.wal"), filepath.Join(dir, "cold"), 1<<12, 1<<14, -1)
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	bus := agentbus.NewOrchestrator(eng, 0x1111, 0x2222)

	// 1. Low-risk telemetry scan auto-executes
	p1 := bus.Propose("CalibrationAgent-01", "VERIFY_SWITCH_DEBOUNCE", "bench-burnaby-01", 15)
	if p1.Status != "auto_executed" {
		t.Fatalf("expected auto_executed for low risk, got %s", p1.Status)
	}

	// 2. High-risk molecule hot-swap requires explicit operator HITL approval
	p2 := bus.Propose("FabricSynthesizerAgent", "SYNTHESIZE_MOLECULE", "ca.epistemic/smart-grid-substation", 75)
	if p2.Status != "pending_hitl" {
		t.Fatalf("expected pending_hitl for high risk, got %s", p2.Status)
	}

	decided, err := bus.Decide(p2.ID, true)
	if err != nil || decided.Status != "approved" {
		t.Fatalf("expected approved status, got %+v (err=%v)", decided, err)
	}
}
