package proxy

import (
	"encoding/json"
	"strings"
)

// ArtifactItem represents a Markdown document or previewable artifact generated in a turn.
type ArtifactItem struct {
	URI             string `json:"uri"`
	Title           string `json:"title"`
	Summary         string `json:"summary,omitempty"`
	RequestFeedback bool   `json:"requestFeedback,omitempty"`
	UserFacing      bool   `json:"userFacing,omitempty"`
}

// SlashCommandMention represents a slash command or skill invoked in a USER_INPUT step.
type SlashCommandMention struct {
	Name           string `json:"name"`
	Icon           string `json:"icon,omitempty"`
	Kind           string `json:"kind,omitempty"` // "system" | "skill"
	DefinitionPath string `json:"definitionPath,omitempty"`
}

// QuotedTextItem represents a native Antigravity Desktop ContextScopeItem.textBlock quote
// attached to a USER_INPUT step (either from Desktop Quote / Side Question or mobile Quote).
type QuotedTextItem struct {
	Content      string `json:"content"`
	Label        string `json:"label,omitempty"`
	DisplayLabel string `json:"displayLabel,omitempty"`
}

// ThinkingBlockItem represents one chronological thinking step inside a tools/thinking timeline.
type ThinkingBlockItem struct {
	StepIndex int    `json:"stepIndex"`
	Text      string `json:"text"`
	Duration  string `json:"duration,omitempty"`
	Status    string `json:"status,omitempty"` // "running", "done"
}

// ToolDetailItem describes a single tool call or step inside a folded tools/thinking section.
type ToolDetailItem struct {
	Name          string `json:"name"`
	Summary       string `json:"summary,omitempty"`
	Status        string `json:"status,omitempty"` // "running", "done", "error", "canceled", "rejected", "waiting"
	Duration      string `json:"duration,omitempty"`
	StepIndex     int    `json:"stepIndex,omitempty"`
	Kind          string `json:"kind,omitempty"`          // "read" | "edit" | "terminal" | "search" | "list" | "mcp" | "other"
	Prefix        string `json:"prefix,omitempty"`        // Desktop verb prefix ("Analyzed", "Edited", "Ran", ...)
	Title         string `json:"title,omitempty"`         // Clean human-readable target text (never raw JSON)
	FileURI       string `json:"fileUri,omitempty"`       // file://... or abs path
	FileName      string `json:"fileName,omitempty"`      // basename for display
	StartLine     int    `json:"startLine,omitempty"`     // 1-based start line
	EndLine       int    `json:"endLine,omitempty"`       // 1-based end line
	Additions     int    `json:"additions,omitempty"`     // diff additions (+N)
	Deletions     int    `json:"deletions,omitempty"`     // diff deletions (-M)
	HasDiffStats  bool   `json:"hasDiffStats,omitempty"`  // true when diffStats present
	NumResults    int    `json:"numResults,omitempty"`    // search/list result count
	Command       string `json:"command,omitempty"`       // terminal command line
	Cwd           string `json:"cwd,omitempty"`           // short working dir
	Output        string `json:"output,omitempty"`        // bounded terminal output tail
	NumLinesAbove int    `json:"numLinesAbove,omitempty"` // omitted lines above Output
	ExitCode      *int   `json:"exitCode,omitempty"`      // exit code when known
	Markdown      string `json:"markdown,omitempty"`      // bounded supplementary markdown
	ErrorText     string `json:"errorText,omitempty"`     // concise error message
	IsArtifact    bool   `json:"isArtifact,omitempty"`    // target file is in brain/artifacts dir
}

// TaskProgressItem represents the latest CORTEX_STEP_TYPE_TASK_BOUNDARY task state.
type TaskProgressItem struct {
	TaskName    string `json:"taskName,omitempty"`
	TaskStatus  string `json:"taskStatus,omitempty"`
	TaskSummary string `json:"taskSummary,omitempty"`
	Mode        string `json:"mode,omitempty"`
}

// StepPlanItemEntry represents one checklist step emitted by update_steps.
type StepPlanItemEntry struct {
	Key    string `json:"key"`
	Title  string `json:"title"`
	Status string `json:"status"` // "pending" | "in_progress" | "done" | "skipped" | "failed"
}

// StepPlanItem represents the live checklist of steps for a turn (update_steps).
type StepPlanItem struct {
	AnchorStepIndex int                 `json:"anchorStepIndex"`
	Items           []StepPlanItemEntry `json:"items"`
	DoneCount       int                 `json:"doneCount"`
	TotalCount      int                 `json:"totalCount"` // excludes skipped, matching desktop
	SkippedCount    int                 `json:"skippedCount,omitempty"`
	FailedCount     int                 `json:"failedCount,omitempty"`
}

// AnsweredQuestionEntry represents one answered question inside a completed ask_question step.
type AnsweredQuestionEntry struct {
	Question string   `json:"question"`
	Answers  []string `json:"answers,omitempty"`
	WriteIn  string   `json:"writeIn,omitempty"`
}

// AnsweredQuestionItem represents a completed CORTEX_STEP_TYPE_ASK_QUESTION Q&A summary card.
type AnsweredQuestionItem struct {
	StepIndex int                     `json:"stepIndex"`
	Items     []AnsweredQuestionEntry `json:"items"`
}

// VoiceChatLineItem represents one utterance or work-duration milestone in a real-time voice call
// (aligned with Antigravity 2.38+ exa.jetski_cortex_pb.VoiceChatLine).
type VoiceChatLineItem struct {
	Role        string `json:"role"` // "user" | "ai" | "work" | "handoff"
	Text        string `json:"text"`
	Time        string `json:"time,omitempty"`
	SpokenChars int    `json:"spokenChars,omitempty"`
}

// VoiceChatItem represents a real-time voice call transcript and AI summary loaded from /voice/chats.
type VoiceChatItem struct {
	StartedAt      string              `json:"startedAt,omitempty"`
	StoppedAt      string              `json:"stoppedAt,omitempty"`
	DurationSec    int                 `json:"durationSec,omitempty"`
	Summary        string              `json:"summary,omitempty"`
	SummaryPoints  []string            `json:"summaryPoints,omitempty"`
	SummaryPending bool                `json:"summaryPending,omitempty"`
	Lines          []VoiceChatLineItem `json:"lines,omitempty"`
}

type CascadeMessageItem struct {
	ID               string                `json:"id"`
	Type             string                `json:"type"` // "user", "agent", "tools", "error", "subagent", "workflow", "step_plan", "ask_question"
	Role             string                `json:"role"`
	Text             string                `json:"text"`
	Content          string                `json:"content"`
	StepIndex        *int                  `json:"stepIndex,omitempty"`
	ToolCount        int                   `json:"toolCount,omitempty"`
	ToolNames        []string              `json:"toolNames,omitempty"`
	ToolDetails      []ToolDetailItem      `json:"toolDetails,omitempty"`
	Thinking         string                `json:"thinking,omitempty"`
	ThinkingDuration string                `json:"thinkingDuration,omitempty"`
	ThinkingBlocks   []ThinkingBlockItem   `json:"thinkingBlocks,omitempty"`
	// FocusText is the latest live status summary from update_focus for a tools batch.
	FocusText string `json:"focusText,omitempty"`
	// StartedAt is the RFC3339 timestamp when a tools batch started (drives live elapsed timer).
	StartedAt     string                `json:"startedAt,omitempty"`
	Media         []string              `json:"media,omitempty"`         // Base64 thumbnails
	ImageURLs     []string              `json:"imageUrls,omitempty"`     // Markdown image URLs
	Artifacts     []ArtifactItem        `json:"artifacts,omitempty"`     // Linked/generated artifact cards
	SlashCommands []SlashCommandMention `json:"slashCommands,omitempty"` // Slash commands / skills invoked in this user message
	Quotes        []QuotedTextItem      `json:"quotes,omitempty"`        // Native Desktop/mobile textBlock quotes attached to this user message
	AttemptCount  int                   `json:"attemptCount,omitempty"`
	MaxAttempts   int                   `json:"maxAttempts,omitempty"`
	// Model / ModelName identify the model that actually generated an agent reply (from the step's
	// generatorModel): Model is the model id, ModelName its display name. Empty when unknown.
	Model     string `json:"model,omitempty"`
	ModelName string `json:"modelName,omitempty"`
	// Subagent is set for Type "subagent": one card per subagent a invoke_subagent step dispatched,
	// shown inline at that step's position (like the desktop client). Status is filled live before sending.
	Subagent *SubagentItem `json:"subagent,omitempty"`
	// Workflow is set for Type "workflow": represents dynamic multi-agent workflows (run_workflow) in Antigravity 2.26+.
	Workflow *WorkflowItem `json:"workflow,omitempty"`
	// StepPlan is set for Type "step_plan": live checklist card emitted by update_steps.
	StepPlan *StepPlanItem `json:"stepPlan,omitempty"`
	// AnsweredQuestion is set for Type "ask_question": completed Q&A card matching Desktop Antigravity.
	AnsweredQuestion *AnsweredQuestionItem `json:"answeredQuestion,omitempty"`
	// VoiceChat is set on synthesized /voice/chats user bubbles (Antigravity 2.38+ voice transcript + summary).
	VoiceChat *VoiceChatItem `json:"voiceChat,omitempty"`
	// isVoiceTurn marks USER_INPUT steps tagged "voice_turn" internally (not serialized on the wire).
	isVoiceTurn bool
	// Timestamp is the RFC3339 timestamp when this message was sent (user) or completed/created (agent).
	Timestamp string `json:"timestamp,omitempty"`
	// CompletedAt is the RFC3339 timestamp when an agent response step completed (if available).
	CompletedAt string `json:"completedAt,omitempty"`
	// DurationMs is the elapsed response duration in milliseconds for an agent reply (turn start / prior reply -> completion).
	DurationMs int64 `json:"durationMs,omitempty"`
	// ClientMessageID is the client-supplied UUID (Antigravity 2.30+ native field or mgy-client tag) for user messages.
	ClientMessageID string `json:"clientMessageId,omitempty"`
	// ErrorKind indicates structured error type: "context_overflow", "rate_limited", etc.
	ErrorKind string `json:"errorKind,omitempty"`
	// IsOverflow is true when the message indicates context length overflow
	IsOverflow bool `json:"isOverflow,omitempty"`
	// IsScheduledTask is true for the initial automated prompt bubble of a scheduled-task conversation.
	IsScheduledTask bool `json:"isScheduledTask,omitempty"`
	// Phase 2 (?delta=2): incremental UTF-16 append deltas (never set for delta=1 or non-delta clients).
	TextAppend      string `json:"textAppend,omitempty"`
	TextBaseLen     *int   `json:"textBaseLen,omitempty"`
	ThinkingAppend  string `json:"thinkingAppend,omitempty"`
	ThinkingBaseLen *int   `json:"thinkingBaseLen,omitempty"`
}

