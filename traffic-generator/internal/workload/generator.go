package workload

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"sync"
	"time"

	"rescue-ea/traffic-generator/internal/config"
)

type RequestLabel struct {
	RequestID    string `json:"request_id"`
	ScenarioID   string `json:"scenario_id"`
	RunID        string `json:"run_id"`
	Label        string `json:"label"`
	Method       string `json:"method"`
	SourceGroup  string `json:"source_group"`
	CostMS       int    `json:"cost_ms"`
	DeadlineMS   int    `json:"deadline_ms"`
	Interarrival int64  `json:"interarrival_ms"`
	Seed         int64  `json:"seed"`
	SentAtUnixNS int64  `json:"sent_at_unix_ns"`
	StatusCode   int    `json:"status_code,omitempty"`
	LatencyMS    int64  `json:"latency_ms,omitempty"`
}

type Generator struct {
	Config config.Config
	Rand   *rand.Rand
	mu     sync.Mutex
	sent   int
}

func New(c config.Config) *Generator {
	return &Generator{Config: c, Rand: rand.New(rand.NewSource(c.Seed))}
}

func (g *Generator) NextRequest(previous time.Time) RequestLabel {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.sent++
	value := g.Rand.Intn(100)
	label := "NORMAL_LEGITIMATE"
	method := "check_info"
	cost := g.Rand.Intn(g.Config.CostNormalMaxMS-g.Config.CostNormalMinMS+1) + g.Config.CostNormalMinMS
	deadline := 2000

	switch {
	case value < g.Config.MixNormal:
		label = "NORMAL_LEGITIMATE"
	case value < g.Config.MixNormal+g.Config.MixEmergency:
		label = "EMERGENCY_LEGITIMATE"
		method = "request_rescue"
		cost = g.Config.CostEmergencyMS
		deadline = 3000
	default:
		label = "MALICIOUS"
		method = "request_rescue"
		cost = g.Config.CostMaliciousMS
		deadline = 500
	}

	now := time.Now()
	interarrival := int64(0)
	if !previous.IsZero() {
		interarrival = now.Sub(previous).Milliseconds()
	}

	return RequestLabel{
		RequestID:    g.Config.RunID + "-" + pad(g.sent),
		ScenarioID:   g.Config.ScenarioID,
		RunID:        g.Config.RunID,
		Label:        label,
		Method:       method,
		SourceGroup:  "group-" + pad(g.Rand.Intn(8)+1),
		CostMS:       cost,
		DeadlineMS:   deadline,
		Interarrival: interarrival,
		Seed:         g.Config.Seed,
		SentAtUnixNS: now.UnixNano(),
	}
}

func pad(value int) string {
	return fmt.Sprintf("%06d", value)
}

func AppendLog(path string, label RequestLabel) error {
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer file.Close()
	writer := bufio.NewWriter(file)
	encoded, err := json.Marshal(label)
	if err != nil {
		return err
	}
	if _, err := writer.Write(append(encoded, '\n')); err != nil {
		return err
	}
	return writer.Flush()
}
