package notifier

import (
	"sync"
	"time"
)

const (
	defaultDesktopIdleSeconds = 60
	minDesktopIdleSeconds     = 10
	maxDesktopIdleSeconds     = 3600
	presenceCacheTTL          = 3 * time.Second
)

// DesktopPresenceSnapshot captures whether the host desktop currently has an active,
// unlocked local user session and how long keyboard/mouse input has been idle.
type DesktopPresenceSnapshot struct {
	Supported    bool
	ScreenLocked bool
	IdleDuration time.Duration
	CheckedAt    time.Time
}

// DesktopPresenceDetector caches lightweight OS desktop idle/lock probes so bursts of
// push events do not spawn repeated OS queries.
type DesktopPresenceDetector struct {
	mu       sync.Mutex
	probe    func() DesktopPresenceSnapshot
	now      func() time.Time
	cacheTTL time.Duration
	cached   DesktopPresenceSnapshot
	hasCache bool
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

// Snapshot returns the latest desktop presence state, reusing a short-lived cache.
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
	if d.hasCache && d.cacheTTL > 0 && now.Sub(d.cached.CheckedAt) < d.cacheTTL {
		snap := d.cached
		d.mu.Unlock()
		return snap
	}
	probeFn := d.probe
	d.mu.Unlock()

	snap := probeFn()
	if snap.CheckedAt.IsZero() {
		snap.CheckedAt = now
	}

	d.mu.Lock()
	d.cached = snap
	d.hasCache = true
	d.mu.Unlock()
	return snap
}

// IsDesktopActive reports whether the host desktop is unlocked and has received user input
// more recently than idleThreshold. On unsupported platforms or locked screens it returns false
// (fail-open so mobile pushes are never erroneously suppressed).
func (d *DesktopPresenceDetector) IsDesktopActive(idleThreshold time.Duration) (active bool, idle time.Duration, supported bool) {
	if idleThreshold <= 0 {
		idleThreshold = time.Duration(defaultDesktopIdleSeconds) * time.Second
	}
	snap := d.Snapshot()
	if !snap.Supported {
		return false, 0, false
	}
	if snap.ScreenLocked {
		return false, snap.IdleDuration, true
	}
	return snap.IdleDuration < idleThreshold, snap.IdleDuration, true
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
