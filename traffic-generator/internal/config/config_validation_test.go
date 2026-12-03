package config

import "testing"

func TestRateAndDurationCaps(t *testing.T) {
	c := Config{
		TargetURL:       "http://127.0.0.1:8080/v1/requests",
		Rate:            200,
		DurationSeconds: 400,
		MixNormal:       100,
		MaxConfigRate:   100,
		MaxDurationS:    300,
	}
	if err := c.Validate(); err == nil {
		t.Fatal("over-cap rate accepted")
	}
	c.Rate = 50
	c.DurationSeconds = 400
	if err := c.Validate(); err == nil {
		t.Fatal("over-cap duration accepted")
	}
	c.DurationSeconds = 10
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestValidatesMaliciousBehaviorAndSourcePatterns(t *testing.T) {
	c := validScenarioConfig()
	c.MaliciousBehavior = "method_mix"
	c.MaliciousMethodMix = []MethodWeight{
		{Method: "update_request", Weight: 3},
		{Method: "report_location", Weight: 1},
	}
	c.MaliciousSourcePattern = "few_identities"
	c.MaliciousIdentityCount = 4
	if err := c.Validate(); err != nil {
		t.Fatalf("valid configurable attack rejected: %v", err)
	}

	c.MaliciousBehavior = "rescue_mimic"
	c.MaliciousMethodMix = nil
	c.MaliciousSourcePattern = "one_request_per_identity"
	c.MaliciousIdentityCount = IdentitySourceGroupCount * 10
	if err := c.Validate(); err != nil {
		t.Fatalf("valid rescue mimic rejected: %v", err)
	}
}

func TestRejectsInvalidMaliciousBehaviorAndSourcePatterns(t *testing.T) {
	tests := []struct {
		name   string
		change func(*Config)
	}{
		{
			name: "rescue in method mix",
			change: func(c *Config) {
				c.MaliciousBehavior = "method_mix"
				c.MaliciousMethodMix = []MethodWeight{{Method: "request_rescue", Weight: 1}}
			},
		},
		{
			name: "missing method mix",
			change: func(c *Config) {
				c.MaliciousBehavior = "method_mix"
			},
		},
		{
			name: "method mix without behavior",
			change: func(c *Config) {
				c.MaliciousMethodMix = []MethodWeight{{Method: "check_info", Weight: 1}}
			},
		},
		{
			name: "mimic with method mix",
			change: func(c *Config) {
				c.MaliciousBehavior = "rescue_mimic"
				c.MaliciousMethodMix = []MethodWeight{{Method: "update_request", Weight: 1}}
			},
		},
		{
			name: "few identities above partition",
			change: func(c *Config) {
				c.MaliciousSourcePattern = "few_identities"
				c.MaliciousIdentityCount = 11
			},
		},
		{
			name: "one-shot identities below distributed minimum",
			change: func(c *Config) {
				c.MaliciousSourcePattern = "one_request_per_identity"
				c.MaliciousIdentityCount = IdentitySourceGroupCount - 1
			},
		},
		{
			name: "one-shot identities above pool",
			change: func(c *Config) {
				c.MaliciousSourcePattern = "one_request_per_identity"
				c.MaliciousIdentityCount = IdentitySourceGroupCount*10 + 1
			},
		},
		{
			name: "identity count without pattern",
			change: func(c *Config) {
				c.MaliciousIdentityCount = 1
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			c := validScenarioConfig()
			test.change(&c)
			if err := c.Validate(); err == nil {
				t.Fatal("invalid malicious configuration accepted")
			}
		})
	}
}

func validScenarioConfig() Config {
	return Config{
		TargetURL:       "http://127.0.0.1:8080/v1/requests",
		Rate:            10,
		DurationSeconds: 10,
		MixMalicious:    100,
		MaxConfigRate:   20,
		MaxDurationS:    300,
	}
}
