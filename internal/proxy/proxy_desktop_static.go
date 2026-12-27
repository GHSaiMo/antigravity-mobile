package proxy

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"antigravity-mobile/internal/i18n"
)

// IsDesktopStaticPath checks if a path belongs to upstream desktop workbench static assets.
func IsDesktopStaticPath(path string) bool {
	return path == "/main.js" ||
		path == "/jetbox.css" ||
		path == "/compiled_tailwind.css" ||
		path == "/prism_bundle.js" ||
		path == "/diff_worker.js" ||
		path == "/audio_processor.js" ||
		path == "/icon.png" ||
		path == "/antigravityCascadeDone.mp3" ||
		path == "/antigravityActionRequired.mp3" ||
		strings.HasPrefix(path, "/workers/") ||
		strings.HasPrefix(path, "/symbols-icons/") ||
		strings.HasPrefix(path, "/i18n/")
}

func isDesktopEnglishI18nPath(p string) bool {
	if !strings.HasPrefix(p, "/i18n/") {
		return false
	}
	lower := strings.ToLower(strings.TrimPrefix(p, "/i18n/"))
	return lower == "en.json" || lower == "en-us.json" || lower == "en_us.json"
}

// upstreamDesktopI18nLocale maps a normalized Multigravity language code to the
// corresponding IETF BCP 47 locale tag used by Antigravity 2.41.1+ (/i18n/<locale>.json
// and window.__APP_CONFIG__.locale).
func upstreamDesktopI18nLocale(lang string) string {
	switch i18n.NormalizeLang(lang) {
	case i18n.LangZh:
		return "zh-CN"
	case i18n.LangZhHant:
		return "zh-TW"
	case i18n.LangJa:
		return "ja"
	case i18n.LangTr:
		return "tr"
	case i18n.LangVi:
		return "vi"
	case i18n.LangKo:
		return "ko"
	case i18n.LangPtBR:
		return "pt-BR"
	case i18n.LangRu:
		return "ru"
	case i18n.LangEs:
		return "es"
	case i18n.LangDe:
		return "de"
	case i18n.LangFr:
		return "fr"
	case i18n.LangId:
		return "id"
	case i18n.LangTh:
		return "th"
	case i18n.LangIt:
		return "it"
	case i18n.LangPl:
		return "pl"
	case i18n.LangAr:
		return "ar"
	case i18n.LangUk:
		return "uk"
	case i18n.LangHe:
		return "he"
	case i18n.LangMs:
		return "ms"
	default:
		return "en"
	}
}

func isJSONObjectCatalog(data []byte) bool {
	trimmed := bytes.TrimSpace(data)
	return len(trimmed) >= 2 && trimmed[0] == '{' && trimmed[len(trimmed)-1] == '}' && json.Valid(trimmed)
}

type desktopStaticCacheItem struct {
	contentType string
	etag        string
	rawBody     []byte // nil for large gzip-backed assets (> desktopStaticGzipOnlyThreshold)
	rawLen      int
	gzipBody    []byte
	cachedAt    time.Time
}

const (
	maxDesktopStaticCacheEntries   = 256
	maxDesktopMainJSVariants       = 2
	maxDesktopI18nVariants         = 4
	desktopStaticGzipOnlyThreshold = 256 * 1024
)

type desktopStaticFlight struct {
	done   chan struct{}
	item   *desktopStaticCacheItem
	status int
	body   []byte
	err    error
}

