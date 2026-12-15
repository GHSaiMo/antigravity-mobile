package com.antigravity.mobile.data.service

import com.antigravity.mobile.data.model.GatewayProfile
import com.antigravity.mobile.data.model.GatewayRuntimeState
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.Interceptor
import okhttp3.Request
import okhttp3.Response
import org.json.JSONObject
import java.util.Locale
import java.util.concurrent.ConcurrentHashMap

/**
 * Per-request override tag used during manual pairing before a gateway profile exists in storage.
 * [CloudflareAccessNetworkInterceptor] honors it strictly when the request URL matches [origin].
 */
data class CloudflareAccessOverrideTag(
    val origin: String,
    val clientId: String,
    val clientSecret: String
)

/**
 * Strictly origin-scoped Cloudflare Access Service Token (`CF-Access-Client-Id` /
 * `CF-Access-Client-Secret`) coordinator for self-hosted custom HTTPS domains.
 *
 * Security invariants:
 * - Headers are ONLY injected on exact `(https, host, port)` matches for an eligible user-owned
 *   public HTTPS custom domain (never LAN, Tailscale, `trycloudflare.com`, or official relays).
 * - Cross-origin redirects on sensitive or CF-Access-protected requests are blocked at the network
 *   layer before OkHttp follows them, so credentials never leak to `*.cloudflareaccess.com` or any
 *   third-party host.
 * - Cloudflare Access rejections (302 login redirect, 403/401 edge HTML/non-MGY-JSON blocks) are
 *   tagged `X-Mgy-Error: cf_access_rejected` so MGY device pairing is never misclassified as revoked.
 */
object CloudflareAccessAuth {
    const val HEADER_CLIENT_ID = "CF-Access-Client-Id"
    const val HEADER_CLIENT_SECRET = "CF-Access-Client-Secret"
    const val HEADER_BLOCKED_LOCATION = "X-Mgy-Blocked-Location"
    const val ERROR_CODE = "cf_access_rejected"

    data class Credentials(
        val clientId: String,
        val clientSecret: String
    )

    @Volatile
    private var activeEntry: Pair<String, Credentials>? = null

    private val profileEntries = ConcurrentHashMap<String, Pair<String, Credentials>>()

    fun sanitizeHeaderValue(raw: String?): String? {
        if (raw == null) return null
        val cleaned = buildString(raw.length) {
            for (ch in raw) {
                val code = ch.code
                if (code < 0x20 || code == 0x7F) continue
                append(ch)
            }
        }.trim()
        return cleaned.ifEmpty { null }
    }

    fun isOfficialOrQuickTunnelHost(rawHost: String): Boolean {
        val clean = ConnectionManager.extractHost(rawHost).trim('[', ']').lowercase(Locale.ROOT)
        if (clean.isEmpty()) return false
        if (clean == "trycloudflare.com" || clean.endsWith(".trycloudflare.com")) return true
        if (clean == "multigravity.app" || clean.endsWith(".multigravity.app")) return true
        if (clean == "jiuge.space" || clean.endsWith(".jiuge.space")) return true
        return ConnectionManager.isRelayHost(clean)
    }

    /**
     * Normalizes an `https://` or `wss://` [HttpUrl] to `"https://<host>:<port>"` ONLY when it is
     * an eligible user-controlled public custom HTTPS origin.
     */
    fun normalizedCustomOrigin(url: HttpUrl?): String? {
        if (url == null) return null
        if (url.username.isNotEmpty() || url.password.isNotEmpty()) return null
        val scheme = url.scheme.lowercase(Locale.ROOT)
        if (scheme != "https" && scheme != "wss") return null
        val host = url.host.trim('[', ']').lowercase(Locale.ROOT)
        if (host.isEmpty()) return null
        if (ConnectionManager.isPrivateOrTailscaleHost(host)) return null
        if (isOfficialOrQuickTunnelHost(host)) return null
        val formattedHost = if (host.contains(':')) "[$host]" else host
        val port = if (url.port > 0) url.port else 443
        return "https://$formattedHost:$port"
    }

