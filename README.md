[![Atom Periodic Engine CI](https://github.com)](https://github.com)

# Atom Periodic Engine

**A lock-free, cache-line-aligned Data-Oriented Design (DOD) Write-Ahead Log & Valence-Typed Systems Engine in C11, Go, Rust/Wasm, Zig, and TLA+.**

Instead of passing untyped byte streams across bloated serialization layers, **Atom Periodic Engine** treats a **64-byte hardware cache-line `Atom`** as the indivisible unit of state across CPU registers, `mmap` HugePage circular rings, NVMe segments, East-West federation, and deterministic AAA accessibility projections.

---

## Verified Benchmark (ThinkCentre M710q / Linux x86_64)

```text
=== ATOM PERIODIC ENGINE ===
Committed: 9999360 Atoms | Shed: 0 | Stalls: 234117 | Elapsed: 875.758065ms
Throughput: 11.42 M Atoms/sec | 0.68 GB/sec
AAA Live Announcement: "Focus -> Atom[species=0x0002 seq=449]"
[DST PASS] cold_atoms/atoms_00000001.wal verified (4337664 64-byte Atoms)
[DST PASS] cold_atoms/atoms_00000002.wal verified (4194304 64-byte Atoms)
[DST PASS] cold_atoms/atoms_00000003.wal verified (1467392 64-byte Atoms)
```

---

## Architecture Overview

```text
+-----------------------------------------------------------------------------+

|  WRITER CORES (Pinned 1:1 to Physical Cores, 64KB Thread-Local TLABs)       |
|  - Zero-copy Go []Atom -> C11 mmap ring (no heap allocations)               |
|  - Hardware SSE4.2 / ARMv8 CRC32C hash-chaining + Avionics deadline shedder |
+--------------------------------------+--------------------------------------+
                                       | 64-Byte Cache-Line Atoms (128B Padded)
              +------------------------+------------------------+

              |                                                 |
              v                                                 v
+-------------------------------+   +-----------------------------------------+

| GROUP IV: AAA SEMANTIC TREE   |   | GROUP II/III: SCATTER-GATHER NVMe DRAIN |
| - Deterministic ARIA/UIA tree |   | - Epoch-tagged circular ring wrap       |
| - Atomic focus announcements  |   | - Auto-rotating 256MB cold segments     |
+-------------------------------+   +-----------------------------------------+
```

### The 64-Byte `Atom` Memory Layout (`_Static_assert(sizeof(Atom) == 64)`)

| Offset | Size | Field | Purpose |
| :--- | :--- | :--- | :--- |
| `0x00` | 4B | `magic` | Frame sync marker (`0x41544F4D` / `"ATOM"`) |
| `0x04` | 2B | `species` | Semantic Atom type identifier |
| `0x06` | 2B | `valence_mask` | Compile-time & runtime routing permissions (`DURABLE`, `FEDERATED`, `ACCESSIBLE`, `FUSE_SHED`) |
| `0x08` | 8B | `seq_id` | Monotonic causal sequence coordinate |
| `0x10` | 8B | `hlc_physical_ns` | Hardware `RDTSC` / Hybrid Logical Clock timestamp |
| `0x18` | 8B | `deadline_tsc` | Hard expiration tick for Avionics load shedding |
| `0x20` | 4B | `wrap_epoch` | Monotonic circular-ring lap counter (prevents stale wrap reads without zero-filling) |
| `0x24` | 4B | `prev_crc32c` | Cryptographic hash-chain link to `seq_id - 1` |
| `0x28` | 20B | `body` | Strongly-typed inline payload |
| `0x3C` | 4B | `crc32c` | Hardware Castagnoli CRC32C + atomic release commit seal |

---

## Core Engineering Primitives

* **128-Byte Spatial Prefetcher Isolation (`_Alignas(128)`):** Separates hot `write_idx`, `flushed_idx`, and per-worker telemetry counters across adjacent cache lines to eliminate false sharing on modern x86_64/ARM64 prefetchers.
* **Thread-Local Allocation Buffers (TLABs):** Each pinned OS thread claims 1,024 Atoms (64 KB) per atomic `CAS` and bumps a non-atomic local cursor for ~1,024 consecutive commits.
* **Adaptive Spin-to-Futex Backpressure:** Writers spin via `_mm_pause()` for 2,000 cycles before sleeping on a private Linux `futex`, preventing CPU thrashing when ingestion outruns NVMe flush bandwidth.
* **Deterministic Simulation Testing (DST):** Every rotated NVMe segment (`atoms_00000001.wal`, etc.) is memory-mapped and verified post-run for bit-flips, torn sectors, and wrap-epoch monotonicity.
* **Formal TLA+ Specification (`spec/AtomLattice.tla`):** Models ring reservation, atomic commit visibility, and flusher invariants.

---

## Repository Layout

```text
atom-periodic-engine/
├── ARCHITECTURE.md       # Valence-typed systems taxonomy & design notes
├── Makefile              # Build & benchmark targets
├── build.zig             # Zig comptime ABI verifier & polyglot synthesizer
├── cmd/node/main.go      # Multi-core benchmark, AAA Semantic Tree & DST runner
├── csrc/                 # C11 lock-free mmap ring, TLABs, & hardware CRC32C
├── ebpf/xdp_atom.c       # XDP kernel-ingress shear-pin fuse
├── pkg/wal/              # Zero-copy Go cgo bindings
├── rust_core/            # no_std Rust + WebAssembly parity & HLC transducers
├── schema/atom.fbs       # FlatBuffers zero-copy auxiliary blob schema
└── spec/AtomLattice.tla  # TLA+ formal safety specification
```

---

## Quick Start

```bash
# Run the multi-core C11 + Go benchmark and DST segment verifier
make run

# Build the Rust native static library (optional, requires cargo)
make rust

# Compile the WebAssembly edge module (optional, requires wasm32 target)
make wasm
```
