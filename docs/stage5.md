# Stage 5 — Completion-Aware Execution

## Implemented

- Every admitted task receives a bounded resource reservation before entering the worker queue.
- Workers report start and finish to the reservation tracker.
- Request deadlines and HTTP client disconnects propagate through the job context.
- Simulated work checks cancellation in short chunks.
- A watchdog cancels work that exceeds `-task-hard-ceiling-seconds` (default 15).
- Watchdog expirations are marked orphaned and release gateway-side accounting exactly once.
- Metrics expose active reservations, orphan count, total tracked worker-seconds, and orphaned worker-seconds.

## Accounting Definitions And Limitations

The current tracked resource unit is elapsed worker-seconds, not measured per-request CPU time.
The watchdog cannot forcibly terminate an uncooperative Go goroutine; it cancels the context,
marks the task orphaned, and releases gateway accounting. The worker remains occupied until
the work function actually returns. Current simulated work cooperates with cancellation.
The CPU-burn loop checks cancellation between 2 ms chunks. A test cancels a 10-second
simulated task while it is running and requires it to stop within 100 ms; this is a test
bound, not a hard real-time guarantee under arbitrary scheduler or host load.

Independent OS/container CPU measurements, a long-run leak test, and the E3-vs-cancellation
S7 comparison remain required before Stage 5 exit criteria can be claimed complete.

## Validation

Run:

```bash
GOTOOLCHAIN=local go test ./...
GOTOOLCHAIN=local go test -race ./gateway/internal/resources ./gateway/internal/scheduler
```

Tests cover reservation bounds, lifecycle release, watchdog cancellation, orphan accounting,
duplicate completion protection, and aborted queued reservations.
