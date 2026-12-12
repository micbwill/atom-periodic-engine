package main

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"sort"
	"time"

	"atom-periodic-engine/pkg/wal"
)

type LegacyJSONEvent struct {
	SeqID       uint64 `json:"seq_id"`
	Species     uint16 `json:"species"`
	ValenceMask uint16 `json:"valence_mask"`
	TimestampNs int64  `json:"timestamp_ns"`
	Payload     uint64 `json:"payload"`
}

func percentile(sorted []time.Duration, pct float64) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(float64(len(sorted)-1) * pct)
	return sorted[idx]
}

func benchLegacyJSON(totalBatches, batchSize int) (time.Duration, []time.Duration) {
	path := "/tmp/legacy_json.wal"
	_ = os.Remove(path)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0644)
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		_ = f.Close()
		_ = os.Remove(path)
	}()

	bw := bufio.NewWriterSize(f, 64*1024)
	latencies := make([]time.Duration, totalBatches)

	startAll := time.Now()
	var seq uint64
	for b := 0; b < totalBatches; b++ {
		t0 := time.Now()
		for i := 0; i < batchSize; i++ {
			seq++
			ev := LegacyJSONEvent{
				SeqID:       seq,
				Species:     1,
				ValenceMask: 3,
				TimestampNs: time.Now().UnixNano(),
				Payload:     seq * 100,
			}
			raw, _ := json.Marshal(ev)
			_, _ = bw.Write(raw)
			_ = bw.WriteByte('\n')
		}
		_ = bw.Flush()
		latencies[b] = time.Since(t0)
	}
	elapsed := time.Since(startAll)
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	return elapsed, latencies
}

func benchAtomEngine(totalBatches, batchSize int) (time.Duration, []time.Duration) {
	coldDir := "./compare_atoms"
	hotPath := "/tmp/compare_atom.wal"
	_ = os.RemoveAll(coldDir)
	_ = os.Remove(hotPath)
	_ = wal.PinWorker(0, 0)

	eng, err := wal.OpenAtomEngine(hotPath, coldDir, 1<<20, 1<<22, -1)
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		eng.Close()
		_ = os.RemoveAll(coldDir)
		_ = os.Remove(hotPath)
	}()

	batch := make([]wal.Atom, batchSize)
	for i := range batch {
		batch[i].Magic = 0x41544F4D
		batch[i].Species = 1
		batch[i].ValenceMask = wal.ValenceDurable | wal.ValenceFederated
		binary.LittleEndian.PutUint64(batch[i].Body[0:8], uint64(i*100))
	}

	latencies := make([]time.Duration, totalBatches)
	startAll := time.Now()
	for b := 0; b < totalBatches; b++ {
		t0 := time.Now()
		if _, err := eng.AppendAtoms(batch); err != nil {
			log.Fatal(err)
		}
		latencies[b] = time.Since(t0)
	}
	elapsed := time.Since(startAll)
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	return elapsed, latencies
}

func main() {
	const (
		totalBatches = 1000
		batchSize    = 512
		totalEvents  = totalBatches * batchSize
	)

	legacyElapsed, legacyLat := benchLegacyJSON(totalBatches, batchSize)
	atomElapsed, atomLat := benchAtomEngine(totalBatches, batchSize)

	legacyOps := float64(totalEvents) / legacyElapsed.Seconds()
	atomOps := float64(totalEvents) / atomElapsed.Seconds()
	speedup := atomOps / legacyOps

	fmt.Printf("=== HEAD-TO-HEAD BENCHMARK (%d Events | %d-Record Batches) ===\n", totalEvents, batchSize)
	fmt.Printf("%-24s | %-14s | %-10s | %-10s | %-10s\n", "Engine", "Throughput", "p50 Batch", "p99 Batch", "p99.9 Batch")
	fmt.Printf("-------------------------|----------------|------------|------------|------------\n")
	fmt.Printf("%-24s | %8.2f M/s   | %-10v | %-10v | %-10v\n",
		"Legacy JSON + BufIO", legacyOps/1e6,
		percentile(legacyLat, 0.50).Round(time.Microsecond),
		percentile(legacyLat, 0.99).Round(time.Microsecond),
		percentile(legacyLat, 0.999).Round(time.Microsecond))
	fmt.Printf("%-24s | %8.2f M/s   | %-10v | %-10v | %-10v\n",
		"Atom Periodic Engine", atomOps/1e6,
		percentile(atomLat, 0.50).Round(time.Nanosecond),
		percentile(atomLat, 0.99).Round(time.Nanosecond),
		percentile(atomLat, 0.999).Round(time.Nanosecond))
	fmt.Printf("\nNet Throughput Advantage: %.1fx faster than Legacy JSON WAL\n", speedup)
}
