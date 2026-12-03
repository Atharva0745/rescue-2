# Stage 4 — Emergency-Aware Admission

## E3 Profile

Run the gateway with:

```bash
./bin/rescue-gateway -profile e3 -workers 4 -queue-size 64 \
  -reserve-workers 1 -reserve-per-group 1 \
  -identity-rate-per-group 20 -limit-window-seconds 60
```

## Identity Model

The initial identity token comes from `X-Identity-Token`. A missing token uses a loopback
remote-address-derived token for experiments. The identity is new once per registry.

Group issuance is limited by `-identity-rate-per-group` in the sliding window.

## Emergency Eligibility

Emergency eligibility is true for `request_rescue` method or
`X-Emergency: true`. The rescue endpoint is the server-side eligibility signal.

## Reserve

The reserve contains `-reserve-workers` workers, with a separate
`-reserve-per-group` global-per-group cap. It is claimable only by a first-contact
emergency identity.

## Policy

Policy version: `v1-deterministic`.

Decision reasons include:

- `FIRST_CONTACT_RESERVE`
- `RESERVE_PRESSURE`
- `IDENTITY_LIMIT`
- `SOURCE_LIMIT`
- `COST_PRESSURE`
- `QUEUE_FULL`
- `GLOBAL_LIMIT`

The deferral queue is bounded and expires items after 5 seconds.
