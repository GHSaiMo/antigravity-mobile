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

internal suspend fun ApiClient.getWsTicketImpl() : Result<String> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/api/v1/auth/ws-ticket"
    try {
        val req = buildAuthorizedRequest(url)
            .post("{}".toRequestBody("application/json".toMediaType()))
            .build()

        client.newCall(req).await().use { response ->
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException("获取 ws-ticket 失败 (%d)".loc(response.code)))
            }
            val body = response.body?.string() ?: return@withContext Result.failure(RuntimeException("Empty body"))
            val ticketResp = JsonConfig.instance.decodeFromString<WsTicketResponse>(body)
            Result.success(ticketResp.ticket)
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Log.w("ApiClient", "getWsTicket error: ${e.message}")
        Result.failure(e)
    }
}

/** True when the active gateway URL routes attachment uploads through the E2EE relay pool (64 MB cap). */

internal fun ApiClient.isRelayUploadActiveImpl() : Boolean {
    val baseUrl = currentBaseUrl?.trim()?.trimEnd('/') ?: return false
    val parsed = runCatching { java.net.URI("$baseUrl/api/v1/attachments") }.getOrNull() ?: return false
    return E2eeCrypto.shouldEncrypt(
        parsed.scheme ?: "",
        parsed.host ?: "",
        parsed.rawPath ?: "/api/v1/attachments",
        prefs
    )
}

/**
 * Uploads a local file to the gateway (POST /api/v1/attachments) as a raw streamed body.
 * [onProgress] receives 0f..1f as bytes are written.
 */

internal suspend fun ApiClient.uploadAttachmentImpl(
    file: File,
    displayName: String,
    onProgress: (Float) -> Unit
) : Result<UploadedAttachment> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl?.trim()?.trimEnd('/')
        ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val upStartedMs = android.os.SystemClock.elapsedRealtime()
    val total = file.length()
    try {
        val uploadUrl = "$baseUrl/api/v1/attachments"
        val parsedUploadUrl = runCatching { java.net.URI(uploadUrl) }.getOrNull()
        val willEncryptE2ee = parsedUploadUrl != null && E2eeCrypto.shouldEncrypt(
            parsedUploadUrl.scheme ?: "",
            parsedUploadUrl.host ?: "",
            parsedUploadUrl.rawPath ?: "/api/v1/attachments",
            prefs
        )
        val body = object : okhttp3.RequestBody() {
            override fun contentType() = "application/octet-stream".toMediaType()
            override fun contentLength() = total
            override fun writeTo(sink: okio.BufferedSink) {
                file.source().use { source ->
                    var written = 0L
                    val buf = okio.Buffer()
                    while (true) {
                        val n = source.read(buf, 64 * 1024L)
                        if (n == -1L) break
                        sink.write(buf, n)
                        written += n
                        // When E2EE wraps the request into an in-memory buffer first, defer progress to
                        // E2eeUploadProgressTag so progress tracks actual encrypted wire transmission.
                        if (!willEncryptE2ee && total > 0) {
                            onProgress(((written.toFloat() / total) * 0.95f).coerceIn(0f, 0.95f))
                        }
                    }
                }
            }
        }
        val request = buildAuthorizedRequest(uploadUrl)
            .header("X-File-Name", android.net.Uri.encode(displayName))
            .tag(E2eeUploadProgressTag::class.java, E2eeUploadProgressTag(onProgress))
            .post(body)
            .build()
        val uploadClient = upload300sClient
        uploadClient.newCall(request).await().use { response ->
            val respStr = response.body?.string().orEmpty()
            val elapsedMs = android.os.SystemClock.elapsedRealtime() - upStartedMs
            if (!response.isSuccessful) {
                val msg = runCatching {
                    val obj = json.parseToJsonElement(respStr).jsonObject
                    obj["message"]?.jsonPrimitive?.content?.takeIf { it.isNotBlank() }
                        ?: obj["error"]?.jsonPrimitive?.content?.takeIf { it.isNotBlank() }
                }.getOrNull() ?: "HTTP ${response.code}"
                DiagnosticLogStore.record(
                    "Attachment",
                    "upload HTTP ${response.code} file=$displayName bytes=$total e2ee=$willEncryptE2ee ms=$elapsedMs: $msg",
                    level = "ERROR"
                )
                return@withContext Result.failure(RuntimeException(msg))
            }
            if (elapsedMs >= 3000L) {
                DiagnosticLogStore.record(
                    "Attachment",
                    "upload slow file=$displayName bytes=$total e2ee=$willEncryptE2ee ms=$elapsedMs",
                    level = "WARN"
                )
            }
            Result.success(json.decodeFromString<UploadedAttachment>(respStr))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        if (e !is CancellationException) {
            val elapsedMs = android.os.SystemClock.elapsedRealtime() - upStartedMs
            DiagnosticLogStore.recordError("Attachment", "upload failed file=$displayName bytes=$total ms=$elapsedMs", e)
        }
        Result.failure(e)
    }
}

