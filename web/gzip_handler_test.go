package web

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func gzipResponse(t *testing.T, ct string, body string, setLength bool) *httptest.ResponseRecorder {
	t.Helper()
	h := GzipHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", ct)
		if setLength {
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(body))
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/x", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestGzipHandlerSkipsSmallAndCompressedBodies(t *testing.T) {
	big := strings.Repeat(`{"k":"value"},`, 500)
	cases := []struct {
		name      string
		ct        string
		body      string
		setLength bool
		wantGzip  bool
	}{
		{"large json", "application/json", big, true, true},
		{"large json without length", "application/json", big, false, true},
		{"small json with length", "application/json", `{"status":"ok"}`, true, false},
		{"small json without length", "application/json", `{"status":"ok"}`, false, false},
		{"jpeg", "image/jpeg", big, true, false},
		{"png", "image/png", big, false, false},
		{"svg is text", "image/svg+xml", big, true, true},
		{"zip", "application/zip", big, true, false},
		{"pdf", "application/pdf", big, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := gzipResponse(t, tc.ct, tc.body, tc.setLength)
			gotGzip := rec.Header().Get("Content-Encoding") == "gzip"
			if gotGzip != tc.wantGzip {
				t.Fatalf("gzip=%v, want %v", gotGzip, tc.wantGzip)
			}
			if !gotGzip {
				if rec.Body.String() != tc.body {
					t.Fatal("uncompressed body was altered")
				}
				if tc.setLength && rec.Header().Get("Content-Length") != strconv.Itoa(len(tc.body)) {
					t.Fatal("Content-Length must be kept for uncompressed bodies")
				}
			}
		})
	}
}

func TestGzipHandlerSkipsRangeRequests(t *testing.T) {
	h := GzipHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusPartialContent)
		w.Write([]byte(strings.Repeat("a", 4096)))
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("Range", "bytes=0-4095")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Header().Get("Content-Encoding") != "" {
		t.Fatal("range responses must not be gzipped")
	}
}

func TestGzipHandlerSmartBufferingWithoutContentLength(t *testing.T) {
	t.Run("small json.NewEncoder stays uncompressed with Content-Length", func(t *testing.T) {
		h := GzipHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "count": 3})
		}))
		req := httptest.NewRequest(http.MethodGet, "/gateway/status", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Header().Get("Content-Encoding") != "" {
			t.Fatalf("small body must not be gzipped, got Content-Encoding=%q", rec.Header().Get("Content-Encoding"))
		}
		if gotCL := rec.Header().Get("Content-Length"); gotCL != strconv.Itoa(rec.Body.Len()) {
			t.Fatalf("expected Content-Length=%d, got %q", rec.Body.Len(), gotCL)
		}
	})

	t.Run("chunked writes crossing 1024B switch to gzip cleanly", func(t *testing.T) {
		part1 := strings.Repeat("a", 600)
		part2 := strings.Repeat("b", 600)
		h := GzipHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(part1))
			_, _ = w.Write([]byte(part2))
		}))
		req := httptest.NewRequest(http.MethodGet, "/api/chunked", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Header().Get("Content-Encoding") != "gzip" {
			t.Fatalf("expected gzip for 1200B chunked body, got %q", rec.Header().Get("Content-Encoding"))
		}
		gr, err := gzip.NewReader(rec.Body)
		if err != nil {
			t.Fatalf("gzip.NewReader: %v", err)
		}
		defer gr.Close()
		plain, err := io.ReadAll(gr)
		if err != nil {
			t.Fatalf("read gunzipped: %v", err)
		}
		if string(plain) != part1+part2 {
			t.Fatalf("decoded body length = %d, want %d", len(plain), len(part1)+len(part2))
		}
	})

	t.Run("explicit Flush below 1024B flushes uncompressed immediately", func(t *testing.T) {
		h := GzipHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("ping"))
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		}))
		req := httptest.NewRequest(http.MethodGet, "/api/flush", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Header().Get("Content-Encoding") != "" {
			t.Fatalf("flushed small body should not be gzipped")
		}
		if rec.Body.String() != "ping" {
			t.Fatalf("got body %q, want ping", rec.Body.String())
		}
	})
}

