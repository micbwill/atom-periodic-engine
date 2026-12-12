package consensus

import (
	"bytes"
	"encoding/binary"
	"net"
	"sync/atomic"

	"atom-periodic-engine/pkg/wal"
)

const (
	SpeciesCommitAck = 0xFF02
	SpeciesViewChange = 0xFF03
)

type ClusterNode struct {
	ID            uint16
	IsPrimary     atomic.Bool
	ViewNumber    atomic.Uint32
	LocalSeq      atomic.Uint64
	QuorumCommit  atomic.Uint64
	AckedByPeer1  atomic.Uint64
	AckedByPeer2  atomic.Uint64
	Engine        *wal.AtomEngine
	Conn          *net.UDPConn
	Peer1Addr     *net.UDPAddr
	Peer2Addr     *net.UDPAddr
}

// ReplicateQuorum broadcasts Atoms with piggybacked QuorumCommit watermark and advances commit on fastest backup ACK.
func (n *ClusterNode) ReplicateQuorum(batch []wal.Atom) {
	if len(batch) == 0 {
		return
	}
	_, _ = n.Engine.AppendAtoms(batch)
	newSeq := n.LocalSeq.Add(uint64(len(batch)))
	commitWatermark := n.QuorumCommit.Load()

	var buf bytes.Buffer
	for i := range batch {
		frame := batch[i]
		frame.SeqID = newSeq - uint64(len(batch)-1-i)
		// Piggyback current QuorumCommit watermark inside DeadlineTSC when not expired
		frame.DeadlineTSC = commitWatermark
		_ = binary.Write(&buf, binary.LittleEndian, &frame)

		if buf.Len() >= 1280 {
			if n.Peer1Addr != nil {
				_, _ = n.Conn.WriteToUDP(buf.Bytes(), n.Peer1Addr)
			}
			if n.Peer2Addr != nil {
				_, _ = n.Conn.WriteToUDP(buf.Bytes(), n.Peer2Addr)
			}
			buf.Reset()
		}
	}
	if buf.Len() > 0 {
		if n.Peer1Addr != nil {
			_, _ = n.Conn.WriteToUDP(buf.Bytes(), n.Peer1Addr)
		}
		if n.Peer2Addr != nil {
			_, _ = n.Conn.WriteToUDP(buf.Bytes(), n.Peer2Addr)
		}
	}
}

// RunLoop handles incoming replicated Atoms (on Replicas) and Quorum ACKs (on Primary).
func (n *ClusterNode) RunLoop(stop <-chan struct{}) {
	pkt := make([]byte, 2048)
	batch := make([]wal.Atom, 0, 32)

	for {
		select {
		case <-stop:
			return
		default:
			bytesRead, srcAddr, err := n.Conn.ReadFromUDP(pkt)
			if err != nil || bytesRead < 64 {
				continue
			}

			count := bytesRead / 64
			batch = batch[:0]
			r := bytes.NewReader(pkt[:count*64])

			for i := 0; i < count; i++ {
				var a wal.Atom
				if err := binary.Read(r, binary.LittleEndian, &a); err != nil || a.Magic != 0x41544F4D {
					continue
				}

				if a.Species == SpeciesCommitAck && n.IsPrimary.Load() {
					peerID := binary.LittleEndian.Uint16(a.Body[0:2])
					if peerID == 1 && a.SeqID > n.AckedByPeer1.Load() {
						n.AckedByPeer1.Store(a.SeqID)
					} else if peerID == 2 && a.SeqID > n.AckedByPeer2.Load() {
						n.AckedByPeer2.Store(a.SeqID)
					}
					// Flexible Paxos 2-of-3 Quorum: commit as soon as Primary + fastest Replica agree
					fastestPeer := n.AckedByPeer1.Load()
					if n.AckedByPeer2.Load() > fastestPeer {
						fastestPeer = n.AckedByPeer2.Load()
					}
					if fastestPeer > n.QuorumCommit.Load() {
						n.QuorumCommit.Store(fastestPeer)
					}
				} else if !n.IsPrimary.Load() {
					// Backup replica applies piggybacked commit watermark & appends Atom
					if a.DeadlineTSC > n.QuorumCommit.Load() {
						n.QuorumCommit.Store(a.DeadlineTSC)
					}
					a.DeadlineTSC = 0
					batch = append(batch, a)
				}
			}

			if len(batch) > 0 && !n.IsPrimary.Load() {
				_, _ = n.Engine.AppendAtoms(batch)
				lastSeq := batch[len(batch)-1].SeqID
				n.LocalSeq.Store(lastSeq)

				// Send compact 64-byte Quorum ACK back to Primary
				var ack wal.Atom
				ack.Magic = 0x41544F4D
				ack.Species = SpeciesCommitAck
				ack.SeqID = lastSeq
				binary.LittleEndian.PutUint16(ack.Body[0:2], n.ID)
				var ackBuf bytes.Buffer
				_ = binary.Write(&ackBuf, binary.LittleEndian, &ack)
				_, _ = n.Conn.WriteToUDP(ackBuf.Bytes(), srcAddr)
			}
		}
	}
}
