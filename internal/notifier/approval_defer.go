package notifier

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"antigravity-mobile/internal/proxy"
)

var (
	maxDeferredEscalationRetries = 3
	deferredEscalationRetryDelay = 15 * time.Second
)

type deferredApproval struct {
	dedupKey     string
	cascadeID    string
	approvalKey  string
	payload      PushPayload
	suppressedAt time.Time
	dueAt        time.Time
	reason       string
	retryCount   int
	timer        *time.Timer
}

type sendDispatchOptions struct {
	skipDesktopMute   bool
	skipSideChannels  bool
	forwardedFromNode bool
}

type approvalSuppressionDecision struct {
	suppressed  bool
	reason      string
	idle        time.Duration
	thresholdS  int
	fgSupported bool
	fgApp       string
}

func (n *Notifier) now() time.Time {
	if n != nil {
		n.mu.RLock()
		fn := n.nowFunc
		n.mu.RUnlock()
		if fn != nil {
			return fn()
		}
	}
	return time.Now()
}

// SetUpstreamCLIChecker registers a callback reporting whether the active upstream is
// Antigravity CLI (`agy`) rather than the desktop GUI app. CLI sessions have no desktop
// GUI window, so foreground-app filtering automatically falls back to system-level presence.
func (n *Notifier) SetUpstreamCLIChecker(fn func() bool) {
	if n == nil {
		return
	}
	n.mu.Lock()
	n.upstreamIsCLI = fn
	n.mu.Unlock()
}

// SetUpstreamAppIdentityResolver registers a callback describing the desktop app instance behind the
// current upstream (see proxy.DesktopAppIdentity). With it, "Antigravity is in front" means this
// gateway's own instance is in front, not just any app carrying Antigravity's bundle identifier, so a
// second instance running side by side (for example a ParaGravity profile) never mutes or defers this
// gateway's approvals. It is evaluated on every check, so a restarted upstream is picked up at once.
func (n *Notifier) SetUpstreamAppIdentityResolver(fn func() proxy.DesktopAppIdentity) {
	if n == nil {
		return
	}
	n.mu.Lock()
	n.upstreamAppID = fn
	n.mu.Unlock()
}

// foregroundIsOwnAntigravity narrows snap.ForegroundIsAntigravity to this gateway's own instance:
//  1. frontmost PID is an ancestor of the upstream language_server (tells apart several instances of
//     the same bundle, e.g. `open -n`);
//  2. otherwise, when PIDs are unknown, the frontmost bundle path equals the upstream's bundle
//     (tells apart ParaGravity runtime copies from /Applications/Antigravity.app);
//  3. otherwise the existing bundle-identifier / MGY_DESKTOP_APP_PATH match decides, so single-instance
//     behavior and platforms without these details are unchanged.
//
// When the evidence says the frontmost window belongs to another instance, approvals are delivered
// instead of deferred.
func (n *Notifier) foregroundIsOwnAntigravity(snap DesktopPresenceSnapshot) bool {
	if n == nil || !snap.ForegroundSupported || !snap.ForegroundIsAntigravity {
		return false
	}
	// Short-circuit before resolving upstream process details when the OS snapshot carries neither a
	// foreground PID nor a bundle path (e.g. Windows), avoiding unnecessary subprocess lookups.
	if snap.ForegroundPID <= 0 && strings.TrimSpace(snap.ForegroundBundlePath) == "" {
		return true
	}
	n.mu.RLock()
	resolve := n.upstreamAppID
	n.mu.RUnlock()
	if resolve == nil {
		return true
	}
	id := resolve()
	if snap.ForegroundPID > 0 && len(id.AncestorPIDs) > 0 {
		for _, pid := range id.AncestorPIDs {
			if pid == snap.ForegroundPID {
				return true
			}
		}
		return false
	}
	if strings.TrimSpace(snap.ForegroundBundlePath) != "" && strings.TrimSpace(id.BundlePath) != "" {
		return sameAppBundlePath(snap.ForegroundBundlePath, id.BundlePath)
	}
	return true
}

