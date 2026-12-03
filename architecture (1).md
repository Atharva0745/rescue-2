# RESCUE-EA — Architecture

**Emergency-Aware, ML-Assisted Admission Control and Completion-Aware Resource Protection**

| | |
|---|---|
| Status | Draft v1.0 (design baseline) |
| Type | Research prototype (not production emergency infrastructure) |
| Stack | Go (gateway), Python/FastAPI (ML), PostgreSQL, Prometheus, React |
| Scope of attacks | Application-layer, simulated on localhost / private lab only |

> All numeric values in this document (limits, thresholds, sizes) are **starting defaults to be tuned experimentally**. None are measured results.

---

## Table of contents

1. Purpose and problem
2. Goals, non-goals, research questions
3. Assumptions and threat model
4. System overview
5. Component specifications
6. Request lifecycle
7. Admission policy
8. Identity and first-contact model
9. ML subsystem
10. Resource accounting and completion-aware execution
11. Data model and event ledger
12. Interfaces (gRPC and HTTP)
13. Dataset and traffic generator
14. Observability and dashboard
15. Failure modes and degradation
16. Safe local testing (protecting the host PC)
17. Testing strategy
18. Experiment design and metrics
19. Reproducibility and research integrity
20. Ethics and legal
21. Repository layout
22. Roadmap
23. Risks and limitations
24. Glossary

---

## 1. Purpose and problem

During emergencies (e.g. a flood), many people simultaneously use an emergency service to request rescue, report locations, check information, or update requests. This produces a legitimate **flash crowd**. An attacker may at the same time send valid-looking application requests that consume CPU/memory and keep consuming resources even after clients time out.

Why existing approaches struggle:

- Rate limiting cannot separate flash-crowd users from attackers when both are high-volume, valid, and spread across many identities.
- Rejecting "new" users protects capacity but denies genuine first-time victims.
- Work for timed-out requests often continues (**ghost work**), wasting capacity.

**RESCUE-EA** is a gateway that maximises legitimate emergency request success under constrained capacity, while protecting first-contact users and minimising wasted computation. It does **not** claim to identify attackers perfectly; it limits damage when classification is wrong or uncertain.

## 2. Goals, non-goals, research questions

### Goals
- G1: Keep emergency service available to legitimate users during surges and application-layer attacks.
- G2: Reserve bounded capacity for first-contact legitimate users without letting attackers drain it.
- G3: Use behavioural risk **and** estimated request cost in admission decisions.
- G4: Reduce ghost work via cancellation and completion tracking.
- G5: Stay available when ML or supporting services fail.
- G6: Produce reproducible, quantitative evidence.

### Non-goals
- Volumetric network floods (SYN/UDP), assumed handled upstream.
- Distributed multi-node deployment.
- Real user identity verification.
- Production-grade security certification.
- Perfect attacker identification.

### Research questions
| ID | Question |
|---|---|
| RQ1 | Can behavioural ML distinguish legitimate emergency traffic from malicious application-layer traffic? |
| RQ2 | Can the admission controller protect first-contact users without letting attackers exhaust reserved capacity? |
| RQ3 | Does combining request cost with behavioural risk improve allocation? |
| RQ4 | Does completion-aware management reduce wasted computation after timeouts? |
| RQ5 | Does full RESCUE improve legitimate emergency success over simpler policies? |

## 3. Assumptions and threat model

### 3.1 Threat model
| Aspect | Assumption |
|---|---|
| Attack layer | Application layer, valid gRPC calls |
| Capability | Controls many identities; cannot compromise server, steal credentials, or break TLS |
| Knowledge | Main experiments: black-box. Stress test: one adaptive attacker imitating emergency users |
| Goal | Exhaust CPU / workers / queue so legitimate users fail (not data theft) |

