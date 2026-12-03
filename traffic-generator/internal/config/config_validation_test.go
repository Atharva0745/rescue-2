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
