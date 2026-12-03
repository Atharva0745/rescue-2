package config

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
)

type Config struct {
	ScenarioID      string `json:"scenario_id"`
	RunID           string `json:"run_id"`
	Seed            int64  `json:"seed"`
	TargetURL       string `json:"target_url"`
	Rate            int    `json:"max_request_rate"`
	DurationSeconds int    `json:"duration_seconds"`
	MixNormal       int    `json:"mix_normal_percent"`
	MixEmergency    int    `json:"mix_emergency_percent"`
	MixMalicious    int    `json:"mix_malicious_percent"`
	CostNormalMinMS int    `json:"cost_normal_min_ms"`
	CostNormalMaxMS int    `json:"cost_normal_max_ms"`
	CostEmergencyMS int    `json:"cost_emergency_ms"`
	CostMaliciousMS int    `json:"cost_malicious_ms"`
	RequestTimeoutS int    `json:"request_timeout_seconds"`
	MaxConfigRate   int    `json:"safety_max_request_rate"`
	MaxDurationS    int    `json:"safety_max_duration_seconds"`
}

func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return Config{}, err
	}
	if err := c.Validate(); err != nil {
		return Config{}, err
	}
	return c, nil
}

func (c Config) Validate() error {
	if c.Rate < 1 || c.Rate > c.MaxConfigRate {
		return fmt.Errorf("request rate must be between 1 and %d", c.MaxConfigRate)
	}
	if c.DurationSeconds < 1 || c.DurationSeconds > c.MaxDurationS {
		return fmt.Errorf("duration must be between 1 and %d seconds", c.MaxDurationS)
	}
	mix := c.MixNormal + c.MixEmergency + c.MixMalicious
	if mix != 100 {
		return fmt.Errorf("traffic mix totals %d, want 100", mix)
	}
	return ValidateTarget(c.TargetURL)
}

func ValidateTarget(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("invalid target URL: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("target scheme must be http or https")
	}
	host := u.Hostname()
	ip := net.ParseIP(host)
	if ip == nil {
		if host != "localhost" {
			return fmt.Errorf("refusing non-loopback host %q", host)
		}
		return nil
	}
	if !ip.IsLoopback() {
		return fmt.Errorf("refusing non-loopback target %q", host)
	}
	return nil
}
