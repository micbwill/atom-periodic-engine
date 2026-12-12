package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"log"
	"os"
	"os/exec"
	"sort"
	"sync"
	"time"

	"atom-periodic-engine/pkg/wal"
)

type BenchResult struct {
	Name       string
	Throughput float64
	P50        time.Duration
	P99        time.Duration
	P999       time.Duration
}

func calcStats(name string, events int, elapsed time.Duration, lats []time.Duration) BenchResult {
	sort.Slice(lats, func(i, j int) bool { return lats[i] < lats[j] })
	p50 := lats[int(float64(len(lats)-1)*0.50)]
	p99 := lats[int(float64(len(lats)-1)*0.99)]
	p999 := lats[int(float64(len(lats)-1)*0.999)]
	return BenchResult{
		Name:       name,
		Throughput: (float64(events) / elapsed.Seconds()) / 1e6,
		P50:        p50,
		P99:        p99,
		P999:       p999,
	}
}

// 1. Atom Periodic Engine (C11 Lock-Free TLAB + 64B Cache-Line Atoms)
func runAtomEngine(batches, batchSize int) BenchResult {
	dir, _ := os.MkdirTemp("", "arena-atom-*")
	defer os.RemoveAll(dir)
	_ = wal.PinWorker(0, 0)

	eng, err := wal.OpenAtomEngine(dir+"/hot.wal", dir+"/cold", 1<<20, 1<<22, -1)
	if err != nil {
		log.Fatal(err)
	}
	defer eng.Close()

	batch := make([]wal.Atom, batchSize)
	for i := range batch {
		batch[i].Magic = 0x41544F4D
		batch[i].Species = 1
		batch[i].ValenceMask = wal.ValenceDurable | wal.ValenceFederated
		binary.LittleEndian.PutUint64(batch[i].Body[0:8], uint64(i*10))
	}

	lats := make([]time.Duration, batches)
	tStart := time.Now()
	for b := 0; b < batches; b++ {
		t0 := time.Now()
		_, _ = eng.AppendAtoms(batch)
		lats[b] = time.Since(t0)
	}
	return calcStats("1. Atom Periodic Engine (C11)", batches*batchSize, time.Since(tStart), lats)
}

// 2. Pure-Go Channel + Binary Framed Buffer (NATS / Go Streaming Baseline)
func runGoChannelStream(batches, batchSize int) BenchResult {
	f, _ := os.CreateTemp("", "arena-gochan-*")
	defer func() { _ = f.Close(); _ = os.Remove(f.Name()) }()

	bw := bufio.NewWriterSize(f, 64*1024)
	ch := make(chan []byte, 64)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for frame := range ch {
			_, _ = bw.Write(frame)
		}
		_ = bw.Flush()
	}()

	lats := make([]time.Duration, batches)
	tStart := time.Now()
	var seq uint64
	for b := 0; b < batches; b++ {
		t0 := time.Now()
		buf := make([]byte, batchSize*64)
		for i := 0; i < batchSize; i++ {
			seq++
			off := i * 64
			binary.LittleEndian.PutUint32(buf[off:off+4], 0x41544F4D)
			binary.LittleEndian.PutUint64(buf[off+8:off+16], seq)
			binary.LittleEndian.PutUint64(buf[off+40:off+48], seq*10)
		}
		ch <- buf
		lats[b] = time.Since(t0)
	}
	close(ch)
	wg.Wait()
	return calcStats("2. Go Channel + Binary Stream", batches*batchSize, time.Since(tStart), lats)
}

// 3. LSM-Style Memtable + Length-Prefixed CRC32 Framed WAL (RocksDB / Pebble Write Path)
func runLSMWritePath(batches, batchSize int) BenchResult {
	f, _ := os.CreateTemp("", "arena-lsm-*")
	defer func() { _ = f.Close(); _ = os.Remove(f.Name()) }()

	bw := bufio.NewWriterSize(f, 64*1024)
	memtable := make(map[uint64][]byte, batches*batchSize)
	var mu sync.Mutex
	table := crc32.MakeTable(crc32.Castagnoli)

	lats := make([]time.Duration, batches)
	tStart := time.Now()
	var seq uint64
	for b := 0; b < batches; b++ {
		t0 := time.Now()
		mu.Lock()
		var frame bytes.Buffer
		for i := 0; i < batchSize; i++ {
			seq++
			val := make([]byte, 24)
			binary.LittleEndian.PutUint64(val[0:8], seq)
			binary.LittleEndian.PutUint64(val[8:16], seq*10)
			csum := crc32.Checksum(val, table)
			_ = binary.Write(&frame, binary.LittleEndian, uint32(len(val)))
			_ = binary.Write(&frame, binary.LittleEndian, csum)
			frame.Write(val)
			memtable[seq] = val
		}
		_, _ = bw.Write(frame.Bytes())
		_ = bw.Flush()
		mu.Unlock()
		lats[b] = time.Since(t0)
	}
	return calcStats("3. LSM Memtable + Framed WAL", batches*batchSize, time.Since(tStart), lats)
}

