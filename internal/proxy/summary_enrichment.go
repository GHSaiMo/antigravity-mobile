package proxy

import (
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
)

const (
	maxSummaryEnrichmentEntries = 4096
)

var (
	summaryEnrichmentRunningTTL       = 3 * time.Second
	summaryEnrichmentFlushDelay       = 3 * time.Second
	summaryEnrichmentMinFlushInterval = 15 * time.Second
	summaryEnrichmentMaxFlushBackoff  = 60 * time.Second
)

// SummaryEnrichment is the lightweight (~200B) persistent list-state projection decoupled from
// the volatile 50-slot full-trajectory RAM cache. Non-running entries remain valid indefinitely
// as long as (stepCount, lastModifiedTime) matches upstream's summary, eliminating the 60s
// error-badge disappearance cliff and infinite re-probe loops.
type SummaryEnrichment struct {
	CascadeID           string              `json:"cascadeId"`
	StepCount           int                 `json:"stepCount"`
	LastModifiedTime    string              `json:"lastModifiedTime,omitempty"`
	RawStatus           string              `json:"rawStatus,omitempty"`
	DerivedStatus       string              `json:"derivedStatus,omitempty"`
	HasError            bool                `json:"hasError,omitempty"`
	ErrorMessage        string              `json:"errorMessage,omitempty"`
	NeedsInput          bool                `json:"needsInput,omitempty"`
	ActionKind          string              `json:"actionKind,omitempty"`
	CanProceed          bool                `json:"canProceed,omitempty"`
	HasPendingInteract  bool                `json:"hasPendingInteract,omitempty"`
	RunningTaskCount    int                 `json:"runningTaskCount,omitempty"`
	HasRunningTasks     bool                `json:"hasRunningTasks,omitempty"`
	HasRunningSubagents bool                `json:"hasRunningSubagents,omitempty"`
	FallbackTitle       string              `json:"fallbackTitle,omitempty"`
	BranchOrigin        *SideQuestionOrigin `json:"branchOrigin,omitempty"`
	StandalonePromoted  bool                `json:"standalonePromoted,omitempty"`
	UpdatedAtUnix       int64               `json:"updatedAtUnix"`
	FetchedAt           time.Time           `json:"-"`
}

func (e SummaryEnrichment) listSignalsEqual(other SummaryEnrichment, wasUntitled bool) bool {
	if e.HasError != other.HasError ||
		e.ErrorMessage != other.ErrorMessage ||
		e.NeedsInput != other.NeedsInput ||
		e.ActionKind != other.ActionKind ||
		e.CanProceed != other.CanProceed ||
		e.HasPendingInteract != other.HasPendingInteract ||
		e.DerivedStatus != other.DerivedStatus ||
		e.RunningTaskCount != other.RunningTaskCount ||
		e.HasRunningTasks != other.HasRunningTasks ||
		e.HasRunningSubagents != other.HasRunningSubagents ||
		e.StandalonePromoted != other.StandalonePromoted {
		return false
	}
	if wasUntitled && e.FallbackTitle != other.FallbackTitle {
		return false
	}
	if (e.BranchOrigin == nil) != (other.BranchOrigin == nil) {
		return false
	}
	if e.BranchOrigin != nil && other.BranchOrigin != nil {
		if e.BranchOrigin.ParentCascadeID != other.BranchOrigin.ParentCascadeID ||
			e.BranchOrigin.ParentTitle != other.BranchOrigin.ParentTitle ||
			e.BranchOrigin.ForkStepIndex != other.BranchOrigin.ForkStepIndex ||
			e.BranchOrigin.IsSideQuestion != other.BranchOrigin.IsSideQuestion {
			return false
		}
	}
	return true
}

func (e SummaryEnrichment) hasListVisibleSignal(wasUntitled bool) bool {
	if e.HasError || e.NeedsInput || e.HasPendingInteract || e.CanProceed ||
		e.RunningTaskCount > 0 || e.HasRunningTasks || e.HasRunningSubagents ||
		e.BranchOrigin != nil || e.StandalonePromoted {
		return true
	}
	if wasUntitled && e.FallbackTitle != "" {
		return true
	}
	return false
}

type summaryEnrichmentDiskSnapshot struct {
	Version int                          `json:"version"`
	Entries map[string]SummaryEnrichment `json:"entries"`
}

