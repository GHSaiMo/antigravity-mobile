package hub

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/proxy"
)

// =========================================================================
// Phase 1 Core Aggregation: /gateway/status & GetAllCascadeTrajectories
// =========================================================================

func (h *Hub) handleAggregatedStatus(w http.ResponseWriter, r *http.Request, local http.Handler) {
	// Single-node fast path: zero JSON decode/re-encode overhead when no remote nodes are enabled.
	if !h.opts.Headless && len(h.enabledRemoteNodes()) == 0 && local != nil {
		local.ServeHTTP(w, r)
		return
	}
	wantSummary := r.URL.Query().Get("summary") == "1" || strings.EqualFold(r.URL.Query().Get("summary"), "true")

	var localStatus proxy.GatewayStatus
	hasLocal := false
	if !h.opts.Headless && local != nil {
		rec := httptest.NewRecorder()
		local.ServeHTTP(rec, cloneLocalRequest(r, nil))
		if rec.Code == http.StatusOK && json.Unmarshal(rec.Body.Bytes(), &localStatus) == nil {
			hasLocal = true
		}
	}

	remoteNodes := h.filteredRemoteNodes()
	type remoteRes struct {
		node   NodeConfig
		status *proxy.GatewayStatus
		ok     bool
	}
	results := make([]remoteRes, len(remoteNodes))
	if len(remoteNodes) > 0 {
		var wg sync.WaitGroup
		for i, n := range remoteNodes {
			wg.Add(1)
			go func(idx int, node NodeConfig) {
				defer wg.Done()
				// Fast path: reuse recent probe if !wantSummary and seen within 3s.
				if !wantSummary {
					h.stateMu.RLock()
					st, ok := h.nodeStates[node.ID]
					h.stateMu.RUnlock()
					if ok && st.Online && time.Since(st.LastSeen) < 3*time.Second {
						statusStr := "disconnected"
						if st.LSHealthy {
							statusStr = "connected"
						}
						results[idx] = remoteRes{
							node: node,
							ok:   true,
							status: &proxy.GatewayStatus{
								Status:             statusStr,
								Summary:            st.Summary,
								CloudConversations: st.CloudConversations,
								CloudBackend:       st.CloudBackend,
							},
						}
						return
					}
				}
				ctx, cancel := context.WithTimeout(r.Context(), h.probeTimeout)
				defer cancel()
				q := ""
				if wantSummary {
					q = "summary=1"
				}
				code, _, body, err := h.doNodeRequest(ctx, h.probeClient, node, http.MethodGet, "/gateway/status", q, nil, "")
				if err != nil || code != http.StatusOK {
					return
				}
				var gs proxy.GatewayStatus
				if json.Unmarshal(body, &gs) == nil {
					results[idx] = remoteRes{node: node, status: &gs, ok: true}
					h.stateMu.Lock()
					if h.isCurrentEnabledNode(node) {
						st := h.nodeStates[node.ID]
						st.ID = node.ID
						st.Name = node.Name
						st.BaseURL = node.BaseURL
						st.Enabled = node.Enabled
						st.Online = true
						st.LSHealthy = strings.EqualFold(gs.Status, "connected")
						st.LastSeen = time.Now()
						if wantSummary || gs.Summary != nil {
							st.Summary = gs.Summary
						}
						st.CloudConversations = gs.CloudConversations
						st.CloudBackend = gs.CloudBackend
						h.nodeStates[node.ID] = st
					}
					h.stateMu.Unlock()
				}
			}(i, n)
		}
		wg.Wait()
	}

	out := localStatus
	if !hasLocal {
		out = proxy.GatewayStatus{
			Status:      "disconnected",
			OS:          runtime.GOOS,
			Platform:    runtime.GOOS,
			GatewayID:   h.hubID,
			GatewayName: h.hubName,
			Timestamp:   time.Now(),
		}
		if h.opts.Proxy != nil {
			if gwID, gwName := h.opts.Proxy.GatewayIdentity(); gwID != "" {
				out.GatewayID = gwID
				if gwName != "" {
					out.GatewayName = gwName
				}
			}
		}
	}

	if !h.includeLocalInAggregation() {
		out.CloudConversations = false
		out.CloudBackend = ""
	}
	anyConnected := !h.opts.Headless && strings.EqualFold(out.Status, "connected") && h.includeLocalInAggregation()
	aggSummary := &proxy.GatewaySummary{}
	hasSummary := false
	if hasLocal && out.Summary != nil && h.includeLocalInAggregation() {
		aggSummary.RunningCount += out.Summary.RunningCount
		aggSummary.ActionCount += out.Summary.ActionCount
		aggSummary.UnreadCount += out.Summary.UnreadCount
		aggSummary.TotalActive += out.Summary.TotalActive
		hasSummary = true
	}

	for _, res := range results {
		if !res.ok || res.status == nil {
			continue
		}
		if strings.EqualFold(res.status.Status, "connected") {
			anyConnected = true
		}
		if res.status.Summary != nil {
			aggSummary.RunningCount += res.status.Summary.RunningCount
			aggSummary.ActionCount += res.status.Summary.ActionCount
			aggSummary.UnreadCount += res.status.Summary.UnreadCount
			aggSummary.TotalActive += res.status.Summary.TotalActive
			hasSummary = true
		}
		if out.Compat == nil && res.status.Compat != nil {
			out.Compat = res.status.Compat
		}
		if out.Upstream == nil && res.status.Upstream != nil {
			out.Upstream = res.status.Upstream
		}
		if strings.EqualFold(res.status.Status, "connected") && (res.status.CloudConversations || res.status.CloudBackend != "") {
			out.CloudConversations = true
			if out.CloudBackend == "" || (res.status.CloudBackend == "BACKEND_TYPE_REMOTE_AICODE" && out.CloudBackend != "BACKEND_TYPE_REMOTE_AICODE") {
				out.CloudBackend = res.status.CloudBackend
			}
		}
	}

	if anyConnected {
		out.Status = "connected"
		out.CanLaunchUpstream = false
		out.LaunchTarget = ""
		out.LaunchState = ""
	} else {
		out.Status = "disconnected"
		out.CloudConversations = false
		out.CloudBackend = ""
		if h.opts.Headless {
			out.CanLaunchUpstream = false
			out.LaunchTarget = ""
			out.LaunchState = ""
		}
	}
	// Multi-node / headless / dual-upstream aggregated status never advertises unscoped remote stop
	// so clients cannot accidentally quit Antigravity on an unintended host or upstream.
	out.CanStopUpstream = false
	out.StopTarget = ""
	out.StopState = ""
	if hasSummary || wantSummary {
		out.Summary = aggSummary
	}
	out.Timestamp = time.Now()

	writeJSON(w, http.StatusOK, out)
}

