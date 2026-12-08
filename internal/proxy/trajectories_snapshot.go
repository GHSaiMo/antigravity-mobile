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
const allTrajectoriesTTL = time.Second

// maxAllTrajectoriesBody caps the upstream list response we are willing to buffer.
var maxAllTrajectoriesBody int64 = 128 * 1024 * 1024

// allTrajectoriesParsed holds pre-decoded lightweight indices over a GetAllCascadeTrajectories
// response so stream change detection, subagent live lookups, and events list hashing never
// repeatedly json.Unmarshal megabytes of raw list JSON on hot paths.
type allTrajectoriesParsed struct {
	sortedIDs []string
	sigByID   map[string]uint64
	liveByID  map[string]subagentLive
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
		ParentConversationID string            `json:"parentConversationId"`
		RootConversationID   string            `json:"rootConversationId"`
		TrajectoryMetadata   struct {
			ParentConversationID string `json:"parentConversationId"`
			RootConversationID   string `json:"rootConversationId"`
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
		return sig, subagentLive{
			Status:       s.Status,
			StepCount:    s.StepCount,
			WaitingSteps: len(s.WaitingSteps),
			Title:        s.Summary,
			Parent:       parent,
			Root:         root,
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
// updates and removals without re-hashing or re-unmarshaling unchanged entries.
func (idx *allTrajectoriesParsed) cloneWithDelta(
	deltaSigs map[string]uint64,
	deltaLive map[string]subagentLive,
	hasLive map[string]bool,
	removed []string,
) *allTrajectoriesParsed {
	if idx == nil {
		return &allTrajectoriesParsed{
			sortedIDs: []string{},
			sigByID:   make(map[string]uint64),
			liveByID:  make(map[string]subagentLive),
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

	idsChanged := false
	for _, id := range removed {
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
		sigByID[id] = sig
		if hasLive[id] {
			liveByID[id] = deltaLive[id]
		} else {
			delete(liveByID, id)
		}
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
		sortedIDs: sortedIDs,
		sigByID:   sigByID,
		liveByID:  liveByID,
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
		if IsDeletedCascade(id) {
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
	done    chan struct{}
	entries map[string]json.RawMessage
	body    []byte
	parsed  *allTrajectoriesParsed
	err     error
}

// allTrajectoriesSnapshot caches the raw (already gunzipped) GetAllCascadeTrajectories
// response body for the active upstream, with single-flight de-duplication.
// The zero value is ready to use. Cached bytes are shared and must be treated as read-only.
type allTrajectoriesSnapshot struct {
	mu        sync.Mutex
	port      int
	token     string
	fetchedAt time.Time
	entries   map[string]json.RawMessage
	body      []byte // lazily encoded when nil and entries != nil
	parsed    *allTrajectoriesParsed
	flight    *allTrajectoriesFlight
	gen       uint64 // bumped by invalidate so an in-flight result fetched before a mutation is not cached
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

	_, idx, err := p.fetchAllTrajectoriesMaxAgeOpts(ctx, port, token, maxAge, false)
	if err != nil {
		return nil, nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.entries != nil {
		cp := make(map[string]json.RawMessage, len(s.entries))
		for k, v := range s.entries {
			cp[k] = v
		}
		return cp, s.parsed, nil
	}
	return nil, idx, nil
}

func (p *Proxy) fetchAllTrajectoriesMaxAgeOpts(ctx context.Context, port int, token string, maxAge time.Duration, needBody bool) ([]byte, *allTrajectoriesParsed, error) {
	if port == 0 {
		return nil, nil, fmt.Errorf("antigravity upstream not connected")
	}
	s := &p.allTrajectories

	s.mu.Lock()
	if (s.body != nil || s.entries != nil) && s.port == port && s.token == token && time.Since(s.fetchedAt) < maxAge {
		if needBody && s.body == nil && s.entries != nil {
			// Copy map header under lock and marshal outside s.mu so large 500+ session
			// serialization never stalls concurrent readers or reactive summary updates.
			entriesCopy := make(map[string]json.RawMessage, len(s.entries))
			for k, v := range s.entries {
				entriesCopy[k] = v
			}
			var sorted []string
			if s.parsed != nil {
				sorted = s.parsed.sortedIDs
			}
			genAtRead := s.gen
			idx := s.parsed
			s.mu.Unlock()
			marshaled := marshalTrajectorySummariesMap(entriesCopy, sorted)
			s.mu.Lock()
			if s.gen == genAtRead && s.body == nil && s.entries != nil {
				s.body = marshaled
			}
			s.mu.Unlock()
			return marshaled, idx, nil
		}
		b, idx := s.body, s.parsed
		s.mu.Unlock()
		return b, idx, nil
	}
	f := s.flight
	if f == nil {
		f = &allTrajectoriesFlight{done: make(chan struct{})}
		s.flight = f
		gen := s.gen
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
			if err == nil {
				if s.gen == gen {
					s.port, s.token, s.entries, s.body, s.parsed, s.fetchedAt = port, token, entries, body, parsed, time.Now()
				} else if (s.body != nil || s.entries != nil) && s.port == port && s.token == token {
					entries = s.entries
					body = s.body
					parsed = s.parsed
				}
			}
			f.entries, f.body, f.parsed, f.err = entries, body, parsed, err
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
			return nil, nil, f.err
		}
		if needBody && f.body == nil && f.entries != nil {
			s.mu.Lock()
			if s.body != nil && s.port == port && s.token == token {
				b, idx := s.body, s.parsed
				s.mu.Unlock()
				return b, idx, nil
			}
			entriesCopy := make(map[string]json.RawMessage, len(f.entries))
			for k, v := range f.entries {
				entriesCopy[k] = v
			}
			var sorted []string
			if f.parsed != nil {
				sorted = f.parsed.sortedIDs
			}
			genAtRead := s.gen
			s.mu.Unlock()
			marshaled := marshalTrajectorySummariesMap(entriesCopy, sorted)
			s.mu.Lock()
			if s.gen == genAtRead && s.body == nil && s.entries != nil {
				s.body = marshaled
			}
			s.mu.Unlock()
			return marshaled, f.parsed, nil
		}
		return f.body, f.parsed, nil
	case <-ctx.Done():
		return nil, nil, ctx.Err()
	}
}

// invalidateAllTrajectories drops the cached snapshot; call after RPCs that mutate the list.
func (p *Proxy) invalidateAllTrajectories() {
	s := &p.allTrajectories
	s.mu.Lock()
	s.entries = nil
	s.body = nil
	s.parsed = nil
	s.gen++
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
		Title string `json:"title"`
	} `json:"annotations"`
}

func (p summaryFreshnessProbe) hasTitle() bool {
	if p.Annotations != nil && strings.TrimSpace(p.Annotations.Title) != "" {
		return true
	}
	return strings.TrimSpace(p.Summary) != ""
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

	// Same timestamp & stepCount: prefer an active running state or newly backfilled title.
	if cand.Status == "CASCADE_RUN_STATUS_RUNNING" && cur.Status != "CASCADE_RUN_STATUS_RUNNING" {
		return true
	}
	if cand.hasTitle() && !cur.hasTitle() {
		return true
	}
	return false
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
		p.summariesHub.WaitReady(ctx, port, 450*time.Millisecond)
	}

	hubEntries, hasHub := p.summariesHub.SnapshotEntries(port)
	gatBody, gatErr := p.fetchAllTrajectoriesUpstream(ctx, port, token)

	if hasHub && len(hubEntries) > 0 {
		if gatErr == nil && len(gatBody) > 0 {
			var env struct {
				TrajectorySummaries map[string]json.RawMessage `json:"trajectorySummaries"`
			}
			if json.Unmarshal(gatBody, &env) == nil && len(env.TrajectorySummaries) > 0 {
				var promoted map[string]json.RawMessage
				for id, raw := range env.TrajectorySummaries {
					prev, exists := hubEntries[id]
					if !exists || isCascadeRecentlyMutated(id) || isRawSummaryFresher(raw, prev) {
						hubEntries[id] = raw
						if !summaryJSONHasCloudFlag(prev) {
							if promoted == nil {
								promoted = make(map[string]json.RawMessage)
							}
							promoted[id] = raw
						}
					}
				}
				if len(promoted) > 0 {
					p.summariesHub.PromoteFresherLocalEntries(port, promoted)
				}
			}
		}
		return hubEntries, nil, nil
	}

	if gatErr != nil {
		return nil, nil, gatErr
	}

	// Fallback for Antigravity builds where JetboxSubscribeToSummaries is explicitly unsupported:
	// merge unloaded historical summaries from local conversation_summaries.db underneath RAM entries,
	// ONLY when localSummaries shares at least one conversation ID with upstream (confirming upstream
	// is backed by the same local data dir rather than an isolated mock/remote instance).
	if p.summariesHub.IsUnsupportedForPort(port) {
		var env struct {
			TrajectorySummaries map[string]json.RawMessage `json:"trajectorySummaries"`
		}
		if json.Unmarshal(gatBody, &env) == nil && len(env.TrajectorySummaries) > 0 {
			if localSummaries, lerr := FetchLocalConversationSummaries(ctx); lerr == nil && len(localSummaries) > 0 {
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
					added := false
					for id, item := range localSummaries {
						if _, exists := merged[id]; exists || IsDeletedCascade(id) {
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
	url := fmt.Sprintf("https://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", port)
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

	var raw []byte
	if allowFetch {
		subCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
		defer cancel()
		b, err := p.fetchAllTrajectoriesRawMaxAge(subCtx, port, token, 5*time.Second)
		if err != nil || len(b) == 0 {
			return nil
		}
		raw = b
	} else {
		s := &p.allTrajectories
		var entriesCopy map[string]json.RawMessage
		var sorted []string
		var genAtRead uint64
		s.mu.Lock()
		if (s.body != nil || s.entries != nil) && s.port == port && s.token == token && time.Since(s.fetchedAt) < 10*time.Second {
			if s.body != nil {
				raw = s.body
			} else if s.entries != nil {
				entriesCopy = make(map[string]json.RawMessage, len(s.entries))
				for k, v := range s.entries {
					entriesCopy[k] = v
				}
				if s.parsed != nil {
					sorted = s.parsed.sortedIDs
				}
				genAtRead = s.gen
			}
		}
		s.mu.Unlock()
		if len(raw) == 0 && entriesCopy != nil {
			marshaled := marshalTrajectorySummariesMap(entriesCopy, sorted)
			s.mu.Lock()
			if s.gen == genAtRead && s.body == nil && s.entries != nil {
				s.body = marshaled
			}
			s.mu.Unlock()
			raw = marshaled
		}
		if len(raw) == 0 {
			return nil
		}
	}

	var env struct {
		TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(raw, &env); err != nil || env.TrajectorySummaries == nil {
		return nil
	}

	hCtx := ctx
	if hCtx == nil {
		hCtx = context.Background()
	}
	EnrichSummariesHierarchy(hCtx, env.TrajectorySummaries)
	filterDeletedZombieSummaries(env.TrajectorySummaries)

	now := time.Now()
	// Build parent map for running/waiting subagent and Swarm propagation (including in-memory subagent links).
	parentMap := make(map[string]string, len(env.TrajectorySummaries))
	rootMap := make(map[string]string, len(env.TrajectorySummaries))
	rawStatuses := make(map[string]string, len(env.TrajectorySummaries))
	rawBusy := make(map[string]bool, len(env.TrajectorySummaries))
	rawModTimes := make(map[string]time.Time, len(env.TrajectorySummaries))
	subagentIDs := make(map[string]bool)
	for id, s := range env.TrajectorySummaries {
		if s == nil {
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
		}
		if pid := extractSummaryParentID(s); pid != "" {
			parentMap[id] = pid
		}
		if rid := extractSummaryRootID(s); rid != "" {
			rootMap[id] = rid
		}
	}
	for pid, children := range snapshotSubagentLinks() {
		for _, cid := range children {
			if parentMap[cid] == "" {
				parentMap[cid] = pid
			}
			if _, exists := env.TrajectorySummaries[cid]; exists {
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
			ps := env.TrajectorySummaries[pid]
			if ps == nil {
				break
			}
			if !isSubagentTrajectoryMap(ps, pid) && !subagentIDs[pid] {
				return pid
			}
			cur = pid
		}
		if rid := rootMap[id]; rid != "" && rid != id {
			if ps := env.TrajectorySummaries[rid]; ps != nil && !isSubagentTrajectoryMap(ps, rid) && !subagentIDs[rid] {
				return rid
			}
		}
		return ""
	}

	runningSubagentParents := make(map[string]bool)
	waitingSubagentParents := make(map[string]bool)
	for id, s := range env.TrajectorySummaries {
		if s == nil || IsDeletedCascade(id) {
			continue
		}
		if isSubagentTrajectoryMap(s, id) || subagentIDs[id] || parentMap[id] != "" {
			waitingSteps, _ := s["waitingSteps"].([]interface{})
			if len(waitingSteps) > 0 {
				if anc := resolveAncestor(id); anc != "" {
					waitingSubagentParents[anc] = true
				}
			}
			if rawStatuses[id] == "CASCADE_RUN_STATUS_RUNNING" || rawBusy[id] {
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

	out := &GatewaySummary{}
	for id, s := range env.TrajectorySummaries {
		if s == nil || IsDeletedCascade(id) || isSubagentTrajectoryMap(s, id) || subagentIDs[id] || isSideQuestionTrajectoryMap(s, id) {
			continue
		}
		ann, _ := s["annotations"].(map[string]interface{})
		archived := false
		if ann != nil {
			if a, ok := ann["archived"].(bool); ok {
				archived = a
			}
		}
		if !archived {
			if diskArchived, found := readAnnotationArchived(id); found && diskArchived {
				archived = true
			}
		}
		if archived {
			continue
		}

		status := rawStatuses[id]
		stepCount := 0
		if sc, ok := s["stepCount"].(float64); ok {
			stepCount = int(sc)
		}
		hasTitle := false
		if ann != nil {
			if t, ok := ann["title"].(string); ok && strings.TrimSpace(t) != "" {
				hasTitle = true
			}
		}
		if !hasTitle {
			if sm, ok := s["summary"].(string); ok && strings.TrimSpace(sm) != "" {
				hasTitle = true
			}
		}
		if stepCount == 0 && status != "CASCADE_RUN_STATUS_RUNNING" && !hasTitle {
			continue
		}

		out.TotalActive++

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
		if sw := InspectSwarmActivityForWatcher(id, rawStatuses, rawBusy, rawModTimes, now); sw != nil && sw.HasSwarm && sw.IsActivelyWorking() {
			isRunning = true
			working := sw.WorkingWorkerCount + sw.BusyWorkerCount
			if working <= 0 {
				working = 1
			}
			s["swarmWorkingCount"] = working
		}
		modStr, _ := s["lastModifiedTime"].(string)
		if entry, ok := defaultSummaryEnrichment.GetFresh(id, stepCount, modStr, status); ok {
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
		if isRunning && status != "CASCADE_RUN_STATUS_RUNNING" {
			s["hasRunningTasks"] = true
		}

		qCount := p.GetSummaryQueuedCount(id)
		if qCount > 0 {
			out.QueuedCount += qCount
		}
		cs := ComputeCanonicalSummaryState(s, qCount, now)
		switch cs.ResolvedStatus {
		case ResolvedStatusAction:
			out.ActionCount++
			out.PendingCount++
		case ResolvedStatusRunning:
			out.RunningCount++
		case ResolvedStatusError:
			out.ErrorCount++
		default:
			if cs.IsUnread {
				out.UnreadCount++
				out.PendingCount++
			}
		}
	}

	return out
}
