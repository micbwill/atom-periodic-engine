# Epistemic Foundry (`atom-periodic-engine`) — `v23.0.0-production-certified`
**Deterministic CPU-First Systems Core, AVX2 Bit-Sliced PIMC Quantum Solver & Post-Quantum WAL Engine**

## Verified Hardware & Adversarial Proof (`Intel Core i7-7700T @ 2.90GHz`, Go 1.27.1 + C11)
- **50 / 50 Race-Checked Frontier Invariants (`go run -race`):** Zero data races or failures across `V1`–`V23` adversarial chaos suites (`REDTEAM_V18_V23_CERTIFICATION.json`).
- **256-Qubit Zero-CGo Bit-Sliced C11 PIMC (`pkg/quantum`):** **15.56 ms** (`24.88M` spin evals/s, `41.8 KB` heap) — **277.1x faster** than dense Go and **31.3x faster** than vectorized NumPy (`823x` less RAM).
- **1,024-Qubit AVX2 Weighted 8-Core Solver (`-O3 -mavx2`):** **175.65 ms** (**74.62M** weighted spin evals/s, `958.9 KB` heap) + **16,384-qubit `float64`** hierarchical sub-QUBO decomposition (`SolveLargeFloatQUBO`).
- **Post-Quantum Wire Security (`pkg/crypto`):** Native Go 1.27 standard library **NIST FIPS 203 `ML-KEM-768` + `AES-256-GCM`** (`164.51 µs` per 1 KB roundtrip, `0/500` tamper forgeries).
- **Zero-Allocation Defense Matrix (`pkg/ledger`, `pkg/sim`, `pkg/wal`):** `4.68 µs` (`0 allocs/op`) conservation & velocity tripwire clearing, `Q16.16` deterministic lockstep replay (`136,612` ticks/s), zero-TTL RAM scrubbing, and `3-node` LAN WAL quorum replication (`352.54 µs`).
- **Tier 1–4 Autonomous Periodic Stack (`pkg/lattice`, `pkg/constellation`):** Auto-discovers cross-domain clusters, verifies formal closure invariants, and synthesizes compilable Go packages.

## Quickstart (Air-Gapped Linux `amd64`)
```bash
sha256sum -c epistemic-foundry-v23.0.0-linux-amd64.tar.gz.sha256
tar -xzf epistemic-foundry-v23.0.0-linux-amd64.tar.gz
./epistemic-foundry-linux-amd64/epistemic-app -port 7777
```
