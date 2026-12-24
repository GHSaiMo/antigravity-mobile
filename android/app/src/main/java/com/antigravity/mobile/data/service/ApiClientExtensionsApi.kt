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

internal suspend fun ApiClient.fetchSwarmSnapshotImpl(
    cascadeId: String,
    afterSeq: Int?,
    beforeSeq: Int?,
    limit: Int?
) : Result<SwarmSnapshot> = fetchSwarmSnapshotIfModified(
    cascadeId = cascadeId,
    afterSeq = afterSeq,
    beforeSeq = beforeSeq,
    limit = limit,
    etag = null
).mapCatching { it ?: throw RuntimeException("Not Modified") }


internal suspend fun ApiClient.fetchSwarmSnapshotIfModifiedImpl(
    cascadeId: String,
    afterSeq: Int?,
    beforeSeq: Int?,
    limit: Int?,
    etag: String?
) : Result<SwarmSnapshot?> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(RuntimeException("未配置网关地址".loc))
    try {
        val query = buildString {
            append("cascadeId=").append(URLEncoder.encode(cascadeId, "UTF-8"))
            if (afterSeq != null && afterSeq > 0) append("&afterSeq=").append(afterSeq)
            if (beforeSeq != null && beforeSeq > 0) append("&beforeSeq=").append(beforeSeq)
            if (limit != null && limit > 0) append("&limit=").append(limit)
        }
        val url = "$baseUrl/gateway/swarm?$query"
        val builder = buildAuthorizedRequest(url).get()
        if (!etag.isNullOrBlank()) {
            builder.header("If-None-Match", etag)
        }
        client.newCall(builder.build()).await().use { response ->
            if (response.code == 304) {
                return@withContext Result.success(null)
            }
            val respStr = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException("HTTP ${response.code}"))
            }
            Result.success(json.decodeFromString<SwarmSnapshot>(respStr))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}


internal suspend fun ApiClient.sendSwarmFeedbackImpl(
    cascadeId: String,
    content: String,
    coordinatorId: String?
) : Result<Unit> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(RuntimeException("未配置网关地址".loc))
    try {
        val payload = json.encodeToString(
            SwarmFeedbackRequest(
                cascadeId = cascadeId,
                coordinatorId = coordinatorId?.takeIf { it.isNotBlank() },
                feedback = content
            )
        )
        val request = buildAuthorizedRequest("$baseUrl/gateway/swarm/feedback")
            .post(payload.toRequestBody(jsonMediaType))
            .build()
        client.newCall(request).await().use { response ->
            if (!response.isSuccessful) {
                val (mgyCode, _) = ErrorDiagnostics.extractResponseSummary(response)
                val formatted = ErrorDiagnostics.formatHttpResponseError(response)
                return@withContext Result.failure(HttpStatusException(response.code, formatted, mgyCode))
            }
            Result.success(Unit)
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}


internal suspend fun ApiClient.nudgeSwarmMemberImpl(
    cascadeId: String,
    member: String,
    coordinatorId: String?
) : Result<Unit> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(RuntimeException("未配置网关地址".loc))
    try {
        val payload = json.encodeToString(
            SwarmNudgeRequest(
                cascadeId = cascadeId,
                coordinatorId = coordinatorId?.takeIf { it.isNotBlank() },
                workerName = member
            )
        )
        val request = buildAuthorizedRequest("$baseUrl/gateway/swarm/nudge")
            .post(payload.toRequestBody(jsonMediaType))
            .build()
        client.newCall(request).await().use { response ->
            if (!response.isSuccessful) {
                val (mgyCode, _) = ErrorDiagnostics.extractResponseSummary(response)
                val formatted = ErrorDiagnostics.formatHttpResponseError(response)
                return@withContext Result.failure(HttpStatusException(response.code, formatted, mgyCode))
            }
            Result.success(Unit)
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

// MARK: - Plugins 插件市场接口


internal suspend fun ApiClient.fetchPluginsCatalogImpl() : Result<CascadePluginsResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(RuntimeException("未配置网关地址".loc))
    try {
        val request = buildAuthorizedRequest("$baseUrl/gateway/plugins").get().build()
        client.newCall(request).await().use { response ->
            val respStr = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException("HTTP ${response.code}"))
            }
            val parsed = json.decodeFromString<CascadePluginsResponse>(respStr)
            Result.success(parsed)
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}


internal suspend fun ApiClient.fetchPluginsImpl() : Result<List<CascadePluginItem>> =
    fetchPluginsCatalog().map { it.plugins }


internal suspend fun ApiClient.installPluginImpl(
    id: String,
    conversationId: String?,
    autoResume: Boolean,
    isUpgrade: Boolean
) : Result<PluginInstallResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(RuntimeException("未配置网关地址".loc))
    try {
        val payload = json.encodeToString(
            PluginInstallRequest(
                pluginId = id,
                cascadeId = conversationId?.takeIf { it.isNotBlank() },
                autoResume = autoResume,
                isUpgrade = if (isUpgrade) true else null
            )
        )
        val request = buildAuthorizedRequest("$baseUrl/gateway/plugins/install")
            .post(payload.toRequestBody(jsonMediaType))
            .build()
        clientWithTimeoutSeconds(60).newCall(request).await().use { response ->
            val respStr = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException(extractGatewayErrorMessage(respStr, response.code)))
            }
            val parsed = json.decodeFromString<PluginInstallResponse>(respStr)
            if (!parsed.success && !parsed.installed) {
                return@withContext Result.failure(
                    RuntimeException(parsed.message.ifBlank { if (isUpgrade) "更新失败".loc else "安装插件失败".loc })
                )
            }
            Result.success(parsed)
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}


internal suspend fun ApiClient.dismissPluginUpdatesImpl(
    ids: List<String>
) : Result<Unit> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(RuntimeException("未配置网关地址".loc))
    val cleanIds = ids.map { it.trim() }.filter { it.isNotEmpty() }.distinct()
    if (cleanIds.isEmpty()) return@withContext Result.success(Unit)
    try {
        val payload = json.encodeToString(DismissPluginUpdatesRequest(ids = cleanIds))
        val request = buildAuthorizedRequest("$baseUrl/gateway/plugins/updates/dismiss")
            .post(payload.toRequestBody(jsonMediaType))
            .build()
        client.newCall(request).await().use { response ->
            val respStr = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException(extractGatewayErrorMessage(respStr, response.code)))
            }
            Result.success(Unit)
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}


