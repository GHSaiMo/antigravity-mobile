package proxy

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"antigravity-mobile/internal/e2ee"
	"antigravity-mobile/internal/i18n"
)

// File attachments: mobile clients upload a document to the gateway host, get back an
// attachment id, and later reference that id from SendUserCascadeMessage. The gateway rewrites
// the message text so the agent sees the absolute path of the uploaded file.
//
// Layout: <inbox>/<yyyy-MM>/<id16>-<sanitized name>, where id16 is the first 16 hex chars of the
// file's sha256. Because the id is part of the file name, lookups are stateless (a glob) and
// identical uploads deduplicate naturally.

const (
	defaultMaxUploadMB        = 50
	defaultMaxMediaUploadMB   = 200 // Antigravity 2.33.0 supports audio/video uploads up to 200 MB (direct connection)
	defaultRelayMaxUploadMB   = 64  // Relay pool (E2EE) hard ceiling per file to protect relay & mobile RAM
	defaultInboxQuotaMB       = 4096
	defaultInboxTTLDays       = 30
	defaultOrphanGraceTTL     = 24 * time.Hour
	attachmentMetaFilename    = ".attachment_meta.json"
	maxAttachmentsPerMsg      = 24
	maxAttachmentsTotal       = 100 * 1024 * 1024
	maxMediaAttachmentsTotal  = 400 * 1024 * 1024
	maxAttachmentNameLen      = 120
	attachmentIDLen           = 16
	maxNativeAttachmentBytes  = 20 * 1024 * 1024  // 20 MB (Antigravity 2.28 native attachment threshold)
	maxNativeMediaAttachBytes = 200 * 1024 * 1024 // 200 MB for supported audio/video media
)

var attachmentIDPattern = regexp.MustCompile(`^[0-9a-f]{16}$`)

// ErrAttachmentNotFoundInInbox indicates a client-referenced attachment ID is missing or expired in host Inbox.
var ErrAttachmentNotFoundInInbox = errors.New("attachment not found in inbox")

var errInboxQuotaExceeded = errors.New("attachment inbox quota exceeded")

const maxManagedQueueInlineMediaB64Bytes = 32 * 1024

func inlineMediaExtForMime(mimeType string, decoded []byte) string {
	canonical := canonicalImageMime(detectImageFormatFromHead(decoded))
	if canonical == "" {
		canonical = strings.ToLower(strings.TrimSpace(mimeType))
	}
	switch canonical {
	case "image/png":
		return ".png"
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	case "image/heic":
		return ".heic"
	case "image/heif":
		return ".heif"
	case "image/avif":
		return ".avif"
	case "image/bmp":
		return ".bmp"
	case "image/svg+xml":
		return ".svg"
	case "application/pdf":
		return ".pdf"
	default:
		return ".bin"
	}
}

// spillInlineMediaToInbox persists inline media[].inlineData payloads whose base64 length
// exceeds minB64Len (pass 0 to spill all inline media entries) into the host Attachment Inbox,
// removing those inline base64 blobs from payload["media"] and returning their deduplicated
// 16-hex attachment IDs. Non-inline URI media entries are preserved.
func spillInlineMediaToInbox(payload map[string]interface{}, minB64Len int) ([]string, error) {
	if payload == nil {
		return nil, nil
	}
	mediaList, ok := payload["media"].([]interface{})
	if !ok || len(mediaList) == 0 {
		return nil, nil
	}
	needsSpill := false
	for _, item := range mediaList {
		m, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		if b64, ok := m["inlineData"].(string); ok {
			trimmed := strings.TrimSpace(b64)
			if trimmed != "" && len(trimmed) > minB64Len {
				needsSpill = true
				break
			}
		}
	}
	if !needsSpill {
		return nil, nil
	}

	inbox, err := AttachmentInboxDir()
	if err != nil {
		return nil, err
	}
	tmpDir := filepath.Join(inbox, ".tmp")
	if err := os.MkdirAll(tmpDir, 0o700); err != nil {
		return nil, err
	}
	quota := int64(envInt("MGY_INBOX_QUOTA_MB", defaultInboxQuotaMB)) * 1024 * 1024

	keptMedia := make([]interface{}, 0, len(mediaList))
	var spilledIDs []string
	seenID := make(map[string]struct{})
	for _, item := range mediaList {
		m, ok := item.(map[string]interface{})
		if !ok {
			keptMedia = append(keptMedia, item)
			continue
		}
		b64, hasInline := m["inlineData"].(string)
		trimmed := strings.TrimSpace(b64)
		if !hasInline || trimmed == "" || len(trimmed) <= minB64Len {
			keptMedia = append(keptMedia, m)
			continue
		}
		decoded, decErr := decodeBase64MediaData(trimmed)
		if decErr != nil {
			return nil, decErr
		}
		if len(decoded) == 0 {
			continue
		}
		sum := sha256.Sum256(decoded)
		id := hex.EncodeToString(sum[:])[:attachmentIDLen]
		if att, exists := findAttachment(inbox, id); exists {
			now := time.Now()
			_ = os.Chtimes(att.Path, now, now)
		} else {
			size := int64(len(decoded))
			if !commitInboxBytes(inbox, size, quota) {
				return nil, errInboxQuotaExceeded
			}
			tmpFile, tmpErr := os.CreateTemp(tmpDir, "inline-*")
			if tmpErr != nil {
				commitInboxBytes(inbox, -size, 0)
				return nil, tmpErr
			}
			tmpPath := tmpFile.Name()
			_ = tmpFile.Chmod(0o600)
			if _, wErr := tmpFile.Write(decoded); wErr != nil {
				_ = tmpFile.Close()
				_ = os.Remove(tmpPath)
				commitInboxBytes(inbox, -size, 0)
				return nil, wErr
			}
			if cErr := tmpFile.Close(); cErr != nil {
				_ = os.Remove(tmpPath)
				commitInboxBytes(inbox, -size, 0)
				return nil, cErr
			}
			monthDir := filepath.Join(inbox, time.Now().Format("2006-01"))
			if mkErr := os.MkdirAll(monthDir, 0o700); mkErr != nil {
				_ = os.Remove(tmpPath)
				commitInboxBytes(inbox, -size, 0)
				return nil, mkErr
			}
			mimeType, _ := m["mimeType"].(string)
			finalPath := filepath.Join(monthDir, id+"-inline"+inlineMediaExtForMime(mimeType, decoded))
			if rnErr := os.Rename(tmpPath, finalPath); rnErr != nil {
				_ = os.Remove(tmpPath)
				commitInboxBytes(inbox, -size, 0)
				return nil, rnErr
			}
		}
		ClearAttachmentsOrphanedInInbox(inbox, []string{id})
		if _, dup := seenID[id]; !dup {
			seenID[id] = struct{}{}
			spilledIDs = append(spilledIDs, id)
		}
	}
	if len(keptMedia) > 0 {
		payload["media"] = keptMedia
	} else {
		delete(payload, "media")
	}
	return spilledIDs, nil
}

type attachmentNotFoundError struct {
	id  string
	msg string
}

func (e *attachmentNotFoundError) Error() string { return e.msg }
func (e *attachmentNotFoundError) Unwrap() error { return ErrAttachmentNotFoundInInbox }

// attachmentExts maps known file extensions (lower-case, without dot) to their human category.
var attachmentExts = buildAttachmentExts()

func buildAttachmentExts() map[string]string {
	m := map[string]string{}
	add := func(kind string, exts ...string) {
		for _, e := range exts {
			m[e] = kind
		}
	}
	add("document", "doc", "docx", "dot", "dotx", "rtf", "odt", "pages", "pdf", "md", "markdown", "txt", "log", "epub")
	add("spreadsheet", "xls", "xlsx", "xlsm", "csv", "tsv", "ods", "numbers")
	add("presentation", "ppt", "pptx", "pps", "ppsx", "odp", "key")
	add("audio", "mp3", "m4a", "wav", "aac", "flac", "ogg", "oga", "opus", "aif", "aiff", "wma", "amr", "caf")
	add("video", "mp4", "mov", "mkv", "webm", "avi", "flv", "wmv", "m4v", "3gp")
	add("design", "psd", "ai", "fig", "sketch", "xd", "blend")
	add("program", "exe", "dll", "dylib", "so", "bin", "apk", "deb", "rpm", "msi", "app", "dmg")
	add("archive", "zip", "tar", "gz", "tgz", "7z")
	add("code",
		"py", "js", "mjs", "cjs", "ts", "tsx", "jsx", "go", "rs", "java", "kt", "kts", "swift", "m", "mm",
		"c", "cc", "cpp", "cxx", "h", "hpp", "cs", "rb", "php", "lua", "dart", "scala", "r", "rmd", "rmarkdown", "pl",
		"sh", "bash", "zsh", "bat", "ps1", "sql", "vue", "svelte", "gradle", "proto",
		"json", "jsonl", "yaml", "yml", "toml", "ini", "cfg", "conf", "xml", "html", "htm", "css", "scss",
		"less", "ipynb", "dockerfile", "makefile")
	return m
}

