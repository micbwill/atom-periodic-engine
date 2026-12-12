// Package wal provides zero-copy Go cgo bindings to the C11 lock-free, 64-byte
// cache-line-aligned Atom Write-Ahead Log, including Thread-Local Allocation
// Buffers (TLABs), O(1) mmap ring catch-up reads, zero-allocation MmapCursor
// streaming, and SIGKILL / torn-sector crash recovery.
package wal
