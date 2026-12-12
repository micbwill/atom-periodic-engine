package main

import (
	"fmt"
	"log"
	"os"
	"time"

	"atom-periodic-engine/pkg/ledger"
	"atom-periodic-engine/pkg/wal"
)

func main() {
	const (
		numAccounts = 65_536
		totalTx     = 2_000_000
		batchSize   = 512
		coldDir     = "./ledger_atoms"
		hotPath     = "/tmp/ledger_wal.mmap"
	)

	_ = os.RemoveAll(coldDir)
	_ = os.Remove(hotPath)
	_ = wal.PinWorker(0, 0)

	eng, err := wal.OpenAtomEngine(hotPath, coldDir, 1<<22, 1<<23, -1)
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		eng.Close()
		_ = os.RemoveAll(coldDir)
		_ = os.Remove(hotPath)
	}()

	l := ledger.NewLedger(numAccounts)
	defer l.Close()

	for i := uint32(0); i < numAccounts; i++ {
		l.SeedAccount(i, 1_000_000_000, ledger.FlagNoOverdraft)
	}

	batch := make([]wal.Atom, batchSize)
	for i := 0; i < batchSize; i++ {
		dr := uint32((i * 7) % numAccounts)
		cr := uint32((i*7 + 1) % numAccounts)
		ledger.EncodeTransfer(&batch[i], dr, cr, 100, ledger.FlagNoOverdraft)
	}

	batches := totalTx / batchSize
	start := time.Now()
	for b := 0; b < batches; b++ {
		l.ExecuteBatch(eng, batch)
	}
	elapsed := time.Since(start)

	committed, rejected, volume := l.Stats()
	txPerSec := float64(committed) / elapsed.Seconds()

	fmt.Printf("=== DOUBLE-ENTRY FINANCIAL LEDGER BENCHMARK ===\n")
	fmt.Printf("Committed ACID Transfers : %d | Rejected: %d | Total Volume: $%.2fM\n",
		committed, rejected, float64(volume)/1e8)
	fmt.Printf("Elapsed Time             : %v\n", elapsed)
	fmt.Printf("Sustained Throughput     : %.2f Million Double-Entry Transfers/sec\n", txPerSec/1e6)
}