// attachmentKind returns the category for a file name. With Antigravity 2.28, all file types are allowed.
func attachmentKind(name string) string {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
	if ext == "" {
		// Extension-less well-known names (Dockerfile, Makefile, README).
		ext = strings.ToLower(name)
	}
	if k, ok := attachmentExts[ext]; ok {
		return k
	}
	if ext != "" {
		return ext
	}
	return "file"
}

// looksLikeExecutable reports whether the head of a file carries a native-executable magic
// number (PE, ELF, Mach-O, dex). It is retained for classification/informational purposes.
func looksLikeExecutable(head []byte) bool {
	switch {
	case bytes.HasPrefix(head, []byte("MZ")),
		bytes.HasPrefix(head, []byte("\x7fELF")),
		bytes.HasPrefix(head, []byte("dex\n")),
		bytes.HasPrefix(head, []byte{0xfe, 0xed, 0xfa, 0xce}),
		bytes.HasPrefix(head, []byte{0xfe, 0xed, 0xfa, 0xcf}),
		bytes.HasPrefix(head, []byte{0xce, 0xfa, 0xed, 0xfe}),
		bytes.HasPrefix(head, []byte{0xcf, 0xfa, 0xed, 0xfe}),
		bytes.HasPrefix(head, []byte{0xca, 0xfe, 0xba, 0xbe}):
		return true
	}
	return false
}

// sanitizeAttachmentName turns a client supplied name into a safe single path component.
func sanitizeAttachmentName(raw string) string {
	name := raw
	name = strings.ReplaceAll(name, "\\", "/")
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == 0x7f || r == '‮' {
			return -1
		}
		switch r {
		case ':', '*', '?', '"', '<', '>', '|':
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(strings.Trim(strings.TrimSpace(name), "."))
	if name == "" {
		return "file"
	}
	if len(name) > maxAttachmentNameLen {
		ext := filepath.Ext(name)
		if len(ext) > 16 {
			ext = ""
		}
		stem := name[:maxAttachmentNameLen-len(ext)]
		for !utf8.ValidString(stem) && len(stem) > 0 {
			stem = stem[:len(stem)-1]
		}
		stem = strings.TrimRight(stem, ". ")
		if ext == "" {
			name = stem
		} else {
			name = stem + ext
		}
		name = strings.TrimSpace(strings.Trim(strings.TrimSpace(name), "."))
		if name == "" {
			return "file"
		}
	}
	return name
}

func envInt(key string, def int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return def
}

// AttachmentInboxDir returns the directory uploaded attachments are stored in.
// It deliberately lives outside ~/.multigravity so IsSafeFilePath still allows previews.
func AttachmentInboxDir() (string, error) {
	if d := strings.TrimSpace(os.Getenv("MGY_INBOX_DIR")); d != "" {
		return d, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Multigravity", "Inbox"), nil
}

// Attachment describes an uploaded file.
type Attachment struct {
	ID              string `json:"id"`
	Path            string `json:"path"`
	Name            string `json:"name"`
	Size            int64  `json:"size"`
	Mime            string `json:"mime"`
	SHA256          string `json:"sha256"`
	Kind            string `json:"kind"`
	EstimatedTokens int64  `json:"estimatedTokens,omitempty"`
	// Line is the exact "- <path> (ext, size)" line the gateway appends to the message text.
	// Clients use it to render the optimistic bubble identically to what the server stores.
	Line string `json:"line"`
}

func attachmentFromPath(path string) (Attachment, bool) {
	base := filepath.Base(path)
	if len(base) <= attachmentIDLen+1 || base[attachmentIDLen] != '-' {
		return Attachment{}, false
	}
	id := base[:attachmentIDLen]
	if !attachmentIDPattern.MatchString(id) {
		return Attachment{}, false
	}
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() {
		return Attachment{}, false
	}
	name := base[attachmentIDLen+1:]
	return Attachment{
		ID:   id,
		Path: path,
		Name: name,
		Size: st.Size(),
		Mime: mimeForName(name),
		Kind: attachmentKind(name),
	}, true
}

var extraMimeTypes = map[string]string{
	".pdf":       "application/pdf",
	".png":       "image/png",
	".jpg":       "image/jpeg",
	".jpeg":      "image/jpeg",
	".webp":      "image/webp",
	".gif":       "image/gif",
	".heic":      "image/heic",
	".heif":      "image/heif",
	".avif":      "image/avif",
	".bmp":       "image/bmp",
	".tif":       "image/tiff",
	".tiff":      "image/tiff",
	".amr":       "audio/amr",
	".aac":       "audio/aac",
	".aif":       "audio/aiff",
	".aiff":      "audio/aiff",
	".ogg":       "audio/ogg",
	".oga":       "audio/ogg",
	".opus":      "audio/opus",
	".flac":      "audio/flac",
	".caf":       "audio/x-caf",
	".wma":       "audio/x-ms-wma",
	".m4a":       "audio/mp4",
	".mp3":       "audio/mpeg",
	".wav":       "audio/wav",
	".weba":      "audio/webm",
	".mp4":       "video/mp4",
	".webm":      "video/webm",
	".mov":       "video/quicktime",
	".m4v":       "video/x-m4v",
	".mkv":       "video/x-matroska",
	".avi":       "video/x-msvideo",
	".flv":       "video/x-flv",
	".wmv":       "video/x-ms-wmv",
	".mpeg":      "video/mpeg",
	".mpg":       "video/mpeg",
	".3gp":       "video/3gpp",
	".r":         "text/plain; charset=utf-8",
	".rmd":       "text/markdown; charset=utf-8",
	".rmarkdown": "text/markdown; charset=utf-8",
}

func isLargeMediaKind(kind string) bool {
	return kind == "audio" || kind == "video"
}

func isRelayAttachmentRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	return e2ee.IsRelayTransport(r.Context()) || e2ee.IsE2EEDecrypted(r.Context())
}

// EffectiveMaxUploadMB returns the active single-file direct upload limit in MiB.
// Explicit MGY_MAX_UPLOAD_MB env overrides take precedence; otherwise the user-configured
// FileTransferPrefs.MaxUploadMB (default 200 MiB) applies across all file kinds.
func EffectiveMaxUploadMB() int {
	if strings.TrimSpace(os.Getenv("MGY_MAX_UPLOAD_MB")) != "" {
		return envInt("MGY_MAX_UPLOAD_MB", DefaultMaxUploadMB)
	}
	return normalizeMaxUploadMB(GetActiveFileTransferPrefs().MaxUploadMB)
}

// DirectAttachmentRouteMaxBytes returns the HTTP body ceiling for direct (non-relay)
// POST /api/v1/attachments uploads so large files up to the configured upload limit are
// streamed to disk instead of truncated by the global 64 MiB RPC middleware.
func DirectAttachmentRouteMaxBytes() int64 {
	effCap := int64(EffectiveMaxUploadMB()) * 1024 * 1024
	relayFloor := int64(defaultRelayMaxUploadMB) * 1024 * 1024
	if effCap > relayFloor {
		return effCap
	}
	return relayFloor
}

func maxUploadBytesForKind(_ string) int64 {
	return int64(EffectiveMaxUploadMB()) * 1024 * 1024
}

func maxUploadBytesForRequest(r *http.Request, kind string) (maxBytes int64, relayCapped bool) {
	directCap := maxUploadBytesForKind(kind)
	if !isRelayAttachmentRequest(r) {
		return directCap, false
	}
	relayCap := int64(defaultRelayMaxUploadMB) * 1024 * 1024
	if directCap > relayCap {
		return relayCap, true
	}
	return directCap, false
}

func tooLargeAttachmentMessage(limitBytes int64, relayCapped bool) string {
	limitMB := limitBytes / (1024 * 1024)
	if limitMB < 1 {
		limitMB = 1
	}
	if relayCapped {
		directMB := EffectiveMaxUploadMB()
		if directMB < int(limitMB) {
			directMB = int(limitMB)
		}
		return fmt.Sprintf("当前通过中继连接，单文件上限 %dMB（局域网直连最高支持 %dMB）", limitMB, directMB)
	}
	return fmt.Sprintf("文件超过 %dMB 上限", limitMB)
}

func baseAttachmentMimeType(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if semi := strings.IndexByte(s, ';'); semi >= 0 {
		s = strings.TrimSpace(s[:semi])
	}
	return s
}

// supportsNativeAttachment reports whether an uploaded Inbox attachment may be staged into
// upstream SendUserCascadeMessage media[]. Only upstream-natively-supported multimodal formats
// (raster images, PDF, supported audio/video) within size limits are eligible. Non-native files
// such as spreadsheets (.xlsx/.csv), office docs (.docx/.pptx), archives (.zip), plain text/code
// (.md/.txt), and unsupported containers (.svg/.mkv/.wma/.caf) are kept strictly as Inbox path
// references in the prompt text so they never trigger Gemini HTTP 400 INVALID_ARGUMENT lockouts.
func supportsNativeAttachment(a Attachment) bool {
	if a.Size < 0 {
		return false
	}
	mimeType := baseAttachmentMimeType(a.Mime)
	if mimeType == "" && strings.TrimSpace(a.Name) != "" {
		mimeType = baseAttachmentMimeType(mimeForName(a.Name))
	}
	if mimeType == "" && strings.TrimSpace(a.Name) == "" {
		switch strings.ToLower(strings.TrimSpace(a.Kind)) {
		case "audio", "video":
			return a.Size <= maxNativeMediaAttachBytes
		case "image":
			return a.Size <= maxNativeAttachmentBytes
		default:
			return false
		}
	}
	switch mimeType {
	// Raster images (exclude image/svg+xml which is XML text and rejected by vision models).
	case "image/png", "image/jpeg", "image/jpg", "image/webp", "image/gif",
		"image/heic", "image/heif", "image/avif", "image/bmp", "image/tiff":
		return a.Size <= maxNativeAttachmentBytes
	// Native PDF document support.
	case "application/pdf":
		return a.Size <= maxNativeAttachmentBytes
	// Native audio formats aligned with Antigravity 2.39 / Gemini AudioContent.
	case "audio/mpeg", "audio/mp3", "audio/mp4", "audio/m4a", "audio/x-m4a",
		"audio/wav", "audio/x-wav", "audio/wave",
		"audio/aac", "audio/x-aac",
		"audio/flac", "audio/x-flac",
		"audio/ogg", "audio/ogg_opus", "audio/opus",
		"audio/amr",
		"audio/aiff", "audio/x-aiff",
		"audio/webm", "audio/l16":
		return a.Size <= maxNativeMediaAttachBytes
	// Native video formats aligned with Antigravity 2.39 / Gemini VideoContent.
	case "video/mp4", "video/x-m4v",
		"video/quicktime", "video/mov",
		"video/webm",
		"video/mpeg", "video/mpg",
		"video/avi", "video/x-msvideo",
		"video/x-flv",
		"video/wmv", "video/x-ms-wmv",
		"video/3gpp",
		"video/ogg":
		return a.Size <= maxNativeMediaAttachBytes
	default:
		return false
	}
}

func mimeForName(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	if t, ok := extraMimeTypes[ext]; ok {
		return t
	}
	if t := mime.TypeByExtension(ext); t != "" {
		return t
	}
	return "application/octet-stream"
}

// findAttachment looks an attachment up by id.
func findAttachment(inbox, id string) (Attachment, bool) {
	if !attachmentIDPattern.MatchString(id) {
		return Attachment{}, false
	}
	resolvedInbox, inboxOK := evalSymlinksExistingPrefixChecked(inbox)
	if !inboxOK {
		return Attachment{}, false
	}
	matches, err := filepath.Glob(filepath.Join(inbox, "*", id+"-*"))
	if err != nil {
		return Attachment{}, false
	}
	for _, m := range matches {
		resolvedMatch, matchOK := evalSymlinksExistingPrefixChecked(m)
		if !matchOK || !isPathWithinHome(resolvedInbox, resolvedMatch) || isBlockedSensitiveResolvedPath(resolvedMatch) {
			continue
		}
		if a, ok := attachmentFromPath(m); ok {
			return a, true
		}
	}
	return Attachment{}, false
}

var (
	inboxQuotaMu      sync.Mutex
	trackedInboxDir   string
	trackedInboxBytes int64
	trackedInboxInit  bool
)

func inboxSizeScan(inbox string) int64 {
	var total int64
	_ = filepath.WalkDir(inbox, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if d.Name() == ".tmp" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(d.Name(), "upload-") && strings.HasSuffix(d.Name(), ".tmp") {
			return nil
		}
		if d.Name() == attachmentMetaFilename || d.Name() == attachmentMetaFilename+".tmp" {
			return nil
		}
		if info, err := d.Info(); err == nil {
			total += info.Size()
		}
		return nil
	})
	return total
}

