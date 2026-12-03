# Matched E1/E2/E3 Results — Available Scenarios

Run date: 2026-12-03

Environment: WSL2, 2 visible CPUs, single local host.

## Scope and protocol

The matrix covers the three scenario files currently present (S1–S3), all three
profiles (E1/E2/E3), and five rates (5, 8, 10, 12, 15 requests/s). Each run lasted
10 seconds, used one gateway worker and a queue size of 64, and used the scenario's
fixed seed: S1=1001, S2=1002, S3=1003. Each profile/rate/scenario combination had
one run; this is a pilot matrix, not a multi-seed statistical evaluation.

The rates are the 0.5×, 0.8×, 1.0×, 1.2×, and 1.5× levels of the existing
10 requests/s single-worker baseline. The baseline uses 100 ms work; scenario costs
differ (S1 normal 10–40 ms, S2 rescue 50 ms, S3 normal 10–40 ms and malicious-labeled
200 ms), so these rates do not imply equal utilization across scenarios.

## Capacity reference and S4–S5 rate plan

The measured **1.0× reference for one worker is 10 requests/s**, with a 64-entry
queue and 100 ms simulated work. Two corrected capacity runs measured p95 latency
of 105.4/106.8 ms at 10 requests/s, 1.0388/1.0397 s at 12 requests/s, and
2.4398/2.4412 s at 15 requests/s. All requests eventually completed, but the
sharp latency increase above 10 requests/s identifies queue saturation; success
percentage alone would hide it. This agrees with the corrected measurements in
[`capacity.md`](capacity.md).

The 75% maximum host CPU in the matched S1–S3 matrix does not replace that
capacity measurement: those scenarios use different, generally shorter work costs,
and host-wide CPU utilization is not the one-worker queue-saturation criterion.
For S4–S5, use the requested baseline-normalized offered rates:

| Level | Rate for one worker |
|---:|---:|
| 1.0× | 10 requests/s |
| 1.2× | 12 requests/s |
| 1.5× | 15 requests/s |

These are multiples of the measured 100 ms reference, not scenario-specific load
multipliers. The following calibration fixes a provisional S4/S5 cost mix and
measures its E0-equivalent capacity; the full policy-evaluation configs still need
to preserve or explicitly revise that mix.

### S4/S5 E0-equivalent capacity calibration

For this calibration only, the architecture's 60/40 S4 and 50/50 S5 traffic splits
use S3's existing cost model: normal work is uniform 10–40 ms (mean 25 ms), and
malicious-labeled work is 200 ms. These costs were not previously specified for
S4/S5; the choice is now explicit in the calibration configs and must be retained
or recalibrated when the full attack scenarios are defined.

The expected mean costs are 95 ms for S4 and 112.5 ms for S5. Their nominal
one-worker service ceilings from `1 / mean_cost` are therefore 10.53 and 8.89
requests/s, respectively. The table shows both the existing baseline-normalized
rates and their expected offered worker-equivalent utilization:

| Baseline rate | Baseline load | S4 expected utilization | S5 expected utilization |
|---:|---:|---:|---:|
| 10 req/s | 1.0× | 0.950 worker | 1.125 workers |
| 12 req/s | 1.2× | 1.140 workers | 1.350 workers |
| 15 req/s | 1.5× | 1.425 workers | 1.688 workers |

This is offered work (`rate × mean cost`), not measured CPU utilization. The
calibration used the E0-equivalent FIFO path: gateway `e1` with source/group
protection disabled, one worker, queue size 64, and max-inflight 128 (above the
65 worker-plus-queue capacity). The generator retained its 85% CPU, 80% RAM, and
swap-growth aborts; a separate 50 ms host probe ran throughout. Sweeps covered
8/9/10/12 req/s for 10 seconds, with longer S4 repeats at 7/8/9 req/s and S5
repeats at 8/9 req/s. The 15 req/s E0 point was not run because both mixes had
already reached the deadline knee at 9 req/s; its utilization below is calculated,
not measured in this calibration.

