package drip

import (
	"encoding/json"

	"atom-periodic-engine/pkg/lineage"
	"atom-periodic-engine/pkg/wal"
)

type DropItem struct {
	ID          string `json:"id"`
	Wave        int    `json:"wave"`
	DayOffset   int    `json:"day_offset"`
	WindowPT    string `json:"window_pt"`
	Channel     string `json:"channel"`
	Title       string `json:"title"`
	Hook        string `json:"hook"`
	VisualAsset string `json:"visual_asset"`
	Status      string `json:"status"`
}

type Vault struct {
	eng   *wal.AtomEngine
	chain *lineage.SingleLineageChain
	drops []DropItem
}

func NewVault(eng *wal.AtomEngine, k0, k1 uint64) *Vault {
	base := []DropItem{
		{
			ID: "drop-00-genesis-manifest", Wave: 0, DayOffset: 0, WindowPT: "08:00 PT",
			Channel: "GitHub / Sovereign Release", Title: "Epistemic Foundry: Deterministic CPU-First Enterprise Core",
			Hook:        "Zero-bloat C11 + Go deterministic state engine replacing legacy multi-tier SaaS stacks.",
			VisualAsset: "README.md", Status: "scheduled",
		},
		{
			ID: "drop-01-wal-proof", Wave: 1, DayOffset: 1, WindowPT: "09:00 PT",
			Channel: "Systems Engineering Brief", Title: "Sub-Microsecond CRC32C + SipHash-2-4 Single-Lineage WAL",
			Hook:        "Cryptographically sealed append-only execution ledger verified on commodity x86_64 hardware.",
			VisualAsset: "pkg/wal", Status: "scheduled",
		},
		{
			ID: "drop-02-shadow-twin", Wave: 1, DayOffset: 1, WindowPT: "13:00 PT",
			Channel: "Enterprise Architecture", Title: "Digital Twin Shadow Replacement for Legacy ERP Workflows",
			Hook:        "Deterministic state replay and zero-downtime migration without cloud lock-in.",
			VisualAsset: "pkg/shadow", Status: "scheduled",
		},
		{
			ID: "drop-03-accessibility-core", Wave: 2, DayOffset: 2, WindowPT: "10:00 PT",
			Channel: "Assistive Tech / PWD Pilot", Title: "Low-Cognitive-Load Voice & Keyboard-First Operations Cockpit",
			Hook:        "Built from the kernel up for neurodivergent and disabled operators with zero sensory clutter.",
			VisualAsset: "cmd/cockpit", Status: "scheduled",
		},
		{
			ID: "drop-04-quantum-pimc", Wave: 3, DayOffset: 3, WindowPT: "09:30 PT",
			Channel: "Quantum / Hybrid Compute", Title: "256-Qubit Bit-Sliced C11 PIMC Quantum Tunneling Solver",
			Hook:        "Hardware-parity transverse-field annealing with seamless D-Wave SAPI v2 dispatch.",
			VisualAsset: "pkg/quantum/pimc_trotter.go", Status: "scheduled",
		},
		{
			ID: "drop-05-airgap-sovereignty", Wave: 3, DayOffset: 4, WindowPT: "11:00 PT",
			Channel: "Canadian Sovereign Infrastructure", Title: "Air-Gapped Local-First Deployment & Offline Corpus Sync",
			Hook:        "100% customer-owned data residency on legacy or modern commodity workstations.",
			VisualAsset: "pkg/federation", Status: "scheduled",
		},
		{
			ID: "drop-06-autonomous-harvest", Wave: 4, DayOffset: 5, WindowPT: "14:00 PT",
			Channel: "Founder Dispatch", Title: "Continuous Capability Harvesting & Verified Micro-Kernel Synthesis",
			Hook:        "Turning audited open standards into deterministic, single-binary production tools.",
			VisualAsset: "pkg/harvest", Status: "scheduled",
		},
	}
	return &Vault{
		eng:   eng,
		chain: lineage.NewSingleLineageChain([]byte("EPISYSDB-DRIP-VAULT-GENESIS"), k0, k1),
		drops: base,
	}
}

func (v *Vault) SaveAndSchedule(extra ...DropItem) []DropItem {
	merged := make([]DropItem, 0, len(v.drops)+len(extra))
	merged = append(merged, v.drops...)
	merged = append(merged, extra...)
	if v.eng != nil && v.chain != nil {
		for _, d := range merged {
			raw, _ := json.Marshal(d)
			_, _ = v.chain.AtomizeAndCommit(v.eng, 0x0D01, raw)
		}
	}
	v.drops = merged
	return merged
}
