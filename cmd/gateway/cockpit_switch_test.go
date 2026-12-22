package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/internal/testutil"
	"antigravity-mobile/web"
)

func TestClassifyCockpitSwitchError(t *testing.T) {
	secretLeak := "/Users/secretuser/private/secret-token-ya29.XYZ secret@private.example"

	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
		wantSubZH  string
		wantSubEN  string
	}{
		{
			name:       "profile_isolated",
			err:        fmt.Errorf("switch denied: %w (%s)", cockpit.ErrSwitchProfileIsolated, secretLeak),
			wantStatus: http.StatusConflict,
			wantCode:   "COCKPIT_PROFILE_ISOLATED",
			wantSubZH:  "独立分身模式",
			wantSubEN:  "isolated profile mode",
		},
		{
			name:       "still_running",
			err:        fmt.Errorf("quit Antigravity before switch: %w (%s)", cockpit.ErrAntigravityStillRunning, secretLeak),
			wantStatus: http.StatusConflict,
			wantCode:   "DESKTOP_STILL_RUNNING",
			wantSubZH:  "进程未能退出",
			wantSubEN:  "did not exit",
		},
		{
			name:       "session_0",
			err:        fmt.Errorf("apply language server oauth and relaunch: %w (%s)", inspector.ErrDesktopNonInteractiveSession, secretLeak),
			wantStatus: http.StatusConflict,
			wantCode:   "NON_INTERACTIVE_SESSION",
			wantSubZH:  "Session 0",
			wantSubEN:  "Session 0",
		},
		{
			name:       "gui_unavailable",
			err:        fmt.Errorf("relaunch: %w (%s)", inspector.ErrDesktopGUISessionUnavailable, secretLeak),
			wantStatus: http.StatusConflict,
			wantCode:   "GUI_SESSION_UNAVAILABLE",
			wantSubZH:  "图形桌面会话",
			wantSubEN:  "graphical desktop session",
		},
		{
			name:       "app_not_found",
			err:        fmt.Errorf("relaunch: %w (%s)", inspector.ErrDesktopAppNotFound, secretLeak),
			wantStatus: http.StatusConflict,
			wantCode:   "DESKTOP_APP_NOT_FOUND",
			wantSubZH:  "MGY_DESKTOP_APP_PATH",
			wantSubEN:  "MGY_DESKTOP_APP_PATH",
		},
		{
			name:       "unsupported_os",
			err:        fmt.Errorf("relaunch: %w", inspector.ErrDesktopUnsupportedOS),
			wantStatus: http.StatusConflict,
			wantCode:   "DESKTOP_UNSUPPORTED_OS",
			wantSubZH:  "暂不支持自动重启",
			wantSubEN:  "not supported",
		},
		{
			name:       "verify_mismatch",
			err:        fmt.Errorf("apply: %w: %s", cockpit.ErrSwitchVerificationMismatch, secretLeak),
			wantStatus: http.StatusConflict,
			wantCode:   "ACCOUNT_VERIFY_MISMATCH",
			wantSubZH:  "仍停留在原账号",
			wantSubEN:  "previous account",
		},
		{
			name:       "reauth_required",
			err:        fmt.Errorf("apply: %w: %s", cockpit.ErrSwitchReauthRequired, secretLeak),
			wantStatus: http.StatusConflict,
			wantCode:   "ACCOUNT_REAUTH_REQUIRED",
			wantSubZH:  "停留在登录页",
			wantSubEN:  "sign-in screen",
		},
		{
			name:       "keychain_failed",
			err:        fmt.Errorf("apply: %w: %s", cockpit.ErrSwitchKeychainWriteFailed, secretLeak),
			wantStatus: http.StatusInternalServerError,
			wantCode:   "KEYCHAIN_WRITE_FAILED",
			wantSubZH:  "Keychain",
			wantSubEN:  "Keychain",
		},
		{
			name:       "oauth_unavailable",
			err:        fmt.Errorf("apply: %w: %s", cockpit.ErrSwitchOAuthUnavailable, secretLeak),
			wantStatus: http.StatusConflict,
			wantCode:   "OAUTH_UNAVAILABLE",
			wantSubZH:  "登录凭据",
			wantSubEN:  "OAuth credentials",
		},
		{
			name:       "cockpit_ws_unavailable",
			err:        fmt.Errorf("%w: %s", cockpit.ErrSwitchCockpitWSUnavailable, secretLeak),
			wantStatus: http.StatusConflict,
			wantCode:   "COCKPIT_WS_UNAVAILABLE",
			wantSubZH:  "Cockpit Tools",
			wantSubEN:  "Cockpit Tools",
		},
		{
			name:       "account_not_found",
			err:        errors.New("ACCOUNT_NOT_FOUND: " + secretLeak),
			wantStatus: http.StatusConflict,
			wantCode:   "ACCOUNT_NOT_FOUND",
			wantSubZH:  "未在 Cockpit Tools 中找到目标账号",
			wantSubEN:  "not found in Cockpit Tools",
		},
		{
			name:       "generic_fallback",
			err:        errors.New("unexpected internal error: " + secretLeak),
			wantStatus: http.StatusInternalServerError,
			wantCode:   "SWITCH_FAILED",
			wantSubZH:  "切换账号失败",
			wantSubEN:  "Failed to switch account",
		},
		{
			name:       "powertools_unavailable",
			err:        fmt.Errorf("%w: %s", cockpit.ErrSwitchPowerToolsUnavailable, secretLeak),
			wantStatus: http.StatusConflict,
			wantCode:   "COCKPIT_REQUIRED",
			wantSubZH:  "Power Tools",
			wantSubEN:  "Power Tools",
		},
		{
			name:       "powertools_pending",
			err:        fmt.Errorf("%w: %s", cockpit.ErrSwitchPowerToolsPending, secretLeak),
			wantStatus: http.StatusConflict,
			wantCode:   "SWITCH_FAILED",
			wantSubZH:  "Power Tools 正在执行账号切换",
			wantSubEN:  "currently switching accounts",
		},
		{
			name:       "account_disabled",
			err:        fmt.Errorf("%w: %s", cockpit.ErrSwitchAccountDisabled, secretLeak),
			wantStatus: http.StatusConflict,
			wantCode:   "SWITCH_FAILED",
			wantSubZH:  "被禁用",
			wantSubEN:  "disabled in Power Tools",
		},
		{
			name:       "account_quarantined",
			err:        fmt.Errorf("%w: %s", cockpit.ErrSwitchAccountQuarantined, secretLeak),
			wantStatus: http.StatusConflict,
			wantCode:   "OAUTH_UNAVAILABLE",
			wantSubZH:  "隔离",
			wantSubEN:  "quarantined",
		},
	}

	t.Setenv("MGY_ACCOUNT_BACKEND", "cockpit")

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			statusZH, codeZH, msgZH := classifyCockpitSwitchError(i18n.LangZh, tc.err)
			if statusZH != tc.wantStatus || codeZH != tc.wantCode {
				t.Fatalf("zh classify = (%d, %q), want (%d, %q)", statusZH, codeZH, tc.wantStatus, tc.wantCode)
			}
			if !strings.Contains(msgZH, tc.wantSubZH) {
				t.Fatalf("zh message %q missing expected substring %q", msgZH, tc.wantSubZH)
			}
			if strings.Contains(msgZH, "secretuser") || strings.Contains(msgZH, "ya29.") || strings.Contains(msgZH, "secret@") {
				t.Fatalf("zh message leaked sensitive info: %q", msgZH)
			}

			statusEN, codeEN, msgEN := classifyCockpitSwitchError(i18n.LangEn, tc.err)
			if statusEN != tc.wantStatus || codeEN != tc.wantCode {
				t.Fatalf("en classify = (%d, %q), want (%d, %q)", statusEN, codeEN, tc.wantStatus, tc.wantCode)
			}
			if !strings.Contains(msgEN, tc.wantSubEN) {
				t.Fatalf("en message %q missing expected substring %q", msgEN, tc.wantSubEN)
			}
			if strings.Contains(msgEN, "secretuser") || strings.Contains(msgEN, "ya29.") || strings.Contains(msgEN, "secret@") {
				t.Fatalf("en message leaked sensitive info: %q", msgEN)
			}

			var msgID, msgIT, msgPL, msgAR, msgUK, msgHE, msgMS string
			for _, lang := range []string{i18n.LangFr, i18n.LangId, "in-ID", i18n.LangTh, i18n.LangIt, "it-IT", i18n.LangPl, "pl-PL", i18n.LangAr, "ar-SA", i18n.LangUk, "uk-UA", i18n.LangHe, "he-IL", "iw-IL", i18n.LangMs, "ms-MY"} {
				status, code, msg := classifyCockpitSwitchError(lang, tc.err)
				if status != tc.wantStatus || code != tc.wantCode {
					t.Fatalf("%s classify = (%d, %q), want (%d, %q)", lang, status, code, tc.wantStatus, tc.wantCode)
				}
				if strings.TrimSpace(msg) == "" || msg == msgEN {
					t.Fatalf("%s message was empty or fell back to English: %q", lang, msg)
				}
				if strings.Contains(msg, "secretuser") || strings.Contains(msg, "ya29.") || strings.Contains(msg, "secret@") {
					t.Fatalf("%s message leaked sensitive info: %q", lang, msg)
				}
				switch lang {
				case i18n.LangId:
					msgID = msg
				case "in-ID":
					if msg != msgID {
						t.Fatalf("in-ID message %q did not match id message %q", msg, msgID)
					}
				case i18n.LangIt:
					msgIT = msg
				case "it-IT":
					if msg != msgIT {
						t.Fatalf("it-IT message %q did not match it message %q", msg, msgIT)
					}
				case i18n.LangPl:
					msgPL = msg
				case "pl-PL":
					if msg != msgPL {
						t.Fatalf("pl-PL message %q did not match pl message %q", msg, msgPL)
					}
				case i18n.LangAr:
					msgAR = msg
				case "ar-SA":
					if msg != msgAR {
						t.Fatalf("ar-SA message %q did not match ar message %q", msg, msgAR)
					}
				case i18n.LangUk:
					msgUK = msg
				case "uk-UA":
					if msg != msgUK {
						t.Fatalf("uk-UA message %q did not match uk message %q", msg, msgUK)
					}
				case i18n.LangHe:
					msgHE = msg
				case "he-IL", "iw-IL":
					if msg != msgHE {
						t.Fatalf("%s message %q did not match he message %q", lang, msg, msgHE)
					}
				case i18n.LangMs:
					msgMS = msg
				case "ms-MY":
					if msg != msgMS {
						t.Fatalf("ms-MY message %q did not match ms message %q", msg, msgMS)
					}
				}
			}
		})
	}
}