// handleAggregatedBootstrap serves GET /gateway/bootstrap in single-node and multi-node/headless Hub modes.
// Single-node Hubs pass straight through to local; multi-node/headless Hubs concurrently gather Hub's
// aggregated /gateway/status alongside /gateway/models and /gateway/file-limits so clients never lose
// cluster status on boot.
func (h *Hub) handleAggregatedBootstrap(w http.ResponseWriter, r *http.Request, local http.Handler) {
	if !h.opts.Headless && len(h.enabledRemoteNodes()) == 0 && local != nil {
		local.ServeHTTP(w, r)
		return
	}

	makeSubReq := func(subPath, rawQuery string) *http.Request {
		sub := r.Clone(r.Context())
		u := *r.URL
		u.Path = subPath
		u.RawQuery = rawQuery
		sub.URL = &u
		sub.Header = r.Header.Clone()
		sub.Header.Del("Accept-Encoding")
		sub.Header.Del("If-None-Match")
		sub.Header.Del("If-Modified-Since")
		return sub
	}

	var (
		wg            sync.WaitGroup
		statusRaw     json.RawMessage
		modelsRaw     json.RawMessage
		fileLimitsRaw json.RawMessage
	)

	wg.Add(3)
	go func() {
		defer wg.Done()
		rec := httptest.NewRecorder()
		h.handleAggregatedStatus(rec, makeSubReq("/gateway/status", "summary=1"), local)
		if rec.Code == http.StatusOK && json.Valid(rec.Body.Bytes()) {
			statusRaw = append(json.RawMessage(nil), bytes.TrimSpace(rec.Body.Bytes())...)
		}
	}()
	go func() {
		defer wg.Done()
		rec := httptest.NewRecorder()
		h.handleCascadeRoutedRequest(rec, makeSubReq("/gateway/models", ""), local)
		if rec.Code == http.StatusOK && json.Valid(rec.Body.Bytes()) {
			modelsRaw = append(json.RawMessage(nil), bytes.TrimSpace(rec.Body.Bytes())...)
		}
	}()
	go func() {
		defer wg.Done()
		rec := httptest.NewRecorder()
		if local != nil {
			req := makeSubReq("/gateway/file-limits", "")
			req.Header.Set(HeaderHubForwarded, "1")
			local.ServeHTTP(rec, req)
		} else {
			h.handleCascadeRoutedRequest(rec, makeSubReq("/gateway/file-limits", ""), local)
		}
		if rec.Code == http.StatusOK && json.Valid(rec.Body.Bytes()) {
			fileLimitsRaw = append(json.RawMessage(nil), bytes.TrimSpace(rec.Body.Bytes())...)
		}
	}()
	wg.Wait()

	payload := struct {
		OK         bool            `json:"ok"`
		Status     json.RawMessage `json:"status,omitempty"`
		Models     json.RawMessage `json:"models,omitempty"`
		FileLimits json.RawMessage `json:"fileLimits,omitempty"`
	}{
		OK:         true,
		Status:     statusRaw,
		Models:     modelsRaw,
		FileLimits: fileLimitsRaw,
	}
	writeJSON(w, http.StatusOK, payload)
}

func hubETagMatches(ifNoneMatch, etag string) bool {
	if ifNoneMatch == "" || etag == "" {
		return false
	}
	normalize := func(s string) string {
		s = strings.TrimSpace(s)
		if strings.HasPrefix(s, "W/") || strings.HasPrefix(s, "w/") {
			s = strings.TrimSpace(s[2:])
		}
		return s
	}
	want := normalize(etag)
	for _, part := range strings.Split(ifNoneMatch, ",") {
		p := strings.TrimSpace(part)
		if p == "*" || normalize(p) == want {
			return true
		}
	}
	return false
}

func buildHubNodesSig(nodes []NodeConfig, includeLocal bool) string {
	var b strings.Builder
	if includeLocal {
		b.WriteString("local;")
	}
	for _, n := range nodes {
		b.WriteString(n.ID)
		b.WriteByte('=')
		b.WriteString(n.BaseURL)
		b.WriteByte(';')
	}
	return b.String()
}

