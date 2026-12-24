package cockpit

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"
)

func TestBugsCockpit_ArchiveConversationTokensNoConcurrentMapRace(t *testing.T) {
	t.Setenv("MGY_DISABLE_PRICING_SYNC", "1")
	t.Setenv("MGY_DISABLE_FX_SYNC", "1")

	tempHome := t.TempDir()
	cockpitDir := filepath.Join(tempHome, ".cockpit_tools")
	if err := os.MkdirAll(cockpitDir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", tempHome)
	t.Setenv("USERPROFILE", tempHome)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", cockpitDir)
	t.Setenv("COCKPIT_DATA_DIR", "")

	convID := "conv-race-map-1"
	logDir := filepath.Join(tempHome, ".gemini", "antigravity", "brain", convID, ".system_generated", "logs")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		t.Fatal(err)
	}
	transcriptPath := filepath.Join(logDir, "transcript.jsonl")
	logLine := `{"step_index":1,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-12-20T10:00:00Z","input_tokens":500,"output_tokens":100,"callId":"call-race-1","chatModel":{"model":"MODEL_PLACEHOLDER_M532"}}` + "\n"
	if err := os.WriteFile(transcriptPath, []byte(logLine), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(transcriptPath)
	if err != nil {
		t.Fatal(err)
	}

	ledgerPath := filepath.Join(cockpitDir, "token_history_ledger.json")

	for iter := 0; iter < 80; iter++ {
		// Seed a current-version ledger entry whose Size/ModTimeNano match the transcript on disk
		// and whose Days/Models map contains a "default" entry. GetTokenHistory skips reparsing
		// (no conversation .db) and mutates sess.Days / day.Models in sanitizeLedgerDefaultEntriesWithResolved
		// under historyMu while ArchiveConversationTokens inspects existing.Days / day.Models.
		days := make(map[string]DailyTokenRecord, 32)
		for d := 1; d <= 20; d++ {
			dk := "2026-12-" + string([]byte{byte('0' + d/10), byte('0' + d%10)})
			days[dk] = DailyTokenRecord{
				Date:    dk,
				Total:   600,
				Input:   500,
				Output:  100,
				Steps:   1,
				CostUSD: 0.002,
				Models: map[string]int64{
					"default":               300,
					"Gemini 4 Neon (High)": 300,
				},
				ModelDetails: map[string]*ModelTokenBreakdown{
					"default": {
						Model:  "default",
						Total:  300,
						Input:  250,
						Output: 50,
						Steps:  1,
					},
					"Gemini 4 Neon (High)": {
						Model:  "Gemini 4 Neon (High)",
						Total:  300,
						Input:  250,
						Output: 50,
						Steps:  1,
					},
				},
			}
		}
		seed := &tokenHistoryLedger{
			Version: currentTokenHistoryLedgerVersion,
			Sessions: map[string]ledgerSession{
				"desktop:" + convID: {
					Source:      "desktop",
					Size:        st.Size(),
					ModTimeNano: st.ModTime().UnixNano(),
					Days:        days,
				},
			},
		}

		historyMu.Lock()
		cachedLedger = seed
		cachedLedgerPath = ledgerPath
		cachedHistoryResp = nil
		historyMu.Unlock()

		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(5)
		go func() {
			defer wg.Done()
			<-start
			_, _ = GetTokenHistory(true)
		}()
		for g := 0; g < 4; g++ {
			go func() {
				defer wg.Done()
				<-start
				for k := 0; k < 5; k++ {
					ArchiveConversationTokens(convID)
				}
			}()
		}
		close(start)
		wg.Wait()
	}
}

func TestBugsCockpit_BuildUpdatedLegacyAuthStatus_NullJSONNoPanic(t *testing.T) {
	name := "Alice"
	acc := &CockpitAccountDetail{
		Email: "alice@example.com",
		Name:  &name,
		Token: CockpitTokenData{AccessToken: "ya29.test-token"},
	}

	got, err := buildUpdatedLegacyAuthStatus("null", acc, []byte("proto-payload"))
	if err != nil {
		t.Fatalf("buildUpdatedLegacyAuthStatus(null) unexpected error: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(got), &parsed); err != nil {
		t.Fatalf("invalid JSON returned: %v (%q)", err, got)
	}
	if parsed["email"] != "alice@example.com" {
		t.Errorf("email = %v, want alice@example.com", parsed["email"])
	}
	if parsed["name"] != "Alice" {
		t.Errorf("name = %v, want Alice", parsed["name"])
	}
	if parsed["apiKey"] != "ya29.test-token" {
		t.Errorf("apiKey = %v, want ya29.test-token", parsed["apiKey"])
	}
	if parsed["userStatusProtoBinaryBase64"] == "" || parsed["userStatusProtoBinaryBase64"] == nil {
		t.Errorf("expected userStatusProtoBinaryBase64 to be populated")
	}
}

func TestBugsCockpit_TokenHistory_Last7dTokensExactSevenCalendarDays(t *testing.T) {
	t.Setenv("MGY_DISABLE_PRICING_SYNC", "1")
	t.Setenv("MGY_DISABLE_FX_SYNC", "1")

	tempHome := t.TempDir()
	cockpitDir := filepath.Join(tempHome, ".cockpit_tools")
	if err := os.MkdirAll(cockpitDir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", tempHome)
	t.Setenv("USERPROFILE", tempHome)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", cockpitDir)
	t.Setenv("COCKPIT_DATA_DIR", "")

	now := time.Now()
	dayMinus7 := now.AddDate(0, 0, -7).Format("2006-01-02")
	dayMinus6 := now.AddDate(0, 0, -6).Format("2006-01-02")
	dayToday := now.Format("2006-01-02")
	dayPlus1 := now.AddDate(0, 0, 1).Format("2006-01-02")

	mkDay := func(dateKey string, tok int64) DailyTokenRecord {
		return DailyTokenRecord{
			Date:   dateKey,
			Total:  tok,
			Input:  tok,
			Steps:  1,
			Models: map[string]int64{"Gemini 4 Neon (High)": tok},
			ModelDetails: map[string]*ModelTokenBreakdown{
				"Gemini 4 Neon (High)": {
					Model: "Gemini 4 Neon (High)",
					Total: tok,
					Input: tok,
					Steps: 1,
				},
			},
		}
	}

	ledgerPath := filepath.Join(cockpitDir, "token_history_ledger.json")
	ledger := tokenHistoryLedger{
		Version: currentTokenHistoryLedgerVersion,
		Sessions: map[string]ledgerSession{
			"desktop:conv-7d-window": {
				Source:      "desktop",
				Size:        128,
				ModTimeNano: now.UnixNano(),
				Days: map[string]DailyTokenRecord{
					dayMinus7: mkDay(dayMinus7, 1000), // 8th day (outside 7d window)
					dayMinus6: mkDay(dayMinus6, 2000), // 7th day (inclusive start)
					dayToday:  mkDay(dayToday, 3000),  // today (inclusive end)
					dayPlus1:  mkDay(dayPlus1, 4000),  // future skewed timestamp (outside window)
				},
			},
		},
	}
	if err := saveTokenHistoryLedger(ledgerPath, &ledger); err != nil {
		t.Fatalf("saveTokenHistoryLedger: %v", err)
	}
	historyMu.Lock()
	cachedLedger = nil
	cachedLedgerPath = ""
	cachedHistoryResp = nil
	historyMu.Unlock()

	resp, err := GetTokenHistory(true)
	if err != nil {
		t.Fatalf("GetTokenHistory: %v", err)
	}
	if resp.Summary.TotalTokens != 10000 {
		t.Fatalf("TotalTokens = %d, want 10000", resp.Summary.TotalTokens)
	}
	if resp.Summary.TodayTokens != 3000 {
		t.Fatalf("TodayTokens = %d, want 3000", resp.Summary.TodayTokens)
	}
	// Exact 7-day inclusive window [today-6, today] must include dayMinus6 (2000) + dayToday (3000) = 5000,
	// excluding dayMinus7 (8th day) and dayPlus1 (future).
	if resp.Summary.Last7dTokens != 5000 {
		t.Fatalf("Last7dTokens = %d, want 5000 (dayMinus7=%s, dayMinus6=%s, today=%s, dayPlus1=%s)",
			resp.Summary.Last7dTokens, dayMinus7, dayMinus6, dayToday, dayPlus1)
	}
}

func TestBugsCockpit_TokenHistory_FastPathInvalidatesOnPlanTierChange(t *testing.T) {
	t.Setenv("MGY_DISABLE_PRICING_SYNC", "1")
	t.Setenv("MGY_DISABLE_FX_SYNC", "1")

	tempHome := t.TempDir()
	cockpitDir := filepath.Join(tempHome, ".cockpit_tools")
	if err := os.MkdirAll(cockpitDir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", tempHome)
	t.Setenv("USERPROFILE", tempHome)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", cockpitDir)
	t.Setenv("COCKPIT_DATA_DIR", "")

	prevTier := LastKnownSubscriptionTier()
	t.Cleanup(func() {
		lastTierMu.Lock()
		lastSubTier = prevTier
		lastTierMu.Unlock()
	})
	lastTierMu.Lock()
	lastSubTier = "PRO"
	lastTierMu.Unlock()

	now := time.Now()
	today := now.Format("2006-01-02")
	ledgerPath := filepath.Join(cockpitDir, "token_history_ledger.json")
	ledger := tokenHistoryLedger{
		Version: currentTokenHistoryLedgerVersion,
		Sessions: map[string]ledgerSession{
			"desktop:conv-tier-change": {
				Source:      "desktop",
				Size:        64,
				ModTimeNano: now.UnixNano(),
				Days: map[string]DailyTokenRecord{
					today: {
						Date:    today,
						Total:   1_000_000,
						Input:   500_000,
						Output:  500_000,
						Steps:   1,
						CostUSD: 20.0,
						Models:  map[string]int64{"Claude Opus 5.5 (High)": 1_000_000},
						ModelDetails: map[string]*ModelTokenBreakdown{
							"Claude Opus 5.5 (High)": {
								Model:   "Claude Opus 5.5 (High)",
								Total:   1_000_000,
								Input:   500_000,
								Output:  500_000,
								Steps:   1,
								CostUSD: 20.0,
							},
						},
					},
				},
			},
		},
	}
	if err := saveTokenHistoryLedger(ledgerPath, &ledger); err != nil {
		t.Fatalf("saveTokenHistoryLedger: %v", err)
	}
	historyMu.Lock()
	cachedLedger = nil
	cachedLedgerPath = ""
	cachedHistoryResp = nil
	historyMu.Unlock()

	resp1, err := GetTokenHistory(false)
	if err != nil {
		t.Fatalf("first GetTokenHistory: %v", err)
	}
	if resp1.Summary.PlanTier != "Pro" || resp1.Summary.PlanMonthlyUSD != 19.99 {
		t.Fatalf("first PlanTier=%q PlanMonthlyUSD=%v, want Pro/19.99", resp1.Summary.PlanTier, resp1.Summary.PlanMonthlyUSD)
	}

	// Simulate account switch or live quota discovery upgrading tier within the 15s cache TTL.
	SetLastKnownSubscriptionTier("ULTRA")

	resp2, err := GetTokenHistory(false)
	if err != nil {
		t.Fatalf("second GetTokenHistory: %v", err)
	}
	if resp2.Summary.PlanTier != "Ultra" || resp2.Summary.PlanMonthlyUSD != 249.99 {
		t.Fatalf("second PlanTier=%q PlanMonthlyUSD=%v, want Ultra/249.99", resp2.Summary.PlanTier, resp2.Summary.PlanMonthlyUSD)
	}
}

func TestBugsCockpit_GetStorageKey_ReloadsOnDiskRotation(t *testing.T) {
	cockpitDir := t.TempDir()
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", cockpitDir)
	t.Setenv("COCKPIT_DATA_DIR", "")

	keyPath := filepath.Join(cockpitDir, storageKeyFile)
	key1 := bytes.Repeat([]byte{0x11}, 32)
	key2 := bytes.Repeat([]byte{0x22}, 32)

	if err := os.WriteFile(keyPath, []byte(base64.StdEncoding.EncodeToString(key1)), 0o600); err != nil {
		t.Fatal(err)
	}
	t1 := time.Now().Add(-2 * time.Second)
	if err := os.Chtimes(keyPath, t1, t1); err != nil {
		t.Fatal(err)
	}

	got1, err := GetStorageKey()
	if err != nil {
		t.Fatalf("first GetStorageKey: %v", err)
	}
	if !bytes.Equal(got1, key1) {
		t.Fatalf("first key mismatch")
	}

	// Rotate the key file on disk at the exact same path with same byte length (44 bytes base64)
	// and a newer mtime.
	if err := os.WriteFile(keyPath, []byte(base64.StdEncoding.EncodeToString(key2)), 0o600); err != nil {
		t.Fatal(err)
	}
	t2 := time.Now()
	if err := os.Chtimes(keyPath, t2, t2); err != nil {
		t.Fatal(err)
	}

	got2, err := GetStorageKey()
	if err != nil {
		t.Fatalf("second GetStorageKey: %v", err)
	}
	if !bytes.Equal(got2, key2) {
		t.Fatalf("GetStorageKey returned stale cached key after on-disk rotation")
	}

	// Deleting the key file must fail instead of returning a stale cached key.
	if err := os.Remove(keyPath); err != nil {
		t.Fatal(err)
	}
	if _, err := GetStorageKey(); err == nil {
		t.Fatalf("expected error after storage key file removal, got nil")
	}
}

func TestBugsCockpit_PoolUsageEvictionAdvancesCoverageStartMs(t *testing.T) {
	tempHome := t.TempDir()
	t.Setenv("HOME", tempHome)
	t.Setenv("USERPROFILE", tempHome)
	ResetQuotaEstimateCaches()
	t.Cleanup(ResetQuotaEstimateCaches)

	now := time.Now().Truncate(time.Second)
	cycleStart := now.Add(-6 * 24 * time.Hour)
	resetAt := cycleStart.Add(168 * time.Hour)

	// Record > poolUsageMaxEvents events spaced 10s apart starting at cycleStart.
	// Overflow trimming evicts the oldest ~800+ events (~2.2 hours of cycle usage).
	for i := 0; i <= poolUsageMaxEvents; i++ {
		ts := cycleStart.Add(time.Duration(i) * 10 * time.Second)
		RecordPoolUsageEvent(ts, "Gemini 4 Neon (High)", 1000, 0, 0, "evict-"+strconv.Itoa(i))
	}

	events, coverageStartMs := snapshotPoolUsageEvents()
	if len(events) == 0 {
		t.Fatal("expected retained events")
	}
	earliestRetained := events[0].TS
	for _, ev := range events[1:] {
		if ev.TS < earliestRetained {
			earliestRetained = ev.TS
		}
	}
	if coverageStartMs < earliestRetained {
		t.Fatalf("CoverageStartMs=%d still precedes earliest retained event %d after eviction", coverageStartMs, earliestRetained)
	}

	// Because early events of this weekly cycle were evicted and the bucket was not observed from
	// cycle start (frac=0.70), calibration must NOT mark EstReliable=true based on truncated usage.
	frac := 0.70
	resp := &CockpitQuotaResponse{
		CurrentAccount: &AccountQuota{
			ID:               "acc-evict",
			Email:            "evict@example.com",
			SubscriptionTier: "PRO",
			GeminiWeekly:     makeMetric(&frac, resetAt.UTC().Format(time.RFC3339)),
		},
	}
	ApplyQuotaTokenEstimates(resp, now)
	if resp.CurrentAccount.GeminiWeekly.EstReliable {
		t.Fatalf("expected EstReliable=false after early cycle events were evicted, got EstTotalTokens=%d",
			resp.CurrentAccount.GeminiWeekly.EstTotalTokens)
	}
}

type failingBodyRoundTripper struct {
	err error
}

func (f failingBodyRoundTripper) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(errReader{err: f.err}),
	}, nil
}

type errReader struct {
	err error
}

func (e errReader) Read([]byte) (int, error) {
	return 0, e.err
}

func TestBugsCockpit_LSCallReturnsBodyReadError(t *testing.T) {
	wantErr := io.ErrUnexpectedEOF
	client := &http.Client{Transport: failingBodyRoundTripper{err: wantErr}}

	if _, err := lsCallJSONWithContext(context.Background(), client, "https://127.0.0.1:1", "csrf", "GetUserStatus", nil); !errors.Is(err, wantErr) {
		t.Fatalf("lsCallJSONWithContext error = %v, want wrapped %v", err, wantErr)
	}
	if _, err := ClaimBankedQuotaReset(context.Background(), client, "https://127.0.0.1:1", "csrf", "reset-1", "req-1"); !errors.Is(err, wantErr) {
		t.Fatalf("ClaimBankedQuotaReset error = %v, want wrapped %v", err, wantErr)
	}
}

func TestBugsCockpit_ApplyQuotaTokenEstimates_ExactPerPoolWindowSums(t *testing.T) {
	tempHome := t.TempDir()
	t.Setenv("HOME", tempHome)
	t.Setenv("USERPROFILE", tempHome)
	ResetQuotaEstimateCaches()
	t.Cleanup(ResetQuotaEstimateCaches)

	now := time.Now().Truncate(time.Second)
	g5hReset := now.Add(2 * time.Hour)    // cycle start = now - 3h
	gWkReset := now.Add(100 * time.Hour)  // cycle start = now - 68h
	c5hReset := now.Add(3 * time.Hour)    // cycle start = now - 2h
	cWkReset := now.Add(120 * time.Hour)  // cycle start = now - 48h
	arReset := now.Add(140 * time.Hour)   // cycle start = now - 28h

	// Record events across all three pools at various offsets (inside 5h, between 5h & weekly, future >+60s).
	RecordPoolUsageEvent(now.Add(-4*time.Hour), "Gemini 4 Neon (High)", 1000, 0, 0, "g-old")       // weekly only
	RecordPoolUsageEvent(now.Add(-1*time.Hour), "Gemini 4 Neon (High)", 2500, 500, 0, "g-recent")  // both 5h & weekly
	RecordPoolUsageEvent(now.Add(2*time.Minute), "Gemini 4 Neon (High)", 9999, 0, 0, "g-future")   // excluded (> now+60s)
	RecordPoolUsageEvent(now.Add(-10*time.Hour), "Claude Opus 5.5 (High)", 4000, 0, 0, "c-old")    // weekly only
	RecordPoolUsageEvent(now.Add(-30*time.Minute), "Claude Opus 5.5 (High)", 1500, 0, 0, "c-rec")  // both 5h & weekly
	RecordPoolUsageEvent(now.Add(-2*time.Hour), "Gemini 4 Argon (High)", 777, 0, 0, "ar-rec")      // argon only

	f := 0.80
	resp := &CockpitQuotaResponse{
		CurrentAccount: &AccountQuota{
			ID:               "acc-sums",
			Email:            "sums@example.com",
			SubscriptionTier: "PRO",
			Gemini5h:         makeMetric(&f, g5hReset.UTC().Format(time.RFC3339)),
			GeminiWeekly:     makeMetric(&f, gWkReset.UTC().Format(time.RFC3339)),
			Claude5h:         makeMetric(&f, c5hReset.UTC().Format(time.RFC3339)),
			ClaudeWeekly:     makeMetric(&f, cWkReset.UTC().Format(time.RFC3339)),
			Gemini4Argon:     makeMetric(&f, arReset.UTC().Format(time.RFC3339)),
		},
	}
	ApplyQuotaTokenEstimatesReadOnly(resp, now)

	if got := resp.CurrentAccount.Gemini5h.EstCycleUsedTokens; got != 3000 {
		t.Errorf("Gemini5h EstCycleUsedTokens = %d, want 3000", got)
	}
	if got := resp.CurrentAccount.GeminiWeekly.EstCycleUsedTokens; got != 4000 {
		t.Errorf("GeminiWeekly EstCycleUsedTokens = %d, want 4000", got)
	}
	if got := resp.CurrentAccount.Claude5h.EstCycleUsedTokens; got != 1500 {
		t.Errorf("Claude5h EstCycleUsedTokens = %d, want 1500", got)
	}
	if got := resp.CurrentAccount.ClaudeWeekly.EstCycleUsedTokens; got != 5500 {
		t.Errorf("ClaudeWeekly EstCycleUsedTokens = %d, want 5500", got)
	}
	if got := resp.CurrentAccount.Gemini4Argon.EstCycleUsedTokens; got != 777 {
		t.Errorf("Gemini4Argon EstCycleUsedTokens = %d, want 777", got)
	}
}

func BenchmarkBugsCockpit_ApplyQuotaTokenEstimates_8000Events(b *testing.B) {
	tempHome := b.TempDir()
	b.Setenv("HOME", tempHome)
	b.Setenv("USERPROFILE", tempHome)
	ResetQuotaEstimateCaches()
	b.Cleanup(ResetQuotaEstimateCaches)

	now := time.Now().Truncate(time.Second)
	models := []string{"Gemini 4 Neon (High)", "Claude Opus 5.5 (High)", "Gemini 4 Argon (High)"}
	for i := 0; i < 7200; i++ {
		ts := now.Add(-time.Duration(i) * 30 * time.Second)
		RecordPoolUsageEvent(ts, models[i%len(models)], 1200, 300, 500, "bench-"+strconv.Itoa(i))
	}
	FlushQuotaEstimateCaches()

	f := 0.75
	g5hReset := now.Add(2 * time.Hour).UTC().Format(time.RFC3339)
	gWkReset := now.Add(100 * time.Hour).UTC().Format(time.RFC3339)
	c5hReset := now.Add(3 * time.Hour).UTC().Format(time.RFC3339)
	cWkReset := now.Add(120 * time.Hour).UTC().Format(time.RFC3339)
	arReset := now.Add(140 * time.Hour).UTC().Format(time.RFC3339)

	baseAcc := AccountQuota{
		ID:               "bench-acc",
		Email:            "bench@example.com",
		SubscriptionTier: "PRO",
		Gemini5h:         makeMetric(&f, g5hReset),
		GeminiWeekly:     makeMetric(&f, gWkReset),
		Claude5h:         makeMetric(&f, c5hReset),
		ClaudeWeekly:     makeMetric(&f, cWkReset),
		Gemini4Argon:     makeMetric(&f, arReset),
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		acc := baseAcc
		resp := &CockpitQuotaResponse{CurrentAccount: &acc}
		ApplyQuotaTokenEstimatesReadOnly(resp, now)
	}
}
