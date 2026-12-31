package proxy

import (
	"encoding/binary"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
)

type stubDiscoverer struct {
	info *inspector.InstanceInfo
}

func (s *stubDiscoverer) Current() *inspector.InstanceInfo { return s.info }
func (s *stubDiscoverer) Scan() *inspector.InstanceInfo    { return s.info }
func (s *stubDiscoverer) Start()                           {}
func (s *stubDiscoverer) Stop()                            {}
func (s *stubDiscoverer) OnUpdate(fn func(inspector.InstanceInfo)) {
	if s.info != nil {
		fn(*s.info)
	}
}

func TestHandleStatusStripsCSRFToken(t *testing.T) {
	secret := "super-secret-csrf-token-do-not-leak"
	insp := &stubDiscoverer{info: &inspector.InstanceInfo{
		PID:          4242,
		Port:         12345,
		CSRFToken:    secret,
		DiscoveredAt: time.Now(),
		IsHealthy:    true,
	}}
	p := NewProxy(insp)

	req := httptest.NewRequest(http.MethodGet, "/gateway/status", nil)
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, secret) {
		t.Fatalf("status JSON leaked csrf token: %s", body)
	}
	if strings.Contains(body, `"csrf_token":"`) && strings.Contains(body, secret) {
		t.Fatalf("csrf_token field still populated: %s", body)
	}
	var status GatewayStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatalf("failed to decode status: %v", err)
	}
	if status.OS != runtime.GOOS {
		t.Errorf("expected OS %s, got %s", runtime.GOOS, status.OS)
	}
	if status.Platform != runtime.GOOS {
		t.Errorf("expected Platform %s, got %s", runtime.GOOS, status.Platform)
	}
}

func TestProxyStatusAndRpc(t *testing.T) {
	insp := inspector.NewInspector(5 * time.Second)
	info := insp.Scan()
	if info == nil {
		t.Skip("Antigravity instance not available, skipping proxy test")
	}

	p := NewProxy(insp)

	// Test 1: /gateway/status
	req := httptest.NewRequest(http.MethodGet, "/gateway/status", nil)
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var status GatewayStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatalf("failed to decode status: %v", err)
	}
	if status.Status != "connected" {
		t.Errorf("expected status connected, got %s", status.Status)
	}

	// Test 2: /api/exa.language_server_pb.LanguageServerService/GetStatus
	rpcReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetStatus", strings.NewReader("{}"))
	rpcReq.Header.Set("Content-Type", "application/json")
	rpcRec := httptest.NewRecorder()
	p.ServeHTTP(rpcRec, rpcReq)

	if rpcRec.Code != http.StatusOK {
		t.Fatalf("expected 200 from proxied RPC, got %d: %s", rpcRec.Code, rpcRec.Body.String())
	}
	t.Logf("Proxied GetStatus returned: %s", rpcRec.Body.String())
}

func TestGetAllCascadeTrajectoriesNeedsInput(t *testing.T) {
	// Setup mock upstream server
	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			w.Write([]byte(`{
				"trajectorySummaries": {
					"traj-waiting": {
						"summary": "Needs user permission",
						"status": "CASCADE_RUN_STATUS_RUNNING",
						"stepCount": 5,
						"lastModifiedTime": "2026-09-10T00:00:00Z"
					},
					"traj-normal": {
						"summary": "Normal running task",
						"status": "CASCADE_RUN_STATUS_RUNNING",
						"stepCount": 3,
						"lastModifiedTime": "2026-09-10T00:00:00Z"
					}
				}
			}`))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/LoadTrajectory") {
			w.Write([]byte("{}"))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory") {
			var body struct {
				CascadeID string `json:"cascadeId"`
			}
			json.NewDecoder(r.Body).Decode(&body)
			if body.CascadeID == "traj-waiting" {
				w.Write([]byte(`{
					"status": "CASCADE_RUN_STATUS_RUNNING",
					"trajectory": {
						"trajectoryId": "traj-waiting",
						"cascadeId": "traj-waiting",
						"steps": [
							{
								"type": "CORTEX_STEP_TYPE_USER_INPUT",
								"status": "CORTEX_STEP_STATUS_DONE"
							},
							{
								"type": "CORTEX_STEP_TYPE_GENERIC",
								"status": "CORTEX_STEP_STATUS_WAITING",
								"requestedInteraction": {
									"permission": {
										"resource": {
											"action": "run_command",
											"target": "npm run build"
										}
									}
								}
							}
						]
					}
				}`))
			} else {
				w.Write([]byte(`{
					"status": "CASCADE_RUN_STATUS_RUNNING",
					"trajectory": {
						"trajectoryId": "traj-normal",
						"cascadeId": "traj-normal",
						"steps": [
							{
								"type": "CORTEX_STEP_TYPE_USER_INPUT",
								"status": "CORTEX_STEP_STATUS_DONE"
							},
							{
								"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
								"status": "CORTEX_STEP_STATUS_GENERATING",
								"plannerResponse": { "response": "Thinking..." }
							}
						]
					}
				}`))
			}
			return
		}
		http.NotFound(w, r)
	}))
	defer mockUpstream.Close()

	// Parse mock port
	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port

	p := NewProxy(inspector.NewInspector(10 * time.Second))
	p.updateUpstream(inspector.InstanceInfo{
		PID:       1234,
		Port:      port,
		CSRFToken: "test-token",
		IsHealthy: true,
	})

	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		TrajectorySummaries map[string]struct {
			Summary    string `json:"summary"`
			Status     string `json:"status"`
			NeedsInput *bool  `json:"needsInput"`
		} `json:"trajectorySummaries"`
	}

	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	waiting, ok := resp.TrajectorySummaries["traj-waiting"]
	if !ok {
		t.Fatalf("missing traj-waiting in response")
	}
	if waiting.NeedsInput == nil || !*waiting.NeedsInput {
		t.Errorf("expected traj-waiting to have needsInput=true, got %+v", waiting.NeedsInput)
	}

	normal, ok := resp.TrajectorySummaries["traj-normal"]
	if !ok {
		t.Fatalf("missing traj-normal in response")
	}
	if normal.NeedsInput != nil && *normal.NeedsInput {
		t.Errorf("expected traj-normal to NOT have needsInput=true, got %+v", normal.NeedsInput)
	}
}