### 3.2 Key assumptions (record each with rationale, risk, test in `docs/methodology.md`)
| ID | Assumption | Risk if wrong | How tested |
|---|---|---|---|
| A1 | Identity = device token (see §8); creation has a cost/limit | Attackers drain first-contact reserve | Run with free identity creation |
| A2 | Emergency status is inferred from endpoint + server-side signals, not only user-declared | Fakeable priority | Attacker that declares emergency |
| A3 | Legitimate users retry under poor connectivity | Retries misread as attack | Scenario S8 |
| A4 | Most emergency requests are cheap, a minority expensive | Cost model mismatch | Vary cost distributions |
| A5 | CPU time is the primary scarce resource | Other bottlenecks (DB, memory) missed | Add DB-connection pool metrics |
| A6 | Generator labels are ground truth | Not true in the real world | Stated limitation |
| A7 | Single machine, fixed worker pool | Results may not scale | Stated limitation |
| A8 | Server can detect client cancellation | Ghost work undetectable | Cancellation unit tests |
| A9 | Success = completed within deadline (not merely admitted) | Inflated success | Defined in §18 |

## 4. System overview

```mermaid
flowchart TD
    T[Traffic sources: normal, emergency, simulated attackers] --> G[1. Go request gateway]
    G --> D[2. Deterministic protection layer]
    D --> F[3A. Feature extractor - Go]
    F -->|bounded call| M[3B. Python ML service]
    M --> A
    F --> A[4. Emergency-aware admission controller]
    D --> A
    A -->|admit| E[5. Protected execution engine]
    A -->|defer| Q[Queue]
    A -->|isolate| I[Isolation pool]
    A -->|reject| R[Rejection response]
    Q --> E
    I --> E
    E --> L[6. Evidence and monitoring]
    A --> L
    L --> P[(PostgreSQL)]
    L --> PR[Prometheus]
    PR --> UI[React dashboard]
    P --> UI
```

### Three decision layers
1. **Deterministic protection (always on):** global capacity, source/group limits, queue limits, first-contact reserve.
2. **Traffic intelligence (advisory):** ML behaviour classification, request-cost estimate, traffic-rate/distribution features.
3. **Emergency-aware admission (final authority):** combines risk, cost, emergency priority, fairness, and capacity → admit / defer / isolate / reject.

### Architectural principles
- **Go gateway stays in control.** ML never receives every request as a hard dependency.
- **ML is advisory.** It has no independent authority to reject first-contact emergency requests.
- **Fail safe.** Any supporting component failure falls back to deterministic policy.
- **Admission-time features only.** Nothing measured post-execution feeds admission.
- **Everything auditable.** Every decision records a reason code.

## 5. Component specifications

| Component | Responsibility | Tech |
|---|---|---|
| Request gateway | gRPC intake, validation, idempotency, metadata | Go |
| Deterministic protection | Global/source/group/queue limits, reserve | Go |
| Feature extractor | Admission-time request and traffic features | Go |
| ML service | Behaviour classification, cost regression | Python, FastAPI |
| Admission controller | Final decision + reason code | Go |
| Scheduler | Fair worker allocation across classes | Go |
| Worker pools | Execute requests with cancellation | Go |
| Resource tracker | Reservations, completion, ghost-work accounting | Go |
| Event ledger | Decisions and execution records | PostgreSQL |
| Monitoring | Metrics | Prometheus |
| Dashboard | Live status, experiments, results | React |
| Traffic generator | Labelled workloads | Go |

### 5.1 Request gateway
- gRPC server bound to `127.0.0.1` by default.
- Validates schema, size limits, deadline presence (default deadline applied if missing).
- **Idempotency:** `request_id` + client token; duplicates return the original outcome and never create duplicate work.
- Attaches metadata: arrival timestamp, source identity, method, size, deadline.

### 5.2 Deterministic protection layer
- **Global:** max in-flight, max queue depth.
- **Source/group:** per-identity rate and concurrency; per-group aggregate caps.
- **First-contact reserve:** a fixed fraction of workers/queue slots only claimable by first-contact identities, with its own rate limit per group and a global cap (so mass identity creation cannot drain it).
- Output: hard-limit verdict (`ok` / `limit_exceeded:<which>`) plus current pressure signals.

