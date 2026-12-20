package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/i18n"
)

func TestApplyGuestShareToStreamPayload_ClippingAndRedaction(t *testing.T) {
	step0, step1, step2, step3 := 0, 1, 2, 3
	payload := &StreamUpdatePayload{
		CascadeID:        "cas-1",
		Title:            "Private Reimbursement + Travel",
		WorkspaceURI:     "file:///Users/secret/work",
		ActiveModel:      "gemini-4-neon-high",
		ActiveModelName:  "Gemini 4 Neon",
		CascadeConfigRaw: `{"secret":true}`,
		TotalSteps:       4,
		StepsOffset:      0,
		HasMoreSteps:     false,
		Steps: []TrajectoryStep{
			{Type: "CORTEX_STEP_TYPE_USER_INPUT", Content: "private turn 1"},
			{Type: "CORTEX_STEP_TYPE_PLANNER_RESPONSE", Content: "private reply 1"},
			{Type: "CORTEX_STEP_TYPE_USER_INPUT", Content: "shared turn 2"},
			{Type: "CORTEX_STEP_TYPE_PLANNER_RESPONSE", Content: "shared reply 2"},
		},
		Messages: []CascadeMessageItem{
			{ID: "m0", Type: "user", StepIndex: &step0, Text: "private turn 1"},
			{ID: "m1", Type: "agent", StepIndex: &step1, Text: "private reply 1"},
			{ID: "m2", Type: "user", StepIndex: &step2, Text: "shared turn 2"},
			{ID: "m3", Type: "agent", StepIndex: &step3, Text: "shared reply 2"},
		},
		TurnOutline: []TurnOutlineItem{
			{TurnIndex: 1, StartStepIndex: &step0, PromptSummary: "private"},
			{TurnIndex: 2, StartStepIndex: &step2, PromptSummary: "shared"},
		},
		QueuedMessages: []QueuedMessageItem{
			{ID: "q-host", Text: "host private note", ClientMessageID: "host-1"},
			{ID: "q-guest", Text: "guest note", ClientMessageID: "guest-share:sh1:abc"},
		},
		PendingInteraction: &PendingInteraction{
			Type:        "run_command",
			StepIndex:   3,
			Title:       "rm -rf /secret",
			Target:      "/Users/secret/deploy.sh",
			Description: "dangerous host command",
		},
		ContextMeter: &ContextMeterItem{UsedTokens: 12345},
	}

	sh := &auth.GuestShare{
		ShareID:       "sh1",
		CascadeID:     "cas-1",
		FromStepIndex: 2,
		Title:         "共享对话 · 第 2 轮起",
		Mode:          auth.GuestShareModeCollaborate,
		Status:        auth.GuestShareStatusActive,
	}
	ApplyGuestShareToStreamPayload(payload, sh)

	if len(payload.Steps) != 2 || payload.StepsOffset != 2 || payload.HasMoreSteps {
		t.Fatalf("unexpected clipped steps: len=%d offset=%d hasMore=%v", len(payload.Steps), payload.StepsOffset, payload.HasMoreSteps)
	}
	if len(payload.Messages) != 2 || payload.Messages[0].ID != "m2" {
		t.Fatalf("unexpected clipped messages: %+v", payload.Messages)
	}
	if len(payload.TurnOutline) != 1 || payload.TurnOutline[0].TurnIndex != 2 {
		t.Fatalf("unexpected clipped turnOutline: %+v", payload.TurnOutline)
	}
	if len(payload.QueuedMessages) != 1 || payload.QueuedMessages[0].ID != "q-guest" {
		t.Fatalf("expected only guest queued item, got %+v", payload.QueuedMessages)
	}
	if payload.Title != "共享对话 · 第 2 轮起" || payload.WorkspaceURI != "" || payload.ActiveModel != "" || payload.ContextMeter != nil {
		t.Fatalf("expected host metadata scrubbed: title=%q ws=%q model=%q", payload.Title, payload.WorkspaceURI, payload.ActiveModel)
	}
	if payload.PendingInteraction == nil || payload.PendingInteraction.Type != "host_approval_wait" || payload.PendingInteraction.Target != "" {
		t.Fatalf("expected tool approval replaced with opaque host_approval_wait, got %+v", payload.PendingInteraction)
	}
}