func writeTrajAggSnapshot(w http.ResponseWriter, r *http.Request, snap *trajAggSnapshot) {
	if snap.failedNodes != "" {
		w.Header().Set(HeaderHubPartialNodes, snap.failedNodes)
	}
	if snap.etag != "" {
		w.Header().Set("ETag", snap.etag)
	}
	w.Header().Set("X-Archived-Count", strconv.Itoa(snap.archivedCount))
	if snap.failedNodes == "" && hubETagMatches(r.Header.Get("If-None-Match"), snap.etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Connect-Protocol-Version", "1")
	w.Header().Set("Content-Length", strconv.Itoa(len(snap.respBytes)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(snap.respBytes)
}

func (h *Hub) saveNodeLastGood(nodeID string, excludeArchived bool, nodeName string, respBytes []byte, archivedCount *int) {
	if nodeID == "" || len(respBytes) == 0 {
		return
	}
	cp := make([]byte, len(respBytes))
	copy(cp, respBytes)
	var archCopy *int
	if archivedCount != nil {
		v := *archivedCount
		archCopy = &v
	}
	h.nodeLastGoodMu.Lock()
	if h.nodeLastGood == nil {
		h.nodeLastGood = make(map[hubNodeGoodKey]*hubNodeGoodSnapshot)
	}
	h.nodeLastGood[hubNodeGoodKey{nodeID: nodeID, excludeArchived: excludeArchived}] = &hubNodeGoodSnapshot{
		nodeName:      nodeName,
		respBytes:     cp,
		archivedCount: archCopy,
		savedAt:       time.Now(),
	}
	h.nodeLastGoodMu.Unlock()
}

func (h *Hub) loadNodeLastGood(nodeID string, excludeArchived bool) (string, map[string]map[string]any, *int, bool) {
	if nodeID == "" || hubNodeGraceTTL <= 0 {
		return "", nil, nil, false
	}
	key := hubNodeGoodKey{nodeID: nodeID, excludeArchived: excludeArchived}
	h.nodeLastGoodMu.Lock()
	entry := h.nodeLastGood[key]
	if entry == nil {
		h.nodeLastGoodMu.Unlock()
		return "", nil, nil, false
	}
	if time.Since(entry.savedAt) > hubNodeGraceTTL {
		delete(h.nodeLastGood, key)
		h.nodeLastGoodMu.Unlock()
		return "", nil, nil, false
	}
	respBytes := entry.respBytes
	nodeName := entry.nodeName
	var archCopy *int
	if entry.archivedCount != nil {
		v := *entry.archivedCount
		archCopy = &v
	}
	h.nodeLastGoodMu.Unlock()

	var env struct {
		TrajectorySummaries map[string]map[string]any `json:"trajectorySummaries"`
	}
	if json.Unmarshal(respBytes, &env) != nil || env.TrajectorySummaries == nil {
		return "", nil, nil, false
	}
	return nodeName, env.TrajectorySummaries, archCopy, true
}

func (h *Hub) clearNodeLastGood(nodeID string) {
	if nodeID == "" {
		return
	}
	h.nodeLastGoodMu.Lock()
	if h.nodeLastGood != nil {
		delete(h.nodeLastGood, hubNodeGoodKey{nodeID: nodeID, excludeArchived: false})
		delete(h.nodeLastGood, hubNodeGoodKey{nodeID: nodeID, excludeArchived: true})
	}
	h.nodeLastGoodMu.Unlock()
}

func (h *Hub) handleAggregatedTrajectories(w http.ResponseWriter, r *http.Request, local http.Handler) {
	// Single-node fast path: zero fan-out / JSON re-marshal overhead when running locally with no enabled remotes.
	if !h.opts.Headless && len(h.enabledRemoteNodes()) == 0 && local != nil {
		local.ServeHTTP(w, r)
		return
	}

	bodyBytes, ok := readHubBodyWithLimit(w, r, 5<<20, "failed to read request body")
	if !ok {
		return
	}
	trimmedBody := bytes.TrimSpace(bodyBytes)
	if len(trimmedBody) == 0 {
		bodyBytes = []byte("{}")
		trimmedBody = bodyBytes
	}

	remoteNodes := h.filteredRemoteNodes()
	includeLocal := h.includeLocalInAggregation()
	excludeArchived := r.Header.Get("X-Exclude-Archived") == "1" ||
		r.URL.Query().Get("excludeArchived") == "1" ||
		r.URL.Query().Get("includeArchived") == "0"
	stripIsUnread := proxy.ShouldStripSummaryIsUnreadForClient(r)

	bodyKey := ""
	if !bytes.Equal(trimmedBody, []byte("{}")) {
		bSum := sha256.Sum256(trimmedBody)
		bodyKey = hex.EncodeToString(bSum[:8])
	}
	cacheKey := trajAggCacheKey{
		rev:             h.events.currentRev(),
		filter:          h.store.ActiveFilter(),
		excludeArchived: excludeArchived,
		stripIsUnread:   stripIsUnread,
		nodesSig:        buildHubNodesSig(remoteNodes, includeLocal),
		bodyKey:         bodyKey,
	}

	now := time.Now()
	h.trajAggMu.Lock()
	if snap, ok := h.trajAggCache[cacheKey]; ok && snap != nil && now.Before(snap.expiresAt) {
		h.trajAggMu.Unlock()
		writeTrajAggSnapshot(w, r, snap)
		return
	}
	if fl, ok := h.trajAggFlights[cacheKey]; ok && fl != nil {
		h.trajAggMu.Unlock()
		select {
		case <-fl.done:
			if fl.err != nil {
				writeJSONError(w, http.StatusInternalServerError, fl.err.Error())
				return
			}
			if fl.snap == nil {
				writeJSONError(w, http.StatusInternalServerError, "trajectory aggregation aborted")
				return
			}
			writeTrajAggSnapshot(w, r, fl.snap)
		case <-r.Context().Done():
			writeJSONError(w, http.StatusRequestTimeout, "request canceled")
		}
		return
	}
	fl := &trajAggFlight{done: make(chan struct{})}
	if h.trajAggFlights == nil {
		h.trajAggFlights = make(map[trajAggCacheKey]*trajAggFlight)
	}
	h.trajAggFlights[cacheKey] = fl
	h.trajAggMu.Unlock()

	var snap *trajAggSnapshot
	var buildErr error
	defer func() {
		fl.snap = snap
		fl.err = buildErr
		h.trajAggMu.Lock()
		if h.trajAggFlights[cacheKey] == fl {
			delete(h.trajAggFlights, cacheKey)
		}
		if buildErr == nil && snap != nil && snap.failedNodes == "" && h.events.currentRev() == cacheKey.rev {
			if h.trajAggCache == nil {
				h.trajAggCache = make(map[trajAggCacheKey]*trajAggSnapshot)
			}
			if len(h.trajAggCache) >= maxHubTrajAggCacheCap {
				clear(h.trajAggCache)
			}
			h.trajAggCache[cacheKey] = snap
		}
		h.trajAggMu.Unlock()
		close(fl.done)
	}()

	// Detach fan-out context from a single caller's cancellation so coalesced waiters are not aborted.
	fanCtx, fanCancel := context.WithTimeout(h.rootCtx, h.listTimeout+time.Second)
	defer fanCancel()

	type trajSourceResult struct {
		nodeID        string
		nodeName      string
		summaries     map[string]map[string]any
		archivedCount *int
		ok            bool
	}

	totalSources := len(remoteNodes)
	if includeLocal {
		totalSources++
	}
	results := make([]trajSourceResult, 0, totalSources)
	var failedNodes []string
	var mu sync.Mutex
	var wg sync.WaitGroup

	recordNodeFailure := func(nodeID string, allowGraceBackfill bool) {
		var fallbackRes *trajSourceResult
		if allowGraceBackfill && bodyKey == "" {
			if name, sums, arch, ok := h.loadNodeLastGood(nodeID, excludeArchived); ok {
				fallbackRes = &trajSourceResult{
					nodeID:        nodeID,
					nodeName:      name,
					summaries:     sums,
					archivedCount: arch,
					ok:            true,
				}
			}
		}
		mu.Lock()
		failedNodes = append(failedNodes, nodeID)
		if fallbackRes != nil {
			results = append(results, *fallbackRes)
		}
		mu.Unlock()
	}

	// Local source
	if includeLocal && local != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := httptest.NewRecorder()
			localReq := cloneLocalRequestWithContext(fanCtx, r, bodyBytes)
			// Strip conditional validators so local never returns 304 Not Modified and drops
			// local conversations from the multi-node aggregated response.
			localReq.Header.Del("If-None-Match")
			localReq.Header.Del("If-Modified-Since")
			local.ServeHTTP(rec, localReq)
			if rec.Code != http.StatusOK {
				// Symmetric to virtual CLI node in LocalDualMode: 502/503 means Desktop isn't running.
				if h.opts.LocalDualMode && (rec.Code == http.StatusBadGateway || rec.Code == http.StatusServiceUnavailable) {
					h.clearNodeLastGood(LocalNodeID)
					return
				}
				recordNodeFailure(LocalNodeID, true)
				return
			}
			var env struct {
				TrajectorySummaries map[string]map[string]any `json:"trajectorySummaries"`
				ArchivedCount       *int                      `json:"archivedCount"`
			}
			rawResp := rec.Body.Bytes()
			if json.Unmarshal(rawResp, &env) != nil || env.TrajectorySummaries == nil {
				recordNodeFailure(LocalNodeID, true)
				return
			}
			localName := h.localNodeDisplayName()
			if bodyKey == "" {
				h.saveNodeLastGood(LocalNodeID, excludeArchived, localName, rawResp, env.ArchivedCount)
			}
			mu.Lock()
			results = append(results, trajSourceResult{
				nodeID:        LocalNodeID,
				nodeName:      localName,
				summaries:     env.TrajectorySummaries,
				archivedCount: env.ArchivedCount,
				ok:            true,
			})
			mu.Unlock()
		}()
	}

	remoteQuery := ""
	if excludeArchived {
		remoteQuery = "excludeArchived=1"
	}

	// Remote nodes (concurrent, bounded LAN timeout so offline/sleeping nodes NEVER block!)
	for _, n := range remoteNodes {
		wg.Add(1)
		go func(node NodeConfig) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(fanCtx, h.listTimeout)
			defer cancel()
			code, _, respBody, reqErr := h.doNodeRequest(
				ctx, h.listClient, node, http.MethodPost,
				"/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories",
				remoteQuery, bodyBytes, "application/json",
			)
			if reqErr != nil {
				h.markNodeError(node.ID, reqErr)
				recordNodeFailure(node.ID, h.isCurrentEnabledNode(node))
				return
			}
			if code != http.StatusOK {
				// For in-process virtual nodes (e.g. same-machine CLI in dual-upstream mode),
				// 502/503 simply means that local upstream is not started yet — never treat it
				// as a remote network failure or trigger partial-sync warning banners.
				if node.Virtual && (code == http.StatusBadGateway || code == http.StatusServiceUnavailable) {
					h.clearNodeLastGood(node.ID)
					return
				}
				recordNodeFailure(node.ID, h.isCurrentEnabledNode(node))
				return
			}
			var env struct {
				TrajectorySummaries map[string]map[string]any `json:"trajectorySummaries"`
				ArchivedCount       *int                      `json:"archivedCount"`
			}
			if json.Unmarshal(respBody, &env) != nil || env.TrajectorySummaries == nil {
				recordNodeFailure(node.ID, h.isCurrentEnabledNode(node))
				return
			}
			h.stateMu.Lock()
			enabled := h.isCurrentEnabledNode(node)
			if enabled {
				st := h.nodeStates[node.ID]
				st.ID = node.ID
				st.Name = node.Name
				st.BaseURL = node.BaseURL
				st.Enabled = node.Enabled
				st.Online = true
				st.LSHealthy = true
				st.LastSeen = time.Now()
				st.CascadeCount = len(env.TrajectorySummaries)
				h.nodeStates[node.ID] = st
			}
			h.stateMu.Unlock()
			if bodyKey == "" && enabled {
				h.saveNodeLastGood(node.ID, excludeArchived, node.Name, respBody, env.ArchivedCount)
			}

			mu.Lock()
			results = append(results, trajSourceResult{
				nodeID:        node.ID,
				nodeName:      node.Name,
				summaries:     env.TrajectorySummaries,
				archivedCount: env.ArchivedCount,
				ok:            true,
			})
			mu.Unlock()
		}(n)
	}

	wg.Wait()

	// Sort aggregation results deterministically: LocalNodeID -> virtual nodes -> remote nodes (by nodeID),
	// so a faster compromised remote node can never beat local/virtual nodes on a cold cascadeIndex.
	sort.Slice(results, func(i, j int) bool {
		ri, rj := h.aggregationNodeRank(results[i].nodeID), h.aggregationNodeRank(results[j].nodeID)
		if ri != rj {
			return ri < rj
		}
		return results[i].nodeID < results[j].nodeID
	})

	merged := make(map[string]map[string]any)
	totalArchivedCount := 0

	// Batch all cascade/workspace/project indexing across all sources under ONE indexMu.Lock().
	// Precompute activeNodes and per-node prefix flags outside indexMu so store.mu is never acquired under indexMu.
	activeNodes := h.activeNodeSetSnapshot()
	prefixNode := make(map[string]bool, len(results))
	for _, res := range results {
		if res.ok {
			prefixNode[res.nodeID] = h.shouldPrefixNode(res.nodeID)
		}
	}
	h.indexMu.Lock()
	for _, res := range results {
		if !res.ok {
			continue
		}
		if res.archivedCount != nil {
			totalArchivedCount += *res.archivedCount
		}
		shouldPrefix := prefixNode[res.nodeID]
		for cid, summary := range res.summaries {
			if summary == nil || isHubSummarySubagent(summary) {
				continue
			}
			if !h.indexSummaryMetadataLocked(cid, summary, res.nodeID, activeNodes) {
				continue
			}

			// Handle legacy remote nodes that did not honor excludeArchived=1.
			isArch := isHubSummaryArchived(summary)
			if isArch {
				if res.archivedCount == nil {
					if isSQ, _ := summary["isSideQuestion"].(bool); !isSQ {
						totalArchivedCount++
					}
				}
				if excludeArchived {
					continue
				}
			}

			if shouldPrefix {
				curWS, _ := summary["workspaceName"].(string)
				summary["workspaceName"] = prefixWorkspaceWithNode(res.nodeName, curWS)
			}
			if stripIsUnread {
				delete(summary, "isUnread")
			}
			sanitizeHubVisibleSummaryForClients(summary)
			merged[cid] = summary
		}
	}
	h.indexMu.Unlock()

	if len(merged) > 0 {
		h.clearNegativeProbes(merged)
	}

	respBytes, mErr := json.Marshal(map[string]any{
		"trajectorySummaries": merged,
		"archivedCount":       totalArchivedCount,
	})
	if mErr != nil {
		buildErr = mErr
		writeJSONError(w, http.StatusInternalServerError, mErr.Error())
		return
	}

	sum := sha256.Sum256(respBytes)
	etag := `W/"mgy-hub-` + hex.EncodeToString(sum[:8]) + `"`
	failedHeader := ""
	if len(failedNodes) > 0 {
		sort.Strings(failedNodes)
		failedHeader = strings.Join(failedNodes, ",")
	}
	snap = &trajAggSnapshot{
		key:           cacheKey,
		respBytes:     respBytes,
		etag:          etag,
		archivedCount: totalArchivedCount,
		failedNodes:   failedHeader,
		expiresAt:     time.Now().Add(hubTrajAggCacheTTL),
	}
	writeTrajAggSnapshot(w, r, snap)
}

