package notifier

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/proxy"
)

const (
	actionNotifyCooldown          = 20 * time.Second
	pendingApprovalPollTTL        = 2 * time.Hour
	staleWaitingApprovalMaxAge    = 6 * time.Hour
	staleRunningSummaryMaxAge     = 12 * time.Hour
	watcherAlertQueueSize         = 64
	watcherAlertWorkers           = 4
	watcherDetailFetchConcurrency = 4
	defaultCacheGuardInterval     = 15 * time.Second
	defaultSwarmIdleGrace         = 8 * time.Second
	swarmRecentActivityWindow     = 15 * time.Minute
	defaultSoftBgHoldTTL          = 10 * time.Minute
)

type sessionTrackingState struct {
	lastStatus                string
	lastSteps                 int
	lastSummaryModNano        int64
	lastSummaryReadNano       int64
	runStartSteps             int
	title                     string
	waitingForBackground      bool
	waitingBgSince            time.Time
	wasWaitingSwarm           bool
	swarmIdleSince            time.Time
	swarmLastModNano          int64
	pendingFailureSince       time.Time
	pendingFailureLastAt      time.Time
	pendingFailureSig         string
	pendingFailureNotifiedSig string
	pendingApprovalKey        string
	pendingApprovalSince      time.Time
	baselineWaiting           bool
	baselineRunning           bool
	baselineStaleRunning      bool
	baselineStaleProbed       bool
	failedApprovalKey         string
	pendingApprovalRetry      bool
	fetchRetryCount           int
	actionRetryAfter          time.Time
	lastCacheGuardCheckAt     time.Time
	lastProgressAt            time.Time
	lastProgressSig           string
	lastStallAlertedSig       string
	failedStallAlertSig       string
	lastUpdated               time.Time
	idleSince                 time.Time
}

// Watcher continuously monitors Antigravity sessions in the background
// to detect when tasks complete or require user approvals.
type Watcher struct {
	mu                      sync.RWMutex
	proxy                   *proxy.Proxy
	notifier                *Notifier
	knownSessions           map[string]*sessionTrackingState
	hasInitialSync          bool
	initialSyncAt           time.Time
	lastActivityAt          time.Time
	onActivity              func(active bool)
	alertCh                 chan func()
	running                 bool
	cacheGuardInterval      time.Duration
	stallThreshold          time.Duration
	stallBgThreshold        time.Duration
	swarmIdleGrace          time.Duration
	softBgHoldTTL           time.Duration
	retryFailureGrace       time.Duration
	retryFailureGraceSet    bool
	autoCompactEvalInterval time.Duration
	lastAutoCompactEvalAt   time.Time
	autoCompactMeterCache   map[string]autoCompactMeterCacheEntry
	nowFunc                 func() time.Time
}

func (w *Watcher) now() time.Time {
	if w != nil && w.nowFunc != nil {
		return w.nowFunc()
	}
	return time.Now()
}

func (w *Watcher) effectiveCacheGuardInterval() time.Duration {
	if w.cacheGuardInterval > 0 {
		return w.cacheGuardInterval
	}
	return defaultCacheGuardInterval
}

func (w *Watcher) effectiveSwarmIdleGrace() time.Duration {
	if w != nil && w.swarmIdleGrace > 0 {
		return w.swarmIdleGrace
	}
	return defaultSwarmIdleGrace
}

func (w *Watcher) effectiveSoftBgHoldTTL() time.Duration {
	if w != nil && w.softBgHoldTTL > 0 {
		return w.softBgHoldTTL
	}
	return defaultSoftBgHoldTTL
}

// SetRetryFailureGrace overrides the observation/debounce grace window for recoverable
// network or backoff retry errors. Passing 0 disables the grace window; passing a negative
// duration restores the default/MGY_RETRY_FAILURE_GRACE_SECONDS setting.
func (w *Watcher) SetRetryFailureGrace(d time.Duration) {
	if w == nil {
		return
	}
	w.mu.Lock()
	if d < 0 {
		w.retryFailureGrace = 0
		w.retryFailureGraceSet = false
	} else {
		w.retryFailureGrace = d
		w.retryFailureGraceSet = true
	}
	w.mu.Unlock()
}

func (w *Watcher) effectiveRetryFailureGrace() time.Duration {
	if w != nil {
		w.mu.RLock()
		set := w.retryFailureGraceSet
		val := w.retryFailureGrace
		w.mu.RUnlock()
		if set {
			return val
		}
	}
	return DefaultRetryFailureGrace()
}

// failureProgressSignature fingerprints concrete trajectory progress (steps, tools, messages,
// active generating steps, and trailing recoverable error text) without depending on the top-level
// run status enum, so a status flip (RUNNING -> ERROR) on the exact same stalled step preserves
// the ongoing grace deadline while new retry attempts or streaming output advance the signature.
func failureProgressSignature(steps int, details *proxy.TrajectoryDetails) string {
	if details == nil {
		return fmt.Sprintf("s:%d", steps)
	}
	totalSteps := details.TotalSteps
	if totalSteps <= 0 {
		totalSteps = steps
	}
	var b strings.Builder
	fmt.Fprintf(&b, "s:%d/t:%d|m:%d", totalSteps, details.TotalTools, len(details.AllMessages))
	start := len(details.AllMessages) - 2
	if start < 0 {
		start = 0
	}
	for i := start; i < len(details.AllMessages); i++ {
		m := details.AllMessages[i]
		fmt.Fprintf(&b, "|%s:%s:%d:%d:%d:%d", m.ID, m.Type, len(m.Text), len(m.Thinking), m.AttemptCount, len(m.ToolDetails))
	}
	if len(details.Steps) > 0 {
		lastUser := proxy.LastUserInputIndex(details.Steps)
		activeSteps := 0
		for i := lastUser + 1; i < len(details.Steps); i++ {
			st := details.Steps[i].Status
			if st == "CORTEX_STEP_STATUS_GENERATING" || st == "CORTEX_STEP_STATUS_RUNNING" || st == "CORTEX_STEP_STATUS_PENDING" {
				activeSteps++
			}
		}
		fmt.Fprintf(&b, "|a:%d", activeSteps)
	}
	if te, ok := proxy.TrailingRecoverableError(details); ok && te != "" {
		b.WriteString("|e:")
		b.WriteString(te)
	}
	return b.String()
}

// hasHardLiveProgressSignals reports whether a non-RUNNING session has concrete live runtime work
// (active non-daemon commands, running/pending steps, active subagents, or actively working Swarm workers),
// as opposed to soft heuristic completion holds (transitional sentences / stale summary flags).
func hasHardLiveProgressSignals(details *proxy.TrajectoryDetails, sig CascadeProgressSignals) bool {
	if sig.HasRunningSubagents {
		return true
	}
	if sig.SwarmState != nil && sig.SwarmState.IsActivelyWorking() {
		return true
	}
	if details == nil {
		return false
	}
	if proxy.HasActiveNonDaemonTasks(details.RunningTasks) {
		return true
	}
	if active, _ := hasActiveCurrentTurnStep(details.Steps); active {
		return true
	}
	return false
}

func (w *Watcher) effectiveStallThreshold() time.Duration {
	if w.stallThreshold > 0 {
		return w.stallThreshold
	}
	mins := DefaultStallAlertMinutes()
	if mins <= 0 {
		return 0
	}
	return time.Duration(mins) * time.Minute
}

func (w *Watcher) effectiveStallBgThreshold() time.Duration {
	if w.stallBgThreshold > 0 {
		return w.stallBgThreshold
	}
	mins := DefaultStallBgAlertMinutes()
	if mins <= 0 {
		return 0
	}
	return time.Duration(mins) * time.Minute
}

func hasActiveBackgroundCommand(tasks []proxy.RunningTaskItem) bool {
	for _, t := range tasks {
		if t.IsDaemon {
			continue
		}
		if strings.TrimSpace(t.CommandLine) != "" ||
			strings.TrimSpace(t.LogURI) != "" ||
			strings.TrimSpace(t.ToolSummary) != "" ||
			strings.TrimSpace(t.ToolAction) != "" {
			return true
		}
	}
	return false
}

func progressSignatureForDetails(steps int, details *proxy.TrajectoryDetails) string {
	if details == nil {
		return fmt.Sprintf("s:%d", steps)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "s:%d/%d/t:%d|f:%s@%s", steps, details.TotalSteps, details.TotalTools, details.ActiveFocus, details.ActiveFocusStarted)
	if details.ActivePlan != nil {
		fmt.Fprintf(&b, "|p:%d/%d/%d", details.ActivePlan.DoneCount, details.ActivePlan.TotalCount, len(details.ActivePlan.Items))
		for _, ps := range details.ActivePlan.Items {
			b.WriteByte(',')
			b.WriteString(ps.Status)
		}
	}
	fmt.Fprintf(&b, "|m:%d", len(details.AllMessages))
	if n := len(details.AllMessages); n > 0 {
		last := details.AllMessages[n-1]
		fmt.Fprintf(&b, "(%s:%d:%d:%d)", last.ID, len(last.Text), len(last.Thinking), len(last.ToolDetails))
	}
	if len(details.RunningTasks) > 0 {
		fmt.Fprintf(&b, "|rt:%d", len(details.RunningTasks))
		for _, rt := range details.RunningTasks {
			b.WriteByte(',')
			b.WriteString(rt.ID)
			fmt.Fprintf(&b, ":%d", rt.StepIndex)
		}
	}
	return b.String()
}

// NewWatcher creates a new background Watcher instance.
func NewWatcher(p *proxy.Proxy, n *Notifier) *Watcher {
	w := &Watcher{
		proxy:         p,
		notifier:      n,
		knownSessions: make(map[string]*sessionTrackingState),
	}
	if p != nil && n != nil {
		n.SetUpstreamCLIChecker(p.IsCLIUpstream)
		n.SetUpstreamAppIdentityResolver(p.UpstreamDesktopAppIdentity)
		n.SetRemoteHostResolver(p.RemoteControlHostForCascade)
		n.SetCompactRunningChecker(func(details *proxy.TrajectoryDetails) bool {
			if details == nil {
				return false
			}
			if p.IsCompactInFlightForDetails(details.CascadeID, details, w.now()) {
				return true
			}
			return proxy.IsCompactTurnRunning(details, 0)
		})
		n.SetTrajectoryAlertGuard(func(details *proxy.TrajectoryDetails, approvalKey string) (bool, bool, bool) {
			if details == nil || details.CascadeID == "" {
				return false, false, false
			}
			w.mu.RLock()
			st := w.knownSessions[details.CascadeID]
			if st != nil {
				staleRunning := st.baselineStaleRunning
				retryArmed := st.pendingApprovalRetry
				sameOrBaselineApproval := approvalKey != "" && !retryArmed &&
					(st.pendingApprovalKey == approvalKey || st.baselineWaiting || st.baselineRunning)
				stallAlerted := st.lastStallAlertedSig != ""
				w.mu.RUnlock()
				if staleRunning {
					return true, true, true
				}
				if sameOrBaselineApproval {
					return true, true, false
				}
				if stallAlerted {
					return false, true, false
				}
				return false, false, false
			}
			w.mu.RUnlock()
			if ts := latestTrajectoryStepTimestamp(details); !ts.IsZero() && w.now().Sub(ts) > staleWaitingApprovalMaxAge {
				return true, true, true
			}
			return false, false, false
		})
		n.SetApprovalPendingVerifier(func(cascadeID, approvalKey string) (bool, *proxy.TrajectoryDetails) {
			if proxy.IsCascadeDeletedOrEvicted(cascadeID) {
				return false, nil
			}
			details, err := p.FetchTrajectoryDetails(cascadeID, 250*time.Millisecond)
			if err != nil || details == nil {
				if errors.Is(err, proxy.ErrUpstreamCascadeNotFound) || proxy.IsCascadeDeletedOrEvicted(cascadeID) {
					return false, nil
				}
				// Transient fetch error -> fail-open so urgent delayed approvals are never silently lost.
				return true, nil
			}
			curKey := approvalKeyForDetails(details)
			if curKey == "" {
				return false, details
			}
			if approvalKey != "" && curKey != approvalKey {
				return false, details
			}
			return true, details
		})
	}
	return w
}

// SetOnActivityChange registers a callback invoked after each scan with whether any
// Antigravity session on this host is currently running or waiting on a background task.
func (w *Watcher) SetOnActivityChange(fn func(active bool)) {
	if w == nil {
		return
	}
	w.mu.Lock()
	w.onActivity = fn
	w.mu.Unlock()
}

func (w *Watcher) notifyActivity(active bool) {
	w.mu.RLock()
	fn := w.onActivity
	w.mu.RUnlock()
	if fn != nil {
		fn(active)
	}
}

// IdleSince reports the timestamp since which no Antigravity session on this host has been
// running or advancing steps. It returns (_, false) if the watcher has not completed its
// initial sync or if any session is currently running / waiting on a background task.
func (w *Watcher) IdleSince() (time.Time, bool) {
	if w == nil {
		return time.Time{}, false
	}
	w.mu.RLock()
	defer w.mu.RUnlock()
	if !w.hasInitialSync {
		return time.Time{}, false
	}
	for _, st := range w.knownSessions {
		if (st.lastStatus == "CASCADE_RUN_STATUS_RUNNING" && !st.baselineStaleRunning) || st.waitingForBackground || !st.pendingFailureSince.IsZero() {
			return time.Time{}, false
		}
	}
	since := w.initialSyncAt
	if w.lastActivityAt.After(since) {
		since = w.lastActivityAt
	}
	if since.IsZero() {
		return time.Time{}, false
	}
	return since, true
}

// dispatchAlert dispatches high-priority state-transition notifications (Action / Proceed / Completed / Failed / EndSession)
// to the dedicated multi-worker alert pool, isolated from routine Live Activity updates.
// Returns false if the bounded queue is full so callers can retain previous state and retry on the next tick.
func (w *Watcher) dispatchAlert(fn func()) bool {
	w.mu.RLock()
	ch := w.alertCh
	w.mu.RUnlock()
	if ch == nil {
		// Synchronous fallback for direct unit-test scanOnce() calls
		fn()
		return true
	}
	select {
	case ch <- fn:
		return true
	default:
		slog.Warn("[Watcher] Critical alert dispatch queue full, deferring state transition for next tick retry")
		return false
	}
}

// dispatchLiveUpdate routes routine Live Activity updates to the per-cascade single-slot latest-wins coalescer
// and any attached Hub relay hook.
func (w *Watcher) dispatchLiveUpdate(details *proxy.TrajectoryDetails) {
	if details == nil || w.notifier == nil {
		return
	}
	w.mu.RLock()
	ch := w.alertCh
	w.mu.RUnlock()
	la := w.notifier.LiveActivity()
	if ch == nil {
		snap := *details
		if la != nil && la.IsActive() {
			la.SyncFromDetails(context.Background(), &snap)
		}
		w.notifier.mu.RLock()
		hook := w.notifier.hubLiveUpdate
		w.notifier.mu.RUnlock()
		if hook != nil {
			hook(&snap)
		}
		return
	}
	w.notifier.EmitLiveUpdate(details)
}

// dispatchExistingLiveUpdate updates already-active Live Activities without ever emitting a
// Push-to-Start ("start") event (used for baseline-seeded approvals, unchanged waiting prompts,
// and frozen stalled sessions so dismissed cards never spontaneously resurrect).
func (w *Watcher) dispatchExistingLiveUpdate(details *proxy.TrajectoryDetails) {
	if details == nil || w.notifier == nil {
		return
	}
	w.mu.RLock()
	ch := w.alertCh
	w.mu.RUnlock()
	la := w.notifier.LiveActivity()
	if ch == nil {
		snap := *details
		if la != nil && la.IsActive() {
			la.SyncExistingFromDetails(context.Background(), &snap)
		}
		w.notifier.mu.RLock()
		hook := w.notifier.hubExistingLiveUpdate
		w.notifier.mu.RUnlock()
		if hook != nil {
			hook(&snap)
		}
		return
	}
	w.notifier.EmitExistingLiveUpdate(details)
}

// emitVoiceTaskReport schedules a fallback spoken report on any active /voice/ws session for
// cascadeID when the session reaches a terminal or approval state.
func (w *Watcher) emitVoiceTaskReport(cascadeID, eventType, title, fallbackTitle, summary string, totalSteps int, dedupKey string) {
	if w == nil || w.proxy == nil || !proxy.IsVoiceCallActive(cascadeID) {
		return
	}
	redacted := w.notifier != nil && w.notifier.Redacted()
	cleanTitle := ""
	cleanSummary := ""
	if !redacted {
		resolvedTitle := strings.TrimSpace(title)
		if resolvedTitle == "" || resolvedTitle == MsgUntitledSession {
			resolvedTitle = strings.TrimSpace(fallbackTitle)
		}
		if t := SanitizePushText(resolvedTitle); t != "" && t != MsgUntitledSession {
			cleanTitle = t
		}
		if s := SanitizePushText(strings.TrimSpace(summary)); s != "" {
			cleanSummary = s
		}
	}
	w.proxy.NotifyVoiceTaskEvent(proxy.VoiceTaskReportEvent{
		CascadeID: cascadeID,
		EventType: eventType,
		Title:     cleanTitle,
		Summary:   cleanSummary,
		StepCount: totalSteps,
		DedupKey:  dedupKey,
	})
}

