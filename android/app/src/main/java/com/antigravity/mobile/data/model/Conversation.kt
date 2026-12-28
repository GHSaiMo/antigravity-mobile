package com.antigravity.mobile.data.model

import com.antigravity.mobile.ui.util.loc
import kotlinx.serialization.KSerializer
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.Transient
import kotlinx.serialization.builtins.MapSerializer
import kotlinx.serialization.builtins.nullable
import kotlinx.serialization.builtins.serializer
import kotlinx.serialization.descriptors.SerialDescriptor
import kotlinx.serialization.descriptors.buildClassSerialDescriptor
import kotlinx.serialization.encoding.Decoder
import kotlinx.serialization.encoding.Encoder
import kotlinx.serialization.json.JsonDecoder
import kotlinx.serialization.json.JsonEncoder
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonObject
import java.text.SimpleDateFormat
import java.time.Instant
import java.time.LocalDate
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.*

@Serializable
data class WorkspaceItem(
    @SerialName("workspaceFolderAbsoluteUri") val workspaceFolderAbsoluteUri: String? = null
)

@Serializable
data class Annotations(
    val title: String? = null,
    val lastUserViewTime: String? = null,
    val markedAsUnread: Boolean? = null,
    val archived: Boolean? = null,
    val pinned: Boolean? = null,
    val starred: Boolean? = null,
    val muted: Boolean? = null,
    val projectId: String? = null
)

@Serializable
data class TrajectoryMetadata(
    val workspaceUris: List<String>? = null,
    val projectId: String? = null,
    val createdAt: String? = null,
    val parentConversationId: String? = null,
    val rootConversationId: String? = null,
    val nestingDepth: Int? = null,
    val isBattleModeFork: Boolean? = null
)

@Serializable
data class TrajectorySummary(
    val summary: String? = null,
    val stepCount: Int? = null,
    val lastModifiedTime: String? = null,
    val lastUserInputTime: String? = null,
    val createdTime: String? = null,
    val trajectoryId: String? = null,
    val status: String? = null,
    val workspaces: List<WorkspaceItem>? = null,
    val annotations: Annotations? = null,
    val trajectoryMetadata: TrajectoryMetadata? = null,
    val needsInput: Boolean? = null,
    val hasError: Boolean? = null,
    val errorMessage: String? = null,
    val latestExecutorTerminationReason: String? = null,
    val attentionDismissed: Boolean? = null,
    val errorDismissed: Boolean? = null,
    val interactionDismissed: Boolean? = null,
    val proceedDismissed: Boolean? = null,
    val parentConversationId: String? = null,
    val nestingDepth: Int? = null,
    val hasRunningTasks: Boolean? = null,
    val runningTaskCount: Int? = null,
    val hasRunningSubagents: Boolean? = null,
    val hasSwarm: Boolean? = null,
    val swarmWorkingCount: Int? = null,
    val swarmTotalMembers: Int? = null,
    val notFullyIdle: Boolean? = null,
    val backgroundTaskCount: Int? = null,
    /** Official project display name (alias or project.name) resolved by the gateway. */
    val workspaceName: String? = null,
    val isScheduledTask: Boolean? = null,
    val currentBranch: String? = null,
    val pullRequest: GitPullRequestItem? = null,
    val isSideQuestion: Boolean? = null,
    val branchParentId: String? = null,
    val branchParentTitle: String? = null,
    val forkStepIndex: Int? = null,
    // Canonical gateway-computed single-source state fields
    val resolvedStatus: String? = null,
    val actionKind: String? = null,
    val isWorking: Boolean? = null,
    val isUnread: Boolean? = null,
    val triageBucket: String? = null,
    val activeTier: Int? = null,
    val queuedCount: Int? = null,
    val scheduledCount: Int? = null,
    val scheduledNextAtMs: Long? = null,
    val scheduledErrorCount: Int? = null,
    val scheduledErrorKind: String? = null,
    val scheduledErrorMessage: String? = null,
    val cloud: Boolean? = null,
    val remoteControlHost: String? = null,
    val repoName: String? = null,
    val environmentKind: String? = null,
    val environmentName: String? = null
) {
    val isSubagent: Boolean
        get() {
            if (isSideQuestion == true) return false
            if (!parentConversationId.isNullOrBlank() || (nestingDepth ?: 0) > 0) return true
            val meta = trajectoryMetadata ?: return false
            if (!meta.parentConversationId.isNullOrBlank()) return true
            if (meta.isBattleModeFork == true) return true
            if ((meta.nestingDepth ?: 0) > 0) return true
            return false
        }
}

/**
 * Fault-tolerant per-item serializer for [GetAllCascadeTrajectoriesResponse]: a single malformed
 * or schema-drifted trajectory summary is skipped instead of failing the whole conversation list.
 */
