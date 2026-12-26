package proxy

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	// ActiveTasksPrewarmTopN bounds how many active non-archived cascades the gateway will
	// pre-warm per event sweep so gateway CPU/memory stay flat even with 50+ concurrent tasks.
	ActiveTasksPrewarmTopN       = 10
	activePrewarmMaxConcurrency  = 2
	activePrewarmPerCascadeTTL   = 4 * time.Second
	activePrewarmSweepMinGap     = 3 * time.Second
	activePrewarmEntryFetchLimit = 10 * time.Second
	activePrewarmTrackedCap      = 256
)

type prewarmCandidate struct {
	id               string
	priority         int
	lastModifiedTime string
	sig              string
}

type prewarmRecord struct {
	sig      string
	warmedAt time.Time
}

type activePrewarmCoordinator struct {
	mu           sync.Mutex
	lastSweepAt  time.Time
	inFlight     map[string]bool
	records      map[string]prewarmRecord
	sem          chan struct{}
	warmFuncTest func(ctx context.Context, cascadeID string) // optional unit-test seam
}

var defaultActivePrewarm = newActivePrewarmCoordinator()

func newActivePrewarmCoordinator() *activePrewarmCoordinator {
	return &activePrewarmCoordinator{
		inFlight: make(map[string]bool),
		records:  make(map[string]prewarmRecord),
		sem:      make(chan struct{}, activePrewarmMaxConcurrency),
	}
}

func classifyPrewarmCandidate(id string, raw json.RawMessage) (prewarmCandidate, bool) {
	if strings.TrimSpace(id) == "" || IsDeletedCascade(id) {
		return prewarmCandidate{}, false
	}
	var s map[string]interface{}
	if err := json.Unmarshal(raw, &s); err != nil || s == nil {
		return prewarmCandidate{}, false
	}
	if _, hasSide := s["isSideQuestion"]; !hasSide && isSideQuestionTrajectoryMap(s, id) {
		s["isSideQuestion"] = true
	}
	if summaryBool(s, "projectArchived") {
		return prewarmCandidate{}, false
	}
	cs := ComputeCanonicalSummaryState(s, summaryInt(s, "queuedCount"), time.Now())
	if cs.IsArchived || cs.IsSubagent || cs.ActiveTier < 0 {
		return prewarmCandidate{}, false
	}
	// Map canonical activeTier (0=ACTION, 1=RUNNING, 2=ERROR, 3=UNREAD, 4=QUEUED) to descending priority (5..1).
	priority := 5 - cs.ActiveTier
	if priority < 1 {
		priority = 1
	}

	lastMod, _ := s["lastModifiedTime"].(string)
	stepCount := summaryStepCount(s["stepCount"])
	sig := cs.ResolvedStatus + "|" + lastMod + "|" + itoaFast(stepCount) + "|t" + itoaFast(cs.ActiveTier)
	if cs.IsWorking {
		sig += "|w"
	}
	if cs.IsUnread {
		sig += "|u"
	}
	if cs.QueuedCount > 0 {
		sig += "|q" + itoaFast(cs.QueuedCount)
	}
	return prewarmCandidate{
		id:               id,
		priority:         priority,
		lastModifiedTime: lastMod,
		sig:              sig,
	}, true
}

func itoaFast(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

type prewarmClassifyCacheEntry struct {
	rawHash  uint64
	cand     prewarmCandidate
	eligible bool
	cachedAt time.Time
}

const (
	prewarmClassifyCacheTTL = 15 * time.Second
	maxPrewarmClassifyCache = 4096
)

var (
	prewarmClassifyMu    sync.RWMutex
	prewarmClassifyCache = make(map[string]prewarmClassifyCacheEntry)
)

func classifyPrewarmCandidateCached(id string, raw json.RawMessage, now time.Time) (prewarmCandidate, bool) {
	if strings.TrimSpace(id) == "" || IsDeletedCascade(id) {
		return prewarmCandidate{}, false
	}
	rawHash := hashRawSummaryBytes(raw)
	prewarmClassifyMu.RLock()
	if ent, ok := prewarmClassifyCache[id]; ok && ent.rawHash == rawHash && now.Sub(ent.cachedAt) < prewarmClassifyCacheTTL {
		prewarmClassifyMu.RUnlock()
		return ent.cand, ent.eligible
	}
	prewarmClassifyMu.RUnlock()

	cand, eligible := classifyPrewarmCandidate(id, raw)
	prewarmClassifyMu.Lock()
	if len(prewarmClassifyCache) >= maxPrewarmClassifyCache {
		evicted := 0
		for k, v := range prewarmClassifyCache {
			if now.Sub(v.cachedAt) >= prewarmClassifyCacheTTL {
				delete(prewarmClassifyCache, k)
				evicted++
			}
		}
		if len(prewarmClassifyCache) >= maxPrewarmClassifyCache {
			for k := range prewarmClassifyCache {
				delete(prewarmClassifyCache, k)
				evicted++
				if evicted >= maxPrewarmClassifyCache/2 {
					break
				}
			}
		}
	}
	prewarmClassifyCache[id] = prewarmClassifyCacheEntry{
		rawHash:  rawHash,
		cand:     cand,
		eligible: eligible,
		cachedAt: now,
	}
	prewarmClassifyMu.Unlock()
	return cand, eligible
}

// selectTopPrewarmCandidates picks up to limit active non-archived cascades ranked by
// urgency (running > needs attention > recently active) and recency (lastModifiedTime desc).
func selectTopPrewarmCandidates(perID map[string]json.RawMessage, limit int) []prewarmCandidate {
	if len(perID) == 0 || limit <= 0 {
		return nil
	}
	now := time.Now()
	cands := make([]prewarmCandidate, 0, len(perID))
	for id, raw := range perID {
		if c, ok := classifyPrewarmCandidateCached(id, raw, now); ok {
			cands = append(cands, c)
		}
	}
	if len(cands) == 0 {
		return nil
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].priority != cands[j].priority {
			return cands[i].priority > cands[j].priority
		}
		if cands[i].lastModifiedTime != cands[j].lastModifiedTime {
			return cands[i].lastModifiedTime > cands[j].lastModifiedTime
		}
		return cands[i].id < cands[j].id
	})
	if len(cands) > limit {
		cands = cands[:limit]
	}
	return cands
}

