package proxy

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/testutil"
)

func TestV239_RPCBaselineAndCompatibility(t *testing.T) {
	base := loadRPCBaseline(t)
	if !base["SetDefaultRemotePlugin"] {
		t.Fatalf("expected SetDefaultRemotePlugin to be present in 2.39.0 RPC baseline")
	}
	if len(base) < 379 {
		t.Fatalf("expected >= 379 RPC methods in 2.39.0 baseline, got %d", len(base))
	}

	c := evaluateCompatibility(base, "2.39.0")
	if !c.Checked || !c.CoreOK {
		t.Fatalf("expected 2.39.0 compatibility Checked=true CoreOK=true, got %+v", c)
	}
	if len(c.Unavailable) != 0 || len(c.MissingRPCs) != 0 {
		t.Fatalf("expected zero unavailable features on 2.39.0, got unavailable=%v missing=%v", c.Unavailable, c.MissingRPCs)
	}
}

func TestV239_ConsolidatedThreeTierPermissions(t *testing.T) {
	if !isAntigravityVersionAtLeast("2.39.0", 2, 39, 0) {
		t.Fatalf("expected 2.39.0 >= 2.39.0")
	}
	if !isAntigravityVersionAtLeast("v2.40.1-beta", 2, 39, 0) {
		t.Fatalf("expected v2.40.1-beta >= 2.39.0")
	}
	if isAntigravityVersionAtLeast("2.38.9", 2, 39, 0) {
		t.Fatalf("expected 2.38.9 < 2.39.0")
	}

	// Upstream 2.39.0 folds legacy "default" and "sandbox" into "strict" (Request Review)
	p239 := &Proxy{}
	methods239 := loadRPCBaseline(t)
	p239.compat.setWithMethods("pid|2.39.0", evaluateCompatibility(methods239, "2.39.0"), methods239)
	if !p239.isConsolidatedPermissionsUpstream() {
		t.Fatalf("expected 2.39.0 proxy to report consolidated permissions")
	}
	st := PermissionState{
		Mode:             "default",
		Preset:           "default",
		PermissionPreset: "AGENT_PERMISSION_PRESET_DEFAULT",
	}
	folded := foldConsolidatedPermissionState(st, true)
	if !folded.ConsolidatedPresets || folded.Mode != "strict" || folded.Preset != "strict" || folded.PermissionPreset != "AGENT_PERMISSION_PRESET_REQUEST_REVIEW" {
		t.Fatalf("unexpected folded state on 2.39.0: %+v", folded)
	}

	// Upstream 2.38.0 preserves 4-tier presets unchanged
	p238 := &Proxy{}
	methods238 := map[string]bool{"GetStatus": true}
	p238.compat.setWithMethods("pid|2.38.0", evaluateCompatibility(methods238, "2.38.0"), methods238)
	if p238.isConsolidatedPermissionsUpstream() {
		t.Fatalf("expected 2.38.0 proxy to preserve 4-tier permissions")
	}
	kept := foldConsolidatedPermissionState(st, false)
	if kept.ConsolidatedPresets || kept.Mode != "default" || kept.PermissionPreset != "AGENT_PERMISSION_PRESET_DEFAULT" {
		t.Fatalf("unexpected state on 2.38.0: %+v", kept)
	}
}

func TestV239_HiddenDesktopOnlyFeedbackSlashCommand(t *testing.T) {
	if !hiddenSlashCommands["feedback"] {
		t.Fatalf("expected /feedback to be hidden in hiddenSlashCommands")
	}
}

func TestV239_ErrorClassify_FiveHourLimitAndGeminiAPIKey(t *testing.T) {
	if got := classifyUpstreamErrorHeader(http.StatusTooManyRequests, []byte(`{"message":"You have reached your 5-hour rolling limit for this model group"}`)); got != ErrCodeUpstreamFiveHourLimit {
		t.Fatalf("expected %s, got %q", ErrCodeUpstreamFiveHourLimit, got)
	}
	if got := classifyUpstreamErrorHeader(http.StatusForbidden, []byte(`{"message":"Personal Gemini API key invalid or quota exceeded (API_KEY_INVALID)"}`)); got != ErrCodeGeminiAPIKeyError {
		t.Fatalf("expected %s, got %q", ErrCodeGeminiAPIKeyError, got)
	}
	if got := ClassifyErrorKind("5-hour rolling usage cap exceeded"); got != "rolling_limit_5h" {
		t.Fatalf("expected rolling_limit_5h, got %q", got)
	}
	if got := ClassifyErrorKind("Gemini API key authentication failed: API_KEY_INVALID"); got != "api_key_error" {
		t.Fatalf("expected api_key_error, got %q", got)
	}
}

func TestV239_ForkLineagePersistenceAndResolveOrigin(t *testing.T) {
	testutil.TempHome(t)
	forkLineageMu.Lock()
	forkLineageCache = nil
	forkLineagePath = ""
	forkLineageMu.Unlock()

	recordForkLineage("child-fork-1", "parent-conv-1", "Release Checklist", 7, true)

	rec, ok := lookupForkLineage("child-fork-1")
	if !ok {
		t.Fatalf("expected fork lineage record to exist")
	}
	if rec.ParentCascadeID != "parent-conv-1" || rec.ParentTitle != "Release Checklist" || rec.ForkStepIndex != 7 || !rec.CreateWorktree {
		t.Fatalf("unexpected fork lineage record: %+v", rec)
	}

	// Simulate fresh process reload from disk
	forkLineageMu.Lock()
	forkLineageCache = nil
	forkLineageMu.Unlock()

	p := &Proxy{}
	origin := p.resolveForkOriginForCascade("child-fork-1", 0, "")
	if origin == nil {
		t.Fatalf("expected resolved fork origin from persisted file")
	}
	if origin.ParentCascadeID != "parent-conv-1" || origin.ParentTitle != "Release Checklist" || origin.ForkStepIndex != -1 || origin.IsSideQuestion {
		t.Fatalf("unexpected resolved fork origin: %+v", origin)
	}
	encoded, err := json.Marshal(origin)
	if err != nil {
		t.Fatalf("marshal origin: %v", err)
	}
	if !strings.Contains(string(encoded), `"isSideQuestion":false`) {
		t.Fatalf("expected explicit isSideQuestion:false in JSON, got %s", string(encoded))
	}
}

