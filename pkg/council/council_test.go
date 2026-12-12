package council_test

import (
	"testing"

	"atom-periodic-engine/pkg/council"
)

func TestExplicit36SeatDualMoietyVerification(t *testing.T) {
	seats := council.DefaultUnanimousSeats()
	v := council.EvaluateSeats(seats)
	if !v.ReadyToShip || v.ApprovedSeats != 36 || v.RavenApproved != 18 || v.EagleApproved != 18 {
		t.Fatalf("expected balanced 18 Raven + 18 Eagle = 36/36 approval, got %+v", v)
	}
	t.Log(council.Summary(v))

	seats[13].Satisfied = false // Seat 14: Indigenous Data Sovereignty (OCAP)
	blocked := council.EvaluateSeats(seats)
	if blocked.ReadyToShip || len(blocked.Blockers) != 1 {
		t.Fatalf("expected release blocker when Seat 14 fails, got %+v", blocked)
	}
}
