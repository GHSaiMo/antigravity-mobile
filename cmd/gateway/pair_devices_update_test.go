package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/e2ee"
	"antigravity-mobile/internal/updater"
)

func TestAdminPairSessionWaitHandler_SecurityBoundariesAndLifecycle(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmpDir)
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "adm_pair_wait_secret")

	store, err := auth.NewAuthStore(filepath.Join(tmpDir, "auth_store.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	defer store.Close()

	pm := auth.NewPairingManager()
	ah := auth.NewAuthHandler(store, pm, "127.0.0.1", 58900, false)
	defer ah.Close()
	shutdownCtx, cancelShutdown := context.WithCancel(context.Background())
	defer cancelShutdown()
	h := newAdminPairSessionWaitHandler(ah, shutdownCtx)

	sess, err := pm.GenerateSession(30 * time.Second)
	if err != nil {
		t.Fatalf("GenerateSession: %v", err)
	}

	t.Run("rejects non-GET, non-loopback, proxied, relay/E2EE, and unauthorized requests", func(t *testing.T) {
		cases := []struct {
			name     string
			method   string
			path     string
			remote   string
			headers  map[string]string
			ctxWrap  func(context.Context) context.Context
			wantCode int
		}{
			{
				name:     "POST method not allowed",
				method:   http.MethodPost,
				path:     adminPairSessionsPrefix + sess.SessionID + "/wait",
				remote:   "127.0.0.1:1234",
				headers:  map[string]string{"Authorization": "Bearer adm_pair_wait_secret"},
				wantCode: http.StatusMethodNotAllowed,
			},
			{
				name:     "non-loopback remote addr forbidden",
				method:   http.MethodGet,
				path:     adminPairSessionsPrefix + sess.SessionID + "/wait",
				remote:   "192.168.1.99:1234",
				headers:  map[string]string{"Authorization": "Bearer adm_pair_wait_secret"},
				wantCode: http.StatusForbidden,
			},
			{
				name:     "proxied header forbidden",
				method:   http.MethodGet,
				path:     adminPairSessionsPrefix + sess.SessionID + "/wait",
				remote:   "127.0.0.1:1234",
				headers:  map[string]string{"Authorization": "Bearer adm_pair_wait_secret", "X-Forwarded-For": "8.8.8.8"},
				wantCode: http.StatusForbidden,
			},
			{
				name:     "relay transport forbidden",
				method:   http.MethodGet,
				path:     adminPairSessionsPrefix + sess.SessionID + "/wait",
				remote:   "127.0.0.1:1234",
				headers:  map[string]string{"Authorization": "Bearer adm_pair_wait_secret"},
				ctxWrap:  e2ee.WithRelayTransport,
				wantCode: http.StatusForbidden,
			},
			{
				name:     "E2EE decrypted RPC forbidden",
				method:   http.MethodGet,
				path:     adminPairSessionsPrefix + sess.SessionID + "/wait",
				remote:   "127.0.0.1:1234",
				headers:  map[string]string{"Authorization": "Bearer adm_pair_wait_secret"},
				ctxWrap:  func(c context.Context) context.Context { return e2ee.WithE2EEDecrypted(c, "dev_e2ee") },
				wantCode: http.StatusForbidden,
			},
			{
				name:     "wrong bearer token unauthorized",
				method:   http.MethodGet,
				path:     adminPairSessionsPrefix + sess.SessionID + "/wait",
				remote:   "127.0.0.1:1234",
				headers:  map[string]string{"Authorization": "Bearer wrong_token"},
				wantCode: http.StatusUnauthorized,
			},
			{
				name:     "unknown session returns 404",
				method:   http.MethodGet,
				path:     adminPairSessionsPrefix + "ps_missing_session/wait?timeout=1",
				remote:   "127.0.0.1:1234",
				headers:  map[string]string{"Authorization": "Bearer adm_pair_wait_secret"},
				wantCode: http.StatusNotFound,
			},
		}

		for _, tc := range cases {
			req := httptest.NewRequest(tc.method, tc.path, nil)
			req.RemoteAddr = tc.remote
			for k, v := range tc.headers {
				req.Header.Set(k, v)
			}
			if tc.ctxWrap != nil {
				req = req.WithContext(tc.ctxWrap(req.Context()))
			}
			rec := httptest.NewRecorder()
			h(rec, req)
			if rec.Code != tc.wantCode {
				t.Errorf("%s: status = %d, want %d (body=%s)", tc.name, rec.Code, tc.wantCode, rec.Body.String())
			}
		}
	})

	t.Run("wakes on pairing and returns paired device metadata", func(t *testing.T) {
		go func() {
			time.Sleep(30 * time.Millisecond)
			consumed, ok := pm.ValidateAndConsumeSession(sess.Code)
			if ok {
				pm.MarkSessionPaired(consumed.SessionID, auth.PairedDeviceSummary{
					DeviceID:   "dev_test_01",
					DeviceName: "iPhone 16",
					Platform:   "ios",
					PairedAt:   time.Now().UTC(),
					E2EEReady:  true,
				})
			}
		}()

		req := httptest.NewRequest(http.MethodGet, adminPairSessionsPrefix+sess.SessionID+"/wait?timeout=5", nil)
		req.RemoteAddr = "127.0.0.1:50001"
		req.Header.Set("Authorization", "Bearer adm_pair_wait_secret")
		rec := httptest.NewRecorder()
		h(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var payload struct {
			OK        bool                      `json:"ok"`
			SessionID string                    `json:"session_id"`
			Status    string                    `json:"status"`
			Device    *auth.PairedDeviceSummary `json:"device"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("decode wait resp: %v", err)
		}
		if !payload.OK || payload.Status != "paired" || payload.Device == nil || payload.Device.DeviceID != "dev_test_01" {
			t.Fatalf("unexpected wait response: %+v", payload)
		}
	})

	t.Run("cancels active wait immediately with 503 when gateway shutdown starts", func(t *testing.T) {
		sess2, err := pm.GenerateSession(60 * time.Second)
		if err != nil {
			t.Fatalf("GenerateSession: %v", err)
		}
		sdCtx, sdCancel := context.WithCancel(context.Background())
		h2 := newAdminPairSessionWaitHandler(ah, sdCtx)

		done := make(chan int, 1)
		go func() {
			req := httptest.NewRequest(http.MethodGet, adminPairSessionsPrefix+sess2.SessionID+"/wait?timeout=60", nil)
			req.RemoteAddr = "127.0.0.1:50002"
			req.Header.Set("Authorization", "Bearer adm_pair_wait_secret")
			rec := httptest.NewRecorder()
			h2(rec, req)
			done <- rec.Code
		}()

		time.Sleep(25 * time.Millisecond)
		sdCancel()

		select {
		case status := <-done:
			if status != http.StatusServiceUnavailable {
				t.Fatalf("expected 503 on shutdown cancellation, got %d", status)
			}
		case <-time.After(1500 * time.Millisecond):
			t.Fatalf("wait handler did not unblock promptly when shutdownCtx was canceled")
		}
	})
}

func TestExecutePairCmd_JSONQuietRateLimitAndWaitSession(t *testing.T) {
	t.Run("quiet session creation, hub mode, and 429 retry_after_seconds", func(t *testing.T) {
		var sawQuiet string
		var rateLimitNext bool

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/api/v1/version":
				_, _ = w.Write([]byte(`{"version":"1.3.5","app_name":"Multigravity","local_pair_wait":true,"local_pair_quiet":true,"gateway_id":"gw_pair_1"}`))
			case "/healthz":
				_, _ = w.Write([]byte(`{"status":"ok","version":"1.3.5"}`))
			case "/api/v1/auth/session":
				sawQuiet = r.URL.Query().Get("quiet")
				if rateLimitNext {
					w.Header().Set("Retry-After", "45")
					w.WriteHeader(http.StatusTooManyRequests)
					_, _ = w.Write([]byte(`{"error":"too many pairing session requests"}`))
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{
					"session_id": "ps_0123456789abcdef01234567",
					"code":       "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
					"uri":        "multigravity://pair?host=192.168.1.50&port=58900&code=aaa",
					"expires_at": time.Now().UTC().Add(5 * time.Minute),
					"endpoints":  []auth.EndpointInfo{{Type: "lan", URL: "http://192.168.1.50:58900"}},
				})
			case "/api/v1/hub/pair-code":
				_ = json.NewEncoder(w).Encode(map[string]any{
					"code":           "ABC123",
					"formatted_code": "ABC-123",
					"node_name":      "Workstation",
					"lan_url":        "http://192.168.1.50:58900",
					"expires_in":     300,
				})
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()

		u, _ := url.Parse(srv.URL)
		port, _ := strconv.Atoi(u.Port())
		baseDeps := func(out, errBuf *bytes.Buffer) pairDeps {
			return pairDeps{
				stdout:          out,
				stderr:          errBuf,
				httpClient:      srv.Client(),
				readAdminToken:  func() string { return "adm_tok" },
				controlHost:     func() string { return "127.0.0.1" },
				defaultPortFunc: func() int { return port },
				getDataDir:      func() string { return t.TempDir() },
				readGatewayID:   func(string) string { return "gw_pair_1" },
			}
		}

		// 1. Standard device pair --json passes ?quiet=1
		var out, errBuf bytes.Buffer
		code := executePairCmd(nil, globalCLIOptions{JSON: true}, baseDeps(&out, &errBuf))
		if code != 0 || errBuf.Len() != 0 {
			t.Fatalf("pair --json failed: exit=%d out=%s err=%s", code, out.String(), errBuf.String())
		}
		if sawQuiet != "1" {
			t.Fatalf("expected ?quiet=1 query param on /api/v1/auth/session, got %q", sawQuiet)
		}
		var env struct {
			OK   bool        `json:"ok"`
			Data cliPairData `json:"data"`
		}
		if err := json.Unmarshal(out.Bytes(), &env); err != nil {
			t.Fatalf("unmarshal pair json: %v", err)
		}
		if !env.OK || env.Data.Mode != "device" || env.Data.SessionID != "ps_0123456789abcdef01234567" || len(env.Data.Endpoints) != 1 {
			t.Fatalf("unexpected pair json data: %+v", env)
		}

		// 2. Hub pair --hub --json
		out.Reset()
		code = executePairCmd([]string{"--hub"}, globalCLIOptions{JSON: true}, baseDeps(&out, &errBuf))
		if code != 0 {
			t.Fatalf("pair --hub --json failed: exit=%d out=%s", code, out.String())
		}
		var hubEnv struct {
			OK   bool           `json:"ok"`
			Data cliHubPairData `json:"data"`
		}
		if err := json.Unmarshal(out.Bytes(), &hubEnv); err != nil {
			t.Fatalf("unmarshal hub json: %v", err)
		}
		if !hubEnv.OK || hubEnv.Data.Mode != "hub" || hubEnv.Data.Code != "ABC123" || hubEnv.Data.FormattedCode != "ABC-123" {
			t.Fatalf("unexpected hub pair data: %+v", hubEnv)
		}

		// 3. HTTP 429 maps to rate_limited with integer retry_after_seconds
		rateLimitNext = true
		out.Reset()
		code = executePairCmd(nil, globalCLIOptions{JSON: true}, baseDeps(&out, &errBuf))
		if code == 0 {
			t.Fatalf("expected non-zero exit on 429")
		}
		var rlEnv cliJSONEnvelope
		if err := json.Unmarshal(out.Bytes(), &rlEnv); err != nil {
			t.Fatalf("unmarshal 429 json: %v", err)
		}
		if rlEnv.OK || rlEnv.Error == nil || rlEnv.Error.Code != cliErrRateLimited || rlEnv.Error.RetryAfterSeconds == nil || *rlEnv.Error.RetryAfterSeconds != 45 {
			t.Fatalf("expected rate_limited with retry_after_seconds=45, got %+v", rlEnv)
		}

		// 4. Rejects --wait, explicitly empty --wait-session, and interactive flags in --json mode
		for _, badArgs := range [][]string{
			{"--wait"},
			{"--wait-session="},
			{"--wait-session", "   "},
			{"--open"},
			{"--copy"},
			{"--uri"},
			{"--png", "qr.png"},
		} {
			out.Reset()
			code = executePairCmd(badArgs, globalCLIOptions{JSON: true}, baseDeps(&out, &errBuf))
			if code == 0 {
				t.Fatalf("expected %v to fail in --json mode", badArgs)
			}
			var e cliJSONEnvelope
			_ = json.Unmarshal(out.Bytes(), &e)
			if e.Error == nil || e.Error.Code != cliErrInvalidArgs {
				t.Fatalf("expected invalid_args for %v, got %+v", badArgs, e)
			}
		}
	})

	t.Run("pair --json fails closed with conflict on older gateway lacking quiet support", func(t *testing.T) {
		var sessionCalled bool
		var sentAuth bool
		oldSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "" {
				sentAuth = true
			}
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/api/v1/version":
				_, _ = w.Write([]byte(`{"version":"1.3.3","app_name":"Multigravity","local_shutdown":true,"local_pair_wait":true}`))
			case "/healthz":
				_, _ = w.Write([]byte(`{"status":"ok","version":"1.3.3"}`))
			case "/api/v1/auth/session":
				sessionCalled = true
				w.WriteHeader(http.StatusOK)
			default:
				http.NotFound(w, r)
			}
		}))
		defer oldSrv.Close()
		uOld, _ := url.Parse(oldSrv.URL)
		oldPort, _ := strconv.Atoi(uOld.Port())

		var out, errBuf bytes.Buffer
		code := executePairCmd(nil, globalCLIOptions{JSON: true}, pairDeps{
			stdout:          &out,
			stderr:          &errBuf,
			httpClient:      oldSrv.Client(),
			readAdminToken:  func() string { return "adm_tok" },
			controlHost:     func() string { return "127.0.0.1" },
			defaultPortFunc: func() int { return oldPort },
			getDataDir:      func() string { return t.TempDir() },
		})
		if code == 0 || sessionCalled || sentAuth {
			t.Fatalf("old gateway without quiet support must fail with conflict without calling /session: exit=%d called=%v sentAuth=%v out=%s", code, sessionCalled, sentAuth, out.String())
		}
		var env cliJSONEnvelope
		_ = json.Unmarshal(out.Bytes(), &env)
		if env.Error == nil || env.Error.Code != cliErrConflict {
			t.Fatalf("expected conflict, got %+v", env)
		}
	})

	t.Run("wait-session paired, expired, timeout, not_found, and legacy gateway protection", func(t *testing.T) {
		var sentAdminToLegacy bool
		legacySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "" {
				sentAdminToLegacy = true
			}
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/api/v1/version":
				_, _ = w.Write([]byte(`{"version":"1.3.3","app_name":"Multigravity","local_pair_wait":false}`))
			case "/healthz":
				_, _ = w.Write([]byte(`{"status":"ok","version":"1.3.3"}`))
			default:
				http.NotFound(w, r)
			}
		}))
		defer legacySrv.Close()
		uLeg, _ := url.Parse(legacySrv.URL)
		legPort, _ := strconv.Atoi(uLeg.Port())

		var out, errBuf bytes.Buffer
		code := executePairCmd([]string{"--wait-session", "ps_1234567890abcdef", "--timeout", "2"}, globalCLIOptions{JSON: true}, pairDeps{
			stdout:          &out,
			stderr:          &errBuf,
			httpClient:      legacySrv.Client(),
			readAdminToken:  func() string { return "adm_secret_never_send" },
			controlHost:     func() string { return "127.0.0.1" },
			defaultPortFunc: func() int { return legPort },
			getDataDir:      func() string { return t.TempDir() },
		})
		if code == 0 {
			t.Fatalf("expected legacy gateway wait-session to fail with conflict")
		}
		if sentAdminToLegacy {
			t.Fatalf("admin_token must NOT be sent when local_pair_wait is false")
		}
		var legEnv cliJSONEnvelope
		_ = json.Unmarshal(out.Bytes(), &legEnv)
		if legEnv.Error == nil || legEnv.Error.Code != cliErrConflict {
			t.Fatalf("expected conflict for legacy gateway, got %+v", legEnv)
		}

		// Modern gateway wait outcomes
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/api/v1/version":
				_, _ = w.Write([]byte(`{"version":"1.3.5","app_name":"Multigravity","local_pair_wait":true}`))
			case "/healthz":
				_, _ = w.Write([]byte(`{"status":"ok","version":"1.3.5"}`))
			case adminPairSessionsPrefix + "ps_paired_1/wait":
				_, _ = w.Write([]byte(`{"ok":true,"session_id":"ps_paired_1","status":"paired","expires_at":"2026-12-08T10:05:00Z","device":{"device_id":"dev_1","device_name":"iPhone","platform":"ios","paired_at":"2026-12-08T10:01:00Z","e2ee_ready":true}}`))
			case adminPairSessionsPrefix + "ps_expired_1/wait":
				_, _ = w.Write([]byte(`{"ok":true,"session_id":"ps_expired_1","status":"expired","expires_at":"2026-12-08T10:00:00Z"}`))
			case adminPairSessionsPrefix + "ps_timeout_1/wait":
				_, _ = w.Write([]byte(`{"ok":true,"session_id":"ps_timeout_1","status":"timeout","expires_at":"2026-12-08T10:05:00Z"}`))
			case adminPairSessionsPrefix + "ps_failed_1/wait":
				_, _ = w.Write([]byte(`{"ok":true,"session_id":"ps_failed_1","status":"failed","expires_at":"2026-12-08T10:05:00Z"}`))
			default:
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"ok":false,"error":"not_found"}`))
			}
		}))
		defer srv.Close()
		u, _ := url.Parse(srv.URL)
		port, _ := strconv.Atoi(u.Port())
		mkDeps := func(o, e *bytes.Buffer) pairDeps {
			return pairDeps{
				stdout:          o,
				stderr:          e,
				httpClient:      srv.Client(),
				readAdminToken:  func() string { return "adm_tok" },
				controlHost:     func() string { return "127.0.0.1" },
				defaultPortFunc: func() int { return port },
				getDataDir:      func() string { return t.TempDir() },
			}
		}

		// Paired
		out.Reset()
		code = executePairCmd([]string{"--wait-session", "ps_paired_1", "--timeout", "5"}, globalCLIOptions{JSON: true}, mkDeps(&out, &errBuf))
		if code != 0 {
			t.Fatalf("paired wait failed: exit=%d out=%s", code, out.String())
		}
		var pairedEnv struct {
			OK   bool            `json:"ok"`
			Data cliPairWaitData `json:"data"`
		}
		_ = json.Unmarshal(out.Bytes(), &pairedEnv)
		if !pairedEnv.OK || !pairedEnv.Data.Paired || pairedEnv.Data.Device == nil || pairedEnv.Data.Device.DeviceID != "dev_1" {
			t.Fatalf("unexpected paired wait env: %+v", pairedEnv)
		}

		// Expired
		out.Reset()
		code = executePairCmd([]string{"--wait-session", "ps_expired_1", "--timeout", "5"}, globalCLIOptions{JSON: true}, mkDeps(&out, &errBuf))
		if code == 0 {
			t.Fatalf("expected non-zero exit for expired session")
		}
		var expEnv cliJSONEnvelope
		_ = json.Unmarshal(out.Bytes(), &expEnv)
		if expEnv.Error == nil || expEnv.Error.Code != cliErrTimeout || expEnv.Error.Details["expired"] != true {
			t.Fatalf("expected timeout with expired=true, got %+v", expEnv)
		}

		// Timeout while still pending
		out.Reset()
		code = executePairCmd([]string{"--wait-session", "ps_timeout_1", "--timeout", "5"}, globalCLIOptions{JSON: true}, mkDeps(&out, &errBuf))
		if code == 0 {
			t.Fatalf("expected non-zero exit for wait timeout")
		}
		var toEnv cliJSONEnvelope
		_ = json.Unmarshal(out.Bytes(), &toEnv)
		if toEnv.Error == nil || toEnv.Error.Code != cliErrTimeout || toEnv.Error.Details["expired"] != false {
			t.Fatalf("expected timeout with expired=false, got %+v", toEnv)
		}

		// Failed credential save after code consumption -> internal_error (NOT timeout/expired)
		out.Reset()
		code = executePairCmd([]string{"--wait-session", "ps_failed_1", "--timeout", "5"}, globalCLIOptions{JSON: true}, mkDeps(&out, &errBuf))
		if code == 0 {
			t.Fatalf("expected non-zero exit for failed session")
		}
		var failEnv cliJSONEnvelope
		_ = json.Unmarshal(out.Bytes(), &failEnv)
		if failEnv.Error == nil || failEnv.Error.Code != cliErrInternalError || failEnv.Error.Details["status"] != "failed" || failEnv.Error.Details["expired"] != false {
			t.Fatalf("expected internal_error with status=failed and expired=false, got %+v", failEnv)
		}

		// Not found
		out.Reset()
		code = executePairCmd([]string{"--wait-session", "ps_unknown_1", "--timeout", "5"}, globalCLIOptions{JSON: true}, mkDeps(&out, &errBuf))
		if code == 0 {
			t.Fatalf("expected non-zero exit for unknown session")
		}
		var nfEnv cliJSONEnvelope
		_ = json.Unmarshal(out.Bytes(), &nfEnv)
		if nfEnv.Error == nil || nfEnv.Error.Code != cliErrNotFound {
			t.Fatalf("expected not_found, got %+v", nfEnv)
		}
	})
}