func TestGetAllCascadeTrajectories_CanProceedNeedsInput(t *testing.T) {
	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			w.Write([]byte(`{
				"trajectorySummaries": {
					"traj-proceed": {
						"summary": "Plan awaiting user approval",
						"status": "CASCADE_RUN_STATUS_IDLE",
						"stepCount": 10,
						"lastModifiedTime": "2026-09-09T10:00:00Z"
					},
					"traj-done": {
						"summary": "Completed session",
						"status": "CASCADE_RUN_STATUS_IDLE",
						"stepCount": 15,
						"lastModifiedTime": "2026-09-08T00:00:00Z"
					}
				}
			}`))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory") {
			var body struct {
				CascadeID string `json:"cascadeId"`
			}
			json.NewDecoder(r.Body).Decode(&body)
			if body.CascadeID == "traj-proceed" {
				w.Write([]byte(`{
					"status": "CASCADE_RUN_STATUS_IDLE",
					"trajectory": {
						"trajectoryId": "traj-proceed",
						"cascadeId": "traj-proceed",
						"steps": [
							{
								"type": "CORTEX_STEP_TYPE_USER_INPUT",
								"status": "CORTEX_STEP_STATUS_DONE"
							},
							{
								"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
								"status": "CORTEX_STEP_STATUS_DONE"
							},
							{
								"type": "CORTEX_STEP_TYPE_CODE_ACTION",
								"status": "CORTEX_STEP_STATUS_DONE",
								"codeAction": {
									"isArtifactFile": true,
									"artifactMetadata": {
										"summary": "Plan",
										"requestFeedback": true,
										"userFacing": true
									},
									"actionResult": {
										"edit": {
											"absoluteUri": "file:///path/to/implementation_plan.md"
										}
									}
								}
							}
						]
					}
				}`))
			} else {
				w.Write([]byte(`{
					"status": "CASCADE_RUN_STATUS_IDLE",
					"trajectory": {
						"trajectoryId": "traj-done",
						"cascadeId": "traj-done",
						"steps": [
							{
								"type": "CORTEX_STEP_TYPE_USER_INPUT",
								"status": "CORTEX_STEP_STATUS_DONE"
							},
							{
								"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
								"status": "CORTEX_STEP_STATUS_DONE"
							}
						]
					}
				}`))
			}
			return
		}
		http.NotFound(w, r)
	}))
	defer mockUpstream.Close()

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p := NewProxy(inspector.NewInspector(10 * time.Second))
	p.updateUpstream(inspector.InstanceInfo{
		PID:       1234,
		Port:      port,
		CSRFToken: "test-token",
		IsHealthy: true,
	})

	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		TrajectorySummaries map[string]struct {
			Summary    string `json:"summary"`
			Status     string `json:"status"`
			NeedsInput *bool  `json:"needsInput"`
		} `json:"trajectorySummaries"`
	}

	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	proceedItem, ok := resp.TrajectorySummaries["traj-proceed"]
	if !ok {
		t.Fatalf("missing traj-proceed in response")
	}
	if proceedItem.NeedsInput == nil || !*proceedItem.NeedsInput {
		t.Errorf("expected traj-proceed to have needsInput=true, got %+v", proceedItem.NeedsInput)
	}

	doneItem, ok := resp.TrajectorySummaries["traj-done"]
	if !ok {
		t.Fatalf("missing traj-done in response")
	}
	if doneItem.NeedsInput != nil && *doneItem.NeedsInput {
		t.Errorf("expected traj-done to NOT have needsInput=true, got %+v", doneItem.NeedsInput)
	}
}

func TestGetAllCascadeTrajectories_ApprovedPlanWorkingNotNeedsInput(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	// Simulate on-disk implementation_plan.md.metadata.json with requestFeedback=true and no walkthrough.md
	// for both a RUNNING session (user approved the plan and agent is working) and an IDLE session where
	// the user already approved the plan in an earlier turn, plus an older IDLE session genuinely awaiting Proceed.
	for _, cid := range []string{"traj-working-after-plan", "traj-approved-idle", "traj-older-proceed"} {
		brainDir := filepath.Join(home, ".gemini", "antigravity", "brain", cid)
		if err := os.MkdirAll(brainDir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", brainDir, err)
		}
		metaPath := filepath.Join(brainDir, "implementation_plan.md.metadata.json")
		if err := os.WriteFile(metaPath, []byte(`{"requestFeedback":true,"userFacing":true}`), 0o644); err != nil {
			t.Fatalf("write %s: %v", metaPath, err)
		}
		defer ClearTrajectoryCache(cid)
	}

	planURI := func(cid string) string {
		return "file://" + filepath.ToSlash(filepath.Join(home, ".gemini", "antigravity", "brain", cid, "implementation_plan.md"))
	}

	// Pre-populate trajCache for traj-working-after-plan with a STALE IDLE snapshot where CanProceed was true,
	// verifying Step 1 invalidates stale cache entries when the summary transitions to RUNNING.
	var staleIdleResp upstreamTrajectoryResp
	_ = json.Unmarshal([]byte(`{
		"status": "CASCADE_RUN_STATUS_IDLE",
		"trajectory": {
			"cascadeId": "traj-working-after-plan",
			"steps": [
				{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
				{
					"type": "CORTEX_STEP_TYPE_CODE_ACTION",
					"status": "CORTEX_STEP_STATUS_DONE",
					"codeAction": {
						"isArtifactFile": true,
						"artifactMetadata": {"requestFeedback": true, "userFacing": true},
						"actionResult": {"edit": {"absoluteUri": "`+planURI("traj-working-after-plan")+`", "createFile": true}}
					}
				}
			]
		}
	}`), &staleIdleResp)
	defaultTrajCache.trajCacheMu.Lock()
	defaultTrajCache.trajCache["traj-working-after-plan"] = &trajectoryCacheEntry{
		fetchedAt: time.Now(),
		data:      &staleIdleResp,
	}
	defaultTrajCache.trajCacheMu.Unlock()

	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			w.Write([]byte(`{
				"trajectorySummaries": {
					"traj-working-after-plan": {
						"summary": "Antigravity 2.29.1 Update Details",
						"status": "CASCADE_RUN_STATUS_RUNNING",
						"stepCount": 4,
						"lastModifiedTime": "2026-11-08T05:32:00Z"
					},
					"traj-approved-idle": {
						"summary": "Approved plan already executed",
						"status": "CASCADE_RUN_STATUS_IDLE",
						"stepCount": 4,
						"lastModifiedTime": "2026-11-08T05:20:00Z"
					},
					"traj-recent-1": {
						"summary": "Recent 1",
						"status": "CASCADE_RUN_STATUS_IDLE",
						"stepCount": 2,
						"lastModifiedTime": "2026-11-08T05:31:00Z"
					},
					"traj-recent-2": {
						"summary": "Recent 2",
						"status": "CASCADE_RUN_STATUS_IDLE",
						"stepCount": 2,
						"lastModifiedTime": "2026-11-08T05:30:00Z"
					},
					"traj-older-proceed": {
						"summary": "Older session awaiting Proceed",
						"status": "CASCADE_RUN_STATUS_IDLE",
						"stepCount": 2,
						"lastModifiedTime": "2026-11-08T01:00:00Z"
					}
				}
			}`))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory") {
			var body struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			switch body.CascadeID {
			case "traj-working-after-plan":
				u := planURI("traj-working-after-plan")
				w.Write([]byte(`{
					"status": "CASCADE_RUN_STATUS_RUNNING",
					"trajectory": {
						"trajectoryId": "traj-working-after-plan",
						"cascadeId": "traj-working-after-plan",
						"steps": [
							{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
							{
								"type": "CORTEX_STEP_TYPE_CODE_ACTION",
								"status": "CORTEX_STEP_STATUS_DONE",
								"codeAction": {
									"isArtifactFile": true,
									"artifactMetadata": {"requestFeedback": true, "userFacing": true},
									"actionResult": {"edit": {"absoluteUri": "` + u + `", "createFile": true}}
								}
							},
							{
								"type": "CORTEX_STEP_TYPE_USER_INPUT",
								"status": "CORTEX_STEP_STATUS_DONE",
								"userInput": {"items": [{"text": "Comments on artifact URI: ` + u + `\nThe user has approved this document."}]}
							},
							{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_GENERATING"}
						]
					}
				}`))
			case "traj-approved-idle":
				u := planURI("traj-approved-idle")
				w.Write([]byte(`{
					"status": "CASCADE_RUN_STATUS_IDLE",
					"trajectory": {
						"trajectoryId": "traj-approved-idle",
						"cascadeId": "traj-approved-idle",
						"steps": [
							{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
							{
								"type": "CORTEX_STEP_TYPE_CODE_ACTION",
								"status": "CORTEX_STEP_STATUS_DONE",
								"codeAction": {
									"isArtifactFile": true,
									"artifactMetadata": {"requestFeedback": true, "userFacing": true},
									"actionResult": {"edit": {"absoluteUri": "` + u + `", "createFile": true}}
								}
							},
							{
								"type": "CORTEX_STEP_TYPE_USER_INPUT",
								"status": "CORTEX_STEP_STATUS_DONE",
								"userInput": {"items": [{"text": "Comments on artifact URI: ` + u + `\nThe user has approved this document."}]}
							},
							{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": {"response": "Done"}}
						]
					}
				}`))
			case "traj-older-proceed":
				u := planURI("traj-older-proceed")
				w.Write([]byte(`{
					"status": "CASCADE_RUN_STATUS_IDLE",
					"trajectory": {
						"trajectoryId": "traj-older-proceed",
						"cascadeId": "traj-older-proceed",
						"steps": [
							{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
							{
								"type": "CORTEX_STEP_TYPE_CODE_ACTION",
								"status": "CORTEX_STEP_STATUS_DONE",
								"codeAction": {
									"isArtifactFile": true,
									"actionResult": {"edit": {"absoluteUri": "` + u + `", "createFile": true}}
								}
							}
						]
					}
				}`))
			default:
				w.Write([]byte(`{
					"status": "CASCADE_RUN_STATUS_IDLE",
					"trajectory": {
						"trajectoryId": "` + body.CascadeID + `",
						"cascadeId": "` + body.CascadeID + `",
						"steps": [
							{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
							{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE"}
						]
					}
				}`))
			}
			return
		}
		http.NotFound(w, r)
	}))
	defer mockUpstream.Close()

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p := NewProxy(inspector.NewInspector(10 * time.Second))
	p.updateUpstream(inspector.InstanceInfo{
		PID:       1234,
		Port:      port,
		CSRFToken: "test-token",
		IsHealthy: true,
	})

	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		TrajectorySummaries map[string]struct {
			Summary    string `json:"summary"`
			Status     string `json:"status"`
			NeedsInput *bool  `json:"needsInput"`
		} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	workingItem := resp.TrajectorySummaries["traj-working-after-plan"]
	if workingItem.Status != "CASCADE_RUN_STATUS_RUNNING" {
		t.Errorf("expected traj-working-after-plan status RUNNING, got %s", workingItem.Status)
	}
	if workingItem.NeedsInput != nil && *workingItem.NeedsInput {
		t.Errorf("expected traj-working-after-plan to NOT have needsInput=true while working after plan approval, got %+v", workingItem.NeedsInput)
	}

	approvedIdleItem := resp.TrajectorySummaries["traj-approved-idle"]
	if approvedIdleItem.NeedsInput != nil && *approvedIdleItem.NeedsInput {
		t.Errorf("expected traj-approved-idle to NOT have needsInput=true after plan was approved, got %+v", approvedIdleItem.NeedsInput)
	}

	olderProceedItem := resp.TrajectorySummaries["traj-older-proceed"]
	if olderProceedItem.NeedsInput == nil || !*olderProceedItem.NeedsInput {
		t.Errorf("expected traj-older-proceed (discovered via disk metadata) to have needsInput=true, got %+v", olderProceedItem.NeedsInput)
	}
}

