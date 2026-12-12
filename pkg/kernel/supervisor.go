package kernel

import (
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
)

type Engine interface {
	ID() string
	Description() string
	Start() error
	Stop() error
}

type managedEngine struct {
	impl    Engine
	enabled atomic.Bool
	running atomic.Bool
}

type Supervisor struct {
	mu      sync.RWMutex
	engines map[string]*managedEngine
}

func NewSupervisor() *Supervisor {
	return &Supervisor{engines: make(map[string]*managedEngine)}
}

func (s *Supervisor) Register(e Engine, defaultEnabled bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	me := &managedEngine{impl: e}
	me.enabled.Store(defaultEnabled)
	s.engines[e.ID()] = me
}

func (s *Supervisor) Toggle(id string, enable bool) error {
	s.mu.RLock()
	me, ok := s.engines[id]
	s.mu.RUnlock()
	if !ok {
		return fmt.Errorf("unknown engine: %s", id)
	}
	me.enabled.Store(enable)
	if enable && !me.running.Load() {
		if err := me.impl.Start(); err != nil {
			return err
		}
		me.running.Store(true)
	} else if !enable && me.running.Load() {
		if err := me.impl.Stop(); err != nil {
			return err
		}
		me.running.Store(false)
	}
	return nil
}

func (s *Supervisor) BootEnabled() error {
	s.mu.RLock()
	ids := make([]string, 0, len(s.engines))
	for id := range s.engines {
		ids = append(ids, id)
	}
	s.mu.RUnlock()
	sort.Strings(ids)

	for _, id := range ids {
		s.mu.RLock()
		me := s.engines[id]
		s.mu.RUnlock()
		if me.enabled.Load() && !me.running.Load() {
			if err := me.impl.Start(); err != nil {
				return fmt.Errorf("engine %s start failed: %w", id, err)
			}
			me.running.Store(true)
		}
	}
	return nil
}

func (s *Supervisor) Status() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids := make([]string, 0, len(s.engines))
	for id := range s.engines {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	out := make([]string, 0, len(ids))
	for _, id := range ids {
		me := s.engines[id]
		state := "OFF"
		if me.running.Load() {
			state = "ON "
		}
		out = append(out, fmt.Sprintf("[%s] %-18s — %s", state, id, me.impl.Description()))
	}
	return out
}
