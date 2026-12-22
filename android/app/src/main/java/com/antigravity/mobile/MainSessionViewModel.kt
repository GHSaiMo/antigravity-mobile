package com.antigravity.mobile

import android.Manifest
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import android.os.Bundle
import android.util.Log
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.ActivityResultLauncher
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.AnimatedContentTransitionScope
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.animation.expandHorizontally
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkHorizontally
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.VerticalDivider
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.zIndex
import androidx.core.content.ContextCompat
import androidx.navigation.NavHostController
import androidx.navigation.NavType
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.rememberNavController
import androidx.navigation.navArgument
import com.antigravity.mobile.data.model.PairingInfo
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.AppReviewManager
import com.antigravity.mobile.data.service.CacheManager
import com.antigravity.mobile.data.service.ConnectionManager
import com.antigravity.mobile.data.service.DemoGateway
import com.antigravity.mobile.data.service.DraftSyncManager
import com.antigravity.mobile.data.service.FcmTokenManager
import com.antigravity.mobile.data.service.GatewayProfileStore
import com.antigravity.mobile.data.service.GatewaySwitcher
import com.antigravity.mobile.data.service.HomeScreenQuickAction
import com.antigravity.mobile.data.service.LiveActivityNotificationManager
import com.antigravity.mobile.data.service.LiveUpdateSupport
import com.antigravity.mobile.data.service.NotificationActionReceiver
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.data.service.StreamWebSocketClient
import com.antigravity.mobile.ui.viewmodel.clearBackgroundStateWithoutReconnect
import com.antigravity.mobile.ui.viewmodel.detachActiveStreamForRouteExit
import com.antigravity.mobile.ui.viewmodel.handleAppBackgrounded
import com.antigravity.mobile.ui.viewmodel.handleAppForegrounded
import com.antigravity.mobile.ui.viewmodel.resetSession
import com.antigravity.mobile.ui.screen.ChatScreen
import com.antigravity.mobile.ui.screen.ConversationListScreen
import com.antigravity.mobile.ui.screen.ManualPairingBottomSheet
import com.antigravity.mobile.ui.screen.PairingScreen
import com.antigravity.mobile.ui.screen.SplitChatDestination
import com.antigravity.mobile.ui.screen.SplitDetailEmptyState
import com.antigravity.mobile.ui.screen.SplitDetailStack
import com.antigravity.mobile.ui.screen.TabletSplitLayoutConfig
import com.antigravity.mobile.ui.components.isCameraUnavailableOrRestricted
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.viewmodel.ChatViewModel
import com.antigravity.mobile.ui.viewmodel.ConversationListViewModel
import com.antigravity.mobile.ui.viewmodel.PairingViewModel
import com.google.zxing.client.android.Intents
import com.journeyapps.barcodescanner.ScanOptions
import java.net.URLDecoder
import java.net.URLEncoder
import com.antigravity.mobile.ui.viewmodel.prepareSession
import com.antigravity.mobile.ui.viewmodel.refresh
import com.antigravity.mobile.ui.viewmodel.retryLoadMessages
import com.antigravity.mobile.ui.viewmodel.switchDraftProject
import com.antigravity.mobile.ui.viewmodel.addAttachmentsFromUris
import com.antigravity.mobile.data.service.ShareInbox
import com.antigravity.mobile.data.model.ConversationStatus
import com.antigravity.mobile.ui.components.ShareTargetSheet
import androidx.core.content.IntentCompat
import androidx.lifecycle.ViewModel
import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.lifecycleScope
import androidx.navigation.compose.currentBackStackEntryAsState
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.collectAsState
import androidx.compose.ui.unit.dp
import android.net.Uri
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

internal fun encodeChatRouteSegment(value: String): String {
    val nonEmpty = value.ifEmpty { " " }
    return URLEncoder.encode(nonEmpty, "UTF-8").replace("+", "%20")
}

internal fun buildChatRoute(
    cascadeId: String,
    title: String,
    isNew: Boolean,
    isUnread: Boolean,
    statusName: String
): String {
    val encodedId = encodeChatRouteSegment(cascadeId)
    val encodedTitle = encodeChatRouteSegment(title)
    return "chat/$encodedId/$encodedTitle?isNew=$isNew&isUnread=$isUnread&status=$statusName"
}

internal enum class PairingEntrySource {
    EXTERNAL_DEEP_LINK,
    IN_APP_QR_SCAN
}

internal sealed interface PairingRoutingDecision {
    data class RequireConfirmation(val info: PairingInfo) : PairingRoutingDecision
    data class PairImmediately(val info: PairingInfo, val asAdditionalGateway: Boolean) : PairingRoutingDecision
    data object InvalidUri : PairingRoutingDecision
}

