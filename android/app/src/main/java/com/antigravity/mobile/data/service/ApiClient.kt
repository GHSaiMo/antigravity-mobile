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
import java.security.MessageDigest
import java.time.Instant
import java.util.concurrent.TimeUnit
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException


@OptIn(kotlinx.coroutines.ExperimentalCoroutinesApi::class)
internal suspend fun Call.await(): Response = suspendCancellableCoroutine { continuation ->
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
    internal val context: Context,
    internal val prefs: PreferencesManager,
    internal val connectionManager: ConnectionManager? = null
) {
    internal val boundConnectionManager: ConnectionManager?
        get() = connectionManager
    companion object {
        internal const val MAX_MESSAGES_ETAG_ENTRIES = 16
        const val IMAGE_PREVIEW_THUMB = "thumb"
        const val IMAGE_PREVIEW_FULL = "1"
        const val SEND_MESSAGE_DEFAULT_TIMEOUT_SECONDS = 30L
        const val SEND_MESSAGE_MEDIA_TIMEOUT_SECONDS = 180L
        const val LARGE_PAYLOAD_TIMEOUT_BYTE_THRESHOLD = 256 * 1024

        /**
         * Verifies that a pairing response's [responsePubB64] matches the QR-pinned uncompressed
         * 65-byte P-256 gateway public key [pinnedPubB64] whenever the QR code specifies one.
         * Mirrors iOS `PairingService` to prevent LAN MITM public-key substitution or silent E2EE downgrade.
         */
        internal fun validatePinnedGatewayPublicKey(
            pinnedPubB64: String?,
            responsePubB64: String?
        ): Boolean {
            val pinned = pinnedPubB64?.trim()?.takeIf { it.isNotEmpty() } ?: return true
            val pinnedBytes = E2eeCrypto.decodeBase64Flexible(pinned) ?: return false
            if (pinnedBytes.size != 65 || pinnedBytes[0] != 0x04.toByte()) return false

            val resp = responsePubB64?.trim()?.takeIf { it.isNotEmpty() } ?: return false
            val respBytes = E2eeCrypto.decodeBase64Flexible(resp) ?: return false
            if (respBytes.size != 65 || respBytes[0] != 0x04.toByte()) return false

            return MessageDigest.isEqual(pinnedBytes, respBytes)
        }

        /**
         * Validates `pairResp.relay_cloud_url` during pairing. Always requires a well-formed public
         * HTTPS URL without credentials; over cleartext LAN pairing (`useEncryptedPair == false`),
         * additionally requires the host to be trusted by the QR/pairing context so a LAN MITM
         * cannot inject an arbitrary third-party relay host.
         */
        internal fun isTrustedPairingRelayCloudUrl(
            dualRelay: String,
            info: PairingInfo,
            usedBase: String,
            useEncryptedPair: Boolean,
            prefs: PreferencesManager?
        ): Boolean {
            val candidate = dualRelay.trim().trimEnd('/')
            if (candidate.isEmpty()) return false
            if (!ConnectionManager.isValidAdvertisedCloudUrl(candidate, prefs, trustedByE2ee = true)) {
                return false
            }
            if (useEncryptedPair) return true
            val host = ConnectionManager.extractHost(candidate)
            if (host.endsWith(".trycloudflare.com")) {
                val explicitQrHosts = listOfNotNull(info.host, info.relayHost, info.ddnsHost)
                    .map { ConnectionManager.extractHost(it) }
                    .filter { it.isNotEmpty() }
                return host in explicitQrHosts
            }
            return ConnectionManager.isTrustedEndpoint(candidate, info, usedBase)
        }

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
            val hasEmbeddedAttachmentBlock = AttachmentRules.hasAttachmentBlock(text)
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
                URLDecoder.decode(clean.replace("+", "%2B"), "UTF-8")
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

        internal fun getOrCreateSharedHttpCache(appContext: Context): Cache {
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

    internal val timeoutClientsBySec = java.util.concurrent.ConcurrentHashMap<Long, OkHttpClient>()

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

    internal val connectionPool: ConnectionPool
        get() = SharedOkHttpClient.connectionPool

    internal val client: OkHttpClient by lazy {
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

    internal val lanPairClient: OkHttpClient by lazy {
        client.newBuilder()
            .connectTimeout(2500, TimeUnit.MILLISECONDS)
            .readTimeout(5, TimeUnit.SECONDS)
            .writeTimeout(5, TimeUnit.SECONDS)
            .build()
    }

    internal val probe5sClient: OkHttpClient by lazy {
        client.newBuilder()
            .connectTimeout(5, TimeUnit.SECONDS)
            .readTimeout(5, TimeUnit.SECONDS)
            .build()
    }

    internal val diag4sClient: OkHttpClient by lazy {
        client.newBuilder()
            .connectTimeout(4, TimeUnit.SECONDS)
            .readTimeout(4, TimeUnit.SECONDS)
            .build()
    }

    internal val launchClient: OkHttpClient by lazy {
        client.newBuilder()
            .connectTimeout(8, TimeUnit.SECONDS)
            .readTimeout(12, TimeUnit.SECONDS)
            .build()
    }

    internal val download120sClient: OkHttpClient by lazy {
        client.newBuilder()
            .readTimeout(120, TimeUnit.SECONDS)
            .build()
    }

    internal val read24sClient: OkHttpClient by lazy {
        client.newBuilder()
            .readTimeout(24, TimeUnit.SECONDS)
            .build()
    }

    internal val read22sClient: OkHttpClient by lazy {
        client.newBuilder()
            .readTimeout(22, TimeUnit.SECONDS)
            .build()
    }

    internal val fastLanPushClient: OkHttpClient by lazy {
        client.newBuilder()
            .connectTimeout(2, TimeUnit.SECONDS)
            .readTimeout(4, TimeUnit.SECONDS)
            .build()
    }

    internal val summaryLanClient: OkHttpClient by lazy {
        client.newBuilder()
            .connectTimeout(1500, TimeUnit.MILLISECONDS)
            .readTimeout(1500, TimeUnit.MILLISECONDS)
            .build()
    }

    internal val summaryCloudClient: OkHttpClient by lazy {
        client.newBuilder()
            .connectTimeout(3500, TimeUnit.MILLISECONDS)
            .readTimeout(3500, TimeUnit.MILLISECONDS)
            .build()
    }

    internal val upload300sClient: OkHttpClient by lazy {
        client.newBuilder()
            .writeTimeout(300, TimeUnit.SECONDS)
            .readTimeout(180, TimeUnit.SECONDS)
            .build()
    }

    internal val upload120sClient: OkHttpClient by lazy {
        client.newBuilder()
            .writeTimeout(120, TimeUnit.SECONDS)
            .readTimeout(120, TimeUnit.SECONDS)
            .build()
    }

    internal val jsonMediaType = "application/json; charset=utf-8".toMediaType()
    internal val messagesEtagLock = Any()
    internal val messagesEtagCache = object : LinkedHashMap<String, Pair<String, StreamUpdatePayload>>(16, 0.75f, true) {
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

    internal sealed class PairAttemptOutcome {
        data class Success(val response: PairResponse) : PairAttemptOutcome()
        data class GatewayRejected(val message: String) : PairAttemptOutcome()
        data class RelayRetryable(val isGatewayOffline: Boolean, val fallbackMessage: String) : PairAttemptOutcome()
        data class TransportFailed(val error: Exception) : PairAttemptOutcome()
    }

    internal fun extractErrorText(rawBody: String, fallbackStatus: Int): String {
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

                    // Always verify QR-pinned gateway public key whenever present (both E2EE relay
                    // and LAN pairing) to prevent LAN MITM key substitution or silent E2EE downgrade.
                    val hasPinnedPub = gwPub != null
                    if (!validatePinnedGatewayPublicKey(gwPub, pairResp.e2eeGatewayPub)) {
                        return@use PairAttemptOutcome.GatewayRejected("E2EE gateway public key mismatch")
                    }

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
                    if ((useEncryptedPair || hasPinnedPub) && derivedE2eeKeyB64 == null) {
                        return@use PairAttemptOutcome.GatewayRejected("E2EE key derivation failed")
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
                        isTrustedPairingRelayCloudUrl(
                            dualRelay = dualRelay,
                            info = info,
                            usedBase = candClean,
                            useEncryptedPair = useEncryptedPair,
                            prefs = prefs
                        )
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
                        cfAccessClientSecret = pairCfSecret,
                        canDelegatePair = pairResp.canDelegatePair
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
    class ArchivedEndpointUnsupportedException : RuntimeException("archived endpoint unsupported (HTTP 404)")

    /**
     * Fetch paginated archived conversations on demand via GET /gateway/conversations/archived.
     */
    internal fun formatUpstreamUnavailableError(response: okhttp3.Response): String? {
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

    internal fun formatHttpError(response: okhttp3.Response, actionLabel: String? = null): String {
        return formatUpstreamUnavailableError(response)
            ?: ErrorDiagnostics.formatHttpResponseError(response, actionLabel)
    }

    internal fun formatCockpitSwitchError(response: okhttp3.Response): String {
        return formatUpstreamUnavailableError(response)
            ?: ErrorDiagnostics.formatCockpitSwitchError(response)
    }

    data class QueueModeState(
        val deliveryStrategy: String,
        val enabled: Boolean,
        val supportsDeliveryStrategy: Boolean = true
    )

    class DeliveryStrategyUnsupportedException(message: String = "deliveryStrategy_unsupported") :
        UnsupportedOperationException(message)

    data class VoiceSettingsState(
        val voiceName: String,
        val availableVoices: List<String>,
        val supported: Boolean = true,
        val explicit: Boolean = false
    )

    class VoiceSettingsUnsupportedException(message: String = "voiceSettings_unsupported") :
        UnsupportedOperationException(message)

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
    internal fun normalizeUriForGateway(raw: String): String {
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
    data class DownloadedFileResult(
        val file: java.io.File,
        val etag: String?,
        val notModified: Boolean = false
    )

    class HttpStatusException(val statusCode: Int, message: String) : RuntimeException(message)

    internal suspend fun postGatewayJson(path: String, payload: String, failurePrefix: String): Result<String> =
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
    internal var lastCompatRefreshAt = 0L

    @kotlinx.serialization.Serializable
    data class AlertPreferencesPayload(
        @kotlinx.serialization.SerialName("task_approval") val taskApproval: Boolean = true,
        @kotlinx.serialization.SerialName("task_completion") val taskCompletion: Boolean = true,
        @kotlinx.serialization.SerialName("task_error") val taskError: Boolean = true,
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
        @kotlinx.serialization.SerialName("quiet_hours_enabled") val quietHoursEnabled: Boolean = false,
        @kotlinx.serialization.SerialName("quiet_hours_start") val quietHoursStart: String = "23:00",
        @kotlinx.serialization.SerialName("quiet_hours_end") val quietHoursEnd: String = "08:00",
        @kotlinx.serialization.SerialName("quiet_hours_allow") val quietHoursAllow: String = "high_risk_only",
        @kotlinx.serialization.SerialName("quiet_hours_tz") val quietHoursTZ: String = "",
        @kotlinx.serialization.Transient val supportsTaskApproval: Boolean = false,
        @kotlinx.serialization.Transient val supportsTaskError: Boolean = false,
        @kotlinx.serialization.Transient val supportsDesktopActiveMute: Boolean = false,
        @kotlinx.serialization.Transient val supportsDesktopApprovalDelay: Boolean = false,
        @kotlinx.serialization.Transient val supportsMuteAppPushWhenExternalActive: Boolean = false,
        @kotlinx.serialization.Transient val supportsQuietHours: Boolean = false
    ) {
        companion object {
            internal fun decodeFromJson(bodyStr: String, json: Json = JsonConfig.instance): AlertPreferencesPayload {
                val obj = json.parseToJsonElement(bodyStr).jsonObject
                val base = json.decodeFromJsonElement<AlertPreferencesPayload>(obj)
                val hasTaskApproval = "task_approval" in obj
                val hasTaskError = "task_error" in obj
                val hasMute = "desktop_active_mute" in obj
                val hasDelay = "desktop_approval_delay_seconds" in obj
                val hasExternalMute = "mute_app_push_when_external_active" in obj
                val hasQuietHours = "quiet_hours_enabled" in obj
                return base.copy(
                    taskError = if (hasTaskError) base.taskError else base.taskCompletion,
                    supportsTaskApproval = hasTaskApproval,
                    supportsTaskError = hasTaskError,
                    supportsDesktopActiveMute = hasMute,
                    supportsDesktopApprovalDelay = hasDelay,
                    supportsMuteAppPushWhenExternalActive = hasExternalMute,
                    supportsQuietHours = hasQuietHours,
                    quietHoursStart = base.quietHoursStart.ifBlank { "23:00" },
                    quietHoursEnd = base.quietHoursEnd.ifBlank { "08:00" },
                    quietHoursAllow = when (base.quietHoursAllow.trim().lowercase()) {
                        "approvals" -> "approvals"
                        "none" -> "none"
                        else -> "high_risk_only"
                    },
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
            get() {
                var total = 5
                if (supportsTaskApproval) total += 1
                if (supportsTaskError) total += 1
                if (isCacheMissLive) total += 1
                return total
            }

        val enabledCount: Int
            get() = buildList {
                if (supportsTaskApproval) add(taskApproval)
                add(taskCompletion)
                if (supportsTaskError) add(taskError)
                add(taskStall)
                if (isCacheMissLive) add(cacheMiss)
                add(quotaLow)
                add(quotaBonusReset)
                add(quotaAnomaly)
            }.count { it }

        fun withUpdated(key: String, value: Boolean): AlertPreferencesPayload = when (key) {
            "task_approval" -> copy(taskApproval = value)
            "task_completion" -> copy(taskCompletion = value)
            "task_error" -> copy(taskError = value)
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

    data class GatewayStatusMeta(
        val gatewayId: String? = null,
        val gatewayName: String? = null,
        val platform: String? = null,
        val canDelegatePair: Boolean? = null
    )

    internal fun currentPushLangCode(): String = DeviceTitleTargetLanguage.current().bcp47Tag

    internal fun isAvoidLanNow(): Boolean =
        connectionManager?.let { !it.isDirectWifi } ?: false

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

    // region Delegates -> ApiClientConversations.kt
    suspend fun fetchConversationsConditional(ifNoneMatch: String? = null, excludeArchived: Boolean = true) : Result<ConditionalConversationsResult> = fetchConversationsConditionalImpl(ifNoneMatch, excludeArchived)
    suspend fun fetchArchivedConversations(limit: Int = 50, offset: Int = 0, query: String = "", sort: String = "activity") : Result<ArchivedConversationsPage> = fetchArchivedConversationsImpl(limit, offset, query, sort)
    suspend fun fetchConversations() : Result<List<ConversationItem>> = fetchConversationsImpl()
    suspend fun fetchCockpitQuotas() : Result<CockpitQuotaResponse> = fetchCockpitQuotasImpl()
    suspend fun fetchTokenHistory(force: Boolean = false) : Result<TokenHistoryResponse> = fetchTokenHistoryImpl(force)
    suspend fun refreshCockpitQuotas(lazy: Boolean = false) : Result<CockpitQuotaResponse> = refreshCockpitQuotasImpl(lazy)
    suspend fun switchCockpitAccount(accountId: String) : Result<Unit> = switchCockpitAccountImpl(accountId)
    suspend fun claimBankedQuotaReset(resetId: String, requestId: String) : Result<CockpitQuotaResponse> = claimBankedQuotaResetImpl(resetId, requestId)
    suspend fun fetchAutoSwitchConfig() : Result<AutoSwitchResponse> = fetchAutoSwitchConfigImpl()
    suspend fun updateAutoSwitchConfig(patch: JsonObject) : Result<AutoSwitchResponse> = updateAutoSwitchConfigImpl(patch)
    suspend fun fetchQuotaWarmupConfig() : Result<QuotaWarmupResponse> = fetchQuotaWarmupConfigImpl()
    suspend fun updateQuotaWarmupConfig(patch: JsonObject) : Result<QuotaWarmupResponse> = updateQuotaWarmupConfigImpl(patch)
    suspend fun triggerQuotaWarmupNow() : Result<QuotaWarmupResponse> = triggerQuotaWarmupNowImpl()
    suspend fun fetchProjects() : Result<List<ProjectItem>> = fetchProjectsImpl()
    suspend fun fetchArchivedProjects() : Result<List<ProjectItem>> = fetchArchivedProjectsImpl()
    suspend fun setProjectArchived(projectId: String, archived: Boolean) : Result<Unit> = setProjectArchivedImpl(projectId, archived)
    suspend fun updateProjectAlias(path: String, alias: String) : Result<Unit> = updateProjectAliasImpl(path, alias)
    suspend fun createCascade(workspaceUri: String, prompt: String, model: String? = null, projectId: String? = null, cloud: Boolean = false, backend: String? = null) : Result<String> = createCascadeImpl(workspaceUri, prompt, model, projectId, cloud, backend)
    suspend fun deleteConversation(cascadeId: String) : Result<Unit> = deleteConversationImpl(cascadeId)
    suspend fun renameConversation(cascadeId: String, newTitle: String) : Result<Unit> = renameConversationImpl(cascadeId, newTitle)
    suspend fun setConversationPinned(cascadeId: String, pinned: Boolean) : Result<Unit> = setConversationPinnedImpl(cascadeId, pinned)
    internal fun buildHttpFailureException(response: okhttp3.Response, actionLabel: String? = null) : RuntimeException = buildHttpFailureExceptionImpl(response, actionLabel)
    suspend fun runLinkDiagnosticProbe() : List<DiagnosticHopResult> = runLinkDiagnosticProbeImpl()
    suspend fun probeUpstreamLaunchCapability() : UpstreamLaunchCapability = probeUpstreamLaunchCapabilityImpl()
    suspend fun launchUpstreamAndWait(targetHint: String?, onStatusUpdate: (String) -> Unit) : UpstreamLaunchOutcome = launchUpstreamAndWaitImpl(targetHint, onStatusUpdate)
    suspend fun stopUpstreamAndWait(targetHint: String?, onStatusUpdate: (String) -> Unit) : UpstreamStopOutcome = stopUpstreamAndWaitImpl(targetHint, onStatusUpdate)
    suspend fun fetchGatewayDiagnosticLogs(lines: Int = 120) : GatewayDiagnosticLogsResult = fetchGatewayDiagnosticLogsImpl(lines)
    suspend fun uploadClientDiagnosticReports(reports: List<ClientDiagnosticReport>) : Boolean = uploadClientDiagnosticReportsImpl(reports)
    // endregion

    // region Delegates -> ApiClientMessaging.kt
    suspend fun fetchMessages(cascadeId: String, limit: Int = 15, offset: Int? = null, fromOffset: Int? = null, afterOffset: Int? = null, knownEpoch: String? = null, lastMessageId: String? = null) : Result<StreamUpdatePayload> = fetchMessagesImpl(cascadeId, limit, offset, fromOffset, afterOffset, knownEpoch, lastMessageId)
    suspend fun sendMessage(cascadeId: String, text: String, model: String? = null, images: List<Pair<ByteArray, String>> = emptyList(), deliveryStrategy: Int? = null, clientMessageId: String? = null, supersedesClientMessageId: String? = null, supersedesMessageId: String? = null, attachmentIds: List<String> = emptyList(), mediaAttachmentIds: List<String> = emptyList(), slashCommands: List<String> = emptyList(), contextItems: List<ContextMentionItem> = emptyList(), draftScopeKey: String? = null, useCloudDraft: Boolean = false, draftRev: Long? = null) : Result<Unit> = sendMessageImpl(cascadeId, text, model, images, deliveryStrategy, clientMessageId, supersedesClientMessageId, supersedesMessageId, attachmentIds, mediaAttachmentIds, slashCommands, contextItems, draftScopeKey, useCloudDraft, draftRev)
    suspend fun fetchQueueModeState() : Result<QueueModeState> = fetchQueueModeStateImpl()
    suspend fun setMessageDeliveryStrategy(strategy: String) : Result<QueueModeState> = setMessageDeliveryStrategyImpl(strategy)
    suspend fun fetchVoiceSettings() : Result<VoiceSettingsState> = fetchVoiceSettingsImpl()
    suspend fun setVoiceName(voiceName: String) : Result<VoiceSettingsState> = setVoiceNameImpl(voiceName)
    suspend fun fetchManagedQueueEnabled() : Result<Boolean> = fetchManagedQueueEnabledImpl()
    suspend fun setManagedQueueEnabled(enabled: Boolean) : Result<Boolean> = setManagedQueueEnabledImpl(enabled)
    internal fun buildMediaDownloadRequest(url: HttpUrl) : Request = buildMediaDownloadRequestImpl(url)
    suspend fun downloadMediaToCache(source: String, cacheManager: CacheManager, extHint: String? = null) : Result<File> = downloadMediaToCacheImpl(source, cacheManager, extHint)
    suspend fun setQueueMode(cascadeId: String, mode: String) : Result<String> = setQueueModeImpl(cascadeId, mode)
    suspend fun dispatchManagedQueue(cascadeId: String, scope: String, itemId: String? = null, clientMessageId: String? = null, dispatchClientMessageId: String? = null) : Result<ManagedQueueDispatchResult?> = dispatchManagedQueueImpl(cascadeId, scope, itemId, clientMessageId, dispatchClientMessageId)
    suspend fun deleteAgentMessage(cascadeId: String, messageId: String, supersedesClientMessageId: String? = null) : Result<Unit> = deleteAgentMessageImpl(cascadeId, messageId, supersedesClientMessageId)
    suspend fun cancelInvocation(cascadeId: String, killBackgroundTasks: Boolean? = null) : Result<Unit> = cancelInvocationImpl(cascadeId, killBackgroundTasks)
    suspend fun triggerAutoCompact(cascadeId: String, source: String = "android_notif_compact") : Result<Unit> = triggerAutoCompactImpl(cascadeId, source)
    suspend fun stopSubagent(conversationId: String) : Result<Unit> = stopSubagentImpl(conversationId)
    suspend fun stopTask(cascadeId: String, taskId: String, stepIndex: Int = 0) : Result<Unit> = stopTaskImpl(cascadeId, taskId, stepIndex)
    suspend fun submitInteraction(cascadeId: String, sourceCascadeId: String? = null, trajectoryId: String = "", stepIndex: Int = 0, type: String = "", optionId: String? = null, scope: Int = 1, allow: Boolean = true, writeInResponse: String = "", skipped: Boolean = false, target: String? = null, questionResponses: List<QuestionResponse>? = null, expectedStepIndex: Int? = null, source: String? = null) : Result<Unit> = submitInteractionImpl(cascadeId, sourceCascadeId, trajectoryId, stepIndex, type, optionId, scope, allow, writeInResponse, skipped, target, questionResponses, expectedStepIndex, source)
    suspend fun proceedArtifact(cascadeId: String, artifactUri: String, model: String? = null) : Result<Unit> = proceedArtifactImpl(cascadeId, artifactUri, model)
    suspend fun fetchFileContent(uri: String, cascadeId: String? = null) : Result<FileContentResponse> = fetchFileContentImpl(uri, cascadeId)
    suspend fun fetchWeChatChatArchive(uri: String, cascadeId: String? = null) : Result<WeChatChatArchive> = fetchWeChatChatArchiveImpl(uri, cascadeId)
    fun buildZipEntryUrl(uri: String, entry: String, cascadeId: String? = null, thumb: Boolean = false) : String = buildZipEntryUrlImpl(uri, entry, cascadeId, thumb)
    fun notifySessionFocus(cascadeId: String) = notifySessionFocusImpl(cascadeId)
    suspend fun markConversationAsRead(cascadeId: String, customViewTime: Long? = null) = markConversationAsReadImpl(cascadeId, customViewTime)
    fun resolveMediaURL(raw: String, cascadeId: String? = null) : String = resolveMediaURLImpl(raw, cascadeId)
    // endregion

    // region Delegates -> ApiClientFilesAndGateway.kt
    suspend fun downloadFile(uri: String, targetFile: java.io.File, cascadeId: String? = null, onProgress: ((progress: Float, written: Long, total: Long) -> Unit)? = null) : Result<java.io.File> = downloadFileImpl(uri, targetFile, cascadeId, onProgress)
    suspend fun downloadFileConditional(uri: String, targetFile: java.io.File, cascadeId: String? = null, ifNoneMatch: String? = null, onProgress: ((progress: Float, written: Long, total: Long) -> Unit)? = null) : Result<DownloadedFileResult> = downloadFileConditionalImpl(uri, targetFile, cascadeId, ifNoneMatch, onProgress)
    suspend fun unpair(
        baseUrlOverride: String? = null,
        tokenOverride: String? = null
    ) : Result<Unit> = unpairImpl(baseUrlOverride, tokenOverride)
    suspend fun createDelegatedPairSession(
        targetContext: GatewayRequestContext? = null
    ): Result<DelegatedPairSessionResponse> = createDelegatedPairSessionImpl(targetContext)
    suspend fun pollDelegatedPairSession(
        sessionId: String,
        targetContext: GatewayRequestContext? = null,
        baseUrlOverride: String? = null
    ): Result<DelegatedPairSessionOutcome> = pollDelegatedPairSessionImpl(sessionId, targetContext, baseUrlOverride)
    suspend fun cancelDelegatedPairSession(
        sessionId: String,
        targetContext: GatewayRequestContext? = null,
        baseUrlOverride: String? = null
    ) = cancelDelegatedPairSessionImpl(sessionId, targetContext, baseUrlOverride)
    suspend fun revokeDelegatedPairedDevice(
        sessionId: String,
        targetContext: GatewayRequestContext? = null,
        baseUrlOverride: String? = null
    ): Result<Unit> = revokeDelegatedPairedDeviceImpl(sessionId, targetContext, baseUrlOverride)
    suspend fun getRevertPreview(cascadeId: String, stepIndex: Int) : Result<RevertPreviewResponse> = getRevertPreviewImpl(cascadeId, stepIndex)
    suspend fun executeRevert(cascadeId: String, stepIndex: Int, conversationOnly: Boolean = false) : Result<Unit> = executeRevertImpl(cascadeId, stepIndex, conversationOnly)
    fun resetCompatRefreshThrottle() = resetCompatRefreshThrottleImpl()
    suspend fun refreshGatewayCompat(force: Boolean = false) : Result<GatewayCompat> = refreshGatewayCompatImpl(force)
    suspend fun getSlashCommands(refresh: Boolean = false, cascadeId: String? = null, workspaceUri: String? = null, projectId: String? = null) : Result<List<SlashCommandOption>> = getSlashCommandsImpl(refresh, cascadeId, workspaceUri, projectId)
    suspend fun getModels(refresh: Boolean = false) : Result<ModelsResponse> = getModelsImpl(refresh)
    suspend fun getCascadeChanges(cascadeId: String, fromStepIndex: Int? = null, summaryOnly: Boolean? = null, offset: Int? = null, limit: Int? = null) : Result<CascadeChangesResponse> = getCascadeChangesImpl(cascadeId, fromStepIndex, summaryOnly, offset, limit)
    suspend fun getChapterTitles(cascadeId: String, ranges: List<CascadeStepRange>) : Result<List<CascadeChapterTitleItem>> = getChapterTitlesImpl(cascadeId, ranges)
    suspend fun getGitStatus(cascadeId: String) : Result<GitStatusResponse> = getGitStatusImpl(cascadeId)
    suspend fun getGitStatusByWorkspace(workspaceUri: String) : Result<GitStatusResponse> = getGitStatusByWorkspaceImpl(workspaceUri)
    suspend fun gitCommit(cascadeId: String, message: String, paths: List<String>, push: Boolean) : Result<GitCommitResponse> = gitCommitImpl(cascadeId, message, paths, push)
    suspend fun gitPush(cascadeId: String) : Result<GitCommitResponse> = gitPushImpl(cascadeId)
    suspend fun searchConversations(query: String) : Result<List<ConversationSearchResult>> = searchConversationsImpl(query)
    suspend fun exportConversationMarkdown(cascadeId: String) : Result<String> = exportConversationMarkdownImpl(cascadeId)
    suspend fun fetchMcpServerStates() : Result<List<McpServerState>> = fetchMcpServerStatesImpl()
    suspend fun fetchAllSkills(cascadeId: String? = null) : Result<List<SkillInfo>> = fetchAllSkillsImpl(cascadeId)
    suspend fun fetchAlertPreferences() : Result<AlertPreferencesPayload> = fetchAlertPreferencesImpl()
    suspend fun updateAlertPreference(key: String, value: Boolean) : Result<AlertPreferencesPayload> = updateAlertPreferenceImpl(key, value)
    suspend fun updateAlertPreference(key: String, value: Int) : Result<AlertPreferencesPayload> = updateAlertPreferenceImpl(key, value)
    suspend fun updateAlertPreferences(fields: Map<String, JsonPrimitive>) : Result<AlertPreferencesPayload> = updateAlertPreferencesImpl(fields)
    suspend fun fetchAIAssistStatus() : Result<AIAssistStatusPayload> = fetchAIAssistStatusImpl()
    internal fun extractGatewayErrorMessage(bodyStr: String, statusCode: Int) : String = extractGatewayErrorMessageImpl(bodyStr, statusCode)
    suspend fun patchAIAssistPrefs(patch: JsonObject) : Result<AIAssistStatusPayload> = patchAIAssistPrefsImpl(patch)
    suspend fun fetchAIAssistRemoteModels(engineMode: String, customBaseUrl: String, customApiKey: String?) : Result<AIAssistModelsResponse> = fetchAIAssistRemoteModelsImpl(engineMode, customBaseUrl, customApiKey)
    suspend fun translateStepDetails(items: List<AIAssistTranslateItem>, targetLang: String, force: Boolean = false) : Result<AIAssistTranslateResponse> = translateStepDetailsImpl(items, targetLang, force)
    // endregion

    // region Delegates -> ApiClientPushAndSummary.kt
    internal fun buildContextRequest(url: String, context: GatewayRequestContext) : Request.Builder = buildContextRequestImpl(url, context)
    internal fun candidateUrlsFor(context: GatewayRequestContext) : List<String> = candidateUrlsForImpl(context)
    suspend fun registerPushToken(token: String, platform: String = "android") : Result<Unit> = registerPushTokenImpl(token, platform)
    suspend fun syncPushTokenToAllGateways(fcmToken: String, platform: String = "android") = syncPushTokenToAllGatewaysImpl(fcmToken, platform)
    suspend fun registerPushTokenForContext(fcmToken: String, context: GatewayRequestContext, showGatewayLabel: Boolean, gatewayLabel: String, platform: String = "android") : Result<Unit> = registerPushTokenForContextImpl(fcmToken, context, showGatewayLabel, gatewayLabel, platform)
    suspend fun syncPushPreferencesToAllGateways(prefs: PreferencesManager = this.prefs) = syncPushPreferencesToAllGatewaysImpl(prefs)
    suspend fun unregisterPushTokenForContext(context: GatewayRequestContext) : Result<Unit> = unregisterPushTokenForContextImpl(context)
    suspend fun unpairContext(context: GatewayRequestContext) : Result<Unit> = unpairContextImpl(context)
    suspend fun fetchGatewaySummary(context: GatewayRequestContext) : Pair<GatewaySummarySnapshot, GatewayStatusMeta?> = fetchGatewaySummaryImpl(context)
    internal suspend fun fetchLegacySummarySnapshot(base: String, context: GatewayRequestContext, summaryClient: OkHttpClient, gwName: String?) : GatewaySummarySnapshot? = fetchLegacySummarySnapshotImpl(base, context, summaryClient, gwName)
    suspend fun fetchMessages(cascadeId: String, limit: Int = 5, context: GatewayRequestContext) : Result<StreamUpdatePayload> = fetchMessagesImpl(cascadeId, limit, context)
    suspend fun submitInteraction(cascadeId: String, sourceCascadeId: String? = null, trajectoryId: String = "", stepIndex: Int = 0, type: String = "", optionId: String? = null, scope: Int = 1, allow: Boolean = true, writeInResponse: String = "", skipped: Boolean = false, target: String? = null, questionResponses: List<QuestionResponse>? = null, expectedStepIndex: Int? = null, source: String? = null, context: GatewayRequestContext) : Result<Unit> = submitInteractionImpl(cascadeId, sourceCascadeId, trajectoryId, stepIndex, type, optionId, scope, allow, writeInResponse, skipped, target, questionResponses, expectedStepIndex, source, context)
    suspend fun proceedArtifact(cascadeId: String, artifactUri: String, model: String? = null, context: GatewayRequestContext) : Result<Unit> = proceedArtifactImpl(cascadeId, artifactUri, model, context)
    suspend fun dismissProceed(cascadeId: String, totalSteps: Int = 0) : Result<Unit> = dismissProceedImpl(cascadeId, totalSteps)
    suspend fun dismissProceed(cascadeId: String, totalSteps: Int = 0, context: GatewayRequestContext) : Result<Unit> = dismissProceedImpl(cascadeId, totalSteps, context)
    suspend fun cancelInvocation(cascadeId: String, killBackgroundTasks: Boolean? = null, context: GatewayRequestContext) : Result<Unit> = cancelInvocationImpl(cascadeId, killBackgroundTasks, context)
    suspend fun triggerAutoCompact(cascadeId: String, source: String = "android_notif_compact", context: GatewayRequestContext) : Result<Unit> = triggerAutoCompactImpl(cascadeId, source, context)
    // endregion

    // region Delegates -> ApiClientAttachmentsAndDrafts.kt
    suspend fun getWsTicket() : Result<String> = getWsTicketImpl()
    fun isRelayUploadActive() : Boolean = isRelayUploadActiveImpl()
    suspend fun uploadAttachment(file: File, displayName: String, onProgress: (Float) -> Unit = {}) : Result<UploadedAttachment> = uploadAttachmentImpl(file, displayName, onProgress)
    suspend fun uploadAttachmentBytes(bytes: ByteArray, displayName: String, mimeType: String = "application/octet-stream") : Result<UploadedAttachment> = uploadAttachmentBytesImpl(bytes, displayName, mimeType)
    fun attachmentPreviewUrl(attachmentId: String, previewThumb: Boolean = true) : String? = attachmentPreviewUrlImpl(attachmentId, previewThumb)
    suspend fun fetchAttachmentBytes(attachmentId: String, previewThumb: Boolean = false) : Result<ByteArray> = fetchAttachmentBytesImpl(attachmentId, previewThumb)
    suspend fun fetchDrafts(sinceRev: Long? = null, includeDeleted: Boolean = false) : Result<DraftListResponse> = fetchDraftsImpl(sinceRev, includeDeleted)
    suspend fun fetchDraft(scopeKey: String) : Result<DraftSingleResponse> = fetchDraftImpl(scopeKey)
    suspend fun putDraft(request: DraftPutRequest) : Result<DraftPutResponse> = putDraftImpl(request)
    suspend fun deleteDraft(scopeKey: String, reason: String = "cleared", deviceId: String = "", deviceLabel: String = "", baseRev: Long? = null, force: Boolean = false) : Result<DraftPutResponse> = deleteDraftImpl(scopeKey, reason, deviceId, deviceLabel, baseRev, force)
    suspend fun fetchGlobalBackgroundTasks() : Result<List<GlobalBackgroundTaskItem>> = fetchGlobalBackgroundTasksImpl()
    suspend fun fetchBackgroundTaskLog(conversationId: String, taskId: String, logUri: String?) : Result<BackgroundTaskLogResponse> = fetchBackgroundTaskLogImpl(conversationId, taskId, logUri)
    // endregion

    // region Delegates -> ApiClientExtensionsApi.kt
    suspend fun fetchSwarmSnapshot(cascadeId: String, afterSeq: Int? = null, beforeSeq: Int? = null, limit: Int? = null) : Result<SwarmSnapshot> = fetchSwarmSnapshotImpl(cascadeId, afterSeq, beforeSeq, limit)
    suspend fun fetchSwarmSnapshotIfModified(cascadeId: String, afterSeq: Int? = null, beforeSeq: Int? = null, limit: Int? = null, etag: String? = null) : Result<SwarmSnapshot?> = fetchSwarmSnapshotIfModifiedImpl(cascadeId, afterSeq, beforeSeq, limit, etag)
    suspend fun sendSwarmFeedback(cascadeId: String, content: String, coordinatorId: String? = null) : Result<Unit> = sendSwarmFeedbackImpl(cascadeId, content, coordinatorId)
    suspend fun nudgeSwarmMember(cascadeId: String, member: String, coordinatorId: String? = null) : Result<Unit> = nudgeSwarmMemberImpl(cascadeId, member, coordinatorId)
    suspend fun fetchPluginsCatalog() : Result<CascadePluginsResponse> = fetchPluginsCatalogImpl()
    suspend fun fetchPlugins() : Result<List<CascadePluginItem>> = fetchPluginsImpl()
    suspend fun installPlugin(id: String, conversationId: String? = null, autoResume: Boolean = true, isUpgrade: Boolean = false) : Result<PluginInstallResponse> = installPluginImpl(id, conversationId, autoResume, isUpgrade)
    suspend fun dismissPluginUpdates(ids: List<String>) : Result<Unit> = dismissPluginUpdatesImpl(ids)
    suspend fun revokePluginPermissionGrant(item: PluginPermissionGrantItem) : Result<Unit> = revokePluginPermissionGrantImpl(item)
    suspend fun setConversationArchived(cascadeId: String, archived: Boolean) : Result<Unit> = setConversationArchivedImpl(cascadeId, archived)
    suspend fun setConversationUnread(cascadeId: String, unread: Boolean) : Result<Unit> = setConversationUnreadImpl(cascadeId, unread)
    suspend fun moveConversationToProject(cascadeId: String, projectId: String) : Result<Unit> = moveConversationToProjectImpl(cascadeId, projectId)
    suspend fun fetchAutomationsData() : Result<AutomationsResponse> = fetchAutomationsDataImpl()
    suspend fun fetchAutomations() : Result<List<AutomationSidecarItem>> = fetchAutomationsImpl()
    suspend fun manageAutomation(action: String, sidecarId: String) : Result<Unit> = manageAutomationImpl(action, sidecarId)
    suspend fun fetchWorkflowTemplates() : Result<WorkflowTemplatesResponse> = fetchWorkflowTemplatesImpl()
    suspend fun saveWorkflowTemplates(templates: List<WorkflowTemplateRecord>) : Result<WorkflowTemplatesResponse> = saveWorkflowTemplatesImpl(templates)
    suspend fun resetWorkflowTemplates() : Result<WorkflowTemplatesResponse> = resetWorkflowTemplatesImpl()
    suspend fun fetchLaunchpadShortcuts() : Result<LaunchpadShortcutsResponse> = fetchLaunchpadShortcutsImpl()
    suspend fun saveLaunchpadShortcuts(items: List<LaunchpadShortcutItem>, customized: Boolean) : Result<LaunchpadShortcutsResponse> = saveLaunchpadShortcutsImpl(items, customized)
    suspend fun resetLaunchpadShortcuts() : Result<LaunchpadShortcutsResponse> = resetLaunchpadShortcutsImpl()
    suspend fun fetchModelPreferences() : Result<ModelPreferencesResponse> = fetchModelPreferencesImpl()
    suspend fun saveModelPreferences(favoriteModel1: String, favoriteModel2: String, ifUnset: Boolean = false) : Result<ModelPreferencesResponse> = saveModelPreferencesImpl(favoriteModel1, favoriteModel2, ifUnset)
    suspend fun saveOrchestratorExecutorModel(orchestratorExecutorModel: String) : Result<ModelPreferencesResponse> = saveOrchestratorExecutorModelImpl(orchestratorExecutorModel)
    // endregion

    // region Delegates -> ScheduledPromptsApi.kt
    suspend fun fetchScheduledPrompts(cascadeId: String) : Result<ScheduledPromptsResponse> = fetchScheduledPromptsImpl(cascadeId)
    suspend fun createScheduledPrompt(
        cascadeId: String,
        deliverAtMs: Long,
        triggerKind: String = ScheduledPromptItem.TRIGGER_CUSTOM,
        text: String,
        model: String? = null,
        targetModelName: String? = null,
        images: List<Pair<ByteArray, String>> = emptyList(),
        attachmentIds: List<String> = emptyList(),
        mediaAttachmentIds: List<String> = emptyList(),
        slashCommands: List<String> = emptyList(),
        contextItems: List<ContextMentionItem> = emptyList(),
        draftScopeKey: String? = null,
        clientMessageId: String? = null,
        createNew: Boolean = false,
        workspaceUri: String? = null,
        projectId: String? = null,
        cloud: Boolean = false,
        backend: String? = null
    ) : Result<ScheduledPromptMutationResponse> = createScheduledPromptImpl(
        cascadeId = cascadeId,
        deliverAtMs = deliverAtMs,
        triggerKind = triggerKind,
        text = text,
        model = model,
        targetModelName = targetModelName,
        images = images,
        attachmentIds = attachmentIds,
        mediaAttachmentIds = mediaAttachmentIds,
        slashCommands = slashCommands,
        contextItems = contextItems,
        draftScopeKey = draftScopeKey,
        clientMessageId = clientMessageId,
        createNew = createNew,
        workspaceUri = workspaceUri,
        projectId = projectId,
        cloud = cloud,
        backend = backend
    )
    suspend fun updateScheduledPrompt(
        id: String,
        cascadeId: String,
        text: String? = null,
        deliverAtMs: Long? = null,
        triggerKind: String? = null,
        model: String? = null,
        targetModelName: String? = null
    ) : Result<ScheduledPromptMutationResponse> = updateScheduledPromptImpl(
        id = id,
        cascadeId = cascadeId,
        text = text,
        deliverAtMs = deliverAtMs,
        triggerKind = triggerKind,
        model = model,
        targetModelName = targetModelName
    )
    suspend fun sendScheduledPromptNow(id: String, cascadeId: String) : Result<ScheduledPromptMutationResponse> = sendScheduledPromptNowImpl(id, cascadeId)
    suspend fun deleteScheduledPrompt(id: String, cascadeId: String) : Result<ScheduledPromptMutationResponse> = deleteScheduledPromptImpl(id, cascadeId)
    // endregion
}
