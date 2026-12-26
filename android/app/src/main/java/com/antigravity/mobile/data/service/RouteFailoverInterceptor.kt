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
    private fun canSafelyFailover(request: Request, error: IOException): Boolean =
        Companion.canSafelyFailover(request, error)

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
        internal fun canSafelyFailover(request: Request, error: IOException): Boolean {
            if (request.body?.isOneShot() == true) {
                return false
            }
            val isConnectTimeout = error is java.net.SocketTimeoutException &&
                error.message?.contains("connect", ignoreCase = true) == true
            val isReadTimeout = error is java.net.SocketTimeoutException && !isConnectTimeout
            // A file download that already exhausted its full read timeout should surface the timeout
            // immediately so the user can retry or cancel, rather than chaining another full timeout
            // window across relay failover nodes behind the "Downloading..." dialog.
            if (isReadTimeout && request.url.encodedPath.endsWith("/api/v1/files/raw")) {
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
                isConnectTimeout
        }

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

        /**
         * Safely builds a failover target [HttpUrl] without throwing on malformed URIs or
         * invalid schemes/ports (which would otherwise crash OkHttp's `AsyncCall` dispatcher).
         */
        internal fun buildFallbackUrl(originalUrl: HttpUrl, targetBaseUrl: String): HttpUrl? {
            val clean = targetBaseUrl.trim().trimEnd('/')
            if (clean.isEmpty()) return null
            val targetUri = runCatching {
                java.net.URI(if (!clean.contains("://")) "https://$clean" else clean)
            }.getOrNull() ?: return null
            val newScheme = (targetUri.scheme ?: "https").lowercase()
            if (newScheme != "https" && newScheme != "http") return null
            val newHost = targetUri.host ?: ConnectionManager.extractHost(clean)
            if (newHost.isBlank()) return null
            if (newScheme != "https" && !ConnectionManager.isPrivateOrTailscaleHost(newHost)) {
                return null
            }
            val newPort = when {
                targetUri.port in 1..65535 -> targetUri.port
                targetUri.port == -1 -> if (newScheme == "https") 443 else 80
                else -> return null
            }
            return runCatching {
                originalUrl.newBuilder()
                    .scheme(newScheme)
                    .host(newHost)
                    .port(newPort)
                    .build()
            }.getOrNull()
        }

        internal fun toInterceptorIOException(contextMessage: String, error: Exception): IOException {
            return error as? IOException ?: IOException("$contextMessage: ${error.message}", error)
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
        val fallbackUrl = buildFallbackUrl(request.url, clean) ?: return null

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
                connectionManager?.recordTransportSuccess(originOf(originalUrl), reqEpoch)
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
                            Log.w("ApiClient", "Retry on migrated relay ${DiagnosticLogStore.sanitize(migratedUrl)} failed: ${DiagnosticLogStore.sanitize(retryEx.message.orEmpty())}")
                            throw toInterceptorIOException("Migrated relay retry failed", retryEx)
                        }
                    }
                }
            }
            if (response.code == 502 || response.code == 503 || response.code == 530) {
                if (!isGatewayUpstreamUnavailableResponse(response)) {
                    connectionManager?.recordTransportFailure(originOf(originalUrl), prefs, reqEpoch)
                }
            }
            return response
        }

        val e = initialError!!
        connectionManager?.recordTransportFailure(originOf(originalUrl), prefs, reqEpoch)
        if (GatewayRuntimeState.epoch != reqEpoch || !canSafelyFailover(request, e)) {
            throw e
        }
        val cloud = prefs.primaryCloudUrl?.trim()?.trimEnd('/')
        var failedCloudOrigin: String? = null
        var migrationAttempted = false
        if (!cloud.isNullOrBlank()) {
            val cloudHost = ConnectionManager.extractHost(cloud)
            if (!originalHost.equals(cloudHost, ignoreCase = true)) {
                Log.w("ApiClient", "Request to $originalHost failed (${DiagnosticLogStore.sanitize(e.message.orEmpty())}). Failing over to cloud domain: ${DiagnosticLogStore.sanitize(cloud)}")
                val fallbackResponse = try {
                    retryOnTargetBase(chain, request, cloud, reqEpoch)
                } catch (fallbackEx: Exception) {
                    Log.w("ApiClient", "Failover to ${DiagnosticLogStore.sanitize(cloud)} also failed: ${DiagnosticLogStore.sanitize(fallbackEx.message.orEmpty())}")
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
                                Log.w("ApiClient", "Failover to migrated relay ${DiagnosticLogStore.sanitize(migratedUrl)} failed: ${DiagnosticLogStore.sanitize(migEx.message.orEmpty())}")
                                throw toInterceptorIOException("Migrated relay failover failed", migEx)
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
                    Log.w("ApiClient", "Failover to migrated relay ${DiagnosticLogStore.sanitize(migratedUrl)} also failed: ${DiagnosticLogStore.sanitize(migEx.message.orEmpty())}")
                }
            }
        }
        throw e
    }
}
