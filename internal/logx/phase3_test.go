package logx

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestLogx_PooledCompactHandlerRingWriteStringAndAsyncRotatingFile(t *testing.T) {
	// 1. RingBuffer.WriteString handles partial lines & truncation directly.
	rb := NewRingBuffer(16)
	if n, err := rb.WriteString("hello "); err != nil || n != 6 {
		t.Fatalf("WriteString partial: n=%d err=%v", n, err)
	}
	if n, err := rb.WriteString("world\nline2\n"); err != nil || n != 12 {
		t.Fatalf("WriteString complete: n=%d err=%v", n, err)
	}
	lines, total := rb.RecentLines(10)
	if total != 2 || len(lines) != 2 || lines[0] != "hello world" || lines[1] != "line2" {
		t.Fatalf("unexpected ring lines: total=%d lines=%v", total, lines)
	}

	// 2. Async RotatingFileWriter preserves Sync(), Close(), and exact rotation under concurrent load.
	dir := t.TempDir()
	logPath := filepath.Join(dir, "async.log")
	rot, err := NewRotatingFileWriter(logPath, 64*1024)
	if err != nil {
		t.Fatalf("NewRotatingFileWriter: %v", err)
	}

	ring := NewRingBuffer(256)
	handler := newCompactHandlerWithRing(rot, ring, slog.LevelInfo)
	logger := slog.New(handler)

	const workers = 8
	const perWorker = 50
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < perWorker; i++ {
				logger.Info("phase3-log", "worker", id, "seq", i)
			}
		}(w)
	}
	wg.Wait()

	if err := rot.Sync(); err != nil {
		t.Fatalf("rot.Sync: %v", err)
	}
	if err := rot.Close(); err != nil {
		t.Fatalf("rot.Close: %v", err)
	}
	// Idempotent second Close().
	if err := rot.Close(); err != nil {
		t.Fatalf("second rot.Close: %v", err)
	}

	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read flushed log file: %v", err)
	}
	writtenLines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(writtenLines) != workers*perWorker {
		t.Fatalf("expected exact %d flushed log lines, got %d", workers*perWorker, len(writtenLines))
	}
	for _, wantSub := range []string{"phase3-log", "worker=0 seq=0", fmt.Sprintf("worker=%d seq=%d", workers-1, perWorker-1)} {
		if !strings.Contains(string(raw), wantSub) {
			t.Fatalf("flushed log missing %q", wantSub)
		}
	}
	if _, ringCount := ring.RecentLines(256); ringCount != 256 {
		t.Fatalf("expected ring buffer filled to capacity 256, got %d", ringCount)
	}
}
