package com.antigravity.mobile.data.service

import com.antigravity.mobile.ui.util.loc
import android.content.Context
import android.os.Build
import android.util.Base64
import android.util.Log
import com.antigravity.mobile.data.model.*
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.withContext
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.*
import okhttp3.Cache
import okhttp3.CacheControl
import okhttp3.Call
import okhttp3.Callback
import okhttp3.ConnectionPool
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import okio.source
import java.io.File
import java.io.IOException
import java.net.URLDecoder
import java.net.URLEncoder
import java.time.Instant
import java.util.concurrent.TimeUnit
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException

import com.antigravity.mobile.data.service.ApiClient.*
import com.antigravity.mobile.data.service.ApiClient.Companion.IMAGE_PREVIEW_FULL
import com.antigravity.mobile.data.service.ApiClient.Companion.IMAGE_PREVIEW_THUMB
import com.antigravity.mobile.data.service.ApiClient.Companion.LARGE_PAYLOAD_TIMEOUT_BYTE_THRESHOLD
import com.antigravity.mobile.data.service.ApiClient.Companion.MAX_MESSAGES_ETAG_ENTRIES
import com.antigravity.mobile.data.service.ApiClient.Companion.SEND_MESSAGE_DEFAULT_TIMEOUT_SECONDS
import com.antigravity.mobile.data.service.ApiClient.Companion.SEND_MESSAGE_MEDIA_TIMEOUT_SECONDS
import com.antigravity.mobile.data.service.ApiClient.Companion.buildMediaRawUrl
import com.antigravity.mobile.data.service.ApiClient.Companion.formatCloudflareTunnelOfflineError
import com.antigravity.mobile.data.service.ApiClient.Companion.getOrCreateSharedHttpCache
import com.antigravity.mobile.data.service.ApiClient.Companion.isConfiguredGatewayOrigin
import com.antigravity.mobile.data.service.ApiClient.Companion.isLegacyDeliveryStrategyUnsupportedError
import com.antigravity.mobile.data.service.ApiClient.Companion.mediaCacheKey
import com.antigravity.mobile.data.service.ApiClient.Companion.normalizeMediaCascadeId
import com.antigravity.mobile.data.service.ApiClient.Companion.resolveSendMessageTimeoutSeconds
import com.antigravity.mobile.data.service.ApiClient.Companion.stripFileSchemeForGateway
import com.antigravity.mobile.data.service.ApiClient.Companion.stripImagePreview
import com.antigravity.mobile.data.service.ApiClient.Companion.withImagePreview

internal suspend fun ApiClient.downloadFileImpl(
    uri: String,
    targetFile: java.io.File,
    cascadeId: String?,
    onProgress: ((progress: Float, written: Long, total: Long) -> Unit)?
) : Result<java.io.File> = downloadFileConditional(
    uri = uri,
    targetFile = targetFile,
    cascadeId = cascadeId,
    ifNoneMatch = null,
    onProgress = onProgress
).map { it.file }


