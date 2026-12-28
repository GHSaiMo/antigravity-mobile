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

private val MISSING_INBOX_ATTACHMENT_NEEDLES = listOf(
    "not found in inbox",
    "附件不存在或已过期",
    "附件不存在或已過期",
    "attachment not found or expired",
    "添付ファイルが存在しないか期限切れ",
    "вложение не найдено или устарело",
    "вкладення не знайдено або термін минув",
    "ek bulunamadı veya süresi doldu",
    "tệp đính kèm không tồn tại hoặc đã hết hạn",
    "첨부 파일이 없거나 만료되었습니다",
    "anexo não encontrado ou expirado",
    "adjunto no encontrado o expirado",
    "anhang nicht gefunden oder abgelaufen",
    "pièce jointe introuvable ou expirée",
    "lampiran tidak ditemukan atau kedaluwarsa",
    "lampiran tidak ditemui atau tamat tempoh",
    "ไม่พบไฟล์แนบหรือหมดอายุแล้ว",
    "allegato non trovato o scaduto",
    "załącznik nie istnieje lub wygasł",
    "المرفق غير موجود أو منتهي الصلاحية",
    "הקובץ המצורף לא נמצא או פג תוקפו"
)

internal fun isMissingInboxAttachmentMessage(raw: String?): Boolean {
    val lower = raw?.trim()?.lowercase().orEmpty()
    if (lower.isEmpty()) return false
    return MISSING_INBOX_ATTACHMENT_NEEDLES.any { lower.contains(it) }
}

internal fun isMissingInboxAttachmentError(err: Throwable?): Boolean {
    if (err == null) return false
    return isMissingInboxAttachmentMessage(err.message)
}

internal fun detectImageMimeType(bytes: ByteArray, fallback: String = "image/jpeg"): String {
    if (bytes.size >= 8 &&
        bytes[0] == 0x89.toByte() && bytes[1] == 0x50.toByte() && bytes[2] == 0x4E.toByte() && bytes[3] == 0x47.toByte() &&
        bytes[4] == 0x0D.toByte() && bytes[5] == 0x0A.toByte() && bytes[6] == 0x1A.toByte() && bytes[7] == 0x0A.toByte()
    ) {
        return "image/png"
    }
    if (bytes.size >= 3 &&
        bytes[0] == 0xFF.toByte() && bytes[1] == 0xD8.toByte() && bytes[2] == 0xFF.toByte()
    ) {
        return "image/jpeg"
    }
    if (bytes.size >= 6 &&
        bytes[0] == 0x47.toByte() && bytes[1] == 0x49.toByte() && bytes[2] == 0x46.toByte() && bytes[3] == 0x38.toByte() &&
        (bytes[4] == 0x37.toByte() || bytes[4] == 0x39.toByte()) && bytes[5] == 0x61.toByte()
    ) {
        return "image/gif"
    }
    if (bytes.size >= 12 &&
        bytes[0] == 0x52.toByte() && bytes[1] == 0x49.toByte() && bytes[2] == 0x46.toByte() && bytes[3] == 0x46.toByte() &&
        bytes[8] == 0x57.toByte() && bytes[9] == 0x45.toByte() && bytes[10] == 0x42.toByte() && bytes[11] == 0x50.toByte()
    ) {
        return "image/webp"
    }
    if (bytes.size >= 2 && bytes[0] == 0x42.toByte() && bytes[1] == 0x4D.toByte()) {
        return "image/bmp"
    }
    if (bytes.size >= 12 &&
        bytes[4] == 0x66.toByte() && bytes[5] == 0x74.toByte() && bytes[6] == 0x79.toByte() && bytes[7] == 0x70.toByte()
    ) {
        val brand = String(bytes, 8, 4, Charsets.US_ASCII).lowercase()
        return if (brand == "avif" || brand == "avis") "image/avif" else "image/heic"
    }
    return fallback.trim().ifBlank { "image/jpeg" }
}

