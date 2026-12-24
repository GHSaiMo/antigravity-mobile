package notifier

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/proxy"
)

func TestPushDeviceStore_ActivityToken24hTTLAndMatchingRemoval(t *testing.T) {
	t.Run("upsert_prunes_expired_update_tokens_and_keeps_fresh", func(t *testing.T) {
		curTime := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
		store, err := NewPushDeviceStore("")
		if err != nil {
			t.Fatalf("NewPushDeviceStore: %v", err)
		}
		store.nowFunc = func() time.Time { return curTime }

		if err := store.UpsertLiveActivityToken("dev-1", "ios", "casc-old", sampleHexToken("1111"), "production"); err != nil {
			t.Fatalf("upsert old: %v", err)
		}

		// Advance past 24h TTL and upsert a fresh token on another cascade.
		curTime = curTime.Add(25 * time.Hour)
		if err := store.UpsertLiveActivityToken("dev-1", "ios", "casc-new", sampleHexToken("2222"), "production"); err != nil {
			t.Fatalf("upsert new: %v", err)
		}

		if _, ok := store.GetLiveActivityToken("dev-1", "casc-old"); ok {
			t.Fatal("expected expired casc-old token to be pruned on upsert")
		}
		if store.HasLiveActivityStateForCascade("casc-old") {
			t.Fatal("expected HasLiveActivityStateForCascade(casc-old) == false after prune")
		}
		got, ok := store.GetLiveActivityToken("dev-1", "casc-new")
		if !ok || got.Token != sampleHexToken("2222") {
			t.Fatalf("expected fresh casc-new token preserved, got ok=%v target=%+v", ok, got)
		}
	})

	t.Run("load_prunes_expired_tokens_and_persists_clean_file", func(t *testing.T) {
		storePath := filepath.Join(t.TempDir(), "push_devices.json")
		now := time.Now().UTC().Truncate(time.Second)
		seed := []*PushDeviceRecord{
			{
				DeviceID:              "dev-disk",
				Platform:              "ios",
				APNSEnv:               "production",
				LiveActivitiesEnabled: true,
				ActivityTokens: map[string]string{
					"casc-ancient": sampleHexToken("aaaa"),
					"casc-fresh":   sampleHexToken("bbbb"),
				},
				ActivityUpdatedAt: map[string]int64{
					"casc-ancient": now.Add(-30 * time.Hour).Unix(),
					"casc-fresh":   now.Add(-2 * time.Hour).Unix(),
				},
				ActivityStartedAt: map[string]int64{
					"casc-ancient-start": now.Add(-30 * time.Hour).Unix(),
				},
				UpdatedAt: now.Add(-2 * time.Hour),
			},
		}
		raw, err := json.MarshalIndent(seed, "", "  ")
		if err != nil {
			t.Fatalf("marshal seed: %v", err)
		}
		if err := os.WriteFile(storePath, raw, 0o600); err != nil {
			t.Fatalf("write seed: %v", err)
		}

		reloaded, err := NewPushDeviceStore(storePath)
		if err != nil {
			t.Fatalf("NewPushDeviceStore reload: %v", err)
		}
		if _, ok := reloaded.GetLiveActivityToken("dev-disk", "casc-ancient"); ok {
			t.Fatal("expected expired casc-ancient token to be pruned on load()")
		}
		if reloaded.HasLiveActivityStateForCascade("casc-ancient-start") {
			t.Fatal("expected expired ActivityStartedAt to be pruned on load()")
		}
		if _, ok := reloaded.GetLiveActivityToken("dev-disk", "casc-fresh"); !ok {
			t.Fatal("expected fresh casc-fresh token to survive load()")
		}

		// Verify pruned state was persisted back to disk.
		diskBytes, err := os.ReadFile(storePath)
		if err != nil {
			t.Fatalf("read persisted store: %v", err)
		}
		var persisted []*PushDeviceRecord
		if err := json.Unmarshal(diskBytes, &persisted); err != nil {
			t.Fatalf("unmarshal persisted store: %v", err)
		}
		if len(persisted) != 1 || persisted[0].ActivityTokens["casc-ancient"] != "" || persisted[0].ActivityTokens["casc-fresh"] == "" {
			t.Fatalf("expected persisted store to contain only fresh token, got %+v", persisted)
		}
	})

	t.Run("expired_token_skipped_so_push_to_start_succeeds_and_prune_method_cleans", func(t *testing.T) {
		curTime := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
		store, err := NewPushDeviceStore(filepath.Join(t.TempDir(), "push_devices.json"))
		if err != nil {
			t.Fatalf("NewPushDeviceStore: %v", err)
		}
		store.nowFunc = func() time.Time { return curTime }

		startTok := sampleHexToken("3333")
		oldUpdateTok := sampleHexToken("4444")
		if err := store.UpsertLiveActivityStartToken("dev-reuse", "ios", startTok, "production", nil); err != nil {
			t.Fatalf("upsert start token: %v", err)
		}
		if err := store.UpsertLiveActivityToken("dev-reuse", "ios", "casc-reuse", oldUpdateTok, "production"); err != nil {
			t.Fatalf("upsert update token: %v", err)
		}

		// Advance past 24h WITHOUT calling Upsert/Prune yet.
		curTime = curTime.Add(24*time.Hour + time.Minute)

		if _, ok := store.GetLiveActivityToken("dev-reuse", "casc-reuse"); ok {
			t.Fatal("expected GetLiveActivityToken to treat expired token as absent")
		}
		if store.HasLiveActivityStateForCascade("casc-reuse") {
			t.Fatal("expected HasLiveActivityStateForCascade to treat expired update token as absent")
		}

		// ListLiveActivityTargetsAt must skip expired update token and fall back to Push-to-Start!
		targets := store.ListLiveActivityTargetsAt("casc-reuse", true, curTime)
		if len(targets) != 1 || !targets[0].IsStart || targets[0].Token != startTok {
			t.Fatalf("expected fallback to Push-to-Start target when update token expired, got %+v", targets)
		}

		// Without Push-to-Start token, HasLiveActivityTargets should be false when only expired update tokens remain.
		storeNoStart, _ := NewPushDeviceStore("")
		t0 := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
		storeNoStart.nowFunc = func() time.Time { return t0 }
		_ = storeNoStart.UpsertLiveActivityToken("dev-only-upd", "ios", "casc-exp", sampleHexToken("5555"), "production")
		t0 = t0.Add(25 * time.Hour)
		if storeNoStart.HasLiveActivityTargets() {
			t.Fatal("expected HasLiveActivityTargets == false when only expired update tokens exist")
		}

		if pruned := store.PruneExpiredActivityTokens(); pruned != 1 {
			t.Fatalf("expected PruneExpiredActivityTokens() == 1, got %d", pruned)
		}
		if prunedAgain := store.PruneExpiredActivityTokens(); prunedAgain != 0 {
			t.Fatalf("expected second PruneExpiredActivityTokens() == 0, got %d", prunedAgain)
		}
	})

	t.Run("remove_if_match_protects_rotated_token", func(t *testing.T) {
		store, _ := NewPushDeviceStore("")
		tok1 := sampleHexToken("6666")
		tok2 := sampleHexToken("7777")
		_ = store.UpsertLiveActivityToken("dev-rot", "ios", "casc-rot", tok1, "production")
		_ = store.UpsertLiveActivityToken("dev-rot", "ios", "casc-rot", tok2, "production")

		if removed := store.RemoveLiveActivityTokenIfMatch("dev-rot", "casc-rot", tok1); removed {
			t.Fatal("expected RemoveLiveActivityTokenIfMatch with old token to return false")
		}
		got, ok := store.GetLiveActivityToken("dev-rot", "casc-rot")
		if !ok || got.Token != tok2 {
			t.Fatalf("expected rotated token tok2 to stay intact, got ok=%v target=%+v", ok, got)
		}

		if removed := store.RemoveLiveActivityTokenIfMatch("dev-rot", "casc-rot", tok2); !removed {
			t.Fatal("expected RemoveLiveActivityTokenIfMatch with current token to return true")
		}
		if _, ok := store.GetLiveActivityToken("dev-rot", "casc-rot"); ok {
			t.Fatal("expected token to be removed after matching RemoveLiveActivityTokenIfMatch")
		}
	})
}

