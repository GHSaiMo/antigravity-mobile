package proxy

import (
	"os"
	stdpath "path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/inspector"
)

var (
	activeAntigravityDataDirMu sync.RWMutex
	activeAntigravityDataDir   string

	// antigravityPathStat overrides os.Stat for directory existence checks in path
	// resolution during tests; stored atomically so concurrent background goroutines
	// in full-package -race runs never race with test hook setup/teardown.
	antigravityPathStat atomic.Pointer[func(string) (os.FileInfo, error)]
)

func statAntigravityPath(name string) (os.FileInfo, error) {
	if fn := antigravityPathStat.Load(); fn != nil && *fn != nil {
		return (*fn)(name)
	}
	return os.Stat(name)
}

// setActiveAntigravityDataDir records the app data directory (e.g. ~/.gemini/antigravity or
// ~/.gemini/antigravity-cli) associated with the currently connected upstream instance.
func setActiveAntigravityDataDir(dir string) {
	dir = strings.TrimSpace(dir)
	if dir != "" {
		dir = filepath.Clean(dir)
	}
	activeAntigravityDataDirMu.Lock()
	activeAntigravityDataDir = dir
	activeAntigravityDataDirMu.Unlock()
	agPathCacheMu.Lock()
	clear(agPathCache)
	agPathCacheGen++
	agPathCacheMu.Unlock()
	invalidateSensitiveAGDirsCache()
}

func isPathWithinHome(home, path string) bool {
	return isPathWithinHomeForOS(runtime.GOOS, home, path)
}

