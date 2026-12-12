//go:build linux

package federation

import (
	"bytes"
	"encoding/binary"
	"net"
	"syscall"
	"unsafe"

	"atom-periodic-engine/pkg/wal"
)

const (
	sysSendmmsg = 307 // x86_64 Linux SYS_sendmmsg
	sysRecvmmsg = 299 // x86_64 Linux SYS_recvmmsg
	maxMsgBatch = 64
	atomsPerPkt = 20 // 20 * 64B = 1280B (MTU-safe)
)

type mmsghdr struct {
	hdr syscall.Msghdr
	len uint32
	_   [4]byte
}

// SendAtomsMmsg blasts up to 64 MTU-safe UDP datagrams (1,280 Atoms) in a SINGLE sendmmsg syscall.
func SendAtomsMmsg(fd int, targetSockaddr unsafe.Pointer, addrLen uint32, atoms []wal.Atom) (int, error) {
	if len(atoms) == 0 {
		return 0, nil
	}

	var msgs [maxMsgBatch]mmsghdr
	var iovs [maxMsgBatch]syscall.Iovec
	var rawBuf [maxMsgBatch * atomsPerPkt * 64]byte

	pktIdx := 0
	for offset := 0; offset < len(atoms) && pktIdx < maxMsgBatch; offset += atomsPerPkt {
		end := offset + atomsPerPkt
		if end > len(atoms) {
			end = len(atoms)
		}
		chunk := atoms[offset:end]
		byteOff := pktIdx * atomsPerPkt * 64
		buf := bytes.NewBuffer(rawBuf[byteOff:byteOff])
		for i := range chunk {
			_ = binary.Write(buf, binary.LittleEndian, &chunk[i])
		}

		iovs[pktIdx].Base = &rawBuf[byteOff]
		iovs[pktIdx].SetLen(buf.Len())

		msgs[pktIdx].hdr.Name = (*byte)(targetSockaddr)
		msgs[pktIdx].hdr.Namelen = addrLen
		msgs[pktIdx].hdr.Iov = &iovs[pktIdx]
		msgs[pktIdx].hdr.Iovlen = 1
		pktIdx++
	}

	n, _, errno := syscall.Syscall6(
		sysSendmmsg,
		uintptr(fd),
		uintptr(unsafe.Pointer(&msgs[0])),
		uintptr(pktIdx),
		0, 0, 0,
	)
	if errno != 0 {
		return 0, errno
	}
	return int(n), nil
}

// RecvAtomsMmsg drains up to 64 UDP datagrams in a SINGLE recvmmsg syscall.
func RecvAtomsMmsg(fd int, out []wal.Atom) ([]wal.Atom, *syscall.SockaddrInet4, error) {
	var msgs [maxMsgBatch]mmsghdr
	var iovs [maxMsgBatch]syscall.Iovec
	var bufs [maxMsgBatch][atomsPerPkt * 64]byte
	var addrs [maxMsgBatch]syscall.RawSockaddrInet4

	for i := 0; i < maxMsgBatch; i++ {
		iovs[i].Base = &bufs[i][0]
		iovs[i].SetLen(len(bufs[i]))
		msgs[i].hdr.Name = (*byte)(unsafe.Pointer(&addrs[i]))
		msgs[i].hdr.Namelen = uint32(unsafe.Sizeof(addrs[i]))
		msgs[i].hdr.Iov = &iovs[i]
		msgs[i].hdr.Iovlen = 1
	}

	n, _, errno := syscall.Syscall6(
		sysRecvmmsg,
		uintptr(fd),
		uintptr(unsafe.Pointer(&msgs[0])),
		uintptr(maxMsgBatch),
		uintptr(syscall.MSG_DONTWAIT),
		0, 0,
	)
	if errno != 0 {
		if errno == syscall.EAGAIN || errno == syscall.EWOULDBLOCK {
			return out, nil, nil
		}
		return out, nil, errno
	}

	var lastSrc *syscall.SockaddrInet4
	for m := 0; m < int(n); m++ {
		pktBytes := int(msgs[m].len)
		count := pktBytes / 64
		rd := bytes.NewReader(bufs[m][:count*64])
		for i := 0; i < count; i++ {
			var a wal.Atom
			if err := binary.Read(rd, binary.LittleEndian, &a); err == nil && a.Magic == 0x41544F4D {
				out = append(out, a)
			}
		}
		if addrs[m].Family == syscall.AF_INET {
			sa := &syscall.SockaddrInet4{
				Port: int(uint16(addrs[m].Port>>8) | uint16(addrs[m].Port<<8)),
				Addr: addrs[m].Addr,
			}
			lastSrc = sa
		}
	}
	return out, lastSrc, nil
}

// RawSockaddr extracts the raw kernel socket FD and IPv4 sockaddr for zero-overhead mmsg syscalls.
func RawSockaddr(conn *net.UDPConn, dst *net.UDPAddr) (fd int, sa syscall.RawSockaddrInet4, err error) {
	rc, err := conn.SyscallConn()
	if err != nil {
		return -1, sa, err
	}
	_ = rc.Control(func(f uintptr) {
		fd = int(f)
	})
	if dst != nil {
		ip4 := dst.IP.To4()
		sa.Family = syscall.AF_INET
		p := uint16(dst.Port)
		sa.Port = (p >> 8) | (p << 8)
		copy(sa.Addr[:], ip4)
	}
	return fd, sa, nil
}
