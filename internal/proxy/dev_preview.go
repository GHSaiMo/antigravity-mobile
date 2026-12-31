package proxy

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
)

const (
	devPreviewPathPrefix               = "/gateway/dev-preview/"
	devPreviewCacheTTL                 = 2 * time.Second
	devPreviewMountHeader              = "X-Mgy-Dev-Preview-Mount"
	devPreviewUpstreamSetCookiesHeader = "X-Mgy-Upstream-Set-Cookies"
	devPreviewMaxRewriteBytes          = 16 << 20
	devPreviewMaxUpstreamSetCookies    = 16
	devPreviewMaxUpstreamSetCookieLen  = 8192
	devPreviewMaxRememberedPorts       = 24
	devPreviewMaxProbeCandidates       = 48
)

type devPreviewPortRange struct {
	start int
	end   int
}

var defaultDevPreviewAllowedRanges = []devPreviewPortRange{
	{3000, 3010}, // Next.js / React / Express / Nuxt / Remix / Rails
	{4000, 4399}, // Angular 4200, Astro 4321, Phoenix 4000, Vite preview 4173
	{5000, 5199}, // Vite 5173-5180, SvelteKit, Flask/FastAPI
	{6006, 6006}, // Storybook
	{8000, 8099}, // Vue CLI 8080, Django, Hugo, Webpack, http-server
	{8888, 8888}, // Common dev server
	{9000, 9000}, // Common dev server
}

var commonDevPreviewProbePorts = []int{
	3000, 3001, 3002,
	4000, 4173, 4200, 4321,
	5000, 5173, 5174, 5175,
	6006,
	8000, 8080, 8081, 8888, 9000,
}

// devPreviewBlockedPorts are ALWAYS rejected regardless of env allowlist overrides
// to prevent SSRF pivots into local proxies, databases, container daemons, or JS debuggers.
var devPreviewBlockedPorts = map[int]bool{
	1080:  true, // SOCKS proxy
	2375:  true, // Docker daemon (plaintext)
	2376:  true, // Docker daemon (TLS)
	3306:  true, // MySQL
	5432:  true, // PostgreSQL
	6379:  true, // Redis
	7890:  true, // Clash / local HTTP proxy
	7891:  true, // Clash / local SOCKS proxy
	9222:  true, // Chrome DevTools Protocol (RCE risk)
	9229:  true, // Node.js Inspector (RCE risk)
	10808: true, // Local proxy
	10809: true, // Local proxy
	11211: true, // Memcached
	11434: true, // Ollama API
	27017: true, // MongoDB
	50051: true, // gRPC
}

var (
	reDevPreviewHTMLRootAttr = regexp.MustCompile(`(?i)\b(src|href|action|poster)(\s*=\s*)(["'])(/[^"']*)(["'])`)
	reDevPreviewHTMLTitle    = regexp.MustCompile(`(?is)<title\b[^>]*>(.*?)</title>`)
	// Matches static & dynamic ES module specifiers starting with a single "/":
	//   from "/src/App.tsx", import "/@vite/client", import("/src/chunk.js"),
	//   import(/* @vite-ignore */ "/src/chunk.js")
	reDevPreviewJSImport = regexp.MustCompile(`(\b(?:from|import)\s*(?:\(\s*(?:/\*[^*]*\*+(?:[^/*][^*]*\*+)*/\s*)*)?)(["'])(/[^"'\\\r\n]*)(["'])`)
	// Matches dynamic template-literal imports starting with a single "/":
	//   import(`/src/${page}.tsx`)
	reDevPreviewJSImportTpl = regexp.MustCompile(`(\bimport\s*\(\s*(?:/\*[^*]*\*+(?:[^/*][^*]*\*+)*/\s*)*)(` + "`" + `)(/[^` + "`" + `\\\r\n]*)(` + "`" + `)`)
	// Matches CSS url("/...") / url('/...') / url(/...) and @import "/..."
	reDevPreviewCSSURL    = regexp.MustCompile(`(?i)(url\(\s*)(["']?)(/[^)"'\r\n]*)(["']?\s*\))`)
	reDevPreviewCSSImport = regexp.MustCompile(`(?i)(@import\s+)(["'])(/[^"'\r\n]*)(["'])`)
	// Matches CSS url(...) embedded inside Vite dev CSS-in-JS modules (__vite__css / __vite__updateStyle),
	// including JS-escaped quotes such as url(\"/assets/bg.png\") and unquoted url(/node_modules/.pnpm/...).
	reDevPreviewViteCSSInJSURL = regexp.MustCompile(`(?i)(url\(\s*)((?:\\?["'])?)(/[^)"'\\\r\n]*)((?:\\?["'])?\s*\))`)
)

// dialLoopbackOnly connects strictly to IPv4 127.0.0.1:<port>, falling back to IPv6 [::1]:<port>
// when IPv4 fails (Vite 5/6 & Next.js often bind IPv6 localhost only on macOS). Never resolves DNS.
func dialLoopbackOnly(ctx context.Context, port int, timeout time.Duration) (net.Conn, error) {
	if port < 1024 || port > 65535 {
		return nil, fmt.Errorf("port %d out of allowed loopback range", port)
	}
	portStr := strconv.Itoa(port)
	dialer := &net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp4", net.JoinHostPort("127.0.0.1", portStr))
	if err == nil {
		return conn, nil
	}
	conn6, err6 := dialer.DialContext(ctx, "tcp6", net.JoinHostPort("::1", portStr))
	if err6 == nil {
		return conn6, nil
	}
	return nil, err
}

var devPreviewLoopbackTransport = &http.Transport{
	Proxy: nil, // Never route loopback dev preview through HTTP_PROXY/HTTPS_PROXY
	DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, portStr, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		if !isLoopbackHost(host) {
			return nil, fmt.Errorf("dev preview target %q is not loopback", host)
		}
		port, err := strconv.Atoi(portStr)
		if err != nil || port < 1024 || port > 65535 {
			return nil, fmt.Errorf("invalid dev preview port %q", portStr)
		}
		return dialLoopbackOnly(ctx, port, 4*time.Second)
	},
	MaxIdleConns:          32,
	MaxIdleConnsPerHost:   16,
	IdleConnTimeout:       60 * time.Second,
	ResponseHeaderTimeout: 30 * time.Second,
}

func parseDevPreviewEnvRanges(raw string) ([]devPreviewPortRange, []int) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	var ranges []devPreviewPortRange
	var singles []int
	for _, tok := range strings.Split(raw, ",") {
		tok = strings.TrimSpace(tok)
		if tok == "" {
			continue
		}
		if idx := strings.IndexByte(tok, '-'); idx > 0 {
			a, errA := strconv.Atoi(strings.TrimSpace(tok[:idx]))
			b, errB := strconv.Atoi(strings.TrimSpace(tok[idx+1:]))
			if errA == nil && errB == nil && a >= 1024 && b <= 65535 && a <= b {
				ranges = append(ranges, devPreviewPortRange{start: a, end: b})
			}
			continue
		}
		if v, err := strconv.Atoi(tok); err == nil && v >= 1024 && v <= 65535 {
			ranges = append(ranges, devPreviewPortRange{start: v, end: v})
			singles = append(singles, v)
		}
	}
	return ranges, singles
}

func effectiveDevPreviewRanges() ([]devPreviewPortRange, []int) {
	extraRanges, extraSingles := parseDevPreviewEnvRanges(os.Getenv("MULTIGRAVITY_DEV_PREVIEW_PORTS"))
	out := make([]devPreviewPortRange, 0, len(defaultDevPreviewAllowedRanges)+len(extraRanges))
	out = append(out, defaultDevPreviewAllowedRanges...)
	out = append(out, extraRanges...)
	return out, extraSingles
}

func devPreviewAllowedSummary() string {
	ranges, _ := effectiveDevPreviewRanges()
	parts := make([]string, 0, len(ranges))
	for _, r := range ranges {
		if r.start == r.end {
			parts = append(parts, strconv.Itoa(r.start))
		} else {
			parts = append(parts, fmt.Sprintf("%d-%d", r.start, r.end))
		}
	}
	return strings.Join(parts, ", ")
}

func (p *Proxy) isProtectedLocalPortForRequest(port int, r *http.Request) bool {
	reqHost := ""
	if r != nil {
		reqHost = r.Host
		if addr, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr); ok && addr != nil && addr.Port > 0 && addr.Port == port {
			return true
		}
	}
	return p.isProtectedLocalPort(port, reqHost)
}

func (p *Proxy) isDevPreviewPortAllowed(port int, r *http.Request) bool {
	if port < 1024 || port > 65535 {
		return false
	}
	if devPreviewBlockedPorts[port] {
		return false
	}
	// Never allow proxying back into the gateway's own listening ports (HTTP/TLS, LAN,
	// Relay/Tunnel, or RPC-Mux) or any active/sibling Antigravity language_server port.
	if p.isProtectedLocalPortForRequest(port, r) {
		return false
	}
	ranges, _ := effectiveDevPreviewRanges()
	for _, rg := range ranges {
		if port >= rg.start && port <= rg.end {
			return true
		}
	}
	return false
}

// DevPreviewPortItem describes a live whitelisted localhost dev server discovered on the host.
type DevPreviewPortItem struct {
	Port        int    `json:"port"`
	URL         string `json:"url"`
	PreviewPath string `json:"previewPath"`
	Title       string `json:"title"`
	Framework   string `json:"framework"`
	HmrLikely   bool   `json:"hmrLikely"`
}

