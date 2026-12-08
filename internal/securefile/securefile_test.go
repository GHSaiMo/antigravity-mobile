package securefile

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func TestWriteFileAtomic_CreateOverwriteAndPrivate(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "nested", "secret.key")

	if err := WriteFileAtomic(target, []byte("secret-v1\n")); err != nil {
		t.Fatalf("initial WriteFileAtomic: %v", err)
	}
	AssertPrivateFile(t, target)

	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(got) != "secret-v1\n" {
		t.Fatalf("content = %q, want %q", string(got), "secret-v1\n")
	}

	// Overwrite existing private file atomically
	if err := WriteFileAtomic(target, []byte("secret-v2\n")); err != nil {
		t.Fatalf("overwrite WriteFileAtomic: %v", err)
	}
	AssertPrivateFile(t, target)

	got, err = os.ReadFile(target)
	if err != nil {
		t.Fatalf("ReadFile after overwrite: %v", err)
	}
	if string(got) != "secret-v2\n" {
		t.Fatalf("content after overwrite = %q, want %q", string(got), "secret-v2\n")
	}

	// Overwrite a pre-existing non-private file and confirm it becomes private.
	laxPath := filepath.Join(dir, "lax.key")
	if err := os.WriteFile(laxPath, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(laxPath, []byte("new-secret")); err != nil {
		t.Fatalf("WriteFileAtomic over lax file: %v", err)
	}
	AssertPrivateFile(t, laxPath)

	// Ensure zero leftover temp files
	entries, err := os.ReadDir(filepath.Dir(target))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp-") {
			t.Fatalf("leftover temp file: %s", e.Name())
		}
	}
}

func TestRestrict_TightensExistingFileAndPreservesParent(t *testing.T) {
	dir := t.TempDir()
	secretPath := filepath.Join(dir, "existing.env")
	siblingPath := filepath.Join(dir, "sibling.log")

	if err := os.WriteFile(secretPath, []byte("TOKEN=abc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := VerifyPrivateFile(secretPath); err == nil {
		t.Fatalf("expected non-private file to fail VerifyPrivateFile before Restrict")
	}

	if err := Restrict(secretPath); err != nil {
		t.Fatalf("Restrict: %v", err)
	}
	AssertPrivateFile(t, secretPath)

	// Parent directory must remain untouched so sibling non-secret files keep default permissions/inheritance.
	if err := os.WriteFile(siblingPath, []byte("log line\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := VerifyPrivateFile(siblingPath); err == nil {
		t.Fatalf("expected sibling file in parent dir to remain non-private (parent ACL/mode must not be forced private)")
	}
}

func TestWriteFileAtomicAndRestrict_RejectSymlinkAndDirectory(t *testing.T) {
	dir := t.TempDir()

	// Directory rejection
	subDir := filepath.Join(dir, "adir")
	if err := os.Mkdir(subDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(subDir, []byte("x")); err == nil {
		t.Fatalf("expected WriteFileAtomic to reject directory target")
	}
	if err := Restrict(subDir); err == nil {
		t.Fatalf("expected Restrict to reject directory target")
	}

	// Symlink rejection (skip only if OS privileges forbid creating symlinks)
	victim := filepath.Join(dir, "victim.txt")
	if err := os.WriteFile(victim, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(dir, "link.txt")
	if err := os.Symlink(victim, linkPath); err == nil {
		if err := WriteFileAtomic(linkPath, []byte("pwned")); err == nil {
			t.Fatalf("expected WriteFileAtomic to refuse symlink target")
		}
		if err := Restrict(linkPath); err == nil {
			t.Fatalf("expected Restrict to refuse symlink target")
		}
		raw, err := os.ReadFile(victim)
		if err != nil || string(raw) != "keep" {
			t.Fatalf("victim file was modified through symlink: raw=%q err=%v", string(raw), err)
		}
		if err := VerifyPrivateFile(victim); err == nil {
			t.Fatalf("victim file permissions must not have been modified through symlink")
		}
	}
}

func TestWriteFileAtomic_ConcurrentWrites(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "concurrent.json")

	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := 0; i < 8; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			payload := fmt.Sprintf(`{"worker":%d}`+"\n", i)
			if err := WriteFileAtomic(target, []byte(payload)); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if runtime.GOOS != "windows" {
			t.Errorf("concurrent WriteFileAtomic failed on %s: %v", runtime.GOOS, err)
			continue
		}
		// On Windows, simultaneous MoveFileExW onto the exact same destination from
		// unserialized goroutines can transiently return ERROR_ACCESS_DENIED.
		t.Logf("concurrent write notice on windows: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp-") {
			t.Fatalf("leftover temp file after concurrent writes: %s", e.Name())
		}
	}
	AssertPrivateFile(t, target)
	raw, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if !strings.HasPrefix(string(raw), `{"worker":`) || !strings.HasSuffix(string(raw), "}\n") {
		t.Fatalf("corrupted concurrent output: %q", string(raw))
	}
}
