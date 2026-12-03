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
	"time"
)

const (
	enrichedListCacheTTL   = 2 * time.Second
	maxSummariesDeltaItems = 25
	maxSummariesDeltaBytes = 256 * 1024
)

type enrichedListCacheKey struct {
	variant         string
	port            int
	token           string
	rawListSig      uint64
	enrichmentVer   uint64
	invalidationGen uint64
}

type enrichedListCacheEntry struct {
	key       enrichedListCacheKey
	respBytes []byte
	etag      string
	cachedAt  time.Time
}

// enrichedListCache memoizes the enriched GetAllCascadeTrajectories response per client variant
// ("api", "desktop", "widget") and maintains the per-cascade JSON baseline used to compute
// lightweight incremental summaries_delta frames for /gateway/events?delta=1 subscribers.
type enrichedListCache struct {
	mu              sync.Mutex
	invalidationGen uint64
	variants        map[string]*enrichedListCacheEntry
	lastDeltaRev    uint64
	lastDeltaItems  map[string]json.RawMessage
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

func (c *enrichedListCache) get(key enrichedListCacheKey) ([]byte, string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.variants == nil {
		return nil, "", false
	}
	entry, ok := c.variants[key.variant]
	if !ok || entry == nil {
		return nil, "", false
	}
	if entry.key != key || time.Since(entry.cachedAt) >= enrichedListCacheTTL {
		return nil, "", false
	}
	return entry.respBytes, entry.etag, true
}

func (c *enrichedListCache) put(key enrichedListCacheKey, respBytes []byte, etag string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if key.invalidationGen != c.invalidationGen {
		return
	}
	if c.variants == nil {
		c.variants = make(map[string]*enrichedListCacheEntry, 3)
	}
	c.variants[key.variant] = &enrichedListCacheEntry{
		key:       key,
		respBytes: respBytes,
		etag:      etag,
		cachedAt:  time.Now(),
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
		BaseRev:  prevRev,
		Upserted: upserted,
		Removed:  removed,
	}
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
	changed, prevRev, newRev, needDelta := p.events.observeWithDelta(sig)
	if !changed || !needDelta {
		return
	}
	go p.computeAndPublishSummariesDelta(context.Background(), prevRev, newRev)
}

// notifyEnrichedListChanged invalidates the enriched list cache, advances rev, and either pushes
// an incremental summaries_delta to delta-capable subscribers or wakes them with "changed".
func (p *Proxy) notifyEnrichedListChanged() {
	if p == nil {
		return
	}
	p.invalidateEnrichedListCache()
	prevRev, newRev, needDelta := p.events.notifyEnrichedChangeWithDelta()
	if !needDelta {
		return
	}
	go p.computeAndPublishSummariesDelta(context.Background(), prevRev, newRev)
}

func (p *Proxy) computeAndPublishSummariesDelta(ctx context.Context, prevRev, newRev uint64) {
	port, token := p.ActiveUpstream()
	if port == 0 {
		p.events.wakeDeltaSubs()
		return
	}
	cctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	snap, _, err := p.fetchAllTrajectoriesMaxAge(cctx, port, token, allTrajectoriesTTL)
	if err != nil || len(snap) == 0 {
		p.events.wakeDeltaSubs()
		return
	}
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(snap, &rawMap); err != nil {
		p.events.wakeDeltaSubs()
		return
	}
	_, perID, err := p.enrichRawTrajectoriesMap(cctx, rawMap, port, token, true, false, false)
	if err != nil || perID == nil {
		p.events.wakeDeltaSubs()
		return
	}
	delta := p.enrichedList.computeDelta(prevRev, newRev, perID)
	if delta == nil {
		p.events.wakeDeltaSubs()
		return
	}
	p.events.publishSummariesDelta(newRev, delta)
}
