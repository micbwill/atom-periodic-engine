package consensus

import (
	"bytes"
	"encoding/binary"
	"net"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"atom-periodic-engine/pkg/crypto"
	"atom-periodic-engine/pkg/federation"
	"atom-periodic-engine/pkg/wal"
)

const SpeciesCommitAck = 0xFF02

type ClusterNode struct {
	ID             uint16
	SecretK0       uint64
	SecretK1       uint64
	IsPrimary      atomic.Bool
	ViewNumber     atomic.Uint32
	LocalSeq       atomic.Uint64
	QuorumCommit   atomic.Uint64
	StateHash      atomic.Uint64
	ByzantineDrops atomic.Uint64
	AckedByPeer1   atomic.Uint64
	AckedByPeer2   atomic.Uint64
	Engine         *wal.AtomEngine
	Conn           *net.UDPConn
	Peer1Addr      *net.UDPAddr
	Peer2Addr      *net.UDPAddr

	rawFD   int
	peer1SA syscall.RawSockaddrInet4
	peer2SA syscall.RawSockaddrInet4
	hasRaw  bool
}

func (n *ClusterNode) InitFastSockets() {
	if n.Conn == nil {
		return
	}
	_ = n.Conn.SetReadBuffer(16 * 1024 * 1024)
	_ = n.Conn.SetWriteBuffer(16 * 1024 * 1024)
	fd, sa1, err := federation.RawSockaddr(n.Conn, n.Peer1Addr)
	if err == nil && fd >= 0 {
		n.rawFD = fd
		n.peer1SA = sa1
		if n.Peer2Addr != nil {
			_, sa2, _ := federation.RawSockaddr(n.Conn, n.Peer2Addr)
			n.peer2SA = sa2
		}
		n.hasRaw = true
	}
}

func (n *ClusterNode) ApplyDeterministicRSM(atoms []wal.Atom) {
	h := n.StateHash.Load()
	if h == 0 {
		h = 14695981039346656037
	}
	for i := range atoms {
		h ^= atoms[i].SeqID
		h *= 1099511628211
		h ^= uint64(atoms[i].Species)
		h *= 1099511628211
		h ^= binary.LittleEndian.Uint64(atoms[i].Body[0:8])
		h *= 1099511628211
	}
	n.StateHash.Store(h)
}

func (n *ClusterNode) sendWireBatch(atoms []wal.Atom, commitWatermark uint64, targets ...*net.UDPAddr) {
	wire := make([]wal.Atom, len(atoms))
	for i := range atoms {
		wire[i] = atoms[i]
		wire[i].DeadlineTSC = commitWatermark
		crypto.SealAtomMAC(n.SecretK0, n.SecretK1, &wire[i])
	}

	if n.hasRaw {
		for _, t := range targets {
			if t == nil {
				continue
			}
			if t == n.Peer1Addr {
				_, _ = federation.SendAtomsMmsg(n.rawFD, unsafe.Pointer(&n.peer1SA), uint32(unsafe.Sizeof(n.peer1SA)), wire)
			} else if t == n.Peer2Addr {
				_, _ = federation.SendAtomsMmsg(n.rawFD, unsafe.Pointer(&n.peer2SA), uint32(unsafe.Sizeof(n.peer2SA)), wire)
			} else {
				_, sa, _ := federation.RawSockaddr(n.Conn, t)
				_, _ = federation.SendAtomsMmsg(n.rawFD, unsafe.Pointer(&sa), uint32(unsafe.Sizeof(sa)), wire)
			}
		}
		return
	}

	var buf bytes.Buffer
	for i := range wire {
		_ = binary.Write(&buf, binary.LittleEndian, &wire[i])
		if buf.Len() >= 1280 {
			for _, t := range targets {
				if t != nil {
					_, _ = n.Conn.WriteToUDP(buf.Bytes(), t)
				}
			}
			buf.Reset()
		}
	}
	if buf.Len() > 0 {
		for _, t := range targets {
			if t != nil {
				_, _ = n.Conn.WriteToUDP(buf.Bytes(), t)
			}
		}
	}
}

