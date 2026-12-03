package admission

import (
	"testing"
	"time"
)

func TestFirstContactEmergencyUsesReserve(t *testing.T) {
	decision := Decide(Inputs{
		HardLimit:        ReasonOk,
		Emergency:        true,
		FirstContact:     true,
		ReserveAvailable: true,
		Pressure:         0.5,
		CostMillis:       100,
	})
	if decision.Action != DecisionAdmit || decision.Reason != ReasonReserve {
		t.Fatalf("decision = %+v", decision)
	}
	if decision.PolicyVersion == "" {
		t.Fatal("policy version missing")
	}
}

func TestDeterministicAdmission(t *testing.T) {
	input := Inputs{Emergency: true, FirstContact: true, ReserveAvailable: true, Pressure: 0.2, CostMillis: 50}
	a := Decide(input)
	b := Decide(input)
	if a != b {
		t.Fatalf("nondeterministic decisions: %+v %+v", a, b)
	}
}

func TestCostPressureIsolates(t *testing.T) {
	decision := Decide(Inputs{HardLimit: ReasonOk, Pressure: 0.9, CostMillis: 200})
	if decision.Action != DecisionIsolate || decision.Reason != ReasonCostPressure {
		t.Fatalf("decision = %+v", decision)
	}
}

func TestDeferralQueueExpires(t *testing.T) {
	queue := NewDeferralQueue(2, 5*time.Millisecond)
	if !queue.Push("one") {
		t.Fatal("first item rejected")
	}
	time.Sleep(10 * time.Millisecond)
	if queue.Len() != 0 {
		t.Fatal("expired item remained in queue")
	}
}
