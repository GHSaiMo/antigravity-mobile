package com.antigravity.mobile.data.service

import android.util.Base64
import android.util.Log
import okhttp3.Headers
import okhttp3.Interceptor
import okhttp3.MediaType
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.MediaType.Companion.toMediaTypeOrNull
import okhttp3.OkHttpClient
import okhttp3.Protocol
import okhttp3.Request
import okhttp3.RequestBody
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import okhttp3.ResponseBody
import okhttp3.ResponseBody.Companion.toResponseBody
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import okio.Buffer
import okio.BufferedSink
import okio.BufferedSource
import okio.ByteString
import okio.ByteString.Companion.toByteString
import okio.ForwardingSource
import okio.Sink
import okio.Timeout
import okio.buffer
import okio.source
import org.json.JSONObject
import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.FileInputStream
import java.io.FileOutputStream
import java.io.IOException
import java.math.BigInteger
import java.security.AlgorithmParameters
import java.security.KeyFactory
import java.security.KeyPair
import java.security.KeyPairGenerator
import java.security.PrivateKey
import java.security.SecureRandom
import java.security.interfaces.ECPublicKey
import java.security.spec.ECGenParameterSpec
import java.security.spec.ECParameterSpec
import java.security.spec.ECPoint
import java.security.spec.ECPublicKeySpec
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicLong
import java.util.concurrent.atomic.AtomicReference
import java.util.zip.Inflater
import javax.crypto.Cipher
import javax.crypto.KeyAgreement
import javax.crypto.Mac
import javax.crypto.spec.GCMParameterSpec
import javax.crypto.spec.SecretKeySpec

/**
 * Zero-knowledge end-to-end encryption (`mgy-e2ee-v1`) matching Go `internal/e2ee` & iOS `E2EECrypto`:
 * - ECDH P-256 (`secp256r1`, 65-byte uncompressed SEC1 `0x04 || X(32) || Y(32)`)
 * - Single-block RFC 5869 HKDF-SHA256 (`HMAC(HMAC(salt, ikm), info || 0x01)`)
 * - AES-256-GCM (`nonce(12B) || ciphertext || tag(16B)`)
 *
 * Works natively on Android API 26+ JCA with zero external cryptography dependencies.
 */
object E2eeCrypto {
    private const val TAG = "E2eeCrypto"
    const val HEADER_DEVICE_ID = "X-Mgy-E2EE-Device"
    const val HEADER_ACCEPT_ENC = "X-Mgy-E2EE-Enc"
    const val HEADER_CAPS = "X-Mgy-E2EE-Caps"
    const val CAP_REQ_BIN2 = "req-bin2"
    const val CAP_REPLAY_V1 = "replay-v1"
    const val CAP_WS_SEQ1 = "ws-seq1"
    const val SUPPORTED_ENC = "bin2,flate"
    const val FRAME_BIN_RAW: Byte = 0x01
    const val FRAME_BIN_FLATE: Byte = 0x02
    private val PAIR_SALT = "mgy-e2ee-pair-v1".toByteArray(Charsets.UTF_8)

    /** Decompresses RFC 1951 raw deflate payload (matching Go `compress/flate`). */
    fun inflateRaw(data: ByteArray, offset: Int = 0, length: Int = data.size - offset, maxBytes: Int = 64 * 1024 * 1024): ByteArray {
        if (length <= 0) return ByteArray(0)
        val inflater = Inflater(true)
        try {
            inflater.setInput(data, offset, length)
            val out = ByteArrayOutputStream(minOf(length * 3, 64 * 1024))
            val buf = ByteArray(8192)
            while (!inflater.finished()) {
                val n = inflater.inflate(buf)
                if (n > 0) {
                    if (out.size() + n > maxBytes) {
                        throw IOException("E2EE inflated payload exceeded limit")
                    }
                    out.write(buf, 0, n)
                } else if (inflater.needsInput() || inflater.needsDictionary()) {
                    break
                }
            }
            return out.toByteArray()
        } catch (e: java.util.zip.DataFormatException) {
            throw IOException("E2EE inflate failed: ${e.message}", e)
        } finally {
            inflater.end()
        }
    }
    private val secureRandom = SecureRandom()
    private val e2eeRequiredHosts = ConcurrentHashMap.newKeySet<String>()
    private val binaryRequestHosts = ConcurrentHashMap.newKeySet<String>()
    private val wsSeqHosts = ConcurrentHashMap.newKeySet<String>()
    private val clockOffsetsMs = ConcurrentHashMap<String, Long>()
    private val decryptRateLimitUntilMs = ConcurrentHashMap<String, Long>()
    private val upgradeInFlight = AtomicBoolean(false)
    private val lastUpgradeAttemptMs = AtomicLong(0L)

    private val p256Params: ECParameterSpec by lazy {
        val params = AlgorithmParameters.getInstance("EC")
        params.init(ECGenParameterSpec("secp256r1"))
        params.getParameterSpec(ECParameterSpec::class.java)
    }

    fun markHostRequiresE2ee(host: String) {
        val clean = ConnectionManager.extractHost(host)
        if (clean.isNotEmpty()) {
            e2eeRequiredHosts.add(clean)
        }
    }

    fun resetForGatewaySwitch(requiredHosts: List<String>) {
        e2eeRequiredHosts.clear()
        for (h in requiredHosts) {
            val clean = ConnectionManager.extractHost(h)
            if (clean.isNotEmpty()) {
                e2eeRequiredHosts.add(clean)
            }
        }
        binaryRequestHosts.clear()
        wsSeqHosts.clear()
        clockOffsetsMs.clear()
        decryptRateLimitUntilMs.clear()
        relayBurstPacer.clearAll()
        lastUpgradeAttemptMs.set(0L)
    }

    fun markHostSupportsBinaryRequest(host: String) {
        val clean = ConnectionManager.extractHost(host)
        if (clean.isNotEmpty()) {
            binaryRequestHosts.add(clean)
        }
    }

    fun clearHostBinaryRequestSupport(host: String) {
        val clean = ConnectionManager.extractHost(host)
        if (clean.isNotEmpty()) {
            binaryRequestHosts.remove(clean)
        }
    }

    fun supportsBinaryRequest(host: String): Boolean {
        val clean = ConnectionManager.extractHost(host)
        return clean.isNotEmpty() && binaryRequestHosts.contains(clean)
    }

    fun markHostSupportsWsSeq(host: String) {
        val clean = ConnectionManager.extractHost(host)
        if (clean.isNotEmpty()) {
            wsSeqHosts.add(clean)
        }
    }

    fun clearHostWsSeqSupport(host: String) {
        val clean = ConnectionManager.extractHost(host)
        if (clean.isNotEmpty()) {
            wsSeqHosts.remove(clean)
        }
    }

    fun supportsWsSeq(host: String): Boolean {
        val clean = ConnectionManager.extractHost(host)
        return clean.isNotEmpty() && wsSeqHosts.contains(clean)
    }

    fun observeServerCapabilities(response: Response, host: String) {
        val rawCaps = response.header(HEADER_CAPS) ?: return
        val tokens = rawCaps.split(',').map { it.trim().lowercase() }
        if (tokens.contains(CAP_REQ_BIN2)) {
            markHostSupportsBinaryRequest(host)
        }
        if (tokens.contains(CAP_WS_SEQ1)) {
            markHostSupportsWsSeq(host)
        }
    }

    fun adjustedTimestampMs(host: String): Long {
        val now = System.currentTimeMillis()
        val clean = ConnectionManager.extractHost(host)
        val offset = if (clean.isNotEmpty()) (clockOffsetsMs[clean] ?: 0L) else 0L
        return now + offset
    }

    fun recordClockSkew(host: String, serverTsMs: Long) {
        val clean = ConnectionManager.extractHost(host)
        if (clean.isNotEmpty() && serverTsMs > 0L) {
            clockOffsetsMs[clean] = serverTsMs - System.currentTimeMillis()
        }
    }

    fun generateRequestId(): String {
        val bytes = ByteArray(16)
        secureRandom.nextBytes(bytes)
        val sb = StringBuilder(32)
        for (b in bytes) {
            val v = b.toInt() and 0xFF
            sb.append(Character.forDigit(v ushr 4, 16))
            sb.append(Character.forDigit(v and 0x0F, 16))
        }
        return sb.toString()
    }

    fun parseClockSkewServerTs(statusCode: Int, bodySnippet: String): Long? {
        if (statusCode != 401 || bodySnippet.isBlank()) return null
        return try {
            val obj = JSONObject(bodySnippet)
            if (obj.optString("error") != "e2ee_replay_clock_skew") return null
            val ts = obj.optLong("server_ts_ms", 0L)
            if (ts > 0L) ts else null
        } catch (_: Exception) {
            null
        }
    }

    private val wsE2eeAuthCloseReasons = setOf(
        "e2ee_open_decrypt_failed",
        "e2ee_decrypt_failed",
        "device_revoked",
        "devices_cleared",
        "invalid_auth",
        "missing_auth"
    )

    internal const val WS_SEQ_FALLBACK_CLOSE_REASON = "e2ee_ws_seq_fallback"

    internal fun wsDecryptFailureCloseReason(useSeq: Boolean, seq: Long): String {
        return if (useSeq && seq == 0L) WS_SEQ_FALLBACK_CLOSE_REASON else "e2ee_decrypt_failed"
    }

    fun isWsE2eeAuthCloseReason(code: Int, reason: String?): Boolean {
        if (code == 4001 || code == 4003) return true
        if (code != 1008) return false
        val normalized = reason?.trim()?.lowercase().orEmpty()
        return normalized.isNotEmpty() && normalized in wsE2eeAuthCloseReasons
    }

    fun parseRetryAfterSeconds(rawHeader: String?, defaultSeconds: Long = 60L): Long {
        val parsed = rawHeader?.trim()?.toLongOrNull()
        val effective = if (parsed != null && parsed > 0L) parsed else defaultSeconds
        return effective.coerceIn(1L, 120L)
    }

    enum class OuterTransientRateLimitKind {
        /** Relay-layer backpressure (`tunnel_busy`, `tunnel_ip_busy`, `tunnel_rate_limited`): pre-gateway, safe for any method. */
        RELAY_BACKPRESSURE,
        /** Gateway E2EE large-RPC backpressure (`e2ee_rpc_busy`): safe for idempotent methods only. */
        GATEWAY_RPC_BUSY
    }

    internal const val MAX_TRANSIENT_RATE_LIMIT_RETRIES = 4

