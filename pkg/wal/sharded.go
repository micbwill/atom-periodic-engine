package wal

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

type ShardedEngine struct {
	shards   []*AtomEngine
	dirs     []string
	hots     []string
	uringMu  sync.Mutex
	done     atomic.Bool
	flushWG  sync.WaitGroup
}

func OpenShardedEngine(baseHotDir, baseColdDir string, numShards int, ringAtomsPow2, segMaxAtoms uint64) (*ShardedEngine, error) {
	_ = os.MkdirAll(baseColdDir, 0755)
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
		go func(e *AtomEngine) {
			defer se.flushWG.Done()
			for !se.done.Load() {
				se.uringMu.Lock()
				n, _ := e.DrainAtomsIoUring(2048)
				se.uringMu.Unlock()
				if n == 0 {
					time.Sleep(25 * time.Microsecond)
				}
			}
			for {
				se.uringMu.Lock()
				n, _ := e.DrainAtomsIoUring(64)
				se.uringMu.Unlock()
				if n <= 0 {
					break
				}
			}
		}(eng)
	}
	return se, nil
}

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
