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

class MainActivity : ComponentActivity() {

    private lateinit var session: MainSessionViewModel
    private lateinit var prefs: PreferencesManager
    private lateinit var connectionManager: ConnectionManager
    private lateinit var apiClient: ApiClient
    private lateinit var wsClient: StreamWebSocketClient
    private lateinit var draftSyncManager: DraftSyncManager

    private lateinit var pairingViewModel: PairingViewModel
    private lateinit var conversationListViewModel: ConversationListViewModel
    private lateinit var chatViewModel: ChatViewModel
    private lateinit var liveActivityManager: com.antigravity.mobile.data.service.LiveActivityNotificationManager
    private lateinit var cacheManager: CacheManager
    private lateinit var gatewayProfileStore: GatewayProfileStore

    private lateinit var qrScanLauncher: ActivityResultLauncher<Intent>
    private lateinit var cameraPermissionLauncher: ActivityResultLauncher<String>
    private lateinit var notificationPermissionLauncher: ActivityResultLauncher<String>
    private var activeNavController: NavHostController? = null
    private var pendingCascadeId: String? = null
    private var pendingOpenQuota: Boolean = false
    private var pendingQuickAction: HomeScreenQuickAction? = null
    private val dismissModalsTriggerFlow = MutableStateFlow(0)
    private val openQuotaRequestedFlow = MutableStateFlow(false)
    private val openNewWorkspaceRequestedFlow = MutableStateFlow(false)
    private val pendingChatLaunchActionsFlow = MutableStateFlow<Map<String, HomeScreenQuickAction.ChatLaunchAction>>(emptyMap())
    private val showQuickActionUnpairedAlertFlow = MutableStateFlow(false)
    private val showAddGatewayManualSheetFlow = MutableStateFlow(false)
    private val openUnpairedManualSignalFlow = MutableStateFlow(0)
    private val pendingDeepLinkPairFlow = MutableStateFlow<PairingInfo?>(null)
    private val showSplitNewConvSheetFlow = MutableStateFlow(false)
    @Volatile
    private var isSplitLayoutActive: Boolean = false

