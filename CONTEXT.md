# RESCUE-EA Working Context

Last updated: 2026-12-03

## Instructions

- Read this file before beginning any task in this workspace.
- Treat `architecture (1).md` as the architecture baseline and `build_plan.md` as the stage plan.
- Update this file after meaningful work:
  - add completed deliverables and tests,
  - update the current stage and next action,
  - record decisions and changed assumptions,
  - remove completed blockers,
  - note verification commands and results.
- Keep entries factual; do not present expected numbers or example values as measured results.
- Preserve safety constraints: localhost/private lab only, bounded traffic, host limits, and no production emergency claims.

## Project

RESCUE-EA is an emergency-aware, ML-assisted admission-control research prototype.
The goal is to improve legitimate request success under application-layer overload while
protecting first-contact users and reducing ghost work.

## Source Of Truth

- Architecture baseline: `architecture (1).md`
- Stage build plan: `build_plan.md`
- Project context: `CONTEXT.md`

## Current Status

- Status: Stages 1–6 are implemented. The matched E1/E2/E3 matrix is complete for S1–S3; S4/S5 attack configs and E0-equivalent capacity calibration exist, and an S5 E1/E2/E3 wiring pilot is recorded. Full matched S4/S5 evaluation, Stage 4 S6–S10 coverage, Stage 5 exit measurements, and PostgreSQL runtime validation remain pending.
- Current focus: Use the S5 pilot to select a scenario-capacity rate and longer repeated-source run, then extend matched evaluation and define S6–S10 without changing frozen policy decisions.
- MVP target: End of Stage 6 (E0, E1, E2, E3, and E6/no-ML).
- Expected stack: Go gateway, Python/FastAPI ML service, PostgreSQL, Prometheus, React.

## Technology And Architecture

- The Go gateway owns admission and remains operational if ML or supporting services fail.
- Deterministic limits and emergency/first-contact policy run before ML.
- ML is advisory and cannot independently reject first-contact emergency requests.
- Admission features must contain only information available at request arrival.
- Execution is deadline-bound and cancellable.
- Every decision is recorded with a reason code, policy/model version, and relevant inputs.
- The event ledger must be asynchronous and cannot block admission.

## Decisions Still Required

Stage 0 decisions are frozen in `docs/methodology.md` v1.0. Stage 4 implements the
server-issued identity and method-only emergency rules; matched S1–S3 results are recorded,
with full scenario coverage still pending.

## Open Assumptions

- A1: Device-token identity; identity creation must be limited.
- A2: Emergency status uses endpoint plus server-side signals, not only user declaration.
- A3: Legitimate users may retry under poor connectivity.
- A4: Most emergency requests are cheap; a minority are expensive.
- A5: CPU time is the primary scarce resource.
- A6: Generator labels are training ground truth, not real-world truth.
- A7: Initial experiments run on one machine with a fixed worker pool.
- A8: The server can detect client cancellation.
- A9: Success means completed within the deadline.
- A10: S4/S5 configs adopt S3's 10–40 ms normal and 200 ms malicious cost model; the workload-specific 1.0× points remain provisional pending independent capacity repeats.

## Safety Constraints

- Bind services to `127.0.0.1` unless an explicitly isolated private lab is used.
- Refuse non-loopback/non-lab targets in the traffic generator.
- Enforce maximum rate and duration.
- Abort when host CPU/RAM/swap thresholds are exceeded.
- Use Docker CPU and memory limits and ramp load gradually.
- Keep a clean Ctrl+C cancellation path.
- Never present synthetic or example values as experimental results.

## Current Blockers

