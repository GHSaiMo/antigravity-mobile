package com.antigravity.mobile.data.service

import android.util.Log
import com.antigravity.mobile.ui.util.L10n
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.intOrNull
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.put
import okhttp3.MediaType.Companion.toMediaTypeOrNull
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import okio.ByteString
import okio.ByteString.Companion.toByteString
import java.io.BufferedInputStream
import java.io.ByteArrayOutputStream
import java.io.EOFException
import java.io.IOException
import java.io.InputStream
import java.io.OutputStream
import java.net.InetAddress
import java.net.ServerSocket
import java.net.Socket
import java.net.SocketTimeoutException
import java.net.URI
import java.net.URLDecoder
import java.net.URLEncoder
import java.security.MessageDigest
import java.security.SecureRandom
import java.util.Base64
import java.util.Locale
import java.util.concurrent.CopyOnWriteArraySet
import java.util.concurrent.ExecutorService
import java.util.concurrent.Executors
import java.util.concurrent.SynchronousQueue
import java.util.concurrent.ThreadPoolExecutor
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicReference

/**
 * Localhost-only (`127.0.0.1:<ephemeral>`) HTTP/1.1 + RFC 6455 WebSocket reverse proxy
 * backing the embedded tablet Desktop Workbench WebView.
 *
 * All upstream HTTP requests and `/gateway/rpc-mux` WebSockets are forwarded through the native
 * [ApiClient] / [SharedOkHttpClient] stack so the WebView automatically inherits:
 * - Zero-knowledge E2EE (`E2eeTransportInterceptor` / `E2eeWebSocketHelper`) with zero Service Worker dependency
 * - Cloudflare Anycast optimized DNS + Error 1034 self-healing
 * - LAN <-> Cloud automatic failover & multi-VPS relay pool recovery
 * - Origin-scoped Cloudflare Access headers and paired Bearer authentication
 *
 * Security model:
 * - Strictly bound to IPv4 loopback `127.0.0.1`.
 * - Every connection must match `Host: 127.0.0.1:<port>`.
 * - Initial navigation visits `/__mgy_app_boot?s=<256-bit-secret>&target=<relativePath>`, which
 *   validates `s` in constant time, sets `HttpOnly; SameSite=Strict` cookie `__mgy_loopback_sid`,
 *   and 302-redirects to `target`.
 * - All subsequent HTTP and WebSocket requests must present the matching `__mgy_loopback_sid`
 *   cookie (and exact loopback `Origin` on WebSocket upgrades); `__mgy_loopback_sid` is stripped
 *   before forwarding upstream and never exposed to page JavaScript.
 */