func TestGzipHandlerWeakensStrongETagOnDynamicGzip(t *testing.T) {
	big := strings.Repeat(`{"item":"value"},`, 200)

	t.Run("strong ETag weakened when dynamically gzipped", func(t *testing.T) {
		h := GzipHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("ETag", `"v1-strong"`)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(big))
		}))
		req := httptest.NewRequest(http.MethodGet, "/api/etag", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Header().Get("Content-Encoding") != "gzip" {
			t.Fatalf("expected gzip, got %q", rec.Header().Get("Content-Encoding"))
		}
		if got := rec.Header().Get("ETag"); got != `W/"v1-strong"` {
			t.Fatalf("expected weakened ETag W/\"v1-strong\", got %q", got)
		}
	})

	t.Run("already weak ETag not double-prefixed", func(t *testing.T) {
		h := GzipHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("ETag", `W/"v1-weak"`)
			_, _ = w.Write([]byte(big))
		}))
		req := httptest.NewRequest(http.MethodGet, "/api/etag-weak", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if got := rec.Header().Get("ETag"); got != `W/"v1-weak"` {
			t.Fatalf("expected W/\"v1-weak\", got %q", got)
		}
	})

	t.Run("small uncompressed body preserves strong ETag", func(t *testing.T) {
		h := GzipHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("ETag", `"small-strong"`)
			_, _ = w.Write([]byte(`{"ok":true}`))
		}))
		req := httptest.NewRequest(http.MethodGet, "/api/etag-small", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Header().Get("Content-Encoding") != "" {
			t.Fatalf("expected uncompressed small body, got %q", rec.Header().Get("Content-Encoding"))
		}
		if got := rec.Header().Get("ETag"); got != `"small-strong"` {
			t.Fatalf("expected strong ETag preserved, got %q", got)
		}
	})
}

type statusRecordingWriter struct {
	header   http.Header
	statuses []int
	body     strings.Builder
}

func (w *statusRecordingWriter) Header() http.Header         { return w.header }
func (w *statusRecordingWriter) WriteHeader(statusCode int)  { w.statuses = append(w.statuses, statusCode) }
func (w *statusRecordingWriter) Write(p []byte) (int, error) { return w.body.Write(p) }

func TestGzipHandlerPassesThrough1xxInformationalHeaders(t *testing.T) {
	big := strings.Repeat("hello-early-hints-", 120)
	h := GzipHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Link", `</style.css>; rel=preload; as=style`)
		w.WriteHeader(http.StatusEarlyHints)
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(big))
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/early-hints", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rw := &statusRecordingWriter{header: make(http.Header)}
	h.ServeHTTP(rw, req)

	if len(rw.statuses) != 2 || rw.statuses[0] != http.StatusEarlyHints || rw.statuses[1] != http.StatusOK {
		t.Fatalf("expected statuses [103 200], got %v", rw.statuses)
	}
	if rw.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected final 200 body to be gzipped, got %q", rw.Header().Get("Content-Encoding"))
	}
	gr, err := gzip.NewReader(strings.NewReader(rw.body.String()))
	if err != nil {
		t.Fatalf("gzip.NewReader: %v", err)
	}
	defer gr.Close()
	decoded, err := io.ReadAll(gr)
	if err != nil {
		t.Fatalf("io.ReadAll: %v", err)
	}
	if string(decoded) != big {
		t.Fatalf("decoded length=%d, want %d", len(decoded), len(big))
	}
}

type hijackFlushRecorder struct {
	header      http.Header
	wroteHeader bool
	flushed     int
	hijacked    bool
}

func (w *hijackFlushRecorder) Header() http.Header         { return w.header }
func (w *hijackFlushRecorder) WriteHeader(int)             { w.wroteHeader = true }
func (w *hijackFlushRecorder) Write(p []byte) (int, error) { return len(p), nil }
func (w *hijackFlushRecorder) Flush()                      { w.flushed++ }
func (w *hijackFlushRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	w.hijacked = true
	return nil, nil, nil
}

func TestGzipHandlerRespectsQValueAndPostHijackFlush(t *testing.T) {
	big := strings.Repeat(`{"item":"value"},`, 200)
	h := GzipHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(big))
	}))

	// Accept-Encoding: gzip;q=0 must NOT gzip dynamic responses.
	req := httptest.NewRequest(http.MethodGet, "/api/q0", nil)
	req.Header.Set("Accept-Encoding", "gzip;q=0, br;q=1")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Header().Get("Content-Encoding") != "" {
		t.Fatalf("expected uncompressed response for gzip;q=0, got %q", rec.Header().Get("Content-Encoding"))
	}
	if rec.Body.String() != big {
		t.Fatalf("unexpected body for gzip;q=0")
	}

	// Post-Hijack Flush() must be a safe no-op (must not emit HTTP 200 header or touch hijacked conn).
	hj := &hijackFlushRecorder{header: make(http.Header)}
	gzw := &gzipResponseWriter{ResponseWriter: hj}
	if _, _, err := gzw.Hijack(); err != nil {
		t.Fatalf("Hijack failed: %v", err)
	}
	gzw.Flush()
	if hj.wroteHeader || hj.flushed != 0 {
		t.Fatalf("Flush after Hijack must be no-op, got wroteHeader=%v flushed=%d", hj.wroteHeader, hj.flushed)
	}
}

