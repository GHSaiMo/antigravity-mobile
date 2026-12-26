package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	enrichedListCacheTTL          = 2 * time.Second
	maxSummariesDeltaItems        = 25
	maxSummariesDeltaBytes        = 256 * 1024
	maxEnrichedListVariants       = 24
	maxPerIDEnrichedCacheEntries  = 8192
	perIDEnrichedActiveTTL        = 15 * time.Second
	perIDEnrichedArchivedTTL      = 60 * time.Second
)

// summariesDeltaMinSpacing coalesces rapid back-to-back reactive summary bursts inside the
// single delta worker while preserving 0ms latency for the first update after idle.
var summariesDeltaMinSpacing = 120 * time.Millisecond

type perIDEnrichedSummaryKey struct {
	id         string
	variant    string
	port       int
	rawHash    uint64
	enrichSig  uint64
}

type perIDEnrichedSummaryEntry struct {
	key               perIDEnrichedSummaryKey
	marshaled         json.RawMessage
	isArchived        bool
	isProjectArchived bool
	filteredOut       bool
	inspectedFresh    bool
	hasError          bool
	needsInput        bool
	isLikelyUnread    bool
	wasUntitled       bool
	isCloud           bool
	cachedAt          time.Time
}

type enrichedListCacheKey struct {
	variant             string
	port                int
	token               string
	rawListSig          uint64
	archivedProjectsSig uint64
	enrichmentVer       uint64
	invalidationGen     uint64
}

type enrichedListCacheEntry struct {
	key           enrichedListCacheKey
	respBytes     []byte
	etag          string
	archivedCount int
	cachedAt      time.Time
}

type pendingDeltaWork struct {
	prevRev         uint64
	newRev          uint64
	needFullDelta   bool
	needActiveDelta bool
}

// enrichedListCache memoizes the enriched GetAllCascadeTrajectories response per client variant
// ("api", "api-active", "desktop", "widget") and maintains the per-cascade JSON baselines used to
// compute lightweight incremental summaries_delta frames for /gateway/events?delta=1 subscribers.
type enrichedListCache struct {
	mu                     sync.Mutex
	invalidationGen        uint64
	perIDGlobalGen         atomic.Uint64
	variants               map[string]*enrichedListCacheEntry
	perIDMu                sync.RWMutex
	perIDEntries           map[string]*perIDEnrichedSummaryEntry // key: variant + "\x00" + id
	perIDHits              atomic.Uint64
	perIDMisses            atomic.Uint64
	lastDeltaRev           uint64
	lastDeltaItems         map[string]json.RawMessage
	lastActiveDeltaRev     uint64
	lastActiveDeltaItems   map[string]json.RawMessage
	lastActiveArchivedCnt  int
	hasActiveArchivedCount bool
	deltaWorkerRunning     bool
	pendingDelta           *pendingDeltaWork
}

func (c *enrichedListCache) bumpPerIDGen() {
	c.perIDGlobalGen.Add(1)
}

func (c *enrichedListCache) currentPerIDGen() uint64 {
	return c.perIDGlobalGen.Load()
}

func perIDCacheMapKey(variant, id string) string {
	return variant + "\x00" + id
}

func (c *enrichedListCache) getPerID(
	id, variant string,
	port int,
	rawHash, enrichSig uint64,
	now time.Time,
) (*perIDEnrichedSummaryEntry, bool) {
	mk := perIDCacheMapKey(variant, id)
	c.perIDMu.RLock()
	ent, ok := c.perIDEntries[mk]
	c.perIDMu.RUnlock()
	if !ok || ent == nil {
		return nil, false
	}
	if ent.key.port != port || ent.key.rawHash != rawHash || ent.key.enrichSig != enrichSig {
		return nil, false
	}
	ttl := perIDEnrichedActiveTTL
	if ent.isArchived || ent.isProjectArchived {
		ttl = perIDEnrichedArchivedTTL
	}
	if now.Sub(ent.cachedAt) >= ttl {
		return nil, false
	}
	c.perIDHits.Add(1)
	return ent, true
}