var (
	desktopStaticCacheMu   sync.RWMutex
	desktopStaticCache     = make(map[string]*desktopStaticCacheItem)
	desktopStaticCacheGen  atomic.Uint64
	desktopStaticFlightsMu sync.Mutex
	desktopStaticFlights   = make(map[string]*desktopStaticFlight)

	desktopIndexCacheMu    sync.RWMutex
	desktopIndexCacheHTML  = make(map[string][]byte)
	desktopIndexCachePort  int
	desktopIndexCacheToken string

	desktopBundleOnce sync.Once
	desktopBundleItem *desktopBundleCache

	reDesktopCSRF           = regexp.MustCompile(`"csrfToken":"[^"]*"`)
	reDesktopProduct        = regexp.MustCompile(`"productName":"[^"]*"`)
	reDesktopTitle          = regexp.MustCompile(`(?i)<title>[^<]*</title>`)
	reDesktopMainJSSrc      = regexp.MustCompile(`src="/main\.js(?:\?[^"]*)?"`)
	reDesktopPrismJSSrc     = regexp.MustCompile(`src="/prism_bundle\.js(?:\?[^"]*)?"`)
	reDesktopJetboxCSSHref  = regexp.MustCompile(`href="/jetbox\.css(?:\?[^"]*)?"`)
	reDesktopTailwindCSSRef = regexp.MustCompile(`href="/compiled_tailwind\.css(?:\?[^"]*)?"`)
	reDesktopPreconnect     = regexp.MustCompile(`(?s)<link\s+rel="preconnect"\s+href="https?://(?:fonts\.|[a-z0-9-]+\.)?gstatic\.com[^"]*"\s*(?:crossorigin)?\s*/?>\s*`)
	reDesktopFontPreconnect = regexp.MustCompile(`(?s)<link\s+rel="preconnect"\s+href="https?://fonts\.googleapis\.com[^"]*"\s*(?:crossorigin)?\s*/?>\s*`)
	reDesktopFontStylesheet = regexp.MustCompile(`(?is)<link\s+[^>]*href=["']https?://fonts\.(?:googleapis|gstatic)\.com[^"']*["'][^>]*>\s*`)
	reDesktopFavicon        = regexp.MustCompile(`(?s)<link\s+(?:[^"'<>]|"[^"]*"|'[^']*')*rel=["'](?:shortcut\s+)?icon["'](?:[^"'<>]|"[^"]*"|'[^']*')*/?\s*>`)
)

type desktopBundleCache struct {
	version  string
	etag     string
	rawBody  []byte
	gzipBody []byte
}

func getDesktopBundle() *desktopBundleCache {
	desktopBundleOnce.Do(func() {
		raw := []byte(desktopAIAssistScriptRaw + "\n" + desktopPowerToolsScriptRaw + "\n" + desktopDraftsSyncScriptRaw + "\n" + desktopScheduledPromptsScriptRaw + "\n")
		sum := sha256.Sum256(raw)
		ver := fmt.Sprintf("%x", sum[:4])
		etag := fmt.Sprintf(`"%x"`, sum[:8])

		var gzBuf bytes.Buffer
		gw, err := gzip.NewWriterLevel(&gzBuf, gzip.BestCompression)
		if err == nil {
			_, _ = gw.Write(raw)
			_ = gw.Close()
		}
		desktopBundleItem = &desktopBundleCache{
			version:  ver,
			etag:     etag,
			rawBody:  raw,
			gzipBody: gzBuf.Bytes(),
		}
	})
	return desktopBundleItem
}

// HandleDesktopBundle serves the combined, language-independent Desktop Web injected scripts
// (AI Assist + Power Tools + Roaming Drafts) with pre-compressed BestCompression gzip,
// content-addressed immutable caching, and conditional 304 validation.
func (p *Proxy) HandleDesktopBundle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	bundle := getDesktopBundle()
	const cacheControl = "public, max-age=31536000, immutable"

	if inm := strings.TrimSpace(r.Header.Get("If-None-Match")); inm != "" {
		cleanINM := strings.TrimPrefix(inm, "W/")
		if inm == "*" || inm == bundle.etag || cleanINM == bundle.etag {
			w.Header().Set("ETag", bundle.etag)
			w.Header().Set("Cache-Control", cacheControl)
			w.Header().Set("Vary", "Accept-Encoding")
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}

	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("ETag", bundle.etag)
	w.Header().Set("Cache-Control", cacheControl)
	w.Header().Set("Vary", "Accept-Encoding")

	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") && len(bundle.gzipBody) > 0 {
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("Content-Length", strconv.Itoa(len(bundle.gzipBody)))
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write(bundle.gzipBody)
		}
		return
	}

	w.Header().Set("Content-Length", strconv.Itoa(len(bundle.rawBody)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(bundle.rawBody)
	}
}

func newDesktopStaticCacheItem(contentType, etag string, rawBytes []byte, gzLevel int) *desktopStaticCacheItem {
	var gzBuf bytes.Buffer
	gw, err := gzip.NewWriterLevel(&gzBuf, gzLevel)
	var gzBytes []byte
	if err == nil {
		if _, wErr := gw.Write(rawBytes); wErr == nil && gw.Close() == nil {
			gzBytes = gzBuf.Bytes()
		}
	}
	storedRaw := rawBytes
	// For large static bundles (e.g. ~25 MiB main.js), retain only the compressed gzip payload
	// (~5 MiB) in RAM and stream-decompress on demand for rare non-gzip clients.
	if len(gzBytes) > 0 && len(rawBytes) > desktopStaticGzipOnlyThreshold {
		storedRaw = nil
	}
	return &desktopStaticCacheItem{
		contentType: contentType,
		etag:        etag,
		rawBody:     storedRaw,
		rawLen:      len(rawBytes),
		gzipBody:    gzBytes,
		cachedAt:    time.Now(),
	}
}

