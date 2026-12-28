package proxy

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// errLocalPathStatTimeout is returned when an os.Stat / os.Lstat call on a local
// project or workspace path does not complete within its bounded wait budget
// (for example, when macOS blocks the syscall waiting for an unattended TCC
// permission prompt on ~/Documents, ~/Desktop, or ~/Downloads, or when a
// network/FUSE mount stalls).
var errLocalPathStatTimeout = errors.New("local path stat timed out")

const (
	// defaultLocalPathStatTimeout bounds any single local project/workspace stat
	// so an unattended macOS TCC prompt or stalled mount cannot freeze singleflight
	// or breach Hub's 5s listTimeout.
	defaultLocalPathStatTimeout = 300 * time.Millisecond

	// localPathStatExhaustedWait caps per-path waits after a batch has already
	// spent its primary stall budget on earlier timed-out paths, still leaving
	// plenty of headroom for normal sub-millisecond SSD stats.
	localPathStatExhaustedWait = 25 * time.Millisecond

	// maxDistinctTimeoutsPerBatch stops starting brand-new slow probes within a
	// single batch pass once several independent paths have already stalled.
	maxDistinctTimeoutsPerBatch = 5
)

type localStatOp uint8

const (
	localStatOpStat localStatOp = iota
	localStatOpLstat
)

type localStatKey struct {
	op   localStatOp
	path string
}

type localStatFlight struct {
	done      chan struct{}
	startedAt time.Time
	timedOut  atomic.Bool
	fi        os.FileInfo
	err       error
	scopeKey  string
}

type localPathStatGuard struct {
	mu            sync.Mutex
	flights       map[localStatKey]*localStatFlight
	stalledScopes map[string]*localStatFlight

	// Optional test overrides (protected by mu; never invoked while holding mu).
	statFn         func(string) (os.FileInfo, error)
	lstatFn        func(string) (os.FileInfo, error)
	timeout        time.Duration
	goosOverride   string
	lateCompleteFn func(cleanPath, scopeKey string, elapsed time.Duration, err error)
}

var defaultLocalPathStatGuard = &localPathStatGuard{
	lateCompleteFn: onLocalPathStatLateComplete,
}

func (g *localPathStatGuard) effectiveTimeoutLocked() time.Duration {
	if g.timeout > 0 {
		return g.timeout
	}
	return defaultLocalPathStatTimeout
}

func (g *localPathStatGuard) effectiveGOOSLocked() string {
	if g.goosOverride != "" {
		return g.goosOverride
	}
	return runtime.GOOS
}

func (g *localPathStatGuard) effectiveFnLocked(op localStatOp) func(string) (os.FileInfo, error) {
	if op == localStatOpLstat {
		if g.lstatFn != nil {
			return g.lstatFn
		}
		return os.Lstat
	}
	if g.statFn != nil {
		return g.statFn
	}
	return os.Stat
}

// normalizeDarwinComparePath produces a case-folded slash path for macOS TCC scope matching
// without calling filepath.EvalSymlinks (which would itself trigger TCC on protected folders).
func normalizeDarwinComparePath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	clean := strings.ToLower(filepath.ToSlash(filepath.Clean(p)))
	if clean == "/private/var" || strings.HasPrefix(clean, "/private/var/") {
		clean = strings.TrimPrefix(clean, "/private")
	} else if clean == "/private/tmp" || strings.HasPrefix(clean, "/private/tmp/") {
		clean = strings.TrimPrefix(clean, "/private")
	}
	return strings.TrimRight(clean, "/")
}