func TestClassifyCockpitSwitchError_PowerToolsBackendName(t *testing.T) {
	t.Setenv("MGY_ACCOUNT_BACKEND", "powertools")
	_, codeOAuth, msgOAuth := classifyCockpitSwitchError(i18n.LangZh, cockpit.ErrSwitchOAuthUnavailable)
	if codeOAuth != "OAUTH_UNAVAILABLE" || !strings.Contains(msgOAuth, "Power Tools") || strings.Contains(msgOAuth, "Cockpit Tools") {
		t.Fatalf("unexpected oauth message under powertools: code=%q msg=%q", codeOAuth, msgOAuth)
	}
	_, codeNotFound, msgNotFound := classifyCockpitSwitchError(i18n.LangEn, errors.New("ACCOUNT_NOT_FOUND"))
	if codeNotFound != "ACCOUNT_NOT_FOUND" || !strings.Contains(msgNotFound, "Power Tools") || strings.Contains(msgNotFound, "Cockpit Tools") {
		t.Fatalf("unexpected not_found message under powertools: code=%q msg=%q", codeNotFound, msgNotFound)
	}
}

type delayedSwitchDiscoverer struct {
	mu           sync.Mutex
	readyAttempt int
	forceCalls   int
	resetCalls   int
	cur          *inspector.InstanceInfo
	listeners    []func(inspector.InstanceInfo)
}

