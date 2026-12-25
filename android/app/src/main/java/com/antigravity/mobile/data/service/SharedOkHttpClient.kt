package com.antigravity.mobile.data.service

import okhttp3.ConnectionPool
import okhttp3.Dispatcher
import okhttp3.OkHttpClient

/**
 * Single process-wide root [OkHttpClient] singleton.
 *
 * Every network subsystem (`ApiClient`, `ConnectionManager`, `StreamWebSocketClient`,
 * `ConversationEventsClient`, `VoiceCallManager`, `AgentEmbedView`, `AppUpdateInstaller`)
 * derives its configured client via [newBuilder], sharing ONE [ConnectionPool],
 * ONE [Dispatcher], HTTP/2 connection coalescing, TLS session resumption, and atomic
 * [evictAll] on network/VPN/route transitions.
 */
object SharedOkHttpClient {
    val connectionPool: ConnectionPool = ConnectionPool()

    val dispatcher: Dispatcher = Dispatcher().apply {
        maxRequests = 64
        maxRequestsPerHost = 12
    }

    /**
     * Dedicated process-wide Dispatcher shared across all [ConnectionManager] probe clients so
     * failover health probes never starve or deadlock [dispatcher], while preventing cold-start
     * receivers/services/widgets from leaking new ThreadPoolExecutors per ConnectionManager.
     */
    val probeDispatcher: Dispatcher = Dispatcher().apply {
        maxRequests = 32
        maxRequestsPerHost = 8
    }

    val root: OkHttpClient by lazy {
        OkHttpClient.Builder()
            .connectionPool(connectionPool)
            .dispatcher(dispatcher)
            .dns(CloudflareOptimizedDns)
            // Block cross-scheme SSL downgrade redirects (e.g. https://public -> http://127.0.0.1/LAN)
            // across all derived clients (ApiClient, ConnectionManager, AgentEmbedView, WebSockets, updater).
            .followSslRedirects(false)
            // Enforce LAN/Tailscale-only cleartext policy on EVERY network hop (including 3xx redirects
            // and clients built directly from SharedOkHttpClient like AppUpdateInstaller / AgentEmbedView).
            .addNetworkInterceptor(LanCleartextSecurityInterceptor())
            // Strictly scope optional Cloudflare Access Service Token headers to the configured custom
            // HTTPS origin and block cross-origin redirects before OkHttp can follow them.
            .addNetworkInterceptor(CloudflareAccessNetworkInterceptor())
            .build()
    }

    fun newBuilder(): OkHttpClient.Builder = root.newBuilder()

    fun evictAll() {
        runCatching { connectionPool.evictAll() }
    }
}
