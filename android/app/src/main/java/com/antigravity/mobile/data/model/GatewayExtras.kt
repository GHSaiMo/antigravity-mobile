package com.antigravity.mobile.data.model

import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import kotlinx.serialization.Serializable

/** 本会话改动（正向累计 diff）。文件结构与撤回预览一致，直接复用 [RevertPreviewFile] 与 Diff 渲染。 */
@Serializable
data class CascadeChangesRequest(
    val cascadeId: String = "",
    val fromStepIndex: Int? = null,
    val summaryOnly: Boolean? = null,
    val offset: Int? = null,
    val limit: Int? = null
)

@Serializable
data class CascadeChangesResponse(
    val cascadeId: String = "",
    val files: List<RevertPreviewFile> = emptyList(),
    val additions: Int = 0,
    val deletions: Int = 0,
    val hasChanges: Boolean = false,
    val totalFileCount: Int? = null,
    val offset: Int? = null,
    val hasMore: Boolean? = null
) {
    val effectiveTotalFileCount: Int get() = totalFileCount ?: files.size
    val effectiveHasMore: Boolean get() = hasMore == true
}

/** Git 工作区状态与提交。 */
@Serializable
data class GitFileStatus(
    val path: String = "",
    val origPath: String? = null,
    val index: String = "",
    val worktree: String = "",
    val staged: Boolean = false,
    val status: String = "MODIFIED" // MODIFIED / ADDED / DELETED / RENAMED / UNTRACKED / CONFLICT
)

@Serializable
data class GitHubBranchTarget(
    val host: String? = null,
    val owner: String = "",
    val repo: String = "",
    val branch: String? = null
)

@Serializable
data class GitPullRequestItem(
    val host: String? = null,
    val owner: String? = null,
    val repo: String? = null,
    val number: Int = 0,
    val title: String = "",
    val url: String = "",
    val state: String = "OPEN", // OPEN / DRAFT / MERGED / CLOSED
    val authorLogin: String? = null,
    val headRefName: String? = null,
    val baseRefName: String? = null,
    val body: String? = null,
    val error: String? = null
)

@Serializable
data class GitHubPullRequestsBatchResponse(
    val pullRequests: List<GitPullRequestItem> = emptyList()
)

@Serializable
data class TrustFolderItem(
    val folderUri: String? = null,
    val path: String? = null,
    val trusted: Boolean = false,
    val trustedVia: String? = null
)

@Serializable
data class ProjectTrustStatusResponse(
    val ok: Boolean? = null,
    val projectId: String? = null,
    val isProjectTrusted: Boolean = true,
    val hasBlockedItems: Boolean = false,
    val folders: List<TrustFolderItem> = emptyList(),
    val message: String? = null
)

@androidx.compose.runtime.Immutable
@Serializable
data class SideQuestionOrigin(
    val parentCascadeId: String = "",
    val parentTitle: String? = null,
    val forkStepIndex: Int = 0,
    val forkTurnNumber: Int? = null,
    val isSideQuestion: Boolean = false
)

@androidx.compose.runtime.Immutable
@Serializable
data class SideQuestionCardItem(
    val cascadeId: String = "",
    val parentCascadeId: String? = null,
    val title: String? = null,
    val question: String? = null,
    val answerPreview: String? = null,
    val status: String? = null,
    val forkStepIndex: Int? = null,
    val anchorMessageId: String? = null,
    val turnCount: Int? = null,
    val createdAt: String? = null
) {
    val isRunning: Boolean get() = status == "running" || status == "CASCADE_RUN_STATUS_RUNNING"
    val isError: Boolean get() = status == "error" || status == "CASCADE_RUN_STATUS_ERROR"
    val displayTitle: String
        get() = title?.trim()?.takeIf { it.isNotEmpty() }
            ?: question?.trim()?.takeIf { it.isNotEmpty() }
            ?: "旁路提问".loc
}

@Serializable
data class BtwSideQuestionEntry(
    val cascadeId: String = "",
    val parentCascadeId: String? = null,
    val title: String? = null,
    val question: String? = null,
    val quote: String? = null,
    val status: String? = null,
    val forkStepIndex: Int? = null,
    val answerPreview: String? = null,
    val turnCount: Int? = null,
    val createdAt: String? = null
)

@Serializable
data class BtwStartResponse(
    val ok: Boolean? = null,
    val cascadeId: String = "",
    val parentCascadeId: String? = null,
    val title: String? = null,
    val question: String? = null,
    val quote: String? = null,
    val forkStepIndex: Int? = null,
    val createdAt: String? = null
)

@Serializable
data class BtwPromoteResponse(
    val ok: Boolean? = null,
    val cascadeId: String? = null,
    val title: String? = null,
    val promotedFromCascadeId: String? = null,
    val parentCascadeId: String? = null,
    val parentTitle: String? = null,
    val createWorktree: Boolean? = null,
    val error: String? = null
)

@Serializable
data class BtwListResponse(
    val parentCascadeId: String? = null,
    val items: List<BtwSideQuestionEntry> = emptyList()
)

@Serializable
data class BtwStatusResponse(
    val cascadeId: String = "",
    val parentCascadeId: String? = null,
    val parentTitle: String? = null,
    val forkStepIndex: Int? = null,
    val forkTurnNumber: Int? = null,
    val status: String? = null,
    val isRunning: Boolean = false,
    val hasError: Boolean = false,
    val errorMessage: String? = null,
    val title: String? = null,
    val question: String? = null,
    val quote: String? = null,
    val thinking: String? = null,
    val answer: String? = null,
    val answerPreview: String? = null,
    val insertText: String? = null,
    val totalSteps: Int = 0
)

@Serializable
data class GitStatusResponse(
    val repoName: String = "",
    val branch: String = "",
    val upstream: String? = null,
    val ahead: Int = 0,
    val behind: Int = 0,
    val detached: Boolean = false,
    val isWorktree: Boolean = false,
    val files: List<GitFileStatus> = emptyList(),
    val clean: Boolean = false,
    val githubTarget: GitHubBranchTarget? = null,
    val pullRequests: List<GitPullRequestItem> = emptyList()
)

/** 会话章节目录 TOC (Antigravity 2.30.0 GetChapterTitles)。 */
@Serializable
data class CascadeStepRange(
    val startStepIndex: Int = 0,
    val endStepIndexExclusive: Int = 0
)

@Serializable
data class CascadeChapterTitleItem(
    val startStepIndex: Int = 0,
    val endStepIndexExclusive: Int = 0,
    val title: String = "",
    val generatedAt: String? = null
)

@Serializable
data class CascadeChaptersRequest(
    val cascadeId: String = "",
    val ranges: List<CascadeStepRange> = emptyList()
)

@Serializable
data class CascadeChaptersResponse(
    val chapters: List<CascadeChapterTitleItem> = emptyList()
)

@Serializable
data class GitCommitRequest(
    val cascadeId: String = "",
    val message: String = "",
    val paths: List<String> = emptyList(),
    val push: Boolean = false
)

@Serializable
data class GitCommitResponse(
    val committed: Boolean = false,
    val pushed: Boolean = false,
    val commitId: String? = null,
    val output: String? = null,
    val pushError: String? = null
)

@Serializable
data class GitCascadeRequest(
    val cascadeId: String = "",
    val workspaceUri: String? = null
)

/** 会话内容搜索（language_server SearchConversations）。偏移量按 Unicode 码点计，不是 UTF-16 单元。 */
@OptIn(kotlinx.serialization.ExperimentalSerializationApi::class)
@Serializable
data class SearchMatchRange(
    @kotlinx.serialization.json.JsonNames("start")
    val startOffset: Int = 0,
    @kotlinx.serialization.json.JsonNames("end")
    val endOffsetExclusive: Int = 0
)

@Serializable
data class ConversationSearchResult(
    val cascadeId: String = "",
    val title: String = "",
    val workspaceName: String? = null,
    val lastModifiedTime: String? = null,
    val snippet: String = "",
    val snippetMatchRanges: List<SearchMatchRange> = emptyList(),
    val matchSource: String = "",
    val matchedStepIndex: Int? = null,
    val isSideQuestion: Boolean = false,
    val parentConversationId: String? = null
)

@Serializable
data class ConversationSearchResponse(
    val results: List<ConversationSearchResult> = emptyList()
)

@Serializable
data class MarkdownExportResponse(val markdown: String = "")

// region 模型目录 / 默认模型

/** 网关 /gateway/models 返回的可选模型。provider 为 "gemini" | "claude" | "other"。 */
@Serializable
data class ModelOption(
    val id: String = "",
    val name: String = "",
    val provider: String = "other",
    val enum: String? = null,
    val supportsImages: Boolean = false,
    val thinking: Boolean = false,
    val tag: String? = null,
    val quotaPool: String? = null
)

enum class ModelEffortRank(
    val rank: Int,
    val englishLabel: String,
    val englishShortLabel: String
) {
    NONE(0, "None", "None"),
    MINIMAL(1, "Minimal", "Min"),
    LOW(2, "Low", "Low"),
    MEDIUM(3, "Medium", "Med"),
    HIGH(4, "High", "High"),
    EXTRA(5, "XHigh", "XHigh"),
    MAX(6, "Max", "Max"),
    ULTRA(7, "Ultra", "Ultra");

    fun displayLabelFor(lang: L10n.AppLang): String {
        if (!L10n.usesIdeographicComma(lang)) return englishLabel
        return when (this) {
            NONE -> when (lang) {
                L10n.AppLang.ZH_HANT -> "無"
                L10n.AppLang.JA -> "なし"
                else -> "无"
            }
            MINIMAL -> when (lang) {
                L10n.AppLang.ZH_HANT -> "極低"
                L10n.AppLang.JA -> "最小"
                else -> "极低"
            }
            LOW -> "低"
            MEDIUM -> "中"
            HIGH -> "高"
            EXTRA -> when (lang) {
                L10n.AppLang.ZH_HANT, L10n.AppLang.JA -> "極高"
                else -> "极高"
            }
            MAX -> if (lang == L10n.AppLang.JA) "最大" else "最高"
            ULTRA -> when (lang) {
                L10n.AppLang.ZH_HANT -> "極致"
                L10n.AppLang.JA -> "極限"
                else -> "极致"
            }
        }
    }

    val displayLabel: String
        get() = displayLabelFor(L10n.currentLang)

    fun shortLabelFor(lang: L10n.AppLang): String {
        if (!L10n.usesIdeographicComma(lang)) return englishShortLabel
        return displayLabelFor(lang)
    }

    val shortLabel: String
        get() = shortLabelFor(L10n.currentLang)

    companion object {
        fun parsePure(raw: String): ModelEffortRank? = when (raw.trim().lowercase()) {
            "ultra" -> ULTRA
            "max" -> MAX
            "xhigh", "extra", "extra high", "extra-high" -> EXTRA
            "high" -> HIGH
            "medium", "med" -> MEDIUM
            "low" -> LOW
            "minimal", "min" -> MINIMAL
            "none" -> NONE
            else -> null
        }

        fun parse(raw: String): ModelEffortRank? {
            parsePure(raw)?.let { return it }
            val lower = raw.trim().lowercase()
            return when {
                lower.endsWith("-ultra") -> ULTRA
                lower.endsWith("-max") -> MAX
                lower.endsWith("-xhigh") || lower.endsWith("-extra-high") || lower.endsWith("-extra") -> EXTRA
                lower.endsWith("-high") -> HIGH
                lower.endsWith("-medium") -> MEDIUM
                lower.endsWith("-low") -> LOW
                lower.endsWith("-minimal") -> MINIMAL
                lower.endsWith("-none") -> NONE
                else -> null
            }
        }

        /** Splits a trailing effort qualifier from a combined label such as `"Neon, High"`, `"Neon - Extra High"`, or `"Neon Medium"`. */
        fun extractTrailingEffort(raw: String): Pair<String, ModelEffortRank>? {
            val trimmed = raw.trim()
            if (trimmed.isEmpty()) return null
            parsePure(trimmed)?.let { return "" to it }
            val lower = trimmed.lowercase()
            val candidates = listOf(
                "extra high" to EXTRA,
                "extra-high" to EXTRA,
                "minimal" to MINIMAL,
                "medium" to MEDIUM,
                "xhigh" to EXTRA,
                "extra" to EXTRA,
                "ultra" to ULTRA,
                "high" to HIGH,
                "none" to NONE,
                "low" to LOW,
                "max" to MAX,
                "med" to MEDIUM,
                "min" to MINIMAL
            )
            val separators = setOf(' ', '\t', ',', '-', '·', '/', '|', ':', '–', '—')
            for ((suffix, rank) in candidates) {
                if (!lower.endsWith(suffix)) continue
                val splitIdx = trimmed.length - suffix.length
                if (splitIdx == 0) return "" to rank
                if (trimmed[splitIdx - 1] !in separators) continue
                var baseEnd = splitIdx
                while (baseEnd > 0 && trimmed[baseEnd - 1] in separators) {
                    baseEnd--
                }
                val base = trimmed.substring(0, baseEnd).trim()
                return base to rank
            }
            return null
        }
    }
}

@Serializable
data class ModelVariant(
    val id: String,
    val label: String,
    val rawName: String,
    val tag: String? = null,
    val quotaPool: String? = null
) {
    val effortRank: ModelEffortRank?
        get() = ModelEffortRank.parse(label) ?: ModelEffortRank.parse(id)

    fun effortDisplayLabelFor(lang: L10n.AppLang): String {
        effortRank?.let { return it.displayLabelFor(lang) }
        val clean = label.trim()
        if (L10n.usesIdeographicComma(lang) &&
            (clean.equals("thinking", ignoreCase = true) || clean.equals("think", ignoreCase = true))
        ) {
            return "思考"
        }
        return label
    }

    val effortDisplayLabel: String
        get() = effortDisplayLabelFor(L10n.currentLang)
}

@Serializable
data class ModelFamily(
    val id: String,
    val name: String,
    val provider: String,
    val variants: List<ModelVariant>
) {
    val hasEffortVariants: Boolean
        get() = variants.size > 1 && variants.count { it.effortRank != null } >= 2

    /** Matches desktop order: None -> Minimal -> Low -> Medium -> High -> XHigh -> Max -> Ultra (unknown suffixes stably last). */
    val variantsTopToBottom: List<ModelVariant>
        get() = if (!hasEffortVariants && !(variants.size > 1 && variants.any { it.effortRank != null })) {
            variants
        } else {
            variants.sortedBy { it.effortRank?.rank ?: Int.MAX_VALUE }
        }

    val defaultVariant: ModelVariant?
        get() {
            val ordered = variantsTopToBottom
            if (provider.equals("orchestrator", ignoreCase = true)) {
                return ordered.firstOrNull { it.effortRank == ModelEffortRank.HIGH }
                    ?: ordered.firstOrNull { it.effortRank == ModelEffortRank.MEDIUM }
                    ?: ordered.firstOrNull { it.effortRank == ModelEffortRank.EXTRA }
                    ?: ordered.firstOrNull { it.effortRank == ModelEffortRank.MAX }
                    ?: ordered.firstOrNull { it.effortRank == ModelEffortRank.ULTRA }
                    ?: ordered.firstOrNull()
            }
            return ordered.firstOrNull { it.effortRank == ModelEffortRank.MEDIUM }
                ?: ordered.firstOrNull { it.effortRank == ModelEffortRank.HIGH }
                ?: ordered.firstOrNull()
        }

    val defaultVariantIndexTopToBottom: Int
        get() {
            val ordered = variantsTopToBottom
            val target = defaultVariant ?: return 0
            val idx = ordered.indexOfFirst { it.id == target.id }
            return if (idx >= 0) idx else 0
        }
}

@Serializable
data class ModelPreferencesResponse(
    val account: String = "",
    val favoriteModel1: String = "",
    val favoriteModel2: String = "",
    val orchestratorExecutorModel: String = "",
    val updatedAt: String = "",
    val customized: Boolean = false,
    val source: String = ""
)

@Serializable
data class ModelPreferencesUpdateRequest(
    val favoriteModel1: String,
    val favoriteModel2: String,
    val ifUnset: Boolean = false
)

@Serializable
data class OrchestratorExecutorUpdateRequest(
    val orchestratorExecutorModel: String
)

