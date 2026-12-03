package metrics

import (
	"fmt"
	"net/http"
	"sync"
)

var latencyBoundsSeconds = [...]float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5}

type Snapshot struct {
	Accepted              uint64
	Rejected              uint64
	Completed             uint64
	Queue                 int
	Active                int
	TotalUs               uint64
	Reservations          int
	Orphaned              uint64
	WorkerSeconds         float64
	OrphanedWorkerSeconds float64
	LedgerBufferDepth     int
	LedgerDropped         uint64
	LedgerDroppedCritical uint64
	LedgerWriteFailures   uint64
	LatencyCount          uint64
	LatencySumSeconds     float64
	LatencyBuckets        [10]uint64
	Decisions             map[string]uint64
	ReserveUsed           int
	ReserveCapacity       int
}

type Registry struct {
	mu                    sync.Mutex
	accepted              uint64
	rejected              uint64
	completed             uint64
	totalUs               uint64
	queue                 int
	active                int
	reservations          int
	orphaned              uint64
	workerSeconds         float64
	orphanedWorkerSeconds float64
	ledgerBufferDepth     int
	ledgerDropped         uint64
	ledgerDroppedCritical uint64
	ledgerWriteFailures   uint64
	latencyCount          uint64
	latencySumSeconds     float64
	latencyBuckets        [10]uint64
	decisions             map[string]uint64
	reserveUsed           int
	reserveCapacity       int
}

func NewRegistry() *Registry {
	return &Registry{decisions: make(map[string]uint64)}
}

func (r *Registry) RequestAccepted() {
	r.mu.Lock()
	r.accepted++
	r.mu.Unlock()
}

func (r *Registry) RequestRejected() {
	r.mu.Lock()
	r.rejected++
	r.mu.Unlock()
}

func (r *Registry) RequestCompleted(durationMicros uint64) {
	r.mu.Lock()
	r.completed++
	r.totalUs += durationMicros
	seconds := float64(durationMicros) / 1_000_000
	r.latencyCount++
	r.latencySumSeconds += seconds
	for i, bound := range latencyBoundsSeconds {
		if seconds <= bound {
			r.latencyBuckets[i]++
		}
	}
	r.mu.Unlock()
}

func (r *Registry) ObserveDecision(action, reason string) {
	r.mu.Lock()
	if r.decisions == nil {
		r.decisions = make(map[string]uint64)
	}
	r.decisions[action+"|"+reason]++
	r.mu.Unlock()
}

func (r *Registry) SetWorkers(queue, active int) {
	r.mu.Lock()
	r.queue = queue
	r.active = active
	r.mu.Unlock()
}

func (r *Registry) SetResources(reservations int, orphaned uint64, workerSeconds, orphanedWorkerSeconds float64) {
	r.mu.Lock()
	r.reservations = reservations
	r.orphaned = orphaned
	r.workerSeconds = workerSeconds
	r.orphanedWorkerSeconds = orphanedWorkerSeconds
	r.mu.Unlock()
}

func (r *Registry) SetLedger(depth int, dropped, droppedCritical, writeFailures uint64) {
	r.mu.Lock()
	r.ledgerBufferDepth = depth
	r.ledgerDropped = dropped
	r.ledgerDroppedCritical = droppedCritical
	r.ledgerWriteFailures = writeFailures
	r.mu.Unlock()
}

func (r *Registry) SetReserve(used, capacity int) {
	r.mu.Lock()
	r.reserveUsed = used
	r.reserveCapacity = capacity
	r.mu.Unlock()
}

func (r *Registry) Snapshot() Snapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	decisions := make(map[string]uint64, len(r.decisions))
	for key, value := range r.decisions {
		decisions[key] = value
	}
	return Snapshot{
		Accepted: r.accepted, Rejected: r.rejected, Completed: r.completed,
		Queue: r.queue, Active: r.active, TotalUs: r.totalUs,
		Reservations: r.reservations, Orphaned: r.orphaned,
		WorkerSeconds: r.workerSeconds, OrphanedWorkerSeconds: r.orphanedWorkerSeconds,
		LedgerBufferDepth: r.ledgerBufferDepth, LedgerDropped: r.ledgerDropped,
		LedgerDroppedCritical: r.ledgerDroppedCritical, LedgerWriteFailures: r.ledgerWriteFailures,
		LatencyCount: r.latencyCount, LatencySumSeconds: r.latencySumSeconds,
		LatencyBuckets: r.latencyBuckets, Decisions: decisions,
		ReserveUsed: r.reserveUsed, ReserveCapacity: r.reserveCapacity,
	}
}

