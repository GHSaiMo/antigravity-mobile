package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
	"github.com/gorilla/websocket"
)

func TestReadStateSync_UpdateConversationAnnotationsClampsClockSkewAndPatchesHub(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	const cid = "11111111-2222-3333-4444-555555555551"
	modTime := time.Now().UTC().Add(5 * time.Second).Truncate(time.Millisecond)
	clientLaggingView := modTime.Add(-15 * time.Second)

	var (
		mu             sync.Mutex
		receivedBodies []map[string]interface{}
	)
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		receivedBodies = append(receivedBodies, body)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer upstream.Close()

	_, portStr, _ := net.SplitHostPort(upstream.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	p := &Proxy{
		mediumClient: upstream.Client(),
		activePort:   port,
		activeToken:  "tok",
	}
	_, hubCancel := context.WithCancel(context.Background())
	t.Cleanup(hubCancel)

	p.summariesHub.mu.Lock()
	p.summariesHub.port = port
	p.summariesHub.ready = true
	p.summariesHub.keepAlive = true
	p.summariesHub.cancel = hubCancel
	p.summariesHub.entriesByBackend = map[string]map[string]json.RawMessage{
		backendTypeLocal: {
			cid: json.RawMessage(fmt.Sprintf(
				`{"summary":"Skew Session","stepCount":4,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q,"annotations":{"markedAsUnread":true}}`,
				modTime.Format(time.RFC3339Nano),
			)),
		},
	}
	p.summariesHub.rebuildMergedEntriesLocked()
	p.summariesHub.mu.Unlock()

	// 1. Mobile marks conversation as read with a lagging device clock + unknown annotation field.
	reqBody := fmt.Sprintf(
		`{"cascadeIds":[%q],"annotations":{"markedAsUnread":false,"lastUserViewTime":%q,"customField":"keep-me"},"mergeAnnotations":true}`,
		cid,
		clientLaggingView.Format(time.RFC3339Nano),
	)
	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations", strings.NewReader(reqBody))
	rec := httptest.NewRecorder()
	p.handleUpdateConversationAnnotations(rec, req, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		receivedBodies = append(receivedBodies, body)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}), "/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations")

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d body=%s", rec.Code, rec.Body.String())
	}

	mu.Lock()
	if len(receivedBodies) != 1 {
		mu.Unlock()
		t.Fatalf("expected 1 forwarded request, got %d", len(receivedBodies))
	}
	fwd := receivedBodies[0]
	mu.Unlock()

	ann, _ := fwd["annotations"].(map[string]interface{})
	if ann == nil {
		t.Fatalf("missing forwarded annotations: %+v", fwd)
	}
	if ann["customField"] != "keep-me" {
		t.Fatalf("expected unknown annotation field preserved, got %+v", ann)
	}
	clampedStr, _ := ann["lastUserViewTime"].(string)
	clampedT, err := parseTime(clampedStr)
	if err != nil {
		t.Fatalf("invalid clamped lastUserViewTime %q: %v", clampedStr, err)
	}
	if clampedT.Before(modTime.Add(time.Second)) {
		t.Fatalf("expected clamped lastUserViewTime >= modTime+1s (%v), got %v", modTime.Add(time.Second), clampedT)
	}

	// Verify summariesHub was patched immediately so list reads reflect read state without lag.
	rawPatched := p.LookupSummaryRaw(cid)
	var patched map[string]interface{}
	if err := json.Unmarshal(rawPatched, &patched); err != nil {
		t.Fatalf("unmarshal patched summary: %v", err)
	}
	cs := ComputeCanonicalSummaryState(patched, 0, time.Now().UTC())
	if cs.IsUnread {
		t.Fatalf("expected patched hub summary to be read (IsUnread=false), got raw=%s", string(rawPatched))
	}

	// 2. Manual mark-as-unread must NOT inject lastUserViewTime and must mark hub entry unread.
	reqUnread := httptest.NewRequest(
		http.MethodPost,
		"/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations",
		strings.NewReader(fmt.Sprintf(`{"cascadeIds":[%q],"annotations":{"markedAsUnread":true},"mergeAnnotations":true}`, cid)),
	)
	recUnread := httptest.NewRecorder()
	p.handleUpdateConversationAnnotations(recUnread, reqUnread, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		receivedBodies = append(receivedBodies, body)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}), "/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations")
	if recUnread.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for mark-unread, got %d", recUnread.Code)
	}
	mu.Lock()
	unreadFwd := receivedBodies[1]
	mu.Unlock()
	if uAnn, _ := unreadFwd["annotations"].(map[string]interface{}); uAnn != nil {
		if _, hasView := uAnn["lastUserViewTime"]; hasView {
			t.Fatalf("mark-unread must not fabricate lastUserViewTime: %+v", uAnn)
		}
	}
	rawUnread := p.LookupSummaryRaw(cid)
	var unreadMap map[string]interface{}
	_ = json.Unmarshal(rawUnread, &unreadMap)
	if !ComputeCanonicalSummaryState(unreadMap, 0, time.Now().UTC()).IsUnread {
		t.Fatalf("expected patched hub summary to be unread after markedAsUnread=true, got %s", string(rawUnread))
	}
}

