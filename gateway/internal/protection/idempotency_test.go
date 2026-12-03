package protection

import "testing"

func TestIdempotencyReturnsOriginalOutcome(t *testing.T) {
	store := NewIdempotencyStore()
	first, created := store.Begin("request-1")
	if !created {
		t.Fatal("first request was treated as duplicate")
	}
	if first.Completed {
		t.Fatal("new request was already completed")
	}

	store.Complete("request-1", 200, []byte(`{"status":"completed"}`))
	duplicate, created := store.Begin("request-1")
	if created {
		t.Fatal("duplicate request created a new outcome")
	}
	if !duplicate.Completed || duplicate.StatusCode != 200 {
		t.Fatalf("duplicate outcome = %+v", duplicate)
	}
}

func TestPendingIdempotencyOutcomeCanBeUpdatedAfterPromotion(t *testing.T) {
	store := NewIdempotencyStore()
	if _, created := store.Begin("request-2"); !created {
		t.Fatal("request was not created")
	}
	store.SetPending("request-2", []byte(`{"status":"deferred"}`))
	pending, exists := store.Get("request-2")
	if !exists || pending.Completed || pending.StatusCode != 202 {
		t.Fatalf("pending outcome = %+v, exists=%v", pending, exists)
	}
	store.Complete("request-2", 200, []byte(`{"status":"completed"}`))
	completed, exists := store.Get("request-2")
	if !exists || !completed.Completed || completed.StatusCode != 200 {
		t.Fatalf("completed outcome = %+v, exists=%v", completed, exists)
	}
}
