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

	effectiveCID, _ := effectiveFileCascadeID(rawURI, cascadeID)

	if p != nil && p.isCloudCascadeForFileRequest(ctx, effectiveCID) && !isLocalInboxAttachmentURI(rawURI) {
		res, err := p.getCloudFileContent(ctx, rawURI, effectiveCID)
		if err == nil {
			return res, nil
		}
		if !errors.Is(err, errCloudUpstreamOffline) &&
			!errors.Is(err, errCloudFileNotFound) &&
			!errors.Is(err, errCloudReadUnimplemented) {
			return nil, err
		}
		// Fall back to an existing safe local file when the cloud session doesn't have the target
		// (e.g. a local host file linked inside a cloud chat) or upstream is offline.
		if localPath, localErr := p.resolveFilePathForRequest(ctx, rawURI, effectiveCID); localErr == nil && isExistingReadableFile(localPath) {
			return readFileContentFromResolvedPath(localPath)
		}
		return nil, err
	}

	filePath, err := p.resolveFilePathForRequest(ctx, rawURI, effectiveCID)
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

	f, err := openRegularNoFollowWithValidator(filePath, IsSafeReadableFilePath)
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			return nil, errAccessRestricted
		}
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
		http.Error(w, i18n.CatFor(resolveRequestUILang(r), "api.err.uri_or_cascade_required"), http.StatusBadRequest)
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
		http.Error(w, i18n.CatFor(resolveRequestUILang(r), "api.err.method_not_allowed"), http.StatusMethodNotAllowed)
		return
	}

	startedAt := time.Now()
	q := r.URL.Query()
	uri := strings.TrimSpace(q.Get("uri"))
	cascadeID := strings.TrimSpace(q.Get("cascade_id"))
	fileLabel := diagnosticFileLabel(uri)
	relay := e2ee.IsRelayTransport(r.Context()) || e2ee.IsE2EEDecrypted(r.Context())

	if uri == "" && cascadeID == "" {
		http.Error(w, i18n.CatFor(resolveRequestUILang(r), "api.err.uri_or_cascade_required"), http.StatusBadRequest)
		return
	}

	rawTarget := uri
	if rawTarget == "" {
		rawTarget = "implementation_plan.md"
	}
	effectiveCID, _ := effectiveFileCascadeID(rawTarget, cascadeID)

	cloudStartedAt := time.Now()
	if p != nil && p.isCloudCascadeForFileRequest(r.Context(), effectiveCID) && !isLocalInboxAttachmentURI(uri) {
		if p.tryServeCloudFileRaw(w, r, rawTarget, effectiveCID, fileLabel, relay, startedAt) {
			return
		}
	}
	cloudElapsed := time.Since(cloudStartedAt)

	resolveStartedAt := time.Now()
	filePath, err := p.resolveFilePathForRequest(r.Context(), uri, effectiveCID)
	if err != nil {
		if errors.Is(err, errAccessRestricted) {
			slog.Info("[Files] denied raw download", "file", fileLabel, "relay", relay)
			w.Header().Set(HeaderMgyError, ErrCodeFileAccessRestricted)
			http.Error(w, i18n.CatFor(resolveRequestUILang(r), "api.err.file_restricted"), http.StatusForbidden)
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
		slog.Info("[Files] denied raw download", "file", fileLabel, "relay", relay)
		w.Header().Set(HeaderMgyError, ErrCodeFileAccessRestricted)
		http.Error(w, i18n.CatFor(resolveRequestUILang(r), "api.err.file_restricted"), http.StatusForbidden)
		return
	}
	resolveElapsed := time.Since(resolveStartedAt)

	openStartedAt := time.Now()
	f, err := openRegularNoFollowWithValidator(filePath, IsSafeReadableFilePath)
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			slog.Info("[Files] denied raw download", "file", fileLabel, "relay", relay)
			w.Header().Set(HeaderMgyError, ErrCodeFileAccessRestricted)
			http.Error(w, i18n.CatFor(resolveRequestUILang(r), "api.err.file_restricted"), http.StatusForbidden)
			return
		}
		slog.Warn("[Files] raw open failed", "file", fileLabel, "status", http.StatusNotFound, "relay", relay, "ms", time.Since(startedAt).Milliseconds())
		w.Header().Set(HeaderMgyError, ErrCodeFileNotFound)
		http.Error(w, i18n.CatFor(resolveRequestUILang(r), "api.err.file_not_found"), http.StatusNotFound)
		return
	}
	defer f.Close()
	if isKeyExtensionPath(filePath) && isPrivateKeyFileHeader(f) {
		slog.Info("[Files] denied raw download of private key header", "file", fileLabel, "relay", relay)
		w.Header().Set(HeaderMgyError, ErrCodeFileAccessRestricted)
		http.Error(w, i18n.CatFor(resolveRequestUILang(r), "api.err.file_restricted"), http.StatusForbidden)
		return
	}
	fi, err := f.Stat()
	if err != nil {
		w.Header().Set(HeaderMgyError, ErrCodeFileNotFound)
		http.Error(w, i18n.CatFor(resolveRequestUILang(r), "api.err.file_not_found"), http.StatusNotFound)
		return
	}
	if fi.IsDir() {
		http.Error(w, i18n.CatFor(resolveRequestUILang(r), "api.err.path_is_dir"), http.StatusBadRequest)
		return
	}
	if !fi.Mode().IsRegular() {
		http.Error(w, i18n.CatFor(resolveRequestUILang(r), "api.err.not_regular_file"), http.StatusBadRequest)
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
		"message":    i18n.CatFor(uiLang, "proxy.files_handlers.file_exceeds_the_64_mb_relay_limit_f"),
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
					"message":      i18n.CatKVFor(uiLang, "proxy.files_handlers.file_size_p1_mb_exceeds_the_current", "p1", sizeMB, "p2", limits.MaxPreviewMB),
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
				"message":      i18n.CatKVFor(uiLang, "proxy.files_handlers.file_size_p1_mb_exceeds_the_current", "p1", sizeMB, "p2", limits.MaxPreviewMB),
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
					"message":       i18n.CatKVFor(uiLang, "proxy.files_handlers.file_size_p1_mb_exceeds_the_configur", "p1", sizeMB, "p2", limits.MaxDownloadMB),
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
					"message":       i18n.CatKVFor(uiLang, "proxy.files_handlers.file_size_p1_mb_exceeds_the_configur_c3c9a9", "p1", sizeMB, "p2", limits.MaxDownloadMB),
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
