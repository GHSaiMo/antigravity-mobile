package proxy

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"sync"
	"time"
)

// streamFirstFetchErrBackoff controls retry backoffs when a cascade stream's initial
// upstream fetch fails. Package-level vars so unit tests can shorten retry wait times.
var (
	streamFirstFetchErrBackoff      = 1000 * time.Millisecond
	streamFirstFetchErrBackoffMid   = 2000 * time.Millisecond
	streamFirstFetchErrBackoffHeavy = 5000 * time.Millisecond
)

// cascadeStreamHubKey identifies a shared stream producer. Clients sharing the same
// (cascadeID, uiLang, langHint) share one upstream polling/reactive producer and parse pass,
// while projecting independent wire shapes (format=messages vs steps, messages=0, paged/stepWindow,
// delta=0/1/2, sinceRev) on their own decoupled writer/ping loops.
type cascadeStreamHubKey struct {
	cascadeID string
	uiLang    string
	langHint  string
}

// cascadeStreamSnapshot is an immutable broadcast frame published by a cascadeStreamSlot
// producer and read concurrently by all subscribers on that slot.
type cascadeStreamSnapshot struct {
	seq                 uint64
	fetchedAt           time.Time
	err                 error
	errMsg              string
	rawResp             *upstreamTrajectoryResp
	stepHashes          []uint64
	stepLightHashes     []uint64
	details             TrajectoryDetails
	desktopModel        string
	desktopModelName    string
	liveTranslations    map[string]string
	swarmBrief          *SwarmBrief
	sugResponses        []string
	sugSource           string
	queueMode           string
	managedQueueEnabled bool
	deliveryStrategy    string
	subagentModel       string
	isCloud             bool
	fallbackTitle       string
}

type cascadeStreamSub struct {
	ch     chan *cascadeStreamSnapshot // cap 1 bounded coalescing channel; newest snapshot wins
	seeded bool
}

type cascadeStreamSlot struct {
	key          cascadeStreamHubKey
	hub          *cascadeStreamHub
	proxy        *Proxy
	initialTitle string
	ctx          context.Context
	cancel       context.CancelFunc
	stopCh       chan struct{}
	wakeCh       chan struct{}
	doneCh       chan struct{}

	mu          sync.Mutex
	subs        map[*cascadeStreamSub]struct{}
	latest      *cascadeStreamSnapshot
	seq         uint64
	forceFresh  bool
	hasUnseeded bool
	stopped     bool
}

// cascadeStreamHub multiplexes concurrent /gateway/cascade/stream WebSocket clients
// watching the same (cascadeID, uiLang, langHint) onto a single producer goroutine.
// Zero value is ready to use.
type cascadeStreamHub struct {
	mu            sync.Mutex
	slots         map[cascadeStreamHubKey]*cascadeStreamSlot
	cascadeRefCnt map[string]int
}

func resetTickerSafe(t *time.Ticker, d time.Duration) {
	if d <= 0 {
		d = time.Millisecond
	}
	t.Stop()
	select {
	case <-t.C:
	default:
	}
	t.Reset(d)
}

func deliverCoalescedSnapshot(ch chan *cascadeStreamSnapshot, snap *cascadeStreamSnapshot) {
	select {
	case ch <- snap:
		return
	default:
	}
	// Drop stale unread snapshot so slow consumers always receive the freshest frame
	// and never block the shared producer.
	select {
	case <-ch:
	default:
	}
	select {
	case ch <- snap:
	default:
	}
}

// isStreamSnapshotFresh reports whether slot.latest still matches a fresh, clean trajCache entry
// so newly joining subscribers can receive it in 0ms without an extra upstream RPC, while
// reconnects after cache invalidation/expiration trigger an immediate fresh producer fetch.
func isStreamSnapshotFresh(cascadeID string, snap *cascadeStreamSnapshot) bool {
	if snap == nil || snap.err != nil || snap.rawResp == nil {
		return false
	}
	defaultTrajCache.trajCacheMu.RLock()
	cached, ok := defaultTrajCache.trajCache[cascadeID]
	fresh := ok && cached != nil &&
		cached.data == snap.rawResp &&
		cached.dirtyFromIdx == trajDirtyClean &&
		time.Since(cached.fetchedAt) < 15*time.Second
	defaultTrajCache.trajCacheMu.RUnlock()
	return fresh
}