// dispatchApprovalAlert enqueues an approval/proceed push alert and rolls back pendingApprovalKey
// + schedules a retry after actionNotifyCooldown if delivery fails transiently.
func (w *Watcher) dispatchApprovalAlert(pState *sessionTrackingState, appKey string, sendFn func() error) bool {
	if w == nil || sendFn == nil {
		return true
	}
	if pState != nil {
		w.mu.Lock()
		if appKey != "" && pState.failedApprovalKey == appKey {
			pState.failedApprovalKey = ""
		}
		pState.pendingApprovalRetry = false
		w.mu.Unlock()
	}
	return w.dispatchAlert(func() {
		if err := sendFn(); err != nil && pState != nil {
			w.mu.Lock()
			if appKey != "" {
				if pState.pendingApprovalKey == appKey {
					pState.pendingApprovalKey = ""
					pState.pendingApprovalSince = time.Time{}
				}
				// Always record failedApprovalKey so if sendFn failed before the caller commits
				// prev.pendingApprovalKey = nextPendingKey (e.g. when prev.pendingApprovalKey already
				// matched appKey from a prior RUNNING tick), the post-loop commit clears it cleanly.
				pState.failedApprovalKey = appKey
			}
			pState.pendingApprovalRetry = true
			pState.actionRetryAfter = w.now().Add(actionNotifyCooldown)
			w.mu.Unlock()
		}
	})
}

// Start initiates the background monitoring loop in a separate goroutine.
// Repeated calls while already active are ignored; once ctx exits, Start may be called again.
func (w *Watcher) Start(ctx context.Context) {
	w.mu.RLock()
	hasActivityHook := w.onActivity != nil
	alreadyRunning := w.running
	w.mu.RUnlock()
	if alreadyRunning {
		return
	}
	if !w.notifier.IsEnabled() && !w.notifier.HasLiveEndTargets() && !w.notifier.CanActivateDynamically() && !w.hasPersistentCacheAudit() && !hasActivityHook {
		return
	}
	w.mu.Lock()
	if w.running {
		w.mu.Unlock()
		return
	}
	w.running = true
	w.mu.Unlock()
	go w.run(ctx)
}

func (w *Watcher) hasPersistentCacheAudit() bool {
	if w == nil || w.notifier == nil || !w.notifier.IsCacheMissMonitoringActive() {
		return false
	}
	aud := w.notifier.CacheMissAuditor()
	return aud != nil && (aud.ReportPath() != "" || aud.StatePath() != "")
}

func (w *Watcher) run(ctx context.Context) {
	alertCh := make(chan func(), watcherAlertQueueSize)
	w.mu.Lock()
	w.alertCh = alertCh
	w.mu.Unlock()
	defer func() {
		w.mu.Lock()
		if w.alertCh == alertCh {
			w.alertCh = nil
		}
		w.running = false
		w.mu.Unlock()
	}()
	for i := 0; i < watcherAlertWorkers; i++ {
		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case fn := <-alertCh:
					if fn != nil {
						fn()
					}
				}
			}
		}()
	}

	w.notifier.reopenDeferredApprovals()

	cleanupTicker := time.NewTicker(15 * time.Minute)
	defer cleanupTicker.Stop()
	defer w.notifier.CloseDeferredApprovals()

	scanTicker := time.NewTicker(3500 * time.Millisecond)
	defer scanTicker.Stop()

	sumWake, unsubSum := w.proxy.SubscribeSummaryUpdates()
	defer unsubSum()

	maxAge := 1500 * time.Millisecond
	lastReactiveScan := time.Time{}
	adjustScanCadence := func(runningCount int) {
		if runningCount > 0 {
			maxAge = 400 * time.Millisecond
			if w.proxy.IsReactiveSummariesLive() {
				scanTicker.Reset(2500 * time.Millisecond)
			} else {
				scanTicker.Reset(1500 * time.Millisecond)
			}
		} else {
			maxAge = 1500 * time.Millisecond
			scanTicker.Reset(5000 * time.Millisecond)
		}
	}
	for {
		select {
		case <-ctx.Done():
			slog.Info("[Watcher] Session watcher stopped")
			return
		case <-cleanupTicker.C:
			w.notifier.Dedup().Cleanup(4 * time.Hour)
			w.notifier.CleanupDeferredState(4 * time.Hour)
			if la := w.notifier.LiveActivity(); la != nil {
				la.CleanupStaleTracks(4 * time.Hour)
			}
			if aud := w.notifier.CacheMissAuditor(); aud != nil {
				aud.ExpireStale(cacheMissAuditStaleAge, w.now())
			}
			w.cleanupKnownSessions()
		case <-sumWake:
			if wait := 80*time.Millisecond - time.Since(lastReactiveScan); wait > 0 {
				select {
				case <-ctx.Done():
					return
				case <-time.After(wait):
				}
			}
			lastReactiveScan = time.Now()
			// Reactive summary stream already updated allTrajectories in-place; read cached snapshot without forcing extra RPC.
			adjustScanCadence(w.scanOnceWithMaxAge(1500 * time.Millisecond))
		case <-scanTicker.C:
			adjustScanCadence(w.scanOnceWithMaxAge(maxAge))
		}
	}
}

func (w *Watcher) scanOnce() int {
	return w.scanOnceWithMaxAge(0)
}

type compactTerminalOutcome struct {
	isCompact     bool
	suppressAlert bool
	failed        bool
}

func (w *Watcher) isCompactRunning(id string, details *proxy.TrajectoryDetails, runStartSteps int, now time.Time) bool {
	if w == nil || w.proxy == nil {
		return proxy.IsCompactTurnRunning(details, runStartSteps)
	}
	if w.proxy.IsCompactInFlightForDetails(id, details, now) {
		return true
	}
	return proxy.IsCompactTurnRunning(details, runStartSteps)
}

func (w *Watcher) resolveCompactTerminalOutcome(
	id string,
	details *proxy.TrajectoryDetails,
	runStartSteps int,
	hasErr bool,
	now time.Time,
) compactTerminalOutcome {
	inFlight, manual, preSteps := w.proxy.AutoCompactInFlightInfo(id, now)
	if inFlight && details != nil && proxy.IsCompactInFlightSuperseded(details, preSteps) {
		// A newer non-compact user turn already superseded the compaction; clear stale inFlight
		// without suppressing the real task's terminal alert or polluting circuit-breaker state.
		w.proxy.ClearAutoCompactInFlight(id)
		inFlight = false
	}

	trajCompact, trajCompactFailed := proxy.IsCompactOnlyTurn(details, runStartSteps)
	if !inFlight && !trajCompact {
		return compactTerminalOutcome{
			isCompact:     false,
			suppressAlert: false,
			failed:        hasErr,
		}
	}

	effectiveFailed := hasErr || trajCompactFailed
	if inFlight {
		_, _ = w.proxy.CompleteAutoCompactInFlight(id, details, w.proxy.FetchContextMeter(id), effectiveFailed, now)
	}
	w.mu.Lock()
	delete(w.autoCompactMeterCache, id)
	w.mu.Unlock()

	if !effectiveFailed {
		return compactTerminalOutcome{
			isCompact:     true,
			suppressAlert: true,
			failed:        false,
		}
	}

	// Compaction failed: silence background auto-compact (circuit breaker trips),
	// but keep failure alerts for user-initiated / manual / desktop compactions.
	isBackgroundAuto := inFlight && !manual
	return compactTerminalOutcome{
		isCompact:     true,
		suppressAlert: isBackgroundAuto,
		failed:        true,
	}
}

type watcherDetailJob struct {
	id                       string
	status                   string
	steps                    int
	title                    string
	hasSubagent              bool
	summaryNotFullyIdle      bool
	summaryBgTaskCount       int
	swarmState               *proxy.SwarmActivityState
	prev                     *sessionTrackingState
	existed                  bool
	prevStatus               string
	prevSteps                int
	runStartSteps            int
	wasWaitingBg             bool
	prevWaitingBgSince       time.Time
	wasWaitingSwarm               bool
	prevSwarmIdleSince            time.Time
	prevSwarmLastModNano          int64
	wasPendingFailure             bool
	prevPendingFailureSince       time.Time
	prevPendingFailureLastAt      time.Time
	prevPendingFailureSig         string
	prevPendingFailureNotifiedSig string
	prevPendingApprovalKey        string
	prevPendingApprovalSince time.Time
	prevRetries              int
	cooldownUntil            time.Time
	lastCacheGuardCheckAt    time.Time
	lastProgressAt           time.Time
	lastProgressSig          string
	lastStallAlertedSig      string
	isSideQuestion           bool
	isWaitingForUser         bool
	sideQuestionAdvanced     bool
	retryPendingApproval     bool
	summaryModNano           int64
	prevSummaryModNano       int64
	baselineWaiting          bool
	baselineRunning          bool
	baselineStaleRunning     bool
	baselineStaleProbed      bool
	summaryProgressed        bool
}

func approvalKeyForDetails(details *proxy.TrajectoryDetails) string {
	if details == nil {
		return ""
	}
	if hasActiveInteraction(details) {
		return pendingInteractionApprovalKey(details.PendingInteraction)
	}
	if hasActiveProceed(details) {
		return fmt.Sprintf("proceed:%d", details.TotalSteps)
	}
	return ""
}

type watcherDetailResult struct {
	details *proxy.TrajectoryDetails
	err     error
}

