package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/testutil"
)

func TestSubagentInteractions_ClearsParentHasErrorWhenSubagentWaitingOrRunning(t *testing.T) {
	testutil.TempHome(t)

	const (
		parentID   = "cid-parent-err-sub"
		childID    = "cid-child-wait-under-err"
		parentTraj = "traj-parent-err-sub"
		childTraj  = "traj-child-wait-under-err"
	)
	ClearTrajectoryCache(parentID)
	ClearTrajectoryCache(childID)
	t.Cleanup(func() {
		ClearTrajectoryCache(parentID)
		ClearTrajectoryCache(childID)
	})

	recentMod := time.Now().UTC().Add(-1 * time.Minute).Format(time.RFC3339)

	p, _ := newMockTLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_, _ = w.Write([]byte(`{
				"trajectorySummaries": {
					"` + parentID + `": {
						"summary": "Parent With Recovered Subagent",
						"status": "CASCADE_RUN_STATUS_IDLE",
						"stepCount": 3,
						"lastModifiedTime": "` + recentMod + `"
					},
					"` + childID + `": {
						"summary": "Waiting Browser Subagent",
						"status": "CASCADE_RUN_STATUS_WAITING_FOR_USER",
						"stepCount": 2,
						"parentConversationId": "` + parentID + `",
						"waitingSteps": [{"stepIndex": 1}],
						"lastModifiedTime": "` + recentMod + `"
					}
				}
			}`))
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			var req struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			switch req.CascadeID {
			case parentID:
				_, _ = w.Write([]byte(`{
					"status": "CASCADE_RUN_STATUS_IDLE",
					"numTotalSteps": 3,
					"trajectory": {
						"trajectoryId": "` + parentTraj + `",
						"cascadeId": "` + parentID + `",
						"steps": [
							{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE", "userInput": {"userResponse": "Generate assets"}},
							{"type": "CORTEX_STEP_TYPE_INVOKE_SUBAGENT", "status": "CORTEX_STEP_STATUS_RUNNING", "invokeSubagent": {
								"subagents": [{"typeName": "browser", "role": "Midjourney Producer"}],
								"results": [{"conversationId": "` + childID + `"}]
							}},
							{"type": "CORTEX_STEP_TYPE_ERROR_MESSAGE", "status": "CORTEX_STEP_STATUS_DONE", "errorMessage": {"error": {"userErrorMessage": "transient side error", "shortError": "503 unavailable"}}}
						]
					}
				}`))
			case childID:
				_, _ = w.Write([]byte(`{
					"status": "CASCADE_RUN_STATUS_WAITING_FOR_USER",
					"numTotalSteps": 2,
					"trajectory": {
						"trajectoryId": "` + childTraj + `",
						"cascadeId": "` + childID + `",
						"metadata": {
							"parentConversationId": "` + parentID + `",
							"subagentSpec": {"typeName": "browser", "role": "Midjourney Producer"}
						},
						"steps": [
							{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE", "userInput": {"userResponse": "Upload reference"}},
							{
								"type": "CORTEX_STEP_TYPE_GENERIC",
								"status": "CORTEX_STEP_STATUS_WAITING",
								"requestedInteraction": {
									"permission": {
										"resource": {"action": "custom", "target": "browser_upload:https://www.midjourney.com:ref.png"},
										"actionDescription": "uploading ref.png to https://www.midjourney.com"
									}
								}
							}
						]
					}
				}`))
			default:
				http.NotFound(w, r)
			}
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	rec := httptest.NewRecorder()
	p.handleCascadeMessages(rec, httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId="+parentID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("handleCascadeMessages status=%d body=%s", rec.Code, rec.Body.String())
	}
	var msgResp CascadeMessagesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &msgResp); err != nil {
		t.Fatalf("decode CascadeMessagesResponse: %v", err)
	}
	if msgResp.PendingInteraction == nil || msgResp.PendingInteraction.SourceCascadeID != childID {
		t.Fatalf("expected bubbled PendingInteraction from %s, got %+v", childID, msgResp.PendingInteraction)
	}
	if msgResp.Status != "CASCADE_RUN_STATUS_RUNNING" {
		t.Fatalf("expected Status=CASCADE_RUN_STATUS_RUNNING, got %q", msgResp.Status)
	}
	if msgResp.HasError || msgResp.ErrorMessage != "" {
		t.Fatalf("active waiting subagent must clear parent HasError/ErrorMessage so iOS APIClient does not coerce status back to ERROR and drop PendingInteraction; got hasError=%v errorMessage=%q", msgResp.HasError, msgResp.ErrorMessage)
	}

	details, err := p.FetchTrajectoryDetails(parentID, 0)
	if err != nil {
		t.Fatalf("FetchTrajectoryDetails: %v", err)
	}
	if details.PendingInteraction == nil || details.HasError || details.ErrorMessage != "" {
		t.Fatalf("FetchTrajectoryDetails must clear HasError when waiting subagent bubbles interaction; got pending=%+v hasError=%v err=%q", details.PendingInteraction, details.HasError, details.ErrorMessage)
	}
}