### 5.3 Feature extractor
Computed from state available at arrival (sliding windows kept in memory):

| Group | Features |
|---|---|
| Request behaviour | Request rate, interarrival time, concurrency |
| Request properties | Method, size, operation complexity class |
| Client behaviour | Retry ratio, prior request count, timeout history |
| Resource conditions | Active workers, queue utilisation |
| Deadline | Client deadline |

Excluded: raw IPs, ground-truth identity/labels, anything post-execution.

### 5.4 ML service
See §9. Called with a strict timeout (default budget a few ms, tunable); on timeout/error the fallback applies.

### 5.5 Admission controller
See §7. Pure function of (hard-limit verdict, risk, cost, pressure, emergency eligibility, reserve state) → decision + reason.

### 5.6 Scheduler and workers
- Separate worker pools or weighted shares per class (normal / emergency / first-contact / isolated).
- Isolated pool: small, low-priority, so suspicious-but-uncertain traffic cannot starve others.
- Every task runs with a cancellable context tied to the client deadline.

### 5.7 Resource tracker
See §10.

### 5.8 Event ledger
Append-only records of every decision and execution outcome (§11). Written asynchronously through a bounded buffer so the database can never block the request path.

## 6. Request lifecycle

1. **Receive** — gateway validates, deduplicates by idempotency key.
2. **Protect** — deterministic layer checks hard limits and reserve state.
3. **Extract** — feature vector built.
4. **Assess** — bounded ML call returns class probabilities + predicted cost. On failure → fallback values (`risk=unknown`, `cost=method-default`).
5. **Decide** — admission controller outputs admit/defer/isolate/reject + reason code.
6. **Execute** — if admitted, a worker slot and resource reservation are taken; work runs under a deadline-bound context.
7. **Complete / cancel** — completion or cancellation releases reservation; actual cost recorded.
8. **Record** — ledger event + metrics emitted.

Latency target: admission overhead small relative to request cost (measured as "admission overhead" in §18).

## 7. Admission policy

### 7.1 Inputs
1. Hard-limit verdict
2. Risk score and class probabilities (or `unknown`)
3. Predicted cost
4. Worker utilisation and queue pressure
5. Emergency eligibility
6. Source/group limits state
7. First-contact reserve availability

### 7.2 Decisions
| Decision | Meaning |
|---|---|
| Admit | Run now in the appropriate pool |
| Defer | Queue with bounded wait; may later admit or expire |
| Isolate | Run in the constrained isolation pool at low priority |
| Reject | Fast refusal with retry-after hint |

### 7.3 Decision rules (illustrative order; thresholds tunable)
1. Hard global limit exceeded → **reject** (reason `GLOBAL_LIMIT`).
2. **First-contact emergency request** and reserve available → **admit via reserve**; ML cannot reject it. Only deterministic abuse limits (per-group first-contact cap, malformed request) can.
3. Source over its rate/concurrency limit → **defer or reject** by pressure (`SOURCE_LIMIT`).
4. High risk **and** high predicted cost → **isolate** or **reject** by pressure.
5. High risk, low cost → **defer/isolate**.
6. Low risk → **admit**, cost-aware under high pressure (cheap requests admitted ahead of expensive ones).
7. ML unavailable or uncertain → **conservative deterministic policy** (rules 1–3 plus pressure-based cost defaults).

Every decision stores: decision, reason code, inputs snapshot, model version, policy version.

### 7.4 Policy invariants (tested)
- ML output alone never rejects a first-contact emergency request.
- Reserve capacity cannot be consumed by non-first-contact traffic.
- No decision depends on ML availability for correctness.
- Same inputs + same policy version → same decision (deterministic, testable).

## 8. Identity and first-contact model

This must be fixed before implementing the reserve.