func (w *Watcher) scanOnceWithMaxAge(summaryMaxAge time.Duration) int {
	port, _ := w.proxy.ActiveUpstream()
	if port == 0 {
		w.notifyActivity(false)
		return 0
	}

	now := w.now()

	snap, err := w.proxy.FetchWatcherCascadeSnapshot(summaryMaxAge, now)
	if err != nil {
		return 0
	}
	summaries := snap.Summaries
	runningSubagents := snap.RunningSubagents
	waitingSubagents := snap.WaitingSubagents
	swarmStates := snap.SwarmStates
	archivedIDs := snap.ArchivedIDs
	sideQuestionIDs := snap.SideQuestionIDs
	isArchivedSession := func(id string, s map[string]interface{}) bool {
		if archivedIDs != nil {
			return archivedIDs[id]
		}
		return proxy.IsCascadeArchived(id, s)
	}
	if len(summaries) == 0 {
		hasOrphanPending := false
		w.mu.RLock()
		if w.hasInitialSync {
			for _, st := range w.knownSessions {
				if st != nil && (st.pendingApprovalKey != "" || st.lastStatus == "CASCADE_RUN_STATUS_RUNNING" || st.waitingForBackground || !st.pendingFailureSince.IsZero()) {
					hasOrphanPending = true
					break
				}
			}
		}
		w.mu.RUnlock()
		if !hasOrphanPending {
			w.notifyActivity(false)
			return 0
		}
	}

	// 1. Initial baseline synchronization:
	// Record already-completed historical sessions and pre-existing waiting/stale states
	// so we don't spam notifications on startup.
	w.mu.Lock()
	if !w.hasInitialSync {
		var deferred []func()
		for id, s := range summaries {
			if w.proxy != nil && w.proxy.IsEphemeralWarmupCascade(id) {
				continue
			}
			status, _ := s["status"].(string)
			steps := extractStepCount(s["stepCount"])
			title := extractTitle(s)
			modNano := summaryModTimeNano(s)
			sw := swarmStates[id]
			summaryNotFullyIdle := extractSummaryBool(s, "notFullyIdle")
			summaryBgTaskCount := extractStepCount(s["backgroundTaskCount"])
			summaryHasRunningSubagents := extractSummaryBool(s, "hasRunningSubagents") && !isSummaryOlderThan(s, now, staleWaitingApprovalMaxAge)
			hasActiveChild := runningSubagents[id] || waitingSubagents[id] || summaryHasRunningSubagents || (sw != nil && sw.IsActivelyWorking())
			isWaitingForUser := extractSummaryWaitingForUser(s, status) || waitingSubagents[id] || status == "CASCADE_RUN_STATUS_BUSY"
			isArchived := isArchivedSession(id, s)

			if !isArchived && (status == "CASCADE_RUN_STATUS_RUNNING" || hasActiveChild || isWaitingForUser || len(w.knownSessions) < 300) {
				stEntry := &sessionTrackingState{
					lastStatus:         status,
					lastSteps:          steps,
					lastSummaryModNano: modNano,
					title:              title,
					lastUpdated:        now,
				}
				if status == "CASCADE_RUN_STATUS_RUNNING" {
					if isSummaryOlderThan(s, now, staleRunningSummaryMaxAge) {
						stEntry.baselineStaleRunning = true
					} else if modNano > 0 {
						// Pre-restart RUNNING session with known lastModifiedTime: silently seed any
						// already-present PendingInteraction on the first detail probe instead of
						// re-blasting on every gateway restart (real LS often omits waitingSteps while RUNNING).
						stEntry.baselineRunning = true
					}
				}
				if isWaitingForUser {
					stEntry.baselineWaiting = true
				}
				if status != "CASCADE_RUN_STATUS_RUNNING" && hasActiveChild {
					if !(waitingSubagents[id] && isSummaryOlderThan(s, now, staleWaitingApprovalMaxAge)) {
					stEntry.waitingForBackground = true
					stEntry.waitingBgSince = now
					stEntry.wasWaitingSwarm = sw != nil && sw.HasSwarm && sw.LiveWorkerCount > 0
					stEntry.swarmLastModNano = swarmStateModNano(sw)
					}
				}
				w.knownSessions[id] = stEntry
			}

			// Pre-mark completed sessions in dedup cache
			if isArchived || (status != "CASCADE_RUN_STATUS_RUNNING" && !hasActiveChild) {
				w.notifier.Dedup().Record(fmt.Sprintf("done:%s:%d", id, steps))
				// If a session finished or was archived while the gateway was restarting, reconcile any leftover Live Activity state.
				if isArchived {
					if la := w.notifier.LiveActivity(); la != nil && la.HasStateForCascade(id) {
						cid, dTitle, st := id, title, steps
						deferred = append(deferred, func() {
							la.EndSessionImmediate(context.Background(), cid, dTitle, "COMPLETED", st)
						})
					}
				} else if !hasActiveChild {
					if la := w.notifier.LiveActivity(); la != nil && la.HasStateForCascade(id) {
						cid, dTitle, st, summaryStatus := id, title, steps, status
						initSig := CascadeProgressSignals{
							HasRunningSubagents: false,
							SummaryNotFullyIdle: summaryNotFullyIdle,
							SummaryBgTaskCount:  summaryBgTaskCount,
							SwarmState:          sw,
						}
						deferred = append(deferred, func() {
							details, err := w.proxy.FetchTrajectoryDetails(cid, 250*time.Millisecond)
							if err == nil && details != nil {
								if hasActiveInteraction(details) || hasActiveProceed(details) {
									// Startup reconciliation must only update an existing Live Activity token,
									// never fire Push-to-Start for a historical waiting session across restarts.
									la.SyncExistingFromDetails(context.Background(), details)
									return
								}
								if inProg, _ := IsCascadeInProgressWithSignals(details, initSig); inProg && hasHardLiveProgressSignals(details, initSig) {
									la.SyncExistingFromDetails(context.Background(), details)
									return
								}
								finalStatus := "COMPLETED"
								if hasActiveError(details) {
									finalStatus = "FAILED"
								} else if isCanceledRunStatus(details.Status) || isCanceledRunStatus(summaryStatus) {
									finalStatus = "CANCELLED"
								}
								la.EndSessionImmediate(context.Background(), cid, details.Title, finalStatus, details.TotalSteps)
								return
							}
							fallbackStatus := "COMPLETED"
							if isCanceledRunStatus(summaryStatus) {
								fallbackStatus = "CANCELLED"
							} else if summaryStatus == "CASCADE_RUN_STATUS_FAILED" || summaryStatus == "CASCADE_RUN_STATUS_ERROR" {
								fallbackStatus = "FAILED"
							}
							la.EndSessionImmediate(context.Background(), cid, dTitle, fallbackStatus, st)
						})
					}
				}
			}
		}
		w.hasInitialSync = true
		w.initialSyncAt = now
		initialRunning := false
		for _, st := range w.knownSessions {
			if (st.lastStatus == "CASCADE_RUN_STATUS_RUNNING" && !st.baselineStaleRunning) || st.waitingForBackground {
				w.lastActivityAt = now
				initialRunning = true
				break
			}
		}
		w.mu.Unlock()
		w.notifyActivity(initialRunning)
		for _, fn := range deferred {
			_ = w.dispatchAlert(fn)
		}
		return 0
	}
	w.mu.Unlock()

	runningCount := 0
	activitySeen := false
	hasAlert := w.notifier.IsEnabled()
	hasLive := w.notifier.HasLiveActivityTargets()
	hasLiveEnd := w.notifier.HasLiveEndTargets()
	hasHubReadHook := w.notifier.HasHubCascadeReadHook()
	localLA := w.notifier.LiveActivity()
	hasCacheAudit := w.notifier.IsCacheMissMonitoringActive() && (hasAlert || hasLive || w.hasPersistentCacheAudit())

	var jobs []watcherDetailJob

	// 2. Pass 1: fast state scan & collect active/transitioning sessions requiring detail fetch
	for id, s := range summaries {
		if w.proxy != nil && w.proxy.IsEphemeralWarmupCascade(id) {
			continue
		}
		status, _ := s["status"].(string)
		steps := extractStepCount(s["stepCount"])
		title := extractTitle(s)
		modNano := summaryModTimeNano(s)
		sw := swarmStates[id]
		summaryNotFullyIdle := extractSummaryBool(s, "notFullyIdle")
		summaryBgTaskCount := extractStepCount(s["backgroundTaskCount"])
		summaryHasRunningSubagents := extractSummaryBool(s, "hasRunningSubagents") && !isSummaryOlderThan(s, now, staleWaitingApprovalMaxAge)
		hasSubagent := runningSubagents[id] || waitingSubagents[id] || summaryHasRunningSubagents || (sw != nil && sw.IsActivelyWorking())
		isSideQ := sideQuestionIDs != nil && sideQuestionIDs[id]
		isWaitingForUser := extractSummaryWaitingForUser(s, status) || waitingSubagents[id] || status == "CASCADE_RUN_STATUS_BUSY"

		if isArchivedSession(id, s) {
			var prevPendingKey string
			var wasActive bool
			w.mu.Lock()
			if prev, exists := w.knownSessions[id]; exists {
				prevPendingKey = prev.pendingApprovalKey
				wasActive = (prev.lastStatus == "CASCADE_RUN_STATUS_RUNNING" && !prev.baselineStaleRunning) || prev.waitingForBackground || !prev.pendingFailureSince.IsZero() || prev.pendingApprovalKey != ""
				delete(w.knownSessions, id)
			}
			w.mu.Unlock()

			if prevPendingKey != "" && hasAlert {
				cid, dismissKey := id, prevPendingKey
				_ = w.dispatchAlert(func() {
					_ = w.notifier.NotifyDismissApproval(cid, dismissKey)
				})
			}
			if wasActive && hasLiveEnd {
				cid, dTitle, st := id, title, steps
				_ = w.dispatchAlert(func() {
					w.notifier.EmitLiveEndImmediate(context.Background(), cid, dTitle, "COMPLETED", st)
				})
			} else if hasLive {
				if la := w.notifier.LiveActivity(); la != nil && la.HasStateForCascade(id) {
					cid, dTitle, st := id, title, steps
					_ = w.dispatchAlert(func() {
						la.EndSessionImmediate(context.Background(), cid, dTitle, "COMPLETED", st)
					})
				}
			}
			continue
		}

		// Cross-device read-sync dismissal via reactive summaries stream: if this conversation
		// holds a retained COMPLETED/FAILED Live Activity and upstream annotations report a read
		// timestamp at/after completion (and not markedAsUnread), dismiss immediately.
		summaryReadTime, summaryHasRead := extractSummaryReadTime(s)
		dispatchedLocalRead := false
		if localLA != nil && summaryHasRead {
			if completedAt, retained := localLA.RetainedCompletedAt(id); retained &&
				!summaryReadTime.Before(completedAt.Add(-liveActivityReadSyncClockSkewTolerance)) {
				cid, rt := id, summaryReadTime
				dispatchedLocalRead = true
				_ = w.dispatchAlert(func() {
					w.notifier.OnCascadeRead(cid, rt)
				})
			}
		}

		dispatchHubRead := false
		w.mu.Lock()
		prev, exists := w.knownSessions[id]
		if exists && hasHubReadHook && summaryHasRead {
			readNano := summaryReadTime.UnixNano()
			prevReadNano := prev.lastSummaryReadNano
			if readNano > prevReadNano {
				prev.lastSummaryReadNano = readNano
				if !dispatchedLocalRead && (prevReadNano > 0 || (!prev.idleSince.IsZero() && !summaryReadTime.Before(prev.idleSince.Add(-liveActivityReadSyncClockSkewTolerance)))) {
					dispatchHubRead = true
				}
			}
		}
		freshPostSyncSideQ := false
		if !exists {
			// Do not re-insert unchanged idle/evicted historical sessions into knownSessions;
			// also skip stale (>6h) pre-existing waiting sessions discovered after startup
			// (e.g. evicted past the 300-session cap or arriving via delayed cloud/remote bursts).
			freshPostSyncSideQ = isSideQ && isSummaryModifiedAfter(s, w.initialSyncAt)
			if isWaitingForUser && status != "CASCADE_RUN_STATUS_RUNNING" && isSummaryOlderThan(s, now, staleWaitingApprovalMaxAge) {
				w.mu.Unlock()
				continue
			}
			if status != "CASCADE_RUN_STATUS_RUNNING" && !hasSubagent && !isWaitingForUser && !freshPostSyncSideQ {
				w.mu.Unlock()
				continue
			}
			prev = &sessionTrackingState{
				lastStatus:         "CASCADE_RUN_STATUS_INITIAL",
				lastSteps:          0,
				lastSummaryModNano: modNano,
				title:              title,
				lastUpdated:        now,
			}
			if status == "CASCADE_RUN_STATUS_RUNNING" && isSummaryOlderThan(s, now, staleRunningSummaryMaxAge) {
				prev.baselineStaleRunning = true
			}
			w.knownSessions[id] = prev
		}
		prevStatus := prev.lastStatus
		prevSteps := prev.lastSteps
		prevSummaryModNano := prev.lastSummaryModNano
		summaryProgressed := exists && (steps > prevSteps || (modNano > 0 && prevSummaryModNano > 0 && modNano > prevSummaryModNano))
		prevBaselineWaiting := prev.baselineWaiting
		if prevBaselineWaiting && ((status == "CASCADE_RUN_STATUS_RUNNING" && prevStatus != "CASCADE_RUN_STATUS_RUNNING") || summaryProgressed || !isWaitingForUser) {
			prevBaselineWaiting = false
			prev.baselineWaiting = false
		}
		prevBaselineRunning := prev.baselineRunning
		if prevBaselineRunning && (summaryProgressed || status != "CASCADE_RUN_STATUS_RUNNING") {
			prevBaselineRunning = false
			prev.baselineRunning = false
		}
		prevBaselineStaleRunning := prev.baselineStaleRunning
		prevBaselineStaleProbed := prev.baselineStaleProbed
		if prevBaselineStaleRunning && summaryProgressed {
			prevBaselineStaleRunning = false
			prev.baselineStaleRunning = false
			prevBaselineStaleProbed = false
			prev.baselineStaleProbed = false
		}
		runStartSteps := prev.runStartSteps
		if status == "CASCADE_RUN_STATUS_RUNNING" && prevStatus != "CASCADE_RUN_STATUS_RUNNING" {
			runStartSteps = prevSteps
		}
		wasWaitingBg := prev.waitingForBackground
		prevWaitingBgSince := prev.waitingBgSince
		wasWaitingSwarm := prev.wasWaitingSwarm
		prevSwarmIdleSince := prev.swarmIdleSince
		prevSwarmLastModNano := prev.swarmLastModNano
		wasPendingFailure := !prev.pendingFailureSince.IsZero()
		prevPendingFailureSince := prev.pendingFailureSince
		prevPendingFailureLastAt := prev.pendingFailureLastAt
		prevPendingFailureSig := prev.pendingFailureSig
		prevPendingFailureNotifiedSig := prev.pendingFailureNotifiedSig
		prevPendingKey := prev.pendingApprovalKey
		prevPendingSince := prev.pendingApprovalSince
		prevRetries := prev.fetchRetryCount
		cooldownUntil := prev.actionRetryAfter
		lastCacheGuardCheckAt := prev.lastCacheGuardCheckAt
		lastProgressAt := prev.lastProgressAt
		lastProgressSig := prev.lastProgressSig
		lastStallAlertedSig := prev.lastStallAlertedSig
		if summaryProgressed {
			lastStallAlertedSig = ""
			prev.lastStallAlertedSig = ""
		}

		sideQuestionAdvanced := isSideQ && status != "CASCADE_RUN_STATUS_RUNNING" &&
			(freshPostSyncSideQ || (exists && (steps > prevSteps || (prevStatus == "CASCADE_RUN_STATUS_INITIAL" && prevRetries > 0 && prevRetries <= 3))))
		retryPendingApproval := exists && prev.pendingApprovalRetry && now.After(cooldownUntil)
		waitingNeedsDetail := isWaitingForUser && !prevBaselineWaiting &&
			!(prevBaselineStaleRunning && prevBaselineStaleProbed) &&
			(prevPendingKey == "" || steps > prevSteps)
		runningNeedsDetail := status == "CASCADE_RUN_STATUS_RUNNING" && (!prevBaselineStaleRunning || !prevBaselineStaleProbed)

		if (status == "CASCADE_RUN_STATUS_RUNNING" && !prevBaselineStaleRunning) ||
			(exists && steps > prevSteps) ||
			(prevStatus == "CASCADE_RUN_STATUS_RUNNING" && status != "CASCADE_RUN_STATUS_RUNNING" && !prevBaselineStaleRunning) ||
			wasWaitingBg || wasPendingFailure || hasSubagent || waitingNeedsDetail || sideQuestionAdvanced {
			activitySeen = true
		}

		watchPendingApproval := prevPendingKey != "" &&
			!(prevBaselineStaleRunning && prevBaselineStaleProbed) &&
			(prevPendingSince.IsZero() || now.Sub(prevPendingSince) <= pendingApprovalPollTTL || status != prevStatus || steps != prevSteps)

		hasVoice := proxy.IsVoiceCallActive(id)
		hasAutoCompactInFlight, _, _ := w.proxy.AutoCompactInFlightInfo(id, now)
		needsDetail := (hasAlert || hasLive || hasLiveEnd || hasCacheAudit || hasVoice || hasAutoCompactInFlight) &&
			(runningNeedsDetail ||
				(prevStatus == "CASCADE_RUN_STATUS_RUNNING" && status != "CASCADE_RUN_STATUS_RUNNING") ||
				wasWaitingBg ||
				wasPendingFailure ||
				hasSubagent ||
				watchPendingApproval ||
				retryPendingApproval ||
				waitingNeedsDetail ||
				sideQuestionAdvanced)

		if !needsDetail {
			if (status == "CASCADE_RUN_STATUS_RUNNING" && !prevBaselineStaleRunning) || hasSubagent {
				runningCount++
				prev.idleSince = time.Time{}
				if status == "CASCADE_RUN_STATUS_RUNNING" && prevStatus != "CASCADE_RUN_STATUS_RUNNING" {
					prev.runStartSteps = prevSteps
				}
			} else if prev.idleSince.IsZero() || prevStatus == "CASCADE_RUN_STATUS_RUNNING" || prevSteps != steps {
				prev.idleSince = now
				prev.runStartSteps = 0
			}
			if status != "CASCADE_RUN_STATUS_RUNNING" && hasSubagent {
				prev.waitingForBackground = true
			} else {
				prev.waitingForBackground = false
				prev.waitingBgSince = time.Time{}
				prev.wasWaitingSwarm = false
				prev.swarmIdleSince = time.Time{}
			}
			if !exists || prevStatus != status || prevSteps != steps || (status == "CASCADE_RUN_STATUS_RUNNING" && !prevBaselineStaleRunning) || hasSubagent {
				prev.lastUpdated = now
			}
			if ((status == "CASCADE_RUN_STATUS_RUNNING" && !prevBaselineStaleRunning) || prevSteps != steps) && !hasAutoCompactInFlight {
				w.proxy.ObserveAutoCompactUserProgress(id, steps)
			}
			if status != "CASCADE_RUN_STATUS_RUNNING" {
				prev.baselineStaleRunning = false
				prev.baselineStaleProbed = false
			}
			prev.lastStatus = status
			prev.lastSteps = steps
			if modNano > 0 {
				prev.lastSummaryModNano = modNano
			}
			if title != "" && title != MsgUntitledSession {
				prev.title = title
			}
			w.mu.Unlock()
			if dispatchHubRead {
				cid, rt := id, summaryReadTime
				_ = w.dispatchAlert(func() {
					w.notifier.OnCascadeRead(cid, rt)
				})
			}
			continue
		}
		w.mu.Unlock()
		if dispatchHubRead {
			cid, rt := id, summaryReadTime
			_ = w.dispatchAlert(func() {
				w.notifier.OnCascadeRead(cid, rt)
			})
		}

		jobs = append(jobs, watcherDetailJob{
			id:                       id,
			status:                   status,
			steps:                    steps,
			title:                    title,
			hasSubagent:              hasSubagent,
			summaryNotFullyIdle:      summaryNotFullyIdle,
			summaryBgTaskCount:       summaryBgTaskCount,
			swarmState:               sw,
			prev:                     prev,
			existed:                  exists,
			prevStatus:               prevStatus,
			prevSteps:                prevSteps,
			runStartSteps:            runStartSteps,
			wasWaitingBg:             wasWaitingBg,
			prevWaitingBgSince:       prevWaitingBgSince,
			wasWaitingSwarm:               wasWaitingSwarm,
			prevSwarmIdleSince:            prevSwarmIdleSince,
			prevSwarmLastModNano:          prevSwarmLastModNano,
			wasPendingFailure:             wasPendingFailure,
			prevPendingFailureSince:       prevPendingFailureSince,
			prevPendingFailureLastAt:      prevPendingFailureLastAt,
			prevPendingFailureSig:         prevPendingFailureSig,
			prevPendingFailureNotifiedSig: prevPendingFailureNotifiedSig,
			prevPendingApprovalKey:        prevPendingKey,
			prevPendingApprovalSince: prevPendingSince,
			prevRetries:              prevRetries,
			cooldownUntil:            cooldownUntil,
			lastCacheGuardCheckAt:    lastCacheGuardCheckAt,
			lastProgressAt:           lastProgressAt,
			lastProgressSig:          lastProgressSig,
			lastStallAlertedSig:      lastStallAlertedSig,
			isSideQuestion:           isSideQ,
			isWaitingForUser:         isWaitingForUser,
			sideQuestionAdvanced:     sideQuestionAdvanced,
			retryPendingApproval:     retryPendingApproval,
			summaryModNano:           modNano,
			prevSummaryModNano:       prevSummaryModNano,
			baselineWaiting:          prevBaselineWaiting,
			baselineRunning:          prevBaselineRunning,
			baselineStaleRunning:     prevBaselineStaleRunning,
			baselineStaleProbed:      prevBaselineStaleProbed,
			summaryProgressed:        summaryProgressed,
		})
	}

	// Track any active/pending session (unresolved pendingApprovalKey, RUNNING, waitingForBackground,
	// or active Live Activity) that disappeared from top-level summaries (e.g. deleted externally by
	// desktop/raft.build or reclassified as a child subagent after initial fetch) so IdleSince(),
	// pending approvals, and Live Activities can never wedge permanently.
	type orphanPendingCheck struct {
		id           string
		prev         *sessionTrackingState
		title        string
		steps        int
		pendingKey   string
		wasWaitingBg bool
	}
	type evictedKnownSession struct {
		id         string
		title      string
		steps      int
		pendingKey string
		wasActive  bool
	}
	var orphanChecks []orphanPendingCheck
	var evictedKnown []evictedKnownSession
	w.mu.Lock()
	for id, st := range w.knownSessions {
		if _, inSummaries := summaries[id]; inSummaries {
			continue
		}
		if st == nil {
			delete(w.knownSessions, id)
			continue
		}
		isActive := (st.lastStatus == "CASCADE_RUN_STATUS_RUNNING" && !st.baselineStaleRunning) || st.waitingForBackground || !st.pendingFailureSince.IsZero()
		if proxy.IsCascadeDeletedOrEvicted(id) {
			evictedKnown = append(evictedKnown, evictedKnownSession{
				id:         id,
				title:      st.title,
				steps:      st.lastSteps,
				pendingKey: st.pendingApprovalKey,
				wasActive:  isActive || st.pendingApprovalKey != "",
			})
			delete(w.knownSessions, id)
			continue
		}
		if st.pendingApprovalKey == "" && !isActive {
			continue
		}
		orphanChecks = append(orphanChecks, orphanPendingCheck{
			id:           id,
			prev:         st,
			title:        st.title,
			steps:        st.lastSteps,
			pendingKey:   st.pendingApprovalKey,
			wasWaitingBg: st.waitingForBackground,
		})
	}
	w.mu.Unlock()
	for _, ev := range evictedKnown {
		if ev.pendingKey != "" && hasAlert {
			cid, dismissKey := ev.id, ev.pendingKey
			_ = w.dispatchAlert(func() { _ = w.notifier.NotifyDismissApproval(cid, dismissKey) })
		}
		if ev.wasActive && hasLiveEnd {
			cid, dTitle, stSteps := ev.id, ev.title, ev.steps
			_ = w.dispatchAlert(func() {
				w.notifier.EmitLiveEndImmediate(context.Background(), cid, dTitle, "CANCELLED", stSteps)
			})
		} else if hasLive {
			if la := w.notifier.LiveActivity(); la != nil && la.HasStateForCascade(ev.id) {
				cid, dTitle, stSteps := ev.id, ev.title, ev.steps
				_ = w.dispatchAlert(func() {
					la.EndSessionImmediate(context.Background(), cid, dTitle, "CANCELLED", stSteps)
				})
			}
		}
	}
	for _, oc := range orphanChecks {
		if proxy.IsCascadeDeletedOrEvicted(oc.id) {
			if oc.pendingKey != "" && hasAlert {
				cid, dismissKey := oc.id, oc.pendingKey
				_ = w.dispatchAlert(func() { _ = w.notifier.NotifyDismissApproval(cid, dismissKey) })
			}
			if hasLiveEnd {
				cid, dTitle, stSteps := oc.id, oc.title, oc.steps
				_ = w.dispatchAlert(func() {
					w.notifier.EmitLiveEndImmediate(context.Background(), cid, dTitle, "CANCELLED", stSteps)
				})
			}
			w.mu.Lock()
			if st, ok := w.knownSessions[oc.id]; ok && st == oc.prev {
				delete(w.knownSessions, oc.id)
			}
			w.mu.Unlock()
			continue
		}
		d, fErr := w.proxy.FetchTrajectoryDetails(oc.id, 250*time.Millisecond)
		if fErr != nil || d == nil {
			isConfirmedGone := errors.Is(fErr, proxy.ErrUpstreamCascadeNotFound) || proxy.IsCascadeDeletedOrEvicted(oc.id)
			w.mu.Lock()
			retries := 0
			if st, ok := w.knownSessions[oc.id]; ok && st == oc.prev {
				if isConfirmedGone {
					delete(w.knownSessions, oc.id)
				} else {
					st.fetchRetryCount++
					retries = st.fetchRetryCount
					if retries > 3 {
						st.pendingApprovalKey = ""
						st.pendingApprovalSince = time.Time{}
						st.waitingForBackground = false
						st.waitingBgSince = time.Time{}
						st.wasWaitingSwarm = false
						st.swarmIdleSince = time.Time{}
						st.pendingFailureSince = time.Time{}
						st.pendingFailureLastAt = time.Time{}
						st.pendingFailureSig = ""
						st.pendingFailureNotifiedSig = ""
						st.fetchRetryCount = 0
						if st.lastStatus == "CASCADE_RUN_STATUS_RUNNING" {
							st.lastStatus = "CASCADE_RUN_STATUS_IDLE"
						}
					}
				}
			}
			w.mu.Unlock()
			if isConfirmedGone {
				if oc.pendingKey != "" && hasAlert {
					cid, dismissKey := oc.id, oc.pendingKey
					_ = w.dispatchAlert(func() { _ = w.notifier.NotifyDismissApproval(cid, dismissKey) })
				}
				if hasLiveEnd {
					cid, dTitle, stSteps := oc.id, oc.title, oc.steps
					_ = w.dispatchAlert(func() {
						w.notifier.EmitLiveEndImmediate(context.Background(), cid, dTitle, "CANCELLED", stSteps)
					})
				}
			} else if retries > 3 && oc.pendingKey != "" && hasAlert {
				cid, dismissKey := oc.id, oc.pendingKey
				_ = w.dispatchAlert(func() { _ = w.notifier.NotifyDismissApproval(cid, dismissKey) })
			} else if retries <= 3 {
				runningCount++
			}
			continue
		}
		curKey := approvalKeyForDetails(d)
		stillRunning := d.Status == "CASCADE_RUN_STATUS_RUNNING"
		stillWaitingBg := false
		if oc.wasWaitingBg && !stillRunning {
			stillWaitingBg, _ = IsCascadeInProgressWithSignals(d, CascadeProgressSignals{})
		}
		if oc.pendingKey != "" && curKey == "" {
			if hasAlert {
				cid, dismissKey := oc.id, oc.pendingKey
				_ = w.dispatchAlert(func() { _ = w.notifier.NotifyDismissApproval(cid, dismissKey) })
			}
		}
		w.mu.Lock()
		if st, ok := w.knownSessions[oc.id]; ok && st == oc.prev {
			st.fetchRetryCount = 0
			if curKey == "" {
				st.pendingApprovalKey = ""
				st.pendingApprovalSince = time.Time{}
			} else if curKey != st.pendingApprovalKey {
				st.pendingApprovalKey = curKey
				st.pendingApprovalSince = now
			}
			if d.Status != "" {
				st.lastStatus = d.Status
			} else if !stillRunning && st.lastStatus == "CASCADE_RUN_STATUS_RUNNING" {
				st.lastStatus = "CASCADE_RUN_STATUS_IDLE"
			}
			if !stillWaitingBg {
				st.waitingForBackground = false
				st.waitingBgSince = time.Time{}
				st.wasWaitingSwarm = false
				st.swarmIdleSince = time.Time{}
			}
			if !stillRunning && !stillWaitingBg {
				st.pendingFailureSince = time.Time{}
				st.pendingFailureLastAt = time.Time{}
				st.pendingFailureSig = ""
			}
		}
		w.mu.Unlock()
		if curKey != "" || stillRunning || stillWaitingBg {
			runningCount++
		}
	}

	if len(jobs) == 0 {
		if runningCount > 0 || activitySeen {
			w.mu.Lock()
			if now.After(w.lastActivityAt) {
				w.lastActivityAt = now
			}
			w.mu.Unlock()
		}
		w.notifyActivity(runningCount > 0)
		if w.notifier != nil && w.notifier.HasDeferredApprovals() {
			_ = w.dispatchAlert(func() {
				w.notifier.CheckDeferredApprovals()
			})
			if runningCount == 0 {
				runningCount = 1
			}
		}
		w.evaluateAutoCompact(now, summaries, runningSubagents, swarmStates, archivedIDs, sideQuestionIDs)
		return runningCount
	}

	// 3. Pass 2: bounded concurrent FetchTrajectoryDetails (cap = 4)
	fetchJobDetails := func(job watcherDetailJob) (*proxy.TrajectoryDetails, error) {
		// 仅在稳态 RUNNING 且无后台任务/子代理/Swarm/待审批时允许走增量尾部拉取；
		// 状态切换（RUNNING->IDLE、IDLE->RUNNING）与所有终态判定始终走完整 FetchTrajectoryDetails。
		if job.status == "CASCADE_RUN_STATUS_RUNNING" &&
			job.prevStatus == "CASCADE_RUN_STATUS_RUNNING" &&
			!job.isSideQuestion &&
			!job.wasWaitingBg &&
			!job.wasPendingFailure &&
			!job.hasSubagent &&
			!job.wasWaitingSwarm &&
			!job.summaryNotFullyIdle &&
			job.summaryBgTaskCount == 0 &&
			job.prevPendingApprovalKey == "" {
			return w.proxy.FetchTrajectoryDetailsForRunningWatcher(job.id, 250*time.Millisecond, job.status, job.steps)
		}
		return w.proxy.FetchTrajectoryDetails(job.id, 250*time.Millisecond)
	}
	results := make([]watcherDetailResult, len(jobs))
	if len(jobs) == 1 {
		d, fErr := fetchJobDetails(jobs[0])
		results[0] = watcherDetailResult{details: d, err: fErr}
	} else {
		sem := make(chan struct{}, watcherDetailFetchConcurrency)
		var wg sync.WaitGroup
		for idx := range jobs {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				d, fErr := fetchJobDetails(jobs[i])
				results[i] = watcherDetailResult{details: d, err: fErr}
			}(idx)
		}
		wg.Wait()
	}

	// 4. Pass 3: evaluate state transitions & dispatch notifications
	for idx, job := range jobs {
		id := job.id
		status := job.status
		steps := job.steps
		title := job.title
		prev := job.prev
		details := results[idx].details
		fetchErr := results[idx].err

		nextWaitingBg := job.wasWaitingBg
		nextWaitingBgSince := job.prevWaitingBgSince
		nextWasWaitingSwarm := job.wasWaitingSwarm
		nextSwarmIdleSince := job.prevSwarmIdleSince
		nextSwarmLastModNano := job.prevSwarmLastModNano
		nextPendingFailureSince := job.prevPendingFailureSince
		nextPendingFailureLastAt := job.prevPendingFailureLastAt
		nextPendingFailureSig := job.prevPendingFailureSig
		nextPendingFailureNotifiedSig := job.prevPendingFailureNotifiedSig
		nextRetries := job.prevRetries
		nextPendingKey := job.prevPendingApprovalKey
		nextPendingSince := job.prevPendingApprovalSince
		nextCacheGuardCheckAt := job.lastCacheGuardCheckAt
		nextProgressAt := job.lastProgressAt
		nextProgressSig := job.lastProgressSig
		nextStallAlertedSig := job.lastStallAlertedSig
		nextBaselineWaiting := job.baselineWaiting
		nextBaselineRunning := job.baselineRunning
		nextBaselineStaleRunning := job.baselineStaleRunning
		nextBaselineStaleProbed := job.baselineStaleProbed
		compactTurnHandled := false
		clearPendingFailure := func() {
			nextPendingFailureSince = time.Time{}
			nextPendingFailureLastAt = time.Time{}
			nextPendingFailureSig = ""
		}
		evalRecoverableFailureHold := func(d *proxy.TrajectoryDetails, fromRunningTrailing bool) (bool, string, string) {
			sig := failureProgressSignature(steps, d)
			grace := w.effectiveRetryFailureGrace()
			if grace <= 0 {
				return false, sig, ""
			}
			if !fromRunningTrailing && !proxy.IsRecoverableFailureDetails(d) {
				return false, sig, ""
			}
			maxCap := grace * 4
			if nextPendingFailureSince.IsZero() {
				nextPendingFailureSince = now
				nextPendingFailureLastAt = now
				nextPendingFailureSig = sig
				return true, sig, "starting recoverable failure grace window"
			}
			if sig != nextPendingFailureSig {
				nextPendingFailureSig = sig
				nextPendingFailureLastAt = now
				if now.Sub(nextPendingFailureSince) < maxCap {
					return true, sig, "retry progress detected within recoverable failure grace window"
				}
				return false, sig, ""
			}
			if now.Sub(nextPendingFailureLastAt) < grace && now.Sub(nextPendingFailureSince) < maxCap {
				return true, sig, "within recoverable failure grace window"
			}
			return false, sig, ""
		}
		progressSignals := CascadeProgressSignals{
			HasRunningSubagents: job.hasSubagent,
			SummaryNotFullyIdle: job.summaryNotFullyIdle,
			SummaryBgTaskCount:  job.summaryBgTaskCount,
			SwarmState:          job.swarmState,
		}
		evalCompletionHold := func(d *proxy.TrajectoryDetails) (bool, string) {
			if inProg, reason := IsCascadeInProgressWithSignals(d, progressSignals); inProg {
				// Bound soft heuristic holds (e.g. transitional sentence or stale summary notFullyIdle
				// without real active commands/steps/subagents/Swarm workers) so a finished session
				// cannot spin in waitingForBackground indefinitely.
				if !hasHardLiveProgressSignals(d, progressSignals) {
					if steps != job.prevSteps || nextWaitingBgSince.IsZero() {
						nextWaitingBgSince = now
					} else if ttl := w.effectiveSoftBgHoldTTL(); ttl > 0 && now.Sub(nextWaitingBgSince) >= ttl {
						nextSwarmIdleSince = time.Time{}
						nextWasWaitingSwarm = false
						return false, ""
					}
				} else {
					nextWaitingBgSince = now
				}
				nextSwarmIdleSince = time.Time{}
				nextSwarmLastModNano = swarmStateModNano(job.swarmState)
				if (job.swarmState != nil && job.swarmState.HasSwarm && job.swarmState.LiveWorkerCount > 0) || strings.Contains(reason, "swarm") {
					nextWasWaitingSwarm = true
				}
				return true, reason
			}
			if job.swarmState != nil && job.swarmState.LiveWorkerCount > 0 &&
				(job.wasWaitingSwarm || job.swarmState.IsRecentlyActive(now, swarmRecentActivityWindow)) {
				curModNano := swarmStateModNano(job.swarmState)
				if nextSwarmIdleSince.IsZero() || (curModNano > 0 && curModNano != job.prevSwarmLastModNano) {
					nextSwarmIdleSince = now
					nextSwarmLastModNano = curModNano
					nextWasWaitingSwarm = true
					return true, "waiting for swarm quiescence grace window"
				}
				if now.Sub(nextSwarmIdleSince) < w.effectiveSwarmIdleGrace() {
					nextWasWaitingSwarm = true
					return true, "within swarm quiescence grace window"
				}
			}
			nextSwarmIdleSince = time.Time{}
			nextWasWaitingSwarm = false
			return false, ""
		}
		setPending := func(key string) {
			nextPendingKey = key
			if key == "" {
				nextPendingSince = time.Time{}
			} else if key != job.prevPendingApprovalKey || nextPendingSince.IsZero() {
				nextPendingSince = now
			}
		}
		clearApprovalRetry := func() {
			w.mu.Lock()
			prev.pendingApprovalRetry = false
			prev.failedApprovalKey = ""
			w.mu.Unlock()
		}
		dispatchTerminalFailure := func(d *proxy.TrajectoryDetails, suppressStale bool, failSig string) bool {
			dismissKey := job.prevPendingApprovalKey
			setPending("")
			clearApprovalRetry()
			nextWaitingBg = false
			nextWasWaitingSwarm = false
			nextSwarmIdleSince = time.Time{}

			if failSig != "" && nextPendingFailureNotifiedSig == failSig {
				if dismissKey != "" && hasAlert {
					cid := id
					_ = w.dispatchAlert(func() { _ = w.notifier.NotifyDismissApproval(cid, dismissKey) })
				}
				clearPendingFailure()
				return true
			}

			isChild := isChildSubagentDetails(d)
			outcome := w.resolveCompactTerminalOutcome(id, d, job.runStartSteps, true, now)
			if outcome.isCompact {
				compactTurnHandled = true
			}
			enqueued := true
			if outcome.suppressAlert || suppressStale {
				if dismissKey != "" && hasAlert {
					cid := id
					_ = w.dispatchAlert(func() { _ = w.notifier.NotifyDismissApproval(cid, dismissKey) })
				}
				if hasLive && !isChild && w.notifier.HasActiveLiveActivityForCascade(id) {
					cid, dTitle, totalSteps := id, d.Title, d.TotalSteps
					if totalSteps <= 0 {
						totalSteps = steps
					}
					if !w.dispatchAlert(func() { w.notifier.EmitLiveEnd(context.Background(), cid, dTitle, "FAILED", totalSteps) }) {
						enqueued = false
					}
				}
			} else if !isChild {
				cid, dTitle, totalSteps := id, d.Title, d.TotalSteps
				if totalSteps <= 0 {
					totalSteps = steps
				}
				w.emitVoiceTaskReport(cid, "failed", dTitle, title, proxy.ExtractVoiceCompletionSummary(d), totalSteps, fmt.Sprintf("failed:%d", totalSteps))
				if hasAlert && !w.dispatchAlert(func() {
					if dismissKey != "" {
						_ = w.notifier.NotifyDismissApproval(cid, dismissKey)
					}
					_ = w.notifier.NotifyFailed(cid, dTitle, totalSteps)
				}) {
					enqueued = false
				}
				if hasLiveEnd && (!outcome.isCompact || w.notifier.HasActiveLiveActivityForCascade(id)) {
					if !w.dispatchAlert(func() { w.notifier.EmitLiveEnd(context.Background(), cid, dTitle, "FAILED", totalSteps) }) {
						enqueued = false
					}
				}
			} else if dismissKey != "" && hasAlert {
				cid := id
				_ = w.dispatchAlert(func() { _ = w.notifier.NotifyDismissApproval(cid, dismissKey) })
			}
			if enqueued {
				clearPendingFailure()
				if failSig != "" {
					nextPendingFailureNotifiedSig = failSig
				}
			}
			return enqueued
		}

		// If a session held in the recoverable-failure grace window already resumed RUNNING
		// in authoritative trajectory details while the summary cache is still catching up,
		// promote status to RUNNING immediately so pending failure is cancelled cleanly.
		if job.wasPendingFailure && status != "CASCADE_RUN_STATUS_RUNNING" && fetchErr == nil && details != nil &&
			details.Status == "CASCADE_RUN_STATUS_RUNNING" {
			status = "CASCADE_RUN_STATUS_RUNNING"
			if details.TotalSteps > steps {
				steps = details.TotalSteps
			}
		}

		// For /btw side questions (especially synthetic Remote Control stubs or between reconciles),
		// trust authoritative non-RUNNING details.Status so completion/waiting transitions fire immediately
		// without waiting for a stale summary status to catch up.
		if job.isSideQuestion && status == "CASCADE_RUN_STATUS_RUNNING" && fetchErr == nil && details != nil &&
			details.Status != "" && details.Status != "CASCADE_RUN_STATUS_RUNNING" {
			status = details.Status
			curKey := approvalKeyForDetails(details)
			if job.prevPendingApprovalKey == "" || curKey != job.prevPendingApprovalKey {
				job.prevStatus = "CASCADE_RUN_STATUS_RUNNING"
			}
			if details.TotalSteps > steps {
				steps = details.TotalSteps
			}
		} else if !job.isSideQuestion && status == "CASCADE_RUN_STATUS_RUNNING" && fetchErr == nil && details != nil &&
			details.Status != "" && details.Status != "CASCADE_RUN_STATUS_RUNNING" &&
			details.TotalSteps > 0 && details.TotalSteps >= steps &&
			(job.prevStatus == "CASCADE_RUN_STATUS_RUNNING" || job.wasPendingFailure || (job.prevStatus == details.Status && job.prevSteps >= steps)) {
			// Guard against stale RUNNING summaries (e.g. a dropped JetboxSubscribeToSummaries terminal delta):
			// when an authoritative full trajectory fetch already reports a non-RUNNING status at >= summary steps,
			// adopt details.Status immediately and trigger a summary reconcile so notifications never stall until
			// the client reopens the app.
			status = details.Status
			if details.TotalSteps > steps {
				steps = details.TotalSteps
			}
			if job.prevStatus == "CASCADE_RUN_STATUS_RUNNING" {
				proxy.MarkCascadeMutated(id, 4*time.Second)
			}
		}

		if status == "CASCADE_RUN_STATUS_RUNNING" {
			staleZombieRunning := nextBaselineStaleRunning && !job.summaryProgressed
			if !staleZombieRunning {
			runningCount++
			}
			nextWaitingBg = false
			nextWaitingBgSince = time.Time{}
			nextRetries = 0
			nextSwarmIdleSince = time.Time{}
			nextSwarmLastModNano = swarmStateModNano(job.swarmState)
			nextWasWaitingSwarm = job.swarmState != nil && job.swarmState.LiveWorkerCount > 0 &&
				(job.swarmState.IsActivelyWorking() || job.swarmState.IsRecentlyActive(now, swarmRecentActivityWindow))
			if fetchErr == nil && details != nil {
				if staleZombieRunning {
					nextBaselineStaleProbed = true
				}
				curPendingKey := approvalKeyForDetails(details)
				if curPendingKey == "" && job.prevPendingApprovalKey != "" {
					if hasAlert {
						cid, dismissKey := id, job.prevPendingApprovalKey
						_ = w.dispatchAlert(func() {
							_ = w.notifier.NotifyDismissApproval(cid, dismissKey)
						})
					}
				}
				seededBaselineApproval := false
				unchangedPendingApproval := false
				if curPendingKey == "" {
					setPending("")
					clearApprovalRetry()
					nextBaselineWaiting = false
					nextBaselineRunning = false
				} else if (nextBaselineWaiting || nextBaselineRunning || staleZombieRunning) && !job.summaryProgressed {
					// Pre-existing approval from startup/stale baseline: silently seed pendingApprovalKey
					// so neither startup nor subsequent 2h ticks re-push the historical approval.
					setPending(curPendingKey)
					nextBaselineWaiting = false
					nextBaselineRunning = false
					seededBaselineApproval = true
				} else if curPendingKey != job.prevPendingApprovalKey || job.retryPendingApproval {
					setPending(curPendingKey)
					nextBaselineRunning = false
					if hasActiveInteraction(details) {
						cid, dTitle, pi := id, details.Title, details.PendingInteraction
						w.emitVoiceTaskReport(cid, "action", dTitle, title, proxy.ExtractVoiceActionSummary(pi), details.TotalSteps, curPendingKey)
						if hasAlert {
							if now.After(job.cooldownUntil) {
								pState := prev
								w.mu.Lock()
								pState.pendingApprovalRetry = false
								w.mu.Unlock()
								if !w.dispatchAlert(func() {
									if nErr := w.notifier.NotifyAction(cid, dTitle, pi); nErr != nil {
										w.mu.Lock()
										pState.pendingApprovalRetry = true
										pState.actionRetryAfter = w.now().Add(actionNotifyCooldown)
										w.mu.Unlock()
									}
								}) {
									w.mu.Lock()
									pState.pendingApprovalRetry = true
									w.mu.Unlock()
								}
							} else {
								w.mu.Lock()
								prev.pendingApprovalRetry = true
								w.mu.Unlock()
							}
						}
					} else if hasActiveProceed(details) {
						cid, dTitle, totalSteps := id, details.Title, details.TotalSteps
						w.emitVoiceTaskReport(cid, "proceed", dTitle, title, "", totalSteps, curPendingKey)
						if hasAlert {
							if now.After(job.cooldownUntil) {
								pState := prev
								w.mu.Lock()
								pState.pendingApprovalRetry = false
								w.mu.Unlock()
								if !w.dispatchAlert(func() {
									if nErr := w.notifier.NotifyProceed(cid, dTitle, totalSteps); nErr != nil {
										w.mu.Lock()
										pState.pendingApprovalRetry = true
										pState.actionRetryAfter = w.now().Add(actionNotifyCooldown)
										w.mu.Unlock()
									}
								}) {
									w.mu.Lock()
									pState.pendingApprovalRetry = true
									w.mu.Unlock()
								}
							} else {
								w.mu.Lock()
								prev.pendingApprovalRetry = true
								w.mu.Unlock()
							}
						}
					}
				} else {
					setPending(curPendingKey)
					nextBaselineRunning = false
					unchangedPendingApproval = true
				}
				failureFrozen := false
				if !staleZombieRunning && !hasActiveInteraction(details) && !hasActiveProceed(details) &&
					!details.ErrorDismissed && !isChildSubagentDetails(details) {
					if retryErrText, hasRetryErr := proxy.TrailingRecoverableError(details); hasRetryErr {
						failSig := failureProgressSignature(steps, details)
						if nextPendingFailureNotifiedSig != "" && nextPendingFailureNotifiedSig == failSig {
							failureFrozen = true
							clearPendingFailure()
						} else {
							nextPendingFailureNotifiedSig = ""
							hold, sig, reason := evalRecoverableFailureHold(details, true)
							if hold {
								slog.Debug(fmt.Sprintf("[Watcher] ⏳ 抑制运行中会话 %s 可恢复重试失败推送: %s (%s)", shortID(id), reason, truncateString(retryErrText, 80)))
							} else if details.TotalSteps > 0 {
								slog.Info(fmt.Sprintf("[Watcher] ❌ 运行中会话 %s 可恢复重试观察窗已超时，上报任务失败", shortID(id)))
								if dispatchTerminalFailure(details, false, sig) {
									failureFrozen = true
								}
							}
						}
					} else {
						clearPendingFailure()
						nextPendingFailureNotifiedSig = ""
					}
				} else if !staleZombieRunning {
					clearPendingFailure()
					nextPendingFailureNotifiedSig = ""
				}
				if failureFrozen && runningCount > 0 {
					runningCount--
				}
				curSig := ""
				if strings.TrimSpace(details.ParentConversation) == "" {
					curSig = progressSignatureForDetails(steps, details)
				}
				stallFrozen := curSig != "" && nextStallAlertedSig != "" && nextStallAlertedSig == curSig
				if !staleZombieRunning && !failureFrozen && hasLive && !w.isCompactRunning(id, details, job.runStartSteps, now) {
					if seededBaselineApproval || unchangedPendingApproval || stallFrozen {
						w.dispatchExistingLiveUpdate(details)
					} else {
						w.dispatchLiveUpdate(details)
					}
				}
				if hasCacheAudit &&
					strings.TrimSpace(details.ParentConversation) == "" &&
					(job.lastCacheGuardCheckAt.IsZero() || now.Sub(job.lastCacheGuardCheckAt) >= w.effectiveCacheGuardInterval()) {
					nextCacheGuardCheckAt = now
					if meter := w.proxy.FetchContextMeter(id); meter != nil {
						dTitle := details.Title
						if dTitle == "" || dTitle == MsgUntitledSession {
							dTitle = title
						}
						totalSteps := details.TotalSteps
						if totalSteps <= 0 {
							totalSteps = steps
						}
						obs := buildCacheMissObservation(
							id,
							dTitle,
							pickModelName(details, meter),
							"watcher",
							totalSteps,
							meter,
							now,
						)
						_ = w.dispatchAlert(func() {
							_ = w.notifier.ObserveCacheMiss(obs)
						})
					}
				}
				// Long-running stall detection (exempts subagents, approval waits & stale zombie baselines;
				// relaxes threshold during active background commands, and fires at most once per frozen signature).
				if strings.TrimSpace(details.ParentConversation) == "" {
					if staleZombieRunning && nextProgressSig != "" && curSig != nextProgressSig {
						// Live progress detected inside a previously stale RUNNING baseline; promote to live.
						nextBaselineStaleRunning = false
						nextBaselineStaleProbed = false
						staleZombieRunning = false
						runningCount++
					}
					resumedFromApproval := curPendingKey == "" && job.prevPendingApprovalKey != ""
					if hasActiveInteraction(details) || hasActiveProceed(details) || resumedFromApproval || nextProgressAt.IsZero() || curSig != nextProgressSig {
						nextProgressAt = now
						nextProgressSig = curSig
						nextStallAlertedSig = ""
					} else if !staleZombieRunning && !failureFrozen && nextStallAlertedSig != curSig && hasAlert && w.notifier.AlertPreferences().TaskStall {
						threshold := w.effectiveStallThreshold()
						if hasActiveBackgroundCommand(details.RunningTasks) || job.hasSubagent {
							threshold = w.effectiveStallBgThreshold()
						}
						if threshold > 0 {
							stalled := now.Sub(nextProgressAt)
							if stalled >= threshold {
								stalledMins := int(stalled.Minutes())
								if stalledMins < 1 {
									stalledMins = 1
								}
								cid := id
								dTitle := details.Title
								if dTitle == "" || dTitle == MsgUntitledSession {
									dTitle = title
								}
								totalSteps := details.TotalSteps
								if totalSteps <= 0 {
									totalSteps = steps
								}
								pState := prev
								stalledSig := curSig
								w.mu.Lock()
								if pState.failedStallAlertSig == stalledSig {
									pState.failedStallAlertSig = ""
								}
								w.mu.Unlock()
								if w.dispatchAlert(func() {
									if nErr := w.notifier.NotifyStallAlert(cid, dTitle, stalledMins, totalSteps); nErr != nil && pState != nil {
										w.mu.Lock()
										if pState.lastStallAlertedSig == stalledSig {
											pState.lastStallAlertedSig = ""
										}
										pState.failedStallAlertSig = stalledSig
										w.mu.Unlock()
									}
								}) {
									nextStallAlertedSig = curSig
								}
							}
						}
					}
				}
			}
		} else {
			nextProgressAt = time.Time{}
			nextProgressSig = ""
			nextStallAlertedSig = ""
			if job.prevStatus == "CASCADE_RUN_STATUS_RUNNING" && status != "CASCADE_RUN_STATUS_RUNNING" {
				suppressStaleTerminal := nextBaselineStaleRunning && !job.summaryProgressed && job.steps <= job.prevSteps
			// Transition: Running -> Finished / Waiting / Idle
			if fetchErr != nil || details == nil {
				nextRetries++
				if nextRetries <= 3 {
					slog.Warn(fmt.Sprintf("[Watcher] ⚠️ Session %s status transitioned from RUNNING to %s, but FetchTrajectoryDetails failed (retry %d/3)", id, status, nextRetries), "err", fetchErr)
						if !suppressStaleTerminal {
					runningCount++
						}
					w.mu.Lock()
					prev.fetchRetryCount = nextRetries
					prev.lastUpdated = now
					w.mu.Unlock()
					// Do not advance prev.lastStatus yet so we retry on the next tick!
					continue
				}
				slog.Warn(fmt.Sprintf("[Watcher] ⚠️ Session %s transition retries exhausted, notifying based on summary status (%s)", id, status))
				if isCanceledRunStatus(status) {
					cid, dTitle, st := id, title, steps
					enqueued := true
					if job.prevPendingApprovalKey != "" && hasAlert {
						dismissKey := job.prevPendingApprovalKey
						_ = w.dispatchAlert(func() { _ = w.notifier.NotifyDismissApproval(cid, dismissKey) })
					}
					if (!suppressStaleTerminal && hasLiveEnd) || (hasLive && w.notifier.HasActiveLiveActivityForCascade(cid)) {
						if !w.dispatchAlert(func() { w.notifier.EmitLiveEnd(context.Background(), cid, dTitle, "CANCELLED", st) }) {
							enqueued = false
						}
					}
					if !enqueued {
						runningCount++
						continue
					}
				} else if steps > 0 {
					cid, dTitle, st := id, title, steps
					isFailed := status == "CASCADE_RUN_STATUS_FAILED" || status == "CASCADE_RUN_STATUS_ERROR"
						if !suppressStaleTerminal && !isFailed && (job.hasSubagent || (job.swarmState != nil && job.swarmState.IsActivelyWorking()) || job.summaryNotFullyIdle || job.summaryBgTaskCount > 0) {
						if job.prevPendingApprovalKey != "" && hasAlert {
							dismissKey := job.prevPendingApprovalKey
							_ = w.dispatchAlert(func() { _ = w.notifier.NotifyDismissApproval(cid, dismissKey) })
						}
						nextWaitingBg = true
						nextWasWaitingSwarm = job.swarmState != nil && job.swarmState.LiveWorkerCount > 0
						nextSwarmIdleSince = time.Time{}
						nextSwarmLastModNano = swarmStateModNano(job.swarmState)
						runningCount++
						nextRetries = 0
					} else {
						enqueued := true
						dismissKey := job.prevPendingApprovalKey
						inFlight, manual, _ := w.proxy.AutoCompactInFlightInfo(id, now)
						suppressCompact := false
						if inFlight {
							compactTurnHandled = true
							_, _ = w.proxy.CompleteAutoCompactInFlight(id, nil, nil, isFailed, now)
							suppressCompact = !isFailed || !manual
						}
							if suppressCompact || suppressStaleTerminal {
							if dismissKey != "" && hasAlert {
								_ = w.dispatchAlert(func() { _ = w.notifier.NotifyDismissApproval(cid, dismissKey) })
							}
							if hasLive && w.notifier.HasActiveLiveActivityForCascade(cid) {
								finalState := "COMPLETED"
								if isFailed {
									finalState = "FAILED"
								}
								if !w.dispatchAlert(func() { w.notifier.EmitLiveEnd(context.Background(), cid, dTitle, finalState, st) }) {
									enqueued = false
								}
							}
						} else {
							if hasAlert {
								if isFailed {
									if !w.dispatchAlert(func() {
										if dismissKey != "" {
											_ = w.notifier.NotifyDismissApproval(cid, dismissKey)
										}
										_ = w.notifier.NotifyFailed(cid, dTitle, st)
									}) {
										enqueued = false
									}
								} else if !w.dispatchAlert(func() {
									if dismissKey != "" {
										_ = w.notifier.NotifyDismissApproval(cid, dismissKey)
									}
									_ = w.notifier.NotifyCompleted(cid, dTitle, st)
								}) {
									enqueued = false
								}
							}
							if hasLiveEnd {
								finalState := "COMPLETED"
								if isFailed {
									finalState = "FAILED"
								}
								if !w.dispatchAlert(func() { w.notifier.EmitLiveEnd(context.Background(), cid, dTitle, finalState, st) }) {
									enqueued = false
								}
							}
							if isFailed {
								w.emitVoiceTaskReport(cid, "failed", dTitle, title, "", st, fmt.Sprintf("failed:%d", st))
							} else {
								w.emitVoiceTaskReport(cid, "completed", dTitle, title, "", st, fmt.Sprintf("completed:%d", st))
							}
						}
						if !enqueued {
							runningCount++
							continue
						}
						nextWaitingBg = false
						nextWasWaitingSwarm = false
						nextSwarmIdleSince = time.Time{}
					}
				} else if job.prevPendingApprovalKey != "" && hasAlert {
					cid, dismissKey := id, job.prevPendingApprovalKey
					_ = w.dispatchAlert(func() { _ = w.notifier.NotifyDismissApproval(cid, dismissKey) })
				}
				setPending("")
				clearApprovalRetry()
				nextRetries = 0
				nextBaselineStaleRunning = false
				nextBaselineStaleProbed = false
				nextBaselineRunning = false
				nextBaselineWaiting = false
			} else {
				nextRetries = 0
				enqueued := true
				isChild := isChildSubagentDetails(details)
				if isCanceledRunStatus(status) || isCanceledRunStatus(details.Status) {
					clearPendingFailure()
					nextPendingFailureNotifiedSig = ""
					if job.prevPendingApprovalKey != "" && hasAlert {
						cid, dismissKey := id, job.prevPendingApprovalKey
						_ = w.dispatchAlert(func() { _ = w.notifier.NotifyDismissApproval(cid, dismissKey) })
					}
					setPending("")
					clearApprovalRetry()
					nextWaitingBg = false
					nextWasWaitingSwarm = false
					nextSwarmIdleSince = time.Time{}
					if !isChild && ((!suppressStaleTerminal && hasLiveEnd) || (hasLive && w.notifier.HasActiveLiveActivityForCascade(id))) {
						cid, dTitle, totalSteps := id, details.Title, details.TotalSteps
						if totalSteps <= 0 {
							totalSteps = steps
						}
						if !w.dispatchAlert(func() { w.notifier.EmitLiveEnd(context.Background(), cid, dTitle, "CANCELLED", totalSteps) }) {
							enqueued = false
						}
					}
				} else if hasActiveInteraction(details) {
					clearPendingFailure()
					nextPendingFailureNotifiedSig = ""
					appKey := approvalKeyForDetails(details)
					if suppressStaleTerminal || ((nextBaselineWaiting || nextBaselineRunning) && !job.summaryProgressed) {
						// Stale/pre-restart RUNNING baseline healed directly into an old waiting approval;
						// record pending key silently without firing a stale push or Push-to-Start Live Activity.
						setPending(appKey)
						clearApprovalRetry()
						if hasLive && !suppressStaleTerminal {
							w.dispatchExistingLiveUpdate(details)
						}
					} else {
						cid, dTitle, pi := id, details.Title, details.PendingInteraction
						w.emitVoiceTaskReport(cid, "action", dTitle, title, proxy.ExtractVoiceActionSummary(pi), details.TotalSteps, appKey)
						if !hasAlert {
							setPending(appKey)
						} else if !now.After(job.cooldownUntil) {
							setPending("")
							w.mu.Lock()
							prev.pendingApprovalRetry = true
							w.mu.Unlock()
						} else {
							setPending(appKey)
							if !w.dispatchApprovalAlert(prev, appKey, func() error { return w.notifier.NotifyAction(cid, dTitle, pi) }) {
								enqueued = false
							}
						}
						if hasLive {
							w.dispatchLiveUpdate(details)
						}
					}
				} else if hasActiveProceed(details) {
					clearPendingFailure()
					nextPendingFailureNotifiedSig = ""
					appKey := approvalKeyForDetails(details)
					if suppressStaleTerminal || ((nextBaselineWaiting || nextBaselineRunning) && !job.summaryProgressed) {
						setPending(appKey)
						clearApprovalRetry()
						if hasLive && !suppressStaleTerminal {
							w.dispatchExistingLiveUpdate(details)
						}
					} else {
						cid, dTitle, totalSteps := id, details.Title, details.TotalSteps
						w.emitVoiceTaskReport(cid, "proceed", dTitle, title, "", totalSteps, appKey)
						if !hasAlert {
							setPending(appKey)
						} else if !now.After(job.cooldownUntil) {
							setPending("")
							w.mu.Lock()
							prev.pendingApprovalRetry = true
							w.mu.Unlock()
						} else {
							setPending(appKey)
							if !w.dispatchApprovalAlert(prev, appKey, func() error { return w.notifier.NotifyProceed(cid, dTitle, totalSteps) }) {
								enqueued = false
							}
						}
						if hasLive {
							w.dispatchLiveUpdate(details)
						}
					}
				} else if hasActiveError(details) && details.TotalSteps > 0 {
					failSig := failureProgressSignature(steps, details)
					if !suppressStaleTerminal && !isChild && !details.ErrorDismissed &&
						nextPendingFailureNotifiedSig != failSig {
						if hold, _, holdReason := evalRecoverableFailureHold(details, false); hold {
							slog.Debug(fmt.Sprintf("[Watcher] ⏳ 抑制会话 %s 可恢复错误失败推送: %s", shortID(id), holdReason))
							nextWaitingBg = false
							nextWasWaitingSwarm = false
							nextSwarmIdleSince = time.Time{}
							runningCount++
						} else if !dispatchTerminalFailure(details, suppressStaleTerminal, failSig) {
							enqueued = false
						}
					} else if !dispatchTerminalFailure(details, suppressStaleTerminal, failSig) {
						enqueued = false
					}
				} else if (details.Status == "CASCADE_RUN_STATUS_COMPLETED" || details.Status == "CASCADE_RUN_STATUS_IDLE") && details.TotalSteps > 0 {
					clearPendingFailure()
					nextPendingFailureNotifiedSig = ""
						inProgress, holdReason := false, ""
						if !suppressStaleTerminal {
							inProgress, holdReason = evalCompletionHold(details)
						}
					if inProgress {
						slog.Debug(fmt.Sprintf("[Watcher] ⏳ 抑制会话 %s 中间完成推送: %s", shortID(id), holdReason))
						if job.prevPendingApprovalKey != "" {
							if hasAlert {
								cid, dismissKey := id, job.prevPendingApprovalKey
								_ = w.dispatchAlert(func() { _ = w.notifier.NotifyDismissApproval(cid, dismissKey) })
							}
							setPending("")
						}
						clearApprovalRetry()
						nextWaitingBg = true
						runningCount++
						if hasLive && !w.isCompactRunning(id, details, job.runStartSteps, now) {
							w.dispatchLiveUpdate(details)
						}
					} else {
						dismissKey := job.prevPendingApprovalKey
						setPending("")
						clearApprovalRetry()
						nextWaitingBg = false
						nextWasWaitingSwarm = false
						nextSwarmIdleSince = time.Time{}
						outcome := w.resolveCompactTerminalOutcome(id, details, job.runStartSteps, false, now)
						if outcome.isCompact {
							compactTurnHandled = true
						}
							if outcome.suppressAlert || suppressStaleTerminal {
							if dismissKey != "" && hasAlert {
								cid := id
								_ = w.dispatchAlert(func() { _ = w.notifier.NotifyDismissApproval(cid, dismissKey) })
							}
							if hasLive && !isChild && w.notifier.HasActiveLiveActivityForCascade(id) {
								cid, dTitle, totalSteps := id, details.Title, details.TotalSteps
								if !w.dispatchAlert(func() { w.notifier.EmitLiveEnd(context.Background(), cid, dTitle, "COMPLETED", totalSteps) }) {
									enqueued = false
								}
							}
						} else if !isChild {
							cid, dTitle, totalSteps := id, details.Title, details.TotalSteps
							if outcome.failed {
								w.emitVoiceTaskReport(cid, "failed", dTitle, title, proxy.ExtractVoiceCompletionSummary(details), totalSteps, fmt.Sprintf("failed:%d", totalSteps))
								if hasAlert && !w.dispatchAlert(func() {
									if dismissKey != "" {
										_ = w.notifier.NotifyDismissApproval(cid, dismissKey)
									}
									_ = w.notifier.NotifyFailed(cid, dTitle, totalSteps)
								}) {
									enqueued = false
								}
								if hasLiveEnd && (!outcome.isCompact || w.notifier.HasActiveLiveActivityForCascade(id)) {
									if !w.dispatchAlert(func() { w.notifier.EmitLiveEnd(context.Background(), cid, dTitle, "FAILED", totalSteps) }) {
										enqueued = false
									}
								}
							} else {
								w.emitVoiceTaskReport(cid, "completed", dTitle, title, proxy.ExtractVoiceCompletionSummary(details), totalSteps, fmt.Sprintf("completed:%d", totalSteps))
								replyPreview := ""
								if hasAlert && w.notifier.RichCompletionEnabled() {
									replyPreview = extractLastAgentPreview(details)
								}
								if hasAlert && !w.dispatchAlert(func() {
									if dismissKey != "" {
										_ = w.notifier.NotifyDismissApproval(cid, dismissKey)
									}
									_ = w.notifier.notifyCompletedWithPreview(cid, dTitle, totalSteps, replyPreview, true)
								}) {
									enqueued = false
								}
								if hasLiveEnd {
									if !w.dispatchAlert(func() { w.notifier.EmitLiveEnd(context.Background(), cid, dTitle, "COMPLETED", totalSteps) }) {
										enqueued = false
									}
								}
							}
						} else if dismissKey != "" && hasAlert {
							cid := id
							_ = w.dispatchAlert(func() { _ = w.notifier.NotifyDismissApproval(cid, dismissKey) })
						}
					}
				} else if job.prevPendingApprovalKey != "" {
					if hasAlert {
						cid, dismissKey := id, job.prevPendingApprovalKey
						_ = w.dispatchAlert(func() { _ = w.notifier.NotifyDismissApproval(cid, dismissKey) })
					}
					setPending("")
					clearApprovalRetry()
				} else {
					clearApprovalRetry()
				}
				if !enqueued {
					// Queue full: retain RUNNING state so next tick retries instead of dropping terminal alert.
					runningCount++
					continue
					}
					nextBaselineStaleRunning = false
					nextBaselineStaleProbed = false
					nextBaselineRunning = false
					if nextPendingKey != "" {
						nextBaselineWaiting = false
					} else if suppressStaleTerminal && job.isWaitingForUser {
						nextBaselineWaiting = true
					}
			}
		} else if job.wasWaitingBg {
			// Session was waiting for background task, Swarm collaboration, or transitional step to finish while in IDLE
			if fetchErr == nil && details != nil {
				inProgress, _ := evalCompletionHold(details)
				if !inProgress {
					enqueued := true
					isChild := isChildSubagentDetails(details)
					slog.Info(fmt.Sprintf("[Watcher] ✅ 会话 %s 后台任务已完成", shortID(id)))
					if isCanceledRunStatus(status) || isCanceledRunStatus(details.Status) {
						if job.prevPendingApprovalKey != "" && hasAlert {
							cid, dismissKey := id, job.prevPendingApprovalKey
							_ = w.dispatchAlert(func() { _ = w.notifier.NotifyDismissApproval(cid, dismissKey) })
						}
						setPending("")
						clearApprovalRetry()
						if hasLiveEnd && !isChild {
							cid, dTitle, totalSteps := id, details.Title, details.TotalSteps
							if totalSteps <= 0 {
								totalSteps = steps
							}
							if !w.dispatchAlert(func() { w.notifier.EmitLiveEnd(context.Background(), cid, dTitle, "CANCELLED", totalSteps) }) {
								enqueued = false
							}
						}
					} else if hasActiveInteraction(details) {
						appKey := approvalKeyForDetails(details)
						cid, dTitle, pi := id, details.Title, details.PendingInteraction
						w.emitVoiceTaskReport(cid, "action", dTitle, title, proxy.ExtractVoiceActionSummary(pi), details.TotalSteps, appKey)
						if !hasAlert {
							setPending(appKey)
						} else if !now.After(job.cooldownUntil) {
							setPending("")
							w.mu.Lock()
							prev.pendingApprovalRetry = true
							w.mu.Unlock()
						} else {
							setPending(appKey)
							if !w.dispatchApprovalAlert(prev, appKey, func() error { return w.notifier.NotifyAction(cid, dTitle, pi) }) {
								enqueued = false
							}
						}
						if hasLive {
							w.dispatchLiveUpdate(details)
						}
					} else if hasActiveProceed(details) {
						appKey := approvalKeyForDetails(details)
						cid, dTitle, totalSteps := id, details.Title, details.TotalSteps
						w.emitVoiceTaskReport(cid, "proceed", dTitle, title, "", totalSteps, appKey)
						if !hasAlert {
							setPending(appKey)
						} else if !now.After(job.cooldownUntil) {
							setPending("")
							w.mu.Lock()
							prev.pendingApprovalRetry = true
							w.mu.Unlock()
						} else {
							setPending(appKey)
							if !w.dispatchApprovalAlert(prev, appKey, func() error { return w.notifier.NotifyProceed(cid, dTitle, totalSteps) }) {
								enqueued = false
							}
						}
						if hasLive {
							w.dispatchLiveUpdate(details)
						}
					} else if hasActiveError(details) && details.TotalSteps > 0 {
						failSig := failureProgressSignature(steps, details)
						if !isChild && !details.ErrorDismissed && nextPendingFailureNotifiedSig != failSig {
							if hold, _, holdReason := evalRecoverableFailureHold(details, false); hold {
								slog.Debug(fmt.Sprintf("[Watcher] ⏳ 抑制后台完成会话 %s 可恢复错误失败推送: %s", shortID(id), holdReason))
								runningCount++
							} else if !dispatchTerminalFailure(details, false, failSig) {
								enqueued = false
							}
						} else if !dispatchTerminalFailure(details, false, failSig) {
							enqueued = false
						}
					} else if details.TotalSteps > 0 {
						clearPendingFailure()
						nextPendingFailureNotifiedSig = ""
						dismissKey := job.prevPendingApprovalKey
						setPending("")
						clearApprovalRetry()
						outcome := w.resolveCompactTerminalOutcome(id, details, job.runStartSteps, false, now)
						if outcome.isCompact {
							compactTurnHandled = true
						}
						if outcome.suppressAlert {
							if dismissKey != "" && hasAlert {
								cid := id
								_ = w.dispatchAlert(func() { _ = w.notifier.NotifyDismissApproval(cid, dismissKey) })
							}
							if hasLive && !isChild && w.notifier.HasActiveLiveActivityForCascade(id) {
								cid, dTitle, totalSteps := id, details.Title, details.TotalSteps
								if !w.dispatchAlert(func() { w.notifier.EmitLiveEnd(context.Background(), cid, dTitle, "COMPLETED", totalSteps) }) {
									enqueued = false
								}
							}
						} else if !isChild {
							cid, dTitle, totalSteps := id, details.Title, details.TotalSteps
							if outcome.failed {
								w.emitVoiceTaskReport(cid, "failed", dTitle, title, proxy.ExtractVoiceCompletionSummary(details), totalSteps, fmt.Sprintf("failed:%d", totalSteps))
								if hasAlert && !w.dispatchAlert(func() {
									if dismissKey != "" {
										_ = w.notifier.NotifyDismissApproval(cid, dismissKey)
									}
									_ = w.notifier.NotifyFailed(cid, dTitle, totalSteps)
								}) {
									enqueued = false
								}
								if hasLiveEnd && (!outcome.isCompact || w.notifier.HasActiveLiveActivityForCascade(id)) {
									if !w.dispatchAlert(func() { w.notifier.EmitLiveEnd(context.Background(), cid, dTitle, "FAILED", totalSteps) }) {
										enqueued = false
									}
								}
							} else {
								w.emitVoiceTaskReport(cid, "completed", dTitle, title, proxy.ExtractVoiceCompletionSummary(details), totalSteps, fmt.Sprintf("completed:%d", totalSteps))
								replyPreview := ""
								if hasAlert && w.notifier.RichCompletionEnabled() {
									replyPreview = extractLastAgentPreview(details)
								}
								if hasAlert && !w.dispatchAlert(func() {
									if dismissKey != "" {
										_ = w.notifier.NotifyDismissApproval(cid, dismissKey)
									}
									_ = w.notifier.notifyCompletedWithPreview(cid, dTitle, totalSteps, replyPreview, true)
								}) {
									enqueued = false
								}
								if hasLiveEnd {
									if !w.dispatchAlert(func() { w.notifier.EmitLiveEnd(context.Background(), cid, dTitle, "COMPLETED", totalSteps) }) {
										enqueued = false
									}
								}
							}
						} else if dismissKey != "" && hasAlert {
							cid := id
							_ = w.dispatchAlert(func() { _ = w.notifier.NotifyDismissApproval(cid, dismissKey) })
						}
					} else if job.prevPendingApprovalKey != "" {
						if hasAlert {
							cid, dismissKey := id, job.prevPendingApprovalKey
							_ = w.dispatchAlert(func() { _ = w.notifier.NotifyDismissApproval(cid, dismissKey) })
						}
						setPending("")
						clearApprovalRetry()
					} else {
						clearApprovalRetry()
					}
					if !enqueued {
						runningCount++
						continue
					}
					nextWaitingBg = false
					nextWasWaitingSwarm = false
					nextSwarmIdleSince = time.Time{}
				} else {
					curPendingKey := approvalKeyForDetails(details)
					seededSilentBaseline := false
					unchangedPendingApproval := false
					if job.prevPendingApprovalKey != "" && curPendingKey == "" {
						if hasAlert {
							cid, dismissKey := id, job.prevPendingApprovalKey
							_ = w.dispatchAlert(func() { _ = w.notifier.NotifyDismissApproval(cid, dismissKey) })
						}
						setPending("")
						clearApprovalRetry()
					} else if curPendingKey != "" && (curPendingKey != job.prevPendingApprovalKey || job.retryPendingApproval) {
							if nextBaselineWaiting && !job.summaryProgressed {
								setPending(curPendingKey)
								nextBaselineWaiting = false
								seededSilentBaseline = true
							} else if hasActiveInteraction(details) {
							cid, dTitle, pi := id, details.Title, details.PendingInteraction
							w.emitVoiceTaskReport(cid, "action", dTitle, title, proxy.ExtractVoiceActionSummary(pi), details.TotalSteps, curPendingKey)
							if !hasAlert {
								setPending(curPendingKey)
							} else if now.After(job.cooldownUntil) && w.dispatchApprovalAlert(prev, curPendingKey, func() error { return w.notifier.NotifyAction(cid, dTitle, pi) }) {
								setPending(curPendingKey)
							} else {
								setPending("")
								w.mu.Lock()
								prev.pendingApprovalRetry = true
								w.mu.Unlock()
							}
						} else if hasActiveProceed(details) {
							cid, dTitle, st := id, details.Title, details.TotalSteps
							w.emitVoiceTaskReport(cid, "proceed", dTitle, title, "", st, curPendingKey)
							if !hasAlert {
								setPending(curPendingKey)
							} else if now.After(job.cooldownUntil) && w.dispatchApprovalAlert(prev, curPendingKey, func() error { return w.notifier.NotifyProceed(cid, dTitle, st) }) {
								setPending(curPendingKey)
							} else {
								setPending("")
								w.mu.Lock()
								prev.pendingApprovalRetry = true
								w.mu.Unlock()
							}
						} else {
							setPending(curPendingKey)
						}
					} else if curPendingKey != "" {
						unchangedPendingApproval = true
					}
					runningCount++ // Still waiting, keep scan frequency fast (1500ms)
					if hasLive {
						if seededSilentBaseline || unchangedPendingApproval {
							w.dispatchExistingLiveUpdate(details)
						} else {
							w.dispatchLiveUpdate(details)
						}
					}
				}
			} else {
				// Bound background-wait trajectory fetch failures so a permanently unreadable
				// session cannot wedge waitingForBackground=true and IdleSince()=false forever.
				nextRetries++
				if nextRetries <= 3 {
					w.mu.Lock()
					if st, ok := w.knownSessions[id]; ok && st == job.prev {
						st.fetchRetryCount = nextRetries
					}
					w.mu.Unlock()
					runningCount++
					continue
				}
				slog.Warn(fmt.Sprintf("[Watcher] ⚠️ Session %s background-wait fetch retries exhausted, clearing background wait", shortID(id)))
				if job.prevPendingApprovalKey != "" && hasAlert {
					cid, dismissKey := id, job.prevPendingApprovalKey
					_ = w.dispatchAlert(func() { _ = w.notifier.NotifyDismissApproval(cid, dismissKey) })
				}
				setPending("")
				clearApprovalRetry()
				nextWaitingBg = false
				nextWasWaitingSwarm = false
				nextSwarmIdleSince = time.Time{}
				nextRetries = 0
			}
		} else if job.wasPendingFailure {
			// Session is inside the recoverable-failure observation/debounce window while in ERROR/IDLE.
			if fetchErr == nil && details != nil {
				nextRetries = 0
				enqueued := true
				isChild := isChildSubagentDetails(details)
				if isCanceledRunStatus(status) || isCanceledRunStatus(details.Status) {
					clearPendingFailure()
					nextPendingFailureNotifiedSig = ""
					if job.prevPendingApprovalKey != "" && hasAlert {
						cid, dismissKey := id, job.prevPendingApprovalKey
						_ = w.dispatchAlert(func() { _ = w.notifier.NotifyDismissApproval(cid, dismissKey) })
					}
					setPending("")
					clearApprovalRetry()
					if hasLiveEnd && !isChild {
						cid, dTitle, totalSteps := id, details.Title, details.TotalSteps
						if totalSteps <= 0 {
							totalSteps = steps
						}
						if !w.dispatchAlert(func() { w.notifier.EmitLiveEnd(context.Background(), cid, dTitle, "CANCELLED", totalSteps) }) {
							enqueued = false
						}
					}
				} else if hasActiveInteraction(details) {
					clearPendingFailure()
					nextPendingFailureNotifiedSig = ""
					appKey := approvalKeyForDetails(details)
					cid, dTitle, pi := id, details.Title, details.PendingInteraction
					w.emitVoiceTaskReport(cid, "action", dTitle, title, proxy.ExtractVoiceActionSummary(pi), details.TotalSteps, appKey)
					if !hasAlert {
						setPending(appKey)
					} else if !now.After(job.cooldownUntil) {
						setPending("")
						w.mu.Lock()
						prev.pendingApprovalRetry = true
						w.mu.Unlock()
					} else {
						setPending(appKey)
						if !w.dispatchApprovalAlert(prev, appKey, func() error { return w.notifier.NotifyAction(cid, dTitle, pi) }) {
							enqueued = false
						}
					}
					if hasLive {
						w.dispatchLiveUpdate(details)
					}
				} else if hasActiveProceed(details) {
					clearPendingFailure()
					nextPendingFailureNotifiedSig = ""
					appKey := approvalKeyForDetails(details)
					cid, dTitle, totalSteps := id, details.Title, details.TotalSteps
					w.emitVoiceTaskReport(cid, "proceed", dTitle, title, "", totalSteps, appKey)
					if !hasAlert {
						setPending(appKey)
					} else if !now.After(job.cooldownUntil) {
						setPending("")
						w.mu.Lock()
						prev.pendingApprovalRetry = true
						w.mu.Unlock()
					} else {
						setPending(appKey)
						if !w.dispatchApprovalAlert(prev, appKey, func() error { return w.notifier.NotifyProceed(cid, dTitle, totalSteps) }) {
							enqueued = false
						}
					}
					if hasLive {
						w.dispatchLiveUpdate(details)
					}
				} else if hasActiveError(details) && details.TotalSteps > 0 {
					failSig := failureProgressSignature(steps, details)
					if !isChild && !details.ErrorDismissed && nextPendingFailureNotifiedSig != failSig {
						if hold, _, holdReason := evalRecoverableFailureHold(details, false); hold {
							slog.Debug(fmt.Sprintf("[Watcher] ⏳ 会话 %s 仍在可恢复重试观察窗内: %s", shortID(id), holdReason))
							runningCount++
						} else if !dispatchTerminalFailure(details, false, failSig) {
							enqueued = false
						}
					} else if !dispatchTerminalFailure(details, false, failSig) {
						enqueued = false
					}
				} else if (details.Status == "CASCADE_RUN_STATUS_COMPLETED" || details.Status == "CASCADE_RUN_STATUS_IDLE") && details.TotalSteps > 0 {
					// Session recovered from transient retry error and reached IDLE/COMPLETED!
					clearPendingFailure()
					nextPendingFailureNotifiedSig = ""
					inProgress, holdReason := evalCompletionHold(details)
					if inProgress {
						slog.Debug(fmt.Sprintf("[Watcher] ⏳ 会话 %s 重试恢复后进入后台等待: %s", shortID(id), holdReason))
						if job.prevPendingApprovalKey != "" {
							if hasAlert {
								cid, dismissKey := id, job.prevPendingApprovalKey
								_ = w.dispatchAlert(func() { _ = w.notifier.NotifyDismissApproval(cid, dismissKey) })
							}
							setPending("")
						}
						clearApprovalRetry()
						nextWaitingBg = true
						runningCount++
						if hasLive && !w.isCompactRunning(id, details, job.runStartSteps, now) {
							w.dispatchLiveUpdate(details)
						}
					} else {
						dismissKey := job.prevPendingApprovalKey
						setPending("")
						clearApprovalRetry()
						nextWaitingBg = false
						nextWasWaitingSwarm = false
						nextSwarmIdleSince = time.Time{}
						outcome := w.resolveCompactTerminalOutcome(id, details, job.runStartSteps, false, now)
						if outcome.isCompact {
							compactTurnHandled = true
						}
						if outcome.suppressAlert {
							if dismissKey != "" && hasAlert {
								cid := id
								_ = w.dispatchAlert(func() { _ = w.notifier.NotifyDismissApproval(cid, dismissKey) })
							}
							if hasLive && !isChild && w.notifier.HasActiveLiveActivityForCascade(id) {
								cid, dTitle, totalSteps := id, details.Title, details.TotalSteps
								if !w.dispatchAlert(func() { w.notifier.EmitLiveEnd(context.Background(), cid, dTitle, "COMPLETED", totalSteps) }) {
									enqueued = false
								}
							}
						} else if !isChild {
							cid, dTitle, totalSteps := id, details.Title, details.TotalSteps
							if outcome.failed {
								w.emitVoiceTaskReport(cid, "failed", dTitle, title, proxy.ExtractVoiceCompletionSummary(details), totalSteps, fmt.Sprintf("failed:%d", totalSteps))
								if hasAlert && !w.dispatchAlert(func() {
									if dismissKey != "" {
										_ = w.notifier.NotifyDismissApproval(cid, dismissKey)
									}
									_ = w.notifier.NotifyFailed(cid, dTitle, totalSteps)
								}) {
									enqueued = false
								}
								if hasLiveEnd && (!outcome.isCompact || w.notifier.HasActiveLiveActivityForCascade(id)) {
									if !w.dispatchAlert(func() { w.notifier.EmitLiveEnd(context.Background(), cid, dTitle, "FAILED", totalSteps) }) {
										enqueued = false
									}
								}
							} else {
								w.emitVoiceTaskReport(cid, "completed", dTitle, title, proxy.ExtractVoiceCompletionSummary(details), totalSteps, fmt.Sprintf("completed:%d", totalSteps))
								replyPreview := ""
								if hasAlert && w.notifier.RichCompletionEnabled() {
									replyPreview = extractLastAgentPreview(details)
								}
								if hasAlert && !w.dispatchAlert(func() {
									if dismissKey != "" {
										_ = w.notifier.NotifyDismissApproval(cid, dismissKey)
									}
									_ = w.notifier.notifyCompletedWithPreview(cid, dTitle, totalSteps, replyPreview, true)
								}) {
									enqueued = false
								}
								if hasLiveEnd {
									if !w.dispatchAlert(func() { w.notifier.EmitLiveEnd(context.Background(), cid, dTitle, "COMPLETED", totalSteps) }) {
										enqueued = false
									}
								}
							}
						} else if dismissKey != "" && hasAlert {
							cid := id
							_ = w.dispatchAlert(func() { _ = w.notifier.NotifyDismissApproval(cid, dismissKey) })
						}
					}
				} else {
					clearPendingFailure()
					nextPendingFailureNotifiedSig = ""
					if job.prevPendingApprovalKey != "" {
						if hasAlert {
							cid, dismissKey := id, job.prevPendingApprovalKey
							_ = w.dispatchAlert(func() { _ = w.notifier.NotifyDismissApproval(cid, dismissKey) })
						}
						setPending("")
					}
					clearApprovalRetry()
				}
				if !enqueued {
					runningCount++
					continue
				}
			} else {
				// Bound trajectory fetch failures while observing a recoverable failure.
				nextRetries++
				if nextRetries <= 3 {
					w.mu.Lock()
					if st, ok := w.knownSessions[id]; ok && st == job.prev {
						st.fetchRetryCount = nextRetries
					}
					w.mu.Unlock()
					runningCount++
					continue
				}
				slog.Warn(fmt.Sprintf("[Watcher] ⚠️ Session %s pending-failure fetch retries exhausted, falling back to summary status (%s)", shortID(id), status))
				clearPendingFailure()
				nextRetries = 0
				isFailed := status == "CASCADE_RUN_STATUS_FAILED" || status == "CASCADE_RUN_STATUS_ERROR"
				if isFailed && steps > 0 {
					cid, dTitle, st := id, title, steps
					dismissKey := job.prevPendingApprovalKey
					inFlight, manual, _ := w.proxy.AutoCompactInFlightInfo(id, now)
					suppressCompact := false
					if inFlight {
						compactTurnHandled = true
						_, _ = w.proxy.CompleteAutoCompactInFlight(id, nil, nil, true, now)
						suppressCompact = !manual
					}
					if !suppressCompact {
						if hasAlert {
							_ = w.dispatchAlert(func() {
								if dismissKey != "" {
									_ = w.notifier.NotifyDismissApproval(cid, dismissKey)
								}
								_ = w.notifier.NotifyFailed(cid, dTitle, st)
							})
						}
						if hasLiveEnd {
							_ = w.dispatchAlert(func() { w.notifier.EmitLiveEnd(context.Background(), cid, dTitle, "FAILED", st) })
						}
						w.emitVoiceTaskReport(cid, "failed", dTitle, title, "", st, fmt.Sprintf("failed:%d", st))
					} else if hasLive && w.notifier.HasActiveLiveActivityForCascade(cid) {
						_ = w.dispatchAlert(func() { w.notifier.EmitLiveEnd(context.Background(), cid, dTitle, "FAILED", st) })
					}
				} else if job.prevPendingApprovalKey != "" && hasAlert {
					cid, dismissKey := id, job.prevPendingApprovalKey
					_ = w.dispatchAlert(func() { _ = w.notifier.NotifyDismissApproval(cid, dismissKey) })
				}
				setPending("")
				clearApprovalRetry()
			}
		} else if job.prevPendingApprovalKey != "" {
			// Session was idle/waiting with a tracked approval; detect external resolution (e.g., rejected/cancelled on desktop).
			if fetchErr == nil && details != nil {
				curPendingKey := approvalKeyForDetails(details)
				if curPendingKey == "" {
					if hasAlert {
						cid, dismissKey := id, job.prevPendingApprovalKey
						_ = w.dispatchAlert(func() { _ = w.notifier.NotifyDismissApproval(cid, dismissKey) })
					}
					if hasLive || hasLiveEnd {
						if inProg, _ := IsCascadeInProgressWithSignals(details, progressSignals); inProg {
							if hasLive {
								w.dispatchLiveUpdate(details)
							}
						} else if hasLiveEnd {
							finalStatus := "COMPLETED"
							if hasActiveError(details) {
								finalStatus = "FAILED"
							} else if isCanceledRunStatus(status) || isCanceledRunStatus(details.Status) {
								finalStatus = "CANCELLED"
							}
							cid, dTitle, st := id, details.Title, details.TotalSteps
							_ = w.dispatchAlert(func() { w.notifier.EmitLiveEnd(context.Background(), cid, dTitle, finalStatus, st) })
						}
					}
					setPending("")
					clearApprovalRetry()
				} else if curPendingKey != job.prevPendingApprovalKey || job.retryPendingApproval {
					if hasLive {
						w.dispatchLiveUpdate(details)
					}
					if hasActiveInteraction(details) {
						cid, dTitle, pi := id, details.Title, details.PendingInteraction
						w.emitVoiceTaskReport(cid, "action", dTitle, title, proxy.ExtractVoiceActionSummary(pi), details.TotalSteps, curPendingKey)
						if !hasAlert {
							setPending(curPendingKey)
						} else if now.After(job.cooldownUntil) && w.dispatchApprovalAlert(prev, curPendingKey, func() error { return w.notifier.NotifyAction(cid, dTitle, pi) }) {
							setPending(curPendingKey)
						} else {
							setPending("")
							w.mu.Lock()
							prev.pendingApprovalRetry = true
							w.mu.Unlock()
						}
					} else if hasActiveProceed(details) {
						cid, dTitle, st := id, details.Title, details.TotalSteps
						w.emitVoiceTaskReport(cid, "proceed", dTitle, title, "", st, curPendingKey)
						if !hasAlert {
							setPending(curPendingKey)
						} else if now.After(job.cooldownUntil) && w.dispatchApprovalAlert(prev, curPendingKey, func() error { return w.notifier.NotifyProceed(cid, dTitle, st) }) {
							setPending(curPendingKey)
						} else {
							setPending("")
							w.mu.Lock()
							prev.pendingApprovalRetry = true
							w.mu.Unlock()
						}
					} else {
						setPending(curPendingKey)
					}
				}
			}
		} else if job.isWaitingForUser || job.sideQuestionAdvanced || job.retryPendingApproval {
			if fetchErr != nil && job.sideQuestionAdvanced {
				if job.prevRetries < 3 {
					// Preserve lastSteps / initial status on transient fetch failure so the next tick retries /btw alerts.
					w.mu.Lock()
					prev.fetchRetryCount = job.prevRetries + 1
					w.mu.Unlock()
					continue
				}
				// Retries exhausted for this /btw advance: reset counter so future turns get a fresh retry budget.
				nextRetries = 0
			}
			// Session entered WAITING_FOR_USER (or a /btw side question advanced to waiting/completed
			// between summary reconciles, or a failed approval alert is due for retry).
			if fetchErr == nil && details != nil {
				nextRetries = 0
				isChild := isChildSubagentDetails(details)
				if details.TotalSteps > steps {
					steps = details.TotalSteps
				}
				if hasActiveInteraction(details) {
					appKey := approvalKeyForDetails(details)
					if appKey != "" && appKey != job.prevPendingApprovalKey {
							if nextBaselineWaiting && !job.summaryProgressed {
								setPending(appKey)
								nextBaselineWaiting = false
							} else {
						cid, dTitle, pi := id, details.Title, details.PendingInteraction
						w.emitVoiceTaskReport(cid, "action", dTitle, title, proxy.ExtractVoiceActionSummary(pi), details.TotalSteps, appKey)
						if !hasAlert {
							setPending(appKey)
						} else if now.After(job.cooldownUntil) && w.dispatchApprovalAlert(prev, appKey, func() error { return w.notifier.NotifyAction(cid, dTitle, pi) }) {
							setPending(appKey)
						} else {
							w.mu.Lock()
							prev.pendingApprovalRetry = true
							w.mu.Unlock()
						}
						if hasLive {
							w.dispatchLiveUpdate(details)
						}
					}
						}
				} else if hasActiveProceed(details) {
					clearPendingFailure()
					nextPendingFailureNotifiedSig = ""
					appKey := approvalKeyForDetails(details)
					if appKey != "" && appKey != job.prevPendingApprovalKey {
							if nextBaselineWaiting && !job.summaryProgressed {
								setPending(appKey)
								nextBaselineWaiting = false
							} else {
						cid, dTitle, totalSteps := id, details.Title, details.TotalSteps
						w.emitVoiceTaskReport(cid, "proceed", dTitle, title, "", totalSteps, appKey)
						if !hasAlert {
							setPending(appKey)
						} else if now.After(job.cooldownUntil) && w.dispatchApprovalAlert(prev, appKey, func() error { return w.notifier.NotifyProceed(cid, dTitle, totalSteps) }) {
							setPending(appKey)
						} else {
							w.mu.Lock()
							prev.pendingApprovalRetry = true
							w.mu.Unlock()
						}
						if hasLive {
							w.dispatchLiveUpdate(details)
						}
					}
						}
				} else {
					clearApprovalRetry()
						if job.isWaitingForUser && !job.sideQuestionAdvanced {
							// Summary reported WAITING_FOR_USER/BUSY without any actionable interaction in details;
							// suppress repeated polling until steps or lastModifiedTime advances.
							nextBaselineWaiting = true
						}
					if job.sideQuestionAdvanced && !isChild && !isCanceledRunStatus(status) && !isCanceledRunStatus(details.Status) {
						if hasActiveError(details) && details.TotalSteps > 0 {
							failSig := failureProgressSignature(steps, details)
							if !details.ErrorDismissed && nextPendingFailureNotifiedSig != failSig {
								if hold, _, holdReason := evalRecoverableFailureHold(details, false); hold {
									slog.Debug(fmt.Sprintf("[Watcher] ⏳ 抑制 /btw 会话 %s 可恢复错误失败推送: %s", shortID(id), holdReason))
									runningCount++
								} else {
									_ = dispatchTerminalFailure(details, false, failSig)
								}
							} else {
								_ = dispatchTerminalFailure(details, false, failSig)
							}
						} else if (details.Status == "CASCADE_RUN_STATUS_COMPLETED" || details.Status == "CASCADE_RUN_STATUS_IDLE") && details.TotalSteps > 0 {
							inProgress, _ := evalCompletionHold(details)
							if inProgress {
								nextWaitingBg = true
								runningCount++
								if hasLive && !w.isCompactRunning(id, details, job.runStartSteps, now) {
									w.dispatchLiveUpdate(details)
								}
							} else {
								outcome := w.resolveCompactTerminalOutcome(id, details, job.runStartSteps, false, now)
								if outcome.isCompact {
									compactTurnHandled = true
								}
								if outcome.suppressAlert {
									if hasLive && w.notifier.HasActiveLiveActivityForCascade(id) {
										cid, dTitle, totalSteps := id, details.Title, details.TotalSteps
										_ = w.dispatchAlert(func() { w.notifier.EmitLiveEnd(context.Background(), cid, dTitle, "COMPLETED", totalSteps) })
									}
								} else if outcome.failed {
									cid, dTitle, totalSteps := id, details.Title, details.TotalSteps
									w.emitVoiceTaskReport(cid, "failed", dTitle, title, proxy.ExtractVoiceCompletionSummary(details), totalSteps, fmt.Sprintf("failed:%d", totalSteps))
									if hasAlert {
										_ = w.dispatchAlert(func() { _ = w.notifier.NotifyFailed(cid, dTitle, totalSteps) })
									}
									if hasLiveEnd && (!outcome.isCompact || w.notifier.HasActiveLiveActivityForCascade(id)) {
										_ = w.dispatchAlert(func() { w.notifier.EmitLiveEnd(context.Background(), cid, dTitle, "FAILED", totalSteps) })
									}
								} else {
									cid, dTitle, totalSteps := id, details.Title, details.TotalSteps
									w.emitVoiceTaskReport(cid, "completed", dTitle, title, proxy.ExtractVoiceCompletionSummary(details), totalSteps, fmt.Sprintf("completed:%d", totalSteps))
									replyPreview := ""
									if hasAlert && w.notifier.RichCompletionEnabled() {
										replyPreview = extractLastAgentPreview(details)
									}
									if hasAlert {
										_ = w.dispatchAlert(func() { _ = w.notifier.notifyCompletedWithPreview(cid, dTitle, totalSteps, replyPreview, true) })
									}
									if hasLiveEnd {
										_ = w.dispatchAlert(func() { w.notifier.EmitLiveEnd(context.Background(), cid, dTitle, "COMPLETED", totalSteps) })
									}
								}
							}
						}
					}
				}
			}
		} else if job.hasSubagent {
			// Parent/coordinator is IDLE while a Swarm worker or subagent woke up and is actively running.
			nextWaitingBg = true
			nextWaitingBgSince = now
			if job.swarmState != nil && job.swarmState.HasSwarm && job.swarmState.LiveWorkerCount > 0 {
				nextWasWaitingSwarm = true
				nextSwarmIdleSince = time.Time{}
				nextSwarmLastModNano = swarmStateModNano(job.swarmState)
			}
			runningCount++
			if fetchErr == nil && details != nil {
				curPendingKey := approvalKeyForDetails(details)
				seededSilentBaseline := false
				unchangedPendingApproval := false
				if curPendingKey != "" && curPendingKey != job.prevPendingApprovalKey {
					if nextBaselineWaiting && !job.summaryProgressed {
						setPending(curPendingKey)
						nextBaselineWaiting = false
						seededSilentBaseline = true
					} else if hasActiveInteraction(details) {
						cid, dTitle, pi := id, details.Title, details.PendingInteraction
						w.emitVoiceTaskReport(cid, "action", dTitle, title, proxy.ExtractVoiceActionSummary(pi), details.TotalSteps, curPendingKey)
						if !hasAlert {
							setPending(curPendingKey)
						} else if now.After(job.cooldownUntil) && w.dispatchApprovalAlert(prev, curPendingKey, func() error { return w.notifier.NotifyAction(cid, dTitle, pi) }) {
							setPending(curPendingKey)
						} else {
							w.mu.Lock()
							prev.pendingApprovalRetry = true
							w.mu.Unlock()
						}
					} else if hasActiveProceed(details) {
						cid, dTitle, st := id, details.Title, details.TotalSteps
						w.emitVoiceTaskReport(cid, "proceed", dTitle, title, "", st, curPendingKey)
						if !hasAlert {
							setPending(curPendingKey)
						} else if now.After(job.cooldownUntil) && w.dispatchApprovalAlert(prev, curPendingKey, func() error { return w.notifier.NotifyProceed(cid, dTitle, st) }) {
							setPending(curPendingKey)
						} else {
							w.mu.Lock()
							prev.pendingApprovalRetry = true
							w.mu.Unlock()
						}
					} else {
						setPending(curPendingKey)
					}
				} else if curPendingKey != "" && !job.retryPendingApproval {
					unchangedPendingApproval = true
				}
				if hasLive {
					liveTarget := details
					if !details.HasRunningSubagents {
						liveSnap := *details
						liveSnap.HasRunningSubagents = true
						liveTarget = &liveSnap
					}
					if seededSilentBaseline || unchangedPendingApproval {
						w.dispatchExistingLiveUpdate(liveTarget)
					} else {
						w.dispatchLiveUpdate(liveTarget)
					}
				}
			}
		}
			if job.isSideQuestion && status != "CASCADE_RUN_STATUS_RUNNING" && !nextWaitingBg && nextPendingFailureSince.IsZero() && nextPendingKey == "" && fetchErr == nil {
				w.mu.RLock()
				retryPending := prev.pendingApprovalRetry
				w.mu.RUnlock()
				hasActiveApproval := details != nil && (hasActiveInteraction(details) || hasActiveProceed(details))
				if !retryPending && !hasActiveApproval {
					w.proxy.ClearActiveSideQuestion(id)
				}
			}
			if !nextWaitingBg && nextPendingFailureSince.IsZero() && nextPendingKey == "" {
				if aud := w.notifier.CacheMissAuditor(); aud != nil && aud.HasOngoingEpisode(id) {
					cid := id
					finalStatus := status
					finalSteps := steps
					if fetchErr == nil && details != nil {
						if details.Status != "" {
							finalStatus = details.Status
						}
						if details.TotalSteps > finalSteps {
							finalSteps = details.TotalSteps
						}
					}
					ts := now
					_ = w.dispatchAlert(func() {
						w.notifier.FinalizeCacheMissSession(cid, finalStatus, finalSteps, ts)
					})
				}
			}
		}

		w.mu.Lock()
		prevWaitingBg := prev.waitingForBackground
		prevPendingFailure := !prev.pendingFailureSince.IsZero()
		nextPendingFailure := !nextPendingFailureSince.IsZero()
		if !job.existed || prev.lastStatus != status || prev.lastSteps != steps || status == "CASCADE_RUN_STATUS_RUNNING" || nextWaitingBg || prevWaitingBg != nextWaitingBg || nextPendingFailure || prevPendingFailure != nextPendingFailure {
			prev.lastUpdated = now
		}
		prev.waitingForBackground = nextWaitingBg
		if nextWaitingBg {
			prev.waitingBgSince = nextWaitingBgSince
		} else {
			prev.waitingBgSince = time.Time{}
		}
		prev.wasWaitingSwarm = nextWasWaitingSwarm
		prev.swarmIdleSince = nextSwarmIdleSince
		prev.swarmLastModNano = nextSwarmLastModNano
		prev.pendingFailureSince = nextPendingFailureSince
		prev.pendingFailureLastAt = nextPendingFailureLastAt
		prev.pendingFailureSig = nextPendingFailureSig
		prev.pendingFailureNotifiedSig = nextPendingFailureNotifiedSig
		if nextPendingKey != "" && prev.failedApprovalKey == nextPendingKey {
			nextPendingKey = ""
			nextPendingSince = time.Time{}
			prev.failedApprovalKey = ""
		} else if nextPendingKey != prev.failedApprovalKey {
			prev.failedApprovalKey = ""
		}
		if status == "CASCADE_RUN_STATUS_RUNNING" && nextPendingKey == "" && prev.failedApprovalKey == "" {
			prev.pendingApprovalRetry = false
		}
		prev.pendingApprovalKey = nextPendingKey
		prev.pendingApprovalSince = nextPendingSince
		prev.baselineWaiting = nextBaselineWaiting
		prev.baselineRunning = nextBaselineRunning
		prev.baselineStaleRunning = nextBaselineStaleRunning
		prev.baselineStaleProbed = nextBaselineStaleProbed
		prev.fetchRetryCount = nextRetries
		prev.lastCacheGuardCheckAt = nextCacheGuardCheckAt
		prev.lastProgressAt = nextProgressAt
		prev.lastProgressSig = nextProgressSig
		if nextStallAlertedSig != "" && prev.failedStallAlertSig == nextStallAlertedSig {
			nextStallAlertedSig = ""
			prev.failedStallAlertSig = ""
		} else if nextStallAlertedSig != prev.failedStallAlertSig {
			prev.failedStallAlertSig = ""
		}
		prev.lastStallAlertedSig = nextStallAlertedSig
		if (status == "CASCADE_RUN_STATUS_RUNNING" && !nextBaselineStaleRunning) || nextWaitingBg || nextPendingFailure {
			prev.idleSince = time.Time{}
			prev.runStartSteps = job.runStartSteps
			if !compactTurnHandled && !w.isCompactRunning(id, details, job.runStartSteps, now) {
				w.proxy.ObserveAutoCompactUserProgress(id, steps)
			}
		} else {
			prev.runStartSteps = 0
			if prev.idleSince.IsZero() || prev.lastStatus == "CASCADE_RUN_STATUS_RUNNING" || prevWaitingBg != nextWaitingBg || prevPendingFailure != nextPendingFailure || prev.lastSteps != steps {
				prev.idleSince = now
			}
			inFlightNow, _, _ := w.proxy.AutoCompactInFlightInfo(id, now)
			if prev.lastSteps != steps && !compactTurnHandled && !inFlightNow {
				w.proxy.ObserveAutoCompactUserProgress(id, steps)
			}
		}
		prev.lastStatus = status
		prev.lastSteps = steps
		if job.summaryModNano > 0 {
			prev.lastSummaryModNano = job.summaryModNano
		}
		if title != "" && title != MsgUntitledSession {
			prev.title = title
		}
		w.mu.Unlock()
	}

	if runningCount > 0 || activitySeen {
		w.mu.Lock()
		if now.After(w.lastActivityAt) {
			w.lastActivityAt = now
		}
		w.mu.Unlock()
	}
	w.notifyActivity(runningCount > 0)

	if w.notifier != nil && w.notifier.HasDeferredApprovals() {
		_ = w.dispatchAlert(func() {
			w.notifier.CheckDeferredApprovals()
		})
		if runningCount == 0 {
			runningCount = 1
		}
	}

	w.evaluateAutoCompact(now, summaries, runningSubagents, swarmStates, archivedIDs, sideQuestionIDs)

	return runningCount
}

