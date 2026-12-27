package proxy

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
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
		scheduledPromptNow = time.Now
		scheduledPromptGraceWindow = 20 * time.Minute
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
	scheduledPromptNow = func() time.Time { return baseNow }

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
	scheduledPromptNow = func() time.Time { return baseNow }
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
	scheduledPromptNow = func() time.Time { return baseNow.Add(95 * time.Minute) }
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
	cs := ComputeCanonicalSummaryState(sumMap, 0, scheduledPromptNow())
	if cs.ResolvedStatus != ResolvedStatusError || cs.TriageBucket != TriageBucketError {
		t.Fatalf("expected missed schedule to surface in Errors tab even with errorDismissed=true, got %+v", cs)
	}
	if sumMap["scheduledErrorCount"] != 1 || sumMap["scheduledErrorKind"] != ScheduledStatusMissed {
		t.Fatalf("unexpected scheduled summary fields: %+v", sumMap)
	}

	// Rescheduling back to a future time clears Error state immediately.
	futureMs := scheduledPromptNow().Add(30 * time.Minute).UnixMilli()
	updRaw, _ := json.Marshal(map[string]interface{}{"deliverAtMs": futureMs})
	recUpd := httptest.NewRecorder()
	p.HandleScheduledPrompts(recUpd, httptest.NewRequest(http.MethodPut, "/gateway/scheduled-prompts/"+created.Item.ID, bytes.NewReader(updRaw)))
	if recUpd.Code != http.StatusOK {
		t.Fatalf("reschedule failed: %d %s", recUpd.Code, recUpd.Body.String())
	}
	p.ApplyScheduledSummaryFields(cid, sumMap, "zh")
	csAfter := ComputeCanonicalSummaryState(sumMap, 0, scheduledPromptNow())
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
	scheduledPromptNow = func() time.Time { return baseNow }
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

	scheduledPromptNow = func() time.Time { return baseNow.Add(7 * time.Minute) }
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
	deliverAt2 := scheduledPromptNow().Add(5 * time.Minute).UnixMilli()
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
	scheduledPromptNow = func() time.Time { return baseNow }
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
		scheduledPromptNow = func() time.Time { return baseNow.Add(time.Duration(2+attempt*6) * time.Minute) }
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
	scheduledPromptNow = func() time.Time { return baseNow }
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
