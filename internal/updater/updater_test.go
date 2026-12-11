package updater

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"1.2.0", "v1.2.0", 0},
		{"v1.2.1", "1.2.0", 1},
		{"1.2.0", "1.2.1", -1},
		{"v1.10.0", "v1.2.9", 1},
		{"v2.0.0", "v1.99.99", 1},
		{"1.2.0", "1.2.0-rc.1", 1},
		{"1.2.0-rc.1", "1.2.0", -1},
		{"1.2.0-rc.2", "1.2.0-rc.1", 1},
		{"1.2.0-rc.10", "1.2.0-rc.2", 1},
		{"1.2.0-beta.1", "1.2.0-alpha.9", 1},
	}
	for _, tc := range tests {
		if got := CompareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestEnsureTag(t *testing.T) {
	tag, err := EnsureTag("1.2.3")
	if err != nil || tag != "v1.2.3" {
		t.Fatalf("EnsureTag(1.2.3) = (%q, %v), want (v1.2.3, nil)", tag, err)
	}
	tag, err = EnsureTag("V1.2.3-rc.1")
	if err != nil || tag != "v1.2.3-rc.1" {
		t.Fatalf("EnsureTag(V1.2.3-rc.1) = (%q, %v), want (v1.2.3-rc.1, nil)", tag, err)
	}
	for _, bad := range []string{"", "../etc", "v1.2.0/foo", "v1.2.0;rm", "v1..2"} {
		if _, err := EnsureTag(bad); err == nil {
			t.Errorf("EnsureTag(%q) expected error, got nil", bad)
		}
	}
}

func TestParseChecksums(t *testing.T) {
	h1 := strings.Repeat("a", 64)
	h2 := strings.Repeat("B", 64)
	content := fmt.Sprintf(`
# comment line
%s  multigravity-darwin-arm64.tar.gz
%s *./multigravity-windows-amd64.zip
not-a-hash  broken.tar.gz
shortline
`, h1, h2)

	got := ParseChecksums(strings.NewReader(content))
	if len(got) != 2 {
		t.Fatalf("ParseChecksums got %d entries, want 2: %+v", len(got), got)
	}
	if got["multigravity-darwin-arm64.tar.gz"] != h1 {
		t.Errorf("unexpected darwin hash: %q", got["multigravity-darwin-arm64.tar.gz"])
	}
	if got["multigravity-windows-amd64.zip"] != strings.ToLower(h2) {
		t.Errorf("unexpected windows hash: %q", got["multigravity-windows-amd64.zip"])
	}
}

func TestAssetCandidates(t *testing.T) {
	c, err := AssetCandidates("darwin", "arm64")
	if err != nil || len(c) != 2 || c[0] != "multigravity-darwin-arm64.tar.gz" || c[1] != "multigravity-darwin-universal.tar.gz" {
		t.Fatalf("darwin/arm64 candidates = %v, %v", c, err)
	}
	c, err = AssetCandidates("linux", "amd64")
	if err != nil || len(c) != 1 || c[0] != "multigravity-linux-amd64.tar.gz" {
		t.Fatalf("linux/amd64 candidates = %v, %v", c, err)
	}
	c, err = AssetCandidates("windows", "arm64")
	if err != nil || len(c) != 1 || c[0] != "multigravity-windows-amd64.zip" {
		t.Fatalf("windows/arm64 candidates = %v, %v", c, err)
	}
	if _, err := AssetCandidates("plan9", "amd64"); err == nil {
		t.Errorf("expected error for unsupported OS")
	}
}

func TestFetchLatestTag_RedirectAndAPIFallback(t *testing.T) {
	// 1. Redirect works
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/org/repo/releases/latest" {
			http.Redirect(w, r, "https://github.com/org/repo/releases/tag/v1.3.0", http.StatusFound)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	tag, err := FetchLatestTag(context.Background(), Options{
		Repo:              "org/repo",
		GitHubBaseURL:     srv.URL,
		APIBaseURL:        srv.URL,
		MirrorPrefixes:    []string{},
		HTTPClientFactory: func(_ string, timeout time.Duration) *http.Client { return srv.Client() },
	})
	if err != nil || tag != "v1.3.0" {
		t.Fatalf("FetchLatestTag via redirect = (%q, %v), want (v1.3.0, nil)", tag, err)
	}

	// 2. Redirect fails -> falls back to GitHub API
	srvAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/org/repo/releases/latest" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"tag_name":"v1.4.2"}`))
			return
		}
		http.Error(w, "boom", http.StatusBadGateway)
	}))
	defer srvAPI.Close()

	tag, err = FetchLatestTag(context.Background(), Options{
		Repo:              "org/repo",
		GitHubBaseURL:     srvAPI.URL,
		APIBaseURL:        srvAPI.URL,
		MirrorPrefixes:    []string{},
		HTTPClientFactory: func(_ string, timeout time.Duration) *http.Client { return srvAPI.Client() },
	})
	if err != nil || tag != "v1.4.2" {
		t.Fatalf("FetchLatestTag via API fallback = (%q, %v), want (v1.4.2, nil)", tag, err)
	}
}

func makeTarGz(t *testing.T, filename string, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gzw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gzw)
	hdr := &tar.Header{
		Name: filename,
		Mode: 0755,
		Size: int64(len(content)),
	}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatalf("tar write header: %v", err)
	}
	if _, err := tw.Write(content); err != nil {
		t.Fatalf("tar write content: %v", err)
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("tar close: %v", err)
	}
	if err := gzw.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}
	return buf.Bytes()
}

