package notifier

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/proxy"
)

func newRetentionTestHarness(t *testing.T) (*PushDeviceStore, *LiveActivityDispatcher, *time.Time, *[]APNsLiveActivityRequest, *sync.Mutex) {
	t.Helper()
	var (
		mu       sync.Mutex
		requests []APNsLiveActivityRequest
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req APNsLiveActivityRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		mu.Lock()
		requests = append(requests, req)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(srv.Close)

	curTime := time.Date(2026, 12, 26, 16, 0, 0, 0, time.UTC)
	store, err := NewPushDeviceStore(filepath.Join(t.TempDir(), "push_devices.json"))
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}
	store.nowFunc = func() time.Time { return curTime }

	disp := NewLiveActivityDispatcher(NewAPNsRelayClient(srv.URL, store), true)
	disp.SetStartDelay(0)
	disp.reconcileLateTokenDelay = 0
	disp.nowFunc = func() time.Time { return curTime }
	t.Cleanup(disp.StopRetainedTimers)
	return store, disp, &curTime, &requests, &mu
}

func TestLiveActivityRetention_CompletedAndFailedAutoDismissAfterWindow(t *testing.T) {
	for _, finalStatus := range []string{"COMPLETED", "FAILED"} {
		t.Run(finalStatus, func(t *testing.T) {
			store, disp, curTime, requests, mu := newRetentionTestHarness(t)
			disp.SetCompletedRetention(60 * time.Millisecond)

			tok := sampleHexToken("9101")
			if err := store.UpsertLiveActivityToken("dev-1", "ios", "casc-ret", tok, "production"); err != nil {
				t.Fatalf("UpsertLiveActivityToken: %v", err)
			}

			disp.EndSession(context.Background(), "casc-ret", "Build App", finalStatus, 7)

			mu.Lock()
			if len(*requests) != 1 {
				mu.Unlock()
				t.Fatalf("expected 1 retained update immediately, got %d: %+v", len(*requests), *requests)
			}
			stage1 := (*requests)[0]
			mu.Unlock()

			if stage1.Event != "update" || stage1.Priority != 10 || stage1.ContentState.Status != finalStatus {
				t.Fatalf("unexpected stage1 payload: %+v", stage1)
			}
			wantStale := curTime.Add(60*time.Millisecond + liveActivityRetentionStaleGrace).Unix()
			if stage1.StaleDate != wantStale {
				t.Fatalf("stage1 StaleDate = %d, want %d", stage1.StaleDate, wantStale)
			}
			if !disp.IsRetained("casc-ret") {
				t.Fatal("expected cascade to be marked retained")
			}
			if _, ok := store.GetLiveActivityToken("dev-1", "casc-ret"); !ok {
				t.Fatal("expected update token to remain stored during retention")
			}

			deadline := time.Now().Add(2 * time.Second)
			for time.Now().Before(deadline) {
				mu.Lock()
				n := len(*requests)
				mu.Unlock()
				_, hasTok := store.GetLiveActivityToken("dev-1", "casc-ret")
				if n >= 2 && !disp.IsRetained("casc-ret") && !hasTok {
					break
				}
				time.Sleep(15 * time.Millisecond)
			}

			mu.Lock()
			defer mu.Unlock()
			if len(*requests) != 2 {
				t.Fatalf("expected stage2 end push after retention expiry, got %d: %+v", len(*requests), *requests)
			}
			stage2 := (*requests)[1]
			if stage2.Event != "end" || stage2.ContentState.Status != finalStatus || stage2.DismissalDate != curTime.Unix() {
				t.Fatalf("unexpected stage2 end payload: %+v", stage2)
			}
			if disp.IsRetained("casc-ret") {
				t.Fatal("expected retained flag cleared after timer expiry")
			}
			if _, ok := store.GetLiveActivityToken("dev-1", "casc-ret"); ok {
				t.Fatal("expected update token removed after stage2 end")
			}
		})
	}
}

