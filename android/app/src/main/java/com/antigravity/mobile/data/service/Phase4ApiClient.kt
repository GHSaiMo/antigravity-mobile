package com.antigravity.mobile.data.service

import com.antigravity.mobile.data.model.*
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import java.net.URLEncoder

private fun urlEnc(s: String): String = URLEncoder.encode(s, "UTF-8")

// region 1. BrowserViewerService & Local Dev Preview Discovery

suspend fun ApiClient.fetchDevPreviewPorts(
    extraPorts: List<Int> = emptyList(),
    refresh: Boolean = false
): Result<DevPreviewPortsResponse> {
    val params = mutableListOf<String>()
    val cleanExtras = extraPorts.filter { it in 1024..65535 }.distinct().sorted()
    if (cleanExtras.isNotEmpty()) {
        params.add("extraPorts=${cleanExtras.joinToString(",")}")
    }
    if (refresh) {
        params.add("refresh=1")
    }
    val path = if (params.isEmpty()) "/gateway/dev-preview/ports" else "/gateway/dev-preview/ports?${params.joinToString("&")}"
    return p3Get(path).mapCatching { json.decodeFromString(it) }
}

internal fun sanitizeBrowserCascadeId(raw: String?): String? {
    val s = raw?.trim()?.takeIf { it.isNotEmpty() && it.length <= 256 } ?: return null
    val lower = s.lowercase()
    if (lower.startsWith("local_draft_") || lower.startsWith("draft_")) return null
    if (lower == "global" || lower == "home" || lower == "newconversation" || lower == "customview") return null
    if (s.any { it == ':' || it.isWhitespace() || it.code < 0x20 || it.code == 0x7f }) return null
    return s
}

suspend fun ApiClient.fetchBrowserTabs(cascadeId: String? = null): Result<BrowserTabsResponse> {
    val cid = sanitizeBrowserCascadeId(cascadeId)
    val path = if (cid != null) "/gateway/browser/tabs?cascadeId=${urlEnc(cid)}" else "/gateway/browser/tabs"
    return p3Get(path).mapCatching { json.decodeFromString(it) }
}

suspend fun ApiClient.openBrowserView(
    cascadeId: String? = null,
    tabId: String? = null,
    widthPx: Int = 0,
    heightPx: Int = 0,
    leaseSeconds: Int = 60
): Result<BrowserOpenViewResponse> {
    val cid = sanitizeBrowserCascadeId(cascadeId)
    val payload = buildJsonObject {
        if (cid != null) put("cascadeId", cid)
        if (!tabId.isNullOrBlank()) put("tabId", tabId)
        if (widthPx > 0) put("widthPx", widthPx)
        if (heightPx > 0) put("heightPx", heightPx)
        put("leaseSeconds", leaseSeconds)
    }
    return p3PostJson("/gateway/browser/open", payload).mapCatching { json.decodeFromString(it) }
}

suspend fun ApiClient.fetchBrowserFrame(
    sessionId: String,
    tabId: String,
    cascadeId: String? = null
): Result<BrowserFrameResponse> {
    val cid = sanitizeBrowserCascadeId(cascadeId)
    val cidQuery = if (cid != null) "&cascadeId=${urlEnc(cid)}" else ""
    val path = "/gateway/browser/frame?sessionId=${urlEnc(sessionId)}&tabId=${urlEnc(tabId)}$cidQuery"
    return p3Get(path).mapCatching { json.decodeFromString(it) }
}

suspend fun ApiClient.takeoverBrowserTab(
    sessionId: String,
    tabId: String,
    cascadeId: String? = null,
    leaseSeconds: Int = 60
): Result<BrowserTakeoverResponse> {
    val cid = sanitizeBrowserCascadeId(cascadeId)
    val payload = buildJsonObject {
        if (cid != null) put("cascadeId", cid)
        put("sessionId", sessionId)
        put("tabId", tabId)
        put("leaseSeconds", leaseSeconds)
    }
    return p3PostJson("/gateway/browser/takeover", payload).mapCatching { json.decodeFromString(it) }
}

