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

@OptIn(kotlinx.coroutines.ExperimentalCoroutinesApi::class)
private suspend fun Call.await(): Response = suspendCancellableCoroutine { continuation ->
    continuation.invokeOnCancellation {
        try {
            cancel()
        } catch (_: Throwable) {}
    }
    enqueue(object : Callback {
        override fun onResponse(call: Call, response: Response) {
            if (continuation.isCancelled) {
                response.close()
            } else {
                continuation.resume(response) { response.close() }
            }
        }
        override fun onFailure(call: Call, e: IOException) {
            if (!continuation.isCancelled) {
                continuation.resumeWithException(e)
            }
        }
    })
}

data class ConditionalConversationsResult(
    val notModified: Boolean,
    val etag: String? = null,
    val partialNodes: List<String> = emptyList(),
    val items: List<ConversationItem> = emptyList(),
    val response: GetAllCascadeTrajectoriesResponse? = null,
    val archivedCount: Int? = null
)

class ApiClient(
    private val context: Context,
    private val prefs: PreferencesManager,
    private val connectionManager: ConnectionManager? = null
) {
    internal val boundConnectionManager: ConnectionManager?
        get() = connectionManager
    companion object {
        private const val MAX_MESSAGES_ETAG_ENTRIES = 16
        const val IMAGE_PREVIEW_THUMB = "thumb"
        const val IMAGE_PREVIEW_FULL = "1"
        const val SEND_MESSAGE_DEFAULT_TIMEOUT_SECONDS = 30L
        const val SEND_MESSAGE_MEDIA_TIMEOUT_SECONDS = 180L
        const val LARGE_PAYLOAD_TIMEOUT_BYTE_THRESHOLD = 256 * 1024

        /**
         * Resolves the OkHttp read/write timeout for message-dispatch endpoints
         * (`SendUserCascadeMessage`, `/gateway/btw/start`), aligned 1:1 with iOS
         * (`APIClient.sendMessageRPCTimeout` / `resolvedRPCTimeout`) so large video/media
         * ingestion on `language_server` does not trip the default 30s OkHttp socket cap.
         */
        internal fun resolveSendMessageTimeoutSeconds(
            text: String,
            hasImages: Boolean,
            hasAttachments: Boolean,
            payloadByteCount: Int = 0
        ): Long {
            val hasEmbeddedAttachmentBlock = text.contains(AttachmentRules.BLOCK_HEADER)
            return if (
                hasImages ||
                hasAttachments ||
                hasEmbeddedAttachmentBlock ||
                payloadByteCount >= LARGE_PAYLOAD_TIMEOUT_BYTE_THRESHOLD
            ) {
                SEND_MESSAGE_MEDIA_TIMEOUT_SECONDS
            } else {
                SEND_MESSAGE_DEFAULT_TIMEOUT_SECONDS
            }
        }

        internal fun isLegacyDeliveryStrategyUnsupportedError(statusCode: Int, responseBody: String): Boolean {
            if (statusCode == 404 || statusCode == 405 || statusCode == 501) return true
            if (statusCode == 400) {
                val lower = responseBody.lowercase()
                if (lower.contains("cascadeid") || lower.contains("invalid mode") || lower.contains("invalid queue mode")) {
                    return true
                }
            }
            return false
        }

        /**
         * Appends or replaces `?preview=<mode>` on gateway `/api/v1/files/raw` URLs.
         * Non-gateway / external / static URLs are returned unchanged.
         */
        fun withImagePreview(url: String, mode: String): String {
            val parsed = url.toHttpUrlOrNull() ?: return url
            if (!parsed.encodedPath.endsWith("/api/v1/files/raw")) return url
            return parsed.newBuilder()
                .removeAllQueryParameters("preview")
                .addQueryParameter("preview", mode)
                .build()
                .toString()
        }

        /**
         * Removes any `preview` query parameter from gateway `/api/v1/files/raw` URLs so
         * independent document/image download sheets always fetch the untouched original file.
         */
        fun stripImagePreview(url: String): String {
            val parsed = url.toHttpUrlOrNull() ?: return url
            if (!parsed.encodedPath.endsWith("/api/v1/files/raw")) return url
            if (parsed.queryParameter("preview") == null) return url
            return parsed.newBuilder()
                .removeAllQueryParameters("preview")
                .build()
                .toString()
        }

        internal fun stripFileSchemeForGateway(raw: String): String {
            if (!raw.startsWith("file://", ignoreCase = true)) return raw
            var dropped = raw.substring(7)
            // Per RFC 8089, strip optional "localhost" authority when followed by a path separator.
            if (dropped.length > 9 &&
                dropped.startsWith("localhost", ignoreCase = true) &&
                (dropped[9] == '/' || dropped[9] == '\\')
            ) {
                dropped = dropped.substring(9)
            }
            // Preserve Windows drive paths cleanly: "file:///D:/a.png" -> "D:/a.png" (avoid leading "/D:/a.png").
            if (dropped.length >= 3 &&
                (dropped[0] == '/' || dropped[0] == '\\') &&
                ((dropped[1] in 'A'..'Z') || (dropped[1] in 'a'..'z')) &&
                (dropped[2] == ':' ||
                    (dropped.length >= 5 && dropped[2] == '%' && dropped[3] == '3' && (dropped[4] == 'A' || dropped[4] == 'a')))
            ) {
                return dropped.substring(1)
            }
            return dropped
        }

        internal fun normalizeMediaCascadeId(cascadeId: String?): String? {
            val trimmed = cascadeId?.trim().orEmpty()
            if (trimmed.isEmpty() ||
                trimmed.startsWith("local_draft_") ||
                trimmed.startsWith("draft_")
            ) {
                return null
            }
            return trimmed
        }

        internal fun buildMediaRawUrl(baseUrl: String, raw: String, cascadeId: String? = null): String {
            var clean = raw.trim()
            if (clean.startsWith("MEDIA:", ignoreCase = true)) {
                clean = clean.substring(6).trim()
            }
            clean = clean.trim('`', '"', '\'', '(', ')', '[', ']', '<', '>')

            val normalizedBase = baseUrl.trimEnd('/')
            val cleanCascadeId = normalizeMediaCascadeId(cascadeId)

            if (clean.startsWith("http://") || clean.startsWith("https://")) {
                if (cleanCascadeId != null &&
                    normalizedBase.isNotEmpty() &&
                    clean.startsWith("$normalizedBase/api/v1/files/raw")
                ) {
                    val parsed = clean.toHttpUrlOrNull()
                    if (parsed != null && parsed.queryParameter("cascade_id").isNullOrBlank()) {
                        return parsed.newBuilder()
                            .addQueryParameter("cascade_id", cleanCascadeId)
                            .build()
                            .toString()
                    }
                }
                return clean
            }

            if (clean.startsWith("/static/")) {
                return "$normalizedBase$clean"
            }

            if (clean.startsWith("/api/v1/files/raw")) {
                val combined = if (normalizedBase.isNotEmpty()) "$normalizedBase$clean" else clean
                if (cleanCascadeId != null && normalizedBase.isNotEmpty()) {
                    val parsed = combined.toHttpUrlOrNull()
                    if (parsed != null && parsed.queryParameter("cascade_id").isNullOrBlank()) {
                        return parsed.newBuilder()
                            .addQueryParameter("cascade_id", cleanCascadeId)
                            .build()
                            .toString()
                    }
                }
                return combined
            }

            clean = stripFileSchemeForGateway(clean)

            if (normalizedBase.isBlank()) return clean

            val unescaped = try {
                URLDecoder.decode(clean, "UTF-8")
            } catch (_: Exception) {
                clean
            }

            val encodedUri = try {
                URLEncoder.encode(unescaped, "UTF-8")
            } catch (_: Exception) {
                unescaped
            }
            val cascadeQuery = if (cleanCascadeId != null) {
                val encodedCid = try {
                    URLEncoder.encode(cleanCascadeId, "UTF-8")
                } catch (_: Exception) {
                    cleanCascadeId
                }
                "&cascade_id=$encodedCid"
            } else {
                ""
            }
            return "$normalizedBase/api/v1/files/raw?uri=$encodedUri$cascadeQuery"
        }

        /**
         * Stable Coil cache key for gateway media URLs (includes query params like `uri` and `preview`
         * so bubble thumbnails and fullscreen previews never collide in cache).
         */
        fun mediaCacheKey(url: String): String {
            return if (url.contains("/api/v1/files/raw")) {
                url.substringAfter("/api/v1/files/raw")
            } else {
                url
            }
        }

        @Volatile
        var defaultInstance: ApiClient? = null

        @Volatile
        var currentCascadeId: String? = null

        /**
         * Returns a localized user-facing diagnostic when Cloudflare edge rejects a disconnected
         * Argo Tunnel with HTTP 530 (e.g. `error code: 1033`), or null for unrelated errors.
         */
        fun formatCloudflareTunnelOfflineError(statusCode: Int, rawBody: String): String? {
            if (statusCode != 530) return null
            val lower = rawBody.trim().lowercase()
            val matched = lower.isEmpty() ||
                lower == "http 530" ||
                lower.contains("1033") ||
                lower.contains("cloudflare") ||
                lower.contains("argo tunnel") ||
                lower.contains("tunnel")
            if (!matched) return null
            return "电脑端隧道未连接（Cloudflare 1033），请确认电脑上 mgy 正在运行并已联网，或升级 mgy 至最新版本后重试".loc
        }

        suspend fun fetchFileContent(uri: String, cascadeId: String? = null): Result<FileContentResponse> {
            val inst = defaultInstance ?: return Result.failure(IllegalStateException("ApiClient not initialized"))
            return inst.fetchFileContent(uri, cascadeId)
        }

        val currentBaseUrl: String?
            get() = defaultInstance?.currentBaseUrl

        /**
         * Strictly verifies that [url]'s `(scheme, host, port)` matches one of the explicitly paired
         * gateway endpoints stored in [prefs], preventing Bearer/device-token leakage to third-party origins.
         */
        @Volatile
        private var sharedHttpCache: Cache? = null
        private val sharedConnectionPool: ConnectionPool
            get() = SharedOkHttpClient.connectionPool

        private fun getOrCreateSharedHttpCache(appContext: Context): Cache {
            return sharedHttpCache ?: synchronized(this) {
                sharedHttpCache ?: Cache(File(appContext.cacheDir, "http_cache"), 10L * 1024L * 1024L).also {
                    sharedHttpCache = it
                }
            }
        }

        fun isConfiguredGatewayOrigin(url: HttpUrl, prefs: PreferencesManager?): Boolean {
            if (DemoGateway.isEnabled && DemoGateway.isDemoUrl(url)) return true
            if (prefs == null) return false
            val endpoints = listOfNotNull(
                prefs.gatewayBaseUrl,
                prefs.primaryCloudUrl,
                prefs.lanServerUrl,
                prefs.customServerUrl,
                prefs.relayServerUrl
            )
            for (raw in endpoints) {
                val clean = raw.trim().trimEnd('/')
                if (clean.isEmpty()) continue
                val candidate = clean.toHttpUrlOrNull() ?: continue
                if (candidate.scheme.equals(url.scheme, ignoreCase = true) &&
                    candidate.host.equals(url.host, ignoreCase = true) &&
                    candidate.port == url.port
                ) {
                    return true
                }
            }
            return false
        }
    }

    val currentBaseUrl: String?
        get() {
            val avoidLan = connectionManager?.let { !it.isDirectWifi } ?: false
            return prefs.getEffectiveGatewayUrl(avoidLan, connectionManager) ?: prefs.gatewayBaseUrl
        }

    val json = JsonConfig.instance

    val okHttpClient: OkHttpClient
        get() = client

    private val timeoutClientsBySec = java.util.concurrent.ConcurrentHashMap<Long, OkHttpClient>()

    internal fun clientWithTimeoutSeconds(timeoutSeconds: Long): OkHttpClient {
        if (timeoutSeconds <= SEND_MESSAGE_DEFAULT_TIMEOUT_SECONDS) {
            return client
        }
        return timeoutClientsBySec.computeIfAbsent(timeoutSeconds) { sec ->
            client.newBuilder()
                .readTimeout(sec, TimeUnit.SECONDS)
                .writeTimeout(sec, TimeUnit.SECONDS)
                .build()
        }
    }

    fun openWebSocket(request: Request, listener: okhttp3.WebSocketListener): okhttp3.WebSocket =
        E2eeWebSocketHelper.openWebSocket(client, request, prefs, listener)

    /** Evicts idle pooled HTTP/2 & keep-alive sockets after network/VPN/endpoint transitions. */
    fun evictConnectionPools() {
        SharedOkHttpClient.evictAll()
    }

    private val connectionPool: ConnectionPool
        get() = SharedOkHttpClient.connectionPool

    private val client: OkHttpClient by lazy {
        val appCtx = context.applicationContext
        val appCacheDir = appCtx.cacheDir
        SharedOkHttpClient.newBuilder()
            .cache(getOrCreateSharedHttpCache(appCtx))
            .addInterceptor(DemoModeInterceptor())
            .addInterceptor(RouteFailoverInterceptor(prefs, connectionManager))
            .addInterceptor(E2eeTransportInterceptor(prefs, connectionManager, appCacheDir))
            .addInterceptor(CloudflareEdgeFallbackInterceptor(SharedOkHttpClient.connectionPool))
            .addInterceptor(LanCleartextSecurityInterceptor())
            .retryOnConnectionFailure(true)
            .connectTimeout(10, TimeUnit.SECONDS)
            .readTimeout(30, TimeUnit.SECONDS)
            .writeTimeout(30, TimeUnit.SECONDS)
            .build()
    }

    private val lanPairClient: OkHttpClient by lazy {
        client.newBuilder()
            .connectTimeout(2500, TimeUnit.MILLISECONDS)
            .readTimeout(5, TimeUnit.SECONDS)
            .writeTimeout(5, TimeUnit.SECONDS)
            .build()
    }

    private val probe5sClient: OkHttpClient by lazy {
        client.newBuilder()
            .connectTimeout(5, TimeUnit.SECONDS)
            .readTimeout(5, TimeUnit.SECONDS)
            .build()
    }

    private val diag4sClient: OkHttpClient by lazy {
        client.newBuilder()
            .connectTimeout(4, TimeUnit.SECONDS)
            .readTimeout(4, TimeUnit.SECONDS)
            .build()
    }

    private val launchClient: OkHttpClient by lazy {
        client.newBuilder()
            .connectTimeout(8, TimeUnit.SECONDS)
            .readTimeout(12, TimeUnit.SECONDS)
            .build()
    }

    private val download120sClient: OkHttpClient by lazy {
        client.newBuilder()
            .readTimeout(120, TimeUnit.SECONDS)
            .build()
    }

    private val read24sClient: OkHttpClient by lazy {
        client.newBuilder()
            .readTimeout(24, TimeUnit.SECONDS)
            .build()
    }

    private val read22sClient: OkHttpClient by lazy {
        client.newBuilder()
            .readTimeout(22, TimeUnit.SECONDS)
            .build()
    }

    private val fastLanPushClient: OkHttpClient by lazy {
        client.newBuilder()
            .connectTimeout(2, TimeUnit.SECONDS)
            .readTimeout(4, TimeUnit.SECONDS)
            .build()
    }

    private val summaryLanClient: OkHttpClient by lazy {
        client.newBuilder()
            .connectTimeout(1500, TimeUnit.MILLISECONDS)
            .readTimeout(1500, TimeUnit.MILLISECONDS)
            .build()
    }

    private val summaryCloudClient: OkHttpClient by lazy {
        client.newBuilder()
            .connectTimeout(3500, TimeUnit.MILLISECONDS)
            .readTimeout(3500, TimeUnit.MILLISECONDS)
            .build()
    }

    private val upload300sClient: OkHttpClient by lazy {
        client.newBuilder()
            .writeTimeout(300, TimeUnit.SECONDS)
            .readTimeout(180, TimeUnit.SECONDS)
            .build()
    }

    private val upload120sClient: OkHttpClient by lazy {
        client.newBuilder()
            .writeTimeout(120, TimeUnit.SECONDS)
            .readTimeout(120, TimeUnit.SECONDS)
            .build()
    }

    private val jsonMediaType = "application/json; charset=utf-8".toMediaType()
    private val messagesEtagLock = Any()
    private val messagesEtagCache = object : LinkedHashMap<String, Pair<String, StreamUpdatePayload>>(16, 0.75f, true) {
        override fun removeEldestEntry(eldest: MutableMap.MutableEntry<String, Pair<String, StreamUpdatePayload>>?): Boolean {
            return size > MAX_MESSAGES_ETAG_ENTRIES
        }
    }

    fun invalidateMessagesEtagCache(cascadeId: String) {
        if (cascadeId.isBlank()) {
            invalidateAllMessagesEtagCache()
            return
        }
        val encoded = runCatching { URLEncoder.encode(cascadeId, "UTF-8") }.getOrDefault(cascadeId)
        synchronized(messagesEtagLock) {
            val iter = messagesEtagCache.entries.iterator()
            while (iter.hasNext()) {
                val key = iter.next().key
                if (key.contains("cascadeId=$encoded") || key.contains("cascadeId=$cascadeId")) {
                    iter.remove()
                }
            }
        }
    }

    fun invalidateAllMessagesEtagCache() {
        synchronized(messagesEtagLock) {
            messagesEtagCache.clear()
        }
    }

    fun trimMemory() {
        invalidateAllMessagesEtagCache()
    }

    init {
        defaultInstance = this
    }

    private sealed class PairAttemptOutcome {
        data class Success(val response: PairResponse) : PairAttemptOutcome()
        data class GatewayRejected(val message: String) : PairAttemptOutcome()
        data class RelayRetryable(val isGatewayOffline: Boolean, val fallbackMessage: String) : PairAttemptOutcome()
        data class TransportFailed(val error: Exception) : PairAttemptOutcome()
    }

    private fun extractErrorText(rawBody: String, fallbackStatus: Int): String {
        val trimmed = rawBody.trim()
        if (trimmed.startsWith("{")) {
            try {
                val err = org.json.JSONObject(trimmed).optString("error").trim()
                if (err.isNotEmpty()) return err
            } catch (_: Exception) {}
        }
        return trimmed.ifBlank { "HTTP $fallbackStatus" }
    }

    /**
     * Attempts pairing with candidates from PairingInfo.
     * Supports encrypted zero-knowledge pairing (`POST /api/v1/e2ee/pair`) when QR carries `&pk=...`
     * over public relay hosts, as well as inline E2EE key negotiation during LAN/CF pairing.
     * Automatically probes sibling VPS relay nodes via `/api/relay/pool` when an official relay
     * returns `503 gateway_offline` or fails transport (e.g. stale QR cache or VPS failover).
     */
    suspend fun pair(info: PairingInfo): Result<PairResponse> = withContext(Dispatchers.IO) {
        val rawCandidates = info.candidateBaseUrls()
        if (rawCandidates.isEmpty()) {
            return@withContext Result.failure(IllegalArgumentException("无可用候选网关地址".loc))
        }
        val plan = PairingInfo.selectPairingCandidates(
            rawCandidates = rawCandidates,
            strictlyAvoidLan = connectionManager?.strictlyAvoidLan == true,
            isCellular = connectionManager?.isCellular == true
        )
        if (plan.lanOnlyOnCellular) {
            val lanLabel = plan.skippedLanDisplay
                ?.removePrefix("http://")
                ?.removePrefix("https://")
                ?.takeIf { it.isNotBlank() }
                ?: info.host
            return@withContext Result.failure(
                RuntimeException(
                    "当前处于蜂窝网络，二维码仅包含局域网地址 (%s)，无法在外网直连。请连接同一 Wi-Fi，或在电脑网关配置公网隧道 / -ddns 后重新扫码，也可点击「手动输入」填写自定义公网域名。".loc(lanLabel)
                )
            )
        }
        val candidates = plan.candidates
        val lanPairClient = this@ApiClient.lanPairClient

        val deviceName = "${Build.MANUFACTURER} ${Build.MODEL}"
        val (ephemKp, ephemPubB64) = E2eeCrypto.generateEphemeralKeyPair()
        val pairReq = PairRequest(
            pairingCode = info.code,
            deviceName = deviceName,
            platform = "android",
            e2eePub = ephemPubB64
        )
        val bodyStr = json.encodeToString(pairReq)
        val expectedGatewayId = GatewayProfileUtils.deriveGatewayId(info.e2eePubKey)

        suspend fun attemptPair(candidate: String): PairAttemptOutcome {
            val candClean = candidate.trim().trimEnd('/')
            val candHost = ConnectionManager.extractHost(candClean)
            val gwPub = info.e2eePubKey?.takeIf { it.isNotBlank() }
            if (E2eeCrypto.isRelayHost(candHost) && gwPub == null) {
                return PairAttemptOutcome.TransportFailed(
                    SecurityException("E2EE public key missing; refusing plaintext pairing over relay host $candHost")
                )
            }
            val useEncryptedPair = gwPub != null && !ConnectionManager.isPrivateOrTailscaleHost(candHost)
            val endpoint = if (useEncryptedPair) "$candClean/api/v1/e2ee/pair" else "$candClean/api/v1/auth/pair"
            return try {
                var activePriv = ephemKp.private
                var activeClientPub = ephemPubB64
                val postBody = if (useEncryptedPair) {
                    val (encKp, encPub, envJson) = E2eeCrypto.encryptPairEnvelope(bodyStr.toByteArray(Charsets.UTF_8), gwPub!!)
                    activePriv = encKp.private
                    activeClientPub = encPub
                    envJson
                } else {
                    bodyStr
                }

                val reqBuilder = Request.Builder()
                    .url(endpoint)
                    .post(postBody.toRequestBody(jsonMediaType))
                val pairCfOrigin = info.cfAccessOrigin
                val pairCfId = CloudflareAccessAuth.sanitizeHeaderValue(info.cfAccessClientId)
                val pairCfSecret = CloudflareAccessAuth.sanitizeHeaderValue(info.cfAccessClientSecret)
                if (pairCfOrigin != null && pairCfId != null && pairCfSecret != null) {
                    reqBuilder.tag(
                        CloudflareAccessOverrideTag::class.java,
                        CloudflareAccessOverrideTag(
                            origin = pairCfOrigin,
                            clientId = pairCfId,
                            clientSecret = pairCfSecret
                        )
                    )
                }
                val request = reqBuilder.build()

                val pairHttpClient = if (ConnectionManager.isPrivateOrTailscaleHost(candHost)) lanPairClient else client
                pairHttpClient.newCall(request).await().use { response ->
                    val rawRespStr = response.body?.string() ?: ""
                    val outerCode = response.code
                    val (effectiveCode, respStr) = if (useEncryptedPair && response.isSuccessful) {
                        E2eeCrypto.decryptPairEnvelope(rawRespStr, activePriv, activeClientPub, gwPub!!)
                    } else {
                        if (!response.isSuccessful) {
                            if (CloudflareAccessAuth.isCloudflareAccessRejection(response, rawRespStr)) {
                                return@use PairAttemptOutcome.TransportFailed(
                                    IOException(
                                        "Cloudflare Access 鉴权未通过（HTTP %d）。请检查 CF-Access-Client-Id 与 Client-Secret 是否正确、未过期，并确认 Access Policy 已放行该 Service Token。".loc(outerCode)
                                    )
                                )
                            }
                            val (isRelayLayer, isGatewayOffline) = RelayPoolResolver.classifyRelayPairingFailure(outerCode, rawRespStr)
                            if (isRelayLayer) {
                                return@use PairAttemptOutcome.RelayRetryable(
                                    isGatewayOffline = isGatewayOffline,
                                    fallbackMessage = extractErrorText(rawRespStr, outerCode)
                                )
                            }
                        }
                        outerCode to rawRespStr
                    }
                    if (effectiveCode !in 200..299) {
                        val errMsg = extractErrorText(respStr, effectiveCode)
                        return@use PairAttemptOutcome.GatewayRejected(errMsg)
                    }
                    val pairResp = json.decodeFromString<PairResponse>(respStr)

                    // Derive E2EE session key in memory without mutating active prefs prematurely
                    // (protects existing gateways if adding a 2nd host).
                    var derivedE2eeKeyB64: String? = null
                    if (!pairResp.e2eeGatewayPub.isNullOrBlank() && !pairResp.e2eeSalt.isNullOrBlank()) {
                        try {
                            val salt = E2eeCrypto.decodeBase64Flexible(pairResp.e2eeSalt)
                            if (salt != null && salt.isNotEmpty()) {
                                val shared = E2eeCrypto.sharedSecret(activePriv, pairResp.e2eeGatewayPub)
                                val devKey = E2eeCrypto.deriveDeviceKey(shared, salt, pairResp.deviceId)
                                derivedE2eeKeyB64 = E2eeCrypto.base64UrlEncode(devKey)
                            }
                        } catch (e: Exception) {
                            Log.w("ApiClient", "Derive E2EE key failed: ${e.message}")
                        }
                    }

                    var lanUrl: String? = info.lanBaseUrl
                    var relayUrl: String? = info.relayBaseUrl
                    var cloudUrl: String? = null
                    val e2eeHosts = mutableListOf<String>()
                    relayUrl?.let { r ->
                        val h = ConnectionManager.extractHost(r)
                        if (h.isNotEmpty()) e2eeHosts.add(h)
                    }

                    if (candHost.isNotEmpty() && !ConnectionManager.isPrivateOrTailscaleHost(candHost)) {
                        cloudUrl = candClean
                        if (candHost.startsWith("r-")) {
                            relayUrl = candClean
                            e2eeHosts.add(candHost)
                        }
                    } else if (info.ssl || !ConnectionManager.isPrivateOrTailscaleHost(ConnectionManager.extractHost(info.host))) {
                        cloudUrl = info.serverBaseUrl
                    }

                    if (pairResp.endpoints != null) {
                        for (ep in pairResp.endpoints) {
                            val epUrl = ep.url.trim().trimEnd('/')
                            val trusted = ConnectionManager.isTrustedEndpoint(epUrl, info, candClean) ||
                                (useEncryptedPair && ConnectionManager.isValidAdvertisedCloudUrl(epUrl, prefs, trustedByE2ee = true))
                            if (!trusted) {
                                continue
                            }
                            when (ep.type.lowercase()) {
                                "lan" -> lanUrl = epUrl
                                "relay" -> {
                                    relayUrl = epUrl
                                    cloudUrl = epUrl
                                    val rHost = ConnectionManager.extractHost(epUrl)
                                    if (rHost.isNotEmpty()) e2eeHosts.add(rHost)
                                }
                                "cloudflare" -> {
                                    if (cloudUrl.isNullOrBlank() || relayUrl.isNullOrBlank()) {
                                        cloudUrl = epUrl
                                    }
                                }
                                "ddns" -> {
                                    if (cloudUrl.isNullOrBlank() && epUrl.startsWith("https://", ignoreCase = true)) {
                                        cloudUrl = epUrl
                                    }
                                }
                                "primary" -> {
                                    val h = ConnectionManager.extractHost(epUrl)
                                    when {
                                        ConnectionManager.isLanHost(h) && lanUrl.isNullOrBlank() -> lanUrl = epUrl
                                        ConnectionManager.isRelayHost(h) && relayUrl.isNullOrBlank() -> relayUrl = epUrl
                                        else -> if (cloudUrl.isNullOrBlank()) cloudUrl = epUrl
                                    }
                                }
                            }
                        }
                    }

                    val dualRelay = pairResp.relayCloudUrl?.trim()?.trimEnd('/')
                    if (!dualRelay.isNullOrBlank() &&
                        !derivedE2eeKeyB64.isNullOrBlank() &&
                        ConnectionManager.isValidAdvertisedCloudUrl(dualRelay, prefs, trustedByE2ee = true)
                    ) {
                        relayUrl = dualRelay
                        cloudUrl = dualRelay
                        val rHost = ConnectionManager.extractHost(dualRelay)
                        if (rHost.isNotEmpty()) e2eeHosts.add(rHost)
                    }

                    // Fallback classify the successful candidate into its slot if still unassigned
                    when {
                        ConnectionManager.isLanHost(candHost) -> {
                            if (lanUrl.isNullOrBlank()) lanUrl = candClean
                        }
                        ConnectionManager.isRelayHost(candHost) -> {
                            if (relayUrl.isNullOrBlank()) relayUrl = candClean
                            if (cloudUrl.isNullOrBlank()) cloudUrl = candClean
                        }
                        else -> {
                            // Public allocated domain (e.g. Cloudflare tunnel) strictly serves as background fallback, NEVER custom!
                            if (cloudUrl.isNullOrBlank()) cloudUrl = candClean
                        }
                    }

                    val plat = pairResp.platform ?: pairResp.os ?: info.platform ?: info.os
                    val resolvedGatewayId = pairResp.gatewayId?.trim()?.takeIf { it.isNotEmpty() }
                        ?: GatewayProfileUtils.deriveGatewayId(pairResp.e2eeGatewayPub ?: info.e2eePubKey)
                    val resolvedGatewayName = pairResp.gatewayName?.trim()?.takeIf { it.isNotEmpty() }

                    val store = GatewayProfileStore.getOrCreate(context, prefs)
                    val hadActiveBefore = store.activeProfile != null && prefs.isPaired()
                    val pairedCustomUrl = if (pairCfOrigin != null) {
                        if (CloudflareAccessAuth.normalizedCustomOrigin(candClean) == pairCfOrigin) candClean else info.serverBaseUrl
                    } else {
                        null
                    }
                    if (pairedCustomUrl != null && cloudUrl.equals(pairedCustomUrl, ignoreCase = true)) {
                        cloudUrl = null
                    }
                    val (profile, _) = store.upsertPairedProfile(
                        gatewayId = resolvedGatewayId,
                        gatewayName = resolvedGatewayName,
                        platform = plat,
                        deviceId = pairResp.deviceId,
                        deviceToken = pairResp.deviceToken,
                        e2eeKeyB64 = derivedE2eeKeyB64,
                        lanUrl = lanUrl,
                        relayUrl = relayUrl,
                        cloudUrl = cloudUrl,
                        customUrl = pairedCustomUrl,
                        activeUrl = candClean,
                        e2eeRequiredHosts = e2eeHosts,
                        cfAccessClientId = pairCfId,
                        cfAccessClientSecret = pairCfSecret
                    )

                    if (hadActiveBefore && store.activeProfileId != profile.id) {
                        GatewaySwitcher.switchTo(
                            profileId = profile.id,
                            showToast = true,
                            force = true
                        )
                    } else {
                        store.setActiveProfileId(profile.id)
                        E2eeCrypto.resetForGatewaySwitch(profile.e2eeRequiredHosts)
                        GatewayVersionGuard.resetForGatewaySwitch()
                        store.runtimeCacheManager()?.switchStorageNamespace(profile.storageNamespace)
                        store.runtimeDocumentCacheManager()?.switchStorageNamespace(profile.storageNamespace)
                        prefs.applyProfile(
                            profile = profile,
                            profileDeviceToken = pairResp.deviceToken,
                            profileDeviceId = pairResp.deviceId,
                            profileE2eeKeyB64 = derivedE2eeKeyB64,
                            profileCfAccessClientId = pairCfId,
                            profileCfAccessClientSecret = pairCfSecret
                        )
                    }

                    prefs.fcmPushToken?.takeIf { it.isNotBlank() }?.let { fcm ->
                        syncPushTokenToAllGateways(fcm)
                    }

                    PairAttemptOutcome.Success(pairResp)
                }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                Log.w("ApiClient", "Failed candidate $candClean: ${e.message}")
                PairAttemptOutcome.TransportFailed(e)
            }
        }

        val triedUrls = HashSet<String>()
        var lastPublicException: Exception? = null
        var lastLanException: Exception? = null
        var sawGatewayOffline = false
        var attemptedPeerDiscovery = false

        fun recordAttemptError(candidateUrl: String, err: Exception) {
            if (ConnectionManager.isPrivateOrTailscaleHost(ConnectionManager.extractHost(candidateUrl))) {
                lastLanException = err
            } else {
                lastPublicException = err
            }
        }

        suspend fun tryPeerDiscovery(failedUrl: String, allowSameNodeRetry: Boolean): PairAttemptOutcome? {
            if (attemptedPeerDiscovery || !RelayPoolResolver.isOfficialOrPoolHost(failedUrl)) {
                return null
            }
            attemptedPeerDiscovery = true
            val peerUrl = connectionManager?.discoverPeerRelayForPairing(
                failedUrl = failedUrl,
                expectedGatewayId = expectedGatewayId
            )
            if (!peerUrl.isNullOrBlank()) {
                val peerKey = peerUrl.trim().trimEnd('/').lowercase()
                if (triedUrls.add(peerKey)) {
                    return attemptPair(peerUrl)
                }
            } else if (allowSameNodeRetry) {
                // Gateway may still be completing its initial 1-2s WSS handshake on this node.
                delay(1200L)
                return attemptPair(failedUrl)
            }
            return null
        }

        for (candidate in candidates) {
            val candKey = candidate.trim().trimEnd('/').lowercase()
            if (!triedUrls.add(candKey)) continue

            when (val outcome = attemptPair(candidate)) {
                is PairAttemptOutcome.Success -> return@withContext Result.success(outcome.response)
                is PairAttemptOutcome.GatewayRejected -> {
                    return@withContext Result.failure(RuntimeException("配对响应失败: %s".loc(outcome.message)))
                }
                is PairAttemptOutcome.RelayRetryable -> {
                    if (outcome.isGatewayOffline) sawGatewayOffline = true
                    recordAttemptError(candidate, RuntimeException("配对响应失败: %s".loc(outcome.fallbackMessage)))
                    when (val peerOutcome = tryPeerDiscovery(candidate, allowSameNodeRetry = true)) {
                        is PairAttemptOutcome.Success -> return@withContext Result.success(peerOutcome.response)
                        is PairAttemptOutcome.GatewayRejected -> {
                            return@withContext Result.failure(RuntimeException("配对响应失败: %s".loc(peerOutcome.message)))
                        }
                        is PairAttemptOutcome.RelayRetryable -> {
                            if (peerOutcome.isGatewayOffline) sawGatewayOffline = true
                            recordAttemptError(candidate, RuntimeException("配对响应失败: %s".loc(peerOutcome.fallbackMessage)))
                        }
                        is PairAttemptOutcome.TransportFailed -> recordAttemptError(candidate, peerOutcome.error)
                        null -> {}
                    }
                }
                is PairAttemptOutcome.TransportFailed -> {
                    recordAttemptError(candidate, outcome.error)
                    when (val peerOutcome = tryPeerDiscovery(candidate, allowSameNodeRetry = false)) {
                        is PairAttemptOutcome.Success -> return@withContext Result.success(peerOutcome.response)
                        is PairAttemptOutcome.GatewayRejected -> {
                            return@withContext Result.failure(RuntimeException("配对响应失败: %s".loc(peerOutcome.message)))
                        }
                        is PairAttemptOutcome.RelayRetryable -> {
                            if (peerOutcome.isGatewayOffline) sawGatewayOffline = true
                            recordAttemptError(candidate, RuntimeException("配对响应失败: %s".loc(peerOutcome.fallbackMessage)))
                        }
                        is PairAttemptOutcome.TransportFailed -> recordAttemptError(candidate, peerOutcome.error)
                        null -> {}
                    }
                }
            }
        }

        if (sawGatewayOffline) {
            return@withContext Result.failure(
                RuntimeException("电脑端网关暂未连接至中继节点（gateway_offline），请确认电脑上 mgy 已显示中继就绪并重新执行 mgy pair 扫码".loc)
            )
        }
        Result.failure(lastPublicException ?: lastLanException ?: RuntimeException("所有候选地址配对均超时或失败".loc))
    }

    sealed class ConversationsFetchResult {
        data class NotModified(val etag: String?, val archivedCount: Int?) : ConversationsFetchResult()
        data class Loaded(
            val items: List<ConversationItem>,
            val etag: String?,
            val archivedCount: Int?
        ) : ConversationsFetchResult()
    }

    data class ArchivedConversationsPage(
        val items: List<ConversationItem>,
        val total: Int,
        val offset: Int,
        val limit: Int,
        val hasMore: Boolean,
        val nextOffset: Int
    )

    /**
     * Conditional conversation-list fetch supporting ETag / 304 Not Modified,
     * X-Exclude-Archived, and partial-node warnings (`X-Hub-Partial-Nodes` / `X-MGY-Partial-Nodes`).
     */
    suspend fun fetchConversationsConditional(
        ifNoneMatch: String? = null,
        excludeArchived: Boolean = true
    ): Result<ConditionalConversationsResult> = withContext(Dispatchers.IO) {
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
                val resp = json.decodeFromString<GetAllCascadeTrajectoriesResponse>(bodyStr)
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

    class ArchivedEndpointUnsupportedException : RuntimeException("archived endpoint unsupported (HTTP 404)")

    /**
     * Fetch paginated archived conversations on demand via GET /gateway/conversations/archived.
     */
    suspend fun fetchArchivedConversations(
        limit: Int = 50,
        offset: Int = 0,
        query: String = "",
        sort: String = "activity"
    ): Result<ArchivedConversationsPage> = withContext(Dispatchers.IO) {
        val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
        val clampedLimit = limit.coerceIn(1, 200)
        val clampedOffset = offset.coerceAtLeast(0)
        val qEncoded = java.net.URLEncoder.encode(query.trim(), "UTF-8")
        val sortParam = if (sort == "created") "created" else "activity"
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
                val pageResp = json.decodeFromString<ArchivedConversationsPageResponse>(bodyStr)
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
    suspend fun fetchConversations(): Result<List<ConversationItem>> =
        fetchConversationsConditional(ifNoneMatch = null, excludeArchived = true).map { it.items }

    /**
     * Fetch Cockpit Quota status
     */
    suspend fun fetchCockpitQuotas(): Result<CockpitQuotaResponse> = withContext(Dispatchers.IO) {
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
    suspend fun fetchTokenHistory(force: Boolean = false): Result<TokenHistoryResponse> = withContext(Dispatchers.IO) {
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
    suspend fun refreshCockpitQuotas(lazy: Boolean = false): Result<CockpitQuotaResponse> = withContext(Dispatchers.IO) {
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
    suspend fun switchCockpitAccount(accountId: String): Result<Unit> = withContext(Dispatchers.IO) {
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
    suspend fun claimBankedQuotaReset(
        resetId: String,
        requestId: String
    ): Result<CockpitQuotaResponse> = withContext(Dispatchers.IO) {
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

    suspend fun fetchAutoSwitchConfig(): Result<AutoSwitchResponse> = withContext(Dispatchers.IO) {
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

    suspend fun updateAutoSwitchConfig(patch: JsonObject): Result<AutoSwitchResponse> = withContext(Dispatchers.IO) {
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

    /**
     * Fetch workspace projects from gateway
     */
    suspend fun fetchProjects(): Result<List<ProjectItem>> = withContext(Dispatchers.IO) {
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
    suspend fun fetchArchivedProjects(): Result<List<ProjectItem>> = withContext(Dispatchers.IO) {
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
    suspend fun setProjectArchived(projectId: String, archived: Boolean): Result<Unit> = withContext(Dispatchers.IO) {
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
    suspend fun updateProjectAlias(path: String, alias: String): Result<Unit> = withContext(Dispatchers.IO) {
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
    suspend fun createCascade(
        workspaceUri: String,
        prompt: String,
        model: String? = null,
        projectId: String? = null,
        cloud: Boolean = false,
        backend: String? = null
    ): Result<String> = withContext(Dispatchers.IO) {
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
    suspend fun deleteConversation(cascadeId: String): Result<Unit> = withContext(Dispatchers.IO) {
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
    suspend fun renameConversation(cascadeId: String, newTitle: String): Result<Unit> = withContext(Dispatchers.IO) {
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
    suspend fun setConversationPinned(cascadeId: String, pinned: Boolean): Result<Unit> = withContext(Dispatchers.IO) {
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

    private fun formatUpstreamUnavailableError(response: okhttp3.Response): String? {
        if (response.code == 530) {
            val snippet = try {
                response.peekBody(512).string()
            } catch (_: Exception) {
                ""
            }
            return formatCloudflareTunnelOfflineError(530, snippet)
        }
        if (response.code != 503) return null
        val mgyErr = response.header("X-Mgy-Error")?.trim()?.lowercase()
        val bodyStr = try {
            response.peekBody(1024).string()
        } catch (_: Exception) {
            ""
        }
        var code: String? = null
        var reason: String? = null
        var canLaunch = false
        var launchTarget: String? = null
        var hint = bodyStr.lowercase()
        if (bodyStr.isNotBlank()) {
            try {
                val obj = json.parseToJsonElement(bodyStr).jsonObject
                code = obj["code"]?.jsonPrimitive?.contentOrNull?.trim()?.lowercase()
                reason = obj["reason"]?.jsonPrimitive?.contentOrNull?.trim()?.lowercase()
                canLaunch = obj["can_launch_upstream"]?.jsonPrimitive?.booleanOrNull == true
                launchTarget = obj["launch_target"]?.jsonPrimitive?.contentOrNull?.trim()?.lowercase()
                val errPart = obj["error"]?.jsonPrimitive?.contentOrNull.orEmpty()
                val msgPart = obj["message"]?.jsonPrimitive?.contentOrNull.orEmpty()
                hint = "$errPart $msgPart".lowercase()
            } catch (_: Exception) {
            }
        }
        val matched = mgyErr == "upstream_not_connected" ||
            code == "upstream_not_connected" ||
            hint.contains("antigravity upstream not connected") ||
            hint.contains("language_server is not connected") ||
            hint.contains("language_server not connected") ||
            hint.contains("upstream not connected")
        if (!matched) return null
        val formatted = when (reason) {
            "ls_access_denied" -> "检测到电脑端 Antigravity 权限隔离（如管理员权限启动），请以相同权限运行 mgy 或用普通权限重启 Antigravity 后重试".loc
            "ls_not_ready" -> "已检测到电脑端 Antigravity，正在等待服务就绪（请确认已登录并进入主界面），请稍后重试".loc
            "cli_missing_csrf" -> "检测到手动启动的 agy 缺少 --csrf_token，请改用 mgy -cli 或在 .env 中配置 MGY_AUTO_START_CLI=1".loc
            else -> "电脑端 Antigravity 未打开或尚未连接，请先在电脑上启动 Antigravity 后重试".loc
        }
        ErrorDiagnostics.recordUpstreamLaunchHint(
            message = formatted,
            reason = reason,
            canLaunch = canLaunch,
            target = launchTarget
        )
        return formatted
    }

    private fun formatHttpError(response: okhttp3.Response, actionLabel: String? = null): String {
        return formatUpstreamUnavailableError(response)
            ?: ErrorDiagnostics.formatHttpResponseError(response, actionLabel)
    }

    private fun formatCockpitSwitchError(response: okhttp3.Response): String {
        return formatUpstreamUnavailableError(response)
            ?: ErrorDiagnostics.formatCockpitSwitchError(response)
    }

    internal fun buildHttpFailureException(response: okhttp3.Response, actionLabel: String? = null): RuntimeException {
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
    suspend fun runLinkDiagnosticProbe(): List<DiagnosticHopResult> = withContext(Dispatchers.IO) {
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
    suspend fun probeUpstreamLaunchCapability(): UpstreamLaunchCapability = withContext(Dispatchers.IO) {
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
                    return@withContext UpstreamLaunchCapability(canLaunch = false, alreadyConnected = true)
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
    suspend fun launchUpstreamAndWait(
        targetHint: String?,
        onStatusUpdate: (String) -> Unit
    ): UpstreamLaunchOutcome = withContext(Dispatchers.IO) {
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

        val launchClient = this@ApiClient.launchClient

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
     * Fetch paginated messages for a cascade session
     */
    /**
     * Fetches recent sanitized gateway logs from GET /gateway/diagnostics/logs for one-tap field diagnostics.
     */
    suspend fun fetchGatewayDiagnosticLogs(lines: Int = 120): GatewayDiagnosticLogsResult = withContext(Dispatchers.IO) {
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
    suspend fun uploadClientDiagnosticReports(reports: List<ClientDiagnosticReport>): Boolean = withContext(Dispatchers.IO) {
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

    suspend fun fetchMessages(
        cascadeId: String,
        limit: Int = 15,
        offset: Int? = null,
        fromOffset: Int? = null,
        afterOffset: Int? = null,
        knownEpoch: String? = null
    ): Result<StreamUpdatePayload> = withContext(Dispatchers.IO) {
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
    suspend fun sendMessage(
        cascadeId: String,
        text: String,
        model: String? = null,
        images: List<Pair<ByteArray, String>> = emptyList(),
        deliveryStrategy: Int? = null,
        clientMessageId: String? = null,
        supersedesClientMessageId: String? = null,
        supersedesMessageId: String? = null,
        attachmentIds: List<String> = emptyList(),
        mediaAttachmentIds: List<String> = emptyList(),
        /** 有序斜杠命令名列表（如 ["teamwork", "goal"]）。网关会补全权威定义；命令条目按序排在文本条目之前。 */
        slashCommands: List<String> = emptyList(),
        contextItems: List<ContextMentionItem> = emptyList(),
        draftScopeKey: String? = null,
        useCloudDraft: Boolean = false,
        draftRev: Long? = null
    ): Result<Unit> = withContext(Dispatchers.IO) {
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
            putJsonArray("items") {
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
                // 带命令时文本前补一个空格，让服务端生成的显示文本是 "/cmd1 /cmd2 内容"；只有命令没有文本时不带文本条目
                if (cleanSlashes.isEmpty() || text.isNotEmpty()) {
                    addJsonObject {
                        put("text", if (cleanSlashes.isEmpty()) text else " $text")
                    }
                }
            }
            put("text", text)
            if (images.isNotEmpty()) {
                // Only media[] is stored by language_server (and read by the model); sending the
                // legacy images[] copy as well would double the upload.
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

    data class QueueModeState(
        val deliveryStrategy: String,
        val enabled: Boolean,
        val supportsDeliveryStrategy: Boolean = true
    )

    class DeliveryStrategyUnsupportedException(message: String = "deliveryStrategy_unsupported") :
        UnsupportedOperationException(message)

    suspend fun fetchQueueModeState(): Result<QueueModeState> = withContext(Dispatchers.IO) {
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

    suspend fun setMessageDeliveryStrategy(strategy: String): Result<QueueModeState> = withContext(Dispatchers.IO) {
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

    suspend fun fetchManagedQueueEnabled(): Result<Boolean> =
        fetchQueueModeState().map { it.enabled }

    suspend fun setManagedQueueEnabled(enabled: Boolean): Result<Boolean> = withContext(Dispatchers.IO) {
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

    internal fun buildMediaDownloadRequest(url: HttpUrl): Request {
        return if (isConfiguredGatewayOrigin(url, prefs)) {
            buildAuthorizedRequest(url.toString()).get().build()
        } else {
            Request.Builder().url(url).get().build()
        }
    }

    suspend fun downloadMediaToCache(
        source: String,
        cacheManager: CacheManager,
        extHint: String? = null
    ): Result<File> = withContext(Dispatchers.IO) {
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
        val attachmentId = Regex("/api/v1/attachments/([^/?#]+)").find(clean)?.groupValues?.getOrNull(1)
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

    suspend fun setQueueMode(cascadeId: String, mode: String): Result<String> = withContext(Dispatchers.IO) {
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

    data class ManagedQueueDispatchResult(
        val ok: Boolean = false,
        val found: Boolean = false,
        val dispatchedCount: Int = 0,
        val mergedText: String? = null,
        val clientMessageId: String? = null
    )

    /**
     * Instant non-blocking dispatch of managed queued messages ("all" merged or a single "item").
     * Returns Result.success(null) on HTTP 404 (not held in gateway managed queue, e.g. upstream-native item).
     */
    suspend fun dispatchManagedQueue(
        cascadeId: String,
        scope: String,
        itemId: String? = null,
        clientMessageId: String? = null,
        dispatchClientMessageId: String? = null
    ): Result<ManagedQueueDispatchResult?> = withContext(Dispatchers.IO) {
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
    suspend fun deleteAgentMessage(
        cascadeId: String,
        messageId: String,
        supersedesClientMessageId: String? = null
    ): Result<Unit> = withContext(Dispatchers.IO) {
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
    suspend fun cancelInvocation(cascadeId: String, killBackgroundTasks: Boolean? = null): Result<Unit> = withContext(Dispatchers.IO) {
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
    suspend fun stopSubagent(conversationId: String): Result<Unit> = withContext(Dispatchers.IO) {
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
    suspend fun stopTask(cascadeId: String, taskId: String, stepIndex: Int = 0): Result<Unit> = withContext(Dispatchers.IO) {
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

    /**
     * Submit user interaction response (e.g. command approval, permission, ask_question)
     */
    suspend fun submitInteraction(
        cascadeId: String,
        trajectoryId: String = "",
        stepIndex: Int = 0,
        type: String = "",
        optionId: String? = null,
        scope: Int = 1,
        allow: Boolean = true,
        writeInResponse: String = "",
        skipped: Boolean = false,
        target: String? = null,
        questionResponses: List<QuestionResponse>? = null,
        expectedStepIndex: Int? = null,
        source: String? = null
    ): Result<Unit> = withContext(Dispatchers.IO) {
        val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
        val url = "$baseUrl/gateway/cascade/interaction"

        val reqObj = InteractionSubmitRequest(
            cascadeId = cascadeId,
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
    suspend fun proceedArtifact(
        cascadeId: String,
        artifactUri: String,
        model: String? = null
    ): Result<Unit> = withContext(Dispatchers.IO) {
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
    suspend fun fetchFileContent(uri: String, cascadeId: String? = null): Result<FileContentResponse> = withContext(Dispatchers.IO) {
        val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
        val unescapedUri = try { URLDecoder.decode(uri, "UTF-8") } catch (_: Exception) { uri }
        val encodedUri = URLEncoder.encode(unescapedUri, "UTF-8")
        val cidParam = cascadeId?.let { "&cascade_id=${URLEncoder.encode(it, "UTF-8")}" } ?: ""
        val url = "$baseUrl/api/v1/files/content?uri=$encodedUri$cidParam"
        val fileLabel = unescapedUri.substringBefore('#').substringBefore('?').substringAfterLast('/').ifBlank { unescapedUri }.take(80)
        val startedMs = android.os.SystemClock.elapsedRealtime()

        try {
            val req = buildAuthorizedRequest(url).get().build()
            client.newCall(req).await().use { response ->
                val elapsedMs = android.os.SystemClock.elapsedRealtime() - startedMs
                if (!response.isSuccessful) {
                    val errText = formatHttpError(response, "获取文件失败".loc)
                    DiagnosticLogStore.record(
                        "File",
                        "fetchFileContent HTTP ${response.code} file=$fileLabel ms=$elapsedMs: $errText",
                        level = "ERROR"
                    )
                    return@withContext Result.failure(RuntimeException(errText))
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

    suspend fun fetchWeChatChatArchive(uri: String, cascadeId: String? = null): Result<WeChatChatArchive> = withContext(Dispatchers.IO) {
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

    fun buildZipEntryUrl(uri: String, entry: String, cascadeId: String? = null, thumb: Boolean = false): String {
        val baseUrl = currentBaseUrl?.trimEnd('/') ?: return ""
        val cleanUri = normalizeUriForGateway(uri)
        val encodedUri = URLEncoder.encode(cleanUri, "UTF-8")
        val encodedEntry = URLEncoder.encode(entry, "UTF-8")
        val cidParam = cascadeId?.takeIf { it.isNotBlank() }?.let { "&cascade_id=${URLEncoder.encode(it, "UTF-8")}" } ?: ""
        val thumbParam = if (thumb) "&thumb=1" else ""
        return "$baseUrl/api/v1/files/zip-entry?uri=$encodedUri&entry=$encodedEntry$cidParam$thumbParam"
    }

    private fun normalizeUriForGateway(raw: String): String {
        var clean = raw.trim()
        if (clean.startsWith("MEDIA:", ignoreCase = true)) {
            clean = clean.substring(6).trim()
        }
        clean = stripFileSchemeForGateway(clean)
        clean = clean.trim('`', '"', '\'', '(', ')', '[', ']', '<', '>')
        return try { URLDecoder.decode(clean, "UTF-8") } catch (_: Exception) { clean }
    }

    /**
     * Report session focus to gateway immediately on tap (0ms latency, fire-and-forget).
     * Synchronizes Mac desktop / hardware cascading cursor state.
     */
    fun notifySessionFocus(cascadeId: String) {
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
    suspend fun markConversationAsRead(cascadeId: String, customViewTime: Long? = null) = withContext(Dispatchers.IO) {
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
    fun resolveMediaURL(raw: String, cascadeId: String? = null): String {
        val baseUrl = currentBaseUrl?.trimEnd('/') ?: ""
        return buildMediaRawUrl(baseUrl = baseUrl, raw = raw, cascadeId = cascadeId)
    }

    data class DownloadedFileResult(
        val file: java.io.File,
        val etag: String?,
        val notModified: Boolean = false
    )

    class HttpStatusException(val statusCode: Int, message: String) : RuntimeException(message)

    suspend fun downloadFile(
        uri: String,
        targetFile: java.io.File,
        cascadeId: String? = null,
        onProgress: ((progress: Float, written: Long, total: Long) -> Unit)? = null
    ): Result<java.io.File> = downloadFileConditional(
        uri = uri,
        targetFile = targetFile,
        cascadeId = cascadeId,
        ifNoneMatch = null,
        onProgress = onProgress
    ).map { it.file }

    suspend fun downloadFileConditional(
        uri: String,
        targetFile: java.io.File,
        cascadeId: String? = null,
        ifNoneMatch: String? = null,
        onProgress: ((progress: Float, written: Long, total: Long) -> Unit)? = null
    ): Result<DownloadedFileResult> = withContext(Dispatchers.IO) {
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
                }
                .build()

            val call = client.newCall(request)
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
            val dlElapsedMs = android.os.SystemClock.elapsedRealtime() - dlStartedMs
            DiagnosticLogStore.recordError("File", "downloadFile failed file=$dlFileLabel ms=$dlElapsedMs", e)
            Result.failure(e)
        }
    }

    /**
     * Unpairs this device from the gateway and cleans up server-side state.
     */
    suspend fun unpair(): Result<Unit> = withContext(Dispatchers.IO) {
        val baseUrl = currentBaseUrl?.trim()?.trimEnd('/')
        val token = prefs.deviceToken
        if (baseUrl.isNullOrBlank() || token.isNullOrBlank()) {
            return@withContext Result.success(Unit)
        }

        try {
            val endpoint = "$baseUrl/api/v1/auth/unpair"
            val body = "{}".toRequestBody(jsonMediaType)
            val request = buildAuthorizedRequest(endpoint)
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
    suspend fun getRevertPreview(cascadeId: String, stepIndex: Int): Result<RevertPreviewResponse> = withContext(Dispatchers.IO) {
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
    suspend fun executeRevert(cascadeId: String, stepIndex: Int, conversationOnly: Boolean = false): Result<Unit> = withContext(Dispatchers.IO) {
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
    private suspend fun postGatewayJson(path: String, payload: String, failurePrefix: String): Result<String> =
        withContext(Dispatchers.IO) {
            val baseUrl = currentBaseUrl?.trim()?.trimEnd('/')
                ?: return@withContext Result.failure(IllegalStateException("网关地址未配置".loc))
            try {
                val request = buildAuthorizedRequest("$baseUrl$path")
                    .post(payload.toRequestBody(jsonMediaType))
                    .build()
                client.newCall(request).await().use { response ->
                    val body = response.body?.string().orEmpty()
                    if (!response.isSuccessful) {
                        val msg = runCatching {
                            json.parseToJsonElement(body).jsonObject["error"]?.jsonPrimitive?.contentOrNull
                                ?: json.parseToJsonElement(body).jsonObject["message"]?.jsonPrimitive?.contentOrNull
                        }.getOrNull() ?: body.ifBlank { "HTTP ${response.code}" }
                        return@withContext Result.failure(RuntimeException("$failurePrefix: $msg"))
                    }
                    Result.success(body)
                }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                Result.failure(e)
            }
        }

    @Volatile
    private var lastCompatRefreshAt = 0L

    fun resetCompatRefreshThrottle() {
        lastCompatRefreshAt = 0L
    }

    /**
     * 刷新网关的升级自检结果（GET /gateway/status 的 compat / cloud_conversations 字段）。
     * 仅在收到 HTTP 200 且上游已连接时进入 30 秒冷却；失败或上游未连接时不节流以便尽快重试。
     */
    suspend fun refreshGatewayCompat(force: Boolean = false): Result<GatewayCompat> = withContext(Dispatchers.IO) {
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
                        val store = GatewayProfileStore.sharedOrNull()
                        val activeId = store?.activeProfileId
                        if (store != null && activeId != null && (reqProfileId == null || activeId == reqProfileId)) {
                            store.backfillGatewayMetadata(activeId, gwId, gwName, plat)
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
    suspend fun getSlashCommands(
        refresh: Boolean = false,
        cascadeId: String? = null,
        workspaceUri: String? = null,
        projectId: String? = null
    ): Result<List<SlashCommandOption>> {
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
    suspend fun getModels(refresh: Boolean = false): Result<ModelsResponse> =
        postGatewayJson(
            if (refresh) "/gateway/models?refresh=1" else "/gateway/models",
            "{}",
            "获取模型列表失败".loc
        ).mapCatching { json.decodeFromString<ModelsResponse>(it) }

    /** 本会话累计改动（正向 diff）。fromStepIndex 非空时只取该步骤起的改动；支持 summaryOnly 与分页参数。 */
    suspend fun getCascadeChanges(
        cascadeId: String,
        fromStepIndex: Int? = null,
        summaryOnly: Boolean? = null,
        offset: Int? = null,
        limit: Int? = null
    ): Result<CascadeChangesResponse> =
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
    suspend fun getChapterTitles(
        cascadeId: String,
        ranges: List<CascadeStepRange>
    ): Result<List<CascadeChapterTitleItem>> =
        postGatewayJson(
            "/gateway/cascade/chapters",
            json.encodeToString(CascadeChaptersRequest(cascadeId = cascadeId, ranges = ranges)),
            "获取章节标题失败".loc
        ).mapCatching { json.decodeFromString<CascadeChaptersResponse>(it).chapters }

    suspend fun getGitStatus(cascadeId: String): Result<GitStatusResponse> =
        postGatewayJson(
            "/gateway/git/status",
            json.encodeToString(GitCascadeRequest(cascadeId = cascadeId)),
            "获取 Git 状态失败".loc
        ).mapCatching { json.decodeFromString<GitStatusResponse>(it) }

    suspend fun getGitStatusByWorkspace(workspaceUri: String): Result<GitStatusResponse> =
        postGatewayJson(
            "/gateway/git/status",
            json.encodeToString(GitCascadeRequest(cascadeId = "", workspaceUri = workspaceUri)),
            "获取 Git 状态失败".loc
        ).mapCatching { json.decodeFromString<GitStatusResponse>(it) }

    suspend fun gitCommit(
        cascadeId: String,
        message: String,
        paths: List<String>,
        push: Boolean
    ): Result<GitCommitResponse> =
        postGatewayJson(
            "/gateway/git/commit",
            json.encodeToString(GitCommitRequest(cascadeId = cascadeId, message = message, paths = paths, push = push)),
            "提交失败".loc
        ).mapCatching { json.decodeFromString<GitCommitResponse>(it) }

    suspend fun gitPush(cascadeId: String): Result<GitCommitResponse> =
        postGatewayJson(
            "/gateway/git/push",
            json.encodeToString(GitCascadeRequest(cascadeId = cascadeId)),
            "推送失败".loc
        ).mapCatching { json.decodeFromString<GitCommitResponse>(it) }

    /** 会话内容全文搜索（language_server SearchConversations，经网关透传）。 */
    suspend fun searchConversations(query: String): Result<List<ConversationSearchResult>> =
        postGatewayJson(
            "/api/exa.language_server_pb.LanguageServerService/SearchConversations",
            buildJsonObject { put("query", query) }.toString(),
            "搜索失败".loc
        ).mapCatching { json.decodeFromString<ConversationSearchResponse>(it).results }

    /** 导出会话为 Markdown（language_server ConvertTrajectoryToMarkdown，经网关透传）。 */
    suspend fun exportConversationMarkdown(cascadeId: String): Result<String> =
        postGatewayJson(
            "/api/exa.language_server_pb.LanguageServerService/ConvertTrajectoryToMarkdown",
            buildJsonObject { put("conversationId", cascadeId) }.toString(),
            "导出失败".loc
        ).mapCatching { json.decodeFromString<MarkdownExportResponse>(it).markdown }

    /** 获取当前挂载的所有 MCP 服务状态及工具清单（language_server GetMcpServerStates，经网关透传）。 */
    suspend fun fetchMcpServerStates(): Result<List<McpServerState>> =
        postGatewayJson(
            "/api/exa.language_server_pb.LanguageServerService/GetMcpServerStates",
            "{}",
            "获取 MCP 服务状态失败".loc
        ).mapCatching { json.decodeFromString<GetMcpServerStatesResponse>(it).states ?: emptyList() }

    /** 获取当前挂载的所有技能清单（language_server GetAllSkills，经网关透传）。 */
    suspend fun fetchAllSkills(): Result<List<SkillInfo>> =
        postGatewayJson(
            "/api/exa.language_server_pb.LanguageServerService/GetAllSkills",
            "{}",
            "获取技能清单失败".loc
        ).mapCatching { json.decodeFromString<GetAllSkillsResponse>(it).skills ?: emptyList() }

    // endregion

    @kotlinx.serialization.Serializable
    data class AlertPreferencesPayload(
        @kotlinx.serialization.SerialName("task_completion") val taskCompletion: Boolean = true,
        @kotlinx.serialization.SerialName("task_stall") val taskStall: Boolean = true,
        @kotlinx.serialization.SerialName("cache_miss") val cacheMiss: Boolean = true,
        @kotlinx.serialization.SerialName("cache_miss_mode") val cacheMissMode: String = "shadow",
        @kotlinx.serialization.SerialName("quota_low") val quotaLow: Boolean = true,
        @kotlinx.serialization.SerialName("quota_bonus_reset") val quotaBonusReset: Boolean = true,
        @kotlinx.serialization.SerialName("quota_anomaly") val quotaAnomaly: Boolean = true,
        @kotlinx.serialization.SerialName("stall_minutes") val stallMinutes: Int = 8,
        @kotlinx.serialization.SerialName("desktop_active_mute") val desktopActiveMute: Boolean = false,
        @kotlinx.serialization.SerialName("desktop_idle_seconds") val desktopIdleSeconds: Int = 60,
        @kotlinx.serialization.SerialName("desktop_active_mute_approvals") val desktopActiveMuteApprovals: Boolean = false,
        @kotlinx.serialization.SerialName("desktop_approval_delay_seconds") val desktopApprovalDelaySeconds: Int = 30,
        @kotlinx.serialization.SerialName("desktop_presence_supported") val desktopPresenceSupported: Boolean? = null,
        @kotlinx.serialization.SerialName("desktop_foreground_supported") val desktopForegroundSupported: Boolean? = null,
        @kotlinx.serialization.SerialName("mute_app_push_when_external_active") val muteAppPushWhenExternalActive: Boolean = false,
        @kotlinx.serialization.Transient val supportsDesktopActiveMute: Boolean = false,
        @kotlinx.serialization.Transient val supportsDesktopApprovalDelay: Boolean = false,
        @kotlinx.serialization.Transient val supportsMuteAppPushWhenExternalActive: Boolean = false
    ) {
        companion object {
            internal fun decodeFromJson(bodyStr: String, json: Json = JsonConfig.instance): AlertPreferencesPayload {
                val obj = json.parseToJsonElement(bodyStr).jsonObject
                val base = json.decodeFromJsonElement<AlertPreferencesPayload>(obj)
                val hasMute = "desktop_active_mute" in obj
                val hasDelay = "desktop_approval_delay_seconds" in obj
                val hasExternalMute = "mute_app_push_when_external_active" in obj
                return base.copy(
                    supportsDesktopActiveMute = hasMute,
                    supportsDesktopApprovalDelay = hasDelay,
                    supportsMuteAppPushWhenExternalActive = hasExternalMute,
                    desktopPresenceSupported = base.desktopPresenceSupported ?: hasMute,
                    desktopForegroundSupported = base.desktopForegroundSupported ?: hasDelay
                )
            }
        }

        val isCacheMissLive: Boolean
            get() = cacheMissMode.equals("live", ignoreCase = true)

        val isDesktopPresenceSupported: Boolean
            get() = desktopPresenceSupported ?: supportsDesktopActiveMute

        val isDesktopForegroundSupported: Boolean
            get() = desktopForegroundSupported ?: supportsDesktopApprovalDelay

        val visibleTotalCount: Int
            get() = if (isCacheMissLive) 6 else 5

        val enabledCount: Int
            get() = buildList {
                add(taskCompletion)
                add(taskStall)
                if (isCacheMissLive) add(cacheMiss)
                add(quotaLow)
                add(quotaBonusReset)
                add(quotaAnomaly)
            }.count { it }

        fun withUpdated(key: String, value: Boolean): AlertPreferencesPayload = when (key) {
            "task_completion" -> copy(taskCompletion = value)
            "task_stall" -> copy(taskStall = value)
            "cache_miss" -> copy(cacheMiss = value)
            "quota_low" -> copy(quotaLow = value)
            "quota_bonus_reset" -> copy(quotaBonusReset = value)
            "quota_anomaly" -> copy(quotaAnomaly = value)
            "desktop_active_mute" -> copy(desktopActiveMute = value)
            "desktop_active_mute_approvals" -> copy(desktopActiveMuteApprovals = value)
            "mute_app_push_when_external_active" -> copy(muteAppPushWhenExternalActive = value)
            else -> this
        }

        fun withUpdatedInt(key: String, value: Int): AlertPreferencesPayload = when (key) {
            "desktop_idle_seconds" -> copy(desktopIdleSeconds = value)
            "desktop_approval_delay_seconds" -> copy(desktopApprovalDelaySeconds = value)
            else -> this
        }

        fun withUpdatedDesktopApprovalStrategy(muteApprovals: Boolean, delaySeconds: Int?): AlertPreferencesPayload =
            copy(
                desktopActiveMuteApprovals = muteApprovals,
                desktopApprovalDelaySeconds = delaySeconds ?: desktopApprovalDelaySeconds
            )
    }

    suspend fun fetchAlertPreferences(): Result<AlertPreferencesPayload> = withContext(Dispatchers.IO) {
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

    suspend fun updateAlertPreference(key: String, value: Boolean): Result<AlertPreferencesPayload> =
        updateAlertPreferences(mapOf(key to JsonPrimitive(value)))

    suspend fun updateAlertPreference(key: String, value: Int): Result<AlertPreferencesPayload> =
        updateAlertPreferences(mapOf(key to JsonPrimitive(value)))

    suspend fun updateAlertPreferences(fields: Map<String, JsonPrimitive>): Result<AlertPreferencesPayload> = withContext(Dispatchers.IO) {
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

    suspend fun fetchAIAssistStatus(): Result<AIAssistStatusPayload> = withContext(Dispatchers.IO) {
        val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
        val url = "$baseUrl/gateway/ai-assist/prefs"
        try {
            val req = buildAuthorizedRequest(url)
                .header("X-MGY-AI-Assist-Capabilities", "translation-providers-v1")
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

    internal fun extractGatewayErrorMessage(bodyStr: String, statusCode: Int): String {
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

    suspend fun patchAIAssistPrefs(patch: JsonObject): Result<AIAssistStatusPayload> = withContext(Dispatchers.IO) {
        val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
        val url = "$baseUrl/gateway/ai-assist/prefs"
        try {
            val req = buildAuthorizedRequest(url)
                .header("X-MGY-AI-Assist-Capabilities", "translation-providers-v1")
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

    suspend fun fetchAIAssistRemoteModels(
        engineMode: String,
        customBaseUrl: String,
        customApiKey: String?
    ): Result<AIAssistModelsResponse> = withContext(Dispatchers.IO) {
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
                .header("X-MGY-AI-Assist-Capabilities", "translation-providers-v1")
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

    suspend fun translateStepDetails(
        items: List<AIAssistTranslateItem>,
        targetLang: String,
        force: Boolean = false
    ): Result<AIAssistTranslateResponse> = withContext(Dispatchers.IO) {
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

    data class GatewayStatusMeta(
        val gatewayId: String? = null,
        val gatewayName: String? = null,
        val platform: String? = null
    )

    private fun currentPushLangCode(): String = DeviceTitleTargetLanguage.current().bcp47Tag

    internal fun buildContextRequest(url: String, context: GatewayRequestContext): Request.Builder {
        val builder = Request.Builder()
            .url(url)
            .header("Accept-Language", DeviceTitleTargetLanguage.current().bcp47Tag)
            .tag(E2eeContextTag::class.java, E2eeContextTag(context))
        context.deviceToken?.trim()?.takeIf { it.isNotEmpty() }?.let { tok ->
            builder.header("Authorization", "Bearer $tok")
            builder.header("x-device-token", tok)
        }
        return builder
    }

    private fun isAvoidLanNow(): Boolean =
        connectionManager?.let { !it.isDirectWifi } ?: false

    internal fun candidateUrlsFor(context: GatewayRequestContext): List<String> =
        context.candidateUrls(
            isCellular = isAvoidLanNow(),
            allowVpnLan = connectionManager?.isVpnActive == true,
            verifiedLanCheck = { url -> connectionManager?.isVerifiedLanEndpoint(url) == true }
        )

    /**
     * Registers the device push token (FCM / remote push) with the active gateway (or fans out across all paired gateways).
     */
    suspend fun registerPushToken(token: String, platform: String = "android"): Result<Unit> = withContext(Dispatchers.IO) {
        val store = GatewayProfileStore.sharedOrNull()
        if (store != null && store.profiles.isNotEmpty()) {
            syncPushTokenToAllGateways(token, platform)
            return@withContext Result.success(Unit)
        }
        val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
        val url = "$baseUrl/api/v1/device/push-token"
        val payload = buildJsonObject {
            put("platform", platform)
            put("token", token)
            put("fcm_token", token)
            put("lang", currentPushLangCode())
            put("notifications_enabled", prefs.enablePushNotifications)
            put("sound_complete", prefs.notificationCompleteSound)
            put("sound_action", prefs.notificationActionSound)
            put("sound_error", prefs.notificationErrorSound)
            prefs.deviceId?.let { put("device_id", it) }
        }

        try {
            val req = buildAuthorizedRequest(url)
                .post(payload.toString().toRequestBody(jsonMediaType))
                .build()

            client.newCall(req).await().use { response ->
                if (!response.isSuccessful) {
                    return@withContext Result.failure(RuntimeException("注册推送 Token 失败 (%d)".loc(response.code)))
                }
                Result.success(Unit)
            }
        } catch (ce: CancellationException) {
            throw ce
        } catch (e: Exception) {
            Log.w("ApiClient", "registerPushToken error: ${e.message}")
            Result.failure(e)
        }
    }

    suspend fun syncPushTokenToAllGateways(fcmToken: String, platform: String = "android") = withContext(Dispatchers.IO) {
        val cleanToken = fcmToken.trim()
        if (cleanToken.isEmpty()) return@withContext
        val store = GatewayProfileStore.getOrCreate(context, prefs)
        val contexts = store.allRequestContexts()
        if (contexts.isEmpty()) return@withContext
        val showLabel = contexts.size > 1
        for (ctx in contexts) {
            registerPushTokenForContext(
                fcmToken = cleanToken,
                context = ctx,
                showGatewayLabel = showLabel,
                gatewayLabel = ctx.displayName,
                platform = platform
            )
        }
    }

    suspend fun registerPushTokenForContext(
        fcmToken: String,
        context: GatewayRequestContext,
        showGatewayLabel: Boolean,
        gatewayLabel: String,
        platform: String = "android"
    ): Result<Unit> = withContext(Dispatchers.IO) {
        val candidates = candidateUrlsFor(context)
        if (candidates.isEmpty()) return@withContext Result.failure(IllegalStateException("No gateway URL"))
        val payload = buildJsonObject {
            put("platform", platform)
            put("token", fcmToken)
            put("fcm_token", fcmToken)
            put("lang", currentPushLangCode())
            put("show_gateway_label", showGatewayLabel)
            put("gateway_label", gatewayLabel)
            put("notifications_enabled", prefs.enablePushNotifications)
            put("sound_complete", prefs.notificationCompleteSound)
            put("sound_action", prefs.notificationActionSound)
            put("sound_error", prefs.notificationErrorSound)
            context.deviceId?.takeIf { it.isNotBlank() }?.let { put("device_id", it) }
        }.toString()

        var lastErr: Exception? = null
        for (base in candidates) {
            try {
                val req = buildContextRequest("$base/api/v1/device/push-token", context)
                    .post(payload.toRequestBody(jsonMediaType))
                    .build()
                val callClient = if (ConnectionManager.isLanHost(ConnectionManager.extractHost(base))) {
                    fastLanPushClient
                } else {
                    client
                }
                callClient.newCall(req).await().use { resp ->
                    if (resp.isSuccessful) {
                        return@withContext Result.success(Unit)
                    }
                    lastErr = RuntimeException("HTTP ${resp.code}")
                }
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                lastErr = e
            }
        }
        Result.failure(lastErr ?: RuntimeException("registerPushTokenForContext failed"))
    }

    /**
     * Syncs notification enabled flag and per-category ringtone preferences across all paired gateways
     * without requiring a new FCM token.
     */
    suspend fun syncPushPreferencesToAllGateways(prefs: PreferencesManager = this.prefs) = withContext(Dispatchers.IO) {
        val store = GatewayProfileStore.getOrCreate(context, prefs)
        val contexts = store.allRequestContexts()
        if (contexts.isNotEmpty()) {
            val showLabel = contexts.size > 1
            for (ctx in contexts) {
                val candidates = candidateUrlsFor(ctx)
                if (candidates.isEmpty()) continue
                val payload = buildJsonObject {
                    put("token_type", "preferences")
                    put("platform", "android")
                    put("lang", currentPushLangCode())
                    put("notifications_enabled", prefs.enablePushNotifications)
                    put("sound_complete", prefs.notificationCompleteSound)
                    put("sound_action", prefs.notificationActionSound)
                    put("sound_error", prefs.notificationErrorSound)
                    put("show_gateway_label", showLabel)
                    put("gateway_label", ctx.displayName)
                    val resolvedDeviceId = ctx.deviceId?.takeIf { it.isNotBlank() }
                        ?: prefs.deviceId?.takeIf { it.isNotBlank() }
                    resolvedDeviceId?.let { put("device_id", it) }
                }.toString()
                for (base in candidates) {
                    try {
                        val req = buildContextRequest("$base/api/v1/device/push-token", ctx)
                            .post(payload.toRequestBody(jsonMediaType))
                            .build()
                        val callClient = if (ConnectionManager.isLanHost(ConnectionManager.extractHost(base))) {
                            fastLanPushClient
                        } else {
                            client
                        }
                        callClient.newCall(req).await().use { resp ->
                            if (resp.isSuccessful) break
                        }
                    } catch (ce: CancellationException) {
                        throw ce
                    } catch (e: Exception) {
                        Log.d("ApiClient", "syncPushPreferencesToAllGateways($base) error: ${e.message}")
                    }
                }
            }
            return@withContext
        }

        val baseUrl = currentBaseUrl ?: return@withContext
        val payload = buildJsonObject {
            put("token_type", "preferences")
            put("platform", "android")
            put("lang", currentPushLangCode())
            put("notifications_enabled", prefs.enablePushNotifications)
            put("sound_complete", prefs.notificationCompleteSound)
            put("sound_action", prefs.notificationActionSound)
            put("sound_error", prefs.notificationErrorSound)
            prefs.deviceId?.takeIf { it.isNotBlank() }?.let { put("device_id", it) }
        }.toString()
        try {
            val req = buildAuthorizedRequest("$baseUrl/api/v1/device/push-token")
                .post(payload.toRequestBody(jsonMediaType))
                .build()
            client.newCall(req).await().use { _ -> }
        } catch (ce: CancellationException) {
            throw ce
        } catch (e: Exception) {
            Log.d("ApiClient", "syncPushPreferencesToAllGateways fallback error: ${e.message}")
        }
    }

    suspend fun unregisterPushTokenForContext(context: GatewayRequestContext): Result<Unit> = withContext(Dispatchers.IO) {
        val candidates = candidateUrlsFor(context)
        if (candidates.isEmpty()) return@withContext Result.success(Unit)
        val payload = buildJsonObject {
            put("platform", "android")
            context.deviceId?.takeIf { it.isNotBlank() }?.let { put("device_id", it) }
        }.toString()
        for (base in candidates) {
            try {
                val req = buildContextRequest("$base/api/v1/device/push-token", context)
                    .delete(payload.toRequestBody(jsonMediaType))
                    .build()
                client.newCall(req).await().use { resp ->
                    if (resp.isSuccessful) return@withContext Result.success(Unit)
                }
            } catch (ce: CancellationException) {
                throw ce
            } catch (_: Exception) {}
        }
        Result.success(Unit)
    }

    suspend fun unpairContext(context: GatewayRequestContext): Result<Unit> = withContext(Dispatchers.IO) {
        val candidates = candidateUrlsFor(context)
        for (base in candidates) {
            try {
                val req = buildContextRequest("$base/api/v1/auth/unpair", context)
                    .post("{}".toRequestBody(jsonMediaType))
                    .build()
                client.newCall(req).await().use { resp ->
                    if (resp.isSuccessful) return@withContext Result.success(Unit)
                }
            } catch (ce: CancellationException) {
                throw ce
            } catch (_: Exception) {}
        }
        Result.success(Unit)
    }

    suspend fun fetchGatewaySummary(
        context: GatewayRequestContext
    ): Pair<GatewaySummarySnapshot, GatewayStatusMeta?> = withContext(Dispatchers.IO) {
        val candidates = candidateUrlsFor(context)
        for (base in candidates) {
            val isLan = ConnectionManager.isLanHost(ConnectionManager.extractHost(base))
            val summaryClient = if (isLan) summaryLanClient else summaryCloudClient
            try {
                val req = buildContextRequest("$base/gateway/status?summary=1", context).get().build()
                summaryClient.newCall(req).await().use { resp ->
                    if (resp.isSuccessful) {
                        val text = resp.body?.string().orEmpty()
                        val obj = runCatching { org.json.JSONObject(text) }.getOrNull()
                        val gwId = obj?.optString("gateway_id")?.takeIf { it.isNotBlank() }
                        val gwName = obj?.optString("gateway_name")?.takeIf { it.isNotBlank() }
                        val plat = obj?.optString("platform")?.takeIf { it.isNotBlank() }
                        val meta = GatewayStatusMeta(gwId, gwName, plat)
                        val sumObj = obj?.optJSONObject("summary")
                        if (sumObj != null) {
                            return@withContext GatewaySummarySnapshot(
                                profileId = context.profileId,
                                runningCount = sumObj.optInt("running_count", 0),
                                actionCount = sumObj.optInt("action_count", 0),
                                unreadCount = sumObj.optInt("unread_count", 0),
                                totalActive = sumObj.optInt("total_active", 0),
                                isReachable = true,
                                isRefreshing = false,
                                gatewayName = gwName ?: context.displayName,
                                updatedAtMs = System.currentTimeMillis()
                            ) to meta
                        }
                        // Fallback for older gateways without `summary`: fetch trajectory list once.
                        val fallbackSnap = fetchLegacySummarySnapshot(base, context, summaryClient, gwName)
                        if (fallbackSnap != null) {
                            return@withContext fallbackSnap to meta
                        }
                        return@withContext GatewaySummarySnapshot(
                            profileId = context.profileId,
                            isReachable = true,
                            isRefreshing = false,
                            gatewayName = gwName ?: context.displayName,
                            updatedAtMs = System.currentTimeMillis()
                        ) to meta
                    }
                }
            } catch (ce: CancellationException) {
                throw ce
            } catch (_: Exception) {}
        }
        GatewaySummarySnapshot(
            profileId = context.profileId,
            isReachable = false,
            isRefreshing = false,
            gatewayName = context.displayName,
            updatedAtMs = System.currentTimeMillis()
        ) to null
    }

    private suspend fun fetchLegacySummarySnapshot(
        base: String,
        context: GatewayRequestContext,
        summaryClient: OkHttpClient,
        gwName: String?
    ): GatewaySummarySnapshot? {
        return try {
            val req = buildContextRequest(
                "$base/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories",
                context
            ).post("{}".toRequestBody(jsonMediaType)).build()
            summaryClient.newCall(req).await().use { resp ->
                if (!resp.isSuccessful) return null
                val body = resp.body?.string().orEmpty()
                val parsed = json.decodeFromString<GetAllCascadeTrajectoriesResponse>(body)
                val map = parsed.trajectorySummaries ?: emptyMap()
                var actionCount = 0
                var runningCount = 0
                var totalActive = 0
                for ((_, s) in map) {
                    if (s.isSubagent || s.annotations?.archived == true) continue
                    totalActive++
                    val st = s.status?.uppercase().orEmpty()
                    if (st.contains("WAITING") || st.contains("ACTION")) {
                        actionCount++
                    } else if (st.contains("RUNNING")) {
                        runningCount++
                    }
                }
                GatewaySummarySnapshot(
                    profileId = context.profileId,
                    runningCount = runningCount,
                    actionCount = actionCount,
                    unreadCount = 0,
                    totalActive = totalActive,
                    isReachable = true,
                    isRefreshing = false,
                    gatewayName = gwName ?: context.displayName,
                    updatedAtMs = System.currentTimeMillis()
                )
            }
        } catch (ce: CancellationException) {
            throw ce
        } catch (_: Exception) {
            null
        }
    }

    suspend fun fetchMessages(
        cascadeId: String,
        limit: Int = 5,
        context: GatewayRequestContext
    ): Result<StreamUpdatePayload> = withContext(Dispatchers.IO) {
        if (!CacheManager.isValidCascadeId(cascadeId)) {
            return@withContext Result.failure(IllegalArgumentException("无效的会话 ID".loc))
        }
        val candidates = candidateUrlsFor(context)
        if (candidates.isEmpty()) return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
        val encodedCid = URLEncoder.encode(cascadeId, "UTF-8")
        var lastErr: Exception? = null
        for (base in candidates) {
            try {
                val req = buildContextRequest("$base/gateway/cascade/messages?cascadeId=$encodedCid&limit=$limit", context)
                    .get()
                    .build()
                client.newCall(req).await().use { resp ->
                    if (resp.isSuccessful) {
                        val body = resp.body?.string() ?: "{}"
                        return@withContext Result.success(json.decodeFromString<StreamUpdatePayload>(body))
                    }
                    lastErr = RuntimeException("HTTP ${resp.code}")
                }
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                lastErr = e
            }
        }
        Result.failure(lastErr ?: RuntimeException("fetchMessages failed"))
    }

    suspend fun submitInteraction(
        cascadeId: String,
        trajectoryId: String = "",
        stepIndex: Int = 0,
        type: String = "",
        optionId: String? = null,
        scope: Int = 1,
        allow: Boolean = true,
        writeInResponse: String = "",
        skipped: Boolean = false,
        target: String? = null,
        questionResponses: List<QuestionResponse>? = null,
        expectedStepIndex: Int? = null,
        source: String? = null,
        context: GatewayRequestContext
    ): Result<Unit> = withContext(Dispatchers.IO) {
        val candidates = candidateUrlsFor(context)
        if (candidates.isEmpty()) return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
        val bodyStr = InteractionSubmitRequest(
            cascadeId = cascadeId,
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
        ).toWireJson(json)
        var lastErr: Exception? = null
        for (base in candidates) {
            try {
                val reqBuilder = buildContextRequest("$base/gateway/cascade/interaction", context)
                    .post(bodyStr.toRequestBody(jsonMediaType))
                source?.trim()?.takeIf { it.isNotEmpty() }?.let {
                    reqBuilder.header("X-Mgy-Interaction-Source", it)
                }
                val req = reqBuilder.build()
                client.newCall(req).await().use { resp ->
                    if (resp.isSuccessful) return@withContext Result.success(Unit)
                    lastErr = RuntimeException("HTTP ${resp.code}")
                }
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                lastErr = e
            }
        }
        Result.failure(lastErr ?: RuntimeException("submitInteraction failed"))
    }

    suspend fun proceedArtifact(
        cascadeId: String,
        artifactUri: String,
        model: String? = null,
        context: GatewayRequestContext
    ): Result<Unit> = withContext(Dispatchers.IO) {
        val candidates = candidateUrlsFor(context)
        if (candidates.isEmpty()) return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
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
            if (!model.isNullOrBlank()) put("model", model)
        }.toString()
        var lastErr: Exception? = null
        for (base in candidates) {
            try {
                val reqBuilder = buildContextRequest("$base/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", context)
                    .post(payload.toRequestBody(jsonMediaType))
                if (!model.isNullOrBlank()) reqBuilder.addHeader("X-Antigravity-Model", model)
                client.newCall(reqBuilder.build()).await().use { resp ->
                    if (resp.isSuccessful) return@withContext Result.success(Unit)
                    lastErr = RuntimeException("HTTP ${resp.code}")
                }
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                lastErr = e
            }
        }
        Result.failure(lastErr ?: RuntimeException("proceedArtifact failed"))
    }

    suspend fun dismissProceed(
        cascadeId: String,
        totalSteps: Int = 0
    ): Result<Unit> = withContext(Dispatchers.IO) {
        val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
        val payload = buildJsonObject {
            put("cascadeId", cascadeId)
            if (totalSteps > 0) put("totalSteps", totalSteps)
        }.toString()
        try {
            val req = buildAuthorizedRequest("$baseUrl/gateway/cascade/proceed/dismiss")
                .post(payload.toRequestBody(jsonMediaType))
                .build()
            client.newCall(req).await().use { resp ->
                if (resp.isSuccessful) Result.success(Unit) else Result.failure(RuntimeException("HTTP ${resp.code}"))
            }
        } catch (ce: CancellationException) {
            throw ce
        } catch (e: Exception) {
            Result.failure(e)
        }
    }

    suspend fun dismissProceed(
        cascadeId: String,
        totalSteps: Int = 0,
        context: GatewayRequestContext
    ): Result<Unit> = withContext(Dispatchers.IO) {
        val candidates = candidateUrlsFor(context)
        if (candidates.isEmpty()) return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
        val payload = buildJsonObject {
            put("cascadeId", cascadeId)
            if (totalSteps > 0) put("totalSteps", totalSteps)
        }.toString()
        var lastErr: Exception? = null
        for (base in candidates) {
            try {
                val req = buildContextRequest("$base/gateway/cascade/proceed/dismiss", context)
                    .post(payload.toRequestBody(jsonMediaType))
                    .build()
                client.newCall(req).await().use { resp ->
                    if (resp.isSuccessful) return@withContext Result.success(Unit)
                    lastErr = RuntimeException("HTTP ${resp.code}")
                }
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                lastErr = e
            }
        }
        Result.failure(lastErr ?: RuntimeException("dismissProceed failed"))
    }

    suspend fun cancelInvocation(
        cascadeId: String,
        killBackgroundTasks: Boolean? = null,
        context: GatewayRequestContext
    ): Result<Unit> = withContext(Dispatchers.IO) {
        val candidates = candidateUrlsFor(context)
        if (candidates.isEmpty()) return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
        val payload = buildJsonObject {
            put("cascadeId", cascadeId)
            if (killBackgroundTasks != null) put("killBackgroundTasks", killBackgroundTasks)
        }.toString()
        var lastErr: Exception? = null
        for (base in candidates) {
            try {
                val req = buildContextRequest("$base/api/exa.language_server_pb.LanguageServerService/CancelCascadeInvocation", context)
                    .post(payload.toRequestBody(jsonMediaType))
                    .build()
                client.newCall(req).await().use { resp ->
                    if (resp.isSuccessful) return@withContext Result.success(Unit)
                    lastErr = RuntimeException("HTTP ${resp.code}")
                }
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                lastErr = e
            }
        }
        Result.failure(lastErr ?: RuntimeException("cancelInvocation failed"))
    }

    /**
     * Exchanges the device token for a short-lived one-time ticket via POST /api/v1/auth/ws-ticket.
     */
    suspend fun getWsTicket(): Result<String> = withContext(Dispatchers.IO) {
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
    fun isRelayUploadActive(): Boolean {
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
    suspend fun uploadAttachment(
        file: File,
        displayName: String,
        onProgress: (Float) -> Unit = {}
    ): Result<UploadedAttachment> = withContext(Dispatchers.IO) {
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
    suspend fun uploadAttachmentBytes(
        bytes: ByteArray,
        displayName: String,
        mimeType: String = "application/octet-stream"
    ): Result<UploadedAttachment> = withContext(Dispatchers.IO) {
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
    fun attachmentPreviewUrl(attachmentId: String, previewThumb: Boolean = true): String? {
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
    suspend fun fetchAttachmentBytes(
        attachmentId: String,
        previewThumb: Boolean = false
    ): Result<ByteArray> = withContext(Dispatchers.IO) {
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

    suspend fun fetchDrafts(
        sinceRev: Long? = null,
        includeDeleted: Boolean = false
    ): Result<DraftListResponse> = withContext(Dispatchers.IO) {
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

    suspend fun fetchDraft(scopeKey: String): Result<DraftSingleResponse> = withContext(Dispatchers.IO) {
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
    suspend fun putDraft(request: DraftPutRequest): Result<DraftPutResponse> = withContext(Dispatchers.IO) {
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
    suspend fun deleteDraft(
        scopeKey: String,
        reason: String = "cleared",
        deviceId: String = "",
        deviceLabel: String = "",
        baseRev: Long? = null,
        force: Boolean = false
    ): Result<DraftPutResponse> = withContext(Dispatchers.IO) {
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
    suspend fun fetchGlobalBackgroundTasks(): Result<List<GlobalBackgroundTaskItem>> = withContext(Dispatchers.IO) {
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
    suspend fun fetchBackgroundTaskLog(
        conversationId: String,
        taskId: String,
        logUri: String?
    ): Result<BackgroundTaskLogResponse> = withContext(Dispatchers.IO) {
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

    suspend fun fetchSwarmSnapshot(
        cascadeId: String,
        afterSeq: Int? = null,
        beforeSeq: Int? = null,
        limit: Int? = null
    ): Result<SwarmSnapshot> = fetchSwarmSnapshotIfModified(
        cascadeId = cascadeId,
        afterSeq = afterSeq,
        beforeSeq = beforeSeq,
        limit = limit,
        etag = null
    ).mapCatching { it ?: throw RuntimeException("Not Modified") }

    suspend fun fetchSwarmSnapshotIfModified(
        cascadeId: String,
        afterSeq: Int? = null,
        beforeSeq: Int? = null,
        limit: Int? = null,
        etag: String? = null
    ): Result<SwarmSnapshot?> = withContext(Dispatchers.IO) {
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

    suspend fun sendSwarmFeedback(cascadeId: String, content: String, coordinatorId: String? = null): Result<Unit> = withContext(Dispatchers.IO) {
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
                    return@withContext Result.failure(RuntimeException("HTTP ${response.code}"))
                }
                Result.success(Unit)
            }
        } catch (ce: CancellationException) {
            throw ce
        } catch (e: Exception) {
            Result.failure(e)
        }
    }

    suspend fun nudgeSwarmMember(cascadeId: String, member: String, coordinatorId: String? = null): Result<Unit> = withContext(Dispatchers.IO) {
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
                    return@withContext Result.failure(RuntimeException("HTTP ${response.code}"))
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

    suspend fun fetchPluginsCatalog(): Result<CascadePluginsResponse> = withContext(Dispatchers.IO) {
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

    suspend fun fetchPlugins(): Result<List<CascadePluginItem>> =
        fetchPluginsCatalog().map { it.plugins }

    suspend fun installPlugin(
        id: String,
        conversationId: String? = null,
        autoResume: Boolean = true,
        isUpgrade: Boolean = false
    ): Result<PluginInstallResponse> = withContext(Dispatchers.IO) {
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

    suspend fun dismissPluginUpdates(ids: List<String>): Result<Unit> = withContext(Dispatchers.IO) {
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

    suspend fun revokePluginPermissionGrant(item: PluginPermissionGrantItem): Result<Unit> = withContext(Dispatchers.IO) {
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
                    return@withContext Result.failure(RuntimeException("HTTP ${response.code}"))
                }
                Result.success(Unit)
            }
        } catch (ce: CancellationException) {
            throw ce
        } catch (e: Exception) {
            Result.failure(e)
        }
    }

    suspend fun setConversationArchived(cascadeId: String, archived: Boolean): Result<Unit> = withContext(Dispatchers.IO) {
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

    suspend fun setConversationUnread(cascadeId: String, unread: Boolean): Result<Unit> = withContext(Dispatchers.IO) {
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

    suspend fun moveConversationToProject(cascadeId: String, projectId: String): Result<Unit> = withContext(Dispatchers.IO) {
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

    suspend fun fetchAutomationsData(): Result<AutomationsResponse> = withContext(Dispatchers.IO) {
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

    suspend fun fetchAutomations(): Result<List<AutomationSidecarItem>> =
        fetchAutomationsData().map { it.automations }

    suspend fun manageAutomation(action: String, sidecarId: String): Result<Unit> = withContext(Dispatchers.IO) {
        val baseUrl = currentBaseUrl ?: return@withContext Result.failure(RuntimeException("未配置网关地址".loc))
        try {
            val payload = json.encodeToString(AutomationManageRequest(sidecarId = sidecarId, action = action))
            val request = buildAuthorizedRequest("$baseUrl/gateway/automations/manage")
                .post(payload.toRequestBody(jsonMediaType))
                .build()
            client.newCall(request).await().use { response ->
                if (!response.isSuccessful) {
                    return@withContext Result.failure(RuntimeException("HTTP ${response.code}"))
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

    suspend fun fetchWorkflowTemplates(): Result<WorkflowTemplatesResponse> = withContext(Dispatchers.IO) {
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

    suspend fun saveWorkflowTemplates(templates: List<WorkflowTemplateRecord>): Result<WorkflowTemplatesResponse> = withContext(Dispatchers.IO) {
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

    suspend fun resetWorkflowTemplates(): Result<WorkflowTemplatesResponse> = withContext(Dispatchers.IO) {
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

    suspend fun fetchLaunchpadShortcuts(): Result<LaunchpadShortcutsResponse> = withContext(Dispatchers.IO) {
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

    suspend fun saveLaunchpadShortcuts(
        items: List<LaunchpadShortcutItem>,
        customized: Boolean
    ): Result<LaunchpadShortcutsResponse> = withContext(Dispatchers.IO) {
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

    suspend fun resetLaunchpadShortcuts(): Result<LaunchpadShortcutsResponse> = withContext(Dispatchers.IO) {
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

    suspend fun fetchModelPreferences(): Result<ModelPreferencesResponse> = withContext(Dispatchers.IO) {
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

    suspend fun saveModelPreferences(
        favoriteModel1: String,
        favoriteModel2: String,
        ifUnset: Boolean = false
    ): Result<ModelPreferencesResponse> = withContext(Dispatchers.IO) {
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

    suspend fun saveOrchestratorExecutorModel(
        orchestratorExecutorModel: String
    ): Result<ModelPreferencesResponse> = withContext(Dispatchers.IO) {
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

    internal val prefsRef: PreferencesManager
        get() = prefs

    internal fun buildAuthorizedRequest(url: String): Request.Builder {
        val builder = Request.Builder()
            .url(url)
            .header("Content-Type", "application/json")
            .header("Connect-Protocol-Version", "1")
            .header("Accept-Language", DeviceTitleTargetLanguage.current().bcp47Tag)

        prefs.deviceToken?.takeIf { it.isNotBlank() }?.let { token ->
            builder.header("Authorization", "Bearer $token")
        }
        return builder
    }
}

/**
 * OkHttp Interceptor that automatically fails over from an unreachable LAN gateway
 * to the primary cloud domain (Cloudflare/E2EE HTTPS tunnel), and transparently migrates
 * across multi-VPS relay nodes when a stale relay returns HTTP 502/503 (`gateway_offline`)
 * or fails with a network error.
 */
class RouteFailoverInterceptor(
    private val prefs: PreferencesManager,
    private val connectionManager: ConnectionManager?
) : okhttp3.Interceptor {
    private fun canSafelyFailover(request: Request, error: IOException): Boolean {
        if (request.body?.isOneShot() == true) {
            return false
        }
        val method = request.method.uppercase()
        if (method == "GET" || method == "HEAD") {
            return true
        }
        // For state-mutating requests (POST/PUT/PATCH/DELETE), only failover on pre-transmission
        // connection establishment errors — never on read SocketTimeoutException after payload dispatch.
        return error is java.net.ConnectException ||
            error is java.net.UnknownHostException ||
            error is java.net.NoRouteToHostException ||
            (error is java.net.SocketTimeoutException && error.message?.contains("connect", ignoreCase = true) == true)
    }

    private fun isSafeReadRequest(request: Request): Boolean {
        if (request.body?.isOneShot() == true) return false
        val method = request.method.uppercase()
        if (method == "GET" || method == "HEAD") return true
        val path = request.url.encodedPath
        return path.endsWith("/api/v1/attachments") ||
            path.endsWith("/GetAllCascadeTrajectories") ||
            path.endsWith("/GetCascadeTrajectory") ||
            path.endsWith("/GetCascadeTrajectorySteps") ||
            path.endsWith("/GetAuthStatus") ||
            path.endsWith("/GetCascadeNuxes") ||
            path.endsWith("/SearchConversations")
    }

    private fun isGatewayUpstreamUnavailableResponse(response: okhttp3.Response): Boolean {
        if (response.code != 503) return false
        if (response.header("X-Mgy-Error")?.trim().equals("upstream_not_connected", ignoreCase = true)) {
            return true
        }
        val snippet = try {
            response.peekBody(320).string().lowercase()
        } catch (_: Exception) {
            ""
        }
        return snippet.contains("upstream_not_connected") ||
            snippet.contains("antigravity upstream not connected") ||
            snippet.contains("language_server is not connected") ||
            snippet.contains("language_server not connected")
    }

    private fun isRelayGatewayOfflineResponse(response: okhttp3.Response): Boolean {
        if (response.code == 530) return true
        if (response.code != 503) return false
        val snippet = try {
            response.peekBody(256).string().lowercase()
        } catch (_: Exception) {
            ""
        }
        return snippet.contains("gateway_offline") || snippet.contains("relay_capacity_full")
    }

    companion object {
        /**
         * Determines whether cleartext outer `X-Antigravity-Cloud-URL` / `X-Antigravity-Lan-URL`
         * response headers may be consumed outside `E2eeTransportInterceptor`.
         *
         * Security policy:
         * - Only HTTP 200..299 responses
         * - Excludes `/healthz`, `/readyz`, `/api/v1/auth/pair`, `/api/v1/e2ee/pair`
         * - Request must carry authentication (`Authorization: Bearer ...` or `x-device-token`)
         * - NEVER consumes cleartext outer headers when targeting an E2EE/relay host
         *   (decrypted E2EE headers are already applied with `trustedByE2ee = true` inside `E2eeCrypto.kt`)
         */
        internal fun shouldConsumeOuterAdvertisedHeaders(
            request: Request,
            statusCode: Int,
            configuredRelayServerUrl: String? = null
        ): Boolean {
            if (statusCode !in 200..299) return false
            if (ConnectionManager.isExcludedEndpointHealPath(request.url.encodedPath)) return false
            if (!ConnectionManager.isRequestAuthenticated(request)) return false
            val targetHost = request.url.host
            if (E2eeCrypto.isRelayHost(targetHost)) return false
            val configuredRelayHost = configuredRelayServerUrl
                ?.let { ConnectionManager.extractHost(it) }
                .orEmpty()
            if (configuredRelayHost.isNotEmpty() && configuredRelayHost.equals(targetHost, ignoreCase = true)) {
                return false
            }
            return true
        }
    }

    private fun shouldConsumeOuterAdvertisedHeaders(
        request: Request,
        response: okhttp3.Response
    ): Boolean = shouldConsumeOuterAdvertisedHeaders(
        request = request,
        statusCode = response.code,
        configuredRelayServerUrl = prefs.relayServerUrl
    )

    private fun originOf(url: HttpUrl): String {
        val defaultPort = if (url.isHttps) 443 else 80
        return if (url.port == defaultPort) {
            "${url.scheme}://${url.host}"
        } else {
            "${url.scheme}://${url.host}:${url.port}"
        }
    }

    private fun retryOnTargetBase(
        chain: okhttp3.Interceptor.Chain,
        request: Request,
        targetBaseUrl: String,
        reqEpoch: Long = GatewayRuntimeState.epoch
    ): okhttp3.Response? {
        if (GatewayRuntimeState.epoch != reqEpoch) return null
        val clean = targetBaseUrl.trim().trimEnd('/')
        if (clean.isEmpty()) return null
        val targetUri = java.net.URI(if (!clean.contains("://")) "https://$clean" else clean)
        val newScheme = targetUri.scheme ?: "https"
        val newHost = targetUri.host ?: ConnectionManager.extractHost(clean)
        if (newHost.isBlank()) return null
        if (!newScheme.equals("https", ignoreCase = true) && !ConnectionManager.isPrivateOrTailscaleHost(newHost)) {
            return null
        }
        val newPort = if (targetUri.port != -1) {
            targetUri.port
        } else if (newScheme.equals("https", ignoreCase = true)) {
            443
        } else {
            80
        }

        val fallbackUrl = request.url.newBuilder()
            .scheme(newScheme)
            .host(newHost)
            .port(newPort)
            .build()

        val fallbackRequest = request.newBuilder()
            .url(fallbackUrl)
            .removeHeader(CloudflareAccessAuth.HEADER_CLIENT_ID)
            .removeHeader(CloudflareAccessAuth.HEADER_CLIENT_SECRET)
            .build()

        val fallbackResponse = chain.withConnectTimeout(10, TimeUnit.SECONDS).proceed(fallbackRequest)
        if ((fallbackResponse.isSuccessful || fallbackResponse.code < 500) &&
            GatewayRuntimeState.epoch == reqEpoch
        ) {
            if (shouldConsumeOuterAdvertisedHeaders(fallbackRequest, fallbackResponse)) {
                ConnectionManager.applyAdvertisedCloudUrl(
                    rawHeader = fallbackResponse.header("X-Antigravity-Cloud-URL"),
                    prefs = prefs,
                    trustedByE2ee = false,
                    connectionManager = connectionManager
                )
                ConnectionManager.applyAdvertisedLanUrl(
                    rawHeader = fallbackResponse.header("X-Antigravity-Lan-URL"),
                    prefs = prefs,
                    connectionManager = connectionManager
                )
            }
            if (!prefs.gatewayBaseUrl.equals(clean, ignoreCase = true)) {
                Log.i("ApiClient", "Failover to $clean succeeded! Updating active gateway to $clean")
                prefs.gatewayBaseUrl = clean
                connectionManager?.notifyRouteChanged(clean)
            }
        }
        return fallbackResponse
    }

    override fun intercept(chain: okhttp3.Interceptor.Chain): okhttp3.Response {
        val request = chain.request()
        // Side-effect-free requests targeting an explicit gateway context must never mutate active prefs or failover across global endpoints.
        if (request.tag(E2eeContextTag::class.java) != null) {
            return chain.proceed(request)
        }
        val reqEpoch = GatewayRuntimeState.epoch
        val originalUrl = request.url
        val originalHost = originalUrl.host
        if (!ApiClient.isConfiguredGatewayOrigin(originalUrl, prefs)) {
            return chain.proceed(request)
        }

        // If communicating with LAN host, shorten connect timeout to 1800ms so off-network failover is snappy
        val isLan = ConnectionManager.isLanHost(originalHost)
        val initialChain = if (isLan) {
            chain.withConnectTimeout(1800, TimeUnit.MILLISECONDS)
        } else {
            chain
        }

        var initialError: IOException? = null
        val response = try {
            initialChain.proceed(request)
        } catch (e: IOException) {
            initialError = e
            null
        }

        if (response != null) {
            if (response.code < 500) {
                if (GatewayRuntimeState.epoch == reqEpoch &&
                    shouldConsumeOuterAdvertisedHeaders(request, response)
                ) {
                    ConnectionManager.applyAdvertisedCloudUrl(
                        rawHeader = response.header("X-Antigravity-Cloud-URL"),
                        prefs = prefs,
                        trustedByE2ee = false,
                        connectionManager = connectionManager
                    )
                    ConnectionManager.applyAdvertisedLanUrl(
                        rawHeader = response.header("X-Antigravity-Lan-URL"),
                        prefs = prefs,
                        connectionManager = connectionManager
                    )
                }
                return response
            }

            // Multi-VPS relay / legacy CF tunnel migration: when an old relay or retired CF tunnel returns
            // HTTP 503 gateway_offline / HTTP 530 (Cloudflare 1033) (or 502/503 on a safe read request),
            // prefer local LAN on Wi-Fi first, then discover the active node via /api/relay/pool and retry once.
            if (!isLan &&
                GatewayRuntimeState.epoch == reqEpoch &&
                connectionManager != null &&
                request.body?.isOneShot() != true &&
                (response.code == 502 || response.code == 503 || response.code == 530) &&
                !isGatewayUpstreamUnavailableResponse(response) &&
                (isRelayGatewayOfflineResponse(response) || isSafeReadRequest(request))
            ) {
                val lanFallback = connectionManager.probeLanFastBlocking(prefs, reqEpoch)
                if (GatewayRuntimeState.epoch != reqEpoch) {
                    return response
                }
                if (!lanFallback.isNullOrBlank()) {
                    try {
                        retryOnTargetBase(chain, request, lanFallback, reqEpoch)?.let { lanResp ->
                            response.close()
                            return lanResp
                        }
                    } catch (lanEx: Exception) {
                        Log.w("ApiClient", "LAN fast fallback to $lanFallback failed: ${lanEx.message}")
                    }
                }
                if (GatewayRuntimeState.epoch != reqEpoch) {
                    return response
                }
                val failedOrigin = originOf(originalUrl)
                val migratedUrl = connectionManager.migrateUnreachableCloudBlocking(prefs, failedOrigin, reqEpoch)
                if (GatewayRuntimeState.epoch != reqEpoch) {
                    return response
                }
                if (!migratedUrl.isNullOrBlank()) {
                    val migratedHost = ConnectionManager.extractHost(migratedUrl)
                    if (migratedHost.isNotBlank() && !migratedHost.equals(originalHost, ignoreCase = true)) {
                        try {
                            retryOnTargetBase(chain, request, migratedUrl, reqEpoch)?.let { migratedResp ->
                                response.close()
                                return migratedResp
                            }
                        } catch (retryEx: Exception) {
                            response.close()
                            Log.w("ApiClient", "Retry on migrated relay $migratedUrl failed: ${retryEx.message}")
                            throw retryEx
                        }
                    }
                }
            }
            return response
        }

        val e = initialError!!
        if (GatewayRuntimeState.epoch != reqEpoch || !canSafelyFailover(request, e)) {
            throw e
        }
        val cloud = prefs.primaryCloudUrl?.trim()?.trimEnd('/')
        var failedCloudOrigin: String? = null
        var migrationAttempted = false
        if (!cloud.isNullOrBlank()) {
            val cloudHost = ConnectionManager.extractHost(cloud)
            if (!originalHost.equals(cloudHost, ignoreCase = true)) {
                Log.w("ApiClient", "Request to $originalHost failed (${e.message}). Failing over to cloud domain: $cloud")
                val fallbackResponse = try {
                    retryOnTargetBase(chain, request, cloud, reqEpoch)
                } catch (fallbackEx: Exception) {
                    Log.w("ApiClient", "Failover to $cloud also failed: ${fallbackEx.message}")
                    failedCloudOrigin = cloud
                    null
                }
                if (fallbackResponse != null) {
                    if (GatewayRuntimeState.epoch == reqEpoch &&
                        (fallbackResponse.code == 502 || fallbackResponse.code == 503 || fallbackResponse.code == 530) &&
                        !isGatewayUpstreamUnavailableResponse(fallbackResponse) &&
                        connectionManager != null &&
                        (isRelayGatewayOfflineResponse(fallbackResponse) || isSafeReadRequest(request))
                    ) {
                        migrationAttempted = true
                        val migratedUrl = connectionManager.migrateUnreachableCloudBlocking(prefs, cloud, reqEpoch)
                        if (GatewayRuntimeState.epoch == reqEpoch &&
                            !migratedUrl.isNullOrBlank() &&
                            !ConnectionManager.extractHost(migratedUrl).equals(cloudHost, ignoreCase = true)
                        ) {
                            try {
                                retryOnTargetBase(chain, request, migratedUrl, reqEpoch)?.let { migratedResp ->
                                    fallbackResponse.close()
                                    return migratedResp
                                }
                            } catch (migEx: Exception) {
                                fallbackResponse.close()
                                Log.w("ApiClient", "Failover to migrated relay $migratedUrl failed: ${migEx.message}")
                                throw migEx
                            }
                        }
                    }
                    return fallbackResponse
                }
            } else {
                failedCloudOrigin = originOf(originalUrl)
            }
        } else if (!isLan) {
            failedCloudOrigin = originOf(originalUrl)
        }

        if (GatewayRuntimeState.epoch == reqEpoch &&
            !migrationAttempted &&
            !failedCloudOrigin.isNullOrBlank() &&
            connectionManager != null
        ) {
            val migratedUrl = connectionManager.migrateUnreachableCloudBlocking(prefs, failedCloudOrigin, reqEpoch)
            if (GatewayRuntimeState.epoch == reqEpoch &&
                !migratedUrl.isNullOrBlank() &&
                !ConnectionManager.extractHost(migratedUrl).equals(originalHost, ignoreCase = true)
            ) {
                try {
                    retryOnTargetBase(chain, request, migratedUrl, reqEpoch)?.let { return it }
                } catch (migEx: Exception) {
                    Log.w("ApiClient", "Failover to migrated relay $migratedUrl also failed: ${migEx.message}")
                }
            }
        }
        throw e
    }
}