func TestFilterSubagentTrajectories(t *testing.T) {
	// 1. Direct unit test of isSubagentTrajectoryMap
	tests := []struct {
		name     string
		id       string
		summary  map[string]interface{}
		expected bool
	}{
		{
			name: "Normal user session with matching root ID",
			id:   "user-session-1",
			summary: map[string]interface{}{
				"summary": "Optimize mobile UI",
				"trajectoryMetadata": map[string]interface{}{
					"rootConversationId": "user-session-1",
					"workspaceUris":      []interface{}{"file:///Users/hal9000/Projects/app"},
				},
			},
			expected: false,
		},
		{
			name: "Legitimate user session with pure English title (Code Review and Architecture)",
			id:   "user-session-en-1",
			summary: map[string]interface{}{
				"summary": "Code Review and Architecture Analysis",
				"trajectoryMetadata": map[string]interface{}{
					"rootConversationId": "user-session-en-1",
					"workspaceUris":      []interface{}{"file:///Users/hal9000/Projects/app"},
				},
			},
			expected: false,
		},
		{
			name: "Legitimate user session with pure English title (Fix crash bug)",
			id:   "user-session-en-2",
			summary: map[string]interface{}{
				"summary": "Fix auth token refresh crash bug",
				"trajectoryMetadata": map[string]interface{}{
					"rootConversationId": "user-session-en-2",
					"workspaceUris":      []interface{}{"file:///Users/hal9000/Projects/app"},
				},
			},
			expected: false,
		},
		{
			name: "Subagent with parentConversationId",
			id:   "sub-1",
			summary: map[string]interface{}{
				"summary": "Application Log File Analysis",
				"trajectoryMetadata": map[string]interface{}{
					"parentConversationId": "user-session-1",
					"rootConversationId":   "user-session-1",
				},
			},
			expected: true,
		},
		{
			name: "Subagent with subagentSpec",
			id:   "sub-2",
			summary: map[string]interface{}{
				"summary": "Frontend Codebase Analysis",
				"trajectoryMetadata": map[string]interface{}{
					"subagentSpec": map[string]interface{}{
						"role":     "Frontend Code Researcher",
						"typeName": "research",
					},
				},
			},
			expected: true,
		},
		{
			name: "Subagent with explicit agentScript subagent=true",
			id:   "sub-3",
			summary: map[string]interface{}{
				"summary": "Python Backend Code Review",
				"trajectoryMetadata": map[string]interface{}{
					"agentScript": map[string]interface{}{
						"name":     "research",
						"subagent": true,
					},
				},
			},
			expected: true,
		},
		{
			name: "Subagent with explicit agentScript hidden=true",
			id:   "sub-3b",
			summary: map[string]interface{}{
				"summary": "Hidden Background Script",
				"trajectoryMetadata": map[string]interface{}{
					"agentScript": map[string]interface{}{
						"name":   "internal",
						"hidden": true,
					},
				},
			},
			expected: true,
		},
		{
			name: "Top-level custom agentScript without boolean flags stays visible",
			id:   "custom-main-1",
			summary: map[string]interface{}{
				"summary": "Custom Persona Session",
				"trajectoryMetadata": map[string]interface{}{
					"rootConversationId": "custom-main-1",
					"interactionMode":    "INTERACTION_MODE_INTERACTIVE",
					"agentScript": map[string]interface{}{
						"name": "exp",
					},
				},
			},
			expected: false,
		},
		{
			name: "Subagent with nestingDepth > 0",
			id:   "sub-4",
			summary: map[string]interface{}{
				"summary": "Runtime LLM Fallback Mechanisms",
				"trajectoryMetadata": map[string]interface{}{
					"nestingDepth": float64(1),
				},
			},
			expected: true,
		},
		{
			name: "Battle mode fork session",
			id:   "fork-1",
			summary: map[string]interface{}{
				"summary": "Battle mode fork candidate",
				"trajectoryMetadata": map[string]interface{}{
					"isBattleModeFork": true,
				},
			},
			expected: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := isSubagentTrajectoryMap(tc.summary, tc.id)
			if got != tc.expected {
				t.Errorf("%s: expected isSubagent=%v, got %v", tc.name, tc.expected, got)
			}
		})
	}

	// 2. Integration test through proxy /api/.../GetAllCascadeTrajectories
	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			w.Write([]byte(`{
				"trajectorySummaries": {
					"real-user-session": {
						"summary": "真实用户发起的会话",
						"status": "CASCADE_RUN_STATUS_IDLE",
						"stepCount": 20,
						"lastModifiedTime": "2026-09-10T00:00:00Z",
						"trajectoryMetadata": {
							"rootConversationId": "real-user-session",
							"workspaceUris": ["file:///path/to/project"]
						}
					},
					"subagent-with-parent": {
						"summary": "Application Log File Analysis",
						"status": "CASCADE_RUN_STATUS_IDLE",
						"stepCount": 10,
						"lastModifiedTime": "2026-09-10T00:00:00Z",
						"trajectoryMetadata": {
							"parentConversationId": "real-user-session",
							"rootConversationId": "real-user-session",
							"nestingDepth": 1
						}
					},
					"subagent-with-spec": {
						"summary": "Frontend Codebase Analysis",
						"status": "CASCADE_RUN_STATUS_IDLE",
						"stepCount": 15,
						"lastModifiedTime": "2026-09-10T00:00:00Z",
						"trajectoryMetadata": {
							"subagentSpec": {
								"role": "Frontend Code Researcher"
							}
						}
					}
				}
			}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer mockUpstream.Close()

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p := NewProxy(inspector.NewInspector(10 * time.Second))
	p.updateUpstream(inspector.InstanceInfo{
		PID:       1234,
		Port:      port,
		CSRFToken: "test-token",
		IsHealthy: true,
	})

	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		TrajectorySummaries map[string]interface{} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode json: %v", err)
	}

	if _, ok := resp.TrajectorySummaries["real-user-session"]; !ok {
		t.Errorf("expected real-user-session to be present in summaries")
	}
	if _, ok := resp.TrajectorySummaries["subagent-with-parent"]; ok {
		t.Errorf("expected subagent-with-parent to be filtered out")
	}
	if _, ok := resp.TrajectorySummaries["subagent-with-spec"]; ok {
		t.Errorf("expected subagent-with-spec to be filtered out")
	}
}

func TestSendUserCascadeMessageDeduplication(t *testing.T) {
	upstreamCallCount := 0
	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage") {
			upstreamCallCount++
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("{}"))
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer mockUpstream.Close()

	insp := inspector.NewInspector(5 * time.Second)
	p := NewProxy(insp)

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p.updateUpstream(inspector.InstanceInfo{
		Port:      port,
		CSRFToken: "test-token",
		IsHealthy: true,
	})

	msgPayload := `{"cascadeId":"cascade-dup-test","items":[{"text":"Deploy the fix"}]}`

	// 1. First send -> should reach upstream
	req1 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", strings.NewReader(msgPayload))
	req1.Header.Set("Content-Type", "application/json")
	rec1 := httptest.NewRecorder()
	p.ServeHTTP(rec1, req1)

	if rec1.Code != http.StatusOK {
		t.Fatalf("first request expected 200, got %d", rec1.Code)
	}
	if upstreamCallCount != 1 {
		t.Fatalf("expected upstreamCallCount to be 1, got %d", upstreamCallCount)
	}

	// 2. Immediate second send with same content -> should be deduplicated by gateway
	req2 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", strings.NewReader(msgPayload))
	req2.Header.Set("Content-Type", "application/json")
	rec2 := httptest.NewRecorder()
	p.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusOK {
		t.Fatalf("second duplicate request expected 200, got %d", rec2.Code)
	}
	if rec2.Body.String() != "{}" {
		t.Fatalf("expected response body '{}', got %q", rec2.Body.String())
	}
	if upstreamCallCount != 1 {
		t.Fatalf("expected upstreamCallCount to remain 1 (deduplicated), but got %d", upstreamCallCount)
	}

	// 3. Different content -> should pass through and reach upstream
	diffPayload := `{"cascadeId":"cascade-dup-test","items":[{"text":"Different instruction"}]}`
	req3 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", strings.NewReader(diffPayload))
	req3.Header.Set("Content-Type", "application/json")
	rec3 := httptest.NewRecorder()
	p.ServeHTTP(rec3, req3)

	if rec3.Code != http.StatusOK {
		t.Fatalf("third request expected 200, got %d", rec3.Code)
	}
	if upstreamCallCount != 2 {
		t.Fatalf("expected upstreamCallCount to be 2 for different text, got %d", upstreamCallCount)
	}

	// 4. ClientMessageId header deduplication test
	clientMsgID := "msg-unique-uuid-123"
	req4 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", strings.NewReader(`{"cascadeId":"cascade-dup-test","items":[{"text":"Command with header"}]}`))
	req4.Header.Set("Content-Type", "application/json")
	req4.Header.Set("X-Client-Message-Id", clientMsgID)
	rec4 := httptest.NewRecorder()
	p.ServeHTTP(rec4, req4)

	if rec4.Code != http.StatusOK {
		t.Fatalf("fourth request expected 200, got %d", rec4.Code)
	}
	if upstreamCallCount != 3 {
		t.Fatalf("expected upstreamCallCount to be 3, got %d", upstreamCallCount)
	}

	// 5. Repeat with same X-Client-Message-Id -> must be deduplicated
	req5 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", strings.NewReader(`{"cascadeId":"cascade-dup-test","items":[{"text":"Command with header"}]}`))
	req5.Header.Set("Content-Type", "application/json")
	req5.Header.Set("X-Client-Message-Id", clientMsgID)
	rec5 := httptest.NewRecorder()
	p.ServeHTTP(rec5, req5)

	if rec5.Code != http.StatusOK {
		t.Fatalf("fifth duplicate request expected 200, got %d", rec5.Code)
	}
	if rec5.Body.String() != "{}" {
		t.Fatalf("expected response body '{}', got %q", rec5.Body.String())
	}
	if upstreamCallCount != 3 {
		t.Fatalf("expected upstreamCallCount to remain 3 (deduplicated by clientMsgID), got %d", upstreamCallCount)
	}

	// 6. Strategy isolation test: WHEN_IDLE (2) followed by NEXT_INVOCATION (1) with same text
	// Both must reach upstream because strategies are different
	strategyPayloadIdle := `{"cascadeId":"cascade-dup-test","items":[{"text":"Queue then Send Now"}],"deliveryStrategy":2}`
	reqIdle := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", strings.NewReader(strategyPayloadIdle))
	reqIdle.Header.Set("Content-Type", "application/json")
	recIdle := httptest.NewRecorder()
	p.ServeHTTP(recIdle, reqIdle)

	if recIdle.Code != http.StatusOK {
		t.Fatalf("reqIdle expected 200, got %d", recIdle.Code)
	}
	if upstreamCallCount != 4 {
		t.Fatalf("expected upstreamCallCount to be 4 for WHEN_IDLE, got %d", upstreamCallCount)
	}

	strategyPayloadNow := `{"cascadeId":"cascade-dup-test","items":[{"text":"Queue then Send Now"}],"deliveryStrategy":1}`
	reqNow := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", strings.NewReader(strategyPayloadNow))
	reqNow.Header.Set("Content-Type", "application/json")
	recNow := httptest.NewRecorder()
	p.ServeHTTP(recNow, reqNow)

	if recNow.Code != http.StatusOK {
		t.Fatalf("reqNow expected 200, got %d", recNow.Code)
	}
	if upstreamCallCount != 5 {
		t.Fatalf("expected upstreamCallCount to be 5 for NEXT_INVOCATION (should not be deduplicated against WHEN_IDLE), got %d", upstreamCallCount)
	}
}

func TestDeleteCascadeTrajectoryProxy(t *testing.T) {
	var receivedCascadeID string
	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/DeleteCascadeTrajectory") {
			var body struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			receivedCascadeID = body.CascadeID
			w.Write([]byte("{}"))
			return
		}
		http.NotFound(w, r)
	}))
	defer mockUpstream.Close()

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	insp := inspector.NewInspector(5 * time.Second)
	p := NewProxy(insp)
	p.updateUpstream(inspector.InstanceInfo{
		PID:       1234,
		Port:      port,
		CSRFToken: "test-token",
		IsHealthy: true,
	})

	deleteReq := `{"cascadeId":"cascade-delete-test-id"}`
	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/DeleteCascadeTrajectory", strings.NewReader(deleteReq))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if receivedCascadeID != "cascade-delete-test-id" {
		t.Fatalf("expected upstream to receive cascadeId 'cascade-delete-test-id', got %q", receivedCascadeID)
	}
	if !IsDeletedCascade("cascade-delete-test-id") {
		t.Fatalf("expected 'cascade-delete-test-id' to be marked as deleted tombstone")
	}
}

func TestDeleteCascadeTrajectoryTombstonePreventsReflow(t *testing.T) {
	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/DeleteCascadeTrajectory") {
			w.Write([]byte("{}"))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			// Simulate upstream still returning the deleted session due to delayed purge
			resp := map[string]interface{}{
				"trajectorySummaries": map[string]interface{}{
					"session-to-delete": map[string]interface{}{
						"status":    "CASCADE_RUN_STATUS_DONE",
						"stepCount": 5,
						"summary":   "Deleted conversation",
					},
					"session-alive": map[string]interface{}{
						"status":    "CASCADE_RUN_STATUS_DONE",
						"stepCount": 3,
						"summary":   "Active conversation",
					},
				},
			}
			json.NewEncoder(w).Encode(resp)
			return
		}
		http.NotFound(w, r)
	}))
	defer mockUpstream.Close()

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	insp := inspector.NewInspector(5 * time.Second)
	p := NewProxy(insp)
	p.updateUpstream(inspector.InstanceInfo{
		PID:       1234,
		Port:      port,
		CSRFToken: "test-token",
		IsHealthy: true,
	})

	// 1. Delete session-to-delete
	deleteReq := `{"cascadeId":"session-to-delete"}`
	delReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/DeleteCascadeTrajectory", strings.NewReader(deleteReq))
	delReq.Header.Set("Content-Type", "application/json")
	delRec := httptest.NewRecorder()
	p.ServeHTTP(delRec, delReq)

	if delRec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", delRec.Code, delRec.Body.String())
	}

	// 2. Query GetAllCascadeTrajectories - session-to-delete must be intercepted by tombstone
	listReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader("{}"))
	listReq.Header.Set("Content-Type", "application/json")
	listRec := httptest.NewRecorder()
	p.ServeHTTP(listRec, listReq)

	if listRec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", listRec.Code, listRec.Body.String())
	}

	var listResp struct {
		TrajectorySummaries map[string]interface{} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if _, exists := listResp.TrajectorySummaries["session-to-delete"]; exists {
		t.Fatalf("expected 'session-to-delete' to be filtered out by tombstone, but it was returned!")
	}
	if _, exists := listResp.TrajectorySummaries["session-alive"]; !exists {
		t.Fatalf("expected 'session-alive' to be present in response")
	}
}

func TestSendUserCascadeMessageModelSwitching(t *testing.T) {
	var forwardedPayload map[string]interface{}
	upstreamServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage") {
			json.NewDecoder(r.Body).Decode(&forwardedPayload)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`{}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{}`))
	}))
	defer upstreamServer.Close()

	port := upstreamServer.Listener.Addr().(*net.TCPAddr).Port
	insp := inspector.NewInspector(5 * time.Second)
	p := NewProxy(insp)
	p.updateUpstream(inspector.InstanceInfo{
		PID:       1234,
		Port:      port,
		CSRFToken: "test-token",
		IsHealthy: true,
	})

	// Case 1: Switching via X-Antigravity-Model header
	req1 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{"cascadeId":"cascade-switch-test","items":[{"text":"Run with Claude"}],"cascadeConfig":{"plannerConfig":{"planModel":"MODEL_PLACEHOLDER_M318","modelName":"gemini-3.8-flash-high"}}}`))
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("X-Antigravity-Model", "claude-opus-4-6-thinking")
	rec1 := httptest.NewRecorder()
	p.ServeHTTP(rec1, req1)

	if rec1.Code != http.StatusOK {
		t.Fatalf("Case 1 expected 200, got %d: %s", rec1.Code, rec1.Body.String())
	}

	cfg1, ok := forwardedPayload["cascadeConfig"].(map[string]interface{})
	if !ok {
		t.Fatalf("Case 1 expected cascadeConfig in forwarded payload")
	}
	pCfg1 := cfg1["plannerConfig"].(map[string]interface{})
	if pCfg1["planModel"] != "MODEL_PLACEHOLDER_M26" {
		t.Errorf("Case 1 expected planModel MODEL_PLACEHOLDER_M26, got %v", pCfg1["planModel"])
	}
	if pCfg1["modelName"] != "claude-opus-4-6-thinking" {
		t.Errorf("Case 1 expected modelName claude-opus-4-6-thinking, got %v", pCfg1["modelName"])
	}

	// Case 2: Switching via body field "model"
	forwardedPayload = nil
	req2 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{"cascadeId":"cascade-switch-test","model":"claude","items":[{"text":"Run with Claude again"}],"cascadeConfig":{"plannerConfig":{"planModel":"MODEL_PLACEHOLDER_M318","modelName":"gemini-3.8-flash-high"}}}`))
	req2.Header.Set("Content-Type", "application/json")
	rec2 := httptest.NewRecorder()
	p.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusOK {
		t.Fatalf("Case 2 expected 200, got %d: %s", rec2.Code, rec2.Body.String())
	}

	// Verify "model" was stripped from forwarded payload
	if _, hasModel := forwardedPayload["model"]; hasModel {
		t.Errorf("Case 2 expected 'model' field to be stripped from forwarded payload")
	}

	cfg2, ok := forwardedPayload["cascadeConfig"].(map[string]interface{})
	if !ok {
		t.Fatalf("Case 2 expected cascadeConfig in forwarded payload")
	}
	pCfg2 := cfg2["plannerConfig"].(map[string]interface{})
	if pCfg2["planModel"] != "MODEL_PLACEHOLDER_M26" {
		t.Errorf("Case 2 expected planModel MODEL_PLACEHOLDER_M26, got %v", pCfg2["planModel"])
	}

	// Verify that ParseTrajectoryDetails preserves the switched model (Claude)
	// even when older ExecutorMetadatas contain Gemini
	historicalGeminiResp := &upstreamTrajectoryResp{}
	historicalGeminiResp.Trajectory.CascadeID = "cascade-switch-test"
	historicalGeminiResp.Trajectory.ExecutorMetadatas = []struct {
		CascadeConfig json.RawMessage `json:"cascadeConfig"`
	}{
		{
			CascadeConfig: json.RawMessage(`{"plannerConfig":{"planModel":"MODEL_PLACEHOLDER_M318","modelName":"gemini-3.8-flash-high"}}`),
		},
	}
	details := p.ParseTrajectoryDetails(historicalGeminiResp)
	if details.ActiveModel != "claude-opus-4-6-thinking" {
		t.Errorf("expected ActiveModel to be 'claude-opus-4-6-thinking', got %q", details.ActiveModel)
	}
	if details.ModelDisplayName != "Claude" {
		t.Errorf("expected ModelDisplayName to be 'Claude', got %q", details.ModelDisplayName)
	}

	// Case 3: Mobile client sends top-level "text" instead of "items", expect automatic synthesis of "items"
	forwardedPayload = nil
	req3 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{"cascadeId":"new-cascade-123","text":"Hello from Android","model":"gemini-3.8-flash-high"}`))
	req3.Header.Set("Content-Type", "application/json")
	rec3 := httptest.NewRecorder()
	p.ServeHTTP(rec3, req3)

	if rec3.Code != http.StatusOK {
		t.Fatalf("Case 3 expected 200, got %d: %s", rec3.Code, rec3.Body.String())
	}
	items3, ok := forwardedPayload["items"].([]interface{})
	if !ok || len(items3) == 0 {
		t.Fatalf("Case 3 expected items array to be synthesized in forwarded payload, got: %v", forwardedPayload["items"])
	}
	item0 := items3[0].(map[string]interface{})
	if item0["text"] != "Hello from Android" {
		t.Errorf("Case 3 expected item text 'Hello from Android', got %v", item0["text"])
	}
	cfg3, ok := forwardedPayload["cascadeConfig"].(map[string]interface{})
	if !ok {
		t.Fatalf("Case 3 expected synthesized cascadeConfig in forwarded payload")
	}
	pCfg3 := cfg3["plannerConfig"].(map[string]interface{})
	if pCfg3["planModel"] != "MODEL_PLACEHOLDER_M318" {
		t.Errorf("Case 3 expected planModel MODEL_PLACEHOLDER_M318, got %v", pCfg3["planModel"])
	}
}

