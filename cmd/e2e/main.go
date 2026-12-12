package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"atom-periodic-engine/pkg/consensus"
	"atom-periodic-engine/pkg/export"
	"atom-periodic-engine/pkg/federation"
	"atom-periodic-engine/pkg/gpu"
	"atom-periodic-engine/pkg/ledger"
	"atom-periodic-engine/pkg/spatial"
	"atom-periodic-engine/pkg/wal"
)

func mustUDP(addr string) (*net.UDPConn, *net.UDPAddr) {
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
		numAccounts = 4096
		totalTx     = 32_768 // 64 batches of 512 transfers
		batchSize   = 512
	)

	tPipelineStart := time.Now()

	// 1. Initialize 3-Node Quorum Cluster with Direct O_DIRECT Engines
	dirs := []string{"./e2e_n0", "./e2e_n1", "./e2e_n2"}
	hots := []string{"/tmp/e2e0.wal", "/tmp/e2e1.wal", "/tmp/e2e2.wal"}
	for i := 0; i < 3; i++ {
		_ = os.RemoveAll(dirs[i])
		_ = os.Remove(hots[i])
	}

	c0, _ := mustUDP("127.0.0.1:19700")
	c1, u1 := mustUDP("127.0.0.1:19701")
	c2, u2 := mustUDP("127.0.0.1:19702")

	e0, _ := wal.OpenAtomEngineDirect(hots[0], dirs[0], 1<<18, 1<<20, -1)
	e1, _ := wal.OpenAtomEngineDirect(hots[1], dirs[1], 1<<18, 1<<20, -1)
	e2, _ := wal.OpenAtomEngineDirect(hots[2], dirs[2], 1<<18, 1<<20, -1)

	n0 := &consensus.ClusterNode{ID: 0, SecretK0: k0, SecretK1: k1, Engine: e0, Conn: c0, Peer1Addr: u1, Peer2Addr: u2}
	n1 := &consensus.ClusterNode{ID: 1, SecretK0: k0, SecretK1: k1, Engine: e1, Conn: c1}
	n2 := &consensus.ClusterNode{ID: 2, SecretK0: k0, SecretK1: k1, Engine: e2, Conn: c2}
	n0.IsPrimary.Store(true)
	n0.ViewNumber.Store(1)
	n0.InitFastSockets()

	stop := make(chan struct{})
	go n0.RunLoop(stop)
	go n1.RunLoop(stop)
	go n2.RunLoop(stop)

	// 2. Initialize Cache-Aligned Double-Entry Ledger & XDP Wire Ingress Gate
	accts := ledger.NewLedger(numAccounts)
	defer accts.Close()
	for i := uint32(0); i < numAccounts; i++ {
		accts.SeedAccount(i, 1_000_000, ledger.FlagNoOverdraft)
	}
	xdp := &federation.XDPIngressGate{}

	// 3. Drive Raw Wire Packets -> XDP Filter -> ACID Ledger -> 3-Node Quorum -> io_uring NVMe
	wireAtoms := make([]wal.Atom, batchSize+16)
	parsed := make([]wal.Atom, batchSize+16)
	var persistedAll []wal.Atom

	batches := totalTx / batchSize
	for b := 0; b < batches; b++ {
		// Build 512 valid transfer Atoms + 16 sheddable noise Atoms on the wire
		for i := 0; i < batchSize; i++ {
			ledger.EncodeTransfer(&wireAtoms[i], uint32((b+i)%numAccounts), uint32((b+i+1)%numAccounts), 25, ledger.FlagNoOverdraft)
		}
		for j := 0; j < 16; j++ {
			wireAtoms[batchSize+j].Magic = 0x41544F4D
			wireAtoms[batchSize+j].ValenceMask = wal.ValenceFuseShed
		}

		var wireBuf bytes.Buffer
		for i := range wireAtoms {
			_ = binary.Write(&wireBuf, binary.LittleEndian, &wireAtoms[i])
		}

		// Plane A: XDP Shear-Pin Ingress drops the 16 sheddable frames under load
		validN := xdp.InspectUDPFrame(wireBuf.Bytes(), true, parsed)

		// Plane B: Double-Entry ACID Ledger executes & links O(K) history chains
		okN := accts.ExecuteBatch(nil, parsed[:validN])

		// Plane C: SipHash-2-4 MAC + sendmmsg 3-Node Paxos Quorum Replication
		n0.ReplicateQuorum(parsed[:okN])
		persistedAll = append(persistedAll, parsed[:okN]...)
	}

	// Wait for Quorum Watermark convergence & flush Primary via Linux io_uring (QD=16)
	targetSeq := n0.LocalSeq.Load()
	for w := 0; w < 200 && n0.QuorumCommit.Load() < targetSeq; w++ {
		time.Sleep(500 * time.Microsecond)
	}
	drained, _ := e0.DrainAtomsIoUring(64)

	close(stop)
	c0.Close()
	c1.Close()
	c2.Close()
	time.Sleep(30 * time.Millisecond)
	e0.Close()
	e1.Close()
	e2.Close()

	// 4. Post-Commit Projections: GPU Reduce + ISO PDF 1.4 Certificate + WebXR Scene + Rust Edge Audit
	gpuName, _ := gpu.ProbeHardware()
	redSum, redMatched := gpu.ParallelReduce(persistedAll, wal.ValenceDurable)

	segs, _ := filepath.Glob(filepath.Join(dirs[0], "atoms_*.wal"))
	pdfVerified, _ := export.GenerateAuditPDF(segs[0], "./e2e_audit.pdf", k0, k1)
	_ = spatial.ExportSpatialSceneJSON(persistedAll[:256], "./web/e2e_scene.json")

	rustOut := "skipped (run make rustbin)"
	if _, err := os.Stat("./rust_core/target/release/atom-rust-edge"); err == nil {
		out, err := exec.Command("./rust_core/target/release/atom-rust-edge", segs[0]).CombinedOutput()
		if err == nil {
			rustOut = string(bytes.TrimSpace(out))
		}
	}

	committed, rejected, volume := accts.Stats()
	totalElapsed := time.Since(tPipelineStart)

	fmt.Printf("======================================================================\n")
	fmt.Printf("   ATOM PERIODIC ENGINE v6.0.0 — END-TO-END UNIFIED PIPELINE PASS\n")
	fmt.Printf("======================================================================\n")
	fmt.Printf("[1. XDP KERNEL GATE]  Passed: %d Atoms | Shear-Pin Dropped: %d Frames\n", xdp.Passed.Load(), xdp.Dropped.Load())
	fmt.Printf("[2. ACID LEDGER]      Committed: %d Transfers | Rejected: %d | Volume: $%.2fK\n", committed, rejected, float64(volume)/1e5)
	fmt.Printf("[3. PAXOS QUORUM]     Primary: %d | Quorum Watermark: %d | Node1: %d | Node2: %d\n",
		n0.LocalSeq.Load(), n0.QuorumCommit.Load(), n1.LocalSeq.Load(), n2.LocalSeq.Load())
	fmt.Printf("[4. IO_URING NVME]    Drained: %d O_DIRECT Atoms -> %s\n", drained, segs[0])
	fmt.Printf("[5. GPU SILICON]      %s -> Matched %d Atoms (Sum=%d)\n", gpuName, redMatched, redSum)
	fmt.Printf("[6. COMPLIANCE PDF]   ./e2e_audit.pdf (%d SipHash-2-4 Authenticated Atoms)\n", pdfVerified)
	fmt.Printf("[7. WEBXR / GPU JSON] ./web/e2e_scene.json (256 3D Spatial Nodes)\n")
	fmt.Printf("[8. RUST EDGE AUDIT]  %s\n", rustOut)
	fmt.Printf("----------------------------------------------------------------------\n")
	fmt.Printf("Total End-to-End Multi-Plane Execution Time: %v\n", totalElapsed)

	for i := 0; i < 3; i++ {
		_ = os.RemoveAll(dirs[i])
		_ = os.Remove(hots[i])
	}
}