    override fun onCreate(savedInstanceState: Bundle?) {
        com.antigravity.mobile.ui.util.L10n.init(applicationContext)
        com.antigravity.mobile.data.service.DiagnosticLogStore.installCrashHandler(applicationContext)
        enableEdgeToEdge()
        super.onCreate(savedInstanceState)

        // Initialize Services
        prefs = PreferencesManager.shared(applicationContext)
        // Register and keep Android Home Screen App Shortcuts in sync with system language & GMS capability.
        HomeScreenQuickAction.syncDynamicShortcutsAsync(applicationContext)
        if (BuildConfig.DEBUG) {
            if (intent?.getBooleanExtra("chaos_strict_mode", false) == true) {
                android.os.StrictMode.setThreadPolicy(
                    android.os.StrictMode.ThreadPolicy.Builder()
                        .detectDiskReads()
                        .detectDiskWrites()
                        .detectNetwork()
                        .penaltyLog()
                        .build()
                )
                android.os.StrictMode.setVmPolicy(
                    android.os.StrictMode.VmPolicy.Builder()
                        .detectLeakedSqlLiteObjects()
                        .detectLeakedClosableObjects()
                        .detectLeakedRegistrationObjects()
                        .detectActivityLeaks()
                        .penaltyLog()
                        .build()
                )
            }
            if (savedInstanceState == null && intent?.getBooleanExtra("chaos_reset", false) == true) {
                intent?.removeExtra("chaos_reset")
                prefs.clear()
                DemoGateway.isEnabled = false
            }
        }
        DemoGateway.isEnabled = prefs.isDemoMode
        if (savedInstanceState == null && prefs.isDemoMode) {
            DemoGateway.reset()
        }

        // Manage Activity-session services and ViewModels via ViewModelProvider so they survive
        // configuration changes cleanly and run onCleared() (closing WS scopes, DraftSyncManager,
        // ConversationEventsClient, and removing ConnectionManager route listeners) when finishing.
        session = ViewModelProvider(
            this,
            MainSessionViewModel.factory(applicationContext)
        )[MainSessionViewModel::class.java]
        gatewayProfileStore = session.gatewayProfileStore
        connectionManager = session.connectionManager
        apiClient = session.apiClient
        wsClient = session.wsClient
        draftSyncManager = session.draftSyncManager
        cacheManager = session.cacheManager
        liveActivityManager = requireNotNull(session.liveActivityManager)

        val vmFactory = MainViewModelFactory(session)
        val viewModelProvider = ViewModelProvider(this, vmFactory)
        pairingViewModel = viewModelProvider[PairingViewModel::class.java]
        conversationListViewModel = viewModelProvider[ConversationListViewModel::class.java]
        chatViewModel = viewModelProvider[ChatViewModel::class.java]

        pairingViewModel.setPreheatAction {
            conversationListViewModel.loadInitialData()
        }
        chatViewModel.onConversationUpdated = { item ->
            conversationListViewModel.upsertConversation(item)
        }
        chatViewModel.onConversationDeleted = { cid ->
            conversationListViewModel.removeConversationLocally(cid)
            if (session.removeSplitCascade(cid) && session.splitDetailStack.value.isEmpty) {
                chatViewModel.detachActiveStreamForRouteExit(cid)
            }
        }
        conversationListViewModel.onConversationDeletedFromList = { cid ->
            if (session.removeSplitCascade(cid) && session.splitDetailStack.value.isEmpty) {
                chatViewModel.detachActiveStreamForRouteExit(cid)
            }
        }
        liveActivityManager.onBackgroundTaskEnded = { cid, _ ->
            lifecycleScope.launch(Dispatchers.Main) {
                if (chatViewModel.uiState.value.cascadeId == cid) {
                    chatViewModel.refresh()
                }
            }
        }

        // Register custom QR Scanner (supports live camera, gallery photo QR decode, and manual jump)
        qrScanLauncher = registerForActivityResult(ActivityResultContracts.StartActivityForResult()) { activityResult ->
            if (activityResult.resultCode == PairingQrCaptureActivity.RESULT_OPEN_MANUAL_INPUT) {
                openManualPairingFallback()
                return@registerForActivityResult
            }
            val scannedContent = if (activityResult.resultCode == RESULT_OK) {
                activityResult.data?.getStringExtra(Intents.Scan.RESULT)
            } else {
                null
            }
            if (scannedContent != null) {
                when (val decision = resolvePairingRouting(PairingEntrySource.IN_APP_QR_SCAN, prefs.isPaired(), scannedContent)) {
                    is PairingRoutingDecision.PairImmediately -> {
                        if (decision.asAdditionalGateway) {
                            pairAdditionalGateway(decision.info)
                        } else {
                            pairingViewModel.pairWithInfo(decision.info)
                        }
                    }
                    is PairingRoutingDecision.RequireConfirmation -> {
                        dismissAllModals()
                        pendingDeepLinkPairFlow.value = decision.info
                    }
                    PairingRoutingDecision.InvalidUri -> {
                        if (prefs.isPaired()) {
                            Toast.makeText(this, "无法识别配对链接，请扫描正确的 agy://pair 二维码".loc, Toast.LENGTH_LONG).show()
                        } else {
                            pairingViewModel.pairWithUri(scannedContent)
                        }
                    }
                }
            } else {
                Toast.makeText(this, "已取消扫码".loc, Toast.LENGTH_SHORT).show()
            }
        }

        // Camera permission gate: fall back directly to manual/paste pairing when denied or restricted.
        cameraPermissionLauncher = registerForActivityResult(
            ActivityResultContracts.RequestPermission()
        ) { isGranted ->
            if (isGranted) {
                launchScanner()
            } else {
                openManualPairingFallback()
            }
        }

        // Observe atomic multi-gateway switches triggered by Hero picker, adding a host, or unpairing one host.
        lifecycleScope.launch {
            GatewaySwitcher.switchEvents.collect { event ->
                if (!event.preserveNavigation) {
                    dismissAllModals()
                    session.clearSplitDetail()
                    val nav = activeNavController
                    if (nav?.currentDestination?.route?.startsWith("chat/") == true) {
                        nav.popBackStack("conversations", false)
                    }
                    wsClient.disconnect(intentional = true)
                    draftSyncManager.resetForGatewaySwitch()
                    chatViewModel.resetSession()
                    conversationListViewModel.resetForGatewaySwitch()
                }
            }
        }

        // Register Notification Permission Launcher
        notificationPermissionLauncher = registerForActivityResult(
            ActivityResultContracts.RequestPermission()
        ) { isGranted ->
            if (isGranted) {
                FcmTokenManager.refreshAndSyncIfPaired(applicationContext, prefs, apiClient, force = true)
            } else {
                Log.d("MainActivity", "POST_NOTIFICATIONS permission not granted by user")
            }
        }
        checkNotificationPermission()

        // Keep localized Android notification channel titles aligned with current system locale
        // whenever Activity is created or recreated after a system language change.
        lifecycleScope.launch(Dispatchers.IO) {
            com.antigravity.mobile.data.service.NotificationChannelManager.syncSoundChannels(applicationContext, prefs)
        }

        // Actively fetch (if GMS + Firebase configured) and re-sync FCM token & device language
        // across all paired gateways on launch so remote pushes and locale switches work seamlessly.
        FcmTokenManager.refreshAndSyncIfPaired(applicationContext, prefs, apiClient)

        // Handle DeepLink if opened from URL (skip on configuration-change recreation so links don't replay)
        if (savedInstanceState == null) {
            handleDeepLink(intent)
        }

        if (BuildConfig.DEBUG && savedInstanceState == null) {
            val chaosUrl = intent?.getStringExtra("chaos_pair_url")?.trim()
            if (!chaosUrl.isNullOrEmpty()) {
                val chaosCode = intent?.getStringExtra("chaos_pair_code")?.trim()
                    ?.takeIf { it.isNotEmpty() } ?: "CHAOS-000000"
                intent?.removeExtra("chaos_pair_url")
                intent?.removeExtra("chaos_pair_code")
                val chaosInfo = PairingInfo.fromManualInput(
                    rawHost = chaosUrl,
                    rawPort = 58999,
                    rawCode = chaosCode,
                    ssl = chaosUrl.lowercase().startsWith("https://")
                )
                pairingViewModel.pairWithInfo(chaosInfo)
            }
            handleDebugLiveUpdateDemoIntent(intent)
        }

        // Files shared from other apps; skipped on recreation so the same intent is not staged twice.
        if (savedInstanceState == null) {
            lifecycleScope.launch(Dispatchers.IO) {
                ShareInbox.cleanupStale(applicationContext)
            }
            handleShareIntent(intent)
        }

        setContent {
            val themeMode by prefs.themeModeFlow.collectAsState()
            val localeTags = androidx.compose.ui.platform.LocalConfiguration.current.locales.toLanguageTags()
            val currentLangPref by L10n.currentLangFlow.collectAsState()
            val appLang = remember(localeTags, currentLangPref) { L10n.currentLang }
            val layoutDirection = if (L10n.isRtl(appLang)) LayoutDirection.Rtl else LayoutDirection.Ltr
            CompositionLocalProvider(LocalLayoutDirection provides layoutDirection) {
            AntigravityTheme(themeMode = themeMode) {
                val navController = rememberNavController()
                activeNavController = navController
                val dismissModalsTrigger by dismissModalsTriggerFlow.collectAsState()
                val openQuotaRequested by openQuotaRequestedFlow.collectAsState()
                val openNewWorkspaceRequested by openNewWorkspaceRequestedFlow.collectAsState()
                val pendingChatLaunchActions by pendingChatLaunchActionsFlow.collectAsState()
                val showQuickActionUnpairedAlert by showQuickActionUnpairedAlertFlow.collectAsState()
                val showAddGatewayManualSheet by showAddGatewayManualSheetFlow.collectAsState()
                val openUnpairedManualSignal by openUnpairedManualSignalFlow.collectAsState()
                val pendingDeepLinkPair by pendingDeepLinkPairFlow.collectAsState()
                val showSplitNewConvSheet by showSplitNewConvSheetFlow.collectAsState()
                val tabletSplitLayoutEnabled by prefs.tabletSplitLayoutEnabledFlow.collectAsState()
                val splitDetailStack by session.splitDetailStack.collectAsState()
                val isSplitSidebarVisible by session.splitSidebarVisible.collectAsState()

                LaunchedEffect(navController) {
                    pendingCascadeId?.let { cid ->
                        pendingCascadeId = null
                        navigateToCascade(cid)
                    }
                    if (pendingOpenQuota) {
                        pendingOpenQuota = false
                        navigateToQuota()
                    }
                    pendingQuickAction?.let { action ->
                        pendingQuickAction = null
                        handleQuickAction(action)
                    }
                }

                // Keep startDestination stable across theme/language recompositions; explicit
                // navController.navigate(...) handles pairing/unpairing transitions.
                val startDestination = remember { if (prefs.isPaired()) "conversations" else "pair" }
                var chatQuotaSheetTab by remember { mutableStateOf<Int?>(null) }
                var showChatWorkspaceSwitcher by remember { mutableStateOf(false) }
                var showGlobalSettingsSheet by remember { mutableStateOf(false) }
                var globalSettingsOpenHostUpdates by remember { mutableStateOf(false) }
                var globalSettingsHostUpdatesProfileId by remember { mutableStateOf<String?>(null) }
                val openGlobalSettings: (Boolean, String?) -> Unit = { openHostUpdates, profileId ->
                    globalSettingsOpenHostUpdates = openHostUpdates
                    globalSettingsHostUpdatesProfileId = profileId
                    showGlobalSettingsSheet = true
                }
                LaunchedEffect(dismissModalsTrigger) {
                    if (dismissModalsTrigger > 0) {
                        chatQuotaSheetTab = null
                        showChatWorkspaceSwitcher = false
                        showGlobalSettingsSheet = false
                        globalSettingsOpenHostUpdates = false
                        globalSettingsHostUpdatesProfileId = null
                        showSplitNewConvSheetFlow.value = false
                    }
                }
                var suppressRootBackAfterChatPop by remember { mutableStateOf(false) }
                LaunchedEffect(suppressRootBackAfterChatPop) {
                    if (suppressRootBackAfterChatPop) {
                        kotlinx.coroutines.delay(550L)
                        suppressRootBackAfterChatPop = false
                    }
                }

                BoxWithConstraints(Modifier.fillMaxSize()) {
                val windowWidthDp = maxWidth.value.toInt()
                val windowHeightDp = maxHeight.value.toInt()
                val usesSplitLayout = TabletSplitLayoutConfig.shouldUseSplitLayout(
                    windowWidthDp = windowWidthDp,
                    windowHeightDp = windowHeightDp,
                    enabled = tabletSplitLayoutEnabled
                )
                SideEffect {
                    isSplitLayoutActive = usesSplitLayout
                }
                val splitSidebarListState = rememberLazyListState()

                // Seamlessly preserve the active conversation & subagent stack across wide <-> compact
                // transitions (tablet rotation, foldable posture change, or toggling the split setting).
                LaunchedEffect(usesSplitLayout) {
                    if (usesSplitLayout) {
                        val prevDest = extractNavChatDestination(navController.previousBackStackEntry)
                        val currDest = extractNavChatDestination(navController.currentBackStackEntry)
                        val migrated = listOfNotNull(prevDest, currDest)
                            .distinctBy { it.cascadeId }
                            .let { list ->
                                val liveCid = chatViewModel.uiState.value.cascadeId
                                val liveTitle = chatViewModel.uiState.value.title
                                if (list.isNotEmpty() &&
                                    liveCid.isNotBlank() &&
                                    !liveCid.startsWith("local_draft_") &&
                                    list.last().cascadeId.startsWith("local_draft_")
                                ) {
                                    list.dropLast(1) + list.last().copy(
                                        cascadeId = liveCid,
                                        promotedCascadeId = null,
                                        isNew = false,
                                        title = liveTitle.ifBlank { list.last().title }
                                    )
                                } else {
                                    list
                                }
                            }
                        if (migrated.isNotEmpty()) {
                            session.replaceSplitStack(migrated)
                            navController.popBackStack("conversations", false)
                        }
                    } else {
                        val stackEntries = session.splitDetailStack.value.entries
                        if (stackEntries.isNotEmpty() && navController.currentDestination?.route == "conversations") {
                            session.clearSplitDetail()
                            stackEntries.forEach { entry ->
                                navController.navigate(
                                    buildChatRoute(
                                        cascadeId = entry.effectiveCascadeId,
                                        title = entry.title,
                                        isNew = entry.isNew,
                                        isUnread = entry.isUnread,
                                        statusName = entry.status.name
                                    )
                                )
                            }
                        }
                    }
                }

                NavHost(
                    navController = navController,
                    startDestination = startDestination,
                    enterTransition = {
                        slideIntoContainer(
                            AnimatedContentTransitionScope.SlideDirection.Start,
                            animationSpec = spring(
                                dampingRatio = 0.82f,
                                stiffness = Spring.StiffnessMediumLow
                            )
                        )
                    },
                    exitTransition = {
                        slideOutOfContainer(
                            AnimatedContentTransitionScope.SlideDirection.Start,
                            animationSpec = spring(
                                dampingRatio = 0.82f,
                                stiffness = Spring.StiffnessMediumLow
                            )
                        )
                    },
                    popEnterTransition = {
                        slideIntoContainer(
                            AnimatedContentTransitionScope.SlideDirection.End,
                            animationSpec = spring(
                                dampingRatio = 0.82f,
                                stiffness = Spring.StiffnessMediumLow
                            )
                        )
                    },
                    popExitTransition = {
                        slideOutOfContainer(
                            AnimatedContentTransitionScope.SlideDirection.End,
                            animationSpec = spring(
                                dampingRatio = 0.82f,
                                stiffness = Spring.StiffnessMediumLow
                            )
                        )
                    }
                ) {
                    composable("pair") {
                        androidx.compose.runtime.key(appLang) {
                        PairingScreen(
                            viewModel = pairingViewModel,
                            onLaunchScanner = { launchScannerOrFallback() },
                            onDemoTapped = {
                                prefs.enterDemoMode()
                                conversationListViewModel.onDemoModeEntered()
                                navController.navigate("conversations") {
                                    popUpTo("pair") { inclusive = true }
                                }
                            },
                            openManualInputSignal = openUnpairedManualSignal,
                            onPairedSuccess = {
                                showQuickActionUnpairedAlertFlow.value = false
                                draftSyncManager.resetForGatewaySwitch()
                                draftSyncManager.pullAllOrIncremental(forceFull = true)
                                AppReviewManager.recordActiveDayIfEligible(this@MainActivity, prefs)
                                conversationListViewModel.startAutoRefresh()
                                navController.navigate("conversations") {
                                    popUpTo("pair") { inclusive = true }
                                }
                            }
                        )
                        }
                    }

                    composable("conversations") {
                        androidx.activity.compose.BackHandler(enabled = suppressRootBackAfterChatPop) {
                            // Swallow accidental duplicate Back presses while ChatScreen's popExitTransition settles.
                        }
                        androidx.compose.runtime.key(appLang) {
                        val handleSelectFromList: (String, String, Boolean, Boolean, ConversationStatus, String?) -> Unit =
                            { cascadeId, title, isNew, isUnread, status, lastModifiedTime ->
                                if (usesSplitLayout) {
                                    openSplitRootConversation(
                                        cascadeId = cascadeId,
                                        title = title,
                                        isNew = isNew,
                                        isUnread = isUnread,
                                        status = status,
                                        lastModifiedTime = lastModifiedTime
                                    )
                                } else {
                                    conversationListViewModel.clearReturnedConversation()
                                    conversationListViewModel.notifySessionFocus(cascadeId)
                                    val wsName = conversationListViewModel.getWorkspaceName(cascadeId)
                                    val draftProject = conversationListViewModel.getDraftProject(cascadeId)
                                    val convScheduled = conversationListViewModel.getConversation(cascadeId)?.isScheduledTask == true
                                    chatViewModel.prepareSession(
                                        cascadeId = cascadeId,
                                        initialTitle = title,
                                        isNewConversation = isNew,
                                        workspaceName = wsName,
                                        isUnread = isUnread,
                                        conversationStatus = status,
                                        draftProject = draftProject,
                                        lastModifiedTime = lastModifiedTime,
                                        isScheduledTask = convScheduled
                                    )
                                    conversationListViewModel.markConversationAsRead(cascadeId)
                                    navController.navigate(
                                        buildChatRoute(
                                            cascadeId = cascadeId,
                                            title = title,
                                            isNew = isNew,
                                            isUnread = isUnread,
                                            statusName = status.name
                                        )
                                    )
                                }
                            }
                        val handleUnpairFromList: () -> Unit = {
                            session.clearSplitDetail()
                            session.setSplitSidebarVisible(true)
                            wsClient.disconnect(intentional = true)
                            pairingViewModel.resetState()
                            conversationListViewModel.unpairActiveGateway {
                                navController.navigate("pair") {
                                    popUpTo(0) { inclusive = true }
                                }
                            }
                        }
                        val handleSelectSideQuestion: (String, String, String, String?) -> Unit =
                            { parentId, sideId, sideTitle, lastModifiedTime ->
                                conversationListViewModel.clearReturnedConversation()
                                val parentConv = conversationListViewModel.getConversation(parentId)
                                val parentTitle = parentConv?.displayTitle ?: "会话详情".loc
                                val parentStatus = parentConv?.status ?: ConversationStatus.IDLE
                                val wsName = (conversationListViewModel.getWorkspaceName(sideId) ?: "")
                                    .ifBlank { parentConv?.workspaceName ?: "" }
                                val sideConv = conversationListViewModel.getConversation(sideId)
                                val sideStatus = sideConv?.status ?: ConversationStatus.UNKNOWN

                                if (usesSplitLayout) {
                                    val currentTop = session.splitDetailStack.value.top
                                    if (currentTop != null && !currentTop.matches(sideId)) {
                                        chatViewModel.handleBack(currentTop.effectiveCascadeId, chatViewModel.inputText.value)
                                        conversationListViewModel.reloadFromCacheAsync()
                                    }
                                    conversationListViewModel.notifySessionFocus(sideId)
                                    chatViewModel.prepareSession(
                                        cascadeId = sideId,
                                        initialTitle = sideTitle,
                                        isNewConversation = false,
                                        workspaceName = wsName,
                                        isUnread = sideConv?.isUnread ?: false,
                                        conversationStatus = sideStatus,
                                        draftProject = null,
                                        lastModifiedTime = lastModifiedTime
                                    )
                                    conversationListViewModel.markConversationAsRead(sideId)
                                    session.openSplitWithParent(
                                        parent = SplitChatDestination(
                                            cascadeId = parentId,
                                            title = parentTitle,
                                            isNew = false,
                                            isUnread = false,
                                            status = parentStatus
                                        ),
                                        child = SplitChatDestination(
                                            cascadeId = sideId,
                                            title = sideTitle,
                                            isNew = false,
                                            isUnread = sideConv?.isUnread ?: false,
                                            status = sideStatus
                                        )
                                    )
                                } else {
                                    navController.navigate(
                                        buildChatRoute(
                                            cascadeId = parentId,
                                            title = parentTitle,
                                            isNew = false,
                                            isUnread = false,
                                            statusName = parentStatus.name
                                        )
                                    )

                                    conversationListViewModel.notifySessionFocus(sideId)
                                    chatViewModel.prepareSession(
                                        cascadeId = sideId,
                                        initialTitle = sideTitle,
                                        isNewConversation = false,
                                        workspaceName = wsName,
                                        isUnread = sideConv?.isUnread ?: false,
                                        conversationStatus = sideStatus,
                                        draftProject = null,
                                        lastModifiedTime = lastModifiedTime
                                    )
                                    conversationListViewModel.markConversationAsRead(sideId)
                                    navController.navigate(
                                        buildChatRoute(
                                            cascadeId = sideId,
                                            title = sideTitle,
                                            isNew = false,
                                            isUnread = false,
                                            statusName = sideStatus.name
                                        )
                                    )
                                }
                            }

                        if (!usesSplitLayout) {
                            ConversationListScreen(
                                viewModel = conversationListViewModel,
                                onSelectConversation = handleSelectFromList,
                                onNavigateToPair = handleUnpairFromList,
                                onAddGateway = { launchScannerOrFallback() },
                                dismissModalsTrigger = dismissModalsTrigger,
                                openQuotaRequested = openQuotaRequested,
                                onConsumeOpenQuota = { openQuotaRequestedFlow.value = false },
                                openNewWorkspaceRequested = openNewWorkspaceRequested,
                                onConsumeOpenNewWorkspace = { openNewWorkspaceRequestedFlow.value = false },
                                onSelectSideQuestionFromSearch = handleSelectSideQuestion,
                                externalListState = splitSidebarListState,
                                onOpenSettingsExternal = openGlobalSettings
                            )
                        } else {
                            val sidebarWidthDp = TabletSplitLayoutConfig.computeSidebarWidthDp(windowWidthDp)
                            val splitColors = AntigravityTheme.colors
                            val selectedSidebarId = splitDetailStack.top?.effectiveCascadeId
                                ?.takeIf { conversationListViewModel.getConversation(it) != null }
                                ?: splitDetailStack.root?.effectiveCascadeId

                            Row(
                                modifier = Modifier
                                    .fillMaxSize()
                                    .background(splitColors.background)
                            ) {
                                AnimatedVisibility(
                                    visible = isSplitSidebarVisible,
                                    enter = expandHorizontally(expandFrom = Alignment.Start) + fadeIn(),
                                    exit = shrinkHorizontally(shrinkTowards = Alignment.Start) + fadeOut()
                                ) {
                                    Row(modifier = Modifier.fillMaxHeight()) {
                                        Box(
                                            modifier = Modifier
                                                .width(sidebarWidthDp.dp)
                                                .fillMaxHeight()
                                        ) {
                                            ConversationListScreen(
                                                viewModel = conversationListViewModel,
                                                onSelectConversation = handleSelectFromList,
                                                onNavigateToPair = handleUnpairFromList,
                                                onAddGateway = { launchScannerOrFallback() },
                                                dismissModalsTrigger = dismissModalsTrigger,
                                                openQuotaRequested = openQuotaRequested,
                                                onConsumeOpenQuota = { openQuotaRequestedFlow.value = false },
                                                openNewWorkspaceRequested = openNewWorkspaceRequested,
                                                onConsumeOpenNewWorkspace = { openNewWorkspaceRequestedFlow.value = false },
                                                onSelectSideQuestionFromSearch = handleSelectSideQuestion,
                                                isInSplitLayout = true,
                                                selectedConversationId = selectedSidebarId,
                                                externalListState = splitSidebarListState,
                                                onOpenSettingsExternal = openGlobalSettings
                                            )
                                        }
                                        VerticalDivider(
                                            modifier = Modifier.fillMaxHeight(),
                                            thickness = 0.6.dp,
                                            color = splitColors.separator
                                        )
                                    }
                                }

                                Box(
                                    modifier = Modifier
                                        .weight(1f)
                                        .fillMaxHeight()
                                ) {
                                    val activeDetail = splitDetailStack.top
                                    if (activeDetail == null) {
                                        SplitDetailEmptyState(
                                            isSidebarVisible = isSplitSidebarVisible,
                                            onToggleSidebar = { session.toggleSplitSidebar() },
                                            onNewConversation = {
                                                conversationListViewModel.loadProjects()
                                                showSplitNewConvSheetFlow.value = true
                                            }
                                        )
                                    } else {
                                        key(activeDetail.cascadeId) {
                                            ChatScreen(
                                                cascadeId = activeDetail.cascadeId,
                                                initialTitle = activeDetail.title,
                                                isNewConversation = activeDetail.isNew,
                                                isUnreadOnEntry = activeDetail.isUnread,
                                                initialStatus = activeDetail.status,
                                                initialPromotedCascadeId = activeDetail.promotedCascadeId,
                                                viewModel = chatViewModel,
                                                isSplitDetail = !splitDetailStack.canPopInsideDetail,
                                                isSidebarVisible = isSplitSidebarVisible,
                                                onToggleSidebar = { session.toggleSplitSidebar() },
                                                onCascadeIdPromoted = { oldId, newId, newTitle ->
                                                    session.promoteSplitCascade(oldId, newId, newTitle)
                                                },
                                                onNavigateBack = {
                                                    if (session.splitDetailStack.value.canPopInsideDetail) {
                                                        session.popSplitInsideDetail()
                                                        conversationListViewModel.reloadFromCacheAsync()
                                                    }
                                                },
                                                onOpenSubagent = { sub ->
                                                    val cleanId = sub.conversationId.trim()
                                                    if (cleanId.isNotEmpty()) {
                                                        val subTitle = sub.displayName.ifBlank { "会话详情".loc }
                                                        val subStatus = if (sub.isRunning) ConversationStatus.RUNNING else ConversationStatus.IDLE
                                                        session.pushSplitDetail(
                                                            SplitChatDestination(
                                                                cascadeId = cleanId,
                                                                title = subTitle,
                                                                isNew = false,
                                                                isUnread = false,
                                                                status = subStatus
                                                            )
                                                        )
                                                    }
                                                },
                                                onOpenConversation = { targetId, targetTitle ->
                                                    val cleanId = targetId.trim()
                                                    if (cleanId.isNotEmpty() && !activeDetail.matches(cleanId)) {
                                                        val existing = conversationListViewModel.getConversation(cleanId)
                                                        val resolvedTitle = targetTitle.ifBlank { existing?.displayTitle ?: "会话详情".loc }
                                                        val resolvedWs = existing?.workspaceName ?: chatViewModel.uiState.value.workspaceName
                                                        val resolvedStatus = existing?.status ?: ConversationStatus.IDLE
                                                        chatViewModel.prepareSession(
                                                            cascadeId = cleanId,
                                                            initialTitle = resolvedTitle,
                                                            isNewConversation = false,
                                                            workspaceName = resolvedWs,
                                                            isUnread = false,
                                                            conversationStatus = resolvedStatus,
                                                            draftProject = null,
                                                            lastModifiedTime = existing?.lastModifiedTime,
                                                            isScheduledTask = existing?.isScheduledTask == true
                                                        )
                                                        if (conversationListViewModel.isConversationDeleted(activeDetail.effectiveCascadeId)) {
                                                            session.removeSplitCascade(activeDetail.effectiveCascadeId)
                                                        }
                                                        session.pushSplitDetail(
                                                            SplitChatDestination(
                                                                cascadeId = cleanId,
                                                                title = resolvedTitle,
                                                                isNew = false,
                                                                isUnread = false,
                                                                status = resolvedStatus
                                                            )
                                                        )
                                                    }
                                                },
                                                onStartNewSession = {
                                                    val currentWs = chatViewModel.uiState.value.workspaceName
                                                    val project = conversationListViewModel.projects.value.firstOrNull {
                                                        !it.isPureChat && (it.name == currentWs || it.displayName == currentWs)
                                                    } ?: com.antigravity.mobile.data.model.ProjectItem.PURE_CHAT
                                                    val draft = conversationListViewModel.createLocalDraftSession(project)
                                                    val draftTitle = if (project.isPureChat) "新对话".loc else project.displayName
                                                    openSplitRootConversation(
                                                        cascadeId = draft.id,
                                                        title = draftTitle,
                                                        isNew = true,
                                                        isUnread = false,
                                                        status = ConversationStatus.IDLE,
                                                        lastModifiedTime = null
                                                    )
                                                },
                                                onCreateAutomationWithPrompt = {
                                                    val automationCmd = com.antigravity.mobile.data.model.SlashCommandOption(
                                                        name = "automation",
                                                        title = "automation",
                                                        description = "交互式创建定时自动化任务".loc,
                                                        icon = "schedule",
                                                        kind = "skill"
                                                    )
                                                    val draft = conversationListViewModel.createLocalDraftSession(
                                                        project = com.antigravity.mobile.data.model.ProjectItem.PURE_CHAT,
                                                        draftText = "引导我创建一个定时自动化任务".loc,
                                                        draftSlashCommands = listOf(automationCmd)
                                                    )
                                                    openSplitRootConversation(
                                                        cascadeId = draft.id,
                                                        title = "新对话".loc,
                                                        isNew = true,
                                                        isUnread = false,
                                                        status = ConversationStatus.IDLE,
                                                        lastModifiedTime = null
                                                    )
                                                },
                                                onOpenAccountQuota = { tab ->
                                                    chatQuotaSheetTab = tab
                                                    conversationListViewModel.loadQuotas()
                                                    if (tab == 1) {
                                                        conversationListViewModel.loadTokenHistory(false)
                                                    }
                                                },
                                                onSwitchDraftWorkspace = {
                                                    showChatWorkspaceSwitcher = true
                                                    conversationListViewModel.loadProjects()
                                                },
                                                onOpenSettings = {
                                                    openGlobalSettings(false, null)
                                                },
                                                onPrefetchTokenHistory = {
                                                    conversationListViewModel.loadTokenHistory(false)
                                                },
                                                dismissModalsTrigger = dismissModalsTrigger,
                                                initialLaunchAction = pendingChatLaunchActions[activeDetail.cascadeId]
                                                    ?: pendingChatLaunchActions[activeDetail.effectiveCascadeId],
                                                onConsumeInitialLaunchAction = {
                                                    val keysToDrop = listOf(activeDetail.cascadeId, activeDetail.effectiveCascadeId)
                                                        .filter { pendingChatLaunchActionsFlow.value.containsKey(it) }
                                                    if (keysToDrop.isNotEmpty()) {
                                                        pendingChatLaunchActionsFlow.value = pendingChatLaunchActionsFlow.value - keysToDrop.toSet()
                                                    }
                                                }
                                            )
                                        }
                                    }
                                }
                            }
                        }
                        }
                    }

                    composable(
                        route = "chat/{cascadeId}/{title}?isNew={isNew}&isUnread={isUnread}&status={status}",
                        arguments = listOf(
                            navArgument("cascadeId") { type = NavType.StringType },
                            navArgument("title") {
                                type = NavType.StringType
                                nullable = true
                                defaultValue = ""
                            },
                            navArgument("isNew") {
                                type = NavType.BoolType
                                defaultValue = false
                            },
                            navArgument("isUnread") {
                                type = NavType.BoolType
                                defaultValue = false
                            },
                            navArgument("status") {
                                type = NavType.StringType
                                defaultValue = ""
                            }
                        )
                    ) { backStackEntry ->
                        val cascadeId = backStackEntry.arguments?.getString("cascadeId") ?: ""
                        // Navigation Compose already percent-decodes path arguments via Uri.decode();
                        // do not run a second URLDecoder.decode() which crashes on literal '%' or corrupts '+'.
                        val title = backStackEntry.arguments?.getString("title") ?: ""
                        val isNew = backStackEntry.arguments?.getBoolean("isNew") ?: false
                        val isUnread = backStackEntry.arguments?.getBoolean("isUnread") ?: false
                        val statusRaw = backStackEntry.arguments?.getString("status") ?: ""
                        val status = try {
                            if (statusRaw.isNotBlank()) com.antigravity.mobile.data.model.ConversationStatus.valueOf(statusRaw) else null
                        } catch (_: Exception) { null }

                        androidx.compose.runtime.key(appLang) {
                        ChatScreen(
                            cascadeId = cascadeId,
                            initialTitle = title,
                            isNewConversation = isNew,
                            isUnreadOnEntry = isUnread,
                            initialStatus = status,
                            viewModel = chatViewModel,
                            onNavigateBack = {
                                if (navController.currentDestination?.route?.startsWith("chat/") == true) {
                                    if (navController.previousBackStackEntry?.destination?.route == "conversations") {
                                        val exitedId = chatViewModel.uiState.value.cascadeId.ifBlank { cascadeId }
                                        conversationListViewModel.markReturnedFromConversation(exitedId)
                                    }
                                    suppressRootBackAfterChatPop = true
                                    navController.popBackStack()
                                }
                                conversationListViewModel.reloadFromCacheAsync()
                            },
                            onOpenSubagent = { sub ->
                                val cleanId = sub.conversationId.trim()
                                if (cleanId.isNotEmpty()) {
                                    val subTitle = sub.displayName.ifBlank { "会话详情".loc }
                                    val subStatus = if (sub.isRunning) "RUNNING" else "IDLE"
                                    navController.navigate(
                                        buildChatRoute(
                                            cascadeId = cleanId,
                                            title = subTitle,
                                            isNew = false,
                                            isUnread = false,
                                            statusName = subStatus
                                        )
                                    )
                                }
                            },
                            onOpenConversation = { targetId, targetTitle ->
                                val cleanId = targetId.trim()
                                if (cleanId.isNotEmpty() && cleanId != cascadeId) {
                                    val prevId = navController.previousBackStackEntry?.arguments?.getString("cascadeId")
                                    if (prevId == cleanId) {
                                        navController.popBackStack()
                                    } else {
                                        val existing = conversationListViewModel.getConversation(cleanId)
                                        val resolvedTitle = targetTitle.ifBlank { existing?.displayTitle ?: "会话详情".loc }
                                        val resolvedWs = existing?.workspaceName ?: chatViewModel.uiState.value.workspaceName
                                        val resolvedStatus = existing?.status ?: ConversationStatus.IDLE
                                        chatViewModel.prepareSession(
                                            cascadeId = cleanId,
                                            initialTitle = resolvedTitle,
                                            isNewConversation = false,
                                            workspaceName = resolvedWs,
                                            isUnread = false,
                                            conversationStatus = resolvedStatus,
                                            draftProject = null,
                                            lastModifiedTime = existing?.lastModifiedTime,
                                            isScheduledTask = existing?.isScheduledTask == true
                                        )
                                        if (conversationListViewModel.isConversationDeleted(cascadeId)) {
                                            navController.popBackStack()
                                        }
                                        navController.navigate(
                                            buildChatRoute(
                                                cascadeId = cleanId,
                                                title = resolvedTitle,
                                                isNew = false,
                                                isUnread = false,
                                                statusName = resolvedStatus.name
                                            )
                                        )
                                    }
                                }
                            },
                            onStartNewSession = {
                                val currentWs = chatViewModel.uiState.value.workspaceName
                                val project = conversationListViewModel.projects.value.firstOrNull {
                                    !it.isPureChat && (it.name == currentWs || it.displayName == currentWs)
                                } ?: com.antigravity.mobile.data.model.ProjectItem.PURE_CHAT
                                val draft = conversationListViewModel.createLocalDraftSession(project)
                                val draftTitle = if (project.isPureChat) "新对话".loc else project.displayName
                                chatViewModel.prepareSession(
                                    cascadeId = draft.id,
                                    initialTitle = draftTitle,
                                    isNewConversation = true,
                                    workspaceName = if (project.isPureChat) "Chat" else project.name,
                                    isUnread = false,
                                    conversationStatus = ConversationStatus.IDLE,
                                    draftProject = project,
                                    lastModifiedTime = null
                                )
                                navController.navigate(
                                    buildChatRoute(
                                        cascadeId = draft.id,
                                        title = draftTitle,
                                        isNew = true,
                                        isUnread = false,
                                        statusName = "IDLE"
                                    )
                                ) {
                                    popUpTo("conversations")
                                }
                            },
                            onCreateAutomationWithPrompt = {
                                val automationCmd = com.antigravity.mobile.data.model.SlashCommandOption(
                                    name = "automation",
                                    title = "automation",
                                    description = "交互式创建定时自动化任务".loc,
                                    icon = "schedule",
                                    kind = "skill"
                                )
                                val draft = conversationListViewModel.createLocalDraftSession(
                                    project = com.antigravity.mobile.data.model.ProjectItem.PURE_CHAT,
                                    draftText = "引导我创建一个定时自动化任务".loc,
                                    draftSlashCommands = listOf(automationCmd)
                                )
                                val draftTitle = "新对话".loc
                                chatViewModel.prepareSession(
                                    cascadeId = draft.id,
                                    initialTitle = draftTitle,
                                    isNewConversation = true,
                                    workspaceName = "Chat",
                                    isUnread = false,
                                    conversationStatus = ConversationStatus.IDLE,
                                    draftProject = com.antigravity.mobile.data.model.ProjectItem.PURE_CHAT,
                                    lastModifiedTime = null
                                )
                                navController.navigate(
                                    buildChatRoute(
                                        cascadeId = draft.id,
                                        title = draftTitle,
                                        isNew = true,
                                        isUnread = false,
                                        statusName = "IDLE"
                                    )
                                ) {
                                    popUpTo("conversations")
                                }
                            },
                            onOpenAccountQuota = { tab ->
                                chatQuotaSheetTab = tab
                                conversationListViewModel.loadQuotas()
                                if (tab == 1) {
                                    conversationListViewModel.loadTokenHistory(false)
                                }
                            },
                            onSwitchDraftWorkspace = {
                                showChatWorkspaceSwitcher = true
                                conversationListViewModel.loadProjects()
                            },
                            onOpenSettings = {
                                openGlobalSettings(false, null)
                            },
                            onPrefetchTokenHistory = {
                                conversationListViewModel.loadTokenHistory(false)
                            },
                            dismissModalsTrigger = dismissModalsTrigger,
                            initialLaunchAction = pendingChatLaunchActions[cascadeId],
                            onConsumeInitialLaunchAction = {
                                if (pendingChatLaunchActionsFlow.value.containsKey(cascadeId)) {
                                    pendingChatLaunchActionsFlow.value = pendingChatLaunchActionsFlow.value - cascadeId
                                }
                            }
                        )
                        }
                    }
                }
                androidx.compose.runtime.key(appLang) {
                ShareOverlay(navController)

                chatQuotaSheetTab?.let { initialTab ->
                    val quotaData by conversationListViewModel.quotaData.collectAsState()
                    val isRefreshingQuota by conversationListViewModel.isRefreshingQuota.collectAsState()
                    val switchingAccountId by conversationListViewModel.switchingAccountId.collectAsState()
                    val switchAccountError by conversationListViewModel.switchAccountError.collectAsState()
                    val tokenHistory by conversationListViewModel.tokenHistory.collectAsState()
                    val isLoadingTokenHistory by conversationListViewModel.isLoadingTokenHistory.collectAsState()
                    val showWeeklyPaceCursor by prefs.weeklyPaceCursorFlow.collectAsState()
                    val selectedQuotaBucket by prefs.selectedQuotaBucketFlow.collectAsState()
                    val isEmailMasked by prefs.cockpitEmailMaskedFlow.collectAsState()
                    com.antigravity.mobile.ui.components.AccountQuotaSheet(
                        quotaData = quotaData,
                        isRefreshing = isRefreshingQuota,
                        showWeeklyPaceCursor = showWeeklyPaceCursor,
                        selectedQuotaBucket = selectedQuotaBucket,
                        onSelectQuotaBucket = { prefs.selectedQuotaBucket = it },
                        isMasked = isEmailMasked,
                        onToggleMask = { prefs.cockpitEmailMasked = !isEmailMasked },
                        tokenHistory = tokenHistory,
                        isLoadingTokenHistory = isLoadingTokenHistory,
                        onLoadTokenHistory = { force -> conversationListViewModel.loadTokenHistory(force) },
                        onLazyRefresh = { conversationListViewModel.refreshQuotas(lazy = true) },
                        onRefresh = { conversationListViewModel.refreshQuotas(lazy = false) },
                        onSwitchAccount = { conversationListViewModel.switchCockpitAccount(it) },
                        onClaimBankedReset = { resetId, requestId -> conversationListViewModel.claimBankedQuotaReset(resetId, requestId) },
                        switchingAccountId = switchingAccountId,
                        switchAccountError = switchAccountError,
                        onDismissSwitchError = { conversationListViewModel.clearSwitchAccountError() },
                        onDismiss = { chatQuotaSheetTab = null },
                        initialTab = initialTab
                    )
                }

                if (showChatWorkspaceSwitcher) {
                    val projects by conversationListViewModel.projects.collectAsState()
                    val isLoadingProjects by conversationListViewModel.isLoadingProjects.collectAsState()
                    val projectsError by conversationListViewModel.projectsError.collectAsState()
                    com.antigravity.mobile.ui.components.NewConversationSheet(
                        projects = projects,
                        isLoading = isLoadingProjects,
                        errorMessage = projectsError,
                        onRefreshProjects = { conversationListViewModel.loadProjects() },
                        onSelectProject = { project ->
                            showChatWorkspaceSwitcher = false
                            chatViewModel.switchDraftProject(project)
                        },
                        onDismiss = { showChatWorkspaceSwitcher = false }
                    )
                }

                if (showSplitNewConvSheet) {
                    val projects by conversationListViewModel.projects.collectAsState()
                    val isLoadingProjects by conversationListViewModel.isLoadingProjects.collectAsState()
                    val projectsError by conversationListViewModel.projectsError.collectAsState()
                    com.antigravity.mobile.ui.components.NewConversationSheet(
                        projects = projects,
                        isLoading = isLoadingProjects,
                        errorMessage = projectsError,
                        onRefreshProjects = { conversationListViewModel.loadProjects() },
                        onSelectProject = { project ->
                            showSplitNewConvSheetFlow.value = false
                            val draft = conversationListViewModel.createLocalDraftSession(project)
                            val title = if (project.isPureChat) "新对话".loc else project.displayName
                            openSplitRootConversation(
                                cascadeId = draft.id,
                                title = title,
                                isNew = true,
                                isUnread = false,
                                status = ConversationStatus.IDLE,
                                lastModifiedTime = null
                            )
                        },
                        onDismiss = { showSplitNewConvSheetFlow.value = false }
                    )
                }

                if (showGlobalSettingsSheet) {
                    val chatLinkSnapshot by conversationListViewModel.linkSnapshot.collectAsState()
                    Box(
                        modifier = Modifier
                            .fillMaxSize()
                            .zIndex(900f)
                    ) {
                        com.antigravity.mobile.ui.components.SettingsSheet(
                            prefs = conversationListViewModel.prefs,
                            connectionManager = conversationListViewModel.connectionManager,
                            linkSnapshot = chatLinkSnapshot,
                            onReconnectEvents = { conversationListViewModel.reconnectEvents() },
                            onRunLinkProbe = { conversationListViewModel.runLinkProbe() },
                            onProbeUpstreamLaunch = { conversationListViewModel.probeUpstreamLaunchCapability() },
                            onLaunchUpstream = { targetHint, onStatus ->
                                conversationListViewModel.launchUpstreamAndWait(targetHint, onStatus)
                            },
                            onUpstreamLaunched = {
                                conversationListViewModel.loadConversations(force = true)
                                chatViewModel.retryLoadMessages()
                            },
                            onThemeModeChange = { prefs.themeMode = it },
                            openHostUpdatesDirectly = globalSettingsOpenHostUpdates,
                            initialHostUpdatesProfileId = globalSettingsHostUpdatesProfileId,
                            onCreateAutomationWithPrompt = {
                                showGlobalSettingsSheet = false
                                globalSettingsOpenHostUpdates = false
                                globalSettingsHostUpdatesProfileId = null
                                val automationCmd = com.antigravity.mobile.data.model.SlashCommandOption(
                                    name = "automation",
                                    title = "automation",
                                    description = "交互式创建定时自动化任务".loc,
                                    icon = "schedule",
                                    kind = "skill"
                                )
                                val draft = conversationListViewModel.createLocalDraftSession(
                                    project = com.antigravity.mobile.data.model.ProjectItem.PURE_CHAT,
                                    draftText = "引导我创建一个定时自动化任务".loc,
                                    draftSlashCommands = listOf(automationCmd)
                                )
                                val draftTitle = "新对话".loc
                                if (usesSplitLayout) {
                                    openSplitRootConversation(
                                        cascadeId = draft.id,
                                        title = draftTitle,
                                        isNew = true,
                                        isUnread = false,
                                        status = ConversationStatus.IDLE,
                                        lastModifiedTime = null
                                    )
                                } else {
                                    chatViewModel.prepareSession(
                                        cascadeId = draft.id,
                                        initialTitle = draftTitle,
                                        isNewConversation = true,
                                        workspaceName = "Chat",
                                        isUnread = false,
                                        conversationStatus = ConversationStatus.IDLE,
                                        draftProject = com.antigravity.mobile.data.model.ProjectItem.PURE_CHAT,
                                        lastModifiedTime = null
                                    )
                                    navController.navigate(
                                        buildChatRoute(
                                            cascadeId = draft.id,
                                            title = draftTitle,
                                            isNew = true,
                                            isUnread = false,
                                            statusName = "IDLE"
                                        )
                                    ) {
                                        popUpTo("conversations")
                                    }
                                }
                            },
                            onHandoffGatewayUpgradeToAgent = { promptText ->
                                showGlobalSettingsSheet = false
                                globalSettingsOpenHostUpdates = false
                                globalSettingsHostUpdatesProfileId = null
                                val draft = conversationListViewModel.createLocalDraftSession(
                                    project = com.antigravity.mobile.data.model.ProjectItem.PURE_CHAT,
                                    draftText = promptText
                                )
                                val draftTitle = "新对话".loc
                                if (usesSplitLayout) {
                                    openSplitRootConversation(
                                        cascadeId = draft.id,
                                        title = draftTitle,
                                        isNew = true,
                                        isUnread = false,
                                        status = ConversationStatus.IDLE,
                                        lastModifiedTime = null
                                    )
                                } else {
                                    chatViewModel.prepareSession(
                                        cascadeId = draft.id,
                                        initialTitle = draftTitle,
                                        isNewConversation = true,
                                        workspaceName = "Chat",
                                        isUnread = false,
                                        conversationStatus = ConversationStatus.IDLE,
                                        draftProject = com.antigravity.mobile.data.model.ProjectItem.PURE_CHAT,
                                        lastModifiedTime = null
                                    )
                                    navController.navigate(
                                        buildChatRoute(
                                            cascadeId = draft.id,
                                            title = draftTitle,
                                            isNew = true,
                                            isUnread = false,
                                            statusName = "IDLE"
                                        )
                                    ) {
                                        popUpTo("conversations")
                                    }
                                }
                            },
                            onUnpair = {
                                showGlobalSettingsSheet = false
                                globalSettingsOpenHostUpdates = false
                                globalSettingsHostUpdatesProfileId = null
                                session.clearSplitDetail()
                                session.setSplitSidebarVisible(true)
                                wsClient.disconnect(intentional = true)
                                pairingViewModel.resetState()
                                conversationListViewModel.unpairActiveGateway {
                                    navController.navigate("pair") {
                                        popUpTo(0) { inclusive = true }
                                    }
                                }
                            },
                            onAddGateway = {
                                showGlobalSettingsSheet = false
                                globalSettingsOpenHostUpdates = false
                                globalSettingsHostUpdatesProfileId = null
                                launchScannerOrFallback()
                            },
                            onDismiss = {
                                showGlobalSettingsSheet = false
                                globalSettingsOpenHostUpdates = false
                                globalSettingsHostUpdatesProfileId = null
                            },
                            onLoadModels = { conversationListViewModel.loadModelCatalog(force = true) },
                            onSaveFavoriteModels = { f1, f2 -> conversationListViewModel.saveFavoriteModels(f1, f2) },
                            onSaveOrchestratorExecutorModel = { id -> conversationListViewModel.saveOrchestratorExecutorModel(id) }
                        )
                    }
                }

                if (showAddGatewayManualSheet) {
                    ManualPairingBottomSheet(
                        onDismiss = { showAddGatewayManualSheetFlow.value = false },
                        onPairInfo = { info ->
                            showAddGatewayManualSheetFlow.value = false
                            pairAdditionalGateway(info)
                        },
                        onPairHostAndCode = { rawHost, port, rawCode, ssl ->
                            showAddGatewayManualSheetFlow.value = false
                            pairAdditionalGateway(
                                PairingInfo.fromManualInput(
                                    rawHost = rawHost,
                                    rawPort = port,
                                    rawCode = rawCode,
                                    ssl = ssl
                                )
                            )
                        }
                    )
                }

                if (showQuickActionUnpairedAlert) {
                    QuickActionUnpairedAlertDialog(
                        canScanQr = !isCameraUnavailableOrRestricted(this@MainActivity),
                        onScanQr = {
                            showQuickActionUnpairedAlertFlow.value = false
                            launchScannerOrFallback()
                        },
                        onManualPair = {
                            showQuickActionUnpairedAlertFlow.value = false
                            openManualPairingFallback()
                        },
                        onDismiss = {
                            showQuickActionUnpairedAlertFlow.value = false
                        }
                    )
                }

                pendingDeepLinkPair?.let { info ->
                    val schemeLabel = if (info.ssl) "HTTPS" else "HTTP"
                    val gatewayName = info.gatewayDisplayName
                    val dialogColors = AntigravityTheme.colors
                    androidx.compose.material3.AlertDialog(
                        onDismissRequest = { pendingDeepLinkPairFlow.value = null },
                        title = {
                            androidx.compose.material3.Text(
                                text = "确认配对网关".loc,
                                fontWeight = androidx.compose.ui.text.font.FontWeight.Bold,
                                color = dialogColors.textPrimary
                            )
                        },
                        text = {
                            androidx.compose.material3.Text(
                                text = "目标 %1\$s:%2\$d（%3\$s）。请确认这是你自己的 %4\$s，不要配对来历不明的链接。".loc(
                                    info.host,
                                    info.port,
                                    schemeLabel,
                                    gatewayName
                                ),
                                color = dialogColors.textSecondary
                            )
                        },
                        confirmButton = {
                            androidx.compose.material3.TextButton(
                                onClick = {
                                    pendingDeepLinkPairFlow.value = null
                                    if (prefs.isPaired()) {
                                        pairAdditionalGateway(info)
                                    } else {
                                        pairingViewModel.pairWithInfo(info)
                                    }
                                }
                            ) {
                                androidx.compose.material3.Text(
                                    text = "配对".loc,
                                    color = dialogColors.accentIndigo,
                                    fontWeight = androidx.compose.ui.text.font.FontWeight.SemiBold
                                )
                            }
                        },
                        dismissButton = {
                            androidx.compose.material3.TextButton(
                                onClick = { pendingDeepLinkPairFlow.value = null }
                            ) {
                                androidx.compose.material3.Text(
                                    text = "取消".loc,
                                    color = dialogColors.textSecondary
                                )
                            }
                        },
                        containerColor = dialogColors.surface,
                        shape = androidx.compose.foundation.shape.RoundedCornerShape(14.dp)
                    )
                }
                }
                }
            }
            }
        }
    }