func TestReadStateSync_IsRawSummaryFresherPromotesReadUnreadAndPreservesStreamFields(t *testing.T) {
	tMod := time.Date(2026, 12, 14, 1, 0, 0, 0, time.UTC).Format(time.RFC3339Nano)
	tViewOld := time.Date(2026, 12, 14, 0, 50, 0, 0, time.UTC).Format(time.RFC3339Nano)
	tViewNew := time.Date(2026, 12, 14, 1, 5, 0, 0, time.UTC).Format(time.RFC3339Nano)

	existing := json.RawMessage(fmt.Sprintf(
		`{"summary":"Task","stepCount":5,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q,"backgroundTaskCount":2,"notFullyIdle":true,"annotations":{"lastUserViewTime":%q}}`,
		tMod, tViewOld,
	))
	candRead := json.RawMessage(fmt.Sprintf(
		`{"summary":"Task","stepCount":5,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q,"annotations":{"lastUserViewTime":%q,"markedAsUnread":false}}`,
		tMod, tViewNew,
	))

	if !isRawSummaryFresher(candRead, existing) {
		t.Fatalf("expected candidate with strictly newer lastUserViewTime to be fresher")
	}
	if isRawSummaryFresher(existing, candRead) {
		t.Fatalf("stale candidate with older lastUserViewTime must NOT be fresher")
	}

	merged := preserveRicherStreamFields(candRead, existing)
	if !bytes.Contains(merged, []byte(`"backgroundTaskCount":2`)) || !bytes.Contains(merged, []byte(`"notFullyIdle":true`)) {
		t.Fatalf("expected richer Jetbox stream fields preserved on annotation merge, got %s", string(merged))
	}
	if !bytes.Contains(merged, []byte(tViewNew)) {
		t.Fatalf("expected fresher lastUserViewTime retained after merge, got %s", string(merged))
	}

	// Explicit markedAsUnread=true with same viewTime must promote, but stale markedAsUnread=true
	// with older viewTime must NOT override a strictly newer read viewTime.
	candManualUnread := json.RawMessage(fmt.Sprintf(
		`{"summary":"Task","stepCount":5,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q,"annotations":{"lastUserViewTime":%q,"markedAsUnread":true}}`,
		tMod, tViewNew,
	))
	if !isRawSummaryFresher(candManualUnread, candRead) {
		t.Fatalf("expected explicit markedAsUnread=true at equal viewTime to be fresher")
	}
	candStaleManualUnread := json.RawMessage(fmt.Sprintf(
		`{"summary":"Task","stepCount":5,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q,"annotations":{"lastUserViewTime":%q,"markedAsUnread":true}}`,
		tMod, tViewOld,
	))
	if isRawSummaryFresher(candStaleManualUnread, candRead) {
		t.Fatalf("stale markedAsUnread=true with older viewTime must NOT override newer read viewTime")
	}
}