- Docker is unavailable in WSL; Docker resource enforcement is not verified.
- cgroup v2 is mounted but no readable CPU/memory quota files were found. WSL exposes 2 virtual CPUs and about 2.8 GiB RAM; CPU saturation was deliberately verified, memory exhaustion was not.
- The previous 40 requests/s capacity reference was invalid: benchmark request IDs repeated across rate levels and gateway idempotency reused outcomes. Corrected measurements establish 10 requests/s at one worker; old output files remain for audit only.
- The 45-run matched E1/E2/E3 matrix is recorded for S1–S3 only. S4/S5 have attack configs and E0-equivalent measurements; one S5 E1/E2/E3 pilot at 12 req/s is recorded, but its 1.411-worker offered load is above capacity and is not a matched effectiveness result. S4/S5 matched evaluation and S6–S10 (including S6/S10 reserve criteria) remain missing. The pilot did activate E2 `SOURCE_LIMIT`; earlier S1–S3 identity distributions did not.
- S3 does not test E3 attack handling: its malicious-labeled traffic uses `request_rescue` and is eligible under D2. E3's eight S3 timeouts were deferred first-contact requests, not evidence of attack-detection weakness. Future attacker scenarios must use policy-observable cost, method, source, or identity behavior; keep an adaptive rescue mimic separate.
- The legacy generator mapping remains the default so recorded S1–S3 sequences are unchanged. Optional weighted non-rescue method mixes, repeated-source identities, one-request-per-identity pools, and a distinct rescue-mimic label are implemented. S4/S5 configs use the method mix and repeated-source mode. The S5 pilot confirmed E2 source limiting and E3 source-limit deferral, but the offered load was above the provisional scenario-capacity point.
- The recorded source fingerprint `d8110fbfaae0031c50aa9fb568fff0e515906c531d1968bf6f1247c85420cb79` is present in all 45 manifests, but its generation recipe was not preserved and could not be independently reproduced. The tested dirty tree is archived after the runs at commit `4a1305e02a028e4f381b8290730a2d3d73e5ed48`, branch `stage4-tested-baseline`, tag `stage4-matched-capacity-baseline`; do not attribute that later commit to the runs' original HEAD.
- Future `summary.csv` rows must include `source_commit` from `git rev-parse HEAD` at run start. Do not retroactively alter historical rows to claim the later archival commit.
- The frozen D3 fairness gap is not estimable at or below 1.0× in the 10-second runs: no source group reached 20 first-contact emergency requests. Extend the run or balance group arrivals without changing the frozen threshold.
- Stage 5 long-run leak test, independent OS accounting comparison, and S7 comparison remain pending.
## Work Completed