    fun normalizedCustomOrigin(raw: String?): String? {
        val clean = raw?.trim()?.trimEnd('/')?.takeIf { it.isNotEmpty() } ?: return null
        val normalizedScheme = when {
            clean.startsWith("wss://", ignoreCase = true) -> "https://" + clean.substring(6)
            else -> clean
        }
        val parsed = normalizedScheme.toHttpUrlOrNull() ?: return null
        return normalizedCustomOrigin(parsed)
    }

    /** Human-readable origin label (`https://host` or `https://host:port`) for UI scoping hints. */
    fun displayOrigin(raw: String?): String? {
        val clean = raw?.trim()?.trimEnd('/')?.takeIf { it.isNotEmpty() } ?: return null
        val normalizedScheme = when {
            clean.startsWith("wss://", ignoreCase = true) -> "https://" + clean.substring(6)
            else -> clean
        }
        val parsed = normalizedScheme.toHttpUrlOrNull() ?: return null
        if (normalizedCustomOrigin(parsed) == null) return null
        val host = parsed.host.trim('[', ']').lowercase(Locale.ROOT)
        val formattedHost = if (host.contains(':')) "[$host]" else host
        return if (parsed.port == 443) "https://$formattedHost" else "https://$formattedHost:${parsed.port}"
    }

    fun isEligibleCustomOrigin(raw: String?): Boolean = normalizedCustomOrigin(raw) != null

    fun eligibleCustomOrigin(profile: GatewayProfile): String? {
        return normalizedCustomOrigin(profile.customServerUrl)
            ?: normalizedCustomOrigin(profile.primaryCloudUrl)
    }

    fun syncActive(origin: String?, clientId: String?, clientSecret: String?) {
        val cleanOrigin = normalizedCustomOrigin(origin)
        val cleanId = sanitizeHeaderValue(clientId)
        val cleanSecret = sanitizeHeaderValue(clientSecret)
        activeEntry = if (cleanOrigin != null && cleanId != null && cleanSecret != null) {
            cleanOrigin to Credentials(cleanId, cleanSecret)
        } else {
            null
        }
    }

    fun syncProfile(profileId: String, origin: String?, clientId: String?, clientSecret: String?) {
        val cleanOrigin = normalizedCustomOrigin(origin)
        val cleanId = sanitizeHeaderValue(clientId)
        val cleanSecret = sanitizeHeaderValue(clientSecret)
        if (cleanOrigin != null && cleanId != null && cleanSecret != null) {
            profileEntries[profileId] = cleanOrigin to Credentials(cleanId, cleanSecret)
        } else {
            profileEntries.remove(profileId)
        }
    }

    fun clearProfile(profileId: String) {
        profileEntries.remove(profileId)
        if (GatewayRuntimeState.activeProfileId == profileId) {
            activeEntry = null
        }
    }

    fun clearAll() {
        activeEntry = null
        profileEntries.clear()
    }

    internal fun resolveForRequest(request: Request): Pair<String, Credentials>? {
        val overrideTag = request.tag(CloudflareAccessOverrideTag::class.java)
        if (overrideTag != null) {
            val cleanOrigin = normalizedCustomOrigin(overrideTag.origin)
            val cleanId = sanitizeHeaderValue(overrideTag.clientId)
            val cleanSecret = sanitizeHeaderValue(overrideTag.clientSecret)
            if (cleanOrigin != null && cleanId != null && cleanSecret != null) {
                return cleanOrigin to Credentials(cleanId, cleanSecret)
            }
            return null
        }

        val ctx = request.tag(E2eeContextTag::class.java)?.context
        if (ctx != null) {
            val cleanOrigin = normalizedCustomOrigin(ctx.cfAccessOrigin)
            val cleanId = sanitizeHeaderValue(ctx.cfAccessClientId)
            val cleanSecret = sanitizeHeaderValue(ctx.cfAccessClientSecret)
            if (cleanOrigin != null && cleanId != null && cleanSecret != null) {
                return cleanOrigin to Credentials(cleanId, cleanSecret)
            }
            return profileEntries[ctx.profileId]
        }

        val activeId = GatewayRuntimeState.activeProfileId
        if (!activeId.isNullOrBlank()) {
            profileEntries[activeId]?.let { return it }
        }
        return activeEntry
    }

