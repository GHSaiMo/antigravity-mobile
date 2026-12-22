package proxy

import (
	"compress/flate"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/logx"
)

const (
	streamInitialStepWindow = 120
	maxCascadeStepsPageSize = 500
)

// streamRunningKeepaliveInterval bounds silent periods while RUNNING so proxies/tunnels stay alive across >5 min thinking.
var streamRunningKeepaliveInterval = 25 * time.Second

// streamPingInterval controls WebSocket control ping cadence in the decoupled per-connection writer loop.
var streamPingInterval = 20 * time.Second

// StreamUpdatePayload represents a real-time event pushed over WebSocket.
type StreamUpdatePayload struct {
	Type                    string                 `json:"type"` // "init", "update", "noop", "progress", "retry", "error"
	Rev                     uint64                 `json:"rev,omitempty"`
	CascadeID               string                 `json:"cascadeId"`
	Title                   string                 `json:"title,omitempty"`
	Status                  string                 `json:"status"`
	HasError                bool                   `json:"hasError"`
	Error                   string                 `json:"error,omitempty"`
	ErrorMessage            string                 `json:"errorMessage,omitempty"`
	ProgressStage           string                 `json:"progressStage,omitempty"`   // "connecting" | "loading_trajectory" | "paging_steps" | "parsing" | "syncing_meta"
	ProgressPercent         int                    `json:"progressPercent,omitempty"` // 0..100
	ProgressDetail          string                 `json:"progressDetail,omitempty"`
	LoadedSteps             int                    `json:"loadedSteps,omitempty"`
	ExpectedSteps           int                    `json:"expectedSteps,omitempty"`
	BytesLoaded             int64                  `json:"bytesLoaded,omitempty"`
	Duration                string                 `json:"duration"`
	TotalSteps              int                    `json:"totalSteps"`
	StepsOffset             int                    `json:"stepsOffset,omitempty"`
	HasMoreSteps            bool                   `json:"hasMoreSteps,omitempty"`
	TotalTools              int                    `json:"totalTools"`
	TotalMessages           int                    `json:"totalMessages"`
	HasMore                 bool                   `json:"hasMore"`
	NextOffset              int                    `json:"nextOffset"`
	WorkspaceURI            string                 `json:"workspaceUri"`
	Steps                   []TrajectoryStep       `json:"steps,omitempty"`
	Messages                []CascadeMessageItem   `json:"messages,omitempty"`
	TurnOutline             []TurnOutlineItem      `json:"turnOutline,omitempty"`
	QueuedMessages          []QueuedMessageItem    `json:"queuedMessages"`
	QueueMode               string                 `json:"queueMode,omitempty"`
	ManagedQueueEnabled     bool                   `json:"managedQueueEnabled"`
	DeliveryStrategy        string                 `json:"deliveryStrategy,omitempty"`
	RunningTasks            []RunningTaskItem      `json:"runningTasks,omitempty"`
	Subagents               []SubagentItem         `json:"subagents,omitempty"`
	HasRunningSubagents     bool                   `json:"hasRunningSubagents,omitempty"`
	ParentConversation      string                 `json:"parentConversationId,omitempty"`
	SubagentRole            string                 `json:"subagentRole,omitempty"`
	SubagentModel           string                 `json:"subagentModel,omitempty"`
	BranchOrigin            *SideQuestionOrigin    `json:"branchOrigin,omitempty"`
	SideQuestions           []SideQuestionCardItem `json:"sideQuestions,omitempty"`
	IsFullSnapshot          bool                   `json:"isFullSnapshot"`
	CascadeConfigRaw        string                 `json:"cascadeConfigRaw,omitempty"`
	CanProceed              bool                   `json:"canProceed"`
	ProceedDismissed        bool                   `json:"proceedDismissed,omitempty"`
	ErrorDismissed          bool                   `json:"errorDismissed,omitempty"`
	InteractionDismissed    bool                   `json:"interactionDismissed,omitempty"`
	AttentionDismissed      bool                   `json:"attentionDismissed,omitempty"`
	AttentionRev            int64                  `json:"attentionRev,omitempty"`
	ProceedArtifactURI      string                 `json:"proceedArtifactUri,omitempty"`
	PendingInteraction      *PendingInteraction    `json:"pendingInteraction,omitempty"`
	ActiveModel             string                 `json:"activeModel,omitempty"`
	ActiveModelName         string                 `json:"activeModelName,omitempty"`
	ModelDisplayName        string                 `json:"modelDisplayName,omitempty"`
	DesktopActiveModel      string                 `json:"desktopActiveModel,omitempty"`
	DesktopActiveModelName  string                 `json:"desktopActiveModelName,omitempty"`
	StartedAt               string                 `json:"startedAt,omitempty"`
	Swarm                   *SwarmBrief            `json:"swarm,omitempty"`
	ContextMeter            *ContextMeterItem      `json:"contextMeter,omitempty"`
	SuggestedResponses      []string               `json:"suggestedResponses,omitempty"`
	SuggestedResponseSource string                 `json:"suggestedResponseSource,omitempty"`
	TaskProgress            *TaskProgressItem      `json:"taskProgress,omitempty"`
	ActiveFocus             string                 `json:"activeFocus,omitempty"`
	ActiveFocusStarted      string                 `json:"activeFocusStartedAt,omitempty"`
	ActivePlan              *StepPlanItem          `json:"activePlan,omitempty"`
	LiveTextTranslations    map[string]string      `json:"liveTextTranslations,omitempty"`
	IsScheduledTask         bool                   `json:"isScheduledTask,omitempty"`
	IsCloud                 bool                   `json:"isCloud,omitempty"`
	GuestShare              *GuestShareStreamMeta  `json:"guestShare,omitempty"`
	CIRuns                  []CIRunItem            `json:"ciRuns,omitempty"`

	// Delta framing, only set for clients that connect with delta=1 (see streamDeltaState).
	Delta      bool     `json:"delta,omitempty"`
	MessageIDs []string `json:"messageIds,omitempty"`
	StepsFrom  *int     `json:"stepsFrom,omitempty"`
}

// Fingerprint computes a fast signature to detect changes and prevent redundant pushes.
func (p *StreamUpdatePayload) Fingerprint() string {
	return p.FingerprintWithStepLightHashes(nil)
}