func extractStepCount(v interface{}) int {
	if v == nil {
		return 0
	}
	switch n := v.(type) {
	case int:
		return n
	case float64:
		return int(n)
	case int64:
		return int(n)
	default:
		return 0
	}
}

func extractSummaryBool(s map[string]interface{}, key string) bool {
	if s == nil {
		return false
	}
	b, _ := s[key].(bool)
	return b
}

func extractSummaryWaitingForUser(s map[string]interface{}, status string) bool {
	if status == "CASCADE_RUN_STATUS_WAITING_FOR_USER" {
		return true
	}
	if s == nil {
		return false
	}
	if waitingSteps, ok := s["waitingSteps"].([]interface{}); ok && len(waitingSteps) > 0 {
		return true
	}
	return false
}

func isSummaryModifiedAfter(s map[string]interface{}, ref time.Time) bool {
	if s == nil || ref.IsZero() {
		return false
	}
	t := extractSummaryModifiedAt(s)
	return !t.IsZero() && t.After(ref)
		}

func summaryModTimeNano(s map[string]interface{}) int64 {
	t := extractSummaryModifiedAt(s)
	if t.IsZero() {
		return 0
		}
	return t.UnixNano()
		}

func isSummaryOlderThan(s map[string]interface{}, now time.Time, maxAge time.Duration) bool {
	if maxAge <= 0 || now.IsZero() {
		return false
	}
	t := extractSummaryModifiedAt(s)
	if t.IsZero() {
	return false
	}
	return now.Sub(t) > maxAge
}