func (r *Registry) Handler(w http.ResponseWriter, _ *http.Request) {
	s := r.Snapshot()
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	fmt.Fprintf(w, "# TYPE rescue_requests_accepted_total counter\nrescue_requests_accepted_total %d\n", s.Accepted)
	fmt.Fprintf(w, "# TYPE rescue_requests_rejected_total counter\nrescue_requests_rejected_total %d\n", s.Rejected)
	fmt.Fprintf(w, "# TYPE rescue_requests_completed_total counter\nrescue_requests_completed_total %d\n", s.Completed)
	fmt.Fprintf(w, "# TYPE rescue_request_duration_us_total counter\nrescue_request_duration_us_total %d\n", s.TotalUs)
	fmt.Fprintf(w, "# TYPE rescue_queue_length gauge\nrescue_queue_length %d\n", s.Queue)
	fmt.Fprintf(w, "# TYPE rescue_active_workers gauge\nrescue_active_workers %d\n", s.Active)
	fmt.Fprintf(w, "# TYPE rescue_resource_reservations gauge\nrescue_resource_reservations %d\n", s.Reservations)
	fmt.Fprintf(w, "# TYPE rescue_orphaned_tasks_total counter\nrescue_orphaned_tasks_total %d\n", s.Orphaned)
	fmt.Fprintf(w, "# TYPE rescue_worker_seconds_total counter\nrescue_worker_seconds_total %.6f\n", s.WorkerSeconds)
	fmt.Fprintf(w, "# TYPE rescue_orphaned_worker_seconds_total counter\nrescue_orphaned_worker_seconds_total %.6f\n", s.OrphanedWorkerSeconds)
	fmt.Fprintf(w, "# TYPE rescue_ledger_buffer_depth gauge\nrescue_ledger_buffer_depth %d\n", s.LedgerBufferDepth)
	fmt.Fprintf(w, "# TYPE rescue_ledger_dropped_total counter\nrescue_ledger_dropped_total %d\n", s.LedgerDropped)
	fmt.Fprintf(w, "# TYPE rescue_ledger_dropped_critical_total counter\nrescue_ledger_dropped_critical_total %d\n", s.LedgerDroppedCritical)
	fmt.Fprintf(w, "# TYPE rescue_ledger_write_failures_total counter\nrescue_ledger_write_failures_total %d\n", s.LedgerWriteFailures)
	fmt.Fprintf(w, "# TYPE rescue_reserve_in_use gauge\nrescue_reserve_in_use %d\n", s.ReserveUsed)
	fmt.Fprintf(w, "# TYPE rescue_reserve_capacity gauge\nrescue_reserve_capacity %d\n", s.ReserveCapacity)
	fmt.Fprintln(w, "# TYPE rescue_request_latency_seconds histogram")
	for i, bound := range latencyBoundsSeconds {
		fmt.Fprintf(w, "rescue_request_latency_seconds_bucket{le=\"%g\"} %d\n", bound, s.LatencyBuckets[i])
	}
	fmt.Fprintf(w, "rescue_request_latency_seconds_bucket{le=\"+Inf\"} %d\n", s.LatencyCount)
	fmt.Fprintf(w, "rescue_request_latency_seconds_sum %g\nrescue_request_latency_seconds_count %d\n", s.LatencySumSeconds, s.LatencyCount)
	for key, value := range s.Decisions {
		action, reason, found := splitDecision(key)
		if found {
			fmt.Fprintf(w, "rescue_decisions_total{decision=\"%s\",reason=\"%s\"} %d\n", action, reason, value)
		}
	}
}

func splitDecision(key string) (string, string, bool) {
	for i := 0; i < len(key); i++ {
		if key[i] == '|' {
			return key[:i], key[i+1:], true
		}
	}
	return "", "", false
}
