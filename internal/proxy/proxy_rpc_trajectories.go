package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	getAllTrajectoriesListBudget           = 6 * time.Second
	getAllTrajectoriesSQLiteFallbackBudget = 2 * time.Second
	warmFallbackOverlayMaxAge              = 5 * time.Minute
)

// warmSameUpstreamFallbackOverlay collects non-evicted summaries from the same upstream's
// warm in-memory caches (reactive summaries hub + recent allTrajectories snapshot) so a
// transient SQLite fallback never drops cloud sessions or not-yet-flushed local sessions.
// Account switches and upstream changes clear both caches, so cross-account leakage cannot occur.
func (p *Proxy) warmSameUpstreamFallbackOverlay(port int, token string) map[string]json.RawMessage {
	if port <= 0 {
		return nil
	}
	var overlay map[string]json.RawMessage
	addFrom := func(src map[string]json.RawMessage) {
		if len(src) == 0 {
			return
		}
		if overlay == nil {
			overlay = make(map[string]json.RawMessage, len(src))
		}
		for id, raw := range src {
			if len(raw) == 0 || IsCascadeDeletedOrEvicted(id) {
				continue
			}
			overlay[id] = raw
		}
	}
	s := &p.allTrajectories
	s.mu.Lock()
	if s.port == port && s.token == token && len(s.entries) > 0 && !s.fetchedAt.IsZero() && time.Since(s.fetchedAt) <= warmFallbackOverlayMaxAge {
		addFrom(s.entries)
	}
	s.mu.Unlock()
	if hubEntries, hasHub := p.summariesHub.SnapshotEntries(port); hasHub && len(hubEntries) > 0 {
		if activePort, activeToken := p.ActiveUpstream(); activePort == port && activeToken == token {
			addFrom(hubEntries)
		}
	}
	return overlay
}

type enrichedListFlightResult struct {
	respBytes     []byte
	etag          string
	archivedCount int
}

