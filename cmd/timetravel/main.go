package main

import (
	"encoding/binary"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"

	"atom-periodic-engine/pkg/crypto"
	"atom-periodic-engine/pkg/wal"
)

func main() {
	const (
		totalAtoms = 131_072 // 2^17 Atoms = 8 MB segment
		coldDir    = "./tt_atoms"
		hotPath    = "/tmp/tt_lattice.wal"
		secretK0   = uint64(0x9E3779B97F4A7C15)
		secretK1   = uint64(0xBF58476D1CE4E5B9)
	)

	_ = os.RemoveAll(coldDir)
	_ = os.Remove(hotPath)
	_ = wal.PinWorker(0, 0)

	engine, err := wal.OpenAtomEngine(hotPath, coldDir, 1<<18, 1<<20, -1)
	if err != nil {
		log.Fatal(err)
	}

	// 1. Ingest 131,072 SipHash-2-4 authenticated Atoms
	batch := make([]wal.Atom, 512)
	for b := 0; b < totalAtoms/512; b++ {
		for i := 0; i < 512; i++ {
			seq := uint64(b*512 + i + 1)
			batch[i].Magic = 0x41544F4D
			batch[i].Species = 0x0042
			batch[i].ValenceMask = wal.ValenceDurable | wal.ValenceFederated
			batch[i].SeqID = seq
			binary.LittleEndian.PutUint64(batch[i].Body[0:8], seq*100)
			binary.LittleEndian.PutUint32(batch[i].Body[8:12], uint32(b))
			crypto.SealAtomMAC(secretK0, secretK1, &batch[i])
		}
		if _, err := engine.AppendAtoms(batch); err != nil {
			log.Fatal(err)
		}
	}
	engine.Close()

	// 2. Zero-copy mmap the persisted cold segment directly as []wal.Atom
	segs, _ := filepath.Glob(filepath.Join(coldDir, "atoms_*.wal"))
	f, err := os.Open(segs[0])
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()

	st, _ := f.Stat()
	rawBytes, err := syscall.Mmap(int(f.Fd()), 0, int(st.Size()), syscall.PROT_READ, syscall.MAP_PRIVATE)
	if err != nil {
		log.Fatal(err)
	}
	defer syscall.Munmap(rawBytes)

	lattice := unsafe.Slice((*wal.Atom)(unsafe.Pointer(&rawBytes[0])), len(rawBytes)/64)

	// Find actual populated length
	n := 0
	for n < len(lattice) && lattice[n].Magic == 0x41544F4D {
		n++
	}

	// 3. O(log2 N) Binary Search directly on disk for target historical TSC timestamp
	targetIdx := 98_765
	targetTSC := lattice[targetIdx].HLCPhysicalNs

	lo, hi, steps, foundIdx := 0, n-1, 0, -1
	for lo <= hi {
		steps++
		mid := lo + (hi-lo)/2
		if lattice[mid].HLCPhysicalNs < targetTSC {
			lo = mid + 1
		} else {
			foundIdx = mid
			hi = mid - 1
		}
	}

	// 4. Verify SipHash-2-4 cryptographic authenticity & replay deterministic state from foundIdx -> end
	var replayHash uint64 = 14695981039346656037
	authenticated := 0
	for i := foundIdx; i < n; i++ {
		if !crypto.VerifyAtomMAC(secretK0, secretK1, &lattice[i]) {
			log.Fatalf("[BYZANTINE ALERT] Forged Atom detected at seq=%d!", lattice[i].SeqID)
		}
		authenticated++
		replayHash ^= lattice[i].SeqID * 1099511628211
	}

	// 5. Prove Byzantine tamper rejection on a forged Atom
	forged := lattice[foundIdx]
	binary.LittleEndian.PutUint64(forged.Body[0:8], 0xDEADBEEF) // Mutate payload without secret key
	if crypto.VerifyAtomMAC(secretK0, secretK1, &forged) {
		log.Fatal("[BYZANTINE FAIL] Forged Atom passed authentication!")
	}

	fmt.Printf("=== O(log N) MMAP TIME-TRAVEL & BYZANTINE AUTH PASS ===\n")
	fmt.Printf("Disk Lattice Size: %d Atoms | Binary Search Steps: %d (O(log2 N) theoretical max: 17)\n", n, steps)
	fmt.Printf("Jumped to Seq=%d (TSC=%d) -> Authenticated & Replayed %d Atoms | StateHash=0x%X\n",
		lattice[foundIdx].SeqID, targetTSC, authenticated, replayHash)
	fmt.Printf("[BYZANTINE PASS] Tampered payload rejected via register-only SipHash-2-4 MAC\n")

	_ = os.RemoveAll(coldDir)
}
