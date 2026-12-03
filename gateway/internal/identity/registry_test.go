package identity

import (
	"testing"
	"time"
)

func TestRegistryRecognisesFirstContact(t *testing.T) {
	registry := NewRegistry(Config{MaxFirstContactsPerGroup: 2, Window: time.Minute})
	first, allowed := registry.Observe("token-a", "group-a")
	if !first || !allowed {
		t.Fatal("first identity rejected")
	}
	first, allowed = registry.Observe("token-a", "group-a")
	if first || !allowed {
		t.Fatal("known identity marked as first contact")
	}
}

func TestRegistryLimitsIdentityIssuancePerGroup(t *testing.T) {
	registry := NewRegistry(Config{MaxFirstContactsPerGroup: 1, Window: time.Minute})
	if _, allowed := registry.Observe("token-a", "group-a"); !allowed {
		t.Fatal("first identity rejected")
	}
	if _, allowed := registry.Observe("token-b", "group-a"); allowed {
		t.Fatal("second identity exceeded group issuance limit")
	}
}

func TestReserveCannotBeConsumedByNonFirstContact(t *testing.T) {
	reserve := NewReserve(1, 1)
	if reserve.TryAcquire("group-a") == false {
		t.Fatal("first-contact slot unavailable")
	}
	reserve.Release("group-a")

	if !reserve.TryAcquire("group-a") {
		t.Fatal("reserve did not release")
	}
	inUse, capacity := reserve.Usage()
	if inUse != 1 || capacity != 1 {
		t.Fatalf("reserve usage = %d/%d", inUse, capacity)
	}
}

func TestReservePerGroupAndGlobalBounds(t *testing.T) {
	reserve := NewReserve(2, 1)
	if !reserve.TryAcquire("group-a") {
		t.Fatal("group-a slot unavailable")
	}
	if reserve.TryAcquire("group-a") {
		t.Fatal("group-a exceeded reserve cap")
	}
	if !reserve.TryAcquire("group-b") {
		t.Fatal("group-b slot unavailable")
	}
	if reserve.TryAcquire("group-c") {
		t.Fatal("global reserve exceeded")
	}
}
