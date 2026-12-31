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

internal suspend fun ApiClient.fetchConversationsConditionalImpl(
    ifNoneMatch: String?,
    excludeArchived: Boolean
) : Result<ConditionalConversationsResult> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories"

    try {
        val reqBuilder = buildAuthorizedRequest(url)
            .post("{}".toRequestBody(jsonMediaType))
        if (excludeArchived) {
            reqBuilder.header("X-Exclude-Archived", "1")
        }
        val cleanIfNoneMatch = ifNoneMatch?.trim()?.takeIf { it.isNotEmpty() }
        if (cleanIfNoneMatch != null) {
            reqBuilder.header("If-None-Match", cleanIfNoneMatch)
        }
        val req = reqBuilder.build()

        client.newCall(req).await().use { response ->
            val responseEtag = response.header("ETag")?.trim()?.takeIf { it.isNotEmpty() }
            val headerArchivedCount = response.header("X-Archived-Count")?.trim()?.toIntOrNull()
            if (response.code == 304) {
                return@withContext Result.success(
                    ConditionalConversationsResult(
                        notModified = true,
                        etag = responseEtag ?: cleanIfNoneMatch,
                        archivedCount = headerArchivedCount
                    )
                )
            }
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException(formatHttpError(response, "获取会话列表失败".loc)))
            }
            val rawPartial = listOfNotNull(
                response.header("X-Hub-Partial-Nodes"),
                response.header("X-MGY-Partial-Nodes")
            ).joinToString(",")
            val partialNodes = rawPartial
                .split(",")
                .map { it.trim() }
                .filter { it.isNotEmpty() }
                .distinct()

            val bodyStr = response.body?.string() ?: "{}"
            val resp = try {
                json.decodeFromString<GetAllCascadeTrajectoriesResponse>(bodyStr)
            } catch (err: Exception) {
                if (err is CancellationException) throw err
                val contentType = response.header("Content-Type")?.takeIf { it.isNotBlank() } ?: "-"
                DiagnosticLogStore.record(
                    tag = "RPC",
                    message = "GetAllCascadeTrajectories decode failed (HTTP ${response.code}, bytes=${bodyStr.length}, ct=$contentType) | ${err.message}",
                    level = "ERROR"
                )
                throw err
            }
            val summaries = resp.trajectorySummaries ?: emptyMap()
            val localPinnedIds = prefs.getPinnedConversationIds()

            val list = summaries.mapNotNull { (id, summary) ->
                if (summary.isSubagent) return@mapNotNull null
                val localViewTime = prefs.getLastViewTime(id)
                val serverPinned = summary.annotations?.pinned == true
                val isPinned = if (summary.isSideQuestion == true) {
                    false
                } else {
                    if (serverPinned != localPinnedIds.contains(id)) {
                        prefs.setPinned(id, serverPinned)
                    }
                    serverPinned
                }
                val item = ConversationItem.fromSummary(
                    id = id,
                    summary = summary,
                    localViewTime = localViewTime,
                    isPinned = isPinned
                )
                if (item.isSubagent) return@mapNotNull null
                item
            }.sortedWith(
                compareByDescending<ConversationItem> { it.lastModifiedEpochMs }
                    .thenByDescending { it.id }
            )

            val resolvedArchivedCount = resp.archivedCount ?: headerArchivedCount
            Result.success(
                ConditionalConversationsResult(
                    notModified = false,
                    etag = responseEtag,
                    partialNodes = partialNodes,
                    items = list,
                    response = resp,
                    archivedCount = resolvedArchivedCount
                )
            )
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}


internal suspend fun ApiClient.fetchArchivedConversationsImpl(
    limit: Int,
    offset: Int,
    query: String,
    sort: String
) : Result<ArchivedConversationsPage> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val clampedLimit = limit.coerceIn(1, 200)
    val clampedOffset = offset.coerceAtLeast(0)
    val qEncoded = java.net.URLEncoder.encode(query.trim(), "UTF-8")
    val sortParam = when (sort) {
        "created" -> "created"
        "last_prompt" -> "last_prompt"
        else -> "activity"
    }
    val url = buildString {
        append(baseUrl)
        append("/gateway/conversations/archived?limit=")
        append(clampedLimit)
        append("&offset=")
        append(clampedOffset)
        append("&sort=")
        append(sortParam)
        if (qEncoded.isNotEmpty()) {
            append("&q=")
            append(qEncoded)
        }
    }
    try {
        val req = buildAuthorizedRequest(url).get().build()
        client.newCall(req).await().use { response ->
            if (response.code == 404) {
                return@withContext Result.failure(ArchivedEndpointUnsupportedException())
            }
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException(formatHttpError(response, "获取归档会话失败".loc)))
            }
            val bodyStr = response.body?.string() ?: "{}"
            val pageResp = try {
                json.decodeFromString<ArchivedConversationsPageResponse>(bodyStr)
            } catch (err: Exception) {
                if (err is CancellationException) throw err
                val contentType = response.header("Content-Type")?.takeIf { it.isNotBlank() } ?: "-"
                DiagnosticLogStore.record(
                    tag = "RPC",
                    message = "archived conversations decode failed (HTTP ${response.code}, bytes=${bodyStr.length}, ct=$contentType) | ${err.message}",
                    level = "ERROR"
                )
                throw err
            }
            val summaries = pageResp.trajectorySummaries ?: emptyMap()
            val ordered = pageResp.orderedIds ?: summaries.keys.toList()
            val items = ordered.mapNotNull { id ->
                val summary = summaries[id] ?: return@mapNotNull null
                if (summary.isSubagent) return@mapNotNull null
                val item = ConversationItem.fromSummary(
                    id = id,
                    summary = summary,
                    localViewTime = prefs.getLastViewTime(id),
                    isPinned = summary.annotations?.pinned == true
                )
                if (item.isSubagent) return@mapNotNull null
                if (!item.isArchived) item.copy(isArchived = true) else item
            }
            Result.success(
                ArchivedConversationsPage(
                    items = items,
                    total = pageResp.total,
                    offset = pageResp.offset,
                    limit = pageResp.limit,
                    hasMore = pageResp.hasMore,
                    nextOffset = pageResp.nextOffset
                )
            )
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

