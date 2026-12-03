package ledger

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type testSink struct {
	mu      sync.Mutex
	entered chan struct{}
	release chan struct{}
	events  []Event
	err     error
}

func (s *testSink) Write(ctx context.Context, event Event) error {
	if s.entered != nil {
		select {
		case s.entered <- struct{}{}:
		default:
		}
		select {
		case <-s.release:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	s.mu.Lock()
	s.events = append(s.events, event)
	s.mu.Unlock()
	return s.err
}

func (s *testSink) Close() error { return nil }

func TestFullBufferDropsNoncriticalAndPreservesCritical(t *testing.T) {
	sink := &testSink{entered: make(chan struct{}, 1), release: make(chan struct{})}
	writer := NewWriter(2, sink, time.Second)
	if err := writer.Enqueue(Event{Type: "busy"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-sink.entered:
	case <-time.After(time.Second):
		t.Fatal("sink did not start")
	}
	_ = writer.Enqueue(Event{Type: "noncritical-1"})
	_ = writer.Enqueue(Event{Type: "noncritical-2"})
	_ = writer.Enqueue(Event{Type: "decision", Critical: true})
	stats := writer.Stats()
	if stats.Depth != 2 || stats.Dropped != 1 || stats.DroppedCritical != 0 {
		t.Fatalf("unexpected queue stats: %+v", stats)
	}
	close(sink.release)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := writer.Close(ctx); err != nil {
		t.Fatal(err)
	}
	sink.mu.Lock()
	defer sink.mu.Unlock()
	foundCritical := false
	for _, event := range sink.events {
		if event.Type == "decision" {
			foundCritical = true
		}
	}
	if !foundCritical {
		t.Fatal("critical decision event was discarded")
	}
}

func TestFullCriticalBufferCountsCriticalDrop(t *testing.T) {
	sink := &testSink{entered: make(chan struct{}, 1), release: make(chan struct{})}
	writer := NewWriter(1, sink, time.Second)
	_ = writer.Enqueue(Event{Type: "busy"})
	<-sink.entered
	_ = writer.Enqueue(Event{Type: "critical-1", Critical: true})
	_ = writer.Enqueue(Event{Type: "critical-2", Critical: true})
	stats := writer.Stats()
	if stats.DroppedCritical != 1 || stats.Dropped != 1 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
	close(sink.release)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := writer.Close(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestSinkFailuresAreCounted(t *testing.T) {
	sink := &testSink{err: errors.New("db unavailable")}
	writer := NewWriter(2, sink, time.Second)
	_ = writer.Enqueue(Event{Type: "decision", Critical: true})
	deadline := time.Now().Add(time.Second)
	for writer.Stats().WriteFailures == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if writer.Stats().WriteFailures != 1 {
		t.Fatalf("write failures = %d", writer.Stats().WriteFailures)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := writer.Close(ctx); err != nil {
		t.Fatal(err)
	}
}
