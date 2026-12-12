package proxy

import (
	"antigravity-mobile/internal/cockpit"
	"bytes"
	"context"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	lookupDirectSubagentChildren = cockpit.LookupDirectSubagentChildren
	resolveSubagentSessionUsage  = cockpit.ResolveConversationSessionUsageWithFallbackModel

	subagentLinksMu       sync.RWMutex
	subagentLinksByParent = make(map[string]map[string]struct{})
	runningSubagentSet    = make(map[string]time.Time)

	subagentLiveUsageMu    sync.Mutex
	subagentLiveUsageCache = make(map[string]subagentLiveUsageEntry)

	subagentLiveModelMu    sync.Mutex
	subagentLiveModelCache = make(map[string]subagentLiveModelEntry)

	// Cached overlaid ContextMeterItem per parent cascade + async singleflight refresh deduplication (#9.3).
	subagentOverlayMu       sync.RWMutex
	subagentOverlayCache    = make(map[string]subagentOverlayCacheEntry)
	subagentOverlayInFlight = make(map[string]bool)

	// Short negative stat cache for directSwarmMemberConversationIDs to avoid repeated disk stats on non-swarms.
	directSwarmMissMu    sync.RWMutex
	directSwarmMissCache = make(map[string]time.Time)
)

type subagentOverlayCacheEntry struct {
	keySig     uint64
	item       ContextMeterItem
	cachedAt   time.Time
	hasRunning bool
}

const (
	maxSubagentOverlayCacheEntries = 256
	subagentUsageRefreshWorkers    = 4
	subagentUsageRefreshBudget     = 500 * time.Millisecond
	directSwarmMissTTL             = 2 * time.Second
	maxDirectSwarmMissEntries      = 1024
)

type subagentLiveUsageEntry struct {
	usage      *cockpit.ConversationSessionUsage
	modelName  string
	at         time.Time
	nextOffset int
	steps      []sessionStepUsage
}

type subagentLiveModelEntry struct {
	model string
	at    time.Time
}

const (
	maxSubagentLiveModelRPCProbes    = 4
	subagentLiveModelActiveTTL       = 3 * time.Second
	subagentLiveModelIdleTTL         = 30 * time.Second
	subagentLiveModelRPCTimeout      = 600 * time.Millisecond
)

const (
	maxSubagentLinkParents     = 4096
	maxSubagentTreeDepth       = 8
	maxSubagentTreeDescendants = 64
	subagentRunningTTL         = 45 * time.Second
	subagentActiveCacheTTL     = 2500 * time.Millisecond
	subagentIdleCacheTTL       = 15 * time.Second
)

// ClearSubagentTokenCaches resets in-memory subagent hierarchy and live usage caches (used in tests).
func ClearSubagentTokenCaches() {
	subagentLinksMu.Lock()
	subagentLinksByParent = make(map[string]map[string]struct{})
	runningSubagentSet = make(map[string]time.Time)
	subagentLinksMu.Unlock()

	subagentLiveUsageMu.Lock()
	subagentLiveUsageCache = make(map[string]subagentLiveUsageEntry)
	subagentLiveUsageMu.Unlock()

	subagentLiveModelMu.Lock()
	subagentLiveModelCache = make(map[string]subagentLiveModelEntry)
	subagentLiveModelMu.Unlock()

	subagentOverlayMu.Lock()
	subagentOverlayCache = make(map[string]subagentOverlayCacheEntry)
	subagentOverlayInFlight = make(map[string]bool)
	subagentOverlayMu.Unlock()

	directSwarmMissMu.Lock()
	directSwarmMissCache = make(map[string]time.Time)
	directSwarmMissMu.Unlock()
}

