package notifier

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"antigravity-mobile/internal/proxy"
)

const (
	defaultAutoCompactEvalInterval = 15 * time.Second
	autoCompactMeterCacheTTL       = 5 * time.Minute
	maxAutoCompactMeterRPCsPerPass = 8
)

type autoCompactMeterCacheEntry struct {
	steps             int
	lastModNano       int64
	meter             *proxy.ContextMeterItem
	latestTurnCompact bool
	fetchedAt         time.Time
}

func (w *Watcher) effectiveAutoCompactEvalInterval() time.Duration {
	if w != nil && w.autoCompactEvalInterval > 0 {
		return w.autoCompactEvalInterval
	}
	return defaultAutoCompactEvalInterval
}

// evaluateAutoCompact scans idle sessions after each watcher tick (throttled to every 15s)
// and dispatches either a push notification ("notify" mode) or an automatic /compact ("auto" mode)
// when all safety gates, watermarks, thresholds, settle delays, and cooldowns pass.
func (w *Watcher) evaluateAutoCompact(
	now time.Time,
	summaries map[string]map[string]interface{},
	runningSubagents map[string]bool,
	swarmStates map[string]*proxy.SwarmActivityState,
	archivedIDs map[string]bool,
	sideQuestionIDs map[string]bool,
) {
	if w == nil || w.proxy == nil || len(summaries) == 0 {
		return
	}
	cfg := proxy.EffectiveAutoCompactConfig(w.proxy.AIAssistPrefs())
	if cfg.Mode == proxy.AutoCompactModeOff {
		return
	}
	if cfg.Mode == proxy.AutoCompactModeNotify && (w.notifier == nil || !w.notifier.IsEnabled()) {
		return
	}

	w.mu.Lock()
	if !w.lastAutoCompactEvalAt.IsZero() && now.Sub(w.lastAutoCompactEvalAt) < w.effectiveAutoCompactEvalInterval() {
		w.mu.Unlock()
		return
	}
	w.lastAutoCompactEvalAt = now
	if len(w.autoCompactMeterCache) > 0 {
		for cid := range w.autoCompactMeterCache {
			if _, stillPresent := summaries[cid]; !stillPresent {
				delete(w.autoCompactMeterCache, cid)
			}
		}
	}
	w.mu.Unlock()

	meterRPCsThisPass := 0
	for id, s := range summaries {
		status, _ := s["status"].(string)
		if status != "CASCADE_RUN_STATUS_IDLE" && status != "CASCADE_RUN_STATUS_COMPLETED" {
			continue
		}
		if (archivedIDs != nil && archivedIDs[id]) || proxy.IsCascadeArchived(id, s) {
			continue
		}
		if sideQuestionIDs != nil && sideQuestionIDs[id] {
			continue
		}
		if w.proxy.IsRemoteControlSummary(id, s) || w.proxy.HasActiveGuestShare(id) || proxy.IsVoiceCallActive(id) {
			continue
		}
		if inFlight, _, _ := w.proxy.AutoCompactInFlightInfo(id, now); inFlight {
			continue
		}

		sw := swarmStates[id]
		if runningSubagents[id] || extractSummaryBool(s, "hasRunningSubagents") || (sw != nil && sw.IsActivelyWorking()) {
			continue
		}
		if extractSummaryWaitingForUser(s, status) {
			continue
		}
		if !proxy.MatchesAutoCompactScope(cfg, s) {
			continue
		}

		steps := extractStepCount(s["stepCount"])
		if steps < proxy.AutoCompactMinStepsSinceCheckpoint {
			continue
		}

		lastModAt := extractSummaryModifiedAt(s)
		if !cfg.EnabledAt.IsZero() && (lastModAt.IsZero() || !lastModAt.After(cfg.EnabledAt)) {
			continue
		}
		if cfg.Mode == proxy.AutoCompactModeNotify && !lastModAt.IsZero() {
			if now.Sub(lastModAt) > proxy.AutoCompactNotifyMaxIdleAge {
				continue
			}
			w.mu.RLock()
			initSyncAt := w.initialSyncAt
			w.mu.RUnlock()
			if !initSyncAt.IsZero() && !cfg.EnabledAt.IsZero() {
				preRestartGrace := cfg.SettleDuration
				if cfg.IdleEnabled && cfg.IdleDuration > preRestartGrace {
					preRestartGrace = cfg.IdleDuration
				}
				preRestartGrace += 15 * time.Minute
				if initSyncAt.Sub(cfg.EnabledAt) > preRestartGrace && lastModAt.Before(initSyncAt.Add(-preRestartGrace)) {
					continue
				}
			}
		}

		var idleSince time.Time
		w.mu.RLock()
		if st, ok := w.knownSessions[id]; ok && st != nil {
			if st.waitingForBackground || st.pendingApprovalKey != "" || st.lastStatus == "CASCADE_RUN_STATUS_RUNNING" {
				w.mu.RUnlock()
				continue
			}
			idleSince = st.idleSince
		}
		w.mu.RUnlock()
		if idleSince.IsZero() {
			idleSince = lastModAt
		}
		if !idleSince.IsZero() && now.Sub(idleSince) < cfg.SettleDuration {
			continue
		}

		sessState := w.proxy.AutoCompactSessionState(id)
		if !sessState.LastTriggeredAt.IsZero() && now.Sub(sessState.LastTriggeredAt) < proxy.AutoCompactSessionCooldown {
			continue
		}
		if cfg.Mode == proxy.AutoCompactModeAuto && sessState.CircuitTripped && steps <= sessState.TrippedAtSteps+1 {
			continue
		}
		if cfg.Mode == proxy.AutoCompactModeNotify && sessState.LastNotifiedStep == steps && !cfg.IdleEnabled {
			continue
		}

		// Lightweight context meter check before doing full trajectory verification.
		// Memoize meter readings per (cascadeID, steps, lastModifiedTime) so static idle
		// sessions do not fire redundant sequential FetchContextMeter RPCs every 15s while
		// still re-running pure-Go EvaluateAutoCompactCandidate against current time & config.
		lastModNano := int64(0)
		if !lastModAt.IsZero() {
			lastModNano = lastModAt.UnixNano()
		}
		var meter *proxy.ContextMeterItem
		var cachedLatestTurnCompact bool
		cacheHit := false
		w.mu.RLock()
		if cached, ok := w.autoCompactMeterCache[id]; ok &&
			cached.steps == steps &&
			cached.lastModNano == lastModNano &&
			now.Sub(cached.fetchedAt) < autoCompactMeterCacheTTL {
			meter = cached.meter
			cachedLatestTurnCompact = cached.latestTurnCompact
			cacheHit = true
		}
		w.mu.RUnlock()

		if !cacheHit {
			if meterRPCsThisPass >= maxAutoCompactMeterRPCsPerPass {
				continue
			}
			meterRPCsThisPass++
			meter = w.proxy.FetchContextMeter(id)
			if meter != nil && meter.UsedTokens > 0 {
				meterCopy := *meter
				w.mu.Lock()
				if w.autoCompactMeterCache == nil {
					w.autoCompactMeterCache = make(map[string]autoCompactMeterCacheEntry)
				}
				w.autoCompactMeterCache[id] = autoCompactMeterCacheEntry{
					steps:       steps,
					lastModNano: lastModNano,
					meter:       &meterCopy,
					fetchedAt:   now,
				}
				w.mu.Unlock()
			}
		}
		if meter == nil || meter.UsedTokens <= 0 {
			continue
		}
		preDecision := proxy.EvaluateAutoCompactCandidate(cfg, proxy.AutoCompactEvalInput{
			Now:                 now,
			Status:              status,
			TotalSteps:          steps,
			LastModifiedAt:      lastModAt,
			IdleSince:           idleSince,
			ContextMeter:        meter,
			IsLatestTurnCompact: cachedLatestTurnCompact,
			ScopeMatched:        true,
			SessionState:        sessState,
		})
		if !preDecision.ShouldTrigger {
			continue
		}

		// Full live detail check right before acting (guards pending approvals, Proceed, queued messages,
		// active non-daemon commands, child subagents, checkpoint step distance, and post-compact drop).
		details, err := w.proxy.FetchTrajectoryDetails(id, 250*time.Millisecond)
		if err != nil || details == nil {
			continue
		}
		effectiveMeter := details.ContextMeter
		if effectiveMeter == nil || effectiveMeter.UsedTokens <= 0 {
			effectiveMeter = proxy.EnrichContextMeterWithTrajectory(meter, details)
		}
		if effectiveMeter == nil || effectiveMeter.UsedTokens <= 0 {
			effectiveMeter = meter
		}
		latestTurnCompact, _ := proxy.IsCompactOnlyTurn(details, 0)
		// Write back trajectory-enriched metrics (Compacted / LastCheckpointStep / post-compact UsedTokens
		// and latestTurnCompact) so already-compacted idle sessions short-circuit in preDecision without
		// re-fetching full trajectory details every 15s.
		if effectiveMeter != nil && effectiveMeter.UsedTokens > 0 {
			meterCopy := *effectiveMeter
			w.mu.Lock()
			if w.autoCompactMeterCache == nil {
				w.autoCompactMeterCache = make(map[string]autoCompactMeterCacheEntry)
			}
			w.autoCompactMeterCache[id] = autoCompactMeterCacheEntry{
				steps:             steps,
				lastModNano:       lastModNano,
				meter:             &meterCopy,
				latestTurnCompact: latestTurnCompact,
				fetchedAt:         now,
			}
			w.mu.Unlock()
		}
		totalSteps := details.TotalSteps
		if totalSteps <= 0 {
			totalSteps = steps
		}
		inProg, _ := IsCascadeInProgressWithSignals(details, CascadeProgressSignals{
			HasRunningSubagents: runningSubagents[id] || extractSummaryBool(s, "hasRunningSubagents"),
			SummaryNotFullyIdle: extractSummaryBool(s, "notFullyIdle"),
			SummaryBgTaskCount:  extractStepCount(s["backgroundTaskCount"]),
			SwarmState:          sw,
		})
		finalDecision := proxy.EvaluateAutoCompactCandidate(cfg, proxy.AutoCompactEvalInput{
			Now:                 now,
			Status:              details.Status,
			TotalSteps:          totalSteps,
			LastModifiedAt:      lastModAt,
			IdleSince:           idleSince,
			ContextMeter:        effectiveMeter,
			HasPendingAction:    hasActiveInteraction(details),
			HasCanProceed:       hasActiveProceed(details),
			HasQueuedMessages:   len(details.QueuedMessages) > 0,
			HasActiveBgWork:     inProg || proxy.HasActiveNonDaemonTasks(details.RunningTasks) || details.HasRunningSubagents,
			HasActiveError:      hasActiveError(details),
			IsLatestTurnCompact: latestTurnCompact,
			IsArchived:          false,
			IsChildSubagent:     isChildSubagentDetails(details),
			IsSideQuestion:      false,
			IsRemoteControl:     w.proxy.IsRemoteControlSummary(id, s),
			HasActiveGuestShare: w.proxy.HasActiveGuestShare(id),
			IsVoiceCallActive:   proxy.IsVoiceCallActive(id),
			ScopeMatched:        true,
			SessionState:        sessState,
		})
		if !finalDecision.ShouldTrigger {
			continue
		}

		title := details.Title
		if title == "" || title == MsgUntitledSession {
			title = extractTitle(s)
		}

		if cfg.Mode == proxy.AutoCompactModeNotify {
			cid := id
			dTitle := title
			usedTok := effectiveMeter.UsedTokens
			maxTok := effectiveMeter.MaxTokens
			pct := effectiveMeter.Percentage
			reason := finalDecision.Reason
			idleMins := int(cfg.IdleDuration.Minutes())
			stCount := totalSteps
			w.proxy.RecordAutoCompactNotified(cid, stCount, reason, now)
			_ = w.dispatchAlert(func() {
				if nErr := w.notifier.NotifyAutoCompactSuggested(cid, dTitle, usedTok, maxTok, pct, reason, idleMins, stCount); nErr != nil {
					slog.Warn("[Watcher] Auto-compact suggestion notification failed", "cascadeId", shortID(cid), "err", nErr)
				}
			})
			continue
		}

		// Auto mode: dispatch at most one compaction per evaluation pass (enforces max-1 concurrency).
		cid := id
		preTok := effectiveMeter.UsedTokens
		preCp := effectiveMeter.CheckpointCount
		modelHint := effectiveMeter.ModelName
		reason := finalDecision.Reason
		stCount := totalSteps
		triggerNow := now
		_ = w.dispatchAlert(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			if _, trigErr := w.proxy.TriggerAutoCompact(ctx, cid, proxy.AutoCompactTriggerOpts{
				Manual:             false,
				Reason:             reason,
				Source:             "watcher_auto_compact",
				PreUsedTokens:      preTok,
				PreSteps:           stCount,
				PreCheckpointCount: preCp,
				ModelHint:          modelHint,
				Now:                triggerNow,
			}); trigErr != nil {
				slog.Warn("[Watcher] Auto-compact dispatch skipped/failed", "cascadeId", shortID(cid), "reason", reason, "err", trigErr)
			}
		})
		return
	}
}

func extractSummaryModifiedAt(s map[string]interface{}) time.Time {
	if s == nil {
		return time.Time{}
	}
	for _, key := range []string{"lastModifiedTime", "createdTime"} {
		raw, _ := s[key].(string)
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if t, err := time.Parse(time.RFC3339Nano, raw); err == nil && !t.IsZero() {
			return t
		}
		if t, err := time.Parse(time.RFC3339, raw); err == nil && !t.IsZero() {
			return t
		}
	}
	return time.Time{}
}