    override fun onNewIntent(intent: Intent?) {
        super.onNewIntent(intent)
        intent?.let {
            handleDeepLink(it)
            handleShareIntent(it)
            if (BuildConfig.DEBUG) {
                handleDebugLiveUpdateDemoIntent(it)
            }
        }
    }

    /** Debug-only emulator verification hook for Android 16 Live Updates (stripped in release builds). */
    private fun handleDebugLiveUpdateDemoIntent(intent: Intent?) {
        if (!BuildConfig.DEBUG || intent == null) return
        val mode = intent.getStringExtra("debug_live_update_demo")?.trim()?.lowercase() ?: return
        intent.removeExtra("debug_live_update_demo")
        val prefs = PreferencesManager.shared(applicationContext)
        val liveMgr = LiveActivityNotificationManager.getOrCreate(applicationContext, prefs, ApiClient.defaultInstance)
        val demoCascadeId = "debug-live-update-demo"
        when (mode) {
            "running" -> liveMgr.startOrUpdateActivity(
                title = "Multigravity · Android 16 Live Updates",
                cascadeId = demoCascadeId,
                status = "RUNNING",
                stepCount = 3,
                latestAction = "正在执行第 3 步...",
                runningTaskCount = 1,
                hasPendingAction = false
            )
            "approval" -> liveMgr.startOrUpdateActivity(
                title = "Multigravity · Android 16 Live Updates",
                cascadeId = demoCascadeId,
                status = "WAITING_APPROVAL",
                stepCount = 4,
                latestAction = "运行终端命令: ./gradlew testDirectDebugUnitTest",
                runningTaskCount = 0,
                hasPendingAction = true,
                isHighRiskAction = false,
                pendingStepIndex = 4
            )
            "high_risk" -> liveMgr.startOrUpdateActivity(
                title = "Multigravity · Android 16 Live Updates",
                cascadeId = demoCascadeId,
                status = "WAITING_APPROVAL",
                stepCount = 5,
                latestAction = "高危操作，请打开 App 核验后再允许",
                runningTaskCount = 0,
                hasPendingAction = true,
                isHighRiskAction = true,
                pendingStepIndex = 5
            )
            "end" -> liveMgr.endActivity(
                cascadeId = demoCascadeId,
                finalStatus = "COMPLETED",
                title = "Multigravity · Android 16 Live Updates"
            )
            "open_promotion_settings" -> LiveUpdateSupport.openPromotionSettings(this)
        }
    }

