package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"
)

func TestStrictProfileAntigravityPathsFailClosedAndNoPrimaryLeak(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")
	t.Setenv("MGY_PREFER_TARGET", "")
	t.Setenv("MULTIGRAVITY_PREFER_TARGET", "")
	t.Setenv("MULTIGRAVITY_ALLOWED_WORKSPACE_ROOTS", "")
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", "")
	setActiveAntigravityDataDir("")
	resetWorkspaceRootsForTest()
	t.Cleanup(func() {
		setActiveAntigravityDataDir("")
		resetWorkspaceRootsForTest()
	})

	// Populate primary ~/.gemini/antigravity with DB and brain artifacts.
	primaryRoot := filepath.Join(tmpHome, ".gemini", "antigravity")
	if err := os.MkdirAll(filepath.Join(primaryRoot, "brain", "cid-shared"), 0o700); err != nil {
		t.Fatalf("mkdir primary brain: %v", err)
	}
	primaryDB := filepath.Join(primaryRoot, "conversation_summaries.db")
	if err := os.WriteFile(primaryDB, []byte("primary-db"), 0o600); err != nil {
		t.Fatalf("write primary db: %v", err)
	}
	primaryPlan := filepath.Join(primaryRoot, "brain", "cid-shared", "implementation_plan.md")
	if err := os.WriteFile(primaryPlan, []byte("# Primary Secret Plan"), 0o600); err != nil {
		t.Fatalf("write primary plan: %v", err)
	}

	// Case 1: Profile active with empty MGY_ANTIGRAVITY_DATA_DIR -> fail-closed (never reads primary).
	t.Setenv("MGY_PROFILE", "wrk")
	t.Setenv("MULTIGRAVITY_PROFILE", "")
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MGY_STRICT_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_STRICT_DATA_DIR", "")

	if cands := antigravityHomeCandidates(); len(cands) != 0 {
		t.Fatalf("antigravityHomeCandidates() with empty profile dir = %v, want empty", cands)
	}
	if got := resolveAntigravityHomeDir(); got != "" {
		t.Fatalf("resolveAntigravityHomeDir() with empty profile dir = %q, want empty", got)
	}
	if got := getAntigravityDBPath(); got != "" {
		t.Fatalf("getAntigravityDBPath() with empty profile dir = %q, want empty", got)
	}
	if _, err := resolveAntigravityBrainPath(tmpHome, filepath.Join("cid-shared", "implementation_plan.md")); err == nil {
		t.Fatalf("resolveAntigravityBrainPath() expected error in fail-closed empty profile mode")
	}

	// Case 2: Profile active with explicit ParaGravity dir (missing DB on disk) -> NEVER falls back to primary DB/brain.
	workRoot := filepath.Join(tmpHome, ".antigravity-profiles", "work", "home", ".gemini", "antigravity")
	if err := os.MkdirAll(filepath.Join(workRoot, "brain", "cid-work"), 0o700); err != nil {
		t.Fatalf("mkdir work brain: %v", err)
	}
	workPlan := filepath.Join(workRoot, "brain", "cid-work", "implementation_plan.md")
	if err := os.WriteFile(workPlan, []byte("# Work Plan"), 0o600); err != nil {
		t.Fatalf("write work plan: %v", err)
	}
	t.Setenv("MGY_PROFILE", "work")
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", workRoot)

	cands := antigravityHomeCandidates()
	if len(cands) != 1 || cands[0] != workRoot {
		t.Fatalf("antigravityHomeCandidates() = %v, want [%q]", cands, workRoot)
	}
	if got := getAntigravityDBPath(); got != "" {
		t.Fatalf("getAntigravityDBPath() leaked primary DB: %q", got)
	}
	// Bare filename lookup for primary's cid-shared must NOT resolve to primaryPlan.
	if got, err := resolveLocalFilePathExact("implementation_plan.md", "cid-shared"); err == nil && got == primaryPlan {
		t.Fatalf("resolveLocalFilePathExact leaked primary brain artifact: %q", got)
	}
	// Work profile's own ParaGravity URI must resolve to workPlan even under explicit ALLOWED_WORKSPACE_ROOTS.
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", filepath.Join(tmpHome, "only-workspace"))
	resetWorkspaceRootsForTest()
	if got, err := resolveLocalFilePathExact(workPlan, "cid-work"); err != nil || got != workPlan {
		t.Fatalf("resolveLocalFilePathExact(workPlan) = (%q, %v), want (%q, nil)", got, err, workPlan)
	}

	// Case 3: Custom non-.gemini/antigravity data dir still blocks sensitive daemon/settings files.
	customAG := filepath.Join(tmpHome, "custom-profile-ag")
	if err := os.MkdirAll(filepath.Join(customAG, "daemon"), 0o700); err != nil {
		t.Fatalf("mkdir custom daemon: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(customAG, "brain", "cid-custom"), 0o700); err != nil {
		t.Fatalf("mkdir custom brain: %v", err)
	}
	customDaemon := filepath.Join(customAG, "daemon", "hub_1.json")
	customSettings := filepath.Join(customAG, "settings.json")
	customArtifact := filepath.Join(customAG, "brain", "cid-custom", "walkthrough.md")
	_ = os.WriteFile(customDaemon, []byte(`{"csrfToken":"secret"}`), 0o600)
	_ = os.WriteFile(customSettings, []byte(`{}`), 0o600)
	_ = os.WriteFile(customArtifact, []byte("# ok"), 0o600)

	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", customAG)
	resetWorkspaceRootsForTest()
	if !IsSafeReadableFilePath(customArtifact) {
		t.Fatalf("expected custom profile brain artifact %q to be readable", customArtifact)
	}
	if IsSafeReadableFilePath(customDaemon) || IsSafeFilePath(customDaemon) {
		t.Fatalf("expected custom profile daemon file %q to be blocked", customDaemon)
	}
	if IsSafeReadableFilePath(customSettings) || IsSafeFilePath(customSettings) {
		t.Fatalf("expected custom profile settings file %q to be blocked", customSettings)
	}
}

func TestUpstreamLaunchBlockedInStrictProfileModeWithoutExplicitDesktopPath(t *testing.T) {
	t.Setenv("MGY_PROFILE", "work")
	t.Setenv("MULTIGRAVITY_PROFILE", "")
	t.Setenv("MGY_DESKTOP_APP_PATH", "")
	t.Setenv("MULTIGRAVITY_DESKTOP_APP_PATH", "")
	t.Setenv("MGY_ALLOW_REMOTE_LAUNCH", "1")
	launcherDir := t.TempDir()
	t.Cleanup(inspector.SetProfileLauncherSearchDirsForTest([]string{launcherDir}))

	insp := inspector.NewInspector(0)
	p := NewProxy(insp)
	allow := true
	p.SetUpstreamLaunchConfig(UpstreamLaunchConfig{
		AllowRemoteLaunch: &allow,
	})
	desktopLaunched := false
	p.upstreamLaunch.probeDesktopFn = func() inspector.DesktopLaunchCapability {
		return inspector.DesktopLaunchCapability{CanLaunch: true, AppPath: "/Applications/Antigravity.app"}
	}
	p.upstreamLaunch.launchDesktopFn = func(_ inspector.DesktopLaunchOptions) error {
		desktopLaunched = true
		return nil
	}

	capInfo := p.inspectUpstreamLaunchCapability(false)
	if capInfo.CanLaunch || capInfo.Reason != "profile_remote_launch_disabled" {
		t.Fatalf("inspectUpstreamLaunchCapability() = %+v, want CanLaunch=false Reason=profile_remote_launch_disabled", capInfo)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/gateway/upstream/launch", nil)
	p.HandleUpstreamLaunch(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("POST /gateway/upstream/launch status = %d, want 409 (body=%s)", rec.Code, rec.Body.String())
	}
	var resp UpstreamLaunchResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.OK || resp.Code != "profile_remote_launch_disabled" {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if desktopLaunched {
		t.Fatalf("default desktop app must not be launched in strict profile mode without MGY_DESKTOP_APP_PATH")
	}

	// When a profile-specific MGY_DESKTOP_APP_PATH is explicitly configured, remote launch is permitted.
	// On macOS it must be a launcher bundle, never one carrying Google's bundle identifier.
	workLauncher := writeProxyTestBundle(t, launcherDir, "Antigravity work", "local.work.launcher", "")
	t.Setenv("MGY_DESKTOP_APP_PATH", workLauncher)
	capAllowed := p.inspectUpstreamLaunchCapability(false)
	if !capAllowed.CanLaunch || capAllowed.Target != "desktop" {
		t.Fatalf("expected CanLaunch=true with explicit MGY_DESKTOP_APP_PATH, got %+v", capAllowed)
	}

	if runtime.GOOS != "darwin" {
		return
	}
	primary := writeProxyTestBundle(t, t.TempDir(), "Antigravity", inspector.GoogleAntigravityBundleID, "")
	t.Setenv("MGY_DESKTOP_APP_PATH", primary)
	if c := p.inspectUpstreamLaunchCapability(false); c.CanLaunch || c.Reason != "profile_remote_launch_disabled" {
		t.Fatalf("explicit primary Antigravity.app must be refused in strict mode, got %+v", c)
	}

	// Without an explicit path, the unique launcher declaring MGYProfile=work is used; a second one fails closed.
	t.Setenv("MGY_DESKTOP_APP_PATH", "")
	writeProxyTestBundle(t, launcherDir, "Antigravity work 2", "local.work.launcher2", "work")
	if c := p.inspectUpstreamLaunchCapability(false); !c.CanLaunch {
		t.Fatalf("expected discovered MGYProfile launcher to allow launch, got %+v", c)
	}
	writeProxyTestBundle(t, launcherDir, "Antigravity work 3", "local.work.launcher3", "work")
	if c := p.inspectUpstreamLaunchCapability(false); c.CanLaunch || c.Reason != "profile_remote_launch_disabled" {
		t.Fatalf("expected two launchers for one profile to fail closed, got %+v", c)
	}
}

func writeProxyTestBundle(t *testing.T, dir, name, bundleID, profile string) string {
	t.Helper()
	app := filepath.Join(dir, name+".app")
	if err := os.MkdirAll(filepath.Join(app, "Contents"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "<key>CFBundleIdentifier</key><string>" + bundleID + "</string>"
	if profile != "" {
		body += "<key>MGYProfile</key><string>" + profile + "</string>"
	}
	plist := `<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict>` + body + `</dict></plist>`
	if err := os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(plist), 0o644); err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(app)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}
