package cockpit

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func setupIsolatedCockpitHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", home)
	t.Setenv("MULTIGRAVITY_DATA_DIR", filepath.Join(home, ".multigravity"))
	t.Setenv("ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")
	invalidateCockpitConfigCache()
	return home
}

func TestSwarmFix_NoUnverifiedReportPortTokenLeak(t *testing.T) {
	home := setupIsolatedCockpitHome(t)
	origFindPIDs := findCockpitPIDsFn
	findCockpitPIDsFn = func() []int { return nil }
	t.Cleanup(func() { findCockpitPIDsFn = origFindPIDs })

	var leakedToken atomic.Bool
	fakeListener := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.Header.Get("Authorization"), "super-secret-report-token") ||
			strings.Contains(r.Header.Get("X-Report-Token"), "super-secret-report-token") ||
			strings.Contains(r.URL.RawQuery, "super-secret-report-token") {
			leakedToken.Store(true)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	defer fakeListener.Close()

	u, err := url.Parse(fakeListener.URL)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatalf("parse port: %v", err)
	}

	cockpitDir := filepath.Join(home, ".antigravity_cockpit")
	if err := os.MkdirAll(cockpitDir, 0o700); err != nil {
		t.Fatalf("mkdir cockpitDir: %v", err)
	}
	cfgRaw := fmt.Sprintf(`{"report_enabled":true,"report_port":%d,"report_token":"super-secret-report-token"}`, port)
	if err := os.WriteFile(filepath.Join(cockpitDir, "config.json"), []byte(cfgRaw), 0o600); err != nil {
		t.Fatalf("write config.json: %v", err)
	}
	invalidateCockpitConfigCache()
	portCacheMutex.Lock()
	cachedReportPort = 0
	cachedReportExpiry = time.Time{}
	portCacheMutex.Unlock()

	status, err := runCockpitBackupRefresh([]string{"backup-acc-1"})
	if err != nil {
		t.Fatalf("unexpected error from runCockpitBackupRefresh when offline: %v", err)
	}
	if status != RefreshStatusCockpitOffline {
		t.Fatalf("expected %q when configured report_port fails verification, got %q", RefreshStatusCockpitOffline, status)
	}
	if leakedToken.Load() {
		t.Fatalf("ReportToken leaked to unverified local listener on fallback")
	}
}

func TestSwarmFix_ResolveActiveWsPortRejectsUnownedConfiguredPort(t *testing.T) {
	home := setupIsolatedCockpitHome(t)
	origFindPIDs := findCockpitPIDsFn
	findCockpitPIDsFn = func() []int { return nil }
	t.Cleanup(func() { findCockpitPIDsFn = origFindPIDs })

	var hits atomic.Int32
	fakeWS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusUpgradeRequired)
	}))
	defer fakeWS.Close()

	u, _ := url.Parse(fakeWS.URL)
	unownedPort, _ := strconv.Atoi(u.Port())

	cockpitDir := filepath.Join(home, ".antigravity_cockpit")
	if err := os.MkdirAll(cockpitDir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	cfgRaw := fmt.Sprintf(`{"ws_port":%d}`, unownedPort)
	if err := os.WriteFile(filepath.Join(cockpitDir, "config.json"), []byte(cfgRaw), 0o600); err != nil {
		t.Fatalf("write config.json: %v", err)
	}
	invalidateCockpitConfigCache()
	portCacheMutex.Lock()
	cachedWsPort = 0
	cachedWsExpiry = time.Time{}
	portCacheMutex.Unlock()

	gotPort, _, err := ResolveActiveWsPort()
	if err == nil && gotPort == unownedPort {
		t.Fatalf("ResolveActiveWsPort accepted unowned configured ws_port %d without trusted PID ownership", unownedPort)
	}
	if hits.Load() != 0 {
		t.Fatalf("ResolveActiveWsPort probed unowned configured ws_port %d (%d hits)", unownedPort, hits.Load())
	}
}

func TestSwarmFix_HTTPClientsRejectAuthRedirects(t *testing.T) {
	dummyReq, _ := http.NewRequest(http.MethodPost, "https://evil.example/steal", nil)
	clients := []struct {
		name   string
		client *http.Client
	}{
		{"cockpitHTTPClient", cockpitHTTPClient},
		{"liveQuotaHTTPClient", liveQuotaHTTPClient},
		{"liveUserHTTPClient", liveUserHTTPClient},
	}
	for _, tc := range clients {
		if tc.client == nil || tc.client.CheckRedirect == nil {
			t.Fatalf("%s missing CheckRedirect guard", tc.name)
		}
		if err := tc.client.CheckRedirect(dummyReq, []*http.Request{dummyReq}); err != http.ErrUseLastResponse {
			t.Fatalf("%s CheckRedirect returned %v, want http.ErrUseLastResponse", tc.name, err)
		}
	}
}