    /**
     * Lightweight per-host adaptive pacer activated briefly after transient relay/E2EE 429 responses.
     * Zero overhead in steady state; when active, spaces outbound E2EE dispatches (~22 req/s) so
     * unbundled Vite/Next DevPreview ESM waterfalls glide cleanly through legacy 30 req/s relays.
     */
    internal class RelayBurstPacer {
        companion object {
            const val PACING_WINDOW_MS = 3_500L
            const val SLOT_INTERVAL_MS = 45L
            const val INITIAL_PAUSE_MS = 140L
            const val MAX_QUEUE_HORIZON_MS = 6_000L
            private const val MAX_TRACKED_HOSTS = 32
        }

        private data class HostState(
            var pacedUntilMs: Long,
            var nextSlotMs: Long
        )

        private val lock = Any()
        private val states = LinkedHashMap<String, HostState>()

        fun recordThrottle(host: String, nowMs: Long = System.currentTimeMillis()) {
            val clean = ConnectionManager.extractHost(host)
            if (clean.isEmpty() || ConnectionManager.isLanHost(clean) || ConnectionManager.isTailscaleHost(clean)) {
                return
            }
            synchronized(lock) {
                if (states.size >= MAX_TRACKED_HOSTS && !states.containsKey(clean)) {
                    val it = states.entries.iterator()
                    while (it.hasNext()) {
                        if (it.next().value.pacedUntilMs <= nowMs) it.remove()
                    }
                    if (states.size >= MAX_TRACKED_HOSTS) {
                        val oldestKey = states.entries.minByOrNull { it.value.pacedUntilMs }?.key
                        if (oldestKey != null) states.remove(oldestKey)
                    }
                }
                val prev = states[clean]
                val pacedUntil = maxOf(prev?.pacedUntilMs ?: 0L, nowMs + PACING_WINDOW_MS)
                val minNext = nowMs + INITIAL_PAUSE_MS
                val maxNext = nowMs + MAX_QUEUE_HORIZON_MS
                val nextSlot = maxOf(prev?.nextSlotMs ?: 0L, minNext).coerceAtMost(maxNext)
                states[clean] = HostState(pacedUntil, nextSlot)
            }
        }

        fun reserveDelayMs(host: String, nowMs: Long = System.currentTimeMillis()): Long {
            val clean = ConnectionManager.extractHost(host)
            if (clean.isEmpty()) return 0L
            synchronized(lock) {
                val st = states[clean] ?: return 0L
                if (nowMs >= st.pacedUntilMs) {
                    states.remove(clean)
                    return 0L
                }
                val maxHorizon = nowMs + MAX_QUEUE_HORIZON_MS
                val slot = maxOf(nowMs, st.nextSlotMs).coerceAtMost(maxHorizon)
                st.nextSlotMs = (slot + SLOT_INTERVAL_MS).coerceAtMost(maxHorizon)
                return (slot - nowMs).coerceAtLeast(0L)
            }
        }

        fun clearAll() {
            synchronized(lock) { states.clear() }
        }
    }

    internal val relayBurstPacer = RelayBurstPacer()

    internal fun extractOuterErrorCode(mgyErrorHeader: String?, bodySnippet: String?): String {
        val hdr = mgyErrorHeader?.trim()?.lowercase().orEmpty()
        if (hdr.isNotEmpty()) return hdr
        if (!bodySnippet.isNullOrBlank()) {
            runCatching {
                val obj = JSONObject(bodySnippet)
                val err = obj.optString("error", "").trim().lowercase()
                if (err.isNotEmpty()) return err
            }
        }
        return ""
    }

    internal fun classifyOuterTransientRateLimit(
        statusCode: Int,
        mgyErrorHeader: String?,
        bodySnippet: String?
    ): OuterTransientRateLimitKind? {
        if (statusCode != 429) return null
        val code = extractOuterErrorCode(mgyErrorHeader, bodySnippet)
        if (code.isNotEmpty()) {
            return when (code) {
                "tunnel_busy", "tunnel_ip_busy", "tunnel_rate_limited" -> OuterTransientRateLimitKind.RELAY_BACKPRESSURE
                "e2ee_rpc_busy" -> OuterTransientRateLimitKind.GATEWAY_RPC_BUSY
                "e2ee_decrypt_rate_limited", "tunnel_quota_exceeded" -> null
                else -> null
            }
        }
        val lower = bodySnippet?.take(256)?.lowercase().orEmpty()
        if (lower.contains("e2ee_decrypt_rate_limited") || lower.contains("tunnel_quota_exceeded")) {
            return null
        }
        if (lower.contains("tunnel_busy") || lower.contains("tunnel_ip_busy") || lower.contains("tunnel_rate_limited")) {
            return OuterTransientRateLimitKind.RELAY_BACKPRESSURE
        }
        if (lower.contains("e2ee_rpc_busy")) {
            return OuterTransientRateLimitKind.GATEWAY_RPC_BUSY
        }
        return null
    }

    internal fun transientRateLimitBackoffMs(
        attempt: Int,
        retryAfterHeader: String? = null,
        jitterUnit: Double = secureRandom.nextDouble()
    ): Long {
        val bases = longArrayOf(220L, 450L, 850L, 1350L)
        val idx = attempt.coerceIn(0, bases.lastIndex)
        val clampedJitter = jitterUnit.coerceIn(0.0, 1.0)
        var delayMs = bases[idx] + (clampedJitter * 250.0).toLong()
        val parsedSec = retryAfterHeader?.trim()?.toLongOrNull()
        if (parsedSec != null && parsedSec > 1L) {
            delayMs = maxOf(delayMs, (parsedSec * 1000L).coerceAtMost(2500L))
        }
        return delayMs.coerceAtMost(2500L)
    }

    internal fun isIdempotentForTransientRetry(request: Request): Boolean {
        if (request.body?.isOneShot() == true) return false
        val method = request.method.uppercase()
        if (method == "GET" || method == "HEAD" || method == "OPTIONS") return true
        if (!request.header("X-Client-Message-Id").isNullOrBlank()) return true
        if (!request.header("Idempotency-Key").isNullOrBlank()) return true
        val path = request.url.encodedPath
        if (path.endsWith("/api/v1/attachments")) return true
        return path.endsWith("/GetAllCascadeTrajectories") ||
            path.endsWith("/GetCascadeTrajectory") ||
            path.endsWith("/GetCascadeTrajectorySteps") ||
            path.endsWith("/GetAuthStatus") ||
            path.endsWith("/GetCascadeNuxes") ||
            path.endsWith("/GetUserStatus") ||
            path.endsWith("/SearchConversations") ||
            path.endsWith("/GetModelConfigs") ||
            path.endsWith("/GetAvailableCascadePlugins") ||
            path.endsWith("/GetMcpServerStates")
    }

    fun isDecryptRateLimitedResponse(
        statusCode: Int,
        mgyErrorHeader: String?,
        bodySnippet: String?
    ): Boolean {
        if (statusCode != 429) return false
        if (mgyErrorHeader?.trim().equals("e2ee_decrypt_rate_limited", ignoreCase = true)) {
            return true
        }
        return bodySnippet?.contains("e2ee_decrypt_rate_limited", ignoreCase = true) == true
    }

    private fun decryptRateLimitKey(host: String, deviceId: String): String {
        val cleanHost = ConnectionManager.extractHost(host)
        val cleanDev = deviceId.trim()
        return "$cleanHost|$cleanDev"
    }

    fun recordDecryptRateLimit(
        host: String,
        deviceId: String,
        retryAfterSeconds: Long,
        nowMs: Long = System.currentTimeMillis()
    ): Long {
        val cleanSec = retryAfterSeconds.coerceIn(1L, 120L)
        val key = decryptRateLimitKey(host, deviceId)
        if (key == "|") return cleanSec
        val untilMs = nowMs + cleanSec * 1000L
        decryptRateLimitUntilMs.merge(key, untilMs) { oldVal, newVal -> maxOf(oldVal, newVal) }
        return cleanSec
    }

    fun remainingDecryptRateLimitMs(
        host: String,
        deviceId: String,
        nowMs: Long = System.currentTimeMillis()
    ): Long {
        val key = decryptRateLimitKey(host, deviceId)
        val until = decryptRateLimitUntilMs[key] ?: return 0L
        val rem = until - nowMs
        if (rem <= 0L) {
            decryptRateLimitUntilMs.remove(key, until)
            return 0L
        }
        return rem
    }

    fun clearDecryptRateLimits() {
        decryptRateLimitUntilMs.clear()
    }

    internal fun buildSyntheticDecryptRateLimitResponse(request: Request, remainingMs: Long): Response {
        val retryAfterSec = ((remainingMs + 999L) / 1000L).coerceIn(1L, 120L)
        val bodyBytes = """{"error":"e2ee_decrypt_rate_limited"}""".toByteArray(Charsets.UTF_8)
        return Response.Builder()
            .request(request)
            .protocol(Protocol.HTTP_1_1)
            .code(429)
            .message("Too Many Requests")
            .header("Content-Type", "application/json; charset=utf-8")
            .header("Cache-Control", "no-store")
            .header("X-Mgy-Error", "e2ee_decrypt_rate_limited")
            .header("Retry-After", retryAfterSec.toString())
            .body(bodyBytes.toResponseBody("application/json; charset=utf-8".toMediaType()))
            .build()
    }

    fun isRelayHost(host: String): Boolean {
        val clean = ConnectionManager.extractHost(host)
        if (clean.isEmpty() || ConnectionManager.isLanHost(clean) || ConnectionManager.isTailscaleHost(clean)) {
            return false
        }
        if (clean.startsWith("r-")) return true
        return e2eeRequiredHosts.contains(clean)
    }

    fun isReady(prefs: PreferencesManager): Boolean {
        val devId = prefs.deviceId?.trim()
        val key = decodeDeviceKey(prefs)
        return !devId.isNullOrEmpty() && key != null
    }

    fun decodeDeviceKey(prefs: PreferencesManager): ByteArray? {
        val rawB64 = prefs.e2eeKeyB64?.trim()?.takeIf { it.isNotEmpty() } ?: return null
        val bytes = decodeBase64Flexible(rawB64) ?: return null
        return if (bytes.size == 32) bytes else null
    }

    /**
     * Returns true whenever a request to `(scheme, host, path)` MUST be E2EE-wrapped regardless of
     * whether local E2EE credentials are currently available. Callers MUST fail closed when this
     * returns true and [isReady] is false — never fall back to plaintext over an untrusted relay.
     */
    fun requiresEncryption(scheme: String, host: String, path: String): Boolean {
        if (!scheme.equals("https", ignoreCase = true) && !scheme.equals("wss", ignoreCase = true)) {
            return false
        }
        val hasTraversal = path.contains("..") || path.contains("%2e", ignoreCase = true)
        if (!hasTraversal && (path == "/healthz" || path == "/api/v1/e2ee" || path.startsWith("/api/v1/e2ee/"))) {
            return false
        }
        return isRelayHost(host)
    }

