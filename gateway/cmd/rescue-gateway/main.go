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
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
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
	reserveWorkers := flag.Int("reserve-workers", 1, "workers reserved for first-contact emergency traffic")
	reservePerGroup := flag.Int("reserve-per-group", 1, "per-group first-contact reserve cap")
	identityRatePerGroup := flag.Int("identity-rate-per-group", 20, "new identities allowed per group per window")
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

	fifo := scheduler.NewFIFO(*queueSize, *workers)
	registry := rescuemetrics.NewRegistry()
	if *runID == "" {
		*runID = fmt.Sprintf("run-%d", time.Now().UnixNano())
	}
	configDescription := fmt.Sprintf(
		"profile=%s;workers=%d;queue=%d;inflight=%d;source_rate=%d;source_concurrency=%d;group_rate=%d;group_concurrency=%d;window=%d;reserve=%d;reserve_group=%d;identity_rate=%d;hard_ceiling=%d",
		*profile, *workers, *queueSize, *maxInflight, *sourceRate, *sourceConcurrency,
		*groupRate, *groupConcurrency, *windowSeconds, *reserveWorkers, *reservePerGroup,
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
		Enabled:                 *profile == "e2",
		MaxInflight:             *maxInflight,
		MaxRatePerSource:        *sourceRate,
		MaxConcurrencyPerSource: *sourceConcurrency,
		MaxRatePerGroup:         *groupRate,
		MaxConcurrencyPerGroup:  *groupConcurrency,
		Window:                  time.Duration(*windowSeconds) * time.Second,
	})
	idempotency := protection.NewIdempotencyStore()
	identityRegistry := identity.NewRegistry(identity.Config{
		MaxFirstContactsPerGroup: *identityRatePerGroup,
		Window:                   time.Duration(*windowSeconds) * time.Second,
	})
	if *reserveWorkers > *workers {
		*reserveWorkers = *workers
	}
	reserve := identity.NewReserve(*reserveWorkers, *reservePerGroup)
	deferrals := admission.NewDeferralQueue(*queueSize, 5*time.Second)
	isolation := admission.NewIsolationPool(1)
	tracker := resources.NewTracker(*workers+*queueSize, time.Duration(*hardCeilingSeconds)*time.Second)

	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for range ticker.C {
			registry.SetWorkers(fifo.QueueLength(), fifo.ActiveWorkers())
			snapshot := tracker.Snapshot()
			registry.SetResources(snapshot.Active, snapshot.Orphaned, snapshot.TotalWorkerSeconds, snapshot.OrphanedWorkerSeconds)
			ledgerStats := ledgerWriter.Stats()
			registry.SetLedger(ledgerStats.Depth, ledgerStats.Dropped, ledgerStats.DroppedCritical, ledgerStats.WriteFailures)
			reserveInUse, reserveCapacity := reserve.Usage()
			registry.SetReserve(reserveInUse, reserveCapacity)
		}
	}()

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.Handle("/metrics", http.HandlerFunc(registry.Handler))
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
		requestBytes := int(r.ContentLength)
		if requestBytes < 0 {
			requestBytes = 0
		}
		enqueueLedger(ledger.Event{
			Type: "request", RunID: *runID, ScenarioID: *scenarioID, RequestID: req.RequestID,
			SourceGroup: sourceGroup, Method: req.Method, RequestBytes: requestBytes,
			DeadlineMS: req.DeadlineMS, ArrivedAt: arrivedAt,
		})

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
				json.NewEncoder(w).Encode(map[string]any{"request_id": req.RequestID, "reason": protection.ReasonDuplicatePending, "status": "pending"})
				return
			}
			w.WriteHeader(outcome.StatusCode)
			w.Write(outcome.Body)
			return
		}

		source := r.Header.Get("X-Source-ID")
		if source == "" {
			source = r.RemoteAddr
		}
		group := sourceGroup
		token := r.Header.Get("X-Identity-Token")
		if token == "" {
			token = "ip-" + r.RemoteAddr
		}

		reason, allowed := protection.ReasonOk, true
		reserveAcquired := false
		isolationAcquired := false
		limitsAcquired := false
		decisionAction := admission.DecisionAdmit
		emergencyEligible := req.Method == "request_rescue" || r.Header.Get("X-Emergency") == "true"
		firstContact := false
		pressure := float64(fifo.ActiveWorkers()+fifo.QueueLength()) / float64(*workers+*queueSize)
		if *profile == "e3" {
			firstContact, issuanceAllowed := identityRegistry.Observe(token, group)
			reserveAvailable := reserve.Available()
			if firstContact && !issuanceAllowed {
				reason = admission.ReasonIdentityLimit
				allowed = false
			} else if firstContact && emergencyEligible && reserveAvailable {
				reserveAcquired = reserve.TryAcquire(group)
				if reserveAcquired {
					reason = admission.ReasonReserve
				} else {
					if deferrals.Push(req.RequestID) {
						enqueueLedger(ledger.Event{
							Type: "decision", RunID: *runID, RequestID: req.RequestID, SourceGroup: group,
							Method: req.Method, Decision: admission.DecisionDefer, ReasonCode: "RESERVE_PRESSURE",
							PolicyVersion: admission.PolicyVersion, ArrivedAt: arrivedAt,
							Features: map[string]any{"first_contact": true, "emergency": emergencyEligible, "pressure": pressure},
							Critical: true,
						})
						idempotency.Complete(req.RequestID, http.StatusAccepted, []byte(`{"reason":"RESERVE_PRESSURE","action":"defer"}`))
						w.Header().Set("Content-Type", "application/json")
						w.Header().Set("Retry-After", "1")
						w.WriteHeader(http.StatusAccepted)
						json.NewEncoder(w).Encode(map[string]any{"request_id": req.RequestID, "reason": "RESERVE_PRESSURE", "action": admission.DecisionDefer, "policy_version": admission.PolicyVersion})
						return
					}
					reason = admission.ReasonQueueFull
					allowed = false
				}
			} else {
				reason, allowed = limits.Admit(source, group)
				limitsAcquired = allowed
				costDefaults := map[string]int{"check_info": 20, "report_location": 50, "request_rescue": 100, "update_request": 30}
				inputs := admission.Inputs{
					HardLimit:        reason,
					Emergency:        emergencyEligible,
					FirstContact:     firstContact,
					ReserveAvailable: reserveAvailable,
					Pressure:         pressure,
					CostMillis:       costDefaults[req.Method],
					QueueFull:        fifo.QueueLength() >= *queueSize,
				}
				decision := admission.Decide(inputs)
				reason = decision.Reason
				decisionAction = decision.Action
				if decision.Action == admission.DecisionDefer {
					if deferrals.Push(req.RequestID) {
						enqueueLedger(ledger.Event{
							Type: "decision", RunID: *runID, RequestID: req.RequestID, SourceGroup: group,
							Method: req.Method, Decision: admission.DecisionDefer, ReasonCode: reason,
							PolicyVersion: decision.PolicyVersion, ArrivedAt: arrivedAt,
							Features: map[string]any{"first_contact": firstContact, "emergency": emergencyEligible, "pressure": pressure, "cost_ms": inputs.CostMillis},
							Critical: true,
						})
						idempotency.Complete(req.RequestID, http.StatusAccepted, []byte(`{"reason":"`+reason+`","action":"defer"}`))
						w.Header().Set("Content-Type", "application/json")
						w.Header().Set("Retry-After", "1")
						w.WriteHeader(http.StatusAccepted)
						json.NewEncoder(w).Encode(map[string]any{"request_id": req.RequestID, "reason": reason, "action": admission.DecisionDefer, "policy_version": decision.PolicyVersion})
						return
					}
					reason = admission.ReasonQueueFull
					allowed = false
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
		if !allowed {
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
		if !allowed {
			status := http.StatusTooManyRequests
			idempotency.Complete(req.RequestID, status, []byte(`{"reason":"`+reason+`"}`))
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(status)
			json.NewEncoder(w).Encode(map[string]any{"request_id": req.RequestID, "reason": reason})
			return
		}

		result := make(chan error, 1)
		jobCtx, cancel := context.WithTimeout(r.Context(), time.Duration(req.DeadlineMS)*time.Millisecond)
		defer cancel()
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
			if limitsAcquired {
				limits.Release(source, group)
			}
			if reserveAcquired {
				reserve.Release(group)
			}
			if isolationAcquired {
				isolation.Release()
			}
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
		if !fifo.Enqueue(job) {
			registry.RequestRejected()
			tracker.Abort(req.RequestID)
			releaseResources()
			idempotency.Complete(req.RequestID, http.StatusServiceUnavailable, []byte(`{"reason":"QUEUE_FULL"}`))
			w.Header().Set("Retry-After", "1")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			json.NewEncoder(w).Encode(map[string]any{"request_id": req.RequestID, "reason": protection.ReasonQueueFull})
			return
		}
		registry.RequestAccepted()

		select {
		case err := <-result:
			latency := time.Since(start).Milliseconds()
			if err != nil {
				if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
					body := []byte(`{"reason":"DEADLINE_EXCEEDED"}`)
					idempotency.Complete(req.RequestID, http.StatusGatewayTimeout, body)
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusGatewayTimeout)
					w.Write(body)
					return
				}
				body := []byte(`{"reason":"WORK_FAILED"}`)
				idempotency.Complete(req.RequestID, http.StatusInternalServerError, body)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusInternalServerError)
				w.Write(body)
				return
			}
			registry.RequestCompleted(uint64(time.Since(start).Microseconds()))
			w.Header().Set("Content-Type", "application/json")
			body, _ := json.Marshal(Response{RequestID: req.RequestID, Status: "completed", LatencyMS: latency})
			idempotency.Complete(req.RequestID, http.StatusOK, body)
			w.Write(body)
		case <-r.Context().Done():
			return
		}
	})

	server := &http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		signals := make(chan os.Signal, 1)
		signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
		<-signals
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(ctx)
	}()

	log.Printf("RESCUE-EA E0 gateway listening on %s with %d workers and queue size %d", *addr, *workers, *queueSize)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
	fifo.Stop()
	enqueueLedger(ledger.Event{Type: "run_finished", RunID: *runID, ScenarioID: *scenarioID, Seed: *seed, FinishedAt: time.Now(), Critical: true})
	closeCtx, closeCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer closeCancel()
	if err := ledgerWriter.Close(closeCtx); err != nil {
		log.Printf("ledger shutdown incomplete: %v", err)
	}
}
