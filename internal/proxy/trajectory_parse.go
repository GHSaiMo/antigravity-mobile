package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ParseTrajectoryDetails extracts messages, tools count, duration and metadata from raw response.
//
// It is an orchestrator over small stage functions; stage order matters because some stages
// have side effects (config/title caches) and some read on-disk metadata.
func (p *Proxy) ParseTrajectoryDetails(rawResp *upstreamTrajectoryResp) TrajectoryDetails {
	details, _ := p.ParseTrajectoryDetailsWithCache(rawResp, nil, nil)
	return details
}

// ParseTrajectoryDetailsWithCache parses rawResp while reusing immutable closed-step parse checkpoints
// from prev when stepHashes match the unchanged prefix [0..lcp-1], avoiding O(N) regex/message rebuilds
// on every streaming tick.
func (p *Proxy) ParseTrajectoryDetailsWithCache(rawResp *upstreamTrajectoryResp, stepHashes []uint64, prev *stepParseCache) (TrajectoryDetails, *stepParseCache) {
	p.warmLiveModels() // 非阻塞：让新枚举尽快能反查成模型 id / 展示名
	steps := rawResp.Trajectory.Steps
	totalSteps := len(steps)

	allMessages, totalToolsCount, nextParseCache := buildTrajectoryMessagesIncremental(rawResp.Trajectory.CascadeID, steps, stepHashes, prev)
	cacheMcpAppStepContexts(rawResp.Trajectory.CascadeID, steps)
	turnOutline := buildTurnOutline(allMessages)
	duration := trajectoryDuration(steps)

	activeModel, activeConfig := resolveActiveModelForMode(rawResp, p.allowSyntheticOrchestrator())
	histActiveModelName := liveModels.displayName(activeModel)
	if activeModel != "" {
		isCLI := p != nil && p.IsCLIUpstream()
		if resolved := liveModels.resolveSendableModelForUpstream(activeModel, isCLI); resolved.Downgraded && resolved.CanonicalName != "" {
			activeModel = resolved.CanonicalName
			if len(activeConfig) > 0 && resolved.Enum != "" {
				var cfgObj interface{}
				if json.Unmarshal(activeConfig, &cfgObj) == nil {
					cfgObj = applyModelToCascadeConfigForMode(cfgObj, resolved.Enum, resolved.CanonicalName, p != nil && p.allowSyntheticOrchestrator())
					if patchedBytes, err := json.Marshal(cfgObj); err == nil {
						activeConfig = patchedBytes
					}
				}
			}
		}
	}
	var activeConfigStr string
	if len(activeConfig) > 0 {
		activeConfigStr = string(activeConfig)
	}
	modelDisplayName := modelDisplayNameFor(activeModel)
	activeModelName := liveModels.displayName(activeModel)

	wsURI := ""
	if len(rawResp.Trajectory.WorkspaceUris) > 0 {
		wsURI = rawResp.Trajectory.WorkspaceUris[0]
	}

	branchOrigin, standalonePromoted := extractBranchOriginDetailed(rawResp, steps)
	title := resolveTrajectoryTitleWithOrigin(rawResp, steps, branchOrigin)

	lastUserInputIdx := lastUserInputIndex(steps)
	canProceed, proceedArtifactURI := detectProceed(rawResp, steps, lastUserInputIdx)
	pendingInteraction := buildPendingInteraction(rawResp, steps)
	queuedMessages := p.buildQueuedMessages(rawResp, steps, allMessages)
	runningTasks := buildRunningTasks(steps)
	subagents := p.buildSubagents(steps)
	parentID, subagentRole := subagentIdentity(rawResp)
	if standalonePromoted || branchOrigin != nil ||
		isKnownStandaloneCascade(rawResp.Trajectory.CascadeID) ||
		rawResp.Trajectory.TrajectoryType == "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION" {
		parentID = ""
		subagentRole = ""
	}
	subagentModel := ""
	if parentID != "" {
		if m := strings.TrimSpace(resolveSubagentRuntimeModel(rawResp.Trajectory.CascadeID)); m != "" {
			subagentModel = m
		} else if m := peekSubagentLiveModel(rawResp.Trajectory.CascadeID); m != "" {
			subagentModel = m
		}
		if subagentModel == "" {
			for i := len(steps) - 1; i >= 0; i-- {
				if _, mn := generatorModelOf(steps[i]); mn != "" {
					subagentModel = mn
					break
				}
			}
		}
		if subagentModel == "" {
			subagentModel = strings.TrimSpace(histActiveModelName)
		}
	}
	registerTrajectorySubagentLinks(rawResp.Trajectory.CascadeID, parentID, subagents, allMessages)
	finalStatus, latestTurnErrorText := resolveFinalStatus(rawResp.Status, steps, lastUserInputIdx)
	// Normalize active non-ERROR run statuses (e.g. BUSY / WAITING_FOR_USER / TASK_RUNNING)
	// to RUNNING whenever a live PendingInteraction is attached so legacy mobile/web clients
	// (such as iOS 1.3.8 and 1.3.9 Build 138, which gate pendingInteraction on status == RUNNING)
	// still render and submit the confirmation card without requiring a client app upgrade.
	if pendingInteraction != nil && finalStatus != "CASCADE_RUN_STATUS_ERROR" && isActiveInteractionRunStatus(finalStatus) {
		finalStatus = "CASCADE_RUN_STATUS_RUNNING"
	}
	hasError := finalStatus == "CASCADE_RUN_STATUS_ERROR"
	if hasError && isModelUnavailableErrorText(latestTurnErrorText) {
		p.TriggerModelAndTierRecheck("trajectory_model_error")
	}
	suggestedResponses := extractSuggestedResponses(steps, lastUserInputIdx, finalStatus)
	taskProgress := extractLatestTaskProgress(steps, lastUserInputIdx)
	activePlan, activeFocus, activeFocusStartedAt := extractActiveTurnPlanAndFocus(steps, lastUserInputIdx)

	procDim, errDim, interDim, attRev := SnapshotAttentionDismiss(rawResp.Trajectory.CascadeID, totalSteps)
	proceedDismissed := canProceed && procDim
	errorDismissed := hasError && errDim
	interactionDismissed := pendingInteraction != nil && interDim

	details := TrajectoryDetails{
		CascadeID:            rawResp.Trajectory.CascadeID,
		Title:                title,
		Status:               finalStatus,
		HasError:             hasError,
		ErrorMessage:         latestTurnErrorText,
		Duration:             duration,
		TotalSteps:           totalSteps,
		TotalTools:           totalToolsCount,
		WorkspaceURI:         wsURI,
		Steps:                steps,
		AllMessages:          allMessages,
		TurnOutline:          turnOutline,
		QueuedMessages:       queuedMessages,
		RunningTasks:         runningTasks,
		Subagents:            subagents,
		ParentConversation:   parentID,
		SubagentRole:         subagentRole,
		SubagentModel:        subagentModel,
		BranchOrigin:         branchOrigin,
		StandalonePromoted:   standalonePromoted,
		ActiveModel:          activeModel,
		ActiveModelName:      activeModelName,
		ModelDisplayName:     modelDisplayName,
		StartedAt:            trajectoryStartedAt(steps),
		CascadeConfig:        activeConfig,
		CascadeConfigRaw:     activeConfigStr,
		CanProceed:           canProceed,
		ProceedDismissed:     proceedDismissed,
		ErrorDismissed:       errorDismissed,
		InteractionDismissed: interactionDismissed,
		AttentionDismissed:   proceedDismissed || errorDismissed || interactionDismissed,
		AttentionRev:         attRev,
		ProceedArtifactURI:   proceedArtifactURI,
		PendingInteraction:   pendingInteraction,
		SuggestedResponses:   suggestedResponses,
		TaskProgress:         taskProgress,
		ActiveFocus:          activeFocus,
		ActiveFocusStarted:   activeFocusStartedAt,
		ActivePlan:           activePlan,
	}
	if parentID == "" {
		if p.isScheduledFromTrajectoryMetadata(rawResp) {
			setCachedCascadeScheduled(rawResp.Trajectory.CascadeID, true)
			applyScheduledTaskFlag(&details, true)
		} else if cached, ok := getCachedCascadeScheduled(rawResp.Trajectory.CascadeID); ok && cached {
			applyScheduledTaskFlag(&details, true)
		}
	}
	return details, nextParseCache
}

