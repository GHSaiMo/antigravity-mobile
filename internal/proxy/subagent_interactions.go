package proxy

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

type bubbledInteractionRouteKey struct {
	parentCascadeID   string
	childTrajectoryID string
}

type bubbledInteractionRouteEntry struct {
	childCascadeID string
	updatedAt      time.Time
}

const (
	bubbledInteractionRouteTTL        = 24 * time.Hour
	bubbledInteractionRouteMaxEntries = 2048
	maxWaitingSubagentInteractionScan = 4
	subagentLazyLoadCooldown          = 20 * time.Second
	subagentLazyLoadMaxEntries        = 512
)

type subagentLazyLoadKey struct {
	port    int
	childID string
}

var (
	bubbledInteractionMu     sync.RWMutex
	bubbledInteractionRoutes = make(map[bubbledInteractionRouteKey]bubbledInteractionRouteEntry)

	subagentLazyLoadMu        sync.Mutex
	subagentLazyLoadAttemptAt = make(map[subagentLazyLoadKey]time.Time)
)

func acquireSubagentLazyLoadSlot(port int, childID string, bypassCooldown bool) bool {
	childID = strings.TrimSpace(childID)
	if port <= 0 || childID == "" {
		return false
	}
	now := time.Now()
	key := subagentLazyLoadKey{port: port, childID: childID}
	subagentLazyLoadMu.Lock()
	defer subagentLazyLoadMu.Unlock()
	if !bypassCooldown {
		if last, ok := subagentLazyLoadAttemptAt[key]; ok && now.Sub(last) < subagentLazyLoadCooldown {
			return false
		}
	}
	if len(subagentLazyLoadAttemptAt) >= subagentLazyLoadMaxEntries {
		cutoff := now.Add(-subagentLazyLoadCooldown)
		for k, ts := range subagentLazyLoadAttemptAt {
			if ts.Before(cutoff) {
				delete(subagentLazyLoadAttemptAt, k)
			}
		}
		if len(subagentLazyLoadAttemptAt) >= subagentLazyLoadMaxEntries {
			subagentLazyLoadAttemptAt = make(map[subagentLazyLoadKey]time.Time)
		}
	}
	subagentLazyLoadAttemptAt[key] = now
	return true
}

func clearSubagentLazyLoadCooldown(port int, childID string) {
	childID = strings.TrimSpace(childID)
	if port <= 0 || childID == "" {
		return
	}
	subagentLazyLoadMu.Lock()
	delete(subagentLazyLoadAttemptAt, subagentLazyLoadKey{port: port, childID: childID})
	subagentLazyLoadMu.Unlock()
}

func resetSubagentLazyLoadCooldownsForCascade(childID string) {
	childID = strings.TrimSpace(childID)
	if childID == "" {
		return
	}
	subagentLazyLoadMu.Lock()
	for k := range subagentLazyLoadAttemptAt {
		if k.childID == childID {
			delete(subagentLazyLoadAttemptAt, k)
		}
	}
	subagentLazyLoadMu.Unlock()
}

