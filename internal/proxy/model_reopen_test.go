package proxy

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

// TestReopenRegularModel verifies that a stale in-memory SetCascadeModel record is
// reconciled when a newer completed regular turn (for example sent directly from Desktop)
// confirms a different model, while protecting pending switches, in-flight turns,
// subagents, and Orchestrator cascades.
func TestReopenRegularModel(t *testing.T) {
	const carbon, neon = "gemini-4-carbon-high", "gemini-4-neon-xhigh"
	enums := map[string]string{carbon: "MODEL_PLACEHOLDER_M427", neon: "MODEL_PLACEHOLDER_M535"}
	cfg := func(m string) json.RawMessage {
		return json.RawMessage(fmt.Sprintf(`{"plannerConfig":{"modelName":%q,"planModel":%q,"requestedModel":{"model":%q}}}`, m, enums[m], enums[m]))
	}
	for _, tc := range []struct {
		name, recorded, latest, want string
		beforeInput, beforeReply     time.Duration
		tweak                        string
	}{
		{"neon_to_carbon", neon, carbon, carbon, 1, 2, ""},
		{"carbon_to_neon", carbon, neon, neon, 1, 2, ""},
		{"desktop_response", neon, carbon, carbon, 1, 2, "desktop"},
		{"trailing_empty_executor", neon, carbon, carbon, 1, 2, "trailing_empty"},
		{"requested_model_only_executor", neon, carbon, carbon, 1, 2, "requested_only"},
		{"alias_recorded_prev_model", "MODEL_PLACEHOLDER_M535", carbon, carbon, 1, 2, ""},
		{"subagent_skipped", neon, carbon, neon, 1, 2, "subagent"},
		{"inconsistent_executor", neon, carbon, neon, 1, 2, "conflict"},
		{"old_reply", neon, carbon, neon, -2, -1, ""},
		{"pending_change", neon, carbon, neon, -1, 1, ""},
		{"pending_user", neon, carbon, neon, 1, 2, "user"},
		{"missing_timestamp", neon, carbon, neon, 1, 2, "time"},
		{"executor_not_yet_synced", neon, carbon, neon, 1, 2, "mismatch"},
		{"not_done", neon, carbon, neon, 1, 2, "running"},
		{"orchestrator", neon, carbon, neon, 1, 2, "plan"},
		{"no_record", "", carbon, carbon, 1, 2, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cid := t.Name()
			defer purgeCascadeAuxiliaryCaches(cid)
			if tc.recorded != "" {
				recordedKey := tc.recorded
				if canonical := canonicalModelName(tc.recorded); canonical != "" {
					recordedKey = canonical
				}
				SetCascadeModel(cid, tc.recorded, cfg(recordedKey))
			}
			now := time.Now().UTC()
			var resp upstreamTrajectoryResp
			resp.Trajectory.CascadeID = cid
			resp.Trajectory.ExecutorMetadatas = make([]struct {
				CascadeConfig json.RawMessage `json:"cascadeConfig"`
			}, 2)
			resp.Trajectory.ExecutorMetadatas[0].CascadeConfig = cfg(neon)
			resp.Trajectory.ExecutorMetadatas[1].CascadeConfig = cfg(tc.latest)
			steps := make([]TrajectoryStep, 2)
			steps[0].Type = "CORTEX_STEP_TYPE_USER_INPUT"
			steps[0].Metadata.CreatedAt = now.Add(tc.beforeInput * time.Second).Format(time.RFC3339Nano)
			steps[1].Type = "CORTEX_STEP_TYPE_PLANNER_RESPONSE"
			steps[1].Status = "CORTEX_STEP_STATUS_DONE"
			steps[1].Metadata.CreatedAt = now.Add(tc.beforeReply * time.Second).Format(time.RFC3339Nano)
			steps[1].Metadata.GeneratorModel = enums[tc.latest]
			switch tc.tweak {
			case "desktop":
				resp.Trajectory.ExecutorMetadatas[1].CascadeConfig = json.RawMessage(`{"plannerConfig":{"modelName":"gemini-4-carbon-high","planModel":"MODEL_PLACEHOLDER_M427"}}`)
				steps = append([]TrajectoryStep{{Type: "CORTEX_STEP_TYPE_PLANNER_RESPONSE"}}, steps...)
			case "trailing_empty":
				resp.Trajectory.ExecutorMetadatas = append(resp.Trajectory.ExecutorMetadatas, struct {
					CascadeConfig json.RawMessage `json:"cascadeConfig"`
				}{CascadeConfig: json.RawMessage(`{}`)})
			case "requested_only":
				resp.Trajectory.ExecutorMetadatas[1].CascadeConfig = json.RawMessage(`{"plannerConfig":{"requestedModel":{"model":"MODEL_PLACEHOLDER_M427"}}}`)
			case "subagent":
				if err := json.Unmarshal([]byte(`{"parentConversationId":"parent-cas-1"}`), &resp.Trajectory.Metadata); err != nil {
					t.Fatal(err)
				}
			case "conflict":
				resp.Trajectory.ExecutorMetadatas[1].CascadeConfig = json.RawMessage(`{"plannerConfig":{"modelName":"gemini-4-carbon-high","planModel":"MODEL_PLACEHOLDER_M535"}}`)
			case "user":
				steps = append(steps, steps[0])
			case "time":
				steps[0].Metadata.CreatedAt = ""
			case "mismatch":
				steps[1].Metadata.GeneratorModel = enums[neon]
			case "running":
				steps[1].Status = "CORTEX_STEP_STATUS_RUNNING"
			case "plan":
				resp.Trajectory.ExecutorMetadatas[1].CascadeConfig = json.RawMessage(`{"plannerConfig":{"planModel":"MODEL_PLACEHOLDER_M427","modelName":"gemini-4-carbon-high","planExecuteConfig":{"executionModel":"MODEL_PLACEHOLDER_M525"}}}`)
			}
			resp.Trajectory.Steps = steps
			check := func(model string, raw json.RawMessage) {
				t.Helper()
				var got struct {
					PlannerConfig struct {
						ModelName, PlanModel string
						RequestedModel       struct{ Model string }
					}
				}
				if err := json.Unmarshal(raw, &got); err != nil {
					t.Fatal(err)
				}
				pc := got.PlannerConfig
				wantCanon := canonicalModelName(model)
				if wantCanon == "" {
					wantCanon = model
				}
				if wantCanon != tc.want {
					t.Fatalf("model = %q (canon %q), want %q (config %+v)", model, wantCanon, tc.want, pc)
				}
				switch tc.tweak {
				case "desktop":
					if pc.ModelName != tc.want || pc.PlanModel != enums[tc.want] || pc.RequestedModel.Model != "" {
						t.Fatalf("desktop config = %+v, want %s", pc, tc.want)
					}
				case "requested_only":
					if pc.RequestedModel.Model != enums[tc.want] {
						t.Fatalf("requested_only config = %+v, want %s", pc, enums[tc.want])
					}
				default:
					if pc.ModelName != tc.want || pc.PlanModel != enums[tc.want] || pc.RequestedModel.Model != enums[tc.want] {
						t.Fatalf("config = %+v, want %s (%s)", pc, tc.want, enums[tc.want])
					}
				}
			}
			check(resolveActiveModelForMode(&resp, true))
			if tc.recorded != "" {
				check(GetCascadeModel(cid))
			}
			check(resolveActiveModelForMode(&resp, true))
		})
	}
}