func (p *Proxy) isScheduledFromTrajectoryMetadata(rawResp *upstreamTrajectoryResp) bool {
	if rawResp == nil || rawResp.Trajectory.Metadata == nil {
		return false
	}
	meta := rawResp.Trajectory.Metadata
	if strings.TrimSpace(meta.ParentConversationID) != "" || meta.SubagentSpec != nil {
		return false
	}
	if strings.TrimSpace(meta.ProjectID) == "" && len(meta.SourceMetadata) == 0 {
		return false
	}
	return p.BuildWorkspaceResolver()(meta.ProjectID, rawResp.Trajectory.WorkspaceUris, meta.SourceMetadata).IsScheduledTask
}

// resolveCascadeScheduledTask reports whether cascadeID belongs to a scheduled-task automation.
// It avoids extra upstream RPCs on the hot path by checking direct trajectory metadata, the
// cached scheduled-task map populated by GetAllCascadeTrajectories, and the shared 1s list snapshot.
func (p *Proxy) resolveCascadeScheduledTask(ctx context.Context, cascadeID string, rawResp *upstreamTrajectoryResp, parentBranchID string, port int, token string) bool {
	if cascadeID == "" {
		return false
	}
	if rawResp != nil && rawResp.Trajectory.Metadata != nil {
		meta := rawResp.Trajectory.Metadata
		if strings.TrimSpace(meta.ParentConversationID) != "" || meta.SubagentSpec != nil {
			return false
		}
		if p.isScheduledFromTrajectoryMetadata(rawResp) {
			setCachedCascadeScheduled(cascadeID, true)
			return true
		}
	}
	if cached, ok := getCachedCascadeScheduled(cascadeID); ok {
		return cached
	}

	lookupSummaryEntry := func(targetID string) (json.RawMessage, bool) {
		if targetID == "" {
			return nil, false
		}
		s := &p.allTrajectories
		s.mu.Lock()
		raw := s.entries[targetID]
		s.mu.Unlock()
		if len(raw) > 0 {
			return raw, true
		}
		if port > 0 {
			subCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
			defer cancel()
			if _, err := p.fetchAllTrajectoriesRaw(subCtx, port, token); err == nil {
				s.mu.Lock()
				raw = s.entries[targetID]
				s.mu.Unlock()
				if len(raw) > 0 {
					return raw, true
				}
			}
		}
		return nil, false
	}

	classifySummaryRaw := func(raw json.RawMessage) (isScheduled bool, isSubagent bool) {
		var entry struct {
			TrajectoryMetadata *struct {
				ProjectID            string                 `json:"projectId"`
				WorkspaceUris        []string               `json:"workspaceUris"`
				SourceMetadata       map[string]interface{} `json:"sourceMetadata"`
				ParentConversationID string                 `json:"parentConversationId"`
			} `json:"trajectoryMetadata"`
			Workspaces []struct {
				WorkspaceFolderAbsoluteUri string `json:"workspaceFolderAbsoluteUri"`
			} `json:"workspaces"`
		}
		if err := json.Unmarshal(raw, &entry); err != nil {
			return false, false
		}
		if entry.TrajectoryMetadata != nil && strings.TrimSpace(entry.TrajectoryMetadata.ParentConversationID) != "" {
			return false, true
		}
		var pid string
		var wsURIs []string
		var sourceMeta map[string]interface{}
		if entry.TrajectoryMetadata != nil {
			pid = strings.TrimSpace(entry.TrajectoryMetadata.ProjectID)
			wsURIs = append(wsURIs, entry.TrajectoryMetadata.WorkspaceUris...)
			sourceMeta = entry.TrajectoryMetadata.SourceMetadata
		}
		if len(wsURIs) == 0 {
			for _, w := range entry.Workspaces {
				if u := strings.TrimSpace(w.WorkspaceFolderAbsoluteUri); u != "" {
					wsURIs = append(wsURIs, u)
				}
			}
		}
		return p.BuildWorkspaceResolver()(pid, wsURIs, sourceMeta).IsScheduledTask, false
	}

	if raw, ok := lookupSummaryEntry(cascadeID); ok {
		isSched, isSub := classifySummaryRaw(raw)
		if isSub {
			setCachedCascadeScheduled(cascadeID, false)
			return false
		}
		if isSched {
			setCachedCascadeScheduled(cascadeID, true)
			return true
		}
		if parentBranchID != "" && parentBranchID != cascadeID {
			if pCached, pOK := getCachedCascadeScheduled(parentBranchID); pOK {
				setCachedCascadeScheduled(cascadeID, pCached)
				return pCached
			}
			if pRaw, pOK := lookupSummaryEntry(parentBranchID); pOK {
				pSched, _ := classifySummaryRaw(pRaw)
				setCachedCascadeScheduled(parentBranchID, pSched)
				setCachedCascadeScheduled(cascadeID, pSched)
				return pSched
			}
		}
		setCachedCascadeScheduled(cascadeID, false)
		return false
	}
	return false
}

