package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/e2ee"
	"antigravity-mobile/internal/service"
)

func TestInstanceLockExclusiveReleaseAndNoChildInheritance(t *testing.T) {
	dirA := t.TempDir()
	dirB := t.TempDir()

	if held, exists := probeInstanceLockHeld(dirA); held || exists {
		t.Fatalf("expected non-existent lock before acquire, got held=%v exists=%v", held, exists)
	}

	lockA, err := acquireInstanceLock(dirA)
	if err != nil {
		t.Fatalf("acquireInstanceLock(dirA): %v", err)
	}
	defer func() { _ = lockA.Release() }()

	if held, exists := probeInstanceLockHeld(dirA); !held || !exists {
		t.Fatalf("expected lock to report held=true exists=true, got held=%v exists=%v", held, exists)
	}

	// Second acquisition in the same dataDir must fail immediately with ErrInstanceAlreadyRunning.
	if lockA2, err := acquireInstanceLock(dirA); !errors.Is(err, ErrInstanceAlreadyRunning) {
		if lockA2 != nil {
			_ = lockA2.Release()
		}
		t.Fatalf("second acquireInstanceLock(dirA) err = %v, want ErrInstanceAlreadyRunning", err)
	}

	// Separate dataDir must succeed independently.
	lockB, err := acquireInstanceLock(dirB)
	if err != nil {
		t.Fatalf("acquireInstanceLock(dirB): %v", err)
	}
	if err := lockB.Release(); err != nil {
		t.Fatalf("lockB.Release(): %v", err)
	}

	// Spawn a short-lived child process while lockA is held, then release lockA while the child
	// is still alive. Because the lock handle is non-inheritable (O_CLOEXEC / HANDLE_FLAG_INHERIT=0),
	// re-acquiring lockA must succeed immediately without waiting for the child to exit.
	var child *exec.Cmd
	if runtime.GOOS == "windows" {
		child = exec.Command("cmd.exe", "/C", "ping -n 3 127.0.0.1 >nul")
	} else {
		child = exec.Command("sh", "-c", "sleep 2")
	}
	if err := child.Start(); err != nil {
		t.Fatalf("start child process: %v", err)
	}
	defer func() {
		if child.Process != nil {
			_ = child.Process.Kill()
			_, _ = child.Process.Wait()
		}
	}()

	if err := lockA.Release(); err != nil {
		t.Fatalf("lockA.Release() while child running: %v", err)
	}

	if held, exists := probeInstanceLockHeld(dirA); held || !exists {
		t.Fatalf("expected released lock to report held=false exists=true, got held=%v exists=%v", held, exists)
	}

	lockA3, err := acquireInstanceLock(dirA)
	if err != nil {
		t.Fatalf("re-acquire lockA while child alive failed (lock handle leaked to child?): %v", err)
	}
	_ = lockA3.Release()
}

func TestRuntimeMetadataRoundTripValidationAndInterfaceOnlyBind(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 8, 8, 0, 0, 0, time.UTC)

	meta := buildGatewayRuntimeMetadata(dir, "gw_ipv6test", "run", "::1", 59123, &net.TCPAddr{IP: net.ParseIP("::1"), Port: 59123}, true, now)
	if meta.ControlHost != "[::1]" || meta.ControlURL != "http://[::1]:59123" || meta.GatewayID != "gw_ipv6test" {
		t.Fatalf("unexpected IPv6 control metadata: %+v", meta)
	}
	if err := writeRuntimeMetadata(dir, meta); err != nil {
		t.Fatalf("writeRuntimeMetadata: %v", err)
	}

	got, ok := readRuntimeMetadata(dir)
	if !ok || got == nil {
		t.Fatalf("readRuntimeMetadata failed")
	}
	if got.PID != os.Getpid() || got.ListenPort != 59123 || got.ControlHost != "[::1]" || got.GatewayID != "gw_ipv6test" {
		t.Fatalf("unexpected round-trip metadata: %+v", got)
	}

	// Hostname "localhost" bound to loopback TCPAddr must resolve to a valid loopback ControlHost.
	localhostMeta := buildGatewayRuntimeMetadata(dir, "gw_lh", "run", "localhost", 58900, &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 58900}, false, now)
	if localhostMeta.ControlHost != "127.0.0.1" || localhostMeta.ControlURL != "http://127.0.0.1:58900" {
		t.Fatalf("expected localhost bind to resolve to 127.0.0.1 control host, got %+v", localhostMeta)
	}

	// Interface-only non-loopback bind must NOT fabricate a fake 127.0.0.1 ControlHost.
	lanMeta := buildGatewayRuntimeMetadata(dir, "gw_lanonly", "run", "192.168.1.50", 58900, &net.TCPAddr{IP: net.ParseIP("192.168.1.50"), Port: 58900}, false, now)
	if lanMeta.ControlHost != "" || lanMeta.ControlURL != "" {
		t.Fatalf("expected empty ControlHost/ControlURL for interface-only bind, got %+v", lanMeta)
	}
	if err := writeRuntimeMetadata(dir, lanMeta); err != nil {
		t.Fatalf("writeRuntimeMetadata(lan): %v", err)
	}
	gotLan, ok := readRuntimeMetadata(dir)
	if !ok || gotLan == nil || gotLan.ControlHost != "" || gotLan.ListenHost != "192.168.1.50" {
		t.Fatalf("expected preserved interface-only metadata, got %+v (ok=%v)", gotLan, ok)
	}

	// Non-matching PID must NOT remove the file.
	removeRuntimeMetadataIfOwned(dir, os.Getpid()+99999)
	if _, err := os.Stat(filepath.Join(dir, runtimeMetadataFilename)); err != nil {
		t.Fatalf("expected runtime.json to remain for different PID: %v", err)
	}

	// Matching PID removes the file.
	removeRuntimeMetadataIfOwned(dir, os.Getpid())
	if _, err := os.Stat(filepath.Join(dir, runtimeMetadataFilename)); !os.IsNotExist(err) {
		t.Fatalf("expected runtime.json to be removed for matching PID, err=%v", err)
	}

	// Tampered non-loopback ControlHost must be rejected (SSRF guard).
	badJSON := `{"schema_version":1,"pid":123,"listen_port":58900,"control_host":"203.0.113.50"}`
	if err := os.WriteFile(filepath.Join(dir, runtimeMetadataFilename), []byte(badJSON), 0o600); err != nil {
		t.Fatalf("write bad metadata: %v", err)
	}
	if _, ok := readRuntimeMetadata(dir); ok {
		t.Fatalf("expected readRuntimeMetadata to reject non-loopback control_host")
	}
}