func inboxSize(inbox string) int64 {
	clean := filepath.Clean(inbox)
	inboxQuotaMu.Lock()
	defer inboxQuotaMu.Unlock()
	if !trackedInboxInit || trackedInboxDir != clean {
		trackedInboxDir = clean
		trackedInboxBytes = inboxSizeScan(clean)
		trackedInboxInit = true
	}
	return trackedInboxBytes
}

func commitInboxBytes(inbox string, delta int64, quota int64) bool {
	clean := filepath.Clean(inbox)
	inboxQuotaMu.Lock()
	defer inboxQuotaMu.Unlock()
	if !trackedInboxInit || trackedInboxDir != clean {
		trackedInboxDir = clean
		trackedInboxBytes = inboxSizeScan(clean)
		trackedInboxInit = true
	}
	if quota > 0 && delta > 0 && (trackedInboxBytes >= quota || trackedInboxBytes+delta > quota) {
		return false
	}
	trackedInboxBytes += delta
	if trackedInboxBytes < 0 {
		trackedInboxBytes = 0
	}
	return true
}

func invalidateInboxSizeCache(inbox string) {
	clean := filepath.Clean(inbox)
	inboxQuotaMu.Lock()
	if trackedInboxDir == clean {
		trackedInboxInit = false
	}
	inboxQuotaMu.Unlock()
}

func writeAttachmentError(w http.ResponseWriter, status int, code, msg string) {
	if lang := responseWriterUILang(w); lang != "" {
		msg = LocalizeAPITextForLang(lang, msg)
	}
	w.Header().Set("Content-Type", "application/json")
	if strings.TrimSpace(code) != "" {
		w.Header().Set(HeaderMgyError, code)
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code, "message": msg})
}