- **Identity token:** a device/session token issued by the service at first contact (alternative: phone number or IP + fingerprint; choose one and record in methodology).
- **First-contact:** token not previously seen by the registry.
- **Cost of new identities:** token issuance is rate-limited per group (e.g. per network prefix / coarse group), and total first-contact reserve has a global cap.
- **Source group:** a controlled grouping used for fairness and group limits (in experiments, assigned by the generator; in the gateway, derived from coarse network/context).
- **Known limitation:** unverified identities can be fabricated. Experiments include an attacker that mass-creates identities to measure reserve drain.

## 9. ML subsystem

### 9.1 Models
| Model | Type | Output | Algorithms |
|---|---|---|---|
| A — Behaviour classifier | Classification | P(NORMAL_LEGITIMATE), P(EMERGENCY_LEGITIMATE), P(MALICIOUS) | Random Forest (baseline), XGBoost (comparison) |
| B — Cost predictor | Regression | Predicted CPU time (ms) | Random Forest Regressor, XGBoost Regressor |

Two models because suspicion and cost are different problems: legitimate emergency requests can be expensive; malicious ones can be cheap.

### 9.2 Serving
- FastAPI service, model loaded at start, versioned artifacts.
- Endpoint returns probabilities, predicted cost, model version.
- Gateway call has a strict timeout and circuit breaker; breaker open → fallback for a cooldown period.
- Optional later optimisation: export model for in-process inference in Go if latency/availability demands.

### 9.3 Training pipeline
```
Raw labelled logs → cleaning + feature engineering → grouped split by run/seed
→ train RF / XGBoost → validate + threshold selection
→ final evaluation on untouched test runs → export + integrate
```

### 9.4 Splitting (avoid leakage)
- Split **by experiment run / seed / time period**, not by row.
- Initial split 70 / 15 / 15 (train / validation / test); test runs untouched until model selection ends.
- **Held-out attack type:** at least one attack pattern absent from training, evaluated only at test.

### 9.5 ML evaluation
- Classification: precision, recall, F1, confusion matrix, false-positive rate (legit flagged malicious), false-negative rate, inference latency.
- Cost model: MAE, RMSE, error per request type.
- Priority is low false positives on legitimate emergency traffic, not raw accuracy.
- Report degradation against the adaptive (emergency-imitating) attacker.

### 9.6 Rules
- Never use raw IPs or ground-truth identity as features.
- Never use post-execution measurements (e.g. actual CPU time) as features; they are targets/evaluation only.
- A prediction is never proof of malice.

## 10. Resource accounting and completion-aware execution

### 10.1 Reservation lifecycle
`reserved → running → (completed | cancelled | timed_out | orphaned) → released`

- On admit: reserve a worker slot and predicted cost (or class default).
- On completion/cancel: release, record actual CPU time and wall time.
- Reservation expiry via **watchdog** if no completion event arrives within a bound.

### 10.2 Ghost work
Work consuming resources after the client has timed out or disconnected.

- Detect client cancellation via gRPC context.
- Propagate cancellation to workers; workers check cancellation at defined points (cooperative cancellation).
- Watchdog force-terminates tasks exceeding a hard ceiling.
- **Ghost-work ratio** = orphaned resource-seconds / total resource-seconds.

### 10.3 Accounting correctness
- Tracked usage compared against independently measured usage (OS/container metrics).
- **Accounting error** = difference between tracked and independently measured.
- Invariant tests: reservations never go negative; every reservation is eventually released; total reserved ≤ capacity.

## 11. Data model and event ledger

PostgreSQL tables (indicative):

| Table | Key fields |
|---|---|
| `runs` | run_id, scenario_id, seed, config_hash, git_commit, started_at, ended_at |
| `requests` | request_id, run_id, source_group, grpc_method, request_size, deadline_ms, arrived_at, label (generator only) |
| `features` | request_id, interarrival_ms, request_rate, concurrency, retry_ratio, prior_request_count, active_source_count, queue_util, active_workers |
| `decisions` | request_id, decision, reason_code, risk, class_probs, predicted_cost, model_version, policy_version, decided_at |
| `executions` | request_id, started_at, finished_at, completion_status, actual_cpu_ms, orphaned_ms |
| `models` | model_id, type, algorithm, metrics, training_run_ids, created_at |