internal suspend fun ApiClient.fetchMessagesImpl(
    cascadeId: String,
    limit: Int,
    offset: Int?,
    fromOffset: Int?,
    afterOffset: Int?,
    knownEpoch: String?,
    lastMessageId: String? = null
) : Result<StreamUpdatePayload> = withContext(Dispatchers.IO) {
    if (!CacheManager.isValidCascadeId(cascadeId)) {
        return@withContext Result.failure(IllegalArgumentException("无效的会话 ID".loc))
    }
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val encodedCid = URLEncoder.encode(cascadeId, "UTF-8")
    val urlBuilder = StringBuilder("$baseUrl/gateway/cascade/messages?cascadeId=$encodedCid&limit=$limit")
    offset?.let { urlBuilder.append("&offset=$it") }
    fromOffset?.let { urlBuilder.append("&fromOffset=$it") }
    afterOffset?.let { urlBuilder.append("&afterOffset=$it") }
    knownEpoch?.takeIf { it.isNotBlank() }?.let {
        urlBuilder.append("&knownEpoch=${URLEncoder.encode(it, "UTF-8")}")
    }
    lastMessageId?.takeIf { it.isNotBlank() }?.let {
        urlBuilder.append("&lastMessageId=${URLEncoder.encode(it, "UTF-8")}")
    }

    try {
        val urlStr = urlBuilder.toString()
        val cached = synchronized(messagesEtagLock) { messagesEtagCache[urlStr] }
        val reqBuilder = buildAuthorizedRequest(urlStr).get()
        if (cached != null && cached.first.isNotBlank()) {
            reqBuilder.header("If-None-Match", cached.first)
        }

        client.newCall(reqBuilder.build()).await().use { response ->
            if (response.code == 304 && cached != null) {
                return@withContext Result.success(cached.second)
            }
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException(formatHttpError(response, "获取消息失败".loc)))
            }
            if (response.networkResponse?.code == 304 && cached != null) {
                return@withContext Result.success(cached.second)
            }
            val bodyStr = response.body?.string() ?: "{}"
            val payload = json.decodeFromString<StreamUpdatePayload>(bodyStr)
            val etag = response.header("ETag")?.trim()
            if (!etag.isNullOrEmpty()) {
                synchronized(messagesEtagLock) {
                    messagesEtagCache[urlStr] = etag to payload
                }
            }
            Result.success(payload)
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

/**
 * Send user message to a cascade session
 */

internal suspend fun ApiClient.sendMessageImpl(
    cascadeId: String,
    text: String,
    model: String?,
    images: List<Pair<ByteArray, String>>,
    deliveryStrategy: Int?,
    clientMessageId: String?,
    supersedesClientMessageId: String?,
    supersedesMessageId: String?,
    attachmentIds: List<String>,
    mediaAttachmentIds: List<String>,
    slashCommands: List<String>,
    contextItems: List<ContextMentionItem>,
    draftScopeKey: String?,
    useCloudDraft: Boolean,
    draftRev: Long?
) : Result<Unit> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage"

    val cleanSlashes = slashCommands.map { it.trim() }.filter { it.isNotEmpty() }
    val cleanScope = draftScopeKey?.trim()?.takeIf { it.isNotEmpty() }

    fun applyCommonHeaders(builder: okhttp3.Request.Builder): okhttp3.Request.Builder {
        if (!clientMessageId.isNullOrBlank()) {
            builder.header("X-Client-Message-Id", clientMessageId)
        }
        val cleanSupersedesCid = supersedesClientMessageId?.trim().orEmpty()
        if (cleanSupersedesCid.isNotEmpty()) {
            builder.header("X-Supersedes-Client-Message-Id", cleanSupersedesCid)
        }
        val cleanSupersedesMid = supersedesMessageId?.trim().orEmpty()
        if (cleanSupersedesMid.isNotEmpty() && !cleanSupersedesMid.startsWith("queue-")) {
            builder.header("X-Supersedes-Message-Id", cleanSupersedesMid)
        }
        if (!model.isNullOrBlank()) {
            builder.header("X-Antigravity-Model", model)
        }
        if (deliveryStrategy == 2 && prefs.managedQueueMergeEnabled) {
            builder.header("X-Mgy-Queue-Aware", "1")
        }
        return builder
    }

    // Cloud-draft direct send fast path: send ~200-byte trigger when the draft text & attachments
    // are already cleanly synced on the gateway; transparently fall back to full payload on 409 draft_stale.
    if (useCloudDraft && cleanScope != null && cleanSlashes.isEmpty()) {
        val cloudPayload = buildJsonObject {
            put("cascadeId", cascadeId)
            put("draftScopeKey", cleanScope)
            put("useCloudDraft", true)
            draftRev?.takeIf { it > 0L }?.let { put("draftRev", it) }
            if (contextItems.isNotEmpty()) {
                put("contextItems", json.encodeToJsonElement(contextItems))
            }
            deliveryStrategy?.let { put("deliveryStrategy", it) }
            model?.let { put("model", it) }
        }
        try {
            val cloudBytes = cloudPayload.toString().toByteArray(Charsets.UTF_8)
            val cloudReq = applyCommonHeaders(
                buildAuthorizedRequest(url).post(cloudBytes.toRequestBody(jsonMediaType))
            ).build()
            val cloudTimeoutSeconds = resolveSendMessageTimeoutSeconds(
                text = text,
                hasImages = images.isNotEmpty() || mediaAttachmentIds.isNotEmpty(),
                hasAttachments = attachmentIds.isNotEmpty(),
                payloadByteCount = cloudBytes.size
            )
            clientWithTimeoutSeconds(cloudTimeoutSeconds).newCall(cloudReq).await().use { response ->
                if (response.isSuccessful) {
                    return@withContext Result.success(Unit)
                }
                if (response.code == 409) {
                    val (mgyCode, detail) = ErrorDiagnostics.extractResponseSummary(response)
                    if (mgyCode == "draft_stale" || detail.contains("draft_stale", ignoreCase = true)) {
                        // 409 draft_stale: fall through cleanly to standard full payload.
                    } else {
                        return@withContext Result.failure(buildHttpFailureException(response, "发送失败".loc))
                    }
                } else if (response.code == 400) {
                    val (_, detail) = ErrorDiagnostics.extractResponseSummary(response)
                    if (isMissingInboxAttachmentMessage(detail)) {
                        // Cloud draft referenced an attachment already pruned from host Inbox: fall through.
                    } else {
                        return@withContext Result.failure(buildHttpFailureException(response, "发送失败".loc))
                    }
                } else {
                    return@withContext Result.failure(buildHttpFailureException(response, "发送失败".loc))
                }
            }
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            return@withContext Result.failure(e)
        }
    }

    val payload = buildJsonObject {
        put("cascadeId", cascadeId)
        cleanScope?.let { put("draftScopeKey", it) }
        put("items", buildSendMessageItems(text, cleanSlashes))
        if (text.isNotEmpty()) {
            put("text", text)
        }
        if (images.isNotEmpty()) {
            // Only media[] is stored by language_server (and read by the model); sending the
            // legacy images[] copy as well would double the upload.
            putJsonArray("media") {
                images.forEach { (bytes, mime) ->
                    addJsonObject {
                        put("inlineData", Base64.encodeToString(bytes, Base64.NO_WRAP))
                        put("mimeType", detectImageMimeType(bytes, mime))
                    }
                }
            }
        } else {
            put("media", JsonArray(emptyList()))
        }
        if (attachmentIds.isNotEmpty()) {
            putJsonArray("attachments") {
                attachmentIds.forEach { id -> addJsonObject { put("id", id) } }
            }
        }
        if (mediaAttachmentIds.isNotEmpty()) {
            putJsonArray("mediaAttachmentIds") {
                mediaAttachmentIds.forEach { id -> add(JsonPrimitive(id)) }
            }
        }
        if (contextItems.isNotEmpty()) {
            put("contextItems", json.encodeToJsonElement(contextItems))
        }
        deliveryStrategy?.let { put("deliveryStrategy", it) }
        model?.let { put("model", it) }
    }

    try {
        val payloadBytes = payload.toString().toByteArray(Charsets.UTF_8)
        val req = applyCommonHeaders(
            buildAuthorizedRequest(url).post(payloadBytes.toRequestBody(jsonMediaType))
        ).build()
        val timeoutSeconds = resolveSendMessageTimeoutSeconds(
            text = text,
            hasImages = images.isNotEmpty() || mediaAttachmentIds.isNotEmpty(),
            hasAttachments = attachmentIds.isNotEmpty(),
            payloadByteCount = payloadBytes.size
        )
        val callClient = clientWithTimeoutSeconds(timeoutSeconds)

        callClient.newCall(req).await().use { response ->
            if (response.isSuccessful) {
                Result.success(Unit)
            } else {
                Result.failure(buildHttpFailureException(response, "发送失败".loc))
            }
        }
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        Result.failure(e)
    }
}


