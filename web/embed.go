package web

import (
	"antigravity-mobile/internal/auth"
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:generate python3 ../scripts/sync-web-i18n-gz.py
//go:embed index.html share.html css js i18n/*.json.gz manifest.json manifest-zh-hant.json manifest-en.json manifest-ja.json manifest-tr.json manifest-vi.json manifest-ko.json manifest-pt-br.json manifest-ru.json manifest-es.json manifest-de.json manifest-fr.json manifest-id.json manifest-th.json manifest-it.json manifest-pl.json manifest-ar.json manifest-uk.json manifest-he.json manifest-ms.json sw.js icons mermaid.min.js favicon.ico
var staticFiles embed.FS

type bundledAssetSpec struct {
	dir string
	ext string
}

// bundledAssets maps logical single-URL web assets (served to browsers with zero
// extra HTTP requests and unchanged SW/HTML references) to their modular fragment
// directories, concatenated in ASCII lexicographical order byte-for-byte.
var bundledAssets = map[string]bundledAssetSpec{
	"style.css":     {dir: "css", ext: ".css"},
	"js/chat.js":    {dir: "js/chat", ext: ".js"},
	"js/nav.js":     {dir: "js/nav", ext: ".js"},
	"js/media.js":   {dir: "js/media", ext: ".js"},
	"js/init.js":    {dir: "js/init", ext: ".js"},
	"js/phase3.js":  {dir: "js/phase3", ext: ".js"},
	"js/cockpit.js": {dir: "js/cockpit", ext: ".js"},
	"js/e2ee.js":    {dir: "js/e2ee", ext: ".js"},
	"js/actions.js": {dir: "js/actions", ext: ".js"},
}

func readEmbeddedAsset(assetPath string) ([]byte, error) {
	if spec, ok := bundledAssets[assetPath]; ok {
		entries, err := staticFiles.ReadDir(spec.dir)
		if err != nil {
			return nil, err
		}
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), spec.ext) {
				names = append(names, e.Name())
			}
		}
		if len(names) == 0 {
			return nil, fs.ErrNotExist
		}
		sort.Strings(names)
		var buf bytes.Buffer
		for _, name := range names {
			chunk, err := staticFiles.ReadFile(path.Join(spec.dir, name))
			if err != nil {
				return nil, err
			}
			buf.Write(chunk)
		}
		return buf.Bytes(), nil
	}
	return staticFiles.ReadFile(assetPath)
}

var gzipPool = sync.Pool{
	New: func() interface{} {
		w, _ := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)
		return w
	},
}

type gzipResponseWriter struct {
	http.ResponseWriter
	writer      *gzip.Writer
	status      int
	wroteHeader bool
	decided     bool
	skipGzip    bool
	hijacked    bool
	buf         []byte
}

func shouldSkipGzipForHeaders(status int, h http.Header) bool {
	ct := strings.ToLower(h.Get("Content-Type"))
	return status == http.StatusNoContent || status == http.StatusResetContent ||
		status == http.StatusNotModified || status == http.StatusPartialContent ||
		(status >= 100 && status < 200) ||
		h.Get("Content-Encoding") != "" ||
		h.Get("Content-Range") != "" ||
		strings.HasPrefix(ct, "application/connect+") ||
		strings.HasPrefix(ct, "application/grpc") ||
		strings.HasPrefix(ct, "text/event-stream") ||
		alreadyCompressedType(ct) ||
		knownSmallBody(h.Get("Content-Length"))
}

func (g *gzipResponseWriter) startGzip() {
	g.decided = true
	g.skipGzip = false
	gz := gzipPool.Get().(*gzip.Writer)
	gz.Reset(g.ResponseWriter)
	g.writer = gz
	h := g.ResponseWriter.Header()
	h.Del("Content-Length")
	if etag := h.Get("ETag"); etag != "" && !strings.HasPrefix(etag, "W/") {
		h.Set("ETag", "W/"+etag)
	}
	h.Set("Content-Encoding", "gzip")
	g.ResponseWriter.WriteHeader(g.status)
}

