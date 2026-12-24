package cockpit

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
)

const (
	poolUsageRetention      = 8 * 24 * time.Hour
	poolUsageMaxEvents      = 8000
	poolUsageFlushDebounce  = 25 * time.Second
	poolUsageEventsFilename = "quota_usage_events.json"
	quotaCalFilename        = "quota_calibration.json"
	quotaCalTTL5h                = 14 * 24 * time.Hour
	quotaCalTTLWeekly            = 21 * 24 * time.Hour
	quotaMinUsedFracForCal       = 0.05
	quotaCalEarlyResetConfirmDur = 6 * time.Minute
)

type poolUsageEvent struct {
	TS         int64  `json:"ts"`
	Pool       string `json:"pool"` // "gemini_main" | "gemini_4_argon" | "claude"
	Tokens     int64  `json:"tokens"`
	ResponseID string `json:"rid,omitempty"`
}

type poolUsageDiskState struct {
	Version         int              `json:"version"`
	CoverageStartMs int64            `json:"coverage_start_ms,omitempty"`
	Events          []poolUsageEvent `json:"events"`
}

type bucketCalibrationEntry struct {
	LastResetMs         int64   `json:"last_reset_ms,omitempty"`
	LastFraction        float64 `json:"last_fraction"`
	ObservedFromStart   bool    `json:"observed_from_start,omitempty"`
	FullStartResetMs    int64   `json:"full_start_reset_ms,omitempty"`
	CalibratedTotalToks int64   `json:"calibrated_total_tokens,omitempty"`
	CalibratedAtMs      int64   `json:"calibrated_at_ms,omitempty"`
	CalibratedSampleCnt int     `json:"calibrated_sample_count,omitempty"`
	LastCalUsedToks     int64   `json:"last_cal_used_tokens,omitempty"`
	LastCalFraction     float64 `json:"last_cal_fraction,omitempty"`
}

type quotaCalibrationDiskState struct {
	Version int                               `json:"version"`
	Entries map[string]bucketCalibrationEntry `json:"entries"`
}

type pendingCalReset struct {
	resetMs     int64
	firstSeenMs int64
}

var (
	poolUsageMu           sync.Mutex
	poolUsageLoaded       bool
	poolUsagePath         string
	poolUsageState        poolUsageDiskState
	poolUsageSeenRIDs     map[string]struct{}
	poolUsageLastFlush    time.Time
	poolUsageSeq          uint64
	poolUsageFlushRunning bool
	poolUsageFlushPending bool
	poolUsageFlushDone     chan struct{}
	poolUsageFlushTimer    *time.Timer
	poolUsageFlushTimerGen uint64
	poolUsageSaveMu        sync.Mutex
	poolUsageSavedSeq     uint64

	quotaCalMu            sync.Mutex
	quotaCalLoaded        bool
	quotaCalPath          string
	quotaCalEntries       map[string]bucketCalibrationEntry
	quotaCalPendingResets map[string]pendingCalReset
	quotaCalSeq           uint64
	quotaCalSaveMu        sync.Mutex
	quotaCalSavedSeq      uint64
)

// FlushQuotaEstimateCaches waits for any in-flight async pool-usage disk flush
// and synchronously flushes pending pool-usage state (used by tests & shutdown).
func FlushQuotaEstimateCaches() {
	poolUsageMu.Lock()
	if poolUsageFlushTimer != nil {
		poolUsageFlushTimerGen++
		poolUsageFlushTimer.Stop()
		poolUsageFlushTimer = nil
	}
	done := poolUsageFlushDone
	poolUsageMu.Unlock()
	if done != nil {
		<-done
	}

	poolUsageMu.Lock()
	path := poolUsagePath
	seq := poolUsageSeq
	var snap poolUsageDiskState
	if path != "" && len(poolUsageState.Events) > 0 {
		snap = clonePoolUsageDiskState(poolUsageState)
	}
	poolUsageMu.Unlock()

	if path != "" && len(snap.Events) > 0 {
		persistPoolUsageSnapshot(path, snap, seq)
	}
}