@Serializable
data class ModelsResponse(
    val models: List<ModelOption> = emptyList(),
    /** 网关建议的各厂商默认模型（provider -> model id）。 */
    val defaults: Map<String, String> = emptyMap(),
    /** false 表示网关暂时取不到实时列表，返回的是内置兜底。 */
    val live: Boolean = false,
    /** 桌面端 Antigravity 客户端当前选中的模型 id 与展示名。 */
    val desktopActiveModel: String? = null,
    val desktopActiveModelName: String? = null,
    /** 当前登录的 Antigravity 账号邮箱（小写归一化）。 */
    val accountEmail: String? = null,
    /** 网关按账号持久化的首选/次选常用模型配置。 */
    val modelPreferences: ModelPreferencesResponse? = null,
    /** 电脑端全局 Orchestrator 执行模型 ID（空字符串或 null 代表自动/默认）。 */
    val orchestratorExecutorModel: String? = null,
    /** 当前账号可用的全部 Orchestrator 执行模型及全思考档位。 */
    val orchestratorExecutorOptions: List<ModelOption> = emptyList()
)

/** 默认模型与当前会话模型的解析规则（纯函数，便于单测）。 */
object ModelDefaults {
    const val FALLBACK_GEMINI = "gemini-4-neon-high"
    const val FALLBACK_CLAUDE = "claude-opus-4-6-thinking"
    const val FALLBACK_ORCHESTRATOR = "gemini-pro-orchestrator-neon"

    private val CLAUDE_ENUM_TOKENS = listOf("m26", "m35", "m400", "m401", "m402", "m403", "m404", "m405")
    private val ORCHESTRATOR_ENUM_TOKENS = listOf("m537", "m667", "m681")

    private val STATIC_ID_BY_ENUM: Map<String, String> = mapOf(
        "MODEL_PLACEHOLDER_M535" to "gemini-4-neon-xhigh",
        "MODEL_PLACEHOLDER_M532" to "gemini-4-neon-high",
        "MODEL_PLACEHOLDER_M533" to "gemini-4-neon-medium",
        "MODEL_PLACEHOLDER_M534" to "gemini-4-neon-low",
        "MODEL_PLACEHOLDER_M427" to "gemini-4-carbon-high",
        "MODEL_PLACEHOLDER_M437" to "gemini-4-carbon-medium",
        "MODEL_PLACEHOLDER_M438" to "gemini-4-carbon-low",
        "MODEL_PLACEHOLDER_M420" to "gemini-4-carbon-high",
        "MODEL_PLACEHOLDER_M421" to "gemini-4-carbon-medium",
        "MODEL_PLACEHOLDER_M422" to "gemini-4-carbon-low",
        "MODEL_PLACEHOLDER_M528" to "gemini-4-hydrogen-xhigh",
        "MODEL_PLACEHOLDER_M525" to "gemini-4-hydrogen-high",
        "MODEL_PLACEHOLDER_M526" to "gemini-4-hydrogen-medium",
        "MODEL_PLACEHOLDER_M527" to "gemini-4-hydrogen-low",
        "MODEL_PLACEHOLDER_M531" to "gemini-4-hydrogen-xhigh",
        "MODEL_PLACEHOLDER_M530" to "gemini-4-hydrogen-high",
        "MODEL_PLACEHOLDER_M417" to "gemini-4-argon-high",
        "MODEL_PLACEHOLDER_M418" to "gemini-4-argon-medium",
        "MODEL_PLACEHOLDER_M419" to "gemini-4-argon-low",
        "MODEL_PLACEHOLDER_M318" to "gemini-3.8-flash-high",
        "MODEL_PLACEHOLDER_M319" to "gemini-3.8-flash-medium",
        "MODEL_PLACEHOLDER_M320" to "gemini-3.8-flash-low",
        "MODEL_PLACEHOLDER_M37" to "gemini-3.1-pro-high",
        "MODEL_PLACEHOLDER_M36" to "gemini-3.1-pro-low",
        "MODEL_PLACEHOLDER_M402" to "claude-opus-5-5-high",
        "MODEL_PLACEHOLDER_M401" to "claude-opus-5-5-medium",
        "MODEL_PLACEHOLDER_M400" to "claude-opus-5-5-low",
        "MODEL_PLACEHOLDER_M405" to "claude-sonnet-5-5-high",
        "MODEL_PLACEHOLDER_M404" to "claude-sonnet-5-5-medium",
        "MODEL_PLACEHOLDER_M403" to "claude-sonnet-5-5-low",
        "MODEL_PLACEHOLDER_M537" to "gemini-pro-orchestrator-neon",
        "MODEL_PLACEHOLDER_M667" to "gemini-pro-orchestrator",
        "MODEL_PLACEHOLDER_M681" to "gemini-pro-orchestrator-argon",
        "MODEL_PLACEHOLDER_M669" to "gemini-flash-worker-agy"
    )

    fun isClaude(modelId: String): Boolean =
        modelId.contains("claude", ignoreCase = true) ||
            CLAUDE_ENUM_TOKENS.any { modelId.contains(it, ignoreCase = true) }

    private val IGNORED_PICKER_TAGS = setOf("new", "fast", "notice", "提示", "ヒント")

    /** 内置/预设模型 ID → 统一展示名映射，避免离线、未拉取目录或切号过渡期露出小写裸 ID。 */
    val STATIC_DISPLAY_NAME_BY_ID: Map<String, String> = mapOf(
        "gemini-4-neon-xhigh" to "Gemini 4 Neon (XHigh)",
        "gemini-4-neon-high" to "Gemini 4 Neon (High)",
        "gemini-4-neon-medium" to "Gemini 4 Neon (Medium)",
        "gemini-4-neon-low" to "Gemini 4 Neon (Low)",
        "gemini-4-neon" to "Gemini 4 Neon",
        "gemini-helium-xhigh" to "Gemini Helium (XHigh)",
        "gemini-helium-high" to "Gemini Helium (High)",
        "gemini-helium-medium" to "Gemini Helium (Medium)",
        "gemini-helium-low" to "Gemini Helium (Low)",
        "gemini-helium" to "Gemini Helium",
        "gemini-4-carbon-high" to "Gemini 4 Carbon (High)",
        "gemini-4-carbon-medium" to "Gemini 4 Carbon (Medium)",
        "gemini-4-carbon-low" to "Gemini 4 Carbon (Low)",
        "gemini-4-carbon" to "Gemini 4 Carbon",
        "gemini-4-argon-high" to "Gemini 4 Argon (High)",
        "gemini-4-argon-medium" to "Gemini 4 Argon (Medium)",
        "gemini-4-argon-low" to "Gemini 4 Argon (Low)",
        "gemini-3.8-flash-high" to "Gemini 3.8 Flash (High)",
        "gemini-3.8-flash-medium" to "Gemini 3.8 Flash (Medium)",
        "gemini-3.8-flash-low" to "Gemini 3.8 Flash (Low)",
        "gemini-3.1-pro-high" to "Gemini 3.1 Pro (High)",
        "gemini-3.1-pro-low" to "Gemini 3.1 Pro (Low)",
        "claude-opus-5-5-high" to "Claude Opus 5.5 (High)",
        "claude-opus-5-5-medium" to "Claude Opus 5.5 (Medium)",
        "claude-opus-5-5-low" to "Claude Opus 5.5 (Low)",
        "claude-sonnet-5-5-high" to "Claude Sonnet 5.5 (High)",
        "claude-sonnet-5-5-medium" to "Claude Sonnet 5.5 (Medium)",
        "claude-sonnet-5-5-low" to "Claude Sonnet 5.5 (Low)",
        "claude-opus-4-6-thinking" to "Claude Opus 4.6 (Thinking)",
        "claude-sonnet-4-6" to "Claude Sonnet 4.6 (Thinking)",
        "gemini-4-hydrogen-high" to "Gemini 4 Hydrogen (High)",
        "gemini-4-hydrogen-xhigh" to "Gemini 4 Hydrogen (XHigh)",
        "gemini-4-hydrogen-medium" to "Gemini 4 Hydrogen (Medium)",
        "gemini-4-hydrogen-low" to "Gemini 4 Hydrogen (Low)",
        "gemini-pro-orchestrator-neon" to "Orchestrator (Neon)",
        "orchestrator-neon" to "Orchestrator (Neon)",
        "gemini-pro-orchestrator" to "Orchestrator (Carbon)",
        "gemini-pro-coordinator" to "Orchestrator",
        "gemini-pro-orchestrator-argon" to "Orchestrator (Argon)",
        "gemini-pro-orchestrator-helium" to "Orchestrator (Helium)",
        "orchestrator-carbon" to "Orchestrator (Carbon)",
        "orchestrator-argon" to "Orchestrator (Argon)",
        "orchestrator-helium" to "Orchestrator (Helium)",
        "gemini-flash-worker-agy" to "Gemini 4 Hydrogen (Orchestrator)",
        "gpt-oss-120b-medium" to "GPT-OSS 120B (Medium)"
    )

    /** 顶栏芯片紧凑展示名映射（如 `Gemini 4 Carbon (High)` → `Carbon · High`）。 */
    val STATIC_COMPACT_DISPLAY_NAME_BY_ID: Map<String, String> = mapOf(
        "gemini-4-neon-xhigh" to "Neon · XHigh",
        "gemini-4-neon-high" to "Neon · High",
        "gemini-4-neon-medium" to "Neon · Med",
        "gemini-4-neon-low" to "Neon · Low",
        "gemini-4-neon" to "Neon",
        "gemini-helium-xhigh" to "Helium · XHigh",
        "gemini-helium-high" to "Helium · High",
        "gemini-helium-medium" to "Helium · Med",
        "gemini-helium-low" to "Helium · Low",
        "gemini-helium" to "Helium",
        "gemini-4-carbon-high" to "Carbon · High",
        "gemini-4-carbon-medium" to "Carbon · Med",
        "gemini-4-carbon-low" to "Carbon · Low",
        "gemini-4-carbon" to "Carbon",
        "gemini-4-argon-high" to "Argon · High",
        "gemini-4-argon-medium" to "Argon · Med",
        "gemini-4-argon-low" to "Argon · Low",
        "gemini-4-hydrogen-xhigh" to "Hydrogen · XHigh",
        "gemini-4-hydrogen-high" to "Hydrogen · High",
        "gemini-4-hydrogen-medium" to "Hydrogen · Med",
        "gemini-4-hydrogen-low" to "Hydrogen · Low",
        "gemini-3.8-flash-high" to "Flash 3.8 · High",
        "gemini-3.8-flash-medium" to "Flash 3.8 · Med",
        "gemini-3.8-flash-low" to "Flash 3.8 · Low",
        "gemini-3.1-pro-high" to "Pro 3.1 · High",
        "gemini-3.1-pro-low" to "Pro 3.1 · Low",
        "claude-opus-5-5-high" to "Opus 5.5 · High",
        "claude-opus-5-5-medium" to "Opus 5.5 · Med",
        "claude-opus-5-5-low" to "Opus 5.5 · Low",
        "claude-sonnet-5-5-high" to "Sonnet 5.5 · High",
        "claude-sonnet-5-5-medium" to "Sonnet 5.5 · Med",
        "claude-sonnet-5-5-low" to "Sonnet 5.5 · Low",
        "claude-opus-4-6-thinking" to "Opus 4.6 · Think",
        "claude-sonnet-4-6" to "Sonnet 4.6 · Think",
        "gemini-pro-orchestrator-neon" to "Orch Neon",
        "orchestrator-neon" to "Orch Neon",
        "gemini-pro-orchestrator" to "Orch Carbon",
        "gemini-pro-coordinator" to "Orchestrator",
        "gemini-pro-orchestrator-argon" to "Orch Argon",
        "gemini-pro-orchestrator-helium" to "Orch Helium",
        "orchestrator-carbon" to "Orch Carbon",
        "orchestrator-argon" to "Orch Argon",
        "orchestrator-helium" to "Orch Helium",
        "gpt-oss-120b-medium" to "GPT-OSS · Med"
    )

    /** 将未知模型 ID 转为统一规范的展示名（如 `claude-sonnet-5-5-high` → `Claude Sonnet 5.5 (High)`，
     * `gemini-pro-orchestrator-neon-high` → `Orchestrator (Neon) (High)`）。 */
    fun formatIDAsDisplayName(id: String): String {
        val trimmed = id.trim()
        if (trimmed.isEmpty()) return ""
        STATIC_DISPLAY_NAME_BY_ID[trimmed.lowercase()]?.let { return it }

        val tokens = trimmed.split("-").filter { it.isNotEmpty() }.toMutableList()
        if (tokens.isEmpty()) return trimmed
        var qualifier: String? = null
        if (tokens.size >= 2 &&
            tokens[tokens.size - 2].equals("extra", ignoreCase = true) &&
            tokens[tokens.size - 1].equals("high", ignoreCase = true)
        ) {
            tokens.removeAt(tokens.lastIndex)
            tokens.removeAt(tokens.lastIndex)
            qualifier = "XHigh"
        } else {
            val qualifiers = setOf("ultra", "max", "xhigh", "extra", "high", "medium", "low", "minimal", "none", "thinking")
            if (tokens.size > 1 && tokens.last().lowercase() in qualifiers) {
                val q = tokens.removeAt(tokens.lastIndex).lowercase()
                qualifier = if (q == "xhigh" || q == "extra") "XHigh" else q.replaceFirstChar { it.uppercase() }
            }
        }
        val lowerTokens = tokens.map { it.lowercase() }
        val isGeminiProOrch = lowerTokens.size >= 3 &&
            lowerTokens[0] == "gemini" && lowerTokens[1] == "pro" && lowerTokens[2] == "orchestrator"
        if (isGeminiProOrch || lowerTokens.firstOrNull() == "orchestrator") {
            val rest = if (isGeminiProOrch) tokens.drop(3) else tokens.drop(1)
            val modelName = if (rest.isEmpty()) {
                if (isGeminiProOrch) "Carbon" else ""
            } else {
                rest.joinToString(" ") { tok ->
                    if (tok.first().isLetter()) tok.replaceFirstChar { it.uppercase() } else tok
                }
            }
            val base = if (modelName.isEmpty()) "Orchestrator" else "Orchestrator ($modelName)"
            return if (qualifier != null) "$base ($qualifier)" else base
        }
        val parts = mutableListOf<String>()
        for (token in tokens) {
            val isDigits = token.all { it.isDigit() }
            if (isDigits && parts.isNotEmpty() && parts.last().all { it.isDigit() || it == '.' }) {
                parts[parts.lastIndex] = parts.last() + "." + token
            } else if (token.equals("gpt", ignoreCase = true) || token.equals("oss", ignoreCase = true)) {
                parts.add(token.uppercase())
            } else if (token.first().isLetter()) {
                parts.add(token.replaceFirstChar { it.uppercase() })
            } else {
                parts.add(token)
            }
        }
        val base = parts.joinToString(" ")
        return if (qualifier != null) "$base ($qualifier)" else base
    }

    private val EXTRA_HIGH_IN_PAREN_REGEX = Regex("""(\(|[\s,\-·/|:]\s*)(xhigh|extra(?:[\s\-]+high)?)\)""", RegexOption.IGNORE_CASE)
    private val ORCH_TRIM_CHARS = charArrayOf(' ', '\t', '-', '·', ',', '/', ':', '|', '–', '—', '(', ')')

    private fun normalizeDisplayName(name: String): String {
        val trimmed = name.trim()
        if (trimmed.isEmpty()) return name
        return EXTRA_HIGH_IN_PAREN_REGEX.replace(trimmed, "$1XHigh)")
    }

    private fun cleanOrchestratorModelPart(raw: String): String {
        var s = raw.trim().trim(*ORCH_TRIM_CHARS)
        val lower = s.lowercase()
        s = when {
            lower.startsWith("gemini 4 ") -> s.drop("gemini 4 ".length)
            lower.startsWith("gemini ") -> s.drop("gemini ".length)
            lower.startsWith("claude ") -> s.drop("claude ".length)
            else -> s
        }
        return s.trim(*ORCH_TRIM_CHARS)
    }