func isHubSummaryArchived(summary map[string]any) bool {
	if summary == nil {
		return false
	}
	if ann, ok := summary["annotations"].(map[string]any); ok && ann != nil {
		if archived, ok := ann["archived"].(bool); ok {
			return archived
		}
	}
	if archived, ok := summary["archived"].(bool); ok {
		return archived
	}
	return false
}

func isHubSummaryHiddenSourceMeta(sm map[string]any) bool {
	if len(sm) == 0 {
		return false
	}
	if b, _ := sm["hideFromConversationList"].(bool); b {
		return true
	}
	if b, _ := sm["hide_from_conversation_list"].(bool); b {
		return true
	}
	for _, k := range []string{"cliInvocationMode", "cli_invocation_mode"} {
		switch v := sm[k].(type) {
		case string:
			up := strings.ToUpper(strings.TrimSpace(v))
			if up == "CLI_INVOCATION_MODE_PRINT" || up == "CLI_INVOCATION_MODE_STREAM_JSON" || up == "PRINT" || up == "STREAM_JSON" {
				return true
			}
		case float64:
			if int(v) == 1 || int(v) == 2 {
				return true
			}
		}
	}
	if payload, ok := sm["payload"].(map[string]any); ok && payload != nil {
		return isHubSummaryHiddenSourceMeta(payload)
	}
	return false
}

