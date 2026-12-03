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
	"net/url"
	"os"
	"os/signal"
	"strings"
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
	issueIdentities := flag.Bool("issue-identities", false, "obtain server-issued identity tokens for E3 traffic")
	identityTokensPerGroup := flag.Int("identity-tokens-per-group", 20, "identity token pool size per source group (1-20)")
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
	if err := validateIdentityOptions(c, *issueIdentities, *identityTokensPerGroup); err != nil {
		log.Fatal(err)
	}

	signalCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	runCtx, cancelRun := context.WithCancel(context.Background())
	defer cancelRun()

	generator := workload.New(c)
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
	if *issueIdentities {
		tokens, err := issueIdentityTokens(c.TargetURL, *identityTokensPerGroup, client)
		if err != nil {
			log.Fatalf("could not obtain E3 identity tokens: %v", err)
		}
		if err := generator.SetIdentityTokens(tokens); err != nil {
			log.Fatalf("could not configure identity token pools: %v", err)
		}
		log.Printf("obtained %d server-issued identity tokens for each of %d source groups", *identityTokensPerGroup, config.IdentitySourceGroupCount)
	}
	start := time.Now()
	interval := time.Second / time.Duration(c.Rate)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	safetyTicker := time.NewTicker(time.Second)
	defer safetyTicker.Stop()
	durationTimer := time.NewTimer(time.Duration(c.DurationSeconds) * time.Second)
	defer durationTimer.Stop()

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
			request, err := generator.NextRequest(lastSent)
			if err != nil {
				<-inFlight
				abortReason = fmt.Errorf("workload generation failed: %w", err)
				cancelRun()
				break runLoop
			}
			lastSent = time.Now()
			body, err := json.Marshal(map[string]any{
				"request_id":  request.RequestID,
				"method":      request.Method,
				"cost_ms":     request.CostMS,
				"deadline_ms": request.DeadlineMS,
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

				requestCtx, cancelRequest := context.WithTimeout(runCtx, time.Duration(request.DeadlineMS+1000)*time.Millisecond)
				defer cancelRequest()
				req, err := http.NewRequestWithContext(requestCtx, http.MethodPost, c.TargetURL, bytes.NewReader(body))
				if err != nil {
					log.Printf("failed to create request %s: %v", request.RequestID, err)
					return
				}
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("X-Source-Group", request.SourceGroup)
				if request.IdentityToken != "" {
					req.Header.Set("X-Identity-Token", request.IdentityToken)
					req.Header.Set("X-Source-ID", request.IdentityToken)
				}
				sentAt := time.Now()
				response, sendErr := client.Do(req)
				if response != nil {
					if response.StatusCode == http.StatusAccepted {
						request.StatusCode, sendErr = awaitDeferred(requestCtx, client, c.TargetURL, response)
					} else {
						request.StatusCode = response.StatusCode
						_, _ = io.Copy(io.Discard, response.Body)
						response.Body.Close()
					}
				}
				request.LatencyMS = time.Since(sentAt).Milliseconds()
				if sendErr != nil {
					request.StatusCode = 0
					log.Printf("request %s failed: %v", request.RequestID, sendErr)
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

func validateIdentityOptions(c config.Config, issueIdentities bool, tokensPerGroup int) error {
	if issueIdentities && (tokensPerGroup < 1 || tokensPerGroup > config.MaxIdentityTokensPerGroup) {
		return fmt.Errorf("identity token pool size must be between 1 and %d", config.MaxIdentityTokensPerGroup)
	}
	if c.MaliciousSourcePattern == "" {
		return nil
	}
	if !issueIdentities {
		return fmt.Errorf("malicious source patterns require -issue-identities")
	}
	if tokensPerGroup != config.MaxIdentityTokensPerGroup {
		return fmt.Errorf("malicious source patterns require -identity-tokens-per-group=%d", config.MaxIdentityTokensPerGroup)
	}
	return nil
}

func awaitDeferred(ctx context.Context, client *http.Client, targetURL string, initial *http.Response) (int, error) {
	body, err := io.ReadAll(io.LimitReader(initial.Body, 64*1024))
	initial.Body.Close()
	if err != nil {
		return 0, fmt.Errorf("read deferred response: %w", err)
	}
	var pending struct {
		StatusURL string `json:"status_url"`
	}
	if err := json.Unmarshal(body, &pending); err != nil {
		return 0, fmt.Errorf("decode deferred response: %w", err)
	}
	if pending.StatusURL == "" {
		return 0, fmt.Errorf("deferred response has no status_url")
	}
	base, err := url.Parse(targetURL)
	if err != nil {
		return 0, fmt.Errorf("parse request URL: %w", err)
	}
	reference, err := url.Parse(pending.StatusURL)
	if err != nil {
		return 0, fmt.Errorf("parse deferred status URL: %w", err)
	}
	statusURL := base.ResolveReference(reference)
	if statusURL.Scheme != base.Scheme || statusURL.Host != base.Host {
		return 0, fmt.Errorf("deferred status URL changed origin")
	}

	for {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, statusURL.String(), nil)
		if err != nil {
			return 0, fmt.Errorf("create status request: %w", err)
		}
		response, err := client.Do(request)
		if err != nil {
			return 0, fmt.Errorf("poll deferred request: %w", err)
		}
		status := response.StatusCode
		_, readErr := io.Copy(io.Discard, response.Body)
		response.Body.Close()
		if readErr != nil {
			return 0, fmt.Errorf("read deferred status response: %w", readErr)
		}
		if status != http.StatusAccepted {
			return status, nil
		}

		timer := time.NewTimer(100 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return 0, ctx.Err()
		case <-timer.C:
		}
	}
}

func issueIdentityTokens(targetURL string, perGroup int, client *http.Client) (map[string][]string, error) {
	target, err := url.Parse(targetURL)
	if err != nil {
		return nil, fmt.Errorf("parse target URL: %w", err)
	}
	requestPath := strings.TrimSuffix(target.Path, "/")
	if !strings.HasSuffix(requestPath, "/v1/requests") {
		return nil, fmt.Errorf("target URL path must end in /v1/requests to issue identities")
	}
	target.Path = strings.TrimSuffix(requestPath, "/v1/requests") + "/v1/identities"
	target.RawQuery = ""

	tokens := make(map[string][]string, config.IdentitySourceGroupCount)
	for groupNumber := 1; groupNumber <= config.IdentitySourceGroupCount; groupNumber++ {
		group := fmt.Sprintf("group-%06d", groupNumber)
		for i := 0; i < perGroup; i++ {
			payload, err := json.Marshal(map[string]string{"source_group": group})
			if err != nil {
				return nil, fmt.Errorf("encode identity request: %w", err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), client.Timeout)
			request, err := http.NewRequestWithContext(ctx, http.MethodPost, target.String(), bytes.NewReader(payload))
			if err != nil {
				cancel()
				return nil, fmt.Errorf("create identity request: %w", err)
			}
			request.Header.Set("Content-Type", "application/json")
			response, err := client.Do(request)
			if err != nil {
				cancel()
				return nil, fmt.Errorf("request identity for %s: %w", group, err)
			}
			body, readErr := io.ReadAll(io.LimitReader(response.Body, 64*1024))
			response.Body.Close()
			cancel()
			if readErr != nil {
				return nil, fmt.Errorf("read identity response: %w", readErr)
			}
			if response.StatusCode != http.StatusCreated {
				return nil, fmt.Errorf("identity issuance for %s returned HTTP %d: %s", group, response.StatusCode, strings.TrimSpace(string(body)))
			}
			var issued struct {
				Token       string `json:"identity_token"`
				SourceGroup string `json:"source_group"`
			}
			if err := json.Unmarshal(body, &issued); err != nil {
				return nil, fmt.Errorf("decode identity response: %w", err)
			}
			if issued.Token == "" || issued.SourceGroup != group {
				return nil, fmt.Errorf("gateway returned an invalid identity for %s", group)
			}
			tokens[group] = append(tokens[group], issued.Token)
		}
	}
	return tokens, nil
}