// tccProtectedScopeForOS returns a canonical scope key when cleanPath falls inside a
// macOS TCC-protected user directory (~/Documents, ~/Desktop, ~/Downloads, iCloud Drive,
// ~/Library/CloudStorage/<provider>, or /Volumes/<name>). Once any stat inside a TCC scope
// stalls past the timeout, sibling paths in the same scope share the same OS permission
// prompt and degrade in 0ms without spawning additional stuck goroutines.
func tccProtectedScopeForOS(goos, home, cleanPath string) string {
	if goos != "darwin" {
		return ""
	}
	normPath := normalizeDarwinComparePath(cleanPath)
	if normPath == "" {
		return ""
	}
	if strings.HasPrefix(normPath, "/volumes/") {
		rest := strings.TrimPrefix(normPath, "/volumes/")
		if rest != "" {
			vol := rest
			if idx := strings.IndexByte(rest, '/'); idx >= 0 {
				vol = rest[:idx]
			}
			if vol != "" {
				return "tcc:volume:/volumes/" + vol
			}
		}
	}
	normHome := normalizeDarwinComparePath(home)
	if normHome == "" || normHome == "/" {
		return ""
	}
	if !strings.HasPrefix(normPath, normHome+"/") {
		return ""
	}
	rel := strings.TrimPrefix(normPath, normHome+"/")
	if rel == "" {
		return ""
	}
	for _, folder := range []string{"documents", "desktop", "downloads"} {
		if rel == folder || strings.HasPrefix(rel, folder+"/") {
			return "tcc:" + folder + ":" + normHome + "/" + folder
		}
	}
	if rel == "library/mobile documents" || strings.HasPrefix(rel, "library/mobile documents/") {
		return "tcc:icloud:" + normHome + "/library/mobile documents"
	}
	if strings.HasPrefix(rel, "library/cloudstorage/") {
		rest := strings.TrimPrefix(rel, "library/cloudstorage/")
		if rest != "" {
			provider := rest
			if idx := strings.IndexByte(rest, '/'); idx >= 0 {
				provider = rest[:idx]
			}
			if provider != "" {
				return "tcc:cloudstorage:" + normHome + "/library/cloudstorage/" + provider
			}
		}
	}
	return ""
}

func (g *localPathStatGuard) do(op localStatOp, rawPath string, maxWait time.Duration) (os.FileInfo, error) {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return nil, os.ErrNotExist
	}
	cleanPath := filepath.Clean(trimmed)
	keyPath := canonicalLocalPathKey(cleanPath)
	if keyPath == "" {
		keyPath = cleanPath
	}
	key := localStatKey{op: op, path: keyPath}
	home, _ := os.UserHomeDir()

	g.mu.Lock()
	baseTimeout := g.effectiveTimeoutLocked()
	waitBudget := baseTimeout
	if maxWait > 0 && maxWait < waitBudget {
		waitBudget = maxWait
	}
	goos := g.effectiveGOOSLocked()
	scopeKey := tccProtectedScopeForOS(goos, home, cleanPath)

	// 1. Reuse existing in-flight probe for the exact same (op, path): never spawn
	// duplicate goroutines while a previous syscall is still blocked in the kernel.
	if existing := g.flights[key]; existing != nil {
		g.mu.Unlock()
		return g.awaitFlight(key, existing, waitBudget, baseTimeout)
	}

	// 2. If another probe inside the same macOS TCC scope is already actively stalled
	// waiting on an unattended permission dialog, short-circuit immediately in 0ms
	// without spawning another blocked goroutine.
	if scopeKey != "" {
		if stalled := g.stalledScopes[scopeKey]; stalled != nil && stalled.timedOut.Load() {
			select {
			case <-stalled.done:
				// Scope just unblocked; clear stale entry and proceed normally.
				delete(g.stalledScopes, scopeKey)
			default:
				g.mu.Unlock()
				return nil, errLocalPathStatTimeout
			}
		}
	}

	fn := g.effectiveFnLocked(op)
	lateFn := g.lateCompleteFn
	fl := &localStatFlight{
		done:      make(chan struct{}),
		startedAt: time.Now(),
		scopeKey:  scopeKey,
	}
	if g.flights == nil {
		g.flights = make(map[localStatKey]*localStatFlight, 8)
	}
	g.flights[key] = fl
	g.mu.Unlock()

	go func() {
		fi, err := fn(cleanPath)
		elapsed := time.Since(fl.startedAt)
		fl.fi = fi
		fl.err = err

		g.mu.Lock()
		if g.flights[key] == fl {
			delete(g.flights, key)
		}
		if fl.scopeKey != "" && g.stalledScopes[fl.scopeKey] == fl {
			delete(g.stalledScopes, fl.scopeKey)
		}
		wasTimedOut := fl.timedOut.Load()
		g.mu.Unlock()

		close(fl.done)

		if wasTimedOut && lateFn != nil {
			lateFn(cleanPath, fl.scopeKey, elapsed, err)
		}
	}()

	return g.awaitFlight(key, fl, waitBudget, baseTimeout)
}

