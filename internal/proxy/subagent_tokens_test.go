package proxy

import (
	"antigravity-mobile/internal/cockpit"
	"math"
	"testing"
)

func TestSubagentSessionTokenRollup_PreservesContextWindowAndSumsDescendants(t *testing.T) {
	ClearSubagentTokenCaches()
	t.Cleanup(ClearSubagentTokenCaches)

	origLookup := lookupDirectSubagentChildren
	origResolve := resolveSubagentSessionUsage
	t.Cleanup(func() {
		lookupDirectSubagentChildren = origLookup
		resolveSubagentSessionUsage = origResolve
	})

	// Multi-level tree: parent -> sub-1 -> sub-1a, plus parent -> sub-2 (registered via trajectory)
	lookupDirectSubagentChildren = func(parentID string) []string {
		switch parentID {
		case "parent-conv":
			return []string{"sub-1"}
		case "sub-1":
			return []string{"sub-1a"}
		default:
			return nil
		}
	}
	registerSubagentLink("parent-conv", "sub-2")

	resolveSubagentSessionUsage = func(convID, fallbackModel string) *cockpit.ConversationSessionUsage {
		switch convID {
		case "sub-1":
			return &cockpit.ConversationSessionUsage{
				InputTokens:      12000,
				OutputTokens:     3000,
				CacheReadTokens:  30000,
				ThinkingTokens:   1500,
				Steps:            4,
				EstimatedCostUSD: 0.045,
			}
		case "sub-1a":
			return &cockpit.ConversationSessionUsage{
				InputTokens:      5000,
				OutputTokens:     1000,
				CacheReadTokens:  10000,
				ThinkingTokens:   400,
				Steps:            2,
				EstimatedCostUSD: 0.015,
			}
		case "sub-2":
			return &cockpit.ConversationSessionUsage{
				InputTokens:      8000,
				OutputTokens:     2000,
				CacheReadTokens:  20000,
				ThinkingTokens:   600,
				Steps:            3,
				EstimatedCostUSD: 0.030,
			}
		default:
			return nil
		}
	}

	p := &Proxy{}
	base := &ContextMeterItem{
		UsedTokens:             50000,
		MaxTokens:              200000,
		Percentage:             25.0,
		InputTokens:            4000,
		OutputTokens:           800,
		CacheReadTokens:        45200,
		ThinkingTokens:         300,
		ModelName:              "Gemini 4 Carbon (High)",
		SessionSteps:           5,
		SessionInputTokens:     20000,
		SessionOutputTokens:    4000,
		SessionCacheReadTokens: 80000,
		SessionThinkingTokens:  1200,
		SessionTotalTokens:     104000,
		SessionCostUSD:         0.110,
	}

	got := p.enrichContextMeterWithUpstream("parent-conv", 0, "", base)
	if got == nil {
		t.Fatalf("expected non-nil meter")
	}
	// Context window ring must strictly reflect the main conversation only
	if got.UsedTokens != 50000 || got.MaxTokens != 200000 || got.Percentage != 25.0 {
		t.Fatalf("context window mutated unexpectedly: used=%d max=%d pct=%v", got.UsedTokens, got.MaxTokens, got.Percentage)
	}
	if got.SubagentCount != 3 || got.SubagentSteps != 9 {
		t.Fatalf("unexpected subagent count/steps: count=%d steps=%d", got.SubagentCount, got.SubagentSteps)
	}
	// Subagent total = (12k+3k+30k) + (5k+1k+10k) + (8k+2k+20k) = 45k + 16k + 30k = 91,000
	if got.SubagentTotalTokens != 91000 {
		t.Fatalf("SubagentTotalTokens = %d, want 91000", got.SubagentTotalTokens)
	}
	if got.MainSessionTotalTokens != 104000 || got.MainSessionSteps != 5 {
		t.Fatalf("MainSession breakdown wrong: tok=%d steps=%d", got.MainSessionTotalTokens, got.MainSessionSteps)
	}
	if got.SessionTotalTokens != 195000 || got.SessionSteps != 14 {
		t.Fatalf("Combined SessionTotalTokens/Steps wrong: tok=%d steps=%d", got.SessionTotalTokens, got.SessionSteps)
	}
	if math.Abs(got.SessionCostUSD-0.200) > 1e-6 {
		t.Fatalf("SessionCostUSD = %v, want 0.200", got.SessionCostUSD)
	}
}