// evaluateOwnPresence is DesktopPresenceDetector.EvaluatePresence with fgIsAntigravity narrowed to
// this gateway's own instance (see foregroundIsOwnAntigravity), from a single snapshot.
func (n *Notifier) evaluateOwnPresence(detector *DesktopPresenceDetector, idleThreshold time.Duration) (
	active bool,
	idle time.Duration,
	supported bool,
	fgSupported bool,
	fgIsOwnAntigravity bool,
	screenLocked bool,
	fgApp string,
) {
	snap := detector.Snapshot()
	active, idle, supported, fgSupported, fgIsOwnAntigravity, screenLocked, fgApp = evaluatePresenceSnapshot(snap, idleThreshold)
	if active && fgIsOwnAntigravity {
		fgIsOwnAntigravity = n.foregroundIsOwnAntigravity(snap)
	}
	return active, idle, supported, fgSupported, fgIsOwnAntigravity, screenLocked, fgApp
}

func (n *Notifier) isUpstreamCLI() bool {
	if n == nil {
		return false
	}
	n.mu.RLock()
	fn := n.upstreamIsCLI
	n.mu.RUnlock()
	if fn == nil {
		return false
	}
	return fn()
}

// SetApprovalPendingVerifier registers a real-time verifier invoked immediately before
// firing a delayed fallback approval push so already-resolved approvals are never sent.
func (n *Notifier) SetApprovalPendingVerifier(fn func(cascadeID, approvalKey string) (bool, *proxy.TrajectoryDetails)) {
	if n == nil {
		return
	}
	n.mu.Lock()
	n.approvalVerifier = fn
	n.mu.Unlock()
}

func (n *Notifier) verifyApprovalStillPending(cascadeID, approvalKey string) (bool, *proxy.TrajectoryDetails) {
	if n == nil {
		return false, nil
	}
	n.mu.RLock()
	fn := n.approvalVerifier
	n.mu.RUnlock()
	if fn == nil {
		// No verifier configured (e.g. standalone unit tests without proxy) -> assume pending unless cancelled.
		return true, nil
	}
	return fn(cascadeID, approvalKey)
}

func (n *Notifier) evaluateApprovalDesktopSuppression(forwardedFromNode bool) approvalSuppressionDecision {
	return n.evaluateApprovalDesktopSuppressionForCascade(forwardedFromNode, "")
}

func (n *Notifier) evaluateApprovalDesktopSuppressionForCascade(forwardedFromNode bool, cascadeID string) approvalSuppressionDecision {
	if n == nil {
		return approvalSuppressionDecision{}
	}
	// Remote node approvals relayed through a Hub, or approvals in a conversation with an active
	// public guest share, must NEVER be muted or delayed on the host's mobile App.
	if forwardedFromNode || n.hasActiveGuestShare(cascadeID) {
		return approvalSuppressionDecision{}
	}
	prefs := n.AlertPreferences()
	if !prefs.DesktopActiveMute || !prefs.DesktopActiveMuteApprovals {
		return approvalSuppressionDecision{}
	}
	n.mu.RLock()
	detector := n.desktopPresence
	n.mu.RUnlock()
	if detector == nil {
		return approvalSuppressionDecision{}
	}
	thresholdSec := clampDesktopIdleSeconds(prefs.DesktopIdleSeconds)
	active, idle, supported, fgSupported, fgIsAntigravity, _, fgApp := n.evaluateOwnPresence(detector, time.Duration(thresholdSec)*time.Second)
	if !supported || !active {
		return approvalSuppressionDecision{
			suppressed:  false,
			idle:        idle,
			thresholdS:  thresholdSec,
			fgSupported: fgSupported,
			fgApp:       fgApp,
		}
	}
	// On desktop hosts supporting foreground detection with a GUI Antigravity upstream,
	// only defer/mute approvals while Antigravity itself is the frontmost application.
	// When the user switches to Chrome/WeChat/etc., approvals deliver immediately.
	if fgSupported && !n.isUpstreamCLI() {
		if !fgIsAntigravity {
			return approvalSuppressionDecision{
				suppressed:  false,
				idle:        idle,
				thresholdS:  thresholdSec,
				fgSupported: true,
				fgApp:       fgApp,
			}
		}
		return approvalSuppressionDecision{
			suppressed:  true,
			reason:      "agy_foreground",
			idle:        idle,
			thresholdS:  thresholdSec,
			fgSupported: true,
			fgApp:       fgApp,
		}
	}
	// CLI upstream or platforms without foreground app detection fall back to system-level activity.
	return approvalSuppressionDecision{
		suppressed:  true,
		reason:      "desktop_active",
		idle:        idle,
		thresholdS:  thresholdSec,
		fgSupported: fgSupported,
		fgApp:       fgApp,
	}
}