func TestReadStateSync_ComputeCanonicalSameSecondMatchesDesktop(t *testing.T) {
	base := time.Date(2026, 12, 14, 1, 27, 35, 0, time.UTC)
	now := base.Add(time.Minute)

	// Same second: modT=.900s, viewT=.682s -> Desktop Eo(a) compares whole-second modT (35) > 35.682 => false (READ).
	sameSec := ComputeCanonicalSummaryState(map[string]interface{}{
		"status":           "CASCADE_RUN_STATUS_IDLE",
		"stepCount":        4,
		"lastModifiedTime": base.Add(900 * time.Millisecond).Format(time.RFC3339Nano),
		"annotations": map[string]interface{}{
			"lastUserViewTime": base.Add(682 * time.Millisecond).Format(time.RFC3339Nano),
		},
	}, 0, now)
	if sameSec.IsUnread {
		t.Fatalf("same-second view must match Desktop Eo(a) and evaluate read (IsUnread=false): %+v", sameSec)
	}

	// Strictly next second: modT=36.000s, viewT=35.999s -> 36 > 35.999 => true (UNREAD).
	nextSec := ComputeCanonicalSummaryState(map[string]interface{}{
		"status":           "CASCADE_RUN_STATUS_IDLE",
		"stepCount":        4,
		"lastModifiedTime": base.Add(1 * time.Second).Format(time.RFC3339Nano),
		"annotations": map[string]interface{}{
			"lastUserViewTime": base.Add(999 * time.Millisecond).Format(time.RFC3339Nano),
		},
	}, 0, now)
	if !nextSec.IsUnread {
		t.Fatalf("next-second modification must evaluate unread (IsUnread=true): %+v", nextSec)
	}
}

