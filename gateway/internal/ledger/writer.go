package ledger

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"
)

var ErrClosed = errors.New("ledger writer is closed")

type Sink interface {
	Write(context.Context, Event) error
	Close() error
}

type Writer struct {
	mu           sync.Mutex
	queue        []Event
	capacity     int
	sink         Sink
	wake         chan struct{}
	stop         chan struct{}
	done         chan struct{}
	closed       bool
	stats        Stats
	writeTimeout time.Duration
	closeOnce    sync.Once
	errorLogged  bool
	closeErr     error
}

func NewWriter(capacity int, sink Sink, writeTimeout time.Duration) *Writer {
	if capacity < 1 {
		capacity = 1
	}
	if writeTimeout <= 0 {
		writeTimeout = 2 * time.Second
	}
	w := &Writer{
		queue:        make([]Event, 0, capacity),
		capacity:     capacity,
		sink:         sink,
		wake:         make(chan struct{}, 1),
		stop:         make(chan struct{}),
		done:         make(chan struct{}),
		writeTimeout: writeTimeout,
	}
	go w.run()
	return w
}

func (w *Writer) Enqueue(event Event) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return ErrClosed
	}
	if len(w.queue) == w.capacity {
		if !event.Critical {
			w.stats.Dropped++
			return nil
		}
		evicted := -1
		for i := range w.queue {
			if !w.queue[i].Critical {
				evicted = i
				break
			}
		}
		if evicted < 0 {
			w.stats.Dropped++
			w.stats.DroppedCritical++
			return nil
		}
		copy(w.queue[evicted:], w.queue[evicted+1:])
		w.queue = w.queue[:len(w.queue)-1]
		w.stats.Dropped++
	}
	w.queue = append(w.queue, event)
	select {
	case w.wake <- struct{}{}:
	default:
	}
	return nil
}

func (w *Writer) Stats() Stats {
	w.mu.Lock()
	defer w.mu.Unlock()
	result := w.stats
	result.Depth = len(w.queue)
	return result
}

func (w *Writer) Close(ctx context.Context) error {
	w.closeOnce.Do(func() {
		w.mu.Lock()
		w.closed = true
		w.mu.Unlock()
		close(w.stop)
		select {
		case w.wake <- struct{}{}:
		default:
		}
	})
	select {
	case <-w.done:
		return w.closeErr
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (w *Writer) run() {
	defer close(w.done)
	for {
		event, ok := w.pop()
		if ok {
			ctx, cancel := context.WithTimeout(context.Background(), w.writeTimeout)
			if err := w.sink.Write(ctx, event); err != nil {
				w.mu.Lock()
				w.stats.WriteFailures++
				logFailure := !w.errorLogged
				w.errorLogged = true
				w.mu.Unlock()
				if logFailure {
					log.Printf("ledger write failed; admission continues and failures are counted: %v", err)
				}
			}
			cancel()
			continue
		}
		select {
		case <-w.wake:
		case <-w.stop:
			w.mu.Lock()
			pending := len(w.queue) > 0
			w.mu.Unlock()
			if !pending {
				w.closeErr = w.sink.Close()
				if w.closeErr != nil {
					log.Printf("ledger sink close failed: %v", w.closeErr)
				}
				return
			}
		}
	}
}

func (w *Writer) pop() (Event, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.queue) == 0 {
		return Event{}, false
	}
	event := w.queue[0]
	copy(w.queue, w.queue[1:])
	w.queue = w.queue[:len(w.queue)-1]
	return event, true
}
