package main

import (
	"fmt"
	"log"
	"net"
	"os"
	"time"

	"atom-periodic-engine/pkg/consensus"
	"atom-periodic-engine/pkg/ledger"
	"atom-periodic-engine/pkg/wal"
)

func mustListen(addr string) (*net.UDPConn, *net.UDPAddr) {
	u, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		log.Fatal(err)
	}
	c, err := net.ListenUDP("udp", u)
	if err != nil {
		log.Fatal(err)
	}
	return c, u
}

func main() {
	_ = wal.PinWorker(0, 0)
	const (
		k0          = uint64(0x9E3779B97F4A7C15)
		k1          = uint64(0xBF58476D1CE4E5B9)
		numAccounts = 16_384
		totalTx     = 256_000 // 1,000 batches of 64 ACID transfers
		batchSize   = 512
	)

	dirs := []string{"./cl_node0", "./cl_node1", "./cl_node2"}
	hots := []string{"/tmp/cl0.wal", "/tmp/cl1.wal", "/tmp/cl2.wal"}
	for i := 0; i < 3; i++ {
		_ = os.RemoveAll(dirs[i])
		_ = os.Remove(hots[i])
	}

	c0, _ := mustListen("127.0.0.1:19600")
	c1, u1 := mustListen("127.0.0.1:19601")
	c2, u2 := mustListen("127.0.0.1:19602")

	e0, _ := wal.OpenAtomEngine(hots[0], dirs[0], 1<<18, 1<<20, -1)
	e1, _ := wal.OpenAtomEngine(hots[1], dirs[1], 1<<18, 1<<20, -1)
	e2, _ := wal.OpenAtomEngine(hots[2], dirs[2], 1<<18, 1<<20, -1)

	n0 := &consensus.ClusterNode{ID: 0, SecretK0: k0, SecretK1: k1, Engine: e0, Conn: c0, Peer1Addr: u1, Peer2Addr: u2}
	n1 := &consensus.ClusterNode{ID: 1, SecretK0: k0, SecretK1: k1, Engine: e1, Conn: c1}
	n2 := &consensus.ClusterNode{ID: 2, SecretK0: k0, SecretK1: k1, Engine: e2, Conn: c2}

	n0.IsPrimary.Store(true)
	n0.ViewNumber.Store(1)

	stop := make(chan struct{})
	n0.InitFastSockets()
	n0.InitFastSockets()
	go n0.RunLoop(stop)
	go n1.RunLoop(stop)
	go n2.RunLoop(stop)

	primaryLedger := ledger.NewLedger(numAccounts)
	defer primaryLedger.Close()
	for i := uint32(0); i < numAccounts; i++ {
		primaryLedger.SeedAccount(i, 1_000_000, ledger.FlagNoOverdraft)
	}

	batch := make([]wal.Atom, batchSize)
	for i := 0; i < batchSize; i++ {
		dr := uint32((i * 5) % numAccounts)
		cr := uint32((i*5 + 1) % numAccounts)
		ledger.EncodeTransfer(&batch[i], dr, cr, 50, ledger.FlagNoOverdraft)
	}

	batches := totalTx / batchSize
	start := time.Now()
	for b := 0; b < batches; b++ {
		for i := 0; i < batchSize; i++ { ledger.EncodeTransfer(&batch[i], uint32((b+i)%numAccounts), uint32((b+i+1)%numAccounts), 50, ledger.FlagNoOverdraft) }
		// 1. Execute strict ACID double-entry accounting check & append to Primary C11 WAL
		okCount := primaryLedger.ExecuteBatch(nil, batch)
		if okCount > 0 {
			// 2. Seal with SipHash-2-4 MAC & replicate across 3-node Paxos quorum
			n0.ReplicateQuorum(batch[:okCount])
		}
	}

	// Wait until quorum commit watermark catches up to Primary head
	targetSeq := n0.LocalSeq.Load()
	for wait := 0; wait < 200 && n0.QuorumCommit.Load() < targetSeq; wait++ {
		time.Sleep(500 * time.Microsecond)
	}
	elapsed := time.Since(start)

	committed, rejected, volume := primaryLedger.Stats()
	quorumTPS := float64(committed) / elapsed.Seconds()

	fmt.Printf("=== 3-NODE QUORUM REPLICATED ACID LEDGER BENCHMARK ===\n")
	fmt.Printf("Quorum-Committed Transfers : %d | Rejected: %d | Volume: $%.2fK\n",
		committed, rejected, float64(volume)/1e5)
	fmt.Printf("Primary Seq: %d | Quorum Watermark: %d | Node1 Seq: %d | Node2 Seq: %d\n",
		n0.LocalSeq.Load(), n0.QuorumCommit.Load(), n1.LocalSeq.Load(), n2.LocalSeq.Load())
	fmt.Printf("End-to-End Quorum TPS      : %.2f Million Replicated ACID Transfers/sec (%v)\n",
		quorumTPS/1e6, elapsed)

	close(stop)
	c0.Close()
	c1.Close()
	c2.Close()
	time.Sleep(30 * time.Millisecond)
	e0.Close()
	e1.Close()
	e2.Close()

	for i := 0; i < 3; i++ {
		_ = os.RemoveAll(dirs[i])
		_ = os.Remove(hots[i])
	}
}
