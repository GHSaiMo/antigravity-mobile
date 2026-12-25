package proxy

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type probeCandidate struct {
	cid         string
	priority    int
	stepCount   int
	modTime     string
	modParsed   time.Time
	rawStatus   string
	wasUntitled bool
}

var (
	trajBgProbeMu           sync.Mutex
	trajBgProbeInFlight     = make(map[string]time.Time)
	trajBgProbeSem          = make(chan struct{}, 3)
	trajBgProbeFastPathWait = 120 * time.Millisecond
)

const (
	trajBgProbeMaxBatch    = 12
	trajBgProbeMaxDrain    = 120
	trajBgProbeThrottleTTL = 1500 * time.Millisecond
)

// probeTrajectoryCandidatesAsync refreshes stale trajectory candidates off the HTTP request
// critical path in deterministic priority order (P1 running -> P2 unread -> P3 plans -> P4 recent),
// recording lightweight results into SummaryEnrichmentStore and firing notifyEnrichedChange ONLY
// when a list-visible signal actually changed.
func (p *Proxy) probeTrajectoryCandidatesAsync(ordered []probeCandidate, port int, token string) (<-chan struct{}, func() map[string]TrajectoryDetails) {
	if p == nil || port <= 0 || len(ordered) == 0 {
		return nil, nil
	}
	now := time.Now()
	var (
		batch    []probeCandidate
		overflow []probeCandidate
	)
	trajBgProbeMu.Lock()
	for cid, ts := range trajBgProbeInFlight {
		if now.Sub(ts) > 10*time.Second {
			delete(trajBgProbeInFlight, cid)
		}
	}
	for _, cand := range ordered {
		if last, busy := trajBgProbeInFlight[cand.cid]; busy && now.Sub(last) < trajBgProbeThrottleTTL {
			continue
		}
		if len(batch) < trajBgProbeMaxBatch {
			trajBgProbeInFlight[cand.cid] = now
			batch = append(batch, cand)
		} else if cand.priority <= 2 && len(overflow) < trajBgProbeMaxDrain {
			// Automatically drain remaining P1 (running) and P2 (unread) candidates in background
			// waves so 50+ unread errored sessions converge without needing another list poll.
			overflow = append(overflow, cand)
		}
	}
	trajBgProbeMu.Unlock()

	if len(batch) == 0 {
		return nil, nil
	}

	done := make(chan struct{})
	var (
		changedMu sync.Mutex
		results   = make(map[string]TrajectoryDetails, len(batch))
	)

	probeOne := func(ctx context.Context, cand probeCandidate) (TrajectoryDetails, bool, bool) {
		select {
		case trajBgProbeSem <- struct{}{}:
			defer func() { <-trajBgProbeSem }()
		case <-ctx.Done():
			return TrajectoryDetails{}, false, false
		}

		raw, err := p.fetchUpstreamTrajectoryWithContext(ctx, cand.cid, port, token)
		trajBgProbeMu.Lock()
		delete(trajBgProbeInFlight, cand.cid)
		trajBgProbeMu.Unlock()
		if err != nil || raw == nil {
			return TrajectoryDetails{}, false, false
		}
		details := p.ParseTrajectoryDetailsCached(raw)
		listChanged := defaultSummaryEnrichment.RecordFromDetails(
			cand.cid,
			cand.stepCount,
			cand.modTime,
			cand.rawStatus,
			details,
			cand.wasUntitled,
		)
		return details, true, listChanged
	}

	safeGo("proxyRPC.bgProbeBatch", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()

		doneClosed := false
		defer func() {
			if !doneClosed {
				close(done)
			}
		}()

		var (
			wg        sync.WaitGroup
			anySignal bool
		)

		for _, cand := range batch {
			c := cand
			wg.Add(1)
			safeGo("proxyRPC.bgProbeOne", func() {
				defer wg.Done()
				details, ok, listChanged := probeOne(ctx, c)
				if !ok {
					return
				}
				changedMu.Lock()
				results[c.cid] = details
				if listChanged {
					anySignal = true
				}
				changedMu.Unlock()
			})
		}

		wg.Wait()
		doneClosed = true
		close(done)
		if anySignal {
			p.notifyEnrichedListChanged()
		}

		// Drain remaining P1/P2 (running/unread) candidates in bounded waves off the hot path.
		if len(overflow) > 0 {
			rem := overflow
			safeGo("proxyRPC.bgProbeOverflow", func() {
				drainCtx, drainCancel := context.WithTimeout(context.Background(), 20*time.Second)
				defer drainCancel()
				for offset := 0; offset < len(rem); offset += trajBgProbeMaxBatch {
					if drainCtx.Err() != nil {
						return
					}
					end := offset + trajBgProbeMaxBatch
					if end > len(rem) {
						end = len(rem)
					}
					var wave []probeCandidate
					waveNow := time.Now()
					trajBgProbeMu.Lock()
					for _, cand := range rem[offset:end] {
						if _, fresh := defaultSummaryEnrichment.GetFresh(cand.cid, cand.stepCount, cand.modTime, cand.rawStatus); fresh {
							continue
						}
						if last, busy := trajBgProbeInFlight[cand.cid]; busy && waveNow.Sub(last) < trajBgProbeThrottleTTL {
							continue
						}
						trajBgProbeInFlight[cand.cid] = waveNow
						wave = append(wave, cand)
					}
					trajBgProbeMu.Unlock()
					if len(wave) == 0 {
						continue
					}
					var (
						wwg      sync.WaitGroup
						wMu      sync.Mutex
						wChanged bool
					)
					for _, cand := range wave {
						c := cand
						wwg.Add(1)
						safeGo("proxyRPC.bgProbeWaveOne", func() {
							defer wwg.Done()
							_, ok, changed := probeOne(drainCtx, c)
							if ok && changed {
								wMu.Lock()
								wChanged = true
								wMu.Unlock()
							}
						})
					}
					wwg.Wait()
					if wChanged {
						p.notifyEnrichedListChanged()
					}
				}
			})
		}
	})

	collect := func() map[string]TrajectoryDetails {
		changedMu.Lock()
		defer changedMu.Unlock()
		out := make(map[string]TrajectoryDetails, len(results))
		for k, v := range results {
			out[k] = v
		}
		return out
	}
	return done, collect
}