/**
 * Determines whether a pairing URI must present an explicit target-host confirmation dialog
 * before initiating network pairing:
 * - External `ACTION_VIEW` deep links (`agy://pair?...`) ALWAYS require user confirmation,
 *   including when the app is currently unpaired (prevents silent auto-pairing from links).
 * - In-app QR scans stay one-tap without an extra confirmation dialog.
 */
internal fun resolvePairingRouting(
    source: PairingEntrySource,
    isPaired: Boolean,
    uriString: String
): PairingRoutingDecision {
    val info = PairingInfo.parseFromUri(uriString) ?: return PairingRoutingDecision.InvalidUri
    return when (source) {
        PairingEntrySource.EXTERNAL_DEEP_LINK -> PairingRoutingDecision.RequireConfirmation(info)
        PairingEntrySource.IN_APP_QR_SCAN -> PairingRoutingDecision.PairImmediately(
            info = info,
            asAdditionalGateway = isPaired
        )
    }
}


internal class MainSessionViewModel(
    appContext: android.content.Context,
    configureImageLoader: Boolean = true,
    val prefs: PreferencesManager = PreferencesManager.shared(appContext),
    enableLiveActivity: Boolean = true
) : ViewModel() {
    val gatewayProfileStore: GatewayProfileStore = GatewayProfileStore.getOrCreate(appContext, prefs)
    val connectionManager: ConnectionManager = ConnectionManager(appContext).apply {
        startMonitoring(prefs)
    }
    val apiClient: ApiClient = ApiClient(appContext, prefs, connectionManager)
    val wsClient: StreamWebSocketClient = StreamWebSocketClient(prefs, connectionManager)
    val draftSyncManager: DraftSyncManager = DraftSyncManager(apiClient, prefs)
    val cacheManager: CacheManager = CacheManager.shared(appContext).apply {
        pruneRollingCaches(prefs.cacheRetentionDays, prefs.mediaCacheMaxMB)
    }
    val documentCacheManager: com.antigravity.mobile.data.service.DocumentCacheManager =
        com.antigravity.mobile.data.service.DocumentCacheManager(appContext).apply {
            pruneRollingCache(prefs.cacheRetentionDays)
        }
    val liveActivityManager: com.antigravity.mobile.data.service.LiveActivityNotificationManager?

    /** Activity-session scoped tablet two-pane detail stack & sidebar visibility (survives rotation). */
    val splitDetailStack = MutableStateFlow(SplitDetailStack.EMPTY)
    val splitSidebarVisible = MutableStateFlow(true)

    fun selectSplitRoot(destination: SplitChatDestination) {
        splitDetailStack.value = splitDetailStack.value.selectRoot(destination)
    }

    fun pushSplitDetail(destination: SplitChatDestination) {
        splitDetailStack.value = splitDetailStack.value.push(destination)
    }

    fun openSplitWithParent(parent: SplitChatDestination, child: SplitChatDestination) {
        splitDetailStack.value = splitDetailStack.value.openWithParent(parent, child)
    }

    fun popSplitInsideDetail() {
        splitDetailStack.value = splitDetailStack.value.popInsideDetail()
    }

    fun removeSplitCascade(cascadeId: String): Boolean {
        val beforeTop = splitDetailStack.value.top
        val updated = splitDetailStack.value.removeCascade(cascadeId)
        splitDetailStack.value = updated
        return beforeTop != null && beforeTop.matches(cascadeId)
    }

    fun promoteSplitCascade(oldDraftId: String, newCascadeId: String, newTitle: String? = null) {
        splitDetailStack.value = splitDetailStack.value.promoteCascadeId(oldDraftId, newCascadeId, newTitle)
    }

    fun replaceSplitStack(entries: List<SplitChatDestination>) {
        splitDetailStack.value = SplitDetailStack(entries)
    }

    fun clearSplitDetail() {
        splitDetailStack.value = SplitDetailStack.EMPTY
    }

    fun toggleSplitSidebar() {
        splitSidebarVisible.value = !splitSidebarVisible.value
    }

    fun setSplitSidebarVisible(visible: Boolean) {
        splitSidebarVisible.value = visible
    }

    init {
        gatewayProfileStore.attachRuntimeDependencies(
            cacheManager = cacheManager,
            documentCacheManager = documentCacheManager,
            connectionManager = connectionManager,
            apiClient = apiClient,
            wsClient = wsClient
        )
        // LiveActivityNotificationManager.getOrCreate syncs notification channels once on creation.
        liveActivityManager = if (enableLiveActivity) {
            com.antigravity.mobile.data.service.LiveActivityNotificationManager.getOrCreate(
                context = appContext,
                prefs = prefs,
                apiClient = apiClient
            )
        } else {
            null
        }

        if (configureImageLoader) {
            // Initialize Coil SVG and Gateway Auth Header interceptor once per Activity session
            // lazily on Coil's background thread (never on config change or Main Thread disk I/O).
            coil.Coil.setImageLoader(
                coil.ImageLoader.Builder(appContext)
                    .okHttpClient {
                        apiClient.okHttpClient.newBuilder()
                            .addInterceptor { chain ->
                                val request = chain.request()
                                val token = prefs.deviceToken
                                val path = request.url.encodedPath
                                val isGatewayPath = path.startsWith("/api/v1/files/raw") ||
                                    path.startsWith("/api/v1/files/zip-entry") ||
                                    path.startsWith("/api/v1/attachments/") ||
                                    path.startsWith("/static/")
                                val isTrustedGatewayOrigin = ApiClient.isConfiguredGatewayOrigin(request.url, prefs)
                                if (!token.isNullOrBlank() && isGatewayPath && isTrustedGatewayOrigin && request.header("Authorization") == null) {
                                    val newRequest = request.newBuilder()
                                        .header("Authorization", "Bearer $token")
                                        .header("x-device-token", token)
                                        .build()
                                    chain.proceed(newRequest)
                                } else {
                                    chain.proceed(request)
                                }
                            }
                            .addNetworkInterceptor { chain ->
                                val netReq = chain.request()
                                if (!ApiClient.isConfiguredGatewayOrigin(netReq.url, prefs) &&
                                    (netReq.header("Authorization") != null || netReq.header("x-device-token") != null)
                                ) {
                                    chain.proceed(
                                        netReq.newBuilder()
                                            .removeHeader("Authorization")
                                            .removeHeader("x-device-token")
                                            .build()
                                    )
                                } else {
                                    chain.proceed(netReq)
                                }
                            }
                            .build()
                    }
                    .respectCacheHeaders(false)
                    .memoryCache {
                        coil.memory.MemoryCache.Builder(appContext)
                            .maxSizePercent(0.20)
                            .build()
                    }
                    .diskCache {
                        coil.disk.DiskCache.Builder()
                            .directory(appContext.cacheDir.resolve("image_cache"))
                            .maxSizeBytes(100L * 1024L * 1024L)
                            .build()
                    }
                    .components {
                        add(coil.decode.SvgDecoder.Factory())
                    }
                    .build()
            )
        }
    }

    override fun onCleared() {
        wsClient.close()
        draftSyncManager.close()
        documentCacheManager.close()
        connectionManager.stopMonitoring()
        super.onCleared()
    }

    companion object {
        fun factory(
            appContext: android.content.Context,
            configureImageLoader: Boolean = true,
            prefs: PreferencesManager? = null,
            enableLiveActivity: Boolean = true
        ): ViewModelProvider.Factory = object : ViewModelProvider.Factory {
            @Suppress("UNCHECKED_CAST")
            override fun <T : ViewModel> create(modelClass: Class<T>): T {
                if (modelClass.isAssignableFrom(MainSessionViewModel::class.java)) {
                    val resolvedCtx = appContext.applicationContext ?: appContext
                    return MainSessionViewModel(
                        appContext = resolvedCtx,
                        configureImageLoader = configureImageLoader,
                        prefs = prefs ?: PreferencesManager.shared(resolvedCtx),
                        enableLiveActivity = enableLiveActivity
                    ) as T
                }
                throw IllegalArgumentException("Unknown ViewModel class: ${modelClass.name}")
            }
        }
    }
}

