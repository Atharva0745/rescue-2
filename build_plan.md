# RESCUE-EA — Stage-by-Stage Build Plan

Companion to `architecture.md`. Each stage has a goal, tasks, deliverables, **exit criteria** (do not move on until met), tests, and risks.

> Durations are rough estimates for a small team working part-time. Adjust to your deadline. Numeric thresholds are tunable defaults, not measured results.

## Overview

| Stage | Name | Est. | Output |
|---|---|---|---|
| 0 | Setup and specification freeze | 1 wk | Repo, methodology, decisions |
| 1 | Audit, baseline gateway, capacity measurement | 1.5 wk | E0 baseline + measured capacity |
| 2 | Simulated workload and safe load generator v0 | 1.5 wk | Generator with safety caps |
| 3 | Deterministic protection layer | 1.5 wk | E1, E2 |
| 4 | Emergency-aware admission and first-contact reserve | 2 wk | E3 (RESCUE without ML) |
| 5 | Completion-aware execution | 2 wk | Ghost-work control |
| 6 | Event ledger and observability | 1 wk | Metrics + audit trail |
| 7 | Dataset generation | 1.5 wk | Labelled dataset + dataset card |
| 8 | ML training and evaluation | 2 wk | Models A and B |
| 9 | ML integration and fallback | 1.5 wk | E4, E5 |
| 10 | Dashboard | 2 wk | React operator UI |
| 11 | Full experiments and analysis | 2 wk | E0–E6 results |
| 12 | Report and demonstration | 2 wk | Final report + demo |

**Minimum viable project (MVP) cut line:** Stages 0–6 plus a trimmed Stage 11 (E0, E1, E2, E3, E6) is a complete, defensible project. Stages 7–10 add ML and the dashboard. If time runs short, cut Grafana and reduce the dashboard before cutting anything in Stages 3–6.

---

## Stage 0 — Setup and specification freeze

**Status: DECISIONS FROZEN — baseline commit `96452ac` tagged `stage1-2-capacity-baseline`**

**Goal:** Remove ambiguity before writing code.

**Tasks**
1. Create the repo with the layout in `architecture.md` §21; set up Git branching and a commit-hash stamp for every run.
2. Set up tooling: Go modules, protobuf/gRPC codegen, Python venv, Docker Compose skeleton, linters, CI (build + unit tests).
3. Write `docs/methodology.md` with the assumptions table (ID, assumption, why reasonable, risk, how tested).
4. **Decide and record:**
   - Identity model (device token vs session vs phone vs IP+fingerprint) and cost of creating new identities.
   - How "emergency" is determined (endpoint + server-side signals, not only user-declared).
   - Fairness definition (per source, per group, or per first-contact user).
   - Numeric targets (e.g. legitimate success target, false-positive ceiling, ghost-work ceiling).
   - Definition of "success" = completed within deadline.
5. Define request types (e.g. report location, request rescue, check info, update request) and a cost class for each.

**Deliverables:** repo, `methodology.md`, decisions log, request-type table.

**Exit criteria:** The four decisions in step 4 are written down and agreed by the team.

**Decision record:** `docs/methodology.md` v1.0 freezes identity/first-contact, emergency
eligibility, fairness, success, cost classes, and numeric evaluation targets.

**Risks:** Skipping identity/emergency decisions forces rework in Stage 4.

---

## Stage 1 — Audit, baseline gateway, capacity measurement

**Status: IMPLEMENTED — corrected 10 req/s capacity baseline and 1.5× responsiveness verified; Docker/cgroup memory enforcement unavailable**

**Goal:** Know exactly what exists and what "capacity" means on your PC.

**Tasks**
1. Audit the existing Go code: list what works (gateway, workers, admission, resource accounting) and what is broken or missing. Record in `docs/audit.md`.
2. Build/stabilise the **E0 baseline**: plain FIFO gateway, fixed worker pool, bounded queue.
3. Implement the **simulated backend**: handlers that burn a controlled amount of CPU (or sleep) per request type, so cost is known and repeatable. Make the worker pool small (e.g. 4–8) so overload needs only modest traffic.
4. Add minimal metrics (requests, latency, queue length, active workers).
5. **Measure capacity experimentally:** raise request rate against E0 until latency/success degrades; record the saturation rate for your hardware and worker count. This defines 1.0× for all later load levels.
6. Bind gateway to `127.0.0.1`; set Docker CPU/memory limits (total ≤ ~60–70% of host).

