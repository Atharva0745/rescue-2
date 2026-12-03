package scheduler

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestFIFOPreservesEnqueueOrder(t *testing.T) {
	fifo := NewFIFO(10, 1)
	defer fifo.Stop()

	var mu sync.Mutex
	var order []string
	results := make(chan error, 3)

	for _, id := range []string{"one", "two", "three"} {
		id := id
		if !fifo.Enqueue(&Job{
			RequestID: id,
			Ctx:       context.Background(),
			Result:    results,
			Work: func(context.Context) error {
				mu.Lock()
				order = append(order, id)
				mu.Unlock()
				time.Sleep(5 * time.Millisecond)
				return nil
			},
		}) {
			t.Fatal("job rejected")
		}
	}

	for i := 0; i < 3; i++ {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}

	mu.Lock()
	defer mu.Unlock()
	got := append([]string(nil), order...)
	want := []string{"one", "two", "three"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestQueueHasBound(t *testing.T) {
	fifo := NewFIFO(1, 1)
	defer fifo.Stop()

	blocked := make(chan struct{})
	release := make(chan struct{})
	first := &Job{
		Ctx: context.Background(),
		Work: func(context.Context) error {
			close(blocked)
			<-release
			return nil
		},
		Result: make(chan error, 1),
	}
	if !fifo.Enqueue(first) {
		t.Fatal("first job rejected")
	}
	<-blocked

	second := &Job{Ctx: context.Background(), Work: func(context.Context) error { return nil }, Result: make(chan error, 1)}
	if !fifo.Enqueue(second) {
		t.Fatal("second job rejected while queue capacity should be available")
	}
	if fifo.Enqueue(&Job{Ctx: context.Background(), Work: func(context.Context) error { return nil }}) {
		close(release)
		t.Fatal("third job accepted beyond queue bound")
	}
	close(release)
}

func TestWorkersReleaseAfterCompletion(t *testing.T) {
	fifo := NewFIFO(4, 2)
	defer fifo.Stop()

	for i := 0; i < 4; i++ {
		result := make(chan error, 1)
		if !fifo.Enqueue(&Job{
			Ctx: context.Background(),
			Work: func(context.Context) error {
				time.Sleep(10 * time.Millisecond)
				return nil
			},
			Result: result,
		}) {
			t.Fatal("job rejected")
		}
		<-result
	}

	if got := fifo.ActiveWorkers(); got != 0 {
		t.Fatalf("active workers = %d, want 0", got)
	}
}

func TestPriorityLanesShareWorkersAndReservePriority(t *testing.T) {
	fifo, err := NewPriorityFIFO(3, 1, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer fifo.Stop()

	started := make(chan struct{})
	release := make(chan struct{})
	if !fifo.Enqueue(&Job{
		Ctx: context.Background(),
		Work: func(context.Context) error {
			close(started)
			<-release
			return nil
		},
		Result: make(chan error, 1),
	}) {
		t.Fatal("could not start blocking job")
	}
	<-started

	var mu sync.Mutex
	var order []string
	results := make(chan error, 3)
	makeJob := func(id string) *Job {
		return &Job{
			RequestID: id,
			Ctx:       context.Background(),
			Result:    results,
			Work: func(context.Context) error {
				mu.Lock()
				order = append(order, id)
				mu.Unlock()
				return nil
			},
		}
	}
	if !fifo.Enqueue(makeJob("normal")) || !fifo.EnqueueIsolation(makeJob("isolation")) || !fifo.EnqueueReserve(makeJob("reserve")) {
		t.Fatal("a configured lane rejected its slot")
	}
	close(release)
	for i := 0; i < 3; i++ {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}

	mu.Lock()
	defer mu.Unlock()
	if len(order) != 3 || order[0] != "reserve" || order[1] != "normal" || order[2] != "isolation" {
		t.Fatalf("execution order = %v", order)
	}
}

func TestPriorityQueueSlotsAreBounded(t *testing.T) {
	fifo, err := NewPriorityFIFO(3, 1, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer fifo.Stop()

	started := make(chan struct{})
	release := make(chan struct{})
	fifo.Enqueue(&Job{
		Ctx: context.Background(),
		Work: func(context.Context) error {
			close(started)
			<-release
			return nil
		},
	})
	<-started
	job := &Job{Ctx: context.Background(), Work: func(context.Context) error { return nil }}
	if !fifo.Enqueue(job) || !fifo.EnqueueReserve(job) || !fifo.EnqueueIsolation(job) {
		t.Fatal("configured queue lanes rejected available capacity")
	}
	if fifo.QueueLength() != 3 || fifo.Enqueue(job) {
		close(release)
		t.Fatalf("queue length = %d, expected a strict bound of 3", fifo.QueueLength())
	}
	close(release)
}