// ScheduleActiveTasksPrewarm schedules an event-driven, rate-limited background trajectory warm
// for at most Top 10 active non-archived cascades whose summary signature changed.
// Does nothing when no /gateway/events subscribers are connected or no upstream is active.
func (p *Proxy) ScheduleActiveTasksPrewarm(perID map[string]json.RawMessage) {
	if p == nil || len(perID) == 0 {
		return
	}
	p.events.mu.Lock()
	hasSubs := len(p.events.subs) > 0
	p.events.mu.Unlock()
	if !hasSubs && defaultActivePrewarm.warmFuncTest == nil {
		return
	}
	p.scheduleActiveTasksPrewarmWithCoord(defaultActivePrewarm, perID)
}

func (p *Proxy) scheduleActiveTasksPrewarmWithCoord(coord *activePrewarmCoordinator, perID map[string]json.RawMessage) {
	if coord == nil || len(perID) == 0 {
		return
	}
	now := time.Now()
	coord.mu.Lock()
	if !coord.lastSweepAt.IsZero() && now.Sub(coord.lastSweepAt) < activePrewarmSweepMinGap {
		coord.mu.Unlock()
		return
	}
	coord.lastSweepAt = now
	coord.mu.Unlock()

	candidates := selectTopPrewarmCandidates(perID, ActiveTasksPrewarmTopN)
	if len(candidates) == 0 {
		return
	}

	activeStreamID := ""
	if p != nil {
		activeStreamID, _ = p.ActiveStream()
	}

	var toWarm []prewarmCandidate
	coord.mu.Lock()
	if len(coord.records) > activePrewarmTrackedCap {
		cutoff := now.Add(-15 * time.Minute)
		for k, rec := range coord.records {
			if rec.warmedAt.Before(cutoff) {
				delete(coord.records, k)
			}
		}
	}
	for _, c := range candidates {
		if c.id == activeStreamID {
			// Active WebSocket stream already keeps this cascade hot.
			continue
		}
		if coord.inFlight[c.id] {
			continue
		}
		if rec, ok := coord.records[c.id]; ok {
			// Skip if signature is unchanged and already warmed recently.
			if rec.sig == c.sig {
				continue
			}
			if now.Sub(rec.warmedAt) < activePrewarmPerCascadeTTL {
				continue
			}
		}
		coord.inFlight[c.id] = true
		toWarm = append(toWarm, c)
	}
	coord.mu.Unlock()

	if len(toWarm) == 0 {
		return
	}

	for _, cand := range toWarm {
		c := cand
		safeGo("activePrewarm.worker", func() {
			coord.sem <- struct{}{}
			defer func() {
				<-coord.sem
				coord.mu.Lock()
				delete(coord.inFlight, c.id)
				coord.records[c.id] = prewarmRecord{sig: c.sig, warmedAt: time.Now()}
				coord.mu.Unlock()
			}()

			ctx, cancel := context.WithTimeout(context.Background(), activePrewarmEntryFetchLimit)
			defer cancel()

			if coord.warmFuncTest != nil {
				coord.warmFuncTest(ctx, c.id)
				return
			}
			if p == nil {
				return
			}
			port, token := p.ActiveUpstream()
			if port <= 0 {
				return
			}
			resp, err := p.fetchUpstreamTrajectoryWithMaxAgeContext(ctx, c.id, port, token, 2*time.Second)
			if err == nil && resp != nil {
				// Pre-parse TrajectoryDetails into cache so client /gateway/cascade/messages
				// prefetch and WS init hit warm memory in <2ms.
				_ = p.ParseTrajectoryDetailsCached(resp)
			}
		})
	}
}