func TestStatusAutoDiscoversCustomPortFromRuntimeMetadata(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/version":
			_, _ = w.Write([]byte(`{"version":"1.3.4-test","app_name":"Multigravity","local_shutdown":true,"gateway_id":"gw-rt"}`))
		case "/healthz":
			_, _ = w.Write([]byte(`{"status":"ok","version":"1.3.4-test","e2ee":true}`))
		case "/gateway/status":
			_, _ = w.Write([]byte(`{"status":"connected","gateway_id":"gw-rt","gateway_name":"RuntimeHost"}`))
		case "/api/v1/auth/endpoints":
			_, _ = w.Write([]byte(`{"endpoints":[]}`))
		case "/api/v1/devices":
			_, _ = w.Write([]byte(`[]`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("parse server url: %v", err)
	}
	livePort, _ := strconv.Atoi(u.Port())

	dir := t.TempDir()
	meta := buildGatewayRuntimeMetadata(dir, "gw-rt", "run", "127.0.0.1", livePort, &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: livePort}, false, time.Now())
	if err := writeRuntimeMetadata(dir, meta); err != nil {
		t.Fatalf("writeRuntimeMetadata: %v", err)
	}

	var out, errBuf bytes.Buffer
	deps := statusDeps{
		stdout:           &out,
		stderr:           &errBuf,
		httpClient:       srv.Client(),
		resolveExecPath:  func() string { return "/usr/local/bin/mgy" },
		readAdminToken:   func() string { return "tok-123" },
		now:              time.Now,
		controlHost:      func() string { return "127.0.0.1" },
		defaultPortFunc:  func() int { return 58900 },
		detectTrustLAN:   func() bool { return false },
		getDataDir:       func() string { return dir },
		getActiveEnvPath: func() string { return filepath.Join(dir, ".env") },
		readRuntime:      readRuntimeMetadata,
		readGatewayID:    readLocalGatewayIDReadOnly,
		probeLockHeld:    probeInstanceLockHeld,
		isDefaultDir:     func(_ string) bool { return false },
	}

	code := executeStatusCmd([]string{"--no-service"}, globalCLIOptions{JSON: true}, deps)
	if code != 0 {
		t.Fatalf("executeStatusCmd exit = %d, out=%s", code, out.String())
	}
	var env struct {
		OK   bool          `json:"ok"`
		Data cliStatusData `json:"data"`
	}
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal status output: %v", err)
	}
	if !env.OK || env.Data.State != "online" || env.Data.Listen.Port != livePort || env.Data.GatewayID != "gw-rt" {
		t.Fatalf("expected auto-discovered online gateway on port %d, got %+v", livePort, env.Data)
	}

	// Empty custom --data-dir without runtime.json or active lock must report offline instead of
	// falling back to another profile running on the default port.
	emptyDir := t.TempDir()
	out.Reset()
	deps.getDataDir = func() string { return emptyDir }
	deps.defaultPortFunc = func() int { return livePort }
	code = executeStatusCmd([]string{"--no-service"}, globalCLIOptions{JSON: true}, deps)
	if code != 0 {
		t.Fatalf("empty profile status exit = %d, out=%s", code, out.String())
	}
	var emptyEnv struct {
		OK   bool          `json:"ok"`
		Data cliStatusData `json:"data"`
	}
	if err := json.Unmarshal(out.Bytes(), &emptyEnv); err != nil {
		t.Fatalf("unmarshal empty status output: %v", err)
	}
	if !emptyEnv.OK || emptyEnv.Data.State != "offline" {
		t.Fatalf("expected empty custom profile to report offline, got %+v", emptyEnv.Data)
	}
}