    /** Stages files received through SEND / SEND_MULTIPLE / VIEW and opens the destination sheet. */
    private fun handleShareIntent(intent: Intent?) {
        intent ?: return
        val uris = mutableListOf<Uri>()
        when (intent.action) {
            Intent.ACTION_SEND ->
                IntentCompat.getParcelableExtra(intent, Intent.EXTRA_STREAM, Uri::class.java)?.let { uris.add(it) }
            Intent.ACTION_SEND_MULTIPLE ->
                IntentCompat.getParcelableArrayListExtra(intent, Intent.EXTRA_STREAM, Uri::class.java)?.let { uris.addAll(it) }
            Intent.ACTION_VIEW -> intent.data?.let { uris.add(it) }
            else -> return
        }
        if (uris.isEmpty()) {
            intent.clipData?.let { clip -> for (i in 0 until clip.itemCount) clip.getItemAt(i).uri?.let { uris.add(it) } }
        }
        // Only external content:// URIs are accepted; reject file:// and this app's own FileProvider/providers
        // so external apps cannot abuse our UID to stage Multigravity's private cache/files.
        val safe = uris.filter { ShareInbox.isSafeExternalShareUri(this, it) }
        val sharedText = if (intent.action == Intent.ACTION_SEND) {
            intent.getCharSequenceExtra(Intent.EXTRA_TEXT)?.toString()?.trim()?.takeIf { it.isNotEmpty() }
        } else null
        // Handled: do not re-process this intent on configuration change.
        setIntent(Intent(this, MainActivity::class.java))
        if (safe.isEmpty() && sharedText == null) {
            if (intent.action != Intent.ACTION_VIEW) {
                Toast.makeText(this, "暂未识别到可接收的文件或文本".loc, Toast.LENGTH_SHORT).show()
            }
            return
        }
        if (!prefs.isPaired()) {
            Toast.makeText(this, "请先完成配对，再分享内容到 Multigravity".loc, Toast.LENGTH_LONG).show()
            return
        }
        if (sharedText != null) {
            ShareInbox.stageText(sharedText)
        }
        if (safe.isNotEmpty()) {
            lifecycleScope.launch(Dispatchers.IO) {
                val staged = ShareInbox.stage(applicationContext, safe)
                if (staged == 0 && sharedText == null) withContext(Dispatchers.Main) {
                    Toast.makeText(this@MainActivity, "无法读取分享的文件".loc, Toast.LENGTH_SHORT).show()
                }
            }
        }
    }

