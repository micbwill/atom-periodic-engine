//go:build linux

package federation_test

import (
	"encoding/binary"
	"net"
	"testing"
	"unsafe"

	"atom-periodic-engine/pkg/federation"
	"atom-periodic-engine/pkg/wal"
)

func TestSendmmsgRecvmmsgBurst(t *testing.T) {
	rxAddr, _ := net.ResolveUDPAddr("udp", "127.0.0.1:0")
	rxConn, err := net.ListenUDP("udp", rxAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer rxConn.Close()

	txConn, err := net.ListenUDP("udp", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer txConn.Close()

	actualRx := rxConn.LocalAddr().(*net.UDPAddr)
	txFD, rawDst, err := federation.RawSockaddr(txConn, actualRx)
	if err != nil {
		t.Fatal(err)
	}
	rxFD, _, err := federation.RawSockaddr(rxConn, nil)
	if err != nil {
		t.Fatal(err)
	}

	// Build 400 Atoms -> 20 MTU-safe datagrams blasted in ONE sendmmsg syscall
	atoms := make([]wal.Atom, 400)
	for i := range atoms {
		atoms[i].Magic = 0x41544F4D
		atoms[i].Species = 0x0010
		atoms[i].SeqID = uint64(i + 1)
		binary.LittleEndian.PutUint64(atoms[i].Body[0:8], uint64(i*10))
	}

	pktsSent, err := federation.SendAtomsMmsg(txFD, unsafe.Pointer(&rawDst), uint32(unsafe.Sizeof(rawDst)), atoms)
	if err != nil || pktsSent != 20 {
		t.Fatalf("SendAtomsMmsg expected 20 datagrams, got %d (err=%v)", pktsSent, err)
	}

	received, _, err := federation.RecvAtomsMmsg(rxFD, nil)
	if err != nil || len(received) != 400 {
		t.Fatalf("RecvAtomsMmsg expected 400 Atoms, got %d (err=%v)", len(received), err)
	}
}
