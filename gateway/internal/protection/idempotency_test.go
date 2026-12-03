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
