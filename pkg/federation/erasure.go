package federation

import (
	"bytes"
	"encoding/binary"
	"math/rand"
	"net"
	"sync/atomic"

	"atom-periodic-engine/pkg/wal"
)

const (
	GroupDataCount   = 16
	SpeciesParity    = 0xFF01
	ParityFrameMagic = 0x41544F4D
)

// BuildParityAtom computes an XOR erasure shard across a 16-Atom group.
func BuildParityAtom(group []wal.Atom, groupID uint64) wal.Atom {
	var p wal.Atom
	p.Magic = ParityFrameMagic
	p.Species = SpeciesParity
	p.ValenceMask = wal.ValenceFederated
	p.SeqID = groupID
	for i := range group {
		p.HLCPhysicalNs ^= group[i].HLCPhysicalNs
		p.WrapEpoch ^= group[i].WrapEpoch
		p.PrevCRC32C ^= group[i].PrevCRC32C
		for b := 0; b < 20; b++ {
			p.Body[b] ^= group[i].Body[b]
		}
	}
	return p
}

// BroadcastWithErasure sends 16 data Atoms + 1 Parity Atom per FEC block, optionally injecting packet drops.
func BroadcastWithErasure(conn *net.UDPConn, target *net.UDPAddr, atoms []wal.Atom, dropRate float64, rng *rand.Rand) (sent, dropped int) {
	var groupID uint64
	for offset := 0; offset+GroupDataCount <= len(atoms); offset += GroupDataCount {
		groupID++
		chunk := atoms[offset : offset+GroupDataCount]
		parity := BuildParityAtom(chunk, groupID)

		// Send 16 data Atoms + 1 parity Atom as individual 64B UDP frames
		for i := 0; i <= GroupDataCount; i++ {
			var frame wal.Atom
			if i < GroupDataCount {
				frame = chunk[i]
				frame.SeqID = (groupID << 8) | uint64(i) // Encode groupID + slot index (0..15)
			} else {
				frame = parity
				frame.SeqID = (groupID << 8) | GroupDataCount // Slot 16 = Parity
			}

			if dropRate > 0 && rng != nil && rng.Float64() < dropRate {
				dropped++
				continue
			}

			var buf bytes.Buffer
			_ = binary.Write(&buf, binary.LittleEndian, &frame)
			_, _ = conn.WriteToUDP(buf.Bytes(), target)
			sent++
		}
	}
	return sent, dropped
}

type fecBucket struct {
	received [GroupDataCount + 1]bool
	atoms    [GroupDataCount + 1]wal.Atom
	count    int
	flushed  bool
}

// ListenWithErasureRecovery reconstructs single-packet drops per 16-Atom FEC group in real time.
func ListenWithErasureRecovery(conn *net.UDPConn, replica *wal.AtomEngine, recoveredAtoms *atomic.Uint64, stop <-chan struct{}) {
	pkt := make([]byte, 128)
	buckets := make(map[uint64]*fecBucket)

	for {
		select {
		case <-stop:
			return
		default:
			n, _, err := conn.ReadFromUDP(pkt)
			if err != nil || n < 64 {
				continue
			}
			var a wal.Atom
			if err := binary.Read(bytes.NewReader(pkt[:64]), binary.LittleEndian, &a); err != nil || a.Magic != ParityFrameMagic {
				continue
			}

			groupID := a.SeqID >> 8
			slot := int(a.SeqID & 0xFF)
			if slot > GroupDataCount {
				continue
			}

			b, ok := buckets[groupID]
			if !ok {
				b = &fecBucket{}
				buckets[groupID] = b
			}
			if b.flushed || b.received[slot] {
				continue
			}

			b.received[slot] = true
			b.atoms[slot] = a
			b.count++

			// Trigger commit as soon as any 16 of 17 frames arrive (zero retransmission RTT!)
			if b.count == GroupDataCount {
				missingSlot := -1
				for s := 0; s <= GroupDataCount; s++ {
					if !b.received[s] {
						missingSlot = s
						break
					}
				}

				if missingSlot >= 0 && missingSlot < GroupDataCount {
					// Reconstruct missing data Atom from the other 15 data Atoms + Parity Atom
					var rebuilt wal.Atom
					rebuilt.Magic = ParityFrameMagic
					rebuilt.Species = 0x0010
					rebuilt.ValenceMask = wal.ValenceDurable | wal.ValenceFederated
					for s := 0; s <= GroupDataCount; s++ {
						if s == missingSlot {
							continue
						}
						rebuilt.HLCPhysicalNs ^= b.atoms[s].HLCPhysicalNs
						rebuilt.WrapEpoch ^= b.atoms[s].WrapEpoch
						rebuilt.PrevCRC32C ^= b.atoms[s].PrevCRC32C
						for idx := 0; idx < 20; idx++ {
							rebuilt.Body[idx] ^= b.atoms[s].Body[idx]
						}
					}
					b.atoms[missingSlot] = rebuilt
					recoveredAtoms.Add(1)
				}

				_, _ = replica.AppendAtoms(b.atoms[:GroupDataCount])
				b.flushed = true
				delete(buckets, groupID)
			}
		}
	}
}