Rules:
- Append-only for decisions and executions.
- `label` exists for training/evaluation only; never exposed to the policy path.
- Writes are buffered and asynchronous; ledger failure degrades logging, not admission.
- Optional tamper-evidence: hash-chain decision records for the audit view.

## 12. Interfaces

### 12.1 gRPC (client → gateway), illustrative
```proto
service Rescue {
  rpc SubmitRequest(RescueRequest) returns (RescueResponse);
  rpc UpdateRequest(UpdateRequestMsg) returns (RescueResponse);
  rpc GetInfo(InfoRequest) returns (InfoResponse);
  rpc ReportPerson(ReportMsg) returns (RescueResponse);
}
message RescueRequest {
  string request_id = 1;   // idempotency key
  string identity_token = 2;
  string method_hint = 3;
  bytes  payload = 4;
  int32  deadline_ms = 5;
}
message RescueResponse {
  string request_id = 1;
  Status status = 2;       // OK, DEFERRED, REJECTED, ...
  int32  retry_after_ms = 3;
  string reason_code = 4;
}
```

### 12.2 Gateway → ML (HTTP/JSON)
`POST /v1/assess` — body: feature vector; response: class probabilities, predicted cost, model version. Hard timeout on the caller side.

### 12.3 Dashboard API
HTTP/WebSocket from gateway or a thin API layer: live metrics stream, decision log queries, experiment control and results export (CSV/JSON).

### 12.4 Metrics
Prometheus endpoint exposing: request counts by decision, queue length, active workers, latency histograms, ML call latency/failures, reserve usage, ghost-work seconds, ledger buffer depth.

## 13. Dataset and traffic generator

### 13.1 Two data sources
1. **Public datasets** (CIC-DDoS2019, CIC-IDS2017, UNSW-NB15): background and optional external feature exploration only. They are network-flow data and do not describe gRPC application behaviour; cite and follow their licences.
2. **Custom RESCUE dataset (core):** generated against your own local gateway.

### 13.2 Client types
| Type | Behaviour |
|---|---|
| Normal legitimate | Normal rate, realistic sizes, ordinary cost |
| Emergency legitimate | Bursts, first-time users, retries on poor connectivity, urgent requests |
| Malicious | Repeated expensive requests, many identities, high rate, timeout-inducing workloads |
| Adaptive malicious (stress) | Imitates emergency timing/mix to evade detection |

Include **multiple attack patterns** (not one), plus at least one held out for testing.

### 13.3 Scenarios
| ID | Legit | Malicious | Tests |
|---|---|---|---|
| S1 | 100% | 0% | Normal operation |
| S2 | 100% | 0% | Emergency flash crowd |
| S3 | 80% | 20% | Mixed traffic |
| S4 | 60% | 40% | Heavy attack pressure |
| S5 | 50% | 50% | Severe contention |
| S6 | 80% | 20% | First-contact users mixed with attacks |
| S7 | 80% | 20% | Expensive requests and timeouts |
| S8 | 100% | 0% | Poor connectivity and retries |
| S9 | 80% | 20% | Adaptive attacker imitating emergency users |
| S10 | 80% | 20% | Mass identity creation (reserve drain) |

Percentages are workload settings, not estimates of real-world attacker share.

### 13.4 Row schema (one row per request)
`request_id, scenario_id, run_id, source_group, grpc_method, request_size, interarrival_ms, request_rate, concurrency, deadline_ms, retry_ratio, prior_request_count, active_source_count, estimated_cost, actual_cpu_time, completion_status, label`

- Labels: `NORMAL_LEGITIMATE`, `EMERGENCY_LEGITIMATE`, `MALICIOUS`, assigned **by the generator**, never inferred from model features.
- `actual_cpu_time` and `completion_status` are post-execution: targets/evaluation only.

