package proxy

import (
	"compress/flate"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/logx"
)

const (
	streamInitialStepWindow = 120
	maxCascadeStepsPageSize = 500
)

// streamRunningKeepaliveInterval bounds silent periods while RUNNING so proxies/tunnels stay alive across >5 min thinking.
var streamRunningKeepaliveInterval = 25 * time.Second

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

	// Delta framing, only set for clients that connect with delta=1 (see streamDeltaState).
	Delta      bool     `json:"delta,omitempty"`
	MessageIDs []string `json:"messageIds,omitempty"`
	StepsFrom  *int     `json:"stepsFrom,omitempty"`
}

// Fingerprint computes a fast signature to detect changes and prevent redundant pushes.
func (p *StreamUpdatePayload) Fingerprint() string {
	piKey := "none"
	if p.PendingInteraction != nil {
		piKey = fmt.Sprintf("%s:%d:%s", p.PendingInteraction.Type, p.PendingInteraction.StepIndex, p.PendingInteraction.DefaultOptionID)
	}
	queuedKey := fmt.Sprintf("%t:%s:%d", p.ManagedQueueEnabled, p.QueueMode, len(p.QueuedMessages))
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
		var sb strings.Builder
		sb.WriteString(tasksKey)
		for _, sa := range p.Subagents {
			fmt.Fprintf(&sb, ";%s:%s:%d:%s", sa.ConversationID, sa.Status, sa.StepCount, sa.Role)
		}
		tasksKey = sb.String()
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
		tasksKey += fmt.Sprintf("|bo:%s:%d:%t", p.BranchOrigin.ParentCascadeID, p.BranchOrigin.ForkStepIndex, p.BranchOrigin.IsSideQuestion)
	}
	msgsKey := fmt.Sprintf("%d:%d:%t", p.TotalMessages, len(p.TurnOutline), p.IsScheduledTask)
	if len(p.Messages) > 0 {
		lastMsg := p.Messages[len(p.Messages)-1]
		mh := newFNV64()
		mh.flag(p.IsScheduledTask)
		mh.str(lastMsg.ID)
		mh.str(lastMsg.Text)
		mh.str(lastMsg.FocusText)
		mh.str(lastMsg.StartedAt)
		mh.str(lastMsg.Timestamp)
		mh.str(lastMsg.CompletedAt)
		mh.i64(lastMsg.DurationMs)
		mh.num(lastMsg.ToolCount)
		mh.num(len(lastMsg.ToolDetails))
		for i := range lastMsg.ToolDetails {
			hashToolDetailItem(&mh, &lastMsg.ToolDetails[i])
		}
		mh.num(len(lastMsg.ThinkingBlocks))
		for i := range lastMsg.ThinkingBlocks {
			hashThinkingBlockItem(&mh, &lastMsg.ThinkingBlocks[i])
		}
		for i := range p.Messages {
			if p.Messages[i].IsScheduledTask {
				mh.str(p.Messages[i].ID)
				mh.u8(1)
			}
			if p.Messages[i].StepPlan != nil {
				mh.str(p.Messages[i].ID)
				hashStepPlanItem(&mh, p.Messages[i].StepPlan)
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
		cmKey = fmt.Sprintf("%d:%d:%d:%.1f:%d:%s:%s:%s:%s:%s:%d:%d:%t:%d",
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
	if len(p.Steps) == 0 {
		return fmt.Sprintf("%s:%t:%s:%t:%t:%t:%t:%t:%s:%s:%s:%s:%s:%s:%s:%s:%s:%s", p.Status, p.HasError, msgsKey, p.CanProceed, p.ProceedDismissed, p.ErrorDismissed, p.InteractionDismissed, p.AttentionDismissed, piKey, queuedKey, tasksKey, p.ActiveModel, p.DesktopActiveModel, p.Title, swarmKey, cmKey, sugKey, tpKey)
	}
	last := p.Steps[len(p.Steps)-1]
	lastLen := 0
	if last.PlannerResponse != nil {
		lastLen += len(last.PlannerResponse.Response) + len(last.PlannerResponse.Thinking)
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
		contentHash = hashStrings(last.PlannerResponse.Response, last.PlannerResponse.Thinking, last.Content)
	} else {
		contentHash = hashStrings(last.Content)
	}
	stepsHash := hashStepsLightSummary(p.Steps)
	return fmt.Sprintf("%s:%t:%d:%d:%t:%d:%s:%s:%d:%s:%t:%t:%t:%t:%t:%s:%s:%s:%s:%s:%s:%s:%s:%s:%s:%x:%x", p.Status, p.HasError, p.TotalSteps, p.StepsOffset, p.HasMoreSteps, p.TotalTools, last.Type, last.Status, lastLen, msgsKey, p.CanProceed, p.ProceedDismissed, p.ErrorDismissed, p.InteractionDismissed, p.AttentionDismissed, piKey, queuedKey, tasksKey, p.ActiveModel, p.DesktopActiveModel, p.Title, swarmKey, cmKey, sugKey, tpKey, contentHash, stepsHash)
}

// hashStepsLightSummary computes a fast, allocation-free FNV-64 fingerprint across ALL steps
// (index + type + status + interaction presence + output/content lengths) so mutations in
// earlier steps[0..n-2] (parallel tools, background tasks, subagent calls) are always detected.
func hashStepsLightSummary(steps []TrajectoryStep) uint64 {
	h := newFNV64()
	h.num(len(steps))
	for i := range steps {
		s := &steps[i]
		h.num(i)
		h.str(s.Type)
		h.str(s.Status)
		h.num(len(s.Content))
		h.flag(s.RequestedInteraction != nil)
		if s.PlannerResponse != nil {
			h.num(len(s.PlannerResponse.Response))
			h.num(len(s.PlannerResponse.Thinking))
			h.num(len(s.PlannerResponse.RawThinking))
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

	allStepsHash := hashStepsLightSummary(steps)
	last := steps[n-1]
	hasPI := (last.RequestedInteraction != nil)

	var contentHash uint64
	if last.PlannerResponse != nil {
		contentHash = hashStrings(last.PlannerResponse.Response, last.PlannerResponse.Thinking, last.Content)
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
func (p *Proxy) HandleCascadeStream(w http.ResponseWriter, r *http.Request) {
	cascadeID := r.URL.Query().Get("cascadeId")
	if cascadeID == "" {
		http.Error(w, "missing cascadeId", http.StatusBadRequest)
		return
	}

	format := r.URL.Query().Get("format")
	clientType := r.URL.Query().Get("client")
	ua := r.UserAgent()
	isMessagesOnly := format == "messages" || clientType == "ios" ||
		((strings.Contains(ua, "CFNetwork") || strings.Contains(ua, "Darwin") || strings.Contains(ua, "Antigravity")) && !strings.Contains(ua, "Mozilla"))

	wantDelta := r.URL.Query().Get("delta") == "1"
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
	var deltaState streamDeltaState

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

	releaseReactive := p.agentStateHub.Acquire(p, cascadeID)
	defer releaseReactive()

	if verboseRPC {
		slog.Info("[Stream] WS client connected", "cascadeId", cascadeID, "remote", r.RemoteAddr, "client", clientType, "format", format)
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
	streamTitle := p.lookupCascadeTitle(cascadeID, curPort, curToken)
	if streamTitle == "" {
		streamTitle = i18n.T14For(streamUILang, "当前会话", "目前對話", "Current Session", "現在のセッション", "Mevcut Oturum", "Phiên hiện tại", "현재 세션", "Sessão atual", "Текущая сессия", "Sesión actual", "Aktuelle Sitzung", "Session actuelle", "Sesi saat ini", "เซสชันปัจจุบัน")
	}
	p.SetActiveStream(cascadeID, streamTitle)
	defer p.ClearActiveStream(cascadeID)

	touchCh, cleanupTouch := p.registerStreamTouchListener(cascadeID)
	defer cleanupTouch()

	var writeMu sync.Mutex
	writeJSON := func(v interface{}) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		clientConn.SetWriteDeadline(time.Now().Add(15 * time.Second))
		return clientConn.WriteJSON(v)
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

	// P7: do the first fetch synchronously before entering the select loop to
	// eliminate the 50ms latency on initial stream push.
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()

	pingTicker := time.NewTicker(20 * time.Second)
	defer pingTicker.Stop()

	lastFingerprint := ""
	lastRawSig := ""
	firstPush := true
	firstFetchErrCount := 0
	lastFirstFetchErrMsg := ""
	lastFirstFetchEmitAt := time.Time{}
	lastJSONWriteAt := time.Now()
	var connStreamRev uint64
	resumedFromRev := false
	stepsBaseOffset := 0
	stepsBaseOffsetSet := false
	if wantDelta && sinceRev > 0 {
		if savedDelta, savedFP, ok := p.streamResume.lookup(sinceRev, cascadeID, isMessagesOnly, omitMessages); ok {
			savedOff, hasOff := p.streamResume.lookupStepsOffset(sinceRev)
			// Only resume when pagination mode is compatible with the saved window offset.
			if wantPagedSteps || !hasOff || savedOff == 0 {
				deltaState = savedDelta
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
	cachedStreamTitle := streamTitle
	lastTitleLookupTime := time.Time{}
	var lastDetails TrajectoryDetails
	var lastSummarySig uint64
	haveSummarySig := false
	var lastFetchAt time.Time
	forceFreshNext := false
	const streamTouchCoalesceWindow = 65 * time.Millisecond

	var lastWriteMu sync.Mutex
	emitJSON := func(v interface{}) error {
		lastWriteMu.Lock()
		lastJSONWriteAt = time.Now()
		lastWriteMu.Unlock()
		return writeJSON(v)
	}
	getLastJSONWriteAt := func() time.Time {
		lastWriteMu.Lock()
		defer lastWriteMu.Unlock()
		return lastJSONWriteAt
	}
	emitProgress := func(stage string, percent int, detail string, loadedSteps, expectedSteps int, bytesLoaded int64) {
		if !wantProgress || !firstPush || resumedFromRev {
			return
		}
		if percent < 0 {
			percent = 0
		} else if percent > 99 {
			percent = 99
		}
		_ = emitJSON(StreamUpdatePayload{
			Type:            "progress",
			CascadeID:       cascadeID,
			Title:           cachedStreamTitle,
			Status:          "CASCADE_RUN_STATUS_IDLE",
			ProgressStage:   stage,
			ProgressPercent: percent,
			ProgressDetail:  detail,
			LoadedSteps:     loadedSteps,
			ExpectedSteps:   expectedSteps,
			BytesLoaded:     bytesLoaded,
		})
	}
	if wantProgress && !resumedFromRev {
		emitProgress("connecting", 12, "", 0, 0, 0)
	}

	// fetchAndSend does one poll + send cycle. Returns false if the connection should close.
	fetchAndSend := func() bool {
		lastFetchAt = time.Now()
		p.mu.RLock()
		port := p.activePort
		token := p.activeToken
		p.mu.RUnlock()

		if port == 0 {
			ticker.Reset(1000 * time.Millisecond)
			return true
		}

		recentlyMutated := isCascadeRecentlyMutated(cascadeID)
		maxAge := 340 * time.Millisecond
		if forceFreshNext {
			maxAge = 0
			forceFreshNext = false
		} else if firstPush {
			// Baseline for the idle change detector below, taken before the first full fetch.
			lastSummarySig, haveSummarySig = p.cascadeSummarySignature(cascadeID, port, token)
		} else if recentlyMutated {
			maxAge = 250 * time.Millisecond
		} else if lastDetails.Status != "" && lastDetails.Status != "CASCADE_RUN_STATUS_RUNNING" && len(lastDetails.QueuedMessages) == 0 {
			// Idle: the full trajectory is only refetched every 15s, but a run started elsewhere (e.g. on
			// the desktop) must show up promptly. The shared conversation list (1s TTL, also used by list
			// clients and the events hub) is a cheap change detector: refetch as soon as this cascade's
			// entry changes.
			maxAge = 15 * time.Second
			if sig, ok := p.cascadeSummarySignature(cascadeID, port, token); ok {
				if haveSummarySig && sig != lastSummarySig {
					maxAge = 0
				}
				lastSummarySig, haveSummarySig = sig, true
			}
		}

		var stopProgressRelay func()
		if firstPush && wantProgress && !resumedFromRev {
			emitProgress("loading_trajectory", 18, "", 0, 0, 0)
			progCh, unsub := defaultTrajectoryProgressHub.subscribe(cascadeID)
			doneRelay := make(chan struct{})
			relayExited := make(chan struct{})
			var relayOnce sync.Once
			safeGo("stream.progressRelay", func() {
				defer close(relayExited)
				for {
					select {
					case pg := <-progCh:
						emitProgress(pg.Stage, pg.Percent, "", pg.LoadedSteps, pg.ExpectedSteps, pg.BytesLoaded)
					case <-doneRelay:
						return
					case <-closeCh:
						return
					}
				}
			})
			stopProgressRelay = func() {
				relayOnce.Do(func() {
					close(doneRelay)
					unsub()
					<-relayExited
				})
			}
		}

		t1 := time.Now()
		rawResp, err := p.fetchUpstreamTrajectoryWithMaxAge(cascadeID, port, token, maxAge)
		// Fallback on initial stream load: if an unloaded/historical trajectory is not yet in
		// upstream memory (returns error or 0 steps), invoke LoadTrajectory and retry once so the
		// stream never stalls in a 1000ms empty-init retry loop.
		if firstPush && (err != nil || (rawResp != nil && len(rawResp.Trajectory.Steps) == 0)) && port > 0 && !strings.Contains(fmt.Sprint(err), errUpstreamTrajectoryTooLarge.Error()) {
			emitProgress("loading_trajectory", 32, "disk_restore", 0, 0, 0)
			if loadErr := p.LoadTrajectory(cascadeID, port, token); loadErr == nil {
				defaultTrajCache.trajCacheMu.Lock()
				delete(defaultTrajCache.trajCache, cascadeID)
				defaultTrajCache.trajCacheMu.Unlock()
				trajFlights.forget(cascadeID)
				if retryResp, retryErr := p.fetchUpstreamTrajectoryWithMaxAge(cascadeID, port, token, 0); retryErr == nil && retryResp != nil {
					rawResp = retryResp
					err = nil
				}
			}
		}
		if stopProgressRelay != nil {
			stopProgressRelay()
		}
		if time.Since(t1) > 100*time.Millisecond {
			slog.Debug("stream perf: slow fetchUpstream", "cascade_id", cascadeID, "took", time.Since(t1))
		}
		desktopModel, desktopModelName := readDesktopSelectedModelCached(time.Second)
		if err != nil {
			safeErr := sanitizeStreamErrorForClient(err)
			firstFetchErrCount++
			if firstPush {
				shouldEmit := firstFetchErrCount == 1 ||
					safeErr != lastFirstFetchErrMsg ||
					time.Since(lastFirstFetchEmitAt) >= 5*time.Second
				if shouldEmit {
					var emitErr error
					switch {
					case wantRetryFrames:
						// Client explicitly opted in to non-destructive "retry" frames (e.g. ?retry=1).
						emitErr = emitJSON(StreamUpdatePayload{
							Type:                   "retry",
							Rev:                    connStreamRev,
							CascadeID:              cascadeID,
							Title:                  streamTitle,
							Status:                 "CASCADE_RUN_STATUS_IDLE",
							Error:                  safeErr,
							DesktopActiveModel:     desktopModel,
							DesktopActiveModelName: desktopModelName,
						})
					case resumedFromRev:
						// Legacy client resuming from sinceRev does not recognize "retry" and would
						// wipe its delta baseline on an empty "init". Send a non-destructive "noop".
						emitErr = emitJSON(StreamUpdatePayload{
							Type:      "noop",
							Rev:       connStreamRev,
							CascadeID: cascadeID,
							Status:    "CASCADE_RUN_STATUS_IDLE",
						})
					default:
						// Legacy cold-start client: emit a single "init" error frame on the first
						// failure so it exits loading state instead of spinning forever, without
						// spamming every second on permanent failures.
						if firstFetchErrCount == 1 {
							emitErr = emitJSON(StreamUpdatePayload{
								Type:                   "init",
								Rev:                    connStreamRev,
								CascadeID:              cascadeID,
								Title:                  streamTitle,
								Status:                 "CASCADE_RUN_STATUS_IDLE",
								Error:                  safeErr,
								DesktopActiveModel:     desktopModel,
								DesktopActiveModelName: desktopModelName,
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
			// Progressive backoff on persistent initial fetch errors to avoid hammering upstream.
			backoff := 1000 * time.Millisecond
			if firstFetchErrCount >= 6 {
				backoff = 5000 * time.Millisecond
			} else if firstFetchErrCount >= 3 {
				backoff = 2000 * time.Millisecond
			}
			ticker.Reset(backoff)
			return true
		}
		firstFetchErrCount = 0
		lastFirstFetchErrMsg = ""

		cmSig := p.contextMeterCacheSignature(cascadeID)
		rawSig := rawTrajectorySignature(rawResp) + "|" + p.subagentLiveSignature(rawResp) + "|" + p.sideQuestionLiveSignature(cascadeID) + "|" + GetSwarmSignature(cascadeID) + "|" + desktopModel + "|" + p.liveStreamAuxSignature(cascadeID) + "|" + p.proceedDismissedSignature(cascadeID, len(rawResp.Trajectory.Steps)) + "|" + p.nextPromptSignature(cascadeID) + "|" + p.liveTextTranslateSignature(cascadeID) + "|" + cmSig
		if !firstPush && rawSig == lastRawSig && (time.Since(lastTitleLookupTime) < 2*time.Second || cachedStreamTitle != "") {
			// Fast path: Upstream trajectory has not changed at all.
			// Keep L7 stream alive across >5 minute silent thinking via lightweight JSON noop every 25s.
			if lastDetails.Status == "CASCADE_RUN_STATUS_RUNNING" && time.Since(getLastJSONWriteAt()) >= streamRunningKeepaliveInterval {
				if errKeepalive := emitJSON(StreamUpdatePayload{
					Type:      "noop",
					CascadeID: cascadeID,
					Status:    lastDetails.Status,
					Rev:       connStreamRev,
				}); errKeepalive != nil {
					return false
				}
			}
			// Skip full steps scan, regex image extraction, and payload construction.
			if lastDetails.Status == "CASCADE_RUN_STATUS_RUNNING" || len(lastDetails.QueuedMessages) > 0 {
				if p.agentStateHub.IsLive(cascadeID) {
					ticker.Reset(900 * time.Millisecond)
				} else {
					ticker.Reset(350 * time.Millisecond)
				}
			} else if recentlyMutated {
				ticker.Reset(300 * time.Millisecond)
			} else {
				ticker.Reset(2000 * time.Millisecond)
			}
			return true
		}
		lastRawSig = rawSig

		emitProgress("parsing", 80, "", len(rawResp.Trajectory.Steps), rawResp.NumTotalSteps, 0)
		t2 := time.Now()
		prevQueuedCount := len(lastDetails.QueuedMessages)
		details := p.ParseTrajectoryDetailsCached(rawResp)
		if !details.IsScheduledTask && details.ParentConversation == "" {
			parentBranchID := ""
			if details.BranchOrigin != nil {
				parentBranchID = details.BranchOrigin.ParentCascadeID
			}
			if p.resolveCascadeScheduledTask(r.Context(), cascadeID, rawResp, parentBranchID, port, token) {
				applyScheduledTaskFlag(&details, true)
			}
		}
		if time.Since(t2) > 100*time.Millisecond {
			slog.Debug("stream perf: slow ParseTrajectoryDetails", "cascade_id", cascadeID, "took", time.Since(t2))
		}
		details.Subagents = p.enrichSubagents(details.Subagents)
		for _, sa := range details.Subagents {
			if sa.Status == subagentStatusRunning {
				details.Status = "CASCADE_RUN_STATUS_RUNNING"
				details.HasRunningSubagents = true
				break
			}
		}
		if !details.HasRunningSubagents && p.hasRunningSubagentDescendant(cascadeID) {
			details.Status = "CASCADE_RUN_STATUS_RUNNING"
			details.HasRunningSubagents = true
		}
		details.AllMessages = p.enrichSubagentMessages(details.AllMessages)
		registerTrajectorySubagentLinks(cascadeID, details.ParentConversation, details.Subagents, details.AllMessages)
		if details.BranchOrigin == nil {
			if forkOrigin := p.resolveForkOriginForCascade(cascadeID, port, token); forkOrigin != nil {
				details.BranchOrigin = forkOrigin
			}
		}
		if details.BranchOrigin != nil && details.BranchOrigin.ParentCascadeID != "" && details.BranchOrigin.ParentTitle == "" {
			originCopy := *details.BranchOrigin
			if pt := p.lookupCascadeTitle(originCopy.ParentCascadeID, port, token); pt != "" {
				originCopy.ParentTitle = pt
			}
			details.BranchOrigin = &originCopy
		}
		if details.BranchOrigin == nil || !details.BranchOrigin.IsSideQuestion {
			if firstPush {
				cards, _ := p.buildSideQuestionCardsForLangFast(cascadeID, details.AllMessages, streamUILang)
				details.SideQuestions = cards
				cid, pPort, pTok := cascadeID, port, token
				safeGo("stream.sideQuestions", func() {
					p.collectSideQuestionEntries(context.Background(), cid, pPort, pTok)
					p.notifyStreamTouch(cid)
				})
			} else {
				details.SideQuestions = p.buildSideQuestionCardsForLang(r.Context(), cascadeID, details.AllMessages, port, token, streamUILang)
			}
		}
		if details.Title != "" && !isUntitledPlaceholderTitle(details.Title) {
			cachedStreamTitle = details.Title
		} else if cachedStreamTitle != "" && !isUntitledPlaceholderTitle(cachedStreamTitle) {
			details.Title = cachedStreamTitle
		} else if firstPush || time.Since(lastTitleLookupTime) >= 2*time.Second {
			lastTitleLookupTime = time.Now()
			if t := p.lookupCascadeTitle(cascadeID, port, token); t != "" {
				details.Title = t
				cachedStreamTitle = t
			}
		}
		fetchedLivePending := false
		if firstPush && details.Status != "CASCADE_RUN_STATUS_RUNNING" && len(details.QueuedMessages) == 0 {
			if qm, ok := p.PeekCachedPendingMessages(cascadeID); ok {
				details.QueuedMessages = qm
				fetchedLivePending = true
			} else {
				cid, pPort, pTok := cascadeID, port, token
				safeGo("stream.pendingMessages", func() {
					if qm := p.GetCachedOrFetchPendingMessages(cid, pPort, pTok); len(qm) > 0 {
						p.notifyStreamTouch(cid)
					}
				})
			}
		} else if firstPush || details.Status == "CASCADE_RUN_STATUS_RUNNING" || len(details.QueuedMessages) > 0 || prevQueuedCount > 0 {
			if qm := p.GetCachedOrFetchPendingMessages(cascadeID, port, token); qm != nil {
				details.QueuedMessages = qm
				fetchedLivePending = true
			}
		}
		if details.QueuedMessages == nil {
			details.QueuedMessages = []QueuedMessageItem{}
		}
		details.QueuedMessages = p.MergeWithManagedQueuedMessages(cascadeID, details.QueuedMessages)
		if len(details.QueuedMessages) > 0 && (fetchedLivePending || len(details.AllMessages) > 0) {
			details.QueuedMessages = p.FilterQueuedMessagesAgainstTrajectory(cascadeID, details.QueuedMessages, rawResp.Trajectory.Steps, details.AllMessages)
		}
		p.TryDispatchManagedQueueAsync(cascadeID, &details)
		emitProgress("syncing_meta", 92, "", len(rawResp.Trajectory.Steps), rawResp.NumTotalSteps, 0)
		var baseMeta *ContextMeterItem
		if firstPush {
			if cachedMeta, ok := p.peekCachedUpstreamGeneratorMetadata(cascadeID); ok {
				baseMeta = cachedMeta
			} else {
				// Defer cold upstream generator metadata + subagent BFS so the first chat frame paints immediately.
				cid, pPort, pTok := cascadeID, port, token
				safeGo("stream.generatorMetadata", func() {
					if m := p.fetchUpstreamGeneratorMetadata(cid, pPort, pTok); m != nil {
						p.notifyStreamTouch(cid)
					}
				})
			}
		} else {
			baseMeta = p.fetchUpstreamGeneratorMetadata(cascadeID, port, token)
		}
		if baseMeta != nil || !firstPush {
			details.ContextMeter = applyTrajectoryContextEnrichmentForLang(
				withLastActivityAt(
					baseMeta,
					extractLastActivityAt(rawResp.Trajectory.Steps),
				),
				rawResp.Trajectory.Steps,
				details.AllMessages,
				streamUILang,
			)
		}
		if sink := p.NotificationSink(); sink != nil {
			// Deliver clean untranslated details so LiveActivityDispatcher translates per-device using each device's locale.
			sink.OnTrajectoryUpdate(&details)
		}
		liveTranslations := p.ApplyLiveTextTranslations(cascadeID, &details, streamLangHint, true)
		lastDetails = details
		totalMsgs := len(details.AllMessages)
		streamLimit := 15
		streamStart := totalMsgs - streamLimit
		if streamStart < 0 {
			streamStart = 0
		}
		slicedMessages := details.AllMessages[streamStart:totalMsgs]
		hasMore := streamStart > 0

		sugResponses, sugSource := p.ResolveOrScheduleNextPrompt(cascadeID, &details, rawResp, true)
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
			QueueMode:               p.GetQueueMode(cascadeID),
			ManagedQueueEnabled:     p.GetManagedQueueEnabled(),
			RunningTasks:            details.RunningTasks,
			Subagents:               details.Subagents,
			HasRunningSubagents:     details.HasRunningSubagents,
			ParentConversation:      details.ParentConversation,
			SubagentRole:            details.SubagentRole,
			SubagentModel:           resolveSubagentSessionModel(cascadeID, &details),
			BranchOrigin:            details.BranchOrigin,
			SideQuestions:           details.SideQuestions,
			IsFullSnapshot:          !hasMore,
			CascadeConfigRaw:        details.CascadeConfigRaw,
			CanProceed:              details.CanProceed,
			ProceedDismissed:        details.ProceedDismissed,
			ErrorDismissed:          details.ErrorDismissed,
			InteractionDismissed:    details.InteractionDismissed,
			AttentionDismissed:      details.AttentionDismissed,
			ProceedArtifactURI:      details.ProceedArtifactURI,
			PendingInteraction:      details.PendingInteraction,
			ActiveModel:             details.ActiveModel,
			ActiveModelName:         details.ActiveModelName,
			ModelDisplayName:        details.ModelDisplayName,
			DesktopActiveModel:      desktopModel,
			DesktopActiveModelName:  desktopModelName,
			StartedAt:               details.StartedAt,
			Swarm:                   p.ApplySwarmBriefTranslation(cascadeID, GetSwarmBrief(cascadeID), streamLangHint, true),
			ContextMeter:            sanitizeContextMeterForClient(details.ContextMeter),
			SuggestedResponses:      sugResponses,
			SuggestedResponseSource: sugSource,
			TaskProgress:            details.TaskProgress,
			ActiveFocus:             details.ActiveFocus,
			ActiveFocusStarted:      details.ActiveFocusStarted,
			ActivePlan:              details.ActivePlan,
			IsScheduledTask:         details.IsScheduledTask,
			IsCloud:                 p.IsCloudCascade(cascadeID),
		}

		stepsOffsetShifted := false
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
					// Trajectory reverted past the anchored window base: recalculate a fresh tail
					// window and emit a full init frame so the client never sees an empty slice.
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
			} else {
				stepsBaseOffset = 0
				stepsBaseOffsetSet = true
				payload.Steps = details.Steps
				payload.StepsOffset = 0
				payload.HasMoreSteps = false
			}
			if len(liveTranslations) > 0 {
				payload.LiveTextTranslations = liveTranslations
			}
		}
		if omitMessages {
			payload.Messages = nil
			payload.TurnOutline = nil
		}

		if (firstPush && !resumedFromRev) || stepsOffsetShifted {
			payload.Type = "init"
		}

		fp := payload.Fingerprint()
		if firstPush && resumedFromRev && fp == lastFingerprint {
			firstPush = false
			resumedFromRev = false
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
				deltaState.apply(&payload)
				connStreamRev = p.streamResume.save(connStreamRev, cascadeID, isMessagesOnly, omitMessages, fp, &deltaState)
				p.streamResume.setStepsOffset(connStreamRev, stepsBaseOffset)
				payload.Rev = connStreamRev
			}
			firstPush = false
			resumedFromRev = false
			t3 := time.Now()
			errWrite := emitJSON(payload)
			if time.Since(t3) > 100*time.Millisecond {
				slog.Debug("stream perf: slow writeJSON", "cascade_id", cascadeID, "took", time.Since(t3))
			}
			if errWrite != nil {
				return false
			}
		}

		// Adjust poll interval dynamically: reactive Connect stream wakes touchCh in <2ms, so relax fallback ticker when live.
		if details.Status == "CASCADE_RUN_STATUS_RUNNING" || len(details.QueuedMessages) > 0 {
			if p.agentStateHub.IsLive(cascadeID) {
				ticker.Reset(900 * time.Millisecond)
			} else {
				ticker.Reset(350 * time.Millisecond)
			}
		} else if recentlyMutated {
			ticker.Reset(300 * time.Millisecond)
		} else {
			ticker.Reset(2000 * time.Millisecond)
		}
		return true
	}

	// Immediate first push — no ticker wait needed.
	if !fetchAndSend() {
		return
	}

	for {
		select {
		case <-closeCh:
			return
		case <-touchCh:
			// Force the woken fetch to bypass idle maxAge so touch notifications never read stale cache.
			forceFreshNext = true
			// Coalesce bursty reactive delta wakeups within a 65ms window while preserving lastRawSig
			// so unchanged frames hit the fast-path short-circuit cleanly.
			wait := streamTouchCoalesceWindow - time.Since(lastFetchAt)
			if wait < 10*time.Millisecond {
				wait = 10 * time.Millisecond
			}
			ticker.Reset(wait)
		case <-pingTicker.C:
			writeMu.Lock()
			clientConn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			_ = clientConn.WriteMessage(websocket.PingMessage, []byte{})
			writeMu.Unlock()
		case <-ticker.C:
			if !fetchAndSend() {
				return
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
		errBytes, _ := json.Marshal(map[string]string{"error": err.Error()})
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		annotateUpstreamErrorHeader(w.Header(), http.StatusBadGateway, errBytes)
		w.Header().Set("Content-Length", strconv.Itoa(len(errBytes)))
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write(errBytes)
		return
	}

	details := p.ParseTrajectoryDetailsCached(rawResp)
	allSteps := details.Steps
	total := len(allSteps)

	var start, end int
	if !hasOffset {
		start = total - limit
		if start < 0 {
			start = 0
		}
		end = total
	} else {
		start = reqOffset
		if start > total {
			start = total
		}
		end = start + limit
		if end > total {
			end = total
		}
	}

	sliced := allSteps[start:end]
	if sliced == nil {
		sliced = []TrajectoryStep{}
	}
	respBytes, err := json.Marshal(CascadeStepsResponse{
		Steps:      sliced,
		TotalSteps: total,
		Offset:     start,
		HasMore:    start > 0,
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