**Deliverables:** audit report, E0 gateway, measured capacity figure and the procedure that produced it.

**Exit criteria:** Capacity measurement is repeatable (re-running gives similar saturation point); host stays responsive at 1.5× load.

**Tests:** FIFO ordering, queue bound, worker pool release, graceful overload.

**Risks:** Generator and server competing for CPU. Pin them to different cores from the start.

**Completed evidence**
- `docs/audit.md` records the pre-implementation audit.
- `gateway/cmd/rescue-gateway/main.go` implements the E0 loopback gateway.
- `gateway/internal/scheduler/fifo.go` implements the bounded FIFO fixed-worker pool.
- `gateway/internal/simulated/backend.go` implements repeatable simulated work.
- `gateway/internal/metrics/metrics.go` provides minimal gateway metrics.
- `docs/capacity.md` records the WSL2 capacity measurement procedure and results.
- Corrected one-worker, 100 ms capacity tests with unique request IDs place 1.0× at 10 requests/s; repeat runs show the latency knee above that rate. The former 40 requests/s reference was invalidated because benchmark request IDs repeated across load levels.
- Unit tests cover FIFO order, queue bounds, worker release, and work cancellation.
- `go test ./...` passes under WSL.
- `docs/stage1_2_verification.md` records the new 15 requests/s 1.5× run: all 75 requests completed, host probe had no failures, and CPU peaked at 68.75%.
- WSL exposes 2 virtual CPUs and about 2.8 GiB RAM, but no readable cgroup CPU/memory quota files; Docker is unavailable. Memory-limit binding remains untested.

---

## Stage 2 — Simulated workload and safe load generator v0

**Status: COMPLETED — S2/S3 full-duration matrices verified at 0.5×–1.5× of corrected capacity**

**Goal:** A trustworthy, safe way to create load and labelled traffic.

**Tasks**
1. Build the Go traffic generator with three client types: normal legitimate, emergency legitimate, malicious (simple version).
2. Seeded randomness; scenario config files (YAML/JSON) for rate, duration, mix, cost distribution.
3. **Safety features (mandatory):**
   - Target allow-list that refuses non-loopback/non-lab addresses.
   - Max request rate and max duration caps.
   - Auto-abort when host CPU > ~85%, RAM > ~80%, or swap grows.
   - Clean Ctrl+C cancellation.
4. Generator logs every sent request with the generator-assigned ground-truth label.
5. Monitor generator CPU; flag runs where the generator itself saturates.
6. Implement scenarios S1, S2, S3 first; add S4–S10 later.

**Deliverables:** generator v0, scenario configs, safety test results.

**Exit criteria:** Same seed produces the same request sequence; abort and target-refusal both verified by tests.

**Tests:** Seed reproducibility; allow-list rejection; rate cap enforcement; abort trigger.

**Completed evidence**
- `traffic-generator/cmd/traffic-generator/main.go` implements the Go generator.
- `traffic-generator/internal/workload/generator.go` assigns seeded labels and request sequences.
- `traffic-generator/scenarios/s1.json`, `s2.json`, and `s3.json` define S1–S3.
- Loopback allow-list, request-rate/duration caps, host threshold checks, and Ctrl+C cancellation are implemented.
- JSONL ground-truth logging is implemented.
- Unit tests cover seed reproducibility, target refusal, rate/duration caps, and abort thresholds.
- S1 completed successfully against loopback in WSL.
- The generator now dispatches at the configured rate with a 64-request in-flight cap, runs a host-safety preflight before dispatch, and explicitly aborts on concurrency saturation.
- A 0% RAM threshold was verified to abort before sending any request.
- The capacity benchmark now gives unique request IDs by run and level; a regression test prevents reusing IDs across repeated measurements.
- With the corrected one-worker profile, full 10-second S2/S3 runs completed at 5, 8, 10, 12, and 15 requests/s. All requests returned HTTP 200; host probes recorded no failures and generator CPU stayed below 1.3%.
- S2/S3 trials at 40 requests/s under the former four-worker profile auto-aborted at 94.9%/86.9% host CPU. They are historical and are not used in the rescaled matrix.
- See `docs/stage1_2_verification.md` for probe measurements, raw result names, and excluded invalid/interrupted attempts.