// Subscribe attaches a WebSocket client to the shared producer for key, starting one if absent.
// The returned cleanup function detaches the client and stops the producer when the last
// subscriber leaves.
func (h *cascadeStreamHub) Subscribe(p *Proxy, key cascadeStreamHubKey, initialTitle string) (*cascadeStreamSub, func()) {
	sub := &cascadeStreamSub{
		ch: make(chan *cascadeStreamSnapshot, 1),
	}

	h.mu.Lock()
	if h.slots == nil {
		h.slots = make(map[cascadeStreamHubKey]*cascadeStreamSlot)
	}
	if h.cascadeRefCnt == nil {
		h.cascadeRefCnt = make(map[string]int)
	}
	slot := h.slots[key]
	started := false
	needWake := false
	if slot == nil {
		ctx, cancel := context.WithCancel(context.Background())
		slot = &cascadeStreamSlot{
			key:          key,
			hub:          h,
			proxy:        p,
			initialTitle: initialTitle,
			ctx:          ctx,
			cancel:       cancel,
			stopCh:       make(chan struct{}),
			wakeCh:       make(chan struct{}, 1),
			doneCh:       make(chan struct{}),
			subs:         map[*cascadeStreamSub]struct{}{sub: {}},
			hasUnseeded:  true,
		}
		h.slots[key] = slot
		h.cascadeRefCnt[key.cascadeID]++
		// Serialize SetActiveStream/ClearActiveStream under h.mu (lock order h.mu -> p.activeStreamMu)
		// so a concurrent unsubscribe cannot wipe a newer subscription's active stream state.
		p.SetActiveStream(key.cascadeID, initialTitle)
		started = true
	} else {
		slot.mu.Lock()
		slot.subs[sub] = struct{}{}
		latest := slot.latest
		if latest != nil && isStreamSnapshotFresh(key.cascadeID, latest) {
			sub.seeded = true
			deliverCoalescedSnapshot(sub.ch, latest)
		} else {
			slot.hasUnseeded = true
			if latest != nil {
				slot.forceFresh = true
				needWake = true
			}
		}
		slot.mu.Unlock()
	}
	h.mu.Unlock()

	if started {
		safeGo("streamHub.producer", func() {
			slot.run()
		})
	} else if needWake {
		select {
		case slot.wakeCh <- struct{}{}:
		default:
		}
	}

	var unsubOnce sync.Once
	return sub, func() {
		unsubOnce.Do(func() {
			var cancelFn context.CancelFunc

			h.mu.Lock()
			slot.mu.Lock()
			delete(slot.subs, sub)
			empty := len(slot.subs) == 0
			if empty && !slot.stopped {
				slot.stopped = true
				close(slot.stopCh)
				cancelFn = slot.cancel
			}
			slot.mu.Unlock()
			if empty {
				if h.slots[key] == slot {
					delete(h.slots, key)
					h.cascadeRefCnt[key.cascadeID]--
					if h.cascadeRefCnt[key.cascadeID] <= 0 {
						delete(h.cascadeRefCnt, key.cascadeID)
						p.ClearActiveStream(key.cascadeID)
					}
				}
			}
			h.mu.Unlock()

			if cancelFn != nil {
				cancelFn()
			}
		})
	}
}

// StopAll stops all active cascade stream producers during graceful gateway shutdown.
func (h *cascadeStreamHub) StopAll() {
	h.mu.Lock()
	slots := make([]*cascadeStreamSlot, 0, len(h.slots))
	for _, slot := range h.slots {
		slots = append(slots, slot)
	}
	h.slots = nil
	h.cascadeRefCnt = nil
	h.mu.Unlock()

	for _, slot := range slots {
		var cancelFn context.CancelFunc
		slot.mu.Lock()
		if !slot.stopped {
			slot.stopped = true
			close(slot.stopCh)
			cancelFn = slot.cancel
		}
		slot.mu.Unlock()
		if cancelFn != nil {
			cancelFn()
		}
	}
}

