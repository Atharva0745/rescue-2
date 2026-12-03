package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"rescue-ea/gateway/internal/admission"
	"rescue-ea/gateway/internal/identity"
	"rescue-ea/gateway/internal/intake"
	"rescue-ea/gateway/internal/ledger"
	rescuemetrics "rescue-ea/gateway/internal/metrics"
	"rescue-ea/gateway/internal/protection"
	"rescue-ea/gateway/internal/resources"
	"rescue-ea/gateway/internal/scheduler"
	"rescue-ea/gateway/internal/simulated"
)

type Response struct {
	RequestID string `json:"request_id"`
	Status    string `json:"status"`
	LatencyMS int64  `json:"latency_ms"`
}

type responseOutcome struct {
	status int
	body   []byte
}

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "gateway listen address")
	workers := flag.Int("workers", 4, "fixed worker count")
	queueSize := flag.Int("queue-size", 64, "bounded FIFO queue size")
	profile := flag.String("profile", "e2", "protection profile: e1, e2, or e3")
	maxInflight := flag.Int("max-inflight", 128, "maximum admitted in-flight requests")
	sourceRate := flag.Int("source-rate", 20, "per-source requests per sliding window")
	sourceConcurrency := flag.Int("source-concurrency", 8, "per-source concurrent requests")
	groupRate := flag.Int("group-rate", 100, "per-group requests per sliding window")
	groupConcurrency := flag.Int("group-concurrency", 32, "per-group concurrent requests")
	windowSeconds := flag.Int("limit-window-seconds", 60, "sliding-window duration")
	hardCeilingSeconds := flag.Int("task-hard-ceiling-seconds", 15, "watchdog execution ceiling")
	reserveSlots := flag.Int("reserve-slots", 1, "bounded first-contact reserve capacity")
	reservePerGroup := flag.Int("reserve-per-group", 1, "per-group first-contact reserve cap")
	isolationSlots := flag.Int("isolation-slots", 1, "bounded low-priority isolation capacity")
	identityRatePerGroup := flag.Int("identity-rate-per-group", 20, "identity tokens issuable per group per window")
	runID := flag.String("run-id", "", "experiment run ID")
	scenarioID := flag.String("scenario-id", "", "experiment scenario ID")
	seed := flag.Int64("seed", 0, "experiment seed")
	configHashOverride := flag.String("config-hash", "", "experiment config hash override")
	gitCommit := flag.String("git-commit", os.Getenv("GIT_COMMIT"), "source commit hash")
	ledgerDSN := flag.String("ledger-dsn", os.Getenv("LEDGER_DSN"), "PostgreSQL connection string")
	ledgerFile := flag.String("ledger-file", "experiments/results/ledger.jsonl", "JSONL ledger path when PostgreSQL is not configured")
	ledgerBuffer := flag.Int("ledger-buffer", 4096, "bounded asynchronous ledger buffer")
	flag.Parse()

	host, port, err := net.SplitHostPort(*addr)
	if err != nil {
		log.Fatalf("invalid listen address: %v", err)
	}
	if host != "127.0.0.1" && host != "localhost" {
		log.Fatalf("refusing non-loopback listen address %q", host)
	}
	if port == "" {
		log.Fatal("listen port is required")
	}
	if *profile != "e1" && *profile != "e2" && *profile != "e3" {
		log.Fatalf("profile must be e1, e2, or e3")
	}
	if *identityRatePerGroup < 1 || *windowSeconds < 1 {
		log.Fatal("identity issuance limit and sliding window must be positive")
	}

	var fifo *scheduler.FIFO
	if *profile == "e3" {
		fifo, err = scheduler.NewPriorityFIFO(*queueSize, *workers, *reserveSlots, *isolationSlots)
		if err != nil {
			log.Fatalf("invalid priority lane configuration: %v", err)
		}
	} else {
		fifo = scheduler.NewFIFO(*queueSize, *workers)
	}
	registry := rescuemetrics.NewRegistry()
	if *runID == "" {
		*runID = fmt.Sprintf("run-%d", time.Now().UnixNano())
	}
	configDescription := fmt.Sprintf(
		"profile=%s;workers=%d;queue=%d;inflight=%d;source_rate=%d;source_concurrency=%d;group_rate=%d;group_concurrency=%d;window=%d;reserve_slots=%d;reserve_group=%d;isolation_slots=%d;identity_rate=%d;hard_ceiling=%d",
		*profile, *workers, *queueSize, *maxInflight, *sourceRate, *sourceConcurrency,
		*groupRate, *groupConcurrency, *windowSeconds, *reserveSlots, *reservePerGroup, *isolationSlots,
		*identityRatePerGroup, *hardCeilingSeconds,
	)
	configDigest := sha256.Sum256([]byte(configDescription))
	configHash := hex.EncodeToString(configDigest[:])
	if *configHashOverride != "" {
		configHash = *configHashOverride
	}
	var sink ledger.Sink
	if *ledgerDSN != "" {
		postgresSink, sinkErr := ledger.OpenPostgres(*ledgerDSN)
		if sinkErr != nil {
			log.Printf("ledger initialization failed; admission continues without persistence: %v", sinkErr)
			sink = ledger.FailedSink{Err: sinkErr}
		} else {
			sink = postgresSink
		}
	} else {
		if err := os.MkdirAll(filepath.Dir(*ledgerFile), 0750); err != nil {
			log.Printf("ledger directory initialization failed; admission continues without persistence: %v", err)
			sink = ledger.FailedSink{Err: err}
		} else {
			fileSink, sinkErr := ledger.NewFileSink(*ledgerFile)
			if sinkErr != nil {
				log.Printf("ledger initialization failed; admission continues without persistence: %v", sinkErr)
				sink = ledger.FailedSink{Err: sinkErr}
			} else {
				sink = fileSink
			}
		}
	}
	ledgerWriter := ledger.NewWriter(*ledgerBuffer, sink, 2*time.Second)
	runStartedAt := time.Now()
	enqueueLedger := func(event ledger.Event) {
		if event.Type == "decision" {
			registry.ObserveDecision(event.Decision, event.ReasonCode)
		}
		if err := ledgerWriter.Enqueue(event); err != nil {
			log.Printf("ledger enqueue failed: %v", err)
		}
	}
	enqueueLedger(ledger.Event{
		Type: "run_started", RunID: *runID, ScenarioID: *scenarioID, Seed: *seed,
		ConfigHash: configHash, GitCommit: *gitCommit,
		HardwareNotes: fmt.Sprintf("os=%s arch=%s logical_cpus=%d", runtime.GOOS, runtime.GOARCH, runtime.NumCPU()),
		StartedAt:     runStartedAt, Critical: true,
	})
	limits := protection.NewLimits(protection.Config{
		Enabled:                 *profile == "e2" || *profile == "e3",
		MaxInflight:             *maxInflight,
		MaxRatePerSource:        *sourceRate,
		MaxConcurrencyPerSource: *sourceConcurrency,
		MaxRatePerGroup:         *groupRate,
		MaxConcurrencyPerGroup:  *groupConcurrency,
		Window:                  time.Duration(*windowSeconds) * time.Second,
	})
	idempotency := protection.NewIdempotencyStore()
	identityRegistry := identity.NewRegistry(identity.Config{
		MaxIssuancesPerGroup: *identityRatePerGroup,
		Window:               time.Duration(*windowSeconds) * time.Second,
	})
	reserve := identity.NewReserve(*reserveSlots, *reservePerGroup)
	deferrals := admission.NewDeferralQueue(*queueSize, 5*time.Second)
	isolation := admission.NewIsolationPool(*isolationSlots)
	tracker := resources.NewTracker(*workers+*queueSize, time.Duration(*hardCeilingSeconds)*time.Second)
	runCtx, stopRun := context.WithCancel(context.Background())

	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				deferrals.Process()
				registry.SetWorkers(fifo.QueueLength(), fifo.ActiveWorkers())
				snapshot := tracker.Snapshot()
				registry.SetResources(snapshot.Active, snapshot.Orphaned, snapshot.TotalWorkerSeconds, snapshot.OrphanedWorkerSeconds)
				ledgerStats := ledgerWriter.Stats()
				registry.SetLedger(ledgerStats.Depth, ledgerStats.Dropped, ledgerStats.DroppedCritical, ledgerStats.WriteFailures)
				reserveInUse, reserveCapacity := reserve.Usage()
				registry.SetReserve(reserveInUse, reserveCapacity)
			}
		}
	}()

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.Handle("/metrics", http.HandlerFunc(registry.Handler))
	mux.HandleFunc("/v1/identities", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var request struct {
			SourceGroup string `json:"source_group"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1024)
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			w.Header().Set("Content-Type", "application/json")
			http.Error(w, `{"reason":"INVALID_REQUEST"}`, http.StatusBadRequest)
			return
		}
		request.SourceGroup = strings.TrimSpace(request.SourceGroup)
		if request.SourceGroup == "" || len(request.SourceGroup) > 64 {
			w.Header().Set("Content-Type", "application/json")
			http.Error(w, `{"reason":"INVALID_SOURCE_GROUP"}`, http.StatusBadRequest)
			return
		}
		token, allowed, err := identityRegistry.Issue(request.SourceGroup)
		if err != nil {
			log.Printf("identity token generation failed: %v", err)
			w.Header().Set("Content-Type", "application/json")
			http.Error(w, `{"reason":"IDENTITY_ISSUANCE_FAILED"}`, http.StatusInternalServerError)
			return
		}
		if !allowed {
			w.Header().Set("Content-Type", "application/json")
			http.Error(w, `{"reason":"IDENTITY_ISSUANCE_LIMIT"}`, http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"identity_token": token, "source_group": request.SourceGroup})
	})
	mux.HandleFunc("/v1/requests/status", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		requestID := r.URL.Query().Get("request_id")
		if requestID == "" || len(requestID) > 128 {
			w.Header().Set("Content-Type", "application/json")
			http.Error(w, `{"reason":"INVALID_REQUEST_ID"}`, http.StatusBadRequest)
			return
		}
		outcome, exists := idempotency.Get(requestID)
		if !exists {
			w.Header().Set("Content-Type", "application/json")
			http.Error(w, `{"reason":"UNKNOWN_REQUEST"}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if !outcome.Completed {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusAccepted)
			if len(outcome.Body) == 0 {
				json.NewEncoder(w).Encode(map[string]string{"request_id": requestID, "status": "pending"})
				return
			}
			w.Write(outcome.Body)
			return
		}
		if outcome.StatusCode == 0 {
			w.Header().Set("Content-Type", "application/json")
			http.Error(w, `{"reason":"OUTCOME_UNAVAILABLE"}`, http.StatusInternalServerError)
			return
		}
		w.WriteHeader(outcome.StatusCode)
		w.Write(outcome.Body)
	})
	mux.HandleFunc("/v1/requests", func(w http.ResponseWriter, r *http.Request) {
		arrivedAt := time.Now()
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		req, err := intake.Decode(r, 64*1024)
		if err != nil {
			enqueueLedger(ledger.Event{
				Type: "decision", RunID: *runID, Decision: admission.DecisionReject,
				ReasonCode: "INVALID_REQUEST", PolicyVersion: admission.PolicyVersion,
				ArrivedAt: arrivedAt, Critical: true,
			})
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]any{"reason": "INVALID_REQUEST", "error": err.Error()})
			return
		}
		sourceGroup := r.Header.Get("X-Source-Group")
		if sourceGroup == "" {
			sourceGroup = "default"
		}
		sourceGroup = strings.TrimSpace(sourceGroup)
		if sourceGroup == "" {
			sourceGroup = "default"
		}
		if len(sourceGroup) > 64 {
			http.Error(w, `{"reason":"INVALID_SOURCE_GROUP"}`, http.StatusBadRequest)
			return
		}
		requestBytes := int(r.ContentLength)
		if requestBytes < 0 {
			requestBytes = 0
		}
		enqueueLedger(ledger.Event{
			Type: "request", RunID: *runID, ScenarioID: *scenarioID, RequestID: req.RequestID,
			SourceGroup: sourceGroup, Method: req.Method, RequestBytes: requestBytes,
			DeadlineMS: req.DeadlineMS, ArrivedAt: arrivedAt,
		})
		source := r.Header.Get("X-Source-ID")
		if source == "" {
			source = r.RemoteAddr
		}
		if len(source) > 128 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"reason": "INVALID_SOURCE_ID"})
			return
		}

		outcome, first := idempotency.Begin(req.RequestID)
		if !first {
			enqueueLedger(ledger.Event{
				Type: "decision", RunID: *runID, RequestID: req.RequestID, Decision: admission.DecisionReject,
				ReasonCode: protection.ReasonDuplicate, PolicyVersion: admission.PolicyVersion,
				ArrivedAt: arrivedAt, Critical: true,
			})
			w.Header().Set("Content-Type", "application/json")
			if !outcome.Completed {
				w.Header().Set("Retry-After", "1")
				w.WriteHeader(http.StatusAccepted)
				if len(outcome.Body) == 0 {
					json.NewEncoder(w).Encode(map[string]any{"request_id": req.RequestID, "reason": protection.ReasonDuplicatePending, "status": "pending"})
				} else {
					w.Write(outcome.Body)
				}
				return
			}
			w.WriteHeader(outcome.StatusCode)
			w.Write(outcome.Body)
			return
		}

		group := sourceGroup
		token := r.Header.Get("X-Identity-Token")

		reason, allowed := protection.ReasonOk, true
		reserveAcquired := false
		isolationAcquired := false
		limitsAcquired := false
		deferred := false
		decisionAction := admission.DecisionAdmit
		emergencyEligible := req.Method == "request_rescue"
		firstContact := false
		pressure := float64(fifo.ActiveWorkers()+fifo.QueueLength()) / float64(*workers+*queueSize)
		if *profile == "e3" {
			var tokenValid bool
			firstContact, tokenValid = identityRegistry.Observe(token, group)
			reserveAvailable := reserve.Available()
			if !tokenValid {
				reason = "INVALID_IDENTITY_TOKEN"
				allowed = false
			} else if firstContact && emergencyEligible {
				if reserveAvailable && reserve.TryAcquire(group) {
					reserveAcquired = true
					reason = admission.ReasonReserve
				} else {
					deferred = true
					decisionAction = admission.DecisionDefer
					reason = "RESERVE_PRESSURE"
				}
			} else {
				reason, allowed = limits.Admit(source, group)
				limitsAcquired = allowed
				inputs := admission.Inputs{
					HardLimit:        reason,
					Emergency:        emergencyEligible,
					FirstContact:     firstContact,
					ReserveAvailable: reserveAvailable,
					Pressure:         pressure,
					CostMillis:       req.CostMillis,
					QueueFull:        fifo.QueueLength() >= *queueSize,
				}
				decision := admission.Decide(inputs)
				reason = decision.Reason
				decisionAction = decision.Action
				if decision.Action == admission.DecisionDefer {
					deferred = true
					limitsAcquired = false
				} else if decision.Action == admission.DecisionIsolate {
					if !isolation.TryAcquire() {
						reason = "ISOLATION_FULL"
						allowed = false
					} else {
						isolationAcquired = true
					}
				} else if decision.Action == admission.DecisionReject {
					allowed = false
				}
			}
		} else {
			reason, allowed = limits.Admit(source, group)
			limitsAcquired = allowed
		}
		if !allowed && !deferred {
			decisionAction = admission.DecisionReject
		}
		enqueueLedger(ledger.Event{
			Type: "decision", RunID: *runID, RequestID: req.RequestID, SourceGroup: group,
			Method: req.Method, Decision: decisionAction, ReasonCode: reason,
			PolicyVersion: admission.PolicyVersion, ArrivedAt: arrivedAt,
			Features: map[string]any{
				"profile": *profile, "first_contact": firstContact, "emergency": emergencyEligible,
				"pressure": pressure, "queue_length": fifo.QueueLength(), "active_workers": fifo.ActiveWorkers(),
				"deadline_ms": req.DeadlineMS, "cost_ms": req.CostMillis,
			},
			Critical: true,
		})
		if !allowed && !deferred {
			status := http.StatusTooManyRequests
			body, _ := json.Marshal(map[string]string{"request_id": req.RequestID, "reason": reason})
			idempotency.Complete(req.RequestID, status, body)
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(status)
			w.Write(body)
			return
		}

		result := make(chan error, 1)
		jobParent := r.Context()
		if deferred {
			jobParent = runCtx
		}
		jobCtx, cancel := context.WithTimeout(jobParent, time.Duration(req.DeadlineMS)*time.Millisecond)
		var releaseOnce sync.Once
		releaseResources := func() {
			releaseOnce.Do(func() {
				if limitsAcquired {
					limits.Release(source, group)
				}
				if reserveAcquired {
					reserve.Release(group)
				}
				if isolationAcquired {
					isolation.Release()
				}
			})
		}
		if !tracker.Reserve(req.RequestID, cancel, releaseResources) {
			cancel()
			releaseResources()
			body := []byte(`{"reason":"RESOURCE_LIMIT"}`)
			idempotency.Complete(req.RequestID, http.StatusServiceUnavailable, body)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write(body)
			return
		}
		var executionStartedAt time.Time
		job := &scheduler.Job{
			RequestID: req.RequestID,
			Ctx:       jobCtx,
			Result:    result,
			Work: func(ctx context.Context) error {
				return simulated.Work(ctx, req.Method, req.CostMillis)
			},
			OnStart: func() {
				tracker.Start(req.RequestID)
				executionStartedAt = time.Now()
			},
			OnFinish: func(err error) {
				tracked := tracker.Finish(req.RequestID, err)
				if tracked {
					releaseResources()
				}
				completionStatus := string(resources.StatusCompleted)
				if err != nil {
					switch {
					case errors.Is(err, context.DeadlineExceeded):
						completionStatus = string(resources.StatusTimedOut)
					case errors.Is(err, context.Canceled):
						completionStatus = string(resources.StatusCancelled)
					default:
						completionStatus = string(resources.StatusFailed)
					}
				}
				orphanedMS := int64(0)
				if !tracked {
					completionStatus = string(resources.StatusOrphaned)
					orphanedMS = time.Since(executionStartedAt).Milliseconds() - int64(time.Duration(*hardCeilingSeconds)*time.Second/time.Millisecond)
					if orphanedMS < 0 {
						orphanedMS = 0
					}
				}
				enqueueLedger(ledger.Event{
					Type: "execution", RunID: *runID, RequestID: req.RequestID,
					StartedAt: executionStartedAt, FinishedAt: time.Now(),
					CompletionStatus: completionStatus, OrphanedMS: orphanedMS, Critical: true,
				})
				cancel()
			},
		}

		start := time.Now()
		completed := make(chan responseOutcome, 1)
		var awaitOnce sync.Once
		awaitResult := func() {
			awaitOnce.Do(func() {
				go func() {
					err := <-result
					status, body := resultOutcome(req.RequestID, err, start, registry)
					idempotency.Complete(req.RequestID, status, body)
					completed <- responseOutcome{status: status, body: body}
				}()
			})
		}
		enqueueJob := func() bool {
			if reserveAcquired {
				return fifo.EnqueueReserve(job)
			}
			if isolationAcquired {
				return fifo.EnqueueIsolation(job)
			}
			return fifo.Enqueue(job)
		}
		if deferred {
			pendingBody, _ := json.Marshal(map[string]string{
				"request_id": req.RequestID,
				"status":     "deferred",
				"reason":     reason,
				"status_url": "/v1/requests/status?request_id=" + url.QueryEscape(req.RequestID),
			})
			idempotency.SetPending(req.RequestID, pendingBody)
			deferredReason := reason
			item := admission.DeferredItem{
				RequestID: req.RequestID,
				Expired:   func() bool { return jobCtx.Err() != nil },
				Promote: func() bool {
					if jobCtx.Err() != nil {
						return false
					}
					promotionReason := admission.ReasonOk
					if deferredReason == "RESERVE_PRESSURE" {
						if !reserve.TryAcquire(group) {
							return false
						}
						reserveAcquired = true
						promotionReason = admission.ReasonReserve
					} else {
						var limitAllowed bool
						promotionReason, limitAllowed = limits.Admit(source, group)
						if !limitAllowed {
							return false
						}
						limitsAcquired = true
					}
					if !enqueueJob() {
						if reserveAcquired {
							reserve.Release(group)
							reserveAcquired = false
						}
						if limitsAcquired {
							limits.Release(source, group)
							limitsAcquired = false
						}
						return false
					}
					registry.RequestAccepted()
					awaitResult()
					enqueueLedger(ledger.Event{
						Type: "decision", RunID: *runID, RequestID: req.RequestID, SourceGroup: group,
						Method: req.Method, Decision: admission.DecisionAdmit, ReasonCode: promotionReason,
						PolicyVersion: admission.PolicyVersion, ArrivedAt: arrivedAt,
						Features: map[string]any{"first_contact": firstContact, "emergency": emergencyEligible, "promoted": true},
						Critical: true,
					})
					return true
				},
				OnExpire: func() {
					deadlineExceeded := errors.Is(jobCtx.Err(), context.DeadlineExceeded)
					cancel()
					if deadlineExceeded {
						tracker.Finish(req.RequestID, context.DeadlineExceeded)
					} else {
						tracker.Abort(req.RequestID)
					}
					releaseResources()
					status := http.StatusGone
					expiryReason := "DEFERRED_EXPIRED"
					if deadlineExceeded {
						status = http.StatusGatewayTimeout
						expiryReason = "DEADLINE_EXCEEDED"
					}
					body, _ := json.Marshal(map[string]string{
						"request_id": req.RequestID,
						"status":     "expired",
						"reason":     expiryReason,
					})
					idempotency.Complete(req.RequestID, status, body)
				},
			}
			if !deferrals.PushItem(item) {
				cancel()
				tracker.Abort(req.RequestID)
				releaseResources()
				body, _ := json.Marshal(map[string]string{"request_id": req.RequestID, "reason": admission.ReasonQueueFull})
				idempotency.Complete(req.RequestID, http.StatusTooManyRequests, body)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusTooManyRequests)
				w.Write(body)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusAccepted)
			w.Write(pendingBody)
			return
		}

		if !enqueueJob() {
			registry.RequestRejected()
			cancel()
			tracker.Abort(req.RequestID)
			releaseResources()
			body, _ := json.Marshal(map[string]string{"request_id": req.RequestID, "reason": protection.ReasonQueueFull})
			idempotency.Complete(req.RequestID, http.StatusServiceUnavailable, body)
			w.Header().Set("Retry-After", "1")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write(body)
			return
		}
		registry.RequestAccepted()
		awaitResult()

		select {
		case outcome := <-completed:
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(outcome.status)
			w.Write(outcome.body)
		case <-r.Context().Done():
			return
		}
	})

	server := &http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		signals := make(chan os.Signal, 1)
		signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
		<-signals
		stopRun()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(ctx)
	}()

	log.Printf("RESCUE-EA E0 gateway listening on %s with %d workers and queue size %d", *addr, *workers, *queueSize)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
	stopRun()
	fifo.Stop()
	enqueueLedger(ledger.Event{Type: "run_finished", RunID: *runID, ScenarioID: *scenarioID, Seed: *seed, FinishedAt: time.Now(), Critical: true})
	closeCtx, closeCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer closeCancel()
	if err := ledgerWriter.Close(closeCtx); err != nil {
		log.Printf("ledger shutdown incomplete: %v", err)
	}
}

func resultOutcome(requestID string, err error, start time.Time, registry *rescuemetrics.Registry) (int, []byte) {
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			body, _ := json.Marshal(map[string]string{"request_id": requestID, "reason": "DEADLINE_EXCEEDED"})
			return http.StatusGatewayTimeout, body
		}
		body, _ := json.Marshal(map[string]string{"request_id": requestID, "reason": "WORK_FAILED"})
		return http.StatusInternalServerError, body
	}
	registry.RequestCompleted(uint64(time.Since(start).Microseconds()))
	body, _ := json.Marshal(Response{
		RequestID: requestID,
		Status:    "completed",
		LatencyMS: time.Since(start).Milliseconds(),
	})
	return http.StatusOK, body
}
