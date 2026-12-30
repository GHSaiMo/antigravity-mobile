package com.antigravity.mobile.data.service

import android.util.Base64
import com.antigravity.mobile.data.model.ContextMentionItem
import com.antigravity.mobile.data.model.ScheduledPromptMutationResponse
import com.antigravity.mobile.data.model.ScheduledPromptsResponse
import com.antigravity.mobile.ui.util.loc
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.addJsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.encodeToJsonElement
import kotlinx.serialization.json.put
import kotlinx.serialization.json.putJsonArray
import okhttp3.RequestBody.Companion.toRequestBody
import java.net.URLEncoder

internal suspend fun ApiClient.fetchScheduledPromptsImpl(
    cascadeId: String
): Result<ScheduledPromptsResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val cleanCid = cascadeId.trim()
    val url = if (cleanCid.isNotEmpty()) {
        "$baseUrl/gateway/scheduled-prompts?cascadeId=${URLEncoder.encode(cleanCid, "UTF-8")}"
    } else {
        "$baseUrl/gateway/scheduled-prompts"
    }
    try {
        val req = buildAuthorizedRequest(url).get().build()
        client.newCall(req).await().use { response ->
            val bodyStr = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException(extractGatewayErrorMessage(bodyStr, response.code)))
            }
            Result.success(json.decodeFromString<ScheduledPromptsResponse>(bodyStr.ifBlank { "{}" }))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

internal suspend fun ApiClient.createScheduledPromptImpl(
    cascadeId: String,
    deliverAtMs: Long,
    triggerKind: String,
    text: String,
    model: String?,
    targetModelName: String?,
    images: List<Pair<ByteArray, String>>,
    attachmentIds: List<String>,
    mediaAttachmentIds: List<String>,
    slashCommands: List<String>,
    contextItems: List<ContextMentionItem>,
    draftScopeKey: String?,
    clientMessageId: String?,
    createNew: Boolean = false,
    workspaceUri: String? = null,
    projectId: String? = null,
    cloud: Boolean = false,
    backend: String? = null
): Result<ScheduledPromptMutationResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/gateway/scheduled-prompts"
    val cleanCid = cascadeId.trim()
    val cleanSlashes = slashCommands.map { it.trim() }.filter { it.isNotEmpty() }
    val cleanScope = draftScopeKey?.trim()?.takeIf { it.isNotEmpty() }
    val cleanModel = model?.trim()?.takeIf { it.isNotEmpty() }
    val cleanModelName = targetModelName?.trim()?.takeIf { it.isNotEmpty() }
    val cleanTrigger = triggerKind.trim().ifEmpty { "custom" }

    val payload = buildJsonObject {
        if (createNew || cleanCid.isEmpty()) {
            put("createNew", true)
            workspaceUri?.trim()?.let { put("workspaceUri", it) }
            projectId?.trim()?.takeIf { it.isNotEmpty() }?.let { put("projectId", it) }
            if (cloud) {
                put("cloud", true)
            }
            backend?.trim()?.takeIf { it.isNotEmpty() }?.let { put("backend", it) }
        } else {
            put("cascadeId", cleanCid)
        }
        put("deliverAtMs", deliverAtMs)
        put("triggerKind", cleanTrigger)
        put("items", buildSendMessageItems(text, cleanSlashes))
        if (text.isNotEmpty()) {
            put("text", text)
        }
        cleanModel?.let { put("model", it) }
        cleanModelName?.let { put("targetModelName", it) }
        cleanScope?.let { put("draftScopeKey", it) }
        clientMessageId?.trim()?.takeIf { it.isNotEmpty() }?.let { put("clientMessageId", it) }
        if (images.isNotEmpty()) {
            putJsonArray("media") {
                images.forEach { (bytes, mime) ->
                    addJsonObject {
                        put("inlineData", Base64.encodeToString(bytes, Base64.NO_WRAP))
                        put("mimeType", mime)
                    }
                }
            }
        } else {
            put("media", JsonArray(emptyList()))
        }
        if (mediaAttachmentIds.isNotEmpty()) {
            putJsonArray("mediaAttachmentIds") {
                mediaAttachmentIds.forEach { id -> add(JsonPrimitive(id)) }
            }
        }
        if (attachmentIds.isNotEmpty()) {
            putJsonArray("attachments") {
                attachmentIds.forEach { id -> addJsonObject { put("id", id) } }
            }
        }
        if (contextItems.isNotEmpty()) {
            put("contextItems", json.encodeToJsonElement(contextItems))
        }
    }

    try {
        val payloadBytes = payload.toString().toByteArray(Charsets.UTF_8)
        val reqBuilder = buildAuthorizedRequest(url)
            .post(payloadBytes.toRequestBody(jsonMediaType))
        clientMessageId?.trim()?.takeIf { it.isNotEmpty() }?.let {
            reqBuilder.header("X-Client-Message-Id", it)
        }
        val timeoutSeconds = ApiClient.resolveSendMessageTimeoutSeconds(
            text = text,
            hasImages = images.isNotEmpty() || mediaAttachmentIds.isNotEmpty(),
            hasAttachments = attachmentIds.isNotEmpty(),
            payloadByteCount = payloadBytes.size
        )
        clientWithTimeoutSeconds(timeoutSeconds).newCall(reqBuilder.build()).await().use { response ->
            val bodyStr = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException(extractGatewayErrorMessage(bodyStr, response.code)))
            }
            Result.success(json.decodeFromString<ScheduledPromptMutationResponse>(bodyStr.ifBlank { "{}" }))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

