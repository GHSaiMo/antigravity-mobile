package proxy

import (
	"antigravity-mobile/internal/cockpit"
	"encoding/json"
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
)

type subagentLiveUsageEntry struct {
	usage      *cockpit.ConversationSessionUsage
	at         time.Time
	nextOffset int
	steps      []sessionStepUsage
}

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
	subagentLinksMu.Lock()
	if status == "CASCADE_RUN_STATUS_RUNNING" || status == subagentStatusRunning {
		runningSubagentSet[childID] = time.Now()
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
	for _, agDir := range antigravityHomeCandidates() {
		membersPath := filepath.Join(agDir, "brain", coordID, ".system_generated", "swarm", "members.json")
		data, err := os.ReadFile(membersPath)
		if err != nil {
			continue
		}
		var raw struct {
			Members map[string]struct {
				ConversationID string `json:"conversation_id"`
			} `json:"members"`
		}
		if json.Unmarshal(data, &raw) != nil || len(raw.Members) == 0 {
			continue
		}
		out := make([]string, 0, len(raw.Members))
		for _, m := range raw.Members {
			cid := strings.TrimSpace(m.ConversationID)
			if cid != "" && cid != coordID && cascadeIDRe.MatchString(cid) {
				out = append(out, cid)
			}
		}
		return out
	}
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
	if port <= 0 || subID == "" {
		return nil
	}
	ttl := subagentIdleCacheTTL
	if isSubagentMarkedRunning(subID) {
		ttl = subagentActiveCacheTTL
	}

	reqOffset := 0
	var prevSteps []sessionStepUsage
	subagentLiveUsageMu.Lock()
	if ent, ok := subagentLiveUsageCache[subID]; ok {
		if time.Since(ent.at) < ttl {
			cached := ent.usage
			subagentLiveUsageMu.Unlock()
			return cached
		}
		reqOffset = ent.nextOffset
		prevSteps = ent.steps
	}
	subagentLiveUsageMu.Unlock()

	doQuery := func(offset int) (*ContextMeterItem, generatorMetaSummary, bool) {
		buf := GetSmallBuffer()
		defer PutSmallBuffer(buf)
		buf.WriteString(`{"cascadeId":`)
		buf.WriteString(strconv.Quote(subID))
		buf.WriteString(`,"generatorMetadataOffset":`)
		buf.WriteString(strconv.Itoa(offset))
		buf.WriteString(`,"includeMessages":false}`)

		url := fmt.Sprintf("https://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/GetCascadeTrajectoryGeneratorMetadata", port)
		req, err := http.NewRequest(http.MethodPost, url, buf)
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

	var resolved *cockpit.ConversationSessionUsage
	var mergedSteps []sessionStepUsage
	nextOffset := reqOffset
	if ok && item != nil {
		if strings.TrimSpace(item.ModelName) == "" {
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
		at:         time.Now(),
		nextOffset: nextOffset,
		steps:      mergedSteps,
	}
	subagentLiveUsageMu.Unlock()
	return resolved
}

func (p *Proxy) resolveSingleSubagentUsage(subID string, port int, token string, fallbackModel string) *cockpit.ConversationSessionUsage {
	var localUsage *cockpit.ConversationSessionUsage
	if resolveSubagentSessionUsage != nil {
		localUsage = resolveSubagentSessionUsage(subID, fallbackModel)
	}
	// Completed subagent already persisted in local SQLite -> 0 upstream RPCs needed.
	if localUsage != nil && localUsage.Steps > 0 && !isSubagentMarkedRunning(subID) {
		return localUsage
	}
	liveUsage := p.fetchSubagentLiveUsage(subID, port, token, fallbackModel)
	if liveUsage == nil {
		return localUsage
	}
	if localUsage == nil {
		return liveUsage
	}
	liveTotal := liveUsage.InputTokens + liveUsage.OutputTokens + liveUsage.CacheReadTokens
	localTotal := localUsage.InputTokens + localUsage.OutputTokens + localUsage.CacheReadTokens
	if liveUsage.Steps > localUsage.Steps || liveTotal > localTotal {
		return liveUsage
	}
	return localUsage
}

func (p *Proxy) overlaySubagentSessionUsage(cascadeID string, port int, token string, base *ContextMeterItem) *ContextMeterItem {
	if base == nil || cascadeID == "" {
		return base
	}
	descendants := collectDescendantSubagentIDs(cascadeID)
	if len(descendants) == 0 {
		return base
	}

	fallbackModel := strings.TrimSpace(base.ModelName)
	var subSteps int
	var subInp, subOut, subCache, subThink int64
	var subCost float64
	activeCount := len(descendants)

	for _, subID := range descendants {
		u := p.resolveSingleSubagentUsage(subID, port, token, fallbackModel)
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

	return &cp
}