internal suspend fun ApiClient.revokePluginPermissionGrantImpl(
    item: PluginPermissionGrantItem
) : Result<Unit> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(RuntimeException("未配置网关地址".loc))
    try {
        val payload = json.encodeToString(
            RevokePluginPermissionGrantRequest(
                grant = item.grant,
                scope = item.scope,
                projectId = item.projectId?.takeIf { it.isNotBlank() }
            )
        )
        val request = buildAuthorizedRequest("$baseUrl/gateway/plugins/grants/revoke")
            .post(payload.toRequestBody(jsonMediaType))
            .build()
        client.newCall(request).await().use { response ->
            if (!response.isSuccessful) {
                val (mgyCode, _) = ErrorDiagnostics.extractResponseSummary(response)
                val formatted = ErrorDiagnostics.formatHttpResponseError(response)
                return@withContext Result.failure(HttpStatusException(response.code, formatted, mgyCode))
            }
            Result.success(Unit)
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}


internal suspend fun ApiClient.setConversationArchivedImpl(
    cascadeId: String,
    archived: Boolean
) : Result<Unit> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations"
    val payload = buildJsonObject {
        put("cascadeIds", buildJsonArray { add(JsonPrimitive(cascadeId)) })
        put("annotations", buildJsonObject {
            put("archived", archived)
        })
        put("mergeAnnotations", true)
    }
    try {
        val request = buildAuthorizedRequest(url)
            .post(payload.toString().toRequestBody(jsonMediaType))
            .header("Connect-Protocol-Version", "1")
            .build()
        client.newCall(request).await().use { response ->
            if (response.isSuccessful) Result.success(Unit)
            else Result.failure(RuntimeException(formatHttpError(response, "归档操作失败".loc)))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}


internal suspend fun ApiClient.setConversationUnreadImpl(
    cascadeId: String,
    unread: Boolean
) : Result<Unit> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations"
    val payload = buildJsonObject {
        put("cascadeIds", buildJsonArray { add(JsonPrimitive(cascadeId)) })
        put("annotations", buildJsonObject {
            put("markedAsUnread", unread)
            if (!unread) {
                val iso = java.time.Instant.now().toString()
                put("lastUserViewTime", iso)
            }
        })
        put("mergeAnnotations", true)
    }
    try {
        val request = buildAuthorizedRequest(url)
            .post(payload.toString().toRequestBody(jsonMediaType))
            .header("Connect-Protocol-Version", "1")
            .build()
        client.newCall(request).await().use { response ->
            if (response.isSuccessful) Result.success(Unit)
            else Result.failure(RuntimeException(formatHttpError(response, "更新未读状态失败".loc)))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}


internal suspend fun ApiClient.moveConversationToProjectImpl(
    cascadeId: String,
    projectId: String
) : Result<Unit> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations"
    val targetPid = projectId.trim().ifEmpty { "outside-of-project" }
    val payload = buildJsonObject {
        put("cascadeIds", buildJsonArray { add(JsonPrimitive(cascadeId)) })
        put("annotations", buildJsonObject {
            put("projectId", targetPid)
        })
        put("mergeAnnotations", true)
    }
    try {
        val request = buildAuthorizedRequest(url)
            .post(payload.toString().toRequestBody(jsonMediaType))
            .header("Connect-Protocol-Version", "1")
            .build()
        client.newCall(request).await().use { response ->
            if (response.isSuccessful) Result.success(Unit)
            else Result.failure(RuntimeException(formatHttpError(response, "移动会话到项目失败".loc)))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

// MARK: - Automations 定时与守护任务接口


internal suspend fun ApiClient.fetchAutomationsDataImpl() : Result<AutomationsResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(RuntimeException("未配置网关地址".loc))
    try {
        val request = buildAuthorizedRequest("$baseUrl/gateway/automations").get().build()
        client.newCall(request).await().use { response ->
            val respStr = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException("HTTP ${response.code}"))
            }
            val parsed = json.decodeFromString<AutomationsResponse>(respStr)
            Result.success(parsed)
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}


internal suspend fun ApiClient.fetchAutomationsImpl() : Result<List<AutomationSidecarItem>> =
    fetchAutomationsData().map { it.automations }


internal suspend fun ApiClient.manageAutomationImpl(
    action: String,
    sidecarId: String
) : Result<Unit> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(RuntimeException("未配置网关地址".loc))
    try {
        val payload = json.encodeToString(AutomationManageRequest(sidecarId = sidecarId, action = action))
        val request = buildAuthorizedRequest("$baseUrl/gateway/automations/manage")
            .post(payload.toRequestBody(jsonMediaType))
            .build()
        client.newCall(request).await().use { response ->
            if (!response.isSuccessful) {
                val (mgyCode, _) = ErrorDiagnostics.extractResponseSummary(response)
                val formatted = ErrorDiagnostics.formatHttpResponseError(response)
                return@withContext Result.failure(HttpStatusException(response.code, formatted, mgyCode))
            }
            Result.success(Unit)
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

// region Workflow 模板同步接口


internal suspend fun ApiClient.fetchWorkflowTemplatesImpl() : Result<WorkflowTemplatesResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(RuntimeException("未配置网关地址".loc))
    try {
        val request = buildAuthorizedRequest("$baseUrl/gateway/workflow-templates")
            .get()
            .build()
        client.newCall(request).await().use { response ->
            val body = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException("HTTP ${response.code}: $body"))
            }
            Result.success(json.decodeFromString<WorkflowTemplatesResponse>(body))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}


internal suspend fun ApiClient.saveWorkflowTemplatesImpl(
    templates: List<WorkflowTemplateRecord>
) : Result<WorkflowTemplatesResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(RuntimeException("未配置网关地址".loc))
    try {
        val payload = json.encodeToString(WorkflowTemplatesUpdateRequest(templates = templates))
        val request = buildAuthorizedRequest("$baseUrl/gateway/workflow-templates")
            .put(payload.toRequestBody(jsonMediaType))
            .build()
        client.newCall(request).await().use { response ->
            val body = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException("HTTP ${response.code}: $body"))
            }
            Result.success(json.decodeFromString<WorkflowTemplatesResponse>(body))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}


internal suspend fun ApiClient.resetWorkflowTemplatesImpl() : Result<WorkflowTemplatesResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(RuntimeException("未配置网关地址".loc))
    try {
        val request = buildAuthorizedRequest("$baseUrl/gateway/workflow-templates")
            .delete()
            .build()
        client.newCall(request).await().use { response ->
            val body = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException("HTTP ${response.code}: $body"))
            }
            Result.success(json.decodeFromString<WorkflowTemplatesResponse>(body))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}


internal suspend fun ApiClient.fetchLaunchpadShortcutsImpl() : Result<LaunchpadShortcutsResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(RuntimeException("未配置网关地址".loc))
    try {
        val request = buildAuthorizedRequest("$baseUrl/gateway/launchpad-shortcuts")
            .get()
            .build()
        client.newCall(request).await().use { response ->
            val body = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException("HTTP ${response.code}: $body"))
            }
            Result.success(json.decodeFromString<LaunchpadShortcutsResponse>(body))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}


internal suspend fun ApiClient.saveLaunchpadShortcutsImpl(
    items: List<LaunchpadShortcutItem>,
    customized: Boolean
) : Result<LaunchpadShortcutsResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(RuntimeException("未配置网关地址".loc))
    try {
        val payload = json.encodeToString(
            LaunchpadShortcutsUpdateRequest(customized = customized, items = items)
        )
        val request = buildAuthorizedRequest("$baseUrl/gateway/launchpad-shortcuts")
            .put(payload.toRequestBody(jsonMediaType))
            .build()
        client.newCall(request).await().use { response ->
            val body = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException("HTTP ${response.code}: $body"))
            }
            Result.success(json.decodeFromString<LaunchpadShortcutsResponse>(body))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}


internal suspend fun ApiClient.resetLaunchpadShortcutsImpl() : Result<LaunchpadShortcutsResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(RuntimeException("未配置网关地址".loc))
    try {
        val request = buildAuthorizedRequest("$baseUrl/gateway/launchpad-shortcuts")
            .delete()
            .build()
        client.newCall(request).await().use { response ->
            val body = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException("HTTP ${response.code}: $body"))
            }
            Result.success(json.decodeFromString<LaunchpadShortcutsResponse>(body))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}


