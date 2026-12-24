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
}