func putDesktopStaticCache(key string, item *desktopStaticCacheItem) {
	putDesktopStaticCacheIfGen(key, item, desktopStaticCacheGen.Load())
}

func putDesktopStaticCacheIfGen(key string, item *desktopStaticCacheItem, expectGen uint64) {
	desktopStaticCacheMu.Lock()
	if desktopStaticCacheGen.Load() != expectGen {
		desktopStaticCacheMu.Unlock()
		return
	}
	if strings.HasPrefix(key, "/main.js:") {
		// Cap distinct localized /main.js variants so language switching never pins multiple 5 MiB blobs.
		for {
			mainCount := 0
			oldestKey := ""
			var oldestAt time.Time
			for k, v := range desktopStaticCache {
				if k == key || !strings.HasPrefix(k, "/main.js:") {
					continue
				}
				mainCount++
				if oldestKey == "" || (v != nil && v.cachedAt.Before(oldestAt)) {
					oldestKey = k
					if v != nil {
						oldestAt = v.cachedAt
					}
				}
			}
			if mainCount < maxDesktopMainJSVariants || oldestKey == "" {
				break
			}
			delete(desktopStaticCache, oldestKey)
		}
	}
	if strings.HasPrefix(key, "/i18n/") && strings.Contains(key, ":") {
		// Cap distinct localized /i18n/ catalog variants so language switching stays bounded in RAM.
		for {
			i18nCount := 0
			oldestKey := ""
			var oldestAt time.Time
			for k, v := range desktopStaticCache {
				if k == key || !strings.HasPrefix(k, "/i18n/") || !strings.Contains(k, ":") {
					continue
				}
				i18nCount++
				if oldestKey == "" || (v != nil && v.cachedAt.Before(oldestAt)) {
					oldestKey = k
					if v != nil {
						oldestAt = v.cachedAt
					}
				}
			}
			if i18nCount < maxDesktopI18nVariants || oldestKey == "" {
				break
			}
			delete(desktopStaticCache, oldestKey)
		}
	}
	if len(desktopStaticCache) >= maxDesktopStaticCacheEntries {
		for k := range desktopStaticCache {
			if !strings.HasPrefix(k, "/main.js") {
				delete(desktopStaticCache, k)
				break
			}
		}
	}
	desktopStaticCache[key] = item
	desktopStaticCacheMu.Unlock()
}

// ClearDesktopStaticCache clears cached static assets when the upstream instance changes.
func ClearDesktopStaticCache() {
	desktopStaticCacheMu.Lock()
	desktopStaticCacheGen.Add(1)
	desktopStaticCache = make(map[string]*desktopStaticCacheItem)
	desktopStaticCacheMu.Unlock()

	desktopIndexCacheMu.Lock()
	desktopIndexCacheHTML = make(map[string][]byte)
	desktopIndexCachePort = 0
	desktopIndexCacheToken = ""
	desktopIndexCacheMu.Unlock()
}

// marshalSafeInlineJSString encodes s as a JSON string literal safe for embedding inside HTML <script> blocks
// (encoding/json escapes <, >, &, U+2028, and U+2029 so </script> breakout is impossible).
func marshalSafeInlineJSString(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		return `""`
	}
	return string(b)
}

func buildMainJSVariant(rawUpstream []byte, lang string) *desktopStaticCacheItem {
	localized := localizeMainJSCheckedForLang(patchDesktopConversationOrder(patchDesktopFileLimits(rawUpstream), lang), lang)
	h := sha256.Sum256(localized)
	etag := fmt.Sprintf(`W/"%x-%s"`, h[:8], lang)
	return newDesktopStaticCacheItem("application/javascript; charset=utf-8", etag, localized, gzip.BestSpeed)
}

func buildDesktopI18nVariant(rawUpstream []byte, lang string) *desktopStaticCacheItem {
	localized := LocalizeDesktopI18nCatalogForLang(rawUpstream, lang)
	h := sha256.Sum256(localized)
	etag := fmt.Sprintf(`W/"%x-%s"`, h[:8], lang)
	return newDesktopStaticCacheItem("application/json; charset=utf-8", etag, localized, gzip.BestSpeed)
}