func TestExecuteListCmd_OnlineOfflineFailClosedAndRedaction(t *testing.T) {
	t.Run("online redaction, non-null empty array, and fail-closed on 401/500", func(t *testing.T) {
		tmpDir := t.TempDir()
		storePath := filepath.Join(tmpDir, "auth_store.json")
		// Seed a local file so we can verify online 401/500 NEVER silently falls back to it.
		localSeed := `[{"device_id":"dev_local_only","device_name":"Local Phone","platform":"ios","token_hash":"s256:SECRET_HASH","device_key":"SECRET_DEV_KEY_12345678","e2ee_key_b64":"SECRET_E2EE_KEY"}]`
		if err := os.WriteFile(storePath, []byte(localSeed), 0o600); err != nil {
			t.Fatal(err)
		}

		mode := "ok"
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/api/v1/version":
				_, _ = w.Write([]byte(`{"version":"1.3.5","app_name":"Multigravity"}`))
			case "/healthz":
				_, _ = w.Write([]byte(`{"status":"ok","version":"1.3.5"}`))
			case "/api/v1/devices":
				switch mode {
				case "ok":
					_, _ = w.Write([]byte(`[{"device_id":"dev_online","device_name":"Online iPhone","platform":"ios","token_hash":"s256:LEAK_ME_NOT","device_key":"DEVKEY_LEAK_NOT_123456","e2ee_key_b64":"E2EE_LEAK_NOT","e2ee_ready":true}]`))
				case "empty":
					_, _ = w.Write([]byte(`[]`))
				case "401":
					w.WriteHeader(http.StatusUnauthorized)
					_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
				case "500":
					w.WriteHeader(http.StatusInternalServerError)
					_, _ = w.Write([]byte(`{"error":"boom"}`))
				}
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()
		u, _ := url.Parse(srv.URL)
		port, _ := strconv.Atoi(u.Port())

		mkDeps := func(out, errBuf *bytes.Buffer) devicesDeps {
			return devicesDeps{
				stdout:          out,
				stderr:          errBuf,
				httpClient:      srv.Client(),
				readAdminToken:  func() string { return "adm_tok" },
				controlHost:     func() string { return "127.0.0.1" },
				defaultPortFunc: func() int { return port },
				getDataDir:      func() string { return tmpDir },
				authStorePath:   func() string { return storePath },
			}
		}

		// Online OK + strict redaction
		var out, errBuf bytes.Buffer
		code := executeListCmd(nil, globalCLIOptions{JSON: true}, mkDeps(&out, &errBuf))
		if code != 0 || errBuf.Len() != 0 {
			t.Fatalf("list online failed: exit=%d out=%s err=%s", code, out.String(), errBuf.String())
		}
		rawOut := out.String()
		for _, forbidden := range []string{"LEAK_ME_NOT", "DEVKEY_LEAK_NOT", "E2EE_LEAK_NOT", "token_hash", "device_key", "e2ee_key_b64"} {
			if strings.Contains(rawOut, forbidden) {
				t.Fatalf("list --json leaked sensitive field %q: %s", forbidden, rawOut)
			}
		}
		var okEnv struct {
			OK   bool        `json:"ok"`
			Data cliListData `json:"data"`
		}
		_ = json.Unmarshal(out.Bytes(), &okEnv)
		if !okEnv.OK || okEnv.Data.Source != "online" || okEnv.Data.Count != 1 || okEnv.Data.Devices[0].DeviceID != "dev_online" {
			t.Fatalf("unexpected online list data: %+v", okEnv)
		}

		// Online empty -> devices must be [] not null
		mode = "empty"
		out.Reset()
		code = executeListCmd(nil, globalCLIOptions{JSON: true}, mkDeps(&out, &errBuf))
		if code != 0 || !strings.Contains(out.String(), `"devices":[]`) {
			t.Fatalf("expected devices:[], got exit=%d out=%s", code, out.String())
		}

		// Online 401 -> must fail with unauthorized, NEVER fall back to localSeed
		mode = "401"
		out.Reset()
		code = executeListCmd(nil, globalCLIOptions{JSON: true}, mkDeps(&out, &errBuf))
		if code == 0 || strings.Contains(out.String(), "dev_local_only") {
			t.Fatalf("online 401 must not fall back to local store: exit=%d out=%s", code, out.String())
		}
		var unauthEnv cliJSONEnvelope
		_ = json.Unmarshal(out.Bytes(), &unauthEnv)
		if unauthEnv.Error == nil || unauthEnv.Error.Code != cliErrUnauthorized {
			t.Fatalf("expected unauthorized on 401, got %+v", unauthEnv)
		}

		// Online 500 -> must fail with internal_error, NEVER fall back to localSeed
		mode = "500"
		out.Reset()
		code = executeListCmd(nil, globalCLIOptions{JSON: true}, mkDeps(&out, &errBuf))
		if code == 0 || strings.Contains(out.String(), "dev_local_only") {
			t.Fatalf("online 500 must not fall back to local store: exit=%d out=%s", code, out.String())
		}
		var err500 cliJSONEnvelope
		_ = json.Unmarshal(out.Bytes(), &err500)
		if err500.Error == nil || err500.Error.Code != cliErrInternalError {
			t.Fatalf("expected internal_error on 500, got %+v", err500)
		}
	})

	t.Run("offline missing store returns empty array without creating files", func(t *testing.T) {
		closedSrv := httptest.NewServer(http.NewServeMux())
		u, _ := url.Parse(closedSrv.URL)
		deadPort, _ := strconv.Atoi(u.Port())
		closedSrv.Close()

		emptyDir := t.TempDir()
		missingStore := filepath.Join(emptyDir, "nested", "auth_store.json")

		var out, errBuf bytes.Buffer
		code := executeListCmd(nil, globalCLIOptions{JSON: true}, devicesDeps{
			stdout:          &out,
			stderr:          &errBuf,
			httpClient:      newLocalStatusHTTPClient(200 * time.Millisecond),
			controlHost:     func() string { return "127.0.0.1" },
			defaultPortFunc: func() int { return deadPort },
			getDataDir:      func() string { return emptyDir },
			authStorePath:   func() string { return missingStore },
		})
		if code != 0 || !strings.Contains(out.String(), `"source":"offline"`) || !strings.Contains(out.String(), `"devices":[]`) {
			t.Fatalf("unexpected offline empty list: exit=%d out=%s", code, out.String())
		}
		if _, err := os.Stat(filepath.Join(emptyDir, "auth_salt")); !os.IsNotExist(err) {
			t.Fatalf("offline list must NOT create auth_salt")
		}
		if _, err := os.Stat(filepath.Join(emptyDir, "nested")); !os.IsNotExist(err) {
			t.Fatalf("offline list must NOT create store directory")
		}
	})
}

