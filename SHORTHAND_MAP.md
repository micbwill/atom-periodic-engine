# Master Shorthand & Context Compression Map (`v52.0.0`) — EpiSysDB

Use the **`./ep`** CLI (`./ep map`, `./ep syn hg`, `./ep con`, `./ep hyp`) or `Tab`-completion in Bash/Zsh to navigate the entire stack with 2-to-4-letter mnemonics:

| Shorthand | Canonical Name | Target Path / Molecule | Role |
| :--- | :--- | :--- | :--- |
| **`esdb`** | `EpiSysDB` | `pkg/wal + pkg/ledger` | Core 64B `Atomus` ring (`52.02M ops/s`), `io_uring` NVMe & ACID ledger |
| **`tes`** | `TempEpiSys` | `pkg/temporal` | Bi-temporal $O(\log_2 N)$ `AS OF` & `BETWEEN` time-travel engine |
| **`mus`** | `EpiMus` | `csrc/atom_wal.h` | Contiguous 64B `Atomus` `MADV_HUGEPAGE` & `mmap` memory slab |
| **`sub`** | `EpiSub` | `flake.nix + ebpf/` | Bare-metal XDP gate & declarative NixOS sovereign substrate |
| **`hyp`** | `HyperEpi` | `pkg/quantum + pkg/sprint` | 256-qubit `POPCNT` PIMC tunneling & `7/5/3/1` Clan R&D sprints |
| **`emcp`** | `EpiMCP` | `pkg/mcp + cmd/epimcp` | JSON-RPC 2.0 MCP server, Policy-as-Infrastructure & skills bridge |
| **`ecod`** | `EpiCodex` | `pkg/export` | Screen-reader ARIA trees & bilingual `en-CA`/`fr-CA` PDF/UA audit codex |
| **`hg`** | `HaidaGwaii-Mol` | `ca.epistemic/haida-gwaii-sandspit-edge` | Sandspit, Balancing Rock, *Kiidk’yaas* & coastal OCAP edge molecule |
| **`dw`** | `DWave-Zephyr-Mol` | `ca.epistemic/dwave-zephyr-frontier` | 256-qubit PIMC, Parallel Tempering & Pegasus/Zephyr QUBO molecule |
| **`ns`** | `Burnaby-Edge-Mol` | `ca.epistemic/burnaby-factory-edge` | Neil Squire Burnaby assistive shop-floor & PDF/UA workbench molecule |
| **`yvr`** | `YVR-Aero-Mol` | `ca.epistemic/corridor-yvr-aviation` | YVR ADS-B & phased-array radar deadline-filtered corridor molecule |
| **`port`** | `PortVan-Mol` | `ca.epistemic/corridor-port-vancouver` | Port of Vancouver AIS, customs ledger & PQC waybill molecule |
| **`grid`** | `BCHydro-Grid-Mol` | `ca.epistemic/smart-grid-substation` | Substation synchrophasor & `GF(2^8)` rural line recovery molecule |
| **`full`** | `Sovereign-41-Mol` | `ca.epistemic/sovereign-cloud-full` | Complete 41-element Sovereign Cloud molecule |
