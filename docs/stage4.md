# Stage 4 — Emergency-Aware Admission

## E3 Profile

The E3 scheduler uses one shared worker pool with three bounded lanes. Reserve work is
scheduled first, ordinary work next, and isolated low-priority work last; the lanes do not
create dedicated workers.

```bash
./bin/rescue-gateway -profile e3 -workers 1 -queue-size 64 \
  -reserve-slots 1 -reserve-per-group 1 -isolation-slots 1 \
  -identity-rate-per-group 20 -limit-window-seconds 60
```

`-queue-size` is divided among the normal, reserve, and isolation queues. The sum of reserve
and isolation slots must leave at least one normal slot. Reserve and isolation capacity also
limit the number of admitted tasks using their respective lanes.

## Server-Issued Identity Tokens

Clients obtain an opaque token from `POST /v1/identities`:

```json
{"source_group":"group-000001"}
```

The gateway returns `201` with `identity_token` and `source_group`. Issuance is rate-limited
per source group by `-identity-rate-per-group` over the configured sliding window. Tokens are
cryptographically random, bound to the issuing group, and valid only in the current gateway
run. E3 requests must present both `X-Identity-Token` and the matching `X-Source-Group`;
unissued tokens and group mismatches are rejected. A token is first-contact on its first
request in that run, not when it is issued.

For E3 load-generator runs, pass `--issue-identities` and optionally
`--identity-tokens-per-group` (1–20). The generator sends the matching group and token
headers, reuses tokens within a group, and does not write tokens to its JSONL log.

## Emergency Eligibility

Only a validated `request_rescue` method is emergency-eligible. `X-Emergency` is ignored and
cannot grant eligibility. A first-contact emergency request claims a bounded reserve slot;
if no slot is available, the request is deferred instead of being immediately rejected.

## Scenario-configurable attacker behavior

The S1–S3 configs omit the attacker options and keep their legacy seeded request sequence,
including the `MALICIOUS` label using `request_rescue`. New scenarios can select
`malicious_behavior: "method_mix"` and provide weighted non-rescue methods:

```json
{
  "malicious_behavior": "method_mix",
  "malicious_method_mix": [
    {"method": "update_request", "weight": 3},
    {"method": "report_location", "weight": 1}
  ]
}
```

Weights are relative. Each selected method still uses `cost_malicious_ms` and the malicious
deadline, so experiments can vary policy-visible methods without changing the configured
work cost. `request_rescue` is deliberately excluded from method mixes. S9 uses the separate
`malicious_behavior: "rescue_mimic"` option and is logged as
`MALICIOUS_RESCUE_MIMIC`; under frozen D2 it remains emergency-eligible and is not an attack
detection test.

Malicious sources can use `malicious_source_pattern: "few_identities"` with
`malicious_identity_count` from 1–10, all in group 1, for concentrated repeated-source
pressure. `"one_request_per_identity"` accepts a count from 8–80 and distributes one-shot
identities round-robin across all eight groups. Both patterns require `--issue-identities`
and the full 20 server-issued tokens per group. Attacker tokens are partitioned away from
tokens assigned to legitimate traffic. The one-shot pattern uses each attacker token once
and fails explicitly when its configured pool is exhausted; size the pool for the planned
malicious request count.

## Lanes, Isolation, and Deferral

- Reserve requests use a bounded high-priority lane and remain subject to the per-group cap.
- Ordinary requests use the normal lane.
- Cost-pressure isolation uses a bounded low-priority lane on the same worker pool.
- A request that can be retried after source/group capacity frees is retained in the bounded
  deferral queue. Queue entries expire after five seconds or when their request deadline ends.
- A deferred `POST /v1/requests` returns `202` with a `status_url`. Poll that URL with `GET`;
  it remains `202` while pending and returns the final outcome after promotion or expiry.
  Repeating the original POST with the same request ID returns the current/final idempotent
  outcome.

## Policy and Limitations

Policy version: `v1-deterministic`. The controller is a pure function of the arrival-time
features; default method costs are used until Stage 9. Reserve capacity shares the normal
worker pool and does not promise dedicated CPU or real-world emergency priority.

## Verification

The WSL HTTP integration verified issuance quotas, rejection of unissued/group-mismatched
tokens, header-only emergency spoof rejection, reserve-pressure deferral and promotion,
status polling, idempotent final outcomes, and deferred expiry. Go tests cover bounded shared
priority lanes, lane ordering, issuance/first-contact behavior, and deferral promotion/expiry.
A separate workload-generator test suite verifies weighted non-rescue methods, the S9 mimic
label, repeated-source token partitioning, one-shot identity exhaustion, and unchanged legacy
S1–S3 seeded outputs.
A short E3 S2 pilot deliberately used 400 ms rescue work at 5 requests/s for one second;
all 5 requests completed with final HTTP 200, and the ledger confirmed deferral and promotion.
An isolated E3 HTTP test filled the worker and queue, observed `COST_PRESSURE`, and verified
reserve → normal FIFO → isolation execution order on the shared worker. The 45-run
matched E1/E2/E3 matrix on currently available S1–S3 scenarios is recorded in
[`stage4_matched_results.md`](stage4_matched_results.md). The full S1–S10 evaluation,
including the S6/S10 exit criterion, remains pending.
