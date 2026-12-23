package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandleCascadeInteraction_BrowserUploadPermissionOmitsEditedTargetAndClampsScope(t *testing.T) {
	var captured []map[string]interface{}

	p, _ := newMockTLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/HandleCascadeUserInteraction") {
			var body map[string]interface{}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode upstream HandleCascadeUserInteraction: %v", err)
			}
			captured = append(captured, body)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
			return
		}
		http.NotFound(w, r)
	})

	uploadTarget := "browser_upload:https://creator.xiaohongshu.com:slide_01.jpg,slide_02.jpg,slide_03.jpg,slide_04.jpg,slide_05.jpg,slide_06.jpg,slide_07.jpg,slide_08.jpg,slide_09.jpg,slide_10.jpg,slide_11.jpg,slide_12.jpg,2026年闽南师范大学中国近现代史纲要考前押题卷_XeLaTeX.pdf"

	// 1. Standard mobile/web approval echoing interaction.target must NOT send editedTarget.
	body1, _ := json.Marshal(map[string]interface{}{
		"cascadeId":    "c-upload-1",
		"trajectoryId": "t-upload-1",
		"stepIndex":    7,
		"type":         "permission",
		"optionId":     "1",
		"scope":        1,
		"allow":        true,
		"target":       uploadTarget,
		"skipped":      false,
	})
	rec := httptest.NewRecorder()
	p.HandleCascadeInteraction(rec, httptest.NewRequest(http.MethodPost, "/gateway/cascade/interaction", strings.NewReader(string(body1))))
	if rec.Code != http.StatusOK || len(captured) != 1 {
		t.Fatalf("browser_upload approve failed: code=%d body=%s", rec.Code, rec.Body.String())
	}
	inter0 := captured[0]["interaction"].(map[string]interface{})
	perm0, ok := inter0["permission"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected interaction.permission object, got %+v", inter0)
	}
	if perm0["allow"] != true || perm0["scope"] != float64(1) {
		t.Fatalf("unexpected permission payload: %+v", perm0)
	}
	if _, hasEdited := perm0["editedTarget"]; hasEdited {
		t.Fatalf("editedTarget must be omitted for unmodified browser_upload approval, got %+v", perm0)
	}
	if _, hasDeny := perm0["userDenyInstruction"]; hasDeny {
		t.Fatalf("userDenyInstruction should be omitted on allow, got %+v", perm0)
	}

	// 2. Stale client sending scope=2 and even explicit editedTarget for browser_upload must
	// still omit editedTarget and clamp scope to 1 (PERMISSION_SCOPE_ONCE).
	body2, _ := json.Marshal(map[string]interface{}{
		"cascadeId":    "c-upload-2",
		"trajectoryId": "t-upload-2",
		"stepIndex":    8,
		"type":         "permission",
		"optionId":     "2",
		"scope":        2,
		"allow":        true,
		"target":       uploadTarget,
		"editedTarget": "browser_upload:https://creator.xiaohongshu.com:*",
	})
	rec = httptest.NewRecorder()
	p.HandleCascadeInteraction(rec, httptest.NewRequest(http.MethodPost, "/gateway/cascade/interaction", strings.NewReader(string(body2))))
	if rec.Code != http.StatusOK || len(captured) != 2 {
		t.Fatalf("browser_upload stale scope approve failed: code=%d body=%s", rec.Code, rec.Body.String())
	}
	perm1 := captured[1]["interaction"].(map[string]interface{})["permission"].(map[string]interface{})
	if perm1["allow"] != true || perm1["scope"] != float64(1) {
		t.Fatalf("expected browser_upload scope clamped to 1, got %+v", perm1)
	}
	if _, hasEdited := perm1["editedTarget"]; hasEdited {
		t.Fatalf("browser_upload must never emit editedTarget, got %+v", perm1)
	}

	// 3. browser_venue approval omits editedTarget and clamps scope > 2 down to 2 (conversation).
	body3, _ := json.Marshal(map[string]interface{}{
		"cascadeId":    "c-venue-1",
		"trajectoryId": "t-venue-1",
		"stepIndex":    9,
		"type":         "permission",
		"optionId":     "3",
		"scope":        3,
		"allow":        true,
		"target":       "browser_venue:local_chrome",
		"editedTarget": "browser_venue:*",
	})
	rec = httptest.NewRecorder()
	p.HandleCascadeInteraction(rec, httptest.NewRequest(http.MethodPost, "/gateway/cascade/interaction", strings.NewReader(string(body3))))
	if rec.Code != http.StatusOK || len(captured) != 3 {
		t.Fatalf("browser_venue approve failed: code=%d body=%s", rec.Code, rec.Body.String())
	}
	perm2 := captured[2]["interaction"].(map[string]interface{})["permission"].(map[string]interface{})
	if perm2["allow"] != true || perm2["scope"] != float64(2) {
		t.Fatalf("expected browser_venue scope clamped to 2, got %+v", perm2)
	}
	if _, hasEdited := perm2["editedTarget"]; hasEdited {
		t.Fatalf("browser_venue must never emit editedTarget, got %+v", perm2)
	}

	// 4. Filtered/renumbered deny (optionId="2", allow=false, with feedback) forwards deny cleanly.
	body4, _ := json.Marshal(map[string]interface{}{
		"cascadeId":       "c-upload-deny",
		"trajectoryId":    "t-upload-deny",
		"stepIndex":       10,
		"type":            "permission",
		"optionId":        "2",
		"scope":           1,
		"allow":           false,
		"writeInResponse": "先不要上传 PDF 附件",
		"target":          uploadTarget,
	})
	rec = httptest.NewRecorder()
	p.HandleCascadeInteraction(rec, httptest.NewRequest(http.MethodPost, "/gateway/cascade/interaction", strings.NewReader(string(body4))))
	if rec.Code != http.StatusOK || len(captured) != 4 {
		t.Fatalf("browser_upload deny failed: code=%d body=%s", rec.Code, rec.Body.String())
	}
	perm3 := captured[3]["interaction"].(map[string]interface{})["permission"].(map[string]interface{})
	if perm3["allow"] != false || perm3["userDenyInstruction"] != "先不要上传 PDF 附件" {
		t.Fatalf("unexpected deny payload: %+v", perm3)
	}
	if _, hasEdited := perm3["editedTarget"]; hasEdited {
		t.Fatalf("deny payload must not include editedTarget: %+v", perm3)
	}
	if _, hasScope := perm3["scope"]; hasScope {
		t.Fatalf("deny payload should not include allow scope: %+v", perm3)
	}
}