func TestExecuteClearCmd_GuardsFailClosedAndOffline(t *testing.T) {
	t.Run("strict argument guards in json mode", func(t *testing.T) {
		badCases := [][]string{
			nil,
			{"all"},
			{"--all"},
			{"--all", "dev_1", "--yes"},
			{"--all", "--yes", "--help"},
			{"dev_1", "dev_2"},
			{"."},
			{"../escape"},
		}
		for _, tc := range badCases {
			var out, errBuf bytes.Buffer
			code := executeClearCmd(tc, globalCLIOptions{JSON: true}, devicesDeps{
				stdout:          &out,
				stderr:          &errBuf,
				defaultPortFunc: func() int { return 58900 },
			})
			if code == 0 {
				t.Fatalf("expected args %v to fail in --json mode, out=%s", tc, out.String())
			}
			var env cliJSONEnvelope
			_ = json.Unmarshal(out.Bytes(), &env)
			if env.Error == nil || env.Error.Code != cliErrInvalidArgs {
				t.Fatalf("args %v: expected invalid_args, got %+v", tc, env)
			}
		}

		// Reject ambiguous human-mode clear inputs (must NOT fall through into bulk clear).
		for _, badHuman := range [][]string{{"--all=false"}, {"--all=false", "all"}, {"--all", "dev_1"}} {
			var out, errBuf bytes.Buffer
			code := executeClearCmd(badHuman, globalCLIOptions{JSON: false}, devicesDeps{
				stdout:          &out,
				stderr:          &errBuf,
				defaultPortFunc: func() int { return 58900 },
			})
			if code == 0 {
				t.Fatalf("human mode %v should fail instead of clearing devices", badHuman)
			}
		}
	})

	t.Run("online error never mutates local auth_store.json", func(t *testing.T) {
		tmpDir := t.TempDir()
		storePath := filepath.Join(tmpDir, "auth_store.json")
		seed := `[{"device_id":"dev_keep","device_name":"Keep Me","platform":"ios"}]`
		if err := os.WriteFile(storePath, []byte(seed), 0o600); err != nil {
			t.Fatal(err)
		}

		delStatus := http.StatusUnauthorized
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/api/v1/version":
				_, _ = w.Write([]byte(`{"version":"1.3.5","app_name":"Multigravity"}`))
			case "/healthz":
				_, _ = w.Write([]byte(`{"status":"ok","version":"1.3.5"}`))
			case "/api/v1/devices/dev_keep":
				w.WriteHeader(delStatus)
				_, _ = w.Write([]byte(`{"error":"rejected"}`))
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()
		u, _ := url.Parse(srv.URL)
		port, _ := strconv.Atoi(u.Port())

		mkDeps := func(out, errBuf *bytes.Buffer) devicesDeps {
			return devicesDeps{
				stdout:          out,
				stderr:          errBuf,
				httpClient:      srv.Client(),
				readAdminToken:  func() string { return "bad_tok" },
				controlHost:     func() string { return "127.0.0.1" },
				defaultPortFunc: func() int { return port },
				getDataDir:      func() string { return tmpDir },
				authStorePath:   func() string { return storePath },
			}
		}

		var out, errBuf bytes.Buffer
		code := executeClearCmd([]string{"dev_keep"}, globalCLIOptions{JSON: true}, mkDeps(&out, &errBuf))
		if code == 0 {
			t.Fatalf("expected 401 failure")
		}
		var env cliJSONEnvelope
		_ = json.Unmarshal(out.Bytes(), &env)
		if env.Error == nil || env.Error.Code != cliErrUnauthorized {
			t.Fatalf("expected unauthorized, got %+v", env)
		}
		rawAfter, _ := os.ReadFile(storePath)
		if !strings.Contains(string(rawAfter), "dev_keep") {
			t.Fatalf("local auth_store.json must remain untouched after online 401")
		}

		delStatus = http.StatusNotFound
		out.Reset()
		code = executeClearCmd([]string{"dev_keep"}, globalCLIOptions{JSON: true}, mkDeps(&out, &errBuf))
		if code == 0 {
			t.Fatalf("expected 404 failure")
		}
		_ = json.Unmarshal(out.Bytes(), &env)
		if env.Error == nil || env.Error.Code != cliErrNotFound {
			t.Fatalf("expected not_found, got %+v", env)
		}
	})

	t.Run("offline clear refuses mutation when gateway.lock is held and succeeds when stopped", func(t *testing.T) {
		closedSrv := httptest.NewServer(http.NewServeMux())
		u, _ := url.Parse(closedSrv.URL)
		deadPort, _ := strconv.Atoi(u.Port())
		closedSrv.Close()

		tmpDir := t.TempDir()
		t.Setenv("MULTIGRAVITY_DATA_DIR", tmpDir)
		storePath := filepath.Join(tmpDir, "auth_store.json")
		st, err := auth.NewAuthStore(storePath)
		if err != nil {
			t.Fatalf("NewAuthStore: %v", err)
		}
		if err := st.AddDevice(auth.PairedDevice{DeviceID: "dev_1", DeviceName: "One", Platform: "ios"}); err != nil {
			t.Fatal(err)
		}
		if err := st.AddDevice(auth.PairedDevice{DeviceID: "dev_2", DeviceName: "Two", Platform: "android"}); err != nil {
			t.Fatal(err)
		}
		st.Close()

		// Live lock held with no reachable loopback -> must refuse with conflict!
		var out, errBuf bytes.Buffer
		code := executeClearCmd([]string{"dev_1"}, globalCLIOptions{JSON: true}, devicesDeps{
			stdout:          &out,
			stderr:          &errBuf,
			httpClient:      newLocalStatusHTTPClient(200 * time.Millisecond),
			controlHost:     func() string { return "127.0.0.1" },
			defaultPortFunc: func() int { return deadPort },
			getDataDir:      func() string { return tmpDir },
			probeLockHeld:   func(string) (bool, bool) { return true, true },
			authStorePath:   func() string { return storePath },
		})
		if code == 0 {
			t.Fatalf("expected conflict when gateway.lock is held")
		}
		var lockEnv cliJSONEnvelope
		_ = json.Unmarshal(out.Bytes(), &lockEnv)
		if lockEnv.Error == nil || lockEnv.Error.Code != cliErrConflict {
			t.Fatalf("expected conflict, got %+v", lockEnv)
		}

		// Acquire lock failure between probe and offline write -> must fail closed with conflict and leave store untouched!
		out.Reset()
		code = executeClearCmd([]string{"dev_1"}, globalCLIOptions{JSON: true}, devicesDeps{
			stdout:          &out,
			stderr:          &errBuf,
			httpClient:      newLocalStatusHTTPClient(200 * time.Millisecond),
			controlHost:     func() string { return "127.0.0.1" },
			defaultPortFunc: func() int { return deadPort },
			getDataDir:      func() string { return tmpDir },
			probeLockHeld:   func(string) (bool, bool) { return false, false },
			acquireLock:     func(string) (*instanceLock, error) { return nil, ErrInstanceAlreadyRunning },
			authStorePath:   func() string { return storePath },
		})
		if code == 0 {
			t.Fatalf("expected conflict when acquireLock fails during offline clear")
		}
		_ = json.Unmarshal(out.Bytes(), &lockEnv)
		if lockEnv.Error == nil || lockEnv.Error.Code != cliErrConflict {
			t.Fatalf("expected conflict on acquireLock failure, got %+v", lockEnv)
		}

		// External auth_store.json outside dataDir -> must refuse offline mutation with conflict!
		externalStore := filepath.Join(t.TempDir(), "external_auth_store.json")
		if err := os.WriteFile(externalStore, []byte(`[{"device_id":"dev_ext","device_name":"Ext","platform":"ios"}]`), 0o600); err != nil {
			t.Fatal(err)
		}
		out.Reset()
		code = executeClearCmd([]string{"dev_ext"}, globalCLIOptions{JSON: true}, devicesDeps{
			stdout:          &out,
			stderr:          &errBuf,
			httpClient:      newLocalStatusHTTPClient(200 * time.Millisecond),
			controlHost:     func() string { return "127.0.0.1" },
			defaultPortFunc: func() int { return deadPort },
			getDataDir:      func() string { return tmpDir },
			probeLockHeld:   func(string) (bool, bool) { return false, false },
			acquireLock:     acquireInstanceLock,
			authStorePath:   func() string { return externalStore },
		})
		if code == 0 {
			t.Fatalf("expected conflict when offline clear targets external auth store outside dataDir")
		}
		_ = json.Unmarshal(out.Bytes(), &lockEnv)
		if lockEnv.Error == nil || lockEnv.Error.Code != cliErrConflict {
			t.Fatalf("expected conflict for external auth store, got %+v", lockEnv)
		}

		// Stopped cleanly -> single device removal then --all --yes (holding real exclusive gateway.lock!)
		mkOfflineDeps := func(o, e *bytes.Buffer) devicesDeps {
			return devicesDeps{
				stdout:          o,
				stderr:          e,
				httpClient:      newLocalStatusHTTPClient(200 * time.Millisecond),
				controlHost:     func() string { return "127.0.0.1" },
				defaultPortFunc: func() int { return deadPort },
				getDataDir:      func() string { return tmpDir },
				probeLockHeld:   probeInstanceLockHeld,
				acquireLock:     acquireInstanceLock,
				authStorePath:   func() string { return storePath },
			}
		}

		out.Reset()
		code = executeClearCmd([]string{"dev_1"}, globalCLIOptions{JSON: true}, mkOfflineDeps(&out, &errBuf))
		if code != 0 {
			t.Fatalf("offline single clear failed: exit=%d out=%s", code, out.String())
		}
		var clearEnv struct {
			OK   bool         `json:"ok"`
			Data cliClearData `json:"data"`
		}
		_ = json.Unmarshal(out.Bytes(), &clearEnv)
		if !clearEnv.OK || clearEnv.Data.Source != "offline" || clearEnv.Data.ClearedCount != 1 || clearEnv.Data.DeviceID != "dev_1" {
			t.Fatalf("unexpected offline clear data: %+v", clearEnv)
		}

		// Removing already-deleted device -> not_found
		out.Reset()
		code = executeClearCmd([]string{"dev_1"}, globalCLIOptions{JSON: true}, mkOfflineDeps(&out, &errBuf))
		if code == 0 {
			t.Fatalf("expected not_found on second removal")
		}
		var nfEnv cliJSONEnvelope
		_ = json.Unmarshal(out.Bytes(), &nfEnv)
		if nfEnv.Error == nil || nfEnv.Error.Code != cliErrNotFound {
			t.Fatalf("expected not_found, got %+v", nfEnv)
		}

		// Clear all with --all --yes
		out.Reset()
		code = executeClearCmd([]string{"--all", "--yes"}, globalCLIOptions{JSON: true}, mkOfflineDeps(&out, &errBuf))
		if code != 0 {
			t.Fatalf("offline clear --all --yes failed: exit=%d out=%s", code, out.String())
		}
		_ = json.Unmarshal(out.Bytes(), &clearEnv)
		if !clearEnv.OK || clearEnv.Data.Source != "offline" || !clearEnv.Data.All || clearEnv.Data.ClearedCount != 1 {
			t.Fatalf("unexpected offline clear all data: %+v", clearEnv)
		}
	})
}

