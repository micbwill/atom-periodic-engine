package crypto_test

import (
	"encoding/binary"
	"testing"

	"atom-periodic-engine/pkg/crypto"
	"atom-periodic-engine/pkg/wal"
)

func TestSipHashAtomAuth(t *testing.T) {
	const (
		k0 = uint64(0x0123456789ABCDEF)
		k1 = uint64(0xFEDCBA9876543210)
	)

	var a wal.Atom
	a.Magic = 0x41544F4D
	a.Species = 0x0007
	a.ValenceMask = wal.ValenceDurable | wal.ValenceFederated
	a.SeqID = 42
	binary.LittleEndian.PutUint64(a.Body[0:8], 9999)

	crypto.SealAtomMAC(k0, k1, &a)
	if !crypto.VerifyAtomMAC(k0, k1, &a) {
		t.Fatal("valid Atom MAC failed verification")
	}

	// Flip 1 bit in payload and verify rejection
	a.Body[0] ^= 0x01
	if crypto.VerifyAtomMAC(k0, k1, &a) {
		t.Fatal("tampered Atom passed MAC verification")
	}
}
