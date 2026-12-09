package updater

import (
	"encoding/json"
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
		// On Windows concurrent rename to same target may transiently collide,
		// so only assert zero errors on POSIX where rename is atomic.
		if runtime.GOOS != "windows" {
			t.Fatalf("concurrent copyFileBestEffort error: %v", err)
		}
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
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Fatalf("leftover temp file in dir: %s", e.Name())
		}
	}
}