// ResetQuotaEstimateCaches clears in-memory usage events & calibration caches (used by tests).
func ResetQuotaEstimateCaches() {
	for {
		poolUsageMu.Lock()
		done := poolUsageFlushDone
		if done == nil {
			poolUsageFlushTimerGen++
			if poolUsageFlushTimer != nil {
				poolUsageFlushTimer.Stop()
				poolUsageFlushTimer = nil
			}
			poolUsageLoaded = false
			poolUsagePath = ""
			poolUsageState = poolUsageDiskState{}
			poolUsageSeenRIDs = nil
			poolUsageLastFlush = time.Time{}
			poolUsageSeq = 0
			poolUsageFlushRunning = false
			poolUsageFlushPending = false
			poolUsageMu.Unlock()
			break
		}
		poolUsageMu.Unlock()
		<-done
	}

	poolUsageSaveMu.Lock()
	poolUsageSavedSeq = 0
	poolUsageSaveMu.Unlock()

	quotaCalMu.Lock()
	quotaCalLoaded = false
	quotaCalPath = ""
	quotaCalEntries = nil
	quotaCalPendingResets = nil
	quotaCalSeq = 0
	quotaCalMu.Unlock()

	quotaCalSaveMu.Lock()
	quotaCalSavedSeq = 0
	quotaCalSaveMu.Unlock()
}

// PoolKeyForModel classifies a model display name / slug / enum into its Antigravity quota pool.
// Orchestrator (Argon) is explicitly routed to "gemini_main" so it never contaminates the standalone
// Gemini 4 Argon pool.
func PoolKeyForModel(rawModel string) string {
	resolved := resolveGenMetadataModelName("", rawModel, rawModel)
	lower := strings.ToLower(strings.TrimSpace(resolved))
	rawLower := strings.ToLower(strings.TrimSpace(rawModel))
	if lower == "" {
		lower = rawLower
	}
	if lower == "" || lower == "default" {
		return ""
	}
	if strings.Contains(lower, "claude") || strings.Contains(lower, "gpt") {
		return "claude"
	}
	if strings.Contains(lower, "orchestrator") || strings.Contains(rawLower, "orchestrator") {
		return "gemini_main"
	}
	if isArgonModelOrBucket(lower) || isArgonModelOrBucket(rawLower) {
		return "gemini_4_argon"
	}
	if strings.Contains(lower, "gemini") || strings.Contains(lower, "neon") ||
		strings.Contains(lower, "carbon") || strings.Contains(lower, "hydrogen") ||
		strings.Contains(lower, "flash") {
		return "gemini_main"
	}
	return ""
}

func poolUsageFilePath() string {
	dir := strings.TrimSpace(config.GetDataDir())
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, poolUsageEventsFilename)
}

func quotaCalFilePath() string {
	dir := strings.TrimSpace(config.GetDataDir())
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, quotaCalFilename)
}

func ensurePoolUsageLoadedLocked() {
	want := poolUsageFilePath()
	if poolUsageLoaded && poolUsagePath == want {
		return
	}
	poolUsageLoaded = true
	poolUsagePath = want
	poolUsageState = poolUsageDiskState{Version: 1}
	poolUsageSeenRIDs = make(map[string]struct{})
	if want == "" {
		return
	}
	raw, err := os.ReadFile(want)
	if err != nil {
		return
	}
	var st poolUsageDiskState
	if err := json.Unmarshal(raw, &st); err != nil {
		return
	}
	cutoff := time.Now().Add(-poolUsageRetention).UnixMilli()
	kept := make([]poolUsageEvent, 0, len(st.Events))
	for _, ev := range st.Events {
		if ev.TS >= cutoff && ev.Tokens > 0 && ev.Pool != "" {
			kept = append(kept, ev)
			if ev.ResponseID != "" {
				poolUsageSeenRIDs[ev.ResponseID] = struct{}{}
			}
		}
	}
	st.Events = kept
	poolUsageState = st
}

