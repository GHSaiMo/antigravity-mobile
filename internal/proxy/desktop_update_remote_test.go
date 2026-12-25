package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"
)

func TestParseSimpleYAMLKeyValues(t *testing.T) {
	sample := `
# app-update.yml
provider: generic
url: "https://antigravity-hub-auto-updater-974169037036.us-central1.run.app/manifest/"
version: 2.37.0 # rollout
files:
  - url: https://storage.googleapis.com/antigravity-public/antigravity-hub/2.37.0/darwin-arm/Antigravity.zip
    sha512: abcdef==
    size: 215943970
path: 'Antigravity.zip'
`
	kv := parseSimpleYAMLKeyValues(sample)
	if kv["provider"] != "generic" {
		t.Fatalf("expected provider=generic, got %q", kv["provider"])
	}
	if kv["url"] != "https://antigravity-hub-auto-updater-974169037036.us-central1.run.app/manifest/" {
		t.Fatalf("unexpected url: %q", kv["url"])
	}
	if kv["version"] != "2.37.0" {
		t.Fatalf("expected version=2.37.0, got %q", kv["version"])
	}
	if kv["path"] != "Antigravity.zip" {
		t.Fatalf("expected path=Antigravity.zip, got %q", kv["path"])
	}
}

func TestAntigravityManifestFilename(t *testing.T) {
	cases := []struct {
		goos, goarch, custom, want string
	}{
		{"darwin", "arm64", "", "latest-arm64-mac.yml"},
		{"darwin", "amd64", "", "latest-x64-mac.yml"},
		{"windows", "amd64", "", "latest-x64-win.yml"},
		{"windows", "arm64", "", "latest-arm64-win.yml"},
		{"linux", "amd64", "", "latest-x64-linux.yml"},
		{"linux", "arm64", "", "latest-arm64-linux-arm64.yml"},
		{"darwin", "arm64", "beta-arm64", "beta-arm64-mac.yml"},
	}
	for _, tc := range cases {
		got := antigravityManifestFilename(tc.goos, tc.goarch, tc.custom)
		if got != tc.want {
			t.Errorf("antigravityManifestFilename(%q, %q, %q) = %q, want %q", tc.goos, tc.goarch, tc.custom, got, tc.want)
		}
	}
}