    fun isSameOrigin(a: HttpUrl, b: HttpUrl): Boolean {
        if (!a.scheme.equals(b.scheme, ignoreCase = true)) return false
        val hA = a.host.trim('[', ']').lowercase(Locale.ROOT)
        val hB = b.host.trim('[', ']').lowercase(Locale.ROOT)
        if (hA.isEmpty() || hA != hB) return false
        return a.port == b.port
    }

    fun hasSensitiveAuthHeaders(request: Request): Boolean {
        if (!request.header("Authorization").isNullOrBlank()) return true
        if (!request.header("X-Antigravity-Token").isNullOrBlank()) return true
        if (!request.header("x-device-token").isNullOrBlank()) return true
        if (!request.header(E2eeCrypto.HEADER_DEVICE_ID).isNullOrBlank()) return true
        if (!request.header(HEADER_CLIENT_ID).isNullOrBlank()) return true
        if (!request.header(HEADER_CLIENT_SECRET).isNullOrBlank()) return true
        return false
    }

    fun isCloudflareAccessRedirectLocation(location: String?): Boolean {
        val raw = location?.trim()?.takeIf { it.isNotEmpty() } ?: return false
        val lower = raw.lowercase(Locale.ROOT)
        if (lower.contains("/cdn-cgi/access/login") || lower.contains("/cdn-cgi/access/")) {
            return true
        }
        val parsed = raw.toHttpUrlOrNull() ?: return false
        val host = parsed.host.trim('[', ']').lowercase(Locale.ROOT)
        return host == "cloudflareaccess.com" || host.endsWith(".cloudflareaccess.com")
    }

    fun isMgyJsonErrorBody(rawBody: String?): Boolean {
        val trimmed = rawBody?.trim().orEmpty()
        if (!trimmed.startsWith("{")) return false
        return try {
            val obj = JSONObject(trimmed)
            obj.optString("error").trim().isNotEmpty() || obj.optString("code").trim().isNotEmpty()
        } catch (_: Exception) {
            false
        }
    }

    fun isCloudflareAccessRejectionBody(rawBody: String?): Boolean {
        val trimmed = rawBody?.trim().orEmpty()
        if (trimmed.isEmpty()) return false
        if (isMgyJsonErrorBody(trimmed)) return false
        val lower = trimmed.take(2048).lowercase(Locale.ROOT)
        if (lower.contains("cloudflareaccess.com") ||
            lower.contains("/cdn-cgi/access/") ||
            lower.contains("cloudflare access") ||
            lower.contains("access.denied") ||
            lower.contains("cf-access")
        ) {
            return true
        }
        if ((lower.contains("<!doctype html") || lower.contains("<html")) &&
            (lower.contains("cloudflare") || lower.contains("forbidden") || lower.contains("access denied") || lower.contains("sign in"))
        ) {
            return true
        }
        return false
    }

    fun isCloudflareAccessRejection(response: Response, bodySnippet: String? = null): Boolean {
        val mgyErr = response.header("X-Mgy-Error")?.trim().orEmpty()
        if (mgyErr.isNotEmpty()) {
            return mgyErr.equals(ERROR_CODE, ignoreCase = true)
        }
        val location = response.header("Location") ?: response.header(HEADER_BLOCKED_LOCATION)
        val status = response.code
        if (status in 300..399) {
            return isCloudflareAccessRedirectLocation(location)
        }
        if (status == 401 || status == 403) {
            val snippet = bodySnippet ?: runCatching { response.peekBody(2048L).string() }.getOrNull()
            if (isMgyJsonErrorBody(snippet)) {
                return false
            }
            if (isCloudflareAccessRedirectLocation(location)) {
                return true
            }
            if (isCloudflareAccessRejectionBody(snippet)) {
                return true
            }
            val contentType = response.header("Content-Type")?.lowercase(Locale.ROOT).orEmpty()
            val isHtml = contentType.contains("text/html")
            val isJson = contentType.contains("application/json")
            val hasCfAccessHeader = (0 until response.headers.size).any { i ->
                response.headers.name(i).lowercase(Locale.ROOT).startsWith("cf-access-")
            }
            val isCloudflareEdge = response.header("Server")?.contains("cloudflare", ignoreCase = true) == true ||
                !response.header("CF-Ray").isNullOrBlank()
            if (hasCfAccessHeader && !isJson) {
                return true
            }
            if (isHtml && isCloudflareEdge) {
                return true
            }
            if (snippet.isNullOrBlank() && status == 403 && isHtml) {
                return true
            }
        }
        return false
    }
}

