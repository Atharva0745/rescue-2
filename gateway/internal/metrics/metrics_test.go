package metrics

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMetricsExposeDecisionsLatencyAndLedger(t *testing.T) {
	registry := NewRegistry()
	registry.ObserveDecision("admit", "OK")
	registry.RequestCompleted(20_000)
	registry.SetLedger(2, 1, 0, 3)
	registry.SetReserve(1, 2)

	response := httptest.NewRecorder()
	registry.Handler(response, httptest.NewRequest("GET", "/metrics", nil))
	body := response.Body.String()
	for _, expected := range []string{
		`rescue_decisions_total{decision="admit",reason="OK"} 1`,
		`rescue_request_latency_seconds_count 1`,
		`rescue_ledger_buffer_depth 2`,
		`rescue_ledger_write_failures_total 3`,
		`rescue_reserve_in_use 1`,
	} {
		if !strings.Contains(body, expected) {
			t.Fatalf("metrics missing %q:\n%s", expected, body)
		}
	}
}
