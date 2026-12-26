package proxy

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type atomicDuration struct {
	v atomic.Int64
}

func newAtomicDuration(d time.Duration) *atomicDuration {
	a := &atomicDuration{}
	a.v.Store(int64(d))
	return a
}

func (a *atomicDuration) Load() time.Duration {
	return time.Duration(a.v.Load())
}

func (a *atomicDuration) Store(d time.Duration) {
	a.v.Store(int64(d))
}

func (a *atomicDuration) Swap(d time.Duration) time.Duration {
	return time.Duration(a.v.Swap(int64(d)))
}

func pruneClosedDoneChannels(chs []chan struct{}) []chan struct{} {
	n := 0
	for _, ch := range chs {
		select {
		case <-ch:
		default:
			chs[n] = ch
			n++
		}
	}
	for i := n; i < len(chs); i++ {
		chs[i] = nil
	}
	return chs[:n]
}

func waitDoneChannels(chs []chan struct{}, maxWait time.Duration) {
	if len(chs) == 0 {
		return
	}
	deadline := time.NewTimer(maxWait)
	defer deadline.Stop()
	for _, ch := range chs {
		select {
		case <-ch:
		case <-deadline.C:
			return
		}
	}
}

var (
	agentStateStreamLinger = newAtomicDuration(2 * time.Second)
	reactiveRetryBaseDelay = newAtomicDuration(1500 * time.Millisecond)
	reactiveRetryMaxDelay  = newAtomicDuration(20 * time.Second)
)

type liveContextUsageSnapshot struct {
	usedTokens int64
	maxTokens  int64
	updatedAt  time.Time
}

type agentStateStreamSlot struct {
	cascadeID   string
	refs        int
	live        bool
	runGen      uint64
	cancel      context.CancelFunc
	lingerTimer *time.Timer
	usage       *liveContextUsageSnapshot
	status      string
	statusAt    time.Time
	port        int
}

// reactiveAgentStateHub maintains at most one long-lived upstream StreamAgentStateUpdates
// HTTP/2 Connect stream per active cascadeId, shared across all attached WebSocket clients.
// Zero value is ready to use.
type reactiveAgentStateHub struct {
	mu         sync.Mutex
	slots      map[string]*agentStateStreamSlot
	activeDone []chan struct{}
}

// Acquire increments the subscriber count for cascadeID and ensures a shared upstream
// StreamAgentStateUpdates stream is running. Call the returned release func on disconnect.
func (h *reactiveAgentStateHub) Acquire(p *Proxy, cascadeID string) func() {
	if cascadeID == "" || p == nil {
		return func() {}
	}
	h.mu.Lock()
	if h.slots == nil {
		h.slots = make(map[string]*agentStateStreamSlot)
	}
	slot, ok := h.slots[cascadeID]
	if !ok {
		slot = &agentStateStreamSlot{cascadeID: cascadeID}
		h.slots[cascadeID] = slot
	}
	slot.refs++
	if slot.lingerTimer != nil {
		slot.lingerTimer.Stop()
		slot.lingerTimer = nil
	}
	port, _ := p.ActiveUpstream()
	if slot.cancel == nil && port > 0 {
		h.startSlotLocked(p, slot, port)
	}
	h.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			h.release(cascadeID)
		})
	}
}

func (h *reactiveAgentStateHub) startSlotLocked(p *Proxy, slot *agentStateStreamSlot, port int) {
	ctx, cancel := context.WithCancel(context.Background())
	slot.runGen++
	gen := slot.runGen
	slot.cancel = cancel
	slot.port = port
	slot.live = false
	cid := slot.cascadeID
	done := make(chan struct{})
	h.activeDone = append(pruneClosedDoneChannels(h.activeDone), done)
	safeGo("reactiveAgentState.runSlot", func() {
		defer close(done)
		defer h.setSlotLive(slot, gen, false)
		h.runSlot(ctx, p, slot, gen, cid)
	})
}