// RegisterBubbledInteractionRoute records that a PendingInteraction surfaced on parentCascadeID
// with childTrajectoryID actually belongs to childCascadeID so HandleCascadeInteraction can
// route approvals (including from legacy clients that only send parent cascadeId + trajectoryId)
// directly to the waiting child subagent.
func RegisterBubbledInteractionRoute(parentCascadeID, childTrajectoryID, childCascadeID string) {
	parentCascadeID = strings.TrimSpace(parentCascadeID)
	childTrajectoryID = strings.TrimSpace(childTrajectoryID)
	childCascadeID = strings.TrimSpace(childCascadeID)
	if parentCascadeID == "" || childTrajectoryID == "" || childCascadeID == "" || parentCascadeID == childCascadeID {
		return
	}
	now := time.Now()
	bubbledInteractionMu.Lock()
	if len(bubbledInteractionRoutes) >= bubbledInteractionRouteMaxEntries {
		cutoff := now.Add(-bubbledInteractionRouteTTL)
		for k, v := range bubbledInteractionRoutes {
			if v.updatedAt.Before(cutoff) {
				delete(bubbledInteractionRoutes, k)
			}
		}
		if len(bubbledInteractionRoutes) >= bubbledInteractionRouteMaxEntries {
			// Evict oldest quarter when full under bursty traffic.
			type kv struct {
				k bubbledInteractionRouteKey
				t time.Time
			}
			all := make([]kv, 0, len(bubbledInteractionRoutes))
			for k, v := range bubbledInteractionRoutes {
				all = append(all, kv{k: k, t: v.updatedAt})
			}
			sort.Slice(all, func(i, j int) bool { return all[i].t.Before(all[j].t) })
			evictN := len(all) / 4
			if evictN < 1 {
				evictN = 1
			}
			for i := 0; i < evictN; i++ {
				delete(bubbledInteractionRoutes, all[i].k)
			}
		}
	}
	bubbledInteractionRoutes[bubbledInteractionRouteKey{
		parentCascadeID:   parentCascadeID,
		childTrajectoryID: childTrajectoryID,
	}] = bubbledInteractionRouteEntry{
		childCascadeID: childCascadeID,
		updatedAt:      now,
	}
	bubbledInteractionMu.Unlock()
}

// LookupBubbledInteractionTarget resolves the child cascadeId previously registered for
// (parentCascadeID, childTrajectoryID). Returns "" when no fresh mapping exists.
func LookupBubbledInteractionTarget(parentCascadeID, childTrajectoryID string) string {
	parentCascadeID = strings.TrimSpace(parentCascadeID)
	childTrajectoryID = strings.TrimSpace(childTrajectoryID)
	if parentCascadeID == "" || childTrajectoryID == "" {
		return ""
	}
	bubbledInteractionMu.RLock()
	entry, ok := bubbledInteractionRoutes[bubbledInteractionRouteKey{
		parentCascadeID:   parentCascadeID,
		childTrajectoryID: childTrajectoryID,
	}]
	bubbledInteractionMu.RUnlock()
	if !ok || entry.childCascadeID == "" || time.Since(entry.updatedAt) > bubbledInteractionRouteTTL {
		return ""
	}
	return entry.childCascadeID
}

// isNonSubagentBranchCascade reports whether cid is an independent /btw side question or
// standalone/promoted fork that happens to carry parentConversationId in summary metadata,
// and therefore must not be traversed or bubbled as an internal child subagent.
func isNonSubagentBranchCascade(cid string, idx *allTrajectoriesParsed) bool {
	if cid == "" {
		return false
	}
	if isKnownStandaloneCascade(cid) {
		return true
	}
	if defaultBtwTracker.isSideQuestion(cid) {
		return true
	}
	if idx != nil {
		if l, ok := idx.liveByID[cid]; ok && (l.IsSideQuestion || l.IsStandaloneFork) {
			return true
		}
	}
	return false
}

// promoteDetailsForActiveSubagents marks details as actively running via child subagents
// and clears any parent-turn HasError/ErrorMessage so clients (such as iOS APIClient, which
// coerces hasError=true back to CASCADE_RUN_STATUS_ERROR and drops pendingInteraction) and
// Live Activity error checks do not treat an active or waiting-approval subagent run as errored.
func promoteDetailsForActiveSubagents(details *TrajectoryDetails) {
	if details == nil {
		return
	}
	details.HasRunningSubagents = true
	details.Status = "CASCADE_RUN_STATUS_RUNNING"
	details.HasError = false
	details.ErrorMessage = ""
}