func (p *Proxy) handleGetAllCascadeTrajectories(w http.ResponseWriter, r *http.Request, port int, token string) {
	if p.CloudBackend() == "" {
		p.NudgeRemoteProbe()
	}
	// 1. Ensure historical trajectories on disk are loaded into upstream memory asynchronously
	if port > 0 && !hasSyncedHistoricalTrajectories(port, token) && p.IsActiveUpstream(port, token) {
		prt, tok := port, token
		safeGo("rpc.syncHistoricalTrajectories", func() {
			_ = p.syncHistoricalTrajectories(prt, tok, true)
		})
	}

	bodyBytes, cleanup, err := readBodyToPool(r.Body, 5*1024*1024)
	if err != nil {
		writeJSONError(w, "Failed to read request body", http.StatusBadRequest)
		return
	}
	defer cleanup()

	// P4: enforce the 6s budget (raised from 4s for Antigravity 2.35+ unlimited local history)
	// via a context deadline instead of allocating a new http.Client per request.
	listCtx, listCancel := context.WithTimeout(r.Context(), getAllTrajectoriesListBudget)
	defer listCancel()

	isApiClient := strings.HasPrefix(r.URL.Path, "/api/")
	isWidgetLite := r.Header.Get("X-Widget-Lite") == "1"
	excludeArchived := isApiClient && !isWidgetLite && (r.Header.Get("X-Exclude-Archived") == "1" || r.URL.Query().Get("excludeArchived") == "1" || r.URL.Query().Get("includeArchived") == "0")
	stripIsUnread := isApiClient && !isWidgetLite && ShouldStripSummaryIsUnreadForClient(r)
	reqLangHint := extractRequestLangHint(r)
	reqTitleLang, _, _ := p.resolveLiveSummaryTitleTargetLang(reqLangHint)
	defaultDeltaTitleLang, _, _ := p.resolveLiveSummaryTitleTargetLang("")
	variant := "desktop"
	if isWidgetLite {
		variant = "widget"
	} else if excludeArchived {
		variant = "api-active"
	} else if isApiClient {
		variant = "api"
	}
	cacheVariant := variant
	if reqTitleLang != "" {
		cacheVariant = variant + "|tl:" + reqTitleLang
	}
	if stripIsUnread {
		cacheVariant += "|ios-ucompat"
	}
	ifNoneMatch := r.Header.Get("If-None-Match")

	var (
		rawEntries   map[string]json.RawMessage
		extraRawMap  map[string]json.RawMessage
		parsedIdx    *allTrajectoriesParsed
		cacheKey     enrichedListCacheKey
		canUseCache  bool
		usedFallback bool
	)
	if trimmed := bytes.TrimSpace(bodyBytes); len(trimmed) == 0 || string(trimmed) == "{}" {
		// Unfiltered list: share one upstream call with the Watcher and other clients
		// and read per-ID raw entries directly without marshaling/unmarshaling a combined envelope.
		entries, idx, err := p.fetchAllTrajectoriesEntriesMaxAge(listCtx, port, token, allTrajectoriesTTL)
		if err == nil && entries == nil {
			err = fmt.Errorf("trajectory snapshot entries unavailable")
		}
		if err != nil {
			if r.Context().Err() != nil {
				return
			}
			// Zero-RPC Fallback to Antigravity 2.26 local SQLite store with its own bounded budget
			// (listCtx may already be exhausted if upstream timed out).
			fbCtx, fbCancel := context.WithTimeout(r.Context(), getAllTrajectoriesSQLiteFallbackBudget)
			localSummaries, lerr := FetchLocalConversationSummariesForDB(fbCtx, p.getAntigravityDBPath())
			fbCancel()
			if lerr == nil && len(localSummaries) > 0 {
				rawEntries = make(map[string]json.RawMessage, len(localSummaries))
				for id, item := range localSummaries {
					if b, merr := json.Marshal(item); merr == nil {
						rawEntries[id] = b
					}
				}
				// Preserve cloud sessions (absent from local SQLite) and not-yet-flushed
				// recent sessions from the same upstream's warm in-memory snapshot so a
				// transient 6s upstream timeout does not flash cloud/new chats out of the list.
				if warmOverlay := p.warmSameUpstreamFallbackOverlay(port, token); len(warmOverlay) > 0 {
					for id, raw := range warmOverlay {
						if _, inSQLite := rawEntries[id]; !inSQLite || summaryJSONHasCloudFlag(raw) {
							rawEntries[id] = raw
						}
					}
				}
				w.Header().Set("X-Gateway-Fallback", "sqlite")
				usedFallback = true
			} else {
				if r.Context().Err() != nil {
					return
				}
				if errors.Is(err, context.DeadlineExceeded) || errors.Is(listCtx.Err(), context.DeadlineExceeded) {
					writeJSONError(w, "upstream conversation list timed out", http.StatusGatewayTimeout)
					return
				}
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
		} else {
			if rawSig, okSig := idx.computeListSignature(); okSig {
				_, archProjSig := p.archivedProjectIDsAndSig()
				cacheKey = enrichedListCacheKey{
					variant:             cacheVariant,
					port:                port,
					token:               token,
					rawListSig:          rawSig,
					archivedProjectsSig: archProjSig,
					enrichmentVer:       defaultSummaryEnrichment.Version(),
					invalidationGen:     p.enrichedList.currentGen(),
				}
				canUseCache = true
				if cachedResp, cachedETag, cachedArchivedCount, hit := p.enrichedList.get(cacheKey); hit {
					w.Header().Set("ETag", cachedETag)
					w.Header().Set("Cache-Control", "no-cache")
					if isApiClient && !isWidgetLite {
						w.Header().Set("X-Archived-Count", strconv.Itoa(cachedArchivedCount))
					}
					if etagMatches(ifNoneMatch, cachedETag) {
						w.WriteHeader(http.StatusNotModified)
						return
					}
					w.Header().Set("X-Gateway-Cache", "HIT")
					w.Header().Set("Content-Type", "application/json")
					w.Header().Set("Content-Length", strconv.Itoa(len(cachedResp)))
					w.WriteHeader(http.StatusOK)
					w.Write(cachedResp)
					return
				}
			}
			rawEntries = entries
			parsedIdx = idx
		}
	} else {
		var rawMap map[string]json.RawMessage
		url := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories")
		req, err := http.NewRequestWithContext(listCtx, http.MethodPost, url, bytes.NewReader(bodyBytes))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Connect-Protocol-Version", "1")
		if token != "" {
			req.Header.Set("x-codeium-csrf-token", token)
		}

		resp, err := p.mediumClient.Do(req)
		if err != nil {
			if r.Context().Err() != nil {
				return
			}
			fbCtx, fbCancel := context.WithTimeout(r.Context(), getAllTrajectoriesSQLiteFallbackBudget)
			localSummaries, lerr := FetchLocalConversationSummariesForDB(fbCtx, p.getAntigravityDBPath())
			fbCancel()
			if lerr == nil && len(localSummaries) > 0 {
				rawEntries = make(map[string]json.RawMessage, len(localSummaries))
				for id, item := range localSummaries {
					if b, merr := json.Marshal(item); merr == nil {
						rawEntries[id] = b
					}
				}
				// Preserve cloud sessions (absent from local SQLite) and not-yet-flushed
				// recent sessions from the same upstream's warm in-memory snapshot so a
				// transient 6s upstream timeout does not flash cloud/new chats out of the list.
				if warmOverlay := p.warmSameUpstreamFallbackOverlay(port, token); len(warmOverlay) > 0 {
					for id, raw := range warmOverlay {
						if _, inSQLite := rawEntries[id]; !inSQLite || summaryJSONHasCloudFlag(raw) {
							rawEntries[id] = raw
						}
					}
				}
				w.Header().Set("X-Gateway-Fallback", "sqlite")
				usedFallback = true
			} else {
				if r.Context().Err() != nil {
					return
				}
				if errors.Is(err, context.DeadlineExceeded) || errors.Is(listCtx.Err(), context.DeadlineExceeded) {
					writeJSONError(w, "upstream conversation list timed out", http.StatusGatewayTimeout)
					return
				}
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
		} else {
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				copyHeadersCloned(w.Header(), resp.Header)
				w.WriteHeader(resp.StatusCode)
				io.Copy(w, resp.Body)
				return
			}
			if err := json.NewDecoder(io.LimitReader(resp.Body, maxAllTrajectoriesBody)).Decode(&rawMap); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			if summariesRaw, ok := rawMap["trajectorySummaries"]; ok {
				if err := json.Unmarshal(summariesRaw, &rawEntries); err != nil {
					respBytes, merr := json.Marshal(rawMap)
					if merr != nil {
						http.Error(w, merr.Error(), http.StatusInternalServerError)
						return
					}
					w.Header().Set("Content-Type", "application/json")
					w.Header().Set("Content-Length", strconv.Itoa(len(respBytes)))
					w.WriteHeader(http.StatusOK)
					w.Write(respBytes)
					return
				}
				delete(rawMap, "trajectorySummaries")
				extraRawMap = rawMap
			} else {
				respBytes, merr := json.Marshal(rawMap)
				if merr != nil {
					http.Error(w, merr.Error(), http.StatusInternalServerError)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Content-Length", strconv.Itoa(len(respBytes)))
				w.WriteHeader(http.StatusOK)
				w.Write(respBytes)
				return
			}
		}
	}

	var (
		respBytes     []byte
		etag          string
		archivedCount int
	)
	if canUseCache && !usedFallback && rawEntries != nil {
		// Omit enrichmentVer from flightKey: fast-path probes launched by the in-flight leader
		// bump SummaryEnrichmentStore.Version() mid-flight, and including enrichmentVer here
		// would split concurrent cold callers into redundant parallel enrichment passes.
		// Keep invalidationGen so post-mutation refreshes (archive/delete/rename) never coalesce
		// onto a pre-mutation flight.
		flightKey := fmt.Sprintf("%s|%d|%s|%x|%x|%d|%t",
			cacheKey.variant,
			cacheKey.port,
			cacheKey.token,
			cacheKey.rawListSig,
			cacheKey.archivedProjectsSig,
			cacheKey.invalidationGen,
			isEnglishLangTag(reqLangHint),
		)
		flightRes, flightErr := p.enrichedListFlights.doCtx(listCtx, flightKey, func() (enrichedListFlightResult, error) {
			checkKey := cacheKey
			checkKey.enrichmentVer = defaultSummaryEnrichment.Version()
			if cachedResp, cachedETag, cachedArch, hit := p.enrichedList.get(checkKey); hit {
				return enrichedListFlightResult{
					respBytes:     cachedResp,
					etag:          cachedETag,
					archivedCount: cachedArch,
				}, nil
			}
			leaderCtx, leaderCancel := context.WithTimeout(context.Background(), 6*time.Second)
			defer leaderCancel()
			b, perID, _, archCnt, enrichErr := p.enrichRawTrajectoriesEntries(leaderCtx, rawEntries, extraRawMap, parsedIdx, port, token, isApiClient, isWidgetLite, excludeArchived, true, reqLangHint, false)
			if enrichErr != nil {
				return enrichedListFlightResult{}, enrichErr
			}
			if stripIsUnread {
				b = StripIsUnreadFromTrajectorySummariesJSON(b)
			}
			et := computeWeakETag(b)
			putKey := cacheKey
			// Refresh enrichmentVer in case fast-path inline probe updated SummaryEnrichmentStore.
			putKey.enrichmentVer = defaultSummaryEnrichment.Version()
			p.enrichedList.put(putKey, b, et, archCnt)
			if isApiClient && !isWidgetLite && perID != nil && reqTitleLang == defaultDeltaTitleLang {
				if excludeArchived {
					p.enrichedList.seedActiveDeltaBaseline(p.events.currentRev(), perID, archCnt)
				} else {
					p.enrichedList.seedDeltaBaseline(p.events.currentRev(), perID)
				}
			}
			return enrichedListFlightResult{
				respBytes:     b,
				etag:          et,
				archivedCount: archCnt,
			}, nil
		})
		if flightErr != nil {
			if r.Context().Err() != nil {
				return
			}
			if errors.Is(flightErr, context.DeadlineExceeded) || errors.Is(listCtx.Err(), context.DeadlineExceeded) {
				slog.Warn("[Proxy] GetAllCascadeTrajectories: enrichment timed out", "err", flightErr)
				writeJSONError(w, "conversation list enrichment timed out", http.StatusGatewayTimeout)
				return
			}
			slog.Warn("[Proxy] GetAllCascadeTrajectories: failed to encode response", "err", flightErr)
			http.Error(w, flightErr.Error(), http.StatusInternalServerError)
			return
		}
		respBytes = flightRes.respBytes
		etag = flightRes.etag
		archivedCount = flightRes.archivedCount
	} else {
		enrichCtx := listCtx
		var enrichCancel context.CancelFunc
		if enrichCtx.Err() != nil && r.Context().Err() == nil {
			enrichCtx, enrichCancel = context.WithTimeout(r.Context(), getAllTrajectoriesSQLiteFallbackBudget)
			defer enrichCancel()
		}
		var perID map[string]json.RawMessage
		respBytes, perID, _, archivedCount, err = p.enrichRawTrajectoriesEntries(enrichCtx, rawEntries, extraRawMap, parsedIdx, port, token, isApiClient, isWidgetLite, excludeArchived, true, reqLangHint, false)
		if err != nil {
			if r.Context().Err() != nil {
				return
			}
			if errors.Is(err, context.DeadlineExceeded) || errors.Is(enrichCtx.Err(), context.DeadlineExceeded) {
				slog.Warn("[Proxy] GetAllCascadeTrajectories: enrichment timed out", "err", err)
				writeJSONError(w, "conversation list enrichment timed out", http.StatusGatewayTimeout)
				return
			}
			slog.Warn("[Proxy] GetAllCascadeTrajectories: failed to encode response", "err", err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if stripIsUnread {
			respBytes = StripIsUnreadFromTrajectorySummariesJSON(respBytes)
		}
		etag = computeWeakETag(respBytes)
		_ = perID
	}
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "no-cache")
	if isApiClient && !isWidgetLite {
		w.Header().Set("X-Archived-Count", strconv.Itoa(archivedCount))
	}
	if etagMatches(ifNoneMatch, etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", strconv.Itoa(len(respBytes)))
	w.WriteHeader(http.StatusOK)
	w.Write(respBytes)
}

func hashSummaryEnrichmentEntry(h *fnv64, e SummaryEnrichment, ok bool) {
	if !ok {
		h.u8(0)
		return
	}
	h.u8(1)
	h.num(e.StepCount)
	h.str(e.RawStatus)
	h.str(e.DerivedStatus)
	h.flag(e.HasError)
	h.str(e.ErrorMessage)
	h.flag(e.NeedsInput)
	h.str(e.ActionKind)
	h.flag(e.CanProceed)
	h.flag(e.HasPendingInteract)
	h.num(e.RunningTaskCount)
	h.flag(e.HasRunningTasks)
	h.flag(e.HasRunningSubagents)
	h.str(e.FallbackTitle)
	h.flag(e.StandalonePromoted)
	if e.BranchOrigin != nil {
		h.u8(1)
		h.str(e.BranchOrigin.ParentCascadeID)
		h.str(e.BranchOrigin.ParentTitle)
		h.num(e.BranchOrigin.ForkStepIndex)
		h.flag(e.BranchOrigin.IsSideQuestion)
	} else {
		h.u8(0)
	}
}

func extractSummaryWorkspaceURIsFast(s map[string]interface{}) []string {
	var wsURIs []string
	if meta, _ := s["trajectoryMetadata"].(map[string]interface{}); meta != nil {
		if uris, ok := meta["workspaceUris"].([]interface{}); ok {
			for _, u := range uris {
				if us, ok := u.(string); ok && us != "" {
					wsURIs = append(wsURIs, us)
				}
			}
		}
	}
	if len(wsURIs) == 0 {
		if wss, ok := s["workspaces"].([]interface{}); ok {
			for _, w := range wss {
				if wm, ok := w.(map[string]interface{}); ok {
					if uri, ok := wm["workspaceFolderAbsoluteUri"].(string); ok && uri != "" {
						wsURIs = append(wsURIs, uri)
					}
				}
			}
		}
	}
	return wsURIs
}

func (p *Proxy) enrichRawTrajectoriesMap(
	listCtx context.Context,
	rawMap map[string]json.RawMessage,
	port int,
	token string,
	isApiClient bool,
	isWidgetLite bool,
	excludeArchived bool,
	allowFastPathWait bool,
	langHint string,
) ([]byte, map[string]json.RawMessage, int, error) {
	summariesRaw, ok := rawMap["trajectorySummaries"]
	if !ok {
		respBytes, err := json.Marshal(rawMap)
		return respBytes, nil, 0, err
	}
	var rawEntries map[string]json.RawMessage
	if err := json.Unmarshal(summariesRaw, &rawEntries); err != nil {
		respBytes, merr := json.Marshal(rawMap)
		return respBytes, nil, 0, merr
	}
	var extra map[string]json.RawMessage
	if len(rawMap) > 1 {
		extra = make(map[string]json.RawMessage, len(rawMap)-1)
		for k, v := range rawMap {
			if k != "trajectorySummaries" {
				extra[k] = v
			}
		}
	}
	respBytes, perID, _, archivedCount, err := p.enrichRawTrajectoriesEntries(
		listCtx, rawEntries, extra, nil, port, token, isApiClient, isWidgetLite, excludeArchived, allowFastPathWait, langHint, false,
	)
	return respBytes, perID, archivedCount, err
}

func (p *Proxy) enrichRawTrajectoriesEntries(
	listCtx context.Context,
	rawEntries map[string]json.RawMessage,
	extraRawMap map[string]json.RawMessage,
	idx *allTrajectoriesParsed,
	port int,
	token string,
	isApiClient bool,
	isWidgetLite bool,
	excludeArchived bool,
	allowFastPathWait bool,
	langHint string,
	wantActiveSplit bool,
) ([]byte, map[string]json.RawMessage, map[string]json.RawMessage, int, error) {
	var sigByID map[string]uint64
	if idx != nil {
		sigByID = idx.sigByID
	}
	parsedEntries := decodeRawSummariesCached(rawEntries, sigByID)

	// Resolve hierarchy metadata from SQLite/cache without cloning all 500+ raw maps unnecessarily:
	// first build a lightweight map only for IDs lacking parentConversationId so EnrichSummariesHierarchy
	// can populate hierarchyCache (gated by Phase 1 sqliteDBStamp + singleflight).
	hierarchyByID := make(map[string]hierarchyMeta)
	needHierarchy := make(map[string]map[string]interface{})
	hasCachedVisibilityFlags := false
	hierarchyMu.RLock()
	for id, cs := range parsedEntries {
		if cs.parentID != "" {
			continue
		}
		if h, ok := hierarchyCache[id]; ok {
			if h.parentID != "" || h.depth > 0 || h.hiddenAlways || h.defaultCLIProject || h.hasSubagentOrScript || h.isStandaloneFork || h.interactivelyResumed {
				hierarchyByID[id] = h
				if h.hiddenAlways || h.defaultCLIProject || h.hasSubagentOrScript {
					hasCachedVisibilityFlags = true
				}
			}
			if cs.status == "CASCADE_RUN_STATUS_RUNNING" {
				needHierarchy[id] = shallowCopySummaryMap(cs.data)
			}
		} else {
			needHierarchy[id] = shallowCopySummaryMap(cs.data)
		}
	}
	hierarchyMu.RUnlock()
	dbPath := p.getAntigravityDBPath()
	if len(needHierarchy) > 0 {
		EnrichSummariesHierarchyForDB(listCtx, dbPath, needHierarchy)
		hierarchyMu.RLock()
		for id, m := range needHierarchy {
			h := hierarchyCache[id]
			if !h.isStandaloneFork {
				if h.parentID == "" {
					h.parentID = extractSummaryParentID(m)
				}
				if h.depth == 0 {
					h.depth = summaryStepCount(m["nestingDepth"])
				}
			}
			if h.parentID != "" || h.depth > 0 || h.hiddenAlways || h.defaultCLIProject || h.hasSubagentOrScript || h.isStandaloneFork || h.interactivelyResumed {
				hierarchyByID[id] = h
			}
		}
		hierarchyMu.RUnlock()
	} else if hasCachedVisibilityFlags && isHierarchyVisibilityRefreshDue(dbPath) {
		if refreshed := snapshotLocalVisibilityMetaCtx(listCtx, dbPath); len(refreshed) > 0 {
			for id, cs := range parsedEntries {
				if cs.parentID != "" {
					continue
				}
				if h, ok := refreshed[id]; ok && (h.parentID != "" || h.depth > 0 || h.hiddenAlways || h.defaultCLIProject || h.hasSubagentOrScript || h.isStandaloneFork || h.interactivelyResumed) {
					hierarchyByID[id] = h
				} else {
					delete(hierarchyByID, id)
				}
			}
		}
	}

	// Build zombie-filtered ID set without mutating shared cached raw maps.
	zombieCheck := make(map[string]map[string]interface{}, len(parsedEntries))
	for id, cs := range parsedEntries {
		if p.IsEphemeralWarmupCascade(id) {
			continue
		}
		zombieCheck[id] = cs.data
	}
	if zombies := p.filterDeletedZombieSummaries(zombieCheck); len(zombies) > 0 {
		p.evictExternallyDeletedCascades(zombies, false)
	}

	isCLIUpstream := p.isCLIUpstreamForVisibility()
	annHomeCandidates := p.antigravityHomeCandidates()
	annHomePrefix := candidatesCachePrefix(annHomeCandidates)
	rawStatuses := make(map[string]string, len(zombieCheck))
	rawModTimes := make(map[string]time.Time, len(zombieCheck))
	subagentIDs := make(map[string]bool)
	hiddenIDs := make(map[string]bool)
	subagentParents := make(map[string]string)
	subagentRoots := make(map[string]string)
	sideParentByID := make(map[string]string)
	sideTitleByID := make(map[string]string)
	sideForkStepByID := make(map[string]int)

	for id := range zombieCheck {
		cs := parsedEntries[id]
		if cs == nil {
			continue
		}
		if cs.status != "" {
			rawStatuses[id] = cs.status
		}
		if !cs.modTime.IsZero() {
			rawModTimes[id] = cs.modTime
		}
		hMeta := hierarchyByID[id]
		isNonSubBranch := cs.isSideQuestion || isKnownStandaloneCascade(id) || isStandaloneForkSummaryMap(cs.data) || hMeta.isStandaloneFork
		resumed := cs.isInteractivelyResumed || hMeta.interactivelyResumed
		isSub := !isNonSubBranch && (cs.isSubagent || hMeta.parentID != "" || hMeta.depth > 0 || hMeta.hasSubagentOrScript)
		if isSub {
			subagentIDs[id] = true
			pid := cs.parentID
			if pid == "" {
				pid = hMeta.parentID
			}
			if pid != "" {
				subagentParents[id] = pid
				registerSubagentLink(pid, id)
			}
			if cs.status != "" {
				noteSubagentRunStatus(id, cs.status)
			}
			if cs.rootID != "" {
				subagentRoots[id] = cs.rootID
			}
		}
		isHidden := false
		if !isNonSubBranch {
			if cs.isHiddenAlways || (!resumed && hMeta.hiddenAlways) {
				isHidden = true
			} else if !isCLIUpstream && !resumed && (cs.isDefaultCLISession || hMeta.defaultCLIProject) {
				diskPID := ""
				if cs.annProjectID == "" && !isCloudSummaryMap(cs.data) && !p.IsCloudCascade(id) && !p.IsRemoteControlCascade(id) {
					diskPID = readAnnotationFieldsInDirsWithPrefix(annHomeCandidates, annHomePrefix, id).projectID
				}
				if isDefaultCLISessionWithOverrides(cs.isDefaultCLISession, hMeta.defaultCLIProject, cs.annProjectID, diskPID, cs.metaProjectID) {
					isHidden = true
				}
			}
		}
		if isHidden {
			hiddenIDs[id] = true
		}
		if !IsCascadeDeletedOrEvicted(id) && !isSub && !isHidden {
			if !cs.archived {
				rawPreset := cs.permissionPreset
				if rawPreset == "" {
					rawPreset = readAnnotationPermissionPreset(id)
				}
				ObserveUpstreamCascadePermissionPreset(id, rawPreset)
			}
			for _, sid := range cs.sideChildIDs {
				sideParentByID[sid] = id
			}
			for sid, title := range cs.sideTitles {
				sideTitleByID[sid] = title
			}
		}
	}
	for pid, children := range snapshotSubagentLinks() {
		for _, cid := range children {
			if cs := parsedEntries[cid]; cs != nil && (cs.isSideQuestion || isStandaloneForkSummaryMap(cs.data)) {
				continue
			}
			if isKnownStandaloneCascade(cid) || defaultBtwTracker.isSideQuestion(cid) {
				continue
			}
			if subagentParents[cid] == "" {
				subagentParents[cid] = pid
			}
			if _, exists := zombieCheck[cid]; exists {
				subagentIDs[cid] = true
			}
		}
	}
	for sid, entry := range defaultBtwTracker.snapshotAll() {
		if entry.ParentCascadeID != "" && sideParentByID[sid] == "" {
			sideParentByID[sid] = entry.ParentCascadeID
		}
		if sideTitleByID[sid] == "" {
			if t := strings.TrimSpace(firstNonEmpty(entry.Title, entry.Question)); t != "" {
				sideTitleByID[sid] = t
			}
		}
		if entry.ForkStepIndex != nil && *entry.ForkStepIndex >= 0 {
			sideForkStepByID[sid] = *entry.ForkStepIndex
		}
	}

	resolveVisibleAncestor := func(id string) string {
		cur := id
		visited := map[string]bool{id: true}
		for depth := 0; depth < 16; depth++ {
			next := subagentParents[cur]
			if next == "" || visited[next] {
				break
			}
			visited[next] = true
			if !subagentIDs[next] {
				if _, exists := zombieCheck[next]; exists && !IsCascadeDeletedOrEvicted(next) {
					return next
				}
				break
			}
			cur = next
		}
		if root := subagentRoots[id]; root != "" && !subagentIDs[root] {
			if _, exists := zombieCheck[root]; exists && !IsCascadeDeletedOrEvicted(root) {
				return root
			}
		}
		return ""
	}

	now := time.Now()
	runningSubagentParents := make(map[string]bool)
	waitingSubagentParents := make(map[string]bool)
	subagentLatestModTime := make(map[string]time.Time)
	for id := range subagentIDs {
		if IsCascadeDeletedOrEvicted(id) {
			continue
		}
		cs := parsedEntries[id]
		if cs == nil {
			continue
		}
		ancestor := resolveVisibleAncestor(id)
		if ancestor == "" {
			continue
		}
		if waitingSteps, _ := cs.data["waitingSteps"].([]interface{}); len(waitingSteps) > 0 && isSubagentBusyFresh(cs.status, cs.modTime, now) {
			waitingSubagentParents[ancestor] = true
		}
		if (cs.status == "CASCADE_RUN_STATUS_RUNNING" || cs.status == "CASCADE_RUN_STATUS_BUSY") && isSubagentBusyFresh(cs.status, cs.modTime, now) {
			runningSubagentParents[ancestor] = true
		}
		if !cs.modTime.IsZero() {
			if prev, exists := subagentLatestModTime[ancestor]; !exists || cs.modTime.After(prev) {
				subagentLatestModTime[ancestor] = cs.modTime
			}
		}
	}

	// Snapshot trajCache entries once; entries in hot RAM trajCache (<=50) bypass per-ID cache so
	// fresh in-memory TrajectoryDetails always take precedence.
	defaultTrajCache.trajCacheMu.RLock()
	type snapEntry struct {
		cid       string
		fetchedAt time.Time
		data      *upstreamTrajectoryResp
	}
	inTrajCache := make(map[string]snapEntry, len(defaultTrajCache.trajCache))
	for cid, entry := range defaultTrajCache.trajCache {
		if entry != nil && entry.data != nil {
			inTrajCache[cid] = snapEntry{
				cid:       cid,
				fetchedAt: entry.fetchedAt,
				data:      entry.data,
			}
		}
	}
	defaultTrajCache.trajCacheMu.RUnlock()

	reqTitleLang, _, titleTransActive := p.resolveLiveSummaryTitleTargetLang(langHint)
	perIDVariant := "desktop"
	if isWidgetLite {
		perIDVariant = "widget"
	} else if isApiClient {
		perIDVariant = "api"
	}
	if reqTitleLang != "" {
		perIDVariant += "|tl:" + reqTitleLang
	}
	perIDGlobalGen := p.enrichedList.currentPerIDGen()
	autoTitleEnabled := !isEnglishLangTag(langHint) && p.AIAssistPrefs().TitleTranslateEnabled && p.IsTranslationAvailable()
	var (
		autoTitleBypass    map[string]bool
		titleBaselineIDs   map[string]bool
		titleEnabledAt     time.Time
		hasTitleEnabledAt  bool
		gwTitleTargetLang  string
	)
	if autoTitleEnabled || (titleTransActive && reqTitleLang != "") {
		autoTitleBypass, titleBaselineIDs, titleEnabledAt, hasTitleEnabledAt, gwTitleTargetLang =
			p.collectAutoTitlePerIDBypass(zombieCheck, parsedEntries, now)
	}
	if titleTransActive && reqTitleLang != "" {
		p.liveTextTranslator.ensureLoaded(liveTextCacheFilePath())
	}

	archivedProjectIDs, archProjSig := p.archivedProjectIDsAndSig()
	hideProjectArchived := excludeArchived || isWidgetLite
	archivedProjectCascadeIDs := make(map[string]bool)

	reusedPerID := make(map[string]*perIDEnrichedSummaryEntry, len(zombieCheck))
	dirtySummaries := make(map[string]map[string]interface{})
	dirtyEnrichSigs := make(map[string]uint64)
	dirtyRawHashes := make(map[string]uint64)
	archivedCount := 0
	inspectedFresh := make(map[string]bool, len(zombieCheck))
	reusedMetaByID := make(map[string]*perIDEnrichedSummaryEntry)

	computeEnrichSig := func(id string, cs *cachedRawSummary) (uint64, bool) {
		h := newFNV64()
		h.i64(int64(perIDGlobalGen))
		h.i64(int64(archProjSig))
		h.flag(IsCascadeMuted(id))
		h.num(p.GetSummaryQueuedCount(id))
		h.i64(int64(p.ScheduledSummarySignature(id)))
		h.flag(IsProceedDismissed(id, cs.stepCount))
		h.flag(IsErrorDismissed(id, cs.stepCount))
		h.flag(IsInteractionDismissed(id, cs.stepCount))
		isCloud := isCloudSummaryMap(cs.data) || p.IsCloudCascade(id)
		isRC := !isCloud && (isRemoteControlMirrorSummary(cs.data) || p.IsRemoteControlCascade(id))
		h.flag(isCloud)
		h.flag(isRC)

		annFields := readAnnotationFieldsInDirsWithPrefix(annHomeCandidates, annHomePrefix, id)
		isArch := cs.archived
		if !isArch && annFields.hasArchived && annFields.archived {
			isArch = true
		}
		h.flag(isArch)

		if !isArch {
			if annFields.hasStarred && annFields.starred {
				h.u8(1)
			} else {
				h.u8(0)
			}
			if !isCloud {
				if !isRC && annFields.hasPinned && annFields.pinned {
					h.u8(1)
				} else {
					h.u8(0)
				}
				if annFields.hasLastUserViewTime || annFields.hasMarkedAsUnread {
					if annFields.hasLastUserViewTime {
						h.i64(annFields.lastUserViewTime.UnixNano())
					} else {
						h.i64(0)
					}
					if annFields.hasMarkedAsUnread {
						h.u8(1)
						h.flag(annFields.markedAsUnread)
					} else {
						h.u8(0)
					}
				} else {
					h.i64(0)
					h.u8(0)
				}
				// Always fold disk .pbtxt title and project_id into the per-ID signature
				// so local annotation updates written to annotations/<id>.pbtxt always invalidate perIDCache.
				h.str(annFields.title)
				h.str(annFields.projectID)
			}
			if cs.permissionPreset == "" {
				h.str(annFields.permissionPreset)
			}
			modStr, _ := cs.data["lastModifiedTime"].(string)
			se, seOK := defaultSummaryEnrichment.GetFresh(id, cs.stepCount, modStr, cs.status)
			hashSummaryEnrichmentEntry(&h, se, seOK)
			if forkRec, hasFork := lookupForkLineage(id); hasFork {
				h.u8(1)
				h.str(forkRec.ParentCascadeID)
				h.str(forkRec.ParentTitle)
				h.str(forkRec.PromotedFromCascadeID)
			} else if standaloneOrigin, hasStandalone := defaultSummaryEnrichment.GetKnownStandaloneOrigin(id); hasStandalone {
				h.u8(2)
				h.str(standaloneOrigin.ParentCascadeID)
				h.str(standaloneOrigin.ParentTitle)
			} else if defaultSummaryEnrichment.HasKnownStandaloneOrigin(id) {
				h.u8(3)
			} else {
				h.u8(0)
			}

			if sw := InspectSwarmCoordinatorForListInDirs(annHomeCandidates, annHomePrefix, id, rawStatuses, rawModTimes); sw != nil && sw.HasSwarm {
				h.u8(1)
				h.num(sw.TotalMembers)
				h.num(sw.WorkingCount)
				h.i64(sw.LatestActivityTime.UnixNano())
			} else {
				h.u8(0)
			}

			if !isCloudSummaryMap(cs.data) && !p.IsCloudCascade(id) {
				if wsURIs := extractSummaryWorkspaceURIsFast(cs.data); len(wsURIs) > 0 {
					br, pr, repoRoot, needsWarmup := cachedWorkspacePullRequest(wsURIs, port)
					h.str(br)
					if pr != nil {
						h.u8(1)
						h.num(pr.Number)
						h.str(pr.State)
						h.str(pr.Title)
					} else {
						h.u8(0)
					}
					if needsWarmup && p.insp != nil {
						p.scheduleWorkspacePRWarmup(repoRoot, br, port, token)
					}
				}
			}

			if titleTransActive && reqTitleLang != "" {
				// Fold cached live translation for this summary's effective title into signature.
				var effTitle string
				if ann, ok := cs.data["annotations"].(map[string]interface{}); ok && ann != nil {
					if t, ok := ann["title"].(string); ok {
						effTitle = strings.TrimSpace(t)
					}
				}
				if effTitle == "" && !isCloud {
					effTitle = strings.TrimSpace(annFields.title)
				}
				if sm, ok := cs.data["summary"].(string); ok {
					sm = strings.TrimSpace(sm)
					if effTitle == "" || isAutoTruncatedSummaryTitle(effTitle, sm) {
						effTitle = sm
					}
				}
				if effTitle != "" {
					if tr, hit := p.liveTextTranslator.lookupLoaded(liveTextKindStep, reqTitleLang, effTitle); hit {
						h.u8(1)
						h.str(tr)
					} else {
						h.u8(0)
						// Only force dirty-path scheduling when ApplyLiveSummaryTitleTranslationsForLang
						// would actually schedule a new LLM translation for this conversation.
						if hasTitleEnabledAt &&
							!titleBaselineIDs[id] &&
							isSummaryAfterEnabledAt(cs.data, titleEnabledAt) &&
							(isRemoteControlMirrorSummary(cs.data) || p.IsRemoteControlCascade(id) || !strings.EqualFold(reqTitleLang, gwTitleTargetLang)) &&
							titleNeedsTranslation(effTitle, reqTitleLang) {
							return 0, false
						}
					}
				}
				if len(cs.sideTitles) > 0 {
					sids := make([]string, 0, len(cs.sideTitles))
					for sid := range cs.sideTitles {
						sids = append(sids, sid)
					}
					sort.Strings(sids)
					for _, sid := range sids {
						st := cs.sideTitles[sid]
						h.str(sid)
						if st != "" && titleNeedsTranslation(st, reqTitleLang) {
							if tr, hit := p.liveTextTranslator.lookupLoaded(liveTextKindStep, reqTitleLang, st); hit && tr != "" && tr != st {
								h.u8(1)
								h.str(tr)
								continue
							}
						}
						h.u8(0)
					}
				}
			}
		}

		if !cs.hasTitle {
			if isCloud {
				h.str(annFields.title)
			}
			defaultTrajCache.cascadeTitlesMu.RLock()
			h.str(defaultTrajCache.cascadeTitles[id])
			defaultTrajCache.cascadeTitlesMu.RUnlock()
		}
		return uint64(h), true
	}

	// Partition entries into O(1) per-ID cache hits vs O(|delta|) dirty entries to enrich.
	for id := range zombieCheck {
		if IsCascadeDeletedOrEvicted(id) || subagentIDs[id] || hiddenIDs[id] {
			continue
		}
		cs := parsedEntries[id]
		if cs == nil {
			continue
		}
		_, hotInTraj := inTrajCache[id]
		canTryPerID := !cs.isSideQuestion &&
			!hotInTraj &&
			!runningSubagentParents[id] &&
			!waitingSubagentParents[id] &&
			subagentLatestModTime[id].IsZero() &&
			(!autoTitleEnabled || !autoTitleBypass[id])

		if canTryPerID {
			if enrichSig, okSig := computeEnrichSig(id, cs); okSig {
				if hit, okHit := p.enrichedList.getPerID(id, perIDVariant, port, cs.rawHash, enrichSig, now); okHit {
					if hit.filteredOut {
						continue
					}
					if hit.isProjectArchived {
						archivedProjectCascadeIDs[id] = true
					}
					if hit.isArchived {
						if excludeArchived {
							archivedCount++
							continue
						}
						if len(hit.marshaled) > 0 {
							archivedCount++
							reusedPerID[id] = hit
							reusedMetaByID[id] = hit
							if hit.inspectedFresh {
								inspectedFresh[id] = true
							}
							continue
						}
					} else if hit.isProjectArchived {
						if hideProjectArchived {
							continue
						}
						if len(hit.marshaled) > 0 {
							reusedPerID[id] = hit
							reusedMetaByID[id] = hit
							if hit.inspectedFresh {
								inspectedFresh[id] = true
							}
							continue
						}
					} else if len(hit.marshaled) > 0 {
						reusedPerID[id] = hit
						reusedMetaByID[id] = hit
						if hit.inspectedFresh {
							inspectedFresh[id] = true
						}
						continue
					}
				}
				dirtyEnrichSigs[id] = enrichSig
				dirtyRawHashes[id] = cs.rawHash
			}
		}

		p.enrichedList.perIDMisses.Add(1)
		var decoded map[string]interface{}
		if raw := rawEntries[id]; len(raw) > 0 {
			if err := json.Unmarshal(raw, &decoded); err != nil || decoded == nil {
				continue
			}
		} else {
			continue
		}
		if hMeta, hasH := hierarchyByID[id]; hasH {
			isNonSubBranch := cs.isSideQuestion || isKnownStandaloneCascade(id) || isStandaloneForkSummaryMap(decoded) || hMeta.isStandaloneFork
			if !isNonSubBranch {
				if hMeta.parentID != "" {
					decoded["parentConversationId"] = hMeta.parentID
				}
				if hMeta.depth > 0 {
					decoded["nestingDepth"] = hMeta.depth
				}
			}
		}
		dirtySummaries[id] = decoded
	}

	// For side-question branches whose parent hit perIDCache, pull parent's summary map from
	// parsedEntries/dirtySummaries cleanly when inheriting parent title/workspace/projectId.
	var summaries = dirtySummaries
	var (
		sidecarProjectIDsLoaded bool
		sidecarProjectIDs       map[string]bool
		resolveWorkspaceLoaded  bool
		resolveWorkspaceFn      func(projectID string, workspaceURIs []string, sourceMetadata map[string]interface{}) resolvedWorkspaceInfo
	)
	isSidecarProjectID := func(pid string) bool {
		if pid == "" {
			return false
		}
		if !sidecarProjectIDsLoaded {
			sidecarProjectIDsLoaded = true
			sidecarProjectIDs = fetchSidecarProjectIDs()
		}
		return sidecarProjectIDs[pid]
	}
	resolveWorkspace := func(projectID string, workspaceURIs []string, sourceMetadata map[string]interface{}) resolvedWorkspaceInfo {
		if !resolveWorkspaceLoaded {
			resolveWorkspaceLoaded = true
			resolveWorkspaceFn = p.BuildWorkspaceResolver()
		}
		return resolveWorkspaceFn(projectID, workspaceURIs, sourceMetadata)
	}
	var (
		fallbackProjectsLoaded bool
		fallbackProjects       []ProjectItem
		fallbackCfgProjects    []ProjectItem
	)
	lazyMatchProjectID := func(wsURIs []string) string {
		if !fallbackProjectsLoaded {
			fallbackProjectsLoaded = true
			fallbackCfgProjects = geminiConfigProjectItemsFromSnapshot(loadGeminiConfigSnapshot())
			projCtx, projCancel := context.WithTimeout(listCtx, 2*time.Second)
			prjs, err := p.getProjectsCtx(projCtx)
			projCancel()
			if err == nil && len(prjs) > 0 {
				fallbackProjects = prjs
			} else {
				fallbackProjects = fallbackCfgProjects
			}
		}
		return matchProjectIDFromProjects(wsURIs, fallbackProjects, fallbackCfgProjects)
	}

	for id, s := range summaries {
		if s == nil {
			continue
		}
		if !isSummaryArchived(s) {
			ann, ok := s["annotations"].(map[string]interface{})
			if ok && ann != nil {
				rawPreset, _ := ann["permissionPreset"].(string)
				if strings.TrimSpace(rawPreset) == "" {
					if diskPreset := readAnnotationFieldsInDirs(annHomeCandidates, id).permissionPreset; diskPreset != "" {
						ann["permissionPreset"] = diskPreset
					}
				}
			}
		}
	}

	type savedSideOrigTitle struct {
		annTitle string
		summary  string
	}
	origSideTitles := make(map[string]savedSideOrigTitle)
	restoreDemotedSideTitle := func(cid string, s map[string]interface{}) {
		orig, ok := origSideTitles[cid]
		if !ok || s == nil || s["isSideQuestion"] == true {
			return
		}
		delete(origSideTitles, cid)
		restoredAnn := SanitizeTitle(orig.annTitle)
		if restoredAnn == "" {
			if diskTitle := strings.TrimSpace(readAnnotationFieldsInDirs(annHomeCandidates, cid).title); diskTitle != "" && diskTitle != "未命名会话" {
				restoredAnn = SanitizeTitle(diskTitle)
			}
		}
		restoredSum := SanitizeTitle(orig.summary)
		ann, _ := s["annotations"].(map[string]interface{})
		if ann == nil {
			ann = make(map[string]interface{})
		}
		if restoredAnn != "" {
			ann["title"] = restoredAnn
			s["annotations"] = ann
			if restoredSum != "" {
				s["summary"] = restoredSum
			} else {
				s["summary"] = restoredAnn
			}
			setCachedCascadeTitle(cid, restoredAnn)
		} else if restoredSum != "" {
			ann["title"] = restoredSum
			s["annotations"] = ann
			s["summary"] = restoredSum
			setCachedCascadeTitle(cid, restoredSum)
		} else {
			delete(ann, "title")
			s["annotations"] = ann
			delete(s, "summary")
		}
	}

	var keptSideQuestionIDs []string
	var desktopSideForTranslate map[string]map[string]interface{}
	var forkedStandaloneIDs []string
	untitledIDs := make(map[string]bool)
	rawTitlesForTranslate := make(map[string]rawSummaryTitles, len(summaries))
	dirtyFilteredOut := make(map[string]bool)
	dirtyArchived := make(map[string]bool)
	dirtyProjectArchived := make(map[string]bool)

	// Enrich ONLY the dirty/missed entries (O(|delta|) instead of O(N))!
	for id, s := range summaries {
		if IsCascadeDeletedOrEvicted(id) {
			delete(summaries, id)
			continue
		}
		if isSubagentTrajectoryMap(s, id) || subagentIDs[id] || hiddenIDs[id] || isHiddenConversationMap(s, id) {
			delete(summaries, id)
			continue
		}

		isSideQ := isSideQuestionTrajectoryMap(s, id)
		rawSideParentID := ""
		if isSideQ {
			rawSideParentID = sideParentByID[id]
			if rawSideParentID == "" {
				if p, _ := s["branchParentId"].(string); p != "" {
					rawSideParentID = p
				} else if p, _ := s["parentConversationId"].(string); p != "" {
					rawSideParentID = p
				} else if meta, _ := s["trajectoryMetadata"].(map[string]interface{}); meta != nil {
					if p, _ := meta["parentConversationId"].(string); p != "" {
						rawSideParentID = p
					}
				}
			}
		}
		isNonSubBranch := isSideQ || isKnownStandaloneCascade(id) || isStandaloneForkSummaryMap(s) || hierarchyByID[id].isStandaloneFork
		if isApiClient {
			sanitizeVisibleSummaryForClients(s, isNonSubBranch)
		}
		if isSideQ {
			if !isApiClient || isWidgetLite {
				if !isWidgetLite && autoTitleEnabled {
					if desktopSideForTranslate == nil {
						desktopSideForTranslate = make(map[string]map[string]interface{})
					}
					sCopy := shallowCopySummaryMap(s)
					sCopy["isSideQuestion"] = true
					if rawSideParentID != "" {
						sCopy["branchParentId"] = rawSideParentID
					}
					desktopSideForTranslate[id] = sCopy
				}
				delete(summaries, id)
				continue
			}
			s["isSideQuestion"] = true
			if rawSideParentID != "" {
				s["branchParentId"] = rawSideParentID
			}
			if fi, ok := sideForkStepByID[id]; ok {
				s["forkStepIndex"] = fi
			}
			if sqTitle := sideTitleByID[id]; sqTitle != "" {
				cleanSQ := SanitizeTitle(sqTitle)
				if cleanSQ != "" {
					var prevAnnTitle, prevSummary string
					if ann, ok := s["annotations"].(map[string]interface{}); ok && ann != nil {
						if t, ok := ann["title"].(string); ok {
							prevAnnTitle = strings.TrimSpace(t)
						}
					}
					if sm, ok := s["summary"].(string); ok {
						prevSummary = strings.TrimSpace(sm)
					}
					origSideTitles[id] = savedSideOrigTitle{
						annTitle: prevAnnTitle,
						summary:  prevSummary,
					}
					ann, _ := s["annotations"].(map[string]interface{})
					if ann == nil {
						ann = make(map[string]interface{})
					}
					ann["title"] = cleanSQ
					s["annotations"] = ann
					s["summary"] = cleanSQ
					setCachedCascadeTitle(id, cleanSQ)
				}
			}
			keptSideQuestionIDs = append(keptSideQuestionIDs, id)
		} else if forkParentID, _ := s["forkParentConversationId"].(string); strings.TrimSpace(forkParentID) != "" && strings.TrimSpace(forkParentID) != id {
			delete(s, "isSideQuestion")
			fp := strings.TrimSpace(forkParentID)
			if cur, _ := s["branchParentId"].(string); cur == "" {
				s["branchParentId"] = fp
			}
			s["forkStepIndex"] = -1
			forkedStandaloneIDs = append(forkedStandaloneIDs, id)
		} else if forkRec, hasFork := lookupForkLineage(id); hasFork {
			delete(s, "isSideQuestion")
			if forkRec.ParentCascadeID != "" && forkRec.ParentCascadeID != id {
				if cur, _ := s["branchParentId"].(string); cur == "" {
					s["branchParentId"] = forkRec.ParentCascadeID
				}
				if cur, _ := s["branchParentTitle"].(string); cur == "" && forkRec.ParentTitle != "" {
					s["branchParentTitle"] = forkRec.ParentTitle
				}
				s["forkStepIndex"] = -1
				forkedStandaloneIDs = append(forkedStandaloneIDs, id)
			}
		} else if standaloneOrigin, hasStandalone := defaultSummaryEnrichment.GetKnownStandaloneOrigin(id); hasStandalone {
			delete(s, "isSideQuestion")
			if standaloneOrigin.ParentCascadeID != "" && standaloneOrigin.ParentCascadeID != id {
				if cur, _ := s["branchParentId"].(string); cur == "" {
					s["branchParentId"] = standaloneOrigin.ParentCascadeID
				}
				if cur, _ := s["branchParentTitle"].(string); cur == "" && standaloneOrigin.ParentTitle != "" {
					s["branchParentTitle"] = standaloneOrigin.ParentTitle
				}
				s["forkStepIndex"] = -1
				forkedStandaloneIDs = append(forkedStandaloneIDs, id)
			}
		}

		annFields := readAnnotationFieldsInDirsWithPrefix(annHomeCandidates, annHomePrefix, id)

		// Backfill archived state from top-level archived flag or disk .pbtxt when upstream omits annotations.archived.
		if ann, ok := s["annotations"].(map[string]interface{}); !ok || ann == nil || ann["archived"] == nil {
			if topArchived, ok := s["archived"].(bool); ok && topArchived {
				if ann == nil {
					ann = make(map[string]interface{})
				}
				ann["archived"] = true
				s["annotations"] = ann
			} else if annFields.hasArchived && annFields.archived {
				if ann == nil {
					ann = make(map[string]interface{})
				}
				ann["archived"] = true
				s["annotations"] = ann
			}
		}

		if isSummaryArchived(s) {
			dirtyArchived[id] = true
			if !isSideQ {
				archivedCount++
			}
			if excludeArchived {
				// Record archived-project membership before early exit so side-question children
				// of an individually archived parent inside an archived project do not leak.
				if len(archivedProjectIDs) > 0 {
					effAnnPID := ""
					if annMap, ok := s["annotations"].(map[string]interface{}); ok && annMap != nil {
						if rawAnnPID, ok := annMap["projectId"].(string); ok {
							effAnnPID = strings.TrimSpace(rawAnnPID)
						}
					}
					if effAnnPID == "" && !isCloudSummaryMap(s) && !p.IsCloudCascade(id) && !p.IsRemoteControlCascade(id) && !isRemoteControlMirrorSummary(s) {
						effAnnPID = annFields.projectID
					}
					if effAnnPID != "outside-of-project" {
						effPID := effAnnPID
						var srcMeta map[string]interface{}
						if m, _ := s["trajectoryMetadata"].(map[string]interface{}); m != nil {
							srcMeta, _ = m["sourceMetadata"].(map[string]interface{})
							if effPID == "" {
								if mp, _ := m["projectId"].(string); strings.TrimSpace(mp) != "outside-of-project" {
									effPID = strings.TrimSpace(mp)
								}
							}
						}
						if effPID == "" || isSidecarProjectID(effPID) {
							if wsURIs := extractSummaryWorkspaceURIsFast(s); len(wsURIs) > 0 {
								wsRes := resolveWorkspace(effPID, wsURIs, srcMeta)
								if !wsRes.IsScheduledTask {
									if wsRes.ProjectID != "" {
										effPID = wsRes.ProjectID
									} else if effPID == "" {
										effPID = lazyMatchProjectID(wsURIs)
									}
								}
							}
						}
						if effPID != "" && effPID != "outside-of-project" && archivedProjectIDs[effPID] {
							archivedProjectCascadeIDs[id] = true
							dirtyProjectArchived[id] = true
						}
					}
				}
				delete(summaries, id)
				continue
			}
		}

		// Backfill starred, pinned, and read state from disk .pbtxt when upstream omits them (skip archived sessions).
		if !isSummaryArchived(s) {
			if ann, ok := s["annotations"].(map[string]interface{}); !ok || ann == nil || ann["starred"] == nil {
				if annFields.hasStarred && annFields.starred {
					if ann == nil {
						ann = make(map[string]interface{})
					}
					ann["starred"] = true
					s["annotations"] = ann
				}
			}
			isLocalOwned := !isCloudSummaryMap(s) && !p.IsCloudCascade(id) && !p.IsRemoteControlCascade(id) && !isRemoteControlMirrorSummary(s)
			if !isSideQ && isLocalOwned {
				if ann, ok := s["annotations"].(map[string]interface{}); !ok || ann == nil || ann["pinned"] == nil {
					if annFields.hasPinned && annFields.pinned {
						if ann == nil {
							ann = make(map[string]interface{})
						}
						ann["pinned"] = true
						s["annotations"] = ann
					}
				}
			}
			if isLocalOwned {
				overlayDiskReadStateInDirs(annHomeCandidates, id, s)
			}
		}

		// Overlay gateway-persisted per-session push mute state.
		if IsCascadeMuted(id) {
			ann, _ := s["annotations"].(map[string]interface{})
			if ann == nil {
				ann = make(map[string]interface{})
			}
			ann["muted"] = true
			s["annotations"] = ann
		}

		// Capture raw upstream title fields before SanitizeTitle truncates them to 36 runes for mobile UI.
		var rawTitle rawSummaryTitles
		if ann, ok := s["annotations"].(map[string]interface{}); ok && ann != nil {
			if t, ok := ann["title"].(string); ok {
				if trimmed := strings.TrimSpace(t); trimmed != "" && trimmed != "未命名会话" {
					rawTitle.annTitle = trimmed
				}
			}
		}
		if sm, ok := s["summary"].(string); ok {
			if trimmed := strings.TrimSpace(sm); trimmed != "" && trimmed != "未命名会话" {
				rawTitle.summaryTitle = trimmed
			}
		}

		hasTitle := false
		if ann, ok := s["annotations"].(map[string]interface{}); ok {
			if t, ok := ann["title"].(string); ok && strings.TrimSpace(t) != "" && t != "未命名会话" {
				cleanTitle := SanitizeTitle(t)
				if cleanTitle != "" {
					ann["title"] = cleanTitle
					if sm, _ := s["summary"].(string); strings.TrimSpace(sm) == "" {
						s["summary"] = cleanTitle
					}
					setCachedCascadeTitle(id, cleanTitle)
					hasTitle = true
				}
			}
		}
		if !hasTitle {
			if t := strings.TrimSpace(annFields.title); t != "" && t != "未命名会话" {
				if rawTitle.annTitle == "" {
					rawTitle.annTitle = strings.TrimSpace(t)
				}
				cleanTitle := SanitizeTitle(t)
				if cleanTitle != "" {
					ann, _ := s["annotations"].(map[string]interface{})
					if ann == nil {
						ann = make(map[string]interface{})
					}
					ann["title"] = cleanTitle
					s["annotations"] = ann
					s["summary"] = cleanTitle
					setCachedCascadeTitle(id, cleanTitle)
					hasTitle = true
				}
			}
		}
		rawTitlesForTranslate[id] = rawTitle
		if !hasTitle {
			if sm, ok := s["summary"].(string); ok && strings.TrimSpace(sm) != "" && sm != "未命名会话" {
				cleanTitle := SanitizeTitle(sm)
				if cleanTitle != "" {
					ann, _ := s["annotations"].(map[string]interface{})
					if ann == nil {
						ann = make(map[string]interface{})
					}
					ann["title"] = cleanTitle
					s["annotations"] = ann
					s["summary"] = cleanTitle
					setCachedCascadeTitle(id, cleanTitle)
					hasTitle = true
				}
			}
		}
		if !hasTitle {
			defaultTrajCache.cascadeTitlesMu.RLock()
			cachedT := defaultTrajCache.cascadeTitles[id]
			defaultTrajCache.cascadeTitlesMu.RUnlock()
			if cachedT != "" && cachedT != "未命名会话" {
				cleanTitle := SanitizeTitle(cachedT)
				if cleanTitle != "" {
					ann, _ := s["annotations"].(map[string]interface{})
					if ann == nil {
						ann = make(map[string]interface{})
					}
					ann["title"] = cleanTitle
					s["annotations"] = ann
					s["summary"] = cleanTitle
					hasTitle = true
				}
			}
		}

		isCloud := isCloudSummaryMap(s) || p.IsCloudCascade(id)
		if isCloud {
			s["cloud"] = true
		}
		isRC, rcInstID, rcHost := p.RemoteControlMetadataForCascade(id, s)
		if isRC && !isCloud {
			s["remoteControl"] = true
			if rcInstID != "" {
				s["remoteControlInstanceId"] = rcInstID
			}
			if rcHost != "" {
				s["remoteControlHost"] = rcHost
			}
		}

		meta, _ := s["trajectoryMetadata"].(map[string]interface{})
		curPID, _ := meta["projectId"].(string)
		annPID := ""
		if annMap, ok := s["annotations"].(map[string]interface{}); ok {
			if rawAnnPID, ok := annMap["projectId"].(string); ok {
				annPID = strings.TrimSpace(rawAnnPID)
			}
		}
		if annPID == "" && !isCloud && !isRC && annFields.projectID != "" {
			annPID = annFields.projectID
			annMap, _ := s["annotations"].(map[string]interface{})
			if annMap == nil {
				annMap = make(map[string]interface{})
			}
			annMap["projectId"] = annPID
			s["annotations"] = annMap
		}
		if annPID != "" {
			curPID = annPID
			if meta == nil {
				meta = make(map[string]interface{})
			}
			meta["projectId"] = annPID
			s["trajectoryMetadata"] = meta
		}
		var sourceMeta map[string]interface{}
		if meta != nil {
			sourceMeta, _ = meta["sourceMetadata"].(map[string]interface{})
		}
		wsURIs := extractSummaryWorkspaceURIsFast(s)

		// When a conversation was explicitly moved via annotations.projectId (Antigravity 2.40.0),
		// honor the target project or outside-of-project instead of letting stale workspaceUris pull it back.
		effectiveWSURIs := wsURIs
		if annPID == "outside-of-project" {
			effectiveWSURIs = nil
		}
		wsRes := resolveWorkspace(curPID, effectiveWSURIs, sourceMeta)
		setCachedCascadeScheduled(id, wsRes.IsScheduledTask)
		if annPID == "outside-of-project" {
			s["workspaceName"] = "Chat"
		} else if wsRes.IsScheduledTask {
			s["isScheduledTask"] = true
			if (curPID == "" || curPID == "outside-of-project") && wsRes.ProjectID != "" {
				if meta == nil {
					meta = make(map[string]interface{})
				}
				meta["projectId"] = wsRes.ProjectID
				s["trajectoryMetadata"] = meta
			}
			if wsRes.WorkspaceName != "" {
				s["workspaceName"] = wsRes.WorkspaceName
			}
		} else if isCloud && (curPID == "" || curPID == "outside-of-project") && areAllCloudSandboxHomeURIs(wsURIs) {
			s["workspaceName"] = "Chat"
		} else {
			resolvedPID, resolvedWSName := wsRes.ProjectID, wsRes.WorkspaceName
			if annPID == "" && (curPID == "" || curPID == "outside-of-project" || isSidecarProjectID(curPID)) && len(wsURIs) > 0 {
				if resolvedPID == "" {
					resolvedPID = lazyMatchProjectID(wsURIs)
					if resolvedPID != "" && resolvedWSName == "" {
						resolvedWSName = resolveWorkspace(resolvedPID, wsURIs, nil).WorkspaceName
					}
				}
				if resolvedPID != "" {
					if meta == nil {
						meta = make(map[string]interface{})
					}
					meta["projectId"] = resolvedPID
					s["trajectoryMetadata"] = meta
				}
			}
			if resolvedWSName != "" {
				s["workspaceName"] = resolvedWSName
			}
		}

		// Exclude conversations belonging to an archived project from active/widget views
		// without mutating per-conversation annotations.archived or inflating archivedCount.
		if len(archivedProjectIDs) > 0 && annPID != "outside-of-project" {
			effPID := ""
			if meta != nil {
				effPID, _ = meta["projectId"].(string)
				effPID = strings.TrimSpace(effPID)
			}
			if effPID != "" && effPID != "outside-of-project" && archivedProjectIDs[effPID] {
				s["projectArchived"] = true
				archivedProjectCascadeIDs[id] = true
				if hideProjectArchived {
					dirtyProjectArchived[id] = true
					delete(summaries, id)
					continue
				}
			}
		}

		repoName, envKind, envName := resolveSessionGroupingMetadata(s, wsURIs, isCloud, wsRes.IsScheduledTask)
		if repoName != "" {
			s["repoName"] = repoName
		}
		if envKind != "" {
			s["environmentKind"] = envKind
		}
		if envName != "" {
			s["environmentName"] = envName
		}
		if len(wsURIs) > 0 && !isSummaryArchived(s) && !summaryBool(s, "projectArchived") && !isCloud && !isRC {
			br, pr, repoRoot, needsWarmup := cachedWorkspacePullRequest(wsURIs, port)
			if br != "" {
				s["currentBranch"] = br
			}
			if pr != nil {
				s["pullRequest"] = pr
			}
			if needsWarmup && p.insp != nil {
				p.scheduleWorkspacePRWarmup(repoRoot, br, port, token)
			}
		}

		status, _ := s["status"].(string)
		stepCount := summaryStepCount(s["stepCount"])
		hasScheduled := p.HasScheduledPrompts(id)

		if !isCloud && !isSummaryArchived(s) && !hasScheduled && stepCount == 0 && status != "CASCADE_RUN_STATUS_RUNNING" && !hasTitle {
			isRecent := false
			if modStr, ok := s["lastModifiedTime"].(string); ok {
				if t, err := parseTime(modStr); err == nil && time.Since(t) < 15*time.Minute {
					isRecent = true
				}
			}
			if !isRecent {
				dirtyFilteredOut[id] = true
				delete(summaries, id)
			}
		} else if !hasTitle && (stepCount > 0 || isCloud) {
			if !isSummaryArchived(s) {
				untitledIDs[id] = true
			}
		}
	}

	// Inherit resolved parent title, projectId, and workspaceName onto kept side-question branches.
	for _, sid := range keptSideQuestionIDs {
		s := summaries[sid]
		if s == nil {
			continue
		}
		pid, _ := s["branchParentId"].(string)
		if pid == "" {
			continue
		}
		parent := summaries[pid]
		if parent == nil {
			if rp, ok := reusedPerID[pid]; ok && rp != nil && len(rp.marshaled) > 0 {
				var dec map[string]interface{}
				if json.Unmarshal(rp.marshaled, &dec) == nil {
					parent = dec
				}
			}
		}
		if parent == nil {
			continue
		}
		if ann, ok := parent["annotations"].(map[string]interface{}); ok {
			if pt, ok := ann["title"].(string); ok && strings.TrimSpace(pt) != "" {
				s["branchParentTitle"] = pt
			}
		}
		if _, hasPT := s["branchParentTitle"]; !hasPT {
			if pt, ok := parent["summary"].(string); ok && strings.TrimSpace(pt) != "" {
				s["branchParentTitle"] = pt
			}
		}
		if pws, ok := parent["workspaceName"].(string); ok && pws != "" {
			if cur, _ := s["workspaceName"].(string); cur == "" {
				s["workspaceName"] = pws
			}
		}
		if prc, ok := parent["remoteControl"].(bool); ok && prc {
			if _, has := s["remoteControl"]; !has {
				s["remoteControl"] = true
			}
		}
		if prcHost, ok := parent["remoteControlHost"].(string); ok && strings.TrimSpace(prcHost) != "" {
			if cur, _ := s["remoteControlHost"].(string); strings.TrimSpace(cur) == "" {
				s["remoteControlHost"] = strings.TrimSpace(prcHost)
			}
		}
		if prcInst, ok := parent["remoteControlInstanceId"].(string); ok && strings.TrimSpace(prcInst) != "" {
			if cur, _ := s["remoteControlInstanceId"].(string); strings.TrimSpace(cur) == "" {
				s["remoteControlInstanceId"] = strings.TrimSpace(prcInst)
			}
		}
		if pSched, ok := parent["isScheduledTask"].(bool); ok && pSched {
			if _, exists := s["isScheduledTask"]; !exists {
				s["isScheduledTask"] = true
			}
			setCachedCascadeScheduled(sid, true)
		}
		if pMeta, ok := parent["trajectoryMetadata"].(map[string]interface{}); ok && pMeta != nil {
			if ppid, ok := pMeta["projectId"].(string); ok && ppid != "" {
				sMeta, _ := s["trajectoryMetadata"].(map[string]interface{})
				if sMeta == nil {
					sMeta = make(map[string]interface{})
				}
				if curPID, _ := sMeta["projectId"].(string); curPID == "" || curPID == "outside-of-project" {
					sMeta["projectId"] = ppid
					s["trajectoryMetadata"] = sMeta
				}
			}
		}
	}

	// Hide side-question branches whose parent or inherited projectId belongs to an archived project.
	if len(archivedProjectIDs) > 0 && len(keptSideQuestionIDs) > 0 {
		for _, sid := range keptSideQuestionIDs {
			s := summaries[sid]
			if s == nil {
				continue
			}
			pid, _ := s["branchParentId"].(string)
			if pid == "" {
				if p, _ := s["parentConversationId"].(string); p != "" {
					pid = p
				} else if sMeta, _ := s["trajectoryMetadata"].(map[string]interface{}); sMeta != nil {
					if p, _ := sMeta["parentConversationId"].(string); p != "" {
						pid = p
					}
				}
			}
			inArchivedProj := (pid != "" && archivedProjectCascadeIDs[pid]) || summaryBool(s, "projectArchived")
			if !inArchivedProj {
				if sMeta, ok := s["trajectoryMetadata"].(map[string]interface{}); ok && sMeta != nil {
					if spid, _ := sMeta["projectId"].(string); spid != "" && spid != "outside-of-project" && archivedProjectIDs[strings.TrimSpace(spid)] {
						inArchivedProj = true
					}
				}
			}
			if inArchivedProj {
				s["projectArchived"] = true
				archivedProjectCascadeIDs[sid] = true
				if hideProjectArchived {
					dirtyProjectArchived[sid] = true
					delete(summaries, sid)
				}
			}
		}
	}

	// Resolve parent display title onto standalone forked / promoted-from-side-question summaries
	// using Antigravity 2.39+ native forkParentConversationId.
	for _, fid := range forkedStandaloneIDs {
		s := summaries[fid]
		if s == nil {
			continue
		}
		if cur, _ := s["branchParentTitle"].(string); strings.TrimSpace(cur) != "" {
			continue
		}
		pid, _ := s["branchParentId"].(string)
		if pid == "" {
			continue
		}
		parent := summaries[pid]
		if parent == nil {
			if rp, ok := reusedPerID[pid]; ok && rp != nil && len(rp.marshaled) > 0 {
				var dec map[string]interface{}
				if json.Unmarshal(rp.marshaled, &dec) == nil {
					parent = dec
				}
			}
		}
		if parent != nil {
			if ann, ok := parent["annotations"].(map[string]interface{}); ok {
				if pt, ok := ann["title"].(string); ok && strings.TrimSpace(pt) != "" {
					s["branchParentTitle"] = pt
					continue
				}
			}
			if pt, ok := parent["summary"].(string); ok && strings.TrimSpace(pt) != "" {
				s["branchParentTitle"] = pt
				continue
			}
		}
		if pt := getCachedCascadeTitleAny(pid); pt != "" {
			s["branchParentTitle"] = pt
		}
	}

	// Propagate running and waiting status from subagents up to parent conversations
	for parentID := range runningSubagentParents {
		if parent, ok := summaries[parentID]; ok {
			parent["status"] = "CASCADE_RUN_STATUS_RUNNING"
			parent["hasRunningSubagents"] = true
		}
	}
	for parentID := range waitingSubagentParents {
		if parent, ok := summaries[parentID]; ok {
			parent["hasWaitingSubagents"] = true
			if !IsInteractionDismissed(parentID, summaryStepCount(parent["stepCount"])) {
				parent["needsInput"] = true
				if ak, _ := parent["actionKind"].(string); ak == "" {
					parent["actionKind"] = ActionKindApproval
				}
			}
		}
	}

	// Non-blocking auto-translation check for newly generated recent conversation titles.
	if !isEnglishLangTag(langHint) && len(summaries) > 0 {
		p.maybeAutoTranslateSummariesWithSideHints(summaries, rawTitlesForTranslate, sideParentByID, sideTitleByID)
	}
	if !isEnglishLangTag(langHint) && len(desktopSideForTranslate) > 0 {
		p.maybeAutoTranslateSummariesWithSideHints(desktopSideForTranslate, nil, sideParentByID, sideTitleByID)
	}
	if len(summaries) > 0 {
		p.ApplyLiveSummaryTitleTranslationsForLang(summaries, langHint)
	}

	// 1. Fast enrichment projection on dirty entries.
	for cid, s := range summaries {
		if s == nil || isSummaryArchived(s) || summaryBool(s, "projectArchived") {
			continue
		}
		stepCount := summaryStepCount(s["stepCount"])
		if rawStatuses[cid] != "CASCADE_RUN_STATUS_RUNNING" && isSummaryExecutorError(s) {
			if IsErrorDismissed(cid, stepCount) {
				s["hasError"] = false
				s["errorDismissed"] = true
				s["attentionDismissed"] = true
				if s["status"] == "CASCADE_RUN_STATUS_ERROR" {
					s["status"] = "CASCADE_RUN_STATUS_IDLE"
				}
			} else {
				s["hasError"] = true
				s["status"] = "CASCADE_RUN_STATUS_ERROR"
			}
		}
		modStr, _ := s["lastModifiedTime"].(string)
		if entry, ok := defaultSummaryEnrichment.GetFresh(cid, stepCount, modStr, rawStatuses[cid]); ok {
			ApplySummaryEnrichmentToMap(s, entry, untitledIDs)
			restoreDemotedSideTitle(cid, s)
			inspectedFresh[cid] = true
		}
	}

	for _, sn := range inTrajCache {
		if s := summaries[sn.cid]; s != nil {
			if !isTrajectorySnapshotFreshForSummary(s, rawStatuses[sn.cid], sn.fetchedAt, sn.data) {
				defaultTrajCache.trajCacheMu.Lock()
				if cur, ok := defaultTrajCache.trajCache[sn.cid]; ok && cur.data == sn.data {
					delete(defaultTrajCache.trajCache, sn.cid)
				}
				defaultTrajCache.trajCacheMu.Unlock()
				continue
			}
			inspectedFresh[sn.cid] = true
			details := p.parseTrajectoryDetailsCachedOpts(sn.data, false)
			modStr, _ := s["lastModifiedTime"].(string)
			stepCount := summaryStepCount(s["stepCount"])
			defaultSummaryEnrichment.RecordFromDetails(sn.cid, stepCount, modStr, rawStatuses[sn.cid], details, untitledIDs[sn.cid])
			applyTrajectoryDetailsToSummary(s, sn.cid, details, untitledIDs)
			restoreDemotedSideTitle(sn.cid, s)
		}
	}

	// Propagate subagent modification timestamps and swarm coordinator state AFTER Step 1's trajCache check.
	for parentID, subMod := range subagentLatestModTime {
		if parent := summaries[parentID]; parent != nil {
			bumpSummaryLastModifiedTime(parent, subMod)
		}
	}
	for id, s := range summaries {
		if s == nil || isSummaryArchived(s) {
			continue
		}
		if sw := InspectSwarmCoordinatorForList(id, rawStatuses, rawModTimes); sw != nil && sw.HasSwarm {
			s["hasSwarm"] = true
			if sw.TotalMembers > 0 {
				s["swarmTotalMembers"] = sw.TotalMembers
			}
			if sw.WorkingCount > 0 {
				s["swarmWorkingCount"] = sw.WorkingCount
				s["status"] = "CASCADE_RUN_STATUS_RUNNING"
				s["hasRunningSubagents"] = true
			}
			if !sw.LatestActivityTime.IsZero() {
				bumpSummaryLastModifiedTime(s, sw.LatestActivityTime)
			}
		}
	}

	// 2. Priority-ordered candidates that need live upstream probing (spans both dirty & reused non-archived entries).
	var orderedCandidates []probeCandidate
	candidateSeen := make(map[string]bool)
	addCandidate := func(cid string, prio int) {
		if cid == "" || candidateSeen[cid] || inspectedFresh[cid] {
			return
		}
		var stepCount int
		var modStr string
		var wasUntitled bool
		if s := summaries[cid]; s != nil {
			stepCount = summaryStepCount(s["stepCount"])
			modStr, _ = s["lastModifiedTime"].(string)
			wasUntitled = untitledIDs[cid]
		} else if rm := reusedMetaByID[cid]; rm != nil {
			cs := parsedEntries[cid]
			if cs == nil {
				return
			}
			stepCount = cs.stepCount
			modStr, _ = cs.data["lastModifiedTime"].(string)
			wasUntitled = rm.wasUntitled
		} else {
			return
		}
		candidateSeen[cid] = true
		orderedCandidates = append(orderedCandidates, probeCandidate{
			cid:         cid,
			priority:    prio,
			stepCount:   stepCount,
			modTime:     modStr,
			modParsed:   rawModTimes[cid],
			rawStatus:   rawStatuses[cid],
			wasUntitled: wasUntitled,
		})
	}

	if !isWidgetLite {
		// P1: Uncached RUNNING sessions
		for id, s := range summaries {
			if isSummaryArchived(s) || inspectedFresh[id] {
				continue
			}
			if status, _ := s["status"].(string); status == "CASCADE_RUN_STATUS_RUNNING" {
				addCandidate(id, 1)
			}
		}
		for id, rm := range reusedMetaByID {
			if rm.isArchived || inspectedFresh[id] {
				continue
			}
			if rawStatuses[id] == "CASCADE_RUN_STATUS_RUNNING" {
				addCandidate(id, 1)
			}
		}

		// P2: Recent uncached UNREAD non-archived sessions (last 14 days, max 20)
		type unreadItem struct {
			id string
			t  time.Time
		}
		unreadCutoff := time.Now().Add(-14 * 24 * time.Hour)
		var unreadRecent []unreadItem
		for id, s := range summaries {
			if inspectedFresh[id] || candidateSeen[id] || s["hasError"] == true {
				continue
			}
			if isSummaryLikelyUnread(s, rawStatuses[id]) {
				mt := rawModTimes[id]
				if mt.IsZero() || mt.After(unreadCutoff) {
					unreadRecent = append(unreadRecent, unreadItem{id: id, t: mt})
				}
			}
		}
		for id, rm := range reusedMetaByID {
			if rm.isArchived || inspectedFresh[id] || candidateSeen[id] || rm.hasError {
				continue
			}
			if rm.isLikelyUnread {
				mt := rawModTimes[id]
				if mt.IsZero() || mt.After(unreadCutoff) {
					unreadRecent = append(unreadRecent, unreadItem{id: id, t: mt})
				}
			}
		}
		if len(unreadRecent) > 0 {
			sort.Slice(unreadRecent, func(i, j int) bool {
				if !unreadRecent[i].t.Equal(unreadRecent[j].t) {
					return unreadRecent[i].t.After(unreadRecent[j].t)
				}
				return unreadRecent[i].id < unreadRecent[j].id
			})
			for i := 0; i < len(unreadRecent) && i < 20; i++ {
				addCandidate(unreadRecent[i].id, 2)
			}
		}

		// P3: Uncached non-running sessions with implementation_plan.md.metadata.json requestFeedback==true
		if primaryHome := p.resolveAntigravityHomeDir(); primaryHome != "" {
			planCandidates := p.antigravityHomeCandidates()
			checkPlanMeta := func(cid string, isArch, needsIn bool, status string) {
				if isArch || needsIn || inspectedFresh[cid] || candidateSeen[cid] || status == "CASCADE_RUN_STATUS_RUNNING" {
					return
				}
				if checkPlanMetaNeedsFeedback(primaryHome, planCandidates, cid) {
					addCandidate(cid, 3)
				}
			}
			for cid, s := range summaries {
				st, _ := s["status"].(string)
				checkPlanMeta(cid, isSummaryArchived(s), s["needsInput"] == true, st)
			}
			for cid, rm := range reusedMetaByID {
				checkPlanMeta(cid, rm.isArchived, rm.needsInput, rawStatuses[cid])
			}
		}

		// P4: Top 5 most recently modified non-archived sessions + Top 3 untitled sessions + Top 8 cloud missing steps.
		type recentItem struct {
			id         string
			t          time.Time
			needsInput bool
		}
		var recentItems []recentItem
		for id, s := range summaries {
			if isSummaryArchived(s) {
				continue
			}
			if t, ok := rawModTimes[id]; ok && !t.IsZero() {
				recentItems = append(recentItems, recentItem{id: id, t: t, needsInput: s["needsInput"] == true})
			}
		}
		for id, rm := range reusedMetaByID {
			if rm.isArchived {
				continue
			}
			if t, ok := rawModTimes[id]; ok && !t.IsZero() {
				recentItems = append(recentItems, recentItem{id: id, t: t, needsInput: rm.needsInput})
			}
		}
		if len(recentItems) > 0 {
			sort.Slice(recentItems, func(i, j int) bool {
				if !recentItems[i].t.Equal(recentItems[j].t) {
					return recentItems[i].t.After(recentItems[j].t)
				}
				return recentItems[i].id < recentItems[j].id
			})
			for i := 0; i < len(recentItems) && i < 5; i++ {
				if recentItems[i].needsInput {
					continue
				}
				addCandidate(recentItems[i].id, 4)
			}
		}

		var untitledRecent []recentItem
		for id := range untitledIDs {
			if s := summaries[id]; s != nil && !summaryBool(s, "projectArchived") {
				untitledRecent = append(untitledRecent, recentItem{id: id, t: rawModTimes[id]})
			}
		}
		for id, rm := range reusedMetaByID {
			if rm.wasUntitled && !rm.isArchived && !rm.isProjectArchived {
				untitledRecent = append(untitledRecent, recentItem{id: id, t: rawModTimes[id]})
			}
		}
		if len(untitledRecent) > 0 {
			sort.Slice(untitledRecent, func(i, j int) bool {
				if !untitledRecent[i].t.Equal(untitledRecent[j].t) {
					return untitledRecent[i].t.After(untitledRecent[j].t)
				}
				return untitledRecent[i].id < untitledRecent[j].id
			})
			for i := 0; i < len(untitledRecent) && i < 3; i++ {
				addCandidate(untitledRecent[i].id, 4)
			}
		}

		var cloudMissingSteps []recentItem
		for id, s := range summaries {
			if isSummaryArchived(s) || summaryBool(s, "projectArchived") || inspectedFresh[id] || candidateSeen[id] {
				continue
			}
			if isCloudSummaryMap(s) && summaryStepCount(s["stepCount"]) == 0 {
				cloudMissingSteps = append(cloudMissingSteps, recentItem{id: id, t: rawModTimes[id]})
			}
		}
		for id, rm := range reusedMetaByID {
			if rm.isArchived || rm.isProjectArchived || inspectedFresh[id] || candidateSeen[id] {
				continue
			}
			if rm.isCloud && parsedEntries[id] != nil && parsedEntries[id].stepCount == 0 {
				cloudMissingSteps = append(cloudMissingSteps, recentItem{id: id, t: rawModTimes[id]})
			}
		}
		if len(cloudMissingSteps) > 0 {
			sort.Slice(cloudMissingSteps, func(i, j int) bool {
				if !cloudMissingSteps[i].t.Equal(cloudMissingSteps[j].t) {
					return cloudMissingSteps[i].t.After(cloudMissingSteps[j].t)
				}
				return cloudMissingSteps[i].id < cloudMissingSteps[j].id
			})
			for i := 0; i < len(cloudMissingSteps) && i < 8; i++ {
				addCandidate(cloudMissingSteps[i].id, 4)
			}
		}

		// P4 side-question promotion reconciliation: isSummaryLikelyUnread skips side questions,
		// so probe up to 8 recent uncached non-archived side questions to discover Desktop
		// promotions whose upstream summary kept stale trajectoryType=SIDE_QUESTION.
		var sideQuestionUncached []recentItem
		for id, s := range summaries {
			if isSummaryArchived(s) || summaryBool(s, "projectArchived") || inspectedFresh[id] || candidateSeen[id] {
				continue
			}
			if summaryBool(s, "isSideQuestion") {
				sideQuestionUncached = append(sideQuestionUncached, recentItem{id: id, t: rawModTimes[id]})
			}
		}
		if len(sideQuestionUncached) > 0 {
			sort.Slice(sideQuestionUncached, func(i, j int) bool {
				if !sideQuestionUncached[i].t.Equal(sideQuestionUncached[j].t) {
					return sideQuestionUncached[i].t.After(sideQuestionUncached[j].t)
				}
				return sideQuestionUncached[i].id < sideQuestionUncached[j].id
			})
			for i := 0; i < len(sideQuestionUncached) && i < 8; i++ {
				addCandidate(sideQuestionUncached[i].id, 4)
			}
		}

		sort.Slice(orderedCandidates, func(i, j int) bool {
			if orderedCandidates[i].priority != orderedCandidates[j].priority {
				return orderedCandidates[i].priority < orderedCandidates[j].priority
			}
			if !orderedCandidates[i].modParsed.Equal(orderedCandidates[j].modParsed) {
				return orderedCandidates[i].modParsed.After(orderedCandidates[j].modParsed)
			}
			return orderedCandidates[i].cid < orderedCandidates[j].cid
		})
	}

	probeUpdated := make(map[string]bool)
	if len(orderedCandidates) > 0 {
		if done, collect := p.probeTrajectoryCandidatesAsync(orderedCandidates, port, token); done != nil && allowFastPathWait {
			timer := time.NewTimer(trajBgProbeFastPathWait)
			select {
			case <-done:
				timer.Stop()
			case <-timer.C:
			}
			for cid, details := range collect() {
				s := summaries[cid]
				if s == nil {
					if rm := reusedPerID[cid]; rm != nil && len(rm.marshaled) > 0 {
						var dec map[string]interface{}
						if json.Unmarshal(rm.marshaled, &dec) == nil && dec != nil {
							s = dec
							summaries[cid] = s
							delete(reusedPerID, cid)
						}
					}
				}
				if s != nil {
					applyTrajectoryDetailsToSummary(s, cid, details, untitledIDs)
					restoreDemotedSideTitle(cid, s)
					probeUpdated[cid] = true
				}
			}
		}
	}

	// Stamp canonical single-source-of-truth state onto dirty summaries.
	canonicalNow := time.Now()
	for cid, s := range summaries {
		if s == nil {
			continue
		}
		p.ApplyScheduledSummaryFields(cid, s, langHint)
		cs := ApplyCanonicalStateToSummaryMap(s, p.GetSummaryQueuedCount(cid), canonicalNow)
		if cs.IsSideQuestion {
			// Side questions do not track read/unread state on Antigravity Desktop; clear any
			// legacy markedAsUnread=true on the outbound copy so older clients stay aligned too.
			if ann, ok := s["annotations"].(map[string]interface{}); ok && ann != nil && ann["markedAsUnread"] == true {
				cpAnn := make(map[string]interface{}, len(ann))
				for k, v := range ann {
					cpAnn[k] = v
				}
				cpAnn["markedAsUnread"] = false
				s["annotations"] = cpAnn
			}
		}
	}

	if isWidgetLite {
		summaries = compactSummariesForWidget(summaries)
		extraRawMap = nil
	}

	// Marshal ONLY the dirty entries and merge with O(1) reused cached entries.
	perID := make(map[string]json.RawMessage, len(reusedPerID)+len(summaries))
	var activePerID map[string]json.RawMessage
	if wantActiveSplit {
		activePerID = make(map[string]json.RawMessage, len(reusedPerID)+len(summaries))
	}
	for id, ent := range reusedPerID {
		perID[id] = ent.marshaled
		if wantActiveSplit && !ent.isArchived && !ent.isProjectArchived {
			activePerID[id] = ent.marshaled
		}
	}

	var toCache []*perIDEnrichedSummaryEntry
	for id, s := range summaries {
		b, merr := json.Marshal(s)
		if merr != nil {
			return nil, nil, nil, 0, merr
		}
		rawMsg := json.RawMessage(b)
		perID[id] = rawMsg
		isArch := isSummaryArchived(s)
		isProjArch := summaryBool(s, "projectArchived")
		if wantActiveSplit && !isArch && !isProjArch {
			activePerID[id] = rawMsg
		}
		if enrichSig, hasSig := dirtyEnrichSigs[id]; hasSig && !probeUpdated[id] {
			toCache = append(toCache, &perIDEnrichedSummaryEntry{
				key: perIDEnrichedSummaryKey{
					id:        id,
					variant:   perIDVariant,
					port:      port,
					rawHash:   dirtyRawHashes[id],
					enrichSig: enrichSig,
				},
				marshaled:         rawMsg,
				isArchived:        isArch,
				isProjectArchived: isProjArch,
				inspectedFresh:    inspectedFresh[id],
				hasError:          s["hasError"] == true,
				needsInput:        s["needsInput"] == true,
				isLikelyUnread:    !isArch && !isProjArch && isSummaryLikelyUnread(s, rawStatuses[id]),
				wasUntitled:       untitledIDs[id],
				isCloud:           isCloudSummaryMap(s),
				cachedAt:          canonicalNow,
			})
		}
	}
	for id := range dirtyFilteredOut {
		if enrichSig, hasSig := dirtyEnrichSigs[id]; hasSig {
			toCache = append(toCache, &perIDEnrichedSummaryEntry{
				key: perIDEnrichedSummaryKey{
					id:        id,
					variant:   perIDVariant,
					port:      port,
					rawHash:   dirtyRawHashes[id],
					enrichSig: enrichSig,
				},
				filteredOut: true,
				cachedAt:    canonicalNow,
			})
		}
	}
	if excludeArchived {
		for id := range dirtyArchived {
			if _, inOut := summaries[id]; inOut {
				continue
			}
			if enrichSig, hasSig := dirtyEnrichSigs[id]; hasSig {
				toCache = append(toCache, &perIDEnrichedSummaryEntry{
					key: perIDEnrichedSummaryKey{
						id:        id,
						variant:   perIDVariant,
						port:      port,
						rawHash:   dirtyRawHashes[id],
						enrichSig: enrichSig,
					},
					isArchived:        true,
					isProjectArchived: dirtyProjectArchived[id],
					cachedAt:          canonicalNow,
				})
			}
		}
	}
	if hideProjectArchived {
		for id := range dirtyProjectArchived {
			if _, inOut := summaries[id]; inOut {
				continue
			}
			if excludeArchived && dirtyArchived[id] {
				continue
			}
			if enrichSig, hasSig := dirtyEnrichSigs[id]; hasSig {
				toCache = append(toCache, &perIDEnrichedSummaryEntry{
					key: perIDEnrichedSummaryKey{
						id:        id,
						variant:   perIDVariant,
						port:      port,
						rawHash:   dirtyRawHashes[id],
						enrichSig: enrichSig,
					},
					isProjectArchived: true,
					cachedAt:          canonicalNow,
				})
			}
		}
	}
	if len(toCache) > 0 {
		p.enrichedList.putPerIDBatch(toCache)
	}

	summariesJSON := assembleSummariesObjectJSON(perID)
	outMap := make(map[string]json.RawMessage, len(extraRawMap)+2)
	for k, v := range extraRawMap {
		outMap[k] = v
	}
	outMap["trajectorySummaries"] = summariesJSON
	if isApiClient && !isWidgetLite {
		outMap["archivedCount"] = json.RawMessage(strconv.Itoa(archivedCount))
	}
	respBytes, err := json.Marshal(outMap)
	if err != nil {
		return nil, nil, nil, 0, err
	}
	return respBytes, perID, activePerID, archivedCount, nil
}

func applyTrajectoryDetailsToSummary(s map[string]interface{}, cid string, details TrajectoryDetails, untitledIDs map[string]bool) {
	if s == nil {
		return
	}
	if summaryStepCount(s["stepCount"]) == 0 && details.TotalSteps > 0 {
		s["stepCount"] = details.TotalSteps
	}
	if untitledIDs[cid] && applyFallbackSummaryTitle(s, details.Title) {
		delete(untitledIDs, cid)
	}
	effectiveNeedsInput := (details.PendingInteraction != nil && !details.InteractionDismissed) || (details.CanProceed && !details.ProceedDismissed)
	if !isSummaryArchived(s) && effectiveNeedsInput {
		s["needsInput"] = true
		if ak := resolveActionKindFromDetails(details); ak != "" {
			s["actionKind"] = ak
		}
	} else if details.InteractionDismissed || details.ProceedDismissed {
		s["needsInput"] = false
		delete(s, "actionKind")
	}
	if details.ProceedDismissed {
		s["proceedDismissed"] = true
		s["attentionDismissed"] = true
	}
	if details.InteractionDismissed {
		s["interactionDismissed"] = true
		s["attentionDismissed"] = true
	}
	if details.HasError {
		if details.ErrorDismissed {
			s["hasError"] = false
			s["errorDismissed"] = true
			s["attentionDismissed"] = true
			s["status"] = "CASCADE_RUN_STATUS_IDLE"
			s["errorMessage"] = details.ErrorMessage
		} else {
			s["hasError"] = true
			s["status"] = "CASCADE_RUN_STATUS_ERROR"
			s["errorMessage"] = details.ErrorMessage
		}
	} else if s["status"] == "CASCADE_RUN_STATUS_ERROR" && !isSummaryExecutorError(s) {
		s["hasError"] = false
		s["status"] = details.Status
		delete(s, "errorMessage")
	}
	if len(details.RunningTasks) > 0 {
		s["runningTaskCount"] = len(details.RunningTasks)
		// hasRunningTasks drives the "running" badge on native conversation lists, so it only
		// counts turn-blocking tasks; standing daemons (IsDaemon=true) stay in runningTaskCount.
		if HasActiveNonDaemonTasks(details.RunningTasks) {
			s["hasRunningTasks"] = true
			s["status"] = "CASCADE_RUN_STATUS_RUNNING"
		} else if details.Status != "CASCADE_RUN_STATUS_RUNNING" {
			s["hasRunningTasks"] = false
		}
	} else if details.Status != "CASCADE_RUN_STATUS_RUNNING" {
		s["hasRunningTasks"] = false
	}
	if details.HasRunningSubagents {
		s["hasRunningSubagents"] = true
		s["status"] = "CASCADE_RUN_STATUS_RUNNING"
	}
	if details.BranchOrigin != nil {
		effectiveSide := details.BranchOrigin.IsSideQuestion && !details.StandalonePromoted && !isExplicitNonSideSummary(s) && !isTrackedStandaloneFork(cid)
		if effectiveSide {
			s["isSideQuestion"] = true
			if details.BranchOrigin.ParentCascadeID != "" {
				if cur, _ := s["branchParentId"].(string); cur == "" {
					s["branchParentId"] = details.BranchOrigin.ParentCascadeID
				}
			}
			if details.BranchOrigin.ParentTitle != "" {
				if cur, _ := s["branchParentTitle"].(string); cur == "" {
					s["branchParentTitle"] = details.BranchOrigin.ParentTitle
				}
			}
			if details.BranchOrigin.ForkStepIndex >= 0 {
				s["forkStepIndex"] = details.BranchOrigin.ForkStepIndex
			}
		} else {
			delete(s, "isSideQuestion")
			if details.BranchOrigin.ParentCascadeID != "" {
				s["branchParentId"] = details.BranchOrigin.ParentCascadeID
			}
			if details.BranchOrigin.ParentTitle != "" {
				s["branchParentTitle"] = details.BranchOrigin.ParentTitle
			}
			s["forkStepIndex"] = -1
		}
	} else if details.StandalonePromoted {
		delete(s, "isSideQuestion")
	}
}