// HandleAttachmentUpload implements POST /api/v1/attachments.
//
// The body is the raw file. Headers: X-File-Name (URL-encoded, required).
func (p *Proxy) HandleAttachmentUpload(w http.ResponseWriter, r *http.Request) {
	w = wrapLangResponseWriter(w, r)
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	startedAt := time.Now()
	relay := isRelayAttachmentRequest(r)
	rawName := r.Header.Get("X-File-Name")
	if unescaped, err := url.PathUnescape(rawName); err == nil {
		rawName = unescaped
	}
	name := sanitizeAttachmentName(rawName)
	kind := attachmentKind(name)

	maxBytes, relayCapped := maxUploadBytesForRequest(r, kind)
	if r.ContentLength > maxBytes {
		slog.Warn("[Attachments] upload rejected too_large", "name", name, "bytes", r.ContentLength, "limit", maxBytes, "relay", relay)
		writeAttachmentError(w, http.StatusRequestEntityTooLarge, "too_large",
			tooLargeAttachmentMessage(maxBytes, relayCapped))
		return
	}

	inbox, err := AttachmentInboxDir()
	if err != nil {
		slog.Warn("[Attachments] inbox unavailable", "err", err)
		writeAttachmentError(w, http.StatusInternalServerError, "inbox_unavailable", "电脑端收件箱不可用")
		return
	}
	tmpDir := filepath.Join(inbox, ".tmp")
	if err := os.MkdirAll(tmpDir, 0o700); err != nil {
		slog.Warn("[Attachments] failed creating tmp dir", "err", err)
		writeAttachmentError(w, http.StatusInternalServerError, "inbox_unavailable", "电脑端收件箱不可用")
		return
	}
	quota := int64(envInt("MGY_INBOX_QUOTA_MB", defaultInboxQuotaMB)) * 1024 * 1024
	if inboxSize(inbox) >= quota {
		writeAttachmentError(w, http.StatusInsufficientStorage, "quota_exceeded", "电脑端收件箱已满")
		return
	}

	tmp, err := os.CreateTemp(tmpDir, "upload-*")
	if err != nil {
		slog.Warn("[Attachments] failed creating upload temp file", "err", err)
		writeAttachmentError(w, http.StatusInternalServerError, "inbox_unavailable", "电脑端收件箱不可用")
		return
	}
	tmpPath := tmp.Name()
	committed := false
	defer func() {
		tmp.Close()
		if !committed {
			os.Remove(tmpPath)
		}
	}()
	_ = tmp.Chmod(0o600)

	hasher := sha256.New()
	body := http.MaxBytesReader(w, r.Body, maxBytes)
	head := &headCapture{limit: 16}
	n, err := io.Copy(io.MultiWriter(tmp, hasher, head), body)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			effectiveLimit := maxBytes
			if tooLarge.Limit > 0 && tooLarge.Limit < effectiveLimit {
				effectiveLimit = tooLarge.Limit
			}
			slog.Warn("[Attachments] upload truncated too_large", "name", name, "bytes", n, "limit", effectiveLimit, "relay", relay, "ms", time.Since(startedAt).Milliseconds())
			writeAttachmentError(w, http.StatusRequestEntityTooLarge, "too_large",
				tooLargeAttachmentMessage(effectiveLimit, relayCapped || relay))
			return
		}
		slog.Warn("[Attachments] upload stream interrupted", "name", name, "bytes", n, "relay", relay, "ms", time.Since(startedAt).Milliseconds(), "err", err)
		writeAttachmentError(w, http.StatusBadRequest, "read_failed", "上传中断")
		return
	}
	if n == 0 {
		writeAttachmentError(w, http.StatusBadRequest, "empty_file", "文件为空")
		return
	}
	if err := tmp.Close(); err != nil {
		slog.Warn("[Attachments] failed closing temp file", "err", err)
		writeAttachmentError(w, http.StatusInternalServerError, "write_failed", "附件保存失败")
		return
	}

	// Antigravity 2.36.0 parity: validate uploaded image integrity before committing to inbox
	// so corrupt or truncated images cannot enter a conversation and break subsequent turns.
	resolvedMime := mimeForName(name)
	if imgErr := validateUploadedImageFile(tmpPath, name, resolvedMime); imgErr != nil {
		slog.Warn("[Attachments] rejected invalid uploaded image", "name", name, "size", n, "err", imgErr)
		writeAttachmentError(w, http.StatusBadRequest, "invalid_image", imgErr.Error())
		return
	}
	if canonicalMime := canonicalImageMime(detectImageFormatFromHead(head.buf)); canonicalMime != "" {
		resolvedMime = canonicalMime
	}

	sum := hex.EncodeToString(hasher.Sum(nil))
	id := sum[:attachmentIDLen]

	att, exists := findAttachment(inbox, id)
	if !exists {
		if !commitInboxBytes(inbox, n, quota) {
			writeAttachmentError(w, http.StatusInsufficientStorage, "quota_exceeded", "电脑端收件箱已满")
			return
		}
		monthDir := filepath.Join(inbox, time.Now().Format("2006-01"))
		if err := os.MkdirAll(monthDir, 0o700); err != nil {
			commitInboxBytes(inbox, -n, 0)
			slog.Warn("[Attachments] failed creating month dir", "err", err)
			writeAttachmentError(w, http.StatusInternalServerError, "write_failed", "附件保存失败")
			return
		}
		finalPath := filepath.Join(monthDir, id+"-"+name)
		if err := os.Rename(tmpPath, finalPath); err != nil {
			commitInboxBytes(inbox, -n, 0)
			slog.Warn("[Attachments] failed committing upload", "err", err)
			writeAttachmentError(w, http.StatusInternalServerError, "write_failed", "附件保存失败")
			return
		}
		committed = true
		att = Attachment{ID: id, Path: finalPath, Name: name, Size: n, Mime: resolvedMime, Kind: kind}
	} else {
		// Touch so TTL cleanup keeps a re-uploaded file alive.
		now := time.Now()
		_ = os.Chtimes(att.Path, now, now)
		if canonicalMime := canonicalImageMime(detectImageFormatFromHead(head.buf)); canonicalMime != "" {
			att.Mime = canonicalMime
		}
	}
	att.SHA256 = sum
	att.Line = attachmentLine(att)
	att.EstimatedTokens = estimateAttachmentFileTokens(att.Path, att.Name, att.Mime, att.Kind, att.Size)
	ClearAttachmentsOrphanedInInbox(inbox, []string{id})

	elapsedMs := time.Since(startedAt).Milliseconds()
	if elapsedMs >= slowFileTransferThreshold.Milliseconds() {
		slog.Warn("[Attachments] stored slow", "id", id, "name", att.Name, "size", att.Size, "relay", relay, "ms", elapsedMs, "dedup", exists)
	} else {
		slog.Info("[Attachments] stored", "id", id, "name", att.Name, "size", att.Size, "est_tokens", att.EstimatedTokens, "ms", elapsedMs, "dedup", exists)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(att)
}

type headCapture struct {
	buf   []byte
	limit int
}

func (h *headCapture) Write(b []byte) (int, error) {
	if room := h.limit - len(h.buf); room > 0 {
		if len(b) < room {
			room = len(b)
		}
		h.buf = append(h.buf, b[:room]...)
	}
	return len(b), nil
}

// resolveAttachmentRefs looks up client supplied attachment ids and enforces per-message limits.
func resolveAttachmentRefs(ids []string) ([]Attachment, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	if len(ids) > maxAttachmentsPerMsg {
		return nil, fmt.Errorf("一条消息最多附带 %d 个文件", maxAttachmentsPerMsg)
	}
	inbox, err := AttachmentInboxDir()
	if err != nil {
		return nil, err
	}
	var out []Attachment
	var total int64
	hasMedia := false
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		a, ok := findAttachment(inbox, id)
		if !ok {
			return nil, &attachmentNotFoundError{id: id, msg: fmt.Sprintf("附件不存在或已过期: %s", id)}
		}
		total += a.Size
		if isLargeMediaKind(a.Kind) {
			hasMedia = true
		}
		out = append(out, a)
	}
	singleLimit := int64(EffectiveMaxUploadMB()) * 1024 * 1024
	totalLimit := singleLimit * 2
	if totalLimit < maxAttachmentsTotal {
		totalLimit = maxAttachmentsTotal
	}
	if hasMedia && totalLimit < maxMediaAttachmentsTotal {
		totalLimit = maxMediaAttachmentsTotal
	}
	if total > totalLimit {
		return nil, fmt.Errorf("附件总大小超过 %dMB", totalLimit/1024/1024)
	}
	sentIDs := make([]string, 0, len(out))
	for _, a := range out {
		sentIDs = append(sentIDs, a.ID)
	}
	MarkAttachmentsSentInInbox(inbox, sentIDs)
	return out, nil
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

// attachmentHeader is the canonical Simplified Chinese first line of the block appended to a
// message. Clients recognise any localized header (or this canonical Chinese header for legacy
// messages) followed by "- <inbox path> (...)" lines to render file/audio cards.
const attachmentHeader = "📎 附件（已上传到本机，可直接读取）："

// allAttachmentHeaders lists all 20 localized attachment block headers so parsers across the
// gateway recognize both legacy Chinese blocks and localized blocks emitted for any UI language.
var allAttachmentHeaders = []string{
	attachmentHeader,
	"📎 附件（已上傳至本機，可直接讀取）：",
	"📎 Attachments (uploaded locally, ready to read):",
	"📎 添付ファイル（ローカルにアップロード済み・読み取り可能）：",
	"📎 Ekler (yerel olarak yüklendi, okunmaya hazır):",
	"📎 Tệp đính kèm (đã tải lên máy cục bộ, sẵn sàng đọc):",
	"📎 첨부 파일 (로컬에 업로드됨, 바로 읽기 가능):",
	"📎 Anexos (enviados localmente, prontos para leitura):",
	"📎 Вложения (загружены локально, готовы к чтению):",
	"📎 Adjuntos (subidos localmente, listos para leer):",
	"📎 Anhänge (lokal hochgeladen, bereit zum Lesen):",
	"📎 Pièces jointes (importées localement, prêtes à lire) :",
	"📎 Lampiran (diunggah secara lokal, siap dibaca):",
	"📎 ไฟล์แนบ (อัปโหลดไว้ในเครื่องแล้ว พร้อมอ่าน):",
	"📎 Allegati (caricati localmente, pronti per la lettura):",
	"📎 Załączniki (przesłane lokalnie, gotowe do odczytu):",
	"📎 المرفقات (تم رفعها محلياً وجاهزة للقراءة):",
	"📎 Вкладення (завантажено локально, готові до читання):",
	"📎 קבצים מצורפים (הועלו מקומית ומוכנים לקריאה):",
	"📎 Lampiran (dimuat naik secara tempatan, sedia dibaca):",
}