- Added a Go E0 gateway with a fixed worker pool and bounded FIFO queue.
- Added a cancellable simulated backend for repeatable work durations.
- Added basic accepted/rejected/completed, latency, queue, and active-worker metrics.
- Added unit tests for FIFO order, queue bounds, worker release, and backend cancellation.
- Created a loopback-only Dockerfile and Compose resource limits.
- Added Stage 1 methodology and existing-code audit documents.
- Measured the baseline at 4 workers and queue size 64.
- Added raw capacity benchmark outputs and [docs/capacity.md](docs/capacity.md).
- Added a Go Stage 2 traffic generator with seeded labels and loopback target validation.
- Added S1, S2, and S3 JSON scenario configs.
- Added host CPU/RAM/swap safety checks and unit tests for abort thresholds.
- Verified a loopback S1 run and confirmed the non-loopback target refusal.
- Corrected the traffic generator to pace requests concurrently (64 in-flight cap), preflight host safety before sending, and explicitly abort on generator saturation.
- Verified a 0% RAM threshold aborts before any request is sent.
- Ran S2/S3 pilots at 5 requests/s and complete-duration safe-rate runs at 10 requests/s; all responses were HTTP 200.
- Ran configured S2/S3 at 40 requests/s under host monitoring; both auto-aborted at the CPU threshold. Ran the S1 60 requests/s ramp with a separate host probe; the host CPU guard engaged with no probe failures.
- Added `docs/stage1_2_verification.md` with measured outcomes, limitations, and names of raw logs/probes.
- Found and fixed a capacity-benchmark defect: it reused idempotency keys between rate levels. Request IDs now include a run ID and load-level index, with a regression test.
- Re-measured capacity with one gateway worker and the unchanged 100 ms S1 cost. Two valid runs place 1.0× at 10 requests/s; 12 and 15 requests/s show a clear latency knee.
- Rescaled S1/S2/S3 defaults to 10 requests/s and their request-rate safety cap to 20; the S1 1.5× profile is 15 requests/s.
- Completed full-duration S2 and S3 matrices at 5, 8, 10, 12, and 15 requests/s. All requests returned HTTP 200; independent probes reported no failures.
- Created initial Git commit `96452ac` and tag `stage1-2-capacity-baseline` before beginning Stage 4 alignment.
- Updated Stage 5 simulated work to check cancellation every 2 ms and added a slow-cancellation test; documented that uncooperative goroutines cannot be forcibly stopped.
- Added Stage 3 intake validation, E1/E2 global/source/group limits, reason codes, and idempotency.
- HTTP-verified valid requests, invalid methods, source limits, and duplicate original-outcome behavior.
- Added Stage 4 identity registry, first-contact reserve, deterministic admission controller, deferral queue, and isolation pool.
- HTTP-verified E3 first-contact, known-token, and normal-request behavior.
- Aligned Stage 4 with the frozen policy: cryptographically random group-bound server-issued tokens, issuance quotas, rejection of unissued/mismatched tokens, and `request_rescue`-only emergency eligibility.
- Replaced the shared FIFO scaffolding with bounded reserve/normal/isolation priority lanes on the same worker pool; added promotable deferrals, 202/status polling, final idempotency updates, and expiry.
- Updated the traffic generator to obtain/reuse E3 tokens, send group/source headers, keep tokens out of logs, and poll deferred requests to final outcomes.
- Verified Stage 4 in WSL with Go tests and HTTP integration: issuance quota, invalid/group-mismatched token rejection, ignored `X-Emergency`, reserve deferral/promotion/polling, idempotent final outcomes, and deferred expiry.
- Ran a one-second E3 S2 pilot at 5 requests/s with 400 ms simulated rescue work; it deliberately exercised deferral/promotion and logged 5/5 final HTTP 200 outcomes.
- Verified the isolation route end to end under 0.8 queue/worker pressure; the ledger showed `COST_PRESSURE` and execution followed reserve → normal FIFO → isolation on one shared worker.
- `go test ./...`, `go test -race ./...`, and `go vet ./...` passed in WSL; the race-enabled E3 deferral/poll pilot reported no data races.
- Added Stage 5 resource reservation tracking, completion/cancellation accounting, watchdog cancellation, and worker-resource metrics.
- Added Stage 6 bounded asynchronous ledger, JSONL/PostgreSQL sinks, schema, run metadata, export script, and ledger metrics.
- Verified JSONL event/decision metrics and CSV export in WSL; verified requests continue while PostgreSQL is unreachable.
- Ran the matched E1/E2/E3 matrix: 45 runs, 4,500 offered requests, 4,486 HTTP 200 and 14 S3 malicious-labeled HTTP 504 outcomes. All request-count checks passed; all 45 independent probes had zero failures. See `docs/stage4_matched_results.md` and `experiments/results/stage4-matched/`.
- Calibrated S4/S5 E0-equivalent capacity in WSL using 15 bounded FIFO runs and independent probes (1,900 requests). The calibration-only mixes reuse S3's 10–40 ms normal and 200 ms malicious costs. Provisional p95-knee points near the 500 ms malicious deadline are 7 req/s for S4 and 8 req/s for S5; the knee is near 8–9 req/s, and S4 is seed-sensitive at 8. This is a capacity proxy, not the frozen legitimate-only success target. All normal requests completed, all 504s were malicious-labeled, and all host probes had zero failures. Details and raw files: `docs/stage4_matched_results.md` and `experiments/results/stage4-capacity-calibration/`.
- Preserved the tested Stage 4 tree before attacker-generator changes: branch `stage4-tested-baseline`, commit `4a1305e02a028e4f381b8290730a2d3d73e5ed48`, annotated tag `stage4-matched-capacity-baseline`. WSL `go test ./...` and `go vet ./...` passed before the commit.
- Added opt-in attacker method/source profiles: weighted non-rescue methods, few repeated identities, distributed one-request identities, and a separately labelled S9 rescue mimic. Patterned identities use server-issued tokens partitioned away from legitimate traffic. Focused WSL tests pass, including seeded S1–S3 sequence compatibility; full S4–S10 scenario runs remain pending.

## Measured Stage 1 Baseline

