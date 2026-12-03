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
	RequestID     string `json:"request_id"`
	IdentityToken string `json:"-"`
	ScenarioID    string `json:"scenario_id"`
	RunID         string `json:"run_id"`
	Label         string `json:"label"`
	Method        string `json:"method"`
	SourceGroup   string `json:"source_group"`
	CostMS        int    `json:"cost_ms"`
	DeadlineMS    int    `json:"deadline_ms"`
	Interarrival  int64  `json:"interarrival_ms"`
	Seed          int64  `json:"seed"`
	SentAtUnixNS  int64  `json:"sent_at_unix_ns"`
	StatusCode    int    `json:"status_code,omitempty"`
	LatencyMS     int64  `json:"latency_ms,omitempty"`
}

type Generator struct {
	Config              config.Config
	Rand                *rand.Rand
	mu                  sync.Mutex
	sent                int
	tokens              map[string][]string
	nextToken           map[string]int
	maliciousTokens     []sourceIdentity
	maliciousRequests   int
	identityTokensReady bool
}

type sourceIdentity struct {
	group string
	token string
}

const maxAttackerIdentitiesPerGroup = 10

func New(c config.Config) *Generator {
	return &Generator{
		Config:    c,
		Rand:      rand.New(rand.NewSource(c.Seed)),
		tokens:    make(map[string][]string),
		nextToken: make(map[string]int),
	}
}

func (g *Generator) SetIdentityTokens(tokens map[string][]string) error {
	pools := make(map[string][]string, len(tokens))
	for group, values := range tokens {
		pools[group] = append([]string(nil), values...)
	}

	var maliciousTokens []sourceIdentity
	attackerCountByGroup := make(map[string]int, config.IdentitySourceGroupCount)
	switch g.Config.MaliciousSourcePattern {
	case "":
	case "few_identities":
		if g.Config.MaliciousIdentityCount < 1 || g.Config.MaliciousIdentityCount > maxAttackerIdentitiesPerGroup {
			return fmt.Errorf("few_identities requires 1-%d attacker identities", maxAttackerIdentitiesPerGroup)
		}
	case "one_request_per_identity":
		if g.Config.MaliciousIdentityCount < config.IdentitySourceGroupCount || g.Config.MaliciousIdentityCount > config.IdentitySourceGroupCount*maxAttackerIdentitiesPerGroup {
			return fmt.Errorf("one_request_per_identity requires %d-%d attacker identities", config.IdentitySourceGroupCount, config.IdentitySourceGroupCount*maxAttackerIdentitiesPerGroup)
		}
	default:
		return fmt.Errorf("unsupported malicious source pattern %q", g.Config.MaliciousSourcePattern)
	}

	if g.Config.MaliciousSourcePattern != "" {
		for groupNumber := 1; groupNumber <= config.IdentitySourceGroupCount; groupNumber++ {
			group := "group-" + pad(groupNumber)
			if len(pools[group]) < config.MaxIdentityTokensPerGroup {
				return fmt.Errorf("%s requires %d issued identity tokens for each source group", g.Config.MaliciousSourcePattern, config.MaxIdentityTokensPerGroup)
			}
		}
	}

	switch g.Config.MaliciousSourcePattern {
	case "few_identities":
		attackerCountByGroup["group-"+pad(1)] = g.Config.MaliciousIdentityCount
	case "one_request_per_identity":
		for i := 0; i < g.Config.MaliciousIdentityCount; i++ {
			groupNumber := i%config.IdentitySourceGroupCount + 1
			group := "group-" + pad(groupNumber)
			tokenIndex := i / config.IdentitySourceGroupCount
			maliciousTokens = append(maliciousTokens, sourceIdentity{
				group: group,
				token: pools[group][tokenIndex],
			})
			attackerCountByGroup[group]++
		}
	}

	if g.Config.MaliciousSourcePattern == "few_identities" {
		group := "group-" + pad(1)
		for i := 0; i < g.Config.MaliciousIdentityCount; i++ {
			maliciousTokens = append(maliciousTokens, sourceIdentity{group: group, token: pools[group][i]})
		}
	}

	g.mu.Lock()
	defer g.mu.Unlock()
	g.tokens = make(map[string][]string, len(pools))
	g.nextToken = make(map[string]int, len(pools))
	for group, values := range pools {
		start := attackerCountByGroup[group]
		if start > len(values) {
			return fmt.Errorf("%s has too few identity tokens for %s", g.Config.MaliciousSourcePattern, group)
		}
		g.tokens[group] = append([]string(nil), values[start:]...)
		g.nextToken[group] = 0
	}
	g.maliciousTokens = maliciousTokens
	g.maliciousRequests = 0
	g.identityTokensReady = true
	return nil
}

