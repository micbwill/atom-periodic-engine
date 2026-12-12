package federation

import (
	"encoding/binary"
	"sync/atomic"

	"atom-periodic-engine/pkg/wal"
)

// XDPIngressGate mirrors ebpf/xdp_atom.c line-rate packet inspection:
// drops malformed frames or sheddable frames under backpressure before user-space allocation.
type XDPIngressGate struct {
	Passed  atomic.Uint64
	Dropped atomic.Uint64
}

// InspectUDPFrame validates raw wire bytes at XDP ingress and extracts contiguous 64-byte Atoms.
func (x *XDPIngressGate) InspectUDPFrame(frame []byte, backpressureActive bool, dst []wal.Atom) int {
	if len(frame) < 64 || len(frame)%64 != 0 {
		x.Dropped.Add(1)
		return 0
	}
	count := len(frame) / 64
	accepted := 0
	for i := 0; i < count && accepted < len(dst); i++ {
		off := i * 64
		magic := binary.LittleEndian.Uint32(frame[off : off+4])
		valence := binary.LittleEndian.Uint16(frame[off+6 : off+8])

		if magic != 0x41544F4D {
			x.Dropped.Add(1)
			continue
		}
		if backpressureActive && (valence&wal.ValenceFuseShed) != 0 {
			x.Dropped.Add(1)
			continue
		}

		dst[accepted].Magic = magic
		dst[accepted].Species = binary.LittleEndian.Uint16(frame[off+4 : off+6])
		dst[accepted].ValenceMask = valence
		dst[accepted].SeqID = binary.LittleEndian.Uint64(frame[off+8 : off+16])
		dst[accepted].HLCPhysicalNs = binary.LittleEndian.Uint64(frame[off+16 : off+24])
		dst[accepted].DeadlineTSC = binary.LittleEndian.Uint64(frame[off+24 : off+32])
		dst[accepted].WrapEpoch = binary.LittleEndian.Uint32(frame[off+32 : off+36])
		dst[accepted].PrevCRC32C = binary.LittleEndian.Uint32(frame[off+36 : off+40])
		copy(dst[accepted].Body[:], frame[off+40:off+60])
		dst[accepted].CRC32C = binary.LittleEndian.Uint32(frame[off+60 : off+64])
		accepted++
		x.Passed.Add(1)
	}
	return accepted
}