    fun shouldEncrypt(scheme: String, host: String, path: String, prefs: PreferencesManager): Boolean {
        if (!isReady(prefs)) return false
        return requiresEncryption(scheme, host, path)
    }

    fun base64UrlEncode(data: ByteArray): String =
        java.util.Base64.getUrlEncoder().withoutPadding().encodeToString(data)

    fun decodeBase64Flexible(raw: String): ByteArray? {
        val trimmed = raw.trim()
        if (trimmed.isEmpty()) return null
        val compact = buildString(trimmed.length) {
            for (ch in trimmed) {
                if (!ch.isWhitespace()) append(ch)
            }
        }
        if (compact.isEmpty()) return null
        val std = compact.replace('-', '+').replace('_', '/')
        val padded = when (std.length % 4) {
            0 -> std
            2 -> "$std=="
            3 -> "$std="
            else -> return null
        }
        return try {
            java.util.Base64.getDecoder().decode(padded)
        } catch (_: Exception) {
            null
        }
    }

    private fun toUnsigned32Bytes(bi: BigInteger): ByteArray {
        val raw = bi.toByteArray()
        val out = ByteArray(32)
        when {
            raw.size == 32 -> System.arraycopy(raw, 0, out, 0, 32)
            raw.size > 32 -> System.arraycopy(raw, raw.size - 32, out, 0, 32)
            else -> System.arraycopy(raw, 0, out, 32 - raw.size, raw.size)
        }
        return out
    }

    fun generateEphemeralKeyPair(): Pair<KeyPair, String> {
        val kpg = KeyPairGenerator.getInstance("EC")
        kpg.initialize(ECGenParameterSpec("secp256r1"), secureRandom)
        val kp = kpg.generateKeyPair()
        val pub = kp.public as ECPublicKey
        val w = pub.w
        val sec1 = ByteArray(65)
        sec1[0] = 0x04
        System.arraycopy(toUnsigned32Bytes(w.affineX), 0, sec1, 1, 32)
        System.arraycopy(toUnsigned32Bytes(w.affineY), 0, sec1, 33, 32)
        return kp to base64UrlEncode(sec1)
    }

    fun sharedSecret(privateKey: PrivateKey, peerPubB64: String): ByteArray {
        val raw = decodeBase64Flexible(peerPubB64)
            ?: throw IllegalArgumentException("invalid peer pubkey base64")
        if (raw.size != 65 || raw[0] != 0x04.toByte()) {
            throw IllegalArgumentException("invalid uncompressed P-256 pubkey length=${raw.size}")
        }
        val x = BigInteger(1, raw.copyOfRange(1, 33))
        val y = BigInteger(1, raw.copyOfRange(33, 65))
        val pubSpec = ECPublicKeySpec(ECPoint(x, y), p256Params)
        val peerPub = KeyFactory.getInstance("EC").generatePublic(pubSpec)
        val ka = KeyAgreement.getInstance("ECDH")
        ka.init(privateKey)
        ka.doPhase(peerPub, true)
        return ka.generateSecret()
    }

    fun hkdfSha256(ikm: ByteArray, salt: ByteArray, info: ByteArray): ByteArray {
        val effectiveSalt = if (salt.isEmpty()) ByteArray(32) else salt
        val extract = Mac.getInstance("HmacSHA256")
        extract.init(SecretKeySpec(effectiveSalt, "HmacSHA256"))
        val prk = extract.doFinal(ikm)

        val expand = Mac.getInstance("HmacSHA256")
        expand.init(SecretKeySpec(prk, "HmacSHA256"))
        expand.update(info)
        expand.update(0x01.toByte())
        return expand.doFinal()
    }

    fun derivePairKey(sharedSecret: ByteArray, clientPubB64: String, gatewayPubB64: String): ByteArray {
        val info = "pair:${clientPubB64.trim()}:${gatewayPubB64.trim()}".toByteArray(Charsets.UTF_8)
        return hkdfSha256(sharedSecret, PAIR_SALT, info)
    }

    fun deriveDeviceKey(sharedSecret: ByteArray, salt: ByteArray, deviceId: String): ByteArray {
        val info = "mgy-e2ee-device-v1:${deviceId.trim()}".toByteArray(Charsets.UTF_8)
        return hkdfSha256(sharedSecret, salt, info)
    }

    fun frameAad(deviceId: String, direction: String): ByteArray =
        "mgy-e2ee-v1:${deviceId.trim()}:$direction".toByteArray(Charsets.UTF_8)

    fun frameSeqAad(deviceId: String, direction: String, seq: Long): ByteArray =
        "mgy-e2ee-v1:${deviceId.trim()}:$direction:$seq".toByteArray(Charsets.UTF_8)

    fun pairFrameAad(clientPubB64: String, direction: String): ByteArray =
        "mgy-e2ee-pair-v1:${clientPubB64.trim()}:$direction".toByteArray(Charsets.UTF_8)

    fun encrypt(key: ByteArray, plaintext: ByteArray, aad: ByteArray): ByteArray {
        require(key.size == 32) { "invalid AES-256 key size" }
        val nonce = ByteArray(12)
        secureRandom.nextBytes(nonce)
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.ENCRYPT_MODE, SecretKeySpec(key, "AES"), GCMParameterSpec(128, nonce))
        cipher.updateAAD(aad)
        val ct = cipher.doFinal(plaintext)
        val out = ByteArray(nonce.size + ct.size)
        System.arraycopy(nonce, 0, out, 0, nonce.size)
        System.arraycopy(ct, 0, out, nonce.size, ct.size)
        return out
    }

    fun decrypt(key: ByteArray, frame: ByteArray, aad: ByteArray): ByteArray {
        require(key.size == 32) { "invalid AES-256 key size" }
        if (frame.size < 28) throw IllegalArgumentException("e2ee frame too short")
        val nonce = frame.copyOfRange(0, 12)
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.DECRYPT_MODE, SecretKeySpec(key, "AES"), GCMParameterSpec(128, nonce))
        cipher.updateAAD(aad)
        return cipher.doFinal(frame, 12, frame.size - 12)
    }

    fun deriveAndSaveDeviceKey(
        privateKey: PrivateKey,
        gatewayPubB64: String,
        saltB64: String,
        deviceId: String,
        prefs: PreferencesManager
    ): Boolean {
        return try {
            val salt = decodeBase64Flexible(saltB64) ?: return false
            if (salt.isEmpty()) return false
            val shared = sharedSecret(privateKey, gatewayPubB64)
            val devKey = deriveDeviceKey(shared, salt, deviceId)
            prefs.e2eeKeyB64 = base64UrlEncode(devKey)
            clearDecryptRateLimits()
            true
        } catch (e: Exception) {
            Log.w(TAG, "deriveAndSaveDeviceKey failed: ${e.message}")
            false
        }
    }

    /**
     * Encrypts a pairing JSON payload into the `POST /api/v1/e2ee/pair` outer envelope.
     */
    fun encryptPairEnvelope(
        pairBodyBytes: ByteArray,
        gatewayPubB64: String
    ): Triple<KeyPair, String, String> {
        val (kp, clientPubB64) = generateEphemeralKeyPair()
        val shared = sharedSecret(kp.private, gatewayPubB64)
        val pairKey = derivePairKey(shared, clientPubB64, gatewayPubB64)
        val cipherBytes = encrypt(pairKey, pairBodyBytes, pairFrameAad(clientPubB64, "c2s"))
        val env = JSONObject().apply {
            put("client_pub", clientPubB64)
            put("ciphertext", Base64.encodeToString(cipherBytes, Base64.NO_WRAP))
        }
        return Triple(kp, clientPubB64, env.toString())
    }

    /**
     * Decrypts the response from `POST /api/v1/e2ee/pair` into `(statusCode, rawBodyJson)`.
     */
    fun decryptPairEnvelope(
        outerJson: String,
        privateKey: PrivateKey,
        clientPubB64: String,
        gatewayPubB64: String
    ): Pair<Int, String> {
        val outerObj = JSONObject(outerJson)
        val cipherB64 = outerObj.getString("ciphertext")
        val cipherBytes = decodeBase64Flexible(cipherB64)
            ?: throw IOException("invalid pair ciphertext base64")
        val shared = sharedSecret(privateKey, gatewayPubB64)
        val pairKey = derivePairKey(shared, clientPubB64, gatewayPubB64)
        val plain = decrypt(pairKey, cipherBytes, pairFrameAad(clientPubB64, "s2c"))
        val wrapped = JSONObject(String(plain, Charsets.UTF_8))
        val status = wrapped.optInt("status", 200)
        val bodyStr = wrapped.opt("body")?.toString() ?: "{}"
        return status to bodyStr
    }

    /**
     * Silently upgrades an already-paired pre-1.2.5 Android device to E2EE over LAN or legacy CF Tunnel
     * without requiring a QR re-scan.
     */
    fun silentUpgradeIfNeeded(
        reachableBaseUrl: String,
        prefs: PreferencesManager,
        httpClient: OkHttpClient,
        connectionManager: ConnectionManager? = null
    ) {
        if (isReady(prefs)) return
        val token = prefs.deviceToken?.trim()?.takeIf { it.isNotEmpty() } ?: return
        val now = System.currentTimeMillis()
        if (now - lastUpgradeAttemptMs.get() < 60_000L) return
        if (!upgradeInFlight.compareAndSet(false, true)) return
        lastUpgradeAttemptMs.set(now)

        val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
        val targetProfileId = GatewayProfileStore.sharedOrNull()?.activeProfileId ?: prefs.savedActiveProfileId

        try {
            val cleanBase = reachableBaseUrl.trim().trimEnd('/')
            // Never transmit plaintext Authorization: Bearer or trust unencrypted cloud_url over an untrusted relay.
            if (isRelayHost(ConnectionManager.extractHost(cleanBase))) {
                Log.w(TAG, "Refusing plaintext silent E2EE upgrade over relay host")
                return
            }
            val (kp, clientPubB64) = generateEphemeralKeyPair()
            val bodyJson = JSONObject().put("client_pub", clientPubB64).toString()
            val req = Request.Builder()
                .url("$cleanBase/api/v1/auth/e2ee/upgrade")
                .header("Authorization", "Bearer $token")
                .post(bodyJson.toRequestBody("application/json; charset=utf-8".toMediaType()))
                .build()
            httpClient.newCall(req).execute().use { resp ->
                if (!resp.isSuccessful) return
                val respStr = resp.body?.string().orEmpty()
                if (respStr.isBlank()) return
                val obj = JSONObject(respStr)
                val deviceId = obj.optString("device_id").trim()
                val gwPub = obj.optString("gateway_pub").trim()
                val saltB64 = obj.optString("e2ee_salt").trim()
                val cloudUrl = obj.optString("cloud_url").trim().trimEnd('/')
                if (deviceId.isEmpty() || gwPub.isEmpty() || saltB64.isEmpty()) return

                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch ||
                    prefs.deviceToken?.trim() != token
                ) {
                    Log.d(TAG, "Silent E2EE upgrade discarded after gateway switch or token change")
                    return
                }

                prefs.deviceId = deviceId
                if (deriveAndSaveDeviceKey(kp.private, gwPub, saltB64, deviceId, prefs)) {
                    if (!targetProfileId.isNullOrBlank()) {
                        prefs.writeProfileCredentials(
                            profileId = targetProfileId,
                            deviceToken = token,
                            deviceId = deviceId,
                            e2eeKeyB64 = prefs.e2eeKeyB64
                        )
                    }
                    if (cloudUrl.isNotEmpty()) {
                        ConnectionManager.applyAdvertisedCloudUrl(
                            rawHeader = cloudUrl,
                            prefs = prefs,
                            trustedByE2ee = true,
                            connectionManager = connectionManager
                        )
                    }
                    Log.i(TAG, "Silent E2EE upgrade succeeded for device $deviceId")
                }
            }
        } catch (e: Exception) {
            Log.d(TAG, "Silent E2EE upgrade skipped/deferred: ${e.message}")
        } finally {
            upgradeInFlight.set(false)
        }
    }

    /**
     * Streams a Binary v2 E2EE request frame (`[0x01][metaLen][metaJSON][body]`) directly through
     * AES-256-GCM into [outputFile] in 64 KiB chunks so 64 MB video uploads consume < 256 KiB heap
     * instead of holding 3x copies (raw + plaintext + ciphertext ≈ 192 MB) in memory.
     */
    internal fun streamEncryptBinaryRequestToFile(
        key: ByteArray,
        aad: ByteArray,
        metaJson: ByteArray,
        body: RequestBody,
        outputFile: File
    ) {
        val nonce = ByteArray(12).also { secureRandom.nextBytes(it) }
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.ENCRYPT_MODE, SecretKeySpec(key, "AES"), GCMParameterSpec(128, nonce))
        cipher.updateAAD(aad)

        val header = ByteArray(1 + 4 + metaJson.size).also { h ->
            h[0] = FRAME_BIN_RAW
            val metaLen = metaJson.size
            h[1] = ((metaLen ushr 24) and 0xFF).toByte()
            h[2] = ((metaLen ushr 16) and 0xFF).toByte()
            h[3] = ((metaLen ushr 8) and 0xFF).toByte()
            h[4] = (metaLen and 0xFF).toByte()
            System.arraycopy(metaJson, 0, h, 5, metaLen)
        }

        FileOutputStream(outputFile).buffered(64 * 1024).use { fos ->
            fos.write(nonce)
            cipher.update(header)?.takeIf { it.isNotEmpty() }?.let { fos.write(it) }

            val chunkBuf = ByteArray(64 * 1024)
            val cipherSink = object : Sink {
                override fun write(source: Buffer, byteCount: Long) {
                    var remaining = byteCount
                    while (remaining > 0L) {
                        val toRead = minOf(remaining, chunkBuf.size.toLong()).toInt()
                        val n = source.read(chunkBuf, 0, toRead)
                        if (n <= 0) break
                        cipher.update(chunkBuf, 0, n)?.takeIf { it.isNotEmpty() }?.let { fos.write(it) }
                        remaining -= n
                    }
                }
                override fun flush() { fos.flush() }
                override fun timeout(): Timeout = Timeout.NONE
                override fun close() {}
            }
            val bufferedSink = cipherSink.buffer()
            body.writeTo(bufferedSink)
            bufferedSink.flush()

            cipher.doFinal()?.takeIf { it.isNotEmpty() }?.let { fos.write(it) }
            fos.flush()
        }
    }
}

