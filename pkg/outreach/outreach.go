package outreach

import (
	"encoding/json"
	"fmt"

	"atom-periodic-engine/pkg/lineage"
	"atom-periodic-engine/pkg/wal"
)

type OutreachPayload struct {
	Recipient    string `json:"recipient"`
	Organization string `json:"organization"`
	Role         string `json:"role"`
	Cohort       string `json:"cohort"`
	Subject      string `json:"subject"`
	Body         string `json:"body"`
}

type Engine struct {
	eng   *wal.AtomEngine
	chain *lineage.SingleLineageChain
}

func NewEngine(eng *wal.AtomEngine, k0, k1 uint64) *Engine {
	return &Engine{
		eng:   eng,
		chain: lineage.NewSingleLineageChain([]byte("EPISYSDB-OUTREACH-GENESIS"), k0, k1),
	}
}

func (e *Engine) QueueTargetedOutreach(recipient, org, role, cohort string) OutreachPayload {
	var subj, body string
	switch cohort {
	case "assistive-burnaby":
		subj = fmt.Sprintf("Assistive Operations Pilot — Epistemic Foundry x %s", org)
		body = fmt.Sprintf("Hello %s (%s),\n\nWe are launching a local-first, low-cognitive-load enterprise operations platform built in Vancouver with full keyboard/screen-reader accessibility and zero cloud subscription overhead. We would love to explore a Burnaby/Vancouver accessibility pilot with %s.", recipient, role, org)
	case "quantum-hybrid":
		subj = fmt.Sprintf("256-Qubit C11 PIMC + D-Wave SAPI Hybrid Dispatch — %s", org)
		body = fmt.Sprintf("Hello %s (%s),\n\nWe have verified a bit-sliced 256-qubit Path-Integral Monte Carlo tunneling engine with automatic D-Wave SAPI v2 dispatch and cryptographic lineage sealing, and would welcome technical feedback from %s.", recipient, role, org)
	default:
		subj = fmt.Sprintf("Sovereign Air-Gapped Enterprise Core — %s", org)
		body = fmt.Sprintf("Hello %s (%s),\n\nEpistemic Foundry delivers deterministic, customer-owned enterprise software that runs air-gapped on commodity CPUs with full cryptographic auditability for %s.", recipient, role, org)
	}

	p := OutreachPayload{
		Recipient:    recipient,
		Organization: org,
		Role:         role,
		Cohort:       cohort,
		Subject:      subj,
		Body:         body,
	}
	if e.eng != nil && e.chain != nil {
		raw, _ := json.Marshal(p)
		_, _ = e.chain.AtomizeAndCommit(e.eng, 0x0D02, raw)
	}
	return p
}
