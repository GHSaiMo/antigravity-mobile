package cockpit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"sync"
	"testing"
	"time"
)

func setupPostSwitchCockpitEnv(t *testing.T) (string, func(id, email string, updatedAt int64, g5hPct int, g5hReset string, gwkPct int, gwkReset string), func(currentID string)) {
	t.Helper()
	tmpDir := t.TempDir()
	t.Setenv("COCKPIT_DATA_DIR", tmpDir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", tmpDir)
	t.Setenv("MGY_ACCOUNT_BACKEND", "cockpit")

	accDir := filepath.Join(tmpDir, "accounts")
	if err := os.MkdirAll(accDir, 0o700); err != nil {
		t.Fatal(err)
	}

	writeIndex := func(currentID string) {
		idx := map[string]any{
			"current_account_id": currentID,
			"accounts": []map[string]any{
				{"id": "acc-a", "email": "alpha@example.com", "name": "Alpha"},
				{"id": "acc-b", "email": "beta@example.com", "name": "Beta"},
				{"id": "acc-c", "email": "gamma@example.com", "name": "Gamma"},
			},
		}
		b, _ := json.Marshal(idx)
		if err := os.WriteFile(filepath.Join(tmpDir, "accounts.json"), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	writeStored := func(id, email string, updatedAt int64, g5hPct int, g5hReset string, gwkPct int, gwkReset string) {
		doc := map[string]any{
			"id":    id,
			"email": email,
			"quota": map[string]any{
				"subscription_tier":        "Google AI Pro",
				"last_updated":             updatedAt,
				"quota_summary_updated_at": updatedAt,
				"quota_summary_groups": []any{
					map[string]any{
						"id": "gemini",
						"windows": []any{
							map[string]any{"id": "gemini-5h", "period": "5h", "percentage": g5hPct, "reset_time": g5hReset},
							map[string]any{"id": "gemini-weekly", "period": "weekly", "percentage": gwkPct, "reset_time": gwkReset},
						},
					},
					map[string]any{
						"id": "claude",
						"windows": []any{
							map[string]any{"id": "3p-5h", "period": "5h", "percentage": 100, "reset_time": ""},
							map[string]any{"id": "3p-weekly", "period": "weekly", "percentage": 100, "reset_time": ""},
						},
					},
				},
			},
		}
		b, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(accDir, id+".json"), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	ResetRefreshStateForTest()
	InvalidateQuotaCache()
	t.Cleanup(func() {
		ResetRefreshStateForTest()
		InvalidateQuotaCache()
	})
	return tmpDir, writeStored, writeIndex
}

func findAccountByEmail(t *testing.T, accounts []AccountQuota, email string) AccountQuota {
	t.Helper()
	for _, a := range accounts {
		if a.Email == email {
			return a
		}
	}
	t.Fatalf("account %s not found in %+v", email, accounts)
	return AccountQuota{}
}

func TestBuildQuotaResponse_PreservesOutgoingLiveQuotaOverStaleDisk(t *testing.T) {
	_, writeStored, writeIndex := setupPostSwitchCockpitEnv(t)

	now := time.Date(2026, 12, 27, 9, 4, 15, 0, time.UTC)
	origNow := cockpitNowFunc
	cockpitNowFunc = func() time.Time { return now }
	t.Cleanup(func() { cockpitNowFunc = origNow })

	staleDiskTime := now.Add(-17 * time.Hour)
	writeIndex("acc-a")
	// Outgoing account A's on-disk Cockpit snapshot is 17 hours stale (100% full, expired reset_time).
	writeStored("acc-a", "alpha@example.com", staleDiskTime.Unix(), 100, staleDiskTime.Add(5*time.Hour).Format(time.RFC3339), 100, now.Add(70*time.Hour).Format(time.RFC3339))
	writeStored("acc-b", "beta@example.com", now.Add(-1*time.Hour).Unix(), 100, now.Add(5*time.Hour).Format(time.RFC3339), 45, now.Add(53*time.Hour).Format(time.RFC3339))
	writeStored("acc-c", "gamma@example.com", now.Unix(), 100, now.Add(5*time.Hour).Format(time.RFC3339), 100, now.Add(168*time.Hour).Format(time.RFC3339))

	// Step 1: While alpha is active, live LS reports Gemini 5h exhausted (0%, resets in 50m) and weekly 54%.
	zero := 0.0
	wk54 := 0.54
	full := 1.0
	liveAlpha := &AccountQuota{
		Email:            "alpha@example.com",
		SubscriptionTier: "PRO",
		IsCurrent:        true,
		Gemini5h:         makeMetric(&zero, now.Add(50*time.Minute).Format(time.RFC3339)),
		GeminiWeekly:     makeMetric(&wk54, now.Add(70*time.Hour).Format(time.RFC3339)),
		Claude5h:         makeMetric(&full, ""),
		ClaudeWeekly:     makeMetric(&full, ""),
		UpdatedAt:        now.UnixMilli(),
	}
	resp1, err := BuildQuotaResponse(liveAlpha, "alpha@example.com")
	if err != nil {
		t.Fatalf("BuildQuotaResponse(alpha): %v", err)
	}
	if resp1.CurrentAccount == nil || resp1.CurrentAccount.Gemini5h.RemainingPercent != 0 {
		t.Fatalf("expected active alpha 5h=0%%, got %+v", resp1.CurrentAccount)
	}

	// Step 2: Switch away from alpha -> beta (disk file for alpha is still 17h stale!).
	// Even when beta's LS is briefly restarting (live == nil) and after beta's live LS comes up,
	// inactive alpha MUST show 0% 5h / 54% weekly instead of regressing to stale 100% Ready.
	writeIndex("acc-b")
	BumpAccountEpoch()
	InvalidateQuotaCache()

	for _, tc := range []struct {
		name      string
		live      *AccountQuota
		liveEmail string
	}{
		{name: "during LS restart (live=nil)", live: nil, liveEmail: ""},
		{
			name: "after beta LS online",
			live: &AccountQuota{
				Email:            "beta@example.com",
				SubscriptionTier: "PRO",
				IsCurrent:        true,
				Gemini5h:         makeMetric(&full, now.Add(5*time.Hour).Format(time.RFC3339)),
				GeminiWeekly:     makeMetric(&wk54, now.Add(53*time.Hour).Format(time.RFC3339)),
				Claude5h:         makeMetric(&full, ""),
				ClaudeWeekly:     makeMetric(&full, ""),
				UpdatedAt:        now.Add(5 * time.Second).UnixMilli(),
			},
			liveEmail: "beta@example.com",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := BuildQuotaResponse(tc.live, tc.liveEmail)
			if err != nil {
				t.Fatalf("BuildQuotaResponse(%s): %v", tc.name, err)
			}
			alpha := findAccountByEmail(t, resp.Accounts, "alpha@example.com")
			if alpha.IsCurrent {
				t.Fatalf("expected alpha IsCurrent=false")
			}
			if alpha.Gemini5h == nil || alpha.Gemini5h.RemainingPercent != 0 || alpha.Gemini5h.ResetFriendly != "50m" {
				t.Fatalf("expected alpha Gemini5h 0%% (50m), got %+v", alpha.Gemini5h)
			}
			if alpha.GeminiWeekly == nil || alpha.GeminiWeekly.RemainingPercent != 54 {
				t.Fatalf("expected alpha GeminiWeekly 54%%, got %+v", alpha.GeminiWeekly)
			}
		})
	}

	// Step 3: Advance clock past alpha's 5h reset_time while disk is still stale -> 5h reconciles to 100% Ready,
	// while weekly (not yet expired) remains 54%.
	now = now.Add(55 * time.Minute)
	respAfterReset, err := BuildQuotaResponse(nil, "")
	if err != nil {
		t.Fatalf("BuildQuotaResponse after reset: %v", err)
	}
	alphaReset := findAccountByEmail(t, respAfterReset.Accounts, "alpha@example.com")
	if alphaReset.Gemini5h == nil || alphaReset.Gemini5h.RemainingPercent != 100 || alphaReset.Gemini5h.ResetFriendly != "已就绪" {
		t.Fatalf("expected alpha Gemini5h reconciled to 100%% 已就绪, got %+v", alphaReset.Gemini5h)
	}
	if alphaReset.GeminiWeekly == nil || alphaReset.GeminiWeekly.RemainingPercent != 54 {
		t.Fatalf("expected alpha GeminiWeekly to remain 54%%, got %+v", alphaReset.GeminiWeekly)
	}

	// Step 4: Once Cockpit Tools refreshes alpha on disk with a newer UpdatedAt, disk snapshot takes over.
	freshDiskTime := now.Add(10 * time.Second)
	writeStored("acc-a", "alpha@example.com", freshDiskTime.Unix(), 100, "", 52, now.Add(69*time.Hour).Format(time.RFC3339))
	InvalidateQuotaCache()
	respAfterDisk, err := BuildQuotaResponse(nil, "")
	if err != nil {
		t.Fatalf("BuildQuotaResponse after disk refresh: %v", err)
	}
	alphaDisk := findAccountByEmail(t, respAfterDisk.Accounts, "alpha@example.com")
	if alphaDisk.GeminiWeekly == nil || alphaDisk.GeminiWeekly.RemainingPercent != 52 {
		t.Fatalf("expected newer disk snapshot (52%%) to supersede in-memory live overlay, got %+v", alphaDisk.GeminiWeekly)
	}
}

func TestRefreshBackupQuotas_MidFlightSwitchChainsFollowUpRefresh(t *testing.T) {
	_, writeStored, writeIndex := setupPostSwitchCockpitEnv(t)

	now := time.Date(2026, 12, 27, 9, 4, 8, 0, time.UTC)
	origNow := cockpitNowFunc
	cockpitNowFunc = func() time.Time { return now }
	t.Cleanup(func() { cockpitNowFunc = origNow })

	staleTime := now.Add(-17 * time.Hour)
	writeIndex("acc-a")
	writeStored("acc-a", "alpha@example.com", staleTime.Unix(), 100, staleTime.Add(5*time.Hour).Format(time.RFC3339), 100, now.Add(70*time.Hour).Format(time.RFC3339))
	writeStored("acc-b", "beta@example.com", staleTime.Unix(), 100, staleTime.Add(5*time.Hour).Format(time.RFC3339), 45, now.Add(53*time.Hour).Format(time.RFC3339))
	writeStored("acc-c", "gamma@example.com", staleTime.Unix(), 100, staleTime.Add(5*time.Hour).Format(time.RFC3339), 100, now.Add(168*time.Hour).Format(time.RFC3339))

	origWS := refreshBackupAccountsViaWS
	origTimeout := refreshWaitTimeout
	refreshWaitTimeout = 5 * time.Second
	t.Cleanup(func() {
		refreshBackupAccountsViaWS = origWS
		refreshWaitTimeout = origTimeout
	})

	pass1Started := make(chan struct{})
	releasePass1 := make(chan struct{})
	var mu sync.Mutex
	var passes [][]string

	refreshBackupAccountsViaWS = func(ids []string) (int, bool, error) {
		sorted := append([]string(nil), ids...)
		sort.Strings(sorted)
		mu.Lock()
		passes = append(passes, sorted)
		passNum := len(passes)
		mu.Unlock()

		if passNum == 1 {
			close(pass1Started)
			<-releasePass1
			// Pass 1 refreshes pre-switch backups (gamma); alpha was still active so not in pass 1.
			writeStored("acc-c", "gamma@example.com", now.Unix(), 100, now.Add(5*time.Hour).Format(time.RFC3339), 100, now.Add(168*time.Hour).Format(time.RFC3339))
			return 1, true, nil
		}
		// Pass 2 runs for post-switch epoch and refreshes outgoing alpha!
		writeStored("acc-a", "alpha@example.com", now.Add(10*time.Second).Unix(), 0, now.Add(50*time.Minute).Format(time.RFC3339), 54, now.Add(70*time.Hour).Format(time.RFC3339))
		writeStored("acc-c", "gamma@example.com", now.Add(10*time.Second).Unix(), 100, now.Add(5*time.Hour).Format(time.RFC3339), 100, now.Add(168*time.Hour).Format(time.RFC3339))
		return len(ids), true, nil
	}

	// 1. Pre-switch lazy refresh starts while alpha is active (refreshes [acc-b, acc-c]).
	pass1Done := make(chan RefreshOutcome, 1)
	go func() {
		_, out := RefreshBackupQuotas(RefreshModeLazy, "alpha@example.com")
		pass1Done <- out
	}()
	<-pass1Started

	// 2. While pass 1 is still in flight, user switches alpha -> beta.
	writeIndex("acc-b")
	BumpAccountEpoch()
	InvalidateQuotaCache()

	// 3. Post-switch lazy refresh arrives while pass 1 is STILL in flight.
	// It MUST queue a follow-up pass for the new epoch instead of silently returning pass 1's completion.
	type resPair struct {
		q   *CockpitQuotaResponse
		out RefreshOutcome
	}
	pass2Res := make(chan resPair, 1)
	go func() {
		q, out := RefreshBackupQuotas(RefreshModeLazy, "beta@example.com")
		pass2Res <- resPair{q: q, out: out}
	}()

	// Wait briefly until follow-up is registered under refreshMutex, then release pass 1.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		refreshMutex.Lock()
		queued := refreshFollowUpNeeded
		refreshMutex.Unlock()
		if queued {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	close(releasePass1)

	out1 := <-pass1Done
	if out1.Status != RefreshStatusRefreshed {
		t.Fatalf("pass 1 status = %q, want refreshed", out1.Status)
	}
	r2 := <-pass2Res
	if r2.out.Status != RefreshStatusRefreshed {
		t.Fatalf("pass 2 status = %q, want refreshed", r2.out.Status)
	}

	mu.Lock()
	gotPasses := append([][]string(nil), passes...)
	mu.Unlock()
	if len(gotPasses) != 2 {
		t.Fatalf("expected 2 WS refresh passes (pre-switch + post-switch follow-up), got %d: %v", len(gotPasses), gotPasses)
	}
	if !reflect.DeepEqual(gotPasses[0], []string{"acc-b", "acc-c"}) {
		t.Fatalf("pass 1 IDs = %v, want [acc-b acc-c]", gotPasses[0])
	}
	if !reflect.DeepEqual(gotPasses[1], []string{"acc-a", "acc-c"}) {
		t.Fatalf("pass 2 IDs = %v, want [acc-a acc-c]", gotPasses[1])
	}

	// Verify outgoing alpha now has its refreshed 0% 5h / 54% weekly quota in the returned snapshot.
	if r2.q == nil {
		t.Fatal("expected non-nil quota response from post-switch refresh")
	}
	alpha := findAccountByEmail(t, r2.q.Accounts, "alpha@example.com")
	if alpha.Gemini5h == nil || alpha.Gemini5h.RemainingPercent != 0 {
		t.Fatalf("expected refreshed alpha 5h=0%%, got %+v", alpha.Gemini5h)
	}
	if alpha.GeminiWeekly == nil || alpha.GeminiWeekly.RemainingPercent != 54 {
		t.Fatalf("expected refreshed alpha weekly=54%%, got %+v", alpha.GeminiWeekly)
	}
}

func TestRefreshBackupQuotas_SameEpochConcurrentCallersDeduplicate(t *testing.T) {
	_, writeStored, writeIndex := setupPostSwitchCockpitEnv(t)

	now := time.Date(2026, 12, 27, 9, 4, 8, 0, time.UTC)
	origNow := cockpitNowFunc
	cockpitNowFunc = func() time.Time { return now }
	t.Cleanup(func() { cockpitNowFunc = origNow })

	staleTime := now.Add(-17 * time.Hour)
	writeIndex("acc-a")
	writeStored("acc-a", "alpha@example.com", staleTime.Unix(), 100, "", 100, "")
	writeStored("acc-b", "beta@example.com", staleTime.Unix(), 100, "", 100, "")
	writeStored("acc-c", "gamma@example.com", staleTime.Unix(), 100, "", 100, "")

	origWS := refreshBackupAccountsViaWS
	origTimeout := refreshWaitTimeout
	refreshWaitTimeout = 5 * time.Second
	t.Cleanup(func() {
		refreshBackupAccountsViaWS = origWS
		refreshWaitTimeout = origTimeout
	})

	started := make(chan struct{})
	release := make(chan struct{})
	var mu sync.Mutex
	calls := 0
	refreshBackupAccountsViaWS = func(ids []string) (int, bool, error) {
		mu.Lock()
		calls++
		c := calls
		mu.Unlock()
		if c == 1 {
			close(started)
			<-release
		}
		return len(ids), true, nil
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = RefreshBackupQuotas(RefreshModeLazy, "alpha@example.com")
	}()
	<-started
	go func() {
		defer wg.Done()
		_, _ = RefreshBackupQuotas(RefreshModeLazy, "alpha@example.com")
	}()
	time.Sleep(30 * time.Millisecond)
	close(release)
	wg.Wait()

	mu.Lock()
	gotCalls := calls
	mu.Unlock()
	if gotCalls != 1 {
		t.Fatalf("expected same-epoch concurrent callers to deduplicate to 1 WS pass, got %d", gotCalls)
	}
}

func TestBuildQuotaResponse_RecentLiveQuotaIsolatedByScopeAndStrictProfile(t *testing.T) {
	_, writeStored, writeIndex := setupPostSwitchCockpitEnv(t)

	now := time.Date(2026, 12, 27, 9, 4, 15, 0, time.UTC)
	origNow := cockpitNowFunc
	cockpitNowFunc = func() time.Time { return now }
	t.Cleanup(func() { cockpitNowFunc = origNow })

	staleTime := now.Add(-10 * time.Hour)
	writeIndex("acc-a")
	writeStored("acc-a", "alpha@example.com", staleTime.Unix(), 100, "", 100, "")
	writeStored("acc-b", "beta@example.com", staleTime.Unix(), 100, "", 100, "")

	zero := 0.0
	wk30 := 0.30
	liveAlpha := &AccountQuota{
		Email:            "alpha@example.com",
		SubscriptionTier: "PRO",
		IsCurrent:        true,
		Gemini5h:         makeMetric(&zero, now.Add(2*time.Hour).Format(time.RFC3339)),
		GeminiWeekly:     makeMetric(&wk30, now.Add(48*time.Hour).Format(time.RFC3339)),
		UpdatedAt:        now.UnixMilli(),
	}
	if _, err := BuildQuotaResponse(liveAlpha, "alpha@example.com"); err != nil {
		t.Fatalf("BuildQuotaResponse(dir1): %v", err)
	}

	// Switch to a second isolated COCKPIT_DATA_DIR using the same email: must NOT inherit dir1's live overlay.
	dir2 := t.TempDir()
	t.Setenv("COCKPIT_DATA_DIR", dir2)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", dir2)
	if err := os.MkdirAll(filepath.Join(dir2, "accounts"), 0o700); err != nil {
		t.Fatal(err)
	}
	idx2, _ := json.Marshal(map[string]any{
		"current_account_id": "acc-b",
		"accounts": []map[string]any{
			{"id": "acc-a", "email": "alpha@example.com"},
			{"id": "acc-b", "email": "beta@example.com"},
		},
	})
	if err := os.WriteFile(filepath.Join(dir2, "accounts.json"), idx2, 0o600); err != nil {
		t.Fatal(err)
	}
	doc2, _ := json.Marshal(map[string]any{
		"id":    "acc-a",
		"email": "alpha@example.com",
		"quota": map[string]any{
			"subscription_tier":        "Google AI Pro",
			"last_updated":             staleTime.Unix(),
			"quota_summary_updated_at": staleTime.Unix(),
			"quota_summary_groups": []any{
				map[string]any{
					"id": "gemini",
					"windows": []any{
						map[string]any{"id": "gemini-5h", "period": "5h", "percentage": 80, "reset_time": now.Add(3 * time.Hour).Format(time.RFC3339)},
					},
				},
			},
		},
	})
	if err := os.WriteFile(filepath.Join(dir2, "accounts", "acc-a.json"), doc2, 0o600); err != nil {
		t.Fatal(err)
	}
	InvalidateQuotaCache()

	resp2, err := BuildQuotaResponse(nil, "")
	if err != nil {
		t.Fatalf("BuildQuotaResponse(dir2): %v", err)
	}
	alpha2 := findAccountByEmail(t, resp2.Accounts, "alpha@example.com")
	if alpha2.Gemini5h == nil || alpha2.Gemini5h.RemainingPercent != 80 {
		t.Fatalf("expected dir2 alpha to retain its own 80%% snapshot without cross-dir leak, got %+v", alpha2.Gemini5h)
	}
}

func TestRefreshBackupQuotas_RapidDoubleSwitchCoalescesFollowUp(t *testing.T) {
	_, writeStored, writeIndex := setupPostSwitchCockpitEnv(t)

	now := time.Date(2026, 12, 27, 9, 4, 8, 0, time.UTC)
	origNow := cockpitNowFunc
	cockpitNowFunc = func() time.Time { return now }
	t.Cleanup(func() { cockpitNowFunc = origNow })

	staleTime := now.Add(-17 * time.Hour)
	writeIndex("acc-a")
	writeStored("acc-a", "alpha@example.com", staleTime.Unix(), 100, "", 100, "")
	writeStored("acc-b", "beta@example.com", staleTime.Unix(), 100, "", 100, "")
	writeStored("acc-c", "gamma@example.com", staleTime.Unix(), 100, "", 100, "")

	origWS := refreshBackupAccountsViaWS
	origTimeout := refreshWaitTimeout
	refreshWaitTimeout = 5 * time.Second
	t.Cleanup(func() {
		refreshBackupAccountsViaWS = origWS
		refreshWaitTimeout = origTimeout
	})

	pass1Started := make(chan struct{})
	releasePass1 := make(chan struct{})
	var mu sync.Mutex
	var passes [][]string

	refreshBackupAccountsViaWS = func(ids []string) (int, bool, error) {
		sorted := append([]string(nil), ids...)
		sort.Strings(sorted)
		mu.Lock()
		passes = append(passes, sorted)
		n := len(passes)
		mu.Unlock()
		if n == 1 {
			close(pass1Started)
			<-releasePass1
		}
		return len(ids), true, nil
	}

	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		_, _ = RefreshBackupQuotas(RefreshModeLazy, "alpha@example.com")
	}()
	<-pass1Started

	// Rapid switch 1: alpha -> beta
	writeIndex("acc-b")
	BumpAccountEpoch()
	go func() {
		defer wg.Done()
		_, _ = RefreshBackupQuotas(RefreshModeLazy, "beta@example.com")
	}()
	time.Sleep(20 * time.Millisecond)

	// Rapid switch 2 while pass 1 is still blocked: beta -> gamma
	writeIndex("acc-c")
	BumpAccountEpoch()
	go func() {
		defer wg.Done()
		_, _ = RefreshBackupQuotas(RefreshModeLazy, "gamma@example.com")
	}()
	time.Sleep(20 * time.Millisecond)

	close(releasePass1)
	wg.Wait()

	mu.Lock()
	gotPasses := append([][]string(nil), passes...)
	mu.Unlock()
	if len(gotPasses) != 2 {
		t.Fatalf("expected rapid double switch to coalesce into 2 total passes, got %d: %v", len(gotPasses), gotPasses)
	}
	if !reflect.DeepEqual(gotPasses[1], []string{"acc-a", "acc-b"}) {
		t.Fatalf("final follow-up pass IDs = %v, want [acc-a acc-b] (backups for gamma)", gotPasses[1])
	}
}

