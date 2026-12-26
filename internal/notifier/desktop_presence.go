package notifier

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	reHIDIdleTime          = regexp.MustCompile(`"HIDIdleTime"\s*=\s*(\d+)`)
	reIOConsoleLocked      = regexp.MustCompile(`"IOConsoleLocked"\s*=\s*(Yes|No|true|false)`)
	reCGScreenLocked       = regexp.MustCompile(`"CGSSessionScreenIsLocked"\s*=\s*(Yes|No|true|false|1|0)`)
	reLSAppInfoFrontASN    = regexp.MustCompile(`(ASN:0x[0-9a-fA-F]+-0x[0-9a-fA-F]+:)`)
	reLSAppInfoHeaderName  = regexp.MustCompile(`^\s*"([^"]*)"\s+ASN:`)
	reLSAppInfoBundleID    = regexp.MustCompile(`bundleID="([^"]*)"`)
	reLSAppInfoBundlePath  = regexp.MustCompile(`bundle path="([^"]*)"`)
	reLSAppInfoExecPath    = regexp.MustCompile(`executable path="([^"]*)"`)
	reLSAppInfoPID         = regexp.MustCompile(`(?:^|[\s"])pid"?\s*=\s*(\d+)`)
)

const (
	defaultDesktopIdleSeconds          = 60
	minDesktopIdleSeconds              = 10
	maxDesktopIdleSeconds              = 3600
	defaultDesktopApprovalDelaySeconds = 30
	minDesktopApprovalDelaySeconds     = 0
	maxDesktopApprovalDelaySeconds     = 600
	presenceCacheTTL                   = 3 * time.Second
)

// computeWindowsIdleMs calculates elapsed idle milliseconds from 32-bit Win32 tick counters,
// clamping negative clock skew (where dwTime momentarily sits ahead of GetTickCount64) to 0
// instead of underflowing to ~49.7 days.
func computeWindowsIdleMs(nowTick32, lastInputTick32 uint32) uint32 {
	diff := nowTick32 - lastInputTick32
	if diff > 0x80000000 {
		return 0
	}
	return diff
}

func validWindowsPathBufSize(size uint32, bufLen int) (int, bool) {
	if size == 0 || bufLen <= 0 || uint64(size) > uint64(bufLen) {
		return 0, false
	}
	return int(size), true
}

// DesktopPresenceSnapshot captures whether the host desktop currently has an active,
// unlocked local user session, how long keyboard/mouse input has been idle, and
// (on supported desktop OSes) whether Antigravity Desktop is currently the frontmost app.
type DesktopPresenceSnapshot struct {
	Supported               bool
	ScreenLocked            bool
	IdleDuration            time.Duration
	ForegroundSupported     bool
	ForegroundApp           string
	ForegroundIsAntigravity bool
	CheckedAt               time.Time

	// ForegroundBundlePath and ForegroundPID identify the frontmost app instance when the OS exposes
	// them (macOS), so a gateway can tell its own Antigravity window from another instance that shares
	// the same bundle identifier. Empty / 0 when unknown.
	ForegroundBundlePath string
	ForegroundPID        int
}

type presenceFlight struct {
	done chan struct{}
	snap DesktopPresenceSnapshot
}

// DesktopPresenceDetector caches lightweight OS desktop idle/lock/foreground probes so bursts
// of push events do not spawn repeated OS queries.
type DesktopPresenceDetector struct {
	mu       sync.Mutex
	probe    func() DesktopPresenceSnapshot
	now      func() time.Time
	cacheTTL time.Duration
	cached   DesktopPresenceSnapshot
	hasCache bool
	inflight *presenceFlight
}

// NewDesktopPresenceDetector creates a detector backed by the current OS probe.
func NewDesktopPresenceDetector() *DesktopPresenceDetector {
	return &DesktopPresenceDetector{
		probe:    probeDesktopPresenceOS,
		now:      time.Now,
		cacheTTL: presenceCacheTTL,
	}
}