func (g *gzipResponseWriter) startPlain(finalLen int) {
	g.decided = true
	g.skipGzip = true
	if finalLen >= 0 && g.ResponseWriter.Header().Get("Content-Length") == "" {
		g.ResponseWriter.Header().Set("Content-Length", strconv.Itoa(finalLen))
	}
	g.ResponseWriter.WriteHeader(g.status)
}

func (g *gzipResponseWriter) WriteHeader(status int) {
	if status >= 100 && status <= 199 && status != http.StatusSwitchingProtocols {
		g.ResponseWriter.WriteHeader(status)
		return
	}
	if g.wroteHeader {
		return
	}
	g.wroteHeader = true
	g.status = status
	h := g.ResponseWriter.Header()
	if shouldSkipGzipForHeaders(status, h) {
		g.startPlain(-1)
		return
	}
	// If Content-Length is already known >= gzipMinSize and Content-Type is already set,
	// we can start streaming gzip immediately without buffering.
	if cl := h.Get("Content-Length"); cl != "" && h.Get("Content-Type") != "" {
		if n, err := strconv.Atoi(cl); err == nil && n >= gzipMinSize {
			g.startGzip()
			return
		}
	}
	// Defer compression decision until >= gzipMinSize bytes are written or Close()/Flush().
}

// gzipMinSize is the smallest body worth compressing: below it the gzip header, trailer and chunked
// framing outweigh the savings (e.g. a 500 B status reply grows to ~1.2 KB on the wire).
const gzipMinSize = 1024

func knownSmallBody(contentLength string) bool {
	n, err := strconv.Atoi(contentLength)
	return err == nil && n < gzipMinSize
}

// alreadyCompressedType reports content types that gzip cannot shrink further.
func alreadyCompressedType(ct string) bool {
	if strings.HasPrefix(ct, "image/") {
		return ct != "image/svg+xml" && !strings.HasPrefix(ct, "image/svg+xml;") && !strings.HasPrefix(ct, "image/x-icon") && !strings.HasPrefix(ct, "image/bmp")
	}
	if strings.HasPrefix(ct, "video/") || strings.HasPrefix(ct, "audio/") || strings.HasPrefix(ct, "font/woff") {
		return true
	}
	switch {
	case strings.HasPrefix(ct, "application/zip"), strings.HasPrefix(ct, "application/gzip"),
		strings.HasPrefix(ct, "application/x-gzip"), strings.HasPrefix(ct, "application/pdf"),
		strings.HasPrefix(ct, "application/x-7z"), strings.HasPrefix(ct, "application/x-rar"),
		strings.HasPrefix(ct, "application/x-xz"), strings.HasPrefix(ct, "application/zstd"):
		return true
	}
	return false
}

func (g *gzipResponseWriter) Write(b []byte) (int, error) {
	if !g.wroteHeader {
		g.WriteHeader(http.StatusOK)
	}
	if g.decided {
		if g.skipGzip {
			return g.ResponseWriter.Write(b)
		}
		return g.writer.Write(b)
	}
	if len(g.buf)+len(b) < gzipMinSize {
		g.buf = append(g.buf, b...)
		return len(b), nil
	}

	h := g.ResponseWriter.Header()
	if h.Get("Content-Type") == "" {
		var sample [512]byte
		n := copy(sample[:], g.buf)
		if n < len(sample) {
			n += copy(sample[n:], b)
		}
		h.Set("Content-Type", http.DetectContentType(sample[:n]))
	}
	if shouldSkipGzipForHeaders(g.status, h) {
		g.startPlain(-1)
		if len(g.buf) > 0 {
			buffered := g.buf
			g.buf = nil
			if _, err := g.ResponseWriter.Write(buffered); err != nil {
				return 0, err
			}
		}
		return g.ResponseWriter.Write(b)
	}

	g.startGzip()
	if len(g.buf) > 0 {
		buffered := g.buf
		g.buf = nil
		if _, err := g.writer.Write(buffered); err != nil {
			return 0, err
		}
	}
	return g.writer.Write(b)
}

