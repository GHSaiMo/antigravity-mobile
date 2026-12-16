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
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
	"github.com/gorilla/websocket"
)

func TestDesktopRenameVisibility_IsRawSummaryFresherPromotesTitleAndPreservesStreamAndReadState(t *testing.T) {
	tMod := time.Date(2026, 12, 16, 1, 0, 0, 0, time.UTC).Format(time.RFC3339Nano)
	tViewOld := time.Date(2026, 12, 16, 0, 55, 0, 0, time.UTC).Format(time.RFC3339Nano)
	tViewNew := time.Date(2026, 12, 16, 1, 5, 0, 0, time.UTC).Format(time.RFC3339Nano)

	existingAuto := json.RawMessage(fmt.Sprintf(
		`{"summary":"Initial Auto Title","stepCount":5,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q,"backgroundTaskCount":2,"notFullyIdle":true,"annotations":{"lastUserViewTime":%q,"markedAsUnread":false}}`,
		tMod, tViewNew,
	))
	candRenamed := json.RawMessage(fmt.Sprintf(
		`{"summary":"Initial Auto Title","stepCount":5,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q,"annotations":{"title":"Custom Desktop Name","lastUserViewTime":%q}}`,
		tMod, tViewOld,
	))

	if !isRawSummaryFresher(candRenamed, existingAuto) {
		t.Fatalf("expected Desktop rename in annotations.title to be fresher even when summary already existed")
	}

	merged := preserveRicherStreamFields(candRenamed, existingAuto)
	if !bytes.Contains(merged, []byte(`"Custom Desktop Name"`)) {
		t.Fatalf("expected renamed annotations.title kept after merge, got %s", string(merged))
	}
	if !bytes.Contains(merged, []byte(`"backgroundTaskCount":2`)) || !bytes.Contains(merged, []byte(`"notFullyIdle":true`)) {
		t.Fatalf("expected richer Jetbox stream fields preserved on title merge, got %s", string(merged))
	}
	if !bytes.Contains(merged, []byte(tViewNew)) {
		t.Fatalf("expected strictly newer lastUserViewTime preserved when promoting title rename, got %s", string(merged))
	}

	// Subsequent rename from one explicit annotations.title to another must also promote.
	candRenamedAgain := json.RawMessage(fmt.Sprintf(
		`{"summary":"Initial Auto Title","stepCount":5,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q,"annotations":{"title":"Second Desktop Name","lastUserViewTime":%q}}`,
		tMod, tViewNew,
	))
	if !isRawSummaryFresher(candRenamedAgain, merged) {
		t.Fatalf("expected second Desktop rename to be fresher")
	}

	// Candidate missing annotations.title must NOT overwrite an existing custom annotations.title.
	if isRawSummaryFresher(existingAuto, candRenamedAgain) {
		t.Fatalf("candidate without annotations.title must NOT clobber existing custom annotations.title")
	}
}

