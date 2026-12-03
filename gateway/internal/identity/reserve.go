package identity

import "sync"

type Reserve struct {
	mu         sync.Mutex
	capacity   int
	inUse      int
	perGroup   map[string]int
	groupLimit int
}

func NewReserve(capacity, groupLimit int) *Reserve {
	if capacity < 0 {
		capacity = 0
	}
	if groupLimit < 0 {
		groupLimit = 0
	}
	return &Reserve{capacity: capacity, perGroup: make(map[string]int), groupLimit: groupLimit}
}

func (r *Reserve) Available() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.inUse < r.capacity
}

func (r *Reserve) TryAcquire(group string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.inUse >= r.capacity {
		return false
	}
	if r.perGroup[group] >= r.groupLimit {
		return false
	}
	r.inUse++
	r.perGroup[group]++
	return true
}

func (r *Reserve) Release(group string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.inUse > 0 {
		r.inUse--
	}
	if r.perGroup[group] > 0 {
		r.perGroup[group]--
	}
}

func (r *Reserve) Usage() (inUse, capacity int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.inUse, r.capacity
}
