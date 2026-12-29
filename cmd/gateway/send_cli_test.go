package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/e2ee"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/web"
)

func TestParseSendArgsValidation(t *testing.T) {
	t.Run("accepts default queue mode and positional message", func(t *testing.T) {
		got, err := parseSendArgs([]string{"conv-123", "hello world"}, 58900)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if got.conversationID != "conv-123" || got.message != "hello world" || got.mode != "queue" || got.port != 58900 || got.portExplicit {
			t.Fatalf("unexpected parsed args: %+v", got)
		}
	})

	t.Run("accepts flags after positional args and custom port", func(t *testing.T) {
		got, err := parseSendArgs([]string{"conv-123", "follow up", "--mode", "interrupt", "-port", "59123"}, 58900)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if got.conversationID != "conv-123" || got.message != "follow up" || got.mode != "interrupt" || got.port != 59123 || !got.portExplicit {
			t.Fatalf("unexpected parsed args: %+v", got)
		}
	})

	t.Run("accepts -- separator for message starting with dash", func(t *testing.T) {
		got, err := parseSendArgs([]string{"--mode=auto", "conv-123", "--", "--not-a-flag"}, 58900)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if got.mode != "auto" || got.message != "--not-a-flag" {
			t.Fatalf("unexpected parsed args: %+v", got)
		}
	})

	t.Run("accepts stdin mode without positional message", func(t *testing.T) {
		got, err := parseSendArgs([]string{"conv-123", "--stdin"}, 58900)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if !got.useStdin || got.conversationID != "conv-123" {
			t.Fatalf("unexpected parsed args: %+v", got)
		}
	})

	invalidCases := []struct {
		name string
		args []string
	}{
		{"no args", nil},
		{"missing message without stdin", []string{"conv-123"}},
		{"both positional message and stdin", []string{"conv-123", "hi", "--stdin"}},
		{"invalid mode", []string{"conv-123", "hi", "--mode", "force"}},
		{"invalid port", []string{"conv-123", "hi", "-port", "99999"}},
		{"unknown flag", []string{"conv-123", "hi", "--bogus"}},
		{"whitespace conversation id", []string{"conv 123", "hi"}},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parseSendArgs(tc.args, 58900); err == nil {
				t.Fatalf("expected parse error for %v", tc.args)
			}
		})
	}
}

func TestExecuteSendCmdSelfSendAndHopGuardrails(t *testing.T) {
	var networkHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		networkHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())

	makeDeps := func(env map[string]string, stdin string) (sendDeps, *bytes.Buffer, *bytes.Buffer) {
		var out, errBuf bytes.Buffer
		deps := sendDeps{
			stdout:         &out,
			stderr:         &errBuf,
			stdin:          strings.NewReader(stdin),
			getenv:         func(k string) string { return env[k] },
			httpClient:     srv.Client(),
			controlHost:    func() string { return "127.0.0.1" },
			defaultPort:    func() int { return port },
			getDataDir:     func() string { return t.TempDir() },
			readAdminToken: func() string { return "tok-admin" },
		}
		return deps, &out, &errBuf
	}

	t.Run("rejects self-send when ANTIGRAVITY_CONVERSATION_ID matches target", func(t *testing.T) {
		deps, out, _ := makeDeps(map[string]string{
			"ANTIGRAVITY_CONVERSATION_ID": "conv-self-999",
		}, "")
		code := executeSendCmd([]string{"CONV-SELF-999", "ping self"}, globalCLIOptions{JSON: true}, deps)
		if code == 0 {
			t.Fatalf("expected non-zero exit for self-send")
		}
		if networkHits.Load() != 0 {
			t.Fatalf("self-send must be blocked before contacting gateway, got %d hits", networkHits.Load())
		}
		var env cliJSONEnvelope
		if err := json.Unmarshal(out.Bytes(), &env); err != nil {
			t.Fatalf("unmarshal json: %v (raw=%s)", err, out.String())
		}
		if env.OK || env.Command != "send" || env.Error == nil || env.Error.Code != cliErrConflict {
			t.Fatalf("unexpected error envelope: %+v", env)
		}
	})

	t.Run("rejects recursive send when MGY_SEND_HOP=1", func(t *testing.T) {
		deps, out, _ := makeDeps(map[string]string{
			"MGY_SEND_HOP": "1",
		}, "")
		code := executeSendCmd([]string{"conv-other", "bounce"}, globalCLIOptions{JSON: true}, deps)
		if code == 0 {
			t.Fatalf("expected non-zero exit for MGY_SEND_HOP=1")
		}
		if networkHits.Load() != 0 {
			t.Fatalf("hop limit must block before contacting gateway, got %d hits", networkHits.Load())
		}
		var env cliJSONEnvelope
		if err := json.Unmarshal(out.Bytes(), &env); err != nil {
			t.Fatalf("unmarshal json: %v", err)
		}
		if env.OK || env.Error == nil || env.Error.Code != cliErrConflict {
			t.Fatalf("unexpected error envelope: %+v", env)
		}
	})

	t.Run("rejects invalid non-integer MGY_SEND_HOP", func(t *testing.T) {
		deps, out, _ := makeDeps(map[string]string{
			"MGY_SEND_HOP": "abc",
		}, "")
		code := executeSendCmd([]string{"conv-other", "bounce"}, globalCLIOptions{JSON: true}, deps)
		if code == 0 {
			t.Fatalf("expected non-zero exit for invalid MGY_SEND_HOP")
		}
		var env cliJSONEnvelope
		_ = json.Unmarshal(out.Bytes(), &env)
		if env.Error == nil || env.Error.Code != cliErrInvalidArgs {
			t.Fatalf("expected invalid_args, got %+v", env.Error)
		}
	})

	t.Run("rejects empty stdin message", func(t *testing.T) {
		deps, out, _ := makeDeps(nil, "   \n\t ")
		code := executeSendCmd([]string{"conv-other", "--stdin"}, globalCLIOptions{JSON: true}, deps)
		if code == 0 {
			t.Fatalf("expected non-zero exit for blank stdin")
		}
		var env cliJSONEnvelope
		_ = json.Unmarshal(out.Bytes(), &env)
		if env.Error == nil || env.Error.Code != cliErrInvalidArgs {
			t.Fatalf("expected invalid_args, got %+v", env.Error)
		}
	})
}