func TestSwarmFix_CheckSafePublicHTTPSRedirect(t *testing.T) {
	blocked := []string{
		"http://1.1.1.1/downgrade",
		"https://localhost/admin",
		"https://foo.local/secret",
		"https://meta.internal/v1",
		"https://127.0.0.1/loopback",
		"https://10.0.0.5/private",
		"https://169.254.169.254/latest/meta-data/",
		"https://100.64.0.1/cgnat",
		"https://198.18.0.1/benchmark",
		"https://240.0.0.1/reserved",
		"https://[::1]/loopback6",
		"https://[fe80::1]/linklocal",
		"https://[64:ff9b::169.254.169.254]/nat64",
		"https://[64:ff9b:1::10.0.0.1]/nat64-local",
		"https://[2002:a00:1::1]/6to4",
		"https://[2001:0:4136:e378:8000:63bf:3fff:fdd2]/teredo",
	}
	for _, raw := range blocked {
		req, err := http.NewRequest(http.MethodGet, raw, nil)
		if err != nil {
			t.Fatalf("new req %q: %v", raw, err)
		}
		if err := checkSafePublicHTTPSRedirect(req, []*http.Request{req}); err == nil {
			t.Fatalf("expected checkSafePublicHTTPSRedirect to block %q", raw)
		}
		// Direct RoundTrip via publicFXHTTPClient must also reject non-public targets via DialContext.
		if _, err := publicFXHTTPClient.Do(req); err == nil {
			t.Fatalf("expected publicFXHTTPClient.Do to reject %q", raw)
		}
	}

	okReq, _ := http.NewRequest(http.MethodGet, "https://1.1.1.1/rates", nil)
	if err := checkSafePublicHTTPSRedirect(okReq, []*http.Request{okReq}); err != nil {
		t.Fatalf("expected public HTTPS IP redirect to be allowed, got: %v", err)
	}
	// Exceeding max hops (>5) must be blocked.
	tooMany := make([]*http.Request, 6)
	for i := range tooMany {
		tooMany[i] = okReq
	}
	if err := checkSafePublicHTTPSRedirect(okReq, tooMany); err == nil {
		t.Fatalf("expected >5 redirects to be rejected")
	}
}

func TestSwarmFix_ErrorSnippetTruncationAndTokenRedaction(t *testing.T) {
	longBody := []byte(strings.Repeat("A", 400))
	snippet := truncateCockpitErrSnippet(longBody, 256)
	if len(snippet) != 259 || !strings.HasSuffix(snippet, "...") {
		t.Fatalf("unexpected truncated snippet len=%d suffix=%q", len(snippet), snippet[len(snippet)-5:])
	}
	if got := truncateCockpitErrSnippet([]byte("  short err \n"), 256); got != "short err" {
		t.Fatalf("short snippet mismatch: %q", got)
	}

	for _, shortTok := range []string{"a", "1234", "short12345"} {
		redacted := redactTokenDisplay(shortTok)
		if strings.Contains(redacted, shortTok) {
			t.Fatalf("redactTokenDisplay(%q) leaked plaintext: %q", shortTok, redacted)
		}
	}
	if got := redactTokenDisplay("abcdefghijklmnop"); got != "abc...nop" {
		t.Fatalf("unexpected long token redaction: %q, want abc...nop", got)
	}
}

func TestSwarmFix_SafeAccountFileIDAndBuildQuotaEpoch(t *testing.T) {
	for _, bad := range []string{"", ".", "..", "../secret", "a/b", `a\b`, "bad\x00id"} {
		if isSafeAccountFileID(bad) {
			t.Fatalf("expected isSafeAccountFileID(%q) == false", bad)
		}
	}
	if !isSafeAccountFileID("acc_1234-abcd") {
		t.Fatalf("expected valid account ID to pass isSafeAccountFileID")
	}

	setupIsolatedCockpitHome(t)
	eBefore := CurrentAccountEpoch()
	live := &AccountQuota{
		Email:    "user@example.com",
		Gemini5h: &QuotaMetric{RemainingFraction: 0.85, RemainingPercent: 85},
	}
	resp, err := BuildQuotaResponse(live, "user@example.com")
	if err != nil {
		t.Fatalf("BuildQuotaResponse failed: %v", err)
	}
	if resp.AccountEpoch < eBefore {
		t.Fatalf("expected AccountEpoch >= %d, got %d", eBefore, resp.AccountEpoch)
	}
	eAfter := BumpAccountEpoch()
	if resp.AccountEpoch >= eAfter {
		t.Fatalf("pre-bump snapshot epoch %d must remain < post-bump epoch %d", resp.AccountEpoch, eAfter)
	}
}