// NewDesktopPresenceDetectorWithProbe creates a detector with an injectable probe (for tests).
func NewDesktopPresenceDetectorWithProbe(probe func() DesktopPresenceSnapshot) *DesktopPresenceDetector {
	return &DesktopPresenceDetector{
		probe:    probe,
		now:      time.Now,
		cacheTTL: 0,
	}
}

// Snapshot returns the latest desktop presence state, reusing a short-lived cache
// and coalescing concurrent misses via singleflight.
func (d *DesktopPresenceDetector) Snapshot() DesktopPresenceSnapshot {
	if d == nil || d.probe == nil {
		return DesktopPresenceSnapshot{Supported: false}
	}
	nowFn := d.now
	if nowFn == nil {
		nowFn = time.Now
	}
	now := nowFn()

	d.mu.Lock()
	if d.hasCache && d.cacheTTL > 0 && !d.cached.CheckedAt.IsZero() {
		elapsed := now.Sub(d.cached.CheckedAt)
		if elapsed >= 0 && elapsed < d.cacheTTL {
			snap := d.cached
			d.mu.Unlock()
			return snap
		}
	}
	if flight := d.inflight; flight != nil {
		d.mu.Unlock()
		<-flight.done
		return flight.snap
	}
	flight := &presenceFlight{done: make(chan struct{})}
	d.inflight = flight
	probeFn := d.probe
	d.mu.Unlock()

	var snap DesktopPresenceSnapshot
	defer func() {
		flight.snap = snap
		d.mu.Lock()
		if d.inflight == flight {
			d.inflight = nil
		}
		if !snap.CheckedAt.IsZero() {
			d.cached = snap
			d.hasCache = true
		}
		d.mu.Unlock()
		close(flight.done)
	}()

	snap = probeFn()
	if snap.CheckedAt.IsZero() {
		snap.CheckedAt = nowFn()
	}
	return snap
}

// IsSupported reports whether the host OS currently supports desktop activity probing.
func (d *DesktopPresenceDetector) IsSupported() bool {
	if d == nil {
		return false
	}
	return d.Snapshot().Supported
}

// IsForegroundSupported reports whether the host OS currently supports zero-prompt
// foreground application probing.
func (d *DesktopPresenceDetector) IsForegroundSupported() bool {
	if d == nil {
		return false
	}
	return d.Snapshot().ForegroundSupported
}

// EvaluatePresence returns a consistent presence evaluation from a single cached snapshot.
func (d *DesktopPresenceDetector) EvaluatePresence(idleThreshold time.Duration) (
	active bool,
	idle time.Duration,
	supported bool,
	fgSupported bool,
	fgIsAntigravity bool,
	screenLocked bool,
	fgApp string,
) {
	if idleThreshold <= 0 {
		idleThreshold = time.Duration(defaultDesktopIdleSeconds) * time.Second
	}
	return evaluatePresenceSnapshot(d.Snapshot(), idleThreshold)
}

// evaluatePresenceSnapshot is EvaluatePresence for an already-taken snapshot.
func evaluatePresenceSnapshot(snap DesktopPresenceSnapshot, idleThreshold time.Duration) (
	active bool,
	idle time.Duration,
	supported bool,
	fgSupported bool,
	fgIsAntigravity bool,
	screenLocked bool,
	fgApp string,
) {
	if idleThreshold <= 0 {
		idleThreshold = time.Duration(defaultDesktopIdleSeconds) * time.Second
	}
	if !snap.Supported {
		return false, 0, false, false, false, false, ""
	}
	if snap.ScreenLocked {
		return false, snap.IdleDuration, true, snap.ForegroundSupported, false, true, snap.ForegroundApp
	}
	return snap.IdleDuration < idleThreshold, snap.IdleDuration, true, snap.ForegroundSupported, snap.ForegroundIsAntigravity, false, snap.ForegroundApp
}

