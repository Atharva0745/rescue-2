package admission

import (
	"sync"
	"time"
)

const (
	PolicyVersion   = "v1-deterministic"
	DecisionAdmit   = "admit"
	DecisionDefer   = "defer"
	DecisionIsolate = "isolate"
	DecisionReject  = "reject"

	ReasonOk            = "OK"
	ReasonReserve       = "FIRST_CONTACT_RESERVE"
	ReasonGlobalLimit   = "GLOBAL_LIMIT"
	ReasonSourceLimit   = "SOURCE_LIMIT"
	ReasonQueueFull     = "QUEUE_FULL"
	ReasonIdentityLimit = "IDENTITY_LIMIT"
	ReasonCostPressure  = "COST_PRESSURE"
)

type Inputs struct {
	HardLimit        string
	Emergency        bool
	FirstContact     bool
	ReserveAvailable bool
	Pressure         float64
	CostMillis       int
	QueueFull        bool
}

type Decision struct {
	Action        string `json:"action"`
	Reason        string `json:"reason"`
	PolicyVersion string `json:"policy_version"`
	Inputs        Inputs `json:"inputs"`
}

func Decide(in Inputs) Decision {
	decision := Decision{PolicyVersion: PolicyVersion, Inputs: in}
	switch {
	case in.HardLimit != "" && in.HardLimit != ReasonOk:
		decision.Action = DecisionReject
		decision.Reason = in.HardLimit
	case in.FirstContact && in.Emergency && in.ReserveAvailable:
		decision.Action = DecisionAdmit
		decision.Reason = ReasonReserve
	case in.FirstContact && in.Emergency:
		decision.Action = DecisionDefer
		decision.Reason = "RESERVE_PRESSURE"
	case in.HardLimit == ReasonQueueFull || in.QueueFull:
		decision.Action = DecisionReject
		decision.Reason = ReasonQueueFull
	case in.HardLimit == ReasonSourceLimit:
		decision.Action = DecisionDefer
		decision.Reason = ReasonSourceLimit
	case in.Pressure >= 0.75 && in.CostMillis >= 100:
		decision.Action = DecisionIsolate
		decision.Reason = ReasonCostPressure
	default:
		decision.Action = DecisionAdmit
		decision.Reason = ReasonOk
	}
	return decision
}

type DeferredItem struct {
	RequestID string
	ExpiresAt time.Time
}

type DeferralQueue struct {
	mu    sync.Mutex
	items []DeferredItem
	max   int
	ttl   time.Duration
}

func NewDeferralQueue(max int, ttl time.Duration) *DeferralQueue {
	return &DeferralQueue{max: max, ttl: ttl}
}

func (q *DeferralQueue) Push(requestID string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	now := time.Now()
	q.prune(now)
	if len(q.items) >= q.max {
		return false
	}
	q.items = append(q.items, DeferredItem{RequestID: requestID, ExpiresAt: now.Add(q.ttl)})
	return true
}

func (q *DeferralQueue) PopExpired(requestID string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	now := time.Now()
	q.prune(now)
	for i, item := range q.items {
		if item.RequestID == requestID {
			q.items = append(q.items[:i], q.items[i+1:]...)
			return true
		}
	}
	return false
}

func (q *DeferralQueue) Len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.prune(time.Now())
	return len(q.items)
}

func (q *DeferralQueue) prune(now time.Time) {
	out := q.items[:0]
	for _, item := range q.items {
		if item.ExpiresAt.After(now) {
			out = append(out, item)
		}
	}
	q.items = out
}

type IsolationPool struct {
	mu       sync.Mutex
	used     int
	capacity int
}

func NewIsolationPool(capacity int) *IsolationPool {
	return &IsolationPool{capacity: capacity}
}

func (p *IsolationPool) TryAcquire() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.used >= p.capacity {
		return false
	}
	p.used++
	return true
}

func (p *IsolationPool) Release() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.used > 0 {
		p.used--
	}
}