    /**
     * 解析任意格式的 Orchestrator 展示名与 ID，拆出底层模型名（如 `Neon` / `Carbon` / `Argon`）和可选思考强度。
     * 支持：`Orchestrator (Neon) (High)`、`Orchestrator Neon (High)`、`Orchestrator (Neon, High)`、
     * `Orchestrator (Neon - Extra High)`、`Orchestrator (Neon High)`、`Gemini 4 Neon Orchestrator (High)`、`Orchestrator (Neon)` 等。
     */
    fun parseOrchestratorName(fullName: String, id: String = ""): Pair<String, ModelEffortRank?> {
        val normalized = normalizeDisplayName(fullName).trim()
        if (normalized.isEmpty()) return "" to ModelEffortRank.parse(id)

        fun stripOrchPrefixOrSuffix(text: String): String {
            var s = text.trim()
            if (s.lowercase().startsWith("orchestrator")) {
                s = s.drop("orchestrator".length).trim()
            }
            if (s.lowercase().endsWith("(orchestrator)")) {
                s = s.dropLast("(orchestrator)".length).trim()
            } else if (s.lowercase().endsWith("orchestrator")) {
                s = s.dropLast("orchestrator".length).trim()
            }
            return cleanOrchestratorModelPart(s)
        }

        val openParen = normalized.lastIndexOf('(')
        if (openParen > 0 && normalized.endsWith(')')) {
            val prefix = normalized.substring(0, openParen).trim()
            val inside = normalized.substring(openParen + 1, normalized.length - 1).trim()

            val pureEffort = ModelEffortRank.parsePure(inside)
            if (pureEffort != null) {
                val pOpen = prefix.lastIndexOf('(')
                if (pOpen > 0 && prefix.endsWith(')')) {
                    val pBefore = prefix.substring(0, pOpen).trim()
                    val pInner = prefix.substring(pOpen + 1, prefix.length - 1).trim()
                    if (pBefore.lowercase().startsWith("orchestrator")) {
                        return cleanOrchestratorModelPart(pInner) to pureEffort
                    }
                    if (pInner.equals("orchestrator", ignoreCase = true)) {
                        return cleanOrchestratorModelPart(pBefore) to pureEffort
                    }
                }
                return stripOrchPrefixOrSuffix(prefix) to pureEffort
            }

            val split = ModelEffortRank.extractTrailingEffort(inside)
            if (split != null) {
                val (base, effort) = split
                return when {
                    prefix.lowercase().startsWith("orchestrator") -> cleanOrchestratorModelPart(base) to effort
                    base.equals("orchestrator", ignoreCase = true) -> cleanOrchestratorModelPart(prefix) to effort
                    else -> cleanOrchestratorModelPart(base) to effort
                }
            }

            val idEffort = ModelEffortRank.parse(id)
            return when {
                prefix.lowercase().startsWith("orchestrator") -> cleanOrchestratorModelPart(inside) to idEffort
                inside.equals("orchestrator", ignoreCase = true) -> cleanOrchestratorModelPart(prefix) to idEffort
                else -> stripOrchPrefixOrSuffix(normalized) to idEffort
            }
        }

        ModelEffortRank.extractTrailingEffort(normalized)?.let { (base, effort) ->
            return stripOrchPrefixOrSuffix(base) to effort
        }
        return stripOrchPrefixOrSuffix(normalized) to ModelEffortRank.parse(id)
    }

    /** 始终返回人类可读的统一展示名（实时目录 → 静态映射 → 规范格式化），不暴露小写裸 ID。 */
    fun displayName(id: String, options: List<ModelOption> = emptyList()): String {
        val key = id.trim()
        options.firstOrNull { it.id.equals(key, ignoreCase = true) }?.name
            ?.takeIf { it.isNotBlank() }
            ?.let { return normalizeDisplayName(it) }
        return formatIDAsDisplayName(key)
    }

    /** 格式化模型选择器选项展示名：过滤掉 "New" / "Fast" / "Notice" 等冗余特性标签及前导的点符号，并在中文/日文环境下本地化思考强度后缀。 */
    fun formatPickerLabel(name: String, tag: String?, lang: L10n.AppLang = L10n.currentLang): String {
        var normalizedName = normalizeDisplayName(name)
        if (L10n.usesIdeographicComma(lang)) {
            val openParen = normalizedName.lastIndexOf('(')
            if (openParen > 0 && normalizedName.endsWith(')')) {
                val prefix = normalizedName.substring(0, openParen).trim()
                val inside = normalizedName.substring(openParen + 1, normalizedName.length - 1).trim()
                val rank = ModelEffortRank.parsePure(inside)
                if (rank != null) {
                    normalizedName = "$prefix (${rank.displayLabelFor(lang)})"
                } else if (inside.equals("thinking", ignoreCase = true) || inside.equals("think", ignoreCase = true)) {
                    normalizedName = "$prefix (思考)"
                }
            }
        }
        val cleanTag = tag?.trim()
        return if (!cleanTag.isNullOrBlank() && cleanTag.lowercase() !in IGNORED_PICKER_TAGS) {
            "$normalizedName · $cleanTag"
        } else {
            normalizedName
        }
    }

    /**
     * 长按模型滑选菜单的展示名：去掉开头的 Gemini / Claude 厂商前缀，从模型号开始显示；
     * Orchestrator 简写为 `Orch <模型名>`，节省空间且避免重复厂商名（左侧行已按厂商着色分组）。
     */
    fun formatSlidePickerTitle(rawTitle: String): String {
        val trimmed = rawTitle.trim()
        if (trimmed.isEmpty()) return ""
        val lower = trimmed.lowercase()
        if (lower.startsWith("orchestrator")) {
            val (modelName, _) = parseOrchestratorName(trimmed)
            return if (modelName.isNotEmpty()) "Orch $modelName" else "Orch"
        }
        return when {
            lower.startsWith("gemini ") -> trimmed.drop("gemini ".length).trimStart()
            lower.startsWith("claude ") -> trimmed.drop("claude ".length).trimStart()
            else -> trimmed
        }
    }

    /** 顶栏与输入栏芯片紧凑展示名（优先查预设表，并在中文/日文环境下将思考强度缩写为「无 / 极低 / 低 / 中 / 高 / 极高 / 最高 / 极致 / 思考」）。 */
    fun compactDisplayName(
        id: String,
        options: List<ModelOption> = emptyList(),
        lang: L10n.AppLang = L10n.currentLang
    ): String {
        val key = id.trim()
        if (key.isEmpty()) return ""
        STATIC_COMPACT_DISPLAY_NAME_BY_ID[key.lowercase()]?.let { return localizeCompactEffortSuffix(it, lang) }
        val full = displayName(key, options)
        return localizeCompactEffortSuffix(formatFullNameToCompact(full, lang), lang)
    }

    private fun localizeCompactEffortSuffix(compact: String, lang: L10n.AppLang = L10n.currentLang): String {
        if (!L10n.usesIdeographicComma(lang)) return compact
        val sepIdx = compact.lastIndexOf(" · ")
        if (sepIdx < 0) return compact
        val base = compact.substring(0, sepIdx)
        val suffix = compact.substring(sepIdx + " · ".length).trim()
        ModelEffortRank.parsePure(suffix)?.let { rank ->
            return "$base · ${rank.shortLabelFor(lang)}"
        }
        return when (suffix.lowercase()) {
            "think", "thinking" -> "$base · 思考"
            else -> compact
        }
    }

    fun formatFullNameToCompact(full: String, lang: L10n.AppLang = L10n.currentLang): String {
        val trimmed = normalizeDisplayName(full).trim()
        if (trimmed.isEmpty()) return ""
        if (trimmed.lowercase().startsWith("orchestrator")) {
            val (modelName, effort) = parseOrchestratorName(trimmed)
            val base = if (modelName.isEmpty()) "Orch" else "Orch $modelName"
            if (effort != null) {
                return "$base · ${effort.shortLabelFor(lang)}"
            }
            return base
        }
        val openParen = trimmed.lastIndexOf('(')
        if (openParen > 0 && trimmed.endsWith(')')) {
            var base = trimmed.substring(0, openParen).trim()
            var variant = trimmed.substring(openParen + 1, trimmed.length - 1).trim()
            val baseLower = base.lowercase()
            when {
                baseLower.startsWith("gemini 4 ") -> base = base.drop("gemini 4 ".length)
                baseLower.startsWith("gemini ") -> base = base.drop("gemini ".length)
                baseLower.startsWith("claude ") -> base = base.drop("claude ".length)
                baseLower.startsWith("orchestrator") -> base = "Orch"
            }
            when (variant.lowercase()) {
                "none" -> variant = "None"
                "minimal", "min" -> variant = "Min"
                "low" -> variant = "Low"
                "medium", "med" -> variant = "Med"
                "high" -> variant = "High"
                "thinking" -> variant = "Think"
                "xhigh", "extra", "extra high", "extra-high" -> variant = "XHigh"
                "max" -> variant = "Max"
                "ultra" -> variant = "Ultra"
            }
            return "$base · $variant"
        }
        var base = trimmed
        val baseLower = base.lowercase()
        when {
            baseLower.startsWith("gemini 4 ") -> base = base.drop("gemini 4 ".length)
            baseLower.startsWith("gemini ") -> base = base.drop("gemini ".length)
            baseLower.startsWith("claude ") -> base = base.drop("claude ".length)
            baseLower.startsWith("orchestrator") -> base = "Orch"
        }
        return base
    }

    fun effortRank(modelId: String, options: List<ModelOption> = emptyList()): ModelEffortRank? {
        ModelEffortRank.parse(modelId)?.let { return it }
        val full = displayName(modelId, options)
        val openParen = full.lastIndexOf('(')
        if (openParen > 0 && full.endsWith(')')) {
            val inside = full.substring(openParen + 1, full.length - 1).trim()
            ModelEffortRank.parsePure(inside)?.let { return it }
            ModelEffortRank.extractTrailingEffort(inside)?.let { return it.second }
        }
        return null
    }

    fun providerKind(modelId: String): String {
        val lower = modelId.trim().lowercase()
        return when {
            isClaude(lower) -> "claude"
            lower == "gemini-pro-coordinator" || lower.contains("orch") || ORCHESTRATOR_ENUM_TOKENS.any { lower.contains(it) } -> "orchestrator"
            lower.contains("gpt") -> "other"
            else -> "gemini"
        }
    }

    fun hasOrchestratorModels(options: List<ModelOption>): Boolean =
        options.any { providerKind(it.id) == "orchestrator" || it.provider.equals("orchestrator", ignoreCase = true) }

    private val FALLBACK_FAMILY_ORDER = listOf(
        "gemini-4-neon-low", "gemini-4-neon-medium", "gemini-4-neon-high", "gemini-4-neon-xhigh",
        "gemini-helium-low", "gemini-helium-medium", "gemini-helium-high", "gemini-helium-xhigh",
        "gemini-4-carbon-low", "gemini-4-carbon-medium", "gemini-4-carbon-high",
        "gemini-4-argon-low", "gemini-4-argon-medium", "gemini-4-argon-high",
        "gemini-4-hydrogen-low", "gemini-4-hydrogen-medium", "gemini-4-hydrogen-high", "gemini-4-hydrogen-xhigh",
        "gemini-3.8-flash-low", "gemini-3.8-flash-medium", "gemini-3.8-flash-high",
        "claude-opus-5-5-low", "claude-opus-5-5-medium", "claude-opus-5-5-high",
        "claude-sonnet-5-5-low", "claude-sonnet-5-5-medium", "claude-sonnet-5-5-high",
        "claude-opus-4-6-thinking", "claude-sonnet-4-6",
        "gemini-pro-orchestrator-neon", "gemini-pro-orchestrator", "gemini-pro-orchestrator-argon"
    )

    private fun providerSortRank(provider: String): Int = when (provider.lowercase()) {
        "gemini" -> 0
        "claude" -> 1
        "orchestrator" -> 2
        else -> 3
    }

    fun fallbackOptions(): List<ModelOption> = FALLBACK_FAMILY_ORDER.mapNotNull { key ->
        val name = STATIC_DISPLAY_NAME_BY_ID[key] ?: return@mapNotNull null
        ModelOption(
            id = key,
            name = name,
            provider = providerKind(key)
        )
    }

    private fun isExcludedPickerModelId(id: String): Boolean {
        val lower = id.trim().lowercase()
        return lower.contains("gpt-oss") || lower.endsWith("-disabled")
    }

    /**
     * 与长按模型胶囊上滑菜单严格对齐的扁平模型列表：
     * 1. 厂商顺序：Gemini -> Claude -> Orchestrator -> Other；
     * 2. 模型家族顺序与 `modelFamilies` 一致；
     * 3. 同一模型家族内的思考强度按 低 (Low) -> 中 (Medium) -> 高 (High) -> 极高 (XHigh) 从上到下排列。
     */
    fun allSortedOptions(options: List<ModelOption>): List<ModelOption> {
        val filtered = options.filterNot { isExcludedPickerModelId(it.id) }
        val effective = if (filtered.isEmpty()) fallbackOptions() else filtered
        val optionById = LinkedHashMap<String, ModelOption>(effective.size)
        for (opt in effective) {
            optionById.putIfAbsent(opt.id, opt)
        }
        val families = modelFamilies(effective, provider = null)
        val ordered = ArrayList<ModelOption>(effective.size)
        val seenIds = HashSet<String>(effective.size)
        for (family in families) {
            for (variant in family.variantsTopToBottom) {
                if (seenIds.add(variant.id)) {
                    optionById[variant.id]?.let(ordered::add)
                }
            }
        }
        for (opt in effective) {
            if (seenIds.add(opt.id)) {
                ordered.add(opt)
            }
        }
        return ordered
    }

    /**
     * 为 /btw 旁路提问筛选最多 [limit] 个轻量/快速切模型候选（优先 Flash / Carbon Low / Neon Low / Sonnet Low，
     * 每模型家族至多保留 1 个最轻档位，排除主会话当前模型及 Orchestrator）。
     */
    fun btwQuickLightModels(
        options: List<ModelOption>,
        excludingModelId: String,
        limit: Int = 3
    ): List<ModelOption> {
        if (limit <= 0) return emptyList()
        val sorted = allSortedOptions(options)
        val activeKey = excludingModelId.trim().lowercase()

        data class Scored(val rank: Int, val idx: Int, val option: ModelOption)
        val scored = ArrayList<Scored>()
        sorted.forEachIndexed { idx, opt ->
            val idLower = opt.id.trim().lowercase()
            if (idLower.isEmpty() || idLower == activeKey) return@forEachIndexed
            if (providerKind(opt.id) == "orchestrator" ||
                opt.provider.equals("orchestrator", ignoreCase = true) ||
                idLower.contains("orchestrator") ||
                idLower.contains("coordinator")
            ) {
                return@forEachIndexed
            }
            val rank = btwLightweightRank(idLower, opt.name.lowercase())
            if (rank < 99) {
                scored.add(Scored(rank, idx, opt))
            }
        }
        scored.sortWith(compareBy<Scored> { it.rank }.thenBy { it.idx })

        val result = ArrayList<ModelOption>(limit)
        val seenFamilies = HashSet<String>()
        for (item in scored) {
            val famKey = btwBaseFamilyKey(item.option, sorted)
            if (seenFamilies.add(famKey)) {
                result.add(item.option)
                if (result.size >= limit) break
            }
        }
        return result
    }

    private fun btwLightweightRank(idLower: String, nameLower: String): Int {
        val s = "$idLower $nameLower"
        val isLow = idLower.endsWith("-low") || idLower.endsWith("-minimal") || idLower.endsWith("-none") ||
            nameLower.contains("(low)") || nameLower.contains("(minimal)") || nameLower.contains("(none)")
        val isMedium = idLower.endsWith("-medium") || nameLower.contains("(medium)")
        val isHigh = idLower.endsWith("-high") || idLower.endsWith("-xhigh") ||
            idLower.endsWith("-max") || idLower.endsWith("-ultra") ||
            nameLower.contains("(high)") || nameLower.contains("(extra") ||
            nameLower.contains("(max)") || nameLower.contains("(ultra)")
        val isFlash = s.contains("flash")
        val isCarbon = s.contains("carbon")
        val isHelium = s.contains("helium")
        val isNeon = s.contains("neon")
        val isSonnet = s.contains("sonnet")
        val isOpus = s.contains("opus")
        val isHydrogen = s.contains("hydrogen")

        if (s.contains("flash-lite") || s.contains("haiku") || (isFlash && isLow) || (isCarbon && isLow) || (isHelium && isLow)) {
            return 0
        }
        if ((isFlash && !isHigh) || (isNeon && isLow) || (isSonnet && isLow)) {
            return 1
        }
        if ((isCarbon && isMedium) || (isHelium && isMedium) || isFlash || (isLow && !isOpus && !isHydrogen)) {
            return 2
        }
        if ((isNeon && isMedium) || (isSonnet && isMedium) || (isOpus && isLow) || (isHydrogen && isLow)) {
            return 3
        }
        return 99
    }

