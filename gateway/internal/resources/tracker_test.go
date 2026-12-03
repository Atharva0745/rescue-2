package resources

import (
	"context"
	"testing"
	"time"
)

func TestReservationLifecycleReleasesCapacity(t *testing.T) {
	tracker := NewTracker(1, time.Second)
	_, cancel := context.WithCancel(context.Background())
	defer cancel()
	if !tracker.Reserve("one", cancel, nil) {
		t.Fatal("reservation rejected")
	}
	if tracker.Reserve("two", cancel, nil) {
		t.Fatal("reservation exceeded capacity")
	}
	if !tracker.Start("one") {
		t.Fatal("start failed")
	}
	time.Sleep(time.Millisecond)
	if !tracker.Finish("one", nil) {
		t.Fatal("finish failed")
	}
	if tracker.Finish("one", nil) {
		t.Fatal("duplicate finish was accepted")
	}
	snapshot := tracker.Snapshot()
	if snapshot.Active != 0 || snapshot.Running != 0 || snapshot.Completed != 1 || snapshot.TotalWorkerSeconds <= 0 {
		t.Fatalf("unexpected snapshot: %+v", snapshot)
	}
}

func TestWatchdogCancelsAndAccountsOrphan(t *testing.T) {
	tracker := NewTracker(1, 20*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	expired := make(chan struct{})
	if !tracker.Reserve("slow", cancel, func() { close(expired) }) {
		t.Fatal("reservation rejected")
	}
	if !tracker.Start("slow") {
		t.Fatal("start failed")
	}
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("watchdog did not cancel execution")
	}
	select {
	case <-expired:
	case <-time.After(time.Second):
		t.Fatal("watchdog callback not invoked")
	}
	snapshot := tracker.Snapshot()
	if snapshot.Active != 0 || snapshot.Orphaned != 1 || snapshot.OrphanedWorkerSeconds <= 0 {
		t.Fatalf("unexpected watchdog snapshot: %+v", snapshot)
	}
	if tracker.Finish("slow", nil) {
		t.Fatal("late finish changed an orphaned reservation")
	}
}

func TestAbortReservedTaskDoesNotLeak(t *testing.T) {
	tracker := NewTracker(1, time.Second)
	_, cancel := context.WithCancel(context.Background())
	if !tracker.Reserve("queued", cancel, nil) {
		t.Fatal("reservation rejected")
	}
	if !tracker.Abort("queued") {
		t.Fatal("abort failed")
	}
	if tracker.Snapshot().Active != 0 {
		t.Fatal("aborted reservation leaked")
	}
}
