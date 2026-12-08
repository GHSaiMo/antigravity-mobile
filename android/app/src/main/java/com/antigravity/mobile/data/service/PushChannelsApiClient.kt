package com.antigravity.mobile.data.service

import com.antigravity.mobile.data.model.ExternalPushChannel
import com.antigravity.mobile.data.model.ExternalPushChannelDraft
import com.antigravity.mobile.data.model.ExternalPushChannelSingleResponse
import com.antigravity.mobile.data.model.ExternalPushChannelType
import com.antigravity.mobile.data.model.ExternalPushChannelsResponse
import com.antigravity.mobile.data.model.ExternalPushEventKey
import com.antigravity.mobile.data.model.ExternalPushValidator
import com.antigravity.mobile.ui.util.loc
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withContext
import okhttp3.Call
import okhttp3.Callback
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import java.io.IOException
import java.net.URLEncoder
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException

private val pushChannelsJsonMediaType = "application/json; charset=utf-8".toMediaType()
private const val PUSH_CHANNEL_TEST_READ_TIMEOUT_SECONDS = 18L

sealed class PushChannelsFetchResult {
    data class Success(val channels: List<ExternalPushChannel>) : PushChannelsFetchResult()
    data object UnsupportedGateway : PushChannelsFetchResult()
    data class Error(val message: String) : PushChannelsFetchResult()
}

private suspend fun Call.awaitPushResponse(): Response = suspendCancellableCoroutine { cont ->
    cont.invokeOnCancellation {
        try {
            cancel()
        } catch (_: Throwable) {
        }
    }
    enqueue(object : Callback {
        override fun onResponse(call: Call, response: Response) {
            if (cont.isCancelled) {
                response.close()
            } else {
                cont.resume(response)
            }
        }

        override fun onFailure(call: Call, e: IOException) {
            cont.resumeWithException(e)
        }
    })
}

private fun encodePushPathId(id: String): String =
    URLEncoder.encode(id.trim(), "UTF-8").replace("+", "%20")

private fun ApiClient.pushTestClient(): OkHttpClient =
    okHttpClient.newBuilder()
        .readTimeout(PUSH_CHANNEL_TEST_READ_TIMEOUT_SECONDS, TimeUnit.SECONDS)
        .build()

/**
 * 演示模式内存外部推送渠道仓库，支持完整增删改开关与模拟送达而不发真实网络请求。
 */
internal object DemoPushChannelsStore {
    private val lock = Any()
    private val idSeq = AtomicInteger(1)
    private val items = mutableListOf<ExternalPushChannel>().apply {
        addAll(ExternalPushValidator.demoFixtureChannels())
    }

    fun list(): List<ExternalPushChannel> = synchronized(lock) {
        items.toList()
    }

    fun create(draft: ExternalPushChannelDraft): Result<ExternalPushChannel> {
        draft.validate()?.let { errKey ->
            return Result.failure(IllegalArgumentException(errKey.loc))
        }
        val channel = buildMaskedChannel(
            id = "demo-ch-${idSeq.getAndIncrement()}",
            draft = draft,
            existing = null
        )
        synchronized(lock) {
            items.add(channel)
        }
        return Result.success(channel)
    }

    fun update(id: String, draft: ExternalPushChannelDraft): Result<ExternalPushChannel> {
        draft.validate()?.let { errKey ->
            return Result.failure(IllegalArgumentException(errKey.loc))
        }
        synchronized(lock) {
            val idx = items.indexOfFirst { it.id == id }
            if (idx < 0) return Result.failure(IllegalStateException("推送渠道不存在".loc))
            val existing = items[idx]
            if (existing.isEnv) {
                return Result.failure(IllegalStateException("环境变量渠道不可在界面删除，可点击测试验证连通性".loc))
            }
            val updated = buildMaskedChannel(id = existing.id, draft = draft, existing = existing)
            items[idx] = updated
            return Result.success(updated)
        }
    }

    fun toggle(id: String, enabled: Boolean): Result<ExternalPushChannel> = synchronized(lock) {
        val idx = items.indexOfFirst { it.id == id }
        if (idx < 0) return@synchronized Result.failure(IllegalStateException("推送渠道不存在".loc))
        val existing = items[idx]
        if (existing.isEnv) {
            return@synchronized Result.failure(IllegalStateException("环境变量渠道不可在界面删除，可点击测试验证连通性".loc))
        }
        val updated = existing.copy(enabled = enabled)
        items[idx] = updated
        Result.success(updated)
    }

    fun delete(id: String): Result<Unit> = synchronized(lock) {
        val idx = items.indexOfFirst { it.id == id }
        if (idx < 0) return@synchronized Result.failure(IllegalStateException("推送渠道不存在".loc))
        if (items[idx].isEnv) {
            return@synchronized Result.failure(IllegalStateException("环境变量渠道不可在界面删除，可点击测试验证连通性".loc))
        }
        items.removeAt(idx)
        Result.success(Unit)
    }