/** Optional OkHttp Request tag carrying a wire-level upload progress callback (0f..0.95f). */
class E2eeUploadProgressTag(val onProgress: (Float) -> Unit)

/** Optional OkHttp Request tag carrying a wire-level encrypted download progress callback (0f..0.95f). */
class E2eeDownloadProgressTag(val onProgress: (progress: Float, written: Long, total: Long) -> Unit)

/**
 * Optional OkHttp Request tag carrying an isolated [com.antigravity.mobile.data.model.GatewayRequestContext]
 * so requests to inactive gateways (summary peeks, multi-gateway push sync, lock-screen actions)
 * encrypt/authenticate strictly with that gateway's credentials without reading or mutating global prefs.
 */
class E2eeContextTag(val context: com.antigravity.mobile.data.model.GatewayRequestContext)

/**
 * Transparent OkHttp interceptor that encrypts outgoing HTTP requests targeting E2EE relay hosts
 * into `POST /api/v1/e2ee/rpc` and decrypts responses back into normal OkHttp `Response` objects.
 * Also auto-recovers on `HTTP 426 e2ee_required` for custom-domain relay nodes.
 */
class E2eeTransportInterceptor(
    private val prefs: PreferencesManager,
    private val connectionManager: ConnectionManager? = null,
    private val cacheDir: File? = null
) : Interceptor {
    private val octetMediaType = "application/octet-stream".toMediaType()

    override fun intercept(chain: Interceptor.Chain): Response {
        val original = chain.request()
        val url = original.url
        val ctx = original.tag(E2eeContextTag::class.java)?.context
        val reqEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch

        val requiresEnc = if (ctx != null) {
            ctx.requiresEncryption(url.scheme, url.host, url.encodedPath)
        } else {
            E2eeCrypto.requiresEncryption(url.scheme, url.host, url.encodedPath)
        }
        if (requiresEnc) {
            val e2eeReady = ctx?.isE2eeReady ?: E2eeCrypto.isReady(prefs)
            if (!e2eeReady) {
                throw IOException("E2EE credentials missing; refusing plaintext request to relay host ${url.host}")
            }
            return executeEncryptedGuarded(chain, original, forceLegacyJson = false, explicitCtx = ctx, reqEpoch = reqEpoch)
        }
        val resp = chain.proceed(original)
        E2eeCrypto.observeServerCapabilities(resp, url.host)
        val e2eeReady = ctx?.isE2eeReady ?: E2eeCrypto.isReady(prefs)
        if (resp.code == 426 &&
            e2eeReady &&
            url.isHttps &&
            !ConnectionManager.isLanHost(url.host) &&
            !ConnectionManager.isTailscaleHost(url.host) &&
            !url.encodedPath.startsWith("/api/v1/e2ee/")
        ) {
            resp.close()
            if (ctx == null && com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == reqEpoch) {
                E2eeCrypto.markHostRequiresE2ee(url.host)
                GatewayProfileStore.sharedOrNull()?.markActiveE2eeHost(url.host)
            }
            return executeEncryptedGuarded(chain, original, forceLegacyJson = false, explicitCtx = ctx, reqEpoch = reqEpoch)
        }
        return resp
    }

    private fun executeEncryptedGuarded(
        chain: Interceptor.Chain,
        original: Request,
        forceLegacyJson: Boolean,
        explicitCtx: com.antigravity.mobile.data.model.GatewayRequestContext? = null,
        reqEpoch: Long = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
    ): Response {
        return try {
            executeEncrypted(
                chain = chain,
                original = original,
                forceLegacyJson = forceLegacyJson,
                explicitCtx = explicitCtx,
                reqEpoch = reqEpoch
            )
        } catch (e: IOException) {
            throw e
        } catch (e: Exception) {
            // OkHttp's AsyncCall rethrows non-IOException Throwables uncaught on Dispatcher worker
            // threads, killing the app process. Always uphold Interceptor's IOException contract.
            throw IOException("E2EE transport error: ${e.message ?: e.javaClass.simpleName}", e)
        }
    }

    private fun sleepInterruptibleForRetry(
        chain: Interceptor.Chain,
        delayMs: Long,
        explicitCtx: com.antigravity.mobile.data.model.GatewayRequestContext?,
        reqEpoch: Long
    ) {
        if (delayMs <= 0L) return
        var remaining = delayMs
        while (remaining > 0L) {
            if (chain.call().isCanceled()) {
                throw IOException("Canceled")
            }
            if (explicitCtx == null && com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != reqEpoch) {
                throw IOException("Gateway switched during E2EE request")
            }
            val step = minOf(remaining, 50L)
            try {
                Thread.sleep(step)
            } catch (ie: InterruptedException) {
                Thread.currentThread().interrupt()
                throw IOException("Interrupted during E2EE backoff", ie)
            }
            remaining -= step
        }
    }

    private fun executeEncrypted(
        chain: Interceptor.Chain,
        original: Request,
        forceLegacyJson: Boolean,
        explicitCtx: com.antigravity.mobile.data.model.GatewayRequestContext? = null,
        reqEpoch: Long = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch,
        retriedClockSkew: Boolean = false,
        rateLimitRetryAttempt: Int = 0
    ): Response {
        val url = original.url
        if (explicitCtx == null &&
            (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != reqEpoch ||
                com.antigravity.mobile.data.model.GatewayRuntimeState.isOriginOwnedByInactiveProfile(url.toString()))
        ) {
            throw IOException("Gateway switched during E2EE request")
        }
        val deviceId = (explicitCtx?.deviceId ?: prefs.deviceId)?.trim()?.takeIf { it.isNotEmpty() }
            ?: throw IOException("E2EE device_id missing")
        val key = (explicitCtx?.e2eeKey ?: E2eeCrypto.decodeDeviceKey(prefs))
            ?: throw IOException("E2EE device key missing")
        val tokenForAuth = (explicitCtx?.deviceToken ?: prefs.deviceToken)?.trim()?.takeIf { it.isNotEmpty() }

        val remainingCooldownMs = E2eeCrypto.remainingDecryptRateLimitMs(url.host, deviceId)
        if (remainingCooldownMs > 0L) {
            return E2eeCrypto.buildSyntheticDecryptRateLimitResponse(original, remainingCooldownMs)
        }
        val paceDelayMs = E2eeCrypto.relayBurstPacer.reserveDelayMs(url.host)
        if (paceDelayMs > 0L) {
            sleepInterruptibleForRetry(chain, paceDelayMs, explicitCtx, reqEpoch)
        }
        val pathWithQuery = buildString {
            append(url.encodedPath.ifEmpty { "/" })
            val q = url.encodedQuery
            if (!q.isNullOrEmpty()) {
                append('?').append(q)
            }
        }

        val headersJson = JSONObject()
        var hasAuth = false
        for (i in 0 until original.headers.size) {
            val name = original.headers.name(i)
            if (name.equals("Accept-Encoding", ignoreCase = true)) continue
            if (name.equals(CloudflareAccessAuth.HEADER_CLIENT_ID, ignoreCase = true)) continue
            if (name.equals(CloudflareAccessAuth.HEADER_CLIENT_SECRET, ignoreCase = true)) continue
            if (name.equals("Authorization", ignoreCase = true)) hasAuth = true
            headersJson.put(name, original.headers.value(i))
        }
        if (!hasAuth && tokenForAuth != null) {
            headersJson.put("Authorization", "Bearer $tokenForAuth")
        }

        val progressTag = original.tag(E2eeUploadProgressTag::class.java)
        val bodyLength = runCatching { original.body?.contentLength() ?: 0L }.getOrDefault(0L)
        val canStreamBinary = !forceLegacyJson &&
            original.body != null &&
            E2eeCrypto.supportsBinaryRequest(url.host) &&
            (progressTag != null || bodyLength >= 2L * 1024L * 1024L)

        val tsMs = E2eeCrypto.adjustedTimestampMs(url.host)
        val reqId = E2eeCrypto.generateRequestId()
        var tempEncFile: File? = null
        val useBinaryFrame: Boolean
        val outerBody: RequestBody

        if (canStreamBinary) {
            val reqBody = original.body!!
            reqBody.contentType()?.toString()?.let { ct ->
                if (!headersJson.has("Content-Type")) {
                    headersJson.put("Content-Type", ct)
                }
            }
            val metaJson = JSONObject().apply {
                put("m", original.method.uppercase())
                put("p", pathWithQuery)
                if (headersJson.length() > 0) put("h", headersJson)
                put("ts", tsMs)
                put("id", reqId)
            }.toString().toByteArray(Charsets.UTF_8)

            val tmpDir = cacheDir?.takeIf { it.exists() || it.mkdirs() }
            val encFile = File.createTempFile("mgy-e2ee-up-", ".bin", tmpDir)
            try {
                E2eeCrypto.streamEncryptBinaryRequestToFile(
                    key = key,
                    aad = E2eeCrypto.frameAad(deviceId, "c2s"),
                    metaJson = metaJson,
                    body = reqBody,
                    outputFile = encFile
                )
            } catch (t: Throwable) {
                runCatching { encFile.delete() }
                throw t
            }
            tempEncFile = encFile
            useBinaryFrame = true
            val totalEnc = encFile.length()
            outerBody = object : RequestBody() {
                override fun contentType() = octetMediaType
                override fun contentLength() = totalEnc
                override fun writeTo(sink: BufferedSink) {
                    FileInputStream(encFile).use { fis ->
                        val buf = ByteArray(32 * 1024)
                        var sent = 0L
                        while (true) {
                            val n = fis.read(buf)
                            if (n <= 0) break
                            sink.write(buf, 0, n)
                            sent += n
                            if (progressTag != null && totalEnc > 0L) {
                                progressTag.onProgress(((sent.toFloat() / totalEnc.toFloat()) * 0.95f).coerceIn(0f, 0.95f))
                            }
                        }
                    }
                }
            }
        } else {
            var rawBodyBytes: ByteArray? = null
            original.body?.let { reqBody ->
                val buf = Buffer()
                reqBody.writeTo(buf)
                val bytes = buf.readByteArray()
                if (bytes.isNotEmpty()) {
                    rawBodyBytes = bytes
                }
                reqBody.contentType()?.toString()?.let { ct ->
                    if (!headersJson.has("Content-Type")) {
                        headersJson.put("Content-Type", ct)
                    }
                }
            }

            useBinaryFrame = !forceLegacyJson && rawBodyBytes != null && E2eeCrypto.supportsBinaryRequest(url.host)
            val plaintext: ByteArray = if (useBinaryFrame) {
                val metaJson = JSONObject().apply {
                    put("m", original.method.uppercase())
                    put("p", pathWithQuery)
                    if (headersJson.length() > 0) put("h", headersJson)
                    put("ts", tsMs)
                    put("id", reqId)
                }.toString().toByteArray(Charsets.UTF_8)
                val body = rawBodyBytes!!
                ByteArray(1 + 4 + metaJson.size + body.size).also { frame ->
                    frame[0] = E2eeCrypto.FRAME_BIN_RAW
                    val metaLen = metaJson.size
                    frame[1] = ((metaLen ushr 24) and 0xFF).toByte()
                    frame[2] = ((metaLen ushr 16) and 0xFF).toByte()
                    frame[3] = ((metaLen ushr 8) and 0xFF).toByte()
                    frame[4] = (metaLen and 0xFF).toByte()
                    System.arraycopy(metaJson, 0, frame, 5, metaLen)
                    System.arraycopy(body, 0, frame, 5 + metaLen, body.size)
                }
            } else {
                val innerJson = JSONObject().apply {
                    put("m", original.method.uppercase())
                    put("p", pathWithQuery)
                    if (headersJson.length() > 0) put("h", headersJson)
                    rawBodyBytes?.let { put("b", Base64.encodeToString(it, Base64.NO_WRAP)) }
                    put("ts", tsMs)
                    put("id", reqId)
                }
                innerJson.toString().toByteArray(Charsets.UTF_8)
            }

            val cipherFrame = E2eeCrypto.encrypt(
                key = key,
                plaintext = plaintext,
                aad = E2eeCrypto.frameAad(deviceId, "c2s")
            )

            outerBody = if (progressTag != null && cipherFrame.isNotEmpty()) {
                object : RequestBody() {
                    override fun contentType() = octetMediaType
                    override fun contentLength() = cipherFrame.size.toLong()
                    override fun writeTo(sink: BufferedSink) {
                        val total = cipherFrame.size.toLong()
                        var offset = 0
                        val chunkSize = 32 * 1024
                        while (offset < cipherFrame.size) {
                            val len = minOf(chunkSize, cipherFrame.size - offset)
                            sink.write(cipherFrame, offset, len)
                            offset += len
                            progressTag.onProgress(((offset.toFloat() / total) * 0.95f).coerceIn(0f, 0.95f))
                        }
                    }
                }
            } else {
                cipherFrame.toRequestBody(octetMediaType)
            }
        }

        val outerUrl = url.newBuilder()
            .encodedPath("/api/v1/e2ee/rpc")
            .query(null)
            .build()
        val outerReqBuilder = Request.Builder()
            .url(outerUrl)
            .header(E2eeCrypto.HEADER_DEVICE_ID, deviceId)
            .header(E2eeCrypto.HEADER_ACCEPT_ENC, E2eeCrypto.SUPPORTED_ENC)
            .post(outerBody)
        original.tag(E2eeContextTag::class.java)?.let { ctxTag ->
            outerReqBuilder.tag(E2eeContextTag::class.java, ctxTag)
        }
        val outerReq = outerReqBuilder.build()

        val outerResp = try {
            chain.proceed(outerReq)
        } finally {
            runCatching { tempEncFile?.delete() }
        }
        if (outerResp.code != 200) {
            if (outerResp.code in 201..299) {
                val badCode = outerResp.code
                outerResp.close()
                throw IOException("Unexpected unencrypted E2EE outer status: $badCode")
            }
            if (!retriedClockSkew && outerResp.code == 401) {
                val snippet = try {
                    outerResp.peekBody(512).string()
                } catch (_: Exception) {
                    ""
                }
                val serverTs = E2eeCrypto.parseClockSkewServerTs(401, snippet)
                if (serverTs != null) {
                    outerResp.close()
                    E2eeCrypto.recordClockSkew(url.host, serverTs)
                    return executeEncrypted(
                        chain,
                        original,
                        forceLegacyJson = forceLegacyJson,
                        explicitCtx = explicitCtx,
                        reqEpoch = reqEpoch,
                        retriedClockSkew = true
                    )
                }
            }
            if (useBinaryFrame && !forceLegacyJson && outerResp.code == 400) {
                val snippet = try {
                    outerResp.peekBody(256).string().lowercase()
                } catch (_: Exception) {
                    ""
                }
                if (snippet.contains("invalid_inner_request")) {
                    outerResp.close()
                    E2eeCrypto.clearHostBinaryRequestSupport(url.host)
                    return executeEncrypted(
                        chain,
                        original,
                        forceLegacyJson = true,
                        explicitCtx = explicitCtx,
                        reqEpoch = reqEpoch,
                        retriedClockSkew = retriedClockSkew
                    )
                }
            }
            if (outerResp.code == 429) {
                val errHdr = outerResp.header("X-Mgy-Error")
                val snippet = try {
                    outerResp.peekBody(512).string()
                } catch (_: Exception) {
                    ""
                }
                if (E2eeCrypto.isDecryptRateLimitedResponse(429, errHdr, snippet)) {
                    val retrySec = E2eeCrypto.parseRetryAfterSeconds(outerResp.header("Retry-After"))
                    E2eeCrypto.recordDecryptRateLimit(url.host, deviceId, retrySec)
                    return outerResp
                }
                val transientKind = E2eeCrypto.classifyOuterTransientRateLimit(429, errHdr, snippet)
                val canRetryBody = original.body?.isOneShot() != true
                val canRetryMethod = when (transientKind) {
                    E2eeCrypto.OuterTransientRateLimitKind.RELAY_BACKPRESSURE -> canRetryBody
                    E2eeCrypto.OuterTransientRateLimitKind.GATEWAY_RPC_BUSY -> E2eeCrypto.isIdempotentForTransientRetry(original)
                    null -> false
                }
                if (transientKind != null && canRetryMethod && rateLimitRetryAttempt < E2eeCrypto.MAX_TRANSIENT_RATE_LIMIT_RETRIES) {
                    val retryAfterHdr = outerResp.header("Retry-After")
                    E2eeCrypto.relayBurstPacer.recordThrottle(url.host)
                    if (rateLimitRetryAttempt == 0 &&
                        explicitCtx == null &&
                        transientKind == E2eeCrypto.OuterTransientRateLimitKind.RELAY_BACKPRESSURE &&
                        connectionManager != null
                    ) {
                        val lanFallback = connectionManager.probeLanFastBlocking(prefs, reqEpoch, force = false)
                        if (!lanFallback.isNullOrBlank()) {
                            val lanUrl = RouteFailoverInterceptor.buildFallbackUrl(original.url, lanFallback)
                            if (lanUrl != null) {
                                val lanReq = original.newBuilder()
                                    .url(lanUrl)
                                    .removeHeader(CloudflareAccessAuth.HEADER_CLIENT_ID)
                                    .removeHeader(CloudflareAccessAuth.HEADER_CLIENT_SECRET)
                                    .build()
                                val lanResp = try {
                                    chain.proceed(lanReq)
                                } catch (_: Exception) {
                                    null
                                }
                                if (lanResp != null) {
                                    outerResp.close()
                                    return lanResp
                                }
                            }
                        }
                    }
                    outerResp.close()
                    val backoffMs = E2eeCrypto.transientRateLimitBackoffMs(
                        attempt = rateLimitRetryAttempt,
                        retryAfterHeader = retryAfterHdr
                    )
                    sleepInterruptibleForRetry(chain, backoffMs, explicitCtx, reqEpoch)
                    return executeEncrypted(
                        chain = chain,
                        original = original,
                        forceLegacyJson = forceLegacyJson,
                        explicitCtx = explicitCtx,
                        reqEpoch = reqEpoch,
                        retriedClockSkew = retriedClockSkew,
                        rateLimitRetryAttempt = rateLimitRetryAttempt + 1
                    )
                }
            }
            return outerResp
        }
        E2eeCrypto.observeServerCapabilities(outerResp, url.host)
        progressTag?.onProgress(0.95f)
        val protocol = outerResp.protocol
        val downloadProgressTag = original.tag(E2eeDownloadProgressTag::class.java)
        val plainBytes = readAndDecryptOuterResponse(
            outerResp = outerResp,
            key = key,
            aad = E2eeCrypto.frameAad(deviceId, "s2c"),
            downloadProgressTag = downloadProgressTag
        )
        if (plainBytes.isEmpty()) {
            throw IOException("E2EE response empty")
        }

        val statusCode: Int
        val headersObj: JSONObject?
        val bodyFactory: (MediaType) -> ResponseBody
        var streamingTempFile: File? = null

        val firstByte = plainBytes[0]
        if (firstByte == E2eeCrypto.FRAME_BIN_RAW) {
            // Zero-copy slice directly over plainBytes (skipping frame-type byte + 4-byte metaLen + meta JSON).
            if (plainBytes.size < 5) {
                throw IOException("E2EE bin2 response too short")
            }
            val metaLen = ((plainBytes[1].toInt() and 0xFF) shl 24) or
                ((plainBytes[2].toInt() and 0xFF) shl 16) or
                ((plainBytes[3].toInt() and 0xFF) shl 8) or
                (plainBytes[4].toInt() and 0xFF)
            if (metaLen < 2 || 5 + metaLen > plainBytes.size) {
                throw IOException("E2EE bin2 invalid meta length=$metaLen")
            }
            val meta = JSONObject(String(plainBytes, 5, metaLen, Charsets.UTF_8))
            statusCode = meta.optInt("s", 200)
            headersObj = meta.optJSONObject("h")
            val bodyOffset = 5 + metaLen
            val bodyLength = plainBytes.size - bodyOffset
            bodyFactory = { mediaType ->
                ByteArraySliceResponseBody(mediaType, plainBytes, bodyOffset, bodyLength)
            }
        } else if (firstByte == E2eeCrypto.FRAME_BIN_FLATE) {
            val compressedLen = plainBytes.size - 1
            if (compressedLen >= STREAMING_INFLATE_THRESHOLD_BYTES && cacheDir != null) {
                val streamed = inflateBin2ToTempFile(plainBytes, 1, compressedLen, cacheDir)
                streamingTempFile = streamed.bodyFile
                statusCode = streamed.meta.optInt("s", 200)
                headersObj = streamed.meta.optJSONObject("h")
                bodyFactory = { mediaType ->
                    TempFileResponseBody(mediaType, streamed.bodyFile, streamed.bodyLength)
                }
            } else {
                val unpacked = E2eeCrypto.inflateRaw(plainBytes, 1, compressedLen)
                if (unpacked.size < 4) {
                    throw IOException("E2EE bin2 response too short")
                }
                val metaLen = ((unpacked[0].toInt() and 0xFF) shl 24) or
                    ((unpacked[1].toInt() and 0xFF) shl 16) or
                    ((unpacked[2].toInt() and 0xFF) shl 8) or
                    (unpacked[3].toInt() and 0xFF)
                if (metaLen < 2 || 4 + metaLen > unpacked.size) {
                    throw IOException("E2EE bin2 invalid meta length=$metaLen")
                }
                val meta = JSONObject(String(unpacked, 4, metaLen, Charsets.UTF_8))
                statusCode = meta.optInt("s", 200)
                headersObj = meta.optJSONObject("h")
                val bodyOffset = 4 + metaLen
                val bodyLength = unpacked.size - bodyOffset
                bodyFactory = { mediaType ->
                    ByteArraySliceResponseBody(mediaType, unpacked, bodyOffset, bodyLength)
                }
            }
        } else {
            val decoded = JSONObject(String(plainBytes, Charsets.UTF_8))
            statusCode = decoded.optInt("s", 200)
            headersObj = decoded.optJSONObject("h")
            val respBodyBytes = decoded.optString("b", "").takeIf { it.isNotEmpty() }?.let { b64 ->
                Base64.decode(b64, Base64.DEFAULT)
            } ?: ByteArray(0)
            bodyFactory = { mediaType -> respBodyBytes.toResponseBody(mediaType) }
        }

        val headerEntries = ArrayList<Pair<String, String>>()
        try {
            headersObj?.let { hObj ->
                val keys = hObj.keys()
                val canConsumeAdvertisedHeaders = statusCode in 200..299 &&
                    !ConnectionManager.isExcludedEndpointHealPath(original.url.encodedPath)
                while (keys.hasNext()) {
                    val k = keys.next()
                    val v = hObj.optString(k)
                    headerEntries.add(k to v)
                    if (canConsumeAdvertisedHeaders && k.equals("X-Antigravity-Cloud-URL", ignoreCase = true) && v.isNotBlank()) {
                        if (explicitCtx != null) {
                            GatewayProfileStore.sharedOrNull()?.updateCloudUrl(explicitCtx.profileId, v)
                        } else if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == reqEpoch) {
                            ConnectionManager.applyAdvertisedCloudUrl(
                                rawHeader = v,
                                prefs = prefs,
                                trustedByE2ee = true,
                                connectionManager = connectionManager
                            )
                        }
                    }
                    if (canConsumeAdvertisedHeaders && k.equals("X-Antigravity-Lan-URL", ignoreCase = true) && v.isNotBlank()) {
                        if (explicitCtx != null) {
                            GatewayProfileStore.sharedOrNull()?.updateLanUrl(explicitCtx.profileId, v)
                        } else if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == reqEpoch) {
                            ConnectionManager.applyAdvertisedLanUrl(
                                rawHeader = v,
                                prefs = prefs,
                                connectionManager = connectionManager
                            )
                        }
                    }
                }
            }

            return buildDecryptedResponseWithBody(
                original = original,
                protocol = protocol,
                statusCode = statusCode,
                headerEntries = headerEntries,
                fallbackMediaType = octetMediaType,
                bodyFactory = bodyFactory
            )
        } catch (e: Exception) {
            try { streamingTempFile?.delete() } catch (_: Exception) {}
            throw e
        }
    }

    internal companion object {
        private const val STREAMING_INFLATE_THRESHOLD_BYTES = 2 * 1024 * 1024
        private const val STREAMING_INFLATE_MAX_BYTES = 256L * 1024L * 1024L
        private const val MAX_BIN2_META_BYTES = 4 * 1024 * 1024
        private const val MAX_E2EE_PREALLOC_BYTES = 68L * 1024L * 1024L

        internal fun readOuterResponseBytes(
            body: ResponseBody?,
            onProgress: ((progress: Float, written: Long, total: Long) -> Unit)? = null
        ): ByteArray {
            if (body == null) return ByteArray(0)
            if (onProgress == null) {
                return body.bytes()
            }
            val totalLength = body.contentLength()
            val initialCap = if (totalLength in 1L..MAX_E2EE_PREALLOC_BYTES) {
                totalLength.toInt()
            } else {
                32 * 1024
            }
            val out = ByteArrayOutputStream(initialCap)
            val buf = ByteArray(32 * 1024)
            var readTotal = 0L
            var lastEmittedProgress = 0f
            var lastEmitNs = 0L
            body.byteStream().use { input ->
                while (true) {
                    val n = input.read(buf)
                    if (n <= 0) break
                    out.write(buf, 0, n)
                    readTotal += n
                    val rawProgress = if (totalLength > 0L) {
                        ((readTotal.toFloat() / totalLength.toFloat()) * 0.95f).coerceIn(0f, 0.95f)
                    } else {
                        0f
                    }
                    val monotonicProgress = maxOf(lastEmittedProgress, rawProgress)
                    val nowNs = System.nanoTime()
                    val shouldEmit = lastEmitNs == 0L ||
                        (nowNs - lastEmitNs >= 50_000_000L && monotonicProgress - lastEmittedProgress >= 0.005f) ||
                        (monotonicProgress - lastEmittedProgress >= 0.05f) ||
                        (totalLength > 0L && readTotal >= totalLength && monotonicProgress > lastEmittedProgress)
                    if (shouldEmit) {
                        lastEmittedProgress = monotonicProgress
                        lastEmitNs = nowNs
                        onProgress(monotonicProgress, readTotal, totalLength)
                    }
                }
            }
            return out.toByteArray()
        }

        /**
         * Reads the outer encrypted HTTP body and decrypts the AES-256-GCM frame in two separate
         * phases so network transport failures (e.g. HTTP/2 StreamResetException, SocketTimeoutException,
         * EOFException) propagate verbatim instead of being mislabeled as "E2EE response decrypt failed".
         */
        internal fun readAndDecryptOuterResponse(
            outerResp: Response,
            key: ByteArray,
            aad: ByteArray,
            downloadProgressTag: E2eeDownloadProgressTag? = null
        ): ByteArray {
            val encBytes = try {
                readOuterResponseBytes(outerResp.body, downloadProgressTag?.onProgress)
            } catch (e: IOException) {
                outerResp.close()
                throw e
            } catch (e: Exception) {
                outerResp.close()
                throw IOException("E2EE response read failed: ${e.message ?: e.javaClass.simpleName}", e)
            }
            outerResp.close()
            return try {
                E2eeCrypto.decrypt(key, encBytes, aad)
            } catch (e: Exception) {
                throw IOException("E2EE response decrypt failed: ${e.message ?: e.javaClass.simpleName}", e)
            }
        }

        internal class StreamedBin2RawResult(
            val metaBytes: ByteArray,
            val bodyFile: File,
            val bodyLength: Long
        )

        private class StreamedBin2InflateResult(
            val meta: JSONObject,
            val bodyFile: File,
            val bodyLength: Long
        )

        private fun inflateBin2ToTempFile(
            data: ByteArray,
            offset: Int,
            length: Int,
            cacheDir: File
        ): StreamedBin2InflateResult {
            val raw = inflateBin2ToTempFileRaw(data, offset, length, cacheDir)
            return try {
                val meta = JSONObject(String(raw.metaBytes, Charsets.UTF_8))
                StreamedBin2InflateResult(meta, raw.bodyFile, raw.bodyLength)
            } catch (e: Exception) {
                try { raw.bodyFile.delete() } catch (_: Exception) {}
                throw e
            }
        }

        internal fun inflateBin2ToTempFileRaw(
            data: ByteArray,
            offset: Int,
            length: Int,
            cacheDir: File
        ): StreamedBin2RawResult {
            val inflater = Inflater(true)
            if (!cacheDir.exists()) {
                cacheDir.mkdirs()
            }
            val tempFile = File.createTempFile("mgy-e2ee-resp-", ".bin", cacheDir)
            try {
                inflater.setInput(data, offset, length)
                val buf = ByteArray(16 * 1024)
                val headerBuf = ByteArray(4)
                var headerRead = 0
                var metaLen = -1
                var metaBuf: ByteArray? = null
                var metaRead = 0
                var totalInflated = 0L
                var bodyWritten = 0L

                FileOutputStream(tempFile).use { fos ->
                    while (!inflater.finished()) {
                        val n = inflater.inflate(buf)
                        if (n > 0) {
                            totalInflated += n
                            if (totalInflated > STREAMING_INFLATE_MAX_BYTES) {
                                throw IOException("E2EE inflated payload exceeded limit")
                            }
                            var pos = 0
                            if (headerRead < 4) {
                                val take = minOf(4 - headerRead, n - pos)
                                System.arraycopy(buf, pos, headerBuf, headerRead, take)
                                headerRead += take
                                pos += take
                                if (headerRead == 4) {
                                    metaLen = ((headerBuf[0].toInt() and 0xFF) shl 24) or
                                        ((headerBuf[1].toInt() and 0xFF) shl 16) or
                                        ((headerBuf[2].toInt() and 0xFF) shl 8) or
                                        (headerBuf[3].toInt() and 0xFF)
                                    if (metaLen < 2 || metaLen > MAX_BIN2_META_BYTES) {
                                        throw IOException("E2EE bin2 invalid meta length=$metaLen")
                                    }
                                    metaBuf = ByteArray(metaLen)
                                }
                            }
                            val mBuf = metaBuf
                            if (mBuf != null && metaRead < metaLen && pos < n) {
                                val take = minOf(metaLen - metaRead, n - pos)
                                System.arraycopy(buf, pos, mBuf, metaRead, take)
                                metaRead += take
                                pos += take
                            }
                            if (pos < n) {
                                val bodyChunk = n - pos
                                fos.write(buf, pos, bodyChunk)
                                bodyWritten += bodyChunk
                            }
                        } else if (inflater.needsInput() || inflater.needsDictionary()) {
                            break
                        }
                    }
                    fos.flush()
                }
                val finalMetaBuf = metaBuf
                if (headerRead < 4 || finalMetaBuf == null || metaRead < metaLen) {
                    throw IOException("E2EE bin2 response too short")
                }
                return StreamedBin2RawResult(finalMetaBuf, tempFile, bodyWritten)
            } catch (e: java.util.zip.DataFormatException) {
                try { tempFile.delete() } catch (_: Exception) {}
                throw IOException("E2EE inflate failed: ${e.message}", e)
            } catch (e: Exception) {
                try { tempFile.delete() } catch (_: Exception) {}
                throw e
            } finally {
                inflater.end()
            }
        }

        internal class ByteArraySliceResponseBody(
            private val mediaType: MediaType?,
            private val bytes: ByteArray,
            private val offset: Int,
            private val length: Int
        ) : ResponseBody() {
            override fun contentType(): MediaType? = mediaType
            override fun contentLength(): Long = length.toLong()
            override fun source(): BufferedSource =
                ByteArrayInputStream(bytes, offset, length).source().buffer()
        }

        internal class TempFileResponseBody(
            private val mediaType: MediaType?,
            private val file: File,
            private val length: Long
        ) : ResponseBody() {
            private val closed = AtomicBoolean(false)
            @Volatile private var activeSource: BufferedSource? = null

            override fun contentType(): MediaType? = mediaType
            override fun contentLength(): Long = length

            override fun source(): BufferedSource {
                activeSource?.let { return it }
                val fis = FileInputStream(file)
                val wrapping = object : ForwardingSource(fis.source()) {
                    override fun close() {
                        try {
                            super.close()
                        } finally {
                            cleanupFile()
                        }
                    }
                }.buffer()
                activeSource = wrapping
                return wrapping
            }

            override fun close() {
                try {
                    activeSource?.close()
                } catch (_: Exception) {
                } finally {
                    cleanupFile()
                }
            }

            private fun cleanupFile() {
                if (closed.compareAndSet(false, true)) {
                    try {
                        file.delete()
                    } catch (_: Exception) {
                    }
                }
            }
        }

        internal fun addDecryptedHeader(builder: Headers.Builder, rawName: String, rawValue: String) {
            val name = rawName.trim()
            if (name.isEmpty()) return
            // Legacy gateways (<= v1.3.2) emitted unescaped UTF-8 inside Content-Disposition
            // filename="...". Strip CR/LF/NUL control chars and use addUnsafeNonAscii so OkHttp
            // never throws IllegalArgumentException on non-ASCII response header values.
            val sanitizedValue = buildString(rawValue.length) {
                for (ch in rawValue) {
                    if (ch == '\r' || ch == '\n' || ch == '\u0000') continue
                    append(ch)
                }
            }
            try {
                builder.addUnsafeNonAscii(name, sanitizedValue)
            } catch (_: IllegalArgumentException) {
                // Skip malformed header names rather than failing or crashing the whole response.
            }
        }

        internal fun buildDecryptedResponse(
            original: Request,
            protocol: Protocol,
            statusCode: Int,
            headerEntries: List<Pair<String, String>>,
            respBodyBytes: ByteArray,
            fallbackMediaType: MediaType
        ): Response = buildDecryptedResponseWithBody(
            original = original,
            protocol = protocol,
            statusCode = statusCode,
            headerEntries = headerEntries,
            fallbackMediaType = fallbackMediaType,
            bodyFactory = { mediaType -> respBodyBytes.toResponseBody(mediaType) }
        )

        internal fun buildDecryptedResponseWithBody(
            original: Request,
            protocol: Protocol,
            statusCode: Int,
            headerEntries: List<Pair<String, String>>,
            fallbackMediaType: MediaType,
            bodyFactory: (MediaType) -> ResponseBody
        ): Response {
            val respHeadersBuilder = Headers.Builder()
            var contentType = "application/json; charset=utf-8"
            for ((k, v) in headerEntries) {
                addDecryptedHeader(respHeadersBuilder, k, v)
                if (k.equals("Content-Type", ignoreCase = true) && v.isNotBlank()) {
                    contentType = v
                }
            }
            val mediaType = contentType.toMediaTypeOrNull() ?: fallbackMediaType
            return Response.Builder()
                .request(original)
                .protocol(if (protocol == Protocol.HTTP_1_0) Protocol.HTTP_1_1 else protocol)
                .code(statusCode)
                .message(if (statusCode in 200..299) "OK" else "HTTP $statusCode")
                .headers(respHeadersBuilder.build())
                .body(bodyFactory(mediaType))
                .build()
        }
    }
}

