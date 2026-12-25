package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
)

func TestBuildPendingInteraction_AllRemaining11UpstreamVariantsAndEmptyGuard(t *testing.T) {
	cases := []struct {
		name           string
		reqJSON        string
		toolArgs       string
		wantType       string
		wantTarget     string
		wantMinOptions int
	}{
		{
			name:           "sendCommandInput",
			reqJSON:        `{"sendCommandInput":{}}`,
			toolArgs:       `{"Input":"y\n","CommandId":"cmd-1"}`,
			wantType:       "send_command_input",
			wantTarget:     "y",
			wantMinOptions: 2,
		},
		{
			name:           "openBrowserUrl",
			reqJSON:        `{"openBrowserUrl":{}}`,
			toolArgs:       `{"Url":"https://example.com/login"}`,
			wantType:       "open_browser_url",
			wantTarget:     "https://example.com/login",
			wantMinOptions: 2,
		},
		{
			name:           "browserAction",
			reqJSON:        `{"browserAction":{"confirm":false}}`,
			toolArgs:       `{"Action":"submit_form"}`,
			wantType:       "browser_action",
			wantTarget:     "submit_form",
			wantMinOptions: 2,
		},
		{
			name:           "openBrowserSetup",
			reqJSON:        `{"openBrowserSetup":{}}`,
			wantType:       "open_browser_setup",
			wantMinOptions: 2,
		},
		{
			name:           "confirmBrowserSetup",
			reqJSON:        `{"confirmBrowserSetup":{}}`,
			wantType:       "confirm_browser_setup",
			wantMinOptions: 2,
		},
		{
			name:           "executeBrowserJavascript",
			reqJSON:        `{"executeBrowserJavascript":{}}`,
			toolArgs:       `{"Javascript":"document.title"}`,
			wantType:       "execute_browser_javascript",
			wantTarget:     "document.title",
			wantMinOptions: 2,
		},
		{
			name:           "captureBrowserScreenshot",
			reqJSON:        `{"captureBrowserScreenshot":{}}`,
			toolArgs:       `{"Url":"https://app.example.com"}`,
			wantType:       "capture_browser_screenshot",
			wantTarget:     "https://app.example.com",
			wantMinOptions: 2,
		},
		{
			name:           "clickBrowserPixel",
			reqJSON:        `{"clickBrowserPixel":{}}`,
			toolArgs:       `{"PageId":"page-1"}`,
			wantType:       "click_browser_pixel",
			wantTarget:     "page-1",
			wantMinOptions: 2,
		},
		{
			name:           "readUrlContent",
			reqJSON:        `{"readUrlContent":{}}`,
			toolArgs:       `{"Url":"https://docs.example.com"}`,
			wantType:       "read_url_content",
			wantTarget:     "https://docs.example.com",
			wantMinOptions: 2,
		},
		{
			name:           "runExtensionCode",
			reqJSON:        `{"runExtensionCode":{}}`,
			toolArgs:       `{"Code":"vscode.commands.executeCommand('test')"}`,
			wantType:       "run_extension_code",
			wantTarget:     "vscode.commands.executeCommand('test')",
			wantMinOptions: 2,
		},
		{
			name:           "deployWithTargets",
			reqJSON:        `{"deploy":{"deployTargetOptions":["NETLIFY","CLOUDFLARE"]}}`,
			toolArgs:       `{"ProjectPath":"/repo/app"}`,
			wantType:       "deploy",
			wantTarget:     "/repo/app",
			wantMinOptions: 3,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rawJSON := `{
				"status": "CASCADE_RUN_STATUS_RUNNING",
				"trajectory": {
					"trajectoryId": "traj-` + tc.name + `",
					"cascadeId": "cid-` + tc.name + `",
					"steps": [{
						"type": "CORTEX_STEP_TYPE_GENERIC",
						"status": "CORTEX_STEP_STATUS_WAITING",
						"metadata": {"toolCall": {"id": "tc1", "name": "` + tc.name + `", "argumentsJson": ` + mustJSONQuote(tc.toolArgs) + `}},
						"requestedInteraction": ` + tc.reqJSON + `
					}]
				}
			}`
			var resp upstreamTrajectoryResp
			if err := json.Unmarshal([]byte(rawJSON), &resp); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			pi := buildPendingInteraction(&resp, resp.Trajectory.Steps)
			if pi == nil {
				t.Fatalf("expected non-nil PendingInteraction for %s", tc.name)
			}
			if pi.Type != tc.wantType {
				t.Fatalf("type = %q, want %q", pi.Type, tc.wantType)
			}
			if pi.Title == "" {
				t.Fatalf("expected non-empty title for %s", tc.name)
			}
			if len(pi.Options) < tc.wantMinOptions {
				t.Fatalf("options count = %d, want >= %d (%+v)", len(pi.Options), tc.wantMinOptions, pi.Options)
			}
			if tc.wantTarget != "" && pi.Target != tc.wantTarget {
				t.Fatalf("target = %q, want %q", pi.Target, tc.wantTarget)
			}
		})
	}

	// Empty {} requestedInteraction on the latest waiting step must NOT emit a zero-option
	// shell or mask an earlier valid waiting step.
	rawEmptyMask := `{
		"status": "CASCADE_RUN_STATUS_RUNNING",
		"trajectory": {
			"trajectoryId": "traj-empty-mask",
			"cascadeId": "cid-empty-mask",
			"steps": [
				{
					"type": "CORTEX_STEP_TYPE_RUN_COMMAND",
					"status": "CORTEX_STEP_STATUS_WAITING",
					"requestedInteraction": {"runCommand": {"commandLine": "echo hi"}}
				},
				{
					"type": "CORTEX_STEP_TYPE_GENERIC",
					"status": "CORTEX_STEP_STATUS_WAITING",
					"requestedInteraction": {}
				}
			]
		}
	}`
	var respMask upstreamTrajectoryResp
	if err := json.Unmarshal([]byte(rawEmptyMask), &respMask); err != nil {
		t.Fatalf("unmarshal empty-mask: %v", err)
	}
	pi := buildPendingInteraction(&respMask, respMask.Trajectory.Steps)
	if pi == nil || pi.Type != "run_command" || pi.StepIndex != 0 {
		t.Fatalf("expected fallback to earlier valid step 0 run_command, got %+v", pi)
	}
}

