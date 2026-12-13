package ledger

import (
	"fmt"
	"sync"
)

// ClearingIntent represents a generic deterministic resource or asset clearing instruction.
type ClearingIntent struct {
	IntentID   string `json:"intent_id"`
	Domain     string `json:"domain"` // e.g., "microgrid-dispatch", "compute-credits", "custom-rail"
	Nonce      uint64 `json:"nonce"`
	FromAcct   uint32 `json:"from_acct"`
	ToAcct     uint32 `json:"to_acct"`
	Amount     uint64 `json:"amount"`
	MaxLatency int64  `json:"max_latency_us"`
}

// SettlementAdapter defines a clean extension interface so external or local modules
// can plug custom clearing engines into DefenseGuard without modifying core invariants.
type SettlementAdapter interface {
	Name() string
	ValidatePolicy(intent ClearingIntent) error
}

type SettlementRouter struct {
	mu       sync.RWMutex
	guard    *DefenseGuard
	adapters map[string]SettlementAdapter
}

func NewSettlementRouter(guard *DefenseGuard) *SettlementRouter {
	return &SettlementRouter{
		guard:    guard,
		adapters: make(map[string]SettlementAdapter),
	}
}

func (r *SettlementRouter) RegisterAdapter(domain string, adapter SettlementAdapter) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.adapters[domain] = adapter
}

func (r *SettlementRouter) RouteAndClear(intent ClearingIntent) error {
	r.mu.RLock()
	adapter, exists := r.adapters[intent.Domain]
	r.mu.RUnlock()
	if exists && adapter != nil {
		if err := adapter.ValidatePolicy(intent); err != nil {
			return fmt.Errorf("adapter(%s) rejected: %w", adapter.Name(), err)
		}
	}
	return r.guard.ExecuteGuardedTransfer(intent.Nonce, intent.FromAcct, intent.ToAcct, intent.Amount)
}