func applyFallbackSummaryTitle(s map[string]interface{}, rawTitle string) bool {
	if s == nil || isUntitledPlaceholderTitle(rawTitle) {
		return false
	}
	cleanTitle := SanitizeTitle(rawTitle)
	if cleanTitle == "" || isUntitledPlaceholderTitle(cleanTitle) {
		return false
	}
	ann, _ := s["annotations"].(map[string]interface{})
	if ann == nil {
		ann = make(map[string]interface{})
	}
	ann["title"] = cleanTitle
	s["annotations"] = ann
	s["summary"] = cleanTitle
	return true
}

// compactSummariesForWidget strips bulky step/metadata payloads and archived sessions
// when serving iOS WidgetKit background fetches (30 MB Jetsam memory cap).
func compactSummariesForWidget(summaries map[string]map[string]interface{}) map[string]map[string]interface{} {
	lite := make(map[string]map[string]interface{}, len(summaries))
	keepKeys := [...]string{
		"summary",
		"stepCount",
		"createdTime",
		"lastModifiedTime",
		"status",
		"workspaceName",
		"isScheduledTask",
		"cloud",
		"workspaces",
		"needsInput",
		"hasError",
		"attentionDismissed",
		"errorDismissed",
		"interactionDismissed",
		"proceedDismissed",
		"hasRunningTasks",
		"runningTaskCount",
		"hasRunningSubagents",
		"hasSwarm",
		"swarmWorkingCount",
		"swarmTotalMembers",
		"notFullyIdle",
		"backgroundTaskCount",
		"resolvedStatus",
		"actionKind",
		"isWorking",
		"isUnread",
		"triageBucket",
		"activeTier",
		"queuedCount",
	}
	for id, s := range summaries {
		if s == nil {
			continue
		}
		if ann, ok := s["annotations"].(map[string]interface{}); ok {
			if archived, _ := ann["archived"].(bool); archived {
				continue
			}
		}
		item := make(map[string]interface{}, 10)
		for _, k := range keepKeys {
			if v, exists := s[k]; exists {
				item[k] = v
			}
		}
		if ann, ok := s["annotations"].(map[string]interface{}); ok {
			liteAnn := make(map[string]interface{}, 4)
			for _, ak := range [...]string{"title", "markedAsUnread", "pinned", "muted"} {
				if av, exists := ann[ak]; exists {
					liteAnn[ak] = av
				}
			}
			if len(liteAnn) > 0 {
				item["annotations"] = liteAnn
			}
		}
		lite[id] = item
	}
	return lite
}