func TestBuildPendingInteraction_StatusGatingBusyAndTerminal(t *testing.T) {
	makeResp := func(status string) upstreamTrajectoryResp {
		var r upstreamTrajectoryResp
		r.Status = status
		r.Trajectory.TrajectoryID = "traj-status"
		r.Trajectory.CascadeID = "cid-status"
		r.Trajectory.Steps = []TrajectoryStep{{
			Type:   "CORTEX_STEP_TYPE_RUN_COMMAND",
			Status: "CORTEX_STEP_STATUS_WAITING",
			RequestedInteraction: &StepRequestedInteraction{
				RunCommand: &struct {
					CommandLine string `json:"commandLine"`
				}{CommandLine: "ls -la"},
			},
		}}
		return r
	}

	for _, active := range []string{
		"CASCADE_RUN_STATUS_RUNNING",
		"CASCADE_RUN_STATUS_WAITING_FOR_USER",
		"CASCADE_RUN_STATUS_BUSY",
		"CASCADE_RUN_STATUS_TASK_RUNNING",
	} {
		r := makeResp(active)
		if pi := buildPendingInteraction(&r, r.Trajectory.Steps); pi == nil {
			t.Errorf("expected PendingInteraction for active status %s, got nil", active)
		}
	}

	for _, terminal := range []string{
		"CASCADE_RUN_STATUS_IDLE",
		"CASCADE_RUN_STATUS_ERROR",
		"CASCADE_RUN_STATUS_CANCELED",
		"CASCADE_RUN_STATUS_CANCELING",
	} {
		r := makeResp(terminal)
		if pi := buildPendingInteraction(&r, r.Trajectory.Steps); pi != nil {
			t.Errorf("expected nil PendingInteraction for non-active status %s, got %+v", terminal, pi)
		}
	}
}