func acceptsGzip(header string) bool {
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		segs := strings.Split(part, ";")
		coding := strings.ToLower(strings.TrimSpace(segs[0]))
		if coding != "gzip" && coding != "x-gzip" {
			continue
		}
		allowed := true
		for _, param := range segs[1:] {
			eqIdx := strings.IndexByte(param, '=')
			if eqIdx <= 0 {
				continue
			}
			if strings.EqualFold(strings.TrimSpace(param[:eqIdx]), "q") {
				q, err := strconv.ParseFloat(strings.TrimSpace(param[eqIdx+1:]), 64)
				if err != nil || q <= 0 || q != q {
					allowed = false
				}
			}
		}
		if allowed {
			return true
		}
	}
	return false
}

func addVaryAcceptEncoding(h http.Header) {
	for _, existing := range h.Values("Vary") {
		for _, token := range strings.Split(existing, ",") {
			if strings.EqualFold(strings.TrimSpace(token), "Accept-Encoding") {
				return
			}
		}
	}
	h.Add("Vary", "Accept-Encoding")
}

func (g *gzipResponseWriter) Flush() {
	if g.hijacked {
		return
	}
	if !g.wroteHeader {
		g.WriteHeader(http.StatusOK)
	}
	if !g.decided {
		if len(g.buf) > 0 && g.ResponseWriter.Header().Get("Content-Type") == "" {
			g.ResponseWriter.Header().Set("Content-Type", http.DetectContentType(g.buf))
		}
		g.startPlain(-1)
		if len(g.buf) > 0 {
			buffered := g.buf
			g.buf = nil
			_, _ = g.ResponseWriter.Write(buffered)
		}
	}
	if !g.skipGzip && g.writer != nil {
		_ = g.writer.Flush()
	}
	if f, ok := g.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (g *gzipResponseWriter) Close() {
	if g.hijacked || !g.wroteHeader {
		return
	}
	if !g.decided {
		if len(g.buf) > 0 && g.ResponseWriter.Header().Get("Content-Type") == "" {
			g.ResponseWriter.Header().Set("Content-Type", http.DetectContentType(g.buf))
		}
		g.startPlain(len(g.buf))
		if len(g.buf) > 0 {
			buffered := g.buf
			g.buf = nil
			_, _ = g.ResponseWriter.Write(buffered)
		}
		return
	}
	if !g.skipGzip && g.writer != nil {
		_ = g.writer.Close()
		g.writer.Reset(io.Discard)
		gzipPool.Put(g.writer)
		g.writer = nil
	}
}

func (g *gzipResponseWriter) abort() {
	g.buf = nil
	if !g.skipGzip && g.writer != nil {
		g.writer.Reset(io.Discard)
		gzipPool.Put(g.writer)
		g.writer = nil
	}
}

func (g *gzipResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if h, ok := g.ResponseWriter.(http.Hijacker); ok {
		g.hijacked = true
		return h.Hijack()
	}
	return nil, nil, fmt.Errorf("response writer does not support hijacking")
}

func (g *gzipResponseWriter) Unwrap() http.ResponseWriter {
	return g.ResponseWriter
}

// staticAsset is one embedded file with its validator and (lazily built) gzip variant.
// embed.FS reports a zero ModTime, so http.FileServer can never answer conditional
// requests; we derive a content-hash ETag instead and compress each file only once.
// Assets embedded pre-compressed as <path>.gz (e.g. i18n/<lang>.json.gz) serve their
// gzip payload directly with zero copy/compression and only gunzip lazily for non-gzip clients.
type staticAsset struct {
	name          string
	raw           []byte
	rawLen        int
	rawOnce       sync.Once
	precompressed bool
	etag          string
	ctype         string
	gzOnce        sync.Once
	gzipBody      []byte
}

var (
	assetsMu sync.RWMutex
	assets   = map[string]*staticAsset{}
)

// compressibleAsset reports whether gzip is worthwhile for the file extension.
func compressibleAsset(ext string) bool {
	switch ext {
	case ".html", ".css", ".js", ".json", ".svg", ".ico", ".txt", ".xml":
		return true
	}
	return false
}

func loadAsset(path string) (*staticAsset, bool) {
	assetsMu.RLock()
	a, ok := assets[path]
	assetsMu.RUnlock()
	if ok {
		return a, true
	}
	raw, err := readEmbeddedAsset(path)
	var preGz []byte
	precompressed := false
	if err != nil {
		// Fall back to a pre-compressed embedded artifact (<path>.gz, e.g. i18n/<lang>.json.gz)
		// to keep the compiled Go binary lean while serving gzip browsers zero-copy.
		if !strings.HasSuffix(path, ".gz") {
			gzBytes, gzErr := staticFiles.ReadFile(path + ".gz")
			if gzErr == nil {
				preGz = gzBytes
				precompressed = true
			}
		}
		if !precompressed {
			return nil, false
		}
	}

	var sum [32]byte
	if precompressed {
		sum = sha256.Sum256(preGz)
	} else {
		sum = sha256.Sum256(raw)
	}
	ext := strings.ToLower(filepath.Ext(path))
	ctype := mime.TypeByExtension(ext)
	if ctype == "" {
		switch ext {
		case ".woff2":
			ctype = "font/woff2"
		case ".woff":
			ctype = "font/woff"
		case ".webp":
			ctype = "image/webp"
		case ".json":
			ctype = "application/json"
		default:
			if precompressed {
				ctype = "application/octet-stream"
			} else {
				ctype = http.DetectContentType(raw)
			}
		}
	}
	a = &staticAsset{
		name:          path,
		rawLen:        len(raw),
		precompressed: precompressed,
		gzipBody:      preGz,
		etag:          `"` + hex.EncodeToString(sum[:8]) + `"`,
		ctype:         ctype,
	}
	// Avoid retaining duplicate uncompressed heap copies for compressible embedded assets
	// (embed.FS already lives in read-only binary memory and 99%+ of clients request gzip).
	if !precompressed && (!compressibleAsset(ext) || len(raw) < 1024) {
		a.raw = raw
	}
	assetsMu.Lock()
	if existing, ok := assets[path]; ok {
		a = existing
	} else {
		assets[path] = a
	}
	assetsMu.Unlock()
	return a, true
}

// identityBytes returns the uncompressed bytes, reading from embed.FS or lazily gunzipping on demand.
func (a *staticAsset) identityBytes() []byte {
	if !a.precompressed {
		if a.raw != nil {
			return a.raw
		}
		if plain, err := readEmbeddedAsset(a.name); err == nil {
			return plain
		}
		return nil
	}
	a.rawOnce.Do(func() {
		zr, err := gzip.NewReader(bytes.NewReader(a.gzipBody))
		if err != nil {
			return
		}
		defer zr.Close()
		if plain, err := io.ReadAll(zr); err == nil {
			a.raw = plain
		}
	})
	return a.raw
}

// gzipped returns the cached gzip variant, or nil when it would not be smaller.
func (a *staticAsset) gzipped() []byte {
	if a.precompressed {
		return a.gzipBody
	}
	a.gzOnce.Do(func() {
		if !compressibleAsset(strings.ToLower(filepath.Ext(a.name))) || a.rawLen < 1024 {
			return
		}
		src := a.raw
		if src == nil {
			var err error
			src, err = readEmbeddedAsset(a.name)
			if err != nil || len(src) < 1024 {
				return
			}
		}
		var buf bytes.Buffer
		buf.Grow(len(src) / 3)
		gw, _ := gzip.NewWriterLevel(&buf, gzip.DefaultCompression)
		_, _ = gw.Write(src)
		_ = gw.Close()
		if buf.Len() < len(src) {
			a.gzipBody = buf.Bytes()
		}
	})
	return a.gzipBody
}

func serveAsset(w http.ResponseWriter, r *http.Request, a *staticAsset) {
	h := w.Header()
	// Ensure PWA HTML always receives strict CSP even when served via adaptive Desktop-UA fallback
	// (e.g. PC browser on agy CLI upstream), and keep the isolated embed sandbox host locked down.
	if a.name == "index.html" || a.name == "share.html" {
		h.Set("Content-Security-Policy", auth.StrictPWACSP)
	} else if a.name == "js/embed_sandbox.html" {
		h.Set("X-Frame-Options", "SAMEORIGIN")
		h.Set("Content-Security-Policy", auth.EmbedSandboxCSP)
	}
	h.Set("ETag", a.etag)
	h.Set("Content-Type", a.ctype)
	if h.Get("X-Content-Type-Options") == "" {
		h.Set("X-Content-Type-Options", "nosniff")
	}
	addVaryAcceptEncoding(h)

	var body []byte
	// Range requests address the identity representation, so only use gzip for full-body GETs.
	if r.Header.Get("Range") == "" && acceptsGzip(r.Header.Get("Accept-Encoding")) {
		if gz := a.gzipped(); gz != nil {
			body = gz
			h.Set("Content-Encoding", "gzip")
			// ServeContent only sets Content-Length for identity bodies.
			h.Set("Content-Length", strconv.Itoa(len(gz)))
			// Distinct validator per representation, as required for shared caches.
			h.Set("ETag", strings.TrimSuffix(a.etag, `"`)+`-gz"`)
		}
	}
	if body == nil {
		body = a.identityBytes()
	}
	// ServeContent handles If-None-Match (304), HEAD, Range and Content-Length.
	http.ServeContent(w, r, a.name, time.Time{}, bytes.NewReader(body))
}

// Handler returns an http.Handler that serves embedded web assets with content-hash ETags
// (so revalidation costs a 304), pre-compressed gzip, proper cache headers, and robust SPA fallback.
func Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path == "" {
			path = "index.html"
		}
		// Keep `/i18n/*` reserved exclusively for upstream Antigravity Desktop Web catalogs;
		// serve Multigravity PWA translation packs from `/mgy-i18n/<lang>.json` backed by embedded `i18n/*.json.gz`.
		if strings.HasPrefix(path, "i18n/") {
			http.NotFound(w, r)
			return
		}
		if rest, ok := strings.CutPrefix(path, "mgy-i18n/"); ok {
			path = "i18n/" + rest
		}

		if a, ok := loadAsset(path); ok {
			setCacheHeaders(w, r, path)
			serveAsset(w, r, a)
			return
		}

		// Known static file extensions that should 404 when not found
		ext := strings.ToLower(filepath.Ext(path))
		isStaticAsset := ext == ".js" || ext == ".css" || ext == ".png" || ext == ".webp" || ext == ".svg" ||
			ext == ".ico" || ext == ".json" || ext == ".woff" || ext == ".woff2" || ext == ".map"

		if !isStaticAsset {
			// SPA route fallback to index.html
			if a, ok := loadAsset("index.html"); ok {
				setCacheHeaders(w, r, "index.html")
				serveAsset(w, r, a)
				return
			}
		}

		http.NotFound(w, r)
	})
}