---

## Stage 3 — Deterministic protection layer

**Status: IMPLEMENTED — S1–S3 matched results recorded; S4–S5 configs and an S5 wiring pilot exist, matched E1/E2 evaluation pending**

**Goal:** Basic protection with no ML (configurations E1 and E2).

**Tasks**
1. **Intake:** schema validation, size limits, default deadlines.
2. **Idempotency:** `request_id` keyed store; duplicates return the original outcome and never create duplicate work.
3. **Global limits:** max in-flight and queue depth → fast reject with retry-after.
4. **Source registry:** track per-identity and per-group request rate and concurrency in sliding windows.
5. **Source/group limits:** rate and concurrency caps (E2).
6. Define and emit reason codes (`GLOBAL_LIMIT`, `SOURCE_LIMIT`, `QUEUE_FULL`, `DUPLICATE`, ...).
7. Run E1 and E2 against S1–S5 and record results. For S4–S5, use 10/12/15 requests/s
   (1.0×/1.2×/1.5× of the measured one-worker, 100 ms reference); calibrate separately
   if the fixed scenario work-cost mix differs materially. Include repeated-source
   behavior so E2's source/group limits are actually exercised.

**Deliverables:** E1 and E2 gateways, first baseline comparison.

**Exit criteria:** E1/E2 results recorded for all scenarios; limits behave as configured under test.

**Tests:** Valid/invalid requests; duplicates; multiple requests from one source; sliding-window correctness; limit boundary cases.

**Risks:** Source limits hurt legitimate emergency groups (many users behind one group). Record this; it motivates Stage 4.

**Completed evidence**
- `gateway/internal/intake/request.go` implements schema, size, deadline, and method validation.
- `gateway/internal/protection/limits.go` implements E1/E2 global, source, and group limits.
- `gateway/internal/protection/idempotency.go` implements duplicate-request outcome storage.
- `gateway/cmd/rescue-gateway/main.go` exposes `e1` and `e2` profiles plus limit flags.
- `docs/stage3.md` records profiles, reason codes, and limits.
- Unit tests cover valid/invalid intake, global/source/group limits, sliding-window expiry, and idempotency.
- HTTP checks verified valid requests, invalid methods, source limiting, and duplicate outcomes.
- The matched matrix includes 30 E1/E2 runs on available S1–S3 scenarios at 5/8/10/12/15
  requests/s, with one seed per scenario. Those configs did not activate E2 rate limits.
  S4/S5 attack configs now exist but their matched E1/E2 runs remain pending; Stage 3 exit
  criteria are not yet met.
- Added calibration-only S4/S5 configs using the architecture's 60/40 and 50/50 mixes with
  S3's 10–40 ms normal and 200 ms malicious cost model. WSL E0-equivalent FIFO measurements
  used one worker, queue 64, disabled source/group limits, bounded rates, and independent
  host probes; see `docs/stage4_matched_results.md` and
  `experiments/results/stage4-capacity-calibration/`.
- The provisional E0 p95-knee points near the 500 ms malicious deadline are 7 req/s for S4
  and 8 req/s for S5; the transition is near 8–9 req/s and S4 is seed-sensitive at 8. This
  is a workload-capacity proxy, not the frozen legitimate-only success target. These points
  do not replace the planned 10/12/15 baseline-normalized matched E1/E2 runs.
- `traffic-generator/scenarios/s4.json` and `s5.json` adopt the calibration cost mixes,
  weighted non-rescue methods, and four repeated malicious identities. One S5 E1/E2/E3
  wiring pilot at 12 req/s is recorded; its measured offered utilization was 1.411 workers,
  above the provisional S5 8 req/s p95-knee point, so it is not a valid effectiveness
  comparison. E2 produced 47 `SOURCE_LIMIT` rejections; full matched S4/S5 runs remain pending.

---

## Stage 4 — Emergency-aware admission and first-contact reserve

**Status: IMPLEMENTED — matched S1–S3 matrix recorded; S5 wiring pilot run; full S1–S10 evaluation pending**

**Goal:** Deterministic RESCUE (E3): the core contribution without ML.