// SummaryEnrichmentStore holds persistent per-cascade summary enrichments in memory and on disk.
type SummaryEnrichmentStore struct {
	mu                   sync.RWMutex
	loadedPath           string
	entries              map[string]SummaryEnrichment
	version              uint64
	diskVersion          uint64
	dirty                bool
	urgentFlush          bool
	flushTimer           *time.Timer
	flushScheduledAt     time.Time
	lastFlushedAt        time.Time
	consecutiveFlushErrs int
	customPath           string
	loadFlights          flightGroup[struct{}]
	flushMu              sync.Mutex
	flushedVer           uint64
}

// Version returns a monotonically increasing counter bumped whenever enrichment state changes.
func (s *SummaryEnrichmentStore) Version() uint64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.version
}

func newSummaryEnrichmentStore() *SummaryEnrichmentStore {
	return &SummaryEnrichmentStore{
		entries: make(map[string]SummaryEnrichment),
	}
}

var defaultSummaryEnrichment = newSummaryEnrichmentStore()

func (s *SummaryEnrichmentStore) resolvePathLocked() string {
	if s.customPath != "" {
		return s.customPath
	}
	return filepath.Join(config.GetDataDir(), "summary_enrichment.json")
}

const summaryEnrichmentDiskVersion = 3

func readSummaryEnrichmentDisk(path string) map[string]SummaryEnrichment {
	entries := make(map[string]SummaryEnrichment)
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return entries
	}
	var snap summaryEnrichmentDiskSnapshot
	if err := json.Unmarshal(data, &snap); err != nil || len(snap.Entries) == 0 {
		return entries
	}
	for cid, entry := range snap.Entries {
		if cid == "" {
			continue
		}
		// Schema v2 invalidated legacy non-side-question BranchOrigin entries that may have pointed
		// at deleted ephemeral SIDE_QUESTION parents or stored a positive forkStepIndex.
		if snap.Version < 2 && entry.BranchOrigin != nil && !entry.BranchOrigin.IsSideQuestion {
			continue
		}
		// Schema v3 invalidated v2 standalone classifications not backed by fork_lineage.json so
		// historical-step forkFrom /btw side questions (whose upstream fork_notice points directly
		// to a CASCADE parent) are re-parsed instead of staying stuck as standalonePromoted=true.
		if snap.Version < summaryEnrichmentDiskVersion &&
			(entry.StandalonePromoted || (entry.BranchOrigin != nil && !entry.BranchOrigin.IsSideQuestion)) &&
			!isTrackedStandaloneFork(cid) {
			continue
		}
		// Never retain a stale side-question BranchOrigin for a cascade already persisted in fork_lineage.json.
		if entry.BranchOrigin != nil && entry.BranchOrigin.IsSideQuestion && isTrackedStandaloneFork(cid) {
			continue
		}
		if entry.CascadeID == "" {
			entry.CascadeID = cid
		}
		if entry.UpdatedAtUnix > 0 {
			entry.FetchedAt = time.Unix(entry.UpdatedAtUnix, 0)
		}
		entries[cid] = entry
	}
	return entries
}

// ensureLoaded performs cold disk read + JSON unmarshal outside s.mu with singleflight coalescing,
// so concurrent GetFresh readers never contend on an exclusive write lock or block behind disk I/O.
func (s *SummaryEnrichmentStore) ensureLoaded() {
	s.mu.RLock()
	path := s.resolvePathLocked()
	alreadyLoaded := s.loadedPath == path
	s.mu.RUnlock()
	if alreadyLoaded {
		return
	}

	_, _ = s.loadFlights.do(path, func() (struct{}, error) {
		s.mu.RLock()
		stillNeeded := s.resolvePathLocked() == path && s.loadedPath != path
		s.mu.RUnlock()
		if !stillNeeded {
			return struct{}{}, nil
		}

		entries := readSummaryEnrichmentDisk(path)

		s.mu.Lock()
		if s.resolvePathLocked() == path && s.loadedPath != path {
			if s.flushTimer != nil {
				s.flushTimer.Stop()
				s.flushTimer = nil
			}
			s.flushScheduledAt = time.Time{}
			s.loadedPath = path
			s.entries = entries
			s.version++
			s.dirty = false
			s.urgentFlush = false
		}
		s.mu.Unlock()
		return struct{}{}, nil
	})
}

