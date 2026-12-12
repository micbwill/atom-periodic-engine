package corridors_test

import (
	"path/filepath"
	"testing"

	"atom-periodic-engine/pkg/corridors"
	"atom-periodic-engine/pkg/wal"
)

func TestTransCanadaMultiModalCorridorPipeline(t *testing.T) {
	dir := t.TempDir()
	eng, err := wal.OpenAtomEngine(filepath.Join(dir, "hot.wal"), filepath.Join(dir, "cold"), 1<<12, 1<<14, -1)
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	const nowTSC uint64 = 1_000_000
	stream := []wal.Atom{
		corridors.EncodeMaritimeAISAtom(1, corridors.MaritimeFrame{MMSI: 316001234, BerthID: 7, ContainerTEU: 4200, DraftCm: 1350}),
		corridors.EncodeRailAtom(2, nowTSC+50_000, corridors.RailFrame{TrainID: 8801, MilepostMm: 142500000, SpeedCmSec: 2200, BrakeActive: 0}),
		corridors.EncodeAeroADSBAtom(3, nowTSC+10_000, corridors.AeroFrame{ICAO24: 0xC01234, LatE7: 491947000, LonE7: -1231792000, AltFeet: 3200, Squawk: 1200}),
		corridors.EncodeRadarTrackAtom(4, nowTSC-500, corridors.RadarTrack{ArrayID: 1, AzimuthMdeg: 270000, RangeCm: 4500000, DopplerCmSec: -1450}),
	}

	rep, err := corridors.IngestCorridorStream(eng, "PORT-VAN-YVR-RAIL-CORRIDOR", stream, nowTSC, 0x1111, 0x2222)
	if err != nil {
		t.Fatal(err)
	}
	if rep.AcceptedFrames != 3 || rep.ExpiredShedCount != 1 {
		t.Fatalf("expected 3 accepted frames and 1 stale radar frame shed, got %+v", rep)
	}
}