func (d *delayedSwitchDiscoverer) Current() *inspector.InstanceInfo {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.cur == nil {
		return nil
	}
	cp := *d.cur
	return &cp
}

func (d *delayedSwitchDiscoverer) Scan() *inspector.InstanceInfo { return d.ForceScan() }
func (d *delayedSwitchDiscoverer) Start()                        {}
func (d *delayedSwitchDiscoverer) Stop()                         {}
func (d *delayedSwitchDiscoverer) OnUpdate(fn func(inspector.InstanceInfo)) {
	d.mu.Lock()
	d.listeners = append(d.listeners, fn)
	d.mu.Unlock()
}

func (d *delayedSwitchDiscoverer) ResetBackoff() {
	d.mu.Lock()
	d.resetCalls++
	d.mu.Unlock()
}

func (d *delayedSwitchDiscoverer) ForceScan() *inspector.InstanceInfo {
	d.mu.Lock()
	d.forceCalls++
	attempt := d.forceCalls
	if d.readyAttempt > 0 && attempt >= d.readyAttempt {
		info := inspector.InstanceInfo{
			PID:       7777,
			Port:      54321,
			CSRFToken: "new-csrf",
			IsHealthy: true,
		}
		d.cur = &info
		listeners := append([]func(inspector.InstanceInfo){}, d.listeners...)
		d.mu.Unlock()
		for _, fn := range listeners {
			fn(info)
		}
		return &info
	}
	d.mu.Unlock()
	return nil
}

func TestRescanInspectorAfterSwitchRetriesUntilHealthy(t *testing.T) {
	disc := &delayedSwitchDiscoverer{readyAttempt: 3}
	info := rescanInspectorAfterSwitch(context.Background(), disc, 500*time.Millisecond, 10*time.Millisecond)
	if info == nil || !info.IsHealthy || info.Port != 54321 {
		t.Fatalf("expected healthy instance after retries, got %+v", info)
	}
	disc.mu.Lock()
	forces, resets := disc.forceCalls, disc.resetCalls
	disc.mu.Unlock()
	if forces != 3 || resets != 3 {
		t.Fatalf("expected 3 ForceScan & ResetBackoff calls, got force=%d reset=%d", forces, resets)
	}
}

func TestRescanInspectorAfterSwitchImmediateReturnOnFirstHit(t *testing.T) {
	disc := &delayedSwitchDiscoverer{readyAttempt: 1}
	start := time.Now()
	info := rescanInspectorAfterSwitch(context.Background(), disc, 5*time.Second, 500*time.Millisecond)
	if info == nil || !info.IsHealthy {
		t.Fatalf("expected healthy instance immediately, got %+v", info)
	}
	if elapsed := time.Since(start); elapsed > 200*time.Millisecond {
		t.Fatalf("expected immediate return without sleep, took %v", elapsed)
	}
	disc.mu.Lock()
	forces := disc.forceCalls
	disc.mu.Unlock()
	if forces != 1 {
		t.Fatalf("expected 1 ForceScan call, got %d", forces)
	}
}

func TestSyncDualCLIProxyAfterSwitchBroadcastsSameEpoch(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)

	cliDisc := &delayedSwitchDiscoverer{readyAttempt: 1}
	cliProxy := proxy.NewProxy(cliDisc)
	defer cliProxy.Shutdown()

	var (
		mu     sync.Mutex
		gotEvt string
		gotEp  uint64
	)
	cliProxy.SetHubAccountSwitchedSink(func(email string, epoch uint64, reason string) {
		mu.Lock()
		gotEvt = email + "|" + reason
		gotEp = epoch
		mu.Unlock()
	})

	wantEpoch := cockpit.BumpAccountEpoch()
	syncDualCLIProxyAfterSwitch(context.Background(), cliProxy, cliDisc, "switched@example.com", wantEpoch, "manual_switch")

	cliDisc.mu.Lock()
	forces, resets := cliDisc.forceCalls, cliDisc.resetCalls
	cliDisc.mu.Unlock()
	if forces != 1 || resets != 1 {
		t.Fatalf("expected CLI inspector rescan (force=%d, reset=%d)", forces, resets)
	}
	if cockpit.CurrentAccountEpoch() != wantEpoch {
		t.Fatalf("syncDualCLIProxyAfterSwitch must not double-bump AccountEpoch: got %d, want %d", cockpit.CurrentAccountEpoch(), wantEpoch)
	}
	mu.Lock()
	evt, ep := gotEvt, gotEp
	mu.Unlock()
	if evt != "switched@example.com|manual_switch" || ep != wantEpoch {
		t.Fatalf("CLI proxy broadcast = (%q, %d), want (%q, %d)", evt, ep, "switched@example.com|manual_switch", wantEpoch)
	}
}