- Host: WSL2 Linux, 2 visible CPUs, 13th Gen Intel(R) Core(TM) i7-13700HX.
- Gateway: 1 worker, FIFO queue size 64.
- Simulated work cost: 100 ms.
- Practical 1.0× capacity: 10 requests/s. Repeated 10 requests/s p95 latency was 0.105–0.107 s; at 12 requests/s it rose to about 1.04 s.
- Previous 4-worker/40 requests/s figures are invalidated due to benchmark request-ID reuse; see `docs/capacity.md`.

## Recent Verification Notes

- Historical 4-worker 60 requests/s ramp auto-aborted at 99% CPU. Under the corrected one-worker profile, the 15 requests/s 1.5× run completed 75/75 requests; the probe had zero failures and CPU max 68.75%.
- WSL reported aggregate CPU utilization up to 100%; cgroup CPU throttling was not reported. This verifies saturation of the visible CPU set, not a configured per-process cgroup quota.
- Current S2/S3 matrices completed 10-second runs at each 0.5×–1.5× load level (5, 8, 10, 12, 15 requests/s), all HTTP 200; probes reported zero failures and generator CPU stayed below 1.3%.
- Matched E1/E2/E3 S1–S3 matrix: 45/45 runs passed request-count checks; host probe failures 0, maximum probe p95 4.387 ms, maximum sampled host CPU 75%, and maximum generator CPU 1.6%. E2 source/group limit reason codes did not occur. E3 recorded 31 reserve-pressure deferrals; one expired without execution.
- S4/S5 E0-equivalent capacity sweep: 15 runs, 1,900 requests, no generator safety aborts, zero probe failures, maximum probe CPU 70%, and maximum probe health-latency p95 7.324 ms. Baseline-normalized rates 10/12/15 req/s imply expected offered utilization of 0.95/1.14/1.425 workers for S4 and 1.125/1.35/1.688 workers for S5. Of those planned baseline levels, 10 and 12 req/s were directly swept; 15 req/s utilization is calculated from the fixed mix, not measured because the deadline knee was already reached at 9 req/s.
- Added Stage 3 S4/S5 configs with the calibrated cost mixes, a 50/50 mix of `update_request` and `report_location` for malicious work, and four repeated malicious identities. Go config tests load both files successfully; one S5 pilot has run, but S4 and full-duration/multi-rate matched evaluation remain pending.
- Ran one 20-second S5 pilot per E1/E2/E3 profile at 12 req/s using commit `cdcfada3e1153916f1c77d352565a79fe636b175`, one worker, queue 64, four repeated malicious identities, and 20 server-issued tokens per group. Each run offered 240 requests; measured mean cost was 117.57 ms, or 1.411 offered worker-equivalents. E1 returned 148 HTTP 200 / 92 HTTP 504; E2 returned 137 HTTP 200 / 47 HTTP 429 `SOURCE_LIMIT` / 56 HTTP 504; E3 deferred 47 `SOURCE_LIMIT` requests and returned 138 HTTP 200 / 102 HTTP 504. All 113 normal requests completed in each profile. The 50 ms host probes had zero failures and health-latency p95 of 4.546/4.060/3.716 ms. Because S5's provisional p95-knee point is 8 req/s and the measured pilot utilization exceeded one worker, these are wiring/overload observations only, not a valid effectiveness comparison. Raw records and the compact summary are in `experiments/results/stage3-4-pilot-cdcfada/`.
- One initial ramp ran after the gateway timed out and one initial S3 full-duration run overlapped gateway shutdown. Both are explicitly excluded in `docs/stage1_2_verification.md`.

## Next Action

Remaining work:

1. Follow up the S5 pilot at the provisional 8 req/s scenario-capacity point with enough duration to exercise repeated-source limits, while retaining safety aborts and the independent host probe. Then run matched S4/S5 E1/E2/E3 experiments at scenario-specific capacity multiples, report measured cost-based utilization, refine provisional 7/8 req/s knees with independent seeds, and record `source_commit` in every summary row. Define S6–S10 using the new controls, with S9 as the explicit adaptive mimic; provide enough duration/group arrivals for D3.
2. Exercise E2 source/group limits with a repeated-source workload and complete the Stage 4 S6/S10 reserve criteria.
3. Complete Stage 5 long-run leak, OS accounting comparison, and S7 tests.
4. Validate Docker resource enforcement and PostgreSQL persistence when Docker is available.
5. Preserve E0–E6-no-ML configurations for full matched experiments.