func TestHandleCascadeInteraction_PermissionEditedTargetSemantics(t *testing.T) {
	var captured []map[string]interface{}

	p, _ := newMockTLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/HandleCascadeUserInteraction") {
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			captured = append(captured, body)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
			return
		}
		http.NotFound(w, r)
	})

	// 1. Ordinary permission echoing target (and no editedTarget) -> editedTarget omitted.
	rec := httptest.NewRecorder()
	p.HandleCascadeInteraction(rec, httptest.NewRequest(http.MethodPost, "/gateway/cascade/interaction",
		strings.NewReader(`{"cascadeId":"c1","trajectoryId":"t1","stepIndex":1,"type":"permission","optionId":"1","scope":1,"allow":true,"target":"git status"}`)))
	if rec.Code != http.StatusOK || len(captured) != 1 {
		t.Fatalf("ordinary permission failed: %d", rec.Code)
	}
	perm0 := captured[0]["interaction"].(map[string]interface{})["permission"].(map[string]interface{})
	if _, hasEdited := perm0["editedTarget"]; hasEdited {
		t.Fatalf("ordinary unmodified permission must omit editedTarget, got %+v", perm0)
	}

	// 2. Quick-approve with empty target -> editedTarget omitted (prevents upstream "" mismatch).
	rec = httptest.NewRecorder()
	p.HandleCascadeInteraction(rec, httptest.NewRequest(http.MethodPost, "/gateway/cascade/interaction",
		strings.NewReader(`{"cascadeId":"c2","trajectoryId":"t2","stepIndex":2,"type":"permission","optionId":"1","scope":1,"allow":true,"target":""}`)))
	if rec.Code != http.StatusOK || len(captured) != 2 {
		t.Fatalf("quick-approve permission failed: %d", rec.Code)
	}
	perm1 := captured[1]["interaction"].(map[string]interface{})["permission"].(map[string]interface{})
	if _, hasEdited := perm1["editedTarget"]; hasEdited {
		t.Fatalf("empty target permission must omit editedTarget, got %+v", perm1)
	}

	// 3. Explicit editedTarget identical to target -> omitted.
	rec = httptest.NewRecorder()
	p.HandleCascadeInteraction(rec, httptest.NewRequest(http.MethodPost, "/gateway/cascade/interaction",
		strings.NewReader(`{"cascadeId":"c3","trajectoryId":"t3","stepIndex":3,"type":"permission","optionId":"2","scope":2,"allow":true,"target":"git status","editedTarget":"git status"}`)))
	if rec.Code != http.StatusOK || len(captured) != 3 {
		t.Fatalf("identical editedTarget permission failed: %d", rec.Code)
	}
	perm2 := captured[2]["interaction"].(map[string]interface{})["permission"].(map[string]interface{})
	if _, hasEdited := perm2["editedTarget"]; hasEdited {
		t.Fatalf("identical editedTarget must be omitted, got %+v", perm2)
	}

	// 4. Explicit editedTarget genuinely changed by caller -> forwarded on ordinary permission.
	rec = httptest.NewRecorder()
	p.HandleCascadeInteraction(rec, httptest.NewRequest(http.MethodPost, "/gateway/cascade/interaction",
		strings.NewReader(`{"cascadeId":"c4","trajectoryId":"t4","stepIndex":4,"type":"permission","optionId":"2","scope":2,"allow":true,"target":"/tmp/notes/a.md","editedTarget":"/tmp/notes/*"}`)))
	if rec.Code != http.StatusOK || len(captured) != 4 {
		t.Fatalf("changed editedTarget permission failed: %d", rec.Code)
	}
	perm3 := captured[3]["interaction"].(map[string]interface{})["permission"].(map[string]interface{})
	if perm3["editedTarget"] != "/tmp/notes/*" {
		t.Fatalf("expected explicitly edited target to be forwarded, got %+v", perm3)
	}
}