func registerSubagentLink(parentID, childID string) {
	parentID = strings.TrimSpace(parentID)
	childID = strings.TrimSpace(childID)
	if parentID == "" || childID == "" || parentID == childID {
		return
	}
	subagentLinksMu.Lock()
	defer subagentLinksMu.Unlock()
	if len(subagentLinksByParent) >= maxSubagentLinkParents {
		subagentLinksByParent = make(map[string]map[string]struct{})
	}
	children, ok := subagentLinksByParent[parentID]
	if !ok {
		children = make(map[string]struct{})
		subagentLinksByParent[parentID] = children
	}
	children[childID] = struct{}{}
}

func noteSubagentRunStatus(childID, status string) {
	childID = strings.TrimSpace(childID)
	if childID == "" {
		return
	}
	now := time.Now()
	subagentLinksMu.Lock()
	if status == "CASCADE_RUN_STATUS_RUNNING" || status == subagentStatusRunning {
		if len(runningSubagentSet) >= 256 {
			for k, ts := range runningSubagentSet {
				if now.Sub(ts) >= subagentRunningTTL {
					delete(runningSubagentSet, k)
				}
			}
			if len(runningSubagentSet) >= 1024 {
				runningSubagentSet = make(map[string]time.Time)
			}
		}
		runningSubagentSet[childID] = now
	} else {
		delete(runningSubagentSet, childID)
	}
	subagentLinksMu.Unlock()
}

func isSubagentMarkedRunning(childID string) bool {
	subagentLinksMu.RLock()
	ts, ok := runningSubagentSet[childID]
	subagentLinksMu.RUnlock()
	if !ok {
		return false
	}
	return time.Since(ts) < subagentRunningTTL
}

func clearSubagentLinksForCascade(cascadeID string) {
	cascadeID = strings.TrimSpace(cascadeID)
	if cascadeID == "" {
		return
	}
	subagentLinksMu.Lock()
	delete(runningSubagentSet, cascadeID)
	delete(subagentLinksByParent, cascadeID)
	for pid, children := range subagentLinksByParent {
		if _, ok := children[cascadeID]; ok {
			delete(children, cascadeID)
			if len(children) == 0 {
				delete(subagentLinksByParent, pid)
			}
		}
	}
	subagentLinksMu.Unlock()
}

func registerTrajectorySubagentLinks(cascadeID, parentID string, subagents []SubagentItem, msgs []CascadeMessageItem) {
	if parentID != "" && cascadeID != "" {
		registerSubagentLink(parentID, cascadeID)
	}
	if cascadeID == "" {
		return
	}
	for _, sa := range subagents {
		if sa.ConversationID != "" {
			registerSubagentLink(cascadeID, sa.ConversationID)
			if sa.Status != "" {
				noteSubagentRunStatus(sa.ConversationID, sa.Status)
			}
		}
	}
	for _, m := range msgs {
		if m.Subagent != nil && m.Subagent.ConversationID != "" {
			registerSubagentLink(cascadeID, m.Subagent.ConversationID)
			if m.Subagent.Status != "" {
				noteSubagentRunStatus(m.Subagent.ConversationID, m.Subagent.Status)
			}
		}
		if m.Workflow != nil {
			for _, ph := range m.Workflow.Phases {
				for _, sa := range ph.Subagents {
					if sa.ConversationID != "" {
						registerSubagentLink(cascadeID, sa.ConversationID)
						if sa.Status != "" {
							noteSubagentRunStatus(sa.ConversationID, sa.Status)
						}
					}
				}
			}
		}
	}
}

func snapshotSubagentLinks() map[string][]string {
	subagentLinksMu.RLock()
	defer subagentLinksMu.RUnlock()
	if len(subagentLinksByParent) == 0 {
		return nil
	}
	out := make(map[string][]string, len(subagentLinksByParent))
	for pid, set := range subagentLinksByParent {
		if len(set) == 0 {
			continue
		}
		list := make([]string, 0, len(set))
		for cid := range set {
			list = append(list, cid)
		}
		out[pid] = list
	}
	return out
}