func (c *enrichedListCache) putPerIDBatch(items []*perIDEnrichedSummaryEntry) {
	if len(items) == 0 {
		return
	}
	c.perIDMu.Lock()
	if c.perIDEntries == nil {
		c.perIDEntries = make(map[string]*perIDEnrichedSummaryEntry, len(items)*2)
	}
	if len(c.perIDEntries)+len(items) >= maxPerIDEnrichedCacheEntries {
		now := time.Now()
		for k, v := range c.perIDEntries {
			ttl := perIDEnrichedActiveTTL
			if v.isArchived || v.isProjectArchived {
				ttl = perIDEnrichedArchivedTTL
			}
			if now.Sub(v.cachedAt) >= ttl {
				delete(c.perIDEntries, k)
			}
		}
		if len(c.perIDEntries)+len(items) >= maxPerIDEnrichedCacheEntries {
			evictTarget := len(c.perIDEntries) / 2
			evicted := 0
			for k := range c.perIDEntries {
				delete(c.perIDEntries, k)
				evicted++
				if evicted >= evictTarget {
					break
				}
			}
		}
	}
	for _, ent := range items {
		if ent == nil {
			continue
		}
		c.perIDEntries[perIDCacheMapKey(ent.key.variant, ent.key.id)] = ent
	}
	c.perIDMu.Unlock()
}

// sweepExpired removes expired per-ID summary entries and stale variant snapshots.
func (c *enrichedListCache) sweepExpired(now time.Time) int {
	if c == nil {
		return 0
	}
	if now.IsZero() {
		now = time.Now()
	}
	removed := 0
	c.perIDMu.Lock()
	for k, v := range c.perIDEntries {
		if v == nil {
			delete(c.perIDEntries, k)
			removed++
			continue
		}
		ttl := perIDEnrichedActiveTTL
		if v.isArchived || v.isProjectArchived {
			ttl = perIDEnrichedArchivedTTL
		}
		if now.Sub(v.cachedAt) >= ttl {
			delete(c.perIDEntries, k)
			removed++
		}
	}
	c.perIDMu.Unlock()

	c.mu.Lock()
	for k, v := range c.variants {
		if v == nil || now.Sub(v.cachedAt) >= enrichedListCacheTTL {
			delete(c.variants, k)
			removed++
		}
	}
	c.mu.Unlock()
	return removed
}

func (c *enrichedListCache) currentGen() uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.invalidationGen
}

func (c *enrichedListCache) invalidate() {
	c.mu.Lock()
	c.invalidationGen++
	if c.variants != nil {
		clear(c.variants)
	}
	c.mu.Unlock()
}

func (c *enrichedListCache) get(key enrichedListCacheKey) ([]byte, string, int, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.variants == nil {
		return nil, "", 0, false
	}
	entry, ok := c.variants[key.variant]
	if !ok || entry == nil {
		return nil, "", 0, false
	}
	if entry.key != key || time.Since(entry.cachedAt) >= enrichedListCacheTTL {
		return nil, "", 0, false
	}
	return entry.respBytes, entry.etag, entry.archivedCount, true
}

func (c *enrichedListCache) put(key enrichedListCacheKey, respBytes []byte, etag string, archivedCount int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if key.invalidationGen != c.invalidationGen {
		return
	}
	if c.variants == nil {
		c.variants = make(map[string]*enrichedListCacheEntry, 4)
	}
	now := time.Now()
	if _, exists := c.variants[key.variant]; !exists && len(c.variants) >= maxEnrichedListVariants {
		for k, v := range c.variants {
			if v == nil || now.Sub(v.cachedAt) >= enrichedListCacheTTL {
				delete(c.variants, k)
			}
		}
		if len(c.variants) >= maxEnrichedListVariants {
			var oldestKey string
			var oldestAt time.Time
			for k, v := range c.variants {
				if oldestKey == "" || v == nil || v.cachedAt.Before(oldestAt) {
					oldestKey = k
					if v != nil {
						oldestAt = v.cachedAt
					} else {
						oldestAt = time.Time{}
					}
				}
			}
			if oldestKey != "" {
				delete(c.variants, oldestKey)
			}
		}
	}
	c.variants[key.variant] = &enrichedListCacheEntry{
		key:           key,
		respBytes:     respBytes,
		etag:          etag,
		archivedCount: archivedCount,
		cachedAt:      now,
	}
}

func (c *enrichedListCache) seedDeltaBaseline(rev uint64, items map[string]json.RawMessage) {
	if items == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.lastDeltaItems == nil || rev >= c.lastDeltaRev {
		c.lastDeltaItems = items
		c.lastDeltaRev = rev
	}
}

