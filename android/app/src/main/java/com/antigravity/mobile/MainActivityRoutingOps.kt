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

internal fun MainActivity.handleDebugLiveUpdateDemoIntent(intent: Intent?) {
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
internal fun MainActivity.handleShareIntent(intent: Intent?) {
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
    val rawSharedText = if (intent.action == Intent.ACTION_SEND) {
        intent.getCharSequenceExtra(Intent.EXTRA_TEXT)?.toString()?.trim()?.takeIf { it.isNotEmpty() }
    } else null
    // WeChat and file managers often attach the bare `.zip` filename as EXTRA_TEXT alongside EXTRA_STREAM;
    // suppress duplicate archive-title text when file URIs are already being staged.
    val sharedText = if (
        safe.isNotEmpty() &&
        rawSharedText != null &&
        !rawSharedText.contains('\n') &&
        rawSharedText.lowercase().endsWith(".zip")
    ) {
        null
    } else {
        rawSharedText
    }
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
                Toast.makeText(this@handleShareIntent, "无法读取分享的文件".loc, Toast.LENGTH_SHORT).show()
            }
        }
    }
}

internal fun MainActivity.deliverStagedTextToInput(text: String?) {
    val trimmed = text?.trim().orEmpty()
    if (trimmed.isEmpty()) return
    val existing = chatViewModel.inputText.value.trim()
    val combined = if (existing.isEmpty()) trimmed else "$existing\n$trimmed"
    chatViewModel.onInputTextChanged(combined)
}

