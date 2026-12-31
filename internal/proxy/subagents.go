package proxy

import (
	"antigravity-mobile/internal/cockpit"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sort"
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

const maxStepRenderInfoAgentDepth = 8

// isStatusOnlySubagentSubtitle reports whether a StepRenderInfo agent subtitle is merely a
// synthesized status/type tag (such as "Running · research", "Done · self", or "Waiting")
// rather than an actual initial prompt. Keeping these out of SubagentItem.Prompt prevents
// mobile detail sheets from rendering raw English status lines inside the Initial Prompt card.
func isStatusOnlySubagentSubtitle(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" || strings.ContainsAny(s, "\r\n") {
		return false
	}
	lower := strings.ToLower(s)
	head := lower
	tail := ""
	for _, sep := range []string{"·", "•", "|", "—", " - "} {
		if idx := strings.Index(lower, sep); idx >= 0 {
			head = strings.TrimSpace(lower[:idx])
			tail = strings.TrimSpace(lower[idx+len(sep):])
			break
		}
	}
	switch head {
	case "running", "done", "completed", "complete", "idle", "waiting", "pending",
		"failed", "error", "stopped", "cancelled", "canceled", "gone", "finished", "queued":
	default:
		return false
	}
	if tail == "" {
		return true
	}
	// Allow a short single-token agent type/role tag (e.g. "research", "self", "browser_subagent")
	// or a compact "N steps" counter, while preserving real multi-word prompt sentences.
	if len(tail) > 32 || strings.ContainsAny(tail, ".:;!?()[]{}") {
		return false
	}
	fields := strings.Fields(tail)
	if len(fields) == 1 {
		return true
	}
	if len(fields) == 2 && (fields[1] == "step" || fields[1] == "steps") {
		for _, r := range fields[0] {
			if r < '0' || r > '9' {
				return false
			}
		}
		return true
	}
	return false
}

// collectStepRenderInfoAgents recursively extracts subagent references embedded in upstream
// StepRenderInfo (used by run_workflow and other generic multi-agent tools).
func collectStepRenderInfoAgents(ri *TrajectoryStepRenderInfo, stepIdx int, seen map[string]struct{}, out *[]SubagentItem, depth int) {
	if ri == nil || depth > maxStepRenderInfoAgentDepth {
		return
	}
	addAgentRef := func(ref *TrajectoryStepRenderAgentRef) {
		if ref == nil {
			return
		}
		id := strings.TrimSpace(ref.ConversationID)
		if id == "" {
			return
		}
		if _, dup := seen[id]; dup {
			return
		}
		seen[id] = struct{}{}
		title := strings.TrimSpace(ref.Title)
		subtitle := strings.TrimSpace(ref.Subtitle)
		prompt := ""
		if !isStatusOnlySubagentSubtitle(subtitle) {
			prompt = truncateRunes(subtitle, subagentPromptMaxRunes)
		}
		*out = append(*out, SubagentItem{
			ConversationID: id,
			Role:           title,
			Title:          title,
			Prompt:         prompt,
			StepIndex:      stepIdx,
		})
	}
	for _, tp := range ri.TitleParts {
		addAgentRef(tp.Agent)
	}
	for _, cb := range ri.ContentBlocks {
		addAgentRef(cb.Agent)
		if cb.Step != nil && cb.Step.RenderInfo != nil {
			collectStepRenderInfoAgents(cb.Step.RenderInfo, stepIdx, seen, out, depth+1)
		}
	}
}