func TestResolveDesktopUpdateConfigFromBundleAndStagingID(t *testing.T) {
	tmp := testutil.TempHome(t)
	if runtime.GOOS == "linux" {
		t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, ".config"))
	}

	// Simulate <App>/Contents/Resources/bin/language_server + app-update.yml
	resDir := filepath.Join(tmp, "Antigravity.app", "Contents", "Resources")
	binDir := filepath.Join(resDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	lsExe := filepath.Join(binDir, "language_server")
	if err := os.WriteFile(lsExe, []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}
	yml := "provider: generic\nurl: https://updates.example.com/manifest/\n"
	if err := os.WriteFile(filepath.Join(resDir, "app-update.yml"), []byte(yml), 0o644); err != nil {
		t.Fatal(err)
	}

	// Write .updaterId into platform-appropriate UserConfigDir/Antigravity/.updaterId
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		t.Fatalf("UserConfigDir: %v", err)
	}
	userDataDir := filepath.Join(cfgDir, "Antigravity")
	if err := os.MkdirAll(userDataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	const wantID = "d77e0125-17eb-5018-91c6-2f7510f7da9d"
	if err := os.WriteFile(filepath.Join(userDataDir, ".updaterId"), []byte(wantID+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg := resolveDesktopUpdateConfig(lsExe, runtime.GOOS)
	if cfg.BaseURL != "https://updates.example.com/manifest/" {
		t.Fatalf("expected custom app-update.yml url, got %q", cfg.BaseURL)
	}
	if cfg.StagingUserID != wantID {
		t.Fatalf("expected stagingUserID=%q, got %q", wantID, cfg.StagingUserID)
	}

	// Non-HTTPS URL in app-update.yml must be rejected in favor of default HTTPS endpoint.
	if err := os.WriteFile(filepath.Join(resDir, "app-update.yml"), []byte("provider: generic\nurl: http://insecure.example.com/manifest/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg2 := resolveDesktopUpdateConfig(lsExe, runtime.GOOS)
	if cfg2.BaseURL != defaultAntigravityManifestBaseURL {
		t.Fatalf("expected fallback default HTTPS url for insecure config, got %q", cfg2.BaseURL)
	}
}

func TestFetchDesktopRemoteVersionHeadersAndStagedRollout(t *testing.T) {
	const stagingID = "d77e0125-17eb-5018-91c6-2f7510f7da9d"
	var gotPath, gotAppVer, gotStagingID string

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAppVer = r.Header.Get("x-app-version")
		gotStagingID = r.Header.Get("x-user-staging-id")
		w.Header().Set("Content-Type", "application/yaml")
		if gotStagingID == stagingID {
			_, _ = w.Write([]byte("version: v2.37.0\npath: Antigravity.zip\n"))
			return
		}
		_, _ = w.Write([]byte("version: 2.36.0\npath: Antigravity.zip\n"))
	}))
	defer srv.Close()

	cfg := desktopUpdateConfig{
		BaseURL:       srv.URL + "/manifest/",
		StagingUserID: stagingID,
	}
	ver, err := fetchDesktopRemoteVersion(context.Background(), srv.Client(), cfg, "v2.36.0", "darwin", "arm64", false)
	if err != nil {
		t.Fatalf("fetchDesktopRemoteVersion failed: %v", err)
	}
	if ver != "2.37.0" {
		t.Fatalf("expected normalized version 2.37.0, got %q", ver)
	}
	if gotPath != "/manifest/latest-arm64-mac.yml" {
		t.Fatalf("unexpected manifest path: %q", gotPath)
	}
	if gotAppVer != "2.36.0" {
		t.Fatalf("expected x-app-version=2.36.0, got %q", gotAppVer)
	}
	if gotStagingID != stagingID {
		t.Fatalf("expected x-user-staging-id=%q, got %q", stagingID, gotStagingID)
	}
}

func TestFetchDesktopRemoteVersionRetriesTransient5xx(t *testing.T) {
	attempts := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts == 1 {
			http.Error(w, "bad gateway", http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte("version: 2.37.0\n"))
	}))
	defer srv.Close()

	ver, err := fetchDesktopRemoteVersion(
		context.Background(),
		srv.Client(),
		desktopUpdateConfig{BaseURL: srv.URL + "/manifest/"},
		"2.36.0",
		"darwin",
		"arm64",
		false,
	)
	if err != nil {
		t.Fatalf("expected retry to succeed, got err: %v", err)
	}
	if ver != "2.37.0" || attempts != 2 {
		t.Fatalf("expected ver=2.37.0 after 2 attempts, got ver=%q attempts=%d", ver, attempts)
	}
}

