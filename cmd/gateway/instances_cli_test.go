package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"
)

func mkdirAllT(t *testing.T, parts ...string) string {
	t.Helper()
	p := filepath.Join(parts...)
	if err := os.MkdirAll(p, 0o700); err != nil {
		t.Fatalf("mkdir %s: %v", p, err)
	}
	return p
}

func writeFileT(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// setupInstancesFixture builds a fake home with:
//   - default gateway (~/.multigravity)
//   - gateway profile "work" (running, persisted port, explicit MGY_ANTIGRAVITY_DATA_DIR in its .env)
//   - gateway profile "orphan" (no ParaGravity profile, no .env binding -> unresolved)
//   - ParaGravity profile "zwe" (Antigravity running, no gateway profile yet)
//   - ParaGravity profile "lab" (profile root only, no Antigravity data dir yet)
func setupInstancesFixture(t *testing.T) (home string, deps instancesDeps, out *bytes.Buffer) {
	t.Helper()
	home = testutil.TempHome(t)
	t.Setenv("PARAGRAVITY_PROFILES_DIR", "")
	t.Setenv("MGY_PROFILE", "")
	t.Setenv("MULTIGRAVITY_PROFILE", "")

	mkdirAllT(t, home, ".multigravity")
	workGW := mkdirAllT(t, home, ".multigravity", "profiles", "work")
	writeFileT(t, filepath.Join(workGW, "profile_port"), "58911\n")
	customAG := mkdirAllT(t, home, "custom-ag")
	writeFileT(t, filepath.Join(workGW, ".env"), "# work profile\nMGY_ANTIGRAVITY_DATA_DIR=\"~/custom-ag\"\n")
	mkdirAllT(t, home, ".multigravity", "profiles", "orphan")
	// Invalid names under either root must be ignored.
	mkdirAllT(t, home, ".multigravity", "profiles", "bad name")
	mkdirAllT(t, home, ".antigravity-profiles", ".hidden")

	zweAG := mkdirAllT(t, home, ".antigravity-profiles", "zwe", "home", ".gemini", "antigravity")
	mkdirAllT(t, home, ".antigravity-profiles", "lab")

	workGWAbs := absCleanPath(workGW)
	zweAGAbs := absCleanPath(zweAG)
	_ = customAG

	out = &bytes.Buffer{}
	deps = instancesDeps{
		stdout:        out,
		stderr:        &bytes.Buffer{},
		now:           func() time.Time { return time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC) },
		activeProfile: func() string { return "work" },
		probeLockHeld: func(dataDir string) (bool, bool) {
			if absCleanPath(dataDir) == workGWAbs {
				return true, true
			}
			return false, false
		},
		readRuntime: func(dataDir string) (*gatewayRuntimeMetadata, bool) {
			if absCleanPath(dataDir) == workGWAbs {
				return &gatewayRuntimeMetadata{PID: 4242, Version: "1.3.4", ListenHost: "0.0.0.0", ListenPort: 58911}, true
			}
			return nil, false
		},
		probeDaemon: func(agDataDir string) inspector.DaemonDirStatus {
			if absCleanPath(agDataDir) == zweAGAbs {
				return inspector.DaemonDirStatus{Running: true, PID: 70048, HTTPSPort: 50001, LSVersion: "2.39.0"}
			}
			return inspector.DaemonDirStatus{}
		},
	}
	return home, deps, out
}

func findInstance(t *testing.T, data cliInstancesData, profile string) cliInstance {
	t.Helper()
	for _, inst := range data.Instances {
		if inst.Profile == profile {
			return inst
		}
	}
	t.Fatalf("instance %q not found in %+v", profile, data.Instances)
	return cliInstance{}
}

