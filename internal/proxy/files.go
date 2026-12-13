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
	stdpath "path"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/e2ee"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/logx"
)

const slowFileTransferThreshold = 2 * time.Second

func diagnosticFileLabel(rawURI string) string {
	s := strings.TrimSpace(rawURI)
	if s == "" {
		return "(empty)"
	}
	if idx := strings.IndexAny(s, "?#"); idx >= 0 {
		s = s[:idx]
	}
	if unescaped, err := url.PathUnescape(s); err == nil && unescaped != "" {
		s = unescaped
	}
	base := filepath.Base(strings.ReplaceAll(s, `\`, "/"))
	if base == "" || base == "." || base == "/" {
		base = s
	}
	return sanitizeShortField(logx.SanitizeDiagnosticLine(base), 96)
}

var errAccessRestricted = errors.New("access to file is restricted")

// FileContentResult represents the structured response of file reading.
type FileContentResult struct {
	URI             string `json:"uri"`
	Filename        string `json:"filename"`
	Content         string `json:"content"`
	Summary         string `json:"summary,omitempty"`
	RequestFeedback bool   `json:"request_feedback,omitempty"`
	UserFacing      bool   `json:"user_facing,omitempty"`
	McpServerName   string `json:"mcp_server_name,omitempty"`
	McpToolName     string `json:"mcp_tool_name,omitempty"`
	McpToolInput    string `json:"mcp_tool_input,omitempty"`
	McpToolResult   string `json:"mcp_tool_result,omitempty"`
}

// ArtifactMetadata represents the JSON metadata file generated alongside artifacts.
type ArtifactMetadata struct {
	Summary         string `json:"summary"`
	RequestFeedback bool   `json:"requestFeedback"`
	UserFacing      *bool  `json:"userFacing"`
	UpdatedAt       string `json:"updatedAt"`
}

// IsUserFacing returns true unless UserFacing is explicitly set to false.
func (m *ArtifactMetadata) IsUserFacing() bool {
	if m == nil || m.UserFacing == nil {
		return true
	}
	return *m.UserFacing
}

const maxReadSizeBytes = 10 * 1024 * 1024 // 10MB limit

var trailingLineSuffixPattern = regexp.MustCompile(`(?i):L?\d+(?:[:-]L?\d+)?$`)

// stripTrailingLineSuffix removes trailing editor line/column locators such as
// ":123", ":123:45", ":123-456", or ":L10-L20" while preserving Windows drive letters.
func stripTrailingLineSuffix(s string) string {
	loc := trailingLineSuffixPattern.FindStringIndex(s)
	if loc == nil || loc[0] <= 0 {
		return s
	}
	prefix := s[:loc[0]]
	if len(prefix) == 1 && isWindowsDriveLetter(prefix[0]) {
		return s
	}
	return prefix
}

// stripURILocationSuffix strips URL fragment (#...) and query (?...) delimiters
// as well as any trailing editor line/column locator.
func stripURILocationSuffix(raw string, useLastHash bool) string {
	s := raw
	if useLastHash {
		if idx := strings.LastIndex(s, "#"); idx != -1 {
			s = s[:idx]
		}
	} else if idx := strings.Index(s, "#"); idx != -1 {
		s = s[:idx]
	}
	if idx := strings.Index(s, "?"); idx != -1 {
		s = s[:idx]
	}
	return stripTrailingLineSuffix(s)
}

func hasURILocationHint(raw string) bool {
	if strings.ContainsAny(raw, "#?") {
		return true
	}
	lower := strings.ToLower(raw)
	if strings.Contains(lower, "%23") || strings.Contains(lower, "%3f") {
		return true
	}
	return trailingLineSuffixPattern.MatchString(raw)
}

func isExistingReadableFile(p string) bool {
	if p == "" || !IsSafeReadableFilePath(p) {
		return false
	}
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir()
}

// ResolveLocalFilePath normalizes a URI, relative path, or artifact path to an absolute filesystem path.
// It also tolerates URL fragments (#L10-L20, #section), query strings (?v=1), and trailing editor
// line/column suffixes (:10, :10:5) without breaking real filenames that contain literal '#' or ':'.
func ResolveLocalFilePath(rawURI, cascadeID string) (string, error) {
	return resolveLocalFilePathWithWorkspaces(rawURI, cascadeID, nil)
}

func resolveLocalFilePathWithWorkspaces(rawURI, cascadeID string, workspaceDirs []string) (string, error) {
	raw := strings.TrimSpace(rawURI)
	exactPath, exactErr := resolveLocalFilePathExactWithWorkspaces(raw, cascadeID, workspaceDirs)
	if !hasURILocationHint(raw) {
		return exactPath, exactErr
	}
	// If the literal path already points to a readable file on disk (e.g. "Report #1.md"), preserve it.
	if exactErr == nil && isExistingReadableFile(exactPath) {
		return exactPath, nil
	}

	candidates := make([]string, 0, 4)
	addCandidate := func(c string) {
		c = strings.TrimSpace(c)
		if c == "" {
			return
		}
		for _, existing := range candidates {
			if existing == c {
				return
			}
		}
		candidates = append(candidates, c)
	}

	// 1. Primary: strip raw fragment/query before percent-unescaping so "%23" in filenames stays intact.
	primary := stripURILocationSuffix(raw, false)
	addCandidate(primary)
	// 2. Pre-unescaped filenames with literal '#' plus trailing fragment (e.g. "Report #1.md#L10-L20").
	if strings.Count(raw, "#") > 1 {
		addCandidate(stripURILocationSuffix(raw, true))
	}
	// 3. Double-encoded fragment/query fallback (e.g. "notes.md%23L10-L20").
	lowerRaw := strings.ToLower(raw)
	if strings.Contains(lowerRaw, "%23") || strings.Contains(lowerRaw, "%3f") {
		if unescaped, err := url.PathUnescape(raw); err == nil && unescaped != raw {
			addCandidate(stripURILocationSuffix(unescaped, false))
			if strings.Count(unescaped, "#") > 1 {
				addCandidate(stripURILocationSuffix(unescaped, true))
			}
		}
	}

	var (
		primaryPath string
		primaryErr  error
		hasPrimary  bool
	)
	for i, cand := range candidates {
		p, err := resolveLocalFilePathExactWithWorkspaces(cand, cascadeID, workspaceDirs)
		if i == 0 {
			primaryPath, primaryErr, hasPrimary = p, err, true
		}
		if err == nil && isExistingReadableFile(p) {
			return p, nil
		}
	}

	if hasPrimary {
		return primaryPath, primaryErr
	}
	return exactPath, exactErr
}

// isLeadingSlashRepoPath reports whether clean looks like a repo-root relative path
// such as "/AGENTS.md" or "/docs/guide.md" (single leading slash, not a UNC path or Windows drive).
func isLeadingSlashRepoPath(clean string) bool {
	if clean == "" || strings.HasPrefix(clean, "//") || strings.HasPrefix(clean, `\\`) {
		return false
	}
	if len(clean) >= 2 && isWindowsDriveLetter(clean[0]) && clean[1] == ':' {
		return false
	}
	return strings.HasPrefix(clean, "/") || strings.HasPrefix(clean, `\`)
}

// resolvePathUnderWorkspaces tries to locate an existing regular file at rel inside one of workspaceDirs.
// It rejects parent-directory traversal and enforces IsSafeReadableFilePath (including symlink escape checks).
// When matched is true, either path is an existing safe file or err is errAccessRestricted.
func resolvePathUnderWorkspaces(rel string, workspaceDirs []string) (string, error, bool) {
	if len(workspaceDirs) == 0 {
		return "", nil, false
	}
	cleaned := filepath.Clean(filepath.FromSlash(strings.TrimSpace(rel)))
	if cleaned == "" || cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", nil, false
	}

	checkCandidate := func(wsDir, sub string) (string, error, bool) {
		cand, err := joinUnder(wsDir, sub)
		if err != nil {
			return "", nil, false
		}
		if _, lErr := os.Lstat(cand); lErr != nil {
			return "", nil, false
		}
		if !IsSafeReadableFilePath(cand) {
			return "", errAccessRestricted, true
		}
		if fi, sErr := os.Stat(cand); sErr == nil && !fi.IsDir() {
			return cand, nil, true
		}
		return "", nil, false
	}

	for _, wsDir := range workspaceDirs {
		if p, err, ok := checkCandidate(wsDir, cleaned); ok {
			return p, err, true
		}
	}

	// Secondary fallback: tolerate a single leading "<workspace-folder-name>/" prefix
	// (e.g. "my-repo/AGENTS.md" when the conversation workspace is ".../my-repo").
	slashRel := filepath.ToSlash(cleaned)
	if idx := strings.IndexByte(slashRel, '/'); idx > 0 && idx+1 < len(slashRel) {
		head := slashRel[:idx]
		rest := slashRel[idx+1:]
		for _, wsDir := range workspaceDirs {
			wsBase := filepath.Base(filepath.Clean(wsDir))
			matchedBase := wsBase == head
			if !matchedBase && (runtime.GOOS == "darwin" || runtime.GOOS == "windows") {
				matchedBase = strings.EqualFold(wsBase, head)
			}
			if !matchedBase {
				continue
			}
			if p, err, ok := checkCandidate(wsDir, filepath.FromSlash(rest)); ok {
				return p, err, true
			}
		}
	}

	return "", nil, false
}

func resolveLocalFilePathExact(rawURI, cascadeID string) (string, error) {
	return resolveLocalFilePathExactWithWorkspaces(rawURI, cascadeID, nil)
}

func resolveLocalFilePathExactWithWorkspaces(rawURI, cascadeID string, workspaceDirs []string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("unable to determine user home directory: %w", err)
	}

	clean := strings.TrimSpace(rawURI)

	// URL unescape if needed (e.g. file:///path/with%20space)
	if unescaped, err := url.PathUnescape(clean); err == nil {
		clean = unescaped
	}

	// 1. Artifact static route: /static/artifacts/<cascadeId>/<filename>
	if strings.HasPrefix(clean, "/static/artifacts/") {
		sub := strings.TrimPrefix(clean, "/static/artifacts/")
		p, err := resolveAntigravityBrainPath(home, sub)
		if err != nil {
			return "", err
		}
		if !IsSafeReadableFilePath(p) {
			return "", errAccessRestricted
		}
		return p, nil
	}

	// 2. file:// protocol (including optional RFC 8089 localhost authority)
	clean = stripFileSchemePrefix(clean)
	if strings.Contains(clean, "%") {
		if unescaped, err := url.PathUnescape(clean); err == nil {
			clean = unescaped
		}
	}
	// Strip a single leading "/" or "\" before a Windows drive letter (e.g. "/D:/Projects/shot.png" -> "D:/Projects/shot.png"),
	// regardless of whether the client already stripped "file://" or percent-encoded the colon.
	clean = stripWindowsLeadingSlashForOS(runtime.GOOS, clean)

	// Expand leading "~/" or "~\" before brain/absolute path checks.
	if strings.HasPrefix(clean, "~/") || strings.HasPrefix(clean, "~\\") {
		clean = filepath.Join(home, clean[2:])
	}

	// 3. Antigravity brain path detection: only match genuine Antigravity data-dir brain paths
	//    (never hijack arbitrary project paths or $HOME paths merely containing "/brain/").
	if sub, flavor, ok := extractAntigravityBrainSubPath(home, clean); ok {
		var resolved string
		if !config.StrictAntigravityDataDirEnabled() {
			switch flavor {
			case "cli":
				if p, err := joinUnder(filepath.Join(home, ".gemini", "antigravity-cli", "brain"), sub); err != nil {
					return "", err
				} else if _, stErr := os.Stat(p); stErr == nil {
					resolved = p
				}
			case "desktop":
				if p, err := joinUnder(filepath.Join(home, ".gemini", "antigravity", "brain"), sub); err != nil {
					return "", err
				} else if _, stErr := os.Stat(p); stErr == nil {
					resolved = p
				}
			}
		}
		if resolved == "" {
			var err error
			resolved, err = resolveAntigravityBrainPath(home, sub)
			if err != nil {
				return "", err
			}
		}
		if !IsSafeReadableFilePath(resolved) {
			return "", errAccessRestricted
		}
		return resolved, nil
	}

	// 4. Bare filename like "implementation_plan.md", "walkthrough.md", or "AGENTS.md" with cascadeID
	if !strings.ContainsAny(clean, "/\\") && cascadeID != "" {
		planPath, err := resolveAntigravityBrainPath(home, filepath.Join(cascadeID, clean))
		if err != nil {
			return "", err
		}
		if _, stErr := os.Stat(planPath); stErr == nil {
			if !IsSafeReadableFilePath(planPath) {
				return "", errAccessRestricted
			}
			return planPath, nil
		}
		if wsPath, wsErr, matched := resolvePathUnderWorkspaces(clean, workspaceDirs); matched {
			return wsPath, wsErr
		}
		if !IsSafeReadableFilePath(planPath) {
			return "", errAccessRestricted
		}
		return planPath, nil
	}

	// 5. Absolute path on local filesystem
	if filepath.IsAbs(clean) {
		cleanPath := filepath.Clean(clean)
		if !IsSafeReadableFilePath(cleanPath) {
			// Support repo-root relative markdown links like "/AGENTS.md" or "file:///AGENTS.md"
			// ONLY when an existing safe file matches inside the conversation's workspace.
			if len(workspaceDirs) > 0 && isLeadingSlashRepoPath(clean) && !hasSensitiveDirComponent(cleanPath) {
				rel := strings.TrimLeft(cleanPath, "/\\")
				if wsPath, wsErr, matched := resolvePathUnderWorkspaces(rel, workspaceDirs); matched {
					return wsPath, wsErr
				}
			}
			return "", errAccessRestricted
		}
		if _, err := os.Stat(cleanPath); err == nil {
			return cleanPath, nil
		}
		if fallback, ok := resolveMovedInboxAttachment(home, cleanPath, cascadeID); ok {
			return fallback, nil
		}
		return cleanPath, nil
	}

	// 7. Relative path (including Windows rooted-without-drive links like "/AGENTS.md")
	if isLeadingSlashRepoPath(clean) {
		rel := strings.TrimLeft(clean, "/\\")
		if len(workspaceDirs) > 0 && !hasSensitiveDirComponent(clean) {
			if wsPath, wsErr, matched := resolvePathUnderWorkspaces(rel, workspaceDirs); matched {
				return wsPath, wsErr
			}
		}
		return "", errAccessRestricted
	}

	cleanedRel := filepath.Clean(filepath.FromSlash(clean))
	if cleanedRel == ".." || strings.HasPrefix(cleanedRel, ".."+string(filepath.Separator)) {
		return "", errAccessRestricted
	}

	var (
		brainPath string
		brainErr  error
	)
	if cascadeID != "" {
		brainPath, brainErr = resolveAntigravityBrainPath(home, filepath.Join(cascadeID, cleanedRel))
		if brainErr == nil {
			if _, err := os.Stat(brainPath); err == nil {
				if !IsSafeReadableFilePath(brainPath) {
					return "", errAccessRestricted
				}
				return brainPath, nil
			}
		}
	}

	if len(workspaceDirs) > 0 {
		if wsPath, wsErr, matched := resolvePathUnderWorkspaces(cleanedRel, workspaceDirs); matched {
			return wsPath, wsErr
		}
		cand, err := joinUnder(workspaceDirs[0], cleanedRel)
		if err != nil || !IsSafeReadableFilePath(cand) {
			return "", errAccessRestricted
		}
		return cand, nil
	}

	if cascadeID != "" {
		// Never resolve conversation-scoped relative paths against the gateway process CWD.
		if brainErr != nil || !IsSafeReadableFilePath(brainPath) {
			return "", errAccessRestricted
		}
		return brainPath, nil
	}

	cleanPath := filepath.Clean(clean)
	if !IsSafeReadableFilePath(cleanPath) {
		return "", errAccessRestricted
	}
	return cleanPath, nil
}

func shouldTryCascadeWorkspaceLookup(rawURI string, fastErr error) bool {
	clean := strings.TrimSpace(rawURI)
	if clean == "" {
		return false
	}
	if unescaped, err := url.PathUnescape(clean); err == nil {
		clean = unescaped
	}
	if strings.HasPrefix(clean, "/static/artifacts/") {
		return false
	}
	clean = stripFileSchemePrefix(clean)
	if strings.Contains(clean, "%") {
		if unescaped, err := url.PathUnescape(clean); err == nil {
			clean = unescaped
		}
	}
	clean = stripWindowsLeadingSlashForOS(runtime.GOOS, clean)
	if home, err := os.UserHomeDir(); err == nil {
		if _, _, isBrain := extractAntigravityBrainSubPath(home, clean); isBrain {
			return false
		}
	}
	if strings.HasPrefix(clean, "~/") || strings.HasPrefix(clean, `~\`) {
		if !errors.Is(fastErr, errAccessRestricted) || hasSensitiveDirComponent(clean) {
			return false
		}
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			expanded := filepath.Join(home, clean[2:])
			if hasSensitiveDirComponent(expanded) || hasSensitiveDirComponent(evalSymlinksExistingPrefix(expanded)) {
				return false
			}
		}
		return true
	}
	if !filepath.IsAbs(clean) {
		return true
	}
	return errors.Is(fastErr, errAccessRestricted) &&
		!hasSensitiveDirComponent(clean) &&
		!hasSensitiveDirComponent(evalSymlinksExistingPrefix(clean))
}

func hasSlashPathPrefix(path, prefix string) bool {
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.HasPrefix(strings.ToLower(path), strings.ToLower(prefix))
	}
	return strings.HasPrefix(path, prefix)
}

// extractAntigravityBrainSubPath reports whether clean explicitly targets an Antigravity
// brain artifact path (under an Antigravity data dir's brain/ directory), rather than an
// unrelated workspace or $HOME path that happens to contain "/brain/".
func extractAntigravityBrainSubPath(home, clean string) (sub string, flavor string, ok bool) {
	if clean == "" {
		return "", "", false
	}
	slashClean := filepath.ToSlash(clean)

	// 1. Match configured local Antigravity data-dir brain roots first (including custom
	//    MGY_ANTIGRAVITY_DATA_DIR / ANTIGRAVITY_APP_DATA_DIR and ~/.gemini/antigravity(-cli)).
	for _, base := range antigravityHomeCandidatesForHome(home) {
		brainBase := strings.TrimRight(filepath.ToSlash(filepath.Join(base, "brain")), "/") + "/"
		if hasSlashPathPrefix(slashClean, brainBase) {
			tail := slashClean[len(brainBase):]
			lowerBase := strings.ToLower(strings.TrimRight(filepath.ToSlash(base), "/"))
			switch {
			case strings.HasSuffix(lowerBase, "/.gemini/antigravity-cli"):
				flavor = "cli"
			case strings.HasSuffix(lowerBase, "/.gemini/antigravity"):
				flavor = "desktop"
			}
			return filepath.FromSlash(tail), flavor, true
		}
	}

	// 2. If clean is already under $HOME (or its symlink-resolved prefix), any genuine local
	//    Antigravity brain path was already matched above. Never hijack other $HOME paths
	//    (such as ~/work/robot/brain/readme.md or a sandboxed $HOME inside a brain directory).
	if home != "" {
		if isPathWithinHome(home, clean) {
			return "", "", false
		}
		if resolvedHome := evalSymlinksExistingPrefix(home); resolvedHome != "" && resolvedHome != home && isPathWithinHome(resolvedHome, clean) {
			return "", "", false
		}
	}

	// 3. Cross-user / cross-machine Antigravity brain paths (e.g. "/Users/other/.gemini/antigravity/brain/<sub...>")
	//    or explicit Antigravity-relative brain paths (".gemini/antigravity/brain/<sub...>").
	lowerSlash := strings.ToLower(slashClean)
	for _, marker := range []struct {
		prefix string
		flavor string
	}{
		{"/.gemini/antigravity-cli/brain/", "cli"},
		{"/.gemini/antigravity/brain/", "desktop"},
	} {
		if idx := strings.LastIndex(lowerSlash, marker.prefix); idx != -1 {
			return filepath.FromSlash(slashClean[idx+len(marker.prefix):]), marker.flavor, true
		}
	}
	for _, marker := range []struct {
		prefix string
		flavor string
	}{
		{".gemini/antigravity-cli/brain/", "cli"},
		{".gemini/antigravity/brain/", "desktop"},
	} {
		if strings.HasPrefix(lowerSlash, marker.prefix) {
			return filepath.FromSlash(slashClean[len(marker.prefix):]), marker.flavor, true
		}
	}

	// 4. Bare relative "brain/<sub...>" only when it explicitly exists under an Antigravity
	//    app data dir, so legitimate workspace paths like "brain/readme.md" are never hijacked.
	if strings.HasPrefix(lowerSlash, "brain/") {
		tail := filepath.FromSlash(slashClean[len("brain/"):])
		if p, err := resolveAntigravityBrainPath(home, tail); err == nil {
			if _, stErr := os.Stat(p); stErr == nil {
				return tail, "", true
			}
		}
	}

	return "", "", false
}

// resolveCascadeWorkspaceDirs returns validated local workspace directories associated with cascadeID
// so relative or repo-root markdown links (e.g. "AGENTS.md", "./AGENTS.md", "/AGENTS.md") resolve
// against the conversation's own workspace rather than the gateway process CWD.
func (p *Proxy) resolveCascadeWorkspaceDirs(ctx context.Context, cascadeID string) []string {
	cid := strings.TrimSpace(cascadeID)
	if p == nil || cid == "" {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}

	var rawURIs []string
	seenRaw := make(map[string]struct{})
	appendRaw := func(uris []string) {
		for _, u := range uris {
			u = strings.TrimSpace(u)
			if u == "" || isRemoteURI(u) {
				continue
			}
			if _, dup := seenRaw[u]; dup {
				continue
			}
			seenRaw[u] = struct{}{}
			rawURIs = append(rawURIs, u)
		}
	}

	port, token := p.ActiveUpstream()
	if port > 0 {
		lookupCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		if body, err := p.fetchAllTrajectoriesRaw(lookupCtx, port, token); err == nil {
			appendRaw(workspaceURIsFromSummaries(body, cid))
		}
		cancel()

		defaultTrajCache.trajCacheMu.RLock()
		if entry, ok := defaultTrajCache.trajCache[cid]; ok && entry != nil && entry.port == port && entry.data != nil {
			appendRaw(entry.data.Trajectory.WorkspaceUris)
		}
		defaultTrajCache.trajCacheMu.RUnlock()
	}

	if len(rawURIs) == 0 && cascadeIDRe.MatchString(cid) {
		appendRaw(lookupLocalCascadeWorkspaceURIs(ctx, cid))
	}

	if len(rawURIs) == 0 {
		return nil
	}

	if !hasExplicitAllowedWorkspaceRoots() {
		syncDiscoveredWorkspaceRoots(rawURIs)
	}

	dirs := make([]string, 0, len(rawURIs))
	seenDirs := make(map[string]struct{}, len(rawURIs))
	for _, raw := range rawURIs {
		for _, localDir := range expandWorkspaceRootCandidates(raw) {
			if localDir == "" || !filepath.IsAbs(localDir) || isDriveRoot(localDir) {
				continue
			}
			resolvedDir := evalSymlinksExistingPrefix(filepath.Clean(localDir))
			if !IsSafeFilePath(resolvedDir) {
				continue
			}
			fi, err := os.Stat(resolvedDir)
			if err != nil || !fi.IsDir() {
				continue
			}
			key := resolvedDir
			if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
				key = strings.ToLower(key)
			}
			if _, dup := seenDirs[key]; dup {
				continue
			}
			seenDirs[key] = struct{}{}
			dirs = append(dirs, resolvedDir)
		}
	}
	return dirs
}

func (p *Proxy) resolveFilePathForRequest(ctx context.Context, rawURI, cascadeID string) (string, error) {
	filePath, err := resolveLocalFilePathWithWorkspaces(rawURI, cascadeID, nil)
	if err == nil && isExistingReadableFile(filePath) {
		return filePath, nil
	}
	if p == nil || strings.TrimSpace(cascadeID) == "" || !shouldTryCascadeWorkspaceLookup(rawURI, err) {
		return filePath, err
	}
	wsDirs := p.resolveCascadeWorkspaceDirs(ctx, cascadeID)
	if len(wsDirs) == 0 {
		return filePath, err
	}
	return resolveLocalFilePathWithWorkspaces(rawURI, cascadeID, wsDirs)
}

func isWindowsDriveLetter(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// stripFileSchemePrefix removes a leading "file://" scheme (case-insensitive) and, per RFC 8089,
// strips an optional "localhost" authority when immediately followed by a path separator
// (e.g. "file://localhost/Users/a/b.mp4" -> "/Users/a/b.mp4",
// "file://localhost/D:/a.mp4" -> "/D:/a.mp4").
func stripFileSchemePrefix(p string) string {
	const scheme = "file://"
	if len(p) < len(scheme) || !strings.EqualFold(p[:len(scheme)], scheme) {
		return p
	}
	rest := p[len(scheme):]
	const host = "localhost"
	if len(rest) > len(host) &&
		strings.EqualFold(rest[:len(host)], host) &&
		(rest[len(host)] == '/' || rest[len(host)] == '\\') {
		rest = rest[len(host):]
	}
	return rest
}

// stripWindowsLeadingSlashForOS removes a single leading "/" or "\" before a Windows drive
// letter (e.g. "/D:/Projects/shot.png" -> "D:/Projects/shot.png") on Windows.
// Mobile/Web clients frequently strip "file://" from RFC 8089 "file:///D:/..." URIs before
// calling /api/v1/files/raw, leaving a leading slash that Go's filepath.IsAbs rejects on Windows.
func stripWindowsLeadingSlashForOS(goos, p string) string {
	if goos == "windows" && len(p) > 2 && (p[0] == '/' || p[0] == '\\') && isWindowsDriveLetter(p[1]) && p[2] == ':' {
		return p[1:]
	}
	return p
}

// resolveMovedInboxAttachment locates an Inbox attachment that Antigravity moved into
// ~/.gemini/antigravity/brain/<cascadeID>/.user_uploaded/<id16>-<name>.
func resolveMovedInboxAttachment(home, cleanPath, cascadeID string) (string, bool) {
	slashPath := filepath.ToSlash(cleanPath)
	inboxDir, err := AttachmentInboxDir()
	isInboxPath := strings.Contains(slashPath, "/Multigravity/Inbox/") ||
		(err == nil && inboxDir != "" && strings.HasPrefix(cleanPath, filepath.Clean(inboxDir)+string(filepath.Separator)))
	if !isInboxPath {
		return "", false
	}

	base := filepath.Base(cleanPath)
	if base == "" || base == "." || base == ".." {
		return "", false
	}

	for _, agRoot := range antigravityHomeCandidatesForHome(home) {
		brainRoot := filepath.Join(agRoot, "brain")

		if cascadeID != "" {
			candidate, err := joinUnder(brainRoot, filepath.Join(cascadeID, ".user_uploaded", base))
			if err == nil {
				if st, err := os.Stat(candidate); err == nil && st.Mode().IsRegular() && IsSafeReadableFilePath(candidate) {
					return candidate, true
				}
			}
		}

		// Fallback across brain sessions when base carries the unique 16-hex content prefix.
		if len(base) > attachmentIDLen+1 && base[attachmentIDLen] == '-' && attachmentIDPattern.MatchString(base[:attachmentIDLen]) {
			entries, err := os.ReadDir(brainRoot)
			if err == nil {
				for _, e := range entries {
					if !e.IsDir() {
						continue
					}
					candidate, err := joinUnder(brainRoot, filepath.Join(e.Name(), ".user_uploaded", base))
					if err != nil {
						continue
					}
					if st, err := os.Stat(candidate); err == nil && st.Mode().IsRegular() && IsSafeReadableFilePath(candidate) {
						return candidate, true
					}
				}
			}
		}
	}
	return "", false
}

func joinUnder(root, extra string) (string, error) {
	root = filepath.Clean(root)
	cleaned := filepath.Clean(extra)
	if cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path escapes allowlisted root")
	}
	full := filepath.Join(root, cleaned)
	rel, err := filepath.Rel(root, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path escapes allowlisted root")
	}
	return full, nil
}

const autoWorkspaceRootsTTL = 2 * time.Second

var (
	workspaceRootsMu         sync.RWMutex
	workspaceRootsHome       string
	workspaceRootsExtra      string
	workspaceRootsEnvKey     string
	workspaceRootsDiscVer    uint64
	workspaceRootsSeq        uint64
	workspaceRootsAt         time.Time
	workspaceRoots           []string
	readableRootsTmpDir      string
	readableRootsSeq         uint64
	readableFileRoots        []string
	discoveredRootsEnvKey    string
	discoveredRootsVersion   uint64
	discoveredWorkspaceRoots []string
)

// sensitiveDirSubstrings lists lower-cased directory substrings blocked from file and workspace access.
var sensitiveDirSubstrings = []string{
	"/.ssh/", "/.gnupg/", "/.aws/", "/.docker/", "/library/keychains/",
	"/library/application support/",
	"/library/cookies/", "/library/safari/", "/library/mail/",
	"/library/messages/", "/library/containers/", "/library/group containers/",
	"/.kube/", "/.config/gcloud/", "/gcloud/",
	"/.multigravity/",
	"/.antigravity-mobile/",
	"/.antigravity_cockpit/", "/.cockpit-tools/", "/.hal9000/",
	"/.claude/", "/.codex/", "/.cursor/",
	"/.acme.sh/", "/.lego/", "/.certbot/",
	"/.config/gh/", "/.config/hub/", "/.config/rclone/", "/.config/op/", "/.config/doctl/",
	"/.config/google-chrome/", "/.config/chromium/", "/.config/bravesoftware/", "/.mozilla/",
	"/.azure/", "/.oci/", "/.terraform.d/", "/.password-store/", "/.local/share/keyrings/",
	"/.cargo/", "/.gem/", "/.m2/", "/.gradle/", "/.config/pip/",
	// Antigravity internal session connection & presence lock directories (contain LS port & CSRF token).
	"/.gemini/antigravity/daemon/", "/.gemini/antigravity/presence/",
	"/.gemini/antigravity-cli/daemon/", "/.gemini/antigravity-cli/presence/",
}

func hasSensitiveDirComponent(resolved string) bool {
	// Lower-cased: macOS/Windows file systems are case-insensitive, so ~/.AWS must match /.aws/.
	slashPath := strings.ToLower(strings.ReplaceAll(filepath.ToSlash(resolved), `\`, "/"))
	for _, sd := range sensitiveDirSubstrings {
		if strings.Contains(slashPath, sd) || strings.HasSuffix(slashPath, strings.TrimSuffix(sd, "/")) {
			return true
		}
	}
	return false
}

func hasPathPrefixForOS(goos, path, prefix, sep string) bool {
	if goos == "windows" || goos == "darwin" {
		lp := strings.ToLower(path)
		lpre := strings.ToLower(prefix)
		return strings.HasPrefix(lp, lpre) || lp+sep == lpre
	}
	return strings.HasPrefix(path, prefix) || path+sep == prefix
}

var listWindowsNonSystemDrivesFn = defaultListWindowsNonSystemDrives

// windowsSystemDriveLetter returns the uppercase Windows OS drive letter (preferring
// SystemDrive, then home's drive letter, falling back to 'C').
func windowsSystemDriveLetter(home string) byte {
	for _, cand := range []string{strings.TrimSpace(os.Getenv("SystemDrive")), strings.TrimSpace(home)} {
		if len(cand) >= 2 && isWindowsDriveLetter(cand[0]) && cand[1] == ':' {
			b := cand[0]
			if b >= 'a' && b <= 'z' {
				b = b - 'a' + 'A'
			}
			return b
		}
	}
	return 'C'
}

// isWindowsDriveRootPath reports whether p is a Windows drive root such as "D:", "D:\", or "D:/".
// Unlike isDriveRoot, it returns false for Unix "/" or empty/dot paths.
func isWindowsDriveRootPath(p string) bool {
	trimmed := strings.TrimSpace(p)
	stripped := strings.TrimRight(trimmed, "/\\")
	return len(stripped) == 2 && isWindowsDriveLetter(stripped[0]) && stripped[1] == ':'
}

// normalizeWindowsDriveRoot returns canonical uppercase "X:\" for a Windows drive root path,
// or "" when p is not a Windows drive root.
func normalizeWindowsDriveRoot(p string) string {
	if !isWindowsDriveRootPath(p) {
		return ""
	}
	trimmed := strings.TrimSpace(p)
	letter := trimmed[0]
	if letter >= 'a' && letter <= 'z' {
		letter = letter - 'a' + 'A'
	}
	return string([]byte{letter, ':', '\\'})
}

// isAllowedBrowsableDriveRootForOS reports whether resolved is a Windows drive root (e.g. D:\)
// permitted by roots (via default non-system drive discovery or explicit ALLOWED_WORKSPACE_ROOTS).
// Unix "/" and unallowlisted Windows system drives (e.g. C:\) always return false.
func isAllowedBrowsableDriveRootForOS(goos, resolved string, roots []string) bool {
	if goos != "windows" || !isWindowsDriveRootPath(resolved) {
		return false
	}
	norm := normalizeWindowsDriveRoot(resolved)
	if norm == "" {
		return false
	}
	for _, root := range roots {
		if strings.EqualFold(normalizeWindowsDriveRoot(root), norm) {
			return true
		}
	}
	return false
}

// isBrowsableDirAllowed reports whether p may be navigated to in the local directory browser
// (or used as a parent directory for mkdir/clone). Regular directories must satisfy IsSafeFilePath;
// Windows drive roots (e.g. D:\) are additionally allowed when permitted by AllowedWorkspaceRoots.
func isBrowsableDirAllowed(p string) bool {
	if !IsSafeFilePath(p) {
		return false
	}
	if isDriveRoot(p) {
		return isAllowedBrowsableDriveRootForOS(runtime.GOOS, p, AllowedWorkspaceRoots())
	}
	return true
}

// isBlockedWindowsSystemPath blocks Windows OS, recycle-bin, volume-metadata, and program
// installation directories at the root of any drive letter (e.g. C:\Windows, D:\Program Files,
// D:\$RECYCLE.BIN, D:\System Volume Information), while leaving nested project folders such as
// D:\Projects\app\windows untouched.
func isBlockedWindowsSystemPath(resolved string) bool {
	slash := strings.ToLower(strings.TrimRight(strings.ReplaceAll(filepath.ToSlash(resolved), `\`, "/"), "/"))
	if len(slash) < 3 || !isWindowsDriveLetter(slash[0]) || slash[1] != ':' {
		return false
	}
	rest := slash[2:]
	if rest == "" {
		return false
	}
	for _, blocked := range []string{
		"/windows",
		"/programdata",
		"/program files",
		"/program files (x86)",
		"/$recycle.bin",
		"/system volume information",
		"/recovery",
		"/config.msi",
		"/msocache",
		"/perflogs",
		"/$winreagent",
		"/boot",
		"/efi",
		"/pagefile.sys",
		"/hiberfil.sys",
		"/swapfile.sys",
	} {
		if rest == blocked || strings.HasPrefix(rest, blocked+"/") {
			return true
		}
	}
	return false
}

func hasExplicitAllowedWorkspaceRoots() bool {
	return strings.TrimSpace(os.Getenv("MULTIGRAVITY_ALLOWED_WORKSPACE_ROOTS")) != "" ||
		strings.TrimSpace(os.Getenv("ALLOWED_WORKSPACE_ROOTS")) != ""
}

func currentWorkspaceRootsEnvKey(home string) string {
	strictFlag := "0"
	if config.StrictAntigravityDataDirEnabled() {
		strictFlag = "1"
	}
	return home + "|" + os.Getenv("APPDATA") + "|" + os.Getenv("ANTIGRAVITY_APP_DATA_DIR") + "|" +
		os.Getenv("SystemDrive") + "|" + config.ExplicitAntigravityDataDir() + "|" + strictFlag
}

// isBlockedAutoWorkspaceRoot rejects system roots, broad OS directories, temp roots,
// and sensitive credential directories from ever being auto-added via project discovery.
func isBlockedAutoWorkspaceRoot(resolved string) bool {
	if resolved == "" || strings.ContainsRune(resolved, 0) || strings.HasPrefix(resolved, "-") {
		return true
	}
	if isDriveRoot(resolved) {
		return true
	}
	if hasSensitiveDirComponent(resolved) || isBlockedWindowsSystemPath(resolved) {
		return true
	}
	slash := strings.ToLower(strings.TrimRight(strings.ReplaceAll(filepath.ToSlash(resolved), `\`, "/"), "/"))
	if slash == "" {
		return true
	}
	for _, sysPrefix := range []string{
		"/etc", "/private/etc", "/system", "/proc", "/sys", "/dev",
	} {
		if slash == sysPrefix || strings.HasPrefix(slash, sysPrefix+"/") {
			return true
		}
	}
	if len(slash) >= 3 && isWindowsDriveLetter(slash[0]) && slash[1] == ':' && slash[2:] == "/users" {
		return true
	}
	switch slash {
	case "/var", "/private/var", "/tmp", "/private/tmp", "/usr", "/bin", "/sbin",
		"/library", "/volumes", "/mnt", "/media", "/opt", "/users", "/home":
		return true
	}
	if tmpDir := strings.TrimSpace(os.TempDir()); tmpDir != "" {
		cleanTmp := strings.ToLower(strings.TrimRight(filepath.ToSlash(filepath.Clean(tmpDir)), "/"))
		resolvedTmp := strings.ToLower(strings.TrimRight(filepath.ToSlash(evalSymlinksExistingPrefix(tmpDir)), "/"))
		if slash == cleanTmp || slash == resolvedTmp {
			return true
		}
	}
	if slash == "/root" {
		if home, err := os.UserHomeDir(); err != nil || strings.ToLower(strings.TrimRight(filepath.ToSlash(filepath.Clean(home)), "/")) != "/root" {
			return true
		}
	}
	return false
}

func normalizeAutoWorkspaceRoot(raw string) string {
	p := strings.TrimSpace(raw)
	if p == "" || strings.ContainsRune(p, 0) || isRemoteURI(p) {
		return ""
	}
	if strings.HasPrefix(p, "file://") {
		p = uriToPath(p)
	}
	p = strings.TrimSpace(p)
	if p == "" || !filepath.IsAbs(p) {
		return ""
	}
	clean := filepath.Clean(p)
	if isDriveRoot(clean) {
		return ""
	}
	resolved := evalSymlinksExistingPrefix(clean)
	if isBlockedAutoWorkspaceRoot(resolved) {
		return ""
	}
	fi, err := os.Stat(resolved)
	if err != nil || !fi.IsDir() {
		return ""
	}
	return resolved
}

// syncDiscoveredWorkspaceRoots records local project directories discovered from
// Antigravity's official project sources (ReadProjects RPC, state.vscdb, trajectories)
// so workspaces outside $HOME (e.g. D:\ on Windows or /Volumes on macOS) work seamlessly.
func syncDiscoveredWorkspaceRoots(rawPaths []string) {
	if len(rawPaths) == 0 {
		return
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return
	}
	envKey := currentWorkspaceRootsEnvKey(home)

	var valid []string
	for _, raw := range rawPaths {
		for _, cand := range expandWorkspaceRootCandidates(raw) {
			if resolved := normalizeAutoWorkspaceRoot(cand); resolved != "" {
				valid = append(valid, resolved)
			}
		}
	}
	if len(valid) == 0 {
		return
	}

	workspaceRootsMu.Lock()
	defer workspaceRootsMu.Unlock()

	if discoveredRootsEnvKey != envKey {
		discoveredRootsEnvKey = envKey
		discoveredWorkspaceRoots = nil
	}
	added := false
	for _, v := range valid {
		exists := false
		for _, cur := range discoveredWorkspaceRoots {
			if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
				if strings.EqualFold(cur, v) {
					exists = true
					break
				}
			} else if cur == v {
				exists = true
				break
			}
		}
		if !exists {
			discoveredWorkspaceRoots = append(discoveredWorkspaceRoots, v)
			added = true
		}
	}
	if added {
		discoveredRootsVersion++
		workspaceRootsAt = time.Time{}
	}
}

func invalidateWorkspaceRootsCache() {
	workspaceRootsMu.Lock()
	discoveredRootsVersion++
	workspaceRootsAt = time.Time{}
	workspaceRootsMu.Unlock()
}

// evalSymlinksExistingPrefix resolves symlinks along the longest existing ancestor prefix of p,
// re-attaching any not-yet-created trailing path segments cleanly. This prevents parent-directory
// symlink escapes even before a new file or subdirectory is created.
func evalSymlinksExistingPrefix(p string) string {
	resolved, _ := evalSymlinksExistingPrefixChecked(p)
	if resolved != "" {
		return resolved
	}
	clean := filepath.Clean(p)
	if abs, err := filepath.Abs(clean); err == nil {
		return abs
	}
	return clean
}

// evalSymlinksExistingPrefixChecked behaves like evalSymlinksExistingPrefix, but returns ok=false
// (fail-closed) when p or any existing ancestor component is an unresolvable/dangling symlink.
func evalSymlinksExistingPrefixChecked(p string) (string, bool) {
	clean := filepath.Clean(p)
	if abs, err := filepath.Abs(clean); err == nil {
		clean = abs
	}
	if resolved, err := filepath.EvalSymlinks(clean); err == nil {
		return resolved, true
	}
	cur := clean
	var tail []string
	for {
		if fi, lerr := os.Lstat(cur); lerr == nil && fi.Mode()&os.ModeSymlink != 0 {
			return "", false
		}
		parent := filepath.Dir(cur)
		base := filepath.Base(cur)
		if parent == cur {
			break
		}
		tail = append(tail, base)
		cur = parent
		if resolvedAnc, err := filepath.EvalSymlinks(cur); err == nil {
			out := resolvedAnc
			for i := len(tail) - 1; i >= 0; i-- {
				out = filepath.Join(out, tail[i])
			}
			return out, true
		}
	}
	return clean, true
}

func appendNormalizedRootPrefix(dst []string, raw string) []string {
	sep := string(filepath.Separator)
	clean := filepath.Clean(raw)
	if abs, err := filepath.Abs(clean); err == nil {
		clean = abs
	}
	add := func(candidate string) {
		p := candidate
		if !strings.HasSuffix(p, sep) {
			p += sep
		}
		for _, existing := range dst {
			if hasPathPrefixForOS(runtime.GOOS, candidate, existing, sep) {
				return
			}
		}
		dst = append(dst, p)
	}
	add(clean)
	if resolved := evalSymlinksExistingPrefix(clean); resolved != "" && resolved != clean {
		add(resolved)
	}
	return dst
}

// AllowedWorkspaceRoots returns directory prefixes that may be served via the file APIs.
// ~/.gemini/antigravity is always included. If ALLOWED_WORKSPACE_ROOTS is set,
// those roots replace the default. Otherwise the paired computer's home directory
// plus Antigravity-registered local workspace roots (e.g. projects on D:\, /Volumes, /data)
// are allowed; IsSafeFilePath still rejects credential stores and secret filenames.
func AllowedWorkspaceRoots() []string {
	roots, _ := allowedWorkspaceRootsWithSeq()
	return roots
}

func allowedWorkspaceRootsWithSeq() ([]string, uint64) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil, 0
	}
	extra := strings.TrimSpace(os.Getenv("MULTIGRAVITY_ALLOWED_WORKSPACE_ROOTS"))
	if extra == "" {
		extra = strings.TrimSpace(os.Getenv("ALLOWED_WORKSPACE_ROOTS"))
	}
	envKey := currentWorkspaceRootsEnvKey(home)

	workspaceRootsMu.RLock()
	if workspaceRoots != nil && workspaceRootsHome == home && workspaceRootsExtra == extra && workspaceRootsEnvKey == envKey {
		if extra != "" || (workspaceRootsDiscVer == discoveredRootsVersion &&
			time.Since(workspaceRootsAt) < autoWorkspaceRootsTTL) {
			cached := workspaceRoots
			seq := workspaceRootsSeq
			workspaceRootsMu.RUnlock()
			return cached, seq
		}
	}
	var discoveredSnapshot []string
	var discVer uint64
	if extra == "" {
		discVer = discoveredRootsVersion
		if discoveredRootsEnvKey == envKey && len(discoveredWorkspaceRoots) > 0 {
			discoveredSnapshot = make([]string, len(discoveredWorkspaceRoots))
			copy(discoveredSnapshot, discoveredWorkspaceRoots)
		}
	}
	workspaceRootsMu.RUnlock()

	var roots []string
	explicitAG := config.ExplicitAntigravityDataDir()
	if config.StrictAntigravityDataDirEnabled() {
		if explicitAG != "" {
			roots = appendNormalizedRootPrefix(roots, explicitAG)
		}
	} else {
		roots = appendNormalizedRootPrefix(roots, filepath.Join(home, ".gemini", "antigravity"))
		roots = appendNormalizedRootPrefix(roots, filepath.Join(home, ".gemini", "antigravity-cli"))
		if explicitAG != "" {
			roots = appendNormalizedRootPrefix(roots, explicitAG)
		}
	}
	if extra != "" {
		for _, raw := range filepath.SplitList(extra) {
			raw = strings.TrimSpace(raw)
			if raw == "" {
				continue
			}
			if raw == "~" {
				raw = home
			} else if strings.HasPrefix(raw, "~/") || strings.HasPrefix(raw, "~\\") {
				raw = filepath.Join(home, raw[2:])
			}
			roots = appendNormalizedRootPrefix(roots, raw)
		}
	} else {
		roots = appendNormalizedRootPrefix(roots, home)
		// On Windows (default mode), automatically include accessible non-system drives
		// (e.g. D:\, E:\) so users can browse, create directories, clone, and register
		// workspaces outside C:\Users\<user>. Drive roots themselves remain rejected as
		// workspaces by validateWorkspaceDir, while Windows OS & sensitive paths remain blocked.
		for _, driveRoot := range listWindowsNonSystemDrivesFn(home) {
			if strings.TrimSpace(driveRoot) != "" {
				roots = appendNormalizedRootPrefix(roots, driveRoot)
			}
		}
		// Automatically include local directories registered as Antigravity projects
		// (outside $HOME, such as Windows D:\, macOS /Volumes, Linux /data, or symlinks).
		for _, raw := range fetchAutoWorkspaceRootsFromGeminiConfig() {
			if resolved := normalizeAutoWorkspaceRoot(raw); resolved != "" {
				roots = appendNormalizedRootPrefix(roots, resolved)
			}
		}
		for _, raw := range fetchAutoWorkspaceRootsFromWorkspaceStorage() {
			if resolved := normalizeAutoWorkspaceRoot(raw); resolved != "" {
				roots = appendNormalizedRootPrefix(roots, resolved)
			}
		}
		for _, raw := range discoveredSnapshot {
			if resolved := normalizeAutoWorkspaceRoot(raw); resolved != "" {
				roots = appendNormalizedRootPrefix(roots, resolved)
			}
		}
	}

	workspaceRootsMu.Lock()
	workspaceRootsHome = home
	workspaceRootsExtra = extra
	workspaceRootsEnvKey = envKey
	workspaceRootsDiscVer = discVer
	workspaceRootsAt = time.Now()
	workspaceRootsSeq++
	seq := workspaceRootsSeq
	workspaceRoots = roots
	readableRootsTmpDir = ""
	readableRootsSeq = 0
	readableFileRoots = nil
	workspaceRootsMu.Unlock()
	return roots, seq
}

// AllowedReadableFileRoots returns directory prefixes that may be served read-only
// via file preview/download endpoints (/api/v1/files/raw, /api/v1/files/content, etc.).
// It always includes AllowedWorkspaceRoots(). When ALLOWED_WORKSPACE_ROOTS is unset
// (default paired-computer mode), system temporary directories (os.TempDir() and /tmp
// on Unix) are also included so agent-generated temporary media/artifacts can be previewed
// or downloaded without exposing temp directories as writable workspace roots.
func AllowedReadableFileRoots() []string {
	wsRoots, wsSeq := allowedWorkspaceRootsWithSeq()
	if len(wsRoots) == 0 {
		return nil
	}
	extra := strings.TrimSpace(os.Getenv("MULTIGRAVITY_ALLOWED_WORKSPACE_ROOTS"))
	if extra == "" {
		extra = strings.TrimSpace(os.Getenv("ALLOWED_WORKSPACE_ROOTS"))
	}
	if extra != "" {
		return wsRoots
	}

	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return wsRoots
	}
	tmpDir := strings.TrimSpace(os.TempDir())

	workspaceRootsMu.RLock()
	if readableFileRoots != nil && workspaceRootsHome == home && workspaceRootsExtra == extra && readableRootsTmpDir == tmpDir && readableRootsSeq == wsSeq {
		cached := readableFileRoots
		workspaceRootsMu.RUnlock()
		return cached
	}
	workspaceRootsMu.RUnlock()

	roots := make([]string, len(wsRoots))
	copy(roots, wsRoots)
	if tmpDir != "" {
		cleanTmp := filepath.Clean(tmpDir)
		resolvedTmp := evalSymlinksExistingPrefix(cleanTmp)
		if !isDriveRoot(cleanTmp) && !isDriveRoot(resolvedTmp) {
			roots = appendNormalizedRootPrefix(roots, cleanTmp)
		}
	}
	if runtime.GOOS != "windows" {
		roots = appendNormalizedRootPrefix(roots, "/tmp")
	}

	workspaceRootsMu.Lock()
	if workspaceRootsHome == home && workspaceRootsExtra == extra && workspaceRootsSeq == wsSeq {
		readableRootsTmpDir = tmpDir
		readableRootsSeq = wsSeq
		readableFileRoots = roots
	}
	workspaceRootsMu.Unlock()
	return roots
}

func resetWorkspaceRootsForTest() {
	workspaceRootsMu.Lock()
	workspaceRootsHome = ""
	workspaceRootsExtra = ""
	workspaceRootsEnvKey = ""
	workspaceRootsDiscVer = 0
	workspaceRootsSeq = 0
	workspaceRootsAt = time.Time{}
	workspaceRoots = nil
	readableRootsTmpDir = ""
	readableRootsSeq = 0
	readableFileRoots = nil
	discoveredRootsEnvKey = ""
	discoveredRootsVersion = 0
	discoveredWorkspaceRoots = nil
	workspaceRootsMu.Unlock()
	invalidateGeminiConfigCaches()
}

// IsSafeFilePath validates that the resolved path is within an allowed workspace directory
// and is not a credential or secret file. Default allowlist is the user's home
// (agent-generated PPTX/PDF/HTML/images live on Desktop, Downloads, Websites, etc.).
func IsSafeFilePath(path string) bool {
	return isSafePathUnderRootsWithOptions(path, AllowedWorkspaceRoots(), true)
}

// IsSafeReadableFilePath validates that the resolved path is within an allowed read-only
// directory (AllowedReadableFileRoots, including system temp directories in default mode)
// and is not a credential or secret file.
func IsSafeReadableFilePath(path string) bool {
	return isSafePathUnderRootsWithOptions(path, AllowedReadableFileRoots(), false)
}

// isWindowsDriveRelativePath reports whether p is a Windows drive-relative rooted path (starts
// with a single '/' or '\' without a drive letter or UNC '\\' / '//' prefix). On Windows,
// filepath.Abs anchors such paths (e.g. /etc/passwd or /./etc/passwd) to the current working
// drive, which would otherwise satisfy a non-system-drive allowlist.
func isWindowsDriveRelativePath(p, goos string) bool {
	if goos != "windows" {
		return false
	}
	trimmed := strings.TrimSpace(p)
	if trimmed == "" {
		return false
	}
	if trimmed[0] != '/' && trimmed[0] != '\\' {
		return false
	}
	if strings.HasPrefix(trimmed, `\\`) || strings.HasPrefix(trimmed, "//") {
		return false
	}
	return true
}

func systemTempDirPrefixes() []string {
	tmpDir := strings.TrimSpace(os.TempDir())
	if tmpDir == "" {
		return nil
	}
	clean := filepath.Clean(tmpDir)
	out := []string{clean}
	if resolved := evalSymlinksExistingPrefix(clean); resolved != "" {
		resolvedClean := filepath.Clean(resolved)
		if !strings.EqualFold(resolvedClean, clean) {
			out = append(out, resolvedClean)
		}
	}
	return out
}

// isPathUnderDirForOS reports whether p is dir itself or lives beneath dir, matching on full
// directory boundaries so sibling folders such as "...\Temp2" never match "...\Temp".
func isPathUnderDirForOS(goos, p, dir string) bool {
	pTrim := strings.TrimSpace(p)
	dTrim := strings.TrimSpace(dir)
	if pTrim == "" || dTrim == "" {
		return false
	}
	var normP, normD, sep string
	if goos == "windows" {
		sep = `\`
		normP = strings.ReplaceAll(pTrim, "/", `\`)
		normD = strings.ReplaceAll(dTrim, "/", `\`)
	} else {
		sep = "/"
		normP = stdpath.Clean(strings.ReplaceAll(pTrim, `\`, "/"))
		normD = stdpath.Clean(strings.ReplaceAll(dTrim, `\`, "/"))
	}
	if len(normD) > 1 && !(goos == "windows" && len(normD) == 3 && isWindowsDriveLetter(normD[0]) && normD[1] == ':' && normD[2] == '\\') {
		normD = strings.TrimRight(normD, sep)
	}
	if normD == "" {
		return false
	}
	if !strings.HasSuffix(normD, sep) {
		normD += sep
	}
	return hasPathPrefixForOS(goos, normP, normD, sep)
}

// relativeSlashPathUnderDirForOS returns target's forward-slash relative path strictly beneath root,
// matching directory components case-insensitively on macOS and Windows.
func relativeSlashPathUnderDirForOS(goos, root, target string) (string, bool) {
	if !isPathUnderDirForOS(goos, target, root) {
		return "", false
	}
	var normRoot, normTarget string
	if goos == "windows" {
		normRoot = strings.ReplaceAll(strings.TrimSpace(root), `\`, "/")
		normTarget = strings.ReplaceAll(strings.TrimSpace(target), `\`, "/")
	} else {
		normRoot = stdpath.Clean(strings.ReplaceAll(strings.TrimSpace(root), `\`, "/"))
		normTarget = stdpath.Clean(strings.ReplaceAll(strings.TrimSpace(target), `\`, "/"))
	}
	normRoot = strings.TrimRight(normRoot, "/")
	normTarget = strings.TrimRight(normTarget, "/")
	rootSegs := strings.Split(normRoot, "/")
	targetSegs := strings.Split(normTarget, "/")
	if len(targetSegs) <= len(rootSegs) {
		return "", false
	}
	caseInsensitive := goos == "windows" || goos == "darwin"
	for i := range rootSegs {
		if caseInsensitive {
			if !strings.EqualFold(targetSegs[i], rootSegs[i]) {
				return "", false
			}
		} else if targetSegs[i] != rootSegs[i] {
			return "", false
		}
	}
	return strings.Join(targetSegs[len(rootSegs):], "/"), true
}

// isBlockedWorkspaceTempPathForOS blocks Windows paths inside the system temporary directory
// from being treated as writable workspace paths (on Windows os.TempDir() lives under
// %USERPROFILE%\AppData\Local\Temp, which the default home root otherwise covers), while leaving
// Unix/macOS untouched and still permitting temp paths when a configured/discovered root itself
// resides inside tempDirs.
func isBlockedWorkspaceTempPathForOS(goos, resolved string, roots, tempDirs []string) bool {
	if goos != "windows" || strings.TrimSpace(resolved) == "" || len(tempDirs) == 0 {
		return false
	}
	inTemp := false
	for _, td := range tempDirs {
		if isPathUnderDirForOS(goos, resolved, td) {
			inTemp = true
			break
		}
	}
	if !inTemp {
		return false
	}
	for _, root := range roots {
		cleanRoot := strings.TrimSpace(root)
		if cleanRoot == "" {
			continue
		}
		for _, td := range tempDirs {
			if isPathUnderDirForOS(goos, cleanRoot, td) && isPathUnderDirForOS(goos, resolved, cleanRoot) {
				return false
			}
		}
	}
	return true
}

// hasUnsafeWindowsPathSyntax reports whether p contains Windows-specific path tricks
// that can bypass canonicalization or blocklist checks:
//   - Win32 device/extended prefixes (\\.\, \\?\)
//   - NTFS Alternate Data Streams (any ':' inside a path segment after optional drive prefix)
//   - Trailing dots or spaces on any segment other than "." or ".." (Win32 silently strips them)
//   - Reserved DOS device names (CON, PRN, AUX, NUL, COM1-COM9, LPT1-LPT9, with or without extension)
func hasUnsafeWindowsPathSyntax(p string, goos string) bool {
	if goos != "windows" {
		return false
	}
	if strings.ContainsRune(p, 0) {
		return true
	}
	rest := p
	if len(rest) >= 3 && (rest[0] == '/' || rest[0] == '\\') && isWindowsDriveLetter(rest[1]) && rest[2] == ':' {
		rest = rest[3:]
	} else if len(rest) >= 2 && isWindowsDriveLetter(rest[0]) && rest[1] == ':' {
		rest = rest[2:]
	} else if strings.HasPrefix(rest, `\\`) || strings.HasPrefix(rest, "//") {
		after := rest[2:]
		if strings.HasPrefix(after, `.\`) || strings.HasPrefix(after, "./") ||
			strings.HasPrefix(after, `?\`) || strings.HasPrefix(after, "?/") {
			return true
		}
		rest = after
	}

	segs := strings.FieldsFunc(rest, func(r rune) bool {
		return r == '/' || r == '\\'
	})
	for _, seg := range segs {
		if seg == "" || seg == "." || seg == ".." {
			continue
		}
		if strings.ContainsRune(seg, ':') {
			return true
		}
		last := seg[len(seg)-1]
		if last == '.' || last == ' ' {
			return true
		}
		stem := seg
		if dot := strings.IndexByte(stem, '.'); dot >= 0 {
			stem = stem[:dot]
		}
		stem = strings.TrimRight(stem, " ")
		if isWindowsReservedDeviceName(stem) {
			return true
		}
	}
	return false
}

func isWindowsReservedDeviceName(name string) bool {
	switch strings.ToUpper(name) {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return true
	default:
		return false
	}
}

// stripWindowsExtendedPathPrefix normalizes paths returned by GetFinalPathNameByHandleW
// (e.g. `\\?\C:\foo` -> `C:\foo`, `\\?\UNC\srv\share\foo` -> `\\srv\share\foo`).
func stripWindowsExtendedPathPrefix(p string) string {
	if len(p) >= 8 && strings.EqualFold(p[:8], `\\?\UNC\`) {
		return `\\` + p[8:]
	}
	if strings.HasPrefix(p, `\\?\`) {
		return p[4:]
	}
	return p
}

// isKeyExtensionPath reports whether p targets a .key file, normalized against
// Windows NTFS ADS suffixes (e.g. "foo.key::$DATA") and trailing dots/spaces.
func isKeyExtensionPath(p string) bool {
	base := strings.ToLower(filepath.Base(strings.ReplaceAll(p, `\`, "/")))
	if idx := strings.IndexByte(base, ':'); idx >= 0 {
		base = base[:idx]
	}
	base = strings.TrimRight(base, ". ")
	return strings.HasSuffix(base, ".key")
}

func isSafePathUnderRoots(path string, roots []string) bool {
	return isSafePathUnderRootsWithOptions(path, roots, false)
}

func isSafePathUnderRootsWithOptions(path string, roots []string, blockSystemTemp bool) bool {
	if strings.TrimSpace(path) == "" || strings.ContainsRune(path, 0) {
		return false
	}
	if hasUnsafeWindowsPathSyntax(path, runtime.GOOS) || isWindowsDriveRelativePath(path, runtime.GOOS) {
		return false
	}
	clean := filepath.Clean(path)
	resolved, ok := evalSymlinksExistingPrefixChecked(clean)
	if !ok {
		return false
	}
	if blockSystemTemp && isBlockedWorkspaceTempPathForOS(runtime.GOOS, resolved, roots, systemTempDirPrefixes()) {
		return false
	}
	return isSafeResolvedPathUnderRoots(resolved, roots)
}

func isBlockedSensitiveResolvedPath(resolved string) bool {
	if hasUnsafeWindowsPathSyntax(resolved, runtime.GOOS) {
		return true
	}
	if hasSensitiveDirComponent(resolved) || isBlockedWindowsSystemPath(resolved) {
		return true
	}
	slashPath := strings.ToLower(filepath.ToSlash(resolved))
	for _, sf := range []string{
		"/.gemini/settings.json",
		"/.gemini/config/config.json",
		"/.gemini/antigravity/settings.json",
		"/.gemini/antigravity/mcp_config.json",
		"/.gemini/antigravity/antigravity_state.pbtxt",
		"/.gemini/antigravity/agyhub_summaries_proto.pb",
		"/.gemini/antigravity-cli/settings.json",
		"/.gemini/antigravity-cli/mcp_config.json",
		"/.gemini/antigravity-cli/antigravity_state.pbtxt",
		"/.gemini/antigravity-cli/agyhub_summaries_proto.pb",
	} {
		if strings.HasSuffix(slashPath, sf) {
			return true
		}
	}
	// Collect all active/configured Antigravity data directories so internal daemon/presence/config
	// files cannot be read through custom ANTIGRAVITY_DATA_DIR / ANTIGRAVITY_APP_DATA_DIR or
	// case-variant paths on macOS/Windows.
	agDirSet := make(map[string]struct{})
	addAGDir := func(d string) {
		d = strings.TrimSpace(d)
		if d == "" {
			return
		}
		clean := filepath.Clean(d)
		if isDriveRoot(clean) {
			return
		}
		agDirSet[clean] = struct{}{}
		if ev := evalSymlinksExistingPrefix(clean); ev != "" && !isDriveRoot(ev) {
			agDirSet[ev] = struct{}{}
		}
	}
	addAGDir(config.ExplicitAntigravityDataDir())
	addAGDir(os.Getenv("ANTIGRAVITY_APP_DATA_DIR"))
	activeAntigravityDataDirMu.RLock()
	activeAGDir := activeAntigravityDataDir
	activeAntigravityDataDirMu.RUnlock()
	addAGDir(activeAGDir)
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		addAGDir(filepath.Join(home, ".gemini", "antigravity"))
		addAGDir(filepath.Join(home, ".gemini", "antigravity-cli"))
	}
	for agRoot := range agDirSet {
		relSlash, under := relativeSlashPathUnderDirForOS(runtime.GOOS, agRoot, resolved)
		if !under {
			continue
		}
		relSlash = strings.ToLower(relSlash)
		if relSlash == "daemon" || strings.HasPrefix(relSlash, "daemon/") ||
			relSlash == "presence" || strings.HasPrefix(relSlash, "presence/") ||
			relSlash == "settings.json" ||
			relSlash == "mcp_config.json" ||
			relSlash == "antigravity_state.pbtxt" ||
			relSlash == "agyhub_summaries_proto.pb" ||
			relSlash == "antigravity-oauth-token" {
			return true
		}
	}

	base := strings.ToLower(filepath.Base(resolved))
	if strings.HasPrefix(base, "mcp_config.json") {
		return true
	}
	sensitiveNames := []string{
		"id_rsa", "id_ed25519", "id_ecdsa", "id_dsa",
		".env", ".envrc", ".git-credentials", ".gitconfig", ".netrc", ".dockercfg", ".npmrc", ".pypirc",
		".bash_history", ".zsh_history", ".python_history", ".node_repl_history", ".psql_history", ".mysql_history",
		".zshrc", ".zprofile", ".zshenv", ".bashrc", ".bash_profile", ".profile",
		".pgpass", ".my.cnf", ".vault-token", ".s3cfg", ".boto", "credentials", "credentials.toml",
		"hosts.yml", "secrets.json", "secrets.yml", "secrets.yaml", "service-account.json",
		"oauth_creds.json", "jetski-standalone-oauth-token", "antigravity-oauth-token", "google_accounts.json", "mcp_config.json",
		"auth_store.json", "e2ee_identity.json", "credentials.db", "credentials.json",
		"secure-account-storage.key", "cf_tunnel.json", "admin_token",
		"server.key", "client.key", "ca.key", "tls.key", "ssl.key", "privkey.key",
		"privkey.pem", "domain.key", "host.key", "cert.key", "root.key",
	}
	for _, s := range sensitiveNames {
		if base == s || strings.HasPrefix(base, ".env.") {
			return true
		}
	}
	if strings.HasPrefix(base, "id_rsa") || strings.HasPrefix(base, "id_ed25519") {
		return true
	}
	// .key is not blanket-blocked: Keynote decks use that extension.
	for _, ext := range []string{".pem", ".p12", ".pfx", ".jks", ".keystore"} {
		if strings.HasSuffix(base, ext) {
			return true
		}
	}
	if strings.HasSuffix(base, ".key") {
		sensitiveKeyKeywords := []string{
			"id_", "private", "secret", "tls", "ssl", "server", "client",
			"cert", "ca", "rsa", "ecdsa", "ed25519", "dsa", "priv", "domain", "host",
			"storage", "account", "master", "encrypt", "auth", "token", "cred", "api",
		}
		for _, kw := range sensitiveKeyKeywords {
			if strings.Contains(base, kw) {
				return true
			}
		}
	}
	return false
}

func isSafeResolvedPathUnderRoots(resolved string, roots []string) bool {
	if isBlockedSensitiveResolvedPath(resolved) {
		return false
	}
	sep := string(filepath.Separator)
	for _, prefix := range roots {
		if hasPathPrefixForOS(runtime.GOOS, resolved, prefix, sep) {
			return true
		}
	}
	return false
}

// validateWorkspaceDir resolves symlinks and enforces that rawPath is an absolute directory
// inside AllowedWorkspaceRoots() and passes IsSafeFilePath. Drive roots are always rejected.
func validateWorkspaceDir(rawPath string, mustExist bool) (string, error) {
	return validateDirPath(rawPath, mustExist, false)
}

// validateBrowsableDir validates a directory for browsing (/gateway/fs/dirs) or as a parent
// folder for creating/cloning a subdirectory. Unlike validateWorkspaceDir, it permits navigating
// allowed Windows drive roots (e.g. D:\) while still rejecting Unix "/" and system drive C:\.
func validateBrowsableDir(rawPath string, mustExist bool) (string, error) {
	return validateDirPath(rawPath, mustExist, true)
}

func validateDirPath(rawPath string, mustExist bool, allowBrowsableDriveRoot bool) (string, error) {
	p := strings.TrimSpace(rawPath)
	p = strings.Trim(p, `"'`)
	p = strings.TrimSpace(p)
	if p == "" || strings.ContainsRune(p, 0) {
		return "", fmt.Errorf("无效的工作区路径")
	}
	if len(p) >= len("file://") && strings.EqualFold(p[:len("file://")], "file://") {
		p = uriToPath(p)
	}
	p = stripWindowsLeadingSlashForOS(runtime.GOOS, p)
	if runtime.GOOS == "windows" && isWindowsDriveRootPath(p) {
		p = normalizeWindowsDriveRoot(p)
	}
	if strings.HasPrefix(p, "-") {
		return "", fmt.Errorf("非法的工作区路径")
	}
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return "", fmt.Errorf("无法解析用户主目录")
		}
		if p == "~" {
			p = home
		} else {
			p = filepath.Join(home, p[2:])
		}
	}
	if !filepath.IsAbs(p) {
		return "", fmt.Errorf("工作区路径必须为绝对路径")
	}
	clean := filepath.Clean(p)
	if isDriveRoot(clean) {
		if !allowBrowsableDriveRoot || !isAllowedBrowsableDriveRootForOS(runtime.GOOS, clean, AllowedWorkspaceRoots()) {
			return "", fmt.Errorf("不能将系统根目录作为工作区")
		}
	}
	resolved := evalSymlinksExistingPrefix(clean)
	if strings.HasPrefix(resolved, "-") {
		return "", fmt.Errorf("非法的工作区路径")
	}
	if isDriveRoot(resolved) {
		if !allowBrowsableDriveRoot || !isAllowedBrowsableDriveRootForOS(runtime.GOOS, resolved, AllowedWorkspaceRoots()) {
			return "", fmt.Errorf("非法的工作区路径")
		}
		if norm := normalizeWindowsDriveRoot(resolved); norm != "" {
			resolved = norm
		}
	}
	if !IsSafeFilePath(resolved) {
		reason := "outside_allowed_roots"
		if hasSensitiveDirComponent(resolved) {
			reason = "sensitive_dir"
		} else if isBlockedWindowsSystemPath(resolved) {
			reason = "windows_system_dir"
		}
		roots := AllowedWorkspaceRoots()
		if len(roots) > 12 {
			roots = roots[:12]
		}
		slog.Warn("[Files] rejected workspace path",
			"reason", reason,
			"raw", rawPath,
			"resolved", resolved,
			"allowedRoots", roots,
		)
		return "", fmt.Errorf("工作区路径不在允许访问的目录范围内")
	}
	if fi, err := os.Stat(resolved); err == nil {
		if !fi.IsDir() {
			return "", fmt.Errorf("工作区路径不是目录")
		}
	} else if mustExist {
		return "", fmt.Errorf("工作区目录不存在")
	}
	return resolved, nil
}

