package proxy

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode"

	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/testutil"
)

type recordingScheduledErrorSink struct {
	mu     sync.Mutex
	events []struct {
		cascadeID string
		itemID    string
		kind      string
		code      string
		msg       string
	}
}

func (s *recordingScheduledErrorSink) OnTrajectoryUpdate(_ *TrajectoryDetails) {}

func (s *recordingScheduledErrorSink) OnScheduledPromptError(cascadeID, _, itemID, errorKind, errorCode, errorMessage string, _ int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, struct {
		cascadeID string
		itemID    string
		kind      string
		code      string
		msg       string
	}{cascadeID, itemID, errorKind, errorCode, errorMessage})
}

func (s *recordingScheduledErrorSink) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.events)
}

func newScheduledTestProxy(t *testing.T, upstreamHandler http.HandlerFunc) (*Proxy, *httptest.Server) {
	t.Helper()
	testutil.TempHome(t)
	resetScheduledPromptsStateForTest()
	t.Cleanup(func() {
		resetScheduledPromptsStateForTest()
		setScheduledPromptNow(time.Now)
		setScheduledPromptGraceWindow(20 * time.Minute)
	})

	srv := httptest.NewServer(upstreamHandler)
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("parse server url: %v", err)
	}
	port, _ := strconv.Atoi(u.Port())

	p := &Proxy{
		activePort:   port,
		activeScheme: "http",
		activeToken:  "test-csrf",
		shortClient:  srv.Client(),
		mediumClient: srv.Client(),
		longClient:   srv.Client(),
		streamClient: srv.Client(),
		queueStopCh:  make(chan struct{}),
		schedStopCh:  make(chan struct{}),
	}
	t.Cleanup(func() {
		p.stopScheduledPromptWatcher()
		p.stopManagedQueueWatcher()
	})
	return p, srv
}

