package proxy

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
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

		framesRead, supported := h.streamOnce(ctx, p, slot, gen, cascadeID, port, token)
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
		if framesRead > 0 {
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

	url := fmt.Sprintf("https://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/StreamAgentStateUpdates", port)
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
	mqSig := p.ManagedQueueSignature(cascadeID)
	strategy := p.GetMessageDeliveryStrategy()
	managedOn := p.GetManagedQueueEnabled()
	qMode := p.GetQueueMode(cascadeID)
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

// ---------------------------------------------------------------------------
// Global Shared JetboxSubscribeToSummaries Reactive Hub
// ---------------------------------------------------------------------------

type summarySub struct {
	wake chan struct{}
}

const (
	summariesInitialChunkSize = 100

	backendTypeLocal            = "BACKEND_TYPE_LOCAL"
	backendTypeRemoteAICode     = "BACKEND_TYPE_REMOTE_AICODE"
	backendTypeRemoteEnterprise = "BACKEND_TYPE_REMOTE_ENTERPRISE"
	backendTypeRemoteControl    = "BACKEND_TYPE_REMOTE_CONTROL"
)

var (
	summariesBurstIdleDelay = newAtomicDuration(120 * time.Millisecond)
	remoteSummaryBackends   = []string{
		backendTypeRemoteAICode,
		backendTypeRemoteEnterprise,
		backendTypeRemoteControl,
	}
	remoteCloudAvailableIdleDelay   = newAtomicDuration(250 * time.Millisecond)
	remoteProbePreconditionMaxDelay = newAtomicDuration(60 * time.Second)
	remoteProbeWakeMinInterval      = newAtomicDuration(3 * time.Second)
	remoteStreamHealthyMinDuration  = newAtomicDuration(15 * time.Second)
)

type remoteStreamOutcome int

const (
	remoteStreamRetry remoteStreamOutcome = iota
	remoteStreamPrecondition
	remoteStreamPermanentError
)

func isCloudBackendType(backend string) bool {
	return backend == backendTypeRemoteAICode || backend == backendTypeRemoteEnterprise
}

// reactiveSummariesHub maintains the upstream JetboxSubscribeToSummaries Connect streams
// (primary local stream + optional cloud / remote-control companion streams).
// Once started via EnsureStarted (on upstream connect) or Acquire (events/watcher subscriber),
// it accumulates the full chunked initial summary burst atomically and streams incremental deltas
// so the gateway always has the complete conversation list (including cloud conversations).
type reactiveSummariesHub struct {
	mu               sync.Mutex
	subs             map[*summarySub]struct{}
	keepAlive        bool
	live             bool
	runGen           uint64
	ready            bool
	unsupported      bool
	readyCh          chan struct{}
	port             int
	cancel           context.CancelFunc
	entries          map[string]json.RawMessage
	entriesByBackend map[string]map[string]json.RawMessage
	gatOnlyIDs        map[string]struct{}
	cloudIDs          map[string]string
	remoteAvailable     map[string]bool
	remoteUnsupported   map[string]bool
	remoteProbeWakeCh   map[string]chan struct{}
	remoteProbeLastWake time.Time
	activeDone          []chan struct{}
}

// SubscribeSummaryUpdates registers a listener for real-time summary updates via JetboxSubscribeToSummaries.
func (p *Proxy) SubscribeSummaryUpdates() (<-chan struct{}, func()) {
	return p.summariesHub.Acquire(p)
}

// IsReactiveSummariesLive reports whether JetboxSubscribeToSummaries is actively connected.
func (p *Proxy) IsReactiveSummariesLive() bool {
	return p.summariesHub.IsLive()
}

// IsCloudCascade reports whether cascadeID is known to belong to a cloud backend.
func (p *Proxy) IsCloudCascade(cascadeID string) bool {
	if cascadeID == "" {
		return false
	}
	if p.summariesHub.IsCloudCascade(cascadeID) {
		return true
	}
	if raw := p.LookupSummaryRaw(cascadeID); len(raw) > 0 && summaryJSONHasCloudFlag(raw) {
		return true
	}
	return false
}

// CloudBackend returns the active cloud backend type supported by the connected upstream
// (preferring BACKEND_TYPE_REMOTE_AICODE, falling back to BACKEND_TYPE_REMOTE_ENTERPRISE), or "".
func (p *Proxy) CloudBackend() string {
	return p.summariesHub.CloudBackend()
}

// NudgeRemoteProbe wakes any remote backend probe currently sleeping on a failed_precondition
// backoff (e.g. cold-start cloud warmup) so a user pull-to-refresh discovers newly ready cloud
// projects/conversations immediately without waiting for the slow backoff timer.
func (p *Proxy) NudgeRemoteProbe() {
	if p == nil {
		return
	}
	p.summariesHub.NudgeRemoteProbe()
}

// NoteCloudCascade records that cascadeID belongs to a cloud backend so immediate follow-up
// fetches use the cloud steps/metadata path before the next summary frame arrives.
func (p *Proxy) NoteCloudCascade(cascadeID, backend string) {
	p.summariesHub.NoteCloudCascade(cascadeID, backend)
}

// LookupSummaryRaw returns the raw JSON summary entry for cascadeID from the reactive summaries hub
// or shared allTrajectories cache, if available.
func (p *Proxy) LookupSummaryRaw(cascadeID string) json.RawMessage {
	if cascadeID == "" {
		return nil
	}
	if raw := p.summariesHub.LookupRaw(cascadeID); len(raw) > 0 {
		return raw
	}
	s := &p.allTrajectories
	s.mu.Lock()
	var raw json.RawMessage
	if s.entries != nil {
		raw = s.entries[cascadeID]
	}
	s.mu.Unlock()
	return raw
}

func summaryJSONHasCloudFlag(raw json.RawMessage) bool {
	if len(raw) == 0 || !bytes.Contains(raw, []byte(`"cloud"`)) {
		return false
	}
	var probe struct {
		Cloud bool `json:"cloud"`
	}
	return json.Unmarshal(raw, &probe) == nil && probe.Cloud
}

func (h *reactiveSummariesHub) IsLive() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.live
}

func (h *reactiveSummariesHub) IsCloudCascade(id string) bool {
	if id == "" {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cloudIDs != nil {
		if _, ok := h.cloudIDs[id]; ok {
			return true
		}
	}
	if h.entries != nil {
		if raw, ok := h.entries[id]; ok && summaryJSONHasCloudFlag(raw) {
			return true
		}
	}
	return false
}

func (h *reactiveSummariesHub) NoteCloudCascade(id, backend string) {
	if id == "" {
		return
	}
	if !isCloudBackendType(backend) {
		backend = backendTypeRemoteAICode
	}
	h.mu.Lock()
	if h.cloudIDs == nil {
		h.cloudIDs = make(map[string]string)
	}
	h.cloudIDs[id] = backend
	h.mu.Unlock()
}

func (h *reactiveSummariesHub) CloudBackend() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.remoteAvailable == nil {
		return ""
	}
	if h.remoteAvailable[backendTypeRemoteAICode] {
		return backendTypeRemoteAICode
	}
	if h.remoteAvailable[backendTypeRemoteEnterprise] {
		return backendTypeRemoteEnterprise
	}
	return ""
}

