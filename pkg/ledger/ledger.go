package ledger

/*
#cgo CFLAGS: -O3 -march=native -std=c11
#include "../../csrc/atom_wal.h"

typedef struct AtomLedger AtomLedger;
extern AtomLedger* ledger_create(uint32_t max_accounts);
extern void ledger_seed_account(AtomLedger *l, uint32_t id, uint64_t initial_credits, uint32_t flags);
extern void ledger_get_account(const AtomLedger *l, uint32_t id, uint64_t *debits, uint64_t *credits, uint32_t *txs, uint64_t *last_seq);
extern uint32_t ledger_execute_batch(AtomLedger *l, AtomWal *wal, Atom *batch, uint32_t count);
extern void ledger_stats(const AtomLedger *l, uint64_t *committed, uint64_t *rejected, uint64_t *volume);
extern void ledger_free(AtomLedger *l);
*/
import "C"
import (
	"encoding/binary"
	"os"
	"runtime"
	"syscall"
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

func (l *Ledger) Account(id uint32) (debits, credits uint64, txs uint32, lastSeq uint64) {
	var d, c, s C.uint64_t
	var t C.uint32_t
	C.ledger_get_account(l.raw, C.uint32_t(id), &d, &c, &t, &s)
	return uint64(d), uint64(c), uint32(t), uint64(s)
}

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

func (l *Ledger) TraceAccountHistory(segmentPath string, accountID uint32, maxEntries int) ([]wal.Atom, error) {
	_, _, _, headSeq := l.Account(accountID)
	if headSeq == 0 || maxEntries <= 0 {
		return nil, nil
	}
	f, err := os.Open(segmentPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil || st.Size() < 64 {
		return nil, err
	}
	raw, err := syscall.Mmap(int(f.Fd()), 0, int(st.Size()), syscall.PROT_READ, syscall.MAP_PRIVATE)
	if err != nil {
		return nil, err
	}
	defer syscall.Munmap(raw)

	lattice := unsafe.Slice((*wal.Atom)(unsafe.Pointer(&raw[0])), len(raw)/64)
	history := make([]wal.Atom, 0, maxEntries)

	curSeq := headSeq
	for curSeq > 0 && len(history) < maxEntries {
		idx := int(curSeq - 1)
		if idx < 0 || idx >= len(lattice) || lattice[idx].Magic != 0x41544F4D {
			break
		}
		history = append(history, lattice[idx])
		curSeq = lattice[idx].DeadlineTSC
	}
	return history, nil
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