func TestScheduledPrompts_CRUDPersistAndAttachmentProtection(t *testing.T) {
	p, _ := newScheduledTestProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	})
	baseNow := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	setScheduledPromptNow(func() time.Time { return baseNow })

	cid := "11111111-2222-3333-4444-555555555551"
	deliverAt := baseNow.Add(2 * time.Hour).UnixMilli()
	attID := "abcdef1234567890"

	// 1. Create scheduled prompt with attachment reference.
	createBody := map[string]interface{}{
		"cascadeId":          cid,
		"deliverAtMs":        deliverAt,
		"triggerKind":        "quota_reset_5h",
		"text":               "Run scripts/test-on-nas.sh after quota reset",
		"model":              "gemini-4-neon-high",
		"mediaAttachmentIds": []string{attID},
	}
	raw, _ := json.Marshal(createBody)
	rec := httptest.NewRecorder()
	p.HandleScheduledPrompts(rec, httptest.NewRequest(http.MethodPost, "/gateway/scheduled-prompts", bytes.NewReader(raw)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", rec.Code, rec.Body.String())
	}
	var createResp struct {
		OK   bool                `json:"ok"`
		Item ScheduledPromptItem `json:"item"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &createResp); err != nil || !createResp.OK || createResp.Item.ID == "" {
		t.Fatalf("unexpected create resp: %s", rec.Body.String())
	}
	itemID := createResp.Item.ID

	// 2. Verify attachment ID is protected from CleanupInbox >24h orphan pruning.
	protected := ActiveScheduledAttachmentIDs()
	if _, ok := protected[attID]; !ok {
		t.Fatalf("expected attachment %s to be protected by ActiveScheduledAttachmentIDs", attID)
	}

	// 3. Reload from disk to confirm durable persistence.
	schedPromptMu.Lock()
	schedPromptLoaded = false
	schedPromptsByCascade = make(map[string][]scheduledPromptEntry)
	schedPromptMu.Unlock()

	items := p.GetScheduledPrompts(cid)
	if len(items) != 1 || items[0].ID != itemID || items[0].TriggerKind != "quota_reset_5h" {
		t.Fatalf("expected persisted item after reload, got %+v", items)
	}

	// 4. Update text and deliverAt.
	newDeliver := baseNow.Add(4 * time.Hour).UnixMilli()
	updRaw, _ := json.Marshal(map[string]interface{}{
		"text":        "Updated scheduled prompt",
		"deliverAtMs": newDeliver,
	})
	recUpd := httptest.NewRecorder()
	p.HandleScheduledPrompts(recUpd, httptest.NewRequest(http.MethodPut, "/gateway/scheduled-prompts/"+itemID, bytes.NewReader(updRaw)))
	if recUpd.Code != http.StatusOK {
		t.Fatalf("update status=%d body=%s", recUpd.Code, recUpd.Body.String())
	}
	itemsAfterUpd := p.GetScheduledPrompts(cid)
	if len(itemsAfterUpd) != 1 || itemsAfterUpd[0].Text != "Updated scheduled prompt" || itemsAfterUpd[0].DeliverAtMs != newDeliver {
		t.Fatalf("unexpected updated item: %+v", itemsAfterUpd)
	}

	// 5. Delete item and verify protection released.
	recDel := httptest.NewRecorder()
	p.HandleScheduledPrompts(recDel, httptest.NewRequest(http.MethodDelete, "/gateway/scheduled-prompts/"+itemID, nil))
	if recDel.Code != http.StatusOK {
		t.Fatalf("delete status=%d body=%s", recDel.Code, recDel.Body.String())
	}
	if got := p.GetScheduledPrompts(cid); len(got) != 0 {
		t.Fatalf("expected empty list after delete, got %+v", got)
	}
	if protAfter := ActiveScheduledAttachmentIDs(); len(protAfter) != 0 {
		t.Fatalf("expected no protected attachment after delete, got %+v", protAfter)
	}
}

func TestScheduledPrompts_MissedGraceWindowSurfacesInErrorsAndBypassesErrorDismissed(t *testing.T) {
	var upstreamSendCalls atomic.Int32
	p, _ := newScheduledTestProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage") {
			upstreamSendCalls.Add(1)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	})
	sink := &recordingScheduledErrorSink{}
	p.SetNotificationSink(sink)

	baseNow := time.Date(2026, 12, 27, 2, 0, 0, 0, time.UTC)
	setScheduledPromptNow(func() time.Time { return baseNow })
	cid := "11111111-2222-3333-4444-555555555552"

	// Schedule for 03:00 (1h later).
	deliverAt := baseNow.Add(1 * time.Hour).UnixMilli()
	raw, _ := json.Marshal(map[string]interface{}{
		"cascadeId":   cid,
		"deliverAtMs": deliverAt,
		"text":        "Overnight run",
	})
	rec := httptest.NewRecorder()
	p.HandleScheduledPrompts(rec, httptest.NewRequest(http.MethodPost, "/gateway/scheduled-prompts", bytes.NewReader(raw)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create failed: %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Item ScheduledPromptItem `json:"item"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &created)

	// Simulate host waking up at 03:35 (35m late > 20m grace window).
	setScheduledPromptNow(func() time.Time { return baseNow.Add(95 * time.Minute) })
	p.tickScheduledPrompts()
	// Second tick must NOT double-notify.
	p.tickScheduledPrompts()

	if upstreamSendCalls.Load() != 0 {
		t.Fatalf("expected overdue (>20m) scheduled prompt NOT to auto-send, got %d calls", upstreamSendCalls.Load())
	}
	if sink.count() != 1 {
		t.Fatalf("expected exactly 1 deduplicated missed alert, got %d", sink.count())
	}

	items := p.GetScheduledPrompts(cid)
	if len(items) != 1 || items[0].Status != ScheduledStatusMissed || items[0].ErrorCode != ScheduledErrCodeMissed {
		t.Fatalf("expected missed status, got %+v", items)
	}

	// Verify canonical summary places conversation in Errors tab EVEN WHEN old errorDismissed=true!
	sumMap := map[string]interface{}{
		"status":         "CASCADE_RUN_STATUS_IDLE",
		"errorDismissed": true,
		"stepCount":      12,
	}
	p.ApplyScheduledSummaryFields(cid, sumMap, "zh")
	cs := ComputeCanonicalSummaryState(sumMap, 0, getScheduledPromptNow())
	if cs.ResolvedStatus != ResolvedStatusError || cs.TriageBucket != TriageBucketError {
		t.Fatalf("expected missed schedule to surface in Errors tab even with errorDismissed=true, got %+v", cs)
	}
	if sumMap["scheduledErrorCount"] != 1 || sumMap["scheduledErrorKind"] != ScheduledStatusMissed {
		t.Fatalf("unexpected scheduled summary fields: %+v", sumMap)
	}

	// Rescheduling back to a future time clears Error state immediately.
	futureMs := getScheduledPromptNow().Add(30 * time.Minute).UnixMilli()
	updRaw, _ := json.Marshal(map[string]interface{}{"deliverAtMs": futureMs})
	recUpd := httptest.NewRecorder()
	p.HandleScheduledPrompts(recUpd, httptest.NewRequest(http.MethodPut, "/gateway/scheduled-prompts/"+created.Item.ID, bytes.NewReader(updRaw)))
	if recUpd.Code != http.StatusOK {
		t.Fatalf("reschedule failed: %d %s", recUpd.Code, recUpd.Body.String())
	}
	p.ApplyScheduledSummaryFields(cid, sumMap, "zh")
	csAfter := ComputeCanonicalSummaryState(sumMap, 0, getScheduledPromptNow())
	if csAfter.ResolvedStatus == ResolvedStatusError || csAfter.TriageBucket == TriageBucketError {
		t.Fatalf("expected Errors status to clear after reschedule, got %+v", csAfter)
	}
}

