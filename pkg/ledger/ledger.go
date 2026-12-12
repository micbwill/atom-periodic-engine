// Package ledger implements a cache-aligned, zero-allocation double-entry
// accounting state machine executing directly over 64-byte Atom transfers.
package ledger

/*
#cgo CFLAGS: -O3 -march=native -std=c11
#include "../../csrc/atom_wal.h"

typedef struct AtomLedger AtomLedger;
extern AtomLedger* ledger_create(uint32_t max_accounts);
extern void ledger_seed_account(AtomLedger *l, uint32_t id, uint64_t initial_credits, uint32_t flags);
extern void ledger_get_account(const AtomLedger *l, uint32_t id, uint64_t *debits, uint64_t *credits, uint32_t *txs);
extern uint32_t ledger_execute_batch(AtomLedger *l, AtomWal *wal, Atom *batch, uint32_t count);
extern void ledger_stats(const AtomLedger *l, uint64_t *committed, uint64_t *rejected, uint64_t *volume);
extern void ledger_free(AtomLedger *l);
*/
import "C"
import (
	"encoding/binary"
	"runtime"
	"unsafe"

	"atom-periodic-engine/pkg/wal"
)

const (
	SpeciesTransfer uint16 = 0x0101
	FlagNoOverdraft uint32 = 1 << 0
)

type Ledger struct {
	raw *C.AtomLedger
}

func NewLedger(maxAccounts uint32) *Ledger {
	return &Ledger{raw: C.ledger_create(C.uint32_t(maxAccounts))}
}

func (l *Ledger) SeedAccount(id uint32, initialCredits uint64, flags uint32) {
	C.ledger_seed_account(l.raw, C.uint32_t(id), C.uint64_t(initialCredits), C.uint32_t(flags))
}

func (l *Ledger) Account(id uint32) (debits, credits uint64, txs uint32) {
	var d, c C.uint64_t
	var t C.uint32_t
	C.ledger_get_account(l.raw, C.uint32_t(id), &d, &c, &t)
	return uint64(d), uint64(c), uint32(t)
}

// EncodeTransfer packs a double-entry transfer into a 64-byte Atom with zero heap allocations.
func EncodeTransfer(dst *wal.Atom, debitID, creditID uint32, amount uint64, flags uint32) {
	dst.Magic = 0x41544F4D
	dst.Species = SpeciesTransfer
	dst.ValenceMask = wal.ValenceDurable | wal.ValenceFederated
	binary.LittleEndian.PutUint32(dst.Body[0:4], debitID)
	binary.LittleEndian.PutUint32(dst.Body[4:8], creditID)
	binary.LittleEndian.PutUint64(dst.Body[8:16], amount)
	binary.LittleEndian.PutUint32(dst.Body[16:20], flags)
}

func (l *Ledger) ExecuteBatch(eng *wal.AtomEngine, batch []wal.Atom) uint32 {
	if len(batch) == 0 {
		return 0
	}
	var walPtr *C.AtomWal
	if eng != nil {
		walPtr = (*C.AtomWal)(unsafe.Pointer(eng))
	}
	ptr := (*C.Atom)(unsafe.Pointer(&batch[0]))
	n := C.ledger_execute_batch(l.raw, walPtr, ptr, C.uint32_t(len(batch)))
	runtime.KeepAlive(batch)
	return uint32(n)
}

func (l *Ledger) Stats() (committed, rejected, volume uint64) {
	var c, r, v C.uint64_t
	C.ledger_stats(l.raw, &c, &r, &v)
	return uint64(c), uint64(r), uint64(v)
}

func (l *Ledger) Close() {
	if l.raw != nil {
		C.ledger_free(l.raw)
		l.raw = nil
	}
}