func TestSubagentInteractions_LazyLoadsUnloadedWaitingChildTrajectory(t *testing.T) {
	testutil.TempHome(t)

	const (
		parentID   = "cid-parent-lazy-sub"
		childID    = "cid-child-unloaded-wait"
		parentTraj = "traj-parent-lazy-sub"
		childTraj  = "traj-child-unloaded-wait"
	)
	ClearTrajectoryCache(parentID)
	ClearTrajectoryCache(childID)
	t.Cleanup(func() {
		ClearTrajectoryCache(parentID)
		ClearTrajectoryCache(childID)
	})

	recentMod := time.Now().UTC().Add(-30 * time.Second).Format(time.RFC3339)
	var childLoaded atomic.Bool
	var loadCalls atomic.Int32
	var mu sync.Mutex
	var submitted []map[string]interface{}

	p, _ := newMockTLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_, _ = w.Write([]byte(`{
				"trajectorySummaries": {
					"` + parentID + `": {
						"summary": "Parent With Unloaded Waiting Child",
						"status": "CASCADE_RUN_STATUS_IDLE",
						"stepCount": 2,
						"lastModifiedTime": "` + recentMod + `"
					},
					"` + childID + `": {
						"summary": "Unloaded Waiting Child",
						"status": "CASCADE_RUN_STATUS_WAITING_FOR_USER",
						"stepCount": 2,
						"parentConversationId": "` + parentID + `",
						"waitingSteps": [{"stepIndex": 1}],
						"lastModifiedTime": "` + recentMod + `"
					}
				}
			}`))
		case strings.HasSuffix(r.URL.Path, "/LoadTrajectory"):
			var req struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.CascadeID == childID {
				loadCalls.Add(1)
				childLoaded.Store(true)
			}
			_, _ = w.Write([]byte(`{}`))
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			var req struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			switch req.CascadeID {
			case parentID:
				_, _ = w.Write([]byte(`{
					"status": "CASCADE_RUN_STATUS_IDLE",
					"numTotalSteps": 2,
					"trajectory": {
						"trajectoryId": "` + parentTraj + `",
						"cascadeId": "` + parentID + `",
						"steps": [
							{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE", "userInput": {"userResponse": "Delegate choice"}}
						]
					}
				}`))
			case childID:
				if !childLoaded.Load() {
					w.WriteHeader(http.StatusNotFound)
					_, _ = w.Write([]byte(`{"code":"not_found","message":"trajectory not loaded in memory"}`))
					return
				}
				_, _ = w.Write([]byte(`{
					"status": "CASCADE_RUN_STATUS_WAITING_FOR_USER",
					"numTotalSteps": 2,
					"trajectory": {
						"trajectoryId": "` + childTraj + `",
						"cascadeId": "` + childID + `",
						"metadata": {"parentConversationId": "` + parentID + `"},
						"steps": [
							{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
							{
								"type": "CORTEX_STEP_TYPE_ASK_QUESTION",
								"status": "CORTEX_STEP_STATUS_WAITING",
								"requestedInteraction": {
									"askQuestion": {
										"questions": [{
											"question": "Which style should we use?",
											"options": [{"id": "1", "text": "2D Anime"}, {"id": "2", "text": "3D Cel"}]
										}]
									}
								}
							}
						]
					}
				}`))
			default:
				http.NotFound(w, r)
			}
		case strings.HasSuffix(r.URL.Path, "/HandleCascadeUserInteraction"):
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			submitted = append(submitted, body)
			mu.Unlock()
			_, _ = w.Write([]byte(`{}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	rec := httptest.NewRecorder()
	p.handleCascadeMessages(rec, httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId="+parentID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("handleCascadeMessages status=%d body=%s", rec.Code, rec.Body.String())
	}
	var msgResp CascadeMessagesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &msgResp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if loadCalls.Load() == 0 {
		t.Fatalf("expected LoadTrajectory fallback to be called for unloaded waiting child %s", childID)
	}
	if msgResp.PendingInteraction == nil || msgResp.PendingInteraction.Type != "ask_question" || msgResp.PendingInteraction.SourceCascadeID != childID {
		t.Fatalf("expected unloaded waiting child ask_question to bubble after LoadTrajectory, got %+v", msgResp.PendingInteraction)
	}

	// Simulate cold-start submission when child becomes unloaded again and route table was wiped.
	childLoaded.Store(false)
	ClearTrajectoryCache(childID)
	bubbledInteractionMu.Lock()
	delete(bubbledInteractionRoutes, bubbledInteractionRouteKey{parentCascadeID: parentID, childTrajectoryID: childTraj})
	bubbledInteractionMu.Unlock()

	legacyBody := `{"cascadeId":"` + parentID + `","trajectoryId":"` + childTraj + `","stepIndex":1,"type":"ask_question","optionId":"1"}`
	recSub := httptest.NewRecorder()
	p.HandleCascadeInteraction(recSub, httptest.NewRequest(http.MethodPost, "/gateway/cascade/interaction", strings.NewReader(legacyBody)))
	if recSub.Code != http.StatusOK {
		t.Fatalf("cold-start HandleCascadeInteraction failed: %d %s", recSub.Code, recSub.Body.String())
	}
	mu.Lock()
	defer mu.Unlock()
	if len(submitted) != 1 || submitted[0]["cascadeId"] != childID {
		t.Fatalf("expected cold-start legacy submit routed to %q after lazy load, got %+v", childID, submitted)
	}
}

func TestSubagentInteractions_ExcludesSideQuestionsAndPromotedStandaloneForks(t *testing.T) {
	testutil.TempHome(t)
	forkLineageMu.Lock()
	forkLineageCache = nil
	forkLineagePath = ""
	forkLineageMu.Unlock()
	defaultSummaryEnrichment.ResetForTest("")
	t.Cleanup(func() {
		forkLineageMu.Lock()
		forkLineageCache = nil
		forkLineagePath = ""
		forkLineageMu.Unlock()
		defaultSummaryEnrichment.ResetForTest("")
	})

	const (
		parentID   = "cid-parent-branches"
		sideID     = "cid-btw-side-waiting"
		promotedID = "cid-promoted-fork-waiting"
	)
	for _, cid := range []string{parentID, sideID, promotedID} {
		ClearTrajectoryCache(cid)
		id := cid
		t.Cleanup(func() { ClearTrajectoryCache(id) })
	}

	recordPromotedForkLineage(promotedID, "old-ephemeral-side", parentID, "Origin Parent", false)
	recentMod := time.Now().UTC().Add(-1 * time.Minute).Format(time.RFC3339)

	p := newContractMockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_, _ = w.Write([]byte(`{
				"trajectorySummaries": {
					"` + parentID + `": {
						"summary": "Origin Parent",
						"status": "CASCADE_RUN_STATUS_IDLE",
						"stepCount": 5,
						"lastModifiedTime": "` + recentMod + `"
					},
					"` + sideID + `": {
						"summary": "Active Side Question",
						"status": "CASCADE_RUN_STATUS_WAITING_FOR_USER",
						"stepCount": 3,
						"trajectoryType": "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION",
						"trajectoryMetadata": {"parentConversationId": "` + parentID + `"},
						"waitingSteps": [{"stepIndex": 2}],
						"lastModifiedTime": "` + recentMod + `"
					},
					"` + promotedID + `": {
						"summary": "Promoted Standalone Session",
						"status": "CASCADE_RUN_STATUS_WAITING_FOR_USER",
						"stepCount": 4,
						"trajectoryType": "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION",
						"trajectoryMetadata": {"parentConversationId": "` + parentID + `"},
						"waitingSteps": [{"stepIndex": 3}],
						"lastModifiedTime": "` + recentMod + `"
					}
				}
			}`))
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			var req struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			switch req.CascadeID {
			case parentID:
				_, _ = w.Write([]byte(`{
					"status": "CASCADE_RUN_STATUS_IDLE",
					"numTotalSteps": 2,
					"trajectory": {
						"trajectoryId": "traj-parent-branches",
						"cascadeId": "` + parentID + `",
						"steps": [
							{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE", "userInput": {"userResponse": "Hello"}},
							{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": {"response": "Done."}}
						]
					}
				}`))
			case sideID, promotedID:
				_, _ = w.Write([]byte(`{
					"status": "CASCADE_RUN_STATUS_WAITING_FOR_USER",
					"numTotalSteps": 2,
					"trajectory": {
						"trajectoryId": "traj-` + req.CascadeID + `",
						"cascadeId": "` + req.CascadeID + `",
						"steps": [
							{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
							{
								"type": "CORTEX_STEP_TYPE_RUN_COMMAND",
								"status": "CORTEX_STEP_STATUS_WAITING",
								"requestedInteraction": {"runCommand": {"commandLine": "echo branch-cmd"}}
							}
						]
					}
				}`))
			default:
				http.NotFound(w, r)
			}
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	// 1. Origin parent conversation must remain IDLE with no leaked PendingInteraction from side/promoted branches.
	recMsg := httptest.NewRecorder()
	p.handleCascadeMessages(recMsg, httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId="+parentID, nil))
	if recMsg.Code != http.StatusOK {
		t.Fatalf("handleCascadeMessages status=%d body=%s", recMsg.Code, recMsg.Body.String())
	}
	var msgResp CascadeMessagesResponse
	if err := json.Unmarshal(recMsg.Body.Bytes(), &msgResp); err != nil {
		t.Fatalf("decode messages: %v", err)
	}
	if msgResp.PendingInteraction != nil {
		t.Fatalf("side question / promoted standalone fork must NOT bubble PendingInteraction onto origin parent, got %+v", msgResp.PendingInteraction)
	}
	if msgResp.Status != "CASCADE_RUN_STATUS_IDLE" {
		t.Fatalf("side question / promoted standalone fork must NOT promote origin parent to RUNNING, got %q", msgResp.Status)
	}

	// 2. Conversation list must keep promoted standalone session visible (not hidden as an internal subagent)
	// and must not flag origin parent as waiting on subagents.
	listReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	listReq.Header.Set("X-Client-Type", "ios")
	recList := httptest.NewRecorder()
	p.ServeHTTP(recList, listReq)
	if recList.Code != http.StatusOK {
		t.Fatalf("GetAllCascadeTrajectories status=%d body=%s", recList.Code, recList.Body.String())
	}
	var listResp struct {
		TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(recList.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if listResp.TrajectorySummaries[promotedID] == nil {
		t.Fatalf("expected promoted standalone cascade %q to remain visible in GetAllCascadeTrajectories, got nil", promotedID)
	}
	if parentSum := listResp.TrajectorySummaries[parentID]; parentSum != nil {
		if parentSum["hasWaitingSubagents"] == true || parentSum["needsInput"] == true {
			t.Fatalf("origin parent must not inherit needsInput/hasWaitingSubagents from promoted fork or side question: %+v", parentSum)
		}
	}
}

func TestSubagentInteractions_ColdStartRoutesDBLinkedDescendantWithSourceCascadeID(t *testing.T) {
	testutil.TempHome(t)

	const (
		parentID = "cid-parent-db-route"
		childID  = "cid-child-db-only"
	)
	ClearSubagentTokenCaches()
	t.Cleanup(ClearSubagentTokenCaches)

	origLookup := lookupDirectSubagentChildren
	t.Cleanup(func() {
		lookupDirectSubagentChildren = origLookup
	})
	lookupDirectSubagentChildren = func(pid string) []string {
		if pid == parentID {
			return []string{childID}
		}
		return nil
	}

	var mu sync.Mutex
	var submitted []map[string]interface{}

	p, _ := newMockTLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			// Child summary omits parentConversationId; link is supplied by SQLite summary DB (lookupDirectSubagentChildren).
			_, _ = w.Write([]byte(`{
				"trajectorySummaries": {
					"` + parentID + `": {"summary": "Parent", "status": "CASCADE_RUN_STATUS_IDLE", "stepCount": 3},
					"` + childID + `": {"summary": "DB Linked Child", "status": "CASCADE_RUN_STATUS_WAITING_FOR_USER", "stepCount": 2}
				}
			}`))
		case strings.HasSuffix(r.URL.Path, "/HandleCascadeUserInteraction"):
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			submitted = append(submitted, body)
			mu.Unlock()
			_, _ = w.Write([]byte(`{}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	bubbledInteractionMu.Lock()
	bubbledInteractionRoutes = make(map[bubbledInteractionRouteKey]bubbledInteractionRouteEntry)
	bubbledInteractionMu.Unlock()

	body := `{"cascadeId":"` + parentID + `","sourceCascadeId":"` + childID + `","trajectoryId":"traj-db-child","stepIndex":1,"type":"permission","optionId":"1","scope":1,"allow":true,"target":"git status"}`
	rec := httptest.NewRecorder()
	p.HandleCascadeInteraction(rec, httptest.NewRequest(http.MethodPost, "/gateway/cascade/interaction", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("HandleCascadeInteraction status=%d body=%s", rec.Code, rec.Body.String())
	}
	mu.Lock()
	defer mu.Unlock()
	if len(submitted) != 1 || submitted[0]["cascadeId"] != childID {
		t.Fatalf("expected DB-linked sourceCascadeId routed to child %q on cold start, got %+v", childID, submitted)
	}
}