// isTrajectorySnapshotFreshForSummary reports whether a cached GetCascadeTrajectory snapshot
// is still consistent with the live summary entry from GetAllCascadeTrajectories.
func isTrajectorySnapshotFreshForSummary(s map[string]interface{}, rawSummaryStatus string, fetchedAt time.Time, data *upstreamTrajectoryResp) bool {
	if data == nil {
		return false
	}
	cachedStatus := data.Status
	if rawSummaryStatus != "" && cachedStatus != "" && rawSummaryStatus != cachedStatus {
		return false
	}
	if rawSummaryStatus == "CASCADE_RUN_STATUS_RUNNING" || cachedStatus == "CASCADE_RUN_STATUS_RUNNING" {
		if time.Since(fetchedAt) > 1500*time.Millisecond {
			return false
		}
	}
	if modStr, ok := s["lastModifiedTime"].(string); ok && modStr != "" {
		if modTime, err := parseTime(modStr); err == nil && modTime.After(fetchedAt) {
			return false
		}
	}
	if summarySteps := summaryStepCount(s["stepCount"]); summarySteps > 0 && len(data.Trajectory.Steps) > 0 && summarySteps != len(data.Trajectory.Steps) {
		return false
	}
	return true
}

func summaryStepCount(v interface{}) int {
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

func extractSummaryParentID(s map[string]interface{}) string {
	if s == nil {
		return ""
	}
	if pid, ok := s["parentConversationId"].(string); ok && strings.TrimSpace(pid) != "" {
		return strings.TrimSpace(pid)
	}
	if meta, ok := s["trajectoryMetadata"].(map[string]interface{}); ok && meta != nil {
		if pid, ok := meta["parentConversationId"].(string); ok && strings.TrimSpace(pid) != "" {
			return strings.TrimSpace(pid)
		}
	}
	return ""
}

func extractSummaryRootID(s map[string]interface{}) string {
	if s == nil {
		return ""
	}
	if rid, ok := s["rootConversationId"].(string); ok && strings.TrimSpace(rid) != "" {
		return strings.TrimSpace(rid)
	}
	if meta, ok := s["trajectoryMetadata"].(map[string]interface{}); ok && meta != nil {
		if rid, ok := meta["rootConversationId"].(string); ok && strings.TrimSpace(rid) != "" {
			return strings.TrimSpace(rid)
		}
	}
	return ""
}

func bumpSummaryLastModifiedTime(s map[string]interface{}, candidate time.Time) {
	if s == nil || candidate.IsZero() {
		return
	}
	if curStr, ok := s["lastModifiedTime"].(string); ok && curStr != "" {
		if curT, err := parseTime(curStr); err == nil && !candidate.After(curT) {
			return
		}
	}
	s["lastModifiedTime"] = candidate.UTC().Format(time.RFC3339Nano)
}

// isSubagentTrajectoryMap checks if a trajectory summary map belongs to an internal subagent.
func isSubagentTrajectoryMap(s map[string]interface{}, id string) bool {
	if s == nil || isSideQuestionTrajectoryMap(s, id) || (id != "" && isKnownStandaloneCascade(id)) {
		return false
	}
	if fp, ok := s["forkParentConversationId"].(string); ok && strings.TrimSpace(fp) != "" {
		return false
	}
	if parent, ok := s["parentConversationId"].(string); ok && strings.TrimSpace(parent) != "" {
		return true
	}
	if depth, ok := s["nestingDepth"].(float64); ok && depth > 0 {
		return true
	}
	if depth, ok := s["nestingDepth"].(int); ok && depth > 0 {
		return true
	}
	meta, ok := s["trajectoryMetadata"].(map[string]interface{})
	if !ok || meta == nil {
		return false
	}

	if parent, ok := meta["parentConversationId"].(string); ok && strings.TrimSpace(parent) != "" {
		return true
	}
	if isFork, ok := meta["isBattleModeFork"].(bool); ok && isFork {
		return true
	}
	if spec, ok := meta["subagentSpec"]; ok && spec != nil {
		return true
	}
	if script, ok := meta["agentScript"]; ok && script != nil {
		return true
	}
	if depth, ok := meta["nestingDepth"].(float64); ok && depth > 0 {
		return true
	}
	if depth, ok := meta["nestingDepth"].(int); ok && depth > 0 {
		return true
	}

	return false
}

const deletedZombieGracePeriod = 10 * time.Second

// filterDeletedZombieSummaries removes in-memory zombie trajectories that upstream
// language_server failed to evict after a partial DeleteCascadeTrajectory (for example
// when desktop Antigravity deletes a conversation and hits "unlinkat brain/<id>: directory
// not empty" after already removing conversations/<id>.db and conversation_summaries.db).
//
// Safety invariants to prevent false positives in tests, non-default app_data_dir setups,
// dual Desktop+CLI installations, or brand-new conversations:
//   - Scans all existing candidate conversations/ directories (e.g. both ~/.gemini/antigravity
//     and ~/.gemini/antigravity-cli) so a session backed by any candidate store is never evicted.
//   - Only activates when at least one entry in summaries is backed by a .db/.pb file in the
//     scanned conversations/ directories, or when a missing entry still has a brain/<id> residue
//     directory there. Local annotations/<id>.pbtxt files are NOT treated as deletion residue on
//     their own because Multigravity itself writes them on rename/pin/star/archive.
//   - Never filters 0-step drafts, currently running sessions, or sessions modified within
//     deletedZombieGracePeriod.
type diskConvIDsCacheEntry struct {
	modNano int64
	at      time.Time
	ids     map[string]struct{}
}

type loadedDiskConvDir struct {
	convDir string
	agDir   string
	ids     map[string]struct{}
}

var (
	diskConvIDsMu    sync.RWMutex
	diskConvIDsCache = make(map[string]diskConvIDsCacheEntry)
)

func loadCachedDiskConvIDs(convDir string) (map[string]struct{}, bool) {
	if strings.TrimSpace(convDir) == "" {
		return nil, false
	}
	cleanDir := filepath.Clean(convDir)
	dirFi, err := os.Stat(cleanDir)
	if err != nil || !dirFi.IsDir() {
		return nil, false
	}
	modNano := dirFi.ModTime().UnixNano()
	now := time.Now()

	diskConvIDsMu.RLock()
	if ent, ok := diskConvIDsCache[cleanDir]; ok && ent.ids != nil && ent.modNano == modNano && now.Sub(ent.at) < 3*time.Second {
		m := ent.ids
		diskConvIDsMu.RUnlock()
		return m, true
	}
	diskConvIDsMu.RUnlock()

	entries, err := os.ReadDir(cleanDir)
	if err != nil {
		return nil, false
	}
	ids := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasSuffix(name, ".db") {
			ids[strings.TrimSuffix(name, ".db")] = struct{}{}
		} else if strings.HasSuffix(name, ".pb") {
			ids[strings.TrimSuffix(name, ".pb")] = struct{}{}
		}
	}

	diskConvIDsMu.Lock()
	if len(diskConvIDsCache) >= 16 {
		for k, v := range diskConvIDsCache {
			if now.Sub(v.at) >= 3*time.Second {
				delete(diskConvIDsCache, k)
			}
		}
		if len(diskConvIDsCache) >= 16 {
			clear(diskConvIDsCache)
		}
	}
	diskConvIDsCache[cleanDir] = diskConvIDsCacheEntry{
		modNano: modNano,
		at:      now,
		ids:     ids,
	}
	diskConvIDsMu.Unlock()
	return ids, true
}