func (h *reactiveAgentStateHub) release(cascadeID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	slot, ok := h.slots[cascadeID]
	if !ok {
		return
	}
	if slot.refs > 0 {
		slot.refs--
	}
	if slot.refs > 0 {
		return
	}
	if slot.lingerTimer != nil {
		slot.lingerTimer.Stop()
		slot.lingerTimer = nil
	}
	linger := agentStateStreamLinger.Load()
	if !slot.live || linger <= 0 {
		slot.runGen++
		if slot.cancel != nil {
			slot.cancel()
			slot.cancel = nil
		}
		slot.live = false
		delete(h.slots, cascadeID)
		return
	}
	slot.lingerTimer = time.AfterFunc(linger, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		cur, exists := h.slots[cascadeID]
		if !exists || cur != slot || cur.refs > 0 {
			return
		}
		cur.runGen++
		if cur.cancel != nil {
			cur.cancel()
			cur.cancel = nil
		}
		cur.live = false
		delete(h.slots, cascadeID)
	})
}

// StopAll immediately cancels all active upstream StreamAgentStateUpdates streams.
func (h *reactiveAgentStateHub) StopAll() {
	h.mu.Lock()
	for id, slot := range h.slots {
		if slot.lingerTimer != nil {
			slot.lingerTimer.Stop()
			slot.lingerTimer = nil
		}
		slot.runGen++
		if slot.cancel != nil {
			slot.cancel()
			slot.cancel = nil
		}
		slot.live = false
		if slot.refs == 0 {
			delete(h.slots, id)
		}
	}
	waitChs := h.activeDone
	h.activeDone = nil
	h.mu.Unlock()
	waitDoneChannels(waitChs, 2*time.Second)
}

// OnUpstreamChanged restarts active streams when language_server port changes or forceRestart is true.
func (h *reactiveAgentStateHub) OnUpstreamChanged(p *Proxy, newPort int, forceRestart bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for id, slot := range h.slots {
		if !forceRestart && slot.port == newPort && slot.cancel != nil {
			continue
		}
		slot.runGen++
		if slot.cancel != nil {
			slot.cancel()
			slot.cancel = nil
		}
		slot.live = false
		if slot.refs > 0 && newPort > 0 {
			h.startSlotLocked(p, slot, newPort)
		} else if slot.refs == 0 {
			if slot.lingerTimer != nil {
				slot.lingerTimer.Stop()
			}
			delete(h.slots, id)
		}
	}
}

