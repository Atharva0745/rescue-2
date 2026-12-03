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
	ReasonGroupLimit    = "GROUP_LIMIT"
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
	case in.HardLimit == ReasonSourceLimit || in.HardLimit == ReasonGroupLimit:
		decision.Action = DecisionDefer
		decision.Reason = in.HardLimit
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
	Expired   func() bool
	Promote   func() bool
	OnExpire  func()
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
	return q.PushItem(DeferredItem{RequestID: requestID})
}

func (q *DeferralQueue) PushItem(item DeferredItem) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.items) >= q.max {
		return false
	}
	if item.ExpiresAt.IsZero() {
		item.ExpiresAt = time.Now().Add(q.ttl)
	}
	q.items = append(q.items, item)
	return true
}

func (q *DeferralQueue) Process() (promoted, expired int) {
	q.mu.Lock()
	now := time.Now()
	remaining := q.items[:0]
	var expiredItems []DeferredItem
	for _, item := range q.items {
		if !item.ExpiresAt.After(now) || item.Expired != nil && item.Expired() {
			expiredItems = append(expiredItems, item)
			continue
		}
		if item.Promote != nil && item.Promote() {
			promoted++
			continue
		}
		remaining = append(remaining, item)
	}
	q.items = remaining
	q.mu.Unlock()

	for _, item := range expiredItems {
		if item.OnExpire != nil {
			item.OnExpire()
		}
		expired++
	}
	return promoted, expired
}

func (q *DeferralQueue) Len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.items)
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