/**
 * Fetch all conversations via ConnectRPC GetAllCascadeTrajectories
 */

internal suspend fun ApiClient.fetchConversationsImpl() : Result<List<ConversationItem>> =
    fetchConversationsConditional(ifNoneMatch = null, excludeArchived = true).map { it.items }

/**
 * Fetch Cockpit Quota status
 */

internal suspend fun ApiClient.fetchCockpitQuotasImpl() : Result<CockpitQuotaResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/api/v1/cockpit/quotas"

    try {
        val req = buildAuthorizedRequest(url).get().build()
        client.newCall(req).await().use { response ->
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException("获取配额失败 (%d)".loc(response.code)))
            }
            val bodyStr = response.body?.string() ?: "{}"
            val quotaResp = json.decodeFromString<CockpitQuotaResponse>(bodyStr)
            Result.success(quotaResp)
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

/**
 * Fetch Cockpit Token History & 52-week Heatmap
 */

internal suspend fun ApiClient.fetchTokenHistoryImpl(
    force: Boolean
) : Result<TokenHistoryResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/api/v1/cockpit/tokens/history" + if (force) "?force=true" else ""

    try {
        val req = buildAuthorizedRequest(url).get().build()
        client.newCall(req).await().use { response ->
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException("获取 Token 历史失败 (%d)".loc(response.code)))
            }
            val bodyStr = response.body?.string() ?: "{}"
            val historyResp = json.decodeFromString<TokenHistoryResponse>(bodyStr)
            Result.success(historyResp)
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

/**
 * Refresh Cockpit Quota (lazy respects gateway cooldown; manual runs immediately)
 */

internal suspend fun ApiClient.refreshCockpitQuotasImpl(
    lazy: Boolean
) : Result<CockpitQuotaResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val mode = if (lazy) "lazy" else "manual"
    val url = "$baseUrl/api/v1/cockpit/refresh?mode=$mode"

    try {
        val req = buildAuthorizedRequest(url).post("{}".toRequestBody(jsonMediaType)).build()
        client.newCall(req).await().use { response ->
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException("刷新配额失败 (%d)".loc(response.code)))
            }
            val bodyStr = response.body?.string() ?: "{}"
            val quotaResp = json.decodeFromString<CockpitQuotaResponse>(bodyStr)
            Result.success(quotaResp)
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

/**
 * Switch active Cockpit Account
 */

