package updater

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode"

	"antigravity-mobile/internal/i18n"
)

func TestIsContainerCgroupContent(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    bool
	}{
		{
			name:    "docker cgroup v1",
			content: "12:memory:/docker/9f3c7e1a2b4d\n0::/system.slice/docker-9f3c7e1a.scope\n",
			want:    true,
		},
		{
			name:    "containerd kubepods",
			content: "0::/kubepods.slice/kubepods-burstable.slice/cri-containerd-abc.scope\n",
			want:    true,
		},
		{
			name:    "podman libpod",
			content: "0::/machine.slice/libpod-123456.scope/container\n",
			want:    true,
		},
		{
			name:    "bare metal systemd",
			content: "0::/init.scope\n",
			want:    false,
		},
		{
			name:    "empty",
			content: "",
			want:    false,
		},
	}
	for _, tc := range cases {
		if got := isContainerCgroupContent(tc.content); got != tc.want {
			t.Errorf("%s: isContainerCgroupContent = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestInspectLinuxMountInfo(t *testing.T) {
	sample := strings.Join([]string{
		"29 1 8:1 / / rw,relatime shared:1 - ext4 /dev/sda1 rw",
		"44 29 0:39 / /volume1 rw,noatime,noexec shared:22 - btrfs /dev/mapper/cachedev_0 rw,noexec",
		"55 44 0:40 / /volume1/apps/exec\\040bin rw,relatime shared:23 - ext4 /dev/sdb1 rw",
		"66 29 8:1 /volume1/docker/mgy/mgy /usr/local/bin/mgy rw,relatime - ext4 /dev/sda1 rw",
	}, "\n")

	t.Run("single file bind mount detected", func(t *testing.T) {
		got := inspectLinuxMountInfo(sample, "/usr/local/bin/mgy", "/usr/local/bin")
		if !got.SingleFileBindMount || got.MountPoint != "/usr/local/bin/mgy" {
			t.Fatalf("expected SingleFileBindMount on /usr/local/bin/mgy, got %+v", got)
		}
	})

	t.Run("noexec volume detected", func(t *testing.T) {
		got := inspectLinuxMountInfo(sample, "/volume1/homes/admin/mgy", "/volume1/homes/admin")
		if got.SingleFileBindMount || !got.NoExec || got.MountPoint != "/volume1" {
			t.Fatalf("expected NoExec on /volume1, got %+v", got)
		}
	})

	t.Run("nested exec mount overrides parent noexec including escaped space", func(t *testing.T) {
		got := inspectLinuxMountInfo(sample, "/volume1/apps/exec bin/mgy", "/volume1/apps/exec bin")
		if got.SingleFileBindMount || got.NoExec {
			t.Fatalf("expected nested exec mount to clear noexec, got %+v", got)
		}
	})

	t.Run("regular root exec path allowed", func(t *testing.T) {
		got := inspectLinuxMountInfo(sample, "/usr/local/bin/other-mgy", "/usr/local/bin")
		if got.SingleFileBindMount || got.NoExec {
			t.Fatalf("expected regular /usr/local/bin path allowed, got %+v", got)
		}
	})
}

func containsHanRunes(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

func TestInspectSelfUpdateCapability_ContainerBindMountAndNoExec(t *testing.T) {
	origContainer := containerEnvDetector
	origMount := mountInfoReader
	t.Cleanup(func() {
		containerEnvDetector = origContainer
		mountInfoReader = origMount
	})

	tmpDir := t.TempDir()
	binPath := filepath.Join(tmpDir, "mgy")
	if err := os.WriteFile(binPath, []byte("bin"), 0755); err != nil {
		t.Fatal(err)
	}
	resolvedBin, err := ResolveExecutablePath(binPath)
	if err != nil {
		t.Fatal(err)
	}
	resolvedDir := filepath.Dir(resolvedBin)

	// 1. Single-file bind-mount blocks in-place self-update with localized reason across locales.
	containerEnvDetector = func() bool { return false }
	mountInfoReader = func() string {
		return fmt.Sprintf("66 29 8:1 /src/mgy %s rw,relatime - ext4 /dev/sda1 rw\n", filepath.ToSlash(resolvedBin))
	}
	capBM := InspectSelfUpdateCapabilityForLang(binPath, "1.3.6", "en")
	if capBM.CanUpdate || capBM.InstallMethod != "bind_mount" || !strings.Contains(capBM.Reason, "mount point") {
		t.Fatalf("expected bind_mount block, got %+v", capBM)
	}
	for _, lang := range []string{"en", "tr", "vi", "ko", "pt-BR", "ru", "es", "de", "fr", "id", "th", "it", "pl", "ar", "uk", "he", "ms"} {
		c := InspectSelfUpdateCapabilityForLang(binPath, "1.3.6", lang)
		if c.CanUpdate || c.InstallMethod != "bind_mount" || containsHanRunes(c.Reason) {
			t.Fatalf("bind_mount (%s) invalid or leaked Han: %+v", lang, c)
		}
	}

	// 2. noexec mount blocks in-place self-update with localized reason across locales.
	mountInfoReader = func() string {
		return fmt.Sprintf("44 29 0:39 / %s rw,noatime,noexec - btrfs /dev/sda1 rw,noexec\n", filepath.ToSlash(resolvedDir))
	}
	capNE := InspectSelfUpdateCapabilityForLang(binPath, "1.3.6", "zh")
	if capNE.CanUpdate || capNE.InstallMethod != "noexec" || !strings.Contains(capNE.Reason, "noexec") {
		t.Fatalf("expected noexec block, got %+v", capNE)
	}
	for _, lang := range []string{"en", "tr", "vi", "ko", "pt-BR", "ru", "es", "de", "fr", "id", "th", "it", "pl", "ar", "uk", "he", "ms"} {
		c := InspectSelfUpdateCapabilityForLang(binPath, "1.3.6", lang)
		if c.CanUpdate || c.InstallMethod != "noexec" || containsHanRunes(c.Reason) {
			t.Fatalf("noexec (%s) invalid or leaked Han: %+v", lang, c)
		}
	}

	// 3. Container runtime blocks in-place self-update across all 20 locales unless MGY_ALLOW_CONTAINER_SELF_UPDATE=1.
	mountInfoReader = func() string { return "" }
	origForce := forceContainerCheckForTest
	forceContainerCheckForTest = true
	t.Cleanup(func() { forceContainerCheckForTest = origForce })
	containerEnvDetector = func() bool { return true }
	t.Setenv("MGY_ALLOW_CONTAINER_SELF_UPDATE", "")

	capContainerZh := InspectSelfUpdateCapabilityForLang(binPath, "1.3.6", "zh")
	if capContainerZh.CanUpdate || capContainerZh.InstallMethod != "container" || !strings.Contains(capContainerZh.Reason, "容器") {
		t.Fatalf("expected zh container block, got %+v", capContainerZh)
	}
	for _, lang := range []string{"en", "tr", "vi", "ko", "pt-BR", "ru", "es", "de", "fr", "id", "th", "it", "pl", "ar", "uk", "he", "ms"} {
		c := InspectSelfUpdateCapabilityForLang(binPath, "1.3.6", lang)
		if c.CanUpdate || c.InstallMethod != "container" || c.Reason == "" || containsHanRunes(c.Reason) {
			t.Fatalf("container (%s) invalid or leaked Han: %+v", lang, c)
		}
	}

	t.Setenv("MGY_ALLOW_CONTAINER_SELF_UPDATE", "1")
	capAllowed := InspectSelfUpdateCapabilityForLang(binPath, "1.3.6", "en")
	if !capAllowed.CanUpdate || capAllowed.InstallMethod != "standalone" {
		t.Fatalf("expected MGY_ALLOW_CONTAINER_SELF_UPDATE=1 to allow update, got %+v", capAllowed)
	}
}

func TestRun_FastFailsOnFatalVerifyExecError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX ENOEXEC verification test")
	}
	tmpDir := t.TempDir()
	targetBin := filepath.Join(tmpDir, "mgy")
	if err := os.WriteFile(targetBin, []byte("old"), 0755); err != nil {
		t.Fatal(err)
	}

	// Non-executable / invalid ELF binary passes SHA-256 checksum, then triggers ENOEXEC during verifyBinaryExecutableForOS.
	badExecBytes := []byte{0x7f, 0x00, 0x00, 0x00, 0xde, 0xad, 0xbe, 0xef}
	assetName := fmt.Sprintf("multigravity-%s-%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	archive := makeTarGz(t, "mgy", badExecBytes)
	checksumBody := fmt.Sprintf("%s  %s\n", sha256Hex(archive), assetName)

	var downloadHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/org/repo/releases/download/v1.9.9/checksums.txt":
			_, _ = w.Write([]byte(checksumBody))
		case strings.HasSuffix(r.URL.Path, "/"+assetName):
			downloadHits.Add(1)
			_, _ = w.Write(archive)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	prevLang := i18n.GetLang()
	i18n.SetLang(i18n.LangZh)
	t.Cleanup(func() { i18n.SetLang(prevLang) })

	var out bytes.Buffer
	_, err := Run(context.Background(), Options{
		CurrentVersion:    "1.3.6",
		TargetVersion:     "v1.9.9",
		Repo:              "org/repo",
		TargetPath:        targetBin,
		Out:               &out,
		Lang:              "en",
		GOOS:              runtime.GOOS,
		GOARCH:            runtime.GOARCH,
		GitHubBaseURL:     srv.URL,
		APIBaseURL:        srv.URL,
		MirrorPrefixes:    []string{srv.URL + "/mirror1/", srv.URL + "/mirror2/"},
		HTTPClientFactory: func(_ string, _ time.Duration) *http.Client { return srv.Client() },
		SkipDarwinSign:    true,
		SkipVerifyExec:    false,
	})
	if err == nil {
		t.Fatalf("expected ENOEXEC error from invalid binary self-check")
	}
	if containsHanRunes(err.Error()) || !strings.Contains(err.Error(), "failed to execute new") {
		t.Fatalf("expected English fast-fail exec error under zh host locale, got: %v", err)
	}
	if hits := downloadHits.Load(); hits != 1 {
		t.Fatalf("expected fast-fail after 1 verified download on fatal exec error, got %d download hits (err=%v)", hits, err)
	}
}

func TestUpdaterHelpersForLang_All20LocalesUnderChineseHost(t *testing.T) {
	prevLang := i18n.GetLang()
	i18n.SetLang(i18n.LangZh)
	t.Cleanup(func() { i18n.SetLang(prevLang) })

	tmpDir := t.TempDir()
	emptyTar := filepath.Join(tmpDir, "empty.tar.gz")
	if err := os.WriteFile(emptyTar, makeTarGz(t, "README.txt", []byte("hello")), 0644); err != nil {
		t.Fatal(err)
	}
	badBin := filepath.Join(tmpDir, "not-mgy")
	if err := os.WriteFile(badBin, []byte("#!/bin/sh\necho wrong-output\n"), 0755); err != nil {
		t.Fatal(err)
	}

	allNonZh := []string{
		i18n.LangZhHant, i18n.LangEn, i18n.LangJa, i18n.LangTr, i18n.LangVi,
		i18n.LangKo, i18n.LangPtBR, i18n.LangRu, i18n.LangEs, i18n.LangDe,
		i18n.LangFr, i18n.LangId, i18n.LangTh, i18n.LangIt, i18n.LangPl,
		i18n.LangAr, i18n.LangUk, i18n.LangHe, i18n.LangMs,
	}

	for _, lang := range allNonZh {
		err := extractBinaryForLang(emptyTar, filepath.Join(tmpDir, "out-"+lang), "linux", lang)
		if err == nil {
			t.Fatalf("lang=%s expected missing binary error", lang)
		}
		if lang != i18n.LangZhHant && lang != i18n.LangJa && containsHanRunes(err.Error()) {
			t.Errorf("lang=%s extractBinaryForLang leaked Han under zh host: %v", lang, err)
		}

		if runtime.GOOS != "windows" {
			vErr := verifyBinaryExecutableForOSLang(context.Background(), badBin, runtime.GOOS, lang)
			if vErr == nil {
				t.Fatalf("lang=%s expected verify error for unexpected output", lang)
			}
			if lang != i18n.LangZhHant && lang != i18n.LangJa && containsHanRunes(vErr.Error()) {
				t.Errorf("lang=%s verifyBinaryExecutableForOSLang leaked Han under zh host: %v", lang, vErr)
			}
		}
	}
}