// IsDesktopActive reports whether the host desktop is unlocked and has received user input
// more recently than idleThreshold. On unsupported platforms or locked screens it returns false
// (fail-open so mobile pushes are never erroneously suppressed).
func (d *DesktopPresenceDetector) IsDesktopActive(idleThreshold time.Duration) (active bool, idle time.Duration, supported bool) {
	active, idle, supported, _, _, _, _ = d.EvaluatePresence(idleThreshold)
	return active, idle, supported
}

func clampDesktopIdleSeconds(sec int) int {
	if sec <= 0 {
		return defaultDesktopIdleSeconds
	}
	if sec < minDesktopIdleSeconds {
		return minDesktopIdleSeconds
	}
	if sec > maxDesktopIdleSeconds {
		return maxDesktopIdleSeconds
	}
	return sec
}

// clampDesktopApprovalDelaySeconds clamps approval delayed-fallback push interval into [0, 600].
// 0 explicitly means permanent mute (no delayed fallback push); negative values revert to default (30s).
func clampDesktopApprovalDelaySeconds(sec int) int {
	if sec < minDesktopApprovalDelaySeconds {
		return defaultDesktopApprovalDelaySeconds
	}
	if sec > maxDesktopApprovalDelaySeconds {
		return maxDesktopApprovalDelaySeconds
	}
	return sec
}

func configuredCustomDesktopAppPath() string {
	for _, key := range []string{"MGY_DESKTOP_APP_PATH", "MULTIGRAVITY_DESKTOP_APP_PATH"} {
		raw := strings.Trim(strings.TrimSpace(os.Getenv(key)), `"'`)
		if raw == "" || strings.ContainsAny(raw, "\r\n\x00") {
			continue
		}
		return filepath.Clean(raw)
	}
	return ""
}