// MarshalJSON keeps delta=1 and non-delta output 100% byte-identical (preserving "text":""
// for older Swift/Kotlin clients) while omitting full "text"/"content" when delta=2 sends
// an incremental textAppend + textBaseLen frame.
func (m CascadeMessageItem) MarshalJSON() ([]byte, error) {
	if m.TextAppend == "" {
		type plain CascadeMessageItem
		return json.Marshal(plain(m))
	}
	type delta2Message struct {
		ID               string                `json:"id"`
		Type             string                `json:"type"`
		Role             string                `json:"role"`
		Text             string                `json:"text,omitempty"`
		Content          string                `json:"content,omitempty"`
		StepIndex        *int                  `json:"stepIndex,omitempty"`
		ToolCount        int                   `json:"toolCount,omitempty"`
		ToolNames        []string              `json:"toolNames,omitempty"`
		ToolDetails      []ToolDetailItem      `json:"toolDetails,omitempty"`
		Thinking         string                `json:"thinking,omitempty"`
		ThinkingDuration string                `json:"thinkingDuration,omitempty"`
		ThinkingBlocks   []ThinkingBlockItem   `json:"thinkingBlocks,omitempty"`
		FocusText        string                `json:"focusText,omitempty"`
		StartedAt        string                `json:"startedAt,omitempty"`
		Media            []string              `json:"media,omitempty"`
		ImageURLs        []string              `json:"imageUrls,omitempty"`
		Artifacts        []ArtifactItem        `json:"artifacts,omitempty"`
		SlashCommands    []SlashCommandMention `json:"slashCommands,omitempty"`
		Quotes           []QuotedTextItem      `json:"quotes,omitempty"`
		AttemptCount     int                   `json:"attemptCount,omitempty"`
		MaxAttempts      int                   `json:"maxAttempts,omitempty"`
		Model            string                `json:"model,omitempty"`
		ModelName        string                `json:"modelName,omitempty"`
		Subagent         *SubagentItem         `json:"subagent,omitempty"`
		Workflow         *WorkflowItem         `json:"workflow,omitempty"`
		StepPlan         *StepPlanItem         `json:"stepPlan,omitempty"`
		AnsweredQuestion *AnsweredQuestionItem `json:"answeredQuestion,omitempty"`
		VoiceChat        *VoiceChatItem        `json:"voiceChat,omitempty"`
		isVoiceTurn      bool
		Timestamp        string                `json:"timestamp,omitempty"`
		CompletedAt      string                `json:"completedAt,omitempty"`
		DurationMs       int64                 `json:"durationMs,omitempty"`
		ClientMessageID  string                `json:"clientMessageId,omitempty"`
		ErrorKind        string                `json:"errorKind,omitempty"`
		IsOverflow       bool                  `json:"isOverflow,omitempty"`
		IsScheduledTask  bool                  `json:"isScheduledTask,omitempty"`
		TextAppend       string                `json:"textAppend,omitempty"`
		TextBaseLen      *int                  `json:"textBaseLen,omitempty"`
		ThinkingAppend   string                `json:"thinkingAppend,omitempty"`
		ThinkingBaseLen  *int                  `json:"thinkingBaseLen,omitempty"`
	}
	return json.Marshal(delta2Message(m))
}

// QueuedMessageItem represents a pending follow-up user message queued for execution.
type QueuedMessageItem struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	// ClientMessageID is the X-Client-Message-Id the sender used, recovered from the message's tags.
	// Empty for messages not sent through the gateway. Lets clients match their own optimistic item
	// to the server id exactly instead of comparing text.
	ClientMessageID string   `json:"clientMessageId,omitempty"`
	CreatedAt       string   `json:"createdAt,omitempty"`
	Media           []string `json:"media,omitempty"`     // Base64 thumbnails or image data
	ImageURLs       []string `json:"imageUrls,omitempty"` // Image URLs
}

// RunningTaskItem represents an asynchronous background task currently running in Antigravity.
type RunningTaskItem struct {
	ID          string `json:"id"`
	StepIndex   int    `json:"stepIndex"`
	ToolName    string `json:"toolName,omitempty"`
	CommandLine string `json:"commandLine"`
	ToolSummary string `json:"toolSummary,omitempty"`
	ToolAction  string `json:"toolAction,omitempty"`
	LogURI      string `json:"logUri,omitempty"`
	StartedAt   string `json:"startedAt,omitempty"`
	IsDaemon    bool   `json:"isDaemon,omitempty"`
}

// HasActiveNonDaemonTasks reports whether tasks contains at least one running task that is NOT
// a standing daemon (IsDaemon=true). Daemon tasks stay RUNNING indefinitely across turns even
// when the cascade itself is IDLE, so they must not force the session into an active turn state.
func HasActiveNonDaemonTasks(tasks []RunningTaskItem) bool {
	for _, t := range tasks {
		if !t.IsDaemon {
			return true
		}
	}
	return false
}

// SubagentItem is one subagent a conversation dispatched through invoke_subagent.
// Static fields come from the INVOKE_SUBAGENT step; Status / StepCount / Title are filled from the live list snapshot.
type SubagentItem struct {
	ConversationID string `json:"conversationId"`
	TypeName       string `json:"typeName,omitempty"`
	Role           string `json:"role,omitempty"`
	Prompt         string `json:"prompt,omitempty"`
	ModelTier      string `json:"modelTier,omitempty"`
	// RuntimeModel is the actual model observed in the child conversation's gen_metadata (e.g.
	// "Gemini 4 Hydrogen (Orchestrator)"), revealing silent downgrades when ModelTier is "inherit".
	RuntimeModel string `json:"runtimeModel,omitempty"`
	StepIndex    int    `json:"stepIndex"`
	// Status: "running" | "done" | "gone" (no longer known to the language_server). "" when not yet resolved.
	Status    string `json:"status,omitempty"`
	// Waiting is true when the subagent has pending user-interaction steps (approval / ask_question).
	// Kept separate from Status ("running") so existing Web/iOS/Android clients never misrender waiting subagents as done.
	Waiting   bool   `json:"waiting,omitempty"`
	StepCount int    `json:"stepCount,omitempty"`
	Title     string `json:"title,omitempty"`
}

type InteractionOption struct {
	ID     string `json:"id"`
	Text   string `json:"text"`
	Scope  int    `json:"scope,omitempty"`
	IsDeny bool   `json:"isDeny,omitempty"`
}

type InteractionQuestion struct {
	Question           string              `json:"question"`
	IsMultiSelect      bool                `json:"isMultiSelect,omitempty"`
	Options            []InteractionOption `json:"options"`
	DefaultOptionID    string              `json:"defaultOptionId,omitempty"`
	HasWriteIn         bool                `json:"hasWriteIn"`
	WriteInLabel       string              `json:"writeInLabel,omitempty"`
	WriteInPlaceholder string              `json:"writeInPlaceholder,omitempty"`
}

// WorkflowPhaseItem represents a staged execution phase within a dynamic workflow.
type WorkflowPhaseItem struct {
	Name      string         `json:"name"`
	Logs      []string       `json:"logs,omitempty"`
	Subagents []SubagentItem `json:"subagents,omitempty"`
	Status    string         `json:"status,omitempty"` // "pending", "running", "done", "failed"
	Duration  string         `json:"duration,omitempty"`
}