    private fun deliverStagedTextToInput(text: String?) {
        val trimmed = text?.trim().orEmpty()
        if (trimmed.isEmpty()) return
        val existing = chatViewModel.inputText.value.trim()
        val combined = if (existing.isEmpty()) trimmed else "$existing\n$trimmed"
        chatViewModel.onInputTextChanged(combined)
    }

    /** Destination sheet while files are staged; a small pill on the list when the sheet was dismissed. */
    @androidx.compose.runtime.Composable
    private fun ShareOverlay(navController: NavHostController) {
        val files by ShareInbox.files.collectAsState()
        val sharedText by ShareInbox.sharedText.collectAsState()
        val sheetVisible by ShareInbox.sheetVisible.collectAsState()
        val projects by conversationListViewModel.projects.collectAsState()
        val chatState by chatViewModel.uiState.collectAsState()
        val backStack by navController.currentBackStackEntryAsState()
        val splitStack by session.splitDetailStack.collectAsState()
        val route = backStack?.destination?.route
        if ((files.isEmpty() && sharedText.isNullOrBlank()) || !prefs.isPaired()) return
        val inChat = route?.startsWith("chat/") == true || (isSplitLayoutActive && splitStack.isNotEmpty)

        if (sheetVisible) {
            ShareTargetSheet(
                files = files,
                sharedText = sharedText,
                projects = projects,
                conversations = conversationListViewModel.allConversations(),
                currentConversationId = if (inChat) chatState.cascadeId.takeIf { it.isNotBlank() } else null,
                onRefreshProjects = { conversationListViewModel.loadProjects() },
                onRemoveFile = { ShareInbox.remove(applicationContext, it) },
                onRemoveText = { ShareInbox.clearText() },
                onSelectProject = { project ->
                    val draft = conversationListViewModel.createLocalDraftSession(project)
                    val title = if (project.isPureChat) "新对话".loc else project.displayName
                    openChatForShare(draft.id, title, true, ConversationStatus.IDLE, null)
                },
                onSelectConversation = { item ->
                    openChatForShare(item.id, item.displayTitle, item.isDraft, item.status, item.lastModifiedTime)
                },
                onSelectCurrent = {
                    val currentCid = chatViewModel.uiState.value.cascadeId
                    if (currentCid.isNotBlank()) {
                        draftSyncManager.onLocalShareDelivery(currentCid)
                    }
                    val uris = ShareInbox.deliverableUris(this@MainActivity)
                    if (uris.isNotEmpty()) {
                        chatViewModel.addAttachmentsFromUris(this@MainActivity, uris)
                    }
                    deliverStagedTextToInput(sharedText)
                    ShareInbox.release()
                },
                onDiscard = { ShareInbox.clear(applicationContext) },
                onDismiss = { ShareInbox.hideSheet() }
            )
        } else if (route == "conversations") {
            val pillLabel = when {
                files.isNotEmpty() && !sharedText.isNullOrBlank() -> "文本与 %d 个文件待投递 · 选择去向".loc(files.size)
                !sharedText.isNullOrBlank() -> "分享文本待投递 · 选择去向".loc
                else -> "${files.size} 个文件待投递 · 选择去向".loc
            }
            androidx.compose.foundation.layout.Box(
                modifier = androidx.compose.ui.Modifier
                    .fillMaxSize()
                    .navigationBarsPadding()
                    .padding(bottom = 20.dp),
                contentAlignment = androidx.compose.ui.Alignment.BottomCenter
            ) {
                androidx.compose.material3.Surface(
                    onClick = { ShareInbox.showSheet() },
                    shape = androidx.compose.foundation.shape.RoundedCornerShape(24.dp),
                    color = androidx.compose.material3.MaterialTheme.colorScheme.primary,
                    shadowElevation = 6.dp
                ) {
                    androidx.compose.material3.Text(
                        pillLabel,
                        color = androidx.compose.material3.MaterialTheme.colorScheme.onPrimary,
                        modifier = androidx.compose.ui.Modifier.padding(horizontal = 18.dp, vertical = 10.dp)
                    )
                }
            }
        }
    }