func TestHandleCascadeInteraction_SubmitsAll11NewVariants(t *testing.T) {
	var mu sync.Mutex
	var lastBody map[string]interface{}
	p, _ := newMockTLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/HandleCascadeUserInteraction") {
			var body map[string]interface{}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode: %v", err)
			}
			mu.Lock()
			lastBody = body
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
			return
		}
		http.NotFound(w, r)
	})

	confirmTypes := []struct {
		reqType  string
		jsonKey  string
		allow    bool
		wantBool bool
	}{
		{"send_command_input", "sendCommandInput", true, true},
		{"open_browser_url", "openBrowserUrl", true, true},
		{"browser_action", "browserAction", false, false},
		{"open_browser_setup", "openBrowserSetup", true, true},
		{"confirm_browser_setup", "confirmBrowserSetup", true, true},
		{"execute_browser_javascript", "executeBrowserJavascript", false, false},
		{"capture_browser_screenshot", "captureBrowserScreenshot", true, true},
		{"click_browser_pixel", "clickBrowserPixel", true, true},
		{"read_url_content", "readUrlContent", true, true},
		{"run_extension_code", "runExtensionCode", false, false},
	}

	for _, tc := range confirmTypes {
		body, _ := json.Marshal(map[string]interface{}{
			"cascadeId":    "cid-new-1",
			"trajectoryId": "traj-new-1",
			"stepIndex":    3,
			"type":         tc.reqType,
			"optionId":     map[bool]string{true: "1", false: "2"}[tc.allow],
			"allow":        tc.allow,
		})
		rec := httptest.NewRecorder()
		p.HandleCascadeInteraction(rec, httptest.NewRequest(http.MethodPost, "/gateway/cascade/interaction", strings.NewReader(string(body))))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status=%d body=%s", tc.reqType, rec.Code, rec.Body.String())
		}
		mu.Lock()
		inter := lastBody["interaction"].(map[string]interface{})
		mu.Unlock()
		sub, ok := inter[tc.jsonKey].(map[string]interface{})
		if !ok {
			t.Fatalf("%s: missing interaction.%s in %+v", tc.reqType, tc.jsonKey, inter)
		}
		if sub["confirm"] != tc.wantBool {
			t.Fatalf("%s: confirm=%v, want %v", tc.reqType, sub["confirm"], tc.wantBool)
		}
	}

	// deploy cancel=false with target
	deployBody, _ := json.Marshal(map[string]interface{}{
		"cascadeId":    "cid-deploy",
		"trajectoryId": "traj-deploy",
		"stepIndex":    4,
		"type":         "deploy",
		"optionId":     "1",
		"allow":        true,
		"target":       "my-app",
	})
	rec := httptest.NewRecorder()
	p.HandleCascadeInteraction(rec, httptest.NewRequest(http.MethodPost, "/gateway/cascade/interaction", strings.NewReader(string(deployBody))))
	if rec.Code != http.StatusOK {
		t.Fatalf("deploy: status=%d body=%s", rec.Code, rec.Body.String())
	}
	mu.Lock()
	deployInter := lastBody["interaction"].(map[string]interface{})["deploy"].(map[string]interface{})
	mu.Unlock()
	if deployInter["cancel"] != false || deployInter["subdomain"] != "my-app" {
		t.Fatalf("unexpected deploy payload: %+v", deployInter)
	}
}