func TestLiveActivityDispatcher_ReconcileLateUpdateToken(t *testing.T) {
	newTestHarness := func(t *testing.T, handler http.HandlerFunc) (*PushDeviceStore, *LiveActivityDispatcher, *time.Time, *[]APNsLiveActivityRequest, *sync.Mutex, func()) {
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
			if handler != nil {
				handler(w, r)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))
		}))

		curTime := time.Date(2026, 12, 24, 11, 0, 0, 0, time.UTC)
		store, err := NewPushDeviceStore(filepath.Join(t.TempDir(), "push_devices.json"))
		if err != nil {
			t.Fatalf("NewPushDeviceStore: %v", err)
		}
		store.nowFunc = func() time.Time { return curTime }

		disp := NewLiveActivityDispatcher(NewAPNsRelayClient(srv.URL, store), true)
		disp.SetStartDelay(0)
		disp.reconcileLateTokenDelay = 0
		disp.nowFunc = func() time.Time { return curTime }

		return store, disp, &curTime, &requests, &mu, srv.Close
	}

	t.Run("ends_terminal_local_cascade_and_removes_token", func(t *testing.T) {
		store, disp, curTime, requests, mu, cleanup := newTestHarness(t, nil)
		defer cleanup()

		tok := sampleHexToken("1001")
		_ = store.UpsertLiveActivityToken("dev-1", "ios", "casc-done", tok, "production")

		disp.ReconcileLateUpdateToken(
			context.Background(),
			"dev-1",
			"casc-done",
			tok,
			func(id string) (*proxy.TrajectoryDetails, error) {
				return &proxy.TrajectoryDetails{
					CascadeID:  id,
					Title:      "Completed Session",
					Status:     "CASCADE_RUN_STATUS_IDLE",
					TotalSteps: 48,
				}, nil
			},
			func(string) bool { return false },
		)

		mu.Lock()
		defer mu.Unlock()
		if len(*requests) != 1 {
			t.Fatalf("expected 1 APNs end push, got %d: %+v", len(*requests), *requests)
		}
		req := (*requests)[0]
		if req.Event != "end" || req.PushToken != tok || req.ContentState.Status != "COMPLETED" || req.DismissalDate != curTime.Unix() {
			t.Fatalf("unexpected end push payload: %+v", req)
		}
		if _, ok := store.GetLiveActivityToken("dev-1", "casc-done"); ok {
			t.Fatal("expected late token to be removed after successful end push")
		}
	})

	t.Run("keeps_active_running_waiting_pending_turn2_and_unindexed_cascades", func(t *testing.T) {
		store, disp, _, requests, mu, cleanup := newTestHarness(t, nil)
		defer cleanup()

		tokRun := sampleHexToken("2001")
		tokWait := sampleHexToken("2002")
		tokPending := sampleHexToken("2003")
		tokUnindexed := sampleHexToken("2004")
		tokTurn2 := sampleHexToken("2005")

		_ = store.UpsertLiveActivityToken("dev-1", "ios", "casc-run", tokRun, "production")
		_ = store.UpsertLiveActivityToken("dev-1", "ios", "casc-wait", tokWait, "production")
		_ = store.UpsertLiveActivityToken("dev-1", "ios", "casc-pending", tokPending, "production")
		_ = store.UpsertLiveActivityToken("dev-1", "ios", "casc-unindexed", tokUnindexed, "production")
		_ = store.UpsertLiveActivityToken("dev-1", "ios", "casc-turn2", tokTurn2, "production")

		// 1. Active RUNNING cascade
		disp.ReconcileLateUpdateToken(context.Background(), "dev-1", "casc-run", tokRun,
			func(id string) (*proxy.TrajectoryDetails, error) {
				return &proxy.TrajectoryDetails{CascadeID: id, Status: "CASCADE_RUN_STATUS_RUNNING", TotalSteps: 10}, nil
			}, nil)

		// 2. WAITING_APPROVAL cascade (CanProceed)
		disp.ReconcileLateUpdateToken(context.Background(), "dev-1", "casc-wait", tokWait,
			func(id string) (*proxy.TrajectoryDetails, error) {
				return &proxy.TrajectoryDetails{CascadeID: id, Status: "CASCADE_RUN_STATUS_IDLE", CanProceed: true, TotalSteps: 10}, nil
			}, nil)

		// 3. Pending immediate message queued for Turn 2
		disp.ReconcileLateUpdateToken(context.Background(), "dev-1", "casc-pending", tokPending,
			func(id string) (*proxy.TrajectoryDetails, error) {
				return &proxy.TrajectoryDetails{CascadeID: id, Status: "CASCADE_RUN_STATUS_IDLE", TotalSteps: 10}, nil
			}, func(string) bool { return true })

		// 4. Unindexed new cascade (nil details, no endedMeta)
		disp.ReconcileLateUpdateToken(context.Background(), "dev-1", "casc-unindexed", tokUnindexed,
			func(string) (*proxy.TrajectoryDetails, error) { return nil, errors.New("not found") }, nil)

		// 5. Active track in dispatcher (Turn 2 active even if details transiently look idle)
		disp.SyncFromDetails(context.Background(), &proxy.TrajectoryDetails{
			CascadeID: "casc-turn2", Title: "Turn 2", Status: "CASCADE_RUN_STATUS_RUNNING", TotalSteps: 2,
		})
		mu.Lock()
		sentBeforeTurn2Reconcile := len(*requests)
		mu.Unlock()
		disp.ReconcileLateUpdateToken(context.Background(), "dev-1", "casc-turn2", tokTurn2,
			func(id string) (*proxy.TrajectoryDetails, error) {
				return &proxy.TrajectoryDetails{CascadeID: id, Status: "CASCADE_RUN_STATUS_IDLE", TotalSteps: 2}, nil
			}, nil)

		mu.Lock()
		defer mu.Unlock()
		if len(*requests) != sentBeforeTurn2Reconcile {
			t.Fatalf("expected 0 reconcile end pushes for active/protected cascades, got %+v", (*requests)[sentBeforeTurn2Reconcile:])
		}
		for cid, tok := range map[string]string{
			"casc-run":       tokRun,
			"casc-wait":      tokWait,
			"casc-pending":   tokPending,
			"casc-unindexed": tokUnindexed,
			"casc-turn2":     tokTurn2,
		} {
			got, ok := store.GetLiveActivityToken("dev-1", cid)
			if !ok || got.Token != tok {
				t.Fatalf("expected token for %s to remain intact, got ok=%v", cid, ok)
			}
		}
	})

	t.Run("hub_recently_ended_fallback_ends_background_device_and_protects_foreground_and_turn2", func(t *testing.T) {
		store, disp, curTime, requests, mu, cleanup := newTestHarness(t, nil)
		defer cleanup()

		// Need at least one target so disp.IsActive() is true during EndSession.
		_ = store.UpsertLiveActivityStartToken("dev-bg", "ios", sampleHexToken("3000"), "production", nil)

		var fgDevices sync.Map
		disp.SetActiveDeviceChecker(func(deviceID string) bool {
			_, ok := fgDevices.Load(deviceID)
			return ok
		})

		// EndSession records endedMeta for casc-hub (no update token yet!).
		disp.EndSession(context.Background(), "casc-hub", "Remote Build", "COMPLETED", 18)

		// Foreground device must be protected even with endedMeta.
		tokFG := sampleHexToken("3001")
		_ = store.UpsertLiveActivityToken("dev-fg", "ios", "casc-hub", tokFG, "production")
		fgDevices.Store("dev-fg", true)
		disp.ReconcileLateUpdateToken(context.Background(), "dev-fg", "casc-hub", tokFG,
			func(string) (*proxy.TrajectoryDetails, error) { return nil, errors.New("remote node") }, nil)

		if _, ok := store.GetLiveActivityToken("dev-fg", "casc-hub"); !ok {
			t.Fatal("expected foreground device token to be protected on Hub fallback")
		}

		// Background device receives immediate APNs "end" via endedMeta fallback.
		*curTime = curTime.Add(2 * time.Minute)
		tokBG := sampleHexToken("3002")
		_ = store.UpsertLiveActivityToken("dev-bg", "ios", "casc-hub", tokBG, "production")
		disp.ReconcileLateUpdateToken(context.Background(), "dev-bg", "casc-hub", tokBG,
			func(string) (*proxy.TrajectoryDetails, error) { return nil, errors.New("remote node") }, nil)

		mu.Lock()
		if len(*requests) != 1 || (*requests)[0].Event != "end" || (*requests)[0].PushToken != tokBG {
			mu.Unlock()
			t.Fatalf("expected 1 end push for background Hub device, got %+v", *requests)
		}
		mu.Unlock()
		if _, ok := store.GetLiveActivityToken("dev-bg", "casc-hub"); ok {
			t.Fatal("expected background Hub token to be removed after end push")
		}

		// Expired endedMeta (>= 10m) must NOT falsely end a remote cascade.
		*curTime = curTime.Add(15 * time.Minute)
		tokOldMeta := sampleHexToken("3003")
		_ = store.UpsertLiveActivityToken("dev-bg", "ios", "casc-hub", tokOldMeta, "production")
		disp.ReconcileLateUpdateToken(context.Background(), "dev-bg", "casc-hub", tokOldMeta,
			func(string) (*proxy.TrajectoryDetails, error) { return nil, errors.New("remote node") }, nil)
		if _, ok := store.GetLiveActivityToken("dev-bg", "casc-hub"); !ok {
			t.Fatal("expected expired endedMeta (>= 10m) NOT to end remote cascade")
		}

		// New active syncFromDetails clears endedMeta so a fresh Turn 2 cannot be falsely ended.
		*curTime = curTime.Add(1 * time.Minute)
		disp.EndSession(context.Background(), "casc-turn2-clear", "Turn 1", "COMPLETED", 5)
		*curTime = curTime.Add(5 * time.Second)
		disp.SyncFromDetails(context.Background(), &proxy.TrajectoryDetails{
			CascadeID: "casc-turn2-clear", Title: "Turn 2", Status: "CASCADE_RUN_STATUS_RUNNING", TotalSteps: 6,
		})
		disp.mu.Lock()
		_, hasMeta := disp.endedMeta["casc-turn2-clear"]
		disp.mu.Unlock()
		if hasMeta {
			t.Fatal("expected active syncFromDetails to clear endedMeta for casc-turn2-clear")
		}
	})

	t.Run("cancelled_context_during_grace_delay_exits_without_sending", func(t *testing.T) {
		store, disp, _, requests, mu, cleanup := newTestHarness(t, nil)
		defer cleanup()

		disp.reconcileLateTokenDelay = 5 * time.Second
		tok := sampleHexToken("3099")
		_ = store.UpsertLiveActivityToken("dev-cancel", "ios", "casc-cancel", tok, "production")

		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		disp.ReconcileLateUpdateToken(ctx, "dev-cancel", "casc-cancel", tok,
			func(id string) (*proxy.TrajectoryDetails, error) {
				t.Error("fetchDetails must not be called when ctx is cancelled during grace wait")
				return &proxy.TrajectoryDetails{CascadeID: id, Status: "CASCADE_RUN_STATUS_IDLE", TotalSteps: 2}, nil
			}, nil)

		mu.Lock()
		defer mu.Unlock()
		if len(*requests) != 0 {
			t.Fatalf("expected 0 requests on cancelled context, got %d", len(*requests))
		}
		if _, ok := store.GetLiveActivityToken("dev-cancel", "casc-cancel"); !ok {
			t.Fatal("expected token to remain untouched when context was cancelled")
		}
	})

	t.Run("concurrent_duplicate_calls_send_only_one_end_push", func(t *testing.T) {
		store, disp, _, requests, mu, cleanup := newTestHarness(t, nil)
		defer cleanup()

		tok := sampleHexToken("4001")
		_ = store.UpsertLiveActivityToken("dev-dup", "ios", "casc-dup", tok, "production")

		var wg sync.WaitGroup
		for i := 0; i < 6; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				disp.ReconcileLateUpdateToken(context.Background(), "dev-dup", "casc-dup", tok,
					func(id string) (*proxy.TrajectoryDetails, error) {
						return &proxy.TrajectoryDetails{CascadeID: id, Title: "Dup", Status: "CASCADE_RUN_STATUS_IDLE", TotalSteps: 4}, nil
					}, nil)
			}()
		}
		wg.Wait()

		mu.Lock()
		defer mu.Unlock()
		if len(*requests) != 1 {
			t.Fatalf("expected exactly 1 end push across concurrent duplicate reconciles, got %d", len(*requests))
		}
	})

	t.Run("transient_5xx_keeps_token_and_deterministic_4xx_clears_matching_token", func(t *testing.T) {
		// 502 keeps token
		store502, disp502, _, _, _, cleanup502 := newTestHarness(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`{"ok":false,"error":"temporary outage"}`))
		})
		defer cleanup502()

		tok502 := sampleHexToken("5001")
		_ = store502.UpsertLiveActivityToken("dev-502", "ios", "casc-502", tok502, "production")
		disp502.ReconcileLateUpdateToken(context.Background(), "dev-502", "casc-502", tok502,
			func(id string) (*proxy.TrajectoryDetails, error) {
				return &proxy.TrajectoryDetails{CascadeID: id, Status: "CASCADE_RUN_STATUS_IDLE", TotalSteps: 3}, nil
			}, nil)
		if _, ok := store502.GetLiveActivityToken("dev-502", "casc-502"); !ok {
			t.Fatal("expected transient 502 failure to keep token for later cleanup")
		}

		// 400 clears matching token
		store400, disp400, _, _, _, cleanup400 := newTestHarness(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"ok":false,"error":"bad token"}`))
		})
		defer cleanup400()

		tok400 := sampleHexToken("5002")
		_ = store400.UpsertLiveActivityToken("dev-400", "ios", "casc-400", tok400, "production")
		disp400.ReconcileLateUpdateToken(context.Background(), "dev-400", "casc-400", tok400,
			func(id string) (*proxy.TrajectoryDetails, error) {
				return &proxy.TrajectoryDetails{CascadeID: id, Status: "CASCADE_RUN_STATUS_IDLE", TotalSteps: 3}, nil
			}, nil)
		if _, ok := store400.GetLiveActivityToken("dev-400", "casc-400"); ok {
			t.Fatal("expected deterministic 400 failure to clear stale token")
		}
	})

	t.Run("cleanup_stale_tracks_prunes_ended_meta_and_expired_store_tokens", func(t *testing.T) {
		store, disp, curTime, _, _, cleanup := newTestHarness(t, nil)
		defer cleanup()

		_ = store.UpsertLiveActivityStartToken("dev-clean", "ios", sampleHexToken("6000"), "production", nil)
		_ = store.UpsertLiveActivityToken("dev-clean", "ios", "casc-exp", sampleHexToken("6001"), "production")
		disp.EndSession(context.Background(), "casc-meta", "Old", "COMPLETED", 2)

		*curTime = curTime.Add(25 * time.Hour)
		disp.CleanupStaleTracks(4 * time.Hour)

		disp.mu.Lock()
		_, hasMeta := disp.endedMeta["casc-meta"]
		disp.mu.Unlock()
		if hasMeta {
			t.Fatal("expected CleanupStaleTracks to prune expired endedMeta")
		}
		if _, ok := store.GetLiveActivityToken("dev-clean", "casc-exp"); ok {
			t.Fatal("expected CleanupStaleTracks to prune expired store activity tokens")
		}
	})

	t.Run("local_reconcile_protects_foreground_device_and_running_subagent_or_swarm", func(t *testing.T) {
		store, disp, _, requests, mu, cleanup := newTestHarness(t, nil)
		defer cleanup()

		var fgDevices sync.Map
		disp.SetActiveDeviceChecker(func(deviceID string) bool {
			_, ok := fgDevices.Load(deviceID)
			return ok
		})

		// 1. Active foreground device must NOT be ended via late-token reconcile even if local details transiently report IDLE.
		tokFG := sampleHexToken("7001")
		_ = store.UpsertLiveActivityToken("dev-fg-local", "ios", "casc-fg-local", tokFG, "production")
		fgDevices.Store("dev-fg-local", true)
		fetchCalled := false
		disp.ReconcileLateUpdateToken(context.Background(), "dev-fg-local", "casc-fg-local", tokFG,
			func(id string) (*proxy.TrajectoryDetails, error) {
				fetchCalled = true
				return &proxy.TrajectoryDetails{CascadeID: id, Status: "CASCADE_RUN_STATUS_IDLE", TotalSteps: 8}, nil
			}, nil)
		if fetchCalled {
			t.Fatal("expected foreground device reconcile to skip upstream fetchDetails")
		}
		if _, ok := store.GetLiveActivityToken("dev-fg-local", "casc-fg-local"); !ok {
			t.Fatal("expected foreground device token to stay intact on local path")
		}

		// 2. Background device whose cascade has active subagents/Swarm (HasRunningSubagents=true while parent is IDLE) must NOT be ended.
		tokSub := sampleHexToken("7002")
		_ = store.UpsertLiveActivityToken("dev-bg-sub", "ios", "casc-sub", tokSub, "production")
		disp.ReconcileLateUpdateToken(context.Background(), "dev-bg-sub", "casc-sub", tokSub,
			func(id string) (*proxy.TrajectoryDetails, error) {
				return &proxy.TrajectoryDetails{
					CascadeID:           id,
					Status:              "CASCADE_RUN_STATUS_IDLE",
					HasRunningSubagents: true,
					TotalSteps:          12,
				}, nil
			}, nil)
		if _, ok := store.GetLiveActivityToken("dev-bg-sub", "casc-sub"); !ok {
			t.Fatal("expected cascade with active subagent/Swarm to stay intact")
		}

		mu.Lock()
		defer mu.Unlock()
		if len(*requests) != 0 {
			t.Fatalf("expected 0 APNs end pushes for foreground or subagent-active cascades, got %+v", *requests)
		}
	})

	t.Run("send_live_activity_410_preserves_rotated_update_token", func(t *testing.T) {
		var (
			rotatedOnce sync.Once
			storeRef    *PushDeviceStore
		)
		tokOld := sampleHexToken("8001")
		tokNew := sampleHexToken("8002")

		store, disp, _, _, _, cleanup := newTestHarness(t, func(w http.ResponseWriter, r *http.Request) {
			rotatedOnce.Do(func() {
				_ = storeRef.UpsertLiveActivityToken("dev-410", "ios", "casc-410", tokNew, "production")
			})
			w.WriteHeader(http.StatusGone)
			_, _ = w.Write([]byte(`{"ok":false,"status":410,"reason":"Unregistered","unregistered":true}`))
		})
		defer cleanup()
		storeRef = store

		_ = store.UpsertLiveActivityToken("dev-410", "ios", "casc-410", tokOld, "production")
		err := disp.client.SendLiveActivity(context.Background(), APNsLiveActivityTarget{
			DeviceID:  "dev-410",
			CascadeID: "casc-410",
			Token:     tokOld,
			Env:       "production",
		}, APNsLiveActivityRequest{
			Event:    "end",
			Priority: 10,
		})
		if !errors.Is(err, errAPNsTokenUnregistered) {
			t.Fatalf("expected errAPNsTokenUnregistered, got %v", err)
		}
		got, ok := store.GetLiveActivityToken("dev-410", "casc-410")
		if !ok || got.Token != tokNew {
			t.Fatalf("expected rotated token %s to survive 410 for old token, got ok=%v target=%+v", tokNew, ok, got)
		}
	})

	t.Run("list_targets_preserves_store_clock_for_update_ttl_and_expires_started_at", func(t *testing.T) {
		t0 := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
		store, err := NewPushDeviceStore("")
		if err != nil {
			t.Fatalf("NewPushDeviceStore: %v", err)
		}
		store.nowFunc = func() time.Time { return t0 }

		startTok := sampleHexToken("9001")
		updTok := sampleHexToken("9002")
		_ = store.UpsertLiveActivityStartToken("dev-clk", "ios", startTok, "production", nil)
		_ = store.UpsertLiveActivityToken("dev-clk", "ios", "casc-clk", updTok, "production")

		// A caller passing a synthetic future clock must not falsely expire a fresh update token stamped by store.nowFunc.
		future := t0.Add(25 * time.Hour)
		targets := store.ListLiveActivityTargetsAt("casc-clk", true, future)
		if len(targets) != 1 || targets[0].IsStart || targets[0].Token != updTok {
			t.Fatalf("expected fresh update token to remain valid under store clock, got %+v", targets)
		}

		// Once store.nowFunc advances past 24h, ListLiveActivityTargets skips the expired update token and falls back to start.
		store.MarkLiveActivityStarted("dev-clk", "casc-start-old", t0)
		store.nowFunc = func() time.Time { return future }
		targetsAfterTTL := store.ListLiveActivityTargets("casc-clk", true)
		if len(targetsAfterTTL) != 1 || !targetsAfterTTL[0].IsStart || targetsAfterTTL[0].Token != startTok {
			t.Fatalf("expected ListLiveActivityTargets to fall back to start token after 24h TTL, got %+v", targetsAfterTTL)
		}
		if store.HasLiveActivityStateForCascade("casc-start-old") {
			t.Fatal("expected HasLiveActivityStateForCascade to ignore expired >24h ActivityStartedAt")
		}
	})

	t.Run("schedule_reconcile_coalesces_duplicate_registrations", func(t *testing.T) {
		store, disp, _, requests, mu, cleanup := newTestHarness(t, nil)
		defer cleanup()

		disp.reconcileLateTokenDelay = 40 * time.Millisecond
		tok1 := sampleHexToken("9101")
		tok2 := sampleHexToken("9102")
		_ = store.UpsertLiveActivityToken("dev-sched", "ios", "casc-sched", tok1, "production")

		doneCh := make(chan struct{}, 2)
		disp.ScheduleReconcileLateUpdateToken(context.Background(), "dev-sched", "casc-sched", tok1,
			func(_ context.Context, id string) (*proxy.TrajectoryDetails, error) {
				return &proxy.TrajectoryDetails{CascadeID: id, Status: "CASCADE_RUN_STATUS_IDLE", TotalSteps: 4}, nil
			}, nil)

		// Immediately supersede with tok2 before the first delay elapses.
		_ = store.UpsertLiveActivityToken("dev-sched", "ios", "casc-sched", tok2, "production")
		disp.ScheduleReconcileLateUpdateToken(context.Background(), "dev-sched", "casc-sched", tok2,
			func(_ context.Context, id string) (*proxy.TrajectoryDetails, error) {
				doneCh <- struct{}{}
				return &proxy.TrajectoryDetails{CascadeID: id, Status: "CASCADE_RUN_STATUS_IDLE", TotalSteps: 4}, nil
			}, nil)

		select {
		case <-doneCh:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for scheduled reconcile")
		}
		// Wait briefly for sendEndToSingleTarget to finish.
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if _, ok := store.GetLiveActivityToken("dev-sched", "casc-sched"); !ok {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}

		mu.Lock()
		defer mu.Unlock()
		if len(*requests) != 1 || (*requests)[0].PushToken != tok2 {
			t.Fatalf("expected exactly 1 coalesced end push for latest token tok2, got %+v", *requests)
		}
	})
}

func TestLiveActivityEndSessionPreservesRotatedTokenDuringInFlightEnd(t *testing.T) {
	cases := []struct {
		name       string
		statusCode int
		respBody   string
		attempts   int
	}{
		{
			name:       "end_success_preserves_rotated_token",
			statusCode: http.StatusOK,
			respBody:   `{"ok":true,"status":200}`,
			attempts:   1,
		},
		{
			name:       "end_4xx_preserves_rotated_token",
			statusCode: http.StatusBadRequest,
			respBody:   `{"ok":false,"status":400,"reason":"BadCollapseId"}`,
			attempts:   1,
		},
		{
			name:       "end_transient_exhausted_preserves_rotated_token",
			statusCode: http.StatusInternalServerError,
			respBody:   `{"ok":false,"status":500,"error":"relay down"}`,
			attempts:   liveActivityEndMaxTransientRetries,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store, err := NewPushDeviceStore("")
			if err != nil {
				t.Fatalf("NewPushDeviceStore: %v", err)
			}
			oldTok := sampleHexToken("aa01")
			newTok := sampleHexToken("bb02")
			if err := store.UpsertLiveActivityToken("dev-rot-end", "ios", "casc-rot-end", oldTok, "production"); err != nil {
				t.Fatalf("UpsertLiveActivityToken oldTok: %v", err)
			}

			var rotated atomic.Bool
			var reqCount atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				// On the final attempt (when EndSession is about to clear the token), simulate
				// a concurrent iOS client rotating/re-registering a brand-new Live Activity token.
				n := int(reqCount.Add(1))
				shouldRotate := tc.attempts == 1 || n >= tc.attempts*2-1
				if shouldRotate && rotated.CompareAndSwap(false, true) {
					_ = store.UpsertLiveActivityToken("dev-rot-end", "ios", "casc-rot-end", newTok, "production")
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.statusCode)
				_, _ = w.Write([]byte(tc.respBody))
			}))
			defer srv.Close()

			client := NewAPNsRelayClient(srv.URL, store)
			disp := NewLiveActivityDispatcher(client, true)
			curNow := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
			disp.nowFunc = func() time.Time { return curNow }

			for i := 0; i < tc.attempts; i++ {
				disp.EndSession(context.Background(), "casc-rot-end", "Rotate Test", "COMPLETED", 5)
				curNow = curNow.Add(10 * time.Minute)
			}

			got, ok := store.GetLiveActivityToken("dev-rot-end", "casc-rot-end")
			if !ok || got.Token != newTok {
				t.Fatalf("expected newly rotated token %q to survive in-flight EndSession of old token, got ok=%v tok=%q", newTok, ok, got.Token)
			}
		})
	}
}

func TestScheduleReconcileLateUpdateToken_CleansReconcileGenWithoutABARace(t *testing.T) {
	store, err := NewPushDeviceStore("")
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"status":200}`))
	}))
	defer srv.Close()

	client := NewAPNsRelayClient(srv.URL, store)
	disp := NewLiveActivityDispatcher(client, true)
	disp.reconcileLateTokenDelay = 0

	// 1. Reconcile multiple distinct cascades and verify reconcileGen / reconcileCancel both drain to 0.
	for i := 0; i < 5; i++ {
		cid := "casc-clean-" + string(rune('a'+i))
		tok := sampleHexToken("c0" + string(rune('0'+i)))
		_ = store.UpsertLiveActivityToken("dev-clean", "ios", cid, tok, "production")
		done := make(chan struct{})
		disp.ScheduleReconcileLateUpdateToken(context.Background(), "dev-clean", cid, tok,
			func(_ context.Context, id string) (*proxy.TrajectoryDetails, error) {
				defer close(done)
				return &proxy.TrajectoryDetails{CascadeID: id, Status: "CASCADE_RUN_STATUS_IDLE", TotalSteps: 2}, nil
			}, nil)
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for reconcile %s", cid)
		}
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		disp.reconcileMu.Lock()
		nCancel := len(disp.reconcileCancel)
		nGen := len(disp.reconcileGen)
		disp.reconcileMu.Unlock()
		if nCancel == 0 && nGen == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	disp.reconcileMu.Lock()
	nCancel := len(disp.reconcileCancel)
	nGen := len(disp.reconcileGen)
	disp.reconcileMu.Unlock()
	if nCancel != 0 || nGen != 0 {
		t.Fatalf("expected reconcileCancel and reconcileGen to drain to 0, got cancel=%d gen=%d", nCancel, nGen)
	}

	// 2. ABA safety: G1 stalls inside fetchDetails (ignoring ctx cancel until released),
	// G2 supersedes G1 and finishes cleanly (deleting map entry), G3 starts for the same key,
	// and THEN G1 unblocks and exits. G1 MUST NOT delete G3's active reconcileCancel/reconcileGen.
	tok1 := sampleHexToken("d101")
	tok2 := sampleHexToken("d202")
	tok3 := sampleHexToken("d303")
	const key = "dev-aba\x00casc-aba"
	_ = store.UpsertLiveActivityToken("dev-aba", "ios", "casc-aba", tok1, "production")

	g1Entered := make(chan struct{})
	g1Release := make(chan struct{})
	disp.ScheduleReconcileLateUpdateToken(context.Background(), "dev-aba", "casc-aba", tok1,
		func(_ context.Context, id string) (*proxy.TrajectoryDetails, error) {
			close(g1Entered)
			<-g1Release
			return nil, errors.New("canceled")
		}, nil)
	<-g1Entered

	g2Done := make(chan struct{})
	_ = store.UpsertLiveActivityToken("dev-aba", "ios", "casc-aba", tok2, "production")
	disp.ScheduleReconcileLateUpdateToken(context.Background(), "dev-aba", "casc-aba", tok2,
		func(_ context.Context, id string) (*proxy.TrajectoryDetails, error) {
			defer close(g2Done)
			return &proxy.TrajectoryDetails{CascadeID: id, Status: "CASCADE_RUN_STATUS_IDLE", TotalSteps: 1}, nil
		}, nil)
	<-g2Done

	// Wait for G2's defer to clear the map entry while G1 is still blocked.
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		disp.reconcileMu.Lock()
		_, hasKey := disp.reconcileCancel[key]
		disp.reconcileMu.Unlock()
		if !hasKey {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	// Start G3 for the same key and hold it inside fetchDetails.
	g3Entered := make(chan struct{})
	g3Release := make(chan struct{})
	_ = store.UpsertLiveActivityToken("dev-aba", "ios", "casc-aba", tok3, "production")
	disp.ScheduleReconcileLateUpdateToken(context.Background(), "dev-aba", "casc-aba", tok3,
		func(_ context.Context, id string) (*proxy.TrajectoryDetails, error) {
			close(g3Entered)
			<-g3Release
			return &proxy.TrajectoryDetails{CascadeID: id, Status: "CASCADE_RUN_STATUS_IDLE", TotalSteps: 1}, nil
		}, nil)
	<-g3Entered

	// Release stalled G1 and let its defer run.
	close(g1Release)
	time.Sleep(30 * time.Millisecond)

	disp.reconcileMu.Lock()
	_, g3StillTracked := disp.reconcileCancel[key]
	_, g3GenStillTracked := disp.reconcileGen[key]
	disp.reconcileMu.Unlock()
	if !g3StillTracked || !g3GenStillTracked {
		close(g3Release)
		t.Fatalf("ABA hazard: stale G1 exit deleted active G3 reconcile entries (cancel=%v gen=%v)", g3StillTracked, g3GenStillTracked)
	}
	close(g3Release)
}