class DesktopWorkbenchLoopbackProxy(
    private val apiClient: ApiClient,
    private val prefs: PreferencesManager,
    private val connectionManager: ConnectionManager? = null,
    private val onDesktopStatusObserved: ((String) -> Unit)? = null,
    allowedPathPrefix: String? = null,
    upstreamMountPrefix: String? = null,
    private val injectDesktopCookies: Boolean = true,
    private val onDiagnosticEvent: ((String, String) -> Unit)? = null
) {
    private val normalizedAllowedPrefix: String? = allowedPathPrefix
        ?.trim()
        ?.trim('/')
        ?.takeIf { it.isNotEmpty() }
        ?.let { "/$it" }
    private val normalizedUpstreamMountPrefix: String? = upstreamMountPrefix
        ?.trim()
        ?.trim('/')
        ?.takeIf { it.isNotEmpty() }
        ?.let { "/$it" }
    internal sealed class BodyFraming {
        data object Chunked : BodyFraming()
        data class Fixed(val length: Int) : BodyFraming()
    }

    companion object {
        private const val TAG = "DesktopLoopbackProxy"
        const val BOOTSTRAP_PATH = "/__mgy_app_boot"
        const val SESSION_COOKIE_NAME = "__mgy_loopback_sid"
        const val DEV_PREVIEW_MOUNT_HEADER = "X-Mgy-Dev-Preview-Mount"
        const val UPSTREAM_SET_COOKIES_HEADER = "X-Mgy-Upstream-Set-Cookies"
        private const val WS_GUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
        private const val MAX_HEADER_BYTES = 64 * 1024
        private const val MAX_LINE_BYTES = MAX_HEADER_BYTES
        private const val MAX_REQUEST_BODY_BYTES = 64 * 1024 * 1024
        private const val MAX_WS_FRAME_BYTES = 16 * 1024 * 1024
        private const val MAX_CONCURRENT_WORKERS = 64
        private const val RPC_MUX_HEAD_TIMEOUT_SECONDS = 15L
        private val CSP_UPGRADE_INSECURE_REGEX = Regex("upgrade-insecure-requests;?", RegexOption.IGNORE_CASE)

        private val HOP_BY_HOP_REQUEST_HEADERS = setOf(
            "host",
            "connection",
            "keep-alive",
            "proxy-authenticate",
            "proxy-authorization",
            "te",
            "trailer",
            "transfer-encoding",
            "upgrade",
            "accept-encoding",
            "origin",
            "referer",
            "sec-fetch-dest",
            "sec-fetch-mode",
            "sec-fetch-site",
            "sec-fetch-user",
            "sec-websocket-key",
            "sec-websocket-version",
            "sec-websocket-extensions",
            "sec-websocket-protocol"
        )

        private val HOP_BY_HOP_RESPONSE_HEADERS = setOf(
            "connection",
            "keep-alive",
            "proxy-authenticate",
            "proxy-authorization",
            "te",
            "trailer",
            "transfer-encoding",
            "upgrade",
            "content-encoding",
            "content-length"
        )

        internal fun generateSecretHex(): String {
            val bytes = ByteArray(32)
            SecureRandom().nextBytes(bytes)
            val sb = StringBuilder(64)
            for (b in bytes) {
                sb.append(String.format(Locale.US, "%02x", b))
            }
            return sb.toString()
        }

        internal fun constantTimeEquals(a: String?, b: String?): Boolean {
            if (a.isNullOrEmpty() || b.isNullOrEmpty()) return false
            return MessageDigest.isEqual(
                a.toByteArray(Charsets.UTF_8),
                b.toByteArray(Charsets.UTF_8)
            )
        }

        internal fun isValidLoopbackHostHeader(hostHeader: String?, expectedPort: Int): Boolean {
            if (expectedPort <= 0) return false
            val clean = hostHeader?.trim()?.lowercase(Locale.US) ?: return false
            return clean == "127.0.0.1:$expectedPort"
        }

        internal fun isValidLoopbackOriginHeader(originHeader: String?, expectedPort: Int): Boolean {
            if (expectedPort <= 0) return false
            val clean = originHeader?.trim()?.lowercase(Locale.US) ?: return false
            return clean == "http://127.0.0.1:$expectedPort"
        }

        internal fun combineCookieHeaderValues(values: List<String>?): String? {
            if (values.isNullOrEmpty()) return null
            val parts = values.mapNotNull { it.trim().takeIf { s -> s.isNotEmpty() } }
            return if (parts.isEmpty()) null else parts.joinToString("; ")
        }

        internal fun extractCookieValue(cookieHeader: String?, name: String): String? {
            if (cookieHeader.isNullOrBlank()) return null
            val parts = cookieHeader.split(';')
            for (part in parts) {
                val trimmed = part.trim()
                val eq = trimmed.indexOf('=')
                if (eq <= 0) continue
                if (trimmed.substring(0, eq).trim() == name) {
                    return trimmed.substring(eq + 1).trim()
                }
            }
            return null
        }

        internal fun stripLoopbackCookieAndEnsureDesktop(cookieHeader: String?): String =
            stripLoopbackCookie(cookieHeader, injectDesktopCookies = true)

        internal fun stripLoopbackCookie(cookieHeader: String?, injectDesktopCookies: Boolean): String {
            val kept = mutableListOf<String>()
            var hasViewMode = false
            var hasAppEmbed = false
            if (!cookieHeader.isNullOrBlank()) {
                for (part in cookieHeader.split(';')) {
                    val trimmed = part.trim()
                    if (trimmed.isEmpty()) continue
                    val eq = trimmed.indexOf('=')
                    val key = if (eq > 0) trimmed.substring(0, eq).trim() else trimmed
                    if (key == SESSION_COOKIE_NAME) continue
                    if (injectDesktopCookies && key == "agy_view_mode") {
                        kept.add("agy_view_mode=desktop")
                        hasViewMode = true
                        continue
                    }
                    if (injectDesktopCookies && key == "mgy_app_embed") {
                        kept.add("mgy_app_embed=1")
                        hasAppEmbed = true
                        continue
                    }
                    kept.add(trimmed)
                }
            }
            if (injectDesktopCookies) {
                if (!hasViewMode) kept.add("agy_view_mode=desktop")
                if (!hasAppEmbed) kept.add("mgy_app_embed=1")
            }
            return kept.joinToString("; ")
        }

        internal fun isSafeOriginFormTarget(rawTarget: String): Boolean {
            if (rawTarget.isEmpty() || !rawTarget.startsWith("/") || rawTarget.startsWith("//")) {
                return false
            }
            for (ch in rawTarget) {
                val c = ch.code
                if (c < 0x20 || c == 0x7F || ch == ' ' || ch == '#' || ch == '\\') {
                    return false
                }
            }
            return true
        }

        internal fun hasForbiddenHeaderValueChars(raw: String): Boolean {
            for (ch in raw) {
                val c = ch.code
                if (ch == '\r' || ch == '\n' || ch == '\u0000' || (c < 0x20 && ch != '\t') || c == 0x7F) {
                    return true
                }
            }
            return false
        }

        internal fun isPathAllowedByScope(rawPath: String, allowedPrefix: String?): Boolean {
            if (allowedPrefix.isNullOrBlank()) return isSafeOriginFormTarget(rawPath)
            val qIdx = rawPath.indexOfAny(charArrayOf('?', '#'))
            val pathOnly = if (qIdx >= 0) rawPath.substring(0, qIdx) else rawPath
            if (pathOnly.isEmpty() || !pathOnly.startsWith("/") || pathOnly.startsWith("//") || pathOnly.contains("//")) {
                return false
            }
            if (pathOnly.contains('\\') || pathOnly.contains('\r') || pathOnly.contains('\n') || pathOnly.contains('\u0000')) {
                return false
            }
            val lower = pathOnly.lowercase(Locale.US)
            if (lower.contains("%2e") || lower.contains("%2f") || lower.contains("%5c") || lower.contains("%00")) {
                return false
            }
            for (seg in pathOnly.split('/')) {
                if (seg == ".." || seg == ".") return false
            }
            val normPrefix = "/" + allowedPrefix.trim().trim('/')
            return pathOnly == normPrefix || pathOnly.startsWith("$normPrefix/")
        }

        internal fun sanitizeScopedBootstrapTarget(rawTarget: String?, allowedPrefix: String?): String? {
            val t = rawTarget?.trim().orEmpty()
            if (t.isEmpty() || !t.startsWith("/") || t.startsWith("//") ||
                t.contains('\r') || t.contains('\n') || t.contains('\u0000') || t.contains('\\')
            ) {
                return null
            }
            if (!isPathAllowedByScope(t, allowedPrefix)) return null
            return t
        }

        internal fun isSafeRootMountedPath(rawPath: String): Boolean {
            val qIdx = rawPath.indexOfAny(charArrayOf('?', '#'))
            val pathOnly = if (qIdx >= 0) rawPath.substring(0, qIdx) else rawPath
            if (pathOnly.isEmpty() || !pathOnly.startsWith("/") || pathOnly.startsWith("//")) {
                return false
            }
            if (pathOnly.contains('\\') || pathOnly.contains('\r') || pathOnly.contains('\n') || pathOnly.contains('\u0000')) {
                return false
            }
            val lower = pathOnly.lowercase(Locale.US)
            if (lower.contains("%2e") || lower.contains("%5c") || lower.contains("%00")) {
                return false
            }
            for (seg in pathOnly.split('/')) {
                if (seg == ".." || seg == ".") return false
            }
            return true
        }

        internal fun sanitizeRootBootstrapTarget(rawTarget: String?, mountPrefix: String): String? {
            val trimmed = rawTarget?.trim().orEmpty()
            val candidate = if (trimmed.isEmpty()) "/" else trimmed
            if (candidate.contains('\r') || candidate.contains('\n') || candidate.contains('\u0000') || candidate.contains('\\')) {
                return null
            }
            val stripped = stripMountPrefixFromLocation(candidate, mountPrefix)
            if (!isSafeRootMountedPath(stripped)) return null
            return stripped
        }

        internal fun mapLocalTargetToUpstream(rawTarget: String, mountPrefix: String): String? {
            if (rawTarget.contains('#') ||
                rawTarget.contains('\r') || rawTarget.contains('\n') || rawTarget.contains('\u0000') || rawTarget.contains('\\')
            ) {
                return null
            }
            val qIdx = rawTarget.indexOf('?')
            val pathPart = if (qIdx >= 0) rawTarget.substring(0, qIdx) else rawTarget
            val queryPart = if (qIdx >= 0) rawTarget.substring(qIdx) else ""
            if (!isSafeRootMountedPath(pathPart)) return null
            val collapsed = buildString(pathPart.length) {
                var prevSlash = false
                for (ch in pathPart) {
                    if (ch == '/') {
                        if (!prevSlash) append(ch)
                        prevSlash = true
                    } else {
                        append(ch)
                        prevSlash = false
                    }
                }
            }
            if (!isSafeRootMountedPath(collapsed)) return null
            val normMount = "/" + mountPrefix.trim().trim('/')
            val mappedPath = if (collapsed == normMount || collapsed.startsWith("$normMount/")) {
                collapsed
            } else {
                "$normMount$collapsed"
            }
            if ((mappedPath != normMount && !mappedPath.startsWith("$normMount/")) || mappedPath.contains("//")) {
                return null
            }
            return "$mappedPath$queryPart"
        }

        internal fun stripMountPrefixFromLocation(location: String, mountPrefix: String): String {
            val clean = sanitizeHeaderValue(location).trim()
            if (!clean.startsWith("/") || clean.startsWith("//")) return clean
            val normMount = "/" + mountPrefix.trim().trim('/')
            if (clean == normMount) return "/"
            if (clean.startsWith("$normMount/")) {
                val rest = clean.substring(normMount.length)
                return if (rest.isEmpty()) "/" else rest
            }
            if (clean.startsWith("$normMount?") || clean.startsWith("$normMount#")) {
                return "/" + clean.substring(normMount.length)
            }
            return clean
        }

        internal fun isReservedGatewayCookieName(name: String): Boolean {
            val lower = name.trim().lowercase(Locale.US)
            if (lower.isEmpty()) return true
            return lower == SESSION_COOKIE_NAME ||
                lower == "csrftoken" ||
                lower == "csrf_token" ||
                lower.startsWith("agy_") ||
                lower.startsWith("mgy_")
        }

        internal fun parseUpstreamSetCookiesHeader(rawValue: String): List<String> {
            return runCatching {
                Json.parseToJsonElement(rawValue).jsonArray
                    .mapNotNull { it.jsonPrimitive.contentOrNull }
                    .take(16)
            }.getOrDefault(emptyList())
        }

        private fun redactedLogPath(path: String): String {
            val clean = path.trim()
            return if (clean.length > 120) clean.take(120) + "…" else clean
        }

        internal fun extractSafeDiagnosticErrorCode(mgyErrorHeader: String?, bodySnippet: String?): String? {
            fun sanitize(raw: String?): String? {
                val trimmed = raw?.trim().orEmpty()
                if (trimmed.isEmpty() || trimmed.length > 48) return null
                for (ch in trimmed) {
                    val ok = ch in '0'..'9' || ch in 'A'..'Z' || ch in 'a'..'z' || ch == '_' || ch == '-' || ch == ':'
                    if (!ok) return null
                }
                return trimmed
            }
            sanitize(mgyErrorHeader)?.let { return it }
            if (!bodySnippet.isNullOrBlank()) {
                runCatching {
                    val obj = Json.parseToJsonElement(bodySnippet).jsonObject
                    sanitize(obj["error"]?.jsonPrimitive?.contentOrNull)?.let { return it }
                }
            }
            return null
        }

        internal fun isSidecarEventStreamRequest(method: String, path: String, acceptHeader: String?): Boolean {
            if (!method.equals("GET", ignoreCase = true)) return false
            if (!path.startsWith("/gateway/sidecar-ui/") && !path.startsWith("/gateway/dev-preview/")) return false
            return acceptHeader?.lowercase(Locale.US)?.contains("text/event-stream") == true
        }

        internal fun isPrivilegedSidecarBlockedHeader(name: String): Boolean {
            val lk = name.trim().lowercase(Locale.US)
            return lk == "x-sidecar-token" ||
                lk == "x-codeium-csrf-token" ||
                lk == "x-device-token" ||
                lk.startsWith("x-mgy-") ||
                lk.startsWith("x-antigravity-") ||
                lk.startsWith("x-forwarded-") ||
                lk.startsWith("cf-")
        }

        internal fun filterRpcMuxSidecarHeaders(headers: Map<String, List<String>>): Map<String, String> {
            val out = LinkedHashMap<String, String>()
            for ((rawKey, values) in headers) {
                val lk = rawKey.lowercase(Locale.US)
                if (lk == "host" || lk == "cookie" || lk == "authorization" ||
                    lk == "accept-encoding" || lk == "content-length" ||
                    lk == "connection" || lk == "upgrade" ||
                    isPrivilegedSidecarBlockedHeader(lk)
                ) {
                    continue
                }
                val joined = values.map { sanitizeHeaderValue(it) }.filter { it.isNotEmpty() }.joinToString(", ")
                if (joined.isNotEmpty()) {
                    out[rawKey] = joined
                }
            }
            return out
        }

        internal fun encodeRpcMuxOpenFrame(
            streamId: Int,
            method: String,
            path: String,
            headers: Map<String, String>
        ): ByteArray {
            val meta = buildJsonObject {
                put("method", method)
                put("path", path)
                put("headers", buildJsonObject {
                    for ((k, v) in headers) put(k, v)
                })
            }.toString().toByteArray(Charsets.UTF_8)
            val out = ByteArray(9 + meta.size)
            out[0] = 1 // muxOpen
            out[1] = ((streamId ushr 24) and 0xFF).toByte()
            out[2] = ((streamId ushr 16) and 0xFF).toByte()
            out[3] = ((streamId ushr 8) and 0xFF).toByte()
            out[4] = (streamId and 0xFF).toByte()
            val ml = meta.size
            out[5] = ((ml ushr 24) and 0xFF).toByte()
            out[6] = ((ml ushr 16) and 0xFF).toByte()
            out[7] = ((ml ushr 8) and 0xFF).toByte()
            out[8] = (ml and 0xFF).toByte()
            System.arraycopy(meta, 0, out, 9, ml)
            return out
        }

        internal fun encodeRpcMuxCancelFrame(streamId: Int): ByteArray {
            return byteArrayOf(
                3, // muxCancel
                ((streamId ushr 24) and 0xFF).toByte(),
                ((streamId ushr 16) and 0xFF).toByte(),
                ((streamId ushr 8) and 0xFF).toByte(),
                (streamId and 0xFF).toByte()
            )
        }

        internal fun sanitizeSetCookieForLoopback(
            rawSetCookie: String,
            rejectReservedGatewayCookies: Boolean = false
        ): String? {
            val trimmed = rawSetCookie.trim()
            if (trimmed.isEmpty()) return null
            val segments = trimmed.split(';')
            val first = segments.firstOrNull()?.trim().orEmpty()
            val eq = first.indexOf('=')
            if (eq <= 0) return null
            val name = first.substring(0, eq).trim()
            if (name == SESSION_COOKIE_NAME) return null
            if (rejectReservedGatewayCookies && isReservedGatewayCookieName(name)) return null
            val rebuilt = mutableListOf(first)
            for (i in 1 until segments.size) {
                val attr = segments[i].trim()
                if (attr.isEmpty()) continue
                val lower = attr.lowercase(Locale.US)
                if (lower == "secure") continue
                if (lower.startsWith("domain=")) continue
                rebuilt.add(attr)
            }
            return rebuilt.joinToString("; ")
        }

        @Throws(IOException::class)
        internal fun resolveRequestBodyFraming(headers: Map<String, List<String>>): BodyFraming {
            val rawTe = headers["transfer-encoding"]
            val rawCl = headers["content-length"]
            val hasTe = !rawTe.isNullOrEmpty()
            val hasCl = !rawCl.isNullOrEmpty()
            if (hasTe && hasCl) {
                throw IOException("Conflicting Transfer-Encoding and Content-Length headers")
            }
            if (hasTe) {
                val teTokens = rawTe!!.flatMap { it.split(',') }.map { it.trim().lowercase(Locale.US) }
                if (teTokens.isEmpty() || teTokens.any { it.isEmpty() } || teTokens.size != 1 || teTokens.first() != "chunked") {
                    throw IOException("Unsupported Transfer-Encoding: ${rawTe.joinToString(",")}")
                }
                return BodyFraming.Chunked
            }
            if (!hasCl) {
                return BodyFraming.Fixed(0)
            }
            val clTokens = rawCl!!.flatMap { it.split(',') }.map { it.trim() }
            if (clTokens.isEmpty()) {
                throw IOException("Empty Content-Length header")
            }
            var resolvedLength: Long? = null
            for (rawVal in clTokens) {
                if (rawVal.isEmpty() || rawVal.any { it !in '0'..'9' }) {
                    throw IOException("Malformed Content-Length: '$rawVal'")
                }
                val parsed = rawVal.toLongOrNull() ?: throw IOException("Malformed Content-Length: '$rawVal'")
                if (resolvedLength != null && resolvedLength != parsed) {
                    throw IOException("Conflicting Content-Length headers")
                }
                resolvedLength = parsed
            }
            val cl = resolvedLength ?: 0L
            if (cl < 0L || cl > MAX_REQUEST_BODY_BYTES.toLong()) {
                throw IOException("Request body too large: $cl")
            }
            return BodyFraming.Fixed(cl.toInt())
        }

        @Throws(IOException::class)
        internal fun readChunkedBody(input: InputStream): ByteArray {
            val out = ByteArrayOutputStream()
            while (true) {
                val sizeLine = readCrLfLineWithLimit(input, MAX_LINE_BYTES)
                    ?: throw EOFException("Unexpected EOF in chunk size")
                val hex = sizeLine.substringBefore(';').trim()
                if (hex.isEmpty() || hex.any { it !in '0'..'9' && it !in 'a'..'f' && it !in 'A'..'F' }) {
                    throw IOException("Invalid chunk size: '$hex'")
                }
                val chunkLen = hex.toIntOrNull(16) ?: throw IOException("Invalid chunk size: '$hex'")
                if (chunkLen == 0) {
                    var trailerCount = 0
                    while (true) {
                        val trailer = readCrLfLineWithLimit(input, MAX_LINE_BYTES)
                            ?: throw EOFException("Unexpected EOF in chunked trailers")
                        if (trailer.isEmpty()) break
                        if (++trailerCount > 256) throw IOException("Too many chunked trailers")
                    }
                    break
                }
                if (chunkLen > MAX_REQUEST_BODY_BYTES || out.size().toLong() + chunkLen.toLong() > MAX_REQUEST_BODY_BYTES.toLong()) {
                    throw IOException("Chunked body exceeds limit")
                }
                val chunk = ByteArray(chunkLen)
                readFully(input, chunk)
                out.write(chunk)
                val trailing = readCrLfLineWithLimit(input, MAX_LINE_BYTES)
                if (trailing == null || trailing.isNotEmpty()) {
                    throw IOException("Malformed chunk terminator")
                }
            }
            return out.toByteArray()
        }

        internal fun sanitizeBootstrapTarget(rawTarget: String?): String {
            val t = rawTarget?.trim().orEmpty()
            if (t.isEmpty() || !t.startsWith("/") || t.startsWith("//") ||
                t.contains('\r') || t.contains('\n') || t.contains('\\') || t.contains('\u0000')
            ) {
                return "/?view=desktop&embed=app"
            }
            return t
        }

        internal fun rewriteRedirectLocation(location: String, upstreamBaseUrl: String?): String {
            val clean = location.trim()
            if (clean.isEmpty()) return clean
            if (clean.startsWith("/") && !clean.startsWith("//")) return clean
            val upstream = upstreamBaseUrl?.trim()?.trimEnd('/') ?: return clean
            return try {
                val locUri = URI(clean)
                val upUri = URI(upstream)
                val sameScheme = locUri.scheme.equals(upUri.scheme, ignoreCase = true)
                val sameHost = locUri.host.equals(upUri.host, ignoreCase = true)
                val locPort = if (locUri.port > 0) locUri.port else if (locUri.scheme.equals("https", true)) 443 else 80
                val upPort = if (upUri.port > 0) upUri.port else if (upUri.scheme.equals("https", true)) 443 else 80
                if (sameScheme && sameHost && locPort == upPort) {
                    val path = locUri.rawPath?.takeIf { it.isNotEmpty() } ?: "/"
                    val query = locUri.rawQuery?.let { "?$it" }.orEmpty()
                    val frag = locUri.rawFragment?.let { "#$it" }.orEmpty()
                    "$path$query$frag"
                } else {
                    clean
                }
            } catch (_: Exception) {
                clean
            }
        }

        internal fun computeWebSocketAccept(clientKey: String): String {
            val sha1 = MessageDigest.getInstance("SHA-1")
            val digest = sha1.digest((clientKey.trim() + WS_GUID).toByteArray(Charsets.US_ASCII))
            return Base64.getEncoder().encodeToString(digest)
        }

        internal fun encodeServerWsFrame(opcode: Int, payload: ByteArray, fin: Boolean = true): ByteArray {
            val len = payload.size
            val headerSize = when {
                len <= 125 -> 2
                len <= 65535 -> 4
                else -> 10
            }
            val out = ByteArray(headerSize + len)
            out[0] = ((if (fin) 0x80 else 0x00) or (opcode and 0x0F)).toByte()
            when {
                len <= 125 -> {
                    out[1] = len.toByte()
                }
                len <= 65535 -> {
                    out[1] = 126.toByte()
                    out[2] = ((len ushr 8) and 0xFF).toByte()
                    out[3] = (len and 0xFF).toByte()
                }
                else -> {
                    out[1] = 127.toByte()
                    val longLen = len.toLong()
                    for (i in 0 until 8) {
                        out[2 + i] = ((longLen ushr (56 - i * 8)) and 0xFF).toByte()
                    }
                }
            }
            if (len > 0) {
                System.arraycopy(payload, 0, out, headerSize, len)
            }
            return out
        }

        internal data class WsFrame(
            val fin: Boolean,
            val opcode: Int,
            val payload: ByteArray
        )

        @Throws(IOException::class)
        internal fun readClientWsFrame(input: InputStream): WsFrame? {
            val b0 = input.read()
            if (b0 < 0) return null
            val b1 = input.read()
            if (b1 < 0) throw EOFException("Unexpected EOF in WebSocket frame header")
            val fin = (b0 and 0x80) != 0
            val opcode = b0 and 0x0F
            val masked = (b1 and 0x80) != 0
            var payloadLen = (b1 and 0x7F).toLong()
            if (payloadLen == 126L) {
                val hi = input.read()
                val lo = input.read()
                if (hi < 0 || lo < 0) throw EOFException("Unexpected EOF in 16-bit WS length")
                payloadLen = ((hi shl 8) or lo).toLong()
            } else if (payloadLen == 127L) {
                var acc = 0L
                for (i in 0 until 8) {
                    val b = input.read()
                    if (b < 0) throw EOFException("Unexpected EOF in 64-bit WS length")
                    acc = (acc shl 8) or (b.toLong() and 0xFFL)
                }
                payloadLen = acc
            }
            if (payloadLen < 0 || payloadLen > MAX_WS_FRAME_BYTES) {
                throw IOException("WebSocket frame exceeds limit: $payloadLen")
            }
            val maskKey = if (masked) {
                ByteArray(4).also { readFully(input, it) }
            } else {
                null
            }
            val payload = ByteArray(payloadLen.toInt())
            if (payload.isNotEmpty()) {
                readFully(input, payload)
                if (maskKey != null) {
                    for (i in payload.indices) {
                        payload[i] = (payload[i].toInt() xor maskKey[i and 3].toInt()).toByte()
                    }
                }
            }
            return WsFrame(fin = fin, opcode = opcode, payload = payload)
        }

        @Throws(IOException::class)
        private fun readFully(input: InputStream, dest: ByteArray) {
            var offset = 0
            while (offset < dest.size) {
                val n = input.read(dest, offset, dest.size - offset)
                if (n < 0) throw EOFException("Unexpected EOF")
                offset += n
            }
        }

        internal fun parseQueryParams(rawQuery: String?): Map<String, String> {
            if (rawQuery.isNullOrEmpty()) return emptyMap()
            val out = LinkedHashMap<String, String>()
            for (pair in rawQuery.split('&')) {
                if (pair.isEmpty()) continue
                val eq = pair.indexOf('=')
                val key = try {
                    URLDecoder.decode(if (eq >= 0) pair.substring(0, eq) else pair, "UTF-8")
                } catch (_: Exception) {
                    if (eq >= 0) pair.substring(0, eq) else pair
                }
                val value = if (eq >= 0) {
                    try {
                        URLDecoder.decode(pair.substring(eq + 1), "UTF-8")
                    } catch (_: Exception) {
                        pair.substring(eq + 1)
                    }
                } else {
                    ""
                }
                out[key] = value
            }
            return out
        }

        internal fun desktopLangQueryParam(
            appLangPref: String,
            resolvedLang: L10n.AppLang = L10n.currentLang
        ): String {
            return when (appLangPref.trim().lowercase(Locale.US)) {
                "zh", "zh-cn", "zh-hans" -> "zh"
                "zh-hant", "zh-tw", "zh-hk" -> "zh-Hant"
                "en", "ja", "tr", "vi", "ko", "ru", "es", "de", "fr", "id", "th", "it", "pl", "ar", "uk", "he", "ms" ->
                    appLangPref.trim().lowercase(Locale.US)
                "pt-br", "pt_br" -> "pt-BR"
                "", "system", "auto" -> L10n.assetCodeFor(resolvedLang) ?: "zh"
                else -> L10n.assetCodeFor(resolvedLang) ?: "zh"
            }
        }

        internal fun isValidHttpHeaderName(name: String): Boolean {
            if (name.isEmpty()) return false
            for (ch in name) {
                val c = ch.code
                val valid = (c in 'a'.code..'z'.code) ||
                    (c in 'A'.code..'Z'.code) ||
                    (c in '0'.code..'9'.code) ||
                    ch == '-' || ch == '_' || ch == '.' || ch == '!' || ch == '#' ||
                    ch == '$' || ch == '%' || ch == '&' || ch == '\'' || ch == '*' ||
                    ch == '+' || ch == '^' || ch == '`' || ch == '|' || ch == '~'
                if (!valid) return false
            }
            return true
        }

        internal fun sanitizeHeaderValue(raw: String): String {
            if (raw.isEmpty()) return raw
            var needsClean = false
            for (ch in raw) {
                if (ch == '\r' || ch == '\n' || ch == '\u0000' || (ch.code < 0x20 && ch != '\t') || ch.code == 0x7F) {
                    needsClean = true
                    break
                }
            }
            if (!needsClean) return raw
            return buildString(raw.length) {
                for (ch in raw) {
                    if (ch == '\r' || ch == '\n' || ch == '\u0000' || (ch.code < 0x20 && ch != '\t') || ch.code == 0x7F) continue
                    append(ch)
                }
            }
        }

        @Throws(IOException::class)
        internal fun readCrLfLineWithLimit(input: InputStream, maxBytes: Int = MAX_LINE_BYTES): String? {
            val sb = StringBuilder()
            var count = 0
            while (true) {
                val b = input.read()
                if (b < 0) return if (sb.isEmpty()) null else sb.toString()
                if (b == '\r'.code) {
                    val next = input.read()
                    if (next == '\n'.code) return sb.toString()
                    count++
                    if (count > maxBytes) throw IOException("HTTP line exceeds $maxBytes bytes")
                    sb.append('\r')
                    if (next >= 0) {
                        count++
                        if (count > maxBytes) throw IOException("HTTP line exceeds $maxBytes bytes")
                        sb.append(next.toChar())
                    }
                } else if (b == '\n'.code) {
                    return sb.toString()
                } else {
                    count++
                    if (count > maxBytes) throw IOException("HTTP line exceeds $maxBytes bytes")
                    sb.append(b.toChar())
                }
            }
        }
    }

    private val running = AtomicBoolean(false)
    private val disposed = AtomicBoolean(false)
    private val boundPort = AtomicInteger(0)
    @Volatile
    private var serverSocket: ServerSocket? = null
    @Volatile
    private var sessionSecret: String = generateSecretHex()
    private val activeSockets = CopyOnWriteArraySet<Socket>()
    private val activeUpstreamWs = CopyOnWriteArraySet<WebSocket>()
    private var acceptExecutor: ExecutorService? = null
    private var workerExecutor: ExecutorService? = null

    private val forwardHttpClient: OkHttpClient by lazy {
        apiClient.okHttpClient.newBuilder()
            .followRedirects(false)
            .followSslRedirects(false)
            .readTimeout(120, TimeUnit.SECONDS)
            .writeTimeout(120, TimeUnit.SECONDS)
            .build()
    }

    private val forwardWsClient: OkHttpClient by lazy {
        SharedOkHttpClient.newBuilder()
            .pingInterval(15, TimeUnit.SECONDS)
            .readTimeout(0, TimeUnit.MILLISECONDS)
            .addInterceptor(CloudflareEdgeFallbackInterceptor(SharedOkHttpClient.connectionPool))
            .addInterceptor(LanCleartextSecurityInterceptor())
            .build()
    }

    val port: Int
        get() = boundPort.get()

    val isRunning: Boolean
        get() = running.get() && boundPort.get() > 0 && serverSocket?.isClosed == false

    val isDisposed: Boolean
        get() = disposed.get()

    /**
     * Ensures the loopback proxy is listening on `127.0.0.1`.
     * Returns `true` if the server was newly started (or restarted on a new port).
     */
    @Synchronized
    fun ensureStarted(): Boolean {
        if (disposed.get()) return false
        if (isRunning) return false
        stopInternal()
        sessionSecret = generateSecretHex()
        val ss = ServerSocket(0, 64, InetAddress.getByName("127.0.0.1"))
        ss.reuseAddress = true
        serverSocket = ss
        boundPort.set(ss.localPort)
        running.set(true)

        val acceptExec = Executors.newSingleThreadExecutor { r ->
            Thread(r, "mgy-desktop-loopback-accept").apply { isDaemon = true }
        }
        val workerExec = ThreadPoolExecutor(
            0,
            MAX_CONCURRENT_WORKERS,
            60L,
            TimeUnit.SECONDS,
            SynchronousQueue()
        ) { r ->
            Thread(r, "mgy-desktop-loopback-worker").apply { isDaemon = true }
        }
        acceptExecutor = acceptExec
        workerExecutor = workerExec

        acceptExec.execute {
            while (running.get() && !ss.isClosed) {
                try {
                    val client = ss.accept()
                    activeSockets.add(client)
                    try {
                        workerExec.execute {
                            try {
                                handleClientSocket(client)
                            } catch (e: IOException) {
                                // Expected when WebView aborts/cancels a loopback request mid-response (Broken pipe / reset).
                                Log.d(TAG, "Loopback client socket closed: ${e.message}")
                            } catch (t: Throwable) {
                                Log.w(TAG, "Loopback worker error: ${t.message}", t)
                            } finally {
                                activeSockets.remove(client)
                                runCatching { client.close() }
                            }
                        }
                    } catch (_: java.util.concurrent.RejectedExecutionException) {
                        activeSockets.remove(client)
                        runCatching { client.close() }
                        if (!running.get() || ss.isClosed) break
                    }
                } catch (e: IOException) {
                    if (running.get() && !ss.isClosed) {
                        Log.w(TAG, "Loopback accept error: ${e.message}")
                    }
                    break
                }
            }
        }
        Log.i(TAG, "Started desktop workbench loopback proxy on 127.0.0.1:${ss.localPort}")
        return true
    }

    @Synchronized
    fun stop() {
        stopInternal()
    }

    /**
     * Permanently shuts down this proxy instance so an in-flight background [ensureStarted]
     * racing with composable disposal cannot bind an orphaned loopback socket or thread pool.
     */
    @Synchronized
    fun dispose() {
        disposed.set(true)
        stopInternal()
    }

    private fun stopInternal() {
        running.set(false)
        boundPort.set(0)
        runCatching { serverSocket?.close() }
        serverSocket = null
        for (ws in activeUpstreamWs) {
            runCatching { ws.close(1001, "proxy stopped") }
            runCatching { ws.cancel() }
        }
        activeUpstreamWs.clear()
        for (sock in activeSockets) {
            runCatching { sock.close() }
        }
        activeSockets.clear()
        acceptExecutor?.shutdownNow()
        acceptExecutor = null
        workerExecutor?.shutdownNow()
        workerExecutor = null
    }

    fun originUrl(): String? {
        val p = boundPort.get()
        return if (running.get() && p > 0) "http://127.0.0.1:$p" else null
    }

    fun isOwnOrigin(rawUrl: String?): Boolean {
        val origin = originUrl() ?: return false
        val clean = rawUrl?.trim() ?: return false
        return clean.startsWith("$origin/") || clean == origin
    }

    fun bootstrapUrl(cascadeId: String? = null, langPref: String = "auto"): String? {
        val origin = originUrl() ?: return null
        val desktopLang = desktopLangQueryParam(langPref)
        val cleanCascade = cascadeId?.trim()?.takeIf { it.isNotEmpty() && !it.contains('/') && !it.contains("..") }
        val targetPath = if (cleanCascade != null) {
            val encId = URLEncoder.encode(cleanCascade, "UTF-8")
            "/c/$encId?view=desktop&embed=app&lang=${URLEncoder.encode(desktopLang, "UTF-8")}"
        } else {
            "/?view=desktop&embed=app&lang=${URLEncoder.encode(desktopLang, "UTF-8")}"
        }
        val encTarget = URLEncoder.encode(targetPath, "UTF-8")
        return "$origin$BOOTSTRAP_PATH?s=$sessionSecret&target=$encTarget"
    }

    fun bootstrapUrl(targetPath: String): String? {
        val origin = originUrl() ?: return null
        val safeTarget = if (normalizedUpstreamMountPrefix != null) {
            sanitizeRootBootstrapTarget(targetPath, normalizedUpstreamMountPrefix)
        } else {
            sanitizeScopedBootstrapTarget(targetPath, normalizedAllowedPrefix)
        } ?: return null
        val encTarget = URLEncoder.encode(safeTarget, "UTF-8")
        return "$origin$BOOTSTRAP_PATH?s=$sessionSecret&target=$encTarget"
    }

    fun cascadeUrl(cascadeId: String, langPref: String = "system"): String? {
        val origin = originUrl() ?: return null
        val clean = cascadeId.trim().takeIf { it.isNotEmpty() && !it.contains('/') && !it.contains("..") } ?: return null
        val desktopLang = desktopLangQueryParam(langPref)
        return "$origin/c/${URLEncoder.encode(clean, "UTF-8")}?view=desktop&embed=app&lang=${URLEncoder.encode(desktopLang, "UTF-8")}"
    }

    private data class ParsedHttpRequestHead(
        val method: String,
        val rawTarget: String,
        val path: String,
        val rawQuery: String?,
        val headers: Map<String, List<String>>
    ) {
        fun firstHeader(name: String): String? =
            headers[name.lowercase(Locale.US)]?.firstOrNull()

        fun combinedCookieHeader(): String? =
            combineCookieHeaderValues(headers["cookie"])
    }

    private data class ParsedHttpRequest(
        val method: String,
        val rawTarget: String,
        val path: String,
        val rawQuery: String?,
        val headers: Map<String, List<String>>,
        val body: ByteArray
    ) {
        fun firstHeader(name: String): String? =
            headers[name.lowercase(Locale.US)]?.firstOrNull()

        fun combinedCookieHeader(): String? =
            combineCookieHeaderValues(headers["cookie"])
    }

    private fun handleClientSocket(socket: Socket) {
        socket.tcpNoDelay = true
        val input = BufferedInputStream(socket.getInputStream(), 16384)
        val output = socket.getOutputStream()

        while (running.get() && !socket.isClosed) {
            socket.soTimeout = 15_000
            // Parse headers only before enforcing Host/cookie/scope auth so unauthenticated local
            // callers can never force up to 64 MB of request-body buffering before rejection.
            val head = try {
                readHttpRequestHead(input) ?: return
            } catch (_: SocketTimeoutException) {
                return
            } catch (e: IOException) {
                Log.d(TAG, "Local HTTP read ended: ${e.message}")
                return
            }

            val expectedPort = boundPort.get()
            if (!isValidLoopbackHostHeader(head.firstHeader("host"), expectedPort)) {
                writeSimpleResponse(output, 403, "Forbidden", "Invalid host")
                return
            }

            if (!isSafeOriginFormTarget(head.rawTarget)) {
                onDiagnosticEvent?.invoke("WARN", "Loopback 400 malformed target path=${redactedLogPath(head.path)}")
                writeSimpleResponse(output, 400, "Bad Request", "Invalid request target")
                return
            }

            if (head.path == BOOTSTRAP_PATH && head.method.equals("GET", ignoreCase = true)) {
                handleBootstrapRequest(head, output)
                return
            }

            val cookieSecret = extractCookieValue(head.combinedCookieHeader(), SESSION_COOKIE_NAME)
            if (!constantTimeEquals(cookieSecret, sessionSecret)) {
                onDiagnosticEvent?.invoke("WARN", "Loopback 403 unauthorized session path=${redactedLogPath(head.path)}")
                writeSimpleResponse(output, 403, "Forbidden", "Unauthorized loopback session")
                return
            }

            if (normalizedUpstreamMountPrefix != null) {
                if (!isSafeRootMountedPath(head.path) || mapLocalTargetToUpstream(head.rawTarget, normalizedUpstreamMountPrefix) == null) {
                    onDiagnosticEvent?.invoke("WARN", "Loopback 403 invalid root-mount path=${redactedLogPath(head.path)}")
                    writeSimpleResponse(output, 403, "Forbidden", "Path out of scope")
                    return
                }
            } else if (!isPathAllowedByScope(head.path, normalizedAllowedPrefix)) {
                onDiagnosticEvent?.invoke("WARN", "Loopback 403 out of scope path=${redactedLogPath(head.path)}")
                writeSimpleResponse(output, 403, "Forbidden", "Path out of scope")
                return
            }

            val isWebSocketUpgrade = head.firstHeader("upgrade")?.equals("websocket", ignoreCase = true) == true &&
                head.firstHeader("connection")?.lowercase(Locale.US)?.contains("upgrade") == true
            if (isWebSocketUpgrade) {
                if (!isValidLoopbackOriginHeader(head.firstHeader("origin"), expectedPort)) {
                    onDiagnosticEvent?.invoke("WARN", "Loopback 403 invalid WS origin path=${redactedLogPath(head.path)}")
                    writeSimpleResponse(output, 403, "Forbidden", "Invalid WebSocket origin")
                    return
                }
                socket.soTimeout = 0
                handleWebSocketProxy(head, input, output) {
                    runCatching { socket.shutdownInput() }
                    runCatching { socket.close() }
                }
                return
            }

            val body = try {
                readHttpRequestBody(input, head.headers)
            } catch (_: SocketTimeoutException) {
                return
            } catch (e: IOException) {
                Log.d(TAG, "Local HTTP body read ended: ${e.message}")
                return
            }
            val req = ParsedHttpRequest(
                method = head.method,
                rawTarget = head.rawTarget,
                path = head.path,
                rawQuery = head.rawQuery,
                headers = head.headers,
                body = body
            )

            val effectiveSsePath = normalizedUpstreamMountPrefix?.let { mapLocalTargetToUpstream(req.path, it) } ?: req.path
            if (isSidecarEventStreamRequest(req.method, effectiveSsePath, req.firstHeader("accept"))) {
                socket.soTimeout = 0
                val handled = handleSidecarSseViaRpcMux(req, input, output)
                if (handled) return
                socket.soTimeout = 15_000
            }

            val keepAlive = handleHttpForward(req, output)
            if (!keepAlive) return
        }
    }

    private fun handleBootstrapRequest(req: ParsedHttpRequestHead, output: OutputStream) {
        val params = parseQueryParams(req.rawQuery)
        val providedSecret = params["s"]
        if (!constantTimeEquals(providedSecret, sessionSecret)) {
            writeSimpleResponse(output, 403, "Forbidden", "Invalid bootstrap token")
            return
        }
        val target = if (normalizedUpstreamMountPrefix != null) {
            sanitizeRootBootstrapTarget(params["target"], normalizedUpstreamMountPrefix) ?: run {
                writeSimpleResponse(output, 403, "Forbidden", "Invalid bootstrap target")
                return
            }
        } else if (normalizedAllowedPrefix != null) {
            sanitizeScopedBootstrapTarget(params["target"], normalizedAllowedPrefix) ?: run {
                writeSimpleResponse(output, 403, "Forbidden", "Invalid bootstrap target")
                return
            }
        } else {
            sanitizeBootstrapTarget(params["target"])
        }
        val head = buildString {
            append("HTTP/1.1 302 Found\r\n")
            append("Location: ").append(target).append("\r\n")
            append("Set-Cookie: ").append(SESSION_COOKIE_NAME).append('=').append(sessionSecret)
                .append("; Path=/; HttpOnly; SameSite=Strict\r\n")
            if (injectDesktopCookies) {
                append("Set-Cookie: agy_view_mode=desktop; Path=/; SameSite=Lax\r\n")
                append("Set-Cookie: mgy_app_embed=1; Path=/; SameSite=Lax\r\n")
            }
            append("Cache-Control: no-store\r\n")
            append("Content-Length: 0\r\n")
            append("Connection: close\r\n\r\n")
        }
        output.write(head.toByteArray(Charsets.US_ASCII))
        output.flush()
    }

    private fun handleHttpForward(req: ParsedHttpRequest, output: OutputStream): Boolean {
        val baseUrl = resolveUpstreamBaseUrl()
        if (baseUrl.isNullOrBlank()) {
            writeSimpleResponse(output, 503, "Service Unavailable", "Gateway endpoint not configured")
            return false
        }
        val upstreamRawTarget = if (normalizedUpstreamMountPrefix != null) {
            mapLocalTargetToUpstream(req.rawTarget, normalizedUpstreamMountPrefix) ?: run {
                writeSimpleResponse(output, 403, "Forbidden", "Path out of scope")
                return false
            }
        } else {
            req.rawTarget
        }
        val upstreamUrl = buildUpstreamUrl(baseUrl, upstreamRawTarget)
        val upstreamBuilder = try {
            Request.Builder().url(upstreamUrl)
        } catch (_: IllegalArgumentException) {
            writeSimpleResponse(output, 400, "Bad Request", "Invalid request target")
            return false
        }

        var contentType: String? = null
        val isScopedSidecar = normalizedAllowedPrefix != null || normalizedUpstreamMountPrefix != null
        for ((key, values) in req.headers) {
            if (!isValidHttpHeaderName(key)) {
                writeSimpleResponse(output, 400, "Bad Request", "Invalid request header")
                return false
            }
            if (key in HOP_BY_HOP_REQUEST_HEADERS || key == "cookie" || key == "authorization" || key == "accept-language") continue
            if (isScopedSidecar && isPrivilegedSidecarBlockedHeader(key)) continue
            if (key == "content-type") contentType = values.firstOrNull()
            for (v in values) {
                if (hasForbiddenHeaderValueChars(v)) {
                    writeSimpleResponse(output, 400, "Bad Request", "Invalid request header value")
                    return false
                }
                try {
                    upstreamBuilder.addHeader(key, v)
                } catch (_: IllegalArgumentException) {
                    writeSimpleResponse(output, 400, "Bad Request", "Invalid request header")
                    return false
                }
            }
        }
        if (normalizedUpstreamMountPrefix != null) {
            upstreamBuilder.header(DEV_PREVIEW_MOUNT_HEADER, "root")
        }
        val forwardedCookie = stripLoopbackCookie(req.combinedCookieHeader(), injectDesktopCookies)
        if (forwardedCookie.isNotEmpty()) {
            try {
                upstreamBuilder.header("Cookie", sanitizeHeaderValue(forwardedCookie))
            } catch (_: IllegalArgumentException) {
                writeSimpleResponse(output, 400, "Bad Request", "Invalid Cookie header")
                return false
            }
        }
        prefs.deviceToken?.trim()?.takeIf { it.isNotEmpty() }?.let { tok ->
            upstreamBuilder.header("Authorization", "Bearer $tok")
        }
        upstreamBuilder.header("Accept-Language", DeviceTitleTargetLanguage.current().bcp47Tag)

        val upperMethod = req.method.uppercase(Locale.US)
        val bodyAllowed = upperMethod !in setOf("GET", "HEAD")
        val requestBody = if (bodyAllowed) {
            req.body.toRequestBody(contentType?.toMediaTypeOrNull())
        } else {
            null
        }
        try {
            upstreamBuilder.method(upperMethod, requestBody)
        } catch (_: IllegalArgumentException) {
            writeSimpleResponse(output, 405, "Method Not Allowed", "Unsupported HTTP method")
            return false
        }

        val response = try {
            forwardHttpClient.newCall(upstreamBuilder.build()).execute()
        } catch (e: IOException) {
            Log.w(TAG, "Upstream HTTP forward failed for ${req.path}: ${e.message}")
            onDiagnosticEvent?.invoke("ERROR", "HTTP forward failed ${req.method} ${redactedLogPath(req.path)}: ${e.message ?: "network error"}")
            writeSimpleResponse(output, 502, "Bad Gateway", "Upstream request failed: ${e.message ?: "network error"}")
            return false
        }

        response.use { resp ->
            if (resp.code >= 400) {
                val snippet = runCatching { resp.peekBody(512).string() }.getOrNull()
                val errTag = extractSafeDiagnosticErrorCode(resp.header("X-Mgy-Error"), snippet)
                val errPart = if (errTag != null) " ($errTag)" else ""
                onDiagnosticEvent?.invoke(
                    if (resp.code >= 500) "ERROR" else "WARN",
                    "HTTP ${resp.code}$errPart ${req.method} ${redactedLogPath(req.path)}"
                )
            }
            resp.header("X-Mgy-Desktop-Status")?.trim()?.takeIf { it.isNotEmpty() }?.let { status ->
                onDesktopStatusObserved?.invoke(status)
            }

            val body = resp.body
            val knownLen = body?.contentLength() ?: 0L
            val isHead = upperMethod == "HEAD"
            val noBodyStatus = resp.code == 204 || resp.code == 304 || resp.code in 100..199
            val clientWantsClose = req.firstHeader("connection")?.lowercase(Locale.US)?.contains("close") == true
            val canStreamWithLength = isHead || noBodyStatus || knownLen >= 0L
            val shouldKeepAlive = !clientWantsClose && canStreamWithLength

            val sb = StringBuilder(512)
            val reason = sanitizeHeaderValue(resp.message.ifEmpty { defaultReasonPhrase(resp.code) })
            sb.append("HTTP/1.1 ").append(resp.code).append(' ').append(reason).append("\r\n")

            for (i in 0 until resp.headers.size) {
                val name = resp.headers.name(i)
                if (!isValidHttpHeaderName(name)) continue
                val lower = name.lowercase(Locale.US)
                if (lower in HOP_BY_HOP_RESPONSE_HEADERS) continue
                val value = sanitizeHeaderValue(resp.headers.value(i))
                if (lower == "set-cookie") {
                    val rejectReserved = normalizedUpstreamMountPrefix != null || normalizedAllowedPrefix != null
                    sanitizeSetCookieForLoopback(value, rejectReservedGatewayCookies = rejectReserved)?.let { cleanCookie ->
                        sb.append("Set-Cookie: ").append(sanitizeHeaderValue(cleanCookie)).append("\r\n")
                    }
                    continue
                }
                if (lower == UPSTREAM_SET_COOKIES_HEADER.lowercase(Locale.US)) {
                    if (normalizedUpstreamMountPrefix != null) {
                        for (rawCookie in parseUpstreamSetCookiesHeader(value)) {
                            sanitizeSetCookieForLoopback(rawCookie, rejectReservedGatewayCookies = true)?.let { cleanCookie ->
                                sb.append("Set-Cookie: ").append(sanitizeHeaderValue(cleanCookie)).append("\r\n")
                            }
                        }
                    }
                    continue
                }
                if (lower == "location") {
                    var rewritten = rewriteRedirectLocation(value, baseUrl)
                    if (normalizedUpstreamMountPrefix != null) {
                        rewritten = stripMountPrefixFromLocation(rewritten, normalizedUpstreamMountPrefix)
                    }
                    sb.append("Location: ").append(sanitizeHeaderValue(rewritten)).append("\r\n")
                    continue
                }
                if (lower == "content-security-policy") {
                    // Preserve CSP except upgrade-insecure-requests which would break http://127.0.0.1 loopback loads.
                    val cleanedCsp = value.replace(CSP_UPGRADE_INSECURE_REGEX, "").trim()
                    if (cleanedCsp.isNotEmpty()) {
                        sb.append(name).append(": ").append(cleanedCsp).append("\r\n")
                    }
                    continue
                }
                sb.append(name).append(": ").append(value).append("\r\n")
            }

            return try {
                if (isHead || noBodyStatus) {
                    if (knownLen >= 0L && isHead) {
                        sb.append("Content-Length: ").append(knownLen).append("\r\n")
                    }
                    sb.append("Connection: ").append(if (shouldKeepAlive) "keep-alive" else "close").append("\r\n\r\n")
                    output.write(sb.toString().toByteArray(Charsets.ISO_8859_1))
                    output.flush()
                    return shouldKeepAlive
                }

                if (knownLen >= 0L) {
                    sb.append("Content-Length: ").append(knownLen).append("\r\n")
                    sb.append("Connection: ").append(if (shouldKeepAlive) "keep-alive" else "close").append("\r\n\r\n")
                    output.write(sb.toString().toByteArray(Charsets.ISO_8859_1))
                    var totalRead = 0L
                    if (knownLen > 0L && body != null) {
                        body.byteStream().use { bs ->
                            val buf = ByteArray(16384)
                            while (true) {
                                val n = bs.read(buf)
                                if (n <= 0) break
                                totalRead += n
                                output.write(buf, 0, n)
                            }
                        }
                    }
                    output.flush()
                    return shouldKeepAlive && totalRead == knownLen
                }

                // Unknown length (e.g. chunked or SSE): stream via HTTP/1.1 chunked encoding.
                sb.append("Transfer-Encoding: chunked\r\n")
                sb.append("Connection: close\r\n\r\n")
                output.write(sb.toString().toByteArray(Charsets.ISO_8859_1))
                output.flush()
                if (body != null) {
                    body.byteStream().use { bs ->
                        val buf = ByteArray(16384)
                        while (true) {
                            val n = bs.read(buf)
                            if (n <= 0) break
                            output.write(Integer.toHexString(n).toByteArray(Charsets.US_ASCII))
                            output.write("\r\n".toByteArray(Charsets.US_ASCII))
                            output.write(buf, 0, n)
                            output.write("\r\n".toByteArray(Charsets.US_ASCII))
                            output.flush()
                        }
                    }
                }
                output.write("0\r\n\r\n".toByteArray(Charsets.US_ASCII))
                output.flush()
                false
            } catch (e: IOException) {
                Log.d(TAG, "Loopback HTTP write aborted for ${req.path}: ${e.message}")
                false
            }
        }
    }

    private fun handleWebSocketProxy(
        req: ParsedHttpRequestHead,
        localInput: InputStream,
        localOutput: OutputStream,
        onCloseLocal: () -> Unit = {}
    ) {
        val wsKey = req.firstHeader("sec-websocket-key")?.trim()
        if (wsKey.isNullOrEmpty()) {
            writeSimpleResponse(localOutput, 400, "Bad Request", "Missing Sec-WebSocket-Key")
            return
        }
        val baseUrl = resolveUpstreamBaseUrl()
        if (baseUrl.isNullOrBlank()) {
            writeSimpleResponse(localOutput, 503, "Service Unavailable", "Gateway endpoint not configured")
            return
        }

        val upstreamWsTarget = if (normalizedUpstreamMountPrefix != null) {
            mapLocalTargetToUpstream(req.rawTarget, normalizedUpstreamMountPrefix) ?: run {
                writeSimpleResponse(localOutput, 403, "Forbidden", "Path out of scope")
                return
            }
        } else {
            req.rawTarget
        }
        val upstreamWsUrl = buildUpstreamWsUrl(baseUrl, upstreamWsTarget)
        val wsReqBuilder = try {
            Request.Builder()
                .url(upstreamWsUrl)
                .header("Accept-Language", DeviceTitleTargetLanguage.current().bcp47Tag)
        } catch (_: IllegalArgumentException) {
            writeSimpleResponse(localOutput, 400, "Bad Request", "Invalid WebSocket target")
            return
        }
        if (normalizedUpstreamMountPrefix != null) {
            wsReqBuilder.header(DEV_PREVIEW_MOUNT_HEADER, "root")
        }
        val forwardedCookie = stripLoopbackCookie(req.combinedCookieHeader(), injectDesktopCookies)
        if (forwardedCookie.isNotEmpty()) {
            try {
                wsReqBuilder.header("Cookie", sanitizeHeaderValue(forwardedCookie))
            } catch (_: IllegalArgumentException) {
                writeSimpleResponse(localOutput, 400, "Bad Request", "Invalid Cookie header")
                return
            }
        }
        prefs.deviceToken?.trim()?.takeIf { it.isNotEmpty() }?.let { tok ->
            wsReqBuilder.header("Authorization", "Bearer $tok")
        }
        val requestedSubprotocol = req.firstHeader("sec-websocket-protocol")?.trim()?.takeIf { it.isNotEmpty() }
        requestedSubprotocol?.let { proto ->
            if (hasForbiddenHeaderValueChars(proto)) {
                writeSimpleResponse(localOutput, 400, "Bad Request", "Invalid WebSocket subprotocol")
                return
            }
            try {
                wsReqBuilder.header("Sec-WebSocket-Protocol", proto)
            } catch (_: IllegalArgumentException) {
                writeSimpleResponse(localOutput, 400, "Bad Request", "Invalid WebSocket subprotocol")
                return
            }
        }
        val upstreamWsBuiltReq = wsReqBuilder.build()
        val isE2eeWs = E2eeCrypto.requiresEncryption(
            upstreamWsBuiltReq.url.scheme,
            upstreamWsBuiltReq.url.host,
            upstreamWsBuiltReq.url.encodedPath
        )

        val writeLock = Any()
        val closed = AtomicBoolean(false)
        val openLatch = java.util.concurrent.CountDownLatch(1)
        val handshakeWrittenLatch = java.util.concurrent.CountDownLatch(1)
        val handshakeSucceeded = AtomicBoolean(false)
        val upstreamOpened = AtomicBoolean(false)
        val upstreamSelectedProtocol = AtomicReference<String?>(null)
        val upstreamFailureMsg = AtomicReference<String?>(null)

        fun sendLocalFrame(opcode: Int, payload: ByteArray) {
            if (closed.get()) return
            // Never emit raw RFC 6455 bytes before the local HTTP/1.1 101 Switching Protocols
            // handshake has been flushed to the client socket.
            if (!handshakeSucceeded.get()) {
                val ready = runCatching { handshakeWrittenLatch.await(5, TimeUnit.SECONDS) }.getOrDefault(false)
                if (!ready || !handshakeSucceeded.get() || closed.get()) return
            }
            synchronized(writeLock) {
                if (closed.get()) return
                try {
                    localOutput.write(encodeServerWsFrame(opcode, payload))
                    localOutput.flush()
                } catch (_: IOException) {
                    closed.set(true)
                }
            }
        }

        val listener = object : WebSocketListener() {
            override fun onOpen(webSocket: WebSocket, response: Response) {
                upstreamOpened.set(true)
                upstreamSelectedProtocol.set(response.header("Sec-WebSocket-Protocol"))
                openLatch.countDown()
            }

            override fun onMessage(webSocket: WebSocket, text: String) {
                sendLocalFrame(0x1, text.toByteArray(Charsets.UTF_8))
            }

            override fun onMessage(webSocket: WebSocket, bytes: ByteString) {
                sendLocalFrame(0x2, bytes.toByteArray())
            }

            override fun onClosing(webSocket: WebSocket, code: Int, reason: String) {
                val closePayload = ByteArray(2)
                closePayload[0] = ((code ushr 8) and 0xFF).toByte()
                closePayload[1] = (code and 0xFF).toByte()
                sendLocalFrame(0x8, closePayload)
                closed.set(true)
                runCatching { webSocket.close(code, reason) }
                // Unblock readClientWsFrame(localInput) so this worker thread cannot hang
                // indefinitely on soTimeout=0 when the local client never closes TCP.
                onCloseLocal()
            }

            override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
                closed.set(true)
                activeUpstreamWs.remove(webSocket)
                onCloseLocal()
            }

            override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
                upstreamFailureMsg.set(t.message ?: response?.message ?: "upstream ws failed")
                openLatch.countDown()
                if (upstreamOpened.get()) {
                    sendLocalFrame(0x8, byteArrayOf(0x03, 0xF3.toByte())) // 1011 Internal Error
                }
                closed.set(true)
                activeUpstreamWs.remove(webSocket)
                if (upstreamOpened.get()) {
                    onCloseLocal()
                }
            }
        }

        val upstreamWs = E2eeWebSocketHelper.openWebSocket(forwardWsClient, upstreamWsBuiltReq, prefs, listener)
        activeUpstreamWs.add(upstreamWs)

        try {
            val signaled = openLatch.await(15, TimeUnit.SECONDS)
            if (!signaled || !upstreamOpened.get()) {
                closed.set(true)
                handshakeWrittenLatch.countDown()
                runCatching { upstreamWs.cancel() }
                activeUpstreamWs.remove(upstreamWs)
                onDiagnosticEvent?.invoke("WARN", "WS upgrade failed path=${redactedLogPath(req.path)}: ${upstreamFailureMsg.get() ?: "timeout"}")
                writeSimpleResponse(localOutput, 502, "Bad Gateway", upstreamFailureMsg.get() ?: "WebSocket upstream timeout")
                return
            }

            val accept = computeWebSocketAccept(wsKey)
            val negotiatedProto = upstreamSelectedProtocol.get()?.trim()?.takeIf { it.isNotEmpty() }
                ?: if (isE2eeWs) {
                    requestedSubprotocol?.split(',')?.firstOrNull()?.trim()?.takeIf { it.isNotEmpty() }
                } else {
                    null
                }
            val handshake = buildString {
                append("HTTP/1.1 101 Switching Protocols\r\n")
                append("Upgrade: websocket\r\n")
                append("Connection: Upgrade\r\n")
                append("Sec-WebSocket-Accept: ").append(accept).append("\r\n")
                negotiatedProto?.let { sanitizeHeaderValue(it) }?.takeIf { it.isNotEmpty() }?.let { proto ->
                    append("Sec-WebSocket-Protocol: ").append(proto).append("\r\n")
                }
                append("\r\n")
            }
            synchronized(writeLock) {
                localOutput.write(handshake.toByteArray(Charsets.US_ASCII))
                localOutput.flush()
                handshakeSucceeded.set(true)
            }
            handshakeWrittenLatch.countDown()

            // Pump local client frames -> upstream WebSocket
            var fragOpcode = 0
            val fragBuf = ByteArrayOutputStream()
            while (running.get() && !closed.get()) {
                val frame = readClientWsFrame(localInput) ?: break
                when (frame.opcode) {
                    0x8 -> { // Close
                        val code = if (frame.payload.size >= 2) {
                            ((frame.payload[0].toInt() and 0xFF) shl 8) or (frame.payload[1].toInt() and 0xFF)
                        } else {
                            1000
                        }
                        closed.set(true)
                        runCatching { upstreamWs.close(code, "") }
                        break
                    }
                    0x9 -> { // Ping -> Pong
                        sendLocalFrame(0xA, frame.payload)
                    }
                    0xA -> { // Pong
                        // no-op
                    }
                    0x1, 0x2 -> {
                        if (frame.fin) {
                            if (frame.opcode == 0x1) {
                                upstreamWs.send(String(frame.payload, Charsets.UTF_8))
                            } else {
                                upstreamWs.send(frame.payload.toByteString())
                            }
                        } else {
                            fragOpcode = frame.opcode
                            fragBuf.reset()
                            fragBuf.write(frame.payload)
                        }
                    }
                    0x0 -> { // Continuation
                        if (fragOpcode != 0) {
                            if (fragBuf.size() + frame.payload.size > MAX_WS_FRAME_BYTES) {
                                throw IOException("Fragmented WebSocket message exceeds limit")
                            }
                            fragBuf.write(frame.payload)
                            if (frame.fin) {
                                val full = fragBuf.toByteArray()
                                fragBuf.reset()
                                val op = fragOpcode
                                fragOpcode = 0
                                if (op == 0x1) {
                                    upstreamWs.send(String(full, Charsets.UTF_8))
                                } else {
                                    upstreamWs.send(full.toByteString())
                                }
                            }
                        }
                    }
                }
            }
        } catch (e: IOException) {
            Log.d(TAG, "Local WS pump closed (${req.path}): ${e.message}")
        } finally {
            closed.set(true)
            handshakeWrittenLatch.countDown()
            runCatching { upstreamWs.close(1000, "local closed") }
            activeUpstreamWs.remove(upstreamWs)
        }
    }

    private fun handleSidecarSseViaRpcMux(
        req: ParsedHttpRequest,
        localInput: InputStream,
        localOutput: OutputStream
    ): Boolean {
        val baseUrl = resolveUpstreamBaseUrl() ?: return false
        val params = parseQueryParams(req.rawQuery)
        val nodeKey = params["mgy_node"]?.trim().orEmpty()
        val muxTarget = if (nodeKey.isNotEmpty()) {
            "/gateway/rpc-mux?mgy_node=${URLEncoder.encode(nodeKey, "UTF-8")}"
        } else {
            "/gateway/rpc-mux"
        }
        val upstreamWsUrl = buildUpstreamWsUrl(baseUrl, muxTarget)
        val wsReqBuilder = Request.Builder()
            .url(upstreamWsUrl)
            .header("Accept-Language", DeviceTitleTargetLanguage.current().bcp47Tag)
        prefs.deviceToken?.trim()?.takeIf { it.isNotEmpty() }?.let { tok ->
            wsReqBuilder.header("Authorization", "Bearer $tok")
        }

        val streamId = 1
        val safeHeaders = filterRpcMuxSidecarHeaders(req.headers)
        val upstreamSseTarget = if (normalizedUpstreamMountPrefix != null) {
            mapLocalTargetToUpstream(req.rawTarget, normalizedUpstreamMountPrefix) ?: return false
        } else {
            req.rawTarget
        }
        val openFrame = encodeRpcMuxOpenFrame(streamId, "GET", upstreamSseTarget, safeHeaders)

        val headWritten = AtomicBoolean(false)
        val headLatch = java.util.concurrent.CountDownLatch(1)
        val done = AtomicBoolean(false)
        val doneLatch = java.util.concurrent.CountDownLatch(1)
        val writeLock = Any()

        fun finishStream(writeTerminator: Boolean) {
            val transitioned = synchronized(writeLock) {
                if (!done.compareAndSet(false, true)) return@synchronized false
                if (writeTerminator && headWritten.get()) {
                    runCatching {
                        localOutput.write("0\r\n\r\n".toByteArray(Charsets.US_ASCII))
                        localOutput.flush()
                    }
                }
                true
            }
            if (!transitioned) return
            headLatch.countDown()
            doneLatch.countDown()
        }

        val listener = object : WebSocketListener() {
            override fun onOpen(webSocket: WebSocket, response: Response) {
                if (!webSocket.send(openFrame.toByteString())) {
                    finishStream(false)
                }
            }

            override fun onMessage(webSocket: WebSocket, bytes: ByteString) {
                if (done.get()) return
                val raw = bytes.toByteArray()
                if (raw.size < 5) return
                val typ = raw[0].toInt() and 0xFF
                val fid = ((raw[1].toInt() and 0xFF) shl 24) or
                    ((raw[2].toInt() and 0xFF) shl 16) or
                    ((raw[3].toInt() and 0xFF) shl 8) or
                    (raw[4].toInt() and 0xFF)
                if (fid != streamId) return
                val payload = if (raw.size > 5) raw.copyOfRange(5, raw.size) else ByteArray(0)

                when (typ) {
                    4 -> { // muxHead
                        val obj = runCatching {
                            Json.parseToJsonElement(String(payload, Charsets.UTF_8)).jsonObject
                        }.getOrNull()
                        if (obj == null) {
                            finishStream(false)
                            return
                        }
                        val status = obj["status"]?.jsonPrimitive?.intOrNull ?: 200
                        val hdrsObj = runCatching { obj["headers"]?.jsonObject }.getOrNull()
                        val sb = StringBuilder(512)
                        sb.append("HTTP/1.1 ").append(status).append(' ').append(defaultReasonPhrase(status)).append("\r\n")
                        var hasContentType = false
                        if (hdrsObj != null) {
                            for ((k, vElem) in hdrsObj) {
                                if (!isValidHttpHeaderName(k)) continue
                                val lower = k.lowercase(Locale.US)
                                if (lower in HOP_BY_HOP_RESPONSE_HEADERS || lower == "set-cookie") continue
                                if (lower == "content-type") hasContentType = true
                                val v = sanitizeHeaderValue(runCatching { vElem.jsonPrimitive.content }.getOrDefault(""))
                                if (lower == "location") {
                                    var rewritten = rewriteRedirectLocation(v, baseUrl)
                                    if (normalizedUpstreamMountPrefix != null) {
                                        rewritten = stripMountPrefixFromLocation(rewritten, normalizedUpstreamMountPrefix)
                                    }
                                    rewritten = sanitizeHeaderValue(rewritten)
                                    if (rewritten.isNotEmpty()) sb.append("Location: ").append(rewritten).append("\r\n")
                                    continue
                                }
                                sb.append(k).append(": ").append(v).append("\r\n")
                            }
                        }
                        if (!hasContentType) {
                            sb.append("Content-Type: text/event-stream; charset=utf-8\r\n")
                        }
                        sb.append("Transfer-Encoding: chunked\r\n")
                        sb.append("Cache-Control: no-cache\r\n")
                        sb.append("Connection: close\r\n\r\n")
                        var skip = false
                        val ok = synchronized(writeLock) {
                            if (done.get() || headWritten.get()) {
                                skip = true
                                return@synchronized false
                            }
                            runCatching {
                                localOutput.write(sb.toString().toByteArray(Charsets.ISO_8859_1))
                                localOutput.flush()
                                headWritten.set(true)
                                true
                            }.getOrDefault(false)
                        }
                        if (skip) return
                        if (!ok) {
                            runCatching { webSocket.send(encodeRpcMuxCancelFrame(streamId).toByteString()) }
                            runCatching { webSocket.close(1000, "local closed") }
                            finishStream(false)
                        } else {
                            headLatch.countDown()
                        }
                    }

                    5 -> { // muxChunk
                        if (payload.isEmpty()) return
                        var skip = false
                        val ok = synchronized(writeLock) {
                            if (done.get() || !headWritten.get()) {
                                skip = true
                                return@synchronized false
                            }
                            runCatching {
                                localOutput.write(Integer.toHexString(payload.size).toByteArray(Charsets.US_ASCII))
                                localOutput.write("\r\n".toByteArray(Charsets.US_ASCII))
                                localOutput.write(payload)
                                localOutput.write("\r\n".toByteArray(Charsets.US_ASCII))
                                localOutput.flush()
                                true
                            }.getOrDefault(false)
                        }
                        if (skip) return
                        if (!ok) {
                            runCatching { webSocket.send(encodeRpcMuxCancelFrame(streamId).toByteString()) }
                            runCatching { webSocket.close(1000, "local closed") }
                            finishStream(false)
                        }
                    }

                    6 -> { // muxEnd
                        finishStream(true)
                        runCatching { webSocket.close(1000, "stream end") }
                    }

                    7 -> { // muxErr
                        finishStream(true)
                        runCatching { webSocket.close(1000, "stream err") }
                    }
                }
            }

            override fun onClosing(webSocket: WebSocket, code: Int, reason: String) {
                finishStream(true)
                runCatching { webSocket.close(code, reason) }
            }

            override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
                activeUpstreamWs.remove(webSocket)
                finishStream(true)
            }

            override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
                activeUpstreamWs.remove(webSocket)
                finishStream(true)
            }
        }

        val upstreamWs = E2eeWebSocketHelper.openWebSocket(forwardWsClient, wsReqBuilder.build(), prefs, listener)
        activeUpstreamWs.add(upstreamWs)

        // Wait for upstream muxHead (bounded) BEFORE touching localInput. Decide commit-vs-fallback
        // atomically under writeLock so muxHead can never write headers after fallback is chosen,
        // and fallback can never run after muxHead committed headers to localOutput.
        try {
            headLatch.await(RPC_MUX_HEAD_TIMEOUT_SECONDS, TimeUnit.SECONDS)
        } catch (_: InterruptedException) {
            Thread.currentThread().interrupt()
        }
        val committed = synchronized(writeLock) {
            if (headWritten.get()) {
                true
            } else {
                done.set(true)
                false
            }
        }
        if (!committed) {
            headLatch.countDown()
            doneLatch.countDown()
            runCatching { upstreamWs.cancel() }
            activeUpstreamWs.remove(upstreamWs)
            return false
        }

        // Headers are committed (handleSidecarSseViaRpcMux will return true and caller closes the socket).
        // Monitor local client disconnect (e.g. EventSource.close() or sheet dismiss) to cancel upstream stream promptly.
        val watchThread = if (!done.get()) {
            Thread({
                try {
                    val sink = ByteArray(256)
                    while (!done.get() && running.get()) {
                        val n = localInput.read(sink)
                        if (n < 0) break
                    }
                } catch (_: IOException) {
                    // Local socket closed
                } finally {
                    val transitioned = synchronized(writeLock) {
                        done.compareAndSet(false, true)
                    }
                    if (transitioned) {
                        runCatching { upstreamWs.send(encodeRpcMuxCancelFrame(streamId).toByteString()) }
                        runCatching { upstreamWs.close(1000, "local disconnect") }
                        doneLatch.countDown()
                    }
                }
            }, "mgy-sidecar-sse-watch").apply {
                isDaemon = true
                start()
            }
        } else {
            null
        }

        try {
            doneLatch.await()
        } catch (_: InterruptedException) {
            Thread.currentThread().interrupt()
        } finally {
            synchronized(writeLock) {
                done.set(true)
            }
            watchThread?.interrupt()
            runCatching { upstreamWs.close(1000, "done") }
            activeUpstreamWs.remove(upstreamWs)
        }
        return true
    }

    private fun resolveUpstreamBaseUrl(): String? {
        val avoidLan = connectionManager?.let { !it.isDirectWifi } ?: false
        return (prefs.getEffectiveGatewayUrl(avoidLan, connectionManager) ?: prefs.gatewayBaseUrl)
            ?.trim()
            ?.trimEnd('/')
            ?.takeIf { it.isNotEmpty() }
    }

    private fun buildUpstreamUrl(baseUrl: String, rawTarget: String): String {
        val normalizedTarget = if (rawTarget.startsWith("/")) rawTarget else "/$rawTarget"
        return "$baseUrl$normalizedTarget"
    }

    private fun buildUpstreamWsUrl(baseUrl: String, rawTarget: String): String {
        val wsBase = when {
            baseUrl.startsWith("https://", ignoreCase = true) -> "wss://" + baseUrl.substring(8)
            baseUrl.startsWith("http://", ignoreCase = true) -> "ws://" + baseUrl.substring(7)
            else -> baseUrl
        }
        val normalizedTarget = if (rawTarget.startsWith("/")) rawTarget else "/$rawTarget"
        return "$wsBase$normalizedTarget"
    }

    @Throws(IOException::class)
    private fun readHttpRequestHead(input: BufferedInputStream): ParsedHttpRequestHead? {
        val headerBytes = ByteArrayOutputStream()
        var state = 0
        while (true) {
            val b = input.read()
            if (b < 0) {
                return if (headerBytes.size() == 0) null else throw EOFException("Incomplete HTTP headers")
            }
            headerBytes.write(b)
            if (headerBytes.size() > MAX_HEADER_BYTES) {
                throw IOException("HTTP headers exceed $MAX_HEADER_BYTES bytes")
            }
            state = when (state) {
                0 -> if (b == '\r'.code) 1 else 0
                1 -> if (b == '\n'.code) 2 else if (b == '\r'.code) 1 else 0
                2 -> if (b == '\r'.code) 3 else 0
                3 -> if (b == '\n'.code) 4 else if (b == '\r'.code) 1 else 0
                else -> 0
            }
            if (state == 4) break
        }

        val headerText = String(headerBytes.toByteArray(), Charsets.ISO_8859_1)
        val lines = headerText.split("\r\n").filter { it.isNotEmpty() }
        if (lines.isEmpty()) return null
        val reqParts = lines[0].split(' ')
        if (reqParts.size < 2) throw IOException("Malformed HTTP request line")
        val method = reqParts[0].trim()
        val rawTarget = reqParts[1].trim()
        val qIdx = rawTarget.indexOf('?')
        val path = if (qIdx >= 0) rawTarget.substring(0, qIdx) else rawTarget
        val rawQuery = if (qIdx >= 0) rawTarget.substring(qIdx + 1) else null

        val headers = LinkedHashMap<String, MutableList<String>>()
        for (i in 1 until lines.size) {
            val line = lines[i]
            val colon = line.indexOf(':')
            if (colon <= 0) continue
            val k = line.substring(0, colon).trim().lowercase(Locale.US)
            val v = line.substring(colon + 1).trim()
            headers.getOrPut(k) { mutableListOf() }.add(v)
        }

        return ParsedHttpRequestHead(
            method = method,
            rawTarget = rawTarget,
            path = path,
            rawQuery = rawQuery,
            headers = headers
        )
    }

    @Throws(IOException::class)
    private fun readHttpRequestBody(
        input: BufferedInputStream,
        headers: Map<String, List<String>>
    ): ByteArray {
        return when (val framing = resolveRequestBodyFraming(headers)) {
            BodyFraming.Chunked -> readChunkedBody(input)
            is BodyFraming.Fixed -> if (framing.length > 0) {
                val buf = ByteArray(framing.length)
                readFully(input, buf)
                buf
            } else {
                ByteArray(0)
            }
        }
    }

    @Throws(IOException::class)
    private fun readCrLfLineBounded(input: InputStream): String? =
        readCrLfLineWithLimit(input, MAX_LINE_BYTES)

    private fun writeSimpleResponse(output: OutputStream, status: Int, reason: String, bodyText: String) {
        val bodyBytes = bodyText.toByteArray(Charsets.UTF_8)
        val head = buildString {
            append("HTTP/1.1 ").append(status).append(' ').append(reason).append("\r\n")
            append("Content-Type: text/plain; charset=utf-8\r\n")
            append("Content-Length: ").append(bodyBytes.size).append("\r\n")
            append("Cache-Control: no-store\r\n")
            append("Connection: close\r\n\r\n")
        }
        runCatching {
            output.write(head.toByteArray(Charsets.US_ASCII))
            output.write(bodyBytes)
            output.flush()
        }
    }

    private fun defaultReasonPhrase(code: Int): String = when (code) {
        200 -> "OK"
        201 -> "Created"
        204 -> "No Content"
        301 -> "Moved Permanently"
        302 -> "Found"
        304 -> "Not Modified"
        400 -> "Bad Request"
        401 -> "Unauthorized"
        403 -> "Forbidden"
        404 -> "Not Found"
        409 -> "Conflict"
        500 -> "Internal Server Error"
        502 -> "Bad Gateway"
        503 -> "Service Unavailable"
        else -> "Status"
    }
}