| Scenario | Rate | Measured mean cost | Offered utilization | HTTP 200 success | p95 latency |
|---|---:|---:|---:|---:|---:|
| S4 | 7 | 96.71–101.42 ms | 0.677–0.710 | 97.1–100% | 262–449 ms |
| S4 | 8 | 97.40–105.17 ms | 0.779–0.841 | 93.8–100% | 373–500 ms |
| S4 | 9 | 96.74–104.89 ms | 0.871–0.944 | 89.4–93.3% | 501–502 ms |
| S4 | 10 | 98.71 ms | 0.987 | 87.0% | 502 ms |
| S4 | 12 | 98.20 ms | 1.178 | 78.3% | 502 ms |
| S5 | 8 | 105.10–112.12 ms | 0.841–0.897 | 97.5–98.8% | 395–459 ms |
| S5 | 9 | 100.21–114.28 ms | 0.902–1.028 | 91.1–93.9% | 500–501 ms |
| S5 | 10 | 117.60 ms | 1.176 | 76.0% | 505 ms |
| S5 | 12 | 116.65 ms | 1.400 | 65.0% | 504 ms |

Ranges span the independent runs at that rate; single values are from one run.
All normal legitimate requests completed in these runs; every 504 was a
malicious-labeled request with its configured 500 ms deadline. There were 1,900
requests across 15 sweep runs, with 1,732 HTTP 200 and 168 HTTP 504 outcomes.
Every host probe had zero failures; probe CPU peaked at 70% and the highest probe
health-latency p95 was 7.324 ms. No generator safety abort occurred.

The practical capacity points are provisional and use the measured p95 knee near
the 500 ms malicious-request deadline, rather than redefining the frozen
legitimate-only success target as a whole-mix metric. On that basis, use 7 req/s
for S4 conservatively: both 20-second runs at 7 had p95 below 500 ms, while one
of three runs at 8 reached the deadline knee and all 9 req/s runs were at or above
it. For S5, 8 req/s is the last tested rate with p95 below 500 ms in both runs;
both 9 req/s runs reached the knee. All normal legitimate requests completed in
every run, so the frozen legitimate-success target alone does not determine this
capacity boundary. The observed knee is below the nominal mean-cost ceilings
because the 200 ms class has high service-time variance and a 500 ms deadline.
These are provisional points, not multi-seed capacity certification.

The configs and per-run traffic, ledger, gateway logs, and host probes are in
[`stage4-capacity-calibration/`](../experiments/results/stage4-capacity-calibration/);
[`summary.csv`](../experiments/results/stage4-capacity-calibration/summary.csv)
contains the measured means, utilization, success, and latency values. These are
capacity-only configs: the generator still labels malicious work as
`request_rescue`. E0/E1 FIFO calibration is unaffected, but this method is not a
valid E3 attack workload. Configurable methods and source patterns have since been
added to the generator and S4/S5 configs; those configs still need matched E1/E2/E3
policy experiments.

### S5 attack-generator pilot

Before full evaluation, one 20-second pilot was run for each of E1, E2, and E3 at
12 requests/s with S5 seed 5005, one gateway worker, queue size 64, four repeated
malicious identities, and 20 server-issued tokens per group. The source commit
recorded in each ledger was
`cdcfada3e1153916f1c77d352565a79fe636b175`. Each run offered 240 requests; the
seeded mix contained 127 malicious and 113 normal requests. Measured mean work was
117.57 ms, yielding **1.411 offered worker-equivalents** (`12 × 117.57 ms`), higher
than the nominal 1.35 because this sample contained slightly more than 50% malicious
requests.

| Profile | HTTP 200 | HTTP 429 | HTTP 504 | Decisions of interest | Probe health p95 | Probe failures |
|---|---:|---:|---:|---|---:|---:|
| E1 | 148 | 0 | 92 | 240 admitted | 4.546 ms | 0 |
| E2 | 137 | 47 | 56 | 47 `SOURCE_LIMIT` rejections | 4.060 ms | 0 |
| E3 | 138 | 0 | 102 | 47 `SOURCE_LIMIT` deferrals | 3.716 ms | 0 |