func TestExecuteUpdateCmd_JSONModesPackageManagedAndErrors(t *testing.T) {
	t.Run("package_managed blocks apply without --force but allows --check and --force", func(t *testing.T) {
		wingetPath := `C:\Users\alice\AppData\Local\Microsoft\WinGet\Packages\GHSaiMo.Multigravity_Microsoft.Winget.Source_8wekyb3d8bbwe\mgy.exe`
		updaterCalled := false

		var out, errBuf bytes.Buffer
		code := executeUpdateCmd(nil, globalCLIOptions{JSON: true}, updateDeps{
			stdout:          &out,
			stderr:          &errBuf,
			currentVersion:  "1.3.4",
			resolveExecPath: func() (string, error) { return wingetPath, nil },
			runUpdater: func(_ context.Context, _ updater.Options) (*updater.Result, error) {
				updaterCalled = true
				return nil, nil
			},
		})
		if code == 0 || updaterCalled {
			t.Fatalf("expected package_managed failure without calling runUpdater: exit=%d called=%v out=%s", code, updaterCalled, out.String())
		}
		var pmEnv cliJSONEnvelope
		_ = json.Unmarshal(out.Bytes(), &pmEnv)
		if pmEnv.Error == nil || pmEnv.Error.Code != cliErrPackageManaged || pmEnv.Error.Details["install_source"] != "winget" {
			t.Fatalf("expected package_managed for winget, got %+v", pmEnv)
		}

		// --check --json succeeds on package-managed install
		out.Reset()
		var gotOutWriter io.Writer
		code = executeUpdateCmd([]string{"--check"}, globalCLIOptions{JSON: true}, updateDeps{
			stdout:          &out,
			stderr:          &errBuf,
			currentVersion:  "1.3.4",
			resolveExecPath: func() (string, error) { return wingetPath, nil },
			runUpdater: func(_ context.Context, o updater.Options) (*updater.Result, error) {
				gotOutWriter = o.Out
				return &updater.Result{
					CurrentVersion: "1.3.4",
					LatestVersion:  "1.3.5",
					Tag:            "v1.3.5",
					ReleaseTag:     "v1.3.5",
					UpToDate:       false,
				}, nil
			},
		})
		if code != 0 || gotOutWriter != io.Discard {
			t.Fatalf("check --json failed or did not silence Out: exit=%d out=%s", code, out.String())
		}
		var chkEnv struct {
			OK   bool          `json:"ok"`
			Data cliUpdateData `json:"data"`
		}
		_ = json.Unmarshal(out.Bytes(), &chkEnv)
		if !chkEnv.OK || !chkEnv.Data.CheckOnly || chkEnv.Data.InstallSource != "winget" || chkEnv.Data.LatestVersion != "1.3.5" {
			t.Fatalf("unexpected check json: %+v", chkEnv)
		}

		// Standalone --check --version beta --json keeps beta in upgrade_command
		out.Reset()
		code = executeUpdateCmd([]string{"--check", "--version", "beta"}, globalCLIOptions{JSON: true}, updateDeps{
			stdout:          &out,
			stderr:          &errBuf,
			currentVersion:  "1.3.4",
			resolveExecPath: func() (string, error) { return `C:\Users\alice\.local\bin\mgy.exe`, nil },
			runUpdater: func(_ context.Context, _ updater.Options) (*updater.Result, error) {
				return &updater.Result{
					CurrentVersion: "1.3.4",
					LatestVersion:  "1.3.5-beta.1",
					Tag:            "v1.3.5-beta.1",
					ReleaseTag:     "beta",
					UpToDate:       false,
				}, nil
			},
		})
		if code != 0 {
			t.Fatalf("check --version beta --json failed: exit=%d out=%s", code, out.String())
		}
		var betaEnv struct {
			OK   bool          `json:"ok"`
			Data cliUpdateData `json:"data"`
		}
		_ = json.Unmarshal(out.Bytes(), &betaEnv)
		if !betaEnv.OK || betaEnv.Data.Channel != "beta" || betaEnv.Data.UpgradeCommand != "mgy update --beta" {
			t.Fatalf("expected beta channel and upgrade_command 'mgy update --beta', got %+v", betaEnv.Data)
		}
	})

	t.Run("successful apply reports restart_required and maps errors cleanly", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		code := executeUpdateCmd(nil, globalCLIOptions{JSON: true}, updateDeps{
			stdout:          &out,
			stderr:          &errBuf,
			currentVersion:  "1.3.4",
			resolveExecPath: func() (string, error) { return `C:\Users\alice\.local\bin\mgy.exe`, nil },
			runUpdater: func(_ context.Context, o updater.Options) (*updater.Result, error) {
				if o.Out != io.Discard {
					t.Errorf("expected updater Out=io.Discard in --json mode")
				}
				return &updater.Result{
					CurrentVersion:   "1.3.4",
					LatestVersion:    "1.3.5",
					Tag:              "v1.3.5",
					ReleaseTag:       "v1.3.5",
					TargetPath:       `C:\Users\alice\.local\bin\mgy.exe`,
					Updated:          true,
					ChecksumVerified: true,
				}, nil
			},
			probeRunningGateway: func(_ context.Context, _ int, _ bool) (string, bool) { return "1.3.4", true },
			isServiceInstalled:  func(_ context.Context) bool { return true },
		})
		if code != 0 || errBuf.Len() != 0 {
			t.Fatalf("update apply failed: exit=%d out=%s err=%s", code, out.String(), errBuf.String())
		}
		var applyEnv struct {
			OK   bool          `json:"ok"`
			Data cliUpdateData `json:"data"`
		}
		_ = json.Unmarshal(out.Bytes(), &applyEnv)
		if !applyEnv.OK || !applyEnv.Data.Updated || !applyEnv.Data.GatewayRunning || !applyEnv.Data.RestartRequired || !applyEnv.Data.ServiceInstalled {
			t.Fatalf("unexpected apply json: %+v", applyEnv)
		}

		// Error mapping matrix
		errCases := []struct {
			name     string
			err      error
			wantCode string
		}{
			{"invalid version", fmt.Errorf("%w: bad", updater.ErrInvalidVersion), cliErrInvalidArgs},
			{"binary locked", fmt.Errorf("%w: mgy.exe.old busy", updater.ErrBinaryLocked), cliErrBinaryLocked},
			{"permission denied sentinel", fmt.Errorf("%w: /usr/local/bin", updater.ErrPermissionDenied), cliErrElevationRequired},
			{"os permission denied", fmt.Errorf("rename failed: %w", os.ErrPermission), cliErrElevationRequired},
			{"network error", &url.Error{Op: "Get", URL: "https://github.com", Err: errors.New("dial tcp timeout")}, cliErrNetworkError},
			{"unknown internal error", errors.New("unexpected disk failure"), cliErrInternalError},
		}
		for _, tc := range errCases {
			out.Reset()
			code := executeUpdateCmd(nil, globalCLIOptions{JSON: true}, updateDeps{
				stdout:          &out,
				stderr:          &errBuf,
				currentVersion:  "1.3.4",
				resolveExecPath: func() (string, error) { return "/usr/local/bin/mgy", nil },
				runUpdater: func(_ context.Context, _ updater.Options) (*updater.Result, error) {
					return nil, tc.err
				},
			})
			if code == 0 {
				t.Fatalf("%s: expected non-zero exit", tc.name)
			}
			var e cliJSONEnvelope
			_ = json.Unmarshal(out.Bytes(), &e)
			if e.Error == nil || e.Error.Code != tc.wantCode {
				t.Fatalf("%s: error code = %+v, want %q", tc.name, e.Error, tc.wantCode)
			}
		}
	})
}

