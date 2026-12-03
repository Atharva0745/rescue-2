# Stage 1 Capacity Measurement

## Current reference

- OS: WSL2 Linux 6.6.87.2, x86_64; 2 visible CPUs.
- CPU: 13th Gen Intel Core i7-13700HX.
- Gateway: 1 worker, FIFO queue size 64, loopback listener.
- Simulated S1 work: 100 ms per request.
- Benchmark: 5 seconds per rate, 32 concurrent client workers, 15-second request timeout.
- Probe: separate loopback health process at 50 ms intervals.

The corrected benchmark assigns unique request IDs across run IDs and rate levels.
With a single worker, repeated runs measured:

| Offered rate | Run 1 success | Run 1 p95 | Run 2 success | Run 2 p95 |
|---:|---:|---:|---:|---:|
| 5 req/s | 100% | 0.1012 s | 100% | 0.1014 s |
| 8 req/s | 100% | 0.1012 s | 100% | 0.1013 s |
| 10 req/s | 100% | 0.1068 s | 100% | 0.1054 s |
| 12 req/s | 100% | 1.0388 s | 100% | 1.0397 s |
| 15 req/s | 100% | 2.4398 s | 100% | 2.4412 s |

The practical **1.0× reference is 10 requests/s**: the single-worker service
ceiling for 100 ms work is about 10 requests/s, and the repeated results show a
sharp latency increase above that point. All requests at 12 and 15 req/s
eventually completed, but their queueing latency makes them overload levels,
not additional capacity.

The independent 75-second probe recorded 1,500 samples, zero failures, health
latency p95 3.72 ms (maximum 23.612 ms), CPU p95 58.333% (maximum 64.286%),
and scheduler-lag p95 0.456 ms.

### Load-level mapping

| Level | Rate |
|---:|---:|
| 0.5× | 5 req/s |
| 0.8× | 8 req/s |
| 1.0× | 10 req/s |
| 1.2× | 12 req/s |
| 1.5× | 15 req/s |

S1, S2, and S3 scenario defaults use 10 req/s and have a 20 req/s safety cap.
Use the generator's `--rate` override for the other listed levels. Preserve the
same one-worker gateway and these rates when comparing E1/E2/E3; S2/S3 retain
their frozen per-request cost distributions, so the common request-rate
multipliers intentionally produce different CPU demand by scenario.

## Previous measurement correction

The earlier four-worker report (40 req/s claimed as 1.0×) is superseded and must
not be used for future experiment scaling. The capacity benchmark reused IDs
such as `capacity-1` at every rate; gateway idempotency therefore returned
cached outcomes for later levels instead of scheduling new work. The old raw
files are retained for audit, but their reported capacity is invalid. The
benchmark now includes run and load-level identifiers in every request ID.
The early one-worker trial files `stage12-single-worker-capacity.csv` and
`stage12-single-worker-capacity-repeat.csv` are also excluded: they used the
same defective IDs, and the repeat overlapped gateway shutdown.

## Reproduction

```bash
GOTOOLCHAIN=local go build -o bin/rescue-gateway ./gateway/cmd/rescue-gateway
./bin/rescue-gateway -addr 127.0.0.1:8080 -workers 1 -queue-size 64 -profile e1
python3 experiments/scripts/capacity_benchmark.py \
  --run-id capacity-r1 --duration 5 --cost-ms 100 --timeout 15 --workers 32 \
  --rates 5 8 10 12 15
python3 -m unittest discover -s experiments/scripts -p test_capacity_benchmark.py
```

Corrected raw outputs are `experiments/results/stage12-single-worker-capacity-v2.csv`,
`experiments/results/stage12-single-worker-capacity-v2-repeat.csv`, and
`experiments/results/stage12-single-worker-capacity-v2-probe.json`.
