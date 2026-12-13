package federation_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"atom-periodic-engine/pkg/federation"
)

func TestQuorumReplicatorFaultTolerance(t *testing.T) {
	// 1 healthy peer + 1 offline peer + 1 local = 2/3 majority quorum succeeds
	healthy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer healthy.Close()

	rep := federation.NewQuorumReplicator("m710q-primary", []string{healthy.URL, "http://127.0.0.1:1"})
	acks, err := rep.ReplicateWithQuorum(42, []byte("ATOM-FRAME-42"))
	if err != nil || acks != 2 {
		t.Fatalf("expected 2/3 quorum success, got acks=%d err=%v", acks, err)
	}

	// Corrupt CRC32C payload must be rejected
	if err := rep.IngestSegment(federation.ReplicatedSegment{
		NodeID: "rogue", HeadSeq: 99, CRC32C: 0xDEADBEEF, Payload: []byte("BAD"),
	}); err == nil {
		t.Fatalf("expected CRC32C mismatch rejection")
	}
}
