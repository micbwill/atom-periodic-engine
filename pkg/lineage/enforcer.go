// Package lineage (shorthand: lin) enforces Universal Atomization and Strict
// Single Causal Lineage with batch-locked zero-contention sealing.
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
	ErrDuplicateAtom = errors.New("lineage violation: duplicate SeqID rejected")
	ErrBrokenLineage = errors.New("lineage violation: PrevCRC32C mismatch")
	ErrNonContiguous = errors.New("lineage violation: SeqID must advance by +1")
	castagnoliTable  = crc32.MakeTable(crc32.Castagnoli)
)

type SingleLineageChain struct {
	mu      sync.Mutex
	headSeq uint64
	headCRC uint32
	k0, k1  uint64
}

func NewSingleLineageChain(genesisSeed []byte, k0, k1 uint64) *SingleLineageChain {
	return &SingleLineageChain{
		headSeq: 0,
		headCRC: crc32.Checksum(genesisSeed, castagnoliTable),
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

func (c *SingleLineageChain) AtomizeAndCommit(eng *wal.AtomEngine, species uint16, payload []byte) ([]wal.Atom, error) {
	if len(payload) == 0 {
		payload = []byte{0}
	}
	const chunkLen = 20
	numChunks := (len(payload) + chunkLen - 1) / chunkLen
	cut := make([]wal.Atom, numChunks)

	for i := 0; i < numChunks; i++ {
		start := i * chunkLen
		end := start + chunkLen
		if end > len(payload) {
			end = len(payload)
		}
		cut[i].Magic = 0x41544F4D
		cut[i].Species = species
		cut[i].ValenceMask = wal.ValenceDurable | wal.ValenceAccessible
		copy(cut[i].Body[:], payload[start:end])
	}

	c.mu.Lock()
	seq := c.headSeq
	prevCRC := c.headCRC
	for i := range cut {
		seq++
		cut[i].SeqID = seq
		cut[i].PrevCRC32C = prevCRC
		crc := computeAtomCRC(&cut[i])
		cut[i].CRC32C = crc
		crypto.SealAtomMAC(c.k0, c.k1, &cut[i])
		prevCRC = crc
	}
	c.headSeq = seq
	c.headCRC = prevCRC
	c.mu.Unlock()

	if eng != nil {
		if _, err := eng.AppendAtoms(cut); err != nil {
			return nil, err
		}
	}
	return cut, nil
}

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
	return nil
}

func (c *SingleLineageChain) Head() (uint64, uint32) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.headSeq, c.headCRC
}
