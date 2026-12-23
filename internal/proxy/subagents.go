package proxy

import (
	"antigravity-mobile/internal/cockpit"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// resolveSubagentRuntimeModel resolves the actual runtime model recorded for a child conversation.
// Replaceable in tests for deterministic verification without touching local conversation DBs.
var resolveSubagentRuntimeModel = cockpit.ResolveConversationRuntimeModel

// 子代理可见性。
//
// 父会话每次 invoke_subagent 会产生一个 CORTEX_STEP_TYPE_INVOKE_SUBAGENT 步骤：
//   - invokeSubagent.subagents[i]  描述第 i 个子代理（typeName / role / initialPrompt / modelTier）
//   - invokeSubagent.results[i]    给出它的 conversationId（子会话本身就是一个普通会话，可用 GetCascadeTrajectory 读取）
//
// 子代理的实时状态不在父会话里，要从会话列表快照（GetAllCascadeTrajectories）按 conversationId 取，
// 因此补全状态发生在推送/返回之前，而不是缓存的解析结果里。
// 关停用 ForceStopCascadeTree：它只停该会话及其下属，不会波及父会话。

const (
	stepTypeInvokeSubagent = "CORTEX_STEP_TYPE_INVOKE_SUBAGENT"

	subagentStatusRunning = "running"
	subagentStatusDone    = "done"
	subagentStatusGone    = "gone"

	subagentPromptMaxRunes = 600
)

// subagentsOfStep returns the subagents one INVOKE_SUBAGENT step dispatched, in order. Entries whose
// conversation id is not known yet (result not delivered) are skipped.
func subagentsOfStep(s TrajectoryStep, idx int) []SubagentItem {
	if s.Type != stepTypeInvokeSubagent || s.InvokeSubagent == nil {
		return nil
	}
	stepIdx := idx
	if s.Metadata.SourceTrajectoryStepInfo != nil && s.Metadata.SourceTrajectoryStepInfo.StepIndex > 0 {
		stepIdx = s.Metadata.SourceTrajectoryStepInfo.StepIndex
	}
	inv := s.InvokeSubagent
	var out []SubagentItem
	for i, res := range inv.Results {
		id := strings.TrimSpace(res.ConversationID)
		if id == "" {
			continue
		}
		item := SubagentItem{ConversationID: id, StepIndex: stepIdx}
		if i < len(inv.Subagents) {
			spec := inv.Subagents[i]
			item.TypeName = spec.TypeName
			item.Role = spec.Role
			item.ModelTier = spec.ModelTier
			item.Prompt = truncateRunes(spec.InitialPrompt, subagentPromptMaxRunes)
		}
		out = append(out, item)
	}
	return out
}

// buildSubagents lists the subagents a conversation dispatched, in dispatch order.
func (p *Proxy) buildSubagents(steps []TrajectoryStep) []SubagentItem {
	var out []SubagentItem
	for idx, s := range steps {
		out = append(out, subagentsOfStep(s, idx)...)
	}
	return out
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

// enrichSubagentMessages fills the live state (and resolved runtime model) of inline subagent
// cards and dynamic workflow subagent grids. It returns the input unchanged when there are none,
// and never mutates the (possibly cached) input messages.
func (p *Proxy) enrichSubagentMessages(msgs []CascadeMessageItem) []CascadeMessageItem {
	return p.enrichSubagentMessagesWithView(msgs, nil)
}

func (p *Proxy) enrichSubagentMessagesWithView(msgs []CascadeMessageItem, view *subagentFrameView) []CascadeMessageItem {
	var subIdxs []int
	var wfIdxs []int
	var ids []string
	for i, m := range msgs {
		if m.Subagent != nil {
			subIdxs = append(subIdxs, i)
			if m.Subagent.ConversationID != "" {
				ids = append(ids, m.Subagent.ConversationID)
			}
		}
		if m.Workflow != nil {
			hasWfSub := false
			for _, ph := range m.Workflow.Phases {
				for _, sa := range ph.Subagents {
					if sa.ConversationID != "" {
						ids = append(ids, sa.ConversationID)
						hasWfSub = true
					}
				}
			}
			if hasWfSub {
				wfIdxs = append(wfIdxs, i)
			}
		}
	}
	if len(subIdxs) == 0 && len(wfIdxs) == 0 {
		return msgs
	}
	var live map[string]subagentLive
	if view != nil {
		live = view.lookupIDs(ids)
	} else {
		live = p.liveSummaries(ids)
	}
	rpcBudget := maxSubagentLiveModelRPCProbes
	out := make([]CascadeMessageItem, len(msgs))
	copy(out, msgs)
	for _, i := range subIdxs {
		it := *msgs[i].Subagent
		p.applyLiveWithBudget(&it, live, &rpcBudget)
		out[i].Subagent = &it
	}
	for _, i := range wfIdxs {
		wfCopy := *msgs[i].Workflow
		phasesCopy := make([]WorkflowPhaseItem, len(wfCopy.Phases))
		for pIdx, ph := range wfCopy.Phases {
			phCopy := ph
			if len(ph.Subagents) > 0 {
				saCopy := make([]SubagentItem, len(ph.Subagents))
				for sIdx, sa := range ph.Subagents {
					if sa.ConversationID != "" {
						p.applyLiveWithBudget(&sa, live, &rpcBudget)
					}
					saCopy[sIdx] = sa
				}
				phCopy.Subagents = saCopy
			}
			phasesCopy[pIdx] = phCopy
		}
		wfCopy.Phases = phasesCopy
		out[i].Workflow = &wfCopy
	}
	return out
}

// subagentIdentity reports whether the trajectory itself is a subagent and, if so, its parent and role.
func subagentIdentity(raw *upstreamTrajectoryResp) (parentID, role string) {
	if raw == nil || raw.Trajectory.Metadata == nil {
		return "", ""
	}
	m := raw.Trajectory.Metadata
	parentID = strings.TrimSpace(m.ParentConversationID)
	if m.SubagentSpec != nil {
		role = m.SubagentSpec.Role
		if role == "" {
			role = m.SubagentSpec.TypeName
		}
	}
	return parentID, role
}

// resolveSubagentSessionModel picks the best human-readable runtime model for a subagent's own
// read-only conversation view (preferring live generator metadata over SQLite/step/config fallbacks).
func resolveSubagentSessionModel(cascadeID string, details *TrajectoryDetails) string {
	if details == nil || strings.TrimSpace(details.ParentConversation) == "" {
		return ""
	}
	if details.ContextMeter != nil {
		if m := strings.TrimSpace(details.ContextMeter.ModelName); m != "" {
			return m
		}
	}
	if m := strings.TrimSpace(resolveSubagentRuntimeModel(cascadeID)); m != "" {
		return m
	}
	if m := peekSubagentLiveModel(cascadeID); m != "" {
		return m
	}
	if m := strings.TrimSpace(details.SubagentModel); m != "" {
		return m
	}
	return strings.TrimSpace(details.ActiveModelName)
}

// subagentLive is the slice of a list-snapshot entry we need.
type subagentLive struct {
	Status             string
	StepCount          int
	WaitingSteps       int
	Title              string
	Parent             string
	Root               string
	RunningDescendants int
	DescendantSteps    int
}

// inspectSubagentDescendants walks the descendant tree of rootID using precomputed
// idx.childrenByParent (O(1) per node instead of O(N) full-map adjacency rebuilds),
// plus in-memory registered links, SQLite summary DB children, and cached swarm members.
func inspectSubagentDescendants(rootID string, idx *allTrajectoriesParsed) (runningCount int, totalSteps int) {
	if rootID == "" || idx == nil {
		return 0, 0
	}
	type node struct {
		id    string
		depth int
	}
	visited := map[string]bool{rootID: true}
	queue := []node{{id: rootID, depth: 0}}
	inspected := 0
	for len(queue) > 0 && inspected < 128 {
		cur := queue[0]
		queue = queue[1:]
		if cur.depth >= 16 {
			continue
		}
		var children []string
		if idx.childrenByParent != nil {
			children = append(children, idx.childrenByParent[cur.id]...)
		}
		if regKids := registeredDirectSubagentChildren(cur.id); len(regKids) > 0 {
			children = append(children, regKids...)
		}
		if dbChildren := lookupDirectSubagentChildren(cur.id); len(dbChildren) > 0 {
			for _, dc := range dbChildren {
				registerSubagentLink(cur.id, dc)
				children = append(children, dc)
			}
		}
		if swMembers := directSwarmMemberConversationIDs(cur.id); len(swMembers) > 0 {
			children = append(children, swMembers...)
		}
		for _, cid := range children {
			cid = strings.TrimSpace(cid)
			if cid == "" || visited[cid] || IsDeletedCascade(cid) {
				continue
			}
			visited[cid] = true
			inspected++
			if l, ok := idx.liveByID[cid]; ok {
				if l.Status == "CASCADE_RUN_STATUS_RUNNING" || l.Status == "CASCADE_RUN_STATUS_BUSY" || l.WaitingSteps > 0 {
					runningCount++
					totalSteps += l.StepCount
				}
			}
			queue = append(queue, node{id: cid, depth: cur.depth + 1})
		}
	}
	return runningCount, totalSteps
}

// subagentFrameView caches one fetched *allTrajectoriesParsed index and per-ID live summary
// resolutions for a single stream frame or HTTP request, preventing 3-4 redundant index fetches
// and descendant BFS traversals across subagentLiveSignature, enrichSubagents,
// hasRunningSubagentDescendant, and enrichSubagentMessages.
type subagentFrameView struct {
	p            *Proxy
	loaded       bool
	idx          *allTrajectoriesParsed
	liveCache    map[string]subagentLive
	missingCache map[string]bool
	hasDescCache map[string]bool
}

func (p *Proxy) newSubagentFrameView() *subagentFrameView {
	return &subagentFrameView{
		p:            p,
		liveCache:    make(map[string]subagentLive),
		missingCache: make(map[string]bool),
		hasDescCache: make(map[string]bool),
	}
}

func (p *Proxy) newWarmSubagentFrameView(port int, token string) *subagentFrameView {
	return &subagentFrameView{
		p:            p,
		loaded:       true,
		idx:          p.peekAllTrajectoriesIndex(port, token, 30*time.Second),
		liveCache:    make(map[string]subagentLive),
		missingCache: make(map[string]bool),
		hasDescCache: make(map[string]bool),
	}
}

func (v *subagentFrameView) ensureIndex() *allTrajectoriesParsed {
	if v == nil || v.p == nil {
		return nil
	}
	if v.loaded {
		return v.idx
	}
	v.loaded = true
	port, token := v.p.ActiveUpstream()
	if port == 0 {
		return nil
	}
	idx, err := v.p.fetchAllTrajectoriesIndex(context.Background(), port, token)
	if err == nil {
		v.idx = idx
	}
	return v.idx
}

func (v *subagentFrameView) lookupIDs(ids []string) map[string]subagentLive {
	out := make(map[string]subagentLive, len(ids))
	if v == nil || len(ids) == 0 {
		return out
	}
	idx := v.ensureIndex()
	if idx == nil {
		return out
	}
	for _, id := range ids {
		if id == "" {
			continue
		}
		if l, ok := v.liveCache[id]; ok {
			out[id] = l
			continue
		}
		if v.missingCache[id] {
			continue
		}
		if l, ok := idx.liveByID[id]; ok {
			descRunning, descSteps := inspectSubagentDescendants(id, idx)
			if descRunning > 0 {
				l.RunningDescendants = descRunning
				l.DescendantSteps = descSteps
				if l.Status != "CASCADE_RUN_STATUS_RUNNING" {
					l.Status = "CASCADE_RUN_STATUS_RUNNING"
				}
			}
			v.liveCache[id] = l
			out[id] = l
		} else {
			v.missingCache[id] = true
		}
	}
	return out
}

func (v *subagentFrameView) hasRunningDescendant(cascadeID string) bool {
	if v == nil || strings.TrimSpace(cascadeID) == "" {
		return false
	}
	if cached, ok := v.hasDescCache[cascadeID]; ok {
		return cached
	}
	idx := v.ensureIndex()
	if idx == nil {
		return false
	}
	running, _ := inspectSubagentDescendants(cascadeID, idx)
	res := running > 0
	v.hasDescCache[cascadeID] = res
	return res
}

// hasRunningSubagentDescendant reports whether any nested subagent (at arbitrary depth) under
// cascadeID is currently running or waiting.
func (p *Proxy) hasRunningSubagentDescendant(cascadeID string) bool {
	if strings.TrimSpace(cascadeID) == "" {
		return false
	}
	port, token := p.ActiveUpstream()
	if port == 0 {
		return false
	}
	idx, err := p.fetchAllTrajectoriesIndex(context.Background(), port, token)
	if err != nil || idx == nil {
		return false
	}
	running, _ := inspectSubagentDescendants(cascadeID, idx)
	return running > 0
}

// liveSummaries looks the given conversations up in the shared list snapshot and recursively
// promotes any IDLE subagent whose own descendants (subagent-of-subagent) are still running.
// Missing ids are absent from the result.
func (p *Proxy) liveSummaries(ids []string) map[string]subagentLive {
	out := map[string]subagentLive{}
	if len(ids) == 0 {
		return out
	}
	port, token := p.ActiveUpstream()
	if port == 0 {
		return out
	}
	idx, err := p.fetchAllTrajectoriesIndex(context.Background(), port, token)
	if err != nil || idx == nil {
		return out
	}
	for _, id := range ids {
		if l, ok := idx.liveByID[id]; ok {
			descRunning, descSteps := inspectSubagentDescendants(id, idx)
			if descRunning > 0 {
				l.RunningDescendants = descRunning
				l.DescendantSteps = descSteps
				if l.Status != "CASCADE_RUN_STATUS_RUNNING" {
					l.Status = "CASCADE_RUN_STATUS_RUNNING"
				}
			}
			out[id] = l
		}
	}
	return out
}

// enrichSubagents returns a copy of items with live status / step count / title filled in.
func (p *Proxy) enrichSubagents(items []SubagentItem) []SubagentItem {
	return p.enrichSubagentsWithView(items, nil)
}

func (p *Proxy) enrichSubagentsWithView(items []SubagentItem, view *subagentFrameView) []SubagentItem {
	if len(items) == 0 {
		return items
	}
	ids := make([]string, len(items))
	for i, it := range items {
		ids[i] = it.ConversationID
	}
	var live map[string]subagentLive
	if view != nil {
		live = view.lookupIDs(ids)
	} else {
		live = p.liveSummaries(ids)
	}
	rpcBudget := maxSubagentLiveModelRPCProbes
	out := make([]SubagentItem, len(items))
	// Populate status first, then prioritize running subagents for live RPC model probes.
	for i, it := range items {
		applyLive(&it, live)
		out[i] = it
	}
	for i := range out {
		if out[i].RuntimeModel == "" && out[i].Status == subagentStatusRunning && out[i].ConversationID != "" {
			out[i].RuntimeModel = p.resolveSubagentRuntimeModelLive(out[i].ConversationID, true, true, &rpcBudget)
		}
	}
	for i := range out {
		if out[i].RuntimeModel == "" && out[i].Status == subagentStatusDone && out[i].ConversationID != "" {
			out[i].RuntimeModel = p.resolveSubagentRuntimeModelLive(out[i].ConversationID, false, true, &rpcBudget)
		}
	}
	return out
}

// applyLive fills Status / Waiting / StepCount / Title from the list snapshot and RuntimeModel from local gen_metadata.
func applyLive(it *SubagentItem, live map[string]subagentLive) {
	if l, ok := live[it.ConversationID]; ok {
		it.StepCount = l.StepCount
		it.Title = l.Title
		if l.WaitingSteps > 0 {
			// Keep Status="running" for cross-client compatibility (Web/iOS/Android treat unknown statuses as done)
			// while exposing Waiting=true for waiting-aware clients and diagnostics.
			it.Status = subagentStatusRunning
			it.Waiting = true
		} else if l.Status == "CASCADE_RUN_STATUS_RUNNING" || l.Status == "CASCADE_RUN_STATUS_BUSY" {
			it.Status = subagentStatusRunning
			it.Waiting = false
		} else {
			it.Status = subagentStatusDone
			it.Waiting = false
		}
	} else {
		it.Status = subagentStatusGone
		it.Waiting = false
	}
	if it.RuntimeModel == "" && it.ConversationID != "" {
		it.RuntimeModel = strings.TrimSpace(resolveSubagentRuntimeModel(it.ConversationID))
		if it.RuntimeModel == "" {
			it.RuntimeModel = peekSubagentLiveModel(it.ConversationID)
		}
	}
}

func (p *Proxy) applyLiveWithBudget(it *SubagentItem, live map[string]subagentLive, rpcBudget *int) {
	applyLive(it, live)
	if it.RuntimeModel == "" && it.ConversationID != "" && it.Status != subagentStatusGone {
		it.RuntimeModel = p.resolveSubagentRuntimeModelLive(it.ConversationID, it.Status == subagentStatusRunning, true, rpcBudget)
	}
}

// subagentLiveSignature folds the subagents' live state into the stream's change detection, because a
// child making progress does not alter the parent's own trajectory. Returns "" when there are none.
func (p *Proxy) subagentLiveSignature(raw *upstreamTrajectoryResp) string {
	return p.subagentLiveSignatureWithView(raw, nil)
}

func (p *Proxy) subagentLiveSignatureWithView(raw *upstreamTrajectoryResp, view *subagentFrameView) string {
	if raw == nil {
		return ""
	}
	var ids []string
	for _, s := range raw.Trajectory.Steps {
		if s.Type != stepTypeInvokeSubagent || s.InvokeSubagent == nil {
			continue
		}
		for _, r := range s.InvokeSubagent.Results {
			if id := strings.TrimSpace(r.ConversationID); id != "" {
				ids = append(ids, id)
			}
		}
	}
	if len(ids) == 0 {
		// Even without explicit INVOKE_SUBAGENT result IDs (e.g. Swarm workers or parent-linked
		// subagents), surface waiting-descendant transitions from the warm trajectories index.
		if p != nil {
			port, token := p.ActiveUpstream()
			if idx := p.peekAllTrajectoriesIndex(port, token, 30*time.Second); idx != nil {
				warm := &subagentFrameView{p: p, loaded: true, idx: idx}
				return warm.waitingDescendantSignature(raw.Trajectory.CascadeID)
			}
		}
		return ""
	}
	var live map[string]subagentLive
	if view != nil {
		live = view.lookupIDs(ids)
	} else {
		live = p.liveSummaries(ids)
	}
	rpcBudget := maxSubagentLiveModelRPCProbes
	var b strings.Builder
	for _, id := range ids {
		l, ok := live[id]
		rtModel := strings.TrimSpace(resolveSubagentRuntimeModel(id))
		if rtModel == "" && ok && (l.Status == "CASCADE_RUN_STATUS_RUNNING" || l.Status == "CASCADE_RUN_STATUS_BUSY") {
			rtModel = p.resolveSubagentRuntimeModelLive(id, true, true, &rpcBudget)
		} else if rtModel == "" {
			rtModel = peekSubagentLiveModel(id)
		}
		fmt.Fprintf(&b, "%s:%t:%s:%d:%d:%d:%d:%s;", id, ok, l.Status, l.WaitingSteps, l.StepCount, l.RunningDescendants, l.DescendantSteps, rtModel)
	}
	if view != nil {
		if wsig := view.waitingDescendantSignature(raw.Trajectory.CascadeID); wsig != "" {
			b.WriteString(wsig)
		}
	}
	return b.String()
}

// callForceStopCascadeTree stops a conversation and everything it spawned, returning the ids actually stopped.
func (p *Proxy) callForceStopCascadeTree(ctx context.Context, conversationID string, port int, token string) ([]string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	body, _ := json.Marshal(map[string]string{"conversationId": conversationID})
	url := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/ForceStopCascadeTree")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}
	resp, err := p.mediumClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ForceStopCascadeTree returned status %d: %s", resp.StatusCode, string(respBody))
	}
	var parsed struct {
		Stopped []string `json:"stoppedConversationIds"`
	}
	_ = json.Unmarshal(respBody, &parsed)
	return parsed.Stopped, nil
}

// HandleSubagentStop handles POST /gateway/subagent/stop {"conversationId": "<subagent id>"}.
// It refuses ids that are not subagents, so this endpoint can never stop a user's main conversation.
func (p *Proxy) HandleSubagentStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ConversationID string `json:"conversationId"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		writeJSONError(w, "invalid request: "+err.Error(), http.StatusBadRequest)
		return
	}
	id := strings.TrimSpace(req.ConversationID)
	if id == "" {
		writeJSONError(w, "conversationId is required", http.StatusBadRequest)
		return
	}
	port, token := p.ActiveUpstream()
	if port == 0 {
		writeJSONError(w, "No active Antigravity upstream", http.StatusServiceUnavailable)
		return
	}

	// 先刷新一次快照再判断，避免拿到过期的父子关系
	p.invalidateAllTrajectories()
	live, ok := p.liveSummaries([]string{id})[id]
	if !ok {
		writeJSONError(w, "subagent not found", http.StatusNotFound)
		return
	}
	if live.Parent == "" {
		writeJSONError(w, "conversation is not a subagent", http.StatusBadRequest)
		return
	}

	stopped, err := p.callForceStopCascadeTree(r.Context(), id, port, token)
	if err != nil {
		slog.Warn(fmt.Sprintf("[Proxy] Stop subagent failed (%s)", shortCascadeID(id)), "err", err)
		writeJSONError(w, "stop subagent failed: "+err.Error(), http.StatusInternalServerError)
		return
	}
	slog.Info(fmt.Sprintf("[Proxy] Stopped subagent %s (parent %s), %d conversation(s)", shortCascadeID(id), shortCascadeID(live.Parent), len(stopped)))

	// 让父、子会话的推送流立刻重算（子代理状态不在父会话的轨迹里）
	p.invalidateAllTrajectories()
	for _, c := range []string{id, live.Parent} {
		ClearTrajectoryCache(c)
		p.notifyStreamTouch(c)
	}

	out, _ := json.Marshal(map[string]interface{}{"success": true, "stopped": stopped})
	w.Header().Set("Content-Type", "application/json")
	w.Write(out)
}
