package scheduler

import (
	"context"
	"fmt"
	"sync"
)

type Job struct {
	RequestID string
	Ctx       context.Context
	Work      func(context.Context) error
	Result    chan error
	OnStart   func()
	OnFinish  func(error)
}

type FIFO struct {
	queue             []*Job
	reserveQueue      []*Job
	isolationQueue    []*Job
	queueCapacity     int
	reserveCapacity   int
	isolationCapacity int
	workerCount       int
	active            int
	mu                sync.Mutex
	wg                sync.WaitGroup
	stop              chan struct{}
	wake              chan struct{}
	stopOnce          sync.Once
}

func NewFIFO(queueSize, workerCount int) *FIFO {
	fifo, _ := NewPriorityFIFO(queueSize, workerCount, 0, 0)
	return fifo
}

func NewPriorityFIFO(queueSize, workerCount, reserveSlots, isolationSlots int) (*FIFO, error) {
	if queueSize < 1 {
		queueSize = 1
	}
	if workerCount < 1 {
		workerCount = 1
	}
	if reserveSlots < 0 || isolationSlots < 0 || reserveSlots+isolationSlots >= queueSize {
		return nil, fmt.Errorf("reserve and isolation slots must be non-negative and leave a normal queue slot")
	}

	f := &FIFO{
		queueCapacity:     queueSize - reserveSlots - isolationSlots,
		reserveCapacity:   reserveSlots,
		isolationCapacity: isolationSlots,
		workerCount:       workerCount,
		stop:              make(chan struct{}),
		wake:              make(chan struct{}, 1),
	}

	f.wg.Add(workerCount)
	for i := 0; i < workerCount; i++ {
		go f.worker()
	}
	return f, nil
}

func (f *FIFO) worker() {
	defer f.wg.Done()
	for {
		job, ok := f.nextJob()
		if !ok {
			return
		}

		f.mu.Lock()
		f.active++
		f.mu.Unlock()

		var err error
		if job.OnStart != nil {
			job.OnStart()
		}
		if job.Ctx.Err() != nil {
			err = job.Ctx.Err()
		} else {
			err = job.Work(job.Ctx)
		}
		if job.OnFinish != nil {
			job.OnFinish(err)
		}

		f.mu.Lock()
		f.active--
		f.mu.Unlock()

		if job.Result != nil {
			select {
			case job.Result <- err:
			default:
			}
		}
	}
}

func (f *FIFO) nextJob() (*Job, bool) {
	for {
		f.mu.Lock()
		if len(f.reserveQueue) > 0 {
			job := popJob(&f.reserveQueue)
			f.mu.Unlock()
			return job, true
		}
		if len(f.queue) > 0 {
			job := popJob(&f.queue)
			f.mu.Unlock()
			return job, true
		}
		if len(f.isolationQueue) > 0 {
			job := popJob(&f.isolationQueue)
			f.mu.Unlock()
			return job, true
		}
		f.mu.Unlock()
		select {
		case <-f.stop:
			return nil, false
		case <-f.wake:
		}
	}
}

func (f *FIFO) Enqueue(job *Job) bool {
	return f.enqueue(&f.queue, f.queueCapacity, job)
}

func (f *FIFO) EnqueueReserve(job *Job) bool {
	return f.enqueue(&f.reserveQueue, f.reserveCapacity, job)
}

func (f *FIFO) EnqueueIsolation(job *Job) bool {
	return f.enqueue(&f.isolationQueue, f.isolationCapacity, job)
}

func (f *FIFO) enqueue(queue *[]*Job, capacity int, job *Job) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	select {
	case <-f.stop:
		return false
	default:
	}
	if len(*queue) >= capacity {
		return false
	}
	*queue = append(*queue, job)
	select {
	case f.wake <- struct{}{}:
	default:
	}
	return true
}

func (f *FIFO) QueueLength() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.queue) + len(f.reserveQueue) + len(f.isolationQueue)
}

func (f *FIFO) ActiveWorkers() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.active
}

func (f *FIFO) Stop() {
	f.stopOnce.Do(func() {
		close(f.stop)
		f.wg.Wait()
	})
}

func popJob(queue *[]*Job) *Job {
	job := (*queue)[0]
	(*queue)[0] = nil
	*queue = (*queue)[1:]
	return job
}
