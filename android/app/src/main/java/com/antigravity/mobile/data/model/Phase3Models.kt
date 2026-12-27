package com.antigravity.mobile.data.model

import com.antigravity.mobile.ui.util.loc
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject

@androidx.compose.runtime.Immutable
@Serializable
data class ThinkingBlockItem(
    val stepIndex: Int = 0,
    val text: String = "",
    val duration: String? = null,
    val status: String? = null
)

@androidx.compose.runtime.Immutable
@Serializable
data class ToolDetailItem(
    val name: String = "",
    val summary: String = "",
    val detail: String = "",
    val status: String = "",
    val duration: String? = null,
    val stepIndex: Int? = null,
    val kind: String? = null,
    val prefix: String? = null,
    val title: String? = null,
    val fileUri: String? = null,
    val fileName: String? = null,
    val startLine: Int? = null,
    val endLine: Int? = null,
    val additions: Int? = null,
    val deletions: Int? = null,
    val hasDiffStats: Boolean? = null,
    val numResults: Int? = null,
    val command: String? = null,
    val cwd: String? = null,
    val output: String? = null,
    val numLinesAbove: Int? = null,
    val exitCode: Int? = null,
    val markdown: String? = null,
    val errorText: String? = null,
    val isArtifact: Boolean? = null
) {
    val effectiveSummary: String get() = summary.ifBlank { detail }
}

@Serializable
data class ContextMentionItem(
    val id: String = "",
    val type: String = "file", // "file" | "directory" | "conversation" | "quote"
    val label: String = "",
    val detail: String? = null,
    val path: String? = null,
    val uri: String? = null,
    val cascadeId: String? = null,
    val content: String? = null,
    val scopeItem: JsonElement? = null
) {
    val isQuote: Boolean
        get() = when (type.trim().lowercase()) {
            "quote", "textblock", "text_block" -> true
            else -> false
        }

    val quoteText: String
        get() = (content?.takeIf { it.isNotBlank() } ?: detail?.takeIf { it.isNotBlank() } ?: label).trim()

    val quoteCompactPreview: String
        get() {
            val singleLine = quoteText.split(Regex("\\s+")).filter { it.isNotEmpty() }.joinToString(" ")
            return if (singleLine.length <= 120) singleLine else singleLine.take(120) + "…"
        }

    companion object {
        fun quote(rawContent: String): ContextMentionItem {
            val trimmed = rawContent.trim()
            val singleLine = trimmed.split(Regex("\\s+")).filter { it.isNotEmpty() }.joinToString(" ")
            val preview = if (singleLine.length <= 64) singleLine else singleLine.take(64) + "…"
            return ContextMentionItem(
                id = "quote:${java.util.UUID.randomUUID()}",
                type = "quote",
                label = preview.ifEmpty { "Quote" },
                detail = null,
                path = null,
                uri = null,
                cascadeId = null,
                content = trimmed,
                scopeItem = null
            )
        }
    }
}

@Serializable
data class ContextMentionsResponse(
    val ok: Boolean = false,
    val items: List<ContextMentionItem> = emptyList()
)

@Serializable
data class ForkConversationResponse(
    val ok: Boolean = false,
    val cascadeId: String? = null,
    val worktreePath: String? = null,
    val error: String? = null
)

@Serializable
data class WorktreeCreateResponse(
    val ok: Boolean = false,
    val worktreePath: String? = null,
    val worktreeName: String? = null,
    val branch: String? = null,
    val cascadeId: String? = null,
    val error: String? = null
)

@Serializable
data class CloneRepoResponse(
    val ok: Boolean = false,
    val async: Boolean = false,
    val jobId: String? = null,
    val repoSlug: String? = null,
    val status: String? = null,
    val phase: String? = null,
    val progress: Int = 0,
    val message: String? = null,
    val targetPath: String? = null,
    val path: String? = null,
    val folderUri: String? = null,
    val project: ProjectItem? = null,
    val alreadyExists: Boolean = false,
    val cascadeId: String? = null,
    val code: String? = null,
    val existingPath: String? = null,
    val error: String? = null
)

@Serializable
data class LocalDirQuickItem(
    val path: String = "",
    val name: String = "",
    val displayPath: String = "",
    val projectCount: Int = 0,
    val isDefault: Boolean = false,
    val exists: Boolean = true
)

@Serializable
data class LocalDirEntry(
    val name: String = "",
    val path: String = "",
    val isGitRepo: Boolean = false,
    val isProject: Boolean = false,
    val isHidden: Boolean = false
)

@Serializable
data class LocalDirsResponse(
    val ok: Boolean = false,
    val platform: String? = null,
    val homePath: String? = null,
    val defaultDir: String? = null,
    val currentPath: String = "",
    val currentDisplay: String? = null,
    val parentPath: String? = null,
    val canGoUp: Boolean = false,
    val recommendedDirs: List<LocalDirQuickItem> = emptyList(),
    val entries: List<LocalDirEntry> = emptyList(),
    val truncated: Boolean = false,
    val error: String? = null
)

@Serializable
data class CreateLocalDirResponse(
    val ok: Boolean = false,
    val path: String? = null,
    val name: String? = null,
    val displayPath: String? = null,
    val alreadyExists: Boolean = false,
    val error: String? = null
)