func TestBuildPendingInteraction_BrowserUploadScopeFilterAndPreview(t *testing.T) {
	uploadTarget := "browser_upload:https://creator.xiaohongshu.com:slide_01.jpg,slide_02.jpg,2026年考前押题卷.pdf"

	// 1. Exact upstream shape from language_server: custom action, browser_upload target,
	// approvalScopeFilter=["PERMISSION_SCOPE_UNSPECIFIED"] (from approvalScopeFilterToProto).
	rawJSON := `{
		"status": "CASCADE_RUN_STATUS_RUNNING",
		"trajectory": {
			"cascadeId": "casc-xhs-upload",
			"trajectoryId": "traj-xhs-upload",
			"steps": [{
				"type": "CORTEX_STEP_TYPE_GENERIC",
				"status": "CORTEX_STEP_STATUS_WAITING",
				"requestedInteraction": {
					"permission": {
						"resource": {
							"action": "custom",
							"target": "` + uploadTarget + `"
						},
						"actionDescription": "uploading 3 files to https://creator.xiaohongshu.com",
						"approvalScopeFilter": ["PERMISSION_SCOPE_UNSPECIFIED"]
					}
				}
			}]
		}
	}`
	var resp upstreamTrajectoryResp
	if err := json.Unmarshal([]byte(rawJSON), &resp); err != nil {
		t.Fatalf("unmarshal trajectory: %v", err)
	}
	pi := buildPendingInteraction(&resp, resp.Trajectory.Steps)
	if pi == nil {
		t.Fatalf("expected PendingInteraction for browser_upload")
	}
	if pi.Type != "permission" || pi.Target != uploadTarget {
		t.Fatalf("unexpected interaction type/target: %+v", pi)
	}
	if len(pi.Options) != 2 {
		t.Fatalf("browser_upload must only offer Allow-Once + No, got %+v", pi.Options)
	}
	if pi.Options[0].ID != "1" || pi.Options[0].Scope != 1 || pi.Options[0].IsDeny {
		t.Fatalf("unexpected option 0: %+v", pi.Options[0])
	}
	if pi.Options[1].ID != "2" || !pi.Options[1].IsDeny {
		t.Fatalf("unexpected option 1: %+v", pi.Options[1])
	}
	// ApprovalPreview must NOT mangle "https://" into "https:/" via path.Clean.
	if pi.ApprovalPreview != nil && strings.Contains(pi.ApprovalPreview.DisplayPath, "https:/creator") {
		t.Fatalf("ApprovalPreview mangled browser_upload URL scheme: %+v", pi.ApprovalPreview)
	}

	// 2. browser_upload even with omitted approvalScopeFilter still restricts to one-time only.
	rawNoFilter := `{
		"status": "CASCADE_RUN_STATUS_RUNNING",
		"trajectory": {
			"cascadeId": "casc-upload-nofilter",
			"trajectoryId": "traj-upload-nofilter",
			"steps": [{
				"type": "CORTEX_STEP_TYPE_GENERIC",
				"status": "CORTEX_STEP_STATUS_WAITING",
				"requestedInteraction": {
					"permission": {
						"resource": {
							"action": "custom",
							"target": "browser_upload:https://example.com:photo.png"
						},
						"actionDescription": "uploading photo.png to https://example.com"
					}
				}
			}]
		}
	}`
	var respNoFilter upstreamTrajectoryResp
	if err := json.Unmarshal([]byte(rawNoFilter), &respNoFilter); err != nil {
		t.Fatal(err)
	}
	piNoFilter := buildPendingInteraction(&respNoFilter, respNoFilter.Trajectory.Steps)
	if piNoFilter == nil || len(piNoFilter.Options) != 2 || piNoFilter.Options[0].Scope != 1 || !piNoFilter.Options[1].IsDeny {
		t.Fatalf("browser_upload without approvalScopeFilter must still restrict to [once, deny], got %+v", piNoFilter)
	}

	// 3. browser_venue with persistent-only filter ["PERMISSION_SCOPE_CONVERSATION"] preserves
	// Allow-Once (1) alongside Conversation (2) + Deny, and blocks project/global scopes.
	rawVenue := `{
		"status": "CASCADE_RUN_STATUS_RUNNING",
		"trajectory": {
			"cascadeId": "casc-venue",
			"trajectoryId": "traj-venue",
			"steps": [{
				"type": "CORTEX_STEP_TYPE_GENERIC",
				"status": "CORTEX_STEP_STATUS_WAITING",
				"requestedInteraction": {
					"permission": {
						"resource": {
							"action": "custom",
							"target": "browser_venue:local_chrome"
						},
						"actionDescription": "Move browser task to local Chrome",
						"approvalScopeFilter": ["PERMISSION_SCOPE_CONVERSATION"]
					}
				}
			}]
		}
	}`
	var respVenue upstreamTrajectoryResp
	if err := json.Unmarshal([]byte(rawVenue), &respVenue); err != nil {
		t.Fatal(err)
	}
	piVenue := buildPendingInteraction(&respVenue, respVenue.Trajectory.Steps)
	if piVenue == nil || len(piVenue.Options) != 3 {
		t.Fatalf("browser_venue expected 3 options [once, conversation, deny], got %+v", piVenue)
	}
	if piVenue.Options[0].Scope != 1 || piVenue.Options[1].Scope != 2 || !piVenue.Options[2].IsDeny {
		t.Fatalf("unexpected browser_venue options: %+v", piVenue.Options)
	}

	// 4. persistSuggestionType="PERSIST_SUGGESTION_TYPE_BLOCKED" blocks always-allow scopes
	// and suppresses directory-scoped write suggestions.
	rawBlocked := `{
		"status": "CASCADE_RUN_STATUS_RUNNING",
		"trajectory": {
			"cascadeId": "casc-persist-blocked",
			"trajectoryId": "traj-persist-blocked",
			"workspaceUris": ["file:///tmp/ws"],
			"steps": [{
				"type": "CORTEX_STEP_TYPE_PERMISSION",
				"status": "CORTEX_STEP_STATUS_WAITING",
				"requestedInteraction": {
					"permission": {
						"resource": {
							"action": "write_file",
							"target": "/tmp/outside/secret.txt"
						},
						"actionDescription": "Write outside file",
						"persistSuggestionType": "PERSIST_SUGGESTION_TYPE_BLOCKED"
					}
				}
			}]
		}
	}`
	var respBlocked upstreamTrajectoryResp
	if err := json.Unmarshal([]byte(rawBlocked), &respBlocked); err != nil {
		t.Fatal(err)
	}
	piBlocked := buildPendingInteraction(&respBlocked, respBlocked.Trajectory.Steps)
	if piBlocked == nil || len(piBlocked.Options) != 2 || piBlocked.Options[0].Scope != 1 || !piBlocked.Options[1].IsDeny {
		t.Fatalf("PERSIST_SUGGESTION_TYPE_BLOCKED must restrict to [once, deny], got %+v", piBlocked)
	}
	if piBlocked.SuggestedDirectoryScope != "" {
		t.Fatalf("PERSIST_SUGGESTION_TYPE_BLOCKED must not suggest directory scope, got %q", piBlocked.SuggestedDirectoryScope)
	}
}