// GzipHandler compresses HTTP responses with gzip if the client supports it.
func GzipHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead ||
			!acceptsGzip(r.Header.Get("Accept-Encoding")) ||
			r.Header.Get("Range") != "" || // a compressed body would not match the requested byte range
			strings.Contains(strings.ToLower(r.Header.Get("Upgrade")), "websocket") ||
			r.Header.Get("Sec-WebSocket-Key") != "" ||
			strings.Contains(r.URL.Path, "Stream") ||
			strings.Contains(r.URL.Path, "Subscribe") ||
			strings.Contains(r.URL.Path, "Watch") {
			next.ServeHTTP(w, r)
			return
		}

		addVaryAcceptEncoding(w.Header())
		gzw := &gzipResponseWriter{ResponseWriter: w}
		panicked := true
		defer func() {
			if panicked {
				gzw.abort()
			} else {
				gzw.Close()
			}
		}()

		next.ServeHTTP(gzw, r)
		panicked = false
	})
}

func setCacheHeaders(w http.ResponseWriter, r *http.Request, path string) {
	// Service worker, HTML shells must always revalidate
	if path == "sw.js" || path == "index.html" || path == "share.html" || path == "" {
		w.Header().Set("Cache-Control", "no-cache, must-revalidate")
		return
	}

	// Assets requested with explicit cache-busting version parameter (?v=...) can be cached immutably
	if r != nil && r.URL.Query().Get("v") != "" {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		return
	}

	// Large immutable assets like mermaid.min.js or icons can be cached for a week
	if path == "mermaid.min.js" || strings.HasPrefix(path, "icons/") {
		w.Header().Set("Cache-Control", "public, max-age=604800") // 7 days
		return
	}

	// General CSS/JS: default to short revalidation window
	w.Header().Set("Cache-Control", "no-cache, must-revalidate")
}

// GetFS returns the underlying embedded filesystem.
func GetFS() fs.FS {
	return staticFiles
}