func TestProxyGuestShareHandlers_B1B3B5AndRevertDelete(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	p := &Proxy{}
	st := auth.NewGuestShareStore()
	defer st.Close()

	now := time.Date(2026, 12, 19, 14, 0, 0, 0, time.UTC)
	st.SetClock(func() time.Time { return now })
	p.SetGuestShareHostConfig(GuestShareHostConfig{
		Store: st,
		BaseURLForReq: func(*http.Request) string {
			return "https://r-test.tw2.multigravity.app"
		},
	})

	// 1. POST /api/v1/shares creates share with #g= URL
	createBody := `{"cascade_id":"cas-demo-1","from_step_index":4,"from_turn_number":2,"ttl_seconds":3600}`
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/api/v1/shares", bytes.NewBufferString(createBody))
	rec := httptest.NewRecorder()
	p.HandleShares(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/shares expected 201, got %d body=%s", rec.Code, rec.Body.String())
	}
	var created map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	shareID, _ := created["share_id"].(string)
	shareURL, _ := created["share_url"].(string)
	if shareID == "" || !bytes.Contains([]byte(shareURL), []byte("/share#g=")) {
		t.Fatalf("unexpected share create response: %+v", created)
	}

	// 2. B5: ClearGuestManagedQueueItems removes ONLY guest items, preserving host items
	p.EnqueueManagedQueueItem("cas-demo-1", "host-msg-1", "", map[string]interface{}{"items": []interface{}{map[string]interface{}{"text": "host"}}})
	p.EnqueueManagedQueueItem("cas-demo-1", guestQueueClientMsgPrefix+shareID+":abc", "", map[string]interface{}{"items": []interface{}{map[string]interface{}{"text": "guest"}}})
	if got := p.CountGuestManagedQueueItems("cas-demo-1"); got != 1 {
		t.Fatalf("expected 1 guest queued item, got %d", got)
	}
	removed := p.ClearGuestManagedQueueItems("cas-demo-1")
	if removed != 1 || len(p.GetManagedQueuedMessages("cas-demo-1")) != 1 {
		t.Fatalf("expected 1 guest item removed and 1 host item preserved, removed=%d remaining=%d", removed, len(p.GetManagedQueuedMessages("cas-demo-1")))
	}
	ClearManagedQueueStateForCascade("cas-demo-1")

	// 3. B3: Switch to readonly, elevate cascade to Auto, then attempt readonly->collaborate without confirm -> 409!
	patchRO := httptest.NewRequest(http.MethodPatch, "http://127.0.0.1/api/v1/shares/"+shareID, bytes.NewBufferString(`{"mode":"readonly"}`))
	recRO := httptest.NewRecorder()
	p.HandleShareByID(recRO, patchRO)
	if recRO.Code != http.StatusOK {
		t.Fatalf("PATCH readonly failed: %d %s", recRO.Code, recRO.Body.String())
	}

	ObserveUpstreamCascadePermissionPreset("cas-demo-1", "AGENT_PERMISSION_PRESET_SMART_AUTO")
	p.SyncGuestSharePermissionForCascade(patchRO.Context(), "cas-demo-1", "auto")

	patchBack := httptest.NewRequest(http.MethodPatch, "http://127.0.0.1/api/v1/shares/"+shareID, bytes.NewBufferString(`{"mode":"collaborate"}`))
	recBack := httptest.NewRecorder()
	p.HandleShareByID(recBack, patchBack)
	if recBack.Code != http.StatusConflict {
		t.Fatalf("B3 expected 409 elevated_permission_confirmation_required, got %d body=%s", recBack.Code, recBack.Body.String())
	}

	// Confirming elevated permission allows switching back to collaborate
	patchConfirm := httptest.NewRequest(http.MethodPatch, "http://127.0.0.1/api/v1/shares/"+shareID, bytes.NewBufferString(`{"mode":"collaborate","confirm_elevated_permission":true}`))
	recConfirm := httptest.NewRecorder()
	p.HandleShareByID(recConfirm, patchConfirm)
	if recConfirm.Code != http.StatusOK {
		t.Fatalf("PATCH confirm elevated expected 200, got %d body=%s", recConfirm.Code, recConfirm.Body.String())
	}

	// 4. B1: Expire -> POST /renew resets permission_mode safely back to strict
	now = now.Add(65 * time.Minute)
	st.Sweep(now)
	renewReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/api/v1/shares/"+shareID+"/renew", bytes.NewBufferString(`{}`))
	recRenew := httptest.NewRecorder()
	p.HandleShareByID(recRenew, renewReq)
	if recRenew.Code != http.StatusOK {
		t.Fatalf("POST /renew expected 200, got %d body=%s", recRenew.Code, recRenew.Body.String())
	}
	var renewed map[string]any
	_ = json.Unmarshal(recRenew.Body.Bytes(), &renewed)
	if renewed["status"] != auth.GuestShareStatusActive || renewed["permission_mode"] != "strict" || renewed["reset_to_strict"] != true {
		t.Fatalf("B1 renew should activate and reset_to_strict=true, got %+v", renewed)
	}

	// 5. Revert past FromStepIndex auto-revokes share
	p.OnCascadeRevertedForGuestShare("cas-demo-1", 5) // > FromStepIndex(4) -> stays active
	if !st.HasActiveShareForCascade("cas-demo-1") {
		t.Fatalf("revert after FromStepIndex should not revoke share")
	}
	p.OnCascadeRevertedForGuestShare("cas-demo-1", 4) // <= FromStepIndex(4) -> auto-revokes
	if st.HasActiveShareForCascade("cas-demo-1") {
		t.Fatalf("revert at/before FromStepIndex must auto-revoke share")
	}
}

