package logx

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	// DefaultLogMaxBytes is the default single-file rotation threshold (10 MiB).
	DefaultLogMaxBytes int64 = 10 * 1024 * 1024

	rotatingFileBufSize       = 32 << 10               // 32 KiB bufio write buffer
	rotatingFileFlushInterval = 200 * time.Millisecond // periodic async flush cadence
	rotatingFileFlushTrigger  = 4 << 10                // immediate wake threshold
	rotatingFileMaxPending    = 512 << 10              // soft backpressure cap before inline drain
)

// RotatingFileWriter writes log output to a file with single-backup size rotation
// (e.g. service.log -> service.log.1) and restricted permissions (0600 file / 0700 dir).
// Writes are queued in memory and flushed asynchronously in batches on a background goroutine
// so callers (including slog handlers) never block on disk syscalls; Sync() and Close()
// deterministically drain and flush all queued bytes.
type RotatingFileWriter struct {
	path     string
	maxBytes int64

	bufMu       sync.Mutex
	pendingData []byte
	pendingLens []int
	closed      bool

	ioMu sync.Mutex
	file *os.File
	bw   *bufio.Writer
	size int64

	wakeCh  chan struct{}
	stopCh  chan struct{}
	doneCh  chan struct{}
	closeOp sync.Once
}

// NewRotatingFileWriter opens (or creates) path for appending, rotating immediately
// if the existing file already exceeds maxBytes.
func NewRotatingFileWriter(path string, maxBytes int64) (*RotatingFileWriter, error) {
	if path == "" {
		return nil, fmt.Errorf("log file path is empty")
	}
	if maxBytes <= 0 {
		maxBytes = DefaultLogMaxBytes
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve log file path: %w", err)
	}
	dir := filepath.Dir(absPath)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, fmt.Errorf("create log directory %s: %w", dir, err)
	}
	w := &RotatingFileWriter{
		path:        absPath,
		maxBytes:    maxBytes,
		pendingData: make([]byte, 0, rotatingFileFlushTrigger),
		pendingLens: make([]int, 0, 32),
		wakeCh:      make(chan struct{}, 1),
		stopCh:      make(chan struct{}),
		doneCh:      make(chan struct{}),
	}
	if err := w.openLocked(); err != nil {
		return nil, err
	}
	go w.flushLoop()
	return w, nil
}

func (w *RotatingFileWriter) openLocked() error {
	if fi, err := os.Stat(w.path); err == nil && fi.Size() >= w.maxBytes {
		_ = rotateBackupFile(w.path)
	}
	f, err := os.OpenFile(w.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("open log file %s: %w", w.path, err)
	}
	_ = os.Chmod(w.path, 0600)
	var size int64
	if fi, err := f.Stat(); err == nil {
		size = fi.Size()
	}
	w.file = f
	w.bw = bufio.NewWriterSize(f, rotatingFileBufSize)
	w.size = size
	return nil
}

func rotateBackupFile(path string) error {
	backup := path + ".1"
	_ = os.Remove(backup)
	return os.Rename(path, backup)
}

func (w *RotatingFileWriter) flushLoop() {
	defer close(w.doneCh)
	ticker := time.NewTicker(rotatingFileFlushInterval)
	defer ticker.Stop()
	for {
		select {
		case <-w.wakeCh:
			_ = w.drainPending(false)
		case <-ticker.C:
			_ = w.drainPending(false)
		case <-w.stopCh:
			_ = w.drainPending(true)
			return
		}
	}
}

func (w *RotatingFileWriter) takePending() ([]byte, []int) {
	w.bufMu.Lock()
	if len(w.pendingLens) == 0 {
		w.bufMu.Unlock()
		return nil, nil
	}
	data := w.pendingData
	lens := w.pendingLens
	w.pendingData = make([]byte, 0, rotatingFileFlushTrigger)
	w.pendingLens = make([]int, 0, 32)
	w.bufMu.Unlock()
	return data, lens
}

func (w *RotatingFileWriter) drainPending(fsync bool) error {
	w.ioMu.Lock()
	defer w.ioMu.Unlock()

	data, lens := w.takePending()
	var firstErr error
	if len(lens) > 0 {
		off := 0
		for _, n := range lens {
			chunk := data[off : off+n]
			off += n
			if err := w.writeChunkLocked(chunk); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	if w.bw != nil {
		if err := w.bw.Flush(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if fsync && w.file != nil {
		if err := w.file.Sync(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (w *RotatingFileWriter) writeChunkLocked(p []byte) error {
	if w.file == nil {
		if err := w.openLocked(); err != nil {
			return err
		}
	}
	if w.size+int64(len(p)) > w.maxBytes && w.size > 0 {
		if w.bw != nil {
			_ = w.bw.Flush()
		}
		_ = w.file.Close()
		w.file = nil
		w.bw = nil
		_ = rotateBackupFile(w.path)
		if err := w.openLocked(); err != nil {
			return err
		}
	}
	n, err := w.bw.Write(p)
	w.size += int64(n)
	return err
}

// Write implements io.Writer with non-blocking buffered queuing and background size-based rotation.
func (w *RotatingFileWriter) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	w.bufMu.Lock()
	if w.closed {
		w.bufMu.Unlock()
		return 0, os.ErrClosed
	}
	w.pendingData = append(w.pendingData, p...)
	w.pendingLens = append(w.pendingLens, len(p))
	pendingBytes := len(w.pendingData)
	w.bufMu.Unlock()

	if pendingBytes >= rotatingFileMaxPending {
		if err := w.drainPending(false); err != nil {
			return len(p), err
		}
		return len(p), nil
	}
	if pendingBytes >= rotatingFileFlushTrigger {
		select {
		case w.wakeCh <- struct{}{}:
		default:
		}
	}
	return len(p), nil
}

// Sync synchronously drains all queued log bytes to disk and fsyncs the active log file.
func (w *RotatingFileWriter) Sync() error {
	return w.drainPending(true)
}

// Close flushes all queued log bytes, stops the background flusher, and closes the active log file.
func (w *RotatingFileWriter) Close() error {
	var closeErr error
	w.closeOp.Do(func() {
		w.bufMu.Lock()
		w.closed = true
		w.bufMu.Unlock()

		close(w.stopCh)
		<-w.doneCh

		w.ioMu.Lock()
		defer w.ioMu.Unlock()
		if w.bw != nil {
			if err := w.bw.Flush(); err != nil && closeErr == nil {
				closeErr = err
			}
			w.bw = nil
		}
		if w.file != nil {
			if err := w.file.Close(); err != nil && closeErr == nil {
				closeErr = err
			}
			w.file = nil
		}
	})
	return closeErr
}

// Path returns the resolved absolute path of the active log file.
func (w *RotatingFileWriter) Path() string {
	return w.path
}
