package federation

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net"
	"sync/atomic"

	"atom-periodic-engine/pkg/wal"
)

// BroadcastAtoms ships VALENCE_FEDERATED 64-byte Atoms over UDP with zero JSON/Protobuf overhead.
func BroadcastAtoms(conn *net.UDPConn, target *net.UDPAddr, atoms []wal.Atom) (int, error) {
	var buf bytes.Buffer
	sent := 0
	for i := range atoms {
		if (atoms[i].ValenceMask & wal.ValenceFederated) == 0 {
			continue
		}
		if err := binary.Write(&buf, binary.LittleEndian, &atoms[i]); err != nil {
			return sent, err
		}
		sent++
		// Flush in 20-Atom UDP datagrams (20 * 64B = 1280B, safely under 1500B MTU)
		if sent%20 == 0 {
			if _, err := conn.WriteToUDP(buf.Bytes(), target); err != nil {
				return sent, err
			}
			buf.Reset()
		}
	}
	if buf.Len() > 0 {
		if _, err := conn.WriteToUDP(buf.Bytes(), target); err != nil {
			return sent, err
		}
	}
	return sent, nil
}

// ListenAndCommit receives 64-byte wire Atoms and commits them directly into the replica's C11 WAL.
func ListenAndCommit(conn *net.UDPConn, replica *wal.AtomEngine, receivedCount *atomic.Uint64, stop <-chan struct{}) {
	pkt := make([]byte, 2048)
	batch := make([]wal.Atom, 0, 32)

	for {
		select {
		case <-stop:
			return
		default:
			n, _, err := conn.ReadFromUDP(pkt)
			if err != nil || n < 64 {
				continue
			}
			count := n / 64
			batch = batch[:0]
			reader := bytes.NewReader(pkt[:count*64])
			for i := 0; i < count; i++ {
				var a wal.Atom
				if err := binary.Read(reader, binary.LittleEndian, &a); err == nil && a.Magic == 0x41544F4D {
					batch = append(batch, a)
				}
			}
			if len(batch) > 0 {
				if _, err := replica.AppendAtoms(batch); err == nil {
					receivedCount.Add(uint64(len(batch)))
				}
			}
		}
	}
}

func ParseAddr(addr string) (*net.UDPAddr, error) {
	u, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		return nil, fmt.Errorf("resolve udp %s: %w", addr, err)
	}
	return u, nil
}
