# Stage 1–2 Host-Safety Verification

## Environment and limits observed

- WSL2 Linux, 2 visible virtual CPUs, 13th Gen Intel Core i7-13700HX.
- `/proc/meminfo`: 2,979,580 kB RAM and 2,097,152 kB swap visible to WSL.
- cgroup v2 is mounted, but this WSL environment has no readable `cpu.max` or
  `memory.max` at the observed cgroup paths. `cpu.stat` reported zero throttled
  periods. Docker was unavailable.
- Memory was not deliberately stressed; Docker/cgroup memory enforcement
  remains unverified.

## Corrected capacity profile

The original four-worker benchmark reused `capacity-<sequence>` request IDs at
every rate. Since the gateway is idempotent, later levels received cached
outcomes rather than scheduling new work. Those old capacity numbers are
invalidated; the corrected benchmark now includes unique run and level IDs.

With one gateway worker, queue size 64, and the unchanged 100 ms S1 work cost,
two unique-ID runs produced these results:

| Rate | Run 1 p95 | Run 2 p95 | Success |
|---:|---:|---:|---:|
| 5 req/s | 0.1012 s | 0.1014 s | 100% |
| 8 req/s | 0.1012 s | 0.1013 s | 100% |
| 10 req/s | 0.1068 s | 0.1054 s | 100% |
| 12 req/s | 1.0388 s | 1.0397 s | 100% |
| 15 req/s | 2.4398 s | 2.4412 s | 100% |

The corrected practical reference is 10 requests/s; latency rises sharply at
12 requests/s. The load mapping is 0.5×=5, 0.8×=8, 1.0×=10, 1.2×=12, and
1.5×=15 requests/s. The 75-second independent probe recorded zero failures,
health p95 3.72 ms, and maximum CPU 64.286%.

Raw results: `stage12-single-worker-capacity-v2.csv`,
`stage12-single-worker-capacity-v2-repeat.csv`, and
`stage12-single-worker-capacity-v2-probe.json`.
An earlier one-worker attempt is also excluded: it reused IDs across rate
levels, and its repeat overlapped gateway shutdown.

## Verification results

### Historical Stage 1: 1.5× responsiveness at 4 workers

The bounded S1 ramp offered 60 requests/s with 100 ms simulated work. At 99.0%
host CPU, the generator auto-aborted against its 85% threshold after about two
seconds. It dispatched 120 requests; 76 received HTTP 200 and 44 were cancelled
without a response during the abort.

The independent 50 ms loopback probe ran for 12 seconds: 240 samples, zero
failures, health latency p95 7.82 ms and maximum 65.102 ms, scheduler-lag p95
0.849 ms and maximum 17.654 ms. CPU reached 100%. The host remained responsive
through the guarded ramp, though the full five-second ramp did not complete.

The first ramp attempt is excluded: its bounded gateway had already timed out,
so all requests failed to connect. The valid retry used a fresh gateway and
confirmed `/healthz` before starting.

This 60 requests/s run used the superseded four-worker reference. The current
1.5× rate is 15 requests/s.

### Current Stage 1: 1.5× responsiveness at 1 worker

The rescaled S1 run completed all 75 requests at 15 requests/s for five seconds.
The host probe ran 12 seconds with zero failures, health p95 3.421 ms (maximum
29.726 ms), and CPU maximum 68.75%. The generator reported 0.9% CPU use and did
not auto-abort.

### Stage 2: safety and scenarios

- Low-RAM-threshold auto-abort: a 0% RAM limit logged
  `auto-abort: host RAM 13.6% exceeds 0.0%` during preflight. No request JSONL
  was created. The initial low-threshold test exposed a request-vs-monitor
  scheduling race and sent one request; the generator was corrected to run a
  preflight before dispatch, and this result is the successful retry.
- S2 pilot, 5 requests/s for 3 seconds: 15/15 HTTP 200. Probe had zero failures;
  health p95 0.973 ms, maximum 24.393 ms.
- S3 pilot, 5 requests/s for 3 seconds: 15/15 HTTP 200 (13 normal, 2 malicious).
  Probe had zero failures; health p95 1.001 ms, maximum 32.674 ms.
- Configured S2 at 40 requests/s: auto-aborted at 94.9% host CPU. Of 80
  dispatched requests, 77 received HTTP 200 and 3 were cancelled without a
  response. Probe had zero failures.