func TestSwarmFix_SwitchAccountOfflineWSDoesNotQuitIDE(t *testing.T) {
	home := setupIsolatedCockpitHome(t)
	origFindPIDs := findCockpitPIDsFn
	findCockpitPIDsFn = func() []int { return nil }
	t.Cleanup(func() { findCockpitPIDsFn = origFindPIDs })

	origQuit := quitAntigravityBeforeSwitch
	var quitCalls atomic.Int32
	quitAntigravityBeforeSwitch = func() error {
		quitCalls.Add(1)
		return nil
	}
	t.Cleanup(func() { quitAntigravityBeforeSwitch = origQuit })

	// Bind and immediately close a local port so WS dial fails cleanly without hanging.
	tmpSrv := httptest.NewServer(http.NotFoundHandler())
	u, _ := url.Parse(tmpSrv.URL)
	closedPort, _ := strconv.Atoi(u.Port())
	tmpSrv.Close()

	cockpitDir := filepath.Join(home, ".antigravity_cockpit")
	if err := os.MkdirAll(cockpitDir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	infoBytes, _ := json.Marshal(CockpitServerInfo{
		WsPort:    closedPort,
		AuthToken: "test-token",
		PID:       999999,
	})
	if err := os.WriteFile(filepath.Join(cockpitDir, "server.json"), infoBytes, 0o600); err != nil {
		t.Fatalf("write server.json: %v", err)
	}
	portCacheMutex.Lock()
	cachedWsPort = 0
	cachedWsExpiry = time.Time{}
	portCacheMutex.Unlock()

	if err := SwitchAccount("acc-offline-test"); err == nil {
		t.Fatalf("expected SwitchAccount to fail when Cockpit WS is offline")
	}
	if got := quitCalls.Load(); got != 0 {
		t.Fatalf("offline Cockpit WS must NOT kill running IDE before dial succeeds: quitCalls=%d", got)
	}
}

func TestSwarmFix_ConcurrencyRaceSafety(t *testing.T) {
	setupIsolatedCockpitHome(t)
	ResetQuotaEstimateCaches()
	t.Cleanup(func() {
		FlushModelSpeedStats()
		ResetQuotaEstimateCaches()
	})

	alerter := newQuotaAlerter(QuotaAlertConfig{
		WarnFraction:     0.2,
		CriticalFraction: 0.1,
	})

	var wg sync.WaitGroup
	for g := 0; g < 6; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			now := time.Now()
			for i := 0; i < 20; i++ {
				RecordSlashCommandUsage(fmt.Sprintf("cmd-%d", (id+i)%5))
				_ = GetSlashCommandUsageStats()

				RecordModelSpeedSample("gemini-4-neon", 45.0+float64(i), 0.8, fmt.Sprintf("resp-%d-%d", id, i), now)
				_ = SnapshotModelSpeedStats()

				_, _, _ = SnapshotFXRates()
				_ = ResolveModelPriceRate("gemini-4-neon")

				RecordPoolUsageEvent(now, "gemini-4-neon", 1000, 200, 400, fmt.Sprintf("pool-%d-%d", id, i))

				alerter.Observe(&CockpitQuotaResponse{
					AccountEpoch: CurrentAccountEpoch(),
					CurrentAccount: &AccountQuota{
						ID:       "acc-1",
						Email:    "user@example.com",
						Gemini5h: &QuotaMetric{RemainingFraction: 0.5, RemainingPercent: 50},
					},
				}, "user@example.com")
			}
		}(g)
	}
	wg.Wait()
	FlushModelSpeedStats()
	FlushQuotaEstimateCaches()
}