func (s *SummaryEnrichmentStore) ensureLoadedLocked() {
	path := s.resolvePathLocked()
	if s.loadedPath == path {
		return
	}
	if s.flushTimer != nil {
		s.flushTimer.Stop()
		s.flushTimer = nil
	}
	s.flushScheduledAt = time.Time{}
	s.loadedPath = path
	s.entries = readSummaryEnrichmentDisk(path)
	s.version++
	s.dirty = false
	s.urgentFlush = false
}

func (s *SummaryEnrichmentStore) computeFlushDelayLocked() time.Duration {
	base := summaryEnrichmentFlushDelay
	if base <= 0 {
		base = time.Second
	}
	if s.consecutiveFlushErrs > 0 {
		shift := s.consecutiveFlushErrs
		if shift > 4 {
			shift = 4
		}
		delay := base << shift
		maxBackoff := summaryEnrichmentMaxFlushBackoff
		if maxBackoff <= 0 {
			maxBackoff = 60 * time.Second
		}
		if delay > maxBackoff || delay <= 0 {
			delay = maxBackoff
		}
		return delay
	}
	if !s.lastFlushedAt.IsZero() && summaryEnrichmentMinFlushInterval > base {
		if rem := summaryEnrichmentMinFlushInterval - time.Since(s.lastFlushedAt); rem > base {
			return rem
		}
	}
	return base
}

func (s *SummaryEnrichmentStore) scheduleFlushLocked() {
	s.scheduleFlushWithUrgencyLocked(true)
}

func (s *SummaryEnrichmentStore) scheduleFlushWithUrgencyLocked(urgent bool) {
	s.dirty = true
	if urgent {
		s.urgentFlush = true
	}
	s.armFlushTimerLocked(urgent)
}

func (s *SummaryEnrichmentStore) armFlushTimerLocked(urgent bool) {
	now := time.Now()
	delay := s.computeFlushDelayLocked()
	if s.flushTimer != nil {
		if urgent && s.consecutiveFlushErrs == 0 && !s.flushScheduledAt.IsZero() && s.flushScheduledAt.Sub(now) > delay {
			s.flushTimer.Reset(delay)
			s.flushScheduledAt = now.Add(delay)
		}
		return
	}
	expectedPath := s.loadedPath
	if expectedPath == "" {
		expectedPath = s.resolvePathLocked()
	}
	s.flushScheduledAt = now.Add(delay)
	s.flushTimer = time.AfterFunc(delay, func() {
		_ = s.flushIfPathMatches(expectedPath)
	})
}

// Flush immediately persists pending summary enrichments atomically (0600) to disk.
func (s *SummaryEnrichmentStore) Flush() error {
	return s.flushIfPathMatches("")
}

func (s *SummaryEnrichmentStore) flushIfPathMatches(expectedPath string) error {
	s.flushMu.Lock()
	defer s.flushMu.Unlock()

	s.mu.Lock()
	if s.flushTimer != nil {
		s.flushTimer.Stop()
		s.flushTimer = nil
	}
	s.flushScheduledAt = time.Time{}
	if !s.dirty {
		s.mu.Unlock()
		return nil
	}
	currentPath := s.resolvePathLocked()
	if (expectedPath != "" && currentPath != expectedPath) || (s.loadedPath != "" && currentPath != s.loadedPath) {
		// Active data dir changed before the flush ran (e.g. test cleanup switched HOME);
		// drop stale dirty state without writing into the new directory or resurrecting the old one.
		s.dirty = false
		s.urgentFlush = false
		s.mu.Unlock()
		return nil
	}
	path := s.loadedPath
	if path == "" {
		path = currentPath
	}
	ver := s.diskVersion
	if ver > 0 && ver <= s.flushedVer {
		s.dirty = false
		s.urgentFlush = false
		s.mu.Unlock()
		return nil
	}
	s.dirty = false
	s.urgentFlush = false
	snap := summaryEnrichmentDiskSnapshot{
		Version: summaryEnrichmentDiskVersion,
		Entries: make(map[string]SummaryEnrichment, len(s.entries)),
	}
	for k, v := range s.entries {
		snap.Entries[k] = v
	}
	s.mu.Unlock()

	markDirty := func(flushErr error) {
		s.mu.Lock()
		errs := 0
		if s.resolvePathLocked() == path && (s.loadedPath == "" || s.loadedPath == path) {
			s.dirty = true
			s.consecutiveFlushErrs++
			errs = s.consecutiveFlushErrs
			s.armFlushTimerLocked(false)
		}
		s.mu.Unlock()
		if errs == 1 || errs == 5 || (errs > 0 && errs%20 == 0) {
			slog.Warn("[SummaryEnrichment] Failed to persist summary_enrichment.json; backing off retry", "err", flushErr, "consecutiveErrors", errs)
		}
	}

	raw, err := json.Marshal(snap)
	if err != nil {
		markDirty(err)
		return err
	}

	err = writeFileAtomic(path, raw, 0600)
	if err != nil {
		markDirty(err)
		return err
	}
	s.mu.Lock()
	if s.resolvePathLocked() == path && (s.loadedPath == "" || s.loadedPath == path) {
		if ver > s.flushedVer {
			s.flushedVer = ver
		}
		s.lastFlushedAt = time.Now()
		s.consecutiveFlushErrs = 0
	}
	s.mu.Unlock()
	return nil
}

