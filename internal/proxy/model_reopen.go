package proxy

import (
	"encoding/json"
	"strings"
	"time"
)

// cascadeModelSelection records an explicitly chosen/applied model for a cascade
// along with when MGY recorded it. A selection stays authoritative until a later
// completed regular turn (for example, sent directly from Antigravity Desktop,
// which bypasses SetCascadeModel) confirms a different model.
type cascadeModelSelection struct {
	model string
	at    time.Time
}

// reconcileRegularModel supersedes a stale in-memory regular model selection only
// when triple corroboration holds:
//  1. A newer USER_INPUT and a newer completed PLANNER_RESPONSE (DONE) both have
//     timestamps strictly after prev.at (with reply >= input), preventing older
//     in-flight replies from clobbering a newer manual model switch.
//  2. The completed reply's recognized generatorModel differs from prev.model
//     (after canonical normalization) and is a regular, non-worker model.
//  3. The newest non-empty executorMetadata's plannerConfig agrees with that
//     generated model across all non-empty model fields (modelName, planModel,
//     requestedModel.model) and is not a Plan & Execute / Orchestrator config.
func reconcileRegularModel(raw *upstreamTrajectoryResp) {
	if raw == nil {
		return
	}
	tr := &raw.Trajectory
	if tr.CascadeID == "" || len(tr.ExecutorMetadatas) == 0 || len(tr.Steps) == 0 ||
		(tr.Annotations != nil && tr.Annotations.PlanExecute) ||
		(tr.Metadata != nil && tr.Metadata.ParentConversationID != "") {
		return
	}

	tc := defaultTrajCache
	tc.cascadeModelsMu.RLock()
	prev := tc.cascadeModels[tr.CascadeID]
	inPlan := tc.cascadePlanExecute[tr.CascadeID]
	tc.cascadeModelsMu.RUnlock()
	if prev.model == "" || inPlan ||
		isSyntheticOrchestratorID(prev.model) || isBareOrchestratorAnchor(prev.model) {
		return
	}
	prevCanon := canonicalModelName(prev.model)
	if prevCanon == "" {
		prevCanon = prev.model
	}
	if isSyntheticOrchestratorID(prevCanon) || isBareOrchestratorAnchor(prevCanon) {
		return
	}

	var generated string
	var when, input time.Time
	for i := len(tr.Steps) - 1; i >= 0; i-- {
		step := &tr.Steps[i]
		if step.Type == "CORTEX_STEP_TYPE_USER_INPUT" {
			input, _ = parseStepTimestamp(step.Metadata.CreatedAt)
			break
		}
		if generated == "" && step.Type == "CORTEX_STEP_TYPE_PLANNER_RESPONSE" {
			if step.Status != "CORTEX_STEP_STATUS_DONE" {
				return
			}
			when, _ = parseStepTimestamp(step.Metadata.CreatedAt)
			if !when.After(prev.at) {
				return
			}
			generated, _ = generatorModelOf(*step)
			if generated == "" ||
				strings.EqualFold(generated, prevCanon) ||
				isSyntheticOrchestratorID(generated) ||
				isBareOrchestratorAnchor(generated) ||
				isOrchestratorWorkerModel(generated) {
				return
			}
		}
	}
	if generated == "" || !input.After(prev.at) || when.Before(input) {
		return
	}

	// Scan backward to the newest non-empty executorMetadata cascadeConfig (matching
	// resolveActiveModelForMode, which skips trailing empty / null / {} placeholders).
	var cfg json.RawMessage
	for i := len(tr.ExecutorMetadatas) - 1; i >= 0; i-- {
		c := tr.ExecutorMetadatas[i].CascadeConfig
		if len(c) > 0 && string(c) != "null" && string(c) != "{}" {
			cfg = c
			break
		}
	}
	if len(cfg) == 0 {
		return
	}

	var obj map[string]interface{}
	if json.Unmarshal(cfg, &obj) != nil || cascadeConfigHasPlanExecute(obj) ||
		cascadeConfigHasPlanExecuteMixin(obj) || cascadeConfigHasBareOrchestrator(obj) {
		return
	}
	pc, _ := obj["plannerConfig"].(map[string]interface{})
	name, _ := pc["modelName"].(string)
	plan, _ := pc["planModel"].(string)
	requested, _ := pc["requestedModel"].(map[string]interface{})
	request, _ := requested["model"].(string)
	name = strings.TrimSpace(name)
	plan = strings.TrimSpace(plan)
	request = strings.TrimSpace(request)
	if name == "" && plan == "" && request == "" {
		return
	}
	for _, v := range []string{name, plan, request} {
		if v != "" && !strings.EqualFold(canonicalModelName(v), generated) {
			return
		}
	}

	clean := stripPermissionFieldsFromCascadeConfigBytes(cfg)
	// Recheck after parsing so a concurrent send/switch always preserves its newer selection.
	tc.cascadeModelsMu.Lock()
	defer tc.cascadeModelsMu.Unlock()
	if tc.cascadeModels[tr.CascadeID] != prev || tc.cascadePlanExecute[tr.CascadeID] {
		return
	}
	tc.cascadeConfigsMu.Lock()
	defer tc.cascadeConfigsMu.Unlock()
	if tc.cascadeModels == nil {
		tc.cascadeModels = make(map[string]cascadeModelSelection)
	}
	if tc.cascadeConfigs == nil {
		tc.cascadeConfigs = make(map[string]json.RawMessage)
	}
	tc.cascadeModels[tr.CascadeID] = cascadeModelSelection{model: generated, at: when}
	tc.cascadeConfigs[tr.CascadeID] = clean
}