// structuralAttachmentHeaderRegex matches a future/custom localized "📎 ...:" header line
// immediately followed by at least one formatted "- <path> (<ext>, <size>)" attachment line.
var structuralAttachmentHeaderRegex = regexp.MustCompile(`(?m)^(📎 [^\r\n]{2,120}[:：])\r?\n-\s+.+?\s+\([^,()]*,\s*[^()]+\)\s*$`)

// attachmentHeaderForLang returns the localized attachment block header for lang.
// When lang is empty, it preserves the canonical Simplified Chinese header for legacy callers/tests.
func attachmentHeaderForLang(lang string) string {
	if strings.TrimSpace(lang) == "" {
		return attachmentHeader
	}
	return i18n.CatFor(i18n.ResolveLang(lang), "proxy.attachments.attachments_uploaded_locally_ready_t")
}

// findLastAttachmentHeader locates the byte range [start, end) of the rightmost attachment block
// header in text, supporting all 20 localized headers plus any structural "📎 ...:" header line
// followed by a formatted attachment entry. Returns (-1, -1) if not found.
func findLastAttachmentHeader(text string) (int, int) {
	bestStart, bestEnd := -1, -1
	for _, h := range allAttachmentHeaders {
		if idx := strings.LastIndex(text, h); idx > bestStart || (idx == bestStart && idx >= 0 && idx+len(h) > bestEnd) {
			bestStart = idx
			bestEnd = idx + len(h)
		}
	}
	if locs := structuralAttachmentHeaderRegex.FindAllStringSubmatchIndex(text, -1); len(locs) > 0 {
		last := locs[len(locs)-1]
		if len(last) >= 4 && last[2] > bestStart {
			bestStart = last[2]
			bestEnd = last[3]
		}
	}
	return bestStart, bestEnd
}

// findFirstAttachmentHeader locates the byte range [start, end) of the leftmost attachment block
// header in text. Returns (-1, -1) if not found.
func findFirstAttachmentHeader(text string) (int, int) {
	bestStart, bestEnd := -1, -1
	for _, h := range allAttachmentHeaders {
		if idx := strings.Index(text, h); idx >= 0 && (bestStart < 0 || idx < bestStart) {
			bestStart = idx
			bestEnd = idx + len(h)
		}
	}
	if loc := structuralAttachmentHeaderRegex.FindStringSubmatchIndex(text); len(loc) >= 4 {
		if bestStart < 0 || loc[2] < bestStart {
			bestStart = loc[2]
			bestEnd = loc[3]
		}
	}
	return bestStart, bestEnd
}

func hasAttachmentHeader(text string) bool {
	s, _ := findFirstAttachmentHeader(text)
	return s >= 0
}

// formatAttachmentBlock renders the text block appended to the user's message.
func formatAttachmentBlock(atts []Attachment) string {
	return formatAttachmentBlockForLang(atts, "")
}

// formatAttachmentBlockForLang renders the attachment block using the header localized for lang.
func formatAttachmentBlockForLang(atts []Attachment, lang string) string {
	var b strings.Builder
	b.WriteString(attachmentHeaderForLang(lang))
	for _, a := range atts {
		b.WriteString("\n")
		b.WriteString(attachmentLine(a))
	}
	return b.String()
}

func attachmentLine(a Attachment) string {
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(a.Name)), ".")
	if ext == "" {
		ext = a.Kind
	}
	return fmt.Sprintf("- %s (%s, %s)", a.Path, ext, humanSize(a.Size))
}

// FindAttachmentByID looks up an uploaded attachment in the local inbox by its 16-char ID.
func FindAttachmentByID(id string) (Attachment, bool) {
	inbox, err := AttachmentInboxDir()
	if err != nil || inbox == "" {
		return Attachment{}, false
	}
	return findAttachment(inbox, id)
}

// ExtractAttachmentIDsFromText returns canonical 16-char attachment IDs embedded in an attachment block.
func ExtractAttachmentIDsFromText(text string) []string {
	return extractAttachmentIDsFromText(text)
}

// stageNativeMediaForUpstream creates a per-send staged link/copy under <inbox>/.tmp/media-<rand>/<base>
// so Antigravity Language Server can move media[].uri into brain/<cascadeID>/.user_uploaded/<base>
// without removing the canonical file at <inbox>/<yyyy-MM>/<id16>-<name> referenced in the prompt text.
// For high-resolution or high-fps videos (e.g. 60fps iPhone screen recordings), it produces a compact
// 720p/24fps MP4 copy in the staging directory while preserving the original file in Inbox untouched.
func stageNativeMediaForUpstream(inbox string, a Attachment) (string, string) {
	mimeType := a.Mime
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	if inbox == "" || a.Path == "" {
		return a.Path, mimeType
	}
	var rnd [6]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return a.Path, mimeType
	}
	stageDir := filepath.Join(inbox, ".tmp", "media-"+hex.EncodeToString(rnd[:]))
	if err := os.MkdirAll(stageDir, 0o700); err != nil {
		return a.Path, mimeType
	}
	if optPath, optMime, ok := optimizeStagedVideoForUpstream(stageDir, a); ok {
		if optMime != "" {
			mimeType = optMime
		}
		return optPath, mimeType
	}
	stagedPath := filepath.Join(stageDir, filepath.Base(a.Path))
	// Prefer O(1) zero-copy hard link on Unix; fall back to file copy on Windows or cross-device errors.
	if runtime.GOOS != "windows" {
		if err := os.Link(a.Path, stagedPath); err == nil {
			return stagedPath, mimeType
		}
	}
	if err := copyAttachmentFile(a.Path, stagedPath); err == nil {
		return stagedPath, mimeType
	}
	_ = os.RemoveAll(stageDir)
	return a.Path, mimeType
}

func copyAttachmentFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		_ = os.Remove(dst)
		return err
	}
	return out.Close()
}

var attachmentLinePathRegex = regexp.MustCompile(`(?m)^-\s+(.+?)\s+\([^,()]*,\s*[^()]+\)\s*$`)

// extractAttachmentIDsFromText finds canonical <id16>-<name> attachment IDs already formatted
// inside an attachmentHeader block (e.g., when a queued message is resent via "Send Now").
func extractAttachmentIDsFromText(text string) []string {
	_, end := findLastAttachmentHeader(text)
	if end < 0 {
		return nil
	}
	tail := text[end:]
	matches := attachmentLinePathRegex.FindAllStringSubmatch(tail, maxAttachmentsPerMsg)
	if len(matches) == 0 {
		return nil
	}
	seen := map[string]bool{}
	var ids []string
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		base := filepath.Base(strings.TrimSpace(m[1]))
		if len(base) <= attachmentIDLen+1 || base[attachmentIDLen] != '-' {
			continue
		}
		id := base[:attachmentIDLen]
		if !attachmentIDPattern.MatchString(id) || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return ids
}

func appendStagedNativeMedia(rawMap map[string]interface{}, inbox string, atts []Attachment) bool {
	var smallAtts []Attachment
	for _, a := range atts {
		if supportsNativeAttachment(a) {
			smallAtts = append(smallAtts, a)
		}
	}
	if len(smallAtts) == 0 {
		return false
	}

	var mediaList []interface{}
	existingBases := map[string]bool{}
	if existing, ok := rawMap["media"].([]interface{}); ok {
		mediaList = existing
		for _, item := range existing {
			if m, ok := item.(map[string]interface{}); ok {
				if u, ok := m["uri"].(string); ok && u != "" {
					existingBases[filepath.Base(uriToFilePath(u))] = true
				}
			}
		}
	}

	added := false
	for _, a := range smallAtts {
		base := filepath.Base(a.Path)
		if existingBases[base] {
			continue
		}
		mediaPath, mimeType := stageNativeMediaForUpstream(inbox, a)
		mediaList = append(mediaList, map[string]interface{}{
			"uri":      filePathToURI(mediaPath),
			"mimeType": mimeType,
		})
		existingBases[base] = true
		existingBases[filepath.Base(mediaPath)] = true
		added = true
	}
	if added {
		rawMap["media"] = mediaList
	}
	return added
}