type devPreviewCacheEntry struct {
	at    time.Time
	items []DevPreviewPortItem
}

type rememberedDevPreviewPort struct {
	Port       int    `json:"port"`
	Title      string `json:"title,omitempty"`
	Framework  string `json:"framework,omitempty"`
	HmrLikely  bool   `json:"hmrLikely,omitempty"`
	OpenedAtMs int64  `json:"openedAtMs,omitempty"`
}

type rememberedDevPreviewPortsDisk struct {
	Version int                        `json:"version"`
	Ports   []rememberedDevPreviewPort `json:"ports"`
}

var (
	devPreviewCacheMu sync.Mutex
	devPreviewCache   = map[string]devPreviewCacheEntry{}

	devPreviewRememberedMu       sync.RWMutex
	devPreviewRememberedLoaded   bool
	devPreviewRememberedFilePath string
	devPreviewRememberedMap      map[int]rememberedDevPreviewPort
	devPreviewRememberedRev      uint64
)

func devPreviewRememberedStorePath() string {
	return filepath.Join(config.GetDataDir(), "dev_preview_ports.json")
}

func invalidateDevPreviewCache() {
	devPreviewCacheMu.Lock()
	devPreviewCache = map[string]devPreviewCacheEntry{}
	devPreviewCacheMu.Unlock()
}

// ResetDevPreviewRememberedPortsCache clears the in-memory remembered dev-preview port cache
// and discovery cache. Intended for unit tests switching MULTIGRAVITY_DATA_DIR.
func ResetDevPreviewRememberedPortsCache() {
	devPreviewRememberedMu.Lock()
	devPreviewRememberedLoaded = false
	devPreviewRememberedFilePath = ""
	devPreviewRememberedMap = nil
	devPreviewRememberedRev++
	devPreviewRememberedMu.Unlock()
	invalidateDevPreviewCache()
}

func ensureDevPreviewRememberedLoadedLocked() {
	wantPath := devPreviewRememberedStorePath()
	if devPreviewRememberedLoaded && devPreviewRememberedFilePath == wantPath {
		return
	}
	devPreviewRememberedFilePath = wantPath
	devPreviewRememberedMap = make(map[int]rememberedDevPreviewPort)
	devPreviewRememberedLoaded = true

	data, err := os.ReadFile(wantPath)
	if err != nil {
		return
	}
	var disk rememberedDevPreviewPortsDisk
	if err := json.Unmarshal(data, &disk); err != nil {
		return
	}
	for _, entry := range disk.Ports {
		if entry.Port < 1024 || entry.Port > 65535 || devPreviewBlockedPorts[entry.Port] {
			continue
		}
		devPreviewRememberedMap[entry.Port] = rememberedDevPreviewPort{
			Port:       entry.Port,
			Title:      strings.TrimSpace(entry.Title),
			Framework:  strings.TrimSpace(entry.Framework),
			HmrLikely:  entry.HmrLikely,
			OpenedAtMs: entry.OpenedAtMs,
		}
	}
	trimRememberedDevPreviewPortsLocked()
}

func trimRememberedDevPreviewPortsLocked() {
	if len(devPreviewRememberedMap) <= devPreviewMaxRememberedPorts {
		return
	}
	list := make([]rememberedDevPreviewPort, 0, len(devPreviewRememberedMap))
	for _, v := range devPreviewRememberedMap {
		list = append(list, v)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].OpenedAtMs != list[j].OpenedAtMs {
			return list[i].OpenedAtMs > list[j].OpenedAtMs
		}
		return list[i].Port < list[j].Port
	})
	kept := make(map[int]rememberedDevPreviewPort, devPreviewMaxRememberedPorts)
	for _, v := range list[:devPreviewMaxRememberedPorts] {
		kept[v.Port] = v
	}
	devPreviewRememberedMap = kept
}

func saveDevPreviewRememberedLocked() {
	path := devPreviewRememberedFilePath
	if path == "" {
		path = devPreviewRememberedStorePath()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		slog.Warn("[Proxy] Failed to create data dir for dev_preview_ports.json", "err", err)
		return
	}
	list := make([]rememberedDevPreviewPort, 0, len(devPreviewRememberedMap))
	for _, v := range devPreviewRememberedMap {
		list = append(list, v)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].OpenedAtMs != list[j].OpenedAtMs {
			return list[i].OpenedAtMs > list[j].OpenedAtMs
		}
		return list[i].Port < list[j].Port
	})
	data, err := json.MarshalIndent(rememberedDevPreviewPortsDisk{
		Version: 1,
		Ports:   list,
	}, "", "  ")
	if err != nil {
		return
	}
	if err := writeFileAtomicSync(path, data, 0o600); err != nil {
		slog.Warn("[Proxy] Failed to atomically save dev_preview_ports.json", "err", err)
	}
}

func rememberDevPreviewPort(port int, title, framework string, hmrLikely bool) {
	if port < 1024 || port > 65535 || devPreviewBlockedPorts[port] {
		return
	}
	title = strings.TrimSpace(title)
	if title == fmt.Sprintf("localhost:%d", port) {
		title = ""
	}
	framework = strings.TrimSpace(framework)
	if framework == "Dev Server" {
		framework = ""
	}

	// Fast path under RLock: avoids write-lock contention and disk I/O during Vite ESM asset bursts.
	wantPath := devPreviewRememberedStorePath()
	devPreviewRememberedMu.RLock()
	if devPreviewRememberedLoaded && devPreviewRememberedFilePath == wantPath {
		if existing, ok := devPreviewRememberedMap[port]; ok {
			titleUpgrade := title != "" && title != existing.Title
			frameworkUpgrade := framework != "" && framework != existing.Framework
			hmrUpgrade := hmrLikely && !existing.HmrLikely
			if !titleUpgrade && !frameworkUpgrade && !hmrUpgrade {
				devPreviewRememberedMu.RUnlock()
				return
			}
		}
	}
	devPreviewRememberedMu.RUnlock()

	devPreviewRememberedMu.Lock()
	ensureDevPreviewRememberedLoadedLocked()
	existing, existed := devPreviewRememberedMap[port]
	next := existing
	if !existed {
		next = rememberedDevPreviewPort{
			Port: port,
		}
	}
	changed := !existed
	if title != "" && title != next.Title {
		next.Title = title
		changed = true
	}
	if framework != "" && framework != next.Framework {
		next.Framework = framework
		changed = true
	}
	if hmrLikely && !next.HmrLikely {
		next.HmrLikely = true
		changed = true
	}
	if !changed {
		devPreviewRememberedMu.Unlock()
		return
	}
	next.OpenedAtMs = time.Now().UnixMilli()
	devPreviewRememberedMap[port] = next
	trimRememberedDevPreviewPortsLocked()
	devPreviewRememberedRev++
	saveDevPreviewRememberedLocked()
	devPreviewRememberedMu.Unlock()

	invalidateDevPreviewCache()
}

func forgetDevPreviewPorts(ports ...int) {
	if len(ports) == 0 {
		return
	}
	devPreviewRememberedMu.Lock()
	ensureDevPreviewRememberedLoadedLocked()
	changed := false
	for _, port := range ports {
		if _, ok := devPreviewRememberedMap[port]; ok {
			delete(devPreviewRememberedMap, port)
			changed = true
		}
	}
	if !changed {
		devPreviewRememberedMu.Unlock()
		return
	}
	devPreviewRememberedRev++
	saveDevPreviewRememberedLocked()
	devPreviewRememberedMu.Unlock()

	invalidateDevPreviewCache()
}

func snapshotRememberedDevPreviewPorts() ([]rememberedDevPreviewPort, uint64, string) {
	wantPath := devPreviewRememberedStorePath()
	devPreviewRememberedMu.RLock()
	if devPreviewRememberedLoaded && devPreviewRememberedFilePath == wantPath {
		list := make([]rememberedDevPreviewPort, 0, len(devPreviewRememberedMap))
		for _, v := range devPreviewRememberedMap {
			list = append(list, v)
		}
		rev := devPreviewRememberedRev
		devPreviewRememberedMu.RUnlock()
		sort.Slice(list, func(i, j int) bool {
			if list[i].OpenedAtMs != list[j].OpenedAtMs {
				return list[i].OpenedAtMs > list[j].OpenedAtMs
			}
			return list[i].Port < list[j].Port
		})
		return list, rev, wantPath
	}
	devPreviewRememberedMu.RUnlock()

	devPreviewRememberedMu.Lock()
	ensureDevPreviewRememberedLoadedLocked()
	list := make([]rememberedDevPreviewPort, 0, len(devPreviewRememberedMap))
	for _, v := range devPreviewRememberedMap {
		list = append(list, v)
	}
	rev := devPreviewRememberedRev
	storePath := devPreviewRememberedFilePath
	devPreviewRememberedMu.Unlock()

	sort.Slice(list, func(i, j int) bool {
		if list[i].OpenedAtMs != list[j].OpenedAtMs {
			return list[i].OpenedAtMs > list[j].OpenedAtMs
		}
		return list[i].Port < list[j].Port
	})
	return list, rev, storePath
}

func isDevPreviewPortClosedDialErr(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return false
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) && opErr.Op == "dial" {
		return true
	}
	low := strings.ToLower(err.Error())
	return strings.Contains(low, "connection refused") || strings.Contains(low, "actively refused")
}

