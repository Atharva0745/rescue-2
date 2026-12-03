package workload

import (
	"testing"
	"time"

	"rescue-ea/traffic-generator/internal/config"
)

func TestSeedProducesSameSequence(t *testing.T) {
	c := config.Config{
		RunID: "test", ScenarioID: "S1", Seed: 1234,
		MixNormal:       100,
		CostNormalMinMS: 10, CostNormalMaxMS: 30,
		CostEmergencyMS: 20, CostMaliciousMS: 100,
	}
	a := New(c)
	b := New(c)
	for i := 0; i < 100; i++ {
		ar := a.NextRequest(timeZero())
		br := b.NextRequest(timeZero())
		if ar.RequestID != br.RequestID || ar.SourceGroup != br.SourceGroup || ar.CostMS != br.CostMS {
			t.Fatalf("sequence differs at index %d", i)
		}
	}
}

func timeZero() time.Time {
	return time.Time{}
}