func swarmStateModNano(sw *proxy.SwarmActivityState) int64 {
	if sw == nil || sw.LatestActivityTime.IsZero() {
		return 0
	}
	return sw.LatestActivityTime.UnixNano()
}

func extractTitle(s map[string]interface{}) string {
	if ann, ok := s["annotations"].(map[string]interface{}); ok {
		if t, ok := ann["title"].(string); ok && strings.TrimSpace(t) != "" {
			if clean := proxy.SanitizeTitle(t); clean != "" {
				return clean
			}
		}
	}
	if sm, ok := s["summary"].(string); ok && strings.TrimSpace(sm) != "" {
		if clean := proxy.SanitizeTitle(sm); clean != "" {
			return clean
		}
	}
	return ""
}

// cleanupKnownSessions enforces a soft cap on tracked sessions to prevent unbounded memory growth.
// Only evicts sessions that are non-running AND have been in a terminal state for over 24 hours.
// Crucially, pendingApprovalKey is NEVER wiped in place past pendingApprovalPollTTL (2h), because
// clearing it while DedupCache's 2h TTL expires would re-arm isWaitingForUser and cause an infinite
// 2-hour notification loop for abandoned historical sessions. Instead, abandoned waiting sessions
// become evictable only once both >2h past approval and >6h past lastSummaryModNano, at which point
// Pass 1's staleWaitingApprovalMaxAge guard ignores them without re-inserting or alerting.
func (w *Watcher) cleanupKnownSessions() {
	w.mu.Lock()
	defer w.mu.Unlock()

	const maxTrackedSessions = 300
	const staleAge = 24 * time.Hour
	now := w.now()

	if len(w.knownSessions) <= maxTrackedSessions {
		return
	}

	// Evict completed/non-running sessions that have been stale for over 24 hours.
	for id, s := range w.knownSessions {
		if s.lastStatus == "CASCADE_RUN_STATUS_RUNNING" || s.waitingForBackground || !s.pendingFailureSince.IsZero() {
			continue
		}
		if now.Sub(s.lastUpdated) <= staleAge {
			continue
		}
		hasStaleSummaryMod := s.lastSummaryModNano > 0 && now.Sub(time.Unix(0, s.lastSummaryModNano)) > staleWaitingApprovalMaxAge
		pendingEvictable := s.pendingApprovalKey == "" ||
			(!s.pendingApprovalSince.IsZero() && now.Sub(s.pendingApprovalSince) > pendingApprovalPollTTL && hasStaleSummaryMod)
		if !pendingEvictable {
			continue
		}
		if s.baselineWaiting && !hasStaleSummaryMod {
			continue
		}
			delete(w.knownSessions, id)
			if len(w.knownSessions) <= maxTrackedSessions {
				break
		}
	}
}

