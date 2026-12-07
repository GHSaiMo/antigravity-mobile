package main

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/inspector"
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
