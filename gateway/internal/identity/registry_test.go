package identity

import (
	"testing"
	"time"
)

func TestRegistryRecognisesFirstContact(t *testing.T) {
	registry := NewRegistry(Config{MaxIssuancesPerGroup: 2, Window: time.Minute})
	token, issued, err := registry.Issue("group-a")
	if err != nil || !issued {
		t.Fatalf("issue token: issued=%v err=%v", issued, err)
	}
	first, allowed := registry.Observe(token, "group-a")
	if !first || !allowed {
		t.Fatal("first identity rejected")
	}
	first, allowed = registry.Observe(token, "group-a")
	if first || !allowed {
		t.Fatal("known identity marked as first contact")
	}
}

func TestRegistryLimitsIdentityIssuancePerGroup(t *testing.T) {
	registry := NewRegistry(Config{MaxIssuancesPerGroup: 1, Window: time.Minute})
	if _, allowed, err := registry.Issue("group-a"); err != nil || !allowed {
		t.Fatal("first identity rejected")
	}
	if _, allowed, err := registry.Issue("group-a"); err != nil || allowed {
		t.Fatal("second identity exceeded group issuance limit")
	}
}

func TestRegistryRejectsUnissuedAndMismatchedTokens(t *testing.T) {
	registry := NewRegistry(Config{MaxIssuancesPerGroup: 2, Window: time.Minute})
	if first, allowed := registry.Observe("client-token", "group-a"); first || allowed {
		t.Fatal("unissued client token was accepted")
	}

	token, _, err := registry.Issue("group-a")
	if err != nil {
		t.Fatal(err)
	}
	if first, allowed := registry.Observe(token, "group-b"); first || allowed {
		t.Fatal("token was accepted for a different group")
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