// WorkflowApprovalDetails represents safety check details when run_workflow needs user confirmation.
type WorkflowApprovalDetails struct {
	Description     string   `json:"description,omitempty"`
	Script          string   `json:"script,omitempty"`
	ScriptPath      string   `json:"scriptPath,omitempty"`
	EstimatedPhases []string `json:"estimatedPhases,omitempty"`
	MaxConcurrency  int      `json:"maxConcurrency,omitempty"`
}

// WorkflowItem represents dynamic multi-agent workflow orchestration via run_workflow in Antigravity 2.26+.
type WorkflowItem struct {
	Description string              `json:"description,omitempty"`
	ScriptPath  string              `json:"scriptPath,omitempty"`
	Script      string              `json:"script,omitempty"`
	Phases      []WorkflowPhaseItem `json:"phases,omitempty"`
	Logs        []string            `json:"logs,omitempty"`
	Output      string              `json:"output,omitempty"`
	ResultJSON  string              `json:"resultJson,omitempty"` // finish(schema) structured return
	Status      string              `json:"status"`               // "running", "done", "error", "cancelled"
	Duration    string              `json:"duration,omitempty"`
	Error       string              `json:"error,omitempty"`
}

// PermissionGrantDetails represents structured permission declarations under PERMISSION_GRANTS_V2 (Antigravity 2.26+).
type PermissionGrantDetails struct {
	Protocol string `json:"protocol,omitempty"` // "PERMISSION_GRANTS_V2"
	Binary   string `json:"binary,omitempty"`   // "git", "gh", etc.
	Action   string `json:"action,omitempty"`   // "create", "update", "push", "merge", "dispatch", etc.
	Org      string `json:"org,omitempty"`
	Repo     string `json:"repo,omitempty"`
	Branch   string `json:"branch,omitempty"`
	PR       string `json:"pr,omitempty"`
	Path     string `json:"path,omitempty"`
	Ref      string `json:"ref,omitempty"`
	RawScope string `json:"rawScope,omitempty"`
}

// ApprovalPreviewDetails provides structured risk classification and a bounded compact diff
// so mobile users can verify destructive commands, sensitive paths, and file edits within seconds.
type ApprovalPreviewDetails struct {
	RiskLevel     string   `json:"riskLevel"` // "high", "medium", "low"
	RiskReasons   []string `json:"riskReasons,omitempty"`
	DisplayPath   string   `json:"displayPath,omitempty"`
	Cwd           string   `json:"cwd,omitempty"`
	AddedLines    int      `json:"addedLines,omitempty"`
	RemovedLines  int      `json:"removedLines,omitempty"`
	IsNewFile     bool     `json:"isNewFile,omitempty"`
	DiffPreview   string   `json:"diffPreview,omitempty"`
	DiffTruncated bool     `json:"diffTruncated,omitempty"`
}

type PendingInteraction struct {
	Type                    string                   `json:"type"` // "permission", "ask_question", "file_permission", "run_command", etc.
	TrajectoryID            string                   `json:"trajectoryId"`
	SourceCascadeID         string                   `json:"sourceCascadeId,omitempty"`
	SourceRole              string                   `json:"sourceRole,omitempty"`
	StepIndex               int                      `json:"stepIndex"`
	Title                   string                   `json:"title"`
	Target                  string                   `json:"target,omitempty"`
	ToolArguments           string                   `json:"toolArguments,omitempty"`
	SuggestedDirectoryScope string                   `json:"suggestedDirectoryScope,omitempty"`
	Action                  string                   `json:"action,omitempty"`
	Description        string                   `json:"description,omitempty"`
	PermissionGrant    *PermissionGrantDetails  `json:"permissionGrant,omitempty"`
	WorkflowApproval   *WorkflowApprovalDetails `json:"workflowApproval,omitempty"`
	ApprovalPreview    *ApprovalPreviewDetails  `json:"approvalPreview,omitempty"`
	Options            []InteractionOption      `json:"options"`
	IsMultiSelect      bool                    `json:"isMultiSelect,omitempty"`
	DefaultOptionID    string                  `json:"defaultOptionId,omitempty"`
	HasWriteIn         bool                    `json:"hasWriteIn"`
	WriteInLabel       string                  `json:"writeInLabel,omitempty"`
	WriteInPlaceholder string                  `json:"writeInPlaceholder,omitempty"`
	Questions          []InteractionQuestion   `json:"questions,omitempty"`
}

// ContextBreakdownCategory is one slice of the 4-way active context distribution.
type ContextBreakdownCategory struct {
	Key     string  `json:"key"` // "tools" | "conversation" | "thinking" | "system_attachments"
	Tokens  int64   `json:"tokens"`
	Percent float64 `json:"percent"`
}

// ContextTopConsumer identifies one token-heavy step inside the active context window.
type ContextTopConsumer struct {
	StepIndex int    `json:"stepIndex"`
	MessageID string `json:"messageId,omitempty"`
	Kind      string `json:"kind"` // "tool" | "user" | "agent" | "thinking" | "attachment"
	Label     string `json:"label"`
	Tokens    int64  `json:"tokens"`
}

// ContextBreakdownSummary holds compact context composition + Top-3 heavy steps for mobile drilldown.
type ContextBreakdownSummary struct {
	Categories   []ContextBreakdownCategory `json:"categories,omitempty"`
	TopConsumers []ContextTopConsumer       `json:"topConsumers,omitempty"`
}

// ContextMeterItem represents the real-time context window usage and generation speed for the session.
type ContextMeterItem struct {
	UsedTokens             int64                    `json:"usedTokens"`
	MaxTokens              int64                    `json:"maxTokens"`
	Percentage             float64                  `json:"percentage"`
	InputTokens            int64                    `json:"inputTokens"`
	OutputTokens           int64                    `json:"outputTokens"`
	CacheReadTokens        int64                    `json:"cacheReadTokens"`
	ThinkingTokens         int64                    `json:"thinkingTokens"`
	TimeToFirstToken       float64                  `json:"timeToFirstTokenSec,omitempty"`
	StreamingDuration      float64                  `json:"streamingDurationSec,omitempty"`
	TokensPerSecond        float64                  `json:"tokensPerSecond,omitempty"`
	IsOverflow             bool                     `json:"isOverflow"`
	ErrorKind              string                   `json:"errorKind,omitempty"`
	CacheHitRate           *float64                 `json:"cacheHitRate,omitempty"`
	CacheMissStreak        int                      `json:"cacheMissStreak,omitempty"`
	CacheMissTokens        int64                    `json:"cacheMissTokens,omitempty"`
	CacheStatus            string                   `json:"cacheStatus,omitempty"`
	ModelName              string                   `json:"modelName,omitempty"`
	RequestedModel         string                   `json:"requestedModel,omitempty"`
	ResponseModel          string                   `json:"responseModel,omitempty"`
	LastActivityAt         string                   `json:"lastActivityAt,omitempty"`
	LastModelCallAt        string                   `json:"lastModelCallAt,omitempty"`
	SessionSteps               int                      `json:"sessionSteps,omitempty"`
	SessionInputTokens         int64                    `json:"sessionInputTokens,omitempty"`
	SessionOutputTokens        int64                    `json:"sessionOutputTokens,omitempty"`
	SessionCacheReadTokens     int64                    `json:"sessionCacheReadTokens,omitempty"`
	SessionThinkingTokens      int64                    `json:"sessionThinkingTokens,omitempty"`
	SessionTotalTokens         int64                    `json:"sessionTotalTokens,omitempty"`
	SessionCacheHitRate        *float64                 `json:"sessionCacheHitRate,omitempty"`
	SessionCostUSD             float64                  `json:"sessionCostUsd,omitempty"`
	MainSessionSteps           int                      `json:"mainSessionSteps,omitempty"`
	MainSessionInputTokens     int64                    `json:"mainSessionInputTokens,omitempty"`
	MainSessionOutputTokens    int64                    `json:"mainSessionOutputTokens,omitempty"`
	MainSessionCacheReadTokens int64                    `json:"mainSessionCacheReadTokens,omitempty"`
	MainSessionThinkingTokens  int64                    `json:"mainSessionThinkingTokens,omitempty"`
	MainSessionTotalTokens     int64                    `json:"mainSessionTotalTokens,omitempty"`
	MainSessionCostUSD         float64                  `json:"mainSessionCostUsd,omitempty"`
	SubagentCount              int                      `json:"subagentCount,omitempty"`
	SubagentSteps              int                      `json:"subagentSteps,omitempty"`
	SubagentInputTokens        int64                    `json:"subagentInputTokens,omitempty"`
	SubagentOutputTokens       int64                    `json:"subagentOutputTokens,omitempty"`
	SubagentCacheReadTokens    int64                    `json:"subagentCacheReadTokens,omitempty"`
	SubagentThinkingTokens     int64                    `json:"subagentThinkingTokens,omitempty"`
	SubagentTotalTokens        int64                    `json:"subagentTotalTokens,omitempty"`
	SubagentCostUSD            float64                  `json:"subagentCostUsd,omitempty"`
	Compacted              bool                     `json:"compacted,omitempty"`
	CheckpointCount        int                      `json:"checkpointCount,omitempty"`
	LastCheckpointStep     *int                     `json:"lastCheckpointStep,omitempty"`
	Breakdown              *ContextBreakdownSummary `json:"breakdown,omitempty"`
}

