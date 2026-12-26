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
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/inspector"
)

func fetchPinnedMapFromProxy(t *testing.T, p *Proxy) (map[string]bool, http.Header) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GetAllCascadeTrajectories status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		TrajectorySummaries map[string]struct {
			Annotations *struct {
				Pinned *bool `json:"pinned"`
			} `json:"annotations"`
		} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode GetAllCascadeTrajectories: %v", err)
	}
	out := make(map[string]bool, len(resp.TrajectorySummaries))
	for id, item := range resp.TrajectorySummaries {
		out[id] = item.Annotations != nil && item.Annotations.Pinned != nil && *item.Annotations.Pinned
	}
	return out, rec.Header()
}

func TestPinnedBackfill_PreservedAcrossAccountSwitchAndRestart(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("MGY_DATA_DIR", filepath.Join(home, ".multigravity"))
	setActiveAntigravityDataDir("")
	defer setActiveAntigravityDataDir("")

	const (
		cidPinned            = "11111111-1111-4111-8111-111111111111"
		cidUnpinnedViaGW     = "22222222-2222-4222-8222-222222222222"
		cidNeverPinned       = "33333333-3333-4333-8333-333333333333"
		cidCloud             = "44444444-4444-4444-8444-444444444444"
		cidSideQuestion      = "55555555-5555-4555-8555-555555555555"
		cidArchivedWithPin   = "66666666-6666-4666-8666-666666666666"
	)

	agDir := filepath.Join(home, ".gemini", "antigravity")
	for _, sub := range []string{"annotations", "conversations", "brain"} {
		if err := os.MkdirAll(filepath.Join(agDir, sub), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, cid := range []string{cidPinned, cidUnpinnedViaGW, cidNeverPinned, cidSideQuestion, cidArchivedWithPin} {
		if err := os.WriteFile(filepath.Join(agDir, "conversations", cid+".db"), []byte("sqlite"), 0o600); err != nil {
			t.Fatal(err)
		}
		invalidateAnnotationCache(cid)
	}
	// Plant stray local .pbtxt with pinned:true for cloud & side-question cascades to prove
	// neither cloud nor side-question sessions ever backfill pinned from local disk.
	writeAnnotationPinned(cidCloud, true)
	writeAnnotationPinned(cidSideQuestion, true)
	writeAnnotationPinned(cidArchivedWithPin, true)
	writeAnnotationArchived(cidArchivedWithPin, true)

	t.Cleanup(func() {
		for _, cid := range []string{cidPinned, cidUnpinnedViaGW, cidNeverPinned, cidCloud, cidSideQuestion, cidArchivedWithPin} {
			invalidateAnnotationCache(cid)
		}
	})

	var omitUpstreamPinned atomic.Bool
	nowStr := time.Now().UTC().Format(time.RFC3339Nano)

	p := setupMockUpstreamProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/UpdateConversationAnnotations"):
			_, _ = w.Write([]byte(`{}`))
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			pinnedField := `"annotations":{"title":"Pinned Chat","pinned":true},`
			if omitUpstreamPinned.Load() {
				// Simulate post-account-switch / restarted upstream omitting annotations.pinned.
				pinnedField = `"annotations":{"title":"Pinned Chat"},`
			}
			body := fmt.Sprintf(`{"trajectorySummaries":{
				%q:{%s"summary":"Pinned Chat","stepCount":4,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q},
				%q:{"annotations":{"title":"Unpinned Via GW"},"summary":"Unpinned Via GW","stepCount":4,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q},
				%q:{"annotations":{"title":"Never Pinned"},"summary":"Never Pinned","stepCount":4,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q},
				%q:{"annotations":{"title":"Cloud Chat"},"summary":"Cloud Chat","cloud":true,"stepCount":4,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q},
				%q:{"annotations":{"title":"Side Q"},"summary":"Side Q","isSideQuestion":true,"trajectoryType":"CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION","stepCount":2,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q},
				%q:{"annotations":{"title":"Archived Pin","archived":true},"summary":"Archived Pin","stepCount":4,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q}
			}}`,
				cidPinned, pinnedField, nowStr,
				cidUnpinnedViaGW, nowStr,
				cidNeverPinned, nowStr,
				cidCloud, nowStr,
				cidSideQuestion, nowStr,
				cidArchivedWithPin, nowStr,
			)
			_, _ = w.Write([]byte(body))
		case strings.HasSuffix(r.URL.Path, "/GetUserStatus"):
			_, _ = w.Write([]byte(`{"userStatus":{"email":"acct-b@example.com"}}`))
		case strings.HasSuffix(r.URL.Path, "/GetAvailableModels"):
			_, _ = w.Write([]byte(`{"response":{"models":{}}}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	// 1. Pin cidPinned and cidUnpinnedViaGW via gateway, then unpin cidUnpinnedViaGW via gateway.
	sendPin := func(cid string, pinned bool) {
		t.Helper()
		payload := fmt.Sprintf(`{"cascadeIds":[%q],"annotations":{"pinned":%t},"mergeAnnotations":true}`, cid, pinned)
		req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations", strings.NewReader(payload))
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("UpdateConversationAnnotations(%s, %t) status=%d body=%s", cid, pinned, rec.Code, rec.Body.String())
		}
	}
	sendPin(cidPinned, true)
	sendPin(cidUnpinnedViaGW, true)
	sendPin(cidUnpinnedViaGW, false)

	if pinned, found := readAnnotationPinned(cidPinned); !found || !pinned {
		t.Fatalf("expected cidPinned disk pbtxt pinned=true, got found=%v pinned=%v", found, pinned)
	}
	if pinned, found := readAnnotationPinned(cidUnpinnedViaGW); !found || pinned {
		t.Fatalf("expected cidUnpinnedViaGW disk pbtxt pinned=false, got found=%v pinned=%v", found, pinned)
	}

	// 2. Simulate account switch (both FinalizeAccountSwitch and InvalidateAllAccountCaches)
	//    after which upstream omits annotations.pinned on local summaries.
	omitUpstreamPinned.Store(true)
	p.FinalizeAccountSwitch(context.Background(), "acct-b@example.com", "manual_switch")
	p.InvalidateAllAccountCaches("acct-c@example.com", "external_switch")

	pinnedMap, _ := fetchPinnedMapFromProxy(t, p)
	if !pinnedMap[cidPinned] {
		t.Fatalf("expected cidPinned to remain pinned after account switch when upstream omits pinned; got %+v", pinnedMap)
	}
	if pinnedMap[cidUnpinnedViaGW] {
		t.Fatalf("expected cidUnpinnedViaGW to stay unpinned after account switch; got %+v", pinnedMap)
	}
	if pinnedMap[cidNeverPinned] {
		t.Fatalf("expected cidNeverPinned to stay unpinned; got %+v", pinnedMap)
	}
	if pinnedMap[cidCloud] {
		t.Fatalf("cloud conversation must NEVER backfill pinned from stray local .pbtxt; got %+v", pinnedMap)
	}
	if pinnedMap[cidSideQuestion] {
		t.Fatalf("side question must NEVER backfill pinned from .pbtxt; got %+v", pinnedMap)
	}
	if pinnedMap[cidArchivedWithPin] {
		t.Fatalf("archived conversation must NOT backfill pinned from .pbtxt; got %+v", pinnedMap)
	}
}

func TestPinnedBackfill_SQLiteFallbackDuringAccountSwitchRestart(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("MGY_DATA_DIR", filepath.Join(home, ".multigravity"))
	setActiveAntigravityDataDir("")
	defer setActiveAntigravityDataDir("")

	const (
		cidDBPinned    = "71111111-1111-4111-8111-111111111111"
		cidPbtxtPinned = "72222222-2222-4222-8222-222222222222"
		cidUnpinned    = "73333333-3333-4333-8333-333333333333"
	)

	agDir := filepath.Join(home, ".gemini", "antigravity")
	for _, sub := range []string{"annotations", "conversations"} {
		if err := os.MkdirAll(filepath.Join(agDir, sub), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, cid := range []string{cidDBPinned, cidPbtxtPinned, cidUnpinned} {
		if err := os.WriteFile(filepath.Join(agDir, "conversations", cid+".db"), []byte("sqlite"), 0o600); err != nil {
			t.Fatal(err)
		}
		invalidateAnnotationCache(cid)
	}
	// Stub DB file so getAntigravityDBPath() resolves a real path, and inject pure-Go rows matching
	// conversation_summaries.db raw_summary protobuf hints (f15.f12).
	fakeDBPath := filepath.Join(agDir, "conversation_summaries.db")
	if err := os.WriteFile(fakeDBPath, []byte("stub"), 0o600); err != nil {
		t.Fatal(err)
	}

	writeAnnotationPinned(cidPbtxtPinned, true)
	writeAnnotationPinned(cidUnpinned, false)

	origPureGo := readConversationSummariesPureGo
	nowStr := time.Now().UTC().Format(time.RFC3339Nano)
	readConversationSummariesPureGo = func(path string) ([]cockpit.PureConversationSummaryRow, error) {
		return []cockpit.PureConversationSummaryRow{
			{
				ConversationID:       cidDBPinned,
				Title:                "DB RawSummary Pinned",
				Preview:              "DB RawSummary Pinned",
				StepCount:            5,
				LastModifiedTime:     nowStr,
				Status:               "IDLE",
				HasAnnotationsPinned: true,
				AnnotationsPinned:    true,
			},
			{
				ConversationID:   cidPbtxtPinned,
				Title:            "Pbtxt Only Pinned",
				Preview:          "Pbtxt Only Pinned",
				StepCount:        5,
				LastModifiedTime: nowStr,
				Status:           "IDLE",
			},
			{
				ConversationID:       cidUnpinned,
				Title:                "Explicitly Unpinned",
				Preview:              "Explicitly Unpinned",
				StepCount:            5,
				LastModifiedTime:     nowStr,
				Status:               "IDLE",
				HasAnnotationsPinned: true,
				AnnotationsPinned:    false,
			},
		}, nil
	}
	localStoreMu.Lock()
	cachedSummariesMap = nil
	clear(cachedSummariesByPath)
	localStoreMu.Unlock()
	t.Cleanup(func() {
		readConversationSummariesPureGo = origPureGo
		localStoreMu.Lock()
		cachedSummariesMap = nil
		clear(cachedSummariesByPath)
		localStoreMu.Unlock()
		for _, cid := range []string{cidDBPinned, cidPbtxtPinned, cidUnpinned} {
			invalidateAnnotationCache(cid)
		}
	})

	// Simulate upstream offline / returning 503 during SwitchAccount IDE quit+relaunch.
	p := setupMockUpstreamProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	})

	pinnedMap, hdr := fetchPinnedMapFromProxy(t, p)
	if hdr.Get("X-Gateway-Fallback") != "sqlite" {
		t.Fatalf("expected X-Gateway-Fallback=sqlite, got %q", hdr.Get("X-Gateway-Fallback"))
	}
	if !pinnedMap[cidDBPinned] {
		t.Fatalf("expected cidDBPinned to preserve pinned=true from SQLite raw_summary; got %+v", pinnedMap)
	}
	if !pinnedMap[cidPbtxtPinned] {
		t.Fatalf("expected cidPbtxtPinned to preserve pinned=true from .pbtxt backfill during SQLite fallback; got %+v", pinnedMap)
	}
	if pinnedMap[cidUnpinned] {
		t.Fatalf("expected cidUnpinned to remain unpinned during SQLite fallback; got %+v", pinnedMap)
	}
}

func TestPinnedBackfill_RedTeam_DesktopDirectUnpinNeverDirtyBackfills(t *testing.T) {
	t.Run("ExplicitUpstreamFalseOverridesStalePbtxtCache", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)
		setActiveAntigravityDataDir("")
		defer setActiveAntigravityDataDir("")

		const cid = "81111111-1111-4111-8111-111111111111"
		agDir := filepath.Join(home, ".gemini", "antigravity")
		if err := os.MkdirAll(filepath.Join(agDir, "conversations"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(agDir, "conversations", cid+".db"), []byte("sqlite"), 0o600); err != nil {
			t.Fatal(err)
		}
		// Seed & warm annotationFieldsCache with stale pinned:true.
		writeAnnotationPinned(cid, true)
		if pinned, found := readAnnotationPinned(cid); !found || !pinned {
			t.Fatalf("precondition failed: expected pinned=true cached")
		}
		t.Cleanup(func() { invalidateAnnotationCache(cid) })

		nowStr := time.Now().UTC().Format(time.RFC3339Nano)
		p := setupMockUpstreamProxy(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
				_, _ = w.Write([]byte(fmt.Sprintf(
					`{"trajectorySummaries":{%q:{"annotations":{"title":"Unpinned","pinned":false},"summary":"Unpinned","stepCount":3,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q}}}`,
					cid, nowStr,
				)))
				return
			}
			_, _ = w.Write([]byte(`{}`))
		})

		pinnedMap, _ := fetchPinnedMapFromProxy(t, p)
		if pinnedMap[cid] {
			t.Fatalf("explicit upstream annotations.pinned=false MUST NOT be overridden by stale .pbtxt cache")
		}
	})

	t.Run("Proto3OmittedFalseLiveDeltaInvalidatesStalePbtxtCache", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)
		setActiveAntigravityDataDir("")
		defer setActiveAntigravityDataDir("")

		const cid = "82222222-2222-4222-8222-222222222222"
		agDir := filepath.Join(home, ".gemini", "antigravity")
		for _, sub := range []string{"annotations", "conversations"} {
			if err := os.MkdirAll(filepath.Join(agDir, sub), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(agDir, "conversations", cid+".db"), []byte("sqlite"), 0o600); err != nil {
			t.Fatal(err)
		}
		annPath := filepath.Join(agDir, "annotations", cid+".pbtxt")
		if err := os.WriteFile(annPath, []byte("title:\"Live Unpin\"  pinned:true\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		invalidateAnnotationCache(cid)
		t.Cleanup(func() { invalidateAnnotationCache(cid) })

		nowStr := time.Now().UTC().Format(time.RFC3339Nano)
		initialRaw := json.RawMessage(fmt.Sprintf(
			`{"annotations":{"title":"Live Unpin","pinned":true},"summary":"Live Unpin","stepCount":3,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q}`,
			nowStr,
		))
		unpinnedDeltaRaw := json.RawMessage(fmt.Sprintf(
			`{"annotations":{"title":"Live Unpin"},"summary":"Live Unpin","stepCount":3,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q}`,
			nowStr,
		))
		var unpinnedOnUpstream atomic.Bool
		upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
				cur := initialRaw
				if unpinnedOnUpstream.Load() {
					cur = unpinnedDeltaRaw
				}
				_, _ = w.Write([]byte(`{"trajectorySummaries":{"` + cid + `":` + string(cur) + `}}`))
				return
			}
			w.WriteHeader(http.StatusNotFound)
		}))
		defer upstream.Close()
		_, portStr, _ := net.SplitHostPort(upstream.Listener.Addr().String())
		port, _ := strconv.Atoi(portStr)
		token := "tok-live-delta"
		p := NewProxy(&stubDiscoverer{info: &inspector.InstanceInfo{
			Port:      port,
			CSRFToken: token,
			IsHealthy: true,
		}})
		defer p.Shutdown()

		// Stop any background stream spawned by NewProxy before seeding summariesHub deterministically.
		p.summariesHub.StopAll()
		_, hubCancel := context.WithCancel(context.Background())
		defer hubCancel()
		p.summariesHub.mu.Lock()
		p.summariesHub.port = port
		p.summariesHub.ready = true
		p.summariesHub.live = true
		p.summariesHub.keepAlive = true
		p.summariesHub.cancel = hubCancel
		p.summariesHub.entriesByBackend = map[string]map[string]json.RawMessage{
			backendTypeLocal: {cid: initialRaw},
		}
		p.summariesHub.rebuildMergedEntriesLocked()
		p.summariesHub.mu.Unlock()
		p.allTrajectories.mu.Lock()
		p.allTrajectories.forceFullReconcile = false
		p.allTrajectories.lastFullReconcilePort = port
		p.allTrajectories.lastFullReconcileAt = time.Now()
		p.allTrajectories.mu.Unlock()

		pinnedBefore, _ := fetchPinnedMapFromProxy(t, p)
		if !pinnedBefore[cid] {
			t.Fatalf("precondition failed: expected cid pinned=true before Desktop unpin; got %+v", pinnedBefore)
		}
		// Verify annotationFieldsCache now holds pinned:true within the 60s TTL.
		if cachedPinned, found := readAnnotationPinned(cid); !found || !cachedPinned {
			t.Fatalf("precondition failed: expected annotationFieldsCache pinned=true, got found=%v pinned=%v", found, cachedPinned)
		}

		// Simulate Desktop direct unpin (bypassing gateway & without cursor.go running):
		// 1) Language server rewrites .pbtxt with pinned:false (or omits pinned),
		// 2) JetboxSubscribeToSummaries emits a live delta where Proto3 omits "pinned".
		if err := os.WriteFile(annPath, []byte("title:\"Live Unpin\"  pinned:false\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		unpinnedOnUpstream.Store(true)
		if applied := p.applyReactiveSummaryUpdatesForBackendGen(port, token, backendTypeLocal, map[string]json.RawMessage{
			cid: unpinnedDeltaRaw,
		}, false, 0, false); !applied {
			t.Fatalf("expected live unpin delta to apply")
		}

		// Immediate next fetch MUST observe unpinned (no 60s stale annotationFieldsCache dirty backfill).
		pinnedAfter, _ := fetchPinnedMapFromProxy(t, p)
		if pinnedAfter[cid] {
			t.Fatalf("Desktop direct unpin with Proto3-omitted false MUST NOT dirty-backfill pinned=true from stale 60s cache")
		}
	})

	t.Run("CursorWatcherPropagatesDesktopDirectPinAndUnpin", func(t *testing.T) {
		ClearNewestAnnotationCache()
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)
		setActiveAntigravityDataDir("")
		defer setActiveAntigravityDataDir("")

		const cid = "83333333-3333-4333-8333-333333333333"
		agDir := filepath.Join(home, ".gemini", "antigravity")
		for _, sub := range []string{"annotations", "conversations", "brain/" + cid} {
			if err := os.MkdirAll(filepath.Join(agDir, sub), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(agDir, "conversations", cid+".db"), []byte("sqlite"), 0o600); err != nil {
			t.Fatal(err)
		}
		ClearExternallyEvictedCascade(cid)
		invalidateAnnotationCache(cid)
		t.Cleanup(func() {
			ClearExternallyEvictedCascade(cid)
			invalidateAnnotationCache(cid)
		})

		nowStr := time.Now().UTC().Format(time.RFC3339Nano)
		baseEntry := fmt.Sprintf(
			`{"annotations":{"title":"Desktop Watch Pin"},"summary":"Desktop Watch Pin","stepCount":3,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q}`,
			nowStr,
		)
		var upstreamEntryMu sync.RWMutex
		upstreamEntry := baseEntry

		upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
				upstreamEntryMu.RLock()
				e := upstreamEntry
				upstreamEntryMu.RUnlock()
				_, _ = w.Write([]byte(`{"trajectorySummaries":{"` + cid + `":` + e + `}}`))
				return
			}
			_, _ = w.Write([]byte(`{}`))
		}))
		defer upstream.Close()

		_, portStr, _ := net.SplitHostPort(upstream.Listener.Addr().String())
		port, _ := strconv.Atoi(portStr)
		p := NewProxy(&stubDiscoverer{info: &inspector.InstanceInfo{
			Port:      port,
			CSRFToken: "tok",
			IsHealthy: true,
		}})
		defer p.Shutdown()

		p.summariesHub.StopAll()
		_, hubCancel := context.WithCancel(context.Background())
		defer hubCancel()
		p.summariesHub.mu.Lock()
		p.summariesHub.port = port
		p.summariesHub.ready = true
		p.summariesHub.live = true
		p.summariesHub.keepAlive = true
		p.summariesHub.cancel = hubCancel
		p.summariesHub.entriesByBackend = map[string]map[string]json.RawMessage{
			backendTypeLocal: {cid: json.RawMessage(baseEntry)},
		}
		p.summariesHub.rebuildMergedEntriesLocked()
		p.summariesHub.mu.Unlock()

		// Warm perIDCache with unpinned state.
		if m, _ := fetchPinnedMapFromProxy(t, p); m[cid] {
			t.Fatalf("expected cid initially unpinned")
		}

		watchCtx, watchCancel := context.WithCancel(context.Background())
		defer watchCancel()
		go p.startDesktopFocusWatcherWithInterval(watchCtx, 30*time.Millisecond)
		time.Sleep(80 * time.Millisecond)

		annPath := filepath.Join(agDir, "annotations", cid+".pbtxt")
		// Desktop directly pins the conversation even during mobile anti-reflection suppression.
		p.SuppressDesktopFocus(2 * time.Second)
		if err := os.WriteFile(annPath, []byte("title:\"Desktop Watch Pin\"  pinned:true\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		mt1 := time.Now().Add(2 * time.Second)
		_ = os.Chtimes(annPath, mt1, mt1)

		waitPinned := func(want bool, desc string) {
			t.Helper()
			deadline := time.Now().Add(3 * time.Second)
			for time.Now().Before(deadline) {
				if m, _ := fetchPinnedMapFromProxy(t, p); m[cid] == want {
					return
				}
				time.Sleep(40 * time.Millisecond)
			}
			m, _ := fetchPinnedMapFromProxy(t, p)
			t.Fatalf("timed out waiting for %s (want pinned=%t, got %+v)", desc, want, m)
		}
		waitPinned(true, "Desktop direct pin via .pbtxt")

		// Now Desktop directly unpins (writing pinned:false to .pbtxt while upstream omits pinned).
		p.SuppressDesktopFocus(2 * time.Second)
		if err := os.WriteFile(annPath, []byte("title:\"Desktop Watch Pin\"  pinned:false\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		mt2 := mt1.Add(2 * time.Second)
		_ = os.Chtimes(annPath, mt2, mt2)

		waitPinned(false, "Desktop direct unpin via .pbtxt")
	})
}

func TestPinnedBackfill_PinnedConversationOrderDoesNotResurrectUnpinned(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("MGY_DATA_DIR", filepath.Join(home, ".multigravity"))
	setActiveAntigravityDataDir("")
	defer setActiveAntigravityDataDir("")

	const cid = "91111111-1111-4111-8111-111111111111"
	agDir := filepath.Join(home, ".gemini", "antigravity")
	if err := os.MkdirAll(filepath.Join(agDir, "conversations"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(agDir, "conversations", cid+".db"), []byte("sqlite"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeAnnotationPinned(cid, false)
	t.Cleanup(func() { invalidateAnnotationCache(cid) })

	nowStr := time.Now().UTC().Format(time.RFC3339Nano)
	p := setupMockUpstreamProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			_, _ = w.Write([]byte(fmt.Sprintf(
				`{"trajectorySummaries":{%q:{"annotations":{"title":"Stale Order"},"summary":"Stale Order","stepCount":2,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q}}}`,
				cid, nowStr,
			)))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	})

	// Put cid into PinnedConversationOrder (simulating historical display-order entry retained after Desktop unpin).
	order := []string{cid}
	if _, _, err := p.ApplyConversationOrderPatch(ConversationOrderPatch{
		PinnedConversationOrder: &order,
	}); err != nil {
		t.Fatalf("ApplyConversationOrderPatch: %v", err)
	}

	pinnedMap, _ := fetchPinnedMapFromProxy(t, p)
	if pinnedMap[cid] {
		t.Fatalf("PinnedConversationOrder is display-order only and MUST NOT resurrect unpinned conversation")
	}
}

func TestIsRawSummaryFresher_PromotesExplicitPinnedChangeEvenWithNewerViewTime(t *testing.T) {
	tMod := time.Date(2026, 12, 26, 1, 0, 0, 0, time.UTC).Format(time.RFC3339Nano)
	tViewOld := time.Date(2026, 12, 26, 0, 55, 0, 0, time.UTC).Format(time.RFC3339Nano)
	tViewNew := time.Date(2026, 12, 26, 1, 5, 0, 0, time.UTC).Format(time.RFC3339Nano)

	existingPinned := json.RawMessage(fmt.Sprintf(
		`{"summary":"Task","stepCount":5,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q,"annotations":{"pinned":true,"lastUserViewTime":%q,"markedAsUnread":false}}`,
		tMod, tViewNew,
	))
	candUnpinned := json.RawMessage(fmt.Sprintf(
		`{"summary":"Task","stepCount":5,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q,"annotations":{"pinned":false,"lastUserViewTime":%q}}`,
		tMod, tViewOld,
	))

	if !isRawSummaryFresher(candUnpinned, existingPinned) {
		t.Fatalf("expected explicit annotations.pinned=false to be considered fresher even when existing has newer lastUserViewTime")
	}
	merged := preserveRicherStreamFields(candUnpinned, existingPinned)
	if !bytes.Contains(merged, []byte(`"pinned":false`)) {
		t.Fatalf("expected merged summary to retain pinned=false, got %s", string(merged))
	}
	if !bytes.Contains(merged, []byte(tViewNew)) {
		t.Fatalf("expected merged summary to preserve strictly newer lastUserViewTime, got %s", string(merged))
	}

	// Candidate omitting annotations.pinned completely must NOT clobber existing pinned=true when existing has newer viewTime.
	candMissingPinned := json.RawMessage(fmt.Sprintf(
		`{"summary":"Task","stepCount":5,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q,"annotations":{"lastUserViewTime":%q}}`,
		tMod, tViewOld,
	))
	if isRawSummaryFresher(candMissingPinned, existingPinned) {
		t.Fatalf("candidate omitting annotations.pinned must not clobber existing pinned=true with newer viewTime")
	}
}

func TestPinnedBackfill_DualModeDirIsolation(t *testing.T) {
	home := t.TempDir()
	desktopRoot := filepath.Join(home, ".gemini", "antigravity")
	cliRoot := filepath.Join(home, ".gemini", "antigravity-cli")
	const cid = "a1111111-1111-4111-8111-111111111111"

	writeAnnotationPinnedInDir(cliRoot, cid, true)
	t.Cleanup(func() { invalidateAnnotationCache(cid) })

	if pinned, found := readAnnotationPinnedInDirs([]string{cliRoot}, cid); !found || !pinned {
		t.Fatalf("CLI dir readAnnotationPinnedInDirs = (%v, %v), want (true, true)", pinned, found)
	}
	if pinned, found := readAnnotationPinnedInDirs([]string{desktopRoot}, cid); found || pinned {
		t.Fatalf("Desktop dir must not see CLI pinned annotation: got (%v, %v)", pinned, found)
	}
}
