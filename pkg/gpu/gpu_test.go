package gpu_test

import (
	"encoding/binary"
	"testing"

	"atom-periodic-engine/pkg/gpu"
	"atom-periodic-engine/pkg/wal"
)

func TestGPUProbeAndParallelReduce(t *testing.T) {
	name, _ := gpu.ProbeHardware()
	if name == "" {
		t.Fatal("expected non-empty hardware probe string")
	}

	atoms := make([]wal.Atom, 1024)
	for i := range atoms {
		atoms[i].Magic = 0x41544F4D
		atoms[i].ValenceMask = wal.ValenceDurable
		if i%2 == 0 {
			atoms[i].ValenceMask |= wal.ValenceAccessible
		}
		binary.LittleEndian.PutUint64(atoms[i].Body[0:8], 10)
	}

	sum, matched := gpu.ParallelReduce(atoms, wal.ValenceDurable|wal.ValenceAccessible)
	if matched != 512 || sum != 5120 {
		t.Fatalf("unexpected reduction: matched=%d sum=%d", matched, sum)
	}
}
