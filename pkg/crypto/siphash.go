package crypto

import (
	"encoding/binary"
	"math/bits"

	"atom-periodic-engine/pkg/wal"
)

// SipHash24 computes a keyed 64-bit cryptographic MAC purely in CPU registers (0 heap allocations).
func SipHash24(k0, k1 uint64, a *wal.Atom) uint64 {
	v0 := k0 ^ 0x736f6d6570736575
	v1 := k1 ^ 0x646f72616e646f6d
	v2 := k0 ^ 0x6c7967656e657261
	v3 := k1 ^ 0x7465646279746573

	sipRound := func() {
		v0 += v1
		v1 = bits.RotateLeft64(v1, 13)
		v1 ^= v0
		v0 = bits.RotateLeft64(v0, 32)
		v2 += v3
		v3 = bits.RotateLeft64(v3, 16)
		v3 ^= v2
		v0 += v3
		v3 = bits.RotateLeft64(v3, 21)
		v3 ^= v0
		v2 += v1
		v1 = bits.RotateLeft64(v1, 17)
		v1 ^= v2
		v2 = bits.RotateLeft64(v2, 32)
	}

	// Mix immutable Atom identity, valence, causal sequence, and first 12 payload bytes
	m0 := (uint64(a.Species) << 32) | uint64(a.ValenceMask)
	m1 := a.SeqID
	m2 := binary.LittleEndian.Uint64(a.Body[0:8])
	m3 := uint64(binary.LittleEndian.Uint32(a.Body[8:12])) | (uint64(32) << 56)

	for _, m := range [4]uint64{m0, m1, m2, m3} {
		v3 ^= m
		sipRound()
		sipRound()
		v0 ^= m
	}

	v2 ^= 0xff
	for i := 0; i < 4; i++ {
		sipRound()
	}
	return v0 ^ v1 ^ v2 ^ v3
}

// SealAtomMAC signs an Atom with the cluster's 128-bit secret key into Body[12:20].
func SealAtomMAC(k0, k1 uint64, a *wal.Atom) {
	mac := SipHash24(k0, k1, a)
	binary.LittleEndian.PutUint64(a.Body[12:20], mac)
}

// VerifyAtomMAC authenticates an Atom in constant-ish time with zero allocations.
func VerifyAtomMAC(k0, k1 uint64, a *wal.Atom) bool {
	expected := SipHash24(k0, k1, a)
	actual := binary.LittleEndian.Uint64(a.Body[12:20])
	return expected == actual
}