// TurnOutlineItem is a lightweight, full-session index entry for a single conversation turn.
// It carries no message bodies, thinking traces, or base64 media so clients can render the complete
// 1..N outline and true turn counts without eagerly downloading full message history on session open.
type TurnOutlineItem struct {
	TurnIndex      int            `json:"turnIndex"`
	FirstMessageID string         `json:"firstMessageId"`
	MessageOffset  int            `json:"messageOffset"`
	MessageCount   int            `json:"messageCount"`
	StartStepIndex *int           `json:"startStepIndex,omitempty"`
	EndStepIndex   *int           `json:"endStepIndex,omitempty"`
	PromptSummary  string         `json:"promptSummary"`
	TotalTools     int            `json:"totalTools,omitempty"`
	Artifacts      []ArtifactItem `json:"artifacts,omitempty"`
	HasError       bool           `json:"hasError,omitempty"`
	ModelName      string         `json:"modelName,omitempty"`
	Timestamp       string `json:"timestamp,omitempty"`
	IsVoiceTurn     bool   `json:"isVoiceTurn,omitempty"`
	IsScheduledTask bool   `json:"isScheduledTask,omitempty"`
}

// MessageTimestampMeta is a slim per-message timestamp record carried in fields=meta responses
// so Desktop Web can render smart time dividers and hover timestamps without downloading full bodies.
type MessageTimestampMeta struct {
	StepIndex  int    `json:"stepIndex"`
	Role       string `json:"role"` // "user" | "assistant"
	Timestamp  string `json:"timestamp,omitempty"`
	DurationMs int64  `json:"durationMs,omitempty"`
}

type TrajectoryParentReference struct {
	TrajectoryID   string `json:"trajectoryId,omitempty"`
	TrajectoryType string `json:"trajectoryType,omitempty"`
	StepIndex      int    `json:"stepIndex"`
	StepType       string `json:"stepType,omitempty"`
	ReferenceType  string `json:"referenceType,omitempty"`
	ConversationID string `json:"conversationId,omitempty"`
}

// SideQuestionOrigin identifies the parent conversation and fork step when viewing a /btw side question
// or a forked conversation branch, allowing clients to collapse shared prefix history cleanly.
type SideQuestionOrigin struct {
	ParentCascadeID string `json:"parentCascadeId"`
	ParentTitle     string `json:"parentTitle,omitempty"`
	ForkStepIndex   int    `json:"forkStepIndex"`
	ForkTurnNumber  int    `json:"forkTurnNumber,omitempty"`
	IsSideQuestion  bool   `json:"isSideQuestion"`
}

// SideQuestionCardItem represents an inline /btw side-question branch anchored to a parent message.
type SideQuestionCardItem struct {
	CascadeID       string `json:"cascadeId"`
	ParentCascadeID string `json:"parentCascadeId,omitempty"`
	Title           string `json:"title,omitempty"`
	Question        string `json:"question,omitempty"`
	AnswerPreview   string `json:"answerPreview,omitempty"`
	Status          string `json:"status,omitempty"` // "running", "done", "error"
	ForkStepIndex   int    `json:"forkStepIndex"`
	AnchorMessageID string `json:"anchorMessageId,omitempty"`
	TurnCount       int    `json:"turnCount,omitempty"`
	CreatedAt       string `json:"createdAt,omitempty"`
}

type CascadeMessagesResponse struct {
	CascadeID          string                 `json:"cascadeId"`
	Title              string                 `json:"title,omitempty"`
	Status             string                 `json:"status"`
	HasError           bool                   `json:"hasError"`
	ErrorMessage       string                 `json:"errorMessage,omitempty"`
	Duration           string                 `json:"duration"`
	TotalSteps         int                    `json:"totalSteps"`
	TotalTools         int                    `json:"totalTools"`
	TotalMessages      int                    `json:"totalMessages"`
	HasMore            bool                   `json:"hasMore"`
	NextOffset         int                    `json:"nextOffset"`
	HistoryEpoch       string                 `json:"historyEpoch,omitempty"`
	Incremental        bool                   `json:"incremental,omitempty"`
	DeltaFromOffset    int                    `json:"deltaFromOffset,omitempty"`
	Truncated          bool                   `json:"truncated,omitempty"`
	Messages           []CascadeMessageItem   `json:"messages"`
	TurnOutline        []TurnOutlineItem      `json:"turnOutline,omitempty"`
	QueuedMessages      []QueuedMessageItem    `json:"queuedMessages"`
	ScheduledMessages   []ScheduledPromptItem  `json:"scheduledMessages,omitempty"`
	QueueMode           string                 `json:"queueMode,omitempty"`
	ManagedQueueEnabled bool                   `json:"managedQueueEnabled"`
	DeliveryStrategy    string                 `json:"deliveryStrategy,omitempty"`
	RunningTasks       []RunningTaskItem      `json:"runningTasks,omitempty"`
	Subagents          []SubagentItem         `json:"subagents,omitempty"`
	HasRunningSubagents bool                  `json:"hasRunningSubagents,omitempty"`
	ParentConversation string                 `json:"parentConversationId,omitempty"`
	SubagentRole       string                 `json:"subagentRole,omitempty"`
	SubagentModel      string                 `json:"subagentModel,omitempty"`
	BranchOrigin       *SideQuestionOrigin    `json:"branchOrigin,omitempty"`
	SideQuestions      []SideQuestionCardItem `json:"sideQuestions,omitempty"`
	ActiveModel            string             `json:"activeModel,omitempty"`
	ActiveModelName        string             `json:"activeModelName,omitempty"` // full display name, e.g. "Gemini 3.8 Flash (High)"
	ModelDisplayName       string             `json:"modelDisplayName,omitempty"`
	DesktopActiveModel     string             `json:"desktopActiveModel,omitempty"`
	DesktopActiveModelName string             `json:"desktopActiveModelName,omitempty"`
	StartedAt          string                 `json:"startedAt,omitempty"` // when the conversation started (first step)
	CascadeConfig      json.RawMessage        `json:"cascadeConfig,omitempty"`
	CascadeConfigRaw   string                 `json:"cascadeConfigRaw,omitempty"`
	CanProceed           bool                `json:"canProceed"`
	ProceedDismissed     bool                `json:"proceedDismissed,omitempty"`
	ErrorDismissed       bool                `json:"errorDismissed,omitempty"`
	InteractionDismissed bool                `json:"interactionDismissed,omitempty"`
	AttentionDismissed   bool                `json:"attentionDismissed,omitempty"`
	AttentionRev         int64               `json:"attentionRev,omitempty"`
	ProceedArtifactURI   string              `json:"proceedArtifactUri,omitempty"`
	PendingInteraction *PendingInteraction    `json:"pendingInteraction,omitempty"`
	Swarm              *SwarmBrief            `json:"swarm,omitempty"`
	ContextMeter            *ContextMeterItem `json:"contextMeter,omitempty"`
	SuggestedResponses      []string          `json:"suggestedResponses,omitempty"`
	SuggestedResponseSource string            `json:"suggestedResponseSource,omitempty"`
	TaskProgress            *TaskProgressItem `json:"taskProgress,omitempty"`
	ActiveFocus          string                 `json:"activeFocus,omitempty"`
	ActiveFocusStarted   string                 `json:"activeFocusStartedAt,omitempty"`
	ActivePlan           *StepPlanItem          `json:"activePlan,omitempty"`
	LiveTextTranslations map[string]string      `json:"liveTextTranslations,omitempty"`
	IsScheduledTask      bool                   `json:"isScheduledTask,omitempty"`
	IsCloud              bool                   `json:"isCloud,omitempty"`
	CIRuns               []CIRunItem            `json:"ciRuns,omitempty"`
}

type TrajectoryMediaItem struct {
	MimeType    string `json:"mimeType"`
	Description string `json:"description"`
	Thumbnail   string `json:"thumbnail"`
	InlineData  string `json:"inlineData"`
	URI         string `json:"uri"`
}