    suspend fun testSaved(id: String): Result<Unit> {
        delay(260L)
        val exists = synchronized(lock) { items.any { it.id == id } }
        return if (exists) Result.success(Unit) else Result.failure(IllegalStateException("推送渠道不存在".loc))
    }

    suspend fun testDraft(draft: ExternalPushChannelDraft): Result<Unit> {
        if (draft.isEnv && !draft.editingChannelId.isNullOrBlank()) {
            return testSaved(draft.editingChannelId)
        }
        draft.validate()?.let { errKey ->
            return Result.failure(IllegalArgumentException(errKey.loc))
        }
        delay(260L)
        return Result.success(Unit)
    }

    private fun buildMaskedChannel(
        id: String,
        draft: ExternalPushChannelDraft,
        existing: ExternalPushChannel?
    ): ExternalPushChannel {
        val sameType = existing != null && existing.channelType == draft.type
        val incomingUrl = draft.url.trim()
        val urlChanged = sameType && draft.type.usesUrl && incomingUrl.isNotEmpty()
        val urlMasked = when {
            !draft.type.usesUrl -> ""
            incomingUrl.isNotEmpty() -> ExternalPushValidator.maskUrlForDemo(draft.type, incomingUrl)
            sameType -> existing!!.urlMasked
            else -> ""
        }
        val hasUrl = when {
            !draft.type.usesUrl -> false
            incomingUrl.isNotEmpty() -> true
            sameType -> existing!!.hasUrl
            else -> false
        }
        val hasSecret = when {
            !draft.type.usesSecret -> false
            draft.clearSecret -> false
            draft.secret.trim().isNotEmpty() -> true
            sameType && !urlChanged -> existing!!.hasSecret
            else -> false
        }
        val hasEncKey = when {
            draft.type != ExternalPushChannelType.BARK -> false
            draft.clearEncryptionKey -> false
            draft.encryptionKey.trim().isNotEmpty() -> true
            sameType && !urlChanged -> existing!!.hasEncryptionKey
            else -> false
        }
        val hasBotToken = when {
            draft.type != ExternalPushChannelType.TELEGRAM -> false
            draft.clearBotToken -> false
            draft.botToken.trim().isNotEmpty() -> true
            sameType -> existing!!.hasBotToken
            else -> false
        }
        val normalizedEvents = ExternalPushValidator.normalizeSelectedEvents(draft.selectedEvents)
        val storedEvents = if (normalizedEvents.size == ExternalPushEventKey.entries.size) {
            emptyList()
        } else {
            normalizedEvents.map { it.wire }
        }
        return ExternalPushChannel(
            id = id,
            type = draft.type.wire,
            name = draft.name.trim(),
            enabled = draft.enabled,
            source = "store",
            lang = ExternalPushValidator.normalizeChannelLang(draft.lang),
            events = storedEvents,
            urlMasked = urlMasked,
            hasUrl = hasUrl,
            hasSecret = hasSecret,
            hasBotToken = hasBotToken,
            chatId = if (draft.type == ExternalPushChannelType.TELEGRAM) draft.chatId.trim() else "",
            hasEncryptionKey = hasEncKey,
            group = if (draft.type == ExternalPushChannelType.BARK) draft.group.trim().ifEmpty { "Antigravity" } else "",
            iconUrl = if (draft.type == ExternalPushChannelType.BARK) draft.iconUrl.trim() else "",
            autoRecall = if (draft.type == ExternalPushChannelType.BARK) draft.autoRecall else false,
            clickMode = if (draft.type == ExternalPushChannelType.BARK) draft.clickMode.wire else "auto",
            webBaseUrl = draft.webBaseUrl.trim()
        )
    }
}

/**
 * GET /api/v1/push/channels
 * 404 / 503 优雅降级为 [PushChannelsFetchResult.UnsupportedGateway]。
 */
suspend fun ApiClient.fetchPushChannels(): PushChannelsFetchResult = withContext(Dispatchers.IO) {
    if (DemoGateway.isEnabled) {
        return@withContext PushChannelsFetchResult.Success(DemoPushChannelsStore.list())
    }
    val baseUrl = currentBaseUrl
        ?: return@withContext PushChannelsFetchResult.Error("未配置网关地址".loc)
    val url = "$baseUrl/api/v1/push/channels"
    try {
        val req = buildAuthorizedRequest(url).get().build()
        okHttpClient.newCall(req).awaitPushResponse().use { response ->
            val bodyStr = response.body?.string().orEmpty()
            if (response.code == 404 || response.code == 503) {
                return@withContext PushChannelsFetchResult.UnsupportedGateway
            }
            if (!response.isSuccessful) {
                return@withContext PushChannelsFetchResult.Error(
                    extractGatewayErrorMessage(bodyStr, response.code)
                )
            }
            val parsed = json.decodeFromString<ExternalPushChannelsResponse>(bodyStr)
            PushChannelsFetchResult.Success(parsed.channels)
        }
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        PushChannelsFetchResult.Error(e.message?.takeIf { it.isNotBlank() } ?: "推送渠道同步失败".loc)
    }
}

