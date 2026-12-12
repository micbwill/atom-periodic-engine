// Package agentbus implements Element 17 (17-agentic-rd): an auditable,
// human-in-the-loop autonomous R&D orchestrator where every AI agent proposal
// and operator approval is sealed as a 64-byte cryptographic Atom.
package agentbus

import (
	"encoding/binary"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"atom-periodic-engine/pkg/crypto"
	"atom-periodic-engine/pkg/wal"
)

const (
	SpeciesAgentPropose = 0xAD01
	SpeciesAgentApprove = 0xAD02
	SpeciesAgentReject  = 0xAD03
)

type Proposal struct {
	ID          uint64    `json:"id"`
	AgentName   string    `json:"agent_name"`
	ActionType  string    `json:"action_type"`
	Target      string    `json:"target"`
	RiskScore   uint8     `json:"risk_score"` // 0..100; >30 requires explicit human approval
	Status      string    `json:"status"`     // "pending_hitl", "approved", "rejected", "auto_executed"
	ARIASummary string    `json:"aria_summary"`
	CreatedAt   time.Time `json:"created_at"`
}

type Orchestrator struct {
	mu        sync.RWMutex
	nextID    atomic.Uint64
	proposals map[uint64]*Proposal
	eng       *wal.AtomEngine
	k0, k1    uint64
}

func NewOrchestrator(eng *wal.AtomEngine, k0, k1 uint64) *Orchestrator {
	return &Orchestrator{
		proposals: make(map[uint64]*Proposal),
		eng:       eng,
		k0:        k0,
		k1:        k1,
	}
}

func (o *Orchestrator) sealEvent(species uint16, propID uint64, risk uint8) {
	if o.eng == nil {
		return
	}
	var a wal.Atom
	a.Magic = 0x41544F4D
	a.Species = species
	a.ValenceMask = wal.ValenceDurable | wal.ValenceAccessible
	a.SeqID = propID
	a.HLCPhysicalNs = uint64(time.Now().UnixNano())
	binary.LittleEndian.PutUint64(a.Body[0:8], propID)
	a.Body[8] = risk
	crypto.SealAtomMAC(o.k0, o.k1, &a)
	_, _ = o.eng.AppendAtoms([]wal.Atom{a})
}

// Propose submits an autonomous agent action; low-risk actions (<=30) execute deterministically,
// while higher-risk actions enter the accessible Human-in-the-Loop (HITL) queue.
func (o *Orchestrator) Propose(agentName, actionType, target string, riskScore uint8) *Proposal {
	id := o.nextID.Add(1)
	status := "pending_hitl"
	if riskScore <= 30 {
		status = "auto_executed"
	}

	p := &Proposal{
		ID:          id,
		AgentName:   agentName,
		ActionType:  actionType,
		Target:      target,
		RiskScore:   riskScore,
		Status:      status,
		ARIASummary: fmt.Sprintf("Agent %s proposed %s on %s (Risk %d/100, Status: %s)", agentName, actionType, target, riskScore, status),
		CreatedAt:   time.Now().UTC(),
	}

	o.mu.Lock()
	o.proposals[id] = p
	o.mu.Unlock()

	o.sealEvent(SpeciesAgentPropose, id, riskScore)
	return p
}

// Decide records an operator's Human-in-the-Loop approval or rejection into the Atom WAL.
func (o *Orchestrator) Decide(id uint64, approve bool) (*Proposal, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	p, ok := o.proposals[id]
	if !ok {
		return nil, fmt.Errorf("unknown proposal %d", id)
	}
	if approve {
		p.Status = "approved"
		o.sealEvent(SpeciesAgentApprove, id, p.RiskScore)
	} else {
		p.Status = "rejected"
		o.sealEvent(SpeciesAgentReject, id, p.RiskScore)
	}
	p.ARIASummary = fmt.Sprintf("Operator %s proposal %d (%s on %s)", p.Status, p.ID, p.ActionType, p.Target)
	return p, nil
}

func (o *Orchestrator) List() []*Proposal {
	o.mu.RLock()
	defer o.mu.RUnlock()
	out := make([]*Proposal, 0, len(o.proposals))
	for _, p := range o.proposals {
		out = append(out, p)
	}
	return out
}
