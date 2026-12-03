package workload

import (
	"encoding/json"
	"math/rand"
	"strings"
	"testing"
	"time"

	"rescue-ea/traffic-generator/internal/config"
)

func TestLegacyScenariosPreserveSeededSequence(t *testing.T) {
	scenarios := []struct {
		name         string
		mixNormal    int
		mixEmergency int
		mixMalicious int
	}{
		{name: "S1", mixNormal: 100},
		{name: "S2", mixEmergency: 100},
		{name: "S3", mixNormal: 80, mixMalicious: 20},
	}

	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			c := config.Config{
				RunID: "test", ScenarioID: scenario.name, Seed: 1234,
				MixNormal: scenario.mixNormal, MixEmergency: scenario.mixEmergency, MixMalicious: scenario.mixMalicious,
				CostNormalMinMS: 10, CostNormalMaxMS: 30,
				CostEmergencyMS: 20, CostMaliciousMS: 100,
			}
			generator := New(c)
			expectedRand := rand.New(rand.NewSource(c.Seed))
			for i := 1; i <= 100; i++ {
				value := expectedRand.Intn(100)
				cost := expectedRand.Intn(c.CostNormalMaxMS-c.CostNormalMinMS+1) + c.CostNormalMinMS
				label, method, deadline := "NORMAL_LEGITIMATE", "check_info", 2000
				switch {
				case value < c.MixNormal:
				case value < c.MixNormal+c.MixEmergency:
					label, method, cost, deadline = "EMERGENCY_LEGITIMATE", "request_rescue", c.CostEmergencyMS, 3000
				default:
					label, method, cost, deadline = "MALICIOUS", "request_rescue", c.CostMaliciousMS, 500
				}
				sourceGroup := "group-" + pad(expectedRand.Intn(8)+1)

				request, err := generator.NextRequest(timeZero())
				if err != nil {
					t.Fatal(err)
				}
				if request.RequestID != c.RunID+"-"+pad(i) ||
					request.Label != label || request.Method != method ||
					request.CostMS != cost || request.DeadlineMS != deadline ||
					request.SourceGroup != sourceGroup {
					t.Fatalf("request %d differs from legacy sequence: got %+v; want label=%s method=%s cost=%d deadline=%d group=%s",
						i, request, label, method, cost, deadline, sourceGroup)
				}
			}
		})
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
	if err := generator.SetIdentityTokens(tokens); err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 100; i++ {
		request, err := generator.NextRequest(timeZero())
		if err != nil {
			t.Fatal(err)
		}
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

func TestMaliciousMethodMixUsesConfiguredNonRescueMethod(t *testing.T) {
	c := config.Config{
		RunID: "test", ScenarioID: "S4", Seed: 21,
		MixMalicious:    100,
		CostNormalMinMS: 10, CostNormalMaxMS: 30,
		CostEmergencyMS: 20, CostMaliciousMS: 200,
		MaliciousBehavior: "method_mix",
		MaliciousMethodMix: []config.MethodWeight{
			{Method: "update_request", Weight: 3},
			{Method: "report_location", Weight: 1},
		},
	}
	generator := New(c)
	expectedRand := rand.New(rand.NewSource(c.Seed))
	for i := 0; i < 20; i++ {
		expectedRand.Intn(100)
		expectedRand.Intn(c.CostNormalMaxMS - c.CostNormalMinMS + 1)
		draw := expectedRand.Int63n(4)
		wantMethod := "update_request"
		if draw >= 3 {
			wantMethod = "report_location"
		}
		wantGroup := "group-" + pad(expectedRand.Intn(config.IdentitySourceGroupCount)+1)

		request, err := generator.NextRequest(timeZero())
		if err != nil {
			t.Fatal(err)
		}
		if request.Label != "MALICIOUS" || request.Method != wantMethod ||
			request.SourceGroup != wantGroup || request.CostMS != 200 {
			t.Fatalf("unexpected malicious request: %+v", request)
		}
	}
}

func TestRescueMimicHasSeparateLabel(t *testing.T) {
	c := config.Config{
		RunID: "test", ScenarioID: "S9", Seed: 22,
		MixMalicious:    100,
		CostNormalMinMS: 10, CostNormalMaxMS: 30,
		CostEmergencyMS: 20, CostMaliciousMS: 200,
		MaliciousBehavior: "rescue_mimic",
	}
	request, err := New(c).NextRequest(timeZero())
	if err != nil {
		t.Fatal(err)
	}
	if request.Label != "MALICIOUS_RESCUE_MIMIC" || request.Method != "request_rescue" {
		t.Fatalf("unexpected mimic request: %+v", request)
	}
}

func TestFewMaliciousIdentitiesAreSeparateFromLegitimateTokens(t *testing.T) {
	c := config.Config{
		RunID: "test", ScenarioID: "S4", Seed: 23,
		MixNormal:       50,
		MixMalicious:    50,
		CostNormalMinMS: 10, CostNormalMaxMS: 30,
		CostEmergencyMS: 20, CostMaliciousMS: 200,
		MaliciousSourcePattern: "few_identities",
		MaliciousIdentityCount: 2,
	}
	generator := New(c)
	if err := generator.SetIdentityTokens(identityTokensPerGroup()); err != nil {
		t.Fatal(err)
	}

	attackerTokens := make(map[string]bool)
	legitimateTokens := make(map[string]bool)
	for i := 0; i < 100; i++ {
		request, err := generator.NextRequest(timeZero())
		if err != nil {
			t.Fatal(err)
		}
		if request.IdentityToken == "" {
			t.Fatal("issued identity token missing")
		}
		if request.Label == "MALICIOUS" {
			if request.SourceGroup != "group-000001" {
				t.Fatalf("malicious source group=%q, want group-000001", request.SourceGroup)
			}
			attackerTokens[request.IdentityToken] = true
		} else {
			legitimateTokens[request.IdentityToken] = true
		}
	}
	if len(attackerTokens) != c.MaliciousIdentityCount {
		t.Fatalf("attacker identities=%d, want %d", len(attackerTokens), c.MaliciousIdentityCount)
	}
	for token := range attackerTokens {
		if legitimateTokens[token] {
			t.Fatal("attacker identity was also assigned to legitimate traffic")
		}
	}
}

func TestOneRequestPerIdentityDistributesAndStopsAtConfiguredCount(t *testing.T) {
	c := config.Config{
		RunID: "test", ScenarioID: "S10", Seed: 24,
		MixMalicious:    100,
		CostNormalMinMS: 10, CostNormalMaxMS: 30,
		CostEmergencyMS: 20, CostMaliciousMS: 200,
		MaliciousSourcePattern: "one_request_per_identity",
		MaliciousIdentityCount: 16,
	}
	generator := New(c)
	if err := generator.SetIdentityTokens(identityTokensPerGroup()); err != nil {
		t.Fatal(err)
	}

	seen := make(map[string]bool)
	groupCounts := make(map[string]int)
	for i := 0; i < c.MaliciousIdentityCount; i++ {
		request, err := generator.NextRequest(timeZero())
		if err != nil {
			t.Fatal(err)
		}
		if seen[request.IdentityToken] {
			t.Fatalf("identity token reused: %q", request.IdentityToken)
		}
		seen[request.IdentityToken] = true
		groupCounts[request.SourceGroup]++
	}
	if len(seen) != c.MaliciousIdentityCount || len(groupCounts) != 8 {
		t.Fatalf("identities=%d, source groups=%d", len(seen), len(groupCounts))
	}
	if _, err := generator.NextRequest(timeZero()); err == nil {
		t.Fatal("generator reused an identity after the configured one-shot pool was exhausted")
	}
}

func TestSourcePatternsRequireFullIssuedPools(t *testing.T) {
	c := config.Config{
		RunID: "test", ScenarioID: "S10", Seed: 25,
		MixMalicious:    100,
		CostNormalMinMS: 10, CostNormalMaxMS: 30,
		CostEmergencyMS: 20, CostMaliciousMS: 200,
		MaliciousSourcePattern: "few_identities",
		MaliciousIdentityCount: 1,
	}
	if err := New(c).SetIdentityTokens(map[string][]string{"group-000001": {"token"}}); err == nil {
		t.Fatal("accepted an incomplete server-issued identity pool")
	}
	if _, err := New(c).NextRequest(timeZero()); err == nil {
		t.Fatal("generated a source-pattern request without issued identities")
	}
}

func identityTokensPerGroup() map[string][]string {
	tokens := make(map[string][]string, 8)
	for group := 1; group <= 8; group++ {
		name := "group-" + pad(group)
		for i := 0; i < 20; i++ {
			tokens[name] = append(tokens[name], name+"-token-"+pad(i+1))
		}
	}
	return tokens
}

func timeZero() time.Time {
	return time.Time{}
}