func TestScheduledPrompts_AutoDispatchWithinGraceWindowAnd404Cleanup(t *testing.T) {
	var sendCount atomic.Int32
	var sendStatus atomic.Int32
	sendStatus.Store(http.StatusOK)

	p, _ := newScheduledTestProxy(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"trajectory":{"cascadeId":"11111111-2222-3333-4444-555555555553","status":"CASCADE_RUN_STATUS_IDLE","steps":[]}}`))
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			sendCount.Add(1)
			code := int(sendStatus.Load())
			w.WriteHeader(code)
			if code == http.StatusNotFound {
				_, _ = w.Write([]byte(`{"code":"not_found","message":"cascade not found"}`))
			} else {
				_, _ = w.Write([]byte(`{}`))
			}
		default:
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		}
	})

	baseNow := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	setScheduledPromptNow(func() time.Time { return baseNow })
	cid := "11111111-2222-3333-4444-555555555553"

	// 1. Auto-dispatch within 20m grace window (5m past deliverAt).
	deliverAt := baseNow.Add(2 * time.Minute).UnixMilli()
	raw, _ := json.Marshal(map[string]interface{}{
		"cascadeId":   cid,
		"deliverAtMs": deliverAt,
		"text":        "Fire within grace window",
	})
	rec := httptest.NewRecorder()
	p.HandleScheduledPrompts(rec, httptest.NewRequest(http.MethodPost, "/gateway/scheduled-prompts", bytes.NewReader(raw)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create failed: %d", rec.Code)
	}

	setScheduledPromptNow(func() time.Time { return baseNow.Add(7 * time.Minute) })
	p.tickScheduledPrompts()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && len(p.GetScheduledPrompts(cid)) > 0 {
		time.Sleep(25 * time.Millisecond)
	}
	if sendCount.Load() != 1 || len(p.GetScheduledPrompts(cid)) != 0 {
		t.Fatalf("expected 1 dispatch and empty queue, sendCount=%d remaining=%d", sendCount.Load(), len(p.GetScheduledPrompts(cid)))
	}

	// 2. 404 on Send Now cleans up orphan entry without polluting Errors.
	sendStatus.Store(http.StatusNotFound)
	deliverAt2 := getScheduledPromptNow().Add(5 * time.Minute).UnixMilli()
	raw2, _ := json.Marshal(map[string]interface{}{
		"cascadeId":   cid,
		"deliverAtMs": deliverAt2,
		"text":        "Deleted cascade prompt",
	})
	rec2 := httptest.NewRecorder()
	p.HandleScheduledPrompts(rec2, httptest.NewRequest(http.MethodPost, "/gateway/scheduled-prompts", bytes.NewReader(raw2)))
	var created2 struct {
		Item ScheduledPromptItem `json:"item"`
	}
	_ = json.Unmarshal(rec2.Body.Bytes(), &created2)

	recNow := httptest.NewRecorder()
	p.HandleScheduledPrompts(recNow, httptest.NewRequest(http.MethodPost, "/gateway/scheduled-prompts/"+created2.Item.ID+"/send-now", nil))
	if recNow.Code != http.StatusNotFound {
		t.Fatalf("expected 404 from send-now on deleted cascade, got %d", recNow.Code)
	}
	if got := p.GetScheduledPrompts(cid); len(got) != 0 {
		t.Fatalf("expected orphan 404 entry cleaned up, got %+v", got)
	}
}

func TestScheduledPrompts_RateLimitBoundedRetriesThenFailed(t *testing.T) {
	p, _ := newScheduledTestProxy(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"trajectory":{"cascadeId":"11111111-2222-3333-4444-555555555554","status":"CASCADE_RUN_STATUS_IDLE","steps":[]}}`))
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"code":"resource_exhausted","message":"5-hour rolling usage limit exceeded"}`))
		default:
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		}
	})
	sink := &recordingScheduledErrorSink{}
	p.SetNotificationSink(sink)

	baseNow := time.Date(2026, 12, 27, 14, 0, 0, 0, time.UTC)
	setScheduledPromptNow(func() time.Time { return baseNow })
	cid := "11111111-2222-3333-4444-555555555554"

	deliverAt := baseNow.Add(1 * time.Minute).UnixMilli()
	raw, _ := json.Marshal(map[string]interface{}{
		"cascadeId":   cid,
		"deliverAtMs": deliverAt,
		"text":        "Quota test",
	})
	rec := httptest.NewRecorder()
	p.HandleScheduledPrompts(rec, httptest.NewRequest(http.MethodPost, "/gateway/scheduled-prompts", bytes.NewReader(raw)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create failed: %d", rec.Code)
	}

	// Trigger 3 consecutive rate-limit retries advancing virtual clock past each backoff.
	for attempt := 0; attempt < 3; attempt++ {
		at := baseNow.Add(time.Duration(2+attempt*6) * time.Minute)
		setScheduledPromptNow(func() time.Time { return at })
		p.tickScheduledPrompts()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			schedPromptMu.RLock()
			busy := len(schedDispatchingIDs) > 0
			schedPromptMu.RUnlock()
			if !busy {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
	}

	items := p.GetScheduledPrompts(cid)
	if len(items) != 1 || items[0].Status != ScheduledStatusFailed || items[0].ErrorCode != ErrCodeUpstreamFiveHourLimit {
		t.Fatalf("expected failed with upstream_five_hour_limit after 3 retries, got %+v", items)
	}
	if sink.count() != 1 {
		t.Fatalf("expected 1 error notification after exhausting retries, got %d", sink.count())
	}
}

func TestScheduledPrompts_FormatScheduledErrorSummaryAll20Locales(t *testing.T) {
	deliverAtMs := time.Date(2026, 12, 27, 14, 1, 0, 0, time.Local).UnixMilli()
	cases := []struct {
		name      string
		status    string
		errorCode string
		lastError string
		wantSub   string
	}{
		{"missed_busy", ScheduledStatusMissed, ScheduledErrCodeConversationBusy, "", "14:01"},
		{"missed", ScheduledStatusMissed, ScheduledErrCodeMissed, "", "14:01"},
		{"five_hour_limit", ScheduledStatusFailed, ErrCodeUpstreamFiveHourLimit, "", ""},
		{"auth_expired", ScheduledStatusFailed, ErrCodeUpstreamAuthExpired, "", ""},
		{"context_overflow", ScheduledStatusFailed, ErrCodeUpstreamContextOverflow, "", ""},
		{"upstream_unavailable", ScheduledStatusFailed, ErrCodeUpstreamUnavailable, "", ""},
		{"failed_detail", ScheduledStatusFailed, ErrCodeInvalidAttachments, "attachment missing", "attachment missing"},
		{"failed_generic", ScheduledStatusFailed, "", "", ""},
	}

	cjkAllowed := map[string]bool{i18n.LangZh: true, i18n.LangZhHant: true, i18n.LangJa: true}
	hasHan := func(s string) bool {
		for _, r := range s {
			if unicode.Is(unicode.Han, r) {
				return true
			}
		}
		return false
	}

	enByCase := make(map[string]string, len(cases))
	for _, tc := range cases {
		enByCase[tc.name] = FormatScheduledErrorSummary(i18n.LangEn, tc.status, tc.errorCode, tc.lastError, deliverAtMs)
	}

	locales := i18n.AllLocales()
	if len(locales) != 20 {
		t.Fatalf("expected 20 locales, got %d", len(locales))
	}
	for _, loc := range locales {
		for _, tc := range cases {
			got := FormatScheduledErrorSummary(loc, tc.status, tc.errorCode, tc.lastError, deliverAtMs)
			if strings.TrimSpace(got) == "" || strings.Contains(got, "proxy.scheduled.error.") {
				t.Fatalf("loc=%s case=%s returned unresolved/empty string: %q", loc, tc.name, got)
			}
			if strings.Contains(got, "{clock}") || strings.Contains(got, "{detail}") {
				t.Fatalf("loc=%s case=%s left unexpanded placeholder: %q", loc, tc.name, got)
			}
			if tc.wantSub != "" && !strings.Contains(got, tc.wantSub) {
				t.Fatalf("loc=%s case=%s = %q, want substring %q", loc, tc.name, got, tc.wantSub)
			}
			if loc != i18n.LangEn && got == enByCase[tc.name] {
				t.Fatalf("loc=%s case=%s fell back to English: %q", loc, tc.name, got)
			}
			if !cjkAllowed[loc] && hasHan(got) {
				t.Fatalf("loc=%s case=%s leaked Han character: %q", loc, tc.name, got)
			}
			if loc == i18n.LangHe && (strings.Contains(got, "«") || strings.Contains(got, "»")) {
				t.Fatalf("he case=%s leaked French guillemet: %q", tc.name, got)
			}
		}
	}

	// Verify GET /gateway/scheduled-prompts dynamically localizes errors per request language
	// without double-prefixing raw custom errors when entry was originally created in another language.
	p, _ := newScheduledTestProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	})
	baseNow := time.Date(2026, 12, 27, 10, 0, 0, 0, time.Local)
	setScheduledPromptNow(func() time.Time { return baseNow })
	cid := "11111111-2222-3333-4444-555555555559"

	createRaw, _ := json.Marshal(map[string]interface{}{
		"cascadeId":   cid,
		"deliverAtMs": baseNow.Add(1 * time.Hour).UnixMilli(),
		"text":        "Multi-device locale check",
	})
	reqCreate := httptest.NewRequest(http.MethodPost, "/gateway/scheduled-prompts", bytes.NewReader(createRaw))
	reqCreate.Header.Set("X-Mgy-Lang", "zh")
	recCreate := httptest.NewRecorder()
	p.HandleScheduledPrompts(recCreate, reqCreate)
	if recCreate.Code != http.StatusCreated {
		t.Fatalf("create failed: %d %s", recCreate.Code, recCreate.Body.String())
	}
	var created struct {
		Item ScheduledPromptItem `json:"item"`
	}
	_ = json.Unmarshal(recCreate.Body.Bytes(), &created)

	p.failScheduledEntry(cid, created.Item.ID, ErrCodeInvalidAttachments, "missing report.pdf")

	for _, check := range []struct {
		lang     string
		wantSub  string
		forbidZh bool
	}{
		{"de", "Geplanter Versand fehlgeschlagen: missing report.pdf", true},
		{"fr", "Échec de l'envoi programmé : missing report.pdf", true},
		{"zh", "定时发送失败：missing report.pdf", false},
	} {
		reqList := httptest.NewRequest(http.MethodGet, "/gateway/scheduled-prompts?cascadeId="+cid, nil)
		reqList.Header.Set("X-Mgy-Lang", check.lang)
		recList := httptest.NewRecorder()
		p.HandleScheduledPrompts(recList, reqList)
		if recList.Code != http.StatusOK {
			t.Fatalf("list(%s) status=%d", check.lang, recList.Code)
		}
		var listResp ScheduledPromptsResponse
		if err := json.Unmarshal(recList.Body.Bytes(), &listResp); err != nil || len(listResp.Items) != 1 {
			t.Fatalf("list(%s) unexpected resp: %s", check.lang, recList.Body.String())
		}
		gotErr := listResp.Items[0].LastError
		if gotErr != check.wantSub {
			t.Fatalf("list(%s) lastError = %q, want %q", check.lang, gotErr, check.wantSub)
		}
		if check.forbidZh && hasHan(gotErr) {
			t.Fatalf("list(%s) leaked Chinese prefix into localized error: %q", check.lang, gotErr)
		}
	}
}

func TestScheduledPrompts_NewChatMaterializeValidationRetentionAnd404Recreate(t *testing.T) {
	var startCalls atomic.Int32
	var lastStartPayload map[string]interface{}
	var sendCalls atomic.Int32
	var lastSendCascadeID string
	var failFirstSend404 atomic.Bool
	var mu sync.Mutex

	generatedIDs := []string{
		"aaaaaaaa-1111-2222-3333-444444444401",
		"aaaaaaaa-1111-2222-3333-444444444402",
		"aaaaaaaa-1111-2222-3333-444444444403",
	}

	p, _ := newScheduledTestProxy(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/StartCascade"):
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			idx := int(startCalls.Add(1)) - 1
			mu.Lock()
			lastStartPayload = body
			mu.Unlock()
			cid := generatedIDs[idx%len(generatedIDs)]
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"cascadeId":"` + cid + `"}`))
		case strings.HasSuffix(r.URL.Path, "/UpdateConversationAnnotations"):
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"trajectory":{"steps":[]}}`))
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			cid, _ := body["cascadeId"].(string)
			n := sendCalls.Add(1)
			mu.Lock()
			lastSendCascadeID = cid
			mu.Unlock()
			if n == 1 && failFirstSend404.Load() {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"code":"not_found","message":"cascade not found"}`))
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		default:
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		}
	})
	baseNow := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	setScheduledPromptNow(func() time.Time { return baseNow })

	// 1. Validation BEFORE StartCascade: bad deliverAtMs must NOT call StartCascade.
	badTimeRaw, _ := json.Marshal(map[string]interface{}{
		"createNew":   true,
		"projectId":   "outside-of-project",
		"deliverAtMs": baseNow.Add(5 * time.Second).UnixMilli(),
		"text":        "Too soon",
	})
	recBadTime := httptest.NewRecorder()
	p.HandleScheduledPrompts(recBadTime, httptest.NewRequest(http.MethodPost, "/gateway/scheduled-prompts", bytes.NewReader(badTimeRaw)))
	if recBadTime.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on bad deliverAtMs, got %d %s", recBadTime.Code, recBadTime.Body.String())
	}
	if startCalls.Load() != 0 {
		t.Fatalf("expected 0 StartCascade calls on validation error, got %d", startCalls.Load())
	}

	// 2. Empty prompt + no attachments must NOT call StartCascade.
	emptyRaw, _ := json.Marshal(map[string]interface{}{
		"createNew":   true,
		"projectId":   "outside-of-project",
		"deliverAtMs": baseNow.Add(1 * time.Hour).UnixMilli(),
		"text":        "   ",
	})
	recEmpty := httptest.NewRecorder()
	p.HandleScheduledPrompts(recEmpty, httptest.NewRequest(http.MethodPost, "/gateway/scheduled-prompts", bytes.NewReader(emptyRaw)))
	if recEmpty.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on empty prompt, got %d %s", recEmpty.Code, recEmpty.Body.String())
	}
	if startCalls.Load() != 0 {
		t.Fatalf("expected 0 StartCascade calls on empty prompt, got %d", startCalls.Load())
	}

	// 3. Create scheduled prompt for a new project-scoped chat with a real staged inbox image attachment.
	attID := "fedcba9876543210"
	inbox, err := AttachmentInboxDir()
	if err != nil {
		t.Fatalf("AttachmentInboxDir: %v", err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.RGBA{R: 20, G: 40, B: 60, A: 255})
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatalf("png encode: %v", err)
	}
	subDir := filepath.Join(inbox, "2026-12")
	if err := os.MkdirAll(subDir, 0o700); err != nil {
		t.Fatalf("mkdir inbox subdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(subDir, attID+"-photo.png"), pngBuf.Bytes(), 0o600); err != nil {
		t.Fatalf("write staged png: %v", err)
	}

	projRaw, _ := json.Marshal(map[string]interface{}{
		"createNew":          true,
		"projectId":          "proj-demo-123",
		"deliverAtMs":        baseNow.Add(2 * time.Hour).UnixMilli(),
		"triggerKind":        "quota_reset_5h",
		"text":               "Kick off nightly audit after quota reset",
		"model":              "gemini-4-neon-high",
		"mediaAttachmentIds": []string{attID},
	})
	recProj := httptest.NewRecorder()
	p.HandleScheduledPrompts(recProj, httptest.NewRequest(http.MethodPost, "/gateway/scheduled-prompts", bytes.NewReader(projRaw)))
	if recProj.Code != http.StatusCreated {
		t.Fatalf("create new project scheduled prompt failed: %d %s", recProj.Code, recProj.Body.String())
	}
	var projResp struct {
		OK        bool                `json:"ok"`
		CascadeID string              `json:"cascadeId"`
		Item      ScheduledPromptItem `json:"item"`
	}
	if err := json.Unmarshal(recProj.Body.Bytes(), &projResp); err != nil || !projResp.OK {
		t.Fatalf("unexpected resp: %s", recProj.Body.String())
	}
	shellCID := generatedIDs[0]
	if projResp.CascadeID != shellCID || projResp.Item.CascadeID != shellCID {
		t.Fatalf("expected cascadeId=%s, got resp=%+v", shellCID, projResp)
	}
	if startCalls.Load() != 1 {
		t.Fatalf("expected 1 StartCascade call, got %d", startCalls.Load())
	}
	mu.Lock()
	envCfg, _ := lastStartPayload["projectEnvConfig"].(map[string]interface{})
	mu.Unlock()
	if envCfg == nil || envCfg["projectId"] != "proj-demo-123" {
		t.Fatalf("expected StartCascade projectEnvConfig.projectId=proj-demo-123, got %#v", lastStartPayload)
	}
	if !p.HasScheduledPrompts(shellCID) {
		t.Fatalf("expected HasScheduledPrompts(%s)=true", shellCID)
	}

	// 4. Verify 0-step summary gets fallback title and scheduledCount stamped.
	zeroStepSum := map[string]interface{}{
		"stepCount":        0,
		"status":           "CASCADE_RUN_STATUS_IDLE",
		"lastModifiedTime": baseNow.Add(-2 * time.Hour).Format(time.RFC3339),
	}
	p.ApplyScheduledSummaryFields(shellCID, zeroStepSum, "en")
	if zeroStepSum["scheduledCount"] != 1 {
		t.Fatalf("expected scheduledCount=1, got %#v", zeroStepSum["scheduledCount"])
	}
	if gotTitle, _ := zeroStepSum["summary"].(string); !strings.Contains(gotTitle, "Kick off nightly audit") {
		t.Fatalf("expected fallback summary title from prompt text, got %q", gotTitle)
	}

	// 5. Simulate upstream restart dropping 0-step cascade (first SendUserCascadeMessage -> 404).
	// Also add a second scheduled prompt on shellCID to verify sibling re-keying!
	secondRaw, _ := json.Marshal(map[string]interface{}{
		"cascadeId":   shellCID,
		"deliverAtMs": baseNow.Add(3 * time.Hour).UnixMilli(),
		"text":        "Follow-up scheduled step",
	})
	recSecond := httptest.NewRecorder()
	p.HandleScheduledPrompts(recSecond, httptest.NewRequest(http.MethodPost, "/gateway/scheduled-prompts", bytes.NewReader(secondRaw)))
	if recSecond.Code != http.StatusCreated {
		t.Fatalf("add second scheduled prompt failed: %d %s", recSecond.Code, recSecond.Body.String())
	}

	failFirstSend404.Store(true)
	// Trigger manual Send Now on the first (new-chat) item.
	recNow := httptest.NewRecorder()
	p.HandleScheduledPrompts(recNow, httptest.NewRequest(http.MethodPost, "/gateway/scheduled-prompts/"+projResp.Item.ID+"/send-now", nil))
	if recNow.Code != http.StatusOK {
		t.Fatalf("send-now after 404 recreate failed: %d %s", recNow.Code, recNow.Body.String())
	}
	var nowResp struct {
		OK        bool   `json:"ok"`
		CascadeID string `json:"cascadeId"`
	}
	_ = json.Unmarshal(recNow.Body.Bytes(), &nowResp)
	recreatedCID := generatedIDs[1]
	if nowResp.CascadeID != recreatedCID {
		t.Fatalf("expected recreated cascadeId=%s, got %+v", recreatedCID, nowResp)
	}
	if startCalls.Load() != 2 {
		t.Fatalf("expected 2 total StartCascade calls (initial + 1 recreate), got %d", startCalls.Load())
	}
	mu.Lock()
	gotSendCID := lastSendCascadeID
	mu.Unlock()
	if gotSendCID != recreatedCID {
		t.Fatalf("expected retry SendUserCascadeMessage to recreatedCID=%s, got %s", recreatedCID, gotSendCID)
	}
	// Sibling scheduled prompt must have migrated to recreatedCID!
	if gotOld := p.GetScheduledPrompts(shellCID); len(gotOld) != 0 {
		t.Fatalf("expected 0 scheduled prompts left on dead shellCID, got %+v", gotOld)
	}
	if gotNew := p.GetScheduledPrompts(recreatedCID); len(gotNew) != 1 || gotNew[0].Text != "Follow-up scheduled step" {
		t.Fatalf("expected sibling scheduled prompt re-keyed to %s, got %+v", recreatedCID, gotNew)
	}

	// 6. Standalone outside-of-project new chat without projectId (createNew: true only).
	soloRaw, _ := json.Marshal(map[string]interface{}{
		"createNew":   true,
		"deliverAtMs": baseNow.Add(4 * time.Hour).UnixMilli(),
		"text":        "Standalone scheduled prompt",
	})
	recSolo := httptest.NewRecorder()
	p.HandleScheduledPrompts(recSolo, httptest.NewRequest(http.MethodPost, "/gateway/scheduled-prompts", bytes.NewReader(soloRaw)))
	if recSolo.Code != http.StatusCreated {
		t.Fatalf("standalone new chat schedule failed: %d %s", recSolo.Code, recSolo.Body.String())
	}
	mu.Lock()
	soloEnv, _ := lastStartPayload["projectEnvConfig"].(map[string]interface{})
	mu.Unlock()
	if soloEnv == nil || soloEnv["projectId"] != "outside-of-project" {
		t.Fatalf("expected standalone StartCascade projectId=outside-of-project, got %#v", lastStartPayload)
	}
}