func (g *Generator) NextRequest(previous time.Time) (RequestLabel, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.sent++
	value := g.Rand.Intn(100)
	label := "NORMAL_LEGITIMATE"
	method := "check_info"
	cost := g.Rand.Intn(g.Config.CostNormalMaxMS-g.Config.CostNormalMinMS+1) + g.Config.CostNormalMinMS
	deadline := 2000
	malicious := false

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
		malicious = true
		method = "request_rescue"
		cost = g.Config.CostMaliciousMS
		deadline = 500
		switch g.Config.MaliciousBehavior {
		case "method_mix":
			var err error
			method, err = g.chooseMaliciousMethod()
			if err != nil {
				return RequestLabel{}, err
			}
		case "rescue_mimic":
			label = "MALICIOUS_RESCUE_MIMIC"
		}
	}

	now := time.Now()
	interarrival := int64(0)
	if !previous.IsZero() {
		interarrival = now.Sub(previous).Milliseconds()
	}
	sourceGroup := "group-" + pad(g.Rand.Intn(config.IdentitySourceGroupCount)+1)
	var identityToken string
	if malicious && g.Config.MaliciousSourcePattern != "" {
		if !g.identityTokensReady || len(g.maliciousTokens) == 0 {
			return RequestLabel{}, fmt.Errorf("malicious source pattern requires issued identity tokens")
		}
		index := g.maliciousRequests
		if g.Config.MaliciousSourcePattern == "few_identities" {
			index %= len(g.maliciousTokens)
		} else if g.Config.MaliciousSourcePattern == "one_request_per_identity" && index >= len(g.maliciousTokens) {
			return RequestLabel{}, fmt.Errorf("one_request_per_identity exhausted its %d identities", len(g.maliciousTokens))
		}
		identity := g.maliciousTokens[index]
		sourceGroup = identity.group
		identityToken = identity.token
		g.maliciousRequests++
	} else if tokens := g.tokens[sourceGroup]; len(tokens) > 0 {
		index := g.nextToken[sourceGroup] % len(tokens)
		identityToken = tokens[index]
		g.nextToken[sourceGroup]++
	}

	return RequestLabel{
		RequestID:     g.Config.RunID + "-" + pad(g.sent),
		IdentityToken: identityToken,
		ScenarioID:    g.Config.ScenarioID,
		RunID:         g.Config.RunID,
		Label:         label,
		Method:        method,
		SourceGroup:   sourceGroup,
		CostMS:        cost,
		DeadlineMS:    deadline,
		Interarrival:  interarrival,
		Seed:          g.Config.Seed,
		SentAtUnixNS:  now.UnixNano(),
	}, nil
}

func (g *Generator) chooseMaliciousMethod() (string, error) {
	var total int64
	for _, entry := range g.Config.MaliciousMethodMix {
		total += int64(entry.Weight)
	}
	if total <= 0 {
		return "", fmt.Errorf("malicious method mix has no positive weight")
	}
	draw := g.Rand.Int63n(total)
	for _, entry := range g.Config.MaliciousMethodMix {
		weight := int64(entry.Weight)
		if draw < weight {
			return entry.Method, nil
		}
		draw -= weight
	}
	return "", fmt.Errorf("malicious method mix selection failed")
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