func TestGetAllCascadeTrajectoriesErrorStatus(t *testing.T) {
	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			w.Write([]byte(`{
				"trajectorySummaries": {
					"traj-with-error": {
						"summary": "Errored session",
						"status": "CASCADE_RUN_STATUS_IDLE",
						"stepCount": 2,
						"lastModifiedTime": "2026-09-11T15:00:00Z"
					}
				}
			}`))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/LoadTrajectory") {
			w.Write([]byte("{}"))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory") {
			w.Write([]byte(`{
				"status": "CASCADE_RUN_STATUS_IDLE",
				"trajectory": {
					"cascadeId": "traj-with-error",
					"steps": [
						{
							"type": "CORTEX_STEP_TYPE_USER_INPUT",
							"status": "CORTEX_STEP_STATUS_DONE",
							"userInput": {"userResponse": "test"}
						},
						{
							"type": "CORTEX_STEP_TYPE_ERROR_MESSAGE",
							"status": "CORTEX_STEP_STATUS_DONE",
							"errorMessage": {
								"error": {
									"userErrorMessage": "Agent execution terminated due to error.",
									"shortError": "checkpoint validation failed"
								}
							}
						}
					]
				}
			}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer mockUpstream.Close()

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p := NewProxy(inspector.NewInspector(10 * time.Second))
	p.transport = mockUpstream.Client().Transport.(*http.Transport)
	p.updateUpstream(inspector.InstanceInfo{
		PID:       1234,
		Port:      port,
		CSRFToken: "test-token",
		IsHealthy: true,
	})

	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	p.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var resp struct {
		TrajectorySummaries map[string]struct {
			Status       string `json:"status"`
			HasError     bool   `json:"hasError"`
			ErrorMessage string `json:"errorMessage"`
		} `json:"trajectorySummaries"`
	}

	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	sum, ok := resp.TrajectorySummaries["traj-with-error"]
	if !ok {
		t.Fatalf("expected traj-with-error in summaries")
	}
	if !sum.HasError {
		t.Errorf("expected HasError to be true, got false")
	}
	if sum.Status != "CASCADE_RUN_STATUS_ERROR" {
		t.Errorf("expected Status CASCADE_RUN_STATUS_ERROR, got %s", sum.Status)
	}
	if !strings.Contains(sum.ErrorMessage, "checkpoint validation failed") {
		t.Errorf("expected ErrorMessage to contain 'checkpoint validation failed', got %q", sum.ErrorMessage)
	}
}

func TestNormalizeFileTypes(t *testing.T) {
	input := []byte(`{"entries":[{"uri":"file:///home","fileType":"FILE_TYPE_DIRECTORY"},{"uri":"file:///file.txt","fileType":"FILE_TYPE_FILE"},{"uri":"file:///link","fileType":"FILE_TYPE_SYMLINK"},{"uri":"file:///unknown","fileType":"FILE_TYPE_UNSPECIFIED"}]}`)
	expected := `{"entries":[{"uri":"file:///home","fileType":2},{"uri":"file:///file.txt","fileType":1},{"uri":"file:///link","fileType":3},{"uri":"file:///unknown","fileType":0}]}`

	normalized := normalizeFileTypes(input)
	if string(normalized) != expected {
		t.Fatalf("expected normalized json %s, got %s", expected, string(normalized))
	}

	// Verify no allocation / change when no FILE_TYPE_ present
	noEnum := []byte(`{"status":"ok"}`)
	if string(normalizeFileTypes(noEnum)) != string(noEnum) {
		t.Fatalf("expected untouched json")
	}
}

func TestReadDirProxyNormalization(t *testing.T) {
	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/exa.language_server_pb.LanguageServerService/ReadDir" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`{"entries":[{"uri":"file:///home","fileType":"FILE_TYPE_DIRECTORY"}]}`))
			return
		}
		if r.URL.Path == "/exa.language_server_pb.LanguageServerService/StatUri" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`{"fileType":"FILE_TYPE_DIRECTORY","size":"4096"}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer mockUpstream.Close()

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p := NewProxy(inspector.NewInspector(10 * time.Second))
	p.transport = mockUpstream.Client().Transport.(*http.Transport)
	p.updateUpstream(inspector.InstanceInfo{
		PID:       1234,
		Port:      port,
		CSRFToken: "test-token",
		IsHealthy: true,
	})

	// Test 1: ReadDir
	req := httptest.NewRequest(http.MethodPost, "/exa.language_server_pb.LanguageServerService/ReadDir", strings.NewReader(`{"uri":"file:///"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	expectedReadDir := `{"entries":[{"uri":"file:///home","fileType":2}]}`
	if strings.TrimSpace(rec.Body.String()) != expectedReadDir {
		t.Errorf("expected %s, got %s", expectedReadDir, rec.Body.String())
	}

	// Test 2: StatUri
	reqStat := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/StatUri", strings.NewReader(`{"uri":"file:///home"}`))
	reqStat.Header.Set("Content-Type", "application/json")
	recStat := httptest.NewRecorder()
	p.ServeHTTP(recStat, reqStat)

	if recStat.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recStat.Code)
	}
	expectedStat := `{"fileType":2,"size":"4096"}`
	if strings.TrimSpace(recStat.Body.String()) != expectedStat {
		t.Errorf("expected %s, got %s", expectedStat, recStat.Body.String())
	}
}

func TestNormalizeFileTypesGrpcWebFraming(t *testing.T) {
	// Construct data frame: flag 0x00, 4-byte len, JSON payload
	jsonPayload := []byte(`{"entries":[{"uri":"file:///home","fileType":"FILE_TYPE_DIRECTORY"},{"uri":"file:///vol1/1000","fileType":"FILE_TYPE_DIRECTORY"}]}`)
	var frame1 []byte
	frame1 = append(frame1, 0x00)
	var len1 [4]byte
	binary.BigEndian.PutUint32(len1[:], uint32(len(jsonPayload)))
	frame1 = append(frame1, len1[:]...)
	frame1 = append(frame1, jsonPayload...)

	// Construct trailer frame: flag 0x80, 4-byte len, trailer text
	trailerPayload := []byte("grpc-status: 0\r\n")
	var frame2 []byte
	frame2 = append(frame2, 0x80)
	var len2 [4]byte
	binary.BigEndian.PutUint32(len2[:], uint32(len(trailerPayload)))
	frame2 = append(frame2, len2[:]...)
	frame2 = append(frame2, trailerPayload...)

	fullStream := append(frame1, frame2...)

	norm := normalizeFileTypes(fullStream)

	// Validate framing of normalized stream
	if !isGrpcWebFramed(norm) {
		t.Fatalf("expected normalized stream to be valid gRPC-Web framing")
	}

	// Parse first frame
	flag1 := norm[0]
	if flag1 != 0x00 {
		t.Fatalf("expected flag 0x00, got 0x%02x", flag1)
	}
	msgLen1 := int(binary.BigEndian.Uint32(norm[1:5]))
	payload1 := norm[5 : 5+msgLen1]
	expectedPayload1 := `{"entries":[{"uri":"file:///home","fileType":2},{"uri":"file:///vol1/1000","fileType":2}]}`
	if string(payload1) != expectedPayload1 {
		t.Fatalf("expected payload %s, got %s", expectedPayload1, string(payload1))
	}

	// Parse second frame
	trailerOffset := 5 + msgLen1
	flag2 := norm[trailerOffset]
	if flag2 != 0x80 {
		t.Fatalf("expected flag 0x80, got 0x%02x", flag2)
	}
	msgLen2 := int(binary.BigEndian.Uint32(norm[trailerOffset+1 : trailerOffset+5]))
	payload2 := norm[trailerOffset+5 : trailerOffset+5+msgLen2]
	if string(payload2) != "grpc-status: 0\r\n" {
		t.Fatalf("expected trailer 'grpc-status: 0\\r\\n', got %s", string(payload2))
	}
	if trailerOffset+5+msgLen2 != len(norm) {
		t.Fatalf("expected stream to end cleanly at total length %d, got %d", len(norm), trailerOffset+5+msgLen2)
	}
}

func TestHandleCascadeTaskStop_CamelAndSnakeCase(t *testing.T) {
	var canceledStepIndices []int
	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/exa.language_server_pb.LanguageServerService/CancelCascadeSteps" {
			var body struct {
				CascadeID   string `json:"cascadeId"`
				StepIndices []int  `json:"stepIndices"`
			}
			json.NewDecoder(r.Body).Decode(&body)
			canceledStepIndices = append(canceledStepIndices, body.StepIndices...)
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`{}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer mockUpstream.Close()

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p := NewProxy(inspector.NewInspector(10 * time.Second))
	p.mediumClient = mockUpstream.Client()
	p.updateUpstream(inspector.InstanceInfo{
		PID:       1234,
		Port:      port,
		CSRFToken: "test-token",
		IsHealthy: true,
	})

	// Test 1: camelCase payload
	req1 := httptest.NewRequest(http.MethodPost, "/gateway/cascade/task/stop", strings.NewReader(`{"cascadeId":"cas-1","stepIndex":10,"taskId":"task-10"}`))
	req1.Header.Set("Content-Type", "application/json")
	rec1 := httptest.NewRecorder()
	p.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("expected 200 for camelCase, got %d: %s", rec1.Code, rec1.Body.String())
	}

	// Test 2: snake_case payload (from Android client)
	req2 := httptest.NewRequest(http.MethodPost, "/gateway/cascade/task/stop", strings.NewReader(`{"cascade_id":"cas-1","step_index":20,"task_id":"task-20"}`))
	req2.Header.Set("Content-Type", "application/json")
	rec2 := httptest.NewRecorder()
	p.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 for snake_case, got %d: %s", rec2.Code, rec2.Body.String())
	}

	// Test 3: fallback extract stepIndex from taskId
	req3 := httptest.NewRequest(http.MethodPost, "/gateway/cascade/task/stop", strings.NewReader(`{"cascadeId":"cas-1","taskId":"cas-1/task-30"}`))
	req3.Header.Set("Content-Type", "application/json")
	rec3 := httptest.NewRecorder()
	p.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("expected 200 for taskId fallback, got %d: %s", rec3.Code, rec3.Body.String())
	}

	// Verify canceled steps
	if len(canceledStepIndices) != 3 || canceledStepIndices[0] != 10 || canceledStepIndices[1] != 20 || canceledStepIndices[2] != 30 {
		t.Fatalf("unexpected canceled steps: %v", canceledStepIndices)
	}

	// Test 4: missing cascadeId returns 400
	req4 := httptest.NewRequest(http.MethodPost, "/gateway/cascade/task/stop", strings.NewReader(`{"taskId":"task-10"}`))
	req4.Header.Set("Content-Type", "application/json")
	rec4 := httptest.NewRecorder()
	p.ServeHTTP(rec4, req4)
	if rec4.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing cascadeId, got %d", rec4.Code)
	}
}