// IsLive reports whether an active Connect stream is currently established for cascadeID.
func (h *reactiveAgentStateHub) IsLive(cascadeID string) bool {
	if cascadeID == "" {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if slot, ok := h.slots[cascadeID]; ok {
		return slot.live
	}
	return false
}

// LiveContextUsage returns the latest contextWindowUsage pushed by StreamAgentStateUpdates, if fresh.
func (h *reactiveAgentStateHub) LiveContextUsage(cascadeID string, maxAge time.Duration) (usedTokens int64, maxTokens int64, ok bool) {
	if cascadeID == "" {
		return 0, 0, false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	slot, exists := h.slots[cascadeID]
	if !exists || slot.usage == nil {
		return 0, 0, false
	}
	if maxAge > 0 && time.Since(slot.usage.updatedAt) > maxAge {
		return 0, 0, false
	}
	return slot.usage.usedTokens, slot.usage.maxTokens, slot.usage.usedTokens > 0 || slot.usage.maxTokens > 0
}

func (h *reactiveAgentStateHub) setSlotLive(slot *agentStateStreamSlot, gen uint64, live bool) {
	h.mu.Lock()
	if cur, ok := h.slots[slot.cascadeID]; ok && cur == slot && slot.runGen == gen {
		slot.live = live
	}
	h.mu.Unlock()
}

func (h *reactiveAgentStateHub) setSlotStatus(slot *agentStateStreamSlot, gen uint64, status string) {
	st := strings.TrimSpace(status)
	if slot == nil || st == "" {
		return
	}
	h.mu.Lock()
	if cur, ok := h.slots[slot.cascadeID]; ok && cur == slot && slot.runGen == gen {
		slot.status = st
		slot.statusAt = time.Now()
	}
	h.mu.Unlock()
}

// LiveStatus returns the latest status pushed by StreamAgentStateUpdates if the stream is active.
func (h *reactiveAgentStateHub) LiveStatus(cascadeID string) string {
	if cascadeID == "" {
		return ""
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	slot, ok := h.slots[cascadeID]
	if !ok || slot == nil || !slot.live || slot.status == "" {
		return ""
	}
	return slot.status
}

func (h *reactiveAgentStateHub) setSlotUsage(slot *agentStateStreamSlot, gen uint64, used, max int64) {
	if used <= 0 && max <= 0 {
		return
	}
	h.mu.Lock()
	if cur, ok := h.slots[slot.cascadeID]; ok && cur == slot && slot.runGen == gen {
		slot.usage = &liveContextUsageSnapshot{
			usedTokens: used,
			maxTokens:  max,
			updatedAt:  time.Now(),
		}
	}
	h.mu.Unlock()
}

func (h *reactiveAgentStateHub) runSlot(ctx context.Context, p *Proxy, slot *agentStateStreamSlot, gen uint64, cascadeID string) {
	defer h.setSlotLive(slot, gen, false)

	backoff := reactiveRetryBaseDelay.Load()
	for {
		if ctx.Err() != nil {
			return
		}
		port, token := p.ActiveUpstream()
		if port <= 0 {
			if !sleepContext(ctx, backoff) {
				return
			}
			continue
		}

		attemptStart := time.Now()
		_, supported := h.streamOnce(ctx, p, slot, gen, cascadeID, port, token)
		if ctx.Err() != nil {
			return
		}
		if !supported {
			// Non-Connect mock server or unsupported endpoint: back off quietly without spamming.
			if !sleepContext(ctx, reactiveRetryMaxDelay.Load()) {
				return
			}
			continue
		}
		if time.Since(attemptStart) >= remoteStreamHealthyMinDuration.Load() {
			backoff = reactiveRetryBaseDelay.Load()
		} else {
			backoff *= 2
			if maxDelay := reactiveRetryMaxDelay.Load(); backoff > maxDelay {
				backoff = maxDelay
			}
		}
		if !sleepContext(ctx, backoff) {
			return
		}
	}
}

func (h *reactiveAgentStateHub) streamOnce(
	ctx context.Context,
	p *Proxy,
	slot *agentStateStreamSlot,
	gen uint64,
	cascadeID string,
	port int,
	token string,
) (frames int, supported bool) {
	reqPayload := map[string]interface{}{
		"conversationId":                      cascadeID,
		"subscriberId":                        fmt.Sprintf("mgy-live-%s-%d", shortCascadeID(cascadeID), time.Now().UnixNano()),
		"initialStepsPageBounds":              map[string]int{"startIndex": 0, "endIndexExclusive": 0},
		"initialGeneratorMetadatasPageBounds": map[string]int{"startIndex": 0, "endIndexExclusive": 0},
		"initialExecutorMetadatasPageBounds":  map[string]int{"startIndex": 0, "endIndexExclusive": 0},
	}

	buf := GetSmallBuffer()
	var header [5]byte
	buf.Write(header[:])
	if err := json.NewEncoder(buf).Encode(reqPayload); err != nil {
		PutSmallBuffer(buf)
		return 0, true
	}
	binary.BigEndian.PutUint32(buf.Bytes()[1:5], uint32(buf.Len()-5))
	reqBytes := append([]byte(nil), buf.Bytes()...)
	PutSmallBuffer(buf)

	url := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/StreamAgentStateUpdates")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(reqBytes))
	if err != nil {
		return 0, true
	}
	req.Header.Set("Content-Type", "application/connect+json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}

	client := p.streamingHTTPClient()
	if client == nil {
		return 0, false
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, true
	}
	defer resp.Body.Close()

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if resp.StatusCode != http.StatusOK || !strings.Contains(ct, "application/connect") {
		drainResponseBody(resp.Body)
		return 0, false
	}

	for {
		flag, body, err := readConnectEnvelope(resp.Body)
		if err != nil {
			return frames, frames > 0
		}
		if flag != 0 {
			// End-of-stream trailer frame (flag == 2); check if upstream returned an error JSON.
			if bytes.Contains(body, []byte(`"unimplemented"`)) || bytes.Contains(body, []byte(`"deprecated"`)) {
				return frames, false
			}
			return frames, frames > 0
		}

		var state upstreamAgentStateUpdate
		if err := json.Unmarshal(body, &state); err != nil {
			continue
		}
		frames++
		if frames == 1 {
			h.setSlotLive(slot, gen, true)
		}

		// 1. Update live pending/queued messages cache directly from stream frame.
		if state.Update.PendingAgentMessagesUpdate != nil || len(state.Update.PendingAgentMessages) > 0 || frames == 1 {
			queuedItems, immItems := parseAgentStatePendingMessages(&state)
			setLivePendingMessagesCacheWithImmediate(cascadeID, queuedItems, immItems)
		}

		// 2. Capture live contextWindowUsage tokens and status if pushed by Antigravity 2.32+.
		if cwu := state.Update.ContextWindowUsage; cwu != nil {
			h.setSlotUsage(slot, gen, int64(cwu.EstimatedTokensUsed), int64(cwu.MaxContextTokens))
		}
		if st := strings.TrimSpace(state.Update.Status); st != "" {
			h.setSlotStatus(slot, gen, st)
		}

		// 3. On live delta frames (frames > 1), record dirty step bounds from mainTrajectoryUpdate.stepsUpdate
		// into trajCache so the next fetch can tail-patch [dirtyIdx:] via GetCascadeTrajectorySteps instead
		// of re-fetching the entire trajectory, then wake all WS stream listeners immediately.
		if frames > 1 {
			hasStepsUpdate := false
			dirtyIdx := -1
			totalLen := 0
			if mtu := state.Update.MainTrajectoryUpdate; mtu != nil && mtu.StepsUpdate != nil {
				hasStepsUpdate = true
				su := mtu.StepsUpdate
				totalLen = int(su.TotalLength)
				for _, idx := range su.Indices {
					iv := int(idx)
					if dirtyIdx < 0 || iv < dirtyIdx {
						dirtyIdx = iv
					}
				}
			}
			noteTrajectoryStepsDirty(cascadeID, hasStepsUpdate, dirtyIdx, totalLen, strings.TrimSpace(state.Update.Status))
			p.notifyStreamTouch(cascadeID)
		}
	}
}

// noteTrajectoryStepsDirty marks a cached trajectory entry stale and narrows the earliest dirty
// step index from StreamAgentStateUpdates.mainTrajectoryUpdate.stepsUpdate so fetchUpstreamTrajectoryUncached
// can patch [dirtyIdx:] via GetCascadeTrajectorySteps when totalLength >= cachedLen (falling back to a
// full fetch on shrink, revert, gap, or status transitions without stepsUpdate).
func noteTrajectoryStepsDirty(cascadeID string, hasStepsUpdate bool, dirtyIdx int, totalLen int, liveStatus string) {
	if cascadeID == "" {
		return
	}
	defaultTrajCache.trajCacheMu.Lock()
	if cached, ok := defaultTrajCache.trajCache[cascadeID]; ok && cached != nil {
		cached.fetchedAt = time.Time{}
		cached.dirtySeq++
		if liveStatus != "" {
			cached.liveStatus = liveStatus
		}
		cachedLen := 0
		if cached.data != nil {
			cachedLen = len(cached.data.Trajectory.Steps)
		}
		if hasStepsUpdate {
			if totalLen > 0 {
				if totalLen < cachedLen {
					// Shrink / revert: force full fetch.
					cached.dirtyFromIdx = trajDirtyFullFetch
				} else {
					cached.expectedTotalSteps = totalLen
				}
			}
			if cached.dirtyFromIdx != trajDirtyFullFetch {
				switch {
				case dirtyIdx >= 0 && dirtyIdx <= cachedLen:
					if cached.dirtyFromIdx == trajDirtyClean || dirtyIdx < cached.dirtyFromIdx {
						cached.dirtyFromIdx = dirtyIdx
					}
				case dirtyIdx < 0 && totalLen >= cachedLen && cachedLen > 0:
					// Total length grew/stayed without explicit indices: re-fetch from last step.
					cand := cachedLen - 1
					if cached.dirtyFromIdx == trajDirtyClean || cand < cached.dirtyFromIdx {
						cached.dirtyFromIdx = cand
					}
				case dirtyIdx > cachedLen:
					// Gap beyond cached length: force full fetch for consistency.
					cached.dirtyFromIdx = trajDirtyFullFetch
				default:
					cached.dirtyFromIdx = trajDirtyFullFetch
				}
			}
		} else {
			// Frame lacked stepsUpdate (status transition, pending queue, or contextWindowUsage).
			if liveStatus != "" && cached.data != nil && liveStatus != cached.data.Status {
				// Status changed (e.g. RUNNING -> IDLE/COMPLETED): do one authoritative full fetch
				// to sync final annotations/summary/title/status cleanly.
				cached.dirtyFromIdx = trajDirtyFullFetch
			} else if cached.dirtyFromIdx == trajDirtyClean && cachedLen > 0 {
				// Auxiliary-only frame while status unchanged: at most check the tail step.
				cached.dirtyFromIdx = cachedLen - 1
			}
		}
	}
	defaultTrajCache.trajCacheMu.Unlock()
}

// expireTrajectoryCacheFreshness marks a cached trajectory entry stale so the next
// fetchUpstreamTrajectoryWithMaxAge call refetches without breaking in-flight singleflight coalescing
// or invalidating unrelated cascades' in-flight fetches.
func expireTrajectoryCacheFreshness(cascadeID string) {
	if cascadeID == "" {
		return
	}
	defaultTrajCache.trajCacheMu.Lock()
	if cached, ok := defaultTrajCache.trajCache[cascadeID]; ok && cached != nil {
		cached.fetchedAt = time.Time{}
		cached.dirtySeq++
		cached.dirtyFromIdx = trajDirtyFullFetch
	}
	defaultTrajCache.trajCacheMu.Unlock()
}

// liveStreamAuxSignature summarizes live context-window usage and queued messages pushed via
// StreamAgentStateUpdates so HandleCascadeStream can preserve lastRawSig across touchCh wakeups
// while still pushing immediately when only queued messages or token usage change.
func (p *Proxy) liveStreamAuxSignature(cascadeID string) string {
	if cascadeID == "" {
		return ""
	}
	used, maxTok, _ := p.agentStateHub.LiveContextUsage(cascadeID, 0)
	pendingCacheMu.RLock()
	pe, hasPending := pendingCache[cascadeID]
	var qCount, immCount int
	var firstID, lastID, immLastID string
	if hasPending && pe != nil {
		qCount = len(pe.messages)
		if qCount > 0 {
			firstID = pe.messages[0].ID
			lastID = pe.messages[qCount-1].ID
		}
		immCount = len(pe.immediateMessages)
		if immCount > 0 {
			immLastID = pe.immediateMessages[immCount-1].ID
		}
	}
	pendingCacheMu.RUnlock()
	mqSig, managedOn, qMode := p.liveStreamQueueAuxSnapshot(cascadeID)
	strategy := p.GetMessageDeliveryStrategy()
	return fmt.Sprintf("%d/%d:%d:%s:%s|%d:%s|%s|%s:%t:%s", used, maxTok, qCount, firstID, lastID, immCount, immLastID, mqSig, strategy, managedOn, qMode)
}

func setLivePendingMessagesCache(cascadeID string, items []QueuedMessageItem) {
	setLivePendingMessagesCacheWithImmediate(cascadeID, items, nil)
}

func setLivePendingMessagesCacheWithImmediate(cascadeID string, items []QueuedMessageItem, immediate []QueuedMessageItem) {
	if cascadeID == "" {
		return
	}
	now := time.Now()
	pendingCacheMu.Lock()
	if len(pendingCache) >= maxPendingCacheEntries {
		for k, v := range pendingCache {
			if now.Sub(v.fetchedAt) >= pendingTTL {
				delete(pendingCache, k)
			}
		}
		if len(pendingCache) >= maxPendingCacheEntries {
			evicted := 0
			for k := range pendingCache {
				delete(pendingCache, k)
				evicted++
				if evicted >= maxPendingCacheEntries/2 {
					break
				}
			}
		}
	}
	pendingCache[cascadeID] = &pendingMessagesCacheEntry{
		fetchedAt:         now,
		messages:          items,
		immediateMessages: immediate,
	}
	pendingCacheMu.Unlock()
}
