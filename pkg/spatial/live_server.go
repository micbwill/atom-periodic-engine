package spatial

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"sync"
	"sync/atomic"

	"atom-periodic-engine/pkg/crypto"
	"atom-periodic-engine/pkg/export"
	"atom-periodic-engine/pkg/wal"
)

// LiveSpatialHub broadcasts real-time 3D Atom projections, ingests edge Atoms, and serves live PDF audits.
type LiveSpatialHub struct {
	mu          sync.RWMutex
	subscribers map[chan []byte]struct{}
	Engine      *wal.AtomEngine
	ColdDir     string
	SecretK0    uint64
	SecretK1    uint64
	NextSeq     atomic.Uint64
}

func NewLiveSpatialHub(coldDir string, k0, k1 uint64) *LiveSpatialHub {
	return &LiveSpatialHub{
		subscribers: make(map[chan []byte]struct{}),
		ColdDir:     coldDir,
		SecretK0:    k0,
		SecretK1:    k1,
	}
}

func (h *LiveSpatialHub) PublishAtoms(atoms []wal.Atom) {
	nodes := ProjectToSpatialLattice(atoms)
	if len(nodes) == 0 {
		return
	}
	payload, err := json.Marshal(nodes)
	if err != nil {
		return
	}

	h.mu.RLock()
	defer h.mu.RUnlock()
	for ch := range h.subscribers {
		select {
		case ch <- payload:
		default:
		}
	}
}

func (h *LiveSpatialHub) Handler(webDir string) http.Handler {
	mux := http.NewServeMux()

	// 1. Edge / WebXR Atom Ingestion Endpoint (accepts raw 64-byte binary Atoms OR JSON intent)
	mux.HandleFunc("/ingest", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, 65536))
		if err != nil || len(body) == 0 {
			http.Error(w, "empty payload", http.StatusBadRequest)
			return
		}

		var atoms []wal.Atom
		if r.Header.Get("Content-Type") == "application/octet-stream" && len(body)%64 == 0 {
			count := len(body) / 64
			atoms = make([]wal.Atom, count)
			rd := bytes.NewReader(body)
			for i := 0; i < count; i++ {
				_ = binary.Read(rd, binary.LittleEndian, &atoms[i])
				atoms[i].SeqID = h.NextSeq.Add(1)
				crypto.SealAtomMAC(h.SecretK0, h.SecretK1, &atoms[i])
			}
		} else {
			var req struct {
				Species uint16 `json:"species"`
				Value   uint64 `json:"value"`
			}
			if err := json.Unmarshal(body, &req); err != nil {
				http.Error(w, "invalid JSON or 64B binary frame", http.StatusBadRequest)
				return
			}
			var a wal.Atom
			a.Magic = 0x41544F4D
			a.Species = req.Species
			if a.Species == 0 {
				a.Species = 0x0002
			}
			a.ValenceMask = wal.ValenceDurable | wal.ValenceFederated | wal.ValenceAccessible
			a.SeqID = h.NextSeq.Add(1)
			binary.LittleEndian.PutUint64(a.Body[0:8], req.Value)
			crypto.SealAtomMAC(h.SecretK0, h.SecretK1, &a)
			atoms = []wal.Atom{a}
		}

		if h.Engine != nil {
			_, _ = h.Engine.AppendAtoms(atoms)
			_, _ = h.Engine.DrainAtoms(1)
		}
		h.PublishAtoms(atoms)

		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"committed":%d,"last_seq":%d}`, len(atoms), atoms[len(atoms)-1].SeqID)
	})

	// 2. Live 60Hz Server-Sent Events (SSE) stream of 3D Spatial Atoms
	mux.HandleFunc("/stream", func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("Access-Control-Allow-Origin", "*")

		ch := make(chan []byte, 64)
		h.mu.Lock()
		h.subscribers[ch] = struct{}{}
		h.mu.Unlock()

		defer func() {
			h.mu.Lock()
			delete(h.subscribers, ch)
			h.mu.Unlock()
		}()

		for {
			select {
			case <-r.Context().Done():
				return
			case msg := <-ch:
				_, _ = fmt.Fprintf(w, "data: %s\n\n", msg)
				flusher.Flush()
			}
		}
	})

	// 3. On-demand ISO 32000-1 PDF 1.4 Cryptographic Audit Certificate
	mux.HandleFunc("/audit.pdf", func(w http.ResponseWriter, r *http.Request) {
		segs, _ := filepath.Glob(filepath.Join(h.ColdDir, "atoms_*.wal"))
		if len(segs) == 0 {
			http.Error(w, "no persisted WAL segments available yet", http.StatusNotFound)
			return
		}
		outPDF := filepath.Join(h.ColdDir, "live_audit.pdf")
		if _, err := export.GenerateAuditPDF(segs[len(segs)-1], outPDF, h.SecretK0, h.SecretK1); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", "inline; filename=atom_audit_certificate.pdf")
		http.ServeFile(w, r, outPDF)
	})

	h.RegisterGPUEndpoints(mux)
	mux.Handle("/", http.FileServer(http.Dir(webDir)))
	return mux
}

// RegisterGPUEndpoints adds raw 64-byte binary mmap ring snapshot delivery for WebGPU compute shaders.
func (h *LiveSpatialHub) RegisterGPUEndpoints(mux *http.ServeMux) {
	mux.HandleFunc("/snapshot.bin", func(w http.ResponseWriter, r *http.Request) {
		if h.Engine == nil {
			http.Error(w, "engine not attached", http.StatusServiceUnavailable)
			return
		}
		head := h.NextSeq.Load()
		var start uint64 = 1
		if head > 65536 {
			start = head - 65535
		}
		atoms, err := h.Engine.ReadAtoms(start, 65536)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("X-Atom-Count", fmt.Sprintf("%d", len(atoms)))
		var buf bytes.Buffer
		for i := range atoms {
			_ = binary.Write(&buf, binary.LittleEndian, &atoms[i])
		}
		_, _ = w.Write(buf.Bytes())
	})
}
