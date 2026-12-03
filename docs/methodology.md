# RESCUE-EA Methodology Decisions

Decision baseline v1.0 — frozen 2026-12-03.

These are experimental policy choices, not measured findings. Keep them fixed through
evaluation. A change requires a new methodology version and rerunning affected experiments.

## Frozen Decisions

### D1 — Identity token and first-contact

- Identity is a server-issued, opaque, random device token. Raw IP addresses are not identities.
- A token is first-contact if it has not previously appeared in that experiment run's identity
  registry. A run starts with an empty registry.
- Token issuance is limited to 20 new tokens per source group per 60-second sliding window.
- For experiments, source groups are assigned by the traffic generator. They are grouping keys,
  not verified real-world identities.
- A token is not proof of a real person; fabricated identities remain in the threat model.

### D2 — Emergency eligibility

- A request is emergency-eligible only when the validated request method is `request_rescue`.
- The server's method dispatch is the eligibility signal. Caller-declared emergency headers or
  labels do not grant emergency priority.
- Invalid requests are never eligible.
- This rule is intentionally conservative and does not claim to verify a real-world emergency.

### D3 — Fairness metric

- Fairness is the **first-contact emergency success-rate gap across source groups**, in
  percentage points: highest group rate minus lowest group rate.
- Include groups with at least 20 offered first-contact emergency requests in that run.
- Report the gap at each offered-load level; the target is at most 10 percentage points at or
  below 1.0× matched E0 capacity.

### D4 — Success

- A request succeeds only if execution completes and the gateway returns a successful response
  before the request's client deadline.
- Admission, queueing, or a deferred response alone is not success.

### D5 — Cost classes and method defaults

Cost class is simulated backend work duration, in milliseconds:

| Class | Cost range |
|---|---:|
| Cheap | 1–25 ms |
| Standard | 26–100 ms |
| Expensive | 101–500 ms |
| Very expensive | 501–10,000 ms |

Deterministic E3 starting defaults:

| Request method | Default class | Default cost |
|---|---|---:|
| `check_info` | Cheap | 20 ms |
| `report_location` | Standard | 50 ms |
| `request_rescue` | Standard | 50 ms |
| `update_request` | Standard | 30 ms |

Scenario configurations may sample within a class. Attack scenarios may use expensive and very
expensive work. The method default is the fallback estimate, not a measured cost.

### D6 — Numeric evaluation targets

| Measure | Frozen target | Evaluation condition |
|---|---:|---|
| Legitimate success rate | ≥95% | At or below 1.0× matched E0 capacity |
| First-contact emergency success rate | ≥95% | At or below 1.2× matched E0 capacity |
| False-positive rate | ≤1% | Legitimate requests classified as malicious; report emergency traffic separately |
| Ghost-work ratio | ≤5% | Timeout-heavy S7 with completion-aware execution |
| Fairness gap | ≤10 percentage points | First-contact emergency success across qualifying groups, at or below 1.0× |

These targets are hypotheses for evaluation, not achieved results. Report misses and negative
results without retuning on the held-out evaluation runs.

## Capacity Normalization

Define 1.0× using measured E0 saturation for the same host, worker count, request-method mix,
and cost distribution as the compared experiment. The Stage 1 estimate of approximately
40 requests/second used a 100 ms simulated-work benchmark and is not a universal capacity value.

## Other Assumptions

| ID | Assumption | Risk | How tested |
|---|---|---|---|
| A3 | Legitimate users may retry under poor connectivity | Retries may resemble abusive repetition | S8 retry scenario |
| A4 | Most emergency requests are cheap, with a minority more costly | Cost prior may not match workloads | Vary cost distributions |
| A5 | CPU/worker time is the primary constrained resource | Other bottlenecks may dominate | Compare worker accounting with OS/container metrics |
| A6 | Generator labels are ground truth for synthetic experiments only | Synthetic labels do not establish real-world intent | State limitation in dataset card and report |
| A7 | Initial experiments use one host and fixed worker pool | Results may not generalize to other deployments | State limitation; repeat runs on same host |
| A8 | Simulated workers cooperate with context cancellation | Real handlers may not stop promptly | Cancellation and watchdog tests |

## Implementation Alignment

The E3 implementation issues opaque tokens through `POST /v1/identities`, binds each token to
its source group, and counts first contact on the token's first request during that gateway
run. E3 requests with unissued tokens or a mismatched group are rejected. Only the validated
`request_rescue` method grants emergency eligibility; `X-Emergency` is ignored. HTTP behavior
has been verified, and a matched E1/E2/E3 matrix has been run for available S1–S3 scenarios.
The full planned coverage remains pending; in particular, D3 is not estimable at or below
1.0× from the current 10-second runs because no group reaches its 20-request minimum.
See [`docs/stage4_matched_results.md`](stage4_matched_results.md).