internal suspend fun ApiClient.fetchQueueModeStateImpl() : Result<QueueModeState> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/gateway/queue-mode"
    try {
        val req = buildAuthorizedRequest(url).get().build()
        client.newCall(req).await().use { response ->
            if (response.isSuccessful) {
                val bodyStr = response.body?.string().orEmpty()
                val obj = runCatching { json.parseToJsonElement(bodyStr).jsonObject }.getOrNull()
                val rawStrategy = obj?.get("deliveryStrategy")?.jsonPrimitive?.contentOrNull?.trim().orEmpty()
                val supported = rawStrategy.isNotEmpty()
                val strategy = if (rawStrategy == "immediate") "immediate" else "queue"
                val enabled = obj?.get("enabled")?.jsonPrimitive?.booleanOrNull ?: false
                Result.success(
                    QueueModeState(
                        deliveryStrategy = strategy,
                        enabled = enabled,
                        supportsDeliveryStrategy = supported
                    )
                )
            } else {
                Result.failure(RuntimeException("HTTP ${response.code}"))
            }
        }
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        Result.failure(e)
    }
}


internal suspend fun ApiClient.setMessageDeliveryStrategyImpl(
    strategy: String
) : Result<QueueModeState> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/gateway/queue-mode"
    val normalized = if (strategy == "immediate") "immediate" else "queue"
    val payload = buildJsonObject {
        put("deliveryStrategy", normalized)
    }
    try {
        val req = buildAuthorizedRequest(url)
            .put(payload.toString().toRequestBody(jsonMediaType))
            .build()
        client.newCall(req).await().use { response ->
            val bodyStr = response.body?.string().orEmpty()
            if (response.isSuccessful) {
                val obj = runCatching { json.parseToJsonElement(bodyStr).jsonObject }.getOrNull()
                val rawStrategy = obj?.get("deliveryStrategy")?.jsonPrimitive?.contentOrNull?.trim().orEmpty()
                if (rawStrategy.isEmpty()) {
                    return@withContext Result.failure(DeliveryStrategyUnsupportedException())
                }
                val confirmedStrategy = when (rawStrategy) {
                    "immediate" -> "immediate"
                    "queue" -> "queue"
                    else -> normalized
                }
                val enabled = obj?.get("enabled")?.jsonPrimitive?.booleanOrNull ?: false
                Result.success(
                    QueueModeState(
                        deliveryStrategy = confirmedStrategy,
                        enabled = enabled,
                        supportsDeliveryStrategy = true
                    )
                )
            } else {
                if (isLegacyDeliveryStrategyUnsupportedError(response.code, bodyStr)) {
                    Result.failure(DeliveryStrategyUnsupportedException("HTTP ${response.code}"))
                } else {
                    Result.failure(RuntimeException("HTTP ${response.code}"))
                }
            }
        }
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        Result.failure(e)
    }
}

