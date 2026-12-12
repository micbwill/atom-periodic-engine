package main

import (
	"encoding/binary"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"atom-periodic-engine/pkg/wal"
)

func main() {
	const (
		ringAtoms  = 1 << 20
		segAtoms   = 1 << 22
		totalAtoms = 10_000_000
		batchSize  = 1024
		coldDir    = "./uring_atoms"
		hotPath    = "/tmp/uring_ring.wal"
	)

	_ = os.RemoveAll(coldDir)
	_ = os.Remove(hotPath)

	eng, err := wal.OpenAtomEngineDirect(hotPath, coldDir, ringAtoms, segAtoms, -1)
	if err != nil {
		log.Fatal(err)
	}

	var done atomic.Bool
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = wal.PinWorker(0, 0)
		for !done.Load() {
			n, err := eng.DrainAtomsIoUring(4096)
			if err != nil {
				log.Fatal(err)
			}
			if n == 0 {
				time.Sleep(50 * time.Microsecond)
			}
		}
		for {
			n, _ := eng.DrainAtomsIoUring(64)
			if n <= 0 {
				break
			}
		}
	}()

	start := time.Now()
	var writerWG sync.WaitGroup
	workers := 3
	perWorker := (totalAtoms / workers / batchSize) * batchSize

	for w := 0; w < workers; w++ {
		writerWG.Add(1)
		go func(id int) {
			defer writerWG.Done()
			_ = wal.PinWorker(id+1, uint32(id+1))
			batch := make([]wal.Atom, batchSize)
			for i := range batch {
				batch[i].Magic = 0x41544F4D
				batch[i].Species = 1
				batch[i].ValenceMask = wal.ValenceDurable
				binary.LittleEndian.PutUint64(batch[i].Body[0:8], uint64(i))
			}
			for sent := 0; sent < perWorker; sent += batchSize {
				if _, err := eng.AppendAtoms(batch); err != nil {
					log.Fatal(err)
				}
			}
		}(w)
	}

	writerWG.Wait()
	done.Store(true)
	wg.Wait()
	eng.Close()
	elapsed := time.Since(start)

	segs, _ := filepath.Glob(filepath.Join(coldDir, "atoms_*.wal"))
	var verified uint64
	var rollingCRC uint32 = 0x12345678
	for _, s := range segs {
		nextCRC, cnt, err := wal.VerifyAtomSegment(s, rollingCRC)
		if err != nil {
			log.Fatalf("[URING DST FAIL] %s: %v", s, err)
		}
		rollingCRC = nextCRC
		verified += cnt
	}

	rate := float64(verified) / elapsed.Seconds()
	gbSec := (float64(verified*64) / (1024 * 1024 * 1024)) / elapsed.Seconds()

	fmt.Printf("=== RAW LINUX IO_URING (QD=16) O_DIRECT NVME BENCHMARK ===\n")
	fmt.Printf("Verified io_uring Atoms : %d across %d segments in %v\n", verified, len(segs), elapsed)
	fmt.Printf("Sustained io_uring Rate : %.2f M Atoms/sec | %.2f GB/sec (16x 64KB SQEs per Syscall)\n",
		rate/1e6, gbSec)
	_ = os.RemoveAll(coldDir)
	_ = os.Remove(hotPath)
}