func (n *Notifier) isApprovalDeferred(dedupKey string) bool {
	if n == nil || dedupKey == "" {
		return false
	}
	n.deferredMu.Lock()
	_, ok := n.deferredApprovals[dedupKey]
	n.deferredMu.Unlock()
	return ok
}

func (n *Notifier) isApprovalDeferredOrInFlight(dedupKey string) bool {
	if n == nil || dedupKey == "" {
		return false
	}
	n.deferredMu.Lock()
	_, deferred := n.deferredApprovals[dedupKey]
	_, inflight := n.inFlightApprovals[dedupKey]
	n.deferredMu.Unlock()
	return deferred || inflight
}

func (n *Notifier) claimApprovalDispatch(dedupKey, cascadeID, approvalKey string) (func(), bool) {
	if n == nil || dedupKey == "" {
		return func() {}, true
	}
	n.deferredMu.Lock()
	if n.deferredClosed {
		n.deferredMu.Unlock()
		return nil, false
	}
	if n.dedup.IsNotified(dedupKey, 2*time.Hour) {
		n.deferredMu.Unlock()
		return nil, false
	}
	if _, ok := n.deferredApprovals[dedupKey]; ok {
		n.deferredMu.Unlock()
		return nil, false
	}
	if _, ok := n.inFlightApprovals[dedupKey]; ok {
		n.deferredMu.Unlock()
		return nil, false
	}
	if n.inFlightApprovals == nil {
		n.inFlightApprovals = make(map[string]struct{})
	}
	if n.inFlightDeferredMeta == nil {
		n.inFlightDeferredMeta = make(map[string]*deferredApproval)
	}
	n.inFlightApprovals[dedupKey] = struct{}{}
	n.inFlightDeferredMeta[dedupKey] = &deferredApproval{
		dedupKey:    dedupKey,
		cascadeID:   cascadeID,
		approvalKey: approvalKey,
	}
	delete(n.cancelledInFlight, dedupKey)
	n.deferredMu.Unlock()

	return func() {
		n.deferredMu.Lock()
		delete(n.inFlightApprovals, dedupKey)
		delete(n.inFlightDeferredMeta, dedupKey)
		delete(n.cancelledInFlight, dedupKey)
		n.deferredMu.Unlock()
	}, true
}

// HasDeferredApprovals reports whether any approval notifications are currently awaiting delayed fallback delivery.
func (n *Notifier) HasDeferredApprovals() bool {
	if n == nil {
		return false
	}
	n.deferredMu.Lock()
	has := len(n.deferredApprovals) > 0
	n.deferredMu.Unlock()
	return has
}

func (n *Notifier) markApprovalEscalated(cascadeID string) {
	if n == nil || cascadeID == "" {
		return
	}
	now := n.now()
	n.deferredMu.Lock()
	if n.escalatedApprovals == nil {
		n.escalatedApprovals = make(map[string]time.Time)
	}
	n.escalatedApprovals[cascadeID] = now
	n.deferredMu.Unlock()
}

func (n *Notifier) isApprovalEscalated(cascadeID string) bool {
	if n == nil || cascadeID == "" {
		return false
	}
	n.deferredMu.Lock()
	ts, ok := n.escalatedApprovals[cascadeID]
	n.deferredMu.Unlock()
	if !ok {
		return false
	}
	return n.now().Sub(ts) <= 2*time.Hour
}

func (n *Notifier) clearEscalatedApproval(cascadeID string) {
	if n == nil || cascadeID == "" {
		return
	}
	n.deferredMu.Lock()
	delete(n.escalatedApprovals, cascadeID)
	n.deferredMu.Unlock()
}

