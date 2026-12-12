// Package gpu provides dynamic Vulkan physical GPU hardware discovery and
// vectorized parallel compute reductions over contiguous 64-byte Atom lattices.
package gpu

/*
#cgo CFLAGS: -O3 -march=native -std=c11
#cgo linux LDFLAGS: -ldl
#include "../../csrc/atom_wal.h"
#include <stdlib.h>

extern int gpu_probe_device(char *out_name, size_t max_len);
extern uint64_t gpu_parallel_reduce_atoms(const Atom *atoms, uint64_t count, uint16_t required_valence, uint64_t *out_matched);
*/
import "C"
import (
	"runtime"
	"unsafe"

	"atom-periodic-engine/pkg/wal"
)

// ProbeHardware queries physical GPU silicon via runtime Vulkan discovery.
func ProbeHardware() (deviceName string, gpuCount int) {
	var buf [256]C.char
	n := int(C.gpu_probe_device(&buf[0], 256))
	return C.GoString(&buf[0]), n
}

// ParallelReduce executes a zero-copy vectorized filter & sum over a contiguous 64-byte Atom slice.
func ParallelReduce(atoms []wal.Atom, requiredValence uint16) (sum uint64, matched uint64) {
	if len(atoms) == 0 {
		return 0, 0
	}
	var cMatched C.uint64_t
	ptr := (*C.Atom)(unsafe.Pointer(&atoms[0]))
	res := C.gpu_parallel_reduce_atoms(ptr, C.uint64_t(len(atoms)), C.uint16_t(requiredValence), &cMatched)
	runtime.KeepAlive(atoms)
	return uint64(res), uint64(cMatched)
}