func TestGzipHandlerSkips205And206WithoutRangeRequestHeader(t *testing.T) {
	t.Run("205 Reset Content is never gzipped", func(t *testing.T) {
		h := GzipHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(http.StatusResetContent)
		}))
		req := httptest.NewRequest(http.MethodGet, "/api/reset", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusResetContent {
			t.Fatalf("status=%d, want 205", rec.Code)
		}
		if rec.Header().Get("Content-Encoding") != "" {
			t.Fatalf("205 must not set Content-Encoding, got %q", rec.Header().Get("Content-Encoding"))
		}
		if rec.Body.Len() != 0 {
			t.Fatalf("205 must have empty body, got %d bytes", rec.Body.Len())
		}
	})

	t.Run("206 Partial Content or Content-Range is never gzipped", func(t *testing.T) {
		body := strings.Repeat("r", 2048)
		h := GzipHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/plain")
			w.Header().Set("Content-Range", "bytes 0-2047/4096")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write([]byte(body))
		}))
		req := httptest.NewRequest(http.MethodGet, "/api/partial", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusPartialContent {
			t.Fatalf("status=%d, want 206", rec.Code)
		}
		if rec.Header().Get("Content-Encoding") != "" {
			t.Fatalf("206 must not be gzipped, got %q", rec.Header().Get("Content-Encoding"))
		}
		if rec.Body.String() != body {
			t.Fatalf("206 body altered")
		}
	})
}

func TestGzipHandlerPanicSafetyAndPoolWriterReset(t *testing.T) {
	t.Run("panic before gzip threshold does not commit 200 or flush partial bytes", func(t *testing.T) {
		rw := &statusRecordingWriter{header: make(http.Header)}
		h := GzipHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"partial":`))
			panic("boom-before-threshold")
		}))
		req := httptest.NewRequest(http.MethodGet, "/api/panic-small", nil)
		req.Header.Set("Accept-Encoding", "gzip")

		var recovered any
		func() {
			defer func() { recovered = recover() }()
			h.ServeHTTP(rw, req)
		}()
		if recovered != "boom-before-threshold" {
			t.Fatalf("expected panic to propagate, got %v", recovered)
		}
		if len(rw.statuses) != 0 || rw.body.Len() != 0 {
			t.Fatalf("panic before threshold must not commit status or flush buffered bytes, got statuses=%v body=%q", rw.statuses, rw.body.String())
		}
	})

	t.Run("panic mid-gzip stream aborts without writing valid gzip EOF trailer", func(t *testing.T) {
		rw := &statusRecordingWriter{header: make(http.Header)}
		h := GzipHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(strings.Repeat("x", 2048)))
			panic("boom-mid-stream")
		}))
		req := httptest.NewRequest(http.MethodGet, "/api/panic-stream", nil)
		req.Header.Set("Accept-Encoding", "gzip")

		var recovered any
		func() {
			defer func() { recovered = recover() }()
			h.ServeHTTP(rw, req)
		}()
		if recovered != "boom-mid-stream" {
			t.Fatalf("expected panic to propagate, got %v", recovered)
		}
		gr, err := gzip.NewReader(strings.NewReader(rw.body.String()))
		if err == nil {
			_, readErr := io.ReadAll(gr)
			_ = gr.Close()
			if readErr == nil {
				t.Fatalf("panicked mid-stream gzip response must not have a valid EOF trailer")
			}
		}
	})

	t.Run("Close resets pooled gzip writer to io.Discard so ResponseWriter is not retained", func(t *testing.T) {
		rw := &statusRecordingWriter{header: make(http.Header)}
		h := GzipHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte(strings.Repeat("pooled-writer-check-", 100)))
		}))
		req := httptest.NewRequest(http.MethodGet, "/api/pool-reset", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		h.ServeHTTP(rw, req)

		beforeLen := rw.body.Len()
		// Grab a writer from gzipPool (expected to be the one just returned) and write without Reset.
		// If Close() forgot Reset(io.Discard), this would append bytes into the completed ResponseWriter.
		for i := 0; i < 4; i++ {
			gz := gzipPool.Get().(*gzip.Writer)
			_, _ = gz.Write([]byte("stale-probe"))
			_ = gz.Close()
			gz.Reset(io.Discard)
			gzipPool.Put(gz)
		}
		if rw.body.Len() != beforeLen {
			t.Fatalf("pooled gzip.Writer still referenced completed ResponseWriter (len grew from %d to %d)", beforeLen, rw.body.Len())
		}
	})
}
