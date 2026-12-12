package quantum

import (
	"crypto/sha512"
	"encoding/binary"

	"atom-periodic-engine/pkg/wal"
)

const (
	SpeciesPQCLatticeSeal = 0x9001
	SpeciesQPUJobDispatch = 0x9002
	SpeciesHyperWavefront = 0x9003
)

type HyperState string

const (
	StateBase       HyperState = "BASE_SCALAR"
	StateSuperfluid HyperState = "SUPERFLUID_DMA"
	StatePlasmaSIMD HyperState = "PLASMA_WAVEFRONT"
)

func SealPostQuantumEnvelope(atoms []wal.Atom, domainKey []byte) wal.Atom {
	h := sha512.New()
	h.Write(domainKey)
	var hdr [16]byte
	for i := range atoms {
		binary.LittleEndian.PutUint64(hdr[0:8], atoms[i].SeqID)
		binary.LittleEndian.PutUint32(hdr[8:12], atoms[i].CRC32C)
		binary.LittleEndian.PutUint32(hdr[12:16], uint32(atoms[i].Species))
		h.Write(hdr[:])
		h.Write(atoms[i].Body[:])
	}
	digest := h.Sum(nil)

	var seal wal.Atom
	seal.Magic = 0x41544F4D
	seal.Species = SpeciesPQCLatticeSeal
	seal.ValenceMask = wal.ValenceDurable | wal.ValenceFederated
	if len(atoms) > 0 {
		seal.SeqID = atoms[len(atoms)-1].SeqID + 1
	}
	copy(seal.Body[:], digest[:20])
	seal.CRC32C = binary.LittleEndian.Uint32(digest[20:24])
	return seal
}
