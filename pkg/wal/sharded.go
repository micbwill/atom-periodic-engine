package wal

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

// ShardedEngine scales AtomEngine horizontally across N independent lock-free mmap rings
// and N parallel io_uring O_DIRECT NVMe flushers to eliminate single-flusher bottlenecks.
type ShardedEngine struct {
	shards  []*AtomEngine
	dirs    []string
	hots    []string
	rr      atomic.Uint64
	done    atomic.Bool
	flushWG sync.WaitGroup
}

func OpenShardedEngine(baseHotDir, baseColdDir string, numShards int, ringAtomsPow2, segMaxAtoms uint64) (*ShardedEngine, error) {
	se := &ShardedEngine{
		shards: make([]*AtomEngine, numShards),
		dirs:   make([]string, numShards),
		hots:   make([]string, numShards),
	}

	for i := 0; i < numShards; i++ {
		se.dirs[i] = filepath.Join(baseColdDir, fmt.Sprintf("shard_%02d", i))
		se.hots[i] = filepath.Join(baseHotDir, fmt.Sprintf("atom_shard_%02d.wal", i))
		_ = os.RemoveAll(se.dirs[i])
		_ = os.Remove(se.hots[i])

		eng, err := OpenAtomEngineDirect(se.hots[i], se.dirs[i], ringAtomsPow2, segMaxAtoms, -1)
		if err != nil {
			se.Close()
			return nil, err
		}
		se.shards[i] = eng

		se.flushWG.Add(1)
		go func(shardID int, e *AtomEngine) {
			defer se.flushWG.Done()
			for !se.done.Load() {
				n, _ := e.DrainAtomsIoUring(2048)
				if n == 0 {
					time.Sleep(25 * time.Microsecond)
				}
			}
			for {
				n, _ := e.DrainAtomsIoUring(64)
				if n <= 0 {
					break
				}
			}
		}(i, eng)
	}
	return se, nil
}

// AppendRouted routes a batch to an independent shard ring with zero cross-shard contention.
func (se *ShardedEngine) AppendRouted(shardHint uint64, batch []Atom) (int64, error) {
	idx := shardHint % uint64(len(se.shards))
	return se.shards[idx].AppendAtoms(batch)
}

func (se *ShardedEngine) ShardDirs() []string { return se.dirs }

func (se *ShardedEngine) Close() {
	se.done.Store(true)
	se.flushWG.Wait()
	for i, e := range se.shards {
		if e != nil {
			e.Close()
			_ = os.Remove(se.hots[i])
		}
	}
}
