package wal_test

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"atom-periodic-engine/pkg/wal"
)

func TestAtomEngineAndMmapCursor(t *testing.T) {
	dir := t.TempDir()
	hot := filepath.Join(dir, "hot.wal")
	cold := filepath.Join(dir, "cold")

	eng, err := wal.OpenAtomEngine(hot, cold, 4096, 8192, -1)
	if err != nil {
		t.Fatalf("OpenAtomEngine: %v", err)
	}

	batch := make([]wal.Atom, 128)
	for i := range batch {
		batch[i].Magic = 0x41544F4D
		batch[i].Species = 0x0001
		batch[i].ValenceMask = wal.ValenceDurable
		binary.LittleEndian.PutUint64(batch[i].Body[0:8], uint64(i+1000))
	}

	n, err := eng.AppendAtoms(batch)
	if err != nil || n != 128 {
		t.Fatalf("AppendAtoms got %d, err=%v", n, err)
	}

	// Verify O(1) mmap ring catch-up read
	readBack, err := eng.ReadAtoms(1, 128)
	if err != nil || len(readBack) != 128 {
		t.Fatalf("ReadAtoms got %d, err=%v", len(readBack), err)
	}
	if binary.LittleEndian.Uint64(readBack[127].Body[0:8]) != 1127 {
		t.Fatalf("unexpected payload at seq 128")
	}

	eng.Close()

	// Verify zero-alloc MmapCursor over persisted cold segment
	segs, _ := filepath.Glob(filepath.Join(cold, "atoms_*.wal"))
	if len(segs) == 0 {
		t.Fatal("no cold segment written")
	}
	cur, err := wal.OpenMmapCursor(segs[0])
	if err != nil {
		t.Fatalf("OpenMmapCursor: %v", err)
	}
	defer cur.Close()

	var dst wal.Atom
	scanned := 0
	for cur.Next(&dst) {
		scanned++
	}
	if scanned != 128 {
		t.Fatalf("expected 128 persisted Atoms, got %d", scanned)
	}
	_ = os.RemoveAll(dir)
}