// ResetForTest clears in-memory entries and optionally redirects persistence to a temp file.
func (s *SummaryEnrichmentStore) ResetForTest(customPath string) {
	s.flushMu.Lock()
	defer s.flushMu.Unlock()
	s.flushedVer = 0

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.flushTimer != nil {
		s.flushTimer.Stop()
		s.flushTimer = nil
	}
	s.customPath = customPath
	s.loadedPath = ""
	s.entries = make(map[string]SummaryEnrichment)
	s.version++
	s.diskVersion = 0
	s.dirty = false
	s.urgentFlush = false
	s.flushScheduledAt = time.Time{}
	s.lastFlushedAt = time.Time{}
	s.consecutiveFlushErrs = 0
}

// SetFetchedAtForTest overrides the in-memory FetchedAt timestamp for testing age-based logic.
func (s *SummaryEnrichmentStore) SetFetchedAtForTest(cid string, t time.Time) {
	s.ensureLoaded()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	if entry, ok := s.entries[cid]; ok {
		entry.FetchedAt = t
		entry.UpdatedAtUnix = t.Unix()
		s.entries[cid] = entry
	}
}

// GetKnownStandaloneOrigin returns a copy of the cached BranchOrigin when this cascade was
// previously parsed as a standalone (non-side-question) forked/promoted conversation.
// Standalone promotion is monotonic: even if stepCount/modTime advances and GetFresh misses,
// a standalone conversation must never regress into side-question classification or have its
// title clobbered by a stale parent sideQuestionTitles entry.
func (s *SummaryEnrichmentStore) GetKnownStandaloneOrigin(cid string) (*SideQuestionOrigin, bool) {
	if cid == "" {
		return nil, false
	}
	s.mu.RLock()
	path := s.resolvePathLocked()
	if s.loadedPath == path {
		entry, ok := s.entries[cid]
		s.mu.RUnlock()
		if !ok || entry.BranchOrigin == nil || entry.BranchOrigin.IsSideQuestion {
			return nil, false
		}
		cp := *entry.BranchOrigin
		return &cp, true
	}
	s.mu.RUnlock()

	s.ensureLoaded()
	s.mu.RLock()
	entry, ok := s.entries[cid]
	s.mu.RUnlock()
	if !ok || entry.BranchOrigin == nil || entry.BranchOrigin.IsSideQuestion {
		return nil, false
	}
	cp := *entry.BranchOrigin
	return &cp, true
}

// HasKnownStandaloneOrigin reports whether cid is persisted/cached as a standalone promoted or
// forked conversation (either via a non-side-question BranchOrigin or StandalonePromoted flag).
func (s *SummaryEnrichmentStore) HasKnownStandaloneOrigin(cid string) bool {
	if cid == "" {
		return false
	}
	s.mu.RLock()
	path := s.resolvePathLocked()
	if s.loadedPath == path {
		entry, ok := s.entries[cid]
		s.mu.RUnlock()
		return ok && (entry.StandalonePromoted || (entry.BranchOrigin != nil && !entry.BranchOrigin.IsSideQuestion))
	}
	s.mu.RUnlock()

	s.ensureLoaded()
	s.mu.RLock()
	entry, ok := s.entries[cid]
	s.mu.RUnlock()
	return ok && (entry.StandalonePromoted || (entry.BranchOrigin != nil && !entry.BranchOrigin.IsSideQuestion))
}

