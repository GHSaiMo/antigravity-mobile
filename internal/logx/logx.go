// Package logx configures the process-wide structured logger (log/slog).
//
// Output stays terminal-friendly by default ("15:04:05 [WARN] msg k=v"); set
// MULTIGRAVITY_LOG_FORMAT=json for machine-readable output and
// MULTIGRAVITY_LOG_LEVEL=debug|info|warn|error to filter (default info; any
// MULTIGRAVITY_VERBOSE* flag implies debug).
//
// Legacy log.Printf call sites keep working: the standard logger is bridged into
// slog, with a level inferred from the message so they can be filtered too.
package logx

import (
	"context"
	"fmt"
	"io"
	"log"
	"log/slog"
	"os"
	"strings"
	"sync"
)

type syncer interface {
	Sync() error
}

type syncMultiWriter struct {
	writers []io.Writer
}

// SyncMultiWriter returns an io.Writer that duplicates writes to all non-nil writers
// and forwards Sync() to any underlying writer implementing Sync() error (such as RotatingFileWriter).
func SyncMultiWriter(writers ...io.Writer) io.Writer {
	out := make([]io.Writer, 0, len(writers))
	for _, w := range writers {
		if w != nil {
			out = append(out, w)
		}
	}
	return &syncMultiWriter{writers: out}
}

func (m *syncMultiWriter) Write(p []byte) (int, error) {
	for _, w := range m.writers {
		n, err := w.Write(p)
		if err != nil {
			return n, err
		}
		if n != len(p) {
			return n, io.ErrShortWrite
		}
	}
	return len(p), nil
}

func (m *syncMultiWriter) Sync() error {
	var firstErr error
	for _, w := range m.writers {
		if s, ok := w.(syncer); ok {
			if err := s.Sync(); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

var (
	activeSyncerMu sync.RWMutex
	activeSyncer   syncer
)

// Sync synchronously flushes the currently active logger output if it supports Sync().
func Sync() error {
	activeSyncerMu.RLock()
	s := activeSyncer
	activeSyncerMu.RUnlock()
	if s == nil {
		return nil
	}
	return s.Sync()
}

type syncOnErrorHandler struct {
	inner slog.Handler
	s     syncer
}

func (h *syncOnErrorHandler) Enabled(ctx context.Context, l slog.Level) bool {
	return h.inner.Enabled(ctx, l)
}

func (h *syncOnErrorHandler) Handle(ctx context.Context, r slog.Record) error {
	err := h.inner.Handle(ctx, r)
	if r.Level >= slog.LevelError && h.s != nil {
		_ = h.s.Sync()
	}
	return err
}

func (h *syncOnErrorHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &syncOnErrorHandler{inner: h.inner.WithAttrs(attrs), s: h.s}
}

func (h *syncOnErrorHandler) WithGroup(name string) slog.Handler {
	return &syncOnErrorHandler{inner: h.inner.WithGroup(name), s: h.s}
}

// Init installs the default slog logger writing to w (and the in-memory diagnostic ring buffer)
// and bridges the standard library logger into it. It returns the configured logger.
func Init(w io.Writer) *slog.Logger {
	if w == nil {
		w = os.Stderr
	}
	var outSyncer syncer
	if s, ok := w.(syncer); ok {
		outSyncer = s
	}
	activeSyncerMu.Lock()
	activeSyncer = outSyncer
	activeSyncerMu.Unlock()

	level := levelFromEnv()
	var h slog.Handler
	if strings.EqualFold(os.Getenv("MULTIGRAVITY_LOG_FORMAT"), "json") {
		if w != defaultRing {
			w = io.MultiWriter(w, defaultRing)
		}
		h = slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level})
	} else {
		var ring *RingBuffer
		if w != defaultRing {
			ring = defaultRing
		}
		h = newCompactHandlerWithRing(w, ring, level)
	}
	if outSyncer != nil {
		h = &syncOnErrorHandler{inner: h, s: outSyncer}
	}
	logger := slog.New(h)
	slog.SetDefault(logger)

	// slog.SetDefault redirects the std logger at a fixed Info level; replace that
	// with a bridge that infers the level from the message text.
	log.SetFlags(0)
	log.SetOutput(&bridgeWriter{logger: logger})
	return logger
}

func levelFromEnv() slog.Level {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("MULTIGRAVITY_LOG_LEVEL"))) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	case "info":
		return slog.LevelInfo
	}
	for _, k := range []string{"MULTIGRAVITY_VERBOSE", "MULTIGRAVITY_LOG_RPC", "MULTIGRAVITY_VERBOSE_RPC", "GATEWAY_VERBOSE_RPC", "GATEWAY_LOG_RPC"} {
		if os.Getenv(k) != "" {
			return slog.LevelDebug
		}
	}
	return slog.LevelInfo
}

