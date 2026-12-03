package resources

import (
	"context"
	"errors"
	"sync"
	"time"
)

type Status string

const (
	StatusReserved  Status = "reserved"
	StatusRunning   Status = "running"
	StatusCompleted Status = "completed"
	StatusCancelled Status = "cancelled"
	StatusTimedOut  Status = "timed_out"
	StatusOrphaned  Status = "orphaned"
	StatusFailed    Status = "failed"
)

type record struct {
	cancel   context.CancelFunc
	onExpire func()
	reserved time.Time
	started  time.Time
	watchdog *time.Timer
}

type Snapshot struct {
	Active                int
	Reserved              int
	Running               int
	Completed             uint64
	Cancelled             uint64
	TimedOut              uint64
	Orphaned              uint64
	Failed                uint64
	TotalWorkerSeconds    float64
	OrphanedWorkerSeconds float64
}

type Tracker struct {
	mu          sync.Mutex
	capacity    int
	hardCeiling time.Duration
	active      map[string]*record
	snapshot    Snapshot
}

func NewTracker(capacity int, hardCeiling time.Duration) *Tracker {
	if capacity < 1 {
		capacity = 1
	}
	if hardCeiling <= 0 {
		hardCeiling = 15 * time.Second
	}
	return &Tracker{
		capacity:    capacity,
		hardCeiling: hardCeiling,
		active:      make(map[string]*record),
	}
}

func (t *Tracker) Reserve(requestID string, cancel context.CancelFunc, onExpire func()) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.active) >= t.capacity {
		return false
	}
	if _, exists := t.active[requestID]; exists {
		return false
	}
	t.active[requestID] = &record{cancel: cancel, onExpire: onExpire, reserved: time.Now()}
	t.snapshot.Active = len(t.active)
	t.snapshot.Reserved++
	return true
}

func (t *Tracker) Start(requestID string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	rec, exists := t.active[requestID]
	if !exists {
		return false
	}
	if rec.started.IsZero() {
		rec.started = time.Now()
		t.snapshot.Reserved--
		t.snapshot.Running++
		rec.watchdog = time.AfterFunc(t.hardCeiling, func() {
			t.expire(requestID)
		})
	}
	return true
}

func (t *Tracker) Finish(requestID string, err error) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	rec, exists := t.active[requestID]
	if !exists {
		return false
	}
	if rec.watchdog != nil {
		rec.watchdog.Stop()
	}
	if !rec.started.IsZero() {
		t.snapshot.Running--
		elapsed := time.Since(rec.started).Seconds()
		t.snapshot.TotalWorkerSeconds += elapsed
	} else {
		t.snapshot.Reserved--
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		t.snapshot.TimedOut++
	case errors.Is(err, context.Canceled):
		t.snapshot.Cancelled++
	case err != nil:
		t.snapshot.Failed++
	default:
		t.snapshot.Completed++
	}
	delete(t.active, requestID)
	t.snapshot.Active = len(t.active)
	return true
}

func (t *Tracker) Abort(requestID string) bool {
	return t.Finish(requestID, context.Canceled)
}

func (t *Tracker) expire(requestID string) {
	t.mu.Lock()
	rec, exists := t.active[requestID]
	if !exists || rec.started.IsZero() {
		t.mu.Unlock()
		return
	}
	t.snapshot.Running--
	elapsed := time.Since(rec.started).Seconds()
	t.snapshot.TotalWorkerSeconds += elapsed
	t.snapshot.OrphanedWorkerSeconds += elapsed
	t.snapshot.Orphaned++
	delete(t.active, requestID)
	t.snapshot.Active = len(t.active)
	t.mu.Unlock()
	rec.cancel()
	if rec.onExpire != nil {
		rec.onExpire()
	}
}

func (t *Tracker) Snapshot() Snapshot {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.snapshot
}
