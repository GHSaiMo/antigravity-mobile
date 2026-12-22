package proxy

import (
	"net/http"
	"path"
	"path/filepath"
	"strings"
)

const (
	safeSandboxCSP    = "default-src 'none'; sandbox"
	safeSVGSandboxCSP = "default-src 'none'; sandbox; style-src 'unsafe-inline'"
	safePDFCSP        = "default-src 'none'; object-src 'self'; frame-ancestors 'self'"
)

func baseContentType(ct string) string {
	s := strings.ToLower(strings.TrimSpace(ct))
	if idx := strings.IndexByte(s, ';'); idx >= 0 {
		s = strings.TrimSpace(s[:idx])
	}
	return s
}

// safeServeContentTypeForExt maps known extensions to explicit Content-Type values.
// Returns "" for unknown/extensionless files so callers explicitly fall back to application/octet-stream
// before http.ServeContent (preventing net/http from sniffing text/html from the first 512 bytes).
func safeServeContentTypeForExt(ext string) string {
	switch strings.ToLower(strings.TrimSpace(ext)) {
	case ".pptx":
		return "application/vnd.openxmlformats-officedocument.presentationml.presentation"
	case ".ppt":
		return "application/vnd.ms-powerpoint"
	case ".docx":
		return "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	case ".doc":
		return "application/msword"
	case ".xlsx":
		return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case ".xls":
		return "application/vnd.ms-excel"
	case ".pdf":
		return "application/pdf"
	case ".html", ".htm", ".shtml", ".mhtml":
		return "text/html; charset=utf-8"
	case ".xhtml", ".xht":
		return "application/xhtml+xml; charset=utf-8"
	case ".key":
		return "application/x-iwork-keynote-sffkey"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".svg", ".svgz":
		return "image/svg+xml"
	case ".bmp":
		return "image/bmp"
	case ".ico":
		return "image/x-icon"
	case ".avif":
		return "image/avif"
	case ".heic":
		return "image/heic"
	case ".heif":
		return "image/heif"
	case ".json":
		return "application/json; charset=utf-8"
	case ".log", ".txt", ".r":
		return "text/plain; charset=utf-8"
	case ".csv":
		return "text/csv; charset=utf-8"
	case ".md", ".markdown", ".rmd", ".rmarkdown":
		return "text/markdown; charset=utf-8"
	case ".xml", ".xsl", ".xslt", ".rdf", ".rss", ".atom", ".mml":
		return "application/xml; charset=utf-8"
	case ".yaml", ".yml":
		return "text/yaml; charset=utf-8"
	case ".js", ".mjs", ".cjs":
		return "text/javascript; charset=utf-8"
	case ".zip":
		return "application/zip"
	case ".7z":
		return "application/x-7z-compressed"
	case ".rar":
		return "application/vnd.rar"
	case ".tar":
		return "application/x-tar"
	case ".gz", ".tgz":
		return "application/gzip"
	case ".bz2":
		return "application/x-bzip2"
	case ".xz":
		return "application/x-xz"
	case ".zst":
		return "application/zstd"
	case ".apk":
		return "application/vnd.android.package-archive"
	case ".dmg":
		return "application/x-apple-diskimage"
	case ".pkg":
		return "application/x-newton-compatible-pkg"
	case ".exe":
		return "application/vnd.microsoft.portable-executable"
	case ".msi":
		return "application/x-msi"
	case ".deb":
		return "application/vnd.debian.binary-package"
	case ".rpm":
		return "application/x-rpm"
	case ".iso", ".img":
		return "application/x-iso9660-image"
	case ".jar", ".war":
		return "application/java-archive"
	case ".epub":
		return "application/epub+zip"
	case ".rtf":
		return "application/rtf"
	case ".odt":
		return "application/vnd.oasis.opendocument.text"
	case ".ods":
		return "application/vnd.oasis.opendocument.spreadsheet"
	case ".odp":
		return "application/vnd.oasis.opendocument.presentation"
	case ".ttf":
		return "font/ttf"
	case ".otf":
		return "font/otf"
	case ".woff":
		return "font/woff"
	case ".woff2":
		return "font/woff2"
	case ".cer", ".crt":
		return "application/pkix-cert"
	case ".pcap", ".pcapng":
		return "application/vnd.tcpdump.pcap"
	case ".dwg":
		return "image/vnd.dwg"
	case ".dxf":
		return "image/vnd.dxf"
	case ".mp3":
		return "audio/mpeg"
	case ".wav":
		return "audio/wav"
	case ".m4a":
		return "audio/mp4"
	case ".amr":
		return "audio/amr"
	case ".aac":
		return "audio/aac"
	case ".ogg", ".oga":
		return "audio/ogg"
	case ".opus":
		return "audio/opus"
	case ".flac":
		return "audio/flac"
	case ".caf":
		return "audio/x-caf"
	case ".wma":
		return "audio/x-ms-wma"
	case ".mp4":
		return "video/mp4"
	case ".mov":
		return "video/quicktime"
	case ".webm":
		return "video/webm"
	case ".m4v":
		return "video/x-m4v"
	case ".mkv":
		return "video/x-matroska"
	case ".avi":
		return "video/x-msvideo"
	case ".3gp":
		return "video/3gpp"
	default:
		return ""
	}
}