// dispatchApprovalPush handles NotifyAction and NotifyProceed with desktop foreground awareness
// and delayed fallback push escalation.
func (n *Notifier) dispatchApprovalPush(dedupKey, cascadeID, approvalKey string, payload PushPayload) error {
	releaseClaim, claimed := n.claimApprovalDispatch(dedupKey, cascadeID, approvalKey)
	if !claimed {
		return nil
	}
	claimReleased := false
	defer func() {
		if !claimReleased {
			releaseClaim()
		}
	}()

	decision := n.evaluateApprovalDesktopSuppressionForCascade(false, cascadeID)
	if !decision.suppressed {
		n.deferredMu.Lock()
		_, cancelled := n.cancelledInFlight[dedupKey]
		if n.deferredClosed || cancelled {
			n.deferredMu.Unlock()
			return nil
		}
		ok := n.dedup.TryNotify(dedupKey, 2*time.Hour)
		n.deferredMu.Unlock()
		if !ok {
			return nil
		}
		if err := n.sendToAllWithOptions(context.Background(), payload, sendDispatchOptions{skipDesktopMute: true}); err != nil {
			n.dedup.Remove(dedupKey)
			return err
		}
		return nil
	}

	prefs := n.AlertPreferences()
	delaySec := clampDesktopApprovalDelaySeconds(prefs.DesktopApprovalDelaySeconds)

	// delaySec == 0 -> permanent mute while desktop active (no delayed fallback push).
	if delaySec == 0 {
		n.deferredMu.Lock()
		_, cancelled := n.cancelledInFlight[dedupKey]
		if n.deferredClosed || cancelled {
			n.deferredMu.Unlock()
			return nil
		}
		ok := n.dedup.TryNotify(dedupKey, 2*time.Hour)
		n.deferredMu.Unlock()
		if !ok {
			return nil
		}
		slog.Info(
			"[Notifier] 🔇 Desktop active; permanently muted approval push (delay=0)",
			"reason", decision.reason,
			"category", payload.Category,
			"cascade_id", shortID(cascadeID),
			"approval_key", approvalKey,
			"idle_s", int(decision.idle.Seconds()),
			"threshold_s", decision.thresholdS,
		)
		// Still forward side channels (webAlertSink + hubRelaySender) without local mobile push.
		n.dispatchSideChannelsOnly(context.Background(), payload)
		return nil
	}

	// delaySec > 0 -> defer mobile push for delaySec and schedule fallback escalation.
	now := n.now()
	delay := time.Duration(delaySec) * time.Second
	entry := &deferredApproval{
		dedupKey:     dedupKey,
		cascadeID:    cascadeID,
		approvalKey:  approvalKey,
		payload:      payload,
		suppressedAt: now,
		dueAt:        now.Add(delay),
		reason:       decision.reason,
	}

	n.deferredMu.Lock()
	_, cancelled := n.cancelledInFlight[dedupKey]
	if n.deferredClosed || cancelled || n.dedup.IsNotified(dedupKey, 2*time.Hour) {
		n.deferredMu.Unlock()
		return nil
	}
	if n.deferredApprovals == nil {
		n.deferredApprovals = make(map[string]*deferredApproval)
	}
	if _, exists := n.deferredApprovals[dedupKey]; exists {
		n.deferredMu.Unlock()
		return nil
	}
	entry.timer = time.AfterFunc(delay, func() {
		n.fireDeferredApproval(dedupKey, "timeout")
	})
	delete(n.inFlightApprovals, dedupKey)
	delete(n.inFlightDeferredMeta, dedupKey)
	delete(n.cancelledInFlight, dedupKey)
	claimReleased = true
	n.deferredApprovals[dedupKey] = entry
	n.deferredMu.Unlock()

	slog.Info(
		"[Notifier] ⏳ Desktop active; deferred approval push",
		"reason", decision.reason,
		"delay_s", delaySec,
		"category", payload.Category,
		"cascade_id", shortID(cascadeID),
		"approval_key", approvalKey,
		"idle_s", int(decision.idle.Seconds()),
		"fg_app", decision.fgApp,
	)

	// Forward non-mobile side channels (Web browser alert sink & Hub relay) immediately once.
	n.dispatchSideChannelsOnly(context.Background(), payload)
	return nil
}