func TestGetAllCascadeTrajectoriesSummaryOverridesPromptFallback(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	const cid = "cascade-title-priority-test"
	ClearTrajectoryCache(cid)
	t.Cleanup(func() { ClearTrajectoryCache(cid) })

	// 1. Simulate early trajectory parse before AI summary exists: caches prompt truncation as fallback.
	raw := &upstreamTrajectoryResp{
		Status: "CASCADE_RUN_STATUS_RUNNING",
	}
	raw.Trajectory.CascadeID = cid
	raw.Trajectory.Steps = []TrajectoryStep{
		{
			Type: "CORTEX_STEP_TYPE_USER_INPUT",
			UserInput: &TrajectoryUserInput{
				UserResponse: "请先读取并严格遵循全局 Skill `/Users/hal9000/.gemini/config/skills/mgy-growth-ops/SKILL.md`",
			},
		},
	}
	gotEarly := resolveTrajectoryTitle(raw, raw.Trajectory.Steps)
	if !strings.HasPrefix(gotEarly, "请先读取并严格遵循全局 Skill") {
		t.Fatalf("expected prompt fallback title, got %q", gotEarly)
	}

	// 2. Upstream GetAllCascadeTrajectories now returns the real AI summary (annotations.title still empty).
	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"trajectorySummaries": map[string]interface{}{
					cid: map[string]interface{}{
						"status":    "CASCADE_RUN_STATUS_IDLE",
						"stepCount": 12,
						"summary":   "Multigravity X Channel Inspection",
					},
				},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer mockUpstream.Close()

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p := NewProxy(inspector.NewInspector(5 * time.Second))
	p.mediumClient = mockUpstream.Client()
	p.updateUpstream(inspector.InstanceInfo{
		PID:       1234,
		Port:      port,
		CSRFToken: "test-token",
		IsHealthy: true,
	})

	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		TrajectorySummaries map[string]struct {
			Summary     string `json:"summary"`
			Annotations struct {
				Title string `json:"title"`
			} `json:"annotations"`
		} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	entry := resp.TrajectorySummaries[cid]
	if entry.Summary != "Multigravity X Channel Inspection" {
		t.Fatalf("expected upstream summary to override prompt fallback, got summary=%q", entry.Summary)
	}
	if entry.Annotations.Title != "Multigravity X Channel Inspection" {
		t.Fatalf("expected annotations.title to reflect upstream summary, got %q", entry.Annotations.Title)
	}

	// 3. Subsequent trajectory parse without summary/annotations must keep the authoritative title,
	// not downgrade back to the first user prompt.
	gotAfter := resolveTrajectoryTitle(raw, raw.Trajectory.Steps)
	if gotAfter != "Multigravity X Channel Inspection" {
		t.Fatalf("expected resolveTrajectoryTitle to preserve authoritative title, got %q", gotAfter)
	}
}

