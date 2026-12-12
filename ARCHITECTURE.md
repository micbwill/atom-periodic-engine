# Atom Periodic Engine — Valence-Typed Systems Architecture

## Core Primitive: The 64-Byte Cache-Line Atom
Every message across CPU registers, `mmap` HugePage rings, NVMe segments, East-West federation, and AAA accessibility projections shares a single 64-byte ABI (`sizeof(Atom) == 64`).

## The 4 Execution Valence Groups
- **Group I: Noble Transducers `(T0, M0, C0)`** — Pure register/SIMD compute (`CRC32C`, `GF(2^8)` erasure parity, HLC comparison).
- **Group II: Alkali Arenas `(T1, M1, C1)`** — Lock-free `mmap` HugePage lattice, 64KB TLABs, `/dev/cpu_dma_latency` C0 lock, Avionics deadline shedding.
- **Group III: Transition Reactors `(T2, M2, C1/C2)`** — Segment rotation, DST fault verification, East-West federation.
- **Group IV: Human Projections `(T3, M3, C1/C2)`** — Deterministic AAA Semantic Accessibility Tree (ARIA/UIA focus & live announcements).

## The 11 Locked Planes
1. TLA+ Formal Invariants (`spec/AtomLattice.tla`)
2. Zig `comptime` Valence Synthesizer (`build.zig`)
3. Zero-Copy Binary ABI (`64-byte Atom`)
4. Hardware SIMD (`SSE4.2` / `ARMv8 CRC32`)
5. C11 NUMA & `mmap` Arena (`csrc/atom_wal.c`)
6. Rust Transducers (`rust_core/src/lib.rs` -> native staticlib + `wasm32`)
7. WebAssembly Edge Pre-Flight (`wasm32-unknown-unknown`)
8. Kernel Ingress Fuse (`VALENCE_FUSE_SHED` / XDP-ready)
9. Tiered Hot-Ring -> Cold-NVMe Scatter-Gather (`writev` / `fallocate`)
10. Go Control & DST Fault Harness (`pkg/wal/atom_wal.go`, `cmd/node/main.go`)
11. AAA Semantic Accessibility Projector (`AAASemanticTree`)