func buildDesktopNativeI18nVariant(rawNative []byte, lang string) *desktopStaticCacheItem {
	localized := SupplementNativeDesktopI18nCatalogForLang(rawNative, lang)
	h := sha256.Sum256(localized)
	etag := fmt.Sprintf(`W/"%x-native-%s"`, h[:8], lang)
	return newDesktopStaticCacheItem("application/json; charset=utf-8", etag, localized, gzip.BestSpeed)
}

// WarmupDesktopStatic proactively caches upstream main.js in memory and pre-builds the
// active gateway language variant so desktop page loads have near-zero latency.
func (p *Proxy) WarmupDesktopStatic(port int, token string) {
	if port == 0 || p.mediumClient == nil {
		return
	}
	startGen := desktopStaticCacheGen.Load()
	targetURL := p.upstreamURL(port, "/main.js")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return
	}
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}
	resp, err := p.mediumClient.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return
	}

	rawBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxDesktopStaticBytes+1))
	if err != nil || len(rawBytes) > maxDesktopStaticBytes {
		return
	}

	defaultLang := i18n.GetLang()
	item := buildMainJSVariant(rawBytes, defaultLang)
	putDesktopStaticCacheIfGen("/main.js:"+defaultLang, item, startGen)
	slog.Info(fmt.Sprintf("[Proxy] ⚡ Pre-warmed desktop main.js [%s] (%d KB gzip)", defaultLang, len(item.gzipBody)/1024))

	// Proactively pre-warm GetAuthStatus and GetCascadeNuxes in background so initial desktop load has 0ms latency
	safeGo("desktopStatic.prewarmAuthAndNux", func() {
		isStillActive := func() bool {
			curPort, curToken := p.ActiveUpstream()
			return curPort == port && curToken == token
		}
		if !isStillActive() {
			return
		}

		// 1. Pre-warm GetAuthStatus (upstream Google Auth latency is 3.5s - 6.5s)
		p.authStatusCacheMu.RLock()
		authGen := p.authStatusCacheGen
		p.authStatusCacheMu.RUnlock()
		authURL := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/GetAuthStatus")
		authCtx, authCancel := context.WithTimeout(context.Background(), 15*time.Second)
		authReq, err := http.NewRequestWithContext(authCtx, http.MethodPost, authURL, strings.NewReader("{}"))
		if err == nil {
			authReq.Header.Set("Content-Type", "application/json")
			authReq.Header.Set("Connect-Protocol-Version", "1")
			if token != "" {
				authReq.Header.Set("x-codeium-csrf-token", token)
			}
			resp, err := p.mediumClient.Do(authReq)
			if err == nil {
				if resp.StatusCode == http.StatusOK {
					const maxPrewarmRPCBytes = 4 << 20
					if data, err := io.ReadAll(io.LimitReader(resp.Body, maxPrewarmRPCBytes+1)); err == nil && len(data) > 0 && len(data) <= maxPrewarmRPCBytes && isStillActive() {
						p.authStatusCacheMu.Lock()
						if isStillActive() && p.authStatusCacheGen == authGen {
							p.authStatusCacheBody = data
							p.authStatusCacheHeaders = resp.Header.Clone()
							p.authStatusCachedAt = time.Now()
							slog.Info("[Proxy] ⚡ Pre-warmed GetAuthStatus cache (0ms first load)")
						}
						p.authStatusCacheMu.Unlock()
					}
				} else {
					_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
				}
				_ = resp.Body.Close()
			}
		}
		authCancel()

		if !isStillActive() {
			return
		}

		// 2. Pre-warm GetCascadeNuxes (upstream latency 300-900ms)
		nuxClient := p.shortClient
		if nuxClient == nil {
			nuxClient = p.mediumClient
		}
		if nuxClient == nil {
			return
		}
		p.nuxCacheMu.RLock()
		nuxGen := p.nuxCacheGen
		p.nuxCacheMu.RUnlock()
		nuxURL := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/GetCascadeNuxes")
		nuxCtx, nuxCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer nuxCancel()
		nuxReq, err := http.NewRequestWithContext(nuxCtx, http.MethodPost, nuxURL, strings.NewReader("{}"))
		if err == nil {
			nuxReq.Header.Set("Content-Type", "application/json")
			nuxReq.Header.Set("Connect-Protocol-Version", "1")
			if token != "" {
				nuxReq.Header.Set("x-codeium-csrf-token", token)
			}
			resp, err := nuxClient.Do(nuxReq)
			if err == nil {
				if resp.StatusCode == http.StatusOK {
					const maxPrewarmNuxBytes = 4 << 20
					if data, err := io.ReadAll(io.LimitReader(resp.Body, maxPrewarmNuxBytes+1)); err == nil && len(data) > 0 && len(data) <= maxPrewarmNuxBytes && isStillActive() {
						p.nuxCacheMu.Lock()
						if isStillActive() && p.nuxCacheGen == nuxGen {
							p.nuxCacheBody = data
							p.nuxCacheHeaders = resp.Header.Clone()
							p.nuxCachedAt = time.Now()
							slog.Info("[Proxy] ⚡ Pre-warmed GetCascadeNuxes cache (0ms first load)")
						}
						p.nuxCacheMu.Unlock()
					}
				} else {
					_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
				}
				_ = resp.Body.Close()
			}
		}
	})
}