// GetFresh returns the cached enrichment if it still matches the live upstream summary's
// (stepCount, lastModifiedTime, rawStatus). Idle entries never expire on a 60s wall clock.
func (s *SummaryEnrichmentStore) GetFresh(cid string, stepCount int, modTime string, rawStatus string) (SummaryEnrichment, bool) {
	if cid == "" {
		return SummaryEnrichment{}, false
	}
	// Fast-path RLock check when already loaded for the current path (zero write-lock contention).
	s.mu.RLock()
	path := s.resolvePathLocked()
	if s.loadedPath == path {
		entry, ok := s.entries[cid]
		s.mu.RUnlock()
		if !ok {
			return SummaryEnrichment{}, false
		}
		return validateSummaryEnrichmentFreshness(entry, stepCount, modTime, rawStatus)
	}
	s.mu.RUnlock()

	s.ensureLoaded()
	s.mu.RLock()
	entry, ok := s.entries[cid]
	s.mu.RUnlock()
	if !ok {
		return SummaryEnrichment{}, false
	}
	return validateSummaryEnrichmentFreshness(entry, stepCount, modTime, rawStatus)
}

func validateSummaryEnrichmentFreshness(entry SummaryEnrichment, stepCount int, modTime string, rawStatus string) (SummaryEnrichment, bool) {

	if rawStatus == "CASCADE_RUN_STATUS_RUNNING" || entry.RawStatus == "CASCADE_RUN_STATUS_RUNNING" {
		if entry.FetchedAt.IsZero() || time.Since(entry.FetchedAt) > summaryEnrichmentRunningTTL {
			return SummaryEnrichment{}, false
		}
		if rawStatus != "" && entry.RawStatus != "" && rawStatus != entry.RawStatus {
			return SummaryEnrichment{}, false
		}
	}

	if stepCount > 0 && entry.StepCount > 0 && entry.StepCount != stepCount {
		return SummaryEnrichment{}, false
	}
	if modTime != "" && entry.LastModifiedTime != "" && entry.LastModifiedTime != modTime {
		return SummaryEnrichment{}, false
	}
	// If entry was recorded without an upstream summary modTime (e.g. from direct trajectory parse),
	// ensure the summary's modTime is not strictly newer than when we fetched the trajectory.
	if modTime != "" && entry.LastModifiedTime == "" {
		if entry.FetchedAt.IsZero() {
			return SummaryEnrichment{}, false
		}
		if mt, err := parseTime(modTime); err == nil && mt.After(entry.FetchedAt.Add(time.Second)) {
			return SummaryEnrichment{}, false
		}
	}
	if rawStatus != "" && entry.RawStatus != "" &&
		rawStatus != "CASCADE_RUN_STATUS_RUNNING" &&
		entry.RawStatus != "CASCADE_RUN_STATUS_RUNNING" &&
		rawStatus != entry.RawStatus {
		// Allow IDLE/COMPLETED/UNSPECIFIED equivalence, reject real transitions.
		if !areEquivalentIdleStatuses(rawStatus, entry.RawStatus) {
			return SummaryEnrichment{}, false
		}
	}
	return entry, true
}

func areEquivalentIdleStatuses(a, b string) bool {
	norm := func(v string) string {
		switch v {
		case "", "CASCADE_RUN_STATUS_IDLE", "CASCADE_RUN_STATUS_COMPLETED", "CASCADE_RUN_STATUS_UNSPECIFIED":
			return "IDLE"
		default:
			return v
		}
	}
	return norm(a) == norm(b)
}

