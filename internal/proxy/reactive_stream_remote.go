package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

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
	backends := activeRemoteSummaryBackends()
	includeRC := includeRemoteControlSummariesEnabled()
	if includeRC {
		slog.Info("[RemoteControl] 📡 MGY_INCLUDE_REMOTE_CONTROL=1 enabled; subscribing to peer Remote Control summaries and locations on this gateway")
	}
	var wg sync.WaitGroup
	if includeRC {
		wg.Add(1)
		safeGo("reactiveSummaries.rcLocations", func() {
			defer wg.Done()
			h.runRemoteControlLocations(ctx, p, port, gen)
		})
	}
	for _, backend := range backends {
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
	url := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/ListProjects")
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
		_, outcome := h.streamRemoteSummariesOnce(ctx, p, port, token, gen, backend)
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
		if time.Since(attemptStart) >= remoteStreamHealthyMinDuration.Load() {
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
	url := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/JetboxSubscribeToSummaries")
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
		burstMu         sync.Mutex
		burstCommitted  bool
		burstTimer      *time.Timer
		evictTimer      *time.Timer
		staging         = make(map[string]json.RawMessage)
		explicitDeletes = make(map[string]struct{})
		pendingEvict    map[string]struct{}
		sawFullChunk    bool
	)
	hasPriorRemoteBaseline := func() bool {
		h.mu.Lock()
		n := len(h.entriesByBackend[backend])
		h.mu.Unlock()
		return n > 0
	}
	finalizePendingRemoteEvict := func() {
		burstMu.Lock()
		if ctx.Err() != nil || len(pendingEvict) == 0 {
			evictTimer = nil
			burstMu.Unlock()
			return
		}
		candidates := make([]string, 0, len(pendingEvict))
		for id := range pendingEvict {
			candidates = append(candidates, id)
		}
		pendingEvict = nil
		evictTimer = nil
		burstMu.Unlock()

		var actualEvicted []string
		h.mu.Lock()
		if h.port == port && h.runGen == gen && h.entriesByBackend != nil {
			remoteMap := h.entriesByBackend[backend]
			for _, oldID := range candidates {
				if _, stillPresent := remoteMap[oldID]; !stillPresent {
					continue
				}
				delete(remoteMap, oldID)
				if isCloudBackendType(backend) && h.cloudIDs != nil && h.cloudIDs[oldID] == backend {
					delete(h.cloudIDs, oldID)
				}
				actualEvicted = append(actualEvicted, oldID)
			}
			if len(actualEvicted) > 0 {
				h.rebuildMergedEntriesLocked()
			}
		}
		h.mu.Unlock()

		if len(actualEvicted) > 0 {
			p.purgeExternallyDeletedCascadeCaches(actualEvicted)
			if deletedAny, observedSig, hasSig := p.removeCascadesFromAllTrajectories(port, token, actualEvicted); deletedAny {
				p.invalidateEnrichedListCache()
				if hasSig {
					p.observeListSignature(context.Background(), observedSig)
				} else {
					p.events.requestCheck()
				}
			}
			h.broadcast()
		}
	}
	commitBurstLocked := func(fromEOF bool) {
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
		var deferredMissing []string
		var mergedSnap map[string]json.RawMessage
		var rcSample map[string]json.RawMessage
		stagingLen := len(staging)
		genMatched := false
		h.mu.Lock()
		if h.port == port && h.runGen == gen {
			genMatched = true
			if h.entriesByBackend == nil {
				h.entriesByBackend = make(map[string]map[string]json.RawMessage)
			}
			existing := h.entriesByBackend[backend]
			priorCount := len(existing)
			// Guard against empty keepalive frames or mid-stream drops wiping an existing baseline,
			// while still allowing clean EOF empty-burst eviction when the last single remote
			// cascade was genuinely deleted externally (priorCount == 1).
			if priorCount > 0 && stagingLen == 0 && len(explicitDeletes) == 0 && !(fromEOF && !sawFullChunk && priorCount == 1) {
				h.mu.Unlock()
				return
			}
			evictNow := priorCount == 0 || (fromEOF && !sawFullChunk && priorCount < summariesInitialChunkSize && (stagingLen > 0 || priorCount == 1))
			if evictNow {
				for oldID := range existing {
					if _, kept := staging[oldID]; !kept {
						prevRemoteIDs = append(prevRemoteIDs, oldID)
					}
				}
				h.entriesByBackend[backend] = staging
			} else {
				mergedRemote := make(map[string]json.RawMessage, priorCount+stagingLen)
				for oldID, oldRaw := range existing {
					if _, explicitDel := explicitDeletes[oldID]; explicitDel {
						prevRemoteIDs = append(prevRemoteIDs, oldID)
						continue
					}
					mergedRemote[oldID] = oldRaw
					if _, kept := staging[oldID]; !kept && !fromEOF {
						deferredMissing = append(deferredMissing, oldID)
					}
				}
				for id, raw := range staging {
					mergedRemote[id] = raw
				}
				h.entriesByBackend[backend] = mergedRemote
			}
			if backend == backendTypeRemoteControl && stagingLen > 0 {
				// Snapshot before unlocking h.mu because staging is now live in entriesByBackend[backend]
				// and may be mutated concurrently by DeleteEntry / PatchEntry* / subsequent stream frames.
				rcSample = make(map[string]json.RawMessage, len(staging))
				for k, v := range staging {
					rcSample[k] = v
				}
			}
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
		if len(deferredMissing) > 0 && ctx.Err() == nil {
			pendingEvict = make(map[string]struct{}, len(deferredMissing))
			for _, id := range deferredMissing {
				pendingEvict[id] = struct{}{}
			}
			grace := summariesReconnectEvictGrace.Load()
			if grace <= 0 {
				grace = 2 * time.Second
			}
			evictTimer = time.AfterFunc(grace, finalizePendingRemoteEvict)
		}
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
			if len(rcSample) > 0 {
				logRemoteControlSummarySchemaSample(rcSample)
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
		if evictTimer != nil {
			evictTimer.Stop()
			evictTimer = nil
		}
		pendingEvict = nil
		if !burstCommitted && frames > 0 && ctx.Err() == nil {
			commitBurstLocked(true)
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
			hasPrior := hasPriorRemoteBaseline()
			if len(env.Updates) == 0 && hasPrior {
				burstMu.Unlock()
				continue
			}
			if len(env.Updates) >= summariesInitialChunkSize {
				sawFullChunk = true
			}
			for id, raw := range env.Updates {
				trimmed := bytes.TrimSpace(raw)
				if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
					delete(staging, id)
					explicitDeletes[id] = struct{}{}
					continue
				}
				delete(explicitDeletes, id)
				cp := make(json.RawMessage, len(trimmed))
				copy(cp, trimmed)
				staging[id] = cp
			}
			if !hasPrior && len(env.Updates) < summariesInitialChunkSize {
				commitBurstLocked(false)
			} else {
				delay := summariesBurstIdleDelay.Load()
				if delay <= 0 {
					delay = 350 * time.Millisecond
				}
				if burstTimer == nil {
					burstTimer = time.AfterFunc(delay, func() {
						burstMu.Lock()
						defer burstMu.Unlock()
						if !burstCommitted && ctx.Err() == nil {
							commitBurstLocked(false)
						}
					})
				} else {
					burstTimer.Reset(delay)
				}
			}
			burstMu.Unlock()
			continue
		}
		if len(pendingEvict) > 0 && len(env.Updates) > 0 {
			canceledAny := false
			for id, raw := range env.Updates {
				if _, waiting := pendingEvict[id]; !waiting {
					continue
				}
				delete(pendingEvict, id)
				trimmed := bytes.TrimSpace(raw)
				if len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
					canceledAny = true
				}
			}
			if len(pendingEvict) == 0 {
				if evictTimer != nil {
					evictTimer.Stop()
					evictTimer = nil
				}
			} else if canceledAny && evictTimer != nil {
				grace := summariesReconnectEvictGrace.Load()
				if grace <= 0 {
					grace = 2 * time.Second
				}
				evictTimer.Reset(grace)
			}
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
		snapSigByID map[string]uint64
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
		snapSigByID = parsed.sigByID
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
	p.maybeAutoTranslateRawSummaries(snapshot, snapSigByID, "")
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

// jsonRawSemanticallyEqual compares two raw JSON summary payloads ignoring object key ordering
// and insignificant whitespace (e.g. Go canonical json.Marshal vs upstream ProtoJSON key order).
func jsonRawSemanticallyEqual(a, b json.RawMessage) bool {
	if bytes.Equal(a, b) {
		return true
	}
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	var va, vb interface{}
	if err := json.Unmarshal(a, &va); err != nil {
		return false
	}
	if err := json.Unmarshal(b, &vb); err != nil {
		return false
	}
	ca, err := json.Marshal(va)
	if err != nil {
		return false
	}
	cb, err := json.Marshal(vb)
	if err != nil {
		return false
	}
	return bytes.Equal(ca, cb)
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
	actualRemoved := removed[:0]
	for _, id := range removed {
		_, existed := bm[id]
		_, isGatOnly := h.gatOnlyIDs[id]
		if !isInitial && !existed && !isGatOnly {
			continue
		}
		actualRemoved = append(actualRemoved, id)
		delete(bm, id)
		if h.gatOnlyIDs != nil {
			delete(h.gatOnlyIDs, id)
		}
		if isCloudBackendType(backend) && h.cloudIDs != nil && h.cloudIDs[id] == backend {
			delete(h.cloudIDs, id)
		}
	}
	removed = actualRemoved
	changedDeltaCount := 0
	var newlyLinkedSideIDs []string
	for id, cp := range deltaRaw {
		if !isInitial {
			_, isGatOnly := h.gatOnlyIDs[id]
			if prevRaw, ok := bm[id]; ok && !isGatOnly {
				if bytes.Equal(prevRaw, cp) {
					delete(deltaRaw, id)
					delete(deltaSigs, id)
					delete(deltaLive, id)
					delete(hasLive, id)
					continue
				}
				if jsonRawSemanticallyEqual(prevRaw, cp) {
					// Normalize stored bytes to upstream's wire order so subsequent duplicate frames
					// short-circuit on the zero-alloc bytes.Equal fast path.
					bm[id] = cp
					delete(deltaRaw, id)
					delete(deltaSigs, id)
					delete(deltaLive, id)
					delete(hasLive, id)
					continue
				}
			}
			if curSideIDs := extractSideQuestionIDsFromRawSummary(cp); len(curSideIDs) > 0 {
				var prevSet map[string]struct{}
				if prevRaw := bm[id]; len(prevRaw) > 0 {
					if prevSideIDs := extractSideQuestionIDsFromRawSummary(prevRaw); len(prevSideIDs) > 0 {
						prevSet = make(map[string]struct{}, len(prevSideIDs))
						for _, sid := range prevSideIDs {
							prevSet[sid] = struct{}{}
						}
					}
				}
				for _, sid := range curSideIDs {
					if prevSet != nil {
						if _, existed := prevSet[sid]; existed {
							continue
						}
					}
					newlyLinkedSideIDs = append(newlyLinkedSideIDs, sid)
				}
			}
		}
		changedDeltaCount++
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
	if !isInitial && changedDeltaCount == 0 && len(removed) == 0 {
		h.mu.Unlock()
		// Return false so stream callers skip redundant h.broadcast() wakeups on no-op frames.
		return false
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
	forceLocalReconcile := false
	for _, sid := range newlyLinkedSideIDs {
		p.NoteActiveSideQuestion(sid)
		if backend == backendTypeLocal {
			MarkCascadeMutated(sid, 4*time.Second)
			forceLocalReconcile = true
		}
	}
	for id := range deltaRaw {
		ClearExternallyEvictedCascade(id)
		if !isInitial && backend == backendTypeLocal {
			invalidateAnnotationFieldsEntry(id)
		}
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
	if len(deltaRaw) > 0 {
		if _, orderChanged := defaultProjectActivity.RecordRawSummariesDetailed(deltaRaw); orderChanged {
			p.invalidateProjectsListCacheOnly()
		}
	}

	s := &p.allTrajectories
	s.mu.Lock()
	var observedSig uint64
	hasSig := false
	if forceLocalReconcile {
		s.forceFullReconcile = true
	}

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
	if len(deltaRaw) > 0 {
		p.maybeAutoTranslateRawSummaries(deltaRaw, deltaSigs, backend)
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

// logRemoteControlSummarySchemaSample emits a single privacy-safe structural log when
// MGY_INCLUDE_REMOTE_CONTROL=1 receives its initial peer summary burst (keys and truncated
// non-PII environmentId prefixes only; never logs titles, prompts, or file paths).
func logRemoteControlSummarySchemaSample(staging map[string]json.RawMessage) {
	if len(staging) == 0 {
		return
	}
	offlineCount := 0
	var sampleTopKeys []string
	var sampleMetaKeys []string
	envPrefixes := make(map[string]struct{})
	hasRCDetails := false

	for _, raw := range staging {
		var obj map[string]interface{}
		if json.Unmarshal(raw, &obj) != nil || obj == nil {
			continue
		}
		if isRemoteControlMirrorSummary(obj) {
			offlineCount++
		}
		if len(sampleTopKeys) == 0 {
			for k := range obj {
				sampleTopKeys = append(sampleTopKeys, k)
			}
			sort.Strings(sampleTopKeys)
		}
		if tm, ok := obj["trajectoryMetadata"].(map[string]interface{}); ok && tm != nil {
			if len(sampleMetaKeys) == 0 {
				for k := range tm {
					sampleMetaKeys = append(sampleMetaKeys, k)
				}
				sort.Strings(sampleMetaKeys)
			}
			if eid, ok := tm["environmentId"].(string); ok {
				eid = strings.TrimSpace(eid)
				if len(eid) > 8 {
					eid = eid[:8]
				}
				if eid != "" && len(envPrefixes) < 6 {
					envPrefixes[eid] = struct{}{}
				}
			}
			if _, ok := tm["remoteControlDetails"]; ok {
				hasRCDetails = true
			}
		}
	}
	envs := make([]string, 0, len(envPrefixes))
	for e := range envPrefixes {
		envs = append(envs, e)
	}
	sort.Strings(envs)
	slog.Info("[RemoteControl] 📡 Initial peer summary burst synced",
		"total", len(staging),
		"offline_cache", offlineCount,
		"env_id_prefixes", strings.Join(envs, ","),
		"has_rc_details", hasRCDetails,
		"sample_keys", strings.Join(sampleTopKeys, ","),
		"meta_keys", strings.Join(sampleMetaKeys, ","),
	)
}
