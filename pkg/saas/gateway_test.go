package saas_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"atom-periodic-engine/pkg/ledger"
	"atom-periodic-engine/pkg/saas"
	"atom-periodic-engine/pkg/wal"
)

func TestMultiTenantSaaSGateway(t *testing.T) {
	dir := t.TempDir()
	cold := filepath.Join(dir, "cold")
	eng, _ := wal.OpenAtomEngine(filepath.Join(dir, "hot.wal"), cold, 4096, 8192, -1)
	defer eng.Close()

	l := ledger.NewLedger(16384)
	defer l.Close()

	gw := saas.NewGateway(eng, l, filepath.Join(cold, "atoms_00000001.wal"), 0x1111, 0x2222)
	gw.ProvisionTenant(1, "Acme Fintech Corp", "sk_live_acme_999", 10000, 500000)

	srv := httptest.NewServer(gw.Handler())
	defer srv.Close()

	resp, _ := http.Get(srv.URL + "/v1/usage")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", resp.StatusCode)
	}

	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/transfers", bytes.NewBufferString(`{"from_acct":0,"to_acct":1,"amount":12500}`))
	req.Header.Set("Authorization", "Bearer sk_live_acme_999")
	txResp, err := http.DefaultClient.Do(req)
	if err != nil || txResp.StatusCode != http.StatusOK {
		t.Fatalf("transfer failed: status=%d err=%v", txResp.StatusCode, err)
	}

	uReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/usage", nil)
	uReq.Header.Set("Authorization", "Bearer sk_live_acme_999")
	uResp, _ := http.DefaultClient.Do(uReq)
	var usage map[string]any
	_ = json.NewDecoder(uResp.Body).Decode(&usage)
	if usage["atoms_metered"].(float64) != 1 || usage["treasury_balance"].(float64) != 487500 {
		t.Fatalf("unexpected SaaS usage state: %+v", usage)
	}
}