func registeredDirectSubagentChildren(parentID string) []string {
	subagentLinksMu.RLock()
	children := subagentLinksByParent[parentID]
	if len(children) == 0 {
		subagentLinksMu.RUnlock()
		return nil
	}
	out := make([]string, 0, len(children))
	for cid := range children {
		out = append(out, cid)
	}
	subagentLinksMu.RUnlock()
	return out
}

func directSwarmMemberConversationIDs(coordID string) []string {
	if coordID == "" || !cascadeIDRe.MatchString(coordID) {
		return nil
	}
	now := time.Now()
	directSwarmMissMu.RLock()
	if missedAt, ok := directSwarmMissCache[coordID]; ok && now.Sub(missedAt) < directSwarmMissTTL {
		directSwarmMissMu.RUnlock()
		return nil
	}
	directSwarmMissMu.RUnlock()

	for _, agDir := range antigravityHomeCandidates() {
		brainBase := filepath.Join(agDir, "brain")
		membersPath := filepath.Join(brainBase, coordID, ".system_generated", "swarm", "members.json")
		fi, err := os.Stat(membersPath)
		if err != nil || fi.IsDir() {
			continue
		}
		members, err := loadCachedSwarmMembers(brainBase+"\x00"+coordID, membersPath, fi)
		if err != nil || len(members) == 0 {
			continue
		}
		out := make([]string, 0, len(members))
		for _, m := range members {
			cid := strings.TrimSpace(m.ConversationID)
			if cid != "" && cid != coordID && cascadeIDRe.MatchString(cid) {
				out = append(out, cid)
			}
		}
		return out
	}

	directSwarmMissMu.Lock()
	if len(directSwarmMissCache) >= maxDirectSwarmMissEntries {
		directSwarmMissCache = make(map[string]time.Time)
	}
	directSwarmMissCache[coordID] = now
	directSwarmMissMu.Unlock()
	return nil
}

func collectDescendantSubagentIDs(rootID string) []string {
	rootID = strings.TrimSpace(rootID)
	if rootID == "" {
		return nil
	}
	visited := map[string]bool{rootID: true}
	frontier := []string{rootID}
	var descendants []string

	for depth := 0; depth < maxSubagentTreeDepth && len(frontier) > 0 && len(descendants) < maxSubagentTreeDescendants; depth++ {
		var nextFrontier []string
		for _, cur := range frontier {
			var direct []string
			direct = append(direct, registeredDirectSubagentChildren(cur)...)
			if lookupDirectSubagentChildren != nil {
				direct = append(direct, lookupDirectSubagentChildren(cur)...)
			}
			direct = append(direct, directSwarmMemberConversationIDs(cur)...)

			for _, cid := range direct {
				cid = strings.TrimSpace(cid)
				if cid == "" || visited[cid] || IsDeletedCascade(cid) {
					continue
				}
				visited[cid] = true
				descendants = append(descendants, cid)
				nextFrontier = append(nextFrontier, cid)
				if len(descendants) >= maxSubagentTreeDescendants {
					break
				}
			}
			if len(descendants) >= maxSubagentTreeDescendants {
				break
			}
		}
		frontier = nextFrontier
	}

	if len(descendants) > 1 {
		sort.Strings(descendants)
	}
	return descendants
}

func (p *Proxy) fetchSubagentLiveUsage(subID string, port int, token string, fallbackModel string) *cockpit.ConversationSessionUsage {
	return p.fetchSubagentLiveUsageCtx(context.Background(), subID, port, token, fallbackModel)
}

