package com.antigravity.mobile.data.model

import com.antigravity.mobile.ui.util.loc
import android.util.Base64
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Serializable
data class ToolCallItem(
    val id: String = "",
    val type: String = "",
    val name: String = "",
    val input: String? = null,
    val output: String? = null,
    val status: String? = null
)

@Serializable
data class ArtifactItem(
    val uri: String = "",
    val title: String = "",
    val summary: String? = null,
    val requestFeedback: Boolean? = null,
    val userFacing: Boolean? = null
)

@Serializable
data class WorkflowPhaseItem(
    val name: String = "",
    val logs: List<String> = emptyList(),
    val subagents: List<SubagentItem> = emptyList(),
    val status: String = "done", // "running", "done", "failed"
    val duration: String? = null
)

@Serializable
data class WorkflowItem(
    val description: String? = null,
    val scriptPath: String? = null,
    val script: String? = null,
    val phases: List<WorkflowPhaseItem> = emptyList(),
    val logs: List<String> = emptyList(),
    val output: String? = null,
    val resultJson: String? = null,
    val status: String = "done", // "running", "done", "error"
    val duration: String? = null,
    val error: String? = null
)

@androidx.compose.runtime.Immutable
@Serializable
data class StepPlanItemEntry(
    val key: String = "",
    val title: String = "",
    val status: String = "pending" // "pending" | "in_progress" | "done" | "skipped" | "failed"
)

@androidx.compose.runtime.Immutable
@Serializable
data class StepPlanItem(
    val anchorStepIndex: Int = 0,
    val items: List<StepPlanItemEntry> = emptyList(),
    val doneCount: Int = 0,
    val totalCount: Int = 0,
    val skippedCount: Int = 0,
    val failedCount: Int = 0
) {
    val effectiveDoneCount: Int
        get() = if (doneCount > 0 || items.isEmpty()) doneCount else items.count { it.status == "done" }
    val effectiveSkippedCount: Int
        get() = if (skippedCount > 0 || items.isEmpty()) skippedCount else items.count { it.status == "skipped" }
    val effectiveFailedCount: Int
        get() = if (failedCount > 0 || items.isEmpty()) failedCount else items.count { it.status == "failed" }
    val effectiveTotalCount: Int
        get() = if (totalCount > 0) totalCount else maxOf(0, items.size - effectiveSkippedCount)
}

@androidx.compose.runtime.Immutable
@Serializable
data class AnsweredQuestionEntry(
    val question: String = "",
    val answers: List<String> = emptyList(),
    val writeIn: String = ""
)

@androidx.compose.runtime.Immutable
@Serializable
data class AnsweredQuestionItem(
    val stepIndex: Int = 0,
    val items: List<AnsweredQuestionEntry> = emptyList()
)

@androidx.compose.runtime.Immutable
@Serializable
data class VoiceChatLineItem(
    val role: String = "",
    val text: String = "",
    val time: String? = null,
    val spokenChars: Int? = null
)

@Serializable
data class VoiceChatItem(
    val startedAt: String? = null,
    val stoppedAt: String? = null,
    val durationSec: Int = 0,
    val summary: String? = null,
    val summaryPoints: List<String>? = null,
    val summaryPending: Boolean = false,
    val lines: List<VoiceChatLineItem>? = null
)

@androidx.compose.runtime.Immutable
@Serializable
data class QuotedTextItem(
    val content: String = "",
    val label: String? = null,
    val displayLabel: String? = null
)

@androidx.compose.runtime.Immutable
@Serializable
data class CIStepItem(
    val number: Int = 0,
    val name: String = "",
    val status: String = "queued",
    val conclusion: String? = null,
    val startedAt: String? = null,
    val completedAt: String? = null
)

@androidx.compose.runtime.Immutable
@Serializable
data class CIJobItem(
    val id: Long = 0L,
    val name: String = "",
    val status: String = "queued",
    val conclusion: String? = null,
    val url: String? = null,
    val startedAt: String? = null,
    val completedAt: String? = null,
    val completedSteps: Int = 0,
    val totalSteps: Int = 0,
    val currentStep: String? = null,
    val steps: List<CIStepItem> = emptyList()
)