// RecordPoolUsageEvent records a timestamped token consumption event for quota token estimation.
func RecordPoolUsageEvent(ts time.Time, model string, input, cacheRead, output int64, responseID string) {
	total := input + cacheRead + output
	if total <= 0 {
		return
	}
	pool := PoolKeyForModel(model)
	if pool == "" {
		return
	}
	if ts.IsZero() {
		ts = time.Now()
	}
	tsMs := ts.UnixMilli()
	rid := strings.TrimSpace(responseID)

	poolUsageMu.Lock()
	ensurePoolUsageLoadedLocked()

	if rid != "" {
		if _, dup := poolUsageSeenRIDs[rid]; dup {
			poolUsageMu.Unlock()
			return
		}
		poolUsageSeenRIDs[rid] = struct{}{}
	}

	if poolUsageState.CoverageStartMs == 0 || tsMs < poolUsageState.CoverageStartMs {
		poolUsageState.CoverageStartMs = tsMs
	}
	poolUsageState.Events = append(poolUsageState.Events, poolUsageEvent{
		TS:         tsMs,
		Pool:       pool,
		Tokens:     total,
		ResponseID: rid,
	})
	poolUsageSeq++

	cutoff := time.Now().Add(-poolUsageRetention).UnixMilli()
	if len(poolUsageState.Events) > poolUsageMaxEvents {
		targetKeep := poolUsageMaxEvents * 9 / 10
		trimmed := make([]poolUsageEvent, 0, targetKeep)
		for _, ev := range poolUsageState.Events {
			if ev.TS >= cutoff {
				trimmed = append(trimmed, ev)
			}
		}
		if len(trimmed) > targetKeep {
			// Sort chronologically before trimming because transcript backfill can append older
			// events out of order relative to real-time observations.
			sort.SliceStable(trimmed, func(i, j int) bool {
				return trimmed[i].TS < trimmed[j].TS
			})
			trimmed = append([]poolUsageEvent(nil), trimmed[len(trimmed)-targetKeep:]...)
			if len(trimmed) > 0 && trimmed[0].TS > poolUsageState.CoverageStartMs {
				poolUsageState.CoverageStartMs = trimmed[0].TS
			}
		}
		poolUsageState.Events = trimmed
		// Rebuild poolUsageSeenRIDs from retained events so the dedup set stays bounded.
		rebuilt := make(map[string]struct{}, len(trimmed))
		for _, ev := range trimmed {
			if ev.ResponseID != "" {
				rebuilt[ev.ResponseID] = struct{}{}
			}
		}
		poolUsageSeenRIDs = rebuilt
	}

	var flushDone chan struct{}
	if poolUsagePath != "" {
		if poolUsageLastFlush.IsZero() || time.Since(poolUsageLastFlush) >= poolUsageFlushDebounce {
			if poolUsageFlushTimer != nil {
				poolUsageFlushTimerGen++
				poolUsageFlushTimer.Stop()
				poolUsageFlushTimer = nil
			}
			poolUsageLastFlush = time.Now()
			poolUsageFlushPending = true
			if !poolUsageFlushRunning {
				poolUsageFlushRunning = true
				flushDone = make(chan struct{})
				poolUsageFlushDone = flushDone
			}
		} else if poolUsageFlushTimer == nil {
			expectedPath := poolUsagePath
			delay := poolUsageFlushDebounce - time.Since(poolUsageLastFlush)
			if delay < 100*time.Millisecond {
				delay = 100 * time.Millisecond
			}
			poolUsageFlushTimerGen++
			myGen := poolUsageFlushTimerGen
			poolUsageFlushTimer = time.AfterFunc(delay, func() {
				var doneCh chan struct{}
				poolUsageMu.Lock()
				if poolUsageFlushTimerGen != myGen {
					poolUsageMu.Unlock()
					return
				}
				poolUsageFlushTimer = nil
				if !poolUsageLoaded || poolUsagePath != expectedPath || poolUsageFilePath() != expectedPath {
					poolUsageMu.Unlock()
					return
				}
				poolUsageLastFlush = time.Now()
				poolUsageFlushPending = true
				if !poolUsageFlushRunning {
					poolUsageFlushRunning = true
					doneCh = make(chan struct{})
					poolUsageFlushDone = doneCh
				}
				poolUsageMu.Unlock()
				if doneCh != nil {
					go drainPoolUsageFlushLoop(doneCh)
				}
			})
		}
	}
	poolUsageMu.Unlock()

	if flushDone != nil {
		go drainPoolUsageFlushLoop(flushDone)
	}
}