func TestAdminShutdownHandlerFourLayerSecurity(t *testing.T) {
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "super-secret-admin-token")

	var triggered atomic.Int32
	handler := newAdminShutdownHandler(func() {
		triggered.Add(1)
	})

	cases := []struct {
		name       string
		method     string
		remoteAddr string
		headers    map[string]string
		ctxFn      func(context.Context) context.Context
		wantStatus int
		wantTrig   int32
	}{
		{
			name:       "rejects GET method",
			method:     http.MethodGet,
			remoteAddr: "127.0.0.1:50000",
			headers:    map[string]string{"Authorization": "Bearer super-secret-admin-token"},
			wantStatus: http.StatusMethodNotAllowed,
		},
		{
			name:       "rejects non-loopback LAN IP even with valid admin_token",
			method:     http.MethodPost,
			remoteAddr: "192.168.1.50:50000",
			headers:    map[string]string{"Authorization": "Bearer super-secret-admin-token"},
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "rejects proxied loopback request (X-Forwarded-For)",
			method:     http.MethodPost,
			remoteAddr: "127.0.0.1:50000",
			headers: map[string]string{
				"Authorization":   "Bearer super-secret-admin-token",
				"X-Forwarded-For": "203.0.113.9",
			},
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "rejects relay transport context",
			method:     http.MethodPost,
			remoteAddr: "127.0.0.1:50000",
			headers:    map[string]string{"Authorization": "Bearer super-secret-admin-token"},
			ctxFn:      e2ee.WithRelayTransport,
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "rejects decrypted E2EE RPC context",
			method:     http.MethodPost,
			remoteAddr: "127.0.0.1:50000",
			headers:    map[string]string{"Authorization": "Bearer super-secret-admin-token"},
			ctxFn:      func(ctx context.Context) context.Context { return e2ee.WithE2EEDecrypted(ctx, "dev-1") },
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "rejects missing admin token",
			method:     http.MethodPost,
			remoteAddr: "127.0.0.1:50000",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "rejects wrong admin token",
			method:     http.MethodPost,
			remoteAddr: "127.0.0.1:50000",
			headers:    map[string]string{"Authorization": "Bearer wrong-token"},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "accepts genuine loopback non-proxied non-relay request with valid admin_token",
			method:     http.MethodPost,
			remoteAddr: "127.0.0.1:50000",
			headers:    map[string]string{"Authorization": "Bearer super-secret-admin-token"},
			wantStatus: http.StatusAccepted,
			wantTrig:   1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			triggered.Store(0)
			req := httptest.NewRequest(tc.method, adminShutdownEndpointPath, nil)
			req.RemoteAddr = tc.remoteAddr
			for k, v := range tc.headers {
				req.Header.Set(k, v)
			}
			if tc.ctxFn != nil {
				req = req.WithContext(tc.ctxFn(req.Context()))
			}
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)
			if rr.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d, body=%s", rr.Code, tc.wantStatus, rr.Body.String())
			}
			if tc.wantTrig > 0 {
				deadline := time.Now().Add(time.Second)
				for triggered.Load() < tc.wantTrig && time.Now().Before(deadline) {
					time.Sleep(5 * time.Millisecond)
				}
			}
			if got := triggered.Load(); got != tc.wantTrig {
				t.Fatalf("triggered = %d, want %d", got, tc.wantTrig)
			}
		})
	}
}