func makeZip(t *testing.T, filename string, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(filename)
	if err != nil {
		t.Fatalf("zip create: %v", err)
	}
	if _, err := w.Write(content); err != nil {
		t.Fatalf("zip write: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func TestRun_TarGzUpdateWithChecksumAndSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script executable verification is Unix-only")
	}
	// Explicitly enable mirror-first so this test deterministically exercises mirror-tamper fallback across locales/proxies.
	t.Setenv("MGY_USE_MIRROR", "1")

	tmpDir := t.TempDir()
	realBin := filepath.Join(tmpDir, "real-mgy")
	linkBin := filepath.Join(tmpDir, "link-mgy")
	if err := os.WriteFile(realBin, []byte("#!/bin/sh\necho 'Multigravity (mgy) 1.2.0'\n"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realBin, linkBin); err != nil {
		t.Fatal(err)
	}

	newScript := []byte("#!/bin/sh\necho 'Multigravity (mgy) 1.3.0'\n")
	goodArchive := makeTarGz(t, "mgy", newScript)
	badArchive := makeTarGz(t, "mgy", []byte("#!/bin/sh\necho 'tampered'\n"))

	assets, err := AssetCandidates(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		t.Fatalf("AssetCandidates: %v", err)
	}
	assetName := assets[0]
	checksumLine := fmt.Sprintf("%s  %s\n", sha256Hex(goodArchive), assetName)

	// Serve tampered archive on /mirror/... and good archive on official path.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/org/repo/releases/latest":
			http.Redirect(w, r, "/org/repo/releases/tag/v1.3.0", http.StatusFound)
		case r.URL.Path == "/org/repo/releases/download/v1.3.0/checksums.txt":
			_, _ = w.Write([]byte(checksumLine))
		case strings.HasPrefix(r.URL.Path, "/mirror/") && strings.HasSuffix(r.URL.Path, "/"+assetName):
			_, _ = w.Write(badArchive)
		case r.URL.Path == "/org/repo/releases/download/v1.3.0/"+assetName:
			_, _ = w.Write(goodArchive)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	var out bytes.Buffer
	res, err := Run(context.Background(), Options{
		CurrentVersion:    "1.2.0",
		Repo:              "org/repo",
		TargetPath:        linkBin,
		Out:               &out,
		GitHubBaseURL:     srv.URL,
		APIBaseURL:        srv.URL,
		MirrorPrefixes:    []string{srv.URL + "/mirror/"},
		HTTPClientFactory: func(_ string, _ time.Duration) *http.Client { return srv.Client() },
		SkipDarwinSign:    true,
	})
	if err != nil {
		t.Fatalf("Run failed: %v\noutput:\n%s", err, out.String())
	}
	if !res.Updated || !res.ChecksumVerified || res.LatestVersion != "1.3.0" {
		t.Fatalf("unexpected result: %+v", res)
	}
	// Symlink must be resolved and real binary updated in place.
	gotBytes, err := os.ReadFile(realBin)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotBytes) != string(newScript) {
		t.Fatalf("real binary not updated: got %q", string(gotBytes))
	}
	// Verify mirror tamper warning appeared and fallback succeeded.
	if !strings.Contains(out.String(), "SHA-256 mismatch") && !strings.Contains(out.String(), "SHA-256 校验不匹配") {
		t.Errorf("expected checksum mismatch fallback notice, got:\n%s", out.String())
	}
}

func TestInspectSelfUpdateCapabilityForLang_FourLocales(t *testing.T) {
	fakeBin := filepath.Join(t.TempDir(), "mgy")
	for _, tc := range []struct {
		lang      string
		wantDev   string
		wantGoRun string
	}{
		{"zh", "开发版", "临时编译"},
		{"ja", "開発ビルド", "一時ビルド"},
		{"tr", "Geliştirme derlemesi", "Geçici derleme"},
		{"ru", "сборка для разработки", "временной сборки"},
		{"es", "compilación de desarrollo", "compilación temporal"},
		{"de", "Entwicklungs-Build", "temporären Build"},
		{"fr", "Compilation de développement", "compilation temporaire"},
		{"id", "build pengembangan", "build sementara"},
		{"in-ID", "build pengembangan", "build sementara"},
		{"th", "บิลด์สำหรับนักพัฒนา", "บิลด์ชั่วคราว"},
		{"it-IT", "build di sviluppo", "build temporanea"},
		{"pl-PL", "kompilację deweloperską", "tymczasowej kompilacji"},
		{"ar-SA", "بناء تطويري", "بناء مؤقت"},
		{"uk-UA", "збірку для розробки", "тимчасової збірки"},
		{"he-IL", "מבניית פיתוח", "מבנייה זמנית"},
		{"iw-IL", "מבניית פיתוח", "מבנייה זמנית"},
		{"ms-MY", "binaan pembangunan", "binaan sementara"},
		{"en", "development build", "temporary build"},
		{"nl-NL", "development build", "temporary build"},
	} {
		capDev := InspectSelfUpdateCapabilityForLang(fakeBin, "dev", tc.lang)
		if capDev.CanUpdate || !strings.Contains(capDev.Reason, tc.wantDev) {
			t.Errorf("InspectSelfUpdateCapabilityForLang(fakeBin, dev, %q) = %+v, want %q", tc.lang, capDev, tc.wantDev)
		}
		capRun := InspectSelfUpdateCapabilityForLang("/tmp/go-build123/mgy", "1.2.8", tc.lang)
		if capRun.CanUpdate || !strings.Contains(capRun.Reason, tc.wantGoRun) {
			t.Errorf("InspectSelfUpdateCapabilityForLang(go-build, %q) = %+v, want %q", tc.lang, capRun, tc.wantGoRun)
		}
		capBrew := InspectSelfUpdateCapabilityForLang("/opt/homebrew/Cellar/mgy/1.3.0/bin/mgy", "1.3.0", tc.lang)
		if capBrew.CanUpdate || !strings.Contains(capBrew.Reason, "brew upgrade mgy") {
			t.Errorf("InspectSelfUpdateCapabilityForLang(Cellar, %q) = %+v, want brew upgrade mgy", tc.lang, capBrew)
		}
	}
}

func TestIsHomebrewManagedPath_AndSymlinkRegression(t *testing.T) {
	cases := []struct {
		name string
		path string
		want bool
	}{
		{name: "empty", path: "", want: false},
		{name: "apple silicon cellar", path: "/opt/homebrew/Cellar/mgy/1.3.0/bin/mgy", want: true},
		{name: "intel mac cellar", path: "/usr/local/Cellar/mgy/1.3.0/bin/mgy", want: true},
		{name: "linuxbrew cellar", path: "/home/linuxbrew/.linuxbrew/Cellar/mgy/1.3.0/bin/mgy", want: true},
		{name: "apple silicon opt", path: "/opt/homebrew/opt/mgy/bin/mgy", want: true},
		{name: "linuxbrew opt", path: "/home/linuxbrew/.linuxbrew/opt/mgy/bin/mgy", want: true},
		{name: "standalone local bin", path: "/Users/alice/.local/bin/mgy", want: false},
		{name: "standalone usr local bin", path: "/usr/local/bin/mgy", want: false},
		{name: "unresolved opt homebrew bin without cellar", path: "/opt/homebrew/bin/mgy", want: false},
	}
	for _, tc := range cases {
		if got := IsHomebrewManagedPath(tc.path); got != tc.want {
			t.Errorf("%s: IsHomebrewManagedPath(%q) = %v, want %v", tc.name, tc.path, got, tc.want)
		}
	}

	// Regression: install.sh symlinks /opt/homebrew/bin/mgy -> ~/.local/bin/mgy.
	// InspectSelfUpdateCapabilityForLang resolves symlinks first and must allow in-place updates.
	tmp := t.TempDir()
	localBinDir := filepath.Join(tmp, ".local", "bin")
	fakeBrewBinDir := filepath.Join(tmp, "opt", "homebrew", "bin")
	if err := os.MkdirAll(localBinDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(fakeBrewBinDir, 0755); err != nil {
		t.Fatal(err)
	}
	realBin := filepath.Join(localBinDir, "mgy")
	if err := os.WriteFile(realBin, []byte("bin"), 0755); err != nil {
		t.Fatal(err)
	}
	symlinkBin := filepath.Join(fakeBrewBinDir, "mgy")
	if err := os.Symlink(realBin, symlinkBin); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}
	capStandalone := InspectSelfUpdateCapabilityForLang(symlinkBin, "1.3.0", "en")
	if !capStandalone.CanUpdate {
		t.Fatalf("standalone binary symlinked from homebrew/bin should remain self-updatable, got %+v", capStandalone)
	}

	// Real Homebrew symlink: <tmp>/opt/homebrew/bin/mgy-brew -> <tmp>/opt/homebrew/Cellar/mgy/1.3.0/bin/mgy.
	cellarBinDir := filepath.Join(tmp, "opt", "homebrew", "Cellar", "mgy", "1.3.0", "bin")
	if err := os.MkdirAll(cellarBinDir, 0755); err != nil {
		t.Fatal(err)
	}
	cellarBin := filepath.Join(cellarBinDir, "mgy")
	if err := os.WriteFile(cellarBin, []byte("bin"), 0755); err != nil {
		t.Fatal(err)
	}
	brewSymlink := filepath.Join(fakeBrewBinDir, "mgy-brew")
	if err := os.Symlink(cellarBin, brewSymlink); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}
	capBrew := InspectSelfUpdateCapabilityForLang(brewSymlink, "1.3.0", "en")
	if capBrew.CanUpdate || !strings.Contains(capBrew.Reason, "brew upgrade mgy") {
		t.Fatalf("Cellar-backed symlink should be detected as Homebrew-managed, got %+v", capBrew)
	}
}

