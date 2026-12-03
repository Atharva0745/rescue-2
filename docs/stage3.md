# Stage 3 — Deterministic Protection

## Profiles

- **E1:** global in-flight limit plus bounded queue.
- **E2:** E1 plus per-source and per-group rate/concurrency limits.

## Reason Codes

- `INVALID_REQUEST`
- `GLOBAL_LIMIT`
- `QUEUE_FULL`
- `SOURCE_LIMIT`
- `GROUP_LIMIT`
- `DUPLICATE_PENDING`
- `DEADLINE_EXCEEDED`
- `WORK_FAILED`

## Gateway Flags

```bash
-profile e1|e2
-max-inflight 128
-source-rate 20
-source-concurrency 8
-group-rate 100
-group-concurrency 32
-limit-window-seconds 60
```

Source identity uses `X-Source-ID`; source group uses `X-Source-Group`.

## Intake

- Maximum JSON body: 64 KiB
- Supported methods: `check_info`, `report_location`, `request_rescue`, `update_request`
- Default cost: method-specific fallback from [`docs/methodology.md`](methodology.md) D5;
  an explicit scenario `cost_ms` takes precedence
- Default deadline: 10,000 ms
- Maximum deadline: 60,000 ms
- Maximum cost: 10,000 ms

## Idempotency

The gateway stores outcomes by `request_id`. While work is pending, duplicate requests return
`202` with `DUPLICATE_PENDING`. Completed duplicate requests return the original status and body
without creating duplicate work.