func isCloudSummaryMap(s map[string]interface{}) bool {
	if s == nil {
		return false
	}
	v, _ := s["cloud"].(bool)
	return v
}

func isCloudSandboxHomeURI(raw string) bool {
	u := strings.TrimRight(strings.TrimSpace(raw), "/")
	return u == "file:///home/antigravity" || u == "/home/antigravity"
}

func areAllCloudSandboxHomeURIs(uris []string) bool {
	if len(uris) == 0 {
		return true
	}
	for _, u := range uris {
		if strings.TrimSpace(u) == "" {
			continue
		}
		if !isCloudSandboxHomeURI(u) {
			return false
		}
	}
	return true
}

func invalidateCachedDiskConvIDs(convDir string) {
	diskConvIDsMu.Lock()
	if strings.TrimSpace(convDir) == "" {
		clear(diskConvIDsCache)
	} else {
		delete(diskConvIDsCache, filepath.Clean(convDir))
	}
	diskConvIDsMu.Unlock()
}

func existingAntigravityConvDirs(candidates []string) []string {
	if len(candidates) == 0 {
		return nil
	}
	var out []string
	seen := make(map[string]struct{}, len(candidates))
	for _, base := range candidates {
		if strings.TrimSpace(base) == "" {
			continue
		}
		convDir := filepath.Clean(filepath.Join(base, "conversations"))
		if _, dup := seen[convDir]; dup {
			continue
		}
		if fi, err := os.Stat(convDir); err == nil && fi.IsDir() {
			seen[convDir] = struct{}{}
			out = append(out, convDir)
		}
	}
	return out
}

