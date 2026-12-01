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
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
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
