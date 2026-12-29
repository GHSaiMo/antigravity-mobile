package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/logx"
)

const slowFileTransferThreshold = 2 * time.Second

func diagnosticFileLabel(rawURI string) string {
	s := strings.TrimSpace(rawURI)
	if s == "" {
		return "(empty)"
	}
	if idx := strings.IndexByte(s, '?'); idx >= 0 {
		s = s[:idx]
	}
	if unescaped, err := url.PathUnescape(s); err == nil && unescaped != "" {
		s = unescaped
	}
	base := filepath.Base(strings.ReplaceAll(s, `\`, "/"))
	if hashIdx := strings.LastIndexByte(base, '#'); hashIdx > 0 {
		tail := base[hashIdx+1:]
		if tail == "" || trailingLineSuffixPattern.MatchString(":"+tail) {
			base = base[:hashIdx]
		}
	}
	if base == "" || base == "." || base == "/" {
		base = s
	}
	return sanitizeShortField(logx.SanitizeDiagnosticLine(base), 96)
}

var (
	errAccessRestricted         = errors.New("access to file is restricted")
	errBinaryFileNotPreviewable = errors.New("binary file cannot be viewed as text")
	errPreviewSizeLimitExceeded = errors.New("file exceeds preview limit")
	errFileNotFound             = errors.New("file not found")
)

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
		if isBlockedWindowsRemotePath(cand) {
			return "", errAccessRestricted, true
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
			if isBlockedWindowsRemotePath(expanded) || hasSensitiveDirComponent(expanded) || hasSensitiveDirComponent(evalSymlinksExistingPrefix(expanded)) {
				return false
			}
		}
		return true
	}
	if !filepath.IsAbs(clean) {
		return true
	}
	return errors.Is(fastErr, errAccessRestricted) &&
		!isBlockedWindowsRemotePath(clean) &&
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
			if localDir == "" || !filepath.IsAbs(localDir) || isDriveRoot(localDir) || isWindowsNetworkOrRemotePath(localDir) {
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

// extractExplicitURICascadeID returns the owning cascade ID explicitly embedded in rawURI
// (either `/static/artifacts/<cascadeId>/...` or a genuine Antigravity brain artifact path),
// or empty string when rawURI does not name a specific conversation.
func extractExplicitURICascadeID(rawURI string) string {
	clean := strings.TrimSpace(rawURI)
	if clean == "" {
		return ""
	}
	if unescaped, err := url.PathUnescape(clean); err == nil {
		clean = unescaped
	}
	clean = stripURILocationSuffix(clean, false)
	if strings.HasPrefix(clean, "/static/artifacts/") {
		sub := strings.TrimLeft(strings.TrimPrefix(clean, "/static/artifacts/"), "/")
		seg := strings.SplitN(strings.ReplaceAll(sub, `\`, "/"), "/", 2)[0]
		if cascadeIDRe.MatchString(seg) {
			return seg
		}
		return ""
	}
	clean = stripFileSchemePrefix(clean)
	if strings.Contains(clean, "%") {
		if unescaped, err := url.PathUnescape(clean); err == nil {
			clean = unescaped
		}
	}
	clean = stripWindowsLeadingSlashForOS(runtime.GOOS, clean)
	home, _ := os.UserHomeDir()
	if strings.HasPrefix(clean, "~/") || strings.HasPrefix(clean, `~\`) {
		if home != "" {
			clean = filepath.Join(home, clean[2:])
		}
	}
	if sub, _, ok := extractAntigravityBrainSubPath(home, clean); ok {
		slashSub := strings.TrimLeft(filepath.ToSlash(sub), "/")
		seg := strings.SplitN(slashSub, "/", 2)[0]
		if cascadeIDRe.MatchString(seg) {
			return seg
		}
	}
	return ""
}

// effectiveFileCascadeID returns the cascade ID that should govern file routing/lookup:
// when rawURI explicitly targets another conversation's brain/artifact path, that URI-embedded
// cascade ID overrides the caller's active conversation cascade_id query parameter.
func effectiveFileCascadeID(rawURI, reqCascadeID string) (string, bool) {
	if uriCID := extractExplicitURICascadeID(rawURI); uriCID != "" {
		return uriCID, true
	}
	return strings.TrimSpace(reqCascadeID), false
}

// lookupParentCascadeID returns the parent/origin cascade ID for a forked, side-question, or
// subagent conversation using in-memory lineage/summary/trajectory caches (zero extra RPCs).
func (p *Proxy) lookupParentCascadeID(cascadeID string) string {
	cid := strings.TrimSpace(cascadeID)
	if p == nil || cid == "" || !cascadeIDRe.MatchString(cid) {
		return ""
	}
	validParent := func(cand string) string {
		cand = strings.TrimSpace(cand)
		if cand == "" || strings.EqualFold(cand, cid) || !cascadeIDRe.MatchString(cand) {
			return ""
		}
		return cand
	}

	if rec, ok := lookupForkLineage(cid); ok {
		if parent := validParent(rec.ParentCascadeID); parent != "" {
			return parent
		}
		if parent := validParent(rec.PromotedFromCascadeID); parent != "" {
			return parent
		}
	}

	if raw := p.LookupSummaryRaw(cid); len(raw) > 0 {
		var entry struct {
			ForkParentConversationID string `json:"forkParentConversationId"`
			BranchParentID           string `json:"branchParentId"`
			ParentConversationID     string `json:"parentConversationId"`
			TrajectoryMetadata       *struct {
				ParentConversationID string `json:"parentConversationId"`
			} `json:"trajectoryMetadata"`
		}
		if json.Unmarshal(raw, &entry) == nil {
			for _, cand := range []string{
				entry.ForkParentConversationID,
				entry.BranchParentID,
				entry.ParentConversationID,
			} {
				if parent := validParent(cand); parent != "" {
					return parent
				}
			}
			if entry.TrajectoryMetadata != nil {
				if parent := validParent(entry.TrajectoryMetadata.ParentConversationID); parent != "" {
					return parent
				}
			}
		}
	}

	defaultTrajCache.trajCacheMu.RLock()
	if entry, ok := defaultTrajCache.trajCache[cid]; ok && entry != nil && entry.data != nil {
		if entry.data.Trajectory.Metadata != nil {
			if parent := validParent(entry.data.Trajectory.Metadata.ParentConversationID); parent != "" {
				defaultTrajCache.trajCacheMu.RUnlock()
				return parent
			}
		}
		if origin := extractBranchOrigin(entry.data, entry.data.Trajectory.Steps); origin != nil {
			if parent := validParent(origin.ParentCascadeID); parent != "" {
				defaultTrajCache.trajCacheMu.RUnlock()
				return parent
			}
		}
	}
	defaultTrajCache.trajCacheMu.RUnlock()

	return ""
}

func (p *Proxy) resolveFilePathForRequest(ctx context.Context, rawURI, cascadeID string) (string, error) {
	effectiveCID, _ := effectiveFileCascadeID(rawURI, cascadeID)
	filePath, err := resolveLocalFilePathWithWorkspaces(rawURI, effectiveCID, nil)
	if err == nil && isExistingReadableFile(filePath) {
		return filePath, nil
	}
	if p == nil || effectiveCID == "" || !shouldTryCascadeWorkspaceLookup(rawURI, err) {
		return filePath, err
	}
	if wsDirs := p.resolveCascadeWorkspaceDirs(ctx, effectiveCID); len(wsDirs) > 0 {
		wsPath, wsErr := resolveLocalFilePathWithWorkspaces(rawURI, effectiveCID, wsDirs)
		if wsErr == nil && isExistingReadableFile(wsPath) {
			return wsPath, nil
		}
		if errors.Is(wsErr, errAccessRestricted) {
			return wsPath, wsErr
		}
		filePath, err = wsPath, wsErr
	}

	if errors.Is(err, errAccessRestricted) {
		return filePath, err
	}

	// Cross-session parent lineage fallback: when viewing a forked conversation, side question,
	// or subagent that references a relative/bare image or document from its parent session,
	// walk up to 3 ancestor sessions' brain & workspace directories safely.
	visited := map[string]struct{}{strings.ToLower(effectiveCID): {}}
	curCID := effectiveCID
	for depth := 0; depth < 3; depth++ {
		parentCID := p.lookupParentCascadeID(curCID)
		if parentCID == "" {
			break
		}
		key := strings.ToLower(parentCID)
		if _, seen := visited[key]; seen {
			break
		}
		visited[key] = struct{}{}
		curCID = parentCID

		if pPath, pErr := resolveLocalFilePathWithWorkspaces(rawURI, parentCID, nil); pErr == nil && isExistingReadableFile(pPath) {
			return pPath, nil
		}
		if parentWsDirs := p.resolveCascadeWorkspaceDirs(ctx, parentCID); len(parentWsDirs) > 0 {
			if pPath, pErr := resolveLocalFilePathWithWorkspaces(rawURI, parentCID, parentWsDirs); pErr == nil && isExistingReadableFile(pPath) {
				return pPath, nil
			}
		}
	}

	return filePath, err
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

const (
	autoWorkspaceRootsTTL        = 10 * time.Second
	slowAutoWorkspaceRootDelay   = 250 * time.Millisecond
	slowAutoWorkspaceRootNegTTL  = 60 * time.Second
)

type workspaceRootsFlight struct {
	key   string
	done  chan struct{}
	roots []string
	seq   uint64
}

var (
	workspaceRootsMu         sync.RWMutex
	workspaceRootsHome       string
	workspaceRootsExtra      string
	workspaceRootsEnvKey     string
	workspaceRootsDiscVer    uint64
	workspaceRootsGen        uint64
	workspaceRootsSeq        uint64
	workspaceRootsAt         time.Time
	workspaceRoots           []string
	workspaceRootsInFlight   *workspaceRootsFlight
	fastBaseRootsHome        string
	fastBaseRootsEnvKey      string
	fastBaseRootsTmpDir      string
	fastBaseWorkspaceRoots   []string
	fastBaseReadableRoots    []string
	readableRootsTmpDir      string
	readableRootsSeq         uint64
	readableFileRoots        []string
	discoveredRootsEnvKey    string
	discoveredRootsVersion   uint64
	discoveredWorkspaceRoots []string
	slowAutoRootNegMu        sync.Mutex
	slowAutoRootNeg          map[string]time.Time
)

// sensitiveDirSubstrings lists lower-cased directory substrings blocked from file and workspace access.
