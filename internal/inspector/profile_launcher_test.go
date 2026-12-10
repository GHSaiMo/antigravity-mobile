package inspector

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"antigravity-mobile/internal/testutil"
)

// writeTestBundle creates <dir>/<name>.app with an XML Info.plist holding the given top-level entries
// (raw plist XML fragments) and returns the bundle path.
func writeTestBundle(t *testing.T, dir, name, dictBody string) string {
	t.Helper()
	app := filepath.Join(dir, name+".app")
	if err := os.MkdirAll(filepath.Join(app, "Contents"), 0o755); err != nil {
		t.Fatal(err)
	}
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
` + dictBody + `
</dict>
</plist>
`
	if err := os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(plist), 0o644); err != nil {
		t.Fatal(err)
	}
	return app
}

func launcherDict(bundleID, profile string) string {
	s := "<key>CFBundleIdentifier</key><string>" + bundleID + "</string>\n<key>CFBundleExecutable</key><string>launch</string>"
	if profile != "" {
		s += "\n<key>MGYProfile</key><string>" + profile + "</string>"
	}
	return s
}

func realDir(t *testing.T) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func useDarwinLauncherRules(t *testing.T, dirs ...string) {
	t.Helper()
	prevOS := profileLauncherGOOS
	profileLauncherGOOS = "darwin"
	restore := SetProfileLauncherSearchDirsForTest(dirs)
	t.Cleanup(func() {
		profileLauncherGOOS = prevOS
		restore()
	})
}

func setStrictProfileEnv(t *testing.T, profile, appPath string) {
	t.Helper()
	t.Setenv("MGY_PROFILE", profile)
	t.Setenv("MULTIGRAVITY_PROFILE", "")
	t.Setenv("MGY_STRICT_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_STRICT_DATA_DIR", "")
	t.Setenv("MGY_DESKTOP_APP_PATH", appPath)
	t.Setenv("MULTIGRAVITY_DESKTOP_APP_PATH", "")
}

func TestParseInfoPlistXML(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		want    appBundleInfo
		wantErr bool
	}{
		{
			name: "launcher",
			body: `<key>CFBundleIdentifier</key><string>local.work.launcher</string>
<key>LSUIElement</key><true/>
<key>CFBundleURLTypes</key><array><dict><key>MGYProfile</key><string>nested-is-ignored</string></dict></array>
<key>MGYProfile</key><string>work</string>`,
			want: appBundleInfo{BundleID: "local.work.launcher", HasProfile: true, ProfileIsString: true, Profile: "work"},
		},
		{
			name: "entity in identifier",
			body: `<key>CFBundleIdentifier</key><string>a&amp;b</string>`,
			want: appBundleInfo{BundleID: "a&b"},
		},
		{
			name: "non-string profile",
			body: `<key>CFBundleIdentifier</key><string>x.y</string><key>MGYProfile</key><integer>1</integer>`,
			want: appBundleInfo{BundleID: "x.y", HasProfile: true},
		},
		{name: "duplicate identifier", body: `<key>CFBundleIdentifier</key><string>x.y</string><key>CFBundleIdentifier</key><string>com.google.antigravity</string>`, wantErr: true},
		{name: "duplicate profile", body: `<key>MGYProfile</key><string>a</string><key>MGYProfile</key><string>b</string>`, wantErr: true},
		{name: "non-string identifier", body: `<key>CFBundleIdentifier</key><array/>`, wantErr: true},
		{name: "dangling key", body: `<key>CFBundleIdentifier</key>`, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := `<?xml version="1.0"?><plist version="1.0"><dict>` + tc.body + `</dict></plist>`
			got, err := parseInfoPlistXML([]byte(data))
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %+v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
	if _, err := parseInfoPlistXML([]byte("not xml")); err == nil {
		t.Fatalf("expected error for garbage input")
	}
}

func TestParseInfoPlistBinaryOnlyConvertsWhenKeyPresent(t *testing.T) {
	prevOS, prevConv := profileLauncherGOOS, plistBinaryToXML
	t.Cleanup(func() { profileLauncherGOOS, plistBinaryToXML = prevOS, prevConv })
	profileLauncherGOOS = "darwin"

	calls := 0
	plistBinaryToXML = func(data []byte) ([]byte, error) {
		calls++
		return []byte(`<plist version="1.0"><dict><key>CFBundleIdentifier</key><string>b.c</string><key>MGYProfile</key><string>work</string></dict></plist>`), nil
	}
	if _, err := parseInfoPlist([]byte("bplist00\x00CFBundleIdentifier"), true); err == nil || calls != 0 {
		t.Fatalf("discovery mode must skip binary plist without MGYProfile without conversion (err=%v calls=%d)", err, calls)
	}
	got, err := parseInfoPlist([]byte("bplist00\x00MGYProfile"), true)
	if err != nil || calls != 1 || got.Profile != "work" || got.BundleID != "b.c" {
		t.Fatalf("binary plist with MGYProfile: got %+v err=%v calls=%d", got, err, calls)
	}
	// Explicit-path mode (requireProfileKey=false) converts binary plists even without MGYProfile.
	plistBinaryToXML = func(data []byte) ([]byte, error) {
		calls++
		return []byte(`<plist version="1.0"><dict><key>CFBundleIdentifier</key><string>local.explicit</string></dict></plist>`), nil
	}
	gotExplicit, err := parseInfoPlist([]byte("bplist00\x00CFBundleIdentifier"), false)
	if err != nil || calls != 2 || gotExplicit.BundleID != "local.explicit" || gotExplicit.HasProfile {
		t.Fatalf("explicit binary plist without MGYProfile: got %+v err=%v calls=%d", gotExplicit, err, calls)
	}
	plistBinaryToXML = func([]byte) ([]byte, error) { return nil, errors.New("boom") }
	if _, err := parseInfoPlist([]byte("bplist00MGYProfile"), true); err == nil {
		t.Fatalf("conversion failure must be an error")
	}
}

func TestDiscoverProfileLaunchers(t *testing.T) {
	userApps, sysApps, outside := realDir(t), realDir(t), realDir(t)
	useDarwinLauncherRules(t, userApps, sysApps)

	work := writeTestBundle(t, userApps, "Antigravity work", launcherDict("local.work.launcher", "work"))
	writeTestBundle(t, userApps, "Antigravity", launcherDict(GoogleAntigravityBundleID, ""))
	writeTestBundle(t, userApps, "Runtime Copy", launcherDict("COM.Google.Antigravity", "work"))
	writeTestBundle(t, userApps, "Padded", launcherDict("local.pad", " work"))
	writeTestBundle(t, userApps, "Bad Name", launcherDict("local.bad", "../work"))
	writeTestBundle(t, userApps, "Int Profile", `<key>CFBundleIdentifier</key><string>local.int</string><key>MGYProfile</key><integer>7</integer>`)
	writeTestBundle(t, userApps, "No Id", `<key>MGYProfile</key><string>work</string>`)
	writeTestBundle(t, filepath.Join(userApps, "Sub"), "Deep", launcherDict("local.deep", "work"))
	writeTestBundle(t, userApps, ".Hidden", launcherDict("local.hidden", "work"))
	personal := writeTestBundle(t, sysApps, "Antigravity personal", launcherDict("local.personal", "personal"))

	// A symlink escaping the scanned directory is skipped.
	evil := writeTestBundle(t, outside, "Evil", launcherDict("local.evil", "work"))
	if err := os.Symlink(evil, filepath.Join(userApps, "Evil.app")); err != nil {
		t.Fatal(err)
	}
	// A bundle whose Info.plist is a symlink is skipped.
	linked := filepath.Join(userApps, "Linked Plist.app", "Contents")
	if err := os.MkdirAll(linked, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(work, "Contents", "Info.plist"), filepath.Join(linked, "Info.plist")); err != nil {
		t.Fatal(err)
	}
	// A symlink to a bundle in the same directory resolves to the same launcher (no duplicate).
	if err := os.Symlink(work, filepath.Join(userApps, "Alias.app")); err != nil {
		t.Fatal(err)
	}
	// A symlink pointing to an in-dir non-.app directory is skipped even if it has an Info.plist.
	nonAppDir := filepath.Join(userApps, "NotAnApp")
	if err := os.MkdirAll(filepath.Join(nonAppDir, "Contents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nonAppDir, "Contents", "Info.plist"), []byte(`<?xml version="1.0"?><plist version="1.0"><dict>`+launcherDict("local.nonapp", "work")+`</dict></plist>`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(nonAppDir, filepath.Join(userApps, "Disguised.app")); err != nil {
		t.Fatal(err)
	}

	got := DiscoverProfileLaunchers()
	want := map[string][]string{"work": {work}, "personal": {personal}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("DiscoverProfileLaunchers() = %v, want %v", got, want)
	}
	if res := ResolveProfileLauncher("work"); res.Path != work || res.Problem != "" {
		t.Fatalf("ResolveProfileLauncher(work) = %+v", res)
	}
	if res := ResolveProfileLauncher("other"); res.Path != "" || res.Problem != LauncherProblemNotFound {
		t.Fatalf("ResolveProfileLauncher(other) = %+v", res)
	}
	if res := ResolveProfileLauncher(""); res.Path != "" || res.Problem != LauncherProblemNoProfile {
		t.Fatalf("ResolveProfileLauncher(\"\") = %+v", res)
	}

	// Two launchers for the same profile fail closed and list both, ~/Applications first.
	stale := writeTestBundle(t, sysApps, "Antigravity work old", launcherDict("local.work.old", "work"))
	res := ResolveProfileLauncher("work")
	if res.Path != "" || res.Problem != LauncherProblemAmbiguous || !reflect.DeepEqual(res.Candidates, []string{work, stale}) {
		t.Fatalf("ambiguous ResolveProfileLauncher(work) = %+v", res)
	}
}

func TestResolveStrictDesktopLaunchTarget(t *testing.T) {
	apps, elsewhere := realDir(t), realDir(t)
	useDarwinLauncherRules(t, apps)

	launcher := writeTestBundle(t, apps, "Antigravity work", launcherDict("local.work.launcher", "work"))
	primary := writeTestBundle(t, elsewhere, "Antigravity", launcherDict(GoogleAntigravityBundleID, ""))
	runtimeCopy := writeTestBundle(t, elsewhere, "Antigravity work runtime", launcherDict(GoogleAntigravityBundleID, ""))
	otherProfile := writeTestBundle(t, elsewhere, "Antigravity personal", launcherDict("local.personal", "personal"))
	undeclared := writeTestBundle(t, elsewhere, "Custom Launcher", launcherDict("local.custom", ""))
	broken := filepath.Join(elsewhere, "Broken.app")
	if err := os.MkdirAll(filepath.Join(broken, "Contents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(broken, "Contents", "Info.plist"), []byte("<plist><dict><key>CFBundleIdentifier"), 0o644); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(primary, "Contents", "MacOS", "Electron")
	if err := os.MkdirAll(filepath.Dir(binary), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binary, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	primaryAlias := filepath.Join(elsewhere, "Innocent.app")
	if err := os.Symlink(primary, primaryAlias); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name, explicit, wantPath, wantProblem string
	}{
		{"auto-discovered", "", launcher, ""},
		{"explicit launcher", launcher, launcher, ""},
		{"explicit launcher with trailing slash and quotes", `"` + launcher + `/"`, launcher, ""},
		{"explicit launcher without MGYProfile", undeclared, undeclared, ""},
		{"primary app", primary, "", LauncherProblemPrimaryBundle},
		{"symlink to primary app", primaryAlias, "", LauncherProblemPrimaryBundle},
		{"runtime copy", runtimeCopy, "", LauncherProblemPrimaryBundle},
		{"executable inside primary", binary, "", LauncherProblemNotAppBundle},
		{"launcher of another profile", otherProfile, "", LauncherProblemProfileMismatch},
		{"unparsable Info.plist", broken, "", LauncherProblemUnreadable},
		{"missing explicit path never falls back to discovery", filepath.Join(elsewhere, "Gone.app"), "", launcherProblemExplicitNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setStrictProfileEnv(t, "work", tc.explicit)
			res := ResolveStrictDesktopLaunchTarget()
			if res.Path != tc.wantPath || res.Problem != tc.wantProblem {
				t.Fatalf("ResolveStrictDesktopLaunchTarget() = %+v, want path=%q problem=%q", res, tc.wantPath, tc.wantProblem)
			}
			if res.Explicit != (tc.explicit != "") {
				t.Fatalf("Explicit = %v, want %v", res.Explicit, tc.explicit != "")
			}
		})
	}

	t.Run("strict data dir without profile cannot auto-discover", func(t *testing.T) {
		setStrictProfileEnv(t, "", "")
		t.Setenv("MGY_STRICT_DATA_DIR", "1")
		if res := ResolveStrictDesktopLaunchTarget(); res.Path != "" || res.Problem != LauncherProblemNoProfile {
			t.Fatalf("got %+v", res)
		}
		t.Setenv("MGY_DESKTOP_APP_PATH", otherProfile)
		if res := ResolveStrictDesktopLaunchTarget(); res.Path != otherProfile {
			t.Fatalf("explicit launcher without an active profile: got %+v", res)
		}
	})

	t.Run("strict probe and launch refuse the primary app", func(t *testing.T) {
		setStrictProfileEnv(t, "work", primary)
		if c := ProbeDesktopLaunchCapability(); c.CanLaunch || c.Reason != LaunchReasonProfileIsolated {
			t.Fatalf("ProbeDesktopLaunchCapability() = %+v", c)
		}
		if err := LaunchDesktopApp(DesktopLaunchOptions{}); !errors.Is(err, ErrDesktopProfileIsolated) {
			t.Fatalf("LaunchDesktopApp() err = %v", err)
		}
	})
}

func TestResolveStrictDesktopLaunchTargetNonDarwinKeepsExplicitRule(t *testing.T) {
	prev := profileLauncherGOOS
	profileLauncherGOOS = "linux"
	t.Cleanup(func() { profileLauncherGOOS = prev })

	setStrictProfileEnv(t, "work", "")
	if res := ResolveStrictDesktopLaunchTarget(); res.Path != "" {
		t.Fatalf("expected no target without explicit path, got %+v", res)
	}
	setStrictProfileEnv(t, "work", "/opt/agy-work/antigravity")
	if res := ResolveStrictDesktopLaunchTarget(); res.Path != "/opt/agy-work/antigravity" || !res.Explicit {
		t.Fatalf("expected explicit path to be kept, got %+v", res)
	}
	if got := DiscoverProfileLaunchers(); len(got) != 0 {
		t.Fatalf("discovery must be a no-op off macOS, got %v", got)
	}
	if res := CheckExplicitProfileLauncher("/Applications/Antigravity.app", "work"); res.Path != "" || res.Problem != LauncherProblemUnsupportedOnOS {
		t.Fatalf("CheckExplicitProfileLauncher off macOS = %+v", res)
	}
}

// enableStrictTargetCacheForTest turns the capability cache back on (the search-dir hook disables it)
// with a controllable clock.
func enableStrictTargetCacheForTest(t *testing.T) *time.Time {
	t.Helper()
	c := &strictLaunchTargetCache
	clock := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	c.mu.Lock()
	prevEnabled, prevNow, prevAt := c.enabled, c.now, c.at
	c.enabled, c.now, c.at = true, func() time.Time { return clock }, time.Time{}
	c.mu.Unlock()
	t.Cleanup(func() {
		c.mu.Lock()
		c.enabled, c.now, c.at = prevEnabled, prevNow, prevAt
		c.mu.Unlock()
	})
	return &clock
}

func TestCachedStrictDesktopLaunchTarget(t *testing.T) {
	apps := realDir(t)
	useDarwinLauncherRules(t, apps)
	clock := enableStrictTargetCacheForTest(t)
	setStrictProfileEnv(t, "work", "")

	if res := CachedStrictDesktopLaunchTarget(); res.Path != "" {
		t.Fatalf("expected no launcher yet, got %+v", res)
	}
	launcher := writeTestBundle(t, apps, "Antigravity work", launcherDict("local.work", "work"))
	if res := CachedStrictDesktopLaunchTarget(); res.Path != "" {
		t.Fatalf("capability answer should be cached within the TTL, got %+v", res)
	}
	if res := ResolveStrictDesktopLaunchTarget(); res.Path != launcher {
		t.Fatalf("uncached resolution must see the new launcher, got %+v", res)
	}
	*clock = clock.Add(strictLaunchTargetCacheTTL)
	if res := CachedStrictDesktopLaunchTarget(); res.Path != launcher {
		t.Fatalf("cache must expire after the TTL, got %+v", res)
	}

	// A different profile or explicit path is a different key.
	setStrictProfileEnv(t, "other", "")
	if res := CachedStrictDesktopLaunchTarget(); res.Path != "" || res.Problem != LauncherProblemNotFound {
		t.Fatalf("profile change must bypass the cached answer, got %+v", res)
	}
}

func TestCheckExplicitProfileLauncherRelativeTildeAndBinaryPlist(t *testing.T) {
	home := realDir(t)
	testutil.SetHome(t, home)
	userApps := filepath.Join(home, "Applications")
	if err := os.MkdirAll(userApps, 0o755); err != nil {
		t.Fatal(err)
	}
	useDarwinLauncherRules(t, userApps)

	// 1. Tilde path (~/) resolves to canonical absolute path.
	tildeLauncher := writeTestBundle(t, userApps, "Antigravity work", launcherDict("local.work.tilde", "work"))
	res := CheckExplicitProfileLauncher(`"~/Applications/Antigravity work.app"`, "work")
	if res.Path != tildeLauncher || res.Problem != "" {
		t.Fatalf("tilde explicit launcher = %+v, want %q", res, tildeLauncher)
	}

	// 2. Relative path (./Antigravity.app) always returns an absolute path, never a bare app name
	// that `open -a` could resolve via LaunchServices to /Applications/Antigravity.app.
	workDir := realDir(t)
	relLauncher := writeTestBundle(t, workDir, "Antigravity", launcherDict("local.rel.launcher", "work"))
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(workDir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	relRes := CheckExplicitProfileLauncher("./Antigravity.app", "work")
	if !filepath.IsAbs(relRes.Path) || relRes.Path != relLauncher || relRes.Problem != "" {
		t.Fatalf("relative explicit launcher = %+v, want absolute %q", relRes, relLauncher)
	}

	// 3. Explicit binary Info.plist without MGYProfile is accepted for non-Google bundle IDs
	// and refused as primary_antigravity_bundle for com.google.antigravity.
	binApp := filepath.Join(workDir, "BinaryLauncher.app")
	if err := os.MkdirAll(filepath.Join(binApp, "Contents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binApp, "Contents", "Info.plist"), []byte("bplist00\x00dummy"), 0o644); err != nil {
		t.Fatal(err)
	}
	prevConv := plistBinaryToXML
	t.Cleanup(func() { plistBinaryToXML = prevConv })

	plistBinaryToXML = func([]byte) ([]byte, error) {
		return []byte(`<plist version="1.0"><dict><key>CFBundleIdentifier</key><string>local.binary.launcher</string></dict></plist>`), nil
	}
	binRes := CheckExplicitProfileLauncher(binApp, "work")
	if binRes.Path != binApp || binRes.Problem != "" {
		t.Fatalf("explicit binary plist launcher without MGYProfile = %+v, want %q", binRes, binApp)
	}

	plistBinaryToXML = func([]byte) ([]byte, error) {
		return []byte(`<plist version="1.0"><dict><key>CFBundleIdentifier</key><string>com.google.antigravity</string></dict></plist>`), nil
	}
	binPrimary := CheckExplicitProfileLauncher(binApp, "work")
	if binPrimary.Path != "" || binPrimary.Problem != LauncherProblemPrimaryBundle {
		t.Fatalf("explicit binary plist with Google ID = %+v, want %q", binPrimary, LauncherProblemPrimaryBundle)
	}
}

func TestSearchDirHookDoesNotLeakCacheAfterRestore(t *testing.T) {
	tempApps := realDir(t)
	prevOS := profileLauncherGOOS
	profileLauncherGOOS = "darwin"
	t.Cleanup(func() { profileLauncherGOOS = prevOS })
	setStrictProfileEnv(t, "work", "")

	restore := SetProfileLauncherSearchDirsForTest([]string{tempApps})
	if res := CachedStrictDesktopLaunchTarget(); res.Path != "" {
		t.Fatalf("expected empty result in empty temp dir, got %+v", res)
	}
	restore()

	strictLaunchTargetCache.mu.Lock()
	cachedAt := strictLaunchTargetCache.at
	strictLaunchTargetCache.mu.Unlock()
	if !cachedAt.IsZero() {
		t.Fatalf("expected cache timestamp cleared after restore, got %v", cachedAt)
	}
}