func (n *Notifier) fireDeferredApproval(dedupKey, trigger string) {
	if n == nil || dedupKey == "" {
		return
	}

	n.deferredMu.Lock()
	entry, ok := n.deferredApprovals[dedupKey]
	if !ok {
		n.deferredMu.Unlock()
		return
	}
	delete(n.deferredApprovals, dedupKey)
	if entry.timer != nil {
		entry.timer.Stop()
	}
	if n.inFlightApprovals == nil {
		n.inFlightApprovals = make(map[string]struct{})
	}
	if n.inFlightDeferredMeta == nil {
		n.inFlightDeferredMeta = make(map[string]*deferredApproval)
	}
	n.inFlightApprovals[dedupKey] = struct{}{}
	n.inFlightDeferredMeta[dedupKey] = entry
	delete(n.cancelledInFlight, dedupKey)
	n.deferredMu.Unlock()

	defer func() {
		n.deferredMu.Lock()
		delete(n.inFlightApprovals, dedupKey)
		delete(n.inFlightDeferredMeta, dedupKey)
		delete(n.cancelledInFlight, dedupKey)
		n.deferredMu.Unlock()
	}()

	if !n.IsEnabled() || !n.AlertPreferences().TaskApproval || proxy.IsCascadeMuted(entry.cascadeID) {
		return
	}

	// Real-time verification before sending fallback push: never push an approval that was just resolved on desktop.
	stillPending, details := n.verifyApprovalStillPending(entry.cascadeID, entry.approvalKey)
	if !stillPending {
		slog.Debug(
			"[Notifier] Deferred approval already resolved before fallback push",
			"trigger", trigger,
			"cascade_id", shortID(entry.cascadeID),
			"approval_key", entry.approvalKey,
		)
		return
	}

	// Atomically check whether a concurrent dismissal/shutdown cancelled this escalation
	// while verifyApprovalStillPending was in flight, and claim dedup before dispatching.
	n.deferredMu.Lock()
	_, cancelled := n.cancelledInFlight[dedupKey]
	if cancelled {
		n.deferredMu.Unlock()
		return
	}
	claimed := n.dedup.TryNotify(dedupKey, 2*time.Hour)
	n.deferredMu.Unlock()
	if !claimed {
		return
	}

	slog.Info(
		"[Notifier] 🔔 Escalating deferred approval push to mobile",
		"trigger", trigger,
		"waited_s", int(n.now().Sub(entry.suppressedAt).Seconds()),
		"category", entry.payload.Category,
		"cascade_id", shortID(entry.cascadeID),
		"approval_key", entry.approvalKey,
	)

	if err := n.sendToAllWithOptions(context.Background(), entry.payload, sendDispatchOptions{
		skipDesktopMute:  true,
		skipSideChannels: true,
	}); err != nil {
		n.dedup.Remove(dedupKey)
		slog.Warn("[Notifier] Escalated deferred approval push failed", "cascade_id", shortID(entry.cascadeID), "retry", entry.retryCount, "err", err)
		if entry.retryCount < maxDeferredEscalationRetries {
			delay := deferredEscalationRetryDelay
			if delay <= 0 {
				delay = 15 * time.Second
			}
			n.deferredMu.Lock()
			_, cancelledNow := n.cancelledInFlight[dedupKey]
			if !n.deferredClosed && !cancelledNow {
				if n.deferredApprovals == nil {
					n.deferredApprovals = make(map[string]*deferredApproval)
				}
				if _, exists := n.deferredApprovals[dedupKey]; !exists {
					retryEntry := &deferredApproval{
						dedupKey:     entry.dedupKey,
						cascadeID:    entry.cascadeID,
						approvalKey:  entry.approvalKey,
						payload:      entry.payload,
						suppressedAt: entry.suppressedAt,
						dueAt:        n.now().Add(delay),
						reason:       entry.reason,
						retryCount:   entry.retryCount + 1,
					}
					retryEntry.timer = time.AfterFunc(delay, func() {
						n.fireDeferredApproval(dedupKey, "retry")
					})
					n.deferredApprovals[dedupKey] = retryEntry
				}
			}
			n.deferredMu.Unlock()
		}
		return
	}

	n.markApprovalEscalated(entry.cascadeID)

	if details != nil && n.HasLiveActivityTargets() {
		n.EmitLiveUpdate(details)
	}
}