func isActiveOrDangerousExt(ext string) bool {
	switch strings.ToLower(strings.TrimSpace(ext)) {
	case ".html", ".htm", ".xhtml", ".xht", ".shtml", ".mhtml",
		".svg", ".svgz",
		".xml", ".xsl", ".xslt", ".rdf", ".rss", ".atom", ".mml",
		".js", ".mjs", ".cjs":
		return true
	default:
		return false
	}
}

func isActiveOrDangerousMime(baseMime string) bool {
	switch baseMime {
	case "text/html",
		"application/xhtml+xml",
		"image/svg+xml",
		"text/xml",
		"application/xml",
		"text/xsl",
		"application/xslt+xml",
		"application/rdf+xml",
		"application/rss+xml",
		"application/atom+xml",
		"application/mathml+xml",
		"application/javascript",
		"text/javascript",
		"application/x-javascript",
		"application/ecmascript",
		"text/ecmascript":
		return true
	}
	return strings.HasSuffix(baseMime, "+xml")
}

func isSafeInlineRasterImageMime(baseMime string) bool {
	switch baseMime {
	case "image/png", "image/jpeg", "image/gif", "image/webp",
		"image/bmp", "image/x-icon", "image/vnd.microsoft.icon",
		"image/avif", "image/heic", "image/heif":
		return true
	default:
		return false
	}
}

func isSafeInlineTextMime(baseMime string) bool {
	switch baseMime {
	case "text/plain", "text/csv", "text/markdown", "text/yaml", "text/x-yaml", "application/json":
		return true
	default:
		return false
	}
}

func ensureUTF8Charset(ct string) string {
	if strings.Contains(strings.ToLower(ct), "charset=") {
		return ct
	}
	return ct + "; charset=utf-8"
}