    private fun isChatCurrentlyVisible(): Boolean {
        val onChatNavRoute = activeNavController?.currentDestination?.route?.startsWith("chat/") == true
        val hasSplitDetail = isSplitLayoutActive && ::session.isInitialized && session.splitDetailStack.value.isNotEmpty
        return onChatNavRoute || hasSplitDetail
    }

    private fun extractNavChatDestination(entry: androidx.navigation.NavBackStackEntry?): SplitChatDestination? {
        if (entry?.destination?.route?.startsWith("chat/") != true) return null
        val rawCid = entry.arguments?.getString("cascadeId").orEmpty()
        if (rawCid.isBlank()) return null
        val title = entry.arguments?.getString("title").orEmpty()
        val isNew = entry.arguments?.getBoolean("isNew") ?: false
        val isUnread = entry.arguments?.getBoolean("isUnread") ?: false
        val statusRaw = entry.arguments?.getString("status").orEmpty()
        val status = try {
            if (statusRaw.isNotBlank()) ConversationStatus.valueOf(statusRaw) else ConversationStatus.IDLE
        } catch (_: Exception) {
            ConversationStatus.IDLE
        }
        return SplitChatDestination(
            cascadeId = rawCid,
            title = title,
            isNew = isNew,
            isUnread = isUnread,
            status = status
        )
    }

    private fun openSplitRootConversation(
        cascadeId: String,
        title: String,
        isNew: Boolean,
        isUnread: Boolean,
        status: ConversationStatus,
        lastModifiedTime: String?
    ) {
        val currentTop = session.splitDetailStack.value.top
        if (currentTop != null && currentTop.matches(cascadeId)) {
            conversationListViewModel.markConversationAsRead(cascadeId)
            return
        }
        if (currentTop != null) {
            chatViewModel.handleBack(currentTop.effectiveCascadeId, chatViewModel.inputText.value)
            conversationListViewModel.reloadFromCacheAsync()
        }
        conversationListViewModel.clearReturnedConversation()
        conversationListViewModel.notifySessionFocus(cascadeId)
        val wsName = conversationListViewModel.getWorkspaceName(cascadeId)
        val draftProject = conversationListViewModel.getDraftProject(cascadeId)
        val convScheduled = conversationListViewModel.getConversation(cascadeId)?.isScheduledTask == true
        chatViewModel.prepareSession(
            cascadeId = cascadeId,
            initialTitle = title,
            isNewConversation = isNew,
            workspaceName = wsName,
            isUnread = isUnread,
            conversationStatus = status,
            draftProject = draftProject,
            lastModifiedTime = lastModifiedTime,
            isScheduledTask = convScheduled
        )
        conversationListViewModel.markConversationAsRead(cascadeId)
        session.selectSplitRoot(
            SplitChatDestination(
                cascadeId = cascadeId,
                title = title,
                isNew = isNew,
                isUnread = isUnread,
                status = status
            )
        )
    }

    /** Opens a conversation (leaving any chat that is currently open) and drops the staged files into its input bar. */
    private fun openChatForShare(
        cascadeId: String,
        title: String,
        isNew: Boolean,
        status: ConversationStatus,
        lastModifiedTime: String?
    ) {
        val navController = activeNavController ?: return
        val uris = ShareInbox.deliverableUris(this)
        val pendingText = ShareInbox.sharedText.value
        if (uris.isEmpty() && pendingText.isNullOrBlank()) return
        if (isSplitLayoutActive) {
            openSplitRootConversation(
                cascadeId = cascadeId,
                title = title,
                isNew = isNew,
                isUnread = false,
                status = status,
                lastModifiedTime = lastModifiedTime
            )
        } else {
            if (navController.currentDestination?.route?.startsWith("chat/") == true) {
                navController.popBackStack("conversations", false)
            }
            conversationListViewModel.notifySessionFocus(cascadeId)
            chatViewModel.prepareSession(
                cascadeId = cascadeId,
                initialTitle = title,
                isNewConversation = isNew,
                workspaceName = conversationListViewModel.getWorkspaceName(cascadeId),
                isUnread = false,
                conversationStatus = status,
                draftProject = conversationListViewModel.getDraftProject(cascadeId),
                lastModifiedTime = lastModifiedTime
            )
            conversationListViewModel.markConversationAsRead(cascadeId)
            try {
                navController.navigate(
                    buildChatRoute(
                        cascadeId = cascadeId,
                        title = title,
                        isNew = isNew,
                        isUnread = false,
                        statusName = status.name
                    )
                )
            } catch (e: Exception) {
                Log.w("MainActivity", "Failed to open $cascadeId for shared files: ${e.message}")
                return
            }
        }
        if (uris.isNotEmpty() || !pendingText.isNullOrBlank()) {
            draftSyncManager.onLocalShareDelivery(cascadeId)
        }
        if (uris.isNotEmpty()) {
            chatViewModel.addAttachmentsFromUris(this, uris)
        }
        deliverStagedTextToInput(pendingText)
        ShareInbox.release()
    }

    private fun openManualPairingFallback() {
        if (prefs.isPaired()) {
            showAddGatewayManualSheetFlow.value = true
        } else {
            openUnpairedManualSignalFlow.value = openUnpairedManualSignalFlow.value + 1
        }
    }