suspend fun ApiClient.controlBrowserTab(
    sessionId: String,
    tabId: String,
    controlToken: String,
    action: String,
    cascadeId: String? = null,
    url: String? = null,
    inputKind: String? = null,
    xPx: Int? = null,
    yPx: Int? = null,
    deltaX: Double? = null,
    deltaY: Double? = null,
    key: String? = null,
    text: String? = null
): Result<BrowserControlResponse> {
    val cid = sanitizeBrowserCascadeId(cascadeId)
    val payload = buildJsonObject {
        if (cid != null) put("cascadeId", cid)
        put("sessionId", sessionId)
        put("tabId", tabId)
        put("controlToken", controlToken)
        put("action", action)
        if (!url.isNullOrBlank()) put("url", url)
        if (!inputKind.isNullOrBlank()) {
            put("inputEvent", buildJsonObject {
                put("kind", inputKind)
                if (xPx != null) put("x", xPx)
                if (yPx != null) put("y", yPx)
                if (deltaX != null) put("deltaX", deltaX)
                if (deltaY != null) put("deltaY", deltaY)
                if (!key.isNullOrBlank()) put("key", key)
                if (!text.isNullOrBlank()) put("text", text)
                if (inputKind == "KIND_POINTER_DOWN" || inputKind == "KIND_POINTER_UP") {
                    put("button", "MOUSE_BUTTON_LEFT")
                    put("buttons", if (inputKind == "KIND_POINTER_DOWN") 1 else 0)
                    put("clickCount", 1)
                }
            })
        }
    }
    return p3PostJson("/gateway/browser/control", payload).mapCatching { json.decodeFromString(it) }
}

suspend fun ApiClient.releaseBrowserControl(
    sessionId: String,
    tabId: String,
    controlToken: String,
    cascadeId: String? = null
): Result<Unit> {
    val cid = sanitizeBrowserCascadeId(cascadeId)
    return p3PostJson("/gateway/browser/release", buildJsonObject {
        if (cid != null) put("cascadeId", cid)
        put("sessionId", sessionId)
        put("tabId", tabId)
        put("controlToken", controlToken)
    }).map { }
}

suspend fun ApiClient.renewBrowserView(sessionId: String, tabId: String, leaseSeconds: Int = 60): Result<Unit> =
    p3PostJson("/gateway/browser/renew", buildJsonObject {
        put("sessionId", sessionId)
        put("tabId", tabId)
        put("leaseSeconds", leaseSeconds)
    }).map { }

suspend fun ApiClient.closeBrowserView(sessionId: String, tabId: String): Result<Unit> =
    p3PostJson("/gateway/browser/close", buildJsonObject {
        put("sessionId", sessionId)
        put("tabId", tabId)
    }).map { }

// endregion

// region 2. RemotingService (SSH Remote Hosts)

suspend fun ApiClient.fetchRemotes(): Result<RemotesListResponse> =
    p3Get("/gateway/remotes").mapCatching { json.decodeFromString(it) }

suspend fun ApiClient.connectRemoteHost(
    name: String,
    host: String? = null,
    user: String? = null,
    port: Int? = null,
    remoteId: String? = null,
    remoteMultiHop: String? = null
): Result<RemoteConnectJobResponse> {
    val payload = buildJsonObject {
        if (name.isNotBlank()) put("name", name)
        if (!remoteId.isNullOrBlank()) put("remoteId", remoteId)
        if (!host.isNullOrBlank()) put("host", host)
        if (!user.isNullOrBlank()) put("user", user)
        if (port != null && port > 0) put("port", port)
        if (!remoteMultiHop.isNullOrBlank()) put("remoteMultiHop", remoteMultiHop)
    }
    return p3PostJson("/gateway/remotes/connect", payload).mapCatching { json.decodeFromString(it) }
}

suspend fun ApiClient.fetchRemoteConnectStatus(jobId: String): Result<RemoteConnectJobResponse> =
    p3Get("/gateway/remotes/connect/status?jobId=${urlEnc(jobId)}").mapCatching { json.decodeFromString(it) }

suspend fun ApiClient.respondRemotePrompt(jobId: String, response: String): Result<Unit> =
    p3PostJson("/gateway/remotes/prompt", buildJsonObject {
        put("jobId", jobId)
        put("response", response)
    }).map { }

suspend fun ApiClient.disconnectRemoteHost(remoteId: String, name: String? = null): Result<Unit> =
    p3PostJson("/gateway/remotes/disconnect", buildJsonObject {
        put("remoteId", remoteId)
        if (!name.isNullOrBlank()) put("name", name)
    }).map { }