    private fun btwBaseFamilyKey(option: ModelOption, options: List<ModelOption>): String {
        val full = normalizeDisplayName(displayName(option.id, options))
        val openParen = full.lastIndexOf('(')
        if (openParen > 0 && full.endsWith(')')) {
            return full.substring(0, openParen).trim().lowercase()
        }
        var id = option.id.trim().lowercase()
        for (suffix in listOf("-ultra", "-max", "-xhigh", "-extra-high", "-high", "-medium", "-low", "-minimal", "-none")) {
            if (id.endsWith(suffix)) {
                id = id.removeSuffix(suffix)
                break
            }
        }
        return id
    }

    fun modelFamilies(options: List<ModelOption> = emptyList(), provider: String? = null): List<ModelFamily> {
        val filteredOptions = options.filterNot { isExcludedPickerModelId(it.id) }
        val effective = if (filteredOptions.isEmpty()) fallbackOptions() else filteredOptions
        val familyMap = mutableMapOf<String, Triple<String, String, MutableList<ModelVariant>>>()
        val familyOrder = mutableListOf<String>()

        for (opt in effective) {
            val fullName = if (opt.name.isBlank()) displayName(opt.id, options) else normalizeDisplayName(opt.name)
            val p = opt.provider.lowercase()
            val familyProvider = when {
                isClaude(opt.id) || p == "claude" -> "claude"
                p == "orchestrator" || providerKind(opt.id) == "orchestrator" ||
                    fullName.lowercase().startsWith("orchestrator") -> "orchestrator"
                p == "gemini" || opt.id.contains("gemini", ignoreCase = true) -> "gemini"
                else -> "other"
            }
            var familyName = fullName
            var variantLabel = "默认".loc
            if (familyProvider == "orchestrator") {
                val (modelName, effort) = parseOrchestratorName(fullName, opt.id)
                familyName = if (modelName.isEmpty()) "Orchestrator" else "Orchestrator ($modelName)"
                if (effort != null) {
                    variantLabel = effort.englishLabel
                }
            } else {
                val openParen = fullName.lastIndexOf('(')
                if (openParen > 0 && fullName.endsWith(')')) {
                    familyName = fullName.substring(0, openParen).trim()
                    variantLabel = fullName.substring(openParen + 1, fullName.length - 1).trim()
                }
            }
            val variant = ModelVariant(
                id = opt.id,
                label = variantLabel,
                rawName = fullName,
                tag = opt.tag,
                quotaPool = opt.quotaPool
            )
            if (!familyMap.containsKey(familyName)) {
                familyOrder.add(familyName)
                familyMap[familyName] = Triple(familyName, familyProvider, mutableListOf(variant))
            } else {
                familyMap[familyName]?.third?.add(variant)
            }
        }

        val all = familyOrder.mapNotNull { key ->
            familyMap[key]?.let { (name, prov, variants) ->
                ModelFamily(id = key, name = name, provider = prov, variants = variants)
            }
        }.withIndex().sortedWith(
            compareBy<IndexedValue<ModelFamily>> { providerSortRank(it.value.provider) }
                .thenBy { it.index }
        ).map { it.value }
        val target = provider?.lowercase()?.trim().orEmpty()
        if (target.isEmpty()) return all
        val filtered = all.filter { it.provider.lowercase() == target }
        return if (filtered.isEmpty()) all else filtered
    }

    /** 输入框上方胶囊的文字：只有厂商名，保持简洁。 */
    fun providerLabel(modelId: String): String = when (providerKind(modelId)) {
        "claude" -> "Claude"
        "orchestrator" -> "Orchestrator"
        "other" -> "GPT"
        else -> "Gemini"
    }

    /**
     * 单击胶囊在两个常用模型之间快速切换：
     * 当前是常用模型 1 -> 切到常用模型 2；
     * 当前是常用模型 2 或长按选中的其他模型 -> 切回常用模型 1。
     */
    fun toggleFavoriteTarget(
        current: String,
        favorite1: String,
        favorite2: String
    ): String {
        val f1 = favorite1.trim()
        val f2 = favorite2.trim()
        if (f1.isEmpty()) return f2.ifEmpty { current }
        if (f2.isEmpty()) return f1
        return if (current.equals(f1, ignoreCase = true)) f2 else f1
    }

    /** 校验并修正常用模型：已保存模型不在实时目录时自动替换为可用模型（尽量避开 avoid）。 */
    fun validatedFavorite(
        saved: String,
        fallback: String,
        avoid: String? = null,
        catalog: ModelsResponse
    ): String {
        if (!catalog.live || catalog.models.isEmpty()) return saved
        val selectable = catalog.models.filterNot { isExcludedPickerModelId(it.id) }
        if (selectable.isEmpty()) return saved
        if (selectable.any { it.id == saved }) return saved
        val differsFromAvoid: (String) -> Boolean = { id ->
            avoid.isNullOrBlank() || !id.equals(avoid, ignoreCase = true)
        }
        val savedProvider = providerKind(saved)
        catalog.defaults[savedProvider]?.takeIf { def ->
            selectable.any { it.id == def } && differsFromAvoid(def)
        }?.let { return it }
        if (selectable.any { it.id == fallback } && differsFromAvoid(fallback)) {
            return fallback
        }
        selectable.firstOrNull { differsFromAvoid(it.id) }?.id?.let { return it }
        return selectable.firstOrNull()?.id ?: saved
    }

    /** 胶囊点击后要切到的默认模型：Ultra 账号在 Gemini → Claude → Orchestrator 间循环；否则 Gemini ↔ Claude。 */
    fun toggleTarget(
        current: String,
        geminiDefault: String,
        claudeDefault: String,
        orchestratorDefault: String = FALLBACK_ORCHESTRATOR,
        hasOrchestrator: Boolean = false
    ): String = when (providerKind(current)) {
        "gemini" -> claudeDefault
        "claude" -> if (hasOrchestrator) orchestratorDefault else geminiDefault
        else -> geminiDefault
    }

    private fun resolvedPlannerModelId(orchestratorId: String): String? {
        val lower = orchestratorId.trim().lowercase()
        if (lower.isEmpty()) return null
        when (lower) {
            "gemini-pro-orchestrator-neon", "orchestrator-neon" -> return "gemini-4-neon-high"
            "gemini-pro-orchestrator", "gemini-pro-coordinator", "orchestrator-carbon" -> return "gemini-4-carbon-high"
            "gemini-pro-orchestrator-argon", "orchestrator-argon" -> return "gemini-4-argon-high"
            "gemini-pro-orchestrator-helium", "orchestrator-helium" -> return "gemini-helium-high"
        }
        val prefix = "gemini-pro-orchestrator-"
        if (!lower.startsWith(prefix)) return null
        val rest = lower.removePrefix(prefix)
        val suffixes = listOf(
            "-ultra" to "ultra",
            "-max" to "max",
            "-extra-high" to "xhigh",
            "-xhigh" to "xhigh",
            "-high" to "high",
            "-medium" to "medium",
            "-low" to "low",
            "-minimal" to "minimal",
            "-none" to "none"
        )
        var basePart = ""
        var normEffort = ""
        for ((suffix, norm) in suffixes) {
            if (rest.endsWith(suffix) && rest.length > suffix.length) {
                basePart = rest.removeSuffix(suffix)
                normEffort = norm
                break
            }
        }
        if (basePart.isEmpty() || normEffort.isEmpty()) return null
        return when (basePart) {
            "neon", "carbon", "argon", "hydrogen" -> "gemini-4-$basePart-$normEffort"
            "helium" -> "gemini-helium-$normEffort"
            "opus-5-5", "sonnet-5-5" -> "claude-$basePart-$normEffort"
            else -> null
        }
    }

    private fun splitModelBaseAndEffort(id: String): Pair<String, String> {
        val rawLower = id.trim().lowercase()
        val lower = if (rawLower.endsWith("-effort") && rawLower.length > "-effort".length) {
            rawLower.removeSuffix("-effort")
        } else {
            rawLower
        }
        val suffixes = listOf(
            "-ultra" to "ultra",
            "-max" to "max",
            "-extra-high" to "xhigh",
            "-xhigh" to "xhigh",
            "-high" to "high",
            "-medium" to "medium",
            "-low" to "low",
            "-minimal" to "minimal",
            "-none" to "none"
        )
        for ((suffix, norm) in suffixes) {
            if (lower.endsWith(suffix) && lower.length > suffix.length) {
                return lower.removeSuffix(suffix) to norm
            }
        }
        return lower to ""
    }

    private fun effortFallbackOrder(effort: String): List<String> = when (effort.lowercase()) {
        "ultra" -> listOf("max", "xhigh", "high", "medium", "low", "minimal", "none")
        "max" -> listOf("xhigh", "high", "ultra", "medium", "low", "minimal", "none")
        "xhigh" -> listOf("high", "max", "medium", "ultra", "low", "minimal", "none")
        "high" -> listOf("medium", "xhigh", "max", "low", "ultra", "minimal", "none")
        "medium" -> listOf("high", "low", "xhigh", "minimal", "max", "ultra", "none")
        "low" -> listOf("medium", "minimal", "high", "none", "xhigh", "max", "ultra")
        "minimal" -> listOf("low", "none", "medium", "high", "xhigh", "max", "ultra")
        "none" -> listOf("minimal", "low", "medium", "high", "xhigh", "max", "ultra")
        else -> listOf("high", "medium", "xhigh", "max", "ultra", "low", "minimal", "none")
    }

    /**
     * 校验会话当前选中模型是否仍在实时可选目录中；若因账号降级（如 Pro -> Free）或切号不可用，
     * 按「同家族就近档位 -> 同厂商实时默认 -> 首选常用模型 -> 网关全局默认」自动回落。
     * 非实时目录（离线/冷启动）不做任何改动。
     */
    fun validatedActive(
        model: String,
        favorite1: String,
        catalog: ModelsResponse?
    ): String {
        val trimmed = model.trim()
        if (trimmed.isEmpty() || catalog == null || !catalog.live || catalog.models.isEmpty()) {
            return model
        }
        val selectable = catalog.models.filterNot { isExcludedPickerModelId(it.id) }
        if (selectable.isEmpty()) return model

        selectable.firstOrNull { it.id.equals(trimmed, ignoreCase = true) }?.let { return it.id }

        val candidateHint = resolvedPlannerModelId(trimmed) ?: trimmed
        selectable.firstOrNull { it.id.equals(candidateHint, ignoreCase = true) }?.let { return it.id }

        val (base, effort) = splitModelBaseAndEffort(candidateHint)
        if (base.isNotEmpty()) {
            if (effort.isNotEmpty()) {
                selectable.firstOrNull { opt ->
                    val (oBase, oEff) = splitModelBaseAndEffort(opt.id)
                    oBase == base && oEff == effort
                }?.let { return it.id }
            }
            for (wantEffort in effortFallbackOrder(effort)) {
                selectable.firstOrNull { opt ->
                    val (oBase, oEff) = splitModelBaseAndEffort(opt.id)
                    oBase == base && oEff == wantEffort
                }?.let { return it.id }
            }
            selectable.firstOrNull { splitModelBaseAndEffort(it.id).first == base }?.let { return it.id }
        }

        val targetProvider = providerKind(candidateHint)
        val fav1 = favorite1.trim()
        if (targetProvider != "orchestrator" && targetProvider != "other") {
            if (fav1.isNotEmpty()) {
                selectable.firstOrNull { opt ->
                    opt.id.equals(fav1, ignoreCase = true) &&
                        (opt.provider.equals(targetProvider, ignoreCase = true) || providerKind(opt.id) == targetProvider)
                }?.let { return it.id }
            }
            catalog.defaults[targetProvider]?.let { def ->
                selectable.firstOrNull { it.id.equals(def, ignoreCase = true) }?.let { return it.id }
            }
            selectable.firstOrNull { opt ->
                val k = providerKind(opt.id)
                k != "orchestrator" && (opt.provider.equals(targetProvider, ignoreCase = true) || k == targetProvider)
            }?.let { return it.id }
        }

        if (fav1.isNotEmpty()) {
            selectable.firstOrNull { it.id.equals(fav1, ignoreCase = true) }?.let { return it.id }
        }
        for (prov in listOf("gemini", "claude")) {
            catalog.defaults[prov]?.let { def ->
                selectable.firstOrNull { it.id.equals(def, ignoreCase = true) }?.let { return it.id }
            }
        }
        return selectable.firstOrNull()?.id ?: model
    }

    /**
     * 网关推送的 activeModel 如何落到界面状态：
     * - 为空：保持当前（若实时目录已就绪仍会校验可用性）；
     * - 拿到裸枚举（MODEL_...）：优先查实时目录与静态枚举映射；
     * - 传入实时目录（`catalog.live == true`）且目标模型已不可用时，自动回落至当前账号可用模型。
     */
    fun resolveActive(
        raw: String?,
        current: String,
        geminiDefault: String,
        claudeDefault: String,
        orchestratorDefault: String = FALLBACK_ORCHESTRATOR,
        catalog: ModelsResponse? = null
    ): String {
        val value = raw?.trim().orEmpty()
        if (value.isEmpty()) {
            return validatedActive(current, favorite1 = geminiDefault, catalog = catalog)
        }
        val resolved = if (value.startsWith("MODEL_", ignoreCase = true)) {
            catalog?.models?.firstOrNull { it.enum.equals(value, ignoreCase = true) }?.id
                ?: STATIC_ID_BY_ENUM[value.uppercase()]
                ?: when (providerKind(value)) {
                    "claude" -> claudeDefault
                    "orchestrator" -> orchestratorDefault
                    else -> geminiDefault
                }
        } else {
            value
        }
        return validatedActive(resolved, favorite1 = geminiDefault, catalog = catalog)
    }

    /** 设置里保存的默认模型已不在实时列表时，换成网关建议的默认值。 */
    fun validated(saved: String, provider: String, catalog: ModelsResponse): String {
        if (!catalog.live) return saved
        if (catalog.models.any { it.id == saved && it.provider == provider }) return saved
        return catalog.defaults[provider]
            ?: catalog.models.firstOrNull { it.provider == provider }?.id
            ?: saved
    }
}

// endregion

// region 斜杠命令

/** 网关 /gateway/slash-commands 返回的一项。发送时只需把 [name] 带回去，网关会补全权威定义。 */
@Serializable
data class SlashCommandOption(
    val name: String = "",
    val title: String = "",
    val description: String = "",
    val icon: String? = null,
    /** "system" 系统命令 | "skill" 技能。 */
    val kind: String = "system",
    val definitionPath: String? = null,
    /** 网关统计的历史调用次数（含桌面端、CLI 与手机端实时调用）。 */
    val usageCount: Int = 0
)

@Serializable
data class SlashCommandsResponse(val commands: List<SlashCommandOption> = emptyList())

/** 光标处命中的 "/xxx" 斜杠命令片段范围与筛选关键字。 */
data class SlashQueryMatch(
    val slashIndex: Int,
    val endIndex: Int,
    val query: String
)

/** 输入框里 "/xxx" 的筛选规则（纯函数，支持光标任意位置与尾部检测，便于单测）。 */
object SlashCommandFilter {
    /**
     * 检测光标位置（默认为文本末尾）是否正在键入 "/xxx" 斜杠命令；若命中则返回范围与筛选关键字（不含 "/"），否则返回 null。
     * 支持空框输入、文本末尾输入，也支持已有文本时把光标移到最前面或中间补打 "/"（如 "/帮我..."、"/go帮我..."、"hello /pl world"）。
     * 为避免误触 URL（https://...）、文件路径（/Users/foo 或光标在 /|Users/foo）或英文斜杠词组（Go/Rust），
     * "/" 前紧邻 ASCII 字母数字或路径符号、或紧随光标后的连续非空白词内仍包含 "/" 时不触发。
     */
    private fun alignCursorToCharBoundary(input: String, offset: Int): Int {
        var idx = offset.coerceIn(0, input.length)
        if (idx > 0 && idx < input.length &&
            Character.isHighSurrogate(input[idx - 1]) &&
            Character.isLowSurrogate(input[idx])
        ) {
            idx++
        }
        return idx
    }