private fun ApiClient.parseVoiceSettingsResponse(
    bodyStr: String,
    fallbackVoice: String = PreferencesManager.DEFAULT_VOICE_NAME
): VoiceSettingsState {
    val obj = runCatching { json.parseToJsonElement(bodyStr).jsonObject }.getOrNull()
    val voice = obj?.get("voiceName")?.jsonPrimitive?.contentOrNull?.trim().orEmpty()
        .ifEmpty { fallbackVoice }
    val voices = obj?.get("availableVoices")?.jsonArray
        ?.mapNotNull { it.jsonPrimitive.contentOrNull?.trim()?.takeIf { s -> s.isNotEmpty() } }
        ?.distinct()
        ?.takeIf { it.isNotEmpty() }
        ?: PreferencesManager.DEFAULT_AVAILABLE_VOICES
    val mergedVoices = if (voices.any { it.equals(voice, ignoreCase = true) }) voices else voices + voice
    val supported = obj?.get("supported")?.jsonPrimitive?.booleanOrNull ?: true
    val explicit = obj?.get("explicit")?.jsonPrimitive?.booleanOrNull ?: false
    return VoiceSettingsState(
        voiceName = voice,
        availableVoices = mergedVoices,
        supported = supported,
        explicit = explicit
    )
}

internal suspend fun ApiClient.fetchVoiceSettingsImpl() : Result<VoiceSettingsState> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/gateway/voice/settings"
    try {
        val req = buildAuthorizedRequest(url).get().build()
        client.newCall(req).await().use { response ->
            val bodyStr = response.body?.string().orEmpty()
            when {
                response.isSuccessful -> Result.success(parseVoiceSettingsResponse(bodyStr))
                response.code == 404 || response.code == 405 || response.code == 501 ->
                    Result.failure(VoiceSettingsUnsupportedException("HTTP ${response.code}"))
                else -> Result.failure(RuntimeException("HTTP ${response.code}"))
            }
        }
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        Result.failure(e)
    }
}

internal suspend fun ApiClient.setVoiceNameImpl(voiceName: String) : Result<VoiceSettingsState> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/gateway/voice/settings"
    val clean = voiceName.trim()
    val payload = buildJsonObject {
        put("voiceName", clean)
    }
    try {
        val req = buildAuthorizedRequest(url)
            .post(payload.toString().toRequestBody(jsonMediaType))
            .build()
        client.newCall(req).await().use { response ->
            val bodyStr = response.body?.string().orEmpty()
            when {
                response.isSuccessful -> Result.success(parseVoiceSettingsResponse(bodyStr, fallbackVoice = clean))
                response.code == 404 || response.code == 405 || response.code == 501 ->
                    Result.failure(VoiceSettingsUnsupportedException("HTTP ${response.code}"))
                else -> Result.failure(RuntimeException("HTTP ${response.code}"))
            }
        }
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        Result.failure(e)
    }
}


internal suspend fun ApiClient.fetchManagedQueueEnabledImpl() : Result<Boolean> =
    fetchQueueModeState().map { it.enabled }


internal suspend fun ApiClient.setManagedQueueEnabledImpl(
    enabled: Boolean
) : Result<Boolean> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/gateway/queue-mode"
    val payload = buildJsonObject {
        put("enabled", enabled)
    }
    try {
        val req = buildAuthorizedRequest(url)
            .put(payload.toString().toRequestBody(jsonMediaType))
            .build()
        client.newCall(req).await().use { response ->
            if (response.isSuccessful) {
                val bodyStr = response.body?.string().orEmpty()
                val confirmed = runCatching {
                    json.parseToJsonElement(bodyStr).jsonObject["enabled"]?.jsonPrimitive?.booleanOrNull
                }.getOrNull() ?: enabled
                Result.success(confirmed)
            } else {
                Result.failure(RuntimeException("HTTP ${response.code}"))
            }
        }
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        Result.failure(e)
    }
}


private val ATTACHMENT_ID_PATH_REGEX = Regex("/api/v1/attachments/([^/?#]+)")

internal fun ApiClient.buildMediaDownloadRequestImpl(
    url: HttpUrl
) : Request {
    return if (isConfiguredGatewayOrigin(url, prefs)) {
        buildAuthorizedRequest(url.toString()).get().build()
    } else {
        Request.Builder().url(url).get().build()
    }
}