    private fun launchScannerOrFallback() {
        if (isCameraUnavailableOrRestricted(this)) {
            openManualPairingFallback()
            return
        }
        if (ContextCompat.checkSelfPermission(this, Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED) {
            launchScanner()
        } else {
            cameraPermissionLauncher.launch(Manifest.permission.CAMERA)
        }
    }

    private fun pairAdditionalGateway(info: PairingInfo) {
        Toast.makeText(this, "正在连接并配对新主机...".loc, Toast.LENGTH_SHORT).show()
        lifecycleScope.launch {
            val pairRes = apiClient.pair(info)
            pairRes.onSuccess {
                FcmTokenManager.refreshAndSyncIfPaired(applicationContext, prefs, apiClient, force = true)
            }.onFailure { err ->
                Toast.makeText(
                    this@MainActivity,
                    "配对失败: %s".loc(err.message ?: "请检查网络和网关".loc),
                    Toast.LENGTH_LONG
                ).show()
            }
        }
    }

    private fun launchScanner() {
        val options = ScanOptions().apply {
            setCaptureActivity(PairingQrCaptureActivity::class.java)
            setDesiredBarcodeFormats(ScanOptions.QR_CODE)
            setPrompt("将镜头对准电脑终端的配对二维码".loc)
            setCameraId(0)
            setBeepEnabled(true)
            setBarcodeImageEnabled(false)
            setOrientationLocked(false)
            addExtra(Intents.Scan.SCAN_TYPE, Intents.Scan.MIXED_SCAN)
        }
        qrScanLauncher.launch(options.createScanIntent(this))
    }

    fun checkNotificationPermission() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            if (ContextCompat.checkSelfPermission(this, Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) {
                notificationPermissionLauncher.launch(Manifest.permission.POST_NOTIFICATIONS)
            }
        }
    }

    private fun switchGatewayIfNeeded(gatewayId: String?, fallbackCascadeId: String? = null) {
        val store = GatewayProfileStore.sharedOrNull() ?: return
        val targetProfileId = when {
            !gatewayId.isNullOrBlank() -> store.profileMatchingGatewayId(gatewayId)?.id
            !fallbackCascadeId.isNullOrBlank() && store.hasMultipleGateways ->
                store.profileIdContainingCachedCascade(fallbackCascadeId)
            else -> null
        }
        if (targetProfileId != null && targetProfileId != store.activeProfileId) {
            val currentConvs = (conversationListViewModel.uiState.value as? com.antigravity.mobile.ui.viewmodel.ConversationListUiState.Success)?.conversations
            val switched = GatewaySwitcher.switchTo(
                profileId = targetProfileId,
                currentConversations = currentConvs,
                showToast = true,
                preserveNavigation = true
            )
            if (switched) {
                wsClient.disconnect(intentional = true)
                draftSyncManager.resetForGatewaySwitch()
                chatViewModel.resetSession()
                conversationListViewModel.resetForGatewaySwitch()
            }
        }
    }

    private fun handleDeepLink(intent: Intent) {
        val shortcutId = intent.getStringExtra(HomeScreenQuickAction.EXTRA_SHORTCUT_ID)
            ?.trim()
            ?.takeIf { it.isNotEmpty() }
        if (shortcutId != null) {
            intent.removeExtra(HomeScreenQuickAction.EXTRA_SHORTCUT_ID)
            HomeScreenQuickAction.reportUsed(this, shortcutId)
        }
        val uri = intent.data ?: return
        val scheme = uri.scheme?.lowercase() ?: return
        val host = uri.host?.lowercase() ?: return
        val gwParam = uri.getQueryParameter("gw")?.trim()?.takeIf { it.isNotEmpty() }
            ?: uri.getQueryParameter("gatewayId")?.trim()?.takeIf { it.isNotEmpty() }
            ?: intent.getStringExtra(NotificationActionReceiver.EXTRA_GATEWAY_ID)?.trim()?.takeIf { it.isNotEmpty() }

        if ((scheme == "agy" || scheme == "multigravity" || scheme == "antigravity") && host == "pair") {
            intent.data = null
            // Always require explicit confirmation before pairing via external BROWSABLE links,
            // even when currently unpaired (aligned with iOS ConversationListView.swift).
            when (val decision = resolvePairingRouting(PairingEntrySource.EXTERNAL_DEEP_LINK, prefs.isPaired(), uri.toString())) {
                is PairingRoutingDecision.RequireConfirmation -> {
                    dismissAllModals()
                    pendingDeepLinkPairFlow.value = decision.info
                }
                is PairingRoutingDecision.PairImmediately -> {
                    if (decision.asAdditionalGateway) {
                        pairAdditionalGateway(decision.info)
                    } else {
                        pairingViewModel.pairWithInfo(decision.info)
                    }
                }
                PairingRoutingDecision.InvalidUri -> {
                    Toast.makeText(this, "无法识别配对链接，请扫描正确的 agy://pair 二维码".loc, Toast.LENGTH_LONG).show()
                }
            }
            return
        }

        if (scheme == "antigravity" || scheme == "multigravity" || scheme == "agy") {
            intent.data = null
            if (host == "quota") {
                if (!prefs.isPaired() && shortcutId != null) {
                    handleQuickAction(HomeScreenQuickAction.QUOTA)
                } else {
                    switchGatewayIfNeeded(gwParam)
                    navigateToQuota()
                }
                return
            }
            val quickAction = HomeScreenQuickAction.fromUrlHost(host)
            if (quickAction != null) {
                switchGatewayIfNeeded(gwParam)
                handleQuickAction(quickAction)
                return
            }
            if (host == "conversations" || host == "home") {
                switchGatewayIfNeeded(gwParam)
                dismissAllModals()
                if (isSplitLayoutActive && ::session.isInitialized) {
                    session.setSplitSidebarVisible(true)
                }
                val navController = activeNavController
                if (navController?.currentDestination?.route?.startsWith("chat/") == true) {
                    if (::chatViewModel.isInitialized) {
                        chatViewModel.detachActiveStreamForRouteExit()
                    }
                    navController.popBackStack("conversations", false)
                }
                return
            }

            val cascadeId = when (host) {
                "cascade", "session" -> {
                    uri.pathSegments.firstOrNull() ?: uri.path?.trim('/')
                }
                else -> {
                    if (uri.pathSegments.isNotEmpty()) {
                        uri.pathSegments.firstOrNull()
                    } else {
                        host
                    }
                }
            }?.trim('/')

            if (!cascadeId.isNullOrBlank() && CacheManager.isValidCascadeId(cascadeId)) {
                com.antigravity.mobile.data.service.DiagnosticLogStore.record(
                    "DeepLink",
                    "open host=$host cid=${cascadeId.take(8)} action=${uri.getQueryParameter("action") ?: "-"} step=${uri.getQueryParameter("step") ?: "-"}"
                )
                switchGatewayIfNeeded(gwParam, fallbackCascadeId = cascadeId)
                navigateToCascade(cascadeId)
            }
        }
    }

    private fun dismissAllModals() {
        ShareInbox.hideSheet()
        showAddGatewayManualSheetFlow.value = false
        showQuickActionUnpairedAlertFlow.value = false
        pendingDeepLinkPairFlow.value = null
        dismissModalsTriggerFlow.value = dismissModalsTriggerFlow.value + 1
    }

    private fun handleQuickAction(action: HomeScreenQuickAction) {
        val navController = activeNavController
        if (navController == null) {
            pendingQuickAction = action
            return
        }
        if (!prefs.isPaired()) {
            dismissAllModals()
            showQuickActionUnpairedAlertFlow.value = true
            return
        }
        when (action) {
            HomeScreenQuickAction.NEW_CHAT -> openQuickActionPureChat(launchAction = null)
            HomeScreenQuickAction.NEW_WORKSPACE -> navigateToNewWorkspace()
            HomeScreenQuickAction.CAMERA -> openQuickActionPureChat(
                launchAction = HomeScreenQuickAction.ChatLaunchAction.CAMERA
            )
            HomeScreenQuickAction.SCAN -> openQuickActionPureChat(
                launchAction = HomeScreenQuickAction.ChatLaunchAction.DOCUMENT_SCANNER
            )
            HomeScreenQuickAction.QUOTA -> navigateToQuota()
        }
    }

    private fun openQuickActionPureChat(launchAction: HomeScreenQuickAction.ChatLaunchAction?) {
        val navController = activeNavController ?: return
        dismissAllModals()
        if (navController.currentDestination?.route?.startsWith("chat/") == true) {
            if (::chatViewModel.isInitialized) {
                chatViewModel.detachActiveStreamForRouteExit()
            }
            navController.popBackStack("conversations", false)
        }
        val project = com.antigravity.mobile.data.model.ProjectItem.PURE_CHAT
        val draft = conversationListViewModel.createLocalDraftSession(project)
        val draftTitle = "新对话".loc
        if (launchAction != null) {
            pendingChatLaunchActionsFlow.value = pendingChatLaunchActionsFlow.value + (draft.id to launchAction)
        }
        if (isSplitLayoutActive) {
            openSplitRootConversation(
                cascadeId = draft.id,
                title = draftTitle,
                isNew = true,
                isUnread = false,
                status = ConversationStatus.IDLE,
                lastModifiedTime = null
            )
            return
        }
        conversationListViewModel.clearReturnedConversation()
        conversationListViewModel.notifySessionFocus(draft.id)
        chatViewModel.prepareSession(
            cascadeId = draft.id,
            initialTitle = draftTitle,
            isNewConversation = true,
            workspaceName = "Chat",
            isUnread = false,
            conversationStatus = ConversationStatus.IDLE,
            draftProject = project,
            lastModifiedTime = null
        )
        try {
            navController.navigate(
                buildChatRoute(
                    cascadeId = draft.id,
                    title = draftTitle,
                    isNew = true,
                    isUnread = false,
                    statusName = ConversationStatus.IDLE.name
                )
            )
        } catch (e: Exception) {
            if (launchAction != null) {
                pendingChatLaunchActionsFlow.value = pendingChatLaunchActionsFlow.value - draft.id
            }
            Log.w("MainActivity", "Failed to open quick action pure chat: ${e.message}")
        }
    }

    private fun navigateToNewWorkspace() {
        val navController = activeNavController
        if (navController == null || !prefs.isPaired()) {
            pendingQuickAction = HomeScreenQuickAction.NEW_WORKSPACE
            return
        }
        ShareInbox.hideSheet()
        showAddGatewayManualSheetFlow.value = false
        showQuickActionUnpairedAlertFlow.value = false
        pendingDeepLinkPairFlow.value = null
        if (isSplitLayoutActive) {
            conversationListViewModel.loadProjects()
            showSplitNewConvSheetFlow.value = true
            return
        }
        if (navController.currentDestination?.route?.startsWith("chat/") == true) {
            dismissModalsTriggerFlow.value = dismissModalsTriggerFlow.value + 1
            if (::chatViewModel.isInitialized) {
                chatViewModel.detachActiveStreamForRouteExit()
            }
            navController.popBackStack("conversations", false)
        }
        openNewWorkspaceRequestedFlow.value = true
    }

    @OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
    @androidx.compose.runtime.Composable
    private fun QuickActionUnpairedAlertDialog(
        canScanQr: Boolean,
        onScanQr: () -> Unit,
        onManualPair: () -> Unit,
        onDismiss: () -> Unit
    ) {
        val dialogColors = AntigravityTheme.colors
        androidx.compose.material3.AlertDialog(
            onDismissRequest = onDismiss,
            title = {
                androidx.compose.material3.Text(
                    text = "请先配对电脑网关".loc,
                    fontWeight = androidx.compose.ui.text.font.FontWeight.Bold,
                    color = dialogColors.textPrimary
                )
            },
            text = {
                androidx.compose.material3.Text(
                    text = "配对电脑网关（或进入演示模式）后，即可从桌面长按图标快速发起对话、拍照或扫描文稿。".loc,
                    color = dialogColors.textSecondary
                )
            },
            confirmButton = {
                androidx.compose.foundation.layout.FlowRow(
                    horizontalArrangement = androidx.compose.foundation.layout.Arrangement.spacedBy(8.dp)
                ) {
                    if (canScanQr) {
                        androidx.compose.material3.TextButton(onClick = onManualPair) {
                            androidx.compose.material3.Text(
                                text = "粘贴或手动配对".loc,
                                color = dialogColors.accentIndigo
                            )
                        }
                        androidx.compose.material3.TextButton(onClick = onScanQr) {
                            androidx.compose.material3.Text(
                                text = "扫码配对".loc,
                                color = dialogColors.accentIndigo,
                                fontWeight = androidx.compose.ui.text.font.FontWeight.SemiBold
                            )
                        }
                    } else {
                        androidx.compose.material3.TextButton(onClick = onManualPair) {
                            androidx.compose.material3.Text(
                                text = "粘贴或手动配对".loc,
                                color = dialogColors.accentIndigo,
                                fontWeight = androidx.compose.ui.text.font.FontWeight.SemiBold
                            )
                        }
                    }
                }
            },
            dismissButton = {
                androidx.compose.material3.TextButton(onClick = onDismiss) {
                    androidx.compose.material3.Text(
                        text = "取消".loc,
                        color = dialogColors.textSecondary
                    )
                }
            },
            containerColor = dialogColors.surface,
            shape = androidx.compose.foundation.shape.RoundedCornerShape(14.dp)
        )
    }