internal suspend fun ApiClient.switchCockpitAccountImpl(
    accountId: String
) : Result<Unit> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/api/v1/cockpit/switch"

    val body = buildJsonObject {
        put("account_id", accountId)
    }.toString().toRequestBody(jsonMediaType)

    try {
        val req = buildAuthorizedRequest(url).post(body).build()
        clientWithTimeoutSeconds(120L).newCall(req).await().use { response ->
            if (response.isSuccessful) {
                Result.success(Unit)
            } else {
                Result.failure(RuntimeException(formatCockpitSwitchError(response)))
            }
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

/**
 * Redeem one banked quota reset for the currently active Antigravity account.
 */

internal suspend fun ApiClient.claimBankedQuotaResetImpl(
    resetId: String,
    requestId: String
) : Result<CockpitQuotaResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/api/v1/cockpit/claim-banked-reset"

    val body = buildJsonObject {
        put("reset_id", resetId)
        put("request_id", requestId)
    }.toString().toRequestBody(jsonMediaType)

    try {
        val req = buildAuthorizedRequest(url).post(body).build()
        clientWithTimeoutSeconds(20L).newCall(req).await().use { response ->
            val bodyStr = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                val parsedMsg = try {
                    val obj = json.parseToJsonElement(bodyStr).jsonObject
                    obj["error"]?.jsonPrimitive?.contentOrNull?.takeIf { it.isNotBlank() }
                } catch (_: Exception) {
                    null
                }
                return@withContext Result.failure(
                    RuntimeException(parsedMsg ?: "暂时无法重置额度，请稍后重试。".loc)
                )
            }
            val quotaResp = json.decodeFromString<CockpitQuotaResponse>(bodyStr.ifBlank { "{}" })
            Result.success(quotaResp)
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}


internal suspend fun ApiClient.fetchAutoSwitchConfigImpl() : Result<AutoSwitchResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/api/v1/cockpit/auto-switch"
    try {
        val req = buildAuthorizedRequest(url).get().build()
        client.newCall(req).await().use { response ->
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException("HTTP ${response.code}"))
            }
            val bodyStr = response.body?.string() ?: "{}"
            Result.success(json.decodeFromString<AutoSwitchResponse>(bodyStr))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}


internal suspend fun ApiClient.updateAutoSwitchConfigImpl(
    patch: JsonObject
) : Result<AutoSwitchResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/api/v1/cockpit/auto-switch"
    try {
        val body = patch.toString().toRequestBody(jsonMediaType)
        val req = buildAuthorizedRequest(url).post(body).build()
        client.newCall(req).await().use { response ->
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException("HTTP ${response.code}"))
            }
            val bodyStr = response.body?.string() ?: "{}"
            Result.success(json.decodeFromString<AutoSwitchResponse>(bodyStr))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

internal suspend fun ApiClient.fetchQuotaWarmupConfigImpl() : Result<QuotaWarmupResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/api/v1/cockpit/quota-warmup"
    try {
        val req = buildAuthorizedRequest(url).get().build()
        client.newCall(req).await().use { response ->
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException("HTTP ${response.code}"))
            }
            val bodyStr = response.body?.string() ?: "{}"
            Result.success(json.decodeFromString<QuotaWarmupResponse>(bodyStr))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

internal suspend fun ApiClient.updateQuotaWarmupConfigImpl(
    patch: JsonObject
) : Result<QuotaWarmupResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/api/v1/cockpit/quota-warmup"
    try {
        val body = patch.toString().toRequestBody(jsonMediaType)
        val req = buildAuthorizedRequest(url).post(body).build()
        client.newCall(req).await().use { response ->
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException("HTTP ${response.code}"))
            }
            val bodyStr = response.body?.string() ?: "{}"
            Result.success(json.decodeFromString<QuotaWarmupResponse>(bodyStr))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

internal suspend fun ApiClient.triggerQuotaWarmupNowImpl() : Result<QuotaWarmupResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/api/v1/cockpit/quota-warmup/trigger"
    try {
        val body = "{}".toRequestBody(jsonMediaType)
        val req = buildAuthorizedRequest(url).post(body).build()
        client.newCall(req).await().use { response ->
            val bodyStr = response.body?.string() ?: "{}"
            if (!response.isSuccessful) {
                val parsedErr = runCatching {
                    val decoded = json.decodeFromString<QuotaWarmupResponse>(bodyStr)
                    decoded.triggerResult?.error ?: decoded.status.lastTriggerError
                }.getOrNull()
                return@withContext Result.failure(RuntimeException(parsedErr?.takeIf { it.isNotBlank() } ?: "HTTP ${response.code}"))
            }
            Result.success(json.decodeFromString<QuotaWarmupResponse>(bodyStr))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

/**
 * Fetch workspace projects from gateway
 */

internal suspend fun ApiClient.fetchProjectsImpl() : Result<List<ProjectItem>> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/gateway/projects"

    try {
        val req = buildAuthorizedRequest(url).get().build()
        client.newCall(req).await().use { response ->
            if (!response.isSuccessful) {
                val friendly = formatHttpError(response, "获取工作区列表失败".loc)
                Log.e("ApiClient", "fetchProjects failed (${response.code}): $friendly")
                return@withContext Result.failure(RuntimeException(friendly))
            }
            val bodyStr = response.body?.string() ?: "[]"
            val list = json.decodeFromString<List<ProjectItem>>(bodyStr)
            Log.d("ApiClient", "fetchProjects successfully retrieved ${list.size} projects")
            if (prefs.gatewayPlatform == null) {
                for (item in list) {
                    val p = item.path.ifBlank { item.uri }
                    if (p.contains(":\\\\") || p.contains(":/") || p.contains(":\\") || (p.length >= 2 && p[1] == ':')) {
                        prefs.gatewayPlatform = "windows"
                        break
                    } else if (p.startsWith("/Users/")) {
                        prefs.gatewayPlatform = "darwin"
                        break
                    } else if (p.startsWith("/home/")) {
                        prefs.gatewayPlatform = "linux"
                        break
                    }
                }
            }
            Result.success(list)
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Log.e("ApiClient", "fetchProjects error: ${e.message}", e)
        Result.failure(e)
    }
}

/**
 * Fetch archived projects from gateway (?archived=only)
 */

internal suspend fun ApiClient.fetchArchivedProjectsImpl() : Result<List<ProjectItem>> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/gateway/projects?archived=only"
    try {
        val req = buildAuthorizedRequest(url).get().build()
        client.newCall(req).await().use { response ->
            if (!response.isSuccessful) {
                val friendly = formatHttpError(response, "获取已归档项目失败".loc)
                return@withContext Result.failure(RuntimeException(friendly))
            }
            val bodyStr = response.body?.string() ?: "[]"
            val list = json.decodeFromString<List<ProjectItem>>(bodyStr)
            Result.success(list)
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Log.e("ApiClient", "fetchArchivedProjects error: ${e.message}", e)
        Result.failure(e)
    }
}

/**
 * Archive or unarchive a project via Antigravity 2.40.0 SetProjectArchived bridge
 */

internal suspend fun ApiClient.setProjectArchivedImpl(
    projectId: String,
    archived: Boolean
) : Result<Unit> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val cleanId = projectId.trim()
    if (cleanId.isEmpty()) return@withContext Result.failure(IllegalArgumentException("缺少项目 ID".loc))
    val url = "$baseUrl/gateway/projects/archive"
    val payload = buildJsonObject {
        put("id", cleanId)
        put("archived", archived)
    }
    try {
        val req = buildAuthorizedRequest(url)
            .post(payload.toString().toRequestBody(jsonMediaType))
            .build()
        client.newCall(req).await().use { response ->
            if (response.isSuccessful) {
                Result.success(Unit)
            } else {
                val friendly = formatHttpError(response, if (archived) "归档项目失败".loc else "取消归档项目失败".loc)
                Result.failure(RuntimeException(friendly))
            }
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

/**
 * Update or clear custom alias for a workspace/project path
 */

internal suspend fun ApiClient.updateProjectAliasImpl(
    path: String,
    alias: String
) : Result<Unit> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/gateway/projects/alias"

    val payload = buildJsonObject {
        put("path", path.trim())
        put("alias", alias.trim())
    }

    try {
        val req = buildAuthorizedRequest(url)
            .post(payload.toString().toRequestBody(jsonMediaType))
            .build()

        client.newCall(req).await().use { response ->
            if (response.isSuccessful) {
                Result.success(Unit)
            } else {
                Result.failure(RuntimeException(formatHttpError(response, "修改工作区备注失败".loc)))
            }
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

/**
 * Create a new cascade session
 */

internal suspend fun ApiClient.createCascadeImpl(
    workspaceUri: String,
    prompt: String,
    model: String?,
    projectId: String?,
    cloud: Boolean,
    backend: String?
) : Result<String> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/gateway/cascade/new"

    val payload = buildJsonObject {
        put("workspaceUri", workspaceUri)
        put("prompt", prompt)
        model?.let { put("model", it) }
        projectId?.let { put("projectId", it) }
        if (cloud) {
            put("cloud", true)
            backend?.takeIf { it.isNotBlank() }?.let { put("backend", it) }
        }
    }

    try {
        val req = buildAuthorizedRequest(url)
            .post(payload.toString().toRequestBody(jsonMediaType))
            .build()

        client.newCall(req).await().use { response ->
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException(formatHttpError(response, "创建会话失败".loc)))
            }
            val bodyStr = response.body?.string() ?: "{}"
            val resObj = json.parseToJsonElement(bodyStr).jsonObject
            val cascadeId = resObj["cascadeId"]?.jsonPrimitive?.contentOrNull
            if (!cascadeId.isNullOrBlank()) {
                Result.success(cascadeId)
            } else {
                val err = resObj["error"]?.jsonPrimitive?.contentOrNull ?: "未能生成会话 ID".loc
                Result.failure(RuntimeException(err))
            }
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

/**
 * Delete a conversation
 */

internal suspend fun ApiClient.deleteConversationImpl(
    cascadeId: String
) : Result<Unit> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/api/exa.language_server_pb.LanguageServerService/DeleteCascadeTrajectory"

    val payload = buildJsonObject {
        put("cascadeId", cascadeId)
    }

    try {
        val req = buildAuthorizedRequest(url)
            .post(payload.toString().toRequestBody(jsonMediaType))
            .build()

        client.newCall(req).await().use { response ->
            if (response.isSuccessful) {
                Result.success(Unit)
            } else {
                Result.failure(RuntimeException(formatHttpError(response, "删除会话失败".loc)))
            }
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

/**
 * Rename conversation
 */

internal suspend fun ApiClient.renameConversationImpl(
    cascadeId: String,
    newTitle: String
) : Result<Unit> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations"

    val payload = buildJsonObject {
        put("cascadeIds", buildJsonArray { add(JsonPrimitive(cascadeId)) })
        put("annotations", buildJsonObject {
            put("title", newTitle.trim())
        })
        put("mergeAnnotations", true)
    }

    try {
        val req = buildAuthorizedRequest(url)
            .post(payload.toString().toRequestBody(jsonMediaType))
            .build()

        client.newCall(req).await().use { response ->
            if (response.isSuccessful) {
                Result.success(Unit)
            } else {
                Result.failure(RuntimeException(formatHttpError(response, "重命名会话失败".loc)))
            }
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

/**
 * Update pinned state of a conversation in upstream language_server
 */

internal suspend fun ApiClient.setConversationPinnedImpl(
    cascadeId: String,
    pinned: Boolean
) : Result<Unit> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations"

    val payload = buildJsonObject {
        put("cascadeIds", buildJsonArray { add(JsonPrimitive(cascadeId)) })
        put("annotations", buildJsonObject {
            put("pinned", pinned)
        })
        put("mergeAnnotations", true)
    }

    try {
        val req = buildAuthorizedRequest(url)
            .post(payload.toString().toRequestBody(jsonMediaType))
            .build()

        client.newCall(req).await().use { response ->
            if (response.isSuccessful) {
                Result.success(Unit)
            } else {
                Result.failure(RuntimeException(formatHttpError(response, "设置置顶状态失败".loc)))
            }
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

/**
 * Batch mark multiple conversations as read in upstream language_server via UpdateConversationAnnotations.
 */

internal suspend fun ApiClient.markConversationsAsReadImpl(
    cascadeIds: List<String>,
    viewDateIso: String
) : Result<Unit> = withContext(Dispatchers.IO) {
    val cleanedIds = cascadeIds.map { it.trim() }.filter { it.isNotEmpty() }.distinct()
    if (cleanedIds.isEmpty()) return@withContext Result.success(Unit)

    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations"
    val resolvedIso = viewDateIso.trim().ifEmpty {
        ConversationBatchReadPolicy.formatIsoUtc(System.currentTimeMillis())
    }

    val payload = buildJsonObject {
        put("cascadeIds", buildJsonArray {
            for (cid in cleanedIds) {
                add(JsonPrimitive(cid))
            }
        })
        put("annotations", buildJsonObject {
            put("markedAsUnread", false)
            put("lastUserViewTime", resolvedIso)
        })
        put("mergeAnnotations", true)
    }

    try {
        val req = buildAuthorizedRequest(url)
            .post(payload.toString().toRequestBody(jsonMediaType))
            .header("Connect-Protocol-Version", "1")
            .build()

        client.newCall(req).await().use { response ->
            if (response.isSuccessful) {
                Result.success(Unit)
            } else {
                val err = RuntimeException(formatHttpError(response, "更新未读状态失败".loc))
                DiagnosticLogStore.recordError(
                    tag = "Unread",
                    message = "UpdateConversationAnnotations(batch read x${cleanedIds.size}) failed",
                    throwable = err
                )
                Result.failure(err)
            }
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        DiagnosticLogStore.recordError(
            tag = "Unread",
            message = "UpdateConversationAnnotations(batch read x${cleanedIds.size}) failed",
            throwable = e
        )
        Result.failure(e)
    }
}

suspend fun ApiClient.markConversationsAsRead(
    cascadeIds: List<String>,
    viewDateIso: String,
): Result<Unit> = markConversationsAsReadImpl(cascadeIds, viewDateIso)


internal fun ApiClient.buildHttpFailureExceptionImpl(
    response: okhttp3.Response,
    actionLabel: String?
) : RuntimeException {
    val (mgyCode, _) = ErrorDiagnostics.extractResponseSummary(response)
    val formatted = formatHttpError(response, actionLabel)
    return if (ErrorDiagnostics.isTimeoutStatusCode(response.code)) {
        GatewayTimeoutException(statusCode = response.code, message = formatted)
    } else {
        HttpStatusException(statusCode = response.code, message = formatted, mgyErrorCode = mgyCode)
    }
}

/**
 * Runs a fast 4-hop live diagnostic probe: Device Network -> /healthz -> /gateway/status -> Antigravity Upstream.
 */

internal suspend fun ApiClient.runLinkDiagnosticProbeImpl() : List<DiagnosticHopResult> = withContext(Dispatchers.IO) {
    val hops = mutableListOf<DiagnosticHopResult>()
    val isWifi = connectionManager?.isWifi == true
    val isCellular = connectionManager?.isCellular == true
    val isVpn = connectionManager?.isVpnActive == true
    val netDesc = when {
        isWifi -> if (isVpn) "当前通过 Wi-Fi (VPN) 联网".loc else "当前通过 Wi-Fi 联网".loc
        isCellular -> if (isVpn) "当前通过蜂窝移动网络 (VPN) 联网".loc else "当前通过蜂窝移动网络联网".loc
        isVpn -> "当前通过 VPN 联网".loc
        else -> "网络状态未知或可能离线，请检查手机网络".loc
    }
    val baseUrl = currentBaseUrl?.trim()?.trimEnd('/')
    if (baseUrl.isNullOrBlank()) {
        hops.add(
            DiagnosticHopResult(
                id = "net",
                title = "1. 手机网络与地址".loc,
                status = DiagnosticHopStatus.FAILED,
                detail = "尚未配置有效的网关地址，请先扫码配对或在设置中填写".loc
            )
        )
        return@withContext hops
    }

    val route = ConnectionManager.classifyRoute(
        urlString = baseUrl,
        lanUrl = prefs.lanServerUrl,
        customUrl = prefs.customServerUrl,
        isE2eeReady = E2eeCrypto.isReady(prefs)
    )
    hops.add(
        DiagnosticHopResult(
            id = "net",
            title = "1. 手机网络与路由".loc,
            status = if (isWifi || isCellular || isVpn) DiagnosticHopStatus.OK else DiagnosticHopStatus.WARNING,
            detail = "$netDesc · ${route.shortLabel}"
        )
    )

    val probeClient = probe5sClient

    // Hop 2: /healthz
    val healthStart = System.currentTimeMillis()
    try {
        val healthReq = buildAuthorizedRequest("$baseUrl/healthz").get().build()
        probeClient.newCall(healthReq).await().use { resp ->
            val ms = (System.currentTimeMillis() - healthStart).toInt().coerceAtLeast(1)
            if (resp.isSuccessful) {
                hops.add(
                    DiagnosticHopResult(
                        id = "gateway",
                        title = "2. 电脑端 mgy 网关连通性".loc,
                        status = DiagnosticHopStatus.OK,
                        detail = "网关在线并正常响应".loc,
                        latencyMs = ms
                    )
                )
            } else {
                val (code, detail) = ErrorDiagnostics.extractResponseSummary(resp)
                val guide = ErrorDiagnostics.diagnose(resp.code, code, detail)
                hops.add(
                    DiagnosticHopResult(
                        id = "gateway",
                        title = "2. 电脑端 mgy 网关连通性".loc,
                        status = DiagnosticHopStatus.FAILED,
                        detail = "${guide.title} (HTTP ${resp.code})",
                        latencyMs = ms
                    )
                )
                hops.add(DiagnosticHopResult("auth", "3. 身份凭证与加密通道".loc, DiagnosticHopStatus.PENDING, "前置网关未连通，跳过检测".loc))
                hops.add(DiagnosticHopResult("upstream", "4. 电脑端 Antigravity 服务".loc, DiagnosticHopStatus.PENDING, "前置网关未连通，跳过检测".loc))
                return@withContext hops
            }
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        val ms = (System.currentTimeMillis() - healthStart).toInt().coerceAtLeast(1)
        val guide = ErrorDiagnostics.diagnose(e.message ?: e.javaClass.simpleName)
        hops.add(
            DiagnosticHopResult(
                id = "gateway",
                title = "2. 电脑端 mgy 网关连通性".loc,
                status = DiagnosticHopStatus.FAILED,
                detail = guide.title,
                latencyMs = ms
            )
        )
        hops.add(DiagnosticHopResult("auth", "3. 身份凭证与加密通道".loc, DiagnosticHopStatus.PENDING, "前置网关未连通，跳过检测".loc))
        hops.add(DiagnosticHopResult("upstream", "4. 电脑端 Antigravity 服务".loc, DiagnosticHopStatus.PENDING, "前置网关未连通，跳过检测".loc))
        return@withContext hops
    }

    // Hop 3 & 4: /gateway/status
    val statusStart = System.currentTimeMillis()
    try {
        val statusReq = buildAuthorizedRequest("$baseUrl/gateway/status").get().build()
        probeClient.newCall(statusReq).await().use { resp ->
            val ms = (System.currentTimeMillis() - statusStart).toInt().coerceAtLeast(1)
            if (resp.isSuccessful) {
                val bodyStr = resp.body?.string().orEmpty()
                hops.add(
                    DiagnosticHopResult(
                        id = "auth",
                        title = "3. 身份凭证与加密通道".loc,
                        status = DiagnosticHopStatus.OK,
                        detail = "配对凭证有效，状态接口正常".loc,
                        latencyMs = ms
                    )
                )
                hops.add(ErrorDiagnostics.parseUpstreamStatusHop(bodyStr))
            } else {
                val (code, detail) = ErrorDiagnostics.extractResponseSummary(resp)
                val guide = ErrorDiagnostics.diagnose(resp.code, code, detail)
                hops.add(
                    DiagnosticHopResult(
                        id = "auth",
                        title = "3. 身份凭证与加密通道".loc,
                        status = DiagnosticHopStatus.FAILED,
                        detail = "${guide.title} (HTTP ${resp.code})",
                        latencyMs = ms
                    )
                )
                hops.add(DiagnosticHopResult("upstream", "4. 电脑端 Antigravity 服务".loc, DiagnosticHopStatus.PENDING, "状态鉴权未通过，无法获取上游状态".loc))
            }
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        val ms = (System.currentTimeMillis() - statusStart).toInt().coerceAtLeast(1)
        val guide = ErrorDiagnostics.diagnose(e.message ?: e.javaClass.simpleName)
        hops.add(
            DiagnosticHopResult(
                id = "auth",
                title = "3. 身份凭证与加密通道".loc,
                status = DiagnosticHopStatus.FAILED,
                detail = guide.title,
                latencyMs = ms
            )
        )
        hops.add(DiagnosticHopResult("upstream", "4. 电脑端 Antigravity 服务".loc, DiagnosticHopStatus.PENDING, "状态鉴权未通过，无法获取上游状态".loc))
    }
    hops
}

/**
 * Queries GET /gateway/status to determine whether the host gateway advertises remote upstream launch capability.
 */

internal suspend fun ApiClient.probeUpstreamLaunchCapabilityImpl() : UpstreamLaunchCapability = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl?.trim()?.trimEnd('/')
    if (baseUrl.isNullOrBlank()) {
        return@withContext UpstreamLaunchCapability(canLaunch = false)
    }
    val probeClient = probe5sClient
    try {
        val req = buildAuthorizedRequest("$baseUrl/gateway/status").get().build()
        probeClient.newCall(req).await().use { resp ->
            if (!resp.isSuccessful) {
                return@withContext UpstreamLaunchCapability(canLaunch = false)
            }
            val body = resp.body?.string().orEmpty()
            val obj = json.parseToJsonElement(body).jsonObject
            val status = obj["status"]?.jsonPrimitive?.contentOrNull?.trim()?.lowercase().orEmpty()
            val upstreamHealthy = obj["upstream"]?.jsonObject?.get("is_healthy")?.jsonPrimitive?.booleanOrNull == true
            if (status == "connected" || upstreamHealthy) {
                val canStop = obj["can_stop_upstream"]?.jsonPrimitive?.booleanOrNull == true
                val stopTarget = obj["stop_target"]?.jsonPrimitive?.contentOrNull?.trim()?.lowercase()?.ifEmpty { null }
                return@withContext UpstreamLaunchCapability(
                    canLaunch = false,
                    alreadyConnected = true,
                    canStop = canStop,
                    stopTarget = stopTarget
                )
            }
            val reason = obj["upstream_reason"]?.jsonPrimitive?.contentOrNull?.trim()?.lowercase().orEmpty()
            val canLaunch = obj["can_launch_upstream"]?.jsonPrimitive?.booleanOrNull == true &&
                (reason.isEmpty() || reason == "antigravity_not_running")
            val target = obj["launch_target"]?.jsonPrimitive?.contentOrNull?.trim()?.lowercase()?.ifEmpty { null }
            UpstreamLaunchCapability(canLaunch = canLaunch, target = target, alreadyConnected = false)
        }
    } catch (e: CancellationException) {
        throw e
    } catch (_: Exception) {
        UpstreamLaunchCapability(canLaunch = false)
    }
}

/**
 * Sends POST /gateway/upstream/launch and polls GET /gateway/status every 1.5s (up to 25s) until connected.
 */

internal suspend fun ApiClient.launchUpstreamAndWaitImpl(
    targetHint: String?,
    onStatusUpdate: (String) -> Unit
) : UpstreamLaunchOutcome = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl?.trim()?.trimEnd('/')
    if (baseUrl.isNullOrBlank()) {
        return@withContext UpstreamLaunchOutcome.Failed("尚未配置有效的网关地址，请先扫码配对或在设置中填写".loc)
    }

    val initialMsg = if (targetHint == "cli") {
        "正在唤醒电脑端 Antigravity CLI...".loc
    } else {
        "正在启动电脑端 Antigravity...".loc
    }
    withContext(Dispatchers.Main.immediate) { onStatusUpdate(initialMsg) }

    val launchClient = this@launchUpstreamAndWaitImpl.launchClient

    try {
        val req = buildAuthorizedRequest("$baseUrl/gateway/upstream/launch")
            .post("{}".toRequestBody(jsonMediaType))
            .build()
        launchClient.newCall(req).await().use { resp ->
            val bodyStr = resp.body?.string().orEmpty()
            val obj = try {
                if (bodyStr.isNotBlank()) json.parseToJsonElement(bodyStr).jsonObject else null
            } catch (_: Exception) {
                null
            }
            val ok = obj?.get("ok")?.jsonPrimitive?.booleanOrNull ?: resp.isSuccessful
            val status = obj?.get("status")?.jsonPrimitive?.contentOrNull?.trim()?.lowercase().orEmpty()
            val msg = obj?.get("message")?.jsonPrimitive?.contentOrNull?.trim().orEmpty()
            if (!ok) {
                return@withContext UpstreamLaunchOutcome.Failed(
                    msg.ifBlank { "启动电脑端 Antigravity 失败，请检查电脑状态后重试".loc }
                )
            }
            if (status == "already_running") {
                return@withContext UpstreamLaunchOutcome.Connected
            }
            if (status == "already_starting") {
                withContext(Dispatchers.Main.immediate) { onStatusUpdate("已启动，等待服务就绪...".loc) }
            }
        }
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        return@withContext UpstreamLaunchOutcome.Failed(
            e.message?.takeIf { it.isNotBlank() } ?: "启动电脑端 Antigravity 失败，请检查电脑状态后重试".loc
        )
    }

    val pollClient = probe5sClient
    val deadline = System.currentTimeMillis() + 25_000L
    var lastReason = ""
    while (System.currentTimeMillis() < deadline) {
        ensureActive()
        delay(1_500L)
        ensureActive()
        try {
            val statusReq = buildAuthorizedRequest("$baseUrl/gateway/status").get().build()
            pollClient.newCall(statusReq).await().use { resp ->
                if (!resp.isSuccessful) return@use
                val body = resp.body?.string().orEmpty()
                val obj = json.parseToJsonElement(body).jsonObject
                val status = obj["status"]?.jsonPrimitive?.contentOrNull?.trim()?.lowercase().orEmpty()
                val healthy = obj["upstream"]?.jsonObject?.get("is_healthy")?.jsonPrimitive?.booleanOrNull == true
                if (status == "connected" || healthy) {
                    return@withContext UpstreamLaunchOutcome.Connected
                }
                val reason = obj["upstream_reason"]?.jsonPrimitive?.contentOrNull?.trim()?.lowercase().orEmpty()
                if (reason.isNotEmpty()) lastReason = reason
                when (reason) {
                    "ls_not_ready" -> withContext(Dispatchers.Main.immediate) {
                        onStatusUpdate("已启动，等待服务就绪...".loc)
                    }
                    "ls_access_denied" -> return@withContext UpstreamLaunchOutcome.Failed(
                        "检测到电脑端 Antigravity 权限隔离（如管理员权限启动），请以相同权限运行 mgy 或用普通权限重启 Antigravity 后重试".loc
                    )
                    "cli_missing_csrf" -> return@withContext UpstreamLaunchOutcome.Failed(
                        "检测到手动启动的 agy 缺少 --csrf_token，请改用 mgy -cli 或在 .env 中配置 MGY_AUTO_START_CLI=1".loc
                    )
                }
            }
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
        }
    }

    if (lastReason == "ls_not_ready") {
        UpstreamLaunchOutcome.TimedOut("电脑端可能停留在登录页或弹窗确认，请在电脑确认后点击重试".loc)
    } else {
        UpstreamLaunchOutcome.TimedOut("等待电脑端启动超时，请确认电脑端已打开 Antigravity 后点击重试".loc)
    }
}

/**
 * Sends POST /gateway/upstream/stop (graceful quit only, never force-kill) and waits for clean exit.
 */
internal suspend fun ApiClient.stopUpstreamAndWaitImpl(
    targetHint: String?,
    onStatusUpdate: (String) -> Unit
): UpstreamStopOutcome = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl?.trim()?.trimEnd('/')
    if (baseUrl.isNullOrBlank()) {
        return@withContext UpstreamStopOutcome.Failed("尚未配置有效的网关地址，请先扫码配对或在设置中填写".loc)
    }

    val initialMsg = if (targetHint == "cli") {
        "正在退出电脑端 Antigravity CLI...".loc
    } else {
        "正在退出电脑端 Antigravity...".loc
    }
    withContext(Dispatchers.Main.immediate) { onStatusUpdate(initialMsg) }

    val stopClient = this@stopUpstreamAndWaitImpl.read24sClient
    try {
        val req = buildAuthorizedRequest("$baseUrl/gateway/upstream/stop")
            .post("{}".toRequestBody(jsonMediaType))
            .build()
        stopClient.newCall(req).await().use { resp ->
            val bodyStr = resp.body?.string().orEmpty()
            val obj = try {
                if (bodyStr.isNotBlank()) json.parseToJsonElement(bodyStr).jsonObject else null
            } catch (_: Exception) {
                null
            }
            val ok = obj?.get("ok")?.jsonPrimitive?.booleanOrNull ?: resp.isSuccessful
            val status = obj?.get("status")?.jsonPrimitive?.contentOrNull?.trim()?.lowercase().orEmpty()
            val code = obj?.get("code")?.jsonPrimitive?.contentOrNull?.trim()?.lowercase().orEmpty()
            val msg = obj?.get("message")?.jsonPrimitive?.contentOrNull?.trim().orEmpty()
            if (!ok) {
                val fallback = msg.ifBlank { "退出电脑端 Antigravity 失败，请检查电脑状态后重试".loc }
                return@withContext if (code == "stop_timed_out") {
                    UpstreamStopOutcome.TimedOut(fallback)
                } else {
                    UpstreamStopOutcome.Failed(fallback)
                }
            }
            if (status == "stopped" || status == "already_stopped") {
                return@withContext UpstreamStopOutcome.Stopped
            }
        }
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        return@withContext UpstreamStopOutcome.Failed(
            e.message?.takeIf { it.isNotBlank() } ?: "退出电脑端 Antigravity 失败，请检查电脑状态后重试".loc
        )
    }

    // Singleflight 202 "stopping": poll /gateway/status until disconnected.
    val pollClient = probe5sClient
    val deadline = System.currentTimeMillis() + 12_000L
    while (System.currentTimeMillis() < deadline) {
        ensureActive()
        delay(1_200L)
        ensureActive()
        try {
            val statusReq = buildAuthorizedRequest("$baseUrl/gateway/status").get().build()
            pollClient.newCall(statusReq).await().use { resp ->
                if (!resp.isSuccessful) return@use
                val body = resp.body?.string().orEmpty()
                val obj = json.parseToJsonElement(body).jsonObject
                val status = obj["status"]?.jsonPrimitive?.contentOrNull?.trim()?.lowercase().orEmpty()
                val healthy = obj["upstream"]?.jsonObject?.get("is_healthy")?.jsonPrimitive?.booleanOrNull == true
                if (status != "connected" && !healthy) {
                    return@withContext UpstreamStopOutcome.Stopped
                }
            }
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
        }
    }
    UpstreamStopOutcome.TimedOut("等待电脑端退出超时，请检查电脑端是否有未保存文件或确认弹窗".loc)
}

/**
 * Fetch paginated messages for a cascade session
 */
/**
 * Fetches recent sanitized gateway logs from GET /gateway/diagnostics/logs for one-tap field diagnostics.
 */

internal suspend fun ApiClient.fetchGatewayDiagnosticLogsImpl(
    lines: Int
) : GatewayDiagnosticLogsResult = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl?.trim()?.trimEnd('/')
    if (baseUrl.isNullOrBlank()) {
        return@withContext GatewayDiagnosticLogsResult(ok = false, error = "unpaired")
    }
    val clamped = lines.coerceIn(1, 300)
    val diagClient = diag4sClient
    try {
        val req = buildAuthorizedRequest("$baseUrl/gateway/diagnostics/logs?lines=$clamped&reports=10").get().build()
        diagClient.newCall(req).await().use { resp ->
            if (!resp.isSuccessful) {
                val hint = if (resp.code == 404) "HTTP 404 (upgrade mgy gateway)" else "HTTP ${resp.code}"
                return@withContext GatewayDiagnosticLogsResult(ok = false, error = hint)
            }
            val bodyStr = resp.body?.string().orEmpty()
            val obj = org.json.JSONObject(bodyStr)
            val arr = obj.optJSONArray("lines")
            val logLines = buildList {
                if (arr != null) {
                    for (i in 0 until arr.length()) {
                        add(arr.optString(i, ""))
                    }
                }
            }
            val repArr = obj.optJSONArray("client_reports")
            val clientReports = buildList {
                if (repArr != null) {
                    for (i in 0 until repArr.length()) {
                        val item = repArr.optJSONObject(i) ?: continue
                        add(DiagnosticLogStore.parseClientReportJson(item))
                    }
                }
            }
            GatewayDiagnosticLogsResult(
                ok = true,
                gatewayVersion = obj.optString("gateway_version", ""),
                gatewayOs = obj.optString("os", ""),
                gatewayArch = obj.optString("arch", ""),
                uptimeSec = obj.optLong("uptime_sec", 0L),
                upstreamConnected = obj.optBoolean("upstream_connected", false),
                upstreamReason = obj.optString("upstream_reason", ""),
                totalBuffered = obj.optInt("total_buffered", logLines.size),
                lines = logLines,
                clientReports = clientReports
            )
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (t: Throwable) {
        GatewayDiagnosticLogsResult(ok = false, error = t.message ?: t.javaClass.simpleName)
    }
}

/**
 * Uploads pending local crash/hang/ANR reports to POST /gateway/diagnostics/client-reports.
 */

internal suspend fun ApiClient.uploadClientDiagnosticReportsImpl(
    reports: List<ClientDiagnosticReport>
) : Boolean = withContext(Dispatchers.IO) {
    if (reports.isEmpty()) return@withContext true
    val baseUrl = currentBaseUrl?.trim()?.trimEnd('/') ?: return@withContext false
    val diagClient = probe5sClient
    try {
        val payload = org.json.JSONObject().apply {
            val arr = org.json.JSONArray()
            reports.take(5).forEach { arr.put(DiagnosticLogStore.toClientReportJson(it)) }
            put("reports", arr)
        }
        val body = payload.toString().toRequestBody(jsonMediaType)
        val req = buildAuthorizedRequest("$baseUrl/gateway/diagnostics/client-reports").post(body).build()
        diagClient.newCall(req).await().use { resp ->
            resp.isSuccessful
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (_: Throwable) {
        false
    }
}

