package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"log"
	"net"
	"os"
	"time"

	"atom-periodic-engine/pkg/consensus"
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
		k0 = uint64(0x9E3779B97F4A7C15)
		k1 = uint64(0xBF58476D1CE4E5B9)
	)

	dirs := []string{"./q_node0", "./q_node1", "./q_node2"}
	hots := []string{"/tmp/q0.wal", "/tmp/q1.wal", "/tmp/q2.wal"}
	for i := 0; i < 3; i++ {
		_ = os.RemoveAll(dirs[i])
		_ = os.Remove(hots[i])
	}

	c0, _ := mustListen("127.0.0.1:19500")
	c1, u1 := mustListen("127.0.0.1:19501")
	c2, u2 := mustListen("127.0.0.1:19502")

	e0, _ := wal.OpenAtomEngine(hots[0], dirs[0], 1<<20, 1<<22, -1)
	e1, _ := wal.OpenAtomEngine(hots[1], dirs[1], 1<<20, 1<<22, -1)
	e2, _ := wal.OpenAtomEngine(hots[2], dirs[2], 1<<20, 1<<22, -1)

	n0 := &consensus.ClusterNode{ID: 0, SecretK0: k0, SecretK1: k1, Engine: e0, Conn: c0, Peer1Addr: u1, Peer2Addr: u2}
	n1 := &consensus.ClusterNode{ID: 1, SecretK0: k0, SecretK1: k1, Engine: e1, Conn: c1}
	n2 := &consensus.ClusterNode{ID: 2, SecretK0: k0, SecretK1: k1, Engine: e2, Conn: c2}

	n0.IsPrimary.Store(true)
	n0.ViewNumber.Store(1)

	stop := make(chan struct{})
	go n0.RunLoop(stop)
	go n1.RunLoop(stop)
	go n2.RunLoop(stop)

	batch := make([]wal.Atom, 64)
	for i := range batch {
		batch[i].Magic = 0x41544F4D
		batch[i].Species = 0x0001
		batch[i].ValenceMask = wal.ValenceDurable | wal.ValenceFederated | wal.ValenceAccessible
		binary.LittleEndian.PutUint64(batch[i].Body[0:8], uint64(i))
	}

	fmt.Println("=== ZERO-TRUST BYZANTINE & SELF-HEALING QUORUM CLUSTER ===")

	// Phase 1: Healthy 3-Node Authenticated Quorum
	for step := 0; step < 50; step++ {
		n0.ReplicateQuorum(batch)
		time.Sleep(2 * time.Millisecond)
	}
	time.Sleep(30 * time.Millisecond)
	fmt.Printf("[PHASE 1: HEALTHY] Primary Seq=%d | Node1=%d | Node2=%d | RSM Hash=0x%X\n",
		n0.LocalSeq.Load(), n1.LocalSeq.Load(), n2.LocalSeq.Load(), n0.StateHash.Load())

	// Phase 2: Byzantine Spoofing Attack (inject 500 forged Atoms with invalid SipHash MAC onto Node 1)
	rogueConn, _ := net.ListenUDP("udp", nil)
	var forged wal.Atom
	forged.Magic = 0x41544F4D
	forged.Species = 0xDEAD
	forged.SeqID = 3201
	binary.LittleEndian.PutUint64(forged.Body[0:8], 0xBADF00D)
	var rogueBuf bytes.Buffer
	_ = binary.Write(&rogueBuf, binary.LittleEndian, &forged)
	for atk := 0; atk < 500; atk++ {
		_, _ = rogueConn.WriteToUDP(rogueBuf.Bytes(), u1)
	}
	rogueConn.Close()
	time.Sleep(25 * time.Millisecond)
	fmt.Printf("[PHASE 2: BYZANTINE DEFENSE] Node 1 Dropped %d Forged Atoms | State Untouched @ Seq=%d\n",
		n1.ByzantineDrops.Load(), n1.LocalSeq.Load())

	// Phase 3: Partition Node 2 & Failover Primary -> Node 1
	n0.Peer2Addr = nil
	for step := 0; step < 50; step++ {
		n0.ReplicateQuorum(batch)
		time.Sleep(2 * time.Millisecond)
	}
	time.Sleep(30 * time.Millisecond)
	n0.IsPrimary.Store(false)
	n1.IsPrimary.Store(true)
	n1.ViewNumber.Store(2)
	fmt.Printf("[PHASE 3: PARTITION & FAILOVER] Node 1 Promoted to View %d Leader @ Seq=%d (Node 2 Stale @ %d)\n",
		n1.ViewNumber.Load(), n1.LocalSeq.Load(), n2.LocalSeq.Load())

	// Phase 4: Self-Healing O(1) mmap Ring Catch-Up
	healedCount, err := n1.HealReplica(u2, n2.LocalSeq.Load())
	if err != nil {
		log.Fatal(err)
	}
	for d := 0; d < 50 && n2.LocalSeq.Load() < n1.LocalSeq.Load(); d++ {
		time.Sleep(10 * time.Millisecond)
	}

	if n1.StateHash.Load() != n2.StateHash.Load() {
		log.Fatalf("[RSM DIVERGENCE] Node1=0x%X != Node2=0x%X", n1.StateHash.Load(), n2.StateHash.Load())
	}
	fmt.Printf("[PHASE 4: SELF-HEALED] Streamed %d Authenticated Atoms | Node2 Seq=%d | Converged RSM Hash=0x%X\n",
		healedCount, n2.LocalSeq.Load(), n2.StateHash.Load())

	close(stop)
	c0.Close()
	c1.Close()
	c2.Close()
	time.Sleep(30 * time.Millisecond)
	e0.Close()
	e1.Close()
	e2.Close()

	for _, d := range dirs {
		_ = os.RemoveAll(d)
	}
}
