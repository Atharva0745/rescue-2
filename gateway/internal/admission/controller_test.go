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

func TestSourceLimitDefersForPromotion(t *testing.T) {
	decision := Decide(Inputs{HardLimit: ReasonSourceLimit})
	if decision.Action != DecisionDefer || decision.Reason != ReasonSourceLimit {
		t.Fatalf("decision = %+v", decision)
	}
}

func TestDeferralQueueExpires(t *testing.T) {
	queue := NewDeferralQueue(2, 5*time.Millisecond)
	expired := false
	if !queue.PushItem(DeferredItem{RequestID: "one", OnExpire: func() { expired = true }}) {
		t.Fatal("first item rejected")
	}
	time.Sleep(10 * time.Millisecond)
	promoted, expiredCount := queue.Process()
	if promoted != 0 || expiredCount != 1 || queue.Len() != 0 || !expired {
		t.Fatal("expired item remained in queue")
	}
}

func TestDeferralQueuePromotesWhenCapacityBecomesAvailable(t *testing.T) {
	queue := NewDeferralQueue(2, time.Second)
	available := false
	if !queue.PushItem(DeferredItem{
		RequestID: "one",
		Promote:   func() bool { return available },
	}) {
		t.Fatal("item rejected")
	}
	if promoted, _ := queue.Process(); promoted != 0 || queue.Len() != 1 {
		t.Fatal("item promoted before capacity was available")
	}
	available = true
	if promoted, _ := queue.Process(); promoted != 1 || queue.Len() != 0 {
		t.Fatal("item was not promoted after capacity became available")
	}
}

func TestDeferralQueueExpiresWhenTaskContextEnds(t *testing.T) {
	queue := NewDeferralQueue(1, time.Second)
	expired := false
	if !queue.PushItem(DeferredItem{
		RequestID: "deadline",
		Expired:   func() bool { return true },
		OnExpire:  func() { expired = true },
	}) {
		t.Fatal("item rejected")
	}
	if _, count := queue.Process(); count != 1 || !expired || queue.Len() != 0 {
		t.Fatal("context-expired item was not removed")
	}
}
