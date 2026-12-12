package ledger_test

import (
	"path/filepath"
	"testing"

	"atom-periodic-engine/pkg/ledger"
	"atom-periodic-engine/pkg/wal"
)

func TestDoubleEntryConservationAndOverdraft(t *testing.T) {
	dir := t.TempDir()
	eng, err := wal.OpenAtomEngine(filepath.Join(dir, "h.wal"), filepath.Join(dir, "c"), 4096, 8192, -1)
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	l := ledger.NewLedger(16)
	defer l.Close()

	l.SeedAccount(1, 1000, ledger.FlagNoOverdraft)
	l.SeedAccount(2, 0, ledger.FlagNoOverdraft)

	batch := make([]wal.Atom, 3)
	ledger.EncodeTransfer(&batch[0], 1, 2, 600, ledger.FlagNoOverdraft) // Valid: 1000 -> 400 / 600
	ledger.EncodeTransfer(&batch[1], 1, 2, 500, ledger.FlagNoOverdraft) // Rejected: overdraft (400 < 500)
	ledger.EncodeTransfer(&batch[2], 2, 1, 250, ledger.FlagNoOverdraft) // Valid: 600 -> 350 / 650

	committed := l.ExecuteBatch(eng, batch)
	if committed != 2 {
		t.Fatalf("expected 2 committed transfers, got %d", committed)
	}

	d1, c1, _ := l.Account(1)
	d2, c2, _ := l.Account(2)
	if (c1 - d1) != 650 || (c2 - d2) != 350 {
		t.Fatalf("balance mismatch: acct1=%d acct2=%d", c1-d1, c2-d2)
	}
	if (d1 + d2) != (c1 + c2 - 1000) {
		t.Fatal("double-entry conservation violated!")
	}
}