    fun match(input: String, cursorOffset: Int = input.length): SlashQueryMatch? {
        val cursor = alignCursorToCharBoundary(input, cursorOffset)
        val prefix = input.substring(0, cursor)
        val slashIdx = prefix.lastIndexOf('/')
        if (slashIdx < 0) return null
        val query = prefix.substring(slashIdx + 1)
        if (query.any { it.isWhitespace() }) return null
        if (slashIdx > 0 && isDisallowedBeforeSlash(prefix[slashIdx - 1])) return null
        if (looksLikeUnixPathContinuation(input, cursor)) return null
        return SlashQueryMatch(slashIndex = slashIdx, endIndex = cursor, query = query)
    }

    fun queryOf(input: String): String? = match(input, input.length)?.query

    fun queryOf(input: String, cursorOffset: Int): String? = match(input, cursorOffset)?.query

    /**
     * 选中命令后，仅剥离光标处触发菜单的 "/xxx" 片段，清理多余相邻水平空格并完整保留前后正文。
     * 返回 (清理后的正文, 新的光标位置)。
     */
    fun stripQuery(input: String, cursorOffset: Int = input.length): Pair<String, Int> {
        val cursor = alignCursorToCharBoundary(input, cursorOffset)
        val m = match(input, cursor) ?: return input to cursor
        val before = input.substring(0, m.slashIndex)
        val after = input.substring(m.endIndex)

        if (after.isEmpty() || after.startsWith('\n')) {
            val trimmedBefore = before.trimEnd(' ', '\t')
            return (trimmedBefore + after) to trimmedBefore.length
        }
        if (before.isEmpty() || before.endsWith('\n')) {
            val trimmedAfter = after.trimStart(' ', '\t')
            return (before + trimmedAfter) to before.length
        }

        val beforeEndsSpace = before.endsWith(' ') || before.endsWith('\t')
        val afterStartsSpace = after.startsWith(' ') || after.startsWith('\t')
        if (beforeEndsSpace && afterStartsSpace) {
            val trimmedAfter = after.trimStart(' ', '\t')
            return (before + trimmedAfter) to before.length
        }
        return (before + after) to before.length
    }

    /** 选中命令后，仅剥离输入框末尾触发菜单的 "/xxx" 片段（及紧邻其前的水平空格），完整保留此前已输入的正文。 */
    fun stripTrailingQuery(input: String): String = stripQuery(input, input.length).first

    /**
     * 检测光标紧邻前方是否正在键入 "@xxx" 上下文引用（自动避开 user@domain.com 邮箱误触）。
     */
    fun atMentionQuery(input: String, cursorOffset: Int = input.length): String? {
        val cursor = alignCursorToCharBoundary(input, cursorOffset)
        val prefix = input.substring(0, cursor)
        val atIdx = trailingAtIndex(prefix) ?: return null
        return prefix.substring(atIdx + 1)
    }

    /**
     * 选中 @ 引用条目后，仅剥离光标前的 "@xxx" 片段，保留光标前后全部正文并返回新的光标位置。
     */
    fun stripActiveAtMention(input: String, cursorOffset: Int = input.length): Pair<String, Int> {
        val cursor = alignCursorToCharBoundary(input, cursorOffset)
        val prefix = input.substring(0, cursor)
        val suffix = input.substring(cursor)
        val atIdx = trailingAtIndex(prefix) ?: return input to cursor
        var head = prefix.substring(0, atIdx)
        if (suffix.isEmpty() || suffix[0].isWhitespace()) {
            head = head.trimEnd(' ', '\t')
        }
        return (head + suffix) to head.length
    }

    private fun trailingAtIndex(prefix: String): Int? {
        val atIdx = prefix.lastIndexOf('@')
        if (atIdx < 0) return null
        val rest = prefix.substring(atIdx + 1)
        if (rest.any { it.isWhitespace() }) return null
        if (atIdx > 0) {
            val prev = prefix[atIdx - 1]
            if (prev.code < 128 && prev.isLetterOrDigit()) return null
            if (prev == '@' || prev == '.' || prev == '_' || prev == '-') return null
        }
        return atIdx
    }

    private fun looksLikeUnixPathContinuation(input: String, cursorOffset: Int): Boolean {
        if (cursorOffset >= input.length) return false
        var idx = cursorOffset
        while (idx < input.length && !input[idx].isWhitespace()) {
            if (input[idx] == '/') return true
            idx++
        }
        return false
    }

    private fun isDisallowedBeforeSlash(ch: Char): Boolean {
        if (ch.code < 128 && (ch.isLetterOrDigit())) return true
        return ch == '/' || ch == ':' || ch == '.' || ch == '~' || ch == '_' || ch == '-'
    }

    /**
     * 把 "/plan 帮我规划" 拆成（命令，"帮我规划"）；开头不是已知命令（或命令列表还没加载）时原样返回。
     */
    fun splitPrefix(text: String, commands: List<SlashCommandOption>): Pair<SlashCommandOption?, String> {
        val (matched, rest) = splitLeadingCommands(text, commands)
        return matched.firstOrNull() to rest
    }

    /**
     * 把 "/teamwork /goal 帮我规划" 循环拆成（有序去重命令列表，"帮我规划"）。
     * 用于队列里的「编辑 / 立即发送」：队列显示的是服务端生成的显示文本，需要还原成「多命令 + 文本」。
     */
    fun splitLeadingCommands(text: String, commands: List<SlashCommandOption>): Pair<List<SlashCommandOption>, String> {
        if (commands.isEmpty()) return emptyList<SlashCommandOption>() to text
        var remaining = text
        val matched = mutableListOf<SlashCommandOption>()
        val seen = mutableSetOf<String>()
        while (remaining.startsWith("/")) {
            val firstToken = remaining.substring(1).takeWhile { !it.isWhitespace() }
            if (firstToken.isEmpty()) break
            val command = commands.firstOrNull { it.name == firstToken } ?: break
            if (seen.add(command.name)) {
                matched.add(command)
            }
            remaining = remaining.substring(1 + firstToken.length).trimStart()
        }
        return matched to (if (matched.isEmpty()) text else remaining)
    }

    /** 拼装本地乐观气泡与排队条目的展示文案（与 language_server 生成的 "/cmd1 /cmd2 正文" 对齐）。 */
    fun displayText(commands: List<String>, bodyText: String): String {
        val prefix = commands.map { it.trim() }.filter { it.isNotEmpty() }.joinToString(" ") { "/$it" }
        if (prefix.isEmpty()) return bodyText
        return if (bodyText.isEmpty()) prefix else "$prefix $bodyText"
    }

    /**
     * 解析手动键入的 `/btw` 指令（不区分大小写，支持 `/btw` 单独成句或后接空格/换行/制表符）；
     * 不匹配时返回 null，匹配时返回去除首尾空白后的旁路问题正文（纯 `/btw` 返回 `""`）。
     */
    fun parseTypedBtw(text: String): String? {
        val trimmed = text.trim()
        if (trimmed.length < 4) return null
        if (!trimmed.substring(0, 4).equals("/btw", ignoreCase = true)) return null
        if (trimmed.length == 4) return ""
        if (!trimmed[4].isWhitespace()) return null
        return trimmed.substring(4).trim()
    }

    /** 名称前缀命中优先，其次名称/标题/描述包含；保持原有顺序。 */
    fun filter(all: List<SlashCommandOption>, query: String): List<SlashCommandOption> {
        val q = query.trim().lowercase()
        if (q.isEmpty()) return all
        val prefix = all.filter { it.name.lowercase().startsWith(q) }
        val rest = all.filter {
            it !in prefix && (it.name.lowercase().contains(q) || it.title.lowercase().contains(q) || it.description.lowercase().contains(q))
        }
        return prefix + rest
    }
}

/** 用户消息中引用的斜杠命令 / 技能（由网关从 trajectory.userInput.items 提取）。 */
@Serializable
data class SlashCommandMention(
    val name: String = "",
    val icon: String? = null,
    val kind: String = "skill",
    val definitionPath: String? = null
)

/** 桌面端（Antigravity Desktop）斜杠命令与技能图标矢量目录（统一归一化到 0..960 坐标系，仅含 M/L/Q/Z 指令）。 */
object SlashCommandIconCatalog {
    val defaultSystemIcons: Map<String, String> = mapOf(
        "grill-me" to "forum",
        "plan" to "ballot",
        "goal" to "timer",
        "compact" to "collapse_all",
        "schedule" to "schedule",
        "automation" to "schedule",
        "browser" to "language",
        "teamwork" to "graph_2",
        "swarm" to "swarm_bee",
        "learn" to "lightbulb_2",
        "boost" to "bolt",
        "btw" to "chat_add_on"
    )

    val svgPaths: Map<String, String> = mapOf(
        "forum" to "M852.31 826.15 L710.77 684.61 L320 684.61 Q290.81 684.61 270.02 663.82 Q249.23 643.03 249.23 613.84 L249.23 589.23 L684.62 589.23 Q714.45 589.23 735.69 567.99 Q756.93 546.75 756.93 516.92 L756.93 240 L781.54 240 Q810.73 240 831.52 260.79 Q852.31 281.58 852.31 310.77 L852.31 826.15 Z M167.69 505.85 L224.31 449.23 L604.62 449.23 Q610.01 449.23 613.47 445.77 Q616.93 442.31 616.93 436.92 L616.93 172.31 Q616.93 166.92 613.47 163.46 Q610.01 160 604.62 160 L180 160 Q174.61 160 171.15 163.46 Q167.69 166.92 167.69 172.31 L167.69 505.85 Z M107.69 650.77 L107.69 172.31 Q107.69 142.48 128.93 121.24 Q150.17 100 180 100 L604.62 100 Q634.45 100 655.69 121.24 Q676.93 142.48 676.93 172.31 L676.93 436.92 Q676.93 466.75 655.69 487.99 Q634.45 509.23 604.62 509.23 L249.23 509.23 L107.69 650.77 Z",
        "code_blocks" to "M384 610.15 L426.15 567.38 L338.77 480 L425.77 393 L383.62 350.23 L253.85 480 L384 610.15 Z M576 610.15 L706.15 480 L576 349.85 L533.85 392.62 L621.23 480 L533.85 567.38 L576 610.15 Z M212.31 820 Q182 820 161 799 Q140 778 140 747.69 L140 212.31 Q140 182 161 161 Q182 140 212.31 140 L747.69 140 Q778 140 799 161 Q820 182 820 212.31 L820 747.69 Q820 778 799 799 Q778 820 747.69 820 L212.31 820 Z M212.31 760 L747.69 760 Q752.31 760 756.15 756.15 Q759.99 752.3 760 747.69 L760 212.31 Q760 207.69 756.15 203.85 Q752.3 200.01 747.69 200 L212.31 200 Q207.69 200 203.85 203.85 Q200.01 207.7 200 212.31 L200 747.69 Q200 752.31 203.85 756.15 Q207.7 759.99 212.31 760 Z",
        "ballot" to "M480 400 L672.31 400 L672.31 340 L480 340 L480 400 Z M480 620 L672.31 620 L672.31 560 L480 560 L480 620 Z M405.73 415.73 Q424.61 396.85 424.61 370 Q424.61 343.15 405.73 324.27 Q386.85 305.39 360 305.39 Q333.15 305.39 314.27 324.27 Q295.39 343.15 295.39 370 Q295.39 396.85 314.27 415.73 Q333.15 434.61 360 434.61 Q386.85 434.61 405.73 415.73 Z M405.73 635.73 Q424.61 616.85 424.61 590 Q424.61 563.15 405.73 544.27 Q386.85 525.39 360 525.39 Q333.15 525.39 314.27 544.27 Q295.39 563.15 295.39 590 Q295.39 616.85 314.27 635.73 Q333.15 654.61 360 654.61 Q386.85 654.61 405.73 635.73 Z M212.31 820 Q182 820 161 799 Q140 778 140 747.69 L140 212.31 Q140 182 161 161 Q182 140 212.31 140 L747.69 140 Q778 140 799 161 Q820 182 820 212.31 L820 747.69 Q820 778 799 799 Q778 820 747.69 820 L212.31 820 Z M212.31 760 L747.69 760 Q752.31 760 756.15 756.15 Q759.99 752.3 760 747.69 L760 212.31 Q760 207.69 756.15 203.85 Q752.3 200.01 747.69 200 L212.31 200 Q207.69 200 203.85 203.85 Q200.01 207.7 200 212.31 L200 747.69 Q200 752.31 203.85 756.15 Q207.7 759.99 212.31 760 Z",
        "timer" to "M367.69 110 L367.69 50 L592.31 50 L592.31 110 L367.69 110 Z M450 552.31 L510 552.31 L510 327.69 L450 327.69 L450 552.3 Z M348 833.23 Q286.15 806.46 239.85 760.15 Q193.55 713.84 166.77 652 Q139.99 590.16 140 520 Q140.01 449.84 166.77 388 Q193.53 326.16 239.85 279.85 Q286.17 233.54 348 206.77 Q409.83 180 480 180 Q540.08 180 595.73 200.38 Q651.38 220.76 699.08 258.76 L748.93 208.91 L791.08 251.06 L741.23 300.91 Q779.23 348.6 799.61 404.26 Q819.99 459.92 820 520 Q820 590.15 793.23 652 Q766.46 713.85 720.15 760.15 Q673.84 806.45 612 833.23 Q550.16 860.01 480 860 Q409.84 859.99 348 833.23 Z M678 718 Q760 636 760 520 Q760 404 678 322 Q596 240 480 240 Q364 240 282 322 Q200 404 200 520 Q200 636 282 718 Q364 800 480 800 Q596 800 678 718 Z",
        "collapse_all" to "M296 866.15 L253.85 824 L480 597.85 L706.15 824 L664 866.15 L480 682.15 L296 866.15 Z M480 362.15 L253.85 136 L296 93.85 L480 277.85 L664 93.85 L706.15 136 L480 362.15 Z",
        "schedule" to "M618.92 661.08 L661.07 618.93 L510 467.84 L510 280 L450 280 L450 492.15 L618.92 661.08 Z M480.07 860 Q401.23 860 331.87 830.08 Q262.51 800.16 211.18 748.87 Q159.85 697.58 129.93 628.24 Q100.01 558.9 100 480.07 Q99.99 401.24 129.92 331.87 Q159.85 262.5 211.13 211.19 Q262.41 159.88 331.76 129.94 Q401.11 100 479.93 100 Q558.75 100 628.13 129.92 Q697.51 159.84 748.81 211.13 Q800.11 262.42 830.06 331.76 Q860.01 401.1 860 479.93 Q859.99 558.76 830.08 628.13 Q800.17 697.5 748.87 748.82 Q697.57 800.14 628.24 830.07 Q558.91 860 480.07 860 Z M480 800 Q613 800 706.5 706.5 Q800 613 800 480 Q800 347 706.5 253.5 Q613 160 480 160 Q347 160 253.5 253.5 Q160 347 160 480 Q160 613 253.5 706.5 Q347 800 480 800 Z",
        "language" to "M332.5 830.04 Q263.15 800.08 211.54 748.46 Q159.93 696.84 129.96 627.5 Q99.99 558.16 100 479.69 Q100.01 401.22 129.96 332.19 Q159.91 263.16 211.54 211.54 Q263.17 159.92 332.5 129.96 Q401.83 100 480.31 100 Q558.79 100 627.81 129.96 Q696.83 159.92 748.46 211.54 Q800.09 263.16 830.04 332.19 Q859.99 401.22 860 479.69 Q860.01 558.16 830.04 627.5 Q800.07 696.84 748.46 748.46 Q696.85 800.08 627.81 830.04 Q558.77 860 480.31 860 Q401.85 860 332.5 830.04 Z M480 799.15 Q510.62 758.53 531.54 717.23 Q552.46 675.93 565.62 626.92 L394.38 626.92 Q408.3 677.46 428.84 718.77 Q449.38 760.08 480 799.15 Z M402.54 788.15 Q379.54 755.15 361.23 713.11 Q342.92 671.07 332.77 626.92 L197.08 626.92 Q228.77 689.23 282.08 731.61 Q335.39 773.99 402.54 788.15 Z M557.46 788.15 Q624.61 774 677.92 731.62 Q731.23 689.24 762.92 626.93 L627.23 626.93 Q615.15 671.47 596.84 713.51 Q578.53 755.55 557.45 788.16 Z M171.92 566.92 L320.62 566.92 Q316.85 544.61 315.16 523.19 Q313.47 501.77 313.46 480 Q313.45 458.23 315.15 436.81 Q316.85 415.39 320.61 393.08 L171.92 393.08 Q166.15 413.46 163.07 435.46 Q159.99 457.46 160 480 Q160.01 502.54 163.08 524.54 Q166.15 546.54 171.93 566.92 Z M380.61 566.92 L579.39 566.92 Q583.16 544.61 584.85 523.57 Q586.54 502.53 586.54 480 Q586.54 457.47 584.85 436.42 Q583.16 415.37 579.39 393.07 L380.61 393.07 Q376.84 415.38 375.15 436.42 Q373.46 457.46 373.46 480 Q373.46 502.54 375.15 523.58 Q376.84 544.62 380.61 566.93 Z M639.38 566.92 L788.08 566.92 Q793.85 546.54 796.93 524.54 Q800.01 502.54 800 480 Q799.99 457.46 796.92 435.46 Q793.85 413.46 788.07 393.08 L639.38 393.08 Q643.15 415.39 644.84 436.81 Q646.53 458.23 646.54 480 Q646.55 501.77 644.85 523.19 Q643.15 544.61 639.39 566.92 Z M627.23 333.08 L762.92 333.08 Q730.85 270 678.5 228.38 Q626.15 186.76 557.46 171.46 Q580.46 206.38 598.38 247.85 Q616.3 289.32 627.23 333.08 Z M394.38 333.08 L565.62 333.08 Q551.7 282.93 530.58 240.66 Q509.46 198.39 480 160.85 Q450.54 198.39 429.42 240.66 Q408.3 282.93 394.38 333.08 Z M197.07 333.08 L332.77 333.08 Q343.69 289.31 361.62 247.85 Q379.55 206.39 402.54 171.46 Q333.46 186.77 281.31 228.58 Q229.16 270.39 197.08 333.08 Z",
        "graph_2" to "M206.97 860 Q162.4 860 131.2 828.7 Q100 797.4 100 752.69 Q100 716.38 121.92 687.88 Q143.84 659.38 177.3 650.07 L177.3 557.68 Q177.3 513.07 208.84 481.53 Q240.38 449.99 285 450 L450 450 L450 309.92 Q416.54 300.61 394.62 272.11 Q372.7 243.61 372.7 207.3 Q372.7 162.59 403.9 131.29 Q435.1 99.99 479.66 100 Q524.22 100.01 555.77 131.3 Q587.32 162.59 587.31 207.31 Q587.31 243.62 565.39 272.12 Q543.47 300.62 510 309.92 L510 450 L675 450 Q719.61 450 751.15 481.54 Q782.69 513.08 782.69 557.69 L782.69 650.08 Q816.15 659.39 838.07 687.89 Q859.99 716.39 860 752.69 Q860 797.4 828.46 828.7 Q796.92 860 752.35 860 Q707.78 860 676.58 828.7 Q645.38 797.4 645.38 752.69 Q645.38 716.38 667.3 687.88 Q689.22 659.38 722.68 650.07 L722.68 557.68 Q722.68 537.41 708.97 523.7 Q695.26 509.99 675 510 L510 510 L510 650.08 Q543.46 659.39 565.38 687.89 Q587.3 716.39 587.3 752.7 Q587.3 797.41 555.76 828.71 Q524.22 860.01 479.66 860 Q435.1 859.99 403.89 828.7 Q372.68 797.41 372.69 752.69 Q372.69 716.38 394.61 687.88 Q416.53 659.38 450 650.08 L450 510 L285 510 Q264.73 510 251.02 523.71 Q237.31 537.42 237.31 557.69 L237.31 650.08 Q270.77 659.39 292.69 687.89 Q314.61 716.39 314.61 752.7 Q314.61 797.41 283.07 828.71 Q251.53 860.01 206.97 860 Z M207.12 800 Q227 800 240.81 786.4 Q254.62 772.8 254.62 752.71 Q254.62 732.62 240.9 719 Q227.18 705.38 206.92 705.38 Q187.23 705.38 173.61 719.19 Q159.99 733 160 752.69 Q160.01 772.38 173.62 786.19 Q187.23 800 207.12 800 Z M479.81 800 Q499.69 800 513.5 786.4 Q527.31 772.8 527.31 752.71 Q527.31 732.62 513.6 719 Q499.89 705.38 479.62 705.38 Q459.93 705.38 446.31 719.19 Q432.69 733 432.69 752.69 Q432.69 772.38 446.31 786.19 Q459.93 800 479.81 800 Z M752.5 800 Q772.38 800 786.19 786.4 Q800 772.8 800 752.71 Q800 732.62 786.29 719 Q772.58 705.38 752.31 705.38 Q732.62 705.38 719 719.19 Q705.38 733 705.38 752.69 Q705.38 772.38 719 786.19 Q732.62 800 752.5 800 Z M479.81 254.62 Q499.69 254.62 513.5 241.02 Q527.31 227.42 527.31 207.33 Q527.31 187.24 513.6 173.62 Q499.89 160 479.62 160 Q459.93 160 446.31 173.81 Q432.69 187.62 432.69 207.31 Q432.69 227 446.31 240.81 Q459.93 254.62 479.81 254.62 Z",
        "lightbulb_2" to "M407.31 712.31 Q377.39 712.31 356.2 691.12 Q335.01 669.93 335 640 L335 576.15 Q280.69 539.84 250.35 482.69 Q220.01 425.54 220 360.38 Q220 251.84 295.73 175.92 Q371.46 100 480 100 Q588.54 100 664.27 175.73 Q740 251.46 740 360 Q740 425.54 709.65 482.38 Q679.3 539.22 625 576.15 L625 640 Q625 669.92 603.81 691.11 Q582.62 712.3 552.7 712.3 L407.31 712.3 Z M407.31 652.31 L552.69 652.31 Q558.08 652.31 561.54 648.85 Q565 645.39 565 640 L565 544.54 L594 524 Q634.62 495.62 657.31 452.31 Q680 409 680 360 Q680 277 621.5 218.5 Q563 160 480 160 Q397 160 338.5 218.5 Q280 277 280 360 Q280 409 302.69 452.31 Q325.38 495.62 366 524 L395 544.54 L395 640 Q395 645.39 398.46 648.85 Q401.92 652.31 407.31 652.31 Z M403.46 860 Q390.69 860 382.08 851.38 Q373.47 842.76 373.46 830 L373.46 800 L586.54 800 L586.54 830 Q586.54 842.77 577.92 851.38 Q569.3 859.99 556.54 860 L403.46 860 Z",
        "bolt" to "M422 728 L629 480 L469 480 L498 253 L313 520 L452 520 L422 728 Z M343.08 857.69 L383.08 580 L198.08 580 L527.69 104.23 L576.92 104.23 L537.31 420 L757.31 420 L392.31 857.69 L343.08 857.69 Z",
        "code" to "M320 706.15 L93.85 480 L320 253.85 L362.77 296.62 L178.77 480.62 L362.15 664 L320 706.15 Z M640 706.15 L597.23 663.38 L781.23 479.38 L597.85 296 L640 253.85 L866.15 480 L640 706.15 Z",
        "chat_add_on" to "M130 775.77 L130 202.31 Q130 172.48 151.24 151.24 Q172.48 130 202.31 130 L677.69 130 Q707.52 130 728.76 151.24 Q750 172.48 750 202.31 L750 401.85 Q742.5 400.62 735 400.31 Q727.5 400 720 400 Q712.5 400 705 400.31 Q697.5 400.62 690 401.85 L690 202.31 Q690 196.92 686.54 193.46 Q683.08 190 677.69 190 L202.31 190 Q196.92 190 193.46 193.46 Q190 196.92 190 202.31 L190 610 L481.85 610 Q480.62 617.5 480.31 625 Q480 632.5 480 640 Q480 647.5 480.31 655 Q480.62 662.5 481.85 670 L235.77 670 L130 775.77 Z M282.31 350 L597.69 350 L597.69 290 L282.31 290 L282.31 350 Z M282.31 510 L477.69 510 L477.69 450 L282.31 450 L282.31 510 Z M690 790 L690 670 L570 670 L570 610 L690 610 L690 490 L750 490 L750 610 L870 610 L870 670 L750 670 L750 790 L690 790 Z"
    )

