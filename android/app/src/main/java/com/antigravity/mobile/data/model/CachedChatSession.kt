package com.antigravity.mobile.data.model

import kotlinx.serialization.Serializable

@Serializable
data class CachedChatSession(
    val cascadeId: String,
    val status: String = "",
    val duration: String = "",
    val stepCount: Int = 0,
    val totalTools: Int = 0,
    val hasMore: Boolean = false,
    val nextOffset: Int = 0,
    val messages: List<GatewayMessageItem> = emptyList(),
    val turnOutline: List<TurnOutlineItem>? = null,
    val title: String? = null,
    val workspaceName: String? = null,
    val cascadeConfigRaw: String? = null,
    val canProceed: Boolean? = null,
    val proceedArtifactUri: String? = null,
    val pendingInteraction: PendingInteraction? = null,
    val queuedMessages: List<QueuedMessageItem>? = null,
    val scheduledMessages: List<ScheduledPromptItem>? = null,
    val runningTasks: List<RunningTaskItem>? = null,
    val subagents: List<SubagentItem>? = null,
    val contextMeter: ContextMeterItem? = null,
    val activeFocus: String? = null,
    val activeFocusStartedAt: String? = null,
    val activePlan: StepPlanItem? = null,
    val swarmBrief: SwarmBrief? = null,
    val hasGitChanges: Boolean? = null,
    val hasUncommittedFiles: Boolean? = null,
    val gitChipLabel: String? = null,
    val hasSessionChanges: Boolean? = null,
    val activeModel: String? = null,
    val activeModelName: String? = null,
    val startedAt: String? = null,
    val branchOrigin: SideQuestionOrigin? = null,
    val sideQuestions: List<SideQuestionCardItem>? = null,
    val historyEpoch: String? = null,
    val savedAtEpochMs: Long = System.currentTimeMillis()
)