func clonePoolUsageDiskState(src poolUsageDiskState) poolUsageDiskState {
	dst := src
	dst.Events = append([]poolUsageEvent(nil), src.Events...)
	return dst
}

func drainPoolUsageFlushLoop(done chan struct{}) {
	closed := false
	defer func() {
		if !closed {
			poolUsageMu.Lock()
			if poolUsageFlushDone == done {
				poolUsageFlushRunning = false
				poolUsageFlushDone = nil
			}
			poolUsageMu.Unlock()
			close(done)
		}
	}()
	for {
		poolUsageMu.Lock()
		if !poolUsageFlushPending {
			poolUsageFlushRunning = false
			if poolUsageFlushDone == done {
				poolUsageFlushDone = nil
			}
			closed = true
			poolUsageMu.Unlock()
			close(done)
			return
		}
		poolUsageFlushPending = false
		path := poolUsagePath
		seq := poolUsageSeq
		var snap poolUsageDiskState
		if path != "" {
			snap = clonePoolUsageDiskState(poolUsageState)
		}
		poolUsageMu.Unlock()

		if path != "" {
			persistPoolUsageSnapshot(path, snap, seq)
		}
	}
}

func persistPoolUsageSnapshot(path string, snap poolUsageDiskState, seq uint64) {
	if path == "" {
		return
	}
	poolUsageSaveMu.Lock()
	defer poolUsageSaveMu.Unlock()
	if seq > 0 && seq <= poolUsageSavedSeq {
		return
	}
	b, err := json.Marshal(snap)
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(path), 0700)
	if writeFileAtomic0600(path, b) == nil && seq > poolUsageSavedSeq {
		poolUsageSavedSeq = seq
	}
}

func snapshotPoolUsageEvents() (events []poolUsageEvent, coverageStartMs int64) {
	poolUsageMu.Lock()
	defer poolUsageMu.Unlock()
	ensurePoolUsageLoadedLocked()
	events = append([]poolUsageEvent(nil), poolUsageState.Events...)
	coverageStartMs = poolUsageState.CoverageStartMs
	return events, coverageStartMs
}

type poolUsageWindowQuery struct {
	startMs int64
	active  bool
}

func sumPoolUsageWindows(queries *[5]poolUsageWindowQuery, endMs int64) (sums [5]int64, coverageStartMs int64) {
	poolUsageMu.Lock()
	ensurePoolUsageLoadedLocked()
	coverageStartMs = poolUsageState.CoverageStartMs
	events := poolUsageState.Events
	for i := range events {
		ev := &events[i]
		if ev.TS > endMs {
			continue
		}
		switch ev.Pool {
		case "gemini_main":
			if queries[0].active && ev.TS >= queries[0].startMs {
				sums[0] += ev.Tokens
			}
			if queries[1].active && ev.TS >= queries[1].startMs {
				sums[1] += ev.Tokens
			}
		case "claude":
			if queries[2].active && ev.TS >= queries[2].startMs {
				sums[2] += ev.Tokens
			}
			if queries[3].active && ev.TS >= queries[3].startMs {
				sums[3] += ev.Tokens
			}
		case "gemini_4_argon":
			if queries[4].active && ev.TS >= queries[4].startMs {
				sums[4] += ev.Tokens
			}
		}
	}
	poolUsageMu.Unlock()
	return sums, coverageStartMs
}

func ensureQuotaCalLoadedLocked() {
	want := quotaCalFilePath()
	if quotaCalLoaded && quotaCalPath == want {
		return
	}
	quotaCalLoaded = true
	quotaCalPath = want
	quotaCalEntries = make(map[string]bucketCalibrationEntry)
	if want == "" {
		return
	}
	raw, err := os.ReadFile(want)
	if err != nil {
		return
	}
	var st quotaCalibrationDiskState
	if err := json.Unmarshal(raw, &st); err != nil || st.Entries == nil {
		return
	}
	quotaCalEntries = st.Entries
}