internal suspend fun ApiClient.downloadFileConditionalImpl(
    uri: String,
    targetFile: java.io.File,
    cascadeId: String?,
    ifNoneMatch: String?,
    onProgress: ((progress: Float, written: Long, total: Long) -> Unit)?
) : Result<DownloadedFileResult> = withContext(Dispatchers.IO) {
    val dlStartedMs = android.os.SystemClock.elapsedRealtime()
    val dlFileLabel = targetFile.name.ifBlank { uri.substringAfterLast('/') }.take(80)
    try {
        // Document/image download sheet (DocumentPreviewSheet) always downloads the untouched original file.
        val resolvedUrl = stripImagePreview(resolveMediaURL(uri))
        var parsedTarget = resolvedUrl.toHttpUrlOrNull()
            ?: return@withContext Result.failure(IllegalArgumentException("无效的文件链接".loc))
        val isGatewayOrigin = isConfiguredGatewayOrigin(parsedTarget, prefs)
        val cleanCascadeId = cascadeId?.trim().orEmpty()
        if (isGatewayOrigin &&
            cleanCascadeId.isNotEmpty() &&
            parsedTarget.encodedPath.endsWith("/api/v1/files/raw") &&
            parsedTarget.queryParameter("cascade_id").isNullOrBlank()
        ) {
            parsedTarget = parsedTarget.newBuilder()
                .addQueryParameter("cascade_id", cleanCascadeId)
                .build()
        }
        val cleanIfNoneMatch = ifNoneMatch?.trim().orEmpty()
        val request = Request.Builder()
            .url(parsedTarget)
            .cacheControl(CacheControl.FORCE_NETWORK)
            .apply {
                if (cleanIfNoneMatch.isNotEmpty()) {
                    header("If-None-Match", cleanIfNoneMatch)
                }
                if (isGatewayOrigin) {
                    prefs.deviceToken?.takeIf { it.isNotBlank() }?.let { token ->
                        header("Authorization", "Bearer $token")
                    }
                }
                if (onProgress != null) {
                    tag(E2eeDownloadProgressTag::class.java, E2eeDownloadProgressTag(onProgress))
                }
            }
            .build()

        // Use a dedicated 60s read/write timeout (aligned with iOS) rather than the default 30s
        // API client so slow relay/E2EE file fetches are not cut off prematurely while genuine
        // stalls still surface a clear timeout error promptly.
        val call = clientWithTimeoutSeconds(60L).newCall(request)
        val cancelHandle = coroutineContext[Job]?.invokeOnCompletion { cause ->
            if (cause != null) {
                try {
                    call.cancel()
                } catch (_: Throwable) {}
            }
        }
        var tempFile: java.io.File? = null
        try {
            call.await().use { response ->
                if (response.code == 304) {
                    val respETag = response.header("ETag")?.trim()?.takeIf { it.isNotEmpty() }
                        ?: cleanIfNoneMatch.takeIf { it.isNotEmpty() }
                    return@withContext Result.success(
                        DownloadedFileResult(
                            file = targetFile,
                            etag = respETag,
                            notModified = true
                        )
                    )
                }
                if (!response.isSuccessful) {
                    val (mgyCode, detail) = ErrorDiagnostics.extractResponseSummary(response)
                    val formatted = ErrorDiagnostics.formatHttpResponseError(response)
                    val msg = if ((mgyCode == "preview_limit_exceeded" || mgyCode == "download_limit_exceeded") &&
                        detail.isNotBlank() &&
                        !detail.startsWith("HTTP ", ignoreCase = true)
                    ) {
                        "$detail (HTTP ${response.code} [$mgyCode])"
                    } else {
                        formatted
                    }
                    val elapsedMs = android.os.SystemClock.elapsedRealtime() - dlStartedMs
                    DiagnosticLogStore.record(
                        "File",
                        "downloadFile HTTP ${response.code} file=$dlFileLabel ms=$elapsedMs: $msg",
                        level = "ERROR"
                    )
                    return@withContext Result.failure(HttpStatusException(response.code, msg))
                }
                val body = response.body ?: return@withContext Result.failure(RuntimeException("空响应体".loc))
                val totalLength = body.contentLength()
                val respETag = response.header("ETag")?.trim()?.takeIf { it.isNotEmpty() }

                targetFile.parentFile?.mkdirs()
                val candidateTemp = java.io.File(targetFile.parentFile, "${targetFile.name}.${System.nanoTime()}.tmp")
                tempFile = candidateTemp
                candidateTemp.outputStream().use { output ->
                    body.byteStream().use { input ->
                        val buffer = ByteArray(8192)
                        var bytesWritten = 0L
                        var lastEmittedProgress = 0f
                        var lastEmitMs = 0L
                        var read: Int
                        while (input.read(buffer).also { read = it } != -1) {
                            coroutineContext.ensureActive()
                            output.write(buffer, 0, read)
                            bytesWritten += read
                            if (onProgress != null) {
                                val rawProgress = if (totalLength > 0) {
                                    (bytesWritten.toFloat() / totalLength.toFloat()).coerceIn(0f, 1f)
                                } else {
                                    0f
                                }
                                val monotonicProgress = maxOf(lastEmittedProgress, rawProgress)
                                val now = android.os.SystemClock.elapsedRealtime()
                                val shouldEmit = monotonicProgress >= 1f ||
                                    lastEmittedProgress == 0f ||
                                    (now - lastEmitMs >= 50L && monotonicProgress - lastEmittedProgress >= 0.005f) ||
                                    (monotonicProgress - lastEmittedProgress >= 0.05f)
                                if (shouldEmit) {
                                    lastEmittedProgress = monotonicProgress
                                    lastEmitMs = now
                                    onProgress(monotonicProgress, bytesWritten, totalLength)
                                }
                            }
                        }
                        output.flush()
                    }
                }
                coroutineContext.ensureActive()
                if (targetFile.exists()) targetFile.delete()
                if (!candidateTemp.renameTo(targetFile)) {
                    candidateTemp.copyTo(targetFile, overwrite = true)
                    candidateTemp.delete()
                }
                tempFile = null
                val dlElapsedMs = android.os.SystemClock.elapsedRealtime() - dlStartedMs
                if (dlElapsedMs >= 3000L) {
                    DiagnosticLogStore.record(
                        "File",
                        "downloadFile slow file=$dlFileLabel bytes=${targetFile.length()} ms=$dlElapsedMs",
                        level = "WARN"
                    )
                }
                Result.success(
                    DownloadedFileResult(
                        file = targetFile,
                        etag = respETag,
                        notModified = false
                    )
                )
            }
        } catch (e: CancellationException) {
            tempFile?.delete()
            throw e
        } finally {
            cancelHandle?.dispose()
            tempFile?.delete()
        }
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        // Blocking OkHttp input.read() throws IOException("Canceled") when call.cancel() fires on
        // coroutine cancellation; propagate CancellationException instead of logging a false error.
        coroutineContext.ensureActive()
        val dlElapsedMs = android.os.SystemClock.elapsedRealtime() - dlStartedMs
        DiagnosticLogStore.recordError("File", "downloadFile failed file=$dlFileLabel ms=$dlElapsedMs", e)
        Result.failure(e)
    }
}

