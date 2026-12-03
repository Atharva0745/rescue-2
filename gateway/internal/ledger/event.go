package ledger

import (
	"encoding/json"
	"time"
)

type Event struct {
	Type             string         `json:"type"`
	RunID            string         `json:"run_id,omitempty"`
	ScenarioID       string         `json:"scenario_id,omitempty"`
	Seed             int64          `json:"seed,omitempty"`
	ConfigHash       string         `json:"config_hash,omitempty"`
	GitCommit        string         `json:"git_commit,omitempty"`
	HardwareNotes    string         `json:"hardware_notes,omitempty"`
	RequestID        string         `json:"request_id,omitempty"`
	SourceGroup      string         `json:"source_group,omitempty"`
	Method           string         `json:"method,omitempty"`
	RequestBytes     int            `json:"request_bytes,omitempty"`
	DeadlineMS       int64          `json:"deadline_ms,omitempty"`
	ArrivedAt        time.Time      `json:"arrived_at,omitempty"`
	Decision         string         `json:"decision,omitempty"`
	ReasonCode       string         `json:"reason_code,omitempty"`
	PolicyVersion    string         `json:"policy_version,omitempty"`
	ModelVersion     string         `json:"model_version,omitempty"`
	Features         map[string]any `json:"features,omitempty"`
	StartedAt        time.Time      `json:"started_at,omitempty"`
	FinishedAt       time.Time      `json:"finished_at,omitempty"`
	CompletionStatus string         `json:"completion_status,omitempty"`
	ActualCPUMS      *float64       `json:"actual_cpu_ms,omitempty"`
	OrphanedMS       int64          `json:"orphaned_ms,omitempty"`
	Critical         bool           `json:"critical,omitempty"`
}

type Stats struct {
	Depth           int
	Dropped         uint64
	DroppedCritical uint64
	WriteFailures   uint64
}

func (e Event) MarshalJSON() ([]byte, error) {
	type alias Event
	return json.Marshal(struct {
		alias
		ArrivedAt  *time.Time `json:"arrived_at,omitempty"`
		StartedAt  *time.Time `json:"started_at,omitempty"`
		FinishedAt *time.Time `json:"finished_at,omitempty"`
	}{
		alias:      alias(e),
		ArrivedAt:  nonzeroTime(e.ArrivedAt),
		StartedAt:  nonzeroTime(e.StartedAt),
		FinishedAt: nonzeroTime(e.FinishedAt),
	})
}

func nonzeroTime(value time.Time) *time.Time {
	if value.IsZero() {
		return nil
	}
	return &value
}