func (p *Proxy) fetchSubagentLiveUsageCtx(ctx context.Context, subID string, port int, token string, fallbackModel string) *cockpit.ConversationSessionUsage {
	if port <= 0 || subID == "" {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Err() != nil {
		subagentLiveUsageMu.Lock()
		cached := subagentLiveUsageCache[subID].usage
		subagentLiveUsageMu.Unlock()
		return cached
	}
	ttl := subagentIdleCacheTTL
	if isSubagentMarkedRunning(subID) {
		ttl = subagentActiveCacheTTL
	}

	reqOffset := 0
	var prevSteps []sessionStepUsage
	var prevUsage *cockpit.ConversationSessionUsage
	subagentLiveUsageMu.Lock()
	if ent, ok := subagentLiveUsageCache[subID]; ok {
		if time.Since(ent.at) < ttl {
			cached := ent.usage
			subagentLiveUsageMu.Unlock()
			return cached
		}
		reqOffset = ent.nextOffset
		prevSteps = ent.steps
		prevUsage = ent.usage
	}
	subagentLiveUsageMu.Unlock()

	doQuery := func(offset int) (*ContextMeterItem, generatorMetaSummary, bool) {
		if ctx.Err() != nil {
			return nil, generatorMetaSummary{}, false
		}
		buf := GetSmallBuffer()
		buf.WriteString(`{"cascadeId":`)
		buf.WriteString(strconv.Quote(subID))
		buf.WriteString(`,"generatorMetadataOffset":`)
		buf.WriteString(strconv.Itoa(offset))
		buf.WriteString(`,"includeMessages":false}`)
		payload := append([]byte(nil), buf.Bytes()...)
		PutSmallBuffer(buf)

		url := fmt.Sprintf("https://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/GetCascadeTrajectoryGeneratorMetadata", port)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
		if err != nil {
			return nil, generatorMetaSummary{}, false
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Connect-Protocol-Version", "1")
		if token != "" {
			req.Header.Set("x-codeium-csrf-token", token)
		}
		client := p.shortClient
		if client == nil {
			client = p.mediumClient
		}
		if client == nil {
			return nil, generatorMetaSummary{}, false
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, generatorMetaSummary{}, false
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			drainResponseBody(resp.Body)
			return nil, generatorMetaSummary{}, false
		}
		it, sum := parseGeneratorMetadataDetailedWithOffset(resp.Body, offset)
		return it, sum, true
	}

	item, sum, ok := doQuery(reqOffset)
	if reqOffset > 0 && (!ok || item == nil || (!sum.hasMetrics && len(prevSteps) > 0)) {
		reqOffset = 0
		item, sum, ok = doQuery(0)
	}
	if !ok {
		// Transient timeout or non-200 error: preserve previously cached usage/model instead of zeroing it.
		return prevUsage
	}

	var resolved *cockpit.ConversationSessionUsage
	var liveModelName string
	var mergedSteps []sessionStepUsage
	nextOffset := reqOffset
	if ok && item != nil {
		liveModelName = strings.TrimSpace(item.ModelName)
		if liveModelName == "" {
			item.ModelName = fallbackModel
		}
		mergedSteps = mergeSessionStepUsages(prevSteps, reqOffset, sum.stepUsages)
		applySessionUsageTotals(item, mergedSteps)
		if item.SessionSteps > 0 || item.SessionTotalTokens > 0 {
			resolved = &cockpit.ConversationSessionUsage{
				InputTokens:      item.SessionInputTokens,
				OutputTokens:     item.SessionOutputTokens,
				CacheReadTokens:  item.SessionCacheReadTokens,
				ThinkingTokens:   item.SessionThinkingTokens,
				Steps:            item.SessionSteps,
				CacheHitRate:     item.SessionCacheHitRate,
				EstimatedCostUSD: item.SessionCostUSD,
			}
		}
		totalCount := reqOffset + sum.count
		if totalCount > 5 {
			nextOffset = totalCount - 5
		} else {
			nextOffset = 0
		}
	}

	subagentLiveUsageMu.Lock()
	if len(subagentLiveUsageCache) >= 2048 {
		subagentLiveUsageCache = make(map[string]subagentLiveUsageEntry)
	}
	subagentLiveUsageCache[subID] = subagentLiveUsageEntry{
		usage:      resolved,
		modelName:  liveModelName,
		at:         time.Now(),
		nextOffset: nextOffset,
		steps:      mergedSteps,
	}
	subagentLiveUsageMu.Unlock()
	if liveModelName != "" {
		subagentLiveModelMu.Lock()
		if len(subagentLiveModelCache) >= 1024 {
			subagentLiveModelCache = make(map[string]subagentLiveModelEntry)
		}
		subagentLiveModelCache[subID] = subagentLiveModelEntry{model: liveModelName, at: time.Now()}
		subagentLiveModelMu.Unlock()
	}
	return resolved
}

// peekSubagentLiveModel returns any already-cached live RPC runtime model for subID without
// issuing network calls. Used by stream signatures and pure snapshot helpers.
func peekSubagentLiveModel(subID string) string {
	subID = strings.TrimSpace(subID)
	if subID == "" {
		return ""
	}
	subagentLiveModelMu.Lock()
	if ent, ok := subagentLiveModelCache[subID]; ok && ent.model != "" {
		m := ent.model
		subagentLiveModelMu.Unlock()
		return m
	}
	subagentLiveModelMu.Unlock()

	subagentLiveUsageMu.Lock()
	if ent, ok := subagentLiveUsageCache[subID]; ok && ent.modelName != "" {
		m := ent.modelName
		subagentLiveUsageMu.Unlock()
		return m
	}
	subagentLiveUsageMu.Unlock()
	return ""
}

// resolveSubagentRuntimeModelLive resolves the actual LLM model running a subagent conversation:
//  1. Fast pure-Go SQLite + WAL gen_metadata lookup (zero RPCs);
//  2. Cached live generator metadata from recent usage/model probes;
//  3. Bounded live GetCascadeTrajectoryGeneratorMetadata RPC fallback when SQLite has not flushed yet.
func (p *Proxy) resolveSubagentRuntimeModelLive(subID string, isRunning bool, allowRPC bool, rpcBudget *int) string {
	subID = strings.TrimSpace(subID)
	if subID == "" {
		return ""
	}
	if m := strings.TrimSpace(resolveSubagentRuntimeModel(subID)); m != "" {
		return m
	}

	ttl := subagentLiveModelIdleTTL
	if isRunning || isSubagentMarkedRunning(subID) {
		ttl = subagentLiveModelActiveTTL
	}

	var staleModel string
	subagentLiveModelMu.Lock()
	if ent, ok := subagentLiveModelCache[subID]; ok {
		if time.Since(ent.at) < ttl {
			m := ent.model
			subagentLiveModelMu.Unlock()
			return m
		}
		staleModel = ent.model
	}
	subagentLiveModelMu.Unlock()

	subagentLiveUsageMu.Lock()
	if ent, ok := subagentLiveUsageCache[subID]; ok && ent.modelName != "" {
		if time.Since(ent.at) < ttl {
			m := ent.modelName
			subagentLiveUsageMu.Unlock()
			return m
		}
		if staleModel == "" {
			staleModel = ent.modelName
		}
	}
	subagentLiveUsageMu.Unlock()

	if !allowRPC || p == nil {
		return staleModel
	}
	if rpcBudget != nil && *rpcBudget <= 0 {
		return staleModel
	}
	port, token := p.ActiveUpstream()
	if port <= 0 {
		return staleModel
	}
	client := p.shortClient
	if client == nil {
		client = p.mediumClient
	}
	if client == nil {
		return staleModel
	}
	if rpcBudget != nil {
		*rpcBudget--
	}

	buf := GetSmallBuffer()
	buf.WriteString(`{"cascadeId":`)
	buf.WriteString(strconv.Quote(subID))
	buf.WriteString(`,"generatorMetadataOffset":0,"includeMessages":false}`)
	payload := append([]byte(nil), buf.Bytes()...)
	PutSmallBuffer(buf)

	ctx, cancel := context.WithTimeout(context.Background(), subagentLiveModelRPCTimeout)
	defer cancel()
	url := fmt.Sprintf("https://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/GetCascadeTrajectoryGeneratorMetadata", port)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return staleModel
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return staleModel
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		drainResponseBody(resp.Body)
		return staleModel
	}
	resolved := ""
	if item, _ := parseGeneratorMetadataDetailedWithOffset(resp.Body, 0); item != nil {
		resolved = strings.TrimSpace(item.ModelName)
	}
	if resolved == "" && staleModel != "" {
		resolved = staleModel
	}

	subagentLiveModelMu.Lock()
	if len(subagentLiveModelCache) >= 1024 {
		subagentLiveModelCache = make(map[string]subagentLiveModelEntry)
	}
	subagentLiveModelCache[subID] = subagentLiveModelEntry{
		model: resolved,
		at:    time.Now(),
	}
	subagentLiveModelMu.Unlock()
	return resolved
}

func (p *Proxy) resolveSingleSubagentUsageCtx(ctx context.Context, subID string, port int, token string, fallbackModel string, allowLiveRPC bool) (*cockpit.ConversationSessionUsage, bool) {
	var localUsage *cockpit.ConversationSessionUsage
	if resolveSubagentSessionUsage != nil {
		localUsage = resolveSubagentSessionUsage(subID, fallbackModel)
	}
	running := isSubagentMarkedRunning(subID)
	// Completed subagent already persisted in local SQLite -> 0 upstream RPCs needed.
	if localUsage != nil && localUsage.Steps > 0 && !running {
		return localUsage, false
	}
	ttl := subagentIdleCacheTTL
	if running {
		ttl = subagentActiveCacheTTL
	}
	var cachedLive *cockpit.ConversationSessionUsage
	needsRefresh := port > 0
	subagentLiveUsageMu.Lock()
	if ent, ok := subagentLiveUsageCache[subID]; ok {
		cachedLive = ent.usage
		if time.Since(ent.at) < ttl {
			needsRefresh = false
		}
	}
	subagentLiveUsageMu.Unlock()

	liveUsage := cachedLive
	if needsRefresh && allowLiveRPC {
		liveUsage = p.fetchSubagentLiveUsageCtx(ctx, subID, port, token, fallbackModel)
		needsRefresh = false
	}

	if liveUsage == nil {
		return localUsage, needsRefresh
	}
	if localUsage == nil {
		return liveUsage, needsRefresh
	}
	liveTotal := liveUsage.InputTokens + liveUsage.OutputTokens + liveUsage.CacheReadTokens
	localTotal := localUsage.InputTokens + localUsage.OutputTokens + localUsage.CacheReadTokens
	if liveUsage.Steps > localUsage.Steps || liveTotal > localTotal {
		return liveUsage, needsRefresh
	}
	return localUsage, needsRefresh
}

func computeSubagentOverlayKeySig(port int, base *ContextMeterItem, descendants []string) uint64 {
	h := newFNV64()
	h.num(port)
	h.i64(base.UsedTokens)
	h.i64(base.MaxTokens)
	h.num(base.SessionSteps)
	h.i64(base.SessionInputTokens)
	h.i64(base.SessionOutputTokens)
	h.i64(base.SessionCacheReadTokens)
	h.i64(base.SessionThinkingTokens)
	h.i64(base.SessionTotalTokens)
	h.str(base.ModelName)
	h.str(base.LastActivityAt)
	h.num(len(descendants))
	for _, id := range descendants {
		h.str(id)
	}
	return uint64(h)
}

func (p *Proxy) refreshSubagentUsagesParallel(
	ctx context.Context,
	subIDs []string,
	port int,
	token string,
	fallbackModel string,
) {
	if len(subIDs) == 0 || port <= 0 {
		return
	}
	workers := subagentUsageRefreshWorkers
	if workers > len(subIDs) {
		workers = len(subIDs)
	}
	workCh := make(chan string, len(subIDs))
	for _, id := range subIDs {
		workCh <- id
	}
	close(workCh)

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		safeGo("subagent.usageRefreshWorker", func() {
			defer wg.Done()
			for subID := range workCh {
				if ctx.Err() != nil {
					return
				}
				_ = p.fetchSubagentLiveUsageCtx(ctx, subID, port, token, fallbackModel)
			}
		})
	}
	wg.Wait()
}

