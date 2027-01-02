package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// allTrajectoriesTTL bounds how stale a shared GetAllCascadeTrajectories snapshot may be.
// The Watcher (1.5-3.5s), every client list poll (4-10s per device) and several one-off
// lookups all need the same list; sharing one upstream call per TTL window keeps the
// language_server (and our JSON decoding) from being hit once per consumer.
var allTrajectoriesTTL = time.Second

// summariesHubReconcileInterval bounds how often a full GetAllCascadeTrajectories RPC runs
// for reconciliation while JetboxSubscribeToSummaries is actively streaming live deltas.
// Explicit mutations (invalidateAllTrajectories / MarkCascadeMutated) always reconcile immediately.
var summariesHubReconcileInterval = 20 * time.Second

// sideQuestionReconcileInterval tightens reconciliation while an active /btw side question is
// running locally, because upstream JetboxSubscribeToSummaries intentionally omits SIDE_QUESTION frames.
var sideQuestionReconcileInterval = 1500 * time.Millisecond

// maxAllTrajectoriesBody caps the upstream list response we are willing to buffer.
var maxAllTrajectoriesBody int64 = 128 * 1024 * 1024

// allTrajectoriesParsed holds pre-decoded lightweight indices over a GetAllCascadeTrajectories
// response so stream change detection, subagent live lookups, and events list hashing never
// repeatedly json.Unmarshal megabytes of raw list JSON on hot paths.
type allTrajectoriesParsed struct {
	sortedIDs        []string
	sigByID          map[string]uint64
	liveByID         map[string]subagentLive
	childrenByParent map[string][]string
}

func subagentLiveParentKey(id string, l subagentLive) string {
	if l.Parent != "" && l.Parent != id {
		return l.Parent
	}
	if l.Root != "" && l.Root != id {
		return l.Root
	}
	return ""
}

// cachedRawSummary stores the immutable decoded raw summary map and pre-extracted hot fields
// keyed by (id, rawHash) so computeGatewaySummary, FetchWatcherCascadeSnapshot, and
// enrichRawTrajectoriesEntries perform O(|delta|) JSON decodes instead of re-parsing 500+ entries.
type cachedRawSummary struct {
	rawHash             uint64
	data                map[string]interface{}
	status              string
	stepCount           int
	busy                bool
	modTime             time.Time
	hasTitle            bool
	hasAnnTitle         bool
	archived            bool
	isSubagent             bool
	isSideQuestion         bool
	isHiddenAlways         bool
	isDefaultCLISession    bool
	isInteractivelyResumed bool
	annProjectID           string
	metaProjectID          string
	parentID               string
	rootID                 string
	permissionPreset       string
	sideChildIDs           []string
	sideTitles             map[string]string
}

const maxRawSummaryParsedCacheEntries = 4096

var (
	rawSummaryParsedMu    sync.RWMutex
	rawSummaryParsedCache = make(map[string]*cachedRawSummary)
)

func hashRawSummaryBytes(raw json.RawMessage) uint64 {
	h := fnv.New64a()
	_, _ = h.Write(raw)
	return h.Sum64()
}

func decodeSingleRawSummary(id string, raw json.RawMessage, rawHash uint64) *cachedRawSummary {
	var m map[string]interface{}
	if err := json.Unmarshal(raw, &m); err != nil || m == nil {
		return nil
	}
	cs := &cachedRawSummary{
		rawHash:                rawHash,
		data:                   m,
		isSubagent:             isSubagentTrajectoryMap(m, id),
		isSideQuestion:         isSideQuestionTrajectoryMap(m, id),
		isHiddenAlways:         isHiddenConversationMap(m, id),
		isDefaultCLISession:    isDefaultCLISessionMap(m, id),
		isInteractivelyResumed: isSummaryInteractivelyResumed(m),
		annProjectID:           summaryAnnotationProjectID(m),
		metaProjectID:          summaryMetaProjectID(m),
		parentID:               extractSummaryParentID(m),
		rootID:                 extractSummaryRootID(m),
		archived:               isSummaryArchived(m),
		stepCount:              summaryStepCount(m["stepCount"]),
	}
	if st, ok := m["status"].(string); ok {
		cs.status = st
	}
	if waitingSteps, _ := m["waitingSteps"].([]interface{}); len(waitingSteps) > 0 || summaryHasPendingAsyncWork(m) {
		cs.busy = true
	}
	if mt := parseSummaryModTime(m); !mt.IsZero() {
		cs.modTime = mt
	}
	if ann, ok := m["annotations"].(map[string]interface{}); ok && ann != nil {
		if t, ok := ann["title"].(string); ok && strings.TrimSpace(t) != "" && t != "未命名会话" {
			cs.hasTitle = true
			cs.hasAnnTitle = true
		}
		if preset, ok := ann["permissionPreset"].(string); ok {
			cs.permissionPreset = strings.TrimSpace(preset)
		}
		if rawIDs, ok := ann["sideQuestionCascadeIds"].([]interface{}); ok && len(rawIDs) > 0 {
			cs.sideChildIDs = make([]string, 0, len(rawIDs))
			for _, rawID := range rawIDs {
				if sid, ok := rawID.(string); ok && strings.TrimSpace(sid) != "" {
					cs.sideChildIDs = append(cs.sideChildIDs, strings.TrimSpace(sid))
				}
			}
		}
		if rawTitles, ok := ann["sideQuestionTitles"].(map[string]interface{}); ok && len(rawTitles) > 0 {
			cs.sideTitles = make(map[string]string, len(rawTitles))
			for sid, rawTitle := range rawTitles {
				if t, ok := rawTitle.(string); ok && strings.TrimSpace(t) != "" {
					cs.sideTitles[sid] = strings.TrimSpace(t)
				}
			}
		}
	}
	if !cs.hasTitle {
		if sm, ok := m["summary"].(string); ok && strings.TrimSpace(sm) != "" && sm != "未命名会话" {
			cs.hasTitle = true
		}
	}
	return cs
}

func decodeRawSummariesCached(entries map[string]json.RawMessage, sigByID map[string]uint64) map[string]*cachedRawSummary {
	out := make(map[string]*cachedRawSummary, len(entries))
	if len(entries) == 0 {
		return out
	}
	type missItem struct {
		id      string
		raw     json.RawMessage
		rawHash uint64
	}
	var misses []missItem

	rawSummaryParsedMu.RLock()
	for id, raw := range entries {
		if len(raw) == 0 {
			continue
		}
		var h uint64
		if sigByID != nil {
			h = sigByID[id]
		}
		if h == 0 {
			h = hashRawSummaryBytes(raw)
		}
		if cached, ok := rawSummaryParsedCache[id]; ok && cached != nil && cached.rawHash == h {
			out[id] = cached
		} else {
			misses = append(misses, missItem{id: id, raw: raw, rawHash: h})
		}
	}
	rawSummaryParsedMu.RUnlock()

	if len(misses) == 0 {
		return out
	}

	decoded := make([]*cachedRawSummary, len(misses))
	for i, m := range misses {
		if cs := decodeSingleRawSummary(m.id, m.raw, m.rawHash); cs != nil {
			decoded[i] = cs
			out[m.id] = cs
		}
	}

	rawSummaryParsedMu.Lock()
	if len(rawSummaryParsedCache)+len(misses) >= maxRawSummaryParsedCacheEntries {
		evictTarget := len(rawSummaryParsedCache) / 2
		evicted := 0
		for k := range rawSummaryParsedCache {
			delete(rawSummaryParsedCache, k)
			evicted++
			if evicted >= evictTarget {
				break
			}
		}
	}
	for i, m := range misses {
		if decoded[i] != nil {
			rawSummaryParsedCache[m.id] = decoded[i]
		}
	}
	rawSummaryParsedMu.Unlock()
	return out
}

func shallowCopySummaryMap(src map[string]interface{}) map[string]interface{} {
	if src == nil {
		return nil
	}
	cp := make(map[string]interface{}, len(src)+4)
	for k, v := range src {
		cp[k] = v
	}
	return cp
}

