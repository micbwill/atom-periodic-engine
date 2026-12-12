package shadow_test

import (
	"path/filepath"
	"testing"

	"atom-periodic-engine/pkg/shadow"
	"atom-periodic-engine/pkg/wal"
)

func TestShadowIngestionAndForwardForecast(t *testing.T) {
	dir := t.TempDir()
	eng, err := wal.OpenAtomEngine(filepath.Join(dir, "hot.wal"), filepath.Join(dir, "cold"), 1<<14, 1<<16, -1)
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	tap := shadow.NewShadowTap(eng, 4096, 256*1024*1024)

	for i := uint64(1); i <= 2000; i++ {
		a := wal.Atom{
			Magic:       0x41544F4D,
			Species:     0x0010,
			ValenceMask: wal.ValenceDurable,
			SeqID:       i,
		}
		if i == 1500 {
			a.Species = 0x00FF // Inject telemetry spike for anomaly detector
		}
		tap.ShadowIn(a)
	}
	tap.Close()

	snap := tap.ForecastAndVerify()
	if snap.ShadowIngested < 2000 || snap.ShadowDropped != 0 {
		t.Fatalf("expected 2000 shadow atoms ingested with 0 drops, got %+v", snap)
	}
	t.Logf("Shadow-Out Telemetry: Ingested=%d | Rate=%.2fM/s | Anomalies=%d | ForwardSegmentHorizon=%.2fh",
		snap.ShadowIngested, snap.IngestRatePerSec/1e6, snap.AnomaliesDetected, snap.HoursToSegmentFull)
}