func loadExistingDiskConvDirs(candidates []string) []loadedDiskConvDir {
	convDirs := existingAntigravityConvDirs(candidates)
	if len(convDirs) == 0 {
		return nil
	}
	loaded := make([]loadedDiskConvDir, 0, len(convDirs))
	for _, convDir := range convDirs {
		if ids, ok := loadCachedDiskConvIDs(convDir); ok {
			loaded = append(loaded, loadedDiskConvDir{
				convDir: convDir,
				agDir:   filepath.Dir(convDir),
				ids:     ids,
			})
		}
	}
	return loaded
}

func diskConvDirsContain(dirs []loadedDiskConvDir, id string) bool {
	for _, d := range dirs {
		if _, ok := d.ids[id]; ok {
			return true
		}
	}
	return false
}

func hasBackingConversationInAnyDir(dirs []loadedDiskConvDir, id string) (bool, string) {
	for _, d := range dirs {
		if hasBackingConversationFileOnDisk(d.convDir, id) {
			return true, d.convDir
		}
	}
	return false, ""
}

func hasBackingConversationFileOnDisk(convDir, id string) bool {
	if convDir == "" || id == "" {
		return false
	}
	if fi, err := os.Stat(filepath.Join(convDir, id+".db")); err == nil && !fi.IsDir() {
		return true
	}
	if fi, err := os.Stat(filepath.Join(convDir, id+".pb")); err == nil && !fi.IsDir() {
		return true
	}
	return false
}

func (p *Proxy) filterDeletedZombieSummaries(summaries map[string]map[string]interface{}) []string {
	if len(summaries) == 0 {
		return nil
	}
	convDirs := existingAntigravityConvDirs(p.antigravityHomeCandidates())
	if len(convDirs) == 0 {
		return nil
	}
	var protectedCloud map[string]map[string]interface{}
	if p != nil {
		for id, s := range summaries {
			if !isCloudSummaryMap(s) && (p.IsCloudCascade(id) || p.IsRemoteControlCascade(id)) {
				if protectedCloud == nil {
					protectedCloud = make(map[string]map[string]interface{})
				}
				protectedCloud[id] = s
				delete(summaries, id)
			}
		}
	}
	removed := filterDeletedZombieSummariesForDirs(summaries, convDirs)
	for id, s := range protectedCloud {
		summaries[id] = s
	}
	return removed
}

func filterDeletedZombieSummaries(summaries map[string]map[string]interface{}) []string {
	convDirs := existingAntigravityConvDirs(antigravityHomeCandidates())
	if len(convDirs) == 0 {
		return nil
	}
	return filterDeletedZombieSummariesForDirs(summaries, convDirs)
}