func TestAdminSendHandlerFourLayerSecurityAndHopGuard(t *testing.T) {
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "super-secret-send-token")

	var upstreamHits atomic.Int32
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage") {
			upstreamHits.Add(1)
			_, _ = w.Write([]byte(`{}`))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory") {
			_, _ = w.Write([]byte(`{"status":"CASCADE_RUN_STATUS_IDLE","trajectory":{"cascadeId":"conv-sec-1","steps":[]}}`))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer upstream.Close()

	u, _ := url.Parse(upstream.URL)
	upPort, _ := strconv.Atoi(u.Port())

	insp := &stubScopedDiscoverer{
		scope: inspector.ScopeDesktopOnly,
		cur:   &inspector.InstanceInfo{PID: 1001, Port: upPort, CSRFToken: "csrf-sec", IsHealthy: true},
	}
	p := proxy.NewProxy(insp)
	t.Cleanup(p.Shutdown)
	handler := newAdminSendHandler(p, nil)

	validBody := `{"conversation_id":"conv-sec-1","message":"hello","mode":"queue","hop":1}`

	// 1. Non-loopback RemoteAddr rejected (403)
	reqNonLoopback := httptest.NewRequest(http.MethodPost, adminSendEndpointPath, strings.NewReader(validBody))
	reqNonLoopback.RemoteAddr = "192.168.1.50:54321"
	reqNonLoopback.Header.Set("Authorization", "Bearer super-secret-send-token")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, reqNonLoopback)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-loopback status = %d, want 403", rec.Code)
	}

	// 2. Proxied loopback request rejected (403)
	reqProxied := httptest.NewRequest(http.MethodPost, adminSendEndpointPath, strings.NewReader(validBody))
	reqProxied.RemoteAddr = "127.0.0.1:54321"
	reqProxied.Header.Set("X-Forwarded-For", "203.0.113.10")
	reqProxied.Header.Set("Authorization", "Bearer super-secret-send-token")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, reqProxied)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("proxied status = %d, want 403", rec.Code)
	}

	// 3. E2EE relay transport rejected (403)
	reqRelay := httptest.NewRequest(http.MethodPost, adminSendEndpointPath, strings.NewReader(validBody))
	reqRelay.RemoteAddr = "127.0.0.1:54321"
	reqRelay.Header.Set("Authorization", "Bearer super-secret-send-token")
	reqRelay = reqRelay.WithContext(e2ee.WithRelayTransport(reqRelay.Context()))
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, reqRelay)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("relay status = %d, want 403", rec.Code)
	}

	// 4. Missing Bearer token rejected (401)
	reqNoTok := httptest.NewRequest(http.MethodPost, adminSendEndpointPath, strings.NewReader(validBody))
	reqNoTok.RemoteAddr = "127.0.0.1:54321"
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, reqNoTok)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing token status = %d, want 401", rec.Code)
	}

	// 5. Wrong Bearer token rejected (401)
	reqWrongTok := httptest.NewRequest(http.MethodPost, adminSendEndpointPath, strings.NewReader(validBody))
	reqWrongTok.RemoteAddr = "127.0.0.1:54321"
	reqWrongTok.Header.Set("Authorization", "Bearer wrong-token")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, reqWrongTok)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong token status = %d, want 401", rec.Code)
	}

	// 6. Server-side hop > 1 rejected (409)
	reqHop2 := httptest.NewRequest(http.MethodPost, adminSendEndpointPath, strings.NewReader(`{"conversation_id":"conv-sec-1","message":"loop","mode":"queue","hop":2}`))
	reqHop2.RemoteAddr = "127.0.0.1:54321"
	reqHop2.Header.Set("Authorization", "Bearer super-secret-send-token")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, reqHop2)
	if rec.Code != http.StatusConflict {
		t.Fatalf("hop=2 status = %d, want 409", rec.Code)
	}

	// 7. Server-side X-Mgy-Send-Hop header > 1 rejected (409)
	reqHdrHop2 := httptest.NewRequest(http.MethodPost, adminSendEndpointPath, strings.NewReader(validBody))
	reqHdrHop2.RemoteAddr = "127.0.0.1:54321"
	reqHdrHop2.Header.Set("Authorization", "Bearer super-secret-send-token")
	reqHdrHop2.Header.Set(headerLocalSendHop, "2")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, reqHdrHop2)
	if rec.Code != http.StatusConflict {
		t.Fatalf("header hop=2 status = %d, want 409", rec.Code)
	}

	// 8. Server-side self-send rejected (409)
	reqSelf := httptest.NewRequest(http.MethodPost, adminSendEndpointPath, strings.NewReader(`{"conversation_id":"conv-sec-1","sender_conversation_id":"conv-sec-1","message":"self","mode":"queue","hop":1}`))
	reqSelf.RemoteAddr = "127.0.0.1:54321"
	reqSelf.Header.Set("Authorization", "Bearer super-secret-send-token")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, reqSelf)
	if rec.Code != http.StatusConflict {
		t.Fatalf("self-send status = %d, want 409", rec.Code)
	}

	if upstreamHits.Load() != 0 {
		t.Fatalf("rejected requests must never reach upstream, got %d hits", upstreamHits.Load())
	}

	// 9. Valid 4-layer authenticated loopback request succeeds (200)
	reqOK := httptest.NewRequest(http.MethodPost, adminSendEndpointPath, strings.NewReader(validBody))
	reqOK.RemoteAddr = "127.0.0.1:54321"
	reqOK.Header.Set("Authorization", "Bearer super-secret-send-token")
	reqOK.Header.Set(headerLocalSendHop, "1")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, reqOK)
	if rec.Code != http.StatusOK {
		t.Fatalf("valid local send status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
	if upstreamHits.Load() != 1 {
		t.Fatalf("expected 1 upstream SendUserCascadeMessage call, got %d", upstreamHits.Load())
	}
}

func TestExecuteSendCmdEndToEndQueueAndInterruptThroughRouter(t *testing.T) {
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "e2e-admin-tok")

	var mu sync.Mutex
	var upstreamPayloads []map[string]any
	upstreamStatus := "CASCADE_RUN_STATUS_RUNNING"

	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			mu.Lock()
			st := upstreamStatus
			mu.Unlock()
			_, _ = w.Write([]byte(`{"status":"` + st + `","trajectory":{"cascadeId":"conv-e2e-1","steps":[]}}`))
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			mu.Lock()
			upstreamPayloads = append(upstreamPayloads, body)
			mu.Unlock()
			_, _ = w.Write([]byte(`{}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer upstream.Close()

	upURL, _ := url.Parse(upstream.URL)
	upPort, _ := strconv.Atoi(upURL.Port())

	dataDir := t.TempDir()
	authStore, err := auth.NewAuthStore(dataDir + "/auth_store.json")
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(authStore.Close)
	pm := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pm, "127.0.0.1", 58900, false)
	t.Cleanup(authHandler.Close)

	insp := &stubScopedDiscoverer{
		scope: inspector.ScopeDesktopOnly,
		cur:   &inspector.InstanceInfo{PID: 1002, Port: upPort, CSRFToken: "csrf-e2e", IsHealthy: true},
	}
	p := proxy.NewProxy(insp)
	t.Cleanup(p.Shutdown)

	router := buildRouterWithOptions(authStore, authHandler, p, insp, time.Now(), web.Handler(), auth.AuthPolicy{
		ListenLoopback: true,
	}, routerOptions{
		GatewayID:   "gw-e2e-send",
		ShutdownCtx: context.Background(),
	})
	gw := httptest.NewServer(router)
	defer gw.Close()

	gwURL, _ := url.Parse(gw.URL)
	gwPort, _ := strconv.Atoi(gwURL.Port())

	runCLI := func(args []string, stdin string) (int, cliJSONEnvelope, cliSendData) {
		var out, errBuf bytes.Buffer
		deps := sendDeps{
			stdout:         &out,
			stderr:         &errBuf,
			stdin:          strings.NewReader(stdin),
			getenv:         func(string) string { return "" },
			httpClient:     gw.Client(),
			controlHost:    func() string { return "127.0.0.1" },
			defaultPort:    func() int { return gwPort },
			getDataDir:     func() string { return dataDir },
			readAdminToken: func() string { return "e2e-admin-tok" },
		}
		code := executeSendCmd(args, globalCLIOptions{JSON: true}, deps)
		var env cliJSONEnvelope
		if err := json.Unmarshal(out.Bytes(), &env); err != nil {
			t.Fatalf("unmarshal json envelope: %v (raw=%s)", err, out.String())
		}
		var data cliSendData
		if env.OK {
			raw, _ := json.Marshal(env.Data)
			_ = json.Unmarshal(raw, &data)
		}
		return code, env, data
	}

	// 1. Default queue mode via --stdin -> deliveryStrategy=2 (WHEN_IDLE)
	code, env, data := runCLI([]string{"conv-e2e-1", "--stdin"}, "line1\nline2\n")
	if code != 0 || !env.OK {
		t.Fatalf("queue stdin send failed: code=%d env=%+v", code, env)
	}
	if data.Mode != "queue" || data.DeliveryStrategy != 2 || data.DeliveryStrategyName != "WHEN_IDLE" || data.Delivery != "queued" || data.Hop != 1 {
		t.Fatalf("unexpected queue send data: %+v", data)
	}

	// 2. Interrupt mode -> deliveryStrategy=1 (NEXT_INVOCATION)
	code, env, data = runCLI([]string{"conv-e2e-1", "urgent steer", "--mode", "interrupt"}, "")
	if code != 0 || !env.OK {
		t.Fatalf("interrupt send failed: code=%d env=%+v", code, env)
	}
	if data.Mode != "interrupt" || data.DeliveryStrategy != 1 || data.DeliveryStrategyName != "NEXT_INVOCATION" || data.Delivery != "interrupted" {
		t.Fatalf("unexpected interrupt send data: %+v", data)
	}

	// Verify exact upstream SendUserCascadeMessage payloads
	mu.Lock()
	defer mu.Unlock()
	if len(upstreamPayloads) != 2 {
		t.Fatalf("expected 2 upstream payloads, got %d", len(upstreamPayloads))
	}
	if upstreamPayloads[0]["deliveryStrategy"] != float64(2) {
		t.Fatalf("payload[0].deliveryStrategy = %v, want 2", upstreamPayloads[0]["deliveryStrategy"])
	}
	items0, _ := upstreamPayloads[0]["items"].([]any)
	if len(items0) != 1 || items0[0].(map[string]any)["text"] != "line1\nline2" {
		t.Fatalf("unexpected stdin items[0]: %+v", items0)
	}
	if upstreamPayloads[1]["deliveryStrategy"] != float64(1) {
		t.Fatalf("payload[1].deliveryStrategy = %v, want 1", upstreamPayloads[1]["deliveryStrategy"])
	}
}

func TestExecuteSendCmdRefusesLegacyGatewayWithoutLocalSendCap(t *testing.T) {
	var sentAuthHeader atomic.Bool
	legacyGW := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			sentAuthHeader.Store(true)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/version":
			_, _ = w.Write([]byte(`{"version":"1.3.9","app_name":"Multigravity","local_shutdown":true,"local_send":false}`))
		case "/healthz":
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer legacyGW.Close()

	u, _ := url.Parse(legacyGW.URL)
	port, _ := strconv.Atoi(u.Port())

	var out, errBuf bytes.Buffer
	deps := sendDeps{
		stdout:         &out,
		stderr:         &errBuf,
		getenv:         func(string) string { return "" },
		httpClient:     legacyGW.Client(),
		controlHost:    func() string { return "127.0.0.1" },
		defaultPort:    func() int { return port },
		getDataDir:     func() string { return t.TempDir() },
		readAdminToken: func() string { return "secret-should-not-leak" },
	}
	code := executeSendCmd([]string{"conv-1", "hi"}, globalCLIOptions{JSON: true}, deps)
	if code == 0 {
		t.Fatalf("expected non-zero exit for legacy gateway without local_send")
	}
	if sentAuthHeader.Load() {
		t.Fatalf("admin_token must NOT be sent when local_send capability is false")
	}
	var env cliJSONEnvelope
	_ = json.Unmarshal(out.Bytes(), &env)
	if env.Error == nil || env.Error.Code != cliErrConflict {
		t.Fatalf("expected conflict error, got %+v", env.Error)
	}
}