// canonicalMediaURIForDedup normalizes per-send staged attachment URIs
// (file:///<inbox>/.tmp/media-<rand>/<id16>-<name>) to a stable content-addressed key
// so short-window hash deduplication still matches retries of attachment/video messages.
func canonicalMediaURIForDedup(uri string) string {
	if len(uri) < len("file://") || !strings.EqualFold(uri[:len("file://")], "file://") {
		return uri
	}
	rawPath := filepath.Clean(uriToFilePath(uri))
	stageDir := filepath.Dir(rawPath)
	if strings.HasPrefix(filepath.Base(stageDir), "media-") && filepath.Base(filepath.Dir(stageDir)) == ".tmp" {
		return "staged:" + filepath.Base(rawPath)
	}
	return uri
}

// cleanupStagedMediaPaths removes per-send <inbox>/.tmp/media-<rand> staging directories
// created by appendStagedNativeMedia when a request aborts or is deduplicated before reaching
// upstream language_server. Canonical files in <inbox>/<yyyy-MM>/ are never touched.
func cleanupStagedMediaPaths(rawMap map[string]interface{}) {
	if rawMap == nil {
		return
	}
	mediaList, ok := rawMap["media"].([]interface{})
	if !ok || len(mediaList) == 0 {
		return
	}
	inbox, err := AttachmentInboxDir()
	if err != nil || inbox == "" {
		return
	}
	tmpRoot := filepath.Clean(filepath.Join(inbox, ".tmp"))
	for _, item := range mediaList {
		m, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		uri, ok := m["uri"].(string)
		if !ok || len(uri) < len("file://") || !strings.EqualFold(uri[:len("file://")], "file://") {
			continue
		}
		stagedPath := filepath.Clean(uriToFilePath(uri))
		stageDir := filepath.Dir(stagedPath)
		parentDir := filepath.Dir(stageDir)
		sameRoot := parentDir == tmpRoot
		if runtime.GOOS == "windows" {
			sameRoot = strings.EqualFold(parentDir, tmpRoot)
		}
		if sameRoot && strings.HasPrefix(filepath.Base(stageDir), "media-") {
			_ = os.RemoveAll(stageDir)
		}
	}
}

const (
	maxHydratedMediaItems = maxAttachmentsPerMsg
	maxHydratedImageBytes = 20 * 1024 * 1024 // 20 MiB per inline image
)

// hydrateMediaAttachmentIDs resolves already-uploaded draft images referenced by attachmentId
// (either in top-level "mediaAttachmentIds" or inside "media[]" objects) from local Inbox disk
// directly into media[].inlineData so mobile clients never re-upload megabytes of base64 on Send.
// Enforces item-count, file-size, and genuine image-MIME bounds before reading into memory.
func hydrateMediaAttachmentIDs(rawMap map[string]interface{}, inbox string, markSent bool) (bool, []string, error) {
	changed := false
	var hydratedIDs []string
	var existingMedia []interface{}
	if existing, ok := rawMap["media"].([]interface{}); ok {
		existingMedia = existing
	}

	readImageToMediaObj := func(id string) (map[string]interface{}, error) {
		if len(hydratedIDs) >= maxHydratedMediaItems {
			return nil, fmt.Errorf("too many media attachments (max %d)", maxHydratedMediaItems)
		}
		cleanID := strings.ToLower(strings.TrimSpace(id))
		if !attachmentIDPattern.MatchString(cleanID) {
			return nil, fmt.Errorf("invalid media attachment id: %q", id)
		}
		if inbox == "" {
			return nil, fmt.Errorf("attachment inbox unavailable for media id %s", cleanID)
		}
		att, ok := findAttachment(inbox, cleanID)
		if !ok {
			return nil, &attachmentNotFoundError{id: cleanID, msg: fmt.Sprintf("media attachment %s not found in inbox", cleanID)}
		}
		info, statErr := os.Stat(att.Path)
		if statErr != nil {
			return nil, fmt.Errorf("failed stating media attachment %s: %w", cleanID, statErr)
		}
		if info.Size() <= 0 {
			return nil, fmt.Errorf("media attachment %s is empty", cleanID)
		}
		if info.Size() > maxHydratedImageBytes {
			return nil, fmt.Errorf("media attachment %s exceeds inline image limit (%d bytes > %d)", cleanID, info.Size(), maxHydratedImageBytes)
		}
		// Reject explicitly non-image MIME types (e.g. videos/PDFs) before reading the entire file.
		attMime := strings.ToLower(strings.TrimSpace(att.Mime))
		if attMime != "" && attMime != "application/octet-stream" && !strings.HasPrefix(attMime, "image/") {
			return nil, fmt.Errorf("media attachment %s is not an image (mime=%s)", cleanID, att.Mime)
		}
		resolvedInbox, inboxOK := evalSymlinksExistingPrefixChecked(inbox)
		rawBytes, err := readRegularFileLimitedNoFollowWithValidator(att.Path, maxHydratedImageBytes, func(p string) bool {
			if !inboxOK {
				return false
			}
			rp, rpOK := evalSymlinksExistingPrefixChecked(p)
			return rpOK && isPathWithinHome(resolvedInbox, rp)
		})
		if err != nil {
			return nil, fmt.Errorf("failed reading media attachment %s: %w", cleanID, err)
		}
		if len(rawBytes) == 0 {
			return nil, fmt.Errorf("media attachment %s is empty", cleanID)
		}
		detectedFmt := detectImageFormatFromHead(rawBytes)
		mimeType := canonicalImageMime(detectedFmt)
		if mimeType == "" {
			sniffed := strings.ToLower(strings.TrimSpace(http.DetectContentType(rawBytes)))
			if strings.HasPrefix(sniffed, "image/") {
				mimeType = sniffed
			}
		}
		if mimeType == "" {
			cand := strings.TrimSpace(att.Mime)
			if detectedFmt == imgFmtISOBMFF && strings.HasPrefix(strings.ToLower(cand), "image/") {
				mimeType = cand
			} else if detectedFmt == imgFmtISOBMFF {
				mimeType = "image/heic"
			} else {
				return nil, fmt.Errorf("media attachment %s content is not a supported image (%s)", cleanID, strings.ToLower(strings.TrimSpace(http.DetectContentType(rawBytes))))
			}
		}
		hydratedIDs = append(hydratedIDs, cleanID)
		return map[string]interface{}{
			"inlineData": base64.StdEncoding.EncodeToString(rawBytes),
			"mimeType":   mimeType,
		}, nil
	}

	// 1. Expand inline media[] entries that specify attachmentId without inlineData.
	for i, item := range existingMedia {
		m, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		attID, _ := m["attachmentId"].(string)
		if strings.TrimSpace(attID) == "" {
			continue
		}
		inline, _ := m["inlineData"].(string)
		if strings.TrimSpace(inline) != "" {
			delete(m, "attachmentId")
			changed = true
			continue
		}
		hydrated, err := readImageToMediaObj(attID)
		if err != nil {
			return true, hydratedIDs, err
		}
		existingMedia[i] = hydrated
		changed = true
	}

	// 2. Consume top-level "mediaAttachmentIds": ["<id16>", ...]
	if rawIDs, present := rawMap["mediaAttachmentIds"]; present {
		delete(rawMap, "mediaAttachmentIds")
		changed = true
		if list, ok := rawIDs.([]interface{}); ok {
			if len(list) > maxHydratedMediaItems {
				return true, hydratedIDs, fmt.Errorf("too many mediaAttachmentIds (%d > %d)", len(list), maxHydratedMediaItems)
			}
			for _, it := range list {
				var id string
				switch v := it.(type) {
				case string:
					id = v
				case map[string]interface{}:
					id, _ = v["id"].(string)
					if id == "" {
						id, _ = v["attachmentId"].(string)
					}
				}
				if strings.TrimSpace(id) == "" {
					continue
				}
				hydrated, err := readImageToMediaObj(id)
				if err != nil {
					return true, hydratedIDs, err
				}
				existingMedia = append(existingMedia, hydrated)
			}
		}
	}

	if changed {
		if len(existingMedia) > 0 {
			rawMap["media"] = existingMedia
		}
		if markSent && len(hydratedIDs) > 0 && inbox != "" {
			MarkAttachmentsSentInInbox(inbox, hydratedIDs)
		}
	}
	return changed, hydratedIDs, nil
}

// applyAttachmentsToMessage consumes the "attachments" and "mediaAttachmentIds" fields of a
// SendUserCascadeMessage body and appends the attachment block to both "text" and "items[0].text".
// It returns whether the body was changed. Both fields are always removed before upstream forwarding.
func applyAttachmentsToMessage(rawMap map[string]interface{}) (bool, error) {
	changed, _, err := applyAttachmentsToMessageDetailed(rawMap, true)
	return changed, err
}

