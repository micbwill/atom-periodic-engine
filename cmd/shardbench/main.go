package main

import (
	"encoding/binary"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"atom-periodic-engine/pkg/wal"
)

func main() {
	const (
		numShards  = 4
		ringAtoms  = 1 << 19 // 32 MB per shard (128 MB total)
		segAtoms   = 1 << 21 // 128 MB per segment
		totalAtoms = 20_000_000
		batchSize  = 1024
		coldRoot   = "./sharded_atoms"
	)

	_ = os.RemoveAll(coldRoot)
	se, err := wal.OpenShardedEngine("/tmp", coldRoot, numShards, ringAtoms, segAtoms)
	if err != nil {
		log.Fatal(err)
	}

	start := time.Now()
	var wg sync.WaitGroup
	perShard := (totalAtoms / numShards / batchSize) * batchSize

	for s := 0; s < numShards; s++ {
		wg.Add(1)
		go func(shardID int) {
			defer wg.Done()
			_ = wal.PinWorker(shardID, uint32(shardID))
			batch := make([]wal.Atom, batchSize)
			for i := range batch {
				batch[i].Magic = 0x41544F4D
				batch[i].Species = uint16(shardID + 1)
				batch[i].ValenceMask = wal.ValenceDurable | wal.ValenceFederated
				binary.LittleEndian.PutUint64(batch[i].Body[0:8], uint64(i))
			}
			for sent := 0; sent < perShard; sent += batchSize {
				if _, err := se.AppendRouted(uint64(shardID), batch); err != nil {
					log.Fatal(err)
				}
			}
		}(s)
	}

	wg.Wait()
	se.Close()
	elapsed := time.Since(start)

	var totalVerified uint64
	for _, dir := range se.ShardDirs() {
		segs, _ := filepath.Glob(filepath.Join(dir, "atoms_*.wal"))
		var rollingCRC uint32 = 0x12345678
		for _, seg := range segs {
			nextCRC, cnt, err := wal.VerifyAtomSegment(seg, rollingCRC)
			if err != nil {
				log.Fatalf("[SHARD DST FAIL] %s: %v", seg, err)
			}
			rollingCRC = nextCRC
			totalVerified += cnt
		}
	}

	rate := float64(totalVerified) / elapsed.Seconds()
	gbSec := (float64(totalVerified*64) / (1024 * 1024 * 1024)) / elapsed.Seconds()

	fmt.Printf("=== 4-SHARD PARALLEL IO_URING O_DIRECT NVME BENCHMARK ===\n")
	fmt.Printf("Verified Sharded Atoms : %d across %d parallel rings in %v\n", totalVerified, numShards, elapsed)
	fmt.Printf("Sustained Cluster Rate : %.2f M Atoms/sec | %.2f GB/sec (4x Parallel io_uring QD=16)\n",
		rate/1e6, gbSec)
	_ = os.RemoveAll(coldRoot)
}