@androidx.compose.runtime.Immutable
@Serializable
data class CIRunItem(
    val host: String? = null,
    val owner: String = "",
    val repo: String = "",
    val runId: Long = 0L,
    val runAttempt: Int = 0,
    val workflowName: String = "",
    val displayTitle: String? = null,
    val event: String? = null,
    val headBranch: String = "",
    val headSha: String? = null,
    val url: String = "",
    val status: String = "",
    val conclusion: String? = null,
    val startedAt: String? = null,
    val updatedAt: String? = null,
    val primaryJobIndex: Int = 0,
    val completedJobs: Int = 0,
    val totalJobs: Int = 0,
    val jobs: List<CIJobItem> = emptyList(),
    val watching: Boolean = false,
    val autoWatchRepo: Boolean = false,
    val source: String? = null,
    val anchorMessageId: String? = null,
    val anchorStepIndex: Int? = null
) {
    val normalizedHost: String
        get() = host?.trim()?.lowercase()?.ifEmpty { "github.com" } ?: "github.com"

    val stableKey: String
        get() = "$normalizedHost/${owner.lowercase()}/${repo.lowercase()}#$runId"

    val isActive: Boolean
        get() = status.lowercase() in setOf("queued", "in_progress", "waiting", "requested", "pending")

    val isFailed: Boolean
        get() = !isActive && conclusion?.lowercase() in setOf("failure", "timed_out")
}

@Serializable
data class GitHubActionsRunsResponse(
    val runs: List<CIRunItem> = emptyList()
)

@Serializable
data class GitHubActionsWatchResponse(
    val ok: Boolean = false,
    val watching: Boolean? = null,
    val autoWatchRepo: Boolean? = null,
    val runId: Long = 0L
)

