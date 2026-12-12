package ledger

import (
	"fmt"
	"math"
)

// DefenseGuard enforces formal conservation invariants and velocity circuit breakers
// to prevent runaway algorithmic loops, integer overflows, and double-spends.
type DefenseGuard struct {
	Balances        map[uint32]uint64
	TotalSupply     uint64
	WindowOps       uint64
	WindowVolume    uint64
	MaxOpsPerWindow uint64
	MaxVolPerWindow uint64
	Tripped         bool
	TripReason      string
	SeenNonces      map[uint64]bool
}

func NewDefenseGuard(initial map[uint32]uint64, maxOps, maxVol uint64) *DefenseGuard {
	bal := make(map[uint32]uint64, len(initial))
	var sum uint64
	for k, v := range initial {
		bal[k] = v
		sum += v
	}
	return &DefenseGuard{
		Balances:        bal,
		TotalSupply:     sum,
		MaxOpsPerWindow: maxOps,
		MaxVolPerWindow: maxVol,
		SeenNonces:      make(map[uint64]bool),
	}
}

func (g *DefenseGuard) ResetWindow() {
	g.WindowOps = 0
	g.WindowVolume = 0
}

func (g *DefenseGuard) ExecuteGuardedTransfer(nonce uint64, from, to uint32, amount uint64) error {
	if g.Tripped {
		return fmt.Errorf("circuit_breaker_open: %s", g.TripReason)
	}
	if g.SeenNonces[nonce] {
		return fmt.Errorf("replay_blocked: duplicate nonce %d", nonce)
	}
	if from == to || amount == 0 {
		return fmt.Errorf("invalid_transfer: zero amount or self-transfer")
	}
	if g.WindowOps+1 > g.MaxOpsPerWindow {
		g.Tripped = true
		g.TripReason = fmt.Sprintf("velocity_ops_exceeded(%d > %d)", g.WindowOps+1, g.MaxOpsPerWindow)
		return fmt.Errorf("circuit_breaker_tripped: %s", g.TripReason)
	}
	if amount > math.MaxUint64-g.WindowVolume || g.WindowVolume+amount > g.MaxVolPerWindow {
		g.Tripped = true
		g.TripReason = fmt.Sprintf("velocity_volume_exceeded(%d + %d > %d)", g.WindowVolume, amount, g.MaxVolPerWindow)
		return fmt.Errorf("circuit_breaker_tripped: %s", g.TripReason)
	}
	srcBal := g.Balances[from]
	if srcBal < amount {
		return fmt.Errorf("insufficient_funds: account %d has %d < %d", from, srcBal, amount)
	}
	dstBal := g.Balances[to]
	if amount > math.MaxUint64-dstBal {
		return fmt.Errorf("overflow_blocked: destination balance overflow")
	}

	g.Balances[from] = srcBal - amount
	g.Balances[to] = dstBal + amount
	g.SeenNonces[nonce] = true
	g.WindowOps++
	g.WindowVolume += amount

	// Formal double-entry conservation invariant assertion
	var checkSum uint64
	for _, v := range g.Balances {
		checkSum += v
	}
	if checkSum != g.TotalSupply {
		g.Tripped = true
		g.TripReason = fmt.Sprintf("conservation_violation(%d != %d)", checkSum, g.TotalSupply)
		return fmt.Errorf("fatal_invariant: %s", g.TripReason)
	}
	return nil
}
