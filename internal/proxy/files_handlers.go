package proxy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"antigravity-mobile/internal/e2ee"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/logx"
)

func readRegularFileLimitedNoFollow(path string, maxBytes int64) ([]byte, error) {
	f, err := openRegularNoFollow(path)
	if err != nil {
		return nil, err
	}
	return readOpenedRegularFileLimited(f, maxBytes)
}

// readRegularFileLimitedNoFollowWithValidator opens a regular file without following symlinks,
// validates the resolved final path with validateFinalPath, and reads at most maxBytes.
func readRegularFileLimitedNoFollowWithValidator(path string, maxBytes int64, validateFinalPath func(string) bool) ([]byte, error) {
	f, err := openRegularNoFollowWithValidator(path, validateFinalPath)
	if err != nil {
		return nil, err
	}
	return readOpenedRegularFileLimited(f, maxBytes)
}

func readOpenedRegularFileLimited(f *os.File, maxBytes int64) ([]byte, error) {
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular file")
	}
	if maxBytes > 0 && fi.Size() > maxBytes {
		return nil, fmt.Errorf("file exceeds size limit")
	}
	if maxBytes <= 0 {
		maxBytes = maxReadSizeBytes
	}
	return io.ReadAll(io.LimitReader(f, maxBytes))
}

// ensureNotSymlinkTarget refuses writes or deletes when path itself is a symbolic link.
func ensureNotSymlinkTarget(path string) error {
	if fi, err := os.Lstat(path); err == nil {
		if fi.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("拒绝操作符号链接目标")
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	return nil
}

// isPrivateKeyFileHeader probes the start of a regular file to detect PEM/OpenSSH private key banners.
func isPrivateKeyFileHeader(f *os.File) bool {
	buf := make([]byte, 256)
	n, err := f.ReadAt(buf, 0)
	if err != nil && err != io.EOF {
		return false
	}
	sample := string(buf[:n])
	return strings.Contains(sample, "-----BEGIN ") ||
		strings.Contains(sample, "PRIVATE KEY")
}

// isBinaryContentExtension reports whether an extension represents binary files (images, audio, video, archives, compiled docs)
// that cannot be displayed as plain text in the markdown/artifact content viewer.
func isBinaryContentExtension(ext string) bool {
	switch strings.ToLower(ext) {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".heic", ".heif", ".bmp", ".ico", ".tiff", ".tif",
		".mp4", ".mov", ".m4v", ".webm", ".avi", ".mkv", ".3gp", ".ts", ".flv",
		".mp3", ".wav", ".m4a", ".aac", ".flac", ".ogg",
		".pdf", ".pptx", ".ppt", ".key", ".docx", ".doc", ".xlsx", ".xls",
		".zip", ".tar", ".gz", ".7z", ".rar", ".zst", ".bz2", ".xz",
		".dwg", ".dxf", ".psd", ".ai", ".sketch", ".fig", ".blend", ".fbx", ".glb", ".stl", ".step", ".stp", ".iges", ".igs",
		".sqlite", ".db", ".apk", ".ipa", ".dmg", ".pkg", ".msi", ".iso",
		".class", ".pyc", ".o", ".a", ".wasm",
		".exe", ".dll", ".so", ".dylib", ".bin":
		return true
	default:
		return false
	}
}

// GetFileContent retrieves the file content and companion metadata if present.
func GetFileContent(rawURI, cascadeID string) (*FileContentResult, error) {
	if strings.TrimSpace(rawURI) == "" && strings.TrimSpace(cascadeID) != "" {
		rawURI = "implementation_plan.md"
	}

	filePath, err := ResolveLocalFilePath(rawURI, cascadeID)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve file path: %w", err)
	}
	return readFileContentFromResolvedPath(filePath)
}

func (p *Proxy) getFileContentForRequest(ctx context.Context, rawURI, cascadeID string) (*FileContentResult, error) {
	if strings.TrimSpace(rawURI) == "" && strings.TrimSpace(cascadeID) != "" {
		rawURI = "implementation_plan.md"
	}

	if p != nil && p.isCloudCascadeForFileRequest(ctx, cascadeID) && !isLocalInboxAttachmentURI(rawURI) {
		res, err := p.getCloudFileContent(ctx, rawURI, cascadeID)
		if err == nil {
			return res, nil
		}
		if !errors.Is(err, errCloudUpstreamOffline) {
			return nil, err
		}
		// Only fall back to an existing safe local file when upstream is offline.
		if localPath, localErr := p.resolveFilePathForRequest(ctx, rawURI, cascadeID); localErr == nil && isExistingReadableFile(localPath) {
			return readFileContentFromResolvedPath(localPath)
		}
		return nil, err
	}

	filePath, err := p.resolveFilePathForRequest(ctx, rawURI, cascadeID)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve file path: %w", err)
	}
	return readFileContentFromResolvedPath(filePath)
}

func readFileContentFromResolvedPath(filePath string) (*FileContentResult, error) {
	if resolved, err := filepath.EvalSymlinks(filePath); err == nil {
		filePath = resolved
	}
	if !IsSafeReadableFilePath(filePath) {
		return nil, errAccessRestricted
	}

	f, err := openRegularNoFollow(filePath)
	if err != nil {
		return nil, errFileNotFound
	}
	defer f.Close()
	if isKeyExtensionPath(filePath) && isPrivateKeyFileHeader(f) {
		return nil, errAccessRestricted
	}
	fi, err := f.Stat()
	if err != nil {
		return nil, errFileNotFound
	}
	if fi.IsDir() || !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular file")
	}
	textPreviewMax := maxReadSizeBytes
	if prefs := GetActiveFileTransferPrefs(); prefs.MaxPreviewMB > 0 {
		customBytes := int64(prefs.MaxPreviewMB) * 1024 * 1024
		// Keep in-memory JSON text preview capped at maxReadSizeBytes (10MB), while still
		// honoring tighter user-configured preview limits (e.g. 5MB).
		if customBytes < int64(textPreviewMax) {
			textPreviewMax = int(customBytes)
		}
	}
	if fi.Size() > int64(textPreviewMax) {
		return nil, fmt.Errorf("%w: file size (%d MB) exceeds %dMB preview limit", errPreviewSizeLimitExceeded, (fi.Size()+1048575)/(1024*1024), textPreviewMax/(1024*1024))
	}

	ext := strings.ToLower(filepath.Ext(filePath))
	if isBinaryContentExtension(ext) {
		return nil, fmt.Errorf("%w: %s", errBinaryFileNotPreviewable, filepath.Base(filePath))
	}

	contentBytes, err := io.ReadAll(io.LimitReader(f, int64(textPreviewMax)+1))
	if err != nil {
		return nil, fmt.Errorf("failed to read file")
	}
	if len(contentBytes) > textPreviewMax {
		return nil, fmt.Errorf("%w: file size exceeds %dMB preview limit", errPreviewSizeLimitExceeded, textPreviewMax/(1024*1024))
	}

	if !utf8.Valid(contentBytes) {
		return nil, fmt.Errorf("%w: file contains binary data and cannot be displayed as text", errBinaryFileNotPreviewable)
	}

	res := &FileContentResult{
		URI:      "file://" + filePath,
		Filename: filepath.Base(filePath),
		Content:  string(contentBytes),
	}

	// Check companion metadata file (open with O_NOFOLLOW + size cap to prevent symlink races/OOM)
	metaFile := filePath + ".metadata.json"
	if IsSafeReadableFilePath(metaFile) {
		if metaBytes, err := readRegularFileLimitedNoFollow(metaFile, 1<<20); err == nil {
			var meta ArtifactMetadata
			if err := json.Unmarshal(metaBytes, &meta); err == nil {
				res.Summary = strings.TrimSpace(meta.Summary)
				res.RequestFeedback = meta.RequestFeedback
				res.UserFacing = meta.IsUserFacing()
			}
		}
	}

	return res, nil
}