func TestScheduledPrompts_CancelAfterReadingStreamedErrorBody(t *testing.T) {
	p, _ := newScheduledTestProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage") {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			// Delay body delivery after headers flush; canceling ctx before io.ReadAll(resp.Body)
			// would abort the stream and lose the 5-hour quota limit classification.
			time.Sleep(40 * time.Millisecond)
			_, _ = w.Write([]byte(`{"code":"resource_exhausted","message":"5-hour rolling usage limit exceeded"}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	})

	baseNow := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	setScheduledPromptNow(func() time.Time { return baseNow })
	cid := "11111111-2222-3333-4444-555555555599"

	raw, _ := json.Marshal(map[string]interface{}{
		"cascadeId":   cid,
		"deliverAtMs": baseNow.Add(10 * time.Minute).UnixMilli(),
		"text":        "Streamed 429 regression",
	})
	rec := httptest.NewRecorder()
	p.HandleScheduledPrompts(rec, httptest.NewRequest(http.MethodPost, "/gateway/scheduled-prompts", bytes.NewReader(raw)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", rec.Code, rec.Body.String())
	}
	var created struct {
		Item ScheduledPromptItem `json:"item"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &created)

	recNow := httptest.NewRecorder()
	p.HandleScheduledPrompts(recNow, httptest.NewRequest(http.MethodPost, "/gateway/scheduled-prompts/"+created.Item.ID+"/send-now", nil))
	if recNow.Code != http.StatusTooManyRequests {
		t.Fatalf("send-now status=%d body=%s, want 429", recNow.Code, recNow.Body.String())
	}
	if gotCode := recNow.Header().Get(HeaderMgyError); gotCode != ErrCodeUpstreamFiveHourLimit {
		t.Fatalf("X-Mgy-Error=%q, want %q (body=%s)", gotCode, ErrCodeUpstreamFiveHourLimit, recNow.Body.String())
	}
}

func TestScheduledPrompts_NilStopChWatcherStopsCleanly(t *testing.T) {
	testutil.TempHome(t)
	resetScheduledPromptsStateForTest()
	t.Cleanup(resetScheduledPromptsStateForTest)

	// Zero-value Proxy with nil schedStopCh and queueStopCh must still start & stop cleanly without leaking.
	p := &Proxy{}
	p.ensureScheduledPromptWatcherStarted()
	p.ensureManagedQueueWatcherStarted()

	done := make(chan struct{})
	go func() {
		p.stopScheduledPromptWatcher()
		p.stopManagedQueueWatcher()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out stopping watchers initialized with nil stopCh")
	}
}

