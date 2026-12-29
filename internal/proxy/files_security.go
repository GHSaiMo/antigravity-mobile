package proxy

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	stdpath "path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
)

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

const (
	winDriveNoRootDir uint32 = 1
	winDriveRemovable uint32 = 2
	winDriveFixed     uint32 = 3
	winDriveRemote    uint32 = 4
	winDriveCDROM     uint32 = 5
	winDriveRAMDisk   uint32 = 6
)

var (
	listWindowsNonSystemDrivesFn = defaultListWindowsNonSystemDrives
	windowsDriveTypeFn           = defaultWindowsDriveType
)

// isWindowsNetworkOrRemotePath reports whether p targets a Windows UNC/SMB/WSL share
// (e.g. \\server\share, \\wsl.localhost\..., //server/share) or a mapped network / optical /
// disconnected drive letter whose os.Stat or filepath.EvalSymlinks calls can stall for ~45-55s
// inside the Windows MUP/SMB redirector when the remote host is offline.
func isWindowsNetworkOrRemotePath(p string) bool {
	return isWindowsNetworkOrRemotePathForOS(runtime.GOOS, p, windowsDriveTypeFn)
}

func explicitAllowedWorkspaceRootsRaw() []string {
	extra := strings.TrimSpace(os.Getenv("MULTIGRAVITY_ALLOWED_WORKSPACE_ROOTS"))
	if extra == "" {
		extra = strings.TrimSpace(os.Getenv("ALLOWED_WORKSPACE_ROOTS"))
	}
	if extra == "" {
		return nil
	}
	var out []string
	for _, raw := range filepath.SplitList(extra) {
		raw = strings.TrimSpace(raw)
		if raw != "" {
			out = append(out, raw)
		}
	}
	return out
}

// isBlockedWindowsRemotePath rejects Windows UNC/SMB/WSL shares and mapped remote/optical/
// disconnected drives before any EvalSymlinks/Lstat call can trigger outbound SMB resolution
// or a 45-55s Windows MUP stall, unless lexically matched by an explicitly configured root.
func isBlockedWindowsRemotePath(p string) bool {
	return isBlockedWindowsRemotePathForOS(runtime.GOOS, p, explicitAllowedWorkspaceRootsRaw(), windowsDriveTypeFn)
}

func isBlockedWindowsRemotePathForOS(goos, p string, allowedRoots []string, driveTypeFn func(string) uint32) bool {
	if !isWindowsNetworkOrRemotePathForOS(goos, p, driveTypeFn) {
		return false
	}
	trimmed := stripWindowsLeadingSlashForOS(goos, strings.TrimSpace(p))
	for _, seg := range strings.FieldsFunc(trimmed, func(r rune) bool { return r == '/' || r == '\\' }) {
		if seg == ".." {
			return true
		}
	}
	for _, root := range allowedRoots {
		if !isWindowsNetworkOrRemotePathForOS(goos, root, driveTypeFn) {
			continue
		}
		if isPathUnderDirForOS(goos, trimmed, root) {
			return false
		}
	}
	return true
}

var (
	sensitiveAGDirsMu    sync.RWMutex
	sensitiveAGDirsKey   string
	sensitiveAGDirsSlice []string
)

func invalidateSensitiveAGDirsCache() {
	sensitiveAGDirsMu.Lock()
	sensitiveAGDirsKey = ""
	sensitiveAGDirsSlice = nil
	sensitiveAGDirsMu.Unlock()
}