object GetAllCascadeTrajectoriesResponseSerializer : KSerializer<GetAllCascadeTrajectoriesResponse> {
    private val mapSerializer = MapSerializer(String.serializer(), TrajectorySummary.serializer())

    override val descriptor: SerialDescriptor = buildClassSerialDescriptor(
        "com.antigravity.mobile.data.model.GetAllCascadeTrajectoriesResponse"
    ) {
        element("trajectorySummaries", mapSerializer.nullable.descriptor, isOptional = true)
    }

    override fun deserialize(decoder: Decoder): GetAllCascadeTrajectoriesResponse {
        if (decoder is JsonDecoder) {
            val root = decoder.decodeJsonElement()
            if (root !is JsonObject) {
                return GetAllCascadeTrajectoriesResponse(null)
            }
            val summariesEl = root["trajectorySummaries"]
            if (summariesEl == null || summariesEl is JsonNull || summariesEl !is JsonObject) {
                return GetAllCascadeTrajectoriesResponse(null)
            }
            val parsed = LinkedHashMap<String, TrajectorySummary>(summariesEl.size)
            var skippedCount = 0
            for ((cid, itemEl) in summariesEl) {
                try {
                    parsed[cid] = decoder.json.decodeFromJsonElement(TrajectorySummary.serializer(), itemEl)
                } catch (e: Exception) {
                    skippedCount++
                    runCatching {
                        android.util.Log.w(
                            "ConversationDecode",
                            "Skipped malformed summary for $cid: ${e.message}"
                        )
                    }
                }
            }
            if (skippedCount > 0) {
                runCatching {
                    android.util.Log.w(
                        "ConversationDecode",
                        "Decoded ${parsed.size} summaries, skipped $skippedCount malformed item(s)"
                    )
                }
            }
            return GetAllCascadeTrajectoriesResponse(parsed)
        }
        val map = decoder.decodeSerializableValue(mapSerializer.nullable)
        return GetAllCascadeTrajectoriesResponse(map)
    }

    override fun serialize(encoder: Encoder, value: GetAllCascadeTrajectoriesResponse) {
        if (encoder is JsonEncoder) {
            val jsonObj = buildJsonObject {
                value.trajectorySummaries?.let { summaries ->
                    put(
                        "trajectorySummaries",
                        encoder.json.encodeToJsonElement(mapSerializer, summaries)
                    )
                }
            }
            encoder.encodeJsonElement(jsonObj)
            return
        }
        encoder.encodeSerializableValue(mapSerializer.nullable, value.trajectorySummaries)
    }
}

@Serializable(with = GetAllCascadeTrajectoriesResponseSerializer::class)
data class GetAllCascadeTrajectoriesResponse(
    val trajectorySummaries: Map<String, TrajectorySummary>? = null,
    val archivedCount: Int? = null
)

@Serializable
data class ArchivedConversationsPageResponse(
    val trajectorySummaries: Map<String, TrajectorySummary>? = null,
    val orderedIds: List<String>? = null,
    val total: Int = 0,
    val offset: Int = 0,
    val limit: Int = 50,
    val hasMore: Boolean = false,
    val nextOffset: Int = 0
)

enum class ConversationStatus(val raw: String) {
    RUNNING("RUNNING"),
    ACTION("ACTION"),
    ERROR("ERROR"),
    CANCELLED("CANCELLED"),
    IDLE("IDLE"),
    UNKNOWN("UNKNOWN");

    val isRunning: Boolean get() = this == RUNNING
    val needsAction: Boolean get() = this == ACTION
    val isError: Boolean get() = this == ERROR
    val isCancelled: Boolean get() = this == CANCELLED
}