**Tasks**
1. Implement identity registry: issue/recognise tokens, mark first-contact status, rate-limit token issuance per group.
2. Implement **first-contact reserve**: fixed share of workers/queue slots claimable only by first-contact identities, with a per-group cap and a global cap (so mass identity creation cannot drain it).
3. Implement emergency eligibility using the rule decided in Stage 0.
4. Build the **admission controller** as a pure function: inputs → decision (admit/defer/isolate/reject) + reason code + inputs snapshot + policy version.
5. Implement the **isolation pool** (small, low priority) and bounded deferral queue with expiry.
6. Implement cost-aware behaviour under pressure using default per-method costs (replaced by ML in Stage 9).
7. Implement the **conservative fallback policy** (this is also what runs when ML is down later).
8. Run E3 against S1–S10. The generator now supports configurable malicious-method and
   source-pattern mixes while preserving D2 and existing S1–S3 seeded outputs. Attack
   scenarios must exercise observable policy signals (for example expensive non-rescue
   methods, repeated sources, or mass identity creation). Keep S9's `request_rescue` adaptive
   mimic distinct and report it as indistinguishable under frozen D2, not as a test of attack
   detection.

**Deliverables:** E3 gateway, policy specification with all rules and thresholds.

**Exit criteria:** Policy invariants pass (below); first-contact success under S6/S10 is measurably better than E2, and reserve is not drained in S10.

**Invariant tests (must pass)**
- First-contact emergency request is never rejected for a reason other than deterministic abuse limits.
- Non-first-contact traffic cannot consume reserve capacity.
- Same inputs + same policy version ⇒ same decision.
- Total reserved ≤ capacity.

**Risks:** Thresholds tuned on the same scenarios used for evaluation. Tune on a separate set of seeds; evaluate on held-out seeds.

**Completed evidence**
- `gateway/internal/identity/registry.go` issues cryptographically random, group-bound identity tokens and limits issuance per group.
- `gateway/internal/identity/reserve.go` enforces global and per-group first-contact reserve bounds.
- `gateway/internal/scheduler/fifo.go` implements bounded reserve, normal, and isolation lanes that share the worker pool.
- `gateway/internal/admission/controller.go` implements the deterministic pure decision function and a bounded deferral queue with promotion and expiry callbacks.
- `gateway/cmd/rescue-gateway/main.go` adds server-side token issuance, method-only emergency eligibility, reserve/isolation lanes, and the 202/status-poll lifecycle.
- `traffic-generator/cmd/traffic-generator/main.go` can obtain and reuse issued tokens, sends source-group headers, and polls deferred requests to final outcomes.
- The generator accepts weighted non-rescue malicious methods, repeated-source and one-request-per-identity patterns, and a separately labelled `MALICIOUS_RESCUE_MIMIC` behavior for S9. Attacker identities use server-issued tokens partitioned from legitimate token pools; source-pattern configs require 20 tokens per group and stop rather than reusing an exhausted one-shot pool.
- Focused generator tests cover method selection, source separation, one-shot exhaustion, and the unchanged legacy seeded sequence for S1–S3. An S5 pilot at 12 req/s exercised E3's `SOURCE_LIMIT` deferral, but its 1.411-worker offered load exceeded the provisional 8 req/s S5 p95-knee point; it is wiring/overload evidence only. No full S4/S5 matched evaluation or S6–S10 run has been completed.
- `docs/stage4.md` records the identity, emergency, reserve, and policy rules.
- Focused WSL tests pass for token issuance and validation, idempotent pending/final results, lane priority/bounds, and deferral promotion/expiry.
- `go test ./...`, `go test -race ./...`, and `go vet ./...` pass in WSL; the race-enabled deferral/poll pilot reported no data races.
- WSL HTTP integration verified issuance quotas, invalid/group-mismatched token rejection, ignored `X-Emergency`, reserve-pressure deferral/promotion/polling, final idempotency, and expiry.
- A one-second E3 S2 pilot at 5 requests/s with 400 ms work exercised deferral/promotion; all 5 requests completed with final HTTP 200 after generator polling.
- A controlled E3 HTTP test reached `COST_PRESSURE` and verified reserve, normal FIFO, then low-priority isolation execution on the shared worker.
- The 45-run matched E1/E2/E3 matrix covered available S1–S3 scenarios at 5/8/10/12/15
  requests/s. All runs passed request-count and host-probe checks; 14 S3 malicious-labeled
  requests returned 504. See `docs/stage4_matched_results.md` and the archived run data.
