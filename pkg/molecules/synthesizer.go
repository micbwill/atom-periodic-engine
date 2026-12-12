package molecules

import (
	"fmt"
	"sort"

	"atom-periodic-engine/pkg/kernel"
	"atom-periodic-engine/pkg/wal"
)

type MoleculeSpec struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Domain       string   `json:"domain"`
	Jurisdiction string   `json:"jurisdiction"`
	Elements     []string `json:"elements"`
}

type Synthesizer struct {
	Supervisor *kernel.Supervisor
	Registry   *kernel.Registry
	Elements   map[string]*kernel.PeriodicElement
	Specs      map[string]MoleculeSpec
	ActiveID   string
}

func NewSynthesizer() *Synthesizer {
	sup, elems := kernel.BuildElevenEngineSupervisor()
	reg := kernel.NewRegistry(sup)

	for id, pe := range elems {
		reg.RegisterElement(kernel.EngineManifest{
			ID:          id,
			Category:    "Core-11",
			Description: pe.Description(),
		}, pe, id == "01-storage" || id == "03-accessibility" || id == "04-personal-os")
	}

	frontier := []struct {
		id, group, desc string
		valence         uint16
	}{
		{"12-digital-twin", "Group XI", "Accelerated Virtual-Time Shop-Floor & Cluster Digital Twin", wal.ValenceDurable},
		{"13-hw-emulation", "Group XI", "Switch HID Contact Debounce & Torn-NVMe Peripheral Emulator", wal.ValenceAccessible},
		{"14-shadow-telemetry", "Group XII", "Non-Blocking Shadow-In/Out Tap & Welford Anomaly Forecaster", wal.ValenceDurable},
		{"15-sovereign-tiering", "Group XII", "CA-BC-VANCOUVER SHA-256 Cold-Segment Archiver", wal.ValenceDurable},
		{"16-wasm-cartridge", "Group XIII", "Zero-CGO Sandboxed WebAssembly (wasm32) Plugin Host", wal.ValenceFederated},
		{"17-agentic-rd", "Group XIII", "Auditable Autonomous R&D Agent Bus & Human-in-the-Loop Gate", wal.ValenceAccessible | wal.ValenceDurable},
		{"18-healthcare-hl7", "Group XIV", "Sovereign Clinical Telemetry & Accessible Patient PDF/UA Engine", wal.ValenceDurable | wal.ValenceAccessible},
		{"19-grid-synchrophasor", "Group XIV", "Sub-Millisecond Power-Grid Phasor Ingestion & Overload Predictor", wal.ValenceDurable | wal.ValenceFederated},
		{"20-airgap-diode", "Group XV", "Unidirectional Hardware Data-Diode & Deterministic One-Way Seal", wal.ValenceDurable},
		{"21-pqc-lattice", "Group XVI", "Post-Quantum 512-Bit Lattice Checkpoint & Harvest-Proof Seal", wal.ValenceDurable | wal.ValenceFederated},
		{"22-qpu-bridge", "Group XVI", "D-Wave Ocean / QUBO 64-Byte Atom Hybrid Quantum-Classical Solver", wal.ValenceDurable | wal.ValenceFederated},
		{"23-hyper-tensor", "Group XVII", "Collective Plasma-Wavefront SIMD & Vulkan GPU Tensor Mode", wal.ValenceDurable},
		{"24-pegasus-embedder", "Group XVII", "Pegasus/Zephyr Topological Minor-Embedding & Chain-Break Auditor", wal.ValenceDurable | wal.ValenceFederated},
		{"25-parallel-tempering", "Group XVIII", "C11 POPCNT Bit-Packed Replica-Exchange Monte Carlo Hyper-Engine", wal.ValenceDurable},
		{"26-reverse-anneal", "Group XVIII", "Warm-Start Transverse-Field Pause & Quench Local Refinement Engine", wal.ValenceDurable},
		{"27-pimc-trotter", "Group XIX", "Path-Integral Monte Carlo (Simulated Quantum Annealing Trotter Slices)", wal.ValenceDurable | wal.ValenceFederated},
		{"28-qbsolv-decomposer", "Group XIX", "C11 256-Qubit (4x64-Bit POPCNT) Sub-QUBO Hybrid Decomposition Kernel", wal.ValenceDurable},
		{"29-zephyr-router", "Group XX", "Zephyr Graph Anneal-Schedule Controller & Transverse Tunneling Gate", wal.ValenceDurable | wal.ValenceFederated},
	}

	for _, f := range frontier {
		pe := &kernel.PeriodicElement{}
		elems[f.id] = pe
		reg.RegisterElement(kernel.EngineManifest{
			ID:          f.id,
			Category:    f.group,
			Description: f.desc,
			ValenceReq:  f.valence,
		}, &simpleElement{id: f.id, desc: f.desc}, false)
	}

	s := &Synthesizer{
		Supervisor: sup,
		Registry:   reg,
		Elements:   elems,
		Specs:      make(map[string]MoleculeSpec),
	}

	s.Define(MoleculeSpec{
		ID:           "ca.epistemic/burnaby-factory-edge",
		Name:         "Burnaby Assistive Factory Edge Molecule",
		Domain:       "Assistive Manufacturing & PDF/UA QA",
		Jurisdiction: "CA-BC-BURNABY",
		Elements:     []string{"01-storage", "03-accessibility", "04-personal-os", "11-rust-edge", "13-hw-emulation"},
	})
	s.Define(MoleculeSpec{
		ID:           "ca.epistemic/agentic-rd-sandbox",
		Name:         "Agentic R&D & Digital Twin Molecule",
		Domain:       "Autonomous Agent Orchestration & Simulation",
		Jurisdiction: "CA-BC-VANCOUVER",
		Elements:     []string{"01-storage", "08-gpu-compute", "09-timetravel", "12-digital-twin", "16-wasm-cartridge", "17-agentic-rd"},
	})
	s.Define(MoleculeSpec{
		ID:           "ca.epistemic/healthcare-sovereign-ehr",
		Name:         "Sovereign Healthcare & Accessible EHR Molecule",
		Domain:       "Clinical Telemetry & Accessible Patient Audit",
		Jurisdiction: "CA-BC-HEALTH",
		Elements:     []string{"01-storage", "03-accessibility", "09-timetravel", "15-sovereign-tiering", "18-healthcare-hl7"},
	})
	s.Define(MoleculeSpec{
		ID:           "ca.epistemic/smart-grid-substation",
		Name:         "Smart-Grid Substation & Synchrophasor Molecule",
		Domain:       "Critical Power Infrastructure & Zero-RTT Recovery",
		Jurisdiction: "CA-GRID-SOVEREIGN",
		Elements:     []string{"01-storage", "05-xdp-gate", "06-quorum", "07-erasure", "14-shadow-telemetry", "19-grid-synchrophasor"},
	})
	s.Define(MoleculeSpec{
		ID:           "ca.epistemic/sovereign-airgap-diode",
		Name:         "Unidirectional Air-Gapped Critical Diode Molecule",
		Domain:       "Defense & Sovereign Perimeter One-Way Ingestion",
		Jurisdiction: "CA-SOVEREIGN-AIRGAP",
		Elements:     []string{"01-storage", "05-xdp-gate", "11-rust-edge", "15-sovereign-tiering", "20-airgap-diode"},
	})
	s.Define(MoleculeSpec{
		ID:           "ca.epistemic/shadow-enterprise-tap",
		Name:         "Zero-Risk Enterprise Shadow-In/Out Molecule",
		Domain:       "Non-Destructive Telemetry & Capacity Forecasting",
		Jurisdiction: "CA-SOVEREIGN",
		Elements:     []string{"01-storage", "02-ledger", "14-shadow-telemetry", "15-sovereign-tiering"},
	})
	s.Define(MoleculeSpec{
		ID:           "ca.epistemic/dwave-zephyr-frontier",
		Name:         "D-Wave Zephyr Frontier PIMC Tunneling & 256-Qubit QBSolv Molecule",
		Domain:       "Simulated Quantum Annealing (Trotter Slices) & 256-Bit Register QUBO",
		Jurisdiction: "CA-BC-BURNABY-QPU-FRONTIER",
		Elements:     []string{"01-storage", "08-gpu-compute", "12-digital-twin", "21-pqc-lattice", "22-qpu-bridge", "23-hyper-tensor", "24-pegasus-embedder", "25-parallel-tempering", "26-reverse-anneal", "27-pimc-trotter", "28-qbsolv-decomposer", "29-zephyr-router"},
	})
	s.Define(MoleculeSpec{
		ID:           "ca.epistemic/dwave-advantage-hyper",
		Name:         "D-Wave Advantage QPU & C11 Bit-Packed Hyper-Anneal Molecule",
		Domain:       "Parallel Tempering, Reverse Annealing & Pegasus Chain Verification",
		Jurisdiction: "CA-BC-BURNABY-QPU",
		Elements:     []string{"01-storage", "08-gpu-compute", "21-pqc-lattice", "22-qpu-bridge", "23-hyper-tensor", "24-pegasus-embedder", "25-parallel-tempering", "26-reverse-anneal"},
	})
	s.Define(MoleculeSpec{
		ID:           "ca.epistemic/quantum-hybrid-burnaby",
		Name:         "Burnaby Hybrid Quantum-Classical & Hyper-Tensor Molecule",
		Domain:       "QUBO Optimization, PQC Sealing & SIMD Wavefront Compute",
		Jurisdiction: "CA-BC-BURNABY-QPU",
		Elements:     []string{"01-storage", "08-gpu-compute", "12-digital-twin", "21-pqc-lattice", "22-qpu-bridge", "23-hyper-tensor"},
	})
	s.Define(MoleculeSpec{
		ID:           "ca.epistemic/founder-personal-os",
		Name:         "Founder Disability-First Personal OS Molecule",
		Domain:       "Keyboard/ARIA Command & Audit Journal",
		Jurisdiction: "CA-BC-VANCOUVER",
		Elements:     []string{"01-storage", "03-accessibility", "04-personal-os", "09-timetravel"},
	})

	allIDs := make([]string, 0, len(elems))
	for id := range elems {
		allIDs = append(allIDs, id)
	}
	sort.Strings(allIDs)
	s.Define(MoleculeSpec{
		ID:           "ca.epistemic/sovereign-cloud-full",
		Name:         "Full 20-Element Sovereign Cloud Molecule",
		Domain:       "Hyperscale Financial, AI & Public Infrastructure",
		Jurisdiction: "CA-SOVEREIGN",
		Elements:     allIDs,
	})

	return s
}

type simpleElement struct {
	id, desc string
}

func (s *simpleElement) ID() string          { return s.id }
func (s *simpleElement) Description() string { return s.desc }
func (s *simpleElement) Start() error        { return nil }
func (s *simpleElement) Stop() error         { return nil }

func (s *Synthesizer) Define(spec MoleculeSpec) {
	s.Specs[spec.ID] = spec
	s.Registry.DefineMolecule(spec.ID, spec.Elements...)
}

func (s *Synthesizer) Synthesize(moleculeID string) (MoleculeSpec, error) {
	spec, ok := s.Specs[moleculeID]
	if !ok {
		return MoleculeSpec{}, fmt.Errorf("unknown molecule: %s", moleculeID)
	}
	if err := s.Registry.ActivateMolecule(moleculeID); err != nil {
		return MoleculeSpec{}, err
	}
	s.ActiveID = moleculeID
	return spec, nil
}

func (s *Synthesizer) List() []MoleculeSpec {
	out := make([]MoleculeSpec, 0, len(s.Specs))
	for _, m := range s.Specs {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