// desktopStaticCacheControl lets browsers keep static assets for a day, except main.js and
// localized upstream English /i18n/ catalogs whose content changes with selected language or dictionaries.
func desktopStaticCacheControl(path string) string {
	if path == "/main.js" || isDesktopEnglishI18nPath(path) {
		return "no-cache"
	}
	return "public, max-age=86400, stale-while-revalidate=604800"
}

const (
	maxSymbolsIconBytes   = 2 << 20  // 2 MiB
	maxDesktopI18nBytes   = 4 << 20  // 4 MiB
	maxDesktopStaticBytes = 32 << 20 // 32 MiB
	maxStaticErrBodyBytes = 64 << 10 // 64 KiB
)

func isValidSymbolsIconPath(rawPath, decodedPath string) bool {
	candidates := []string{decodedPath}
	if rawPath != "" {
		candidates = append(candidates, rawPath)
	}
	for _, p := range candidates {
		if !strings.HasPrefix(p, "/symbols-icons/") || len(p) <= len("/symbols-icons/") || len(p) > 256 {
			return false
		}
		if strings.HasSuffix(p, "/") {
			return false
		}
		if strings.Contains(p, "..") || strings.ContainsAny(p, "%\\?#") {
			return false
		}
		for i := 0; i < len(p); i++ {
			c := p[i]
			if c < 0x20 || c == 0x7f {
				return false
			}
		}
		if path.Clean(p) != p {
			return false
		}
	}
	if rawPath != "" && rawPath != decodedPath {
		return false
	}
	rel := strings.TrimPrefix(decodedPath, "/symbols-icons/")
	segs := strings.Split(rel, "/")
	if len(segs) > 6 {
		return false
	}
	for _, seg := range segs {
		if seg == "" || seg == "." || seg == ".." || strings.HasPrefix(seg, ".") {
			return false
		}
		for i := 0; i < len(seg); i++ {
			c := seg[i]
			isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
			if !isAlphaNum && c != '.' && c != '_' && c != '-' {
				return false
			}
		}
	}
	switch strings.ToLower(path.Ext(rel)) {
	case ".svg", ".png", ".webp", ".ico", ".gif", ".jpg", ".jpeg", ".woff2", ".woff", ".ttf", ".css", ".json":
		return true
	default:
		return false
	}
}

func isValidDesktopI18nPath(rawPath, decodedPath string) bool {
	candidates := []string{decodedPath}
	if rawPath != "" {
		candidates = append(candidates, rawPath)
	}
	for _, p := range candidates {
		if !strings.HasPrefix(p, "/i18n/") || len(p) <= len("/i18n/") || len(p) > 128 {
			return false
		}
		if strings.HasSuffix(p, "/") {
			return false
		}
		if strings.Contains(p, "..") || strings.ContainsAny(p, "%\\?#") {
			return false
		}
		for i := 0; i < len(p); i++ {
			c := p[i]
			if c < 0x20 || c == 0x7f {
				return false
			}
		}
		if path.Clean(p) != p {
			return false
		}
	}
	if rawPath != "" && rawPath != decodedPath {
		return false
	}
	rel := strings.TrimPrefix(decodedPath, "/i18n/")
	segs := strings.Split(rel, "/")
	if len(segs) > 2 {
		return false
	}
	for _, seg := range segs {
		if seg == "" || seg == "." || seg == ".." || strings.HasPrefix(seg, ".") {
			return false
		}
		for i := 0; i < len(seg); i++ {
			c := seg[i]
			isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
			if !isAlphaNum && c != '.' && c != '_' && c != '-' {
				return false
			}
		}
	}
	return strings.ToLower(path.Ext(rel)) == ".json"
}