func TestIsWinGetManagedPath(t *testing.T) {
	cases := []struct {
		name string
		path string
		want bool
	}{
		{name: "empty", path: "", want: false},
		{name: "windows winget packages", path: `C:\Users\alice\AppData\Local\Microsoft\WinGet\Packages\GHSaiMo.Multigravity_Microsoft.Winget.Source_8wekyb3d8bbwe\mgy.exe`, want: true},
		{name: "windows winget links", path: `C:\Users\alice\AppData\Local\Microsoft\WinGet\Links\mgy.exe`, want: true},
		{name: "unix style winget packages", path: "/tmp/Microsoft/WinGet/Packages/GHSaiMo.Multigravity/mgy.exe", want: true},
		{name: "standalone windows install", path: `C:\Users\alice\.local\bin\mgy.exe`, want: false},
	}
	for _, tc := range cases {
		if got := IsWinGetManagedPath(tc.path); got != tc.want {
			t.Errorf("%s: IsWinGetManagedPath(%q) = %v, want %v", tc.name, tc.path, got, tc.want)
		}
	}

	tmp := t.TempDir()
	wingetDir := filepath.Join(tmp, "Microsoft", "WinGet", "Packages", "GHSaiMo.Multigravity_Microsoft.Winget.Source_8wekyb3d8bbwe")
	if err := os.MkdirAll(wingetDir, 0755); err != nil {
		t.Fatal(err)
	}
	wingetBin := filepath.Join(wingetDir, "mgy.exe")
	if err := os.WriteFile(wingetBin, []byte("bin"), 0755); err != nil {
		t.Fatal(err)
	}
	capWG := InspectSelfUpdateCapabilityForLang(wingetBin, "1.3.0", "en")
	if capWG.CanUpdate || !strings.Contains(capWG.Reason, "winget upgrade GHSaiMo.Multigravity") {
		t.Fatalf("WinGet-managed binary should block in-place update with winget guidance, got %+v", capWG)
	}
}

func TestRun_CheckOnlyAndFailClosedWithoutOfficialChecksums(t *testing.T) {
	tmpDir := t.TempDir()
	targetBin := filepath.Join(tmpDir, "mgy")
	if err := os.WriteFile(targetBin, []byte("old"), 0755); err != nil {
		t.Fatal(err)
	}

	archive := makeTarGz(t, "mgy", []byte("new-binary-bytes"))
	fakeChecksumLine := fmt.Sprintf("%s  multigravity-linux-amd64.tar.gz\n", sha256Hex(archive))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/org/repo/releases/latest":
			http.Redirect(w, r, "/org/repo/releases/tag/v1.2.0", http.StatusFound)
		case "/org/repo/releases/download/v1.2.0/multigravity-linux-amd64.tar.gz":
			_, _ = w.Write(archive)
		default:
			// Simulate compromised mirror trying to serve checksums.txt when official GitHub returns 404.
			if strings.HasPrefix(r.URL.Path, "/mirror/") && strings.HasSuffix(r.URL.Path, "/checksums.txt") {
				_, _ = w.Write([]byte(fakeChecksumLine))
				return
			}
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	baseOpts := Options{
		CurrentVersion:    "1.2.0",
		Repo:              "org/repo",
		GOOS:              "linux",
		GOARCH:            "amd64",
		TargetPath:        targetBin,
		Out:               &bytes.Buffer{},
		GitHubBaseURL:     srv.URL,
		APIBaseURL:        srv.URL,
		MirrorPrefixes:    []string{srv.URL + "/mirror/"},
		HTTPClientFactory: func(_ string, _ time.Duration) *http.Client { return srv.Client() },
		SkipVerifyExec:    true,
		SkipDarwinSign:    true,
	}

	// 1. CheckOnly on same version -> UpToDate, not Updated
	opts := baseOpts
	opts.CheckOnly = true
	res, err := Run(context.Background(), opts)
	if err != nil || !res.UpToDate || res.Updated {
		t.Fatalf("CheckOnly same version: res=%+v err=%v", res, err)
	}

	// 2. Normal Run on same version -> UpToDate no-op
	res, err = Run(context.Background(), baseOpts)
	if err != nil || !res.UpToDate || res.Updated {
		t.Fatalf("Normal same version: res=%+v err=%v", res, err)
	}

	// 3. Force Run without official checksums.txt (even if mirror has one) -> MUST fail closed (HIGH-02)
	opts = baseOpts
	opts.Force = true
	if _, err := Run(context.Background(), opts); err == nil {
		t.Fatalf("expected Force run without official checksums.txt to fail closed, got nil")
	}
	got, _ := os.ReadFile(targetBin)
	if string(got) != "old" {
		t.Fatalf("binary must remain untouched on checksum failure, got %q", string(got))
	}
}

func TestRun_WindowsZipUpdate(t *testing.T) {
	tmpDir := t.TempDir()
	targetBin := filepath.Join(tmpDir, "mgy.exe")
	if err := os.WriteFile(targetBin, []byte("old-exe"), 0755); err != nil {
		t.Fatal(err)
	}

	winZip := makeZip(t, "mgy.exe", []byte("new-windows-exe"))
	winChecksum := fmt.Sprintf("%s  multigravity-windows-amd64.zip\n", sha256Hex(winZip))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/org/repo/releases/download/v1.2.1/checksums.txt":
			_, _ = w.Write([]byte(winChecksum))
		case "/org/repo/releases/download/v1.2.1/multigravity-windows-amd64.zip":
			_, _ = w.Write(winZip)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	res, err := Run(context.Background(), Options{
		CurrentVersion:    "1.2.0",
		TargetVersion:     "v1.2.1",
		Repo:              "org/repo",
		GOOS:              "windows",
		GOARCH:            "amd64",
		TargetPath:        targetBin,
		Out:               &bytes.Buffer{},
		GitHubBaseURL:     srv.URL,
		APIBaseURL:        srv.URL,
		MirrorPrefixes:    []string{},
		HTTPClientFactory: func(_ string, _ time.Duration) *http.Client { return srv.Client() },
		SkipVerifyExec:    true,
		SkipDarwinSign:    true,
	})
	if err != nil {
		t.Fatalf("Windows zip update failed: %v", err)
	}
	if !res.Updated || res.AssetName != "multigravity-windows-amd64.zip" {
		t.Fatalf("unexpected result: %+v", res)
	}
	got, err := os.ReadFile(targetBin)
	if err != nil || string(got) != "new-windows-exe" {
		t.Fatalf("windows binary = %q, err=%v", string(got), err)
	}
}

