# atom-periodic-engine (`v23.0.0-production-certified`)
**Deterministic CPU-First Systems Core, AVX2 Bit-Sliced PIMC Quantum Solver & Post-Quantum WAL Engine**

Built in East Vancouver, BC on commodity 35W x86_64 hardware (`Intel Core i7-7700T`, Go 1.27.1 + C11) with zero cloud dependencies, zero external runtime bloat, and **50/50 race-checked adversarial invariants (`go run -race`)**.

## Full-Stack Architecture (Tier 1 -> Tier 4 + Defense Matrix)
- **Tier 1 — Cryptographic Append-Only WAL (`pkg/wal`, `pkg/lineage`):** `64`-byte cache-aligned atoms sealed with `CRC32C` + `SipHash-2-4` and `3-node` LAN quorum replication (`pkg/federation`, `352.54 µs` per quorum frame).
- **Tier 2 — AVX2 Bit-Sliced Quantum PIMC & Hybrid SAPI (`pkg/quantum`):**
  - **256-Qubit Zero-CGo Kernel:** `15.56 ms` (`24.88M` spin evals/s, `41.8 KB` heap) — **277.1x faster** than dense Go and **31.3x faster** than vectorized NumPy (`823x` less RAM).
  - **1,024-Qubit Multi-Core Weighted (`-O3 -mavx2`):** `175.65 ms` (**74.62M** weighted evals/s) + **16,384-qubit `float64`** hierarchical sub-QUBO decomposition (`SolveLargeFloatQUBO`) with seamless `D-Wave SAPI v2` dispatch.
- **Tier 3 & 4 — Autonomous Supra-Molecular Synthesis (`pkg/lattice`, `pkg/constellation`):** Formal invariant-gated (`INV_DETERMINISTIC_CLOSURE`) capability clustering and automatic Go package generation.
- **Post-Quantum Wire Security (`pkg/crypto`):** Native Go 1.27 standard library **NIST FIPS 203 `ML-KEM-768` + `AES-256-GCM`** (`164.51 µs` per 1 KB roundtrip, `0/500` tamper forgeries).
- **High-Assurance Defense Matrix (`pkg/ledger`, `pkg/sim`, `pkg/wal`):** `4.68 µs` (`0 allocs/op`) double-entry conservation & velocity tripwire clearing, `Q16.16` fixed-point lockstep replay (`136,612` ticks/s), zero-TTL RAM scrubbing, and human escape-hatch overrides.

## Verification & Benchmarks
- **Full Benchmark Matrix:** [`FULL_SPECTRUM_BENCHMARKS_V2.md`](./FULL_SPECTRUM_BENCHMARKS_V2.md) | [`QUANTUM_BENCHMARK_i7_7700T.md`](./QUANTUM_BENCHMARK_i7_7700T.md)
- **50/50 `-race` Red-Team Certification:** [`REDTEAM_V18_V23_CERTIFICATION.json`](./REDTEAM_V18_V23_CERTIFICATION.json)