func cachedSensitiveAntigravityDataDirs() []string {
	home, _ := os.UserHomeDir()
	explicitEnv := strings.TrimSpace(config.ExplicitAntigravityDataDir())
	appDataEnv := strings.TrimSpace(os.Getenv("ANTIGRAVITY_APP_DATA_DIR"))
	activeAntigravityDataDirMu.RLock()
	activeAGDir := activeAntigravityDataDir
	activeAntigravityDataDirMu.RUnlock()

	key := home + "\x00" + explicitEnv + "\x00" + appDataEnv + "\x00" + activeAGDir
	sensitiveAGDirsMu.RLock()
	if sensitiveAGDirsSlice != nil && sensitiveAGDirsKey == key {
		dirs := sensitiveAGDirsSlice
		sensitiveAGDirsMu.RUnlock()
		return dirs
	}
	sensitiveAGDirsMu.RUnlock()

	seen := make(map[string]struct{}, 6)
	dirs := make([]string, 0, 6)
	addAGDir := func(d string) {
		d = strings.TrimSpace(d)
		if d == "" {
			return
		}
		clean := filepath.Clean(d)
		if isDriveRoot(clean) {
			return
		}
		if _, dup := seen[clean]; !dup {
			seen[clean] = struct{}{}
			dirs = append(dirs, clean)
		}
		if ev := evalSymlinksExistingPrefix(clean); ev != "" && !isDriveRoot(ev) {
			if _, dup := seen[ev]; !dup {
				seen[ev] = struct{}{}
				dirs = append(dirs, ev)
			}
		}
	}
	addAGDir(explicitEnv)
	addAGDir(appDataEnv)
	addAGDir(activeAGDir)
	if home != "" {
		addAGDir(filepath.Join(home, ".gemini", "antigravity"))
		addAGDir(filepath.Join(home, ".gemini", "antigravity-cli"))
	}

	sensitiveAGDirsMu.Lock()
	sensitiveAGDirsKey = key
	sensitiveAGDirsSlice = dirs
	sensitiveAGDirsMu.Unlock()
	return dirs
}

// hasWindowsUNCPrefix reports whether p starts with any of the 4 two-slash prefixes
// (\\, //, /\, \/) that Win32 and Go's Windows filepath treat as UNC/device paths.
func hasWindowsUNCPrefix(p string) bool {
	return len(p) >= 2 && (p[0] == '\\' || p[0] == '/') && (p[1] == '\\' || p[1] == '/')
}

func isWindowsNetworkOrRemotePathForOS(goos, p string, driveTypeFn func(string) uint32) bool {
	if goos != "windows" {
		return false
	}
	trimmed := strings.TrimSpace(p)
	if trimmed == "" {
		return false
	}
	if hasWindowsUNCPrefix(trimmed) {
		return true
	}
	if driveTypeFn == nil {
		return false
	}
	cand := stripWindowsLeadingSlashForOS(goos, trimmed)
	if len(cand) >= 2 && isWindowsDriveLetter(cand[0]) && cand[1] == ':' {
		letter := cand[0]
		if letter >= 'a' && letter <= 'z' {
			letter = letter - 'a' + 'A'
		}
		root := string([]byte{letter, ':', '\\'})
		switch driveTypeFn(root) {
		case winDriveRemote, winDriveCDROM, winDriveNoRootDir:
			return true
		}
	}
	return false
}

func isWindowsFastFixedNonSystemPath(resolved, home string) bool {
	if runtime.GOOS != "windows" || windowsDriveTypeFn == nil {
		return false
	}
	trimmed := strings.TrimSpace(resolved)
	if len(trimmed) < 2 || !isWindowsDriveLetter(trimmed[0]) || trimmed[1] != ':' {
		return false
	}
	letter := trimmed[0]
	if letter >= 'a' && letter <= 'z' {
		letter = letter - 'a' + 'A'
	}
	if letter == windowsSystemDriveLetter(home) {
		return false
	}
	root := string([]byte{letter, ':', '\\'})
	dtype := windowsDriveTypeFn(root)
	return dtype == winDriveFixed || dtype == winDriveRAMDisk
}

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
	if len(slash) >= 3 && slash[0] == '/' && isWindowsDriveLetter(slash[1]) && slash[2] == ':' {
		slash = slash[1:]
	}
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

func isSlowAutoWorkspaceRootNegativeCached(clean string, now time.Time) bool {
	key := canonicalLocalPathKey(clean)
	if key == "" {
		return false
	}
	slowAutoRootNegMu.Lock()
	defer slowAutoRootNegMu.Unlock()
	if exp, ok := slowAutoRootNeg[key]; ok {
		if now.Before(exp) {
			return true
		}
		delete(slowAutoRootNeg, key)
	}
	return false
}

func recordSlowAutoWorkspaceRootFailure(clean string, elapsed time.Duration, now time.Time) {
	if elapsed < slowAutoWorkspaceRootDelay {
		return
	}
	key := canonicalLocalPathKey(clean)
	if key == "" {
		return
	}
	slowAutoRootNegMu.Lock()
	if slowAutoRootNeg == nil {
		slowAutoRootNeg = make(map[string]time.Time)
	}
	if len(slowAutoRootNeg) >= 256 {
		for k, exp := range slowAutoRootNeg {
			if !now.Before(exp) {
				delete(slowAutoRootNeg, k)
			}
		}
	}
	slowAutoRootNeg[key] = now.Add(slowAutoWorkspaceRootNegTTL)
	slowAutoRootNegMu.Unlock()
}