func TestBackgroundUpdateCheckCache(t *testing.T) {
	tmpDir := t.TempDir()
	cachePath := filepath.Join(tmpDir, "update_check.json")
	baseNow := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)

	calls := 0
	fetch := func(_ context.Context) (string, error) {
		calls++
		return "v1.3.0", nil
	}

	// 1. Cache miss -> fetches and reports update
	tag, hasUpdate := checkForUpdateWithCache(context.Background(), "1.2.0", cachePath, baseNow, fetch)
	if !hasUpdate || tag != "v1.3.0" || calls != 1 {
		t.Fatalf("first check: tag=%q hasUpdate=%v calls=%d", tag, hasUpdate, calls)
	}

	// 2. Cache hit within 12h -> no fetch, still reports update for old version
	tag, hasUpdate = checkForUpdateWithCache(context.Background(), "1.2.0", cachePath, baseNow.Add(2*time.Hour), fetch)
	if !hasUpdate || tag != "v1.3.0" || calls != 1 {
		t.Fatalf("cached check (old ver): tag=%q hasUpdate=%v calls=%d", tag, hasUpdate, calls)
	}

	// 3. Cache hit after user upgraded -> no fetch, no update
	tag, hasUpdate = checkForUpdateWithCache(context.Background(), "1.3.0", cachePath, baseNow.Add(3*time.Hour), fetch)
	if hasUpdate || tag != "v1.3.0" || calls != 1 {
		t.Fatalf("cached check (new ver): tag=%q hasUpdate=%v calls=%d", tag, hasUpdate, calls)
	}

	// 4. Expired cache (>12h) -> fetches again
	tag, hasUpdate = checkForUpdateWithCache(context.Background(), "1.3.0", cachePath, baseNow.Add(13*time.Hour), fetch)
	if hasUpdate || tag != "v1.3.0" || calls != 2 {
		t.Fatalf("expired check: tag=%q hasUpdate=%v calls=%d", tag, hasUpdate, calls)
	}
}

func TestIsBackgroundCheckDisabled(t *testing.T) {
	t.Setenv("MULTIGRAVITY_NO_UPDATE_CHECK", "")
	t.Setenv("MULTIGRAVITY_UPDATE_CHECK", "")
	if IsBackgroundCheckDisabled() {
		t.Errorf("expected enabled by default")
	}

	t.Setenv("MULTIGRAVITY_UPDATE_CHECK", "0")
	if !IsBackgroundCheckDisabled() {
		t.Errorf("expected disabled when MULTIGRAVITY_UPDATE_CHECK=0")
	}

	t.Setenv("MULTIGRAVITY_UPDATE_CHECK", "")
	t.Setenv("MULTIGRAVITY_NO_UPDATE_CHECK", "1")
	if !IsBackgroundCheckDisabled() {
		t.Errorf("expected disabled when MULTIGRAVITY_NO_UPDATE_CHECK=1")
	}
}

func TestFetchChecksums_FallbackToOfficialReleaseAPIDigest(t *testing.T) {
	origBackoff := checksumsRetryBackoff
	checksumsRetryBackoff = time.Millisecond
	t.Cleanup(func() { checksumsRetryBackoff = origBackoff })

	winZip := makeZip(t, "mgy.exe", []byte("new-windows-exe-via-api-digest"))
	winHash := sha256Hex(winZip)

	var mu sync.Mutex
	checksumHits := 0
	apiHits := 0

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/org/repo/releases/download/v1.3.0/checksums.txt":
			mu.Lock()
			checksumHits++
			mu.Unlock()
			http.Error(w, "cdn timeout simulation", http.StatusGatewayTimeout)
		case "/repos/org/repo/releases/tags/v1.3.0":
			mu.Lock()
			apiHits++
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{
				"tag_name": "v1.3.0",
				"assets": [
					{"name": "multigravity-windows-amd64.zip", "digest": "sha256:%s"},
					{"name": "ignored-no-digest.zip", "digest": ""},
					{"name": "ignored-bad-algo.zip", "digest": "md5:123456"}
				]
			}`, strings.ToUpper(winHash))
		case "/org/repo/releases/download/v1.3.0/multigravity-windows-amd64.zip":
			_, _ = w.Write(winZip)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	tmpDir := t.TempDir()
	targetBin := filepath.Join(tmpDir, "mgy.exe")
	if err := os.WriteFile(targetBin, []byte("old-exe"), 0755); err != nil {
		t.Fatal(err)
	}

	res, err := Run(context.Background(), Options{
		CurrentVersion:    "1.2.7",
		TargetVersion:     "v1.3.0",
		Repo:              "org/repo",
		GOOS:              "windows",
		GOARCH:            "amd64",
		TargetPath:        targetBin,
		Out:               &bytes.Buffer{},
		GitHubBaseURL:     srv.URL,
		APIBaseURL:        srv.URL,
		MirrorPrefixes:    []string{},
		HTTPClientFactory: func(_ string, _ time.Duration) *http.Client { return srv.Client() },
		SkipVerifyExec:    true,
		SkipDarwinSign:    true,
	})
	if err != nil {
		t.Fatalf("Run with official API digest fallback failed: %v", err)
	}
	if !res.Updated || !res.ChecksumVerified || res.LatestVersion != "1.3.0" {
		t.Fatalf("unexpected result: %+v", res)
	}
	if checksumHits != 1 || apiHits != 1 {
		t.Fatalf("expected 1 checksums.txt attempt + 1 API fallback, got checksumHits=%d apiHits=%d", checksumHits, apiHits)
	}
	got, err := os.ReadFile(targetBin)
	if err != nil || string(got) != "new-windows-exe-via-api-digest" {
		t.Fatalf("updated binary = %q, err=%v", string(got), err)
	}
}

func TestFetchChecksums_RetryChecksumsWhenAPIRateLimited(t *testing.T) {
	origBackoff := checksumsRetryBackoff
	checksumsRetryBackoff = time.Millisecond
	t.Cleanup(func() { checksumsRetryBackoff = origBackoff })

	wantHash := strings.Repeat("c", 64)
	var mu sync.Mutex
	checksumHits := 0
	apiHits := 0
	var seenTimeouts []time.Duration

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/org/repo/releases/download/v1.3.0/checksums.txt":
			mu.Lock()
			checksumHits++
			hit := checksumHits
			mu.Unlock()
			if hit == 1 {
				http.Error(w, "temporary error", http.StatusServiceUnavailable)
				return
			}
			_, _ = fmt.Fprintf(w, "%s  multigravity-windows-amd64.zip\n", wantHash)
		case "/repos/org/repo/releases/tags/v1.3.0":
			mu.Lock()
			apiHits++
			mu.Unlock()
			http.Error(w, "rate limited", http.StatusForbidden)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	sums, ok, err := FetchChecksums(context.Background(), "v1.3.0", Options{
		Repo:          "org/repo",
		GitHubBaseURL: srv.URL,
		APIBaseURL:    srv.URL,
		HTTPClientFactory: func(_ string, timeout time.Duration) *http.Client {
			mu.Lock()
			seenTimeouts = append(seenTimeouts, timeout)
			mu.Unlock()
			return srv.Client()
		},
	})
	if err != nil || !ok || sums["multigravity-windows-amd64.zip"] != wantHash {
		t.Fatalf("FetchChecksums retry = (%v, %v, %v), want hash %s", sums, ok, err, wantHash)
	}
	if checksumHits != 2 || apiHits != 1 {
		t.Fatalf("expected 2 checksum attempts and 1 API fallback, got checksumHits=%d apiHits=%d", checksumHits, apiHits)
	}
	if len(seenTimeouts) != 3 || seenTimeouts[0] != checksumsPrimaryTimeout || seenTimeouts[1] != checksumsAPITimeout || seenTimeouts[2] != checksumsRetryTimeout {
		t.Fatalf("unexpected timeouts: %v", seenTimeouts)
	}
}

func TestFetchChecksums_RejectsReleaseAPITagMismatch(t *testing.T) {
	origBackoff := checksumsRetryBackoff
	checksumsRetryBackoff = time.Millisecond
	t.Cleanup(func() { checksumsRetryBackoff = origBackoff })

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/org/repo/releases/tags/v1.3.0" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"tag_name":"v1.2.9","assets":[{"name":"multigravity-windows-amd64.zip","digest":"sha256:%s"}]}`, strings.Repeat("a", 64))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	if _, ok, err := FetchChecksums(context.Background(), "v1.3.0", Options{
		Repo:              "org/repo",
		GitHubBaseURL:     srv.URL,
		APIBaseURL:        srv.URL,
		HTTPClientFactory: func(_ string, _ time.Duration) *http.Client { return srv.Client() },
	}); err == nil || ok {
		t.Fatalf("expected tag mismatch to fail closed, got ok=%v err=%v", ok, err)
	}
}