func TestDesktopRenameVisibility_DiskPbtxtRenameInvalidatesPerIDCacheAndPushesDelta(t *testing.T) {
	ClearNewestAnnotationCache()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	const cid = "12121212-3434-4567-89ab-cdef01234567"

	annDir := filepath.Join(home, ".gemini", "antigravity", "annotations")
	brainDir := filepath.Join(home, ".gemini", "antigravity", "brain", cid)
	convDir := filepath.Join(home, ".gemini", "antigravity", "conversations")
	for _, dir := range []string{annDir, brainDir, convDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(convDir, cid+".db"), []byte("sqlite"), 0o644); err != nil {
		t.Fatal(err)
	}
	ClearExternallyEvictedCascade(cid)
	t.Cleanup(func() {
		ClearExternallyEvictedCascade(cid)
		invalidateAnnotationCache(cid)
	})

	tMod := time.Now().UTC().Add(-1 * time.Minute).Truncate(time.Second)
	// Initial upstream entry has non-empty auto summary and no annotations.title.
	staleEntry := fmt.Sprintf(
		`{"summary":"Auto Generated Summary","stepCount":4,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q}`,
		tMod.Format(time.RFC3339Nano),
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
	_, hubCancel := context.WithCancel(context.Background())
	t.Cleanup(hubCancel)
	p.summariesHub.mu.Lock()
	p.summariesHub.port = port
	p.summariesHub.ready = true
	p.summariesHub.live = true
	p.summariesHub.keepAlive = true
	p.summariesHub.cancel = hubCancel
	p.summariesHub.entriesByBackend = map[string]map[string]json.RawMessage{
		backendTypeLocal: {
			cid: json.RawMessage(staleEntry),
		},
	}
	p.summariesHub.rebuildMergedEntriesLocked()
	p.summariesHub.mu.Unlock()

	gwMux := http.NewServeMux()
	gwMux.HandleFunc("/gateway/events", p.HandleEvents)
	gwMux.Handle("/", p)
	gwSrv := httptest.NewServer(gwMux)
	defer gwSrv.Close()

	fetchListTitle := func() string {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPost, gwSrv.URL+"/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
		req.Header.Set("X-Exclude-Archived", "1")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("list fetch failed: %v", err)
		}
		defer resp.Body.Close()
		var body struct {
			TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatalf("decode list failed: %v", err)
		}
		s := body.TrajectorySummaries[cid]
		if s == nil {
			return ""
		}
		if ann, ok := s["annotations"].(map[string]interface{}); ok && ann != nil {
			if title, ok := ann["title"].(string); ok {
				return title
			}
		}
		sm, _ := s["summary"].(string)
		return sm
	}

	// 1. Warm perIDCache with the initial auto summary.
	if got := fetchListTitle(); got != "Auto Generated Summary" {
		t.Fatalf("expected initial title %q, got %q", "Auto Generated Summary", got)
	}

	wsURL := "ws" + strings.TrimPrefix(gwSrv.URL, "http") + "/gateway/events?delta=1&excludeArchived=1"
	wsConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("events ws dial failed: %v", err)
	}
	defer wsConn.Close()

	_ = wsConn.SetReadDeadline(time.Now().Add(3 * time.Second))
	var hello eventsFrame
	if err := wsConn.ReadJSON(&hello); err != nil || hello.Type != "hello" {
		t.Fatalf("expected hello frame, got %+v err=%v", hello, err)
	}
	// Seed delta baseline aligned with hello.Rev.
	_ = fetchListTitle()

	watchCtx, watchCancel := context.WithCancel(context.Background())
	defer watchCancel()
	go p.startDesktopFocusWatcherWithInterval(watchCtx, 40*time.Millisecond)
	time.Sleep(100 * time.Millisecond)

	// Activate mobile anti-reflection window (simulating user tapping Dynamic Island on iPhone
	// just before Desktop writes the renamed .pbtxt with title-only, no last_user_view_time).
	p.SuppressDesktopFocus(2 * time.Second)
	annPath := filepath.Join(annDir, cid+".pbtxt")
	if err := os.WriteFile(annPath, []byte("title: \"Desktop Renamed Task\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	futureMtime := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(annPath, futureMtime, futureMtime)

	deadline := time.Now().Add(4 * time.Second)
	gotRenameDelta := false
	var seenFrames []string
	for time.Now().Before(deadline) {
		_ = wsConn.SetReadDeadline(deadline)
		var f eventsFrame
		if err := wsConn.ReadJSON(&f); err != nil {
			seenFrames = append(seenFrames, "err:"+err.Error())
			break
		}
		seenFrames = append(seenFrames, fmt.Sprintf("type=%s rev=%d delta=%v", f.Type, f.Rev, f.SummariesDelta != nil))
		if f.Type == "summaries_delta" && f.SummariesDelta != nil {
			if raw, ok := f.SummariesDelta.Upserted[cid]; ok {
				seenFrames = append(seenFrames, "upserted:"+string(raw))
				var m map[string]interface{}
				if json.Unmarshal(raw, &m) == nil {
					if ann, ok := m["annotations"].(map[string]interface{}); ok && ann["title"] == "Desktop Renamed Task" {
						gotRenameDelta = true
						break
					}
				}
			}
		} else if f.Type == "changed" {
			if fetchListTitle() == "Desktop Renamed Task" {
				gotRenameDelta = true
				break
			}
		}
	}
	if !gotRenameDelta {
		t.Fatalf("expected /gateway/events to push Desktop Renamed Task after .pbtxt title write; current list title=%q seenFrames=%v", fetchListTitle(), seenFrames)
	}

	// Verify list endpoint no longer serves stale perIDCache entry.
	if got := fetchListTitle(); got != "Desktop Renamed Task" {
		t.Fatalf("expected GetAllCascadeTrajectories title %q, got %q", "Desktop Renamed Task", got)
	}

	// Anti-reflection must still prevent desktop focus takeover.
	p.cursorMu.RLock()
	desktopFocus := p.desktopCascadeID
	p.cursorMu.RUnlock()
	if desktopFocus == cid {
		t.Fatalf("expected anti-reflection to keep desktop focus untouched during suppression window")
	}
}

func TestDesktopRenameVisibility_ZombieFilterDirectStatPreventsFalseEvictionOfNewSession(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	agDir := filepath.Join(home, ".gemini", "antigravity")
	convDir := filepath.Join(agDir, "conversations")
	annDir := filepath.Join(agDir, "annotations")
	for _, dir := range []string{convDir, annDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	const (
		existingID   = "aaaaaaaa-1111-4222-8333-444444444441"
		newRenamedID = "aaaaaaaa-1111-4222-8333-444444444442"
		realZombieID = "aaaaaaaa-1111-4222-8333-444444444443"
	)

	if err := os.WriteFile(filepath.Join(convDir, existingID+".db"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Warm loadCachedDiskConvIDs before newRenamedID.db exists.
	invalidateCachedDiskConvIDs(convDir)
	t.Cleanup(func() { invalidateCachedDiskConvIDs(convDir) })
	preFi, err := os.Stat(convDir)
	if err != nil {
		t.Fatal(err)
	}
	preMtime := preFi.ModTime()
	ids, ok := loadCachedDiskConvIDs(convDir)
	if !ok || len(ids) != 1 {
		t.Fatalf("expected warm cache with 1 entry, ok=%v len=%d", ok, len(ids))
	}

	// Now create newRenamedID.db + annotations/<newRenamedID>.pbtxt, and restore convDir's mtime
	// to simulate coarse filesystem timestamp granularity where loadCachedDiskConvIDs hits stale cache.
	if err := os.WriteFile(filepath.Join(convDir, newRenamedID+".db"), []byte("new-session"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(annDir, newRenamedID+".pbtxt"), []byte("title: \"My New Session\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(convDir, preMtime, preMtime)

	oldTime := time.Now().Add(-30 * time.Second).UTC().Format(time.RFC3339)
	summaries := map[string]map[string]interface{}{
		existingID: {
			"stepCount":        5,
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"lastModifiedTime": oldTime,
		},
		newRenamedID: {
			"stepCount":        3,
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"lastModifiedTime": oldTime,
		},
		realZombieID: {
			"stepCount":        4,
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"lastModifiedTime": oldTime,
		},
	}

	removed := filterDeletedZombieSummariesForDir(summaries, convDir)
	if _, kept := summaries[newRenamedID]; !kept {
		t.Fatalf("newly created session %s with backing .db on disk must NOT be false-evicted (removed=%v)", newRenamedID, removed)
	}
	if _, kept := summaries[existingID]; !kept {
		t.Fatalf("existing session %s must remain present", existingID)
	}
	if _, kept := summaries[realZombieID]; kept {
		t.Fatalf("genuinely deleted zombie %s without backing .db/.pb must still be evicted", realZombieID)
	}
}

func TestDesktopRenameVisibility_LiveTrajectoryFetchSelfHealsMissingAndEvictedSession(t *testing.T) {
	home := setupIsolatedProxyHome(t)
	convDir := filepath.Join(home, ".gemini", "antigravity", "conversations")
	if err := os.MkdirAll(convDir, 0o755); err != nil {
		t.Fatal(err)
	}

	const (
		existingID = "bbbbbbbb-1111-4222-8333-444444444441"
		evictedID  = "bbbbbbbb-1111-4222-8333-444444444442"
		missedID   = "bbbbbbbb-1111-4222-8333-444444444443"
	)
	for _, id := range []string{existingID, evictedID, missedID} {
		if err := os.WriteFile(filepath.Join(convDir, id+".db"), []byte("ok"), 0o644); err != nil {
			t.Fatal(err)
		}
		ClearExternallyEvictedCascade(id)
		ClearTrajectoryCache(id)
	}
	t.Cleanup(func() {
		for _, id := range []string{existingID, evictedID, missedID} {
			ClearExternallyEvictedCascade(id)
			ClearTrajectoryCache(id)
		}
	})

	modTime := time.Now().UTC().Format(time.RFC3339Nano)
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"trajectorySummaries": map[string]interface{}{
					existingID: map[string]interface{}{
						"summary":          "Existing Task",
						"stepCount":        5,
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": modTime,
					},
					evictedID: map[string]interface{}{
						"summary":          "Recovered Task",
						"stepCount":        3,
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": modTime,
						"annotations":      map[string]interface{}{"title": "Live Renamed Session"},
					},
					missedID: map[string]interface{}{
						"summary":          "Brand New Desktop Task",
						"stepCount":        2,
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": modTime,
						"annotations":      map[string]interface{}{"title": "Brand New Desktop Task"},
					},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			var req struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			title := "Brand New Desktop Task"
			if req.CascadeID == evictedID {
				title = "Live Renamed Session"
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"status":        "CASCADE_RUN_STATUS_IDLE",
				"numTotalSteps": 1,
				"trajectory": map[string]interface{}{
					"cascadeId": req.CascadeID,
					"summary":   title,
					"annotations": map[string]interface{}{
						"title": title,
					},
					"steps": []map[string]interface{}{
						{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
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
	p.summariesHub.live = true
	p.summariesHub.keepAlive = true
	p.summariesHub.cancel = hubCancel
	p.summariesHub.entriesByBackend = map[string]map[string]json.RawMessage{
		backendTypeLocal: {
			existingID: json.RawMessage(fmt.Sprintf(`{"summary":"Existing Task","stepCount":5,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q}`, modTime)),
		},
	}
	p.summariesHub.rebuildMergedEntriesLocked()
	p.summariesHub.mu.Unlock()

	// Pretend a full reconcile just ran 100ms ago (so without self-heal, list would skip GAT for 20s).
	p.allTrajectories.mu.Lock()
	p.allTrajectories.lastFullReconcileAt = time.Now()
	p.allTrajectories.lastFullReconcilePort = port
	p.allTrajectories.forceFullReconcile = false
	p.allTrajectories.mu.Unlock()

	// Case A: evictedID was falsely evicted -> opening it from Dynamic Island (200 OK) self-heals immediately.
	RecordExternallyEvictedCascade(evictedID)
	if !IsExternallyEvictedCascade(evictedID) {
		t.Fatalf("expected evictedID under external eviction guard")
	}
	if _, err := p.FetchTrajectoryDetails(evictedID, 0); err != nil {
		t.Fatalf("FetchTrajectoryDetails(evictedID) failed: %v", err)
	}
	if IsExternallyEvictedCascade(evictedID) {
		t.Fatalf("expected 200 OK FetchTrajectoryDetails to clear eviction guard for %s", evictedID)
	}

	entriesAfterA, _, err := p.fetchAllTrajectoriesComplete(context.Background(), port, "tok")
	if err != nil {
		t.Fatalf("fetchAllTrajectoriesComplete after Case A failed: %v", err)
	}
	if _, ok := entriesAfterA[evictedID]; !ok {
		t.Fatalf("expected previously evicted live session %s restored immediately in task list", evictedID)
	}

	// Reset reconcile timestamp and test Case B: missedID was never in summariesHub (missed by Jetbox).
	p.summariesHub.DeleteEntry(missedID)
	p.allTrajectories.mu.Lock()
	p.allTrajectories.lastFullReconcileAt = time.Now()
	p.allTrajectories.lastFullReconcilePort = port
	p.allTrajectories.forceFullReconcile = false
	p.allTrajectories.mu.Unlock()

	if _, err := p.FetchTrajectoryDetails(missedID, 0); err != nil {
		t.Fatalf("FetchTrajectoryDetails(missedID) failed: %v", err)
	}
	entriesAfterB, _, err := p.fetchAllTrajectoriesComplete(context.Background(), port, "tok")
	if err != nil {
		t.Fatalf("fetchAllTrajectoriesComplete after Case B failed: %v", err)
	}
	if _, ok := entriesAfterB[missedID]; !ok {
		t.Fatalf("expected Jetbox-missed live session %s reconciled immediately into task list after Dynamic Island view", missedID)
	}
}

func TestDesktopRenameVisibility_HandleUpdateConversationAnnotationsTitlePatchesHub(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	const cid = "cccccccc-1111-4222-8333-444444444441"
	modTime := time.Now().UTC().Format(time.RFC3339Nano)

	p := &Proxy{
		activePort:  19999,
		activeToken: "tok",
	}
	_, hubCancel := context.WithCancel(context.Background())
	t.Cleanup(hubCancel)

	p.summariesHub.mu.Lock()
	p.summariesHub.port = 19999
	p.summariesHub.ready = true
	p.summariesHub.keepAlive = true
	p.summariesHub.cancel = hubCancel
	p.summariesHub.entriesByBackend = map[string]map[string]json.RawMessage{
		backendTypeLocal: {
			cid: json.RawMessage(fmt.Sprintf(`{"summary":"Old Auto Title","stepCount":3,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q}`, modTime)),
		},
	}
	p.summariesHub.rebuildMergedEntriesLocked()
	p.summariesHub.mu.Unlock()

	reqBody := fmt.Sprintf(`{"cascadeIds":[%q],"annotations":{"title":"Renamed From Mobile"},"mergeAnnotations":true}`, cid)
	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations", strings.NewReader(reqBody))
	rec := httptest.NewRecorder()
	p.handleUpdateConversationAnnotations(rec, req, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}), "/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations")

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d body=%s", rec.Code, rec.Body.String())
	}
	raw := p.LookupSummaryRaw(cid)
	var m map[string]interface{}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("unmarshal patched summary: %v", err)
	}
	ann, _ := m["annotations"].(map[string]interface{})
	if ann == nil || ann["title"] != "Renamed From Mobile" {
		t.Fatalf("expected summariesHub patched immediately with new title, got %s", string(raw))
	}
}
