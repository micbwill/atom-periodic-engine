package sim

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
)

// EntityState holds fixed-point Q16.16 coordinates and velocities (zero float drift).
type EntityState struct {
	ID      uint32 `json:"id"`
	PosX    int64  `json:"pos_x"`
	PosY    int64  `json:"pos_y"`
	VelX    int64  `json:"vel_x"`
	VelY    int64  `json:"vel_y"`
	Clamped bool   `json:"clamped"`
}

// FrameSnapshot captures a deterministic lockstep frame for instant rollback/replay.
type FrameSnapshot struct {
	Tick      uint64        `json:"tick"`
	FrameHash uint32        `json:"frame_hash"`
	Entities  []EntityState `json:"entities"`
}

// LockstepEngine executes fixed-timestep integer simulation with hardware-style safety interlocks.
type LockstepEngine struct {
	Tick       uint64
	MinBound   int64
	MaxBound   int64
	MaxSpeed   int64
	Entities   []EntityState
	History    []FrameSnapshot
	Interlocks uint64
}

func NewLockstepEngine(entityCount int, minBound, maxBound, maxSpeed int64) *LockstepEngine {
	ents := make([]EntityState, entityCount)
	for i := range ents {
		ents[i] = EntityState{
			ID:   uint32(i + 1),
			PosX: int64(i*100) << 16,
			PosY: int64(i*50) << 16,
			VelX: int64((i%5)+1) << 15,
			VelY: int64((i%3)-1) << 15,
		}
	}
	return &LockstepEngine{
		MinBound: minBound << 16,
		MaxBound: maxBound << 16,
		MaxSpeed: maxSpeed << 16,
		Entities: ents,
		History:  make([]FrameSnapshot, 0, 256),
	}
}

func saturatingAddInt64(a, b int64) int64 {
	if b > 0 && a > 9223372036854775807-b {
		return 9223372036854775807
	}
	if b < 0 && a < -9223372036854775808-b {
		return -9223372036854775808
	}
	return a + b
}

func clampInt64(v, lo, hi int64) (int64, bool) {
	if v < lo {
		return lo, true
	}
	if v > hi {
		return hi, true
	}
	return v, false
}

// Step advances the simulation by one deterministic fixed-point tick and records a CRC32C frame hash.
func (e *LockstepEngine) Step() FrameSnapshot {
	e.Tick++
	var buf [36]byte
	crc := uint32(0)
	table := crc32.IEEETable

	for i := range e.Entities {
		ent := &e.Entities[i]
		vx, c1 := clampInt64(ent.VelX, -e.MaxSpeed, e.MaxSpeed)
		vy, c2 := clampInt64(ent.VelY, -e.MaxSpeed, e.MaxSpeed)
		ent.VelX, ent.VelY = vx, vy

		nx, c3 := clampInt64(saturatingAddInt64(ent.PosX, vx), e.MinBound, e.MaxBound)
		ny, c4 := clampInt64(saturatingAddInt64(ent.PosY, vy), e.MinBound, e.MaxBound)
		if c3 {
			ent.VelX = -ent.VelX
		}
		if c4 {
			ent.VelY = -ent.VelY
		}
		ent.PosX, ent.PosY = nx, ny
		ent.Clamped = c1 || c2 || c3 || c4
		if ent.Clamped {
			e.Interlocks++
		}

		binary.LittleEndian.PutUint32(buf[0:4], ent.ID)
		binary.LittleEndian.PutUint64(buf[4:12], uint64(ent.PosX))
		binary.LittleEndian.PutUint64(buf[12:20], uint64(ent.PosY))
		binary.LittleEndian.PutUint64(buf[20:28], uint64(ent.VelX))
		binary.LittleEndian.PutUint64(buf[28:36], uint64(ent.VelY))
		crc = crc32.Update(crc, table, buf[:])
	}

	cp := make([]EntityState, len(e.Entities))
	copy(cp, e.Entities)
	snap := FrameSnapshot{Tick: e.Tick, FrameHash: crc, Entities: cp}
	e.History = append(e.History, snap)
	return snap
}

// RollbackToTick restores exact deterministic state to any prior recorded tick.
func (e *LockstepEngine) RollbackToTick(targetTick uint64) (FrameSnapshot, error) {
	for idx := len(e.History) - 1; idx >= 0; idx-- {
		if e.History[idx].Tick == targetTick {
			snap := e.History[idx]
			copy(e.Entities, snap.Entities)
			e.Tick = snap.Tick
			e.History = e.History[:idx+1]
			return snap, nil
		}
	}
	return FrameSnapshot{}, fmt.Errorf("lockstep: tick %d not in snapshot ring", targetTick)
}
