package com.antigravity.mobile.data.model

import kotlinx.serialization.ExperimentalSerializationApi
import kotlinx.serialization.KSerializer
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.descriptors.PrimitiveKind
import kotlinx.serialization.descriptors.PrimitiveSerialDescriptor
import kotlinx.serialization.descriptors.SerialDescriptor
import kotlinx.serialization.descriptors.buildClassSerialDescriptor
import kotlinx.serialization.descriptors.nullable
import kotlinx.serialization.encoding.Decoder
import kotlinx.serialization.encoding.Encoder
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonDecoder
import kotlinx.serialization.json.JsonEncoder
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonArray
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.intOrNull
import kotlinx.serialization.json.longOrNull
import kotlinx.serialization.json.put
import java.net.URI

// region 1. BrowserViewerService (Remote Live Frame & Touch Takeover)

@Serializable
data class DevPreviewPortInfo(
    val port: Int = 0,
    val url: String = "",
    val previewPath: String = "",
    val title: String = "",
    val framework: String = "Dev Server",
    val hmrLikely: Boolean = false
) {
    val displayHost: String get() = "localhost:$port"
}

@Serializable
data class DevPreviewPortsResponse(
    val ok: Boolean = false,
    val ports: List<DevPreviewPortInfo> = emptyList(),
    val allowedSummary: String? = null
)

@Serializable
data class BrowserViewerTab(
    val tabId: String = "",
    val title: String? = null,
    val url: String? = null,
    val active: Boolean? = null,
    val agentOwned: Boolean? = null,
    val loading: Boolean? = null,
    val widthPx: Int? = null,
    val heightPx: Int? = null,
    val rootConversationId: String? = null
) {
    val displayTitle: String
        get() = title?.trim()?.takeIf { it.isNotEmpty() }
            ?: url?.trim()?.takeIf { it.isNotEmpty() }
            ?: tabId
}

/**
 * Proto3 JSON encodes 64-bit integers (`int64`) as JSON strings, while mock/legacy
 * gateways may emit JSON numbers. Accept both seamlessly without crashing decoding.
 */
@OptIn(ExperimentalSerializationApi::class)
object FlexibleLongSerializer : KSerializer<Long?> {
    override val descriptor: SerialDescriptor =
        PrimitiveSerialDescriptor("FlexibleLong", PrimitiveKind.STRING).nullable

    override fun deserialize(decoder: Decoder): Long? {
        val jsonDecoder = decoder as? JsonDecoder
            ?: return if (decoder.decodeNotNullMark()) {
                runCatching { decoder.decodeLong() }.getOrNull()
            } else {
                decoder.decodeNull()
            }
        val elem = jsonDecoder.decodeJsonElement() as? JsonPrimitive ?: return null
        if (elem is JsonNull) return null
        elem.longOrNull?.let { return it }
        return elem.contentOrNull?.trim()?.toLongOrNull()
    }

    override fun serialize(encoder: Encoder, value: Long?) {
        if (value != null) {
            encoder.encodeLong(value)
        } else {
            encoder.encodeNull()
        }
    }
}

@Serializable
data class BrowserTabsResponse(
    val ok: Boolean = false,
    val hasBrowserHost: Boolean = false,
    val needsConversation: Boolean = false,
    val tabs: List<BrowserViewerTab> = emptyList(),
    val error: String? = null
)

@Serializable
data class BrowserOpenViewResponse(
    val ok: Boolean = false,
    val sessionId: String? = null,
    val streamId: String? = null,
    @Serializable(with = FlexibleLongSerializer::class)
    val expiresUnixMs: Long? = null,
    val tab: BrowserViewerTab? = null,
    val error: String? = null
)

@Serializable
data class BrowserFrameResponse(
    val ok: Boolean = false,
    val imageData: String? = null,
    val mimeType: String? = null,
    val widthPx: Int? = null,
    val heightPx: Int? = null,
    val tab: BrowserViewerTab? = null,
    val error: String? = null
)

@Serializable
data class BrowserTakeoverResponse(
    val ok: Boolean = false,
    val controlToken: String? = null,
    @Serializable(with = FlexibleLongSerializer::class)
    val controlExpiresUnixMs: Long? = null,
    val tab: BrowserViewerTab? = null,
    val error: String? = null
)