suspend fun ApiClient.saveRemoteHost(
    name: String,
    host: String,
    user: String? = null,
    port: Int = 22
): Result<Unit> = p3PostJson("/gateway/remotes/save", buildJsonObject {
    put("name", name)
    put("host", host)
    if (!user.isNullOrBlank()) put("user", user)
    if (port > 0) put("port", port)
}).map { }

suspend fun ApiClient.deleteRemoteHost(remoteId: String, name: String? = null): Result<Unit> =
    p3PostJson("/gateway/remotes/delete", buildJsonObject {
        put("remoteId", remoteId)
        if (!name.isNullOrBlank()) put("name", name)
    }).map { }

// endregion

// region 3. Marketplace, Plugin Uninstall & Plugin/MCP OAuth

suspend fun ApiClient.searchMarketplace(query: String, kind: String? = null, limit: Int = 20): Result<MarketplaceSearchResponse> {
    val params = mutableListOf("q=${urlEnc(query)}", "limit=$limit")
    if (!kind.isNullOrBlank()) params.add("kind=${urlEnc(kind)}")
    return p3Get("/gateway/marketplace/search?${params.joinToString("&")}").mapCatching { json.decodeFromString(it) }
}

suspend fun ApiClient.fetchMarketplaceFeatured(): Result<MarketplaceSearchResponse> =
    p3Get("/gateway/marketplace/featured").mapCatching { json.decodeFromString(it) }

suspend fun ApiClient.deletePlugin(pluginId: String): Result<Unit> =
    p3PostJson("/gateway/plugins/delete", buildJsonObject { put("pluginId", pluginId) }).map { }

suspend fun ApiClient.startPluginAuthSignIn(plugin: String, provider: String, accountId: String? = null): Result<OAuthStartResponse> =
    p3PostJson("/gateway/plugins/auth/start", buildJsonObject {
        put("plugin", plugin)
        put("provider", provider)
        if (!accountId.isNullOrBlank()) put("accountId", accountId)
    }).mapCatching { json.decodeFromString(it) }

suspend fun ApiClient.signOutPluginAuthProvider(plugin: String, provider: String, accountId: String? = null): Result<Unit> =
    p3PostJson("/gateway/plugins/auth/signout", buildJsonObject {
        put("plugin", plugin)
        put("provider", provider)
        if (!accountId.isNullOrBlank()) put("accountId", accountId)
    }).map { }

suspend fun ApiClient.setDefaultPluginAuthAccount(plugin: String, provider: String, accountId: String): Result<Unit> =
    p3PostJson("/gateway/plugins/auth/default", buildJsonObject {
        put("plugin", plugin)
        put("provider", provider)
        put("accountId", accountId)
    }).map { }

suspend fun ApiClient.startMcpOAuthSignIn(serverName: String): Result<OAuthStartResponse> =
    p3PostJson("/gateway/mcp/oauth/start", buildJsonObject {
        put("serverName", serverName)
    }).mapCatching { json.decodeFromString(it) }

suspend fun ApiClient.completeMcpOAuth(serverName: String, code: String, state: String? = null): Result<Unit> =
    p3PostJson("/gateway/mcp/oauth/complete", buildJsonObject {
        put("serverName", serverName)
        put("authorizationCode", code)
        if (!state.isNullOrBlank()) put("state", state)
    }).map { }

suspend fun ApiClient.disconnectMcpOAuth(serverName: String): Result<Unit> =
    p3PostJson("/gateway/mcp/oauth/disconnect", buildJsonObject {
        put("serverName", serverName)
    }).map { }

suspend fun ApiClient.forwardLoopbackOAuthCallback(callbackUrl: String): Result<OAuthCallbackForwardResponse> =
    p3PostJson("/gateway/oauth/callback-forward", buildJsonObject {
        put("callbackUrl", callbackUrl)
    }).mapCatching { json.decodeFromString(it) }

// endregion

// region 4. Desktop Self-Update & Changelog

suspend fun ApiClient.fetchDesktopUpdateStatus(
    baseUrlOverride: String? = null,
    context: GatewayRequestContext? = null
): Result<DesktopUpdateStatus> =
    p3Get("/gateway/desktop/update", baseUrlOverride = baseUrlOverride, context = context)
        .mapCatching { json.decodeFromString(it) }

suspend fun ApiClient.fetchDesktopChangelog(
    version: String? = null,
    baseUrlOverride: String? = null,
    context: GatewayRequestContext? = null
): Result<DesktopChangelogResponse> {
    val q = if (!version.isNullOrBlank()) "?version=${urlEnc(version)}" else ""
    return p3Get("/gateway/desktop/changelog$q", baseUrlOverride = baseUrlOverride, context = context)
        .mapCatching { json.decodeFromString(it) }
}