func (p *Proxy) scheduleAsyncSubagentOverlayRefresh(
	cascadeID string,
	staleSubIDs []string,
	port int,
	token string,
	fallbackModel string,
) {
	if p == nil || cascadeID == "" || len(staleSubIDs) == 0 || port <= 0 {
		return
	}
	subagentOverlayMu.Lock()
	if subagentOverlayInFlight[cascadeID] {
		subagentOverlayMu.Unlock()
		return
	}
	subagentOverlayInFlight[cascadeID] = true
	subagentOverlayMu.Unlock()

	idsCopy := append([]string(nil), staleSubIDs...)
	safeGo("subagent.asyncOverlayRefresh", func() {
		defer func() {
			subagentOverlayMu.Lock()
			delete(subagentOverlayInFlight, cascadeID)
			delete(subagentOverlayCache, cascadeID)
			subagentOverlayMu.Unlock()
			p.notifyStreamTouch(cascadeID)
		}()
		ctx, cancel := context.WithTimeout(context.Background(), subagentUsageRefreshBudget)
		defer cancel()
		p.refreshSubagentUsagesParallel(ctx, idsCopy, port, token, fallbackModel)
	})
}

func (p *Proxy) overlaySubagentSessionUsage(cascadeID string, port int, token string, base *ContextMeterItem) *ContextMeterItem {
	if base == nil || cascadeID == "" {
		return base
	}
	descendants := collectDescendantSubagentIDs(cascadeID)
	if len(descendants) == 0 {
		return base
	}

	anyRunning := false
	for _, subID := range descendants {
		if isSubagentMarkedRunning(subID) {
			anyRunning = true
			break
		}
	}
	overlayTTL := subagentIdleCacheTTL
	if anyRunning {
		overlayTTL = subagentActiveCacheTTL
	}
	keySig := computeSubagentOverlayKeySig(port, base, descendants)

	now := time.Now()
	var hasPrevOverlay bool
	subagentOverlayMu.RLock()
	if ent, ok := subagentOverlayCache[cascadeID]; ok {
		hasPrevOverlay = true
		if ent.keySig == keySig && now.Sub(ent.cachedAt) < overlayTTL {
			cp := ent.item
			subagentOverlayMu.RUnlock()
			return &cp
		}
	}
	subagentOverlayMu.RUnlock()

	fallbackModel := strings.TrimSpace(base.ModelName)
	var subSteps int
	var subInp, subOut, subCache, subThink int64
	var subCost float64
	activeCount := len(descendants)

	// Pass 1: zero-blocking local SQLite + warm subagentLiveUsageCache lookup.
	usages := make([]*cockpit.ConversationSessionUsage, len(descendants))
	var staleRPCIDs []string
	for i, subID := range descendants {
		u, needsRPC := p.resolveSingleSubagentUsageCtx(context.Background(), subID, port, token, fallbackModel, false)
		usages[i] = u
		if needsRPC {
			staleRPCIDs = append(staleRPCIDs, subID)
		}
	}

	if len(staleRPCIDs) > 0 && port > 0 {
		if hasPrevOverlay {
			// Hot path: never block the stream loop on live subagent RPCs when we already have
			// warm cached data; refresh stale subagents asynchronously with singleflight + concurrency 4.
			p.scheduleAsyncSubagentOverlayRefresh(cascadeID, staleRPCIDs, port, token, fallbackModel)
		} else {
			// Cold path: bounded parallel fetch (concurrency 4, 500ms budget) so first paint is fast and bounded.
			ctx, cancel := context.WithTimeout(context.Background(), subagentUsageRefreshBudget)
			p.refreshSubagentUsagesParallel(ctx, staleRPCIDs, port, token, fallbackModel)
			cancel()
			for i, subID := range descendants {
				u, _ := p.resolveSingleSubagentUsageCtx(context.Background(), subID, port, token, fallbackModel, false)
				usages[i] = u
			}
		}
	}

	for _, u := range usages {
		if u == nil {
			continue
		}
		subSteps += u.Steps
		subInp += u.InputTokens
		subOut += u.OutputTokens
		subCache += u.CacheReadTokens
		subThink += u.ThinkingTokens
		subCost += u.EstimatedCostUSD
	}

	subTotal := subInp + subOut + subCache
	if activeCount == 0 && subSteps == 0 && subTotal == 0 {
		return base
	}

	cp := *base
	mainSteps := cp.SessionSteps
	mainInp := cp.SessionInputTokens
	mainOut := cp.SessionOutputTokens
	mainCache := cp.SessionCacheReadTokens
	mainThink := cp.SessionThinkingTokens
	mainTotal := cp.SessionTotalTokens
	if mainTotal == 0 && (mainInp+mainOut+mainCache) > 0 {
		mainTotal = mainInp + mainOut + mainCache
	}
	mainCost := cp.SessionCostUSD

	cp.MainSessionSteps = mainSteps
	cp.MainSessionInputTokens = mainInp
	cp.MainSessionOutputTokens = mainOut
	cp.MainSessionCacheReadTokens = mainCache
	cp.MainSessionThinkingTokens = mainThink
	cp.MainSessionTotalTokens = mainTotal
	cp.MainSessionCostUSD = mainCost

	cp.SubagentCount = activeCount
	cp.SubagentSteps = subSteps
	cp.SubagentInputTokens = subInp
	cp.SubagentOutputTokens = subOut
	cp.SubagentCacheReadTokens = subCache
	cp.SubagentThinkingTokens = subThink
	cp.SubagentTotalTokens = subTotal
	cp.SubagentCostUSD = math.Round(subCost*10000) / 10000

	cp.SessionSteps = mainSteps + subSteps
	cp.SessionInputTokens = mainInp + subInp
	cp.SessionOutputTokens = mainOut + subOut
	cp.SessionCacheReadTokens = mainCache + subCache
	cp.SessionThinkingTokens = mainThink + subThink
	cp.SessionTotalTokens = mainTotal + subTotal
	cp.SessionCostUSD = math.Round((mainCost+subCost)*10000) / 10000

	if promptTotal := cp.SessionInputTokens + cp.SessionCacheReadTokens; promptTotal > 0 {
		rate := float64(cp.SessionCacheReadTokens) / float64(promptTotal) * 100.0
		rounded := float64(int(rate*10+0.5)) / 10
		cp.SessionCacheHitRate = &rounded
	} else {
		cp.SessionCacheHitRate = nil
	}

	subagentOverlayMu.Lock()
	if len(subagentOverlayCache) >= maxSubagentOverlayCacheEntries {
		for k, v := range subagentOverlayCache {
			ttl := subagentIdleCacheTTL
			if v.hasRunning {
				ttl = subagentActiveCacheTTL
			}
			if now.Sub(v.cachedAt) >= ttl {
				delete(subagentOverlayCache, k)
			}
		}
		if len(subagentOverlayCache) >= maxSubagentOverlayCacheEntries {
			evicted := 0
			for k := range subagentOverlayCache {
				delete(subagentOverlayCache, k)
				evicted++
				if evicted >= maxSubagentOverlayCacheEntries/2 {
					break
				}
			}
		}
	}
	subagentOverlayCache[cascadeID] = subagentOverlayCacheEntry{
		keySig:     keySig,
		item:       cp,
		cachedAt:   now,
		hasRunning: anyRunning,
	}
	subagentOverlayMu.Unlock()

	return &cp
}
