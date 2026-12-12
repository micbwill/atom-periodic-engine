// Package lineage (shorthand: lin) enforces Universal Atomization and Strict
// Single Causal Lineage: every payload is cut into 64-byte Atomus records, and
// no duplicate SeqID or unchained fork can ever commit without a single parent hash.
package lineage

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"sync"

	"atom-periodic-engine/pkg/crypto"
	"atom-periodic-engine/pkg/wal"
)

var (
	ErrDuplicateAtom   = errors.New("lineage violation: duplicate SeqID rejected (no doubles allowed)")
	ErrBrokenLineage   = errors.New("lineage violation: PrevCRC32C mismatch (unlinked branch rejected)")
	ErrNonContiguous   = errors.New("lineage violation: SeqID must advance by +1 from single parent")
	castagnoliTable    = crc32.MakeTable(crc32.Castagnoli)
)

type SingleLineageChain struct {
	mu      sync.Mutex
	headSeq uint64
	headCRC uint32
	atoms   []wal.Atom
	k0, k1  uint64
}

func NewSingleLineageChain(genesisSeed []byte, k0, k1 uint64) *SingleLineageChain {
	genesisCRC := crc32.Checksum(genesisSeed, castagnoliTable)
	return &SingleLineageChain{
		headSeq: 0,
		headCRC: genesisCRC,
		k0:      k0,
		k1:      k1,
	}
}

func computeAtomCRC(a *wal.Atom) uint32 {
	var buf [36]byte
	binary.LittleEndian.PutUint32(buf[0:4], a.Magic)
	binary.LittleEndian.PutUint16(buf[4:6], a.Species)
	binary.LittleEndian.PutUint16(buf[6:8], a.ValenceMask)
	binary.LittleEndian.PutUint64(buf[8:16], a.SeqID)
	copy(buf[16:36], a.Body[:])
	return crc32.Checksum(buf[:], castagnoliTable)
}

// AtomizeAndCommit cuts any raw payload into 20-byte slices, seals each slice
// into a 64-byte Atomus chained to the single active head, and commits to WAL.
func (c *SingleLineageChain) AtomizeAndCommit(eng *wal.AtomEngine, species uint16, payload []byte) ([]wal.Atom, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if len(payload) == 0 {
		payload = []byte{0}
	}

	const chunkLen = 20
	numChunks := (len(payload) + chunkLen - 1) / chunkLen
	cut := make([]wal.Atom, 0, numChunks)

	for i := 0; i < numChunks; i++ {
		start := i * chunkLen
		end := start + chunkLen
		if end > len(payload) {
			end = len(payload)
		}

		var a wal.Atom
		a.Magic = 0x41544F4D
		a.Species = species
		a.ValenceMask = wal.ValenceDurable | wal.ValenceAccessible
		a.SeqID = c.headSeq + 1
		a.PrevCRC32C = c.headCRC
		copy(a.Body[:], payload[start:end])
		a.CRC32C = computeAtomCRC(&a)
		crypto.SealAtomMAC(c.k0, c.k1, &a)

		c.headSeq = a.SeqID
		c.headCRC = a.CRC32C
		c.atoms = append(c.atoms, a)
		cut = append(cut, a)
	}

	if eng != nil {
		if _, err := eng.AppendAtoms(cut); err != nil {
			return nil, err
		}
	}
	return cut, nil
}

// VerifyAndAppend validates an externally supplied Atom against the single lineage.
// Any duplicate SeqID, gap, or mismatched PrevCRC32C is immediately rejected.
func (c *SingleLineageChain) VerifyAndAppend(a wal.Atom) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if a.SeqID <= c.headSeq {
		return fmt.Errorf("%w: got seq %d, head is %d", ErrDuplicateAtom, a.SeqID, c.headSeq)
	}
	if a.SeqID != c.headSeq+1 {
		return fmt.Errorf("%w: expected seq %d, got %d", ErrNonContiguous, c.headSeq+1, a.SeqID)
	}
	if a.PrevCRC32C != c.headCRC {
		return fmt.Errorf("%w: expected prev_crc 0x%08X, got 0x%08X", ErrBrokenLineage, c.headCRC, a.PrevCRC32C)
	}

	c.headSeq = a.SeqID
	c.headCRC = a.CRC32C
	c.atoms = append(c.atoms, a)
	return nil
}

func (c *SingleLineageChain) Head() (uint64, uint32) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.headSeq, c.headCRC
}