// fetchSubagentTrajectoryForInteraction fetches a child subagent trajectory and, if the
// trajectory is currently unloaded in language_server memory (not_found or empty steps),
// lazily invokes LoadTrajectoryContext once before retrying. Non-not_found upstream errors
// (such as 5xx/timeouts) do not trigger LoadTrajectory, and failed or still-empty lazy loads
// enter a per-(port, childID) cooldown so high-frequency pollers cannot amplify RPC storms.
func (p *Proxy) fetchSubagentTrajectoryForInteraction(
	ctx context.Context,
	childID string,
	port int,
	token string,
	maxAge time.Duration,
	bypassCooldown bool,
) (*upstreamTrajectoryResp, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	resp, err := p.fetchUpstreamTrajectoryWithMaxAgeContext(ctx, childID, port, token, maxAge)
	needsLazyLoad := errors.Is(err, ErrUpstreamCascadeNotFound) ||
		(err == nil && resp != nil && len(resp.Trajectory.Steps) == 0)
	if needsLazyLoad &&
		!errors.Is(err, errUpstreamTrajectoryTooLarge) &&
		!p.IsCloudCascade(childID) &&
		!p.IsRemoteControlCascade(childID) &&
		port > 0 &&
		ctx.Err() == nil &&
		acquireSubagentLazyLoadSlot(port, childID, bypassCooldown) {
		if loadErr := p.LoadTrajectoryContext(ctx, childID, port, token); loadErr == nil {
			defaultTrajCache.trajCacheMu.Lock()
			delete(defaultTrajCache.trajCache, childID)
			defaultTrajCache.trajCacheMu.Unlock()
			trajFlights.forget(childID)
			if retryResp, retryErr := p.fetchUpstreamTrajectoryWithMaxAgeContext(ctx, childID, port, token, 0); retryErr == nil && retryResp != nil {
				if len(retryResp.Trajectory.Steps) > 0 {
					clearSubagentLazyLoadCooldown(port, childID)
				}
				return retryResp, nil
			}
		}
	}
	return resp, err
}

// collectWaitingSubagentDescendants walks the descendant tree of rootID (BFS, depth <= 16)
// and returns non-deleted descendant cascade IDs whose live summary reports WaitingSteps > 0.
func collectWaitingSubagentDescendants(rootID string, idx *allTrajectoriesParsed) []string {
	rootID = strings.TrimSpace(rootID)
	if rootID == "" || idx == nil {
		return nil
	}
	type node struct {
		id    string
		depth int
	}
	visited := map[string]bool{rootID: true}
	queue := []node{{id: rootID, depth: 0}}
	inspected := 0
	var waiting []string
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
		if len(children) > 1 {
			sort.Strings(children)
		}
		for _, cid := range children {
			cid = strings.TrimSpace(cid)
			if cid == "" || visited[cid] || IsDeletedCascade(cid) || IsCascadeDeletedOrEvicted(cid) || isNonSubagentBranchCascade(cid, idx) {
				continue
			}
			visited[cid] = true
			inspected++
			if l, ok := idx.liveByID[cid]; ok && l.WaitingSteps > 0 && isSubagentBusyFresh(l.Status, l.LastModified, now) {
				waiting = append(waiting, cid)
			}
			queue = append(queue, node{id: cid, depth: cur.depth + 1})
		}
	}
	return waiting
}

func isDescendantCascade(rootID, candidateID string, idx *allTrajectoriesParsed) bool {
	rootID = strings.TrimSpace(rootID)
	candidateID = strings.TrimSpace(candidateID)
	if rootID == "" || candidateID == "" || rootID == candidateID {
		return false
	}
	if idx == nil {
		return false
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
			if cid == candidateID {
				return true
			}
			visited[cid] = true
			inspected++
			queue = append(queue, node{id: cid, depth: cur.depth + 1})
		}
	}
	return false
}

func (v *subagentFrameView) waitingDescendantIDs(cascadeID string) []string {
	if v == nil || strings.TrimSpace(cascadeID) == "" {
		return nil
	}
	idx := v.ensureIndex()
	if idx == nil {
		return nil
	}
	return collectWaitingSubagentDescendants(cascadeID, idx)
}

