package corridors

import (
	"encoding/binary"
	"fmt"

	"atom-periodic-engine/pkg/crypto"
	"atom-periodic-engine/pkg/quantum"
	"atom-periodic-engine/pkg/wal"
)

const (
	SpeciesRailPTC           = 0xC101
	SpeciesAeroADSB          = 0xC102
	SpeciesMaritimeAIS       = 0xC103
	SpeciesPhasedRadar       = 0xC104
	SpeciesIntermodalCustody = 0xC105
)

type RailFrame struct {
	TrainID     uint32
	MilepostMm  uint32
	SpeedCmSec  uint32
	BrakeActive uint32
}

type AeroFrame struct {
	ICAO24  uint32
	LatE7   int32
	LonE7   int32
	AltFeet int32
	Squawk  uint16
}

type MaritimeFrame struct {
	MMSI         uint32
	BerthID      uint32
	ContainerTEU uint32
	DraftCm      uint32
}

type RadarTrack struct {
	ArrayID      uint32
	AzimuthMdeg  uint32
	RangeCm      uint32
	DopplerCmSec int32
}

func EncodeRailAtom(seqID, deadlineTSC uint64, f RailFrame) wal.Atom {
	var a wal.Atom
	a.Magic = 0x41544F4D
	a.Species = SpeciesRailPTC
	a.ValenceMask = wal.ValenceDurable | wal.ValenceFederated | wal.ValenceFuseShed
	a.SeqID = seqID
	a.DeadlineTSC = deadlineTSC
	binary.LittleEndian.PutUint32(a.Body[0:4], f.TrainID)
	binary.LittleEndian.PutUint32(a.Body[4:8], f.MilepostMm)
	binary.LittleEndian.PutUint32(a.Body[8:12], f.SpeedCmSec)
	binary.LittleEndian.PutUint32(a.Body[12:16], f.BrakeActive)
	return a
}

func EncodeAeroADSBAtom(seqID, deadlineTSC uint64, f AeroFrame) wal.Atom {
	var a wal.Atom
	a.Magic = 0x41544F4D
	a.Species = SpeciesAeroADSB
	a.ValenceMask = wal.ValenceDurable | wal.ValenceAccessible | wal.ValenceFuseShed
	a.SeqID = seqID
	a.DeadlineTSC = deadlineTSC
	binary.LittleEndian.PutUint32(a.Body[0:4], f.ICAO24)
	binary.LittleEndian.PutUint32(a.Body[4:8], uint32(f.LatE7))
	binary.LittleEndian.PutUint32(a.Body[8:12], uint32(f.LonE7))
	binary.LittleEndian.PutUint32(a.Body[12:16], uint32(f.AltFeet))
	binary.LittleEndian.PutUint16(a.Body[16:18], f.Squawk)
	return a
}

func EncodeMaritimeAISAtom(seqID uint64, f MaritimeFrame) wal.Atom {
	var a wal.Atom
	a.Magic = 0x41544F4D
	a.Species = SpeciesMaritimeAIS
	a.ValenceMask = wal.ValenceDurable | wal.ValenceFederated | wal.ValenceAccessible
	a.SeqID = seqID
	binary.LittleEndian.PutUint32(a.Body[0:4], f.MMSI)
	binary.LittleEndian.PutUint32(a.Body[4:8], f.BerthID)
	binary.LittleEndian.PutUint32(a.Body[8:12], f.ContainerTEU)
	binary.LittleEndian.PutUint32(a.Body[12:16], f.DraftCm)
	return a
}

func EncodeRadarTrackAtom(seqID, deadlineTSC uint64, r RadarTrack) wal.Atom {
	var a wal.Atom
	a.Magic = 0x41544F4D
	a.Species = SpeciesPhasedRadar
	a.ValenceMask = wal.ValenceDurable | wal.ValenceFuseShed
	a.SeqID = seqID
	a.DeadlineTSC = deadlineTSC
	binary.LittleEndian.PutUint32(a.Body[0:4], r.ArrayID)
	binary.LittleEndian.PutUint32(a.Body[4:8], r.AzimuthMdeg)
	binary.LittleEndian.PutUint32(a.Body[8:12], r.RangeCm)
	binary.LittleEndian.PutUint32(a.Body[12:16], uint32(r.DopplerCmSec))
	return a
}

type CorridorAuditReport struct {
	AcceptedFrames   int    `json:"accepted_frames"`
	ExpiredShedCount int    `json:"expired_shed_count"`
	PQCWaybillSeqID  uint64 `json:"pqc_waybill_seq_id"`
	CorridorName     string `json:"corridor_name"`
}

func IngestCorridorStream(eng *wal.AtomEngine, corridorName string, atoms []wal.Atom, currentTSC, k0, k1 uint64) (CorridorAuditReport, error) {
	valid := make([]wal.Atom, 0, len(atoms)+1)
	shed := 0

	for i := range atoms {
		if atoms[i].DeadlineTSC > 0 && currentTSC > atoms[i].DeadlineTSC {
			shed++
			continue
		}
		crypto.SealAtomMAC(k0, k1, &atoms[i])
		valid = append(valid, atoms[i])
	}

	if len(valid) == 0 {
		return CorridorAuditReport{ExpiredShedCount: shed, CorridorName: corridorName}, fmt.Errorf("all corridor frames expired")
	}

	pqcWaybill := quantum.SealPostQuantumEnvelope(valid, []byte("CA-CORRIDOR-CUSTODY-"+corridorName))
	pqcWaybill.Species = SpeciesIntermodalCustody
	valid = append(valid, pqcWaybill)

	if eng != nil {
		if _, err := eng.AppendAtoms(valid); err != nil {
			return CorridorAuditReport{}, err
		}
	}

	return CorridorAuditReport{
		AcceptedFrames:   len(valid) - 1,
		ExpiredShedCount: shed,
		PQCWaybillSeqID:  pqcWaybill.SeqID,
		CorridorName:     corridorName,
	}, nil
}