type TrajectoryUserInput struct {
	UserResponse string `json:"userResponse"`
	Items        []struct {
		Text string `json:"text"`
		Item *struct {
			SlashCommand *struct {
				Info *struct {
					Name           string `json:"name"`
					Type           string `json:"type,omitempty"`
					Icon           string `json:"icon,omitempty"`
					DefinitionPath string `json:"definitionPath,omitempty"`
				} `json:"info"`
			} `json:"slashCommand"`
			Conversation *struct {
				ID    string `json:"id"`
				Title string `json:"title,omitempty"`
			} `json:"conversation,omitempty"`
			Link *struct {
				URL          string `json:"url"`
				Title        string `json:"title,omitempty"`
				DisplayLabel string `json:"displayLabel,omitempty"`
			} `json:"link,omitempty"`
			File *struct {
				AbsoluteURI string `json:"absoluteUri,omitempty"`
			} `json:"file,omitempty"`
			Directory *struct {
				AbsoluteURI string `json:"absoluteUri,omitempty"`
			} `json:"directory,omitempty"`
			TextBlock *struct {
				Content       string `json:"content,omitempty"`
				Label         string `json:"label,omitempty"`
				DisplayLabel  string `json:"displayLabel,omitempty"`
				FileLineRange *struct {
					AbsoluteURI string `json:"absoluteUri,omitempty"`
					StartLine   int    `json:"startLine,omitempty"`
					EndLine     int    `json:"endLine,omitempty"`
				} `json:"fileLineRange,omitempty"`
			} `json:"textBlock,omitempty"`
		} `json:"item,omitempty"`
	} `json:"items"`
	Images []struct {
		Base64Data string `json:"base64Data"`
		MimeType   string `json:"mimeType"`
	} `json:"images"`
	Media            []TrajectoryMediaItem `json:"media"`
	ArtifactComments []struct {
		ArtifactURI    string      `json:"artifactUri"`
		ApprovalStatus interface{} `json:"approvalStatus"`
		Comment        string      `json:"comment,omitempty"`
	} `json:"artifactComments,omitempty"`
	ClientMessageID string   `json:"clientMessageId,omitempty"`
	Tags            []string `json:"tags,omitempty"`
}

// HasTag reports whether the USER_INPUT step carries the given tag (e.g. "voice_turn").
func (ui *TrajectoryUserInput) HasTag(tag string) bool {
	if ui == nil || tag == "" {
		return false
	}
	for _, t := range ui.Tags {
		if t == tag {
			return true
		}
	}
	return false
}

// ResolvedClientMessageID returns the client message ID from the native 2.30+ field or fallback mgy-client tag.
func (ui *TrajectoryUserInput) ResolvedClientMessageID() string {
	if ui == nil {
		return ""
	}
	if cid := strings.TrimSpace(ui.ClientMessageID); clientMessageIDRe.MatchString(cid) {
		return cid
	}
	for _, t := range ui.Tags {
		if strings.HasPrefix(t, clientTagPrefix) {
			if id := strings.TrimPrefix(t, clientTagPrefix); clientMessageIDRe.MatchString(id) {
				return id
			}
		}
	}
	return ""
}

var defaultSystemSlashIcons = map[string]string{
	"grill-me":   "forum",
	"plan":       "ballot",
	"goal":       "timer",
	"compact":    "collapse_all",
	"schedule":   "schedule",
	"automation": "schedule",
	"browser":    "language",
	"teamwork":   "graph_2",
	"learn":      "lightbulb_2",
	"boost":      "bolt",
	"btw":        "chat_add_on",
	"swarm":      "hub",
}

// ResolveSlashCommandIcon returns the desktop-aligned icon name for a slash command or skill.
func ResolveSlashCommandIcon(name, icon, kind string) string {
	icon = strings.TrimSpace(icon)
	if icon != "" {
		return icon
	}
	cleanName := strings.TrimPrefix(strings.TrimSpace(name), "/")
	if sysIcon, ok := defaultSystemSlashIcons[cleanName]; ok {
		return sysIcon
	}
	if kind == "skill" {
		return "code_blocks"
	}
	return "code"
}

// ExtractTextAndSlashCommands returns the user input text and any structured slash-command mentions from Items.
func (ui *TrajectoryUserInput) ExtractTextAndSlashCommands() (string, []SlashCommandMention) {
	if ui == nil {
		return "", nil
	}
	var mentions []SlashCommandMention
	seen := make(map[string]bool)
	var sb strings.Builder
	for _, it := range ui.Items {
		if it.Item != nil {
			if it.Item.SlashCommand != nil && it.Item.SlashCommand.Info != nil {
				info := it.Item.SlashCommand.Info
				name := strings.TrimPrefix(strings.TrimSpace(info.Name), "/")
				if name != "" {
					kind := "system"
					if strings.Contains(info.Type, "SKILL") {
						kind = "skill"
					}
					icon := ResolveSlashCommandIcon(name, info.Icon, kind)
					if !seen[name] {
						seen[name] = true
						mentions = append(mentions, SlashCommandMention{
							Name:           name,
							Icon:           icon,
							Kind:           kind,
							DefinitionPath: strings.TrimSpace(info.DefinitionPath),
						})
					}
					sb.WriteString("/")
					sb.WriteString(name)
				}
				continue
			}
			if it.Item.Link != nil && strings.TrimSpace(it.Item.Link.URL) != "" {
				linkURL := strings.TrimSpace(it.Item.Link.URL)
				label := strings.TrimSpace(it.Item.Link.Title)
				if label == "" {
					label = strings.TrimSpace(it.Item.Link.DisplayLabel)
				}
				if label != "" {
					sb.WriteString("[")
					sb.WriteString(label)
					sb.WriteString("](")
					sb.WriteString(linkURL)
					sb.WriteString(")")
				} else {
					sb.WriteString(linkURL)
				}
				continue
			}
			if it.Item.Conversation != nil && strings.TrimSpace(it.Item.Conversation.ID) != "" {
				label := strings.TrimSpace(it.Item.Conversation.Title)
				if label == "" {
					label = strings.TrimSpace(it.Item.Conversation.ID)
				}
				sb.WriteString("@")
				sb.WriteString(label)
				continue
			}
			if it.Item.File != nil && strings.TrimSpace(it.Item.File.AbsoluteURI) != "" {
				uri := strings.TrimPrefix(strings.TrimSpace(it.Item.File.AbsoluteURI), "file://")
				if slash := strings.LastIndexAny(uri, "/\\"); slash >= 0 && slash+1 < len(uri) {
					uri = uri[slash+1:]
				}
				sb.WriteString("@")
				sb.WriteString(uri)
				continue
			}
			if it.Item.Directory != nil && strings.TrimSpace(it.Item.Directory.AbsoluteURI) != "" {
				uri := strings.TrimRight(strings.TrimPrefix(strings.TrimSpace(it.Item.Directory.AbsoluteURI), "file://"), "/\\")
				if slash := strings.LastIndexAny(uri, "/\\"); slash >= 0 && slash+1 < len(uri) {
					uri = uri[slash+1:]
				}
				sb.WriteString("@")
				sb.WriteString(uri)
				sb.WriteString("/")
				continue
			}
			if it.Item.TextBlock != nil {
				// Native textBlock quotes are surfaced structurally via ExtractQuotes().
				continue
			}
		}
		if it.Text != "" {
			sb.WriteString(it.Text)
		}
	}
	text := ui.UserResponse
	if text == "" && sb.Len() > 0 {
		text = sb.String()
	}
	return text, mentions
}

// ExtractQuotes returns any native Antigravity textBlock quotes carried in USER_INPUT items.
func (ui *TrajectoryUserInput) ExtractQuotes() []QuotedTextItem {
	if ui == nil {
		return nil
	}
	var quotes []QuotedTextItem
	for _, it := range ui.Items {
		if it.Item == nil || it.Item.TextBlock == nil {
			continue
		}
		tb := it.Item.TextBlock
		content := strings.TrimSpace(tb.Content)
		if content == "" {
			continue
		}
		label := strings.TrimSpace(tb.Label)
		displayLabel := strings.TrimSpace(tb.DisplayLabel)
		if displayLabel == "" && tb.FileLineRange != nil && strings.TrimSpace(tb.FileLineRange.AbsoluteURI) != "" {
			uri := strings.TrimPrefix(strings.TrimSpace(tb.FileLineRange.AbsoluteURI), "file://")
			if slash := strings.LastIndexAny(uri, "/\\"); slash >= 0 && slash+1 < len(uri) {
				uri = uri[slash+1:]
			}
			displayLabel = uri
		}
		if label == "" && displayLabel == "" {
			label = "Quote"
		}
		quotes = append(quotes, QuotedTextItem{
			Content:      content,
			Label:        label,
			DisplayLabel: displayLabel,
		})
	}
	return quotes
}

type TrajectoryCommandOutput struct {
	Full          string `json:"full,omitempty"`
	Truncated     string `json:"truncated,omitempty"`
	NumLinesAbove int    `json:"numLinesAbove,omitempty"`
}

type TrajectoryRunCommand struct {
	CommandLine         string                   `json:"commandLine"`
	ProposedCommandLine string                   `json:"proposedCommandLine"`
	Cwd                 string                   `json:"cwd"`
	WaitMsBeforeAsync   string                   `json:"waitMsBeforeAsync"`
	IsDaemon            bool                     `json:"isDaemon,omitempty"`
	ExitCode            *int                     `json:"exitCode,omitempty"`
	UserRejected        bool                     `json:"userRejected,omitempty"`
	CombinedOutput      *TrajectoryCommandOutput `json:"combinedOutput,omitempty"`
	StdoutOutput        *TrajectoryCommandOutput `json:"stdoutOutput,omitempty"`
	StderrOutput        *TrajectoryCommandOutput `json:"stderrOutput,omitempty"`
	StdoutBuffer        string                   `json:"stdoutBuffer,omitempty"`
	StderrBuffer        string                   `json:"stderrBuffer,omitempty"`
	StdoutLinesAbove    int                      `json:"stdoutLinesAbove,omitempty"`
	StderrLinesAbove    int                      `json:"stderrLinesAbove,omitempty"`
}

