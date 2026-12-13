# Hardware Benchmark Report: Bit-Sliced C11 PIMC vs. NumPy & Pure Go
**Host Hardware:** Lenovo ThinkCentre M710q — Intel Core i7-7700T @ 2.90GHz (4C/8T, 35W TDP), 16 GB DDR4, Ubuntu Linux (`amd64`)
**Repository Tag:** `v1.5.0-full-stack` (`atom-periodic-engine`)

## 1. Apple-to-Apple Benchmark Matrix (`16` Trotter Slices x `100` Sweeps)

| Problem Scale | C11 Bit-Sliced Kernel | NumPy Vectorized Baseline | Pure-Go Dense Baseline | Speedup vs Go | Heap / RSS Footprint |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **64 Qubits** (`102.4K` flips) | **4.31 ms** | — | **90.24 ms** | **20.9x** | **41.8 KB** (`11` allocs) |
| **128 Qubits** (`204.8K` flips) | **7.41 ms** | — | **595.41 ms** | **80.4x** | **41.8 KB** (`11` allocs) |
| **256 Qubits** (`409.6K` flips) | **15.56 ms** (`24.88M` evals/s) | **486.87 ms** (`34.4 MB` RSS) | **4,313.79 ms** | **277.1x** (`31.3x` vs NumPy) | **41.8 KB** (`823x` smaller than NumPy) |
| **1,024 Qubits Weighted (8-Core)** (`13.11M` flips) | **987.36 ms** (`13.28M` evals/s) | — | — | **Sub-second `1,024²` weighted** | **958.9 KB** (`87` allocs) |

## 2. End-to-End SAPI v2 + SingleLineageChain Sealing
- **Offline Fallback + CRC32C/SipHash-2-4 Atom Commit (`64Q`):** **2.04 ms/op** (`67.9 KB`, `250` allocs).
- **Hybrid Dispatch (`pkg/quantum/dwave_sapi.go`):** Routes live problems to D-Wave SAPI v2 (`Advantage2_prototype2.6`) when authenticated and falls back deterministically to C11 256Q or 1,024Q multi-core weighted PIMC when offline.
