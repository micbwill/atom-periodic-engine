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
	"atom-periodic-engine/pkg/corridors"
	"atom-periodic-engine/pkg/fabric"
	"atom-periodic-engine/pkg/harvest"
	"atom-periodic-engine/pkg/ledger"
	"atom-periodic-engine/pkg/lineage"
	"atom-periodic-engine/pkg/quantum"
	"atom-periodic-engine/pkg/molecules"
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
	ColdSeg   string
	K0, K1    uint64
	Molecules *molecules.Synthesizer
	Fabric    *fabric.SovereignFabric
	Lineage   *lineage.SingleLineageChain
}

func mustBCFabric() *fabric.SovereignFabric {
	f, _ := fabric.BuildBritishColumbiaFabric(molecules.NewSynthesizer())
	return f
}

func NewGateway(eng *wal.AtomEngine, l *ledger.Ledger, coldSeg string, k0, k1 uint64) *Gateway {
	return &Gateway{
		tenants: make(map[string]*Tenant),
		Engine:  eng,
		Ledger:  l,
		ColdSeg: coldSeg,
		K0:      k0,
		K1:        k1,
		Molecules: molecules.NewSynthesizer(),
		Fabric:    mustBCFabric(),
		Lineage:   lineage.NewSingleLineageChain([]byte("EPISYSDB-SAAS-GENESIS"), k0, k1),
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

	mux.HandleFunc("/metrics", func(w http.ResponseWriter, r *http.Request) {
		committed, rejected, volume := g.Ledger.Stats()
		g.mu.RLock()
		tenantCount := len(g.tenants)
		g.mu.RUnlock()
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		fmt.Fprintf(w, "# HELP atom_ledger_transfers_total Total committed ACID transfers\n")
		fmt.Fprintf(w, "# TYPE atom_ledger_transfers_total counter\n")
		fmt.Fprintf(w, "atom_ledger_transfers_total %d\n", committed)
		fmt.Fprintf(w, "# HELP atom_ledger_rejected_total Total rejected transfers\n")
		fmt.Fprintf(w, "# TYPE atom_ledger_rejected_total counter\n")
		fmt.Fprintf(w, "atom_ledger_rejected_total %d\n", rejected)
		fmt.Fprintf(w, "# HELP atom_ledger_volume_cents Total settled ledger volume\n")
		fmt.Fprintf(w, "# TYPE atom_ledger_volume_cents counter\n")
		fmt.Fprintf(w, "atom_ledger_volume_cents %d\n", volume)
		fmt.Fprintf(w, "# HELP atom_saas_tenants_active Active provisioned SaaS tenants\n")
		fmt.Fprintf(w, "# TYPE atom_saas_tenants_active gauge\n")
		fmt.Fprintf(w, "atom_saas_tenants_active %d\n", tenantCount)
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

	mux.HandleFunc("/v1/molecules", func(w http.ResponseWriter, r *http.Request) {
		if g.authenticate(r) == nil {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"active_molecule": g.Molecules.ActiveID,
			"molecules":       g.Molecules.List(),
		})
	})

	mux.HandleFunc("/v1/molecules/synthesize", func(w http.ResponseWriter, r *http.Request) {
		if g.authenticate(r) == nil {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		var req struct {
			MoleculeID string `json:"molecule_id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		spec, err := g.Molecules.Synthesize(req.MoleculeID)
		if err != nil {
			http.Error(w, `{"error":"unknown molecule"}`, http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":          "synthesized",
			"active_molecule": spec,
			"kernel_status":   g.Molecules.Supervisor.Status(),
		})
	})

	mux.HandleFunc("/v1/quantum/qubo", func(w http.ResponseWriter, r *http.Request) {
		if g.authenticate(r) == nil {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		var req struct {
			NumVariables int                    `json:"num_variables"`
			Sweeps       int                    `json:"sweeps"`
			Couplings    []quantum.QUBOCoupling `json:"couplings"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.NumVariables <= 0 {
			http.Error(w, `{"error":"invalid QUBO payload"}`, http.StatusBadRequest)
			return
		}
		if req.Sweeps <= 0 {
			req.Sweeps = 250
		}
		atoms := make([]wal.Atom, len(req.Couplings))
		for i, c := range req.Couplings {
			atoms[i] = quantum.EncodeQUBOAtom(uint64(i+1), c)
		}
		res := quantum.SolveHybridQUBOStream(g.Engine, atoms, req.NumVariables, req.Sweeps, []byte("CA-BC-BURNABY-QPU-SEAL"))
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(res)
	})

	mux.HandleFunc("/v1/fabric/topology", func(w http.ResponseWriter, r *http.Request) {
		if g.authenticate(r) == nil {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		raw, _ := g.Fabric.TopologyJSON()
		_, _ = w.Write(raw)
	})

	mux.HandleFunc("/v1/quantum/hyper-anneal", func(w http.ResponseWriter, r *http.Request) {
		if g.authenticate(r) == nil {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		var req quantum.HyperAnnealRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"error":"invalid hyper-anneal payload"}`, http.StatusBadRequest)
			return
		}
		rep := quantum.RunHyperAnnealer(g.Engine, req, []byte("CA-BC-BURNABY-QPU-HYPER-V24"))
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(rep)
	})

	mux.HandleFunc("/v1/quantum/pimc-tunnel", func(w http.ResponseWriter, r *http.Request) {
		if g.authenticate(r) == nil {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		var req quantum.PIMCRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"error":"invalid PIMC request"}`, http.StatusBadRequest)
			return
		}
		rep := quantum.RunPIMCTunnelingSolver(g.Engine, req, []byte("CA-BC-BURNABY-ZEPHYR-PIMC-V25"))
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(rep)
	})

	mux.HandleFunc("/v1/corridors/ingest", func(w http.ResponseWriter, r *http.Request) {
		if g.authenticate(r) == nil {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		var req struct {
			CorridorName string `json:"corridor_name"`
			CurrentTSC   uint64 `json:"current_tsc"`
			Frames       []struct {
				Type        string `json:"type"` // "rail", "aero", "maritime", "radar"
				SeqID       uint64 `json:"seq_id"`
				DeadlineTSC uint64 `json:"deadline_tsc"`
				ID          uint32 `json:"id"`
				MetricA     uint32 `json:"metric_a"`
				MetricB     uint32 `json:"metric_b"`
			} `json:"frames"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"error":"invalid corridor payload"}`, http.StatusBadRequest)
			return
		}
		atoms := make([]wal.Atom, 0, len(req.Frames))
		for _, f := range req.Frames {
			switch f.Type {
			case "rail":
				atoms = append(atoms, corridors.EncodeRailAtom(f.SeqID, f.DeadlineTSC, corridors.RailFrame{TrainID: f.ID, MilepostMm: f.MetricA, SpeedCmSec: f.MetricB}))
			case "aero":
				atoms = append(atoms, corridors.EncodeAeroADSBAtom(f.SeqID, f.DeadlineTSC, corridors.AeroFrame{ICAO24: f.ID, AltFeet: int32(f.MetricA)}))
			case "maritime":
				atoms = append(atoms, corridors.EncodeMaritimeAISAtom(f.SeqID, corridors.MaritimeFrame{MMSI: f.ID, ContainerTEU: f.MetricA}))
			case "radar":
				atoms = append(atoms, corridors.EncodeRadarTrackAtom(f.SeqID, f.DeadlineTSC, corridors.RadarTrack{ArrayID: f.ID, RangeCm: f.MetricA}))
			}
		}
		rep, err := corridors.IngestCorridorStream(g.Engine, req.CorridorName, atoms, req.CurrentTSC, g.K0, g.K1)
		if err != nil {
			http.Error(w, `{"error":"corridor ingest failed"}`, http.StatusUnprocessableEntity)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(rep)
	})

	mux.HandleFunc("/v1/harvest/crawl", func(w http.ResponseWriter, r *http.Request) {
		if g.authenticate(r) == nil {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		var cfg harvest.CrawlConfig
		if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
			http.Error(w, `{"error":"invalid crawl config"}`, http.StatusBadRequest)
			return
		}
		rep, err := harvest.CrawlAndSeal(g.Engine, g.Lineage, cfg)
		if err != nil {
			http.Error(w, `{"error":"crawl failed"}`, http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(rep)
	})

	mux.HandleFunc("/v1/harvest/research", func(w http.ResponseWriter, r *http.Request) {
		if g.authenticate(r) == nil {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		var req struct {
			Mode  string `json:"mode"`
			Query string `json:"query"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"error":"invalid research harvest request"}`, http.StatusBadRequest)
			return
		}
		var rep harvest.CrawlReport
		var err error
		if req.Mode == "swh" {
			rep, err = harvest.TriggerSoftwareHeritageSave(g.Engine, g.Lineage, "", req.Query)
		} else {
			rep, err = harvest.HarvestOpenAlexAndArxiv(g.Engine, g.Lineage, "", "", req.Query)
		}
		if err != nil {
			http.Error(w, `{"error":"research harvest failed"}`, http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(rep)
	})

	mux.HandleFunc("/v1/quantum/dwave-solve", func(w http.ResponseWriter, r *http.Request) {
		if g.authenticate(r) == nil {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		var req struct {
			Corridor string `json:"corridor"`
			NumVars  int    `json:"num_vars"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Corridor == "" {
			req.Corridor = "haida-gwaii-sandspit-microgrid"
		}
		prob := quantum.BuildCorridorQUBO(req.Corridor, req.NumVars)
		res, err := quantum.SolveAndSealQUBO(g.Engine, g.Lineage, "", "", prob)
		if err != nil {
			http.Error(w, `{"error":"quantum dispatch failed"}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(res)
	})

	return mux
}