func buildSummaryEnrichment(
	cid string,
	stepCount int,
	modTime string,
	rawStatus string,
	details TrajectoryDetails,
) SummaryEnrichment {
	effectiveSteps := stepCount
	if effectiveSteps <= 0 {
		effectiveSteps = details.TotalSteps
	}
	fallbackTitle := ""
	if details.Title != "" && !isUntitledPlaceholderTitle(details.Title) {
		if clean := SanitizeTitle(details.Title); clean != "" && !isUntitledPlaceholderTitle(clean) {
			fallbackTitle = clean
		}
	}
	hasRunningTasks := len(details.RunningTasks) > 0 && HasActiveNonDaemonTasks(details.RunningTasks)
	needsInput := (details.PendingInteraction != nil && !details.InteractionDismissed) || (details.CanProceed && !details.ProceedDismissed)
	now := time.Now()
	var originCopy *SideQuestionOrigin
	if details.BranchOrigin != nil {
		cp := *details.BranchOrigin
		originCopy = &cp
	}
	standalonePromoted := details.StandalonePromoted || (originCopy != nil && !originCopy.IsSideQuestion)
	return SummaryEnrichment{
		CascadeID:           cid,
		StepCount:           effectiveSteps,
		LastModifiedTime:    modTime,
		RawStatus:           rawStatus,
		DerivedStatus:       details.Status,
		HasError:            details.HasError,
		ErrorMessage:        details.ErrorMessage,
		NeedsInput:          needsInput,
		ActionKind:          resolveActionKindFromDetails(details),
		CanProceed:          details.CanProceed,
		HasPendingInteract:  details.PendingInteraction != nil,
		RunningTaskCount:    len(details.RunningTasks),
		HasRunningTasks:     hasRunningTasks,
		HasRunningSubagents: details.HasRunningSubagents,
		FallbackTitle:       fallbackTitle,
		BranchOrigin:        originCopy,
		StandalonePromoted:  standalonePromoted,
		UpdatedAtUnix:       now.Unix(),
		FetchedAt:           now,
	}
}

// RecordFromDetails upserts the lightweight enrichment derived from TrajectoryDetails and returns
// true ONLY when a list-visible enriched field actually changed (preventing endless changed loops).
func (s *SummaryEnrichmentStore) RecordFromDetails(
	cid string,
	stepCount int,
	modTime string,
	rawStatus string,
	details TrajectoryDetails,
	wasUntitled bool,
) bool {
	if cid == "" {
		return false
	}
	next := buildSummaryEnrichment(cid, stepCount, modTime, rawStatus, details)

	s.ensureLoaded()
	s.mu.Lock()
	s.ensureLoadedLocked()

	prev, existed := s.entries[cid]
	if existed && next.LastModifiedTime == "" && prev.LastModifiedTime != "" && next.StepCount == prev.StepCount {
		next.LastModifiedTime = prev.LastModifiedTime
	}
	if existed && next.RawStatus == "" && prev.RawStatus != "" {
		next.RawStatus = prev.RawStatus
	}

	nextStandalone := next.StandalonePromoted || (next.BranchOrigin != nil && !next.BranchOrigin.IsSideQuestion)
	prevStandalone := existed && (prev.StandalonePromoted || (prev.BranchOrigin != nil && !prev.BranchOrigin.IsSideQuestion))
	becameStandalone := nextStandalone && !prevStandalone
	standaloneChanged := becameStandalone || (existed && nextStandalone != prevStandalone)

	var listChanged bool
	if existed {
		listChanged = !prev.listSignalsEqual(next, wasUntitled)
	} else {
		listChanged = next.hasListVisibleSignal(wasUntitled)
	}
	if standaloneChanged {
		listChanged = true
	}
	// Cloud summaries omit stepCount from upstream JetboxSubscribeToSummaries; once we backfill
	// a non-zero TotalSteps from GetConversationMetadata/GetCascadeTrajectorySteps, surface the change.
	if stepCount == 0 && next.StepCount > 0 && (!existed || prev.StepCount != next.StepCount) {
		listChanged = true
	}

	if existed && !listChanged && !standaloneChanged &&
		prev.StepCount == next.StepCount &&
		prev.LastModifiedTime == next.LastModifiedTime &&
		prev.RawStatus == next.RawStatus {
		// No enrichment field changed; only refresh in-memory freshness timestamp without
		// bumping versions or scheduling a disk rewrite.
		prev.FetchedAt = next.FetchedAt
		s.entries[cid] = prev
		s.mu.Unlock()
		return false
	}

	if len(s.entries) >= maxSummaryEnrichmentEntries {
		if _, exists := s.entries[cid]; !exists {
			s.evictOldestLocked(maxSummaryEnrichmentEntries / 8)
		}
	}
	s.entries[cid] = next
	statusChanged := existed && !areEquivalentIdleStatuses(prev.RawStatus, next.RawStatus)
	if !existed || listChanged || standaloneChanged || statusChanged || prev.StepCount != next.StepCount || prev.LastModifiedTime != next.LastModifiedTime {
		s.version++
		// Steady-state RUNNING step/timestamp churn with no list-visible signal change expires
		// after summaryEnrichmentRunningTTL anyway and is never valid across restarts; keep it
		// in RAM without thrashing full-snapshot disk writes of summary_enrichment.json.
		transientRunningOnly := existed && !listChanged && !standaloneChanged &&
			prev.RawStatus == "CASCADE_RUN_STATUS_RUNNING" &&
			next.RawStatus == "CASCADE_RUN_STATUS_RUNNING"
		if !transientRunningOnly {
			s.diskVersion++
			s.scheduleFlushWithUrgencyLocked(listChanged || standaloneChanged || !existed)
		}
	}
	s.mu.Unlock()
	if standaloneChanged {
		invalidateRawSummaryParsedCache(cid)
	}
	return listChanged
}