- The tested dirty tree and its results are archived after those runs at commit
  `4a1305e02a028e4f381b8290730a2d3d73e5ed48`, branch `stage4-tested-baseline`, and tag
  `stage4-matched-capacity-baseline`. Keep the original run manifests as the contemporaneous
  metadata; every future `summary.csv` row must capture `source_commit` at run start.
- S3's malicious-labeled requests use `request_rescue`, so D2 marks them emergency-eligible.
  The E3 timeouts were deferred first-contact emergency requests; this S3 workload is not
  evidence for or against E3 attack handling or RQ2/RQ5. The recorded S1–S3 runs used the
  legacy `request_rescue` mapping; the new configurable patterns have not yet been used in
  S4–S10 runs.
- S6–S10 scenarios are still absent. S6/S10 reserve-success criteria and the full
  Stage 4 evaluation remain pending; D3 is not estimable at or below 1.0× in these 10-second
  runs.

---

## Stage 5 — Completion-aware execution

**Status: IMPLEMENTED — exit criteria and S7 comparison pending**

**Goal:** Reduce ghost work (preparation for E6).

**Tasks**
1. Tie every task to a context with the client deadline; detect client disconnect/timeout.
2. Make workers **cooperatively cancellable** (check cancellation at defined points in the simulated work).
3. Implement the **resource tracker**: reserve → running → completed/cancelled/timed_out/orphaned → released.
4. **Watchdog:** force-release tasks exceeding a hard ceiling; count them as orphaned.
5. Measure **ghost-work ratio** (orphaned resource-seconds / total resource-seconds) and **accounting error** against independently measured usage (container/OS metrics).
6. Compare E3 (no cancellation) vs E6-without-ML (with cancellation) under timeout-heavy S7.

**Deliverables:** resource tracker, watchdog, ghost-work and accounting-error measurements.

**Exit criteria:** Every reservation is eventually released (no leaks over a long run); ghost-work ratio is measured, not estimated; accounting error is reported.

**Tests:** Client timeout mid-execution; disconnect; worker overrun; reservation never negative; leak test over long run.

**Risks:** Hard to cancel real CPU work mid-flight. Keep simulated work chunked so cancellation points exist, and document this.

**Implementation evidence**
- `gateway/internal/resources/tracker.go` implements bounded reservation accounting and the watchdog lifecycle.
- `gateway/internal/scheduler/fifo.go` starts and finishes tracked jobs and skips already-cancelled work.
- `gateway/cmd/rescue-gateway/main.go` ties client deadlines/disconnects to job cancellation and accounting release.
- `gateway/internal/metrics/metrics.go` exports reservation, orphan, and tracked worker-second metrics.
- `docs/stage5.md` documents accounting units and watchdog limitations.
- Tests cover lifecycle, capacity bounds, cancellation, watchdog expiry, and release-once behavior.
- Simulated CPU work checks cancellation in 2 ms chunks; `TestLongRunningWorkCancelsPromptly` verifies a 10-second task cancels within a 100 ms test bound.
- `docs/stage5.md` clarifies that uncooperative real work cannot be forcibly stopped by Go; it must cooperate with context cancellation.
- Still required: long-run leak test, independently measured OS/container accounting error, and E3 vs cancellation under S7.

---

## Stage 6 — Event ledger and observability

**Status: IMPLEMENTED — PostgreSQL runtime validation pending (Docker unavailable in WSL)**

**Goal:** Evidence for every decision, with no impact on the request path.

**Tasks**
1. PostgreSQL schema: `runs`, `requests`, `features`, `decisions`, `executions`, `models` (see `architecture.md` §11).
2. **Asynchronous ledger writer** with a bounded buffer; on overflow, drop non-critical logs and count drops. Admission must never block on the database.
3. Prometheus metrics: decisions by type, queue length, active workers, latency histograms, reserve usage, ghost-work seconds, ledger buffer depth.
4. Run metadata: seed, config hash, git commit, hardware notes.
5. Export scripts: ledger → CSV/JSON for analysis.