### 13.5 Volume
Initial engineering target ≈100,000 rows (e.g. 40k normal / 30k emergency / 30k malicious), then add diversity across rates, cost distributions, seeds and source patterns. Diversity matters more than row count; verify result stability across seeds.

### 13.6 Generator safety
- Target allow-list: refuses any non-loopback / non-lab address.
- Config caps: max request rate, max duration.
- Auto-abort on host CPU/memory thresholds.
- Seeded randomness for reproducibility.

### 13.7 Dataset card
`docs/dataset-card.md` must record: name/version, purpose, generation method, hardware/OS, generator version, request types, legit/malicious definitions, labelling method, class counts, feature definitions, missing-value handling, split, limitations, licence/redistribution.

## 14. Observability and dashboard

### 14.1 Monitoring
- Prometheus scrapes gateway, ML service, generator.
- Optional Grafana only if time permits; React + Prometheus is sufficient.
- Track generator's own CPU so a saturated generator is detected (it invalidates results).

### 14.2 Dashboard pages
| Page | Content |
|---|---|
| Overview | Incoming/successful/rejected, worker utilisation, queue, status |
| Traffic intelligence | ML predictions, confidence, estimated cost, suspicious patterns |
| Admission decisions | Admit/defer/isolate/reject with reason codes |
| Resource monitoring | Workers, reservations, CPU, completed/cancelled work, ghost-work ratio |
| Experiment lab | Configure scenarios, run, compare policies, export CSV/JSON |
| Results and audit | Charts, experiment history, model versions, decision records |

Minimum viable version if time is short: Overview, Admission decisions, Experiment results (three pages).

### 14.3 Demonstration sequence
1. Start RESCUE. 2. Normal traffic. 3. Emergency flash crowd. 4. Controlled malicious traffic. 5. Show protection of legitimate traffic. 6. First-contact user. 7. Client timeout while work continues. 8. Show resource accounting handling it. 9. Baseline vs RESCUE. 10. Export results.

## 15. Failure modes and degradation

| Failure | Expected behaviour |
|---|---|
| ML service down/slow | Circuit breaker opens; deterministic policy with default costs; alert shown |
| Database unavailable | Buffer then drop non-critical logs; admission unaffected; counter of dropped events |
| Worker exceeds expected time | Watchdog cancels at hard ceiling; reservation released; counted as orphaned |
| Client disconnects mid-execution | Cancellation propagated; partial work accounted |
| Duplicate request | Idempotency returns original outcome |
| Queue full | Fast reject with retry-after; reserve still honoured for first-contact |
| Metrics backend down | Gateway continues; metrics dropped |

Design principle: no supporting component may take the gateway down.

## 16. Safe local testing (protecting the host PC)

Traffic is self-generated on your machine, so the risk is **self-inflicted resource exhaustion**, not external attack.

### 16.1 Isolation
- Run everything in Docker Compose (or WSL2/VM) with hard limits:

```yaml
services:
  gateway:           { cpus: "2.0", mem_limit: 1g }
  ml-service:        { cpus: "1.0", mem_limit: 1g }
  postgres:          { cpus: "1.0", mem_limit: 1g }
  traffic-generator: { cpus: "2.0", mem_limit: 1g }
```
- Keep total limits ≤ ~60–70% of host CPU and RAM.
- Pin generator and gateway to different cores (`cpuset`) so the generator is not starved by the server.

### 16.2 Make the server small on purpose
Overload is relative to capacity. Use a small worker pool (e.g. 4–8) and **simulated cost** (controlled CPU burn/sleep of known duration) so 1.5× capacity needs only modest traffic.

### 16.3 Network containment
- Bind gateway to `127.0.0.1`; publish Docker ports as `127.0.0.1:PORT:PORT`.
- Use an internal Docker network between containers.
- Generator refuses non-local targetsaa.

### 16.4 Load procedure
1. Smoke test at very low rate.
2. Ramp 0.5× → 0.8× → 1.0× → 1.2× → 1.5× of **measured** capacity.
3. Abort if sustained host CPU > ~85%, RAM > ~80%, or swap grows.
4. Warm-up before measuring; fixed power plan; close other apps; same settings for all runs.
5. Run short/few-seed experiments during development; full runs only at the end.

