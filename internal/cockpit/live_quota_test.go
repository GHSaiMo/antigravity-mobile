package cockpit

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const fakeUserStatus = `{"userStatus":{"name":"Seven","email":"a@b.com",
"planStatus":{"planInfo":{"planName":"Pro"}},
"userTier":{"id":"g1-ultra-tier","name":"Google AI Ultra"},
"cascadeModelConfigData":{"clientModelConfigs":[
 {"label":"Gemini 4 Argon (Medium)","modelId":"gemini-4-argon-medium","quotaInfo":{"remainingFraction":0.5,"resetTime":"2030-01-01T00:00:00Z"}},
 {"label":"Claude Opus 5.5 (Low)","quotaInfo":{"remainingFraction":0.9,"resetTime":"2030-01-01T00:00:00Z"}}]}}}`

const fakeSummary = `{"response":{"groups":[
 {"buckets":[{"bucketId":"gemini-weekly","remainingFraction":0.66,"resetTime":"2030-01-02T00:00:00Z"},{"bucketId":"gemini-5h","remainingFraction":0.57,"resetTime":"2030-01-01T00:00:00Z"}]},
 {"buckets":[{"bucketId":"3p-weekly","remainingFraction":0.75,"resetTime":"2030-01-02T00:00:00Z"},{"bucketId":"3p-5h","remainingFraction":0.97,"resetTime":"2030-01-01T00:00:00Z"}]}]}}`

func fakeLS(t *testing.T, summaryStatus int) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-codeium-csrf-token") != "tok" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetUserStatus"):
			_, _ = w.Write([]byte(fakeUserStatus))
		case strings.HasSuffix(r.URL.Path, "/RetrieveUserQuotaSummary"):
			if summaryStatus != 200 {
				w.WriteHeader(summaryStatus)
				return
			}
			_, _ = w.Write([]byte(fakeSummary))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

func TestFetchLiveQuotaMapsFourBuckets(t *testing.T) {
	srv := fakeLS(t, 200)
	defer srv.Close()
	acc, err := FetchLiveQuota(srv.Client(), srv.URL, "tok")
	if err != nil {
		t.Fatal(err)
	}
	if acc.Email != "a@b.com" || acc.SubscriptionTier != "ULTRA" || !acc.IsCurrent {
		t.Fatalf("bad identity: %+v", acc)
	}
	if acc.Claude5h.RemainingPercent != 97 || acc.ClaudeWeekly.RemainingPercent != 75 ||
		acc.Gemini5h.RemainingPercent != 57 || acc.GeminiWeekly.RemainingPercent != 66 {
		t.Fatalf("bad buckets: %+v %+v %+v %+v", acc.Claude5h, acc.ClaudeWeekly, acc.Gemini5h, acc.GeminiWeekly)
	}
	if acc.Gemini4Argon == nil || acc.Gemini4Argon.RemainingPercent != 50 {
		t.Fatalf("bad argon: %+v", acc.Gemini4Argon)
	}
}

func TestFetchLiveQuotaSummaryFailureFallsBackToModels(t *testing.T) {
	srv := fakeLS(t, 500)
	defer srv.Close()
	acc, err := FetchLiveQuota(srv.Client(), srv.URL, "tok")
	if err != nil {
		t.Fatal(err)
	}
	if acc.Claude5h == nil || acc.Claude5h.RemainingPercent != 90 {
		t.Fatalf("claude 5h fallback missing: %+v", acc.Claude5h)
	}
	if acc.ClaudeWeekly != nil || acc.GeminiWeekly != nil {
		t.Fatal("weekly should be nil without summary")
	}
}

func TestFetchLiveQuotaUnreachableOrUnauthorized(t *testing.T) {
	srv := fakeLS(t, 200)
	defer srv.Close()
	if _, err := FetchLiveQuota(srv.Client(), srv.URL, "wrong"); err == nil {
		t.Fatal("expected error on bad csrf")
	}
	srv.Close()
	if _, err := FetchLiveQuota(http.DefaultClient, srv.URL, "tok"); err == nil {
		t.Fatal("expected error when LS down")
	}
}