/**
 * Uploads raw bytes (e.g., compressed draft images) to `POST /api/v1/attachments`.
 */

internal suspend fun ApiClient.uploadAttachmentBytesImpl(
    bytes: ByteArray,
    displayName: String,
    mimeType: String
) : Result<UploadedAttachment> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl?.trim()?.trimEnd('/')
        ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    if (bytes.isEmpty()) {
        return@withContext Result.failure(IllegalArgumentException("Empty attachment bytes"))
    }
    try {
        val uploadUrl = "$baseUrl/api/v1/attachments"
        val mediaType = runCatching { mimeType.toMediaType() }.getOrElse { "application/octet-stream".toMediaType() }
        val request = buildAuthorizedRequest(uploadUrl)
            .header("X-File-Name", android.net.Uri.encode(displayName))
            .post(bytes.toRequestBody(mediaType))
            .build()
        val uploadClient = upload120sClient
        uploadClient.newCall(request).await().use { response ->
            val respStr = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                val msg = runCatching {
                    json.parseToJsonElement(respStr).jsonObject["message"]?.jsonPrimitive?.content
                }.getOrNull() ?: "HTTP ${response.code}"
                return@withContext Result.failure(RuntimeException(msg))
            }
            Result.success(json.decodeFromString<UploadedAttachment>(respStr))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

/**
 * Builds an authenticated Gateway attachment read URL (`GET /api/v1/attachments/{id}` with optional `?preview=thumb`).
 */

internal fun ApiClient.attachmentPreviewUrlImpl(
    attachmentId: String,
    previewThumb: Boolean
) : String? {
    val cleanId = attachmentId.trim().lowercase()
    if (cleanId.isEmpty()) return null
    val baseUrl = currentBaseUrl?.trim()?.trimEnd('/') ?: return null
    val suffix = if (previewThumb) "?preview=thumb" else ""
    return "$baseUrl/api/v1/attachments/${URLEncoder.encode(cleanId, "UTF-8")}$suffix"
}

/**
 * Downloads an uploaded attachment (or its `?preview=thumb` JPEG thumbnail) via `GET /api/v1/attachments/{id}`
 * with Gateway auth headers & E2EE transport.
 */

internal suspend fun ApiClient.fetchAttachmentBytesImpl(
    attachmentId: String,
    previewThumb: Boolean
) : Result<ByteArray> = withContext(Dispatchers.IO) {
    val url = attachmentPreviewUrl(attachmentId, previewThumb)
        ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    try {
        val request = buildAuthorizedRequest(url)
            .removeHeader("Content-Type")
            .get()
            .build()
        client.newCall(request).await().use { response ->
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException("HTTP ${response.code}"))
            }
            val bytes = response.body?.bytes()
                ?: return@withContext Result.failure(RuntimeException("Empty attachment response"))
            Result.success(bytes)
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

// region Cross-Device Roaming Drafts (/gateway/drafts)


internal suspend fun ApiClient.fetchDraftsImpl(
    sinceRev: Long?,
    includeDeleted: Boolean
) : Result<DraftListResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl?.trim()?.trimEnd('/')
        ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    try {
        val params = mutableListOf<String>()
        if (sinceRev != null && sinceRev > 0L) {
            params.add("sinceRev=$sinceRev")
        }
        if (includeDeleted) {
            params.add("includeDeleted=1")
        }
        val query = if (params.isEmpty()) "" else "?${params.joinToString("&")}"
        val request = buildAuthorizedRequest("$baseUrl/gateway/drafts$query")
            .removeHeader("Content-Type")
            .get()
            .build()
        client.newCall(request).await().use { response ->
            val body = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException("HTTP ${response.code}: $body"))
            }
            Result.success(json.decodeFromString<DraftListResponse>(body))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}


internal suspend fun ApiClient.fetchDraftImpl(
    scopeKey: String
) : Result<DraftSingleResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl?.trim()?.trimEnd('/')
        ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    try {
        val encodedScope = URLEncoder.encode(scopeKey.trim(), "UTF-8")
        val request = buildAuthorizedRequest("$baseUrl/gateway/drafts?scopeKey=$encodedScope")
            .removeHeader("Content-Type")
            .get()
            .build()
        client.newCall(request).await().use { response ->
            val body = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException("HTTP ${response.code}: $body"))
            }
            Result.success(json.decodeFromString<DraftSingleResponse>(body))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

/**
 * Saves or clears a roaming draft via `PUT /gateway/drafts`.
 * Both HTTP 200 (`ok` | `merged` | `superseded_by_sent`) and HTTP 409 (`conflict` with `serverDraft`
 * + `mergedAttachments`) decode into `Result.success(DraftPutResponse)`.
 */

internal suspend fun ApiClient.putDraftImpl(
    request: DraftPutRequest
) : Result<DraftPutResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl?.trim()?.trimEnd('/')
        ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    try {
        val payload = json.encodeToString(request)
        val httpRequest = buildAuthorizedRequest("$baseUrl/gateway/drafts")
            .put(payload.toRequestBody(jsonMediaType))
            .build()
        client.newCall(httpRequest).await().use { response ->
            val body = response.body?.string().orEmpty()
            if (response.isSuccessful || response.code == 409) {
                val parsed = json.decodeFromString<DraftPutResponse>(body)
                val normalized = if (response.code == 409 && parsed.status.isBlank()) {
                    parsed.copy(status = "conflict")
                } else {
                    parsed
                }
                return@withContext Result.success(normalized)
            }
            Result.failure(RuntimeException("HTTP ${response.code}: $body"))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

/**
 * Deletes/clears a roaming draft via `DELETE /gateway/drafts`.
 * Handles both HTTP 200 and HTTP 409 (`conflict` with `serverDraft`).
 */

internal suspend fun ApiClient.deleteDraftImpl(
    scopeKey: String,
    reason: String,
    deviceId: String,
    deviceLabel: String,
    baseRev: Long?,
    force: Boolean
) : Result<DraftPutResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl?.trim()?.trimEnd('/')
        ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    try {
        val params = mutableListOf(
            "scopeKey=${URLEncoder.encode(scopeKey.trim(), "UTF-8")}",
            "reason=${URLEncoder.encode(reason.trim(), "UTF-8")}"
        )
        if (deviceId.isNotBlank()) {
            params.add("deviceId=${URLEncoder.encode(deviceId.trim(), "UTF-8")}")
        }
        if (deviceLabel.isNotBlank()) {
            params.add("deviceLabel=${URLEncoder.encode(deviceLabel.trim(), "UTF-8")}")
        }
        if (baseRev != null && baseRev > 0L) {
            params.add("baseRev=$baseRev")
        }
        if (force) {
            params.add("force=1")
        }
        val httpRequest = buildAuthorizedRequest("$baseUrl/gateway/drafts?${params.joinToString("&")}")
            .removeHeader("Content-Type")
            .delete()
            .build()
        client.newCall(httpRequest).await().use { response ->
            val body = response.body?.string().orEmpty()
            if (response.isSuccessful || response.code == 409) {
                val parsed = json.decodeFromString<DraftPutResponse>(body)
                val normalized = if (response.code == 409 && parsed.status.isBlank()) {
                    parsed.copy(status = "conflict")
                } else {
                    parsed
                }
                return@withContext Result.success(normalized)
            }
            Result.failure(RuntimeException("HTTP ${response.code}: $body"))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

// endregion

/**
 * 获取全局所有正在运行的后台任务（language_server ListBackgroundTasks，经网关补全会话与工作区信息）
 */

internal suspend fun ApiClient.fetchGlobalBackgroundTasksImpl() : Result<List<GlobalBackgroundTaskItem>> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(RuntimeException("未配置网关地址".loc))
    try {
        val request = buildAuthorizedRequest("$baseUrl/gateway/tasks/background")
            .get()
            .build()
        client.newCall(request).await().use { response ->
            val respStr = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException("HTTP ${response.code}"))
            }
            val parsed = json.decodeFromString<GlobalBackgroundTasksResponse>(respStr)
            Result.success(parsed.tasks)
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

/**
 * 读取后台任务日志文件的最新尾部内容（/gateway/tasks/background/log）
 */

internal suspend fun ApiClient.fetchBackgroundTaskLogImpl(
    conversationId: String,
    taskId: String,
    logUri: String?
) : Result<BackgroundTaskLogResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(RuntimeException("未配置网关地址".loc))
    try {
        val payload = buildJsonObject {
            put("conversationId", conversationId)
            put("taskId", taskId)
            if (!logUri.isNullOrBlank()) {
                put("logUri", logUri)
            }
        }
        val request = buildAuthorizedRequest("$baseUrl/gateway/tasks/background/log")
            .post(payload.toString().toRequestBody(jsonMediaType))
            .build()
        client.newCall(request).await().use { response ->
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException(formatHttpError(response)))
            }
            val respStr = response.body?.string().orEmpty()
            Result.success(json.decodeFromString<BackgroundTaskLogResponse>(respStr))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

// MARK: - Swarm 蜂群协同接口