// applyScheduledTaskFlag marks the conversation as a scheduled task and tags ONLY its initial
// automated prompt user bubble (never manual follow-up turns, subagents, voice bubbles, or
// /btw side questions). Clones slices before mutating so shared cached TrajectoryDetails stay immutable.
func applyScheduledTaskFlag(details *TrajectoryDetails, isScheduled bool) {
	if !isScheduled || details == nil || details.ParentConversation != "" {
		return
	}
	details.IsScheduledTask = true

	firstUserIdx := -1
	for i := range details.AllMessages {
		m := &details.AllMessages[i]
		if m.Type == "user" || m.Role == "user" {
			firstUserIdx = i
			break
		}
	}
	if firstUserIdx < 0 {
		return
	}
	firstMsg := details.AllMessages[firstUserIdx]
	if details.BranchOrigin != nil && details.BranchOrigin.IsSideQuestion {
		if firstMsg.StepIndex != nil && *firstMsg.StepIndex >= details.BranchOrigin.ForkStepIndex {
			return
		}
	}
	rawText := firstMsg.Text
	if rawText == "" {
		rawText = firstMsg.Content
	}
	body, fileNames := splitAttachmentBlock(rawText)
	if firstMsg.VoiceChat != nil || firstMsg.isVoiceTurn || isVoiceTurnMessage(body, fileNames) || strings.TrimSpace(body) == "" {
		return
	}

	if !firstMsg.IsScheduledTask {
		clonedMsgs := make([]CascadeMessageItem, len(details.AllMessages))
		copy(clonedMsgs, details.AllMessages)
		clonedMsgs[firstUserIdx].IsScheduledTask = true
		details.AllMessages = clonedMsgs
	}

	if len(details.TurnOutline) > 0 {
		targetID := details.AllMessages[firstUserIdx].ID
		for i := range details.TurnOutline {
			if details.TurnOutline[i].FirstMessageID == targetID {
				if !details.TurnOutline[i].IsScheduledTask {
					clonedOutline := make([]TurnOutlineItem, len(details.TurnOutline))
					copy(clonedOutline, details.TurnOutline)
					clonedOutline[i].IsScheduledTask = true
					details.TurnOutline = clonedOutline
				}
				break
			}
		}
	}
}

func extractSuggestedResponses(steps []TrajectoryStep, lastUserIdx int, status string) []string {
	if status == "CASCADE_RUN_STATUS_RUNNING" {
		return nil
	}
	for i := len(steps) - 1; i > lastUserIdx && i >= 0; i-- {
		s := steps[i]
		if s.Type == "CORTEX_STEP_TYPE_SUGGESTED_RESPONSES" && s.SuggestedResponses != nil && len(s.SuggestedResponses.Suggestions) > 0 {
			out := make([]string, 0, len(s.SuggestedResponses.Suggestions))
			for _, sg := range s.SuggestedResponses.Suggestions {
				if trimmed := strings.TrimSpace(sg); trimmed != "" {
					out = append(out, trimmed)
				}
			}
			if len(out) > 0 {
				return out
			}
		}
	}
	return nil
}

func extractLatestTaskProgress(steps []TrajectoryStep, lastUserIdx int) *TaskProgressItem {
	for i := len(steps) - 1; i > lastUserIdx && i >= 0; i-- {
		s := steps[i]
		if s.Type == "CORTEX_STEP_TYPE_TASK_BOUNDARY" && s.TaskBoundary != nil {
			return &TaskProgressItem{
				TaskName:    strings.TrimSpace(s.TaskBoundary.TaskName),
				TaskStatus:  strings.TrimSpace(s.TaskBoundary.TaskStatus),
				TaskSummary: strings.TrimSpace(s.TaskBoundary.TaskSummary),
				Mode:        strings.TrimSpace(s.TaskBoundary.Mode),
			}
		}
	}
	return nil
}

func stepDurationLabel(s TrajectoryStep) string {
	startStr := s.Metadata.StartedAt
	if startStr == "" {
		startStr = s.Metadata.CreatedAt
	}
	endStr := s.Metadata.CompletedAt
	if startStr == "" || endStr == "" {
		return ""
	}
	tStart, err1 := time.Parse(time.RFC3339Nano, startStr)
	if err1 != nil {
		tStart, err1 = time.Parse(time.RFC3339, startStr)
	}
	tEnd, err2 := time.Parse(time.RFC3339Nano, endStr)
	if err2 != nil {
		tEnd, err2 = time.Parse(time.RFC3339, endStr)
	}
	if err1 != nil || err2 != nil || tEnd.Before(tStart) {
		return ""
	}
	d := tEnd.Sub(tStart)
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	return fmt.Sprintf("%dm%ds", int(d.Minutes()), int(d.Seconds())%60)
}

func parseStepTimestamp(raw string) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, false
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t, true
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, true
	}
	return time.Time{}, false
}

const (
	stepParseCheckpointStride = 16
	maxStepParseCheckpoints   = 64
)

type stepParseCheckpoint struct {
	stepCount               int
	allMessages             []CascadeMessageItem
	pendingTools            int
	toolNames               []string
	toolDetails             []ToolDetailItem
	pendingThinking         string
	pendingThinkingDuration string
	pendingThinkingBlocks   []ThinkingBlockItem
	pendingFocus            string
	pendingToolsStartedAt   string
	preventToolMerge        bool
	totalToolsCount         int
	turnPlan                *StepPlanItem
	turnPlanAnchorIdx       int
	turnPlanTimestamp       string
	turnStartMsgIdx         int
	turnAnchorTime          time.Time
	turnArtifacts           []ArtifactItem
	seenArtifactURIs        map[string]bool
}

type stepParseCache struct {
	cascadeID   string
	stepHashes  []uint64
	checkpoints []stepParseCheckpoint
}

func cloneCascadeMessagesForMutation(src []CascadeMessageItem) []CascadeMessageItem {
	if len(src) == 0 {
		return nil
	}
	out := make([]CascadeMessageItem, len(src))
	copy(out, src)
	// Clone mutable slices on the trailing tools/error message and the last agent message
	// so flushTools merges, attempt-error merges, and trailing turnArtifacts attachments never
	// mutate an immutable checkpoint snapshot.
	lastIdx := len(out) - 1
	if last := &out[lastIdx]; last.Type == "tools" {
		if len(last.ToolNames) > 0 {
			last.ToolNames = append([]string(nil), last.ToolNames...)
		}
		if len(last.ToolDetails) > 0 {
			last.ToolDetails = append([]ToolDetailItem(nil), last.ToolDetails...)
		}
		if len(last.ThinkingBlocks) > 0 {
			last.ThinkingBlocks = append([]ThinkingBlockItem(nil), last.ThinkingBlocks...)
		}
	}
	for i := lastIdx; i >= 0; i-- {
		if out[i].Type == "agent" {
			if len(out[i].Artifacts) > 0 {
				out[i].Artifacts = append([]ArtifactItem(nil), out[i].Artifacts...)
			}
			break
		}
	}
	return out
}

func longestMatchingHashPrefix(a, b []uint64) int {
	limit := len(a)
	if len(b) < limit {
		limit = len(b)
	}
	i := 0
	for i < limit && a[i] == b[i] {
		i++
	}
	return i
}

// buildTrajectoryMessages folds raw steps into chat messages: user/agent/error messages, with
// consecutive tool steps collapsed into a single "tools" capsule. It also returns the tool total.
func buildTrajectoryMessages(steps []TrajectoryStep) ([]CascadeMessageItem, int) {
	msgs, total, _ := buildTrajectoryMessagesIncremental("", steps, nil, nil)
	return msgs, total
}