    private fun navigateToQuota() {
        val navController = activeNavController
        if (navController == null || !prefs.isPaired()) {
            pendingOpenQuota = true
            return
        }
        ShareInbox.hideSheet()
        if (isSplitLayoutActive && ::session.isInitialized && !session.splitSidebarVisible.value) {
            session.setSplitSidebarVisible(true)
        }
        if (navController.currentDestination?.route?.startsWith("chat/") == true) {
            dismissModalsTriggerFlow.value = dismissModalsTriggerFlow.value + 1
            if (::chatViewModel.isInitialized) {
                chatViewModel.detachActiveStreamForRouteExit()
            }
            navController.popBackStack("conversations", false)
        }
        openQuotaRequestedFlow.value = true
    }

    private fun navigateToCascade(cascadeId: String) {
        val navController = activeNavController
        if (navController == null || !prefs.isPaired()) {
            pendingCascadeId = cascadeId
            return
        }

        dismissAllModals()

        if (isSplitLayoutActive) {
            val currentTop = session.splitDetailStack.value.top
            if (currentTop != null && currentTop.matches(cascadeId)) {
                conversationListViewModel.markConversationAsRead(cascadeId)
                chatViewModel.refresh()
                return
            }
            val existing = conversationListViewModel.getConversation(cascadeId)
            val title = existing?.title?.takeIf { it.isNotBlank() } ?: "会话".loc
            val status = existing?.status ?: ConversationStatus.RUNNING
            openSplitRootConversation(
                cascadeId = cascadeId,
                title = title,
                isNew = false,
                isUnread = false,
                status = status,
                lastModifiedTime = existing?.lastModifiedTime
            )
            return
        }

        val currentRoute = navController.currentDestination?.route
        val currentCascadeId = navController.currentBackStackEntry?.arguments?.getString("cascadeId")
        if (currentRoute?.startsWith("chat/") == true && currentCascadeId == cascadeId) {
            conversationListViewModel.markConversationAsRead(cascadeId)
            chatViewModel.refresh()
            return
        }
        if (currentRoute?.startsWith("chat/") == true) {
            navController.popBackStack("conversations", false)
        }

        val existing = conversationListViewModel.getConversation(cascadeId)
        val title = existing?.title?.takeIf { it.isNotBlank() } ?: "会话".loc
        val isNew = false
        val isUnread = false
        val status = existing?.status ?: com.antigravity.mobile.data.model.ConversationStatus.RUNNING
        val lastModified = existing?.lastModifiedTime
        val wsName = conversationListViewModel.getWorkspaceName(cascadeId)
        val draftProject = conversationListViewModel.getDraftProject(cascadeId)

        conversationListViewModel.notifySessionFocus(cascadeId)
        chatViewModel.prepareSession(
            cascadeId = cascadeId,
            initialTitle = title,
            isNewConversation = isNew,
            workspaceName = wsName,
            isUnread = isUnread,
            conversationStatus = status,
            draftProject = draftProject,
            lastModifiedTime = lastModified
        )
        conversationListViewModel.markConversationAsRead(cascadeId)
        try {
            navController.navigate(
                buildChatRoute(
                    cascadeId = cascadeId,
                    title = title,
                    isNew = isNew,
                    isUnread = isUnread,
                    statusName = status.name
                )
            )
        } catch (e: Exception) {
            Log.w("MainActivity", "Failed to navigate to cascade $cascadeId: ${e.message}")
        }
    }

    override fun onResume() {
        super.onResume()
        com.antigravity.mobile.data.service.DiagnosticLogStore.markForegroundActive(applicationContext, true)
        if (::prefs.isInitialized && ::apiClient.isInitialized && prefs.isPaired()) {
            lifecycleScope.launch(Dispatchers.IO) {
                com.antigravity.mobile.data.service.DiagnosticLogStore.flushPendingReportsToGatewayIfNeeded(
                    applicationContext,
                    prefs,
                    apiClient
                )
            }
        }
        if (::prefs.isInitialized) {
            HomeScreenQuickAction.syncDynamicShortcutsAsync(applicationContext)
            AppReviewManager.attachActivity(this, prefs)
            if (prefs.isPaired()) {
                AppReviewManager.recordActiveDayIfEligible(this, prefs)
                val onListRoute = activeNavController?.currentBackStackEntry?.destination?.route == "conversations"
                if (onListRoute) {
                    AppReviewManager.flushBackgroundDelightIfReady()
                }
            }
        }
        if (::liveActivityManager.isInitialized) {
            liveActivityManager.setAppForeground(true)
            liveActivityManager.refreshActiveActivitiesNow()
            liveActivityManager.cleanUpOrphanedActivitiesAsync()
        }
        if (::connectionManager.isInitialized && ::prefs.isInitialized) {
            connectionManager.setAppForeground(true, prefs)
        }
        com.antigravity.mobile.ui.util.VoiceCallManager.getInstance(applicationContext).onAppForegrounded()
        if (::chatViewModel.isInitialized) {
            val onChatRoute = isChatCurrentlyVisible()
            if (onChatRoute) {
                if (chatViewModel.isAppInBackground) {
                    chatViewModel.handleAppForegrounded()
                }
            } else {
                chatViewModel.clearBackgroundStateWithoutReconnect()
            }
        }
        if (::connectionManager.isInitialized && ::prefs.isInitialized && prefs.isPaired()) {
            connectionManager.noteForegroundResume()
            if (::draftSyncManager.isInitialized) {
                draftSyncManager.pullAllOrIncremental()
            }
            lifecycleScope.launch(Dispatchers.IO) {
                com.antigravity.mobile.data.service.AIAssistCache.refresh(apiClient)
            }
            val lastProbe = connectionManager.lastProbeTime.value ?: 0L
            val probeStale = System.currentTimeMillis() - lastProbe > 15_000L
            val hasUnselectedLan = !prefs.lanServerUrl.isNullOrBlank() &&
                !ConnectionManager.isSameEndpoint(prefs.gatewayBaseUrl, prefs.lanServerUrl)
            val needsLanCheck = connectionManager.isDirectWifi && hasUnselectedLan
            val needsRecovery = ::conversationListViewModel.isInitialized && (
                conversationListViewModel.quotaData.value == null ||
                    !conversationListViewModel.linkSnapshot.value.connected
                )
            lifecycleScope.launch(Dispatchers.IO) {
                val vpnChanged = connectionManager.refreshVpnStateIfChanged()
                val needsVpnLanCheck = connectionManager.isVpnActive && !connectionManager.isDirectWifi && hasUnselectedLan
                if (needsLanCheck) {
                    val switched = connectionManager.probeLanFastIfNeeded(prefs, force = true)
                    if (switched) return@launch
                }
                if (vpnChanged || needsVpnLanCheck || probeStale || needsRecovery) {
                    connectionManager.probeEndpoints(prefs)
                }
            }
        }
    }

    override fun onPause() {
        AppReviewManager.detachActivity(this)
        super.onPause()
        if (::prefs.isInitialized) {
            prefs.flushPendingDraftWrites()
        }
        if (::draftSyncManager.isInitialized) {
            draftSyncManager.flushAllDirtyNow()
        }
    }

    override fun onStop() {
        super.onStop()
        com.antigravity.mobile.data.service.DiagnosticLogStore.markForegroundActive(applicationContext, false)
        if (::connectionManager.isInitialized) {
            connectionManager.setAppForeground(false)
        }
        if (!isChangingConfigurations) {
            com.antigravity.mobile.ui.util.VoiceCallManager.getInstance(applicationContext).onAppBackgrounded()
        }
        if (::chatViewModel.isInitialized && !isChangingConfigurations) {
            val onChatRoute = isChatCurrentlyVisible()
            if (onChatRoute) {
                chatViewModel.handleAppBackgrounded()
            } else {
                chatViewModel.clearBackgroundStateWithoutReconnect()
            }
        }
        if (::prefs.isInitialized) {
            prefs.flushPendingDraftWrites()
        }
        if (::draftSyncManager.isInitialized) {
            draftSyncManager.flushAllDirtyNow()
        }
        if (::liveActivityManager.isInitialized) {
            liveActivityManager.setAppForeground(false)
        }
        if (::conversationListViewModel.isInitialized) {
            conversationListViewModel.flushPendingCacheWrites()
        }
        // Session snapshots are written to disk in batches; persist the latest before the process may be killed.
        if (::cacheManager.isInitialized) {
            cacheManager.flushPendingSessionWrites()
        }
    }

    override fun onTrimMemory(level: Int) {
        super.onTrimMemory(level)
        if (::cacheManager.isInitialized) {
            cacheManager.trimMemory(level)
        }
        if (::prefs.isInitialized) {
            prefs.trimMemory(level)
        }
        com.antigravity.mobile.ui.components.KaTeXRenderEngine.trimMemory(level)
        com.antigravity.mobile.ui.components.MermaidRenderEngine.trimMemory(level)
        @Suppress("DEPRECATION")
        if (level >= android.content.ComponentCallbacks2.TRIM_MEMORY_RUNNING_LOW ||
            level >= android.content.ComponentCallbacks2.TRIM_MEMORY_UI_HIDDEN
        ) {
            if (::apiClient.isInitialized) {
                apiClient.trimMemory()
            }
            com.antigravity.mobile.data.service.AIAssistCache.clearStepDetailCache()
            com.antigravity.mobile.ui.components.CodeSyntaxHighlighter.trimMemory()
            com.antigravity.mobile.ui.components.MarkdownParser.trimMemory()
            com.antigravity.mobile.ui.components.RichTextRenderCache.trimMemory()
            com.antigravity.mobile.ui.components.AgentEmbedCache.clear()
            com.antigravity.mobile.ui.components.GitHubPRStatusCache.clear()
        }
    }

    override fun onDestroy() {
        com.antigravity.mobile.ui.components.KaTeXRenderEngine.detachFromActivity(this)
        com.antigravity.mobile.ui.components.MermaidRenderEngine.detachFromActivity(this)
        activeNavController = null
        if (::liveActivityManager.isInitialized) {
            liveActivityManager.onBackgroundTaskEnded = null
        }
        // When !isChangingConfigurations, super.onDestroy() invokes ViewModelStore.clear(), which
        // triggers onCleared() on PairingViewModel, ConversationListViewModel (eventsClient.close +
        // routeChangeListener removal), ChatViewModel, and MainSessionViewModel (wsClient.close +
        // draftSyncManager.close + connectionManager.stopMonitoring). During configuration changes,
        // ViewModels and their backing session services stay alive seamlessly.
        super.onDestroy()
    }
}

/**
 * Activity-session scoped dependency graph managed by [ViewModelProvider] so core services
 * survive configuration changes alongside [PairingViewModel], [ConversationListViewModel], and
 * [ChatViewModel], and are torn down cleanly in [onCleared] when the Activity finishes.
 */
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