func TestEnforceHTTPSRedirectAndSanitizeHTTPError(t *testing.T) {
	httpsReq, _ := http.NewRequest(http.MethodGet, "https://release-assets.githubusercontent.com/asset/1", nil)
	if err := enforceHTTPSRedirect(httpsReq, nil); err != nil {
		t.Fatalf("expected https redirect allowed, got %v", err)
	}
	httpReq, _ := http.NewRequest(http.MethodGet, "http://downgrade.example/checksums.txt", nil)
	if err := enforceHTTPSRedirect(httpReq, nil); err == nil {
		t.Fatalf("expected plaintext http redirect to be rejected")
	}
	for _, badRedirect := range []string{
		"https://127.0.0.1/secret",
		"https://[::1]/secret",
		"https://[::ffff:127.0.0.1]/secret",
		"https://10.0.0.5/internal",
		"https://172.16.0.1/internal",
		"https://192.168.1.1/internal",
		"https://169.254.169.254/latest/meta-data/",
		"https://[fe80::1]/link-local",
		"https://[fc00::1]/ula",
		"https://0.0.0.0/unspec",
		"https://localhost/admin",
		"https://sub.localhost./admin",
		"https://printer.local/status",
	} {
		req, err := http.NewRequest(http.MethodGet, badRedirect, nil)
		if err != nil {
			t.Fatalf("NewRequest(%q): %v", badRedirect, err)
		}
		if err := enforceHTTPSRedirect(req, nil); err == nil {
			t.Errorf("expected redirect to %q to be rejected", badRedirect)
		}
	}

	rawErr := &url.Error{
		Op:  "Get",
		URL: "https://release-assets.githubusercontent.com/github-production-release-asset/123/abc?sp=r&jwt=very-secret-token",
		Err: context.DeadlineExceeded,
	}
	sanitized := sanitizeHTTPError(rawErr)
	if !errors.Is(sanitized, context.DeadlineExceeded) {
		t.Fatalf("sanitized error must unwrap to DeadlineExceeded, got %v", sanitized)
	}
	if strings.Contains(sanitized.Error(), "jwt=") || strings.Contains(sanitized.Error(), "very-secret-token") {
		t.Fatalf("sanitized error leaked query string: %v", sanitized)
	}
	if !strings.Contains(sanitized.Error(), "https://release-assets.githubusercontent.com/github-production-release-asset/123/abc") {
		t.Fatalf("sanitized error dropped host/path: %v", sanitized)
	}
}