func (g *localPathStatGuard) awaitFlight(key localStatKey, fl *localStatFlight, waitBudget, baseTimeout time.Duration) (os.FileInfo, error) {
	// Fast non-blocking check first (covers already-completed probes with zero timer allocation).
	select {
	case <-fl.done:
		return fl.fi, fl.err
	default:
	}

	if fl.timedOut.Load() {
		select {
		case <-fl.done:
			return fl.fi, fl.err
		default:
			return nil, errLocalPathStatTimeout
		}
	}

	remaining := baseTimeout - time.Since(fl.startedAt)
	reachedBase := remaining <= 0
	if !reachedBase && waitBudget > 0 && waitBudget < remaining {
		remaining = waitBudget
	}
	if remaining <= 0 {
		g.markFlightTimedOut(key, fl)
		select {
		case <-fl.done:
			return fl.fi, fl.err
		default:
			return nil, errLocalPathStatTimeout
		}
	}

	timer := time.NewTimer(remaining)
	select {
	case <-fl.done:
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		return fl.fi, fl.err
	case <-timer.C:
		if time.Since(fl.startedAt) >= baseTimeout {
			g.markFlightTimedOut(key, fl)
		}
		select {
		case <-fl.done:
			return fl.fi, fl.err
		default:
			return nil, errLocalPathStatTimeout
		}
	}
}

func (g *localPathStatGuard) markFlightTimedOut(key localStatKey, fl *localStatFlight) {
	firstTimeout := fl.timedOut.CompareAndSwap(false, true)
	if fl.scopeKey != "" {
		g.mu.Lock()
		if g.flights[key] == fl {
			if g.stalledScopes == nil {
				g.stalledScopes = make(map[string]*localStatFlight, 4)
			}
			if g.stalledScopes[fl.scopeKey] == nil {
				g.stalledScopes[fl.scopeKey] = fl
			}
		}
		g.mu.Unlock()
	}
	if firstTimeout {
		scopeLabel := fl.scopeKey
		if parts := strings.SplitN(fl.scopeKey, ":", 3); len(parts) >= 2 {
			scopeLabel = parts[0] + ":" + parts[1]
		}
		slog.Warn("[Proxy] local path stat timed out; degrading gracefully (possible macOS TCC permission prompt or stalled mount)",
			"path", filepath.Base(key.path),
			"scope", scopeLabel,
		)
	}
}

// isStalled reports whether path already has an active timed-out flight or belongs to
// an actively stalled macOS TCC scope.
func (g *localPathStatGuard) isStalled(op localStatOp, rawPath string) bool {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return false
	}
	cleanPath := filepath.Clean(trimmed)
	keyPath := canonicalLocalPathKey(cleanPath)
	if keyPath == "" {
		keyPath = cleanPath
	}
	key := localStatKey{op: op, path: keyPath}
	home, _ := os.UserHomeDir()

	g.mu.Lock()
	defer g.mu.Unlock()

	if existing := g.flights[key]; existing != nil && existing.timedOut.Load() {
		select {
		case <-existing.done:
		default:
			return true
		}
	}
	scopeKey := tccProtectedScopeForOS(g.effectiveGOOSLocked(), home, cleanPath)
	if scopeKey != "" {
		if stalled := g.stalledScopes[scopeKey]; stalled != nil && stalled.timedOut.Load() {
			select {
			case <-stalled.done:
			default:
				return true
			}
		}
	}
	return false
}

// localStatBatch bounds cumulative stall time across a loop of local directory checks
// (e.g., scanning project configs or workspaceStorage) while ensuring healthy local paths
// still succeed even after earlier paths stall.
type localStatBatch struct {
	guard          *localPathStatGuard
	startedAt      time.Time
	perPathTimeout time.Duration
	batchBudget    time.Duration
	timeouts       int
}

