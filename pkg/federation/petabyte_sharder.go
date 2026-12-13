package federation

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"sort"
	"sync"
)

type ShardNode struct {
	ShardID    string `json:"shard_id"`
	Region     string `json:"region"`
	Endpoint   string `json:"endpoint"`
	CapacityTB uint64 `json:"capacity_tb"`
	Healthy    bool   `json:"healthy"`
}

type vnodeEntry struct {
	hash    uint32
	shardID string
}

// PetabyteShardRing routes petabyte-scale WAL streams across geo-distributed shards
// using CRC32C consistent hashing with automatic regional failover.
type PetabyteShardRing struct {
	mu       sync.RWMutex
	replicas int
	nodes    map[string]ShardNode
	ring     []vnodeEntry
	table    *crc32.Table
}

func NewPetabyteShardRing(virtualReplicas int) *PetabyteShardRing {
	if virtualReplicas <= 0 {
		virtualReplicas = 128
	}
	return &PetabyteShardRing{
		replicas: virtualReplicas,
		nodes:    make(map[string]ShardNode),
		table:    crc32.MakeTable(crc32.Castagnoli),
	}
}

func (r *PetabyteShardRing) AddShard(node ShardNode) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.nodes[node.ShardID] = node
	r.rebuildLocked()
}

func (r *PetabyteShardRing) SetShardHealth(shardID string, healthy bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if n, ok := r.nodes[shardID]; ok {
		n.Healthy = healthy
		r.nodes[shardID] = n
		r.rebuildLocked()
	}
}

func (r *PetabyteShardRing) rebuildLocked() {
	r.ring = r.ring[:0]
	var buf [8]byte
	for id, node := range r.nodes {
		if !node.Healthy {
			continue
		}
		for v := 0; v < r.replicas; v++ {
			binary.LittleEndian.PutUint32(buf[0:4], uint32(v))
			h := crc32.Update(0, r.table, []byte(id))
			h = crc32.Update(h, r.table, buf[0:4])
			r.ring = append(r.ring, vnodeEntry{hash: h, shardID: id})
		}
	}
	sort.Slice(r.ring, func(i, j int) bool { return r.ring[i].hash < r.ring[j].hash })
}

// LocateReplicas returns up to `rf` distinct healthy shards across regions for a given key.
func (r *PetabyteShardRing) LocateReplicas(key []byte, rf int) ([]ShardNode, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if len(r.ring) == 0 {
		return nil, fmt.Errorf("shard_ring: no healthy shards available")
	}
	h := crc32.Checksum(key, r.table)
	idx := sort.Search(len(r.ring), func(i int) bool { return r.ring[i].hash >= h })
	if idx == len(r.ring) {
		idx = 0
	}

	seen := make(map[string]bool, rf)
	out := make([]ShardNode, 0, rf)
	for step := 0; step < len(r.ring) && len(out) < rf; step++ {
		cand := r.ring[(idx+step)%len(r.ring)].shardID
		if !seen[cand] {
			seen[cand] = true
			out = append(out, r.nodes[cand])
		}
	}
	return out, nil
}

func (r *PetabyteShardRing) TotalCapacityTB() uint64 {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var sum uint64
	for _, n := range r.nodes {
		if n.Healthy {
			sum += n.CapacityTB
		}
	}
	return sum
}