All 113 normal requests completed in each profile. E2's repeated-source control
was activated, and E3 emitted deferrals for the same reason code. At this load,
however, the workload exceeded the provisional S5 p95-knee point of 8 requests/s
and imposed more than one worker-equivalent of service demand. The 504s therefore
reflect an overloaded one-worker run; this pilot verifies workload/policy wiring
and is **not** a matched effectiveness comparison or a capacity result. Retain the
safety thresholds. Use a longer run near the 8 requests/s provisional S5 point to
exercise repeated-source limits without starting above the measured knee.

Raw per-profile traffic, ledger, gateway logs, probes, and
[`pilot-summary.csv`](../experiments/results/stage3-4-pilot-cdcfada/pilot-summary.csv)
are in [`stage3-4-pilot-cdcfada/`](../experiments/results/stage3-4-pilot-cdcfada/).
The compact rows include `source_commit`, measured mean cost, offered utilization,
outcome counts, and independent-probe results.

For matched source identities, all profiles issued 20 server tokens per group and
used the same seeded group-selection sequence. The gateway and identity registry
were restarted for every run. E1/E2 used the tokens as source IDs; E3 additionally
validated them and applied first-contact policy. The E3 ledger's first-contact flags
matched the generator's token rotation for every request.

The generator ran with its 64 in-flight cap, CPU abort at 85%, RAM abort at 80%,
and swap-growth abort enabled. A separate loopback health probe ran every 50 ms.
No safety abort thresholds were relaxed.

Before the full matrix, a 3-second S2 pilot at 5 requests/s completed 15/15 requests
with HTTP 200 under each profile. Its manifests, traffic logs, and ledgers are in
[`pilot/`](../experiments/results/stage4-matched/pilot/).

Code was tested from base HEAD `5e8ca9f838ab3bef11219a0671dbd4dbfc9ddf08` with
uncommitted Stage 4 changes. The run manifests record the working-tree state and
source fingerprint `d8110fbfaae0031c50aa9fb568fff0e515906c531d1968bf6f1247c85420cb79`;
each run also records a configuration hash. The dirty tree was later archived at
commit `4a1305e02a028e4f381b8290730a2d3d73e5ed48` on branch `stage4-tested-baseline`
and tag `stage4-matched-capacity-baseline`. This commit was created after the runs;
the manifests' original `git_head` and dirty-tree fields remain the contemporaneous
run metadata. The fingerprint-generation procedure was not preserved, so the recorded
fingerprint has not been independently reproduced. Do not backfill the later commit
into these historical rows. Every future `summary.csv` row must include the full
`source_commit` captured from `git rev-parse HEAD` when that run starts.

## Results

Every run offered the configured number of requests: 4,500 requests across 45 valid
runs. There were 4,486 HTTP 200 outcomes and 14 HTTP 504 outcomes. All 14 timeouts
were malicious-labeled S3 requests; all normal legitimate S3 requests completed.
S1 and S2 had 100% completion at every tested rate.

| Scenario | Profile | Completion at 5 / 8 / 10 / 12 / 15 req/s |
|---|---|---|
| S1 | E1, E2, E3 | 100% / 100% / 100% / 100% / 100% |
| S2 | E1, E2, E3 | 100% / 100% / 100% / 100% / 100% |
| S3 | E1 | 100% / 100% / 100% / 99.17% / 98.67% |
| S3 | E2 | 100% / 100% / 100% / 99.17% / 98.67% |
| S3 | E3 | 100% / 98.75% / 99.00% / 98.33% / 97.33% |

