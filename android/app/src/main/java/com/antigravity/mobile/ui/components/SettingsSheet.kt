package com.antigravity.mobile.ui.components

import android.Manifest
import android.app.Activity
import android.content.ActivityNotFoundException
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.provider.Settings
import android.widget.Toast
import androidx.activity.compose.PredictiveBackHandler
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.tween
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.ContextCompat
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowLeft
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.automirrored.filled.NavigateNext
import androidx.compose.material.icons.automirrored.filled.OpenInNew
import androidx.compose.material.icons.automirrored.filled.VolumeUp
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.input.pointer.PointerEventPass
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.Layout
import androidx.compose.ui.layout.layoutId
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.platform.LocalLifecycleOwner
import androidx.compose.ui.unit.LayoutDirection
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.ExternalPushChannel
import com.antigravity.mobile.data.model.HookEntrySummaryDto
import com.antigravity.mobile.data.model.HooksListResponseDto
import com.antigravity.mobile.data.model.ModelDefaults
import com.antigravity.mobile.data.model.ModelOption
import com.antigravity.mobile.data.model.ModelsResponse
import com.antigravity.mobile.data.service.AlertSoundCategory
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.AppReleaseInfo
import com.antigravity.mobile.data.service.AppUpdateInstaller
import com.antigravity.mobile.data.service.AppUpdateParser
import com.antigravity.mobile.data.service.AppUpdateState
import com.antigravity.mobile.data.service.ConnectionManager
import com.antigravity.mobile.data.service.DemoGateway
import com.antigravity.mobile.data.service.LiveUpdateSupport
import com.antigravity.mobile.data.service.PushChannelsDispatcher
import com.antigravity.mobile.data.service.PushChannelsFetchResult
import com.antigravity.mobile.data.service.DiagnosticHopResult
import com.antigravity.mobile.data.service.E2eeCrypto
import com.antigravity.mobile.data.service.ErrorDiagnostics
import com.antigravity.mobile.data.service.GatewayRouteKind
import com.antigravity.mobile.data.service.LinkHealth
import com.antigravity.mobile.data.service.LinkHealthState
import com.antigravity.mobile.data.service.LinkSnapshot
import com.antigravity.mobile.data.service.NotificationChannelManager
import com.antigravity.mobile.data.service.NotificationSoundOption
import com.antigravity.mobile.data.service.NotificationSoundPlayer
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.data.service.UpstreamLaunchCapability
import com.antigravity.mobile.data.service.UpstreamLaunchOutcome
import com.antigravity.mobile.data.service.clearAIAssistLogs
import com.antigravity.mobile.data.service.fetchAIAssistLogs
import com.antigravity.mobile.data.service.fetchDesktopUpdateStatus
import com.antigravity.mobile.data.service.fetchFileTransferLimits
import com.antigravity.mobile.data.service.fetchGatewaySelfUpdateStatus
import com.antigravity.mobile.data.service.fetchLifecycleHooks
import com.antigravity.mobile.data.service.fetchPermissionSettings
import com.antigravity.mobile.data.service.toggleLifecycleHook
import com.antigravity.mobile.data.service.updateFileTransferLimits
import com.antigravity.mobile.data.service.updatePermissionPreset
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.modelProviderAccent
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.rememberHaptic
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put


internal fun resolveAppShareUrl(): String {
    // 统一按当前语言指向官网 OG 落地页（direct / play 均合规；待 play 变体正式上架 Google Play 后可在此按渠道覆写）
    return when (L10n.currentLang) {
        L10n.AppLang.ZH -> "https://multigravity.app/zh.html"
        L10n.AppLang.ZH_HANT -> "https://multigravity.app/zh-hant.html"
        L10n.AppLang.JA -> "https://multigravity.app/ja.html"
        L10n.AppLang.EN, L10n.AppLang.TR, L10n.AppLang.VI, L10n.AppLang.KO, L10n.AppLang.PT_BR, L10n.AppLang.RU, L10n.AppLang.ES, L10n.AppLang.DE, L10n.AppLang.FR, L10n.AppLang.ID, L10n.AppLang.TH, L10n.AppLang.IT, L10n.AppLang.PL, L10n.AppLang.AR, L10n.AppLang.UK, L10n.AppLang.HE, L10n.AppLang.MS -> "https://multigravity.app/"
    }
}

internal fun shareMultigravityApp(context: Context) {
    val shareUrl = resolveAppShareUrl()
    val shareMessage = "推荐 Multigravity —— Google Antigravity 原生移动客户端，支持实时审批、任务进度与额度监控".loc
    val shareBody = "$shareMessage\n$shareUrl"
    val sendIntent = Intent(Intent.ACTION_SEND).apply {
        type = "text/plain"
        putExtra(Intent.EXTRA_SUBJECT, "Multigravity")
        putExtra(Intent.EXTRA_TEXT, shareBody)
    }
    try {
        val chooser = Intent.createChooser(sendIntent, "分享此应用".loc).apply {
            if (context !is Activity) {
                addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            }
        }
        context.startActivity(chooser)
    } catch (_: ActivityNotFoundException) {
        val clipboard = context.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager
        clipboard?.setPrimaryClip(ClipData.newPlainText("Multigravity", shareUrl))
        Toast.makeText(context, "已复制分享链接".loc, Toast.LENGTH_SHORT).show()
    }
}