### 16.5 Capacity measurement
Find saturation experimentally: increase rate against the FIFO baseline until latency/success degrades; record that as 1.0× capacity for the hardware and worker count in use.

### 16.6 Pre-run checklist
- [ ] Gateway bound to localhost
- [ ] Docker CPU/memory limits set
- [ ] Rate and duration caps set
- [ ] Auto-abort configured
- [ ] Monitoring open
- [ ] Work saved, other apps closed
- [ ] First run is a small test

## 17. Testing strategy

### 17.1 Unit
Intake validation; idempotency; source registry; admission (admit/defer/isolate/reject); first-contact reserve; worker allocation/release; cancellation; resource ledger correctness; ML service prediction and timeout.

### 17.2 Integration
Gateway↔ML; gateway with ML unavailable; controller↔workers; tracker receiving completion events; ledger matches actual decisions; dashboard shows real metrics.

### 17.3 Load and stress
Load levels 0.5×, 0.8×, 1.0×, 1.2×, 1.5× of measured capacity; vary rates, worker counts, cost distributions, mixed traffic, first-contact bursts, timeout-heavy traffic, changing identities.

### 17.4 Failure injection
Kill/slow ML; drop DB; overrun workers; client disconnects; duplicate requests; fill queue.

### 17.5 Property/invariant tests
Policy invariants (§7.4); resource invariants (§10.3); determinism of policy for fixed inputs.

## 18. Experiment design and metrics

### 18.1 Configurations (identical workload, hardware, workers, seeds)
| ID | Configuration |
|---|---|
| E0 | Basic FIFO gateway |
| E1 | FIFO + global capacity limits |
| E2 | FIFO + per-source rate/concurrency limits |
| E3 | Deterministic emergency-aware RESCUE |
| E4 | RESCUE + ML classification |
| E5 | RESCUE + ML + cost prediction |
| E6 | Full RESCUE with completion-aware resource protection |

Baselines receive equal tuning effort.

### 18.2 Metrics
| Metric | Definition |
|---|---|
| Legitimate success rate | Successful legitimate / offered legitimate × 100 |
| Emergency success rate | Successful emergency / offered emergency × 100 |
| First-contact success rate | Successful first-contact / offered first-contact × 100 |
| False-positive rate | Legitimate classified malicious / all legitimate × 100 |
| Attack detection recall | Malicious correctly classified / all malicious × 100 |
| Ghost-work ratio | Orphaned resource-seconds / total resource-seconds × 100 |
| p95/p99 latency | Request latency percentiles |
| Admission overhead | Time added by admission processing |
| Accounting error | Tracked vs independently measured usage |

**Success** = completed within the client deadline.

### 18.3 Statistics
- ≥ 10 independent seeds per configuration.
- Report mean, variability, confidence intervals.
- Paired comparisons across matched workloads.
- Report results for the adaptive-attacker scenario with and without ML, to show deterministic layers still help.

### 18.4 Planned figures (generated only from real runs)
Legitimate success comparison; ML confusion matrix; success vs load; resource consumption; first-contact success; ghost-work comparison; p95/p99 latency.

## 19. Reproducibility and research integrity

Preserve: raw logs, processed CSVs, experiment configs, random seeds, model versions, code commit hashes, evaluation scripts. Provide one command to rerun an experiment from config.

Avoid:
1. Training/testing on rows from the same run.
2. Post-execution features at admission time.
3. A single simple attack pattern.
4. Treating all new users as suspicious.
5. Reporting ML accuracy without gateway-level results.
6. Claiming synthetic traffic represents all real attackers.
7. Testing against services you do not own.
8. Invented or cherry-picked results.

Frame the central claim as **"improves legitimate availability under uncertainty,"** not "detects attackers."

