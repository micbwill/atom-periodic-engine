package lineage_test

import (
	"errors"
	"testing"

	"atom-periodic-engine/pkg/lineage"
)

func TestUniversalAtomizationAndSingleLineageEnforcement(t *testing.T) {
	chain := lineage.NewSingleLineageChain([]byte("HAIDA-GWAII-GENESIS-LINEAGE"), 0x1111, 0x2222)

	// 1. Cut a 55-byte payload into 3 contiguous 64-byte Atoms (20B + 20B + 15B)
	atoms, err := chain.AtomizeAndCommit(nil, 0x0001, []byte("EVERY-SINGLE-CUT-INTO-ATOM-WITH-ONE-UNBROKEN-LINEAGE-55"))
	if err != nil || len(atoms) != 3 {
		t.Fatalf("expected 3 atomized slices, got %d (err=%v)", len(atoms), err)
	}

	// 2. Attempt to replay/double Atom #2 -> must be rejected immediately
	if err := chain.VerifyAndAppend(atoms[1]); !errors.Is(err, lineage.ErrDuplicateAtom) {
		t.Fatalf("expected ErrDuplicateAtom on replay double, got %v", err)
	}

	// 3. Attempt to inject a forked Atom #4 with wrong PrevCRC32C -> must be rejected
	fork := atoms[2]
	fork.SeqID = 4
	fork.PrevCRC32C = 0xDEADBEEF
	if err := chain.VerifyAndAppend(fork); !errors.Is(err, lineage.ErrBrokenLineage) {
		t.Fatalf("expected ErrBrokenLineage on unlinked fork, got %v", err)
	}

	seq, crc := chain.Head()
	t.Logf("Single Lineage Verified: Cut=%d Atoms | HeadSeq=%d | HeadCRC=0x%08X", len(atoms), seq, crc)
}
