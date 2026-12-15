//go:build !windows

package securefile

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestRestrict_RejectsNonRegularFIFOAndSymlinkNoFollow(t *testing.T) {
	dir := t.TempDir()

	// 1. Named pipe (FIFO) must be rejected without blocking on open().
	fifoPath := filepath.Join(dir, "pipe.fifo")
	if err := syscall.Mkfifo(fifoPath, 0o644); err != nil {
		t.Fatalf("Mkfifo: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		done <- Restrict(fifoPath)
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected Restrict to reject FIFO non-regular file")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Restrict blocked on FIFO path")
	}

	// Verify restrictExistingFile directly also refuses a FIFO without blocking.
	doneDirect := make(chan error, 1)
	go func() {
		doneDirect <- restrictExistingFile(fifoPath)
	}()
	select {
	case err := <-doneDirect:
		if err == nil {
			t.Fatal("expected restrictExistingFile to reject FIFO non-regular file")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("restrictExistingFile blocked on FIFO path")
	}

	// 2. Direct symlink call to restrictExistingFile must fail closed via O_NOFOLLOW (no TOCTOU chmod on target).
	victim := filepath.Join(dir, "victim.txt")
	if err := os.WriteFile(victim, []byte("keep"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	linkPath := filepath.Join(dir, "symlink.txt")
	if err := os.Symlink(victim, linkPath); err != nil {
		t.Fatalf("Symlink: %v", err)
	}
	if err := restrictExistingFile(linkPath); err == nil {
		t.Fatal("expected restrictExistingFile to reject symlink via O_NOFOLLOW")
	}
	fi, err := os.Stat(victim)
	if err != nil {
		t.Fatalf("Stat victim: %v", err)
	}
	if fi.Mode().Perm() != 0o644 {
		t.Fatalf("victim permissions mutated via symlink: got %04o, want 0644", fi.Mode().Perm())
	}
}