/**
 * Unpairs this device from the gateway and cleans up server-side state.
 */

internal suspend fun ApiClient.unpairImpl(
    baseUrlOverride: String? = null,
    tokenOverride: String? = null
) : Result<Unit> = withContext(Dispatchers.IO) {
    val baseUrl = (baseUrlOverride ?: currentBaseUrl)?.trim()?.trimEnd('/')
    val token = tokenOverride ?: prefs.deviceToken
    if (baseUrl.isNullOrBlank() || token.isNullOrBlank()) {
        return@withContext Result.success(Unit)
    }

    try {
        val endpoint = "$baseUrl/api/v1/auth/unpair"
        val body = "{}".toRequestBody(jsonMediaType)
        val reqBuilder = buildAuthorizedRequest(endpoint)
        if (!tokenOverride.isNullOrBlank()) {
            reqBuilder.header("Authorization", "Bearer $token")
        }
        val request = reqBuilder
            .post(body)
            .build()

        client.newCall(request).await().use { response ->
            Log.d("ApiClient", "Unpair response code: ${response.code}")
        }
        Result.success(Unit)
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Log.w("ApiClient", "Unpair call failed: ${e.message}")
        Result.failure(e)
    }
}

/**
 * Fetches revert preview for a cascade step.
 */

internal suspend fun ApiClient.getRevertPreviewImpl(
    cascadeId: String,
    stepIndex: Int
) : Result<RevertPreviewResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl?.trim()?.trimEnd('/')
        ?: return@withContext Result.failure(IllegalStateException("网关地址未配置".loc))

    try {
        val endpoint = "$baseUrl/gateway/cascade/revert/preview"
        val reqPayload = json.encodeToString(RevertPreviewRequest(cascadeId = cascadeId, stepIndex = stepIndex))
        val request = buildAuthorizedRequest(endpoint)
            .post(reqPayload.toRequestBody(jsonMediaType))
            .build()

        client.newCall(request).await().use { response ->
            if (!response.isSuccessful) {
                val errMsg = response.body?.string() ?: "HTTP ${response.code}"
                return@withContext Result.failure(RuntimeException("获取撤回预览失败: %s".loc(errMsg)))
            }
            val respStr = response.body?.string() ?: ""
            val preview = json.decodeFromString<RevertPreviewResponse>(respStr)
            Result.success(preview)
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

/**
 * Executes revert for a cascade step.
 */

internal suspend fun ApiClient.executeRevertImpl(
    cascadeId: String,
    stepIndex: Int,
    conversationOnly: Boolean
) : Result<Unit> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl?.trim()?.trimEnd('/')
        ?: return@withContext Result.failure(IllegalStateException("网关地址未配置".loc))

    try {
        val endpoint = "$baseUrl/gateway/cascade/revert/execute"
        val reqPayload = json.encodeToString(RevertExecuteRequest(cascadeId = cascadeId, stepIndex = stepIndex, conversationOnly = conversationOnly))
        val request = buildAuthorizedRequest(endpoint)
            .post(reqPayload.toRequestBody(jsonMediaType))
            .build()

        client.newCall(request).await().use { response ->
            if (!response.isSuccessful) {
                val errMsg = response.body?.string() ?: "HTTP ${response.code}"
                return@withContext Result.failure(RuntimeException("执行撤回失败: %s".loc(errMsg)))
            }
            Result.success(Unit)
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

// region 改动 diff / Git / 搜索 / 导出

/** POST 一个 JSON 到网关并返回响应文本；失败时优先取网关 {"error": "..."} 里的说明。 */

internal fun ApiClient.resetCompatRefreshThrottleImpl() {
    lastCompatRefreshAt = 0L
}

/**
 * 刷新网关的升级自检结果（GET /gateway/status 的 compat / cloud_conversations 字段）。
 * 仅在收到 HTTP 200 且上游已连接时进入 30 秒冷却；失败或上游未连接时不节流以便尽快重试。
 */

internal suspend fun ApiClient.refreshGatewayCompatImpl(
    force: Boolean
) : Result<GatewayCompat> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl?.trim()?.trimEnd('/')
        ?: return@withContext Result.failure(IllegalStateException("网关地址未配置".loc))
    // 列表会被频繁轮询；自检结果只在 Antigravity 重启/升级/切号时才会变，30 秒内不重复请求
    val now = System.currentTimeMillis()
    if (!force && now - lastCompatRefreshAt < 30_000L) return@withContext Result.success(GatewayCompatStore.state.value)
    val reqEpoch = GatewayRuntimeState.epoch
    val reqProfileId = GatewayProfileStore.sharedOrNull()?.activeProfileId
    try {
        val request = buildAuthorizedRequest("$baseUrl/gateway/status").get().build()
        client.newCall(request).await().use { response ->
            if (!response.isSuccessful) return@withContext Result.failure(RuntimeException("HTTP ${response.code}"))
            if (GatewayRuntimeState.epoch != reqEpoch) return@withContext Result.success(GatewayCompatStore.state.value)
            val bodyText = response.body?.string().orEmpty()
            val obj = runCatching { org.json.JSONObject(bodyText) }.getOrNull()
            val gwId = obj?.optString("gateway_id")?.takeIf { it.isNotBlank() }
            if (GatewayRuntimeState.isGatewayIdOwnedByInactiveProfile(gwId)) {
                return@withContext Result.failure(IllegalStateException("网关身份不匹配".loc))
            }
            val compat = GatewayCompat.fromStatusJson(bodyText)
            GatewayCompatStore.update(compat)
            var isConnected = false
            runCatching {
                if (obj != null) {
                    isConnected = obj.optString("status").equals("connected", ignoreCase = true)
                    val gwName = obj.optString("gateway_name").takeIf { it.isNotBlank() }
                    val plat = obj.optString("platform").takeIf { it.isNotBlank() }
                    val canDelegatePair = obj.optBoolean("can_delegate_pair", false)
                    val store = GatewayProfileStore.sharedOrNull()
                    val activeId = store?.activeProfileId
                    if (store != null && activeId != null && (reqProfileId == null || activeId == reqProfileId)) {
                        store.backfillGatewayMetadata(activeId, gwId, gwName, plat, canDelegatePair)
                    }
                    if (!plat.isNullOrBlank() &&
                        (reqProfileId == null || activeId == reqProfileId) &&
                        prefs.gatewayPlatform != plat
                    ) {
                        prefs.gatewayPlatform = plat
                    }
                }
            }
            lastCompatRefreshAt = if (isConnected) System.currentTimeMillis() else 0L
            Result.success(compat)
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

/** 手机端 "/" 菜单（系统命令 + 技能）；可携带会话或工作区作用域，便于多机 Hub 精准路由至对应节点。 */

internal suspend fun ApiClient.getSlashCommandsImpl(
    refresh: Boolean,
    cascadeId: String?,
    workspaceUri: String?,
    projectId: String?
) : Result<List<SlashCommandOption>> {
    val body = buildJsonObject {
        if (!cascadeId.isNullOrBlank()) put("cascadeId", cascadeId)
        if (!workspaceUri.isNullOrBlank()) put("workspaceUri", workspaceUri)
        if (!projectId.isNullOrBlank()) put("projectId", projectId)
    }.toString()
    return postGatewayJson(
        if (refresh) "/gateway/slash-commands?refresh=1" else "/gateway/slash-commands",
        body,
        "获取斜杠命令失败".loc
    ).mapCatching { json.decodeFromString<SlashCommandsResponse>(it).commands }
}

/** 可选模型目录（网关从 language_server 实时取，失败时返回内置兜底）。 */

internal suspend fun ApiClient.getModelsImpl(
    refresh: Boolean
) : Result<ModelsResponse> =
    postGatewayJson(
        if (refresh) "/gateway/models?refresh=1" else "/gateway/models",
        "{}",
        "获取模型列表失败".loc
    ).mapCatching { json.decodeFromString<ModelsResponse>(it) }

/** 本会话累计改动（正向 diff）。fromStepIndex 非空时只取该步骤起的改动；支持 summaryOnly 与分页参数。 */

internal suspend fun ApiClient.getCascadeChangesImpl(
    cascadeId: String,
    fromStepIndex: Int?,
    summaryOnly: Boolean?,
    offset: Int?,
    limit: Int?
) : Result<CascadeChangesResponse> =
    postGatewayJson(
        "/gateway/cascade/changes",
        json.encodeToString(
            CascadeChangesRequest(
                cascadeId = cascadeId,
                fromStepIndex = fromStepIndex,
                summaryOnly = summaryOnly,
                offset = offset,
                limit = limit
            )
        ),
        "获取本会话改动失败".loc
    ).mapCatching { json.decodeFromString<CascadeChangesResponse>(it) }

/** 会话章节语义标题（Antigravity 2.30.0 GetChapterTitles，经网关 /gateway/cascade/chapters 聚合并轮询收敛）。 */

internal suspend fun ApiClient.getChapterTitlesImpl(
    cascadeId: String,
    ranges: List<CascadeStepRange>
) : Result<List<CascadeChapterTitleItem>> =
    postGatewayJson(
        "/gateway/cascade/chapters",
        json.encodeToString(CascadeChaptersRequest(cascadeId = cascadeId, ranges = ranges)),
        "获取章节标题失败".loc
    ).mapCatching { json.decodeFromString<CascadeChaptersResponse>(it).chapters }


internal suspend fun ApiClient.getGitStatusImpl(
    cascadeId: String
) : Result<GitStatusResponse> =
    postGatewayJson(
        "/gateway/git/status",
        json.encodeToString(GitCascadeRequest(cascadeId = cascadeId)),
        "获取 Git 状态失败".loc
    ).mapCatching { json.decodeFromString<GitStatusResponse>(it) }


internal suspend fun ApiClient.getGitStatusByWorkspaceImpl(
    workspaceUri: String
) : Result<GitStatusResponse> =
    postGatewayJson(
        "/gateway/git/status",
        json.encodeToString(GitCascadeRequest(cascadeId = "", workspaceUri = workspaceUri)),
        "获取 Git 状态失败".loc
    ).mapCatching { json.decodeFromString<GitStatusResponse>(it) }


internal suspend fun ApiClient.gitCommitImpl(
    cascadeId: String,
    message: String,
    paths: List<String>,
    push: Boolean
) : Result<GitCommitResponse> =
    postGatewayJson(
        "/gateway/git/commit",
        json.encodeToString(GitCommitRequest(cascadeId = cascadeId, message = message, paths = paths, push = push)),
        "提交失败".loc
    ).mapCatching { json.decodeFromString<GitCommitResponse>(it) }


internal suspend fun ApiClient.gitPushImpl(
    cascadeId: String
) : Result<GitCommitResponse> =
    postGatewayJson(
        "/gateway/git/push",
        json.encodeToString(GitCascadeRequest(cascadeId = cascadeId)),
        "推送失败".loc
    ).mapCatching { json.decodeFromString<GitCommitResponse>(it) }

/** 会话内容全文搜索（language_server SearchConversations，经网关透传）。 */

internal suspend fun ApiClient.searchConversationsImpl(
    query: String
) : Result<List<ConversationSearchResult>> =
    postGatewayJson(
        "/api/exa.language_server_pb.LanguageServerService/SearchConversations",
        buildJsonObject { put("query", query) }.toString(),
        "搜索失败".loc
    ).mapCatching { json.decodeFromString<ConversationSearchResponse>(it).results }

/** 导出会话为 Markdown（language_server ConvertTrajectoryToMarkdown，经网关透传）。 */

internal suspend fun ApiClient.exportConversationMarkdownImpl(
    cascadeId: String
) : Result<String> =
    postGatewayJson(
        "/api/exa.language_server_pb.LanguageServerService/ConvertTrajectoryToMarkdown",
        buildJsonObject { put("conversationId", cascadeId) }.toString(),
        "导出失败".loc
    ).mapCatching { json.decodeFromString<MarkdownExportResponse>(it).markdown }

/** 获取当前挂载的所有 MCP 服务状态及工具清单（language_server GetMcpServerStates，经网关透传）。 */

internal suspend fun ApiClient.fetchMcpServerStatesImpl() : Result<List<McpServerState>> =
    postGatewayJson(
        "/api/exa.language_server_pb.LanguageServerService/GetMcpServerStates",
        "{}",
        "获取 MCP 服务状态失败".loc
    ).mapCatching { json.decodeFromString<GetMcpServerStatesResponse>(it).states ?: emptyList() }

/** 获取当前挂载的所有技能清单（language_server GetAllSkills，经网关透传；携带 cascadeId 时自动补全工作区局部技能）。 */

internal suspend fun ApiClient.fetchAllSkillsImpl(cascadeId: String? = null) : Result<List<SkillInfo>> {
    val cleanCid = cascadeId?.trim()?.takeIf {
        it.isNotEmpty() && !it.startsWith("local_draft_") && !it.startsWith("draft_")
    }
    val path = if (cleanCid != null) {
        "/api/exa.language_server_pb.LanguageServerService/GetAllSkills?cascadeId=${android.net.Uri.encode(cleanCid)}"
    } else {
        "/api/exa.language_server_pb.LanguageServerService/GetAllSkills"
    }
    return postGatewayJson(
        path,
        "{}",
        "获取技能清单失败".loc
    ).mapCatching { json.decodeFromString<GetAllSkillsResponse>(it).skills ?: emptyList() }
}

// endregion

internal suspend fun ApiClient.fetchAlertPreferencesImpl() : Result<AlertPreferencesPayload> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/api/v1/push/preferences"
    try {
        val req = buildAuthorizedRequest(url).get().build()
        client.newCall(req).await().use { response ->
            val bodyStr = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException("获取提醒设置失败 (%d)".loc(response.code)))
            }
            Result.success(AlertPreferencesPayload.decodeFromJson(bodyStr, json))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Log.w("ApiClient", "fetchAlertPreferences error: ${e.message}")
        Result.failure(e)
    }
}


internal suspend fun ApiClient.updateAlertPreferenceImpl(
    key: String,
    value: Boolean
) : Result<AlertPreferencesPayload> =
    updateAlertPreferences(mapOf(key to JsonPrimitive(value)))


internal suspend fun ApiClient.updateAlertPreferenceImpl(
    key: String,
    value: Int
) : Result<AlertPreferencesPayload> =
    updateAlertPreferences(mapOf(key to JsonPrimitive(value)))


internal suspend fun ApiClient.updateAlertPreferencesImpl(
    fields: Map<String, JsonPrimitive>
) : Result<AlertPreferencesPayload> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/api/v1/push/preferences"
    val payload = buildJsonObject {
        fields.forEach { (k, v) -> put(k, v) }
    }
    try {
        val req = buildAuthorizedRequest(url)
            .post(payload.toString().toRequestBody(jsonMediaType))
            .build()
        client.newCall(req).await().use { response ->
            val bodyStr = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException("保存提醒设置失败 (%d)".loc(response.code)))
            }
            Result.success(AlertPreferencesPayload.decodeFromJson(bodyStr, json))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Log.w("ApiClient", "updateAlertPreferences error: ${e.message}")
        Result.failure(e)
    }
}


internal suspend fun ApiClient.fetchAIAssistStatusImpl() : Result<AIAssistStatusPayload> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/gateway/ai-assist/prefs"
    try {
        val req = buildAuthorizedRequest(url)
            .header("X-MGY-AI-Assist-Capabilities", "translation-providers-v1,translation-providers-v2,translation-providers-v3")
            .header("Accept-Language", DeviceTitleTargetLanguage.current().bcp47Tag)
            .get()
            .build()
        client.newCall(req).await().use { response ->
            val bodyStr = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException("HTTP ${response.code}"))
            }
            Result.success(json.decodeFromString<AIAssistStatusPayload>(bodyStr))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Log.w("ApiClient", "fetchAIAssistStatus error: ${e.message}")
        Result.failure(e)
    }
}