internal suspend fun ApiClient.fetchModelPreferencesImpl() : Result<ModelPreferencesResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(RuntimeException("未配置网关地址".loc))
    try {
        val request = buildAuthorizedRequest("$baseUrl/gateway/model-preferences")
            .get()
            .build()
        client.newCall(request).await().use { response ->
            val body = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException("HTTP ${response.code}: $body"))
            }
            Result.success(json.decodeFromString<ModelPreferencesResponse>(body))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}


internal suspend fun ApiClient.saveModelPreferencesImpl(
    favoriteModel1: String,
    favoriteModel2: String,
    ifUnset: Boolean
) : Result<ModelPreferencesResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(RuntimeException("未配置网关地址".loc))
    try {
        val payload = json.encodeToString(
            ModelPreferencesUpdateRequest(
                favoriteModel1 = favoriteModel1,
                favoriteModel2 = favoriteModel2,
                ifUnset = ifUnset
            )
        )
        val request = buildAuthorizedRequest("$baseUrl/gateway/model-preferences")
            .put(payload.toRequestBody(jsonMediaType))
            .build()
        client.newCall(request).await().use { response ->
            val body = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException("HTTP ${response.code}: $body"))
            }
            Result.success(json.decodeFromString<ModelPreferencesResponse>(body))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}


internal suspend fun ApiClient.saveOrchestratorExecutorModelImpl(
    orchestratorExecutorModel: String
) : Result<ModelPreferencesResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(RuntimeException("未配置网关地址".loc))
    try {
        val payload = json.encodeToString(
            com.antigravity.mobile.data.model.OrchestratorExecutorUpdateRequest(
                orchestratorExecutorModel = orchestratorExecutorModel
            )
        )
        val request = buildAuthorizedRequest("$baseUrl/gateway/model-preferences")
            .put(payload.toRequestBody(jsonMediaType))
            .build()
        client.newCall(request).await().use { response ->
            val body = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException("HTTP ${response.code}: $body"))
            }
            Result.success(json.decodeFromString<ModelPreferencesResponse>(body))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

// endregion

