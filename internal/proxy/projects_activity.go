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
	projectActivityFlushDelay = 1 * time.Second
	maxProjectActivityEntries = 512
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
	mu              sync.Mutex
	flushMu         sync.Mutex
	customPath      string
	loadedPath      string
	byProjectID     map[string]time.Time
	byUnassignedURI map[string]time.Time
	dirty           bool
	flushTimer      *time.Timer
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
	s.dirty = false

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
			s.byProjectID[pid] = t.UTC()
		}
	}
	for uri, raw := range snap.ByUnassignedURI {
		norm := normalizeURI(uri)
		if norm == "" || isCloudSandboxHomeURI(norm) {
			continue
		}
		if t, err := parseTime(raw); err == nil && !t.IsZero() {
			if prev, exists := s.byUnassignedURI[norm]; !exists || t.After(prev) {
				s.byUnassignedURI[norm] = t.UTC()
			}
		}
	}
}

func (s *ProjectActivityStore) scheduleFlushLocked() {
	s.dirty = true
	if s.flushTimer != nil {
		return
	}
	expectedPath := s.loadedPath
	if expectedPath == "" {
		expectedPath = s.resolvePathLocked()
	}
	s.flushTimer = time.AfterFunc(projectActivityFlushDelay, func() {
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
	if !s.dirty {
		s.mu.Unlock()
		return nil
	}
	currentPath := s.resolvePathLocked()
	if (expectedPath != "" && currentPath != expectedPath) || (s.loadedPath != "" && currentPath != s.loadedPath) {
		// Active data dir changed before the flush ran (e.g. test cleanup restored HOME);
		// drop stale dirty state without writing into the new directory or resurrecting the old one.
		s.dirty = false
		s.mu.Unlock()
		return nil
	}
	path := s.loadedPath
	if path == "" {
		path = currentPath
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
	s.mu.Unlock()

	raw, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		s.markDirtyOnFlushError(path)
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		s.markDirtyOnFlushError(path)
		return err
	}
	tmpFile, err := os.CreateTemp(dir, ".project_activity.*.tmp")
	if err != nil {
		s.markDirtyOnFlushError(path)
		return err
	}
	tmpPath := tmpFile.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmpFile.Write(raw); err != nil {
		_ = tmpFile.Close()
		s.markDirtyOnFlushError(path)
		return err
	}
	if err := tmpFile.Close(); err != nil {
		s.markDirtyOnFlushError(path)
		return err
	}
	_ = os.Chmod(tmpPath, 0600)
	if err := os.Rename(tmpPath, path); err != nil {
		s.markDirtyOnFlushError(path)
		return err
	}
	cleanupTmp = false
	return nil
}

func (s *ProjectActivityStore) markDirtyOnFlushError(path string) {
	s.mu.Lock()
	if s.resolvePathLocked() == path {
		s.dirty = true
	}
	s.mu.Unlock()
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
	s.dirty = false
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
		s.byProjectID[pid] = ts
		s.scheduleFlushLocked()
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
	for _, norm := range normURIs {
		if prev, exists := s.byUnassignedURI[norm]; exists && !ts.After(prev) {
			continue
		}
		s.byUnassignedURI[norm] = ts
		changed = true
	}
	if changed {
		s.scheduleFlushLocked()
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

	for rawPID, stat := range projectIDStats {
		if stat.lastActive.IsZero() {
			continue
		}
		pid := strings.TrimSpace(rawPID)
		if pid == "" || pid == "outside-of-project" || sidecarIDs[pid] {
			continue
		}
		ts := stat.lastActive.UTC()
		if prev, exists := s.byProjectID[pid]; exists && !ts.After(prev) {
			continue
		}
		s.byProjectID[pid] = ts
		changed = true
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
		if prev, exists := s.byUnassignedURI[norm]; exists && !ts.After(prev) {
			continue
		}
		s.byUnassignedURI[norm] = ts
		changed = true
	}

	if changed {
		s.scheduleFlushLocked()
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
	if len(rawByID) == 0 {
		return false
	}
	sidecarIDs := fetchSidecarProjectIDs()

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
		pid, uris, ts, ok := extractRealSessionActivity(cid, item, sidecarIDs)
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
		return false
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	changed := false

	for pid, ts := range byPID {
		if prev, exists := s.byProjectID[pid]; exists && !ts.After(prev) {
			continue
		}
		s.byProjectID[pid] = ts
		changed = true
	}
	for uri, ts := range byURI {
		if prev, exists := s.byUnassignedURI[uri]; exists && !ts.After(prev) {
			continue
		}
		s.byUnassignedURI[uri] = ts
		changed = true
	}
	if changed {
		s.scheduleFlushLocked()
	}
	return changed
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