/** POST /api/v1/push/channels */
suspend fun ApiClient.createPushChannel(draft: ExternalPushChannelDraft): Result<ExternalPushChannel> =
    withContext(Dispatchers.IO) {
        if (DemoGateway.isEnabled) {
            return@withContext DemoPushChannelsStore.create(draft)
        }
        val baseUrl = currentBaseUrl
            ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
        val url = "$baseUrl/api/v1/push/channels"
        val payload = draft.toRequestJson(includeId = false)
        try {
            val req = buildAuthorizedRequest(url)
                .post(payload.toString().toRequestBody(pushChannelsJsonMediaType))
                .build()
            okHttpClient.newCall(req).awaitPushResponse().use { response ->
                val bodyStr = response.body?.string().orEmpty()
                if (!response.isSuccessful) {
                    return@withContext Result.failure(
                        RuntimeException(extractGatewayErrorMessage(bodyStr, response.code))
                    )
                }
                val parsed = json.decodeFromString<ExternalPushChannelSingleResponse>(bodyStr).channel
                    ?: return@withContext Result.failure(RuntimeException("保存失败".loc))
                Result.success(parsed)
            }
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            Result.failure(e)
        }
    }

/** PUT /api/v1/push/channels/{id} */
suspend fun ApiClient.updatePushChannel(
    id: String,
    draft: ExternalPushChannelDraft
): Result<ExternalPushChannel> = withContext(Dispatchers.IO) {
    if (DemoGateway.isEnabled) {
        return@withContext DemoPushChannelsStore.update(id, draft)
    }
    val baseUrl = currentBaseUrl
        ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/api/v1/push/channels/${encodePushPathId(id)}"
    val payload = draft.toRequestJson(includeId = false)
    try {
        val req = buildAuthorizedRequest(url)
            .put(payload.toString().toRequestBody(pushChannelsJsonMediaType))
            .build()
        okHttpClient.newCall(req).awaitPushResponse().use { response ->
            val bodyStr = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                return@withContext Result.failure(
                    RuntimeException(extractGatewayErrorMessage(bodyStr, response.code))
                )
            }
            val parsed = json.decodeFromString<ExternalPushChannelSingleResponse>(bodyStr).channel
                ?: return@withContext Result.failure(RuntimeException("保存失败".loc))
            Result.success(parsed)
        }
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        Result.failure(e)
    }
}

/** PUT /api/v1/push/channels/{id} 最小开关切换体 `{"enabled": bool}` */
suspend fun ApiClient.togglePushChannel(
    id: String,
    enabled: Boolean
): Result<ExternalPushChannel> = withContext(Dispatchers.IO) {
    if (DemoGateway.isEnabled) {
        return@withContext DemoPushChannelsStore.toggle(id, enabled)
    }
    val baseUrl = currentBaseUrl
        ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/api/v1/push/channels/${encodePushPathId(id)}"
    val payload = ExternalPushValidator.buildTogglePayload(enabled)
    try {
        val req = buildAuthorizedRequest(url)
            .put(payload.toString().toRequestBody(pushChannelsJsonMediaType))
            .build()
        okHttpClient.newCall(req).awaitPushResponse().use { response ->
            val bodyStr = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                return@withContext Result.failure(
                    RuntimeException(extractGatewayErrorMessage(bodyStr, response.code))
                )
            }
            val parsed = json.decodeFromString<ExternalPushChannelSingleResponse>(bodyStr).channel
                ?: return@withContext Result.failure(RuntimeException("推送渠道同步失败".loc))
            Result.success(parsed)
        }
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        Result.failure(e)
    }
}

/** DELETE /api/v1/push/channels/{id} */
suspend fun ApiClient.deletePushChannel(id: String): Result<Unit> = withContext(Dispatchers.IO) {
    if (DemoGateway.isEnabled) {
        return@withContext DemoPushChannelsStore.delete(id)
    }
    val baseUrl = currentBaseUrl
        ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/api/v1/push/channels/${encodePushPathId(id)}"
    try {
        val req = buildAuthorizedRequest(url).delete().build()
        okHttpClient.newCall(req).awaitPushResponse().use { response ->
            val bodyStr = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                return@withContext Result.failure(
                    RuntimeException(extractGatewayErrorMessage(bodyStr, response.code))
                )
            }
            Result.success(Unit)
        }
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        Result.failure(e)
    }
}