// FingerprintWithStepLightHashes computes the same signature as Fingerprint() while reusing
// precomputed per-step light digests (e.g. from trajCache.stepLightHashes) when len(stepLightHashes) == len(p.Steps),
// avoiding O(N) step struct walks on every WebSocket frame.
func (p *StreamUpdatePayload) FingerprintWithStepLightHashes(stepLightHashes []uint64) string {
	piKey := "none"
	if p.PendingInteraction != nil {
		piKey = fmt.Sprintf("%s:%d:%s", p.PendingInteraction.Type, p.PendingInteraction.StepIndex, p.PendingInteraction.DefaultOptionID)
	}
	queuedKey := fmt.Sprintf("%s:%t:%s:%d", p.DeliveryStrategy, p.ManagedQueueEnabled, p.QueueMode, len(p.QueuedMessages))
	if len(p.QueuedMessages) > 0 {
		var qb strings.Builder
		qb.WriteString(queuedKey)
		for _, qm := range p.QueuedMessages {
			qb.WriteString(";")
			qb.WriteString(qm.ID)
			qb.WriteString(":")
			qb.WriteString(fmt.Sprintf("%d:%d", len(qm.Text), len(qm.Media)))
		}
		queuedKey = qb.String()
	}
	tasksKey := fmt.Sprintf("%d", len(p.RunningTasks))
	if len(p.RunningTasks) > 0 {
		var tb strings.Builder
		fmt.Fprintf(&tb, "%d", len(p.RunningTasks))
		for _, rt := range p.RunningTasks {
			fmt.Fprintf(&tb, ";%s:%d:%s", rt.ID, rt.StepIndex, rt.ToolSummary)
		}
		tasksKey = tb.String()
	}
	if len(p.Subagents) > 0 {
		sh := newFNV64()
		sh.num(len(p.Subagents))
		for i := range p.Subagents {
			hashSubagentItem(&sh, &p.Subagents[i])
		}
		tasksKey = fmt.Sprintf("%s|sa:%x", tasksKey, uint64(sh))
	}
	if len(p.SideQuestions) > 0 {
		var sb strings.Builder
		sb.WriteString(tasksKey)
		for _, sq := range p.SideQuestions {
			fmt.Fprintf(&sb, "|sq:%s:%s:%d:%s:%d", sq.CascadeID, sq.Status, sq.ForkStepIndex, sq.AnchorMessageID, len(sq.AnswerPreview))
		}
		tasksKey = sb.String()
	}
	if p.BranchOrigin != nil {
		tasksKey += fmt.Sprintf("|bo:%s:%s:%d:%t", p.BranchOrigin.ParentCascadeID, p.BranchOrigin.ParentTitle, p.BranchOrigin.ForkStepIndex, p.BranchOrigin.IsSideQuestion)
	}
	msgsKey := fmt.Sprintf("%d:%d:%t", p.TotalMessages, len(p.TurnOutline), p.IsScheduledTask)
	if len(p.Messages) > 0 {
		lastMsg := p.Messages[len(p.Messages)-1]
		mh := newFNV64()
		mh.flag(p.IsScheduledTask)
		mh.i64(int64(hashMessageItem(&lastMsg)))
		for i := range p.Messages {
			if p.Messages[i].IsScheduledTask {
				mh.str(p.Messages[i].ID)
				mh.u8(1)
			}
			if p.Messages[i].StepPlan != nil {
				mh.str(p.Messages[i].ID)
				hashStepPlanItem(&mh, p.Messages[i].StepPlan)
			}
			if p.Messages[i].Workflow != nil {
				mh.str(p.Messages[i].ID)
				hashWorkflowItem(&mh, p.Messages[i].Workflow)
			}
			if p.Messages[i].Subagent != nil {
				mh.str(p.Messages[i].ID)
				hashSubagentItem(&mh, p.Messages[i].Subagent)
			}
			if p.Messages[i].VoiceChat != nil {
				mh.str(p.Messages[i].ID)
				hashVoiceChatItem(&mh, p.Messages[i].VoiceChat)
			}
		}
		for i := range p.TurnOutline {
			mh.str(p.TurnOutline[i].Timestamp)
		}
		msgsKey = fmt.Sprintf("%d:%d:%t:%s:%d:%x", p.TotalMessages, len(p.TurnOutline), p.IsScheduledTask, lastMsg.ID, len(lastMsg.Text), uint64(mh))
	}
	swarmKey := "none"
	if p.Swarm != nil && p.Swarm.Active {
		swarmKey = fmt.Sprintf("%s:%d:%d:%d:%d:%s", p.Swarm.CoordinatorID, p.Swarm.WorkingCount, p.Swarm.TotalMembers, p.Swarm.LatestSeq, p.Swarm.AttentionCount, p.Swarm.Phase)
	}
	cmKey := "none"
	if p.ContextMeter != nil {
		cmKey = fmt.Sprintf("%d:%d:%d:%.1f:%d:%s:%s:%s:%s:%s:%s:%d:%d:%t:%d",
			p.ContextMeter.UsedTokens,
			p.ContextMeter.OutputTokens,
			p.ContextMeter.CacheReadTokens,
			p.ContextMeter.TokensPerSecond,
			p.ContextMeter.CacheMissStreak,
			p.ContextMeter.CacheStatus,
			p.ContextMeter.ModelName,
			p.ContextMeter.RequestedModel,
			p.ContextMeter.ResponseModel,
			p.ContextMeter.LastActivityAt,
			p.ContextMeter.LastModelCallAt,
			p.ContextMeter.SessionSteps,
			p.ContextMeter.SessionTotalTokens,
			p.ContextMeter.Compacted,
			p.ContextMeter.CheckpointCount,
		)
	}
	if p.SubagentModel != "" {
		cmKey += "|sam:" + p.SubagentModel
	}
	sugKey := fmt.Sprintf("%d:%s:%s", len(p.SuggestedResponses), p.SuggestedResponseSource, strings.Join(p.SuggestedResponses, "|"))
	tpKey := ""
	if p.TaskProgress != nil {
		tpKey = p.TaskProgress.TaskName + ":" + p.TaskProgress.TaskStatus + ":" + p.TaskProgress.TaskSummary
	}
	if p.ActiveFocus != "" || p.ActiveFocusStarted != "" || p.ActivePlan != nil || len(p.LiveTextTranslations) > 0 {
		ph := newFNV64()
		ph.str(p.ActiveFocus)
		ph.str(p.ActiveFocusStarted)
		hashStepPlanItem(&ph, p.ActivePlan)
		if len(p.LiveTextTranslations) > 0 {
			keys := make([]string, 0, len(p.LiveTextTranslations))
			for k := range p.LiveTextTranslations {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			ph.num(len(keys))
			for _, k := range keys {
				ph.str(k)
				ph.str(p.LiveTextTranslations[k])
			}
		}
		tpKey += fmt.Sprintf("|%x", uint64(ph))
	}
	if p.GuestShare != nil {
		tpKey += fmt.Sprintf("|gs:%s:%s:%s:%s:%d:%d:%d",
			p.GuestShare.ShareID,
			p.GuestShare.Status,
			p.GuestShare.Mode,
			p.GuestShare.PermissionMode,
			p.GuestShare.FromStepIndex,
			p.GuestShare.GuestTurnCount,
			p.GuestShare.ActiveConns,
		)
	}
	if len(p.CIRuns) > 0 {
		tpKey += "|ci:" + ciRunsSliceFingerprint(p.CIRuns)
	}
	if len(p.Steps) == 0 {
		return fmt.Sprintf("%s:%t:%s:%t:%t:%t:%t:%t:%d:%s:%s:%s:%s:%s:%s:%s:%s:%s:%s", p.Status, p.HasError, msgsKey, p.CanProceed, p.ProceedDismissed, p.ErrorDismissed, p.InteractionDismissed, p.AttentionDismissed, p.AttentionRev, piKey, queuedKey, tasksKey, p.ActiveModel, p.DesktopActiveModel, p.Title, swarmKey, cmKey, sugKey, tpKey)
	}
	last := p.Steps[len(p.Steps)-1]
	lastLen := 0
	if last.PlannerResponse != nil {
		lastLen += len(last.PlannerResponse.Response) + len(last.PlannerResponse.Thinking)
		for _, tc := range last.PlannerResponse.ToolCalls {
			lastLen += len(tc.Name) + len(tc.ArgumentsJson) + 1
		}
	}
	if last.Content != "" {
		lastLen += len(last.Content)
	}
	if last.ToolCall != nil {
		lastLen += len(last.ToolCall.Name) + len(last.ToolCall.ToolSummary) + len(last.ToolCall.ArgumentsJson)
	}
	if last.ErrorMessage != nil {
		lastLen += len(last.ErrorMessage.Error.ShortError) + len(last.ErrorMessage.Error.UserErrorMessage)
	}
	// Length alone misses same-length rewrites of the tail step, so also fold in a content hash.
	var contentHash uint64
	if last.PlannerResponse != nil {
		h := newFNV64()
		h.str(last.PlannerResponse.Response)
		h.str(last.PlannerResponse.Thinking)
		h.str(last.Content)
		if len(last.PlannerResponse.ToolCalls) > 0 {
			h.num(len(last.PlannerResponse.ToolCalls))
			for _, tc := range last.PlannerResponse.ToolCalls {
				h.str(tc.ID)
				h.str(tc.Name)
				h.num(len(tc.ArgumentsJson))
			}
		}
		contentHash = uint64(h)
	} else {
		contentHash = hashStrings(last.Content)
	}
	var stepsHash uint64
	if len(stepLightHashes) == len(p.Steps) {
		stepsHash = combineStepLightHashes(stepLightHashes)
	} else {
		stepsHash = hashStepsLightSummary(p.Steps)
	}
	return fmt.Sprintf("%s:%t:%d:%d:%t:%d:%s:%s:%d:%s:%t:%t:%t:%t:%t:%d:%s:%s:%s:%s:%s:%s:%s:%s:%s:%s:%x:%x", p.Status, p.HasError, p.TotalSteps, p.StepsOffset, p.HasMoreSteps, p.TotalTools, last.Type, last.Status, lastLen, msgsKey, p.CanProceed, p.ProceedDismissed, p.ErrorDismissed, p.InteractionDismissed, p.AttentionDismissed, p.AttentionRev, piKey, queuedKey, tasksKey, p.ActiveModel, p.DesktopActiveModel, p.Title, swarmKey, cmKey, sugKey, tpKey, contentHash, stepsHash)
}

// hashStepLight computes a fast, allocation-free, position-independent per-step light digest
// (type + status + interaction presence + output/content lengths). Position indices are folded
// by combineStepLightHashes / hashStepsLightSummary so paged sub-windows [stepsBaseOffset:]
// produce identical digests to full recomputation.
func hashStepLight(s *TrajectoryStep) uint64 {
	h := newFNV64()
	h.str(s.Type)
	h.str(s.Status)
	h.num(len(s.Content))
	h.flag(s.RequestedInteraction != nil)
	if s.PlannerResponse != nil {
		h.num(len(s.PlannerResponse.Response))
		h.num(len(s.PlannerResponse.Thinking))
		h.num(len(s.PlannerResponse.RawThinking))
		if len(s.PlannerResponse.ToolCalls) > 0 {
			h.num(len(s.PlannerResponse.ToolCalls))
			for _, tc := range s.PlannerResponse.ToolCalls {
				h.str(tc.Name)
				h.num(len(tc.ArgumentsJson))
			}
		}
	}
	if s.RunCommand != nil {
		h.num(len(s.RunCommand.CommandLine))
		h.num(len(s.RunCommand.StdoutBuffer))
		h.num(len(s.RunCommand.StderrBuffer))
		h.flag(s.RunCommand.UserRejected)
		if s.RunCommand.ExitCode != nil {
			h.u8(1)
			h.num(*s.RunCommand.ExitCode)
		}
		if s.RunCommand.CombinedOutput != nil {
			h.num(len(s.RunCommand.CombinedOutput.Full))
			h.num(len(s.RunCommand.CombinedOutput.Truncated))
		}
		if s.RunCommand.StdoutOutput != nil {
			h.num(len(s.RunCommand.StdoutOutput.Full))
			h.num(len(s.RunCommand.StdoutOutput.Truncated))
		}
		if s.RunCommand.StderrOutput != nil {
			h.num(len(s.RunCommand.StderrOutput.Full))
			h.num(len(s.RunCommand.StderrOutput.Truncated))
		}
	}
	if s.ToolCall != nil {
		h.num(len(s.ToolCall.Name))
		h.num(len(s.ToolCall.ToolSummary))
		h.num(len(s.ToolCall.ArgumentsJson))
	}
	if s.Metadata.ToolCall != nil {
		h.num(len(s.Metadata.ToolCall.Name))
		h.num(len(s.Metadata.ToolCall.ArgumentsJson))
	}
	if s.Generic != nil && s.Generic.Result != nil && s.Generic.Result.StepRenderInfo != nil {
		ri := s.Generic.Result.StepRenderInfo
		h.num(len(ri.Title))
		h.num(len(ri.Markdown))
		h.num(len(ri.TitleParts))
		h.num(len(ri.ContentBlocks))
		for j := range ri.ContentBlocks {
			cb := &ri.ContentBlocks[j]
			if cb.Terminal != nil {
				h.num(len(cb.Terminal.Output))
				h.num(len(cb.Terminal.Command))
			}
			h.num(len(cb.Markdown))
		}
	}
	if s.TaskDetails != nil {
		h.num(len(s.TaskDetails.ID))
		h.num(len(s.TaskDetails.Description))
	}
	if s.ErrorMessage != nil {
		h.num(len(s.ErrorMessage.Error.ShortError))
		h.num(len(s.ErrorMessage.Error.UserErrorMessage))
	}
	if s.InvokeSubagent != nil {
		h.num(len(s.InvokeSubagent.Subagents))
		h.num(len(s.InvokeSubagent.Results))
	}
	return uint64(h)
}

func combineStepLightHashes(hashes []uint64) uint64 {
	h := newFNV64()
	h.num(len(hashes))
	for i, v := range hashes {
		h.num(i)
		h.i64(int64(v))
	}
	return uint64(h)
}

func computeStepHashesIncremental(steps []TrajectoryStep, prevHashes []uint64, reusePrefix int) []uint64 {
	n := len(steps)
	if n == 0 {
		return nil
	}
	if reusePrefix > n {
		reusePrefix = n
	}
	if reusePrefix > len(prevHashes) {
		reusePrefix = len(prevHashes)
	}
	if reusePrefix < 0 {
		reusePrefix = 0
	}
	out := make([]uint64, n)
	if reusePrefix > 0 {
		copy(out[:reusePrefix], prevHashes[:reusePrefix])
	}
	for i := reusePrefix; i < n; i++ {
		out[i] = hashStep(&steps[i])
	}
	return out[:n:n]
}

func computeStepLightHashesIncremental(steps []TrajectoryStep, prevHashes []uint64, reusePrefix int) []uint64 {
	n := len(steps)
	if n == 0 {
		return nil
	}
	if reusePrefix > n {
		reusePrefix = n
	}
	if reusePrefix > len(prevHashes) {
		reusePrefix = len(prevHashes)
	}
	if reusePrefix < 0 {
		reusePrefix = 0
	}
	out := make([]uint64, n)
	if reusePrefix > 0 {
		copy(out[:reusePrefix], prevHashes[:reusePrefix])
	}
	for i := reusePrefix; i < n; i++ {
		out[i] = hashStepLight(&steps[i])
	}
	return out[:n:n]
}

// cachedStepHashesPairForTrajectory returns both full and light cached per-step hashes for rawResp
// under a single RLock when present in trajCache.
func cachedStepHashesPairForTrajectory(raw *upstreamTrajectoryResp) ([]uint64, []uint64) {
	if raw == nil || raw.Trajectory.CascadeID == "" || len(raw.Trajectory.Steps) == 0 {
		return nil, nil
	}
	n := len(raw.Trajectory.Steps)
	defaultTrajCache.trajCacheMu.RLock()
	cached, ok := defaultTrajCache.trajCache[raw.Trajectory.CascadeID]
	var hashes, lightHashes []uint64
	if ok && cached != nil && cached.data == raw {
		if len(cached.stepHashes) == n {
			hashes = cached.stepHashes
		}
		if len(cached.stepLightHashes) == n {
			lightHashes = cached.stepLightHashes
		}
	}
	defaultTrajCache.trajCacheMu.RUnlock()
	return hashes, lightHashes
}

// cachedStepHashesForTrajectory returns the cached per-step FNV-64 hashes for rawResp if present in trajCache.
func cachedStepHashesForTrajectory(raw *upstreamTrajectoryResp) []uint64 {
	hashes, _ := cachedStepHashesPairForTrajectory(raw)
	return hashes
}

// hashStepsLightSummary computes a fast, allocation-free FNV-64 fingerprint across ALL steps
// (index + type + status + interaction presence + output/content lengths) so mutations in
// earlier steps[0..n-2] (parallel tools, background tasks, subagent calls) are always detected.
func hashStepsLightSummary(steps []TrajectoryStep) uint64 {
	h := newFNV64()
	h.num(len(steps))
	for i := range steps {
		h.num(i)
		h.i64(int64(hashStepLight(&steps[i])))
	}
	return uint64(h)
}

// rawTrajectorySignature computes a lightweight fingerprint of the raw upstream response
// across all steps (plus tail content hash) to skip expensive ParseTrajectoryDetails and
// regex scans during 250ms stream polling when unchanged, while still catching earlier-step
// mutations during parallel tool execution or background tasks.
func rawTrajectorySignature(raw *upstreamTrajectoryResp) string {
	if raw == nil {
		return ""
	}
	steps := raw.Trajectory.Steps
	n := len(steps)
	title := ""
	if raw.Trajectory.Annotations != nil {
		title = raw.Trajectory.Annotations.Title
	} else {
		title = raw.Trajectory.Summary
	}
	pamCount := len(raw.PendingAgentMessages)
	lastPamID := ""
	lastPamLen := 0
	if pamCount > 0 {
		lastPam := raw.PendingAgentMessages[pamCount-1]
		lastPamID = lastPam.ID
		lastPamLen = len(lastPam.Content)
	}

	if n == 0 {
		return fmt.Sprintf("%s:%d:%s:%d:%s:%d", raw.Status, n, title, pamCount, lastPamID, lastPamLen)
	}

	var allStepsHash uint64
	if cid := raw.Trajectory.CascadeID; cid != "" {
		defaultTrajCache.trajCacheMu.RLock()
		if cached, ok := defaultTrajCache.trajCache[cid]; ok && cached != nil && cached.data == raw && len(cached.stepLightHashes) == n {
			allStepsHash = combineStepLightHashes(cached.stepLightHashes)
		}
		defaultTrajCache.trajCacheMu.RUnlock()
	}
	if allStepsHash == 0 {
		allStepsHash = hashStepsLightSummary(steps)
	}
	last := steps[n-1]
	hasPI := (last.RequestedInteraction != nil)

	var contentHash uint64
	if last.PlannerResponse != nil {
		h := newFNV64()
		h.str(last.PlannerResponse.Response)
		h.str(last.PlannerResponse.Thinking)
		h.str(last.Content)
		if len(last.PlannerResponse.ToolCalls) > 0 {
			h.num(len(last.PlannerResponse.ToolCalls))
			for _, tc := range last.PlannerResponse.ToolCalls {
				h.str(tc.ID)
				h.str(tc.Name)
				h.num(len(tc.ArgumentsJson))
			}
		}
		contentHash = uint64(h)
	} else if last.Generic != nil && last.Generic.Result != nil && last.Generic.Result.StepRenderInfo != nil {
		ri := last.Generic.Result.StepRenderInfo
		contentHash = hashStrings(ri.Title, ri.Markdown, last.Content)
	} else {
		contentHash = hashStrings(last.Content)
	}
	return fmt.Sprintf("%s:%d:%s:%s:%x:%t:%s:%d:%s:%d:%x",
		raw.Status, n, last.Type, last.Status, allStepsHash, hasPI, title, pamCount, lastPamID, lastPamLen, contentHash)
}

// HandleCascadeStream serves a WebSocket connection for continuous real-time trajectory updates.
// Clients watching the same (cascadeID, uiLang, langHint) share a single producer via p.streamHub,
// while each connection runs a dedicated non-blocking writer/ping loop so slow upstream RPCs
// never starve WebSocket control pings or keepalive frames.
func (p *Proxy) HandleCascadeStream(w http.ResponseWriter, r *http.Request) {
	cascadeID := r.URL.Query().Get("cascadeId")
	if cascadeID == "" {
		http.Error(w, "missing cascadeId", http.StatusBadRequest)
		return
	}

	guestShare, isGuest := auth.GuestShareFromContext(r.Context())
	var releaseGuestConn func()
	if isGuest && guestShare != nil {
		if guestShare.CascadeID != cascadeID {
			http.Error(w, `{"error":"forbidden: cascadeId outside guest share scope"}`, http.StatusForbidden)
			return
		}
		if st := p.GuestShares(); st != nil {
			rel, connErr := st.AcquireConn(guestShare.ShareID)
			if connErr != nil {
				status := http.StatusTooManyRequests
				if errors.Is(connErr, auth.ErrGuestShareExpired) {
					status = http.StatusGone
				} else if errors.Is(connErr, auth.ErrGuestShareNotFound) {
					status = http.StatusUnauthorized
				}
				writeJSONError(w, connErr.Error(), status)
				return
			}
			releaseGuestConn = rel
			defer releaseGuestConn()
		}
	}

	format := r.URL.Query().Get("format")
	clientType := r.URL.Query().Get("client")
	ua := r.UserAgent()
	isMessagesOnly := format == "messages" || clientType == "ios" ||
		((strings.Contains(ua, "CFNetwork") || strings.Contains(ua, "Darwin") || strings.Contains(ua, "Antigravity")) && !strings.Contains(ua, "Mozilla"))

	deltaVersion := 0
	switch r.URL.Query().Get("delta") {
	case "2":
		deltaVersion = 2
	case "1":
		deltaVersion = 1
	}
	wantDelta := deltaVersion > 0
	wantFullSteps := r.URL.Query().Get("full") == "1"
	stepWindow := 0
	if !wantFullSteps {
		if r.URL.Query().Get("paged") == "1" {
			stepWindow = streamInitialStepWindow
		}
		if rawWin := strings.TrimSpace(r.URL.Query().Get("stepWindow")); rawWin != "" {
			if val, err := strconv.Atoi(rawWin); err == nil && val > 0 {
				if val > maxCascadeStepsPageSize {
					val = maxCascadeStepsPageSize
				}
				stepWindow = val
			}
		}
	}
	wantPagedSteps := stepWindow > 0
	wantProgress := r.URL.Query().Get("progress") == "1"
	wantRetryFrames := r.URL.Query().Get("retry") == "1"
	sinceRev, _ := strconv.ParseUint(r.URL.Query().Get("sinceRev"), 10, 64)
	// Step-rendering clients (the web app) never read the messages window; messages=0 drops it so
	// every frame (and the large init frame) is not sent twice in two shapes.
	omitMessages := !isMessagesOnly && r.URL.Query().Get("messages") == "0"
	streamUILang := resolveRequestUILang(r)
	streamLangHint := extractRequestLangHint(r)
	deltaState := streamDeltaState{deltaVersion: deltaVersion}

	streamDeviceID := p.resolveDeviceID(r)
	sanitizeWebSocketHeaders(r)

	clientConn, err := streamUpgrader.Upgrade(w, r, nil)
	if err != nil {
		slog.Warn("[Stream] WS upgrade failed", "err", err)
		return
	}
	_ = clientConn.SetCompressionLevel(flate.BestSpeed)
	defer clientConn.Close()
	defer p.trackWSConnForDevice(clientConn, streamDeviceID)()
	if streamDeviceID != "" && !p.isDeviceValid(streamDeviceID) {
		return
	}
	defer p.trackDeviceStream(streamDeviceID, cascadeID)()

	if verboseRPC {
		slog.Info("[Stream] WS client connected", "cascadeId", cascadeID, "remote", r.RemoteAddr, "client", clientType, "format", format, "delta", deltaVersion)
		defer slog.Info("[Stream] WS client disconnected", "cascadeId", cascadeID, "remote", r.RemoteAddr)
	}

	var curPort int
	var curToken string
	if p.insp != nil {
		if cur := p.insp.Current(); cur != nil {
			curPort = cur.Port
			curToken = cur.CSRFToken
		}
	}
	streamTitle := ""
	if isGuest && guestShare != nil {
		streamTitle = guestShare.Title
	} else {
		streamTitle = p.lookupCascadeTitle(cascadeID, curPort, curToken)
	}
	if streamTitle == "" {
		streamTitle = i18n.T20For(streamUILang, "当前会话", "目前對話", "Current Session", "現在のセッション", "Mevcut Oturum", "Phiên hiện tại", "현재 세션", "Sessão atual", "Текущая сессия", "Sesión actual", "Aktuelle Sitzung", "Session actuelle", "Sesi saat ini", "เซสชันปัจจุบัน", "Sessione corrente", "Bieżąca sesja", "الجلسة الحالية", "Поточна сесія", "הפעלה נוכחית", "Sesi semasa")
	}

	closeCh := make(chan struct{})
	clientConn.SetReadLimit(64 * 1024)
	// Set initial read deadline and register pong handler to keep connection alive
	clientConn.SetReadDeadline(time.Now().Add(45 * time.Second))
	clientConn.SetPongHandler(func(appData string) error {
		clientConn.SetReadDeadline(time.Now().Add(45 * time.Second))
		return nil
	})
	safeGo("stream.readPump", func() {
		defer close(closeCh)
		for {
			_, _, err := clientConn.ReadMessage()
			if err != nil {
				return
			}
			// Reset read deadline on any client message
			clientConn.SetReadDeadline(time.Now().Add(45 * time.Second))
		}
	})

	lastFingerprint := ""
	firstPush := true
	firstFetchErrCount := 0
	lastFirstFetchErrMsg := ""
	lastFirstFetchEmitAt := time.Time{}
	lastJSONWriteAt := time.Now()
	lastStatus := ""
	var connStreamRev uint64
	resumedFromRev := false
	stepsBaseOffset := 0
	stepsBaseOffsetSet := false
	if !isGuest && wantDelta && sinceRev > 0 {
		if savedDelta, savedFP, ok := p.streamResume.lookup(sinceRev, cascadeID, isMessagesOnly, omitMessages); ok {
			savedOff, hasOff := p.streamResume.lookupStepsOffset(sinceRev)
			// Only resume when pagination mode is compatible with the saved window offset.
			if wantPagedSteps || !hasOff || savedOff == 0 {
				deltaState = savedDelta
				deltaState.deltaVersion = deltaVersion
				lastFingerprint = savedFP
				connStreamRev = sinceRev
				resumedFromRev = true
				if wantPagedSteps && hasOff {
					stepsBaseOffset = savedOff
					stepsBaseOffsetSet = true
				}
			}
		}
	}

	// Single-writer helpers (exclusively called from this goroutine).
	emitJSON := func(v interface{}) error {
		lastJSONWriteAt = time.Now()
		clientConn.SetWriteDeadline(time.Now().Add(15 * time.Second))
		return clientConn.WriteJSON(v)
	}
	emitProgress := func(stage string, percent int, detail string, loadedSteps, expectedSteps int, bytesLoaded int64) bool {
		if !wantProgress || !firstPush || resumedFromRev {
			return true
		}
		if percent < 0 {
			percent = 0
		} else if percent > 99 {
			percent = 99
		}
		return emitJSON(StreamUpdatePayload{
			Type:            "progress",
			CascadeID:       cascadeID,
			Title:           streamTitle,
			Status:          "CASCADE_RUN_STATUS_IDLE",
			ProgressStage:   stage,
			ProgressPercent: percent,
			ProgressDetail:  detail,
			LoadedSteps:     loadedSteps,
			ExpectedSteps:   expectedSteps,
			BytesLoaded:     bytesLoaded,
		}) == nil
	}

	var progCh <-chan TrajectoryFetchProgress
	var unsubProg func()
	stopProgress := func() {
		if unsubProg != nil {
			unsubProg()
			unsubProg = nil
		}
		progCh = nil
	}
	defer stopProgress()

	if wantProgress && !resumedFromRev {
		if !emitProgress("connecting", 12, "", 0, 0, 0) {
			return
		}
		progCh, unsubProg = defaultTrajectoryProgressHub.subscribe(cascadeID)
	}

	// Join the shared per-(cascadeID, uiLang, langHint) broadcast producer.
	sub, unsubHub := p.streamHub.Subscribe(p, cascadeStreamHubKey{
		cascadeID: cascadeID,
		uiLang:    streamUILang,
		langHint:  streamLangHint,
	}, streamTitle)
	defer unsubHub()

	pingInterval := streamPingInterval
	if pingInterval <= 0 {
		pingInterval = 20 * time.Second
	}
	pingTicker := time.NewTicker(pingInterval)
	defer pingTicker.Stop()

	keepaliveCheck := streamRunningKeepaliveInterval / 2
	if keepaliveCheck < 10*time.Millisecond {
		keepaliveCheck = 10 * time.Millisecond
	}
	if keepaliveCheck > 5*time.Second {
		keepaliveCheck = 5 * time.Second
	}
	keepaliveTicker := time.NewTicker(keepaliveCheck)
	defer keepaliveTicker.Stop()

	handleSnapshot := func(snap *cascadeStreamSnapshot) bool {
		if snap == nil {
			return true
		}
		if snap.err != nil {
			safeErr := snap.errMsg
			if safeErr == "" {
				safeErr = sanitizeStreamErrorForClient(snap.err)
			}
			firstFetchErrCount++
			if firstPush {
				shouldEmit := firstFetchErrCount == 1 ||
					safeErr != lastFirstFetchErrMsg ||
					time.Since(lastFirstFetchEmitAt) >= 5*time.Second
				if shouldEmit {
					var emitErr error
					switch {
					case wantRetryFrames:
						retryDesktopModel := snap.desktopModel
						retryDesktopModelName := snap.desktopModelName
						if isGuest {
							retryDesktopModel = ""
							retryDesktopModelName = ""
						}
						emitErr = emitJSON(StreamUpdatePayload{
							Type:                   "retry",
							Rev:                    connStreamRev,
							CascadeID:              cascadeID,
							Title:                  streamTitle,
							Status:                 "CASCADE_RUN_STATUS_IDLE",
							Error:                  safeErr,
							DesktopActiveModel:     retryDesktopModel,
							DesktopActiveModelName: retryDesktopModelName,
						})
					case resumedFromRev:
						emitErr = emitJSON(StreamUpdatePayload{
							Type:      "noop",
							Rev:       connStreamRev,
							CascadeID: cascadeID,
							Status:    "CASCADE_RUN_STATUS_IDLE",
						})
					default:
						if firstFetchErrCount == 1 {
							emitErr = emitJSON(StreamUpdatePayload{
								Type:                   "init",
								Rev:                    connStreamRev,
								CascadeID:              cascadeID,
								Title:                  streamTitle,
								Status:                 "CASCADE_RUN_STATUS_IDLE",
								Error:                  safeErr,
								DesktopActiveModel:     snap.desktopModel,
								DesktopActiveModelName: snap.desktopModelName,
							})
						}
					}
					if emitErr != nil {
						return false
					}
					lastFirstFetchErrMsg = safeErr
					lastFirstFetchEmitAt = time.Now()
				}
			}
			return true
		}

		firstFetchErrCount = 0
		lastFirstFetchErrMsg = ""
		details := &snap.details
		lastStatus = details.Status

		totalMsgs := len(details.AllMessages)
		var slicedMessages []CascadeMessageItem
		streamStart := 0
		hasMore := false
		if isGuest && guestShare != nil {
			// Guest share clients render the entire shared slice from FromStepIndex onward
			// directly from the WebSocket stream without /gateway/cascade/messages pagination.
			// Never pre-truncate to the host's 15-message tail before guest anchor clipping.
			slicedMessages = details.AllMessages
		} else {
			streamLimit := 15
			streamStart = totalMsgs - streamLimit
			if streamStart < 0 {
				streamStart = 0
			}
			slicedMessages = details.AllMessages[streamStart:totalMsgs]
			hasMore = streamStart > 0
		}

		payload := StreamUpdatePayload{
			Type:                    "update",
			CascadeID:               details.CascadeID,
			Title:                   details.Title,
			Status:                  details.Status,
			HasError:                details.HasError,
			ErrorMessage:            details.ErrorMessage,
			Duration:                details.Duration,
			TotalSteps:              details.TotalSteps,
			TotalTools:              details.TotalTools,
			TotalMessages:           totalMsgs,
			HasMore:                 hasMore,
			NextOffset:              streamStart,
			WorkspaceURI:            details.WorkspaceURI,
			Messages:                slicedMessages,
			TurnOutline:             details.TurnOutline,
			QueuedMessages:          details.QueuedMessages,
			QueueMode:               snap.queueMode,
			ManagedQueueEnabled:     snap.managedQueueEnabled,
			DeliveryStrategy:        snap.deliveryStrategy,
			RunningTasks:            details.RunningTasks,
			Subagents:               details.Subagents,
			HasRunningSubagents:     details.HasRunningSubagents,
			ParentConversation:      details.ParentConversation,
			SubagentRole:            details.SubagentRole,
			SubagentModel:           snap.subagentModel,
			BranchOrigin:            details.BranchOrigin,
			SideQuestions:           details.SideQuestions,
			IsFullSnapshot:          !hasMore,
			CascadeConfigRaw:        details.CascadeConfigRaw,
			CanProceed:              details.CanProceed,
			ProceedDismissed:        details.ProceedDismissed,
			ErrorDismissed:          details.ErrorDismissed,
			InteractionDismissed:    details.InteractionDismissed,
			AttentionDismissed:      details.AttentionDismissed,
			AttentionRev:            details.AttentionRev,
			ProceedArtifactURI:      details.ProceedArtifactURI,
			PendingInteraction:      details.PendingInteraction,
			ActiveModel:             details.ActiveModel,
			ActiveModelName:         details.ActiveModelName,
			ModelDisplayName:        details.ModelDisplayName,
			DesktopActiveModel:      snap.desktopModel,
			DesktopActiveModelName:  snap.desktopModelName,
			StartedAt:               details.StartedAt,
			Swarm:                   snap.swarmBrief,
			ContextMeter:            details.ContextMeter,
			SuggestedResponses:      snap.sugResponses,
			SuggestedResponseSource: snap.sugSource,
			TaskProgress:            details.TaskProgress,
			ActiveFocus:             details.ActiveFocus,
			ActiveFocusStarted:      details.ActiveFocusStarted,
			ActivePlan:              details.ActivePlan,
			IsScheduledTask:         details.IsScheduledTask,
			IsCloud:                 snap.isCloud,
			CIRuns:                  p.cachedCIRunsForCascade(details),
		}

		stepsOffsetShifted := false
		var stepHashesWindow []uint64
		var stepLightHashesWindow []uint64
		if !isMessagesOnly {
			totalSteps := len(details.Steps)
			if payload.TotalSteps < totalSteps {
				payload.TotalSteps = totalSteps
			}
			if wantPagedSteps {
				if !stepsBaseOffsetSet {
					if totalSteps > stepWindow {
						stepsBaseOffset = totalSteps - stepWindow
					} else {
						stepsBaseOffset = 0
					}
					stepsBaseOffsetSet = true
				} else if stepsBaseOffset > totalSteps || (stepsBaseOffset == totalSteps && totalSteps > 0) {
					prevOff := stepsBaseOffset
					if totalSteps > stepWindow {
						stepsBaseOffset = totalSteps - stepWindow
					} else {
						stepsBaseOffset = 0
					}
					if stepsBaseOffset != prevOff {
						stepsOffsetShifted = true
					}
				}
				payload.Steps = details.Steps[stepsBaseOffset:]
				payload.StepsOffset = stepsBaseOffset
				payload.HasMoreSteps = stepsBaseOffset > 0
				if len(snap.stepHashes) == totalSteps {
					stepHashesWindow = snap.stepHashes[stepsBaseOffset:]
				}
				if len(snap.stepLightHashes) == totalSteps {
					stepLightHashesWindow = snap.stepLightHashes[stepsBaseOffset:]
				}
			} else {
				stepsBaseOffset = 0
				stepsBaseOffsetSet = true
				payload.Steps = details.Steps
				payload.StepsOffset = 0
				payload.HasMoreSteps = false
				if len(snap.stepHashes) == totalSteps {
					stepHashesWindow = snap.stepHashes
				}
				if len(snap.stepLightHashes) == totalSteps {
					stepLightHashesWindow = snap.stepLightHashes
				}
			}
			if len(snap.liveTranslations) > 0 {
				payload.LiveTextTranslations = snap.liveTranslations
			}
		}
		if omitMessages {
			payload.Messages = nil
			payload.TurnOutline = nil
		}

		// Apply single-conversation guest share slicing/redaction or attach live host share banner state.
		if isGuest && guestShare != nil {
			liveShare := guestShare
			if st := p.GuestShares(); st != nil {
				fresh, exists := st.GetByID(guestShare.ShareID)
				if !exists || fresh == nil {
					_ = emitJSON(map[string]any{
						"type":      "guest_state",
						"cascadeId": cascadeID,
						"status":    auth.GuestShareStatusRevoked,
					})
					return false
				}
				if fresh.Status != auth.GuestShareStatusActive {
					_ = emitJSON(map[string]any{
						"type":      "guest_state",
						"cascadeId": cascadeID,
						"status":    auth.GuestShareStatusExpired,
						"guestShare": p.toGuestShareStreamMeta(r, fresh, false),
					})
					return false
				}
				liveShare = fresh
			}
			ApplyGuestShareToStreamPayloadForLang(&payload, liveShare, resolveRequestUILang(r))
			payload.GuestShare = p.toGuestShareStreamMeta(r, liveShare, false)
			stepLightHashesWindow = nil
			stepHashesWindow = nil
			wantDelta = false
		} else if st := p.GuestShares(); st != nil {
			if sh, exists := st.GetByCascade(cascadeID); exists && sh != nil {
				payload.GuestShare = p.toGuestShareStreamMeta(r, sh, true)
			}
		}

		if (firstPush && !resumedFromRev) || stepsOffsetShifted {
			payload.Type = "init"
		}

		fp := payload.FingerprintWithStepLightHashes(stepLightHashesWindow)
		if firstPush && resumedFromRev && fp == lastFingerprint {
			firstPush = false
			resumedFromRev = false
			stopProgress()
			if errWrite := emitJSON(StreamUpdatePayload{
				Type:      "noop",
				CascadeID: cascadeID,
				Status:    payload.Status,
				Rev:       connStreamRev,
			}); errWrite != nil {
				return false
			}
		} else if firstPush || fp != lastFingerprint {
			lastFingerprint = fp
			if wantDelta {
				deltaState.applyWithStepHashes(&payload, stepHashesWindow)
				connStreamRev = p.streamResume.save(connStreamRev, cascadeID, isMessagesOnly, omitMessages, fp, &deltaState)
				p.streamResume.setStepsOffset(connStreamRev, stepsBaseOffset)
				payload.Rev = connStreamRev
			}
			firstPush = false
			resumedFromRev = false
			stopProgress()
			t3 := time.Now()
			errWrite := emitJSON(payload)
			if time.Since(t3) > 100*time.Millisecond {
				slog.Debug("stream perf: slow writeJSON", "cascade_id", cascadeID, "took", time.Since(t3))
			}
			if errWrite != nil {
				return false
			}
		}
		return true
	}

	for {
		select {
		case <-closeCh:
			return
		case pg := <-progCh:
			if !emitProgress(pg.Stage, pg.Percent, "", pg.LoadedSteps, pg.ExpectedSteps, pg.BytesLoaded) {
				return
			}
		case snap := <-sub.ch:
			if !handleSnapshot(snap) {
				return
			}
		case <-pingTicker.C:
			clientConn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if err := clientConn.WriteMessage(websocket.PingMessage, []byte{}); err != nil {
				return
			}
		case <-keepaliveTicker.C:
			if !firstPush && lastStatus == "CASCADE_RUN_STATUS_RUNNING" && time.Since(lastJSONWriteAt) >= streamRunningKeepaliveInterval {
				if err := emitJSON(StreamUpdatePayload{
					Type:      "noop",
					CascadeID: cascadeID,
					Status:    lastStatus,
					Rev:       connStreamRev,
				}); err != nil {
					return
				}
			}
		}
	}
}

// CascadeStepsResponse is returned by GET /gateway/cascade/steps for on-demand step pagination.
type CascadeStepsResponse struct {
	Steps      []TrajectoryStep `json:"steps"`
	TotalSteps int              `json:"totalSteps"`
	Offset     int              `json:"offset"`
	HasMore    bool             `json:"hasMore"`
}

// HandleCascadeSteps serves GET /gateway/cascade/steps?cascadeId=<id>&offset=<int>&limit=<int>
// so Web PWA clients receiving a windowed init slice (latest 120 steps) can fetch earlier steps on demand.
func (p *Proxy) HandleCascadeSteps(w http.ResponseWriter, r *http.Request) {
	w = wrapLangResponseWriter(w, r)
	if r.Method != http.MethodGet {
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	cascadeID := strings.TrimSpace(q.Get("cascadeId"))
	if cascadeID == "" {
		w.Header().Set(HeaderMgyError, ErrCodeInvalidCascadeID)
		http.Error(w, `{"error":"missing cascadeId"}`, http.StatusBadRequest)
		return
	}

	guestShare, isGuest := auth.GuestShareFromContext(r.Context())
	minStep := 0
	var liveGuestShare *auth.GuestShare
	if isGuest && guestShare != nil {
		if guestShare.CascadeID != cascadeID {
			writeJSONError(w, "forbidden: cascadeId outside guest share scope", http.StatusForbidden)
			return
		}
		liveGuestShare = guestShare
		if st := p.GuestShares(); st != nil {
			fresh, exists := st.GetByID(guestShare.ShareID)
			if !exists || fresh == nil {
				writeJSONError(w, auth.ErrGuestShareNotFound.Error(), http.StatusUnauthorized)
				return
			}
			if fresh.Status != auth.GuestShareStatusActive {
				writeJSONError(w, auth.ErrGuestShareExpired.Error(), http.StatusGone)
				return
			}
			liveGuestShare = fresh
		}
		if liveGuestShare.FromStepIndex > 0 {
			minStep = liveGuestShare.FromStepIndex
		}
	}

	limit := streamInitialStepWindow
	if rawLimit := strings.TrimSpace(q.Get("limit")); rawLimit != "" {
		if val, err := strconv.Atoi(rawLimit); err == nil && val > 0 {
			limit = val
			if limit > maxCascadeStepsPageSize {
				limit = maxCascadeStepsPageSize
			}
		}
	}

	hasOffset := q.Has("offset") && strings.TrimSpace(q.Get("offset")) != ""
	reqOffset := 0
	if hasOffset {
		if val, err := strconv.Atoi(strings.TrimSpace(q.Get("offset"))); err == nil && val >= 0 {
			reqOffset = val
		}
	}

	port, token, _ := p.ensureActiveUpstream(r.Context())
	if port == 0 {
		p.writeUpstreamUnavailable(w)
		return
	}
	if IsDeletedCascade(cascadeID) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set(HeaderMgyError, ErrCodeUpstreamNotFound)
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"cascade trajectory has been deleted"}`))
		return
	}

	rawResp, err := p.fetchUpstreamTrajectory(cascadeID, port, token)
	if err != nil {
		statusCode := http.StatusBadGateway
		if errors.Is(err, ErrUpstreamCascadeNotFound) {
			statusCode = http.StatusNotFound
		}
		errBytes, _ := json.Marshal(map[string]string{"error": sanitizeStreamErrorForClient(err)})
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if statusCode == http.StatusNotFound {
			w.Header().Set(HeaderMgyError, ErrCodeUpstreamNotFound)
		} else {
			annotateUpstreamErrorHeader(w.Header(), statusCode, errBytes)
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(errBytes)))
		w.WriteHeader(statusCode)
		_, _ = w.Write(errBytes)
		return
	}

	details := p.ParseTrajectoryDetailsCached(rawResp)
	allSteps := details.Steps
	total := len(allSteps)

	var start, end int
	if !hasOffset {
		start = total - limit
		if start < minStep {
			start = minStep
		}
		if start > total {
			start = total
		}
		end = total
	} else {
		start = reqOffset
		if start < minStep {
			start = minStep
		}
		if start > total {
			start = total
		}
		end = start + limit
		if end > total {
			end = total
		}
	}

	sliced := allSteps[start:end]
	if isGuest && liveGuestShare != nil {
		sliced = sanitizeGuestTrajectorySteps(sliced, liveGuestShare)
	} else if sliced == nil {
		sliced = []TrajectoryStep{}
	}
	respBytes, err := json.Marshal(CascadeStepsResponse{
		Steps:      sliced,
		TotalSteps: total,
		Offset:     start,
		HasMore:    start > minStep,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	sum := sha256.Sum256(respBytes)
	etag := fmt.Sprintf(`W/"steps-%x"`, sum[:12])
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, no-cache")
	if ifNoneMatchMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Length", strconv.Itoa(len(respBytes)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(respBytes)
}

var reLocalLoopbackAddr = regexp.MustCompile(`(?:https?://)?(?:127\.0\.0\.1|localhost|\[::1\]):\d+`)

// sanitizeStreamErrorForClient strips secrets and internal loopback host/port details before
// sending an upstream error string over the client WebSocket stream.
func sanitizeStreamErrorForClient(err error) string {
	if err == nil {
		return ""
	}
	s := logx.SanitizeDiagnosticLine(strings.TrimSpace(err.Error()))
	s = reLocalLoopbackAddr.ReplaceAllString(s, "upstream")
	return truncateUTF8(s, 256)
}

func truncateUTF8(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes]) + "..."
}
