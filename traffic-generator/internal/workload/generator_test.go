package workload

import (
	"encoding/json"
	"strings"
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

func TestIssuedIdentityTokensFollowSourceGroupAndAreNotLogged(t *testing.T) {
	c := config.Config{
		RunID: "test", ScenarioID: "S2", Seed: 4321,
		MixEmergency:    100,
		CostNormalMinMS: 10, CostNormalMaxMS: 30,
		CostEmergencyMS: 20, CostMaliciousMS: 100,
	}
	generator := New(c)
	tokens := make(map[string][]string)
	for group := 1; group <= 8; group++ {
		name := "group-" + pad(group)
		tokens[name] = []string{"issued-" + name}
	}
	generator.SetIdentityTokens(tokens)

	for i := 0; i < 100; i++ {
		request := generator.NextRequest(timeZero())
		if request.IdentityToken != "issued-"+request.SourceGroup {
			t.Fatalf("token %q does not match group %q", request.IdentityToken, request.SourceGroup)
		}
		encoded, err := json.Marshal(request)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(encoded), request.IdentityToken) {
			t.Fatal("identity token leaked into the workload log")
		}
	}
}

func timeZero() time.Time {
	return time.Time{}
}
