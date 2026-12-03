CREATE TABLE IF NOT EXISTS runs (
    run_id TEXT PRIMARY KEY,
    scenario_id TEXT NOT NULL DEFAULT '',
    seed BIGINT NOT NULL DEFAULT 0,
    config_hash TEXT NOT NULL DEFAULT '',
    git_commit TEXT NOT NULL DEFAULT '',
    hardware_notes TEXT NOT NULL DEFAULT '',
    started_at TIMESTAMPTZ,
    ended_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS requests (
    id BIGSERIAL PRIMARY KEY,
    request_id TEXT NOT NULL,
    run_id TEXT NOT NULL DEFAULT '',
    source_group TEXT NOT NULL DEFAULT '',
    method TEXT NOT NULL DEFAULT '',
    request_bytes INTEGER NOT NULL DEFAULT 0,
    deadline_ms BIGINT NOT NULL DEFAULT 0,
    arrived_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS requests_run_id_idx ON requests(run_id);
CREATE INDEX IF NOT EXISTS requests_request_id_idx ON requests(request_id);

CREATE TABLE IF NOT EXISTS features (
    id BIGSERIAL PRIMARY KEY,
    request_id TEXT NOT NULL,
    feature_snapshot JSONB NOT NULL DEFAULT '{}'::jsonb,
    captured_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS decisions (
    id BIGSERIAL PRIMARY KEY,
    request_id TEXT NOT NULL,
    decision TEXT NOT NULL,
    reason_code TEXT NOT NULL,
    policy_version TEXT NOT NULL DEFAULT '',
    model_version TEXT NOT NULL DEFAULT '',
    input_snapshot JSONB NOT NULL DEFAULT '{}'::jsonb,
    decided_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS decisions_request_id_idx ON decisions(request_id);

CREATE TABLE IF NOT EXISTS executions (
    id BIGSERIAL PRIMARY KEY,
    request_id TEXT NOT NULL,
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ,
    completion_status TEXT NOT NULL,
    actual_cpu_ms DOUBLE PRECISION,
    orphaned_ms BIGINT NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS executions_request_id_idx ON executions(request_id);

CREATE TABLE IF NOT EXISTS models (
    model_id TEXT PRIMARY KEY,
    model_type TEXT NOT NULL,
    algorithm TEXT NOT NULL,
    metrics JSONB NOT NULL DEFAULT '{}'::jsonb,
    training_run_ids TEXT[] NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