func buildTrajectoryMessagesIncremental(
	cascadeID string,
	steps []TrajectoryStep,
	stepHashes []uint64,
	prev *stepParseCache,
) ([]CascadeMessageItem, int, *stepParseCache) {
	var allMessages []CascadeMessageItem
	pendingTools := 0
	var toolNames []string
	var toolDetails []ToolDetailItem
	var pendingThinking string
	var pendingThinkingDuration string
	var pendingThinkingBlocks []ThinkingBlockItem
	var pendingFocus string
	var pendingToolsStartedAt string
	preventToolMerge := false
	totalToolsCount := 0

	// Per-turn live step checklist state (update_steps). One card per turn, updated in place.
	var turnPlan *StepPlanItem
	turnPlanAnchorIdx := -1
	turnPlanTimestamp := ""
	turnStartMsgIdx := 0
	var turnAnchorTime time.Time

	var turnArtifacts []ArtifactItem
	seenArtifactURIs := make(map[string]bool)

	var keptCheckpoints []stepParseCheckpoint
	startIdx := 0
	if prev != nil && prev.cascadeID == cascadeID && len(stepHashes) == len(steps) && len(prev.stepHashes) > 0 && len(prev.checkpoints) > 0 {
		lcp := longestMatchingHashPrefix(prev.stepHashes, stepHashes)
		bestIdx := -1
		for i := range prev.checkpoints {
			if prev.checkpoints[i].stepCount <= lcp {
				bestIdx = i
			} else {
				break
			}
		}
		if bestIdx >= 0 {
			cp := prev.checkpoints[bestIdx]
			startIdx = cp.stepCount
			allMessages = cloneCascadeMessagesForMutation(cp.allMessages)
			pendingTools = cp.pendingTools
			if len(cp.toolNames) > 0 {
				toolNames = append([]string(nil), cp.toolNames...)
			}
			if len(cp.toolDetails) > 0 {
				toolDetails = append([]ToolDetailItem(nil), cp.toolDetails...)
			}
			pendingThinking = cp.pendingThinking
			pendingThinkingDuration = cp.pendingThinkingDuration
			if len(cp.pendingThinkingBlocks) > 0 {
				pendingThinkingBlocks = append([]ThinkingBlockItem(nil), cp.pendingThinkingBlocks...)
			}
			pendingFocus = cp.pendingFocus
			pendingToolsStartedAt = cp.pendingToolsStartedAt
			preventToolMerge = cp.preventToolMerge
			totalToolsCount = cp.totalToolsCount
			if cp.turnPlan != nil {
				tpCopy := *cp.turnPlan
				if len(cp.turnPlan.Items) > 0 {
					tpCopy.Items = append([]StepPlanItemEntry(nil), cp.turnPlan.Items...)
				}
				turnPlan = &tpCopy
			}
			turnPlanAnchorIdx = cp.turnPlanAnchorIdx
			turnPlanTimestamp = cp.turnPlanTimestamp
			turnStartMsgIdx = cp.turnStartMsgIdx
			turnAnchorTime = cp.turnAnchorTime
			if len(cp.turnArtifacts) > 0 {
				turnArtifacts = append([]ArtifactItem(nil), cp.turnArtifacts...)
			}
			if len(cp.seenArtifactURIs) > 0 {
				seenArtifactURIs = make(map[string]bool, len(cp.seenArtifactURIs))
				for k, v := range cp.seenArtifactURIs {
					seenArtifactURIs[k] = v
				}
			}
			keptCheckpoints = append(keptCheckpoints, prev.checkpoints[:bestIdx+1]...)
		}
	}

	// Adaptive checkpoint budget: keep normal sessions (<= 2048 steps) identical while
	// preventing 10k-50k step cold parses from taking hundreds of deep-clone checkpoints
	// and pinning multi-hundred-MB ToolDetails clones inside stepParseCache.
	effectiveCheckpointStride := stepParseCheckpointStride
	checkpointRetentionCap := maxStepParseCheckpoints
	if len(steps) > 2048 {
		if adaptive := len(steps) / 16; adaptive > effectiveCheckpointStride {
			effectiveCheckpointStride = adaptive
		}
		checkpointRetentionCap = 12
	}
	tailFineCheckpointStart := len(steps) - stepParseCheckpointStride*4

	recordCheckpoint := func(stepCount int) {
		if len(stepHashes) != len(steps) || stepCount <= 0 || stepCount >= len(steps) {
			return
		}
		if len(keptCheckpoints) > 0 && keptCheckpoints[len(keptCheckpoints)-1].stepCount == stepCount {
			return
		}
		var tpCopy *StepPlanItem
		if turnPlan != nil {
			cp := *turnPlan
			if len(turnPlan.Items) > 0 {
				cp.Items = append([]StepPlanItemEntry(nil), turnPlan.Items...)
			}
			tpCopy = &cp
		}
		var seenCopy map[string]bool
		if len(seenArtifactURIs) > 0 {
			seenCopy = make(map[string]bool, len(seenArtifactURIs))
			for k, v := range seenArtifactURIs {
				seenCopy[k] = v
			}
		}
		keptCheckpoints = append(keptCheckpoints, stepParseCheckpoint{
			stepCount:               stepCount,
			allMessages:             cloneCascadeMessagesForMutation(allMessages),
			pendingTools:            pendingTools,
			toolNames:               append([]string(nil), toolNames...),
			toolDetails:             append([]ToolDetailItem(nil), toolDetails...),
			pendingThinking:         pendingThinking,
			pendingThinkingDuration: pendingThinkingDuration,
			pendingThinkingBlocks:   append([]ThinkingBlockItem(nil), pendingThinkingBlocks...),
			pendingFocus:            pendingFocus,
			pendingToolsStartedAt:   pendingToolsStartedAt,
			preventToolMerge:        preventToolMerge,
			totalToolsCount:         totalToolsCount,
			turnPlan:                tpCopy,
			turnPlanAnchorIdx:       turnPlanAnchorIdx,
			turnPlanTimestamp:       turnPlanTimestamp,
			turnStartMsgIdx:         turnStartMsgIdx,
			turnAnchorTime:          turnAnchorTime,
			turnArtifacts:           append([]ArtifactItem(nil), turnArtifacts...),
			seenArtifactURIs:        seenCopy,
		})
		capLimit := checkpointRetentionCap
		if len(toolDetails)+len(pendingThinkingBlocks) > 512 && capLimit > 4 {
			// Giant single-turn tool batch: keep only the newest 4 checkpoints to avoid
			// pinning dozens of multi-thousand-element ToolDetails clones in memory.
			capLimit = 4
		}
		if len(keptCheckpoints) > capLimit {
			if capLimit <= 4 {
				keptCheckpoints = append([]stepParseCheckpoint(nil), keptCheckpoints[len(keptCheckpoints)-capLimit:]...)
			} else {
				// Retain the newest half + keep the earliest boundary stride so long chats stay bounded.
				half := capLimit / 2
				trimmed := make([]stepParseCheckpoint, 0, capLimit)
				for i := 0; i < len(keptCheckpoints)-half; i += 2 {
					trimmed = append(trimmed, keptCheckpoints[i])
				}
				trimmed = append(trimmed, keptCheckpoints[len(keptCheckpoints)-half:]...)
				keptCheckpoints = trimmed
			}
		}
	}

	addTurnArtifact := func(art ArtifactItem) {
		norm := normalizeArtifactURI(art.URI)
		if norm == "" {
			return
		}
		dedupKey := normalizeURI(norm)
		if dedupKey == "" {
			dedupKey = norm
		}
		if seenArtifactURIs[dedupKey] {
			return
		}
		seenArtifactURIs[dedupKey] = true
		art.URI = norm
		turnArtifacts = append(turnArtifacts, art)
	}

	flushTools := func() {
		if pendingTools == 0 && pendingThinking == "" && len(pendingThinkingBlocks) == 0 {
			return
		}
		// Antigravity 2.35 parity: merge adjacent tool/thinking sections when there was no
		// intervening user-visible output between them instead of emitting duplicate capsules.
		if !preventToolMerge && len(allMessages) > 0 && allMessages[len(allMessages)-1].Type == "tools" {
			prev := &allMessages[len(allMessages)-1]
			prev.ToolCount += pendingTools
			prev.ToolNames = append(prev.ToolNames, toolNames...)
			prev.ToolDetails = append(prev.ToolDetails, toolDetails...)
			if len(pendingThinkingBlocks) > 0 {
				prev.ThinkingBlocks = append(prev.ThinkingBlocks, pendingThinkingBlocks...)
			}
			if pendingThinking != "" {
				if prev.Thinking != "" {
					prev.Thinking += "\n\n" + pendingThinking
				} else {
					prev.Thinking = pendingThinking
				}
			}
			if pendingThinkingDuration != "" {
				prev.ThinkingDuration = pendingThinkingDuration
			}
			if pendingFocus != "" {
				prev.FocusText = pendingFocus
			}
			if prev.StartedAt == "" && pendingToolsStartedAt != "" {
				prev.StartedAt = pendingToolsStartedAt
			}
			if prev.ToolCount > 0 {
				prev.Text = fmt.Sprintf("已思考并执行 %d 项操作", prev.ToolCount)
			} else {
				prev.Text = "💭 已深度思考"
			}
			prev.Content = prev.Text
			pendingTools = 0
			toolNames = nil
			toolDetails = nil
			pendingThinking = ""
			pendingThinkingDuration = ""
			pendingThinkingBlocks = nil
			pendingToolsStartedAt = ""
			return
		}
		text := "💭 已深度思考"
		if pendingTools > 0 {
			text = fmt.Sprintf("已思考并执行 %d 项操作", pendingTools)
		}
		toolsStartedAt := pendingToolsStartedAt
		item := CascadeMessageItem{
			ID:               fmt.Sprintf("tools-%d", len(allMessages)),
			Type:             "tools",
			Role:             "tools",
			Text:             text,
			Content:          text,
			ToolCount:        pendingTools,
			ToolNames:        toolNames,
			ToolDetails:      toolDetails,
			Thinking:         pendingThinking,
			ThinkingDuration: pendingThinkingDuration,
			ThinkingBlocks:   pendingThinkingBlocks,
			FocusText:        pendingFocus,
			StartedAt:        toolsStartedAt,
		}
		allMessages = append(allMessages, item)
		preventToolMerge = false
		pendingTools = 0
		toolNames = nil
		toolDetails = nil
		pendingThinking = ""
		pendingThinkingDuration = ""
		pendingThinkingBlocks = nil
		pendingToolsStartedAt = ""
	}

	// insertTurnPlan inserts the turn's latest StepPlanItem at the desktop-aligned slot:
	// immediately before the trailing tools group (and before any trailing final agent reply)
	// so it sits directly above the live focus/elapsed status line while running and collapses
	// cleanly in-place when the turn finishes.
	insertTurnPlan := func() {
		if turnPlan == nil || len(turnPlan.Items) == 0 {
			return
		}
		planCopy := *turnPlan
		planCopy.Items = append([]StepPlanItemEntry(nil), turnPlan.Items...)
		fallback := stepPlanFallbackText(&planCopy)
		planMsg := CascadeMessageItem{
			ID:        fmt.Sprintf("step-plan-%d", planCopy.AnchorStepIndex),
			Type:      "step_plan",
			Role:      "assistant",
			Text:      fallback,
			Content:   fallback,
			StepPlan:  &planCopy,
			Timestamp: turnPlanTimestamp,
		}

		pos := len(allMessages)
		for pos > turnStartMsgIdx && allMessages[pos-1].Type == "agent" {
			pos--
		}
		if pos > turnStartMsgIdx && allMessages[pos-1].Type == "tools" {
			pos--
		}
		if pos >= len(allMessages) {
			allMessages = append(allMessages, planMsg)
		} else {
			allMessages = append(allMessages, CascadeMessageItem{})
			copy(allMessages[pos+1:], allMessages[pos:])
			allMessages[pos] = planMsg
		}
		turnPlan = nil
		turnPlanAnchorIdx = -1
		turnPlanTimestamp = ""
	}

	lookaheadOpen := false
	for idx := startIdx; idx < len(steps); idx++ {
		s := steps[idx]
		stepType := s.Type
		if stepType == "CORTEX_STEP_TYPE_USER_INPUT" || stepType == "CORTEX_STEP_TYPE_PLANNER_RESPONSE" {
			lookaheadOpen = false
		}
		if !lookaheadOpen && idx > startIdx {
			shouldCheckpoint := false
			if len(steps) <= 2048 || idx >= tailFineCheckpointStart {
				shouldCheckpoint = (stepType == "CORTEX_STEP_TYPE_USER_INPUT" || idx%stepParseCheckpointStride == 0)
			} else if stepType == "CORTEX_STEP_TYPE_USER_INPUT" {
				lastCP := 0
				if len(keptCheckpoints) > 0 {
					lastCP = keptCheckpoints[len(keptCheckpoints)-1].stepCount
				}
				shouldCheckpoint = (idx-lastCP >= effectiveCheckpointStride)
			} else if idx%effectiveCheckpointStride == 0 {
				shouldCheckpoint = true
			}
			if shouldCheckpoint {
				recordCheckpoint(idx)
			}
		}

		// Extract any artifacts created or edited in this step
		for _, art := range extractArtifactsFromStep(s) {
			addTurnArtifact(art)
		}

		if stepType == "CORTEX_STEP_TYPE_USER_INPUT" {
			flushTools()
			insertTurnPlan()
			pendingFocus = ""
			pendingToolsStartedAt = ""
			turnArtifacts = nil
			seenArtifactURIs = make(map[string]bool)
			text, slashCommands := s.UserInput.ExtractTextAndSlashCommands()
			quotes := s.UserInput.ExtractQuotes()
			if len(quotes) > 0 {
				text = strings.TrimLeft(text, " \t")
			}

			var mediaList []string
			var userImageURLs []string
			seenMedia := make(map[string]bool)
			seenURL := make(map[string]bool)

			addMedia := func(m string) {
				m = strings.TrimSpace(m)
				if m != "" && !seenMedia[m] {
					seenMedia[m] = true
					mediaList = append(mediaList, m)
				}
			}
			addImageURL := func(u string) {
				u = strings.TrimSpace(u)
				if u != "" && !seenURL[u] {
					seenURL[u] = true
					userImageURLs = append(userImageURLs, u)
				}
			}

			var nonImageMediaFiles []string
			if s.UserInput != nil {
				if len(s.UserInput.Media) > 0 {
					for _, m := range s.UserInput.Media {
						isImg := isImageMedia(m.URI, m.MimeType) || m.Thumbnail != "" || m.InlineData != ""
						if isImg {
							if m.URI != "" && isImageMedia(m.URI, m.MimeType) {
								addImageURL(m.URI)
							}
							if m.Thumbnail != "" {
								addMedia(m.Thumbnail)
							} else if m.InlineData != "" {
								addMedia(m.InlineData)
							}
						} else if m.URI != "" {
							nonImageMediaFiles = append(nonImageMediaFiles, m.URI)
						}
					}
				}
				if len(s.UserInput.Images) > 0 {
					for _, img := range s.UserInput.Images {
						if img.Base64Data != "" {
							addMedia(img.Base64Data)
						}
					}
				}
			}

			// If text does not already contain an attachment block, but non-image media files exist,
			// synthesize the attachment block so clients parse them as file cards!
			if len(nonImageMediaFiles) > 0 && !hasAttachmentHeader(text) {
				var lines []string
				lines = append(lines, attachmentHeader)
				for _, rawURI := range nonImageMediaFiles {
					filePath := uriToFilePath(rawURI)
					base := filepath.Base(filePath)
					ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(base)), ".")
					sizeStr := "已上传"
					if st, err := os.Stat(filePath); err == nil && st.Size() > 0 {
						sizeStr = humanSize(st.Size())
					}
					lines = append(lines, fmt.Sprintf("- %s (%s, %s)", filePath, ext, sizeStr))
				}
				if strings.TrimSpace(text) == "" {
					text = strings.Join(lines, "\n")
				} else {
					text = strings.TrimRight(text, "\n") + "\n\n" + strings.Join(lines, "\n")
				}
			}

			// Also extract any image URLs or MEDIA: tags from user input text
			for _, u := range extractImageURLsFromText(text) {
				addImageURL(u)
			}

			trimmed := strings.TrimSpace(text)
			isSystemApproval := strings.HasPrefix(trimmed, "Comments on artifact URI:") || strings.Contains(trimmed, "The user has approved this document")

			userTS := strings.TrimSpace(s.Metadata.CreatedAt)
			if userTS == "" {
				userTS = strings.TrimSpace(s.Metadata.StartedAt)
			}
			if (trimmed != "" && !isSystemApproval) || len(mediaList) > 0 || len(userImageURLs) > 0 || len(nonImageMediaFiles) > 0 || len(quotes) > 0 {
				stepIdx := idx
				if t, ok := parseStepTimestamp(userTS); ok {
					turnAnchorTime = t
				} else {
					turnAnchorTime = time.Time{}
				}
				allMessages = append(allMessages, CascadeMessageItem{
					ID:              fmt.Sprintf("step-%d", idx),
					Type:            "user",
					Role:            "user",
					Text:            text,
					Content:         text,
					StepIndex:       &stepIdx,
					Media:           mediaList,
					ImageURLs:       userImageURLs,
					SlashCommands:   slashCommands,
					Quotes:          quotes,
					Timestamp:       userTS,
					ClientMessageID: s.UserInput.ResolvedClientMessageID(),
					isVoiceTurn:     s.UserInput.HasTag("voice_turn"),
				})
			} else if isSystemApproval {
				// System approval/Proceed resumes the turn after human review; advance turnAnchorTime so
				// user review wait time is excluded from the next AI reply's duration.
				if t, ok := parseStepTimestamp(userTS); ok && (turnAnchorTime.IsZero() || t.After(turnAnchorTime)) {
					turnAnchorTime = t
				}
			}
			turnStartMsgIdx = len(allMessages)
		} else if stepType == "CORTEX_STEP_TYPE_PLANNER_RESPONSE" {
			respText := ""
			if s.PlannerResponse != nil {
				respText = CleanInternalSystemMessage(s.PlannerResponse.Response)
				th := strings.TrimSpace(s.PlannerResponse.RawThinking)
				if th == "" {
					th = strings.TrimSpace(s.PlannerResponse.Thinking)
				}
				if th != "" {
					if pendingThinking == "" {
						pendingThinking = th
					} else {
						pendingThinking += "\n\n" + th
					}
					td := strings.TrimSpace(s.PlannerResponse.ThinkingDuration)
					if td != "" {
						pendingThinkingDuration = td
					}
					tbStatus := "done"
					if isStepActiveStatus(s.Status) && respText == "" && td == "" && len(s.PlannerResponse.ToolCalls) == 0 {
						tbStatus = "running"
					}
					pendingThinkingBlocks = append(pendingThinkingBlocks, ThinkingBlockItem{
						StepIndex: idx,
						Text:      th,
						Duration:  td,
						Status:    tbStatus,
					})
					if pendingToolsStartedAt == "" {
						pendingToolsStartedAt = stepStartTimestamp(s)
					}
				}
				// Antigravity 2.41 parity: while a PLANNER_RESPONSE step is actively streaming a batch
				// of toolCalls before execution steps materialize, surface live "Preparing" tool items
				// so long batches never appear stalled. Deduplicate against any child steps already present.
				if isStepActiveStatus(s.Status) && respText == "" && len(s.PlannerResponse.ToolCalls) > 0 {
					lookaheadOpen = true
					prepDetails := buildPreparingToolDetails(steps, idx, s.PlannerResponse.ToolCalls)
					if len(prepDetails) > 0 {
						if pendingToolsStartedAt == "" {
							pendingToolsStartedAt = stepStartTimestamp(s)
						}
						for _, d := range prepDetails {
							pendingTools++
							totalToolsCount++
							toolNames = append(toolNames, d.Name)
							toolDetails = append(toolDetails, d)
						}
					}
				}
			}

			if respText != "" {
				flushTools()
				pendingFocus = ""
				modelID, modelName := generatorModelOf(s)

				// Extract image URLs
				imgURLs := extractImageURLsFromText(respText)

				// Extract any referenced artifacts in text
				for _, art := range extractArtifactsFromText(respText) {
					addTurnArtifact(art)
				}

				var msgArtifacts []ArtifactItem
				if len(turnArtifacts) > 0 {
					msgArtifacts = append([]ArtifactItem(nil), turnArtifacts...)
					turnArtifacts = nil
					seenArtifactURIs = make(map[string]bool)
				}

				stepIdx := idx
				completedAt := strings.TrimSpace(s.Metadata.CompletedAt)
				agentTS := completedAt
				if agentTS == "" {
					agentTS = strings.TrimSpace(s.Metadata.CreatedAt)
				}
				var durationMs int64
				if !isStepActiveStatus(s.Status) || completedAt != "" {
					if endT, okEnd := parseStepTimestamp(agentTS); okEnd {
						startT := turnAnchorTime
						if startT.IsZero() {
							if createdT, okCr := parseStepTimestamp(s.Metadata.CreatedAt); okCr {
								startT = createdT
							}
						}
						if !startT.IsZero() && endT.After(startT) {
							d := endT.Sub(startT).Milliseconds()
							if d > 0 && d < 24*60*60*1000 {
								durationMs = d
							}
						}
						turnAnchorTime = endT
					}
				}
				allMessages = append(allMessages, CascadeMessageItem{
					ID:          fmt.Sprintf("step-%d", idx),
					Type:        "agent",
					Role:        "assistant",
					Text:        respText,
					Content:     respText,
					StepIndex:   &stepIdx,
					ImageURLs:   imgURLs,
					Artifacts:   msgArtifacts,
					Model:       modelID,
					ModelName:   modelName,
					Timestamp:   agentTS,
					CompletedAt: completedAt,
					DurationMs:  durationMs,
				})
			}
		} else if stepType == "CORTEX_STEP_TYPE_NOTIFY_USER" && s.NotifyUser != nil {
			notifyText := CleanInternalSystemMessage(s.NotifyUser.NotificationContent)
			if notifyText != "" {
				flushTools()
				pendingFocus = ""
				modelID, modelName := generatorModelOf(s)
				imgURLs := extractImageURLsFromText(notifyText)
				for _, art := range extractArtifactsFromText(notifyText) {
					addTurnArtifact(art)
				}
				var msgArtifacts []ArtifactItem
				if len(turnArtifacts) > 0 {
					msgArtifacts = append([]ArtifactItem(nil), turnArtifacts...)
					turnArtifacts = nil
					seenArtifactURIs = make(map[string]bool)
				}
				stepIdx := idx
				completedAt := strings.TrimSpace(s.Metadata.CompletedAt)
				agentTS := completedAt
				if agentTS == "" {
					agentTS = strings.TrimSpace(s.Metadata.CreatedAt)
				}
				var durationMs int64
				if !isStepActiveStatus(s.Status) || completedAt != "" {
					if endT, okEnd := parseStepTimestamp(agentTS); okEnd {
						startT := turnAnchorTime
						if startT.IsZero() {
							if createdT, okCr := parseStepTimestamp(s.Metadata.CreatedAt); okCr {
								startT = createdT
							}
						}
						if !startT.IsZero() && endT.After(startT) {
							d := endT.Sub(startT).Milliseconds()
							if d > 0 && d < 24*60*60*1000 {
								durationMs = d
							}
						}
						turnAnchorTime = endT
					}
				}
				allMessages = append(allMessages, CascadeMessageItem{
					ID:          fmt.Sprintf("step-%d", idx),
					Type:        "agent",
					Role:        "assistant",
					Text:        notifyText,
					Content:     notifyText,
					StepIndex:   &stepIdx,
					ImageURLs:   imgURLs,
					Artifacts:   msgArtifacts,
					Model:       modelID,
					ModelName:   modelName,
					Timestamp:   agentTS,
					CompletedAt: completedAt,
					DurationMs:  durationMs,
				})
			}
		} else if stepType == stepTypeInvokeSubagent {
			// 与桌面端一致：在调用位置内联展示每个子代理的卡片，而不是折进「已执行 N 项操作」
			subs := subagentsOfStep(s, idx)
			if len(subs) == 0 {
				continue
			}
			flushTools()
			for _, sa := range subs {
				sa := sa
				stepIdx := idx
				label := sa.Role
				if label == "" {
					label = sa.TypeName
				}
				allMessages = append(allMessages, CascadeMessageItem{
					ID:        "subagent-" + sa.ConversationID,
					Type:      "subagent",
					Role:      "subagent",
					Text:      label,
					Content:   label,
					StepIndex: &stepIdx,
					Subagent:  &sa,
					Timestamp: s.Metadata.CreatedAt,
				})
			}
		} else if extractToolNameFromStep(s) == "run_workflow" {
			// Antigravity 2.26+ 动态多智能体工作流：内联独立呈现工作流阶段卡片与结构化产物
			flushTools()
			wf := parseWorkflowFromStep(s, idx)
			if wf != nil {
				stepIdx := idx
				label := wf.Description
				if label == "" {
					label = "动态工作流任务"
				}
				allMessages = append(allMessages, CascadeMessageItem{
					ID:        fmt.Sprintf("workflow-step-%d", idx),
					Type:      "workflow",
					Role:      "assistant",
					Text:      label,
					Content:   label,
					StepIndex: &stepIdx,
					Workflow:  wf,
					Timestamp: s.Metadata.CreatedAt,
				})
			}
		} else if stepType == "CORTEX_STEP_TYPE_ERROR_MESSAGE" {
			if !isUserVisibleError(s) {
				continue
			}
			flushTools()
			rawErrText := extractErrorText(s)

			if len(allMessages) > 0 && allMessages[len(allMessages)-1].Type == "error" {
				if merged, ok := tryMergeAttemptErrors(allMessages[len(allMessages)-1], rawErrText); ok {
					allMessages[len(allMessages)-1] = merged
					continue
				}
			}

			parsed := parseAttemptError(rawErrText)
			formatted := rawErrText
			if parsed.isAttempt {
				formatted = formatAttemptError(parsed.prefix, parsed.attempt, parsed.maxAttempts, parsed.baseError)
			}
			errKind := ClassifyErrorKind(rawErrText)

			allMessages = append(allMessages, CascadeMessageItem{
				ID:           fmt.Sprintf("step-%d", idx),
				Type:         "error",
				Role:         "error",
				Text:         formatted,
				Content:      formatted,
				AttemptCount: parsed.attempt,
				MaxAttempts:  parsed.maxAttempts,
				Timestamp:    s.Metadata.CreatedAt,
				ErrorKind:    errKind,
				IsOverflow:   errKind == "context_overflow",
			})
			preventToolMerge = false
		} else if stepType == "CORTEX_STEP_TYPE_SYSTEM_MESSAGE" {
			if isSideQuestionBoundaryStep(s) || isForkNoticeStep(s) {
				flushTools()
				insertTurnPlan()
				pendingFocus = ""
				pendingToolsStartedAt = ""
				turnArtifacts = nil
				seenArtifactURIs = make(map[string]bool)
				preventToolMerge = true
				turnStartMsgIdx = len(allMessages)
			}
			continue
		} else if stepType == "CORTEX_STEP_TYPE_SUGGESTED_RESPONSES" {
			// 快捷回复建议不折进工具执行胶囊，统一挂载到 TrajectoryDetails.SuggestedResponses
			continue
		} else if stepType == "CORTEX_STEP_TYPE_CONFIG" {
			// Antigravity 2.38.0 internal prompt/tool config snapshot/delta step; never surface as a tool bubble.
			continue
		} else if stepType == "CORTEX_STEP_TYPE_ASK_QUESTION" || s.AskQuestion != nil {
			// 与桌面端一致：已回答的 ask_question 独立内联展示为问答卡片；等待回答态由 PendingInteraction 卡片承载，绝不折入工具批
			if aq := extractAnsweredQuestionFromStep(s, idx); aq != nil {
				flushTools()
				fallback := answeredQuestionFallbackText(aq)
				stepIdx := idx
				// Exclude time spent waiting for the user to answer ask_question from the next AI reply's duration.
				resumeTS := strings.TrimSpace(s.Metadata.CompletedAt)
				if resumeTS == "" {
					resumeTS = strings.TrimSpace(s.Metadata.CreatedAt)
				}
				if t, ok := parseStepTimestamp(resumeTS); ok && (turnAnchorTime.IsZero() || t.After(turnAnchorTime)) {
					turnAnchorTime = t
				}
				allMessages = append(allMessages, CascadeMessageItem{
					ID:               fmt.Sprintf("ask-question-%d", idx),
					Type:             "ask_question",
					Role:             "assistant",
					Text:             fallback,
					Content:          fallback,
					StepIndex:        &stepIdx,
					AnsweredQuestion: aq,
					Timestamp:        s.Metadata.CreatedAt,
				})
			}
			continue
		} else if isUpdateStepsStep(s) {
			// 与桌面端一致：update_steps 原地更新本轮步骤清单卡片，不计入普通工具执行计数
			if p := extractStepPlanFromStep(s, idx); p != nil {
				if turnPlanAnchorIdx < 0 {
					turnPlanAnchorIdx = idx
					turnPlanTimestamp = s.Metadata.CreatedAt
				}
				p.AnchorStepIndex = turnPlanAnchorIdx
				turnPlan = p
			}
			continue
		} else if isUpdateFocusStep(s) {
			// 与桌面端一致：update_focus 驱动实时状态摘要与计时，不计入普通工具执行计数
			if f := extractFocusFromStep(s); f != "" {
				pendingFocus = f
				if pendingToolsStartedAt == "" {
					pendingToolsStartedAt = stepStartTimestamp(s)
				}
			}
			continue
		} else if s.McpTool != nil && s.McpTool.AppView != nil && strings.TrimSpace(s.McpTool.AppView.ResourceURI) != "" {
			// Antigravity 2.37.0 parity: surface interactive MCP App views inline instead of hiding
			// them (or adjacent agent replies) inside a collapsed "Worked for" tools batch.
			flushTools()
			embedSrc := strings.TrimSpace(s.McpTool.AppView.ResourceURI)
			if strings.HasPrefix(strings.ToLower(embedSrc), "ui://") {
				if srv := strings.TrimSpace(s.McpTool.ServerName); srv != "" && !strings.Contains(embedSrc, "serverName=") {
					basePart, fragPart, hasHash := strings.Cut(embedSrc, "#")
					sep := "?"
					if strings.Contains(basePart, "?") {
						sep = "&"
					}
					embedSrc = basePart + sep + "serverName=" + url.QueryEscape(srv)
					if hasHash {
						embedSrc += "#" + fragPart
					}
				}
				// Scope each MCP App embed URI by cascadeId + step index so client caches & gateway hydration
				// stay isolated across conversations and turns without introducing an extra '&' query separator.
				if cid := strings.TrimSpace(cascadeID); cid != "" {
					embedSrc = appendMcpAppScopeFragment(embedSrc, cid, idx)
				}
			}
			embedTitle := strings.TrimSpace(s.McpTool.ToolName)
			if embedTitle == "" && s.McpTool.ToolCall != nil {
				embedTitle = strings.TrimSpace(s.McpTool.ToolCall.Name)
			}
			if embedTitle == "" {
				embedTitle = strings.TrimSpace(s.McpTool.ServerName)
			}
			if embedTitle == "" {
				embedTitle = "MCP App"
			}
			escAttr := func(v string) string {
				v = strings.ReplaceAll(v, "&", "&amp;")
				v = strings.ReplaceAll(v, `"`, "&quot;")
				v = strings.ReplaceAll(v, "<", "&lt;")
				v = strings.ReplaceAll(v, ">", "&gt;")
				return v
			}
			embedTag := fmt.Sprintf(`<agent-embed src="%s" title="%s"></agent-embed>`, escAttr(embedSrc), escAttr(embedTitle))
			stepIdx := idx
			allMessages = append(allMessages, CascadeMessageItem{
				ID:        fmt.Sprintf("mcp-app-step-%d", idx),
				Type:      "agent",
				Role:      "assistant",
				Text:      embedTag,
				Content:   embedTag,
				StepIndex: &stepIdx,
				Timestamp: s.Metadata.CreatedAt,
			})
		} else if strings.HasPrefix(stepType, "CORTEX_STEP_TYPE_") && stepType != "CORTEX_STEP_TYPE_SYSTEM_MESSAGE" && stepType != "CORTEX_STEP_TYPE_ERROR_MESSAGE" {
			// If this tool step paused for explicit user approval (RequestedInteraction), exclude the human
			// wait interval from the next AI reply's duration by advancing turnAnchorTime to when execution
			// actually resumed (StartedAt > CreatedAt) or completed.
			if s.RequestedInteraction != nil && !isStepActiveStatus(s.Status) {
				createdT, hasCreated := parseStepTimestamp(s.Metadata.CreatedAt)
				var resumeT time.Time
				if startedT, okS := parseStepTimestamp(s.Metadata.StartedAt); okS && (!hasCreated || startedT.After(createdT)) {
					resumeT = startedT
				} else if completedT, okC := parseStepTimestamp(s.Metadata.CompletedAt); okC {
					resumeT = completedT
				}
				if !resumeT.IsZero() && (turnAnchorTime.IsZero() || resumeT.After(turnAnchorTime)) {
					turnAnchorTime = resumeT
				}
			}
			detail, visible := buildToolDetailItem(s, idx)
			if !visible {
				continue
			}
			if pendingToolsStartedAt == "" {
				pendingToolsStartedAt = stepStartTimestamp(s)
			}
			pendingTools++
			totalToolsCount++
			toolNames = append(toolNames, detail.Name)
			toolDetails = append(toolDetails, detail)
		}
	}

	flushTools()
	insertTurnPlan()

	// If there are still unconsumed artifacts in this turn, attach them to the last agent message
	if len(turnArtifacts) > 0 && len(allMessages) > 0 {
		for i := len(allMessages) - 1; i >= 0; i-- {
			if allMessages[i].Type == "agent" {
				existingURIs := make(map[string]bool)
				for _, ea := range allMessages[i].Artifacts {
					existingURIs[ea.URI] = true
				}
				for _, art := range turnArtifacts {
					if !existingURIs[art.URI] {
						allMessages[i].Artifacts = append(allMessages[i].Artifacts, art)
						existingURIs[art.URI] = true
					}
				}
				break
			}
		}
	}

	// Guard against upstream trajectories emitting duplicate client_message_id on multiple
	// user steps (e.g. upstream retries/checkpoints/forks), which would otherwise collide on
	// mobile clients' "user-cid-<cid>" Compose LazyColumn / SwiftUI list keys. Keep the first
	// occurrence intact so incremental checkpoints remain stable, and clear subsequent duplicates
	// so they fall back cleanly to their unique "step-<idx>" ID.
	if len(allMessages) > 1 {
		var seenClientMsgIDs map[string]struct{}
		for i := range allMessages {
			cid := strings.TrimSpace(allMessages[i].ClientMessageID)
			if cid == "" {
				continue
			}
			if seenClientMsgIDs == nil {
				seenClientMsgIDs = make(map[string]struct{}, 8)
			}
			if _, dup := seenClientMsgIDs[cid]; dup {
				allMessages[i].ClientMessageID = ""
			} else {
				seenClientMsgIDs[cid] = struct{}{}
			}
		}
	}

	var nextCache *stepParseCache
	if len(stepHashes) == len(steps) && len(keptCheckpoints) > 0 {
		nextCache = &stepParseCache{
			cascadeID:   cascadeID,
			stepHashes:  stepHashes,
			checkpoints: keptCheckpoints,
		}
	}
	return allMessages, totalToolsCount, nextCache
}