func TestExecuteStopCmdSafetyGuardsAndLifecycle(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real-time subprocess stop lifecycle test in short mode")
	}
	t.Run("stops online gateway via admin shutdown and waits for listener close", func(t *testing.T) {
		var stopped atomic.Bool
		var gotAuth string
		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if stopped.Load() {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/api/v1/version":
				_, _ = w.Write([]byte(`{"version":"1.3.4","app_name":"Multigravity","local_shutdown":true,"gateway_id":"gw_a"}`))
			case "/healthz":
				_, _ = w.Write([]byte(`{"status":"ok","version":"1.3.4"}`))
			case adminShutdownEndpointPath:
				gotAuth = r.Header.Get("Authorization")
				w.WriteHeader(http.StatusAccepted)
				_, _ = w.Write([]byte(`{"ok":true,"status":"stopping","pid":4242}`))
				stopped.Store(true)
				go srv.Close()
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer srv.Close()

		u, _ := url.Parse(srv.URL)
		livePort, _ := strconv.Atoi(u.Port())

		var out, errBuf bytes.Buffer
		serviceStopCalled := false
		code := executeStopCmd([]string{"--no-service"}, globalCLIOptions{JSON: true}, stopDeps{
			stdout:          &out,
			stderr:          &errBuf,
			httpClient:      srv.Client(),
			readAdminToken:  func() string { return "tok-stop-ok" },
			controlHost:     func() string { return "127.0.0.1" },
			defaultPortFunc: func() int { return livePort },
			getDataDir:      func() string { return t.TempDir() },
			readGatewayID:   func(_ string) string { return "gw_a" },
			stopOSService: func(_ context.Context, _ matchedServiceTarget) (bool, string, error) {
				serviceStopCalled = true
				return true, "windows-task-scheduler", nil
			},
			sleep: func(_ time.Duration) {},
		})
		if code != 0 {
			t.Fatalf("executeStopCmd exit=%d, out=%s", code, out.String())
		}
		if serviceStopCalled {
			t.Fatalf("expected --no-service to skip stopOSService")
		}
		if gotAuth != "Bearer tok-stop-ok" {
			t.Fatalf("Authorization header = %q, want Bearer tok-stop-ok", gotAuth)
		}
		var env struct {
			Command string      `json:"command"`
			OK      bool        `json:"ok"`
			Data    cliStopData `json:"data"`
		}
		if err := json.Unmarshal(out.Bytes(), &env); err != nil {
			t.Fatalf("unmarshal stop json: %v", err)
		}
		if env.Command != "stop" || !env.OK || !env.Data.Stopped || !env.Data.WasRunning || env.Data.PID != 4242 {
			t.Fatalf("unexpected stop result: %+v", env)
		}
	})

	t.Run("legacy gateway without local_shutdown capability returns conflict without sending admin_token", func(t *testing.T) {
		shutdownHit := false
		tokenSent := false
		legacySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "" {
				tokenSent = true
			}
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/api/v1/version":
				_, _ = w.Write([]byte(`{"version":"1.3.2","app_name":"Multigravity"}`))
			case "/healthz":
				_, _ = w.Write([]byte(`{"status":"ok","version":"1.3.2"}`))
			case adminShutdownEndpointPath:
				shutdownHit = true
				w.WriteHeader(http.StatusServiceUnavailable)
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer legacySrv.Close()

		u, _ := url.Parse(legacySrv.URL)
		port, _ := strconv.Atoi(u.Port())

		var out, errBuf bytes.Buffer
		code := executeStopCmd([]string{"--no-service"}, globalCLIOptions{JSON: true}, stopDeps{
			stdout:          &out,
			stderr:          &errBuf,
			httpClient:      legacySrv.Client(),
			readAdminToken:  func() string { return "secret-must-not-be-sent" },
			controlHost:     func() string { return "127.0.0.1" },
			defaultPortFunc: func() int { return port },
			getDataDir:      func() string { return t.TempDir() },
			sleep:           func(_ time.Duration) {},
		})
		if code == 0 {
			t.Fatalf("expected non-zero exit for legacy gateway, out=%s", out.String())
		}
		if shutdownHit || tokenSent {
			t.Fatalf("expected zero admin_token / shutdown POST to legacy gateway (shutdownHit=%v tokenSent=%v)", shutdownHit, tokenSent)
		}
		var env cliJSONEnvelope
		if err := json.Unmarshal(out.Bytes(), &env); err != nil {
			t.Fatalf("unmarshal legacy conflict: %v", err)
		}
		if env.Error == nil || env.Error.Code != cliErrConflict {
			t.Fatalf("expected conflict error, got %+v", env)
		}
	})

	t.Run("stopped custom profile A does not fall back to or shut down profile B on default port", func(t *testing.T) {
		profileBShutdownHit := false
		profileBSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/api/v1/version":
				_, _ = w.Write([]byte(`{"version":"1.3.4","app_name":"Multigravity","local_shutdown":true,"gateway_id":"gw_profile_b"}`))
			case "/healthz":
				_, _ = w.Write([]byte(`{"status":"ok","version":"1.3.4"}`))
			case adminShutdownEndpointPath:
				profileBShutdownHit = true
				w.WriteHeader(http.StatusAccepted)
			}
		}))
		defer profileBSrv.Close()

		u, _ := url.Parse(profileBSrv.URL)
		portB, _ := strconv.Atoi(u.Port())

		dirA := t.TempDir()
		var out, errBuf bytes.Buffer
		code := executeStopCmd([]string{"--no-service"}, globalCLIOptions{JSON: true}, stopDeps{
			stdout:          &out,
			stderr:          &errBuf,
			httpClient:      profileBSrv.Client(),
			readAdminToken:  func() string { return "shared-env-token" },
			controlHost:     func() string { return "127.0.0.1" },
			defaultPortFunc: func() int { return portB },
			getDataDir:      func() string { return dirA },
			readRuntime:     readRuntimeMetadata,
			readGatewayID:   func(_ string) string { return "gw_profile_a" },
			probeLockHeld:   probeInstanceLockHeld,
			isDefaultDir:    func(_ string) bool { return false },
			sleep:           func(_ time.Duration) {},
		})
		if code != 0 {
			t.Fatalf("expected idempotent already_stopped for stopped profile A, exit=%d out=%s", code, out.String())
		}
		if profileBShutdownHit {
			t.Fatalf("profile B was wrongly shut down by profile A stop invocation")
		}
		var env struct {
			OK   bool        `json:"ok"`
			Data cliStopData `json:"data"`
		}
		if err := json.Unmarshal(out.Bytes(), &env); err != nil {
			t.Fatalf("unmarshal profile A stop: %v", err)
		}
		if !env.OK || !env.Data.AlreadyStopped || env.Data.WasRunning {
			t.Fatalf("expected already_stopped=true for profile A, got %+v", env.Data)
		}
	})

	t.Run("HTTP 503 after shutdown does not falsely mark gateway stopped before timeout", func(t *testing.T) {
		var shuttingDown atomic.Bool
		stubbornSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/api/v1/version":
				_, _ = w.Write([]byte(`{"version":"1.3.4","app_name":"Multigravity","local_shutdown":true,"gateway_id":"gw_stubborn"}`))
			case "/healthz":
				if shuttingDown.Load() {
					w.WriteHeader(http.StatusServiceUnavailable)
					_, _ = w.Write([]byte(`{"status":"shutting_down"}`))
					return
				}
				_, _ = w.Write([]byte(`{"status":"ok","version":"1.3.4"}`))
			case adminShutdownEndpointPath:
				shuttingDown.Store(true)
				w.WriteHeader(http.StatusAccepted)
				_, _ = w.Write([]byte(`{"ok":true,"status":"stopping","pid":9090}`))
			}
		}))
		defer stubbornSrv.Close()

		u, _ := url.Parse(stubbornSrv.URL)
		port, _ := strconv.Atoi(u.Port())

		var out, errBuf bytes.Buffer
		code := executeStopCmd([]string{"--no-service", "--timeout", "1"}, globalCLIOptions{JSON: true}, stopDeps{
			stdout:          &out,
			stderr:          &errBuf,
			httpClient:      stubbornSrv.Client(),
			readAdminToken:  func() string { return "tok" },
			controlHost:     func() string { return "127.0.0.1" },
			defaultPortFunc: func() int { return port },
			getDataDir:      func() string { return t.TempDir() },
			readGatewayID:   func(_ string) string { return "gw_stubborn" },
			sleep:           func(d time.Duration) { time.Sleep(d) },
		})
		if code == 0 {
			t.Fatalf("expected timeout error when listener remains alive returning 503, got out=%s", out.String())
		}
		var env cliJSONEnvelope
		if err := json.Unmarshal(out.Bytes(), &env); err != nil {
			t.Fatalf("unmarshal timeout json: %v", err)
		}
		if env.Error == nil || env.Error.Code != cliErrTimeout {
			t.Fatalf("expected timeout error, got %+v", env)
		}
	})

	t.Run("interface-only non-loopback bind tries matched service first, conflicts when unmanaged", func(t *testing.T) {
		dir := t.TempDir()
		lock, err := acquireInstanceLock(dir)
		if err != nil {
			t.Fatalf("acquireInstanceLock: %v", err)
		}
		defer func() { _ = lock.Release() }()
		lanMeta := buildGatewayRuntimeMetadata(dir, "gw_lan", "run", "192.168.1.50", 58900, &net.TCPAddr{IP: net.ParseIP("192.168.1.50"), Port: 58900}, false, time.Now())
		if err := writeRuntimeMetadata(dir, lanMeta); err != nil {
			t.Fatalf("writeRuntimeMetadata: %v", err)
		}

		// Case A: --no-service -> conflict (cannot reach LAN-only listener).
		var out, errBuf bytes.Buffer
		code := executeStopCmd([]string{"--no-service"}, globalCLIOptions{JSON: true}, stopDeps{
			stdout:          &out,
			stderr:          &errBuf,
			httpClient:      newLocalStatusHTTPClient(300 * time.Millisecond),
			readAdminToken:  func() string { return "tok" },
			controlHost:     func() string { return "127.0.0.1" },
			defaultPortFunc: func() int { return 58900 },
			getDataDir:      func() string { return dir },
			readRuntime:     readRuntimeMetadata,
			readGatewayID:   readLocalGatewayIDReadOnly,
			probeLockHeld:   probeInstanceLockHeld,
			sleep:           func(_ time.Duration) {},
		})
		if code == 0 {
			t.Fatalf("expected conflict for unmanaged interface-only gateway, out=%s", out.String())
		}
		var env cliJSONEnvelope
		if err := json.Unmarshal(out.Bytes(), &env); err != nil {
			t.Fatalf("unmarshal conflict json: %v", err)
		}
		if env.Error == nil || env.Error.Code != cliErrConflict {
			t.Fatalf("expected conflict error, got %+v", env)
		}

		// Case B: managed by matched OS service -> service stop releases lock and succeeds.
		out.Reset()
		code = executeStopCmd(nil, globalCLIOptions{JSON: true}, stopDeps{
			stdout:          &out,
			stderr:          &errBuf,
			httpClient:      newLocalStatusHTTPClient(300 * time.Millisecond),
			readAdminToken:  func() string { return "tok" },
			controlHost:     func() string { return "127.0.0.1" },
			defaultPortFunc: func() int { return 58900 },
			getDataDir:      func() string { return dir },
			readRuntime:     readRuntimeMetadata,
			readGatewayID:   readLocalGatewayIDReadOnly,
			probeLockHeld:   probeInstanceLockHeld,
			stopOSService: func(_ context.Context, _ matchedServiceTarget) (bool, string, error) {
				_ = lock.Release()
				return true, "linux-systemd", nil
			},
			sleep: func(_ time.Duration) {},
		})
		if code != 0 {
			t.Fatalf("expected matched OS service to stop LAN-only gateway, exit=%d out=%s", code, out.String())
		}
	})

	t.Run("OS service stop failure surfaces error instead of reporting already_stopped", func(t *testing.T) {
		closedSrv := httptest.NewServer(http.NewServeMux())
		u, _ := url.Parse(closedSrv.URL)
		deadPort, _ := strconv.Atoi(u.Port())
		closedSrv.Close()

		var out, errBuf bytes.Buffer
		code := executeStopCmd(nil, globalCLIOptions{JSON: true}, stopDeps{
			stdout:          &out,
			stderr:          &errBuf,
			httpClient:      newLocalStatusHTTPClient(300 * time.Millisecond),
			readAdminToken:  func() string { return "tok" },
			controlHost:     func() string { return "127.0.0.1" },
			defaultPortFunc: func() int { return deadPort },
			getDataDir:      func() string { return t.TempDir() },
			stopOSService: func(_ context.Context, _ matchedServiceTarget) (bool, string, error) {
				return false, "linux-systemd", errors.New("systemctl stop failed")
			},
			sleep: func(_ time.Duration) {},
		})
		if code == 0 {
			t.Fatalf("expected non-zero exit when OS service stop fails, out=%s", out.String())
		}
		var env cliJSONEnvelope
		if err := json.Unmarshal(out.Bytes(), &env); err != nil {
			t.Fatalf("unmarshal service stop error: %v", err)
		}
		if env.Error == nil || env.Error.Code != cliErrInternalError {
			t.Fatalf("expected internal_error on service stop failure, got %+v", env)
		}
	})

	t.Run("serviceOwnsTarget matches PID, manifest WorkingDirectory, explicit port guard, and Windows Task XML", func(t *testing.T) {
		unitDir := t.TempDir()
		customDataDir := filepath.Join(unitDir, "custom-profile")
		unitPath := filepath.Join(unitDir, "mgy.service")
		unitBody := "[Service]\nWorkingDirectory=" + customDataDir + "\nExecStart=/usr/local/bin/mgy run\n"
		if err := os.WriteFile(unitPath, []byte(unitBody), 0o600); err != nil {
			t.Fatalf("write unit file: %v", err)
		}
		st := service.Status{
			Backend:    "linux-systemd",
			Installed:  true,
			Running:    true,
			PID:        5555,
			ConfigPath: unitPath,
		}
		ctx := context.Background()
		if !serviceOwnsTarget(ctx, st, "linux-systemd", matchedServiceTarget{DataDir: customDataDir}) {
			t.Fatalf("expected serviceOwnsTarget to match configured WorkingDirectory")
		}
		if serviceOwnsTarget(ctx, st, "linux-systemd", matchedServiceTarget{DataDir: filepath.Join(unitDir, "other-profile")}) {
			t.Fatalf("expected serviceOwnsTarget to reject unrelated dataDir")
		}
		if !serviceOwnsTarget(ctx, st, "linux-systemd", matchedServiceTarget{DataDir: filepath.Join(unitDir, "other-profile"), PID: 5555}) {
			t.Fatalf("expected serviceOwnsTarget to match exact running PID")
		}
		// Explicit --port pointing to an unused port must NOT stop a live service on another port.
		if serviceOwnsTarget(ctx, st, "linux-systemd", matchedServiceTarget{DataDir: customDataDir, PortExplicit: true, MatchedGateway: false}) {
			t.Fatalf("expected explicit unmatched --port to refuse stopping service")
		}
		// Explicit --port pointing to a different port than runtime.json's live port must NOT stop the service.
		if serviceOwnsTarget(ctx, st, "linux-systemd", matchedServiceTarget{DataDir: customDataDir, Port: 59123, RuntimePort: 58900, PortExplicit: true, MatchedGateway: true}) {
			t.Fatalf("expected explicit --port mismatching live RuntimePort to refuse stopping service")
		}
		if !serviceOwnsTarget(ctx, st, "linux-systemd", matchedServiceTarget{DataDir: customDataDir, Port: 58900, RuntimePort: 58900, PortExplicit: true, MatchedGateway: true}) {
			t.Fatalf("expected explicit --port matching live RuntimePort to allow stopping service")
		}
		// Unreadable manifest must fail closed instead of matching synthetic st.LogPath.
		missingManifestSt := service.Status{
			Backend:    "linux-systemd",
			Installed:  true,
			Running:    true,
			ConfigPath: filepath.Join(unitDir, "missing.service"),
			LogPath:    filepath.Join(customDataDir, "logs", "service.log"),
		}
		if serviceOwnsTarget(ctx, missingManifestSt, "linux-systemd", matchedServiceTarget{DataDir: customDataDir}) {
			t.Fatalf("expected unreadable manifest to fail closed instead of matching synthetic LogPath")
		}
		// Windows Task Scheduler XML parsing extracts explicit --data-dir and WorkingDirectory cleanly,
		// including real UTF-16LE with BOM + encoding="UTF-16" output produced by schtasks /query /xml.
		winXML := []byte(`<Task><Actions><Exec><Command>mgy.exe</Command><Arguments>run -qr=false --data-dir "E:\Custom Data\mgy"</Arguments><WorkingDirectory>C:\Users\alice\.multigravity</WorkingDirectory></Exec></Actions></Task>`)
		gotDir, ok := parseWindowsTaskXMLDataDir(winXML)
		if !ok || !sameFilePath(gotDir, `E:\Custom Data\mgy`) {
			t.Fatalf("parseWindowsTaskXMLDataDir = (%q, %v), want E:\\Custom Data\\mgy", gotDir, ok)
		}

		renderedExplicit, err := service.RenderWindowsTaskXML(service.InstallConfig{
			BinaryPath:      `C:\Users\alice\.local\bin\mgy.exe`,
			DataDir:         `E:\Custom Data\mgy`,
			ExplicitDataDir: true,
		}, service.WindowsTaskSpec{UserID: `DESKTOP\Alice`, LogonOnly: true})
		if err != nil {
			t.Fatalf("RenderWindowsTaskXML(explicit): %v", err)
		}
		utf16Explicit := service.EncodeUTF16LEWithBOM(renderedExplicit)
		if got, ok := parseWindowsTaskXMLDataDir(utf16Explicit); !ok || !sameFilePath(got, `E:\Custom Data\mgy`) {
			t.Fatalf("parseWindowsTaskXMLDataDir(UTF-16LE explicit) = (%q, %v), want E:\\Custom Data\\mgy", got, ok)
		}

		renderedDefault, err := service.RenderWindowsTaskXML(service.InstallConfig{
			BinaryPath: `C:\Users\alice\.local\bin\mgy.exe`,
			DataDir:    `C:\Users\alice\.multigravity`,
		}, service.WindowsTaskSpec{UserID: `DESKTOP\Alice`, LogonOnly: false})
		if err != nil {
			t.Fatalf("RenderWindowsTaskXML(default): %v", err)
		}
		utf16Default := service.EncodeUTF16LEWithBOM(renderedDefault)
		if got, ok := parseWindowsTaskXMLDataDir(utf16Default); !ok || !sameFilePath(got, `C:\Users\alice\.multigravity`) {
			t.Fatalf("parseWindowsTaskXMLDataDir(UTF-16LE default) = (%q, %v), want C:\\Users\\alice\\.multigravity", got, ok)
		}
	})

	t.Run("stale runtime.json with released gateway.lock is ignored by stop and status even if old port is reused", func(t *testing.T) {
		foreign := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"app_name":"UnrelatedApp"}`))
		}))
		defer foreign.Close()

		u, _ := url.Parse(foreign.URL)
		reusedPort, _ := strconv.Atoi(u.Port())

		dir := t.TempDir()
		// Simulate a crashed/hard-killed instance: gateway.lock exists on disk (acquired then released),
		// while runtime.json remains behind pointing to a port later reused by an unrelated service.
		lock, err := acquireInstanceLock(dir)
		if err != nil {
			t.Fatalf("acquireInstanceLock: %v", err)
		}
		if err := lock.Release(); err != nil {
			t.Fatalf("lock.Release: %v", err)
		}
		staleMeta := buildGatewayRuntimeMetadata(dir, "gw_dead", "run", "127.0.0.1", reusedPort, &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: reusedPort}, false, time.Now())
		if err := writeRuntimeMetadata(dir, staleMeta); err != nil {
			t.Fatalf("writeRuntimeMetadata: %v", err)
		}

		// mgy stop must treat this custom profile as already_stopped (NOT conflict).
		var stopOut, stopErr bytes.Buffer
		stopCode := executeStopCmd([]string{"--no-service"}, globalCLIOptions{JSON: true}, stopDeps{
			stdout:          &stopOut,
			stderr:          &stopErr,
			httpClient:      foreign.Client(),
			readAdminToken:  func() string { return "tok" },
			controlHost:     func() string { return "127.0.0.1" },
			defaultPortFunc: func() int { return 58900 },
			getDataDir:      func() string { return dir },
			readRuntime:     readRuntimeMetadata,
			readGatewayID:   readLocalGatewayIDReadOnly,
			probeLockHeld:   probeInstanceLockHeld,
			isDefaultDir:    func(_ string) bool { return false },
			sleep:           func(_ time.Duration) {},
		})
		if stopCode != 0 {
			t.Fatalf("expected idempotent already_stopped for stale runtime.json, exit=%d out=%s", stopCode, stopOut.String())
		}
		var stopEnv struct {
			OK   bool        `json:"ok"`
			Data cliStopData `json:"data"`
		}
		if err := json.Unmarshal(stopOut.Bytes(), &stopEnv); err != nil {
			t.Fatalf("unmarshal stop json: %v", err)
		}
		if !stopEnv.OK || !stopEnv.Data.AlreadyStopped || stopEnv.Data.WasRunning {
			t.Fatalf("expected already_stopped=true, got %+v", stopEnv.Data)
		}

		// mgy status must report offline with zero spurious port_not_multigravity warning.
		var statusOut, statusErr bytes.Buffer
		statusCode := executeStatusCmd([]string{"--no-service"}, globalCLIOptions{JSON: true}, statusDeps{
			stdout:           &statusOut,
			stderr:           &statusErr,
			httpClient:       foreign.Client(),
			resolveExecPath:  func() string { return "/usr/local/bin/mgy" },
			readAdminToken:   func() string { return "tok" },
			now:              time.Now,
			controlHost:      func() string { return "127.0.0.1" },
			defaultPortFunc:  func() int { return 58900 },
			detectTrustLAN:   func() bool { return false },
			getDataDir:       func() string { return dir },
			getActiveEnvPath: func() string { return filepath.Join(dir, ".env") },
			readRuntime:      readRuntimeMetadata,
			readGatewayID:    readLocalGatewayIDReadOnly,
			probeLockHeld:    probeInstanceLockHeld,
			isDefaultDir:     func(_ string) bool { return false },
		})
		if statusCode != 0 {
			t.Fatalf("status exit=%d out=%s", statusCode, statusOut.String())
		}
		var statusEnv struct {
			OK   bool          `json:"ok"`
			Data cliStatusData `json:"data"`
		}
		if err := json.Unmarshal(statusOut.Bytes(), &statusEnv); err != nil {
			t.Fatalf("unmarshal status json: %v", err)
		}
		if !statusEnv.OK || statusEnv.Data.State != "offline" {
			t.Fatalf("expected offline status, got %+v", statusEnv.Data)
		}
		for _, w := range statusEnv.Data.Warnings {
			if w == "port_not_multigravity" {
				t.Fatalf("unexpected port_not_multigravity warning from stale runtime.json: %v", statusEnv.Data.Warnings)
			}
		}
	})

	t.Run("stopOSService respects timeout deadline and avoids spurious network_error on boundary", func(t *testing.T) {
		// Case 1: stopOSService returns context.DeadlineExceeded -> error.code must be timeout.
		closedSrv := httptest.NewServer(http.NewServeMux())
		uDead, _ := url.Parse(closedSrv.URL)
		deadPort, _ := strconv.Atoi(uDead.Port())
		closedSrv.Close()

		var sawDeadline bool
		var out, errBuf bytes.Buffer
		code := executeStopCmd([]string{"--timeout", "1"}, globalCLIOptions{JSON: true}, stopDeps{
			stdout:          &out,
			stderr:          &errBuf,
			httpClient:      newLocalStatusHTTPClient(300 * time.Millisecond),
			readAdminToken:  func() string { return "tok" },
			controlHost:     func() string { return "127.0.0.1" },
			defaultPortFunc: func() int { return deadPort },
			getDataDir:      func() string { return t.TempDir() },
			stopOSService: func(ctx context.Context, _ matchedServiceTarget) (bool, string, error) {
				_, sawDeadline = ctx.Deadline()
				return false, "linux-systemd", context.DeadlineExceeded
			},
			sleep: func(_ time.Duration) {},
		})
		if !sawDeadline {
			t.Fatalf("expected stopOSService context to carry --timeout deadline")
		}
		if code == 0 {
			t.Fatalf("expected non-zero exit on stopOSService deadline exceeded, out=%s", out.String())
		}
		var env cliJSONEnvelope
		if err := json.Unmarshal(out.Bytes(), &env); err != nil {
			t.Fatalf("unmarshal timeout json: %v", err)
		}
		if env.Error == nil || env.Error.Code != cliErrTimeout {
			t.Fatalf("expected timeout error code, got %+v", env)
		}

		// Case 2: stopOSService finishes right after --timeout expires, but the listener is ALREADY closed -> must succeed.
		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/api/v1/version":
				_, _ = w.Write([]byte(`{"version":"1.3.4","app_name":"Multigravity","local_shutdown":true,"gateway_id":"gw_svc_slow"}`))
			case "/healthz":
				_, _ = w.Write([]byte(`{"status":"ok","version":"1.3.4"}`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer srv.Close()

		uLive, _ := url.Parse(srv.URL)
		livePort, _ := strconv.Atoi(uLive.Port())

		out.Reset()
		code = executeStopCmd([]string{"--timeout", "1"}, globalCLIOptions{JSON: true}, stopDeps{
			stdout:          &out,
			stderr:          &errBuf,
			httpClient:      srv.Client(),
			readAdminToken:  func() string { return "tok" },
			controlHost:     func() string { return "127.0.0.1" },
			defaultPortFunc: func() int { return livePort },
			getDataDir:      func() string { return t.TempDir() },
			readGatewayID:   func(_ string) string { return "gw_svc_slow" },
			stopOSService: func(_ context.Context, _ matchedServiceTarget) (bool, string, error) {
				srv.Close()
				time.Sleep(1050 * time.Millisecond)
				return true, "macos-launchd", nil
			},
			sleep: func(_ time.Duration) {},
		})
		if code != 0 {
			t.Fatalf("expected success when service stop closed listener right at deadline, exit=%d out=%s", code, out.String())
		}
		var okEnv struct {
			OK   bool        `json:"ok"`
			Data cliStopData `json:"data"`
		}
		if err := json.Unmarshal(out.Bytes(), &okEnv); err != nil {
			t.Fatalf("unmarshal success json: %v", err)
		}
		if !okEnv.OK || !okEnv.Data.Stopped || !okEnv.Data.ServiceStopped {
			t.Fatalf("expected stopped=true and service_stopped=true, got %+v", okEnv.Data)
		}
	})

	t.Run("non-Multigravity process on port returns conflict without sending admin_token", func(t *testing.T) {
		tokenLeaked := false
		foreign := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "" {
				tokenLeaked = true
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"app_name":"OtherService"}`))
		}))
		defer foreign.Close()

		u, _ := url.Parse(foreign.URL)
		port, _ := strconv.Atoi(u.Port())

		var out, errBuf bytes.Buffer
		code := executeStopCmd([]string{"--no-service"}, globalCLIOptions{JSON: true}, stopDeps{
			stdout:          &out,
			stderr:          &errBuf,
			httpClient:      foreign.Client(),
			readAdminToken:  func() string { return "secret-must-not-leak" },
			controlHost:     func() string { return "127.0.0.1" },
			defaultPortFunc: func() int { return port },
			getDataDir:      func() string { return t.TempDir() },
			sleep:           func(_ time.Duration) {},
		})
		if code == 0 {
			t.Fatalf("expected non-zero exit for non-Multigravity port, out=%s", out.String())
		}
		if tokenLeaked {
			t.Fatalf("admin_token was leaked to non-Multigravity listener")
		}
		var env cliJSONEnvelope
		if err := json.Unmarshal(out.Bytes(), &env); err != nil {
			t.Fatalf("unmarshal conflict json: %v", err)
		}
		if env.OK || env.Error == nil || env.Error.Code != cliErrConflict {
			t.Fatalf("expected conflict error, got %+v", env)
		}
	})
}