func TestLiveActivityRetention_CancelledEndsImmediatelyWithoutRetention(t *testing.T) {
	store, disp, curTime, requests, mu := newRetentionTestHarness(t)
	disp.SetCompletedRetention(60 * time.Second)

	tok := sampleHexToken("9102")
	_ = store.UpsertLiveActivityToken("dev-1", "ios", "casc-cancel", tok, "production")

	disp.EndSession(context.Background(), "casc-cancel", "Stopped Run", "CANCELLED", 3)

	mu.Lock()
	defer mu.Unlock()
	if len(*requests) != 1 || (*requests)[0].Event != "end" || (*requests)[0].DismissalDate != curTime.Unix() {
		t.Fatalf("expected CANCELLED to send immediate end without retention, got %+v", *requests)
	}
	if disp.IsRetained("casc-cancel") {
		t.Fatal("CANCELLED must never enter retention")
	}
	if _, ok := store.GetLiveActivityToken("dev-1", "casc-cancel"); ok {
		t.Fatal("expected token removed immediately for CANCELLED")
	}
}

func TestLiveActivityRetention_ReadSyncDismissalRespectsTimestampAndNeverKillsRunning(t *testing.T) {
	store, disp, curTime, requests, mu := newRetentionTestHarness(t)
	disp.SetCompletedRetention(60 * time.Second)

	tokRun := sampleHexToken("9103")
	tokDone := sampleHexToken("9104")
	_ = store.UpsertLiveActivityToken("dev-1", "ios", "casc-run", tokRun, "production")
	_ = store.UpsertLiveActivityToken("dev-1", "ios", "casc-done", tokDone, "production")

	// 1. Active RUNNING session must NEVER be dismissed by OnCascadeRead / DismissRetainedSession.
	disp.SyncFromDetails(context.Background(), &proxy.TrajectoryDetails{
		CascadeID:  "casc-run",
		Title:      "Active Run",
		Status:     "CASCADE_RUN_STATUS_RUNNING",
		TotalSteps: 2,
	})
	if disp.DismissRetainedSession(context.Background(), "casc-run", *curTime) {
		t.Fatal("DismissRetainedSession must return false for an actively running session")
	}
	if _, ok := store.GetLiveActivityToken("dev-1", "casc-run"); !ok {
		t.Fatal("active running token must remain intact after read-sync")
	}

	// 2. COMPLETED session enters retention at curTime.
	disp.EndSession(context.Background(), "casc-done", "Done Run", "COMPLETED", 5)
	if !disp.IsRetained("casc-done") {
		t.Fatal("expected casc-done to be retained")
	}

	// 3. Stale read timestamp strictly older than completedAt - 2s must be IGNORED (e.g. desktop rename touching .pbtxt).
	staleRead := curTime.Add(-10 * time.Second)
	if disp.DismissRetainedSession(context.Background(), "casc-done", staleRead) {
		t.Fatal("stale read timestamp predating completion must not dismiss retained Live Activity")
	}
	if !disp.IsRetained("casc-done") {
		t.Fatal("expected casc-done to remain retained after stale read timestamp")
	}

	// 4. Fresh read timestamp (even within -1s same-second tolerance) immediately dismisses.
	sameSecRead := curTime.Add(-1 * time.Second)
	if !disp.DismissRetainedSession(context.Background(), "casc-done", sameSecRead) {
		t.Fatal("expected same-second read timestamp to dismiss retained Live Activity")
	}
	if disp.IsRetained("casc-done") {
		t.Fatal("expected casc-done retention cleared after read-sync dismissal")
	}
	if _, ok := store.GetLiveActivityToken("dev-1", "casc-done"); ok {
		t.Fatal("expected casc-done token removed after read-sync dismissal")
	}

	mu.Lock()
	defer mu.Unlock()
	var sawEnd bool
	for _, r := range *requests {
		if r.PushToken == tokDone && r.Event == "end" && r.DismissalDate == curTime.Unix() {
			sawEnd = true
		}
	}
	if !sawEnd {
		t.Fatalf("expected immediate end push for casc-done, got %+v", *requests)
	}
}

