package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/service"
	"antigravity-mobile/internal/testutil"
)

func TestExtractGlobalCLIFlags(t *testing.T) {
	t.Run("extracts json, data-dir, and lang anywhere including trailing args", func(t *testing.T) {
		rem, opts, err := extractGlobalCLIFlags([]string{
			"clear", "dev-123", "--json", "--data-dir", "/tmp/mgy-custom", "--lang=en",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !opts.JSON {
			t.Fatalf("expected JSON=true")
		}
		if opts.DataDir != "/tmp/mgy-custom" {
			t.Fatalf("DataDir = %q, want /tmp/mgy-custom", opts.DataDir)
		}
		if opts.Lang != "en" {
			t.Fatalf("Lang = %q, want en", opts.Lang)
		}
		if strings.Join(rem, " ") != "clear dev-123" {
			t.Fatalf("remaining = %v, want [clear dev-123]", rem)
		}
	})

	t.Run("stops extracting after -- separator", func(t *testing.T) {
		rem, opts, err := extractGlobalCLIFlags([]string{"status", "--", "--json", "--data-dir=/x"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if opts.JSON || opts.DataDir != "" {
			t.Fatalf("flags after -- must not be extracted: %+v", opts)
		}
		if len(rem) != 4 || rem[1] != "--" || rem[2] != "--json" {
			t.Fatalf("unexpected remaining args: %v", rem)
		}
	})

	t.Run("rejects missing data-dir value", func(t *testing.T) {
		_, opts, err := extractGlobalCLIFlags([]string{"status", "--data-dir", "--json"})
		if err == nil {
			t.Fatalf("expected error for missing --data-dir value")
		}
		if !opts.JSON {
			t.Fatalf("expected trailing --json to still be recognized so errors emit JSON")
		}
	})

	t.Run("rejects empty data-dir= value", func(t *testing.T) {
		_, _, err := extractGlobalCLIFlags([]string{"--data-dir=", "status"})
		if err == nil {
			t.Fatalf("expected error for empty --data-dir=")
		}
	})

	t.Run("rejects invalid bool for --json=", func(t *testing.T) {
		_, opts, err := extractGlobalCLIFlags([]string{"status", "--json=maybe"})
		if err == nil {
			t.Fatalf("expected error for invalid --json=maybe")
		}
		if !opts.JSON {
			t.Fatalf("expected JSON=true on invalid --json=<val> so caller gets JSON error")
		}
	})

	t.Run("rejects missing lang value without swallowing trailing --json", func(t *testing.T) {
		_, opts, err := extractGlobalCLIFlags([]string{"status", "--lang", "--json"})
		if err == nil {
			t.Fatalf("expected error for missing --lang value")
		}
		if !opts.JSON {
			t.Fatalf("expected trailing --json to remain recognized when --lang is missing its value")
		}
		if opts.Lang != "" {
			t.Fatalf("expected empty Lang, got %q", opts.Lang)
		}
	})

	t.Run("extracts --lang for mgy cockpit and mgy cockpit status", func(t *testing.T) {
		rem, opts, err := extractGlobalCLIFlags([]string{"cockpit", "--lang", "en"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if opts.Lang != "en" || strings.Join(rem, " ") != "cockpit" {
			t.Fatalf("got rem=%v opts.Lang=%q, want [cockpit] en", rem, opts.Lang)
		}

		rem2, opts2, err := extractGlobalCLIFlags([]string{"cockpit", "status", "--lang=en"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if opts2.Lang != "en" || strings.Join(rem2, " ") != "cockpit status" {
			t.Fatalf("got rem=%v opts.Lang=%q, want [cockpit status] en", rem2, opts2.Lang)
		}

		rem3, opts3, err := extractGlobalCLIFlags([]string{"cf", "status", "--lang", "en"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if opts3.Lang != "en" || strings.Join(rem3, " ") != "cf status" {
			t.Fatalf("got rem=%v opts.Lang=%q, want [cf status] en", rem3, opts3.Lang)
		}
	})
}

func TestGlobalDataDirOverrideTakesEffectBeforeLoadDotEnv(t *testing.T) {
	customDir := t.TempDir()
	envPath := filepath.Join(customDir, ".env")
	if err := os.WriteFile(envPath, []byte("MULTIGRAVITY_PORT=59123\nMULTIGRAVITY_TRUST_LAN=1\n"), 0600); err != nil {
		t.Fatalf("write .env: %v", err)
	}

	t.Setenv("MULTIGRAVITY_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_ENV", "")
	t.Setenv("MULTIGRAVITY_PORT", "")
	t.Setenv("MULTIGRAVITY_TRUST_LAN", "")
	testutil.TempHome(t)

	resolved, err := applyGlobalDataDirOverride(customDir)
	if err != nil {
		t.Fatalf("applyGlobalDataDirOverride failed: %v", err)
	}
	if resolved != absCleanPath(customDir) {
		t.Fatalf("resolved = %q, want %q", resolved, absCleanPath(customDir))
	}

	config.LoadDotEnv()

	if got := defaultPort(); got != 59123 {
		t.Fatalf("defaultPort() = %d, want 59123 from custom --data-dir .env", got)
	}
	if !config.GetTrustLAN() {
		t.Fatalf("expected MULTIGRAVITY_TRUST_LAN=1 loaded from custom --data-dir .env")
	}
}

func TestExecuteVersionCmd_JSONAndInstallSources(t *testing.T) {
	cases := []struct {
		name       string
		execPath   string
		wantSource string
	}{
		{
			name:       "standalone",
			execPath:   `C:\Users\alice\.local\bin\mgy.exe`,
			wantSource: "standalone",
		},
		{
			name:       "winget",
			execPath:   `C:\Users\alice\AppData\Local\Microsoft\WinGet\Packages\GHSaiMo.Multigravity_Microsoft.Winget.Source_8wekyb3d8bbwe\mgy.exe`,
			wantSource: "winget",
		},
		{
			name:       "homebrew",
			execPath:   `/opt/homebrew/Cellar/mgy/1.3.4/bin/mgy`,
			wantSource: "homebrew",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out, errBuf bytes.Buffer
			deps := statusDeps{
				stdout:          &out,
				stderr:          &errBuf,
				resolveExecPath: func() string { return tc.execPath },
			}
			code := executeVersionCmd(nil, globalCLIOptions{JSON: true}, deps)
			if code != 0 {
				t.Fatalf("exit code = %d, want 0; out=%s", code, out.String())
			}
			if errBuf.Len() != 0 {
				t.Fatalf("expected empty stderr, got %q", errBuf.String())
			}
			line := out.String()
			if strings.Count(line, "\n") != 1 {
				t.Fatalf("expected single-line JSON output, got %q", line)
			}
			var env struct {
				SchemaVersion int            `json:"schema_version"`
				Command       string         `json:"command"`
				OK            bool           `json:"ok"`
				Data          cliVersionData `json:"data"`
			}
			if err := json.Unmarshal([]byte(line), &env); err != nil {
				t.Fatalf("invalid json: %v (%s)", err, line)
			}
			if env.SchemaVersion != 1 || env.Command != "version" || !env.OK {
				t.Fatalf("unexpected envelope: %+v", env)
			}
			if env.Data.InstallSource != tc.wantSource {
				t.Fatalf("install_source = %q, want %q", env.Data.InstallSource, tc.wantSource)
			}
			if len(env.Data.Capabilities) == 0 {
				t.Fatalf("expected non-empty capabilities slice")
			}
		})
	}

	t.Run("unexpected args in json mode emit invalid_args on stdout", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		code := executeVersionCmd([]string{"extra"}, globalCLIOptions{JSON: true}, statusDeps{
			stdout: &out,
			stderr: &errBuf,
		})
		if code == 0 {
			t.Fatalf("expected non-zero exit code")
		}
		if errBuf.Len() != 0 {
			t.Fatalf("expected empty stderr in --json mode, got %q", errBuf.String())
		}
		var env cliJSONEnvelope
		if err := json.Unmarshal(out.Bytes(), &env); err != nil {
			t.Fatalf("invalid error json: %v (%s)", err, out.String())
		}
		if env.OK || env.Error == nil || env.Error.Code != cliErrInvalidArgs {
			t.Fatalf("unexpected error envelope: %+v", env)
		}
	})
}

func TestExecuteStatusCmd_JSONOnlineOfflineAndRedaction(t *testing.T) {
	const (
		secretAdminToken = "adm_super_secret_token_do_not_leak"
		secretCSRFToken  = "csrf_secret_should_never_appear"
		secretDeviceTok  = "dev_secret_bearer_token"
	)

	var seenAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/version":
			_, _ = w.Write([]byte(`{"version":"1.3.4-beta.1","app_name":"Multigravity","os":"windows"}`))
		case "/healthz":
			_, _ = w.Write([]byte(`{"status":"ok","version":"1.3.4-beta.1","e2ee":true,"e2ee_pub":"pub_should_not_leak_in_status"}`))
		case "/gateway/status":
			seenAuth = r.Header.Get("Authorization")
			_, _ = w.Write([]byte(`{
				"status":"connected",
				"gateway_id":"gw-test-1",
				"gateway_name":"Workstation",
				"upstream":{
					"port":13140,
					"pid":4242,
					"version":"2.38.0",
					"csrf_token":"` + secretCSRFToken + `"
				}
			}`))
		case "/api/v1/auth/endpoints":
			_, _ = w.Write([]byte(`{
				"endpoints":[
					{"type":"lan","url":"http://192.168.1.50:58900"},
					{"type":"relay","url":"https://r-demo.multigravity.app"}
				]
			}`))
		case "/api/v1/devices":
			_, _ = w.Write([]byte(`[
				{"id":"d1","name":"Phone","platform":"android","token":"` + secretDeviceTok + `"},
				{"id":"d2","name":"Tablet","platform":"ios"}
			]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	parsed, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("parse test server URL: %v", err)
	}
	portNum, err := strconv.Atoi(parsed.Port())
	if err != nil {
		t.Fatalf("parse port: %v", err)
	}

	tmpDir := t.TempDir()
	serviceQueried := false
	baseDeps := func(out, errBuf *bytes.Buffer) statusDeps {
		return statusDeps{
			stdout:          out,
			stderr:          errBuf,
			httpClient:      srv.Client(),
			resolveExecPath: func() string { return filepath.Join(tmpDir, "mgy.exe") },
			queryService: func(_ context.Context) (*cliStatusService, string) {
				serviceQueried = true
				return &cliStatusService{
					Backend:   "windows-task-scheduler",
					Name:      "MultigravityGateway",
					Installed: true,
					Running:   true,
					PID:       9001,
					State:     "running",
				}, ""
			},
			readAdminToken:   func() string { return secretAdminToken },
			now:              func() time.Time { return time.Date(2026, 12, 8, 4, 0, 0, 0, time.UTC) },
			controlHost:      func() string { return parsed.Hostname() },
			defaultPortFunc:  func() int { return portNum },
			detectTrustLAN:   func() bool { return false },
			getDataDir:       func() string { return tmpDir },
			getActiveEnvPath: func() string { return filepath.Join(tmpDir, ".env") },
		}
	}

	t.Run("online full status aggregates all sources and redacts secrets", func(t *testing.T) {
		serviceQueried = false
		var out, errBuf bytes.Buffer
		code := executeStatusCmd(nil, globalCLIOptions{JSON: true}, baseDeps(&out, &errBuf))
		if code != 0 {
			t.Fatalf("code = %d, want 0; out=%s", code, out.String())
		}
		if errBuf.Len() != 0 {
			t.Fatalf("expected empty stderr, got %q", errBuf.String())
		}
		if !serviceQueried {
			t.Fatalf("expected service status query when --no-service is not passed")
		}
		if seenAuth != "Bearer "+secretAdminToken {
			t.Fatalf("expected Bearer admin token on local probe, got %q", seenAuth)
		}

		raw := out.String()
		if strings.Count(raw, "\n") != 1 {
			t.Fatalf("expected single-line JSON output, got %q", raw)
		}
		for _, forbidden := range []string{secretAdminToken, secretCSRFToken, secretDeviceTok} {
			if strings.Contains(raw, forbidden) {
				t.Fatalf("status JSON leaked sensitive value %q: %s", forbidden, raw)
			}
		}

		var env struct {
			SchemaVersion int           `json:"schema_version"`
			Command       string        `json:"command"`
			OK            bool          `json:"ok"`
			Data          cliStatusData `json:"data"`
		}
		if err := json.Unmarshal([]byte(raw), &env); err != nil {
			t.Fatalf("unmarshal status json: %v", err)
		}
		if !env.OK || env.Data.State != "online" || env.Data.RunningVersion != "1.3.4-beta.1" {
			t.Fatalf("unexpected online state: %+v", env)
		}
		if env.Data.Upstream.State != "connected" || env.Data.Upstream.Port != 13140 {
			t.Fatalf("unexpected upstream: %+v", env.Data.Upstream)
		}
		if env.Data.Service == nil || !env.Data.Service.Installed || env.Data.Service.PID != 9001 {
			t.Fatalf("unexpected service: %+v", env.Data.Service)
		}
		if len(env.Data.Endpoints) != 2 || env.Data.Endpoints[1].Type != "relay" {
			t.Fatalf("unexpected endpoints: %+v", env.Data.Endpoints)
		}
		if env.Data.PairedDeviceCount == nil || *env.Data.PairedDeviceCount != 2 {
			t.Fatalf("paired_device_count = %v, want 2", env.Data.PairedDeviceCount)
		}
		if env.Data.LAN.Mode != "pair" || env.Data.LAN.TrustLAN {
			t.Fatalf("unexpected lan: %+v", env.Data.LAN)
		}
	})

	t.Run("--no-service skips OS service query and emits service: null", func(t *testing.T) {
		serviceQueried = false
		var out, errBuf bytes.Buffer
		code := executeStatusCmd([]string{"--no-service"}, globalCLIOptions{JSON: true}, baseDeps(&out, &errBuf))
		if code != 0 {
			t.Fatalf("code = %d, want 0", code)
		}
		if serviceQueried {
			t.Fatalf("expected --no-service to skip service query")
		}
		if !strings.Contains(out.String(), `"service":null`) {
			t.Fatalf("expected service:null in json, got %s", out.String())
		}
	})

	t.Run("offline gateway returns ok=true, exit 0, state=offline, endpoints=[], paired_device_count=null", func(t *testing.T) {
		closedSrv := httptest.NewServer(http.NotFoundHandler())
		closedURL, _ := url.Parse(closedSrv.URL)
		closedPort, _ := strconv.Atoi(closedURL.Port())
		closedSrv.Close()

		var out, errBuf bytes.Buffer
		deps := baseDeps(&out, &errBuf)
		deps.defaultPortFunc = func() int { return closedPort }
		code := executeStatusCmd([]string{"--no-service"}, globalCLIOptions{JSON: true}, deps)
		if code != 0 {
			t.Fatalf("offline status should exit 0, got %d; out=%s", code, out.String())
		}
		raw := out.String()
		if !strings.Contains(raw, `"state":"offline"`) || !strings.Contains(raw, `"endpoints":[]`) || !strings.Contains(raw, `"paired_device_count":null`) {
			t.Fatalf("unexpected offline json: %s", raw)
		}
	})

	t.Run("invalid flag in json mode writes single-line error json to stdout and leaves stderr empty", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		code := executeStatusCmd([]string{"--unknown-flag"}, globalCLIOptions{JSON: true}, baseDeps(&out, &errBuf))
		if code == 0 {
			t.Fatalf("expected non-zero exit code for invalid flag")
		}
		if errBuf.Len() != 0 {
			t.Fatalf("expected empty stderr in --json mode, got %q", errBuf.String())
		}
		var env cliJSONEnvelope
		if err := json.Unmarshal(out.Bytes(), &env); err != nil {
			t.Fatalf("invalid error json: %v (%s)", err, out.String())
		}
		if env.OK || env.Error == nil || env.Error.Code != cliErrInvalidArgs {
			t.Fatalf("unexpected error envelope: %+v", env)
		}
	})
}

func TestExecuteStatusCmd_UnauthorizedDegradesCleanly(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/version":
			_, _ = w.Write([]byte(`{"version":"1.3.4","app_name":"Multigravity","os":"windows"}`))
		case "/healthz":
			_, _ = w.Write([]byte(`{"status":"ok","version":"1.3.4"}`))
		case "/api/v1/auth/endpoints":
			_, _ = w.Write([]byte(`{"endpoints":[]}`))
		default:
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
		}
	}))
	defer srv.Close()

	parsed, _ := url.Parse(srv.URL)
	portNum, _ := strconv.Atoi(parsed.Port())
	tmpDir := t.TempDir()

	var out, errBuf bytes.Buffer
	code := executeStatusCmd([]string{"--no-service"}, globalCLIOptions{JSON: true}, statusDeps{
		stdout:           &out,
		stderr:           &errBuf,
		httpClient:       srv.Client(),
		resolveExecPath:  func() string { return filepath.Join(tmpDir, "mgy.exe") },
		readAdminToken:   func() string { return "wrong_token" },
		controlHost:      func() string { return parsed.Hostname() },
		defaultPortFunc:  func() int { return portNum },
		getDataDir:       func() string { return tmpDir },
		getActiveEnvPath: func() string { return filepath.Join(tmpDir, ".env") },
	})
	if code != 0 {
		t.Fatalf("expected exit 0 when gateway healthz is reachable, got %d", code)
	}
	var env struct {
		OK   bool          `json:"ok"`
		Data cliStatusData `json:"data"`
	}
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !env.OK || env.Data.State != "online" {
		t.Fatalf("unexpected state: %+v", env)
	}
	if env.Data.PairedDeviceCount != nil {
		t.Fatalf("expected paired_device_count=null on 401, got %d", *env.Data.PairedDeviceCount)
	}
	if len(env.Data.Warnings) == 0 {
		t.Fatalf("expected warnings recorded on 401")
	}
}

func TestExecuteStatusCmd_RefusesCredentialsForNonMultigravityListener(t *testing.T) {
	receivedAuth := ""
	fakeSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if authHdr := r.Header.Get("Authorization"); authHdr != "" {
			receivedAuth = authHdr
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/version":
			_, _ = w.Write([]byte(`{"version":"9.9.9","app_name":"UnrelatedApp"}`))
		case "/healthz":
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		default:
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer fakeSrv.Close()

	parsed, _ := url.Parse(fakeSrv.URL)
	portNum, _ := strconv.Atoi(parsed.Port())
	tmpDir := t.TempDir()

	var out, errBuf bytes.Buffer
	code := executeStatusCmd([]string{"--no-service"}, globalCLIOptions{JSON: true}, statusDeps{
		stdout:           &out,
		stderr:           &errBuf,
		httpClient:       fakeSrv.Client(),
		resolveExecPath:  func() string { return filepath.Join(tmpDir, "mgy.exe") },
		readAdminToken:   func() string { return "adm_must_never_be_sent" },
		controlHost:      func() string { return parsed.Hostname() },
		defaultPortFunc:  func() int { return portNum },
		getDataDir:       func() string { return tmpDir },
		getActiveEnvPath: func() string { return filepath.Join(tmpDir, ".env") },
	})
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	if receivedAuth != "" {
		t.Fatalf("admin token must NOT be sent to a non-Multigravity listener, got %q", receivedAuth)
	}
	var env struct {
		OK   bool          `json:"ok"`
		Data cliStatusData `json:"data"`
	}
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if env.Data.State != "offline" {
		t.Fatalf("expected state=offline for non-Multigravity listener, got %q", env.Data.State)
	}
	foundWarn := false
	for _, w := range env.Data.Warnings {
		if w == "port_not_multigravity" {
			foundWarn = true
		}
	}
	if !foundWarn {
		t.Fatalf("expected port_not_multigravity warning, got %v", env.Data.Warnings)
	}
}

func TestNormalizeServiceStateAndBuildServiceArgsDataDir(t *testing.T) {
	if got := normalizeServiceState(service.Status{Installed: false, State: "not installed"}); got != "not_installed" {
		t.Fatalf("normalizeServiceState(not installed) = %q, want not_installed", got)
	}
	if got := normalizeServiceState(service.Status{Installed: true, Running: true, State: "running"}); got != "running" {
		t.Fatalf("normalizeServiceState(running) = %q, want running", got)
	}
	if got := normalizeServiceState(service.Status{Installed: true, Running: false, State: "Ready"}); got != "stopped" {
		t.Fatalf("normalizeServiceState(stopped) = %q, want stopped", got)
	}

	tmpDir := t.TempDir()
	args, err := service.BuildServiceArgs(service.InstallConfig{
		BinaryPath:      filepath.Join(tmpDir, "mgy"),
		DataDir:         tmpDir,
		ExplicitDataDir: true,
	}, false)
	if err != nil {
		t.Fatalf("BuildServiceArgs: %v", err)
	}
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--data-dir "+tmpDir) {
		t.Fatalf("expected --data-dir persisted in service args, got %v", args)
	}
}

func TestNormalizeServiceBackend(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{service.WindowsBackendTaskScheduler, "windows-task-scheduler"},
		{service.WindowsBackendHKCURun, "windows-hkcu-run"},
		{"macOS launchd (LaunchAgent)", "macos-launchd"},
		{"Linux systemd (--user)", "linux-systemd"},
		{"windows-task-scheduler", "windows-task-scheduler"},
		{"windows-hkcu-run", "windows-hkcu-run"},
		{"macos-launchd", "macos-launchd"},
		{"linux-systemd", "linux-systemd"},
		{"unsupported", "unsupported"},
		{"", "unknown"},
		{"custom-init", "unknown"},
	}
	for _, tc := range cases {
		if got := normalizeServiceBackend(tc.in); got != tc.want {
			t.Errorf("normalizeServiceBackend(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestUnsupportedJSONCommandError(t *testing.T) {
	cases := []struct {
		rawArg      string
		wantCmd     string
		wantContain string
	}{
		{"url", "url", `command "url" does not support --json`},
		{"web", "web", `command "web" does not support --json`},
		{"--help", "help", `command "help" does not support --json`},
		{"-h", "help", `command "help" does not support --json`},
		{"-port", "run", `command "run" does not support --json`},
		{"bogus", "bogus", "unknown subcommand: bogus"},
	}
	for _, tc := range cases {
		gotCmd, gotMsg := unsupportedJSONCommandError(tc.rawArg)
		if gotCmd != tc.wantCmd || !strings.Contains(gotMsg, tc.wantContain) {
			t.Errorf("unsupportedJSONCommandError(%q) = (%q, %q), want (%q, containing %q)",
				tc.rawArg, gotCmd, gotMsg, tc.wantCmd, tc.wantContain)
		}
	}
}

func TestFormatLoopbackProbeURLAndEnvDataDirTildeExpansion(t *testing.T) {
	if got := formatLoopbackProbeURL("127.0.0.1", 58900); got != "http://127.0.0.1:58900" {
		t.Fatalf("IPv4 probe URL = %q", got)
	}
	if got := formatLoopbackProbeURL("[::1]", 58900); got != "http://[::1]:58900" {
		t.Fatalf("bracketed IPv6 probe URL = %q", got)
	}
	if got := formatLoopbackProbeURL("::1", 58900); got != "http://[::1]:58900" {
		t.Fatalf("bare IPv6 probe URL = %q", got)
	}

	fakeHome := t.TempDir()
	customSub := filepath.Join(fakeHome, "mgy-tilde-data")
	if err := os.MkdirAll(customSub, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(customSub, "admin_token"), []byte("tok_from_tilde_env\n"), 0o600); err != nil {
		t.Fatalf("write admin_token: %v", err)
	}
	t.Setenv("HOME", fakeHome)
	t.Setenv("USERPROFILE", fakeHome)
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "")
	t.Setenv("MULTIGRAVITY_DATA_DIR", "~/mgy-tilde-data")

	if got := absCleanPath(config.GetDataDir()); got != absCleanPath(customSub) {
		t.Fatalf("absCleanPath(~/...) = %q, want %q", got, absCleanPath(customSub))
	}
	if got := readLocalAdminTokenReadOnly(); got != "tok_from_tilde_env" {
		t.Fatalf("readLocalAdminTokenReadOnly() = %q, want tok_from_tilde_env", got)
	}
}