func TestSubagentWaitingInteraction_BubblesToParentAndRoutesSubmission(t *testing.T) {
	const (
		parentID   = "cid-parent-bubble-1"
		parentTraj = "traj-parent-bubble-1"
		childID    = "cid-child-browser-1"
		childTraj  = "traj-child-browser-1"
	)
	ClearTrajectoryCache(parentID)
	ClearTrajectoryCache(childID)
	t.Cleanup(func() {
		ClearTrajectoryCache(parentID)
		ClearTrajectoryCache(childID)
	})

	var mu sync.Mutex
	var submitted []map[string]interface{}
	recentBase := time.Now().UTC().Add(-2 * time.Minute)
	parentMod := recentBase.Format(time.RFC3339)
	childMod := recentBase.Add(time.Second).Format(time.RFC3339)

	p, _ := newMockTLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_, _ = w.Write([]byte(`{
				"trajectorySummaries": {
					"` + parentID + `": {
						"summary": "Parent Task",
						"status": "CASCADE_RUN_STATUS_IDLE",
						"stepCount": 3,
						"lastModifiedTime": "` + parentMod + `"
					},
					"` + childID + `": {
						"summary": "Browser Subagent",
						"status": "CASCADE_RUN_STATUS_RUNNING",
						"stepCount": 4,
						"parentConversationId": "` + parentID + `",
						"waitingSteps": [{"stepIndex": 3}],
						"lastModifiedTime": "` + childMod + `"
					}
				}
			}`))
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			var req struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.CascadeID == parentID {
				_, _ = w.Write([]byte(`{
					"status": "CASCADE_RUN_STATUS_IDLE",
					"numTotalSteps": 2,
					"trajectory": {
						"trajectoryId": "` + parentTraj + `",
						"cascadeId": "` + parentID + `",
						"summary": "Parent Task",
						"steps": [
							{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE", "userInput": {"userResponse": "Open site"}},
							{"type": "CORTEX_STEP_TYPE_INVOKE_SUBAGENT", "status": "CORTEX_STEP_STATUS_RUNNING", "invokeSubagent": {
								"subagents": [{"typeName": "browser", "role": "Browser Agent"}],
								"results": [{"conversationId": "` + childID + `"}]
							}}
						]
					}
				}`))
				return
			}
			if req.CascadeID == childID {
				_, _ = w.Write([]byte(`{
					"status": "CASCADE_RUN_STATUS_RUNNING",
					"numTotalSteps": 2,
					"trajectory": {
						"trajectoryId": "` + childTraj + `",
						"cascadeId": "` + childID + `",
						"metadata": {
							"parentConversationId": "` + parentID + `",
							"subagentSpec": {"typeName": "browser", "role": "Browser Agent"}
						},
						"steps": [
							{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE", "userInput": {"userResponse": "Navigate"}},
							{
								"type": "CORTEX_STEP_TYPE_GENERIC",
								"status": "CORTEX_STEP_STATUS_WAITING",
								"requestedInteraction": {
									"permission": {
										"resource": {"action": "custom", "target": "browser_venue:local_chrome"},
										"actionDescription": "Allow browser access",
										"approvalScopeFilter": ["PERMISSION_SCOPE_CONVERSATION"]
									}
								}
							}
						]
					}
				}`))
				return
			}
			http.NotFound(w, r)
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

	// 1. handleCascadeMessages on parent surfaces the child's PendingInteraction.
	rec := httptest.NewRecorder()
	p.handleCascadeMessages(rec, httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId="+parentID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("HandleCascadeMessages failed: %d %s", rec.Code, rec.Body.String())
	}
	var msgResp CascadeMessagesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &msgResp); err != nil {
		t.Fatalf("decode messages response: %v", err)
	}
	if msgResp.PendingInteraction == nil {
		t.Fatalf("expected parent response to bubble child PendingInteraction, got nil")
	}
	if msgResp.PendingInteraction.SourceCascadeID != childID || msgResp.PendingInteraction.TrajectoryID != childTraj || msgResp.PendingInteraction.StepIndex != 1 {
		t.Fatalf("unexpected bubbled PendingInteraction: %+v", msgResp.PendingInteraction)
	}
	if msgResp.Status != "CASCADE_RUN_STATUS_RUNNING" {
		t.Fatalf("expected parent status promoted to RUNNING for legacy clients, got %q", msgResp.Status)
	}

	// 2. FetchTrajectoryDetails on parent also surfaces the bubbled interaction (for Watcher/Live Activity).
	details, err := p.FetchTrajectoryDetails(parentID, 0)
	if err != nil {
		t.Fatalf("FetchTrajectoryDetails: %v", err)
	}
	if details.PendingInteraction == nil || details.PendingInteraction.SourceCascadeID != childID {
		t.Fatalf("expected FetchTrajectoryDetails to carry bubbled interaction, got %+v", details.PendingInteraction)
	}

	// 3. Legacy client submits using parent cascadeId + child trajectoryId (NO sourceCascadeId field)
	// and gateway transparently routes upstream HandleCascadeUserInteraction to childID.
	legacySubmit, _ := json.Marshal(map[string]interface{}{
		"cascadeId":    parentID,
		"trajectoryId": childTraj,
		"stepIndex":    1,
		"type":         "permission",
		"optionId":     "1",
		"scope":        1,
		"allow":        true,
		"target":       "browser_venue:local_chrome",
	})
	recSub := httptest.NewRecorder()
	p.HandleCascadeInteraction(recSub, httptest.NewRequest(http.MethodPost, "/gateway/cascade/interaction", strings.NewReader(string(legacySubmit))))
	if recSub.Code != http.StatusOK {
		t.Fatalf("legacy submit failed: %d %s", recSub.Code, recSub.Body.String())
	}
	mu.Lock()
	if len(submitted) != 1 || submitted[0]["cascadeId"] != childID {
		t.Fatalf("expected upstream HandleCascadeUserInteraction routed to child %q, got %+v", childID, submitted)
	}
	mu.Unlock()

	// 4. Cold-start recovery: wipe route map and submit again -> still resolves childID via waiting descendants.
	bubbledInteractionMu.Lock()
	delete(bubbledInteractionRoutes, bubbledInteractionRouteKey{parentCascadeID: parentID, childTrajectoryID: childTraj})
	bubbledInteractionMu.Unlock()

	recSub2 := httptest.NewRecorder()
	p.HandleCascadeInteraction(recSub2, httptest.NewRequest(http.MethodPost, "/gateway/cascade/interaction", strings.NewReader(string(legacySubmit))))
	if recSub2.Code != http.StatusOK {
		t.Fatalf("cold-start submit failed: %d %s", recSub2.Code, recSub2.Body.String())
	}
	mu.Lock()
	if len(submitted) != 2 || submitted[1]["cascadeId"] != childID {
		t.Fatalf("expected cold-start fallback routed to child %q, got %+v", childID, submitted)
	}
	mu.Unlock()

	// 5. Guest share must never expose a subagent-bubbled ask_question as interactive.
	guestPayload := &StreamUpdatePayload{
		CascadeID: parentID,
		PendingInteraction: &PendingInteraction{
			Type:            "ask_question",
			TrajectoryID:    childTraj,
			SourceCascadeID: childID,
			StepIndex:       5,
			Title:           "Subagent internal question?",
		},
	}
	ApplyGuestShareToStreamPayloadForLang(guestPayload, &auth.GuestShare{
		CascadeID:     parentID,
		Status:        auth.GuestShareStatusActive,
		Mode:          auth.GuestShareModeCollaborate,
		FromStepIndex: 0,
	}, "en")
	if guestPayload.PendingInteraction == nil || guestPayload.PendingInteraction.Type != "host_approval_wait" {
		t.Fatalf("expected subagent-bubbled ask_question redacted to host_approval_wait for guest, got %+v", guestPayload.PendingInteraction)
	}

	// 6. FetchWatcherCascadeSnapshot flags WaitingSubagents[parentID] = true.
	snap, err := p.FetchWatcherCascadeSnapshot(0, time.Now())
	if err != nil {
		t.Fatalf("FetchWatcherCascadeSnapshot: %v", err)
	}
	if !snap.WaitingSubagents[parentID] {
		t.Fatalf("expected WaitingSubagents[%s] = true, got %+v", parentID, snap.WaitingSubagents)
	}
}

