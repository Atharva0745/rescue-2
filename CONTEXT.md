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

- Status: Stages 1–6 are implemented. Stage 1–2 capacity and scenario matrices now use a corrected one-worker profile; Stage 4 alignment, Stage 5 exit measurements, and PostgreSQL runtime validation remain pending.
- Current focus: Stage 4 policy alignment and matched E1/E2/E3 experiments.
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

Stage 0 decisions are frozen in `docs/methodology.md` v1.0. Before judging Stage 4,
align the gateway implementation with server-issued identity tokens and endpoint-only
emergency eligibility.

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

## Safety Constraints

- Bind services to `127.0.0.1` unless an explicitly isolated private lab is used.
- Refuse non-loopback/non-lab targets in the traffic generator.
- Enforce maximum rate and duration.
- Abort when host CPU/RAM/swap thresholds are exceeded.
- Use Docker CPU and memory limits and ramp load gradually.
- Keep a clean Ctrl+C cancellation path.
- Never present synthetic or example values as experimental results.

## Current Blockers

- A Git repository is now initialized on `master` with no commits; verified baseline commit/tag is pending.
- Docker is unavailable in WSL; Docker resource enforcement is not verified.
- cgroup v2 is mounted but no readable CPU/memory quota files were found. WSL exposes 2 virtual CPUs and about 2.8 GiB RAM; CPU saturation was deliberately verified, memory exhaustion was not.
- The previous 40 requests/s capacity reference was invalid: benchmark request IDs repeated across rate levels and gateway idempotency reused outcomes. Corrected measurements establish 10 requests/s at one worker; old output files remain for audit only.
- Stage 4 still differs from frozen decisions (client-supplied identity and emergency header eligibility) and still needs reserve worker slots, real isolation, and deferred-request promotion.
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
- Updated Stage 5 simulated work to check cancellation every 2 ms and added a slow-cancellation test; documented that uncooperative goroutines cannot be forcibly stopped.
- Added Stage 3 intake validation, E1/E2 global/source/group limits, reason codes, and idempotency.
- HTTP-verified valid requests, invalid methods, source limits, and duplicate original-outcome behavior.
- Added Stage 4 identity registry, first-contact reserve, deterministic admission controller, deferral queue, and isolation pool.
- HTTP-verified E3 first-contact, known-token, and normal-request behavior.
- Added Stage 5 resource reservation tracking, completion/cancellation accounting, watchdog cancellation, and worker-resource metrics.
- Added Stage 6 bounded asynchronous ledger, JSONL/PostgreSQL sinks, schema, run metadata, export script, and ledger metrics.
- Verified JSONL event/decision metrics and CSV export in WSL; verified requests continue while PostgreSQL is unreachable.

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
- One initial ramp ran after the gateway timed out and one initial S3 full-duration run overlapped gateway shutdown. Both are explicitly excluded in `docs/stage1_2_verification.md`.

## Next Action

Remaining work:

1. Align Stage 4 with frozen identity/emergency policy; implement actual reserve slots, isolation, and deferred promotion.
2. Run matched E1/E2/E3 matrices using the corrected worker count and load mapping.
3. Initialize Git and tag the verified baseline (user requested; not yet performed).
4. Complete Stage 5 long-run leak, OS accounting comparison, and S7 tests.
5. Validate Docker resource enforcement and PostgreSQL persistence when Docker is available.
6. Preserve E0–E6-no-ML configurations for matched experiments.