func TestIsNetworkError(t *testing.T) {
	if IsNetworkError(nil) {
		t.Fatal("nil must not be classified as network error")
	}
	if IsNetworkError(errors.New("permission denied")) {
		t.Fatal("plain local error must not be classified as network error")
	}
	if !IsNetworkError(context.DeadlineExceeded) {
		t.Fatal("DeadlineExceeded must be classified as network error")
	}
	if !IsNetworkError(wrapNetworkError(errors.New("fetch failed"))) {
		t.Fatal("wrapped networkError must be classified as network error")
	}

	// Verify Run classifies invalid version format as non-network, while checksum fetch failure is network.
	if _, err := Run(context.Background(), Options{TargetVersion: "../bad", Out: &bytes.Buffer{}}); err == nil || IsNetworkError(err) {
		t.Fatalf("invalid version format should be non-network error, got %v", err)
	}

	origBackoff := checksumsRetryBackoff
	checksumsRetryBackoff = time.Millisecond
	t.Cleanup(func() { checksumsRetryBackoff = origBackoff })

	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	tmpBin := filepath.Join(t.TempDir(), "mgy")
	if err := os.WriteFile(tmpBin, []byte("old"), 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(context.Background(), Options{
		CurrentVersion:    "1.2.7",
		TargetVersion:     "v1.3.0",
		Repo:              "org/repo",
		GOOS:              "linux",
		GOARCH:            "amd64",
		TargetPath:        tmpBin,
		Out:               &bytes.Buffer{},
		GitHubBaseURL:     srv.URL,
		APIBaseURL:        srv.URL,
		HTTPClientFactory: func(_ string, _ time.Duration) *http.Client { return srv.Client() },
	}); err == nil || !IsNetworkError(err) {
		t.Fatalf("checksum fetch failure should be classified as network error, got %v", err)
	}
}

func TestFetchLatestBetaTag_VersionFileAndAPIFallback(t *testing.T) {
	// 1. Primary: version.txt on rolling `beta` release
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/org/repo/releases/download/beta/version.txt" {
			_, _ = w.Write([]byte("v1.3.3-beta.1\n"))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	tag, err := FetchLatestBetaTag(context.Background(), Options{
		Repo:              "org/repo",
		GitHubBaseURL:     srv.URL,
		APIBaseURL:        srv.URL,
		HTTPClientFactory: func(_ string, _ time.Duration) *http.Client { return srv.Client() },
	})
	if err != nil || tag != "v1.3.3-beta.1" {
		t.Fatalf("FetchLatestBetaTag via version.txt = (%q, %v), want (v1.3.3-beta.1, nil)", tag, err)
	}

	// 2. Fallback: GitHub Releases API parsing asset filename when version.txt is missing
	srvAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/org/repo/releases/tags/beta" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"name":"Multigravity Rolling Beta","assets":[{"name":"Multigravity-v1.3.4-beta.2.apk"},{"name":"Multigravity-v1.3.4-beta.2-unsigned.ipa"}]}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srvAPI.Close()

	tag, err = FetchLatestBetaTag(context.Background(), Options{
		Repo:              "org/repo",
		GitHubBaseURL:     srvAPI.URL,
		APIBaseURL:        srvAPI.URL,
		HTTPClientFactory: func(_ string, _ time.Duration) *http.Client { return srvAPI.Client() },
	})
	if err != nil || tag != "v1.3.4-beta.2" {
		t.Fatalf("FetchLatestBetaTag via API fallback = (%q, %v), want (v1.3.4-beta.2, nil)", tag, err)
	}
}

func TestRun_BetaChannelUpgradeAndAntiDowngrade(t *testing.T) {
	newBin := []byte("#!/bin/sh\necho beta-bin\n")
	betaTar := makeTarGz(t, "mgy", newBin)
	betaSum := sha256.Sum256(betaTar)
	betaHex := hex.EncodeToString(betaSum[:])

	stableBin := []byte("#!/bin/sh\necho stable-bin\n")
	stableTar := makeTarGz(t, "mgy", stableBin)
	stableSum := sha256.Sum256(stableTar)
	stableHex := hex.EncodeToString(stableSum[:])

	// Scenario A: Beta (v1.3.3-beta.1) is newer than Stable (v1.3.2) -> installs from `releases/download/beta/...`
	srvBetaNewer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/org/repo/releases/latest":
			http.Redirect(w, r, "https://github.com/org/repo/releases/tag/v1.3.2", http.StatusFound)
		case "/org/repo/releases/download/beta/version.txt":
			_, _ = w.Write([]byte("v1.3.3-beta.1\n"))
		case "/org/repo/releases/download/beta/checksums.txt":
			_, _ = fmt.Fprintf(w, "%s  multigravity-linux-amd64.tar.gz\n", betaHex)
		case "/org/repo/releases/download/beta/multigravity-linux-amd64.tar.gz":
			_, _ = w.Write(betaTar)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srvBetaNewer.Close()

	target := filepath.Join(t.TempDir(), "mgy")
	if err := os.WriteFile(target, []byte("old-1.3.2"), 0755); err != nil {
		t.Fatal(err)
	}
	res, err := Run(context.Background(), Options{
		CurrentVersion:    "1.3.2",
		Beta:              true,
		Repo:              "org/repo",
		GOOS:              "linux",
		GOARCH:            "amd64",
		TargetPath:        target,
		Out:               &bytes.Buffer{},
		GitHubBaseURL:     srvBetaNewer.URL,
		APIBaseURL:        srvBetaNewer.URL,
		MirrorPrefixes:    []string{},
		SkipVerifyExec:    true,
		SkipDarwinSign:    true,
		HTTPClientFactory: func(_ string, _ time.Duration) *http.Client { return srvBetaNewer.Client() },
	})
	if err != nil {
		t.Fatalf("Run(Beta) failed: %v", err)
	}
	if !res.Updated || res.Tag != "v1.3.3-beta.1" || res.ReleaseTag != BetaChannelTag {
		t.Fatalf("unexpected beta result: %+v", res)
	}
	gotBytes, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(gotBytes, newBin) {
		t.Fatalf("installed binary mismatch: err=%v len=%d", err, len(gotBytes))
	}

	// TargetVersion="beta" should behave identically and detect already up-to-date on v1.3.3-beta.1.
	resUpToDate, err := Run(context.Background(), Options{
		CurrentVersion:    "1.3.3-beta.1",
		TargetVersion:     "beta",
		Repo:              "org/repo",
		GOOS:              "linux",
		GOARCH:            "amd64",
		TargetPath:        target,
		Out:               &bytes.Buffer{},
		GitHubBaseURL:     srvBetaNewer.URL,
		APIBaseURL:        srvBetaNewer.URL,
		MirrorPrefixes:    []string{},
		SkipVerifyExec:    true,
		HTTPClientFactory: func(_ string, _ time.Duration) *http.Client { return srvBetaNewer.Client() },
	})
	if err != nil || !resUpToDate.UpToDate || resUpToDate.Updated {
		t.Fatalf("expected up-to-date for TargetVersion=beta on 1.3.3-beta.1, got res=%+v err=%v", resUpToDate, err)
	}

	// Scenario B: Stable (v1.3.3) has surpassed Beta (v1.3.3-beta.1) -> auto-switches to Stable without downgrading.
	srvStableNewer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/org/repo/releases/latest":
			http.Redirect(w, r, "https://github.com/org/repo/releases/tag/v1.3.3", http.StatusFound)
		case "/org/repo/releases/download/beta/version.txt":
			_, _ = w.Write([]byte("v1.3.3-beta.1\n"))
		case "/org/repo/releases/download/v1.3.3/checksums.txt":
			_, _ = fmt.Fprintf(w, "%s  multigravity-linux-amd64.tar.gz\n", stableHex)
		case "/org/repo/releases/download/v1.3.3/multigravity-linux-amd64.tar.gz":
			_, _ = w.Write(stableTar)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srvStableNewer.Close()

	resSwitch, err := Run(context.Background(), Options{
		CurrentVersion:    "1.3.3-beta.1",
		Beta:              true,
		Repo:              "org/repo",
		GOOS:              "linux",
		GOARCH:            "amd64",
		TargetPath:        target,
		Out:               &bytes.Buffer{},
		GitHubBaseURL:     srvStableNewer.URL,
		APIBaseURL:        srvStableNewer.URL,
		MirrorPrefixes:    []string{},
		SkipVerifyExec:    true,
		SkipDarwinSign:    true,
		HTTPClientFactory: func(_ string, _ time.Duration) *http.Client { return srvStableNewer.Client() },
	})
	if err != nil {
		t.Fatalf("Run(Beta->Stable switch) failed: %v", err)
	}
	if !resSwitch.Updated || resSwitch.Tag != "v1.3.3" || resSwitch.ReleaseTag != "v1.3.3" {
		t.Fatalf("expected auto-switch to stable v1.3.3, got %+v", resSwitch)
	}
	gotBytes, err = os.ReadFile(target)
	if err != nil || !bytes.Equal(gotBytes, stableBin) {
		t.Fatalf("expected stable binary after switch, err=%v", err)
	}
}

func TestBuildDownloadURLs_MirrorPreference(t *testing.T) {
	origDetect := detectLocalProxyFn
	t.Cleanup(func() { detectLocalProxyFn = origDetect })

	const ghURL = "https://github.com/org/repo/releases/download/v1.3.3/mgy.tar.gz"
	mirrors := []string{"https://mirror1.example/", "https://mirror2.example/"}
	fakeProxy, _ := url.Parse("http://127.0.0.1:7890")

	// 1. Default non-zh locale without proxy -> GitHub official first, mirrors fallback.
	t.Setenv("MGY_USE_MIRROR", "")
	detectLocalProxyFn = func() *url.URL { return nil }
	got := buildDownloadURLs(ghURL, mirrors, "en")
	if len(got) != 3 || got[0] != ghURL || got[1] != mirrors[0]+ghURL || got[2] != mirrors[1]+ghURL {
		t.Fatalf("en without proxy: got %v, want official first", got)
	}

	// 2. zh locale WITH local proxy -> GitHub official first.
	detectLocalProxyFn = func() *url.URL { return fakeProxy }
	got = buildDownloadURLs(ghURL, mirrors, "zh")
	if len(got) != 3 || got[0] != ghURL {
		t.Fatalf("zh with local proxy: got %v, want official first", got)
	}

	// 3. zh locale WITHOUT local proxy -> mirrors first, official fallback.
	detectLocalProxyFn = func() *url.URL { return nil }
	got = buildDownloadURLs(ghURL, mirrors, "zh")
	if len(got) != 3 || got[0] != mirrors[0]+ghURL || got[1] != mirrors[1]+ghURL || got[2] != ghURL {
		t.Fatalf("zh without proxy: got %v, want mirrors first", got)
	}

	// 4. Explicit MGY_USE_MIRROR=0 overrides zh without proxy -> official first.
	t.Setenv("MGY_USE_MIRROR", "0")
	got = buildDownloadURLs(ghURL, mirrors, "zh")
	if len(got) != 3 || got[0] != ghURL {
		t.Fatalf("MGY_USE_MIRROR=0: got %v, want official first", got)
	}

	// 5. Explicit MGY_USE_MIRROR=1 overrides en + proxy -> mirrors first.
	t.Setenv("MGY_USE_MIRROR", "1")
	detectLocalProxyFn = func() *url.URL { return fakeProxy }
	got = buildDownloadURLs(ghURL, mirrors, "en")
	if len(got) != 3 || got[0] != mirrors[0]+ghURL || got[2] != ghURL {
		t.Fatalf("MGY_USE_MIRROR=1: got %v, want mirrors first", got)
	}
}

func TestRun_StallWatchdogFailsOverAndReportsProgress(t *testing.T) {
	t.Setenv("MGY_USE_MIRROR", "1")

	tmpDir := t.TempDir()
	targetBin := filepath.Join(tmpDir, "mgy")
	if err := os.WriteFile(targetBin, []byte("old-bin"), 0755); err != nil {
		t.Fatal(err)
	}

	payload := bytes.Repeat([]byte("A"), 64*1024)
	goodArchive := makeTarGz(t, "mgy", payload)
	assetName := "multigravity-linux-amd64.tar.gz"
	checksumLine := fmt.Sprintf("%s  %s\n", sha256Hex(goodArchive), assetName)

	var (
		mu         sync.Mutex
		mirrorHits int
		directHits int
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/org/repo/releases/download/v1.3.0/checksums.txt":
			_, _ = w.Write([]byte(checksumLine))
		case strings.HasPrefix(r.URL.Path, "/stalled/") && strings.HasSuffix(r.URL.Path, "/"+assetName):
			mu.Lock()
			mirrorHits++
			mu.Unlock()
			w.Header().Set("Content-Length", "1048576")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("partial"))
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			<-r.Context().Done()
		case r.URL.Path == "/org/repo/releases/download/v1.3.0/"+assetName:
			mu.Lock()
			directHits++
			mu.Unlock()
			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(goodArchive)))
			_, _ = w.Write(goodArchive)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	var (
		out      bytes.Buffer
		progMu   sync.Mutex
		progress []string
	)
	start := time.Now()
	res, err := Run(context.Background(), Options{
		CurrentVersion:              "1.2.9",
		TargetVersion:               "v1.3.0",
		Repo:                        "org/repo",
		GOOS:                        "linux",
		GOARCH:                      "amd64",
		TargetPath:                  targetBin,
		Out:                         &out,
		Lang:                        "zh",
		GitHubBaseURL:               srv.URL,
		APIBaseURL:                  srv.URL,
		MirrorPrefixes:              []string{srv.URL + "/stalled/"},
		HTTPClientFactory:           func(_ string, _ time.Duration) *http.Client { return srv.Client() },
		SkipVerifyExec:              true,
		SkipDarwinSign:              true,
		DownloadAttemptTimeout:      5 * time.Second,
		DownloadStallTimeout:        120 * time.Millisecond,
		DownloadLowSpeedGrace:       10 * time.Second,
		DownloadMinSpeedBytesPerSec: 1,
		ProgressInterval:            1 * time.Millisecond,
		OnProgress: func(stage, detail string) {
			progMu.Lock()
			progress = append(progress, stage+": "+detail)
			progMu.Unlock()
		},
	})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("Run expected stall failover to succeed, got err=%v (elapsed=%s)\noutput:\n%s", err, elapsed, out.String())
	}
	if elapsed > 3*time.Second {
		t.Fatalf("stall failover took too long: %s", elapsed)
	}
	if !res.Updated || !res.ChecksumVerified || mirrorHits != 1 || directHits != 1 {
		t.Fatalf("unexpected failover result: res=%+v mirrorHits=%d directHits=%d", res, mirrorHits, directHits)
	}
	if !strings.Contains(out.String(), "download stalled") {
		t.Errorf("expected stall reason in output, got:\n%s", out.String())
	}
	joinedProg := strings.Join(progress, "\n")
	if !strings.Contains(joinedProg, "%") || !strings.Contains(joinedProg, "(2/2)") {
		t.Errorf("expected live percentage and fallback notice in progress events, got:\n%s", joinedProg)
	}
}