func applyAttachmentsToMessageDetailed(rawMap map[string]interface{}, markMediaSentImmediately bool) (bool, []string, error) {
	return applyAttachmentsToMessageDetailedForLang(rawMap, markMediaSentImmediately, "")
}

func applyAttachmentsToMessageDetailedForLang(rawMap map[string]interface{}, markMediaSentImmediately bool, uiLang string) (bool, []string, error) {
	inbox, _ := AttachmentInboxDir()

	mediaHydrated, hydratedMediaIDs, mediaErr := hydrateMediaAttachmentIDs(rawMap, inbox, markMediaSentImmediately)
	if mediaErr != nil {
		return true, hydratedMediaIDs, mediaErr
	}

	raw, present := rawMap["attachments"]
	if !present {
		// Fallback for "Send Now" / resent queued messages whose text already embeds the attachment
		// block without the original attachments[] id list: re-attach staged native media when still in Inbox.
		if inbox == "" {
			return mediaHydrated, hydratedMediaIDs, nil
		}
		var candidateTexts []string
		if t, ok := rawMap["text"].(string); ok && hasAttachmentHeader(t) {
			candidateTexts = append(candidateTexts, t)
		}
		if items, ok := rawMap["items"].([]interface{}); ok {
			for _, it := range items {
				if m, ok := it.(map[string]interface{}); ok {
					if t, ok := m["text"].(string); ok && hasAttachmentHeader(t) {
						candidateTexts = append(candidateTexts, t)
					}
				}
			}
		}
		seenIDs := map[string]bool{}
		var resolved []Attachment
		for _, txt := range candidateTexts {
			for _, id := range extractAttachmentIDsFromText(txt) {
				if seenIDs[id] {
					continue
				}
				seenIDs[id] = true
				if a, ok := findAttachment(inbox, id); ok {
					resolved = append(resolved, a)
				}
			}
		}
		if len(resolved) == 0 {
			return mediaHydrated, hydratedMediaIDs, nil
		}
		sentIDs := make([]string, 0, len(resolved))
		for _, a := range resolved {
			sentIDs = append(sentIDs, a.ID)
		}
		MarkAttachmentsSentInInbox(inbox, sentIDs)
		return appendStagedNativeMedia(rawMap, inbox, resolved) || mediaHydrated, hydratedMediaIDs, nil
	}
	delete(rawMap, "attachments")

	list, _ := raw.([]interface{})
	var ids []string
	for _, it := range list {
		switch v := it.(type) {
		case map[string]interface{}:
			if id, ok := v["id"].(string); ok {
				ids = append(ids, id)
			}
		case string:
			ids = append(ids, v)
		}
	}
	atts, err := resolveAttachmentRefs(ids)
	if err != nil {
		return true, hydratedMediaIDs, err
	}
	if len(atts) == 0 {
		return true, hydratedMediaIDs, nil
	}

	appendStagedNativeMedia(rawMap, inbox, atts)

	block := formatAttachmentBlockForLang(atts, uiLang)
	appendBlock := func(s string) string {
		if strings.TrimSpace(s) == "" {
			return block
		}
		return strings.TrimRight(s, "\n") + "\n\n" + block
	}

	handled := false
	if items, ok := rawMap["items"].([]interface{}); ok && len(items) > 0 {
		// 文本块优先并入最后一个包含正文的非 scope 文本条目；
		// 避免把附件塞进多个斜杠命令之间用作分隔的纯空白条目 {"text": " "}。
		targetIdx := -1
		for i := len(items) - 1; i >= 0; i-- {
			m, ok := items[i].(map[string]interface{})
			if !ok {
				continue
			}
			if _, isScopeItem := m["item"]; isScopeItem {
				continue
			}
			t, hasText := m["text"].(string)
			if !hasText && m["text"] != nil {
				continue
			}
			if strings.TrimSpace(t) != "" {
				targetIdx = i
				break
			}
			// 末尾本身的空文本条目（不在其他 scope 条目之前）也可安全复用
			if i == len(items)-1 && targetIdx == -1 {
				targetIdx = i
			}
		}
		if targetIdx >= 0 {
			m := items[targetIdx].(map[string]interface{})
			t, _ := m["text"].(string)
			m["text"] = appendBlock(t)
			handled = true
		} else {
			// 只有 scope 条目（或仅含斜杠命令之间的空格分隔项）：在末尾追加文本条目承载附件块，
			// 并前置空格防止与紧邻的 "/cmd" 粘连破坏斜杠命令胶囊解析。
			prefix := ""
			if lastMap, ok := items[len(items)-1].(map[string]interface{}); ok {
				if _, isScopeItem := lastMap["item"]; isScopeItem {
					prefix = " "
				}
			}
			rawMap["items"] = append(items, map[string]interface{}{"text": prefix + block})
			handled = true
		}
	}
	if t, ok := rawMap["text"].(string); ok {
		rawMap["text"] = appendBlock(t)
		handled = true
	}
	if !handled {
		rawMap["items"] = []interface{}{map[string]interface{}{"text": block}}
	}
	return true, hydratedMediaIDs, nil
}

// attachmentLifecycleMeta tracks whether an inbox attachment was ever sent (30-day TTL)
// or orphaned from a draft without being sent (24-hour grace retention).
type attachmentLifecycleMeta struct {
	Sent       bool  `json:"sent,omitempty"`
	SentAt     int64 `json:"sentAt,omitempty"`
	OrphanedAt int64 `json:"orphanedAt,omitempty"`
}

type attachmentMetaDiskSnapshot struct {
	Version int                                 `json:"version"`
	Items   map[string]*attachmentLifecycleMeta `json:"items"`
}

var (
	attachmentMetaMu    sync.Mutex
	attachmentMetaCache = make(map[string]map[string]*attachmentLifecycleMeta)
)

func loadAttachmentMetaLocked(inbox string) map[string]*attachmentLifecycleMeta {
	clean := filepath.Clean(inbox)
	if items, ok := attachmentMetaCache[clean]; ok {
		return items
	}
	items := make(map[string]*attachmentLifecycleMeta)
	path := filepath.Join(clean, attachmentMetaFilename)
	if raw, err := os.ReadFile(path); err == nil {
		var snap attachmentMetaDiskSnapshot
		if json.Unmarshal(raw, &snap) == nil && snap.Items != nil {
			for k, v := range snap.Items {
				id := strings.ToLower(strings.TrimSpace(k))
				if v != nil && attachmentIDPattern.MatchString(id) {
					items[id] = v
				}
			}
		}
	}
	attachmentMetaCache[clean] = items
	return items
}

func saveAttachmentMetaLocked(inbox string, items map[string]*attachmentLifecycleMeta) {
	clean := filepath.Clean(inbox)
	if err := os.MkdirAll(clean, 0o700); err != nil {
		return
	}
	snap := attachmentMetaDiskSnapshot{
		Version: 1,
		Items:   items,
	}
	raw, err := json.Marshal(snap)
	if err != nil {
		return
	}
	path := filepath.Join(clean, attachmentMetaFilename)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
	}
}

// MarkAttachmentsSentInInbox records that the given attachment IDs were staged/sent in a real
// message so CleanupInbox retains them for the full 30-day TTL.
func MarkAttachmentsSentInInbox(inbox string, ids []string) {
	if inbox == "" || len(ids) == 0 {
		return
	}
	now := time.Now().Unix()
	attachmentMetaMu.Lock()
	defer attachmentMetaMu.Unlock()
	items := loadAttachmentMetaLocked(inbox)
	dirty := false
	for _, rawID := range ids {
		id := strings.ToLower(strings.TrimSpace(rawID))
		if !attachmentIDPattern.MatchString(id) {
			continue
		}
		cur := items[id]
		if cur == nil {
			items[id] = &attachmentLifecycleMeta{Sent: true, SentAt: now}
			dirty = true
			continue
		}
		if !cur.Sent || cur.OrphanedAt != 0 {
			cur.Sent = true
			if cur.SentAt == 0 {
				cur.SentAt = now
			}
			cur.OrphanedAt = 0
			dirty = true
		}
	}
	if dirty {
		saveAttachmentMetaLocked(inbox, items)
	}
}

// MarkAttachmentsSent marks attachment IDs as sent in the default attachment inbox.
func MarkAttachmentsSent(ids []string) {
	if len(ids) == 0 {
		return
	}
	if inbox, err := AttachmentInboxDir(); err == nil && inbox != "" {
		MarkAttachmentsSentInInbox(inbox, ids)
	}
}