internal suspend fun ApiClient.downloadMediaToCacheImpl(
    source: String,
    cacheManager: CacheManager,
    extHint: String?
) : Result<File> = withContext(Dispatchers.IO) {
    val clean = source.trim()
    if (clean.isEmpty()) return@withContext Result.failure(IllegalArgumentException("Empty media source"))
    val resolvedUrl = when {
        clean.startsWith("http://", ignoreCase = true) || clean.startsWith("https://", ignoreCase = true) -> clean
        clean.startsWith("/") -> {
            val base = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
            "$base$clean"
        }
        else -> return@withContext Result.failure(IllegalArgumentException("Unsupported media URL"))
    }
    val parsedUrl = resolvedUrl.toHttpUrlOrNull()
        ?: return@withContext Result.failure(IllegalArgumentException("Unsupported media URL"))
    val safeExt = CacheManager.sanitizeMediaExtOrNull(extHint) ?: "mp4"
    val attachmentId = ATTACHMENT_ID_PATH_REGEX.find(clean)?.groupValues?.getOrNull(1)
    val keys = buildList {
        add(clean)
        if (resolvedUrl != clean) add(resolvedUrl)
        if (!attachmentId.isNullOrBlank()) {
            add(attachmentId)
            add("/api/v1/attachments/$attachmentId")
        }
    }
    for (k in keys) {
        cacheManager.getCachedMediaFile(k, safeExt)?.let { return@withContext Result.success(it) }
    }
    val tmpFile = File.createTempFile("mgy_vid_", ".$safeExt", context.cacheDir)
    try {
        val req = buildMediaDownloadRequest(parsedUrl)
        val dlClient = download120sClient
        val maxBytes = AttachmentRules.MAX_MEDIA_FILE_BYTES
        dlClient.newCall(req).await().use { response ->
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException("HTTP ${response.code}"))
            }
            val body = response.body ?: return@withContext Result.failure(RuntimeException("Empty body"))
            val contentLength = body.contentLength()
            if (contentLength > maxBytes) {
                return@withContext Result.failure(IllegalStateException("Media file exceeds size limit"))
            }
            body.byteStream().use { input ->
                tmpFile.outputStream().use { out ->
                    val buffer = ByteArray(16 * 1024)
                    var total = 0L
                    while (true) {
                        val read = input.read(buffer)
                        if (read < 0) break
                        total += read
                        if (total > maxBytes) {
                            return@withContext Result.failure(IllegalStateException("Media file exceeds size limit"))
                        }
                        out.write(buffer, 0, read)
                    }
                }
            }
        }
        val stored = cacheManager.storeMediaFileSync(tmpFile, keys, safeExt)
        if (stored != null && stored.isFile) {
            Result.success(stored)
        } else {
            Result.failure(RuntimeException("Failed to cache downloaded video"))
        }
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        Result.failure(e)
    } finally {
        tmpFile.delete()
    }
}


