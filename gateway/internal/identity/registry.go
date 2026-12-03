package identity

import (
	"crypto/rand"
	"encoding/base64"
	"sync"
	"time"
)

type Config struct {
	MaxIssuancesPerGroup int
	Window               time.Duration
}

type record struct {
	times []time.Time
}

type Registry struct {
	mu     sync.Mutex
	cfg    Config
	issued map[string]string
	used   map[string]bool
	groups map[string]*record
}

func NewRegistry(cfg Config) *Registry {
	return &Registry{
		cfg:    cfg,
		issued: make(map[string]string),
		used:   make(map[string]bool),
		groups: make(map[string]*record),
	}
}

func (r *Registry) Issue(group string) (string, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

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
	if len(rec.times) >= r.cfg.MaxIssuancesPerGroup {
		return "", false, nil
	}

	randomBytes := make([]byte, 32)
	if _, err := rand.Read(randomBytes); err != nil {
		return "", false, err
	}
	token := base64.RawURLEncoding.EncodeToString(randomBytes)
	r.issued[token] = group
	rec.times = append(rec.times, now)
	return token, true, nil
}

func (r *Registry) Observe(token, group string) (firstContact bool, allowed bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	issuedGroup, exists := r.issued[token]
	if !exists || issuedGroup != group {
		return false, false
	}
	if r.used[token] {
		return false, true
	}
	r.used[token] = true
	return true, true
}

func (r *Registry) IsKnown(token string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, exists := r.issued[token]
	return exists
}