@Serializable
data class ConversationItem(
    val id: String,
    val title: String,
    val status: ConversationStatus = ConversationStatus.UNKNOWN,
    val stepCount: Int = 0,
    val workspaceName: String = "Chat",
    val isScheduledTask: Boolean = false,
    val lastModifiedTime: String? = null,
    val lastUserInputTime: String? = null,
    val createdTime: String? = null,
    val isSubagent: Boolean = false,
    val isUnread: Boolean = false,
    val draftProject: ProjectItem? = null,
    val parentConversationId: String? = null,
    val nestingDepth: Int = 0,
    val isPinned: Boolean = false,
    val isArchived: Boolean = false,
    val isStarred: Boolean = false,
    val isMuted: Boolean = false,
    val hasRunningTasks: Boolean = false,
    val hasRunningSubagents: Boolean = false,
    val hasSwarm: Boolean = false,
    val swarmWorkingCount: Int = 0,
    val swarmTotalMembers: Int = 0,
    val currentBranch: String? = null,
    val pullRequest: GitPullRequestItem? = null,
    val isSideQuestion: Boolean = false,
    val branchParentId: String? = null,
    val branchParentTitle: String? = null,
    val forkStepIndex: Int? = null,
    val projectId: String? = null,
    val workspaceUri: String? = null,
    val attentionDismissed: Boolean = false,
    val errorDismissed: Boolean = false,
    val interactionDismissed: Boolean = false,
    val proceedDismissed: Boolean = false,
    val actionKind: String? = null,
    val queuedCount: Int = 0,
    val scheduledCount: Int = 0,
    val scheduledNextAtMs: Long? = null,
    val scheduledErrorCount: Int = 0,
    val scheduledErrorKind: String? = null,
    val scheduledErrorMessage: String? = null,
    val isCloud: Boolean = false,
    val remoteControlHost: String? = null,
    val repoName: String? = null,
    val environmentKind: String? = null,
    val environmentName: String? = null
) {
    data class GroupingBucket(
        val id: String,
        val title: String,
        val sortRank: Int
    )

    val resolvedRepoName: String?
        get() {
            repoName?.trim()?.takeIf { it.isNotEmpty() }?.let { return it }
            val rawUri = workspaceUri?.trim()?.takeIf { it.isNotEmpty() } ?: return null
            val path = runCatching { java.net.URI(rawUri).path }.getOrNull()?.takeIf { it.isNotBlank() }
                ?: rawUri.removePrefix("file://")
            val trimmedPath = path.trim('/')
            if (trimmedPath.isEmpty()) return null
            if (trimmedPath.startsWith("home/antigravity") || trimmedPath.startsWith("tmp/") || trimmedPath == "tmp") {
                return null
            }
            val segments = trimmedPath.split('/').filter { it.isNotEmpty() }
            val last = segments.lastOrNull()?.takeIf { it.isNotEmpty() } ?: return null
            if (segments.size >= 2) {
                val parent = segments[segments.size - 2]
                if (parent.endsWith("_worktrees") && parent.length > "_worktrees".length) {
                    return parent.removeSuffix("_worktrees")
                }
            }
            return last
        }

    val resolvedRepoBucket: GroupingBucket
        get() {
            val repo = resolvedRepoName
            return if (repo != null) {
                GroupingBucket(id = "repo:${repo.lowercase(Locale.ROOT)}", title = repo, sortRank = 0)
            } else {
                GroupingBucket(id = "repo:__none__", title = "无关联仓库".loc, sortRank = 1)
            }
        }

    val resolvedEnvironmentBucket: GroupingBucket
        get() {
            val kind = environmentKind?.trim()?.lowercase(Locale.ROOT).orEmpty()
            val explicit = environmentName?.trim()?.takeIf { it.isNotEmpty() }
            if (kind.isNotEmpty()) {
                return when (kind) {
                    "local" -> GroupingBucket(
                        id = "env:local",
                        title = if (explicit == null || explicit.equals("local", ignoreCase = true)) "本地".loc else explicit,
                        sortRank = 0
                    )
                    "worktree" -> GroupingBucket(
                        id = "env:worktree",
                        title = if (explicit == null || explicit.equals("worktree", ignoreCase = true)) "Worktree" else explicit,
                        sortRank = 1
                    )
                    "cloud" -> GroupingBucket(
                        id = "env:cloud",
                        title = if (explicit == null || explicit.equals("cloud", ignoreCase = true)) "云端".loc else explicit,
                        sortRank = 2
                    )
                    "remote" -> {
                        val label = explicit ?: "远程".loc
                        GroupingBucket(id = "env:remote:${label.lowercase(Locale.ROOT)}", title = label, sortRank = 3)
                    }
                    "remote_control" -> {
                        val label = explicit ?: normalizedRemoteControlHost ?: "远程".loc
                        GroupingBucket(id = "env:remote_control:${label.lowercase(Locale.ROOT)}", title = label, sortRank = 4)
                    }
                    else -> {
                        val label = explicit ?: kind
                        GroupingBucket(id = "env:$kind", title = label, sortRank = 5)
                    }
                }
            }
            normalizedRemoteControlHost?.let { host ->
                return GroupingBucket(id = "env:remote_control:${host.lowercase(Locale.ROOT)}", title = host, sortRank = 4)
            }
            if (isCloud) {
                return GroupingBucket(id = "env:cloud", title = "云端".loc, sortRank = 2)
            }
            val uriLower = workspaceUri?.lowercase(Locale.ROOT).orEmpty()
            if (uriLower.contains("_worktrees/") || uriLower.contains("/worktrees/")) {
                return GroupingBucket(id = "env:worktree", title = "Worktree", sortRank = 1)
            }
            return GroupingBucket(id = "env:local", title = "本地".loc, sortRank = 0)
        }

    val resolvedStatusBucket: GroupingBucket
        get() = when {
            status.needsAction -> GroupingBucket(id = "status:action", title = "待处理".loc, sortRank = 0)
            isWorking -> GroupingBucket(id = "status:running", title = "运行中".loc, sortRank = 1)
            status.isError -> GroupingBucket(id = "status:error", title = "异常".loc, sortRank = 2)
            isUnread -> GroupingBucket(id = "status:unread", title = "未读".loc, sortRank = 3)
            status.isCancelled -> GroupingBucket(id = "status:cancelled", title = "已取消".loc, sortRank = 4)
            else -> GroupingBucket(id = "status:completed", title = "已完成".loc, sortRank = 5)
        }
    val displayTitle: String
        get() = title.ifBlank { "未命名会话".loc }

    @Transient
    val lastModifiedEpochMs: Long = parseIsoDate(lastModifiedTime)

    @Transient
    val lastUserInputEpochMs: Long = parseIsoDate(lastUserInputTime).takeIf { it > 0L } ?: lastModifiedEpochMs

    @Transient
    val createdAtEpochMs: Long = parseIsoDate(createdTime).takeIf { it > 0L } ?: lastModifiedEpochMs

    /** Normalized branch label for G4 badge: trimmed, non-blank, and never detached `"HEAD"`. */
    val normalizedBranchName: String?
        get() {
            val raw = currentBranch?.trim() ?: return null
            if (raw.isEmpty() || raw == "HEAD") return null
            return raw
        }

    /** Trimmed Remote Control peer machine display name (e.g. "Googlebook"), or null for local sessions. */
    val normalizedRemoteControlHost: String?
        get() = remoteControlHost?.trim()?.takeIf { it.isNotEmpty() }

    /** Stable workspace folder identifier matching Desktop/Web/iOS (`chat`, `project:<id>`, `folder:<uri>`, `name:<ws>`). */
    val manualFolderId: String
        get() {
            val pid = projectId?.trim()?.takeIf { it.isNotEmpty() }
                ?: draftProject?.rawId?.trim()?.takeIf { it.isNotEmpty() }
            if (pid != null) {
                return if (pid == "outside-of-project") MANUAL_CHAT_FOLDER_ID else "project:$pid"
            }
            val uri = workspaceUri?.trim()?.takeIf { it.isNotEmpty() }
                ?: draftProject?.uri?.trim()?.takeIf { it.isNotEmpty() }
            if (uri != null) {
                return "folder:$uri"
            }
            return if (isPureChat) MANUAL_CHAT_FOLDER_ID else "name:$workspaceName"
        }

    val createdTimeDisplayString: String
        get() {
            val ms = createdAtEpochMs
            if (ms <= 0L) return ""
            return try {
                val zone = ZoneId.systemDefault()
                val zdt = Instant.ofEpochMilli(ms).atZone(zone)
                val today = LocalDate.now(zone)
                when {
                    zdt.toLocalDate() == today -> zdt.format(TIME_ONLY_FMT)
                    zdt.year == today.year -> zdt.format(MONTH_DAY_FMT)
                    else -> zdt.format(YEAR_MONTH_DAY_FMT)
                }
            } catch (_: Exception) {
                ""
            }
        }

    val relativeTimeString: String
        get() {
            val timeMs = lastModifiedEpochMs
            if (timeMs <= 0L) return ""
            val diffMs = System.currentTimeMillis() - timeMs
            if (diffMs < 0) return "刚刚".loc
            val diffSec = diffMs / 1000
            return when {
                diffSec < 60 -> "刚刚".loc
                diffSec < 3600 -> "${diffSec / 60}分钟前".loc
                diffSec < 86400 -> "${diffSec / 3600}小时前".loc
                else -> "${diffSec / 86400}天前".loc
            }
        }

    val isPureChat: Boolean
        get() = workspaceName == "Chat" || workspaceName.isEmpty() || draftProject?.isPureChat == true

    val workspaceFolderId: String
        get() = if (isPureChat) "__chat__" else "ws:${workspaceName.trim()}"

    val isWorking: Boolean
        get() = status.isRunning || hasRunningTasks || hasRunningSubagents || swarmWorkingCount > 0

    val isSwarmWorking: Boolean
        get() = hasSwarm && (swarmWorkingCount > 0 || status.isRunning)

    val activeTier: Int
        get() = when {
            isArchived || isSubagent -> -1
            status.needsAction -> 0
            isWorking -> 1
            status.isError -> 2
            !isSideQuestion && isUnread -> 3
            queuedCount > 0 -> 4
            else -> -1
        }

    val isDraft: Boolean
        get() = id.startsWith("local_draft_") || id.startsWith("draft_") || draftProject != null

    /** Preserves ordering/grouping metadata when incremental deltas omit optional fields. */
    fun withFallbackOrderingMetadata(previous: ConversationItem?): ConversationItem {
        if (previous == null) return this
        val resolvedCreated = createdTime?.takeIf { it.isNotBlank() } ?: previous.createdTime
        val resolvedProject = projectId?.takeIf { it.isNotBlank() } ?: previous.projectId
        val resolvedUri = workspaceUri?.takeIf { it.isNotBlank() } ?: previous.workspaceUri
        val resolvedRemoteHost = remoteControlHost?.takeIf { it.isNotBlank() } ?: previous.remoteControlHost
        val resolvedRepo = repoName?.takeIf { it.isNotBlank() } ?: previous.repoName
        val resolvedEnvKind = environmentKind?.takeIf { it.isNotBlank() } ?: previous.environmentKind
        val resolvedEnvName = environmentName?.takeIf { it.isNotBlank() } ?: previous.environmentName
        if (resolvedCreated == createdTime && resolvedProject == projectId && resolvedUri == workspaceUri &&
            resolvedRemoteHost == remoteControlHost && resolvedRepo == repoName &&
            resolvedEnvKind == environmentKind && resolvedEnvName == environmentName
        ) {
            return this
        }
        return copy(
            createdTime = resolvedCreated,
            projectId = resolvedProject,
            workspaceUri = resolvedUri,
            remoteControlHost = resolvedRemoteHost,
            repoName = resolvedRepo,
            environmentKind = resolvedEnvKind,
            environmentName = resolvedEnvName
        )
    }

    companion object {
        const val MANUAL_CHAT_FOLDER_ID = "chat"
        const val UNREAD_COLD_START_WINDOW_MS = 14L * 24L * 3600L * 1000L
        private const val EXECUTOR_TERMINATION_REASON_ERROR = "EXECUTOR_TERMINATION_REASON_ERROR"

        private val TIME_ONLY_FMT: DateTimeFormatter = DateTimeFormatter.ofPattern("HH:mm", Locale.US)
        private val MONTH_DAY_FMT: DateTimeFormatter = DateTimeFormatter.ofPattern("M/d", Locale.US)
        private val YEAR_MONTH_DAY_FMT: DateTimeFormatter = DateTimeFormatter.ofPattern("yyyy/M/d", Locale.US)

        fun sanitizeTitle(raw: String): String {
            val stripped = if (raw.contains('<')) raw.replace(Regex("<[^>]+>"), "").trim() else raw.trim()
            val firstLine = stripped.lines().firstOrNull { it.isNotBlank() }?.trim() ?: ""
            if (firstLine.isEmpty()) return "未命名会话".loc
            return if (firstLine.length > 36) firstLine.take(36) + "..." else firstLine
        }

        fun fromSummary(
            id: String,
            summary: TrajectorySummary,
            localTitle: String? = null,
            localViewTime: Long = 0,
            isPinned: Boolean = summary.annotations?.pinned == true
        ): ConversationItem {
            val annotationTitle = summary.annotations?.title
            val summaryText = summary.summary
            val resolvedTitle = when {
                !annotationTitle.isNullOrBlank() && annotationTitle != "未命名会话".loc ->
                    sanitizeTitle(annotationTitle)
                !summaryText.isNullOrBlank() && summaryText != "未命名会话".loc ->
                    sanitizeTitle(summaryText)
                !localTitle.isNullOrBlank() && localTitle != "未命名会话".loc ->
                    sanitizeTitle(localTitle)
                else -> "未命名会话".loc
            }

            val hasRunningTasks = summary.hasRunningTasks == true ||
                (summary.runningTaskCount ?: 0) > 0 ||
                (summary.backgroundTaskCount ?: 0) > 0 ||
                summary.notFullyIdle == true
            val hasRunningSubagents = summary.hasRunningSubagents == true
            val hasSwarm = summary.hasSwarm == true
            val swarmWorkingCount = (summary.swarmWorkingCount ?: 0).coerceAtLeast(0)
            val swarmTotalMembers = (summary.swarmTotalMembers ?: 0).coerceAtLeast(0)

            val terminationIsError = summary.latestExecutorTerminationReason
                ?.trim()
                ?.equals(EXECUTOR_TERMINATION_REASON_ERROR, ignoreCase = true) == true
            val errDismissed = summary.errorDismissed == true
            val interDismissed = summary.interactionDismissed == true
            val procDismissed = summary.proceedDismissed == true
            val anyDismissed = summary.attentionDismissed == true || errDismissed || interDismissed || procDismissed

            val hasScheduledError = (summary.scheduledErrorCount ?: 0) > 0
            val rawUpper = summary.status?.trim()?.uppercase(Locale.US).orEmpty()
            val resolvedUpper = summary.resolvedStatus?.trim()?.uppercase(Locale.US).orEmpty()
            val status = when {
                resolvedUpper == "ACTION" -> ConversationStatus.ACTION
                resolvedUpper == "RUNNING" -> ConversationStatus.RUNNING
                resolvedUpper == "ERROR" -> ConversationStatus.ERROR
                resolvedUpper == "CANCELLED" -> ConversationStatus.CANCELLED
                resolvedUpper == "IDLE" -> ConversationStatus.IDLE
                summary.needsInput == true || rawUpper.contains("WAITING") -> ConversationStatus.ACTION
                rawUpper == "CASCADE_RUN_STATUS_RUNNING" || rawUpper == "RUNNING" || hasRunningTasks || hasRunningSubagents || swarmWorkingCount > 0 -> ConversationStatus.RUNNING
                hasScheduledError || (!errDismissed && (summary.hasError == true || rawUpper == "CASCADE_RUN_STATUS_ERROR" || rawUpper == "ERROR" || rawUpper == "CASCADE_RUN_STATUS_FAILED" || terminationIsError)) -> ConversationStatus.ERROR
                rawUpper == "CASCADE_RUN_STATUS_CANCELED" || rawUpper == "CASCADE_RUN_STATUS_CANCELLED" || rawUpper == "CANCELED" || rawUpper == "CANCELLED" -> ConversationStatus.CANCELLED
                rawUpper == "CASCADE_RUN_STATUS_IDLE" || rawUpper == "IDLE" || rawUpper == "CASCADE_RUN_STATUS_DONE" || rawUpper == "CASCADE_RUN_STATUS_COMPLETED" || errDismissed -> ConversationStatus.IDLE
                else -> ConversationStatus.UNKNOWN
            }

            val stepCount = summary.stepCount ?: 0

            val wsUri = summary.trajectoryMetadata?.workspaceUris?.firstOrNull()
                ?: summary.workspaces?.firstOrNull()?.workspaceFolderAbsoluteUri
                ?: ""

            // Prefer the gateway-resolved official project name / alias, then fall back to the folder name.
            val explicitWsName = summary.workspaceName?.trim().orEmpty()
            val workspaceName = when {
                explicitWsName.isNotEmpty() -> explicitWsName
                wsUri.isNotBlank() -> wsUri.trimEnd('/').substringAfterLast('/').ifBlank { "Chat" }
                else -> "Chat"
            }

            val resolvedTime = summary.lastModifiedTime?.takeIf { it.isNotBlank() }
                ?: summary.annotations?.lastUserViewTime?.takeIf { it.isNotBlank() }
                ?: summary.trajectoryMetadata?.createdAt?.takeIf { it.isNotBlank() }

            val resolvedLastUserInputTime = summary.lastUserInputTime?.takeIf { it.isNotBlank() }

            val resolvedCreatedTime = summary.createdTime?.takeIf { it.isNotBlank() }
                ?: summary.trajectoryMetadata?.createdAt?.takeIf { it.isNotBlank() }

            val isSideQ = summary.isSideQuestion == true
            val effectiveArchived = !isSideQ && summary.annotations?.archived == true
            val effectivePinned = !isSideQ && isPinned

            // Canonical unread calculation (14-day cold-start guard + local viewTime merge).
            // Side questions never display unread state (aligned with Antigravity Desktop semantics).
            val isWorkingResolved = summary.isWorking == true || status == ConversationStatus.RUNNING || hasRunningTasks || hasRunningSubagents || swarmWorkingCount > 0
            var unread = false
            if (!isSideQ && status != ConversationStatus.RUNNING && status != ConversationStatus.ACTION && status != ConversationStatus.ERROR && !isWorkingResolved && !effectiveArchived && !summary.isSubagent) {
                val explicitUnread = summary.annotations?.markedAsUnread == true
                if (explicitUnread) {
                    unread = true
                } else {
                    val modDate = resolvedTime?.let { parseIsoDate(it) } ?: 0L
                    val serverViewDate = summary.annotations?.lastUserViewTime?.let { parseIsoDate(it) } ?: 0L
                    val effectiveDate = maxOf(serverViewDate, localViewTime)
                    if (localViewTime > 0L && modDate > 0L && localViewTime >= modDate) {
                        unread = false
                    } else if (summary.isUnread != null) {
                        unread = summary.isUnread
                    } else if (modDate > 0L) {
                        if (effectiveDate > 0L) {
                            unread = modDate > effectiveDate
                        } else if (stepCount > 0) {
                            unread = (System.currentTimeMillis() - modDate) <= UNREAD_COLD_START_WINDOW_MS
                        }
                    }
                }
            }

            val parentId = summary.parentConversationId ?: summary.trajectoryMetadata?.parentConversationId
            val depth = summary.nestingDepth ?: summary.trajectoryMetadata?.nestingDepth ?: 0
            val projectId = summary.annotations?.projectId?.trim()?.takeIf { it.isNotEmpty() }
                ?: summary.trajectoryMetadata?.projectId?.trim()?.takeIf { it.isNotEmpty() }
            val normalizedWsUri = wsUri.trim().takeIf { it.isNotEmpty() }

            return ConversationItem(
                id = id,
                title = resolvedTitle,
                status = status,
                stepCount = stepCount,
                workspaceName = workspaceName,
                isScheduledTask = summary.isScheduledTask == true,
                lastModifiedTime = resolvedTime,
                lastUserInputTime = resolvedLastUserInputTime,
                createdTime = resolvedCreatedTime,
                isSubagent = summary.isSubagent,
                isUnread = unread,
                parentConversationId = parentId,
                nestingDepth = depth,
                isPinned = effectivePinned,
                isArchived = effectiveArchived,
                isStarred = summary.annotations?.starred == true,
                isMuted = !isSideQ && summary.annotations?.muted == true,
                hasRunningTasks = hasRunningTasks,
                hasRunningSubagents = hasRunningSubagents,
                hasSwarm = hasSwarm,
                swarmWorkingCount = swarmWorkingCount,
                swarmTotalMembers = swarmTotalMembers,
                currentBranch = summary.currentBranch,
                pullRequest = summary.pullRequest,
                isSideQuestion = isSideQ,
                branchParentId = summary.branchParentId,
                branchParentTitle = summary.branchParentTitle,
                forkStepIndex = summary.forkStepIndex,
                projectId = projectId,
                workspaceUri = normalizedWsUri,
                attentionDismissed = anyDismissed,
                errorDismissed = errDismissed,
                interactionDismissed = interDismissed,
                proceedDismissed = procDismissed,
                actionKind = summary.actionKind?.trim()?.takeIf { it.isNotEmpty() },
                queuedCount = (summary.queuedCount ?: 0).coerceAtLeast(0),
                scheduledCount = (summary.scheduledCount ?: 0).coerceAtLeast(0),
                scheduledNextAtMs = summary.scheduledNextAtMs?.takeIf { it > 0L },
                scheduledErrorCount = (summary.scheduledErrorCount ?: 0).coerceAtLeast(0),
                scheduledErrorKind = summary.scheduledErrorKind?.trim()?.takeIf { it.isNotEmpty() },
                scheduledErrorMessage = summary.scheduledErrorMessage?.trim()?.takeIf { it.isNotEmpty() },
                isCloud = summary.cloud == true,
                remoteControlHost = summary.remoteControlHost?.trim()?.takeIf { it.isNotEmpty() },
                repoName = summary.repoName?.trim()?.takeIf { it.isNotEmpty() },
                environmentKind = summary.environmentKind?.trim()?.takeIf { it.isNotEmpty() },
                environmentName = summary.environmentName?.trim()?.takeIf { it.isNotEmpty() }
            )
        }

        /**
         * Fast-path pure-ASCII RFC3339 UTC parser (`YYYY-MM-DDTHH:MM:SS[.fffffffff]Z`),
         * avoiding java.time / SimpleDateFormat overhead across 2,000+ conversation summaries.
         */
        fun parseRfc3339MillisFast(input: String): Long? {
            val n = input.length
            if (n < 20) return null
            if (input[4] != '-' || input[7] != '-') return null
            val sep = input[10]
            if (sep != 'T' && sep != 't') return null
            if (input[13] != ':' || input[16] != ':') return null
            val tail = input[n - 1]
            if (tail != 'Z' && tail != 'z') return null

            fun digit(idx: Int): Int {
                val d = input[idx].code - '0'.code
                return if (d in 0..9) d else -1
            }

            val y0 = digit(0); val y1 = digit(1); val y2 = digit(2); val y3 = digit(3)
            val m0 = digit(5); val m1 = digit(6)
            val d0 = digit(8); val d1 = digit(9)
            val h0 = digit(11); val h1 = digit(12)
            val min0 = digit(14); val min1 = digit(15)
            val s0 = digit(17); val s1 = digit(18)
            if ((y0 or y1 or y2 or y3 or m0 or m1 or d0 or d1 or h0 or h1 or min0 or min1 or s0 or s1) < 0) {
                return null
            }

            val year = y0 * 1000 + y1 * 100 + y2 * 10 + y3
            val month = m0 * 10 + m1
            val day = d0 * 10 + d1
            val hour = h0 * 10 + h1
            val minute = min0 * 10 + min1
            val second = s0 * 10 + s1
            if (month !in 1..12 || day !in 1..31 || hour !in 0..23 || minute !in 0..59 || second !in 0..60) {
                return null
            }

            var fracMillis = 0L
            if (n > 20) {
                if (input[19] != '.') return null
                val end = n - 1
                if (20 >= end) return null
                var weight = 100L
                var i = 20
                while (i < end) {
                    val d = digit(i)
                    if (d < 0) return null
                    if (weight > 0L) {
                        fracMillis += d * weight
                        weight /= 10L
                    }
                    i++
                }
            }

            // Howard Hinnant days-from-civil algorithm (exact Gregorian days since 1970-01-01).
            val yAdj = year.toLong() - if (month <= 2) 1L else 0L
            val era = (if (yAdj >= 0L) yAdj else yAdj - 399L) / 400L
            val yoe = yAdj - era * 400L
            val doy = (153L * (month + if (month > 2) -3 else 9) + 2L) / 5L + day - 1L
            val doe = yoe * 365L + yoe / 4L - yoe / 100L + doy
            val daysSinceEpoch = era * 146097L + doe - 719468L
            val unixSeconds = daysSinceEpoch * 86400L + hour * 3600L + minute * 60L + second
            return unixSeconds * 1000L + fracMillis
        }

        fun parseIsoDate(isoString: String?): Long {
            if (isoString.isNullOrBlank()) return 0L
            val trimmed = isoString.trim()
            parseRfc3339MillisFast(trimmed)?.let { return it }
            val normalized = if (trimmed.contains(' ') && !trimmed.contains('T')) {
                trimmed.replace(' ', 'T')
            } else {
                trimmed
            }
            parseRfc3339MillisFast(normalized)?.let { return it }
            return try {
                Instant.parse(normalized).toEpochMilli()
            } catch (_: Exception) {
                try {
                    OffsetDateTime.parse(normalized).toInstant().toEpochMilli()
                } catch (_: Exception) {
                    try {
                        val clean = normalized.trimEnd('Z').substringBefore('.')
                        val inputFmt = SimpleDateFormat("yyyy-MM-dd'T'HH:mm:ss", Locale.US).apply {
                            timeZone = TimeZone.getTimeZone("UTC")
                        }
                        inputFmt.parse(clean)?.time ?: 0L
                    } catch (_: Exception) {
                        0L
                    }
                }
            }
        }
    }
}