    fun resolveIcon(name: String, icon: String?, kind: String?): String {
        val cleanName = name.trim()
        val trimmed = icon?.trim()
        if (cleanName.equals("swarm", ignoreCase = true) ||
            trimmed.equals("swarm_bee", ignoreCase = true) ||
            trimmed.equals("hub", ignoreCase = true)
        ) {
            return "swarm_bee"
        }
        if (!trimmed.isNullOrEmpty() && svgPaths.containsKey(trimmed)) {
            return trimmed
        }
        val sys = defaultSystemIcons[cleanName]
        if (sys != null) return sys
        return if (kind == "skill") "code_blocks" else "code"
    }
}

sealed interface SlashTextSegment {
    data class Text(val content: String) : SlashTextSegment
    data class Slash(val mention: SlashCommandMention) : SlashTextSegment
}

object SlashCommandTextTokenizer {
    private val unixRootDirs = setOf(
        "tmp", "var", "usr", "etc", "opt", "bin", "sbin", "dev",
        "home", "root", "proc", "sys", "vol1", "mnt", "media",
        "srv", "run", "users", "library", "system", "applications",
        "volumes", "private", "cores"
    )

    private val tokenRegex = Regex("""(^|\s)/([A-Za-z0-9_-]+)(?=$|\s)""")

    fun tokenize(
        text: String,
        mentions: List<SlashCommandMention> = emptyList(),
        availableCommands: List<SlashCommandOption> = emptyList()
    ): List<SlashTextSegment> {
        if (text.isEmpty() || !text.contains("/")) {
            return if (text.isEmpty()) emptyList() else listOf(SlashTextSegment.Text(text))
        }

        val lookup = mutableMapOf<String, SlashCommandMention>()
        for ((sysName, sysIcon) in SlashCommandIconCatalog.defaultSystemIcons) {
            lookup[sysName] = SlashCommandMention(name = sysName, icon = sysIcon, kind = "system")
        }
        for (cmd in availableCommands) {
            val icon = SlashCommandIconCatalog.resolveIcon(cmd.name, cmd.icon, cmd.kind)
            lookup[cmd.name] = SlashCommandMention(name = cmd.name, icon = icon, kind = cmd.kind, definitionPath = cmd.definitionPath)
        }
        for (m in mentions) {
            val icon = SlashCommandIconCatalog.resolveIcon(m.name, m.icon, m.kind)
            val defPath = m.definitionPath ?: lookup[m.name]?.definitionPath
            lookup[m.name] = SlashCommandMention(name = m.name, icon = icon, kind = m.kind, definitionPath = defPath)
        }

        val matches = tokenRegex.findAll(text).toList()
        if (matches.isEmpty()) return listOf(SlashTextSegment.Text(text))

        val segments = mutableListOf<SlashTextSegment>()
        var lastLocation = 0

        for (match in matches) {
            val wsGroup = match.groups[1]!!
            val nameGroup = match.groups[2]!!
            val cmdName = nameGroup.value
            val slashLocation = wsGroup.range.first + wsGroup.value.length

            val resolved: SlashCommandMention? = lookup[cmdName] ?: run {
                if (slashLocation == 0 &&
                    cmdName.lowercase() !in unixRootDirs &&
                    cmdName.firstOrNull()?.isLetter() == true
                ) {
                    SlashCommandMention(name = cmdName, icon = "code_blocks", kind = "skill")
                } else null
            }

            if (resolved == null) continue

            if (slashLocation > lastLocation) {
                val prefix = text.substring(lastLocation, slashLocation)
                if (prefix.isNotEmpty()) {
                    segments.add(SlashTextSegment.Text(prefix))
                }
            }
            segments.add(SlashTextSegment.Slash(resolved))

            var tokenEnd = nameGroup.range.last + 1
            if (tokenEnd < text.length) {
                val after = text.substring(tokenEnd)
                val mTrailing = Regex("""^[ \t]+(?=\r?\n)""").find(after)
                if (mTrailing != null) {
                    tokenEnd += mTrailing.value.length
                }
            }
            lastLocation = tokenEnd
        }

        if (lastLocation == 0) {
            return listOf(SlashTextSegment.Text(text))
        }
        if (lastLocation < text.length) {
            val tail = text.substring(lastLocation)
            if (tail.isNotEmpty()) {
                segments.add(SlashTextSegment.Text(tail))
            }
        }
        return segments
    }
}

// region 全局后台任务中心 (ListBackgroundTasks)

@Serializable
data class GlobalBackgroundTaskItem(
    val conversationId: String = "",
    val conversationTitle: String = "未命名会话".loc,
    val workspaceName: String? = null,
    val taskId: String = "",
    val stepIndex: Int = 0,
    val toolName: String? = null,
    val toolSummary: String? = null,
    val commandLine: String = "",
    val startTime: String? = null,
    val logUri: String? = null,
    val isDaemon: Boolean = false
) {
    val uniqueId: String get() = "$conversationId:$taskId:$stepIndex"

    val displayTitle: String
        get() {
            val s = toolSummary?.trim().orEmpty()
            if (s.isNotEmpty()) return s
            if (toolName == "schedule") return "定时任务".loc
            return if (isDaemon) "常驻守护进程".loc else "后台终端命令".loc
        }

    val elapsedText: String?
        get() {
            val raw = startTime?.trim().orEmpty()
            if (raw.isEmpty()) return null
            val epochMs = runCatching { java.time.Instant.parse(raw).toEpochMilli() }.getOrNull() ?: return null
            val sec = ((System.currentTimeMillis() - epochMs) / 1000L).coerceAtLeast(0L)
            if (sec < 60) return "${sec}s"
            val min = sec / 60
            if (min < 60) return "${min}m ${sec % 60}s"
            val hr = min / 60
            return "${hr}h ${min % 60}m"
        }
}

@Serializable
data class GlobalBackgroundTasksResponse(
    val tasks: List<GlobalBackgroundTaskItem> = emptyList()
)

@Serializable
data class BackgroundTaskLogResponse(
    val taskId: String = "",
    val logUri: String = "",
    val content: String = "",
    val truncated: Boolean = false,
    val sizeBytes: Long = 0L
)

// endregion

// region Swarm 蜂群协同 (对齐 internal/proxy/swarm.go)

@Serializable
data class SwarmBrief(
    val active: Boolean = false,
    val coordinatorId: String = "",
    val title: String = "",
    val phase: String = "",
    val headline: String = "",
    val workingCount: Int = 0,
    val totalMembers: Int = 0,
    val latestSeq: Int = 0,
    val attentionCount: Int = 0
) {
    val isLive: Boolean
        get() = active && (workingCount > 0 || attentionCount > 0)

    val isIdle: Boolean
        get() = active && workingCount == 0 && attentionCount == 0
}

data class SwarmBannerHideRecord(
    val hiddenAtSeq: Int,
    val allowAutoWakeOnActive: Boolean,
    val updatedAt: Long
)

/**
 * Pure policy governing manual hiding and auto-resurfacing of the top Swarm banner.
 * Idle banners are never auto-hidden; they stay visible until the user manually dismisses them.
 */
object SwarmBannerVisibilityPolicy {
    const val MAX_STORED_ENTRIES = 128

    fun makeHideRecord(brief: SwarmBrief, nowMs: Long = System.currentTimeMillis()): SwarmBannerHideRecord =
        SwarmBannerHideRecord(
            hiddenAtSeq = brief.latestSeq,
            allowAutoWakeOnActive = brief.isIdle,
            updatedAt = nowMs
        )

    fun shouldAutoWake(record: SwarmBannerHideRecord, brief: SwarmBrief): Boolean {
        if (!brief.active || !record.allowAutoWakeOnActive) return false
        return brief.isLive || brief.latestSeq > record.hiddenAtSeq
    }

    fun isHidden(record: SwarmBannerHideRecord?, brief: SwarmBrief?): Boolean {
        if (brief == null || !brief.active || record == null) return false
        if (shouldAutoWake(record, brief)) return false
        return true
    }

    fun pruned(
        map: Map<String, SwarmBannerHideRecord>,
        limit: Int = MAX_STORED_ENTRIES
    ): Map<String, SwarmBannerHideRecord> {
        if (map.size <= limit) return map
        val cap = limit.coerceAtLeast(1)
        return map.entries
            .sortedByDescending { it.value.updatedAt }
            .take(cap)
            .associate { it.key to it.value }
    }
}