func TestPromotedSideQuestionExtractBranchOriginMatchesDesktop(t *testing.T) {
	// Case 1: Real Antigravity 2.39+ promoted side question structure:
	// main-conv -> ephemeral-side (SIDE_QUESTION) -> promoted-standalone (CASCADE)
	setCachedCascadeTitle("main-conv-defense", "论文答辩")
	setCachedCascadeTitle("ephemeral-side-deleted", "我在做 AntiGravity MCP...")

	var steps []TrajectoryStep
	if err := json.Unmarshal([]byte(`[
		{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"Parent Q1"}]}},
		{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"response":"Parent A1"}},
		{"type":"CORTEX_STEP_TYPE_SYSTEM_MESSAGE","systemMessage":{"eventType":"side_question_boundary","message":"Above is the conversation history from the parent conversation; what follows is a side question (/btw) branched from that conversation."}},
		{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"我在做 AntiGravity MCP..."}]}},
		{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"response":"MCP App architecture analysis..."}},
		{"type":"CORTEX_STEP_TYPE_SYSTEM_MESSAGE","systemMessage":{"eventType":"fork_notice","message":"<fork_notice>\nThis conversation was branched from a previous conversation (ID: ephemeral-side-deleted).\nThis conversation was promoted from a side question (/btw); the side-question guardrail above no longer applies.\n</fork_notice>"}}
	]`), &steps); err != nil {
		t.Fatal(err)
	}

	raw := &upstreamTrajectoryResp{}
	raw.Trajectory.CascadeID = "promoted-standalone"
	raw.Trajectory.TrajectoryType = "CORTEX_TRAJECTORY_TYPE_CASCADE"
	raw.Trajectory.Steps = steps
	raw.Trajectory.ParentReferences = []TrajectoryParentReference{
		{
			ConversationID: "main-conv-defense",
			TrajectoryType: "CORTEX_TRAJECTORY_TYPE_CASCADE",
			StepIndex:      1,
			ReferenceType:  "CORTEX_TRAJECTORY_REFERENCE_TYPE_FORK",
		},
		{
			ConversationID: "ephemeral-side-deleted",
			TrajectoryType: "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION",
			StepIndex:      4,
			ReferenceType:  "CORTEX_TRAJECTORY_REFERENCE_TYPE_FORK",
		},
	}

	origin := extractBranchOrigin(raw, steps)
	if origin == nil {
		t.Fatalf("expected non-nil BranchOrigin pointing to original non-side-question parent")
	}
	if origin.IsSideQuestion {
		t.Fatalf("promoted standalone conversation must have IsSideQuestion=false, got %+v", origin)
	}
	if origin.ParentCascadeID != "main-conv-defense" {
		t.Fatalf("expected ParentCascadeID=main-conv-defense (skipping ephemeral SIDE_QUESTION), got %+v", origin)
	}
	if origin.ParentTitle != "论文答辩" {
		t.Fatalf("expected ParentTitle=论文答辩, got %+v", origin)
	}
	if origin.ForkStepIndex != -1 {
		t.Fatalf("expected ForkStepIndex=-1 so standalone conversation renders full history, got %+v", origin)
	}
	if origin.ForkTurnNumber != 1 {
		t.Fatalf("expected ForkTurnNumber=1, got %+v", origin)
	}

	// Case 2: Older LS omitting ref.TrajectoryType still skips ephemeral source via <fork_notice> ID
	rawNoType := *raw
	rawNoType.Trajectory.ParentReferences = []TrajectoryParentReference{
		{
			ConversationID: "main-conv-defense",
			StepIndex:      1,
			ReferenceType:  "CORTEX_TRAJECTORY_REFERENCE_TYPE_FORK",
		},
		{
			ConversationID: "ephemeral-side-deleted",
			StepIndex:      4,
			ReferenceType:  "CORTEX_TRAJECTORY_REFERENCE_TYPE_FORK",
		},
	}
	originNoType := extractBranchOrigin(&rawNoType, steps)
	if originNoType == nil || originNoType.ParentCascadeID != "main-conv-defense" || originNoType.IsSideQuestion || originNoType.ForkStepIndex != -1 {
		t.Fatalf("expected <fork_notice> fallback to skip ephemeral side source, got %+v", originNoType)
	}

	// Case 3: Promoted conversation whose ONLY parent ref is SIDE_QUESTION returns nil (no broken banner
	// and never misclassified back to isSideQuestion via side_question_boundary)
	rawOnlySide := *raw
	rawOnlySide.Trajectory.TrajectoryType = ""
	rawOnlySide.Trajectory.ParentReferences = []TrajectoryParentReference{
		{
			ConversationID: "ephemeral-side-deleted",
			TrajectoryType: "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION",
			StepIndex:      4,
			ReferenceType:  "CORTEX_TRAJECTORY_REFERENCE_TYPE_FORK",
		},
	}
	if got := extractBranchOrigin(&rawOnlySide, steps); got != nil {
		t.Fatalf("expected nil BranchOrigin when only SIDE_QUESTION parent exists on promoted cascade, got %+v", got)
	}

	// Case 4: Active nested /btw side question keeps its SIDE_QUESTION parent and positive ForkStepIndex
	rawNested := &upstreamTrajectoryResp{}
	rawNested.Trajectory.CascadeID = "nested-side-child"
	rawNested.Trajectory.TrajectoryType = "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION"
	rawNested.Trajectory.Steps = steps[:5]
	rawNested.Trajectory.ParentReferences = []TrajectoryParentReference{
		{
			ConversationID: "ephemeral-side-deleted",
			TrajectoryType: "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION",
			StepIndex:      3,
			ReferenceType:  "CORTEX_TRAJECTORY_REFERENCE_TYPE_FORK",
		},
	}
	nestedOrigin := extractBranchOrigin(rawNested, steps[:5])
	if nestedOrigin == nil || !nestedOrigin.IsSideQuestion || nestedOrigin.ParentCascadeID != "ephemeral-side-deleted" || nestedOrigin.ForkStepIndex != 3 {
		t.Fatalf("active nested /btw side question must preserve parent and positive ForkStepIndex, got %+v", nestedOrigin)
	}
}

func TestSummaryEnrichmentDiskMigrationInvalidatesStaleV1ForkOrigin(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "summary_enrichment.json")
	raw := `{
		"version": 1,
		"entries": {
			"promoted-1": {
				"cascadeId": "promoted-1",
				"stepCount": 1142,
				"branchOrigin": {
					"parentCascadeId": "deleted-side-1",
					"parentTitle": "stale",
					"forkStepIndex": 1140,
					"isSideQuestion": false
				},
				"updatedAtUnix": 1796942915
			},
			"normal-1": {
				"cascadeId": "normal-1",
				"stepCount": 20,
				"hasError": true,
				"updatedAtUnix": 1796942915
			},
			"active-side-1": {
				"cascadeId": "active-side-1",
				"stepCount": 8,
				"branchOrigin": {
					"parentCascadeId": "main-1",
					"forkStepIndex": 5,
					"isSideQuestion": true
				},
				"updatedAtUnix": 1796942915
			}
		}
	}`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded := readSummaryEnrichmentDisk(path)
	if _, exists := loaded["promoted-1"]; exists {
		t.Fatalf("expected v1 stale non-side-question BranchOrigin entry to be invalidated on load")
	}
	if _, exists := loaded["normal-1"]; !exists {
		t.Fatalf("expected normal-1 entry to be preserved across v1->v2 migration")
	}
	if _, exists := loaded["active-side-1"]; !exists {
		t.Fatalf("expected active-side-1 entry to be preserved across v1->v2 migration")
	}
}

func TestCollectSideQuestionEntriesPrunesPromotedOrDeletedUpstreamSide(t *testing.T) {
	const parentID = "parent-prune-test"
	const promotedSideID = "side-promoted-upstream"
	const liveSideID = "side-still-alive"
	t.Cleanup(func() {
		defaultBtwTracker.remove(promotedSideID)
		defaultBtwTracker.remove(liveSideID)
	})

	defaultBtwTracker.record(BtwSideQuestionEntry{
		CascadeID:       promotedSideID,
		ParentCascadeID: parentID,
		Title:           "Old promoted side",
		CreatedAt:       time.Now().Add(-5 * time.Minute).UTC().Format(time.RFC3339),
	})
	defaultBtwTracker.record(BtwSideQuestionEntry{
		CascadeID:       liveSideID,
		ParentCascadeID: parentID,
		Title:           "Still active side",
		CreatedAt:       time.Now().Add(-5 * time.Minute).UTC().Format(time.RFC3339),
	})

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"trajectorySummaries":{
				"parent-prune-test":{"status":"CASCADE_RUN_STATUS_IDLE","stepCount":10,"annotations":{"sideQuestionCascadeIds":["side-still-alive"]}},
				"side-still-alive":{"status":"CASCADE_RUN_STATUS_IDLE","stepCount":12,"trajectoryType":"CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION","summary":"Still active side"}
			}}`))
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"CASCADE_RUN_STATUS_IDLE","trajectory":{"cascadeId":"side-still-alive","trajectoryType":"CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION","steps":[]}}`))
		default:
			http.NotFound(w, r)
		}
	})

	port, token := p.ActiveUpstream()
	items := p.collectSideQuestionEntries(t.Context(), parentID, port, token)
	if len(items) != 1 || items[0].CascadeID != liveSideID {
		t.Fatalf("expected only %s after pruning promoted/deleted side, got %+v", liveSideID, items)
	}
	if defaultBtwTracker.isSideQuestion(promotedSideID) {
		t.Fatalf("expected %s to be evicted from defaultBtwTracker", promotedSideID)
	}
}