internal fun ApiClient.extractGatewayErrorMessageImpl(
    bodyStr: String,
    statusCode: Int
) : String {
    val trimmed = bodyStr.trim()
    if (trimmed.startsWith("{")) {
        runCatching {
            val obj = json.parseToJsonElement(trimmed).jsonObject
            val err = obj["error"]?.jsonPrimitive?.contentOrNull?.trim()
                ?: obj["message"]?.jsonPrimitive?.contentOrNull?.trim()
            if (!err.isNullOrEmpty()) return err
        }
    }
    return "HTTP $statusCode"
}


internal suspend fun ApiClient.patchAIAssistPrefsImpl(
    patch: JsonObject
) : Result<AIAssistStatusPayload> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/gateway/ai-assist/prefs"
    try {
        val req = buildAuthorizedRequest(url)
            .header("X-MGY-AI-Assist-Capabilities", "translation-providers-v1,translation-providers-v2,translation-providers-v3")
            .header("Accept-Language", DeviceTitleTargetLanguage.current().bcp47Tag)
            .post(patch.toString().toRequestBody(jsonMediaType))
            .build()
        val isTest = patch["testConnection"]?.toString() == "true"
        val callClient = if (isTest) read24sClient else client
        callClient.newCall(req).await().use { response ->
            val bodyStr = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException(extractGatewayErrorMessage(bodyStr, response.code)))
            }
            Result.success(json.decodeFromString<AIAssistStatusPayload>(bodyStr))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Log.w("ApiClient", "patchAIAssistPrefs error: ${e.message}")
        Result.failure(e)
    }
}