@Serializable
data class SwarmMemberInfo(
    val name: String = "",
    val conversationId: String = "",
    val model: String = "",
    val role: String = "",
    val wakeMode: String = "",
    val waitSince: String? = null,
    val lastReadSeq: Int = 0,
    val lastNudgedSeq: Int = 0,
    val killed: Boolean = false,
    val status: String = "waiting", // working, waiting, killed, error, stuck
    val lastActivity: String? = null,
    val activityKind: String? = null,
    val steps: Int = 0,
    val posts: Int = 0,
    val lastPostSeq: Int = 0,
    val workspace: String? = null,
    val workspaceMode: String? = null,
    val roleWorker: Boolean = false,
    val unreadCount: Int = 0,
    val isCurrent: Boolean = false
)

@Serializable
data class SwarmBoardMessage(
    val seq: Int = 0,
    val agent: String = "",
    val text: String = "",
    val time: String = "",
    val channel: String? = null,
    val mentions: List<String> = emptyList()
)

@Serializable
data class SwarmViewPhase(
    val label: String = "",
    val index: Int = 0,
    val total: Int = 0
)

@Serializable
data class SwarmViewAttention(
    val id: String = "",
    val kind: String = "",
    val severity: String = "med",
    val title: String = "",
    val why: String? = null
)

@Serializable
data class SwarmViewWorkstream(
    val id: String = "",
    val title: String = "",
    val owners: List<String> = emptyList(),
    val state: String = "active",
    val note: String? = null
)

@Serializable
data class SwarmViewTextItem(
    val id: String = "",
    val text: String = ""
)

@Serializable
data class SwarmPlanGoal(
    val title: String = "",
    val line: String = ""
)

@Serializable
data class SwarmPlanThread(
    val id: String = "",
    val title: String = "",
    val goal: String = "",
    val tasks: List<String> = emptyList()
)

@Serializable
data class SwarmPlan(
    val goal: SwarmPlanGoal? = null,
    val tasks: Map<String, String> = emptyMap(),
    val threads: List<SwarmPlanThread> = emptyList()
)

@Serializable
data class SwarmViewThread(
    val id: String = "",
    val title: String = "",
    val goal: String = "",
    val now: String = "",
    val state: String = "",
    val workstreams: List<String> = emptyList(),
    val attention: List<String> = emptyList()
)

@Serializable
data class SwarmView(
    val version: String = "",
    val as_of_seq: Int = 0,
    val updated_at: String = "",
    val headline: String = "",
    val goal: SwarmPlanGoal? = null,
    val running_summary: String = "",
    val phase: SwarmViewPhase? = null,
    val attention: List<SwarmViewAttention> = emptyList(),
    val workstreams: List<SwarmViewWorkstream> = emptyList(),
    val threads: List<SwarmViewThread> = emptyList(),
    val now: Map<String, String> = emptyMap(),
    val milestones: List<SwarmViewTextItem> = emptyList(),
    val risks: List<SwarmViewTextItem> = emptyList()
)

@Serializable
data class SwarmSnapshot(
    val cascadeId: String = "",
    val coordinatorId: String = "",
    val title: String = "",
    val etag: String = "",
    val brief: SwarmBrief = SwarmBrief(),
    val members: List<SwarmMemberInfo> = emptyList(),
    val messages: List<SwarmBoardMessage> = emptyList(),
    val totalMessages: Int = 0,
    val hasMoreBefore: Boolean = false,
    val oldestSeq: Int = 0,
    val view: SwarmView? = null,
    val plan: SwarmPlan? = null
) {
    fun mergingMessages(incoming: SwarmSnapshot, isOlderPage: Boolean): SwarmSnapshot {
        val bySeq = LinkedHashMap<Int, SwarmBoardMessage>()
        messages.forEach { bySeq[it.seq] = it }
        incoming.messages.forEach { bySeq[it.seq] = it }
        val sorted = bySeq.values.sortedBy { it.seq }
        val maxWindow = 600
        val trimmed = sorted.size > maxWindow
        val merged = if (trimmed) sorted.takeLast(maxWindow) else sorted
        val mergedHasMore = trimmed || (if (isOlderPage) incoming.hasMoreBefore else hasMoreBefore)
        return SwarmSnapshot(
            cascadeId = incoming.cascadeId.ifBlank { cascadeId },
            coordinatorId = incoming.coordinatorId.ifBlank { coordinatorId },
            title = incoming.title.ifBlank { title },
            etag = incoming.etag.ifBlank { etag },
            brief = incoming.brief,
            members = incoming.members.ifEmpty { members },
            messages = merged,
            totalMessages = maxOf(incoming.totalMessages, sorted.size),
            hasMoreBefore = mergedHasMore,
            oldestSeq = merged.firstOrNull()?.seq ?: if (isOlderPage) incoming.oldestSeq else oldestSeq,
            view = incoming.view ?: view,
            plan = incoming.plan ?: plan
        )
    }
}

@Serializable
data class SwarmFeedbackRequest(
    val cascadeId: String,
    val coordinatorId: String? = null,
    val feedback: String
)

@Serializable
data class SwarmNudgeRequest(
    val cascadeId: String,
    val coordinatorId: String? = null,
    val workerName: String
)

// endregion

// region 插件与自动化 (对齐 internal/proxy/plugins.go 与 automations.go)

@Serializable
data class CascadePluginItem(
    val id: String = "",
    val catalogId: String? = null,
    val name: String = "",
    val description: String = "",
    val version: String? = null,
    val enabled: Boolean = false,
    val installed: Boolean = false,
    val blockedByOrgPolicy: Boolean = false,
    val needsReview: Boolean = false,
    val hasHooks: Boolean = false,
    val hooksJson: String? = null,
    val kind: String? = null,
    val icon: String? = null,
    val authStatus: String? = null,
    val authAction: String? = null,
    val authPlugin: String? = null,
    val authProvider: String? = null,
    val authMcpServer: String? = null,
    val authReason: String? = null,
    val accounts: List<String> = emptyList(),
    val updateAvailableVersion: String? = null,
    val updateCatalogId: String? = null,
    val webUiSidecarId: String? = null,
    val webUiLabel: String? = null
) {
    val effectiveId: String get() = id.ifBlank { name }
}

@Serializable
data class PluginUpdateItem(
    val id: String = "",
    val pluginId: String = "",
    val catalogId: String? = null,
    val name: String = "",
    val description: String = "",
    val installedVersion: String? = null,
    val availableVersion: String? = null,
    val kind: String? = null
) {
    val effectiveId: String get() = id.ifBlank { pluginId.ifBlank { name } }
    val upgradeTargetId: String get() = catalogId?.takeIf { it.isNotBlank() } ?: effectiveId
}

@Serializable
data class DismissPluginUpdatesRequest(
    val ids: List<String>
)

@Serializable
data class PluginAuthProviderItem(
    val id: String = "",
    val name: String = "",
    val plugin: String = "",
    val provider: String = "",
    val signedIn: Boolean = false,
    val identity: String? = null,
    val needsAuth: Boolean = false,
    val needsAuthReason: String? = null,
    val lastSignInError: String? = null,
    val setupUrl: String? = null,
    val setupInstructions: String? = null,
    val signInPending: Boolean = false,
    val accounts: List<PluginAuthAccountInfo> = emptyList()
) {
    val effectivePlugin: String get() = plugin.ifBlank { id.substringBefore(":", "") }
    val effectiveProvider: String get() = provider.ifBlank { if (id.contains(":")) id.substringAfter(":") else id.ifBlank { name } }
}

@Serializable
data class PluginPermissionGrantItem(
    val grant: String = "",
    val pluginId: String? = null,
    val plugin: String? = null,
    val description: String? = null,
    val action: String? = null,
    val actionLabel: String? = null,
    val resourceName: String? = null,
    val anyResource: Boolean = false,
    val scope: String = "",
    val projectId: String? = null,
    val projectName: String? = null
) {
    val uniqueKey: String get() = "$scope:${projectId.orEmpty()}:$grant"
    val displayTitle: String
        get() {
            if (!description.isNullOrBlank()) return description
            val p = plugin?.takeIf { it.isNotBlank() } ?: pluginId.orEmpty()
            val a = actionLabel?.takeIf { it.isNotBlank() } ?: action.orEmpty()
            return when {
                p.isNotBlank() && a.isNotBlank() -> "$p · $a"
                p.isNotBlank() -> p
                else -> grant
            }
        }
}

@Serializable
data class RevokePluginPermissionGrantRequest(
    val grant: String,
    val scope: String = "",
    val projectId: String? = null
)

@Serializable
data class PluginUIEntrypointItem(
    val id: String = "",
    val kind: String = "",
    val pluginId: String = "",
    val pluginName: String = "",
    val serverName: String = "",
    val toolName: String = "",
    val resourceUri: String = "",
    val sidecarId: String = "",
    val title: String = "",
    val description: String = "",
    val hasGlobal: Boolean = false,
    val hasAuxPane: Boolean = false,
    val globalTitle: String = "",
    val auxPaneTitle: String = "",
    val hideFloatingComposer: Boolean = false,
) {
    val displayTitle: String get() = globalTitle.ifBlank { title }.ifBlank { pluginName }.ifBlank { id }
    val isMcpApp: Boolean get() = kind == "mcp_app"
    val isSidecarWebUi: Boolean get() = kind == "sidecar_web_ui"
}

@Serializable
data class CascadePluginsResponse(
    val plugins: List<CascadePluginItem> = emptyList(),
    val providers: List<PluginAuthProviderItem> = emptyList(),
    val permissionGrants: List<PluginPermissionGrantItem> = emptyList(),
    val updates: List<PluginUpdateItem> = emptyList(),
    val uiEntrypoints: List<PluginUIEntrypointItem> = emptyList(),
    val adminControlsApplicable: Boolean = false,
    val marketplaceDisabled: Boolean = false,
    val pluginsDisabled: Boolean = false
)

@Serializable
data class PluginInstallRequest(
    val pluginId: String,
    val cascadeId: String? = null,
    val autoResume: Boolean = true,
    val isUpgrade: Boolean? = null
)

@Serializable
data class PluginInstallResponse(
    val status: String = "",
    val success: Boolean = false,
    val id: String = "",
    val pluginId: String = "",
    val installed: Boolean = false,
    val resumed: Boolean = false,
    val message: String = ""
)

@Serializable
data class AutomationSidecarItem(
    val id: String = "",
    val name: String = "",
    val description: String? = null,
    val status: String = "STOPPED", // READY, RUNNING, STOPPED, ERROR
    val cronExpression: String? = null,
    val timeZone: String? = null,
    val model: String? = null,
    val prompt: String? = null,
    val lastRunAt: String? = null,
    val nextRunAt: String? = null,
    val lastError: String? = null,
    val startTimeMs: String? = null,
    val enabled: Boolean = false,
    val starting: Boolean = false,
    val reuseConversation: Boolean = false,
    val workspaceUri: String? = null,
    val workspaceUris: List<String> = emptyList(),
    val projectId: String? = null,
    val projectName: String? = null,
    val accessGrants: List<String> = emptyList()
) {
    val targetSidecarId: String get() = id.ifBlank { name }
    val isRunning: Boolean get() = status.equals("RUNNING", ignoreCase = true) || status.equals("READY", ignoreCase = true) || enabled
}

@Serializable
data class AutomationEventItem(
    val id: String = "",
    val scheduleId: String = "",
    val sidecarId: String? = null,
    val conversationId: String? = null,
    val conversationExists: Boolean? = null,
    val conversationTitle: String? = null,
    val runStatus: String? = null,
    val timestamp: String = "",
    val status: String = "",
    val message: String? = null
) {
    val effectiveRunStatus: String
        get() = runStatus?.takeIf { it.isNotBlank() } ?: if (status.equals("error", ignoreCase = true)) "failed" else "ok"

    fun matches(sidecar: AutomationSidecarItem): Boolean {
        if (!sidecarId.isNullOrBlank()) {
            return sidecarId == sidecar.targetSidecarId
        }
        return scheduleId == sidecar.targetSidecarId || scheduleId == sidecar.name
    }
}

@Serializable
data class AutomationsResponse(
    val automations: List<AutomationSidecarItem> = emptyList(),
    val events: List<AutomationEventItem> = emptyList()
)

@Serializable
data class AutomationLogsResponse(
    val sidecarId: String = "",
    val filename: String = "sidecar.log",
    val files: List<String> = emptyList(),
    val logs: String = "",
    val truncated: Boolean = false
)

@Serializable
data class AutomationManageRequest(
    val sidecarId: String,
    val action: String
)

// region Workflow 模板 (跨端同步)

@Serializable
data class WorkflowTemplateRecord(
    val id: String = "",
    val title: String = "",
    val subtitle: String = "",
    val icon: String = "workflow",
    val color: String = "indigo",
    val templatePrompt: String = "",
    val inQuickMenu: Boolean = false
) {
    /** 展示用标题：未修改的系统内置模板规范中文键按当前语言动态本地化，用户自定义标题原样保留。 */
    fun localizedTitle(): String = WorkflowTemplateDefaults.localizedTitle(this)

    /** 展示用副标题：未修改的系统内置模板规范中文键按当前语言动态本地化，用户自定义副标题原样保留。 */
    fun localizedSubtitle(): String = WorkflowTemplateDefaults.localizedSubtitle(this)

    /** 填入输入框用的提示词：未修改的系统内置模板规范中文键按当前语言动态本地化，用户自定义提示词原样保留。 */
    fun localizedTemplatePrompt(): String = WorkflowTemplateDefaults.localizedPrompt(this)
}

@Serializable
data class WorkflowTemplatesResponse(
    val templates: List<WorkflowTemplateRecord> = emptyList(),
    val updatedAt: String? = null
)

@Serializable
data class WorkflowTemplatesUpdateRequest(
    val templates: List<WorkflowTemplateRecord>
)

object WorkflowTemplateDefaults {
    const val SLASH_ICON_PREFIX = "slash:"

    /** 从 Workflow 模板的 `icon` 字段提取对应的斜杠图标键（例如 `"slash:swarm_bee"` -> `"swarm_bee"`），无效或普通图标返回 null。 */
    fun slashIconKey(iconKey: String): String? {
        val trimmed = iconKey.trim()
        if (!trimmed.startsWith(SLASH_ICON_PREFIX, ignoreCase = true)) return null
        val raw = trimmed.substring(SLASH_ICON_PREFIX.length).trim()
        if (raw.isEmpty()) return null
        if (raw.equals("swarm_bee", ignoreCase = true) || raw.equals("hub", ignoreCase = true)) {
            return "swarm_bee"
        }
        if (SlashCommandIconCatalog.svgPaths.containsKey(raw)) return raw
        val lower = raw.lowercase()
        if (SlashCommandIconCatalog.svgPaths.containsKey(lower)) return lower
        return null
    }

    /** 将斜杠命令转换为 Workflow 模板可持久化的图标键（直接采用斜杠菜单中的真实图标，如 `/swarm` -> `"slash:swarm_bee"`）。 */
    fun slashWorkflowIconKey(command: SlashCommandOption): String {
        val lower = command.name.trim().lowercase()
        if (lower == "workflow" && !command.kind.equals("skill", ignoreCase = true)) {
            return "workflow"
        }
        val resolved = SlashCommandIconCatalog.resolveIcon(command.name, command.icon, command.kind)
        return "$SLASH_ICON_PREFIX$resolved"
    }

    /** 根据模板正文开头的 `/<cmd>` 推导对应的斜杠图标键（离线/未拉全量命令时仍可命中内置系统斜杠图标）。 */
    fun leadingSlashIconKey(
        templatePrompt: String,
        availableCommands: List<SlashCommandOption> = emptyList()
    ): String? {
        val extracted = extractLeadingSlashCommands(templatePrompt, availableCommands)
        val first = extracted?.first?.firstOrNull()
        if (first != null) {
            val key = slashWorkflowIconKey(first)
            return if (slashIconKey(key) != null) key else null
        }
        val trimmedStart = templatePrompt.trimStart()
        if (!trimmedStart.startsWith("/")) return null
        val token = trimmedStart.substring(1).takeWhile { !it.isWhitespace() }
        val lower = token.lowercase()
        if (lower.isEmpty() || lower.contains("/") || lower == "workflow") return null
        val sysIcon = SlashCommandIconCatalog.defaultSystemIcons[lower] ?: return null
        return "$SLASH_ICON_PREFIX$sysIcon"
    }

    fun normalizeIconKey(key: String): String {
        if (key == "star") return "build"
        val slashKey = slashIconKey(key)
        if (slashKey != null) return "$SLASH_ICON_PREFIX$slashKey"
        return key.ifBlank { "workflow" }
    }