@Serializable
data class LocalDraftSession(
    val id: String = "local_draft_${UUID.randomUUID()}",
    val project: ProjectItem,
    var draftText: String = "",
    val draftSlashCommands: List<SlashCommandOption> = emptyList(),
    val createdAtEpochMs: Long = System.currentTimeMillis(),
    var updatedAtEpochMs: Long = System.currentTimeMillis(),
    val remoteScopeKey: String? = null
) {
    companion object {
        private val RAW_CONTEXT_MENTION_TOKEN_REGEX =
            Regex("""(?i)(?<![A-Za-z0-9_])@contextScopeItemMention(?![A-Za-z0-9_-])""")
        private val WHITESPACE_COLLAPSE_REGEX = Regex("""\s+""")

        /**
         * Strips raw internal Antigravity Lexical mention tokens (`@contextScopeItemMention`)
         * and returns the first non-empty cleaned line suitable for a draft title.
         */
        fun sanitizedDraftTitleLine(rawText: String): String {
            val normalized = rawText.replace("\r\n", "\n")
            for (line in normalized.lineSequence()) {
                val cleaned = line
                    .replace(RAW_CONTEXT_MENTION_TOKEN_REGEX, "")
                    .replace(WHITESPACE_COLLAPSE_REGEX, " ")
                    .trim()
                if (cleaned.isNotEmpty()) return cleaned
            }
            return ""
        }
    }

    fun toConversationItem(
        hasImages: Boolean = false,
        isPinned: Boolean = false,
        hasFiles: Boolean = false
    ): ConversationItem {
        val firstLine = sanitizedDraftTitleLine(draftText)
        val isPure = project.isPureChat
        val displayTitle = when {
            firstLine.isNotEmpty() -> if (firstLine.length > 36) firstLine.take(36) + "..." else firstLine
            hasImages -> if (isPure) "[图片] 新对话".loc else "[图片] %s".loc(project.name)
            hasFiles -> if (isPure) "[文件] 新对话".loc else "[文件] %s".loc(project.name)
            else -> if (isPure) (if (project.isCloud) "云端对话".loc else "新对话".loc) else project.name
        }
        val nowIso = Instant.ofEpochMilli(updatedAtEpochMs)
            .truncatedTo(java.time.temporal.ChronoUnit.SECONDS)
            .toString()
        val createdIso = Instant.ofEpochMilli(createdAtEpochMs)
            .truncatedTo(java.time.temporal.ChronoUnit.SECONDS)
            .toString()

        return ConversationItem(
            id = id,
            title = displayTitle,
            status = ConversationStatus.IDLE,
            stepCount = 0,
            workspaceName = if (isPure) "Chat" else project.name,
            lastModifiedTime = nowIso,
            createdTime = createdIso,
            isSubagent = false,
            isUnread = false,
            isPinned = isPinned,
            draftProject = project,
            projectId = project.rawId?.takeIf { it.isNotBlank() },
            workspaceUri = project.uri.takeIf { it.isNotBlank() },
            isCloud = project.isCloud
        )
    }
}
