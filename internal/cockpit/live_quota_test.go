package cockpit

import (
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
	t.Setenv("HOME", t.TempDir())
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
