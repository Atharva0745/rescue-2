package config

import (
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