func isHubSummaryStandaloneFork(summary map[string]any) bool {
	if summary == nil {
		return false
	}
	if fp, _ := summary["forkParentConversationId"].(string); strings.TrimSpace(fp) != "" {
		return true
	}
	if bp, _ := summary["branchParentId"].(string); strings.TrimSpace(bp) != "" {
		switch fi := summary["forkStepIndex"].(type) {
		case float64:
			if int(fi) < 0 {
				return true
			}
		case int:
			if fi < 0 {
				return true
			}
		}
	}
	return false
}

func isHubSummaryInteractivelyResumed(summary map[string]any) bool {
	if summary == nil {
		return false
	}
	if b, _ := summary["interactivelyResumed"].(bool); b {
		return true
	}
	if b, _ := summary["interactively_resumed"].(bool); b {
		return true
	}
	if ann, ok := summary["annotations"].(map[string]any); ok && ann != nil {
		if b, _ := ann["interactivelyResumed"].(bool); b {
			return true
		}
		if b, _ := ann["interactively_resumed"].(bool); b {
			return true
		}
	}
	return false
}

// isHubSubagentAgentScript reports whether an agentScript field explicitly marks a
// subagent/hidden script (hidden=true or subagent=true). Bare {"name": "..."} objects from
// Antigravity 2.43+ live RPCs represent visible top-level custom-agent conversations.
func isHubSubagentAgentScript(v any) bool {
	if v == nil {
		return false
	}
	if m, ok := v.(map[string]any); ok && m != nil {
		if b, _ := m["hidden"].(bool); b {
			return true
		}
		if b, _ := m["subagent"].(bool); b {
			return true
		}
		return false
	}
	return false
}