func isValidDesktopWorkerPath(rawPath, decodedPath string) bool {
	candidates := []string{decodedPath}
	if rawPath != "" {
		candidates = append(candidates, rawPath)
	}
	for _, p := range candidates {
		if !strings.HasPrefix(p, "/workers/") || len(p) <= len("/workers/") || len(p) > 128 {
			return false
		}
		if strings.HasSuffix(p, "/") {
			return false
		}
		if strings.Contains(p, "..") || strings.ContainsAny(p, "%\\?#") {
			return false
		}
		for i := 0; i < len(p); i++ {
			c := p[i]
			if c < 0x20 || c == 0x7f {
				return false
			}
		}
		if path.Clean(p) != p {
			return false
		}
	}
	if rawPath != "" && rawPath != decodedPath {
		return false
	}
	rel := strings.TrimPrefix(decodedPath, "/workers/")
	segs := strings.Split(rel, "/")
	if len(segs) > 2 {
		return false
	}
	for _, seg := range segs {
		if seg == "" || seg == "." || seg == ".." || strings.HasPrefix(seg, ".") {
			return false
		}
		for i := 0; i < len(seg); i++ {
			c := seg[i]
			isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
			if !isAlphaNum && c != '.' && c != '_' && c != '-' {
				return false
			}
		}
	}
	switch strings.ToLower(path.Ext(rel)) {
	case ".js", ".mjs", ".wasm":
		return true
	default:
		return false
	}
}

func validateDesktopStaticRequestPath(u *url.URL) (cleanPath string, status int, ok bool) {
	if u == nil {
		return "", http.StatusBadRequest, false
	}
	if strings.HasPrefix(u.Path, "/symbols-icons/") || strings.HasPrefix(u.RawPath, "/symbols-icons/") {
		if !isValidSymbolsIconPath(u.RawPath, u.Path) {
			return "", http.StatusBadRequest, false
		}
		return u.Path, http.StatusOK, true
	}
	if strings.HasPrefix(u.Path, "/i18n/") || strings.HasPrefix(u.RawPath, "/i18n/") {
		if !isValidDesktopI18nPath(u.RawPath, u.Path) {
			return "", http.StatusBadRequest, false
		}
		return u.Path, http.StatusOK, true
	}
	if strings.HasPrefix(u.Path, "/workers/") || strings.HasPrefix(u.RawPath, "/workers/") {
		if !isValidDesktopWorkerPath(u.RawPath, u.Path) {
			return "", http.StatusBadRequest, false
		}
		return u.Path, http.StatusOK, true
	}
	if u.RawPath != "" && u.RawPath != u.Path {
		return "", http.StatusBadRequest, false
	}
	if !IsDesktopStaticPath(u.Path) {
		return "", http.StatusNotFound, false
	}
	return u.Path, http.StatusOK, true
}

func desktopStaticContentTypeForPath(cleanPath, upstreamCT string) string {
	ext := strings.ToLower(path.Ext(cleanPath))
	if strings.HasPrefix(cleanPath, "/i18n/") {
		return "application/json; charset=utf-8"
	}
	if strings.HasPrefix(cleanPath, "/symbols-icons/") {
		switch ext {
		case ".svg":
			return "image/svg+xml"
		case ".png":
			return "image/png"
		case ".webp":
			return "image/webp"
		case ".ico":
			return "image/x-icon"
		case ".gif":
			return "image/gif"
		case ".jpg", ".jpeg":
			return "image/jpeg"
		case ".woff2":
			return "font/woff2"
		case ".woff":
			return "font/woff"
		case ".ttf":
			return "font/ttf"
		case ".css":
			return "text/css; charset=utf-8"
		case ".json":
			return "application/json; charset=utf-8"
		default:
			return "application/octet-stream"
		}
	}
	trimmed := strings.TrimSpace(upstreamCT)
	if trimmed != "" && !isActiveOrDangerousMime(baseContentType(trimmed)) {
		return trimmed
	}
	switch ext {
	case ".js", ".mjs":
		return "application/javascript; charset=utf-8"
	case ".wasm":
		return "application/wasm"
	case ".css":
		return "text/css; charset=utf-8"
	case ".png":
		return "image/png"
	case ".mp3":
		return "audio/mpeg"
	default:
		return "application/octet-stream"
	}
}