// HandleFileContent handles GET /api/v1/files/content?uri=...&cascade_id=...
func (p *Proxy) HandleFileContent(w http.ResponseWriter, r *http.Request) {
	w = wrapLangResponseWriter(w, r)
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	startedAt := time.Now()
	q := r.URL.Query()
	uri := strings.TrimSpace(q.Get("uri"))
	cascadeID := strings.TrimSpace(q.Get("cascade_id"))
	fileLabel := diagnosticFileLabel(uri)
	relay := e2ee.IsRelayTransport(r.Context()) || e2ee.IsE2EEDecrypted(r.Context())

	if uri == "" && cascadeID == "" {
		http.Error(w, "uri or cascade_id is required", http.StatusBadRequest)
		return
	}

	// Transparently bridge MCP App ui:// resources into the standard file content endpoint
	// so <agent-embed src="ui://..."> renders cleanly across all clients without extra UI.
	if strings.HasPrefix(strings.ToLower(uri), "ui://") {
		explicitServer, _, cleanURI, uriCascadeID, stepIdx, hasStep := splitMcpAppURIWithCascade(uri)
		effectiveCascadeID := cascadeID
		if effectiveCascadeID == "" {
			effectiveCascadeID = uriCascadeID
		} else if uriCascadeID != "" && !strings.EqualFold(effectiveCascadeID, uriCascadeID) {
			// Guard against mismatched cascade_id vs synthetic URI scope: never resolve another conversation's step index.
			hasStep = false
			stepIdx = 0
		}
		reqServer := strings.TrimSpace(q.Get("serverName"))
		lookupServer := reqServer
		if lookupServer == "" {
			lookupServer = explicitServer
		}
		stepCtx, hasStepCtx := lookupMcpAppStepContext(effectiveCascadeID, lookupServer, cleanURI, stepIdx, hasStep)
		if !hasStepCtx && effectiveCascadeID != "" {
			stepCtx, hasStepCtx = p.rehydrateMcpAppStepContext(r.Context(), effectiveCascadeID, lookupServer, cleanURI, stepIdx, hasStep)
		}
		fetchServer := reqServer
		if fetchServer == "" && explicitServer == "" && hasStepCtx && stepCtx.ServerName != "" {
			fetchServer = stepCtx.ServerName
		}
		content, _, _, status, err := p.fetchMcpAppResourceHTML(r.Context(), uri, fetchServer)
		if err != nil {
			if status < 400 {
				status = http.StatusBadGateway
			}
			slog.Warn("[Files] content ui:// failed", "file", fileLabel, "status", status, "relay", relay, "ms", time.Since(startedAt).Milliseconds(), "err", logx.SanitizeDiagnosticLine(err.Error()))
			w.Header().Set(HeaderMgyError, "mcp_app_resource_failed")
			errBytes, _ := json.Marshal(map[string]string{"error": err.Error()})
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Content-Length", strconv.Itoa(len(errBytes)))
			w.WriteHeader(status)
			_, _ = w.Write(errBytes)
			return
		}
		name := "mcp_app.html"
		if u, uErr := url.Parse(cleanURI); uErr == nil {
			if base := strings.TrimSpace(filepath.Base(u.Path)); base != "" && base != "." && base != "/" {
				name = base
			} else if strings.TrimSpace(u.Host) != "" {
				name = strings.TrimSpace(u.Host)
			}
		}
		res := &FileContentResult{
			URI:      uri,
			Filename: name,
			Content:  content,
		}
		if hasStepCtx {
			res.McpServerName = stepCtx.ServerName
			res.McpToolName = stepCtx.ToolName
			res.McpToolInput = stepCtx.ArgumentsJSON
			res.McpToolResult = stepCtx.ToolResultJSON
		} else if lookupServer != "" {
			res.McpServerName = lookupServer
		}
		data, err := json.Marshal(res)
		if err != nil {
			writeJSONError(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if elapsed := time.Since(startedAt); elapsed >= slowFileTransferThreshold {
			slog.Warn("[Files] content ui:// slow", "file", fileLabel, "bytes", len(data), "relay", relay, "ms", elapsed.Milliseconds())
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
		return
	}

	result, err := p.getFileContentForRequest(r.Context(), uri, cascadeID)
	if err != nil {
		status := http.StatusNotFound
		var cloudTooLarge *cloudFileTooLargeError
		switch {
		case errors.Is(err, errAccessRestricted):
			status = http.StatusForbidden
			w.Header().Set(HeaderMgyError, ErrCodeFileAccessRestricted)
		case errors.Is(err, errBinaryFileNotPreviewable):
			status = http.StatusUnsupportedMediaType
			w.Header().Set(HeaderMgyError, ErrCodeFileBinaryNotPreviewable)
		case errors.Is(err, errPreviewSizeLimitExceeded) || errors.As(err, &cloudTooLarge):
			status = http.StatusRequestEntityTooLarge
			w.Header().Set(HeaderMgyError, ErrCodeFilePreviewLimitExceeded)
		default:
			w.Header().Set(HeaderMgyError, ErrCodeFileNotFound)
		}
		slog.Warn("[Files] content failed", "file", fileLabel, "status", status, "relay", relay, "ms", time.Since(startedAt).Milliseconds(), "err", logx.SanitizeDiagnosticLine(err.Error()))
		errBytes, _ := json.Marshal(map[string]string{"error": err.Error()})
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Length", strconv.Itoa(len(errBytes)))
		w.WriteHeader(status)
		_, _ = w.Write(errBytes)
		return
	}

	data, err := json.Marshal(result)
	if err != nil {
		slog.Warn("[Files] content encode failed", "file", fileLabel, "relay", relay, "ms", time.Since(startedAt).Milliseconds(), "err", logx.SanitizeDiagnosticLine(err.Error()))
		errBytes, _ := json.Marshal(map[string]string{"error": err.Error()})
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Length", strconv.Itoa(len(errBytes)))
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write(errBytes)
		return
	}

	if elapsed := time.Since(startedAt); elapsed >= slowFileTransferThreshold || len(data) >= 2*1024*1024 {
		slog.Warn("[Files] content slow/large", "file", fileLabel, "bytes", len(data), "relay", relay, "ms", elapsed.Milliseconds())
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// HandleFileRaw streams binary or raw file contents with proper Content-Disposition and Range support.
// GET /api/v1/files/raw?uri=...&cascade_id=...
func (p *Proxy) HandleFileRaw(w http.ResponseWriter, r *http.Request) {
	w = wrapLangResponseWriter(w, r)
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	startedAt := time.Now()
	q := r.URL.Query()
	uri := strings.TrimSpace(q.Get("uri"))
	cascadeID := strings.TrimSpace(q.Get("cascade_id"))
	fileLabel := diagnosticFileLabel(uri)
	relay := e2ee.IsRelayTransport(r.Context()) || e2ee.IsE2EEDecrypted(r.Context())

	if uri == "" && cascadeID == "" {
		http.Error(w, "uri or cascade_id is required", http.StatusBadRequest)
		return
	}

	cloudStartedAt := time.Now()
	if p != nil && p.isCloudCascadeForFileRequest(r.Context(), cascadeID) && !isLocalInboxAttachmentURI(uri) {
		rawTarget := uri
		if rawTarget == "" {
			rawTarget = "implementation_plan.md"
		}
		p.serveCloudFileRaw(w, r, rawTarget, cascadeID, fileLabel, relay, startedAt)
		return
	}
	cloudElapsed := time.Since(cloudStartedAt)

	resolveStartedAt := time.Now()
	filePath, err := p.resolveFilePathForRequest(r.Context(), uri, cascadeID)
	if err != nil {
		if errors.Is(err, errAccessRestricted) {
			slog.Info("[Files] denied raw download", "file", fileLabel, "relay", relay)
			w.Header().Set(HeaderMgyError, ErrCodeFileAccessRestricted)
			http.Error(w, "access to file is restricted", http.StatusForbidden)
			return
		}
		slog.Warn("[Files] raw resolve failed", "file", fileLabel, "relay", relay, "ms", time.Since(startedAt).Milliseconds(), "err", logx.SanitizeDiagnosticLine(err.Error()))
		http.Error(w, fmt.Sprintf("failed to resolve file path: %v", err), http.StatusBadRequest)
		return
	}

	if resolved, err := filepath.EvalSymlinks(filePath); err == nil {
		filePath = resolved
	}
	if !IsSafeReadableFilePath(filePath) {
		slog.Info("[Files] denied raw download", "path", filePath, "uri", uri)
		w.Header().Set(HeaderMgyError, ErrCodeFileAccessRestricted)
		http.Error(w, "access to file is restricted", http.StatusForbidden)
		return
	}
	resolveElapsed := time.Since(resolveStartedAt)

	openStartedAt := time.Now()
	f, err := openRegularNoFollow(filePath)
	if err != nil {
		slog.Warn("[Files] raw open failed", "file", fileLabel, "status", http.StatusNotFound, "relay", relay, "ms", time.Since(startedAt).Milliseconds())
		w.Header().Set(HeaderMgyError, ErrCodeFileNotFound)
		http.Error(w, "file not found", http.StatusNotFound)
		return
	}
	defer f.Close()
	if isKeyExtensionPath(filePath) && isPrivateKeyFileHeader(f) {
		slog.Info(fmt.Sprintf("[Files] denied raw download of private key header in %s", filePath))
		w.Header().Set(HeaderMgyError, ErrCodeFileAccessRestricted)
		http.Error(w, "access to file is restricted", http.StatusForbidden)
		return
	}
	fi, err := f.Stat()
	if err != nil {
		w.Header().Set(HeaderMgyError, ErrCodeFileNotFound)
		http.Error(w, "file not found", http.StatusNotFound)
		return
	}
	if fi.IsDir() {
		http.Error(w, "path is a directory", http.StatusBadRequest)
		return
	}
	if !fi.Mode().IsRegular() {
		http.Error(w, "not a regular file", http.StatusBadRequest)
		return
	}
	openElapsed := time.Since(openStartedAt)

	fileName := filepath.Base(filePath)
	ext := strings.ToLower(filepath.Ext(filePath))
	w.Header().Set("X-File-Size", strconv.FormatInt(fi.Size(), 10))
	forceDownload := q.Get("download") == "1"

	// Dual-tier mobile preview transcode: ?preview=thumb (bubble ~40-90KB) or ?preview=1 (viewer ~150-450KB).
	// Transcoded JPEG previews are small enough to bypass raw download/preview ceilings; any fallback
	// to raw passthrough still goes through enforceRawFileTransferLimits below.
	previewStartedAt := time.Now()
	if previewMode := parseImagePreviewMode(q.Get("preview")); previewMode != imagePreviewNone && isTranscodablePreviewExt(ext) {
		previewETag := buildFileRawETag(filePath, fi, previewMode)
		if ifNoneMatchMatches(r.Header.Get("If-None-Match"), previewETag) {
			w.Header().Set("ETag", previewETag)
			w.Header().Set("Cache-Control", "private, no-cache")
			w.WriteHeader(http.StatusNotModified)
			return
		}
		if previewBytes, ok := getOrBuildImagePreview(filePath, ext, fi, f, previewMode); ok {
			previewName := strings.TrimSuffix(fileName, filepath.Ext(fileName)) + ".jpg"
			applySafeFileServeHeaders(w, previewName, "image/jpeg", false)
			w.Header().Set("ETag", previewETag)
			w.Header().Set("Cache-Control", "private, no-cache")
			http.ServeContent(w, r, previewName, fi.ModTime(), bytes.NewReader(previewBytes))
			return
		}
		_, _ = f.Seek(0, io.SeekStart)
	}
	previewElapsed := time.Since(previewStartedAt)

	if enforceRawFileTransferLimits(w, r, fi.Size(), forceDownload, true) {
		slog.Warn("[Files] raw rejected by transfer limit", "file", fileLabel, "bytes", fi.Size(), "relay", relay, "download", forceDownload, "ms", time.Since(startedAt).Milliseconds())
		return
	}

	applySafeFileServeHeaders(w, fileName, "", forceDownload)

	etag := buildFileRawETag(filePath, fi, imagePreviewNone)
	w.Header().Set("ETag", etag)
	// Uploaded media inside the content-addressed Inbox is immutable; allow 2-day client caching
	// so sent images and videos never re-download from the gateway on every open.
	if inboxDir, err := AttachmentInboxDir(); err == nil && inboxDir != "" &&
		strings.HasPrefix(filepath.Clean(filePath), filepath.Clean(inboxDir)+string(os.PathSeparator)) {
		w.Header().Set("Cache-Control", "private, max-age=172800, immutable")
	} else {
		w.Header().Set("Cache-Control", "private, no-cache")
	}

	serveStartedAt := time.Now()
	http.ServeContent(w, r, fileName, fi.ModTime(), f)
	serveElapsed := time.Since(serveStartedAt)
	if elapsed := time.Since(startedAt); elapsed >= slowFileTransferThreshold {
		slog.Warn("[Files] raw slow",
			"file", fileLabel,
			"bytes", fi.Size(),
			"relay", relay,
			"ms", elapsed.Milliseconds(),
			"cloud_ms", cloudElapsed.Milliseconds(),
			"resolve_ms", resolveElapsed.Milliseconds(),
			"open_ms", openElapsed.Milliseconds(),
			"preview_ms", previewElapsed.Milliseconds(),
			"serve_ms", serveElapsed.Milliseconds(),
		)
	}
}

// formatContentDisposition builds an RFC 6266 / RFC 5987 compliant Content-Disposition header
// whose entire value is strictly printable US-ASCII (0x20..0x7E).
//
// Putting unescaped UTF-8 into legacy filename="..." violates RFC 6266 / RFC 9110 and causes
// strict clients (e.g. Android OkHttp Headers.Builder.add over E2EE and browser Fetch Headers.set)
// to reject or drop the header.
func formatContentDisposition(disposition, fileName string) string {
	disp := strings.ToLower(strings.TrimSpace(disposition))
	if disp != "inline" && disp != "attachment" {
		disp = "attachment"
	}
	cleanName := sanitizeContentDispositionFilename(fileName)
	asciiFallback := asciiContentDispositionFallback(cleanName)
	encodedName := encodeRFC5987ValueChars(cleanName)
	return fmt.Sprintf(`%s; filename="%s"; filename*=UTF-8''%s`, disp, asciiFallback, encodedName)
}

func sanitizeContentDispositionFilename(name string) string {
	var b strings.Builder
	b.Grow(len(name))
	for _, r := range name {
		if r < 0x20 || r == 0x7f || r == '/' || r == '\\' {
			continue
		}
		b.WriteRune(r)
	}
	out := strings.TrimSpace(b.String())
	if out == "" {
		return "file"
	}
	return out
}

func asciiContentDispositionFallback(cleanName string) string {
	ext := ""
	stem := cleanName
	if idx := strings.LastIndexByte(cleanName, '.'); idx > 0 && idx < len(cleanName)-1 {
		rawExt := cleanName[idx:]
		var eb strings.Builder
		eb.WriteByte('.')
		for i := 1; i < len(rawExt); i++ {
			c := rawExt[i]
			if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' {
				eb.WriteByte(c)
			}
		}
		if eb.Len() > 1 && eb.Len() <= 16 {
			ext = eb.String()
			stem = cleanName[:idx]
		}
	}

	var sb strings.Builder
	sb.Grow(len(stem))
	prevReplaced := false
	for _, r := range stem {
		if r >= 0x20 && r <= 0x7e && r != '"' && r != '\\' && r != '/' && r != ';' {
			sb.WriteByte(byte(r))
			prevReplaced = false
		} else if !prevReplaced {
			if sb.Len() > 0 && sb.String()[sb.Len()-1] != '_' {
				sb.WriteByte('_')
			}
			prevReplaced = true
		}
	}
	safeStem := strings.Trim(sb.String(), " _.")
	if safeStem == "" {
		safeStem = "file"
	}
	return safeStem + ext
}

// encodeRFC5987ValueChars percent-encodes UTF-8 bytes outside RFC 5987 attr-char.
func encodeRFC5987ValueChars(s string) string {
	const hexDigits = "0123456789ABCDEF"
	var b strings.Builder
	b.Grow(len(s) * 2)
	for i := 0; i < len(s); i++ {
		c := s[i]
		isAttrChar := (c >= 'a' && c <= 'z') ||
			(c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') ||
			c == '!' || c == '#' || c == '$' || c == '&' || c == '+' || c == '-' || c == '.' ||
			c == '^' || c == '_' || c == '`' || c == '|' || c == '~'
		if isAttrChar {
			b.WriteByte(c)
		} else {
			b.WriteByte('%')
			b.WriteByte(hexDigits[c>>4])
			b.WriteByte(hexDigits[c&0x0f])
		}
	}
	return b.String()
}

func writeRelayResponseTooLarge(w http.ResponseWriter, r *http.Request, fileSize int64) {
	uiLang := resolveRequestUILang(r)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Mgy-Error", "relay_response_too_large")
	w.WriteHeader(http.StatusRequestEntityTooLarge)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error":      "relay_response_too_large",
		"sizeBytes":  fileSize,
		"relayMaxMB": int(e2ee.MaxRelayResponseBytes / (1024 * 1024)),
		"message": i18n.T20For(
			uiLang,
			"文件超过中继 64MB 限制：免费中继带宽由大家共享，为避免大文件占满通道影响消息响应，请切换局域网或 VPN 直连后预览或下载，感谢理解。",
			"檔案超過中繼 64MB 限制：免費中繼頻寬由大家共享，為避免大檔案佔滿通道影響訊息回應，請切換區域網路或 VPN 直連後預覽或下載，感謝理解。",
			"File exceeds the 64 MB relay limit. Free relay bandwidth is shared across users—to keep chats responsive, please switch to direct LAN or a personal VPN (e.g. Tailscale) to preview or download. Thanks for understanding.",
			"ファイルがリレー 64MB 制限を超えています。無料リレーは全ユーザーで帯域を共有しているため、応答速度を保つために LAN 直結または VPN 経由でプレビュー・ダウンロードしてください。ご理解ありがとうございます。",
			"Dosya 64 MB aktarım sınırını aşıyor. Ücretsiz aktarım bant genişliği tüm kullanıcılarla paylaşıldığından, yanıt hızını korumak için lütfen doğrudan LAN veya kişisel VPN (örn. Tailscale) üzerinden önizleyin ya da indirin. Anlayışınız için teşekkürler.",
			"Tệp vượt giới hạn 64 MB của Relay. Băng thông Relay miễn phí được chia sẻ chung cho mọi người dùng—để giữ phản hồi mượt mà, vui lòng chuyển sang LAN trực tiếp hoặc VPN cá nhân (như Tailscale) để xem trước hoặc tải xuống. Cảm ơn bạn đã thông cảm.",
			"파일이 릴레이 64MB 제한을 초과합니다. 무료 릴레이 대역폭은 모든 사용자가 함께 사용하므로 쾌적한 응답을 위해 직접 LAN 또는 개인 VPN(예: Tailscale)으로 전환하여 미리보기하거나 다운로드해 주세요. 양해 부탁드립니다.",
			"O arquivo excede o limite de 64 MB do Relay. A largura de banda do Relay gratuito é compartilhada entre todos os usuários—para manter as respostas rápidas, mude para LAN direta ou VPN pessoal (ex.: Tailscale) para visualizar ou baixar. Obrigado pela compreensão.",
			"Файл превышает лимит ретранслятора в 64 МБ. Пропускная способность бесплатного ретранслятора общая для всех пользователей — чтобы чаты оставались быстрыми, переключитесь на прямое подключение по локальной сети или личный VPN (например, Tailscale) для предпросмотра или загрузки. Спасибо за понимание.",
			"El archivo supera el límite de 64 MB del Relay. El ancho de banda del Relay gratuito se comparte entre todos los usuarios; para mantener la fluidez de los chats, cambia a conexión directa por LAN o a una VPN personal (por ejemplo, Tailscale) para previsualizar o descargar. Gracias por tu comprensión.",
			"Die Datei überschreitet das 64-MB-Relay-Limit. Die kostenlose Relay-Bandbreite wird von allen Nutzern geteilt — wechsle für Vorschau oder Download bitte auf direktes LAN oder ein persönliches VPN (z. B. Tailscale), damit Chats reaktionsschnell bleiben. Vielen Dank für dein Verständnis.",
			"Le fichier dépasse la limite de 64 Mo du Relay. La bande passante du Relay gratuit étant partagée, passez en LAN direct ou sur un VPN personnel (ex. Tailscale) pour prévisualiser ou télécharger sans ralentir les chats. Merci de votre compréhension.",
			"File melebihi batas Relay 64 MB. Bandwidth Relay gratis dipakai bersama — agar chat tetap responsif, beralihlah ke LAN langsung atau VPN pribadi (mis. Tailscale) untuk pratinjau atau mengunduh. Terima kasih atas pengertiannya.",
			"ไฟล์มีขนาดเกินขีดจำกัด Relay 64 MB เนื่องจากแบนด์วิดท์ Relay ฟรีใช้งานร่วมกัน เพื่อให้แชทยังคงตอบสนองเร็ว กรุณาสลับไปใช้ LAN โดยตรงหรือ VPN ส่วนตัว (เช่น Tailscale) เพื่อดูตัวอย่างหรือดาวน์โหลด ขอบคุณที่เข้าใจ",
			"Il file supera il limite di 64 MB del Relay. La banda del Relay gratuito è condivisa tra gli utenti: per mantenere le chat reattive, passa a LAN diretta o a una VPN personale (es. Tailscale) per l'anteprima o il download. Grazie per la comprensione.",
			"Plik przekracza limit 64 MB dla Relay. Bezpłatne pasmo Relay jest współdzielone między użytkownikami — aby zachować płynność czatów, przełącz się na bezpośrednie połączenie LAN lub prywatny VPN (np. Tailscale), aby podejrzeć lub pobrać plik. Dziękujemy za zrozumienie.",
			"يتجاوز الملف حد Relay البالغ 64 MB. نطاق Relay المجاني مشترك بين المستخدمين — للحفاظ على سرعة الدردشة، يرجى التبديل إلى اتصال LAN مباشر أو VPN شخصي (مثل Tailscale) للمعاينة أو التنزيل. شكراً لتفهمك.",
			"Файл перевищує обмеження Relay у 64 МБ. Безкоштовна смуга пропускання Relay спільна для користувачів — щоб чати залишалися швидкими, перемкніться на пряме підключення LAN або особистий VPN (наприклад, Tailscale) для перегляду чи завантаження. Дякуємо за розуміння.",
			"הקובץ חורג ממגבלת ה-Relay של 64 MB. רוחב הפס החינמי של Relay משותף בין המשתמשים — כדי לשמור על תגובה מהירה בצ׳אט, עבור לחיבור LAN ישיר או VPN אישי (כגון Tailscale) לתצוגה מקדימה או להורדה. תודה על ההבנה.",
			"Fail melebihi had Relay 64 MB. Jalur lebar Relay percuma dikongsi bersama pengguna lain — bagi memastikan sembang kekal pantas, sila tukar kepada LAN terus atau VPN peribadi (cth. Tailscale) untuk pratonton atau muat turun. Terima kasih kerana memahami.",
		),
	})
}

// enforceRawFileTransferLimits enforces both user-configured file transfer limits (on LAN & Relay)
// and the absolute 64 MiB single-file ceiling on E2EE relay transport.
// Returns true if it wrote a 413 response and the caller should return immediately.
func enforceRawFileTransferLimits(w http.ResponseWriter, r *http.Request, fileSize int64, forceDownload, checkInlineGuard bool) bool {
	if r.Method == http.MethodHead {
		return false
	}
	isRelay := e2ee.IsRelayTransport(r.Context()) || e2ee.IsE2EEDecrypted(r.Context())
	limits := GetActiveFileTransferPrefs()
	uiLang := resolveRequestUILang(r)
	sizeMB := (fileSize + 1048575) / (1024 * 1024)

	if checkInlineGuard && !forceDownload && r.URL.Query().Get("inline_guard") == "1" {
		maxPrevBytes := int64(limits.MaxPreviewMB) * 1024 * 1024
		if isRelay {
			if maxPrevBytes > 0 && maxPrevBytes < e2ee.MaxRelayResponseBytes && fileSize > maxPrevBytes {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.Header().Set("Cache-Control", "no-store")
				w.Header().Set("X-Mgy-Error", "preview_limit_exceeded")
				w.WriteHeader(http.StatusRequestEntityTooLarge)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"error":        "preview_limit_exceeded",
					"sizeBytes":    fileSize,
					"maxPreviewMB": limits.MaxPreviewMB,
					"message": i18n.Sprintf20For(
						uiLang,
						"文件大小 (%d MB) 超过当前在线预览上限 (%d MB)，已禁止预览，请直接下载查看。",
						"檔案大小 (%d MB) 超過目前線上預覽上限 (%d MB)，已禁止預覽，請直接下載查看。",
						"File size (%d MB) exceeds the current inline preview limit (%d MB). Inline preview is disabled; please download to view.",
						"ファイルサイズ (%d MB) が現在のオンラインプレビュー上限 (%d MB) を超えているためプレビューできません。ダウンロードしてご確認ください。",
						"Dosya boyutu (%d MB) mevcut çevrimiçi önizleme sınırını (%d MB) aşıyor. Önizleme devre dışı bırakıldı; görüntülemek için lütfen indirin.",
						"Kích thước tệp (%d MB) vượt giới hạn xem trước trực tuyến (%d MB). Vui lòng tải xuống để xem.",
						"파일 크기(%d MB)가 현재 인라인 미리보기 한도(%d MB)를 초과합니다. 다운로드하여 확인해 주세요.",
						"O tamanho do arquivo (%d MB) excede o limite de pré-visualização inline (%d MB). Baixe o arquivo para visualizar.",
						"Размер файла (%d MB) превышает текущий лимит встроенного предпросмотра (%d MB). Предпросмотр отключён; скачайте файл для просмотра.",
						"El tamaño del archivo (%d MB) supera el límite actual de vista previa en línea (%d MB). La vista previa está desactivada; descárgalo para verlo.",
						"Die Dateigröße (%d MB) überschreitet das aktuelle Limit für die Inline-Vorschau (%d MB). Die Vorschau ist deaktiviert; bitte zum Ansehen herunterladen.",
						"La taille du fichier (%d Mo) dépasse la limite d'aperçu en ligne (%d Mo). L'aperçu est désactivé ; téléchargez le fichier pour le consulter.",
						"Ukuran file (%d MB) melebihi batas pratinjau langsung saat ini (%d MB). Pratinjau dinonaktifkan; silakan unduh untuk melihat.",
						"ขนาดไฟล์ (%d MB) เกินขีดจำกัดการดูตัวอย่างแบบออนไลน์ปัจจุบัน (%d MB) ปิดการดูตัวอย่างแล้ว กรุณาดาวน์โหลดเพื่อดู",
						"La dimensione del file (%d MB) supera il limite attuale di anteprima in linea (%d MB). L'anteprima è disattivata; scarica il file per visualizzarlo.",
						"Rozmiar pliku (%d MB) przekracza bieżący limit podglądu online (%d MB). Podgląd jest wyłączony; pobierz plik, aby go zobaczyć.",
						"يتجاوز حجم الملف (%d MB) الحد الحالي للمعاينة المضمنة (%d MB). تم تعطيل المعاينة المضمنة؛ يرجى التنزيل للعرض.",
						"Розмір файлу (%d MB) перевищує поточний ліміт попереднього перегляду (%d MB). Попередній перегляд вимкнено; завантажте файл, щоб переглянути його.",
						"גודל הקובץ (%d MB) חורג ממגבלת התצוגה המקדימה הנוכחית (%d MB). התצוגה המקדימה מושבתת; יש להוריד לצפייה.",
						"Saiz fail (%d MB) melebihi had pratonton dalam talian semasa (%d MB). Pratonton dinyahdayakan; sila muat turun untuk melihat.",
						sizeMB,
						limits.MaxPreviewMB,
					),
				})
				return true
			}
			if exceedsRelayRawDownloadLimit(fileSize, r.Header.Get("Range"), e2ee.MaxRelayResponseBytes) {
				writeRelayResponseTooLarge(w, r, fileSize)
				return true
			}
		} else if maxPrevBytes > 0 && fileSize > maxPrevBytes {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Mgy-Error", "preview_limit_exceeded")
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error":        "preview_limit_exceeded",
				"sizeBytes":    fileSize,
				"maxPreviewMB": limits.MaxPreviewMB,
				"message": i18n.Sprintf20For(
					uiLang,
					"文件大小 (%d MB) 超过当前在线预览上限 (%d MB)，已禁止预览，请直接下载查看。",
					"檔案大小 (%d MB) 超過目前線上預覽上限 (%d MB)，已禁止預覽，請直接下載查看。",
					"File size (%d MB) exceeds the current inline preview limit (%d MB). Inline preview is disabled; please download to view.",
					"ファイルサイズ (%d MB) が現在のオンラインプレビュー上限 (%d MB) を超えているためプレビューできません。ダウンロードしてご確認ください。",
					"Dosya boyutu (%d MB) mevcut çevrimiçi önizleme sınırını (%d MB) aşıyor. Önizleme devre dışı bırakıldı; görüntülemek için lütfen indirin.",
					"Kích thước tệp (%d MB) vượt giới hạn xem trước trực tuyến (%d MB). Vui lòng tải xuống để xem.",
					"파일 크기(%d MB)가 현재 인라인 미리보기 한도(%d MB)를 초과합니다. 다운로드하여 확인해 주세요.",
					"O tamanho do arquivo (%d MB) excede o limite de pré-visualização inline (%d MB). Baixe o arquivo para visualizar.",
					"Размер файла (%d MB) превышает текущий лимит встроенного предпросмотра (%d MB). Предпросмотр отключён; скачайте файл для просмотра.",
					"El tamaño del archivo (%d MB) supera el límite actual de vista previa en línea (%d MB). La vista previa está desactivada; descárgalo para verlo.",
					"Die Dateigröße (%d MB) überschreitet das aktuelle Limit für die Inline-Vorschau (%d MB). Die Vorschau ist deaktiviert; bitte zum Ansehen herunterladen.",
					"La taille du fichier (%d Mo) dépasse la limite d'aperçu en ligne (%d Mo). L'aperçu est désactivé ; téléchargez le fichier pour le consulter.",
					"Ukuran file (%d MB) melebihi batas pratinjau langsung saat ini (%d MB). Pratinjau dinonaktifkan; silakan unduh untuk melihat.",
					"ขนาดไฟล์ (%d MB) เกินขีดจำกัดการดูตัวอย่างแบบออนไลน์ปัจจุบัน (%d MB) ปิดการดูตัวอย่างแล้ว กรุณาดาวน์โหลดเพื่อดู",
					"La dimensione del file (%d MB) supera il limite attuale di anteprima in linea (%d MB). L'anteprima è disattivata; scarica il file per visualizzarlo.",
					"Rozmiar pliku (%d MB) przekracza bieżący limit podglądu online (%d MB). Podgląd jest wyłączony; pobierz plik, aby go zobaczyć.",
					"يتجاوز حجم الملف (%d MB) الحد الحالي للمعاينة المضمنة (%d MB). تم تعطيل المعاينة المضمنة؛ يرجى التنزيل للعرض.",
					"Розмір файлу (%d MB) перевищує поточний ліміт попереднього перегляду (%d MB). Попередній перегляд вимкнено; завантажте файл, щоб переглянути його.",
					"גודל הקובץ (%d MB) חורג ממגבלת התצוגה המקדימה הנוכחית (%d MB). התצוגה המקדימה מושבתת; יש להוריד לצפייה.",
					"Saiz fail (%d MB) melebihi had pratonton dalam talian semasa (%d MB). Pratonton dinyahdayakan; sila muat turun untuk melihat.",
					sizeMB,
					limits.MaxPreviewMB,
				),
			})
			return true
		}
	}

	if limits.MaxDownloadMB > 0 {
		maxDlBytes := int64(limits.MaxDownloadMB) * 1024 * 1024
		if !isRelay {
			if fileSize > maxDlBytes {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.Header().Set("Cache-Control", "no-store")
				w.Header().Set("X-Mgy-Error", "download_limit_exceeded")
				w.WriteHeader(http.StatusRequestEntityTooLarge)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"error":         "download_limit_exceeded",
					"sizeBytes":     fileSize,
					"maxDownloadMB": limits.MaxDownloadMB,
					"message": i18n.Sprintf20For(
						uiLang,
						"文件大小 (%d MB) 超过当前设置的单文件下载上限 (%d MB)，可在桌面端设置中心调高或设为不限制。",
						"檔案大小 (%d MB) 超過目前設定的單檔下載上限 (%d MB)，可在桌面端設定中心調高或設為不限制。",
						"File size (%d MB) exceeds the configured single-file download limit (%d MB). You can raise it or set it to unlimited in Desktop Settings Center.",
						"ファイルサイズ (%d MB) が設定された単一ファイルダウンロード上限 (%d MB) を超えています。デスクトップ設定センターで上限を引き上げるか無制限に変更できます。",
						"Dosya boyutu (%d MB) yapılandırılan tek dosya indirme sınırını (%d MB) aşıyor. Masaüstü Ayar Merkezi'nden sınırı yükseltebilir veya sınırsız yapabilirsiniz.",
						"Kích thước tệp (%d MB) vượt giới hạn tải mỗi tệp (%d MB). Bạn có thể tăng lên hoặc chọn không giới hạn trong Trung tâm Cài đặt Desktop.",
						"파일 크기(%d MB)가 설정된 단일 파일 다운로드 한도(%d MB)를 초과해요. 데스크톱 설정 센터에서 한도를 높이거나 무제한으로 설정할 수 있어요.",
						"O tamanho do arquivo (%d MB) excede o limite de download configurado (%d MB). Você pode aumentá-lo ou definir como ilimitado na Central de Configurações do Desktop.",
						"Размер файла (%d MB) превышает настроенный лимит загрузки одного файла (%d MB). Его можно увеличить или снять ограничение в Центре настроек на компьютере.",
						"El tamaño del archivo (%d MB) supera el límite configurado de descarga por archivo (%d MB). Puedes aumentarlo o dejarlo sin límite en el Centro de configuración de escritorio.",
						"Die Dateigröße (%d MB) überschreitet das konfigurierte Download-Limit pro Datei (%d MB). Du kannst es im Desktop-Einstellungscenter erhöhen oder auf unbegrenzt setzen.",
						"La taille du fichier (%d Mo) dépasse la limite de téléchargement configurée (%d Mo). Vous pouvez l'augmenter ou la passer en illimité dans le Centre de paramètres Desktop.",
						"Ukuran file (%d MB) melebihi batas unduhan per file yang dikonfigurasi (%d MB). Anda dapat menaikkannya atau mengatur tanpa batas di Pusat Pengaturan Desktop.",
						"ขนาดไฟล์ (%d MB) เกินขีดจำกัดการดาวน์โหลดต่อไฟล์ที่ตั้งไว้ (%d MB) คุณสามารถเพิ่มขีดจำกัดหรือตั้งเป็นไม่จำกัดได้ในศูนย์การตั้งค่าเดสก์ท็อป",
						"La dimensione del file (%d MB) supera il limite di download configurato per singolo file (%d MB). Puoi aumentarlo o impostarlo su illimitato nel Centro impostazioni Desktop.",
						"Rozmiar pliku (%d MB) przekracza skonfigurowany limit pobierania jednego pliku (%d MB). Możesz go zwiększyć lub ustawić brak limitu w Centrum ustawień Desktop.",
						"يتجاوز حجم الملف (%d MB) حد تنزيل الملف الواحد المضبوط (%d MB). يمكنك رفعه أو جعله غير محدود من مركز إعدادات سطح المكتب.",
						"Розмір файлу (%d MB) перевищує налаштований ліміт завантаження одного файлу (%d MB). Ви можете збільшити його або зняти обмеження в Центрі налаштувань на комп'ютері.",
						"גודל הקובץ (%d MB) חורג ממגבלת ההורדה המוגדרת לקובץ בודד (%d MB). ניתן להעלות אותה או להגדיר ללא הגבלה במרכז ההגדרות במחשב.",
						"Saiz fail (%d MB) melebihi had muat turun fail tunggal yang dikonfigurasikan (%d MB). Anda boleh menaikkannya atau menetapkan tanpa had di Pusat Tetapan Desktop.",
						sizeMB,
						limits.MaxDownloadMB,
					),
				})
				return true
			}
		} else {
			if maxDlBytes < e2ee.MaxRelayResponseBytes && fileSize > maxDlBytes {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.Header().Set("Cache-Control", "no-store")
				w.Header().Set("X-Mgy-Error", "download_limit_exceeded")
				w.WriteHeader(http.StatusRequestEntityTooLarge)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"error":         "download_limit_exceeded",
					"sizeBytes":     fileSize,
					"maxDownloadMB": limits.MaxDownloadMB,
					"message": i18n.Sprintf20For(
						uiLang,
						"文件大小 (%d MB) 超过当前设置的单文件下载上限 (%d MB)，可在桌面端设置中心调高（中继最高 64 MB）。",
						"檔案大小 (%d MB) 超過目前設定的單檔下載上限 (%d MB)，可在桌面端設定中心調高（中繼最高 64 MB）。",
						"File size (%d MB) exceeds the configured single-file download limit (%d MB). You can raise it in Desktop Settings Center (up to 64 MB over relay).",
						"ファイルサイズ (%d MB) が設定された単一ファイルダウンロード上限 (%d MB) を超えています。デスクトップ設定センターで引き上げられます（リレー時は最大 64 MB）。",
						"Dosya boyutu (%d MB) yapılandırılan tek dosya indirme sınırını (%d MB) aşıyor. Masaüstü Ayar Merkezi'nden yükseltebilirsiniz (Relay üzerinden en fazla 64 MB).",
						"Kích thước tệp (%d MB) vượt giới hạn tải mỗi tệp (%d MB). Bạn có thể tăng lên trong Trung tâm Cài đặt Desktop (tối đa 64 MB qua relay).",
						"파일 크기(%d MB)가 설정된 단일 파일 다운로드 한도(%d MB)를 초과해요. 데스크톱 설정 센터에서 한도를 높일 수 있어요(릴레이 최대 64 MB).",
						"O tamanho do arquivo (%d MB) excede o limite de download configurado (%d MB). Você pode aumentá-lo na Central de Configurações do Desktop (até 64 MB via relay).",
						"Размер файла (%d MB) превышает настроенный лимит загрузки одного файла (%d MB). Его можно увеличить в Центре настроек на компьютере (до 64 MB через ретранслятор).",
						"El tamaño del archivo (%d MB) supera el límite configurado de descarga por archivo (%d MB). Puedes aumentarlo en el Centro de configuración de escritorio (hasta 64 MB por Relay).",
						"Die Dateigröße (%d MB) überschreitet das konfigurierte Download-Limit pro Datei (%d MB). Du kannst es im Desktop-Einstellungscenter erhöhen (bis zu 64 MB über Relay).",
						"La taille du fichier (%d Mo) dépasse la limite de téléchargement configurée (%d Mo). Vous pouvez l'augmenter dans le Centre de paramètres Desktop (jusqu'à 64 Mo via Relay).",
						"Ukuran file (%d MB) melebihi batas unduhan per file yang dikonfigurasi (%d MB). Anda dapat menaikkannya di Pusat Pengaturan Desktop (maks. 64 MB melalui Relay).",
						"ขนาดไฟล์ (%d MB) เกินขีดจำกัดการดาวน์โหลดต่อไฟล์ที่ตั้งไว้ (%d MB) คุณสามารถเพิ่มขีดจำกัดได้ในศูนย์การตั้งค่าเดสก์ท็อป (สูงสุด 64 MB ผ่าน Relay)",
						"La dimensione del file (%d MB) supera il limite di download configurato per singolo file (%d MB). Puoi aumentarlo nel Centro impostazioni Desktop (fino a 64 MB via Relay).",
						"Rozmiar pliku (%d MB) przekracza skonfigurowany limit pobierania jednego pliku (%d MB). Możesz go zwiększyć w Centrum ustawień Desktop (do 64 MB przez Relay).",
						"يتجاوز حجم الملف (%d MB) حد تنزيل الملف الواحد المضبوط (%d MB). يمكنك رفعه من مركز إعدادات سطح المكتب (حتى 64 MB عبر Relay).",
						"Розмір файлу (%d MB) перевищує налаштований ліміт завантаження одного файлу (%d MB). Ви можете збільшити його в Центрі налаштувань на комп'ютері (до 64 MB через Relay).",
						"גודל הקובץ (%d MB) חורג ממגבלת ההורדה המוגדרת לקובץ בודד (%d MB). ניתן להעלות אותה במרכז ההגדרות במחשב (עד 64 MB דרך Relay).",
						"Saiz fail (%d MB) melebihi had muat turun fail tunggal yang dikonfigurasikan (%d MB). Anda boleh menaikkannya di Pusat Tetapan Desktop (sehingga 64 MB melalui Relay).",
						sizeMB,
						limits.MaxDownloadMB,
					),
				})
				return true
			}
		}
	}

	if isRelay && exceedsRelayRawDownloadLimit(fileSize, r.Header.Get("Range"), e2ee.MaxRelayResponseBytes) {
		writeRelayResponseTooLarge(w, r, fileSize)
		return true
	}

	return false
}

// exceedsRelayRawDownloadLimit enforces the relay pool's absolute single-file ceiling (64 MiB).
// Any file larger than limit is rejected on relay transport regardless of HTTP Range headers so
// multi-chunk range requests cannot pull oversized files through VPS relay nodes.
func exceedsRelayRawDownloadLimit(fileSize int64, _ string, limit int64) bool {
	return limit > 0 && fileSize > limit
}

// buildFileRawETag derives a strong ETag from the canonical resolved path, modification time,
// file size, and optional preview tier so in-place overwrites and symlink/directory retargets
// always invalidate stale client caches.
func buildFileRawETag(resolvedPath string, fi os.FileInfo, previewMode imagePreviewMode) string {
	pathHash := sha256.Sum256([]byte(resolvedPath))
	if previewMode != imagePreviewNone {
		return fmt.Sprintf(`"%x-%x-%x-p-%s"`, pathHash[:8], fi.ModTime().UnixNano(), fi.Size(), previewMode)
	}
	return fmt.Sprintf(`"%x-%x-%x"`, pathHash[:8], fi.ModTime().UnixNano(), fi.Size())
}