// sanitizeHubVisibleSummaryForClients strips non-subagent agentScript markers from visible
// aggregated summaries so shipped clients (iOS/Web) will not misclassify them as subagents.
func sanitizeHubVisibleSummaryForClients(summary map[string]any) {
	if summary == nil {
		return
	}
	meta, ok := summary["trajectoryMetadata"].(map[string]any)
	if !ok || meta == nil {
		return
	}
	if script, exists := meta["agentScript"]; exists && !isHubSubagentAgentScript(script) {
		delete(meta, "agentScript")
	}
}

func isHubSummarySubagent(summary map[string]any) bool {
	if summary == nil {
		return false
	}
	if isSQ, _ := summary["isSideQuestion"].(bool); isSQ {
		return false
	}
	if isHubSummaryStandaloneFork(summary) {
		return false
	}
	resumed := isHubSummaryInteractivelyResumed(summary)
	if !resumed {
		if b, _ := summary["hideFromConversationList"].(bool); b {
			return true
		}
	}
	if src, ok := summary["source"].(string); ok {
		up := strings.ToUpper(strings.TrimSpace(src))
		if up == "CORTEX_TRAJECTORY_SOURCE_SUBAGENT" || up == "SUBAGENT" {
			return true
		}
	}
	if parent, _ := summary["parentConversationId"].(string); strings.TrimSpace(parent) != "" {
		return true
	}
	if depth, ok := summary["nestingDepth"].(float64); ok && depth > 0 {
		return true
	}
	if meta, ok := summary["trajectoryMetadata"].(map[string]any); ok && meta != nil {
		if parent, _ := meta["parentConversationId"].(string); strings.TrimSpace(parent) != "" {
			return true
		}
		if fork, _ := meta["isBattleModeFork"].(bool); fork {
			return true
		}
		if depth, ok := meta["nestingDepth"].(float64); ok && depth > 0 {
			return true
		}
		if meta["subagentSpec"] != nil || isHubSubagentAgentScript(meta["agentScript"]) {
			return true
		}
		if !resumed {
			if sm, ok := meta["sourceMetadata"].(map[string]any); ok && isHubSummaryHiddenSourceMeta(sm) {
				return true
			}
			if src, ok := summary["source"].(string); ok {
				upSrc := strings.ToUpper(strings.TrimSpace(src))
				if upSrc == "CORTEX_TRAJECTORY_SOURCE_CLI" || upSrc == "CLI" {
					switch im := meta["interactionMode"].(type) {
					case string:
						upIM := strings.ToUpper(strings.TrimSpace(im))
						if upIM == "INTERACTION_MODE_NON_INTERACTIVE" || upIM == "NON_INTERACTIVE" {
							return true
						}
					case float64:
						if int(im) == 2 {
							return true
						}
					}
				}
			}
		}
	}
	return false
}

func matchesHubArchivedFilters(cid string, summary map[string]any, searchQueryLower, wsFilterLower string) bool {
	var title, summaryText, wsName, projectID, wsURI string
	if ann, ok := summary["annotations"].(map[string]any); ok && ann != nil {
		title, _ = ann["title"].(string)
	}
	summaryText, _ = summary["summary"].(string)
	wsName, _ = summary["workspaceName"].(string)
	if meta, ok := summary["trajectoryMetadata"].(map[string]any); ok && meta != nil {
		projectID, _ = meta["projectId"].(string)
		if uris, ok := meta["workspaceUris"].([]any); ok && len(uris) > 0 {
			wsURI, _ = uris[0].(string)
		}
	}
	if wsURI == "" {
		if wss, ok := summary["workspaces"].([]any); ok && len(wss) > 0 {
			if wm, ok := wss[0].(map[string]any); ok {
				wsURI, _ = wm["workspaceFolderAbsoluteUri"].(string)
			}
		}
	}
	if wsFilterLower != "" {
		if strings.ToLower(strings.TrimSpace(wsName)) != wsFilterLower &&
			strings.ToLower(strings.TrimSpace(projectID)) != wsFilterLower {
			return false
		}
	}
	if searchQueryLower != "" {
		haystack := strings.ToLower(title + "\n" + summaryText + "\n" + wsName + "\n" + projectID + "\n" + wsURI + "\n" + cid)
		if !strings.Contains(haystack, searchQueryLower) {
			return false
		}
	}
	return true
}

