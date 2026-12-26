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
	projectActivityFilename   = "project_activity.json"
	maxProjectActivityEntries = 512
)

var (
	projectActivityFlushDelay       = 5 * time.Second
	projectActivityMinFlushInterval = 30 * time.Second
	projectActivityMaxFlushBackoff  = 60 * time.Second
	projectActivitySidecarCacheTTL  = 30 * time.Second
)

type projectActivityDiskSnapshot struct {
	Version         int               `json:"version"`
	ByProjectID     map[string]string `json:"byProjectId,omitempty"`
	ByUnassignedURI map[string]string `json:"byUnassignedUri,omitempty"`
}

// ProjectActivityStore persists each project/workspace's most recent real session timestamp
// (~2 KB on disk) so recently used projects stay near the top of the New Conversation picker
// even after all of their sessions are deleted in Antigravity.
//
// Explicit Antigravity 2.0 projectIds are tracked independently from unassigned legacy URIs
// so sibling projects sharing the same folderUri never bleed timestamps into one another.
type ProjectActivityStore struct {
	mu                   sync.Mutex
	flushMu              sync.Mutex
	customPath           string
	loadedPath           string
	byProjectID          map[string]time.Time
	byUnassignedURI      map[string]time.Time
	topKey               string
	topTime              time.Time
	version              uint64
	flushedVer           uint64
	dirty                bool
	urgentFlush          bool
	flushTimer           *time.Timer
	flushScheduledAt     time.Time
	lastFlushedAt        time.Time
	consecutiveFlushErrs int
	sidecarCacheAt       time.Time
	sidecarCacheGen      uint64
	sidecarCacheIDs      map[string]bool
}

func newProjectActivityStore() *ProjectActivityStore {
	return &ProjectActivityStore{
		byProjectID:     make(map[string]time.Time),
		byUnassignedURI: make(map[string]time.Time),
	}
}

var defaultProjectActivity = newProjectActivityStore()

func (s *ProjectActivityStore) resolvePathLocked() string {
	if s.customPath != "" {
		return s.customPath
	}
	return filepath.Join(config.GetDataDir(), projectActivityFilename)
}

func (s *ProjectActivityStore) ensureLoadedLocked() {
	path := s.resolvePathLocked()
	if s.loadedPath == path {
		return
	}
	if s.flushTimer != nil {
		s.flushTimer.Stop()
		s.flushTimer = nil
	}
	s.loadedPath = path
	s.byProjectID = make(map[string]time.Time)
	s.byUnassignedURI = make(map[string]time.Time)
	s.topKey = ""
	s.topTime = time.Time{}
	s.dirty = false
	s.urgentFlush = false
	s.flushScheduledAt = time.Time{}

	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return
	}
	var snap projectActivityDiskSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		slog.Warn("[Projects] Failed to parse project_activity.json; starting fresh", "err", err)
		return
	}
	for pid, raw := range snap.ByProjectID {
		pid = strings.TrimSpace(pid)
		if pid == "" || pid == "outside-of-project" {
			continue
		}
		if t, err := parseTime(raw); err == nil && !t.IsZero() {
			utc := t.UTC()
			s.byProjectID[pid] = utc
			if utc.After(s.topTime) {
				s.topTime = utc
				s.topKey = "p:" + pid
			}
		}
	}
	for uri, raw := range snap.ByUnassignedURI {
		norm := normalizeURI(uri)
		if norm == "" || isCloudSandboxHomeURI(norm) {
			continue
		}
		if t, err := parseTime(raw); err == nil && !t.IsZero() {
			utc := t.UTC()
			if prev, exists := s.byUnassignedURI[norm]; !exists || utc.After(prev) {
				s.byUnassignedURI[norm] = utc
				if utc.After(s.topTime) {
					s.topTime = utc
					s.topKey = "u:" + norm
				}
			}
		}
	}
}

func (s *ProjectActivityStore) noteLeaderLocked(key string, ts time.Time) bool {
	changedRank := s.topKey != "" && s.topKey != key
	if ts.After(s.topTime) {
		s.topKey = key
		s.topTime = ts
	}
	return changedRank
}

func (s *ProjectActivityStore) computeFlushDelayLocked() time.Duration {
	base := projectActivityFlushDelay
	if base <= 0 {
		base = time.Second
	}
	if s.consecutiveFlushErrs > 0 {
		shift := s.consecutiveFlushErrs
		if shift > 4 {
			shift = 4
		}
		delay := base << shift
		maxBackoff := projectActivityMaxFlushBackoff
		if maxBackoff <= 0 {
			maxBackoff = 60 * time.Second
		}
		if delay > maxBackoff || delay <= 0 {
			delay = maxBackoff
		}
		return delay
	}
	if !s.urgentFlush && !s.lastFlushedAt.IsZero() && projectActivityMinFlushInterval > base {
		if rem := projectActivityMinFlushInterval - time.Since(s.lastFlushedAt); rem > base {
			return rem
		}
	}
	return base
}