**Deliverables:** ledger, metrics endpoint, export scripts.

**Exit criteria:** Ledger decisions match actual gateway behaviour in a cross-check; killing the database does not affect admission.

**Tests:** Audit events vs actual decisions; DB-down failure test; buffer overflow behaviour.

**Implementation evidence**
- `docs/ledger_schema.sql` defines runs, requests, features, decisions, executions, and models.
- `gateway/internal/ledger/` provides bounded prioritized buffering, JSONL and PostgreSQL sinks, write timeouts, drop/failure accounting, and graceful drain.
- Gateway request decisions and execution outcomes are recorded asynchronously; storage errors do not gate request handling.
- `experiments/scripts/export_ledger.py` exports JSONL events to CSV or JSON.
- `/metrics` exposes decisions, request latency histogram, reserve usage, worker/queue and ledger buffer/drop/write-failure metrics.
- `docker-compose.yml` includes a loopback-only PostgreSQL service, resource caps, health check, and schema initialization.
- Tests cover non-blocking overflow behavior, preservation of critical events, sink failures, timestamp serialization, and ledger metrics.
- WSL JSONL smoke test cross-checked 200 gateway decisions against the 200 decision metric; export produced CSV.
- With PostgreSQL unavailable at `127.0.0.1:1`, 200 S1 requests received responses while ledger write failures were counted.
- PostgreSQL schema initialization and live persistence remain unverified because Docker is unavailable in WSL.

### ★ MVP checkpoint (end of Stage 6)
You now have a working research prototype without ML. Run a trimmed experiment set (E0, E1, E2, E3, E6-no-ML) with several seeds so you have a result even if later stages slip.

---

## Stage 7 — Dataset generation

**Goal:** A labelled, reproducible, application-level dataset.

**Tasks**
1. Extend the generator: multiple attack patterns (e.g. repeated expensive calls, distributed identities, timeout-inducing workloads, slow-and-low), plus the adaptive attacker that imitates emergency timing/mix.
2. **Reserve one attack pattern as held-out** for testing only.
3. Run all scenarios across many seeds, rates, cost distributions and source patterns. Target ≈100,000 initial rows (e.g. 40k normal / 30k emergency / 30k malicious), then add diversity.
4. Store one row per request with admission-time features; keep post-execution fields (`actual_cpu_time`, `completion_status`) separate as targets/evaluation only.
5. Labels come from the generator only.
6. Write `docs/dataset-card.md` (purpose, generation method, hardware/OS, generator version, class counts, feature definitions, missing values, split, limitations, licence).
7. Optional: use CIC-DDoS2019 / CIC-IDS2017 / UNSW-NB15 for background feature exploration only, citing sources and respecting terms.

**Deliverables:** raw logs, processed CSVs, dataset card, split manifest (by run/seed).

**Exit criteria:** Class counts documented; split assigned by run/seed; held-out attack excluded from train/validation.

**Risks:** Circular evaluation (model learns your generator). Mitigate with attack diversity, held-out attack, and honest limitation statements.

---

## Stage 8 — ML training and evaluation

**Goal:** Models A (behaviour) and B (cost) selected on more than accuracy.

**Tasks**
1. Data cleaning and feature engineering; verify no raw IPs, no ground-truth identity, no post-execution features.
2. **Grouped split by run/seed** (≈70/15/15); keep test runs untouched until selection is done.
3. Model A: Random Forest baseline, XGBoost comparison. Model B: RF regressor, XGBoost regressor.
4. Hyperparameter tuning and threshold selection on validation only.
5. Evaluate on test: precision, recall, F1, confusion matrix, **false-positive rate on legitimate emergency traffic**, false-negative rate, inference latency; MAE/RMSE for cost, per request type.
6. Evaluate on the **held-out attack** and the **adaptive attacker**; report degradation honestly.
7. Version and export artifacts; record training run IDs in the `models` table.

**Deliverables:** trained models, evaluation notebook/scripts, metrics report, model cards.

**Exit criteria:** False-positive rate is within the target set in Stage 0; inference latency fits the budget (a few ms, tunable).

**Tests:** Leakage checks (no run appears in more than one split); feature-set audit.

---

## Stage 9 — ML integration and fallback