func TestLookupCascadeTitleUpgradesFallback(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	const cid = "cascade-lookup-upgrade-test"
	ClearTrajectoryCache(cid)
	t.Cleanup(func() { ClearTrajectoryCache(cid) })

	setCachedCascadeTitleFallback(cid, "Prompt fallback...")

	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"trajectorySummaries": map[string]interface{}{
					cid: map[string]interface{}{
						"status":    "CASCADE_RUN_STATUS_IDLE",
						"stepCount": 5,
						"summary":   "Upgraded Upstream Title",
					},
				},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer mockUpstream.Close()

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p := NewProxy(inspector.NewInspector(5 * time.Second))
	p.mediumClient = mockUpstream.Client()

	got := p.lookupCascadeTitle(cid, port, "test-token")
	if got != "Upgraded Upstream Title" {
		t.Fatalf("expected lookupCascadeTitle to upgrade fallback to %q, got %q", "Upgraded Upstream Title", got)
	}
	if auth := getAuthoritativeCachedCascadeTitle(cid); auth != "Upgraded Upstream Title" {
		t.Fatalf("expected authoritative cached title %q, got %q", "Upgraded Upstream Title", auth)
	}
}

func TestDeleteCascadeTrajectoryRetriesBrainDirNotEmpty(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	const cid = "e39e47aa-9794-4862-aab7-c708f5389dfb"
	brainSub := filepath.Join(home, ".gemini", "antigravity", "brain", cid, ".user_uploaded")
	if err := os.MkdirAll(brainSub, 0o755); err != nil {
		t.Fatalf("mkdir brain subdir: %v", err)
	}
	brainDir := filepath.Dir(brainSub)

	attempts := 0
	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/DeleteCascadeTrajectory") {
			attempts++
			if attempts == 1 {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"code":"unknown","message":"Failed to delete trajectory ` + cid + `: unlinkat ` + brainDir + `: directory not empty"}`))
				return
			}
			if _, err := os.Stat(brainDir); !os.IsNotExist(err) {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"code":"unknown","message":"brain dir still exists"}`))
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer mockUpstream.Close()

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p := NewProxy(inspector.NewInspector(5 * time.Second))
	p.updateUpstream(inspector.InstanceInfo{
		PID:       1234,
		Port:      port,
		CSRFToken: "test-token",
		IsHealthy: true,
	})
	t.Cleanup(func() { RemoveDeletedCascadeTombstone(cid) })

	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/DeleteCascadeTrajectory", strings.NewReader(`{"cascadeId":"`+cid+`"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected retry to succeed with 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if attempts != 2 {
		t.Fatalf("expected 2 upstream attempts, got %d", attempts)
	}
	if _, err := os.Stat(brainDir); !os.IsNotExist(err) {
		t.Fatalf("expected brain dir to be removed, stat err=%v", err)
	}
	if !IsDeletedCascade(cid) {
		t.Fatalf("expected cascade %q to remain marked deleted", cid)
	}

	// Unrelated 500 error must NOT remove brain dir or retry.
	const otherCID = "a1b2c3d4-1111-2222-3333-444455556666"
	otherBrainDir := filepath.Join(home, ".gemini", "antigravity", "brain", otherCID)
	if err := os.MkdirAll(otherBrainDir, 0o755); err != nil {
		t.Fatalf("mkdir other brain dir: %v", err)
	}
	otherAttempts := 0
	mockUpstream2 := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/DeleteCascadeTrajectory") {
			otherAttempts++
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"code":"internal","message":"database locked"}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer mockUpstream2.Close()

	p2 := NewProxy(inspector.NewInspector(5 * time.Second))
	p2.updateUpstream(inspector.InstanceInfo{
		PID:       1234,
		Port:      mockUpstream2.Listener.Addr().(*net.TCPAddr).Port,
		CSRFToken: "test-token",
		IsHealthy: true,
	})
	req2 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/DeleteCascadeTrajectory", strings.NewReader(`{"cascadeId":"`+otherCID+`"}`))
	req2.Header.Set("Content-Type", "application/json")
	rec2 := httptest.NewRecorder()
	p2.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 on unrelated error, got %d", rec2.Code)
	}
	if otherAttempts != 1 {
		t.Fatalf("expected 1 attempt on unrelated error, got %d", otherAttempts)
	}
	if _, err := os.Stat(otherBrainDir); err != nil {
		t.Fatalf("expected unrelated brain dir to remain untouched, err=%v", err)
	}
	if IsDeletedCascade(otherCID) {
		t.Fatalf("expected tombstone to be released on unrelated error")
	}
}