suspend fun ApiClient.applyDesktopUpdate(
    baseUrlOverride: String? = null,
    context: GatewayRequestContext? = null
): Result<DesktopApplyUpdateResponse> =
    p3PostJson(
        "/gateway/desktop/update/apply",
        buildJsonObject { put("confirm", true) },
        baseUrlOverride = baseUrlOverride,
        context = context
    ).mapCatching { json.decodeFromString(it) }

suspend fun ApiClient.fetchGatewayVersion(
    baseUrlOverride: String? = null,
    context: GatewayRequestContext? = null
): Result<GatewayVersionInfo> =
    p3Get("/api/v1/version", baseUrlOverride = baseUrlOverride, context = context)
        .mapCatching { json.decodeFromString(it) }

suspend fun ApiClient.fetchGatewaySelfUpdateStatus(
    refresh: Boolean = false,
    channel: String? = null,
    baseUrlOverride: String? = null,
    context: GatewayRequestContext? = null
): Result<GatewaySelfUpdateStatus> {
    val params = mutableListOf<String>()
    if (refresh) params.add("refresh=1")
    val ch = channel?.trim().orEmpty()
    if (ch.isNotEmpty()) params.add("channel=${urlEnc(ch)}")
    val qs = if (params.isEmpty()) "" else "?${params.joinToString("&")}"
    return p3Get("/gateway/self/update$qs", baseUrlOverride = baseUrlOverride, context = context)
        .mapCatching { json.decodeFromString(it) }
}

suspend fun ApiClient.applyGatewaySelfUpdate(
    channel: String? = null,
    baseUrlOverride: String? = null,
    context: GatewayRequestContext? = null
): Result<GatewaySelfUpdateApplyResponse> =
    p3PostJson(
        "/gateway/self/update/apply",
        buildJsonObject {
            put("confirm", true)
            val ch = channel?.trim().orEmpty()
            if (ch.isNotEmpty()) put("channel", ch)
        },
        baseUrlOverride = baseUrlOverride,
        context = context
    ).mapCatching { json.decodeFromString(it) }

// endregion

// region 5. Workspace Code & File Search

suspend fun ApiClient.searchWorkspaceCode(
    cascadeId: String,
    query: String,
    isRegex: Boolean = false,
    caseSensitive: Boolean = false,
    maxResults: Int = 60
): Result<List<CodeSearchHit>> {
    val payload = buildJsonObject {
        put("cascadeId", cascadeId)
        put("query", query)
        put("isRegex", isRegex)
        put("caseSensitive", caseSensitive)
        put("maxResults", maxResults)
    }
    return p3PostJson("/gateway/search/code", payload).mapCatching {
        json.decodeFromString<CodeSearchResponse>(it).results
    }
}

suspend fun ApiClient.searchWorkspaceFiles(
    cascadeId: String,
    query: String,
    maxResults: Int = 60
): Result<List<FileSearchHit>> {
    val payload = buildJsonObject {
        put("cascadeId", cascadeId)
        put("query", query)
        put("maxResults", maxResults)
    }
    return p3PostJson("/gateway/search/files", payload).mapCatching {
        json.decodeFromString<FileSearchResponse>(it).results
    }
}

// endregion

// region 6. Artifact Version Snapshots

suspend fun ApiClient.fetchArtifactSnapshots(
    cascadeId: String,
    artifactUri: String? = null
): Result<List<ArtifactSnapshotItem>> {
    val params = mutableListOf("cascadeId=${urlEnc(cascadeId)}")
    if (!artifactUri.isNullOrBlank()) params.add("artifactUri=${urlEnc(artifactUri)}")
    return p3Get("/gateway/artifacts/snapshots?${params.joinToString("&")}").mapCatching {
        json.decodeFromString<ArtifactSnapshotsResponse>(it).snapshots
    }
}

// endregion

// region 7. Worktree PR & Conversation Starring

suspend fun ApiClient.updateWorktreePR(
    cascadeId: String,
    title: String? = null,
    body: String? = null,
    draft: Boolean = false
): Result<WorktreePRResponse> =
    p3PostJson("/gateway/worktree/pr", buildJsonObject {
        put("cascadeId", cascadeId)
        if (!title.isNullOrBlank()) put("title", title)
        if (!body.isNullOrBlank()) put("body", body)
        put("draft", draft)
    }).mapCatching { json.decodeFromString(it) }