func TestReadStateSync_OverlayDiskReadStateMonotonicAndDesktopWatcherPushesDelta(t *testing.T) {
	ClearNewestAnnotationCache()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	const cid = "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	const otherStreamCID = "99999999-8888-7777-6666-555555555555"

	annDir := filepath.Join(home, ".gemini", "antigravity", "annotations")
	brainDir := filepath.Join(home, ".gemini", "antigravity", "brain", cid)
	convDir := filepath.Join(home, ".gemini", "antigravity", "conversations")
	if err := os.MkdirAll(annDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(brainDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(convDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(convDir, cid+".pb"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}

	tMod := time.Now().UTC().Add(-2 * time.Minute).Truncate(time.Second)
	tOldView := tMod.Add(-1 * time.Minute)
	tNewView := time.Now().UTC().Add(2 * time.Second).Truncate(time.Second)

	annPath := filepath.Join(annDir, cid+".pbtxt")
	initialPbtxt := fmt.Sprintf("title:\"Desktop Read Sync\" last_user_view_time:{seconds:%d nanos:0} marked_as_unread:false\n", tOldView.Unix())
	if err := os.WriteFile(annPath, []byte(initialPbtxt), 0o644); err != nil {
		t.Fatal(err)
	}
	invalidateAnnotationCache(cid)

	// Monotonic check: lagging disk .pbtxt must NOT clobber strictly newer summary lastUserViewTime.
	freshSummary := map[string]interface{}{
		"annotations": map[string]interface{}{
			"lastUserViewTime": tNewView.Format(time.RFC3339Nano),
			"markedAsUnread":   false,
		},
	}
	overlayDiskReadStateInDirs([]string{filepath.Join(home, ".gemini", "antigravity")}, cid, freshSummary)
	if got := freshSummary["annotations"].(map[string]interface{})["lastUserViewTime"]; got != tNewView.Format(time.RFC3339Nano) {
		t.Fatalf("lagging disk .pbtxt clobbered newer summary viewTime: got %v, want %s", got, tNewView.Format(time.RFC3339Nano))
	}

	// End-to-end Desktop -> Gateway -> Mobile /gateway/events?delta=1 test:
	// Upstream GAT stays stale at tOldView (simulating missed/delayed stream push); Desktop updates .pbtxt.
	staleEntry := fmt.Sprintf(
		`{"summary":"Desktop Read Sync","stepCount":3,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q,"annotations":{"title":"Desktop Read Sync","lastUserViewTime":%q,"markedAsUnread":false}}`,
		tMod.Format(time.RFC3339Nano),
		tOldView.Format(time.RFC3339Nano),
	)
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			_, _ = w.Write([]byte(`{"trajectorySummaries":{"` + cid + `":` + staleEntry + `}}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer upstream.Close()

	_, portStr, _ := net.SplitHostPort(upstream.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	oldPoll, oldNudge := eventsPollInterval, eventsNudgeSpacing
	eventsPollInterval = 120 * time.Millisecond
	eventsNudgeSpacing = 20 * time.Millisecond
	t.Cleanup(func() {
		eventsPollInterval = oldPoll
		eventsNudgeSpacing = oldNudge
	})

	p := NewProxy(&stubDiscoverer{info: &inspector.InstanceInfo{
		Port:      port,
		CSRFToken: "tok",
		IsHealthy: true,
	}})
	// Mark summariesHub as seeded for this test port.
	_, hubCancel := context.WithCancel(context.Background())
	t.Cleanup(hubCancel)
	p.summariesHub.mu.Lock()
	p.summariesHub.port = port
	p.summariesHub.ready = true
	p.summariesHub.keepAlive = true
	p.summariesHub.cancel = hubCancel
	p.summariesHub.entriesByBackend = map[string]map[string]json.RawMessage{
		backendTypeLocal: {
			cid: json.RawMessage(staleEntry),
		},
	}
	p.summariesHub.rebuildMergedEntriesLocked()
	p.summariesHub.mu.Unlock()

	// Simulate an active mobile chat stream on ANOTHER conversation — watcher must still sync Desktop read state!
	p.SetActiveStream(otherStreamCID, "Other Mobile Chat")
	defer p.ClearActiveStream(otherStreamCID)

	// Start Gateway HTTP server for /api/... and /gateway/events?delta=1&excludeArchived=1
	gwMux := http.NewServeMux()
	gwMux.HandleFunc("/gateway/events", p.HandleEvents)
	gwMux.Handle("/", p)
	gwSrv := httptest.NewServer(gwMux)
	defer gwSrv.Close()

	// Seed baseline list fetch (initially unread because tMod > tOldView).
	reqInit, _ := http.NewRequest(http.MethodPost, gwSrv.URL+"/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	reqInit.Header.Set("X-Exclude-Archived", "1")
	respInit, err := http.DefaultClient.Do(reqInit)
	if err != nil {
		t.Fatalf("initial list fetch failed: %v", err)
	}
	var initBody struct {
		TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
	}
	_ = json.NewDecoder(respInit.Body).Decode(&initBody)
	respInit.Body.Close()
	if initBody.TrajectorySummaries[cid]["isUnread"] != true {
		t.Fatalf("expected initial summary isUnread=true, got %+v", initBody.TrajectorySummaries[cid])
	}

	wsURL := "ws" + strings.TrimPrefix(gwSrv.URL, "http") + "/gateway/events?delta=1&excludeArchived=1"
	wsConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("events ws dial failed: %v", err)
	}
	defer wsConn.Close()

	// Consume initial hello frame.
	_ = wsConn.SetReadDeadline(time.Now().Add(3 * time.Second))
	var hello eventsFrame
	if err := wsConn.ReadJSON(&hello); err != nil || hello.Type != "hello" {
		t.Fatalf("expected hello frame, got %+v err=%v", hello, err)
	}

	// Re-seed delta baseline aligned with hello.Rev (matches real iOS client fetching on hello).
	reqSeed, _ := http.NewRequest(http.MethodPost, gwSrv.URL+"/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	reqSeed.Header.Set("X-Exclude-Archived", "1")
	respSeed, err := http.DefaultClient.Do(reqSeed)
	if err != nil {
		t.Fatalf("seed list fetch failed: %v", err)
	}
	respSeed.Body.Close()

	watchCtx, watchCancel := context.WithCancel(context.Background())
	defer watchCancel()
	go p.startDesktopFocusWatcherWithInterval(watchCtx, 40*time.Millisecond)

	// Wait for watcher initial baseline pass, then simulate Desktop opening the session and writing .pbtxt.
	time.Sleep(100 * time.Millisecond)
	updatedPbtxt := fmt.Sprintf("title:\"Desktop Read Sync\" last_user_view_time:{seconds:%d nanos:500000000} marked_as_unread:false\n", tNewView.Unix())
	if err := os.WriteFile(annPath, []byte(updatedPbtxt), 0o644); err != nil {
		t.Fatal(err)
	}
	// Ensure mtime strictly advances even on coarse-granularity filesystems.
	futureMtime := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(annPath, futureMtime, futureMtime)

	// Mobile client MUST receive a summaries_delta (or changed) reflecting isUnread=false without manual refresh.
	deadline := time.Now().Add(4 * time.Second)
	gotReadSync := false
	for time.Now().Before(deadline) {
		_ = wsConn.SetReadDeadline(deadline)
		var f eventsFrame
		if err := wsConn.ReadJSON(&f); err != nil {
			break
		}
		if f.Type == "summaries_delta" && f.SummariesDelta != nil {
			if raw, ok := f.SummariesDelta.Upserted[cid]; ok {
				var m map[string]interface{}
				if json.Unmarshal(raw, &m) == nil && m["isUnread"] == false {
					gotReadSync = true
					break
				}
			}
		} else if f.Type == "changed" {
			reqAfter, _ := http.NewRequest(http.MethodPost, gwSrv.URL+"/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
			reqAfter.Header.Set("X-Exclude-Archived", "1")
			respAfter, err := http.DefaultClient.Do(reqAfter)
			if err == nil {
				var afterBody struct {
					TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
				}
				_ = json.NewDecoder(respAfter.Body).Decode(&afterBody)
				respAfter.Body.Close()
				if afterBody.TrajectorySummaries[cid]["isUnread"] == false {
					gotReadSync = true
					break
				}
			}
		}
	}
	if !gotReadSync {
		t.Fatalf("expected /gateway/events to push isUnread=false after Desktop updated annotations/%s.pbtxt", cid)
	}
}

type recordingReadSyncSink struct {
	mu     sync.Mutex
	events []struct {
		cascadeID string
		readAt    time.Time
	}
	ch chan struct{}
}

func (s *recordingReadSyncSink) OnTrajectoryUpdate(*TrajectoryDetails) {}

func (s *recordingReadSyncSink) OnCascadeRead(cascadeID string, readAt time.Time) {
	s.mu.Lock()
	s.events = append(s.events, struct {
		cascadeID string
		readAt    time.Time
	}{cascadeID: cascadeID, readAt: readAt})
	s.mu.Unlock()
	select {
	case s.ch <- struct{}{}:
	default:
	}
}

func TestReadStateSync_NotifiesCascadeReadSinkOnAnnotationsFocusAndDesktopDisk(t *testing.T) {
	ClearNewestAnnotationCache()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	const cid = "22222222-3333-4444-5555-666666666661"
	annDir := filepath.Join(home, ".gemini", "antigravity", "annotations")
	if err := os.MkdirAll(annDir, 0o755); err != nil {
		t.Fatal(err)
	}

	sink := &recordingReadSyncSink{ch: make(chan struct{}, 8)}
	p := &Proxy{}
	p.SetNotificationSink(sink)

	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	})

	// 1. UpdateConversationAnnotations with markedAsUnread=false triggers OnCascadeRead.
	viewISO := time.Now().UTC().Format(time.RFC3339Nano)
	reqRead := httptest.NewRequest(
		http.MethodPost,
		"/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations",
		strings.NewReader(fmt.Sprintf(`{"cascadeIds":[%q],"annotations":{"markedAsUnread":false,"lastUserViewTime":%q},"mergeAnnotations":true}`, cid, viewISO)),
	)
	recRead := httptest.NewRecorder()
	p.handleUpdateConversationAnnotations(recRead, reqRead, okHandler, "/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations")
	if recRead.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recRead.Code)
	}
	select {
	case <-sink.ch:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for OnCascadeRead after UpdateConversationAnnotations(read)")
	}

	// 2. Manual markedAsUnread=true MUST NOT trigger OnCascadeRead.
	reqUnread := httptest.NewRequest(
		http.MethodPost,
		"/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations",
		strings.NewReader(fmt.Sprintf(`{"cascadeIds":[%q],"annotations":{"markedAsUnread":true},"mergeAnnotations":true}`, cid)),
	)
	recUnread := httptest.NewRecorder()
	p.handleUpdateConversationAnnotations(recUnread, reqUnread, okHandler, "/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations")
	if recUnread.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recUnread.Code)
	}
	select {
	case <-sink.ch:
		t.Fatal("markedAsUnread=true must not trigger OnCascadeRead")
	case <-time.After(150 * time.Millisecond):
	}

	// 3. POST /gateway/cascade/focus triggers OnCascadeRead.
	reqFocus := httptest.NewRequest(http.MethodPost, "/gateway/cascade/focus", strings.NewReader(fmt.Sprintf(`{"cascadeId":%q,"source":"ios"}`, cid)))
	recFocus := httptest.NewRecorder()
	p.handleFocusSession(recFocus, reqFocus)
	if recFocus.Code != http.StatusOK {
		t.Fatalf("expected 200 from handleFocusSession, got %d", recFocus.Code)
	}
	select {
	case <-sink.ch:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for OnCascadeRead after handleFocusSession")
	}

	// 4. Desktop .pbtxt last_user_view_time update triggers OnCascadeRead with the disk view time.
	annPath := filepath.Join(annDir, cid+".pbtxt")
	tOld := time.Now().UTC().Add(-2 * time.Minute).Truncate(time.Second)
	tNew := time.Now().UTC().Truncate(time.Second)
	if err := os.WriteFile(annPath, []byte(fmt.Sprintf("title:\"Test\" last_user_view_time:{seconds:%d nanos:0} marked_as_unread:false\n", tOld.Unix())), 0o644); err != nil {
		t.Fatal(err)
	}

	watchCtx, watchCancel := context.WithCancel(context.Background())
	defer watchCancel()
	go p.startDesktopFocusWatcherWithInterval(watchCtx, 30*time.Millisecond)
	time.Sleep(80 * time.Millisecond)

	if err := os.WriteFile(annPath, []byte(fmt.Sprintf("title:\"Test\" last_user_view_time:{seconds:%d nanos:0} marked_as_unread:false\n", tNew.Unix())), 0o644); err != nil {
		t.Fatal(err)
	}
	futureMtime := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(annPath, futureMtime, futureMtime)

	select {
	case <-sink.ch:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for OnCascadeRead after Desktop .pbtxt update")
	}

	sink.mu.Lock()
	defer sink.mu.Unlock()
	if len(sink.events) != 3 {
		t.Fatalf("expected 3 OnCascadeRead events (read annotation, focus, desktop .pbtxt), got %d: %+v", len(sink.events), sink.events)
	}
	if !sink.events[2].readAt.Equal(tNew) {
		t.Fatalf("expected desktop .pbtxt readAt %v, got %v", tNew, sink.events[2].readAt)
	}
}