func TestGetAllCascadeTrajectoriesFiltersDesktopHalfDeletedZombies(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	agDir := filepath.Join(home, ".gemini", "antigravity")
	convDir := filepath.Join(agDir, "conversations")
	if err := os.MkdirAll(convDir, 0o755); err != nil {
		t.Fatalf("mkdir conversations: %v", err)
	}

	const (
		liveID    = "a8acc4e3-014b-4b20-8e91-be8bfa9d09c1"
		zombieID  = "113d61b4-edc1-4b6c-95ff-b807843f9172"
		draftID   = "22222222-1111-2222-3333-444444444444"
		runningID = "33333333-1111-2222-3333-444444444444"
		recentID  = "44444444-1111-2222-3333-444444444444"
	)

	// Only liveID has a backing .db file on disk.
	if err := os.WriteFile(filepath.Join(convDir, liveID+".db"), []byte("sqlite"), 0o644); err != nil {
		t.Fatalf("write live .db: %v", err)
	}
	// Simulate desktop half-delete residue for zombieID: .db is gone, only brain/.user_uploaded remains.
	if err := os.MkdirAll(filepath.Join(agDir, "brain", zombieID, ".user_uploaded"), 0o755); err != nil {
		t.Fatalf("mkdir zombie brain residue: %v", err)
	}

	oldTime := time.Now().Add(-45 * time.Minute).UTC().Format(time.RFC3339)
	recentTime := time.Now().Add(-2 * time.Second).UTC().Format(time.RFC3339)

	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			resp := map[string]interface{}{
				"trajectorySummaries": map[string]interface{}{
					liveID: map[string]interface{}{
						"summary":          "Live Task",
						"stepCount":        114,
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": oldTime,
					},
					zombieID: map[string]interface{}{
						"summary":          "请先读取并严格遵循全局 Skill ...",
						"stepCount":        205,
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": oldTime,
					},
					draftID: map[string]interface{}{
						"summary":          "",
						"stepCount":        0,
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": recentTime,
					},
					runningID: map[string]interface{}{
						"summary":          "Active Run",
						"stepCount":        5,
						"status":           "CASCADE_RUN_STATUS_RUNNING",
						"lastModifiedTime": oldTime,
					},
					recentID: map[string]interface{}{
						"summary":          "Just Finished",
						"stepCount":        3,
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": recentTime,
					},
				},
			}
			_ = json.NewEncoder(w).Encode(resp)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer mockUpstream.Close()

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p := NewProxy(inspector.NewInspector(5 * time.Second))
	p.mediumClient = mockUpstream.Client()
	p.updateUpstream(inspector.InstanceInfo{
		PID:       1234,
		Port:      port,
		CSRFToken: "test-token",
		IsHealthy: true,
	})

	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var out struct {
		TrajectorySummaries map[string]interface{} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}

	if _, exists := out.TrajectorySummaries[zombieID]; exists {
		t.Fatalf("expected half-deleted zombie %s to be filtered out", zombieID)
	}
	for _, keepID := range []string{liveID, draftID, runningID, recentID} {
		if _, exists := out.TrajectorySummaries[keepID]; !exists {
			t.Fatalf("expected valid session %s to be preserved", keepID)
		}
	}

	// Watcher/summary helper must apply the same zombie filter.
	rawSummaries, _, err := p.FetchRawCascadeSummariesWithMaxAge(0)
	if err != nil {
		t.Fatalf("FetchRawCascadeSummariesWithMaxAge failed: %v", err)
	}
	if _, exists := rawSummaries[zombieID]; exists {
		t.Fatalf("expected zombie %s to be filtered from FetchRawCascadeSummariesWithMaxAge", zombieID)
	}
	if _, exists := rawSummaries[liveID]; !exists {
		t.Fatalf("expected live session %s in FetchRawCascadeSummariesWithMaxAge", liveID)
	}
}

