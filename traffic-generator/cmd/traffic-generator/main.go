package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"rescue-ea/traffic-generator/internal/config"
	"rescue-ea/traffic-generator/internal/safety"
	"rescue-ea/traffic-generator/internal/workload"
)

const maxInFlightRequests = 64

func main() {
	configPath := flag.String("config", "", "scenario JSON path")
	logPath := flag.String("log", "experiments/results/traffic.jsonl", "ground-truth log")
	runID := flag.String("run-id", "", "override scenario run ID")
	rateOverride := flag.Int("rate", 0, "override scenario request rate within configured safety cap")
	durationOverride := flag.Int("duration-seconds", 0, "override scenario duration within configured safety cap")
	cpuAbortPercent := flag.Float64("cpu-abort-percent", 85, "auto-abort if host CPU exceeds this percentage")
	ramAbortPercent := flag.Float64("ram-abort-percent", 80, "auto-abort if host RAM exceeds this percentage")
	abortOnSwapGrowth := flag.Bool("abort-on-swap-growth", true, "auto-abort if swap usage grows")
	flag.Parse()
	if *configPath == "" {
		log.Fatal("-config is required")
	}
	if *cpuAbortPercent < 0 || *cpuAbortPercent > 100 || *ramAbortPercent < 0 || *ramAbortPercent > 100 {
		log.Fatal("CPU and RAM abort thresholds must be in [0, 100]")
	}

	c, err := config.Load(*configPath)
	if err != nil {
		log.Fatal(err)
	}
	if *runID != "" {
		c.RunID = *runID
	}
	if *rateOverride > 0 {
		c.Rate = *rateOverride
	}
	if *durationOverride > 0 {
		c.DurationSeconds = *durationOverride
	}
	if err := c.Validate(); err != nil {
		log.Fatal(err)
	}

	signalCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	runCtx, cancelRun := context.WithCancel(context.Background())
	defer cancelRun()

	generator := workload.New(c)
	start := time.Now()
	interval := time.Second / time.Duration(c.Rate)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	safetyTicker := time.NewTicker(time.Second)
	defer safetyTicker.Stop()
	durationTimer := time.NewTimer(time.Duration(c.DurationSeconds) * time.Second)
	defer durationTimer.Stop()

	initialStatus, previousIdle, previousTotal, err := safety.ReadHostStatus(0, 0)
	if err != nil {
		log.Fatalf("initial host safety check failed: %v", err)
	}
	previousSwap := initialStatus.SwapUsedKB
	if err := safety.CheckWithThresholds(initialStatus, previousSwap, *cpuAbortPercent, *ramAbortPercent, *abortOnSwapGrowth); err != nil {
		log.Fatalf("auto-abort: %v", err)
	}
	lastSent := time.Time{}
	client := &http.Client{Timeout: time.Duration(c.RequestTimeoutS) * time.Second}
	inFlight := make(chan struct{}, maxInFlightRequests)
	var requests sync.WaitGroup
	var logMu sync.Mutex
	var abortReason error

	log.Printf("Starting scenario %s at %d req/s for %d seconds", c.ScenarioID, c.Rate, c.DurationSeconds)

runLoop:
	for {
		select {
		case <-signalCtx.Done():
			log.Printf("Ctrl+C: cancelling scenario")
			break runLoop
		case <-durationTimer.C:
			break runLoop
		case <-safetyTicker.C:
			status, idle, total, err := safety.ReadHostStatus(previousIdle, previousTotal)
			if err != nil {
				abortReason = fmt.Errorf("host safety check failed: %w", err)
				cancelRun()
				break runLoop
			}
			previousIdle, previousTotal = idle, total
			if err := safety.CheckWithThresholds(status, previousSwap, *cpuAbortPercent, *ramAbortPercent, *abortOnSwapGrowth); err != nil {
				abortReason = err
				cancelRun()
				break runLoop
			}
			if status.SwapUsedKB > previousSwap {
				previousSwap = status.SwapUsedKB
			}
		case <-ticker.C:
			select {
			case inFlight <- struct{}{}:
			default:
				abortReason = fmt.Errorf("generator reached its %d-request concurrency limit", maxInFlightRequests)
				cancelRun()
				break runLoop
			}
			request := generator.NextRequest(lastSent)
			lastSent = time.Now()
			body, err := json.Marshal(map[string]any{
				"request_id": request.RequestID,
				"method":     request.Method,
				"cost_ms":    request.CostMS,
			})
			if err != nil {
				<-inFlight
				abortReason = fmt.Errorf("marshal request: %w", err)
				cancelRun()
				break runLoop
			}

			requests.Add(1)
			go func(request workload.RequestLabel, body []byte) {
				defer requests.Done()
				defer func() { <-inFlight }()

				req, err := http.NewRequestWithContext(runCtx, http.MethodPost, c.TargetURL, bytes.NewReader(body))
				if err != nil {
					log.Printf("failed to create request %s: %v", request.RequestID, err)
					return
				}
				req.Header.Set("Content-Type", "application/json")
				sentAt := time.Now()
				response, sendErr := client.Do(req)
				if response != nil {
					request.StatusCode = response.StatusCode
					_, _ = io.Copy(io.Discard, response.Body)
					response.Body.Close()
				}
				request.LatencyMS = time.Since(sentAt).Milliseconds()
				if sendErr != nil {
					request.StatusCode = 0
				}
				logMu.Lock()
				defer logMu.Unlock()
				if err := workload.AppendLog(*logPath, request); err != nil {
					log.Printf("failed to write request log: %v", err)
				}
			}(request, body)
		}
	}
	if abortReason != nil || signalCtx.Err() != nil {
		cancelRun()
	}
	requests.Wait()
	if abortReason != nil {
		log.Fatalf("auto-abort: %v", abortReason)
	}
	if signalCtx.Err() != nil {
		log.Printf("scenario stopped by signal")
		return
	}
	generatorCPU, _, cpuErr := safety.ProcessCPUPercent(0, start)
	if cpuErr != nil {
		log.Printf("could not monitor generator CPU: %v", cpuErr)
	} else if generatorCPU > 85 {
		log.Printf("warning: generator CPU %.1f%% may have saturated", generatorCPU)
	} else {
		log.Printf("generator CPU %.1f%%; saturation not detected", generatorCPU)
	}
	fmt.Println("scenario completed")
}