@Serializable
data class BrowserControlResponse(
    val ok: Boolean = false,
    val tab: BrowserViewerTab? = null,
    val error: String? = null
)

// endregion

// region 2. RemotingService (SSH Remote Hosts & Interactive Prompts)

@Serializable
data class RemoteHostHop(
    val host: String? = null,
    val user: String? = null,
    val port: Int? = null,
    val scheme: String? = null
)

@Serializable(with = RemoteMultiHopSerializer::class)
data class RemoteMultiHop(
    val hops: List<RemoteHostHop> = emptyList(),
    val raw: String? = null
) {
    companion object {
        fun parseHops(raw: String): List<RemoteHostHop> {
            val trimmed = raw.trim()
            if (trimmed.isEmpty()) return emptyList()
            return trimmed.split("|").mapNotNull { part ->
                val seg = part.trim()
                if (seg.isEmpty()) return@mapNotNull null
                if (seg.contains("://")) {
                    val parsed = runCatching {
                        val uri = URI(seg)
                        val host = uri.host?.trim()?.takeIf { it.isNotEmpty() }
                            ?: uri.authority?.substringAfterLast("@")?.substringBeforeLast(":")?.trim()?.takeIf { it.isNotEmpty() }
                        if (!host.isNullOrEmpty()) {
                            val user = uri.userInfo?.substringBefore(":")?.trim()?.takeIf { it.isNotEmpty() }
                            val port = uri.port.takeIf { it in 1..65535 }
                            val scheme = uri.scheme?.lowercase()?.takeIf { it.isNotEmpty() }
                            RemoteHostHop(host = host, user = user, port = port, scheme = scheme)
                        } else null
                    }.getOrNull()
                    if (parsed != null) return@mapNotNull parsed
                }
                var work = seg
                var user: String? = null
                val atIdx = work.lastIndexOf('@')
                if (atIdx > 0) {
                    user = work.substring(0, atIdx).trim().takeIf { it.isNotEmpty() }
                    work = work.substring(atIdx + 1).trim()
                }
                var port: Int? = null
                val colonIdx = work.lastIndexOf(':')
                val bracketIdx = work.lastIndexOf(']')
                if (colonIdx > 0 && (bracketIdx < 0 || colonIdx > bracketIdx)) {
                    val p = work.substring(colonIdx + 1).toIntOrNull()
                    val candidateHost = work.substring(0, colonIdx)
                    if (p != null && p in 1..65535 && (!candidateHost.contains(':') || candidateHost.startsWith("["))) {
                        port = p
                        work = candidateHost
                    }
                }
                val host = work.trim().removePrefix("[").removeSuffix("]")
                if (host.isEmpty()) null else RemoteHostHop(host = host, user = user, port = port)
            }
        }
    }
}

object RemoteMultiHopSerializer : KSerializer<RemoteMultiHop> {
    override val descriptor: SerialDescriptor = buildClassSerialDescriptor("RemoteMultiHop")

    override fun deserialize(decoder: Decoder): RemoteMultiHop {
        val jsonDecoder = decoder as? JsonDecoder
            ?: return RemoteMultiHop(raw = decoder.decodeString())
        return when (val el = jsonDecoder.decodeJsonElement()) {
            is JsonPrimitive -> {
                val rawStr = el.contentOrNull?.trim().orEmpty()
                RemoteMultiHop(
                    hops = RemoteMultiHop.parseHops(rawStr),
                    raw = rawStr.takeIf { it.isNotEmpty() }
                )
            }
            is JsonObject -> {
                val rawStr = (el["raw"] as? JsonPrimitive)?.contentOrNull?.trim()?.takeIf { it.isNotEmpty() }
                val hopsEl = el["hops"] as? JsonArray
                val hops = hopsEl?.mapNotNull { item ->
                    val obj = item as? JsonObject ?: return@mapNotNull null
                    RemoteHostHop(
                        host = (obj["host"] as? JsonPrimitive)?.contentOrNull,
                        user = (obj["user"] as? JsonPrimitive)?.contentOrNull,
                        port = (obj["port"] as? JsonPrimitive)?.intOrNull
                            ?: (obj["port"] as? JsonPrimitive)?.contentOrNull?.toIntOrNull(),
                        scheme = (obj["scheme"] as? JsonPrimitive)?.contentOrNull
                    )
                }.orEmpty()
                RemoteMultiHop(
                    hops = if (hops.isNotEmpty()) hops else rawStr?.let { RemoteMultiHop.parseHops(it) }.orEmpty(),
                    raw = rawStr
                )
            }
            else -> RemoteMultiHop()
        }
    }

