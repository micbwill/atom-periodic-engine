package wal

import (
	"fmt"
	"runtime"
	"sync"
)

type EphemeralRecord struct {
	Key        string
	Data       []byte
	ExpiresAt  uint64
	Purged     bool
	Overridden bool
	OverrideBy string
}

type TTLVault struct {
	mu           sync.Mutex
	CurrentEpoch uint64
	Records      map[string]*EphemeralRecord
	PurgeCount   uint64
	Overrides    uint64
}

func NewTTLVault() *TTLVault {
	return &TTLVault{Records: make(map[string]*EphemeralRecord)}
}

func (v *TTLVault) Store(key string, secret []byte, ttlEpochs uint64) {
	v.mu.Lock()
	defer v.mu.Unlock()
	cp := make([]byte, len(secret))
	copy(cp, secret)
	v.Records[key] = &EphemeralRecord{
		Key:       key,
		Data:      cp,
		ExpiresAt: v.CurrentEpoch + ttlEpochs,
	}
}

func (v *TTLVault) AdvanceEpoch(delta uint64) uint64 {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.CurrentEpoch += delta
	var scrubbed uint64
	for _, rec := range v.Records {
		if !rec.Purged && v.CurrentEpoch >= rec.ExpiresAt {
			for i := range rec.Data {
				rec.Data[i] = 0
			}
			runtime.KeepAlive(rec.Data)
			rec.Data = nil
			rec.Purged = true
			v.PurgeCount++
			scrubbed++
		}
	}
	return scrubbed
}

func (v *TTLVault) ApplyHumanOverride(key, operatorID, reason string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if operatorID == "" || reason == "" {
		return fmt.Errorf("human_override: operatorID and reason required")
	}
	rec, ok := v.Records[key]
	if !ok {
		rec = &EphemeralRecord{Key: key}
		v.Records[key] = rec
	}
	rec.Overridden = true
	rec.OverrideBy = operatorID + ":" + reason
	v.Overrides++
	return nil
}
