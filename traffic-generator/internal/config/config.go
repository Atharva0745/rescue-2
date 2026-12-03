package config

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
)

const (
	IdentitySourceGroupCount  = 8
	MaxIdentityTokensPerGroup = 20
)

type MethodWeight struct {
	Method string `json:"method"`
	Weight int    `json:"weight"`
}

type Config struct {
	ScenarioID             string         `json:"scenario_id"`
	RunID                  string         `json:"run_id"`
	Seed                   int64          `json:"seed"`
	TargetURL              string         `json:"target_url"`
	Rate                   int            `json:"max_request_rate"`
	DurationSeconds        int            `json:"duration_seconds"`
	MixNormal              int            `json:"mix_normal_percent"`
	MixEmergency           int            `json:"mix_emergency_percent"`
	MixMalicious           int            `json:"mix_malicious_percent"`
	CostNormalMinMS        int            `json:"cost_normal_min_ms"`
	CostNormalMaxMS        int            `json:"cost_normal_max_ms"`
	CostEmergencyMS        int            `json:"cost_emergency_ms"`
	CostMaliciousMS        int            `json:"cost_malicious_ms"`
	MaliciousBehavior      string         `json:"malicious_behavior,omitempty"`
	MaliciousMethodMix     []MethodWeight `json:"malicious_method_mix,omitempty"`
	MaliciousSourcePattern string         `json:"malicious_source_pattern,omitempty"`
	MaliciousIdentityCount int            `json:"malicious_identity_count,omitempty"`
	RequestTimeoutS        int            `json:"request_timeout_seconds"`
	MaxConfigRate          int            `json:"safety_max_request_rate"`
	MaxDurationS           int            `json:"safety_max_duration_seconds"`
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
	if err := c.validateMaliciousBehavior(); err != nil {
		return err
	}
	if err := c.validateMaliciousSourcePattern(); err != nil {
		return err
	}
	return ValidateTarget(c.TargetURL)
}

func (c Config) validateMaliciousBehavior() error {
	switch c.MaliciousBehavior {
	case "", "legacy":
		if len(c.MaliciousMethodMix) != 0 {
			return fmt.Errorf("malicious_method_mix requires malicious_behavior=method_mix")
		}
	case "method_mix":
		if len(c.MaliciousMethodMix) == 0 {
			return fmt.Errorf("malicious_behavior=method_mix requires malicious_method_mix")
		}
		var total int64
		seen := make(map[string]bool, len(c.MaliciousMethodMix))
		for i, entry := range c.MaliciousMethodMix {
			switch entry.Method {
			case "check_info", "report_location", "update_request":
			default:
				return fmt.Errorf("malicious_method_mix[%d] must use a non-rescue method", i)
			}
			if seen[entry.Method] {
				return fmt.Errorf("malicious_method_mix contains duplicate method %q", entry.Method)
			}
			seen[entry.Method] = true
			if entry.Weight <= 0 {
				return fmt.Errorf("malicious_method_mix[%d].weight must be positive", i)
			}
			if int64(entry.Weight) > int64(^uint64(0)>>1)-total {
				return fmt.Errorf("malicious_method_mix weights exceed the supported total")
			}
			total += int64(entry.Weight)
		}
	case "rescue_mimic":
		if len(c.MaliciousMethodMix) != 0 {
			return fmt.Errorf("malicious_behavior=rescue_mimic cannot define malicious_method_mix")
		}
	default:
		return fmt.Errorf("unsupported malicious_behavior %q", c.MaliciousBehavior)
	}
	return nil
}

func (c Config) validateMaliciousSourcePattern() error {
	switch c.MaliciousSourcePattern {
	case "":
		if c.MaliciousIdentityCount != 0 {
			return fmt.Errorf("malicious_identity_count requires malicious_source_pattern")
		}
	case "few_identities":
		if c.MaliciousIdentityCount < 1 || c.MaliciousIdentityCount > 10 {
			return fmt.Errorf("few_identities requires malicious_identity_count in [1, 10]")
		}
	case "one_request_per_identity":
		if c.MaliciousIdentityCount < IdentitySourceGroupCount || c.MaliciousIdentityCount > IdentitySourceGroupCount*10 {
			return fmt.Errorf("one_request_per_identity requires malicious_identity_count in [%d, %d]", IdentitySourceGroupCount, IdentitySourceGroupCount*10)
		}
	default:
		return fmt.Errorf("unsupported malicious_source_pattern %q", c.MaliciousSourcePattern)
	}
	return nil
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