    override fun serialize(encoder: Encoder, value: RemoteMultiHop) {
        val jsonEncoder = encoder as? JsonEncoder
        if (jsonEncoder == null) {
            encoder.encodeString(value.raw.orEmpty())
            return
        }
        val obj = buildJsonObject {
            value.raw?.takeIf { it.isNotBlank() }?.let { put("raw", it) }
            put("hops", buildJsonArray {
                value.hops.forEach { hop ->
                    add(buildJsonObject {
                        hop.host?.let { put("host", it) }
                        hop.user?.let { put("user", it) }
                        hop.port?.let { put("port", it) }
                        hop.scheme?.let { put("scheme", it) }
                    })
                }
            })
        }
        jsonEncoder.encodeJsonElement(obj)
    }
}

@Serializable
data class RemoteHostDescriptor(
    val remoteId: String? = null,
    val name: String? = null,
    val description: String? = null,
    val type: String? = null,
    val remoteMultiHop: RemoteMultiHop? = null,
    val remoteMultiHopRaw: String? = null
) {
    val effectiveMultiHopRaw: String?
        get() = remoteMultiHopRaw?.trim()?.takeIf { it.isNotEmpty() }
            ?: remoteMultiHop?.raw?.trim()?.takeIf { it.isNotEmpty() }

    val stableId: String
        get() = remoteId?.takeIf { it.isNotBlank() }
            ?: name?.takeIf { it.isNotBlank() }
            ?: effectiveMultiHopRaw?.takeIf { it.isNotBlank() }
            ?: remoteMultiHop?.hops?.firstOrNull()?.host?.takeIf { it.isNotBlank() }
            ?: hashCode().toString()

    val displayName: String
        get() {
            name?.trim()?.takeIf { it.isNotEmpty() }?.let { return it }
            val hop = remoteMultiHop?.hops?.firstOrNull()
            val h = hop?.host?.trim().orEmpty()
            if (h.isNotEmpty()) {
                val u = hop?.user?.trim().orEmpty()
                return if (u.isNotEmpty()) "$u@$h" else h
            }
            effectiveMultiHopRaw?.let { return it }
            return remoteId?.takeIf { it.isNotBlank() } ?: "SSH Host"
        }

    val hostSummary: String
        get() {
            val hops = remoteMultiHop?.hops.orEmpty()
            if (hops.isNotEmpty()) {
                val formatted = hops.mapNotNull { hop ->
                    val h = hop.host?.trim().orEmpty()
                    if (h.isEmpty()) return@mapNotNull null
                    val u = hop.user?.trim().orEmpty()
                    val userPrefix = if (u.isNotEmpty()) "$u@" else ""
                    val portSuffix = if (hop.port != null && hop.port != 22 && hop.port != 0) ":${hop.port}" else ""
                    "$userPrefix$h$portSuffix"
                }
                if (formatted.isNotEmpty()) return formatted.joinToString(" → ")
            }
            return description?.trim()?.takeIf { it.isNotEmpty() } ?: effectiveMultiHopRaw.orEmpty()
        }
}

@Serializable
data class RemoteConnectPrompt(
    val message: String = "",
    val isSecret: Boolean = false
)

@Serializable
data class RemoteConnectJob(
    val jobId: String = "",
    val name: String? = null,
    val remoteId: String? = null,
    val status: String = "", // "connecting" | "prompt" | "connected" | "error"
    val message: String? = null,
    val error: String? = null,
    val prompt: RemoteConnectPrompt? = null,
    val done: Boolean = false,
    val updatedAt: String? = null
)