@Serializable
data class GatewayMessageItem(
    val id: String = "",
    val type: String = "user", // "user", "agent", "tools", "error", "subagent", "workflow", "step_plan", "ask_question"
    val role: String = "", // "user", "assistant", "system"
    val text: String = "",
    val content: String = "",
    val toolCount: Int? = null,
    val toolNames: List<String>? = null,
    val media: List<String>? = null,
    val imageUrls: List<String>? = null,
    val artifacts: List<ArtifactItem>? = null,
    val timestamp: String? = null,
    val completedAt: String? = null,
    val durationMs: Long? = null,
    /** 生成这条回复的模型 id 与展示名（仅 Agent 消息；未知时为空）。 */
    val model: String? = null,
    val modelName: String? = null,
    val status: String? = null,
    val stepIndex: Int? = null,
    val attemptCount: Int? = null,
    val maxAttempts: Int? = null,
    @SerialName("tool_calls") val toolCalls: List<ToolCallItem>? = null,
    @SerialName("reasoning_content") val reasoningContent: String? = null,
    /** type == "subagent" 时的子代理卡片数据（状态由网关实时补全）。 */
    val subagent: SubagentItem? = null,
    /** type == "workflow" 时的动态多智能体工作流数据 (Antigravity 2.26+)。 */
    val workflow: WorkflowItem? = null,
    /** type == "step_plan" 时的实时步骤清单卡片数据 (update_steps)。 */
    val stepPlan: StepPlanItem? = null,
    /** type == "ask_question" 时的已完成问答卡片数据。 */
    val answeredQuestion: AnsweredQuestionItem? = null,
    /** 工具组实时焦点摘要 (update_focus)。 */
    val focusText: String? = null,
    /** 工具组起始时间戳 (RFC3339，用于实时计时器)。 */
    val startedAt: String? = null,
    /** type == "user" 时引用的斜杠命令 / 技能列表。 */
    val slashCommands: List<SlashCommandMention>? = null,
    /** type == "user" 时附带的原生文本引用片段（Antigravity Desktop textBlock Quote）。 */
    val quotes: List<QuotedTextItem>? = null,
    /** 客户端发送时生成的幂等标识（Antigravity 2.30+）。 */
    val clientMessageId: String? = null,
    val errorKind: String? = null,
    val isOverflow: Boolean = false,
    val thinking: String? = null,
    val thinkingDuration: String? = null,
    val thinkingBlocks: List<ThinkingBlockItem>? = null,
    val toolDetails: List<ToolDetailItem>? = null,
    /** Cross-layer `delta=2` append-only streaming patches (UTF-16 code unit offsets). */
    val textAppend: String? = null,
    val textBaseLen: Int? = null,
    val thinkingAppend: String? = null,
    val thinkingBaseLen: Int? = null,
    /** 是否为定时任务自动下发的首条提示词气泡（默认折叠为闹钟占位，点击展开完整提示词）。 */
    val isScheduledTask: Boolean = false,
    /** 实时语音通话记录与摘要（Antigravity 2.38+ `/voice/chats` 聚合，按方案 A 紧凑气泡呈现）。 */
    val voiceChat: VoiceChatItem? = null,
    @kotlinx.serialization.Transient val imageDataList: List<ByteArray> = emptyList()
) {
    val effectiveRole: String
        get() = when {
            type.isNotBlank() -> if (type == "agent") "assistant" else type
            role.isNotBlank() -> role
            else -> "user"
        }

    val effectiveText: String
        get() = when {
            text.isNotBlank() -> text
            content.isNotBlank() -> content
            else -> ""
        }

    val isUser: Boolean
        get() = effectiveRole.equals("user", ignoreCase = true)

    /** Stable Compose list key across optimistic -> server-confirmed user messages (eliminates 1-frame flicker). */
    val stableRenderKey: String
        get() {
            val cid = clientMessageId?.trim().orEmpty()
            if (isUser && cid.isNotEmpty()) return "user-cid-$cid"
            return if (id.isNotBlank()) id else "${timestamp}_${role}_${stepIndex ?: 0}"
        }

    val isTools: Boolean
        get() = type.equals("tools", ignoreCase = true) ||
            (!type.equals("agent", ignoreCase = true) &&
                effectiveText.isBlank() &&
                artifacts.isNullOrEmpty() &&
                (!toolNames.isNullOrEmpty() || (toolCount != null && toolCount > 0)))

    val isError: Boolean
        get() = status.equals("error", ignoreCase = true) || type.equals("error", ignoreCase = true)

    val isSubagent: Boolean
        get() = type.equals("subagent", ignoreCase = true) && subagent != null

    val isWorkflow: Boolean
        get() = type.equals("workflow", ignoreCase = true) && workflow != null

    val isStepPlan: Boolean
        get() = type.equals("step_plan", ignoreCase = true) && stepPlan != null

    val isAnsweredQuestion: Boolean
        get() = (type.equals("ask_question", ignoreCase = true) || type.equals("answered_question", ignoreCase = true)) && answeredQuestion != null

    val isAgent: Boolean
        get() = !isUser && !isTools && !isError && !isSubagent && !isWorkflow && !isStepPlan && !isAnsweredQuestion

    val effectiveStepIndex: Int?
        get() = stepIndex
            ?: id.takeIf { it.startsWith("step-") }?.removePrefix("step-")?.toIntOrNull()
            ?: stepPlan?.anchorStepIndex
            ?: answeredQuestion?.stepIndex
            ?: toolDetails?.mapNotNull { it.stepIndex }?.maxOrNull()
            ?: thinkingBlocks?.maxOfOrNull { it.stepIndex }

    val effectiveImageDataList: List<ByteArray>
        get() {
            if (imageDataList.isNotEmpty()) return imageDataList
            if (!media.isNullOrEmpty()) {
                return media.mapNotNull { b64 ->
                    try {
                        Base64.decode(b64, Base64.DEFAULT)
                    } catch (_: Exception) {
                        null
                    }
                }
            }
            return emptyList()
        }
}

@Serializable
data class QueuedMessageItem(
    val id: String = "",
    val text: String = "",
    val createdAt: String? = null,
    val media: List<String>? = null,
    val imageUrls: List<String>? = null,
    /** 发送时附带的客户端消息 id（网关写进 tags，读队列时还原）；不是经网关发的消息为空。 */
    val clientMessageId: String? = null
) {
    val filteredImageUrls: List<String>
        get() = imageUrls.orEmpty().filter { raw ->
            val trimmed = raw.trim()
            trimmed.isNotEmpty() && com.antigravity.mobile.data.service.FileIconResolver.isImage(trimmed)
        }

    val hasAttachments: Boolean
        get() = !media.isNullOrEmpty() || filteredImageUrls.isNotEmpty()
}

