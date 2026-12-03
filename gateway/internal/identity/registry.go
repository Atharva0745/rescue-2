package identity

import (
	"sync"
	"time"
)

type Config struct {
	MaxFirstContactsPerGroup int
	Window                   time.Duration
}

type record struct {
	times []time.Time
}

type Registry struct {
	mu     sync.Mutex
	cfg    Config
	known  map[string]bool
	groups map[string]*record
}

func NewRegistry(cfg Config) *Registry {
	return &Registry{
		cfg:    cfg,
		known:  make(map[string]bool),
		groups: make(map[string]*record),
	}
}

func (r *Registry) Observe(token, group string) (firstContact bool, allowed bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.known[token] {
		return false, true
	}

	now := time.Now()
	rec := r.groups[group]
	if rec == nil {
		rec = &record{}
		r.groups[group] = rec
	}
	cutoff := now.Add(-r.cfg.Window)
	index := 0
	for index < len(rec.times) && rec.times[index].Before(cutoff) {
		index++
	}
	rec.times = append(rec.times[:0], rec.times[index:]...)
	if len(rec.times) >= r.cfg.MaxFirstContactsPerGroup {
		return true, false
	}

	rec.times = append(rec.times, now)
	r.known[token] = true
	return true, true
}

func (r *Registry) IsKnown(token string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.known[token]
}
