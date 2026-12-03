package scheduler

import (
	"context"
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
	queue       chan *Job
	workerCount int
	active      int
	mu          sync.Mutex
	wg          sync.WaitGroup
	stop        chan struct{}
	stopOnce    sync.Once
}

func NewFIFO(queueSize, workerCount int) *FIFO {
	if queueSize < 1 {
		queueSize = 1
	}
	if workerCount < 1 {
		workerCount = 1
	}

	f := &FIFO{
		queue:       make(chan *Job, queueSize),
		workerCount: workerCount,
		stop:        make(chan struct{}),
	}

	f.wg.Add(workerCount)
	for i := 0; i < workerCount; i++ {
		go f.worker()
	}
	return f
}

func (f *FIFO) worker() {
	defer f.wg.Done()
	for {
		select {
		case <-f.stop:
			return
		case job := <-f.queue:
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
}

func (f *FIFO) Enqueue(job *Job) bool {
	select {
	case <-f.stop:
		return false
	default:
	}

	select {
	case f.queue <- job:
		return true
	default:
		return false
	}
}

func (f *FIFO) QueueLength() int {
	return len(f.queue)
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