// resolveSafeServePolicy determines Content-Type, Content-Disposition, and Content-Security-Policy
// using a positive allowlist for inline rendering. Unknown/extensionless files default to
// application/octet-stream + attachment + sandbox CSP so browsers never sniff active HTML/JS.
func resolveSafeServePolicy(fileName, explicitContentType string, forceDownload bool) (contentType, disposition, csp string) {
	baseName := filepath.Base(strings.ReplaceAll(strings.TrimSpace(fileName), "\\", "/"))
	ext := strings.ToLower(path.Ext(baseName))

	ct := strings.TrimSpace(explicitContentType)
	if ct == "" {
		ct = safeServeContentTypeForExt(ext)
	}
	if ct == "" {
		ct = "application/octet-stream"
	}

	baseMime := baseContentType(ct)

	// Active/XML/HTML/SVG/script/unknown types always force attachment + sandbox CSP.
	if isActiveOrDangerousExt(ext) || isActiveOrDangerousMime(baseMime) {
		if ext == ".svg" || ext == ".svgz" || baseMime == "image/svg+xml" {
			return ct, "attachment", safeSVGSandboxCSP
		}
		return ct, "attachment", safeSandboxCSP
	}

	if forceDownload {
		return ct, "attachment", safeSandboxCSP
	}

	// PDF must NOT carry the CSP `sandbox` directive because Chromium's built-in PDF viewer
	// and Firefox PDF.js fail to render sandboxed PDF documents.
	if baseMime == "application/pdf" {
		return ct, "inline", safePDFCSP
	}

	if isSafeInlineRasterImageMime(baseMime) ||
		strings.HasPrefix(baseMime, "audio/") ||
		strings.HasPrefix(baseMime, "video/") {
		return ct, "inline", safeSandboxCSP
	}

	if isSafeInlineTextMime(baseMime) {
		return ensureUTF8Charset(ct), "inline", safeSandboxCSP
	}

	return ct, "attachment", safeSandboxCSP
}

// applySafeFileServeHeaders sets Content-Type, X-Content-Type-Options, Content-Security-Policy,
// and Content-Disposition on w before streaming file bytes.
func applySafeFileServeHeaders(w http.ResponseWriter, fileName, explicitContentType string, forceDownload bool) {
	ct, disp, csp := resolveSafeServePolicy(fileName, explicitContentType, forceDownload)
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Type", ct)
	h.Del("Content-Security-Policy")
	h.Set("Content-Security-Policy", csp)
	h.Set("Content-Disposition", formatContentDisposition(disp, fileName))
}

// sanitizeProxiedFileHeaders enforces safe file-serving headers on reverse-proxied static artifact responses.
func sanitizeProxiedFileHeaders(h http.Header, fileName string, forceDownload bool) {
	h.Del("Content-Security-Policy")
	h.Del("Content-Security-Policy-Report-Only")
	h.Del("Set-Cookie")
	h.Del("Service-Worker-Allowed")
	h.Set("X-Content-Type-Options", "nosniff")

	upstreamDisp := strings.ToLower(strings.TrimSpace(h.Get("Content-Disposition")))
	if strings.HasPrefix(upstreamDisp, "attachment") {
		forceDownload = true
	}

	upstreamCT := strings.TrimSpace(h.Get("Content-Type"))
	if upstreamCT == "" {
		upstreamCT = "application/octet-stream"
	}
	ct, disp, csp := resolveSafeServePolicy(fileName, upstreamCT, forceDownload)
	h.Set("Content-Type", ct)
	h.Set("Content-Security-Policy", csp)
	h.Set("Content-Disposition", formatContentDisposition(disp, fileName))
}

// safeArtifactResponseWriter wraps an http.ResponseWriter for /static/artifacts/* reverse-proxy
// responses so upstream headers are sanitized before any status or body bytes are written.
type safeArtifactResponseWriter struct {
	http.ResponseWriter
	fileName      string
	forceDownload bool
	wroteHeader   bool
}

func (w *safeArtifactResponseWriter) WriteHeader(statusCode int) {
	if !w.wroteHeader {
		w.wroteHeader = true
		h := w.Header()
		if statusCode >= 200 && statusCode < 300 {
			sanitizeProxiedFileHeaders(h, w.fileName, w.forceDownload)
		} else {
			h.Del("Content-Security-Policy")
			h.Del("Content-Security-Policy-Report-Only")
			h.Del("Set-Cookie")
			h.Del("Service-Worker-Allowed")
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("Content-Security-Policy", safeSandboxCSP)
		}
	}
	w.ResponseWriter.WriteHeader(statusCode)
}

func (w *safeArtifactResponseWriter) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(b)
}

func (w *safeArtifactResponseWriter) Flush() {
	if fl, ok := w.ResponseWriter.(http.Flusher); ok {
		fl.Flush()
	}
}

func (w *safeArtifactResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