func TestCapabilitiesAndJSONRoutingV1Complete(t *testing.T) {
	caps := cliJSONCapabilities()
	want := []string{"envelope.v1", "version.v1", "status.v1", "stop.v1", "pair.v1", "devices.v1", "update.v1", "instances.v1", "send.v1"}
	if len(caps) != len(want) {
		t.Fatalf("capabilities = %v, want %v", caps, want)
	}
	for i := range want {
		if caps[i] != want[i] {
			t.Fatalf("capabilities[%d] = %q, want %q", i, caps[i], want[i])
		}
	}

	for _, cmd := range []string{"version", "status", "stop", "pair", "list", "clear", "update", "upgrade", "instances", "send"} {
		if !supportsJSONCommand([]string{cmd}) {
			t.Fatalf("expected supportsJSONCommand(%q) == true", cmd)
		}
	}
	if got := inferCommandName([]string{"upgrade", "--check"}); got != "update" {
		t.Fatalf("inferCommandName(upgrade) = %q, want update", got)
	}

	// Shared auth store path resolver matches startup precedence (AUTH_STORE_PATH over MULTIGRAVITY_AUTH_STORE_PATH)
	// and anchors relative overrides to dataDir instead of process working directory.
	tmp := t.TempDir()
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmp)
	authPath := filepath.Join(tmp, "legacy-auth.json")
	mgyAuthPath := filepath.Join(tmp, "mgy-auth.json")
	t.Setenv("AUTH_STORE_PATH", authPath)
	t.Setenv("MULTIGRAVITY_AUTH_STORE_PATH", mgyAuthPath)
	if got := resolveGatewayAuthStorePath(); got != authPath {
		t.Fatalf("resolveGatewayAuthStorePath() = %q, want %q", got, authPath)
	}
	t.Setenv("AUTH_STORE_PATH", "rel/custom_store.json")
	wantRel := filepath.Join(absCleanPath(tmp), "rel", "custom_store.json")
	if got := resolveGatewayAuthStorePath(); got != wantRel {
		t.Fatalf("relative AUTH_STORE_PATH = %q, want %q", got, wantRel)
	}
	t.Setenv("AUTH_STORE_PATH", "")
	if got := resolveGatewayAuthStorePath(); got != mgyAuthPath {
		t.Fatalf("resolveGatewayAuthStorePath() = %q, want %q", got, mgyAuthPath)
	}
}

