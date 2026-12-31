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
import com.antigravity.mobile.ui.screen.TabletDesktopWorkbenchScreen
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

class MainActivity : ComponentActivity() {

    internal lateinit var session: MainSessionViewModel
    internal lateinit var prefs: PreferencesManager
    internal lateinit var connectionManager: ConnectionManager
    internal lateinit var apiClient: ApiClient
    internal lateinit var wsClient: StreamWebSocketClient
    internal lateinit var draftSyncManager: DraftSyncManager

    internal lateinit var pairingViewModel: PairingViewModel
    internal lateinit var conversationListViewModel: ConversationListViewModel
    internal lateinit var chatViewModel: ChatViewModel
    internal lateinit var liveActivityManager: com.antigravity.mobile.data.service.LiveActivityNotificationManager
    internal lateinit var cacheManager: CacheManager
    internal lateinit var gatewayProfileStore: GatewayProfileStore

    internal lateinit var qrScanLauncher: ActivityResultLauncher<Intent>
    internal lateinit var cameraPermissionLauncher: ActivityResultLauncher<String>
    internal lateinit var notificationPermissionLauncher: ActivityResultLauncher<String>
    internal var activeNavController: NavHostController? = null
    private var backgroundTaskEndedCallback: ((String, com.antigravity.mobile.data.model.StreamUpdatePayload) -> Unit)? = null
    internal var pendingCascadeId: String? = null
    internal var pendingOpenQuota: Boolean = false
    internal var pendingQuickAction: HomeScreenQuickAction? = null
    internal var pendingTargetedNewChat: Pair<com.antigravity.mobile.data.service.ControlNewChatTarget?, HomeScreenQuickAction.ChatLaunchAction?>? = null
    internal val dismissModalsTriggerFlow = MutableStateFlow(0)
    internal val openQuotaRequestedFlow = MutableStateFlow(false)
    internal val openNewWorkspaceRequestedFlow = MutableStateFlow(false)
    internal val pendingChatLaunchActionsFlow = MutableStateFlow<Map<String, HomeScreenQuickAction.ChatLaunchAction>>(emptyMap())
    internal val showQuickActionUnpairedAlertFlow = MutableStateFlow(false)
    internal val showAddHostOnboardingSheetFlow = MutableStateFlow(false)
    internal val showAddGatewayManualSheetFlow = MutableStateFlow(false)
    internal val openUnpairedManualSignalFlow = MutableStateFlow(0)
    internal val pendingDeepLinkPairFlow = MutableStateFlow<PairingInfo?>(null)
    internal val showSplitNewConvSheetFlow = MutableStateFlow(false)
    internal val desktopWorkbenchTargetCascadeFlow = MutableStateFlow<String?>(null)
    internal val openGlobalSettingsSignalFlow = MutableStateFlow(0)
    internal val focusHomeSearchSignalFlow = MutableStateFlow(0)
    @Volatile
    internal var isSplitLayoutActive: Boolean = false
    @Volatile
    internal var isDesktopWorkbenchActive: Boolean = false
    @Volatile
    internal var isActivityOverlayBlockingShortcuts: Boolean = false
    internal val hardwareKeyboardCoordinator = com.antigravity.mobile.ui.util.HardwareKeyboardCoordinator()
    private var consumedEscapeDown: Boolean = false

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

