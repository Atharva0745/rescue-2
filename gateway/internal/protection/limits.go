package protection

import (
	"sync"
	"time"
)

const (
	ReasonOk               = "OK"
	ReasonGlobalLimit      = "GLOBAL_LIMIT"
	ReasonQueueFull        = "QUEUE_FULL"
	ReasonSourceLimit      = "SOURCE_LIMIT"
	ReasonGroupLimit       = "GROUP_LIMIT"
	ReasonDuplicate        = "DUPLICATE"
	ReasonDuplicatePending = "DUPLICATE_PENDING"
)

type Config struct {
	Enabled                 bool
	MaxInflight             int
	MaxRatePerSource        int
	MaxConcurrencyPerSource int
	MaxRatePerGroup         int
	MaxConcurrencyPerGroup  int
	Window                  time.Duration
}

type windowRecord struct {
	times       []time.Time
	concurrency int
}

func (w *windowRecord) prune(now time.Time, window time.Duration) {
	cutoff := now.Add(-window)
	index := 0
	for index < len(w.times) && w.times[index].Before(cutoff) {
		index++
	}
	w.times = append(w.times[:0], w.times[index:]...)
}

type Limits struct {
	mu       sync.Mutex
	cfg      Config
	inflight int
	sources  map[string]*windowRecord
	groups   map[string]*windowRecord
}

func NewLimits(cfg Config) *Limits {
	return &Limits{cfg: cfg, sources: make(map[string]*windowRecord), groups: make(map[string]*windowRecord)}
}

func (l *Limits) Admit(source, group string) (string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.inflight >= l.cfg.MaxInflight {
		return ReasonGlobalLimit, false
	}
	if !l.cfg.Enabled {
		l.inflight++
		return ReasonOk, true
	}

	now := time.Now()
	sourceRecord := l.sources[source]
	if sourceRecord == nil {
		sourceRecord = &windowRecord{}
		l.sources[source] = sourceRecord
	}
	sourceRecord.prune(now, l.cfg.Window)
	if len(sourceRecord.times) >= l.cfg.MaxRatePerSource || sourceRecord.concurrency >= l.cfg.MaxConcurrencyPerSource {
		return ReasonSourceLimit, false
	}

	groupRecord := l.groups[group]
	if groupRecord == nil {
		groupRecord = &windowRecord{}
		l.groups[group] = groupRecord
	}
	groupRecord.prune(now, l.cfg.Window)
	if len(groupRecord.times) >= l.cfg.MaxRatePerGroup || groupRecord.concurrency >= l.cfg.MaxConcurrencyPerGroup {
		return ReasonGroupLimit, false
	}

	l.inflight++
	sourceRecord.times = append(sourceRecord.times, now)
	sourceRecord.concurrency++
	groupRecord.times = append(groupRecord.times, now)
	groupRecord.concurrency++
	return ReasonOk, true
}

func (l *Limits) Release(source, group string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.inflight > 0 {
		l.inflight--
	}
	if record := l.sources[source]; record != nil && record.concurrency > 0 {
		record.concurrency--
	}
	if record := l.groups[group]; record != nil && record.concurrency > 0 {
		record.concurrency--
	}
}

func (l *Limits) Inflight() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.inflight
}