func TestCollectInstancesMergesGatewayAndParaGravityProfiles(t *testing.T) {
	home, deps, _ := setupInstancesFixture(t)
	data := collectInstancesData(deps)

	var order []string
	for _, inst := range data.Instances {
		order = append(order, inst.Profile)
	}
	if got, want := strings.Join(order, ","), ",lab,orphan,work,zwe"; got != want {
		t.Fatalf("instance order = %q, want %q", got, want)
	}
	if data.ActiveProfile != "work" || data.ObservedAt != "2026-12-09T10:00:00Z" {
		t.Fatalf("unexpected header: %+v", data)
	}

	def := findInstance(t, data, "")
	if !def.IsDefault || def.Active || def.Gateway.DefaultPort != 58900 || def.Antigravity.Source != "default" {
		t.Fatalf("unexpected default instance: %+v", def)
	}

	work := findInstance(t, data, "work")
	if !work.Active || work.Gateway.State != "running" || work.Gateway.PID != 4242 || work.Gateway.ListenPort != 58911 ||
		work.Gateway.PersistedPort != 58911 || work.Gateway.Version != "1.3.4" {
		t.Fatalf("unexpected work gateway: %+v", work.Gateway)
	}
	if work.Antigravity.Source != "env_file" || work.Antigravity.DataDir != absCleanPath(filepath.Join(home, "custom-ag")) ||
		!work.Antigravity.Exists || work.Antigravity.State != "stopped" {
		t.Fatalf("unexpected work antigravity: %+v", work.Antigravity)
	}
	if len(work.Sources) != 1 || work.Sources[0] != "gateway" || len(work.Warnings) != 0 {
		t.Fatalf("unexpected work sources/warnings: %+v", work)
	}

	zwe := findInstance(t, data, "zwe")
	if zwe.Gateway.Exists || zwe.Gateway.State != "stopped" || zwe.Gateway.DefaultPort != profileDefaultPort("zwe") {
		t.Fatalf("unexpected zwe gateway: %+v", zwe.Gateway)
	}
	if zwe.Antigravity.Source != "paragravity" || zwe.Antigravity.State != "running" || zwe.Antigravity.PID != 70048 ||
		zwe.Antigravity.LSVersion != "2.39.0" {
		t.Fatalf("unexpected zwe antigravity: %+v", zwe.Antigravity)
	}
	if len(zwe.Sources) != 1 || zwe.Sources[0] != "paragravity" {
		t.Fatalf("unexpected zwe sources: %v", zwe.Sources)
	}

	lab := findInstance(t, data, "lab")
	if lab.Antigravity.Exists || lab.Antigravity.Source != "paragravity" ||
		len(lab.Warnings) != 1 || lab.Warnings[0] != instWarnAGMissing {
		t.Fatalf("unexpected lab: %+v", lab)
	}

	orphan := findInstance(t, data, "orphan")
	if orphan.Antigravity.State != "unresolved" || orphan.Antigravity.Source != "none" || orphan.Antigravity.DataDir != "" ||
		len(orphan.Warnings) != 1 || orphan.Warnings[0] != instWarnAGUnresolved {
		t.Fatalf("unexpected orphan: %+v", orphan)
	}
}

func TestCollectInstancesListsActiveProfileBeforeItExists(t *testing.T) {
	_, deps, _ := setupInstancesFixture(t)
	deps.activeProfile = func() string { return "fresh" }
	data := collectInstancesData(deps)
	fresh := findInstance(t, data, "fresh")
	if !fresh.Active || fresh.Gateway.Exists || len(fresh.Sources) != 0 || fresh.Antigravity.State != "unresolved" {
		t.Fatalf("unexpected fresh: %+v", fresh)
	}
}

func TestCollectInstancesNeverUsesProcessEnvBinding(t *testing.T) {
	// The invocation's own MGY_ANTIGRAVITY_DATA_DIR (e.g. loaded from the active profile's .env)
	// must not leak into other instances' rows.
	_, deps, _ := setupInstancesFixture(t)
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "/tmp/leaked-ag")
	data := collectInstancesData(deps)
	for _, inst := range data.Instances {
		if strings.Contains(inst.Antigravity.DataDir, "leaked-ag") {
			t.Fatalf("instance %q picked up process env binding: %+v", inst.Profile, inst.Antigravity)
		}
	}
}

func TestExecuteInstancesCmdJSON(t *testing.T) {
	_, deps, out := setupInstancesFixture(t)
	if code := executeInstancesCmd(nil, globalCLIOptions{JSON: true}, deps); code != 0 {
		t.Fatalf("exit code = %d, output=%s", code, out.String())
	}
	raw := out.String()
	if strings.Count(raw, "\n") != 1 || !strings.HasSuffix(raw, "\n") {
		t.Fatalf("expected exactly one JSON line, got %q", raw)
	}
	var env struct {
		SchemaVersion int              `json:"schema_version"`
		Command       string           `json:"command"`
		OK            bool             `json:"ok"`
		Data          cliInstancesData `json:"data"`
	}
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		t.Fatalf("invalid json: %v (%s)", err, raw)
	}
	if env.SchemaVersion != 1 || env.Command != "instances" || !env.OK || len(env.Data.Instances) != 5 {
		t.Fatalf("unexpected envelope: %+v", env)
	}
	for _, forbidden := range []string{"csrf", "admin_token", "token"} {
		if strings.Contains(strings.ToLower(raw), forbidden) {
			t.Fatalf("instances --json must stay redacted; found %q in %s", forbidden, raw)
		}
	}

	out.Reset()
	if code := executeInstancesCmd([]string{"extra"}, globalCLIOptions{JSON: true}, deps); code != 1 {
		t.Fatalf("expected exit 1 for unexpected args, got %d", code)
	}
	if !strings.Contains(out.String(), `"code":"invalid_args"`) {
		t.Fatalf("expected invalid_args envelope, got %s", out.String())
	}
}

func TestExecuteInstancesCmdHuman(t *testing.T) {
	_, deps, out := setupInstancesFixture(t)
	if code := executeInstancesCmd(nil, globalCLIOptions{}, deps); code != 0 {
		t.Fatalf("exit code = %d", code)
	}
	text := out.String()
	for _, want := range []string{"(default)", "* work", "zwe", instWarnAGUnresolved, "[paragravity]"} {
		if !strings.Contains(text, want) {
			t.Fatalf("human output missing %q:\n%s", want, text)
		}
	}
}