func extractDevPreviewHTMLMeta(htmlStr string, headers http.Header) (title, framework string, hmrLikely bool) {
	snippet := htmlStr
	if len(snippet) > 24*1024 {
		snippet = snippet[:24*1024]
	}
	title = extractHTMLTitle(snippet)
	framework, hmrLikely = detectDevPreviewFramework(strings.ToLower(snippet), headers)
	return title, framework, hmrLikely
}

func detectDevPreviewFramework(bodyLower string, headers http.Header) (framework string, hmrLikely bool) {
	powered := strings.ToLower(headers.Get("X-Powered-By"))
	server := strings.ToLower(headers.Get("Server"))
	switch {
	case strings.Contains(bodyLower, "/@vite/client") || strings.Contains(bodyLower, "/@react-refresh"):
		return "Vite", true
	case strings.Contains(bodyLower, "/_next/") || strings.Contains(powered, "next.js"):
		return "Next.js", true
	case strings.Contains(bodyLower, "/_nuxt/") || strings.Contains(powered, "nuxt"):
		return "Nuxt", true
	case strings.Contains(bodyLower, "astro-island") || strings.Contains(bodyLower, "/@astro/"):
		return "Astro", true
	case strings.Contains(bodyLower, "ng-version"):
		return "Angular", true
	case strings.Contains(bodyLower, "storybook") || strings.Contains(bodyLower, "sb-show-main"):
		return "Storybook", true
	case strings.Contains(bodyLower, "webpack") || strings.Contains(bodyLower, "hot-update"):
		return "Webpack", true
	case strings.Contains(server, "uvicorn") || strings.Contains(server, "werkzeug"):
		return "Python Dev", false
	default:
		return "Dev Server", false
	}
}

func extractHTMLTitle(body string) string {
	m := reDevPreviewHTMLTitle.FindStringSubmatch(body)
	if len(m) < 2 {
		return ""
	}
	title := strings.TrimSpace(html.UnescapeString(m[1]))
	title = strings.Join(strings.Fields(title), " ")
	if len([]rune(title)) > 64 {
		title = string([]rune(title)[:64]) + "…"
	}
	return title
}

func looksLikeDevPreviewHTML(snippetLower string) bool {
	trimmed := strings.TrimSpace(snippetLower)
	if trimmed == "" {
		return false
	}
	// Reject JSON payloads even when Express/Node sends Content-Type: text/html.
	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		return false
	}
	return strings.Contains(trimmed, "<!doctype html") ||
		strings.Contains(trimmed, "<html") ||
		strings.Contains(trimmed, "<head") ||
		strings.Contains(trimmed, "<body") ||
		strings.Contains(trimmed, "<title")
}

func isIgnoredDevPreviewSystemServer(headers http.Header) bool {
	server := strings.ToLower(strings.TrimSpace(headers.Get("Server")))
	if server == "" {
		return false
	}
	// macOS AirPlay Receiver listens on *:5000 (and *:7000) and replies 403 Server: AirTunes/...
	return strings.HasPrefix(server, "airtunes/") || strings.Contains(server, "airtunes") || strings.Contains(server, "airplay")
}

func shouldIncludeDevPreviewProbe(statusCode int, headers http.Header, snippetLower, framework string, hmrLikely bool) bool {
	if statusCode < 200 || statusCode >= 600 {
		return false
	}
	if isIgnoredDevPreviewSystemServer(headers) {
		return false
	}
	// 2xx: accept normal web/dev responses, skipping empty 204/205 and pure JSON API endpoints
	// unless a known frontend framework was detected.
	if statusCode >= 200 && statusCode < 300 {
		if statusCode == http.StatusNoContent || statusCode == http.StatusResetContent {
			return false
		}
		if hmrLikely || looksLikeDevPreviewHTML(snippetLower) {
			return true
		}
		ct := strings.ToLower(strings.TrimSpace(headers.Get("Content-Type")))
		trimmed := strings.TrimSpace(snippetLower)
		if strings.Contains(ct, "application/json") || strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
			return false
		}
		return trimmed != ""
	}
	// 3xx: accept redirects (e.g. dev app redirecting "/" -> "/login") when Location is present.
	if statusCode >= 300 && statusCode < 400 {
		return strings.TrimSpace(headers.Get("Location")) != ""
	}
	// 4xx/5xx: keep recognized frontend dev servers (e.g. Vite/Next SSR compile error overlay).
	if hmrLikely {
		return true
	}
	// Reject auth/protocol errors from local APIs, proxies, or OS daemons (manual port entry still works).
	switch statusCode {
	case http.StatusBadRequest,
		http.StatusUnauthorized,
		http.StatusForbidden,
		http.StatusMethodNotAllowed,
		http.StatusProxyAuthRequired,
		http.StatusUpgradeRequired:
		return false
	}
	// Other 4xx/5xx (e.g. 404/500 custom dev server error pages) must serve genuine HTML markup.
	ct := strings.ToLower(strings.TrimSpace(headers.Get("Content-Type")))
	if !strings.Contains(ct, "text/html") && !strings.Contains(ct, "application/xhtml+xml") {
		return false
	}
	if !looksLikeDevPreviewHTML(snippetLower) {
		return false
	}
	if statusCode == http.StatusNotFound && strings.Contains(snippetLower, "<pre>cannot get /</pre>") {
		return false
	}
	return true
}

