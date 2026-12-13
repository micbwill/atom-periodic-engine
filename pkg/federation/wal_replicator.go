package federation

import (
	"bytes"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"net/http"
	"sync"
	"time"
)

type ReplicatedSegment struct {
	NodeID  string `json:"node_id"`
	HeadSeq uint64 `json:"head_seq"`
	CRC32C  uint32 `json:"crc32c"`
	Payload []byte `json:"payload"`
}

// QuorumReplicator replicates sealed WAL frames across LAN peer nodes with CRC32C verification.
type QuorumReplicator struct {
	mu       sync.RWMutex
	LocalID  string
	Peers    []string
	Received map[uint64]ReplicatedSegment
	Client   *http.Client
}

func NewQuorumReplicator(localID string, peers []string) *QuorumReplicator {
	return &QuorumReplicator{
		LocalID:  localID,
		Peers:    peers,
		Received: make(map[uint64]ReplicatedSegment),
		Client:   &http.Client{Timeout: 3 * time.Second},
	}
}

func (q *QuorumReplicator) IngestSegment(seg ReplicatedSegment) error {
	if crc32.Checksum(seg.Payload, crc32.MakeTable(crc32.Castagnoli)) != seg.CRC32C {
		return fmt.Errorf("crc32c_mismatch: corrupted segment seq=%d", seg.HeadSeq)
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.Received[seg.HeadSeq] = seg
	return nil
}

// ReplicateWithQuorum broadcasts a CRC32C-verified WAL frame and verifies majority quorum acks.
func (q *QuorumReplicator) ReplicateWithQuorum(seq uint64, payload []byte) (int, error) {
	crc := crc32.Checksum(payload, crc32.MakeTable(crc32.Castagnoli))
	seg := ReplicatedSegment{NodeID: q.LocalID, HeadSeq: seq, CRC32C: crc, Payload: payload}
	_ = q.IngestSegment(seg)

	acks := 1 // Local node counts as 1
	raw, _ := json.Marshal(seg)
	for _, peerURL := range q.Peers {
		resp, err := q.Client.Post(peerURL, "application/json", bytes.NewReader(raw))
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				acks++
			}
		}
	}
	quorum := (len(q.Peers)+1)/2 + 1
	if acks < quorum {
		return acks, fmt.Errorf("quorum_not_reached: got %d/%d acks", acks, quorum)
	}
	return acks, nil
}