func TestHandleDesktopUpdateRemoteMergeAndApplyMessaging(t *testing.T) {
	var hostUpdateAvail bool
	var hostCurrentVer, hostLatestVer string

	p, _ := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/exa.language_server_pb.LanguageServerService/GetUpdateStatus":
			raw, _ := json.Marshal(map[string]interface{}{
				"status": map[string]interface{}{
					"currentVersion":  hostCurrentVer,
					"latestVersion":   hostLatestVer,
					"updateAvailable": hostUpdateAvail,
				},
			})
			_, _ = w.Write(raw)
		case "/exa.language_server_pb.LanguageServerService/ApplyUpdate":
			_, _ = w.Write([]byte(`{"notifiedHost":true}`))
		default:
			http.NotFound(w, r)
		}
	})

	// 1. Host says 2.36.0 == 2.36.0 (e.g. while downloading or before hourly check),
	//    remote manifest reports 2.37.0 -> gateway must report updateAvailable=true, latestVersion=2.37.0.
	hostCurrentVer, hostLatestVer, hostUpdateAvail = "2.36.0", "2.36.0", false
	var seenForce bool
	p.desktopRemoteUpdateCheckFn = func(ctx context.Context, curVer string, force bool) (string, error) {
		seenForce = force
		if curVer != "2.36.0" {
			t.Errorf("expected curVer=2.36.0 passed to remote check, got %q", curVer)
		}
		return "2.37.0", nil
	}

	rec := httptest.NewRecorder()
	p.HandleDesktopUpdate(rec, httptest.NewRequest(http.MethodGet, "/gateway/desktop/update?refresh=1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		OK              bool   `json:"ok"`
		CurrentVersion  string `json:"currentVersion"`
		LatestVersion   string `json:"latestVersion"`
		UpdateAvailable bool   `json:"updateAvailable"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode resp: %v", err)
	}
	if !seenForce {
		t.Fatalf("expected refresh=1 to pass force=true to remote check")
	}
	if !resp.OK || resp.CurrentVersion != "2.36.0" || resp.LatestVersion != "2.37.0" || !resp.UpdateAvailable {
		t.Fatalf("unexpected merged desktop update status: %+v", resp)
	}

	// 2. Apply while host GetUpdateStatus still says updateAvailable=false (downloading/idle):
	//    message should explain background download triggered, not immediate restart.
	rec = httptest.NewRecorder()
	reqApply := httptest.NewRequest(http.MethodPost, "/gateway/desktop/update/apply", strings.NewReader(`{"confirm":true}`))
	reqApply.Header.Set("X-Mgy-Lang", "en")
	p.HandleDesktopUpdate(rec, reqApply)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on apply, got %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "download the update in the background") {
		t.Fatalf("expected background download message when host is not ready, got: %s", rec.Body.String())
	}

	// 3. Apply when host GetUpdateStatus says updateAvailable=true (ready):
	//    message should report immediate apply & restart.
	hostCurrentVer, hostLatestVer, hostUpdateAvail = "2.36.0", "2.37.0", true
	rec = httptest.NewRecorder()
	reqApply2 := httptest.NewRequest(http.MethodPost, "/gateway/desktop/update/apply", strings.NewReader(`{"confirm":true}`))
	reqApply2.Header.Set("X-Mgy-Lang", "en")
	p.HandleDesktopUpdate(rec, reqApply2)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "apply the update and restart") {
		t.Fatalf("expected restart message when host is ready, got %d %s", rec.Code, rec.Body.String())
	}

	// 4. Local newer than remote (dev/canary 2.38.0 vs remote 2.37.0) must NOT downgrade or flag updateAvailable.
	hostCurrentVer, hostLatestVer, hostUpdateAvail = "2.38.0", "2.38.0", false
	p.desktopRemoteUpdateCheckFn = func(ctx context.Context, curVer string, force bool) (string, error) {
		return "2.37.0", nil
	}
	rec = httptest.NewRecorder()
	p.HandleDesktopUpdate(rec, httptest.NewRequest(http.MethodGet, "/gateway/desktop/update", nil))
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode resp: %v", err)
	}
	if resp.UpdateAvailable || resp.LatestVersion != "2.38.0" {
		t.Fatalf("expected no downgrade for 2.38.0 vs remote 2.37.0, got %+v", resp)
	}

	// 5. Remote check offline failure degrades gracefully to host status without failing HTTP 200.
	hostCurrentVer, hostLatestVer, hostUpdateAvail = "2.36.0", "2.36.0", false
	p.desktopRemoteUpdateCheckFn = func(ctx context.Context, curVer string, force bool) (string, error) {
		return "", errors.New("network unreachable")
	}
	rec = httptest.NewRecorder()
	p.HandleDesktopUpdate(rec, httptest.NewRequest(http.MethodGet, "/gateway/desktop/update", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected graceful 200 fallback on remote error, got %d %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode resp: %v", err)
	}
	if resp.UpdateAvailable || resp.LatestVersion != "2.36.0" {
		t.Fatalf("expected host status fallback, got %+v", resp)
	}
}

func TestHandleDesktopUpdateSkipsRemoteManifestForCLIUpstream(t *testing.T) {
	origLookup := lookupProcessDetails
	detailsByPID := map[int]inspector.ProcessDetails{
		1003: {
			ExecutablePath: "/usr/local/bin/agy",
			CommandLine:    "/usr/local/bin/agy --csrf_token=abc remote-control serve",
		},
		1004: {
			ExecutablePath: "/Users/alice/.gemini/bin/agy",
			CommandLine:    "/Users/alice/.gemini/bin/agy --hub --hub-port=58123 --app_data_dir=antigravity",
		},
		1005: {
			ExecutablePath: `C:\Users\alice\.gemini\bin\agy.exe`,
			CommandLine:    `"C:\Users\alice\.gemini\bin\agy.exe" --hub --hub-port=58123 --app_data_dir=antigravity`,
		},
		2001: {
			ExecutablePath: "/opt/Antigravity/resources/bin/language_server_linux_arm64",
			CommandLine:    "/opt/Antigravity/resources/bin/language_server_linux_arm64 --csrf_token=abc",
		},
	}
	lookupProcessDetails = func(pid int) inspector.ProcessDetails {
		return detailsByPID[pid]
	}
	t.Cleanup(func() { lookupProcessDetails = origLookup })

	var hostCurrentVer, hostLatestVer string
	var hostUpdateAvail bool

	p, _ := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/exa.language_server_pb.LanguageServerService/GetUpdateStatus":
			raw, _ := json.Marshal(map[string]interface{}{
				"status": map[string]interface{}{
					"currentVersion":  hostCurrentVer,
					"latestVersion":   hostLatestVer,
					"updateAvailable": hostUpdateAvail,
				},
			})
			_, _ = w.Write(raw)
		default:
			http.NotFound(w, r)
		}
	})

	remoteCalled := 0
	p.desktopRemoteUpdateCheckFn = func(ctx context.Context, curVer string, force bool) (string, error) {
		remoteCalled++
		return "2.37.0", nil
	}

	// Pre-populate stale desktop remote cache to ensure CLI upstream never reads it.
	p.desktopRemoteUpdate.mu.Lock()
	p.desktopRemoteUpdate.checkedAt = time.Now()
	p.desktopRemoteUpdate.currentVersion = "1.5.22"
	p.desktopRemoteUpdate.latestVersion = "2.37.0"
	p.desktopRemoteUpdate.mu.Unlock()

	type cliCase struct {
		name    string
		info    *inspector.InstanceInfo
		details inspector.ProcessDetails
	}
	cliCases := []cliCase{
		{
			name: "IsCLI flag",
			info: &inspector.InstanceInfo{PID: 1001, Port: 12345, IsHealthy: true, Version: "1.5.22", IsCLI: true},
		},
		{
			name: "antigravity-cli AppDataDir",
			info: &inspector.InstanceInfo{PID: 1002, Port: 12345, IsHealthy: true, Version: "1.5.22", AppDataDir: "/home/dev/.gemini/antigravity-cli"},
		},
		{
			name: "agy executable path and remote-control serve cmdline",
			info: &inspector.InstanceInfo{PID: 1003, Port: 12345, IsHealthy: true, Version: "1.5.22"},
			details: inspector.ProcessDetails{
				ExecutablePath: "/usr/local/bin/agy",
				CommandLine:    "/usr/local/bin/agy --csrf_token=abc remote-control serve",
			},
		},
	}

	for _, tc := range cliCases {
		t.Run(tc.name, func(t *testing.T) {
			remoteCalled = 0
			hostCurrentVer, hostLatestVer, hostUpdateAvail = "1.5.22", "", false
			p.insp = &stubDiscoverer{info: tc.info}

			rec := httptest.NewRecorder()
			p.HandleDesktopUpdate(rec, httptest.NewRequest(http.MethodGet, "/gateway/desktop/update?refresh=1", nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d %s", rec.Code, rec.Body.String())
			}
			var resp struct {
				OK              bool   `json:"ok"`
				CurrentVersion  string `json:"currentVersion"`
				LatestVersion   string `json:"latestVersion"`
				UpdateAvailable bool   `json:"updateAvailable"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
				t.Fatalf("decode resp: %v", err)
			}
			if remoteCalled != 0 {
				t.Fatalf("expected desktop remote manifest check to be skipped for CLI upstream, called %d times", remoteCalled)
			}
			if !resp.OK || resp.CurrentVersion != "1.5.22" || resp.LatestVersion != "" || resp.UpdateAvailable {
				t.Fatalf("unexpected CLI update response (must not compare against Desktop 2.37.x): %+v", resp)
			}
		})
	}

	// IDE agy --hub must report IsCLIUpstream()=false while still skipping the Electron Desktop App
	// remote manifest check so its version line is never falsely compared against Antigravity.app.
	for _, ideCase := range []struct {
		name string
		pid  int
	}{
		{name: "IDE agy --hub (POSIX)", pid: 1004},
		{name: "IDE agy.exe --hub (Windows)", pid: 1005},
	} {
		t.Run(ideCase.name, func(t *testing.T) {
			remoteCalled = 0
			hostCurrentVer, hostLatestVer, hostUpdateAvail = "2.10.0", "", false
			p.insp = &stubDiscoverer{info: &inspector.InstanceInfo{
				PID:        ideCase.pid,
				Port:       12345,
				IsHealthy:  true,
				Version:    "2.10.0",
				AppDataDir: "/home/dev/.gemini/antigravity",
				IsCLI:      false,
			}}

			if p.IsCLIUpstream() {
				t.Fatalf("expected IsCLIUpstream() == false for %s", ideCase.name)
			}

			rec := httptest.NewRecorder()
			p.HandleDesktopUpdate(rec, httptest.NewRequest(http.MethodGet, "/gateway/desktop/update?refresh=1", nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d %s", rec.Code, rec.Body.String())
			}
			var resp struct {
				OK              bool   `json:"ok"`
				CurrentVersion  string `json:"currentVersion"`
				LatestVersion   string `json:"latestVersion"`
				UpdateAvailable bool   `json:"updateAvailable"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
				t.Fatalf("decode resp: %v", err)
			}
			if remoteCalled != 0 {
				t.Fatalf("expected desktop remote manifest check to be skipped for %s, called %d times", ideCase.name, remoteCalled)
			}
			if !resp.OK || resp.CurrentVersion != "2.10.0" || resp.LatestVersion != "" || resp.UpdateAvailable {
				t.Fatalf("unexpected IDE agy --hub update response: %+v", resp)
			}
		})
	}

	// Desktop upstream must still run remote manifest check normally.
	t.Run("Desktop upstream still checks remote manifest", func(t *testing.T) {
		remoteCalled = 0
		hostCurrentVer, hostLatestVer, hostUpdateAvail = "2.36.0", "2.36.0", false
		p.insp = &stubDiscoverer{info: &inspector.InstanceInfo{
			PID:        2001,
			Port:       12345,
			IsHealthy:  true,
			Version:    "2.36.0",
			AppDataDir: "/home/dev/.gemini/antigravity",
		}}

		rec := httptest.NewRecorder()
		p.HandleDesktopUpdate(rec, httptest.NewRequest(http.MethodGet, "/gateway/desktop/update?refresh=1", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d %s", rec.Code, rec.Body.String())
		}
		var resp struct {
			OK              bool   `json:"ok"`
			CurrentVersion  string `json:"currentVersion"`
			LatestVersion   string `json:"latestVersion"`
			UpdateAvailable bool   `json:"updateAvailable"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode resp: %v", err)
		}
		if remoteCalled != 1 {
			t.Fatalf("expected desktop remote manifest check to run once, called %d times", remoteCalled)
		}
		if !resp.OK || resp.CurrentVersion != "2.36.0" || resp.LatestVersion != "2.37.0" || !resp.UpdateAvailable {
			t.Fatalf("unexpected Desktop update response: %+v", resp)
		}
	})
}
