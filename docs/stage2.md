# Stage 2 — Safe Traffic Generator

## Deliverables

- Go generator entry point: `traffic-generator/cmd/traffic-generator/main.go`
- Scenario config loader and target allow-list: `traffic-generator/internal/config/config.go`
- Seeded workload labels: `traffic-generator/internal/workload/generator.go`
- Host safety checks: `traffic-generator/internal/safety/host.go`
- JSONL request evidence: `experiments/results/traffic.jsonl`
- Starting scenarios: S1, S2, and S3

## Safety

- Only loopback targets are accepted.
- Request rate and duration are limited by both scenario fields and global safety caps.
- S1/S2/S3 defaults use the corrected 1.0× reference rate of 10 requests/s;
  the config cap is 20 requests/s. Use `--rate` to select the 5, 8, 10, 12, or
  15 requests/s load levels for the current WSL profile.
- Host CPU above 85%, RAM above 80%, or swap growth triggers a generator auto-abort.
- A host-safety preflight runs before any request; runtime checks continue once per second.
- Requests are paced at the configured rate with at most 64 in flight; reaching that bound auto-aborts rather than silently lowering the offered rate.
- SIGINT and SIGTERM cleanly stop generation.

## Labels

Every sent request is written with the generator-assigned label:

- `NORMAL_LEGITIMATE`
- `EMERGENCY_LEGITIMATE`
- `MALICIOUS`

## Build And Test

```bash
GOTOOLCHAIN=local gofmt -w traffic-generator
GOTOOLCHAIN=local go test ./...
GOTOOLCHAIN=local go build -o bin/traffic-generator ./traffic-generator/cmd/traffic-generator
```
