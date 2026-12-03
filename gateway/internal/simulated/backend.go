package simulated

import (
	"context"
	"runtime"
	"time"
)

func Work(ctx context.Context, method string, costMillis int) error {
	if costMillis < 1 {
		costMillis = 1
	}
	if costMillis > 10000 {
		costMillis = 10000
	}

	deadline := time.Now().Add(time.Duration(costMillis) * time.Millisecond)
	cpuChunk := 2 * time.Millisecond
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		end := time.Now().Add(cpuChunk)
		for time.Now().Before(end) {
			runtime.Gosched()
			_ = method
		}
	}
	return nil
}