func TestRun_LowSpeedWatchdogFailsOverAndRemembersWorkingSource(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real-time low-speed download watchdog test in short mode")
	}
	origDetect := detectLocalProxyFn
	detectLocalProxyFn = func() *url.URL { return nil }
	t.Cleanup(func() { detectLocalProxyFn = origDetect })
	t.Setenv("MGY_USE_MIRROR", "")

	tmpDir := t.TempDir()
	targetBin := filepath.Join(tmpDir, "mgy")
	if err := os.WriteFile(targetBin, []byte("old-bin"), 0755); err != nil {
		t.Fatal(err)
	}

	goodArchive := makeTarGz(t, "mgy", []byte("fast-binary-content"))
	assetName := "multigravity-linux-amd64.tar.gz"
	checksumLine := fmt.Sprintf("%s  %s\n", sha256Hex(goodArchive), assetName)

	var (
		mu       sync.Mutex
		slowHits int
		fastHits int
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/org/repo/releases/download/v1.3.0/checksums.txt":
			_, _ = w.Write([]byte(checksumLine))
		case strings.HasPrefix(r.URL.Path, "/slow/") && strings.HasSuffix(r.URL.Path, "/"+assetName):
			mu.Lock()
			slowHits++
			mu.Unlock()
			w.WriteHeader(http.StatusOK)
			ticker := time.NewTicker(15 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-r.Context().Done():
					return
				case <-ticker.C:
					_, _ = w.Write([]byte("0123456789abcdef"))
					if f, ok := w.(http.Flusher); ok {
						f.Flush()
					}
				}
			}
		case strings.HasPrefix(r.URL.Path, "/fast/") && strings.HasSuffix(r.URL.Path, "/"+assetName):
			mu.Lock()
			fastHits++
			mu.Unlock()
			_, _ = w.Write(goodArchive)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	baseOpts := Options{
		CurrentVersion:              "1.2.9",
		TargetVersion:               "v1.3.0",
		Repo:                        "org/repo",
		GOOS:                        "linux",
		GOARCH:                      "amd64",
		TargetPath:                  targetBin,
		Lang:                        "zh",
		GitHubBaseURL:               srv.URL,
		APIBaseURL:                  srv.URL,
		MirrorPrefixes:              []string{srv.URL + "/slow/", srv.URL + "/fast/"},
		HTTPClientFactory:           func(_ string, _ time.Duration) *http.Client { return srv.Client() },
		SkipVerifyExec:              true,
		SkipDarwinSign:              true,
		DownloadAttemptTimeout:      5 * time.Second,
		DownloadStallTimeout:        5 * time.Second,
		DownloadLowSpeedGrace:       80 * time.Millisecond,
		DownloadMinSpeedBytesPerSec: 128 * 1024,
	}

	var out1 bytes.Buffer
	opts1 := baseOpts
	opts1.Out = &out1
	res1, err := Run(context.Background(), opts1)
	if err != nil {
		t.Fatalf("first Run failed: %v\noutput:\n%s", err, out1.String())
	}
	if !res1.Updated || slowHits != 1 || fastHits != 1 {
		t.Fatalf("expected slow->fast failover on first run, got res=%+v slowHits=%d fastHits=%d", res1, slowHits, fastHits)
	}
	if !strings.Contains(out1.String(), "download too slow") {
		t.Errorf("expected low-speed abort reason in output, got:\n%s", out1.String())
	}

	// Second run in the same process should remember /fast/ and skip /slow/ completely.
	var out2 bytes.Buffer
	opts2 := baseOpts
	opts2.Force = true
	opts2.Out = &out2
	if _, err := Run(context.Background(), opts2); err != nil {
		t.Fatalf("second Run failed: %v", err)
	}
	if slowHits != 1 || fastHits != 2 {
		t.Fatalf("expected remembered fast source on second run (slowHits=1, fastHits=2), got slowHits=%d fastHits=%d", slowHits, fastHits)
	}
}