func newLocalStatBatch() *localStatBatch {
	return newLocalStatBatchForGuard(defaultLocalPathStatGuard)
}

func newLocalStatBatchForGuard(g *localPathStatGuard) *localStatBatch {
	g.mu.Lock()
	perPath := g.effectiveTimeoutLocked()
	g.mu.Unlock()
	return &localStatBatch{
		guard:          g,
		startedAt:      time.Now(),
		perPathTimeout: perPath,
		batchBudget:    3 * perPath,
	}
}

func (b *localStatBatch) Stat(path string) (os.FileInfo, error) {
	return b.do(localStatOpStat, path)
}

func (b *localStatBatch) Lstat(path string) (os.FileInfo, error) {
	return b.do(localStatOpLstat, path)
}

func (b *localStatBatch) do(op localStatOp, path string) (os.FileInfo, error) {
	if b == nil {
		return defaultLocalPathStatGuard.do(op, path, 0)
	}
	// Already stalled path or TCC scope returns in 0ms without consuming batch timeout slots.
	if b.guard.isStalled(op, path) {
		return nil, errLocalPathStatTimeout
	}
	wait := b.perPathTimeout
	if b.timeouts > 0 {
		remaining := b.batchBudget - time.Since(b.startedAt)
		if remaining <= 0 {
			if b.timeouts >= maxDistinctTimeoutsPerBatch {
				return nil, errLocalPathStatTimeout
			}
			wait = localPathStatExhaustedWait
			if b.perPathTimeout < wait {
				wait = b.perPathTimeout
			}
		} else if remaining < wait {
			wait = remaining
			minWait := localPathStatExhaustedWait
			if b.perPathTimeout < minWait {
				minWait = b.perPathTimeout
			}
			if wait < minWait {
				wait = minWait
			}
		}
	}
	fi, err := b.guard.do(op, path, wait)
	if errors.Is(err, errLocalPathStatTimeout) {
		b.timeouts++
	}
	return fi, err
}

func statLocalPathBounded(path string) (os.FileInfo, error) {
	return defaultLocalPathStatGuard.do(localStatOpStat, path, 0)
}

func lstatLocalPathBounded(path string) (os.FileInfo, error) {
	return defaultLocalPathStatGuard.do(localStatOpLstat, path, 0)
}

func onLocalPathStatLateComplete(cleanPath, scopeKey string, elapsed time.Duration, err error) {
	// Expire short-lived local path caches so that if the user clicks "Allow" (or
	// "Don't Allow") on a macOS TCC prompt later, the next request observes the
	// unblocked result immediately instead of serving stale degraded data.
	geminiCfgCacheMu.Lock()
	cachedGeminiCfgProjAt = time.Time{}
	geminiCfgCacheMu.Unlock()

	cachedStateDBMu.Lock()
	cachedStateDBMTime = time.Time{}
	cachedStateDBItems = nil
	cachedStateDBMu.Unlock()

	gitRepoRootFastMu.Lock()
	clear(gitRepoRootFastCache)
	gitRepoRootFastMu.Unlock()

	key := canonicalLocalPathKey(cleanPath)
	slowAutoRootNegMu.Lock()
	if scopeKey != "" {
		home, _ := os.UserHomeDir()
		for k := range slowAutoRootNeg {
			if tccProtectedScopeForOS("darwin", home, k) == scopeKey {
				delete(slowAutoRootNeg, k)
			}
		}
	} else if key != "" {
		delete(slowAutoRootNeg, key)
	}
	slowAutoRootNegMu.Unlock()

	// For non-permission late mount errors (e.g. a hung SMB/NFS share that finally
	// errored out after seconds), keep the slow-failure negative cache warm.
	if err != nil && !errors.Is(err, os.ErrPermission) && elapsed >= slowAutoWorkspaceRootDelay {
		recordSlowAutoWorkspaceRootFailure(cleanPath, elapsed, time.Now())
	}
}