func TestGetAllCascadeTrajectoriesNativeForkParentConversationID(t *testing.T) {
	testutil.TempHome(t)
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_, _ = w.Write([]byte(`{"trajectorySummaries":{
				"parent-defense":{"status":"CASCADE_RUN_STATUS_IDLE","stepCount":100,"trajectoryType":"CORTEX_TRAJECTORY_TYPE_CASCADE","annotations":{"title":"论文答辩"},"lastModifiedTime":"2026-12-10T09:19:24Z"},
				"promoted-mcp":{"status":"CASCADE_RUN_STATUS_IDLE","stepCount":110,"trajectoryType":"CORTEX_TRAJECTORY_TYPE_CASCADE","forkParentConversationId":"parent-defense","annotations":{"title":"MCP应用设计"},"lastModifiedTime":"2026-12-10T17:19:44Z"}
			}}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	req := httptest.NewRequest(http.MethodPost, "/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	req.Header.Set("X-Client-Type", "ios")
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	promoted := resp.TrajectorySummaries["promoted-mcp"]
	if promoted == nil {
		t.Fatalf("missing promoted-mcp in summaries: %+v", resp.TrajectorySummaries)
	}
	if promoted["isSideQuestion"] == true {
		t.Fatalf("promoted-mcp must not be marked isSideQuestion=true: %+v", promoted)
	}
	if promoted["branchParentId"] != "parent-defense" {
		t.Fatalf("branchParentId = %v, want parent-defense", promoted["branchParentId"])
	}
	if promoted["branchParentTitle"] != "论文答辩" {
		t.Fatalf("branchParentTitle = %v, want 论文答辩", promoted["branchParentTitle"])
	}
	if fsi, ok := promoted["forkStepIndex"].(float64); !ok || int(fsi) != -1 {
		t.Fatalf("forkStepIndex = %v, want -1", promoted["forkStepIndex"])
	}
}

func TestBtwPromoteToStandaloneConversationAndCleanup(t *testing.T) {
	testutil.TempHome(t)
	const parentID = "parent-promote-main"
	const sideID = "side-to-promote-1"
	const siblingID = "side-sibling-keep"
	const newStandaloneID = "standalone-promoted-99"
	t.Cleanup(func() {
		defaultBtwTracker.remove(sideID)
		defaultBtwTracker.remove(siblingID)
		RemoveDeletedCascadeTombstone(sideID)
	})

	setCachedCascadeTitle(parentID, "论文答辩")
	defaultBtwTracker.record(BtwSideQuestionEntry{
		CascadeID:       sideID,
		ParentCascadeID: parentID,
		Title:           "MCP 边界探讨",
	})
	defaultBtwTracker.record(BtwSideQuestionEntry{
		CascadeID:       siblingID,
		ParentCascadeID: parentID,
		Title:           "保留的兄弟旁路",
	})

	sideStatus := "CASCADE_RUN_STATUS_RUNNING"
	var gotForkSource, gotForkTarget string
	var gotForkStep float64
	var gotDeletedID string
	var gotPrunedSideIDs []string

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			_, _ = w.Write([]byte(`{"status":"` + sideStatus + `","trajectory":{"cascadeId":"` + sideID + `","trajectoryType":"CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION","parentReferences":[{"conversationId":"` + parentID + `","trajectoryType":"CORTEX_TRAJECTORY_TYPE_CASCADE","stepIndex":12,"referenceType":"CORTEX_TRAJECTORY_REFERENCE_TYPE_FORK"}],"steps":[]}}`))
		case strings.HasSuffix(r.URL.Path, "/ForkConversation"):
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			gotForkSource, _ = body["sourceCascadeId"].(string)
			gotForkTarget, _ = body["targetForkWorkspace"].(string)
			gotForkStep, _ = body["forkAtStepIndex"].(float64)
			_, _ = w.Write([]byte(`{"newCascadeId":"` + newStandaloneID + `"}`))
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_, _ = w.Write([]byte(`{"trajectorySummaries":{"` + parentID + `":{"status":"CASCADE_RUN_STATUS_IDLE","stepCount":20,"annotations":{"title":"论文答辩","sideQuestionCascadeIds":["` + sideID + `","` + siblingID + `"],"sideQuestionTitles":{"` + sideID + `":"MCP 边界探讨","` + siblingID + `":"保留的兄弟旁路"}}}}}`))
		case strings.HasSuffix(r.URL.Path, "/DeleteCascadeTrajectory"):
			var body struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			gotDeletedID = body.CascadeID
			_, _ = w.Write([]byte(`{}`))
		case strings.HasSuffix(r.URL.Path, "/UpdateConversationAnnotations"):
			var body struct {
				Annotations struct {
					SideQuestionCascadeIDs []string `json:"sideQuestionCascadeIds"`
				} `json:"annotations"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			gotPrunedSideIDs = body.Annotations.SideQuestionCascadeIDs
			_, _ = w.Write([]byte(`{}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	// 1. Running side question must be rejected with 409 Conflict
	runningRec := httptest.NewRecorder()
	p.ServeHTTP(runningRec, httptest.NewRequest(http.MethodPost, "/gateway/btw/promote", strings.NewReader(`{"cascadeId":"`+sideID+`"}`)))
	if runningRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 when promoting running side question, got %d %s", runningRec.Code, runningRec.Body.String())
	}

	// 2. Idle side question promotes cleanly, deletes ephemeral side, preserves sibling, records lineage
	sideStatus = "CASCADE_RUN_STATUS_IDLE"
	ClearTrajectoryCache(sideID)
	okRec := httptest.NewRecorder()
	p.ServeHTTP(okRec, httptest.NewRequest(http.MethodPost, "/gateway/btw/promote", strings.NewReader(`{"cascadeId":"`+sideID+`","createWorktree":true}`)))
	if okRec.Code != http.StatusOK {
		t.Fatalf("promote failed: %d %s", okRec.Code, okRec.Body.String())
	}
	var out struct {
		OK                    bool   `json:"ok"`
		CascadeID             string `json:"cascadeId"`
		PromotedFromCascadeID string `json:"promotedFromCascadeId"`
		ParentCascadeID       string `json:"parentCascadeId"`
		ParentTitle           string `json:"parentTitle"`
		CreateWorktree        bool   `json:"createWorktree"`
	}
	if err := json.Unmarshal(okRec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if !out.OK || out.CascadeID != newStandaloneID || out.PromotedFromCascadeID != sideID || out.ParentCascadeID != parentID || out.ParentTitle != "论文答辩" || !out.CreateWorktree {
		t.Fatalf("unexpected promote response: %+v", out)
	}
	if gotForkSource != sideID || int(gotForkStep) != -1 || gotForkTarget != "FORK_TARGET_NEW_WORKTREE" {
		t.Fatalf("unexpected ForkConversation args: source=%q step=%v target=%q", gotForkSource, gotForkStep, gotForkTarget)
	}
	if gotDeletedID != sideID {
		t.Fatalf("expected ephemeral side %q deleted upstream, got %q", sideID, gotDeletedID)
	}
	if defaultBtwTracker.isSideQuestion(sideID) {
		t.Fatalf("expected promoted side %q removed from tracker", sideID)
	}
	if len(gotPrunedSideIDs) != 1 || gotPrunedSideIDs[0] != siblingID {
		t.Fatalf("expected sibling side %q preserved in parent annotations, got %v", siblingID, gotPrunedSideIDs)
	}
	if origin := p.resolveForkOriginForCascade(newStandaloneID, 0, ""); origin == nil || origin.ParentCascadeID != parentID || origin.ForkStepIndex != -1 || origin.IsSideQuestion {
		t.Fatalf("expected recorded standalone fork lineage to parent %q, got %+v", parentID, origin)
	}
}

func TestPromotedSideQuestionOverridesStaleSideTrajectoryTypeAndNoticeVariants(t *testing.T) {
	testutil.TempHome(t)
	forkLineageMu.Lock()
	forkLineageCache = nil
	forkLineagePath = ""
	forkLineageMu.Unlock()

	setCachedCascadeTitle("main-conv-240", "主对话标题")
	setCachedCascadeTitle("promoted-p1-240", "转正后的独立对话")

	t.Run("stale SIDE_QUESTION trajectoryType overridden by own fork_notice", func(t *testing.T) {
		var steps []TrajectoryStep
		if err := json.Unmarshal([]byte(`[
			{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"Parent Q1"}]}},
			{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"response":"Parent A1"}},
			{"type":"CORTEX_STEP_TYPE_SYSTEM_MESSAGE","systemMessage":{"eventType":"side_question_boundary","message":"Above is the conversation history from the parent conversation; what follows is a side question (/btw) branched from that conversation."}},
			{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"Side Q1"}]}},
			{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"response":"Side A1"}},
			{"type":"CORTEX_STEP_TYPE_SYSTEM_MESSAGE","systemMessage":{"eventType":"fork_notice","message":"<fork_notice>\nThis conversation was branched from a previous conversation (ID: side-ephemeral-240).\nThis conversation was promoted from a side question (/btw); the side-question guardrail above no longer applies.\n</fork_notice>"}},
			{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"Follow-up standalone turn"}]}},
			{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"response":"Follow-up standalone answer"}}
		]`), &steps); err != nil {
			t.Fatal(err)
		}
		raw := &upstreamTrajectoryResp{}
		raw.Trajectory.CascadeID = "promoted-stale-type-240"
		raw.Trajectory.TrajectoryType = "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION"
		raw.Trajectory.Steps = steps
		raw.Trajectory.ParentReferences = []TrajectoryParentReference{
			{ConversationID: "main-conv-240", TrajectoryType: "CORTEX_TRAJECTORY_TYPE_CASCADE", StepIndex: 1, ReferenceType: "CORTEX_TRAJECTORY_REFERENCE_TYPE_FORK"},
			{ConversationID: "side-ephemeral-240", TrajectoryType: "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION", StepIndex: 4, ReferenceType: "CORTEX_TRAJECTORY_REFERENCE_TYPE_FORK"},
		}
		origin := extractBranchOrigin(raw, steps)
		if origin == nil || origin.IsSideQuestion || origin.ParentCascadeID != "main-conv-240" || origin.ForkStepIndex != -1 {
			t.Fatalf("expected standalone non-side origin pointing to main-conv-240, got %+v", origin)
		}
	})

	t.Run("fork_notice without promoted phrase and renderInfo markdown still marks standalone", func(t *testing.T) {
		var steps []TrajectoryStep
		if err := json.Unmarshal([]byte(`[
			{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"Parent Q1"}]}},
			{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"response":"Parent A1"}},
			{"type":"CORTEX_STEP_TYPE_SYSTEM_MESSAGE","systemMessage":{"eventType":"side_question_boundary","message":"Above is the conversation history from the parent conversation; what follows is a side question (/btw) branched from that conversation."}},
			{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"Side Q1"}]}},
			{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"response":"Side A1"}},
			{"type":"CORTEX_STEP_TYPE_SYSTEM_MESSAGE","systemMessage":{"eventType":"fork_notice","renderInfo":{"title":"Conversation Forked","markdown":"Branched from conversation `+"`side-md-240`"+`.\n\n/tmp/brain/new"}}}
		]`), &steps); err != nil {
			t.Fatal(err)
		}
		raw := &upstreamTrajectoryResp{}
		raw.Trajectory.CascadeID = "promoted-markdown-only-240"
		raw.Trajectory.TrajectoryType = ""
		raw.Trajectory.Steps = steps
		raw.Trajectory.ParentReferences = []TrajectoryParentReference{
			{ConversationID: "main-conv-240", StepIndex: 1, ReferenceType: "CORTEX_TRAJECTORY_REFERENCE_TYPE_FORK"},
			{ConversationID: "side-md-240", StepIndex: 4, ReferenceType: "CORTEX_TRAJECTORY_REFERENCE_TYPE_FORK"},
		}
		origin := extractBranchOrigin(raw, steps)
		if origin == nil || origin.IsSideQuestion || origin.ParentCascadeID != "main-conv-240" || origin.ForkStepIndex != -1 {
			t.Fatalf("expected standalone origin skipping side-md-240 via markdown fork_notice, got %+v", origin)
		}

		// When only the ephemeral side ref exists, must return nil (never fall back to side_question_boundary).
		rawOnlySide := *raw
		rawOnlySide.Trajectory.ParentReferences = []TrajectoryParentReference{
			{ConversationID: "side-md-240", StepIndex: 4, ReferenceType: "CORTEX_TRAJECTORY_REFERENCE_TYPE_FORK"},
		}
		if got := extractBranchOrigin(&rawOnlySide, steps); got != nil {
			t.Fatalf("expected nil BranchOrigin when only ephemeral side parent exists, got %+v", got)
		}
	})

	t.Run("active /btw branched from a previously promoted conversation stays a side question", func(t *testing.T) {
		var stepsWithNewBoundary []TrajectoryStep
		if err := json.Unmarshal([]byte(`[
			{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"Parent Q1"}]}},
			{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"response":"Parent A1"}},
			{"type":"CORTEX_STEP_TYPE_SYSTEM_MESSAGE","systemMessage":{"eventType":"side_question_boundary","message":"Above is the conversation history from the parent conversation; what follows is a side question (/btw) branched from that conversation."}},
			{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"Old Side Q"}]}},
			{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"response":"Old Side A"}},
			{"type":"CORTEX_STEP_TYPE_SYSTEM_MESSAGE","systemMessage":{"eventType":"fork_notice","message":"<fork_notice>\nThis conversation was branched from a previous conversation (ID: old-side-240).\nThis conversation was promoted from a side question (/btw); the side-question guardrail above no longer applies.\n</fork_notice>"}},
			{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"Promoted Q2"}]}},
			{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"response":"Promoted A2"}},
			{"type":"CORTEX_STEP_TYPE_SYSTEM_MESSAGE","systemMessage":{"eventType":"side_question_boundary","message":"Above is the conversation history from the parent conversation; what follows is a side question (/btw) branched from that conversation."}},
			{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"New Side Q from P1"}]}}
		]`), &stepsWithNewBoundary); err != nil {
			t.Fatal(err)
		}
		raw := &upstreamTrajectoryResp{}
		raw.Trajectory.CascadeID = "new-side-from-promoted-240"
		raw.Trajectory.TrajectoryType = "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION"
		raw.Trajectory.Steps = stepsWithNewBoundary
		raw.Trajectory.ParentReferences = []TrajectoryParentReference{
			{ConversationID: "main-conv-240", TrajectoryType: "CORTEX_TRAJECTORY_TYPE_CASCADE", StepIndex: 1, ReferenceType: "CORTEX_TRAJECTORY_REFERENCE_TYPE_FORK"},
			{ConversationID: "old-side-240", TrajectoryType: "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION", StepIndex: 4, ReferenceType: "CORTEX_TRAJECTORY_REFERENCE_TYPE_FORK"},
			{ConversationID: "promoted-p1-240", TrajectoryType: "CORTEX_TRAJECTORY_TYPE_CASCADE", StepIndex: 7, ReferenceType: "CORTEX_TRAJECTORY_REFERENCE_TYPE_FORK"},
		}
		origin := extractBranchOrigin(raw, stepsWithNewBoundary)
		if origin == nil || !origin.IsSideQuestion || origin.ParentCascadeID != "promoted-p1-240" || origin.ForkStepIndex != 7 {
			t.Fatalf("expected active /btw from promoted chat to remain IsSideQuestion=true with forkStepIndex=7, got %+v", origin)
		}

		// Even if upstream omitted the newer side_question_boundary step, inherited fork_notice at step 5 <= ref.StepIndex 7
		// must NOT misclassify this active SIDE_QUESTION cascade as promoted.
		stepsNoNewBoundary := stepsWithNewBoundary[:8]
		rawNoNewBoundary := *raw
		rawNoNewBoundary.Trajectory.Steps = stepsNoNewBoundary
		originNoNewBoundary := extractBranchOrigin(&rawNoNewBoundary, stepsNoNewBoundary)
		if originNoNewBoundary == nil || !originNoNewBoundary.IsSideQuestion || originNoNewBoundary.ParentCascadeID != "promoted-p1-240" || originNoNewBoundary.ForkStepIndex != 7 {
			t.Fatalf("expected active /btw without newer boundary to remain IsSideQuestion=true, got %+v", originNoNewBoundary)
		}
	})

	t.Run("regular fork of a promoted standalone conversation keeps promoted chat as parent", func(t *testing.T) {
		var steps []TrajectoryStep
		if err := json.Unmarshal([]byte(`[
			{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"Parent Q1"}]}},
			{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"response":"Parent A1"}},
			{"type":"CORTEX_STEP_TYPE_SYSTEM_MESSAGE","systemMessage":{"eventType":"side_question_boundary","message":"Above is the conversation history from the parent conversation; what follows is a side question (/btw) branched from that conversation."}},
			{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"Old Side Q"}]}},
			{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"response":"Old Side A"}},
			{"type":"CORTEX_STEP_TYPE_SYSTEM_MESSAGE","systemMessage":{"eventType":"fork_notice","message":"<fork_notice>\nThis conversation was branched from a previous conversation (ID: old-side-240).\nThis conversation was promoted from a side question (/btw); the side-question guardrail above no longer applies.\n</fork_notice>"}},
			{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"Promoted Q2"}]}},
			{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"response":"Promoted A2"}},
			{"type":"CORTEX_STEP_TYPE_SYSTEM_MESSAGE","systemMessage":{"eventType":"fork_notice","message":"<fork_notice>\nThis conversation was branched from a previous conversation (ID: promoted-p1-240).\n</fork_notice>"}}
		]`), &steps); err != nil {
			t.Fatal(err)
		}
		raw := &upstreamTrajectoryResp{}
		raw.Trajectory.CascadeID = "regular-fork-of-promoted-240"
		raw.Trajectory.TrajectoryType = "CORTEX_TRAJECTORY_TYPE_CASCADE"
		raw.Trajectory.Steps = steps
		raw.Trajectory.ParentReferences = []TrajectoryParentReference{
			{ConversationID: "main-conv-240", StepIndex: 1, ReferenceType: "CORTEX_TRAJECTORY_REFERENCE_TYPE_FORK"},
			{ConversationID: "old-side-240", StepIndex: 4, ReferenceType: "CORTEX_TRAJECTORY_REFERENCE_TYPE_FORK"},
			{ConversationID: "promoted-p1-240", StepIndex: 7, ReferenceType: "CORTEX_TRAJECTORY_REFERENCE_TYPE_FORK"},
		}
		origin := extractBranchOrigin(raw, steps)
		if origin == nil || origin.IsSideQuestion || origin.ParentCascadeID != "promoted-p1-240" || origin.ForkStepIndex != -1 {
			t.Fatalf("expected regular fork of promoted chat to point to promoted-p1-240, got %+v", origin)
		}
	})
}

func TestBtwPromoteOverridesStaleSideTrajectoryTypeAcrossMessagesAndSummaries(t *testing.T) {
	testutil.TempHome(t)
	forkLineageMu.Lock()
	forkLineageCache = nil
	forkLineagePath = ""
	forkLineageMu.Unlock()

	const parentID = "parent-promote-stale-1"
	const sideID = "side-promote-stale-1"
	const promotedID = "standalone-promote-stale-1"
	const orphanSideID = "side-promote-orphan-1"
	const orphanPromotedID = "standalone-promote-orphan-1"

	t.Cleanup(func() {
		defaultBtwTracker.remove(sideID)
		defaultBtwTracker.remove(promotedID)
		defaultBtwTracker.remove(orphanSideID)
		defaultBtwTracker.remove(orphanPromotedID)
		RemoveDeletedCascadeTombstone(sideID)
		RemoveDeletedCascadeTombstone(orphanSideID)
		ClearTrajectoryCache(sideID)
		ClearTrajectoryCache(promotedID)
		ClearTrajectoryCache(orphanSideID)
		ClearTrajectoryCache(orphanPromotedID)
	})

	setCachedCascadeTitle(parentID, "主会话")
	defaultBtwTracker.record(BtwSideQuestionEntry{
		CascadeID:       sideID,
		ParentCascadeID: parentID,
		Title:           "旁路探讨",
	})

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/ForkConversation"):
			var body struct {
				SourceCascadeID string `json:"sourceCascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body.SourceCascadeID == orphanSideID {
				_, _ = w.Write([]byte(`{"newCascadeId":"` + orphanPromotedID + `"}`))
			} else {
				_, _ = w.Write([]byte(`{"newCascadeId":"` + promotedID + `"}`))
			}
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			var body struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			switch body.CascadeID {
			case sideID:
				_, _ = w.Write([]byte(`{"status":"CASCADE_RUN_STATUS_IDLE","trajectory":{"cascadeId":"` + sideID + `","trajectoryType":"CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION","parentReferences":[{"conversationId":"` + parentID + `","trajectoryType":"CORTEX_TRAJECTORY_TYPE_CASCADE","stepIndex":1,"referenceType":"CORTEX_TRAJECTORY_REFERENCE_TYPE_FORK"}],"steps":[]}}`))
			case promotedID:
				// Worst-case upstream bug: stale SIDE_QUESTION trajectoryType, ONLY ephemeral side ref,
				// inherited side_question_boundary, and NO fork_notice step at all.
				_, _ = w.Write([]byte(`{"status":"CASCADE_RUN_STATUS_IDLE","trajectory":{"cascadeId":"` + promotedID + `","trajectoryType":"CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION","parentReferences":[{"conversationId":"` + sideID + `","trajectoryType":"CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION","stepIndex":4,"referenceType":"CORTEX_TRAJECTORY_REFERENCE_TYPE_FORK"}],"steps":[{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"Parent Q"}]}},{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"response":"Parent A"}},{"type":"CORTEX_STEP_TYPE_SYSTEM_MESSAGE","systemMessage":{"eventType":"side_question_boundary","message":"Above is the conversation history from the parent conversation; what follows is a side question (/btw) branched from that conversation."}},{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"Side Q"}]}},{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"response":"Side A"}},{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"More turn 1"}]}},{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"response":"More answer 1"}}]}}`))
			case orphanSideID:
				_, _ = w.Write([]byte(`{"status":"CASCADE_RUN_STATUS_IDLE","trajectory":{"cascadeId":"` + orphanSideID + `","trajectoryType":"CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION","steps":[]}}`))
			case orphanPromotedID:
				_, _ = w.Write([]byte(`{"status":"CASCADE_RUN_STATUS_IDLE","trajectory":{"cascadeId":"` + orphanPromotedID + `","trajectoryType":"CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION","steps":[{"type":"CORTEX_STEP_TYPE_SYSTEM_MESSAGE","systemMessage":{"eventType":"side_question_boundary","message":"This conversation is a side question (/btw) branched from a parent conversation."}},{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"Orphan Q"}]}},{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"response":"Orphan A"}}]}}`))
			default:
				_, _ = w.Write([]byte(`{"status":"CASCADE_RUN_STATUS_IDLE","trajectory":{"cascadeId":"` + body.CascadeID + `","steps":[]}}`))
			}
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_, _ = w.Write([]byte(`{"trajectorySummaries":{
				"` + parentID + `":{"status":"CASCADE_RUN_STATUS_IDLE","stepCount":2,"trajectoryType":"CORTEX_TRAJECTORY_TYPE_CASCADE","annotations":{"title":"主会话"},"lastModifiedTime":"2026-12-14T08:00:00Z"},
				"` + promotedID + `":{"status":"CASCADE_RUN_STATUS_IDLE","stepCount":7,"trajectoryType":"CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION","annotations":{"title":"旁路探讨"},"lastModifiedTime":"2026-12-14T08:05:00Z"}
			}}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	// 1. Promote sideID -> promotedID
	promoteRec := httptest.NewRecorder()
	p.ServeHTTP(promoteRec, httptest.NewRequest(http.MethodPost, "/gateway/btw/promote", strings.NewReader(`{"cascadeId":"`+sideID+`"}`)))
	if promoteRec.Code != http.StatusOK {
		t.Fatalf("promote failed: %d %s", promoteRec.Code, promoteRec.Body.String())
	}

	// 2. /gateway/cascade/messages must return branchOrigin with IsSideQuestion=false and ParentCascadeID=parentID
	msgRec := httptest.NewRecorder()
	p.ServeHTTP(msgRec, httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId="+promotedID, nil))
	if msgRec.Code != http.StatusOK {
		t.Fatalf("messages failed: %d %s", msgRec.Code, msgRec.Body.String())
	}
	var msgResp CascadeMessagesResponse
	if err := json.Unmarshal(msgRec.Body.Bytes(), &msgResp); err != nil {
		t.Fatal(err)
	}
	if msgResp.BranchOrigin == nil || msgResp.BranchOrigin.IsSideQuestion || msgResp.BranchOrigin.ParentCascadeID != parentID || msgResp.BranchOrigin.ForkStepIndex != -1 {
		t.Fatalf("promoted messages must have non-side BranchOrigin pointing to %q, got %+v", parentID, msgResp.BranchOrigin)
	}

	// 3. GetAllCascadeTrajectories must NOT flag promotedID as isSideQuestion=true even if upstream kept SIDE_QUESTION
	listReq := httptest.NewRequest(http.MethodPost, "/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	listReq.Header.Set("X-Client-Type", "ios")
	listRec := httptest.NewRecorder()
	p.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list failed: %d %s", listRec.Code, listRec.Body.String())
	}
	var listResp struct {
		TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	promotedSummary := listResp.TrajectorySummaries[promotedID]
	if promotedSummary == nil {
		t.Fatalf("expected %q in trajectorySummaries: %+v", promotedID, listResp.TrajectorySummaries)
	}
	if promotedSummary["isSideQuestion"] == true {
		t.Fatalf("promoted summary must not be marked isSideQuestion=true: %+v", promotedSummary)
	}
	if promotedSummary["branchParentId"] != parentID {
		t.Fatalf("promoted summary branchParentId = %v, want %q", promotedSummary["branchParentId"], parentID)
	}

	// 4. Promote an orphan side question (no originalParentID) -> messages must have BranchOrigin=nil (never isSideQuestion=true)
	orphanRec := httptest.NewRecorder()
	p.ServeHTTP(orphanRec, httptest.NewRequest(http.MethodPost, "/gateway/btw/promote", strings.NewReader(`{"cascadeId":"`+orphanSideID+`"}`)))
	if orphanRec.Code != http.StatusOK {
		t.Fatalf("orphan promote failed: %d %s", orphanRec.Code, orphanRec.Body.String())
	}
	orphanMsgRec := httptest.NewRecorder()
	p.ServeHTTP(orphanMsgRec, httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId="+orphanPromotedID, nil))
	if orphanMsgRec.Code != http.StatusOK {
		t.Fatalf("orphan messages failed: %d %s", orphanMsgRec.Code, orphanMsgRec.Body.String())
	}
	var orphanMsgResp CascadeMessagesResponse
	if err := json.Unmarshal(orphanMsgRec.Body.Bytes(), &orphanMsgResp); err != nil {
		t.Fatal(err)
	}
	if orphanMsgResp.BranchOrigin != nil {
		t.Fatalf("expected nil BranchOrigin for promoted orphan side question, got %+v", orphanMsgResp.BranchOrigin)
	}
}

func TestSummaryEnrichmentAndReconcileClearStaleSideQuestion(t *testing.T) {
	testutil.TempHome(t)
	forkLineageMu.Lock()
	forkLineageCache = nil
	forkLineagePath = ""
	forkLineageMu.Unlock()

	recordPromotedForkLineage("promoted-lineage-1", "deleted-side-1", "main-parent-1", "主会话", false)

	// 1. readSummaryEnrichmentDisk drops stale IsSideQuestion=true entries tracked in fork_lineage.json
	dir := t.TempDir()
	path := filepath.Join(dir, "summary_enrichment.json")
	raw := `{
		"version": 2,
		"entries": {
			"promoted-lineage-1": {
				"cascadeId": "promoted-lineage-1",
				"stepCount": 18,
				"branchOrigin": {
					"parentCascadeId": "main-parent-1",
					"forkStepIndex": 4,
					"isSideQuestion": true
				},
				"updatedAtUnix": 1796942915
			},
			"real-side-1": {
				"cascadeId": "real-side-1",
				"stepCount": 6,
				"branchOrigin": {
					"parentCascadeId": "main-parent-1",
					"forkStepIndex": 4,
					"isSideQuestion": true
				},
				"updatedAtUnix": 1796942915
			}
		}
	}`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded := readSummaryEnrichmentDisk(path)
	if _, exists := loaded["promoted-lineage-1"]; exists {
		t.Fatalf("expected stale side-question enrichment for promoted-lineage-1 to be dropped on load")
	}
	if _, exists := loaded["real-side-1"]; !exists {
		t.Fatalf("expected active real-side-1 enrichment to be preserved on load")
	}

	// 2. ApplySummaryEnrichmentToMap never stamps isSideQuestion=true onto an explicit CASCADE summary
	// and clears any pre-existing isSideQuestion=true flag.
	sumMap := map[string]interface{}{
		"trajectoryType": "CORTEX_TRAJECTORY_TYPE_CASCADE",
		"isSideQuestion": true,
	}
	ApplySummaryEnrichmentToMap(sumMap, SummaryEnrichment{
		CascadeID: "desktop-promoted-1",
		BranchOrigin: &SideQuestionOrigin{
			ParentCascadeID: "main-parent-1",
			ParentTitle:     "主会话",
			ForkStepIndex:   5,
			IsSideQuestion:  true,
		},
	}, nil)
	if _, has := sumMap["isSideQuestion"]; has {
		t.Fatalf("expected isSideQuestion cleared on explicit CASCADE summary, got %+v", sumMap)
	}
	if sumMap["forkStepIndex"] != -1 {
		t.Fatalf("expected forkStepIndex=-1 on explicit CASCADE summary, got %+v", sumMap)
	}

	// 3. applyTrajectoryDetailsToSummary clears pre-existing isSideQuestion=true when BranchOrigin is standalone
	sumMap2 := map[string]interface{}{
		"isSideQuestion": true,
	}
	applyTrajectoryDetailsToSummary(sumMap2, "promoted-lineage-1", TrajectoryDetails{
		BranchOrigin: &SideQuestionOrigin{
			ParentCascadeID: "main-parent-1",
			ParentTitle:     "主会话",
			ForkStepIndex:   -1,
			IsSideQuestion:  false,
		},
	}, nil)
	if _, has := sumMap2["isSideQuestion"]; has {
		t.Fatalf("expected applyTrajectoryDetailsToSummary to clear isSideQuestion on standalone origin, got %+v", sumMap2)
	}

	// 4. reconcileBranchOriginWithForkLineage overrides stale cached IsSideQuestion=true
	p := &Proxy{}
	reconciled := p.reconcileBranchOriginWithForkLineage("promoted-lineage-1", &SideQuestionOrigin{
		ParentCascadeID: "deleted-side-1",
		ForkStepIndex:   4,
		IsSideQuestion:  true,
	}, 0, "")
	if reconciled == nil || reconciled.IsSideQuestion || reconciled.ParentCascadeID != "main-parent-1" || reconciled.ForkStepIndex != -1 {
		t.Fatalf("expected reconcileBranchOriginWithForkLineage to override stale side origin, got %+v", reconciled)
	}
}

func TestV239_TerminalLiveTitleExtraction(t *testing.T) {
	if got := extractOSCTerminalTitle("hello \x1b]0;npm run dev\x07 world"); got != "npm run dev" {
		t.Fatalf("BEL OSC title mismatch: got %q", got)
	}
	if got := extractOSCTerminalTitle("\x1b]2;pytest -k auth\x1b\\done\x1b]0;git status\x07"); got != "git status" {
		t.Fatalf("last OSC title should win, got %q", got)
	}
	if got := extractTerminalStreamTitle([]byte(`{"displayTitle":"go test ./..."}`)); got != "go test ./..." {
		t.Fatalf("explicit displayTitle mismatch: got %q", got)
	}
	if got := extractTerminalStreamTitle([]byte(`{"output":"\u001b]2;vite build\u0007compiling"}`)); got != "vite build" {
		t.Fatalf("embedded OSC stream title mismatch: got %q", got)
	}
}

func TestV239_AutomationsStartingState(t *testing.T) {
	const sid = "test-auto-starting-239"
	noteAutomationStarting(sid)

	now := time.Now()
	oldEventTS := now.Add(-10 * time.Minute).UTC().Format(time.RFC3339)
	if starting, _ := isAutomationStarting(sid, oldEventTS, now); !starting {
		t.Fatalf("expected starting=true when latest event predates run_now")
	}

	// Once a newer event arrives, starting clears automatically
	newEventTS := now.Add(1 * time.Second).UTC().Format(time.RFC3339)
	if starting, _ := isAutomationStarting(sid, newEventTS, now.Add(2*time.Second)); starting {
		t.Fatalf("expected starting=false once a newer event arrives")
	}

	// Expired TTL clears automatically
	noteAutomationStarting(sid)
	if starting, _ := isAutomationStarting(sid, "", now.Add(automationStartingTTL+5*time.Second)); starting {
		t.Fatalf("expected starting=false after TTL expiration")
	}
}

func TestV239_AgentPlugins110HooksReadOnlyAndFailOpen(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	globalHooksPath := filepath.Join(tmpHome, ".gemini", "config", "hooks.json")
	t.Setenv("MGY_HOOKS_CONFIG_PATH", globalHooksPath)

	// Global PreToolUse hook
	if err := os.MkdirAll(filepath.Dir(globalHooksPath), 0o755); err != nil {
		t.Fatal(err)
	}
	globalHooks := `{
		"user-guard": {
			"enabled": true,
			"PreToolUse": [
				{
					"matcher": "run_command",
					"hooks": [{"type": "command", "command": "echo check"}]
				}
			]
		}
	}`
	if err := os.WriteFile(globalHooksPath, []byte(globalHooks), 0o600); err != nil {
		t.Fatal(err)
	}

	// Workspace PreToolUse hook
	wsDir := filepath.Join(tmpHome, "workspace-demo")
	if err := os.MkdirAll(filepath.Join(wsDir, ".agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	wsHooks := `{
		"ws-lint": {
			"enabled": true,
			"PreToolUse": [
				{
					"matcher": "edit_file",
					"hooks": [{"type": "command", "command": "npm run lint"}]
				}
			]
		}
	}`
	if err := os.WriteFile(filepath.Join(wsDir, ".agents", "hooks.json"), []byte(wsHooks), 0o600); err != nil {
		t.Fatal(err)
	}

	// Agent Plugins 1.1.0 bundled plugin hooks.json (read-only)
	pluginDir := filepath.Join(tmpHome, ".gemini", "config", "plugins", "demo-guard-plugin")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	pluginHooks := `{
		"plugin-policy": {
			"enabled": true,
			"PreToolUse": [
				{
					"matcher": "run_command",
					"hooks": [{"type": "command", "command": "policy-check --token=secret123"}]
				}
			]
		}
	}`
	if err := os.WriteFile(filepath.Join(pluginDir, "hooks.json"), []byte(pluginHooks), 0o600); err != nil {
		t.Fatal(err)
	}

	resp := collectLifecycleHooksForLang(wsDir, "en")
	var foundGlobal, foundWS, foundPlugin *HookEntrySummary
	for i := range resp.Hooks {
		h := &resp.Hooks[i]
		switch h.Scope {
		case "global":
			if h.Name == "user-guard" {
				foundGlobal = h
			}
		case "workspace":
			if h.Name == "ws-lint" {
				foundWS = h
			}
		case "plugin":
			if h.Name == "plugin-policy" {
				foundPlugin = h
			}
		}
	}
	if foundGlobal == nil || foundGlobal.ReadOnly || foundGlobal.FailMode != "fail_open" {
		t.Fatalf("expected global PreToolUse hook to be writable and fail_open, got %+v", foundGlobal)
	}
	if foundWS == nil || foundWS.ReadOnly || foundWS.FailMode != "fail_open" {
		t.Fatalf("expected workspace PreToolUse hook to be writable and fail_open, got %+v", foundWS)
	}
	if foundPlugin == nil || !foundPlugin.ReadOnly || foundPlugin.PluginName != "demo-guard-plugin" || foundPlugin.FailMode != "" {
		t.Fatalf("expected plugin hook to be readOnly with pluginName=demo-guard-plugin and empty failMode, got %+v", foundPlugin)
	}

	// Attempting to toggle a plugin hook must be rejected with HTTP 400
	p := &Proxy{}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/gateway/hooks/toggle", strings.NewReader(`{"scope":"plugin","name":"plugin-policy","enabled":false}`))
	p.HandleLifecycleHooks(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected HTTP 400 when toggling read-only plugin hook, got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestV239_RemoteToolsHandlers_SuccessAndUnsupportedFallback(t *testing.T) {
	t.Run("success_paths", func(t *testing.T) {
		var defaultPluginSet string
		var uploadedSkillName string
		var movedTargetProject string

		p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case strings.HasSuffix(r.URL.Path, "/UpdateAgentRemoteSession"):
				var body map[string]interface{}
				_ = json.NewDecoder(r.Body).Decode(&body)
				movedTargetProject, _ = body["projectId"].(string)
				_, _ = w.Write([]byte(`{"ok":true}`))
			case strings.HasSuffix(r.URL.Path, "/UploadRemoteSkill"):
				var body map[string]interface{}
				_ = json.NewDecoder(r.Body).Decode(&body)
				uploadedSkillName, _ = body["name"].(string)
				_, _ = w.Write([]byte(`{"uploaded":true}`))
			case strings.HasSuffix(r.URL.Path, "/ListRemotePlugins"):
				_, _ = w.Write([]byte(`{"plugins":[{"id":"cloud-runner","name":"Cloud Runner","isDefault":false}]}`))
			case strings.HasSuffix(r.URL.Path, "/SetDefaultRemotePlugin"):
				var body map[string]interface{}
				_ = json.NewDecoder(r.Body).Decode(&body)
				defaultPluginSet, _ = body["pluginId"].(string)
				_, _ = w.Write([]byte(`{}`))
			default:
				http.NotFound(w, r)
			}
		})
		methods := loadRPCBaseline(t)
		p.compat.setWithMethods("pid|2.39.0", evaluateCompatibility(methods, "2.39.0"), methods)

		// 1. Move remote conversation to project
		recMove := httptest.NewRecorder()
		p.HandleRemoteMoveProject(recMove, httptest.NewRequest(http.MethodPost, "/gateway/remote/move-project", strings.NewReader(`{"cascadeId":"c-remote-1","projectId":"proj-cloud-9"}`)))
		if recMove.Code != http.StatusOK || movedTargetProject != "proj-cloud-9" || !strings.Contains(recMove.Body.String(), `"ok":true`) {
			t.Fatalf("move project failed: code=%d target=%q body=%s", recMove.Code, movedTargetProject, recMove.Body.String())
		}

		// 2. Upload remote skill from temp HOME skill file
		tmpHome := testutil.TempHome(t)
		skillDir := filepath.Join(tmpHome, ".gemini", "antigravity", "skills", "demo-skill")
		if err := os.MkdirAll(skillDir, 0o755); err != nil {
			t.Fatal(err)
		}
		skillFile := filepath.Join(skillDir, "SKILL.md")
		if err := os.WriteFile(skillFile, []byte("# Demo Skill\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		postBody, _ := json.Marshal(map[string]string{"name": "demo-skill", "skillPath": skillDir})
		recSkill := httptest.NewRecorder()
		p.HandleRemoteSkills(recSkill, httptest.NewRequest(http.MethodPost, "/gateway/remote/skills", strings.NewReader(string(postBody))))
		if recSkill.Code != http.StatusOK || uploadedSkillName != "demo-skill" || !strings.Contains(recSkill.Body.String(), `"ok":true`) {
			t.Fatalf("upload remote skill failed: code=%d name=%q body=%s", recSkill.Code, uploadedSkillName, recSkill.Body.String())
		}

		// 3. List remote plugins + SetDefaultRemotePlugin
		recList := httptest.NewRecorder()
		p.HandleRemotePlugins(recList, httptest.NewRequest(http.MethodGet, "/gateway/remote/plugins", nil))
		if recList.Code != http.StatusOK || !strings.Contains(recList.Body.String(), `"cloud-runner"`) {
			t.Fatalf("list remote plugins failed: code=%d body=%s", recList.Code, recList.Body.String())
		}

		recDef := httptest.NewRecorder()
		p.HandleRemotePlugins(recDef, httptest.NewRequest(http.MethodPost, "/gateway/remote/plugins", strings.NewReader(`{"action":"set_default","pluginId":"cloud-runner","enabled":true}`)))
		if recDef.Code != http.StatusOK || defaultPluginSet != "cloud-runner" || !strings.Contains(recDef.Body.String(), `"ok":true`) {
			t.Fatalf("set default remote plugin failed: code=%d plugin=%q body=%s", recDef.Code, defaultPluginSet, recDef.Body.String())
		}
	})

	t.Run("unimplemented_returns_graceful_unsupported", func(t *testing.T) {
		p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotImplemented)
			_, _ = w.Write([]byte(`{"code":"unimplemented","message":"remote backend disabled"}`))
		})
		methods := loadRPCBaseline(t)
		p.compat.setWithMethods("pid|2.39.0", evaluateCompatibility(methods, "2.39.0"), methods)

		rec := httptest.NewRecorder()
		p.HandleRemotePlugins(rec, httptest.NewRequest(http.MethodGet, "/gateway/remote/plugins", nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"unsupported":true`) {
			t.Fatalf("expected graceful unsupported:true, got code=%d body=%s", rec.Code, rec.Body.String())
		}
	})
}