// MarkAttachmentsOrphanedInInbox records OrphanedAt for unreferenced non-sent attachments so
// CleanupInbox sweeps them after the 24-hour grace retention window instead of 30 days.
func MarkAttachmentsOrphanedInInbox(inbox string, ids []string, orphanedAt time.Time) {
	if inbox == "" || len(ids) == 0 {
		return
	}
	ts := orphanedAt.Unix()
	attachmentMetaMu.Lock()
	defer attachmentMetaMu.Unlock()
	items := loadAttachmentMetaLocked(inbox)
	dirty := false
	for _, rawID := range ids {
		id := strings.ToLower(strings.TrimSpace(rawID))
		if !attachmentIDPattern.MatchString(id) {
			continue
		}
		cur := items[id]
		if cur != nil && cur.Sent {
			continue // sent attachments keep 30-day TTL
		}
		if cur == nil {
			items[id] = &attachmentLifecycleMeta{OrphanedAt: ts}
			dirty = true
		} else if cur.OrphanedAt == 0 {
			cur.OrphanedAt = ts
			dirty = true
		}
	}
	if dirty {
		saveAttachmentMetaLocked(inbox, items)
	}
}

// MarkAttachmentsOrphaned marks unreferenced non-sent attachment IDs as orphaned in the default inbox.
func MarkAttachmentsOrphaned(ids []string, orphanedAt time.Time) {
	if len(ids) == 0 {
		return
	}
	if inbox, err := AttachmentInboxDir(); err == nil && inbox != "" {
		MarkAttachmentsOrphanedInInbox(inbox, ids, orphanedAt)
	}
}

// ClearAttachmentsOrphanedInInbox clears OrphanedAt when an attachment is re-uploaded or
// referenced again by an active draft.
func ClearAttachmentsOrphanedInInbox(inbox string, ids []string) {
	if inbox == "" || len(ids) == 0 {
		return
	}
	attachmentMetaMu.Lock()
	defer attachmentMetaMu.Unlock()
	items := loadAttachmentMetaLocked(inbox)
	dirty := false
	for _, rawID := range ids {
		id := strings.ToLower(strings.TrimSpace(rawID))
		if cur := items[id]; cur != nil && cur.OrphanedAt != 0 {
			cur.OrphanedAt = 0
			if !cur.Sent {
				delete(items, id)
			}
			dirty = true
		}
	}
	if dirty {
		saveAttachmentMetaLocked(inbox, items)
	}
}

// ClearAttachmentsOrphaned clears OrphanedAt in the default inbox.
func ClearAttachmentsOrphaned(ids []string) {
	if len(ids) == 0 {
		return
	}
	if inbox, err := AttachmentInboxDir(); err == nil && inbox != "" {
		ClearAttachmentsOrphanedInInbox(inbox, ids)
	}
}

// CleanupInbox removes expired attachments and prunes empty month directories.
// Sent attachments retain the full ttl (default 30 days); unreferenced non-sent / orphaned
// attachments expire after the 24-hour grace period (clamped to ttl if shorter).
// Active draft attachments are always protected.
// It also prunes stale or consumed upstream media staging directories under .tmp/.
// It returns the number of expired attachment files removed.
func CleanupInbox(inbox string, ttl time.Duration) int {
	now := time.Now()
	sentCutoff := now.Add(-ttl)
	orphanTTL := defaultOrphanGraceTTL
	if ttl < orphanTTL {
		orphanTTL = ttl
	}
	orphanCutoff := now.Add(-orphanTTL)

	tmpTTL := 6 * time.Hour
	if ttl < tmpTTL {
		tmpTTL = ttl
	}
	tmpCutoff := now.Add(-tmpTTL)
	tmpDir := filepath.Clean(filepath.Join(inbox, ".tmp"))
	protectedIDs := ActiveDraftAttachmentIDs()
	if schedIDs := ActiveScheduledAttachmentIDs(); len(schedIDs) > 0 {
		if protectedIDs == nil {
			protectedIDs = make(map[string]struct{}, len(schedIDs))
		}
		for id := range schedIDs {
			protectedIDs[id] = struct{}{}
		}
	}
	if queueIDs := ActiveManagedQueueAttachmentIDs(); len(queueIDs) > 0 {
		if protectedIDs == nil {
			protectedIDs = make(map[string]struct{}, len(queueIDs))
		}
		for id := range queueIDs {
			protectedIDs[id] = struct{}{}
		}
	}

	attachmentMetaMu.Lock()
	metaItems := loadAttachmentMetaLocked(inbox)
	metaSnapshot := make(map[string]attachmentLifecycleMeta, len(metaItems))
	for id, m := range metaItems {
		if m != nil {
			metaSnapshot[id] = *m
		}
	}
	attachmentMetaMu.Unlock()

	removed := 0
	var bytesRemoved int64
	var removedIDs []string
	_ = filepath.WalkDir(inbox, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if filepath.Clean(path) == tmpDir {
				return filepath.SkipDir
			}
			return nil
		}
		name := d.Name()
		if name == attachmentMetaFilename || name == attachmentMetaFilename+".tmp" {
			return nil
		}
		var attID string
		if idPart, _, ok := strings.Cut(name, "-"); ok {
			low := strings.ToLower(idPart)
			if attachmentIDPattern.MatchString(low) {
				attID = low
			}
		}
		if attID != "" && len(protectedIDs) > 0 {
			if _, keep := protectedIDs[attID]; keep {
				return nil
			}
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		expired := false
		if attID != "" {
			if meta, hasMeta := metaSnapshot[attID]; hasMeta && meta.Sent {
				expired = info.ModTime().Before(sentCutoff)
			} else if hasMeta && meta.OrphanedAt > 0 {
				expired = time.Unix(meta.OrphanedAt, 0).Before(orphanCutoff) || info.ModTime().Before(sentCutoff)
			} else {
				// Unreferenced, non-sent upload: apply 24-hour orphan grace retention.
				expired = info.ModTime().Before(orphanCutoff)
			}
		} else {
			expired = info.ModTime().Before(sentCutoff)
		}
		if expired {
			sz := info.Size()
			if os.Remove(path) == nil {
				removed++
				bytesRemoved += sz
				if attID != "" {
					removedIDs = append(removedIDs, attID)
				}
			}
		}
		return nil
	})
	if len(removedIDs) > 0 {
		attachmentMetaMu.Lock()
		items := loadAttachmentMetaLocked(inbox)
		dirty := false
		for _, id := range removedIDs {
			if _, ok := items[id]; ok {
				delete(items, id)
				dirty = true
			}
		}
		if dirty {
			saveAttachmentMetaLocked(inbox, items)
		}
		attachmentMetaMu.Unlock()
	}
	if bytesRemoved > 0 {
		commitInboxBytes(inbox, -bytesRemoved, 0)
		invalidateInboxSizeCache(inbox)
	}
	if tmpEntries, err := os.ReadDir(tmpDir); err == nil {
		for _, e := range tmpEntries {
			entryPath := filepath.Join(tmpDir, e.Name())
			if e.IsDir() && strings.HasPrefix(e.Name(), "media-") {
				if os.Remove(entryPath) == nil {
					continue // pruned empty dir already consumed by upstream
				}
				if info, err := e.Info(); err == nil && info.ModTime().Before(tmpCutoff) {
					_ = os.RemoveAll(entryPath)
				}
				continue
			}
			if !e.IsDir() {
				if info, err := e.Info(); err == nil && info.ModTime().Before(tmpCutoff) {
					_ = os.Remove(entryPath)
				}
			}
		}
	}
	entries, _ := os.ReadDir(inbox)
	for _, e := range entries {
		if e.IsDir() && e.Name() != ".tmp" {
			_ = os.Remove(filepath.Join(inbox, e.Name())) // only succeeds when empty
		}
	}
	return removed
}

// StartInboxJanitor periodically cleans expired attachments and zip-entry temp cache until stop is closed.
func StartInboxJanitor(stop <-chan struct{}) {
	run := func() {
		if n := CleanupZipEntryCache(zipEntryCacheDir(), defaultZipCacheTTL, defaultZipCacheMaxBytes); n > 0 {
			slog.Info("[ZipCache] pruned cached zip entries", "count", n)
		}
		inbox, err := AttachmentInboxDir()
		if err != nil {
			return
		}
		ttl := time.Duration(envInt("MGY_INBOX_TTL_DAYS", defaultInboxTTLDays)) * 24 * time.Hour
		if n := CleanupInbox(inbox, ttl); n > 0 {
			slog.Info("[Attachments] expired files removed", "count", n)
		}
	}
	safeGo("attachments.inboxCleanup", func() {
		run()
		t := time.NewTicker(6 * time.Hour)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				run()
			case <-stop:
				return
			}
		}
	})
}