func filterDeletedZombieSummariesForDir(summaries map[string]map[string]interface{}, convDir string) []string {
	if convDir == "" {
		return nil
	}
	return filterDeletedZombieSummariesForDirs(summaries, []string{convDir})
}

func filterDeletedZombieSummariesForDirs(summaries map[string]map[string]interface{}, convDirs []string) []string {
	if len(summaries) == 0 || len(convDirs) == 0 {
		return nil
	}
	loadedDirs := make([]loadedDiskConvDir, 0, len(convDirs))
	seen := make(map[string]struct{}, len(convDirs))
	for _, convDir := range convDirs {
		if strings.TrimSpace(convDir) == "" {
			continue
		}
		cleanDir := filepath.Clean(convDir)
		if _, dup := seen[cleanDir]; dup {
			continue
		}
		if ids, ok := loadCachedDiskConvIDs(cleanDir); ok {
			seen[cleanDir] = struct{}{}
			loadedDirs = append(loadedDirs, loadedDiskConvDir{
				convDir: cleanDir,
				agDir:   filepath.Dir(cleanDir),
				ids:     ids,
			})
		}
	}
	if len(loadedDirs) == 0 {
		return nil
	}

	matchedOnDisk := false
	for id := range summaries {
		if diskConvDirsContain(loadedDirs, id) {
			matchedOnDisk = true
			break
		}
	}

	now := time.Now()
	var removed []string
	var staleDirs map[string]struct{}
	for id, s := range summaries {
		if isCloudSummaryMap(s) {
			continue
		}
		if diskConvDirsContain(loadedDirs, id) {
			continue
		}
		if !cascadeIDRe.MatchString(id) || s == nil {
			continue
		}
		if summaryStepCount(s["stepCount"]) <= 0 {
			continue
		}
		if status, _ := s["status"].(string); status == "CASCADE_RUN_STATUS_RUNNING" {
			continue
		}

		tsStr, _ := s["lastModifiedTime"].(string)
		if tsStr == "" {
			tsStr, _ = s["createdTime"].(string)
		}
		if tsStr == "" {
			continue
		}
		ts, err := parseTime(tsStr)
		if err != nil || now.Sub(ts) < deletedZombieGracePeriod {
			continue
		}

		// Re-verify directly via os.Stat across all candidate directories before evicting so a
		// warm 3s directory-listing cache (or coarse filesystem mtime granularity) can never
		// false-evict a newly created session.
		if existsNow, hitDir := hasBackingConversationInAnyDir(loadedDirs, id); existsNow {
			if staleDirs == nil {
				staleDirs = make(map[string]struct{})
			}
			staleDirs[hitDir] = struct{}{}
			continue
		}

		if !matchedOnDisk {
			hasBrainResidue := false
			for _, d := range loadedDirs {
				if _, serr := os.Stat(filepath.Join(d.agDir, "brain", id)); serr == nil {
					hasBrainResidue = true
					break
				}
			}
			if !hasBrainResidue {
				continue
			}
		}

		delete(summaries, id)
		removed = append(removed, id)
	}
	for dir := range staleDirs {
		invalidateCachedDiskConvIDs(dir)
	}
	return removed
}

// isGrpcWebFramed checks if data matches gRPC-Web / Connect framed streaming format:
// A sequence of frames where each frame has [1 byte flag][4 bytes big-endian length][payload bytes].
func isGrpcWebFramed(data []byte) bool {
	if len(data) < 5 {
		return false
	}
	idx := 0
	for idx < len(data) {
		if idx+5 > len(data) {
			return false
		}
		flag := data[idx]
		// Valid gRPC-Web flags: 0x00 (data), 0x01 (compressed data), 0x80 (trailers)
		if flag != 0x00 && flag != 0x01 && flag != 0x80 {
			return false
		}
		rawLen := binary.BigEndian.Uint32(data[idx+1 : idx+5])
		if uint64(rawLen) > uint64(len(data)-idx-5) {
			return false
		}
		idx += 5 + int(rawLen)
	}
	return idx == len(data)
}