func (p *Proxy) desktopStaticNoRedirectClient() *http.Client {
	noRedirect := func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	if p != nil && p.mediumClient != nil {
		cp := *p.mediumClient
		cp.CheckRedirect = noRedirect
		return &cp
	}
	return &http.Client{
		Timeout:       15 * time.Second,
		CheckRedirect: noRedirect,
	}
}

func (p *Proxy) fetchDesktopStaticAsset(ctx context.Context, port int, token, assetPath string, maxBodyBytes int64) (rawBytes []byte, headers http.Header, status int, errBody []byte, err error) {
	targetURL := (&url.URL{
		Scheme: p.upstreamSchemeForPort(port),
		Host:   fmt.Sprintf("127.0.0.1:%d", port),
		Path:   assetPath,
	}).String()
	req, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if reqErr != nil {
		return nil, nil, http.StatusInternalServerError, nil, reqErr
	}
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}
	resp, doErr := p.desktopStaticNoRedirectClient().Do(req)
	if doErr != nil {
		return nil, nil, http.StatusBadGateway, nil, doErr
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxStaticErrBodyBytes))
		return nil, resp.Header, http.StatusBadGateway, nil, fmt.Errorf("upstream static redirect rejected")
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, maxStaticErrBodyBytes))
		return nil, resp.Header, resp.StatusCode, body, nil
	}

	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes+1))
	if readErr != nil {
		return nil, resp.Header, http.StatusInternalServerError, nil, readErr
	}
	if int64(len(raw)) > maxBodyBytes {
		return nil, resp.Header, http.StatusBadGateway, nil, fmt.Errorf("upstream static asset exceeds size limit")
	}
	return raw, resp.Header, http.StatusOK, nil, nil
}