type fakeServiceManager struct {
	backend     string
	name        string
	removed     bool
	uninstallEr error
}

func (f *fakeServiceManager) BackendName() string  { return f.backend }
func (f *fakeServiceManager) ServiceName() string  { return f.name }
func (f *fakeServiceManager) ConfigPath() string   { return "" }
func (f *fakeServiceManager) LogPath() string      { return "" }
func (f *fakeServiceManager) Install(context.Context, service.InstallConfig) (service.InstallResult, error) {
	return service.InstallResult{}, nil
}
func (f *fakeServiceManager) Uninstall(context.Context) (bool, error) {
	return f.removed, f.uninstallEr
}
func (f *fakeServiceManager) Start(context.Context) error  { return nil }
func (f *fakeServiceManager) Stop(context.Context) error   { return nil }
func (f *fakeServiceManager) Restart(context.Context) error { return nil }
func (f *fakeServiceManager) Status(context.Context) (service.Status, error) {
	return service.Status{}, nil
}

func TestExecuteServiceUninstallJSON(t *testing.T) {
	t.Run("supportsJSONCommand routing", func(t *testing.T) {
		if !supportsJSONCommand([]string{"stop"}) ||
			!supportsJSONCommand([]string{"service", "uninstall"}) ||
			!supportsJSONCommand([]string{"daemon", "remove"}) ||
			!supportsJSONCommand([]string{"service", "disable"}) {
			t.Fatalf("expected stop and service uninstall aliases to support --json")
		}
		if supportsJSONCommand([]string{"service", "install"}) || supportsJSONCommand([]string{"service"}) {
			t.Fatalf("expected non-uninstall service subcommands to stay unsupported in PR 2/3")
		}
	})

	t.Run("removed=true succeeds with normalized backend", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		code := executeServiceUninstall(nil, globalCLIOptions{JSON: true}, serviceUninstallDeps{
			stdout: &out,
			stderr: &errBuf,
			newManager: func() (service.Manager, error) {
				return &fakeServiceManager{
					backend: service.WindowsBackendTaskScheduler,
					name:    service.DefaultWindowsTaskName,
					removed: true,
				}, nil
			},
		})
		if code != 0 {
			t.Fatalf("exit=%d, out=%s", code, out.String())
		}
		var env struct {
			Command string                  `json:"command"`
			OK      bool                    `json:"ok"`
			Data    cliServiceUninstallData `json:"data"`
		}
		if err := json.Unmarshal(out.Bytes(), &env); err != nil {
			t.Fatalf("unmarshal json: %v", err)
		}
		if env.Command != "service uninstall" || !env.OK || !env.Data.Removed || !env.Data.WasInstalled || env.Data.Backend != "windows-task-scheduler" {
			t.Fatalf("unexpected service uninstall response: %+v", env)
		}
	})

	t.Run("elevation_required maps to stable error.code", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		code := executeServiceUninstall(nil, globalCLIOptions{JSON: true}, serviceUninstallDeps{
			stdout: &out,
			stderr: &errBuf,
			newManager: func() (service.Manager, error) {
				return &fakeServiceManager{
					backend:     service.WindowsBackendTaskScheduler,
					name:        service.DefaultWindowsTaskName,
					uninstallEr: service.ErrElevationRequired,
				}, nil
			},
		})
		if code == 0 {
			t.Fatalf("expected non-zero exit on elevation_required")
		}
		var env cliJSONEnvelope
		if err := json.Unmarshal(out.Bytes(), &env); err != nil {
			t.Fatalf("unmarshal error json: %v", err)
		}
		if env.OK || env.Error == nil || env.Error.Code != cliErrElevationRequired {
			t.Fatalf("expected elevation_required, got %+v", env)
		}
	})
}