func isPathWithinHomeForOS(goos, home, target string) bool {
	if strings.TrimSpace(home) == "" || strings.TrimSpace(target) == "" {
		return false
	}
	cleanHome := stdpath.Clean(strings.ReplaceAll(strings.TrimSpace(home), `\`, "/"))
	cleanPath := stdpath.Clean(strings.ReplaceAll(strings.TrimSpace(target), `\`, "/"))
	if goos == "windows" {
		cleanHome = strings.ToLower(cleanHome)
		cleanPath = strings.ToLower(cleanPath)
	}
	if cleanPath == cleanHome {
		return true
	}
	if cleanHome == "/" {
		return strings.HasPrefix(cleanPath, "/")
	}
	return strings.HasPrefix(cleanPath, cleanHome+"/")
}

func explicitAntigravityDataDirEnv() string {
	return config.ExplicitAntigravityDataDir()
}

func scopedAntigravityAppDataDirEnv(home string) string {
	v := strings.TrimSpace(os.Getenv("ANTIGRAVITY_APP_DATA_DIR"))
	if v == "" {
		return ""
	}
	cleaned := filepath.Clean(v)
	if home != "" && !isPathWithinHome(home, cleaned) {
		return ""
	}
	return cleaned
}

func normalizeActiveAntigravityDirForHome(home, dir string) string {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return ""
	}
	dir = filepath.Clean(dir)
	// Ignore a previously discovered directory that belongs to a different $HOME
	// (e.g. unit tests switching HOME via t.Setenv).
	if home != "" && !isPathWithinHome(home, dir) {
		return ""
	}
	return dir
}

func getActiveAntigravityDataDirForHome(home string) string {
	activeAntigravityDataDirMu.RLock()
	dir := activeAntigravityDataDir
	activeAntigravityDataDirMu.RUnlock()
	return normalizeActiveAntigravityDirForHome(home, dir)
}

func preferCLITargetEnv() bool {
	raw := strings.TrimSpace(os.Getenv("MGY_PREFER_TARGET"))
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("MULTIGRAVITY_PREFER_TARGET"))
	}
	return strings.EqualFold(raw, "cli")
}

const agPathCacheTTL = 5 * time.Second

type agPathCacheKey struct {
	home        string
	scope       inspector.TargetScope
	explicitEnv string
	scopedEnv   string
	activeDir   string
	preferCLI   bool
	strict      bool
}

type agPathCacheEntry struct {
	candidates       []string
	primaryDir       string
	activeDirExisted bool
	fetchedAt        time.Time
}

var (
	agPathCacheMu  sync.RWMutex
	agPathCache    = make(map[agPathCacheKey]agPathCacheEntry)
	agPathCacheGen uint64
)

func antigravityDirMatchesScope(scope inspector.TargetScope, dir string) bool {
	if strings.TrimSpace(dir) == "" {
		return false
	}
	switch scope {
	case inspector.ScopeDesktopOnly:
		return !inspector.IsAntigravityCLIDataDir(dir)
	case inspector.ScopeCLIOnly:
		return inspector.IsAntigravityCLIDataDir(dir)
	default:
		return true
	}
}

func computeAntigravityPathKey(home string, scope inspector.TargetScope, instanceActiveDir string) agPathCacheKey {
	strict := config.StrictAntigravityDataDirEnabled()
	explicitEnv := explicitAntigravityDataDirEnv()
	scopedEnv := ""
	activeDir := ""
	if !strict {
		scopedEnv = scopedAntigravityAppDataDirEnv(home)
		if instanceActiveDir != "" {
			activeDir = normalizeActiveAntigravityDirForHome(home, instanceActiveDir)
		} else if scope == inspector.ScopeAny {
			activeDir = getActiveAntigravityDataDirForHome(home)
		}
	}
	if scope != inspector.ScopeAny {
		if !antigravityDirMatchesScope(scope, explicitEnv) {
			explicitEnv = ""
		}
		if !antigravityDirMatchesScope(scope, scopedEnv) {
			scopedEnv = ""
		}
		if !antigravityDirMatchesScope(scope, activeDir) {
			activeDir = ""
		}
	}
	return agPathCacheKey{
		home:        home,
		scope:       scope,
		explicitEnv: explicitEnv,
		scopedEnv:   scopedEnv,
		activeDir:   activeDir,
		preferCLI:   preferCLITargetEnv(),
		strict:      strict,
	}
}

func getOrBuildAntigravityPathEntry(home string, revalidate bool) agPathCacheEntry {
	return getOrBuildAntigravityPathEntryFor(home, inspector.ScopeAny, "", revalidate)
}

func getOrBuildAntigravityPathEntryFor(home string, scope inspector.TargetScope, instanceActiveDir string, revalidate bool) agPathCacheEntry {
	key := computeAntigravityPathKey(home, scope, instanceActiveDir)
	now := time.Now()
	agPathCacheMu.RLock()
	gen := agPathCacheGen
	if entry, ok := agPathCache[key]; ok && now.Sub(entry.fetchedAt) < agPathCacheTTL {
		agPathCacheMu.RUnlock()
		// Primary-dir and mutation/deletion callers revalidate live disk existence so
		// creating or removing activeDir (or creating candidates[0] in a CLI-only setup)
		// takes effect immediately. Read-only candidate-list callers stay zero-stat on hit.
		if revalidate {
			if key.activeDir != "" {
				fi, err := statAntigravityPath(key.activeDir)
				existsNow := err == nil && fi.IsDir()
				if existsNow != entry.activeDirExisted {
					goto rebuild
				}
			}
			if key.explicitEnv == "" && key.scopedEnv == "" && len(entry.candidates) > 0 && entry.primaryDir != entry.candidates[0] {
				if fi, err := statAntigravityPath(entry.candidates[0]); err == nil && fi.IsDir() {
					goto rebuild
				}
			}
		}
		return entry
	}
	agPathCacheMu.RUnlock()

rebuild:

	var raw []string
	activeDirVerified := false
	if key.strict {
		// Strict profile/data-dir pinning (fail-closed): only resolve inside the explicit target dir
		// and never append default ~/.gemini/antigravity(-cli) fallbacks.
		if key.explicitEnv != "" {
			raw = append(raw, key.explicitEnv)
		}
	} else {
		if key.explicitEnv != "" {
			raw = append(raw, key.explicitEnv)
		}
		if key.scopedEnv != "" {
			raw = append(raw, key.scopedEnv)
		}
		if key.activeDir != "" {
			if fi, err := statAntigravityPath(key.activeDir); err == nil && fi.IsDir() {
				raw = append(raw, key.activeDir)
				activeDirVerified = true
			}
		}
		if home != "" {
			desktopDir := filepath.Join(home, ".gemini", "antigravity")
			cliDir := filepath.Join(home, ".gemini", "antigravity-cli")
			switch scope {
			case inspector.ScopeDesktopOnly:
				raw = append(raw, desktopDir)
			case inspector.ScopeCLIOnly:
				raw = append(raw, cliDir)
			default:
				if key.preferCLI {
					raw = append(raw, cliDir, desktopDir)
				} else {
					raw = append(raw, desktopDir, cliDir)
				}
			}
		}
	}

	var out []string
	if len(raw) <= 1 {
		out = raw
	} else {
		seen := make(map[string]struct{}, len(raw))
		out = make([]string, 0, len(raw))
		for _, dir := range raw {
			cleanKey := filepath.Clean(dir)
			if resolved, err := filepath.EvalSymlinks(dir); err == nil && resolved != "" {
				cleanKey = filepath.Clean(resolved)
			}
			if _, dup := seen[cleanKey]; dup {
				continue
			}
			seen[cleanKey] = struct{}{}
			out = append(out, dir)
		}
	}

	primary := ""
	if key.explicitEnv != "" {
		primary = key.explicitEnv
	} else if key.scopedEnv != "" {
		primary = key.scopedEnv
	} else if activeDirVerified && len(out) > 0 && out[0] == key.activeDir {
		primary = out[0]
	} else {
		for _, dir := range out {
			if fi, err := statAntigravityPath(dir); err == nil && fi.IsDir() {
				primary = dir
				break
			}
		}
		if primary == "" && len(out) > 0 {
			primary = out[0]
		}
	}

	entry := agPathCacheEntry{
		candidates:       out,
		primaryDir:       primary,
		activeDirExisted: activeDirVerified,
		fetchedAt:        now,
	}
	agPathCacheMu.Lock()
	if agPathCacheGen == gen {
		if len(agPathCache) > 32 {
			agPathCache = make(map[agPathCacheKey]agPathCacheEntry)
		}
		agPathCache[key] = entry
	}
	agPathCacheMu.Unlock()
	return entry
}

func candidatesCachePrefix(candidates []string) string {
	switch len(candidates) {
	case 0:
		return ""
	case 1:
		return candidates[0]
	default:
		return strings.Join(candidates, "\x1f")
	}
}

// antigravityHomeCandidatesForHome returns the ordered, symlink-deduplicated list of candidate
// Antigravity data directories:
//  1. MGY_ANTIGRAVITY_DATA_DIR / MULTIGRAVITY_ANTIGRAVITY_DATA_DIR (explicit user override)
//  2. ANTIGRAVITY_APP_DATA_DIR (when scoped under the current $HOME)
//  3. The active upstream's discovered data dir (when under the current $HOME and existing)
//  4. ~/.gemini/antigravity and ~/.gemini/antigravity-cli (CLI first when MGY_PREFER_TARGET=cli)
func antigravityHomeCandidatesForHome(home string) []string {
	entry := getOrBuildAntigravityPathEntry(home, false)
	cp := make([]string, len(entry.candidates))
	copy(cp, entry.candidates)
	return cp
}

func antigravityHomeCandidates() []string {
	home, _ := os.UserHomeDir()
	return antigravityHomeCandidatesForHome(home)
}

// resolveAntigravityHomeDirForHome returns the primary Antigravity data directory.
// It honors MGY_ANTIGRAVITY_DATA_DIR first, then a $HOME-scoped ANTIGRAVITY_APP_DATA_DIR,
// the active discovered data dir, and ~/.gemini/antigravity, falling back to
// ~/.gemini/antigravity-cli when ~/.gemini/antigravity does not exist.
func resolveAntigravityHomeDirForHome(home string) string {
	return getOrBuildAntigravityPathEntry(home, true).primaryDir
}

// resolveAntigravityHomeDir resolves the active Antigravity data root for the current user.
func resolveAntigravityHomeDir() string {
	home, _ := os.UserHomeDir()
	return resolveAntigravityHomeDirForHome(home)
}

// resolveAntigravitySubPath resolves a relative path under the Antigravity data directory.
// It returns the first candidate path that already exists on disk (allowing seamless fallback
// to ~/.gemini/antigravity-cli even when ~/.gemini/antigravity exists without that file),
// or falls back to joining elems under resolveAntigravityHomeDir().
func resolveAntigravitySubPath(elems ...string) string {
	candidates := antigravityHomeCandidates()
	for _, base := range candidates {
		parts := make([]string, 0, 1+len(elems))
		parts = append(parts, base)
		parts = append(parts, elems...)
		p := filepath.Join(parts...)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	base := resolveAntigravityHomeDir()
	if base == "" {
		return ""
	}
	parts := make([]string, 0, 1+len(elems))
	parts = append(parts, base)
	parts = append(parts, elems...)
	return filepath.Join(parts...)
}

// resolveAntigravityBrainPath safely joins sub under candidate brain/ directories using joinUnder,
// preferring the first candidate where the target already exists.
func resolveAntigravityBrainPath(home, sub string) (string, error) {
	candidates := antigravityHomeCandidatesForHome(home)
	var firstValid string
	for _, base := range candidates {
		p, err := joinUnder(filepath.Join(base, "brain"), sub)
		if err != nil {
			return "", err
		}
		if firstValid == "" {
			firstValid = p
		}
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	if primary := resolveAntigravityHomeDirForHome(home); primary != "" {
		return joinUnder(filepath.Join(primary, "brain"), sub)
	}
	if firstValid != "" {
		return firstValid, nil
	}
	if config.StrictAntigravityDataDirEnabled() {
		return "", os.ErrNotExist
	}
	return joinUnder(filepath.Join(home, ".gemini", "antigravity", "brain"), sub)
}

// TargetScope returns the Antigravity data-directory scope of this Proxy instance.
func (p *Proxy) TargetScope() inspector.TargetScope {
	if p == nil {
		return inspector.ScopeAny
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.dataDirScope
}

// SetTargetScope pins this Proxy instance's Antigravity data-directory resolution to
// ScopeAny, ScopeDesktopOnly, or ScopeCLIOnly so Desktop and CLI proxies can safely
// coexist in the same process without colliding on package-level globals.
func (p *Proxy) SetTargetScope(scope inspector.TargetScope) {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.dataDirScope = scope
	p.mu.Unlock()
}

func (p *Proxy) antigravityDataDirSnapshot() (inspector.TargetScope, string) {
	if p == nil {
		return inspector.ScopeAny, ""
	}
	p.mu.RLock()
	scope := p.dataDirScope
	dir := p.activeDataDir
	p.mu.RUnlock()
	return scope, dir
}

func (p *Proxy) antigravityHomeCandidatesForHome(home string) []string {
	scope, activeDir := p.antigravityDataDirSnapshot()
	entry := getOrBuildAntigravityPathEntryFor(home, scope, activeDir, false)
	cp := make([]string, len(entry.candidates))
	copy(cp, entry.candidates)
	return cp
}

func (p *Proxy) antigravityHomeCandidates() []string {
	home, _ := os.UserHomeDir()
	return p.antigravityHomeCandidatesForHome(home)
}

// antigravityHomeCandidatesFresh revalidates live active-directory existence before returning
// candidates, ensuring destructive/mutation paths (e.g. cascade deletion and subpath fallback)
// never operate on a stale candidate list after an active root appears or disappears.
func (p *Proxy) antigravityHomeCandidatesFresh() []string {
	home, _ := os.UserHomeDir()
	scope, activeDir := p.antigravityDataDirSnapshot()
	entry := getOrBuildAntigravityPathEntryFor(home, scope, activeDir, true)
	cp := make([]string, len(entry.candidates))
	copy(cp, entry.candidates)
	return cp
}

func (p *Proxy) resolveAntigravityHomeDirForHome(home string) string {
	scope, activeDir := p.antigravityDataDirSnapshot()
	return getOrBuildAntigravityPathEntryFor(home, scope, activeDir, true).primaryDir
}

func (p *Proxy) resolveAntigravityHomeDir() string {
	home, _ := os.UserHomeDir()
	return p.resolveAntigravityHomeDirForHome(home)
}

// resolveAnnotationWriteDirForCascade picks the Antigravity data directory that owns cascadeID
// when writing annotations/<cascadeID>.pbtxt:
//  1. First candidate containing conversations/<cascadeID>.{db,pb};
//  2. Otherwise, first candidate containing annotations/<cascadeID>.pbtxt or brain/<cascadeID>;
//  3. Otherwise, the proxy's primary Antigravity data directory.
func (p *Proxy) resolveAnnotationWriteDirForCascade(cascadeID string) string {
	if cascadeID != "" && cascadeIDRe.MatchString(cascadeID) {
		candidates := p.antigravityHomeCandidatesFresh()
		for _, base := range candidates {
			if hasBackingConversationFileOnDisk(filepath.Join(base, "conversations"), cascadeID) {
				return base
			}
		}
		for _, base := range candidates {
			if fi, err := os.Stat(filepath.Join(base, "annotations", cascadeID+".pbtxt")); err == nil && !fi.IsDir() {
				return base
			}
			if _, err := os.Stat(filepath.Join(base, "brain", cascadeID)); err == nil {
				return base
			}
		}
	}
	return p.resolveAntigravityHomeDir()
}

func findExistingAntigravitySubPathInDirs(candidates []string, elems ...string) string {
	for _, base := range candidates {
		parts := make([]string, 0, 1+len(elems))
		parts = append(parts, base)
		parts = append(parts, elems...)
		fp := filepath.Join(parts...)
		if _, err := os.Stat(fp); err == nil {
			return fp
		}
	}
	return ""
}

func (p *Proxy) resolveAntigravitySubPath(elems ...string) string {
	home, _ := os.UserHomeDir()
	scope, activeDir := p.antigravityDataDirSnapshot()
	entry := getOrBuildAntigravityPathEntryFor(home, scope, activeDir, true)
	if fp := findExistingAntigravitySubPathInDirs(entry.candidates, elems...); fp != "" {
		return fp
	}
	base := entry.primaryDir
	if base == "" {
		return ""
	}
	parts := make([]string, 0, 1+len(elems))
	parts = append(parts, base)
	parts = append(parts, elems...)
	return filepath.Join(parts...)
}

func (p *Proxy) getAntigravityDBPathInDirs(candidates []string) string {
	for _, base := range candidates {
		fp := filepath.Join(base, "conversation_summaries.db")
		if fi, err := os.Stat(fp); err == nil && !fi.IsDir() {
			return fp
		}
	}
	return ""
}

func (p *Proxy) getAntigravityDBPath() string {
	return p.getAntigravityDBPathInDirs(p.antigravityHomeCandidates())
}