func parseSingleSummaryEntry(entry json.RawMessage) (uint64, subagentLive, bool) {
	h := fnv.New64a()
	_, _ = h.Write(entry)
	sig := h.Sum64()

	var s struct {
		Status               string            `json:"status"`
		StepCount            int               `json:"stepCount"`
		WaitingSteps         []json.RawMessage `json:"waitingSteps"`
		Summary              string            `json:"summary"`
		CreatedTime          string            `json:"createdTime"`
		LastModifiedTime     string            `json:"lastModifiedTime"`
		TrajectoryType           string            `json:"trajectoryType"`
		IsSideQuestion           bool              `json:"isSideQuestion"`
		ForkParentConversationID string            `json:"forkParentConversationId"`
		ParentConversationID     string            `json:"parentConversationId"`
		RootConversationID       string            `json:"rootConversationId"`
		TrajectoryMetadata   struct {
			ParentConversationID string `json:"parentConversationId"`
			RootConversationID   string `json:"rootConversationId"`
			CreatedAt            string `json:"createdAt"`
			TrajectoryType       string `json:"trajectoryType"`
			IsBattleModeFork     bool   `json:"isBattleModeFork"`
			SubagentSpec         *struct {
				TypeName string `json:"typeName"`
				Role     string `json:"role"`
			} `json:"subagentSpec"`
		} `json:"trajectoryMetadata"`
	}
	if json.Unmarshal(entry, &s) == nil {
		parent := strings.TrimSpace(s.TrajectoryMetadata.ParentConversationID)
		if parent == "" {
			parent = strings.TrimSpace(s.ParentConversationID)
		}
		root := strings.TrimSpace(s.TrajectoryMetadata.RootConversationID)
		if root == "" {
			root = strings.TrimSpace(s.RootConversationID)
		}
		createdTime := strings.TrimSpace(s.CreatedTime)
		if createdTime == "" {
			createdTime = strings.TrimSpace(s.TrajectoryMetadata.CreatedAt)
		}
		lastModified := parseTimestampBestEffort(s.LastModifiedTime)
		if lastModified.IsZero() && createdTime != "" {
			lastModified = parseTimestampBestEffort(createdTime)
		}
		typeName := ""
		role := ""
		if s.TrajectoryMetadata.SubagentSpec != nil {
			typeName = strings.TrimSpace(s.TrajectoryMetadata.SubagentSpec.TypeName)
			role = strings.TrimSpace(s.TrajectoryMetadata.SubagentSpec.Role)
		}
		isSideQ := s.IsSideQuestion ||
			s.TrajectoryType == "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION" ||
			s.TrajectoryMetadata.TrajectoryType == "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION"
		return sig, subagentLive{
			Status:         s.Status,
			StepCount:      s.StepCount,
			WaitingSteps:   len(s.WaitingSteps),
			Title:          s.Summary,
			Parent:         parent,
			Root:           root,
			TypeName:       typeName,
			Role:           role,
			CreatedTime:    createdTime,
			LastModified:     lastModified,
			IsSideQuestion:   isSideQ,
			IsBattleFork:     s.TrajectoryMetadata.IsBattleModeFork,
			IsStandaloneFork: strings.TrimSpace(s.ForkParentConversationID) != "",
		}, true
	}
	return sig, subagentLive{}, false
}

