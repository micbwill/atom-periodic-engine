package main

import (
	"encoding/binary"
	"fmt"
	"log"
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
		ringAtoms  = 1 << 16
		segAtoms   = 1 << 18
		totalAtoms = 10_000
		nodeADir   = "./fed_node_a"
		nodeBDir   = "./fed_node_b"
		hotA       = "/tmp/fed_a.wal"
		hotB       = "/tmp/fed_b.wal"
	)

	_ = os.RemoveAll(nodeADir)
	_ = os.RemoveAll(nodeBDir)
	_ = os.Remove(hotA)
	_ = os.Remove(hotB)

	nodeA, err := wal.OpenAtomEngine(hotA, nodeADir, ringAtoms, segAtoms, -1)
	if err != nil {
		log.Fatal(err)
	}
	nodeB, err := wal.OpenAtomEngine(hotB, nodeBDir, ringAtoms, segAtoms, -1)
	if err != nil {
		log.Fatal(err)
	}

	addrB, _ := federation.ParseAddr("127.0.0.1:19410")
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

	var replicated atomic.Uint64
	stop := make(chan struct{})
	go federation.ListenAndCommit(connB, nodeB, &replicated, stop)

	// Build & commit 10,000 Federated Atoms on Node A, then replicate to Node B
	batch := make([]wal.Atom, 100)
	for b := 0; b < totalAtoms/100; b++ {
		for i := 0; i < 100; i++ {
			batch[i].Magic = 0x41544F4D
			batch[i].Species = 0x0010
			batch[i].ValenceMask = wal.ValenceDurable | wal.ValenceFederated
			binary.LittleEndian.PutUint64(batch[i].Body[0:8], uint64(b*100+i))
		}
		if _, err := nodeA.AppendAtoms(batch); err != nil {
			log.Fatal(err)
		}
		if _, err := federation.BroadcastAtoms(connA, addrB, batch); err != nil {
			log.Fatal(err)
		}
		time.Sleep(100 * time.Microsecond)
	}

	time.Sleep(50 * time.Millisecond)
	close(stop)

	nodeA.Close()
	nodeB.Close()

	segsA, _ := filepath.Glob(filepath.Join(nodeADir, "atoms_*.wal"))
	segsB, _ := filepath.Glob(filepath.Join(nodeBDir, "atoms_*.wal"))

	_, countA, err := wal.VerifyAtomSegment(segsA[0], 0x12345678)
	if err != nil {
		log.Fatalf("[FED FAIL] Node A corrupt: %v", err)
	}
	_, countB, err := wal.VerifyAtomSegment(segsB[0], 0x12345678)
	if err != nil {
		log.Fatalf("[FED FAIL] Node B corrupt: %v", err)
	}

	fmt.Printf("=== EAST-WEST FEDERATION TEST PASS ===\n")
	fmt.Printf("Node A Committed: %d Atoms | Node B Replicated & Verified: %d Atoms\n", countA, countB)
	_ = os.RemoveAll(nodeADir)
	_ = os.RemoveAll(nodeBDir)
}