func TestFetchLatestTag_HedgedAPIRaceOnHungRedirect(t *testing.T) {
	origHedge := latestTagHedgeDelay
	latestTagHedgeDelay = 40 * time.Millisecond
	t.Cleanup(func() { latestTagHedgeDelay = origHedge })

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/org/repo/releases/latest":
			<-r.Context().Done()
		case "/repos/org/repo/releases/latest":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"tag_name":"v1.5.0"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	start := time.Now()
	tag, err := FetchLatestTag(context.Background(), Options{
		Repo:              "org/repo",
		GitHubBaseURL:     srv.URL,
		APIBaseURL:        srv.URL,
		HTTPClientFactory: func(_ string, _ time.Duration) *http.Client { return srv.Client() },
	})
	if err != nil || tag != "v1.5.0" {
		t.Fatalf("FetchLatestTag hedged race = (%q, %v), want (v1.5.0, nil)", tag, err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("FetchLatestTag waited too long for hung redirect: %s", time.Since(start))
	}
}

func TestFetchChecksums_HedgedAPIRaceOnHungChecksumsTxt(t *testing.T) {
	origHedge := checksumsHedgeDelay
	checksumsHedgeDelay = 40 * time.Millisecond
	t.Cleanup(func() { checksumsHedgeDelay = origHedge })

	wantHash := strings.Repeat("d", 64)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/org/repo/releases/download/v1.5.0/checksums.txt":
			<-r.Context().Done()
		case "/repos/org/repo/releases/tags/v1.5.0":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"tag_name":"v1.5.0","assets":[{"name":"multigravity-linux-amd64.tar.gz","digest":"sha256:%s"}]}`, wantHash)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	start := time.Now()
	sums, ok, err := FetchChecksums(context.Background(), "v1.5.0", Options{
		Repo:              "org/repo",
		GitHubBaseURL:     srv.URL,
		APIBaseURL:        srv.URL,
		HTTPClientFactory: func(_ string, _ time.Duration) *http.Client { return srv.Client() },
	})
	if err != nil || !ok || sums["multigravity-linux-amd64.tar.gz"] != wantHash {
		t.Fatalf("FetchChecksums hedged race = (%v, %v, %v), want %s", sums, ok, err, wantHash)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("FetchChecksums waited too long for hung checksums.txt: %s", time.Since(start))
	}
}

func TestVerifyBinaryTimeout_PlatformBudgets(t *testing.T) {
	if got := verifyBinaryTimeout("windows"); got != 20*time.Second {
		t.Fatalf("verifyBinaryTimeout(windows) = %s, want 20s", got)
	}
	if got := verifyBinaryTimeout("linux"); got != 10*time.Second {
		t.Fatalf("verifyBinaryTimeout(linux) = %s, want 10s", got)
	}
	if got := verifyBinaryTimeout("darwin"); got != 10*time.Second {
		t.Fatalf("verifyBinaryTimeout(darwin) = %s, want 10s", got)
	}
}

func TestSyncWindowsSiblingCopy_Bidirectional(t *testing.T) {
	root := t.TempDir()
	homeDir := filepath.Join(root, "home")
	localAppData := filepath.Join(root, "localappdata")
	localBin := filepath.Join(homeDir, ".local", "bin", "mgy.exe")
	winApps := filepath.Join(localAppData, "Microsoft", "WindowsApps", "mgy.exe")

	if err := os.MkdirAll(filepath.Dir(localBin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(winApps), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(localBin, []byte("v2-from-localbin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(winApps, []byte("v1-old"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Direction 1: .local/bin -> WindowsApps
	syncWindowsSiblingCopy(localBin, localAppData, homeDir)
	gotWinApps, err := os.ReadFile(winApps)
	if err != nil || string(gotWinApps) != "v2-from-localbin" {
		t.Fatalf("WindowsApps copy = (%q, %v), want v2-from-localbin", string(gotWinApps), err)
	}

	// Direction 2: WindowsApps -> .local/bin
	if err := os.WriteFile(winApps, []byte("v3-from-winapps"), 0o755); err != nil {
		t.Fatal(err)
	}
	syncWindowsSiblingCopy(winApps, localAppData, homeDir)
	gotLocalBin, err := os.ReadFile(localBin)
	if err != nil || string(gotLocalBin) != "v3-from-winapps" {
		t.Fatalf("localBin copy = (%q, %v), want v3-from-winapps", string(gotLocalBin), err)
	}
}