// bridgeWriter receives lines from the std logger and re-emits them through slog.
type bridgeWriter struct{ logger *slog.Logger }

func (b *bridgeWriter) Write(p []byte) (int, error) {
	msg := strings.TrimRight(string(p), "\r\n")
	if msg == "" {
		return len(p), nil
	}
	lvl := InferLevel(msg)
	if b.logger.Enabled(context.Background(), lvl) {
		b.logger.Log(context.Background(), lvl, msg)
	}
	return len(p), nil
}

// InferLevel guesses a severity for an unstructured log line.
func InferLevel(msg string) slog.Level {
	switch {
	case strings.Contains(msg, "❌") || strings.Contains(msg, "panic:"):
		return slog.LevelError
	case strings.Contains(msg, "⚠️") || strings.Contains(msg, "WARNING") ||
		strings.Contains(msg, "Rejected") || strings.Contains(msg, "failed") || strings.Contains(msg, "Failed"):
		return slog.LevelWarn
	case strings.HasPrefix(msg, "[Stream Perf]"):
		return slog.LevelDebug
	}
	return slog.LevelInfo
}

const maxPooledLogBufCap = 16 << 10

var logBufPool = sync.Pool{
	New: func() any {
		b := make([]byte, 0, 256)
		return &b
	},
}

// compactHandler renders "15:04:05 [LEVEL] msg k=v ..." (level omitted for INFO).
type compactHandler struct {
	mu     *sync.Mutex
	w      io.Writer
	ring   *RingBuffer
	level  slog.Leveler
	attrs  []slog.Attr
	groups []string
}

func newCompactHandler(w io.Writer, level slog.Leveler) *compactHandler {
	return newCompactHandlerWithRing(w, nil, level)
}

func newCompactHandlerWithRing(w io.Writer, ring *RingBuffer, level slog.Leveler) *compactHandler {
	return &compactHandler{mu: &sync.Mutex{}, w: w, ring: ring, level: level}
}

func (h *compactHandler) Enabled(_ context.Context, l slog.Level) bool {
	return l >= h.level.Level()
}

func (h *compactHandler) Handle(_ context.Context, r slog.Record) error {
	bp := logBufPool.Get().(*[]byte)
	buf := (*bp)[:0]
	defer func() {
		if cap(buf) <= maxPooledLogBufCap {
			*bp = buf[:0]
			logBufPool.Put(bp)
		}
	}()

	buf = r.Time.AppendFormat(buf, "15:04:05")
	buf = append(buf, ' ')
	if r.Level != slog.LevelInfo {
		buf = append(buf, '[')
		buf = append(buf, r.Level.String()...)
		buf = append(buf, "] "...)
	}
	buf = appendSanitizedLogMessage(buf, r.Message)
	prefix := ""
	if len(h.groups) > 0 {
		prefix = sanitizeLogMessage(strings.Join(h.groups, "."))
	}
	write := func(a slog.Attr) {
		a.Value = a.Value.Resolve()
		if a.Equal(slog.Attr{}) {
			return
		}
		buf = append(buf, ' ')
		if prefix != "" {
			buf = append(buf, prefix...)
			buf = append(buf, '.')
		}
		buf = append(buf, sanitizeLogKey(a.Key)...)
		buf = append(buf, '=')
		buf = appendQuotedIfNeeded(buf, a.Value.String())
	}
	for _, a := range h.attrs {
		write(a)
	}
	r.Attrs(func(a slog.Attr) bool { write(a); return true })
	buf = append(buf, '\n')

	// Feed in-memory diagnostic ring buffer directly outside h.mu (RingBuffer has its own lock).
	if h.ring != nil {
		_, _ = h.ring.Write(buf)
	}

	// RotatingFileWriter & RingBuffer are internally thread-safe and non-blocking; skip h.mu.
	switch h.w.(type) {
	case *RotatingFileWriter, *RingBuffer:
		_, err := h.w.Write(buf)
		return err
	default:
		h.mu.Lock()
		_, err := h.w.Write(buf)
		h.mu.Unlock()
		return err
	}
}