func TestBuildQuotaResponseWithoutCockpit(t *testing.T) {
	homeDir := t.TempDir()
	t.Setenv("HOME", homeDir)
	t.Setenv("USERPROFILE", homeDir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", t.TempDir())
	live := &AccountQuota{Email: "a@b.com", IsCurrent: true}
	resp, err := BuildQuotaResponse(live, "a@b.com")
	if err != nil {
		t.Fatal(err)
	}
	if resp.Source != "live" || resp.CockpitInstalled || resp.CockpitHint == "" ||
		resp.CurrentAccount == nil || len(resp.Accounts) != 0 {
		t.Fatalf("unexpected: %+v", resp)
	}
}

func TestFetchLiveQuotaFullClaude5hWithoutResetTime(t *testing.T) {
	const summaryMissing3p5hReset = `{"response":{"groups":[
 {"buckets":[{"bucketId":"gemini-weekly","remainingFraction":0.94,"resetTime":"2030-01-02T00:00:00Z"},{"bucketId":"gemini-5h","remainingFraction":0.83,"resetTime":"2030-01-01T00:00:00Z"}]},
 {"buckets":[{"bucketId":"3p-weekly","remainingFraction":0.796,"resetTime":"2030-01-02T00:00:00Z"},{"bucketId":"3p-5h","remainingFraction":1}]}]}}`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetUserStatus"):
			_, _ = w.Write([]byte(fakeUserStatus))
		case strings.HasSuffix(r.URL.Path, "/RetrieveUserQuotaSummary"):
			_, _ = w.Write([]byte(summaryMissing3p5hReset))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	acc, err := FetchLiveQuota(srv.Client(), srv.URL, "tok")
	if err != nil {
		t.Fatal(err)
	}
	if acc.Claude5h == nil || acc.Claude5h.RemainingPercent != 100 || acc.Claude5h.ResetFriendly != "已就绪" {
		t.Fatalf("expected Claude5h 100%% 已就绪, got %+v", acc.Claude5h)
	}
}

func TestFetchLiveQuotaSuppressesMergedArgon(t *testing.T) {
	const mergedUserStatus = `{"userStatus":{"name":"Seven","email":"a@b.com",
"userTier":{"id":"g1-ultra-tier","name":"Google AI Ultra"},
"cascadeModelConfigData":{"clientModelConfigs":[
 {"label":"Gemini 4 Argon (High)","modelId":"gemini-4-argon-high","quotaInfo":{"remainingFraction":0.57,"resetTime":"2030-01-01T00:00:01Z"}},
 {"label":"Gemini 4 Neon (High)","modelId":"gemini-4-neon-high","quotaInfo":{"remainingFraction":0.57,"resetTime":"2030-01-01T00:00:00Z"}}]}}}`

	const mergedSummary = `{"response":{"groups":[
 {"displayName":"Gemini Models","description":"Models within this group: Gemini 4 Neon, Gemini 4 Carbon, Gemini 4 Argon, Gemini 4 Hydrogen","buckets":[{"bucketId":"gemini-weekly","remainingFraction":0.86,"resetTime":"2030-01-07T00:00:00Z"},{"bucketId":"gemini-5h","remainingFraction":0.57,"resetTime":"2030-01-01T00:00:00Z"}]}]}}`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetUserStatus"):
			_, _ = w.Write([]byte(mergedUserStatus))
		case strings.HasSuffix(r.URL.Path, "/RetrieveUserQuotaSummary"):
			_, _ = w.Write([]byte(mergedSummary))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	acc, err := FetchLiveQuota(srv.Client(), srv.URL, "tok")
	if err != nil {
		t.Fatal(err)
	}
	if acc.Gemini5h == nil || acc.Gemini5h.RemainingPercent != 57 {
		t.Fatalf("expected Gemini5h=57%%, got %+v", acc.Gemini5h)
	}
	if acc.Gemini4Argon != nil {
		t.Fatalf("expected merged Gemini4Argon to be suppressed (nil), got %+v", acc.Gemini4Argon)
	}
}

func TestFetchLiveQuotaParsesBankedResetsReadOnly(t *testing.T) {
	const summaryWithBanked = `{"response":{"groups":[
 {"buckets":[{"bucketId":"gemini-weekly","remainingFraction":0.66,"resetTime":"2030-01-02T00:00:00Z"},{"bucketId":"gemini-5h","remainingFraction":0.12,"resetTime":"2030-01-01T00:00:00Z"}]}
],"bankedResets":[
 {"resetId":"rst-gemini-1","displayLabel":"Gemini 5h Reset","expireTime":"2030-01-15T00:00:00Z","claimable":true,"ineligibleReason":"QUOTA_SUMMARY_BANKED_RESET_INELIGIBLE_REASON_UNSPECIFIED","remainingCount":2,"bucketIds":["gemini-5h","gemini-5h"]},
 {"resetId":"rst-claude-1","displayLabel":"Claude Reset","expireTime":"2030-01-20T00:00:00Z","claimable":false,"ineligibleReason":"QUOTA_SUMMARY_BANKED_RESET_INELIGIBLE_REASON_USAGE_BELOW_THRESHOLD","remainingCount":1,"bucketIds":["3p-5h"]},
 {"resetId":"rst-empty","displayLabel":"Used Up","claimable":false,"remainingCount":0,"bucketIds":["gemini-5h"]}
]}}`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetUserStatus"):
			_, _ = w.Write([]byte(fakeUserStatus))
		case strings.HasSuffix(r.URL.Path, "/RetrieveUserQuotaSummary"):
			_, _ = w.Write([]byte(summaryWithBanked))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	acc, err := FetchLiveQuota(srv.Client(), srv.URL, "tok")
	if err != nil {
		t.Fatal(err)
	}
	if len(acc.BankedResets) != 2 {
		t.Fatalf("expected 2 active banked resets (zero-count filtered), got %+v", acc.BankedResets)
	}
	first := acc.BankedResets[0]
	if first.ResetID != "rst-gemini-1" || first.DisplayLabel != "Gemini 5h Reset" || !first.Claimable ||
		first.IneligibleReason != "" || first.RemainingCount != 2 || len(first.BucketIDs) != 1 || first.BucketIDs[0] != "gemini-5h" {
		t.Fatalf("unexpected first banked reset: %+v", first)
	}
	second := acc.BankedResets[1]
	if second.ResetID != "rst-claude-1" || second.Claimable || second.IneligibleReason != "USAGE_BELOW_THRESHOLD" ||
		second.RemainingCount != 1 || len(second.BucketIDs) != 1 || second.BucketIDs[0] != "3p-5h" {
		t.Fatalf("unexpected second banked reset: %+v", second)
	}
}

func TestBuildQuotaResponseNonLiveFallbackSkipsCalibrationWriteAndPromotesUnlistedLive(t *testing.T) {
	homeDir := t.TempDir()
	cockpitDir := t.TempDir()
	t.Setenv("HOME", homeDir)
	t.Setenv("USERPROFILE", homeDir)
	t.Setenv("MULTIGRAVITY_DATA_DIR", "")
	t.Setenv("COCKPIT_DATA_DIR", "")
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", cockpitDir)
	ResetQuotaEstimateCaches()
	t.Cleanup(ResetQuotaEstimateCaches)

	// Seed a Cockpit index + stale disk cache for old@example.com.
	if err := os.WriteFile(filepath.Join(cockpitDir, legacyAccountsIndexName), []byte(`{
		"current_account_id": "acc-old",
		"accounts": [{"id": "acc-old", "email": "old@example.com", "name": "Old"}]
	}`), 0600); err != nil {
		t.Fatal(err)
	}
	cacheDir := filepath.Join(cockpitDir, "cache", "quota_api_v1_desktop", "authorized")
	if err := os.MkdirAll(cacheDir, 0755); err != nil {
		t.Fatal(err)
	}
	staleAt := time.Now().Add(-28 * time.Hour).UnixMilli()
	if err := os.WriteFile(filepath.Join(cacheDir, quotaCacheFileName("old@example.com")), []byte(`{
		"updatedAt": `+strconv.FormatInt(staleAt, 10)+`,
		"payload": {
			"quota_summary": {
				"groups": [{
					"buckets": [
						{"bucketId": "gemini-weekly", "remainingFraction": 0.33, "resetTime": "2030-01-07T00:00:00Z"}
					]
				}]
			}
		}
	}`), 0644); err != nil {
		t.Fatal(err)
	}

	calPath := filepath.Join(homeDir, ".multigravity", quotaCalFilename)

	// 1. Non-live fallback (live == nil) must NOT create or mutate quota_calibration.json.
	respFallback, err := BuildQuotaResponse(nil, "old@example.com")
	if err != nil {
		t.Fatalf("BuildQuotaResponse(nil): %v", err)
	}
	if respFallback.CurrentAccount == nil || respFallback.CurrentAccount.Email != "old@example.com" {
		t.Fatalf("unexpected fallback account: %+v", respFallback.CurrentAccount)
	}
	if _, statErr := os.Stat(calPath); !os.IsNotExist(statErr) {
		t.Fatalf("non-live Cockpit fallback must not write %s (statErr=%v)", calPath, statErr)
	}

	// 2. Live account not present in Cockpit index must become CurrentAccount and persist calibration.
	liveNew := &AccountQuota{
		ID:               "live:fresh@example.com",
		Email:            "fresh@example.com",
		SubscriptionTier: "ULTRA",
		IsCurrent:        true,
		UpdatedAt:        time.Now().UnixMilli(),
		GeminiWeekly: &QuotaMetric{
			RemainingFraction: 0.88,
			RemainingPercent:  88,
			ResetTime:         time.Now().Add(6 * 24 * time.Hour).Format(time.RFC3339),
		},
	}
	respLive, err := BuildQuotaResponse(liveNew, "fresh@example.com")
	if err != nil {
		t.Fatalf("BuildQuotaResponse(liveNew): %v", err)
	}
	if respLive.CurrentAccount == nil || respLive.CurrentAccount.Email != "fresh@example.com" {
		t.Fatalf("unlisted live account must become CurrentAccount, got %+v", respLive.CurrentAccount)
	}
	for _, acc := range respLive.Accounts {
		if acc.IsCurrent {
			t.Fatalf("stale Cockpit account must not stay IsCurrent when unlisted live account is active: %+v", acc)
		}
	}
	if _, statErr := os.Stat(calPath); statErr != nil {
		t.Fatalf("live quota merge should persist %s, got statErr=%v", calPath, statErr)
	}
}

func TestBuildQuotaResponseMarksUnoverlaidCockpitBucketsAsCachedFallback(t *testing.T) {
	if got := LiveQuotaClient().Timeout; got != 5*time.Second {
		t.Fatalf("LiveQuotaClient().Timeout = %v, want 5s", got)
	}

	homeDir := t.TempDir()
	cockpitDir := t.TempDir()
	t.Setenv("HOME", homeDir)
	t.Setenv("USERPROFILE", homeDir)
	t.Setenv("MULTIGRAVITY_DATA_DIR", "")
	t.Setenv("COCKPIT_DATA_DIR", "")
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", cockpitDir)
	InvalidateQuotaCache()
	ResetQuotaEstimateCaches()
	t.Cleanup(func() {
		InvalidateQuotaCache()
		ResetQuotaEstimateCaches()
	})

	if err := os.WriteFile(filepath.Join(cockpitDir, legacyAccountsIndexName), []byte(`{
		"current_account_id": "acc-1",
		"accounts": [{"id": "acc-1", "email": "u@example.com", "name": "U"}]
	}`), 0600); err != nil {
		t.Fatal(err)
	}
	cacheDir := filepath.Join(cockpitDir, "cache", "quota_api_v1_desktop", "authorized")
	if err := os.MkdirAll(cacheDir, 0755); err != nil {
		t.Fatal(err)
	}
	staleAt := time.Now().Add(-12 * time.Hour).UnixMilli()
	if err := os.WriteFile(filepath.Join(cacheDir, quotaCacheFileName("u@example.com")), []byte(`{
		"updatedAt": `+strconv.FormatInt(staleAt, 10)+`,
		"payload": {
			"subscription_tier": "ULTRA",
			"quota_summary": {
				"groups": [{
					"buckets": [
						{"bucketId": "gemini-5h", "remainingFraction": 0.88, "resetTime": "2030-01-01T00:00:00Z"},
						{"bucketId": "gemini-weekly", "remainingFraction": 0.96, "resetTime": "2030-01-07T00:00:00Z"}
					]
				}]
			}
		}
	}`), 0644); err != nil {
		t.Fatal(err)
	}

	// Simulate RetrieveUserQuotaSummary failing while GetUserStatus succeeded:
	// Gemini5h is live (0.50), GeminiWeekly is nil.
	partialLive := &AccountQuota{
		ID:               "live:u@example.com",
		Email:            "u@example.com",
		SubscriptionTier: "ULTRA",
		IsCurrent:        true,
		UpdatedAt:        time.Now().UnixMilli(),
		Gemini5h: &QuotaMetric{
			RemainingFraction: 0.50,
			RemainingPercent:  50,
			ResetTime:         "2030-01-01T05:00:00Z",
		},
	}

	resp, err := BuildQuotaResponse(partialLive, "u@example.com")
	if err != nil {
		t.Fatalf("BuildQuotaResponse(partialLive): %v", err)
	}
	cur := resp.CurrentAccount
	if cur == nil || cur.Gemini5h == nil || cur.GeminiWeekly == nil {
		t.Fatalf("expected overlaid Gemini5h and fallback GeminiWeekly, got %+v", cur)
	}
	if cur.Gemini5h.IsCachedFallback || cur.Gemini5h.RemainingPercent != 50 {
		t.Fatalf("live Gemini5h must stay fresh (not cached fallback): %+v", cur.Gemini5h)
	}
	if !cur.GeminiWeekly.IsCachedFallback || cur.GeminiWeekly.RemainingPercent != 96 {
		t.Fatalf("stale Cockpit GeminiWeekly must be tagged IsCachedFallback=true: %+v", cur.GeminiWeekly)
	}

	// Verify calibration did NOT persist an entry for the cached-fallback GeminiWeekly bucket.
	quotaCalMu.Lock()
	_, hasWeeklyCal := quotaCalEntries["u@example.com|gemini_weekly"]
	_, has5hCal := quotaCalEntries["u@example.com|gemini_5h"]
	quotaCalMu.Unlock()
	if hasWeeklyCal {
		t.Fatalf("cached-fallback GeminiWeekly must not mutate quota_calibration.json")
	}
	if !has5hCal {
		t.Fatalf("live Gemini5h should still be tracked in quota_calibration")
	}
}

func TestQuotaEstimateIgnoresTransientWeeklyShardFlapAndSelfHeals(t *testing.T) {
	homeDir := t.TempDir()
	t.Setenv("HOME", homeDir)
	t.Setenv("USERPROFILE", homeDir)
	t.Setenv("MULTIGRAVITY_DATA_DIR", "")
	t.Setenv("COCKPIT_DATA_DIR", "")
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", "")
	ResetQuotaEstimateCaches()
	t.Cleanup(ResetQuotaEstimateCaches)

	baseNow := time.Date(2026, 12, 2, 3, 25, 0, 0, time.UTC)
	realReset := time.Date(2026, 12, 8, 6, 5, 12, 0, time.UTC)
	fakeReset := time.Date(2026, 12, 8, 19, 30, 0, 0, time.UTC)

	makeResp := func(frac float64, reset time.Time) *CockpitQuotaResponse {
		acc := AccountQuota{
			ID:               "acc-1",
			Email:            "u@example.com",
			SubscriptionTier: "ULTRA",
			IsCurrent:        true,
			GeminiWeekly: &QuotaMetric{
				RemainingFraction: frac,
				RemainingPercent:  frac * 100,
				ResetTime:         reset.Format(time.RFC3339),
			},
		}
		return &CockpitQuotaResponse{CurrentAccount: &acc, Accounts: []AccountQuota{acc}}
	}

	// 1. Seed normal live cycle at 75.3% with realReset.
	ApplyQuotaTokenEstimates(makeResp(0.753, realReset), baseNow)

	// 2. Transient 5-minute upstream shard flap to 100% + fakeReset (13.5h ahead, < 6m confirm window).
	ApplyQuotaTokenEstimates(makeResp(1.00, fakeReset), baseNow.Add(5*time.Minute))
	ApplyQuotaTokenEstimates(makeResp(1.00, fakeReset), baseNow.Add(9*time.Minute))

	quotaCalMu.Lock()
	ent := quotaCalEntries["u@example.com|gemini_weekly"]
	quotaCalMu.Unlock()
	if ent.LastResetMs != realReset.UnixMilli() {
		t.Fatalf("transient 5m shard flap must not overwrite LastResetMs: got %d, want %d", ent.LastResetMs, realReset.UnixMilli())
	}
	if ent.FullStartResetMs == fakeReset.UnixMilli() {
		t.Fatalf("transient 5m shard flap must not pollute FullStartResetMs with fakeReset")
	}

	// 3. Roll back to realReset: entry stays clean.
	ApplyQuotaTokenEstimates(makeResp(0.753, realReset), baseNow.Add(10*time.Minute))

	// 4. Self-heal check: if a prior disk entry had a polluted future FullStartResetMs, next real tick clears it.
	quotaCalMu.Lock()
	corrupt := quotaCalEntries["u@example.com|gemini_weekly"]
	corrupt.FullStartResetMs = fakeReset.UnixMilli()
	quotaCalEntries["u@example.com|gemini_weekly"] = corrupt
	quotaCalMu.Unlock()

	ApplyQuotaTokenEstimates(makeResp(0.74, realReset), baseNow.Add(15*time.Minute))
	quotaCalMu.Lock()
	healed := quotaCalEntries["u@example.com|gemini_weekly"]
	quotaCalMu.Unlock()
	if healed.FullStartResetMs == fakeReset.UnixMilli() {
		t.Fatalf("polluted future FullStartResetMs should have been cleared on real cycle tick: %+v", healed)
	}
}

func TestFetchLiveQuotaHasAuthTokenOrgAndPlanManagerOnly(t *testing.T) {
	const summaryPlanMgr = `{"response":{"groups":[
 {"buckets":[{"bucketId":"gemini-5h","remainingFraction":0.5,"resetTime":"2030-01-01T00:00:00Z"}]}
],"bankedResets":[
 {"resetId":"rst-pm-1","displayLabel":"Workspace Reset","expireTime":"2030-01-25T00:00:00Z","claimable":false,"ineligibleReason":"QUOTA_SUMMARY_BANKED_RESET_INELIGIBLE_REASON_PLAN_MANAGER_ONLY","remainingCount":3,"bucketIds":["gemini-5h"]}
]}}`
	const fakeHasAuth = `{"hasToken":true,"licenseType":"LICENSE_TYPE_WORKSPACE","organizationName":"Acme Corp"}`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetUserStatus"):
			_, _ = w.Write([]byte(fakeUserStatus))
		case strings.HasSuffix(r.URL.Path, "/RetrieveUserQuotaSummary"):
			_, _ = w.Write([]byte(summaryPlanMgr))
		case strings.HasSuffix(r.URL.Path, "/HasAuthToken"):
			_, _ = w.Write([]byte(fakeHasAuth))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	acc, err := FetchLiveQuota(srv.Client(), srv.URL, "tok")
	if err != nil {
		t.Fatal(err)
	}
	if acc.OrganizationName != "Acme Corp" || acc.LicenseType != "WORKSPACE" {
		t.Fatalf("expected org=Acme Corp license=WORKSPACE, got org=%q license=%q", acc.OrganizationName, acc.LicenseType)
	}
	if len(acc.BankedResets) != 1 || acc.BankedResets[0].IneligibleReason != "PLAN_MANAGER_ONLY" {
		t.Fatalf("expected PLAN_MANAGER_ONLY banked reset, got %+v", acc.BankedResets)
	}

	// Verify live overlay propagates OrganizationName and LicenseType when Cockpit is installed.
	dir := t.TempDir()
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", dir)
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	if err := os.WriteFile(filepath.Join(dir, "accounts.json"), []byte(`{"current_account_id":"acc-1","accounts":[{"id":"acc-1","email":"a@b.com","name":"Seven"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "accounts"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "accounts", "acc-1.json"), []byte(`{"id":"acc-1","email":"a@b.com","name":"Seven","quota":{"subscription_tier":"g1-ultra-tier","models":[]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	InvalidateQuotaCache()

	resp, err := BuildQuotaResponse(acc, acc.Email)
	if err != nil {
		t.Fatal(err)
	}
	if resp.CurrentAccount == nil || resp.CurrentAccount.OrganizationName != "Acme Corp" || resp.CurrentAccount.LicenseType != "WORKSPACE" {
		t.Fatalf("expected live overlay to propagate org & license, got %+v", resp.CurrentAccount)
	}
}

func TestClaimBankedQuotaResetSuccessAndOverlay(t *testing.T) {
	var gotResetID, gotRequestID, gotToken string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/ClaimBankedQuotaReset") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		gotToken = r.Header.Get("x-codeium-csrf-token")
		var body struct {
			ResetID   string `json:"resetId"`
			RequestID string `json:"requestId"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		gotResetID = body.ResetID
		gotRequestID = body.RequestID
		_, _ = w.Write([]byte(`{
			"response": {
				"quotaSummary": {
					"groups": [
						{"displayName": "Gemini", "buckets": [
							{"bucketId": "gemini-5h", "remainingFraction": 1.0, "resetTime": "2030-01-20T05:00:00Z"},
							{"bucketId": "gemini-weekly", "remainingFraction": 1.0, "resetTime": "2030-01-27T00:00:00Z"}
						]}
					],
					"bankedResets": [
						{"resetId": "rst-2", "displayLabel": "Ultra Reset", "expireTime": "2030-02-10T00:00:00Z", "claimable": false, "ineligibleReason": "USAGE_BELOW_THRESHOLD", "remainingCount": 1, "bucketIds": ["gemini-5h", "gemini-weekly"]}
					]
				}
			}
		}`))
	}))
	defer srv.Close()

	res, err := ClaimBankedQuotaReset(t.Context(), srv.Client(), srv.URL, "csrf-xyz", "rst-1", "")
	if err != nil {
		t.Fatalf("ClaimBankedQuotaReset error: %v", err)
	}
	if gotResetID != "rst-1" || gotRequestID == "" || gotToken != "csrf-xyz" {
		t.Fatalf("unexpected upstream request: resetId=%q requestId=%q token=%q", gotResetID, gotRequestID, gotToken)
	}
	if !res.HasSummary() {
		t.Fatal("expected ClaimBankedQuotaResetResult.HasSummary() == true")
	}

	gLow := 0.12
	acc := &AccountQuota{
		Email:            "u@example.com",
		SubscriptionTier: "ULTRA",
		Gemini5h:         makeMetric(&gLow, ""),
		GeminiWeekly:     makeMetric(&gLow, ""),
	}
	res.ApplyTo(acc)
	if acc.Gemini5h == nil || acc.Gemini5h.RemainingPercent != 100 || acc.GeminiWeekly == nil || acc.GeminiWeekly.RemainingPercent != 100 {
		t.Fatalf("expected Gemini 5h & weekly restored to 100%%, got 5h=%+v wk=%+v", acc.Gemini5h, acc.GeminiWeekly)
	}
	if len(acc.BankedResets) != 1 || acc.BankedResets[0].ResetID != "rst-2" || acc.BankedResets[0].RemainingCount != 1 {
		t.Fatalf("unexpected post-claim banked resets: %+v", acc.BankedResets)
	}
}

func TestClaimBankedQuotaResetValidationAndErrorMapping(t *testing.T) {
	if _, err := ClaimBankedQuotaReset(t.Context(), nil, "http://127.0.0.1:1", "tok", "  ", ""); err == nil {
		t.Fatal("expected error for blank reset_id")
	}
	if _, err := ClaimBankedQuotaReset(t.Context(), nil, "http://127.0.0.1:1", "tok", "bad id\n", ""); err == nil {
		t.Fatal("expected error for unsafe reset_id")
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusPreconditionFailed)
		_, _ = w.Write([]byte(`{"code":"failed_precondition","message":"banked reset is not claimable"}`))
	}))
	defer srv.Close()

	_, err := ClaimBankedQuotaReset(t.Context(), srv.Client(), srv.URL, "tok", "rst-1", "req-fixed")
	var claimErr *BankedResetClaimError
	if !errors.As(err, &claimErr) {
		t.Fatalf("expected BankedResetClaimError, got %T: %v", err, err)
	}
	if claimErr.Code != "failed_precondition" || claimErr.StatusCode != http.StatusPreconditionFailed {
		t.Fatalf("unexpected claimErr: %+v", claimErr)
	}
}

func TestFetchLiveQuotaDistinguishesSignOutFromTransientError(t *testing.T) {
	signOutSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetUserStatus"):
			_, _ = w.Write([]byte(`{"userStatus":{"name":"","email":""}}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer signOutSrv.Close()

	_, err := FetchLiveQuota(signOutSrv.Client(), signOutSrv.URL, "tok")
	if !errors.Is(err, ErrNoSignedInUser) {
		t.Fatalf("expected errors.Is(err, ErrNoSignedInUser) on empty email, got %v", err)
	}

	transientSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer transientSrv.Close()

	_, err = FetchLiveQuota(transientSrv.Client(), transientSrv.URL, "tok")
	if err == nil {
		t.Fatal("expected error on HTTP 503")
	}
	if errors.Is(err, ErrNoSignedInUser) {
		t.Fatalf("HTTP 503 must NOT match ErrNoSignedInUser, got %v", err)
	}
}

func TestFetchLiveQuota_TierNormalizationAndIDFallback(t *testing.T) {
	cases := []struct {
		name     string
		tierName string
		tierID   string
		planName string
		wantTier string
	}{
		{
			name:     "Starter display name maps directly to FREE",
			tierName: "Antigravity Starter Quota",
			tierID:   "",
			wantTier: "FREE",
		},
		{
			name:     "Unrecognized display name falls back to userTier.id",
			tierName: "Custom Plan Label",
			tierID:   "g1-pro-tier",
			wantTier: "PRO",
		},
		{
			name:     "Unrecognized Name and ID fall back to planName",
			tierName: "Custom Label",
			tierID:   "custom-id",
			planName: "Google AI Ultra",
			wantTier: "ULTRA",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case strings.HasSuffix(r.URL.Path, "/GetUserStatus"):
					payload := map[string]any{
						"userStatus": map[string]any{
							"name":  "Tester",
							"email": "tester@example.com",
							"userTier": map[string]any{
								"id":   tc.tierID,
								"name": tc.tierName,
							},
							"planStatus": map[string]any{
								"planInfo": map[string]any{
									"planName": tc.planName,
								},
							},
						},
					}
					_ = json.NewEncoder(w).Encode(payload)
				case strings.HasSuffix(r.URL.Path, "/RetrieveUserQuotaSummary"):
					_, _ = w.Write([]byte(`{"response":{"groups":[{"buckets":[{"bucketId":"gemini-weekly","remainingFraction":0.8,"resetTime":"2030-01-20T00:00:00Z"}]}]}}`))
				default:
					_, _ = w.Write([]byte(`{}`))
				}
			}))
			defer srv.Close()

			acc, err := FetchLiveQuota(srv.Client(), srv.URL, "tok")
			if err != nil {
				t.Fatalf("FetchLiveQuota failed: %v", err)
			}
			if acc.SubscriptionTier != tc.wantTier {
				t.Fatalf("SubscriptionTier = %q, want %q", acc.SubscriptionTier, tc.wantTier)
			}
		})
	}
}