- Configured S3 at 40 requests/s: auto-aborted at 86.9% host CPU. Of 80
  dispatched requests, 76 received HTTP 200 and 4 were cancelled without a
  response. Probe had zero failures.
- Full-duration safe-rate S2 at 10 requests/s: 100/100 HTTP 200.
- Full-duration safe-rate S3 at 10 requests/s: 100/100 HTTP 200 (81 normal,
  19 malicious). Its 12-second probe had zero failures; health p95 1.74 ms,
  maximum 36.386 ms. One CPU sample reached 100%; the configured host-abort
  checks did not trip during this run. This used the old four-worker profile.

Configured 40 requests/s S2/S3 trials were safely stopped rather than completed
under the old four-worker profile. Current-profile S2 and S3 then completed
10-second runs at all five rates:

| Load | Rate | S2 results | S3 results |
|---:|---:|---:|---:|
| 0.5× | 5 req/s | 50/50 HTTP 200; p95 50 ms | 50/50; p95 201 ms |
| 0.8× | 8 req/s | 80/80 HTTP 200; p95 50 ms | 80/80; p95 213 ms |
| 1.0× | 10 req/s | 100/100 HTTP 200; p95 50 ms | 100/100; p95 301 ms |
| 1.2× | 12 req/s | 120/120 HTTP 200; p95 50 ms | 120/120; p95 327 ms |
| 1.5× | 15 req/s | 150/150 HTTP 200; p95 50 ms | 150/150; p95 466 ms |

The independent probes for the S2 and S3 matrices recorded zero failures.
S2 probe health p95 was 2.756 ms (max 22.789 ms), CPU max 63.636%; S3 health
p95 was 2.492 ms (max 23.571 ms), CPU max 66.667%. Generator CPU remained
below 1.3%. These use the same one-worker gateway and frozen scenario costs.

## Generator correction

The original generator serialized request/response cycles and therefore could
not sustain its configured offered rate when server latency exceeded the pacing
interval. It now paces dispatch independently, allows up to 64 in-flight
requests, records each response, drains normally at duration end, and cancels
outstanding work on auto-abort or signal. If the concurrency bound is reached,
it explicitly aborts instead of silently under-driving the scenario. A startup
host-safety preflight prevents requests from being sent before a low threshold
can take effect.

## Evidence files

Raw request JSONL, generator logs, and host-probe JSON are preserved in
`experiments/results/` with the `stage12-` prefix. The invalid first ramp and
interrupted first S3 safe-rate run are retained for audit but excluded above.

- Valid 1.5× ramp: `stage12-s1-1_5x-retry.jsonl`,
  `stage12-s1-1_5x-retry.log`, and `stage12-s1-1_5x-retry-probe.json`.
- S2/S3 pilots: `stage12-s2-pilot.*` and `stage12-s3-pilot.*`.
- Configured-rate aborts: `stage12-s2-full.*` and `stage12-s3-full.*`.
- Full-duration 10 requests/s runs:
  `stage12-s2-safe-full-duration.jsonl` and
  `stage12-s3-safe-full-duration-retry.jsonl` with
  `stage12-s3-safe-full-duration-retry-probe.json`.
- Corrected one-worker capacity sweeps and probe:
  `stage12-single-worker-capacity-v2.csv`,
  `stage12-single-worker-capacity-v2-repeat.csv`, and
  `stage12-single-worker-capacity-v2-probe.json`.
- Rescaled current-profile runs:
  `stage12-rescaled-s1-1_5x.*`, `stage12-rescaled-s2-*.jsonl`,
  `stage12-rescaled-s2-probe.json`, `stage12-rescaled-s3-*.jsonl`, and
  `stage12-rescaled-s3-probe.json`.
- Successful preflight abort:
  `stage12-low-ram-abort-retry.log`; no corresponding JSONL was created.

## Validation

Under WSL, `gofmt`, `go test ./...`, `go test -race ./traffic-generator/... ./gateway/internal/simulated`,
`go vet ./...`, both Go builds, and `python3 -m py_compile
experiments/scripts/host_latency_probe.py` passed. Pylance also reported no
syntax errors in the probe.

## Remaining Stage 1–2 items

- Docker CPU/memory enforcement cannot be exercised in this WSL environment.
- No explicit cgroup CPU quota was available to test; observed CPU-set saturation
  and the generator abort were verified instead.
- Memory-limit binding was not tested to avoid intentionally exhausting host
  memory.