func baseFromPathAnyOS(p string) string {
	p = strings.Trim(strings.TrimSpace(p), `"'`)
	if p == "" {
		return ""
	}
	if idx := strings.LastIndexAny(p, `/\`); idx != -1 {
		return p[idx+1:]
	}
	return p
}

func parseDarwinHIDIdleTime(raw string) (time.Duration, bool) {
	m := reHIDIdleTime.FindStringSubmatch(raw)
	if len(m) < 2 {
		return 0, false
	}
	ns, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil || ns < 0 {
		return 0, false
	}
	return time.Duration(ns), true
}

func parseDarwinScreenLocked(raw string) bool {
	if m := reIOConsoleLocked.FindStringSubmatch(raw); len(m) >= 2 {
		v := strings.ToLower(strings.TrimSpace(m[1]))
		if v == "yes" || v == "true" {
			return true
		}
	}
	if m := reCGScreenLocked.FindStringSubmatch(raw); len(m) >= 2 {
		v := strings.ToLower(strings.TrimSpace(m[1]))
		if v == "yes" || v == "true" || v == "1" {
			return true
		}
	}
	return false
}

func parseDarwinLSAppInfoFrontASN(raw string) string {
	m := reLSAppInfoFrontASN.FindStringSubmatch(strings.TrimSpace(raw))
	if len(m) < 2 {
		return ""
	}
	return strings.TrimSpace(m[1])
}

func parseDarwinLSAppInfoDetails(raw string) (bundleID, name, bundlePath, execPath string) {
	if m := reLSAppInfoHeaderName.FindStringSubmatch(raw); len(m) >= 2 {
		name = strings.TrimSpace(m[1])
	}
	if m := reLSAppInfoBundleID.FindStringSubmatch(raw); len(m) >= 2 {
		bundleID = strings.TrimSpace(m[1])
	}
	if m := reLSAppInfoBundlePath.FindStringSubmatch(raw); len(m) >= 2 {
		bundlePath = strings.TrimSpace(m[1])
	}
	if m := reLSAppInfoExecPath.FindStringSubmatch(raw); len(m) >= 2 {
		execPath = strings.TrimSpace(m[1])
	}
	return bundleID, name, bundlePath, execPath
}

// parseDarwinLSAppInfoPID extracts the process id from `lsappinfo info` output (0 when absent).
func parseDarwinLSAppInfoPID(raw string) int {
	m := reLSAppInfoPID.FindStringSubmatch(raw)
	if len(m) < 2 {
		return 0
	}
	pid, err := strconv.Atoi(m[1])
	if err != nil || pid <= 0 {
		return 0
	}
	return pid
}

// sameAppBundlePath compares two macOS bundle paths, ignoring case and trailing slashes
// (APFS volumes are case-insensitive by default).
func sameAppBundlePath(a, b string) bool {
	a, b = strings.TrimSpace(a), strings.TrimSpace(b)
	if a == "" || b == "" {
		return false
	}
	return strings.EqualFold(filepath.ToSlash(filepath.Clean(a)), filepath.ToSlash(filepath.Clean(b)))
}

func isDarwinAntigravityForeground(bundleID, name, bundlePath, execPath, customAppPath string) bool {
	bid := strings.ToLower(strings.TrimSpace(bundleID))
	switch bid {
	case "com.google.antigravity", "com.google.antigravity.ide":
		return true
	}

	// Never use loose substring matching on app display name (avoids false positives on Multigravity or browser tabs).
	checkBundle := func(p string) bool {
		p = strings.TrimSpace(p)
		if p == "" {
			return false
		}
		lowerP := strings.ToLower(p)
		// Normalize executable path inside an .app bundle down to the .app directory.
		if idx := strings.Index(lowerP, ".app/contents/"); idx > 0 {
			p = p[:idx+4]
			lowerP = strings.ToLower(p)
		}
		base := strings.ToLower(baseFromPathAnyOS(p))
		if base == "antigravity.app" || base == "antigravity ide.app" {
			return true
		}
		if custom := strings.TrimSpace(customAppPath); custom != "" {
			lowerCustom := strings.ToLower(filepath.ToSlash(filepath.Clean(custom)))
			if strings.ToLower(filepath.ToSlash(filepath.Clean(p))) == lowerCustom {
				return true
			}
			if !strings.HasSuffix(lowerCustom, ".app") && strings.ToLower(filepath.ToSlash(filepath.Clean(execPath))) == lowerCustom {
				return true
			}
		}
		return false
	}

	if checkBundle(bundlePath) || checkBundle(execPath) {
		return true
	}
	// Last-resort exact display name match ONLY when bundleID/paths were omitted by LaunchServices.
	if bid == "" && strings.TrimSpace(bundlePath) == "" && strings.TrimSpace(execPath) == "" {
		n := strings.ToLower(strings.TrimSpace(name))
		return n == "antigravity" || n == "antigravity ide"
	}
	return false
}

func isWindowsAntigravityForeground(imagePath, customAppPath string) bool {
	trimmed := strings.TrimSpace(imagePath)
	if trimmed == "" {
		return false
	}
	baseLower := strings.ToLower(baseFromPathAnyOS(trimmed))
	if baseLower == "cockpit-tools.exe" || baseLower == "mgy.exe" || strings.HasPrefix(baseLower, "multigravity") {
		return false
	}
	if baseLower == "antigravity.exe" || baseLower == "antigravity ide.exe" || baseLower == "antigravity-ide.exe" {
		return true
	}
	if custom := strings.TrimSpace(customAppPath); custom != "" {
		normImg := strings.ToLower(strings.ReplaceAll(trimmed, "/", `\`))
		normCustom := strings.ToLower(strings.ReplaceAll(custom, "/", `\`))
		if normImg == normCustom {
			return true
		}
		customBase := strings.ToLower(baseFromPathAnyOS(custom))
		if customBase != "" && strings.HasSuffix(customBase, ".exe") &&
			customBase != "mgy.exe" && !strings.HasPrefix(customBase, "multigravity") &&
			baseLower == customBase {
			return true
		}
	}
	return false
}

// parseWindowsDesktopNameLocked treats any named input desktop other than "Default"
// (for example "Winlogon" or "Screen-saver") as locked / non-active.
func parseWindowsDesktopNameLocked(name string) bool {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return false
	}
	return !strings.EqualFold(trimmed, "Default")
}