func (s *cascadeStreamSlot) isStopped() bool {
	s.mu.Lock()
	stopped := s.stopped
	s.mu.Unlock()
	return stopped
}

func (s *cascadeStreamSlot) takeForceFresh() bool {
	s.mu.Lock()
	v := s.forceFresh
	s.forceFresh = false
	s.mu.Unlock()
	return v
}

func (s *cascadeStreamSlot) publish(snap *cascadeStreamSnapshot) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped {
		return
	}
	s.seq++
	snap.seq = s.seq
	s.latest = snap
	s.hasUnseeded = false
	for sub := range s.subs {
		sub.seeded = true
		deliverCoalescedSnapshot(sub.ch, snap)
	}
}

func (s *cascadeStreamSlot) deliverLatestToUnseeded(rawResp *upstreamTrajectoryResp) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped || !s.hasUnseeded || s.latest == nil || s.latest.err != nil {
		return
	}
	if rawResp != nil && s.latest.rawResp != rawResp {
		cp := *s.latest
		cp.rawResp = rawResp
		cp.stepHashes, cp.stepLightHashes = cachedStepHashesPairForTrajectory(rawResp)
		cp.fetchedAt = time.Now()
		s.latest = &cp
	}
	s.hasUnseeded = false
	for sub := range s.subs {
		if !sub.seeded {
			sub.seeded = true
			deliverCoalescedSnapshot(sub.ch, s.latest)
		}
	}
}

