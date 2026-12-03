package simulated

import (
	"context"
	"testing"
	"time"
)

func TestWorkUsesConfiguredDuration(t *testing.T) {
	start := time.Now()
	if err := Work(context.Background(), "report_location", 20); err != nil {
		t.Fatal(err)
	}
	elapsed := time.Since(start)
	if elapsed < 15*time.Millisecond || elapsed > 500*time.Millisecond {
		t.Fatalf("elapsed work = %v, want roughly 20ms", elapsed)
	}
}

func TestWorkStopsOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := Work(ctx, "request_rescue", 1000); err != context.Canceled {
		t.Fatalf("error = %v, want context canceled", err)
	}
}

func TestLongRunningWorkCancelsPromptly(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- Work(ctx, "request_rescue", 10000)
	}()

	time.Sleep(20 * time.Millisecond)
	cancelledAt := time.Now()
	cancel()
	select {
	case err := <-done:
		if err != context.Canceled {
			t.Fatalf("error = %v, want context canceled", err)
		}
		if elapsed := time.Since(cancelledAt); elapsed > 100*time.Millisecond {
			t.Fatalf("cooperative cancellation took %v, want <=100ms", elapsed)
		}
	case <-time.After(100 * time.Millisecond):
		t.Fatal("long-running work did not stop promptly after cancellation")
	}
}