internal suspend fun ApiClient.updateScheduledPromptImpl(
    id: String,
    cascadeId: String,
    text: String?,
    deliverAtMs: Long?,
    triggerKind: String?,
    model: String?,
    targetModelName: String?
): Result<ScheduledPromptMutationResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val encodedId = encodeSinglePathSegment(id)
        ?: return@withContext Result.failure(IllegalArgumentException("无效的定时任务 ID".loc))
    val encodedCid = URLEncoder.encode(cascadeId.trim(), "UTF-8")
    val url = "$baseUrl/gateway/scheduled-prompts/$encodedId?cascadeId=$encodedCid"

    val payload = buildJsonObject {
        text?.let { put("text", it) }
        deliverAtMs?.let { put("deliverAtMs", it) }
        triggerKind?.trim()?.takeIf { it.isNotEmpty() }?.let { put("triggerKind", it) }
        if (model != null) {
            put("model", model.trim())
            targetModelName?.trim()?.let { put("targetModelName", it) }
        }
    }

    try {
        val req = buildAuthorizedRequest(url)
            .put(payload.toString().toRequestBody(jsonMediaType))
            .build()
        client.newCall(req).await().use { response ->
            val bodyStr = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException(extractGatewayErrorMessage(bodyStr, response.code)))
            }
            Result.success(json.decodeFromString<ScheduledPromptMutationResponse>(bodyStr.ifBlank { "{}" }))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

internal suspend fun ApiClient.sendScheduledPromptNowImpl(
    id: String,
    cascadeId: String
): Result<ScheduledPromptMutationResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val encodedId = encodeSinglePathSegment(id)
        ?: return@withContext Result.failure(IllegalArgumentException("无效的定时任务 ID".loc))
    val encodedCid = URLEncoder.encode(cascadeId.trim(), "UTF-8")
    val url = "$baseUrl/gateway/scheduled-prompts/$encodedId/send-now?cascadeId=$encodedCid"

    try {
        val req = buildAuthorizedRequest(url)
            .post("{}".toRequestBody(jsonMediaType))
            .build()
        clientWithTimeoutSeconds(60L).newCall(req).await().use { response ->
            val bodyStr = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException(extractGatewayErrorMessage(bodyStr, response.code)))
            }
            Result.success(json.decodeFromString<ScheduledPromptMutationResponse>(bodyStr.ifBlank { "{}" }))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

internal suspend fun ApiClient.deleteScheduledPromptImpl(
    id: String,
    cascadeId: String
): Result<ScheduledPromptMutationResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val encodedId = encodeSinglePathSegment(id)
        ?: return@withContext Result.failure(IllegalArgumentException("无效的定时任务 ID".loc))
    val encodedCid = URLEncoder.encode(cascadeId.trim(), "UTF-8")
    val url = "$baseUrl/gateway/scheduled-prompts/$encodedId?cascadeId=$encodedCid"

    try {
        val req = buildAuthorizedRequest(url)
            .delete()
            .build()
        client.newCall(req).await().use { response ->
            val bodyStr = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException(extractGatewayErrorMessage(bodyStr, response.code)))
            }
            Result.success(json.decodeFromString<ScheduledPromptMutationResponse>(bodyStr.ifBlank { "{}" }))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}