// 4. Legacy JSON + BufIO Log
func runLegacyJSON(batches, batchSize int) BenchResult {
	f, _ := os.CreateTemp("", "arena-json-*")
	defer func() { _ = f.Close(); _ = os.Remove(f.Name()) }()

	bw := bufio.NewWriterSize(f, 64*1024)
	type row struct {
		Seq uint64 `json:"seq"`
		Val uint64 `json:"val"`
	}

	lats := make([]time.Duration, batches)
	tStart := time.Now()
	var seq uint64
	for b := 0; b < batches; b++ {
		t0 := time.Now()
		for i := 0; i < batchSize; i++ {
			seq++
			raw, _ := json.Marshal(row{Seq: seq, Val: seq * 10})
			_, _ = bw.Write(raw)
			_ = bw.WriteByte('\n')
		}
		_ = bw.Flush()
		lats[b] = time.Since(t0)
	}
	return calcStats("4. Legacy JSON + BufIO", batches*batchSize, time.Since(tStart), lats)
}

// 5. Embedded SQLite3 WAL Mode (if sqlite3 CLI is installed)
func runSQLiteWAL(batches, batchSize int) *BenchResult {
	if _, err := exec.LookPath("sqlite3"); err != nil {
		return nil
	}
	dbFile, _ := os.CreateTemp("", "arena-sqlite-*.db")
	dbPath := dbFile.Name()
	_ = dbFile.Close()
	defer func() {
		_ = os.Remove(dbPath)
		_ = os.Remove(dbPath + "-wal")
		_ = os.Remove(dbPath + "-shm")
	}()

	var sqlScript bytes.Buffer
	sqlScript.WriteString("PRAGMA journal_mode=WAL; PRAGMA synchronous=NORMAL; CREATE TABLE events(seq INTEGER PRIMARY KEY, val INTEGER);\n")
	var seq uint64
	for b := 0; b < batches; b++ {
		sqlScript.WriteString("BEGIN;\n")
		for i := 0; i < batchSize; i++ {
			seq++
			fmt.Fprintf(&sqlScript, "INSERT INTO events VALUES(%d,%d);\n", seq, seq*10)
		}
		sqlScript.WriteString("COMMIT;\n")
	}

	tStart := time.Now()
	cmd := exec.Command("sqlite3", dbPath)
	cmd.Stdin = &sqlScript
	if err := cmd.Run(); err != nil {
		return nil
	}
	elapsed := time.Since(tStart)
	avgBatch := elapsed / time.Duration(batches)
	return &BenchResult{
		Name:       "5. SQLite3 (WAL + Sync=NORMAL)",
		Throughput: (float64(batches*batchSize) / elapsed.Seconds()) / 1e6,
		P50:        avgBatch,
		P99:        avgBatch,
		P999:       avgBatch,
	}
}

func main() {
	const (
		batches   = 256
		batchSize = 512
		total     = batches * batchSize
	)

	results := []BenchResult{
		runAtomEngine(batches, batchSize),
		runGoChannelStream(batches, batchSize),
		runLSMWritePath(batches, batchSize),
		runLegacyJSON(batches, batchSize),
	}
	if sq := runSQLiteWAL(batches, batchSize); sq != nil {
		results = append(results, *sq)
	}

	fmt.Printf("=== 5-WAY STORAGE & STREAMING BENCHMARK ARENA (%d Events | %d-Record Batches) ===\n", total, batchSize)
	fmt.Printf("%-32s | %-13s | %-11s | %-11s | %-11s\n", "Architecture", "Throughput", "p50 Batch", "p99 Batch", "p99.9 Batch")
	fmt.Printf("---------------------------------|---------------|-------------|-------------|------------\n")
	for _, r := range results {
		fmt.Printf("%-32s | %8.2f M/s  | %-11v | %-11v | %-11v\n",
			r.Name, r.Throughput,
			r.P50.Round(time.Nanosecond),
			r.P99.Round(time.Nanosecond),
			r.P999.Round(time.Nanosecond))
	}
}