// buildSubagents lists the subagents a conversation dispatched, in dispatch order.
// It prioritizes explicit INVOKE_SUBAGENT steps and supplements them with subagents embedded
// in generic StepRenderInfo (such as run_workflow dynamic agent orchestration).
func (p *Proxy) buildSubagents(steps []TrajectoryStep) []SubagentItem {
	var out []SubagentItem
	seen := make(map[string]struct{})
	for idx, s := range steps {
		for _, item := range subagentsOfStep(s, idx) {
			if _, dup := seen[item.ConversationID]; dup {
				continue
			}
			seen[item.ConversationID] = struct{}{}
			out = append(out, item)
		}
	}
	for idx, s := range steps {
		if s.Generic == nil || s.Generic.Result == nil || s.Generic.Result.StepRenderInfo == nil {
			continue
		}
		stepIdx := idx
		if s.Metadata.SourceTrajectoryStepInfo != nil && s.Metadata.SourceTrajectoryStepInfo.StepIndex > 0 {
			stepIdx = s.Metadata.SourceTrajectoryStepInfo.StepIndex
		}
		collectStepRenderInfoAgents(s.Generic.Result.StepRenderInfo, stepIdx, seen, &out, 0)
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
	TypeName           string
	Role               string
	CreatedTime        string
	LastModified       time.Time
	IsSideQuestion     bool
	IsBattleFork       bool
	IsStandaloneFork   bool
	RunningDescendants int
	DescendantSteps    int
}

// directChildSubagentIDsForParent returns direct child subagent conversation IDs linked to parentID
// via the live summaries index (e.g. run_workflow spawned agents that do not emit INVOKE_SUBAGENT
// steps). Side questions (/btw), battle-mode forks, standalone forks, deleted cascades, and native
// Swarm members (rendered in their dedicated Swarm panel) are strictly excluded.
func directChildSubagentIDsForParent(parentID string, idx *allTrajectoriesParsed) []string {
	parentID = strings.TrimSpace(parentID)
	if parentID == "" || idx == nil || idx.childrenByParent == nil {
		return nil
	}
	rawKids := idx.childrenByParent[parentID]
	if len(rawKids) == 0 {
		return nil
	}
	var swarmSet map[string]struct{}
	if swMembers := directSwarmMemberConversationIDs(parentID); len(swMembers) > 0 {
		swarmSet = make(map[string]struct{}, len(swMembers))
		for _, mid := range swMembers {
			swarmSet[mid] = struct{}{}
		}
	}
	seen := make(map[string]struct{}, len(rawKids))
	out := make([]string, 0, len(rawKids))
	for _, cid := range rawKids {
		cid = strings.TrimSpace(cid)
		if cid == "" || cid == parentID {
			continue
		}
		if _, dup := seen[cid]; dup {
			continue
		}
		seen[cid] = struct{}{}
		if IsDeletedCascade(cid) || IsCascadeDeletedOrEvicted(cid) {
			continue
		}
		if defaultBtwTracker.isSideQuestion(cid) || isKnownStandaloneCascade(cid) {
			continue
		}
		if swarmSet != nil {
			if _, isSwarm := swarmSet[cid]; isSwarm {
				continue
			}
		}
		l, ok := idx.liveByID[cid]
		if !ok || l.IsSideQuestion || l.IsBattleFork || l.IsStandaloneFork {
			continue
		}
		// Keep direct children only (avoid flattening grandchildren when Parent points elsewhere).
		if l.Parent != "" && l.Parent != parentID {
			continue
		}
		out = append(out, cid)
	}
	if len(out) <= 1 {
		return out
	}
	sort.Slice(out, func(i, j int) bool {
		ci := idx.liveByID[out[i]].CreatedTime
		cj := idx.liveByID[out[j]].CreatedTime
		if ci != cj {
			if ci == "" {
				return false
			}
			if cj == "" {
				return true
			}
			return ci < cj
		}
		return out[i] < out[j]
	})
	return out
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
	now := time.Now()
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
		if lookupDirectSubagentChildren != nil {
			if dbChildren := lookupDirectSubagentChildren(cur.id); len(dbChildren) > 0 {
				for _, dc := range dbChildren {
					dc = strings.TrimSpace(dc)
					if dc == "" || IsDeletedCascade(dc) || IsCascadeDeletedOrEvicted(dc) || isNonSubagentBranchCascade(dc, idx) {
						continue
					}
					registerSubagentLink(cur.id, dc)
					children = append(children, dc)
				}
			}
		}
		if swMembers := directSwarmMemberConversationIDs(cur.id); len(swMembers) > 0 {
			children = append(children, swMembers...)
		}
		for _, cid := range children {
			cid = strings.TrimSpace(cid)
			if cid == "" || visited[cid] || IsDeletedCascade(cid) || IsCascadeDeletedOrEvicted(cid) || isNonSubagentBranchCascade(cid, idx) {
				continue
			}
			visited[cid] = true
			inspected++
			if l, ok := idx.liveByID[cid]; ok {
				if (l.Status == "CASCADE_RUN_STATUS_RUNNING" || l.Status == "CASCADE_RUN_STATUS_BUSY" || l.WaitingSteps > 0) && isSubagentBusyFresh(l.Status, l.LastModified, now) {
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

// enrichSubagentsForCascadeWithView merges direct parent-linked child subagents from the live
// summaries snapshot (e.g. run_workflow spawned agents) with trajectory-extracted subagents and
// fills live status / step count / title / runtime model for all of them.
func (p *Proxy) enrichSubagentsForCascadeWithView(cascadeID string, items []SubagentItem, view *subagentFrameView) []SubagentItem {
	merged := items
	cascadeID = strings.TrimSpace(cascadeID)
	if cascadeID != "" {
		var idx *allTrajectoriesParsed
		if view != nil {
			idx = view.ensureIndex()
		} else if p != nil {
			port, token := p.ActiveUpstream()
			if port > 0 {
				idx, _ = p.fetchAllTrajectoriesIndex(context.Background(), port, token)
			}
		}
		if extraIDs := directChildSubagentIDsForParent(cascadeID, idx); len(extraIDs) > 0 {
			seen := make(map[string]struct{}, len(items)+len(extraIDs))
			for _, it := range items {
				if it.ConversationID != "" {
					seen[it.ConversationID] = struct{}{}
				}
			}
			var extras []SubagentItem
			for _, cid := range extraIDs {
				if _, exists := seen[cid]; exists {
					continue
				}
				seen[cid] = struct{}{}
				l := idx.liveByID[cid]
				extras = append(extras, SubagentItem{
					ConversationID: cid,
					TypeName:       l.TypeName,
					Role:           l.Role,
					Title:          l.Title,
				})
			}
			if len(extras) > 0 {
				combined := make([]SubagentItem, 0, len(items)+len(extras))
				combined = append(combined, items...)
				combined = append(combined, extras...)
				merged = combined
			}
		}
	}
	return p.enrichSubagentsWithView(merged, view)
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
		if l.Title != "" {
			it.Title = l.Title
		}
		if it.Role == "" && l.Role != "" {
			it.Role = l.Role
		}
		if it.TypeName == "" && l.TypeName != "" {
			it.TypeName = l.TypeName
		}
		now := time.Now()
		if l.WaitingSteps > 0 && isSubagentBusyFresh(l.Status, l.LastModified, now) {
			// Keep Status="running" for cross-client compatibility (Web/iOS/Android treat unknown statuses as done)
			// while exposing Waiting=true for waiting-aware clients and diagnostics.
			it.Status = subagentStatusRunning
			it.Waiting = true
		} else if (l.Status == "CASCADE_RUN_STATUS_RUNNING" || l.Status == "CASCADE_RUN_STATUS_BUSY") && isSubagentBusyFresh(l.Status, l.LastModified, now) {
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
	seen := make(map[string]struct{})
	var ids []string
	addID := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" {
			return
		}
		if _, dup := seen[id]; dup {
			return
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	for _, s := range raw.Trajectory.Steps {
		if s.Type == stepTypeInvokeSubagent && s.InvokeSubagent != nil {
			for _, r := range s.InvokeSubagent.Results {
				addID(r.ConversationID)
			}
		}
		if s.Generic != nil && s.Generic.Result != nil && s.Generic.Result.StepRenderInfo != nil {
			var renderItems []SubagentItem
			renderSeen := make(map[string]struct{})
			collectStepRenderInfoAgents(s.Generic.Result.StepRenderInfo, 0, renderSeen, &renderItems, 0)
			for _, item := range renderItems {
				addID(item.ConversationID)
			}
		}
	}
	// Also include direct parent-linked child subagents (e.g. run_workflow spawned agents) from
	// the warm trajectories index so stream change detection tracks their creation & progress
	// without issuing blocking RPCs on cold-start or isolated unit tests.
	var warmIdx *allTrajectoriesParsed
	if view != nil && view.loaded && view.idx != nil {
		warmIdx = view.idx
	} else if p != nil {
		port, token := p.ActiveUpstream()
		if port > 0 {
			warmIdx = p.peekAllTrajectoriesIndex(port, token, 30*time.Second)
		}
	}
	for _, cid := range directChildSubagentIDsForParent(raw.Trajectory.CascadeID, warmIdx) {
		addID(cid)
	}
	if len(ids) == 0 {
		// Even without direct subagent IDs (e.g. Swarm workers or deeper descendants),
		// surface waiting-descendant transitions from the warm trajectories index.
		if warmIdx != nil {
			warm := &subagentFrameView{p: p, loaded: true, idx: warmIdx}
			return warm.waitingDescendantSignature(raw.Trajectory.CascadeID)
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
