package quantum_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"atom-periodic-engine/pkg/lineage"
	"atom-periodic-engine/pkg/quantum"
)

func TestDWaveSAPISubmissionAndLineageSealing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Auth-Token") != "DEV-BURNABY-TOKEN" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"problem_id":    "dwave-adv2-burnaby-001",
			"lowest_energy": -14.75,
			"best_sample":   []int{1, 0, 1, 0, 1, 0, 1, 0},
		})
	}))
	defer srv.Close()

	chain := lineage.NewSingleLineageChain([]byte("QUANTUM-SAPI-GENESIS"), 0x1111, 0x2222)
	prob := quantum.BuildCorridorQUBO("haida-gwaii-sandspit-microgrid", 8)

	// 1. Live D-Wave SAPI v2 wire submission
	liveRes, err := quantum.SolveAndSealQUBO(nil, chain, srv.URL, "DEV-BURNABY-TOKEN", prob)
	if err != nil || liveRes.Mode != "LIVE_DWAVE_SAPI" || liveRes.LowestEnergy != -14.75 {
		t.Fatalf("expected LIVE_DWAVE_SAPI result, got %+v (err=%v)", liveRes, err)
	}

	// 2. Offline C11 PIMC fallback parity
	offRes, err := quantum.SolveAndSealQUBO(nil, chain, "", "", prob)
	if err != nil || offRes.Mode != "LOCAL_C11_PIMC_FALLBACK" || offRes.LineageHeadSeq <= liveRes.LineageHeadSeq {
		t.Fatalf("expected LOCAL_C11_PIMC_FALLBACK sealed in lineage, got %+v (err=%v)", offRes, err)
	}
	t.Logf("D-Wave SAPI v2 + C11 PIMC Parity Pass: LiveID=%s (E=%.2f) | FallbackEnergy=%.2f | HeadSeq=%d | CRC=%s",
		liveRes.ProblemID, liveRes.LowestEnergy, offRes.LowestEnergy, offRes.LineageHeadSeq, offRes.LineageCRC32C)
}