type TrajectoryDiffStats struct {
	Additions int `json:"additions,omitempty"`
	Deletions int `json:"deletions,omitempty"`
}

type TrajectoryStepRenderAgentRef struct {
	ConversationID string `json:"conversationId,omitempty"`
	Title          string `json:"title,omitempty"`
	Subtitle       string `json:"subtitle,omitempty"`
	LogURI         string `json:"logUri,omitempty"`
}

type TrajectoryStepRenderStepBlock struct {
	RenderInfo *TrajectoryStepRenderInfo `json:"renderInfo,omitempty"`
	Status     string                    `json:"status,omitempty"`
}

type TrajectoryTitlePart struct {
	Text string `json:"text,omitempty"`
	File *struct {
		URI       string `json:"uri,omitempty"`
		StartLine int    `json:"startLine,omitempty"`
		EndLine   int    `json:"endLine,omitempty"`
	} `json:"file,omitempty"`
	FileDiff *struct {
		URI       string               `json:"uri,omitempty"`
		DiffStats *TrajectoryDiffStats `json:"diffStats,omitempty"`
	} `json:"fileDiff,omitempty"`
	Badge *struct {
		Icon    string `json:"icon,omitempty"`
		Label   string `json:"label,omitempty"`
		Tooltip string `json:"tooltip,omitempty"`
	} `json:"badge,omitempty"`
	Agent *TrajectoryStepRenderAgentRef `json:"agent,omitempty"`
}

type TrajectoryContentBlock struct {
	Markdown string `json:"markdown,omitempty"`
	Terminal *struct {
		Command       string `json:"command,omitempty"`
		Cwd           string `json:"cwd,omitempty"`
		ExitCode      *int   `json:"exitCode,omitempty"`
		Output        string `json:"output,omitempty"`
		NumLinesAbove int    `json:"numLinesAbove,omitempty"`
	} `json:"terminal,omitempty"`
	Agent *TrajectoryStepRenderAgentRef  `json:"agent,omitempty"`
	Step  *TrajectoryStepRenderStepBlock `json:"step,omitempty"`
}

type TrajectoryStepRenderInfo struct {
	Title          string                   `json:"title,omitempty"`
	TitlePrefix    string                   `json:"titlePrefix,omitempty"`
	Markdown       string                   `json:"markdown,omitempty"`
	Hidden         bool                     `json:"hidden,omitempty"`
	ShowOnError    bool                     `json:"showOnError,omitempty"`
	Icon           string                   `json:"icon,omitempty"`
	AggregationKey string                   `json:"aggregationKey,omitempty"`
	TitleParts     []TrajectoryTitlePart    `json:"titleParts,omitempty"`
	ContentBlocks  []TrajectoryContentBlock `json:"contentBlocks,omitempty"`
}

// TrajectoryPlannerToolCall represents a streaming or prepared tool call emitted inside
// CORTEX_STEP_TYPE_PLANNER_RESPONSE before individual tool execution steps materialize.
type TrajectoryPlannerToolCall struct {
	ID            string `json:"id,omitempty"`
	Name          string `json:"name,omitempty"`
	ArgumentsJson string `json:"argumentsJson,omitempty"`
}

type TrajectoryPlannerResponse struct {
	Response           string                      `json:"response"`
	Thinking           string                      `json:"thinking"`
	RawThinking        string                      `json:"rawThinking,omitempty"`
	ThinkingDuration   string                      `json:"thinkingDuration,omitempty"`
	ToolCalls          []TrajectoryPlannerToolCall `json:"toolCalls,omitempty"`
	ResponseAppend     string                      `json:"responseAppend,omitempty"`
	ResponseBaseLen    *int                        `json:"responseBaseLen,omitempty"`
	ThinkingAppend     string                      `json:"thinkingAppend,omitempty"`
	ThinkingBaseLen    *int                        `json:"thinkingBaseLen,omitempty"`
	RawThinkingAppend  string                      `json:"rawThinkingAppend,omitempty"`
	RawThinkingBaseLen *int                        `json:"rawThinkingBaseLen,omitempty"`
}

// MarshalJSON preserves exact delta=1 / non-delta JSON keys while omitting full response/thinking
// fields when delta=2 emits incremental UTF-16 *Append + *BaseLen patches.
func (p TrajectoryPlannerResponse) MarshalJSON() ([]byte, error) {
	if p.ResponseAppend == "" && p.ThinkingAppend == "" && p.RawThinkingAppend == "" {
		type plain TrajectoryPlannerResponse
		return json.Marshal(plain(p))
	}
	type delta2Planner struct {
		Response           string                      `json:"response,omitempty"`
		Thinking           string                      `json:"thinking,omitempty"`
		RawThinking        string                      `json:"rawThinking,omitempty"`
		ThinkingDuration   string                      `json:"thinkingDuration,omitempty"`
		ToolCalls          []TrajectoryPlannerToolCall `json:"toolCalls,omitempty"`
		ResponseAppend     string                      `json:"responseAppend,omitempty"`
		ResponseBaseLen    *int                        `json:"responseBaseLen,omitempty"`
		ThinkingAppend     string                      `json:"thinkingAppend,omitempty"`
		ThinkingBaseLen    *int                        `json:"thinkingBaseLen,omitempty"`
		RawThinkingAppend  string                      `json:"rawThinkingAppend,omitempty"`
		RawThinkingBaseLen *int                        `json:"rawThinkingBaseLen,omitempty"`
	}
	return json.Marshal(delta2Planner(p))
}