internal suspend fun ApiClient.setQueueModeImpl(
    cascadeId: String,
    mode: String
) : Result<String> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/gateway/queue-mode"
    val payload = buildJsonObject {
        put("cascadeId", cascadeId)
        put("mode", mode)
    }
    try {
        val req = buildAuthorizedRequest(url)
            .put(payload.toString().toRequestBody(jsonMediaType))
            .build()
        client.newCall(req).await().use { response ->
            if (response.isSuccessful) {
                val bodyStr = response.body?.string().orEmpty()
                val parsedMode = runCatching {
                    json.parseToJsonElement(bodyStr).jsonObject["mode"]?.jsonPrimitive?.contentOrNull
                }.getOrNull()
                Result.success(parsedMode?.takeIf { it.isNotBlank() } ?: mode)
            } else {
                Result.failure(RuntimeException("HTTP ${response.code}"))
            }
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}


internal suspend fun ApiClient.dispatchManagedQueueImpl(
    cascadeId: String,
    scope: String,
    itemId: String?,
    clientMessageId: String?,
    dispatchClientMessageId: String?
) : Result<ManagedQueueDispatchResult?> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/gateway/queue-mode/dispatch"
    val payload = buildJsonObject {
        put("cascadeId", cascadeId)
        put("scope", scope)
        itemId?.takeIf { it.isNotBlank() }?.let { put("itemId", it) }
        clientMessageId?.takeIf { it.isNotBlank() }?.let { put("clientMessageId", it) }
        dispatchClientMessageId?.takeIf { it.isNotBlank() }?.let { put("dispatchClientMessageId", it) }
    }
    try {
        val req = buildAuthorizedRequest(url)
            .post(payload.toString().toRequestBody(jsonMediaType))
            .build()
        client.newCall(req).await().use { response ->
            if (response.code == 404) {
                return@withContext Result.success(null)
            }
            if (response.isSuccessful) {
                val bodyStr = response.body?.string().orEmpty()
                val obj = runCatching { json.parseToJsonElement(bodyStr).jsonObject }.getOrNull()
                Result.success(
                    ManagedQueueDispatchResult(
                        ok = obj?.get("ok")?.jsonPrimitive?.booleanOrNull ?: true,
                        found = obj?.get("found")?.jsonPrimitive?.booleanOrNull ?: true,
                        dispatchedCount = obj?.get("dispatchedCount")?.jsonPrimitive?.intOrNull ?: 1,
                        mergedText = obj?.get("mergedText")?.jsonPrimitive?.contentOrNull,
                        clientMessageId = obj?.get("clientMessageId")?.jsonPrimitive?.contentOrNull
                    )
                )
            } else {
                Result.failure(RuntimeException(formatHttpError(response, "发送队列消息失败".loc)))
            }
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

/**
 * 删除队列中的消息 (DeleteAgentMessage)
 */

internal suspend fun ApiClient.deleteAgentMessageImpl(
    cascadeId: String,
    messageId: String,
    supersedesClientMessageId: String?
) : Result<Unit> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/api/exa.language_server_pb.LanguageServerService/DeleteAgentMessage"

    val payload = buildJsonObject {
        put("messageId", messageId)
        put("recipient", cascadeId)
    }

    try {
        val reqBuilder = buildAuthorizedRequest(url)
            .post(payload.toString().toRequestBody(jsonMediaType))
        val cleanSupersedesCid = supersedesClientMessageId?.trim().orEmpty()
        if (cleanSupersedesCid.isNotEmpty()) {
            reqBuilder.header("X-Supersedes-Client-Message-Id", cleanSupersedesCid)
        }
        val req = reqBuilder.build()

        client.newCall(req).await().use { response ->
            if (response.isSuccessful) {
                Result.success(Unit)
            } else {
                Result.failure(RuntimeException(formatHttpError(response, "删除队列消息失败".loc)))
            }
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

/**
 * Cancel ongoing invocation
 */

internal suspend fun ApiClient.cancelInvocationImpl(
    cascadeId: String,
    killBackgroundTasks: Boolean?
) : Result<Unit> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/api/exa.language_server_pb.LanguageServerService/CancelCascadeInvocation"

    val payload = buildJsonObject {
        put("cascadeId", cascadeId)
        if (killBackgroundTasks != null) {
            put("killBackgroundTasks", killBackgroundTasks)
        }
    }

    try {
        val req = buildAuthorizedRequest(url)
            .post(payload.toString().toRequestBody(jsonMediaType))
            .build()

        client.newCall(req).await().use { response ->
            if (response.isSuccessful) {
                Result.success(Unit)
            } else {
                Result.failure(RuntimeException(formatHttpError(response, "取消失败".loc)))
            }
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

/**
 * 关停一个子代理（网关只接受子代理会话，不会误停主会话）。
 */

internal suspend fun ApiClient.stopSubagentImpl(
    conversationId: String
) : Result<Unit> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val payload = buildJsonObject { put("conversationId", conversationId) }
    try {
        val req = buildAuthorizedRequest("$baseUrl/gateway/subagent/stop")
            .post(payload.toString().toRequestBody(jsonMediaType))
            .build()
        client.newCall(req).await().use { response ->
            if (response.isSuccessful) Result.success(Unit)
            else Result.failure(RuntimeException(formatHttpError(response, "关停子代理失败".loc)))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

/**
 * Stop background running command task
 */

internal suspend fun ApiClient.stopTaskImpl(
    cascadeId: String,
    taskId: String,
    stepIndex: Int
) : Result<Unit> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/gateway/cascade/task/stop"

    val payload = buildJsonObject {
        put("cascadeId", cascadeId)
        put("taskId", taskId)
        put("stepIndex", stepIndex)
        put("cascade_id", cascadeId)
        put("task_id", taskId)
        put("step_index", stepIndex)
    }

    try {
        val req = buildAuthorizedRequest(url)
            .post(payload.toString().toRequestBody(jsonMediaType))
            .build()

        client.newCall(req).await().use { response ->
            if (response.isSuccessful) {
                Result.success(Unit)
            } else {
                Result.failure(RuntimeException(formatHttpError(response, "停止任务失败".loc)))
            }
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

internal suspend fun ApiClient.triggerAutoCompactImpl(
    cascadeId: String,
    source: String = "android_notif_compact"
) : Result<Unit> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/gateway/auto-compact/trigger"
    val payload = buildJsonObject {
        put("cascadeId", cascadeId)
        if (source.isNotBlank()) put("source", source)
    }.toString()
    try {
        val req = buildAuthorizedRequest(url)
            .post(payload.toRequestBody(jsonMediaType))
            .build()
        client.newCall(req).await().use { response ->
            if (response.isSuccessful) {
                Result.success(Unit)
            } else {
                Result.failure(RuntimeException(formatHttpError(response, "压缩上下文失败".loc)))
            }
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

/**
 * Submit user interaction response (e.g. command approval, permission, ask_question)
 */

internal suspend fun ApiClient.submitInteractionImpl(
    cascadeId: String,
    sourceCascadeId: String? = null,
    trajectoryId: String,
    stepIndex: Int,
    type: String,
    optionId: String?,
    scope: Int,
    allow: Boolean,
    writeInResponse: String,
    skipped: Boolean,
    target: String?,
    questionResponses: List<QuestionResponse>?,
    expectedStepIndex: Int?,
    source: String?
) : Result<Unit> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/gateway/cascade/interaction"

    val reqObj = InteractionSubmitRequest(
        cascadeId = cascadeId,
        sourceCascadeId = sourceCascadeId?.trim()?.takeIf { it.isNotEmpty() },
        trajectoryId = trajectoryId,
        stepIndex = stepIndex,
        expectedStepIndex = expectedStepIndex,
        type = type,
        optionId = optionId,
        scope = scope,
        allow = allow,
        writeInResponse = writeInResponse,
        skipped = skipped,
        target = target,
        questionResponses = questionResponses
    )
    val bodyStr = reqObj.toWireJson(json)

    try {
        val reqBuilder = buildAuthorizedRequest(url)
            .post(bodyStr.toRequestBody(jsonMediaType))
        source?.trim()?.takeIf { it.isNotEmpty() }?.let {
            reqBuilder.header("X-Mgy-Interaction-Source", it)
        }
        val req = reqBuilder.build()

        client.newCall(req).await().use { response ->
            if (response.isSuccessful) {
                Result.success(Unit)
            } else {
                Result.failure(RuntimeException(formatHttpError(response, "交互提交失败".loc)))
            }
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

/**
 * Proceed with artifact plan execution (aligned 1:1 with iOS SendUserCascadeMessage protocol)
 */

internal suspend fun ApiClient.proceedArtifactImpl(
    cascadeId: String,
    artifactUri: String,
    model: String?
) : Result<Unit> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage"

    val comment = buildJsonObject {
        put("artifactUri", artifactUri)
        put("scope", buildJsonObject {
            put("case", "fullFile")
            put("value", buildJsonObject {})
        })
        put("approvalStatus", 1)
        put("comment", "")
    }

    val payload = buildJsonObject {
        put("cascadeId", cascadeId)
        put("items", JsonArray(emptyList()))
        put("artifactComments", buildJsonArray { add(comment) })
        if (!model.isNullOrBlank()) {
            put("model", model)
        }
    }

    try {
        val reqBuilder = buildAuthorizedRequest(url)
            .post(payload.toString().toRequestBody(jsonMediaType))
        if (!model.isNullOrBlank()) {
            reqBuilder.addHeader("X-Antigravity-Model", model)
        }
        val req = reqBuilder.build()

        client.newCall(req).await().use { response ->
            if (response.isSuccessful) {
                Result.success(Unit)
            } else {
                Result.failure(RuntimeException(formatHttpError(response, "执行方案推进失败".loc)))
            }
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

/**
 * Fetch document or artifact content with companion metadata
 */

internal suspend fun ApiClient.fetchFileContentImpl(
    uri: String,
    cascadeId: String?
) : Result<FileContentResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val unescapedUri = try { URLDecoder.decode(uri.replace("+", "%2B"), "UTF-8") } catch (_: Exception) { uri }
    val encodedUri = URLEncoder.encode(unescapedUri, "UTF-8")
    val cidParam = cascadeId?.let { "&cascade_id=${URLEncoder.encode(it, "UTF-8")}" } ?: ""
    val url = "$baseUrl/api/v1/files/content?uri=$encodedUri$cidParam"
    val strippedLabelUri = LocalFileLinkRouter.stripTrailingLocalLocationSuffix(unescapedUri)
    val fileLabel = strippedLabelUri.substringAfterLast('/').substringAfterLast('\\').ifBlank { strippedLabelUri }.take(80)
    val startedMs = android.os.SystemClock.elapsedRealtime()

    try {
        val req = buildAuthorizedRequest(url).get().build()
        client.newCall(req).await().use { response ->
            val elapsedMs = android.os.SystemClock.elapsedRealtime() - startedMs
            if (!response.isSuccessful) {
                val httpErr = buildHttpFailureException(response, "获取文件失败".loc)
                DiagnosticLogStore.record(
                    "File",
                    "fetchFileContent HTTP ${response.code} file=$fileLabel ms=$elapsedMs: ${httpErr.message.orEmpty()}",
                    level = "ERROR"
                )
                return@withContext Result.failure(httpErr)
            }
            val bodyStr = response.body?.string() ?: "{}"
            if (elapsedMs >= 2000L) {
                DiagnosticLogStore.record(
                    "File",
                    "fetchFileContent slow file=$fileLabel bytes=${bodyStr.length} ms=$elapsedMs",
                    level = "WARN"
                )
            }
            val fileResp = json.decodeFromString<FileContentResponse>(bodyStr)
            Result.success(fileResp)
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        if (e !is CancellationException) {
            val elapsedMs = android.os.SystemClock.elapsedRealtime() - startedMs
            DiagnosticLogStore.recordError("File", "fetchFileContent failed file=$fileLabel ms=$elapsedMs", e)
        }
        Result.failure(e)
    }
}


internal suspend fun ApiClient.fetchWeChatChatArchiveImpl(
    uri: String,
    cascadeId: String?
) : Result<WeChatChatArchive> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl?.trimEnd('/') ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val cleanUri = normalizeUriForGateway(uri)
    val encodedUri = URLEncoder.encode(cleanUri, "UTF-8")
    val cidParam = cascadeId?.takeIf { it.isNotBlank() }?.let { "&cascade_id=${URLEncoder.encode(it, "UTF-8")}" } ?: ""
    val url = "$baseUrl/api/v1/files/wechat-chat?uri=$encodedUri$cidParam"
    try {
        val req = buildAuthorizedRequest(url).get().build()
        client.newCall(req).await().use { response ->
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException(formatHttpError(response)))
            }
            val bodyStr = response.body?.string() ?: "{}"
            val parsed = json.decodeFromString<WeChatChatArchive>(bodyStr)
            Result.success(parsed)
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}


internal fun ApiClient.buildZipEntryUrlImpl(
    uri: String,
    entry: String,
    cascadeId: String?,
    thumb: Boolean
) : String {
    val baseUrl = currentBaseUrl?.trimEnd('/') ?: return ""
    val cleanUri = normalizeUriForGateway(uri)
    val encodedUri = URLEncoder.encode(cleanUri, "UTF-8")
    val encodedEntry = URLEncoder.encode(entry, "UTF-8")
    val cidParam = cascadeId?.takeIf { it.isNotBlank() }?.let { "&cascade_id=${URLEncoder.encode(it, "UTF-8")}" } ?: ""
    val thumbParam = if (thumb) "&thumb=1" else ""
    return "$baseUrl/api/v1/files/zip-entry?uri=$encodedUri&entry=$encodedEntry$cidParam$thumbParam"
}


internal fun ApiClient.notifySessionFocusImpl(
    cascadeId: String
) {
    if (cascadeId.isBlank()) return
    val baseUrl = currentBaseUrl ?: return
    val url = "$baseUrl/gateway/cascade/focus"
    val payload = buildJsonObject {
        put("cascadeId", cascadeId)
        put("source", "android")
    }
    try {
        val req = buildAuthorizedRequest(url)
            .post(payload.toString().toRequestBody(jsonMediaType))
            .build()
        client.newCall(req).enqueue(object : okhttp3.Callback {
            override fun onFailure(call: okhttp3.Call, e: java.io.IOException) {}
            override fun onResponse(call: okhttp3.Call, response: okhttp3.Response) {
                response.close()
            }
        })
    } catch (_: Exception) {}
}

/**
 * Mark conversation as read locally and report upstream
 */

internal suspend fun ApiClient.markConversationAsReadImpl(
    cascadeId: String,
    customViewTime: Long?
) = withContext(Dispatchers.IO) {
    val now = customViewTime ?: System.currentTimeMillis()
    prefs.setLastViewTime(cascadeId, now)

    // 1. Notify focus
    notifySessionFocus(cascadeId)

    // 2. Report upstream to LanguageServerService/UpdateConversationAnnotations
    val baseUrl = currentBaseUrl ?: return@withContext
    val url = "$baseUrl/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations"
    val nowIso = Instant.ofEpochMilli(now).toString()

    val payload = buildJsonObject {
        put("cascadeIds", buildJsonArray { add(JsonPrimitive(cascadeId)) })
        put("annotations", buildJsonObject {
            put("markedAsUnread", false)
            put("lastUserViewTime", nowIso)
        })
        put("mergeAnnotations", true)
    }

    try {
        val req = buildAuthorizedRequest(url)
            .post(payload.toString().toRequestBody(jsonMediaType))
            .build()
        client.newCall(req).await().close()
    } catch (ce: CancellationException) {
        throw ce
    } catch (_: Exception) {}
}

/**
 * Resolves a raw media/image URI into an authenticated, loadable HTTP URL for Coil / Image loaders.
 * Note: Image authentication is handled via Authorization Header (configured in Coil ImageLoader)
 * avoiding deprecated query tokens.
 */

internal fun buildSendMessageItems(text: String, cleanSlashes: List<String>): JsonArray = buildJsonArray {
    cleanSlashes.forEachIndexed { idx, cmd ->
        if (idx > 0) {
            addJsonObject { put("text", " ") }
        }
        addJsonObject {
            putJsonObject("item") {
                putJsonObject("slashCommand") {
                    putJsonObject("info") { put("name", cmd) }
                }
            }
        }
    }
    // 带命令时文本前补一个空格，让服务端生成的显示文本是 "/cmd1 /cmd2 内容"；
    // 纯图片/无文本或纯命令消息不生成空 {"text":""} 条目（与 iOS/Web 及 AGY CLI 1.6.1 一致）
    if (text.isNotEmpty()) {
        addJsonObject {
            put("text", if (cleanSlashes.isEmpty()) text else " $text")
        }
    }
}

internal fun ApiClient.resolveMediaURLImpl(
    raw: String,
    cascadeId: String?
) : String {
    val baseUrl = currentBaseUrl?.trimEnd('/') ?: ""
    return buildMediaRawUrl(baseUrl = baseUrl, raw = raw, cascadeId = cascadeId)
}

