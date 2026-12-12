package saas

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"

	"atom-periodic-engine/pkg/export"
	"atom-periodic-engine/pkg/ledger"
	"atom-periodic-engine/pkg/wal"
)

type Tenant struct {
	ID            uint32 `json:"tenant_id"`
	Name          string `json:"name"`
	APIKey        string `json:"-"`
	AccountOffset uint32 `json:"account_offset"`
	MonthlyQuota  uint64 `json:"monthly_quota"`
	AtomsUsed     atomic.Uint64
	TransfersUsed atomic.Uint64
}

type Gateway struct {
	mu      sync.RWMutex
	tenants map[string]*Tenant
	Engine  *wal.AtomEngine
	Ledger  *ledger.Ledger
	ColdSeg string
	K0, K1  uint64
}

func NewGateway(eng *wal.AtomEngine, l *ledger.Ledger, coldSeg string, k0, k1 uint64) *Gateway {
	return &Gateway{
		tenants: make(map[string]*Tenant),
		Engine:  eng,
		Ledger:  l,
		ColdSeg: coldSeg,
		K0:      k0,
		K1:      k1,
	}
}

func (g *Gateway) ProvisionTenant(id uint32, name, apiKey string, quota uint64, initialSeed uint64) *Tenant {
	g.mu.Lock()
	defer g.mu.Unlock()
	t := &Tenant{
		ID:            id,
		Name:          name,
		APIKey:        apiKey,
		AccountOffset: id * 1024,
		MonthlyQuota:  quota,
	}
	g.tenants[apiKey] = t
	g.Ledger.SeedAccount(t.AccountOffset, initialSeed, ledger.FlagNoOverdraft)
	return t
}

func (g *Gateway) authenticate(r *http.Request) *Tenant {
	auth := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if len(auth) <= len(prefix) || auth[:len(prefix)] != prefix {
		return nil
	}
	token := auth[len(prefix):]
	g.mu.RLock()
	defer g.mu.RUnlock()
	for k, t := range g.tenants {
		if subtle.ConstantTimeCompare([]byte(k), []byte(token)) == 1 {
			return t
		}
	}
	return nil
}

func (g *Gateway) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.ServeFile(w, r, "web/saas_console.html")
			return
		}
		http.NotFound(w, r)
	})

	mux.HandleFunc("/v1/transfers", func(w http.ResponseWriter, r *http.Request) {
		t := g.authenticate(r)
		if t == nil {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		if t.AtomsUsed.Load() >= t.MonthlyQuota {
			http.Error(w, `{"error":"monthly quota exceeded"}`, http.StatusPaymentRequired)
			return
		}
		var req struct {
			FromAcct uint32 `json:"from_acct"`
			ToAcct   uint32 `json:"to_acct"`
			Amount   uint64 `json:"amount"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.FromAcct >= 1024 || req.ToAcct >= 1024 {
			http.Error(w, `{"error":"invalid transfer payload"}`, http.StatusBadRequest)
			return
		}
		batch := make([]wal.Atom, 1)
		ledger.EncodeTransfer(&batch[0], t.AccountOffset+req.FromAcct, t.AccountOffset+req.ToAcct, req.Amount, ledger.FlagNoOverdraft)
		if g.Ledger.ExecuteBatch(g.Engine, batch) == 0 {
			http.Error(w, `{"error":"insufficient funds or invalid transfer"}`, http.StatusUnprocessableEntity)
			return
		}
		used := t.AtomsUsed.Add(1)
		txs := t.TransfersUsed.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":          "committed",
			"tenant":          t.Name,
			"transfers_used":  txs,
			"quota_remaining": t.MonthlyQuota - used,
		})
	})

	mux.HandleFunc("/v1/usage", func(w http.ResponseWriter, r *http.Request) {
		t := g.authenticate(r)
		if t == nil {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		d, c, txCount, lastSeq := g.Ledger.Account(t.AccountOffset)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tenant_id":        t.ID,
			"tenant_name":      t.Name,
			"atoms_metered":    t.AtomsUsed.Load(),
			"monthly_quota":    t.MonthlyQuota,
			"treasury_balance": c - d,
			"treasury_txs":     txCount,
			"history_head_seq": lastSeq,
		})
	})

	mux.HandleFunc("/v1/audit.pdf", func(w http.ResponseWriter, r *http.Request) {
		t := g.authenticate(r)
		if t == nil {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		_, _ = g.Engine.DrainAtomsIoUring(1)
		pdfPath := fmt.Sprintf("/tmp/tenant_%d_audit.pdf", t.ID)
		if _, err := export.GenerateAuditPDF(g.ColdSeg, pdfPath, g.K0, g.K1); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		http.ServeFile(w, r, pdfPath)
	})

	mux.HandleFunc("/v1/balance", func(w http.ResponseWriter, r *http.Request) {
		t := g.authenticate(r)
		if t == nil {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		acct, _ := strconv.ParseUint(r.URL.Query().Get("acct"), 10, 32)
		if acct >= 1024 {
			http.Error(w, `{"error":"account out of tenant namespace"}`, http.StatusBadRequest)
			return
		}
		d, c, txs, seq := g.Ledger.Account(t.AccountOffset + uint32(acct))
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"account":  acct,
			"balance":  c - d,
			"tx_count": txs,
			"last_seq": seq,
		})
	})

	return mux
}
