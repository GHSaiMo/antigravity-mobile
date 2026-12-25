package updater

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/securefile"
)

func TestSaveUpdateCheckCache_AtomicPrivateAndRefusesSymlink(t *testing.T) {
	tmp := t.TempDir()
	cachePath := filepath.Join(tmp, "update_check.json")

	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			saveUpdateCheckCache(cachePath, updateCheckCache{
				CheckedAt: time.Date(2026, 12, 9, 12, 0, idx, 0, time.UTC),
				LatestTag: "v1.9.9",
			})
		}(i)
	}
	wg.Wait()

	securefile.AssertPrivateFile(t, cachePath)
	raw, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatalf("read cache: %v", err)
	}
	var parsed updateCheckCache
	if err := json.Unmarshal(raw, &parsed); err != nil || parsed.LatestTag != "v1.9.9" {
		t.Fatalf("invalid cache JSON: err=%v parsed=%+v", err, parsed)
	}

	entries, err := os.ReadDir(tmp)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp") {
			t.Fatalf("leftover temp file in cache dir: %s", e.Name())
		}
	}

	if runtime.GOOS != "windows" {
		victim := filepath.Join(tmp, "victim.txt")
		if err := os.WriteFile(victim, []byte("keep"), 0o644); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(tmp, "symlink_cache.json")
		if err := os.Symlink(victim, link); err != nil {
			t.Fatal(err)
		}
		saveUpdateCheckCache(link, updateCheckCache{CheckedAt: time.Now().UTC(), LatestTag: "v2.0.0"})
		got, err := os.ReadFile(victim)
		if err != nil || string(got) != "keep" {
			t.Fatalf("symlink victim was clobbered: got=%q err=%v", string(got), err)
		}
	}
}

func TestCopyFileBestEffort_UniqueTempFilesConcurrent(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "mgy-src")
	dst := filepath.Join(tmp, "mgy-sibling")
	payload := []byte("fake-binary-payload-for-sibling-copy")
	if err := os.WriteFile(src, payload, 0o755); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := copyFileBestEffort(src, dst); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		t.Fatalf("concurrent copyFileBestEffort error: %v", err)
	}

	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("read copied sibling: %v", err)
	}
	if string(got) != string(payload) {
		t.Fatalf("copied payload = %q, want %q", string(got), string(payload))
	}
	if runtime.GOOS != "windows" {
		fi, err := os.Stat(dst)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm()&0o111 == 0 {
			t.Fatalf("copied sibling lost executable permission: mode=%o", fi.Mode().Perm())
		}
	}

	entries, err := os.ReadDir(tmp)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := e.Name()
		if strings.HasSuffix(name, ".tmp") || strings.Contains(name, ".tmp") || strings.HasSuffix(name, ".old") {
			t.Fatalf("leftover temp/backup file in dir: %s", name)
		}
	}
}