suspend fun ApiClient.setCascadeStarred(cascadeId: String, starred: Boolean): Result<StarCascadeResponse> =
    p3PostJson("/gateway/cascade/star", buildJsonObject {
        put("cascadeId", cascadeId)
        put("starred", starred)
    }).mapCatching { json.decodeFromString(it) }

suspend fun ApiClient.setCascadeMuted(cascadeId: String, muted: Boolean): Result<MuteCascadeResponse> =
    p3PostJson("/gateway/cascade/mute", buildJsonObject {
        put("cascadeId", cascadeId)
        put("muted", muted)
    }).mapCatching { json.decodeFromString(it) }

suspend fun ApiClient.fetchFileTransferLimits(): Result<FileTransferLimits> =
    p3Get("/gateway/file-limits").mapCatching {
        val parsed = json.decodeFromString<FileTransferLimits>(it)
        val normUpload = AttachmentRules.setConfiguredMaxUploadMB(parsed.maxUploadMB)
        prefs.maxUploadMB = normUpload
        parsed.copy(maxUploadMB = normUpload)
    }

suspend fun ApiClient.updateFileTransferLimits(
    maxPreviewMB: Int? = null,
    maxDownloadMB: Int? = null,
    maxUploadMB: Int? = null
): Result<FileTransferLimits> =
    p3PostJson("/gateway/file-limits", buildJsonObject {
        if (maxPreviewMB != null) put("maxPreviewMB", maxPreviewMB)
        if (maxDownloadMB != null) put("maxDownloadMB", maxDownloadMB)
        if (maxUploadMB != null) put("maxUploadMB", maxUploadMB)
    }).mapCatching {
        val parsed = json.decodeFromString<FileTransferLimits>(it)
        val normUpload = AttachmentRules.setConfiguredMaxUploadMB(parsed.maxUploadMB)
        prefs.maxUploadMB = normUpload
        parsed.copy(maxUploadMB = normUpload)
    }

suspend fun ApiClient.fetchConversationOrder(): Result<ConversationOrderPrefs> =
    p3Get("/gateway/conversation-order").mapCatching { json.decodeFromString(it) }

suspend fun ApiClient.updateConversationOrder(
    orderMode: String? = null,
    folderOrderAnchored: Boolean? = null,
    customConversationOrder: Map<String, List<String>>? = null,
    customFolderOrder: List<String>? = null,
    pinnedFolderIds: List<String>? = null,
    pinnedConversationOrder: List<String>? = null,
    expandedFolderIds: List<String>? = null,
    collapsedFolderIds: List<String>? = null,
    baseRev: Long? = null,
    ifUnsetOnly: Boolean = false
): Result<ConversationOrderPrefs> =
    p3PostJson("/gateway/conversation-order", buildJsonObject {
        if (!orderMode.isNullOrBlank()) put("orderMode", orderMode)
        if (folderOrderAnchored != null) put("folderOrderAnchored", folderOrderAnchored)
        if (customConversationOrder != null) {
            put("customConversationOrder", buildJsonObject {
                customConversationOrder.forEach { (k, v) ->
                    put(k, kotlinx.serialization.json.JsonArray(v.map { kotlinx.serialization.json.JsonPrimitive(it) }))
                }
            })
        }
        if (customFolderOrder != null) {
            put("customFolderOrder", kotlinx.serialization.json.JsonArray(customFolderOrder.map { kotlinx.serialization.json.JsonPrimitive(it) }))
        }
        if (pinnedFolderIds != null) {
            put("pinnedFolderIds", kotlinx.serialization.json.JsonArray(pinnedFolderIds.map { kotlinx.serialization.json.JsonPrimitive(it) }))
        }
        if (pinnedConversationOrder != null) {
            put("pinnedConversationOrder", kotlinx.serialization.json.JsonArray(pinnedConversationOrder.map { kotlinx.serialization.json.JsonPrimitive(it) }))
        }
        if (expandedFolderIds != null) {
            put("expandedFolderIds", kotlinx.serialization.json.JsonArray(expandedFolderIds.map { kotlinx.serialization.json.JsonPrimitive(it) }))
        }
        if (collapsedFolderIds != null) {
            put("collapsedFolderIds", kotlinx.serialization.json.JsonArray(collapsedFolderIds.map { kotlinx.serialization.json.JsonPrimitive(it) }))
        }
        if (baseRev != null && baseRev > 0L) put("baseRev", baseRev)
        if (ifUnsetOnly) put("ifUnsetOnly", true)
    }).mapCatching { json.decodeFromString(it) }