func (n *ClusterNode) ReplicateQuorum(batch []wal.Atom) {
	if len(batch) == 0 {
		return
	}
	newSeq := n.LocalSeq.Add(uint64(len(batch)))
	for i := range batch {
		batch[i].SeqID = newSeq - uint64(len(batch)-1-i)
		crypto.SealAtomMAC(n.SecretK0, n.SecretK1, &batch[i])
	}
	_, _ = n.Engine.AppendAtoms(batch)
	n.ApplyDeterministicRSM(batch)
	n.sendWireBatch(batch, n.QuorumCommit.Load(), n.Peer1Addr, n.Peer2Addr)
}

func (n *ClusterNode) HealReplica(target *net.UDPAddr, peerCurrentSeq uint64) (int, error) {
	headSeq := n.LocalSeq.Load()
	healed := 0
	cursor := peerCurrentSeq + 1

	for cursor <= headSeq {
		chunk, err := n.Engine.ReadAtoms(cursor, 128)
		if err != nil || len(chunk) == 0 {
			return healed, err
		}
		n.sendWireBatch(chunk, n.QuorumCommit.Load(), target)
		healed += len(chunk)
		cursor += uint64(len(chunk))
		time.Sleep(500 * time.Microsecond)
	}
	return healed, nil
}

func (n *ClusterNode) RunLoop(stop <-chan struct{}) {
	_ = wal.PinWorker(int(n.ID+1), uint32(n.ID+1))
	n.InitFastSockets()
	rxAtoms := make([]wal.Atom, 0, 2048)
	batch := make([]wal.Atom, 0, 2048)

	for {
		select {
		case <-stop:
			return
		default:
			rxAtoms = rxAtoms[:0]
			var srcSA *syscall.SockaddrInet4
			if n.hasRaw {
				rxAtoms, srcSA, _ = federation.RecvAtomsMmsg(n.rawFD, rxAtoms)
			}
			if len(rxAtoms) == 0 {
				time.Sleep(50 * time.Microsecond)
				continue
			}

			batch = batch[:0]
			for i := range rxAtoms {
				a := rxAtoms[i]
				if !crypto.VerifyAtomMAC(n.SecretK0, n.SecretK1, &a) {
					n.ByzantineDrops.Add(1)
					continue
				}

				if a.Species == SpeciesCommitAck && n.IsPrimary.Load() {
					peerID := binary.LittleEndian.Uint16(a.Body[0:2])
					if peerID == 1 && a.SeqID > n.AckedByPeer1.Load() {
						n.AckedByPeer1.Store(a.SeqID)
					} else if peerID == 2 && a.SeqID > n.AckedByPeer2.Load() {
						n.AckedByPeer2.Store(a.SeqID)
					}
					fastest := n.AckedByPeer1.Load()
					if n.AckedByPeer2.Load() > fastest {
						fastest = n.AckedByPeer2.Load()
					}
					if fastest > n.QuorumCommit.Load() {
						n.QuorumCommit.Store(fastest)
					}
				} else if !n.IsPrimary.Load() {
					if a.DeadlineTSC > n.QuorumCommit.Load() {
						n.QuorumCommit.Store(a.DeadlineTSC)
					}
					a.DeadlineTSC = 0
					if a.SeqID == n.LocalSeq.Load()+uint64(len(batch))+1 {
						batch = append(batch, a)
					}
				}
			}

			if len(batch) > 0 && !n.IsPrimary.Load() {
				_, _ = n.Engine.AppendAtoms(batch)
				lastSeq := batch[len(batch)-1].SeqID
				n.LocalSeq.Store(lastSeq)
				n.ApplyDeterministicRSM(batch)

				if srcSA != nil {
					var ack wal.Atom
					ack.Magic = 0x41544F4D
					ack.Species = SpeciesCommitAck
					ack.SeqID = lastSeq
					binary.LittleEndian.PutUint16(ack.Body[0:2], n.ID)
					crypto.SealAtomMAC(n.SecretK0, n.SecretK1, &ack)

					var ackBuf bytes.Buffer
					_ = binary.Write(&ackBuf, binary.LittleEndian, &ack)
					dstUDP := &net.UDPAddr{IP: net.IP(srcSA.Addr[:]), Port: srcSA.Port}
					_, _ = n.Conn.WriteToUDP(ackBuf.Bytes(), dstUDP)
				}
			}
		}
	}
}