func TestStandalonePromotedSideTrajectoryPreservesTitleAndAllowsRename(t *testing.T) {
	testutil.TempHome(t)
	forkLineageMu.Lock()
	forkLineageCache = nil
	forkLineagePath = ""
	forkLineageMu.Unlock()
	defaultSummaryEnrichment.ResetForTest("")

	const parentID = "0209385b-dc33-4de1-b603-cb5e47a3acf1"
	const childID = "d358a6fb-a75e-4e7c-8cb8-4cbc2f36c498"

	t.Cleanup(func() {
		defaultBtwTracker.remove(childID)
		ClearTrajectoryCache(childID)
		ClearTrajectoryCache(parentID)
		defaultSummaryEnrichment.ResetForTest("")
		invalidateRawSummaryParsedCache(parentID, childID)
	})

	childTitle := "概念的起源"
	childSteps := 49
	childModTime := "2026-12-16T14:30:45Z"

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			var body struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body.CascadeID == childID {
				_, _ = w.Write([]byte(`{"status":"CASCADE_RUN_STATUS_IDLE","trajectory":{"cascadeId":"` + childID + `","trajectoryType":"CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION","parentReferences":[{"conversationId":"` + parentID + `","trajectoryType":"CORTEX_TRAJECTORY_TYPE_CASCADE","stepIndex":1,"referenceType":"CORTEX_TRAJECTORY_REFERENCE_TYPE_FORK"}],"steps":[{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"Parent Q"}]}},{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"response":"Parent A"}},{"type":"CORTEX_STEP_TYPE_SYSTEM_MESSAGE","systemMessage":{"eventType":"fork_notice","message":"<fork_notice>\nThis conversation was branched from a previous conversation (ID: ` + parentID + `).\n</fork_notice>"}},{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"发散一下"}]}},{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"response":"好的"}}]}}`))
				return
			}
			_, _ = w.Write([]byte(`{"status":"CASCADE_RUN_STATUS_IDLE","trajectory":{"cascadeId":"` + body.CascadeID + `","steps":[]}}`))
		case strings.HasSuffix(r.URL.Path, "/UpdateConversationAnnotations"):
			var body struct {
				CascadeIDs  []string `json:"cascadeIds"`
				Annotations struct {
					Title string `json:"title"`
				} `json:"annotations"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			for _, id := range body.CascadeIDs {
				if id == childID && strings.TrimSpace(body.Annotations.Title) != "" {
					childTitle = strings.TrimSpace(body.Annotations.Title)
				}
			}
			_, _ = w.Write([]byte(`{}`))
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			payload := map[string]interface{}{
				"trajectorySummaries": map[string]interface{}{
					parentID: map[string]interface{}{
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"stepCount":        32,
						"summary":          "概念的起源",
						"trajectoryType":   "CORTEX_TRAJECTORY_TYPE_CASCADE",
						"lastModifiedTime": "2026-11-28T15:08:56Z",
						"annotations": map[string]interface{}{
							"title":                  "概念的起源",
							"archived":               true,
							"sideQuestionCascadeIds": []string{childID},
							"sideQuestionTitles": map[string]string{
								childID: "Brainstorming Ideas",
							},
						},
					},
					childID: map[string]interface{}{
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"stepCount":        childSteps,
						"summary":          "概念的起源",
						"trajectoryType":   "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION",
						"lastModifiedTime": childModTime,
						"annotations": map[string]interface{}{
							"title":    childTitle,
							"archived": false,
						},
					},
				},
			}
			_ = json.NewEncoder(w).Encode(payload)
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	fetchChildSummary := func() map[string]interface{} {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
		req.Header.Set("X-Client-Type", "android")
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GetAllCascadeTrajectories failed: %d %s", rec.Code, rec.Body.String())
		}
		var resp struct {
			TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode GetAllCascadeTrajectories: %v", err)
		}
		child := resp.TrajectorySummaries[childID]
		if child == nil {
			t.Fatalf("expected child %q in summaries, got %+v", childID, resp.TrajectorySummaries)
		}
		return child
	}

	// 1. Opening /gateway/cascade/messages parses the legacy fork_notice trajectory as standalone (IsSideQuestion=false)
	msgRec := httptest.NewRecorder()
	p.ServeHTTP(msgRec, httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId="+childID, nil))
	if msgRec.Code != http.StatusOK {
		t.Fatalf("messages failed: %d %s", msgRec.Code, msgRec.Body.String())
	}
	var msgResp CascadeMessagesResponse
	if err := json.Unmarshal(msgRec.Body.Bytes(), &msgResp); err != nil {
		t.Fatal(err)
	}
	if msgResp.BranchOrigin == nil || msgResp.BranchOrigin.IsSideQuestion || msgResp.BranchOrigin.ParentCascadeID != parentID {
		t.Fatalf("expected standalone non-side BranchOrigin pointing to %q, got %+v", parentID, msgResp.BranchOrigin)
	}

	// 2. GetAllCascadeTrajectories must NOT overwrite child's own title with archived parent's "Brainstorming Ideas"
	childSum := fetchChildSummary()
	if childSum["isSideQuestion"] == true {
		t.Fatalf("standalone legacy fork must not be marked isSideQuestion=true: %+v", childSum)
	}
	ann, _ := childSum["annotations"].(map[string]interface{})
	if got, _ := ann["title"].(string); got != "概念的起源" {
		t.Fatalf("expected own title %q, got %q (summary=%v)", "概念的起源", got, childSum["summary"])
	}

	// 3. Renaming via UpdateConversationAnnotations must persist and stay visible on subsequent list refreshes
	renameRec := httptest.NewRecorder()
	renameReq := httptest.NewRequest(
		http.MethodPost,
		"/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations",
		strings.NewReader(`{"cascadeIds":["`+childID+`"],"annotations":{"title":"语言与概念颗粒度"},"mergeAnnotations":true}`),
	)
	p.ServeHTTP(renameRec, renameReq)
	if renameRec.Code != http.StatusOK {
		t.Fatalf("rename failed: %d %s", renameRec.Code, renameRec.Body.String())
	}

	renamedSum := fetchChildSummary()
	if renamedSum["isSideQuestion"] == true {
		t.Fatalf("renamed standalone cascade must not revert to isSideQuestion=true: %+v", renamedSum)
	}
	renamedAnn, _ := renamedSum["annotations"].(map[string]interface{})
	if got, _ := renamedAnn["title"].(string); got != "语言与概念颗粒度" {
		t.Fatalf("expected renamed title %q, got %q (summary=%v)", "语言与概念颗粒度", got, renamedSum["summary"])
	}

	// 4. Even after new steps advance stepCount/lastModifiedTime (causing GetFresh miss) and trajCache is cold,
	// monotonic standalone knowledge must keep the custom title and non-side classification.
	ClearTrajectoryCache(childID)
	childSteps = 51
	childModTime = "2026-12-17T08:00:00Z"
	p.invalidateAllTrajectories()

	advancedSum := fetchChildSummary()
	if advancedSum["isSideQuestion"] == true {
		t.Fatalf("standalone cascade regressed to isSideQuestion=true after stepCount advance: %+v", advancedSum)
	}
	advancedAnn, _ := advancedSum["annotations"].(map[string]interface{})
	if got, _ := advancedAnn["title"].(string); got != "语言与概念颗粒度" {
		t.Fatalf("renamed title clobbered after stepCount advance: got %q, want %q", got, "语言与概念颗粒度")
	}

	// 5. collectSideQuestionEntries on parent must not list the known standalone child as an active /btw branch.
	port, token := p.ActiveUpstream()
	if sides := p.collectSideQuestionEntries(context.Background(), parentID, port, token); len(sides) != 0 {
		t.Fatalf("expected 0 active side questions on parent for known standalone child, got %+v", sides)
	}
}