func TestReplaceFileBestEffort_WindowsRenameAsideSuccessAndRollback(t *testing.T) {
	t.Run("success uses unique backup path and cleans it up", func(t *testing.T) {
		dir := t.TempDir()
		dst := filepath.Join(dir, "mgy.exe")
		tmp := filepath.Join(dir, ".mgy-sibling-1.tmp")
		if err := os.WriteFile(dst, []byte("old-running-exe"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(tmp, []byte("new-exe"), 0o755); err != nil {
			t.Fatal(err)
		}

		var backupPaths []string
		directFailedOnce := false
		err := replaceFileBestEffort(tmp, dst, "windows", func(oldpath, newpath string) error {
			if oldpath == tmp && newpath == dst && !directFailedOnce {
				directFailedOnce = true
				return errors.New("sharing violation")
			}
			if oldpath == dst && strings.HasSuffix(newpath, ".old") {
				backupPaths = append(backupPaths, newpath)
			}
			return os.Rename(oldpath, newpath)
		})
		if err != nil {
			t.Fatalf("replaceFileBestEffort failed: %v", err)
		}
		if len(backupPaths) != 1 {
			t.Fatalf("expected 1 rename-aside backup path, got %v", backupPaths)
		}
		if backupPaths[0] == dst+".old" {
			t.Fatalf("backup path must be unique per attempt, got shared %q", backupPaths[0])
		}
		got, err := os.ReadFile(dst)
		if err != nil || string(got) != "new-exe" {
			t.Fatalf("dst = (%q, %v), want new-exe", string(got), err)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".tmp") || strings.HasSuffix(e.Name(), ".old") {
				t.Fatalf("leftover temp/backup file after rename-aside success: %s", e.Name())
			}
		}
	})

	t.Run("rollback restores dst when install rename fails", func(t *testing.T) {
		dir := t.TempDir()
		dst := filepath.Join(dir, "mgy.exe")
		tmp := filepath.Join(dir, ".mgy-sibling-2.tmp")
		if err := os.WriteFile(dst, []byte("original-exe"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(tmp, []byte("new-exe"), 0o755); err != nil {
			t.Fatal(err)
		}

		err := replaceFileBestEffort(tmp, dst, "windows", func(oldpath, newpath string) error {
			if oldpath == tmp && newpath == dst {
				return errors.New("simulated install failure")
			}
			return os.Rename(oldpath, newpath)
		})
		if err == nil {
			t.Fatal("expected error when both direct and fallback installs fail")
		}
		got, readErr := os.ReadFile(dst)
		if readErr != nil || string(got) != "original-exe" {
			t.Fatalf("dst after rollback = (%q, %v), want original-exe", string(got), readErr)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".old") {
				t.Fatalf("leftover backup file after rollback: %s", e.Name())
			}
		}
	})

	t.Run("unique backup paths never collide across attempts", func(t *testing.T) {
		dst := filepath.Join(t.TempDir(), "mgy.exe")
		seen := make(map[string]struct{}, 32)
		for i := 0; i < 32; i++ {
			p := uniqueBackupPath(dst)
			if p == dst+".old" {
				t.Fatalf("uniqueBackupPath returned shared path %q", p)
			}
			if _, dup := seen[p]; dup {
				t.Fatalf("duplicate uniqueBackupPath: %q", p)
			}
			seen[p] = struct{}{}
		}
	})
}

func TestReplaceBinaryForLang_WindowsConcurrentAndRollback(t *testing.T) {
	dir := t.TempDir()
	// Point LOCALAPPDATA / HOME into temp dir with an active sibling copy so concurrent
	// replaceBinaryForLang exercises replaceBinaryTarget -> syncWindowsAppsCopy -> copyFileBestEffort
	// (proving replaceBinaryMu -> copyFileMu lock order cannot deadlock) without touching real user directories.
	localAppData := filepath.Join(dir, "localappdata")
	sibling := filepath.Join(localAppData, "Microsoft", "WindowsApps", "mgy.exe")
	if err := os.MkdirAll(filepath.Dir(sibling), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sibling, []byte("initial-sibling"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LOCALAPPDATA", localAppData)
	t.Setenv("HOME", filepath.Join(dir, "empty-home"))
	t.Setenv("USERPROFILE", filepath.Join(dir, "empty-home"))

	target := filepath.Join(dir, "mgy.exe")
	if err := os.WriteFile(target, []byte("initial-exe"), 0o755); err != nil {
		t.Fatal(err)
	}

	const workers = 8
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			staged := filepath.Join(dir, fmt.Sprintf(".mgy-update-%d.tmp.exe", idx))
			if err := os.WriteFile(staged, []byte("updated-exe-payload"), 0o755); err != nil {
				errs <- err
				return
			}
			if err := replaceBinaryForLang(staged, target, "windows", "en"); err != nil {
				_ = os.Remove(staged)
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent replaceBinaryForLang(windows) error: %v", err)
	}

	got, err := os.ReadFile(target)
	if err != nil || string(got) != "updated-exe-payload" {
		t.Fatalf("target after concurrent replace = (%q, %v), want updated-exe-payload", string(got), err)
	}
	gotSibling, err := os.ReadFile(sibling)
	if err != nil || string(gotSibling) != "updated-exe-payload" {
		t.Fatalf("sibling after concurrent replace = (%q, %v), want updated-exe-payload", string(gotSibling), err)
	}

	// Verify rollback preserves target when stagedPath is missing.
	missingStaged := filepath.Join(dir, "does-not-exist.tmp.exe")
	if err := replaceBinaryForLang(missingStaged, target, "windows", "en"); err == nil {
		t.Fatal("expected error for missing staged binary")
	}
	got, err = os.ReadFile(target)
	if err != nil || string(got) != "updated-exe-payload" {
		t.Fatalf("target after rollback = (%q, %v), want updated-exe-payload", string(got), err)
	}

	for _, checkDir := range []string{dir, filepath.Dir(sibling)} {
		entries, err := os.ReadDir(checkDir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			name := e.Name()
			if strings.HasSuffix(name, ".tmp") || strings.Contains(name, ".tmp.") || strings.HasSuffix(name, ".old") {
				t.Fatalf("leftover temp/backup file in %s: %s", checkDir, name)
			}
		}
	}
}

func TestCleanupStaleOldBackups_RespectsFilenameAgeOverModTime(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "mgy.exe")
	if err := os.WriteFile(target, []byte("current"), 0o755); err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 26, 8, 0, 0, 0, time.UTC)
	legacyOld := target + ".old"
	agedOld := fmt.Sprintf("%s.%d.%d.%d.%s.old", target, 1234, now.Add(-20*time.Minute).Unix(), 1, "deadbeef")
	recentOld := fmt.Sprintf("%s.%d.%d.%d.%s.old", target, 5678, now.Add(-30*time.Second).Unix(), 2, "cafebabe")
	unrelatedOld := filepath.Join(dir, "other.exe.old")

	for _, p := range []string{legacyOld, agedOld, recentOld, unrelatedOld} {
		if err := os.WriteFile(p, []byte("backup"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// Simulate NTFS os.Rename preserving an old binary's ModTime on a brand-new in-flight backup.
	ancientModTime := now.Add(-14 * 24 * time.Hour)
	if err := os.Chtimes(recentOld, ancientModTime, ancientModTime); err != nil {
		t.Fatal(err)
	}

	cleanupStaleOldBackups(target, "windows", now)

	if _, err := os.Stat(legacyOld); !os.IsNotExist(err) {
		t.Fatalf("legacy .old backup should have been removed, stat err=%v", err)
	}
	if _, err := os.Stat(agedOld); !os.IsNotExist(err) {
		t.Fatalf("aged unique .old backup should have been removed, stat err=%v", err)
	}
	if _, err := os.Stat(recentOld); err != nil {
		t.Fatalf("recent in-flight .old backup must NOT be deleted despite old ModTime, stat err=%v", err)
	}
	if _, err := os.Stat(unrelatedOld); err != nil {
		t.Fatalf("unrelated .old file must NOT be deleted, stat err=%v", err)
	}
}