func (v *subagentFrameView) waitingDescendantSignature(cascadeID string) string {
	if v == nil || strings.TrimSpace(cascadeID) == "" {
		return ""
	}
	idx := v.ensureIndex()
	if idx == nil {
		return ""
	}
	waiting := collectWaitingSubagentDescendants(cascadeID, idx)
	if len(waiting) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("wsub:")
	for _, cid := range waiting {
		l := idx.liveByID[cid]
		fmt.Fprintf(&b, "%s:%d:%d;", cid, l.WaitingSteps, l.StepCount)
	}
	return b.String()
}

// attachWaitingSubagentPendingInteraction bubbles a waiting child/descendant subagent's
// PendingInteraction onto its parent TrajectoryDetails when the parent itself has no active
// PendingInteraction. Zero extra upstream RPCs are issued unless the cached summary index
// already reports WaitingSteps > 0 for at least one descendant.
func (p *Proxy) attachWaitingSubagentPendingInteraction(
	ctx context.Context,
	cascadeID string,
	details *TrajectoryDetails,
	subFrame *subagentFrameView,
	port int,
	token string,
) bool {
	if p == nil || details == nil || details.PendingInteraction != nil {
		return false
	}
	cascadeID = strings.TrimSpace(cascadeID)
	if cascadeID == "" || port <= 0 {
		return false
	}

	var candidates []string
	seen := make(map[string]bool)
	addCandidate := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" || id == cascadeID || seen[id] || IsDeletedCascade(id) || IsCascadeDeletedOrEvicted(id) {
			return
		}
		seen[id] = true
		candidates = append(candidates, id)
	}

	// Prefer direct subagents already flagged Waiting in dispatch order, then deeper/swarm descendants.
	for _, sa := range details.Subagents {
		if sa.Waiting {
			addCandidate(sa.ConversationID)
		}
	}
	if subFrame == nil {
		subFrame = p.newSubagentFrameView()
	}
	for _, cid := range subFrame.waitingDescendantIDs(cascadeID) {
		addCandidate(cid)
	}
	if len(candidates) == 0 {
		return false
	}

	if ctx == nil {
		ctx = context.Background()
	}
	roleByID := make(map[string]string, len(details.Subagents))
	for _, sa := range details.Subagents {
		role := strings.TrimSpace(sa.Role)
		if role == "" {
			role = strings.TrimSpace(sa.TypeName)
		}
		if role != "" {
			roleByID[sa.ConversationID] = role
		}
	}

	limit := len(candidates)
	if limit > maxWaitingSubagentInteractionScan {
		limit = maxWaitingSubagentInteractionScan
	}
	for i := 0; i < limit; i++ {
		childID := candidates[i]
		fetchCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		childRaw, err := p.fetchSubagentTrajectoryForInteraction(fetchCtx, childID, port, token, 500*time.Millisecond, false)
		cancel()
		if err != nil || childRaw == nil {
			continue
		}
		// Upstream summary already attested WaitingSteps > 0 for this child; if the child
		// trajectory response temporarily reports IDLE/empty while still holding a WAITING
		// step with RequestedInteraction, build directly against RUNNING semantics so the
		// active prompt isn't dropped during status transition races.
		pi := buildPendingInteraction(childRaw, childRaw.Trajectory.Steps)
		if pi == nil && childRaw.Status != "CASCADE_RUN_STATUS_ERROR" &&
			childRaw.Status != "CASCADE_RUN_STATUS_CANCELED" &&
			childRaw.Status != "CASCADE_RUN_STATUS_CANCELLED" &&
			childRaw.Status != "CASCADE_RUN_STATUS_CANCELING" {
			synth := *childRaw
			synth.Status = "CASCADE_RUN_STATUS_RUNNING"
			pi = buildPendingInteraction(&synth, childRaw.Trajectory.Steps)
		}
		if pi == nil {
			continue
		}

		cloned := *pi
		if strings.TrimSpace(cloned.TrajectoryID) == "" {
			cloned.TrajectoryID = childID
		}
		cloned.SourceCascadeID = childID
		role := roleByID[childID]
		if role == "" {
			_, role = subagentIdentity(childRaw)
		}
		cloned.SourceRole = strings.TrimSpace(role)

		RegisterBubbledInteractionRoute(cascadeID, cloned.TrajectoryID, childID)
		details.PendingInteraction = &cloned
		promoteDetailsForActiveSubagents(details)
		_, _, interDim, attRev := SnapshotAttentionDismiss(cascadeID, details.TotalSteps)
		details.InteractionDismissed = interDim
		details.AttentionDismissed = details.ProceedDismissed || details.ErrorDismissed || details.InteractionDismissed
		if attRev > details.AttentionRev {
			details.AttentionRev = attRev
		}
		return true
	}
	return false
}