internal class MainViewModelFactory(
    private val session: MainSessionViewModel
) : ViewModelProvider.Factory {
    @Suppress("UNCHECKED_CAST")
    override fun <T : ViewModel> create(modelClass: Class<T>): T {
        return when {
            modelClass.isAssignableFrom(PairingViewModel::class.java) ->
                PairingViewModel(session.apiClient, session.prefs) as T
            modelClass.isAssignableFrom(ConversationListViewModel::class.java) ->
                ConversationListViewModel(
                    apiClient = session.apiClient,
                    prefs = session.prefs,
                    cacheManager = session.cacheManager,
                    liveActivityManager = session.liveActivityManager,
                    connectionManager = session.connectionManager,
                    draftSyncManager = session.draftSyncManager
                ) as T
            modelClass.isAssignableFrom(ChatViewModel::class.java) ->
                ChatViewModel(
                    apiClient = session.apiClient,
                    wsClient = session.wsClient,
                    prefs = session.prefs,
                    documentCacheManager = session.documentCacheManager,
                    liveActivityManager = session.liveActivityManager,
                    cacheManager = session.cacheManager,
                    draftSyncManager = session.draftSyncManager
                ) as T
            else -> throw IllegalArgumentException("Unknown ViewModel class: ${modelClass.name}")
        }
    }
}