    fun partition(list: List<WorkflowTemplateRecord>): List<WorkflowTemplateRecord> {
        val quick = list.filter { it.inQuickMenu }
        val more = list.filter { !it.inQuickMenu }
        return quick + more
    }

    /**
     * 将 Workflow 模板追加到已有输入文本末尾：
     * - 已有内容为空或仅空白/换行时直接填入模板；
     * - 已有非空正文时，去除末尾水平空格/制表符，如末尾尚无换行符则先补 `\n`，再追加模板；
     * - 返回拼接后的文本以及本次追加模板的起始字符偏移（用于仅在新追加片段中定位首个 `[占位符]`）。
     */
    fun appendToInput(existing: String, templatePrompt: String): Pair<String, Int> {
        if (templatePrompt.isEmpty()) return existing to existing.length
        if (existing.isBlank()) return templatePrompt to 0
        val trimmedRight = existing.trimEnd(' ', '\t')
        val prefix = if (trimmedRight.endsWith('\n')) trimmedRight else "$trimmedRight\n"
        return (prefix + templatePrompt) to prefix.length
    }

    /** 内置 `/btw` 兜底命令定义（冷启动尚未拉回 `/gateway/slash-commands` 时仍可稳定识别并挂载）。 */
    val fallbackBtwCommand: SlashCommandOption
        get() = SlashCommandOption(
            name = "btw",
            title = "旁路提问".loc,
            description = "不打断主线任务地独立旁问".loc,
            icon = "chat_add_on",
            kind = "system"
        )

    private val quickSlashSystemPriority: List<String> = listOf(
        "btw", "plan", "goal", "compact", "grill-me", "boost", "swarm", "schedule", "browser", "learn", "teamwork"
    )

    /** 判断命令是否为纯本地弹窗占位用的 `/workflow`（不带 `definitionPath`）。 */
    fun isSyntheticWorkflowCommand(cmd: SlashCommandOption): Boolean =
        cmd.name.equals("workflow", ignoreCase = true) && cmd.definitionPath.isNullOrBlank()

    /**
     * 供 Workflow 模板执行时解析前导斜杠命令：
     * - 命中已知系统命令或技能（跳过无 `definitionPath` 的内置 `/workflow`），返回待挂载命令列表及剩余正文；
     * - `/btw` 独占且即使命令列表尚未加载也通过兜底定义识别；
     * - 未命中时返回 null（沿用纯文本追加逻辑）。
     */
    fun extractLeadingSlashCommands(
        templatePrompt: String,
        availableCommands: List<SlashCommandOption>
    ): Pair<List<SlashCommandOption>, String>? {
        var remaining = templatePrompt.trimStart()
        if (!remaining.startsWith("/")) return null

        val byLower = LinkedHashMap<String, SlashCommandOption>()
        for (cmd in availableCommands) {
            val key = cmd.name.trim().lowercase()
            if (key.isNotEmpty() && !byLower.containsKey(key)) {
                byLower[key] = cmd
            }
        }
        if (!byLower.containsKey("btw")) {
            byLower["btw"] = fallbackBtwCommand
        }

        val matched = mutableListOf<SlashCommandOption>()
        val seen = HashSet<String>()
        while (remaining.startsWith("/")) {
            val afterSlash = remaining.substring(1)
            val token = afterSlash.takeWhile { !it.isWhitespace() }
            val lower = token.lowercase()
            if (lower.isEmpty() || lower.contains("/")) break
            val cmd = byLower[lower] ?: break
            if (isSyntheticWorkflowCommand(cmd)) break
            if (lower == "btw") {
                if (matched.isNotEmpty()) break
                matched.add(cmd)
                remaining = afterSlash.substring(token.length).trimStart()
                break
            }
            if (seen.add(lower)) {
                matched.add(cmd)
            }
            remaining = afterSlash.substring(token.length).trimStart()
        }
        if (matched.isEmpty()) return null
        return matched to remaining
    }

    /** 归一化编辑页可用的全量斜杠命令清单（确保 `/btw` 始终在列并按去重稳定排序）。 */
    fun allSlashPickerCommands(
        commands: List<SlashCommandOption>,
        localUsageCounts: Map<String, Int> = emptyMap()
    ): List<SlashCommandOption> {
        val dedup = mutableListOf<SlashCommandOption>()
        val seen = HashSet<String>()
        for (cmd in commands) {
            val key = cmd.name.trim().lowercase()
            if (key.isNotEmpty() && seen.add(key)) {
                dedup.add(cmd)
            }
        }
        if (seen.add("btw")) {
            dedup.add(0, fallbackBtwCommand)
        }
        return dedup.sortedWith(Comparator { a, b ->
            val ka = a.name.lowercase()
            val kb = b.name.lowercase()
            if ((ka == "btw") != (kb == "btw")) return@Comparator if (ka == "btw") -1 else 1
            val aIsSys = !a.kind.equals("skill", ignoreCase = true)
            val bIsSys = !b.kind.equals("skill", ignoreCase = true)
            if (aIsSys != bIsSys) return@Comparator if (aIsSys) -1 else 1
            val sa = a.usageCount + (localUsageCounts[ka] ?: 0) * 3
            val sb = b.usageCount + (localUsageCounts[kb] ?: 0) * 3
            if (sa != sb) return@Comparator sb.compareTo(sa)
            val pa = quickSlashSystemPriority.indexOf(ka).let { if (it < 0) Int.MAX_VALUE else it }
            val pb = quickSlashSystemPriority.indexOf(kb).let { if (it < 0) Int.MAX_VALUE else it }
            if (pa != pb) return@Comparator pa.compareTo(pb)
            ka.compareTo(kb)
        })
    }

    /** 编辑页正文框上方展示的「常用斜杠」Top N 胶囊候选（`/btw` 固定首位，其余按使用频次与核心系统命令排序）。 */
    fun quickSlashCandidates(
        commands: List<SlashCommandOption>,
        localUsageCounts: Map<String, Int> = emptyMap(),
        limit: Int = 6
    ): List<SlashCommandOption> {
        if (limit <= 0) return emptyList()
        return allSlashPickerCommands(commands, localUsageCounts)
            .filterNot { isSyntheticWorkflowCommand(it) }
            .sortedWith(Comparator { a, b ->
                val ka = a.name.lowercase()
                val kb = b.name.lowercase()
                if ((ka == "btw") != (kb == "btw")) return@Comparator if (ka == "btw") -1 else 1
                val sa = a.usageCount + (localUsageCounts[ka] ?: 0) * 3
                val sb = b.usageCount + (localUsageCounts[kb] ?: 0) * 3
                if (sa != sb) return@Comparator sb.compareTo(sa)
                val pa = quickSlashSystemPriority.indexOf(ka).let { if (it < 0) Int.MAX_VALUE else it }
                val pb = quickSlashSystemPriority.indexOf(kb).let { if (it < 0) Int.MAX_VALUE else it }
                if (pa != pb) return@Comparator pa.compareTo(pb)
                val aIsSys = !a.kind.equals("skill", ignoreCase = true)
                val bIsSys = !b.kind.equals("skill", ignoreCase = true)
                if (aIsSys != bIsSys) return@Comparator if (aIsSys) -1 else 1
                ka.compareTo(kb)
            })
            .take(limit)
    }

    /** 为斜杠命令匹配对应的真实斜杠图标与非洋红主题色（遵守禁用洋红色系规范）。 */
    fun recommendedStyle(command: SlashCommandOption): Pair<String, String> {
        val icon = slashWorkflowIconKey(command)
        val color = when (command.name.trim().lowercase()) {
            "btw" -> "indigo"
            "plan", "grill-me" -> "blue"
            "goal", "boost", "swarm" -> "orange"
            "compact", "schedule", "automation" -> "teal"
            "browser" -> "blue"
            "learn" -> "green"
            "teamwork", "workflow" -> "indigo"
            else -> if (command.kind.equals("skill", ignoreCase = true)) "teal" else "indigo"
        }
        return icon to color
    }

    /**
     * 编辑页点击常用斜杠胶囊或「全部斜杠」条目后更新表单状态：
     * - 新增且标题/正文均为空时：自动填标题、简介、正文 `/<name>`、对应斜杠图标/主题色并开启「加入长按快捷菜单」；
     * - 新增且仅填了标题/简介（正文为空且图标仍为默认 `workflow`）时：在填入 `/<name>` 的同时顺手切换为对应斜杠图标；
     * - 已有正文或编辑已有模板时：保留元信息，仅在正文前置插入 `/<name>`（若已在开头则去重不重复插）。
     */
    fun applyQuickSlashToDraft(
        command: SlashCommandOption,
        isNew: Boolean,
        id: String,
        title: String,
        subtitle: String,
        icon: String,
        color: String,
        templatePrompt: String,
        inQuickMenu: Boolean
    ): WorkflowTemplateRecord {
        val cleanName = command.name.trim().trimStart('/')
        if (cleanName.isEmpty()) {
            return WorkflowTemplateRecord(
                id = id, title = title, subtitle = subtitle, icon = icon, color = color, templatePrompt = templatePrompt, inQuickMenu = inQuickMenu
            )
        }
        val slashToken = "/$cleanName"
        val trimmedTitle = title.trim()
        val trimmedPrompt = templatePrompt.trim()
        val isPristineNew = isNew && trimmedTitle.isEmpty() && (trimmedPrompt.isEmpty() || trimmedPrompt == "/workflow 请使用 run_workflow")
        val (recIcon, recColor) = recommendedStyle(command)

        if (isPristineNew) {
            val autoTitle = when {
                cleanName.equals("btw", ignoreCase = true) -> "旁路提问".loc
                command.title.trim().isNotEmpty() -> command.title.trim()
                else -> slashToken
            }
            val autoSubtitle = command.description.trim().ifEmpty { slashToken }
            return WorkflowTemplateRecord(
                id = id,
                title = autoTitle,
                subtitle = autoSubtitle,
                icon = recIcon,
                color = recColor,
                templatePrompt = slashToken,
                inQuickMenu = true
            )
        }

        val nextPrompt = when {
            trimmedPrompt.isEmpty() -> slashToken
            trimmedPrompt.equals(slashToken, ignoreCase = true) -> templatePrompt
            trimmedPrompt.length > slashToken.length &&
                trimmedPrompt.startsWith(slashToken, ignoreCase = true) &&
                trimmedPrompt[slashToken.length].isWhitespace() -> templatePrompt
            else -> "$slashToken $trimmedPrompt"
        }
        val shouldAdoptStyle = isNew && trimmedPrompt.isEmpty() && icon == "workflow"
        val nextIcon = if (shouldAdoptStyle) recIcon else icon
        val nextColor = if (shouldAdoptStyle && color == "indigo") recColor else color

        return WorkflowTemplateRecord(
            id = id,
            title = title,
            subtitle = subtitle,
            icon = nextIcon,
            color = nextColor,
            templatePrompt = nextPrompt,
            inQuickMenu = inQuickMenu
        )
    }
    private data class BuiltinCanonicalSpec(
        val id: String,
        val titleKey: String,
        val subtitleKey: String,
        val promptKey: String,
        val icon: String,
        val color: String
    )

    private val builtinSpecs: List<BuiltinCanonicalSpec> = listOf(
        BuiltinCanonicalSpec(
            id = "code_review",
            titleKey = "并发代码审查",
            subtitleKey = "并行启动安全、性能、类型规范多角度 Sub-Agents 进行深度审计",
            promptKey = "/workflow 请使用 run_workflow 动态编排工作流，以 parallel 并发对 [模块/文件路径] 进行多维度审计（安全/性能/类型规范），并在最终阶段输出结构化修复建议。",
            icon = "security",
            color = "indigo"
        ),
        BuiltinCanonicalSpec(
            id = "test_and_fix",
            titleKey = "并发单测与故障修复",
            subtitleKey = "并行运行各模块单元测试，定位失败用例并尝试由子代理生成补丁",
            promptKey = "/workflow 请使用 run_workflow 编排自动化单测，以 parallel 同时运行 [测试目标或路径] 的单元测试，聚合失败信息并生成修复方案。",
            icon = "bug",
            color = "green"
        ),
        BuiltinCanonicalSpec(
            id = "research",
            titleKey = "多维度综合调研",
            subtitleKey = "分派多个子代理从技术实现、竞品方案、生产实践分头研究并归纳",
            promptKey = "/workflow 请使用 run_workflow 编排调研工作流，分派子代理分别调查 [调研主题] 的核心技术方案、竞品对比与最佳实践，并汇总为结构化报告。",
            icon = "search",
            color = "blue"
        ),
        BuiltinCanonicalSpec(
            id = "custom",
            titleKey = "自定义动态工作流",
            subtitleKey = "自由描述任务，让 Agent 依据依赖自主规划 parallel / pipeline 阶段",
            promptKey = "/workflow 请使用 run_workflow 编写 Python 动态工作流脚本，分阶段执行以下任务：[描述具体任务]，要求使用 parallel 并发加速并给出 finish 契约结果。",
            icon = "workflow",
            color = "indigo"
        )
    )

    /** 跨端持久化与本地缓存使用的规范简体中文键值列表（配合展示层动态本地化，切语言不固化旧语种）。 */
    val canonicalAll: List<WorkflowTemplateRecord> = builtinSpecs.map { spec ->
        WorkflowTemplateRecord(
            id = spec.id,
            title = spec.titleKey,
            subtitle = spec.subtitleKey,
            icon = spec.icon,
            color = spec.color,
            templatePrompt = spec.promptKey
        )
    }

    val all: List<WorkflowTemplateRecord>
        get() = builtinSpecs.map { spec ->
            WorkflowTemplateRecord(
                id = spec.id,
                title = spec.titleKey.loc,
                subtitle = spec.subtitleKey.loc,
                icon = spec.icon,
                color = spec.color,
                templatePrompt = spec.promptKey.loc
            )
        }

    fun localizedTitle(record: WorkflowTemplateRecord): String {
        val spec = builtinSpecs.firstOrNull { it.id == record.id && it.titleKey == record.title }
            ?: builtinSpecs.firstOrNull { it.titleKey == record.title }
        return spec?.titleKey?.loc ?: record.title
    }

    fun localizedSubtitle(record: WorkflowTemplateRecord): String {
        val spec = builtinSpecs.firstOrNull { it.id == record.id && it.subtitleKey == record.subtitle }
            ?: builtinSpecs.firstOrNull { it.subtitleKey == record.subtitle }
        return spec?.subtitleKey?.loc ?: record.subtitle
    }

    fun localizedPrompt(record: WorkflowTemplateRecord): String {
        val spec = builtinSpecs.firstOrNull { it.id == record.id && it.promptKey == record.templatePrompt }
            ?: builtinSpecs.firstOrNull { it.promptKey == record.templatePrompt }
        return spec?.promptKey?.loc ?: record.templatePrompt
    }

    /** 编辑器保存时：若内置模板某字段仍等于当前语言的默认译文，写回规范中文键，保障切语种持续自适应。 */
    fun canonicalizeForPersistence(record: WorkflowTemplateRecord): WorkflowTemplateRecord {
        val spec = builtinSpecs.firstOrNull { it.id == record.id } ?: return record
        return record.copy(
            title = if (record.title == spec.titleKey.loc) spec.titleKey else record.title,
            subtitle = if (record.subtitle == spec.subtitleKey.loc) spec.subtitleKey else record.subtitle,
            templatePrompt = if (record.templatePrompt == spec.promptKey.loc) spec.promptKey else record.templatePrompt
        )
    }
}

@Serializable
data class LaunchpadShortcutItem(
    val kind: String = "",
    val ref: String = "",
    val title: String? = null,
    val subtitle: String? = null,
    val svgKey: String? = null,
    val tint: String? = null
) {
    fun normalized(): LaunchpadShortcutItem {
        val cleanKind = kind.trim().lowercase()
        val cleanRef = if (cleanKind == "slash" || cleanKind == "skill") {
            ref.trim().trimStart('/').lowercase()
        } else {
            ref.trim()
        }
        return copy(kind = cleanKind, ref = cleanRef)
    }

    fun stableId(): String {
        val n = normalized()
        return "${n.kind}:${n.ref.lowercase()}"
    }
}

@Serializable
data class LaunchpadShortcutsResponse(
    val customized: Boolean = false,
    val items: List<LaunchpadShortcutItem> = emptyList(),
    val updatedAt: String? = null
)

@Serializable
data class LaunchpadShortcutsUpdateRequest(
    val customized: Boolean,
    val items: List<LaunchpadShortcutItem>
)

// endregion


// endregion