suspend fun ApiClient.dismissAttention(
    cascadeId: String,
    kind: String = "all",
    totalSteps: Int = 0,
    restore: Boolean = false
): Result<Long> =
    p3PostJson("/gateway/cascade/attention/dismiss", buildJsonObject {
        put("cascadeId", cascadeId)
        put("kind", kind)
        if (totalSteps > 0) put("totalSteps", totalSteps)
        if (restore) put("restore", true)
    }).map { raw ->
        runCatching {
            val obj = json.parseToJsonElement(raw) as? kotlinx.serialization.json.JsonObject
            (obj?.get("attentionRev") as? kotlinx.serialization.json.JsonPrimitive)?.content?.toLongOrNull() ?: 0L
        }.getOrDefault(0L)
    }

suspend fun ApiClient.fetchAIAssistLogs(
    limit: Int = 100,
    module: String = "",
    status: String = ""
): Result<TranslationLogsResponse> {
    val params = mutableListOf("limit=$limit")
    if (module.isNotBlank()) params.add("module=${urlEnc(module)}")
    if (status.isNotBlank()) params.add("status=${urlEnc(status)}")
    return p3Get("/gateway/ai-assist/logs?${params.joinToString("&")}").mapCatching {
        json.decodeFromString(it)
    }
}

suspend fun ApiClient.clearAIAssistLogs(): Result<Boolean> =
    p3Delete("/gateway/ai-assist/logs").map { true }

suspend fun ApiClient.fetchUIPreferences(): Result<RoamingUIPreferences> =
    p3Get("/gateway/ui-preferences").mapCatching { json.decodeFromString(it) }

suspend fun ApiClient.updateUIPreferences(
    showToolDetails: Boolean? = null,
    showRunningTasksExpanded: Boolean? = null,
    showAlwaysContextMeter: Boolean? = null,
    newChatLaunchpadEnabled: Boolean? = null,
    weeklyPaceCursor: Boolean? = null,
    modelPickerQuotaEnabled: Boolean? = null,
    modelPickerQuotaWindow: String? = null,
    showInputBarPermissionChip: Boolean? = null,
    confirmBeforeStop: Boolean? = null,
    groupByWorkspace: Boolean? = null,
    selectedQuotaBucket: String? = null,
    cockpitEmailMasked: Boolean? = null,
    shareCardSkinId: String? = null,
    displayCurrency: String? = null,
    appLanguage: String? = null,
    ifUnsetOnly: Boolean = false
): Result<RoamingUIPreferences> =
    p3PostJson("/gateway/ui-preferences", buildJsonObject {
        if (showToolDetails != null) put("showToolDetails", showToolDetails)
        if (showRunningTasksExpanded != null) put("showRunningTasksExpanded", showRunningTasksExpanded)
        if (showAlwaysContextMeter != null) put("showAlwaysContextMeter", showAlwaysContextMeter)
        if (newChatLaunchpadEnabled != null) put("newChatLaunchpadEnabled", newChatLaunchpadEnabled)
        if (weeklyPaceCursor != null) put("weeklyPaceCursor", weeklyPaceCursor)
        if (modelPickerQuotaEnabled != null) put("modelPickerQuotaEnabled", modelPickerQuotaEnabled)
        if (modelPickerQuotaWindow != null) put("modelPickerQuotaWindow", modelPickerQuotaWindow)
        if (showInputBarPermissionChip != null) put("showInputBarPermissionChip", showInputBarPermissionChip)
        if (confirmBeforeStop != null) put("confirmBeforeStop", confirmBeforeStop)
        if (groupByWorkspace != null) put("groupByWorkspace", groupByWorkspace)
        if (selectedQuotaBucket != null) put("selectedQuotaBucket", selectedQuotaBucket)
        if (cockpitEmailMasked != null) put("cockpitEmailMasked", cockpitEmailMasked)
        if (shareCardSkinId != null) put("shareCardSkinId", shareCardSkinId)
        if (displayCurrency != null) put("displayCurrency", displayCurrency)
        if (appLanguage != null) put("appLanguage", appLanguage)
        if (ifUnsetOnly) put("ifUnsetOnly", true)
    }).mapCatching { json.decodeFromString(it) }