/**
 * Network-layer interceptor attached to [SharedOkHttpClient.root] covering ALL REST, E2EE outer,
 * pairing, health probe, attachment, media, and WebSocket requests:
 * 1. Injects `CF-Access-Client-Id` & `CF-Access-Client-Secret` ONLY on exact matching custom HTTPS
 *    origins (and strips them on every non-matching origin).
 * 2. Stops cross-origin 3xx redirects on authenticated / CF-Access-protected requests (including
 *    `302 -> *.cloudflareaccess.com`) before OkHttp's RetryAndFollowUpInterceptor can follow them,
 *    preserving the original 302 status and stamping `X-Mgy-Error: cf_access_rejected`.
 */
class CloudflareAccessNetworkInterceptor : Interceptor {
    override fun intercept(chain: Interceptor.Chain): Response {
        val original = chain.request()
        val targetOrigin = CloudflareAccessAuth.normalizedCustomOrigin(original.url)
        val resolved = CloudflareAccessAuth.resolveForRequest(original)

        val requestBuilder = original.newBuilder()
        val shouldAttach = targetOrigin != null && resolved != null && targetOrigin == resolved.first
        if (shouldAttach) {
            val creds = resolved!!.second
            requestBuilder
                .header(CloudflareAccessAuth.HEADER_CLIENT_ID, creds.clientId)
                .header(CloudflareAccessAuth.HEADER_CLIENT_SECRET, creds.clientSecret)
        } else {
            // Defense in depth: never transmit CF Access headers to any non-matching origin.
            requestBuilder
                .removeHeader(CloudflareAccessAuth.HEADER_CLIENT_ID)
                .removeHeader(CloudflareAccessAuth.HEADER_CLIENT_SECRET)
        }
        val finalRequest = requestBuilder.build()
        val response = chain.proceed(finalRequest)

        val status = response.code
        if (status in 300..399) {
            val location = response.header("Location")?.trim()
            if (!location.isNullOrEmpty()) {
                val isCfRedirect = CloudflareAccessAuth.isCloudflareAccessRedirectLocation(location)
                val resolvedTarget = original.url.resolve(location)
                val isCrossOrigin = resolvedTarget == null || !CloudflareAccessAuth.isSameOrigin(original.url, resolvedTarget)
                val isSensitive = shouldAttach || CloudflareAccessAuth.hasSensitiveAuthHeaders(finalRequest)
                if (isCfRedirect || (isSensitive && isCrossOrigin)) {
                    // Stripping `Location` prevents OkHttp's RetryAndFollowUpInterceptor from
                    // following the redirect or leaking headers to the redirect target.
                    val outBuilder = response.newBuilder()
                        .removeHeader("Location")
                        .header(CloudflareAccessAuth.HEADER_BLOCKED_LOCATION, location)
                    if (isCfRedirect) {
                        outBuilder.header("X-Mgy-Error", CloudflareAccessAuth.ERROR_CODE)
                    }
                    return outBuilder.build()
                }
            }
            return response
        }

        if ((status == 401 || status == 403) &&
            response.header("X-Mgy-Error").isNullOrBlank() &&
            CloudflareAccessAuth.isCloudflareAccessRejection(response)
        ) {
            return response.newBuilder()
                .header("X-Mgy-Error", CloudflareAccessAuth.ERROR_CODE)
                .build()
        }

        return response
    }
}