func (h *reactiveSummariesHub) LookupRaw(id string) json.RawMessage {
	if id == "" {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.entries == nil {
		return nil
	}
	return h.entries[id]
}

func (h *reactiveSummariesHub) resetStateLocked() {
	h.live = false
	h.ready = false
	h.unsupported = false
	h.entries = nil
	h.entriesByBackend = nil
	h.gatOnlyIDs = nil
	h.cloudIDs = nil
	h.remoteAvailable = nil
	h.remoteUnsupported = nil
	h.remoteProbeWakeCh = nil
	h.remoteProbeLastWake = time.Time{}
	if h.readyCh != nil {
		select {
		case <-h.readyCh:
		default:
			close(h.readyCh)
		}
	}
	h.readyCh = make(chan struct{})
}

func (h *reactiveSummariesHub) rebuildMergedEntriesLocked() map[string]json.RawMessage {
	total := 0
	for _, m := range h.entriesByBackend {
		total += len(m)
	}
	merged := make(map[string]json.RawMessage, total)
	if localMap := h.entriesByBackend[backendTypeLocal]; len(localMap) > 0 {
		for id, raw := range localMap {
			merged[id] = raw
		}
	}
	for _, backend := range remoteSummaryBackends {
		rm := h.entriesByBackend[backend]
		if len(rm) == 0 {
			continue
		}
		for id, raw := range rm {
			if _, existsLocal := merged[id]; existsLocal && !summaryJSONHasCloudFlag(raw) {
				continue
			}
			merged[id] = raw
		}
	}
	h.entries = merged
	return merged
}

func (h *reactiveSummariesHub) signalReadyLocked(ready, unsupported bool) {
	if ready {
		h.ready = true
	}
	if unsupported {
		h.unsupported = true
	}
	if h.readyCh != nil {
		select {
		case <-h.readyCh:
		default:
			close(h.readyCh)
		}
	}
}

// EnsureStarted keeps the JetboxSubscribeToSummaries stream running permanently for the active upstream port.
func (h *reactiveSummariesHub) EnsureStarted(p *Proxy, port int) {
	if p == nil || port <= 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.keepAlive = true
	if h.cancel != nil && h.port == port {
		return
	}
	if h.cancel != nil {
		h.cancel()
		h.cancel = nil
	}
	h.resetStateLocked()
	h.startLocked(p, port)
}

// SnapshotEntries returns a shallow copy of the complete JetboxSubscribeToSummaries map for port.
func (h *reactiveSummariesHub) SnapshotEntries(port int) (map[string]json.RawMessage, bool) {
	if port <= 0 {
		return nil, false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.port != port || !h.ready || len(h.entries) == 0 {
		return nil, false
	}
	cp := make(map[string]json.RawMessage, len(h.entries))
	for k, v := range h.entries {
		cp[k] = v
	}
	return cp, true
}

// WaitReady blocks until the initial chunked summary burst finishes for port, unsupported is detected,
// or timeout/ctx expires. Returns immediately if already ready.
func (h *reactiveSummariesHub) WaitReady(ctx context.Context, port int, timeout time.Duration) bool {
	if port <= 0 {
		return false
	}
	h.mu.Lock()
	if h.port != port {
		h.mu.Unlock()
		return false
	}
	if h.ready {
		h.mu.Unlock()
		return true
	}
	if h.unsupported || h.cancel == nil {
		h.mu.Unlock()
		return false
	}
	ch := h.readyCh
	h.mu.Unlock()
	if ch == nil || timeout <= 0 {
		return false
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-ch:
		h.mu.Lock()
		ok := h.port == port && h.ready
		h.mu.Unlock()
		return ok
	case <-ctx.Done():
		return false
	case <-timer.C:
		return false
	}
}

// IsUnsupportedForPort reports whether upstream explicitly rejected JetboxSubscribeToSummaries.
func (h *reactiveSummariesHub) IsUnsupportedForPort(port int) bool {
	if port <= 0 {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.port == port && h.unsupported
}

// LookupEntry returns a copy of a single cached cascade summary JSON from the hub, if present.
func (h *reactiveSummariesHub) LookupEntry(id string) (json.RawMessage, bool) {
	if id == "" {
		return nil, false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.entries != nil {
		if raw, ok := h.entries[id]; ok && len(raw) > 0 {
			cp := make(json.RawMessage, len(raw))
			copy(cp, raw)
			return cp, true
		}
	}
	for _, m := range h.entriesByBackend {
		if raw, ok := m[id]; ok && len(raw) > 0 {
			cp := make(json.RawMessage, len(raw))
			copy(cp, raw)
			return cp, true
		}
	}
	return nil, false
}

// DeleteEntry proactively removes a deleted cascade from the cached summaries map so an immediate
// list refresh cannot resurrect it before the reactive null-tombstone frame arrives.
func (h *reactiveSummariesHub) DeleteEntry(id string) {
	_ = h.deleteEntryReported(id)
}

func (h *reactiveSummariesHub) deleteEntryReported(id string) bool {
	if id == "" {
		return false
	}
	removed := false
	h.mu.Lock()
	if h.entries != nil {
		if _, ok := h.entries[id]; ok {
			delete(h.entries, id)
			removed = true
		}
	}
	for _, m := range h.entriesByBackend {
		if _, ok := m[id]; ok {
			delete(m, id)
			removed = true
		}
	}
	if h.gatOnlyIDs != nil {
		delete(h.gatOnlyIDs, id)
	}
	if h.cloudIDs != nil {
		delete(h.cloudIDs, id)
	}
	h.mu.Unlock()
	return removed
}

// PatchEntryReadState updates an existing cached summary's annotations.lastUserViewTime
// (monotonically) and/or annotations.markedAsUnread in-place so read/unread transitions
// from UpdateConversationAnnotations or Desktop disk annotations propagate immediately
// without waiting for JetboxSubscribeToSummaries or a 20s reconciliation cycle.
func (h *reactiveSummariesHub) PatchEntryReadState(port int, id string, viewTime time.Time, markedAsUnread *bool) bool {
	if id == "" || (viewTime.IsZero() && markedAsUnread == nil) {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if port > 0 && h.port != 0 && h.port != port {
		return false
	}

	patchRaw := func(raw json.RawMessage) (json.RawMessage, bool) {
		if len(raw) == 0 {
			return nil, false
		}
		var m map[string]interface{}
		if err := json.Unmarshal(raw, &m); err != nil || m == nil {
			return nil, false
		}
		ann, _ := m["annotations"].(map[string]interface{})
		if ann == nil {
			ann = make(map[string]interface{})
		}
		changed := false
		var curView time.Time
		if uvStr, _ := ann["lastUserViewTime"].(string); strings.TrimSpace(uvStr) != "" {
			if parsed, err := parseTime(uvStr); err == nil {
				curView = parsed
			}
		}
		if !viewTime.IsZero() {
			if !curView.IsZero() && curView.After(viewTime) {
				// Never let a stale timestamp (e.g. lagging disk .pbtxt) regress newer state.
				return nil, false
			}
			if curView.IsZero() || viewTime.After(curView) {
				ann["lastUserViewTime"] = viewTime.UTC().Format("2006-01-02T15:04:05.999Z")
				changed = true
			}
		}
		if markedAsUnread != nil {
			curMarked, hasCur := ann["markedAsUnread"].(bool)
			if !hasCur || curMarked != *markedAsUnread {
				ann["markedAsUnread"] = *markedAsUnread
				changed = true
			}
		}
		if !changed {
			return nil, false
		}
		m["annotations"] = ann
		b, err := json.Marshal(m)
		if err != nil {
			return nil, false
		}
		return json.RawMessage(b), true
	}

	anyChanged := false
	for _, bm := range h.entriesByBackend {
		if raw, ok := bm[id]; ok {
			if updated, did := patchRaw(raw); did {
				bm[id] = updated
				anyChanged = true
			}
		}
	}
	if anyChanged {
		h.rebuildMergedEntriesLocked()
		return true
	}
	if h.entries != nil {
		if raw, ok := h.entries[id]; ok {
			if updated, did := patchRaw(raw); did {
				h.entries[id] = updated
				return true
			}
		}
	}
	return false
}

// PatchEntryTitle updates an existing cached summary's annotations.title in-place so
// conversation renames from UpdateConversationAnnotations or Desktop disk annotations
// propagate immediately without waiting for JetboxSubscribeToSummaries or a 20s reconcile.
func (h *reactiveSummariesHub) PatchEntryTitle(port int, id, title string) bool {
	title = strings.TrimSpace(title)
	if id == "" || title == "" || title == "未命名会话" {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if port > 0 && h.port != 0 && h.port != port {
		return false
	}

	patchRaw := func(raw json.RawMessage) (json.RawMessage, bool) {
		if len(raw) == 0 {
			return nil, false
		}
		var m map[string]interface{}
		if err := json.Unmarshal(raw, &m); err != nil || m == nil {
			return nil, false
		}
		ann, _ := m["annotations"].(map[string]interface{})
		if ann == nil {
			ann = make(map[string]interface{})
		}
		curTitle, _ := ann["title"].(string)
		if strings.TrimSpace(curTitle) == title {
			return nil, false
		}
		ann["title"] = title
		m["annotations"] = ann
		if sm, _ := m["summary"].(string); strings.TrimSpace(sm) == "" || strings.TrimSpace(sm) == "未命名会话" {
			m["summary"] = title
		}
		b, err := json.Marshal(m)
		if err != nil {
			return nil, false
		}
		return json.RawMessage(b), true
	}

	anyChanged := false
	for _, bm := range h.entriesByBackend {
		if raw, ok := bm[id]; ok {
			if updated, did := patchRaw(raw); did {
				bm[id] = updated
				anyChanged = true
			}
		}
	}
	if anyChanged {
		h.rebuildMergedEntriesLocked()
		return true
	}
	if h.entries != nil {
		if raw, ok := h.entries[id]; ok {
			if updated, did := patchRaw(raw); did {
				h.entries[id] = updated
				return true
			}
		}
	}
	return false
}

// PromoteFresherLocalEntries merges strictly fresher GetAllCascadeTrajectories summaries back into
// the local backend map so LookupSummaryRaw and subsequent snapshots stay up to date when
// JetboxSubscribeToSummaries lags or misses an external update (e.g. scheduled tasks or /schedule).
// Entries inserted solely from GetAllCascadeTrajectories (absent from JetboxSubscribeToSummaries)
// are tracked in gatOnlyIDs so subsequent reconciles prune them once they disappear from GAT.
func (h *reactiveSummariesHub) PromoteFresherLocalEntries(port int, updates map[string]json.RawMessage) {
	if port <= 0 || len(updates) == 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.port != port || !h.ready {
		return
	}
	if h.entriesByBackend == nil {
		h.entriesByBackend = make(map[string]map[string]json.RawMessage)
	}
	localMap := h.entriesByBackend[backendTypeLocal]
	if localMap == nil {
		localMap = make(map[string]json.RawMessage, len(updates))
		h.entriesByBackend[backendTypeLocal] = localMap
	}
	changed := false
	for id, raw := range updates {
		if id == "" || len(raw) == 0 || IsCascadeDeletedOrEvicted(id) {
			continue
		}
		cur, exists := localMap[id]
		if !exists || isCascadeRecentlyMutated(id) || isRawSummaryFresher(raw, cur) {
			cp := make(json.RawMessage, len(raw))
			copy(cp, raw)
			localMap[id] = cp
			if !exists {
				if h.gatOnlyIDs == nil {
					h.gatOnlyIDs = make(map[string]struct{})
				}
				h.gatOnlyIDs[id] = struct{}{}
			}
			changed = true
		}
	}
	if changed {
		h.rebuildMergedEntriesLocked()
	}
}

// PruneMissingGATOnlyEntries removes local entries that were originally injected solely from
// GetAllCascadeTrajectories (never delivered by JetboxSubscribeToSummaries) once they are no
// longer present in a fresh GetAllCascadeTrajectories response (e.g. transient sessions created
// and deleted by external orchestrators like raft.build, or ephemeral /btw branches).
func (h *reactiveSummariesHub) PruneMissingGATOnlyEntries(port int, liveGAT map[string]json.RawMessage) []string {
	if port <= 0 {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.port != port || !h.ready || len(h.gatOnlyIDs) == 0 {
		return nil
	}
	localMap := h.entriesByBackend[backendTypeLocal]
	var pruned []string
	for id := range h.gatOnlyIDs {
		if _, alive := liveGAT[id]; alive {
			continue
		}
		delete(h.gatOnlyIDs, id)
		if localMap != nil {
			delete(localMap, id)
		}
		pruned = append(pruned, id)
	}
	if len(pruned) > 0 {
		h.rebuildMergedEntriesLocked()
	}
	return pruned
}

func (h *reactiveSummariesHub) Acquire(p *Proxy) (<-chan struct{}, func()) {
	sub := &summarySub{wake: make(chan struct{}, 1)}
	h.mu.Lock()
	if h.subs == nil {
		h.subs = make(map[*summarySub]struct{})
	}
	h.subs[sub] = struct{}{}
	port, _ := p.ActiveUpstream()
	if h.cancel == nil && len(h.subs) > 0 && port > 0 {
		h.resetStateLocked()
		h.startLocked(p, port)
	}
	h.mu.Unlock()

	var once sync.Once
	return sub.wake, func() {
		once.Do(func() {
			h.mu.Lock()
			delete(h.subs, sub)
			if len(h.subs) == 0 && !h.keepAlive {
				h.runGen++
				if h.cancel != nil {
					h.cancel()
					h.cancel = nil
				}
				h.resetStateLocked()
			}
			h.mu.Unlock()
		})
	}
}

func (h *reactiveSummariesHub) startLocked(p *Proxy, port int) {
	ctx, cancel := context.WithCancel(context.Background())
	h.runGen++
	gen := h.runGen
	h.cancel = cancel
	h.port = port
	h.live = false
	if h.readyCh == nil {
		h.readyCh = make(chan struct{})
	}
	runDone := make(chan struct{})
	remoteDone := make(chan struct{})
	h.activeDone = append(pruneClosedDoneChannels(h.activeDone), runDone, remoteDone)
	safeGo("reactiveSummaries.run", func() {
		defer close(runDone)
		h.run(ctx, p, port, gen)
	})
	safeGo("reactiveSummaries.remoteCoordinator", func() {
		defer close(remoteDone)
		h.runRemoteCoordinator(ctx, p, port, gen)
	})
}

func (h *reactiveSummariesHub) StopAll() {
	h.mu.Lock()
	h.runGen++
	h.keepAlive = false
	if h.cancel != nil {
		h.cancel()
		h.cancel = nil
	}
	h.port = 0
	h.resetStateLocked()
	waitChs := h.activeDone
	h.activeDone = nil
	h.mu.Unlock()
	waitDoneChannels(waitChs, 2*time.Second)
}

func (h *reactiveSummariesHub) OnUpstreamChanged(p *Proxy, newPort int, forceRestart bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !forceRestart && h.port == newPort && h.cancel != nil {
		return
	}
	h.runGen++
	if h.cancel != nil {
		h.cancel()
		h.cancel = nil
	}
	h.port = newPort
	h.resetStateLocked()
	if newPort > 0 && (h.keepAlive || len(h.subs) > 0) {
		h.startLocked(p, newPort)
	}
}

// OnAccountSwitched restarts active JetboxSubscribeToSummaries streams (including remote cloud
// backends) when the signed-in Google account changes on the same upstream port, clearing prior
// account cloud entries and re-probing remote cloud availability for the new account.
func (h *reactiveSummariesHub) OnAccountSwitched(p *Proxy) {
	if p == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	port := h.port
	if port <= 0 {
		port, _ = p.ActiveUpstream()
	}
	if h.cancel == nil && !h.keepAlive && len(h.subs) == 0 {
		if len(h.entries) > 0 || len(h.entriesByBackend) > 0 || len(h.cloudIDs) > 0 || len(h.remoteAvailable) > 0 {
			h.runGen++
			h.resetStateLocked()
		}
		return
	}
	h.runGen++
	if h.cancel != nil {
		h.cancel()
		h.cancel = nil
	}
	h.resetStateLocked()
	if port > 0 && (h.keepAlive || len(h.subs) > 0) {
		h.startLocked(p, port)
	}
}

func (h *reactiveSummariesHub) setLive(gen uint64, live bool) {
	h.mu.Lock()
	if h.runGen == gen {
		h.live = live
	}
	h.mu.Unlock()
}

func (h *reactiveSummariesHub) broadcast() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for sub := range h.subs {
		select {
		case sub.wake <- struct{}{}:
		default:
		}
	}
}

func (h *reactiveSummariesHub) run(ctx context.Context, p *Proxy, expectedPort int, gen uint64) {
	defer h.setLive(gen, false)

	backoff := reactiveRetryBaseDelay.Load()
	for {
		if ctx.Err() != nil {
			return
		}
		port, token := p.ActiveUpstream()
		if port <= 0 || (expectedPort > 0 && port != expectedPort) {
			if !sleepContext(ctx, backoff) {
				return
			}
			continue
		}

		framesRead, supported := h.streamSummariesOnce(ctx, p, port, token, gen)
		if ctx.Err() != nil {
			return
		}
		if !supported {
			h.mu.Lock()
			if h.port == port && h.runGen == gen {
				h.signalReadyLocked(false, true)
			}
			h.mu.Unlock()
			if !sleepContext(ctx, reactiveRetryMaxDelay.Load()) {
				return
			}
			continue
		}
		if framesRead > 0 {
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

func (h *reactiveSummariesHub) streamSummariesOnce(ctx context.Context, p *Proxy, port int, token string, gen uint64) (frames int, supported bool) {
	reqBytes := encodeConnectEnvelope([]byte("{}"))
	url := fmt.Sprintf("https://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/JetboxSubscribeToSummaries", port)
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

	var (
		burstMu        sync.Mutex
		burstCommitted bool
		burstTimer     *time.Timer
		staging        = make(map[string]json.RawMessage)
	)
	commitBurstLocked := func() {
		if burstCommitted {
			return
		}
		burstCommitted = true
		if burstTimer != nil {
			burstTimer.Stop()
			burstTimer = nil
		}
		var snapCopy map[string]json.RawMessage
		var prevLocalIDs []string
		var committedIDs []string
		committed := false
		h.mu.Lock()
		if h.port == port && h.runGen == gen {
			if h.entriesByBackend == nil {
				h.entriesByBackend = make(map[string]map[string]json.RawMessage)
			}
			if h.gatOnlyIDs != nil {
				for id := range staging {
					delete(h.gatOnlyIDs, id)
				}
			}
			for oldID, oldRaw := range h.entriesByBackend[backendTypeLocal] {
				if _, kept := staging[oldID]; kept {
					continue
				}
				if h.gatOnlyIDs != nil {
					if _, isGATOnly := h.gatOnlyIDs[oldID]; isGATOnly && !IsCascadeDeletedOrEvicted(oldID) && isSideQuestionRawSummary(oldID, oldRaw) {
						staging[oldID] = oldRaw
						continue
					}
					delete(h.gatOnlyIDs, oldID)
				}
				prevLocalIDs = append(prevLocalIDs, oldID)
			}
			committedIDs = make([]string, 0, len(staging))
			for id := range staging {
				committedIDs = append(committedIDs, id)
			}
			h.entriesByBackend[backendTypeLocal] = staging
			merged := h.rebuildMergedEntriesLocked()
			snapCopy = make(map[string]json.RawMessage, len(merged))
			for k, v := range merged {
				snapCopy[k] = v
			}
			h.signalReadyLocked(true, false)
			committed = true
		}
		h.mu.Unlock()
		if committed {
			for _, id := range committedIDs {
				ClearExternallyEvictedCascade(id)
			}
			if len(prevLocalIDs) > 0 {
				p.purgeExternallyDeletedCascadeCaches(prevLocalIDs)
			}
			if len(snapCopy) > 0 {
				p.applyReactiveSummarySnapshotWithAuth(port, token, snapCopy, true)
			} else if len(prevLocalIDs) > 0 {
				if removedAny, observedSig, hasSig := p.removeCascadesFromAllTrajectories(port, token, prevLocalIDs); removedAny {
					p.invalidateEnrichedListCache()
					if hasSig {
						p.observeListSignature(context.Background(), observedSig)
					} else {
						p.events.requestCheck()
					}
				}
			}
			h.broadcast()
		}
	}
	defer func() {
		burstMu.Lock()
		if burstTimer != nil {
			burstTimer.Stop()
			burstTimer = nil
		}
		if !burstCommitted && frames > 0 && ctx.Err() == nil {
			commitBurstLocked()
		}
		burstMu.Unlock()
	}()

	for {
		flag, body, err := readConnectEnvelope(resp.Body)
		if err != nil {
			return frames, frames > 0
		}
		if flag != 0 {
			if bytes.Contains(body, []byte(`"unimplemented"`)) || bytes.Contains(body, []byte(`"deprecated"`)) {
				return frames, false
			}
			return frames, frames > 0
		}

		var env struct {
			Updates    map[string]json.RawMessage `json:"updates"`
			Deletes    []string                   `json:"deletes"`
			RemovedIDs []string                   `json:"removedIds"`
			DeletedIDs []string                   `json:"deletedIds"`
		}
		if err := json.Unmarshal(body, &env); err != nil {
			continue
		}
		for _, delList := range [][]string{env.Deletes, env.RemovedIDs, env.DeletedIDs} {
			for _, delID := range delList {
				if delID == "" {
					continue
				}
				if env.Updates == nil {
					env.Updates = make(map[string]json.RawMessage)
				}
				env.Updates[delID] = json.RawMessage("null")
			}
		}
		frames++
		if frames == 1 {
			h.setLive(gen, true)
		}

		burstMu.Lock()
		if !burstCommitted {
			for id, raw := range env.Updates {
				trimmed := bytes.TrimSpace(raw)
				if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
					delete(staging, id)
					continue
				}
				cp := make(json.RawMessage, len(trimmed))
				copy(cp, trimmed)
				staging[id] = cp
			}
			if len(env.Updates) < summariesInitialChunkSize {
				commitBurstLocked()
			} else {
				delay := summariesBurstIdleDelay.Load()
				if delay <= 0 {
					delay = 120 * time.Millisecond
				}
				if burstTimer == nil {
					burstTimer = time.AfterFunc(delay, func() {
						burstMu.Lock()
						defer burstMu.Unlock()
						if !burstCommitted && ctx.Err() == nil {
							commitBurstLocked()
						}
					})
				} else {
					burstTimer.Reset(delay)
				}
			}
			burstMu.Unlock()
			continue
		}
		burstMu.Unlock()

		if len(env.Updates) == 0 {
			continue
		}
		if ctx.Err() != nil {
			return frames, true
		}
		if p.applyReactiveSummaryUpdatesForBackendGen(port, token, backendTypeLocal, env.Updates, false, gen, true) {
			h.broadcast()
		}
	}
}

func (h *reactiveSummariesHub) registerRemoteProbeWake(port int, gen uint64, backend string) chan struct{} {
	ch := make(chan struct{}, 1)
	h.mu.Lock()
	if h.port == port && h.runGen == gen {
		if h.remoteProbeWakeCh == nil {
			h.remoteProbeWakeCh = make(map[string]chan struct{})
		}
		h.remoteProbeWakeCh[backend] = ch
	}
	h.mu.Unlock()
	return ch
}

func (h *reactiveSummariesHub) unregisterRemoteProbeWake(port int, gen uint64, backend string, ch chan struct{}) {
	h.mu.Lock()
	if h.port == port && h.runGen == gen && h.remoteProbeWakeCh != nil && h.remoteProbeWakeCh[backend] == ch {
		delete(h.remoteProbeWakeCh, backend)
	}
	h.mu.Unlock()
}

func (h *reactiveSummariesHub) NudgeRemoteProbe() {
	h.mu.Lock()
	if len(h.remoteProbeWakeCh) == 0 {
		h.mu.Unlock()
		return
	}
	wakeMin := remoteProbeWakeMinInterval.Load()
	if wakeMin > 0 && !h.remoteProbeLastWake.IsZero() && time.Since(h.remoteProbeLastWake) < wakeMin {
		h.mu.Unlock()
		return
	}
	h.remoteProbeLastWake = time.Now()
	chs := make([]chan struct{}, 0, len(h.remoteProbeWakeCh))
	for _, ch := range h.remoteProbeWakeCh {
		if ch != nil {
			chs = append(chs, ch)
		}
	}
	h.mu.Unlock()
	for _, ch := range chs {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func sleepContextOrWake(ctx context.Context, d time.Duration, wake <-chan struct{}) (woken bool, ok bool) {
	if d <= 0 {
		return false, ctx.Err() == nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false, false
	case <-wake:
		return true, true
	case <-timer.C:
		return false, true
	}
}

// runRemoteCoordinator probes which remote backends (cloud AICode, Enterprise cloud, Remote Control)
// are supported by this upstream language_server via ListProjects(backend) and launches a dedicated
// JetboxSubscribeToSummaries stream for each available remote backend.
// Transient probe errors and failed_precondition warmup errors (e.g. cold boot where mgy starts
// before Antigravity finishes signing in / warming up cloud proxy) back off to a low-frequency poll
// and can be woken immediately via NudgeRemoteProbe; explicit permanent rejections
// (404/501/unimplemented/permission_denied/deprecated) exit cleanly in one attempt.
func (h *reactiveSummariesHub) runRemoteCoordinator(ctx context.Context, p *Proxy, expectedPort int, gen uint64) {
	if expectedPort <= 0 || p == nil {
		return
	}
	port, _ := p.ActiveUpstream()
	if port != expectedPort {
		return
	}
	var wg sync.WaitGroup
	for _, backend := range remoteSummaryBackends {
		b := backend
		wg.Add(1)
		safeGo("reactiveSummaries.remoteBackend:"+b, func() {
			defer wg.Done()
			h.runRemoteBackendLifecycle(ctx, p, port, gen, b)
		})
	}
	wg.Wait()
}

func (h *reactiveSummariesHub) runRemoteBackendLifecycle(ctx context.Context, p *Proxy, port int, gen uint64, backend string) {
	wakeCh := h.registerRemoteProbeWake(port, gen, backend)
	defer h.unregisterRemoteProbeWake(port, gen, backend, wakeCh)

	for {
		if ctx.Err() != nil {
			return
		}
		// Phase 1: Probe until backend is ready, permanently rejected, or context cancelled.
		probeBackoff := reactiveRetryBaseDelay.Load()
		for {
			if ctx.Err() != nil {
				return
			}
			curPort, curToken := p.ActiveUpstream()
			if curPort <= 0 || curPort != port {
				return
			}
			supported, permanent, isPrecondition := p.probeRemoteBackend(ctx, curPort, curToken, backend)
			if ctx.Err() != nil {
				return
			}
			if supported {
				break
			}
			if permanent && !isPrecondition {
				h.setRemoteBackendAvailable(p, port, gen, backend, false)
				return
			}
			maxDelay := reactiveRetryMaxDelay.Load()
			if isPrecondition {
				h.clearRemoteBackendAvailableTemp(p, port, gen, backend)
				maxDelay = remoteProbePreconditionMaxDelay.Load()
			}
			if probeBackoff > maxDelay {
				probeBackoff = maxDelay
			}
			woken, ok := sleepContextOrWake(ctx, probeBackoff, wakeCh)
			if !ok {
				return
			}
			if woken {
				probeBackoff = reactiveRetryBaseDelay.Load()
			} else {
				probeBackoff *= 2
				if probeBackoff > maxDelay {
					probeBackoff = maxDelay
				}
			}
		}

		// Phase 2: Stream remote summaries; drop back to Phase 1 on failed_precondition
		// without permanently locking out the backend.
		if outcome := h.runRemoteBackend(ctx, p, port, gen, backend, wakeCh); outcome != remoteStreamPrecondition {
			return
		}
	}
}

func (p *Proxy) probeRemoteBackendSupported(ctx context.Context, port int, token, backend string) bool {
	supported, _, _ := p.probeRemoteBackend(ctx, port, token, backend)
	return supported
}

func (p *Proxy) probeRemoteBackend(ctx context.Context, port int, token, backend string) (supported bool, permanent bool, isPrecondition bool) {
	if port <= 0 || backend == "" {
		return false, true, false
	}
	client := p.upstreamClient()
	if client == nil {
		return false, true, false
	}
	probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	payload, _ := json.Marshal(map[string]string{"backend": backend})
	url := fmt.Sprintf("https://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/ListProjects", port)
	req, err := http.NewRequestWithContext(probeCtx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return false, false, false
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}
	resp, err := client.Do(req)
	if err != nil || resp == nil {
		return false, false, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
		drainResponseBody(resp.Body)
		perm, precond := classifyRemoteBackendHTTPError(resp.StatusCode, body)
		return false, perm, precond
	}
	var parsed map[string]json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return false, false, false
	}
	return true, false, false
}

func classifyRemoteBackendHTTPError(statusCode int, body []byte) (permanent bool, isPrecondition bool) {
	if bytes.Contains(body, []byte(`"unimplemented"`)) ||
		bytes.Contains(body, []byte(`"deprecated"`)) ||
		bytes.Contains(body, []byte(`"permission_denied"`)) {
		return true, false
	}
	if bytes.Contains(body, []byte(`"failed_precondition"`)) {
		return true, true
	}
	switch statusCode {
	case http.StatusNotFound, http.StatusNotImplemented, http.StatusForbidden:
		return true, false
	case http.StatusPreconditionFailed:
		return true, true
	default:
		return false, false
	}
}

func (h *reactiveSummariesHub) setRemoteBackendAvailable(p *Proxy, port int, gen uint64, backend string, avail bool) {
	changed := false
	h.mu.Lock()
	if h.port == port && h.runGen == gen {
		if !avail {
			if h.remoteUnsupported == nil {
				h.remoteUnsupported = make(map[string]bool)
			}
			h.remoteUnsupported[backend] = true
			if h.remoteAvailable != nil && h.remoteAvailable[backend] {
				h.remoteAvailable[backend] = false
				changed = true
			}
		} else if !h.remoteUnsupported[backend] {
			if h.remoteAvailable == nil {
				h.remoteAvailable = make(map[string]bool)
			}
			if !h.remoteAvailable[backend] {
				h.remoteAvailable[backend] = true
				changed = true
			}
		}
	}
	h.mu.Unlock()
	if changed && p != nil && isCloudBackendType(backend) {
		p.invalidateProjectsCache()
		if avail {
			p.events.requestCheck()
		}
	}
}

// clearRemoteBackendAvailableTemp marks a remote backend temporarily unavailable (e.g. during
// failed_precondition warmup) WITHOUT setting remoteUnsupported, so later probes can recover it.
func (h *reactiveSummariesHub) clearRemoteBackendAvailableTemp(p *Proxy, port int, gen uint64, backend string) {
	changed := false
	h.mu.Lock()
	if h.port == port && h.runGen == gen && h.remoteAvailable != nil && h.remoteAvailable[backend] {
		h.remoteAvailable[backend] = false
		changed = true
	}
	h.mu.Unlock()
	if changed && p != nil && isCloudBackendType(backend) {
		p.invalidateProjectsCache()
	}
}

func isPermanentRemoteBackendError(body []byte) bool {
	return bytes.Contains(body, []byte(`"unimplemented"`)) ||
		bytes.Contains(body, []byte(`"permission_denied"`)) ||
		bytes.Contains(body, []byte(`"deprecated"`))
}

func isPreconditionRemoteBackendError(body []byte) bool {
	return bytes.Contains(body, []byte(`"failed_precondition"`))
}

func (h *reactiveSummariesHub) runRemoteBackend(ctx context.Context, p *Proxy, expectedPort int, gen uint64, backend string, wakeCh <-chan struct{}) remoteStreamOutcome {
	backoff := reactiveRetryBaseDelay.Load()
	for {
		if ctx.Err() != nil {
			return remoteStreamPermanentError
		}
		port, token := p.ActiveUpstream()
		if port <= 0 || (expectedPort > 0 && port != expectedPort) {
			return remoteStreamPermanentError
		}

		attemptStart := time.Now()
		framesRead, outcome := h.streamRemoteSummariesOnce(ctx, p, port, token, gen, backend)
		if ctx.Err() != nil {
			return remoteStreamPermanentError
		}
		switch outcome {
		case remoteStreamPermanentError:
			h.setRemoteBackendAvailable(p, port, gen, backend, false)
			return remoteStreamPermanentError
		case remoteStreamPrecondition:
			h.clearRemoteBackendAvailableTemp(p, port, gen, backend)
			if _, ok := sleepContextOrWake(ctx, reactiveRetryBaseDelay.Load(), wakeCh); !ok {
				return remoteStreamPermanentError
			}
			return remoteStreamPrecondition
		}
		if framesRead > 0 || time.Since(attemptStart) >= remoteStreamHealthyMinDuration.Load() {
			backoff = reactiveRetryBaseDelay.Load()
		} else {
			backoff *= 2
			if maxDelay := reactiveRetryMaxDelay.Load(); backoff > maxDelay {
				backoff = maxDelay
			}
		}
		if _, ok := sleepContextOrWake(ctx, backoff, wakeCh); !ok {
			return remoteStreamPermanentError
		}
	}
}

func (h *reactiveSummariesHub) streamRemoteSummariesOnce(ctx context.Context, p *Proxy, port int, token string, gen uint64, backend string) (frames int, outcome remoteStreamOutcome) {
	reqPayload, _ := json.Marshal(map[string]string{"backend": backend})
	reqBytes := encodeConnectEnvelope(reqPayload)
	url := fmt.Sprintf("https://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/JetboxSubscribeToSummaries", port)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(reqBytes))
	if err != nil {
		return 0, remoteStreamRetry
	}
	req.Header.Set("Content-Type", "application/connect+json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}

	client := p.streamingHTTPClient()
	if client == nil {
		return 0, remoteStreamPermanentError
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, remoteStreamRetry
	}
	defer resp.Body.Close()

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
		drainResponseBody(resp.Body)
		perm, precond := classifyRemoteBackendHTTPError(resp.StatusCode, body)
		if precond {
			return 0, remoteStreamPrecondition
		}
		if perm {
			return 0, remoteStreamPermanentError
		}
		return 0, remoteStreamRetry
	}
	if !strings.Contains(ct, "application/connect") {
		drainResponseBody(resp.Body)
		return 0, remoteStreamPermanentError
	}

	// Mark remote backend available once the stream stays open without an immediate error frame
	// (even when the user currently has 0 cloud conversations, so clients can still create new ones).
	availTimer := time.AfterFunc(remoteCloudAvailableIdleDelay.Load(), func() {
		if ctx.Err() == nil {
			h.setRemoteBackendAvailable(p, port, gen, backend, true)
		}
	})
	defer availTimer.Stop()

	var (
		burstMu        sync.Mutex
		burstCommitted bool
		burstTimer     *time.Timer
		staging        = make(map[string]json.RawMessage)
	)
	commitBurstLocked := func() {
		if burstCommitted {
			return
		}
		burstCommitted = true
		if burstTimer != nil {
			burstTimer.Stop()
			burstTimer = nil
		}
		h.setRemoteBackendAvailable(p, port, gen, backend, true)
		var prevRemoteIDs []string
		var mergedSnap map[string]json.RawMessage
		stagingLen := len(staging)
		genMatched := false
		h.mu.Lock()
		if h.port == port && h.runGen == gen {
			genMatched = true
			if h.entriesByBackend == nil {
				h.entriesByBackend = make(map[string]map[string]json.RawMessage)
			}
			for oldID := range h.entriesByBackend[backend] {
				if _, kept := staging[oldID]; !kept {
					prevRemoteIDs = append(prevRemoteIDs, oldID)
				}
			}
			h.entriesByBackend[backend] = staging
			if isCloudBackendType(backend) {
				if h.cloudIDs == nil {
					h.cloudIDs = make(map[string]string)
				}
				for _, oldID := range prevRemoteIDs {
					if h.cloudIDs[oldID] == backend {
						delete(h.cloudIDs, oldID)
					}
				}
				for id := range staging {
					h.cloudIDs[id] = backend
				}
			}
			merged := h.rebuildMergedEntriesLocked()
			mergedSnap = make(map[string]json.RawMessage, len(merged))
			for k, v := range merged {
				mergedSnap[k] = v
			}
		}
		h.mu.Unlock()
		if genMatched && (stagingLen > 0 || len(prevRemoteIDs) > 0) {
			if len(prevRemoteIDs) > 0 {
				p.purgeExternallyDeletedCascadeCaches(prevRemoteIDs)
				if deletedAny, observedSig, hasSig := p.removeCascadesFromAllTrajectories(port, token, prevRemoteIDs); deletedAny {
					p.invalidateEnrichedListCache()
					if len(mergedSnap) == 0 {
						if hasSig {
							p.observeListSignature(context.Background(), observedSig)
						} else {
							p.events.requestCheck()
						}
					}
				}
			}
			if len(mergedSnap) > 0 {
				p.applyReactiveSummarySnapshotWithAuth(port, token, mergedSnap, false)
			}
			h.broadcast()
		}
	}
	defer func() {
		burstMu.Lock()
		if burstTimer != nil {
			burstTimer.Stop()
			burstTimer = nil
		}
		if !burstCommitted && frames > 0 && ctx.Err() == nil {
			commitBurstLocked()
		}
		burstMu.Unlock()
	}()

	isCloud := isCloudBackendType(backend)
	for {
		flag, body, err := readConnectEnvelope(resp.Body)
		if err != nil {
			// Transient EOF / idle HTTP/2 reset / network blip must NOT permanently disable
			// cloud support (even when 0 frames were received, e.g. user has 0 cloud conversations
			// or stream dropped before first frame on reconnect).
			return frames, remoteStreamRetry
		}
		if flag != 0 {
			if isPermanentRemoteBackendError(body) {
				availTimer.Stop()
				return frames, remoteStreamPermanentError
			}
			if isPreconditionRemoteBackendError(body) {
				availTimer.Stop()
				return frames, remoteStreamPrecondition
			}
			// Normal Connect end-of-stream or transient error: keep backend supported and reconnect.
			return frames, remoteStreamRetry
		}

		var env struct {
			Updates    map[string]json.RawMessage `json:"updates"`
			Deletes    []string                   `json:"deletes"`
			RemovedIDs []string                   `json:"removedIds"`
			DeletedIDs []string                   `json:"deletedIds"`
		}
		if err := json.Unmarshal(body, &env); err != nil {
			continue
		}
		for _, delList := range [][]string{env.Deletes, env.RemovedIDs, env.DeletedIDs} {
			for _, delID := range delList {
				if delID == "" {
					continue
				}
				if env.Updates == nil {
					env.Updates = make(map[string]json.RawMessage)
				}
				env.Updates[delID] = json.RawMessage("null")
			}
		}

		// Guard against older Antigravity builds that ignore the unknown JSON field `backend`
		// and echo local non-cloud summaries on every JetboxSubscribeToSummaries stream.
		// Check BEFORE marking remoteAvailable=true to avoid momentary false positives.
		if isCloud && len(env.Updates) > 0 {
			hasCloudEntry := false
			overlapsLocal := false
			h.mu.Lock()
			localMap := h.entriesByBackend[backendTypeLocal]
			for id, raw := range env.Updates {
				trimmed := bytes.TrimSpace(raw)
				if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
					continue
				}
				if summaryJSONHasCloudFlag(trimmed) {
					hasCloudEntry = true
					break
				}
				if _, inLocal := localMap[id]; inLocal {
					overlapsLocal = true
				}
			}
			h.mu.Unlock()
			if !hasCloudEntry && overlapsLocal {
				availTimer.Stop()
				return 0, remoteStreamPermanentError
			}
		}

		frames++
		if frames == 1 {
			h.setRemoteBackendAvailable(p, port, gen, backend, true)
		}

		burstMu.Lock()
		if !burstCommitted {
			for id, raw := range env.Updates {
				trimmed := bytes.TrimSpace(raw)
				if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
					delete(staging, id)
					continue
				}
				cp := make(json.RawMessage, len(trimmed))
				copy(cp, trimmed)
				staging[id] = cp
			}
			if len(env.Updates) < summariesInitialChunkSize {
				commitBurstLocked()
			} else {
				delay := summariesBurstIdleDelay.Load()
				if delay <= 0 {
					delay = 120 * time.Millisecond
				}
				if burstTimer == nil {
					burstTimer = time.AfterFunc(delay, func() {
						burstMu.Lock()
						defer burstMu.Unlock()
						if !burstCommitted && ctx.Err() == nil {
							commitBurstLocked()
						}
					})
				} else {
					burstTimer.Reset(delay)
				}
			}
			burstMu.Unlock()
			continue
		}
		burstMu.Unlock()

		if len(env.Updates) == 0 {
			continue
		}
		if ctx.Err() != nil {
			return frames, remoteStreamRetry
		}
		if p.applyReactiveSummaryUpdatesForBackendGen(port, token, backend, env.Updates, false, gen, true) {
			h.broadcast()
		}
	}
}

// isSideQuestionRawSummary reports whether a raw summary JSON belongs to an ephemeral /btw
// side-question branch (which upstream JetboxSubscribeToSummaries intentionally omits).
func isSideQuestionRawSummary(id string, raw json.RawMessage) bool {
	if isTrackedStandaloneFork(id) {
		return false
	}
	if defaultBtwTracker.isSideQuestion(id) {
		return true
	}
	if len(raw) == 0 {
		return false
	}
	return bytes.Contains(raw, []byte("CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION")) ||
		bytes.Contains(raw, []byte(`"isSideQuestion":true`)) ||
		bytes.Contains(raw, []byte(`"isSideQuestion": true`))
}

// purgeExternallyDeletedCascadeCaches clears all per-cascade derived caches (persisted yellow
// needsInput enrichment, hot trajectory cache, cached titles, attention dismissals, revert epoch,
// managed queue state, subagent links, live translations, side-question & draft state) without
// touching any local conversation files on disk.
func (p *Proxy) purgeExternallyDeletedCascadeCaches(ids []string) bool {
	if len(ids) == 0 {
		return false
	}
	hadEnrichment := false
	for _, id := range ids {
		if id == "" {
			continue
		}
		if defaultSummaryEnrichment.InvalidateReported(id) {
			hadEnrichment = true
		}
		purgeCascadeAuxiliaryCaches(id)
		ClearTrajectoryCache(id)
		ClearAttentionDismissed(id, "all")
		ClearCascadeRevertEpoch(id)
		ClearManagedQueueStateForCascade(id)
		clearSubagentLinksForCascade(id)
		if p != nil {
			p.liveTextTranslator.PurgeCascade(id)
			p.notifySideQuestionDeleted(id)
			p.MarkDraftDeletedForCascade(id)
		}
	}
	rawSummaryParsedMu.Lock()
	for _, id := range ids {
		if id != "" {
			delete(rawSummaryParsedCache, id)
		}
	}
	rawSummaryParsedMu.Unlock()
	return hadEnrichment
}

func (p *Proxy) removeCascadesFromAllTrajectories(port int, token string, ids []string) (bool, uint64, bool) {
	if p == nil || len(ids) == 0 {
		return false, 0, false
	}
	s := &p.allTrajectories
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.entries == nil {
		return false, 0, false
	}
	if port > 0 && (s.port != port || s.token != token) {
		return false, 0, false
	}
	removed := make([]string, 0, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, exists := s.entries[id]; exists {
			delete(s.entries, id)
			removed = append(removed, id)
		}
	}
	if len(removed) == 0 {
		return false, 0, false
	}
	s.body = nil
	if s.parsed != nil {
		s.parsed = s.parsed.cloneWithDelta(nil, nil, nil, removed)
	} else {
		s.parsed = buildTrajectoriesIndexFromMap(s.entries)
	}
	s.gen++
	sig, ok := s.parsed.computeListSignature()
	return true, sig, ok
}

// evictExternallyDeletedCascades reconciles gateway state when one or more cascades are confirmed
// deleted outside Multigravity (e.g. by desktop Antigravity or a third-party orchestrator like
// raft.build): removes them from summariesHub and allTrajectories, purges persisted enrichment
// (clearing stale yellow action/unread badges), records a short external-eviction guard against
// lagging GetAllCascadeTrajectories RAM zombies, and optionally pushes summaries_delta removals.
func (p *Proxy) evictExternallyDeletedCascades(ids []string, notifyEvents bool) bool {
	if p == nil || len(ids) == 0 {
		return false
	}
	dedup := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		dedup = append(dedup, id)
	}
	if len(dedup) == 0 {
		return false
	}

	evictedFromHub := false
	for _, id := range dedup {
		RecordExternallyEvictedCascade(id)
		if p.summariesHub.deleteEntryReported(id) {
			evictedFromHub = true
		}
	}
	hadEnrichment := p.purgeExternallyDeletedCascadeCaches(dedup)
	removedFromSnap, observedSig, hasSig := p.removeCascadesFromAllTrajectories(0, "", dedup)
	evictedAny := evictedFromHub || removedFromSnap || hadEnrichment

	if evictedAny {
		p.invalidateEnrichedListCache()
		if notifyEvents {
			if hasSig {
				p.observeListSignature(context.Background(), observedSig)
			} else {
				p.notifyEnrichedListChanged()
			}
		}
	}
	return evictedAny
}

// applyReactiveSummarySnapshot atomically refreshes an already-warm p.allTrajectories snapshot
// after a completed initial JetboxSubscribeToSummaries burst without intermediate partial storms.
// On cold start (when s.entries is nil or a flight is already merging Jetbox + GetAllCascadeTrajectories),
// it leaves s untouched so the merged snapshot preserves /btw side-question entries too.
func (p *Proxy) applyReactiveSummarySnapshot(port int, token string, snapshot map[string]json.RawMessage) {
	p.applyReactiveSummarySnapshotWithAuth(port, token, snapshot, true)
}

func (p *Proxy) applyReactiveSummarySnapshotWithAuth(port int, token string, snapshot map[string]json.RawMessage, localAuthoritative bool) {
	if len(snapshot) == 0 {
		return
	}
	s := &p.allTrajectories
	s.mu.Lock()
	var (
		observedSig uint64
		hasSig      bool
		droppedIDs  []string
	)
	if s.flight == nil && s.entries != nil && s.port == port && s.token == token {
		merged := snapshot
		added := false
		for id, raw := range s.entries {
			if _, exists := merged[id]; exists {
				continue
			}
			if IsCascadeDeletedOrEvicted(id) {
				droppedIDs = append(droppedIDs, id)
				continue
			}
			if localAuthoritative && !isSideQuestionRawSummary(id, raw) {
				// Authoritative local Jetbox full-burst snapshot omitted this normal session:
				// it was deleted externally, so do not resurrect it from stale s.entries.
				droppedIDs = append(droppedIDs, id)
				continue
			}
			if !added {
				merged = make(map[string]json.RawMessage, len(snapshot)+4)
				for k, v := range snapshot {
					merged[k] = v
				}
				added = true
			}
			merged[id] = raw
		}
		parsed := buildTrajectoriesIndexFromMap(merged)
		s.entries = merged
		s.body = nil // lazily serialized on next fetchAllTrajectoriesRaw
		s.parsed = parsed
		s.fetchedAt = time.Now()
		s.gen++
		observedSig, hasSig = parsed.computeListSignature()
	}
	s.mu.Unlock()

	if len(droppedIDs) > 0 {
		p.purgeExternallyDeletedCascadeCaches(droppedIDs)
	}
	p.invalidateEnrichedListCache()
	if hasSig {
		p.observeListSignature(context.Background(), observedSig)
	} else {
		p.events.requestCheck()
	}
}

// applyReactiveSummaryUpdates merges live JetboxSubscribeToSummaries deltas into p.allTrajectories
// in O(|delta|) JSON work (without unmarshaling/re-marshaling the entire conversation map on every frame)
// and marks s.body dirty for lazy serialization only when raw JSON bytes are requested.
func (p *Proxy) applyReactiveSummaryUpdates(port int, token string, updates map[string]json.RawMessage, isInitial bool) {
	p.applyReactiveSummaryUpdatesForBackend(port, token, backendTypeLocal, updates, isInitial)
}

func (p *Proxy) applyReactiveSummaryUpdatesForBackend(port int, token, backend string, updates map[string]json.RawMessage, isInitial bool) {
	p.applyReactiveSummaryUpdatesForBackendGen(port, token, backend, updates, isInitial, 0, false)
}

func (p *Proxy) applyReactiveSummaryUpdatesForBackendGen(port int, token, backend string, updates map[string]json.RawMessage, isInitial bool, expectedGen uint64, checkGen bool) bool {
	if backend == "" {
		backend = backendTypeLocal
	}
	// Pre-parse ONLY the |delta| entries outside any snapshot lock.
	deltaRaw := make(map[string]json.RawMessage, len(updates))
	deltaSigs := make(map[string]uint64, len(updates))
	deltaLive := make(map[string]subagentLive, len(updates))
	hasLive := make(map[string]bool, len(updates))
	var removed []string

	for id, raw := range updates {
		trimmed := bytes.TrimSpace(raw)
		if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
			removed = append(removed, id)
			continue
		}
		cp := make(json.RawMessage, len(trimmed))
		copy(cp, trimmed)
		deltaRaw[id] = cp
		sig, live, ok := parseSingleSummaryEntry(cp)
		deltaSigs[id] = sig
		if ok {
			deltaLive[id] = live
			hasLive[id] = true
		}
	}

	h := &p.summariesHub
	var initialSnapshot map[string]json.RawMessage
	h.mu.Lock()
	if checkGen && (h.port != port || h.runGen != expectedGen) {
		h.mu.Unlock()
		return false
	}
	if h.entriesByBackend == nil {
		h.entriesByBackend = make(map[string]map[string]json.RawMessage)
	}
	bm := h.entriesByBackend[backend]
	if bm == nil || isInitial {
		bm = make(map[string]json.RawMessage, len(deltaRaw))
		h.entriesByBackend[backend] = bm
	}
	for _, id := range removed {
		delete(bm, id)
		if h.gatOnlyIDs != nil {
			delete(h.gatOnlyIDs, id)
		}
		if isCloudBackendType(backend) && h.cloudIDs != nil && h.cloudIDs[id] == backend {
			delete(h.cloudIDs, id)
		}
	}
	for id, cp := range deltaRaw {
		bm[id] = cp
		if h.gatOnlyIDs != nil {
			delete(h.gatOnlyIDs, id)
		}
		if isCloudBackendType(backend) {
			if h.cloudIDs == nil {
				h.cloudIDs = make(map[string]string)
			}
			h.cloudIDs[id] = backend
		}
	}
	merged := h.rebuildMergedEntriesLocked()
	if isInitial && len(merged) > 0 {
		initialSnapshot = make(map[string]json.RawMessage, len(merged))
		for k, v := range merged {
			initialSnapshot[k] = v
		}
	}
	h.mu.Unlock()
	if checkGen {
		h.mu.Lock()
		stale := h.port != port || h.runGen != expectedGen
		h.mu.Unlock()
		if stale {
			return false
		}
	}
	for id := range deltaRaw {
		ClearExternallyEvictedCascade(id)
	}
	if len(removed) > 0 {
		for _, id := range removed {
			RecordExternallyEvictedCascade(id)
		}
		p.purgeExternallyDeletedCascadeCaches(removed)
	}
	if len(deltaRaw) > 0 || len(removed) > 0 {
		p.invalidateEnrichedListCache()
	}
	if len(deltaRaw) > 0 && defaultProjectActivity.RecordRawSummaries(deltaRaw) {
		p.invalidateProjectsListCache()
	}

	s := &p.allTrajectories
	s.mu.Lock()
	var observedSig uint64
	hasSig := false

	if (s.entries != nil || s.body != nil) && s.port == port && s.token == token && !isInitial {
		if s.entries == nil && s.body != nil {
			s.entries, s.parsed = parseAllTrajectoriesWithEntries(s.body)
		}
		if s.entries != nil {
			for _, id := range removed {
				delete(s.entries, id)
			}
			for id, cp := range deltaRaw {
				s.entries[id] = cp
			}
			s.parsed = s.parsed.cloneWithDelta(deltaSigs, deltaLive, hasLive, removed)
			s.body = nil // lazily serialized on next fetchAllTrajectoriesRaw
			s.fetchedAt = time.Now()
			s.gen++
			if sig, ok := s.parsed.computeListSignature(); ok {
				observedSig = sig
				hasSig = true
			}
		} else {
			s.fetchedAt = time.Time{}
			s.gen++
		}
	} else if isInitial && len(initialSnapshot) > 0 {
		parsed := buildTrajectoriesIndexFromMap(initialSnapshot)
		s.port = port
		s.token = token
		s.entries = initialSnapshot
		s.body = nil // lazily serialized on next fetchAllTrajectoriesRaw
		s.parsed = parsed
		s.fetchedAt = time.Now()
		s.gen++
		if sig, ok := parsed.computeListSignature(); ok {
			observedSig = sig
			hasSig = true
		}
	} else {
		// Force next snapshot read to incorporate fresh upstream state immediately.
		s.fetchedAt = time.Time{}
		s.gen++
	}
	s.mu.Unlock()

	if hasSig {
		p.observeListSignature(context.Background(), observedSig)
	} else {
		p.events.requestCheck()
	}
	return true
}

func buildTrajectoriesIndexFromMap(summaries map[string]json.RawMessage) *allTrajectoriesParsed {
	n := len(summaries)
	idx := &allTrajectoriesParsed{
		sortedIDs:        make([]string, 0, n),
		sigByID:          make(map[string]uint64, n),
		liveByID:         make(map[string]subagentLive, n),
		childrenByParent: make(map[string][]string),
	}
	for id, entry := range summaries {
		idx.sortedIDs = append(idx.sortedIDs, id)
		sig, live, ok := parseSingleSummaryEntry(entry)
		idx.sigByID[id] = sig
		if ok {
			idx.liveByID[id] = live
			if pid := subagentLiveParentKey(id, live); pid != "" {
				idx.childrenByParent[pid] = append(idx.childrenByParent[pid], id)
			}
		}
	}
	for pid, kids := range idx.childrenByParent {
		idx.childrenByParent[pid] = kids[:len(kids):len(kids)]
	}
	sort.Strings(idx.sortedIDs)
	return idx
}

func sleepContext(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
