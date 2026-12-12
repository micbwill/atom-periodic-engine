package ledger_test

import (
	"path/filepath"
	"testing"

	"atom-periodic-engine/pkg/ledger"
	"atom-periodic-engine/pkg/wal"
)

func TestDoubleEntryConservationAndAccountHistory(t *testing.T) {
	dir := t.TempDir()
	cold := filepath.Join(dir, "c")
	eng, err := wal.OpenAtomEngine(filepath.Join(dir, "h.wal"), cold, 4096, 8192, -1)
	if err != nil {
		t.Fatal(err)
	}

	l := ledger.NewLedger(16)
	defer l.Close()

	l.SeedAccount(1, 1000, ledger.FlagNoOverdraft)
	l.SeedAccount(2, 0, ledger.FlagNoOverdraft)

	batch := make([]wal.Atom, 3)
	ledger.EncodeTransfer(&batch[0], 1, 2, 600, ledger.FlagNoOverdraft) // Seq 1: Acct 1 -> 2 (600)
	ledger.EncodeTransfer(&batch[1], 1, 2, 500, ledger.FlagNoOverdraft) // Rejected overdraft
	ledger.EncodeTransfer(&batch[2], 1, 2, 150, ledger.FlagNoOverdraft) // Seq 2: Acct 1 -> 2 (150)

	committed := l.ExecuteBatch(eng, batch)
	if committed != 2 {
		t.Fatalf("expected 2 committed transfers, got %d", committed)
	}
	eng.Close()

	d1, c1, _, lastSeq := l.Account(1)
	if (c1-d1) != 250 || lastSeq != 2 {
		t.Fatalf("unexpected account 1 state: bal=%d lastSeq=%d", c1-d1, lastSeq)
	}

	// Walk Account 1's O(K) backward linked history chain directly on mmap NVMe segment
	segs, _ := filepath.Glob(filepath.Join(cold, "atoms_*.wal"))
	hist, err := l.TraceAccountHistory(segs[0], 1, 10)
	if err != nil || len(hist) != 2 {
		t.Fatalf("TraceAccountHistory expected 2 entries, got %d (err=%v)", len(hist), err)
	}
}