func (c *enrichedListCache) seedActiveDeltaBaseline(rev uint64, items map[string]json.RawMessage, archivedCount int) {
	if items == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.lastActiveDeltaItems == nil || rev >= c.lastActiveDeltaRev {
		c.lastActiveDeltaItems = items
		c.lastActiveDeltaRev = rev
		c.lastActiveArchivedCnt = archivedCount
		c.hasActiveArchivedCount = true
	}
}

func diffSummaryItemMaps(prevRev uint64, prevItems, nextItems map[string]json.RawMessage, archivedCount *int) *SummariesDeltaPayload {
	upserted := make(map[string]json.RawMessage)
	var removed []string
	totalBytes := 0

	for id, raw := range nextItems {
		if prevRaw, ok := prevItems[id]; !ok || !bytes.Equal(prevRaw, raw) {
			upserted[id] = raw
			totalBytes += len(id) + len(raw) + 8
			if len(upserted) > maxSummariesDeltaItems || totalBytes > maxSummariesDeltaBytes {
				return nil
			}
		}
	}
	for id := range prevItems {
		if _, ok := nextItems[id]; !ok {
			removed = append(removed, id)
			totalBytes += len(id) + 4
			if len(upserted)+len(removed) > maxSummariesDeltaItems || totalBytes > maxSummariesDeltaBytes {
				return nil
			}
		}
	}
	if len(removed) > 1 {
		sort.Strings(removed)
	}
	return &SummariesDeltaPayload{
		BaseRev:       prevRev,
		Upserted:      upserted,
		Removed:       removed,
		ArchivedCount: archivedCount,
	}
}

func (c *enrichedListCache) computeDelta(prevRev, newRev uint64, nextItems map[string]json.RawMessage) *SummariesDeltaPayload {
	if nextItems == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	prevItems := c.lastDeltaItems
	baseRev := c.lastDeltaRev
	c.lastDeltaItems = nextItems
	c.lastDeltaRev = newRev

	if prevItems == nil || baseRev != prevRev {
		return nil
	}
	return diffSummaryItemMaps(prevRev, prevItems, nextItems, nil)
}

func (c *enrichedListCache) computeActiveDelta(prevRev, newRev uint64, nextItems map[string]json.RawMessage, archivedCount int) *SummariesDeltaPayload {
	if nextItems == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	prevItems := c.lastActiveDeltaItems
	baseRev := c.lastActiveDeltaRev
	c.lastActiveDeltaItems = nextItems
	c.lastActiveDeltaRev = newRev
	c.lastActiveArchivedCnt = archivedCount
	c.hasActiveArchivedCount = true

	if prevItems == nil || baseRev != prevRev {
		return nil
	}
	ac := archivedCount
	return diffSummaryItemMaps(prevRev, prevItems, nextItems, &ac)
}

func computeWeakETag(body []byte) string {
	h := fnv.New64a()
	_, _ = h.Write(body)
	return fmt.Sprintf(`W/"mgy-%016x-%x"`, h.Sum64(), len(body))
}

func etagMatches(ifNoneMatch, etag string) bool {
	if strings.TrimSpace(ifNoneMatch) == "" || etag == "" {
		return false
	}
	norm := func(s string) string {
		s = strings.TrimSpace(s)
		if strings.HasPrefix(s, "W/") || strings.HasPrefix(s, "w/") {
			s = strings.TrimSpace(s[2:])
		}
		return s
	}
	target := norm(etag)
	for _, part := range strings.Split(ifNoneMatch, ",") {
		p := strings.TrimSpace(part)
		if p == "*" || norm(p) == target {
			return true
		}
	}
	return false
}

