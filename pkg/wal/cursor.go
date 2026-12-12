package wal

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

type MmapCursor struct {
	file    *os.File
	raw     []byte
	lattice []Atom
	pos     int
	limit   int
}

func OpenMmapCursor(segmentPath string) (*MmapCursor, error) {
	f, err := os.Open(segmentPath)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil || st.Size() < 64 {
		_ = f.Close()
		return nil, fmt.Errorf("invalid segment %s", segmentPath)
	}
	raw, err := syscall.Mmap(int(f.Fd()), 0, int(st.Size()), syscall.PROT_READ, syscall.MAP_PRIVATE)
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	lattice := unsafe.Slice((*Atom)(unsafe.Pointer(&raw[0])), len(raw)/64)
	limit := 0
	for limit < len(lattice) && lattice[limit].Magic == 0x41544F4D {
		limit++
	}
	return &MmapCursor{
		file:    f,
		raw:     raw,
		lattice: lattice,
		limit:   limit,
	}, nil
}

func (c *MmapCursor) Next(dst *Atom) bool {
	if c.pos >= c.limit {
		return false
	}
	*dst = c.lattice[c.pos]
	c.pos++
	return true
}

func (c *MmapCursor) Count() int { return c.limit }

func (c *MmapCursor) Close() {
	if c.raw != nil {
		_ = syscall.Munmap(c.raw)
		c.raw = nil
	}
	if c.file != nil {
		_ = c.file.Close()
		c.file = nil
	}
}