func (s *SummaryEnrichmentStore) evictOldestLocked(count int) {
	if count <= 0 || len(s.entries) == 0 {
		return
	}
	type item struct {
		cid string
		ts  int64
	}
	list := make([]item, 0, len(s.entries))
	for cid, entry := range s.entries {
		list = append(list, item{cid: cid, ts: entry.UpdatedAtUnix})
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].ts < list[j].ts
	})
	if count > len(list) {
		count = len(list)
	}
	for i := 0; i < count; i++ {
		delete(s.entries, list[i].cid)
	}
}

// Invalidate removes a cascade's cached enrichment after an explicit mutation or deletion.
func (s *SummaryEnrichmentStore) Invalidate(cid string) {
	_ = s.InvalidateReported(cid)
}

// InvalidateReported removes a cascade's cached enrichment and reports whether an entry existed.
func (s *SummaryEnrichmentStore) InvalidateReported(cid string) bool {
	if cid == "" {
		return false
	}
	s.ensureLoaded()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	if _, ok := s.entries[cid]; ok {
		delete(s.entries, cid)
		s.version++
		s.diskVersion++
		s.scheduleFlushWithUrgencyLocked(true)
		return true
	}
	return false
}

// isSummaryExecutorError reports whether Antigravity's summary metadata explicitly records that
// the latest executor turn terminated with an error (zero-RPC error signal available even for
// unloaded or unread conversations).
func isSummaryExecutorError(s map[string]interface{}) bool {
	if s == nil {
		return false
	}
	term, _ := s["latestExecutorTerminationReason"].(string)
	return term == "EXECUTOR_TERMINATION_REASON_ERROR"
}