// marshalSummariesByID marshals each cascade summary once into deterministic canonical JSON
// (Go's json.Marshal sorts map keys) and simultaneously constructs the full trajectorySummaries
// JSON object byte slice, avoiding double encoding while producing per-ID entries for delta diffing.
func marshalSummariesByID(summaries map[string]map[string]interface{}) (map[string]json.RawMessage, json.RawMessage, error) {
	ids := make([]string, 0, len(summaries))
	for id := range summaries {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	perID := make(map[string]json.RawMessage, len(ids))
	total := 4
	for _, id := range ids {
		b, err := json.Marshal(summaries[id])
		if err != nil {
			return nil, nil, err
		}
		perID[id] = json.RawMessage(b)
		total += len(id) + len(b) + 6
	}

	var buf bytes.Buffer
	buf.Grow(total)
	buf.WriteByte('{')
	for i, id := range ids {
		if i > 0 {
			buf.WriteByte(',')
		}
		buf.WriteString(strconv.Quote(id))
		buf.WriteByte(':')
		buf.Write(perID[id])
	}
	buf.WriteByte('}')
	out := make([]byte, buf.Len())
	copy(out, buf.Bytes())
	return perID, json.RawMessage(out), nil
}

// assembleSummariesObjectJSON stitches pre-marshaled per-ID canonical JSON values into a single
// deterministic JSON object string in sorted ID order without re-marshaling unchanged entries.
func assembleSummariesObjectJSON(perID map[string]json.RawMessage) json.RawMessage {
	ids := make([]string, 0, len(perID))
	total := 4
	for id, raw := range perID {
		ids = append(ids, id)
		total += len(id) + len(raw) + 6
	}
	sort.Strings(ids)

	var buf bytes.Buffer
	buf.Grow(total)
	buf.WriteByte('{')
	for i, id := range ids {
		if i > 0 {
			buf.WriteByte(',')
		}
		buf.WriteString(strconv.Quote(id))
		buf.WriteByte(':')
		buf.Write(perID[id])
	}
	buf.WriteByte('}')
	out := make([]byte, buf.Len())
	copy(out, buf.Bytes())
	return json.RawMessage(out)
}

func (p *Proxy) invalidateEnrichedListCache() {
	if p == nil {
		return
	}
	p.enrichedList.invalidate()
}

// observeListSignature records a new raw list signature and, when delta subscribers are active,
// computes and publishes a lightweight summaries_delta frame (falling back safely to "changed").
func (p *Proxy) observeListSignature(ctx context.Context, sig uint64) {
	if p == nil {
		return
	}
	changed, prevRev, newRev, needFullDelta, needActiveDelta := p.events.observeWithDelta(sig)
	if !changed || (!needFullDelta && !needActiveDelta) {
		return
	}
	p.scheduleSummariesDelta(prevRev, newRev, needFullDelta, needActiveDelta)
}

// notifyEnrichedListChanged invalidates the enriched list cache, advances rev, and either pushes
// an incremental summaries_delta to delta-capable subscribers or wakes them with "changed".
func (p *Proxy) notifyEnrichedListChanged() {
	if p == nil {
		return
	}
	p.invalidateEnrichedListCache()
	prevRev, newRev, needFullDelta, needActiveDelta := p.events.notifyEnrichedChangeWithDelta()
	if !needFullDelta && !needActiveDelta {
		return
	}
	p.scheduleSummariesDelta(prevRev, newRev, needFullDelta, needActiveDelta)
}

// scheduleSummariesDelta serializes delta computation behind a single-slot coalescing worker
// (at most 1 running + 1 pending coalesced latest rev) so rapid bursts never race out-of-order.
func (p *Proxy) scheduleSummariesDelta(prevRev, newRev uint64, needFullDelta, needActiveDelta bool) {
	if p == nil || (!needFullDelta && !needActiveDelta) {
		return
	}
	c := &p.enrichedList
	c.mu.Lock()
	if c.pendingDelta == nil {
		c.pendingDelta = &pendingDeltaWork{
			prevRev:         prevRev,
			newRev:          newRev,
			needFullDelta:   needFullDelta,
			needActiveDelta: needActiveDelta,
		}
	} else {
		if prevRev < c.pendingDelta.prevRev {
			c.pendingDelta.prevRev = prevRev
		}
		if newRev > c.pendingDelta.newRev {
			c.pendingDelta.newRev = newRev
		}
		c.pendingDelta.needFullDelta = c.pendingDelta.needFullDelta || needFullDelta
		c.pendingDelta.needActiveDelta = c.pendingDelta.needActiveDelta || needActiveDelta
	}
	if c.deltaWorkerRunning {
		c.mu.Unlock()
		return
	}
	c.deltaWorkerRunning = true
	c.mu.Unlock()

	safeGo("enrichedList.deltaWorker", p.runSummariesDeltaWorker)
}

func (p *Proxy) runSummariesDeltaWorker() {
	c := &p.enrichedList
	defer func() {
		c.mu.Lock()
		c.deltaWorkerRunning = false
		c.mu.Unlock()
	}()
	var lastRunAt time.Time
	for {
		c.mu.Lock()
		work := c.pendingDelta
		if work == nil {
			c.deltaWorkerRunning = false
			c.mu.Unlock()
			return
		}
		spacing := summariesDeltaMinSpacing
		if spacing > 0 && !lastRunAt.IsZero() {
			if wait := spacing - time.Since(lastRunAt); wait > 0 {
				// Leave work queued so any additional reactive frames arriving during the brief
				// coalescing window merge into the same pendingDelta batch.
				c.mu.Unlock()
				time.Sleep(wait)
				continue
			}
		}
		c.pendingDelta = nil
		c.mu.Unlock()

		lastRunAt = time.Now()
		p.computeAndPublishSummariesDelta(context.Background(), work.prevRev, work.newRev, work.needFullDelta, work.needActiveDelta)
	}
}

func (p *Proxy) computeAndPublishSummariesDelta(ctx context.Context, prevRev, newRev uint64, needFullDelta, needActiveDelta bool) {
	port, token := p.ActiveUpstream()
	if port == 0 {
		p.events.wakeDeltaSubs()
		return
	}
	cctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	rawEntries, idx, err := p.fetchAllTrajectoriesEntriesMaxAge(cctx, port, token, allTrajectoriesTTL)
	if err != nil || len(rawEntries) == 0 {
		p.events.wakeDeltaSubs()
		return
	}

	var fullDelta, activeDelta *SummariesDeltaPayload
	var prewarmSource map[string]json.RawMessage
	if needFullDelta {
		_, fullPerID, activePerID, archivedCount, err := p.enrichRawTrajectoriesEntries(
			cctx, rawEntries, nil, idx, port, token, true, false, false, false, "", needActiveDelta,
		)
		if err == nil && fullPerID != nil {
			fullDelta = p.enrichedList.computeDelta(prevRev, newRev, fullPerID)
			if needActiveDelta && activePerID != nil {
				activeDelta = p.enrichedList.computeActiveDelta(prevRev, newRev, activePerID, archivedCount)
				prewarmSource = activePerID
			} else {
				prewarmSource = fullPerID
			}
		}
	} else if needActiveDelta {
		_, activePerID, _, archivedCount, err := p.enrichRawTrajectoriesEntries(
			cctx, rawEntries, nil, idx, port, token, true, false, true, false, "", false,
		)
		if err == nil && activePerID != nil {
			activeDelta = p.enrichedList.computeActiveDelta(prevRev, newRev, activePerID, archivedCount)
			prewarmSource = activePerID
		}
	}
	prefs := p.AIAssistPrefs()
	aiAvail := p.IsTranslationAvailable()
	allowDelta := buildSummariesDeltaLocaleFilter(prefs, aiAvail)
	p.events.publishSummariesDeltasWithFilter(newRev, fullDelta, activeDelta, allowDelta)
	if len(prewarmSource) > 0 {
		p.ScheduleActiveTasksPrewarm(prewarmSource)
	}
}

// buildSummariesDeltaLocaleFilter returns a subscriber locale filter for shared summaries_delta
// broadcasts when AI title translation is enabled. Even when the gateway's default (empty hint)
// resolution is untranslated English (e.g. English host with TitleTranslateLang == ""), non-English
// subscribers whose effective target language differs must fall back to "changed" instead of
// having their translated titles overwritten by raw English deltas.
func buildSummariesDeltaLocaleFilter(prefs AIAssistPrefs, aiAvail bool) func(string) bool {
	if !prefs.TitleTranslateEnabled || !aiAvail {
		return nil
	}
	deltaTitleLang := ""
	if tl, _, ok := resolveLiveTranslateTargetLang(prefs, ""); ok {
		deltaTitleLang = tl
	}
	return func(subLangHint string) bool {
		subTitleLang := ""
		if tl, _, ok := resolveLiveTranslateTargetLang(prefs, subLangHint); ok {
			subTitleLang = tl
		}
		return subTitleLang == deltaTitleLang
	}
}