@Serializable
data class EnvironmentItem(
    @SerialName("id") val envId: String? = null,
    val name: String? = null,
    val displayName: String? = null,
    val state: String? = null,
    val status: String? = null
) {
    val stableId: String get() = envId?.takeIf { it.isNotBlank() } ?: name?.takeIf { it.isNotBlank() } ?: hashCode().toString()
}

@Serializable
data class RemotesListResponse(
    val ok: Boolean = false,
    val supported: Boolean? = null,
    val unsupported: Boolean? = null,
    val remotes: List<RemoteHostDescriptor> = emptyList(),
    val connected: List<RemoteHostDescriptor> = emptyList(),
    val environments: List<EnvironmentItem> = emptyList(),
    val jobs: List<RemoteConnectJob> = emptyList(),
    val error: String? = null,
    val connectedError: String? = null
)

@Serializable
data class RemoteConnectJobResponse(
    val ok: Boolean = false,
    val job: RemoteConnectJob? = null,
    val error: String? = null
)

// endregion

// region 3. Marketplace, Plugin Uninstall & Plugin/MCP OAuth

@Serializable
data class MarketplaceItem(
    val id: String = "",
    val name: String = "",
    val description: String? = null,
    val author: String? = null,
    val version: String? = null,
    val kind: String? = null,
    val installCount: Long? = null,
    val userCount: Long? = null,
    val homepage: String? = null,
    val repository: String? = null,
    val logo: String? = null,
    val marketplace: String? = null,
    val installed: Boolean = false
)

@Serializable
data class MarketplaceSearchResponse(
    val ok: Boolean = false,
    val items: List<MarketplaceItem> = emptyList(),
    val nextPageToken: String? = null,
    val error: String? = null,
    val code: String? = null,
    val marketplaceDisabled: Boolean = false
)

@Serializable
data class PluginAuthAccountInfo(
    val accountId: String = "",
    val alias: String? = null,
    val identity: String? = null,
    val label: String? = null,
    val isDefault: Boolean = false,
    val needsAuth: Boolean = false,
    val needsAuthReason: String? = null
) {
    val displayLabel: String
        get() = listOf(label, identity, alias)
            .firstOrNull { !it.isNullOrBlank() }
            ?.trim()
            ?: accountId
}

@Serializable
data class OAuthStartResponse(
    val ok: Boolean = false,
    val authUrl: String? = null,
    val accountId: String? = null,
    val mode: String? = null,
    val isLoopbackCallback: Boolean = false,
    val error: String? = null,
    val code: String? = null,
    val retryable: Boolean = false
)

@Serializable
data class OAuthCallbackForwardResponse(
    val ok: Boolean = false,
    val statusCode: Int? = null,
    val message: String? = null,
    val error: String? = null
)

// endregion

// region 4. Desktop Self-Update & Changelog

@Serializable
data class DesktopUpdateStatus(
    val ok: Boolean = false,
    val currentVersion: String? = null,
    val latestVersion: String? = null,
    val updateAvailable: Boolean = false,
    val runningCount: Int = 0,
    val error: String? = null
)

@Serializable
data class DesktopChangelogResponse(
    val ok: Boolean = false,
    val version: String? = null,
    val path: String? = null,
    val markdown: String? = null,
    val error: String? = null
)

@Serializable
data class DesktopApplyUpdateResponse(
    val ok: Boolean = false,
    val notifiedHost: Boolean = false,
    val message: String? = null,
    val error: String? = null
)

@Serializable
data class GatewayVersionInfo(
    val version: String? = null,
    @kotlinx.serialization.SerialName("app_name") val appName: String? = null,
    val os: String? = null
)

@Serializable
data class GatewaySelfUpdateStatus(
    val ok: Boolean = false,
    val currentVersion: String? = null,
    val latestVersion: String? = null,
    val tag: String? = null,
    val channel: String? = null,
    val installMethod: String? = null,
    val hubHeadless: Boolean = false,
    val updateAvailable: Boolean = false,
    val canSelfUpdate: Boolean = false,
    val cannotUpdateReason: String? = null,
    val restartMode: String? = null,
    val os: String? = null,
    val arch: String? = null,
    val runningCount: Int = 0,
    val state: String = "idle",
    val stageMessage: String? = null,
    val targetVersion: String? = null,
    val error: String? = null,
    val checkError: String? = null,
    val releaseUrl: String? = null
) {
    val isInProgress: Boolean
        get() = state == "checking" || state == "downloading" || state == "verifying" || state == "replacing" || state == "restarting"
}