// CheckDeferredApprovals evaluates all currently deferred approval pushes and immediately
// escalates them if the user switched away from Antigravity, locked the screen, became idle,
// turned off approval muting, or if their delay deadline elapsed.
func (n *Notifier) CheckDeferredApprovals() {
	if n == nil {
		return
	}
	n.deferredMu.Lock()
	if len(n.deferredApprovals) == 0 {
		n.deferredMu.Unlock()
		return
	}
	type candidate struct {
		dedupKey   string
		dueAt      time.Time
		retryCount int
	}
	items := make([]candidate, 0, len(n.deferredApprovals))
	for k, e := range n.deferredApprovals {
		items = append(items, candidate{dedupKey: k, dueAt: e.dueAt, retryCount: e.retryCount})
	}
	n.deferredMu.Unlock()

	prefs := n.AlertPreferences()
	if !prefs.TaskApproval {
		n.deferredMu.Lock()
		for k, e := range n.deferredApprovals {
			if e.timer != nil {
				e.timer.Stop()
			}
			delete(n.deferredApprovals, k)
		}
		n.deferredMu.Unlock()
		return
	}
	now := n.now()

	// Determine whether desktop suppression still holds right now.
	wakeTrigger := ""
	if !prefs.DesktopActiveMute || !prefs.DesktopActiveMuteApprovals {
		wakeTrigger = "prefs_disabled"
	} else {
		n.mu.RLock()
		detector := n.desktopPresence
		n.mu.RUnlock()
		if detector == nil {
			wakeTrigger = "detector_unavailable"
		} else {
			thresholdSec := clampDesktopIdleSeconds(prefs.DesktopIdleSeconds)
			active, _, supported, fgSupported, fgIsAntigravity, screenLocked, _ := n.evaluateOwnPresence(detector, time.Duration(thresholdSec)*time.Second)
			switch {
			case !supported:
				wakeTrigger = "presence_unsupported"
			case screenLocked:
				wakeTrigger = "desktop_locked"
			case !active:
				wakeTrigger = "desktop_away"
			case fgSupported && !n.isUpstreamCLI() && !fgIsAntigravity:
				wakeTrigger = "agy_background"
			}
		}
	}

	for _, item := range items {
		trigger := wakeTrigger
		if item.retryCount > 0 {
			// Entries already in escalation-retry backoff must wait for their retry deadline
			// rather than tight-looping on every watcher tick while desktop remains away.
			trigger = ""
			if !item.dueAt.IsZero() && !now.Before(item.dueAt) {
				trigger = "retry"
			}
		} else if trigger == "" && !item.dueAt.IsZero() && !now.Before(item.dueAt) {
			trigger = "timeout"
		}
		if trigger != "" {
			n.fireDeferredApproval(item.dedupKey, trigger)
		}
	}
}

// approvalDismissKeyMatches reports whether dismissKey cancels a deferred approval keyed by entryKey.
// Supports exact matches, legacy coarse "pi:<step>:<type>" keys matching resource-scoped
// "pi:<step>:<type>:<hash>" entries, and "proceed" prefix matches, while ensuring a
// resource-scoped dismiss key never cancels a different resource on the same step.
func approvalDismissKeyMatches(entryKey, dismissKey string) bool {
	if entryKey == dismissKey {
		return true
	}
	if strings.HasPrefix(dismissKey, "proceed") && strings.HasPrefix(entryKey, "proceed:") {
		return true
	}
	if strings.HasPrefix(dismissKey, "pi:") && strings.Count(dismissKey, ":") == 2 && strings.HasPrefix(entryKey, dismissKey+":") {
		return true
	}
	return false
}