func TestGuestShare_LocalizedErrorsAndApprovalWait20Langs(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	p := &Proxy{activePort: 19999, activeToken: "tok-test"}
	st := auth.NewGuestShareStore()
	defer st.Close()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	st.SetClock(func() time.Time { return now })
	p.SetGuestShareHostConfig(GuestShareHostConfig{Store: st})

	sh, _, _, _, err := st.Create(auth.CreateGuestShareParams{
		CascadeID:     "cas-l10n-1",
		FromStepIndex: 0,
		TTL:           2 * time.Hour,
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if sh.Title != "" {
		t.Fatalf("expected empty default share title, got %q", sh.Title)
	}

	postGuestMsg := func(text, acceptLang string) (int, map[string]any) {
		t.Helper()
		raw, _ := json.Marshal(map[string]string{"text": text})
		req := httptest.NewRequest(http.MethodPost, "/gateway/guest/message", bytes.NewReader(raw))
		req.Header.Set("Accept-Language", acceptLang)
		req = req.WithContext(context.WithValue(req.Context(), auth.GuestShareContextKey, sh))
		rec := httptest.NewRecorder()
		p.HandleGuestMessage(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}

	// 1. guest_queue_full (429) with localized message in ja and ar
	for i := 0; i < auth.GuestShareMaxQueueItems; i++ {
		p.EnqueueManagedQueueItem("cas-l10n-1", guestQueueClientMsgPrefix+sh.ShareID+":"+string(rune('a'+i)), "", map[string]interface{}{})
	}
	code, body := postGuestMsg("hello", "ja-JP")
	if code != http.StatusTooManyRequests || body["error"] != "guest_queue_full" || !strings.Contains(body["message"].(string), "最大 5 件") {
		t.Fatalf("ja guest_queue_full mismatch: code=%d body=%+v", code, body)
	}
	code, body = postGuestMsg("hello", "ar-SA")
	if code != http.StatusTooManyRequests || body["error"] != "guest_queue_full" || !strings.Contains(body["message"].(string), "جدًا") {
		t.Fatalf("ar guest_queue_full mismatch: code=%d body=%+v", code, body)
	}
	p.ClearGuestManagedQueueItems("cas-l10n-1")
	ClearManagedQueueStateForCascade("cas-l10n-1")

	// 2. message_too_long (413) preserves error code + max_chars + localized message
	tooLong := strings.Repeat("a", auth.GuestShareMaxMsgChars+1)
	code, body = postGuestMsg(tooLong, "de-DE")
	if code != http.StatusRequestEntityTooLarge || body["error"] != "message_too_long" || body["max_chars"] != float64(auth.GuestShareMaxMsgChars) || !strings.Contains(body["message"].(string), "4000 Zeichen") {
		t.Fatalf("de message_too_long mismatch: code=%d body=%+v", code, body)
	}

	// 3. share_readonly (403) preserves error code + localized message
	_, _ = st.SetMode(sh.ShareID, auth.GuestShareModeReadOnly)
	code, body = postGuestMsg("hello", "he-IL")
	if code != http.StatusForbidden || body["error"] != "share_readonly" || !strings.Contains(body["message"].(string), "צפייה בלבד") {
		t.Fatalf("he share_readonly mismatch: code=%d body=%+v", code, body)
	}
	_, _ = st.SetMode(sh.ShareID, auth.GuestShareModeCollaborate)

	// 4. rate_limited (429) after hitting per-minute limit
	for i := 0; i < auth.GuestShareRatePerMin; i++ {
		if err := st.CheckAndRecordGuestMessage(sh.ShareID, 5); err != nil {
			t.Fatalf("record %d: %v", i, err)
		}
	}
	code, body = postGuestMsg("hello", "ko-KR")
	if code != http.StatusTooManyRequests || body["error"] != "rate_limited" || !strings.Contains(body["message"].(string), "잠시 후에") {
		t.Fatalf("ko rate_limited mismatch: code=%d body=%+v", code, body)
	}

	// 5. turn_limit_reached (429) preserves max_guest_turns + localized message
	for remaining := auth.GuestShareMaxTurns - auth.GuestShareRatePerMin; remaining > 0; remaining-- {
		now = now.Add(2 * time.Minute)
		if err := st.CheckAndRecordGuestMessage(sh.ShareID, 5); err != nil {
			t.Fatalf("record turn remaining=%d: %v", remaining, err)
		}
	}
	now = now.Add(2 * time.Minute)
	code, body = postGuestMsg("hello", "fr-FR")
	if code != http.StatusTooManyRequests || body["error"] != "turn_limit_reached" || body["max_guest_turns"] != float64(auth.GuestShareMaxTurns) || !strings.Contains(body["message"].(string), "max. 30") {
		t.Fatalf("fr turn_limit_reached mismatch: code=%d body=%+v", code, body)
	}

	// 6. All 20 languages produce non-empty, non-Han (for non-zh) guest messages & host_approval_wait titles
	allLangs := []string{
		i18n.LangZh, i18n.LangZhHant, i18n.LangEn, i18n.LangJa, i18n.LangTr,
		i18n.LangVi, i18n.LangKo, i18n.LangPtBR, i18n.LangRu, i18n.LangEs,
		i18n.LangDe, i18n.LangFr, i18n.LangId, i18n.LangTh, i18n.LangIt,
		i18n.LangPl, i18n.LangAr, i18n.LangUk, i18n.LangHe, i18n.LangMs,
	}
	for _, lang := range allLangs {
		msgs := []string{
			guestQueueFullMessage(lang, 5),
			guestShareReadOnlyMessage(lang),
			guestMessageTooLongMessage(lang, 4000),
			guestRateLimitedMessage(lang),
			guestTurnLimitReachedMessage(lang, 30),
			guestHostApprovalWaitTitle(lang),
			guestElevatedPermissionConfirmMessage(lang),
			guestShareRevokedMessage(lang),
			guestAskQuestionOnlyMessage(lang),
			guestAskQuestionInactiveMessage(lang),
		}
		for _, m := range msgs {
			if strings.TrimSpace(m) == "" {
				t.Errorf("lang=%s produced empty guest message", lang)
			}
			if lang != i18n.LangZh && lang != i18n.LangZhHant && lang != i18n.LangJa && containsHanRune(m) {
				t.Errorf("lang=%s leaked Han rune in %q", lang, m)
			}
			if lang == i18n.LangAr && strings.Contains(m, "اً") {
				t.Errorf("ar tanwin after alef in %q", m)
			}
		}

		payload := &StreamUpdatePayload{
			Title: "Secret Host Title",
			PendingInteraction: &PendingInteraction{
				Type:      "run_command",
				StepIndex: 1,
				Title:     "rm -rf /",
			},
		}
		ApplyGuestShareToStreamPayloadForLang(payload, sh, lang)
		if payload.Title != "" {
			t.Errorf("lang=%s: expected host title scrubbed to empty, got %q", lang, payload.Title)
		}
		if payload.PendingInteraction == nil || payload.PendingInteraction.Type != "host_approval_wait" || payload.PendingInteraction.Title != guestHostApprovalWaitTitle(lang) {
			t.Errorf("lang=%s: unexpected host_approval_wait: %+v", lang, payload.PendingInteraction)
		}
	}
}