@Serializable
data class GatewaySelfUpdateApplyResponse(
    val ok: Boolean = false,
    val accepted: Boolean = false,
    val state: String? = null,
    val restartMode: String? = null,
    val message: String? = null,
    val error: String? = null
)

// endregion

// region 5. Workspace Code & File Search

@Serializable
data class CodeSearchHit(
    val path: String = "",
    val relativePath: String = "",
    val uri: String = "",
    val lineNumber: Int = 1,
    val snippet: String = "",
    val matchStartCol: Int? = null,
    val matchEndCol: Int? = null,
    val contextBefore: List<String> = emptyList(),
    val contextAfter: List<String> = emptyList()
) {
    val stableId: String get() = "$path:$lineNumber:${matchStartCol ?: 0}"
}

@Serializable
data class CodeSearchResponse(
    val ok: Boolean = false,
    val workspaceUri: String? = null,
    val source: String? = null,
    val results: List<CodeSearchHit> = emptyList(),
    val error: String? = null
)

@Serializable
data class FileSearchHit(
    val path: String = "",
    val relativePath: String = "",
    val uri: String = "",
    val isDirectory: Boolean = false
)

@Serializable
data class FileSearchResponse(
    val ok: Boolean = false,
    val workspaceUri: String? = null,
    val source: String? = null,
    val results: List<FileSearchHit> = emptyList(),
    val error: String? = null
)

// endregion

// region 6. Artifact Version Snapshots

@Serializable
data class ArtifactSnapshotItem(
    val index: Int = 0,
    val artifactName: String = "",
    val artifactUri: String = "",
    val content: String = "",
    val lastEdited: String? = null,
    val reviewState: String? = null,
    val summary: String? = null
) {
    val stableId: String get() = "$artifactUri#$index"
}

@Serializable
data class ArtifactSnapshotsResponse(
    val ok: Boolean = false,
    val cascadeId: String? = null,
    val snapshots: List<ArtifactSnapshotItem> = emptyList(),
    val error: String? = null
)

// endregion

// region 7. Worktree PR & Conversation Starring

@Serializable
data class WorktreePRResponse(
    val ok: Boolean = false,
    val prUrl: String? = null,
    val error: String? = null
)

@Serializable
data class StarCascadeResponse(
    val ok: Boolean = false,
    val cascadeId: String? = null,
    val starred: Boolean = false,
    val error: String? = null
)

@Serializable
data class MuteCascadeResponse(
    val ok: Boolean = false,
    val cascadeId: String? = null,
    val muted: Boolean = false,
    val error: String? = null
)

@Serializable
data class FileTransferLimits(
    val maxPreviewMB: Int = 20,
    val maxDownloadMB: Int = 0,
    val maxUploadMB: Int = 200,
    val updatedAtMs: Long = 0L
)

@Serializable
data class ConversationOrderPrefs(
    val orderMode: String = "activity",
    val folderOrderAnchored: Boolean = false,
    val pinnedFolderIds: List<String> = emptyList(),
    val customFolderOrder: List<String> = emptyList(),
    val customConversationOrder: Map<String, List<String>> = emptyMap(),
    val pinnedConversationOrder: List<String> = emptyList(),
    val expandedFolderIds: List<String> = emptyList(),
    val collapsedFolderIds: List<String> = emptyList(),
    val rev: Long = 0L,
    val updatedAtMs: Long = 0L
)

@Serializable
data class RoamingUIPreferences(
    val showToolDetails: Boolean = true,
    val showRunningTasksExpanded: Boolean = true,
    val showAlwaysContextMeter: Boolean = true,
    val newChatLaunchpadEnabled: Boolean = false,
    val weeklyPaceCursor: Boolean = true,
    val modelPickerQuotaEnabled: Boolean = true,
    val modelPickerQuotaWindow: String = "5h",
    val showInputBarPermissionChip: Boolean = false,
    val confirmBeforeStop: Boolean? = null,
    val groupByWorkspace: Boolean = true,
    val selectedQuotaBucket: String = "gemini_5h",
    val cockpitEmailMasked: Boolean = false,
    val shareCardSkinId: String = "auto",
    val displayCurrency: String = "auto",
    val appLanguage: String = "system",
    val updatedAtMs: Long = 0L
)