@Serializable
data class RunningTaskItem(
    val id: String = "",
    val stepIndex: Int = 0,
    val toolName: String? = null,
    val commandLine: String = "",
    val toolSummary: String? = null,
    val toolAction: String? = null,
    val logUri: String? = null,
    val startedAt: String? = null,
    val type: String = "",
    val command: String? = null,
    val status: String? = null,
    /** 常驻守护任务（IsDaemon=true，如 dev server / 定时任务）：跨回合保持 RUNNING，不应让会话显示为执行中。旧版网关不下发时默认 false。 */
    val isDaemon: Boolean = false
) {
    /** 是否阻塞当前回合（非常驻守护任务）。 */
    val blocksTurn: Boolean
        get() = !isDaemon

    val displayTitle: String
        get() = toolSummary?.takeIf { it.isNotBlank() }
            ?: toolAction?.takeIf { it.isNotBlank() }
            ?: toolName?.takeIf { it.isNotBlank() }?.let { com.antigravity.mobile.ui.util.ToolLocalization.localizedName(it) }
            ?: type.takeIf { it.isNotBlank() }?.let { com.antigravity.mobile.ui.util.ToolLocalization.localizedName(it) }
            ?: "运行终端命令".loc

    val displayCommand: String
        get() = commandLine.takeIf { it.isNotBlank() }
            ?: command?.takeIf { it.isNotBlank() }
            ?: ""
}

/** 阻塞当前回合的后台任务（排除常驻守护任务）。 */
val List<RunningTaskItem>.blockingTasks: List<RunningTaskItem>
    get() = filter { it.blocksTurn }

/** 是否存在阻塞当前回合的后台任务；只有常驻守护任务时返回 false。 */
val List<RunningTaskItem>.hasBlockingTasks: Boolean
    get() = any { it.blocksTurn }

private val MODEL_TIER_PREFIX_REGEX = Regex("^MODEL_TIER_", RegexOption.IGNORE_CASE)

/** 父会话通过 invoke_subagent 派发的一个子代理（网关 stream 的 `subagents`）。 */
@Serializable
data class SubagentItem(
    val conversationId: String = "",
    val typeName: String? = null,
    val role: String? = null,
    val prompt: String? = null,
    val modelTier: String? = null,
    val runtimeModel: String? = null,
    val stepIndex: Int? = null,
    /** "running" | "done" | "gone"；网关尚未补全时为 null。 */
    val status: String? = null,
    val waiting: Boolean? = null,
    val stepCount: Int? = null,
    val title: String? = null
) {
    val isRunning: Boolean get() = status == "running"
    val isWaiting: Boolean get() = waiting == true
    val isGone: Boolean get() = status == "gone"

    /** 列表里展示的名字：优先角色，其次类型，最后用会话 ID 前 8 位兜底。 */
    val displayName: String
        get() = role?.trim()?.takeIf { it.isNotEmpty() }
            ?: typeName?.trim()?.takeIf { it.isNotEmpty() }
            ?: conversationId.take(8)

    val statusText: String
        get() = when (status) {
            "running" -> "运行中".loc
            "gone" -> "已清理".loc
            "done" -> "已结束".loc
            else -> ""
        }

    /** 规范化请求档位（去掉 MODEL_TIER_ 前缀），便于详情页与实际落盘模型对照。 */
    val requestedTierDisplay: String?
        get() {
            val raw = modelTier?.trim()?.takeIf { it.isNotEmpty() } ?: return null
            val cleaned = raw
                .replace(MODEL_TIER_PREFIX_REGEX, "")
                .replace('_', ' ')
                .trim()
            return cleaned.takeIf { it.isNotEmpty() }?.lowercase()
        }

    /** 优先展示真实落盘模型（紧凑格式，如 `Hydrogen · Orch` / `Neon · High`），未落盘时回退请求档位。 */
    val modelBadgeText: String?
        get() {
            val rt = runtimeModel?.trim()?.takeIf { it.isNotEmpty() }
            if (rt != null) {
                val compact = ModelDefaults.formatFullNameToCompact(rt)
                    .replace("· Orchestrator", "· Orch")
                return compact.ifEmpty { rt }
            }
            val tier = requestedTierDisplay ?: return null
            return tier.split(' ').filter { it.isNotEmpty() }
                .joinToString(" ") { w -> w.replaceFirstChar { it.uppercase() } }
        }
}