func TestLiveActivityRetention_SlotEvictionPrioritizesRetainedCompletedCards(t *testing.T) {
	store, disp, curTime, requests, mu := newRetentionTestHarness(t)
	disp.SetCompletedRetention(60 * time.Second)

	tokA := sampleHexToken("9201")
	tokB := sampleHexToken("9202")
	tokC := sampleHexToken("9203")
	tokD := sampleHexToken("9204")
	_ = store.UpsertLiveActivityToken("dev-1", "ios", "casc-A", tokA, "production")
	_ = store.UpsertLiveActivityToken("dev-1", "ios", "casc-B", tokB, "production")
	_ = store.UpsertLiveActivityToken("dev-1", "ios", "casc-C", tokC, "production")
	_ = store.UpsertLiveActivityToken("dev-1", "ios", "casc-D", tokD, "production")

	for _, cid := range []string{"casc-A", "casc-B", "casc-C"} {
		*curTime = curTime.Add(5 * time.Second)
		disp.SyncFromDetails(context.Background(), &proxy.TrajectoryDetails{
			CascadeID:  cid,
			Title:      cid,
			Status:     "CASCADE_RUN_STATUS_RUNNING",
			TotalSteps: 2,
		})
	}

	// Finish casc-B -> enters retained COMPLETED state (still occupies 1 of 3 slots).
	*curTime = curTime.Add(5 * time.Second)
	disp.EndSession(context.Background(), "casc-B", "casc-B", "COMPLETED", 4)
	if !disp.IsRetained("casc-B") {
		t.Fatal("expected casc-B to enter retention")
	}

	// New non-pending RUNNING task casc-D arrives -> MUST evict retained casc-B immediately!
	*curTime = curTime.Add(5 * time.Second)
	disp.SyncFromDetails(context.Background(), &proxy.TrajectoryDetails{
		CascadeID:  "casc-D",
		Title:      "casc-D",
		Status:     "CASCADE_RUN_STATUS_RUNNING",
		TotalSteps: 1,
	})

	if disp.IsRetained("casc-B") {
		t.Fatal("expected retained casc-B to be evicted when a new RUNNING task arrived")
	}
	if _, ok := store.GetLiveActivityToken("dev-1", "casc-B"); ok {
		t.Fatal("expected evicted casc-B token to be removed")
	}

	mu.Lock()
	defer mu.Unlock()
	var sawEvictEndB, sawUpdateD bool
	for _, r := range *requests {
		if r.PushToken == tokB && r.Event == "end" && r.DismissalDate == curTime.Unix() {
			sawEvictEndB = true
		}
		if r.PushToken == tokD && r.Event == "update" && r.ContentState.Status == "RUNNING" {
			sawUpdateD = true
		}
	}
	if !sawEvictEndB || !sawUpdateD {
		t.Fatalf("expected casc-B eviction end (%v) and casc-D running update (%v), reqs=%+v", sawEvictEndB, sawUpdateD, *requests)
	}
}