@Serializable
data class CreateProjectResponse(
    val ok: Boolean = false,
    val alreadyExists: Boolean = false,
    val project: ProjectItem? = null,
    val cascadeId: String? = null,
    val error: String? = null
)

@Serializable
data class PermissionStateResponse(
    val ok: Boolean = true,
    val mode: String = "", // "strict" | "default" | "auto" | "turbo"
    val preset: String = "strict", // legacy: "strict" | "sandbox" | "auto"
    val label: String = "请求审批 (沙箱)".loc,
    val isUnlocked: Boolean = false,
    val enableTerminalSandbox: Boolean? = null,
    val source: String? = null,
    val globalMode: String? = null,
    val globalLabel: String? = null,
    val cascadeId: String? = null,
    val cascadeMode: String? = null,
    val isCascadeOverride: Boolean? = null,
    val consolidatedPresets: Boolean? = null
) {
    val showSandboxLabels: Boolean
        get() = !(source?.trim()?.equals("cli-settings", ignoreCase = true) == true && enableTerminalSandbox == false)

    val effectiveMode: String
        get() = when (mode.trim().lowercase()) {
            "strict", "default", "auto", "turbo" -> mode.trim().lowercase()
            else -> when (preset.trim().lowercase()) {
                "sandbox" -> "default"
                "auto" -> "turbo"
                "strict" -> "strict"
                else -> "strict"
            }
        }

    val effectiveGlobalMode: String
        get() {
            val g = globalMode?.trim()?.lowercase().orEmpty()
            return if (g in setOf("strict", "default", "auto", "turbo")) g else effectiveMode
        }

    val hasConversationOverride: Boolean
        get() = isCascadeOverride == true || !cascadeMode.isNullOrBlank()

    val localizedGlobalLabel: String
        get() = localizedLabel(effectiveGlobalMode, consolidatedPresets ?: true, showSandboxLabels)

    val localizedEffectiveLabel: String
        get() = localizedLabel(effectiveMode, consolidatedPresets ?: true, showSandboxLabels)

    companion object {
        fun canonicalMode(raw: String?): String = when (raw?.trim()?.lowercase().orEmpty()) {
            "turbo", "agent_permission_preset_turbo" -> "turbo"
            "auto", "smart_auto", "auto_sandbox", "agent_permission_preset_auto" -> "auto"
            "default", "sandbox", "agent_permission_preset_default" -> "default"
            else -> "strict"
        }

        fun localizedLabel(mode: String, consolidated: Boolean = true, showSandbox: Boolean = true): String {
            val c = canonicalMode(mode)
            if (consolidated && (c == "strict" || c == "default")) {
                return if (showSandbox) "请求审批 (沙箱)".loc else "请求审批".loc
            }
            return when (c) {
                "turbo" -> "Turbo 全自动 (无沙箱)".loc
                "auto" -> if (showSandbox) "智能自动 (沙箱)".loc else "智能自动".loc
                "default" -> "默认沙箱".loc
                "strict" -> "严格审批".loc
                else -> if (showSandbox) "请求审批 (沙箱)".loc else "请求审批".loc
            }
        }

        fun compactLabel(mode: String, consolidated: Boolean = true): String {
            val c = canonicalMode(mode)
            if (consolidated && (c == "strict" || c == "default")) return "请求审批".loc
            return when (c) {
                "turbo" -> "Turbo"
                "auto" -> "智能自动".loc
                "default" -> "默认沙箱".loc
                "strict" -> "严格审批".loc
                else -> "请求审批".loc
            }
        }
    }
}

@Serializable
data class MemoryRuleItem(
    val id: String = "",
    val scope: String = "memory", // "global" | "workspace" | "memory"
    val title: String = "",
    val path: String = "",
    val content: String = "",
    val readOnly: Boolean = false,
    val source: String? = null,
    val nativeScope: String? = null,
    val nativePath: String? = null,
    val etag: String? = null,
    val description: String? = null
)

@Serializable
data class MemoriesResponse(
    val ok: Boolean = true,
    val items: List<MemoryRuleItem> = emptyList()
)

@Serializable
data class TerminalItem(
    val terminalId: String = "",
    val id: String = "",
    val name: String? = null,
    val title: String? = null,
    val command: String? = null,
    val status: String? = null
) {
    val effectiveId: String get() = terminalId.ifBlank { id }
    val displayTitle: String get() = name?.takeIf { it.isNotBlank() }
        ?: title?.takeIf { it.isNotBlank() }
        ?: command?.takeIf { it.isNotBlank() }
        ?: effectiveId.take(10)
}

@Serializable
data class TerminalsResponse(
    val ok: Boolean = true,
    val terminals: List<TerminalItem> = emptyList()
)

@Serializable
data class BrowserSubagentResponse(
    val ok: Boolean = true,
    val url: String? = null,
    val imageBase64: String? = null,
    val screenshotUri: String? = null
)

@Serializable
data class GitBranchesResponse(
    val ok: Boolean = true,
    val current: String = "",
    val branches: List<String> = emptyList()
)
