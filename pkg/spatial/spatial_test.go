package spatial_test

import (
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"atom-periodic-engine/pkg/crypto"
	"atom-periodic-engine/pkg/spatial"
	"atom-periodic-engine/pkg/wal"
)

func TestLiveSpatialHubAndPDFEndpoint(t *testing.T) {
	const (
		k0 = uint64(0x1111222233334444)
		k1 = uint64(0x5555666677778888)
	)
	dir := t.TempDir()
	hot := filepath.Join(dir, "hot.wal")
	cold := filepath.Join(dir, "cold")

	eng, err := wal.OpenAtomEngine(hot, cold, 4096, 8192, -1)
	if err != nil {
		t.Fatalf("OpenAtomEngine: %v", err)
	}

	atoms := make([]wal.Atom, 32)
	for i := range atoms {
		atoms[i].Magic = 0x41544F4D
		atoms[i].Species = 0x0002
		atoms[i].ValenceMask = wal.ValenceDurable | wal.ValenceAccessible
		atoms[i].SeqID = uint64(i + 1)
		binary.LittleEndian.PutUint64(atoms[i].Body[0:8], uint64(i*10))
		crypto.SealAtomMAC(k0, k1, &atoms[i])
	}
	_, _ = eng.AppendAtoms(atoms)
	eng.Close()

	hub := spatial.NewLiveSpatialHub(cold, k0, k1)
	srv := httptest.NewServer(hub.Handler("../../web"))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/audit.pdf")
	if err != nil {
		t.Fatalf("GET /audit.pdf failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Content-Type"), "application/pdf") {
		t.Fatalf("unexpected PDF response: status=%d type=%s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
}

func TestBinaryAtomIngestEndpoint(t *testing.T) {
	const (
		k0 = uint64(0x1111222233334444)
		k1 = uint64(0x5555666677778888)
	)
	dir := t.TempDir()
	eng, err := wal.OpenAtomEngine(filepath.Join(dir, "h.wal"), filepath.Join(dir, "c"), 4096, 8192, -1)
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	hub := spatial.NewLiveSpatialHub(filepath.Join(dir, "c"), k0, k1)
	hub.Engine = eng
	srv := httptest.NewServer(hub.Handler("../../web"))
	defer srv.Close()

	rawAtom := make([]byte, 64)
	binary.LittleEndian.PutUint32(rawAtom[0:4], 0x41544F4D)
	binary.LittleEndian.PutUint16(rawAtom[4:6], 0x0002)
	binary.LittleEndian.PutUint16(rawAtom[6:8], 0x0007)
	binary.LittleEndian.PutUint64(rawAtom[40:48], 777)

	resp, err := http.Post(srv.URL+"/ingest", "application/octet-stream", strings.NewReader(string(rawAtom)))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("binary ingest failed: status=%v err=%v", resp, err)
	}
	_ = resp.Body.Close()
}
