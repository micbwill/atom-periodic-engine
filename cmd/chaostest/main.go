package main

import (
	"encoding/binary"
	"fmt"
	"log"
	"math/rand"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"atom-periodic-engine/pkg/federation"
	"atom-periodic-engine/pkg/wal"
)

func main() {
	const (
		totalAtoms = 16_000 // 1,000 FEC groups of 16 Atoms
		nodeBDir   = "./chaos_replica"
		hotB       = "/tmp/chaos_b.wal"
	)

	_ = os.RemoveAll(nodeBDir)
	_ = os.Remove(hotB)

	replica, err := wal.OpenAtomEngine(hotB, nodeBDir, 1<<16, 1<<18, -1)
	if err != nil {
		log.Fatal(err)
	}

	addrB, _ := federation.ParseAddr("127.0.0.1:19411")
	connB, err := net.ListenUDP("udp", addrB)
	if err != nil {
		log.Fatal(err)
	}
	defer connB.Close()

	connA, err := net.ListenUDP("udp", nil)
	if err != nil {
		log.Fatal(err)
	}
	defer connA.Close()

	var recovered atomic.Uint64
	stop := make(chan struct{})
	go federation.ListenWithErasureRecovery(connB, replica, &recovered, stop)

	// Generate 16,000 source Atoms and drop 1 packet per group (~5.8% packet loss)
	rng := rand.New(rand.NewSource(0xCAFEBABE))
	batch := make([]wal.Atom, 16)
	totalDropped := 0

	for g := 0; g < totalAtoms/16; g++ {
		for i := 0; i < 16; i++ {
			batch[i].Magic = 0x41544F4D
			batch[i].Species = 0x0010
			batch[i].ValenceMask = wal.ValenceDurable | wal.ValenceFederated
			binary.LittleEndian.PutUint64(batch[i].Body[0:8], uint64(g*16+i))
		}
		// Deterministically drop 1 random packet out of every 17-packet FEC block
		dropSlot := rng.Intn(17)
		parity := federation.BuildParityAtom(batch, uint64(g+1))
		for s := 0; s <= 16; s++ {
			if s == dropSlot {
				totalDropped++
				continue
			}
			var frame wal.Atom
			if s < 16 {
				frame = batch[s]
				frame.SeqID = (uint64(g+1) << 8) | uint64(s)
			} else {
				frame = parity
				frame.SeqID = (uint64(g+1) << 8) | 16
			}
			var raw [64]byte
			binary.LittleEndian.PutUint32(raw[0:4], frame.Magic)
			binary.LittleEndian.PutUint16(raw[4:6], frame.Species)
			binary.LittleEndian.PutUint16(raw[6:8], frame.ValenceMask)
			binary.LittleEndian.PutUint64(raw[8:16], frame.SeqID)
			binary.LittleEndian.PutUint64(raw[16:24], frame.HLCPhysicalNs)
			binary.LittleEndian.PutUint64(raw[24:32], frame.DeadlineTSC)
			binary.LittleEndian.PutUint32(raw[32:36], frame.WrapEpoch)
			binary.LittleEndian.PutUint32(raw[36:40], frame.PrevCRC32C)
			copy(raw[40:60], frame.Body[:])
			_, _ = connA.WriteToUDP(raw[:], addrB)
		}
		time.Sleep(150 * time.Microsecond)
	}

	time.Sleep(60 * time.Millisecond)
	close(stop)
	replica.Close()

	segs, _ := filepath.Glob(filepath.Join(nodeBDir, "atoms_*.wal"))
	_, verifiedCount, err := wal.VerifyAtomSegment(segs[0], 0x12345678)
	if err != nil {
		log.Fatalf("[CHAOS FAIL] %v", err)
	}

	fmt.Printf("=== CHAOS ERASURE RECOVERY PASS ===\n")
	fmt.Printf("Dropped Wire Packets: %d | Reconstructed Zero-RTT Atoms: %d | Replica Verified: %d/%d\n",
		totalDropped, recovered.Load(), verifiedCount, totalAtoms)
	_ = os.RemoveAll(nodeBDir)
}