internal suspend fun ApiClient.fetchAIAssistRemoteModelsImpl(
    engineMode: String,
    customBaseUrl: String,
    customApiKey: String?
) : Result<AIAssistModelsResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/gateway/ai-assist/models"
    try {
        val payload = buildJsonObject {
            put("engineMode", engineMode)
            put("customBaseUrl", customBaseUrl)
            val trimmedKey = customApiKey?.trim().orEmpty()
            if (trimmedKey.isNotEmpty()) {
                put("customApiKey", trimmedKey)
            }
        }
        val req = buildAuthorizedRequest(url)
            .header("X-MGY-AI-Assist-Capabilities", "translation-providers-v1,translation-providers-v2,translation-providers-v3")
            .header("Accept-Language", DeviceTitleTargetLanguage.current().bcp47Tag)
            .post(payload.toString().toRequestBody(jsonMediaType))
            .build()
        val callClient = read22sClient
        callClient.newCall(req).await().use { response ->
            val bodyStr = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException(extractGatewayErrorMessage(bodyStr, response.code)))
            }
            Result.success(json.decodeFromString<AIAssistModelsResponse>(bodyStr))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Log.w("ApiClient", "fetchAIAssistRemoteModels error: ${e.message}")
        Result.failure(e)
    }
}


internal suspend fun ApiClient.translateStepDetailsImpl(
    items: List<AIAssistTranslateItem>,
    targetLang: String,
    force: Boolean
) : Result<AIAssistTranslateResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/gateway/ai-assist/translate"
    try {
        val payload = json.encodeToString(
            AIAssistTranslateRequest.serializer(),
            AIAssistTranslateRequest(items = items, targetLang = targetLang, force = force)
        )
        val req = buildAuthorizedRequest(url)
            .post(payload.toRequestBody(jsonMediaType))
            .build()
        val callClient = read24sClient
        callClient.newCall(req).await().use { response ->
            val bodyStr = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException("HTTP ${response.code}"))
            }
            Result.success(json.decodeFromString<AIAssistTranslateResponse>(bodyStr))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Log.w("ApiClient", "translateStepDetails error: ${e.message}")
        Result.failure(e)
    }
}

