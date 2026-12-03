package ledger

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

type PostgresSink struct {
	db *sql.DB
}

func OpenPostgres(dsn string) (*PostgresSink, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("open PostgreSQL ledger: %w", err)
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)
	return &PostgresSink{db: db}, nil
}

func (s *PostgresSink) Write(ctx context.Context, event Event) error {
	switch event.Type {
	case "run_started", "run_finished":
		_, err := s.db.ExecContext(ctx, `
			INSERT INTO runs (run_id, scenario_id, seed, config_hash, git_commit, hardware_notes, started_at, ended_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
			ON CONFLICT (run_id) DO UPDATE SET ended_at = EXCLUDED.ended_at`,
			event.RunID, event.ScenarioID, event.Seed, event.ConfigHash, event.GitCommit,
			event.HardwareNotes, nullableTime(event.StartedAt), nullableTime(event.FinishedAt))
		return err
	case "request":
		_, err := s.db.ExecContext(ctx, `
			INSERT INTO requests (request_id, run_id, source_group, method, request_bytes, deadline_ms, arrived_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7)`,
			event.RequestID, event.RunID, event.SourceGroup, event.Method,
			event.RequestBytes, event.DeadlineMS, nullableTime(event.ArrivedAt))
		return err
	case "decision":
		features, err := json.Marshal(event.Features)
		if err != nil {
			return err
		}
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if _, err = tx.ExecContext(ctx,
			`INSERT INTO features (request_id, feature_snapshot, captured_at) VALUES ($1,$2,$3)`,
			event.RequestID, string(features), nullableTime(event.ArrivedAt)); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `
			INSERT INTO decisions (request_id, decision, reason_code, policy_version, model_version, input_snapshot, decided_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7)`,
			event.RequestID, event.Decision, event.ReasonCode, event.PolicyVersion,
			event.ModelVersion, string(features), nullableTime(event.ArrivedAt)); err != nil {
			return err
		}
		return tx.Commit()
	case "execution":
		_, err := s.db.ExecContext(ctx, `
			INSERT INTO executions (request_id, started_at, finished_at, completion_status, actual_cpu_ms, orphaned_ms)
			VALUES ($1,$2,$3,$4,$5,$6)`,
			event.RequestID, nullableTime(event.StartedAt), nullableTime(event.FinishedAt),
			event.CompletionStatus, event.ActualCPUMS, event.OrphanedMS)
		return err
	default:
		return fmt.Errorf("unsupported ledger event type %q", event.Type)
	}
}

func nullableTime(value time.Time) any {
	if value.IsZero() {
		return nil
	}
	return value
}

func (s *PostgresSink) Close() error {
	return s.db.Close()
}