// TrackedSessionsCount returns the number of currently monitored sessions.
func (w *Watcher) TrackedSessionsCount() int {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return len(w.knownSessions)
}

func shortID(id string) string {
	id = strings.TrimSpace(id)
	if len(id) <= 12 {
		return id
	}
	return id[:8] + "..."
}

func isCanceledRunStatus(status string) bool {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "CASCADE_RUN_STATUS_CANCELED", "CASCADE_RUN_STATUS_CANCELLED", "CANCELED", "CANCELLED":
		return true
	default:
		return false
	}
}

func isChildSubagentDetails(details *proxy.TrajectoryDetails) bool {
	return details != nil && strings.TrimSpace(details.ParentConversation) != ""
}

func parseWatcherTimestamp(raw string) time.Time {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t
	}
	return time.Time{}
}

func extractSummaryReadTime(s map[string]interface{}) (time.Time, bool) {
	if s == nil {
		return time.Time{}, false
	}
	ann, ok := s["annotations"].(map[string]interface{})
	if !ok || ann == nil {
		return time.Time{}, false
	}
	if marked, ok := ann["markedAsUnread"].(bool); ok && marked {
		return time.Time{}, false
	}
	raw, _ := ann["lastUserViewTime"].(string)
	if t := parseWatcherTimestamp(raw); !t.IsZero() {
		return t, true
	}
	return time.Time{}, false
}

// latestTrajectoryStepTimestamp returns the newest non-zero timestamp across details.Steps
// (falling back to details.StartedAt when no step timestamps are present). Returns zero time
// when no timestamps are available.
func latestTrajectoryStepTimestamp(details *proxy.TrajectoryDetails) time.Time {
	if details == nil {
		return time.Time{}
	}
	var latest time.Time
	consider := func(raw string) {
		if t := parseWatcherTimestamp(raw); !t.IsZero() && t.After(latest) {
			latest = t
		}
	}
	for i := range details.Steps {
		meta := details.Steps[i].Metadata
		consider(meta.CompletedAt)
		consider(meta.StartedAt)
		consider(meta.CreatedAt)
	}
	if latest.IsZero() {
		consider(details.StartedAt)
	}
	return latest
}