func (h *Hub) handleAggregatedArchivedConversations(w http.ResponseWriter, r *http.Request, local http.Handler) {
	if !h.isMultiNode() {
		if local != nil {
			local.ServeHTTP(w, r)
		} else {
			writeJSONError(w, http.StatusServiceUnavailable, "local proxy unavailable")
		}
		return
	}

	q := r.URL.Query()
	limit := 50
	if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			limit = n
		}
	}
	if limit < 1 {
		limit = 1
	} else if limit > 200 {
		limit = 200
	}
	offset := 0
	if raw := strings.TrimSpace(q.Get("offset")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 0 {
			offset = n
		}
	}
	sortMode := strings.ToLower(strings.TrimSpace(q.Get("sort")))
	sortByCreated := sortMode == "created" || sortMode == "createdtime" || sortMode == "created_at"

	// Request enough top entries from each node to satisfy merged pagination [offset:offset+limit].
	// Guard against signed integer overflow when offset is near math.MaxInt.
	const maxPerNodeArchivedLimit = 2000
	perNodeLimit := maxPerNodeArchivedLimit
	if offset < maxPerNodeArchivedLimit-limit {
		perNodeLimit = offset + limit
	}
	rawWSFilter := strings.TrimSpace(q.Get("workspace"))
	targetNodeFilter := ""
	unprefixedWSFilter := rawWSFilter
	if strings.HasPrefix(rawWSFilter, "[") {
		if closeIdx := strings.Index(rawWSFilter, "] "); closeIdx > 1 {
			targetNodeFilter = strings.TrimSpace(rawWSFilter[1:closeIdx])
			unprefixedWSFilter = strings.TrimSpace(rawWSFilter[closeIdx+2:])
		}
	}
	searchQueryRaw := strings.TrimSpace(q.Get("q"))
	searchQueryLower := strings.ToLower(searchQueryRaw)
	unprefixedWSLower := strings.ToLower(unprefixedWSFilter)

	buildFanQuery := func(pageLimit, pageOffset int) string {
		fq := url.Values{}
		fq.Set("limit", strconv.Itoa(pageLimit))
		fq.Set("offset", strconv.Itoa(pageOffset))
		if searchQueryRaw != "" {
			fq.Set("q", searchQueryRaw)
		}
		if unprefixedWSFilter != "" {
			fq.Set("workspace", unprefixedWSFilter)
		}
		if sortMode != "" {
			fq.Set("sort", sortMode)
		}
		return fq.Encode()
	}

	type archivedPageEnvelope struct {
		TrajectorySummaries map[string]map[string]any `json:"trajectorySummaries"`
		Total               int                       `json:"total"`
		HasMore             bool                      `json:"hasMore"`
		NextOffset          int                       `json:"nextOffset"`
	}

	type archivedSourceResult struct {
		nodeID    string
		nodeName  string
		summaries map[string]map[string]any
		total     int
	}

	// Single-node HandleGetArchivedConversations clamps limit to 200, so fetch in <=200 slices
	// when merged Hub pagination needs deeper offsets.
	const maxNodePageSize = 200
	const maxFetchPages = 32
	fetchPaged := func(fetchSlice func(pageLimit, pageOffset int) (int, []byte, error)) (map[string]map[string]any, int, int, bool) {
		collected := make(map[string]map[string]any)
		reportedTotal := 0
		curOffset := 0
		for page := 0; page < maxFetchPages && len(collected) < perNodeLimit; page++ {
			need := perNodeLimit - len(collected)
			if need > maxNodePageSize {
				need = maxNodePageSize
			}
			code, body, err := fetchSlice(need, curOffset)
			if err != nil {
				if curOffset == 0 {
					return nil, 0, 0, false
				}
				break
			}
			if code != http.StatusOK {
				if curOffset == 0 {
					return nil, 0, code, false
				}
				break
			}
			var env archivedPageEnvelope
			if json.Unmarshal(body, &env) != nil {
				if curOffset == 0 {
					return nil, 0, code, false
				}
				break
			}
			if curOffset == 0 || env.Total > reportedTotal {
				reportedTotal = env.Total
			}
			if len(env.TrajectorySummaries) == 0 {
				break
			}
			prevCount := len(collected)
			for cid, summary := range env.TrajectorySummaries {
				collected[cid] = summary
			}
			if len(collected) == prevCount {
				// No new cascade IDs added on this page — stop to prevent infinite pagination loop.
				break
			}
			if !env.HasMore {
				break
			}
			nextOffset := env.NextOffset
			if nextOffset <= curOffset {
				nextOffset = curOffset + len(env.TrajectorySummaries)
			}
			curOffset = nextOffset
		}
		return collected, reportedTotal, http.StatusOK, true
	}

	remoteNodes := h.filteredRemoteNodes()
	includeLocal := h.includeLocalInAggregation()
	if targetNodeFilter != "" && !strings.EqualFold(targetNodeFilter, h.localNodeDisplayName()) {
		includeLocal = false
	}
	results := make([]archivedSourceResult, 0, len(remoteNodes)+1)
	var mu sync.Mutex
	var wg sync.WaitGroup

	if includeLocal && local != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			summaries, total, _, ok := fetchPaged(func(pageLimit, pageOffset int) (int, []byte, error) {
				req := cloneLocalRequest(r, nil)
				req.Header.Del("If-None-Match")
				req.Header.Del("If-Modified-Since")
				u := *req.URL
				u.RawQuery = buildFanQuery(pageLimit, pageOffset)
				req.URL = &u
				rec := httptest.NewRecorder()
				local.ServeHTTP(rec, req)
				return rec.Code, rec.Body.Bytes(), nil
			})
			if ok {
				mu.Lock()
				results = append(results, archivedSourceResult{
					nodeID:    LocalNodeID,
					nodeName:  h.localNodeDisplayName(),
					summaries: summaries,
					total:     total,
				})
				mu.Unlock()
			}
		}()
	}

	for _, n := range remoteNodes {
		if targetNodeFilter != "" && !strings.EqualFold(targetNodeFilter, strings.TrimSpace(n.Name)) {
			continue
		}
		wg.Add(1)
		go func(node NodeConfig) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(r.Context(), h.listTimeout)
			defer cancel()
			summaries, total, code, ok := fetchPaged(func(pageLimit, pageOffset int) (int, []byte, error) {
				c, _, body, reqErr := h.doNodeRequest(
					ctx, h.listClient, node, http.MethodGet,
					"/gateway/conversations/archived", buildFanQuery(pageLimit, pageOffset), nil, "",
				)
				return c, body, reqErr
			})
			if !ok && code == http.StatusNotFound {
				// Legacy remote node (<= v1.3.2) without /gateway/conversations/archived:
				// fall back to GetAllCascadeTrajectories and filter archived sessions locally.
				c, _, respBody, reqErr := h.doNodeRequest(
					ctx, h.listClient, node, http.MethodPost,
					"/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", "", []byte("{}"), "application/json",
				)
				if reqErr == nil && c == http.StatusOK {
					var env struct {
						TrajectorySummaries map[string]map[string]any `json:"trajectorySummaries"`
					}
					if json.Unmarshal(respBody, &env) == nil {
						legacyArchived := make(map[string]map[string]any)
						for cid, summary := range env.TrajectorySummaries {
							if summary == nil || !isHubSummaryArchived(summary) || isHubSummarySubagent(summary) {
								continue
							}
							if isSQ, _ := summary["isSideQuestion"].(bool); isSQ {
								continue
							}
							if !matchesHubArchivedFilters(cid, summary, searchQueryLower, unprefixedWSLower) {
								continue
							}
							sanitizeHubVisibleSummaryForClients(summary)
							legacyArchived[cid] = summary
						}
						summaries = legacyArchived
						total = len(legacyArchived)
						ok = true
					}
				}
			}
			if ok {
				mu.Lock()
				results = append(results, archivedSourceResult{
					nodeID:    node.ID,
					nodeName:  node.Name,
					summaries: summaries,
					total:     total,
				})
				mu.Unlock()
			}
		}(n)
	}

	wg.Wait()

	sort.Slice(results, func(i, j int) bool {
		ri, rj := h.aggregationNodeRank(results[i].nodeID), h.aggregationNodeRank(results[j].nodeID)
		if ri != rj {
			return ri < rj
		}
		return results[i].nodeID < results[j].nodeID
	})

	type mergedArchivedItem struct {
		id      string
		summary map[string]any
		sortTS  string
	}
	items := make([]mergedArchivedItem, 0, perNodeLimit)
	totalAcrossNodes := 0
	seen := make(map[string]bool)
	activeNodes := h.activeNodeSetSnapshot()
	prefixNode := make(map[string]bool, len(results))
	for _, res := range results {
		prefixNode[res.nodeID] = h.shouldPrefixNode(res.nodeID)
	}
	h.indexMu.Lock()
	for _, res := range results {
		totalAcrossNodes += res.total
		shouldPrefix := prefixNode[res.nodeID]
		for cid, summary := range res.summaries {
			if summary == nil || seen[cid] {
				continue
			}
			if !h.indexCascadeLocked(cid, res.nodeID, activeNodes) {
				continue
			}
			seen[cid] = true
			if shouldPrefix {
				curWS, _ := summary["workspaceName"].(string)
				summary["workspaceName"] = prefixWorkspaceWithNode(res.nodeName, curWS)
			}
			var ts string
			if sortByCreated {
				ts, _ = summary["createdTime"].(string)
				if ts == "" {
					ts, _ = summary["lastModifiedTime"].(string)
				}
			} else {
				ts, _ = summary["lastModifiedTime"].(string)
				if ts == "" {
					ts, _ = summary["createdTime"].(string)
				}
			}
			items = append(items, mergedArchivedItem{id: cid, summary: summary, sortTS: ts})
		}
	}
	h.indexMu.Unlock()
	if len(seen) > 0 {
		h.probeMu.Lock()
		if len(h.probeNeg) > 0 {
			for cid := range seen {
				delete(h.probeNeg, strings.TrimSpace(cid))
			}
		}
		h.probeMu.Unlock()
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].sortTS != items[j].sortTS {
			return items[i].sortTS > items[j].sortTS
		}
		return items[i].id < items[j].id
	})

	start := offset
	if start > len(items) {
		start = len(items)
	}
	end := start + limit
	if end > len(items) {
		end = len(items)
	}
	pageSummaries := make(map[string]map[string]any, end-start)
	orderedIDs := make([]string, 0, end-start)
	for _, item := range items[start:end] {
		pageSummaries[item.id] = item.summary
		orderedIDs = append(orderedIDs, item.id)
	}

	respBytes, err := json.Marshal(map[string]any{
		"trajectorySummaries": pageSummaries,
		"orderedIds":          orderedIDs,
		"total":               totalAcrossNodes,
		"offset":              offset,
		"limit":               limit,
		"hasMore":             end < totalAcrossNodes && len(orderedIDs) > 0,
		"nextOffset":          offset + len(orderedIDs),
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", strconv.Itoa(len(respBytes)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(respBytes)
}

func prefixWorkspaceWithNode(nodeName, wsName string) string {
	nodeName = strings.TrimSpace(nodeName)
	wsName = strings.TrimSpace(wsName)
	if nodeName == "" {
		return wsName
	}
	prefix := "[" + nodeName + "] "
	if strings.HasPrefix(wsName, prefix) {
		return wsName
	}
	if wsName == "" || strings.EqualFold(wsName, "Chat") {
		return prefix + "Chat"
	}
	return prefix + wsName
}