enum class SubagentListCategory {
    RUNNING,
    FINISHED
}

const val SUBAGENT_INITIAL_PAGE_SIZE = 20
const val SUBAGENT_PAGE_STEP = 30

data class SubagentListPartition(
    val running: List<SubagentItem>,
    val finished: List<SubagentItem>
) {
    val defaultCategory: SubagentListCategory
        get() = if (running.isNotEmpty()) SubagentListCategory.RUNNING else SubagentListCategory.FINISHED

    fun itemsFor(category: SubagentListCategory): List<SubagentItem> = when (category) {
        SubagentListCategory.RUNNING -> running
        SubagentListCategory.FINISHED -> finished
    }
}

/**
 * Splits subagents into Running vs Finished, ordered newest-first (with waiting running agents
 * prioritized at the top) using a strict total order on (stepIndex ?: Int.MIN_VALUE, originalIndex).
 */
fun partitionSubagents(items: List<SubagentItem>): SubagentListPartition {
    if (items.isEmpty()) return SubagentListPartition(emptyList(), emptyList())
    val indexed = items.mapIndexed { idx, item -> idx to item }
    val newestFirst = Comparator<Pair<Int, SubagentItem>> { a, b ->
        val stepA = a.second.stepIndex ?: Int.MIN_VALUE
        val stepB = b.second.stepIndex ?: Int.MIN_VALUE
        if (stepA != stepB) stepB.compareTo(stepA) else b.first.compareTo(a.first)
    }
    val runningComparator = Comparator<Pair<Int, SubagentItem>> { a, b ->
        if (a.second.isWaiting != b.second.isWaiting) {
            if (a.second.isWaiting) -1 else 1
        } else {
            newestFirst.compare(a, b)
        }
    }
    val running = indexed.filter { it.second.isRunning }.sortedWith(runningComparator).map { it.second }
    val finished = indexed.filter { !it.second.isRunning }.sortedWith(newestFirst).map { it.second }
    return SubagentListPartition(running = running, finished = finished)
}

fun resolveSubagentCategory(
    current: SubagentListCategory,
    userSelected: Boolean,
    runningCount: Int,
    finishedCount: Int
): SubagentListCategory {
    if (!userSelected) {
        return if (runningCount > 0) SubagentListCategory.RUNNING else SubagentListCategory.FINISHED
    }
    return when (current) {
        SubagentListCategory.RUNNING ->
            if (runningCount == 0 && finishedCount > 0) SubagentListCategory.FINISHED else SubagentListCategory.RUNNING
        SubagentListCategory.FINISHED ->
            if (finishedCount == 0 && runningCount > 0) SubagentListCategory.RUNNING else SubagentListCategory.FINISHED
    }
}

fun nextSubagentVisibleLimit(current: Int, total: Int): Int =
    (maxOf(SUBAGENT_INITIAL_PAGE_SIZE, current) + SUBAGENT_PAGE_STEP).coerceAtMost(total)

@Serializable
data class TurnOutlineItem(
    val turnIndex: Int = 1,
    val firstMessageId: String = "",
    val messageOffset: Int = 0,
    val messageCount: Int = 0,
    val startStepIndex: Int? = null,
    val endStepIndex: Int? = null,
    val promptSummary: String = "",
    val totalTools: Int = 0,
    val artifacts: List<ArtifactItem>? = null,
    val hasError: Boolean = false,
    val modelName: String? = null,
    val timestamp: String? = null,
    val isVoiceTurn: Boolean = false,
    val isScheduledTask: Boolean = false
)