func (s *cascadeStreamSlot) run() {
	defer close(s.doneCh)

	p := s.proxy
	cascadeID := s.key.cascadeID
	streamUILang := s.key.uiLang
	streamLangHint := s.key.langHint

	releaseReactive := p.agentStateHub.Acquire(p, cascadeID)
	defer releaseReactive()

	touchCh, cleanupTouch := p.registerStreamTouchListener(cascadeID)
	defer cleanupTouch()

	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()

	lastRawSig := ""
	firstFetch := true
	firstFetchErrCount := 0
	cachedStreamTitle := s.initialTitle
	lastTitleLookupTime := time.Time{}
	var lastDetails TrajectoryDetails
	var lastSummarySig uint64
	haveSummarySig := false
	var lastFetchAt time.Time
	forceFreshNext := false
	const streamTouchCoalesceWindow = 65 * time.Millisecond

	runCycle := func() {
		if s.isStopped() {
			return
		}
		lastFetchAt = time.Now()
		if s.takeForceFresh() {
			forceFreshNext = true
		}

		p.mu.RLock()
		port := p.activePort
		token := p.activeToken
		p.mu.RUnlock()

		if port == 0 {
			resetTickerSafe(ticker, 1000*time.Millisecond)
			return
		}

		recentlyMutated := isCascadeRecentlyMutated(cascadeID)
		voiceActiveOrPending := IsCascadeRecentlyVoiceActive(cascadeID) || HasPendingVoiceSummary(cascadeID)
		maxAge := 340 * time.Millisecond
		if forceFreshNext {
			maxAge = 0
			forceFreshNext = false
		} else if firstFetch {
			lastSummarySig, haveSummarySig = p.cascadeSummarySignature(cascadeID, port, token)
		} else if recentlyMutated || voiceActiveOrPending {
			maxAge = 250 * time.Millisecond
		} else if lastDetails.Status != "" && !isActiveInteractionRunStatus(lastDetails.Status) && lastDetails.PendingInteraction == nil && len(lastDetails.QueuedMessages) == 0 {
			maxAge = 15 * time.Second
			if sig, ok := p.cascadeSummarySignature(cascadeID, port, token); ok {
				if haveSummarySig && sig != lastSummarySig {
					maxAge = 0
				}
				lastSummarySig, haveSummarySig = sig, true
			}
		}

		if firstFetch {
			defaultTrajectoryProgressHub.publish(cascadeID, TrajectoryFetchProgress{
				Stage:   "loading_trajectory",
				Percent: 18,
			})
		}

		t1 := time.Now()
		rawResp, err := p.fetchUpstreamTrajectoryWithMaxAgeContext(s.ctx, cascadeID, port, token, maxAge)
		if (firstFetch || errors.Is(err, ErrUpstreamCascadeNotFound)) &&
			(err != nil || (rawResp != nil && len(rawResp.Trajectory.Steps) == 0)) &&
			port > 0 &&
			!errors.Is(err, errUpstreamTrajectoryTooLarge) {
			if p.IsCloudCascade(cascadeID) || p.IsRemoteControlCascade(cascadeID) {
				if errors.Is(err, ErrUpstreamCascadeNotFound) {
					p.maybeEvictNotFoundCascade(cascadeID)
				}
			} else {
				if firstFetch {
					defaultTrajectoryProgressHub.publish(cascadeID, TrajectoryFetchProgress{
						Stage:   "loading_trajectory",
						Percent: 32,
					})
				}
				loadErr := p.LoadTrajectoryContext(s.ctx, cascadeID, port, token)
				if loadErr == nil {
					defaultTrajCache.trajCacheMu.Lock()
					delete(defaultTrajCache.trajCache, cascadeID)
					defaultTrajCache.trajCacheMu.Unlock()
					trajFlights.forget(cascadeID)
					if retryResp, retryErr := p.fetchUpstreamTrajectoryWithMaxAgeContext(s.ctx, cascadeID, port, token, 0); retryErr == nil && retryResp != nil {
						rawResp = retryResp
						err = nil
					}
				} else if errors.Is(err, ErrUpstreamCascadeNotFound) && errors.Is(loadErr, ErrUpstreamCascadeNotFound) {
					p.maybeEvictNotFoundCascade(cascadeID)
				}
			}
		}
		if s.isStopped() {
			return
		}
		if time.Since(t1) > 100*time.Millisecond {
			slog.Debug("stream perf: slow fetchUpstream", "cascade_id", cascadeID, "took", time.Since(t1))
		}

		desktopModel, desktopModelName := readDesktopSelectedModelCachedForPath(p.resolveAntigravitySubPath("antigravity_state.pbtxt"), time.Second)
		if err != nil {
			safeErr := sanitizeStreamErrorForClient(err)
			firstFetchErrCount++
			s.publish(&cascadeStreamSnapshot{
				fetchedAt:        time.Now(),
				err:              err,
				errMsg:           safeErr,
				desktopModel:     desktopModel,
				desktopModelName: desktopModelName,
				fallbackTitle:    s.initialTitle,
			})
			backoff := streamFirstFetchErrBackoff
			if errors.Is(err, ErrUpstreamCascadeNotFound) || firstFetchErrCount >= 6 {
				backoff = streamFirstFetchErrBackoffHeavy
			} else if firstFetchErrCount >= 3 {
				backoff = streamFirstFetchErrBackoffMid
			}
			resetTickerSafe(ticker, backoff)
			return
		}
		firstFetchErrCount = 0

		if voiceActiveOrPending && !firstFetch {
			_ = p.fetchUpstreamVoiceChats(s.ctx, cascadeID, port, token, 900*time.Millisecond)
		}
		subFrame := p.newSubagentFrameView()
		cmSig := p.contextMeterCacheSignature(cascadeID)
		rawSig := rawTrajectorySignature(rawResp) + "|" + p.subagentLiveSignatureWithView(rawResp, subFrame) + "|" + p.sideQuestionLiveSignatureContext(s.ctx, cascadeID) + "|" + GetSwarmSignature(cascadeID) + "|" + desktopModel + "|" + p.liveStreamAuxSignature(cascadeID) + "|" + p.proceedDismissedSignature(cascadeID, len(rawResp.Trajectory.Steps)) + "|ar:" + strconv.FormatInt(AttentionRevision(cascadeID), 10) + "|" + p.nextPromptSignature(cascadeID) + "|" + p.liveTextTranslateSignature(cascadeID) + "|" + cmSig + "|" + p.voiceChatsSignature(cascadeID) + "|ci:" + p.ciRunsSignature(cascadeID)
		if !firstFetch && rawSig == lastRawSig && (time.Since(lastTitleLookupTime) < 2*time.Second || cachedStreamTitle != "") {
			s.deliverLatestToUnseeded(rawResp)
			if lastDetails.Status == "CASCADE_RUN_STATUS_RUNNING" || len(lastDetails.QueuedMessages) > 0 {
				if p.agentStateHub.IsLive(cascadeID) {
					resetTickerSafe(ticker, 900*time.Millisecond)
				} else {
					resetTickerSafe(ticker, 350*time.Millisecond)
				}
			} else if recentlyMutated {
				resetTickerSafe(ticker, 300*time.Millisecond)
			} else if voiceActiveOrPending {
				resetTickerSafe(ticker, 1000*time.Millisecond)
			} else {
				resetTickerSafe(ticker, 2000*time.Millisecond)
			}
			return
		}
		lastRawSig = rawSig

		if firstFetch {
			defaultTrajectoryProgressHub.publish(cascadeID, TrajectoryFetchProgress{
				Stage:         "parsing",
				Percent:       80,
				LoadedSteps:   len(rawResp.Trajectory.Steps),
				ExpectedSteps: rawResp.NumTotalSteps,
			})
		}

		t2 := time.Now()
		prevQueuedCount := len(lastDetails.QueuedMessages)
		details := p.ParseTrajectoryDetailsCached(rawResp)
		p.enrichDetailsWithVoiceChats(s.ctx, cascadeID, port, token, &details, firstFetch)
		if !details.IsScheduledTask && details.ParentConversation == "" {
			parentBranchID := ""
			if details.BranchOrigin != nil {
				parentBranchID = details.BranchOrigin.ParentCascadeID
			}
			if p.resolveCascadeScheduledTask(s.ctx, cascadeID, rawResp, parentBranchID, port, token) {
				applyScheduledTaskFlag(&details, true)
			}
		}
		if time.Since(t2) > 100*time.Millisecond {
			slog.Debug("stream perf: slow ParseTrajectoryDetails", "cascade_id", cascadeID, "took", time.Since(t2))
		}
		details.Subagents = p.enrichSubagentsForCascadeWithView(cascadeID, details.Subagents, subFrame)
		for _, sa := range details.Subagents {
			if sa.Status == subagentStatusRunning {
				promoteDetailsForActiveSubagents(&details)
				break
			}
		}
		if !details.HasRunningSubagents && subFrame.hasRunningDescendant(cascadeID) {
			promoteDetailsForActiveSubagents(&details)
		}
		if details.PendingInteraction == nil {
			p.attachWaitingSubagentPendingInteraction(s.ctx, cascadeID, &details, subFrame, port, token)
		}
		details.AllMessages = p.enrichSubagentMessagesWithView(details.AllMessages, subFrame)
		registerTrajectorySubagentLinks(cascadeID, details.ParentConversation, details.Subagents, details.AllMessages)
		details.BranchOrigin = p.reconcileBranchOriginWithForkLineage(cascadeID, details.BranchOrigin, port, token)
		if details.BranchOrigin != nil && details.BranchOrigin.ParentCascadeID != "" && details.BranchOrigin.ParentTitle == "" {
			originCopy := *details.BranchOrigin
			if pt := p.lookupCascadeTitle(originCopy.ParentCascadeID, port, token); pt != "" {
				originCopy.ParentTitle = pt
			}
			details.BranchOrigin = &originCopy
		}
		if details.BranchOrigin == nil || !details.BranchOrigin.IsSideQuestion {
			if firstFetch {
				cards, _ := p.buildSideQuestionCardsForLangFast(cascadeID, details.AllMessages, streamUILang)
				details.SideQuestions = cards
				cid, pPort, pTok := cascadeID, port, token
				slotCtx := s.ctx
				safeGo("streamHub.sideQuestions", func() {
					bgCtx, bgCancel := context.WithTimeout(slotCtx, 10*time.Second)
					defer bgCancel()
					p.collectSideQuestionEntries(bgCtx, cid, pPort, pTok)
					if slotCtx.Err() == nil {
						p.notifyStreamTouch(cid)
					}
				})
			} else {
				details.SideQuestions = p.buildSideQuestionCardsForLang(s.ctx, cascadeID, details.AllMessages, port, token, streamUILang)
			}
		}
		if details.Title != "" && !isUntitledPlaceholderTitle(details.Title) {
			cachedStreamTitle = details.Title
		} else if cachedStreamTitle != "" && !isUntitledPlaceholderTitle(cachedStreamTitle) {
			details.Title = cachedStreamTitle
		} else if firstFetch || time.Since(lastTitleLookupTime) >= 2*time.Second {
			lastTitleLookupTime = time.Now()
			if t := p.lookupCascadeTitle(cascadeID, port, token); t != "" {
				details.Title = t
				cachedStreamTitle = t
			}
		}
		fetchedLivePending := false
		if firstFetch && details.Status != "CASCADE_RUN_STATUS_RUNNING" && len(details.QueuedMessages) == 0 {
			if qm, ok := p.PeekCachedPendingMessages(cascadeID); ok {
				details.QueuedMessages = qm
				fetchedLivePending = true
			} else {
				cid, pPort, pTok := cascadeID, port, token
				safeGo("streamHub.pendingMessages", func() {
					if qm := p.GetCachedOrFetchPendingMessages(cid, pPort, pTok); len(qm) > 0 {
						p.notifyStreamTouch(cid)
					}
				})
			}
		} else if firstFetch || details.Status == "CASCADE_RUN_STATUS_RUNNING" || len(details.QueuedMessages) > 0 || prevQueuedCount > 0 {
			if qm := p.GetCachedOrFetchPendingMessages(cascadeID, port, token); qm != nil {
				details.QueuedMessages = qm
				fetchedLivePending = true
			}
		}
		if details.QueuedMessages == nil {
			details.QueuedMessages = []QueuedMessageItem{}
		}
		details.QueuedMessages = p.MergeWithManagedQueuedMessages(cascadeID, details.QueuedMessages)
		if len(details.QueuedMessages) > 0 && (fetchedLivePending || len(details.AllMessages) > 0) {
			details.QueuedMessages = p.FilterQueuedMessagesAgainstTrajectory(cascadeID, details.QueuedMessages, rawResp.Trajectory.Steps, details.AllMessages)
		}
		details.AllMessages = p.AppendPendingImmediateUserMessages(cascadeID, rawResp, rawResp.Trajectory.Steps, details.AllMessages)
		details.ScheduledMessages = p.GetScheduledPrompts(cascadeID)
		p.TryDispatchManagedQueueAsync(cascadeID, &details)
		if firstFetch {
			defaultTrajectoryProgressHub.publish(cascadeID, TrajectoryFetchProgress{
				Stage:         "syncing_meta",
				Percent:       92,
				LoadedSteps:   len(rawResp.Trajectory.Steps),
				ExpectedSteps: rawResp.NumTotalSteps,
			})
		}
		var baseMeta *ContextMeterItem
		if firstFetch {
			if cachedMeta, ok := p.peekCachedUpstreamGeneratorMetadata(cascadeID); ok {
				baseMeta = cachedMeta
			} else {
				cid, pPort, pTok := cascadeID, port, token
				slotCtx := s.ctx
				safeGo("streamHub.generatorMetadata", func() {
					bgCtx, bgCancel := context.WithTimeout(slotCtx, 10*time.Second)
					defer bgCancel()
					if m := p.fetchUpstreamGeneratorMetadataContext(bgCtx, cid, pPort, pTok); m != nil && slotCtx.Err() == nil {
						p.notifyStreamTouch(cid)
					}
				})
			}
		} else {
			baseMeta = p.fetchUpstreamGeneratorMetadataContext(s.ctx, cascadeID, port, token)
		}
		if baseMeta != nil || !firstFetch {
			details.ContextMeter = applyTrajectoryContextEnrichmentForLang(
				withActivityTimestamps(
					baseMeta,
					extractLastActivityAt(rawResp.Trajectory.Steps),
					extractLastModelCallAt(rawResp.Trajectory.Steps),
				),
				rawResp.Trajectory.Steps,
				details.AllMessages,
				streamUILang,
			)
		}
		if sink := p.NotificationSink(); sink != nil {
			sink.OnTrajectoryUpdate(&details)
		}
		liveTranslations := p.ApplyLiveTextTranslations(cascadeID, &details, streamLangHint, true)
		details.AllMessages = localizeTrajectoryMessagesForLang(details.AllMessages, streamUILang)
		details.PendingInteraction = LocalizePendingInteractionForLang(details.PendingInteraction, streamUILang)
		details.TurnOutline = localizeTurnOutlineForLang(details.TurnOutline, streamUILang)
		details.Duration = localizeDurationTextForLang(details.Duration, streamUILang)
		details.ErrorMessage = localizeErrorMessageForLang(details.ErrorMessage, streamUILang)
		sugResponses, sugSource := p.ResolveOrScheduleNextPrompt(cascadeID, &details, rawResp, true)
		swarmBrief := p.ApplySwarmBriefTranslation(cascadeID, GetSwarmBrief(cascadeID), streamLangHint, true)
		subagentModel := resolveSubagentSessionModel(cascadeID, &details)
		details.ContextMeter = sanitizeContextMeterForClient(details.ContextMeter)

		lastDetails = details
		firstFetch = false

		stepHashes, stepLightHashes := cachedStepHashesPairForTrajectory(rawResp)
		snap := &cascadeStreamSnapshot{
			fetchedAt:           time.Now(),
			rawResp:             rawResp,
			stepHashes:          stepHashes,
			stepLightHashes:     stepLightHashes,
			details:             details,
			desktopModel:        desktopModel,
			desktopModelName:    desktopModelName,
			liveTranslations:    liveTranslations,
			swarmBrief:          swarmBrief,
			sugResponses:        sugResponses,
			sugSource:           sugSource,
			queueMode:           p.GetQueueMode(cascadeID),
			managedQueueEnabled: p.GetManagedQueueEnabled(),
			deliveryStrategy:    p.GetMessageDeliveryStrategy(),
			subagentModel:       subagentModel,
			isCloud:             p.IsCloudCascade(cascadeID),
			fallbackTitle:       s.initialTitle,
		}
		s.publish(snap)

		if details.Status == "CASCADE_RUN_STATUS_RUNNING" || len(details.QueuedMessages) > 0 {
			if p.agentStateHub.IsLive(cascadeID) {
				resetTickerSafe(ticker, 900*time.Millisecond)
			} else {
				resetTickerSafe(ticker, 350*time.Millisecond)
			}
		} else if recentlyMutated {
			resetTickerSafe(ticker, 300*time.Millisecond)
		} else if voiceActiveOrPending || HasPendingVoiceSummary(cascadeID) {
			resetTickerSafe(ticker, 1000*time.Millisecond)
		} else {
			resetTickerSafe(ticker, 2000*time.Millisecond)
		}
	}

	// Immediate first fetch on slot startup — zero ticker delay.
	runCycle()

	for {
		select {
		case <-s.stopCh:
			return
		case <-s.wakeCh:
			forceFreshNext = true
			runCycle()
		case <-touchCh:
			forceFreshNext = true
			wait := streamTouchCoalesceWindow - time.Since(lastFetchAt)
			if wait < 10*time.Millisecond {
				wait = 10 * time.Millisecond
			}
			resetTickerSafe(ticker, wait)
		case <-ticker.C:
			runCycle()
		}
	}
}