**Goal:** E4 and E5 inside the gateway, safely.

**Tasks**
1. FastAPI service: `POST /v1/assess` returning class probabilities, predicted cost, model version.
2. Go client with **strict timeout** and **circuit breaker**; fallback to the Stage 4 conservative policy on timeout/error/open breaker.
3. Feed risk (E4) and risk + cost (E5) into the admission controller; keep the invariant that ML alone cannot reject first-contact emergency requests.
4. Record model and policy versions on every decision.
5. Failure tests: kill ML, slow ML, bad model output.
6. Measure admission overhead with and without ML.

**Deliverables:** integrated E4/E5, failure-test report.

**Exit criteria:** With ML killed mid-run, gateway success stays at deterministic-policy level (no collapse); admission overhead measured.

---

## Stage 10 — Dashboard

**Goal:** A real-time operator UI built on real data.

**Tasks (in priority order)**
1. **Overview:** incoming, successful, rejected, worker utilisation, queue, status.
2. **Admission decisions:** admit/defer/isolate/reject with reason codes.
3. **Experiment results:** charts, run history, CSV/JSON export.
4. *(If time)* Traffic intelligence, Resource monitoring (reservations, ghost work), Experiment lab, Audit view.
5. Data via Prometheus/WebSocket for live views and the ledger for history.

**Deliverables:** React dashboard.

**Exit criteria:** Every displayed number comes from real runs; demo sequence (architecture §14.3) can be performed end to end.

---

## Stage 11 — Full experiments and analysis

**Goal:** The research evidence.

**Tasks**
1. Fix the experiment protocol: identical workload, hardware, worker count and seeds for E0–E6; equal tuning effort for baselines.
2. Run load levels 0.5×, 0.8×, 1.0×, 1.2×, 1.5× of measured capacity (ramp slowly; watch host).
3. Run ≥10 independent seeds per configuration, including S9 (adaptive attacker) with and without ML and S10 (mass identity creation).
4. Warm-up before measuring; discard runs where the generator saturated.
5. Compute metrics: legitimate/emergency/first-contact success, false-positive rate, detection recall, ghost-work ratio, p95/p99, admission overhead, accounting error.
6. Statistics: means, variability, confidence intervals, **paired comparisons**.
7. Produce figures only from real data: success vs load, confusion matrix, resource consumption, first-contact success, ghost work, latency.
8. Answer RQ1–RQ5 explicitly, including negative or mixed results.

**Deliverables:** results tables/figures, analysis scripts, one-command reproduction.

**Exit criteria:** Another person can rerun an experiment from its config and commit hash and get consistent results.

---

## Stage 12 — Report and demonstration

**Tasks**
1. Write the report: problem, related work, architecture, assumptions, dataset, ML, experiments, results, limitations, ethics.
2. State the claim as **"improves legitimate availability under uncertainty,"** not "detects attackers."
3. Include limitations: synthetic traffic, generator-assigned labels, single machine, unverified identities, adaptive attacker degradation.
4. Rehearse the 10-step demo; prepare a fallback recording in case of live failure.
5. Freeze: tag release, archive configs, seeds, models, raw logs.

**Deliverables:** final report, demo, archived artifacts.

---

## Cross-cutting rules (all stages)

- **Safety:** localhost only, Docker limits, rate/duration caps, auto-abort, ramp gradually.
- **No leakage:** admission-time features only; split by run/seed.
- **Fail safe:** no supporting component can take the gateway down.
- **Honesty:** never present example or expected numbers as results.
- **Per-stage habit:** write tests alongside code, update `methodology.md`, and tag a commit at each exit criterion.

## Weekly checkpoint template

| Question | Answer |
|---|---|
| Which stage exit criterion did we meet this week? | |
| What is blocked? | |
| Did any assumption change? (update `methodology.md`) | |
| Did we run an experiment? Config + seed + commit recorded? | |
| Is the host safe (limits, caps, monitoring) for next week's runs? | |

## Suggested team split (if more than one person)

| Area | Stages |
|---|---|
| Gateway and policy (Go) | 1, 3, 4, 5, 9 |
| Generator and dataset | 2, 7 |
| ML | 8, 9 |
| Ledger, metrics, dashboard | 6, 10 |
| Experiments and report | 11, 12 |