func TestSwarmFix_DiscoveryRejectsUnownedServerJsonAnd401ReportPort(t *testing.T) {
	home := setupIsolatedCockpitHome(t)
	origFindPIDs := findCockpitPIDsFn
	origOwner := checkPortOwnerFn
	findCockpitPIDsFn = func() []int { return nil }
	checkPortOwnerFn = func(int, []int) bool { return false }
	t.Cleanup(func() {
		findCockpitPIDsFn = origFindPIDs
		checkPortOwnerFn = origOwner
	})

	// 1. Unowned server.json WS listener must be rejected (zero probes/token leakage).
	var wsHits atomic.Int32
	rogueWS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wsHits.Add(1)
		w.WriteHeader(http.StatusSwitchingProtocols)
	}))
	defer rogueWS.Close()
	uWS, _ := url.Parse(rogueWS.URL)
	wsPort, _ := strconv.Atoi(uWS.Port())

	cockpitDir := filepath.Join(home, ".antigravity_cockpit")
	_ = os.MkdirAll(cockpitDir, 0o700)
	infoRaw, _ := json.Marshal(CockpitServerInfo{WsPort: wsPort, AuthToken: "stale-secret", PID: 12345})
	_ = os.WriteFile(filepath.Join(cockpitDir, "server.json"), infoRaw, 0o600)
	InvalidatePortCache()

	if gotPort, _, err := ResolveActiveWsPort(); err == nil || gotPort == wsPort {
		t.Fatalf("ResolveActiveWsPort trusted unowned serverJsonPort %d (err=%v)", gotPort, err)
	}
	if wsHits.Load() != 0 {
		t.Fatalf("ResolveActiveWsPort probed unowned serverJsonPort (%d hits)", wsHits.Load())
	}

	// 2. Unowned 401-only listener on configured report_port must NOT be accepted.
	rogueReport := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer rogueReport.Close()
	uRep, _ := url.Parse(rogueReport.URL)
	repPort, _ := strconv.Atoi(uRep.Port())
	InvalidatePortCache()

	if gotPort, err := ResolveActiveReportPort("secret-tok", repPort); err == nil || gotPort == repPort {
		t.Fatalf("ResolveActiveReportPort accepted unowned 401-only listener on port %d (err=%v)", gotPort, err)
	}
}

func TestSwarmFix_TokenHistoryConcurrentInsertPreserved(t *testing.T) {
	ledger := &tokenHistoryLedger{
		Version: 2,
		Sessions: map[string]ledgerSession{
			"antigravity:concurrent-new": {
				Source: "antigravity",
				Days: map[string]DailyTokenRecord{
					"2026-12-12": {
						Models: map[string]int64{"default": 4200},
						ModelDetails: map[string]*ModelTokenBreakdown{
							"default": {Total: 4200, Input: 3000, Output: 1200, Steps: 2},
						},
					},
				},
			},
			"antigravity:snapshotted": {
				Source: "antigravity",
				Days: map[string]DailyTokenRecord{
					"2026-12-12": {
						Models: map[string]int64{"default": 900},
					},
				},
			},
		},
	}

	// preResolved only contains "antigravity:snapshotted" (simulating "concurrent-new" arriving while historyMu was unlocked).
	preResolved := map[string]string{
		"antigravity:snapshotted": "gemini-4-neon",
	}
	sanitizeLedgerDefaultEntriesWithResolved(ledger, nil, preResolved)

	newDay := ledger.Sessions["antigravity:concurrent-new"].Days["2026-12-12"]
	if newDay.Models["default"] != 4200 {
		t.Fatalf("concurrently inserted session lost default token count: got %d, want 4200", newDay.Models["default"])
	}
	if newDay.ModelDetails["default"] == nil || newDay.ModelDetails["default"].Total != 4200 {
		t.Fatalf("concurrently inserted session lost default ModelDetails: %+v", newDay.ModelDetails)
	}
	snapDay := ledger.Sessions["antigravity:snapshotted"].Days["2026-12-12"]
	if snapDay.Models["gemini-4-neon"] != 900 || snapDay.Models["default"] != 0 {
		t.Fatalf("snapshotted session was not migrated cleanly: %+v", snapDay.Models)
	}
}

func TestSwarmFix_SpeedStatsResetEpochDoesNotDropNextSaves(t *testing.T) {
	setupIsolatedCockpitHome(t)
	ResetModelSpeedStats()
	t.Cleanup(ResetModelSpeedStats)

	now := time.Now()
	RecordModelSpeedSample("gemini-4-neon", 50.0, 0.5, "old-rid", now)

	// Capture an in-flight snapshot from the old epoch BEFORE ResetModelSpeedStats.
	speedMu.Lock()
	oldPath, oldBytes, oldSeq, oldEpoch := snapshotSpeedPayloadLocked()
	speedMu.Unlock()

	ResetModelSpeedStats()
	_ = os.Remove(oldPath)

	// Stale write arriving after ResetModelSpeedStats must be dropped and must NOT poison speedSavedSeq.
	persistSpeedBytes(oldPath, oldBytes, oldSeq, oldEpoch)
	if _, err := os.Stat(oldPath); err == nil {
		t.Fatalf("stale pre-reset persistSpeedBytes recreated %s", oldPath)
	}

	RecordModelSpeedSample("gemini-4-neon", 88.0, 0.3, "fresh-rid", now.Add(time.Second))
	FlushModelSpeedStats()

	raw, err := os.ReadFile(modelSpeedFilePath())
	if err != nil {
		t.Fatalf("read persisted speed stats: %v", err)
	}
	if !strings.Contains(string(raw), "fresh-rid") || strings.Contains(string(raw), "old-rid") {
		t.Fatalf("stale write poisoned post-reset speed stats file: %s", string(raw))
	}
}