type TrajectoryStep struct {
	Type     string `json:"type"`
	Status   string `json:"status"`
	Metadata struct {
		CreatedAt                string `json:"createdAt"`
		StartedAt                string `json:"startedAt,omitempty"`
		CompletedAt              string `json:"completedAt,omitempty"`
		GeneratorModel           string `json:"generatorModel,omitempty"`
		ToolSummary              string `json:"toolSummary,omitempty"`
		ToolAction               string `json:"toolAction,omitempty"`
		SourceTrajectoryStepInfo *struct {
			StepIndex int `json:"stepIndex"`
		} `json:"sourceTrajectoryStepInfo,omitempty"`
		ToolCall *struct {
			ID            string `json:"id"`
			Name          string `json:"name"`
			ArgumentsJson string `json:"argumentsJson,omitempty"`
		} `json:"toolCall,omitempty"`
	} `json:"metadata"`
	TaskDetails *struct {
		ID          string `json:"id"`
		LogURI      string `json:"logUri"`
		Description string `json:"description"`
		IsDaemon    bool   `json:"isDaemon,omitempty"`
	} `json:"taskDetails,omitempty"`
	RunCommand *TrajectoryRunCommand `json:"runCommand,omitempty"`
	ViewFile   *struct {
		AbsolutePathURI string `json:"absolutePathUri,omitempty"`
		StartLine       int    `json:"startLine,omitempty"`
		EndLine         int    `json:"endLine,omitempty"`
	} `json:"viewFile,omitempty"`
	GrepSearch *struct {
		Query        string `json:"query,omitempty"`
		TotalResults int    `json:"totalResults,omitempty"`
	} `json:"grepSearch,omitempty"`
	CodeSearch *struct {
		Query string `json:"query,omitempty"`
	} `json:"codeSearch,omitempty"`
	Find *struct {
		Pattern      string `json:"pattern,omitempty"`
		TotalResults int    `json:"totalResults,omitempty"`
	} `json:"find,omitempty"`
	ListDirectory *struct {
		DirectoryPathURI string `json:"directoryPathUri,omitempty"`
		Results          []struct {
			Name  string `json:"name,omitempty"`
			IsDir bool   `json:"isDir,omitempty"`
		} `json:"results,omitempty"`
	} `json:"listDirectory,omitempty"`
	SearchWeb *struct {
		Query  string `json:"query,omitempty"`
		Domain string `json:"domain,omitempty"`
	} `json:"searchWeb,omitempty"`
	ReadURLContent *struct {
		URL string `json:"url,omitempty"`
	} `json:"readUrlContent,omitempty"`
	InvokeSubagent *struct {
		Subagents []struct {
			TypeName      string `json:"typeName"`
			Role          string `json:"role"`
			InitialPrompt string `json:"initialPrompt"`
			ModelTier     string `json:"modelTier"`
		} `json:"subagents"`
		Results []struct {
			ConversationID string `json:"conversationId"`
		} `json:"results"`
	} `json:"invokeSubagent,omitempty"`
	UserInput       *TrajectoryUserInput       `json:"userInput"`
	PlannerResponse *TrajectoryPlannerResponse `json:"plannerResponse"`
	NotifyUser      *struct {
		NotificationContent string   `json:"notificationContent,omitempty"`
		ReviewAbsoluteUris  []string `json:"reviewAbsoluteUris,omitempty"`
		IsBlocking          bool     `json:"isBlocking,omitempty"`
		ShouldAutoProceed   bool     `json:"shouldAutoProceed,omitempty"`
	} `json:"notifyUser,omitempty"`
	SuggestedResponses *struct {
		Suggestions []string `json:"suggestions"`
	} `json:"suggestedResponses,omitempty"`
	TaskBoundary *struct {
		TaskName    string `json:"taskName"`
		TaskStatus  string `json:"taskStatus"`
		TaskSummary string `json:"taskSummary"`
		Mode        string `json:"mode"`
	} `json:"taskBoundary,omitempty"`
	CaptureBrowserScreenshot *struct {
		ScreenshotURI string `json:"screenshotUri,omitempty"`
		ImageBase64   string `json:"imageBase64,omitempty"`
		URL           string `json:"url,omitempty"`
		PageTitle     string `json:"pageTitle,omitempty"`
	} `json:"captureBrowserScreenshot,omitempty"`
	CodeAction *struct {
		IsArtifactFile   bool                 `json:"isArtifactFile"`
		DiffStats        *TrajectoryDiffStats `json:"diffStats,omitempty"`
		ArtifactMetadata *struct {
			Summary         string `json:"summary"`
			RequestFeedback bool   `json:"requestFeedback"`
			UserFacing      *bool  `json:"userFacing"`
		} `json:"artifactMetadata"`
		ActionResult *struct {
			Edit *struct {
				AbsoluteURI string `json:"absoluteUri"`
				CreateFile  bool   `json:"createFile"`
			} `json:"edit"`
			AbsoluteURI string `json:"absoluteUri"`
		} `json:"actionResult"`
		ActionSpec *struct {
			CreateFile *struct {
				Path *struct {
					AbsoluteURI string `json:"absoluteUri"`
				} `json:"path"`
				Overwrite bool `json:"overwrite,omitempty"`
			} `json:"createFile"`
			EditFile *struct {
				Path *struct {
					AbsoluteURI string `json:"absoluteUri"`
				} `json:"path"`
			} `json:"editFile,omitempty"`
			DeleteFile *struct {
				Path *struct {
					AbsoluteURI string `json:"absoluteUri"`
				} `json:"path"`
			} `json:"deleteFile,omitempty"`
		} `json:"actionSpec"`
	} `json:"codeAction"`
	RequestedInteraction *StepRequestedInteraction `json:"requestedInteraction"`
	AskQuestion *struct {
		Questions []struct {
			Question          string `json:"question"`
			IsMultiSelect     bool   `json:"isMultiSelect,omitempty"`
			Options           []struct {
				ID   string `json:"id"`
				Text string `json:"text"`
			} `json:"options,omitempty"`
			SelectedOptionIDs []string `json:"selectedOptionIds,omitempty"`
			WriteInResponse   string   `json:"writeInResponse,omitempty"`
		} `json:"questions,omitempty"`
	} `json:"askQuestion,omitempty"`
	CompletedInteractions []struct {
		Request *struct {
			AskQuestion *struct {
				Questions []struct {
					Question      string `json:"question"`
					IsMultiSelect bool   `json:"isMultiSelect,omitempty"`
					Options       []struct {
						ID   string `json:"id"`
						Text string `json:"text"`
					} `json:"options,omitempty"`
				} `json:"questions,omitempty"`
			} `json:"askQuestion,omitempty"`
		} `json:"request,omitempty"`
		Response *struct {
			StepIndex   int `json:"stepIndex,omitempty"`
			AskQuestion *struct {
				Responses []struct {
					SelectedOptionIDs []string `json:"selectedOptionIds,omitempty"`
					WriteInResponse   string   `json:"writeInResponse,omitempty"`
				} `json:"responses,omitempty"`
			} `json:"askQuestion,omitempty"`
		} `json:"response,omitempty"`
	} `json:"completedInteractions,omitempty"`
	McpTool *struct {
		ServerName    string `json:"serverName,omitempty"`
		ToolName      string `json:"toolName,omitempty"`
		ArgumentsJson string `json:"argumentsJson,omitempty"`
		ToolCall      *struct {
			ID            string `json:"id,omitempty"`
			Name          string `json:"name,omitempty"`
			ArgumentsJson string `json:"argumentsJson,omitempty"`
		} `json:"toolCall,omitempty"`
		ResultString string `json:"resultString,omitempty"`
		AppView      *struct {
			ResourceURI        string `json:"resourceUri,omitempty"`
			CallToolResultJSON string `json:"callToolResultJson,omitempty"`
		} `json:"appView,omitempty"`
	} `json:"mcpTool,omitempty"`
	ErrorMessage *struct {
		Error struct {
			UserErrorMessage  string `json:"userErrorMessage"`
			ModelErrorMessage string `json:"modelErrorMessage"`
			ShortError        string `json:"shortError"`
			FullError         string `json:"fullError"`
			ErrorCode         int    `json:"errorCode"`
			ErrorID           string `json:"errorId"`
			IsBenign          bool   `json:"isBenign"`
		} `json:"error"`
		ShouldShowUser  bool `json:"shouldShowUser"`
		ShouldShowModel bool `json:"shouldShowModel"`
	} `json:"errorMessage"`
	Error *struct {
		UserErrorMessage string `json:"userErrorMessage,omitempty"`
		ShortError       string `json:"shortError"`
		FullError        string `json:"fullError"`
	} `json:"error"`
	SystemMessage *struct {
		Content    string `json:"content"`
		Message    string `json:"message,omitempty"`
		EventType  string `json:"eventType,omitempty"`
		RenderInfo *struct {
			Title    string `json:"title,omitempty"`
			Markdown string `json:"markdown,omitempty"`
		} `json:"renderInfo,omitempty"`
	} `json:"systemMessage,omitempty"`
	Checkpoint *struct {
		SessionSummary           string `json:"sessionSummary,omitempty"`
		CodeChangeSummary        string `json:"codeChangeSummary,omitempty"`
		UserIntent               string `json:"userIntent,omitempty"`
		MemorySummary            string `json:"memorySummary,omitempty"`
		ModelSummarizationFailed bool   `json:"modelSummarizationFailed,omitempty"`
	} `json:"checkpoint,omitempty"`
	ToolCall *struct {
		ID            string `json:"id"`
		Name          string `json:"name"`
		ToolSummary   string `json:"toolSummary,omitempty"`
		ToolAction    string `json:"toolAction,omitempty"`
		ArgumentsJson string `json:"argumentsJson,omitempty"`
	} `json:"toolCall,omitempty"`
	Generic *struct {
		Args   map[string]json.RawMessage `json:"args,omitempty"`
		Result *struct {
			StepRenderInfo *TrajectoryStepRenderInfo `json:"stepRenderInfo,omitempty"`
		} `json:"result,omitempty"`
	} `json:"generic,omitempty"`
	Content string `json:"content,omitempty"`
}

func extractToolNameFromStep(s TrajectoryStep) string {
	if s.Metadata.ToolCall != nil && s.Metadata.ToolCall.Name != "" {
		return s.Metadata.ToolCall.Name
	}
	if s.ToolCall != nil && s.ToolCall.Name != "" {
		return s.ToolCall.Name
	}
	if s.Metadata.ToolAction != "" {
		return s.Metadata.ToolAction
	}
	return strings.ToLower(strings.TrimPrefix(s.Type, "CORTEX_STEP_TYPE_"))
}

// extractStepToolArgsJSON returns the raw JSON tool arguments attached to a step, if any.
func extractStepToolArgsJSON(s TrajectoryStep) string {
	if s.Metadata.ToolCall != nil && s.Metadata.ToolCall.ArgumentsJson != "" {
		return s.Metadata.ToolCall.ArgumentsJson
	}
	if s.ToolCall != nil && s.ToolCall.ArgumentsJson != "" {
		return s.ToolCall.ArgumentsJson
	}
	return ""
}

// IsDaemonStep reports whether a trajectory step was launched with IsDaemon=true (e.g. a dev
// server via run_command or a standing cron job via schedule).
func IsDaemonStep(s TrajectoryStep) bool {
	if s.TaskDetails != nil && s.TaskDetails.IsDaemon {
		return true
	}
	if s.RunCommand != nil && s.RunCommand.IsDaemon {
		return true
	}
	rawArgs := extractStepToolArgsJSON(s)
	if rawArgs == "" || (!strings.Contains(rawArgs, "IsDaemon") && !strings.Contains(rawArgs, "isDaemon")) {
		return false
	}
	var parsed struct {
		IsDaemonUpper *bool `json:"IsDaemon"`
		IsDaemonLower *bool `json:"isDaemon"`
	}
	if err := json.Unmarshal([]byte(rawArgs), &parsed); err == nil {
		if parsed.IsDaemonUpper != nil && *parsed.IsDaemonUpper {
			return true
		}
		if parsed.IsDaemonLower != nil && *parsed.IsDaemonLower {
			return true
		}
	}
	return false
}

type upstreamPendingAgentMessage struct {
	ID               string          `json:"id"`
	DeliveryStrategy interface{}     `json:"deliveryStrategy"`
	Sender           string          `json:"sender"`
	HideFromUser     bool            `json:"hideFromUser"`
	SourceMetadata   json.RawMessage `json:"sourceMetadata"`
	StepPayload      json.RawMessage `json:"stepPayload"`
	Content          string          `json:"content"`
	Timestamp        interface{}     `json:"timestamp"`
}