var (
	fileTypePrefixBytes    = []byte(`"FILE_TYPE_`)
	fileTypeDirSuffix      = []byte(`DIRECTORY"`)
	fileTypeFileSuffix     = []byte(`FILE"`)
	fileTypeSymlinkSuffix  = []byte(`SYMLINK"`)
	fileTypeUnspecifiedSuf = []byte(`UNSPECIFIED"`)
)

// replaceFileTypeEnums replaces all four proto FILE_TYPE_* JSON enum strings with their
// numeric values in a single linear pass and at most one allocation.
func replaceFileTypeEnums(body []byte) []byte {
	idx := bytes.Index(body, fileTypePrefixBytes)
	if idx < 0 {
		return body
	}
	out := make([]byte, 0, len(body))
	pos := 0
	for {
		out = append(out, body[pos:pos+idx]...)
		start := pos + idx
		rest := body[start+len(fileTypePrefixBytes):]
		switch {
		case bytes.HasPrefix(rest, fileTypeDirSuffix):
			out = append(out, '2')
			pos = start + len(fileTypePrefixBytes) + len(fileTypeDirSuffix)
		case bytes.HasPrefix(rest, fileTypeFileSuffix):
			out = append(out, '1')
			pos = start + len(fileTypePrefixBytes) + len(fileTypeFileSuffix)
		case bytes.HasPrefix(rest, fileTypeSymlinkSuffix):
			out = append(out, '3')
			pos = start + len(fileTypePrefixBytes) + len(fileTypeSymlinkSuffix)
		case bytes.HasPrefix(rest, fileTypeUnspecifiedSuf):
			out = append(out, '0')
			pos = start + len(fileTypePrefixBytes) + len(fileTypeUnspecifiedSuf)
		default:
			out = append(out, fileTypePrefixBytes...)
			pos = start + len(fileTypePrefixBytes)
		}
		idx = bytes.Index(body[pos:], fileTypePrefixBytes)
		if idx < 0 {
			out = append(out, body[pos:]...)
			return out
		}
	}
}

// normalizeFileTypes transforms proto enum string values ("FILE_TYPE_DIRECTORY", etc.)
// into numeric enum values (2, 1, 3, 0) expected by the ConnectRPC client in main.js.
// It supports both raw JSON and gRPC-Web / Connect enveloped streams, adjusting
// the 4-byte big-endian frame lengths to prevent "protocol error: incomplete envelope".
func normalizeFileTypes(body []byte) []byte {
	if !bytes.Contains(body, []byte("FILE_TYPE_")) {
		return body
	}
	if !isGrpcWebFramed(body) {
		return replaceFileTypeEnums(body)
	}

	var out bytes.Buffer
	idx := 0
	for idx < len(body) {
		flag := body[idx]
		rawLen := binary.BigEndian.Uint32(body[idx+1 : idx+5])
		if uint64(rawLen) > uint64(len(body)-idx-5) {
			return body
		}
		msgLen := int(rawLen)
		payload := body[idx+5 : idx+5+msgLen]

		if flag == 0x00 || flag == 0x01 {
			normPayload := replaceFileTypeEnums(payload)
			out.WriteByte(flag)
			var lenBuf [4]byte
			binary.BigEndian.PutUint32(lenBuf[:], uint32(len(normPayload)))
			out.Write(lenBuf[:])
			out.Write(normPayload)
		} else {
			out.WriteByte(flag)
			var lenBuf [4]byte
			binary.BigEndian.PutUint32(lenBuf[:], uint32(len(payload)))
			out.Write(lenBuf[:])
			out.Write(payload)
		}
		idx += 5 + msgLen
	}
	return out.Bytes()
}

// isReadOnlyRPC reports whether an RPC path is a read-only query that cannot mutate the cascade list.
func isReadOnlyRPC(path string) bool {
	name := path[strings.LastIndex(path, "/")+1:]
	for _, prefix := range [...]string{
		"Get", "List", "Read", "Search", "Stat", "Find", "Retrieve",
		"Check", "Query", "Stream", "JetboxSubscribe",
	} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return name == "LoadTrajectory"
}