var devPreviewProbeHTTPClient = &http.Client{
	Transport: devPreviewLoopbackTransport,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// stripLoopbackProxySensitiveHeaders strips gateway authentication credentials, internal
// routing headers, proxy/CDN forwarding/host-smuggling headers, and gateway-scoped cookies
// before reverse-proxying to an untrusted local dev server or sidecar UI process.
func stripLoopbackProxySensitiveHeaders(req *http.Request) {
	if req == nil || req.Header == nil {
		return
	}
	for k := range req.Header {
		lk := strings.ToLower(k)
		switch {
		case lk == "authorization",
			lk == "proxy-authorization",
			lk == "x-device-token",
			lk == "x-auth-token",
			lk == "x-admin-token",
			lk == "x-codeium-csrf-token",
			lk == "x-sidecar-token",
			lk == "forwarded",
			lk == "x-forwarded-for",
			lk == "x-forwarded-host",
			lk == "x-forwarded-proto",
			lk == "x-forwarded-port",
			lk == "x-real-ip",
			lk == "true-client-ip",
			lk == "cdn-loop",
			lk == "x-original-url",
			lk == "x-rewrite-url",
			strings.HasPrefix(lk, "x-mgy-"),
			strings.HasPrefix(lk, "x-antigravity-"),
			strings.HasPrefix(lk, "x-gateway-"),
			strings.HasPrefix(lk, "x-relay-"),
			strings.HasPrefix(lk, "x-hub-"),
			strings.HasPrefix(lk, "x-forwarded-"),
			strings.HasPrefix(lk, "cf-"):
			delete(req.Header, k)
		}
	}
	// Prevent httputil.ReverseProxy from synthesizing X-Forwarded-For after Director returns.
	req.Header["X-Forwarded-For"] = nil

	if cookies := req.Cookies(); len(cookies) > 0 {
		req.Header.Del("Cookie")
		for _, c := range cookies {
			lowerName := strings.ToLower(strings.TrimSpace(c.Name))
			if lowerName == "csrftoken" || lowerName == "csrf_token" ||
				strings.HasPrefix(lowerName, "agy_") ||
				strings.HasPrefix(lowerName, "mgy_") ||
				strings.HasPrefix(lowerName, "__mgy_") {
				continue
			}
			req.AddCookie(c)
		}
	}
}

func probeLocalDevServerPort(ctx context.Context, port int, remembered *rememberedDevPreviewPort) (item DevPreviewPortItem, alive bool, closed bool) {
	conn, err := dialLoopbackOnly(ctx, port, 180*time.Millisecond)
	if err != nil {
		if ctx.Err() == nil && isDevPreviewPortClosedDialErr(err) {
			return DevPreviewPortItem{}, false, true
		}
		return DevPreviewPortItem{}, false, false
	}
	_ = conn.Close()

	fallbackItem := func() DevPreviewPortItem {
		title := fmt.Sprintf("localhost:%d", port)
		framework := "Dev Server"
		hmrLikely := false
		if remembered != nil {
			if strings.TrimSpace(remembered.Title) != "" {
				title = remembered.Title
			}
			if strings.TrimSpace(remembered.Framework) != "" {
				framework = remembered.Framework
			}
			hmrLikely = remembered.HmrLikely
		}
		return DevPreviewPortItem{
			Port:        port,
			URL:         fmt.Sprintf("http://localhost:%d/", port),
			PreviewPath: fmt.Sprintf("/gateway/dev-preview/%d/", port),
			Title:       title,
			Framework:   framework,
			HmrLikely:   hmrLikely,
		}
	}

	probeCtx, cancel := context.WithTimeout(ctx, 450*time.Millisecond)
	defer cancel()

	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/", port), nil)
	if err != nil {
		if remembered != nil {
			return fallbackItem(), true, false
		}
		return DevPreviewPortItem{}, false, false
	}
	req.Host = fmt.Sprintf("localhost:%d", port)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,*/*;q=0.8")
	req.Header.Set("User-Agent", "Multigravity-DevPreview-Probe/1.0")

	resp, err := devPreviewProbeHTTPClient.Do(req)
	if err != nil {
		if ctx.Err() == nil && isDevPreviewPortClosedDialErr(err) {
			return DevPreviewPortItem{}, false, true
		}
		// Loopback TCP dial just succeeded; if a user-opened server is slow/busy compiling on GET /,
		// keep it listed using cached metadata instead of dropping it prematurely.
		if remembered != nil && ctx.Err() == nil {
			return fallbackItem(), true, false
		}
		return DevPreviewPortItem{}, false, false
	}
	defer resp.Body.Close()

	if resp.StatusCode < 100 || resp.StatusCode >= 600 || isIgnoredDevPreviewSystemServer(resp.Header) {
		drainResponseBody(resp.Body)
		return DevPreviewPortItem{}, false, isIgnoredDevPreviewSystemServer(resp.Header)
	}
	snippetBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 24*1024))
	snippet := string(snippetBytes)
	snippetLower := strings.ToLower(snippet)

	framework, hmrLikely := detectDevPreviewFramework(snippetLower, resp.Header)
	if remembered == nil {
		if !shouldIncludeDevPreviewProbe(resp.StatusCode, resp.Header, snippetLower, framework, hmrLikely) {
			return DevPreviewPortItem{}, false, false
		}
	}
	title := extractHTMLTitle(snippet)
	if remembered != nil {
		if title == "" && strings.TrimSpace(remembered.Title) != "" {
			title = remembered.Title
		}
		if framework == "Dev Server" && strings.TrimSpace(remembered.Framework) != "" {
			framework = remembered.Framework
		}
		if !hmrLikely && remembered.HmrLikely {
			hmrLikely = true
		}
	}
	if title == "" {
		title = fmt.Sprintf("localhost:%d", port)
	}
	return DevPreviewPortItem{
		Port:        port,
		URL:         fmt.Sprintf("http://localhost:%d/", port),
		PreviewPath: fmt.Sprintf("/gateway/dev-preview/%d/", port),
		Title:       title,
		Framework:   framework,
		HmrLikely:   hmrLikely,
	}, true, false
}

// HandleDevPreviewPorts handles GET /gateway/dev-preview/ports[?extraPorts=3005,5176&refresh=1].
// It probes user-opened remembered ports and common whitelisted localhost dev ports concurrently
// and returns live HTTP dev servers, automatically pruning remembered ports once closed on host.
func (p *Proxy) HandleDevPreviewPorts(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	rememberedList, rememberedRev, rememberedStorePath := snapshotRememberedDevPreviewPorts()
	rememberedByPort := make(map[int]rememberedDevPreviewPort, len(rememberedList))
	for _, rp := range rememberedList {
		rememberedByPort[rp.Port] = rp
	}

	seen := make(map[int]bool, devPreviewMaxProbeCandidates)
	candidates := make([]int, 0, devPreviewMaxProbeCandidates)
	addCandidate := func(port int) {
		if len(candidates) >= devPreviewMaxProbeCandidates || seen[port] {
			return
		}
		if p.isDevPreviewPortAllowed(port, r) {
			seen[port] = true
			candidates = append(candidates, port)
		}
	}

	// 1. User-opened remembered ports (stay resident while the host port remains open)
	for _, rp := range rememberedList {
		addCandidate(rp.Port)
	}
	// 2. Optional client-supplied extraPorts (e.g. extracted from active chat/running tasks)
	var extraKeyParts []string
	if rawExtra := strings.TrimSpace(r.URL.Query().Get("extraPorts")); rawExtra != "" {
		count := 0
		for _, tok := range strings.Split(rawExtra, ",") {
			if count >= 16 {
				break
			}
			v, err := strconv.Atoi(strings.TrimSpace(tok))
			if err != nil {
				continue
			}
			if p.isDevPreviewPortAllowed(v, r) {
				addCandidate(v)
				extraKeyParts = append(extraKeyParts, strconv.Itoa(v))
				count++
			}
		}
	}
	// 3. Env-configured single ports
	_, envSingles := effectiveDevPreviewRanges()
	for _, port := range envSingles {
		addCandidate(port)
	}
	// 4. Built-in common frontend dev ports
	for _, port := range commonDevPreviewProbePorts {
		addCandidate(port)
	}

	sort.Strings(extraKeyParts)
	cacheKey := strings.Join(extraKeyParts, ",") + "|" + os.Getenv("MULTIGRAVITY_DEV_PREVIEW_PORTS") + "|" + rememberedStorePath + "|" + strconv.FormatUint(rememberedRev, 10)
	forceRefresh := r.URL.Query().Get("refresh") == "1"

	if !forceRefresh {
		devPreviewCacheMu.Lock()
		if ent, ok := devPreviewCache[cacheKey]; ok && time.Since(ent.at) < devPreviewCacheTTL {
			itemsCopy := make([]DevPreviewPortItem, len(ent.items))
			copy(itemsCopy, ent.items)
			devPreviewCacheMu.Unlock()
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{
				"ok":             true,
				"ports":          itemsCopy,
				"allowedSummary": devPreviewAllowedSummary(),
			})
			return
		}
		devPreviewCacheMu.Unlock()
	}

	probeCtx, cancel := context.WithTimeout(r.Context(), 1500*time.Millisecond)
	defer cancel()

	var (
		wg               sync.WaitGroup
		mu               sync.Mutex
		sem              = make(chan struct{}, 12)
		results          = make([]DevPreviewPortItem, 0, 4)
		closedRemembered []int
	)
	for _, port := range candidates {
		wg.Add(1)
		go func(pt int) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-probeCtx.Done():
				return
			}
			var remPtr *rememberedDevPreviewPort
			if rem, ok := rememberedByPort[pt]; ok {
				remCopy := rem
				remPtr = &remCopy
			}
			item, alive, closed := probeLocalDevServerPort(probeCtx, pt, remPtr)
			if alive {
				mu.Lock()
				results = append(results, item)
				mu.Unlock()
			} else if closed && remPtr != nil {
				mu.Lock()
				closedRemembered = append(closedRemembered, pt)
				mu.Unlock()
			}
		}(port)
	}
	wg.Wait()

	if len(closedRemembered) > 0 {
		forgetDevPreviewPorts(closedRemembered...)
	}

	sort.Slice(results, func(i, j int) bool {
		return results[i].Port < results[j].Port
	})

	devPreviewCacheMu.Lock()
	if len(devPreviewCache) > 32 {
		devPreviewCache = map[string]devPreviewCacheEntry{}
	}
	devPreviewCache[cacheKey] = devPreviewCacheEntry{
		at:    time.Now(),
		items: append([]DevPreviewPortItem(nil), results...),
	}
	devPreviewCacheMu.Unlock()

	writeJSONStatus(w, http.StatusOK, map[string]interface{}{
		"ok":             true,
		"ports":          results,
		"allowedSummary": devPreviewAllowedSummary(),
	})
}

func parseDevPreviewPortAndRest(rawPath string) (port int, rest string, hasTrailingSlash bool, ok bool) {
	if !strings.HasPrefix(rawPath, devPreviewPathPrefix) {
		return 0, "", false, false
	}
	trimmed := rawPath[len(devPreviewPathPrefix):]
	if trimmed == "" || strings.HasPrefix(trimmed, "/") {
		return 0, "", false, false
	}
	portSeg := trimmed
	if idx := strings.IndexByte(trimmed, '/'); idx >= 0 {
		portSeg = trimmed[:idx]
		rest = trimmed[idx+1:]
		hasTrailingSlash = true
	}
	if len(portSeg) == 0 || len(portSeg) > 5 {
		return 0, "", false, false
	}
	for i := 0; i < len(portSeg); i++ {
		if portSeg[i] < '0' || portSeg[i] > '9' {
			return 0, "", false, false
		}
	}
	v, err := strconv.Atoi(portSeg)
	if err != nil || v < 1 || v > 65535 {
		return 0, "", false, false
	}
	return v, rest, hasTrailingSlash, true
}

// HandleDevPreviewProxy reverse-proxies /gateway/dev-preview/<port>[/<rest>] (including WebSocket HMR)
// strictly to loopback localhost:<port> when <port> satisfies the whitelisted dev port policy.
func (p *Proxy) HandleDevPreviewProxy(w http.ResponseWriter, r *http.Request) {
	uiLang := resolveRequestUILang(r)
	port, rest, hasTrailingSlash, ok := parseDevPreviewPortAndRest(r.URL.Path)
	if !ok {
		http.Error(w, i18n.CatFor(uiLang, "api.dev_preview.invalid_port"), http.StatusBadRequest)
		return
	}
	if !p.isDevPreviewPortAllowed(port, r) {
		msg := i18n.CatKVFor(uiLang, "api.dev_preview.port_not_allowed", "port", port, "allowed", devPreviewAllowedSummary())
		http.Error(w, msg, http.StatusForbidden)
		return
	}

	// Capture gateway credentials from the incoming request before ReverseProxy strips them,
	// so stripDevPreviewRawQuery can strip leaked Multigravity tokens without clobbering
	// upstream app/Vite query tokens (e.g. Vite 6 HMR WebSocket ?token=<wsToken>).
	reqBearer := auth.BearerToken(r)
	var reqCookieToken string
	if c, err := r.Cookie(auth.DeviceCookieName); err == nil {
		reqCookieToken = strings.TrimSpace(c.Value)
	}
	authenticatedByQueryToken := auth.TokenSourceFromContext(r.Context()) == auth.TokenSourceQuery
	shouldStripTokenVal := func(val string) bool {
		return isDevPreviewGatewayTokenParam(val, authenticatedByQueryToken, reqBearer, reqCookieToken)
	}

	// Ensure bare "/gateway/dev-preview/<port>" redirects to "<port>/" so relative assets resolve properly.
	if rest == "" && !hasTrailingSlash && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
		redir := r.URL.Path + "/"
		if cleanQuery := stripDevPreviewRawQuery(r.URL.RawQuery, shouldStripTokenVal); cleanQuery != "" {
			redir += "?" + cleanQuery
		}
		http.Redirect(w, r, redir, http.StatusTemporaryRedirect)
		return
	}

	rootMount := isDevPreviewRootMountRequest(r)
	subPath := "/"
	if rest != "" {
		subPath = "/" + rest
	}
	subRawPath := extractDevPreviewSubRawPath(r.URL.RawPath, port, subPath)
	basePrefix := fmt.Sprintf("/gateway/dev-preview/%d", port)
	proxyTarget := &url.URL{
		Scheme: "http",
		Host:   fmt.Sprintf("127.0.0.1:%d", port),
	}
	localHostHeader := fmt.Sprintf("localhost:%d", port)
	localOrigin := "http://" + localHostHeader

	rp := httputil.NewSingleHostReverseProxy(proxyTarget)
	rp.Transport = devPreviewLoopbackTransport
	rp.FlushInterval = -1
	origDirector := rp.Director
	rp.Director = func(req *http.Request) {
		cleanRawQuery := stripDevPreviewRawQuery(req.URL.RawQuery, shouldStripTokenVal)

		origDirector(req)
		req.URL.Path = subPath
		req.URL.RawPath = subRawPath
		req.URL.RawQuery = cleanRawQuery

		// Strip gateway auth, forwarding/smuggling headers, and gateway cookies before forwarding.
		stripLoopbackProxySensitiveHeaders(req)
		if req.Header.Get("Origin") != "" {
			req.Header.Set("Origin", localOrigin)
		}
		if req.Header.Get("Referer") != "" {
			req.Header.Set("Referer", localOrigin+subPath)
		}
		// Negotiate gzip or identity so HTML/JS/CSS responses can be safely rewritten (no br/zstd).
		if strings.Contains(strings.ToLower(req.Header.Get("Accept")), "text/event-stream") ||
			strings.EqualFold(strings.TrimSpace(req.Header.Get("Accept-Encoding")), "identity") {
			req.Header.Set("Accept-Encoding", "identity")
		} else if ae := req.Header.Get("Accept-Encoding"); ae != "" {
			if strings.Contains(strings.ToLower(ae), "gzip") {
				req.Header.Set("Accept-Encoding", "gzip")
			} else {
				req.Header.Del("Accept-Encoding")
			}
		}
		// Vite 6 / Webpack check Host against localhost:<port>.
		req.Host = localHostHeader
	}
	rp.ModifyResponse = func(resp *http.Response) error {
		resp.Header.Del(devPreviewUpstreamSetCookiesHeader)
		if rootMount {
			if encodedCookies := encodeSafeUpstreamSetCookies(resp.Header.Values("Set-Cookie")); encodedCookies != "" {
				resp.Header.Set(devPreviewUpstreamSetCookiesHeader, encodedCookies)
			}
		}
		resp.Header.Del("Set-Cookie")
		resp.Header.Del("Service-Worker-Allowed")
		resp.Header.Del("Access-Control-Allow-Origin")
		resp.Header.Del("Access-Control-Allow-Credentials")
		resp.Header.Del("X-Antigravity-Cloud-URL")
		resp.Header.Del("X-Antigravity-Lan-URL")
		resp.Header.Del("X-Frame-Options")

		if loc := resp.Header.Get("Location"); loc != "" {
			if rewrittenLoc := rewriteDevPreviewLocation(loc, port, basePrefix); rewrittenLoc != loc {
				resp.Header.Set("Location", rewrittenLoc)
			}
		}

		var injectedShimHash string
		var observedTitle, observedFramework string
		var observedHmr bool
		if (resp.Request == nil || resp.Request.Method != http.MethodHead) &&
			resp.StatusCode >= 200 && resp.StatusCode < 300 &&
			resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusResetContent {
			ct := strings.ToLower(resp.Header.Get("Content-Type"))
			if rootMount {
				if strings.Contains(ct, "text/html") {
					injectedShimHash, observedTitle, observedFramework, observedHmr = rewriteDevPreviewRootMountHTMLResponse(resp, port)
				}
			} else {
				switch {
				case strings.Contains(ct, "text/html"):
					injectedShimHash, observedTitle, observedFramework, observedHmr = rewriteDevPreviewHTMLResponse(resp, port, basePrefix)
				case isDevPreviewJSContentType(ct):
					rewriteDevPreviewTextBody(resp, func(src string) string {
						rewritten := rewriteDevPreviewJSModuleImports(src, basePrefix)
						return rewriteDevPreviewViteCSSInJS(rewritten, basePrefix)
					})
				case strings.Contains(ct, "text/css"):
					rewriteDevPreviewTextBody(resp, func(src string) string {
						return rewriteDevPreviewCSSPaths(src, basePrefix)
					})
				}
			}
		}

		// Remember successfully opened local dev-preview ports so they remain listed in
		// /gateway/dev-preview/ports until the port actually closes on the host.
		if resp.StatusCode >= 100 && resp.StatusCode < 600 && !isIgnoredDevPreviewSystemServer(resp.Header) {
			if observedFramework == "" {
				fw, hmr := detectDevPreviewFramework("", resp.Header)
				if fw != "Dev Server" {
					observedFramework = fw
					observedHmr = observedHmr || hmr
				}
			}
			rememberDevPreviewPort(port, observedTitle, observedFramework, observedHmr)
		}

		if upstreamCSPs := resp.Header.Values("Content-Security-Policy"); len(upstreamCSPs) > 0 {
			resp.Header.Del("Content-Security-Policy")
			for _, rawCSP := range upstreamCSPs {
				if adapted := adaptUpstreamSidecarCSP(rawCSP, injectedShimHash); adapted != "" {
					resp.Header.Add("Content-Security-Policy", adapted)
				}
			}
		}
		if reportCSPs := resp.Header.Values("Content-Security-Policy-Report-Only"); len(reportCSPs) > 0 {
			resp.Header.Del("Content-Security-Policy-Report-Only")
			for _, rawCSP := range reportCSPs {
				if adapted := adaptUpstreamSidecarCSP(rawCSP, injectedShimHash); adapted != "" {
					resp.Header.Add("Content-Security-Policy-Report-Only", adapted)
				}
			}
		}
		return nil
	}
	rp.ErrorHandler = func(rw http.ResponseWriter, req *http.Request, err error) {
		if err != nil && !errors.Is(err, context.Canceled) && (req == nil || req.Context().Err() == nil) {
			if isDevPreviewPortClosedDialErr(err) {
				forgetDevPreviewPorts(port)
			}
		}
		msg := i18n.CatKVFor(uiLang, "api.dev_preview.unreachable", "port", port)
		http.Error(rw, msg, http.StatusBadGateway)
	}
	rp.ServeHTTP(w, r)
}

func isDevPreviewRootMountRequest(r *http.Request) bool {
	return r != nil && strings.EqualFold(strings.TrimSpace(r.Header.Get(devPreviewMountHeader)), "root")
}

func extractDevPreviewSubRawPath(rawPath string, port int, subPath string) string {
	if rawPath == "" {
		return ""
	}
	prefix := fmt.Sprintf("/gateway/dev-preview/%d", port)
	var candidate string
	switch {
	case rawPath == prefix:
		candidate = "/"
	case strings.HasPrefix(rawPath, prefix+"/"):
		candidate = rawPath[len(prefix):]
	default:
		return ""
	}
	if unescaped, err := url.PathUnescape(candidate); err == nil && unescaped == subPath {
		return candidate
	}
	return ""
}

func isDevPreviewGatewayTokenParam(val string, authenticatedByQueryToken bool, reqBearer, reqCookieToken string) bool {
	if authenticatedByQueryToken {
		return true
	}
	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		return false
	}
	if strings.HasPrefix(trimmed, "tok_") ||
		strings.HasPrefix(trimmed, auth.GuestTokenPrefix) ||
		strings.HasPrefix(trimmed, "mgy_") ||
		strings.HasPrefix(trimmed, "mgyr1.") {
		return true
	}
	if adminTok := auth.GetAdminToken(); adminTok != "" && auth.ConstantTimeTokenEquals(trimmed, adminTok) {
		return true
	}
	if reqBearer != "" && auth.ConstantTimeTokenEquals(trimmed, reqBearer) {
		return true
	}
	if reqCookieToken != "" && auth.ConstantTimeTokenEquals(trimmed, reqCookieToken) {
		return true
	}
	return false
}

// stripDevPreviewRawQuery removes gateway-only parameters (ticket, auth_token, mgy_node, and
// Multigravity-owned ?token= values) from rawQuery WITHOUT re-sorting or mutating surviving
// segments. Preserving key order and valueless flags is mandatory for Vite dev servers, whose
// Vue SFC style requests (?vue&type=style&index=0&scoped=...&lang.css) and asset queries
// (?raw, ?url, ?worker, ?html-proxy&index=0.js) break if url.Values.Encode() reorders keys or
// appends '=' after valueless flags.
func stripDevPreviewRawQuery(rawQuery string, shouldStripToken func(val string) bool) string {
	if rawQuery == "" {
		return ""
	}
	parts := strings.Split(rawQuery, "&")
	var kept []string
	changed := false
	for i, seg := range parts {
		rawKey := seg
		rawVal := ""
		hasEq := false
		if eq := strings.IndexByte(seg, '='); eq >= 0 {
			rawKey = seg[:eq]
			rawVal = seg[eq+1:]
			hasEq = true
		}
		unescKey, err := url.QueryUnescape(rawKey)
		if err != nil {
			unescKey = rawKey
		}
		normKey := strings.ToLower(strings.TrimSpace(unescKey))
		strip := false
		switch normKey {
		case "ticket", "auth_token", "mgy_node":
			strip = true
		case "token":
			if hasEq && shouldStripToken != nil {
				unescVal, vErr := url.QueryUnescape(rawVal)
				if vErr != nil {
					unescVal = rawVal
				}
				strip = shouldStripToken(unescVal)
			}
		}
		if strip {
			if !changed {
				kept = make([]string, 0, len(parts)-1)
				kept = append(kept, parts[:i]...)
				changed = true
			}
			continue
		}
		if changed {
			kept = append(kept, seg)
		}
	}
	if !changed {
		return rawQuery
	}
	return strings.Join(kept, "&")
}

func rewriteDevPreviewViteCSSInJS(src, basePrefix string) string {
	if !strings.Contains(src, "__vite__css") && !strings.Contains(src, "__vite__updateStyle") {
		return src
	}
	return reDevPreviewViteCSSInJSURL.ReplaceAllStringFunc(src, func(m string) string {
		sub := reDevPreviewViteCSSInJSURL.FindStringSubmatch(m)
		if len(sub) != 5 {
			return m
		}
		openQuote := sub[2]
		closeQuote := strings.TrimSpace(strings.TrimSuffix(sub[4], ")"))
		if openQuote != closeQuote {
			return m
		}
		p := sub[3]
		if strings.HasPrefix(p, "//") || strings.HasPrefix(p, devPreviewPathPrefix) {
			return m
		}
		return sub[1] + sub[2] + basePrefix + p + sub[4]
	})
}

func isReservedDevPreviewCookieName(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" {
		return true
	}
	return lower == "csrftoken" ||
		lower == "csrf_token" ||
		lower == "__mgy_loopback_sid" ||
		strings.HasPrefix(lower, "agy_") ||
		strings.HasPrefix(lower, "mgy_")
}

func encodeSafeUpstreamSetCookies(values []string) string {
	if len(values) == 0 {
		return ""
	}
	safe := make([]string, 0, len(values))
	totalBytes := 0
	for _, raw := range values {
		if len(safe) >= devPreviewMaxUpstreamSetCookies {
			break
		}
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.ContainsAny(trimmed, "\r\n\x00") {
			continue
		}
		eq := strings.IndexByte(trimmed, '=')
		if eq <= 0 {
			continue
		}
		name := strings.TrimSpace(trimmed[:eq])
		if isReservedDevPreviewCookieName(name) {
			continue
		}
		if totalBytes+len(trimmed) > devPreviewMaxUpstreamSetCookieLen {
			break
		}
		safe = append(safe, trimmed)
		totalBytes += len(trimmed)
	}
	if len(safe) == 0 {
		return ""
	}
	b, err := json.Marshal(safe)
	if err != nil {
		return ""
	}
	return string(b)
}

func isDevPreviewJSContentType(ct string) bool {
	return strings.Contains(ct, "javascript") ||
		strings.Contains(ct, "ecmascript") ||
		strings.Contains(ct, "typescript")
}

func rewriteDevPreviewLocation(loc string, port int, basePrefix string) string {
	trimmed := strings.TrimSpace(loc)
	if trimmed == "" {
		return loc
	}
	if strings.HasPrefix(trimmed, "/") && !strings.HasPrefix(trimmed, "//") {
		if strings.HasPrefix(trimmed, devPreviewPathPrefix) {
			return trimmed
		}
		return basePrefix + trimmed
	}
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return loc
	}
	host := strings.ToLower(u.Hostname())
	if (host == "localhost" || host == "127.0.0.1" || host == "::1") && u.Port() == strconv.Itoa(port) {
		p := u.EscapedPath()
		if p == "" {
			p = "/"
		}
		if !strings.HasPrefix(p, devPreviewPathPrefix) {
			p = basePrefix + p
		}
		out := p
		if u.RawQuery != "" {
			out += "?" + u.RawQuery
		}
		if u.Fragment != "" {
			out += "#" + u.Fragment
		}
		return out
	}
	return loc
}

func rewriteDevPreviewJSModuleImports(src, basePrefix string) string {
	out := reDevPreviewJSImport.ReplaceAllStringFunc(src, func(m string) string {
		sub := reDevPreviewJSImport.FindStringSubmatch(m)
		if len(sub) != 5 || sub[2] != sub[4] {
			return m
		}
		spec := sub[3]
		if strings.HasPrefix(spec, "//") || strings.HasPrefix(spec, devPreviewPathPrefix) {
			return m
		}
		return sub[1] + sub[2] + basePrefix + spec + sub[4]
	})
	return reDevPreviewJSImportTpl.ReplaceAllStringFunc(out, func(m string) string {
		sub := reDevPreviewJSImportTpl.FindStringSubmatch(m)
		if len(sub) != 5 || sub[2] != sub[4] {
			return m
		}
		spec := sub[3]
		if strings.HasPrefix(spec, "//") || strings.HasPrefix(spec, devPreviewPathPrefix) {
			return m
		}
		return sub[1] + sub[2] + basePrefix + spec + sub[4]
	})
}

func rewriteDevPreviewCSSPaths(src, basePrefix string) string {
	out := reDevPreviewCSSURL.ReplaceAllStringFunc(src, func(m string) string {
		sub := reDevPreviewCSSURL.FindStringSubmatch(m)
		if len(sub) != 5 {
			return m
		}
		p := sub[3]
		if strings.HasPrefix(p, "//") || strings.HasPrefix(p, devPreviewPathPrefix) {
			return m
		}
		return sub[1] + sub[2] + basePrefix + p + sub[4]
	})
	out = reDevPreviewCSSImport.ReplaceAllStringFunc(out, func(m string) string {
		sub := reDevPreviewCSSImport.FindStringSubmatch(m)
		if len(sub) != 5 || sub[2] != sub[4] {
			return m
		}
		p := sub[3]
		if strings.HasPrefix(p, "//") || strings.HasPrefix(p, devPreviewPathPrefix) {
			return m
		}
		return sub[1] + sub[2] + basePrefix + p + sub[4]
	})
	return out
}

func readAndRewriteResponseBody(resp *http.Response, transform func(body string) (string, string)) string {
	if resp == nil || resp.Body == nil {
		return ""
	}
	enc := strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Encoding")))
	if enc != "" && enc != "identity" && enc != "gzip" {
		return ""
	}
	const maxRewriteBytes = devPreviewMaxRewriteBytes
	origBody := resp.Body
	raw, err := io.ReadAll(io.LimitReader(origBody, maxRewriteBytes+1))
	if err != nil || len(raw) > maxRewriteBytes {
		resp.Body = readCloserChain{
			Reader: io.MultiReader(bytes.NewReader(raw), origBody),
			Closer: origBody,
		}
		return ""
	}
	_ = origBody.Close()

	wasGzip := enc == "gzip"
	bodyBytes := raw
	if wasGzip {
		gr, gErr := gzip.NewReader(bytes.NewReader(raw))
		if gErr != nil {
			resp.Body = io.NopCloser(bytes.NewReader(raw))
			return ""
		}
		unpacked, uErr := io.ReadAll(io.LimitReader(gr, maxRewriteBytes+1))
		_ = gr.Close()
		if uErr != nil || len(unpacked) > maxRewriteBytes {
			resp.Body = io.NopCloser(bytes.NewReader(raw))
			return ""
		}
		bodyBytes = unpacked
	}

	nextStr, meta := transform(string(bodyBytes))
	out := []byte(nextStr)
	if wasGzip {
		resp.Header.Del("Content-Encoding")
	}
	resp.Header.Del("Transfer-Encoding")
	resp.ContentLength = int64(len(out))
	resp.Header.Set("Content-Length", strconv.Itoa(len(out)))
	resp.Body = io.NopCloser(bytes.NewReader(out))
	return meta
}

func rewriteDevPreviewTextBody(resp *http.Response, transform func(string) string) {
	readAndRewriteResponseBody(resp, func(body string) (string, string) {
		return transform(body), ""
	})
}

func rewriteDevPreviewHTMLResponse(resp *http.Response, port int, basePrefix string) (shimHash, title, framework string, hmrLikely bool) {
	shimHash = readAndRewriteResponseBody(resp, func(htmlStr string) (string, string) {
		title, framework, hmrLikely = extractDevPreviewHTMLMeta(htmlStr, resp.Header)
		escapedBasePrefix := html.EscapeString(basePrefix)
		htmlStr = reDevPreviewHTMLRootAttr.ReplaceAllStringFunc(htmlStr, func(m string) string {
			sub := reDevPreviewHTMLRootAttr.FindStringSubmatch(m)
			if len(sub) != 6 || sub[3] != sub[5] {
				return m
			}
			pathVal := sub[4]
			if strings.HasPrefix(pathVal, "//") || strings.HasPrefix(pathVal, devPreviewPathPrefix) {
				return m
			}
			return sub[1] + sub[2] + sub[3] + escapedBasePrefix + pathVal + sub[5]
		})
		// Rewrite inline ES module imports (e.g. Vite React Refresh preamble / inline module scripts).
		htmlStr = rewriteDevPreviewJSModuleImports(htmlStr, basePrefix)

		quotedPrefixBytes, err := json.Marshal(basePrefix)
		quotedPrefix := string(quotedPrefixBytes)
		if err != nil {
			quotedPrefix = strconv.Quote(basePrefix)
		}
		portStr := strconv.Itoa(port)
		shimCode := `(function(){var P=` + quotedPrefix + `;var PORT=` + strconv.Quote(portStr) + `;var DP="/gateway/dev-preview/";function isAbsOrProtoRel(u){return /^(?:https?:)?\/\//i.test(u);}function isSamePath(u){return typeof u==="string"&&u.indexOf("/")===0&&u.indexOf("//")!==0;}function isLocalDevHost(h,p){var lh=String(h||"").toLowerCase();return (lh==="localhost"||lh==="127.0.0.1"||lh==="[::1]"||lh==="::1")&&String(p||"")===PORT;}function vBase(){var lp=location.pathname||"/";var vp="/";if(lp===P||lp.indexOf(P+"/")===0)vp=lp.slice(P.length)||"/";return "https://devpreview.invalid"+vp+(location.search||"");}function rw(u){if(typeof u!=="string")return u;if(isSamePath(u)){if(u.indexOf(DP)===0)return u;try{var rp=new URL(u,"https://devpreview.invalid");return P+rp.pathname+rp.search+rp.hash;}catch(_){return P+u;}}try{var p=new URL(u,location.href);if(p.protocol!=="http:"&&p.protocol!=="https:")return u;if(isLocalDevHost(p.hostname,p.port)){var lp2=p.pathname.indexOf(DP)===0?p.pathname:(P+(p.pathname.indexOf("/")===0?p.pathname:"/"+p.pathname));return lp2+p.search+p.hash;}if(p.origin===location.origin){if(!isAbsOrProtoRel(u.trim())){var vp=new URL(u,vBase());return P+vp.pathname+vp.search+vp.hash;}if(p.pathname.indexOf("/")===0&&p.pathname.indexOf(DP)!==0)return P+p.pathname+p.search+p.hash;return p.pathname+p.search+p.hash;}}catch(_){}return u;}function rwWs(u){var s=String(u);try{var ep0=e2eeParent();var effHost=location.host||(ep0&&ep0.location?ep0.location.host:"");var effProto=(location.protocol==="https:"||(ep0&&ep0.location&&ep0.location.protocol==="https:"))?"wss:":"ws:";var baseHref=(location.href&&location.href!=="about:srcdoc")?location.href:(ep0&&ep0.location?ep0.location.origin+P+"/":"http://localhost:"+PORT+"/");var p=new URL(s,baseHref);if(p.protocol==="http:")p.protocol="ws:";else if(p.protocol==="https:")p.protocol="wss:";if((p.protocol==="ws:"||p.protocol==="wss:")&&(p.host===effHost||isLocalDevHost(p.hostname,p.port))){var path;if(!/^(?:(?:wss?|https?):)?\/\//i.test(s.trim())&&!isSamePath(s)){var vp=new URL(s,vBase());path=P+vp.pathname;}else if(p.pathname.indexOf(DP)===0){path=p.pathname;}else{path=P+(p.pathname.indexOf("/")===0?p.pathname:"/"+p.pathname);}return {url:effProto+"//"+effHost+path+p.search+p.hash,sameHost:true};}return {url:p.href,sameHost:false};}catch(_){return {url:s,sameHost:false};}}function e2eeParent(){try{if(window.parent&&window.parent!==window&&window.parent.__MGY_E2EE__&&typeof window.parent.__MGY_E2EE__.isRelayOrigin==="function"&&window.parent.__MGY_E2EE__.isRelayOrigin())return window.parent;}catch(_){}return null;}function normHeaders(h){var o={},km={};function add(k,v){var ks=String(k),vs=String(v),lk=ks.toLowerCase();if(Object.prototype.hasOwnProperty.call(km,lk)){o[km[lk]]=o[km[lk]]+", "+vs;}else{km[lk]=ks;o[ks]=vs;}}if(!h)return o;if(Array.isArray(h)){for(var j=0;j<h.length;j++){if(h[j]&&h[j].length>=2)add(h[j][0],h[j][1]);}return o;}try{if(typeof Headers!=="undefined"&&h instanceof Headers){h.forEach(function(v,k){add(k,v);});return o;}}catch(_){}if(typeof h==="object"){for(var k in h){if(Object.prototype.hasOwnProperty.call(h,k))add(k,h[k]);}}return o;}function isEventStreamAccept(h){if(!h||typeof h!=="object")return false;for(var k in h){if(Object.prototype.hasOwnProperty.call(h,k)&&k.toLowerCase()==="accept"){if(String(h[k]||"").toLowerCase().indexOf("text/event-stream")>=0)return true;}}return false;}if(typeof history!=="undefined"){var bp=history.pushState,br=history.replaceState;function patchHist(orig){return function(st,ti,u){if(typeof u==="string"&&u.length>0){u=rw(u);}return orig.call(this,st,ti,u);};}if(typeof bp==="function")history.pushState=patchHist(bp);if(typeof br==="function")history.replaceState=patchHist(br);}if(typeof window.fetch==="function"){var bf=window.fetch.bind(window);window.fetch=function(i,n){var isReq=!!(i&&typeof Request!=="undefined"&&i instanceof Request);var raw=typeof i==="string"?i:(isReq?i.url:(i&&typeof i.href==="string"?i.href:String(i)));var url=rw(raw);var ep=e2eeParent();if(ep&&typeof ep.fetch==="function"&&isSamePath(url)){var opts=Object.assign({},n||{});if(isReq){if(!opts.method&&i.method)opts.method=i.method;if(!opts.headers&&i.headers)opts.headers=normHeaders(i.headers);else if(opts.headers)opts.headers=normHeaders(opts.headers);if(opts.signal===undefined&&i.signal)opts.signal=i.signal;var effM=String(opts.method||"GET").toUpperCase();if(opts.body===undefined&&effM!=="GET"&&effM!=="HEAD"){return i.clone().arrayBuffer().then(function(buf){opts.body=new Uint8Array(buf);return ep.fetch(url,opts);});}}else if(opts.headers){opts.headers=normHeaders(opts.headers);}var effM2=String(opts.method||"GET").toUpperCase();if(effM2==="GET"&&url.indexOf(DP)===0&&isEventStreamAccept(opts.headers)&&ep.__MGY_E2EE__&&typeof ep.__MGY_E2EE__.fetchSidecarStream==="function"){return ep.__MGY_E2EE__.fetchSidecarStream(url,opts,window);}return ep.fetch(url,opts);}if(typeof i==="string"){i=url;}else if(isReq&&url!==i.url){i=new Request(url,i);}else if(!isReq&&i&&typeof i.href==="string"&&url!==raw){i=url;}return bf(i,n);};}if(typeof XMLHttpRequest!=="undefined"){var XP=XMLHttpRequest.prototype,bo=XP.open,bs=XP.send,ba=XP.abort,bsh=XP.setRequestHeader,bgh=XP.getResponseHeader,bgah=XP.getAllResponseHeaders;var roProps=["readyState","status","statusText","responseURL","response","responseText"];XP.open=function(m,u,asyncFlag){for(var idx=0;idx<roProps.length;idx++){try{delete this[roProps[idx]];}catch(_){}}var a=Array.prototype.slice.call(arguments);var rawU=typeof u==="string"?u:(u&&typeof u.href==="string"?u.href:null);var nu=rawU!==null?rw(rawU):u;if(rawU!==null)a[1]=nu;this.__mgyXhr={method:String(m||"GET").toUpperCase(),url:String(nu||""),async:asyncFlag!==false,headers:{},headerKeys:{},respHeaders:null,ac:null,inFlight:false,aborted:false};return bo.apply(this,a);};XP.abort=function(){var meta=this.__mgyXhr;if(meta&&meta.inFlight){meta.aborted=true;meta.inFlight=false;if(meta.ac){try{meta.ac.abort();}catch(_){}meta.ac=null;}else{var xhr=this;try{Object.defineProperty(xhr,"readyState",{configurable:true,get:function(){return 4;}});}catch(_){}var fireA=function(evName){try{xhr.dispatchEvent(new Event(evName));}catch(_){var fn=xhr["on"+evName];if(typeof fn==="function"){try{fn.call(xhr,new Event(evName));}catch(_){}}}};fireA("readystatechange");fireA("abort");fireA("loadend");}return;}return ba.apply(this,arguments);};XP.setRequestHeader=function(k,v){if(this.__mgyXhr){var ks=String(k),vs=String(v),lk=ks.toLowerCase();if(Object.prototype.hasOwnProperty.call(this.__mgyXhr.headerKeys,lk)){var orig=this.__mgyXhr.headerKeys[lk];this.__mgyXhr.headers[orig]=this.__mgyXhr.headers[orig]+", "+vs;}else{this.__mgyXhr.headerKeys[lk]=ks;this.__mgyXhr.headers[ks]=vs;}}return bsh.apply(this,arguments);};XP.getResponseHeader=function(k){if(this.__mgyXhr&&this.__mgyXhr.respHeaders){var v=this.__mgyXhr.respHeaders.get(k);return v===null?null:v;}return bgh.apply(this,arguments);};XP.getAllResponseHeaders=function(){if(this.__mgyXhr&&this.__mgyXhr.respHeaders){var lines=[];this.__mgyXhr.respHeaders.forEach(function(v,k){lines.push(k+": "+v);});return lines.join("\r\n");}return bgah.apply(this,arguments);};XP.send=function(body){var meta=this.__mgyXhr,ep=e2eeParent();if(meta&&meta.async&&ep&&typeof ep.fetch==="function"&&isSamePath(meta.url)){var xhr=this;var setRo=function(p,v){try{Object.defineProperty(xhr,p,{configurable:true,get:function(){return v;}});}catch(_){}};var fire=function(evName){try{xhr.dispatchEvent(new Event(evName));}catch(_){var fn=xhr["on"+evName];if(typeof fn==="function"){try{fn.call(xhr,new Event(evName));}catch(_){}}}};var opts={method:meta.method,headers:meta.headers};meta.inFlight=true;if(typeof AbortController!=="undefined"){meta.ac=new AbortController();opts.signal=meta.ac.signal;}if(body!==undefined&&body!==null&&meta.method!=="GET"&&meta.method!=="HEAD")opts.body=body;ep.fetch(meta.url,opts).then(function(res){if(meta.aborted)return;meta.respHeaders=res.headers;setRo("status",res.status);setRo("statusText",res.statusText||"");setRo("responseURL",res.url||meta.url);var rt=xhr.responseType||"";var readP=rt==="arraybuffer"?res.arrayBuffer():(rt==="blob"?res.blob():res.text());return readP.then(function(data){if(meta.aborted)return;meta.inFlight=false;meta.ac=null;if(rt==="json"){var parsed=null;try{parsed=JSON.parse(data);}catch(_){}setRo("response",parsed);}else{setRo("response",data);}if(rt===""||rt==="text")setRo("responseText",String(data));setRo("readyState",4);fire("readystatechange");fire("load");fire("loadend");});}).catch(function(){meta.inFlight=false;meta.ac=null;setRo("readyState",4);fire("readystatechange");fire(meta.aborted?"abort":"error");fire("loadend");});return;}return bs.apply(this,arguments);};}if(typeof EventSource!=="undefined"){var BE=EventSource;var WE=function(u,o){var nu=rw(String(u));var ep=e2eeParent();if(ep&&isSamePath(nu)&&nu.indexOf(DP)===0&&ep.__MGY_E2EE__&&typeof ep.__MGY_E2EE__.createSidecarEventSource==="function"){return ep.__MGY_E2EE__.createSidecarEventSource(nu,o,window);}return new BE(nu,o);};WE.prototype=BE.prototype;WE.CONNECTING=BE.CONNECTING!==undefined?BE.CONNECTING:0;WE.OPEN=BE.OPEN!==undefined?BE.OPEN:1;WE.CLOSED=BE.CLOSED!==undefined?BE.CLOSED:2;window.EventSource=WE;}if(typeof WebSocket!=="undefined"){var BW=WebSocket;var WW=function(u,pr){var r=rwWs(u);var ep=e2eeParent();var Ctor=(r.sameHost&&ep&&typeof ep.WebSocket==="function")?ep.WebSocket:BW;return pr!==undefined?new Ctor(r.url,pr):new Ctor(r.url);};WW.prototype=BW.prototype;WW.CONNECTING=BW.CONNECTING!==undefined?BW.CONNECTING:0;WW.OPEN=BW.OPEN!==undefined?BW.OPEN:1;WW.CLOSED=BW.CLOSED!==undefined?BW.CLOSED:3;WW.CLOSING=BW.CLOSING!==undefined?BW.CLOSING:2;window.WebSocket=WW;}})();`

		shim := `<script data-mgy-dev-preview-base>` + shimCode + `</script>`
		sum := sha256.Sum256([]byte(shimCode))
		computedHash := "sha256-" + base64.StdEncoding.EncodeToString(sum[:])
		return insertDevPreviewHeadShim(htmlStr, shim), computedHash
	})
	return shimHash, title, framework, hmrLikely
}

func insertDevPreviewHeadShim(htmlStr, shim string) string {
	if loc := reSidecarHTMLHeadOpen.FindStringIndex(htmlStr); loc != nil {
		insertPos := loc[1]
		scanEnd := insertPos + 512
		if scanEnd > len(htmlStr) {
			scanEnd = len(htmlStr)
		}
		headPrefix := htmlStr[insertPos:scanEnd]
		if stopLoc := reSidecarHTMLHeadTagStop.FindStringIndex(headPrefix); stopLoc != nil {
			headPrefix = headPrefix[:stopLoc[0]]
		}
		if metaLoc := reSidecarHTMLMetaCharset.FindStringIndex(headPrefix); metaLoc != nil {
			insertPos += metaLoc[1]
		}
		return htmlStr[:insertPos] + shim + htmlStr[insertPos:]
	}
	return shim + htmlStr
}

// rewriteDevPreviewRootMountHTMLResponse serves native loopback-mounted WebViews running directly
// at http://127.0.0.1:<ephemeral>/. It preserves all HTML/JS/CSS paths and History/Location SPA
// routing verbatim, injecting only a minimal shim that redirects hardcoded localhost:<port>
// fetch/XHR/EventSource/WebSocket calls (e.g. Vite directSocketHost) to the active loopback origin.
func rewriteDevPreviewRootMountHTMLResponse(resp *http.Response, port int) (shimHash, title, framework string, hmrLikely bool) {
	shimHash = readAndRewriteResponseBody(resp, func(htmlStr string) (string, string) {
		title, framework, hmrLikely = extractDevPreviewHTMLMeta(htmlStr, resp.Header)
		portStr := strconv.Itoa(port)
		shimCode := `(function(){var PORT=` + strconv.Quote(portStr) + `;function isLocalDevHost(h,p){var lh=String(h||"").toLowerCase();return (lh==="localhost"||lh==="127.0.0.1"||lh==="[::1]"||lh==="::1")&&String(p||"")===PORT;}function rwHttp(u){if(typeof u!=="string")return u;if(!/^(?:https?:)?\/\//i.test(u.trim()))return u;try{var p=new URL(u,location.href);if((p.protocol==="http:"||p.protocol==="https:")&&isLocalDevHost(p.hostname,p.port)){return location.origin+p.pathname+p.search+p.hash;}}catch(_){}return u;}function rwWs(u){var s=String(u);if(!/^(?:(?:wss?|https?):)?\/\//i.test(s.trim()))return s;try{var p=new URL(s,location.href);if(p.protocol==="http:")p.protocol="ws:";else if(p.protocol==="https:")p.protocol="wss:";if((p.protocol==="ws:"||p.protocol==="wss:")&&isLocalDevHost(p.hostname,p.port)){var proto=location.protocol==="https:"?"wss:":"ws:";return proto+"//"+location.host+p.pathname+p.search+p.hash;}}catch(_){}return s;}if(typeof window.fetch==="function"){var bf=window.fetch.bind(window);window.fetch=function(i,n){var isReq=!!(i&&typeof Request!=="undefined"&&i instanceof Request);var raw=typeof i==="string"?i:(isReq?i.url:(i&&typeof i.href==="string"?i.href:null));if(raw!==null){var nu=rwHttp(raw);if(nu!==raw){if(typeof i==="string")i=nu;else if(isReq)i=new Request(nu,i);else i=nu;}}return bf(i,n);};}if(typeof XMLHttpRequest!=="undefined"){var bo=XMLHttpRequest.prototype.open;XMLHttpRequest.prototype.open=function(m,u){var a=Array.prototype.slice.call(arguments);var raw=typeof u==="string"?u:(u&&typeof u.href==="string"?u.href:null);if(raw!==null){var nu=rwHttp(raw);if(nu!==raw)a[1]=nu;}return bo.apply(this,a);};}if(typeof EventSource!=="undefined"){var BE=EventSource;var WE=function(u,o){return new BE(rwHttp(String(u)),o);};WE.prototype=BE.prototype;WE.CONNECTING=BE.CONNECTING!==undefined?BE.CONNECTING:0;WE.OPEN=BE.OPEN!==undefined?BE.OPEN:1;WE.CLOSED=BE.CLOSED!==undefined?BE.CLOSED:2;window.EventSource=WE;}if(typeof WebSocket!=="undefined"){var BW=WebSocket;var WW=function(u,pr){var nu=rwWs(u);return pr!==undefined?new BW(nu,pr):new BW(nu);};WW.prototype=BW.prototype;WW.CONNECTING=BW.CONNECTING!==undefined?BW.CONNECTING:0;WW.OPEN=BW.OPEN!==undefined?BW.OPEN:1;WW.CLOSED=BW.CLOSED!==undefined?BW.CLOSED:3;WW.CLOSING=BW.CLOSING!==undefined?BW.CLOSING:2;window.WebSocket=WW;}})();`
		shim := `<script data-mgy-dev-preview-root>` + shimCode + `</script>`
		sum := sha256.Sum256([]byte(shimCode))
		computedHash := "sha256-" + base64.StdEncoding.EncodeToString(sum[:])
		return insertDevPreviewHeadShim(htmlStr, shim), computedHash
	})
	return shimHash, title, framework, hmrLikely
}