/**
 * Transparent WebSocket E2EE tunnel helper (`GET /api/v1/e2ee/ws?d=<device_id>`).
 * When the target host is an E2EE relay host, rewrites the WebSocket connection to `/api/v1/e2ee/ws`,
 * sends encrypted Frame 0 (`WSOpenFrame`) on connect, encrypts outgoing messages, and decrypts
 * incoming binary frames before forwarding to the caller's `WebSocketListener`.
 */
object E2eeWebSocketHelper {
    fun openWebSocket(
        client: OkHttpClient,
        request: Request,
        prefs: PreferencesManager,
        listener: WebSocketListener
    ): WebSocket {
        val url = request.url
        val effectiveScheme = when {
            url.scheme.equals("https", ignoreCase = true) -> "wss"
            url.scheme.equals("http", ignoreCase = true) -> "ws"
            else -> url.scheme
        }
        if (effectiveScheme.equals("ws", ignoreCase = true) &&
            !ConnectionManager.isPrivateOrTailscaleHost(url.host)
        ) {
            return failClosedWebSocket(
                client,
                request,
                listener,
                IOException("Refusing cleartext WebSocket to non-LAN host ${url.host}")
            )
        }
        val requiresEnc = E2eeCrypto.requiresEncryption(effectiveScheme, url.host, url.encodedPath)
        if (!requiresEnc) {
            val shouldWatchUpgrade = effectiveScheme.equals("wss", ignoreCase = true) &&
                !ConnectionManager.isLanHost(url.host) &&
                !ConnectionManager.isTailscaleHost(url.host)
            if (!shouldWatchUpgrade) {
                return client.newWebSocket(request, listener)
            }
            return client.newWebSocket(request, object : WebSocketListener() {
                override fun onOpen(webSocket: WebSocket, response: Response) {
                    E2eeCrypto.observeServerCapabilities(response, url.host)
                    listener.onOpen(webSocket, response)
                }
                override fun onMessage(webSocket: WebSocket, text: String) = listener.onMessage(webSocket, text)
                override fun onMessage(webSocket: WebSocket, bytes: ByteString) = listener.onMessage(webSocket, bytes)
                override fun onClosing(webSocket: WebSocket, code: Int, reason: String) = listener.onClosing(webSocket, code, reason)
                override fun onClosed(webSocket: WebSocket, code: Int, reason: String) = listener.onClosed(webSocket, code, reason)
                override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
                    if (response?.code == 426 && E2eeCrypto.isReady(prefs)) {
                        E2eeCrypto.markHostRequiresE2ee(url.host)
                        GatewayProfileStore.sharedOrNull()?.markActiveE2eeHost(url.host)
                    }
                    listener.onFailure(webSocket, t, response)
                }
            })
        }