@Serializable
data class StreamUpdatePayload(
    val type: String = "update", // "init", "update", "noop", "retry", "progress", "error"
    val rev: Long = 0L,
    val cascadeId: String = "",
    val title: String? = null,
    val status: String = "",
    val hasError: Boolean = false,
    val errorMessage: String? = null,
    val duration: String? = null,
    val totalSteps: Int = 0,
    val totalTools: Int = 0,
    val totalMessages: Int = 0,
    val hasMore: Boolean = false,
    val nextOffset: Int = 0,
    val workspaceUri: String? = null,
    val messages: List<GatewayMessageItem>? = null,
    val turnOutline: List<TurnOutlineItem>? = null,
    val queuedMessages: List<QueuedMessageItem>? = null,
    val scheduledMessages: List<ScheduledPromptItem>? = null,
    val queueMode: String? = null,
    val managedQueueEnabled: Boolean? = null,
    val deliveryStrategy: String? = null,
    val runningTasks: List<RunningTaskItem>? = null,
    val subagents: List<SubagentItem>? = null,
    val hasRunningSubagents: Boolean = false,
    /** 非空说明该会话本身是子代理。 */
    val parentConversationId: String? = null,
    val subagentRole: String? = null,
    val subagentModel: String? = null,
    val isFullSnapshot: Boolean = false,
    val cascadeConfigRaw: String? = null,
    val canProceed: Boolean = false,
    val proceedArtifactUri: String? = null,
    val pendingInteraction: PendingInteraction? = null,
    val activeModel: String? = null,
    /** 完整展示名，如 "Gemini 3.8 Flash (High)"。 */
    val activeModelName: String? = null,
    val modelDisplayName: String? = null,
    /** 桌面端 Antigravity 客户端当前选中的模型。 */
    val desktopActiveModel: String? = null,
    val desktopActiveModelName: String? = null,
    /** 会话发起时间（ISO-8601）。 */
    val startedAt: String? = null,
    /** delta=1 增量帧：messages 仅含新增/变化项，messageIds 为当前窗口完整有序 ID（见 StreamDeltaReassembler）。 */
    val delta: Boolean = false,
    val messageIds: List<String>? = null,
    val swarm: SwarmBrief? = null,
    val guestShare: GuestShareState? = null,
    val contextMeter: ContextMeterItem? = null,
    val suggestedResponses: List<String>? = null,
    val suggestedResponseSource: String? = null,
    val activeFocus: String? = null,
    val activeFocusStartedAt: String? = null,
    val activePlan: StepPlanItem? = null,
    val branchOrigin: SideQuestionOrigin? = null,
    val sideQuestions: List<SideQuestionCardItem>? = null,
    val ciRuns: List<CIRunItem>? = null,
    val isScheduledTask: Boolean = false,
    val progressStage: String? = null,
    val progressPercent: Int? = null,
    val loadedSteps: Int? = null,
    val expectedSteps: Int? = null,
    val bytesLoaded: Long? = null,
    val attentionDismissed: Boolean = false,
    val errorDismissed: Boolean = false,
    val interactionDismissed: Boolean = false,
    val proceedDismissed: Boolean = false,
    val attentionRev: Long = 0L,
    val historyEpoch: String? = null,
    val incremental: Boolean = false,
    val deltaFromOffset: Int = 0,
    val truncated: Boolean = false
)

@Serializable
data class RevertDiffLine(
    val text: String = "",
    val type: String = "UNCHANGED" // "INSERT", "DELETE", "UNCHANGED"
)

@Serializable
data class RevertPreviewFile(
    val fileUri: String = "",
    val fileName: String = "",
    val actionType: String = "MODIFY", // "MODIFY", "CREATE", "DELETE"
    val additions: Int = 0,
    val deletions: Int = 0,
    val diffLines: List<RevertDiffLine> = emptyList()
)

@Serializable
data class RevertPreviewResponse(
    val cascadeId: String = "",
    val stepIndex: Int = 0,
    val targetStepIndex: Int = 0,
    val files: List<RevertPreviewFile> = emptyList(),
    val hasCodeChanges: Boolean = false
)

@Serializable
data class RevertPreviewRequest(
    val cascadeId: String = "",
    val stepIndex: Int = 0
)

@Serializable
data class RevertExecuteRequest(
    val cascadeId: String = "",
    val stepIndex: Int = 0,
    val conversationOnly: Boolean = false
)

