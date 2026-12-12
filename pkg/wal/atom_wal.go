package wal

/*
#cgo CFLAGS: -O3 -march=native -std=c11
#include "../../csrc/atom_wal.h"
#include <stdlib.h>
*/
import "C"
import (
	"fmt"
	"runtime"
	"unsafe"
)

const (
	ValenceDurable    uint16 = 1 << 0
	ValenceFederated  uint16 = 1 << 1
	ValenceAccessible uint16 = 1 << 2
	ValenceFuseShed   uint16 = 1 << 3
)

type Atom struct {
	Magic         uint32
	Species       uint16
	ValenceMask   uint16
	SeqID         uint64
	HLCPhysicalNs uint64
	DeadlineTSC   uint64
	WrapEpoch     uint32
	PrevCRC32C    uint32
	Body          [20]byte
	CRC32C        uint32
}

type AtomEngine struct {
	raw C.AtomWal
}

func OpenAtomEngine(hotPath, coldDir string, ringAtomCapPow2, segmentMaxAtoms uint64, numaNode int) (*AtomEngine, error) {
	if unsafe.Sizeof(Atom{}) != 64 {
		panic("Go Atom struct size mismatch: must be 64 bytes")
	}
	cHot := C.CString(hotPath)
	cDir := C.CString(coldDir)
	defer C.free(unsafe.Pointer(cHot))
	defer C.free(unsafe.Pointer(cDir))

	e := &AtomEngine{}
	rc := C.atom_wal_open(&e.raw, cHot, cDir, C.uint64_t(ringAtomCapPow2), C.uint64_t(segmentMaxAtoms), C.int(numaNode))
	if rc != 0 {
		return nil, fmt.Errorf("atom_wal_open failed: errno %d", -rc)
	}
	return e, nil
}

func PinWorker(cpuCore int, workerID uint32) error {
	runtime.LockOSThread()
	if rc := C.atom_wal_pin_thread(C.int(cpuCore), C.uint32_t(workerID)); rc != 0 {
		return fmt.Errorf("pin_thread core %d failed: errno %d", cpuCore, -rc)
	}
	return nil
}

func (e *AtomEngine) AppendAtoms(batch []Atom) (int64, error) {
	if len(batch) == 0 {
		return 0, nil
	}
	ptr := (*C.Atom)(unsafe.Pointer(&batch[0]))
	rc := C.atom_wal_append_batch(&e.raw, ptr, C.uint32_t(len(batch)))
	runtime.KeepAlive(batch)
	if rc < 0 {
		return 0, fmt.Errorf("atom_wal_append_batch failed: errno %d", -rc)
	}
	return int64(rc), nil
}

func (e *AtomEngine) DrainAtoms(minBatchAtoms uint64) (int64, error) {
	rc := C.atom_wal_drain_batch(&e.raw, C.uint64_t(minBatchAtoms))
	if rc < 0 {
		return 0, fmt.Errorf("atom_wal_drain_batch failed: errno %d", -rc)
	}
	return int64(rc), nil
}

func (e *AtomEngine) ScrapeTelemetry(workerCount uint32) (written, shed, stalls uint64) {
	if int(workerCount) > C.MAX_WORKERS {
		workerCount = C.MAX_WORKERS
	}
	for i := uint32(0); i < workerCount; i++ {
		written += uint64(e.raw.ctrl.metrics[i].atoms_written)
		shed += uint64(e.raw.ctrl.metrics[i].atoms_shed)
		stalls += uint64(e.raw.ctrl.metrics[i].ring_stalls)
	}
	return written, shed, stalls
}

func VerifyAtomSegment(path string, initialCRC uint32) (finalCRC uint32, atoms uint64, err error) {
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))
	var fCRC C.uint32_t
	var count C.uint64_t
	rc := C.atom_wal_verify_segment(cPath, C.uint32_t(initialCRC), &fCRC, &count)
	if rc < 0 {
		return 0, 0, fmt.Errorf("atom segment %s failed verification: errno %d", path, -rc)
	}
	return uint32(fCRC), uint64(count), nil
}

func (e *AtomEngine) Close() {
	C.atom_wal_close(&e.raw)
}

// ReadAtoms pulls committed 64-byte Atoms directly from the C11 mmap ring by 1-based sequence ID.
func (e *AtomEngine) ReadAtoms(startSeq uint64, maxCount uint32) ([]Atom, error) {
	if maxCount == 0 {
		return nil, nil
	}
	out := make([]Atom, maxCount)
	ptr := (*C.Atom)(unsafe.Pointer(&out[0]))
	rc := C.atom_wal_read_range(&e.raw, C.uint64_t(startSeq), ptr, C.uint32_t(maxCount))
	if rc < 0 {
		return nil, fmt.Errorf("atom_wal_read_range failed: errno %d", -rc)
	}
	return out[:int(rc)], nil
}

// RecoverSegment audits a segment after an abrupt SIGKILL/power cut and truncates any torn tail.
func RecoverSegment(path string) (uint64, error) {
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))
	var valid C.uint64_t
	rc := C.atom_wal_recover_segment(cPath, &valid)
	if rc < 0 {
		return 0, fmt.Errorf("atom_wal_recover_segment failed: errno %d", -rc)
	}
	return uint64(valid), nil
}

// OpenAtomEngineDirect initializes the C11 mmap ring with O_DIRECT page-cache-bypass NVMe flushing.
func OpenAtomEngineDirect(hotPath, coldDir string, ringAtomsPow2, segMaxAtoms uint64, numaNode int) (*AtomEngine, error) {
	cHot := C.CString(hotPath)
	cCold := C.CString(coldDir)
	defer C.free(unsafe.Pointer(cHot))
	defer C.free(unsafe.Pointer(cCold))

	eng := &AtomEngine{}
	rc := C.atom_wal_open_direct(&eng.raw, cHot, cCold, C.uint64_t(ringAtomsPow2), C.uint64_t(segMaxAtoms), C.int(numaNode))
	if rc < 0 {
		return nil, fmt.Errorf("atom_wal_open_direct failed: errno %d", -rc)
	}
	return eng, nil
}

// DrainAtomsDirect flushes 4KB-aligned (64-Atom) sectors directly from mmap ring to NVMe via O_DIRECT DMA.
func (e *AtomEngine) DrainAtomsDirect(minBatchAtoms uint64) (int64, error) {
	rc := C.atom_wal_drain_direct(&e.raw, C.uint64_t(minBatchAtoms))
	if rc < 0 {
		return 0, fmt.Errorf("atom_wal_drain_direct failed: errno %d", -rc)
	}
	return int64(rc), nil
}

// DrainAtomsIoUring submits up to 16 parallel 64KB O_DIRECT NVMe write SQEs in a single io_uring_enter syscall.
func (e *AtomEngine) DrainAtomsIoUring(minBatchAtoms uint64) (int64, error) {
	rc := C.atom_wal_drain_iouring(&e.raw, C.uint64_t(minBatchAtoms))
	if rc < 0 {
		return 0, fmt.Errorf("atom_wal_drain_iouring failed: errno %d", -rc)
	}
	return int64(rc), nil
}
