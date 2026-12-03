package config

import (
	"path/filepath"
	"testing"
)

func TestValidateTarget(t *testing.T) {
	for _, target := range []string{"http://127.0.0.1:8080/v1/requests", "http://localhost:8080/v1/requests"} {
		if err := ValidateTarget(target); err != nil {
			t.Fatalf("%s rejected: %v", target, err)
		}
	}
	for _, target := range []string{"http://example.com/v1/requests", "http://192.168.1.10/v1/requests"} {
		if err := ValidateTarget(target); err == nil {
			t.Fatalf("%s accepted", target)
		}
	}
}

func TestS4S5AttackScenariosLoad(t *testing.T) {
	scenarios := []struct {
		file         string
		id           string
		mixNormal    int
		mixMalicious int
	}{
		{file: "s4.json", id: "S4", mixNormal: 60, mixMalicious: 40},
		{file: "s5.json", id: "S5", mixNormal: 50, mixMalicious: 50},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.id, func(t *testing.T) {
			configPath := filepath.Join("..", "..", "scenarios", scenario.file)
			c, err := Load(configPath)
			if err != nil {
				t.Fatal(err)
			}
			if c.ScenarioID != scenario.id ||
				c.MixNormal != scenario.mixNormal ||
				c.MixMalicious != scenario.mixMalicious ||
				c.MaliciousBehavior != "method_mix" ||
				c.MaliciousSourcePattern != "few_identities" ||
				c.MaliciousIdentityCount != 4 {
				t.Fatalf("unexpected attack scenario configuration: %+v", c)
			}
		})
	}
}
