package kernel

import (
	"fmt"
	"sync/atomic"

	"atom-periodic-engine/pkg/wal"
)

type PeriodicElement struct {
	id         string
	group      string
	valenceReq uint16
	desc       string
	processed  atomic.Uint64
	onStart    func() error
	onStop     func() error
}

func (e *PeriodicElement) ID() string          { return e.id }
func (e *PeriodicElement) Description() string { return fmt.Sprintf("[%s] %s", e.group, e.desc) }
func (e *PeriodicElement) Processed() uint64   { return e.processed.Load() }

func (e *PeriodicElement) Start() error {
	if e.onStart != nil {
		return e.onStart()
	}
	return nil
}

func (e *PeriodicElement) Stop() error {
	if e.onStop != nil {
		return e.onStop()
	}
	return nil
}

func BuildElevenEngineSupervisor() (*Supervisor, map[string]*PeriodicElement) {
	sup := NewSupervisor()
	elems := make(map[string]*PeriodicElement)

	defs := []struct {
		id, group, desc string
		valence         uint16
		defaultOn       bool
	}{
		{"01-storage", "Group II/III", "C11 MADV_HUGEPAGE Ring + Linux io_uring O_DIRECT NVMe", wal.ValenceDurable, true},
		{"02-ledger", "Group I", "32B Cache-Aligned Double-Entry ACID Ledger + O(K) Chains", wal.ValenceDurable, true},
		{"03-accessibility", "Group IV", "Rate-Coalesced AAA ARIA Focus Tree + en-CA PDF/UA Export", wal.ValenceAccessible, true},
		{"04-personal-os", "Group VII", "Keyboard-First Operator Journal & Portable profile.atom Bus", wal.ValenceAccessible, true},
		{"05-xdp-gate", "Group VIII", "eBPF/XDP Kernel-Ingress Magic & Shear-Pin Load Shedder", wal.ValenceFuseShed, false},
		{"06-quorum", "Group V", "SipHash-2-4 MAC + sendmmsg/recvmmsg 3-Node Paxos Quorum", wal.ValenceFederated, false},
		{"07-erasure", "Group V", "Zero-RTT GF(2^8) XOR Packet-Loss Reconstruction Engine", wal.ValenceFederated, false},
		{"08-gpu-compute", "Group VI", "Runtime Vulkan Silicon Discovery & Parallel Vector Scan", wal.ValenceDurable, false},
		{"09-timetravel", "Group III", "O(log2 N) Memory-Mapped Cold Segment Replay & Audit", wal.ValenceDurable, false},
		{"10-saas-cloud", "Group IX", "Epistemic Atom Cloud Multi-Tenant API & Metering Gateway", wal.ValenceFederated, false},
		{"11-rust-edge", "Group X", "Zero-CGO Standalone Rust Binary Segment & ABI Auditor", wal.ValenceDurable, false},
	}

	for _, d := range defs {
		pe := &PeriodicElement{
			id:         d.id,
			group:      d.group,
			valenceReq: d.valence,
			desc:       d.desc,
		}
		elems[d.id] = pe
		sup.Register(pe, d.defaultOn)
	}
	return sup, elems
}

func RouteAtoms(sup *Supervisor, elems map[string]*PeriodicElement, atoms []wal.Atom) {
	sup.mu.RLock()
	defer sup.mu.RUnlock()

	for id, pe := range elems {
		me, ok := sup.engines[id]
		if !ok || !me.running.Load() {
			continue
		}
		var matched uint64
		for i := range atoms {
			if (atoms[i].ValenceMask & pe.valenceReq) != 0 {
				matched++
			}
		}
		if matched > 0 {
			pe.processed.Add(matched)
		}
	}
}