func TestStreamFingerprints_DetectSameStepPermissionChanges(t *testing.T) {
	makeRaw := func(target string) *upstreamTrajectoryResp {
		var resp upstreamTrajectoryResp
		resp.Status = "CASCADE_RUN_STATUS_RUNNING"
		resp.Trajectory.CascadeID = "cid-fp"
		resp.Trajectory.TrajectoryID = "traj-fp"
		resp.Trajectory.Steps = []TrajectoryStep{{
			Type:   "CORTEX_STEP_TYPE_GENERIC",
			Status: "CORTEX_STEP_STATUS_WAITING",
			RequestedInteraction: &StepRequestedInteraction{
				Permission: &struct {
					Resource struct {
						Action string `json:"action"`
						Target string `json:"target"`
					} `json:"resource"`
					ActionDescription       string   `json:"actionDescription"`
					ApprovalScopeFilter     []string `json:"approvalScopeFilter,omitempty"`
					PersistSuggestionType   string   `json:"persistSuggestionType,omitempty"`
					SuggestedPersistPattern string   `json:"suggestedPersistPattern,omitempty"`
				}{
					Resource: struct {
						Action string `json:"action"`
						Target string `json:"target"`
					}{Action: "write_file", Target: target},
					ActionDescription: "Write " + target,
				},
			},
		}}
		return &resp
	}

	rawA := makeRaw("/tmp/a.txt")
	rawB := makeRaw("/tmp/b.txt")

	if rawTrajectorySignature(rawA) == rawTrajectorySignature(rawB) {
		t.Fatalf("rawTrajectorySignature failed to distinguish same-step permission targets")
	}
	if hashStepLight(&rawA.Trajectory.Steps[0]) == hashStepLight(&rawB.Trajectory.Steps[0]) {
		t.Fatalf("hashStepLight failed to distinguish same-step permission targets")
	}
	if hashStep(&rawA.Trajectory.Steps[0]) == hashStep(&rawB.Trajectory.Steps[0]) {
		t.Fatalf("hashStep failed to distinguish same-step permission targets")
	}

	fpA := (&StreamUpdatePayload{
		Status: "CASCADE_RUN_STATUS_RUNNING",
		PendingInteraction: &PendingInteraction{
			Type:            "permission",
			TrajectoryID:    "traj-fp",
			StepIndex:       0,
			DefaultOptionID: "1",
			Action:          "write_file",
			Target:          "/tmp/a.txt",
		},
	}).Fingerprint()
	fpB := (&StreamUpdatePayload{
		Status: "CASCADE_RUN_STATUS_RUNNING",
		PendingInteraction: &PendingInteraction{
			Type:            "permission",
			TrajectoryID:    "traj-fp",
			StepIndex:       0,
			DefaultOptionID: "1",
			Action:          "write_file",
			Target:          "/tmp/b.txt",
		},
	}).Fingerprint()
	if fpA == fpB {
		t.Fatalf("StreamUpdatePayload.Fingerprint failed to distinguish same-step permission targets: %q", fpA)
	}
}

