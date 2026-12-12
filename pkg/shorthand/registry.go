// Package shorthand provides a unified, deterministic alias resolver mapping
// short architectural mnemonics (esdb, tes, mus, sub, hyp, emcp, ecod, hg, dw, ns)
// to full Epistemic Sovereign Hold packages, molecules, and execution targets.
package shorthand

import (
	"fmt"
	"sort"
)

type Entry struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Target      string `json:"target"`
	Description string `json:"description"`
}

func Catalog() []Entry {
	items := []Entry{
		{Code: "esdb", Name: "EpiSysDB", Target: "pkg/wal + pkg/ledger", Description: "Core 64B Atomus ring (52.02M ops/s), io_uring NVMe & ACID ledger"},
		{Code: "tes", Name: "TempEpiSys", Target: "pkg/temporal", Description: "Bi-temporal O(log2 N) AS OF & BETWEEN time-travel engine"},
		{Code: "mus", Name: "EpiMus", Target: "csrc/atom_wal.h", Description: "Contiguous 64B Atomus MADV_HUGEPAGE & mmap memory slab"},
		{Code: "sub", Name: "EpiSub", Target: "flake.nix + ebpf/", Description: "Bare-metal XDP gate & declarative NixOS sovereign substrate"},
		{Code: "hyp", Name: "HyperEpi", Target: "pkg/quantum + pkg/sprint", Description: "256-qubit POPCNT PIMC tunneling & 7/5/3/1 Clan R&D sprints"},
		{Code: "emcp", Name: "EpiMCP", Target: "pkg/mcp + cmd/epimcp", Description: "JSON-RPC 2.0 MCP server, Policy-as-Infrastructure & skills bridge"},
		{Code: "ecod", Name: "EpiCodex", Target: "pkg/export", Description: "Screen-reader ARIA trees & bilingual en-CA/fr-CA PDF/UA audit codex"},
		{Code: "hg", Name: "HaidaGwaii-Mol", Target: "ca.epistemic/haida-gwaii-sandspit-edge", Description: "Sandspit, Balancing Rock, Kiidk'yaas & coastal OCAP edge molecule"},
		{Code: "dw", Name: "DWave-Zephyr-Mol", Target: "ca.epistemic/dwave-zephyr-frontier", Description: "256-qubit PIMC, Parallel Tempering & Pegasus/Zephyr QUBO molecule"},
		{Code: "ns", Name: "Burnaby-Edge-Mol", Target: "ca.epistemic/burnaby-factory-edge", Description: "Neil Squire Burnaby assistive shop-floor & PDF/UA workbench molecule"},
		{Code: "yvr", Name: "YVR-Aero-Mol", Target: "ca.epistemic/corridor-yvr-aviation", Description: "YVR ADS-B & phased-array radar deadline-filtered corridor molecule"},
		{Code: "port", Name: "PortVan-Mol", Target: "ca.epistemic/corridor-port-vancouver", Description: "Port of Vancouver AIS, customs ledger & PQC waybill molecule"},
		{Code: "grid", Name: "BCHydro-Grid-Mol", Target: "ca.epistemic/smart-grid-substation", Description: "Substation synchrophasor & GF(2^8) rural line recovery molecule"},
		{Code: "full", Name: "Sovereign-41-Mol", Target: "ca.epistemic/sovereign-cloud-full", Description: "Complete 41-element Sovereign Cloud molecule"},
	}
	items = append(items, DerivedEntries()...)
	sort.Slice(items, func(i, j int) bool { return items[i].Code < items[j].Code })
	return items
}

func Resolve(code string) (Entry, error) {
	for _, e := range Catalog() {
		if e.Code == code {
			return e, nil
		}
	}
	return Entry{}, fmt.Errorf("unknown shorthand code: %s", code)
}