func cloneQuotaCalEntries(src map[string]bucketCalibrationEntry) map[string]bucketCalibrationEntry {
	dst := make(map[string]bucketCalibrationEntry, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func persistQuotaCalSnapshot(path string, entries map[string]bucketCalibrationEntry, seq uint64) {
	if path == "" {
		return
	}
	quotaCalSaveMu.Lock()
	defer quotaCalSaveMu.Unlock()
	if seq > 0 && seq <= quotaCalSavedSeq {
		return
	}
	b, err := json.Marshal(quotaCalibrationDiskState{
		Version: 1,
		Entries: entries,
	})
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(path), 0700)
	if writeFileAtomic0600(path, b) == nil && seq > quotaCalSavedSeq {
		quotaCalSavedSeq = seq
	}
}

func parseQuotaResetTime(raw string) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05Z07:00"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// ApplyQuotaTokenEstimates computes estimated cycle-used and remaining tokens for the current account's
// quota buckets using observed pool token consumption and calibrated total pool capacity, updating
// persisted calibration state on disk.
func ApplyQuotaTokenEstimates(resp *CockpitQuotaResponse, now time.Time) {
	applyQuotaTokenEstimates(resp, now, true)
}

// ApplyQuotaTokenEstimatesReadOnly computes display token estimates from existing calibration state
// without mutating or persisting quota_calibration.json (used for non-live Cockpit fallback snapshots).
func ApplyQuotaTokenEstimatesReadOnly(resp *CockpitQuotaResponse, now time.Time) {
	applyQuotaTokenEstimates(resp, now, false)
}

func applyQuotaTokenEstimates(resp *CockpitQuotaResponse, now time.Time, allowPersist bool) {
	if resp == nil || resp.CurrentAccount == nil {
		return
	}
	if now.IsZero() {
		now = time.Now()
	}
	accCopy := *resp.CurrentAccount
	resp.CurrentAccount = &accCopy
	acc := &accCopy
	if allowPersist && acc.SubscriptionTier != "" {
		SetLastKnownSubscriptionTier(acc.SubscriptionTier)
	}
	acctKey := strings.ToLower(strings.TrimSpace(acc.Email))
	if acctKey == "" {
		acctKey = strings.ToLower(strings.TrimSpace(acc.ID))
	}
	if acctKey == "" {
		acctKey = "current"
	}

	isUltra := strings.Contains(strings.ToUpper(acc.SubscriptionTier), "ULTRA")

	type bucketSpec struct {
		key       string
		pool      string
		windowDur time.Duration
		calTTL    time.Duration
		metric    **QuotaMetric
	}
	argonDur := 168 * time.Hour
	if isUltra {
		argonDur = 5 * time.Hour
	}

	specs := [5]bucketSpec{
		{key: "gemini_5h", pool: "gemini_main", windowDur: 5 * time.Hour, calTTL: quotaCalTTL5h, metric: &acc.Gemini5h},
		{key: "gemini_weekly", pool: "gemini_main", windowDur: 168 * time.Hour, calTTL: quotaCalTTLWeekly, metric: &acc.GeminiWeekly},
		{key: "claude_5h", pool: "claude", windowDur: 5 * time.Hour, calTTL: quotaCalTTL5h, metric: &acc.Claude5h},
		{key: "claude_weekly", pool: "claude", windowDur: 168 * time.Hour, calTTL: quotaCalTTLWeekly, metric: &acc.ClaudeWeekly},
		{key: "gemini_4_argon", pool: "gemini_4_argon", windowDur: argonDur, calTTL: quotaCalTTLWeekly, metric: &acc.Gemini4Argon},
	}

	nowMs := now.UnixMilli()

	// Precompute reset/cycle windows outside both locks so pool usage aggregation runs in a
	// single zero-allocation pass under poolUsageMu and quotaCalMu only performs O(1) updates.
	var (
		queries        [5]poolUsageWindowQuery
		parsedResetMs  [5]int64
		parsedHasReset [5]bool
		anyActive      bool
	)
	for i := range specs {
		m := *specs[i].metric
		if m == nil || m.IsPlaceholder {
			continue
		}
		resetAt, hasReset := parseQuotaResetTime(m.ResetTime)
		var resetMs int64
		var cycleStartMs int64
		if hasReset {
			resetMs = resetAt.UnixMilli()
			if resetMs > nowMs && time.Duration(resetMs-nowMs)*time.Millisecond <= specs[i].windowDur+5*time.Minute {
				cycleStartMs = resetAt.Add(-specs[i].windowDur).UnixMilli()
			}
		}
		if cycleStartMs == 0 {
			cycleStartMs = now.Add(-specs[i].windowDur).UnixMilli()
		}
		parsedResetMs[i] = resetMs
		parsedHasReset[i] = hasReset
		queries[i] = poolUsageWindowQuery{startMs: cycleStartMs, active: true}
		anyActive = true
	}
	if !anyActive {
		for i := range resp.Accounts {
			if resp.Accounts[i].ID == acc.ID || (acc.Email != "" && strings.EqualFold(resp.Accounts[i].Email, acc.Email)) {
				resp.Accounts[i] = *acc
			}
		}
		return
	}

	cycleSums, coverageStartMs := sumPoolUsageWindows(&queries, nowMs+60000)
	calDirty := false

	quotaCalMu.Lock()
	ensureQuotaCalLoadedLocked()

	for i, sp := range specs {
		m := *sp.metric
		if m == nil || m.IsPlaceholder {
			continue
		}
		// Copy metric so shared cache pointers are never mutated in place.
		cp := *m
		frac := cp.RemainingFraction
		if frac == 0 && cp.RemainingPercent > 0 {
			frac = cp.RemainingPercent / 100.0
		}
		if frac < 0 {
			frac = 0
		}
		if frac > 1 {
			frac = 1
		}

		hasReset := parsedHasReset[i]
		resetMs := parsedResetMs[i]
		cycleStartMs := queries[i].startMs

		calKey := acctKey + "|" + sp.key
		prev, hasPrev := quotaCalEntries[calKey]
		bucketAllowPersist := allowPersist && !m.IsCachedFallback

		resetShifted := hasReset && hasPrev && prev.LastResetMs > 0 && (resetMs-prev.LastResetMs) > int64(10*time.Minute/time.Millisecond)
		// Guard weekly calibration against transient upstream shard flaps (e.g. a 5m cached 100% + future resetTime
		// that rolls back to the original cycle): require early forward weekly reset shifts to persist across the
		// language_server cache TTL (~6m) before committing LastResetMs / FullStartResetMs.
		earlyWeeklyShiftPending := false
		if bucketAllowPersist && sp.windowDur >= 24*time.Hour && resetShifted && nowMs < prev.LastResetMs-int64(2*time.Hour/time.Millisecond) {
			if quotaCalPendingResets == nil {
				quotaCalPendingResets = make(map[string]pendingCalReset)
			}
			pend, hasPend := quotaCalPendingResets[calKey]
			samePending := hasPend && math.Abs(float64(pend.resetMs-resetMs)) <= float64(2*time.Minute/time.Millisecond)
			if !samePending {
				quotaCalPendingResets[calKey] = pendingCalReset{resetMs: resetMs, firstSeenMs: nowMs}
				earlyWeeklyShiftPending = true
			} else if nowMs-pend.firstSeenMs < int64(quotaCalEarlyResetConfirmDur/time.Millisecond) {
				earlyWeeklyShiftPending = true
			} else {
				delete(quotaCalPendingResets, calKey)
			}
		} else if bucketAllowPersist && quotaCalPendingResets != nil {
			delete(quotaCalPendingResets, calKey)
		}
		if earlyWeeklyShiftPending {
			bucketAllowPersist = false
		}

		jumpedUp := hasPrev && (frac-prev.LastFraction) >= 0.04
		isNewCycle := resetShifted || jumpedUp

		// Self-heal if a prior unconfirmed future resetTime polluted FullStartResetMs and later rolled back.
		prevFullStart := prev.FullStartResetMs
		prevObservedFromStart := prev.ObservedFromStart
		if hasReset && prevFullStart > resetMs+int64(10*time.Minute/time.Millisecond) {
			prevFullStart = 0
			prevObservedFromStart = false
		}

		prevSameFullCycle := !isNewCycle && prevObservedFromStart &&
			(!hasReset || prevFullStart == resetMs)
		curObservedFull := hasReset && ((isNewCycle && !earlyWeeklyShiftPending) || (!hasPrev && frac >= 0.98) || prevSameFullCycle)
		observedFromStart := prevSameFullCycle || curObservedFull

		hasCollectorCoverage := hasReset && coverageStartMs > 0 && coverageStartMs <= cycleStartMs+int64(5*time.Minute/time.Millisecond)
		hasFullCoverage := hasReset && (observedFromStart || hasCollectorCoverage)

		cycleUsed := cycleSums[i]
		cp.EstCycleUsedTokens = cycleUsed

		nextEntry := prev
		nextEntry.FullStartResetMs = prevFullStart
		nextEntry.ObservedFromStart = prevObservedFromStart
		if !hasPrev || math.Abs(frac-prev.LastFraction) >= 1e-9 {
			nextEntry.LastFraction = frac
		}
		if hasReset {
			nextEntry.LastResetMs = resetMs
		}
		nextEntry.ObservedFromStart = observedFromStart
		if observedFromStart && hasReset {
			nextEntry.FullStartResetMs = resetMs
		}

		usedFrac := 1.0 - frac
		prevCalValid := prev.CalibratedTotalToks > 0 && prev.CalibratedAtMs > 0 && time.Duration(nowMs-prev.CalibratedAtMs)*time.Millisecond <= sp.calTTL
		calReadingChanged := !prevCalValid ||
			isNewCycle ||
			cycleUsed != prev.LastCalUsedToks ||
			math.Abs(frac-prev.LastCalFraction) >= 0.005

		if bucketAllowPersist && hasFullCoverage && usedFrac >= quotaMinUsedFracForCal && cycleUsed > 0 && calReadingChanged {
			estTotal := int64(math.Round(float64(cycleUsed) / usedFrac))
			if estTotal > 0 {
				// Blend gently with prior calibration if available to dampen single-step jitter.
				if prevCalValid {
					estTotal = int64(math.Round(float64(estTotal)*0.65 + float64(prev.CalibratedTotalToks)*0.35))
				}
				estRem := int64(math.Round(float64(estTotal) * frac))
				cp.EstTotalTokens = estTotal
				cp.EstRemainingTokens = estRem
				cp.EstReliable = true

				nextEntry.CalibratedTotalToks = estTotal
				nextEntry.CalibratedAtMs = nowMs
				nextEntry.CalibratedSampleCnt++
				nextEntry.LastCalUsedToks = cycleUsed
				nextEntry.LastCalFraction = frac
			}
		} else if prevCalValid {
			estTotal := prev.CalibratedTotalToks
			estRem := int64(math.Round(float64(estTotal) * frac))
			cp.EstTotalTokens = estTotal
			cp.EstRemainingTokens = estRem
			cp.EstReliable = true
		}

		if bucketAllowPersist && (nextEntry != prev || !hasPrev) {
			quotaCalEntries[calKey] = nextEntry
			calDirty = true
		}
		*sp.metric = &cp
	}

	var (
		calSavePath string
		calSaveSnap map[string]bucketCalibrationEntry
		calSaveSeq  uint64
	)
	if allowPersist && calDirty && quotaCalPath != "" {
		quotaCalSeq++
		calSavePath = quotaCalPath
		calSaveSnap = cloneQuotaCalEntries(quotaCalEntries)
		calSaveSeq = quotaCalSeq
	}
	quotaCalMu.Unlock()

	if calSavePath != "" {
		persistQuotaCalSnapshot(calSavePath, calSaveSnap, calSaveSeq)
	}

	// Keep resp.Accounts in sync with updated resp.CurrentAccount.
	for i := range resp.Accounts {
		if resp.Accounts[i].ID == acc.ID || (acc.Email != "" && strings.EqualFold(resp.Accounts[i].Email, acc.Email)) {
			resp.Accounts[i] = *acc
		}
	}
}