// readRegularFileLimitedNoFollow opens a regular file without following symlinks and reads at most maxBytes.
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
		return nil, fmt.Errorf("file not found")
	}
	defer f.Close()
	if isKeyExtensionPath(filePath) && isPrivateKeyFileHeader(f) {
		return nil, errAccessRestricted
	}
	fi, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("file not found")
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
		return nil, fmt.Errorf("file size (%d MB) exceeds %dMB preview limit", (fi.Size()+1048575)/(1024*1024), textPreviewMax/(1024*1024))
	}

	ext := strings.ToLower(filepath.Ext(filePath))
	if isBinaryContentExtension(ext) {
		return nil, fmt.Errorf("binary file %s cannot be viewed as text", filepath.Base(filePath))
	}

	contentBytes, err := io.ReadAll(io.LimitReader(f, int64(textPreviewMax)+1))
	if err != nil {
		return nil, fmt.Errorf("failed to read file")
	}
	if len(contentBytes) > textPreviewMax {
		return nil, fmt.Errorf("file size exceeds %dMB preview limit", textPreviewMax/(1024*1024))
	}

	if !utf8.Valid(contentBytes) {
		return nil, fmt.Errorf("file contains binary data and cannot be displayed as text")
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
		if errors.Is(err, errAccessRestricted) {
			status = http.StatusForbidden
			w.Header().Set(HeaderMgyError, ErrCodeFileAccessRestricted)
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

	if p != nil && p.isCloudCascadeForFileRequest(r.Context(), cascadeID) && !isLocalInboxAttachmentURI(uri) {
		rawTarget := uri
		if rawTarget == "" {
			rawTarget = "implementation_plan.md"
		}
		p.serveCloudFileRaw(w, r, rawTarget, cascadeID, fileLabel, relay, startedAt)
		return
	}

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

	f, err := openRegularNoFollow(filePath)
	if err != nil {
		slog.Warn("[Files] raw open failed", "file", fileLabel, "status", http.StatusNotFound, "relay", relay, "ms", time.Since(startedAt).Milliseconds())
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

	fileName := filepath.Base(filePath)
	ext := strings.ToLower(filepath.Ext(filePath))
	w.Header().Set("X-File-Size", strconv.FormatInt(fi.Size(), 10))
	forceDownload := q.Get("download") == "1"

	// Dual-tier mobile preview transcode: ?preview=thumb (bubble ~40-90KB) or ?preview=1 (viewer ~150-450KB).
	// Transcoded JPEG previews are small enough to bypass raw download/preview ceilings; any fallback
	// to raw passthrough still goes through enforceRawFileTransferLimits below.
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

	http.ServeContent(w, r, fileName, fi.ModTime(), f)
	if elapsed := time.Since(startedAt); elapsed >= slowFileTransferThreshold {
		slog.Warn("[Files] raw slow", "file", fileLabel, "bytes", fi.Size(), "relay", relay, "ms", elapsed.Milliseconds())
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