Across S3's five rates, E1 and E2 completed 95/98 malicious-labeled requests each;
E3 completed 90/98. All 1,206 normal legitimate S3 requests completed. S3 assigns
`request_rescue` to malicious-labeled requests; under frozen D2, the gateway treats
that method as emergency-eligible regardless of the generator label. In E3, all eight
S3 timeouts were ledger-marked `first_contact=true` and `emergency=true`, then deferred
with `RESERVE_PRESSURE`; seven were later admitted through `FIRST_CONTACT_RESERVE`, and
one expired before execution. The 90/98 versus 95/98 difference is a deadline outcome
for requests E3 treated as emergency traffic, not evidence of weak attack handling or
an RQ2/RQ5 result. S3 cannot test whether E3 distinguishes attacks or establish
attack-detection performance. Future attack scenarios must exercise signals E3 can
observe or stress, such as expensive non-rescue methods, repeated sources, or mass
identity creation. Keep an adaptive `request_rescue` mimic as a separate explicitly
indistinguishable case under D2.

The E3 ledger recorded 31 `RESERVE_PRESSURE` deferrals. Thirty had execution events;
one S3 request at 15 req/s expired without execution and returned HTTP 504. Across
the 31 deferred requests, 23 ended in HTTP 200 and 8 in HTTP 504. The matrix therefore
exercised deferral, but does not show a success advantage for E3 over E2.

E2's source/group limits were not activated: all 1,500 E2 decisions were `OK`, with
no source- or group-limit rejection. The largest group received 28 requests in a run;
with 20 rotating tokens per group, no token received more than two. Dedicated tests
are still needed to evaluate those limits under repeated-source pressure.

### Frozen fairness metric

First-contact emergency requests were identified by the generator's per-group
round-robin over 20 issued tokens, then filtered to `request_rescue`. The E3 ledger
confirmed this identity mapping. At 12 req/s, two S2 groups met the 20-request
minimum and both had 100% success (0 percentage-point gap). At 15 req/s, four groups
met the minimum and all had 100% success (0-point gap).

The frozen fairness target applies at or below 1.0×, but no group met the minimum
of 20 first-contact emergency requests at 5, 8, or 10 req/s. The target is therefore
**not estimable in its required load range from these 10-second runs**; the 0-point
gaps above 1.0× do not satisfy or prove that target. See [`fairness.csv`](../experiments/results/stage4-matched/fairness.csv)
for each run and the eligible group rates.

### Host and measurement checks

- All 45 runs passed the request-count check and exited without a generator abort.
- All 45 independent host probes had zero failures. Maximum probe health-latency
  p95 was 4.387 ms; maximum sampled host CPU was 75%.
- Maximum measured generator CPU was 1.6%; no generator saturation warning occurred.
- The ledger contains 45 `run_started` and 45 `run_finished` events. No ledger write
  or shutdown errors were found in gateway logs.
- WSL/Docker memory-cap enforcement remains unverified; this matrix does not claim
  to verify a cgroup memory limit.

## Recorded outputs and run metadata

- [`summary.csv`](../experiments/results/stage4-matched/summary.csv): one row per run.
- [`profile-scenario-rate-summary.csv`](../experiments/results/stage4-matched/profile-scenario-rate-summary.csv):
  profile/scenario/rate outcomes.
- [`traffic.jsonl`](../experiments/results/stage4-matched/traffic.jsonl): request labels
  and final outcomes.
- [`ledger.jsonl`](../experiments/results/stage4-matched/ledger.jsonl): gateway events.
- [`probes.jsonl`](../experiments/results/stage4-matched/probes.jsonl): host probe results.
- [`manifest.jsonl`](../experiments/results/stage4-matched/manifest.jsonl): per-run
  configuration, seed, source fingerprint, and config hash.
- [`runs/`](../experiments/results/stage4-matched/runs/): effective scenario configs
  and per-run gateway/generator logs.

## Coverage still required

S1–S5 scenario configurations now exist. Generator options for attack methods and
source patterns are implemented, and an S5 wiring pilot has confirmed E2 source-limit
rejections and E3 source-limit deferrals. Full matched S4/S5 evaluation and Stage 4
S6–S10 scenarios are still pending, including S6/S10 for its reserve-success exit criterion. Stage 11
also requires at least 10 independent seeds per configuration. Extend run duration
or balance source-group assignment so D3's 20-per-group minimum can be evaluated at
or below 1.0×, and add a repeated-source workload that actually reaches E2 limits.
These results do not close those criteria.