func TestCollectInstanceDefaultEnvMissingWarningAndInvalidProfileFailClosed(t *testing.T) {
	home, deps, _ := setupInstancesFixture(t)
	missingAG := filepath.Join(home, "does-not-exist-ag")
	writeFileT(t, filepath.Join(home, ".multigravity", ".env"), "MGY_ANTIGRAVITY_DATA_DIR="+missingAG+"\n")

	def := collectInstance("", "", deps)
	if def.Antigravity.Source != "env_file" || def.Antigravity.Exists {
		t.Fatalf("unexpected default env_file state: %+v", def.Antigravity)
	}
	if len(def.Warnings) != 1 || def.Warnings[0] != instWarnAGMissing {
		t.Fatalf("expected %q warning for missing default env_file dir, got %v", instWarnAGMissing, def.Warnings)
	}

	bad := collectInstance("../evil", "", deps)
	if bad.Gateway.DataDir != "" || bad.Gateway.Exists || bad.Antigravity.State != "unresolved" {
		t.Fatalf("invalid profile must fail closed without falling back to default data dir: %+v", bad)
	}
}

func TestCollectInstancesLauncherPath(t *testing.T) {
	home, deps, out := setupInstancesFixture(t)
	workGW := filepath.Join(home, ".multigravity", "profiles", "work")
	writeFileT(t, filepath.Join(workGW, ".env"), "MGY_ANTIGRAVITY_DATA_DIR=\"~/custom-ag\"\nMGY_DESKTOP_APP_PATH=\"/Applications/Antigravity.app\"\n")

	discoverCalls := 0
	deps.discoverLaunchers = func() map[string][]string {
		discoverCalls++
		return map[string][]string{
			"zwe":  {"/Applications/Antigravity zwe.app"},
			"lab":  {"/Users/alice/Applications/Antigravity lab.app", "/Applications/Antigravity lab.app"},
			"work": {"/Applications/Antigravity work.app"},
		}
	}
	var checked []string
	deps.checkExplicitLauncher = func(path, profile string) inspector.ProfileLauncherResolution {
		checked = append(checked, profile+"="+path)
		return inspector.ProfileLauncherResolution{Explicit: true, Problem: inspector.LauncherProblemPrimaryBundle}
	}

	data := collectInstancesData(deps)
	if discoverCalls != 1 {
		t.Fatalf("expected one discovery scan for the whole inventory, got %d", discoverCalls)
	}
	if len(checked) != 1 || checked[0] != "work=/Applications/Antigravity.app" {
		t.Fatalf("explicit launcher must be read from the profile's own .env only, got %v", checked)
	}
	if d := findInstance(t, data, ""); d.LauncherPath != "" {
		t.Fatalf("default instance must not report a profile launcher, got %q", d.LauncherPath)
	}
	if z := findInstance(t, data, "zwe"); z.LauncherPath != "/Applications/Antigravity zwe.app" || len(z.Warnings) != 0 {
		t.Fatalf("zwe launcher = %q warnings=%v", z.LauncherPath, z.Warnings)
	}
	// A rejected explicit path never falls back to the discovered launcher.
	if w := findInstance(t, data, "work"); w.LauncherPath != "" || !containsString(w.Warnings, instWarnLauncherRejected) {
		t.Fatalf("work launcher = %q warnings=%v", w.LauncherPath, w.Warnings)
	}
	if l := findInstance(t, data, "lab"); l.LauncherPath != "" || !containsString(l.Warnings, instWarnLauncherAmbiguous) {
		t.Fatalf("lab launcher = %q warnings=%v", l.LauncherPath, l.Warnings)
	}
	if o := findInstance(t, data, "orphan"); o.LauncherPath != "" || containsString(o.Warnings, instWarnLauncherAmbiguous) || containsString(o.Warnings, instWarnLauncherRejected) {
		t.Fatalf("orphan launcher = %q warnings=%v", o.LauncherPath, o.Warnings)
	}

	if code := executeInstancesCmd(nil, globalCLIOptions{JSON: true}, deps); code != 0 {
		t.Fatalf("exit code = %d", code)
	}
	if !strings.Contains(out.String(), `"launcher_path":"/Applications/Antigravity zwe.app"`) || !strings.Contains(out.String(), `"launcher_path":""`) {
		t.Fatalf("expected launcher_path in JSON, got %s", out.String())
	}
	out.Reset()
	if code := executeInstancesCmd(nil, globalCLIOptions{}, deps); code != 0 {
		t.Fatalf("exit code = %d", code)
	}
	if !strings.Contains(out.String(), "launcher: /Applications/Antigravity zwe.app") {
		t.Fatalf("human output missing launcher line:\n%s", out.String())
	}

	// Without launcher support (non-macOS), the field stays empty and no launcher warnings appear.
	deps.discoverLaunchers, deps.checkExplicitLauncher = nil, nil
	for _, inst := range collectInstancesData(deps).Instances {
		if inst.LauncherPath != "" || containsString(inst.Warnings, instWarnLauncherRejected) || containsString(inst.Warnings, instWarnLauncherAmbiguous) {
			t.Fatalf("unexpected launcher data without discovery: %+v", inst)
		}
	}
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