func TestLiveActivityRetention_NewTurnInSameConversationCancelsPendingEndTimer(t *testing.T) {
	store, disp, curTime, requests, mu := newRetentionTestHarness(t)
	disp.SetCompletedRetention(80 * time.Millisecond)

	tok := sampleHexToken("9301")
	_ = store.UpsertLiveActivityToken("dev-1", "ios", "casc-same", tok, "production")

	disp.SyncFromDetails(context.Background(), &proxy.TrajectoryDetails{
		CascadeID:  "casc-same",
		Title:      "Same Chat",
		Status:     "CASCADE_RUN_STATUS_RUNNING",
		TotalSteps: 3,
	})
	disp.EndSession(context.Background(), "casc-same", "Same Chat", "COMPLETED", 3)
	if !disp.IsRetained("casc-same") {
		t.Fatal("expected casc-same to be retained after Turn 1")
	}

	// Turn 2 starts after the 3s post-end debounce window, before the retention timer fires.
	*curTime = curTime.Add(5 * time.Second)
	disp.SyncFromDetails(context.Background(), &proxy.TrajectoryDetails{
		CascadeID:  "casc-same",
		Title:      "Same Chat",
		Status:     "CASCADE_RUN_STATUS_RUNNING",
		TotalSteps: 4,
	})
	if disp.IsRetained("casc-same") {
		t.Fatal("expected Turn 2 to cancel pending retention state")
	}

	// Wait past the original 80ms retention duration and confirm NO stale end push fires.
	time.Sleep(180 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()
	for _, r := range *requests {
		if r.Event == "end" {
			t.Fatalf("unexpected end push after Turn 2 superseded retention: %+v", *requests)
		}
	}
	if _, ok := store.GetLiveActivityToken("dev-1", "casc-same"); !ok {
		t.Fatal("expected casc-same token to stay active for Turn 2")
	}
}

func TestLiveActivityRetention_LateUpdateTokenJoinsActiveRetentionWindow(t *testing.T) {
	store, disp, curTime, requests, mu := newRetentionTestHarness(t)
	disp.SetCompletedRetention(60 * time.Second)

	tok1 := sampleHexToken("9401")
	tok2 := sampleHexToken("9402")
	_ = store.UpsertLiveActivityToken("dev-1", "ios", "casc-late-join", tok1, "production")

	disp.EndSession(context.Background(), "casc-late-join", "Multi Device", "COMPLETED", 9)

	// Device 2 uploads its update token 5 seconds into the active retention window.
	*curTime = curTime.Add(5 * time.Second)
	_ = store.UpsertLiveActivityToken("dev-2", "ios", "casc-late-join", tok2, "production")
	disp.ReconcileLateUpdateToken(context.Background(), "dev-2", "casc-late-join", tok2, nil, nil)

	mu.Lock()
	var sawDev2RetainedUpdate, sawDev2PrematureEnd bool
	for _, r := range *requests {
		if r.PushToken == tok2 && r.Event == "update" && r.ContentState.Status == "COMPLETED" {
			sawDev2RetainedUpdate = true
		}
		if r.PushToken == tok2 && r.Event == "end" {
			sawDev2PrematureEnd = true
		}
	}
	mu.Unlock()

	if !sawDev2RetainedUpdate || sawDev2PrematureEnd {
		t.Fatalf("expected dev-2 late token to join retained COMPLETED window without premature end, got update=%v end=%v", sawDev2RetainedUpdate, sawDev2PrematureEnd)
	}
	if _, ok := store.GetLiveActivityToken("dev-2", "casc-late-join"); !ok {
		t.Fatal("expected dev-2 token to remain stored until retention expires or read-sync dismisses")
	}

	// Read-sync dismisses BOTH dev-1 and dev-2 together.
	disp.DismissRetainedSession(context.Background(), "casc-late-join", *curTime)
	if _, ok := store.GetLiveActivityToken("dev-1", "casc-late-join"); ok {
		t.Fatal("expected dev-1 token cleared on read-sync")
	}
	if _, ok := store.GetLiveActivityToken("dev-2", "casc-late-join"); ok {
		t.Fatal("expected dev-2 token cleared on read-sync")
	}
}

func TestLiveActivityRetention_EnvOverrideAndClamping(t *testing.T) {
	t.Setenv("LIVE_ACTIVITY_COMPLETED_RETENTION_SEC", "")
	if got := defaultLiveActivityCompletedRetentionDuration(); got != 60*time.Second {
		t.Fatalf("default retention = %v, want 60s", got)
	}
	t.Setenv("LIVE_ACTIVITY_COMPLETED_RETENTION_SEC", "0")
	if got := defaultLiveActivityCompletedRetentionDuration(); got != 0 {
		t.Fatalf("zero retention = %v, want 0", got)
	}
	t.Setenv("LIVE_ACTIVITY_COMPLETED_RETENTION_SEC", "180")
	if got := defaultLiveActivityCompletedRetentionDuration(); got != 180*time.Second {
		t.Fatalf("180s retention = %v, want 180s", got)
	}
	t.Setenv("LIVE_ACTIVITY_COMPLETED_RETENTION_SEC", "9999")
	if got := defaultLiveActivityCompletedRetentionDuration(); got != liveActivityMaxCompletedRetention {
		t.Fatalf("clamped retention = %v, want %v", got, liveActivityMaxCompletedRetention)
	}
}

func TestExtractSummaryReadTime(t *testing.T) {
	ts := "2026-12-26T16:10:00Z"
	if got, ok := extractSummaryReadTime(map[string]interface{}{
		"annotations": map[string]interface{}{
			"lastUserViewTime": ts,
			"markedAsUnread":   false,
		},
	}); !ok || got.UTC().Format(time.RFC3339) != ts {
		t.Fatalf("expected parsed read time %s, got ok=%v t=%v", ts, ok, got)
	}

	if _, ok := extractSummaryReadTime(map[string]interface{}{
		"annotations": map[string]interface{}{
			"lastUserViewTime": ts,
			"markedAsUnread":   true,
		},
	}); ok {
		t.Fatal("markedAsUnread=true must not report a read time")
	}

	if _, ok := extractSummaryReadTime(map[string]interface{}{}); ok {
		t.Fatal("missing annotations must return ok=false")
	}
}