        val deviceId = prefs.deviceId?.trim()?.takeIf { it.isNotEmpty() }
            ?: return failClosedWebSocket(
                client,
                request,
                listener,
                IOException("E2EE credentials missing; refusing plaintext WebSocket to relay host ${url.host}")
            )
        val key = E2eeCrypto.decodeDeviceKey(prefs)
            ?: return failClosedWebSocket(
                client,
                request,
                listener,
                IOException("E2EE key missing; refusing plaintext WebSocket to relay host ${url.host}")
            )

        val remainingCooldownMs = E2eeCrypto.remainingDecryptRateLimitMs(url.host, deviceId)
        if (remainingCooldownMs > 0L) {
            return failClosedWebSocket(
                client,
                request,
                listener,
                IOException("HTTP 429 e2ee_decrypt_rate_limited"),
                E2eeCrypto.buildSyntheticDecryptRateLimitResponse(request, remainingCooldownMs)
            )
        }

        val innerPath = buildString {
            append(url.encodedPath.ifEmpty { "/" })
            val q = url.encodedQuery
            if (!q.isNullOrEmpty()) append('?').append(q)
        }
        val innerHeaders = JSONObject()
        var hasAuth = false
        for (i in 0 until request.headers.size) {
            val k = request.headers.name(i)
            if (k.equals(CloudflareAccessAuth.HEADER_CLIENT_ID, ignoreCase = true)) continue
            if (k.equals(CloudflareAccessAuth.HEADER_CLIENT_SECRET, ignoreCase = true)) continue
            if (k.equals("Authorization", ignoreCase = true)) hasAuth = true
            innerHeaders.put(k, request.headers.value(i))
        }
        if (!hasAuth) {
            prefs.deviceToken?.trim()?.takeIf { it.isNotEmpty() }?.let { tok ->
                innerHeaders.put("Authorization", "Bearer $tok")
            }
        }