func (s *ProjectActivityStore) scheduleFlushLocked() {
	s.scheduleFlushWithUrgencyLocked(true)
}

func (s *ProjectActivityStore) scheduleFlushWithUrgencyLocked(urgent bool) {
	s.dirty = true
	s.version++
	if urgent {
		s.urgentFlush = true
	}
	s.armFlushTimerLocked(urgent)
}

func (s *ProjectActivityStore) armFlushTimerLocked(urgent bool) {
	now := time.Now()
	delay := s.computeFlushDelayLocked()
	if s.flushTimer != nil {
		// If an urgent structural/ranking change arrives while a longer steady-state timer is armed
		// (and we are not in error backoff), shorten the timer back to base debounce.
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

func pruneTimeMapLocked(m map[string]time.Time, limit int) {
	if len(m) <= limit {
		return
	}
	type kv struct {
		k string
		t time.Time
	}
	entries := make([]kv, 0, len(m))
	for k, t := range m {
		entries = append(entries, kv{k: k, t: t})
	}
	sort.Slice(entries, func(i, j int) bool {
		if !entries[i].t.Equal(entries[j].t) {
			return entries[i].t.After(entries[j].t)
		}
		return entries[i].k < entries[j].k
	})
	for _, e := range entries[limit:] {
		delete(m, e.k)
	}
}

// Flush immediately persists pending project activity timestamps atomically (0600) to disk.
func (s *ProjectActivityStore) Flush() error {
	return s.flushIfPathMatches("")
}

func (s *ProjectActivityStore) flushIfPathMatches(expectedPath string) error {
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
		// Active data dir changed before the flush ran (e.g. test cleanup restored HOME);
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
	ver := s.version
	if ver > 0 && ver <= s.flushedVer {
		s.dirty = false
		s.urgentFlush = false
		s.mu.Unlock()
		return nil
	}
	pruneTimeMapLocked(s.byProjectID, maxProjectActivityEntries)
	pruneTimeMapLocked(s.byUnassignedURI, maxProjectActivityEntries)

	snap := projectActivityDiskSnapshot{
		Version:         1,
		ByProjectID:     make(map[string]string, len(s.byProjectID)),
		ByUnassignedURI: make(map[string]string, len(s.byUnassignedURI)),
	}
	for pid, t := range s.byProjectID {
		snap.ByProjectID[pid] = t.UTC().Format(time.RFC3339Nano)
	}
	for uri, t := range s.byUnassignedURI {
		snap.ByUnassignedURI[uri] = t.UTC().Format(time.RFC3339Nano)
	}
	s.dirty = false
	s.urgentFlush = false
	s.mu.Unlock()

	raw, err := json.Marshal(snap)
	if err != nil {
		s.markDirtyOnFlushError(path, err)
		return err
	}
	if err := writeFileAtomic(path, raw, 0600); err != nil {
		s.markDirtyOnFlushError(path, err)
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

func (s *ProjectActivityStore) markDirtyOnFlushError(path string, flushErr error) {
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
		slog.Warn("[Projects] Failed to persist project_activity.json; backing off retry", "err", flushErr, "consecutiveErrors", errs)
	}
}

// ResetForTest clears in-memory state and optionally redirects persistence to customPath.
func (s *ProjectActivityStore) ResetForTest(customPath string) {
	s.flushMu.Lock()
	defer s.flushMu.Unlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.flushTimer != nil {
		s.flushTimer.Stop()
		s.flushTimer = nil
	}
	s.customPath = customPath
	s.loadedPath = ""
	s.byProjectID = make(map[string]time.Time)
	s.byUnassignedURI = make(map[string]time.Time)
	s.topKey = ""
	s.topTime = time.Time{}
	s.version = 0
	s.flushedVer = 0
	s.dirty = false
	s.urgentFlush = false
	s.flushScheduledAt = time.Time{}
	s.lastFlushedAt = time.Time{}
	s.consecutiveFlushErrs = 0
	s.sidecarCacheAt = time.Time{}
	s.sidecarCacheGen = 0
	s.sidecarCacheIDs = nil
}

// RecordProject monotonically advances the last real session timestamp for a projectId
// (or unassigned workspace URIs when projectId is empty). Returns true if any entry advanced.
func (s *ProjectActivityStore) RecordProject(projectID string, workspaceURIs []string, activeTime time.Time) bool {
	if activeTime.IsZero() {
		return false
	}
	ts := activeTime.UTC()
	pid := strings.TrimSpace(projectID)
	if pid == "outside-of-project" {
		pid = ""
	}
	if pid != "" {
		sidecarIDs := fetchSidecarProjectIDs()
		if sidecarIDs[pid] {
			return false
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		s.ensureLoadedLocked()
		if prev, exists := s.byProjectID[pid]; exists && !ts.After(prev) {
			return false
		}
		_, existed := s.byProjectID[pid]
		s.byProjectID[pid] = ts
		urgent := !existed || s.noteLeaderLocked("p:"+pid, ts)
		s.scheduleFlushWithUrgencyLocked(urgent)
		return true
	}

	if len(workspaceURIs) == 0 {
		return false
	}
	var normURIs []string
	seen := make(map[string]bool, len(workspaceURIs))
	for _, raw := range workspaceURIs {
		if isCloudSandboxHomeURI(raw) {
			continue
		}
		norm := normalizeURI(raw)
		if norm == "" || seen[norm] {
			continue
		}
		seen[norm] = true
		normURIs = append(normURIs, norm)
	}
	if len(normURIs) == 0 {
		return false
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	changed := false
	urgent := false
	for _, norm := range normURIs {
		prev, exists := s.byUnassignedURI[norm]
		if exists && !ts.After(prev) {
			continue
		}
		s.byUnassignedURI[norm] = ts
		changed = true
		if !exists || s.noteLeaderLocked("u:"+norm, ts) {
			urgent = true
		}
	}
	if changed {
		s.scheduleFlushWithUrgencyLocked(urgent)
	}
	return changed
}

// RecordStatsBatch monotonically applies aggregated live projectID and unassigned-URI activity maps.
// Sidecar project IDs are excluded. Returns true if any timestamp advanced.
func (s *ProjectActivityStore) RecordStatsBatch(projectIDStats map[string]projectSessionStat, unassignedURIStats map[string]projectSessionStat) bool {
	if len(projectIDStats) == 0 && len(unassignedURIStats) == 0 {
		return false
	}
	sidecarIDs := fetchSidecarProjectIDs()

	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	changed := false
	var addedNew bool
	for rawPID, stat := range projectIDStats {
		if stat.lastActive.IsZero() {
			continue
		}
		pid := strings.TrimSpace(rawPID)
		if pid == "" || pid == "outside-of-project" || sidecarIDs[pid] {
			continue
		}
		ts := stat.lastActive.UTC()
		prev, exists := s.byProjectID[pid]
		if exists && !ts.After(prev) {
			continue
		}
		s.byProjectID[pid] = ts
		changed = true
		if !exists {
			addedNew = true
		}
		_ = s.noteLeaderLocked("p:"+pid, ts)
	}

	for rawURI, stat := range unassignedURIStats {
		if stat.lastActive.IsZero() || isCloudSandboxHomeURI(rawURI) {
			continue
		}
		norm := normalizeURI(rawURI)
		if norm == "" {
			continue
		}
		ts := stat.lastActive.UTC()
		prev, exists := s.byUnassignedURI[norm]
		if exists && !ts.After(prev) {
			continue
		}
		s.byUnassignedURI[norm] = ts
		changed = true
		if !exists {
			addedNew = true
		}
		_ = s.noteLeaderLocked("u:"+norm, ts)
	}

	if changed {
		s.scheduleFlushWithUrgencyLocked(addedNew)
	}
	return changed
}

// extractRealSessionActivity extracts real user conversation project attribution and timestamp
// from a summary item, excluding subagents, sidecar/automation tasks, and pure chats without workspace.
func extractRealSessionActivity(cid string, sum upstreamTrajectorySummaryItem, sidecarIDs map[string]bool) (projectID string, unassignedURIs []string, activeTime time.Time, ok bool) {
	if isUpstreamSummaryItemHidden(cid, sum, false) {
		return "", nil, time.Time{}, false
	}
	isStandalone := strings.TrimSpace(sum.ForkParentConversationID) != "" || isKnownStandaloneCascade(cid)
	if sum.TrajectoryMetadata != nil {
		meta := sum.TrajectoryMetadata
		if !isStandalone && (meta.ParentConversationID != "" ||
			meta.SubagentSpec != nil ||
			isSubagentAgentScriptValue(meta.AgentScript) ||
			meta.NestingDepth > 0 ||
			(meta.RootConversationID != "" && meta.RootConversationID != cid)) {
			return "", nil, time.Time{}, false
		}
		if _, _, isSidecar := extractSidecarSourceInfo(meta.SourceMetadata); isSidecar {
			return "", nil, time.Time{}, false
		}
	}
	pid, movedOutside := effectiveSummaryProjectID(sum)
	if movedOutside {
		return "", nil, time.Time{}, false
	}
	if pid != "" && sidecarIDs[pid] {
		return "", nil, time.Time{}, false
	}
	projectID = pid

	if sum.LastModifiedTime == "" {
		return "", nil, time.Time{}, false
	}
	t, err := parseTime(sum.LastModifiedTime)
	if err != nil || t.IsZero() {
		return "", nil, time.Time{}, false
	}
	activeTime = t.UTC()

	if projectID != "" {
		return projectID, nil, activeTime, true
	}

	var rawURIs []string
	if sum.TrajectoryMetadata != nil && len(sum.TrajectoryMetadata.WorkspaceUris) > 0 {
		rawURIs = sum.TrajectoryMetadata.WorkspaceUris
	} else if len(sum.Workspaces) > 0 {
		rawURIs = make([]string, 0, len(sum.Workspaces))
		for _, w := range sum.Workspaces {
			if w.WorkspaceFolderAbsoluteUri != "" {
				rawURIs = append(rawURIs, w.WorkspaceFolderAbsoluteUri)
			}
		}
	}
	if len(rawURIs) == 0 {
		return "", nil, time.Time{}, false
	}
	seen := make(map[string]bool, len(rawURIs))
	for _, u := range rawURIs {
		if isCloudSandboxHomeURI(u) {
			continue
		}
		norm := normalizeURI(u)
		if norm == "" || seen[norm] {
			continue
		}
		seen[norm] = true
		unassignedURIs = append(unassignedURIs, norm)
	}
	if len(unassignedURIs) == 0 {
		return "", nil, time.Time{}, false
	}
	return "", unassignedURIs, activeTime, true
}

// RecordRawSummaries observes raw JetboxSubscribeToSummaries / trajectory summary entries
// and advances stored timestamps for real user conversations. Returns true if any timestamp advanced.
func (s *ProjectActivityStore) RecordRawSummaries(rawByID map[string]json.RawMessage) bool {
	advanced, _ := s.RecordRawSummariesDetailed(rawByID)
	return advanced
}

// RecordRawSummariesDetailed observes raw summary entries and reports both whether any stored
// timestamp advanced and whether the update introduced a new project/URI or changed the
// most-recently-active project leader (which is the only case where cached project-picker ordering
// needs immediate invalidation).
func (s *ProjectActivityStore) RecordRawSummariesDetailed(rawByID map[string]json.RawMessage) (advanced bool, orderChanged bool) {
	if len(rawByID) == 0 {
		return false, false
	}

	byPID := make(map[string]time.Time)
	byURI := make(map[string]time.Time)

	for cid, raw := range rawByID {
		if len(raw) == 0 {
			continue
		}
		var item upstreamTrajectorySummaryItem
		if err := json.Unmarshal(raw, &item); err != nil {
			continue
		}
		pid, uris, ts, ok := extractRealSessionActivity(cid, item, nil)
		if !ok {
			continue
		}
		if pid != "" {
			if prev, exists := byPID[pid]; !exists || ts.After(prev) {
				byPID[pid] = ts
			}
			continue
		}
		for _, u := range uris {
			if prev, exists := byURI[u]; !exists || ts.After(prev) {
				byURI[u] = ts
			}
		}
	}

	if len(byPID) == 0 && len(byURI) == 0 {
		return false, false
	}

	s.mu.Lock()
	s.ensureLoadedLocked()

	hasAdvancingPID := false
	needSidecarRefresh := false
	now := time.Now()
	cfgGen := currentGeminiCfgCacheGen()
	sidecarCacheFresh := !s.sidecarCacheAt.IsZero() &&
		now.Sub(s.sidecarCacheAt) < projectActivitySidecarCacheTTL &&
		s.sidecarCacheGen == cfgGen

	for pid, ts := range byPID {
		prev, exists := s.byProjectID[pid]
		if exists && !ts.After(prev) {
			continue
		}
		hasAdvancingPID = true
		if !exists || !sidecarCacheFresh {
			needSidecarRefresh = true
			break
		}
	}

	hasAdvancingURI := false
	for uri, ts := range byURI {
		if prev, exists := s.byUnassignedURI[uri]; !exists || ts.After(prev) {
			hasAdvancingURI = true
			break
		}
	}

	if !hasAdvancingPID && !hasAdvancingURI {
		s.mu.Unlock()
		return false, false
	}

	var sidecarIDs map[string]bool
	if hasAdvancingPID {
		if needSidecarRefresh {
			s.mu.Unlock()
			fetchedGen := currentGeminiCfgCacheGen()
			fetched := fetchSidecarProjectIDs()
			s.mu.Lock()
			s.ensureLoadedLocked()
			s.sidecarCacheIDs = fetched
			s.sidecarCacheAt = time.Now()
			s.sidecarCacheGen = fetchedGen
			sidecarIDs = fetched
		} else {
			sidecarIDs = s.sidecarCacheIDs
		}
	}

	var addedNew bool
	for pid, ts := range byPID {
		if sidecarIDs[pid] {
			continue
		}
		prev, exists := s.byProjectID[pid]
		if exists && !ts.After(prev) {
			continue
		}
		s.byProjectID[pid] = ts
		advanced = true
		if !exists {
			addedNew = true
			orderChanged = true
		}
		if s.noteLeaderLocked("p:"+pid, ts) {
			orderChanged = true
		}
	}
	for uri, ts := range byURI {
		prev, exists := s.byUnassignedURI[uri]
		if exists && !ts.After(prev) {
			continue
		}
		s.byUnassignedURI[uri] = ts
		advanced = true
		if !exists {
			addedNew = true
			orderChanged = true
		}
		if s.noteLeaderLocked("u:"+uri, ts) {
			orderChanged = true
		}
	}
	if advanced {
		// Only bypass projectActivityMinFlushInterval for brand-new projects/URIs so even
		// multiple concurrently streaming projects flush project_activity.json at most once
		// per projectActivityMinFlushInterval (30s) in steady state.
		s.scheduleFlushWithUrgencyLocked(addedNew)
	}
	s.mu.Unlock()
	return advanced, orderChanged
}

// overlayCachedProjectActivity monotonically applies fresher in-memory project timestamps
// onto a cloned cached projects slice so routine active-session ticks never require invalidating
// cachedProjectsList or rebuilding the entire project inventory.
func overlayCachedProjectActivity(items []ProjectItem) {
	if len(items) == 0 {
		return
	}
	uriCounts := make(map[string]int, len(items))
	for i := range items {
		if norm := normalizeURI(items[i].URI); norm != "" {
			uriCounts[norm]++
		}
	}
	s := defaultProjectActivity
	s.mu.Lock()
	s.ensureLoadedLocked()
	for i := range items {
		pid := strings.TrimSpace(items[i].ID)
		if pid == "outside-of-project" {
			pid = ""
		}
		norm := normalizeURI(items[i].URI)
		foldUnassigned := norm != "" && uriCounts[norm] == 1
		var latest time.Time
		if pid != "" {
			if t, ok := s.byProjectID[pid]; ok && t.After(latest) {
				latest = t
			}
			if foldUnassigned {
				if t, ok := s.byUnassignedURI[norm]; ok && t.After(latest) {
					latest = t
				}
			}
		} else if norm != "" {
			if t, ok := s.byUnassignedURI[norm]; ok && t.After(latest) {
				latest = t
			}
		}
		if !latest.IsZero() && (items[i].LastActive == nil || latest.After(*items[i].LastActive)) {
			t := latest
			items[i].LastActive = &t
		}
	}
	s.mu.Unlock()
}

// RecordRawSummary observes a single raw trajectory summary entry (e.g. immediately prior to deletion).
func (s *ProjectActivityStore) RecordRawSummary(cid string, raw json.RawMessage) bool {
	if cid == "" || len(raw) == 0 {
		return false
	}
	return s.RecordRawSummaries(map[string]json.RawMessage{cid: raw})
}

// Lookup returns the latest persisted real session timestamp for a project.
// When projectID is non-empty, unassigned URI history is only folded if foldUnassignedURI is true
// (i.e. this project is the sole owner of normURI), preventing cross-project bleed.
func (s *ProjectActivityStore) Lookup(projectID string, normURI string, foldUnassignedURI bool) (time.Time, bool) {
	pid := strings.TrimSpace(projectID)
	if pid == "outside-of-project" {
		pid = ""
	}
	norm := normalizeURI(normURI)

	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()

	var latest time.Time
	if pid != "" {
		if t, ok := s.byProjectID[pid]; ok && t.After(latest) {
			latest = t
		}
		if foldUnassignedURI && norm != "" {
			if t, ok := s.byUnassignedURI[norm]; ok && t.After(latest) {
				latest = t
			}
		}
	} else if norm != "" {
		if t, ok := s.byUnassignedURI[norm]; ok && t.After(latest) {
			latest = t
		}
	}
	if latest.IsZero() {
		return time.Time{}, false
	}
	return latest, true
}
