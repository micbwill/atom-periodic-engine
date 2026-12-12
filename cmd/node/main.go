package main

import (
	"encoding/binary"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"atom-periodic-engine/pkg/wal"
)

type AccessibleNode struct {
	ID        uint64
	Label     string
	Focused   bool
	LastSeqID uint64
}

type AAASemanticTree struct {
	mu           sync.RWMutex
	nodes        map[uint64]*AccessibleNode
	focusedID    uint64
	announcement string
}

func (t *AAASemanticTree) ProjectAtom(a wal.Atom) {
	if (a.ValenceMask & wal.ValenceAccessible) == 0 {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	id := binary.LittleEndian.Uint64(a.Body[0:8])
	n, ok := t.nodes[id]
	if !ok {
		n = &AccessibleNode{ID: id}
		t.nodes[id] = n
	}
	n.LastSeqID = a.SeqID
	n.Label = fmt.Sprintf("Atom[species=0x%04X seq=%d]", a.Species, a.SeqID)
	if a.Species == 0x0002 {
		if prev, exists := t.nodes[t.focusedID]; exists {
			prev.Focused = false
		}
		n.Focused = true
		t.focusedID = id
		t.announcement = fmt.Sprintf("Focus -> %s", n.Label)
	}
}

func main() {
	const (
		ringAtoms  = 1 << 20
		segAtoms   = 4 << 20
		batchCount = 512
		totalAtoms = 10_000_000
		coldDir    = "./cold_atoms"
		hotPath    = "/tmp/atom_lattice.wal"
	)

	_ = os.RemoveAll(coldDir)
	_ = os.Remove(hotPath)

	engine, err := wal.OpenAtomEngine(hotPath, coldDir, ringAtoms, segAtoms, 0)
	if err != nil {
		log.Fatal(err)
	}

	tree := &AAASemanticTree{nodes: make(map[uint64]*AccessibleNode)}
	numCPU := runtime.NumCPU()
	flusherCore := numCPU - 1
	writerCores := numCPU - 1
	if writerCores < 1 {
		writerCores = 1
	}

	stopFlusher := make(chan struct{})
	var flusherWG sync.WaitGroup
	flusherWG.Add(1)
	go func() {
		defer flusherWG.Done()
		_ = wal.PinWorker(flusherCore, uint32(flusherCore))
		for {
			select {
			case <-stopFlusher:
				for {
					n, _ := engine.DrainAtoms(1)
					if n <= 0 {
						return
					}
				}
			default:
				n, _ := engine.DrainAtoms(8192)
				if n == 0 {
					time.Sleep(10 * time.Microsecond)
				}
			}
		}
	}()

	batch := make([]wal.Atom, batchCount)
	for i := 0; i < batchCount; i++ {
		batch[i].Species = uint16((i % 3) + 1)
		batch[i].ValenceMask = wal.ValenceDurable | wal.ValenceFederated
		if i%64 == 0 {
			batch[i].ValenceMask |= wal.ValenceAccessible
		}
		binary.LittleEndian.PutUint64(batch[i].Body[0:8], uint64(i%16))
	}

	batchesPerWorker := (totalAtoms / writerCores) / batchCount
	var wg sync.WaitGroup
	wg.Add(writerCores)

	start := time.Now()
	for w := 0; w < writerCores; w++ {
		core := w
		go func() {
			defer wg.Done()
			_ = wal.PinWorker(core, uint32(core))
			for b := 0; b < batchesPerWorker; b++ {
				if _, err := engine.AppendAtoms(batch); err != nil {
					log.Fatal(err)
				}
			}
		}()
	}
	wg.Wait()
	elapsed := time.Since(start)

	for i := 0; i < batchCount; i += 64 {
		batch[i].SeqID = uint64(i + 1)
		tree.ProjectAtom(batch[i])
	}

	close(stopFlusher)
	flusherWG.Wait()

	written, shed, stalls := engine.ScrapeTelemetry(uint32(writerCores))
	engine.Close()
	fmt.Printf("Committed: %d Atoms | Shed: %d | Stalls: %d | Elapsed: %v\n", written, shed, stalls, elapsed)
	fmt.Printf("Throughput: %.2f M Atoms/sec | %.2f GB/sec\n",
		(float64(written)/elapsed.Seconds())/1e6,
		(float64(written*64)/(1024*1024*1024))/elapsed.Seconds())
	fmt.Printf("AAA Live Announcement: %q\n", tree.announcement)

	segments, _ := filepath.Glob(filepath.Join(coldDir, "atoms_*.wal"))
	for _, seg := range segments {
		_, count, err := wal.VerifyAtomSegment(seg, 0x12345678)
		if err != nil {
			log.Fatalf("[DST FAIL] %v", err)
		}
		fmt.Printf("[DST PASS] %s verified (%d 64-byte Atoms)\n", seg, count)
	}
}