func TestCarbonLiveCanonicalAndFallbackRoundTrip(t *testing.T) {
	resetLiveModels(t)

	const g = "MODEL_PROVIDER_GOOGLE"
	raw := map[string]upstreamModel{
		"gemini-4-neon-high":          {DisplayName: "Gemini 4 Neon (High)", Model: "MODEL_PLACEHOLDER_M532", ModelProvider: g, Recommended: true},
		"gemini-4-carbon-high-effort": {DisplayName: "Gemini 4 Carbon (High)", Model: "MODEL_PLACEHOLDER_M427", ModelProvider: g, Recommended: true},
		"gemini-4-carbon-medium":      {DisplayName: "Gemini 4 Carbon (Medium)", Model: "MODEL_PLACEHOLDER_M437", ModelProvider: g, Recommended: true},
	}
	curated := []string{"gemini-4-neon-high", "gemini-4-carbon-high-effort", "gemini-4-carbon-medium"}
	seedLiveModelsForSendTest(t, raw, curated, "gemini-4-neon-high", nil)

	// Live selectable ID takes precedence over static enumToCanonicalMap alias.
	if got := canonicalModelName("MODEL_PLACEHOLDER_M427"); got != "gemini-4-carbon-high-effort" {
		t.Fatalf("canonicalModelName(M427) = %q, want gemini-4-carbon-high-effort", got)
	}
	if got := canonicalModelName("gemini-4-carbon-high-effort"); got != "gemini-4-carbon-high-effort" {
		t.Fatalf("canonicalModelName(gemini-4-carbon-high-effort) = %q, want gemini-4-carbon-high-effort", got)
	}

	// Both the live -effort ID and canonical alias resolve to M427 without downgrading to Neon.
	resLive := liveModels.resolveSendableModelForUpstream("gemini-4-carbon-high-effort", false)
	if resLive.Downgraded || resLive.Enum != "MODEL_PLACEHOLDER_M427" || resLive.CanonicalName != "gemini-4-carbon-high-effort" {
		t.Fatalf("resolveSendableModel(live carbon) = %+v, want non-downgraded M427", resLive)
	}
	resCanon := liveModels.resolveSendableModelForUpstream("gemini-4-carbon-high", false)
	if resCanon.Downgraded || resCanon.Enum != "MODEL_PLACEHOLDER_M427" || resCanon.CanonicalName != "gemini-4-carbon-high-effort" {
		t.Fatalf("resolveSendableModel(canonical carbon) = %+v, want non-downgraded M427", resCanon)
	}

	// Exact normalized effort preservation when falling back from -effort alias to standard ID.
	rawStd := map[string]upstreamModel{
		"gemini-4-neon-high":     {DisplayName: "Gemini 4 Neon (High)", Model: "MODEL_PLACEHOLDER_M532", ModelProvider: g, Recommended: true},
		"gemini-4-carbon-high":   {DisplayName: "Gemini 4 Carbon (High)", Model: "MODEL_PLACEHOLDER_M427", ModelProvider: g, Recommended: true},
		"gemini-4-carbon-medium": {DisplayName: "Gemini 4 Carbon (Medium)", Model: "MODEL_PLACEHOLDER_M437", ModelProvider: g, Recommended: true},
	}
	seedLiveModelsForSendTest(t, rawStd, []string{"gemini-4-neon-high", "gemini-4-carbon-high", "gemini-4-carbon-medium"}, "gemini-4-neon-high", nil)

	liveModels.mu.RLock()
	fbID, fbEnum := liveModels.fallbackRegularModelLocked("gemini-4-carbon-high-effort", "", "gemini")
	liveModels.mu.RUnlock()
	if fbID != "gemini-4-carbon-high" || fbEnum != "MODEL_PLACEHOLDER_M427" {
		t.Fatalf("fallbackRegularModelLocked(carbon-high-effort) = (%q, %q), want (gemini-4-carbon-high, MODEL_PLACEHOLDER_M427)", fbID, fbEnum)
	}
}