func normalizeAutoWorkspaceRoot(raw string) string {
	return normalizeAutoWorkspaceRootWithBatch(raw, nil)
}

func normalizeAutoWorkspaceRootWithBatch(raw string, batch *localStatBatch) string {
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
	if isDriveRoot(clean) || isWindowsNetworkOrRemotePath(clean) || isBlockedAutoWorkspaceRoot(clean) {
		return ""
	}
	startedAt := time.Now()
	if isSlowAutoWorkspaceRootNegativeCached(clean, startedAt) {
		return ""
	}
	// Bound os.Stat before filepath.EvalSymlinks so an unattended macOS TCC prompt
	// on ~/Documents, ~/Desktop, or ~/Downloads cannot stall EvalSymlinks indefinitely.
	fi, err := batch.Stat(clean)
	if err != nil || !fi.IsDir() {
		if !errors.Is(err, errLocalPathStatTimeout) {
			recordSlowAutoWorkspaceRootFailure(clean, time.Since(startedAt), time.Now())
		}
		return ""
	}
	resolved := evalSymlinksExistingPrefix(clean)
	if isBlockedAutoWorkspaceRoot(resolved) {
		return ""
	}
	if resolved != clean {
		fiResolved, errResolved := batch.Stat(resolved)
		if errResolved != nil || !fiResolved.IsDir() {
			if !errors.Is(errResolved, errLocalPathStatTimeout) {
				recordSlowAutoWorkspaceRootFailure(clean, time.Since(startedAt), time.Now())
			}
			return ""
		}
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
	statBatch := newLocalStatBatch()
	for _, raw := range rawPaths {
		for _, cand := range expandWorkspaceRootCandidates(raw) {
			if resolved := normalizeAutoWorkspaceRootWithBatch(cand, statBatch); resolved != "" {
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
	workspaceRootsGen++
	workspaceRootsAt = time.Time{}
	workspaceRootsInFlight = nil
	workspaceRootsMu.Unlock()
	slowAutoRootNegMu.Lock()
	slowAutoRootNeg = nil
	slowAutoRootNegMu.Unlock()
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
	workspaceRootsMu.RUnlock()

	// Singleflight dedupe concurrent cache rebuilds so bursts of file requests do not
	// stampede historical workspace storage or drive discovery.
	workspaceRootsMu.Lock()
	if workspaceRoots != nil && workspaceRootsHome == home && workspaceRootsExtra == extra && workspaceRootsEnvKey == envKey {
		if extra != "" || (workspaceRootsDiscVer == discoveredRootsVersion &&
			time.Since(workspaceRootsAt) < autoWorkspaceRootsTTL) {
			cached := workspaceRoots
			seq := workspaceRootsSeq
			workspaceRootsMu.Unlock()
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
	gen := workspaceRootsGen
	flightKey := home + "\x00" + extra + "\x00" + envKey + "\x00" + strconv.FormatUint(discVer, 10) + "\x00" + strconv.FormatUint(gen, 10)
	if fl := workspaceRootsInFlight; fl != nil && fl.key == flightKey {
		workspaceRootsMu.Unlock()
		<-fl.done
		return fl.roots, fl.seq
	}
	fl := &workspaceRootsFlight{
		key:  flightKey,
		done: make(chan struct{}),
	}
	workspaceRootsInFlight = fl
	workspaceRootsMu.Unlock()

	defer func() {
		workspaceRootsMu.Lock()
		if workspaceRootsInFlight == fl {
			workspaceRootsInFlight = nil
		}
		workspaceRootsMu.Unlock()
		close(fl.done)
	}()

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
		autoRootBatch := newLocalStatBatch()
		for _, raw := range fetchAutoWorkspaceRootsFromGeminiConfig() {
			if resolved := normalizeAutoWorkspaceRootWithBatch(raw, autoRootBatch); resolved != "" {
				roots = appendNormalizedRootPrefix(roots, resolved)
			}
		}
		for _, raw := range fetchAutoWorkspaceRootsFromWorkspaceStorage() {
			if resolved := normalizeAutoWorkspaceRootWithBatch(raw, autoRootBatch); resolved != "" {
				roots = appendNormalizedRootPrefix(roots, resolved)
			}
		}
		for _, raw := range discoveredSnapshot {
			if resolved := normalizeAutoWorkspaceRootWithBatch(raw, autoRootBatch); resolved != "" {
				roots = appendNormalizedRootPrefix(roots, resolved)
			}
		}
	}

	workspaceRootsMu.Lock()
	var seq uint64
	if workspaceRootsGen == gen {
		workspaceRootsHome = home
		workspaceRootsExtra = extra
		workspaceRootsEnvKey = envKey
		workspaceRootsDiscVer = discVer
		workspaceRootsAt = time.Now()
		workspaceRootsSeq++
		seq = workspaceRootsSeq
		workspaceRoots = roots
		readableRootsTmpDir = ""
		readableRootsSeq = 0
		readableFileRoots = nil
	} else {
		seq = workspaceRootsSeq
	}
	fl.roots = roots
	fl.seq = seq
	workspaceRootsMu.Unlock()
	return roots, seq
}

// cachedFastBaseRoots returns the unconditionally trusted local base roots ($HOME, Antigravity
// data dirs, and optionally system temp dirs) when ALLOWED_WORKSPACE_ROOTS is unset, without
// scanning historical workspaceStorage/projects or probing removable/network drives.
func cachedFastBaseRoots(includeSystemTemp bool) ([]string, string) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil, ""
	}
	envKey := currentWorkspaceRootsEnvKey(home)
	tmpDir := ""
	if includeSystemTemp {
		tmpDir = strings.TrimSpace(os.TempDir())
	}

	workspaceRootsMu.RLock()
	if fastBaseRootsHome == home && fastBaseRootsEnvKey == envKey {
		if !includeSystemTemp && fastBaseWorkspaceRoots != nil {
			cached := fastBaseWorkspaceRoots
			workspaceRootsMu.RUnlock()
			return cached, home
		}
		if includeSystemTemp && fastBaseReadableRoots != nil && fastBaseRootsTmpDir == tmpDir {
			cached := fastBaseReadableRoots
			workspaceRootsMu.RUnlock()
			return cached, home
		}
	}
	workspaceRootsMu.RUnlock()

	var wsBase []string
	explicitAG := config.ExplicitAntigravityDataDir()
	if config.StrictAntigravityDataDirEnabled() {
		if explicitAG != "" {
			wsBase = appendNormalizedRootPrefix(wsBase, explicitAG)
		}
	} else {
		wsBase = appendNormalizedRootPrefix(wsBase, filepath.Join(home, ".gemini", "antigravity"))
		wsBase = appendNormalizedRootPrefix(wsBase, filepath.Join(home, ".gemini", "antigravity-cli"))
		if explicitAG != "" {
			wsBase = appendNormalizedRootPrefix(wsBase, explicitAG)
		}
	}
	wsBase = appendNormalizedRootPrefix(wsBase, home)

	var readBase []string
	if includeSystemTemp {
		readBase = make([]string, len(wsBase))
		copy(readBase, wsBase)
		if tmpDir != "" {
			cleanTmp := filepath.Clean(tmpDir)
			resolvedTmp := evalSymlinksExistingPrefix(cleanTmp)
			if !isDriveRoot(cleanTmp) && !isDriveRoot(resolvedTmp) {
				readBase = appendNormalizedRootPrefix(readBase, cleanTmp)
			}
		}
		if runtime.GOOS != "windows" {
			readBase = appendNormalizedRootPrefix(readBase, "/tmp")
		}
	}

	workspaceRootsMu.Lock()
	if fastBaseRootsHome != home || fastBaseRootsEnvKey != envKey {
		fastBaseRootsHome = home
		fastBaseRootsEnvKey = envKey
		fastBaseWorkspaceRoots = wsBase
		fastBaseReadableRoots = nil
		fastBaseRootsTmpDir = ""
	} else if fastBaseWorkspaceRoots == nil {
		fastBaseWorkspaceRoots = wsBase
	}
	if includeSystemTemp {
		fastBaseRootsTmpDir = tmpDir
		fastBaseReadableRoots = readBase
	}
	workspaceRootsMu.Unlock()

	if includeSystemTemp {
		return readBase, home
	}
	return wsBase, home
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
	workspaceRootsGen++
	workspaceRootsSeq = 0
	workspaceRootsAt = time.Time{}
	workspaceRoots = nil
	workspaceRootsInFlight = nil
	fastBaseRootsHome = ""
	fastBaseRootsEnvKey = ""
	fastBaseRootsTmpDir = ""
	fastBaseWorkspaceRoots = nil
	fastBaseReadableRoots = nil
	readableRootsTmpDir = ""
	readableRootsSeq = 0
	readableFileRoots = nil
	discoveredRootsEnvKey = ""
	discoveredRootsVersion = 0
	discoveredWorkspaceRoots = nil
	workspaceRootsMu.Unlock()
	slowAutoRootNegMu.Lock()
	slowAutoRootNeg = nil
	slowAutoRootNegMu.Unlock()
	invalidateSensitiveAGDirsCache()
	invalidateGeminiConfigCaches()
}

// IsSafeFilePath validates that the resolved path is within an allowed workspace directory
// and is not a credential or secret file. Default allowlist is the user's home
// (agent-generated PPTX/PDF/HTML/images live on Desktop, Downloads, Websites, etc.).
func IsSafeFilePath(path string) bool {
	return isSafePathWithFastBase(path, true, false)
}

// IsSafeReadableFilePath validates that the resolved path is within an allowed read-only
// directory (AllowedReadableFileRoots, including system temp directories in default mode)
// and is not a credential or secret file.
func IsSafeReadableFilePath(path string) bool {
	return isSafePathWithFastBase(path, false, true)
}

func isSafePathWithFastBase(path string, blockSystemTemp, includeSystemTemp bool) bool {
	if strings.TrimSpace(path) == "" || strings.ContainsRune(path, 0) {
		return false
	}
	if hasUnsafeWindowsPathSyntax(path, runtime.GOOS) || isWindowsDriveRelativePath(path, runtime.GOOS) || isBlockedWindowsRemotePath(path) {
		return false
	}
	clean := filepath.Clean(path)
	if isBlockedWindowsRemotePath(clean) {
		return false
	}
	resolved, ok := evalSymlinksExistingPrefixChecked(clean)
	if !ok {
		return false
	}
	if isBlockedSensitiveResolvedPath(resolved) {
		return false
	}

	if !hasExplicitAllowedWorkspaceRoots() {
		fastRoots, home := cachedFastBaseRoots(includeSystemTemp)
		blockedAsTemp := blockSystemTemp && isBlockedWorkspaceTempPathForOS(runtime.GOOS, resolved, fastRoots, systemTempDirPrefixes())
		if !blockedAsTemp {
			sep := string(filepath.Separator)
			for _, prefix := range fastRoots {
				if hasPathPrefixForOS(runtime.GOOS, resolved, prefix, sep) {
					return true
				}
			}
			if isWindowsFastFixedNonSystemPath(resolved, home) {
				return true
			}
		}
	}

	var roots []string
	if includeSystemTemp {
		roots = AllowedReadableFileRoots()
	} else {
		roots = AllowedWorkspaceRoots()
	}
	if blockSystemTemp && isBlockedWorkspaceTempPathForOS(runtime.GOOS, resolved, roots, systemTempDirPrefixes()) {
		return false
	}
	return isSafeResolvedPathUnderRoots(resolved, roots)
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
	} else if hasWindowsUNCPrefix(rest) {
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
	if hasUnsafeWindowsPathSyntax(path, runtime.GOOS) || isWindowsDriveRelativePath(path, runtime.GOOS) ||
		isBlockedWindowsRemotePathForOS(runtime.GOOS, path, roots, windowsDriveTypeFn) {
		return false
	}
	clean := filepath.Clean(path)
	if isBlockedWindowsRemotePathForOS(runtime.GOOS, clean, roots, windowsDriveTypeFn) {
		return false
	}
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
	// Collect all active/configured Antigravity data directories (cached per env/active-dir key)
	// so internal daemon/presence/config files cannot be read through custom ANTIGRAVITY_DATA_DIR /
	// ANTIGRAVITY_APP_DATA_DIR or case-variant paths on macOS/Windows without per-call EvalSymlinks.
	for _, agRoot := range cachedSensitiveAntigravityDataDirs() {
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
	if hasUnsafeWindowsPathSyntax(p, runtime.GOOS) || isWindowsDriveRelativePath(p, runtime.GOOS) || isBlockedWindowsRemotePath(p) {
		return "", fmt.Errorf("工作区路径不在允许访问的目录范围内")
	}
	clean := filepath.Clean(p)
	if isBlockedWindowsRemotePath(clean) {
		return "", fmt.Errorf("工作区路径不在允许访问的目录范围内")
	}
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
