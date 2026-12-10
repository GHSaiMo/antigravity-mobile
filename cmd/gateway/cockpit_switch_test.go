package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/proxy"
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
	}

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

			var msgID string
			for _, lang := range []string{i18n.LangFr, i18n.LangId, "in-ID", i18n.LangTh} {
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
				if lang == i18n.LangId {
					msgID = msg
				}
				if lang == "in-ID" && msg != msgID {
					t.Fatalf("in-ID message %q did not match id message %q", msg, msgID)
				}
			}
		})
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
		mu      sync.Mutex
		gotEvt  string
		gotEp   uint64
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