// ApplyToSummary injects lightweight persisted enrichment fields into a GetAllCascadeTrajectories item.
func ApplySummaryEnrichmentToMap(s map[string]interface{}, entry SummaryEnrichment, untitledIDs map[string]bool) {
	if s == nil {
		return
	}
	if summaryStepCount(s["stepCount"]) == 0 && entry.StepCount > 0 {
		s["stepCount"] = entry.StepCount
	}
	if untitledIDs[entry.CascadeID] && entry.FallbackTitle != "" && applyFallbackSummaryTitle(s, entry.FallbackTitle) {
		delete(untitledIDs, entry.CascadeID)
	}
	proceedDismissed := entry.CanProceed && IsProceedDismissed(entry.CascadeID, entry.StepCount)
	interactionDismissed := entry.HasPendingInteract && IsInteractionDismissed(entry.CascadeID, entry.StepCount)
	errorDismissed := entry.HasError && IsErrorDismissed(entry.CascadeID, entry.StepCount)
	effectiveNeedsInput := (entry.HasPendingInteract && !interactionDismissed) || (entry.CanProceed && !proceedDismissed)
	if !isSummaryArchived(s) && effectiveNeedsInput {
		s["needsInput"] = true
		if entry.ActionKind != "" {
			s["actionKind"] = entry.ActionKind
		} else if entry.CanProceed && !proceedDismissed && !entry.HasPendingInteract {
			s["actionKind"] = ActionKindProceed
		}
	} else if interactionDismissed || proceedDismissed {
		s["needsInput"] = false
		delete(s, "actionKind")
	}
	if proceedDismissed {
		s["proceedDismissed"] = true
		s["attentionDismissed"] = true
	}
	if interactionDismissed {
		s["interactionDismissed"] = true
		s["attentionDismissed"] = true
	}
	if entry.HasError {
		if errorDismissed {
			s["hasError"] = false
			s["errorDismissed"] = true
			s["attentionDismissed"] = true
			s["status"] = "CASCADE_RUN_STATUS_IDLE"
			s["errorMessage"] = entry.ErrorMessage
		} else {
			s["hasError"] = true
			s["status"] = "CASCADE_RUN_STATUS_ERROR"
			s["errorMessage"] = entry.ErrorMessage
		}
	} else if s["status"] == "CASCADE_RUN_STATUS_ERROR" && !isSummaryExecutorError(s) {
		s["hasError"] = false
		if entry.DerivedStatus != "" {
			s["status"] = entry.DerivedStatus
		}
		delete(s, "errorMessage")
	}
	if entry.RunningTaskCount > 0 {
		s["runningTaskCount"] = entry.RunningTaskCount
		if entry.HasRunningTasks {
			s["hasRunningTasks"] = true
			s["status"] = "CASCADE_RUN_STATUS_RUNNING"
		} else if entry.DerivedStatus != "CASCADE_RUN_STATUS_RUNNING" {
			s["hasRunningTasks"] = false
		}
	} else if entry.DerivedStatus != "CASCADE_RUN_STATUS_RUNNING" {
		s["hasRunningTasks"] = false
	}
	if entry.HasRunningSubagents {
		s["hasRunningSubagents"] = true
		s["status"] = "CASCADE_RUN_STATUS_RUNNING"
	}
	if entry.BranchOrigin != nil {
		effectiveSide := entry.BranchOrigin.IsSideQuestion && !entry.StandalonePromoted && !isExplicitNonSideSummary(s) && !isTrackedStandaloneFork(entry.CascadeID)
		if effectiveSide {
			s["isSideQuestion"] = true
			if entry.BranchOrigin.ParentCascadeID != "" {
				if cur, _ := s["branchParentId"].(string); cur == "" {
					s["branchParentId"] = entry.BranchOrigin.ParentCascadeID
				}
			}
			if entry.BranchOrigin.ParentTitle != "" {
				if cur, _ := s["branchParentTitle"].(string); cur == "" {
					s["branchParentTitle"] = entry.BranchOrigin.ParentTitle
				}
			}
			if entry.BranchOrigin.ForkStepIndex >= 0 {
				s["forkStepIndex"] = entry.BranchOrigin.ForkStepIndex
			}
		} else {
			delete(s, "isSideQuestion")
			if entry.BranchOrigin.ParentCascadeID != "" {
				s["branchParentId"] = entry.BranchOrigin.ParentCascadeID
			}
			if entry.BranchOrigin.ParentTitle != "" {
				s["branchParentTitle"] = entry.BranchOrigin.ParentTitle
			}
			s["forkStepIndex"] = -1
		}
	} else if entry.StandalonePromoted {
		delete(s, "isSideQuestion")
	}
}

// isSummaryLikelyUnread mirrors client unread calculation so background error probing prioritizes
// unread conversations across all folders (preventing unread errored sessions from showing a blue dot).
func isSummaryLikelyUnread(s map[string]interface{}, rawStatus string) bool {
	if s == nil || isSummaryArchived(s) || summaryBool(s, "isSideQuestion") {
		return false
	}
	if rawStatus == "CASCADE_RUN_STATUS_RUNNING" || s["needsInput"] == true || s["hasError"] == true {
		return false
	}
	ann, _ := s["annotations"].(map[string]interface{})
	if ann != nil {
		if marked, _ := ann["markedAsUnread"].(bool); marked {
			return true
		}
	}
	modStr, _ := s["lastModifiedTime"].(string)
	if strings.TrimSpace(modStr) == "" {
		return false
	}
	modTime, err := parseTime(modStr)
	if err != nil {
		return false
	}
	if ann != nil {
		if uvStr, _ := ann["lastUserViewTime"].(string); strings.TrimSpace(uvStr) != "" {
			if uvTime, err := parseTime(uvStr); err == nil {
				return modTime.Truncate(time.Second).After(uvTime)
			}
		}
	}
	// Never viewed on server and has actual steps -> unread
	return summaryStepCount(s["stepCount"]) > 0
}