internal fun openExternalUrl(context: Context, url: String) {
    val clean = url.trim()
    if (!com.antigravity.mobile.ui.util.InAppBrowserUtils.isSafeBrowserUrl(clean)) return
    val intent = Intent(Intent.ACTION_VIEW, Uri.parse(clean)).apply {
        if (context !is Activity) {
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        }
    }
    try {
        context.startActivity(intent)
    } catch (_: ActivityNotFoundException) {
        val clipboard = context.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager
        clipboard?.setPrimaryClip(ClipData.newPlainText("URL", clean))
        Toast.makeText(context, "已复制链接".loc, Toast.LENGTH_SHORT).show()
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SettingsSheet(
    prefs: PreferencesManager,
    onThemeModeChange: (String) -> Unit,
    onUnpair: () -> Unit,
    onDismiss: () -> Unit,
    modifier: Modifier = Modifier,
    connectionManager: ConnectionManager? = null,
    linkSnapshot: LinkSnapshot? = null,
    onReconnectEvents: (() -> Unit)? = null,
    onRunLinkProbe: (suspend () -> List<DiagnosticHopResult>)? = null,
    onProbeUpstreamLaunch: (suspend () -> UpstreamLaunchCapability)? = null,
    onLaunchUpstream: (suspend (targetHint: String?, onStatusUpdate: (String) -> Unit) -> UpstreamLaunchOutcome)? = null,
    onUpstreamLaunched: (() -> Unit)? = null,
    onCreateAutomationWithPrompt: (() -> Unit)? = null,
    onHandoffGatewayUpgradeToAgent: ((String) -> Unit)? = null,
    openHostUpdatesDirectly: Boolean = false,
    initialHostUpdatesProfileId: String? = null,
    onLoadModels: suspend () -> Result<ModelsResponse> = { Result.failure(IllegalStateException("未提供模型目录".loc)) },
    onSaveFavoriteModels: ((String, String) -> Unit)? = null,
    onSaveOrchestratorExecutorModel: ((String) -> Unit)? = null,
    onAddGateway: (() -> Unit)? = null,
    pluginUIEntrypointStore: com.antigravity.mobile.data.service.PluginUIEntrypointStore = com.antigravity.mobile.data.service.PluginUIEntrypointStore.shared,
    onOpenArchivedConversations: (() -> Unit)? = null
) {
    var showUnpairAlert by remember { mutableStateOf(false) }
    var showClearCacheAlert by remember { mutableStateOf(false) }
    var showMcpSkillsSheet by remember { mutableStateOf(false) }
    var mcpSkillsInitialTab by remember { mutableStateOf(McpSkillsTab.MCP) }
    var showLicensesDialog by remember { mutableStateOf(false) }
    var alertPrefs by remember {
        mutableStateOf(
            if (!prefs.isPaired() || DemoGateway.isEnabled) {
                ApiClient.AlertPreferencesPayload(
                    supportsTaskApproval = true,
                    supportsTaskError = true
                )
            } else {
                ApiClient.AlertPreferencesPayload()
            }
        )
    }
    var alertPrefsError by remember { mutableStateOf<String?>(null) }
    var pushChannels by remember { mutableStateOf<List<ExternalPushChannel>>(emptyList()) }
    var pushChannelsLoading by remember { mutableStateOf(false) }
    var pushChannelsSupported by remember { mutableStateOf(true) }
    var pushChannelsLoadedOnce by remember { mutableStateOf(false) }
    var pushChannelsError by remember { mutableStateOf<String?>(null) }
    var pushChannelsStatusBanner by remember { mutableStateOf<String?>(null) }
    var pushChannelsFetchGen by remember { mutableIntStateOf(0) }
    var pushChannelsFetchJob by remember { mutableStateOf<Job?>(null) }
    var togglingPushChannelIds by remember { mutableStateOf<Set<String>>(emptySet()) }
    var editingPushChannel by remember { mutableStateOf<ExternalPushChannel?>(null) }
    var pushEditorBusy by remember { mutableStateOf(false) }
    var pushEditorDeleteSignal by remember { mutableIntStateOf(0) }
    val aiAssistStatus by com.antigravity.mobile.data.service.AIAssistCache.statusFlow.collectAsState()
    var aiAssistSyncError by remember { mutableStateOf<String?>(null) }
    var desktopUpdateStatus by remember { mutableStateOf<com.antigravity.mobile.data.model.DesktopUpdateStatus?>(null) }
    var gatewayUpdateStatus by remember { mutableStateOf<com.antigravity.mobile.data.model.GatewaySelfUpdateStatus?>(null) }
    var hostUpdatesTargetProfileId by remember {
        mutableStateOf(
            initialHostUpdatesProfileId
                ?: com.antigravity.mobile.data.service.GatewayProfileStore.sharedOrNull()?.activeProfileId
        )
    }
    var hostUpdatesRefreshSignal by remember { mutableIntStateOf(0) }
    var isHostUpdatesBusy by remember { mutableStateOf(false) }
    var navStack by remember {
        val initEntries = if (openHostUpdatesDirectly && prefs.isPaired() && !prefs.isDemoMode) {
            listOf(SettingsSubpage.MAIN, SettingsSubpage.HOST_UPDATES)
        } else {
            listOf(SettingsSubpage.MAIN)
        }
        mutableStateOf(SettingsNavStack(initEntries))
    }
    var lastRenderedDepth by remember { mutableIntStateOf(navStack.depth) }
    val activeLang = L10n.currentLang
    LaunchedEffect(activeLang) {
        if (activeLang == L10n.AppLang.EN &&
            (navStack.current == SettingsSubpage.SMART_TRANSLATION ||
                navStack.current == SettingsSubpage.SMART_TRANSLATION_ENGINE ||
                navStack.current == SettingsSubpage.AI_ASSIST_LOGS)
        ) {
            navStack = SettingsNavStack(listOf(SettingsSubpage.MAIN))
        }
    }
    val sheetScope = rememberCoroutineScope()
    val context = LocalContext.current
    val permPrefs = remember { context.getSharedPreferences("antigravity_tips", Context.MODE_PRIVATE) }
    var permMode by remember {
        val saved = permPrefs.getString("cached_permission_preset", "strict") ?: "strict"
        mutableStateOf(com.antigravity.mobile.data.model.PermissionStateResponse.canonicalMode(saved))
    }
    var permShowSandboxLabels by remember { mutableStateOf(true) }
    var permSyncError by remember { mutableStateOf<String?>(null) }

    fun applyGlobalPermissionMode(key: String) {
        val prev = permMode
        permMode = key
        permSyncError = null
        permPrefs.edit().putString("cached_permission_preset", key).apply()
        sheetScope.launch {
            val res = ApiClient.defaultInstance?.updatePermissionPreset(key)
            if (res != null && res.isSuccess) {
                val state = res.getOrThrow()
                val resolved = state.effectiveGlobalMode
                permMode = resolved
                permShowSandboxLabels = state.showSandboxLabels
                permPrefs.edit().putString("cached_permission_preset", resolved).apply()
            } else if (res != null) {
                permMode = prev
                permPrefs.edit().putString("cached_permission_preset", prev).apply()
                permSyncError = res.exceptionOrNull()?.message ?: "权限设置更新失败".loc
            }
        }
    }

    fun invalidateInflightPushChannelsFetch() {
        pushChannelsFetchGen++
        pushChannelsFetchJob?.cancel()
        pushChannelsFetchJob = null
        pushChannelsLoading = false
    }

    fun refreshPushChannels() {
        if (!prefs.isPaired() && !DemoGateway.isEnabled) return
        pushChannelsFetchJob?.cancel()
        val gen = ++pushChannelsFetchGen
        pushChannelsLoading = true
        pushChannelsFetchJob = sheetScope.launch {
            val result = PushChannelsDispatcher.fetch()
            if (gen != pushChannelsFetchGen) return@launch
            pushChannelsLoading = false
            pushChannelsLoadedOnce = true
            when (result) {
                is PushChannelsFetchResult.Success -> {
                    pushChannels = result.channels
                    pushChannelsSupported = true
                    pushChannelsError = null
                }
                PushChannelsFetchResult.UnsupportedGateway -> {
                    pushChannels = emptyList()
                    pushChannelsSupported = false
                    pushChannelsError = null
                }
                is PushChannelsFetchResult.Error -> pushChannelsError = result.message
            }
        }
    }

    val handleToggleAlertPref: (String, Boolean) -> Unit = { key, value ->
        val prev = alertPrefs
        alertPrefs = prev.withUpdated(key, value)
        alertPrefsError = null
        if (prefs.isPaired() && !DemoGateway.isEnabled) {
            sheetScope.launch {
                val res = ApiClient.defaultInstance?.updateAlertPreference(key, value)
                if (res != null && res.isSuccess) {
                    val decoded = res.getOrThrow()
                    val unsupported = (key == "task_approval" && !decoded.supportsTaskApproval) ||
                        (key == "task_error" && !decoded.supportsTaskError) ||
                        (key.startsWith("desktop_") && !decoded.supportsDesktopActiveMute) ||
                        (key == "mute_app_push_when_external_active" && !decoded.supportsMuteAppPushWhenExternalActive)
                    if (unsupported) {
                        alertPrefs = prev
                        alertPrefsError = alertPrefUnsupportedGatewayError()
                    } else {
                        alertPrefs = decoded
                    }
                } else {
                    alertPrefs = prev
                    alertPrefsError = alertPrefSyncFailedError()
                }
            }
        }
    }

    LaunchedEffect(Unit) {
        com.antigravity.mobile.data.service.GatewaySwitcher.switchEvents.collect {
            desktopUpdateStatus = null
            gatewayUpdateStatus = null
        }
    }

    LaunchedEffect(Unit) {
        if (prefs.isPaired()) {
            val taskEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
            val gwStore = com.antigravity.mobile.data.service.GatewayProfileStore.sharedOrNull()
            val taskProfileId = gwStore?.activeProfileId
            val multiCtx = if (gwStore != null && gwStore.hasMultipleGateways && taskProfileId != null) {
                gwStore.requestContext(taskProfileId)
            } else {
                null
            }
            launch {
                ApiClient.defaultInstance?.fetchPermissionSettings()?.onSuccess {
                    if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != taskEpoch) return@onSuccess
                    permMode = it.effectiveGlobalMode
                    permShowSandboxLabels = it.showSandboxLabels
                    permPrefs.edit().putString("cached_permission_preset", it.effectiveGlobalMode).apply()
                }
            }
            launch {
                ApiClient.defaultInstance?.fetchAlertPreferences()?.onSuccess {
                    if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != taskEpoch) return@onSuccess
                    alertPrefs = it
                }
            }
            launch {
                com.antigravity.mobile.data.service.AIAssistCache.refresh(ApiClient.defaultInstance)
            }
            launch {
                ApiClient.defaultInstance?.fetchDesktopUpdateStatus(context = multiCtx)?.onSuccess {
                    if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != taskEpoch) return@onSuccess
                    if (taskProfileId != null && gwStore?.activeProfileId != taskProfileId) return@onSuccess
                    desktopUpdateStatus = it
                }
            }
            launch {
                ApiClient.defaultInstance?.fetchGatewaySelfUpdateStatus(
                    refresh = false,
                    channel = com.antigravity.mobile.data.service.GatewayVersionGuard.effectivePreferredGatewayChannel(),
                    context = multiCtx
                )?.onSuccess {
                    if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != taskEpoch) return@onSuccess
                    if (taskProfileId != null && gwStore?.activeProfileId != taskProfileId) return@onSuccess
                    gatewayUpdateStatus = it
                    com.antigravity.mobile.data.service.GatewayVersionGuard.observeSelfUpdateStatus(
                        status = it,
                        context = context,
                        prefs = prefs,
                        expectedEpoch = taskEpoch,
                        expectedProfileId = taskProfileId
                    )
                }
            }
        }
    }

    val colors = AntigravityTheme.colors
    val focusManager = LocalFocusManager.current
    val resolvedConnectionManager = connectionManager ?: remember(context) {
        com.antigravity.mobile.data.service.GatewayProfileStore.sharedOrNull()?.runtimeConnectionManager()
            ?: ConnectionManager(context.applicationContext)
    }
    val currentThemeMode by prefs.themeModeFlow.collectAsState()

    val openProgress = remember { Animatable(0f) }
    val dismissPreviewProgress = remember { Animatable(0f) }
    val topEnterProgress = remember { Animatable(1f) }
    val popProgress = remember { Animatable(0f) }
    var isDismissing by remember { mutableStateOf(false) }
    var isPopCommitting by remember { mutableStateOf(false) }
    var popJob by remember { mutableStateOf<Job?>(null) }

    LaunchedEffect(Unit) {
        openProgress.animateTo(
            targetValue = 1f,
            animationSpec = tween(durationMillis = 260, easing = FastOutSlowInEasing)
        )
    }

    LaunchedEffect(navStack.depth) {
        if (navStack.depth > lastRenderedDepth) {
            popProgress.snapTo(0f)
            topEnterProgress.snapTo(0f)
            lastRenderedDepth = navStack.depth
            topEnterProgress.animateTo(
                targetValue = 1f,
                animationSpec = tween(durationMillis = 250, easing = FastOutSlowInEasing)
            )
        } else {
            lastRenderedDepth = navStack.depth
        }
    }

    fun dismissWithAnimation() {
        if (isDismissing) return
        isDismissing = true
        focusManager.clearFocus()
        popJob?.cancel()
        sheetScope.launch {
            openProgress.animateTo(
                targetValue = 0f,
                animationSpec = tween(durationMillis = 210, easing = FastOutSlowInEasing)
            )
            onDismiss()
        }
    }

    val openSubpage: (SettingsSubpage) -> Unit = { target ->
        if (!isDismissing) {
            focusManager.clearFocus()
            if (isPopCommitting) {
                popJob?.cancel()
                val popped = navStack.pop()
                navStack = popped.nextStack
                lastRenderedDepth = navStack.depth
                isPopCommitting = false
            }
            val next = navStack.push(target)
            if (next != navStack) {
                navStack = next
            }
        }
    }

    fun commitPopAnimated(fromProgress: Float? = null) {
        if (isDismissing) return
        focusManager.clearFocus()
        if (!navStack.canPop) {
            dismissWithAnimation()
            return
        }
        if (isPopCommitting) return
        isPopCommitting = true
        popJob?.cancel()
        popJob = sheetScope.launch {
            try {
                val startProgress = fromProgress ?: (1f - (topEnterProgress.value - popProgress.value).coerceIn(0f, 1f))
                topEnterProgress.snapTo(1f)
                popProgress.snapTo(startProgress.coerceIn(0f, 1f))
                val remaining = (1f - popProgress.value).coerceIn(0f, 1f)
                val durationMs = (remaining * 230f).toInt().coerceIn(80, 230)
                popProgress.animateTo(
                    targetValue = 1f,
                    animationSpec = tween(durationMillis = durationMs, easing = FastOutSlowInEasing)
                )
                val res = navStack.pop()
                navStack = res.nextStack
                lastRenderedDepth = navStack.depth
                topEnterProgress.snapTo(1f)
                popProgress.snapTo(0f)
            } finally {
                isPopCommitting = false
            }
        }
    }

    val latestNavStack by rememberUpdatedState(navStack)
    val latestPushEditorBusy by rememberUpdatedState(pushEditorBusy)
    val keyboardCoordinator = com.antigravity.mobile.ui.util.LocalHardwareKeyboardCoordinator.current
    DisposableEffect(keyboardCoordinator) {
        if (keyboardCoordinator == null) {
            onDispose {}
        } else {
            val handler: () -> Boolean = {
                if (isDismissing) {
                    true
                } else {
                    val editorLocked = latestNavStack.current == SettingsSubpage.EXTERNAL_PUSH_CHANNEL_EDITOR && latestPushEditorBusy
                    if (!editorLocked) {
                        if (latestNavStack.canPop) {
                            commitPopAnimated(fromProgress = 0f)
                        } else {
                            dismissWithAnimation()
                        }
                    }
                    true
                }
            }
            keyboardCoordinator.settingsEscapeHandler = handler
            onDispose {
                if (keyboardCoordinator.settingsEscapeHandler === handler) {
                    keyboardCoordinator.settingsEscapeHandler = null
                }
            }
        }
    }
    PredictiveBackHandler(enabled = !isDismissing) { backEvents ->
        val editorLocked = latestNavStack.current == SettingsSubpage.EXTERNAL_PUSH_CHANNEL_EDITOR && latestPushEditorBusy
        val poppingSubpage = latestNavStack.canPop
        var sawProgress = false
        try {
            backEvents.collect { event ->
                if (editorLocked) return@collect
                sawProgress = true
                val p = event.progress.coerceIn(0f, 1f)
                if (poppingSubpage) {
                    topEnterProgress.snapTo(1f)
                    popProgress.snapTo(p)
                } else {
                    dismissPreviewProgress.snapTo(p)
                }
            }
            if (editorLocked) return@PredictiveBackHandler
            if (poppingSubpage) {
                commitPopAnimated(fromProgress = if (sawProgress) popProgress.value else 0f)
            } else {
                dismissWithAnimation()
            }
        } catch (_: CancellationException) {
            if (editorLocked) return@PredictiveBackHandler
            if (poppingSubpage) {
                sheetScope.launch {
                    popProgress.animateTo(
                        targetValue = 0f,
                        animationSpec = tween(durationMillis = 180, easing = FastOutSlowInEasing)
                    )
                }
            } else {
                sheetScope.launch {
                    dismissPreviewProgress.animateTo(
                        targetValue = 0f,
                        animationSpec = tween(durationMillis = 180, easing = FastOutSlowInEasing)
                    )
                }
            }
        }
    }

    val topGap = WindowInsets.statusBars.union(WindowInsets.displayCutout)
        .asPaddingValues()
        .calculateTopPadding() + 8.dp

    BoxWithConstraints(
        modifier = modifier.fillMaxSize()
    ) {
        val heightPx = constraints.maxHeight.toFloat()

        // Full-screen touch-absorbing scrim; tapping the exposed topGap strip (or side margins on tablet) closes Settings cleanly.
        val isWideSettingsViewport = maxWidth >= 700.dp
        val maxScrimAlpha = if (isWideSettingsViewport) 0.56f else 0.36f
        Box(
            modifier = Modifier
                .fillMaxSize()
                .background(
                    Color.Black.copy(
                        alpha = (maxScrimAlpha * openProgress.value * (1f - dismissPreviewProgress.value * 0.4f))
                            .coerceIn(0f, maxScrimAlpha)
                    )
                )
                .clickable(
                    interactionSource = remember { MutableInteractionSource() },
                    indication = null,
                    onClick = { dismissWithAnimation() }
                )
        )

        // In-window TallSheet card: zero AnchoredDraggableState / zero nested-scroll collapse.
        val sheetShape = RoundedCornerShape(topStart = 16.dp, topEnd = 16.dp)
        Column(
            modifier = Modifier
                .align(Alignment.BottomCenter)
                .then(
                    if (isWideSettingsViewport) {
                        Modifier
                            .widthIn(max = 680.dp)
                            .fillMaxHeight()
                            .fillMaxWidth()
                    } else {
                        Modifier.fillMaxSize()
                    }
                )
                .padding(top = topGap)
                .graphicsLayer {
                    val slideY = heightPx * (1f - openProgress.value) +
                        heightPx * 0.14f * dismissPreviewProgress.value
                    translationY = slideY
                    val s = 1f - 0.03f * dismissPreviewProgress.value
                    scaleX = s
                    scaleY = s
                }
                .clip(sheetShape)
                .then(
                    if (isWideSettingsViewport) {
                        Modifier.border(0.8.dp, colors.border, sheetShape)
                    } else {
                        Modifier
                    }
                )
                .background(colors.background)
                .clickable(
                    interactionSource = remember { MutableInteractionSource() },
                    indication = null,
                    onClick = {}
                )
                .imePadding()
        ) {
            Spacer(modifier = Modifier.height(12.dp))

            // Scroll-preserving multi-level navigation stack (L1 -> L2 -> L3 -> ...)
            BoxWithConstraints(
                modifier = Modifier
                    .fillMaxWidth()
                    .weight(1f)
                    .clipToBounds()
            ) {
                val widthPx = constraints.maxWidth.toFloat()
                val entries = navStack.entries
                val lastIndex = entries.lastIndex
                val isAwaitingPushAnim = navStack.depth > lastRenderedDepth
                val effectiveProgress = if (isAwaitingPushAnim) {
                    0f
                } else {
                    (topEnterProgress.value - popProgress.value).coerceIn(0f, 1f)
                }

                val navIsRtl = LocalLayoutDirection.current == LayoutDirection.Rtl
                val navDirSign = if (navIsRtl) -1f else 1f
                entries.forEachIndexed { index, page ->
                    key(page) {
                        val isTop = index == lastIndex
                        val isImmediateParent = lastIndex > 0 && index == lastIndex - 1
                        val isHiddenAncestor = index < lastIndex - 1

                        val isLockedPushEditor = page == SettingsSubpage.EXTERNAL_PUSH_CHANNEL_EDITOR && pushEditorBusy
                        val dragModifier = if (isTop && lastIndex > 0 && !isLockedPushEditor) {
                            Modifier.pointerInput(page, widthPx, heightPx, navIsRtl) {
                                val policy = resolveSettingsSwipeBackPolicy(
                                    page = page,
                                    systemTouchSlopPx = viewConfiguration.touchSlop,
                                    density = this.density
                                )
                                awaitEachGesture {
                                    val down = awaitFirstDown(requireUnconsumed = false)
                                    if (isDismissing || isPopCommitting) return@awaitEachGesture
                                    val downPos = down.position
                                    if (!isSettingsSwipeBackStartAllowed(page = page, startY = downPos.y, heightPx = heightPx)) {
                                        return@awaitEachGesture
                                    }

                                    var locked = false
                                    var lockOriginX = downPos.x
                                    var latestDragPx = 0f

                                    while (true) {
                                        val event = awaitPointerEvent(PointerEventPass.Main)
                                        if (event.changes.count { it.pressed } > 1) {
                                            return@awaitEachGesture
                                        }
                                        val change = event.changes.firstOrNull { it.id == down.id } ?: return@awaitEachGesture
                                        if (!change.pressed || change.isConsumed || isDismissing || isPopCommitting) {
                                            return@awaitEachGesture
                                        }
                                        val signedDx = (change.position.x - downPos.x) * navDirSign
                                        val totalDy = change.position.y - downPos.y
                                        when (
                                            classifySettingsSwipeBackLock(
                                                signedDx = signedDx,
                                                totalDy = totalDy,
                                                policy = policy
                                            )
                                        ) {
                                            SettingsSwipeBackLock.LOCK_BACK -> {
                                                locked = true
                                                lockOriginX = downPos.x + navDirSign * policy.horizontalSlopPx
                                                latestDragPx = ((change.position.x - lockOriginX) * navDirSign)
                                                    .coerceIn(0f, widthPx)
                                                change.consume()
                                                break
                                            }
                                            SettingsSwipeBackLock.YIELD -> return@awaitEachGesture
                                            SettingsSwipeBackLock.UNDECIDED -> Unit
                                        }
                                    }

                                    if (!locked) return@awaitEachGesture

                                    var dragSyncJob: Job? = null
                                    fun syncDragProgress(dragPx: Float) {
                                        if (widthPx <= 0f) return
                                        val targetProgress = (dragPx / widthPx).coerceIn(0f, 1f)
                                        dragSyncJob?.cancel()
                                        dragSyncJob = sheetScope.launch {
                                            topEnterProgress.snapTo(1f)
                                            popProgress.snapTo(targetProgress)
                                        }
                                    }

                                    syncDragProgress(latestDragPx)

                                    var cancelled = false
                                    try {
                                        while (true) {
                                            val event = awaitPointerEvent(PointerEventPass.Main)
                                            val change = event.changes.firstOrNull { it.id == down.id }
                                            if (change == null) {
                                                cancelled = true
                                                break
                                            }
                                            if (!change.pressed) {
                                                change.consume()
                                                break
                                            }
                                            if (change.isConsumed || isDismissing || isPopCommitting) {
                                                cancelled = true
                                                break
                                            }
                                            latestDragPx = ((change.position.x - lockOriginX) * navDirSign)
                                                .coerceIn(0f, widthPx)
                                            change.consume()
                                            syncDragProgress(latestDragPx)
                                        }
                                    } catch (e: CancellationException) {
                                        cancelled = true
                                        throw e
                                    } finally {
                                        dragSyncJob?.cancel()
                                        dragSyncJob = null
                                        val finalProgress = if (widthPx > 0f) {
                                            (latestDragPx / widthPx).coerceIn(0f, 1f)
                                        } else {
                                            0f
                                        }
                                        if (!cancelled && shouldCommitSettingsSwipeBack(latestDragPx, widthPx, policy)) {
                                            commitPopAnimated(fromProgress = finalProgress)
                                        } else if (!isDismissing && !isPopCommitting) {
                                            sheetScope.launch {
                                                popProgress.animateTo(
                                                    targetValue = 0f,
                                                    animationSpec = tween(durationMillis = 180, easing = FastOutSlowInEasing)
                                                )
                                            }
                                        }
                                    }
                                }
                            }
                        } else {
                            Modifier
                        }

                        Box(
                            modifier = Modifier
                                .fillMaxSize()
                                .then(dragModifier)
                                .graphicsLayer {
                                    translationX = navDirSign * when {
                                        lastIndex == 0 -> 0f
                                        isTop -> widthPx * (1f - effectiveProgress)
                                        isImmediateParent -> -0.28f * widthPx * effectiveProgress
                                        else -> -0.28f * widthPx
                                    }
                                    alpha = if (isHiddenAncestor) 0f else 1f
                                }
                                .background(colors.background)
                                .clickable(
                                    interactionSource = remember { MutableInteractionSource() },
                                    indication = null,
                                    onClick = {}
                                )
                        ) {
                            Column(modifier = Modifier.fillMaxSize()) {
                                val headerTrailing: (@Composable BoxScope.() -> Unit)? = when (page) {
                                    SettingsSubpage.MAIN -> {
                                        {
                                            IconButton(
                                                onClick = { dismissWithAnimation() },
                                                modifier = Modifier
                                                    .align(Alignment.CenterEnd)
                                                    .size(34.dp)
                                            ) {
                                                Icon(
                                                    imageVector = Icons.Default.Close,
                                                    contentDescription = "关闭".loc,
                                                    tint = colors.textSecondary,
                                                    modifier = Modifier.size(20.dp)
                                                )
                                            }
                                        }
                                    }
                                    SettingsSubpage.HOST_UPDATES -> {
                                        {
                                            IconButton(
                                                onClick = {
                                                    if (!isHostUpdatesBusy) {
                                                        hostUpdatesRefreshSignal++
                                                    }
                                                },
                                                enabled = !isHostUpdatesBusy,
                                                modifier = Modifier
                                                    .align(Alignment.CenterEnd)
                                                    .size(34.dp)
                                            ) {
                                                Icon(
                                                    imageVector = Icons.Default.Refresh,
                                                    contentDescription = "刷新".loc,
                                                    tint = if (isHostUpdatesBusy) colors.textMuted else colors.accentBlue,
                                                    modifier = Modifier.size(20.dp)
                                                )
                                            }
                                        }
                                    }
                                    SettingsSubpage.EXTERNAL_PUSH_CHANNELS -> {
                                        if (pushChannelsSupported && (prefs.isPaired() || DemoGateway.isEnabled)) {
                                            {
                                                Text(
                                                    text = "+ ${"添加".loc}",
                                                    color = colors.accentBlue,
                                                    fontSize = 15.sp,
                                                    fontWeight = FontWeight.Medium,
                                                    maxLines = 1,
                                                    modifier = Modifier
                                                        .align(Alignment.CenterEnd)
                                                        .clip(RoundedCornerShape(8.dp))
                                                        .clickable {
                                                            editingPushChannel = null
                                                            pushEditorDeleteSignal = 0
                                                            openSubpage(SettingsSubpage.EXTERNAL_PUSH_CHANNEL_EDITOR)
                                                        }
                                                        .padding(horizontal = 6.dp, vertical = 4.dp)
                                                )
                                            }
                                        } else null
                                    }
                                    SettingsSubpage.EXTERNAL_PUSH_CHANNEL_EDITOR -> {
                                        val ch = editingPushChannel
                                        if (ch != null && !ch.isEnv) {
                                            {
                                                Text(
                                                    text = "删除".loc,
                                                    color = if (pushEditorBusy) colors.textMuted else colors.accentRed,
                                                    fontSize = 15.sp,
                                                    fontWeight = FontWeight.Medium,
                                                    maxLines = 1,
                                                    modifier = Modifier
                                                        .align(Alignment.CenterEnd)
                                                        .clip(RoundedCornerShape(8.dp))
                                                        .clickable(enabled = !pushEditorBusy) { pushEditorDeleteSignal++ }
                                                        .padding(horizontal = 6.dp, vertical = 4.dp)
                                                )
                                            }
                                        } else null
                                    }
                                    else -> null
                                }

                                val resolvedPageTitle = if (page == SettingsSubpage.EXTERNAL_PUSH_CHANNEL_EDITOR) {
                                    when {
                                        editingPushChannel == null -> "添加外部推送渠道".loc
                                        editingPushChannel?.isEnv == true -> "环境变量渠道".loc
                                        else -> "编辑推送渠道".loc
                                    }
                                } else page.title
                                val resolvedBackLabel = if (page == SettingsSubpage.EXTERNAL_PUSH_CHANNEL_EDITOR) {
                                    if (editingPushChannel?.isEnv == true) "关闭".loc else "取消".loc
                                } else if (index > 0) navStack.backLabelFor(index) else "设置".loc

                                SettingsPageHeader(
                                    title = resolvedPageTitle,
                                    showBack = index > 0,
                                    backLabel = resolvedBackLabel,
                                    onBack = {
                                        if (page == SettingsSubpage.EXTERNAL_PUSH_CHANNEL_EDITOR && pushEditorBusy) return@SettingsPageHeader
                                        commitPopAnimated(fromProgress = 0f)
                                    },
                                    trailingContent = headerTrailing
                                )
                                HorizontalDivider(thickness = 0.5.dp, color = colors.border)
                                Box(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .weight(1f)
                                ) {
                                    when (page) {
                                        SettingsSubpage.MAIN -> MainSettingsContent(
                                            prefs = prefs,
                                            connectionManager = resolvedConnectionManager,
                                            linkSnapshot = linkSnapshot,
                                            currentThemeMode = currentThemeMode,
                                            alertPrefs = alertPrefs,
                                            aiAssistStatus = aiAssistStatus,
                                            globalPermMode = permMode,
                                            desktopUpdateStatus = desktopUpdateStatus,
                                            gatewayUpdateStatus = gatewayUpdateStatus,
                                            onThemeModeChange = onThemeModeChange,
                                            onOpenPairedHosts = { openSubpage(SettingsSubpage.PAIRED_HOSTS) },
                                            onOpenNetworkDiagnostics = { openSubpage(SettingsSubpage.NETWORK_DIAGNOSTICS) },
                                            onOpenFontSize = { openSubpage(SettingsSubpage.FONT_SIZE) },
                                            onOpenHomeList = { openSubpage(SettingsSubpage.HOME_LIST) },
                                            onOpenHomeBottomBar = { openSubpage(SettingsSubpage.HOME_BOTTOM_BAR) },
                                            onOpenChatInterface = { openSubpage(SettingsSubpage.CHAT_INTERFACE) },
                                            onOpenInputInteraction = { openSubpage(SettingsSubpage.INPUT_INTERACTION) },
                                            onOpenFilesAndStorage = { openSubpage(SettingsSubpage.FILES_AND_STORAGE) },
                                            onOpenAgentPermissions = {
                                                permSyncError = null
                                                openSubpage(SettingsSubpage.AGENT_PERMISSIONS)
                                                if (prefs.isPaired()) {
                                                    sheetScope.launch {
                                                        ApiClient.defaultInstance?.fetchPermissionSettings()?.onSuccess {
                                                            permMode = it.effectiveGlobalMode
                                                            permShowSandboxLabels = it.showSandboxLabels
                                                            permPrefs.edit().putString("cached_permission_preset", it.effectiveGlobalMode).apply()
                                                        }
                                                    }
                                                }
                                            },
                                            onOpenAIAssist = {
                                                openSubpage(SettingsSubpage.AI_ASSIST)
                                                if (prefs.isPaired()) {
                                                    sheetScope.launch {
                                                        aiAssistSyncError = null
                                                        com.antigravity.mobile.data.service.AIAssistCache.refresh(ApiClient.defaultInstance)
                                                    }
                                                }
                                            },
                                            onOpenSmartTranslation = {
                                                openSubpage(SettingsSubpage.SMART_TRANSLATION)
                                                if (prefs.isPaired()) {
                                                    sheetScope.launch {
                                                        aiAssistSyncError = null
                                                        com.antigravity.mobile.data.service.AIAssistCache.refresh(ApiClient.defaultInstance)
                                                    }
                                                }
                                            },
                                            onOpenLiveActivities = { openSubpage(SettingsSubpage.LIVE_ACTIVITIES) },
                                            onOpenNotificationAlerts = {
                                                openSubpage(SettingsSubpage.NOTIFICATION_ALERTS)
                                                if (prefs.isPaired()) {
                                                    sheetScope.launch {
                                                        ApiClient.defaultInstance?.fetchAlertPreferences()?.onSuccess {
                                                            alertPrefs = it
                                                            alertPrefsError = null
                                                        }
                                                    }
                                                    sheetScope.launch {
                                                        com.antigravity.mobile.data.service.AIAssistCache.refresh(ApiClient.defaultInstance)
                                                    }
                                                }
                                                refreshPushChannels()
                                            },
                                            onOpenExternalPushChannels = {
                                                pushChannelsStatusBanner = null
                                                openSubpage(SettingsSubpage.EXTERNAL_PUSH_CHANNELS)
                                                if (prefs.isPaired()) {
                                                    sheetScope.launch {
                                                        ApiClient.defaultInstance?.fetchAlertPreferences()?.onSuccess {
                                                            alertPrefs = it
                                                            alertPrefsError = null
                                                        }
                                                    }
                                                }
                                                refreshPushChannels()
                                            },
                                            onOpenNotificationSounds = { openSubpage(SettingsSubpage.NOTIFICATION_SOUNDS) },
                                            onOpenTipsGuide = { openSubpage(SettingsSubpage.TIPS) },
                                            onOpenHostUpdates = {
                                                hostUpdatesTargetProfileId =
                                                    com.antigravity.mobile.data.service.GatewayProfileStore.sharedOrNull()?.activeProfileId
                                                openSubpage(SettingsSubpage.HOST_UPDATES)
                                            },
                                            onOpenLicenses = { showLicensesDialog = true },
                                            onPromptUnpair = { showUnpairAlert = true },
                                            onPromptClearCache = { showClearCacheAlert = true },
                                            onOpenMcpSkills = {
                                                mcpSkillsInitialTab = McpSkillsTab.MCP
                                                showMcpSkillsSheet = true
                                            },
                                            onLoadModels = onLoadModels,
                                            onSaveFavoriteModels = onSaveFavoriteModels,
                                            onSaveOrchestratorExecutorModel = onSaveOrchestratorExecutorModel
                                        )
                                        SettingsSubpage.PAIRED_HOSTS -> PairedHostsSubpageContent(
                                            prefs = prefs,
                                            connectionManager = resolvedConnectionManager,
                                            linkSnapshot = linkSnapshot,
                                            onAddGateway = {
                                                onAddGateway?.invoke() ?: dismissWithAnimation()
                                            },
                                            onSwitchDone = {
                                                onDismiss()
                                            },
                                            onUnpairActive = {
                                                onDismiss()
                                                onUnpair()
                                            }
                                        )
                                        SettingsSubpage.NETWORK_DIAGNOSTICS -> NetworkDiagnosticsSubpageContent(
                                            prefs = prefs,
                                            connectionManager = resolvedConnectionManager,
                                            linkSnapshot = linkSnapshot,
                                            onReconnectEvents = onReconnectEvents,
                                            onRunLinkProbe = onRunLinkProbe,
                                            onProbeUpstreamLaunch = onProbeUpstreamLaunch,
                                            onLaunchUpstream = onLaunchUpstream,
                                            onUpstreamLaunched = onUpstreamLaunched
                                        )
                                        SettingsSubpage.FONT_SIZE -> FontSizeSubpageContent(
                                            prefs = prefs
                                        )
                                        SettingsSubpage.HOME_LIST -> HomeListSubpageContent(
                                            prefs = prefs,
                                            onOpenQuickNewChatTarget = { openSubpage(SettingsSubpage.QUICK_NEW_CHAT_TARGET) },
                                            onOpenArchivedConversations = onOpenArchivedConversations?.let { cb ->
                                                {
                                                    onDismiss()
                                                    cb()
                                                }
                                            }
                                        )
                                        SettingsSubpage.HOME_BOTTOM_BAR -> HomeBottomBarSettingsSubpage(
                                            prefs = prefs,
                                            apiClient = ApiClient.defaultInstance,
                                            pluginUIEntrypointStore = pluginUIEntrypointStore,
                                            onOpenQuickNewChatTarget = { openSubpage(SettingsSubpage.QUICK_NEW_CHAT_TARGET) },
                                            onOpenPluginsManagement = {
                                                mcpSkillsInitialTab = McpSkillsTab.PLUGINS
                                                showMcpSkillsSheet = true
                                            }
                                        )
                                        SettingsSubpage.QUICK_NEW_CHAT_TARGET -> QuickNewChatTargetSubpageContent(
                                            prefs = prefs
                                        )
                                        SettingsSubpage.CHAT_INTERFACE -> ChatInterfaceSubpageContent(
                                            prefs = prefs
                                        )
                                        SettingsSubpage.INPUT_INTERACTION -> InputInteractionSubpageContent(
                                            prefs = prefs
                                        )
                                        SettingsSubpage.FILES_AND_STORAGE -> FilesAndStorageSubpageContent(
                                            prefs = prefs
                                        )
                                        SettingsSubpage.LIVE_ACTIVITIES -> LiveActivitiesSubpageContent(
                                            prefs = prefs
                                        )
                                        SettingsSubpage.NOTIFICATION_ALERTS -> NotificationAlertsSubpageContent(
                                            prefs = prefs,
                                            alertPrefs = alertPrefs,
                                            syncError = alertPrefsError,
                                            isPaired = prefs.isPaired(),
                                            pushChannels = pushChannels,
                                            pushChannelsSupported = pushChannelsSupported,
                                            pushChannelsLoadedOnce = pushChannelsLoadedOnce,
                                            onToggle = handleToggleAlertPref,
                                            onUpdateDesktopIdle = { seconds ->
                                                val prev = alertPrefs
                                                alertPrefs = prev.withUpdatedInt("desktop_idle_seconds", seconds)
                                                alertPrefsError = null
                                                if (prefs.isPaired() && !DemoGateway.isEnabled) {
                                                    sheetScope.launch {
                                                        val res = ApiClient.defaultInstance?.updateAlertPreference("desktop_idle_seconds", seconds)
                                                        if (res != null && res.isSuccess) {
                                                            val decoded = res.getOrThrow()
                                                            if (!decoded.supportsDesktopActiveMute) {
                                                                alertPrefs = prev
                                                                alertPrefsError = alertPrefUnsupportedGatewayError()
                                                            } else {
                                                                alertPrefs = decoded
                                                            }
                                                        } else {
                                                            alertPrefs = prev
                                                            alertPrefsError = alertPrefSyncFailedError()
                                                        }
                                                    }
                                                }
                                            },
                                            onOpenDesktopApprovalStrategy = {
                                                openSubpage(SettingsSubpage.DESKTOP_APPROVAL_STRATEGY)
                                            },
                                            onUpdateQuietHours = { enabled, start, end, allow ->
                                                val prev = alertPrefs
                                                val tzId = java.util.TimeZone.getDefault().id.orEmpty()
                                                val includeTz = tzId.isNotBlank() && (enabled == true || start != null || end != null)
                                                alertPrefs = prev.copy(
                                                    quietHoursEnabled = enabled ?: prev.quietHoursEnabled,
                                                    quietHoursStart = start ?: prev.quietHoursStart,
                                                    quietHoursEnd = end ?: prev.quietHoursEnd,
                                                    quietHoursAllow = allow ?: prev.quietHoursAllow,
                                                    quietHoursTZ = if (includeTz) tzId else prev.quietHoursTZ
                                                )
                                                alertPrefsError = null
                                                if (prefs.isPaired() && !DemoGateway.isEnabled) {
                                                    val fields = buildMap<String, JsonPrimitive> {
                                                        if (enabled != null) put("quiet_hours_enabled", JsonPrimitive(enabled))
                                                        if (start != null) put("quiet_hours_start", JsonPrimitive(start))
                                                        if (end != null) put("quiet_hours_end", JsonPrimitive(end))
                                                        if (allow != null) put("quiet_hours_allow", JsonPrimitive(allow))
                                                        if (includeTz) put("quiet_hours_tz", JsonPrimitive(tzId))
                                                    }
                                                    if (fields.isNotEmpty()) {
                                                        sheetScope.launch {
                                                            val res = ApiClient.defaultInstance?.updateAlertPreferences(fields)
                                                            if (res != null && res.isSuccess) {
                                                                val decoded = res.getOrThrow()
                                                                if (!decoded.supportsQuietHours) {
                                                                    alertPrefs = prev
                                                                    alertPrefsError = alertPrefUnsupportedGatewayError()
                                                                } else {
                                                                    alertPrefs = decoded
                                                                }
                                                            } else {
                                                                alertPrefs = prev
                                                                alertPrefsError = alertPrefSyncFailedError()
                                                            }
                                                        }
                                                    }
                                                }
                                            },
                                            onOpenExternalPushChannels = {
                                                pushChannelsStatusBanner = null
                                                openSubpage(SettingsSubpage.EXTERNAL_PUSH_CHANNELS)
                                                refreshPushChannels()
                                            },
                                            aiAssistPrefs = aiAssistStatus.prefs,
                                            onPatchAutoCompact = { optimistic, patch ->
                                                val prev = aiAssistStatus.prefs
                                                com.antigravity.mobile.data.service.AIAssistCache.updatePrefs(optimistic)
                                                alertPrefsError = null
                                                if (prefs.isPaired() && !DemoGateway.isEnabled) {
                                                    sheetScope.launch {
                                                        val res = ApiClient.defaultInstance?.patchAIAssistPrefs(patch)
                                                        if (res != null && res.isSuccess) {
                                                            com.antigravity.mobile.data.service.AIAssistCache.update(res.getOrThrow())
                                                        } else {
                                                            com.antigravity.mobile.data.service.AIAssistCache.updatePrefs(prev)
                                                            alertPrefsError = alertPrefSyncFailedError()
                                                        }
                                                    }
                                                }
                                            }
                                        )
                                        SettingsSubpage.EXTERNAL_PUSH_CHANNELS -> ExternalPushChannelsSubpageContent(
                                            channels = pushChannels,
                                            isLoading = pushChannelsLoading,
                                            isSupported = pushChannelsSupported,
                                            isPaired = prefs.isPaired(),
                                            syncError = pushChannelsError,
                                            statusBanner = pushChannelsStatusBanner,
                                            togglingIds = togglingPushChannelIds,
                                            alertPrefs = alertPrefs,
                                            alertPrefsError = alertPrefsError,
                                            onRefresh = { refreshPushChannels() },
                                            onAddChannel = {
                                                editingPushChannel = null
                                                pushEditorDeleteSignal = 0
                                                openSubpage(SettingsSubpage.EXTERNAL_PUSH_CHANNEL_EDITOR)
                                            },
                                            onEditChannel = { ch ->
                                                editingPushChannel = ch
                                                pushEditorDeleteSignal = 0
                                                openSubpage(SettingsSubpage.EXTERNAL_PUSH_CHANNEL_EDITOR)
                                            },
                                            onToggleChannel = { ch, nextEnabled ->
                                                if (ch.id !in togglingPushChannelIds) {
                                                    val prevEnabled = ch.enabled
                                                    invalidateInflightPushChannelsFetch()
                                                    pushChannels = pushChannels.map { if (it.id == ch.id) it.copy(enabled = nextEnabled) else it }
                                                    pushChannelsError = null
                                                    togglingPushChannelIds = togglingPushChannelIds + ch.id
                                                    sheetScope.launch {
                                                        val res = PushChannelsDispatcher.toggle(ch.id, nextEnabled)
                                                        togglingPushChannelIds = togglingPushChannelIds - ch.id
                                                        res.onSuccess { updated ->
                                                            invalidateInflightPushChannelsFetch()
                                                            pushChannels = pushChannels.map { if (it.id == updated.id) updated else it }
                                                        }.onFailure { err ->
                                                            pushChannels = pushChannels.map { if (it.id == ch.id) it.copy(enabled = prevEnabled) else it }
                                                            pushChannelsError = err.message?.takeIf { it.isNotBlank() } ?: "推送渠道同步失败".loc
                                                        }
                                                    }
                                                }
                                            },
                                            onTestChannel = { ch ->
                                                val res = PushChannelsDispatcher.testSaved(ch.id)
                                                res.onSuccess {
                                                    pushChannelsError = null
                                                    val display = ch.name.ifBlank { ch.channelType.localizedLabel() }
                                                    pushChannelsStatusBanner = "✓ ${"%s 测试推送已送达".loc(display)}"
                                                }.onFailure { err ->
                                                    pushChannelsStatusBanner = null
                                                    pushChannelsError = err.message?.takeIf { it.isNotBlank() } ?: "发送失败".loc
                                                }
                                                res
                                            },
                                            onToggleAlertPref = handleToggleAlertPref
                                        )
                                        SettingsSubpage.EXTERNAL_PUSH_CHANNEL_EDITOR -> ExternalPushChannelEditorSubpageContent(
                                            initialChannel = editingPushChannel,
                                            deleteConfirmSignal = pushEditorDeleteSignal,
                                            onSaveRequest = { PushChannelsDispatcher.save(it) },
                                            onTestRequest = { PushChannelsDispatcher.testDraft(it) },
                                            onDeleteRequest = { PushChannelsDispatcher.delete(it) },
                                            onSaveSuccess = { saved, isEdit ->
                                                invalidateInflightPushChannelsFetch()
                                                pushChannels = if (isEdit && pushChannels.any { it.id == saved.id }) {
                                                    pushChannels.map { if (it.id == saved.id) saved else it }
                                                } else {
                                                    pushChannels + saved
                                                }
                                                pushChannelsError = null
                                                Toast.makeText(context, "保存成功".loc, Toast.LENGTH_SHORT).show()
                                                commitPopAnimated(fromProgress = 0f)
                                            },
                                            onDeleteSuccess = { deletedId ->
                                                invalidateInflightPushChannelsFetch()
                                                pushChannels = pushChannels.filterNot { it.id == deletedId }
                                                pushChannelsError = null
                                                commitPopAnimated(fromProgress = 0f)
                                            },
                                            onBusyChange = { pushEditorBusy = it }
                                        )
                                        SettingsSubpage.DESKTOP_APPROVAL_STRATEGY -> DesktopApprovalStrategySubpageContent(
                                            alertPrefs = alertPrefs,
                                            syncError = alertPrefsError,
                                            onSelectStrategy = { muteApprovals, delaySeconds ->
                                                val prev = alertPrefs
                                                alertPrefs = prev.withUpdatedDesktopApprovalStrategy(muteApprovals, delaySeconds)
                                                alertPrefsError = null
                                                if (prefs.isPaired() && !DemoGateway.isEnabled) {
                                                    sheetScope.launch {
                                                        val fields = buildMap<String, JsonPrimitive> {
                                                            put("desktop_active_mute_approvals", JsonPrimitive(muteApprovals))
                                                            if (delaySeconds != null) {
                                                                put("desktop_approval_delay_seconds", JsonPrimitive(delaySeconds))
                                                            }
                                                        }
                                                        val res = ApiClient.defaultInstance?.updateAlertPreferences(fields)
                                                        if (res != null && res.isSuccess) {
                                                            val decoded = res.getOrThrow()
                                                            if (!decoded.supportsDesktopActiveMute) {
                                                                alertPrefs = prev
                                                                alertPrefsError = alertPrefUnsupportedGatewayError()
                                                            } else if (delaySeconds != null && !decoded.supportsDesktopApprovalDelay) {
                                                                alertPrefs = decoded
                                                                alertPrefsError = alertPrefUnsupportedDelayError()
                                                            } else {
                                                                alertPrefs = decoded
                                                            }
                                                        } else {
                                                            alertPrefs = prev
                                                            alertPrefsError = alertPrefSyncFailedError()
                                                        }
                                                    }
                                                }
                                            }
                                        )
                                        SettingsSubpage.NOTIFICATION_SOUNDS -> NotificationSoundsSubpageContent(
                                            prefs = prefs
                                        )
                                        SettingsSubpage.AGENT_PERMISSIONS -> AgentPermissionsSubpageContent(
                                            prefs = prefs,
                                            globalPermMode = permMode,
                                            showSandboxLabels = permShowSandboxLabels,
                                            syncError = permSyncError,
                                            onApplyGlobalMode = { applyGlobalPermissionMode(it) }
                                        )
                                        SettingsSubpage.AI_ASSIST -> AIAssistSubpageContent(
                                            status = aiAssistStatus,
                                            syncError = aiAssistSyncError,
                                            isPaired = prefs.isPaired(),
                                            onSyncError = { aiAssistSyncError = it },
                                            onOpenEngineSettings = {
                                                openSubpage(SettingsSubpage.AI_ASSIST_ENGINE)
                                                if (prefs.isPaired()) {
                                                    sheetScope.launch {
                                                        com.antigravity.mobile.data.service.AIAssistCache.refresh(ApiClient.defaultInstance)
                                                    }
                                                }
                                            },
                                            onOpenDictationSettings = {
                                                openSubpage(SettingsSubpage.AI_ASSIST_DICTATION)
                                                if (prefs.isPaired()) {
                                                    sheetScope.launch {
                                                        com.antigravity.mobile.data.service.AIAssistCache.refresh(ApiClient.defaultInstance)
                                                    }
                                                }
                                            }
                                        )
                                        SettingsSubpage.AI_ASSIST_DICTATION -> VoiceDictationEngineSubpageContent(
                                            status = aiAssistStatus,
                                            isPaired = prefs.isPaired()
                                        )
                                        SettingsSubpage.SMART_TRANSLATION -> SmartTranslationSubpageContent(
                                            status = aiAssistStatus,
                                            syncError = aiAssistSyncError,
                                            isPaired = prefs.isPaired(),
                                            onSyncError = { aiAssistSyncError = it },
                                            onOpenTranslateEngineSettings = {
                                                openSubpage(SettingsSubpage.SMART_TRANSLATION_ENGINE)
                                                if (prefs.isPaired()) {
                                                    sheetScope.launch {
                                                        com.antigravity.mobile.data.service.AIAssistCache.refresh(ApiClient.defaultInstance)
                                                    }
                                                }
                                            },
                                            onOpenTranslationLogs = {
                                                openSubpage(SettingsSubpage.AI_ASSIST_LOGS)
                                            }
                                        )
                                        SettingsSubpage.AI_ASSIST_ENGINE -> AIAssistEngineSubpageContent(
                                            status = aiAssistStatus,
                                            isPaired = prefs.isPaired(),
                                            isTranslationTarget = false
                                        )
                                        SettingsSubpage.SMART_TRANSLATION_ENGINE -> AIAssistEngineSubpageContent(
                                            status = aiAssistStatus,
                                            isPaired = prefs.isPaired(),
                                            isTranslationTarget = true,
                                            onGoToPrimaryEngine = {
                                                openSubpage(SettingsSubpage.AI_ASSIST_ENGINE)
                                                if (prefs.isPaired()) {
                                                    sheetScope.launch {
                                                        com.antigravity.mobile.data.service.AIAssistCache.refresh(ApiClient.defaultInstance)
                                                    }
                                                }
                                            }
                                        )
                                        SettingsSubpage.AI_ASSIST_LOGS -> AIAssistLogsSubpageContent(
                                            isPaired = prefs.isPaired()
                                        )
                                        SettingsSubpage.TIPS -> TipsAndGesturesSubpageContent()
                                        SettingsSubpage.HOST_UPDATES -> {
                                            val gwStore = com.antigravity.mobile.data.service.GatewayProfileStore.sharedOrNull()
                                            val resolvedTargetId = hostUpdatesTargetProfileId ?: gwStore?.activeProfileId
                                            val matchesActive = resolvedTargetId == null ||
                                                gwStore?.activeProfileId == null ||
                                                resolvedTargetId == gwStore.activeProfileId
                                            HostUpdatesSubpageContent(
                                                initialDesktopStatus = if (matchesActive) desktopUpdateStatus else null,
                                                initialGatewayStatus = if (matchesActive) gatewayUpdateStatus else null,
                                                targetProfileId = resolvedTargetId,
                                                refreshSignal = hostUpdatesRefreshSignal,
                                                connectionManager = connectionManager,
                                                prefs = prefs,
                                                onBusyChange = { isHostUpdatesBusy = it },
                                                onStatusUpdated = { dSt, gSt ->
                                                    val currentActiveId = com.antigravity.mobile.data.service.GatewayProfileStore.sharedOrNull()?.activeProfileId
                                                    if (resolvedTargetId == null || currentActiveId == null || resolvedTargetId == currentActiveId) {
                                                        if (dSt != null) desktopUpdateStatus = dSt
                                                        if (gSt != null) gatewayUpdateStatus = gSt
                                                    }
                                                },
                                                onHandoffGatewayUpgradeToAgent = onHandoffGatewayUpgradeToAgent
                                            )
                                        }
                                    }
                                }
                            }

                            // Subtle depth scrim & touch guard on parent pages underneath the active page
                            if (!isTop) {
                                Box(
                                    modifier = Modifier
                                        .fillMaxSize()
                                        .background(
                                            if (isImmediateParent) {
                                                Color.Black.copy(alpha = (0.12f * effectiveProgress).coerceIn(0f, 0.12f))
                                            } else {
                                                Color.Transparent
                                            }
                                        )
                                        .clickable(
                                            interactionSource = remember { MutableInteractionSource() },
                                            indication = null,
                                            onClick = {}
                                        )
                                )
                            }
                        }
                    }
                }
            }
        }
    }

    if (showUnpairAlert) {
        val isDemo = prefs.isDemoMode
        AlertDialog(
            onDismissRequest = { showUnpairAlert = false },
            title = {
                Text(
                    text = if (isDemo) "确定退出演示模式？".loc else "确定解除设备配对？".loc,
                    color = colors.textPrimary,
                    fontWeight = FontWeight.Bold
                )
            },
            text = {
                val msg = if (isDemo) {
                    "将退出演示模式并回到欢迎页，演示数据会被清除。".loc
                } else {
                    val gwStore = com.antigravity.mobile.data.service.GatewayProfileStore.sharedOrNull()
                    val activeHostName = gwStore?.activeProfile?.resolvedDisplayName
                    if (gwStore?.hasMultipleGateways == true && !activeHostName.isNullOrBlank()) {
                        "解除与「%s」的配对将通知该网关清理此设备绑定，并自动切换至其他已配对主机。".loc(activeHostName)
                    } else {
                        "解除配对将通知网关清理此设备绑定，并清除本地访问令牌与网关配置。".loc
                    }
                }
                Text(
                    text = msg,
                    color = colors.textSecondary,
                    fontSize = 14.sp
                )
            },
            confirmButton = {
                Button(
                    onClick = {
                        showUnpairAlert = false
                        onDismiss()
                        onUnpair()
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = colors.accentRed)
                ) {
                    Text(if (isDemo) "退出演示模式".loc else "解除配对".loc)
                }
            },
            dismissButton = {
                TextButton(onClick = { showUnpairAlert = false }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            },
            containerColor = colors.surface
        )
    }

    if (showClearCacheAlert) {
        AlertDialog(
            onDismissRequest = { showClearCacheAlert = false },
            title = {
                Text(
                    text = "确定清空本地缓存？".loc,
                    color = colors.textPrimary,
                    fontWeight = FontWeight.Bold
                )
            },
            text = {
                Text(
                    text = "本地缓存的会话消息、方案及离线文档将被清理，下次访问时将从网关重新拉取。".loc,
                    color = colors.textSecondary,
                    fontSize = 14.sp
                )
            },
            confirmButton = {
                Button(
                    onClick = {
                        showClearCacheAlert = false
                        com.antigravity.mobile.data.service.GatewayProfileStore.sharedOrNull()
                            ?.clearActiveLocalCache(context)
                            ?: run {
                                com.antigravity.mobile.data.service.AIAssistCache.clearStepDetailCache()
                                val appCtx = context.applicationContext
                                com.antigravity.mobile.MultigravityApplication.appScope.launch {
                                    runCatching { com.antigravity.mobile.data.service.CacheManager.shared(appCtx).clearAllSessions() }
                                    runCatching { com.antigravity.mobile.data.service.DocumentCacheManager(appCtx).clearCache() }
                                }
                            }
                        Toast.makeText(context, "本地缓存已清空".loc, Toast.LENGTH_SHORT).show()
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = colors.accentRed)
                ) {
                    Text("清空".loc)
                }
            },
            dismissButton = {
                TextButton(onClick = { showClearCacheAlert = false }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            },
            containerColor = colors.surface
        )
    }

    if (showMcpSkillsSheet) {
        McpSkillsSheet(
            initialTab = mcpSkillsInitialTab,
            entrypointStore = pluginUIEntrypointStore,
            onDismiss = { showMcpSkillsSheet = false },
            onCreateAutomationWithPrompt = onCreateAutomationWithPrompt?.let { cb ->
                {
                    showMcpSkillsSheet = false
                    cb()
                }
            }
        )
    }

    if (showLicensesDialog) {
        OpenSourceLicensesDialog(onDismiss = { showLicensesDialog = false })
    }
}

@Composable
internal fun SettingsPageHeader(
    title: String,
    showBack: Boolean,
    onBack: () -> Unit,
    backLabel: String = "设置".loc,
    trailingContent: (@Composable BoxScope.() -> Unit)? = null
) {
    val colors = AntigravityTheme.colors
    Layout(
        modifier = Modifier
            .fillMaxWidth()
            .heightIn(min = 38.dp)
            .padding(horizontal = 12.dp)
            .padding(bottom = 10.dp),
        content = {
            if (showBack) {
                Row(
                    modifier = Modifier
                        .layoutId("back")
                        .clip(RoundedCornerShape(8.dp))
                        .clickable(onClick = onBack)
                        .padding(horizontal = 4.dp, vertical = 4.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Icon(
                        imageVector = Icons.AutoMirrored.Filled.KeyboardArrowLeft,
                        contentDescription = backLabel,
                        tint = colors.accentBlue,
                        modifier = Modifier.size(22.dp)
                    )
                    Text(
                        text = backLabel,
                        color = colors.accentBlue,
                        fontSize = 15.sp,
                        fontWeight = FontWeight.Medium,
                        maxLines = 1,
                        softWrap = false
                    )
                }
                Box(
                    modifier = Modifier
                        .layoutId("back_compact")
                        .clip(RoundedCornerShape(8.dp))
                        .clickable(onClick = onBack)
                        .padding(horizontal = 4.dp, vertical = 4.dp),
                    contentAlignment = Alignment.Center
                ) {
                    Icon(
                        imageVector = Icons.AutoMirrored.Filled.KeyboardArrowLeft,
                        contentDescription = backLabel,
                        tint = colors.accentBlue,
                        modifier = Modifier.size(22.dp)
                    )
                }
            }
            Text(
                text = title,
                fontWeight = FontWeight.Bold,
                fontSize = 17.5.sp,
                color = colors.textPrimary,
                textAlign = TextAlign.Center,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.layoutId("title")
            )
            if (trailingContent != null) {
                Box(
                    modifier = Modifier.layoutId("trailing"),
                    contentAlignment = Alignment.CenterEnd
                ) {
                    trailingContent()
                }
            }
        }
    ) { measurables, constraints ->
        val loose = constraints.copy(minWidth = 0, minHeight = 0)
        val gapPx = 8.dp.roundToPx()
        val trailingPlaceable = measurables.firstOrNull { it.layoutId == "trailing" }?.measure(loose)
        val endReserve = if (trailingPlaceable != null) trailingPlaceable.width + gapPx else 0
        val titleMeasurable = measurables.first { it.layoutId == "title" }
        val titleNaturalW = titleMeasurable.maxIntrinsicWidth(constraints.maxHeight)
        val backFullMeasurable = measurables.firstOrNull { it.layoutId == "back" }
        val backCompactMeasurable = measurables.firstOrNull { it.layoutId == "back_compact" }
        val backPlaceable = if (backFullMeasurable != null) {
            val fullW = backFullMeasurable.maxIntrinsicWidth(constraints.maxHeight)
            if (fullW + gapPx + titleNaturalW + endReserve <= constraints.maxWidth) {
                backFullMeasurable.measure(loose)
            } else {
                (backCompactMeasurable ?: backFullMeasurable).measure(loose)
            }
        } else {
            null
        }
        val startLimit = if (backPlaceable != null) backPlaceable.width + gapPx else 0
        val availTitleW = (constraints.maxWidth - startLimit - endReserve).coerceAtLeast(0)
        val titlePlaceable = titleMeasurable.measure(loose.copy(maxWidth = availTitleW))
        val layoutHeight = maxOf(
            constraints.minHeight,
            backPlaceable?.height ?: 0,
            titlePlaceable.height,
            trailingPlaceable?.height ?: 0
        )
        layout(constraints.maxWidth, layoutHeight) {
            backPlaceable?.placeRelative(
                x = 0,
                y = (layoutHeight - backPlaceable.height) / 2
            )
            val centeredX = (constraints.maxWidth - titlePlaceable.width) / 2
            val maxTitleX = (constraints.maxWidth - endReserve - titlePlaceable.width).coerceAtLeast(startLimit)
            val titleX = centeredX.coerceIn(startLimit, maxTitleX)
            titlePlaceable.placeRelative(
                x = titleX,
                y = (layoutHeight - titlePlaceable.height) / 2
            )
            trailingPlaceable?.placeRelative(
                x = constraints.maxWidth - trailingPlaceable.width,
                y = (layoutHeight - trailingPlaceable.height) / 2
            )
        }
    }
}


@Composable
internal fun SettingsSection(
    title: String? = null,
    footer: String? = null,
    content: @Composable () -> Unit
) {
    val colors = AntigravityTheme.colors
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        if (!title.isNullOrBlank()) {
            Text(
                text = L10n.uppercaseUi(title),
                color = colors.textSecondary,
                fontSize = 12.sp,
                fontWeight = FontWeight.SemiBold,
                modifier = Modifier.padding(horizontal = 4.dp)
            )
        }
        content()
        if (!footer.isNullOrBlank()) {
            Text(
                text = footer,
                color = colors.textMuted,
                fontSize = 12.sp,
                lineHeight = 16.sp,
                modifier = Modifier.padding(horizontal = 4.dp, vertical = 2.dp)
            )
        }
    }
}

internal data class PickerMenuOption(
    val id: String,
    val label: String,
    val accentColor: Color? = null,
    val isGroupStart: Boolean = false,
    val groupHeader: String? = null
)

@Composable
internal fun SettingsMenuPickerRow(
    label: String,
    selectedLabel: String,
    selectedId: String,
    options: List<PickerMenuOption>,
    onSelect: (String) -> Unit,
    onMenuOpened: (() -> Unit)? = null,
    subtitle: String? = null,
    selectedColor: Color? = null,
    enabled: Boolean = options.isNotEmpty()
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    var expanded by remember { mutableStateOf(false) }

    Box {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clickable(enabled = enabled) {
                    haptic.light()
                    onMenuOpened?.invoke()
                    expanded = true
                }
                .padding(horizontal = 16.dp, vertical = if (subtitle != null) 12.dp else 14.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Column(modifier = Modifier.weight(1f, fill = false).padding(end = 8.dp)) {
                Text(text = label, color = colors.textPrimary, fontSize = 15.sp, maxLines = 2, overflow = TextOverflow.Ellipsis)
                if (!subtitle.isNullOrBlank()) {
                    Text(
                        text = subtitle,
                        color = colors.textMuted,
                        fontSize = 12.sp
                    )
                }
            }
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                Text(
                    text = selectedLabel,
                    color = if (enabled) (selectedColor ?: colors.accentIndigo) else colors.textSecondary,
                    fontSize = 14.sp,
                    maxLines = 1,
                    overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
                    modifier = Modifier.widthIn(max = 175.dp)
                )
                if (enabled) {
                    Icon(
                        imageVector = Icons.Default.UnfoldMore,
                        contentDescription = null,
                        tint = selectedColor ?: colors.accentIndigo,
                        modifier = Modifier.size(16.dp)
                    )
                }
            }
        }
        DropdownMenu(
            expanded = expanded,
            onDismissRequest = { expanded = false },
            containerColor = colors.surface
        ) {
            options.forEach { option ->
                if (option.isGroupStart) {
                    HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                }
                if (!option.groupHeader.isNullOrBlank()) {
                    Text(
                        text = option.groupHeader,
                        color = colors.textMuted,
                        fontSize = 11.5.sp,
                        fontWeight = FontWeight.SemiBold,
                        modifier = Modifier.padding(start = 14.dp, end = 14.dp, top = 7.dp, bottom = 3.dp)
                    )
                }
                DropdownMenuItem(
                    text = {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            if (option.accentColor != null) {
                                Box(
                                    modifier = Modifier
                                        .size(7.dp)
                                        .clip(CircleShape)
                                        .background(option.accentColor)
                                )
                            }
                            Text(option.label)
                        }
                    },
                    trailingIcon = {
                        if (option.id == selectedId) {
                            Icon(
                                Icons.Default.Check,
                                contentDescription = null,
                                tint = option.accentColor ?: colors.accentIndigo,
                                modifier = Modifier.size(18.dp)
                            )
                        }
                    },
                    onClick = {
                        expanded = false
                        onSelect(option.id)
                    }
                )
            }
        }
    }
}


@Composable
internal fun CompactSubpageToggleRow(
    title: String,
    subtitle: String,
    checked: Boolean,
    enabled: Boolean,
    onCheckedChange: (Boolean) -> Unit
) {
    val colors = AntigravityTheme.colors
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween
    ) {
        Column(
            modifier = Modifier
                .weight(1f)
                .padding(end = 12.dp)
        ) {
            Text(
                text = title,
                color = colors.textPrimary,
                fontSize = 15.sp,
                fontWeight = FontWeight.Medium
            )
            Text(
                text = subtitle,
                color = colors.textSecondary,
                fontSize = 12.sp,
                lineHeight = 16.sp
            )
        }
        Switch(
            checked = checked,
            enabled = enabled,
            onCheckedChange = onCheckedChange,
            colors = SwitchDefaults.colors(
                checkedThumbColor = Color.White,
                checkedTrackColor = colors.accentIndigo
            )
        )
    }
}