        val outerUrl = url.newBuilder()
            .scheme("https")
            .encodedPath("/api/v1/e2ee/ws")
            .query(null)
            .addQueryParameter("d", deviceId)
            .build()

        val outerReq = Request.Builder().url(outerUrl).build()

        val s2cSeq = AtomicLong(0L)
        val wrapper = E2eeWebSocketWrapper(request, deviceId, key, E2eeCrypto.supportsWsSeq(url.host))
        val rawWs = client.newWebSocket(outerReq, object : WebSocketListener() {
            override fun onOpen(webSocket: WebSocket, response: Response) {
                wrapper.attachDelegate(webSocket)
                try {
                    E2eeCrypto.observeServerCapabilities(response, url.host)
                    val useSeq = E2eeCrypto.supportsWsSeq(url.host)
                    val openObj = JSONObject().apply {
                        put("path", innerPath)
                        if (innerHeaders.length() > 0) put("headers", innerHeaders)
                        put("enc", "flate")
                        if (useSeq) put("seq", "v1")
                        put("ts", E2eeCrypto.adjustedTimestampMs(url.host))
                        put("id", E2eeCrypto.generateRequestId())
                    }
                    val frame0 = E2eeCrypto.encrypt(
                        key = key,
                        plaintext = openObj.toString().toByteArray(Charsets.UTF_8),
                        aad = E2eeCrypto.frameAad(deviceId, "ws-open")
                    )
                    if (!wrapper.completeHandshakeAndSendOpen(webSocket, useSeq, frame0.toByteString())) {
                        throw IOException("Failed to enqueue E2EE ws-open frame")
                    }
                    listener.onOpen(wrapper, response)
                } catch (e: Exception) {
                    webSocket.close(1008, "e2ee_open_failed")
                    listener.onFailure(wrapper, e, response)
                }
            }

            override fun onMessage(webSocket: WebSocket, bytes: ByteString) {
                wrapper.attachDelegate(webSocket)
                val useSeq = wrapper.useSeq
                val seq = s2cSeq.getAndIncrement()
                try {
                    val aad = if (useSeq) {
                        E2eeCrypto.frameSeqAad(deviceId, "ws-s2c", seq)
                    } else {
                        E2eeCrypto.frameAad(deviceId, "ws-s2c")
                    }
                    val plain = E2eeCrypto.decrypt(
                        key = key,
                        frame = bytes.toByteArray(),
                        aad = aad
                    )
                    if (plain.isEmpty()) return
                    val headerByte = plain[0].toInt() and 0xFF
                    val isCompressed = (headerByte and 0x80) != 0
                    val msgType = headerByte and 0x7F
                    val payload = if (isCompressed) {
                        E2eeCrypto.inflateRaw(plain, 1, plain.size - 1)
                    } else {
                        plain.copyOfRange(1, plain.size)
                    }
                    if (msgType == 1) {
                        listener.onMessage(wrapper, String(payload, Charsets.UTF_8))
                    } else {
                        listener.onMessage(wrapper, payload.toByteString())
                    }
                } catch (e: Exception) {
                    val closeReason = E2eeCrypto.wsDecryptFailureCloseReason(useSeq, seq)
                    if (useSeq && seq == 0L) {
                        E2eeCrypto.clearHostWsSeqSupport(url.host)
                    }
                    Log.w("E2eeWS", "Failed to decrypt WS frame (useSeq=$useSeq, seq=$seq): ${e.message}")
                    webSocket.close(1008, closeReason)
                }
            }

            override fun onMessage(webSocket: WebSocket, text: String) {
                wrapper.attachDelegate(webSocket)
                // E2EE WS strictly carries encrypted binary frames; ignore unexpected plaintext text frames.
            }

            override fun onClosing(webSocket: WebSocket, code: Int, reason: String) {
                wrapper.attachDelegate(webSocket)
                if (reason.startsWith("e2ee_replay_clock_skew:")) {
                    reason.removePrefix("e2ee_replay_clock_skew:").toLongOrNull()?.let { ts ->
                        E2eeCrypto.recordClockSkew(url.host, ts)
                    }
                }
                listener.onClosing(wrapper, code, reason)
            }

            override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
                wrapper.attachDelegate(webSocket)
                if (reason.startsWith("e2ee_replay_clock_skew:")) {
                    reason.removePrefix("e2ee_replay_clock_skew:").toLongOrNull()?.let { ts ->
                        E2eeCrypto.recordClockSkew(url.host, ts)
                    }
                }
                listener.onClosed(wrapper, code, reason)
            }

            override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
                wrapper.attachDelegate(webSocket)
                if (response?.code == 429) {
                    val errHdr = response.header("X-Mgy-Error")
                    val snippet = if (errHdr.isNullOrBlank()) {
                        try {
                            response.peekBody(256).string()
                        } catch (_: Exception) {
                            ""
                        }
                    } else {
                        ""
                    }
                    if (E2eeCrypto.isDecryptRateLimitedResponse(429, errHdr, snippet)) {
                        val retrySec = E2eeCrypto.parseRetryAfterSeconds(response.header("Retry-After"))
                        E2eeCrypto.recordDecryptRateLimit(url.host, deviceId, retrySec)
                    }
                }
                listener.onFailure(wrapper, t, response)
            }
        })
        wrapper.attachDelegate(rawWs)
        return wrapper
    }

    private fun failClosedWebSocket(
        client: OkHttpClient,
        request: Request,
        listener: WebSocketListener,
        error: IOException,
        response: Response? = null
    ): WebSocket {
        val failed = object : WebSocket {
            override fun request(): Request = request
            override fun queueSize(): Long = 0L
            override fun send(text: String): Boolean = false
            override fun send(bytes: ByteString): Boolean = false
            override fun close(code: Int, reason: String?): Boolean = false
            override fun cancel() = Unit
        }
        try {
            client.dispatcher.executorService.execute {
                listener.onFailure(failed, error, response)
            }
        } catch (_: Exception) {
            listener.onFailure(failed, error, response)
        }
        return failed
    }

    internal class E2eeWebSocketWrapper(
        private val originalRequest: Request,
        private val deviceId: String,
        private val key: ByteArray,
        @Volatile var useSeq: Boolean = false
    ) : WebSocket {
        private val delegateRef = AtomicReference<WebSocket?>(null)
        private val sendLock = Any()
        private var c2sSeq: Long = 0L
        @Volatile private var handshakeCompleted: Boolean = false

        fun attachDelegate(ws: WebSocket) {
            delegateRef.compareAndSet(null, ws)
        }

        internal fun completeHandshakeAndSendOpen(
            ws: WebSocket,
            useSeq: Boolean,
            openFrame: ByteString
        ): Boolean {
            synchronized(sendLock) {
                delegateRef.compareAndSet(null, ws)
                this.useSeq = useSeq
                val sent = ws.send(openFrame)
                if (sent) {
                    handshakeCompleted = true
                }
                return sent
            }
        }

        internal fun currentC2sSeqForTest(): Long = synchronized(sendLock) { c2sSeq }

        override fun request(): Request = originalRequest
        override fun queueSize(): Long = delegateRef.get()?.queueSize() ?: 0L
        override fun cancel() {
            delegateRef.get()?.cancel()
        }
        override fun close(code: Int, reason: String?): Boolean =
            delegateRef.get()?.close(code, reason) ?: false

        override fun send(text: String): Boolean {
            val ws = delegateRef.get() ?: return false
            val payload = text.toByteArray(Charsets.UTF_8)
            val plain = ByteArray(1 + payload.size)
            plain[0] = 1 // websocket.TextMessage
            System.arraycopy(payload, 0, plain, 1, payload.size)
            synchronized(sendLock) {
                if (!handshakeCompleted) return false
                val seq = c2sSeq++
                val aad = if (useSeq) {
                    E2eeCrypto.frameSeqAad(deviceId, "ws-c2s", seq)
                } else {
                    E2eeCrypto.frameAad(deviceId, "ws-c2s")
                }
                val enc = E2eeCrypto.encrypt(key, plain, aad)
                return ws.send(enc.toByteString())
            }
        }

        override fun send(bytes: ByteString): Boolean {
            val ws = delegateRef.get() ?: return false
            val payload = bytes.toByteArray()
            val plain = ByteArray(1 + payload.size)
            plain[0] = 2 // websocket.BinaryMessage
            System.arraycopy(payload, 0, plain, 1, payload.size)
            synchronized(sendLock) {
                if (!handshakeCompleted) return false
                val seq = c2sSeq++
                val aad = if (useSeq) {
                    E2eeCrypto.frameSeqAad(deviceId, "ws-c2s", seq)
                } else {
                    E2eeCrypto.frameAad(deviceId, "ws-c2s")
                }
                val enc = E2eeCrypto.encrypt(key, plain, aad)
                return ws.send(enc.toByteString())
            }
        }
    }
}
