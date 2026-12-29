package proxy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	stdpath "path"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"antigravity-mobile/internal/e2ee"
	"antigravity-mobile/internal/logx"
)

const (
	cloudFileMaxChunks    = 128
	cloudFileRawMaxBytes  = 64 * 1024 * 1024 // 64 MiB in-memory ceiling for remote cloud downloads
	cloudReadRPCTimeout   = 15 * time.Second
	cloudReadTotalTimeout = 45 * time.Second
)

var (
	errCloudFileNotFound      = errors.New("file not found")
	errCloudUpstreamOffline   = errors.New("upstream language_server unavailable")
	errCloudReadUnimplemented = errors.New("cloud ReadFile unimplemented")
)

type cloudFileTooLargeError struct {
	observedBytes int64
	limitBytes    int64
}

func (e *cloudFileTooLargeError) Error() string {
	return fmt.Sprintf("file size (%d MB) exceeds %dMB preview limit",
		(e.observedBytes+1048575)/(1024*1024),
		(e.limitBytes+1048575)/(1024*1024),
	)
}

type cloudReadResult struct {
	URI      string
	Filename string
	Data     []byte
	ModTime  time.Time
}

// isCloudCascadeForFileRequest reports whether cascadeID belongs to a cloud backend,
// performing a single cached summary refresh when the cascade is not present on local disk
// (e.g., immediately after a gateway restart while a mobile client still has the chat open).
func (p *Proxy) isCloudCascadeForFileRequest(ctx context.Context, cascadeID string) bool {
	cid := strings.TrimSpace(cascadeID)
	if p == nil || cid == "" || !cascadeIDRe.MatchString(cid) {
		return false
	}
	if p.IsCloudCascade(cid) {
		return true
	}
	if p.hasLocalConversationDiskFile(cid) {
		return false
	}
	port, token := p.ActiveUpstream()
	if port <= 0 {
		return false
	}
	if ctx == nil {
		ctx = context.Background()
	}
	lookupCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	_, _ = p.fetchAllTrajectoriesRaw(lookupCtx, port, token)
	return p.IsCloudCascade(cid)
}