func TestIsPathWithinDir_CaseInsensitiveAndSymlinks(t *testing.T) {
	root := t.TempDir()
	dataDir := filepath.Join(root, "DataProfile")
	outsideDir := filepath.Join(root, "OutsideDir")
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outsideDir, 0o700); err != nil {
		t.Fatal(err)
	}

	insideFile := filepath.Join(dataDir, "auth_store.json")
	if err := os.WriteFile(insideFile, []byte("[]"), 0o600); err != nil {
		t.Fatal(err)
	}
	outsideFile := filepath.Join(outsideDir, "auth_store.json")
	if err := os.WriteFile(outsideFile, []byte("[]"), 0o600); err != nil {
		t.Fatal(err)
	}

	if !isPathWithinDir(insideFile, dataDir) {
		t.Fatalf("expected %s to be within %s", insideFile, dataDir)
	}
	if isPathWithinDir(outsideFile, dataDir) {
		t.Fatalf("expected %s not to be within %s", outsideFile, dataDir)
	}
	if !isPathWithinDir(filepath.Join(dataDir, "not_yet_created.json"), dataDir) {
		t.Fatalf("expected non-existent child file to be within %s", dataDir)
	}

	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		upperInside := filepath.Join(strings.ToUpper(dataDir), "AUTH_STORE.JSON")
		lowerDataDir := strings.ToLower(dataDir)
		if !isPathWithinDir(upperInside, lowerDataDir) {
			t.Fatalf("expected case-mismatched child %s to be within %s on %s", upperInside, lowerDataDir, runtime.GOOS)
		}
	}

	// Symlinked alias directory pointing to dataDir must still match, whereas a symlink inside
	// dataDir escaping to outsideDir (both existing and dangling) must be rejected.
	if runtime.GOOS != "windows" {
		aliasDir := filepath.Join(root, "alias_data")
		if err := os.Symlink(dataDir, aliasDir); err != nil {
			t.Fatalf("symlink aliasDir: %v", err)
		}
		if !isPathWithinDir(insideFile, aliasDir) {
			t.Fatalf("expected %s to be within symlinked alias %s", insideFile, aliasDir)
		}
		if !isPathWithinDir(filepath.Join(aliasDir, "future.json"), dataDir) {
			t.Fatalf("expected future file via symlinked alias %s to be within %s", aliasDir, dataDir)
		}

		escapeLink := filepath.Join(dataDir, "escape_store.json")
		if err := os.Symlink(outsideFile, escapeLink); err != nil {
			t.Fatalf("symlink escapeLink: %v", err)
		}
		if isPathWithinDir(escapeLink, dataDir) {
			t.Fatalf("expected escaping symlink %s -> %s to be rejected", escapeLink, outsideFile)
		}

		danglingEscape := filepath.Join(dataDir, "dangling_escape.json")
		if err := os.Symlink(filepath.Join(outsideDir, "missing.json"), danglingEscape); err != nil {
			t.Fatalf("symlink danglingEscape: %v", err)
		}
		if isPathWithinDir(danglingEscape, dataDir) {
			t.Fatalf("expected dangling escaping symlink %s to be rejected", danglingEscape)
		}
	}
}