// endregion

// region 8. Antigravity 2.39.0 Personal Gemini API Key, Lifecycle Hooks & Remote Tools

suspend fun ApiClient.fetchGeminiApiKeyStatus(): Result<GeminiApiKeyStatusResponse> =
    p3Get("/gateway/account/gemini-api-key").mapCatching { json.decodeFromString(it) }

suspend fun ApiClient.setGeminiApiKey(apiKey: String): Result<GeminiApiKeyUpdateResponse> =
    p3PostJson("/gateway/account/gemini-api-key", buildJsonObject {
        put("apiKey", apiKey)
    }).mapCatching { json.decodeFromString(it) }

suspend fun ApiClient.fetchLifecycleHooks(
    workspacePath: String? = null,
    workspaceUri: String? = null,
    projectId: String? = null
): Result<HooksListResponseDto> {
    val parts = mutableListOf<String>()
    if (!workspacePath.isNullOrBlank()) parts.add("workspacePath=${java.net.URLEncoder.encode(workspacePath, "UTF-8")}")
    if (!workspaceUri.isNullOrBlank()) parts.add("workspaceUri=${java.net.URLEncoder.encode(workspaceUri, "UTF-8")}")
    if (!projectId.isNullOrBlank()) parts.add("projectId=${java.net.URLEncoder.encode(projectId, "UTF-8")}")
    val qs = if (parts.isEmpty()) "" else "?" + parts.joinToString("&")
    return p3Get("/gateway/hooks$qs").mapCatching { json.decodeFromString(it) }
}

suspend fun ApiClient.toggleLifecycleHook(
    scope: String,
    name: String,
    enabled: Boolean,
    sourceDir: String? = null,
    workspacePath: String? = null,
    workspaceUri: String? = null,
    projectId: String? = null
): Result<HooksListResponseDto> =
    p3PostJson("/gateway/hooks/toggle", buildJsonObject {
        put("scope", scope)
        put("name", name)
        put("enabled", enabled)
        if (!sourceDir.isNullOrBlank()) put("sourceDir", sourceDir)
        if (!workspacePath.isNullOrBlank()) put("workspacePath", workspacePath)
        if (!workspaceUri.isNullOrBlank()) put("workspaceUri", workspaceUri)
        if (!projectId.isNullOrBlank()) put("projectId", projectId)
    }).mapCatching { json.decodeFromString(it) }

suspend fun ApiClient.moveRemoteConversationToProject(
    cascadeId: String,
    projectId: String? = null,
    createProjectName: String? = null,
    standalone: Boolean = false
): Result<RemoteMoveProjectResponse> =
    p3PostJson("/gateway/remote/move-project", buildJsonObject {
        put("cascadeId", cascadeId)
        put("standalone", standalone)
        if (!projectId.isNullOrBlank()) put("projectId", projectId)
        if (!createProjectName.isNullOrBlank()) put("createProjectName", createProjectName)
    }).mapCatching { json.decodeFromString(it) }

suspend fun ApiClient.fetchRemoteSkills(workspacePath: String? = null): Result<RemoteSkillsListResponse> {
    val qs = if (!workspacePath.isNullOrBlank()) {
        "?workspacePath=${java.net.URLEncoder.encode(workspacePath, "UTF-8")}"
    } else ""
    return p3Get("/gateway/remote/skills$qs").mapCatching { json.decodeFromString(it) }
}

suspend fun ApiClient.uploadRemoteSkill(skillPath: String, name: String): Result<RemoteActionBasicResponse> =
    p3PostJson("/gateway/remote/skills", buildJsonObject {
        put("skillPath", skillPath)
        put("name", name)
    }).mapCatching { json.decodeFromString(it) }

suspend fun ApiClient.fetchRemotePlugins(): Result<RemotePluginsListResponse> =
    p3Get("/gateway/remote/plugins").mapCatching { json.decodeFromString(it) }

suspend fun ApiClient.setDefaultRemotePlugin(pluginId: String, enabled: Boolean = true): Result<RemoteActionBasicResponse> =
    p3PostJson("/gateway/remote/plugins", buildJsonObject {
        put("action", "set_default")
        put("pluginId", pluginId)
        put("enabled", enabled)
    }).mapCatching { json.decodeFromString(it) }

// endregion