// isLocalInboxAttachmentURI reports whether rawURI explicitly points to a phone-uploaded
// attachment stored in the local Multigravity Inbox directory.
func isLocalInboxAttachmentURI(rawURI string) bool {
	s := strings.TrimSpace(rawURI)
	if s == "" {
		return false
	}
	if unescaped, err := url.PathUnescape(s); err == nil {
		s = unescaped
	}
	s = stripFileSchemePrefix(s)
	slash := strings.ReplaceAll(s, `\`, "/")
	if strings.Contains(slash, "/Multigravity/Inbox/") {
		return true
	}
	if inboxDir, err := AttachmentInboxDir(); err == nil && inboxDir != "" {
		cleanInbox := strings.TrimRight(filepath.ToSlash(filepath.Clean(inboxDir)), "/") + "/"
		if hasSlashPathPrefix(slash, cleanInbox) {
			return true
		}
	}
	return false
}

// isPrivateKeyBytes mirrors isPrivateKeyFileHeader for in-memory cloud file buffers.
func isPrivateKeyBytes(data []byte) bool {
	sampleLen := len(data)
	if sampleLen > 256 {
		sampleLen = 256
	}
	sample := string(data[:sampleLen])
	return strings.Contains(sample, "-----BEGIN ") || strings.Contains(sample, "PRIVATE KEY")
}

// isBlockedCloudSystemPath rejects sensitive Unix/Linux system paths inside a remote sandbox
// (e.g. /etc/passwd, /proc/self/environ, /run/secrets) while allowing standard cloud workspaces
// such as /home/antigravity, /workspace, /app, or /tmp.
func isBlockedCloudSystemPath(slashPath string) bool {
	lower := strings.ToLower(strings.TrimRight(stdpath.Clean(slashPath), "/"))
	if lower == "" || lower == "/" {
		return true
	}
	for _, prefix := range []string{
		"/etc",
		"/private/etc",
		"/proc",
		"/sys",
		"/dev",
		"/boot",
		"/var/run",
		"/run/secrets",
	} {
		if lower == prefix || strings.HasPrefix(lower, prefix+"/") {
			return true
		}
	}
	return false
}

func validateCloudReadPathCandidate(pathOnly string) (string, error) {
	if strings.ContainsRune(pathOnly, 0) {
		return "", errAccessRestricted
	}
	for _, r := range pathOnly {
		if r < 0x20 || r == 0x7f {
			return "", errAccessRestricted
		}
	}
	pathOnly = strings.ReplaceAll(pathOnly, `\`, "/")
	for _, seg := range strings.Split(pathOnly, "/") {
		if seg == ".." {
			return "", errAccessRestricted
		}
	}

	cleanSlash := stdpath.Clean(pathOnly)
	if cleanSlash == "" || cleanSlash == "." || cleanSlash == ".." || strings.HasPrefix(cleanSlash, "../") {
		return "", errAccessRestricted
	}
	if strings.HasPrefix(cleanSlash, "/") && isBlockedCloudSystemPath(cleanSlash) {
		return "", errAccessRestricted
	}
	if isBlockedSensitiveResolvedPath(cleanSlash) {
		return "", errAccessRestricted
	}
	return cleanSlash, nil
}

func unhexByte(b byte) (byte, bool) {
	switch {
	case b >= '0' && b <= '9':
		return b - '0', true
	case b >= 'a' && b <= 'f':
		return b - 'a' + 10, true
	case b >= 'A' && b <= 'F':
		return b - 'A' + 10, true
	default:
		return 0, false
	}
}

// decodePercentLenient decodes all valid %XX hex escapes while leaving literal '%' characters
// (such as "100%_report.md") intact, preventing attackers from hiding double-encoded payloads
// behind a decoy malformed escape like "%zz".
func decodePercentLenient(s string) string {
	if !strings.Contains(s, "%") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	changed := false
	for i := 0; i < len(s); {
		if s[i] == '%' && i+2 < len(s) {
			if hi, ok1 := unhexByte(s[i+1]); ok1 {
				if lo, ok2 := unhexByte(s[i+2]); ok2 {
					b.WriteByte(hi<<4 | lo)
					i += 3
					changed = true
					continue
				}
			}
		}
		b.WriteByte(s[i])
		i++
	}
	if !changed {
		return s
	}
	return b.String()
}

func containsCloudPathTraversal(raw string) bool {
	cur := raw
	for pass := 0; pass < 4; pass++ {
		for _, seg := range strings.FieldsFunc(cur, func(r rune) bool {
			return r == '/' || r == '\\' || r == '?' || r == '#'
		}) {
			if seg == ".." {
				return true
			}
		}
		next := decodePercentLenient(cur)
		if next == cur {
			break
		}
		cur = next
	}
	return false
}

// validateCloudDelimiterPrefixes checks every '?' or '#' delimiter position in cur so
// multi-delimiter payloads such as "dir#1/.env#L1", "dir#1/.env%3fx=1", or ".env #L1"
// cannot hide a sensitive filename or traversal behind an earlier delimiter, while
// trimming trailing spaces/dots before checking so literal filenames like "Report #1.md"
// remain valid on Windows (where trailing spaces fail hasUnsafeWindowsPathSyntax).
func validateCloudDelimiterPrefixes(cur string) error {
	for i := 0; i < len(cur); i++ {
		if cur[i] != '?' && cur[i] != '#' {
			continue
		}
		if i == 0 {
			return errAccessRestricted
		}
		rawPrefix := strings.ReplaceAll(cur[:i], `\`, "/")
		for _, seg := range strings.Split(rawPrefix, "/") {
			if seg == ".." {
				return errAccessRestricted
			}
		}
		trimmedPrefix := strings.TrimRight(cur[:i], " .")
		if trimmedPrefix == "" || trimmedPrefix == "/" || trimmedPrefix == `\` {
			continue
		}
		if _, pErr := validateCloudReadPathCandidate(trimmedPrefix); pErr != nil {
			return errAccessRestricted
		}
	}
	return nil
}

func hasBlockedCloudDelimiterPrefix(raw string) bool {
	if isRemoteURI(raw) {
		return false
	}
	cur := stripFileSchemePrefix(strings.TrimSpace(raw))
	for pass := 0; pass < 4; pass++ {
		if validateCloudDelimiterPrefixes(cur) != nil {
			return true
		}
		next := decodePercentLenient(cur)
		if next == cur {
			break
		}
		cur = next
	}
	return false
}
// validateCloudReadPath enforces the same traversal, scheme, and credential-file safety
// guardrails as local file reading before forwarding any path to upstream ReadFile.
func validateCloudReadPath(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" || strings.ContainsRune(s, 0) {
		return "", errAccessRestricted
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return "", errAccessRestricted
		}
	}

	// Reject web/script/data schemes; allow only file://, remote editor schemes, or plain paths.
	if schemeIdx := strings.Index(s, "://"); schemeIdx > 0 {
		scheme := strings.ToLower(s[:schemeIdx])
		switch scheme {
		case "file", "vscode-remote", "ssh":
		default:
			return "", errAccessRestricted
		}
	}

	// Remote editor URIs (vscode-remote://, ssh://) are forwarded verbatim to upstream ReadFile,
	// so parse BEFORE any PathUnescape and reject raw/encoded '?' or '#' delimiters that could
	// cause parser-differential truncation or sensitive-filename suffix bypasses.
	if isRemoteURI(s) {
		if strings.ContainsAny(s, "?#") {
			return "", errAccessRestricted
		}
		u, err := url.Parse(s)
		if err != nil || u.Host == "" || u.Path == "" || u.RawQuery != "" || u.Fragment != "" {
			return "", errAccessRestricted
		}
		if u.User != nil {
			if _, hasPass := u.User.Password(); hasPass {
				return "", errAccessRestricted
			}
		}
		remoteHost := normalizeAIAssistHost(u.Hostname())
		if remoteHost == "" || isBlockedMetadataHost(remoteHost) || isReservedInvalidHost(remoteHost) || isNonCanonicalNumericIPv4Host(remoteHost) {
			return "", errAccessRestricted
		}
		if ip, ok := parseAIAssistIP(remoteHost); ok && isBlockedAIAssistIP(ip) {
			return "", errAccessRestricted
		}
		if strings.ContainsAny(u.Path, "?#") {
			return "", errAccessRestricted
		}
		cleanSlash, err := validateCloudReadPathCandidate(u.Path)
		if err != nil {
			return "", err
		}
		cur := u.Path
		for pass := 0; pass < 3; pass++ {
			next := decodePercentLenient(cur)
			if next == cur {
				break
			}
			if strings.ContainsAny(next, "?#") {
				return "", errAccessRestricted
			}
			cleanSlash, err = validateCloudReadPathCandidate(next)
			if err != nil {
				return "", err
			}
			cur = next
		}
		return cleanSlash, nil
	}

	pathOnly := stripFileSchemePrefix(s)
	cleanSlash, err := validateCloudReadPathCandidate(pathOnly)
	if err != nil {
		return "", err
	}
	cur := pathOnly
	for pass := 0; pass < 3; pass++ {
		next := decodePercentLenient(cur)
		if next == cur {
			break
		}
		cleanSlash, err = validateCloudReadPathCandidate(next)
		if err != nil {
			return "", err
		}
		cur = next
	}
	// Guard against sensitive-file suffix bypasses (e.g. file:///home/user/.env#L1,
	// .env%3fx=1, dir#1/.env#L1, or .env #L1) across every '?' or '#' delimiter in cur.
	if err := validateCloudDelimiterPrefixes(cur); err != nil {
		return "", err
	}
	return cleanSlash, nil
}

// cloudCascadeWorkspaceURIs extracts workspace URIs (e.g. "file:///home/antigravity") for a cloud
// cascade from live summaries and cached trajectory metadata without requiring os.Stat locally.
func (p *Proxy) cloudCascadeWorkspaceURIs(ctx context.Context, cascadeID string) []string {
	cid := strings.TrimSpace(cascadeID)
	if p == nil || cid == "" {
		return nil
	}
	var out []string
	seen := make(map[string]struct{})
	add := func(raw string) {
		u := strings.TrimSpace(raw)
		if u == "" {
			return
		}
		if _, dup := seen[u]; dup {
			return
		}
		seen[u] = struct{}{}
		out = append(out, u)
	}

	extractFromSummary := func(raw json.RawMessage) {
		if len(raw) == 0 {
			return
		}
		var entry struct {
			Workspaces []struct {
				URI string `json:"workspaceFolderAbsoluteUri"`
			} `json:"workspaces"`
			TrajectoryMetadata *struct {
				WorkspaceUris []string `json:"workspaceUris"`
			} `json:"trajectoryMetadata"`
		}
		if json.Unmarshal(raw, &entry) != nil {
			return
		}
		for _, w := range entry.Workspaces {
			add(w.URI)
		}
		if entry.TrajectoryMetadata != nil {
			for _, u := range entry.TrajectoryMetadata.WorkspaceUris {
				add(u)
			}
		}
	}

	extractFromSummary(p.LookupSummaryRaw(cid))

	defaultTrajCache.trajCacheMu.RLock()
	if entry, ok := defaultTrajCache.trajCache[cid]; ok && entry != nil && entry.data != nil {
		for _, u := range entry.data.Trajectory.WorkspaceUris {
			add(u)
		}
	}
	defaultTrajCache.trajCacheMu.RUnlock()

	if len(out) == 0 {
		if port, token := p.ActiveUpstream(); port > 0 {
			if ctx == nil {
				ctx = context.Background()
			}
			lookupCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
			if body, err := p.fetchAllTrajectoriesRaw(lookupCtx, port, token); err == nil {
				for _, u := range workspaceURIsFromSummaries(body, cid) {
					add(u)
				}
			}
			cancel()
		}
	}
	return out
}

// cachedCloudTrajectoryArtifacts inspects the in-memory trajectory cache for cascadeID to locate
// exact artifact URIs and companion metadata emitted by the cloud agent without extra RPCs.
func cachedCloudTrajectoryArtifacts(cascadeID string) []ArtifactItem {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return nil
	}
	defaultTrajCache.trajCacheMu.RLock()
	entry, ok := defaultTrajCache.trajCache[cid]
	var steps []TrajectoryStep
	if ok && entry != nil && entry.data != nil && len(entry.data.Trajectory.Steps) > 0 {
		steps = append([]TrajectoryStep(nil), entry.data.Trajectory.Steps...)
	}
	defaultTrajCache.trajCacheMu.RUnlock()

	if len(steps) == 0 {
		return nil
	}
	var out []ArtifactItem
	seen := make(map[string]struct{})
	for _, s := range steps {
		for _, art := range extractArtifactsFromStep(s) {
			if art.URI == "" {
				continue
			}
			if _, dup := seen[art.URI]; dup {
				continue
			}
			seen[art.URI] = struct{}{}
			out = append(out, art)
		}
	}
	return out
}

func formatCloudFileURI(slashPath string) string {
	clean := stdpath.Clean(strings.ReplaceAll(strings.TrimSpace(slashPath), `\`, "/"))
	if !strings.HasPrefix(clean, "/") {
		clean = "/" + clean
	}
	u := url.URL{Scheme: "file", Path: clean}
	return u.String()
}

func isCloudWindowsDriveAbsPath(p string) bool {
	return (len(p) >= 2 && isWindowsDriveLetter(p[0]) && p[1] == ':') ||
		(len(p) >= 3 && p[0] == '/' && isWindowsDriveLetter(p[1]) && p[2] == ':')
}

func cloudWorkspacePathFromURI(wsURI string) (scheme string, slashDir string, ok bool) {
	u := strings.TrimSpace(wsURI)
	if u == "" {
		return "", "", false
	}
	if isRemoteURI(u) {
		return "remote", strings.TrimRight(u, "/"), true
	}
	p := stripFileSchemePrefix(u)
	if strings.Contains(p, "%") {
		if unescaped, err := url.PathUnescape(p); err == nil {
			p = unescaped
		}
	}
	p = stdpath.Clean(strings.ReplaceAll(p, `\`, "/"))
	if !strings.HasPrefix(p, "/") || p == "/" {
		return "", "", false
	}
	return "file", p, true
}

func joinCloudWorkspaceURI(wsURI, relSlash string) (string, bool) {
	rel := strings.TrimLeft(stdpath.Clean(strings.ReplaceAll(strings.TrimSpace(relSlash), `\`, "/")), "/")
	if rel == "" || rel == "." || rel == ".." || strings.HasPrefix(rel, "../") {
		return "", false
	}
	kind, base, ok := cloudWorkspacePathFromURI(wsURI)
	if !ok {
		return "", false
	}
	if kind == "remote" {
		return base + "/" + rel, true
	}
	joined := stdpath.Join(base, rel)
	if !strings.HasPrefix(joined, base+"/") && joined != base {
		return "", false
	}
	return formatCloudFileURI(joined), true
}

func cloudHomePrefixFromWorkspaces(wsURIs []string) string {
	for _, ws := range wsURIs {
		kind, dir, ok := cloudWorkspacePathFromURI(ws)
		if !ok || kind != "file" {
			continue
		}
		segs := strings.Split(strings.TrimPrefix(dir, "/"), "/")
		if len(segs) >= 2 && (segs[0] == "home" || segs[0] == "Users") && segs[1] != "" {
			return "/" + segs[0] + "/" + segs[1]
		}
		if len(segs) >= 1 && segs[0] == "root" {
			return "/root"
		}
	}
	return "/home/antigravity"
}

// buildCloudReadURICandidates builds a validated, ordered, deduplicated list of remote URIs
// to try against LanguageServerService/ReadFile for a cloud conversation.
func buildCloudReadURICandidates(rawURI, cascadeID string, wsURIs []string, artifacts []ArtifactItem) ([]string, error) {
	raw := strings.TrimSpace(rawURI)
	if raw == "" {
		return nil, errAccessRestricted
	}

	// Build raw forms (stripping #L10-L20 / ?v=1 location suffixes first, preserving literal '#' as fallback).
	var rawForms []string
	addForm := func(f string) {
		f = strings.TrimSpace(f)
		if f == "" {
			return
		}
		for _, ex := range rawForms {
			if ex == f {
				return
			}
		}
		rawForms = append(rawForms, f)
	}
	if hasURILocationHint(raw) {
		if containsCloudPathTraversal(raw) || hasBlockedCloudDelimiterPrefix(raw) {
			return nil, errAccessRestricted
		}
		addForm(stripURILocationSuffix(raw, false))
		if strings.Count(raw, "#") > 1 {
			addForm(stripURILocationSuffix(raw, true))
		}
		lowerRaw := strings.ToLower(raw)
		if strings.Contains(lowerRaw, "%23") || strings.Contains(lowerRaw, "%3f") {
			if unescaped, err := url.PathUnescape(raw); err == nil && unescaped != raw {
				addForm(stripURILocationSuffix(unescaped, false))
			}
		}
		addForm(raw)
	} else {
		addForm(raw)
	}

	candidates := make([]string, 0, 6)
	seen := make(map[string]struct{})
	addCandidate := func(u string) {
		u = strings.TrimSpace(u)
		if u == "" {
			return
		}
		if _, err := validateCloudReadPath(u); err != nil {
			return
		}
		if _, dup := seen[u]; dup {
			return
		}
		seen[u] = struct{}{}
		candidates = append(candidates, u)
	}

	anyValidated := false
	for _, form := range rawForms {
		cleanPath, err := validateCloudReadPath(form)
		if err != nil {
			continue
		}
		anyValidated = true

		// 1. Remote editor schemes (vscode-remote://, ssh://) pass through intact.
		if isRemoteURI(form) {
			addCandidate(form)
			continue
		}

		// 2. /static/artifacts/<cascadeId>/<sub...>
		if strings.HasPrefix(cleanPath, "/static/artifacts/") {
			sub := strings.TrimPrefix(cleanPath, "/static/artifacts/")
			subBase := stdpath.Base(sub)
			for _, art := range artifacts {
				artPath := strings.ReplaceAll(uriToFilePath(art.URI), `\`, "/")
				if strings.HasSuffix(strings.ToLower(artPath), "/"+strings.ToLower(sub)) ||
					strings.EqualFold(stdpath.Base(artPath), subBase) {
					addCandidate(art.URI)
				}
			}
			homePrefix := cloudHomePrefixFromWorkspaces(wsURIs)
			addCandidate(formatCloudFileURI(stdpath.Join(homePrefix, ".gemini", "antigravity", "brain", sub)))
			continue
		}

		// 2b. Tilde home path inside cloud sandbox (e.g. "~/docs/report.md")
		if strings.HasPrefix(cleanPath, "~/") {
			homePrefix := cloudHomePrefixFromWorkspaces(wsURIs)
			addCandidate(formatCloudFileURI(stdpath.Join(homePrefix, cleanPath[2:])))
			continue
		}

		// 2c. Windows drive-letter absolute path (e.g. "C:/Users/..." or "/C:/Users/..."):
		// emit a canonical RFC 8089 file:///C:/... candidate and never join it under a
		// Unix cloud workspace (which would synthesize "/home/.../C:/..." and trip NTFS ADS checks).
		if isCloudWindowsDriveAbsPath(cleanPath) {
			addCandidate(formatCloudFileURI(cleanPath))
			continue
		}

		// 3. Absolute Unix path (either originally file:///... or /home/antigravity/... or repo-root /docs/a.md)
		if strings.HasPrefix(cleanPath, "/") {
			addCandidate(formatCloudFileURI(cleanPath))

			// If the path is not already under one of the cascade's cloud workspaces, also try
			// resolving it as a repo-root relative link (e.g. "/README.md" -> "file:///home/antigravity/README.md").
			underWS := false
			for _, ws := range wsURIs {
				if kind, dir, ok := cloudWorkspacePathFromURI(ws); ok && kind == "file" {
					if cleanPath == dir || strings.HasPrefix(cleanPath, dir+"/") {
						underWS = true
						break
					}
				}
			}
			if !underWS && !strings.Contains(strings.ToLower(cleanPath), "/.gemini/antigravity") {
				rel := strings.TrimLeft(cleanPath, "/")
				for _, ws := range wsURIs {
					if joined, ok := joinCloudWorkspaceURI(ws, rel); ok {
						addCandidate(joined)
					}
				}
			}
			continue
		}

		// 4. Relative path or bare filename (e.g. "implementation_plan.md", "docs/report.md")
		for _, art := range artifacts {
			artPath := strings.ReplaceAll(uriToFilePath(art.URI), `\`, "/")
			if strings.EqualFold(stdpath.Base(artPath), stdpath.Base(cleanPath)) &&
				(!strings.Contains(cleanPath, "/") || strings.HasSuffix(strings.ToLower(artPath), "/"+strings.ToLower(cleanPath))) {
				addCandidate(art.URI)
			}
		}
		for _, ws := range wsURIs {
			if joined, ok := joinCloudWorkspaceURI(ws, cleanPath); ok {
				addCandidate(joined)
			}
			// Secondary fallback: strip leading "<workspace-folder-name>/" prefix if present.
			if idx := strings.IndexByte(cleanPath, '/'); idx > 0 && idx+1 < len(cleanPath) {
				if kind, dir, ok := cloudWorkspacePathFromURI(ws); ok && kind == "file" && strings.EqualFold(stdpath.Base(dir), cleanPath[:idx]) {
					if joined, ok := joinCloudWorkspaceURI(ws, cleanPath[idx+1:]); ok {
						addCandidate(joined)
					}
				}
			}
		}
		if cascadeID != "" && !strings.Contains(cleanPath, "/") {
			homePrefix := cloudHomePrefixFromWorkspaces(wsURIs)
			addCandidate(formatCloudFileURI(stdpath.Join(homePrefix, ".gemini", "antigravity", "brain", cascadeID, cleanPath)))
		}
	}

	if !anyValidated || len(candidates) == 0 {
		return nil, errAccessRestricted
	}
	return candidates, nil
}

func decodeProtoBytesField(raw string) ([]byte, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return []byte{}, nil
	}
	if b, err := base64.StdEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	if b, err := base64.RawStdEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	if b, err := base64.URLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	if b, err := base64.RawURLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return nil, fmt.Errorf("invalid base64 content from upstream")
}

func isUpstreamFileNotFound(status int, body []byte) bool {
	if status == http.StatusNotFound || isUpstreamNotFoundResponse(status, body) {
		return true
	}
	if status < 400 {
		return false
	}
	lower := strings.ToLower(string(body))
	return strings.Contains(lower, `"not_found"`) ||
		strings.Contains(lower, "file not found") ||
		strings.Contains(lower, "file does not exist") ||
		strings.Contains(lower, "no such file") ||
		strings.Contains(lower, "enoent")
}

func isUpstreamPermissionDenied(status int, body []byte) bool {
	if status == http.StatusForbidden {
		return true
	}
	lower := strings.ToLower(string(body))
	return strings.Contains(lower, `"permission_denied"`) || strings.Contains(lower, "permission denied")
}

func isUpstreamUnimplemented(status int, body []byte) bool {
	if status == http.StatusNotImplemented {
		return true
	}
	lower := strings.ToLower(string(body))
	return strings.Contains(lower, `"unimplemented"`)
}

// readSingleCloudURI calls LanguageServerService/ReadFile (paginating with offset when truncated),
// falling back to StatUri if ReadFile is unimplemented on an older upstream build.
func (p *Proxy) readSingleCloudURI(ctx context.Context, cascadeID, targetURI string, maxBytes int64) (*cloudReadResult, error) {
	if p == nil {
		return nil, errCloudUpstreamOffline
	}
	if port, _ := p.ActiveUpstream(); port <= 0 {
		return nil, errCloudUpstreamOffline
	}
	if ctx == nil {
		ctx = context.Background()
	}
	totalCtx, cancelTotal := context.WithTimeout(ctx, cloudReadTotalTimeout)
	defer cancelTotal()

	var buf bytes.Buffer
	var offset int64
	for chunkIdx := 0; chunkIdx < cloudFileMaxChunks; chunkIdx++ {
		payload := map[string]interface{}{
			"uri":            targetURI,
			"conversationId": cascadeID,
			"userInitiated":  true,
		}
		if offset > 0 {
			payload["offset"] = offset
		}
		rpcCtx, cancelRPC := context.WithTimeout(totalCtx, cloudReadRPCTimeout)
		body, status, err := p.callUpstreamRPC(rpcCtx, "ReadFile", payload)
		cancelRPC()
		if err != nil {
			if status == http.StatusServiceUnavailable {
				return nil, errCloudUpstreamOffline
			}
			slog.Warn("[Files] upstream cloud ReadFile failed", "err", logx.SanitizeDiagnosticLine(err.Error()))
			return nil, errors.New("upstream ReadFile request failed")
		}
		if status != http.StatusOK {
			if isUpstreamUnimplemented(status, body) && chunkIdx == 0 {
				return p.readSingleCloudURIViaStatUri(totalCtx, cascadeID, targetURI, maxBytes)
			}
			if isUpstreamFileNotFound(status, body) {
				return nil, errCloudFileNotFound
			}
			if isUpstreamPermissionDenied(status, body) {
				return nil, errAccessRestricted
			}
			return nil, fmt.Errorf("upstream ReadFile returned %d: %s", status, extractConnectErrorMessage(body, "read failed"))
		}

		var parsed struct {
			Content   string `json:"content"`
			Truncated bool   `json:"truncated"`
		}
		if err := json.Unmarshal(body, &parsed); err != nil {
			return nil, fmt.Errorf("failed to decode upstream ReadFile response: %w", err)
		}
		chunk, err := decodeProtoBytesField(parsed.Content)
		if err != nil {
			return nil, err
		}
		if maxBytes > 0 && int64(buf.Len())+int64(len(chunk)) > maxBytes {
			return nil, &cloudFileTooLargeError{
				observedBytes: int64(buf.Len()) + int64(len(chunk)),
				limitBytes:    maxBytes,
			}
		}
		_, _ = buf.Write(chunk)
		if !parsed.Truncated || len(chunk) == 0 {
			break
		}
		offset = int64(buf.Len())
	}

	name := stdpath.Base(strings.ReplaceAll(uriToFilePath(targetURI), `\`, "/"))
	if name == "" || name == "." || name == "/" {
		name = "file"
	}
	return &cloudReadResult{
		URI:      targetURI,
		Filename: name,
		Data:     buf.Bytes(),
		ModTime:  time.Now(),
	}, nil
}

func (p *Proxy) readSingleCloudURIViaStatUri(ctx context.Context, cascadeID, targetURI string, maxBytes int64) (*cloudReadResult, error) {
	payload := map[string]interface{}{
		"uri":            targetURI,
		"conversationId": cascadeID,
		"userInitiated":  true,
	}
	if maxBytes > 0 {
		payload["maxContentBytes"] = maxBytes + 1
	}
	rpcCtx, cancelRPC := context.WithTimeout(ctx, cloudReadRPCTimeout)
	body, status, err := p.callUpstreamRPC(rpcCtx, "StatUri", payload)
	cancelRPC()
	if err != nil {
		if status == http.StatusServiceUnavailable {
			return nil, errCloudUpstreamOffline
		}
		slog.Warn("[Files] upstream cloud StatUri failed", "err", logx.SanitizeDiagnosticLine(err.Error()))
		return nil, errors.New("upstream StatUri request failed")
	}
	if status != http.StatusOK {
		if isUpstreamUnimplemented(status, body) {
			return nil, errCloudReadUnimplemented
		}
		if isUpstreamNotFoundResponse(status, body) {
			return nil, errCloudFileNotFound
		}
		if isUpstreamPermissionDenied(status, body) {
			return nil, errAccessRestricted
		}
		return nil, fmt.Errorf("upstream StatUri returned %d: %s", status, extractConnectErrorMessage(body, "stat failed"))
	}
	var parsed struct {
		NormalizedURI string `json:"normalizedUri"`
		Size          int64  `json:"size,string"`
		SizeNum       int64  `json:"-"`
		Content       string `json:"content"`
		ModTime       string `json:"modTime"`
	}
	// Handle protobuf int64 emitted as either string or JSON number.
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(body, &rawMap); err != nil {
		return nil, fmt.Errorf("failed to decode upstream StatUri response: %w", err)
	}
	if v, ok := rawMap["normalizedUri"]; ok {
		_ = json.Unmarshal(v, &parsed.NormalizedURI)
	}
	if v, ok := rawMap["content"]; ok {
		_ = json.Unmarshal(v, &parsed.Content)
	}
	if v, ok := rawMap["modTime"]; ok {
		_ = json.Unmarshal(v, &parsed.ModTime)
	}
	if v, ok := rawMap["size"]; ok {
		if err := json.Unmarshal(v, &parsed.SizeNum); err != nil {
			var s string
			if json.Unmarshal(v, &s) == nil {
				_, _ = fmt.Sscanf(s, "%d", &parsed.SizeNum)
			}
		}
	}
	if maxBytes > 0 && parsed.SizeNum > maxBytes {
		return nil, &cloudFileTooLargeError{
			observedBytes: parsed.SizeNum,
			limitBytes:    maxBytes,
		}
	}
	if strings.TrimSpace(parsed.Content) == "" && parsed.SizeNum > 0 {
		return nil, errCloudFileNotFound
	}
	data, err := decodeProtoBytesField(parsed.Content)
	if err != nil {
		return nil, err
	}
	if maxBytes > 0 && int64(len(data)) > maxBytes {
		return nil, &cloudFileTooLargeError{
			observedBytes: int64(len(data)),
			limitBytes:    maxBytes,
		}
	}
	finalURI := firstNonEmpty(strings.TrimSpace(parsed.NormalizedURI), targetURI)
	name := stdpath.Base(strings.ReplaceAll(uriToFilePath(finalURI), `\`, "/"))
	if name == "" || name == "." || name == "/" {
		name = "file"
	}
	modTime := time.Now()
	if t, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(parsed.ModTime)); err == nil {
		modTime = t
	}
	return &cloudReadResult{
		URI:      finalURI,
		Filename: name,
		Data:     data,
		ModTime:  modTime,
	}, nil
}

// fetchCloudFileBytes iterates validated cloud URI candidates against upstream ReadFile.
func (p *Proxy) fetchCloudFileBytes(ctx context.Context, cascadeID string, candidates []string, maxBytes int64) (*cloudReadResult, error) {
	var lastErr error = errCloudFileNotFound
	for _, cand := range candidates {
		res, err := p.readSingleCloudURI(ctx, cascadeID, cand, maxBytes)
		if err == nil {
			return res, nil
		}
		if errors.Is(err, errCloudFileNotFound) {
			lastErr = err
			continue
		}
		// Immediately stop on size limit, upstream offline, permission denied, or other hard errors.
		return nil, err
	}
	return nil, lastErr
}

// fetchCloudArtifactSnapshotContent falls back to GetArtifactSnapshots when a cloud .md/.html
// artifact is unavailable through ReadFile (e.g. virtual brain snapshot not materialized on disk).
func (p *Proxy) fetchCloudArtifactSnapshotContent(ctx context.Context, cascadeID, rawURI string) (*FileContentResult, bool) {
	if p == nil || strings.TrimSpace(cascadeID) == "" {
		return nil, false
	}
	cleanTarget := strings.TrimSpace(rawURI)
	if hasURILocationHint(cleanTarget) {
		cleanTarget = stripURILocationSuffix(cleanTarget, false)
	}
	lower := strings.ToLower(cleanTarget)
	if !strings.HasSuffix(lower, ".md") && !strings.HasSuffix(lower, ".markdown") &&
		!strings.HasSuffix(lower, ".html") && !strings.HasSuffix(lower, ".htm") {
		return nil, false
	}

	rpcCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	body, status, err := p.callUpstreamRPC(rpcCtx, "GetArtifactSnapshots", map[string]interface{}{
		"cascadeId": cascadeID,
	})
	if err != nil || status != http.StatusOK {
		return nil, false
	}
	var up struct {
		ArtifactSnapshots []struct {
			ArtifactName        string `json:"artifactName"`
			ArtifactAbsoluteURI string `json:"artifactAbsoluteUri"`
			Content             string `json:"content"`
			ArtifactMetadata    *struct {
				Summary         string `json:"summary"`
				RequestFeedback bool   `json:"requestFeedback"`
				UserFacing      *bool  `json:"userFacing"`
			} `json:"artifactMetadata"`
		} `json:"artifactSnapshots"`
	}
	if err := json.Unmarshal(body, &up); err != nil || len(up.ArtifactSnapshots) == 0 {
		return nil, false
	}

	normSlash := func(raw string) string {
		s := strings.ReplaceAll(uriToFilePath(raw), `\`, "/")
		return strings.ToLower(stdpath.Clean(s))
	}
	wantPath := normSlash(cleanTarget)
	wantBase := strings.ToLower(stdpath.Base(wantPath))

	// Walk in reverse so the newest snapshot wins when multiple revisions exist.
	for i := len(up.ArtifactSnapshots) - 1; i >= 0; i-- {
		s := up.ArtifactSnapshots[i]
		itemURI := strings.TrimSpace(s.ArtifactAbsoluteURI)
		itemPath := normSlash(itemURI)
		itemName := firstNonEmpty(strings.TrimSpace(s.ArtifactName), stdpath.Base(itemPath))
		if itemPath != wantPath && !strings.EqualFold(stdpath.Base(itemPath), wantBase) && !strings.EqualFold(itemName, wantBase) {
			continue
		}
		res := &FileContentResult{
			URI:      firstNonEmpty(itemURI, cleanTarget),
			Filename: firstNonEmpty(stdpath.Base(itemPath), itemName),
			Content:  s.Content,
		}
		if s.ArtifactMetadata != nil {
			res.Summary = strings.TrimSpace(s.ArtifactMetadata.Summary)
			res.RequestFeedback = s.ArtifactMetadata.RequestFeedback
			if s.ArtifactMetadata.UserFacing == nil || *s.ArtifactMetadata.UserFacing {
				res.UserFacing = true
			}
		}
		return res, true
	}
	return nil, false
}

func (p *Proxy) getCloudFileContent(ctx context.Context, rawURI, cascadeID string) (*FileContentResult, error) {
	wsURIs := p.cloudCascadeWorkspaceURIs(ctx, cascadeID)
	artifacts := cachedCloudTrajectoryArtifacts(cascadeID)
	candidates, err := buildCloudReadURICandidates(rawURI, cascadeID, wsURIs, artifacts)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve file path: %w", err)
	}

	// Early binary extension guard before pulling large binary files over cloud RPC.
	firstPath := uriToFilePath(candidates[0])
	if ext := strings.ToLower(stdpath.Ext(strings.ReplaceAll(firstPath, `\`, "/"))); isBinaryContentExtension(ext) {
		return nil, fmt.Errorf("%w: %s", errBinaryFileNotPreviewable, stdpath.Base(strings.ReplaceAll(firstPath, `\`, "/")))
	}

	textPreviewMax := int64(maxReadSizeBytes)
	if prefs := GetActiveFileTransferPrefs(); prefs.MaxPreviewMB > 0 {
		customBytes := int64(prefs.MaxPreviewMB) * 1024 * 1024
		if customBytes < textPreviewMax {
			textPreviewMax = customBytes
		}
	}

	readRes, err := p.fetchCloudFileBytes(ctx, cascadeID, candidates, textPreviewMax)
	if err != nil {
		if errors.Is(err, errCloudFileNotFound) || errors.Is(err, errCloudReadUnimplemented) {
			if snapRes, ok := p.fetchCloudArtifactSnapshotContent(ctx, cascadeID, rawURI); ok {
				if int64(len(snapRes.Content)) > textPreviewMax {
					return nil, (&cloudFileTooLargeError{
						observedBytes: int64(len(snapRes.Content)),
						limitBytes:    textPreviewMax,
					})
				}
				return snapRes, nil
			}
		}
		return nil, err
	}

	if isKeyExtensionPath(readRes.Filename) && isPrivateKeyBytes(readRes.Data) {
		return nil, errAccessRestricted
	}
	if ext := strings.ToLower(stdpath.Ext(readRes.Filename)); isBinaryContentExtension(ext) {
		return nil, fmt.Errorf("%w: %s", errBinaryFileNotPreviewable, readRes.Filename)
	}
	if !utf8.Valid(readRes.Data) {
		return nil, fmt.Errorf("%w: file contains binary data and cannot be displayed as text", errBinaryFileNotPreviewable)
	}

	res := &FileContentResult{
		URI:      readRes.URI,
		Filename: readRes.Filename,
		Content:  string(readRes.Data),
	}
	// Enrich artifact metadata from cached trajectory steps if available (zero extra RPC).
	wantBase := strings.ToLower(readRes.Filename)
	for _, art := range artifacts {
		artBase := strings.ToLower(stdpath.Base(strings.ReplaceAll(uriToFilePath(art.URI), `\`, "/")))
		if strings.EqualFold(art.URI, readRes.URI) || artBase == wantBase {
			res.Summary = strings.TrimSpace(art.Summary)
			res.RequestFeedback = art.RequestFeedback
			res.UserFacing = art.UserFacing
			break
		}
	}
	return res, nil
}

// tryServeCloudFileRaw attempts to serve rawURI from the cloud cascade's remote workspace.
// Returns true when a response has been written to w, or false when the file was not found on
// the cloud backend (or upstream is offline) AND an existing safe local file can serve it instead.
func (p *Proxy) tryServeCloudFileRaw(w http.ResponseWriter, r *http.Request, rawURI, cascadeID, fileLabel string, relay bool, startedAt time.Time) bool {
	wsURIs := p.cloudCascadeWorkspaceURIs(r.Context(), cascadeID)
	artifacts := cachedCloudTrajectoryArtifacts(cascadeID)
	candidates, err := buildCloudReadURICandidates(rawURI, cascadeID, wsURIs, artifacts)
	if err != nil {
		if errors.Is(err, errAccessRestricted) {
			slog.Info("[Files] denied cloud raw download", "file", fileLabel, "relay", relay)
			w.Header().Set(HeaderMgyError, ErrCodeFileAccessRestricted)
			http.Error(w, "access to file is restricted", http.StatusForbidden)
			return true
		}
		http.Error(w, fmt.Sprintf("failed to resolve file path: %v", err), http.StatusBadRequest)
		return true
	}

	forceDownload := r.URL.Query().Get("download") == "1"
	fetchLimit := int64(cloudFileRawMaxBytes)
	if relay && e2ee.MaxRelayResponseBytes > 0 && e2ee.MaxRelayResponseBytes < fetchLimit {
		fetchLimit = e2ee.MaxRelayResponseBytes
	}

	readRes, err := p.fetchCloudFileBytes(r.Context(), cascadeID, candidates, fetchLimit)
	if err != nil {
		if errors.Is(err, errCloudFileNotFound) || errors.Is(err, errCloudReadUnimplemented) {
			if snapRes, ok := p.fetchCloudArtifactSnapshotContent(r.Context(), cascadeID, rawURI); ok {
				readRes = &cloudReadResult{
					URI:      snapRes.URI,
					Filename: snapRes.Filename,
					Data:     []byte(snapRes.Content),
					ModTime:  time.Now(),
				}
				err = nil
			}
		}
	}
	if err != nil {
		var tooLarge *cloudFileTooLargeError
		if errors.As(err, &tooLarge) {
			if enforceRawFileTransferLimits(w, r, tooLarge.observedBytes, forceDownload, true) {
				slog.Warn("[Files] cloud raw rejected by transfer limit", "file", fileLabel, "bytes", tooLarge.observedBytes, "relay", relay, "ms", time.Since(startedAt).Milliseconds())
				return true
			}
			http.Error(w, tooLarge.Error(), http.StatusRequestEntityTooLarge)
			return true
		}
		if errors.Is(err, errAccessRestricted) {
			slog.Info("[Files] denied cloud raw download", "file", fileLabel, "relay", relay)
			w.Header().Set(HeaderMgyError, ErrCodeFileAccessRestricted)
			http.Error(w, "access to file is restricted", http.StatusForbidden)
			return true
		}
		if errors.Is(err, errCloudFileNotFound) || errors.Is(err, errCloudReadUnimplemented) || errors.Is(err, errCloudUpstreamOffline) {
			if localPath, localErr := p.resolveFilePathForRequest(r.Context(), rawURI, cascadeID); localErr == nil && isExistingReadableFile(localPath) {
				return false
			}
		}
		if errors.Is(err, errCloudFileNotFound) {
			slog.Warn("[Files] cloud raw not found", "file", fileLabel, "status", http.StatusNotFound, "relay", relay, "ms", time.Since(startedAt).Milliseconds())
			w.Header().Set(HeaderMgyError, ErrCodeFileNotFound)
			http.Error(w, "file not found", http.StatusNotFound)
			return true
		}
		slog.Warn("[Files] cloud raw failed", "file", fileLabel, "relay", relay, "ms", time.Since(startedAt).Milliseconds(), "err", logx.SanitizeDiagnosticLine(err.Error()))
		w.Header().Set(HeaderMgyError, ErrCodeFileNotFound)
		http.Error(w, "file not found", http.StatusNotFound)
		return true
	}

	if isKeyExtensionPath(readRes.Filename) && isPrivateKeyBytes(readRes.Data) {
		slog.Info("[Files] denied cloud raw download of private key header", "file", fileLabel)
		w.Header().Set(HeaderMgyError, ErrCodeFileAccessRestricted)
		http.Error(w, "access to file is restricted", http.StatusForbidden)
		return true
	}

	fileSize := int64(len(readRes.Data))
	w.Header().Set("X-File-Size", fmt.Sprintf("%d", fileSize))
	if enforceRawFileTransferLimits(w, r, fileSize, forceDownload, true) {
		slog.Warn("[Files] cloud raw rejected by transfer limit", "file", fileLabel, "bytes", fileSize, "relay", relay, "download", forceDownload, "ms", time.Since(startedAt).Milliseconds())
		return true
	}

	applySafeFileServeHeaders(w, readRes.Filename, "", forceDownload)
	sum := sha256.Sum256(readRes.Data)
	w.Header().Set("ETag", fmt.Sprintf(`"cloud-%x"`, sum[:12]))
	w.Header().Set("Cache-Control", "private, no-cache")

	http.ServeContent(w, r, readRes.Filename, readRes.ModTime, bytes.NewReader(readRes.Data))
	if elapsed := time.Since(startedAt); elapsed >= slowFileTransferThreshold {
		slog.Warn("[Files] cloud raw slow", "file", fileLabel, "bytes", fileSize, "relay", relay, "ms", elapsed.Milliseconds())
	}
	return true
}