func TestStrictProfileCockpitEndpoints(t *testing.T) {
	home := testutil.TempHome(t)
	for _, k := range []string{
		"MGY_PROFILE",
		"MULTIGRAVITY_PROFILE",
		"MGY_ANTIGRAVITY_DATA_DIR",
		"MULTIGRAVITY_ANTIGRAVITY_DATA_DIR",
		"MGY_STRICT_DATA_DIR",
		"MULTIGRAVITY_STRICT_DATA_DIR",
		"MULTIGRAVITY_DATA_DIR",
		"COCKPIT_DATA_DIR",
	} {
		t.Setenv(k, "")
	}
	t.Setenv("MULTIGRAVITY_DATA_DIR", filepath.Join(home, ".multigravity", "profiles", "work"))
	t.Setenv("MGY_PROFILE", "work")
	t.Setenv("MGY_STRICT_DATA_DIR", "1")
	cockpit.InvalidateQuotaCache()
	cockpit.ResetAutoSwitchForTest()
	cockpit.ResetQuotaEstimateCaches()
	t.Cleanup(func() {
		cockpit.InvalidateQuotaCache()
		cockpit.ResetAutoSwitchForTest()
		cockpit.ResetQuotaEstimateCaches()
	})

	authStore, err := auth.NewAuthStore(filepath.Join(home, "auth.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(authStore.Close)
	pairedToken := "mgy_test_strict_profile_token_123456"
	if err := authStore.AddDevice(auth.PairedDevice{
		DeviceID:   "paired-phone",
		DeviceName: "iPhone",
		Platform:   "ios",
		TokenHash:  auth.HashToken(pairedToken),
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatalf("AddDevice: %v", err)
	}
	pm := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pm, "127.0.0.1", 58900, false)
	t.Cleanup(authHandler.Close)
	insp := inspector.NewInspector(10 * time.Second)
	p := proxy.NewProxy(insp)
	t.Cleanup(p.Shutdown)
	router := buildRouter(authStore, authHandler, p, insp, time.Now(), web.Handler(), auth.AuthPolicy{})

	newAuthedReq := func(method, target string, body []byte) *http.Request {
		var r *http.Request
		if body != nil {
			r = httptest.NewRequest(method, target, bytes.NewReader(body))
			r.Header.Set("Content-Type", "application/json")
		} else {
			r = httptest.NewRequest(method, target, nil)
		}
		r.RemoteAddr = "127.0.0.1:12345"
		r.Header.Set("Authorization", "Bearer "+pairedToken)
		return r
	}

	// 1. Even when Cockpit Tools is NOT installed, POST /api/v1/cockpit/switch must return
	// 409 COCKPIT_PROFILE_ISOLATED rather than COCKPIT_REQUIRED.
	for _, langCase := range []struct {
		header  string
		wantSub string
	}{
		{"zh-CN", "独立分身模式"},
		{"en-US", "isolated profile mode"},
		{"it-IT", "profilo isolato"},
		{"pl-PL", "izolowanego profilu"},
		{"ar-SA", "الملف الشخصي المعزول"},
		{"uk-UA", "ізольованого профілю"},
		{"he-IL", "פרופיל מבודד"},
		{"iw-IL", "פרופיל מבודד"},
		{"ms-MY", "mod profil terasing"},
	} {
		req := newAuthedReq(http.MethodPost, "/api/v1/cockpit/switch", []byte(`{"account_id":"acc-1"}`))
		req.Header.Set("Accept-Language", langCase.header)
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)

		if rr.Code != http.StatusConflict {
			t.Fatalf("POST /api/v1/cockpit/switch (%s) status = %d, want 409; body=%s", langCase.header, rr.Code, rr.Body.String())
		}
		var body map[string]string
		if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode switch body: %v", err)
		}
		if body["code"] != "COCKPIT_PROFILE_ISOLATED" {
			t.Fatalf("code = %q, want COCKPIT_PROFILE_ISOLATED", body["code"])
		}
		if !strings.Contains(body["error"], langCase.wantSub) {
			t.Fatalf("error (%s) = %q, want substring %q", langCase.header, body["error"], langCase.wantSub)
		}
	}

	// Seed a fake machine-wide ~/.cockpit_tools with primary + backup accounts and ensure
	// /quotas, /refresh, /auto-switch never leak them or enable switching.
	cockpitDir := filepath.Join(home, ".cockpit_tools")
	if err := os.MkdirAll(cockpitDir, 0o700); err != nil {
		t.Fatalf("mkdir cockpitDir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(cockpitDir, "accounts.json"), []byte(`{
		"current_account_id": "acc-primary",
		"accounts": [
			{"id": "acc-primary", "email": "primary@example.com", "name": "Primary"},
			{"id": "acc-backup", "email": "backup@example.com", "name": "Backup"}
		]
	}`), 0o600); err != nil {
		t.Fatalf("write accounts.json: %v", err)
	}
	cockpit.InvalidateQuotaCache()

	// 2. GET /api/v1/cockpit/quotas omits cockpit_installed and returns empty accounts.
	qReq := newAuthedReq(http.MethodGet, "/api/v1/cockpit/quotas", nil)
	qRR := httptest.NewRecorder()
	router.ServeHTTP(qRR, qReq)
	if qRR.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/cockpit/quotas status = %d, body=%s", qRR.Code, qRR.Body.String())
	}
	var qBody map[string]any
	if err := json.Unmarshal(qRR.Body.Bytes(), &qBody); err != nil {
		t.Fatalf("decode quotas body: %v", err)
	}
	if _, hasInstalled := qBody["cockpit_installed"]; hasInstalled {
		t.Fatalf("quotas JSON must omit cockpit_installed in strict profile mode: %s", qRR.Body.String())
	}
	if accs, _ := qBody["accounts"].([]any); len(accs) != 0 {
		t.Fatalf("quotas JSON must hide machine-wide backup accounts, got %v", accs)
	}
	if strings.Contains(qRR.Body.String(), "primary@example.com") || strings.Contains(qRR.Body.String(), "backup@example.com") {
		t.Fatalf("quotas JSON leaked primary Cockpit accounts: %s", qRR.Body.String())
	}

	// 3. POST /api/v1/cockpit/refresh?mode=manual skips RefreshBackupQuotas and reports no_backups.
	rReq := newAuthedReq(http.MethodPost, "/api/v1/cockpit/refresh?mode=manual", nil)
	rRR := httptest.NewRecorder()
	router.ServeHTTP(rRR, rReq)
	if rRR.Code != http.StatusOK {
		t.Fatalf("POST /api/v1/cockpit/refresh status = %d, body=%s", rRR.Code, rRR.Body.String())
	}
	var rBody map[string]any
	if err := json.Unmarshal(rRR.Body.Bytes(), &rBody); err != nil {
		t.Fatalf("decode refresh body: %v", err)
	}
	if rBody["refresh_status"] != cockpit.RefreshStatusNoBackups {
		t.Fatalf("refresh_status = %v, want %q", rBody["refresh_status"], cockpit.RefreshStatusNoBackups)
	}
	if _, hasInstalled := rBody["cockpit_installed"]; hasInstalled {
		t.Fatalf("refresh JSON must omit cockpit_installed in strict profile mode: %s", rRR.Body.String())
	}

	// 4. GET /api/v1/cockpit/auto-switch returns disabled; POST returns 409 COCKPIT_PROFILE_ISOLATED.
	asGetReq := newAuthedReq(http.MethodGet, "/api/v1/cockpit/auto-switch", nil)
	asGetRR := httptest.NewRecorder()
	router.ServeHTTP(asGetRR, asGetReq)
	if asGetRR.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/cockpit/auto-switch status = %d, body=%s", asGetRR.Code, asGetRR.Body.String())
	}
	var asResp cockpit.AutoSwitchResponse
	if err := json.Unmarshal(asGetRR.Body.Bytes(), &asResp); err != nil {
		t.Fatalf("decode auto-switch response: %v", err)
	}
	if asResp.Config.Enabled || asResp.CockpitInstalled || asResp.Status.State != "disabled" || asResp.Status.Reason != "profile_isolated" {
		t.Fatalf("GET /api/v1/cockpit/auto-switch = %+v, want disabled/profile_isolated", asResp)
	}

	asPostReq := newAuthedReq(http.MethodPost, "/api/v1/cockpit/auto-switch", []byte(`{"enabled":true}`))
	asPostReq.Header.Set("Accept-Language", "en-US")
	asPostRR := httptest.NewRecorder()
	router.ServeHTTP(asPostRR, asPostReq)
	if asPostRR.Code != http.StatusConflict {
		t.Fatalf("POST /api/v1/cockpit/auto-switch status = %d, want 409; body=%s", asPostRR.Code, asPostRR.Body.String())
	}
	var asErr map[string]string
	if err := json.Unmarshal(asPostRR.Body.Bytes(), &asErr); err != nil {
		t.Fatalf("decode auto-switch error: %v", err)
	}
	if asErr["code"] != "COCKPIT_PROFILE_ISOLATED" {
		t.Fatalf("auto-switch POST code = %q, want COCKPIT_PROFILE_ISOLATED", asErr["code"])
	}
}

func TestCheckCockpitCLIProfileIsolated(t *testing.T) {
	for _, k := range []string{
		"MGY_PROFILE",
		"MULTIGRAVITY_PROFILE",
		"MGY_ANTIGRAVITY_DATA_DIR",
		"MULTIGRAVITY_ANTIGRAVITY_DATA_DIR",
		"MGY_STRICT_DATA_DIR",
		"MULTIGRAVITY_STRICT_DATA_DIR",
	} {
		t.Setenv(k, "")
	}

	// Default mode allows mgy cockpit.
	if blocked, msg := checkCockpitCLIProfileIsolated([]string{"status"}); blocked {
		t.Fatalf("default mode must not block mgy cockpit: %q", msg)
	}

	// Strict --profile mode blocks operational subcommands, still allows help.
	t.Setenv("MGY_PROFILE", "work")
	if blocked, msg := checkCockpitCLIProfileIsolated([]string{"status"}); !blocked || !strings.Contains(msg, `"work"`) {
		t.Fatalf("profile mode must block mgy cockpit status, got blocked=%v msg=%q", blocked, msg)
	}
	if blocked, msg := checkCockpitCLIProfileIsolated([]string{"remove"}); !blocked || !strings.Contains(msg, `"work"`) {
		t.Fatalf("profile mode must block mgy cockpit remove, got blocked=%v msg=%q", blocked, msg)
	}
	if blocked, _ := checkCockpitCLIProfileIsolated([]string{"help"}); blocked {
		t.Fatal("mgy cockpit help must stay allowed in profile mode")
	}
	if blocked, _ := checkCockpitCLIProfileIsolated([]string{"--help"}); blocked {
		t.Fatal("mgy cockpit --help must stay allowed in profile mode")
	}

	// Strict --antigravity-data-dir without profile name also blocks.
	t.Setenv("MGY_PROFILE", "")
	t.Setenv("MGY_STRICT_DATA_DIR", "1")
	if blocked, msg := checkCockpitCLIProfileIsolated(nil); !blocked || !strings.Contains(msg, "--antigravity-data-dir") {
		t.Fatalf("strict data-dir mode must block mgy cockpit, got blocked=%v msg=%q", blocked, msg)
	}
}

type staticBankedResetDiscoverer struct {
	info *inspector.InstanceInfo
}

func (d *staticBankedResetDiscoverer) Current() *inspector.InstanceInfo     { return d.info }
func (d *staticBankedResetDiscoverer) Scan() *inspector.InstanceInfo        { return d.info }
func (d *staticBankedResetDiscoverer) Start()                               {}
func (d *staticBankedResetDiscoverer) Stop()                                {}
func (d *staticBankedResetDiscoverer) OnUpdate(func(inspector.InstanceInfo)) {}

func TestClaimBankedResetEndpoint(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("MGY_STRICT_DATA_DIR", "1")
	t.Setenv("MULTIGRAVITY_DATA_DIR", filepath.Join(home, "mgy"))
	cockpit.InvalidateQuotaCache()
	t.Cleanup(cockpit.InvalidateQuotaCache)

	lsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer lsSrv.Close()
	lsPort := lsSrv.Listener.Addr().(*net.TCPAddr).Port

	origLiveFetcher := liveQuotaFetcher
	origClaimFn := claimBankedQuotaResetFn
	t.Cleanup(func() {
		liveQuotaFetcher = origLiveFetcher
		claimBankedQuotaResetFn = origClaimFn
	})

	liveQuotaFetcher = func(_ *http.Client, _ string, _ string) (*cockpit.AccountQuota, error) {
		return &cockpit.AccountQuota{
			ID:               "live:u@example.com",
			Email:            "u@example.com",
			Name:             "User",
			SubscriptionTier: "ULTRA",
			IsCurrent:        true,
			Gemini5h:         &cockpit.QuotaMetric{RemainingFraction: 1.0, RemainingPercent: 100},
			GeminiWeekly:     &cockpit.QuotaMetric{RemainingFraction: 1.0, RemainingPercent: 100},
			Claude5h:         &cockpit.QuotaMetric{RemainingFraction: 0.8, RemainingPercent: 80},
			ClaudeWeekly:     &cockpit.QuotaMetric{RemainingFraction: 0.9, RemainingPercent: 90},
			UpdatedAt:        time.Now().UnixMilli(),
		}, nil
	}

	var claimedResetID string
	claimBankedQuotaResetFn = func(_ context.Context, _ *http.Client, _ string, _ string, resetID, reqID string) (*cockpit.ClaimBankedQuotaResetResult, error) {
		claimedResetID = resetID
		if resetID == "not-claimable" {
			return nil, &cockpit.BankedResetClaimError{StatusCode: http.StatusConflict, Code: "failed_precondition", Message: "not claimable"}
		}
		return &cockpit.ClaimBankedQuotaResetResult{RequestID: reqID}, nil
	}

	authStore, err := auth.NewAuthStore(filepath.Join(home, "auth.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(authStore.Close)
	pairedToken := "mgy_test_claim_banked_reset_token_123456"
	if err := authStore.AddDevice(auth.PairedDevice{
		DeviceID:   "paired-phone",
		DeviceName: "iPhone",
		Platform:   "ios",
		TokenHash:  auth.HashToken(pairedToken),
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatalf("AddDevice: %v", err)
	}
	pm := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pm, "127.0.0.1", 58901, false)
	t.Cleanup(authHandler.Close)

	insp := &staticBankedResetDiscoverer{
		info: &inspector.InstanceInfo{Port: lsPort, CSRFToken: "csrf-test", IsHealthy: true},
	}
	p := proxy.NewProxy(insp)
	t.Cleanup(p.Shutdown)
	router := buildRouter(authStore, authHandler, p, insp, time.Now(), web.Handler(), auth.AuthPolicy{})

	newAuthedPost := func(body string) *http.Request {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/cockpit/claim-banked-reset", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "127.0.0.1:12345"
		req.Header.Set("Authorization", "Bearer "+pairedToken)
		return req
	}

	// 1. Missing reset_id -> 400
	rrBad := httptest.NewRecorder()
	router.ServeHTTP(rrBad, newAuthedPost(`{}`))
	if rrBad.Code != http.StatusBadRequest {
		t.Fatalf("missing reset_id status = %d, want 400; body=%s", rrBad.Code, rrBad.Body.String())
	}

	// 2. Upstream failed_precondition -> 409
	rrConflict := httptest.NewRecorder()
	router.ServeHTTP(rrConflict, newAuthedPost(`{"reset_id":"not-claimable"}`))
	if rrConflict.Code != http.StatusConflict {
		t.Fatalf("failed_precondition status = %d, want 409; body=%s", rrConflict.Code, rrConflict.Body.String())
	}

	// 3. Valid claim -> 200 + fresh CockpitQuotaResponse with 100% Gemini
	rrOK := httptest.NewRecorder()
	router.ServeHTTP(rrOK, newAuthedPost(`{"reset_id":"rst-1","request_id":"req-123"}`))
	if rrOK.Code != http.StatusOK {
		t.Fatalf("valid claim status = %d, want 200; body=%s", rrOK.Code, rrOK.Body.String())
	}
	if claimedResetID != "rst-1" {
		t.Fatalf("claimedResetID = %q, want rst-1", claimedResetID)
	}
	var qResp cockpit.CockpitQuotaResponse
	if err := json.Unmarshal(rrOK.Body.Bytes(), &qResp); err != nil {
		t.Fatalf("decode quota response: %v", err)
	}
	if qResp.CurrentAccount == nil || qResp.CurrentAccount.Gemini5h == nil || qResp.CurrentAccount.Gemini5h.RemainingPercent != 100 {
		t.Fatalf("expected restored 100%% Gemini5h in response, got %+v", qResp.CurrentAccount)
	}

	// 4. Non-English Accept-Language localizes claim-banked-reset errors cleanly.
	reqRuConflict := newAuthedPost(`{"reset_id":"not-claimable"}`)
	reqRuConflict.Header.Set("Accept-Language", "ru-RU,ru;q=0.9")
	rrRuConflict := httptest.NewRecorder()
	router.ServeHTTP(rrRuConflict, reqRuConflict)
	if rrRuConflict.Code != http.StatusConflict {
		t.Fatalf("ru failed_precondition status = %d, want 409; body=%s", rrRuConflict.Code, rrRuConflict.Body.String())
	}
	var ruErr map[string]string
	if err := json.Unmarshal(rrRuConflict.Body.Bytes(), &ruErr); err != nil {
		t.Fatalf("decode ru error: %v", err)
	}
	if ruErr["code"] != "NOT_CLAIMABLE" || !strings.Contains(ruErr["error"], "сброс") {
		t.Fatalf("ru conflict response = %+v, want localized Russian NOT_CLAIMABLE error", ruErr)
	}
}

func TestClassifyBankedResetClaimError_All20Locales(t *testing.T) {
	allLocales := []string{
		i18n.LangZh, i18n.LangZhHant, i18n.LangEn, i18n.LangJa, i18n.LangTr,
		i18n.LangVi, i18n.LangKo, i18n.LangPtBR, i18n.LangRu, i18n.LangEs,
		i18n.LangDe, i18n.LangFr, i18n.LangId, i18n.LangTh, i18n.LangIt,
		i18n.LangPl, i18n.LangAr, i18n.LangUk, i18n.LangHe, i18n.LangMs,
	}
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{"invalid_argument", &cockpit.BankedResetClaimError{StatusCode: http.StatusBadRequest, Code: "invalid_argument"}, http.StatusBadRequest, "INVALID_ARGUMENT"},
		{"not_found", &cockpit.BankedResetClaimError{StatusCode: http.StatusNotFound, Code: "not_found"}, http.StatusNotFound, "RESET_NOT_FOUND"},
		{"permission_denied", &cockpit.BankedResetClaimError{StatusCode: http.StatusForbidden, Code: "permission_denied"}, http.StatusForbidden, "PERMISSION_DENIED"},
		{"failed_precondition", &cockpit.BankedResetClaimError{StatusCode: http.StatusConflict, Code: "failed_precondition"}, http.StatusConflict, "NOT_CLAIMABLE"},
		{"unimplemented", &cockpit.BankedResetClaimError{StatusCode: http.StatusNotImplemented, Code: "unimplemented"}, http.StatusNotImplemented, "UNSUPPORTED_UPSTREAM"},
		{"resource_exhausted", &cockpit.BankedResetClaimError{StatusCode: http.StatusTooManyRequests, Code: "resource_exhausted"}, http.StatusTooManyRequests, "RATE_LIMITED"},
		{"generic_fallback", errors.New("boom"), http.StatusBadGateway, "CLAIM_FAILED"},
	}

	hasHan := func(s string) bool {
		for _, r := range s {
			if r >= 0x4E00 && r <= 0x9FFF {
				return true
			}
		}
		return false
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, msgEN := classifyBankedResetClaimError(i18n.LangEn, tc.err)
			if strings.TrimSpace(msgEN) == "" || hasHan(msgEN) {
				t.Fatalf("en message invalid: %q", msgEN)
			}
			for _, lang := range allLocales {
				st, code, msg := classifyBankedResetClaimError(lang, tc.err)
				if st != tc.wantStatus || code != tc.wantCode {
					t.Fatalf("lang=%s got (%d, %q), want (%d, %q)", lang, st, code, tc.wantStatus, tc.wantCode)
				}
				if strings.TrimSpace(msg) == "" {
					t.Fatalf("lang=%s returned empty message", lang)
				}
				if lang != i18n.LangEn && msg == msgEN {
					t.Errorf("lang=%s fell back to English: %q", lang, msg)
				}
				if lang != i18n.LangZh && lang != i18n.LangZhHant && lang != i18n.LangJa && hasHan(msg) {
					t.Errorf("lang=%s leaked Han rune: %q", lang, msg)
				}
			}
		})
	}

	for _, lang := range allLocales {
		for _, msg := range []string{bankedResetUpstreamUnavailableMessage(lang), bankedResetQuotaReloadFailedMessage(lang)} {
			if strings.TrimSpace(msg) == "" {
				t.Fatalf("lang=%s helper message empty", lang)
			}
			if lang != i18n.LangZh && lang != i18n.LangZhHant && lang != i18n.LangJa && hasHan(msg) {
				t.Errorf("lang=%s helper leaked Han rune: %q", lang, msg)
			}
		}
	}
}

func TestCockpitSwitchEndpoint_LocalizesInstallHint(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("MGY_ACCOUNT_BACKEND", "cockpit")
	for _, k := range []string{
		"MGY_PROFILE",
		"MULTIGRAVITY_PROFILE",
		"MGY_ANTIGRAVITY_DATA_DIR",
		"MULTIGRAVITY_ANTIGRAVITY_DATA_DIR",
		"MGY_STRICT_DATA_DIR",
		"MULTIGRAVITY_STRICT_DATA_DIR",
	} {
		t.Setenv(k, "")
	}
	t.Setenv("MULTIGRAVITY_DATA_DIR", filepath.Join(home, "mgy"))

	authStore, err := auth.NewAuthStore(filepath.Join(home, "auth.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(authStore.Close)
	pairedToken := "mgy_test_switch_hint_l10n_token_123456"
	if err := authStore.AddDevice(auth.PairedDevice{
		DeviceID:   "paired-phone",
		DeviceName: "iPhone",
		Platform:   "ios",
		TokenHash:  auth.HashToken(pairedToken),
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatalf("AddDevice: %v", err)
	}
	pm := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pm, "127.0.0.1", 58902, false)
	t.Cleanup(authHandler.Close)

	insp := &staticBankedResetDiscoverer{}
	p := proxy.NewProxy(insp)
	t.Cleanup(p.Shutdown)
	router := buildRouter(authStore, authHandler, p, insp, time.Now(), web.Handler(), auth.AuthPolicy{})

	for _, tc := range []struct {
		lang       string
		wantSubstr string
	}{
		{"en-US", "Install Cockpit Tools"},
		{"ru-RU", "Cockpit Tools"},
		{"ar-SA", "Cockpit Tools"},
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/cockpit/switch", strings.NewReader(`{"account_id":"user@example.com"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept-Language", tc.lang)
		req.RemoteAddr = "127.0.0.1:12345"
		req.Header.Set("Authorization", "Bearer "+pairedToken)
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)
		if rr.Code != http.StatusConflict {
			t.Fatalf("lang=%s status = %d, want 409; body=%s", tc.lang, rr.Code, rr.Body.String())
		}
		var body map[string]string
		if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
			t.Fatalf("lang=%s decode: %v", tc.lang, err)
		}
		if body["code"] != "COCKPIT_REQUIRED" {
			t.Fatalf("lang=%s code = %q, want COCKPIT_REQUIRED", tc.lang, body["code"])
		}
		if !strings.Contains(body["error"], tc.wantSubstr) {
			t.Fatalf("lang=%s error = %q, missing %q", tc.lang, body["error"], tc.wantSubstr)
		}
		for _, r := range body["error"] {
			if r >= 0x4E00 && r <= 0x9FFF {
				t.Fatalf("lang=%s COCKPIT_REQUIRED error leaked Han rune: %q", tc.lang, body["error"])
			}
		}
	}

	// Explicitly disabled backend (MGY_ACCOUNT_BACKEND=none) returns ACCOUNT_BACKEND_DISABLED on switch and auto-switch POST.
	t.Setenv("MGY_ACCOUNT_BACKEND", "none")
	for _, tc := range []struct {
		path    string
		payload string
	}{
		{"/api/v1/cockpit/switch", `{"account_id":"user@example.com"}`},
		{"/api/v1/cockpit/auto-switch", `{"enabled":true}`},
	} {
		req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept-Language", "en-US")
		req.RemoteAddr = "127.0.0.1:12345"
		req.Header.Set("Authorization", "Bearer "+pairedToken)
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)
		if rr.Code != http.StatusConflict {
			t.Fatalf("POST %s with MGY_ACCOUNT_BACKEND=none: status = %d, want 409; body=%s", tc.path, rr.Code, rr.Body.String())
		}
		var body map[string]string
		if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
			t.Fatalf("POST %s decode: %v", tc.path, err)
		}
		if body["code"] != "ACCOUNT_BACKEND_DISABLED" {
			t.Fatalf("POST %s code = %q, want ACCOUNT_BACKEND_DISABLED", tc.path, body["code"])
		}
		if !strings.Contains(body["error"], "MGY_ACCOUNT_BACKEND=none") {
			t.Fatalf("POST %s error = %q, missing MGY_ACCOUNT_BACKEND=none", tc.path, body["error"])
		}
	}
}