// cancelDeferredApprovalsForCascade cancels pending deferred approvals for cascadeID matching dismissKey.
// Returns (cancelledCount, wasSpecificUnpushedOnly). When wasSpecificUnpushedOnly is true, the specific
// approval was never delivered to mobile, so callers can safely skip sending a redundant silent dismiss push.
func (n *Notifier) cancelDeferredApprovalsForCascade(cascadeID, dismissKey string) (int, bool) {
	if n == nil || cascadeID == "" {
		return 0, false
	}
	key := strings.TrimSpace(dismissKey)
	broad := key == "" || key == "latest" || key == "archived"

	n.deferredMu.Lock()
	cancelled := 0
	allUnpushed := true
	for dk, entry := range n.deferredApprovals {
		if entry.cascadeID != cascadeID {
			continue
		}
		match := broad ||
			approvalDismissKeyMatches(entry.approvalKey, key) ||
			entry.dedupKey == key
		if !match {
			continue
		}
		if entry.timer != nil {
			entry.timer.Stop()
		}
		delete(n.deferredApprovals, dk)
		cancelled++
		if n.dedup.IsNotified(dk, 2*time.Hour) {
			allUnpushed = false
		}
	}
	// Also abort any in-flight deferred escalation currently inside verifyApprovalStillPending
	// so it cannot push after NotifyDismissApproval already fired.
	for dk, entry := range n.inFlightDeferredMeta {
		if entry == nil || entry.cascadeID != cascadeID {
			continue
		}
		match := broad ||
			approvalDismissKeyMatches(entry.approvalKey, key) ||
			entry.dedupKey == key
		if !match {
			continue
		}
		if n.cancelledInFlight == nil {
			n.cancelledInFlight = make(map[string]struct{})
		}
		n.cancelledInFlight[dk] = struct{}{}
		cancelled++
		if n.dedup.IsNotified(dk, 2*time.Hour) {
			allUnpushed = false
		}
	}
	if broad || cancelled > 0 {
		delete(n.escalatedApprovals, cascadeID)
	}
	n.deferredMu.Unlock()

	if cancelled > 0 {
		slog.Debug(
			"[Notifier] Cancelled deferred approval push on resolution",
			"cascade_id", shortID(cascadeID),
			"dismiss_key", key,
			"cancelled", cancelled,
		)
	}
	return cancelled, !broad && cancelled > 0 && allUnpushed
}

// reopenDeferredApprovals re-enables deferred approval dispatch when a Watcher is restarted.
func (n *Notifier) reopenDeferredApprovals() {
	if n == nil {
		return
	}
	n.deferredMu.Lock()
	n.deferredClosed = false
	n.deferredMu.Unlock()
}

// CloseDeferredApprovals stops all active deferred approval timers cleanly (e.g. on gateway shutdown).
func (n *Notifier) CloseDeferredApprovals() {
	if n == nil {
		return
	}
	n.deferredMu.Lock()
	n.deferredClosed = true
	for dk, entry := range n.deferredApprovals {
		if entry.timer != nil {
			entry.timer.Stop()
		}
		delete(n.deferredApprovals, dk)
	}
	for dk := range n.inFlightDeferredMeta {
		if n.cancelledInFlight == nil {
			n.cancelledInFlight = make(map[string]struct{})
		}
		n.cancelledInFlight[dk] = struct{}{}
	}
	n.deferredMu.Unlock()
	if la := n.LiveActivity(); la != nil {
		la.StopRetainedTimers()
	}
}

// CleanupDeferredState prunes aged escalated-approval markers and expired deferred entries.
func (n *Notifier) CleanupDeferredState(maxAge time.Duration) {
	if n == nil {
		return
	}
	if maxAge <= 0 {
		maxAge = 4 * time.Hour
	}
	now := n.now()
	n.deferredMu.Lock()
	for cid, ts := range n.escalatedApprovals {
		if now.Sub(ts) > maxAge {
			delete(n.escalatedApprovals, cid)
		}
	}
	for dk, entry := range n.deferredApprovals {
		if now.Sub(entry.suppressedAt) > maxAge {
			if entry.timer != nil {
				entry.timer.Stop()
			}
			delete(n.deferredApprovals, dk)
		}
	}
	n.deferredMu.Unlock()
}