func TestParseTrajectoryDetails_NormalizesActiveBusyStatusWhenPendingInteractionPresent(t *testing.T) {
	p := &Proxy{}
	for _, st := range []string{
		"CASCADE_RUN_STATUS_BUSY",
		"CASCADE_RUN_STATUS_WAITING_FOR_USER",
		"CASCADE_RUN_STATUS_TASK_RUNNING",
	} {
		t.Run(st, func(t *testing.T) {
			rawJSON := `{
				"status": "` + st + `",
				"trajectory": {
					"cascadeId": "cid-busy-legacy",
					"trajectoryId": "traj-busy-legacy",
					"steps": [
						{
							"type": "CORTEX_STEP_TYPE_USER_INPUT",
							"status": "CORTEX_STEP_STATUS_DONE",
							"userInput": {"userResponse": "Run deploy check"}
						},
						{
							"type": "CORTEX_STEP_TYPE_RUN_COMMAND",
							"status": "CORTEX_STEP_STATUS_WAITING",
							"requestedInteraction": {"runCommand": {"commandLine": "ls -la"}}
						}
					]
				}
			}`
			var raw upstreamTrajectoryResp
			if err := json.Unmarshal([]byte(rawJSON), &raw); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			details := p.ParseTrajectoryDetails(&raw)
			if details.PendingInteraction == nil {
				t.Fatalf("expected PendingInteraction for %s, got nil", st)
			}
			if details.Status != "CASCADE_RUN_STATUS_RUNNING" {
				t.Fatalf("expected normalized Status CASCADE_RUN_STATUS_RUNNING for legacy client parity, got %q", details.Status)
			}
		})
	}
}

func mustJSONQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
