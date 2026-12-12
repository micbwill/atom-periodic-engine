package ledger_test

import (
	"encoding/binary"
	"testing"

	"atom-periodic-engine/pkg/ledger"
	"atom-periodic-engine/pkg/wal"
)

func FuzzDoubleEntryLedgerInvariants(f *testing.F) {
	f.Add(uint32(0), uint32(1), uint64(500), uint32(ledger.FlagNoOverdraft))
	f.Add(uint32(1), uint32(0), uint64(999999999), uint32(ledger.FlagNoOverdraft))
	f.Add(uint32(2), uint32(2), uint64(100), uint32(0))

	f.Fuzz(func(t *testing.T, dr, cr uint32, amt uint64, flags uint32) {
		const numAccts = 8
		const seedBal = uint64(100_000)

		l := ledger.NewLedger(numAccts)
		defer l.Close()
		for i := uint32(0); i < numAccts; i++ {
			l.SeedAccount(i, seedBal, ledger.FlagNoOverdraft)
		}

		batch := make([]wal.Atom, 1)
		ledger.EncodeTransfer(&batch[0], dr%numAccts, cr%numAccts, amt, flags|ledger.FlagNoOverdraft)
		l.ExecuteBatch(nil, batch)

		// Verify strict double-entry conservation invariant across all accounts
		var totalDebits, totalCredits uint64
		for i := uint32(0); i < numAccts; i++ {
			d, c, _, _ := l.Account(i)
			if d > c {
				t.Fatalf("overdraft invariant violated on acct %d: debits=%d > credits=%d", i, d, c)
			}
			totalDebits += d
			totalCredits += c
		}
		if (totalCredits - totalDebits) != numAccts*seedBal {
			t.Fatalf("money conservation violated: net=%d expected=%d", totalCredits-totalDebits, numAccts*seedBal)
		}
		_ = binary.LittleEndian.Uint32(batch[0].Body[0:4])
	})
}