func TestFilterDeletedZombieSummaries_SingleZombieAndForeignStoreSafety(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	agDir := filepath.Join(home, ".gemini", "antigravity")
	convDir := filepath.Join(agDir, "conversations")
	if err := os.MkdirAll(convDir, 0o755); err != nil {
		t.Fatalf("mkdir conversations: %v", err)
	}

	const (
		soloZombieID = "835b3ec2-1dce-41bf-bc75-973d25471f82"
		foreignID    = "99999999-1111-2222-3333-444444444444"
	)
	if err := os.MkdirAll(filepath.Join(agDir, "brain", soloZombieID, ".user_uploaded"), 0o755); err != nil {
		t.Fatalf("mkdir solo zombie residue: %v", err)
	}

	oldTime := time.Now().Add(-2 * time.Hour).UTC().Format(time.RFC3339)

	// 1. Even when 0 live .db files match, a solo zombie with local brain/annotations residue is filtered.
	solo := map[string]map[string]interface{}{
		soloZombieID: {
			"stepCount":        427,
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"lastModifiedTime": oldTime,
		},
	}
	filterDeletedZombieSummaries(solo)
	if len(solo) != 0 {
		t.Fatalf("expected solo zombie with local residue to be filtered, got %v", solo)
	}

	// 2. Foreign store / test IDs with no matching .db and no local residue must NOT be filtered.
	foreign := map[string]map[string]interface{}{
		foreignID: {
			"stepCount":        50,
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"lastModifiedTime": oldTime,
		},
	}
	filterDeletedZombieSummaries(foreign)
	if _, ok := foreign[foreignID]; !ok {
		t.Fatalf("expected foreign-store session %s to be preserved", foreignID)
	}
}