// HandleDesktopStatic serves desktop static assets with in-memory caching, pre-compressed gzip,
// per-language desktop bundle localization (zh / zh-Hant / en / ja / tr / vi / ko / pt-BR / ru / es / de / fr / id / th / it / pl / ar / uk / he / ms), and conditional 304 validation.
func (p *Proxy) HandleDesktopStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	reqPath, badStatus, valid := validateDesktopStaticRequestPath(r.URL)
	if !valid {
		http.Error(w, http.StatusText(badStatus), badStatus)
		return
	}

	p.mu.RLock()
	port := p.activePort
	token := p.activeToken
	p.mu.RUnlock()

	if port == 0 {
		http.Error(w, "Antigravity language_server is not connected", http.StatusServiceUnavailable)
		return
	}

	lang := ""
	cacheKey := reqPath
	isEnglishI18n := isDesktopEnglishI18nPath(reqPath)
	varyByLang := reqPath == "/main.js" || isEnglishI18n
	if varyByLang {
		lang = ResolveDesktopLang(r)
		cacheKey = reqPath + ":" + lang
	}

	desktopStaticCacheMu.RLock()
	item := desktopStaticCache[cacheKey]
	desktopStaticCacheMu.RUnlock()

	if item == nil {
		flightKey := fmt.Sprintf("%d:%s", port, cacheKey)
		desktopStaticFlightsMu.Lock()
		fl, inFlight := desktopStaticFlights[flightKey]
		if !inFlight {
			fl = &desktopStaticFlight{done: make(chan struct{})}
			desktopStaticFlights[flightKey] = fl
			desktopStaticFlightsMu.Unlock()

			func() {
				startGen := desktopStaticCacheGen.Load()
				defer func() {
					desktopStaticFlightsMu.Lock()
					delete(desktopStaticFlights, flightKey)
					desktopStaticFlightsMu.Unlock()
					close(fl.done)
				}()

				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()

				// For Antigravity 2.41.1+, when the workbench fetches /i18n/en.json (because upstream
				// enable-i18n is gated off), prefer the official native /i18n/<locale>.json embedded
				// inside the user's local language_server (30 locales covering 18 of our 20 languages,
				// ~99% translated) and fall back seamlessly to /i18n/en.json + ar/he fallback catalog on 404.
				if isEnglishI18n && lang != i18n.LangEn && !l10nDisabled("bundle") {
					if nativeLocale := upstreamDesktopI18nLocale(lang); nativeLocale != "" && nativeLocale != "en" {
						nativePath := "/i18n/" + nativeLocale + ".json"
						if nativeBytes, _, nativeStatus, _, nativeErr := p.fetchDesktopStaticAsset(ctx, port, token, nativePath, maxDesktopI18nBytes); nativeErr == nil && nativeStatus == http.StatusOK && isJSONObjectCatalog(nativeBytes) {
							built := buildDesktopNativeI18nVariant(nativeBytes, lang)
							putDesktopStaticCacheIfGen(cacheKey, built, startGen)
							fl.item = built
							fl.status = http.StatusOK
							return
						}
					}
				}

				maxBodyBytes := int64(maxDesktopStaticBytes)
				if strings.HasPrefix(reqPath, "/symbols-icons/") {
					maxBodyBytes = maxSymbolsIconBytes
				} else if strings.HasPrefix(reqPath, "/i18n/") {
					maxBodyBytes = maxDesktopI18nBytes
				}

				rawBytes, respHeader, status, errBody, fetchErr := p.fetchDesktopStaticAsset(ctx, port, token, reqPath, maxBodyBytes)
				if fetchErr != nil {
					fl.err = fetchErr
					fl.status = status
					return
				}
				if status != http.StatusOK {
					fl.status = status
					fl.body = errBody
					return
				}

				if reqPath == "/main.js" {
					built := buildMainJSVariant(rawBytes, lang)
					putDesktopStaticCacheIfGen(cacheKey, built, startGen)
					fl.item = built
					fl.status = http.StatusOK
					return
				}
				if isEnglishI18n {
					built := buildDesktopI18nVariant(rawBytes, lang)
					putDesktopStaticCacheIfGen(cacheKey, built, startGen)
					fl.item = built
					fl.status = http.StatusOK
					return
				}

				cType := desktopStaticContentTypeForPath(reqPath, respHeader.Get("Content-Type"))
				etag := respHeader.Get("Etag")
				if etag == "" {
					h := sha256.Sum256(rawBytes)
					etag = fmt.Sprintf(`W/"%x"`, h[:8])
				}

				built := newDesktopStaticCacheItem(cType, etag, rawBytes, gzip.BestSpeed)
				putDesktopStaticCacheIfGen(cacheKey, built, startGen)
				fl.item = built
				fl.status = http.StatusOK
			}()
		} else {
			desktopStaticFlightsMu.Unlock()
			select {
			case <-fl.done:
			case <-r.Context().Done():
				return
			}
		}

		if fl.err != nil {
			slog.Warn("[DesktopStatic] upstream fetch failed", "path", reqPath, "status", fl.status, "err", fl.err)
			http.Error(w, "failed to fetch upstream static asset", fl.status)
			return
		}
		if fl.item == nil {
			status := fl.status
			if status == 0 {
				status = http.StatusBadGateway
			}
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("Content-Security-Policy", safeSandboxCSP)
			w.WriteHeader(status)
			if r.Method != http.MethodHead {
				_, _ = w.Write(fl.body)
			}
			return
		}
		item = fl.item
	}

	isSymbolsIcon := strings.HasPrefix(reqPath, "/symbols-icons/")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if isSymbolsIcon && strings.ToLower(path.Ext(reqPath)) != ".css" {
		w.Header().Set("Content-Security-Policy", safeSVGSandboxCSP)
	}

	// 304 Not Modified validation
	if match := r.Header.Get("If-None-Match"); match != "" && (match == item.etag || match == "*") {
		w.Header().Set("ETag", item.etag)
		w.Header().Set("Cache-Control", desktopStaticCacheControl(reqPath))
		if varyByLang {
			w.Header().Set("Vary", "Accept-Encoding, Cookie, Accept-Language")
		}
		w.WriteHeader(http.StatusNotModified)
		return
	}

	w.Header().Set("Content-Type", item.contentType)
	w.Header().Set("ETag", item.etag)
	w.Header().Set("Cache-Control", desktopStaticCacheControl(reqPath))
	if varyByLang {
		w.Header().Set("Vary", "Accept-Encoding, Cookie, Accept-Language")
	} else {
		w.Header().Set("Vary", "Accept-Encoding")
	}

	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") && len(item.gzipBody) > 0 {
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("Content-Length", strconv.Itoa(len(item.gzipBody)))
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write(item.gzipBody)
		}
	} else if len(item.rawBody) > 0 || len(item.gzipBody) == 0 {
		w.Header().Set("Content-Length", strconv.Itoa(len(item.rawBody)))
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write(item.rawBody)
		}
	} else {
		if item.rawLen > 0 {
			w.Header().Set("Content-Length", strconv.Itoa(item.rawLen))
		}
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusOK)
			return
		}
		gr, err := GetGzipReader(bytes.NewReader(item.gzipBody))
		if err != nil {
			http.Error(w, "Failed to decompress static asset", http.StatusInternalServerError)
			return
		}
		defer PutGzipReader(gr)
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, gr)
	}
}
