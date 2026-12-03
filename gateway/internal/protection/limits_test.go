package protection

import (
	"testing"
	"time"
)

func TestGlobalLimitBoundary(t *testing.T) {
	l := NewLimits(Config{Enabled: true, MaxInflight: 1, MaxRatePerSource: 100, MaxConcurrencyPerSource: 100, MaxRatePerGroup: 100, MaxConcurrencyPerGroup: 100, Window: time.Minute})
	if reason, ok := l.Admit("a", "g"); !ok || reason != ReasonOk {
		t.Fatalf("first admit = %q, %v", reason, ok)
	}
	if reason, ok := l.Admit("b", "h"); ok || reason != ReasonGlobalLimit {
		t.Fatalf("second admit = %q, %v", reason, ok)
	}
	l.Release("a", "g")
	if _, ok := l.Admit("b", "h"); !ok {
		t.Fatal("capacity not released")
	}
}

func TestSourceAndGroupLimits(t *testing.T) {
	l := NewLimits(Config{Enabled: true, MaxInflight: 100, MaxRatePerSource: 1, MaxConcurrencyPerSource: 100, MaxRatePerGroup: 100, MaxConcurrencyPerGroup: 100, Window: time.Minute})
	if _, ok := l.Admit("a", "g"); !ok {
		t.Fatal("first source request rejected")
	}
	if reason, ok := l.Admit("a", "g"); ok || reason != ReasonSourceLimit {
		t.Fatalf("source result = %q, %v", reason, ok)
	}
	l.Release("a", "g")

	l = NewLimits(Config{Enabled: true, MaxInflight: 100, MaxRatePerSource: 100, MaxConcurrencyPerSource: 100, MaxRatePerGroup: 1, MaxConcurrencyPerGroup: 100, Window: time.Minute})
	if _, ok := l.Admit("a", "g"); !ok {
		t.Fatal("first group request rejected")
	}
	if reason, ok := l.Admit("b", "g"); ok || reason != ReasonGroupLimit {
		t.Fatalf("group result = %q, %v", reason, ok)
	}
}

func TestSlidingWindowExpiry(t *testing.T) {
	l := NewLimits(Config{Enabled: true, MaxInflight: 100, MaxRatePerSource: 1, MaxConcurrencyPerSource: 100, MaxRatePerGroup: 100, MaxConcurrencyPerGroup: 100, Window: 5 * time.Millisecond})
	if _, ok := l.Admit("a", "g"); !ok {
		t.Fatal("first request rejected")
	}
	l.Release("a", "g")
	time.Sleep(10 * time.Millisecond)
	if _, ok := l.Admit("a", "g"); !ok {
		t.Fatal("request remained rate-limited after sliding-window expiry")
	}
}