type upstreamTrajectoryResp struct {
	Trajectory struct {
		TrajectoryID     string                      `json:"trajectoryId"`
		CascadeID        string                      `json:"cascadeId"`
		TrajectoryType   string                      `json:"trajectoryType,omitempty"`
		WorkspaceUris    []string                    `json:"workspaceUris"`
		Steps            []TrajectoryStep            `json:"steps"`
		ParentReferences []TrajectoryParentReference `json:"parentReferences,omitempty"`
		Annotations      *struct {
			Title                  string            `json:"title"`
			LastUserViewTime       string            `json:"lastUserViewTime"`
			PlanExecute            bool              `json:"planExecute,omitempty"`
			SideQuestionCascadeIDs []string          `json:"sideQuestionCascadeIds,omitempty"`
			SideQuestionTitles     map[string]string `json:"sideQuestionTitles,omitempty"`
		} `json:"annotations"`
		Summary  string `json:"summary"`
		Metadata *struct {
			ParentConversationID string                 `json:"parentConversationId"`
			ProjectID            string                 `json:"projectId,omitempty"`
			SourceMetadata       map[string]interface{} `json:"sourceMetadata,omitempty"`
			SubagentSpec         *struct {
				TypeName string `json:"typeName"`
				Role     string `json:"role"`
			} `json:"subagentSpec"`
		} `json:"metadata"`
		ExecutorMetadatas []struct {
			CascadeConfig json.RawMessage `json:"cascadeConfig"`
		} `json:"executorMetadatas"`
	} `json:"trajectory"`
	Status               string                        `json:"status"`
	NumTotalSteps        int                           `json:"numTotalSteps,omitempty"`
	PendingAgentMessages []upstreamPendingAgentMessage `json:"pendingAgentMessages"`
}

// StepConfirmInteractionSpec represents the payload of upstream confirm-style
// RequestedInteraction oneof variants (e.g. sendCommandInput, openBrowserUrl, browserAction).
type StepConfirmInteractionSpec struct {
	Confirm     bool   `json:"confirm,omitempty"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	CommandLine string `json:"commandLine,omitempty"`
	URL         string `json:"url,omitempty"`
}

// StepDeployInteractionSpec represents upstream exa.cortex_pb.CascadeDeployInteractionSpec.
type StepDeployInteractionSpec struct {
	DeployTargetOptions []string `json:"deployTargetOptions,omitempty"`
}

// StepRequestedInteraction mirrors all 18 oneof variants of upstream exa.cortex_pb.RequestedInteraction.
type StepRequestedInteraction struct {
	Permission *struct {
		Resource struct {
			Action string `json:"action"`
			Target string `json:"target"`
		} `json:"resource"`
		ActionDescription       string   `json:"actionDescription"`
		ApprovalScopeFilter     []string `json:"approvalScopeFilter,omitempty"`
		PersistSuggestionType   string   `json:"persistSuggestionType,omitempty"`
		SuggestedPersistPattern string   `json:"suggestedPersistPattern,omitempty"`
	} `json:"permission,omitempty"`
	AskQuestion *struct {
		Questions []struct {
			Question      string `json:"question"`
			IsMultiSelect bool   `json:"isMultiSelect"`
			Options       []struct {
				ID   string `json:"id"`
				Text string `json:"text"`
			} `json:"options"`
		} `json:"questions"`
	} `json:"askQuestion,omitempty"`
	RunCommand *struct {
		CommandLine string `json:"commandLine"`
	} `json:"runCommand,omitempty"`
	FilePermission *struct {
		AbsolutePathURI string `json:"absolutePathUri"`
	} `json:"filePermission,omitempty"`
	ApprovalInteraction *struct {
		Title       string `json:"title,omitempty"`
		Description string `json:"description,omitempty"`
		Confirm     bool   `json:"confirm,omitempty"`
	} `json:"approvalInteraction,omitempty"`
	Mcp *struct {
		Confirm bool `json:"confirm,omitempty"`
	} `json:"mcp,omitempty"`
	Elicitation *struct {
		ServerName          string `json:"serverName,omitempty"`
		Mode                string `json:"mode,omitempty"`
		Message             string `json:"message,omitempty"`
		RequestedSchemaJSON string `json:"requestedSchemaJson,omitempty"`
		URL                 string `json:"url,omitempty"`
	} `json:"elicitation,omitempty"`
	SendCommandInput         *StepConfirmInteractionSpec `json:"sendCommandInput,omitempty"`
	OpenBrowserUrl           *StepConfirmInteractionSpec `json:"openBrowserUrl,omitempty"`
	BrowserAction            *StepConfirmInteractionSpec `json:"browserAction,omitempty"`
	OpenBrowserSetup         *StepConfirmInteractionSpec `json:"openBrowserSetup,omitempty"`
	ConfirmBrowserSetup      *StepConfirmInteractionSpec `json:"confirmBrowserSetup,omitempty"`
	ExecuteBrowserJavascript *StepConfirmInteractionSpec `json:"executeBrowserJavascript,omitempty"`
	CaptureBrowserScreenshot *StepConfirmInteractionSpec `json:"captureBrowserScreenshot,omitempty"`
	ClickBrowserPixel        *StepConfirmInteractionSpec `json:"clickBrowserPixel,omitempty"`
	ReadUrlContent           *StepConfirmInteractionSpec `json:"readUrlContent,omitempty"`
	RunExtensionCode         *StepConfirmInteractionSpec `json:"runExtensionCode,omitempty"`
	Deploy                   *StepDeployInteractionSpec  `json:"deploy,omitempty"`
}

// TrajectoryDetails represents parsed and processed trajectory information.
type TrajectoryDetails struct {
	CascadeID          string                 `json:"cascadeId"`
	Title              string                 `json:"title,omitempty"`
	Status             string                 `json:"status"`
	HasError           bool                   `json:"hasError"`
	ErrorMessage       string                 `json:"errorMessage,omitempty"`
	Duration           string                 `json:"duration"`
	TotalSteps         int                    `json:"totalSteps"`
	TotalTools         int                    `json:"totalTools"`
	WorkspaceURI       string                 `json:"workspaceUri"`
	Steps              []TrajectoryStep       `json:"steps"`
	AllMessages        []CascadeMessageItem   `json:"allMessages"`
	TurnOutline        []TurnOutlineItem      `json:"-"`
	QueuedMessages     []QueuedMessageItem    `json:"queuedMessages"`
	ScheduledMessages  []ScheduledPromptItem  `json:"scheduledMessages,omitempty"`
	RunningTasks       []RunningTaskItem      `json:"runningTasks,omitempty"`
	Subagents          []SubagentItem         `json:"subagents,omitempty"`
	HasRunningSubagents bool                  `json:"hasRunningSubagents,omitempty"`
	ParentConversation string                 `json:"parentConversationId,omitempty"`
	SubagentRole       string                 `json:"subagentRole,omitempty"`
	SubagentModel      string                 `json:"subagentModel,omitempty"`
	BranchOrigin       *SideQuestionOrigin    `json:"branchOrigin,omitempty"`
	StandalonePromoted bool                   `json:"-"`
	SideQuestions      []SideQuestionCardItem `json:"sideQuestions,omitempty"`
	ActiveModel        string                 `json:"activeModel,omitempty"`
	ActiveModelName    string               `json:"activeModelName,omitempty"`
	ModelDisplayName   string               `json:"modelDisplayName,omitempty"`
	StartedAt          string               `json:"startedAt,omitempty"`
	CascadeConfig      json.RawMessage      `json:"cascadeConfig,omitempty"`
	CascadeConfigRaw   string               `json:"cascadeConfigRaw,omitempty"`
	CanProceed           bool                `json:"canProceed"`
	ProceedDismissed     bool                `json:"proceedDismissed,omitempty"`
	ErrorDismissed       bool                `json:"errorDismissed,omitempty"`
	InteractionDismissed bool                `json:"interactionDismissed,omitempty"`
	AttentionDismissed   bool                `json:"attentionDismissed,omitempty"`
	AttentionRev         int64               `json:"attentionRev,omitempty"`
	ProceedArtifactURI   string              `json:"proceedArtifactUri,omitempty"`
	PendingInteraction *PendingInteraction  `json:"pendingInteraction,omitempty"`
	ContextMeter            *ContextMeterItem   `json:"contextMeter,omitempty"`
	SuggestedResponses      []string            `json:"suggestedResponses,omitempty"`
	SuggestedResponseSource string              `json:"suggestedResponseSource,omitempty"`
	TaskProgress            *TaskProgressItem   `json:"taskProgress,omitempty"`
	ActiveFocus        string               `json:"activeFocus,omitempty"`
	ActiveFocusStarted string               `json:"activeFocusStartedAt,omitempty"`
	ActivePlan         *StepPlanItem        `json:"activePlan,omitempty"`
	IsScheduledTask    bool                 `json:"isScheduledTask,omitempty"`
	IsCloud            bool                 `json:"isCloud,omitempty"`
}