// endregion

// region 8. Antigravity 2.39.0 Personal Gemini API Key, Lifecycle Hooks & Remote Tools

@Serializable
data class GeminiApiKeyStatusResponse(
    val supported: Boolean? = null,
    val unsupported: Boolean? = null,
    val hasApiKey: Boolean? = null,
    val configured: Boolean? = null,
    val isSet: Boolean? = null,
    val maskedKey: String? = null,
    val error: String? = null
) {
    val isConfigured: Boolean
        get() = hasApiKey == true || configured == true || isSet == true || !maskedKey.isNullOrBlank()
}

@Serializable
data class GeminiApiKeyUpdateResponse(
    val ok: Boolean? = null,
    val unsupported: Boolean? = null,
    val restartRequired: Boolean? = null,
    val status: GeminiApiKeyStatusResponse? = null,
    val error: String? = null
)

@Serializable
data class HookHandlerSummaryDto(
    val event: String = "",
    val matcher: String? = null,
    val type: String = "command",
    val commandPreview: String = "",
    val timeoutSec: Int? = null
)

@Serializable
data class HookEntrySummaryDto(
    val name: String = "",
    val scope: String = "",
    val sourceDir: String? = null,
    val pluginName: String? = null,
    val filePath: String = "",
    val enabled: Boolean = true,
    val managed: Boolean? = null,
    val readOnly: Boolean? = null,
    val failMode: String? = null,
    val events: List<String> = emptyList(),
    val handlers: List<HookHandlerSummaryDto> = emptyList()
) {
    val stableKey: String get() = "$scope|${sourceDir.orEmpty()}|$name"
    val isReadOnly: Boolean get() = readOnly == true || scope == "plugin"
}

@Serializable
data class HookWarningDto(
    val scope: String = "",
    val sourceDir: String? = null,
    val filePath: String = "",
    val code: String = "",
    val message: String = ""
)

@Serializable
data class HooksListResponseDto(
    val globalPath: String? = null,
    val workspacePath: String? = null,
    val hooks: List<HookEntrySummaryDto> = emptyList(),
    val warnings: List<HookWarningDto> = emptyList()
)

@Serializable
data class RemoteMoveProjectResponse(
    val ok: Boolean? = null,
    val unsupported: Boolean? = null,
    val cascadeId: String? = null,
    val projectId: String? = null,
    val standalone: Boolean? = null,
    val message: String? = null,
    val error: String? = null
)

@Serializable
data class RemoteSkillCandidate(
    val name: String = "",
    val path: String = "",
    val scope: String = "",
    val description: String? = null
)

@Serializable
data class RemoteSkillsListResponse(
    val ok: Boolean? = null,
    val supported: Boolean? = null,
    val unsupported: Boolean? = null,
    val localSkills: List<RemoteSkillCandidate> = emptyList(),
    val error: String? = null
)

@Serializable
data class RemotePluginItem(
    val id: String? = null,
    val pluginId: String? = null,
    val name: String? = null,
    val displayName: String? = null,
    val isDefault: Boolean? = null
) {
    val resolvedId: String get() = listOf(pluginId, id, name).firstOrNull { !it.isNullOrBlank() }.orEmpty()
    val resolvedTitle: String get() = listOf(displayName, name, pluginId, id).firstOrNull { !it.isNullOrBlank() } ?: "Plugin"
}

@Serializable
data class RemotePluginsListResponse(
    val ok: Boolean? = null,
    val supported: Boolean? = null,
    val unsupported: Boolean? = null,
    val plugins: List<RemotePluginItem> = emptyList(),
    val message: String? = null,
    val error: String? = null
)

@Serializable
data class RemoteActionBasicResponse(
    val ok: Boolean? = null,
    val unsupported: Boolean? = null,
    val message: String? = null,
    val error: String? = null
)

// endregion