/** Destination sheet while files are staged; a small pill on the list when the sheet was dismissed. */
@androidx.compose.runtime.Composable
internal fun MainActivity.ShareOverlay(navController: NavHostController) {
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
                val uris = ShareInbox.deliverableUris(this@ShareOverlay)
                if (uris.isNotEmpty()) {
                    chatViewModel.addAttachmentsFromUris(this@ShareOverlay, uris)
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

internal fun MainActivity.isChatCurrentlyVisible(): Boolean {
    val onChatNavRoute = activeNavController?.currentDestination?.route?.startsWith("chat/") == true
    val hasSplitDetail = isSplitLayoutActive && isSessionInitialized && session.splitDetailStack.value.isNotEmpty
    return onChatNavRoute || hasSplitDetail
}

internal fun MainActivity.extractNavChatDestination(entry: androidx.navigation.NavBackStackEntry?): SplitChatDestination? {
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

internal fun MainActivity.openSplitRootConversation(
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
internal fun MainActivity.openChatForShare(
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

internal fun MainActivity.openAddGatewayOnboardingSheet() {
    showAddHostOnboardingSheetFlow.value = true
}

internal fun MainActivity.openManualPairingFallback() {
    if (prefs.isPaired()) {
        showAddGatewayManualSheetFlow.value = true
    } else {
        openUnpairedManualSignalFlow.value = openUnpairedManualSignalFlow.value + 1
    }
}

internal fun MainActivity.launchScannerOrFallback() {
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

internal fun MainActivity.pairAdditionalGateway(info: PairingInfo) {
    showAddHostOnboardingSheetFlow.value = false
    val wasDemoMode = prefs.isDemoMode
    Toast.makeText(this, "正在连接并配对新主机...".loc, Toast.LENGTH_SHORT).show()
    lifecycleScope.launch {
        val pairRes = apiClient.pair(info)
        pairRes.onSuccess {
            if (wasDemoMode) {
                session.clearSplitDetail()
                draftSyncManager.resetForGatewaySwitch()
                draftSyncManager.pullAllOrIncremental(forceFull = true)
                conversationListViewModel.startAutoRefresh()
                conversationListViewModel.loadConversations(force = true)
            }
            FcmTokenManager.refreshAndSyncIfPaired(applicationContext, prefs, apiClient, force = true)
        }.onFailure { err ->
            Toast.makeText(
                this@pairAdditionalGateway,
                "配对失败: %s".loc(err.message ?: "请检查网络和网关".loc),
                Toast.LENGTH_LONG
            ).show()
        }
    }
}

internal fun MainActivity.launchScanner() {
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

internal fun MainActivity.checkNotificationPermissionImpl() {
    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
        if (ContextCompat.checkSelfPermission(this, Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) {
            notificationPermissionLauncher.launch(Manifest.permission.POST_NOTIFICATIONS)
        }
    }
}

internal fun MainActivity.switchGatewayIfNeeded(gatewayId: String?, fallbackCascadeId: String? = null) {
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

internal fun MainActivity.handleDeepLink(intent: Intent) {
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
        val controlRoute = com.antigravity.mobile.data.service.ControlDeepLinkPolicy.parseControlRoute(scheme, host, gwParam)
        if (controlRoute != null) {
            handleControlDeepLinkRoute(controlRoute)
            return
        }
        val quickAction = HomeScreenQuickAction.fromUrlHost(host)
        if (quickAction != null) {
            switchGatewayIfNeeded(gwParam)
            if (quickAction == HomeScreenQuickAction.NEW_CHAT) {
                val target = com.antigravity.mobile.data.service.ControlNewChatTarget.parse(
                    uri.getQueryParameter("target")
                )
                val launchAction = com.antigravity.mobile.data.service.ControlDeepLinkPolicy
                    .parseNewChatAction(uri)
                    ?.toChatLaunchAction()
                if (target != null || launchAction != null) {
                    if (activeNavController == null) {
                        pendingTargetedNewChat = target to launchAction
                    } else if (target != null) {
                        handleTargetedNewChatDeepLink(target, launchAction = launchAction)
                    } else if (!prefs.isPaired()) {
                        dismissAllModals()
                        showQuickActionUnpairedAlertFlow.value = true
                    } else {
                        openQuickActionPureChat(launchAction = launchAction)
                    }
                    return
                }
            }
            handleQuickAction(quickAction)
            return
        }
        if (host == "conversations" || host == "home") {
            switchGatewayIfNeeded(gwParam)
            dismissAllModals()
            if (isSplitLayoutActive && isSessionInitialized) {
                session.setSplitSidebarVisible(true)
            }
            val navController = activeNavController
            if (navController?.currentDestination?.route?.startsWith("chat/") == true) {
                if (isChatViewModelInitialized) {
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

internal fun MainActivity.dismissAllModals() {
    ShareInbox.hideSheet()
    showAddHostOnboardingSheetFlow.value = false
    showAddGatewayManualSheetFlow.value = false
    showQuickActionUnpairedAlertFlow.value = false
    pendingDeepLinkPairFlow.value = null
    dismissModalsTriggerFlow.value = dismissModalsTriggerFlow.value + 1
}

internal fun MainActivity.handleQuickAction(action: HomeScreenQuickAction) {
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

internal fun MainActivity.openQuickActionPureChat(launchAction: HomeScreenQuickAction.ChatLaunchAction?) {
    val navController = activeNavController ?: return
    dismissAllModals()
    if (navController.currentDestination?.route?.startsWith("chat/") == true) {
        if (isChatViewModelInitialized) {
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

internal fun MainActivity.navigateToNewWorkspace() {
    val navController = activeNavController
    if (navController == null || !prefs.isPaired()) {
        pendingQuickAction = HomeScreenQuickAction.NEW_WORKSPACE
        return
    }
    ShareInbox.hideSheet()
    showAddHostOnboardingSheetFlow.value = false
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
        if (isChatViewModelInitialized) {
            chatViewModel.detachActiveStreamForRouteExit()
        }
        navController.popBackStack("conversations", false)
    }
    openNewWorkspaceRequestedFlow.value = true
}

@OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
@androidx.compose.runtime.Composable
internal fun MainActivity.QuickActionUnpairedAlertDialog(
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

internal fun MainActivity.navigateToQuota() {
    val navController = activeNavController
    if (navController == null || !prefs.isPaired()) {
        pendingOpenQuota = true
        return
    }
    ShareInbox.hideSheet()
    if (isSplitLayoutActive && isSessionInitialized && !session.splitSidebarVisible.value) {
        session.setSplitSidebarVisible(true)
    }
    if (navController.currentDestination?.route?.startsWith("chat/") == true) {
        dismissModalsTriggerFlow.value = dismissModalsTriggerFlow.value + 1
        if (isChatViewModelInitialized) {
            chatViewModel.detachActiveStreamForRouteExit()
        }
        navController.popBackStack("conversations", false)
    }
    openQuotaRequestedFlow.value = true
}

internal fun MainActivity.navigateToCascade(cascadeId: String) {
    val navController = activeNavController
    if (navController == null || !prefs.isPaired()) {
        pendingCascadeId = cascadeId
        return
    }

    dismissAllModals()

    if (isDesktopWorkbenchActive) {
        desktopWorkbenchTargetCascadeFlow.value = cascadeId
        conversationListViewModel.markConversationAsRead(cascadeId)
        return
    }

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

internal fun MainActivity.handleControlDeepLinkRoute(
    route: com.antigravity.mobile.data.service.ParsedControlRoute
) {
    if (!prefs.isPaired()) {
        dismissAllModals()
        showQuickActionUnpairedAlertFlow.value = true
        return
    }
    switchGatewayIfNeeded(route.gatewayId)
    val candidates = conversationListViewModel.allConversations().map {
        com.antigravity.mobile.data.service.ControlSessionCandidate.fromConversation(it)
    }
    when (route) {
        is com.antigravity.mobile.data.service.ParsedControlRoute.PendingApproval -> {
            val targetId = com.antigravity.mobile.data.service.ControlDeepLinkPolicy.selectNextPendingApprovalId(candidates)
            if (targetId != null) {
                navigateToCascade(targetId)
            } else {
                conversationListViewModel.loadConversations(force = true)
                Toast.makeText(this, "当前暂无待审批操作".loc, Toast.LENGTH_SHORT).show()
            }
        }
        is com.antigravity.mobile.data.service.ParsedControlRoute.ActiveSession -> {
            val targetId = com.antigravity.mobile.data.service.ControlDeepLinkPolicy.selectActiveSessionId(candidates)
            if (targetId != null) {
                navigateToCascade(targetId)
            } else {
                conversationListViewModel.loadConversations(force = true)
                Toast.makeText(this, "当前暂无活跃会话".loc, Toast.LENGTH_SHORT).show()
            }
        }
    }
}

internal fun MainActivity.handleTargetedNewChatDeepLink(
    target: com.antigravity.mobile.data.service.ControlNewChatTarget,
    launchAction: HomeScreenQuickAction.ChatLaunchAction? = null
) {
    if (!prefs.isPaired()) {
        dismissAllModals()
        showQuickActionUnpairedAlertFlow.value = true
        return
    }
    when (target) {
        com.antigravity.mobile.data.service.ControlNewChatTarget.PURE_CHAT ->
            openQuickActionPureChat(launchAction = launchAction)
        com.antigravity.mobile.data.service.ControlNewChatTarget.PICKER ->
            navigateToNewWorkspace()
        com.antigravity.mobile.data.service.ControlNewChatTarget.DEFAULT_WORKSPACE -> {
            val projects = conversationListViewModel.projects.value.ifEmpty {
                prefs.cachedProjectsJson?.let { raw ->
                    runCatching {
                        com.antigravity.mobile.data.service.JsonConfig.instance.decodeFromString<List<com.antigravity.mobile.data.model.ProjectItem>>(raw)
                    }.getOrNull()
                }.orEmpty()
            }
            val resolved = prefs.resolveQuickNewChatProject(projects)
            if (resolved == null) {
                navigateToNewWorkspace()
            } else if (resolved.isPureChat) {
                openQuickActionPureChat(launchAction = launchAction)
            } else {
                prefs.recordLastUsedQuickNewWorkspace(resolved)
                val navController = activeNavController ?: return
                dismissAllModals()
                if (navController.currentDestination?.route?.startsWith("chat/") == true) {
                    if (isChatViewModelInitialized) {
                        chatViewModel.detachActiveStreamForRouteExit()
                    }
                    navController.popBackStack("conversations", false)
                }
                val draft = conversationListViewModel.createLocalDraftSession(resolved)
                val draftTitle = resolved.displayName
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
                } else {
                    conversationListViewModel.clearReturnedConversation()
                    conversationListViewModel.notifySessionFocus(draft.id)
                    chatViewModel.prepareSession(
                        cascadeId = draft.id,
                        initialTitle = draftTitle,
                        isNewConversation = true,
                        workspaceName = resolved.name,
                        isUnread = false,
                        conversationStatus = ConversationStatus.IDLE,
                        draftProject = resolved,
                        lastModifiedTime = null
                    )
                    runCatching {
                        navController.navigate(
                            buildChatRoute(
                                cascadeId = draft.id,
                                title = draftTitle,
                                isNew = true,
                                isUnread = false,
                                statusName = ConversationStatus.IDLE.name
                            )
                        )
                    }.onFailure {
                        if (launchAction != null) {
                            pendingChatLaunchActionsFlow.value = pendingChatLaunchActionsFlow.value - draft.id
                        }
                    }
                }
            }
        }
    }
}

internal fun MainActivity.resolveCurrentChatWorkspaceProject(): com.antigravity.mobile.data.model.ProjectItem {
    chatViewModel.activeWorkspaceProject?.let { return it }
    val state = chatViewModel.uiState.value
    val conv = state.cascadeId.takeIf { it.isNotBlank() }?.let { conversationListViewModel.getConversation(it) }
    if (conv?.isCloud == true) {
        return com.antigravity.mobile.data.model.ProjectItem.cloudChat()
    }
    if (conv?.isPureChat == true) {
        return com.antigravity.mobile.data.model.ProjectItem.PURE_CHAT
    }
    val projects = conversationListViewModel.projects.value.ifEmpty {
        prefs.cachedProjectsJson?.let { raw ->
            runCatching {
                com.antigravity.mobile.data.service.JsonConfig.instance.decodeFromString<List<com.antigravity.mobile.data.model.ProjectItem>>(raw)
            }.getOrNull()
        }.orEmpty()
    }.filter { !it.archived }

    val itemPid = conv?.projectId?.trim().orEmpty().takeIf { it.isNotEmpty() && it != "outside-of-project" }
    val itemUri = conv?.workspaceUri?.trim().orEmpty()
    if (itemPid != null) {
        projects.firstOrNull { !it.isPureChat && it.rawId == itemPid }?.let { return it }
    }
    if (itemUri.isNotEmpty()) {
        projects.firstOrNull { !it.isPureChat && it.uri == itemUri }?.let { return it }
    }
    if (itemPid != null || itemUri.isNotEmpty()) {
        val wsName = conv?.workspaceName?.takeIf { it.isNotBlank() } ?: state.workspaceName
        val decodedPath = if (itemUri.startsWith("file://", ignoreCase = true)) {
            runCatching { android.net.Uri.parse(itemUri).path.orEmpty() }.getOrDefault("")
        } else {
            ""
        }
        return com.antigravity.mobile.data.model.ProjectItem(
            rawId = itemPid,
            name = wsName.ifBlank { "Workspace" },
            uri = itemUri,
            path = decodedPath,
            isWorkspace = itemUri.isNotEmpty(),
            isVirtual = itemUri.isEmpty() && itemPid != null
        )
    }

    val currentWs = state.workspaceName.trim()
    if (currentWs.isNotEmpty() && !currentWs.equals("Chat", ignoreCase = true)) {
        val nameMatches = projects.filter { !it.isPureChat && (it.name == currentWs || it.displayName == currentWs) }
        if (nameMatches.size == 1) return nameMatches.first()
    }
    return com.antigravity.mobile.data.model.ProjectItem.PURE_CHAT
}