// resolveInteractionTargetCascade determines which upstream cascadeId should receive
// HandleCascadeUserInteraction. For interactions bubbled from a waiting subagent onto its
// parent conversation, this transparently routes submissions from both modern and legacy
// clients (which only pass parent cascadeId + child trajectoryId) to the child cascadeId.
func (p *Proxy) resolveInteractionTargetCascade(ctx context.Context, req InteractionSubmitRequest, port int, token string) string {
	parentID := strings.TrimSpace(req.CascadeID)
	if parentID == "" {
		return parentID
	}
	trajID := strings.TrimSpace(req.TrajectoryID)

	// 1. Fast path: explicit registered route for (parentCascadeID, childTrajectoryID).
	if trajID != "" {
		if routed := LookupBubbledInteractionTarget(parentID, trajID); routed != "" {
			return routed
		}
	}

	// 2. Explicit SourceCascadeID from newer clients, verified as a descendant of parentID.
	if srcID := strings.TrimSpace(req.SourceCascadeID); srcID != "" && srcID != parentID && port > 0 {
		if idx, err := p.fetchAllTrajectoriesIndex(ctx, port, token); err == nil && idx != nil {
			if isDescendantCascade(parentID, srcID, idx) {
				if trajID != "" {
					RegisterBubbledInteractionRoute(parentID, trajID, srcID)
				}
				return srcID
			}
		}
	}

	// 3. Cold-start fallback (e.g. gateway restarted while a bubbled card was visible on client):
	// if parent's trajectoryId does not match req.TrajectoryID, check waiting descendants.
	if trajID != "" && port > 0 {
		idx, err := p.fetchAllTrajectoriesIndex(ctx, port, token)
		if err == nil && idx != nil {
			waiting := collectWaitingSubagentDescendants(parentID, idx)
			if len(waiting) > 0 {
				parentMatches := false
				if pRaw, pErr := p.fetchUpstreamTrajectoryWithMaxAgeContext(ctx, parentID, port, token, 5*time.Second); pErr == nil && pRaw != nil {
					if strings.TrimSpace(pRaw.Trajectory.TrajectoryID) == trajID {
						parentMatches = true
					}
				}
				if !parentMatches {
					limit := len(waiting)
					if limit > maxWaitingSubagentInteractionScan {
						limit = maxWaitingSubagentInteractionScan
					}
					for i := 0; i < limit; i++ {
						cid := waiting[i]
						if cid == trajID {
							RegisterBubbledInteractionRoute(parentID, trajID, cid)
							return cid
						}
						fetchCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
						cRaw, cErr := p.fetchSubagentTrajectoryForInteraction(fetchCtx, cid, port, token, 2*time.Second, true)
						cancel()
						if cErr == nil && cRaw != nil {
							if strings.TrimSpace(cRaw.Trajectory.TrajectoryID) == trajID {
								RegisterBubbledInteractionRoute(parentID, trajID, cid)
								return cid
							}
						}
					}
				}
			}
		}
	}

	return parentID
}