### Flash crowd vs attacker: what can and cannot be distinguished
Volume alone cannot separate them. Behavioural signals can help: request mix (natural vs concentrated on expensive endpoints), timing (irregular vs machine-paced), session flow, retry behaviour (backoff vs aggressive), payload variety, per-request cost, and group dynamics (gradual ramp vs synchronised start). A sophisticated attacker mimicking these may be indistinguishable; the design therefore relies on reserve capacity, cost-aware admission and per-source limits so damage is bounded even when classification fails.

## 20. Ethics and legal

- Attack traffic only against your own system on localhost/private lab.
- No real personal or victim data.
- Cite and follow public-dataset terms (CIC-DDoS2019: cite dataset and paper; CIC-IDS2017: cite and verify current download terms; UNSW-NB15: academic research use unless permission obtained).
- Third-party captures only with permission/licence.
- Prototype only; no guarantee of protection against real attackers.

## 21. Repository layout

```
RESCUE/
├── gateway/
│   ├── cmd/
│   ├── internal/
│   │   ├── intake/        # gRPC, validation, idempotency
│   │   ├── admission/     # policy engine, reason codes
│   │   ├── attribution/   # identity, source registry, features
│   │   ├── scheduler/
│   │   ├── workers/
│   │   ├── resources/     # reservations, ghost-work accounting
│   │   └── audit/         # ledger writer
│   └── tests/
├── ml/
│   ├── data/{raw,processed,external}/
│   ├── training/
│   ├── evaluation/
│   ├── models/
│   └── api/               # FastAPI service
├── traffic-generator/
│   ├── normal/  emergency/  attack/  scenarios/
├── experiments/
│   ├── configs/  results/  analysis/  scripts/
├── dashboard/             # React
├── docs/
│   ├── architecture.md
│   ├── methodology.md
│   ├── dataset-card.md
│   └── research-results.md
└── docker-compose.yml
```

## 22. Roadmap

| Phase | Work | Deliverable |
|---|---|---|
| 1 | Research spec, assumptions, methodology | Research specification |
| 2 | Stabilise existing gateway, measure capacity | Baseline benchmark |
| 3 | Deterministic emergency admission + first-contact reserve | RESCUE without ML |
| 4 | Completion-aware resource management | Resource-protection engine |
| 5 | Traffic generator + labelled dataset | RESCUE dataset |
| 6 | Train and evaluate ML | ML service |
| 7 | Integration + dashboard | Complete prototype |
| 8 | Experiments and analysis | Final evaluation |

Order of work: freeze spec → audit existing Go code → design generator → build dataset → deterministic RESCUE → ML → integrate and evaluate.

**Scope control:** deterministic RESCUE (phases 2–4) is a complete project on its own; ML (phase 6) and dashboard polish are layered on top. Cut Grafana and reduce dashboard pages first if time is short.

## 23. Risks and limitations

| Risk / limitation | Mitigation |
|---|---|
| Circular ML evaluation (own generator, own labels) | Multiple attack types, held-out attack, adaptive attacker, state limitation |
| Identity fabrication drains reserve | Group caps, global reserve cap, S10 experiment |
| Emergency flag abuse | Server-side inference of emergency status; abuse scenario |
| Single-machine results may not generalise | State scope; vary worker counts |
| Generator/server CPU contention | Core pinning, monitor generator CPU |
| Scope too large | Phase order; cut optional components |
| ML latency/availability | Strict timeout, circuit breaker, fallback |
| Cost model mismatch with real workloads | Simulated costs documented; vary distributions |

## 24. Glossary

- **Flash crowd:** sudden legitimate traffic surge.
- **Application-layer DoS:** attack using valid application requests to exhaust resources.
- **First-contact user:** identity not previously seen by the system.
- **Ghost work:** resource use continuing after the client has timed out or disconnected.
- **Admission control:** deciding whether, when and how to run a request.
- **Reserve:** capacity set aside for first-contact legitimate users.
- **Isolation pool:** constrained worker pool for suspicious-but-uncertain requests.
- **Reason code:** recorded explanation for each admission decision.