func parseAllTrajectoriesWithEntries(raw []byte) (map[string]json.RawMessage, *allTrajectoriesParsed) {
	var env struct {
		TrajectorySummaries map[string]json.RawMessage `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, nil
	}
	entries := env.TrajectorySummaries
	if entries == nil {
		entries = make(map[string]json.RawMessage)
	}
	return entries, buildTrajectoriesIndexFromMap(entries)
}

func parseAllTrajectoriesIndex(raw []byte) *allTrajectoriesParsed {
	_, parsed := parseAllTrajectoriesWithEntries(raw)
	return parsed
}

// cloneWithDelta produces a new immutable *allTrajectoriesParsed by applying O(|delta|) pre-parsed
// updates and removals without re-hashing or re-unmarshaling unchanged entries, and COW-updates
// childrenByParent only for parents whose child edge set changed.
func (idx *allTrajectoriesParsed) cloneWithDelta(
	deltaSigs map[string]uint64,
	deltaLive map[string]subagentLive,
	hasLive map[string]bool,
	removed []string,
) *allTrajectoriesParsed {
	if idx == nil {
		return &allTrajectoriesParsed{
			sortedIDs:        []string{},
			sigByID:          make(map[string]uint64),
			liveByID:         make(map[string]subagentLive),
			childrenByParent: make(map[string][]string),
		}
	}
	newCap := len(idx.sigByID) + len(deltaSigs)
	sigByID := make(map[string]uint64, newCap)
	for k, v := range idx.sigByID {
		sigByID[k] = v
	}
	liveByID := make(map[string]subagentLive, len(idx.liveByID)+len(deltaLive))
	for k, v := range idx.liveByID {
		liveByID[k] = v
	}

	var affectedParents map[string]struct{}
	markParent := func(pid string) {
		if pid == "" {
			return
		}
		if affectedParents == nil {
			affectedParents = make(map[string]struct{}, 4)
		}
		affectedParents[pid] = struct{}{}
	}

	idsChanged := false
	for _, id := range removed {
		if old, existed := liveByID[id]; existed {
			markParent(subagentLiveParentKey(id, old))
		}
		if _, existed := sigByID[id]; existed {
			delete(sigByID, id)
			delete(liveByID, id)
			idsChanged = true
		}
	}
	for id, sig := range deltaSigs {
		if _, existed := sigByID[id]; !existed {
			idsChanged = true
		}
		oldParent := ""
		if old, existed := liveByID[id]; existed {
			oldParent = subagentLiveParentKey(id, old)
		}
		newParent := ""
		sigByID[id] = sig
		if hasLive[id] {
			nl := deltaLive[id]
			liveByID[id] = nl
			newParent = subagentLiveParentKey(id, nl)
		} else {
			delete(liveByID, id)
		}
		if oldParent != newParent {
			markParent(oldParent)
			markParent(newParent)
		}
	}

	childrenByParent := idx.childrenByParent
	if len(affectedParents) > 0 {
		nextChildren := make(map[string][]string, len(idx.childrenByParent)+len(affectedParents))
		for pid, kids := range idx.childrenByParent {
			if _, dirty := affectedParents[pid]; !dirty {
				nextChildren[pid] = kids
			}
		}
		// Rebuild only the affected parents from existing unchanged kids + delta changes.
		removedSet := make(map[string]struct{}, len(removed))
		for _, id := range removed {
			removedSet[id] = struct{}{}
		}
		for pid := range affectedParents {
			var rebuilt []string
			seen := make(map[string]struct{})
			for _, oldKid := range idx.childrenByParent[pid] {
				if _, isRem := removedSet[oldKid]; isRem {
					continue
				}
				if _, inDelta := deltaSigs[oldKid]; inDelta {
					continue
				}
				if _, dup := seen[oldKid]; !dup {
					seen[oldKid] = struct{}{}
					rebuilt = append(rebuilt, oldKid)
				}
			}
			for id := range deltaSigs {
				if hasLive[id] && subagentLiveParentKey(id, deltaLive[id]) == pid {
					if _, dup := seen[id]; !dup {
						seen[id] = struct{}{}
						rebuilt = append(rebuilt, id)
					}
				}
			}
			if len(rebuilt) > 0 {
				nextChildren[pid] = rebuilt[:len(rebuilt):len(rebuilt)]
			}
		}
		childrenByParent = nextChildren
	}

	var sortedIDs []string
	if !idsChanged {
		sortedIDs = idx.sortedIDs
	} else {
		sortedIDs = make([]string, 0, len(sigByID))
		for id := range sigByID {
			sortedIDs = append(sortedIDs, id)
		}
		sort.Strings(sortedIDs)
	}
	return &allTrajectoriesParsed{
		sortedIDs:        sortedIDs,
		sigByID:          sigByID,
		liveByID:         liveByID,
		childrenByParent: childrenByParent,
	}
}

func marshalTrajectorySummariesMap(entries map[string]json.RawMessage, sortedIDs []string) []byte {
	total := 32
	for id, raw := range entries {
		total += len(id) + len(raw) + 6
	}
	var buf bytes.Buffer
	buf.Grow(total)
	buf.WriteString(`{"trajectorySummaries":{`)
	first := true
	if len(sortedIDs) > 0 {
		for _, id := range sortedIDs {
			raw, ok := entries[id]
			if !ok || len(raw) == 0 {
				continue
			}
			if !first {
				buf.WriteByte(',')
			}
			first = false
			buf.WriteString(strconv.Quote(id))
			buf.WriteByte(':')
			buf.Write(raw)
		}
	} else {
		for id, raw := range entries {
			if len(raw) == 0 {
				continue
			}
			if !first {
				buf.WriteByte(',')
			}
			first = false
			buf.WriteString(strconv.Quote(id))
			buf.WriteByte(':')
			buf.Write(raw)
		}
	}
	buf.WriteString(`}}`)
	out := make([]byte, buf.Len())
	copy(out, buf.Bytes())
	return out
}

func (idx *allTrajectoriesParsed) computeListSignature() (uint64, bool) {
	if idx == nil {
		return 0, false
	}
	var buf [8]byte
	h := fnv.New64a()
	for _, id := range idx.sortedIDs {
		if IsCascadeDeletedOrEvicted(id) {
			continue
		}
		_, _ = h.Write([]byte(id))
		_, _ = h.Write([]byte{0})
		sig := idx.sigByID[id]
		buf[0] = byte(sig >> 56)
		buf[1] = byte(sig >> 48)
		buf[2] = byte(sig >> 40)
		buf[3] = byte(sig >> 32)
		buf[4] = byte(sig >> 24)
		buf[5] = byte(sig >> 16)
		buf[6] = byte(sig >> 8)
		buf[7] = byte(sig)
		_, _ = h.Write(buf[:])
		_, _ = h.Write([]byte{1})
	}
	return h.Sum64(), true
}

type allTrajectoriesFlight struct {
	done      chan struct{}
	port      int
	token     string
	resultGen uint64
	cached    bool
	entries   map[string]json.RawMessage
	body      []byte
	parsed    *allTrajectoriesParsed
	err       error
}

// allTrajectoriesSnapshot caches the raw (already gunzipped) GetAllCascadeTrajectories
// response body for the active upstream, with single-flight de-duplication.
// The zero value is ready to use. Cached bytes are shared and must be treated as read-only.
type allTrajectoriesSnapshot struct {
	mu                    sync.Mutex
	port                  int
	token                 string
	fetchedAt             time.Time
	entries               map[string]json.RawMessage
	body                  []byte // lazily encoded when nil and entries != nil
	parsed                *allTrajectoriesParsed
	flight                *allTrajectoriesFlight
	gen                   uint64 // bumped on any cache mutation (invalidate or reactive update)
	invalGen              uint64 // bumped only by explicit invalidateAllTrajectories
	lastFullReconcileAt   time.Time
	lastFullReconcilePort int
	forceFullReconcile    bool
	liveHealCooldownAt    map[string]time.Time
}

// fetchAllTrajectoriesRaw returns the raw `{}`-request GetAllCascadeTrajectories body,
// served from a shared snapshot no older than allTrajectoriesTTL.
func (p *Proxy) fetchAllTrajectoriesRaw(ctx context.Context, port int, token string) ([]byte, error) {
	return p.fetchAllTrajectoriesRawMaxAge(ctx, port, token, allTrajectoriesTTL)
}

func (p *Proxy) fetchAllTrajectoriesIndex(ctx context.Context, port int, token string) (*allTrajectoriesParsed, error) {
	_, idx, err := p.fetchAllTrajectoriesMaxAgeOpts(ctx, port, token, allTrajectoriesTTL, false)
	return idx, err
}

// peekAllTrajectoriesIndex returns the already-cached trajectories index without issuing a
// network RPC when cold. Used by hot-path helpers (Watcher detail fetch, stream rawSig) so
// live sessions get zero-cost waiting-subagent visibility without surprising isolated tests.
func (p *Proxy) peekAllTrajectoriesIndex(port int, token string, maxAge time.Duration) *allTrajectoriesParsed {
	if p == nil || port == 0 {
		return nil
	}
	s := &p.allTrajectories
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.parsed != nil && s.port == port && s.token == token && (maxAge <= 0 || time.Since(s.fetchedAt) < maxAge) {
		return s.parsed
	}
	return nil
}

// fetchAllTrajectoriesRawMaxAge is fetchAllTrajectoriesRaw with a caller-chosen freshness bound.
// maxAge <= 0 forces a refresh (joining one already in flight) and re-populates the shared snapshot,
// so a periodic poller such as the Watcher keeps it warm for everyone else.
func (p *Proxy) fetchAllTrajectoriesRawMaxAge(ctx context.Context, port int, token string, maxAge time.Duration) ([]byte, error) {
	body, _, err := p.fetchAllTrajectoriesMaxAgeOpts(ctx, port, token, maxAge, true)
	return body, err
}

func (p *Proxy) fetchAllTrajectoriesMaxAge(ctx context.Context, port int, token string, maxAge time.Duration) ([]byte, *allTrajectoriesParsed, error) {
	return p.fetchAllTrajectoriesMaxAgeOpts(ctx, port, token, maxAge, true)
}

// fetchAllTrajectoriesEntriesMaxAge returns a shallow copy of the raw per-cascade JSON map
// without marshaling a multi-MB combined envelope, ideal for fast archived pagination/filtering.
func (p *Proxy) fetchAllTrajectoriesEntriesMaxAge(ctx context.Context, port int, token string, maxAge time.Duration) (map[string]json.RawMessage, *allTrajectoriesParsed, error) {
	if port == 0 {
		return nil, nil, fmt.Errorf("antigravity upstream not connected")
	}
	s := &p.allTrajectories
	s.mu.Lock()
	if s.entries != nil && s.port == port && s.token == token && time.Since(s.fetchedAt) < maxAge {
		cp := make(map[string]json.RawMessage, len(s.entries))
		for k, v := range s.entries {
			cp[k] = v
		}
		idx := s.parsed
		s.mu.Unlock()
		return cp, idx, nil
	}
	s.mu.Unlock()

	_, entries, idx, err := p.fetchAllTrajectoriesMaxAgeInternal(ctx, port, token, maxAge, false, true)
	if err != nil {
		return nil, nil, err
	}
	return entries, idx, nil
}

func cloneRawEntriesMap(src map[string]json.RawMessage) map[string]json.RawMessage {
	if src == nil {
		return nil
	}
	cp := make(map[string]json.RawMessage, len(src))
	for k, v := range src {
		cp[k] = v
	}
	return cp
}

func (p *Proxy) fetchAllTrajectoriesMaxAgeOpts(ctx context.Context, port int, token string, maxAge time.Duration, needBody bool) ([]byte, *allTrajectoriesParsed, error) {
	body, _, idx, err := p.fetchAllTrajectoriesMaxAgeInternal(ctx, port, token, maxAge, needBody, false)
	return body, idx, err
}

// readAllTrajectoriesEntriesSubsetMaxAge ensures a fresh allTrajectories snapshot (within maxAge)
// and invokes pick while holding s.mu so callers can extract a small subset of per-cascade raw
// JSON entries without cloning the full 500+ map or marshaling a multi-MB combined body.
// pick must only perform fast, lock-free map lookups (no JSON unmarshaling or nested locks).
func (p *Proxy) readAllTrajectoriesEntriesSubsetMaxAge(
	ctx context.Context,
	port int,
	token string,
	maxAge time.Duration,
	pick func(entries map[string]json.RawMessage),
) error {
	if port == 0 {
		return fmt.Errorf("antigravity upstream not connected")
	}
	s := &p.allTrajectories
	s.mu.Lock()
	if s.entries != nil && s.port == port && s.token == token && time.Since(s.fetchedAt) < maxAge {
		if pick != nil {
			pick(s.entries)
		}
		s.mu.Unlock()
		return nil
	}
	s.mu.Unlock()

	_, _, _, err := p.fetchAllTrajectoriesMaxAgeInternalWithPick(ctx, port, token, maxAge, false, false, pick)
	return err
}

func (p *Proxy) fetchAllTrajectoriesMaxAgeInternal(ctx context.Context, port int, token string, maxAge time.Duration, needBody bool, needEntries bool) ([]byte, map[string]json.RawMessage, *allTrajectoriesParsed, error) {
	return p.fetchAllTrajectoriesMaxAgeInternalWithPick(ctx, port, token, maxAge, needBody, needEntries, nil)
}

func (p *Proxy) fetchAllTrajectoriesMaxAgeInternalWithPick(ctx context.Context, port int, token string, maxAge time.Duration, needBody bool, needEntries bool, pick func(entries map[string]json.RawMessage)) ([]byte, map[string]json.RawMessage, *allTrajectoriesParsed, error) {
	if port == 0 {
		return nil, nil, nil, fmt.Errorf("antigravity upstream not connected")
	}
	s := &p.allTrajectories

	s.mu.Lock()
	if (s.body != nil || s.entries != nil) && s.port == port && s.token == token && time.Since(s.fetchedAt) < maxAge {
		if needBody && s.body == nil && s.entries != nil {
			// Copy map header under lock and marshal outside s.mu so large 500+ session
			// serialization never stalls concurrent readers or reactive summary updates.
			entriesCopy := cloneRawEntriesMap(s.entries)
			var sorted []string
			if s.parsed != nil {
				sorted = s.parsed.sortedIDs
			}
			genAtRead := s.gen
			idx := s.parsed
			s.mu.Unlock()
			marshaled := marshalTrajectorySummariesMap(entriesCopy, sorted)
			s.mu.Lock()
			if s.gen == genAtRead && s.port == port && s.token == token && s.body == nil && s.entries != nil {
				s.body = marshaled
			}
			s.mu.Unlock()
			if !needEntries {
				entriesCopy = nil
			}
			return marshaled, entriesCopy, idx, nil
		}
		if (needEntries || pick != nil) && s.entries == nil && s.body != nil {
			s.entries, s.parsed = parseAllTrajectoriesWithEntries(s.body)
		}
		if pick != nil && s.entries != nil {
			pick(s.entries)
		}
		b, idx := s.body, s.parsed
		var entriesCopy map[string]json.RawMessage
		if needEntries {
			entriesCopy = cloneRawEntriesMap(s.entries)
		}
		s.mu.Unlock()
		return b, entriesCopy, idx, nil
	}
	f := s.flight
	if f == nil {
		f = &allTrajectoriesFlight{done: make(chan struct{})}
		s.flight = f
		gen := s.gen
		invalGen := s.invalGen
		safeGo("allTrajectories.flight", func() {
			completed := false
			defer func() {
				if !completed {
					s.mu.Lock()
					f.err = errFlightPanicked
					if s.flight == f {
						s.flight = nil
					}
					s.mu.Unlock()
					close(f.done)
				}
			}()
			// Detached from any single caller's context so one cancelled waiter cannot fail the others;
			// mediumClient still enforces its own timeout.
			entries, body, err := p.fetchAllTrajectoriesComplete(context.Background(), port, token)
			var parsed *allTrajectoriesParsed
			if err == nil {
				if entries != nil {
					parsed = buildTrajectoriesIndexFromMap(entries)
					// Leave body nil when entries are available; callers passing needBody=true lazily marshal outside s.mu.
				} else {
					entries, parsed = parseAllTrajectoriesWithEntries(body)
				}
			}
			s.mu.Lock()
			var resultGen uint64
			var resultCached bool
			if err == nil {
				if s.gen == gen {
					s.port, s.token, s.entries, s.body, s.parsed, s.fetchedAt = port, token, entries, body, parsed, time.Now()
					s.gen++
					resultGen = s.gen
					resultCached = true
				} else if (s.body != nil || s.entries != nil) && s.port == port && s.token == token {
					if s.entries == nil && s.body != nil {
						s.entries, s.parsed = parseAllTrajectoriesWithEntries(s.body)
					}
					entries = s.entries
					body = s.body
					parsed = s.parsed
					resultGen = s.gen
					resultCached = true
				} else if s.entries == nil && s.body == nil && s.invalGen == invalGen && entries != nil {
					// No explicit invalidateAllTrajectories happened during flight; only reactive
					// summary deltas bumped s.gen while the cache was empty. Prune any cascades
					// deleted/evicted while in flight and overlay fresh hub entries so we neither
					// regress behind deltas nor resurrect removed sessions, then populate s.entries
					// to break the empty-cache livelock.
					s.mu.Unlock()
					prunedOrMerged := false
					for id := range entries {
						if IsCascadeDeletedOrEvicted(id) {
							delete(entries, id)
							prunedOrMerged = true
						}
					}
					if hubEntries, hasHub := p.summariesHub.SnapshotEntries(port); hasHub && len(hubEntries) > 0 {
						for id, raw := range hubEntries {
							if IsCascadeDeletedOrEvicted(id) {
								continue
							}
							if !isCascadeRecentlyMutated(id) {
								entries[id] = raw
								prunedOrMerged = true
							}
						}
					}
					if prunedOrMerged {
						parsed = buildTrajectoriesIndexFromMap(entries)
						body = nil
					}
					s.mu.Lock()
					if s.entries == nil && s.body == nil && s.invalGen == invalGen {
						s.port, s.token, s.entries, s.body, s.parsed, s.fetchedAt = port, token, entries, body, parsed, time.Now()
						s.gen++
						resultGen = s.gen
						resultCached = true
					} else if (s.body != nil || s.entries != nil) && s.port == port && s.token == token {
						if s.entries == nil && s.body != nil {
							s.entries, s.parsed = parseAllTrajectoriesWithEntries(s.body)
						}
						entries = s.entries
						body = s.body
						parsed = s.parsed
						resultGen = s.gen
						resultCached = true
					}
				}
			}
			f.entries, f.body, f.parsed, f.err = entries, body, parsed, err
			f.port, f.token, f.resultGen, f.cached = port, token, resultGen, resultCached
			s.flight = nil
			completed = true
			s.mu.Unlock()
			close(f.done)
		})
	}
	s.mu.Unlock()

	select {
	case <-f.done:
		if f.err != nil {
			return nil, nil, nil, f.err
		}
		var entriesCopy map[string]json.RawMessage
		if (needEntries || pick != nil) && f.entries != nil {
			s.mu.Lock()
			if pick != nil {
				pick(f.entries)
			}
			if needEntries {
				entriesCopy = cloneRawEntriesMap(f.entries)
			}
			s.mu.Unlock()
		}
		if needBody && f.body == nil && f.entries != nil {
			s.mu.Lock()
			if s.body != nil && s.port == port && s.token == token {
				b, idx := s.body, s.parsed
				if needEntries && s.entries != nil {
					entriesCopy = cloneRawEntriesMap(s.entries)
				}
				s.mu.Unlock()
				return b, entriesCopy, idx, nil
			}
			marshalEntries := entriesCopy
			if marshalEntries == nil {
				marshalEntries = cloneRawEntriesMap(f.entries)
			}
			var sorted []string
			if f.parsed != nil {
				sorted = f.parsed.sortedIDs
			}
			genAtRead := s.gen
			s.mu.Unlock()
			marshaled := marshalTrajectorySummariesMap(marshalEntries, sorted)
			s.mu.Lock()
			if f.cached && s.gen == genAtRead && s.gen == f.resultGen && s.port == port && s.token == token && f.port == port && f.token == token && s.body == nil && s.entries != nil {
				s.body = marshaled
			}
			s.mu.Unlock()
			return marshaled, entriesCopy, f.parsed, nil
		}
		return f.body, entriesCopy, f.parsed, nil
	case <-ctx.Done():
		return nil, nil, nil, ctx.Err()
	}
}

// invalidateAllTrajectories drops the cached snapshot; call after RPCs that mutate the list.
func (p *Proxy) invalidateAllTrajectories() {
	s := &p.allTrajectories
	s.mu.Lock()
	s.entries = nil
	s.body = nil
	s.parsed = nil
	s.forceFullReconcile = true
	s.gen++
	s.invalGen++
	s.mu.Unlock()
	p.invalidateEnrichedListCache()
	p.events.requestCheck()
}

type summaryFreshnessProbe struct {
	Status           string `json:"status"`
	StepCount        int    `json:"stepCount"`
	LastModifiedTime string `json:"lastModifiedTime"`
	Summary          string `json:"summary"`
	Cloud            bool   `json:"cloud"`
	Annotations      *struct {
		Title            string  `json:"title"`
		LastUserViewTime string  `json:"lastUserViewTime"`
		MarkedAsUnread   *bool   `json:"markedAsUnread"`
		Pinned           *bool   `json:"pinned"`
		Archived         *bool   `json:"archived"`
		Starred          *bool   `json:"starred"`
		ProjectID        *string `json:"projectId"`
		PermissionPreset string  `json:"permissionPreset"`
	} `json:"annotations"`
}

func (p summaryFreshnessProbe) annTitle() string {
	if p.Annotations == nil {
		return ""
	}
	t := strings.TrimSpace(p.Annotations.Title)
	if t == "" || t == "未命名会话" {
		return ""
	}
	return t
}

func (p summaryFreshnessProbe) summaryTitle() string {
	s := strings.TrimSpace(p.Summary)
	if s == "" || s == "未命名会话" {
		return ""
	}
	return s
}

func (p summaryFreshnessProbe) hasTitle() bool {
	return p.annTitle() != "" || p.summaryTitle() != ""
}

func (p summaryFreshnessProbe) viewTime() (time.Time, bool) {
	if p.Annotations == nil || strings.TrimSpace(p.Annotations.LastUserViewTime) == "" {
		return time.Time{}, false
	}
	t, err := parseTime(p.Annotations.LastUserViewTime)
	if err != nil || t.IsZero() {
		return time.Time{}, false
	}
	return t, true
}

func (p summaryFreshnessProbe) markedAsUnread() bool {
	return p.Annotations != nil && p.Annotations.MarkedAsUnread != nil && *p.Annotations.MarkedAsUnread
}

func (p summaryFreshnessProbe) pinned() bool {
	return p.Annotations != nil && p.Annotations.Pinned != nil && *p.Annotations.Pinned
}

func (p summaryFreshnessProbe) archived() bool {
	return p.Annotations != nil && p.Annotations.Archived != nil && *p.Annotations.Archived
}

func (p summaryFreshnessProbe) starred() bool {
	return p.Annotations != nil && p.Annotations.Starred != nil && *p.Annotations.Starred
}

func (p summaryFreshnessProbe) projectID() string {
	if p.Annotations == nil || p.Annotations.ProjectID == nil {
		return ""
	}
	return strings.TrimSpace(*p.Annotations.ProjectID)
}

func (p summaryFreshnessProbe) permissionPreset() string {
	if p.Annotations == nil {
		return ""
	}
	return strings.TrimSpace(p.Annotations.PermissionPreset)
}

// isRawSummaryFresher reports whether candidate (e.g. from GetAllCascadeTrajectories) represents
// strictly newer conversation state than existing (e.g. a cached JetboxSubscribeToSummaries entry).
// Equal entries return false so richer JetboxSubscribeToSummaries metadata (backgroundTaskCount,
// notFullyIdle, cloud flags) is preserved whenever upstream streaming is already up to date.
func isRawSummaryFresher(candidate, existing json.RawMessage) bool {
	if len(candidate) == 0 {
		return false
	}
	if len(existing) == 0 {
		return true
	}
	var cand, cur summaryFreshnessProbe
	if json.Unmarshal(candidate, &cand) != nil || json.Unmarshal(existing, &cur) != nil {
		return false
	}
	// Never let a local non-cloud entry clobber an explicit cloud summary.
	if cur.Cloud && !cand.Cloud {
		return false
	}

	candTime, candHasTime := time.Time{}, false
	if strings.TrimSpace(cand.LastModifiedTime) != "" {
		if t, err := parseTime(cand.LastModifiedTime); err == nil {
			candTime, candHasTime = t, true
		}
	}
	curTime, curHasTime := time.Time{}, false
	if strings.TrimSpace(cur.LastModifiedTime) != "" {
		if t, err := parseTime(cur.LastModifiedTime); err == nil {
			curTime, curHasTime = t, true
		}
	}

	if candHasTime && curHasTime {
		if candTime.After(curTime) {
			return true
		}
		if candTime.Before(curTime) {
			return false
		}
	} else if candHasTime && !curHasTime {
		return true
	}

	if cand.StepCount > cur.StepCount {
		return true
	}
	if cand.StepCount < cur.StepCount && cur.StepCount > 0 {
		return false
	}

	// Same timestamp & stepCount: prefer an active running state, a non-running status from a
	// fresh GetAllCascadeTrajectories reconcile over a stuck RUNNING stream summary, newly
	// backfilled or renamed title, changed annotation metadata (project/pinned/archived/starred/permissionPreset),
	// or strictly fresher read/unread annotations (e.g. Desktop renamed/viewed/marked unread while
	// JetboxSubscribeToSummaries missed or delayed the annotation frame).
	if cand.Status == "CASCADE_RUN_STATUS_RUNNING" && cur.Status != "CASCADE_RUN_STATUS_RUNNING" {
		return true
	}
	if cur.Status == "CASCADE_RUN_STATUS_RUNNING" && cand.Status != "" && cand.Status != "CASCADE_RUN_STATUS_RUNNING" {
		return true
	}
	if cand.hasTitle() && !cur.hasTitle() {
		return true
	}
	candView, candHasView := cand.viewTime()
	curView, curHasView := cur.viewTime()
	curViewStrictlyNewer := curHasView && (!candHasView || curView.After(candView))

	if candAnn := cand.annTitle(); candAnn != "" && candAnn != cur.annTitle() {
		return true
	}
	// If Desktop .pbtxt already patched cur.annotations.title ahead of Jetbox while
	// cur.summary still holds the stale initial prompt, promote the GAT entry once
	// upstream summary catches up to match cur.annotations.title so auto-translation
	// self-heals even when Jetbox missed the delta.
	if candSum := cand.summaryTitle(); candSum != "" && candSum != cur.summaryTitle() &&
		diskTitleMatchesUpstreamSummary(cur.annTitle(), candSum) {
		return true
	}
	if cand.Annotations != nil && cand.Annotations.Pinned != nil && *cand.Annotations.Pinned != cur.pinned() {
		return true
	}
	if !curViewStrictlyNewer {
		if cand.annTitle() == "" && cur.annTitle() == "" {
			if candSum := cand.summaryTitle(); candSum != "" && candSum != cur.summaryTitle() {
				return true
			}
		}
		if cand.Annotations != nil {
			if candPID := cand.projectID(); candPID != "" && candPID != cur.projectID() {
				return true
			}
			if candPreset := cand.permissionPreset(); candPreset != "" && candPreset != cur.permissionPreset() {
				return true
			}
			if cand.pinned() != cur.pinned() || cand.archived() != cur.archived() || cand.starred() != cur.starred() {
				return true
			}
		}
	}
	if candHasView && (!curHasView || candView.After(curView)) {
		return true
	}
	if cand.markedAsUnread() != cur.markedAsUnread() {
		// Only adopt markedAsUnread difference when existing does not have a strictly newer view time.
		if !curViewStrictlyNewer {
			return true
		}
	}
	return false
}

// preserveRicherStreamFields copies streaming-only fields (backgroundTaskCount, notFullyIdle),
// any strictly newer annotations.lastUserViewTime, and any existing custom annotations.title
// missing on candidate when candidate replaces existing on an equal-step annotation refresh.
func preserveRicherStreamFields(candidate, existing json.RawMessage) json.RawMessage {
	if len(candidate) == 0 || len(existing) == 0 {
		return candidate
	}
	hasStreamFields := bytes.Contains(existing, []byte(`"backgroundTaskCount"`)) || bytes.Contains(existing, []byte(`"notFullyIdle"`))
	hasExistingView := bytes.Contains(existing, []byte(`"lastUserViewTime"`))
	hasExistingTitle := bytes.Contains(existing, []byte(`"annotations"`)) && bytes.Contains(existing, []byte(`"title"`))
	if !hasStreamFields && !hasExistingView && !hasExistingTitle {
		return candidate
	}
	var candMap, curMap map[string]interface{}
	if json.Unmarshal(candidate, &candMap) != nil || json.Unmarshal(existing, &curMap) != nil || candMap == nil || curMap == nil {
		return candidate
	}
	// Only preserve when candidate did not advance to a newer turn/step.
	if summaryStepCount(candMap["stepCount"]) != summaryStepCount(curMap["stepCount"]) {
		return candidate
	}
	candMod, _ := candMap["lastModifiedTime"].(string)
	curMod, _ := curMap["lastModifiedTime"].(string)
	if candMod != curMod {
		return candidate
	}
	candStatus, _ := candMap["status"].(string)
	curStatus, _ := curMap["status"].(string)
	leftRunningStatus := curStatus == "CASCADE_RUN_STATUS_RUNNING" && candStatus != "" && candStatus != "CASCADE_RUN_STATUS_RUNNING"
	changed := false
	if !leftRunningStatus {
		for _, k := range [...]string{"backgroundTaskCount", "notFullyIdle"} {
			if _, hasCand := candMap[k]; !hasCand {
				if v, hasCur := curMap[k]; hasCur {
					candMap[k] = v
					changed = true
				}
			}
		}
	}
	if curAnn, ok := curMap["annotations"].(map[string]interface{}); ok && curAnn != nil {
		if curTitle, _ := curAnn["title"].(string); strings.TrimSpace(curTitle) != "" && strings.TrimSpace(curTitle) != "未命名会话" {
			candAnn, _ := candMap["annotations"].(map[string]interface{})
			candTitle := ""
			if candAnn != nil {
				candTitle, _ = candAnn["title"].(string)
			}
			if strings.TrimSpace(candTitle) == "" || strings.TrimSpace(candTitle) == "未命名会话" {
				if candAnn == nil {
					candAnn = make(map[string]interface{})
				}
				candAnn["title"] = curTitle
				candMap["annotations"] = candAnn
				changed = true
			}
		}
		if curViewStr, _ := curAnn["lastUserViewTime"].(string); strings.TrimSpace(curViewStr) != "" {
			if curView, err := parseTime(curViewStr); err == nil && !curView.IsZero() {
				candAnn, _ := candMap["annotations"].(map[string]interface{})
				var candView time.Time
				if candAnn != nil {
					if candViewStr, _ := candAnn["lastUserViewTime"].(string); strings.TrimSpace(candViewStr) != "" {
						if parsed, perr := parseTime(candViewStr); perr == nil {
							candView = parsed
						}
					}
				}
				if candView.IsZero() || curView.After(candView) {
					if candAnn == nil {
						candAnn = make(map[string]interface{})
					}
					candAnn["lastUserViewTime"] = curViewStr
					if marked, hasMarked := curAnn["markedAsUnread"]; hasMarked {
						candAnn["markedAsUnread"] = marked
					}
					candMap["annotations"] = candAnn
					changed = true
				}
			}
		}
	}
	if !changed {
		return candidate
	}
	b, err := json.Marshal(candMap)
	if err != nil {
		return candidate
	}
	return json.RawMessage(b)
}

// fetchAllTrajectoriesComplete assembles the complete conversation summary map by combining:
//  1. JetboxSubscribeToSummaries (the authoritative full index streamed by Antigravity 2.32+,
//     including all unloaded historical sessions and rich live fields such as backgroundTaskCount / notFullyIdle),
//  2. GetAllCascadeTrajectories (RAM-loaded trajectories, supplying /btw side-question branches,
//     immediate read-after-write state for recently mutated cascades, and strictly fresher updates
//     for externally updated sessions such as scheduled tasks / --reuse-conversation / /schedule).
//
// For older Antigravity builds where JetboxSubscribeToSummaries is explicitly unsupported, missing
// unloaded sessions are backfilled from local conversation_summaries.db.
func (p *Proxy) fetchAllTrajectoriesComplete(ctx context.Context, port int, token string) (map[string]json.RawMessage, []byte, error) {
	if activePort, _ := p.ActiveUpstream(); activePort == port && port > 0 && p.streamingHTTPClient() != nil {
		p.summariesHub.EnsureStarted(p, port)
		p.summariesHub.WaitReady(ctx, port, 650*time.Millisecond)
	}

	hubEntries, hasHub := p.summariesHub.SnapshotEntries(port)
	if hasHub && len(hubEntries) > 0 && p.summariesHub.IsLive() {
		reconcileInterval := summariesHubReconcileInterval
		if p.HasActiveLocalSideQuestions(time.Now()) && sideQuestionReconcileInterval > 0 && sideQuestionReconcileInterval < reconcileInterval {
			reconcileInterval = sideQuestionReconcileInterval
		}
		s := &p.allTrajectories
		s.mu.Lock()
		needReconcile := s.forceFullReconcile ||
			s.lastFullReconcilePort != port ||
			s.lastFullReconcileAt.IsZero() ||
			time.Since(s.lastFullReconcileAt) >= reconcileInterval
		s.mu.Unlock()
		if !needReconcile && !hasAnyRecentlyMutatedCascade() {
			return hubEntries, nil, nil
		}
	}

	gatBody, gatErr := p.fetchAllTrajectoriesUpstream(ctx, port, token)

	if hasHub && len(hubEntries) > 0 {
		if gatErr == nil && len(gatBody) > 0 {
			s := &p.allTrajectories
			s.mu.Lock()
			s.lastFullReconcileAt = time.Now()
			s.lastFullReconcilePort = port
			s.forceFullReconcile = false
			s.mu.Unlock()
			var env struct {
				TrajectorySummaries map[string]json.RawMessage `json:"trajectorySummaries"`
			}
			if json.Unmarshal(gatBody, &env) == nil {
				if pruned := p.summariesHub.PruneMissingGATOnlyEntries(port, env.TrajectorySummaries); len(pruned) > 0 {
					for _, pid := range pruned {
						delete(hubEntries, pid)
						RecordExternallyEvictedCascade(pid)
					}
					p.purgeExternallyDeletedCascadeCaches(pruned)
					p.invalidateEnrichedListCache()
				}
				if len(env.TrajectorySummaries) > 0 {
					isCLIUpstream := p.isCLIUpstreamForVisibility()
					annCandidates := p.antigravityHomeCandidates()
					annPrefix := candidatesCachePrefix(annCandidates)
					var promoted map[string]json.RawMessage
					for id, raw := range env.TrajectorySummaries {
						if IsCascadeDeletedOrEvicted(id) {
							delete(hubEntries, id)
							continue
						}
						prev, exists := hubEntries[id]
						if !exists && p.isHiddenRawSummaryForModeWithDisk(id, raw, isCLIUpstream, annCandidates, annPrefix) {
							// Do not resurrect hidden / one-shot CLI tasks from GetAllCascadeTrajectories
							// when upstream JetboxSubscribeToSummaries intentionally omitted them.
							continue
						}
						if !exists || isCascadeRecentlyMutated(id) || isRawSummaryFresher(raw, prev) {
							mergedRaw := preserveRicherStreamFields(raw, prev)
							hubEntries[id] = mergedRaw
							if !summaryJSONHasCloudFlag(prev) {
								if promoted == nil {
									promoted = make(map[string]json.RawMessage)
								}
								promoted[id] = mergedRaw
							}
						}
					}
					if len(promoted) > 0 {
						p.summariesHub.PromoteFresherLocalEntries(port, promoted)
					}
				}
			}
		}
		for id := range hubEntries {
			if IsCascadeDeletedOrEvicted(id) {
				delete(hubEntries, id)
			}
		}
		return hubEntries, nil, nil
	}

	if gatErr != nil {
		return nil, nil, gatErr
	}

	// Fallback when JetboxSubscribeToSummaries is unsupported OR still warming up (e.g. WaitReady
	// timed out right after reconnect/account switch): merge unloaded historical summaries from local
	// conversation_summaries.db underneath RAM-only GetAllCascadeTrajectories entries, ONLY when
	// localSummaries shares at least one conversation ID with upstream (confirming upstream is backed
	// by the same local data dir rather than an isolated mock/remote instance). This prevents a
	// transient collapse to ~20 RAM-loaded conversations while Jetbox is warming up.
	{
		var env struct {
			TrajectorySummaries map[string]json.RawMessage `json:"trajectorySummaries"`
		}
		if json.Unmarshal(gatBody, &env) == nil && len(env.TrajectorySummaries) > 0 {
			dbCtx, dbCancel := context.WithTimeout(ctx, 1500*time.Millisecond)
			localSummaries, lerr := FetchLocalConversationSummariesForDB(dbCtx, p.getAntigravityDBPath())
			dbCancel()
			if lerr == nil && len(localSummaries) > 0 {
				hasOverlap := false
				for id := range env.TrajectorySummaries {
					if _, ok := localSummaries[id]; ok {
						hasOverlap = true
						break
					}
				}
				if hasOverlap {
					merged := make(map[string]json.RawMessage, len(localSummaries)+len(env.TrajectorySummaries))
					for id, raw := range env.TrajectorySummaries {
						merged[id] = raw
					}
					isCLIUpstream := p.isCLIUpstreamForVisibility()
					added := false
					for id, item := range localSummaries {
						if _, exists := merged[id]; exists || IsCascadeDeletedOrEvicted(id) {
							continue
						}
						if isHiddenTrajectoryMapForMode(item, id, isCLIUpstream) {
							continue
						}
						if b, merr := json.Marshal(item); merr == nil {
							merged[id] = b
							added = true
						}
					}
					if added {
						return merged, nil, nil
					}
				}
			}
		}
	}

	return nil, gatBody, nil
}

func (p *Proxy) fetchAllTrajectoriesUpstream(ctx context.Context, port int, token string) ([]byte, error) {
	url := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader("{}"))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}

	resp, err := p.mediumClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		drainResponseBody(resp.Body)
		return nil, fmt.Errorf("upstream status %d", resp.StatusCode)
	}

	var reader io.Reader = resp.Body
	if strings.EqualFold(resp.Header.Get("Content-Encoding"), "gzip") {
		gz, err := GetGzipReader(resp.Body)
		if err != nil {
			return nil, fmt.Errorf("gzip reader failed: %w", err)
		}
		defer PutGzipReader(gz)
		reader = gz
	}

	buf := GetHugeBuffer()
	defer PutHugeBuffer(buf)
	limit := maxAllTrajectoriesBody
	if limit <= 0 {
		limit = 128 * 1024 * 1024
	}
	if _, err := buf.ReadFrom(io.LimitReader(reader, limit+1)); err != nil {
		return nil, err
	}
	if int64(buf.Len()) > limit {
		return nil, fmt.Errorf("upstream GetAllCascadeTrajectories response exceeds %s safety limit", formatByteLimit(limit))
	}
	out := make([]byte, buf.Len())
	copy(out, buf.Bytes())
	return out, nil
}

// computeGatewaySummary aggregates lightweight (running, action, unread, total_active) counters
// from the shared GetAllCascadeTrajectories snapshot and in-memory trajectory cache.
// When allowFetch is false, it only inspects an already-warm snapshot (0ms cost, no upstream call).
func (p *Proxy) computeGatewaySummary(ctx context.Context, allowFetch bool) *GatewaySummary {
	port, token := p.ActiveUpstream()
	if port == 0 {
		return nil
	}

	var rawEntries map[string]json.RawMessage
	var idx *allTrajectoriesParsed
	if allowFetch {
		subCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
		defer cancel()
		entries, parsedIdx, err := p.fetchAllTrajectoriesEntriesMaxAge(subCtx, port, token, 5*time.Second)
		if err != nil || len(entries) == 0 {
			return nil
		}
		rawEntries, idx = entries, parsedIdx
	} else {
		s := &p.allTrajectories
		s.mu.Lock()
		if (s.entries != nil || s.body != nil) && s.port == port && s.token == token && time.Since(s.fetchedAt) < 10*time.Second {
			if s.entries == nil && s.body != nil {
				s.entries, s.parsed = parseAllTrajectoriesWithEntries(s.body)
			}
			if len(s.entries) > 0 {
				rawEntries = make(map[string]json.RawMessage, len(s.entries))
				for k, v := range s.entries {
					rawEntries[k] = v
				}
				idx = s.parsed
			}
		}
		s.mu.Unlock()
		if len(rawEntries) == 0 {
			return nil
		}
	}

	var sigByID map[string]uint64
	if idx != nil {
		sigByID = idx.sigByID
	}
	parsedEntries := decodeRawSummariesCached(rawEntries, sigByID)
	if len(parsedEntries) == 0 {
		return nil
	}

	// Build a shallow map view for EnrichSummariesHierarchy and zombie filtering without mutating cached maps.
	summariesView := make(map[string]map[string]interface{}, len(parsedEntries))
	for id, cs := range parsedEntries {
		summariesView[id] = cs.data
	}

	hCtx := ctx
	if hCtx == nil {
		hCtx = context.Background()
	}
	// Resolve hierarchy metadata from cached hierarchyCache/SQLite without mutating shared cached maps.
	// Only copy an entry map if hierarchy needs to attach parentConversationId/nestingDepth or run a SQLite lookup.
	needHierarchyCopy := make(map[string]map[string]interface{})
	var hierarchyOverridden map[string]bool
	hierarchyMu.RLock()
	for id, cs := range parsedEntries {
		if cs.parentID != "" {
			continue
		}
		if h, ok := hierarchyCache[id]; ok {
			isNonSub := cs.isSideQuestion || isKnownStandaloneCascade(id) || isStandaloneForkSummaryMap(cs.data) || h.isStandaloneFork
			if !isNonSub && (h.parentID != "" || h.depth > 0) {
				enriched := shallowCopySummaryMap(cs.data)
				if h.parentID != "" {
					enriched["parentConversationId"] = h.parentID
				}
				if h.depth > 0 {
					enriched["nestingDepth"] = h.depth
				}
				if hierarchyOverridden == nil {
					hierarchyOverridden = make(map[string]bool)
				}
				hierarchyOverridden[id] = true
				summariesView[id] = enriched
				continue
			}
			if cs.status == "CASCADE_RUN_STATUS_RUNNING" {
				needHierarchyCopy[id] = shallowCopySummaryMap(cs.data)
			}
		} else {
			needHierarchyCopy[id] = shallowCopySummaryMap(cs.data)
		}
	}
	hierarchyMu.RUnlock()
	candidates := p.antigravityHomeCandidates()
	if len(needHierarchyCopy) > 0 {
		EnrichSummariesHierarchyForDB(hCtx, p.getAntigravityDBPathInDirs(candidates), needHierarchyCopy)
		for id, enriched := range needHierarchyCopy {
			if extractSummaryParentID(enriched) != "" {
				if hierarchyOverridden == nil {
					hierarchyOverridden = make(map[string]bool)
				}
				hierarchyOverridden[id] = true
				summariesView[id] = enriched
			}
		}
	}
	if zombies := p.filterDeletedZombieSummaries(summariesView); len(zombies) > 0 {
		p.evictExternallyDeletedCascades(zombies, true)
	}

	now := time.Now()
	// Build parent map for running/waiting subagent and Swarm propagation (including in-memory subagent links).
	parentMap := make(map[string]string, len(summariesView))
	rootMap := make(map[string]string, len(summariesView))
	rawStatuses := make(map[string]string, len(summariesView))
	rawBusy := make(map[string]bool, len(summariesView))
	rawModTimes := make(map[string]time.Time, len(summariesView))
	subagentIDs := make(map[string]bool)
	for id, s := range summariesView {
		if s == nil {
			continue
		}
		cs := parsedEntries[id]
		if cs != nil && !hierarchyOverridden[id] {
			if cs.status != "" {
				rawStatuses[id] = cs.status
			}
			if cs.busy {
				rawBusy[id] = true
			}
			if !cs.modTime.IsZero() {
				rawModTimes[id] = cs.modTime
			}
			if cs.isSubagent && !cs.isSideQuestion && !isKnownStandaloneCascade(id) && !isStandaloneForkSummaryMap(cs.data) {
				subagentIDs[id] = true
				if cs.parentID != "" {
					parentMap[id] = cs.parentID
				}
				if cs.rootID != "" {
					rootMap[id] = cs.rootID
				}
			}
			continue
		}
		if st, ok := s["status"].(string); ok {
			rawStatuses[id] = st
		}
		if waitingSteps, _ := s["waitingSteps"].([]interface{}); len(waitingSteps) > 0 || summaryHasPendingAsyncWork(s) {
			rawBusy[id] = true
		}
		if mt := parseSummaryModTime(s); !mt.IsZero() {
			rawModTimes[id] = mt
		}
		if isSubagentTrajectoryMap(s, id) {
			subagentIDs[id] = true
			if pid := extractSummaryParentID(s); pid != "" {
				parentMap[id] = pid
			}
			if rid := extractSummaryRootID(s); rid != "" {
				rootMap[id] = rid
			}
		}
	}
	for pid, children := range snapshotSubagentLinks() {
		for _, cid := range children {
			if cs := parsedEntries[cid]; cs != nil && (cs.isSideQuestion || isStandaloneForkSummaryMap(cs.data)) {
				continue
			}
			if isKnownStandaloneCascade(cid) || defaultBtwTracker.isSideQuestion(cid) || isStandaloneForkSummaryMap(summariesView[cid]) {
				continue
			}
			if parentMap[cid] == "" {
				parentMap[cid] = pid
			}
			if _, exists := summariesView[cid]; exists {
				subagentIDs[cid] = true
			}
		}
	}
	resolveAncestor := func(id string) string {
		cur := id
		visited := map[string]bool{id: true}
		for depth := 0; depth < 16; depth++ {
			pid := parentMap[cur]
			if pid == "" || visited[pid] {
				break
			}
			visited[pid] = true
			ps := summariesView[pid]
			if ps == nil {
				break
			}
			if !isSubagentTrajectoryMap(ps, pid) && !subagentIDs[pid] {
				return pid
			}
			cur = pid
		}
		if rid := rootMap[id]; rid != "" && rid != id {
			if ps := summariesView[rid]; ps != nil && !isSubagentTrajectoryMap(ps, rid) && !subagentIDs[rid] {
				return rid
			}
		}
		return ""
	}

	runningSubagentParents := make(map[string]bool)
	waitingSubagentParents := make(map[string]bool)
	for id, s := range summariesView {
		if s == nil || IsCascadeDeletedOrEvicted(id) {
			continue
		}
		if (subagentIDs[id] || parentMap[id] != "" || isSubagentTrajectoryMap(s, id)) && !isSideQuestionTrajectoryMap(s, id) && !isKnownStandaloneCascade(id) && !isStandaloneForkSummaryMap(s) {
			waitingSteps, _ := s["waitingSteps"].([]interface{})
			if len(waitingSteps) > 0 && isSubagentBusyFresh(rawStatuses[id], rawModTimes[id], now) {
				if anc := resolveAncestor(id); anc != "" {
					waitingSubagentParents[anc] = true
				}
			}
			if (rawStatuses[id] == "CASCADE_RUN_STATUS_RUNNING" || rawBusy[id]) && isSubagentBusyFresh(rawStatuses[id], rawModTimes[id], now) {
				if anc := resolveAncestor(id); anc != "" {
					runningSubagentParents[anc] = true
				}
			}
		}
	}

	// Snapshot in-memory parsed trajectory cache for accurate pending interaction / active task signals.
	defaultTrajCache.trajCacheMu.RLock()
	type cachedSnap struct {
		fetchedAt time.Time
		data      *upstreamTrajectoryResp
	}
	cachedByID := make(map[string]cachedSnap, len(defaultTrajCache.trajCache))
	for cid, entry := range defaultTrajCache.trajCache {
		if entry != nil && entry.data != nil {
			cachedByID[cid] = cachedSnap{fetchedAt: entry.fetchedAt, data: entry.data}
		}
	}
	defaultTrajCache.trajCacheMu.RUnlock()

	isCLIUpstream := p.isCLIUpstreamForVisibility()
	archivedProjectIDs, _ := p.archivedProjectIDsAndSig()
	var resolveWorkspaceFn func(string, []string, map[string]interface{}) resolvedWorkspaceInfo
	out := &GatewaySummary{}
	for id, rawS := range summariesView {
		if rawS == nil || IsCascadeDeletedOrEvicted(id) || subagentIDs[id] {
			continue
		}
		cs := parsedEntries[id]
		if cs != nil && !hierarchyOverridden[id] {
			if (cs.isSubagent && !isKnownStandaloneCascade(id) && !isStandaloneForkSummaryMap(cs.data)) || cs.isSideQuestion || cs.isHiddenAlways {
				continue
			}
		} else if isSubagentTrajectoryMap(rawS, id) || isSideQuestionTrajectoryMap(rawS, id) || isHiddenConversationMap(rawS, id) {
			continue
		}
		hierarchyMu.RLock()
		hMeta := hierarchyCache[id]
		hierarchyMu.RUnlock()
		isStandalone := isKnownStandaloneCascade(id) || isStandaloneForkSummaryMap(rawS) || hMeta.isStandaloneFork
		resumed := (cs != nil && !hierarchyOverridden[id] && cs.isInteractivelyResumed) || isSummaryInteractivelyResumed(rawS) || hMeta.interactivelyResumed
		if !isStandalone && (hMeta.hasSubagentOrScript || (!resumed && hMeta.hiddenAlways)) {
			continue
		}
		summaryDefCLI := isDefaultCLISessionMap(rawS, id)
		summaryAnnPID := summaryAnnotationProjectID(rawS)
		summaryMetaPID := summaryMetaProjectID(rawS)
		if cs != nil && !hierarchyOverridden[id] {
			summaryDefCLI = cs.isDefaultCLISession
			summaryAnnPID = cs.annProjectID
			summaryMetaPID = cs.metaProjectID
		}
		if !isCLIUpstream && !isStandalone && !resumed && (summaryDefCLI || hMeta.defaultCLIProject) {
			diskPID := ""
			if summaryAnnPID == "" && !isCloudSummaryMap(rawS) && !p.IsCloudCascade(id) && !p.IsRemoteControlCascade(id) {
				diskPID = readAnnotationFieldsInDirs(candidates, id).projectID
			}
			if isDefaultCLISessionWithOverrides(summaryDefCLI, hMeta.defaultCLIProject, summaryAnnPID, diskPID, summaryMetaPID) {
				continue
			}
		}

		archived := false
		if cs != nil && !hierarchyOverridden[id] {
			archived = cs.archived
		} else {
			archived = isSummaryArchived(rawS)
		}
		if !archived {
			if diskArchived, found := readAnnotationArchivedInDirs(candidates, id); found && diskArchived {
				archived = true
			}
		}
		if archived {
			continue
		}
		if len(archivedProjectIDs) > 0 {
			effAnnPID := summaryAnnPID
			if effAnnPID == "" && !isCloudSummaryMap(rawS) && !p.IsCloudCascade(id) && !p.IsRemoteControlCascade(id) {
				effAnnPID = readAnnotationFieldsInDirs(candidates, id).projectID
			}
			if effAnnPID != "outside-of-project" {
				effPID := effAnnPID
				if effPID == "" && summaryMetaPID != "outside-of-project" {
					effPID = summaryMetaPID
				}
				if effPID == "" {
					if resolveWorkspaceFn == nil {
						resolveWorkspaceFn = p.BuildWorkspaceResolver()
					}
					var sourceMeta map[string]interface{}
					if meta, _ := rawS["trajectoryMetadata"].(map[string]interface{}); meta != nil {
						sourceMeta, _ = meta["sourceMetadata"].(map[string]interface{})
					}
					wsURIs := extractSummaryWorkspaceURIsFast(rawS)
					effPID = resolveWorkspaceFn("", wsURIs, sourceMeta).ProjectID
				}
				if effPID != "" && archivedProjectIDs[effPID] {
					continue
				}
			}
		}

		status := rawStatuses[id]
		stepCount := 0
		hasTitle := false
		if cs != nil && !hierarchyOverridden[id] {
			stepCount = cs.stepCount
			hasTitle = cs.hasTitle
		} else {
			stepCount = summaryStepCount(rawS["stepCount"])
			if ann, _ := rawS["annotations"].(map[string]interface{}); ann != nil {
				if t, ok := ann["title"].(string); ok && strings.TrimSpace(t) != "" {
					hasTitle = true
				}
			}
			if !hasTitle {
				if sm, ok := rawS["summary"].(string); ok && strings.TrimSpace(sm) != "" {
					hasTitle = true
				}
			}
		}
		if stepCount == 0 && status != "CASCADE_RUN_STATUS_RUNNING" && !hasTitle && !p.HasScheduledPrompts(id) {
			continue
		}

		out.TotalActive++

		// Shallow-copy only active non-archived summary maps before annotating transient overlay fields.
		s := shallowCopySummaryMap(rawS)
		if !isCloudSummaryMap(s) && !p.IsCloudCascade(id) && !p.IsRemoteControlCascade(id) {
			overlayDiskReadStateInDirs(candidates, id, s)
		}

		interDismissed := IsInteractionDismissed(id, stepCount)
		procDismissed := IsProceedDismissed(id, stepCount)
		errDismissed := IsErrorDismissed(id, stepCount)
		if errDismissed {
			s["errorDismissed"] = true
			s["hasError"] = false
		}
		if interDismissed {
			s["interactionDismissed"] = true
		}
		if procDismissed {
			s["proceedDismissed"] = true
		}

		needsInput, _ := s["needsInput"].(bool)
		if interDismissed && needsInput {
			needsInput = false
			s["needsInput"] = false
		}
		isRunning := status == "CASCADE_RUN_STATUS_RUNNING" || runningSubagentParents[id]
		if waitingSubagentParents[id] {
			s["hasWaitingSubagents"] = true
			if !interDismissed {
				needsInput = true
			}
		}
		if sw := inspectSwarmActivityForWatcherInDirs(candidates, id, rawStatuses, rawBusy, rawModTimes, now); sw != nil && sw.HasSwarm && sw.IsActivelyWorking() {
			isRunning = true
			working := sw.WorkingWorkerCount + sw.BusyWorkerCount
			if working <= 0 {
				working = 1
			}
			s["swarmWorkingCount"] = working
		}
		modStr, _ := s["lastModifiedTime"].(string)
		inspectedTasks := false
		if entry, ok := defaultSummaryEnrichment.GetFresh(id, stepCount, modStr, status); ok {
			inspectedTasks = true
			proceedDismissed := entry.CanProceed && IsProceedDismissed(entry.CascadeID, entry.StepCount)
			interactionDismissed := entry.HasPendingInteract && IsInteractionDismissed(entry.CascadeID, entry.StepCount)
			errorDismissed := entry.HasError && IsErrorDismissed(entry.CascadeID, entry.StepCount)
			if (entry.HasPendingInteract && !interactionDismissed) || (entry.CanProceed && !proceedDismissed) {
				needsInput = true
			}
			if entry.HasRunningTasks || entry.HasRunningSubagents {
				isRunning = true
			}
			if entry.HasError && !errorDismissed {
				s["hasError"] = true
			} else if errorDismissed {
				s["errorDismissed"] = true
			}
		} else if sn, ok := cachedByID[id]; ok && isTrajectorySnapshotFreshForSummary(s, status, sn.fetchedAt, sn.data) {
			inspectedTasks = true
			details := p.ParseTrajectoryDetailsCached(sn.data)
			if (details.PendingInteraction != nil && !details.InteractionDismissed) || (details.CanProceed && !details.ProceedDismissed) {
				needsInput = true
			}
			if HasActiveNonDaemonTasks(details.RunningTasks) || details.HasRunningSubagents {
				isRunning = true
			}
			if details.HasError && !details.ErrorDismissed {
				s["hasError"] = true
			} else if details.ErrorDismissed {
				s["errorDismissed"] = true
			}
		}
		if needsInput {
			s["needsInput"] = true
		}
		if (isRunning || inspectedTasks) && status != "CASCADE_RUN_STATUS_RUNNING" {
			s["hasRunningTasks"] = isRunning
		}

		qCount := p.GetSummaryQueuedCount(id)
		if qCount > 0 {
			out.QueuedCount += qCount
		}
		p.ApplyScheduledSummaryFields(id, s, "")
		cState := ComputeCanonicalSummaryState(s, qCount, now)
		switch cState.ResolvedStatus {
		case ResolvedStatusAction:
			out.ActionCount++
			out.PendingCount++
		case ResolvedStatusRunning:
			out.RunningCount++
		case ResolvedStatusError:
			out.ErrorCount++
		default:
			if cState.IsUnread {
				out.UnreadCount++
				out.PendingCount++
			}
		}
	}

	return out
}

// sweepDeletedZombiesFromSnapshot checks the cached allTrajectories snapshot against the local
// conversations/ directory using filterDeletedZombieSummariesForDir's safety invariants. When an
// externally deleted session (e.g. created and deleted by raft.build) ages past deletedZombieGracePeriod
// while still lingering in upstream RAM, evicting it here updates s.parsed so /gateway/events
// pushes summaries_delta removals to connected sidebars without waiting for a manual refresh.
func (p *Proxy) sweepDeletedZombiesFromSnapshot(port int, token string) (*allTrajectoriesParsed, bool) {
	if p == nil || port == 0 {
		return nil, false
	}
	if len(loadExistingDiskConvDirs(p.antigravityHomeCandidates())) == 0 {
		return nil, false
	}

	s := &p.allTrajectories
	s.mu.Lock()
	if s.entries == nil || s.port != port || s.token != token || len(s.entries) == 0 {
		s.mu.Unlock()
		return nil, false
	}
	rawEntries := make(map[string]json.RawMessage, len(s.entries))
	for k, v := range s.entries {
		rawEntries[k] = v
	}
	var sigByID map[string]uint64
	if s.parsed != nil {
		sigByID = s.parsed.sigByID
	}
	s.mu.Unlock()

	parsedEntries := decodeRawSummariesCached(rawEntries, sigByID)
	if len(parsedEntries) == 0 {
		return nil, false
	}
	view := make(map[string]map[string]interface{}, len(parsedEntries))
	for id, cs := range parsedEntries {
		view[id] = cs.data
	}
	zombies := p.filterDeletedZombieSummaries(view)
	if len(zombies) == 0 {
		return nil, false
	}
	p.evictExternallyDeletedCascades(zombies, false)

	s.mu.Lock()
	updated := s.parsed
	s.mu.Unlock()
	return updated, updated != nil
}
