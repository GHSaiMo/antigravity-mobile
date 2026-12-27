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
	ScheduledMessages       []ScheduledPromptItem  `json:"scheduledMessages,omitempty"`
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
// avoiding O(N) step struct walks on every WebSocket frame and building the fingerprint into a single stack buffer.
func (p *StreamUpdatePayload) FingerprintWithStepLightHashes(stepLightHashes []uint64) string {
	var stackBuf [512]byte
	b := stackBuf[:0]

	b = append(b, p.Status...)
	b = append(b, ':')
	b = strconv.AppendBool(b, p.HasError)

	var (
		hasSteps    = len(p.Steps) > 0
		contentHash uint64
		stepsHash   uint64
	)
	if hasSteps {
		last := &p.Steps[len(p.Steps)-1]
		lastLen := 0
		if last.PlannerResponse != nil {
			lastLen += len(last.PlannerResponse.Response) + len(last.PlannerResponse.Thinking)
			for i := range last.PlannerResponse.ToolCalls {
				tc := &last.PlannerResponse.ToolCalls[i]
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
		if last.PlannerResponse != nil {
			h := newFNV64()
			h.str(last.PlannerResponse.Response)
			h.str(last.PlannerResponse.Thinking)
			h.str(last.Content)
			if len(last.PlannerResponse.ToolCalls) > 0 {
				h.num(len(last.PlannerResponse.ToolCalls))
				for i := range last.PlannerResponse.ToolCalls {
					tc := &last.PlannerResponse.ToolCalls[i]
					h.str(tc.ID)
					h.str(tc.Name)
					h.num(len(tc.ArgumentsJson))
				}
			}
			contentHash = uint64(h)
		} else {
			contentHash = hashStrings(last.Content)
		}
		if len(stepLightHashes) == len(p.Steps) {
			stepsHash = combineStepLightHashes(stepLightHashes)
		} else {
			stepsHash = hashStepsLightSummary(p.Steps)
		}
		b = append(b, ':')
		b = strconv.AppendInt(b, int64(p.TotalSteps), 10)
		b = append(b, ':')
		b = strconv.AppendInt(b, int64(p.StepsOffset), 10)
		b = append(b, ':')
		b = strconv.AppendBool(b, p.HasMoreSteps)
		b = append(b, ':')
		b = strconv.AppendInt(b, int64(p.TotalTools), 10)
		b = append(b, ':')
		b = append(b, last.Type...)
		b = append(b, ':')
		b = append(b, last.Status...)
		b = append(b, ':')
		b = strconv.AppendInt(b, int64(lastLen), 10)
	}

	// msgsKey
	b = append(b, ':')
	b = strconv.AppendInt(b, int64(p.TotalMessages), 10)
	b = append(b, ':')
	b = strconv.AppendInt(b, int64(len(p.TurnOutline)), 10)
	b = append(b, ':')
	b = strconv.AppendBool(b, p.IsScheduledTask)
	if len(p.Messages) > 0 {
		lastMsg := &p.Messages[len(p.Messages)-1]
		mh := newFNV64()
		mh.flag(p.IsScheduledTask)
		mh.i64(int64(hashMessageItem(lastMsg)))
		for i := range p.Messages {
			m := &p.Messages[i]
			if m.IsScheduledTask {
				mh.str(m.ID)
				mh.u8(1)
			}
			if m.StepPlan != nil {
				mh.str(m.ID)
				hashStepPlanItem(&mh, m.StepPlan)
			}
			if m.Workflow != nil {
				mh.str(m.ID)
				hashWorkflowItem(&mh, m.Workflow)
			}
			if m.Subagent != nil {
				mh.str(m.ID)
				hashSubagentItem(&mh, m.Subagent)
			}
			if m.VoiceChat != nil {
				mh.str(m.ID)
				hashVoiceChatItem(&mh, m.VoiceChat)
			}
		}
		for i := range p.TurnOutline {
			mh.str(p.TurnOutline[i].Timestamp)
		}
		b = append(b, ':')
		b = append(b, lastMsg.ID...)
		b = append(b, ':')
		b = strconv.AppendInt(b, int64(len(lastMsg.Text)), 10)
		b = append(b, ':')
		b = strconv.AppendUint(b, uint64(mh), 16)
	}

	// Attention / proceed flags
	b = append(b, ':')
	b = strconv.AppendBool(b, p.CanProceed)
	b = append(b, ':')
	b = strconv.AppendBool(b, p.ProceedDismissed)
	b = append(b, ':')
	b = strconv.AppendBool(b, p.ErrorDismissed)
	b = append(b, ':')
	b = strconv.AppendBool(b, p.InteractionDismissed)
	b = append(b, ':')
	b = strconv.AppendBool(b, p.AttentionDismissed)
	b = append(b, ':')
	b = strconv.AppendInt(b, p.AttentionRev, 10)

	// piKey
	b = append(b, ':')
	if p.PendingInteraction == nil {
		b = append(b, "none"...)
	} else {
		pi := p.PendingInteraction
		pih := newFNV64()
		pih.str(pi.Type)
		pih.str(pi.TrajectoryID)
		pih.str(pi.SourceCascadeID)
		pih.num(pi.StepIndex)
		pih.str(pi.DefaultOptionID)
		pih.str(pi.Title)
		pih.str(pi.Action)
		pih.str(pi.Target)
		pih.str(pi.Description)
		pih.num(len(pi.Options))
		for i := range pi.Options {
			pih.str(pi.Options[i].ID)
			pih.str(pi.Options[i].Text)
			pih.num(pi.Options[i].Scope)
		}
		b = append(b, pi.Type...)
		b = append(b, ':')
		b = strconv.AppendInt(b, int64(pi.StepIndex), 10)
		b = append(b, ':')
		b = strconv.AppendUint(b, uint64(pih), 16)
	}

	// queuedKey
	b = append(b, ':')
	b = append(b, p.DeliveryStrategy...)
	b = append(b, ':')
	b = strconv.AppendBool(b, p.ManagedQueueEnabled)
	b = append(b, ':')
	b = append(b, p.QueueMode...)
	b = append(b, ':')
	b = strconv.AppendInt(b, int64(len(p.QueuedMessages)), 10)
	for i := range p.QueuedMessages {
		qm := &p.QueuedMessages[i]
		b = append(b, ';')
		b = append(b, qm.ID...)
		b = append(b, ':')
		b = strconv.AppendInt(b, int64(len(qm.Text)), 10)
		b = append(b, ':')
		b = strconv.AppendInt(b, int64(len(qm.Media)), 10)
	}
	b = append(b, "|sched:"...)
	b = strconv.AppendInt(b, int64(len(p.ScheduledMessages)), 10)
	for i := range p.ScheduledMessages {
		sm := &p.ScheduledMessages[i]
		b = append(b, ';')
		b = append(b, sm.ID...)
		b = append(b, ':')
		b = append(b, sm.Status...)
		b = append(b, ':')
		b = strconv.AppendInt(b, sm.DeliverAtMs, 10)
		b = append(b, ':')
		b = strconv.AppendInt(b, sm.UpdatedAtMs, 10)
		b = append(b, ':')
		b = append(b, sm.ErrorCode...)
	}

	// tasksKey
	b = append(b, ':')
	b = strconv.AppendInt(b, int64(len(p.RunningTasks)), 10)
	for i := range p.RunningTasks {
		rt := &p.RunningTasks[i]
		b = append(b, ';')
		b = append(b, rt.ID...)
		b = append(b, ':')
		b = strconv.AppendInt(b, int64(rt.StepIndex), 10)
		b = append(b, ':')
		b = append(b, rt.ToolSummary...)
	}
	if len(p.Subagents) > 0 {
		sh := newFNV64()
		sh.num(len(p.Subagents))
		for i := range p.Subagents {
			hashSubagentItem(&sh, &p.Subagents[i])
		}
		b = append(b, "|sa:"...)
		b = strconv.AppendUint(b, uint64(sh), 16)
	}
	for i := range p.SideQuestions {
		sq := &p.SideQuestions[i]
		b = append(b, "|sq:"...)
		b = append(b, sq.CascadeID...)
		b = append(b, ':')
		b = append(b, sq.Status...)
		b = append(b, ':')
		b = strconv.AppendInt(b, int64(sq.ForkStepIndex), 10)
		b = append(b, ':')
		b = append(b, sq.AnchorMessageID...)
		b = append(b, ':')
		b = strconv.AppendInt(b, int64(len(sq.AnswerPreview)), 10)
	}
	if p.BranchOrigin != nil {
		b = append(b, "|bo:"...)
		b = append(b, p.BranchOrigin.ParentCascadeID...)
		b = append(b, ':')
		b = append(b, p.BranchOrigin.ParentTitle...)
		b = append(b, ':')
		b = strconv.AppendInt(b, int64(p.BranchOrigin.ForkStepIndex), 10)
		b = append(b, ':')
		b = strconv.AppendBool(b, p.BranchOrigin.IsSideQuestion)
	}

	// Models and title
	b = append(b, ':')
	b = append(b, p.ActiveModel...)
	b = append(b, ':')
	b = append(b, p.DesktopActiveModel...)
	b = append(b, ':')
	b = append(b, p.Title...)

	// swarmKey
	b = append(b, ':')
	if p.Swarm != nil && p.Swarm.Active {
		b = append(b, p.Swarm.CoordinatorID...)
		b = append(b, ':')
		b = strconv.AppendInt(b, int64(p.Swarm.WorkingCount), 10)
		b = append(b, ':')
		b = strconv.AppendInt(b, int64(p.Swarm.TotalMembers), 10)
		b = append(b, ':')
		b = strconv.AppendInt(b, int64(p.Swarm.LatestSeq), 10)
		b = append(b, ':')
		b = strconv.AppendInt(b, int64(p.Swarm.AttentionCount), 10)
		b = append(b, ':')
		b = append(b, p.Swarm.Phase...)
	} else {
		b = append(b, "none"...)
	}

	// cmKey
	b = append(b, ':')
	if cm := p.ContextMeter; cm != nil {
		b = strconv.AppendInt(b, cm.UsedTokens, 10)
		b = append(b, ':')
		b = strconv.AppendInt(b, cm.OutputTokens, 10)
		b = append(b, ':')
		b = strconv.AppendInt(b, cm.CacheReadTokens, 10)
		b = append(b, ':')
		b = strconv.AppendFloat(b, cm.TokensPerSecond, 'f', 1, 64)
		b = append(b, ':')
		b = strconv.AppendInt(b, int64(cm.CacheMissStreak), 10)
		b = append(b, ':')
		b = append(b, cm.CacheStatus...)
		b = append(b, ':')
		b = append(b, cm.ModelName...)
		b = append(b, ':')
		b = append(b, cm.RequestedModel...)
		b = append(b, ':')
		b = append(b, cm.ResponseModel...)
		b = append(b, ':')
		b = append(b, cm.LastActivityAt...)
		b = append(b, ':')
		b = append(b, cm.LastModelCallAt...)
		b = append(b, ':')
		b = strconv.AppendInt(b, int64(cm.SessionSteps), 10)
		b = append(b, ':')
		b = strconv.AppendInt(b, cm.SessionTotalTokens, 10)
		b = append(b, ':')
		b = strconv.AppendBool(b, cm.Compacted)
		b = append(b, ':')
		b = strconv.AppendInt(b, int64(cm.CheckpointCount), 10)
	} else {
		b = append(b, "none"...)
	}
	if p.SubagentModel != "" {
		b = append(b, "|sam:"...)
		b = append(b, p.SubagentModel...)
	}

	// sugKey
	b = append(b, ':')
	b = strconv.AppendInt(b, int64(len(p.SuggestedResponses)), 10)
	b = append(b, ':')
	b = append(b, p.SuggestedResponseSource...)
	b = append(b, ':')
	for i, sr := range p.SuggestedResponses {
		if i > 0 {
			b = append(b, '|')
		}
		b = append(b, sr...)
	}

	// tpKey
	b = append(b, ':')
	if p.TaskProgress != nil {
		b = append(b, p.TaskProgress.TaskName...)
		b = append(b, ':')
		b = append(b, p.TaskProgress.TaskStatus...)
		b = append(b, ':')
		b = append(b, p.TaskProgress.TaskSummary...)
	}
	if p.ActiveFocus != "" || p.ActiveFocusStarted != "" || p.ActivePlan != nil || len(p.LiveTextTranslations) > 0 {
		ph := newFNV64()
		ph.str(p.ActiveFocus)
		ph.str(p.ActiveFocusStarted)
		hashStepPlanItem(&ph, p.ActivePlan)
		if len(p.LiveTextTranslations) > 0 {
			// Order-independent commutative mixing avoids allocating & sorting a key slice per frame.
			var xorSum, addSum uint64
			for k, v := range p.LiveTextTranslations {
				eh := newFNV64()
				eh.str(k)
				eh.str(v)
				ev := uint64(eh)
				xorSum ^= ev
				addSum += ev
			}
			ph.num(len(p.LiveTextTranslations))
			ph.i64(int64(xorSum))
			ph.i64(int64(addSum))
		}
		b = append(b, '|')
		b = strconv.AppendUint(b, uint64(ph), 16)
	}
	if p.GuestShare != nil {
		b = append(b, "|gs:"...)
		b = append(b, p.GuestShare.ShareID...)
		b = append(b, ':')
		b = append(b, p.GuestShare.Status...)
		b = append(b, ':')
		b = append(b, p.GuestShare.Mode...)
		b = append(b, ':')
		b = append(b, p.GuestShare.PermissionMode...)
		b = append(b, ':')
		b = strconv.AppendInt(b, int64(p.GuestShare.FromStepIndex), 10)
		b = append(b, ':')
		b = strconv.AppendInt(b, int64(p.GuestShare.GuestTurnCount), 10)
		b = append(b, ':')
		b = strconv.AppendInt(b, int64(p.GuestShare.ActiveConns), 10)
		b = append(b, ':')
		b = append(b, p.GuestShare.ExpiresAt...)
	}
	if len(p.CIRuns) > 0 {
		b = append(b, "|ci:"...)
		b = append(b, ciRunsSliceFingerprint(p.CIRuns)...)
	}

	if hasSteps {
		b = append(b, ':')
		b = strconv.AppendUint(b, contentHash, 16)
		b = append(b, ':')
		b = strconv.AppendUint(b, stepsHash, 16)
	}
	return string(b)
}

// hashRequestedInteraction folds all 18 StepRequestedInteraction oneof variants into h
// so consecutive permission/approval transitions on the same StepIndex never alias in
// rawTrajectorySignature, hashStepLight, or delta hashStepFull.
func hashRequestedInteraction(h *fnv64, ri *StepRequestedInteraction) {
	if ri == nil {
		h.u8(0)
		return
	}
	h.u8(1)
	if ri.Permission != nil {
		h.u8(1)
		h.str(ri.Permission.Resource.Action)
		h.str(ri.Permission.Resource.Target)
		h.str(ri.Permission.ActionDescription)
		h.str(ri.Permission.PersistSuggestionType)
		h.num(len(ri.Permission.ApprovalScopeFilter))
		for _, sf := range ri.Permission.ApprovalScopeFilter {
			h.str(sf)
		}
	} else {
		h.u8(0)
	}
	if ri.AskQuestion != nil {
		h.u8(1)
		h.num(len(ri.AskQuestion.Questions))
		for i := range ri.AskQuestion.Questions {
			q := &ri.AskQuestion.Questions[i]
			h.str(q.Question)
			h.flag(q.IsMultiSelect)
			h.num(len(q.Options))
			for j := range q.Options {
				h.str(q.Options[j].ID)
				h.str(q.Options[j].Text)
			}
		}
	} else {
		h.u8(0)
	}
	if ri.RunCommand != nil {
		h.u8(1)
		h.str(ri.RunCommand.CommandLine)
	} else {
		h.u8(0)
	}
	if ri.FilePermission != nil {
		h.u8(1)
		h.str(ri.FilePermission.AbsolutePathURI)
	} else {
		h.u8(0)
	}
	if ri.ApprovalInteraction != nil {
		h.u8(1)
		h.str(ri.ApprovalInteraction.Title)
		h.str(ri.ApprovalInteraction.Description)
		h.flag(ri.ApprovalInteraction.Confirm)
	} else {
		h.u8(0)
	}
	if ri.Mcp != nil {
		h.u8(1)
		h.flag(ri.Mcp.Confirm)
	} else {
		h.u8(0)
	}
	if ri.Elicitation != nil {
		h.u8(1)
		h.str(ri.Elicitation.ServerName)
		h.str(ri.Elicitation.Mode)
		h.str(ri.Elicitation.Message)
		h.str(ri.Elicitation.RequestedSchemaJSON)
		h.str(ri.Elicitation.URL)
	} else {
		h.u8(0)
	}
	hashConfirmSpec := func(spec *StepConfirmInteractionSpec) {
		if spec == nil {
			h.u8(0)
			return
		}
		h.u8(1)
		h.flag(spec.Confirm)
		h.str(spec.Title)
		h.str(spec.Description)
		h.str(spec.CommandLine)
		h.str(spec.URL)
	}
	hashConfirmSpec(ri.SendCommandInput)
	hashConfirmSpec(ri.OpenBrowserUrl)
	hashConfirmSpec(ri.BrowserAction)
	hashConfirmSpec(ri.OpenBrowserSetup)
	hashConfirmSpec(ri.ConfirmBrowserSetup)
	hashConfirmSpec(ri.ExecuteBrowserJavascript)
	hashConfirmSpec(ri.CaptureBrowserScreenshot)
	hashConfirmSpec(ri.ClickBrowserPixel)
	hashConfirmSpec(ri.ReadUrlContent)
	hashConfirmSpec(ri.RunExtensionCode)
	if ri.Deploy != nil {
		h.u8(1)
		h.num(len(ri.Deploy.DeployTargetOptions))
		for _, opt := range ri.Deploy.DeployTargetOptions {
			h.str(opt)
		}
	} else {
		h.u8(0)
	}
}

// hashStepLight computes a fast, allocation-free, position-independent per-step light digest
// (type + status + interaction content + output/content lengths). Position indices are folded
// by combineStepLightHashes / hashStepsLightSummary so paged sub-windows [stepsBaseOffset:]
// produce identical digests to full recomputation.
func hashStepLight(s *TrajectoryStep) uint64 {
	h := newFNV64()
	h.str(s.Type)
	h.str(s.Status)
	h.num(len(s.Content))
	hashRequestedInteraction(&h, s.RequestedInteraction)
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
		for j := range ri.TitleParts {
			if tp := &ri.TitleParts[j]; tp.Agent != nil {
				h.str(tp.Agent.ConversationID)
				h.str(tp.Agent.Title)
			}
		}
		h.num(len(ri.ContentBlocks))
		for j := range ri.ContentBlocks {
			cb := &ri.ContentBlocks[j]
			if cb.Terminal != nil {
				h.num(len(cb.Terminal.Output))
				h.num(len(cb.Terminal.Command))
			}
			if cb.Agent != nil {
				h.str(cb.Agent.ConversationID)
				h.str(cb.Agent.Title)
			}
			if cb.Step != nil {
				h.str(cb.Step.Status)
				if cb.Step.RenderInfo != nil {
					h.num(len(cb.Step.RenderInfo.ContentBlocks))
				}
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
	if s.McpTool != nil {
		h.u8(1)
		h.str(s.McpTool.ServerName)
		h.str(s.McpTool.ToolName)
		h.num(len(s.McpTool.ResultString))
		if s.McpTool.AppView != nil {
			h.str(s.McpTool.AppView.ResourceURI)
			h.num(len(s.McpTool.AppView.CallToolResultJSON))
		}
	}
	if s.TaskBoundary != nil {
		h.u8(1)
		h.str(s.TaskBoundary.TaskName)
		h.str(s.TaskBoundary.TaskStatus)
		h.num(len(s.TaskBoundary.TaskSummary))
		h.str(s.TaskBoundary.Mode)
	}
	if s.CaptureBrowserScreenshot != nil {
		h.u8(1)
		h.str(s.CaptureBrowserScreenshot.ScreenshotURI)
		h.num(len(s.CaptureBrowserScreenshot.ImageBase64))
		h.str(s.CaptureBrowserScreenshot.URL)
	}
	if s.AskQuestion != nil {
		h.u8(1)
		h.num(len(s.AskQuestion.Questions))
		for i := range s.AskQuestion.Questions {
			h.num(len(s.AskQuestion.Questions[i].SelectedOptionIDs))
			h.num(len(s.AskQuestion.Questions[i].WriteInResponse))
		}
	}
	if len(s.CompletedInteractions) > 0 {
		h.num(len(s.CompletedInteractions))
		for i := range s.CompletedInteractions {
			ci := &s.CompletedInteractions[i]
			if ci.Response != nil {
				h.num(ci.Response.StepIndex)
				if ci.Response.AskQuestion != nil {
					h.num(len(ci.Response.AskQuestion.Responses))
				}
			}
		}
	}
	if s.Checkpoint != nil {
		h.u8(1)
		h.num(len(s.Checkpoint.SessionSummary))
		h.num(len(s.Checkpoint.CodeChangeSummary))
		h.flag(s.Checkpoint.ModelSummarizationFailed)
	}
	if s.SuggestedResponses != nil {
		h.num(len(s.SuggestedResponses.Suggestions))
	}
	return uint64(h)
}

const stepLightMixMul uint64 = 0x9e3779b97f4a7c15

func mixStepLightDigest(acc uint64, idx int, stepHash uint64) uint64 {
	acc ^= stepHash + stepLightMixMul + uint64(idx)*fnvPrime64 + (acc << 6) + (acc >> 2)
	return acc * fnvPrime64
}

func combineStepLightHashes(hashes []uint64) uint64 {
	acc := (fnvOffset64 ^ uint64(len(hashes))) * fnvPrime64
	for i, v := range hashes {
		acc = mixStepLightDigest(acc, i, v)
	}
	return acc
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
	acc := (fnvOffset64 ^ uint64(len(steps))) * fnvPrime64
	for i := range steps {
		acc = mixStepLightDigest(acc, i, hashStepLight(&steps[i]))
	}
	return acc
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
		lastPam := &raw.PendingAgentMessages[pamCount-1]
		lastPamID = lastPam.ID
		lastPamLen = len(lastPam.Content)
	}

	var stackBuf [256]byte
	b := stackBuf[:0]
	if n == 0 {
		b = append(b, raw.Status...)
		b = append(b, ':')
		b = strconv.AppendInt(b, 0, 10)
		b = append(b, ':')
		b = append(b, title...)
		b = append(b, ':')
		b = strconv.AppendInt(b, int64(pamCount), 10)
		b = append(b, ':')
		b = append(b, lastPamID...)
		b = append(b, ':')
		b = strconv.AppendInt(b, int64(lastPamLen), 10)
		return string(b)
	}

	var cachedLightHashes []uint64
	if cid := raw.Trajectory.CascadeID; cid != "" {
		defaultTrajCache.trajCacheMu.RLock()
		if cached, ok := defaultTrajCache.trajCache[cid]; ok && cached != nil && cached.data == raw && len(cached.stepLightHashes) == n {
			cachedLightHashes = cached.stepLightHashes
		}
		defaultTrajCache.trajCacheMu.RUnlock()
	}
	var allStepsHash uint64
	if len(cachedLightHashes) == n {
		allStepsHash = combineStepLightHashes(cachedLightHashes)
	} else {
		allStepsHash = hashStepsLightSummary(steps)
	}
	last := &steps[n-1]
	hasPI := last.RequestedInteraction != nil

	var contentHash uint64
	if last.PlannerResponse != nil {
		h := newFNV64()
		h.str(last.PlannerResponse.Response)
		h.str(last.PlannerResponse.Thinking)
		h.str(last.Content)
		if len(last.PlannerResponse.ToolCalls) > 0 {
			h.num(len(last.PlannerResponse.ToolCalls))
			for i := range last.PlannerResponse.ToolCalls {
				tc := &last.PlannerResponse.ToolCalls[i]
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
	b = append(b, raw.Status...)
	b = append(b, ':')
	b = strconv.AppendInt(b, int64(n), 10)
	b = append(b, ':')
	b = append(b, last.Type...)
	b = append(b, ':')
	b = append(b, last.Status...)
	b = append(b, ':')
	b = strconv.AppendUint(b, allStepsHash, 16)
	b = append(b, ':')
	b = strconv.AppendBool(b, hasPI)
	b = append(b, ':')
	b = append(b, title...)
	b = append(b, ':')
	b = strconv.AppendInt(b, int64(pamCount), 10)
	b = append(b, ':')
	b = append(b, lastPamID...)
	b = append(b, ':')
	b = strconv.AppendInt(b, int64(lastPamLen), 10)
	b = append(b, ':')
	b = strconv.AppendUint(b, contentHash, 16)
	return string(b)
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
	if isGuest && guestShare != nil && streamDeviceID == "" {
		streamDeviceID = guestShare.GuestDeviceID
	}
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
		streamTitle = i18n.CatFor(streamUILang, "proxy.stream.current_session")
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
							initDesktopModel := snap.desktopModel
							initDesktopModelName := snap.desktopModelName
							if isGuest {
								initDesktopModel = ""
								initDesktopModelName = ""
							}
							emitErr = emitJSON(StreamUpdatePayload{
								Type:                   "init",
								Rev:                    connStreamRev,
								CascadeID:              cascadeID,
								Title:                  streamTitle,
								Status:                 "CASCADE_RUN_STATUS_IDLE",
								Error:                  safeErr,
								DesktopActiveModel:     initDesktopModel,
								DesktopActiveModelName: initDesktopModelName,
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
			ScheduledMessages:       details.ScheduledMessages,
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
						"type":       "guest_state",
						"cascadeId":  cascadeID,
						"status":     auth.GuestShareStatusExpired,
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

		if len(payload.Messages) > 0 {
			payload.Messages = compactMessagesForMobileWire(payload.Messages, defaultMobileWireBudgetBytes)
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