        // Capture ViewModel/session locals instead of `this@MainActivity` so ViewModels surviving
        // configuration changes never retain a destroyed Activity reference.
        val sessionRef = session
        val convListVm = conversationListViewModel
        val chatVm = chatViewModel
        pairingViewModel.setPreheatAction {
            convListVm.loadInitialData()
        }
        chatVm.onConversationUpdated = { item ->
            convListVm.upsertConversation(item)
        }
        chatVm.onConversationDeleted = { cid ->
            convListVm.removeConversationLocally(cid)
            if (sessionRef.removeSplitCascade(cid) && sessionRef.splitDetailStack.value.isEmpty) {
                chatVm.detachActiveStreamForRouteExit(cid)
            }
        }
        convListVm.onConversationDeletedFromList = { cid ->
            if (sessionRef.removeSplitCascade(cid) && sessionRef.splitDetailStack.value.isEmpty) {
                chatVm.detachActiveStreamForRouteExit(cid)
            }
        }
        val bgEndedCallback: (String, com.antigravity.mobile.data.model.StreamUpdatePayload) -> Unit = { cid, _ ->
            lifecycleScope.launch(Dispatchers.Main) {
                if (chatViewModel.uiState.value.cascadeId == cid) {
                    chatViewModel.refresh()
                }
            }
        }
        backgroundTaskEndedCallback = bgEndedCallback
        liveActivityManager.onBackgroundTaskEnded = bgEndedCallback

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
            val userBubbleStyle by prefs.userBubbleStyleFlow.collectAsState()
            val localeTags = androidx.compose.ui.platform.LocalConfiguration.current.locales.toLanguageTags()
            val currentLangPref by L10n.currentLangFlow.collectAsState()
            val appLang = remember(localeTags, currentLangPref) { L10n.currentLang }
            val layoutDirection = if (L10n.isRtl(appLang)) LayoutDirection.Rtl else LayoutDirection.Ltr
            LaunchedEffect(layoutDirection) {
                val targetDir = if (layoutDirection == LayoutDirection.Rtl) {
                    android.view.View.LAYOUT_DIRECTION_RTL
                } else {
                    android.view.View.LAYOUT_DIRECTION_LTR
                }
                if (window.decorView.layoutDirection != targetDir) {
                    window.decorView.layoutDirection = targetDir
                }
            }
            CompositionLocalProvider(
                LocalLayoutDirection provides layoutDirection,
                com.antigravity.mobile.ui.util.LocalHardwareKeyboardCoordinator provides hardwareKeyboardCoordinator
            ) {
            AntigravityTheme(themeMode = themeMode, userBubbleStyle = userBubbleStyle) {
                val navController = rememberNavController()
                activeNavController = navController
                val dismissModalsTrigger by dismissModalsTriggerFlow.collectAsState()
                val openQuotaRequested by openQuotaRequestedFlow.collectAsState()
                val openNewWorkspaceRequested by openNewWorkspaceRequestedFlow.collectAsState()
                val pendingChatLaunchActions by pendingChatLaunchActionsFlow.collectAsState()
                val showQuickActionUnpairedAlert by showQuickActionUnpairedAlertFlow.collectAsState()
                val showAddHostOnboardingSheet by showAddHostOnboardingSheetFlow.collectAsState()
                val showAddGatewayManualSheet by showAddGatewayManualSheetFlow.collectAsState()
                val openUnpairedManualSignal by openUnpairedManualSignalFlow.collectAsState()
                val pendingDeepLinkPair by pendingDeepLinkPairFlow.collectAsState()
                val showSplitNewConvSheet by showSplitNewConvSheetFlow.collectAsState()
                val desktopWorkbenchTargetCascade by desktopWorkbenchTargetCascadeFlow.collectAsState()
                val tabletSplitLayoutEnabled by prefs.tabletSplitLayoutEnabledFlow.collectAsState()
                val tabletDesktopWorkbenchEnabled by prefs.tabletDesktopWorkbenchEnabledFlow.collectAsState()
                val isDemoMode by prefs.isDemoModeFlow.collectAsState()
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
                    pendingTargetedNewChat?.let { (target, launchAction) ->
                        pendingTargetedNewChat = null
                        if (target != null) {
                            handleTargetedNewChatDeepLink(target, launchAction = launchAction)
                        } else if (!prefs.isPaired()) {
                            dismissAllModals()
                            showQuickActionUnpairedAlertFlow.value = true
                        } else {
                            openQuickActionPureChat(launchAction = launchAction)
                        }
                    }
                }

                // Keep startDestination stable across theme/language recompositions; explicit
                // navController.navigate(...) handles pairing/unpairing transitions.
                val startDestination = remember { if (prefs.isPaired()) "conversations" else "pair" }
                var chatQuotaSheetTab by remember { mutableStateOf<Int?>(null) }
                var showChatWorkspaceSwitcher by remember { mutableStateOf(false) }
                var showGlobalSettingsSheet by remember { mutableStateOf(false) }
                var openArchivedRequested by remember { mutableStateOf(false) }
                var globalSettingsOpenHostUpdates by remember { mutableStateOf(false) }
                var globalSettingsHostUpdatesProfileId by remember { mutableStateOf<String?>(null) }
                val openGlobalSettings: (Boolean, String?) -> Unit = { openHostUpdates, profileId ->
                    globalSettingsOpenHostUpdates = openHostUpdates
                    globalSettingsHostUpdatesProfileId = profileId
                    showGlobalSettingsSheet = true
                }
                val openGlobalSettingsSignal by openGlobalSettingsSignalFlow.collectAsState()
                val focusHomeSearchSignal by focusHomeSearchSignalFlow.collectAsState()
                LaunchedEffect(openGlobalSettingsSignal) {
                    if (openGlobalSettingsSignal > 0 && prefs.isPaired()) {
                        openGlobalSettings(false, null)
                    }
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
                val usesDesktopWorkbench = TabletSplitLayoutConfig.shouldUseDesktopWorkbench(
                    windowWidthDp = windowWidthDp,
                    windowHeightDp = windowHeightDp,
                    enabled = tabletDesktopWorkbenchEnabled,
                    isPaired = prefs.isPaired(),
                    isDemoMode = isDemoMode
                )
                val usesSplitLayout = !usesDesktopWorkbench && TabletSplitLayoutConfig.shouldUseSplitLayout(
                    windowWidthDp = windowWidthDp,
                    windowHeightDp = windowHeightDp,
                    enabled = tabletSplitLayoutEnabled
                )
                SideEffect {
                    isSplitLayoutActive = usesSplitLayout
                    isDesktopWorkbenchActive = usesDesktopWorkbench
                    isActivityOverlayBlockingShortcuts = showGlobalSettingsSheet ||
                        showSplitNewConvSheet ||
                        showChatWorkspaceSwitcher ||
                        chatQuotaSheetTab != null ||
                        showAddHostOnboardingSheet ||
                        showAddGatewayManualSheet ||
                        showQuickActionUnpairedAlert ||
                        pendingDeepLinkPair != null
                }
                LaunchedEffect(usesDesktopWorkbench) {
                    if (usesDesktopWorkbench && navController.currentDestination?.route?.startsWith("chat/") == true) {
                        navController.popBackStack("conversations", false)
                    }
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
                                    val convItem = conversationListViewModel.getConversation(cascadeId)
                                    val convScheduled = convItem?.isScheduledTask == true
                                    chatViewModel.prepareSession(
                                        cascadeId = cascadeId,
                                        initialTitle = title,
                                        isNewConversation = isNew,
                                        workspaceName = wsName,
                                        isUnread = isUnread,
                                        conversationStatus = status,
                                        draftProject = draftProject,
                                        lastModifiedTime = lastModifiedTime,
                                        isScheduledTask = convScheduled,
                                        expectedStepCount = convItem?.stepCount ?: 0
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
                                        lastModifiedTime = lastModifiedTime,
                                        expectedStepCount = sideConv?.stepCount ?: 0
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
                                        lastModifiedTime = lastModifiedTime,
                                        expectedStepCount = sideConv?.stepCount ?: 0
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

                        if (usesDesktopWorkbench) {
                            TabletDesktopWorkbenchScreen(
                                apiClient = apiClient,
                                prefs = prefs,
                                connectionManager = connectionManager,
                                targetCascadeId = desktopWorkbenchTargetCascade,
                                onConsumeTargetCascadeId = { desktopWorkbenchTargetCascadeFlow.value = null },
                                onExitToNative = { prefs.tabletDesktopWorkbenchEnabled = false },
                                onOpenSettings = { openGlobalSettings(false, null) }
                            )
                        } else if (!usesSplitLayout) {
                            ConversationListScreen(
                                viewModel = conversationListViewModel,
                                onSelectConversation = handleSelectFromList,
                                onNavigateToPair = handleUnpairFromList,
                                onAddGateway = { openAddGatewayOnboardingSheet() },
                                onDirectScan = { launchScannerOrFallback() },
                                onManualPair = { showAddGatewayManualSheetFlow.value = true },
                                dismissModalsTrigger = dismissModalsTrigger,
                                openQuotaRequested = openQuotaRequested,
                                onConsumeOpenQuota = { openQuotaRequestedFlow.value = false },
                                openNewWorkspaceRequested = openNewWorkspaceRequested,
                                onConsumeOpenNewWorkspace = { openNewWorkspaceRequestedFlow.value = false },
                                openArchivedRequested = openArchivedRequested,
                                onConsumeOpenArchived = { openArchivedRequested = false },
                                onSelectSideQuestionFromSearch = handleSelectSideQuestion,
                                externalListState = splitSidebarListState,
                                onOpenSettingsExternal = openGlobalSettings,
                                focusSearchSignal = focusHomeSearchSignal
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
                                                onAddGateway = { openAddGatewayOnboardingSheet() },
                                                onDirectScan = { launchScannerOrFallback() },
                                                onManualPair = { showAddGatewayManualSheetFlow.value = true },
                                                dismissModalsTrigger = dismissModalsTrigger,
                                                openQuotaRequested = openQuotaRequested,
                                                onConsumeOpenQuota = { openQuotaRequestedFlow.value = false },
                                                openNewWorkspaceRequested = openNewWorkspaceRequested,
                                                onConsumeOpenNewWorkspace = { openNewWorkspaceRequestedFlow.value = false },
                                                openArchivedRequested = openArchivedRequested,
                                                onConsumeOpenArchived = { openArchivedRequested = false },
                                                onSelectSideQuestionFromSearch = handleSelectSideQuestion,
                                                isInSplitLayout = true,
                                                selectedConversationId = selectedSidebarId,
                                                externalListState = splitSidebarListState,
                                                onOpenSettingsExternal = openGlobalSettings,
                                                focusSearchSignal = focusHomeSearchSignal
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
                                                    val project = resolveCurrentChatWorkspaceProject()
                                                    prefs.recordLastUsedQuickNewWorkspace(project)
                                                    val draft = conversationListViewModel.createLocalDraftSession(project)
                                                    val draftTitle = if (project.isPureChat) (if (project.isCloud) "云端对话".loc else "新对话".loc) else project.displayName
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
                                val project = resolveCurrentChatWorkspaceProject()
                                prefs.recordLastUsedQuickNewWorkspace(project)
                                val draft = conversationListViewModel.createLocalDraftSession(project)
                                val draftTitle = if (project.isPureChat) (if (project.isCloud) "云端对话".loc else "新对话".loc) else project.displayName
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
                                openAddGatewayOnboardingSheet()
                            },
                            onDismiss = {
                                showGlobalSettingsSheet = false
                                globalSettingsOpenHostUpdates = false
                                globalSettingsHostUpdatesProfileId = null
                            },
                            onLoadModels = { conversationListViewModel.loadModelCatalog(force = true) },
                            onSaveFavoriteModels = { f1, f2 -> conversationListViewModel.saveFavoriteModels(f1, f2) },
                            onSaveOrchestratorExecutorModel = { id -> conversationListViewModel.saveOrchestratorExecutorModel(id) },
                            pluginUIEntrypointStore = conversationListViewModel.pluginUIEntrypointStore,
                            onOpenArchivedConversations = {
                                openArchivedRequested = true
                            }
                        )
                    }
                }

                if (showAddHostOnboardingSheet) {
                    com.antigravity.mobile.ui.components.AddHostOnboardingBottomSheet(
                        onDismiss = { showAddHostOnboardingSheetFlow.value = false },
                        onScanTapped = {
                            showAddHostOnboardingSheetFlow.value = false
                            launchScannerOrFallback()
                        },
                        onManualInputTapped = {
                            showAddHostOnboardingSheetFlow.value = false
                            showAddGatewayManualSheetFlow.value = true
                        }
                    )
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

    internal val isSessionInitialized: Boolean get() = ::session.isInitialized
    internal val isChatViewModelInitialized: Boolean get() = ::chatViewModel.isInitialized

    fun checkNotificationPermission() = checkNotificationPermissionImpl()

    override fun onResume() {
        super.onResume()
        com.antigravity.mobile.data.service.DiagnosticLogStore.markForegroundActive(applicationContext, true)
        if (::prefs.isInitialized && ::apiClient.isInitialized && prefs.isPaired()) {
            FcmTokenManager.syncPermissionStateIfChanged(applicationContext, prefs, apiClient)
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
            val hasDirectCandidate = !prefs.lanServerUrl.isNullOrBlank() ||
                (!prefs.customServerUrl.isNullOrBlank() && ConnectionManager.isPrivateOrTailscaleHost(ConnectionManager.extractHost(prefs.customServerUrl!!)))
            val activeIsPrivateDirect = !prefs.gatewayBaseUrl.isNullOrBlank() &&
                ConnectionManager.isPrivateOrTailscaleHost(ConnectionManager.extractHost(prefs.gatewayBaseUrl!!))
            val hasUnselectedLan = !prefs.lanServerUrl.isNullOrBlank() &&
                !ConnectionManager.isSameEndpoint(prefs.gatewayBaseUrl, prefs.lanServerUrl)
            val needsLanCheck = connectionManager.isDirectWifi && hasUnselectedLan
            val needsRecovery = ::conversationListViewModel.isInitialized && (
                conversationListViewModel.quotaData.value == null ||
                    !conversationListViewModel.linkSnapshot.value.connected
                )
            lifecycleScope.launch(Dispatchers.IO) {
                val vpnChanged = connectionManager.refreshVpnStateIfChanged()
                val needsVpnLanCheck = connectionManager.isVpnActive && !connectionManager.isDirectWifi && hasDirectCandidate && !activeIsPrivateDirect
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

    override fun dispatchKeyEvent(event: android.view.KeyEvent): Boolean {
        if (::prefs.isInitialized) {
            val isBlockedByOverlay = isActivityOverlayBlockingShortcuts ||
                hardwareKeyboardCoordinator.isAnyChildOverlayBlockingGlobal()
            val shortcut = com.antigravity.mobile.data.service.KeyboardShortcutPolicy.resolve(
                action = event.action,
                keyCode = event.keyCode,
                repeatCount = event.repeatCount,
                isCtrlOrMetaPressed = event.isCtrlPressed || event.isMetaPressed,
                isAltPressed = event.isAltPressed,
                isShiftPressed = event.isShiftPressed,
                isPaired = prefs.isPaired(),
                isSplitLayoutActive = isSplitLayoutActive,
                isDesktopWorkbenchActive = isDesktopWorkbenchActive,
                isBlockedByOverlay = isBlockedByOverlay
            )
            if (shortcut != null) {
                when (shortcut) {
                    com.antigravity.mobile.data.service.AppKeyboardShortcut.NEW_CONVERSATION -> {
                        if (isSplitLayoutActive) {
                            if (::conversationListViewModel.isInitialized) {
                                conversationListViewModel.loadProjects()
                            }
                            showSplitNewConvSheetFlow.value = true
                        } else {
                            val nav = activeNavController
                            if (nav?.currentDestination?.route?.startsWith("chat/") == true) {
                                if (isChatViewModelInitialized) {
                                    chatViewModel.detachActiveStreamForRouteExit()
                                }
                                nav.popBackStack("conversations", false)
                            }
                            openNewWorkspaceRequestedFlow.value = true
                        }
                    }
                    com.antigravity.mobile.data.service.AppKeyboardShortcut.OPEN_SETTINGS -> {
                        openGlobalSettingsSignalFlow.value = openGlobalSettingsSignalFlow.value + 1
                    }
                    com.antigravity.mobile.data.service.AppKeyboardShortcut.TOGGLE_SIDEBAR -> {
                        if (isSplitLayoutActive && isSessionInitialized) {
                            session.toggleSplitSidebar()
                        }
                    }
                    com.antigravity.mobile.data.service.AppKeyboardShortcut.FOCUS_SEARCH -> {
                        if (isSplitLayoutActive && isSessionInitialized && !session.splitSidebarVisible.value) {
                            session.setSplitSidebarVisible(true)
                        } else if (!isSplitLayoutActive) {
                            val nav = activeNavController
                            if (nav?.currentDestination?.route?.startsWith("chat/") == true) {
                                if (isChatViewModelInitialized) {
                                    chatViewModel.detachActiveStreamForRouteExit()
                                }
                                nav.popBackStack("conversations", false)
                            }
                        }
                        focusHomeSearchSignalFlow.value = focusHomeSearchSignalFlow.value + 1
                    }
                }
                return true
            }

            if (event.keyCode == android.view.KeyEvent.KEYCODE_ESCAPE &&
                !isDesktopWorkbenchActive &&
                !event.isCtrlPressed &&
                !event.isMetaPressed &&
                !event.isAltPressed &&
                !event.isShiftPressed
            ) {
                when (event.action) {
                    android.view.KeyEvent.ACTION_DOWN -> {
                        if (event.repeatCount != 0) {
                            return if (consumedEscapeDown) true else super.dispatchKeyEvent(event)
                        }
                        consumedEscapeDown = false
                        if (super.dispatchKeyEvent(event)) {
                            consumedEscapeDown = true
                            return true
                        }
                        if (!hardwareKeyboardCoordinator.isActiveComposerComposingOrGrace(event.eventTime) &&
                            hardwareKeyboardCoordinator.handleInWindowEscape()
                        ) {
                            consumedEscapeDown = true
                            return true
                        }
                        return false
                    }
                    android.view.KeyEvent.ACTION_UP -> {
                        if (consumedEscapeDown) {
                            consumedEscapeDown = false
                            return true
                        }
                        return super.dispatchKeyEvent(event)
                    }
                }
            }
        }
        return super.dispatchKeyEvent(event)
    }

    override fun onProvideKeyboardShortcuts(
        data: MutableList<android.view.KeyboardShortcutGroup>?,
        menu: android.view.Menu?,
        deviceId: Int
    ) {
        super.onProvideKeyboardShortcuts(data, menu, deviceId)
        if (data == null || !::prefs.isInitialized || !prefs.isPaired() || isDesktopWorkbenchActive) return

        val generalItems = mutableListOf(
            android.view.KeyboardShortcutInfo(
                "新建会话".loc,
                android.view.KeyEvent.KEYCODE_N,
                android.view.KeyEvent.META_CTRL_ON
            ),
            android.view.KeyboardShortcutInfo(
                "搜索".loc,
                android.view.KeyEvent.KEYCODE_F,
                android.view.KeyEvent.META_CTRL_ON
            )
        )
        if (isSplitLayoutActive) {
            val sidebarVisible = !isSessionInitialized || session.splitSidebarVisible.value
            generalItems.add(
                android.view.KeyboardShortcutInfo(
                    if (sidebarVisible) "收起侧边栏".loc else "展开侧边栏".loc,
                    android.view.KeyEvent.KEYCODE_B,
                    android.view.KeyEvent.META_CTRL_ON
                )
            )
        }
        generalItems.add(
            android.view.KeyboardShortcutInfo(
                "设置".loc,
                android.view.KeyEvent.KEYCODE_COMMA,
                android.view.KeyEvent.META_CTRL_ON
            )
        )
        data.add(android.view.KeyboardShortcutGroup("通用".loc, generalItems))

        val inputItems = listOf(
            android.view.KeyboardShortcutInfo(
                "发送消息".loc,
                android.view.KeyEvent.KEYCODE_ENTER,
                android.view.KeyEvent.META_CTRL_ON
            ),
            android.view.KeyboardShortcutInfo(
                "${"立即发送".loc} / ${"加入队列".loc}",
                android.view.KeyEvent.KEYCODE_ENTER,
                android.view.KeyEvent.META_CTRL_ON or android.view.KeyEvent.META_SHIFT_ON
            ),
            android.view.KeyboardShortcutInfo(
                "关闭".loc,
                android.view.KeyEvent.KEYCODE_ESCAPE,
                0
            )
        )
        data.add(android.view.KeyboardShortcutGroup("输入".loc, inputItems))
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
            val powerManager = getSystemService(android.content.Context.POWER_SERVICE) as? android.os.PowerManager
            val keyguardManager = getSystemService(android.content.Context.KEYGUARD_SERVICE) as? android.app.KeyguardManager
            val hasCallFgs = com.antigravity.mobile.data.service.VoiceCallForegroundService.isSupported &&
                com.antigravity.mobile.data.service.VoiceCallForegroundService.isActiveOrPending
            val keepScreenOffVoice = com.antigravity.mobile.ui.util.VoiceCallManager.shouldKeepFullDuplexOnBackground(
                isScreenOff = powerManager != null && !powerManager.isInteractive,
                isKeyguardLocked = keyguardManager?.isKeyguardLocked == true,
                hasForegroundServiceSupport = hasCallFgs
            )
            com.antigravity.mobile.ui.util.VoiceCallManager.getInstance(applicationContext)
                .onAppBackgrounded(isScreenOff = keepScreenOffVoice)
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
        com.antigravity.mobile.widget.WidgetUpdater.onAppLifecycleTransition(applicationContext)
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
            com.antigravity.mobile.ui.components.GestureGuideCacheStore.trimMemoryIfInitialized()
            com.antigravity.mobile.ui.components.GitHubPRStatusCache.clear()
            com.antigravity.mobile.ui.components.VideoThumbnailCache.trimMemory()
            com.antigravity.mobile.ui.components.AndroidVideoThumbCache.trimMemory()
            com.antigravity.mobile.ui.viewmodel.PendingOptimisticSendStore.trimExpired()
        }
    }

    override fun onDestroy() {
        com.antigravity.mobile.ui.components.KaTeXRenderEngine.detachFromActivity(this)
        com.antigravity.mobile.ui.components.MermaidRenderEngine.detachFromActivity(this)
        activeNavController = null
        if (::liveActivityManager.isInitialized) {
            val ownCallback = backgroundTaskEndedCallback
            if (ownCallback != null && liveActivityManager.onBackgroundTaskEnded === ownCallback) {
                liveActivityManager.onBackgroundTaskEnded = null
            }
        }
        backgroundTaskEndedCallback = null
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