func (h *compactHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	c := *h
	c.attrs = append(append([]slog.Attr{}, h.attrs...), attrs...)
	return &c
}

func (h *compactHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	c := *h
	c.groups = append(append([]string{}, h.groups...), name)
	return &c
}

func hasControlRunes(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
			return true
		}
	}
	return false
}

func escapeControlRunes(s string, escapeQuotesAndSlashes bool) string {
	var sb strings.Builder
	sb.Grow(len(s) + 8)
	for _, r := range s {
		switch {
		case escapeQuotesAndSlashes && r == '\\':
			sb.WriteString(`\\`)
		case escapeQuotesAndSlashes && r == '"':
			sb.WriteString(`\"`)
		case r == '\n':
			sb.WriteString(`\n`)
		case r == '\r':
			sb.WriteString(`\r`)
		case r == '\t':
			sb.WriteString(`\t`)
		case r == 0x1b:
			sb.WriteString(`\x1b`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&sb, `\x%02x`, r)
		case r >= 0x80 && r <= 0x9f:
			fmt.Fprintf(&sb, `\u%04x`, r)
		default:
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

func sanitizeLogMessage(s string) string {
	if !hasControlRunes(s) {
		return s
	}
	return escapeControlRunes(s, false)
}

func sanitizeLogKey(k string) string {
	k = sanitizeLogMessage(k)
	if strings.ContainsAny(k, " =\"") {
		k = strings.Map(func(r rune) rune {
			if r == ' ' || r == '=' || r == '"' {
				return '_'
			}
			return r
		}, k)
	}
	return k
}

func appendSanitizedLogMessage(dst []byte, s string) []byte {
	if !hasControlRunes(s) {
		return append(dst, s...)
	}
	return appendEscapedControlRunes(dst, s, false)
}

func appendQuotedIfNeeded(dst []byte, s string) []byte {
	ctrl := hasControlRunes(s)
	if s == "" || ctrl || strings.ContainsAny(s, " \t\"=") {
		dst = append(dst, '"')
		dst = appendEscapedControlRunes(dst, s, true)
		return append(dst, '"')
	}
	return append(dst, s...)
}

func appendEscapedControlRunes(dst []byte, s string, escapeQuotesAndSlashes bool) []byte {
	const hexDigits = "0123456789abcdef"
	for _, r := range s {
		switch {
		case escapeQuotesAndSlashes && r == '\\':
			dst = append(dst, `\\`...)
		case escapeQuotesAndSlashes && r == '"':
			dst = append(dst, `\"`...)
		case r == '\n':
			dst = append(dst, `\n`...)
		case r == '\r':
			dst = append(dst, `\r`...)
		case r == '\t':
			dst = append(dst, `\t`...)
		case r == 0x1b:
			dst = append(dst, `\x1b`...)
		case r < 0x20 || r == 0x7f:
			dst = append(dst, '\\', 'x', hexDigits[(r>>4)&0xf], hexDigits[r&0xf])
		case r >= 0x80 && r <= 0x9f:
			dst = append(dst, '\\', 'u', '0', '0', hexDigits[(r>>4)&0xf], hexDigits[r&0xf])
		default:
			dst = append(dst, string(r)...)
		}
	}
	return dst
}

func quoteIfNeeded(s string) string {
	ctrl := hasControlRunes(s)
	if s == "" || ctrl || strings.ContainsAny(s, " \t\"=") {
		return `"` + escapeControlRunes(s, true) + `"`
	}
	return s
}
