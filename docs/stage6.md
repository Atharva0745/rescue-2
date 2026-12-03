# Stage 6 — Ledger And Observability

## Ledger behavior

- Decisions and executions enter a bounded in-memory queue through a non-blocking enqueue.
- Critical decisions/executions may evict queued non-critical request records when full.
- If all queued entries are critical, the incoming critical event is dropped and counted;
  admission still does not wait on storage.
- PostgreSQL writes run on the ledger worker with a 2-second per-write timeout.
- If `LEDGER_DSN` is unset, gateway writes JSONL to `experiments/results/ledger.jsonl`.
- Database/file initialization and write failures are logged/counted and do not disable admission.
- Shutdown attempts to drain the queue for up to 5 seconds.

## Run metadata

The gateway records run ID, scenario ID, seed, config hash, commit hash, OS, architecture,
logical CPU count, and start/end timestamps. Use `-run-id`, `-scenario-id`, `-seed`,
`-git-commit`, and optionally `-config-hash` to provide the complete experiment-config hash.
Without an override, the hash is derived from the active profile and gateway capacity/limit
settings.

## PostgreSQL

The schema is in `docs/ledger_schema.sql`. Docker Compose initializes it on first database
volume creation. Set `POSTGRES_PASSWORD` before starting Compose; ports are bound to loopback.
The gateway accepts a connection string through `-ledger-dsn` or `LEDGER_DSN`.

## Metrics

`/metrics` includes ledger queue depth, dropped entries, dropped critical entries, write
failures, request counts, worker/queue levels, and resource-tracker counters.

## Export

```bash
python3 experiments/scripts/export_ledger.py \
  --input experiments/results/ledger.jsonl \
  --output experiments/results/ledger.csv
```

The same script supports `.json` output.
