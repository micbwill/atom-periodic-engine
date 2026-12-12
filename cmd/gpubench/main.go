package main

import (
	"encoding/binary"
	"fmt"
	"time"

	"atom-periodic-engine/pkg/gpu"
	"atom-periodic-engine/pkg/wal"
)

func main() {
	const count = 1_000_000
	devName, gpuCount := gpu.ProbeHardware()

	atoms := make([]wal.Atom, count)
	for i := range atoms {
		atoms[i].Magic = 0x41544F4D
		atoms[i].Species = 1
		atoms[i].ValenceMask = wal.ValenceDurable | wal.ValenceFederated
		if i%4 == 0 {
			atoms[i].ValenceMask |= wal.ValenceAccessible
		}
		binary.LittleEndian.PutUint64(atoms[i].Body[0:8], 1)
	}

	t0 := time.Now()
	sum, matched := gpu.ParallelReduce(atoms, wal.ValenceDurable|wal.ValenceAccessible)
	elapsed := time.Since(t0)

	gbPerSec := (float64(count*64) / (1024 * 1024 * 1024)) / elapsed.Seconds()

	fmt.Printf("=== GPU / VECTOR COMPUTE LATTICE BENCHMARK ===\n")
	fmt.Printf("Detected Silicon : %s (Vulkan GPUs: %d)\n", devName, gpuCount)
	fmt.Printf("Scanned Lattice  : %d Atoms (%.2f MB) in %v\n", count, float64(count*64)/(1024*1024), elapsed)
	fmt.Printf("Valence Matched  : %d Atoms | Reduction Sum: %d | Scan Bandwidth: %.2f GB/sec\n",
		matched, sum, gbPerSec)
}