/** POST /api/v1/push/channels/{id}/test （18 秒读超时，略高于网关 15 秒发送超时） */
suspend fun ApiClient.testPushChannel(id: String): Result<Unit> = withContext(Dispatchers.IO) {
    if (DemoGateway.isEnabled) {
        return@withContext DemoPushChannelsStore.testSaved(id)
    }
    val baseUrl = currentBaseUrl
        ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/api/v1/push/channels/${encodePushPathId(id)}/test"
    try {
        val req = buildAuthorizedRequest(url)
            .post("".toRequestBody(pushChannelsJsonMediaType))
            .build()
        pushTestClient().newCall(req).awaitPushResponse().use { response ->
            val bodyStr = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                return@withContext Result.failure(
                    RuntimeException(extractGatewayErrorMessage(bodyStr, response.code))
                )
            }
            Result.success(Unit)
        }
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        Result.failure(e)
    }
}

/** POST /api/v1/push/channels/test （草稿测试；env 只读渠道自动改走 /{id}/test） */
suspend fun ApiClient.testDraftPushChannel(draft: ExternalPushChannelDraft): Result<Unit> =
    withContext(Dispatchers.IO) {
        if (DemoGateway.isEnabled) {
            return@withContext DemoPushChannelsStore.testDraft(draft)
        }
        if (draft.isEnv && !draft.editingChannelId.isNullOrBlank()) {
            return@withContext testPushChannel(draft.editingChannelId)
        }
        val baseUrl = currentBaseUrl
            ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
        val url = "$baseUrl/api/v1/push/channels/test"
        val payload = draft.toRequestJson(includeId = true)
        try {
            val req = buildAuthorizedRequest(url)
                .post(payload.toString().toRequestBody(pushChannelsJsonMediaType))
                .build()
            pushTestClient().newCall(req).awaitPushResponse().use { response ->
                val bodyStr = response.body?.string().orEmpty()
                if (!response.isSuccessful) {
                    return@withContext Result.failure(
                        RuntimeException(extractGatewayErrorMessage(bodyStr, response.code))
                    )
                }
                Result.success(Unit)
            }
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            Result.failure(e)
        }
    }

/**
 * 统一入口封装：优先使用 [ApiClient.defaultInstance]，演示模式下即使尚未初始化实例也走内存演示仓库。
 */
internal object PushChannelsDispatcher {
    suspend fun fetch(): PushChannelsFetchResult =
        ApiClient.defaultInstance?.fetchPushChannels()
            ?: if (DemoGateway.isEnabled) {
                PushChannelsFetchResult.Success(DemoPushChannelsStore.list())
            } else {
                PushChannelsFetchResult.Error("推送渠道同步失败".loc)
            }

    suspend fun save(draft: ExternalPushChannelDraft): Result<ExternalPushChannel> {
        val id = draft.editingChannelId
        return if (!id.isNullOrBlank()) {
            ApiClient.defaultInstance?.updatePushChannel(id, draft)
                ?: if (DemoGateway.isEnabled) DemoPushChannelsStore.update(id, draft)
                else Result.failure(IllegalStateException("保存失败".loc))
        } else {
            ApiClient.defaultInstance?.createPushChannel(draft)
                ?: if (DemoGateway.isEnabled) DemoPushChannelsStore.create(draft)
                else Result.failure(IllegalStateException("保存失败".loc))
        }
    }

    suspend fun toggle(id: String, enabled: Boolean): Result<ExternalPushChannel> =
        ApiClient.defaultInstance?.togglePushChannel(id, enabled)
            ?: if (DemoGateway.isEnabled) DemoPushChannelsStore.toggle(id, enabled)
            else Result.failure(IllegalStateException("推送渠道同步失败".loc))

    suspend fun delete(id: String): Result<Unit> =
        ApiClient.defaultInstance?.deletePushChannel(id)
            ?: if (DemoGateway.isEnabled) DemoPushChannelsStore.delete(id)
            else Result.failure(IllegalStateException("删除失败".loc))

    suspend fun testSaved(id: String): Result<Unit> =
        ApiClient.defaultInstance?.testPushChannel(id)
            ?: if (DemoGateway.isEnabled) DemoPushChannelsStore.testSaved(id)
            else Result.failure(IllegalStateException("发送失败".loc))

    suspend fun testDraft(draft: ExternalPushChannelDraft): Result<Unit> =
        ApiClient.defaultInstance?.testDraftPushChannel(draft)
            ?: if (DemoGateway.isEnabled) DemoPushChannelsStore.testDraft(draft)
            else Result.failure(IllegalStateException("发送失败".loc))
}
