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
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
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

private fun resolveAppShareUrl(): String {
    // 统一按当前语言指向官网 OG 落地页（direct / play 均合规；待 play 变体正式上架 Google Play 后可在此按渠道覆写）
    return when (L10n.currentLang) {
        L10n.AppLang.ZH -> "https://multigravity.app/zh.html"
        L10n.AppLang.ZH_HANT -> "https://multigravity.app/zh-hant.html"
        L10n.AppLang.JA -> "https://multigravity.app/ja.html"
        L10n.AppLang.EN, L10n.AppLang.TR, L10n.AppLang.VI, L10n.AppLang.KO, L10n.AppLang.PT_BR, L10n.AppLang.RU, L10n.AppLang.ES, L10n.AppLang.DE, L10n.AppLang.FR, L10n.AppLang.ID, L10n.AppLang.TH, L10n.AppLang.IT, L10n.AppLang.PL, L10n.AppLang.AR, L10n.AppLang.UK, L10n.AppLang.HE, L10n.AppLang.MS -> "https://multigravity.app/"
    }
}

private fun shareMultigravityApp(context: Context) {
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

private fun openExternalUrl(context: Context, url: String) {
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
    onAddGateway: (() -> Unit)? = null
) {
    var showUnpairAlert by remember { mutableStateOf(false) }
    var showClearCacheAlert by remember { mutableStateOf(false) }
    var showMcpSkillsSheet by remember { mutableStateOf(false) }
    var showLicensesDialog by remember { mutableStateOf(false) }
    var alertPrefs by remember { mutableStateOf(ApiClient.AlertPreferencesPayload()) }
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
    var permSyncError by remember { mutableStateOf<String?>(null) }

    fun applyGlobalPermissionMode(key: String) {
        val prev = permMode
        permMode = key
        permSyncError = null
        permPrefs.edit().putString("cached_permission_preset", key).apply()
        sheetScope.launch {
            val res = ApiClient.defaultInstance?.updatePermissionPreset(key)
            if (res != null && res.isSuccess) {
                val resolved = res.getOrThrow().effectiveGlobalMode
                permMode = resolved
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
                    val unsupported = (key.startsWith("desktop_") && !decoded.supportsDesktopActiveMute) ||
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
    val resolvedConnectionManager = connectionManager ?: remember { ConnectionManager(context) }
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
                            Modifier.pointerInput(page, widthPx, navIsRtl) {
                                var totalDragX = 0f
                                detectHorizontalDragGestures(
                                    onDragStart = { totalDragX = 0f },
                                    onHorizontalDrag = { change, dragAmount ->
                                        val nextDrag = (totalDragX + dragAmount * navDirSign).coerceIn(0f, widthPx)
                                        if (nextDrag > 0f || totalDragX > 0f) {
                                            change.consume()
                                            totalDragX = nextDrag
                                            if (widthPx > 0f) {
                                                sheetScope.launch {
                                                    topEnterProgress.snapTo(1f)
                                                    popProgress.snapTo((totalDragX / widthPx).coerceIn(0f, 1f))
                                                }
                                            }
                                        }
                                    },
                                    onDragEnd = {
                                        if (widthPx > 0f && totalDragX > widthPx * 0.28f) {
                                            commitPopAnimated(fromProgress = (totalDragX / widthPx).coerceIn(0f, 1f))
                                        } else {
                                            sheetScope.launch {
                                                popProgress.animateTo(
                                                    targetValue = 0f,
                                                    animationSpec = tween(durationMillis = 180, easing = FastOutSlowInEasing)
                                                )
                                            }
                                        }
                                        totalDragX = 0f
                                    },
                                    onDragCancel = {
                                        totalDragX = 0f
                                        sheetScope.launch {
                                            popProgress.animateTo(
                                                targetValue = 0f,
                                                animationSpec = tween(durationMillis = 180, easing = FastOutSlowInEasing)
                                            )
                                        }
                                    }
                                )
                            }
                        } else {
                            Modifier
                        }

                        Box(
                            modifier = Modifier
                                .fillMaxSize()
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
                                .then(dragModifier)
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
                                            onOpenHomeList = { openSubpage(SettingsSubpage.HOME_LIST) },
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
                                            onOpenMcpSkills = { showMcpSkillsSheet = true },
                                            onLoadModels = onLoadModels,
                                            onSaveFavoriteModels = onSaveFavoriteModels,
                                            onSaveOrchestratorExecutorModel = onSaveOrchestratorExecutorModel
                                        )
                                        SettingsSubpage.PAIRED_HOSTS -> PairedHostsSubpageContent(
                                            prefs = prefs,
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
                                        SettingsSubpage.HOME_LIST -> HomeListSubpageContent(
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
                                            onOpenExternalPushChannels = {
                                                pushChannelsStatusBanner = null
                                                openSubpage(SettingsSubpage.EXTERNAL_PUSH_CHANNELS)
                                                refreshPushChannels()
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
                                            }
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
                                com.antigravity.mobile.data.service.CacheManager.shared(context).clearAllSessions()
                                com.antigravity.mobile.data.service.DocumentCacheManager(context).clearCache()
                                com.antigravity.mobile.data.service.AIAssistCache.clearStepDetailCache()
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
private fun SettingsPageHeader(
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
private fun MainSettingsContent(
    prefs: PreferencesManager,
    connectionManager: ConnectionManager,
    linkSnapshot: LinkSnapshot?,
    currentThemeMode: String,
    alertPrefs: ApiClient.AlertPreferencesPayload,
    aiAssistStatus: com.antigravity.mobile.data.service.AIAssistStatusPayload,
    globalPermMode: String,
    desktopUpdateStatus: com.antigravity.mobile.data.model.DesktopUpdateStatus?,
    gatewayUpdateStatus: com.antigravity.mobile.data.model.GatewaySelfUpdateStatus?,
    onThemeModeChange: (String) -> Unit,
    onOpenPairedHosts: () -> Unit,
    onOpenNetworkDiagnostics: () -> Unit,
    onOpenHomeList: () -> Unit,
    onOpenChatInterface: () -> Unit,
    onOpenInputInteraction: () -> Unit,
    onOpenFilesAndStorage: () -> Unit,
    onOpenAgentPermissions: () -> Unit,
    onOpenAIAssist: () -> Unit,
    onOpenSmartTranslation: () -> Unit,
    onOpenLiveActivities: () -> Unit,
    onOpenNotificationAlerts: () -> Unit,
    onOpenExternalPushChannels: () -> Unit,
    onOpenNotificationSounds: () -> Unit,
    onOpenTipsGuide: () -> Unit,
    onOpenHostUpdates: () -> Unit,
    onOpenLicenses: () -> Unit,
    onPromptUnpair: () -> Unit,
    onPromptClearCache: () -> Unit,
    onOpenMcpSkills: () -> Unit,
    onLoadModels: suspend () -> Result<ModelsResponse>,
    onSaveFavoriteModels: ((String, String) -> Unit)? = null,
    onSaveOrchestratorExecutorModel: ((String) -> Unit)? = null
) {
    val colors = AntigravityTheme.colors
    val localContext = LocalContext.current
    val lifecycleOwner = LocalLifecycleOwner.current
    fun checkSystemNotificationGranted(): Boolean {
        return if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            ContextCompat.checkSelfPermission(localContext, Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED
        } else {
            NotificationManagerCompat.from(localContext).areNotificationsEnabled()
        }
    }
    var isNotificationPermissionGranted by remember { mutableStateOf(checkSystemNotificationGranted()) }
    var canPostPromotedNotifications by remember {
        mutableStateOf(LiveUpdateSupport.canPostPromotedNotifications(localContext))
    }
    DisposableEffect(lifecycleOwner, localContext) {
        val observer = LifecycleEventObserver { _, event ->
            if (event == Lifecycle.Event.ON_RESUME) {
                isNotificationPermissionGranted = checkSystemNotificationGranted()
                canPostPromotedNotifications = LiveUpdateSupport.canPostPromotedNotifications(localContext)
            }
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        onDispose { lifecycleOwner.lifecycle.removeObserver(observer) }
    }
    val coroutineScope = rememberCoroutineScope()
    val haptic = rememberHaptic()
    val enablePushNotifications by prefs.enablePushNotificationsFlow.collectAsState()
    val enableLiveActivities by prefs.enableLiveActivitiesFlow.collectAsState()
    val isPaired = prefs.isPaired()
    val deviceId = prefs.deviceId ?: "未知".loc

    val gwStore = remember { com.antigravity.mobile.data.service.GatewayProfileStore.sharedOrNull() }
    val emptyProfiles = remember { kotlinx.coroutines.flow.MutableStateFlow<List<com.antigravity.mobile.data.model.GatewayProfile>>(emptyList()) }
    val emptyActiveId = remember { kotlinx.coroutines.flow.MutableStateFlow<String?>(null) }
    val gwProfiles by (gwStore?.profilesFlow ?: emptyProfiles).collectAsState()
    val gwActiveId by (gwStore?.activeProfileIdFlow ?: emptyActiveId).collectAsState()

    var openedProfileId by remember { mutableStateOf(gwStore?.activeProfileId) }
    var lanAddress by remember { mutableStateOf(prefs.lanServerUrl ?: "") }
    var customAddress by remember { mutableStateOf(prefs.customServerUrl ?: "") }
    var initialLanAddress by remember { mutableStateOf((prefs.lanServerUrl ?: "").trim().trimEnd('/')) }
    var initialCustomAddress by remember { mutableStateOf((prefs.customServerUrl ?: "").trim().trimEnd('/')) }
    var cfAccessExpanded by remember { mutableStateOf(false) }
    var cfAccessClientId by remember { mutableStateOf(prefs.cfAccessClientId ?: "") }
    var cfAccessClientSecret by remember { mutableStateOf(prefs.cfAccessClientSecret ?: "") }
    var cfAccessSecretVisible by remember { mutableStateOf(false) }
    var cfAccessHasSaved by remember { mutableStateOf(prefs.hasCloudflareAccessCredentials()) }
    var cfAccessSavedFeedback by remember { mutableStateOf(false) }
    val keyboardController = androidx.compose.ui.platform.LocalSoftwareKeyboardController.current
    val focusManager = androidx.compose.ui.platform.LocalFocusManager.current

    LaunchedEffect(gwActiveId, gwProfiles) {
        val activeProfile = gwProfiles.firstOrNull { it.id == gwActiveId }
        val latestLan = (activeProfile?.lanServerUrl ?: prefs.lanServerUrl ?: "").trim().trimEnd('/')
        val latestCustom = (activeProfile?.customServerUrl ?: prefs.customServerUrl ?: "").trim().trimEnd('/')
        if (openedProfileId != gwActiveId) {
            openedProfileId = gwActiveId
            lanAddress = latestLan
            customAddress = latestCustom
            initialLanAddress = latestLan
            initialCustomAddress = latestCustom
            cfAccessClientId = prefs.cfAccessClientId ?: ""
            cfAccessClientSecret = prefs.cfAccessClientSecret ?: ""
            cfAccessHasSaved = prefs.hasCloudflareAccessCredentials()
            cfAccessSavedFeedback = false
        } else {
            if (lanAddress.trim().trimEnd('/') == initialLanAddress && latestLan != initialLanAddress) {
                lanAddress = latestLan
                initialLanAddress = latestLan
            }
            if (customAddress.trim().trimEnd('/') == initialCustomAddress && latestCustom != initialCustomAddress) {
                customAddress = latestCustom
                initialCustomAddress = latestCustom
            }
        }
    }

    val saveLanAddress: () -> Unit = {
        val clean = lanAddress.trim().trimEnd('/')
        openedProfileId = gwStore?.activeProfileId
        if (clean.isBlank()) {
            prefs.lanServerUrl = null
            lanAddress = ""
            initialLanAddress = ""
            Toast.makeText(localContext, "已清除局域网地址".loc, Toast.LENGTH_SHORT).show()
        } else {
            val normalized = PreferencesManager.normalizeUrl(clean) ?: clean
            prefs.lanServerUrl = normalized
            lanAddress = normalized
            initialLanAddress = normalized.trim().trimEnd('/')
            Toast.makeText(localContext, "已保存局域网地址".loc, Toast.LENGTH_SHORT).show()
        }
        keyboardController?.hide()
        focusManager.clearFocus()
        coroutineScope.launch {
            connectionManager.probeEndpoints(prefs, forceLanProbe = true)
        }
    }

    val saveCfAccessCredentials: () -> Unit = {
        val cleanId = com.antigravity.mobile.data.service.CloudflareAccessAuth.sanitizeHeaderValue(cfAccessClientId)
        val cleanSecret = com.antigravity.mobile.data.service.CloudflareAccessAuth.sanitizeHeaderValue(cfAccessClientSecret)
        if (cleanId != null && cleanSecret != null) {
            val cleanCustom = customAddress.trim().trimEnd('/')
            if (cleanCustom.isNotBlank()) {
                val normalized = PreferencesManager.normalizeUrl(cleanCustom) ?: cleanCustom
                openedProfileId = gwStore?.activeProfileId
                prefs.customServerUrl = normalized
                customAddress = normalized
                initialCustomAddress = normalized.trim().trimEnd('/')
            }
            cfAccessClientId = cleanId
            cfAccessClientSecret = cleanSecret
            prefs.saveCloudflareAccessCredentials(cleanId, cleanSecret)
            cfAccessHasSaved = prefs.hasCloudflareAccessCredentials()
            cfAccessSavedFeedback = true
            Toast.makeText(localContext, "已保存 Cloudflare Access 凭据".loc, Toast.LENGTH_SHORT).show()
            keyboardController?.hide()
            focusManager.clearFocus()
            coroutineScope.launch {
                connectionManager.probeEndpoints(prefs, forceLanProbe = true)
            }
        }
    }

    val clearCfAccessCredentials: () -> Unit = {
        prefs.clearCloudflareAccessCredentials()
        cfAccessClientId = ""
        cfAccessClientSecret = ""
        cfAccessHasSaved = false
        cfAccessSavedFeedback = false
        Toast.makeText(localContext, "已清除 Cloudflare Access 凭据".loc, Toast.LENGTH_SHORT).show()
        keyboardController?.hide()
        focusManager.clearFocus()
        coroutineScope.launch {
            connectionManager.probeEndpoints(prefs, forceLanProbe = true)
        }
    }

    val saveCustomAddress: () -> Unit = {
        val clean = customAddress.trim().trimEnd('/')
        openedProfileId = gwStore?.activeProfileId
        if (clean.isBlank()) {
            prefs.customServerUrl = null
            customAddress = ""
            initialCustomAddress = ""
            Toast.makeText(localContext, "已清除自定义网络地址".loc, Toast.LENGTH_SHORT).show()
        } else {
            val normalized = PreferencesManager.normalizeUrl(clean) ?: clean
            prefs.customServerUrl = normalized
            customAddress = normalized
            initialCustomAddress = normalized.trim().trimEnd('/')
            val pendingId = com.antigravity.mobile.data.service.CloudflareAccessAuth.sanitizeHeaderValue(cfAccessClientId)
            val pendingSecret = com.antigravity.mobile.data.service.CloudflareAccessAuth.sanitizeHeaderValue(cfAccessClientSecret)
            if (com.antigravity.mobile.data.service.CloudflareAccessAuth.isEligibleCustomOrigin(normalized) &&
                pendingId != null &&
                pendingSecret != null &&
                (pendingId != (prefs.cfAccessClientId ?: "") || pendingSecret != (prefs.cfAccessClientSecret ?: ""))
            ) {
                cfAccessClientId = pendingId
                cfAccessClientSecret = pendingSecret
                prefs.saveCloudflareAccessCredentials(pendingId, pendingSecret)
                cfAccessHasSaved = prefs.hasCloudflareAccessCredentials()
                cfAccessSavedFeedback = true
            }
            Toast.makeText(localContext, "已保存自定义网络地址".loc, Toast.LENGTH_SHORT).show()
        }
        keyboardController?.hide()
        focusManager.clearFocus()
        coroutineScope.launch {
            connectionManager.probeEndpoints(prefs, forceLanProbe = true)
        }
    }

    DisposableEffect(Unit) {
        onDispose {
            // Guard against cross-host contamination: only flush edits if the active gateway profile
            // did not change (e.g. via unpair or notification switch) and the user actually modified the field.
            if (!prefs.isPaired() || prefs.isDemoMode || openedProfileId != gwStore?.activeProfileId) {
                return@onDispose
            }
            val cleanCustom = customAddress.trim().trimEnd('/')
            if (cleanCustom != initialCustomAddress && cleanCustom != (prefs.customServerUrl ?: "")) {
                if (cleanCustom.isBlank()) {
                    prefs.customServerUrl = null
                } else {
                    prefs.customServerUrl = PreferencesManager.normalizeUrl(cleanCustom) ?: cleanCustom
                }
            }
            val cleanLan = lanAddress.trim().trimEnd('/')
            if (cleanLan != initialLanAddress && cleanLan != (prefs.lanServerUrl ?: "")) {
                if (cleanLan.isBlank()) {
                    prefs.lanServerUrl = null
                } else {
                    prefs.lanServerUrl = PreferencesManager.normalizeUrl(cleanLan) ?: cleanLan
                }
            }
        }
    }
    val currentPlatform by prefs.gatewayPlatformFlow.collectAsState()
    val isDemoMode by prefs.isDemoModeFlow.collectAsState()
    val gatewayDesc = when (currentPlatform?.lowercase()) {
        "windows", "win" -> "Windows 网关".loc
        "darwin", "macos", "mac" -> "Mac 网关".loc
        "linux" -> "Linux 网关".loc
        else -> "电脑网关".loc
    }
    val hasMultipleGateways = isPaired && gwProfiles.size > 1
    val activeHostLabel = gwProfiles.firstOrNull { it.id == gwActiveId }?.resolvedDisplayName
        ?: gwProfiles.firstOrNull()?.resolvedDisplayName
        ?: gatewayDesc

    var settingsSearchQuery by remember { mutableStateOf("") }

    LaunchedEffect(Unit) {
        connectionManager.probeEndpoints(prefs)
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 16.dp, vertical = 14.dp)
            .navigationBarsPadding(),
        verticalArrangement = Arrangement.spacedBy(20.dp)
    ) {
        // MARK: - 0. Settings Search (2.39.0)
        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            OutlinedTextField(
                value = settingsSearchQuery,
                onValueChange = { settingsSearchQuery = it },
                singleLine = true,
                placeholder = { Text("搜索设置项…".loc, fontSize = 13.5.sp, color = colors.textMuted) },
                leadingIcon = {
                    Icon(
                        imageVector = Icons.Default.Search,
                        contentDescription = null,
                        tint = colors.textMuted,
                        modifier = Modifier.size(18.dp)
                    )
                },
                trailingIcon = {
                    if (settingsSearchQuery.isNotEmpty()) {
                        IconButton(onClick = { settingsSearchQuery = "" }) {
                            Icon(
                                imageVector = Icons.Default.Close,
                                contentDescription = "清除".loc,
                                tint = colors.textMuted,
                                modifier = Modifier.size(16.dp)
                            )
                        }
                    }
                },
                shape = RoundedCornerShape(12.dp),
                modifier = Modifier.fillMaxWidth()
            )
            val q = settingsSearchQuery.trim().lowercase()
            if (q.isNotEmpty()) {
                val searchLocaleKey = LocalConfiguration.current.locales.toLanguageTags()
                val showSmartTrSearch = remember(L10n.getLanguagePreference(), searchLocaleKey) {
                    com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.current().shouldShowSmartTranslation
                }
                data class SearchTarget(val label: String, val keywords: String, val action: () -> Unit)
                val allTargets = buildList {
                    add(SearchTarget("首页界面".loc, "home interface home list title quota group workspace folder status filter git branch pace cursor host 首页 界面 列表 标题 配额 分组 工作区 状态 筛选 分支 标签 配额条 匀速 刻度 主机名") { onOpenHomeList() })
                    add(SearchTarget("对话界面".loc, "chat interface task assist overview hub top bar badge floating pill bottom bar tool details context meter launchpad model picker quota window 对话 界面 任务辅助 顶栏徽标 悬浮胶囊 概览 浮层 底部任务栏 工具 详情 上下文 胶囊 启动台 模型 余量 窗口") { onOpenChatInterface() })
                    add(SearchTarget("输入与交互".loc, "input interaction floating composer glass attachment popover permission chip voice call dictation queue merge confirm stop 输入 交互 悬浮输入框 气泡 附件 权限胶囊 语音 通话 听写 队列 合并 停止 二次确认") { onOpenInputInteraction() })
                    add(SearchTarget("Agent 权限模式".loc, "permission sandbox turbo auto strict review 权限 沙箱 审批 全自动") { onOpenAgentPermissions() })
                    add(SearchTarget("MCP 工具与技能看板".loc, "mcp skills plugins automations 技能 插件 定时任务") { onOpenMcpSkills() })
                    add(SearchTarget("智能辅助".loc, "ai assist prompt compact rehydrate hooks lifecycle engine api key 辅助 提示词 回灌 钩子 生命周期 引擎") { onOpenAIAssist() })
                    if (showSmartTrSearch) {
                        add(SearchTarget("智能翻译".loc, "smart translation translate title outline status step swarm voice logs 翻译 智能翻译 标题 导轨 状态 步骤 蜂群 通话摘要 日志 诊断") { onOpenSmartTranslation() })
                    }
                    if (isPaired && !isDemoMode) {
                        add(SearchTarget("已配对主机".loc, "paired host gateway device 配对 主机 网关") { onOpenPairedHosts() })
                    }
                    add(SearchTarget("网络诊断".loc, "network lan custom url probe diagnostics 网络 诊断 地址 局域网") { onOpenNetworkDiagnostics() })
                    add(SearchTarget("文件与存储".loc, "files storage upload transfer cache 文件 存储 缓存 预览 下载") { onOpenFilesAndStorage() })
                    add(SearchTarget("实时活动".loc, "live updates live activities dynamic island lock screen stop approve button summary privacy 实时活动 灵动岛 锁屏 停止 审批 按钮 标题 摘要 隐私") { onOpenLiveActivities() })
                    add(SearchTarget("提醒内容".loc, "notification alert push sound 通知 提醒 推送 声音") { onOpenNotificationAlerts() })
                    add(SearchTarget("通知提示音".loc, "sound ringtone audio 提示音 声音 铃声") { onOpenNotificationSounds() })
                    val externalPushKeywords = if (L10n.currentLang == L10n.AppLang.ZH) {
                        "bark feishu dingtalk webhook external push 外部推送 飞书 钉钉 推送渠道"
                    } else {
                        "telegram discord slack webhook external push notification alert"
                    }
                    add(SearchTarget("外部推送渠道".loc, externalPushKeywords) { onOpenExternalPushChannels() })
                    add(SearchTarget("宿主机更新".loc, "update changelog version 更新 版本 桌面端 网关") { onOpenHostUpdates() })
                }
                val hits = allTargets.filter {
                    it.label.lowercase().contains(q) || it.keywords.contains(q)
                }
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(12.dp))
                        .background(colors.surface)
                        .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                ) {
                    if (hits.isEmpty()) {
                        Text(
                            text = "未找到匹配的设置项".loc,
                            color = colors.textMuted,
                            fontSize = 13.sp,
                            modifier = Modifier.padding(horizontal = 16.dp, vertical = 12.dp)
                        )
                    } else {
                        hits.forEachIndexed { idx, hit ->
                            if (idx > 0) {
                                HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                            }
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clickable {
                                        settingsSearchQuery = ""
                                        hit.action()
                                    }
                                    .padding(horizontal = 16.dp, vertical = 12.dp),
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Text(
                                    text = hit.label,
                                    color = colors.textPrimary,
                                    fontSize = 14.sp,
                                    fontWeight = FontWeight.Medium,
                                    modifier = Modifier.weight(1f)
                                )
                                Icon(
                                    imageVector = Icons.AutoMirrored.Filled.NavigateNext,
                                    contentDescription = null,
                                    tint = colors.textMuted,
                                    modifier = Modifier.size(16.dp)
                                )
                            }
                        }
                    }
                }
            }
        }

        // MARK: - 1. 设备配对与鉴权 (方案 B · 1:1 iOS 对齐)
        val hostCount = gwProfiles.size
        val canManageHosts = isPaired && !isDemoMode
        SettingsSection(
            title = "设备配对".loc,
            footer = when {
                isDemoMode -> "当前为演示模式，数据均为模拟，不会连接任何电脑。".loc
                canManageHosts && hostCount > 1 -> "已配对 %d 台主机，当前连接「%s」。点击上方可查看设备 ID、切换或添加更多电脑主机。".loc(hostCount, activeHostLabel)
                canManageHosts -> "管理当前设备与「%s」的配对状态。点击上方可查看设备 ID、切换或添加更多电脑主机。".loc(activeHostLabel)
                else -> "请先完成与电脑端网关的扫码或手动配对。".loc
            }
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                if (canManageHosts) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable { onOpenPairedHosts() }
                            .padding(horizontal = 16.dp, vertical = 14.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Text(
                            text = "已配对主机".loc,
                            color = colors.textPrimary,
                            fontSize = 15.sp,
                            maxLines = 1
                        )
                        Spacer(modifier = Modifier.width(12.dp))
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(5.dp),
                            modifier = Modifier.weight(1f, fill = false)
                        ) {
                            Icon(
                                imageVector = Icons.Default.CheckCircle,
                                contentDescription = "Paired",
                                tint = colors.accentGreen,
                                modifier = Modifier.size(16.dp)
                            )
                            Text(
                                text = activeHostLabel,
                                color = colors.textSecondary,
                                fontSize = 14.sp,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f, fill = false)
                            )
                            if (hostCount > 1) {
                                Text(
                                    text = "$hostCount",
                                    color = colors.textSecondary,
                                    fontSize = 11.5.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(999.dp))
                                        .background(colors.textPrimary.copy(alpha = 0.08f))
                                        .padding(horizontal = 6.dp, vertical = 1.5.dp)
                                )
                            }
                            Icon(
                                imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                                contentDescription = null,
                                tint = colors.textMuted,
                                modifier = Modifier.size(18.dp)
                            )
                        }
                    }
                } else {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 16.dp, vertical = 14.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Text(text = "配对状态".loc, color = colors.textPrimary, fontSize = 15.sp)
                        Spacer(modifier = Modifier.width(12.dp))
                        if (isPaired) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(5.dp)
                            ) {
                                Icon(
                                    imageVector = Icons.Default.CheckCircle,
                                    contentDescription = "Paired",
                                    tint = colors.accentGreen,
                                    modifier = Modifier.size(16.dp)
                                )
                                Text(
                                    text = "演示模式".loc,
                                    color = colors.textSecondary,
                                    fontSize = 14.sp,
                                    maxLines = 1
                                )
                            }
                        } else {
                            Text(text = "未配对".loc, color = colors.textSecondary, fontSize = 14.sp)
                        }
                    }
                }

                if (isPaired) {
                    HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable { onPromptUnpair() }
                            .padding(horizontal = 16.dp, vertical = 14.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Text(
                            text = if (isDemoMode) "退出演示模式".loc else "解除设备配对".loc,
                            color = colors.accentRed,
                            fontSize = 15.sp
                        )
                    }
                }
            }
        }

        // MARK: - 2. 网络 (实时连接状态 + 局域网与自定义平铺，主域名后台智能路由，1:1 对齐 iOS)
        val endpointStatuses by connectionManager.endpointStatuses.collectAsState()
        val isProbingEndpoints by connectionManager.isProbing.collectAsState()
        val activeGatewayBaseUrl by prefs.gatewayBaseUrlFlow.collectAsState()
        val nowMs by produceState(System.currentTimeMillis()) {
            while (true) {
                delay(1_000L)
                value = System.currentTimeMillis()
            }
        }
        val activeEndpointUrl = activeGatewayBaseUrl?.takeIf { it.isNotBlank() }
            ?: prefs.primaryCloudUrl?.takeIf { it.isNotBlank() }
            ?: prefs.lanServerUrl?.takeIf { it.isNotBlank() }
        val activeRoute = activeEndpointUrl?.let {
            ConnectionManager.classifyRoute(
                urlString = it,
                lanUrl = prefs.lanServerUrl,
                customUrl = prefs.customServerUrl,
                isE2eeReady = E2eeCrypto.isReady(prefs)
            )
        }
        val activeEndpointKey = ConnectionManager.normalizedEndpointKey(activeEndpointUrl)
        val activeEndpointStatus = activeEndpointKey?.let { key ->
            endpointStatuses.entries.firstOrNull { ConnectionManager.normalizedEndpointKey(it.key) == key }?.value
        }
        val latencySuffix = if (activeEndpointStatus?.isReachable == true && activeEndpointStatus.latencyMs > 0L) {
            " · ${activeEndpointStatus.latencyMs.coerceAtLeast(1L)}ms"
        } else {
            ""
        }
        val (statusDotColor, statusSummaryText, statusTextColor) = when {
            isDemoMode -> Triple(colors.accentGreen, "演示模式".loc, colors.textSecondary)
            !isPaired -> Triple(colors.textMuted, "未配对".loc, colors.textSecondary)
            linkSnapshot != null -> {
                when (LinkHealth.evaluate(linkSnapshot, nowMs)) {
                    LinkHealthState.CONNECTED -> {
                        val label = activeRoute?.shortLabel ?: "已连接电脑".loc
                        Triple(colors.accentGreen, "$label$latencySuffix", colors.textSecondary)
                    }
                    LinkHealthState.ATTENTION -> {
                        val label = when {
                            linkSnapshot.desktop == "down" -> "电脑端未就绪".loc
                            !linkSnapshot.connected -> "重连中".loc
                            else -> "连接不稳".loc
                        }
                        Triple(colors.accentOrange, label, colors.accentOrange)
                    }
                    LinkHealthState.DISCONNECTED -> Triple(colors.accentRed, "未连接".loc, colors.accentRed)
                    LinkHealthState.UNKNOWN -> when {
                        isProbingEndpoints -> Triple(colors.textMuted, "测速中...".loc, colors.textSecondary)
                        activeEndpointStatus?.isReachable == true && activeRoute != null ->
                            Triple(colors.accentGreen, "${activeRoute.shortLabel}$latencySuffix", colors.textSecondary)
                        else -> Triple(colors.textMuted, "连接中".loc, colors.textSecondary)
                    }
                }
            }
            isProbingEndpoints -> Triple(colors.textMuted, "测速中...".loc, colors.textSecondary)
            activeEndpointStatus?.isReachable == true -> {
                val label = activeRoute?.shortLabel ?: "已连接电脑".loc
                Triple(colors.accentGreen, "$label$latencySuffix", colors.textSecondary)
            }
            activeEndpointStatus != null -> Triple(colors.accentRed, "未连接".loc, colors.accentRed)
            else -> Triple(colors.textMuted, activeRoute?.shortLabel ?: "连接中".loc, colors.textSecondary)
        }

        SettingsSection(
            title = "网络".loc,
            footer = "配置局域网或自定义节点直连地址（如 Tailscale/VPN/DDNS）。点击「保存」即可保存并立即测速探活。".loc
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                // 顶部入口：连接状态（点进二级页查看链路明细与四步链路自检）
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable { onOpenNetworkDiagnostics() }
                        .padding(horizontal = 16.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        text = "连接状态".loc,
                        color = colors.textPrimary,
                        fontSize = 15.sp,
                        maxLines = 1
                    )
                    Spacer(modifier = Modifier.width(12.dp))
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                        modifier = Modifier.weight(1f, fill = false)
                    ) {
                        Box(
                            modifier = Modifier
                                .size(8.dp)
                                .clip(CircleShape)
                                .background(statusDotColor)
                        )
                        Text(
                            text = statusSummaryText,
                            color = statusTextColor,
                            fontSize = 14.sp,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f, fill = false)
                        )
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                            contentDescription = null,
                            tint = colors.textMuted,
                            modifier = Modifier.size(18.dp)
                        )
                    }
                }

                HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)

                // 第一行：局域网 (扫码配对默认填写)
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 16.dp, vertical = 12.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Text(
                            text = "局域网".loc,
                            color = colors.textPrimary,
                            fontSize = 15.sp,
                            fontWeight = FontWeight.Medium
                        )

                        val currentSavedLan = prefs.lanServerUrl ?: ""
                        val isLanDirty = lanAddress.trim().trimEnd('/') != currentSavedLan
                        Box(
                            modifier = Modifier
                                .clip(RoundedCornerShape(6.dp))
                                .background(if (isLanDirty) colors.accentIndigo else colors.accentIndigo.copy(alpha = 0.12f))
                                .clickable { saveLanAddress() }
                                .padding(horizontal = 10.dp, vertical = 4.dp)
                        ) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(4.dp)
                            ) {
                                if (!isLanDirty && currentSavedLan.isNotBlank()) {
                                    Icon(
                                        imageVector = Icons.Default.Check,
                                        contentDescription = null,
                                        tint = colors.accentIndigo,
                                        modifier = Modifier.size(13.dp)
                                    )
                                    Text(
                                        text = "已保存".loc,
                                        fontSize = 12.sp,
                                        fontWeight = FontWeight.Medium,
                                        color = colors.accentIndigo
                                    )
                                } else {
                                    Text(
                                        text = "保存".loc,
                                        fontSize = 12.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        color = if (isLanDirty) Color.White else colors.accentIndigo
                                    )
                                }
                            }
                        }
                    }

                    BasicTextField(
                        value = lanAddress,
                        onValueChange = { newVal ->
                            lanAddress = newVal
                        },
                        textStyle = androidx.compose.ui.text.TextStyle(
                            color = colors.textPrimary,
                            fontSize = 13.sp,
                            fontFamily = FontFamily.Monospace
                        ),
                        singleLine = true,
                        keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(
                            keyboardType = androidx.compose.ui.text.input.KeyboardType.Uri,
                            imeAction = androidx.compose.ui.text.input.ImeAction.Done
                        ),
                        keyboardActions = androidx.compose.foundation.text.KeyboardActions(
                            onDone = { saveLanAddress() }
                        ),
                        modifier = Modifier.fillMaxWidth(),
                        decorationBox = { innerTextField ->
                            if (lanAddress.isBlank()) {
                                Text(
                                    text = "如 http://192.168.1.50:58900".loc,
                                    color = colors.textMuted,
                                    fontSize = 13.sp,
                                    fontFamily = FontFamily.Monospace
                                )
                            }
                            innerTextField()
                        }
                    )
                }

                HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)

                // 第二行：自定义 (留给用户自己配置，如 Tailscale)
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 16.dp, vertical = 12.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Text(
                            text = "自定义".loc,
                            color = colors.textPrimary,
                            fontSize = 15.sp,
                            fontWeight = FontWeight.Medium
                        )

                        val currentSavedCustom = prefs.customServerUrl ?: ""
                        val isCustomDirty = customAddress.trim().trimEnd('/') != currentSavedCustom
                        Box(
                            modifier = Modifier
                                .clip(RoundedCornerShape(6.dp))
                                .background(if (isCustomDirty) colors.accentIndigo else colors.accentIndigo.copy(alpha = 0.12f))
                                .clickable { saveCustomAddress() }
                                .padding(horizontal = 10.dp, vertical = 4.dp)
                        ) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(4.dp)
                            ) {
                                if (!isCustomDirty && currentSavedCustom.isNotBlank()) {
                                    Icon(
                                        imageVector = Icons.Default.Check,
                                        contentDescription = null,
                                        tint = colors.accentIndigo,
                                        modifier = Modifier.size(13.dp)
                                    )
                                    Text(
                                        text = "已保存".loc,
                                        fontSize = 12.sp,
                                        fontWeight = FontWeight.Medium,
                                        color = colors.accentIndigo
                                    )
                                } else {
                                    Text(
                                        text = "保存".loc,
                                        fontSize = 12.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        color = if (isCustomDirty) Color.White else colors.accentIndigo
                                    )
                                }
                            }
                        }
                    }

                    BasicTextField(
                        value = customAddress,
                        onValueChange = { newVal ->
                            customAddress = newVal
                        },
                        textStyle = androidx.compose.ui.text.TextStyle(
                            color = colors.textPrimary,
                            fontSize = 13.sp,
                            fontFamily = FontFamily.Monospace
                        ),
                        singleLine = true,
                        keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(
                            keyboardType = androidx.compose.ui.text.input.KeyboardType.Uri,
                            imeAction = androidx.compose.ui.text.input.ImeAction.Done
                        ),
                        keyboardActions = androidx.compose.foundation.text.KeyboardActions(
                            onDone = { saveCustomAddress() }
                        ),
                        modifier = Modifier.fillMaxWidth(),
                        decorationBox = { innerTextField ->
                            if (customAddress.isBlank()) {
                                Text(
                                    text = "如 http://100.x.x.x:58900".loc,
                                    color = colors.textMuted,
                                    fontSize = 13.sp,
                                    fontFamily = FontFamily.Monospace
                                )
                            }
                            innerTextField()
                        }
                    )
                }

                val cfDisplayOrigin = remember(customAddress) {
                    val trimmed = customAddress.trim().trimEnd('/')
                    val normalized = PreferencesManager.normalizeUrl(trimmed) ?: trimmed
                    com.antigravity.mobile.data.service.CloudflareAccessAuth.displayOrigin(normalized)
                }
                if (cfDisplayOrigin != null) {
                    val cfTeal = Color(0xFF14B8A6)
                    val cfCanSave =
                        com.antigravity.mobile.data.service.CloudflareAccessAuth.sanitizeHeaderValue(cfAccessClientId) != null &&
                            com.antigravity.mobile.data.service.CloudflareAccessAuth.sanitizeHeaderValue(cfAccessClientSecret) != null
                    val isCfDirty =
                        (com.antigravity.mobile.data.service.CloudflareAccessAuth.sanitizeHeaderValue(cfAccessClientId) ?: "") != (prefs.cfAccessClientId ?: "") ||
                            (com.antigravity.mobile.data.service.CloudflareAccessAuth.sanitizeHeaderValue(cfAccessClientSecret) ?: "") != (prefs.cfAccessClientSecret ?: "")

                    HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)

                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 16.dp, vertical = 12.dp),
                        verticalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable { cfAccessExpanded = !cfAccessExpanded },
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Default.Security,
                                contentDescription = null,
                                tint = if (cfAccessHasSaved) cfTeal else colors.textSecondary,
                                modifier = Modifier.size(16.dp)
                            )
                            Text(
                                text = "Cloudflare Access",
                                color = colors.textPrimary,
                                fontSize = 15.sp,
                                fontWeight = FontWeight.Medium,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f)
                            )
                            Box(
                                modifier = Modifier
                                    .clip(RoundedCornerShape(999.dp))
                                    .background(if (cfAccessHasSaved) cfTeal.copy(alpha = 0.14f) else colors.textSecondary.copy(alpha = 0.12f))
                                    .padding(horizontal = 8.dp, vertical = 2.dp)
                            ) {
                                Text(
                                    text = if (cfAccessHasSaved) "已配置".loc else "可选".loc,
                                    fontSize = 11.5.sp,
                                    fontWeight = FontWeight.Medium,
                                    color = if (cfAccessHasSaved) cfTeal else colors.textSecondary
                                )
                            }
                            Icon(
                                imageVector = if (cfAccessExpanded) Icons.Default.ExpandLess else Icons.Default.ExpandMore,
                                contentDescription = null,
                                tint = colors.textSecondary,
                                modifier = Modifier.size(18.dp)
                            )
                        }

                        if (cfAccessExpanded) {
                            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                                    Text(
                                        text = "CF-Access-Client-Id",
                                        fontSize = 12.sp,
                                        fontWeight = FontWeight.Medium,
                                        color = colors.textSecondary
                                    )
                                    CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
                                        BasicTextField(
                                            value = cfAccessClientId,
                                            onValueChange = {
                                                cfAccessClientId = it
                                                cfAccessSavedFeedback = false
                                            },
                                            textStyle = TextStyle(
                                                color = colors.textPrimary,
                                                fontSize = 13.sp,
                                                fontFamily = FontFamily.Monospace
                                            ),
                                            singleLine = true,
                                            cursorBrush = SolidColor(cfTeal),
                                            modifier = Modifier
                                                .fillMaxWidth()
                                                .clip(RoundedCornerShape(8.dp))
                                                .background(colors.surfaceVariant)
                                                .padding(horizontal = 10.dp, vertical = 9.dp),
                                            decorationBox = { inner ->
                                                if (cfAccessClientId.isBlank()) {
                                                    Text(
                                                        text = "xxxxxxxx.access",
                                                        color = colors.textMuted,
                                                        fontSize = 13.sp,
                                                        fontFamily = FontFamily.Monospace
                                                    )
                                                }
                                                inner()
                                            }
                                        )
                                    }
                                }

                                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                                    Text(
                                        text = "CF-Access-Client-Secret",
                                        fontSize = 12.sp,
                                        fontWeight = FontWeight.Medium,
                                        color = colors.textSecondary
                                    )
                                    Row(
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .clip(RoundedCornerShape(8.dp))
                                            .background(colors.surfaceVariant)
                                            .padding(horizontal = 10.dp, vertical = 9.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                                    ) {
                                        CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
                                            BasicTextField(
                                                value = cfAccessClientSecret,
                                                onValueChange = {
                                                    cfAccessClientSecret = it
                                                    cfAccessSavedFeedback = false
                                                },
                                                textStyle = TextStyle(
                                                    color = colors.textPrimary,
                                                    fontSize = 13.sp,
                                                    fontFamily = FontFamily.Monospace
                                                ),
                                                singleLine = true,
                                                visualTransformation = if (cfAccessSecretVisible) VisualTransformation.None else PasswordVisualTransformation(),
                                                cursorBrush = SolidColor(cfTeal),
                                                modifier = Modifier.weight(1f),
                                                decorationBox = { inner ->
                                                    if (cfAccessClientSecret.isBlank()) {
                                                        Text(
                                                            text = "••••••••••••••••",
                                                            color = colors.textMuted,
                                                            fontSize = 13.sp,
                                                            fontFamily = FontFamily.Monospace
                                                        )
                                                    }
                                                    inner()
                                                }
                                            )
                                        }
                                        Icon(
                                            imageVector = if (cfAccessSecretVisible) Icons.Default.VisibilityOff else Icons.Default.Visibility,
                                            contentDescription = null,
                                            tint = colors.textSecondary,
                                            modifier = Modifier
                                                .size(16.dp)
                                                .clickable { cfAccessSecretVisible = !cfAccessSecretVisible }
                                        )
                                    }
                                }

                                Text(
                                    text = "仅向 %s 携带 · 加密存储".loc(cfDisplayOrigin),
                                    fontSize = 11.5.sp,
                                    color = colors.textSecondary,
                                    lineHeight = 16.sp
                                )

                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    verticalAlignment = Alignment.CenterVertically
                                ) {
                                    if (cfAccessHasSaved || cfAccessClientId.isNotEmpty() || cfAccessClientSecret.isNotEmpty()) {
                                        Text(
                                            text = "清除凭据".loc,
                                            fontSize = 12.5.sp,
                                            fontWeight = FontWeight.Medium,
                                            color = colors.accentRed,
                                            modifier = Modifier
                                                .clickable { clearCfAccessCredentials() }
                                                .padding(vertical = 4.dp)
                                        )
                                    }
                                    Spacer(modifier = Modifier.weight(1f))
                                    Box(
                                        modifier = Modifier
                                            .clip(RoundedCornerShape(999.dp))
                                            .background(
                                                when {
                                                    cfAccessSavedFeedback && !isCfDirty -> cfTeal.copy(alpha = 0.14f)
                                                    cfCanSave -> cfTeal
                                                    else -> colors.textSecondary.copy(alpha = 0.16f)
                                                }
                                            )
                                            .clickable(enabled = cfCanSave) { saveCfAccessCredentials() }
                                            .padding(horizontal = 12.dp, vertical = 5.dp)
                                    ) {
                                        if (cfAccessSavedFeedback && !isCfDirty) {
                                            Row(
                                                verticalAlignment = Alignment.CenterVertically,
                                                horizontalArrangement = Arrangement.spacedBy(3.dp)
                                            ) {
                                                Icon(
                                                    imageVector = Icons.Default.Check,
                                                    contentDescription = null,
                                                    tint = cfTeal,
                                                    modifier = Modifier.size(12.dp)
                                                )
                                                Text(
                                                    text = "已保存".loc,
                                                    fontSize = 12.sp,
                                                    fontWeight = FontWeight.Medium,
                                                    color = cfTeal
                                                )
                                            }
                                        } else {
                                            Text(
                                                text = "保存凭据".loc,
                                                fontSize = 12.sp,
                                                fontWeight = FontWeight.SemiBold,
                                                color = if (cfCanSave) Color.White else colors.textSecondary
                                            )
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }

        // MARK: - 3. 模型
        DefaultModelSection(
            prefs = prefs,
            onLoadModels = onLoadModels,
            onSaveFavoriteModels = onSaveFavoriteModels,
            onSaveOrchestratorExecutorModel = onSaveOrchestratorExecutorModel
        )

        // MARK: - 4. 扩展与能力（Agent 权限模式二级入口 + MCP 工具与技能看板 + 智能辅助 + 智能翻译）
        val summaryLocaleKey = LocalConfiguration.current.locales.toLanguageTags()
        val devLangForSummary = remember(L10n.getLanguagePreference(), summaryLocaleKey) {
            com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.current()
        }
        val showSmartTransRow = devLangForSummary.shouldShowSmartTranslation
        SettingsSection(
            title = "扩展与能力".loc,
            footer = if (showSmartTransRow) {
                "配置 Agent 权限模式、查看 MCP 工具与技能，并按需开启智能辅助与智能翻译。".loc
            } else {
                "配置 Agent 权限模式、查看 MCP 工具与技能，并按需开启提示词建议与压缩后上下文回灌。".loc
            }
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable { onOpenAgentPermissions() }
                        .padding(horizontal = 16.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Text(
                        text = "Agent 权限模式".loc,
                        color = colors.textPrimary,
                        fontSize = 15.sp,
                        fontWeight = FontWeight.Medium,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f).padding(end = 8.dp)
                    )
                    Text(
                        text = com.antigravity.mobile.data.model.PermissionStateResponse.compactLabel(globalPermMode),
                        color = if (globalPermMode == "turbo") colors.accentOrange else colors.textSecondary,
                        fontSize = 13.5.sp,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.widthIn(max = 156.dp).padding(end = 6.dp)
                    )
                    Icon(
                        imageVector = Icons.AutoMirrored.Filled.NavigateNext,
                        contentDescription = null,
                        tint = colors.textMuted,
                        modifier = Modifier.size(16.dp)
                    )
                }
                HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable { onOpenMcpSkills() }
                        .padding(horizontal = 16.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Column(modifier = Modifier.weight(1f).padding(end = 8.dp)) {
                        Text(
                            text = "MCP 工具与技能看板".loc,
                            color = colors.textPrimary,
                            fontSize = 15.sp,
                            fontWeight = FontWeight.Medium
                        )
                        Text(
                            text = "MCP / 技能 / 插件 / 定时任务 / 后台".loc,
                            color = colors.textMuted,
                            fontSize = 11.5.sp
                        )
                    }
                    Icon(
                        imageVector = Icons.AutoMirrored.Filled.NavigateNext,
                        contentDescription = null,
                        tint = colors.textMuted,
                        modifier = Modifier.size(16.dp)
                    )
                }
                HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                fun enabledCountLabel(count: Int): String = when (L10n.currentLang) {
                    L10n.AppLang.EN -> "$count Enabled"
                    L10n.AppLang.JA -> "$count 件有効"
                    L10n.AppLang.TR -> "$count Etkin"
                    L10n.AppLang.VI -> "Đã bật $count"
                    L10n.AppLang.KO -> "${count}개 활성"
                    L10n.AppLang.PT_BR -> "$count ativados"
                    L10n.AppLang.RU -> "Вкл.: $count"
                    L10n.AppLang.ES -> "$count activados"
                    L10n.AppLang.DE -> "$count aktiv"
                    L10n.AppLang.FR -> "$count activés"
                    L10n.AppLang.ID -> "$count aktif"
                    L10n.AppLang.TH -> "เปิดอยู่ $count รายการ"
                    L10n.AppLang.IT -> "$count attivi"
                    L10n.AppLang.PL -> "Wł.: $count"
                    L10n.AppLang.AR -> "$count مفعّلة"
                    L10n.AppLang.UK -> "Увімк.: $count"
                    L10n.AppLang.HE -> "$count פעילים"
                    L10n.AppLang.MS -> "$count diaktifkan"
                    L10n.AppLang.ZH_HANT -> "已開啟 $count 項"
                    L10n.AppLang.ZH -> "已开启 $count 项"
                }
                fun customApiShortLabel(): String = when (L10n.currentLang) {
                    L10n.AppLang.EN -> "Custom API"
                    L10n.AppLang.JA -> "カスタム API"
                    L10n.AppLang.TR -> "Özel API"
                    L10n.AppLang.VI -> "API tùy chỉnh"
                    L10n.AppLang.KO -> "사용자 지정 API"
                    L10n.AppLang.PT_BR -> "API personalizada"
                    L10n.AppLang.RU -> "Свой API"
                    L10n.AppLang.ES -> "API personalizada"
                    L10n.AppLang.DE -> "Eigene API"
                    L10n.AppLang.FR -> "API personnalisée"
                    L10n.AppLang.ID -> "API Kustom"
                    L10n.AppLang.TH -> "API กำหนดเอง"
                    L10n.AppLang.IT -> "API personalizzata"
                    L10n.AppLang.PL -> "Własne API"
                    L10n.AppLang.AR -> "API مخصصة"
                    L10n.AppLang.UK -> "Власний API"
                    L10n.AppLang.HE -> "API מותאם"
                    L10n.AppLang.MS -> "API Tersuai"
                    L10n.AppLang.ZH_HANT -> "自訂 API"
                    L10n.AppLang.ZH -> "自有 API"
                }
                val aiSummary = run {
                    val nextOn = aiAssistStatus.prefs.nextPromptEnabled
                    val rehydrateOn = aiAssistStatus.prefs.postCompactRehydrateEnabled
                    val enabledCount = listOf(nextOn, rehydrateOn).count { it }
                    when {
                        enabledCount >= 2 -> enabledCountLabel(enabledCount)
                        nextOn -> when (L10n.currentLang) {
                            L10n.AppLang.EN -> "Prompt Suggestions"
                            L10n.AppLang.JA -> "プロンプト提案"
                            L10n.AppLang.TR -> "İstem Önerileri"
                            L10n.AppLang.VI -> "Gợi ý lệnh"
                            L10n.AppLang.KO -> "프롬프트 제안"
                            L10n.AppLang.PT_BR -> "Sugestões de Prompt"
                            L10n.AppLang.RU -> "Подсказки промптов"
                            L10n.AppLang.ES -> "Sugerencias de prompt"
                            L10n.AppLang.DE -> "Prompt-Vorschläge"
                            L10n.AppLang.FR -> "Suggestions de prompt"
                            L10n.AppLang.ID -> "Saran Prompt"
                            L10n.AppLang.TH -> "แนะนำพรอมต์"
                            L10n.AppLang.IT -> "Suggerimenti prompt"
                            L10n.AppLang.PL -> "Sugestie promptów"
                            L10n.AppLang.AR -> "اقتراحات الأوامر"
                            L10n.AppLang.UK -> "Підказки промптів"
                            L10n.AppLang.HE -> "הצעות פרומפטים"
                            L10n.AppLang.MS -> "Cadangan Prom"
                            L10n.AppLang.ZH_HANT -> "提示詞建議"
                            L10n.AppLang.ZH -> "提示词建议"
                        }
                        rehydrateOn -> when (L10n.currentLang) {
                            L10n.AppLang.EN -> "Context Rehydration"
                            L10n.AppLang.JA -> "圧縮後コンテキスト復元"
                            L10n.AppLang.TR -> "Bağlam Geri Yükleme"
                            L10n.AppLang.VI -> "Khôi phục ngữ cảnh"
                            L10n.AppLang.KO -> "컨텍스트 복원"
                            L10n.AppLang.PT_BR -> "Reidratação de Contexto"
                            L10n.AppLang.RU -> "Восстановление контекста"
                            L10n.AppLang.ES -> "Rehidratación de contexto"
                            L10n.AppLang.DE -> "Kontext-Wiederherstellung"
                            L10n.AppLang.FR -> "Restauration du contexte"
                            L10n.AppLang.ID -> "Pulihkan Konteks"
                            L10n.AppLang.TH -> "กู้คืนบริบท"
                            L10n.AppLang.IT -> "Ripristino contesto"
                            L10n.AppLang.PL -> "Przywracanie kontekstu"
                            L10n.AppLang.AR -> "استعادة السياق"
                            L10n.AppLang.UK -> "Відновлення контексту"
                            L10n.AppLang.HE -> "שחזור הקשר"
                            L10n.AppLang.MS -> "Pemulihan Konteks"
                            L10n.AppLang.ZH_HANT -> "壓縮後回填"
                            L10n.AppLang.ZH -> "压缩后回灌"
                        }
                        aiAssistStatus.usingCustomEngine -> customApiShortLabel()
                        else -> "已关闭".loc
                    }
                }
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable { onOpenAIAssist() }
                        .padding(horizontal = 16.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Text(
                        text = when (L10n.currentLang) {
                            L10n.AppLang.EN -> "AI Assist"
                            L10n.AppLang.JA -> "AI アシスト"
                            L10n.AppLang.TR -> "AI Yardımcı"
                            L10n.AppLang.VI -> "Trợ lý AI"
                            L10n.AppLang.KO -> "AI 어시스트"
                            L10n.AppLang.PT_BR -> "Assistente de IA"
                            L10n.AppLang.RU -> "ИИ-ассистент"
                            L10n.AppLang.ES -> "Asistente IA"
                            L10n.AppLang.DE -> "KI-Assistent"
                            L10n.AppLang.FR -> "Assistant IA"
                            L10n.AppLang.ID -> "Asisten AI"
                            L10n.AppLang.TH -> "ผู้ช่วย AI"
                            L10n.AppLang.IT -> "Assistente AI"
                            L10n.AppLang.PL -> "Asystent AI"
                            L10n.AppLang.AR -> "مساعد AI"
                            L10n.AppLang.UK -> "ШІ-помічник"
                            L10n.AppLang.HE -> "עוזר AI"
                            L10n.AppLang.MS -> "Pembantu AI"
                            L10n.AppLang.ZH_HANT -> "智慧輔助"
                            L10n.AppLang.ZH -> "智能辅助"
                        },
                        color = colors.textPrimary,
                        fontSize = 15.sp,
                        fontWeight = FontWeight.Medium,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f).padding(end = 8.dp)
                    )
                    Text(
                        text = aiSummary,
                        color = colors.textSecondary,
                        fontSize = 13.5.sp,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.widthIn(max = 175.dp).padding(end = 6.dp)
                    )
                    Icon(
                        imageVector = Icons.AutoMirrored.Filled.NavigateNext,
                        contentDescription = null,
                        tint = colors.textMuted,
                        modifier = Modifier.size(16.dp)
                    )
                }
                if (showSmartTransRow) {
                    HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                    val smartTrSummary = run {
                        val titleOn = aiAssistStatus.prefs.titleTranslateEnabled
                        val chapterOn = aiAssistStatus.prefs.chapterTitleTranslateEnabled
                        val liveStatusOn = aiAssistStatus.prefs.liveStatusTranslateEnabled
                        val detailOn = aiAssistStatus.prefs.stepDetailTranslateEnabled
                        val swarmOn = aiAssistStatus.prefs.swarmTranslateEnabled
                        val voiceSummaryOn = aiAssistStatus.prefs.voiceSummaryTranslateEnabled
                        val enabledCount = listOf(titleOn, chapterOn, liveStatusOn, detailOn, swarmOn, voiceSummaryOn).count { it }
                        val baseLabel = when {
                            enabledCount >= 2 -> enabledCountLabel(enabledCount)
                            titleOn -> when (L10n.currentLang) {
                                L10n.AppLang.EN -> "Title Translation"
                                L10n.AppLang.JA -> "タイトル翻訳"
                                L10n.AppLang.TR -> "Başlık Çevirisi"
                                L10n.AppLang.VI -> "Dịch tiêu đề"
                                L10n.AppLang.KO -> "제목 번역"
                                L10n.AppLang.PT_BR -> "Tradução de Título"
                                L10n.AppLang.RU -> "Перевод заголовков"
                                L10n.AppLang.ES -> "Traducción de títulos"
                                L10n.AppLang.DE -> "Titelübersetzung"
                                L10n.AppLang.FR -> "Traduction des titres"
                                L10n.AppLang.ID -> "Terjemah Judul"
                                L10n.AppLang.TH -> "แปลชื่อแชท"
                                L10n.AppLang.IT -> "Traduzione titoli"
                                L10n.AppLang.PL -> "Tłumaczenie tytułów"
                                L10n.AppLang.AR -> "ترجمة العناوين"
                                L10n.AppLang.UK -> "Переклад заголовків"
                                L10n.AppLang.HE -> "תרגום כותרות"
                                L10n.AppLang.MS -> "Terjemahan Tajuk"
                                L10n.AppLang.ZH_HANT -> "標題翻譯"
                                L10n.AppLang.ZH -> "标题翻译"
                            }
                            chapterOn -> when (L10n.currentLang) {
                                L10n.AppLang.EN -> "Outline Translation"
                                L10n.AppLang.JA -> "アウトライン翻訳"
                                L10n.AppLang.TR -> "Anahat Çevirisi"
                                L10n.AppLang.VI -> "Dịch mục lục"
                                L10n.AppLang.KO -> "개요 번역"
                                L10n.AppLang.PT_BR -> "Tradução de Tópicos"
                                L10n.AppLang.RU -> "Перевод оглавления"
                                L10n.AppLang.ES -> "Traducción del índice"
                                L10n.AppLang.DE -> "Gliederungsübersetzung"
                                L10n.AppLang.FR -> "Traduction du plan"
                                L10n.AppLang.ID -> "Terjemah Kerangka"
                                L10n.AppLang.TH -> "แปลโครงร่าง"
                                L10n.AppLang.IT -> "Traduzione struttura"
                                L10n.AppLang.PL -> "Tłumaczenie spisu"
                                L10n.AppLang.AR -> "ترجمة الفهرس"
                                L10n.AppLang.UK -> "Переклад змісту"
                                L10n.AppLang.HE -> "תרגום מתווה"
                                L10n.AppLang.MS -> "Terjemahan Rangka"
                                L10n.AppLang.ZH_HANT -> "大綱翻譯"
                                L10n.AppLang.ZH -> "导轨翻译"
                            }
                            liveStatusOn -> when (L10n.currentLang) {
                                L10n.AppLang.EN -> "Status Translation"
                                L10n.AppLang.JA -> "ステータス翻訳"
                                L10n.AppLang.TR -> "Durum Çevirisi"
                                L10n.AppLang.VI -> "Dịch trạng thái"
                                L10n.AppLang.KO -> "상태 번역"
                                L10n.AppLang.PT_BR -> "Tradução de Status"
                                L10n.AppLang.RU -> "Перевод статуса"
                                L10n.AppLang.ES -> "Traducción de estado"
                                L10n.AppLang.DE -> "Statusübersetzung"
                                L10n.AppLang.FR -> "Traduction du statut"
                                L10n.AppLang.ID -> "Terjemah Status"
                                L10n.AppLang.TH -> "แปลสถานะ"
                                L10n.AppLang.IT -> "Traduzione stato"
                                L10n.AppLang.PL -> "Tłumaczenie statusu"
                                L10n.AppLang.AR -> "ترجمة الحالة"
                                L10n.AppLang.UK -> "Переклад статусу"
                                L10n.AppLang.HE -> "תרגום סטטוס"
                                L10n.AppLang.MS -> "Terjemahan Status"
                                L10n.AppLang.ZH_HANT -> "狀態翻譯"
                                L10n.AppLang.ZH -> "状态翻译"
                            }
                            detailOn -> when (L10n.currentLang) {
                                L10n.AppLang.EN -> "Step Translation"
                                L10n.AppLang.JA -> "ステップ翻訳"
                                L10n.AppLang.TR -> "Adım Çevirisi"
                                L10n.AppLang.VI -> "Dịch bước chạy"
                                L10n.AppLang.KO -> "단계 번역"
                                L10n.AppLang.PT_BR -> "Tradução de Etapas"
                                L10n.AppLang.RU -> "Перевод шагов"
                                L10n.AppLang.ES -> "Traducción de pasos"
                                L10n.AppLang.DE -> "Schrittübersetzung"
                                L10n.AppLang.FR -> "Traduction des étapes"
                                L10n.AppLang.ID -> "Terjemah Langkah"
                                L10n.AppLang.TH -> "แปลขั้นตอน"
                                L10n.AppLang.IT -> "Traduzione passaggi"
                                L10n.AppLang.PL -> "Tłumaczenie kroków"
                                L10n.AppLang.AR -> "ترجمة الخطوات"
                                L10n.AppLang.UK -> "Переклад кроків"
                                L10n.AppLang.HE -> "תרגום שלבים"
                                L10n.AppLang.MS -> "Terjemahan Langkah"
                                L10n.AppLang.ZH_HANT -> "步驟翻譯"
                                L10n.AppLang.ZH -> "步骤翻译"
                            }
                            swarmOn -> when (L10n.currentLang) {
                                L10n.AppLang.EN -> "Swarm Translation"
                                L10n.AppLang.JA -> "スウォーム翻訳"
                                L10n.AppLang.TR -> "Swarm Çevirisi"
                                L10n.AppLang.VI -> "Dịch Swarm"
                                L10n.AppLang.KO -> "스웜 번역"
                                L10n.AppLang.PT_BR -> "Tradução do Swarm"
                                L10n.AppLang.RU -> "Перевод Swarm"
                                L10n.AppLang.ES -> "Traducción de Swarm"
                                L10n.AppLang.DE -> "Swarm-Übersetzung"
                                L10n.AppLang.FR -> "Traduction Swarm"
                                L10n.AppLang.ID -> "Terjemah Swarm"
                                L10n.AppLang.TH -> "แปล Swarm"
                                L10n.AppLang.IT -> "Traduzione Swarm"
                                L10n.AppLang.PL -> "Tłumaczenie Swarm"
                                L10n.AppLang.AR -> "ترجمة Swarm"
                                L10n.AppLang.UK -> "Переклад Swarm"
                                L10n.AppLang.HE -> "תרגום Swarm"
                                L10n.AppLang.MS -> "Terjemahan Swarm"
                                L10n.AppLang.ZH_HANT -> "蜂群翻譯"
                                L10n.AppLang.ZH -> "蜂群翻译"
                            }
                            voiceSummaryOn -> when (L10n.currentLang) {
                                L10n.AppLang.EN -> "Call Summary"
                                L10n.AppLang.JA -> "通話要約翻訳"
                                L10n.AppLang.TR -> "Arama Özeti"
                                L10n.AppLang.VI -> "Dịch tóm tắt"
                                L10n.AppLang.KO -> "통화 요약 번역"
                                L10n.AppLang.PT_BR -> "Resumo de Chamada"
                                L10n.AppLang.RU -> "Сводка звонка"
                                L10n.AppLang.ES -> "Resumen de llamada"
                                L10n.AppLang.DE -> "Anrufzusammenfassung"
                                L10n.AppLang.FR -> "Résumé d'appel"
                                L10n.AppLang.ID -> "Ringkasan Panggilan"
                                L10n.AppLang.TH -> "แปลสรุปการโทร"
                                L10n.AppLang.IT -> "Riepilogo chiamata"
                                L10n.AppLang.PL -> "Podsumowanie rozmowy"
                                L10n.AppLang.AR -> "ملخص المكالمة"
                                L10n.AppLang.UK -> "Підсумок дзвінка"
                                L10n.AppLang.HE -> "סיכום שיחה"
                                L10n.AppLang.MS -> "Ringkasan Panggilan"
                                L10n.AppLang.ZH_HANT -> "摘要翻譯"
                                L10n.AppLang.ZH -> "摘要翻译"
                            }
                            !aiAssistStatus.prefs.translateFollowsPrimary && aiAssistStatus.effectiveTranslateUsingCustomEngine -> customApiShortLabel()
                            else -> "已关闭".loc
                        }
                        val machineName = com.antigravity.mobile.data.service.AIAssistCache.activeMachineProviderName(aiAssistStatus)
                        if (machineName != null) {
                            if (enabledCount > 0) "$machineName · $baseLabel" else machineName
                        } else {
                            baseLabel
                        }
                    }
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable { onOpenSmartTranslation() }
                            .padding(horizontal = 16.dp, vertical = 14.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Text(
                            text = "智能翻译".loc,
                            color = colors.textPrimary,
                            fontSize = 15.sp,
                            fontWeight = FontWeight.Medium,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f).padding(end = 8.dp)
                        )
                        Text(
                            text = smartTrSummary,
                            color = colors.textSecondary,
                            fontSize = 13.5.sp,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.widthIn(max = 175.dp).padding(end = 6.dp)
                        )
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.NavigateNext,
                            contentDescription = null,
                            tint = colors.textMuted,
                            modifier = Modifier.size(16.dp)
                        )
                    }
                }
            }
        }

        // MARK: - 4b. 通知与实时活动
        SettingsSection(
            title = "通知与实时活动".loc,
            footer = "在锁屏、通知栏与实时活动中接收审批、任务及额度预警提醒，并可自定义提醒类别与提示音。".loc
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                // 1. 推送通知（与 iOS 对齐：演示模式提示 / 系统未授权直达系统设置 / 独立开关）
                when {
                    isDemoMode -> {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(horizontal = 16.dp, vertical = 13.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Text(
                                text = "推送通知".loc,
                                color = colors.textPrimary,
                                fontSize = 15.sp,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f, fill = false).padding(end = 8.dp)
                            )
                            Text(
                                text = "配对网关后可用".loc,
                                color = colors.textSecondary,
                                fontSize = 13.sp,
                                maxLines = 1,
                                softWrap = false
                            )
                        }
                    }
                    !isNotificationPermissionGranted -> {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable {
                                    val intent = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                                        Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).apply {
                                            putExtra(Settings.EXTRA_APP_PACKAGE, localContext.packageName)
                                        }
                                    } else {
                                        Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS).apply {
                                            setData(Uri.fromParts("package", localContext.packageName, null))
                                        }
                                    }
                                    if (localContext !is android.app.Activity) {
                                        intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                                    }
                                    runCatching { localContext.startActivity(intent) }
                                }
                                .padding(horizontal = 16.dp, vertical = 13.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Text(
                                text = "推送通知".loc,
                                color = colors.textPrimary,
                                fontSize = 15.sp,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f, fill = false).padding(end = 8.dp)
                            )
                            Text(
                                text = "前往系统设置开启".loc,
                                color = colors.accentIndigo,
                                fontSize = 13.sp,
                                maxLines = 1,
                                softWrap = false
                            )
                        }
                    }
                    else -> {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(horizontal = 16.dp, vertical = 4.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Text(
                                text = "推送通知".loc,
                                color = colors.textPrimary,
                                fontSize = 15.sp,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f).padding(end = 12.dp)
                            )
                            Switch(
                                checked = enablePushNotifications,
                                onCheckedChange = { enabled ->
                                    haptic.light()
                                    prefs.enablePushNotifications = enabled
                                    coroutineScope.launch {
                                        ApiClient.defaultInstance?.syncPushPreferencesToAllGateways(prefs)
                                    }
                                    if (enabled) {
                                        com.antigravity.mobile.data.service.FcmTokenManager.refreshAndSyncIfPaired(
                                            context = localContext,
                                            prefs = prefs,
                                            apiClient = ApiClient.defaultInstance,
                                            force = true
                                        )
                                    }
                                },
                                colors = SwitchDefaults.colors(
                                    checkedThumbColor = Color.White,
                                    checkedTrackColor = colors.accentIndigo
                                )
                            )
                        }
                    }
                }

                // 2. 实时活动（二级菜单：总开关 + 标题与摘要隐私 + 快捷操作按钮）
                HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable { onOpenLiveActivities() }
                        .padding(horizontal = 16.dp, vertical = 13.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        text = "实时活动".loc,
                        color = colors.textPrimary,
                        fontSize = 15.sp,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false).padding(end = 8.dp)
                    )
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                    ) {
                        Text(
                            text = if (enableLiveActivities) "已开启".loc else "已关闭".loc,
                            color = colors.textSecondary,
                            fontSize = 13.sp,
                            maxLines = 1,
                            softWrap = false
                        )
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.NavigateNext,
                            contentDescription = null,
                            tint = colors.textMuted,
                            modifier = Modifier.size(16.dp)
                        )
                    }
                }

                HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                val alertSummary = remember(alertPrefs, L10n.currentLang) {
                    val count = alertPrefs.enabledCount
                    val total = alertPrefs.visibleTotalCount
                    when {
                        count == total -> when (L10n.currentLang) {
                            L10n.AppLang.EN -> "All On"
                            L10n.AppLang.JA -> "すべてオン"
                            L10n.AppLang.TR -> "Tümü Açık"
                            L10n.AppLang.VI -> "Bật tất cả"
                            L10n.AppLang.KO -> "모두 켜짐"
                            L10n.AppLang.PT_BR -> "Todos Ativos"
                            L10n.AppLang.RU -> "Все вкл."
                            L10n.AppLang.ES -> "Todos activados"
                            L10n.AppLang.DE -> "Alle an"
                            L10n.AppLang.FR -> "Tout activé"
                            L10n.AppLang.ID -> "Semua Aktif"
                            L10n.AppLang.TH -> "เปิดทั้งหมด"
                            L10n.AppLang.IT -> "Tutti attivi"
                            L10n.AppLang.PL -> "Wszystkie wł."
                            L10n.AppLang.AR -> "الكل مفعّل"
                            L10n.AppLang.UK -> "Усі увімк."
                            L10n.AppLang.HE -> "הכול פעיל"
                            L10n.AppLang.MS -> "Semua Aktif"
                            L10n.AppLang.ZH_HANT -> "全部開啟"
                            L10n.AppLang.ZH -> "全部开启"
                        }
                        count == 0 -> when (L10n.currentLang) {
                            L10n.AppLang.EN -> "All Off"
                            L10n.AppLang.JA -> "すべてオフ"
                            L10n.AppLang.TR -> "Tümü Kapalı"
                            L10n.AppLang.VI -> "Tắt tất cả"
                            L10n.AppLang.KO -> "모두 꺼짐"
                            L10n.AppLang.PT_BR -> "Todos Desativados"
                            L10n.AppLang.RU -> "Все выкл."
                            L10n.AppLang.ES -> "Todos desactivados"
                            L10n.AppLang.DE -> "Alle aus"
                            L10n.AppLang.FR -> "Tout désactivé"
                            L10n.AppLang.ID -> "Semua Nonaktif"
                            L10n.AppLang.TH -> "ปิดทั้งหมด"
                            L10n.AppLang.IT -> "Tutti spenti"
                            L10n.AppLang.PL -> "Wszystkie wył."
                            L10n.AppLang.AR -> "الكل متوقف"
                            L10n.AppLang.UK -> "Усі вимк."
                            L10n.AppLang.HE -> "הכול כבוי"
                            L10n.AppLang.MS -> "Semua Dinyahaktifkan"
                            L10n.AppLang.ZH_HANT -> "全部關閉"
                            L10n.AppLang.ZH -> "全部关闭"
                        }
                        else -> when (L10n.currentLang) {
                            L10n.AppLang.EN -> "$count/$total On"
                            L10n.AppLang.JA -> "$count/$total オン"
                            L10n.AppLang.TR -> "$count/$total Açık"
                            L10n.AppLang.VI -> "Bật $count/$total"
                            L10n.AppLang.KO -> "$count/$total 켜짐"
                            L10n.AppLang.PT_BR -> "$count/$total ativos"
                            L10n.AppLang.RU -> "Вкл. $count/$total"
                            L10n.AppLang.ES -> "$count/$total activados"
                            L10n.AppLang.DE -> "$count/$total an"
                            L10n.AppLang.FR -> "$count/$total actifs"
                            L10n.AppLang.ID -> "$count/$total aktif"
                            L10n.AppLang.TH -> "เปิด $count/$total"
                            L10n.AppLang.IT -> "$count/$total attivi"
                            L10n.AppLang.PL -> "Wł. $count/$total"
                            L10n.AppLang.AR -> "$count/$total مفعّل"
                            L10n.AppLang.UK -> "Увімк. $count/$total"
                            L10n.AppLang.HE -> "$count/$total פעילים"
                            L10n.AppLang.MS -> "$count/$total aktif"
                            L10n.AppLang.ZH_HANT -> "已開 $count/$total"
                            L10n.AppLang.ZH -> "已开 $count/$total"
                        }
                    }
                }
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable { onOpenNotificationAlerts() }
                        .padding(horizontal = 16.dp, vertical = 13.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        text = "提醒内容".loc,
                        color = colors.textPrimary,
                        fontSize = 15.sp,
                        modifier = Modifier.weight(1f, fill = false).padding(end = 8.dp)
                    )
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                    ) {
                        Text(
                            text = alertSummary,
                            color = colors.textSecondary,
                            fontSize = 13.sp,
                            maxLines = 1,
                            softWrap = false
                        )
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.NavigateNext,
                            contentDescription = null,
                            tint = colors.textMuted,
                            modifier = Modifier.size(16.dp)
                        )
                    }
                }

                HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                val completeSound by prefs.notificationCompleteSoundFlow.collectAsState()
                val actionSound by prefs.notificationActionSoundFlow.collectAsState()
                val errorSound by prefs.notificationErrorSoundFlow.collectAsState()
                val soundSummary = remember(completeSound, actionSound, errorSound, L10n.currentLang) {
                    val completeName = NotificationSoundOption.displayName(AlertSoundCategory.COMPLETE, completeSound)
                    val actionName = NotificationSoundOption.displayName(AlertSoundCategory.ACTION, actionSound)
                    val errorName = NotificationSoundOption.displayName(AlertSoundCategory.ERROR, errorSound)
                    "$completeName · $actionName · $errorName"
                }
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable { onOpenNotificationSounds() }
                        .padding(horizontal = 16.dp, vertical = 13.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        text = "通知提示音".loc,
                        color = colors.textPrimary,
                        fontSize = 15.sp,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.padding(end = 8.dp)
                    )
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp),
                        modifier = Modifier.weight(1f, fill = false)
                    ) {
                        Text(
                            text = soundSummary,
                            color = colors.textSecondary,
                            fontSize = 13.sp,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            textAlign = TextAlign.End,
                            modifier = Modifier.weight(1f, fill = false)
                        )
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.NavigateNext,
                            contentDescription = null,
                            tint = colors.textMuted,
                            modifier = Modifier.size(16.dp)
                        )
                    }
                }

                if (!isDemoMode && LiveUpdateSupport.shouldShowPromotionPermissionBanner(
                        sdkInt = Build.VERSION.SDK_INT,
                        notificationsGranted = isNotificationPermissionGranted,
                        liveActivitiesEnabled = enableLiveActivities,
                        canPostPromoted = canPostPromotedNotifications
                    )
                ) {
                    HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable { LiveUpdateSupport.openPromotionSettings(localContext) }
                            .padding(horizontal = 16.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Default.NotificationsActive,
                            contentDescription = "实时活动权限".loc,
                            tint = colors.accentIndigo,
                            modifier = Modifier.size(18.dp)
                        )
                        Text(
                            text = "系统「实时活动」未开启，点击前往系统设置开启".loc,
                            color = colors.accentIndigo,
                            fontSize = 13.sp,
                            modifier = Modifier.weight(1f)
                        )
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.NavigateNext,
                            contentDescription = null,
                            tint = colors.textMuted,
                            modifier = Modifier.size(16.dp)
                        )
                    }
                }
            }
        }

        // MARK: - 5. 外观与界面
        val currentLang = L10n.currentLang
        val showToolDetails by prefs.showToolDetailsFlow.collectAsState()
        val showAlwaysContextMeter by prefs.showAlwaysContextMeterFlow.collectAsState()
        val newChatLaunchpadEnabled by prefs.newChatLaunchpadEnabledFlow.collectAsState()
        val weeklyPaceCursor by prefs.weeklyPaceCursorFlow.collectAsState()
        val pickerQuotaEnabled by prefs.modelPickerQuotaEnabledFlow.collectAsState()
        val pickerQuotaWeekly by com.antigravity.mobile.data.service.ModelPickerQuotaCache.weekly.collectAsState()
        val groupConversationsByWorkspace by prefs.groupConversationsByWorkspaceFlow.collectAsState()
        val showHomeStatusFilterBar by prefs.showHomeStatusFilterBarFlow.collectAsState()
        val showConversationBranchBadge by prefs.showConversationBranchBadgeFlow.collectAsState()
        val showActiveHostAsHomeTitle by prefs.showActiveHostAsHomeTitleFlow.collectAsState()
        val taskAssistMode by prefs.taskAssistModeFlow.collectAsState()
        val useGlassAttachmentPopover by prefs.useGlassAttachmentPopoverFlow.collectAsState()
        val useFloatingComposer by prefs.useFloatingComposerFlow.collectAsState()
        val showInputBarPermissionChip by prefs.showInputBarPermissionChipFlow.collectAsState()
        val enableVoiceModePref by prefs.enableVoiceModeFlow.collectAsState()
        val managedQueueMergeEnabled by prefs.managedQueueMergeEnabledFlow.collectAsState()
        val messageDeliveryStrategy by prefs.messageDeliveryStrategyFlow.collectAsState()
        val confirmBeforeStop by prefs.confirmBeforeStopFlow.collectAsState()
        val currentFontScale by prefs.fontSizeScaleFlow.collectAsState()
        val tabletSplitLayoutEnabled by prefs.tabletSplitLayoutEnabledFlow.collectAsState()
        val settingsConfig = LocalConfiguration.current
        val showTabletSplitLayoutToggle = com.antigravity.mobile.ui.screen.TabletSplitLayoutConfig.shouldShowSplitLayoutSetting(
            screenWidthDp = settingsConfig.screenWidthDp,
            screenHeightDp = settingsConfig.screenHeightDp,
            currentlyEnabled = tabletSplitLayoutEnabled
        )

        val homeListSummary = remember(
            groupConversationsByWorkspace,
            showHomeStatusFilterBar,
            showConversationBranchBadge,
            weeklyPaceCursor,
            showActiveHostAsHomeTitle,
            hasMultipleGateways,
            currentLang
        ) {
            val isDefault = !groupConversationsByWorkspace &&
                !showHomeStatusFilterBar &&
                !showConversationBranchBadge &&
                weeklyPaceCursor &&
                !(hasMultipleGateways && showActiveHostAsHomeTitle)
            if (isDefault) "默认".loc else "自定义".loc
        }

        val chatInterfaceSummary = remember(
            taskAssistMode,
            showToolDetails,
            showAlwaysContextMeter,
            newChatLaunchpadEnabled,
            pickerQuotaEnabled,
            pickerQuotaWeekly,
            currentLang
        ) {
            val otherCustomized = !showToolDetails ||
                !showAlwaysContextMeter ||
                newChatLaunchpadEnabled ||
                !pickerQuotaEnabled ||
                pickerQuotaWeekly
            if (otherCustomized) {
                "自定义".loc
            } else {
                when (taskAssistMode) {
                    com.antigravity.mobile.data.service.TaskAssistMode.TOP_BAR -> "顶栏徽标".loc
                    com.antigravity.mobile.data.service.TaskAssistMode.FLOATING_PILL -> "悬浮胶囊".loc
                    com.antigravity.mobile.data.service.TaskAssistMode.BOTTOM_BAR -> "底部任务栏".loc
                }
            }
        }

        val inputInteractionSummary = remember(
            useFloatingComposer,
            useGlassAttachmentPopover,
            showInputBarPermissionChip,
            enableVoiceModePref,
            managedQueueMergeEnabled,
            messageDeliveryStrategy,
            confirmBeforeStop,
            currentLang
        ) {
            val isImmediate = messageDeliveryStrategy == "immediate"
            val anyCustomized = useFloatingComposer ||
                useGlassAttachmentPopover ||
                showInputBarPermissionChip ||
                enableVoiceModePref ||
                (!isImmediate && managedQueueMergeEnabled) ||
                confirmBeforeStop
            if (anyCustomized) "自定义".loc else "默认".loc
        }

        val fontScaleOptions = remember(currentLang) {
            listOf(
                PickerMenuOption("compact", "紧凑 (90%)".loc),
                PickerMenuOption("standard", "标准 (100%)".loc),
                PickerMenuOption("comfortable", "舒适 (115%)".loc),
                PickerMenuOption("large", "大号 (130%)".loc)
            )
        }
        SettingsSection(
            title = "外观与界面".loc,
            footer = "调整外观模式与字号缩放，并按首页界面、对话界面与输入交互分别自定义体验。".loc
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                ThemeModeSegmentedRow(
                    selectedMode = currentThemeMode,
                    onSelectMode = onThemeModeChange
                )
                HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                SettingsMenuPickerRow(
                    label = "字号缩放".loc,
                    selectedLabel = fontScaleOptions.firstOrNull { it.id == currentFontScale }?.label ?: "标准 (100%)".loc,
                    selectedId = currentFontScale,
                    options = fontScaleOptions,
                    onSelect = { prefs.fontSizeScale = it }
                )
                HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable { onOpenHomeList() }
                        .padding(horizontal = 16.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        text = "首页界面".loc,
                        color = colors.textPrimary,
                        fontSize = 15.sp,
                        fontWeight = FontWeight.Medium,
                        modifier = Modifier.weight(1f, fill = false).padding(end = 8.dp)
                    )
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                    ) {
                        Text(
                            text = homeListSummary,
                            color = colors.textSecondary,
                            fontSize = 14.sp,
                            maxLines = 1,
                            softWrap = false
                        )
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                            contentDescription = null,
                            tint = colors.textMuted,
                            modifier = Modifier.size(18.dp)
                        )
                    }
                }
                HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable { onOpenChatInterface() }
                        .padding(horizontal = 16.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        text = "对话界面".loc,
                        color = colors.textPrimary,
                        fontSize = 15.sp,
                        fontWeight = FontWeight.Medium,
                        modifier = Modifier.weight(1f, fill = false).padding(end = 8.dp)
                    )
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                    ) {
                        Text(
                            text = chatInterfaceSummary,
                            color = colors.textSecondary,
                            fontSize = 14.sp,
                            maxLines = 1,
                            softWrap = false
                        )
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                            contentDescription = null,
                            tint = colors.textMuted,
                            modifier = Modifier.size(18.dp)
                        )
                    }
                }
                HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable { onOpenInputInteraction() }
                        .padding(horizontal = 16.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        text = "输入与交互".loc,
                        color = colors.textPrimary,
                        fontSize = 15.sp,
                        fontWeight = FontWeight.Medium,
                        modifier = Modifier.weight(1f, fill = false).padding(end = 8.dp)
                    )
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                    ) {
                        Text(
                            text = inputInteractionSummary,
                            color = colors.textSecondary,
                            fontSize = 14.sp,
                            maxLines = 1,
                            softWrap = false
                        )
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                            contentDescription = null,
                            tint = colors.textMuted,
                            modifier = Modifier.size(18.dp)
                        )
                    }
                }
                if (showTabletSplitLayoutToggle) {
                    HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                    CompactSubpageToggleRow(
                        title = "大屏双栏布局".loc,
                        subtitle = "平板或宽屏下自动左右分栏，左侧常驻会话列表，右侧显示聊天工作区。".loc,
                        checked = tabletSplitLayoutEnabled,
                        enabled = true,
                        onCheckedChange = {
                            haptic.light()
                            prefs.tabletSplitLayoutEnabled = it
                        }
                    )
                }
            }
        }

        // MARK: - 6. 手势与使用技巧
        SettingsSection(
            title = "手势与使用技巧".loc,
            footer = "掌握常用快捷手势与界面隐蔽功能，大幅提升移动端操作效率。".loc
        ) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                    .clickable { onOpenTipsGuide() }
                    .padding(horizontal = 16.dp, vertical = 14.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                    modifier = Modifier.weight(1f, fill = false)
                ) {
                    Icon(
                        imageVector = Icons.Default.Lightbulb,
                        contentDescription = null,
                        tint = Color(0xFFF59E0B),
                        modifier = Modifier.size(20.dp)
                    )
                    Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                        Text(
                            text = "功能速查与手势指南".loc,
                            color = colors.textPrimary,
                            fontSize = 15.sp,
                            fontWeight = FontWeight.Medium
                        )
                        Text(
                            text = "会话手势、模型轮换、文件夹过滤、工具看板等".loc,
                            color = colors.textMuted,
                            fontSize = 12.sp
                        )
                    }
                }
                Icon(
                    imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                    contentDescription = null,
                    tint = colors.textMuted,
                    modifier = Modifier.size(18.dp)
                )
            }
        }

        // MARK: - 7. 文件与存储（一级仅保留二级入口 + 清空本地缓存快捷按钮）
        val cacheRetentionDays by prefs.cacheRetentionDaysFlow.collectAsState()
        val mediaCacheMaxMB by prefs.mediaCacheMaxMBFlow.collectAsState()
        var cacheSizeLabel by remember { mutableStateOf("") }
        LaunchedEffect(localContext, cacheRetentionDays, mediaCacheMaxMB, currentLang) {
            val bytes = withContext(Dispatchers.IO) {
                com.antigravity.mobile.data.service.CacheManager.shared(localContext).totalLocalCacheBytes()
            }
            cacheSizeLabel = L10n.formatShortFileSize(bytes)
        }

        SettingsSection(
            title = "文件与存储".loc,
            footer = "管理附件预览/下载体积限额与本地滚动缓存策略。".loc
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable { onOpenFilesAndStorage() }
                        .padding(horizontal = 16.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        text = "当前本地缓存".loc,
                        color = colors.textPrimary,
                        fontSize = 15.sp,
                        fontWeight = FontWeight.Medium,
                        modifier = Modifier.weight(1f, fill = false).padding(end = 8.dp)
                    )
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                    ) {
                        if (cacheSizeLabel.isNotBlank()) {
                            Text(
                                text = cacheSizeLabel,
                                color = colors.textSecondary,
                                fontSize = 14.sp,
                                maxLines = 1,
                                softWrap = false,
                                style = androidx.compose.material3.LocalTextStyle.current.copy(
                                    textDirection = androidx.compose.ui.text.style.TextDirection.Ltr
                                )
                            )
                        }
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                            contentDescription = null,
                            tint = colors.textMuted,
                            modifier = Modifier.size(18.dp)
                        )
                    }
                }
                HorizontalDivider(color = colors.border, thickness = 0.5.dp, modifier = Modifier.padding(start = 16.dp))
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable { onPromptClearCache() }
                        .padding(horizontal = 16.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Text(
                        text = "清空本地缓存".loc,
                        color = colors.accentRed,
                        fontSize = 15.sp
                    )
                }
            }
        }

        // MARK: - 8. 关于 (1:1 iOS 对齐；直装版轻点版本行可检查更新，Play 版保持纯静态)
        val appVersion = remember(localContext) {
            try {
                val packageInfo = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                    localContext.packageManager.getPackageInfo(
                        localContext.packageName,
                        PackageManager.PackageInfoFlags.of(0)
                    )
                } else {
                    @Suppress("DEPRECATION")
                    localContext.packageManager.getPackageInfo(localContext.packageName, 0)
                }
                packageInfo.versionName ?: "1.3.0"
            } catch (e: Exception) {
                "1.3.0"
            }
        }
        val appUpdateState by AppUpdateInstaller.state.collectAsState()
        val updateHaptic = rememberHaptic()
        var showAppUpdateDialog by remember { mutableStateOf(false) }

        SettingsSection(title = "关于".loc) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 16.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(text = "应用名称".loc, color = colors.textPrimary, fontSize = 15.sp)
                    Text(text = "Multigravity", color = colors.textSecondary, fontSize = 14.sp)
                }
                HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                val versionRowModifier = if (AppUpdateInstaller.isSupported) {
                    Modifier
                        .fillMaxWidth()
                        .clickable {
                            updateHaptic.light()
                            when (appUpdateState) {
                                is AppUpdateState.Checking -> Unit
                                is AppUpdateState.Available,
                                is AppUpdateState.Downloading,
                                is AppUpdateState.ReadyToInstall,
                                is AppUpdateState.NeedsInstallPermission -> {
                                    showAppUpdateDialog = true
                                }
                                else -> {
                                    AppUpdateInstaller.checkNow(localContext, silent = false) { result ->
                                        when (result) {
                                            is AppUpdateState.Available,
                                            is AppUpdateState.ReadyToInstall,
                                            is AppUpdateState.NeedsInstallPermission -> {
                                                showAppUpdateDialog = true
                                            }
                                            is AppUpdateState.UpToDate -> {
                                                Toast.makeText(
                                                    localContext,
                                                    "已是最新版本".loc,
                                                    Toast.LENGTH_SHORT
                                                ).show()
                                            }
                                            is AppUpdateState.Error -> {
                                                Toast.makeText(
                                                    localContext,
                                                    result.message,
                                                    Toast.LENGTH_SHORT
                                                ).show()
                                            }
                                            else -> Unit
                                        }
                                    }
                                }
                            }
                        }
                        .padding(horizontal = 16.dp, vertical = 14.dp)
                } else {
                    Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 16.dp, vertical = 14.dp)
                }
                Row(
                    modifier = versionRowModifier,
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(text = "版本".loc, color = colors.textPrimary, fontSize = 15.sp)
                    if (!AppUpdateInstaller.isSupported) {
                        Text(
                            text = appVersion,
                            color = colors.textSecondary,
                            fontSize = 14.sp,
                            style = androidx.compose.material3.LocalTextStyle.current.copy(
                                textDirection = androidx.compose.ui.text.style.TextDirection.Ltr
                            )
                        )
                    } else {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            when (val st = appUpdateState) {
                                is AppUpdateState.Checking -> {
                                    CircularProgressIndicator(
                                        modifier = Modifier.size(13.dp),
                                        strokeWidth = 1.6.dp,
                                        color = colors.accentIndigo
                                    )
                                    Text(
                                        text = "检查中…".loc,
                                        color = colors.textSecondary,
                                        fontSize = 13.sp
                                    )
                                }
                                is AppUpdateState.Available -> {
                                    Text(
                                        text = appVersion,
                                        color = colors.textSecondary,
                                        fontSize = 14.sp,
                                        style = androidx.compose.material3.LocalTextStyle.current.copy(
                                            textDirection = androidx.compose.ui.text.style.TextDirection.Ltr
                                        )
                                    )
                                    val isRtlVersion = LocalLayoutDirection.current == LayoutDirection.Rtl
                                    Text(
                                        text = if (isRtlVersion) "\u2066v${st.release.versionName}\u2069 ${"可更新".loc}" else "v${st.release.versionName} ${"可更新".loc}",
                                        color = colors.accentIndigo,
                                        fontSize = 12.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        modifier = Modifier
                                            .clip(RoundedCornerShape(999.dp))
                                            .background(colors.accentIndigo.copy(alpha = 0.12f))
                                            .padding(horizontal = 8.dp, vertical = 2.dp)
                                    )
                                }
                                is AppUpdateState.Downloading -> {
                                    val pct = if (!st.selectingChannel && st.downloadedBytes > 0L && st.totalBytes > 0L) {
                                        ((st.downloadedBytes * 100L) / st.totalBytes).coerceIn(0L, 100L)
                                    } else {
                                        -1L
                                    }
                                    Text(
                                        text = if (pct >= 0L) "${"下载中".loc} $pct%" else "下载中…".loc,
                                        color = colors.accentIndigo,
                                        fontSize = 12.5.sp,
                                        fontWeight = FontWeight.Medium
                                    )
                                }
                                is AppUpdateState.ReadyToInstall,
                                is AppUpdateState.NeedsInstallPermission -> {
                                    Text(
                                        text = appVersion,
                                        color = colors.textSecondary,
                                        fontSize = 14.sp,
                                        style = androidx.compose.material3.LocalTextStyle.current.copy(
                                            textDirection = androidx.compose.ui.text.style.TextDirection.Ltr
                                        )
                                    )
                                    Text(
                                        text = "点击安装".loc,
                                        color = colors.accentIndigo,
                                        fontSize = 12.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        modifier = Modifier
                                            .clip(RoundedCornerShape(999.dp))
                                            .background(colors.accentIndigo.copy(alpha = 0.12f))
                                            .padding(horizontal = 8.dp, vertical = 2.dp)
                                    )
                                }
                                else -> {
                                    Text(
                                        text = appVersion,
                                        color = colors.textSecondary,
                                        fontSize = 14.sp,
                                        style = androidx.compose.material3.LocalTextStyle.current.copy(
                                            textDirection = androidx.compose.ui.text.style.TextDirection.Ltr
                                        )
                                    )
                                }
                            }
                        }
                    }
                }
                if (isPaired) {
                    val anyHostUpdate = (desktopUpdateStatus?.updateAvailable == true) || (gatewayUpdateStatus?.updateAvailable == true)
                    val hasHostStatus = (desktopUpdateStatus != null) || (gatewayUpdateStatus != null)
                    HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable { onOpenHostUpdates() }
                            .padding(horizontal = 16.dp, vertical = 14.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Text(
                            text = "宿主机更新".loc,
                            color = colors.textPrimary,
                            fontSize = 15.sp,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f, fill = false).padding(end = 8.dp)
                        )
                        val gwMismatch by com.antigravity.mobile.data.service.GatewayVersionGuard.activeMismatch.collectAsState()
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp)
                        ) {
                            if (gwMismatch != null) {
                                Text(
                                    text = "版本落后".loc,
                                    color = colors.accentOrange,
                                    fontSize = 11.5.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    maxLines = 1,
                                    softWrap = false,
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(999.dp))
                                        .background(colors.accentOrange.copy(alpha = 0.14f))
                                        .padding(horizontal = 7.dp, vertical = 2.dp)
                                )
                            } else if (anyHostUpdate) {
                                Text(
                                    text = "有更新".loc,
                                    color = colors.accentIndigo,
                                    fontSize = 11.5.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    maxLines = 1,
                                    softWrap = false,
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(999.dp))
                                        .background(colors.accentIndigo.copy(alpha = 0.14f))
                                        .padding(horizontal = 7.dp, vertical = 2.dp)
                                )
                            } else if (hasHostStatus) {
                                Text(
                                    text = "已是最新".loc,
                                    color = colors.textSecondary,
                                    fontSize = 13.5.sp,
                                    maxLines = 1,
                                    softWrap = false
                                )
                            }
                            Icon(
                                imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                                contentDescription = null,
                                tint = colors.textMuted,
                                modifier = Modifier.size(16.dp)
                            )
                        }
                    }
                }
                HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable {
                            updateHaptic.light()
                            shareMultigravityApp(localContext)
                        }
                        .padding(horizontal = 16.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(text = "分享此应用".loc, color = colors.textPrimary, fontSize = 15.sp)
                    Icon(
                        imageVector = Icons.Default.Share,
                        contentDescription = null,
                        tint = colors.textMuted,
                        modifier = Modifier.size(16.dp)
                    )
                }
                HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                val communityLangPref by L10n.currentLangFlow.collectAsState()
                val isSimplifiedChineseCommunity = remember(communityLangPref) { L10n.isSimplifiedChinese }
                val communityUrl = if (isSimplifiedChineseCommunity) {
                    "https://multigravity.app/wechat"
                } else {
                    "https://t.me/mgyapp"
                }
                val communityChannelLabel = if (isSimplifiedChineseCommunity) "微信群" else "Telegram"
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable {
                            updateHaptic.light()
                            openExternalUrl(localContext, communityUrl)
                        }
                        .padding(horizontal = 16.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        text = "社区与反馈".loc,
                        color = colors.textPrimary,
                        fontSize = 15.sp,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false).padding(end = 8.dp)
                    )
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Text(
                            text = communityChannelLabel,
                            color = colors.textSecondary,
                            fontSize = 14.sp,
                            maxLines = 1,
                            softWrap = false
                        )
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.OpenInNew,
                            contentDescription = null,
                            tint = colors.textMuted,
                            modifier = Modifier.size(15.dp)
                        )
                    }
                }
                HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable {
                            updateHaptic.light()
                            openExternalUrl(localContext, "https://github.com/GHSaiMo/antigravity-mobile")
                        }
                        .padding(horizontal = 16.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        text = "支持与源代码".loc,
                        color = colors.textPrimary,
                        fontSize = 15.sp,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false).padding(end = 8.dp)
                    )
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Text(
                            text = "GitHub",
                            color = colors.textSecondary,
                            fontSize = 14.sp,
                            maxLines = 1,
                            softWrap = false
                        )
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.OpenInNew,
                            contentDescription = null,
                            tint = colors.textMuted,
                            modifier = Modifier.size(15.dp)
                        )
                    }
                }
                HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable {
                            updateHaptic.light()
                            openExternalUrl(localContext, "https://github.com/GHSaiMo/antigravity-mobile/blob/main/PRIVACY.md")
                        }
                        .padding(horizontal = 16.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        text = "隐私政策".loc,
                        color = colors.textPrimary,
                        fontSize = 15.sp,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false).padding(end = 8.dp)
                    )
                    Icon(
                        imageVector = Icons.AutoMirrored.Filled.OpenInNew,
                        contentDescription = null,
                        tint = colors.textMuted,
                        modifier = Modifier.size(15.dp)
                    )
                }
                HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable {
                            updateHaptic.light()
                            onOpenLicenses()
                        }
                        .padding(horizontal = 16.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        text = "开源许可".loc,
                        color = colors.textPrimary,
                        fontSize = 15.sp,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false).padding(end = 8.dp)
                    )
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                    ) {
                        Text(
                            text = "MIT",
                            color = colors.textSecondary,
                            fontSize = 14.sp,
                            maxLines = 1,
                            softWrap = false
                        )
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                            contentDescription = null,
                            tint = colors.textMuted,
                            modifier = Modifier.size(16.dp)
                        )
                    }
                }
            }
        }

        if (AppUpdateInstaller.isSupported && showAppUpdateDialog) {
            AppUpdateDialog(
                currentVersion = appVersion,
                state = appUpdateState,
                onDismiss = {
                    if (appUpdateState !is AppUpdateState.Downloading) {
                        AppUpdateInstaller.dismissError()
                    }
                    showAppUpdateDialog = false
                },
                onStartDownload = { release ->
                    AppUpdateInstaller.downloadAndInstall(localContext, release)
                },
                onCancelDownload = {
                    AppUpdateInstaller.cancelDownload()
                },
                onOpenInstallPermission = {
                    AppUpdateInstaller.openInstallPermissionSettings(localContext)
                },
                onTriggerInstall = {
                    AppUpdateInstaller.resumePendingInstall(localContext)
                },
                onOpenInBrowser = { url ->
                    val clean = url.trim()
                    if (com.antigravity.mobile.ui.util.InAppBrowserUtils.isSafeBrowserUrl(clean)) {
                        runCatching {
                            localContext.startActivity(
                                Intent(Intent.ACTION_VIEW, Uri.parse(clean)).apply {
                                    addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                                }
                            )
                        }
                    }
                }
            )
        }

        Spacer(modifier = Modifier.height(24.dp))
    }
}

@Composable
private fun LifecycleHooksSettingsDialog(
    onCountUpdated: (Int) -> Unit,
    onDismiss: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val scope = rememberCoroutineScope()
    var resp by remember { mutableStateOf<HooksListResponseDto?>(null) }
    var isLoading by remember { mutableStateOf(true) }
    var busyKey by remember { mutableStateOf<String?>(null) }
    var expandedKeys by remember { mutableStateOf<Set<String>>(emptySet()) }
    var errorMsg by remember { mutableStateOf<String?>(null) }

    fun loadHooks() {
        scope.launch {
            isLoading = true
            errorMsg = null
            ApiClient.defaultInstance?.fetchLifecycleHooks()?.onSuccess { data ->
                resp = data
                onCountUpdated(data.hooks.size)
            }?.onFailure { err ->
                errorMsg = err.message ?: "加载 Hooks 失败".loc
            }
            isLoading = false
        }
    }

    LaunchedEffect(Unit) {
        loadHooks()
    }

    AlertDialog(
        onDismissRequest = onDismiss,
        containerColor = colors.surface,
        title = {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                modifier = Modifier.fillMaxWidth()
            ) {
                Text(
                    text = "生命周期 Hooks".loc,
                    fontSize = 16.sp,
                    fontWeight = FontWeight.Bold,
                    color = colors.textPrimary,
                    modifier = Modifier.weight(1f)
                )
                IconButton(onClick = { loadHooks() }, modifier = Modifier.size(28.dp)) {
                    Icon(Icons.Default.Refresh, contentDescription = "刷新".loc, tint = colors.textSecondary, modifier = Modifier.size(16.dp))
                }
            }
        },
        text = {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .heightIn(max = 420.dp)
                    .verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                if (isLoading && resp == null) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        modifier = Modifier.padding(vertical = 12.dp)
                    ) {
                        CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp, color = colors.accentIndigo)
                        Text("正在加载 Hooks…".loc, fontSize = 13.sp, color = colors.textSecondary)
                    }
                } else if (!errorMsg.isNullOrBlank()) {
                    Text(errorMsg.orEmpty(), fontSize = 13.sp, color = colors.accentRed)
                } else {
                    val allHooks = resp?.hooks.orEmpty()
                    if (allHooks.isEmpty()) {
                        Text(
                            text = "尚未发现全局、工作区或插件生命周期 Hooks。".loc,
                            fontSize = 13.sp,
                            color = colors.textSecondary
                        )
                    } else {
                        val groups = listOf(
                            Triple("global", "全局 Hooks".loc, allHooks.filter { it.scope == "global" }),
                            Triple("workspace", "工作区 Hooks".loc, allHooks.filter { it.scope == "workspace" }),
                            Triple("plugin", "插件 Hooks (只读)".loc, allHooks.filter { it.scope == "plugin" || it.isReadOnly })
                        ).filter { it.third.isNotEmpty() }

                        groups.forEach { (_, groupTitle, items) ->
                            Text(
                                text = groupTitle,
                                fontSize = 12.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = colors.textMuted
                            )
                            items.forEach { item ->
                                val key = item.stableKey
                                val isExpanded = expandedKeys.contains(key)
                                Column(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clip(RoundedCornerShape(10.dp))
                                        .background(colors.surfaceVariant)
                                        .clickable {
                                            expandedKeys = if (isExpanded) expandedKeys - key else expandedKeys + key
                                        }
                                        .padding(horizontal = 10.dp, vertical = 8.dp),
                                    verticalArrangement = Arrangement.spacedBy(5.dp)
                                ) {
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                                    ) {
                                        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                                            Row(
                                                verticalAlignment = Alignment.CenterVertically,
                                                horizontalArrangement = Arrangement.spacedBy(5.dp)
                                            ) {
                                                Text(
                                                    text = item.name,
                                                    fontSize = 13.sp,
                                                    fontWeight = FontWeight.SemiBold,
                                                    color = colors.textPrimary,
                                                    maxLines = 1,
                                                    overflow = TextOverflow.Ellipsis,
                                                    modifier = Modifier.weight(1f, fill = false)
                                                )
                                                if (item.isReadOnly) {
                                                    Text(
                                                        text = "只读".loc,
                                                        fontSize = 10.sp,
                                                        color = colors.accentBlue,
                                                        modifier = Modifier
                                                            .clip(RoundedCornerShape(6.dp))
                                                            .background(colors.accentBlue.copy(alpha = 0.14f))
                                                            .padding(horizontal = 5.dp, vertical = 1.dp)
                                                    )
                                                }
                                                if (item.failMode == "fail_open") {
                                                    Text(
                                                        text = "Fail-Open",
                                                        fontSize = 10.sp,
                                                        color = colors.accentOrange,
                                                        modifier = Modifier
                                                            .clip(RoundedCornerShape(6.dp))
                                                            .background(colors.accentOrange.copy(alpha = 0.14f))
                                                            .padding(horizontal = 5.dp, vertical = 1.dp)
                                                    )
                                                }
                                            }
                                            val metaParts = buildList {
                                                if (!item.pluginName.isNullOrBlank()) add(item.pluginName)
                                                if (item.events.isNotEmpty()) add(item.events.joinToString(" · "))
                                            }
                                            if (metaParts.isNotEmpty()) {
                                                Text(
                                                    text = metaParts.joinToString(" · "),
                                                    fontSize = 11.sp,
                                                    color = colors.textSecondary,
                                                    maxLines = 1,
                                                    overflow = TextOverflow.Ellipsis
                                                )
                                            }
                                        }
                                        if (!item.isReadOnly) {
                                            Switch(
                                                checked = item.enabled,
                                                enabled = busyKey != key,
                                                onCheckedChange = { nextEnabled ->
                                                    busyKey = key
                                                    scope.launch {
                                                        ApiClient.defaultInstance?.toggleLifecycleHook(
                                                            scope = item.scope,
                                                            name = item.name,
                                                            enabled = nextEnabled,
                                                            sourceDir = item.sourceDir
                                                        )?.onSuccess { updated ->
                                                            resp = updated
                                                            onCountUpdated(updated.hooks.size)
                                                        }?.onFailure { err ->
                                                            errorMsg = err.message ?: "切换失败".loc
                                                        }
                                                        busyKey = null
                                                    }
                                                }
                                            )
                                        }
                                    }
                                    if (isExpanded && item.handlers.isNotEmpty()) {
                                        HorizontalDivider(color = colors.separator.copy(alpha = 0.3f), thickness = 0.5.dp)
                                        item.handlers.forEach { h ->
                                            Text(
                                                text = buildString {
                                                    append(h.event)
                                                    if (!h.matcher.isNullOrBlank()) append(" [").append(h.matcher).append("]")
                                                    if (h.commandPreview.isNotBlank()) append(": ").append(h.commandPreview)
                                                },
                                                fontSize = 10.5.sp,
                                                fontFamily = FontFamily.Monospace,
                                                color = colors.textSecondary
                                            )
                                        }
                                    }
                                }
                            }
                        }
                    }
                    val warnings = resp?.warnings.orEmpty()
                    if (warnings.isNotEmpty()) {
                        warnings.forEach { w ->
                            Text(
                                text = "⚠ ${w.message}",
                                fontSize = 11.sp,
                                color = colors.accentOrange
                            )
                        }
                    }
                }
            }
        },
        confirmButton = {
            TextButton(onClick = onDismiss) {
                Text("关闭".loc, color = colors.accentIndigo)
            }
        }
    )
}

@Composable
private fun AppUpdateDialog(
    currentVersion: String,
    state: AppUpdateState,
    onDismiss: () -> Unit,
    onStartDownload: (AppReleaseInfo) -> Unit,
    onCancelDownload: () -> Unit,
    onOpenInstallPermission: () -> Unit,
    onTriggerInstall: () -> Unit,
    onOpenInBrowser: (String) -> Unit
) {
    val colors = AntigravityTheme.colors
    val release = when (state) {
        is AppUpdateState.Available -> state.release
        is AppUpdateState.Downloading -> state.release
        is AppUpdateState.ReadyToInstall -> state.release
        is AppUpdateState.NeedsInstallPermission -> state.release
        is AppUpdateState.Error -> state.release
        else -> null
    } ?: return

    val langPref by L10n.currentLangFlow.collectAsState()
    val currentLang = remember(langPref) { L10n.currentLang }
    val formattedNotes = remember(release.releaseNotes, currentLang) {
        AppUpdateParser.formatReleaseNotes(
            release.releaseNotes,
            preferChinese = currentLang == L10n.AppLang.ZH,
            preferJapanese = currentLang == L10n.AppLang.JA,
            preferTraditionalChinese = currentLang == L10n.AppLang.ZH_HANT,
            preferTurkish = currentLang == L10n.AppLang.TR,
            preferVietnamese = currentLang == L10n.AppLang.VI,
            preferKorean = currentLang == L10n.AppLang.KO,
            preferPortugueseBR = currentLang == L10n.AppLang.PT_BR,
            preferRussian = currentLang == L10n.AppLang.RU,
            preferSpanish = currentLang == L10n.AppLang.ES,
            preferGerman = currentLang == L10n.AppLang.DE,
            preferFrench = currentLang == L10n.AppLang.FR,
            preferIndonesian = currentLang == L10n.AppLang.ID,
            preferThai = currentLang == L10n.AppLang.TH,
            preferItalian = currentLang == L10n.AppLang.IT,
            preferPolish = currentLang == L10n.AppLang.PL,
            preferArabic = currentLang == L10n.AppLang.AR,
            preferUkrainian = currentLang == L10n.AppLang.UK,
            preferHebrew = currentLang == L10n.AppLang.HE,
            preferMalay = currentLang == L10n.AppLang.MS
        )
    }

    AlertDialog(
        onDismissRequest = onDismiss,
        containerColor = colors.surface,
        title = {
            Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                val isRtlUpdateTitle = LocalLayoutDirection.current == LayoutDirection.Rtl
                Text(
                    text = if (isRtlUpdateTitle) "${"发现新版本".loc} \u2066v${release.versionName}\u2069" else "${"发现新版本".loc} v${release.versionName}",
                    color = colors.textPrimary,
                    fontWeight = FontWeight.Bold,
                    fontSize = 17.sp
                )
                CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
                    Text(
                        text = "v${AppUpdateParser.normalizeVersion(currentVersion)} → v${release.versionName}",
                        color = colors.textSecondary,
                        fontSize = 12.5.sp,
                        fontFamily = FontFamily.Monospace
                    )
                }
            }
        },
        text = {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .heightIn(max = 280.dp)
                    .verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                if (formattedNotes.isNotBlank()) {
                    Text(
                        text = formattedNotes,
                        color = colors.textSecondary,
                        fontSize = 13.sp,
                        lineHeight = 19.sp
                    )
                }

                when (state) {
                    is AppUpdateState.Downloading -> {
                        val progress = if (!state.selectingChannel && state.downloadedBytes > 0L && state.totalBytes > 0L) {
                            (state.downloadedBytes.toFloat() / state.totalBytes.toFloat()).coerceIn(0f, 1f)
                        } else {
                            null
                        }
                        if (progress != null) {
                            LinearProgressIndicator(
                                progress = { progress },
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(4.dp)),
                                color = colors.accentIndigo,
                                trackColor = colors.border
                            )
                        } else {
                            LinearProgressIndicator(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(4.dp)),
                                color = colors.accentIndigo,
                                trackColor = colors.border
                            )
                        }
                        val statusText = if (state.selectingChannel && state.downloadedBytes <= 0L) {
                            "正在选择最快通道…".loc
                        } else {
                            val mbUnit = when {
                                L10n.isRu() || L10n.isUk() -> "МБ"
                                L10n.isFr() -> "Mo"
                                else -> "MB"
                            }
                            val kbPerSec = when {
                                L10n.isRu() || L10n.isUk() -> "КБ/с"
                                L10n.isFr() -> "Ko/s"
                                else -> "KB/s"
                            }
                            val mbPerSec = when {
                                L10n.isRu() || L10n.isUk() -> "МБ/с"
                                L10n.isFr() -> "Mo/s"
                                else -> "MB/s"
                            }
                            val dlMb = "${L10n.formatDecimal(state.downloadedBytes / (1024.0 * 1024.0), 1)} $mbUnit"
                            val totalMb = if (state.totalBytes > 0L) {
                                " / ${L10n.formatDecimal(state.totalBytes / (1024.0 * 1024.0), 1)} $mbUnit"
                            } else {
                                ""
                            }
                            val speedSuffix = when {
                                state.speedBytesPerSec >= 1024L * 1024L ->
                                    " · ${L10n.formatDecimal(state.speedBytesPerSec / (1024.0 * 1024.0), 1)} $mbPerSec"
                                state.speedBytesPerSec >= 1024L ->
                                    " · ${state.speedBytesPerSec / 1024L} $kbPerSec"
                                else -> ""
                            }
                            val channelLabel = if (state.usingMirror) "国内镜像".loc else "GitHub"
                            "${"正在下载".loc} ($channelLabel) · $dlMb$totalMb$speedSuffix"
                        }
                        Text(
                            text = statusText,
                            color = colors.textMuted,
                            fontSize = 12.sp
                        )
                    }
                    is AppUpdateState.NeedsInstallPermission -> {
                        Text(
                            text = "安装包已校验完成。请先在系统设置中开启「允许来自此来源的应用」，返回后点击继续安装。".loc,
                            color = colors.accentIndigo,
                            fontSize = 12.5.sp,
                            lineHeight = 18.sp
                        )
                        if (state.signatureDiffers) {
                            Text(
                                text = "提示：新版已启用独立安全签名。若系统提示安装冲突，请先卸载旧版再安装，扫码即可重新配对。".loc,
                                color = colors.textMuted,
                                fontSize = 12.sp,
                                lineHeight = 17.sp
                            )
                        }
                    }
                    is AppUpdateState.ReadyToInstall -> {
                        Text(
                            text = "安装包已下载并完成完整性校验，点击下方按钮拉起系统安装。".loc,
                            color = colors.accentIndigo,
                            fontSize = 12.5.sp,
                            lineHeight = 18.sp
                        )
                        if (state.signatureDiffers) {
                            Text(
                                text = "提示：新版已启用独立安全签名。若系统提示安装冲突，请先卸载旧版再安装，扫码即可重新配对。".loc,
                                color = colors.textMuted,
                                fontSize = 12.sp,
                                lineHeight = 17.sp
                            )
                        }
                    }
                    is AppUpdateState.Error -> {
                        Text(
                            text = state.message,
                            color = colors.accentRed,
                            fontSize = 12.5.sp,
                            lineHeight = 18.sp
                        )
                        if (release.releasePageUrl.isNotBlank()) {
                            Text(
                                text = "在浏览器打开 GitHub Releases ›".loc,
                                color = colors.accentIndigo,
                                fontSize = 12.5.sp,
                                fontWeight = FontWeight.Medium,
                                modifier = Modifier.clickable { onOpenInBrowser(release.releasePageUrl) }
                            )
                        }
                    }
                    else -> Unit
                }
            }
        },
        confirmButton = {
            when (state) {
                is AppUpdateState.Downloading -> {
                    TextButton(onClick = onCancelDownload) {
                        Text(text = "取消下载".loc, color = colors.accentRed)
                    }
                }
                is AppUpdateState.NeedsInstallPermission -> {
                    TextButton(onClick = onOpenInstallPermission) {
                        Text(
                            text = "前往授权".loc,
                            color = colors.accentIndigo,
                            fontWeight = FontWeight.SemiBold
                        )
                    }
                }
                is AppUpdateState.ReadyToInstall -> {
                    TextButton(onClick = onTriggerInstall) {
                        Text(
                            text = "立即安装".loc,
                            color = colors.accentIndigo,
                            fontWeight = FontWeight.SemiBold
                        )
                    }
                }
                else -> {
                    TextButton(onClick = { onStartDownload(release) }) {
                        Text(
                            text = "立即更新".loc,
                            color = colors.accentIndigo,
                            fontWeight = FontWeight.SemiBold
                        )
                    }
                }
            }
        },
        dismissButton = {
            when (state) {
                is AppUpdateState.NeedsInstallPermission -> {
                    TextButton(onClick = onTriggerInstall) {
                        Text(text = "继续安装".loc, color = colors.textSecondary)
                    }
                }
                is AppUpdateState.Downloading -> {
                    TextButton(onClick = onDismiss) {
                        Text(text = "后台下载".loc, color = colors.textSecondary)
                    }
                }
                else -> {
                    TextButton(onClick = onDismiss) {
                        Text(text = "稍后".loc, color = colors.textSecondary)
                    }
                }
            }
        }
    )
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

private data class PickerMenuOption(
    val id: String,
    val label: String,
    val accentColor: Color? = null,
    val isGroupStart: Boolean = false,
    val groupHeader: String? = null
)

@Composable
private fun SettingsMenuPickerRow(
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

/**
 * 「常用模型」：设置页配置的两个常用模型，均可在全部可用模型与全部思考强度中任选。
 * 进入新会话首选常用模型 1，单击输入框上方模型胶囊在常用模型 1 与常用模型 2 间快速切换。
 */
@Composable
private fun DefaultModelSection(
    prefs: PreferencesManager,
    onLoadModels: suspend () -> Result<ModelsResponse>,
    onSaveFavoriteModels: ((String, String) -> Unit)? = null,
    onSaveOrchestratorExecutorModel: ((String) -> Unit)? = null
) {
    val colors = AntigravityTheme.colors
    val context = LocalContext.current
    val catalog by prefs.modelCatalogFlow.collectAsState()
    val favorite1 by prefs.favoriteModel1Flow.collectAsState()
    val favorite2 by prefs.favoriteModel2Flow.collectAsState()
    val allOptions = remember(catalog) {
        ModelDefaults.allSortedOptions(catalog?.models.orEmpty())
    }
    val orchestratorExecutorOptions = catalog?.orchestratorExecutorOptions.orEmpty()
    val orchestratorExecutorModel = (
        catalog?.orchestratorExecutorModel?.takeIf { it.isNotBlank() }
            ?: catalog?.modelPreferences?.orchestratorExecutorModel?.takeIf { it.isNotBlank() }
            ?: ""
    ).trim()
    var loadState by remember { mutableStateOf(if (catalog != null) "ok" else "loading") } // loading | ok | failed

    LaunchedEffect(Unit) {
        onLoadModels()
            .onSuccess {
                loadState = "ok"
            }
            .onFailure {
                loadState = if (catalog == null) "failed" else "ok"
            }
    }

    val baseFooter = when (loadState) {
        "loading" -> "正在读取可用模型...".loc
        "failed" -> "暂时无法读取实时模型列表，可先从内置列表中选择模型；新会话默认使用首选模型，已有会话自动同步电脑端最新模型；短按模型胶囊切换首选与次选，长按可任选模型。".loc
        else -> "新会话默认使用首选模型，已有会话自动同步电脑端最新模型；短按模型胶囊切换首选与次选，长按可任选模型。".loc
    }
    val footer = if (orchestratorExecutorOptions.isNotEmpty() && loadState != "loading") {
        "$baseFooter\n${"编排执行模型与电脑端 Antigravity 全局同步，若与当前编排模型相同将自动顺延。".loc}"
    } else {
        baseFooter
    }

    SettingsSection(title = "模型".loc, footer = footer) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(12.dp))
                .background(colors.surface)
                .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
        ) {
            FavoriteModelPickerRow(
                label = "首选模型".loc,
                selectedId = favorite1,
                options = allOptions,
                onMenuOpened = {
                    com.antigravity.mobile.data.service.DiscoveryTooltipManager.markFavoriteModelsTipSeen(context)
                },
                onSelect = { selected ->
                    com.antigravity.mobile.data.service.DiscoveryTooltipManager.markFavoriteModelsTipSeen(context)
                    if (onSaveFavoriteModels != null) {
                        onSaveFavoriteModels(selected, favorite2)
                    } else {
                        prefs.favoriteModel1 = selected
                    }
                }
            )
            HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
            FavoriteModelPickerRow(
                label = "次选模型".loc,
                selectedId = favorite2,
                options = allOptions,
                onMenuOpened = {
                    com.antigravity.mobile.data.service.DiscoveryTooltipManager.markFavoriteModelsTipSeen(context)
                },
                onSelect = { selected ->
                    com.antigravity.mobile.data.service.DiscoveryTooltipManager.markFavoriteModelsTipSeen(context)
                    if (onSaveFavoriteModels != null) {
                        onSaveFavoriteModels(favorite1, selected)
                    } else {
                        prefs.favoriteModel2 = selected
                    }
                }
            )
            if (orchestratorExecutorOptions.isNotEmpty()) {
                HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                OrchestratorExecutorModelPickerRow(
                    selectedId = orchestratorExecutorModel,
                    options = orchestratorExecutorOptions,
                    onSelect = { selected ->
                        if (onSaveOrchestratorExecutorModel != null) {
                            onSaveOrchestratorExecutorModel(selected)
                        } else {
                            prefs.updateOrchestratorExecutorModel(selected)
                        }
                    }
                )
            }
        }
    }
}

@Composable
private fun OrchestratorExecutorModelPickerRow(
    selectedId: String,
    options: List<ModelOption>,
    onSelect: (String) -> Unit
) {
    val colors = AntigravityTheme.colors
    val currentLang = L10n.currentLang
    val autoLabel = "自动（默认）".loc
    val selectedName = if (selectedId.isBlank()) {
        autoLabel
    } else {
        options.firstOrNull { it.id == selectedId }?.let {
            ModelDefaults.formatPickerLabel(it.name, it.tag)
        } ?: ModelDefaults.displayName(selectedId, options)
    }
    val selectedColor = if (selectedId.isBlank()) {
        colors.textSecondary
    } else {
        colors.modelProviderAccent(ModelDefaults.providerKind(selectedId))
    }
    val menuOptions = remember(options, colors, currentLang) {
        val list = mutableListOf<PickerMenuOption>()
        list.add(
            PickerMenuOption(
                id = "",
                label = autoLabel,
                accentColor = colors.textSecondary,
                isGroupStart = false,
                groupHeader = null
            )
        )
        var prevGroup: String? = null
        for (opt in options) {
            val kind = ModelDefaults.providerKind(opt.id)
            val isNewGroup = prevGroup != kind
            val header = if (isNewGroup) {
                when (kind.lowercase()) {
                    "gemini" -> "Gemini"
                    "claude" -> "Claude"
                    else -> "其他模型".loc
                }
            } else {
                null
            }
            prevGroup = kind
            list.add(
                PickerMenuOption(
                    id = opt.id,
                    label = ModelDefaults.formatPickerLabel(opt.name, opt.tag),
                    accentColor = colors.modelProviderAccent(kind),
                    isGroupStart = isNewGroup,
                    groupHeader = header
                )
            )
        }
        list
    }
    SettingsMenuPickerRow(
        label = "编排执行模型".loc,
        subtitle = null,
        selectedLabel = selectedName,
        selectedId = selectedId,
        selectedColor = selectedColor,
        options = menuOptions,
        onMenuOpened = null,
        onSelect = onSelect
    )
}

@Composable
private fun FavoriteModelPickerRow(
    label: String,
    subtitle: String? = null,
    selectedId: String,
    options: List<ModelOption>,
    onMenuOpened: (() -> Unit)? = null,
    onSelect: (String) -> Unit
) {
    val colors = AntigravityTheme.colors
    val currentLang = L10n.currentLang
    val selectedName = ModelDefaults.displayName(selectedId, options)
    val selectedColor = colors.modelProviderAccent(ModelDefaults.providerKind(selectedId))
    val menuOptions = remember(options, colors, currentLang) {
        var prevGroup: String? = null
        options.map { opt ->
            val kind = ModelDefaults.providerKind(opt.id)
            val isNewGroup = prevGroup != kind
            val isStart = prevGroup != null && isNewGroup
            val header = if (isNewGroup) {
                when (kind.lowercase()) {
                    "gemini" -> "Gemini"
                    "claude" -> "Claude"
                    "orchestrator" -> "Orchestrator"
                    else -> "其他模型".loc
                }
            } else {
                null
            }
            prevGroup = kind
            PickerMenuOption(
                id = opt.id,
                label = ModelDefaults.formatPickerLabel(opt.name, opt.tag),
                accentColor = colors.modelProviderAccent(kind),
                isGroupStart = isStart,
                groupHeader = header
            )
        }
    }
    SettingsMenuPickerRow(
        label = label,
        subtitle = subtitle,
        selectedLabel = selectedName,
        selectedId = selectedId,
        selectedColor = selectedColor,
        options = menuOptions,
        onMenuOpened = onMenuOpened,
        onSelect = onSelect
    )
}

@Composable
private fun ThemeModeSegmentedRow(
    selectedMode: String,
    onSelectMode: (String) -> Unit
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val currentLang = L10n.currentLang
    val items = remember(currentLang) {
        listOf("system" to "跟随系统".loc, "light" to "浅色".loc, "dark" to "深色".loc)
    }
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween
    ) {
        Text(
            text = "外观模式".loc,
            color = colors.textPrimary,
            fontSize = 15.sp,
            fontWeight = FontWeight.Medium,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.weight(1f, fill = false).padding(end = 8.dp)
        )
        Row(
            modifier = Modifier
                .clip(RoundedCornerShape(9.dp))
                .background(colors.surfaceVariant)
                .padding(2.dp),
            horizontalArrangement = Arrangement.spacedBy(2.dp)
        ) {
            items.forEach { (id, label) ->
                val selected = selectedMode == id
                Box(
                    modifier = Modifier
                        .clip(RoundedCornerShape(7.dp))
                        .background(if (selected) colors.surface else Color.Transparent)
                        .clickable {
                            haptic.light()
                            onSelectMode(id)
                        }
                        .padding(horizontal = 8.dp, vertical = 5.dp),
                    contentAlignment = Alignment.Center
                ) {
                    Text(
                        text = label,
                        color = if (selected) colors.textPrimary else colors.textSecondary,
                        fontSize = 12.sp,
                        fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
                        maxLines = 1,
                        softWrap = false
                    )
                }
            }
        }
    }
}

private fun t20Alerts(
    zh: String,
    zhHant: String,
    en: String,
    ja: String,
    tr: String,
    vi: String,
    ko: String,
    ptBR: String,
    ru: String,
    es: String,
    de: String,
    fr: String,
    id: String,
    th: String,
    it: String,
    pl: String,
    ar: String,
    uk: String,
    he: String,
    ms: String
): String = when (L10n.currentLang) {
    L10n.AppLang.EN -> en
    L10n.AppLang.JA -> ja
    L10n.AppLang.TR -> tr
    L10n.AppLang.VI -> vi
    L10n.AppLang.KO -> ko
    L10n.AppLang.PT_BR -> ptBR
    L10n.AppLang.RU -> ru
    L10n.AppLang.ES -> es
    L10n.AppLang.DE -> de
    L10n.AppLang.FR -> fr
    L10n.AppLang.ID -> id
    L10n.AppLang.TH -> th
    L10n.AppLang.IT -> it
    L10n.AppLang.PL -> pl
    L10n.AppLang.AR -> ar
    L10n.AppLang.UK -> uk
    L10n.AppLang.HE -> he
    L10n.AppLang.MS -> ms
    L10n.AppLang.ZH_HANT -> zhHant
    L10n.AppLang.ZH -> zh
}

private fun alertPrefSyncFailedError(): String = t20Alerts(
    "同步失败，请检查网关连接",
    "同步失敗，請檢查閘道連線",
    "Sync failed. Check gateway connection.",
    "同期に失敗しました。接続を確認してください。",
    "Eşitleme başarısız. Ağ geçidi bağlantısını kontrol edin.",
    "Đồng bộ thất bại. Hãy kiểm tra kết nối Gateway.",
    "동기화에 실패했어요. 게이트웨이 연결을 확인해 주세요.",
    "Falha ao sincronizar. Verifique a conexão com o gateway.",
    "Ошибка синхронизации. Проверьте подключение к шлюзу.",
    "Error al sincronizar. Verifica la conexión con el gateway.",
    "Sync fehlgeschlagen. Gateway-Verbindung prüfen.",
    "Échec de synchronisation. Vérifiez la connexion au gateway.",
    "Sinkronisasi gagal. Periksa koneksi gateway.",
    "ซิงก์ไม่สำเร็จ โปรดตรวจสอบการเชื่อมต่อเกตเวย์",
    "Sincronizzazione non riuscita. Verifica la connessione al gateway.",
    "Synchronizacja nie powiodła się. Sprawdź połączenie z bramką.",
    "فشلت المزامنة. تحقّق من الاتصال بالبوابة.",
    "Помилка синхронізації. Перевірте підключення до шлюзу.",
    "הסנכרון נכשל. בדוק את החיבור ל-Gateway.",
    "Penyegerakan gagal. Semak sambungan get laluan."
)

private fun alertPrefUnsupportedGatewayError(): String = t20Alerts(
    "当前网关版本暂不支持此选项，请升级网关",
    "目前閘道版本暫不支援此選項，請升級閘道",
    "This gateway version does not support this option yet. Please update mgy.",
    "現在のゲートウェイではこの項目に未対応です。mgy をアップデートしてください。",
    "Bu ağ geçidi sürümü bu seçeneği henüz desteklemiyor. Lütfen mgy sürümünü güncelleyin.",
    "Phiên bản Gateway hiện tại chưa hỗ trợ tùy chọn này. Vui lòng cập nhật mgy.",
    "현재 게이트웨이 버전은 이 옵션을 지원하지 않습니다. mgy를 업데이트해 주세요.",
    "Esta versão do gateway ainda não suporta esta opção. Atualize o mgy.",
    "Текущая версия шлюза не поддерживает эту опцию. Обновите mgy.",
    "Esta versión del gateway aún no admite esta opción. Actualiza mgy.",
    "Diese Gateway-Version unterstützt diese Option noch nicht. Bitte mgy aktualisieren.",
    "Cette version du gateway ne prend pas encore en charge cette option. Mettez à jour mgy.",
    "Versi gateway ini belum mendukung opsi ini. Harap perbarui mgy.",
    "เกตเวย์เวอร์ชันนี้ยังไม่รองรับตัวเลือกนี้ โปรดอัปเดต mgy",
    "Questa versione del gateway non supporta ancora questa opzione. Aggiorna mgy.",
    "Ta wersja bramki jeszcze nie obsługuje tej opcji. Zaktualizuj mgy.",
    "إصدار البوابة هذا لا يدعم هذا الخيار بعد. يرجى تحديث mgy.",
    "Поточна версія шлюзу ще не підтримує цю опцію. Оновіть mgy.",
    "גרסת ה-Gateway הזו עדיין לא תומכת באפשרות זו. אנא עדכן את mgy.",
    "Versi get laluan ini belum menyokong pilihan ini. Sila kemas kini mgy."
)

private fun alertPrefUnsupportedDelayError(): String = t20Alerts(
    "当前网关版本暂不支持延时补推，请升级网关",
    "目前閘道版本暫不支援延時補推，請升級閘道",
    "This gateway version does not support delayed fallback pushes yet. Please update mgy.",
    "現在のゲートウェイは遅延再送に未対応です。mgy をアップデートしてください。",
    "Bu ağ geçidi sürümü gecikmeli bildirimi desteklemiyor. Lütfen mgy sürümünü güncelleyin.",
    "Phiên bản Gateway hiện tại chưa hỗ trợ gửi bù theo độ trễ. Vui lòng cập nhật mgy.",
    "현재 게이트웨이 버전은 지연 재알림을 지원하지 않습니다. mgy를 업데이트해 주세요.",
    "Esta versão do gateway ainda não suporta reenvio atrasado. Atualize o mgy.",
    "Текущая версия шлюза ещё не поддерживает отложенную досылку. Обновите mgy.",
    "Esta versión del gateway aún no admite reenvío diferido. Actualiza mgy.",
    "Diese Gateway-Version unterstützt noch kein verzögertes Nachsenden. Bitte mgy aktualisieren.",
    "Cette version du gateway ne prend pas encore en charge la relance différée. Mettez à jour mgy.",
    "Versi gateway ini belum mendukung notifikasi susulan tertunda. Harap perbarui mgy.",
    "เกตเวย์เวอร์ชันนี้ยังไม่รองรับการแจ้งเตือนซ้ำแบบหน่วงเวลา โปรดอัปเดต mgy",
    "Questa versione del gateway non supporta ancora le notifiche ritardate. Aggiorna mgy.",
    "Ta wersja bramki jeszcze nie obsługuje opóźnionych powiadomień. Zaktualizuj mgy.",
    "إصدار البوابة هذا لا يدعم الإشعارات الاحتياطية المؤجّلة بعد. يرجى تحديث mgy.",
    "Поточна версія шлюзу ще не підтримує відкладене надсилання. Оновіть mgy.",
    "גרסת ה-Gateway הזו עדיין לא תומכת בהתראות גיבוי מושהות. אנא עדכן את mgy.",
    "Versi get laluan ini belum menyokong pemberitahuan sandaran tertunda. Sila kemas kini mgy."
)

private fun desktopIdleLabel20(seconds: Int): String {
    if (seconds >= 60 && seconds % 60 == 0) {
        val mins = seconds / 60
        return t20Alerts(
            "$mins 分钟", "$mins 分鐘", "$mins min", "${mins} 分", "$mins dk",
            "$mins phút", "${mins}분", "$mins min", "$mins мин", "$mins min",
            "$mins Min.", "$mins min", "$mins mnt", "$mins นาที",
            "$mins min", "$mins min",
            L10n.arPlural(mins, "0 دقيقة", "دقيقة واحدة", "دقيقتان", "$mins دقائق", "$mins دقيقة", "$mins دقيقة"),
            "$mins хв",
            L10n.hePlural(mins, "דקה אחת", "2 דקות", "$mins דקות"),
            "$mins min"
        )
    }
    return t20Alerts(
        "$seconds 秒", "$seconds 秒", "${seconds}s", "${seconds} 秒", "$seconds sn",
        "$seconds giây", "${seconds}초", "$seconds s", "$seconds с", "$seconds s",
        "$seconds Sek.", "$seconds s", "$seconds dtk", "$seconds วินาที",
        "$seconds s", "$seconds s",
        L10n.arPlural(seconds, "0 ثانية", "ثانية واحدة", "ثانيتان", "$seconds ثوانٍ", "$seconds ثانية", "$seconds ثانية"),
        "$seconds с",
        L10n.hePlural(seconds, "שנייה אחת", "2 שניות", "$seconds שניות"),
        "$seconds saat"
    )
}

private fun desktopApprovalDelaySummary20(seconds: Int): String {
    if (seconds >= 60 && seconds % 60 == 0) {
        val mins = seconds / 60
        return t20Alerts(
            "$mins 分钟后补推", "$mins 分鐘後補推", "After $mins min", "${mins}分後に通知", "$mins dk sonra",
            "Bù sau $mins phút", "${mins}분 후 재알림", "Após $mins min", "Через $mins мин", "Tras $mins min",
            "Nach $mins Min.", "Après $mins min", "Susulan $mins mnt", "แจ้งซ้ำหลัง $mins นาที",
            "Dopo $mins min", "Po $mins min",
            L10n.arPlural(mins, "بعد 0 دقيقة", "بعد دقيقة واحدة", "بعد دقيقتين", "بعد $mins دقائق", "بعد $mins دقيقة", "بعد $mins دقيقة"),
            "Через $mins хв",
            "אחרי ${L10n.hePlural(mins, "דקה אחת", "2 דקות", "$mins דקות")}",
            "Selepas $mins min"
        )
    }
    return t20Alerts(
        "$seconds 秒后补推", "$seconds 秒後補推", "After ${seconds}s", "${seconds}秒後に通知", "$seconds sn sonra",
        "Bù sau $seconds giây", "${seconds}초 후 재알림", "Após $seconds s", "Через $seconds с", "Tras $seconds s",
        "Nach $seconds Sek.", "Après $seconds s", "Susulan $seconds dtk", "แจ้งซ้ำหลัง $seconds วินาที",
        "Dopo $seconds s", "Po $seconds s",
        L10n.arPlural(seconds, "بعد 0 ثانية", "بعد ثانية واحدة", "بعد ثانيتين", "بعد $seconds ثوانٍ", "بعد $seconds ثانية", "بعد $seconds ثانية"),
        "Через $seconds с",
        "אחרי ${L10n.hePlural(seconds, "שנייה אחת", "2 שניות", "$seconds שניות")}",
        "Selepas $seconds saat"
    )
}

@Composable
private fun LiveActivitiesSubpageContent(
    prefs: PreferencesManager
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val localContext = LocalContext.current
    val lifecycleOwner = LocalLifecycleOwner.current
    val isDemoMode = DemoGateway.isEnabled
    fun checkSystemNotificationGranted(): Boolean {
        return if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            ContextCompat.checkSelfPermission(localContext, Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED
        } else {
            NotificationManagerCompat.from(localContext).areNotificationsEnabled()
        }
    }
    var isNotificationPermissionGranted by remember { mutableStateOf(checkSystemNotificationGranted()) }
    var canPostPromotedNotifications by remember {
        mutableStateOf(LiveUpdateSupport.canPostPromotedNotifications(localContext))
    }
    DisposableEffect(lifecycleOwner, localContext) {
        val observer = LifecycleEventObserver { _, event ->
            if (event == Lifecycle.Event.ON_RESUME) {
                isNotificationPermissionGranted = checkSystemNotificationGranted()
                canPostPromotedNotifications = LiveUpdateSupport.canPostPromotedNotifications(localContext)
            }
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        onDispose { lifecycleOwner.lifecycle.removeObserver(observer) }
    }

    val enableLiveActivities by prefs.enableLiveActivitiesFlow.collectAsState()
    val summaryVisibility by prefs.liveActivitySummaryVisibilityFlow.collectAsState()
    val showStopButton by prefs.liveActivityShowStopButtonFlow.collectAsState()
    val showApprovalButtons by prefs.liveActivityShowApprovalButtonsFlow.collectAsState()

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 16.dp, vertical = 14.dp)
            .navigationBarsPadding(),
        verticalArrangement = Arrangement.spacedBy(20.dp)
    ) {
        SettingsSection(
            title = "实时活动".loc,
            footer = "在灵动岛和锁屏上显示任务进展及后台命令。".loc
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 16.dp, vertical = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        text = "实时活动".loc,
                        color = colors.textPrimary,
                        fontSize = 15.sp,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f).padding(end = 12.dp)
                    )
                    Switch(
                        checked = enableLiveActivities,
                        onCheckedChange = { enabled ->
                            haptic.light()
                            prefs.enableLiveActivities = enabled
                            if (!enabled) {
                                com.antigravity.mobile.data.service.LiveActivityNotificationManager
                                    .sharedInstanceOrNull()
                                    ?.cancelActivity()
                            }
                        },
                        colors = SwitchDefaults.colors(
                            checkedThumbColor = Color.White,
                            checkedTrackColor = colors.accentIndigo
                        )
                    )
                }

                if (!isDemoMode && LiveUpdateSupport.shouldShowPromotionPermissionBanner(
                        sdkInt = Build.VERSION.SDK_INT,
                        notificationsGranted = isNotificationPermissionGranted,
                        liveActivitiesEnabled = enableLiveActivities,
                        canPostPromoted = canPostPromotedNotifications
                    )
                ) {
                    HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable { LiveUpdateSupport.openPromotionSettings(localContext) }
                            .padding(horizontal = 16.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Default.NotificationsActive,
                            contentDescription = "实时活动权限".loc,
                            tint = colors.accentIndigo,
                            modifier = Modifier.size(18.dp)
                        )
                        Text(
                            text = "系统「实时活动」未开启，点击前往系统设置开启".loc,
                            color = colors.accentIndigo,
                            fontSize = 13.sp,
                            modifier = Modifier.weight(1f)
                        )
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.NavigateNext,
                            contentDescription = null,
                            tint = colors.textMuted,
                            modifier = Modifier.size(16.dp)
                        )
                    }
                }
            }
        }

        if (enableLiveActivities) {
            SettingsSection(
                title = t20Alerts(
                    "锁屏与通知摘要隐私",
                    "鎖定畫面與通知摘要隱私",
                    "Lock-Screen & Notification Privacy",
                    "ロック画面と通知のプライバシー",
                    "Kilit Ekranı ve Bildirim Gizliliği",
                    "Quyền riêng tư màn hình khóa & thông báo",
                    "잠금 화면 및 알림 개인정보 보호",
                    "Privacidade na Tela de Bloqueio e Notificações",
                    "Конфиденциальность уведомлений",
                    "Privacidad en pantalla de bloqueo",
                    "Sperrbildschirm- & Hinweis-Privatsphäre",
                    "Confidentialité des notifications",
                    "Privasi Layar Kunci & Notifikasi",
                    "ความเป็นส่วนตัวหน้าจอล็อกและการแจ้งเตือน",
                    "Privacy blocco schermo e notifiche",
                    "Prywatność ekranu blokady i powiadomień",
                    "خصوصية شاشة القفل والإشعارات",
                    "Приватність екрана блокування та сповіщень",
                    "פרטיות מסך הנעילה והתראות",
                    "Privasi Skrin Kunci & Pemberitahuan"
                ),
                footer = t20Alerts(
                    "控制实时活动与提醒横幅在锁屏及通知栏中是否隐藏会话标题与命令摘要。",
                    "控制即時動態與提醒橫幅在鎖定畫面及通知列中是否隱藏對話標題與命令摘要。",
                    "Control whether session titles and command snippets are redacted on the lock screen or in all notifications.",
                    "ロック画面や通知でセッション名・コマンド概要を隠すかどうかを設定します。",
                    "Oturum başlıklarının ve komut özetlerinin kilit ekranında veya tüm bildirimlerde gizlenip gizlenmeyeceğini kontrol edin.",
                    "Kiểm soát việc ẩn tiêu đề phiên và đoạn lệnh trên màn hình khóa hoặc toàn bộ thông báo.",
                    "잠금 화면이나 알림에서 세션 제목과 명령 요약을 숨길지 설정해요.",
                    "Controle se títulos de sessão e trechos de comando são ocultados na tela de bloqueio ou nas notificações.",
                    "Управляйте скрытием заголовков чатов и фрагментов команд на экране блокировки или во всех уведомлениях.",
                    "Controla si los títulos de sesión y fragmentos de comandos se ocultan en la pantalla de bloqueo o en todas las notificaciones.",
                    "Steuere, ob Sitzungstitel und Befehlsauszüge auf dem Sperrbildschirm oder in allen Hinweisen ausgeblendet werden.",
                    "Choisissez si les titres de session et extraits de commande sont masqués sur l'écran verrouillé ou dans toutes les notifications.",
                    "Atur apakah judul sesi dan cuplikan perintah disembunyikan di layar kunci atau di semua notifikasi.",
                    "กำหนดว่าจะซ่อนชื่อเซสชันและตัวอย่างคำสั่งบนหน้าจอล็อกหรือในการแจ้งเตือนทั้งหมดหรือไม่",
                    "Scegli se oscurare i titoli delle sessioni e gli estratti di comandi nella schermata di blocco o in tutte le notifiche.",
                    "Wybierz, czy tytuły sesji i fragmenty poleceń mają być ukrywane na ekranie blokady lub we wszystkich powiadomieniach.",
                    "تحكّم في إخفاء عناوين الجلسات ومقتطفات الأوامر على شاشة القفل أو في جميع الإشعارات.",
                    "Налаштуйте приховування назв сесій і фрагментів команд на екрані блокування або в усіх сповіщеннях.",
                    "שלוט אם כותרות הפעלות וקטעי פקודות יוסתרו במסך הנעילה או בכל ההתראות.",
                    "Kawal sama ada tajuk sesi dan coretan perintah disembunyikan pada skrin kunci atau dalam semua pemberitahuan."
                )
            ) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(12.dp))
                        .background(colors.surface)
                        .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                ) {
                    val privacyOptions = listOf(
                        Triple(
                            PreferencesManager.SUMMARY_VISIBILITY_ALWAYS,
                            t20Alerts("始终显示摘要", "始終顯示摘要", "Always Show Summary", "常に概要を表示", "Özeti Her Zaman Göster", "Luôn hiện tóm tắt", "항상 요약 표시", "Sempre Mostrar Resumo", "Всегда показывать сводку", "Mostrar resumen siempre", "Zusammenfassung immer zeigen", "Toujours afficher le résumé", "Selalu Tampilkan Ringkasan", "แสดงสรุปเสมอ", "Mostra sempre il riepilogo", "Zawsze pokazuj podsumowanie", "إظهار الملخّص دائماً", "Завжди показувати зведення", "הצג סיכום תמיד", "Sentiasa Papar Ringkasan"),
                            t20Alerts(
                                "锁屏与解锁状态均展示会话标题与步骤摘要",
                                "鎖定與解鎖皆顯示對話標題與步驟摘要",
                                "Show session title and step summary on lock screen",
                                "ロック画面でもタイトルと進捗を表示",
                                "Kilit ekranında oturum başlığını ve adım özetini göster",
                                "Hiển thị tiêu đề phiên và tóm tắt bước trên màn hình khóa",
                                "잠금 화면에서도 세션 제목과 단계 요약을 표시",
                                "Mostrar título da sessão e resumo da etapa na tela de bloqueio",
                                "Показывать название чата и сводку шага на экране блокировки",
                                "Mostrar título de sesión y resumen de paso en pantalla de bloqueo",
                                "Sitzungstitel und Schritt-Zusammenfassung auf Sperrbildschirm zeigen",
                                "Afficher le titre et le résumé sur l'écran verrouillé",
                                "Tampilkan judul sesi dan ringkasan langkah di layar kunci",
                                "แสดงชื่อเซสชันและสรุปขั้นตอนบนหน้าจอล็อก",
                                "Mostra titolo della sessione e riepilogo nella schermata di blocco",
                                "Pokazuj tytuł sesji i podsumowanie kroku na ekranie blokady",
                                "عرض عنوان الجلسة وملخّص الخطوة على شاشة القفل",
                                "Показувати назву сесії та зведення кроку на екрані блокування",
                                "הצגת כותרת הפעלה וסיכום שלב במסך הנעילה",
                                "Papar tajuk sesi dan ringkasan langkah pada skrin kunci"
                            )
                        ),
                        Triple(
                            PreferencesManager.SUMMARY_VISIBILITY_LOCK_SCREEN_HIDDEN,
                            t20Alerts("仅锁屏隐藏（推荐）", "僅鎖定畫面隱藏（推薦）", "Hide on Lock Screen (Recommended)", "ロック画面のみ非表示（推奨）", "Kilit Ekranında Gizle (Önerilen)", "Ẩn trên màn hình khóa (Khuyên dùng)", "잠금 화면에서만 숨기기 (권장)", "Ocultar na Tela de Bloqueio (Recomendado)", "Скрывать на экране блокировки (рек.)", "Ocultar en pantalla de bloqueo (rec.)", "Auf Sperrbildschirm ausblenden (empf.)", "Masquer sur écran verrouillé (rec.)", "Sembunyikan di Layar Kunci (Disarankan)", "ซ่อนเฉพาะหน้าจอล็อก (แนะนำ)", "Nascondi su blocco schermo (cons.)", "Ukryj na ekranie blokady (zalec.)", "إخفاء على شاشة القفل (موصى به)", "Приховувати на екрані блокування (рек.)", "הסתר במסך הנעילה (מומלץ)", "Sembunyi pada Skrin Kunci (Disyorkan)"),
                            t20Alerts(
                                "锁屏仅显示通用进度，解锁后展示完整详情",
                                "鎖定畫面僅顯示通用進度，解鎖後顯示完整詳情",
                                "Redact details while locked; reveal after unlocking",
                                "ロック時は汎用表示、解除後に詳細を表示",
                                "Kilitliyken ayrıntıları gizle; kilit açılınca tam içeriği göster",
                                "Ẩn chi tiết khi khóa máy; hiển thị đầy đủ sau khi mở khóa",
                                "잠금 시 일반 진행만 표시하고 잠금 해제 후 상세 표시",
                                "Ocultar detalhes enquanto bloqueado; exibir ao desbloquear",
                                "Скрывать детали при блокировке; показывать после разблокировки",
                                "Ocultar detalles con pantalla bloqueada; mostrar al desbloquear",
                                "Details im gesperrten Zustand verbergen; nach Entsperren anzeigen",
                                "Masquer les détails quand verrouillé ; afficher après déverrouillage",
                                "Sembunyikan detail saat terkunci; tampilkan setelah dibuka",
                                "ซ่อนรายละเอียดขณะล็อกหน้าจอ และแสดงเต็มหลังปลดล็อก",
                                "Oscura i dettagli a schermo bloccato; mostra dopo lo sblocco",
                                "Ukryj szczegóły przy blokadzie; pokaż po odblokowaniu",
                                "إخفاء التفاصيل أثناء القفل وإظهارها بعد فتح القفل",
                                "Приховувати деталі під час блокування та показувати після розблокування",
                                "הסתרת פרטים במצב נעול; חשיפה לאחר ביטול נעילה",
                                "Sembunyi butiran semasa dikunci; dedahkan selepas dibuka kunci"
                            )
                        ),
                        Triple(
                            PreferencesManager.SUMMARY_VISIBILITY_NEVER,
                            t20Alerts("始终隐藏摘要", "始終隱藏摘要", "Always Hide Summary", "常に概要を非表示", "Özeti Her Zaman Gizle", "Luôn ẩn tóm tắt", "항상 요약 숨기기", "Sempre Ocultar Resumo", "Всегда скрывать сводку", "Ocultar resumen siempre", "Zusammenfassung immer ausblenden", "Toujours masquer le résumé", "Selalu Sembunyikan Ringkasan", "ซ่อนสรุปเสมอ", "Nascondi sempre il riepilogo", "Zawsze ukrywaj podsumowanie", "إخفاء الملخّص دائماً", "Завжди приховувати зведення", "הסתר סיכום תמיד", "Sentiasa Sembunyi Ringkasan"),
                            t20Alerts(
                                "通知栏始终仅显示「Multigravity」与通用状态",
                                "通知列始終僅顯示「Multigravity」與通用狀態",
                                "Always mask title and snippet in notifications",
                                "通知欄でも常に汎用ステータスのみ表示",
                                "Bildirimlerde başlık ve özetleri her zaman gizle",
                                "Luôn ẩn tiêu đề và tóm tắt trong thông báo",
                                "알림에 항상 제목과 요약을 숨기고 일반 상태만 표시",
                                "Sempre ocultar títulos e trechos nas notificações",
                                "Всегда скрывать заголовки и фрагменты в уведомлениях",
                                "Ocultar siempre títulos y fragmentos en las notificaciones",
                                "Titel und Auszüge in Benachrichtigungen immer verbergen",
                                "Toujours masquer le titre et les extraits dans les notifications",
                                "Selalu sembunyikan judul dan cuplikan di notifikasi",
                                "ซ่อนชื่อและข้อความย่อในการแจ้งเตือนเสมอ",
                                "Oscura sempre titoli ed estratti nelle notifiche",
                                "Zawsze ukrywaj tytuły i fragmenty w powiadomieniach",
                                "إخفاء العنوان والمقتطف دائماً في الإشعارات",
                                "Завжди приховувати назви й фрагменти у сповіщеннях",
                                "הסתרה תמידית של כותרות וקטעים בהתראות",
                                "Sentiasa lindungi tajuk dan coretan dalam pemberitahuan"
                            )
                        )
                    )
                    privacyOptions.forEachIndexed { idx, (value, titleText, descText) ->
                        val selected = summaryVisibility == value
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable {
                                    haptic.light()
                                    prefs.liveActivitySummaryVisibility = value
                                    com.antigravity.mobile.data.service.LiveActivityNotificationManager
                                        .sharedInstanceOrNull()
                                        ?.refreshActiveActivitiesForDisplayPreference()
                                }
                                .padding(horizontal = 16.dp, vertical = 12.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(12.dp)
                        ) {
                            Column(modifier = Modifier.weight(1f)) {
                                Text(
                                    text = titleText,
                                    color = colors.textPrimary,
                                    fontSize = 15.sp,
                                    fontWeight = FontWeight.Medium
                                )
                                Text(
                                    text = descText,
                                    color = colors.textSecondary,
                                    fontSize = 12.sp,
                                    lineHeight = 16.sp
                                )
                            }
                            if (selected) {
                                Icon(
                                    imageVector = Icons.Default.Check,
                                    contentDescription = null,
                                    tint = colors.accentBlue,
                                    modifier = Modifier.size(18.dp)
                                )
                            }
                        }
                        if (idx < privacyOptions.lastIndex) {
                            HorizontalDivider(
                                color = colors.separator.copy(alpha = 0.35f),
                                thickness = 0.5.dp,
                                modifier = Modifier.padding(start = 16.dp)
                            )
                        }
                    }
                }
            }

            SettingsSection(
                title = "快捷操作按钮".loc,
                footer = "关闭后，实时活动通知与胶囊将不显示对应按钮也无法快捷操作，点击通知直接进入会话。".loc
            ) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(12.dp))
                        .background(colors.surface)
                        .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                ) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 16.dp, vertical = 4.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Text(
                            text = "显示停止按钮".loc,
                            color = colors.textPrimary,
                            fontSize = 15.sp,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f).padding(end = 12.dp)
                        )
                        Switch(
                            checked = showStopButton,
                            onCheckedChange = { enabled ->
                                haptic.light()
                                prefs.liveActivityShowStopButton = enabled
                                com.antigravity.mobile.data.service.LiveActivityNotificationManager
                                    .sharedInstanceOrNull()
                                    ?.refreshActiveActivitiesForDisplayPreference()
                            },
                            colors = SwitchDefaults.colors(
                                checkedThumbColor = Color.White,
                                checkedTrackColor = colors.accentIndigo
                            )
                        )
                    }
                    HorizontalDivider(
                        color = colors.separator.copy(alpha = 0.35f),
                        thickness = 0.5.dp,
                        modifier = Modifier.padding(start = 16.dp)
                    )
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 16.dp, vertical = 4.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Text(
                            text = "显示审批按钮".loc,
                            color = colors.textPrimary,
                            fontSize = 15.sp,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f).padding(end = 12.dp)
                        )
                        Switch(
                            checked = showApprovalButtons,
                            onCheckedChange = { enabled ->
                                haptic.light()
                                prefs.liveActivityShowApprovalButtons = enabled
                                com.antigravity.mobile.data.service.LiveActivityNotificationManager
                                    .sharedInstanceOrNull()
                                    ?.refreshActiveActivitiesForDisplayPreference()
                            },
                            colors = SwitchDefaults.colors(
                                checkedThumbColor = Color.White,
                                checkedTrackColor = colors.accentIndigo
                            )
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun NotificationAlertsSubpageContent(
    prefs: PreferencesManager,
    alertPrefs: ApiClient.AlertPreferencesPayload,
    syncError: String?,
    isPaired: Boolean,
    pushChannels: List<ExternalPushChannel>,
    pushChannelsSupported: Boolean,
    pushChannelsLoadedOnce: Boolean,
    onToggle: (String, Boolean) -> Unit,
    onUpdateDesktopIdle: (Int) -> Unit,
    onOpenDesktopApprovalStrategy: () -> Unit,
    onOpenExternalPushChannels: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val stallMins = if (alertPrefs.stallMinutes > 0) alertPrefs.stallMinutes else 8
    val isDemo = DemoGateway.isEnabled
    val showDesktopMuteSection = isDemo || alertPrefs.supportsDesktopActiveMute
    val supportsDelayPicker = isDemo || alertPrefs.supportsDesktopApprovalDelay
    val isDesktopMuteHostUnsupported = !isDemo && !alertPrefs.isDesktopPresenceSupported
    val effectiveDesktopIdleSeconds = if (alertPrefs.desktopIdleSeconds > 0) alertPrefs.desktopIdleSeconds else 60
    val presetDesktopIdleSeconds = listOf(30, 60, 120, 300, 600)
    val desktopIdleOptions = remember(effectiveDesktopIdleSeconds) {
        if (presetDesktopIdleSeconds.contains(effectiveDesktopIdleSeconds)) {
            presetDesktopIdleSeconds
        } else {
            (presetDesktopIdleSeconds + effectiveDesktopIdleSeconds).sorted()
        }
    }
    var showDesktopIdleMenu by remember { mutableStateOf(false) }

    fun t20(
        zh: String,
        zhHant: String,
        en: String,
        ja: String,
        tr: String,
        vi: String,
        ko: String,
        ptBR: String,
        ru: String,
        es: String,
        de: String,
        fr: String,
        id: String,
        th: String,
        it: String,
        pl: String,
        ar: String,
        uk: String,
        he: String,
        ms: String
    ): String = t20Alerts(zh, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar, uk, he, ms)

    val taskSectionFooter = if (alertPrefs.desktopActiveMute && alertPrefs.desktopActiveMuteApprovals) {
        if (supportsDelayPicker && alertPrefs.desktopApprovalDelaySeconds > 0) {
            val summary = desktopApprovalDelaySummary20(alertPrefs.desktopApprovalDelaySeconds)
            t20(
                "已开启在席待审批延时补推（$summary），Antigravity 在前台时暂缓，超时未批或离席自动补推。",
                "已開啟在席待審核延時補推（$summary），Antigravity 在前景時暫緩，逾時未審或離席自動補推。",
                "Delayed approval fallback ($summary) is active: defers while Antigravity is in front and pushes on timeout or when you step away.",
                "在席時の承認遅延再送（$summary）が有効です。Antigravity 最前面時は保留し、タイムアウトや離席時に自動通知します。",
                "Gecikmeli onay bildirimi ($summary) açık: Antigravity öndeyken ertelenir, süre dolunca veya ayrılınca otomatik gönderilir.",
                "Đang bật gửi bù phê duyệt ($summary): tạm hoãn khi Antigravity ở nền trước, tự gửi bù khi quá giờ hoặc rời máy.",
                "승인 지연 재알림($summary)이 켜져 있습니다. Antigravity 전면 시 보류되며 시간 초과나 자리 비움 시 자동 전송됩니다.",
                "Reenvio atrasado de aprovações ($summary) ativo: adia com Antigravity em primeiro plano e notifica no tempo limite ou ao sair.",
                "Включена отложенная досылка одобрений ($summary): ждёт, пока Antigravity в фокусе, и отправляет по таймеру или при уходе.",
                "Reenvío diferido de aprobaciones ($summary) activo: pospone con Antigravity en primer plano y avisa al vencer o al ausentarte.",
                "Verzögertes Nachsenden für Freigaben ($summary) aktiv: pausiert mit Antigravity im Vordergrund und sendet bei Zeitablauf oder Abwesenheit.",
                "Relance différée des approbations ($summary) active : diffère si Antigravity est au premier plan et notifie après délai ou en absence.",
                "Notifikasi susulan persetujuan ($summary) aktif: tunda saat Antigravity di depan, kirim otomatis saat waktu habis atau pergi.",
                "เปิดการแจ้งเตือนอนุมัติซ้ำแบบหน่วงเวลา ($summary) อยู่ จะชะลอเมื่อ Antigravity อยู่ด้านหน้าและแจ้งเตือนเมื่อครบเวลาหรือลุกออกจากเครื่อง",
                "Notifica ritardata delle approvazioni attiva ($summary): sospende quando Antigravity è in primo piano e invia allo scadere o se ti allontani.",
                "Opóźnione powiadomienia o zatwierdzeniach ($summary) aktywne: wstrzymuje, gdy Antigravity jest na pierwszym planie, i wysyła po czasie lub po odejściu.",
                "الإشعار الاحتياطي المؤجّل للموافقات ($summary) مفعّل: يؤجّل التنبيه أثناء وجود Antigravity في المقدّمة ويرسله عند انتهاء المهلة أو مغادرتك.",
                "Увімкнено відкладене надсилання схвалень ($summary): чекає, поки Antigravity на передньому плані, і надсилає за таймером або коли ви відходите.",
                "התראת גיבוי מושהית לאישורים ($summary) פעילה: משהה כש-Antigravity בחזית ושולחת עם תום הזמן או כשאתה מתרחק.",
                "Pemberitahuan sandaran kelulusan tertunda ($summary) aktif: ditangguhkan semasa Antigravity di hadapan dan dihantar apabila tamat masa atau anda beredar."
            )
        } else {
            t20(
                "已开启「待审批也一起静默」，人在电脑前时审批与提问也会暂停推送，锁屏或离席后自动恢复。",
                "已開啟「待審核也一起靜音」，人在電腦前時審核與提問也會暫停推播，鎖定或離席後自動恢復。",
                "Approval muting is active: approvals and questions pause while you are at your desk and resume after locking or stepping away.",
                "「承認通知もミュート」がオンです。PC操作中は承認・質問の通知も一時停止し、ロックや離席で自動再開します。",
                "Onayları da sessize alma açık: bilgisayar başındayken onay ve sorular da duraklar, kilitte veya ayrılınca devam eder.",
                "Đã bật tắt tiếng cả phê duyệt: thông báo phê duyệt và câu hỏi sẽ tạm dừng khi bạn ngồi máy và tự bật lại khi khóa/rời máy.",
                "승인 알림 음소거가 켜져 있어 컴퓨터 사용 중에는 승인·질문 알림도 일시 중지되며 잠금·자리 비움 후 자동 재개돼요.",
                "Silenciamento de aprovações ativo: aprovações e perguntas pausam enquanto você está no PC e retornam ao bloquear ou sair.",
                "Заглушение одобрений включено: запросы и вопросы на паузе, пока вы за ПК, и вернутся после блокировки или ухода.",
                "El silencio de aprobaciones está activo: se pausan mientras estás en el equipo y se reanudan al bloquear o ausentarte.",
                "Freigabe-Stummschaltung aktiv: Anfragen pausieren am Desktop und setzen sich nach Sperren oder Abwesenheit fort.",
                "Mise en sourdine des approbations active : elles sont suspendues au bureau et reprennent au verrouillage ou en absence.",
                "Senyapkan persetujuan aktif: persetujuan & pertanyaan dijeda saat di komputer dan aktif kembali saat terkunci atau pergi.",
                "เปิดปิดเสียงคำขออนุมัติอยู่ การแจ้งเตือนคำขอและคำถามจะหยุดชั่วคราวขณะอยู่หน้าคอม และกลับมาเมื่อล็อกจอหรือไม่อยู่",
                "Silenziamento approvazioni attivo: approvazioni e domande restano in pausa alla scrivania e riprendono al blocco o in assenza.",
                "Wyciszanie zatwierdzeń aktywne: zatwierdzenia i pytania są wstrzymywane przy biurku i wznawiane po zablokowaniu lub odejściu.",
                "كتم الموافقات مفعّل: تتوقف إشعارات الموافقات والأسئلة مؤقتاً أثناء وجودك أمام الحاسوب وتُستأنف عند القفل أو المغادرة.",
                "Вимкнення звуку схвалень активне: запити й питання призупиняються за ПК і відновлюються після блокування або відсутності.",
                "השתקת אישורים פעילה: אישורים ושאלות מושהים כשאתה ליד המחשב וחוזרים לאחר נעילה או התרחקות.",
                "Redaman kelulusan aktif: kelulusan dan soalan dijeda semasa anda di komputer dan disambung semula apabila dikunci atau anda beredar."
            )
        }
    } else {
        t20(
            "审批请求与 Agent 提问在通知开启时始终提醒，确保离席不漏批。",
            "審核請求與 Agent 提問在通知開啟時始終提醒，確保離席不漏審。",
            "Approval requests and agent questions always notify while notifications are enabled.",
            "承認リクエストと Agent からの質問は、通知がオンの間は常に通知されます。",
            "Bildirimler açıkken onay istekleri ve agent soruları her zaman bildirilir.",
            "Yêu cầu phê duyệt và câu hỏi từ Agent luôn được thông báo khi bật thông báo.",
            "알림이 켜져 있는 동안 승인 요청과 에이전트 질문은 항상 알림이 울립니다.",
            "Solicitações de aprovação e perguntas do agente sempre notificam enquanto as notificações estiverem ativas.",
            "Запросы на одобрение и вопросы агента всегда отправляют уведомления, пока уведомления включены.",
            "Las solicitudes de aprobación y preguntas del agente siempre notifican mientras las notificaciones estén activadas.",
            "Freigabeanfragen und Agenten-Fragen benachrichtigen immer, solange Benachrichtigungen aktiv sind.",
            "Les demandes d'approbation et questions de l'agent notifient toujours tant que les notifications sont activées.",
            "Permintaan persetujuan dan pertanyaan agen selalu memberi notifikasi saat notifikasi aktif.",
            "คำขออนุมัติและคำถามจากเอเจนต์จะแจ้งเตือนเสมอตราบใดที่เปิดการแจ้งเตือนไว้",
            "Le richieste di approvazione e le domande dell'agente inviano sempre notifiche quando sono attive.",
            "Prośby o zatwierdzenie i pytania agenta zawsze wysyłają powiadomienia, gdy są włączone.",
            "تُرسل طلبات الموافقة وأسئلة الوكيل إشعارات دائماً ما دامت الإشعارات مفعّلة.",
            "Запити на схвалення та питання агента завжди надсилають сповіщення, доки сповіщення увімкнено.",
            "בקשות אישור ושאלות סוכן תמיד מתריעות כל עוד ההתראות פעילות.",
            "Permintaan kelulusan dan soalan ejen sentiasa memberi pemberitahuan selagi pemberitahuan diaktifkan."
        )
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 16.dp, vertical = 14.dp)
            .navigationBarsPadding(),
        verticalArrangement = Arrangement.spacedBy(20.dp)
    ) {
        SettingsSection(
            title = t20("任务与会话提醒", "任務與對話提醒", "Tasks & Sessions", "タスクとセッション", "Görevler ve Oturumlar", "Tác vụ & Phiên", "작업 및 세션", "Tarefas e Sessões", "Задачи и чаты", "Tareas y sesiones", "Aufgaben & Chats", "Tâches et sessions", "Tugas & Sesi", "งานและเซสชัน", "Attività e sessioni", "Zadania i sesje", "المهام والجلسات", "Завдання та сесії", "משימות והפעלות", "Tugasan & Sesi"),
            footer = taskSectionFooter
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                CompactSubpageToggleRow(
                    title = t20("任务完成与失败", "任務完成與失敗", "Task Completed & Failed", "タスク完了・失敗", "Görev Tamamlandı / Başarısız", "Hoàn tất & Lỗi tác vụ", "작업 완료 및 실패", "Tarefa Concluída e Falha", "Завершение и сбои задач", "Tareas completadas y fallidas", "Abgeschlossen & Fehlgeschlagen", "Tâche terminée ou échouée", "Tugas Selesai & Gagal", "งานเสร็จสิ้นและล้มเหลว", "Attività completate o fallite", "Ukończone i nieudane zadania", "اكتمال المهام وفشلها", "Завершення та збої завдань", "השלמת משימות וכישלונות", "Tugasan Selesai & Gagal"),
                    subtitle = t20(
                        "任务执行完毕或异常终止时提醒",
                        "任務執行完畢或異常終止時提醒",
                        "Notify when a run finishes or stops with an error",
                        "タスク完了またはエラー停止時に通知",
                        "Bir çalışma bittiğinde veya hatayla durduğunda bildir",
                        "Thông báo khi tác vụ hoàn tất hoặc dừng do lỗi",
                        "작업이 완료되거나 오류로 중단될 때 알림",
                        "Notificar quando uma execução terminar ou parar com erro",
                        "Уведомлять при завершении или ошибке задачи",
                        "Notificar cuando una ejecución termine o falle con error",
                        "Benachrichtigen, wenn ein Lauf endet oder fehlschlägt",
                        "Notifier à la fin d'une tâche ou en cas d'erreur",
                        "Beri tahu saat tugas selesai atau berhenti karena error",
                        "แจ้งเตือนเมื่องานเสร็จสิ้นหรือหยุดจากข้อผิดพลาด",
                        "Avvisa al termine di un'esecuzione o in caso di errore",
                        "Powiadom, gdy przebieg zakończy się lub przerwie błędem",
                        "التنبيه عند انتهاء التشغيل أو توقّفه بسبب خطأ",
                        "Сповіщати про завершення запуску або зупинку через помилку",
                        "התראה כאשר הרצה מסתיימת או נעצרת עם שגיאה",
                        "Beritahu apabila tugasan selesai atau terhenti kerana ralat"
                    ),
                    checked = alertPrefs.taskCompletion,
                    enabled = true,
                    onCheckedChange = {
                        haptic.light()
                        onToggle("task_completion", it)
                    }
                )
                HorizontalDivider(
                    color = colors.separator.copy(alpha = 0.35f),
                    thickness = 0.5.dp,
                    modifier = Modifier.padding(start = 16.dp)
                )
                CompactSubpageToggleRow(
                    title = t20("长任务疑似卡死", "長任務疑似卡住", "Stalled Long Task", "長時間タスクの停止検知", "Takılan Uzun Görev", "Tác vụ dài bị treo", "장시간 작업 지연 감지", "Tarefa Longa Travada", "Зависание долгой задачи", "Tarea larga detenida", "Stockende lange Aufgabe", "Tâche longue bloquée", "Tugas Panjang Macet", "งานยาวดูเหมือนค้าง", "Attività lunga bloccata", "Zawieszone długie zadanie", "توقّف مهمة طويلة", "Зависання довгого завдання", "משימה ארוכה תקועה", "Tugasan Panjang Tersekat"),
                    subtitle = t20(
                        "连续 $stallMins 分钟无新输出或步骤推进时提醒",
                        "連續 $stallMins 分鐘無新輸出或步驟推進時提醒",
                        "Notify after $stallMins min with no new output or step progress",
                        "$stallMins 分間新しい出力や進行がない場合に通知",
                        "$stallMins dk boyunca yeni çıktı veya adım ilerlemesi olmazsa bildir",
                        "Thông báo sau $stallMins phút không có đầu ra hoặc bước mới",
                        "${stallMins}분간 새 출력이나 진행이 없을 때 알림",
                        "Notificar após $stallMins min sem nova saída ou progresso",
                        "Уведомлять через $stallMins мин без нового вывода или прогресса",
                        "Notificar tras $stallMins min sin nueva salida ni progreso",
                        "Nach $stallMins Min. ohne neue Ausgabe oder Fortschritt melden",
                        "Notifier après $stallMins min sans nouvelle sortie ni progression",
                        "Beri tahu setelah $stallMins mnt tanpa output atau kemajuan baru",
                        "แจ้งเตือนเมื่อไม่มีผลลัพธ์หรือความคืบหน้าใหม่ครบ $stallMins นาที",
                        "Avvisa dopo $stallMins min senza nuovo output o avanzamento",
                        "Powiadom po $stallMins min bez nowego wyjścia ani postępu",
                        "التنبيه بعد ${L10n.arPlural(stallMins, "0 دقيقة", "دقيقة واحدة", "دقيقتين", "$stallMins دقائق", "$stallMins دقيقة", "$stallMins دقيقة")} دون مخرجات أو تقدّم جديد",
                        "Сповіщати через $stallMins хв без нового виводу чи прогресу",
                        "התראה לאחר ${L10n.hePlural(stallMins, "דקה אחת", "2 דקות", "$stallMins דקות")} ללא פלט או התקדמות חדשה",
                        "Beritahu selepas $stallMins min tanpa output atau kemajuan baharu"
                    ),
                    checked = alertPrefs.taskStall,
                    enabled = true,
                    onCheckedChange = {
                        haptic.light()
                        onToggle("task_stall", it)
                    }
                )
                if (alertPrefs.isCacheMissLive) {
                    HorizontalDivider(
                        color = colors.separator.copy(alpha = 0.35f),
                        thickness = 0.5.dp,
                        modifier = Modifier.padding(start = 16.dp)
                    )
                    CompactSubpageToggleRow(
                        title = t20("缓存连续未命中", "快取連續未命中", "Repeated Cache Misses", "キャッシュ連続ミス", "Ardışık Önbellek Iskaları", "Trượt bộ đệm liên tiếp", "연속 캐시 미스", "Falhas Repetidas de Cache", "Повторные промахи кэша", "Fallos repetidos de caché", "Wiederholte Cache-Misses", "Défauts de cache répétés", "Cache Miss Berulang", "พลาดแคชต่อเนื่อง", "Mancati hit cache ripetuti", "Powtarzające się braki cache", "إخفاقات متكررة في Cache Hit", "Повторні промахи кешу", "החמצות מטמון חוזרות", "Kegagalan Cache Berulang"),
                        subtitle = t20(
                            "长任务连续 3 步大上下文未命中缓存时提醒",
                            "長任務連續 3 步大上下文未命中快取時提醒",
                            "Notify after 3 consecutive large-context cache misses",
                            "大コンテキストで3ステップ連続キャッシュ未命中時に通知",
                            "Art arda 3 büyük bağlam önbellek ıskasında bildir",
                            "Thông báo sau 3 lần trượt bộ đệm ngữ cảnh lớn liên tiếp",
                            "큰 컨텍스트에서 3단계 연속 캐시 미스 시 알림",
                            "Notificar após 3 falhas consecutivas de cache em contexto grande",
                            "Уведомлять после 3 промахов кэша подряд при большом контексте",
                            "Notificar tras 3 fallos consecutivos de caché en contexto grande",
                            "Nach 3 Cache-Misses in Folge bei großem Kontext melden",
                            "Notifier après 3 défauts de cache consécutifs sur un grand contexte",
                            "Beri tahu setelah 3 cache miss beruntun pada konteks besar",
                            "แจ้งเตือนเมื่อพลาดแคช 3 ขั้นตอนติดกันในบริบทขนาดใหญ่",
                            "Avvisa dopo 3 mancati hit cache consecutivi su contesti ampi",
                            "Powiadom po 3 kolejnych brakach cache przy dużym kontekście",
                            "التنبيه بعد 3 إخفاقات متتالية في ذاكرة التخزين المؤقت بسياق كبير",
                            "Сповіщати після 3 промахів кешу поспіль за великого контексту",
                            "התראה לאחר 3 החמצות מטמון רצופות בהקשר גדול",
                            "Beritahu selepas 3 kegagalan cache berturut-turut pada konteks besar"
                        ),
                        checked = alertPrefs.cacheMiss,
                        enabled = true,
                        onCheckedChange = {
                            haptic.light()
                            onToggle("cache_miss", it)
                        }
                    )
                }
            }
        }

        SettingsSection(
            title = t20("额度与配额提醒", "額度與用量提醒", "Quota & Usage Alerts", "クォータと使用量", "Kota ve Kullanım Uyarıları", "Cảnh báo hạn mức & sử dụng", "할당량 및 사용량 알림", "Alertas de Cota e Uso", "Квота и расход", "Alertas de cuota y uso", "Kontingent & Verbrauch", "Alertes quota et usage", "Peringatan Kuota & Pakai", "แจ้งเตือนโควตาและการใช้", "Avvisi quota e utilizzo", "Alerty limitów i użycia", "تنبيهات الحصة والاستخدام", "Сповіщення про квоту та витрати", "התראות מכסה ושימוש", "Amaran Kuota & Penggunaan"),
            footer = syncError ?: if (!isPaired) {
                t20(
                    "配对网关后修改的开关将实时同步并生效。",
                    "配對閘道後修改的開關將即時同步並生效。",
                    "Pair with a gateway to sync alert settings live.",
                    "ペアリング後に設定がゲートウェイへ即時同期されます。",
                    "Uyarı ayarlarını canlı eşitlemek için bir ağ geçidiyle eşleştirin.",
                    "Ghép nối với Gateway để đồng bộ trực tiếp cài đặt cảnh báo.",
                    "게이트웨이와 페어링하면 알림 설정이 실시간 동기화돼요.",
                    "Pareie com um gateway para sincronizar os alertas em tempo real.",
                    "Подключите шлюз для синхронизации настроек уведомлений в реальном времени.",
                    "Vincula un gateway para sincronizar las alertas en tiempo real.",
                    "Mit einem Gateway koppeln, um Hinweistypen live zu synchronisieren.",
                    "Associez un gateway pour synchroniser les alertes en direct.",
                    "Pasangkan dengan gateway untuk menyinkronkan peringatan secara langsung.",
                    "จับคู่กับเกตเวย์เพื่อซิงก์การตั้งค่าการแจ้งเตือนแบบเรียลไทม์",
                    "Abbina un gateway per sincronizzare gli avvisi in tempo reale.",
                    "Sparuj z bramką, aby synchronizować ustawienia alertów na żywo.",
                    "اقرن ببوابة لمزامنة إعدادات التنبيهات فورياً.",
                    "Підключіть шлюз для синхронізації налаштувань сповіщень у реальному часі.",
                    "צמד ל-Gateway כדי לסנכרן את הגדרות ההתראות בזמן אמת.",
                    "Gandingkan dengan get laluan untuk menyegerakkan tetapan amaran secara langsung."
                )
            } else {
                t20(
                    "开关实时同步至本机网关并跨设备生效。",
                    "開關即時同步至本機閘道並跨裝置生效。",
                    "Toggles sync live to your local gateway across paired devices.",
                    "設定はローカルゲートウェイへ即時同期され、全端末に反映されます。",
                    "Anahtarlar yerel ağ geçidinize anlık eşitlenir ve tüm cihazlarda geçerli olur.",
                    "Công tắc đồng bộ trực tiếp tới Gateway cục bộ và áp dụng trên mọi thiết bị.",
                    "스위치는 로컬 게이트웨이에 실시간 동기화되어 모든 기기에 적용돼요.",
                    "As opções sincronizam ao vivo com seu gateway local em todos os dispositivos.",
                    "Переключатели синхронизируются с локальным шлюзом и действуют на всех устройствах.",
                    "Los interruptores se sincronizan en vivo con tu gateway local en todos los dispositivos.",
                    "Schalter werden live mit deinem lokalen Gateway auf allen Geräten synchronisiert.",
                    "Les réglages se synchronisent en direct sur votre gateway local et vos appareils.",
                    "Pengaturan disinkronkan langsung ke gateway lokal di semua perangkat terpasang.",
                    "สวิตช์จะซิงก์ไปยังเกตเวย์ในเครื่องและมีผลกับทุกอุปกรณ์ที่จับคู่ทันที",
                    "Le opzioni si sincronizzano in tempo reale sul gateway locale e su tutti i dispositivi abbinati.",
                    "Przełączniki synchronizują się na żywo z lokalną bramką na wszystkich sparowanych urządzeniach.",
                    "تتزامن المفاتيح فورياً مع البوابة المحلية عبر جميع الأجهزة المقترنة.",
                    "Перемикачі синхронізуються наживо з локальним шлюзом на всіх підключених пристроях.",
                    "המתגים מסתנכרנים בזמן אמת ל-Gateway המקומי בכל המכשירים המצומדים.",
                    "Suis disegerakkan secara langsung ke get laluan tempatan merentas semua peranti berganding."
                )
            }
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                CompactSubpageToggleRow(
                    title = t20("低额度预警", "低額度預警", "Low Quota Warning", "残量低下アラート", "Düşük Kota Uyarısı", "Cảnh báo hạn mức thấp", "할당량 부족 경고", "Aviso de Cota Baixa", "Низкая квота", "Aviso de cuota baja", "Niedriges Kontingent", "Alerte quota bas", "Peringatan Kuota Rendah", "เตือนโควตาใกล้หมด", "Avviso quota bassa", "Ostrzeżenie o niskim limicie", "تحذير انخفاض الحصة", "Попередження про низьку квоту", "אזהרת מכסה נמוכה", "Amaran Kuota Rendah"),
                    subtitle = t20(
                        "任一额度池降至 20% 或 5% 以下时提醒",
                        "任一額度池降至 20% 或 5% 以下時提醒",
                        "Notify when any quota bucket drops below 20% or 5%",
                        "いずれかのクォータ残量が 20% または 5% 未満で通知",
                        "Herhangi bir kota havuzu %20 veya %5 altına düştüğünde bildir",
                        "Thông báo khi bất kỳ hạn mức nào giảm dưới 20% hoặc 5%",
                        "할당량 풀이 20% 또는 5% 미만으로 떨어질 때 알림",
                        "Notificar quando qualquer cota cair abaixo de 20% ou 5%",
                        "Уведомлять при падении любой квоты ниже 20% или 5%",
                        "Notificar cuando cualquier cuota baje del 20% o 5%",
                        "Melden, wenn ein Kontingent unter 20% oder 5% fällt",
                        "Notifier quand un quota passe sous 20\u00A0% ou 5\u00A0%",
                        "Beri tahu saat kuota mana pun turun di bawah 20% atau 5%",
                        "แจ้งเตือนเมื่อโควตากลุ่มใดลดต่ำกว่า 20% หรือ 5%",
                        "Avvisa quando una quota scende sotto il 20% o il 5%",
                        "Powiadom, gdy dowolny limit spadnie poniżej 20% lub 5%",
                        "التنبيه عند انخفاض أي حصة إلى أقل من 20% أو 5%",
                        "Сповіщати, коли будь-яка квота падає нижче 20% або 5%",
                        "התראה כשמאגר מכסה כלשהו יורד מתחת ל-20% או 5%",
                        "Beritahu apabila mana-mana kumpulan kuota jatuh bawah 20% atau 5%"
                    ),
                    checked = alertPrefs.quotaLow,
                    enabled = true,
                    onCheckedChange = {
                        haptic.light()
                        onToggle("quota_low", it)
                    }
                )
                HorizontalDivider(
                    color = colors.separator.copy(alpha = 0.35f),
                    thickness = 0.5.dp,
                    modifier = Modifier.padding(start = 16.dp)
                )
                CompactSubpageToggleRow(
                    title = t20("额度提前重置提醒", "額度提前重設提醒", "Bonus Quota Reset", "クォータ早期リセット通知", "Erken Kota Yenileme", "Đặt lại hạn mức sớm", "할당량 조기 초기화 알림", "Renovação Antecipada de Cota", "Досрочный сброс квоты", "Reinicio anticipado de cuota", "Vorzeitiger Kontingent-Reset", "Réinitialisation anticipée", "Reset Kuota Lebih Awal", "เตือนรีเซ็ตโควตาก่อนกำหนด", "Ripristino anticipato quota", "Wcześniejszy reset limitu", "إعادة تعيين مبكّرة للحصة", "Дострокове оновлення квоти", "איפוס מכסה מוקדם", "Set Semula Kuota Awal"),
                    subtitle = t20(
                        "检测到官方非周期提前回满额度时提醒",
                        "偵測到官方非週期提前回滿額度時提醒",
                        "Notify when an unexpected early quota refill is detected",
                        "周期外の公式クォータ回復を検知した際に通知",
                        "Dönem dışı erken kota yenilenmesi algılandığında bildir",
                        "Thông báo khi phát hiện hạn mức được nạp đầy sớm ngoài chu kỳ",
                        "주기 외 조기 할당량 복원이 감지될 때 알림",
                        "Notificar ao detectar recarga antecipada inesperada da cota",
                        "Уведомлять при внеплановом досрочном пополнении квоты",
                        "Notificar al detectar una recarga anticipada inesperada de cuota",
                        "Melden, wenn eine unerwartete vorzeitige Auffüllung erkannt wird",
                        "Notifier lors d'un rechargement anticipé imprévu du quota",
                        "Beri tahu saat terdeteksi pengisian ulang kuota lebih awal",
                        "แจ้งเตือนเมื่อตรวจพบว่าโควตาถูกเติมเต็มก่อนรอบปกติ",
                        "Avvisa se viene rilevata una ricarica anticipata imprevista",
                        "Powiadom po wykryciu nieoczekiwanego wcześniejszego odnowienia limitu",
                        "التنبيه عند رصد إعادة تعبئة مبكّرة غير متوقّعة للحصة",
                        "Сповіщати при виявленні позапланового дострокового поповнення квоти",
                        "התראה בעת זיהוי מילוי מכסה מוקדם בלתי צפוי",
                        "Beritahu apabila isian semula kuota awal di luar jangkaan dikesan"
                    ),
                    checked = alertPrefs.quotaBonusReset,
                    enabled = true,
                    onCheckedChange = {
                        haptic.light()
                        onToggle("quota_bonus_reset", it)
                    }
                )
                HorizontalDivider(
                    color = colors.separator.copy(alpha = 0.35f),
                    thickness = 0.5.dp,
                    modifier = Modifier.padding(start = 16.dp)
                )
                CompactSubpageToggleRow(
                    title = t20("异常骤降与静默扣额", "異常驟降與靜默扣額", "Rapid Drop & Idle Drain", "急激な減少・アイドル消費", "Ani Düşüş ve Boşta Tüketim", "Giảm đột ngột & Hao ngầm", "급격한 감소 및 유휴 소진", "Queda Rápida e Consumo Ocioso", "Резкое падение и фоновый расход", "Caída rápida y consumo inactivo", "Starker Abfall & Leerlauf-Verbrauch", "Chute brusque et consommation au repos", "Penurunan Drastis & Pemakaian Senyap", "โควตาลดฮวบหรือหายขณะว่าง", "Calo rapido e consumo inattivo", "Nagły spadek i zużycie w spoczynku", "هبوط مفاجئ واستهلاك خامل", "Різке падіння та фонова витрата", "ירידה חדה וצריכה במנוחה", "Kejatuhan Mendadak & Penggunaan Melahu"),
                    subtitle = t20(
                        "短时骤降或无活跃会话却发生扣额时提醒",
                        "短時驟降或無活躍對話卻發生扣額時提醒",
                        "Notify on sudden quota drops or drain while idle",
                        "短時間の急減やアイドル中の消費を検知した際に通知",
                        "Ani kota düşüşünde veya boşta tüketim algılandığında bildir",
                        "Thông báo khi hạn mức tụt đột ngột hoặc hao hụt lúc nhàn rỗi",
                        "단시간 급감 또는 유휴 중 할당량 소진 감지 시 알림",
                        "Notificar quedas bruscas ou consumo de cota em ociosidade",
                        "Уведомлять о резком снижении квоты или расходе в простое",
                        "Notificar caídas bruscas de cuota o consumo en inactividad",
                        "Bei plötzlichem Abfall oder Verbrauch im Leerlauf melden",
                        "Notifier en cas de chute soudaine ou de consommation sans session active",
                        "Beri tahu saat kuota turun mendadak atau berkurang tanpa sesi aktif",
                        "แจ้งเตือนเมื่อโควตาลดรวดเร็วหรือถูกหักทั้งที่ไม่มีเซสชันทำงาน",
                        "Avvisa in caso di calo improvviso o consumo senza sessioni attive",
                        "Powiadom o nagłym spadku limitu lub zużyciu bez aktywnych sesji",
                        "التنبيه عند هبوط الحصة فجأة أو استنزافها دون جلسات نشطة",
                        "Сповіщати про раптове падіння квоти або витрату в простої",
                        "התראה על ירידה פתאומית במכסה או צריכה ללא הפעלה פעילה",
                        "Beritahu apabila kuota jatuh mendadak atau susut tanpa sesi aktif"
                    ),
                    checked = alertPrefs.quotaAnomaly,
                    enabled = true,
                    onCheckedChange = {
                        haptic.light()
                        onToggle("quota_anomaly", it)
                    }
                )
            }
        }

        if (showDesktopMuteSection) {
            val currentApprovalSummary = when {
                !alertPrefs.desktopActiveMuteApprovals -> t20(
                    "立即提醒", "立即提醒", "Notify Immediately", "すぐに通知", "Hemen Bildir",
                    "Báo ngay", "즉시 알림", "Notificar Agora", "Сразу", "Al instante",
                    "Sofort melden", "Alerter aussitôt", "Beri Tahu Segera", "แจ้งเตือนทันที",
                    "Avvisa subito", "Powiadom od razu", "إشعار فوري",
                    "Одразу", "התראה מיידית", "Beritahu Serta-merta"
                )
                alertPrefs.desktopApprovalDelaySeconds <= 0 -> t20(
                    "始终静默", "始終靜音", "Always Mute", "常にミュート", "Her Zaman Sessiz",
                    "Luôn tắt tiếng", "항상 음소거", "Sempre Silenciar", "Всегда тихо", "Siempre silenciar",
                    "Immer stumm", "Toujours muet", "Selalu Senyapkan", "ปิดเสียงเสมอ",
                    "Sempre silenzioso", "Zawsze wycisz", "كتم دائماً",
                    "Завжди тихо", "השתקה תמידית", "Sentiasa Redam"
                )
                else -> desktopApprovalDelaySummary20(alertPrefs.desktopApprovalDelaySeconds)
            }
            SettingsSection(
                title = t20(
                    "电脑在席静音", "電腦在席靜音", "Mute While at Desktop", "PC在席時のミュート", "Masaüstü Etkin Sessize Alma",
                    "Tắt tiếng khi dùng máy tính", "PC 사용 중 음소거", "Silenciar no Computador", "Тишина за ПК", "Silenciar al usar el PC",
                    "Am Desktop stummschalten", "Silence au bureau", "Senyapkan Saat di Komputer", "ปิดเสียงเมื่ออยู่หน้าคอม",
                    "Silenzia alla scrivania", "Wycisz przy komputerze", "كتم الإشعارات أمام الحاسوب",
                    "Тиша за комп’ютером", "השתקה ליד המחשב", "Redam Semasa di Desktop"
                ),
                footer = syncError ?: when {
                    isDesktopMuteHostUnsupported -> t20(
                        "当前宿主机不支持桌面活跃检测（如无头 Linux 服务器），开启后将自动保持正常推送。",
                        "目前宿主機不支援桌面活躍偵測（如無頭 Linux 伺服器），開啟後將自動保持正常推播。",
                        "This host does not support desktop activity detection (e.g. headless Linux). Notifications will continue normally.",
                        "このホストはデスクトップ活動検知に未対応（ヘッドレス Linux 等）のため、通常どおり通知されます。",
                        "Bu ana bilgisayar masaüstü etkinlik algılamayı desteklemiyor (ör. başlıksız Linux). Bildirimler normal şekilde sürer.",
                        "Máy chủ này chưa hỗ trợ phát hiện hoạt động máy tính (ví dụ Linux không giao diện). Thông báo vẫn hoạt động bình thường.",
                        "이 호스트는 데스크톱 활동 감지를 지원하지 않아(예: 헤드리스 Linux) 알림이 정상 전송됩니다.",
                        "Este host não suporta detecção de atividade na área de trabalho (ex.: Linux headless). As notificações continuam normalmente.",
                        "Этот хост не поддерживает определение активности рабочего стола (например, headless Linux). Уведомления продолжат приходить.",
                        "Este equipo no admite detección de actividad de escritorio (p. ej. Linux sin entorno gráfico). Las notificaciones seguirán con normalidad.",
                        "Dieser Host unterstützt keine Desktop-Aktivitätserkennung (z. B. Headless-Linux). Hinweise werden weiterhin normal gesendet.",
                        "Cet hôte ne prend pas en charge la détection d'activité du bureau (ex. Linux sans interface). Les alertes continuent normalement.",
                        "Host ini tidak mendukung deteksi aktivitas desktop (mis. Linux headless). Notifikasi akan tetap berjalan normal.",
                        "โฮสต์นี้ไม่รองรับการตรวจจับการใช้งานเดสก์ท็อป (เช่น Linux แบบไม่มีหน้าจอ) ระบบจะแจ้งเตือนตามปกติ",
                        "Questo host non supporta il rilevamento dell'attività desktop (es. Linux headless). Le notifiche proseguiranno normalmente.",
                        "Ten host nie obsługuje wykrywania aktywności pulpitu (np. Linux headless). Powiadomienia będą działać normalnie.",
                        "لا يدعم هذا المضيف رصد نشاط سطح المكتب (مثل Linux دون واجهة). ستستمر الإشعارات كالمعتاد.",
                        "Цей хост не підтримує визначення активності робочого столу (наприклад, headless Linux). Сповіщення працюватимуть як зазвичай.",
                        "מארח זה אינו תומך בזיהוי פעילות שולחן עבודה (כגון Linux ללא ממשק). ההתראות ימשיכו כרגיל.",
                        "Hos ini tidak menyokong pengesanan aktiviti desktop (cth. Linux headless). Pemberitahuan akan diteruskan seperti biasa."
                    )
                    supportsDelayPicker -> t20(
                        "电脑未锁屏且有键鼠操作时自动静默；待审批仅在 Antigravity 位于前台时暂缓，超时未批、切离窗口或锁屏将立即补推。",
                        "電腦未鎖定且有鍵鼠操作時自動靜音；待審核僅在 Antigravity 位於前景時暫緩，逾時未審、切換視窗或鎖定將立即補推。",
                        "Automatically mutes while unlocked with recent input. Approvals defer only when Antigravity is in front and fall back immediately on timeout, window switch, or lock.",
                        "ロック解除中でキーボード・マウス操作がある間は自動ミュート。承認通知は Antigravity が最前面の時のみ保留し、タイムアウト・切替・ロックで即座に通知します。",
                        "Kilit açık ve klavye/fare etkinken otomatik sessize alır. Onaylar yalnızca Antigravity öndeyken ertelenir; süre dolunca, geçişte veya kilitte hemen gönderilir.",
                        "Tự động tắt tiếng khi máy mở khóa và có thao tác phím/chuột. Phê duyệt chỉ hoãn khi Antigravity ở nền trước và gửi bù ngay khi quá giờ, chuyển cửa sổ hoặc khóa máy.",
                        "잠금 해제 및 키보드·마우스 활동 시 자동 음소거됩니다. 승인 알림은 Antigravity가 전면에 있을 때만 보류되며 시간 초과·창 전환·잠금 시 즉시 전송됩니다.",
                        "Silencia automaticamente com o PC desbloqueado e ativo. Aprovações só são adiadas com o Antigravity em primeiro plano e reenviadas ao vencer o tempo, trocar de janela ou bloquear.",
                        "Автоматически заглушает при активной работе за ПК. Одобрения откладываются только когда Antigravity в фокусе и досылаются по таймеру, при переключении окна или блокировке.",
                        "Silencia automáticamente con el equipo desbloqueado y activo. Las aprobaciones solo se posponen con Antigravity en primer plano y se envían al vencer, cambiar de ventana o bloquear.",
                        "Schaltet bei entsperrtem, aktivem Desktop stumm. Freigaben pausieren nur mit Antigravity im Vordergrund und werden bei Zeitablauf, Fensterwechsel oder Sperre sofort gesendet.",
                        "Coupe automatiquement les alertes sur poste actif. Les approbations ne sont différées que si Antigravity est au premier plan, puis relancées après délai, changement de fenêtre ou verrouillage.",
                        "Senyapkan otomatis saat layar terbuka dan ada aktivitas. Persetujuan hanya ditunda saat Antigravity di depan, dan segera dikirim saat waktu habis, pindah jendela, atau terkunci.",
                        "ปิดเสียงอัตโนมัติเมื่อไม่ได้ล็อกจอและมีการใช้งาน ส่วนคำขออนุมัติจะชะลอเฉพาะเมื่อ Antigravity อยู่ด้านหน้า และแจ้งเตือนทันทีเมื่อครบเวลา สลับหน้าต่าง หรือล็อกจอ",
                        "Silenzia automaticamente quando il computer è sbloccato e attivo. Le approvazioni vengono differite solo con Antigravity in primo piano e inviate subito allo scadere, al cambio finestra o al blocco.",
                        "Automatycznie wycisza przy odblokowanym i aktywnym komputerze. Zatwierdzenia są odraczane tylko, gdy Antigravity jest na pierwszym planie, i wysyłane natychmiast po czasie, zmianie okna lub blokadzie.",
                        "يكتم الإشعارات تلقائياً عند فتح القفل ووجود نشاط. تُؤجَّل الموافقات فقط أثناء وجود Antigravity في المقدّمة وتُرسَل فوراً عند انتهاء المهلة أو تبديل النافذة أو القفل.",
                        "Автоматично вимикає звук за активного розблокованого ПК. Схвалення відкладаються лише коли Antigravity на передньому плані й одразу надсилаються за таймером, зміною вікна чи блокуванням.",
                        "משתיק אוטומטית כשהמחשב פתוח ופעיל. אישורים מושהים רק כש-Antigravity בחזית ונשלחים מיידית עם תום הזמן, מעבר חלון או נעילה.",
                        "Meredam secara automatik apabila skrin tidak dikunci dan aktif. Kelulusan hanya ditangguhkan semasa Antigravity di hadapan dan dihantar serta-merta apabila tamat masa, bertukar tetingkap atau dikunci."
                    )
                    else -> t20(
                        "电脑未锁屏且最近有键鼠操作时自动静默；锁屏或离开超时后自动恢复。",
                        "電腦未鎖定且最近有鍵鼠操作時自動靜音；鎖定或離開逾時後自動恢復。",
                        "Mutes pushes while the desktop is unlocked and recently active; resumes when locked or idle.",
                        "ロック解除中で最近操作がある間は通知をミュートし、ロックや離席で自動再開します。",
                        "Masaüstü kilitli değilken ve yakın zamanda kullanım varken sessize alır; kilitlenince veya boşta kalınca devam eder.",
                        "Tự động tắt tiếng khi máy mở khóa và có thao tác gần đây; tự bật lại khi khóa hoặc rời máy.",
                        "컴퓨터 잠금이 해제되고 최근 활동이 있으면 자동 음소거되며 잠금 또는 자리 비움 시 자동 재개돼요.",
                        "Silencia notificações enquanto o PC estiver desbloqueado e ativo; retoma ao bloquear ou ficar ocioso.",
                        "Заглушает уведомления при активном разблокированном ПК; возобновляет при блокировке или простое.",
                        "Silencia avisos con el equipo desbloqueado y activo; se reanuda al bloquear o quedar inactivo.",
                        "Schaltet bei entsperrtem aktivem Desktop stumm; setzt sich nach Sperre oder Leerlauf fort.",
                        "Coupe les notifications sur ordinateur actif ; reprend au verrouillage ou après inactivité.",
                        "Senyapkan notifikasi saat desktop tidak terkunci dan aktif; lanjut otomatis saat terkunci atau menganggur.",
                        "ปิดเสียงเมื่อคอมไม่ล็อกและมีการใช้งานล่าสุด และกลับมาแจ้งเตือนเมื่อล็อกหรือปล่อยว่าง",
                        "Silenzia le notifiche quando il computer è sbloccato e attivo; riprende al blocco o in inattività.",
                        "Wycisza powiadomienia przy odblokowanym i aktywnym komputerze; wznawia po blokadzie lub bezczynności.",
                        "يكتم الإشعارات أثناء فتح قفل الحاسوب ونشاطه، ويستأنفها عند القفل أو الخمول.",
                        "Вимикає сповіщення за активного розблокованого ПК та відновлює їх після блокування чи простою.",
                        "משתיק התראות כשהמחשב פתוח ופעיל, ומחדש בעת נעילה או חוסר פעילות.",
                        "Meredam pemberitahuan semasa desktop tidak dikunci dan aktif; bersambung semula apabila dikunci atau melahu."
                    )
                }
            ) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(12.dp))
                        .background(colors.surface)
                        .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                ) {
                    CompactSubpageToggleRow(
                        title = t20(
                            "电脑活跃时静默手机推送", "電腦活躍時靜音手機推播", "Mute Push While Desktop Active", "PC作業中はスマホ通知をミュート", "Masaüstü Etkinken Bildirimleri Sessize Al",
                            "Tắt thông báo khi dùng máy tính", "PC 사용 중 모바일 알림 끄기", "Silenciar Push no PC Ativo", "Без уведомлений за ПК", "Silenciar móvil con PC activo",
                            "Handy-Push am Desktop stumm", "Couper les alertes au bureau", "Senyapkan Ponsel Saat PC Aktif", "ปิดแจ้งเตือนมือถือขณะใช้คอม",
                            "Silenzia notifiche se attivo al PC", "Wycisz push przy aktywnym PC", "كتم إشعارات الهاتف أثناء نشاط الحاسوب",
                            "Без push-сповіщень за ПК", "השתקת התראות כשהמחשב פעיל", "Redam Pemberitahuan Semasa PC Aktif"
                        ),
                        subtitle = t20(
                            "人在电脑前时暂停手机推送", "人在電腦前時暫停手機推播", "Pause mobile pushes while you are at your computer", "PC の前にいる間はスマホ通知を一時停止", "Bilgisayar başındayken telefon bildirimlerini duraklat",
                            "Tạm dừng thông báo điện thoại khi bạn đang ngồi máy", "컴퓨터 앞에 있을 때 휴대폰 알림을 일시 중지합니다", "Pausar notificações no celular enquanto usa o PC", "Приостанавливать пуши на телефон, пока вы за ПК", "Pausar notificaciones móviles mientras usas el PC",
                            "Mobile Hinweise pausieren, solange du am Computer bist", "Mettre en pause les alertes mobiles au bureau", "Jeda notifikasi ponsel saat Anda di depan komputer", "พักแจ้งเตือนมือถือชั่วคราวขณะใช้งานคอมพิวเตอร์",
                            "Metti in pausa le notifiche mobili mentre sei al computer", "Wstrzymaj powiadomienia na telefonie podczas pracy na komputerze", "إيقاف إشعارات الهاتف مؤقتاً أثناء وجودك أمام الحاسوب",
                            "Призупиняти сповіщення на телефон, поки ви за комп’ютером",
                            "השהיית התראות לנייד בזמן שאתה ליד המחשב",
                            "Jeda pemberitahuan mudah alih semasa anda di hadapan komputer"
                        ),
                        checked = alertPrefs.desktopActiveMute,
                        enabled = !(isDesktopMuteHostUnsupported && !alertPrefs.desktopActiveMute),
                        onCheckedChange = {
                            haptic.light()
                            onToggle("desktop_active_mute", it)
                        }
                    )
                    if (alertPrefs.desktopActiveMute) {
                        HorizontalDivider(
                            color = colors.separator.copy(alpha = 0.35f),
                            thickness = 0.5.dp,
                            modifier = Modifier.padding(start = 16.dp)
                        )
                        Box(modifier = Modifier.fillMaxWidth()) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clickable {
                                        haptic.light()
                                        showDesktopIdleMenu = true
                                    }
                                    .padding(horizontal = 16.dp, vertical = 14.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.SpaceBetween
                            ) {
                                Text(
                                    text = t20(
                                        "离开判定时长", "離開判定時長", "Away After", "離席判定時間", "Uzaklaşma Süresi",
                                        "Thời gian tính rời máy", "자리 비움 기준", "Ausente Após", "Считать отошедшим через", "Ausente tras",
                                        "Abwesend nach", "Absent après", "Dianggap Pergi Setelah", "ถือว่าไม่อยู่หลัง",
                                        "Assente dopo", "Nieobecny po", "اعتباري غائباً بعد",
                                        "Неактивність через", "לא זמין לאחר", "Dianggap Beredar Selepas"
                                    ),
                                    color = colors.textPrimary,
                                    fontSize = 15.sp,
                                    fontWeight = FontWeight.Medium,
                                    modifier = Modifier.weight(1f, fill = false)
                                )
                                Spacer(modifier = Modifier.width(12.dp))
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                                ) {
                                    Text(
                                        text = desktopIdleLabel20(effectiveDesktopIdleSeconds),
                                        color = colors.accentBlue,
                                        fontSize = 14.sp,
                                        fontWeight = FontWeight.Medium,
                                        softWrap = false
                                    )
                                    Icon(
                                        imageVector = Icons.Default.UnfoldMore,
                                        contentDescription = null,
                                        tint = colors.accentBlue,
                                        modifier = Modifier.size(16.dp)
                                    )
                                }
                            }
                            DropdownMenu(
                                expanded = showDesktopIdleMenu,
                                onDismissRequest = { showDesktopIdleMenu = false }
                            ) {
                                desktopIdleOptions.forEach { sec ->
                                    DropdownMenuItem(
                                        text = {
                                            Text(
                                                text = desktopIdleLabel20(sec),
                                                color = if (sec == effectiveDesktopIdleSeconds) colors.accentBlue else colors.textPrimary,
                                                fontWeight = if (sec == effectiveDesktopIdleSeconds) FontWeight.SemiBold else FontWeight.Normal
                                            )
                                        },
                                        onClick = {
                                            showDesktopIdleMenu = false
                                            haptic.light()
                                            onUpdateDesktopIdle(sec)
                                        }
                                    )
                                }
                            }
                        }
                        HorizontalDivider(
                            color = colors.separator.copy(alpha = 0.35f),
                            thickness = 0.5.dp,
                            modifier = Modifier.padding(start = 16.dp)
                        )
                        if (supportsDelayPicker) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clickable {
                                        haptic.light()
                                        onOpenDesktopApprovalStrategy()
                                    }
                                    .padding(horizontal = 16.dp, vertical = 12.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(12.dp)
                            ) {
                                Column(modifier = Modifier.weight(1f)) {
                                    Text(
                                        text = t20(
                                            "在席待审批", "在席待審核", "Approvals While Active", "在席時の承認通知", "Etkin İken Onaylar",
                                            "Phê duyệt khi dùng máy", "자리 있을 때 승인 알림", "Aprovações no Computador", "Одобрения за ПК", "Aprobaciones al estar activo",
                                            "Freigaben am Desktop", "Approbations au bureau", "Persetujuan Saat Aktif", "การอนุมัติขณะอยู่หน้าคอม",
                                            "Approvazioni al desktop", "Zatwierdzenia przy komputerze", "الموافقات أثناء النشاط",
                                            "Схвалення за ПК", "אישורים בזמן פעילות", "Kelulusan Semasa Aktif"
                                        ),
                                        color = colors.textPrimary,
                                        fontSize = 15.sp,
                                        fontWeight = FontWeight.Medium
                                    )
                                    Text(
                                        text = t20(
                                            "仅 Antigravity 在前台时暂缓，切离或锁屏立即提醒",
                                            "僅 Antigravity 在前景時暫緩，切換或鎖定立即提醒",
                                            "Defer only while Antigravity is in front; notify immediately on switch or lock",
                                            "Antigravity が最前面の時のみ一時保留。切替やロック時は即通知",
                                            "Yalnızca Antigravity öndeyken ertele; geçişte veya kilitte hemen bildir",
                                            "Chỉ tạm hoãn khi Antigravity ở nền trước; chuyển cửa sổ hoặc khóa máy sẽ báo ngay",
                                            "Antigravity가 전면에 있을 때만 보류하며 전환·잠금 시 즉시 알림",
                                            "Adia apenas com o Antigravity em primeiro plano; notifica na hora ao alternar ou bloquear",
                                            "Откладывать только пока Antigravity на переднем плане; при переключении или блокировке — сразу",
                                            "Pospone solo con Antigravity en primer plano; avisa al instante al cambiar o bloquear",
                                            "Nur pausieren, wenn Antigravity im Vordergrund ist; bei Wechsel oder Sperre sofort melden",
                                            "Diffère uniquement si Antigravity est au premier plan ; alerte aussitôt sinon",
                                            "Tunda hanya saat Antigravity di depan; beri tahu segera saat beralih atau terkunci",
                                            "ชะลอเฉพาะเมื่อ Antigravity อยู่ด้านหน้า หากสลับหน้าต่างหรือล็อกจอจะแจ้งเตือนทันที",
                                            "Differisci solo se Antigravity è in primo piano; avvisa subito al cambio o blocco",
                                            "Odraczaj tylko, gdy Antigravity jest na pierwszym planie; powiadom od razu po zmianie lub blokadzie",
                                            "يؤجّل التنبيه فقط أثناء وجود Antigravity في المقدّمة ويُشعر فوراً عند التبديل أو القفل",
                                            "Відкладати лише поки Antigravity на передньому плані; при зміні вікна чи блокуванні — одразу",
                                            "משהה רק כש-Antigravity בחזית; מתריע מיידית במעבר חלון או נעילה",
                                            "Tangguhkan hanya semasa Antigravity di hadapan; beritahu segera apabila bertukar tetingkap atau dikunci"
                                        ),
                                        color = colors.textSecondary,
                                        fontSize = 12.sp,
                                        lineHeight = 16.sp
                                    )
                                }
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                                ) {
                                    Text(
                                        text = currentApprovalSummary,
                                        color = colors.textSecondary,
                                        fontSize = 14.sp,
                                        softWrap = false
                                    )
                                    Icon(
                                        imageVector = Icons.AutoMirrored.Filled.NavigateNext,
                                        contentDescription = null,
                                        tint = colors.textMuted,
                                        modifier = Modifier.size(18.dp)
                                    )
                                }
                            }
                        } else {
                            CompactSubpageToggleRow(
                                title = t20(
                                    "待审批也一起静默", "待審核也一起靜音", "Also Mute Approvals", "承認通知もミュート", "Onayları da Sessize Al",
                                    "Tắt tiếng cả phê duyệt", "승인 알림도 함께 음소거", "Silenciar Aprovações Também", "Заглушать и одобрения", "Silenciar también aprobaciones",
                                    "Freigaben ebenfalls stumm", "Couper aussi les approbations", "Senyapkan Persetujuan Juga", "ปิดเสียงคำขออนุมัติด้วย",
                                    "Silenzia anche le approvazioni", "Wycisz także zatwierdzenia", "كتم الموافقات أيضاً",
                                    "Також вимикати схвалення", "השתקת אישורים גם כן", "Redam Kelulusan Juga"
                                ),
                                subtitle = t20(
                                    "开启后全部静默；关闭则仍会推送待审批提醒",
                                    "開啟後全部靜音；關閉則仍會推播待審核提醒",
                                    "Mute all pushes when on; keep approval alerts when off",
                                    "オンで全通知を停止、オフなら承認通知のみ継続",
                                    "Açıkken tümünü sessize alır; kapalıyken onay uyarıları sürer",
                                    "Bật để tắt tất cả; tắt thì vẫn báo yêu cầu phê duyệt",
                                    "켜면 모두 음소거되며 끄면 승인 알림은 계속 울립니다",
                                    "Silencia tudo quando ligado; mantém alertas de aprovação quando desligado",
                                    "Если включено — тишина для всего; если выключено — одобрения приходят",
                                    "Silencia todo al activarlo; desactivado mantiene avisos de aprobación",
                                    "Alle Hinweise stumm wenn aktiv; sonst bleiben Freigabe-Hinweise an",
                                    "Coupe tout si activé ; conserve les approbations si désactivé",
                                    "Senyapkan semua saat aktif; tetap kirim peringatan persetujuan saat mati",
                                    "เปิดเพื่อปิดเสียงทั้งหมด ปิดเพื่อรับแจ้งเตือนคำขออนุมัติตามปกติ",
                                    "Silenzia tutto se attivo; mantiene gli avvisi di approvazione se spento",
                                    "Wycisza wszystko po włączeniu; zachowuje alerty zatwierdzeń po wyłączeniu",
                                    "يكتم جميع الإشعارات عند التفعيل ويُبقي تنبيهات الموافقات عند الإيقاف",
                                    "Коли увімкнено — тиша для всього; коли вимкнено — схвалення надходять",
                                    "משתיק הכול כשפעיל; שומר על התראות אישורים כשכבוי",
                                    "Redam semua pemberitahuan apabila aktif; kekalkan amaran kelulusan apabila dinyahaktifkan"
                                ),
                                checked = alertPrefs.desktopActiveMuteApprovals,
                                enabled = true,
                                onCheckedChange = {
                                    haptic.light()
                                    onToggle("desktop_active_mute_approvals", it)
                                }
                            )
                        }
                    }
                }
            }
        }

        ExternalPushChannelsEntrySection(
            channels = pushChannels,
            isSupported = pushChannelsSupported,
            loadedOnce = pushChannelsLoadedOnce,
            onClick = onOpenExternalPushChannels
        )
    }
}

@Composable
private fun DesktopApprovalStrategySubpageContent(
    alertPrefs: ApiClient.AlertPreferencesPayload,
    syncError: String?,
    onSelectStrategy: (muteApprovals: Boolean, delaySeconds: Int?) -> Unit
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    data class StrategyOption(
        val muteApprovals: Boolean,
        val delaySeconds: Int?,
        val title: String,
        val subtitle: String,
        val isRecommended: Boolean = false
    )
    val presetDelays = listOf(15, 30, 60, 120, 300)
    val options = buildList {
        add(
            StrategyOption(
                muteApprovals = false,
                delaySeconds = null,
                title = t20Alerts(
                    "立即提醒", "立即提醒", "Notify Immediately", "すぐに通知", "Hemen Bildir",
                    "Báo ngay", "즉시 알림", "Notificar Agora", "Сразу", "Al instante",
                    "Sofort melden", "Alerter aussitôt", "Beri Tahu Segera", "แจ้งเตือนทันที",
                    "Avvisa subito", "Powiadom od razu", "إشعار فوري",
                    "Одразу", "התראה מיידית", "Beritahu Serta-merta"
                ),
                subtitle = t20Alerts(
                    "在电脑前也照常实时推送审批与提问，零延迟",
                    "在電腦前也照常即時推送審核與提問，零延遲",
                    "Always push approvals and agent questions right away, even at your desk",
                    "PC作業中でも承認リクエストと質問を遅延なく即時通知します",
                    "Bilgisayar başındayken bile onay ve soruları anında gönderir",
                    "Luôn đẩy ngay phê duyệt và câu hỏi từ Agent dù đang ngồi máy",
                    "컴퓨터 앞에 있어도 승인 요청과 질문을 지연 없이 즉시 보냅니다",
                    "Envia aprovações e perguntas na hora mesmo com você no computador",
                    "Всегда отправлять одобрения и вопросы сразу, даже если вы за ПК",
                    "Envía aprobaciones y preguntas al instante incluso frente al ordenador",
                    "Freigaben und Fragen auch am Desktop sofort senden",
                    "Envoie toujours les approbations et questions immédiatement, même au bureau",
                    "Selalu kirim persetujuan dan pertanyaan seketika meski di depan komputer",
                    "ส่งคำขออนุมัติและคำถามทันทีแม้กำลังใช้งานคอมพิวเตอร์อยู่",
                    "Invia sempre subito approvazioni e domande, anche alla scrivania",
                    "Zawsze wysyłaj zatwierdzenia i pytania od razu, nawet przy komputerze",
                    "إرسال الموافقات وأسئلة الوكيل فوراً دائماً حتى أثناء وجودك أمام الحاسوب",
                    "Завжди надсилати схвалення й питання одразу, навіть якщо ви за комп’ютером",
                    "שליחה מיידית תמיד של אישורים ושאלות סוכן, גם כשאתה ליד המחשב",
                    "Sentiasa hantar kelulusan dan soalan ejen serta-merta walaupun anda di hadapan komputer"
                )
            )
        )
        add(
            StrategyOption(
                muteApprovals = true,
                delaySeconds = 15,
                title = desktopApprovalDelaySummary20(15),
                subtitle = t20Alerts(
                    "适合盯着屏幕快速确认，15 秒未点即通知手机",
                    "適合盯著螢幕快速確認，15 秒未點即通知手機",
                    "Best for quick clicks while watching the screen; notifies mobile after 15s",
                    "画面を見ながら素早く承認する方向け。15秒未対応でスマホへ通知",
                    "Ekrana bakarken hızlı onay için ideal; 15 sn işlem yoksa telefona bildirir",
                    "Phù hợp thao tác nhanh trên màn hình; quá 15 giây chưa bấm sẽ báo điện thoại",
                    "화면을 보며 빠르게 승인할 때 적합하며 15초 미응답 시 휴대폰에 알립니다",
                    "Ideal para aprovações rápidas; avisa no celular se não responder em 15 s",
                    "Для быстрого подтверждения на экране; если не нажать за 15 с — придёт на телефон",
                    "Ideal para aprobar rápido en pantalla; avisa al móvil tras 15 s sin respuesta",
                    "Ideal für schnelles Bestätigen; meldet sich nach 15 Sek. am Handy",
                    "Idéal pour valider vite à l'écran ; alerte sur mobile après 15 s",
                    "Cocok untuk konfirmasi cepat di layar; notifikasi ke ponsel setelah 15 dtk",
                    "เหมาะกับการกดยืนยันเร็วบนหน้าจอ หากไม่กดภายใน 15 วินาทีจะแจ้งเตือนที่มือถือ",
                    "Ideale per conferme rapide a schermo; avvisa sul telefono dopo 15 s",
                    "Idealne do szybkiego zatwierdzania na ekranie; powiadamia telefon po 15 s",
                    "مثالي للتأكيد السريع أمام الشاشة؛ يُشعر الهاتف بعد 15 ثانية دون استجابة",
                    "Для швидкого підтвердження на екрані; якщо не натиснути за 15 с — прийде на телефон",
                    "מתאים לאישור מהיר מול המסך; מתריע לנייד לאחר 15 שניות ללא תגובה",
                    "Sesuai untuk pengesahan pantas di skrin; beritahu telefon selepas 15 saat"
                )
            )
        )
        add(
            StrategyOption(
                muteApprovals = true,
                delaySeconds = 30,
                title = desktopApprovalDelaySummary20(30),
                subtitle = t20Alerts(
                    "足够读完命令并点击允许，漏看半分钟内兜底提醒",
                    "足夠讀完指令並點擊允許，漏看半分鐘內兜底提醒",
                    "Enough time to review and approve on desktop; catches missed prompts within 30s",
                    "コマンド確認に十分な猶予を保ちつつ、見落としは30秒以内に通知",
                    "Komutu okuyup onaylamaya yeter; gözden kaçarsa 30 sn içinde telefona düşer",
                    "Đủ thời gian xem lệnh và bấm cho phép; nếu bỏ lỡ sẽ nhắc trong 30 giây",
                    "명령을 읽고 승인하기 충분하며 놓쳐도 30초 안에 휴대폰으로 알려줍니다",
                    "Tempo ideal para revisar e aprovar; alerta em 30 s se passar despercebido",
                    "Хватит времени прочитать команду; если пропустили — придёт через 30 с",
                    "Tiempo suficiente para revisar y aprobar; avisa en 30 s si se te pasa",
                    "Genug Zeit zum Prüfen und Freigeben; meldet übersehene Anfragen nach 30 Sek.",
                    "Laisse le temps de lire et valider ; rattrape les oublis sous 30 s",
                    "Cukup untuk membaca perintah dan menyetujui; pengingat cadangan dalam 30 dtk",
                    "มีเวลาพออ่านคำสั่งและกดอนุญาต หากพลาดจะแจ้งเตือนสำรองภายใน 30 วินาที",
                    "Tempo sufficiente per leggere e approvare; recupera gli avvisi persi in 30 s",
                    "Wystarczająco czasu na przeczytanie i akceptację; przypomni na telefonie po 30 s",
                    "وقت كافٍ للمراجعة والموافقة على الحاسوب مع تذكير احتياطي خلال 30 ثانية",
                    "Достатньо часу прочитати й схвалити команду; якщо пропустили — нагадає через 30 с",
                    "מספיק זמן לקרוא ולאשר במחשב; מתריע בתוך 30 שניות אם פספסת",
                    "Masa yang cukup untuk menyemak dan meluluskan di desktop; menangkap yang terlepas dalam 30 saat"
                ),
                isRecommended = true
            )
        )
        add(
            StrategyOption(
                muteApprovals = true,
                delaySeconds = 60,
                title = desktopApprovalDelaySummary20(60),
                subtitle = t20Alerts(
                    "适合细看代码改动或审阅长命令后再审批",
                    "適合細看程式碼改動或審閱長指令後再審核",
                    "Great if you prefer carefully reviewing diffs or long commands before approving",
                    "コード差分や長いコマンドをじっくり確認してから承認したい方向け",
                    "Kod farklarını veya uzun komutları dikkatle inceleyip onaylamak için ideal",
                    "Phù hợp khi cần xem kỹ thay đổi mã hoặc lệnh dài trước khi duyệt",
                    "코드 변경이나 긴 명령을 꼼꼼히 검토한 뒤 승인할 때 적합합니다",
                    "Bom para revisar diffs ou comandos longos com calma antes de aprovar",
                    "Подходит, если вы внимательно проверяете diff и длинные команды",
                    "Ideal si revisas diffs o comandos largos con calma antes de aprobar",
                    "Gut zum sorgfältigen Prüfen von Diffs oder langen Befehlen vor der Freigabe",
                    "Adapté si vous examinez attentivement les diffs ou commandes longues",
                    "Cocok bila suka meninjau perubahan kode atau perintah panjang sebelum menyetujui",
                    "เหมาะกับการตรวจดูโค้ดที่แก้หรือคำสั่งยาวๆ อย่างละเอียดก่อนอนุมัติ",
                    "Ottimo se preferisci rivedere con calma Diff o comandi lunghi prima di approvare",
                    "Świetne, gdy wolisz dokładnie sprawdzić Diff lub długie polecenia przed zatwierdzeniem",
                    "مناسب لمراجعة Diff أو الأوامر الطويلة بعناية قبل الموافقة",
                    "Зручно, якщо ви уважно перевіряєте diff або довгі команди перед схваленням",
                    "מצוין אם אתה מעדיף לבדוק בזהירות diff או פקודות ארוכות לפני אישור",
                    "Sesuai jika anda lebih suka menyemak diff atau perintah panjang dengan teliti sebelum meluluskan"
                )
            )
        )
        add(
            StrategyOption(
                muteApprovals = true,
                delaySeconds = 120,
                title = desktopApprovalDelaySummary20(120),
                subtitle = t20Alerts(
                    "允许短暂切去查资料，减少短时中断",
                    "允許短暫切換查資料，減少短時中斷",
                    "Reduces short interruptions while still catching unhandled prompts in 2 minutes",
                    "一時的な調査などでの細かい通知を抑え、2分未対応で通知します",
                    "Kısa kesintileri azaltır, 2 dakika içinde yanıtlanmazsa bildirir",
                    "Giảm gián đoạn ngắn, sau 2 phút chưa xử lý sẽ tự động nhắc",
                    "짧은 방해를 줄이고 2분간 미처리 시 휴대폰으로 알려줍니다",
                    "Reduz interrupções curtas e avisa após 2 minutos sem ação",
                    "Меньше лишних отвлечений; напомнит на телефон через 2 минуты",
                    "Reduce interrupciones breves y avisa tras 2 minutos sin respuesta",
                    "Weniger kurze Unterbrechungen; erinnert nach 2 Min. ohne Reaktion",
                    "Limite les interruptions brèves et relance après 2 minutes sans action",
                    "Kurangi gangguan singkat, tetap ingatkan setelah 2 menit belum ditangani",
                    "ลดการรบกวนช่วงสั้นๆ และแจ้งเตือนหากยังไม่จัดการภายใน 2 นาที",
                    "Riduce le brevi interruzioni e avvisa dopo 2 minuti senza risposta",
                    "Ogranicza krótkie rozproszenia i przypomina po 2 minutach bez reakcji",
                    "يقلّل المقاطعات القصيرة ويُنبّهك خلال دقيقتين إذا لم تُعالَج الطلبات",
                    "Менше зайвих відволікань; нагадає на телефон через 2 хвилини без відповіді",
                    "מפחית הפרעות קצרות ועדיין מתריע בתוך 2 דקות אם לא טופל",
                    "Mengurangkan gangguan singkat sambil tetap memberi peringatan dalam 2 minit jika belum diurus"
                )
            )
        )
        add(
            StrategyOption(
                muteApprovals = true,
                delaySeconds = 300,
                title = desktopApprovalDelaySummary20(300),
                subtitle = t20Alerts(
                    "深度专注模式，仅在长时间未处理时兜底提醒",
                    "深度專注模式，僅在長時間未處理時兜底提醒",
                    "Deep-focus mode; falls back to mobile only if left pending for 5 minutes",
                    "集中作業向け。5分間未対応のまま放置された場合のみ通知します",
                    "Derin odak modu; yalnızca 5 dakika boyunca beklemede kalırsa bildirir",
                    "Chế độ tập trung sâu, chỉ nhắc dự phòng khi chờ quá 5 phút",
                    "깊은 집중 모드로 5분 이상 미처리된 경우에만 휴대폰으로 알립니다",
                    "Modo foco profundo; só avisa no celular após 5 minutos pendente",
                    "Режим глубокого фокуса; пришлёт на телефон только через 5 минут ожидания",
                    "Modo concentración profunda; solo avisa al móvil tras 5 minutos pendiente",
                    "Fokusmodus; sendet erst nach 5 Min. ohne Bearbeitung ans Handy",
                    "Mode concentration : relance sur mobile uniquement après 5 min d'attente",
                    "Mode fokus penuh; kirim pengingat cadangan hanya jika tertunda 5 menit",
                    "โหมดโฟกัสขั้นสุด แจ้งเตือนสำรองเฉพาะเมื่อค้างไว้นานถึง 5 นาที",
                    "Modalità concentrazione profonda: avvisa sul telefono solo dopo 5 minuti di attesa",
                    "Tryb głębokiego skupienia: powiadamia telefon dopiero po 5 minutach oczekiwania",
                    "وضع التركيز العميق؛ يُشعر الهاتف فقط إذا بقي الطلب معلّقاً لمدة 5 دقائق",
                    "Режим глибокого фокусу; надішле на телефон лише через 5 хвилин очікування",
                    "מצב ריכוז עמוק; שולח לנייד רק אם ממתין 5 דקות",
                    "Mod fokus mendalam; menghantar peringatan ke telefon hanya jika tertangguh selama 5 minit"
                )
            )
        )
        if (alertPrefs.desktopActiveMuteApprovals &&
            alertPrefs.desktopApprovalDelaySeconds > 0 &&
            !presetDelays.contains(alertPrefs.desktopApprovalDelaySeconds)
        ) {
            add(
                StrategyOption(
                    muteApprovals = true,
                    delaySeconds = alertPrefs.desktopApprovalDelaySeconds,
                    title = desktopApprovalDelaySummary20(alertPrefs.desktopApprovalDelaySeconds),
                    subtitle = t20Alerts(
                        "来自宿主机自定义配置的延时补推间隔",
                        "來自宿主機自訂設定的延時補推間隔",
                        "Custom delayed fallback interval configured on the host gateway",
                        "ホストゲートウェイでカスタム設定された遅延再送間隔",
                        "Ana ağ geçidinde yapılandırılmış özel gecikmeli bildirim aralığı",
                        "Khoảng trễ gửi bù tùy chỉnh từ cấu hình máy chủ Gateway",
                        "호스트 게이트웨이에 사용자 지정된 지연 재알림 간격",
                        "Intervalo personalizado configurado no gateway do computador",
                        "Пользовательская задержка досылки из настроек шлюза",
                        "Intervalo personalizado configurado en el gateway del equipo",
                        "Benutzerdefinierte Verzögerung aus der Gateway-Konfiguration",
                        "Délai personnalisé configuré sur le gateway hôte",
                        "Jeda susulan kustom dari konfigurasi gateway host",
                        "ระยะเวลารอแจ้งเตือนซ้ำแบบกำหนดเองจากเกตเวย์โฮสต์",
                        "Intervallo ritardato personalizzato configurato sul gateway host",
                        "Własny czas opóźnienia skonfigurowany w bramce hosta",
                        "فاصل إشعار احتياطي مخصّص مُعدّ على البوابة المضيفة",
                        "Власна затримка надсилання з налаштувань шлюзу хоста",
                        "מרווח השהיה מותאם אישית שהוגדר ב-Gateway המארח",
                        "Selang masa tertunda tersuai yang dikonfigurasikan pada get laluan hos"
                    )
                )
            )
        }
        add(
            StrategyOption(
                muteApprovals = true,
                delaySeconds = 0,
                title = t20Alerts(
                    "始终静默（不补推）", "始終靜音（不補推）", "Always Mute (No Fallback)", "常にミュート（再送なし）", "Her Zaman Sessiz (Yedek Yok)",
                    "Luôn im lặng (Không gửi bù)", "항상 음소거 (지연 재전송 안 함)", "Sempre Silenciar (Sem Reenvio)", "Всегда тихо (без досылки)", "Siempre silenciar (sin reenvío)",
                    "Immer stumm (kein Nachsenden)", "Toujours muet (sans relance)", "Selalu Senyapkan (Tanpa Susulan)", "ปิดเสียงเสมอ (ไม่แจ้งเตือนซ้ำ)",
                    "Sempre silenzioso (senza ritardo)", "Zawsze wycisz (bez dosłania)", "كتم دائماً (دون إشعار احتياطي)",
                    "Завжди тихо (без досилання)", "השתקה תמידית (ללא גיבוי)", "Sentiasa Redam (Tiada Sandaran)"
                ),
                subtitle = t20Alerts(
                    "在席期间不补推审批，仅锁屏或离席后恢复提醒",
                    "在席期間不補推審核，僅鎖定或離席後恢復提醒",
                    "Never fall back to mobile while active; resumes only after locking or stepping away",
                    "在席中は承認通知を再送せず、ロックまたは離席後に通知を再開します",
                    "Masa başındayken yedek bildirim göndermez; kilitlenince veya ayrılınca açılır",
                    "Không gửi bù phê duyệt khi đang ngồi máy; chỉ bật lại khi khóa hoặc rời máy",
                    "자리 있을 때 지연 재알림을 보내지 않으며 잠금·자리 비움 후에만 재개합니다",
                    "Não reenvia aprovações enquanto ativo; retoma apenas ao bloquear ou se ausentar",
                    "Не досылать одобрения пока вы за ПК; возобновляется после блокировки или ухода",
                    "No reenvía aprobaciones mientras estás activo; se reanuda al bloquear o ausentarte",
                    "Kein Nachsenden am Desktop; erst nach Sperren oder Abwesenheit wieder aktiv",
                    "Aucune relance au bureau ; reprend uniquement au verrouillage ou en absence",
                    "Tanpa notifikasi susulan saat aktif; aktif kembali saat terkunci atau ditinggal",
                    "ไม่ส่งแจ้งเตือนซ้ำขณะใช้งานคอม จะกลับมาแจ้งเตือนเมื่อล็อกจอหรือไม่อยู่หน้าเครื่อง",
                    "Non invia notifiche mobili mentre sei attivo; riprende solo al blocco o in assenza",
                    "Nie dosyła powiadomień na telefon podczas pracy; wznawia dopiero po blokadzie lub odejściu",
                    "لا يرسل إشعاراً احتياطياً للهاتف أثناء النشاط، ويستأنف فقط بعد القفل أو المغادرة",
                    "Не надсилати на телефон під час роботи; відновлюється лише після блокування або відсутності",
                    "ללא גיבוי לנייד בזמן פעילות; מתחדש רק לאחר נעילה או התרחקות",
                    "Tiada penghantaran sandaran ke telefon semasa aktif; bersambung semula hanya selepas dikunci atau anda beredar"
                )
            )
        )
    }

    val recommendedLabel = t20Alerts(
        "推荐", "推薦", "Recommended", "推奨", "Önerilen",
        "Khuyên dùng", "권장", "Recomendado", "Рек.", "Rec.",
        "Empfohlen", "Recommandé", "Disarankan", "แนะนำ",
        "Consigliato", "Zalecane", "موصى به",
        "Рек.", "מומלץ", "Disyorkan"
    )

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 16.dp, vertical = 14.dp)
            .navigationBarsPadding(),
        verticalArrangement = Arrangement.spacedBy(20.dp)
    ) {
        SettingsSection(
            title = t20Alerts(
                "延时补推间隔", "延時補推間隔", "Delayed Fallback Interval", "遅延再送の間隔", "Gecikmeli Bildirim Aralığı",
                "Khoảng trễ gửi bù", "지연 재알림 간격", "Intervalo de Reenvio", "Задержка досылки", "Intervalo de reenvío",
                "Verzögerung zum Nachsenden", "Délai avant relance", "Jeda Notifikasi Susulan", "ระยะเวลารอแจ้งเตือนซ้ำ",
                "Intervallo di notifica ritardata", "Opóźnienie powiadomienia zapasowego", "مهلة الإشعار الاحتياطي المؤجّل",
                "Затримка повторного сповіщення", "מרווח התראת גיבוי מושהית", "Selang Pemberitahuan Sandaran Tertunda"
            ),
            footer = syncError ?: t20Alerts(
                "仅在 Antigravity 位于桌面最前台时暂缓推送；若在电脑端完成审批则静默取消，若切离窗口、锁屏或离开电脑则立即补推，绝不漏批。",
                "僅在 Antigravity 位於桌面最前景時暫緩推送；若在電腦端完成審核則靜默取消，若切換視窗、鎖定或離開電腦則立即補推，絕不漏審。",
                "Defers only while Antigravity is the frontmost desktop window. Approving on desktop cancels silently; switching windows, locking, or stepping away pushes immediately.",
                "Antigravity が最前面ウィンドウにある間のみ保留します。PC側で処理すると静かにキャンセルされ、別アプリへの切替・ロック・離席時は即座にスマホへ通知されます。",
                "Yalnızca Antigravity en öndeyken erteler. Bilgisayarda onaylanırsa sessizce iptal edilir; pencere değiştirir, kilitler veya ayrılırsanız hemen bildirilir.",
                "Chỉ tạm hoãn khi Antigravity ở cửa sổ trên cùng. Xử lý trên máy tính sẽ tự hủy im lặng; chuyển cửa sổ, khóa hoặc rời máy sẽ gửi bù ngay.",
                "Antigravity가 최상단 창일 때만 보류합니다. PC에서 처리하면 조용히 취소되며 창 전환·잠금·자리 비움 시 즉시 휴대폰으로 보냅니다.",
                "Adia apenas com o Antigravity em primeiro plano. Aprovar no PC cancela em silêncio; trocar de janela, bloquear ou sair envia na hora.",
                "Откладывает только пока Antigravity активен на переднем плане. Одобрение на ПК тихо отменяет отправку; переключение окна, блокировка или уход сразу шлют уведомление.",
                "Pospone solo mientras Antigravity está en primer plano. Aprobar en el equipo cancela en silencio; cambiar de ventana, bloquear o ausentarte notifica al instante.",
                "Pausiert nur, solange Antigravity im Vordergrund ist. Freigabe am Desktop bricht still ab; Fensterwechsel, Sperren oder Abwesenheit senden sofort.",
                "Diffère uniquement tant qu'Antigravity est au premier plan. Valider sur l'ordinateur annule en silence ; changer de fenêtre, verrouiller ou partir alerte aussitôt.",
                "Hanya menunda saat Antigravity di jendela terdepan. Persetujuan di komputer otomatis membatalkan; pindah jendela, kunci layar, atau pergi akan mengirim segera.",
                "ชะลอเฉพาะเมื่อหน้าต่าง Antigravity อยู่ด้านหน้าสุด หากอนุมัติบนคอมจะยกเลิกเงียบๆ และจะแจ้งเตือนมือถือทันทีเมื่อสลับหน้าต่าง ล็อกจอ หรือลุกออกจากเครื่อง",
                "Sospende solo mentre Antigravity è la finestra desktop in primo piano. L'approvazione sul desktop annulla silenziosamente; cambiare finestra, bloccare o allontanarsi invia subito.",
                "Odracza tylko, gdy Antigravity jest aktywnym oknem na komputerze. Zatwierdzenie na komputerze anuluje po cichu; zmiana okna, blokada lub odejście wysyła powiadomienie natychmiast.",
                "يؤجّل التنبيه فقط أثناء كون Antigravity النافذة الأمامية. الموافقة على الحاسوب تلغي الإشعار بصمت؛ وتبديل النافذة أو القفل أو المغادرة يرسله فوراً.",
                "Відкладає лише поки Antigravity є активним вікном на комп’ютері. Схвалення на ПК тихо скасовує надсилання; зміна вікна, блокування чи відсутність одразу надсилають сповіщення.",
                "משהה רק כש-Antigravity הוא החלון הקדמי במחשב. אישור במחשב מבטל בשקט; מעבר חלון, נעילה או התרחקות שולחים התראה מיידית.",
                "Menangguhkan hanya semasa Antigravity ialah tetingkap desktop paling hadapan. Meluluskan di desktop membatalkan secara senyap; bertukar tetingkap, mengunci atau beredar akan menghantar pemberitahuan serta-merta."
            )
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                options.forEachIndexed { idx, opt ->
                    val selected = if (!opt.muteApprovals) {
                        !alertPrefs.desktopActiveMuteApprovals
                    } else {
                        alertPrefs.desktopActiveMuteApprovals &&
                            opt.delaySeconds != null &&
                            alertPrefs.desktopApprovalDelaySeconds == opt.delaySeconds
                    }
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable {
                                haptic.light()
                                onSelectStrategy(opt.muteApprovals, opt.delaySeconds)
                            }
                            .padding(horizontal = 16.dp, vertical = 12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(12.dp)
                    ) {
                        Column(modifier = Modifier.weight(1f)) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp)
                            ) {
                                Text(
                                    text = opt.title,
                                    color = colors.textPrimary,
                                    fontSize = 15.sp,
                                    fontWeight = FontWeight.Medium
                                )
                                if (opt.isRecommended) {
                                    Box(
                                        modifier = Modifier
                                            .clip(RoundedCornerShape(999.dp))
                                            .background(colors.accentBlue.copy(alpha = 0.14f))
                                            .padding(horizontal = 6.dp, vertical = 2.dp)
                                    ) {
                                        Text(
                                            text = recommendedLabel,
                                            color = colors.accentBlue,
                                            fontSize = 11.sp,
                                            fontWeight = FontWeight.Medium
                                        )
                                    }
                                }
                            }
                            Text(
                                text = opt.subtitle,
                                color = colors.textSecondary,
                                fontSize = 12.sp,
                                lineHeight = 16.sp
                            )
                        }
                        if (selected) {
                            Icon(
                                imageVector = Icons.Default.Check,
                                contentDescription = null,
                                tint = colors.accentBlue,
                                modifier = Modifier.size(18.dp)
                            )
                        }
                    }
                    if (idx < options.lastIndex) {
                        HorizontalDivider(
                            color = colors.separator.copy(alpha = 0.35f),
                            thickness = 0.5.dp,
                            modifier = Modifier.padding(start = 16.dp)
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun HomeListSubpageContent(prefs: PreferencesManager) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val groupConversationsByWorkspace by prefs.groupConversationsByWorkspaceFlow.collectAsState()
    val showHomeStatusFilterBar by prefs.showHomeStatusFilterBarFlow.collectAsState()
    val showConversationBranchBadge by prefs.showConversationBranchBadgeFlow.collectAsState()
    val weeklyPaceCursor by prefs.weeklyPaceCursorFlow.collectAsState()
    val showActiveHostAsHomeTitle by prefs.showActiveHostAsHomeTitleFlow.collectAsState()
    val isDemoMode by prefs.isDemoModeFlow.collectAsState()
    val gwStore = remember { com.antigravity.mobile.data.service.GatewayProfileStore.sharedOrNull() }
    val emptyProfiles = remember { kotlinx.coroutines.flow.MutableStateFlow<List<com.antigravity.mobile.data.model.GatewayProfile>>(emptyList()) }
    val gwProfiles by (gwStore?.profilesFlow ?: emptyProfiles).collectAsState()
    val isMultiHost = prefs.isPaired() && !isDemoMode && gwProfiles.size > 1

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 16.dp, vertical = 14.dp)
            .navigationBarsPadding(),
        verticalArrangement = Arrangement.spacedBy(20.dp)
    ) {
        SettingsSection(title = "标题与配额".loc) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                if (isMultiHost) {
                    CompactSubpageToggleRow(
                        title = "首页大标题显示当前主机名".loc,
                        subtitle = "开启后，首页顶部大标题将直接显示当前活跃主机名称；仅保留 1 台主机时自动恢复为 Multigravity。".loc,
                        checked = showActiveHostAsHomeTitle,
                        enabled = true,
                        onCheckedChange = {
                            haptic.light()
                            prefs.showActiveHostAsHomeTitle = it
                        }
                    )
                    HorizontalDivider(
                        color = colors.separator.copy(alpha = 0.35f),
                        thickness = 0.5.dp,
                        modifier = Modifier.padding(start = 16.dp)
                    )
                }
                CompactSubpageToggleRow(
                    title = "配额条匀速刻度针".loc,
                    subtitle = "在首页与配额条上显示时间均速基准刻度针".loc,
                    checked = weeklyPaceCursor,
                    enabled = true,
                    onCheckedChange = {
                        haptic.light()
                        prefs.weeklyPaceCursorEnabled = it
                    }
                )
            }
        }

        SettingsSection(
            title = "列表展示".loc,
            footer = "在首页长按配额条，也可快速开关「列表分组」「状态筛选」与「分支标签」。".loc
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                CompactSubpageToggleRow(
                    title = "列表分组".loc,
                    subtitle = "按工作区折叠分组，启用顶部工具胶囊、左侧工作区抽屉与长按拖动排序".loc,
                    checked = groupConversationsByWorkspace,
                    enabled = true,
                    onCheckedChange = {
                        haptic.light()
                        prefs.groupConversationsByWorkspace = it
                    }
                )
                HorizontalDivider(
                    color = colors.separator.copy(alpha = 0.35f),
                    thickness = 0.5.dp,
                    modifier = Modifier.padding(start = 16.dp)
                )
                CompactSubpageToggleRow(
                    title = "状态筛选".loc,
                    subtitle = "在首页顶部显示全部、运行中、待处理、异常与已完成 5 标签筛选胶囊".loc,
                    checked = showHomeStatusFilterBar,
                    enabled = true,
                    onCheckedChange = {
                        haptic.light()
                        prefs.showHomeStatusFilterBar = it
                    }
                )
                HorizontalDivider(
                    color = colors.separator.copy(alpha = 0.35f),
                    thickness = 0.5.dp,
                    modifier = Modifier.padding(start = 16.dp)
                )
                CompactSubpageToggleRow(
                    title = "分支标签".loc,
                    subtitle = "在首页会话卡片上显示当前所属分支（如 main）".loc,
                    checked = showConversationBranchBadge,
                    enabled = true,
                    onCheckedChange = {
                        haptic.light()
                        prefs.showConversationBranchBadge = it
                    }
                )
            }
        }

        Spacer(modifier = Modifier.height(16.dp))
    }
}

@Composable
private fun ChatInterfaceSubpageContent(prefs: PreferencesManager) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val taskAssistMode by prefs.taskAssistModeFlow.collectAsState()
    val showToolDetails by prefs.showToolDetailsFlow.collectAsState()
    val showAlwaysContextMeter by prefs.showAlwaysContextMeterFlow.collectAsState()
    val newChatLaunchpadEnabled by prefs.newChatLaunchpadEnabledFlow.collectAsState()
    val pickerQuotaEnabled by prefs.modelPickerQuotaEnabledFlow.collectAsState()
    val weekly by com.antigravity.mobile.data.service.ModelPickerQuotaCache.weekly.collectAsState()

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 16.dp, vertical = 14.dp)
            .navigationBarsPadding(),
        verticalArrangement = Arrangement.spacedBy(20.dp)
    ) {
        SettingsSection(
            title = "任务辅助".loc,
            footer = when (taskAssistMode) {
                com.antigravity.mobile.data.service.TaskAssistMode.TOP_BAR ->
                    "将运行中任务与子代理状态融入顶栏右上角概览徽标，正文零遮挡，点击展开概览浮层。".loc
                com.antigravity.mobile.data.service.TaskAssistMode.FLOATING_PILL ->
                    "在聊天正文右上角悬浮显示运行状态胶囊，点击展开概览浮层，释放底部阅读空间。".loc
                com.antigravity.mobile.data.service.TaskAssistMode.BOTTOM_BAR ->
                    "在输入框上方完整展示运行中的任务与子代理卡片，方便随时查看与终止。".loc
            }
        ) {
            com.antigravity.mobile.ui.theme.ProvideCappedFontScale(1.2f) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(12.dp))
                        .background(colors.surface)
                        .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                        .padding(5.dp),
                    horizontalArrangement = Arrangement.spacedBy(5.dp)
                ) {
                    listOf(
                        com.antigravity.mobile.data.service.TaskAssistMode.TOP_BAR to "顶栏徽标".loc,
                        com.antigravity.mobile.data.service.TaskAssistMode.FLOATING_PILL to "悬浮胶囊".loc,
                        com.antigravity.mobile.data.service.TaskAssistMode.BOTTOM_BAR to "底部任务栏".loc
                    ).forEach { (mode, label) ->
                        val selected = taskAssistMode == mode
                        Box(
                            modifier = Modifier
                                .weight(1f)
                                .clip(RoundedCornerShape(9.dp))
                                .background(if (selected) colors.accentIndigo.copy(alpha = 0.16f) else Color.Transparent)
                                .border(
                                    width = if (selected) 1.dp else 0.dp,
                                    color = if (selected) colors.accentIndigo.copy(alpha = 0.55f) else Color.Transparent,
                                    shape = RoundedCornerShape(9.dp)
                                )
                                .clickable {
                                    if (!selected) {
                                        haptic.light()
                                        prefs.taskAssistMode = mode
                                    }
                                }
                                .padding(horizontal = 6.dp, vertical = 9.dp),
                            contentAlignment = Alignment.Center
                        ) {
                            Text(
                                text = label,
                                color = if (selected) colors.accentIndigo else colors.textSecondary,
                                fontSize = 12.5.sp,
                                fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    }
                }
            }
        }

        SettingsSection(title = "消息与顶栏".loc) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                CompactSubpageToggleRow(
                    title = "工具执行详情".loc,
                    subtitle = "展开检索与命令步骤；关闭后收起为单行摘要".loc,
                    checked = showToolDetails,
                    enabled = true,
                    onCheckedChange = {
                        haptic.light()
                        prefs.showToolDetails = it
                    }
                )
                HorizontalDivider(
                    color = colors.separator.copy(alpha = 0.35f),
                    thickness = 0.5.dp,
                    modifier = Modifier.padding(start = 16.dp)
                )
                CompactSubpageToggleRow(
                    title = "常驻上下文胶囊".loc,
                    subtitle = "顶栏始终显示占用比例；关闭后仅在 ≥ 70% 或预警时显示".loc,
                    checked = showAlwaysContextMeter,
                    enabled = true,
                    onCheckedChange = {
                        haptic.light()
                        prefs.showAlwaysContextMeter = it
                    }
                )
                HorizontalDivider(
                    color = colors.separator.copy(alpha = 0.35f),
                    thickness = 0.5.dp,
                    modifier = Modifier.padding(start = 16.dp)
                )
                CompactSubpageToggleRow(
                    title = "新建对话启动台".loc,
                    subtitle = "展示快捷指令与常用模板；关闭后切回空白态并自动拉起键盘".loc,
                    checked = newChatLaunchpadEnabled,
                    enabled = true,
                    onCheckedChange = {
                        haptic.light()
                        prefs.newChatLaunchpadEnabled = it
                    }
                )
            }
        }

        SettingsSection(title = "模型余量".loc) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                CompactSubpageToggleRow(
                    title = "模型选择器余量".loc,
                    subtitle = "长按模型胶囊上滑时，在各模型右侧显示剩余百分比（低于 20% 标红）".loc,
                    checked = pickerQuotaEnabled,
                    enabled = true,
                    onCheckedChange = {
                        haptic.light()
                        prefs.modelPickerQuotaEnabled = it
                    }
                )
                HorizontalDivider(
                    color = colors.separator.copy(alpha = 0.35f),
                    thickness = 0.5.dp,
                    modifier = Modifier.padding(start = 16.dp)
                )
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .alpha(if (pickerQuotaEnabled) 1f else 0.48f)
                        .padding(horizontal = 16.dp, vertical = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        text = "余量窗口".loc,
                        color = colors.textPrimary,
                        fontSize = 15.sp,
                        fontWeight = FontWeight.Medium,
                        modifier = Modifier.weight(1f, fill = false).padding(end = 8.dp)
                    )
                    Row(
                        modifier = Modifier
                            .clip(RoundedCornerShape(9.dp))
                            .background(colors.surfaceVariant)
                            .padding(2.dp),
                        horizontalArrangement = Arrangement.spacedBy(2.dp)
                    ) {
                        listOf(false to L10n.localizeQuotaTitle("5h"), true to "每周".loc).forEach { (isWeekly, label) ->
                            val selected = weekly == isWeekly
                            Box(
                                modifier = Modifier
                                    .clip(RoundedCornerShape(7.dp))
                                    .background(if (selected) colors.surface else Color.Transparent)
                                    .clickable(enabled = pickerQuotaEnabled) {
                                        haptic.light()
                                        prefs.modelPickerQuotaWeekly = isWeekly
                                    }
                                    .padding(horizontal = 11.dp, vertical = 5.dp),
                                contentAlignment = Alignment.Center
                            ) {
                                Text(
                                    text = label,
                                    color = if (selected) colors.textPrimary else colors.textSecondary,
                                    fontSize = 12.5.sp,
                                    fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
                                    maxLines = 1,
                                    softWrap = false
                                )
                            }
                        }
                    }
                }
            }
        }

        Spacer(modifier = Modifier.height(16.dp))
    }
}

@Composable
private fun InputInteractionSubpageContent(prefs: PreferencesManager) {
    val colors = AntigravityTheme.colors
    val context = LocalContext.current
    val haptic = rememberHaptic()
    val useFloatingComposer by prefs.useFloatingComposerFlow.collectAsState()
    val useGlassAttachmentPopover by prefs.useGlassAttachmentPopoverFlow.collectAsState()
    val showInputBarPermissionChip by prefs.showInputBarPermissionChipFlow.collectAsState()
    val enableVoiceMode by prefs.enableVoiceModeFlow.collectAsState()
    val managedQueueMergeEnabled by prefs.managedQueueMergeEnabledFlow.collectAsState()
    val messageDeliveryStrategy by prefs.messageDeliveryStrategyFlow.collectAsState()
    val confirmBeforeStop by prefs.confirmBeforeStopFlow.collectAsState()
    var isSyncingDeliveryStrategy by remember { mutableStateOf(false) }
    var gatewaySupportsDeliveryStrategy by remember { mutableStateOf<Boolean?>(null) }
    var deliveryStrategyNotice by remember { mutableStateOf<String?>(null) }
    var deliveryStrategyNoticeIsWarning by remember { mutableStateOf(false) }
    val queueScope = rememberCoroutineScope()

    LaunchedEffect(Unit) {
        if (prefs.isPaired() && !prefs.isDemoMode) {
            ApiClient.defaultInstance?.fetchQueueModeState()?.onSuccess { qState ->
                gatewaySupportsDeliveryStrategy = qState.supportsDeliveryStrategy
                prefs.messageDeliveryStrategy = qState.deliveryStrategy
                prefs.managedQueueMergeEnabled = qState.enabled
            }
        }
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 16.dp, vertical = 14.dp)
            .navigationBarsPadding(),
        verticalArrangement = Arrangement.spacedBy(20.dp)
    ) {
        SettingsSection(title = "输入栏".loc) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                CompactSubpageToggleRow(
                    title = "底部悬浮输入框".loc,
                    subtitle = "24dp 圆角悬浮输入卡片，并在待确认/异常状态提供「忽略」快捷操作".loc,
                    checked = useFloatingComposer,
                    enabled = true,
                    onCheckedChange = {
                        haptic.light()
                        prefs.useFloatingComposer = it
                    }
                )
                HorizontalDivider(
                    color = colors.separator.copy(alpha = 0.35f),
                    thickness = 0.5.dp,
                    modifier = Modifier.padding(start = 16.dp)
                )
                CompactSubpageToggleRow(
                    title = "轻量气泡附件菜单".loc,
                    subtitle = "点 + 弹出轻巧玻璃气泡菜单，通过系统选择器选图，无需完整相册权限".loc,
                    checked = useGlassAttachmentPopover,
                    enabled = true,
                    onCheckedChange = {
                        haptic.light()
                        prefs.useGlassAttachmentPopover = it
                    }
                )
                HorizontalDivider(
                    color = colors.separator.copy(alpha = 0.35f),
                    thickness = 0.5.dp,
                    modifier = Modifier.padding(start = 16.dp)
                )
                CompactSubpageToggleRow(
                    title = "输入栏显示单会话权限胶囊".loc,
                    subtitle = "开启后在聊天底边栏模型胶囊旁显示当前对话权限胶囊，轻点循环切换三种权限，长按上滑可快速直选；关闭时保持底边栏简洁，仍可长按右上角工具按钮修改当前会话权限。".loc,
                    checked = showInputBarPermissionChip,
                    enabled = true,
                    onCheckedChange = {
                        haptic.light()
                        prefs.showInputBarPermissionChip = it
                    }
                )
                HorizontalDivider(
                    color = colors.separator.copy(alpha = 0.35f),
                    thickness = 0.5.dp,
                    modifier = Modifier.padding(start = 16.dp)
                )
                CompactSubpageToggleRow(
                    title = "实时语音对话".loc,
                    subtitle = "开启后，输入框为空且空闲时右侧按钮支持单击实时双工语音通话、长按原生流式语音听写。".loc,
                    checked = enableVoiceMode,
                    enabled = true,
                    onCheckedChange = {
                        haptic.light()
                        prefs.enableVoiceMode = it
                    }
                )
            }
        }

        SettingsSection(title = "发送与停止".loc) {
            val isImmediateStrategy = messageDeliveryStrategy == "immediate"
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .alpha(if (isSyncingDeliveryStrategy) 0.65f else 1f)
                        .padding(horizontal = 16.dp, vertical = 12.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    Column(verticalArrangement = Arrangement.spacedBy(3.dp)) {
                        Text(
                            text = "运行中发送消息".loc,
                            color = colors.textPrimary,
                            fontSize = 15.sp,
                            fontWeight = FontWeight.Medium
                        )
                        Text(
                            text = if (isImmediateStrategy) {
                                "与桌面端同步：在当前工具调用结束后立即发送，不进入队列".loc
                            } else {
                                "与桌面端同步：等当前回复全部完成后再发送".loc
                            },
                            color = colors.textSecondary,
                            fontSize = 12.5.sp,
                            lineHeight = 17.sp
                        )
                    }
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(9.dp))
                            .background(colors.surfaceVariant)
                            .padding(2.dp),
                        horizontalArrangement = Arrangement.spacedBy(2.dp)
                    ) {
                        listOf(
                            "immediate" to "立即发送".loc,
                            "queue" to "排队等待".loc
                        ).forEach { (value, label) ->
                            val selected = messageDeliveryStrategy == value
                            Box(
                                modifier = Modifier
                                    .weight(1f)
                                    .clip(RoundedCornerShape(7.dp))
                                    .background(if (selected) colors.surface else Color.Transparent)
                                    .clickable(enabled = !isSyncingDeliveryStrategy) {
                                        if (value == messageDeliveryStrategy) return@clickable
                                        haptic.light()
                                        val previous = messageDeliveryStrategy
                                        deliveryStrategyNotice = null
                                        prefs.messageDeliveryStrategy = value
                                        if (prefs.isPaired() && !prefs.isDemoMode) {
                                            isSyncingDeliveryStrategy = true
                                            queueScope.launch {
                                                try {
                                                    val res = ApiClient.defaultInstance?.setMessageDeliveryStrategy(value)
                                                    if (res == null) {
                                                        prefs.messageDeliveryStrategy = previous
                                                        deliveryStrategyNoticeIsWarning = false
                                                        val msg = "同步失败，请检查网关连接".loc
                                                        deliveryStrategyNotice = msg
                                                        Toast.makeText(context, msg, Toast.LENGTH_LONG).show()
                                                    } else {
                                                        res.onSuccess { confirmed ->
                                                            gatewaySupportsDeliveryStrategy = confirmed.supportsDeliveryStrategy
                                                            deliveryStrategyNotice = null
                                                            prefs.messageDeliveryStrategy = confirmed.deliveryStrategy
                                                            prefs.managedQueueMergeEnabled = confirmed.enabled
                                                        }.onFailure { err ->
                                                            prefs.messageDeliveryStrategy = previous
                                                            val isUnsupported = err is ApiClient.DeliveryStrategyUnsupportedException ||
                                                                gatewaySupportsDeliveryStrategy == false
                                                            if (isUnsupported) {
                                                                gatewaySupportsDeliveryStrategy = false
                                                            }
                                                            deliveryStrategyNoticeIsWarning = isUnsupported
                                                            val msg = if (isUnsupported) {
                                                                "当前电脑网关版本较旧，不支持切换「运行中发送消息」，请先运行 mgy update 升级网关。".loc
                                                            } else {
                                                                "同步失败，请检查网关连接".loc
                                                            }
                                                            deliveryStrategyNotice = msg
                                                            Toast.makeText(context, msg, Toast.LENGTH_LONG).show()
                                                        }
                                                    }
                                                } finally {
                                                    isSyncingDeliveryStrategy = false
                                                }
                                            }
                                        }
                                    }
                                    .padding(horizontal = 10.dp, vertical = 7.dp),
                                contentAlignment = Alignment.Center
                            ) {
                                Text(
                                    text = label,
                                    color = if (selected) colors.textPrimary else colors.textSecondary,
                                    fontSize = 13.sp,
                                    fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                        }
                    }
                    if (!deliveryStrategyNotice.isNullOrBlank()) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.Top,
                            horizontalArrangement = Arrangement.spacedBy(6.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Default.Info,
                                contentDescription = null,
                                tint = if (deliveryStrategyNoticeIsWarning) colors.accentOrange else colors.accentRed,
                                modifier = Modifier.padding(top = 1.dp).size(14.dp)
                            )
                            Text(
                                text = deliveryStrategyNotice.orEmpty(),
                                color = if (deliveryStrategyNoticeIsWarning) colors.accentOrange else colors.accentRed,
                                fontSize = 12.sp,
                                lineHeight = 16.5.sp,
                                modifier = Modifier.weight(1f)
                            )
                        }
                    }
                }
                if (!isImmediateStrategy) {
                    HorizontalDivider(
                        color = colors.separator.copy(alpha = 0.35f),
                        thickness = 0.5.dp,
                        modifier = Modifier.padding(start = 16.dp)
                    )
                    CompactSubpageToggleRow(
                        title = "队列合并发送".loc,
                        subtitle = "开启后支持多条排队消息合并发送与模式切换；关闭保持经典队列".loc,
                        checked = managedQueueMergeEnabled,
                        enabled = true,
                        onCheckedChange = { enabled ->
                            haptic.light()
                            prefs.managedQueueMergeEnabled = enabled
                            if (prefs.isPaired() && !prefs.isDemoMode) {
                                queueScope.launch {
                                    ApiClient.defaultInstance?.setManagedQueueEnabled(enabled)?.onSuccess { confirmed ->
                                        prefs.managedQueueMergeEnabled = confirmed
                                    }
                                }
                            }
                        }
                    )
                }
                HorizontalDivider(
                    color = colors.separator.copy(alpha = 0.35f),
                    thickness = 0.5.dp,
                    modifier = Modifier.padding(start = 16.dp)
                )
                CompactSubpageToggleRow(
                    title = "点击停止时二次确认".loc,
                    subtitle = "开启后，点击对话停止、终止工作流、后台任务或子代理等任意停止按钮时，均会先弹窗二次确认，防止误触中断任务。".loc,
                    checked = confirmBeforeStop,
                    enabled = true,
                    onCheckedChange = {
                        haptic.light()
                        prefs.confirmBeforeStop = it
                    }
                )
            }
        }

        Spacer(modifier = Modifier.height(16.dp))
    }
}

@Composable
private fun FilesAndStorageSubpageContent(prefs: PreferencesManager) {
    val colors = AntigravityTheme.colors
    val localContext = LocalContext.current
    val isPaired = prefs.isPaired()
    val isDemoMode by prefs.isDemoModeFlow.collectAsState()
    val cacheRetentionDays by prefs.cacheRetentionDaysFlow.collectAsState()
    val mediaCacheMaxMB by prefs.mediaCacheMaxMBFlow.collectAsState()

    var maxPreviewMB by remember { mutableIntStateOf(20) }
    var maxDownloadMB by remember { mutableIntStateOf(0) }
    var showPreviewMenu by remember { mutableStateOf(false) }
    var showDownloadMenu by remember { mutableStateOf(false) }
    val limitsScope = rememberCoroutineScope()
    val previewOptions = remember { listOf(20, 50, 100, 200, 500) }
    val downloadOptions = remember { listOf(64, 200, 500, 1024, 2048, 0) }
    val mbUnit = when {
        L10n.isRu() || L10n.isUk() -> "МБ"
        L10n.isFr() -> "Mo"
        else -> "MB"
    }
    val gbUnit = when {
        L10n.isRu() || L10n.isUk() -> "ГБ"
        L10n.isFr() -> "Go"
        else -> "GB"
    }
    fun formatLimitMB(mb: Int, isDownload: Boolean): String = when {
        mb <= 0 -> "不限制".loc + if (isDownload) " (LAN)" else ""
        mb == 64 && isDownload -> "64 $mbUnit (Relay)"
        mb >= 1024 && mb % 1024 == 0 -> "${mb / 1024} $gbUnit (LAN)"
        mb > 64 -> "$mb $mbUnit (LAN)"
        else -> "$mb $mbUnit"
    }

    var cacheSizeLabel by remember { mutableStateOf("--") }
    var showRetentionMenu by remember { mutableStateOf(false) }
    var showMediaCapMenu by remember { mutableStateOf(false) }
    val retentionOptions = listOf(1 to "1 天".loc, 2 to "2 天（默认）".loc, 3 to "3 天".loc, 7 to "7 天".loc, 14 to "14 天".loc, 30 to "30 天".loc)
    val mediaCapOptions = listOf(300 to "300 $mbUnit", 512 to "512 $mbUnit", 1024 to "1 GB（默认）".loc, 2048 to "2 $gbUnit")

    LaunchedEffect(isPaired, isDemoMode) {
        if (isPaired && !isDemoMode) {
            prefs.syncUIPreferencesFromGateway()
            ApiClient.defaultInstance?.fetchFileTransferLimits()?.onSuccess { lim ->
                maxPreviewMB = if (lim.maxPreviewMB in previewOptions) lim.maxPreviewMB else 20
                maxDownloadMB = if (lim.maxDownloadMB in downloadOptions) lim.maxDownloadMB else 0
            }
        }
    }
    LaunchedEffect(localContext, cacheRetentionDays, mediaCacheMaxMB, L10n.currentLang) {
        val bytes = withContext(Dispatchers.IO) {
            com.antigravity.mobile.data.service.CacheManager.shared(localContext).totalLocalCacheBytes()
        }
        cacheSizeLabel = L10n.formatShortFileSize(bytes)
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 16.dp, vertical = 14.dp)
            .navigationBarsPadding(),
        verticalArrangement = Arrangement.spacedBy(20.dp)
    ) {
        if (isPaired && !isDemoMode) {
            SettingsSection(
                title = "文件传输限额".loc,
                footer = "与桌面端和网页端共享同一套限额。E2EE 中继链路单文件硬上限 64 MB，局域网直连可按需放宽。".loc
            ) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(12.dp))
                        .background(colors.surface)
                        .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                ) {
                    Box(modifier = Modifier.fillMaxWidth()) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable { showPreviewMenu = true }
                                .padding(horizontal = 16.dp, vertical = 14.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Text(
                                text = "在线预览上限".loc,
                                color = colors.textPrimary,
                                fontSize = 15.sp,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f, fill = false)
                            )
                            Spacer(modifier = Modifier.width(12.dp))
                            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                                Text(text = formatLimitMB(maxPreviewMB, false), color = colors.textSecondary, fontSize = 14.sp, maxLines = 1, softWrap = false)
                                Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, contentDescription = null, tint = colors.textMuted, modifier = Modifier.size(16.dp))
                            }
                        }
                        DropdownMenu(expanded = showPreviewMenu, onDismissRequest = { showPreviewMenu = false }) {
                            previewOptions.forEach { mb ->
                                DropdownMenuItem(
                                    text = { Text(formatLimitMB(mb, false), color = if (mb == maxPreviewMB) colors.accentBlue else colors.textPrimary) },
                                    onClick = {
                                        showPreviewMenu = false
                                        maxPreviewMB = mb
                                        limitsScope.launch {
                                            ApiClient.defaultInstance?.updateFileTransferLimits(maxPreviewMB = mb)?.onSuccess { lim ->
                                                maxPreviewMB = lim.maxPreviewMB
                                                maxDownloadMB = lim.maxDownloadMB
                                            }
                                        }
                                    }
                                )
                            }
                        }
                    }
                    HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                    Box(modifier = Modifier.fillMaxWidth()) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable { showDownloadMenu = true }
                                .padding(horizontal = 16.dp, vertical = 14.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Text(
                                text = "单文件下载上限".loc,
                                color = colors.textPrimary,
                                fontSize = 15.sp,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f, fill = false)
                            )
                            Spacer(modifier = Modifier.width(12.dp))
                            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                                Text(text = formatLimitMB(maxDownloadMB, true), color = colors.textSecondary, fontSize = 14.sp, maxLines = 1, softWrap = false)
                                Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, contentDescription = null, tint = colors.textMuted, modifier = Modifier.size(16.dp))
                            }
                        }
                        DropdownMenu(expanded = showDownloadMenu, onDismissRequest = { showDownloadMenu = false }) {
                            downloadOptions.forEach { mb ->
                                DropdownMenuItem(
                                    text = { Text(formatLimitMB(mb, true), color = if (mb == maxDownloadMB) colors.accentBlue else colors.textPrimary) },
                                    onClick = {
                                        showDownloadMenu = false
                                        maxDownloadMB = mb
                                        limitsScope.launch {
                                            ApiClient.defaultInstance?.updateFileTransferLimits(maxDownloadMB = mb)?.onSuccess { lim ->
                                                maxPreviewMB = lim.maxPreviewMB
                                                maxDownloadMB = lim.maxDownloadMB
                                            }
                                        }
                                    }
                                )
                            }
                        }
                    }
                }
            }
        }

        SettingsSection(
            title = "本地滚动缓存".loc,
            footer = "历史对话与发送/查看过的图片、视频将按设定天数与上限自动时间滚动清理，无需重复请求网关。".loc
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                Box {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable { showRetentionMenu = true }
                            .padding(horizontal = 16.dp, vertical = 13.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Text(
                            text = "缓存保留时长".loc,
                            color = colors.textPrimary,
                            fontSize = 15.sp,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f, fill = false)
                        )
                        Spacer(modifier = Modifier.width(12.dp))
                        val retentionFallback = when (L10n.currentLang) {
                            L10n.AppLang.ZH, L10n.AppLang.ZH_HANT -> "$cacheRetentionDays 天"
                            L10n.AppLang.JA -> "$cacheRetentionDays 日"
                            L10n.AppLang.KO -> "${cacheRetentionDays}일"
                            L10n.AppLang.VI -> "$cacheRetentionDays ngày"
                            L10n.AppLang.TR -> "$cacheRetentionDays gün"
                            L10n.AppLang.PT_BR -> if (cacheRetentionDays == 1) "1 dia" else "$cacheRetentionDays dias"
                            L10n.AppLang.RU -> "$cacheRetentionDays дн."
                            L10n.AppLang.ES -> if (cacheRetentionDays == 1) "1 día" else "$cacheRetentionDays días"
                            L10n.AppLang.DE -> if (cacheRetentionDays == 1) "1 Tag" else "$cacheRetentionDays Tage"
                            L10n.AppLang.FR -> if (cacheRetentionDays <= 1) "$cacheRetentionDays jour" else "$cacheRetentionDays jours"
                            L10n.AppLang.ID -> "$cacheRetentionDays hari"
                            L10n.AppLang.TH -> "$cacheRetentionDays วัน"
                            L10n.AppLang.IT -> if (cacheRetentionDays == 1) "1 giorno" else "$cacheRetentionDays giorni"
                            L10n.AppLang.PL -> if (cacheRetentionDays == 1) "1 dzień" else "$cacheRetentionDays dni"
                            L10n.AppLang.AR -> L10n.arPlural(cacheRetentionDays, "0 يوم", "يوم واحد", "يومان", "$cacheRetentionDays أيام", "$cacheRetentionDays يوماً", "$cacheRetentionDays يوم")
                            L10n.AppLang.UK -> L10n.ukPlural(cacheRetentionDays, "день", "дні", "днів")
                            L10n.AppLang.HE -> L10n.hePlural(cacheRetentionDays, "יום אחד", "יומיים", "$cacheRetentionDays ימים")
                            L10n.AppLang.MS -> "$cacheRetentionDays hari"
                            L10n.AppLang.EN -> if (cacheRetentionDays == 1) "1 day" else "$cacheRetentionDays days"
                        }
                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                            Text(
                                text = retentionOptions.firstOrNull { it.first == cacheRetentionDays }?.second ?: retentionFallback,
                                color = colors.textSecondary,
                                fontSize = 14.sp,
                                maxLines = 1,
                                softWrap = false
                            )
                            Icon(Icons.Default.UnfoldMore, contentDescription = null, tint = colors.textMuted, modifier = Modifier.size(16.dp))
                        }
                    }
                    DropdownMenu(expanded = showRetentionMenu, onDismissRequest = { showRetentionMenu = false }) {
                        retentionOptions.forEach { (days, label) ->
                            DropdownMenuItem(
                                text = { Text(label) },
                                onClick = {
                                    showRetentionMenu = false
                                    prefs.cacheRetentionDays = days
                                    com.antigravity.mobile.data.service.CacheManager.shared(localContext).pruneRollingCaches(days, mediaCacheMaxMB)
                                }
                            )
                        }
                    }
                }
                HorizontalDivider(color = colors.border, thickness = 0.5.dp, modifier = Modifier.padding(start = 16.dp))
                Box {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable { showMediaCapMenu = true }
                            .padding(horizontal = 16.dp, vertical = 13.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Text(
                            text = "媒体缓存上限".loc,
                            color = colors.textPrimary,
                            fontSize = 15.sp,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f, fill = false)
                        )
                        Spacer(modifier = Modifier.width(12.dp))
                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                            Text(
                                text = mediaCapOptions.firstOrNull { it.first == mediaCacheMaxMB }?.second ?: "$mediaCacheMaxMB $mbUnit",
                                color = colors.textSecondary,
                                fontSize = 14.sp,
                                maxLines = 1,
                                softWrap = false
                            )
                            Icon(Icons.Default.UnfoldMore, contentDescription = null, tint = colors.textMuted, modifier = Modifier.size(16.dp))
                        }
                    }
                    DropdownMenu(expanded = showMediaCapMenu, onDismissRequest = { showMediaCapMenu = false }) {
                        mediaCapOptions.forEach { (mb, label) ->
                            DropdownMenuItem(
                                text = { Text(label) },
                                onClick = {
                                    showMediaCapMenu = false
                                    prefs.mediaCacheMaxMB = mb
                                    com.antigravity.mobile.data.service.CacheManager.shared(localContext).pruneRollingCaches(cacheRetentionDays, mb)
                                }
                            )
                        }
                    }
                }
                HorizontalDivider(color = colors.border, thickness = 0.5.dp, modifier = Modifier.padding(start = 16.dp))
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 16.dp, vertical = 13.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        text = "当前本地缓存".loc,
                        color = colors.textPrimary,
                        fontSize = 15.sp,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false)
                    )
                    Spacer(modifier = Modifier.width(12.dp))
                    Text(
                        cacheSizeLabel,
                        color = colors.textSecondary,
                        fontSize = 14.sp,
                        maxLines = 1,
                        softWrap = false,
                        style = androidx.compose.material3.LocalTextStyle.current.copy(
                            textDirection = androidx.compose.ui.text.style.TextDirection.Ltr
                        )
                    )
                }
            }
        }

        Spacer(modifier = Modifier.height(16.dp))
    }
}

@Composable
private fun NotificationSoundsSubpageContent(prefs: PreferencesManager) {
    val colors = AntigravityTheme.colors
    val context = LocalContext.current
    val haptic = rememberHaptic()
    val scope = rememberCoroutineScope()
    val soundPlayer = remember { NotificationSoundPlayer() }

    DisposableEffect(Unit) {
        onDispose { soundPlayer.stop() }
    }

    val completeSound by prefs.notificationCompleteSoundFlow.collectAsState()
    val actionSound by prefs.notificationActionSoundFlow.collectAsState()
    val errorSound by prefs.notificationErrorSoundFlow.collectAsState()

    fun selectSound(category: AlertSoundCategory, soundId: String) {
        haptic.light()
        when (category) {
            AlertSoundCategory.COMPLETE -> prefs.notificationCompleteSound = soundId
            AlertSoundCategory.ACTION -> prefs.notificationActionSound = soundId
            AlertSoundCategory.ERROR -> prefs.notificationErrorSound = soundId
        }
        soundPlayer.preview(context, soundId)
        NotificationChannelManager.syncSoundChannels(context, prefs)
        scope.launch {
            ApiClient.defaultInstance?.syncPushPreferencesToAllGateways(prefs)
        }
    }

    val isCustom = completeSound != PreferencesManager.DEFAULT_COMPLETE_SOUND ||
        actionSound != PreferencesManager.DEFAULT_ACTION_SOUND ||
        errorSound != PreferencesManager.DEFAULT_ERROR_SOUND

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 16.dp, vertical = 14.dp)
            .navigationBarsPadding(),
        verticalArrangement = Arrangement.spacedBy(20.dp)
    ) {
        NotificationSoundSection(
            title = "任务完成".loc,
            footer = "AI 完成全部步骤时播放。点击任意选项可立即试听并自动同步至网关。".loc,
            options = NotificationSoundOption.completeOptions,
            selectedId = completeSound,
            onSelect = { selectSound(AlertSoundCategory.COMPLETE, it) }
        )

        NotificationSoundSection(
            title = "需要确认".loc,
            footer = "命令审批、文件权限或计划待确认时播放，建议使用辨识度较高的提醒音。".loc,
            options = NotificationSoundOption.actionOptions,
            selectedId = actionSound,
            onSelect = { selectSound(AlertSoundCategory.ACTION, it) }
        )

        NotificationSoundSection(
            title = "失败与异常".loc,
            footer = "任务执行失败、长时间卡顿或服务离线异常时播放。".loc,
            options = NotificationSoundOption.errorOptions,
            selectedId = errorSound,
            onSelect = { selectSound(AlertSoundCategory.ERROR, it) }
        )

        if (isCustom) {
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                    .clickable {
                        haptic.light()
                        prefs.resetNotificationSoundsToDefault()
                        soundPlayer.preview(context, PreferencesManager.DEFAULT_COMPLETE_SOUND)
                        NotificationChannelManager.syncSoundChannels(context, prefs)
                        scope.launch {
                            ApiClient.defaultInstance?.syncPushPreferencesToAllGateways(prefs)
                        }
                    }
                    .padding(horizontal = 16.dp, vertical = 14.dp),
                contentAlignment = Alignment.Center
            ) {
                Text(
                    text = "恢复默认提示音".loc,
                    color = colors.accentIndigo,
                    fontSize = 15.sp,
                    fontWeight = FontWeight.Medium
                )
            }
        }

        Spacer(modifier = Modifier.height(16.dp))
    }
}

@Composable
private fun NotificationSoundSection(
    title: String,
    footer: String,
    options: List<NotificationSoundOption>,
    selectedId: String,
    onSelect: (String) -> Unit
) {
    val colors = AntigravityTheme.colors
    SettingsSection(title = title, footer = footer) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(12.dp))
                .background(colors.surface)
                .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
        ) {
            options.forEachIndexed { idx, option ->
                val isSelected = selectedId == option.id
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable { onSelect(option.id) }
                        .padding(horizontal = 16.dp, vertical = 12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp)
                ) {
                    Column(
                        modifier = Modifier.weight(1f),
                        verticalArrangement = Arrangement.spacedBy(2.dp)
                    ) {
                        Text(
                            text = option.displayName,
                            color = colors.textPrimary,
                            fontSize = 15.sp,
                            fontWeight = if (isSelected) FontWeight.Medium else FontWeight.Normal
                        )
                        Text(
                            text = option.subtitle,
                            color = colors.textSecondary,
                            fontSize = 12.sp,
                            lineHeight = 16.sp
                        )
                    }

                    if (!option.isSilent) {
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.VolumeUp,
                            contentDescription = null,
                            tint = if (isSelected) colors.accentIndigo else colors.textMuted.copy(alpha = 0.65f),
                            modifier = Modifier.size(16.dp)
                        )
                    }

                    Icon(
                        imageVector = Icons.Default.Check,
                        contentDescription = null,
                        tint = colors.accentIndigo,
                        modifier = Modifier
                            .size(18.dp)
                            .alpha(if (isSelected) 1f else 0f)
                    )
                }
                if (idx < options.lastIndex) {
                    HorizontalDivider(
                        color = colors.separator.copy(alpha = 0.35f),
                        thickness = 0.5.dp,
                        modifier = Modifier.padding(start = 16.dp)
                    )
                }
            }
        }
    }
}

@Composable
private fun OpenSourceLicensesDialog(onDismiss: () -> Unit) {
    val colors = AntigravityTheme.colors
    val items = remember {
        listOf(
            Triple("Multigravity", "MIT License", "Copyright (c) 2026 Multigravity Contributors"),
            Triple("Mermaid", "MIT License", "Diagram and flowchart rendering engine bundled for offline preview."),
            Triple("KaTeX", "MIT License", "Fast math typesetting library used for offline LaTeX rendering."),
            Triple("Bark Sounds", "MIT License", "Notification alert sound effects by Finb/Bark.")
        )
    }
    AlertDialog(
        onDismissRequest = onDismiss,
        containerColor = colors.surface,
        title = {
            Text(
                text = "开源许可".loc,
                color = colors.textPrimary,
                fontWeight = FontWeight.Bold,
                fontSize = 17.sp
            )
        },
        text = {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(12.dp)
            ) {
                items.forEachIndexed { idx, (name, license, summary) ->
                    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Text(
                                text = name,
                                color = colors.textPrimary,
                                fontSize = 14.5.sp,
                                fontWeight = FontWeight.SemiBold
                            )
                            Text(
                                text = license,
                                color = colors.textSecondary,
                                fontSize = 11.5.sp,
                                modifier = Modifier
                                    .clip(RoundedCornerShape(999.dp))
                                    .background(colors.surfaceVariant)
                                    .padding(horizontal = 8.dp, vertical = 2.dp)
                            )
                        }
                        Text(
                            text = summary,
                            color = colors.textSecondary,
                            fontSize = 12.5.sp,
                            lineHeight = 17.sp
                        )
                    }
                    if (idx < items.lastIndex) {
                        HorizontalDivider(color = colors.separator.copy(alpha = 0.35f), thickness = 0.5.dp)
                    }
                }
            }
        },
        confirmButton = {
            TextButton(onClick = onDismiss) {
                Text(text = "关闭".loc, color = colors.accentIndigo)
            }
        }
    )
}

@Composable
private fun CompactSubpageToggleRow(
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

@Composable
private fun AIAssistSubpageContent(
    status: com.antigravity.mobile.data.service.AIAssistStatusPayload,
    syncError: String?,
    isPaired: Boolean,
    onSyncError: (String?) -> Unit,
    onOpenEngineSettings: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val scope = rememberCoroutineScope()
    var showHooksDialog by remember { mutableStateOf(false) }
    var hooksCount by remember { mutableStateOf<Int?>(null) }
    LaunchedEffect(isPaired) {
        if (isPaired && !DemoGateway.isEnabled) {
            ApiClient.defaultInstance?.fetchLifecycleHooks()?.onSuccess { res ->
                hooksCount = res.hooks.size
            }
        }
    }
    val prefs = status.prefs

    fun applyPatch(optimistic: com.antigravity.mobile.data.service.AIAssistPrefsPayload, patch: kotlinx.serialization.json.JsonObject) {
        val prev = prefs
        com.antigravity.mobile.data.service.AIAssistCache.updatePrefs(optimistic)
        onSyncError(null)
        if (!isPaired) return
        scope.launch {
            val res = ApiClient.defaultInstance?.patchAIAssistPrefs(patch)
            if (res != null && res.isSuccess) {
                com.antigravity.mobile.data.service.AIAssistCache.update(res.getOrThrow())
            } else {
                com.antigravity.mobile.data.service.AIAssistCache.updatePrefs(prev)
                onSyncError(
                    when (L10n.currentLang) {
                        L10n.AppLang.EN -> "Sync failed. Check gateway connection."
                        L10n.AppLang.JA -> "同期に失敗しました。接続を確認してください。"
                        L10n.AppLang.TR -> "Eşitleme başarısız. Ağ geçidi bağlantısını kontrol edin."
                        L10n.AppLang.VI -> "Đồng bộ thất bại. Hãy kiểm tra kết nối Gateway."
                        L10n.AppLang.KO -> "동기화에 실패했어요. 게이트웨이 연결을 확인해 주세요."
                        L10n.AppLang.PT_BR -> "Falha ao sincronizar. Verifique a conexão com o gateway."
                        L10n.AppLang.RU -> "Ошибка синхронизации. Проверьте подключение к шлюзу."
                        L10n.AppLang.ES -> "Error al sincronizar. Verifica la conexión con el gateway."
                        L10n.AppLang.DE -> "Sync fehlgeschlagen. Gateway-Verbindung prüfen."
                        L10n.AppLang.FR -> "Échec de synchronisation. Vérifiez la connexion au gateway."
                        L10n.AppLang.ID -> "Sinkronisasi gagal. Periksa koneksi gateway."
                        L10n.AppLang.TH -> "ซิงก์ไม่สำเร็จ โปรดตรวจสอบการเชื่อมต่อเกตเวย์"
                        L10n.AppLang.IT -> "Sincronizzazione non riuscita. Verifica la connessione al gateway."
                        L10n.AppLang.PL -> "Synchronizacja nie powiodła się. Sprawdź połączenie z bramką."
                        L10n.AppLang.AR -> "فشلت المزامنة. تحقّق من الاتصال بالبوابة."
                        L10n.AppLang.UK -> "Помилка синхронізації. Перевірте підключення до шлюзу."
                        L10n.AppLang.HE -> "הסנכרון נכשל. בדוק את החיבור ל-Gateway."
                        L10n.AppLang.MS -> "Penyegerakan gagal. Semak sambungan get laluan."
                        L10n.AppLang.ZH_HANT -> "同步失敗，請檢查閘道連線"
                        L10n.AppLang.ZH -> "同步失败，请检查网关连接"
                    }
                )
            }
        }
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 16.dp, vertical = 14.dp)
            .navigationBarsPadding(),
        verticalArrangement = Arrangement.spacedBy(20.dp)
    ) {
        // Next-Prompt Suggestions section (visible for all languages including English)
        SettingsSection(
            title = when (L10n.currentLang) {
                L10n.AppLang.EN -> "Prompt Suggestions"
                L10n.AppLang.JA -> "プロンプト提案"
                L10n.AppLang.TR -> "İstem Önerileri"
                L10n.AppLang.VI -> "Gợi ý lệnh"
                L10n.AppLang.KO -> "프롬프트 제안"
                L10n.AppLang.PT_BR -> "Sugestões de Prompt"
                L10n.AppLang.RU -> "Подсказки промптов"
                L10n.AppLang.ES -> "Sugerencias de prompt"
                L10n.AppLang.DE -> "Prompt-Vorschläge"
                L10n.AppLang.FR -> "Suggestions de prompt"
                L10n.AppLang.ID -> "Saran Prompt"
                L10n.AppLang.TH -> "แนะนำพรอมต์"
                L10n.AppLang.IT -> "Suggerimenti prompt"
                L10n.AppLang.PL -> "Sugestie promptów"
                L10n.AppLang.AR -> "اقتراحات الأوامر"
                L10n.AppLang.UK -> "Підказки промптів"
                L10n.AppLang.HE -> "הצעות פרומפטים"
                L10n.AppLang.MS -> "Cadangan Prom"
                L10n.AppLang.ZH_HANT -> "提示詞建議"
                L10n.AppLang.ZH -> "提示词建议"
            },
            footer = when (L10n.currentLang) {
                L10n.AppLang.EN -> "Automatically hidden when approvals, Proceed/Continue buttons, or draft text are present."
                L10n.AppLang.JA -> "承認カード・続行ボタン表示中や下書き入力中は自動で非表示になります。"
                L10n.AppLang.TR -> "Onay kartları, Devam Et düğmeleri veya taslak metin varken otomatik olarak gizlenir."
                L10n.AppLang.VI -> "Tự động ẩn khi có thẻ phê duyệt, nút Tiếp tục hoặc văn bản nháp trong ô nhập."
                L10n.AppLang.KO -> "승인 카드, 계속 버튼 또는 입력 중인 초안이 있을 때 자동으로 숨겨져요."
                L10n.AppLang.PT_BR -> "Ocultado automaticamente quando há aprovações, botões Continuar ou rascunho digitado."
                L10n.AppLang.RU -> "Автоматически скрывается при наличии одобрений, кнопок «Продолжить» или набранного черновика."
                L10n.AppLang.ES -> "Se oculta automáticamente cuando hay aprobaciones, botones de Continuar o texto en borrador."
                L10n.AppLang.DE -> "Wird automatisch ausgeblendet, wenn Freigaben, Weiter-Buttons oder ein Entwurf vorhanden sind."
                L10n.AppLang.FR -> "Masqué automatiquement en présence d'approbations, de boutons Continuer ou d'un brouillon."
                L10n.AppLang.ID -> "Otomatis disembunyikan saat ada persetujuan, tombol Lanjutkan, atau draf teks."
                L10n.AppLang.TH -> "ซ่อนอัตโนมัติเมื่อมีการ์ดอนุมัติ ปุ่มดำเนินการต่อ หรือข้อความร่างในช่องพิมพ์"
                L10n.AppLang.IT -> "Nascosto automaticamente in presenza di approvazioni, pulsanti Continua o una bozza."
                L10n.AppLang.PL -> "Ukrywane automatycznie, gdy widoczne są zatwierdzenia, przyciski Kontynuuj lub wersja robocza."
                L10n.AppLang.AR -> "يُخفى تلقائياً عند وجود بطاقات موافقة أو أزرار المتابعة أو نص مسودة."
                L10n.AppLang.UK -> "Автоматично приховується за наявності схвалень, кнопок «Продовжити» або набраної чернетки."
                L10n.AppLang.HE -> "מוסתר אוטומטית כשיש אישורים, כפתורי המשך או טקסט טיוטה."
                L10n.AppLang.MS -> "Disembunyikan secara automatik apabila terdapat kelulusan, butang Teruskan atau teks draf."
                L10n.AppLang.ZH_HANT -> "存在審核卡片、Proceed/Continue 按鈕或輸入框已有草稿時自動隱藏，避免打擾。"
                L10n.AppLang.ZH -> "存在审批卡片、Proceed/Continue 按钮或输入框已有草稿时自动隐藏，避免打扰。"
            }
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                CompactSubpageToggleRow(
                    title = when (L10n.currentLang) {
                        L10n.AppLang.EN -> "Next-Prompt Suggestions"
                        L10n.AppLang.JA -> "次のプロンプト提案"
                        L10n.AppLang.TR -> "Sonraki İstem Önerileri"
                        L10n.AppLang.VI -> "Gợi ý lệnh tiếp theo"
                        L10n.AppLang.KO -> "다음 프롬프트 제안"
                        L10n.AppLang.PT_BR -> "Sugestões de Próximo Prompt"
                        L10n.AppLang.RU -> "Подсказки следующего шага"
                        L10n.AppLang.ES -> "Sugerencias del siguiente prompt"
                        L10n.AppLang.DE -> "Folge-Prompt-Vorschläge"
                        L10n.AppLang.FR -> "Suggestions du prochain prompt"
                        L10n.AppLang.ID -> "Saran Prompt Berikutnya"
                        L10n.AppLang.TH -> "แนะนำพรอมต์ถัดไป"
                        L10n.AppLang.IT -> "Suggerimenti prossimo prompt"
                        L10n.AppLang.PL -> "Sugestie kolejnego promptu"
                        L10n.AppLang.AR -> "اقتراح الأمر التالي"
                        L10n.AppLang.UK -> "Підказки наступного кроку"
                        L10n.AppLang.HE -> "הצעות לפרומפט הבא"
                        L10n.AppLang.MS -> "Cadangan Prom Seterusnya"
                        L10n.AppLang.ZH_HANT -> "下一步提示詞建議"
                        L10n.AppLang.ZH -> "下一步提示词建议"
                    },
                    subtitle = when (L10n.currentLang) {
                        L10n.AppLang.EN -> "Predict 1 concise follow-up suggestion after each turn"
                        L10n.AppLang.JA -> "各ターンの完了後に次の指示を1件軽量予測します"
                        L10n.AppLang.TR -> "Her turdan sonra 1 kısa takip önerisi tahmin eder"
                        L10n.AppLang.VI -> "Dự đoán 1 gợi ý ngắn gọn sau mỗi lượt trả lời"
                        L10n.AppLang.KO -> "각 턴이 끝난 후 간결한 후속 제안 1건을 예측해요"
                        L10n.AppLang.PT_BR -> "Prevê 1 sugestão concisa de continuação após cada turno"
                        L10n.AppLang.RU -> "Предлагает 1 краткое продолжение после каждого ответа"
                        L10n.AppLang.ES -> "Predice 1 sugerencia breve de seguimiento tras cada turno"
                        L10n.AppLang.DE -> "Schlägt nach jeder Antwort 1 kurze Folgeaktion vor"
                        L10n.AppLang.FR -> "Propose 1 suggestion concise après chaque réponse"
                        L10n.AppLang.ID -> "Memprediksi 1 saran tindak lanjut singkat setelah tiap giliran"
                        L10n.AppLang.TH -> "คาดการณ์คำแนะนำต่อเนื่องแบบสั้น 1 รายการหลังจบแต่ละรอบ"
                        L10n.AppLang.IT -> "Prevede 1 breve suggerimento successivo dopo ogni risposta"
                        L10n.AppLang.PL -> "Przewiduje 1 zwięzłą podpowiedź po każdej odpowiedzi"
                        L10n.AppLang.AR -> "يقترح متابعة واحدة موجزة بعد كل رد"
                        L10n.AppLang.UK -> "Пропонує 1 стисле продовження після кожної відповіді"
                        L10n.AppLang.HE -> "חוזה הצעת המשך תמציתית אחת לאחר כל תגובה"
                        L10n.AppLang.MS -> "Meramalkan 1 cadangan susulan ringkas selepas setiap giliran"
                        L10n.AppLang.ZH_HANT -> "每輪回覆完成後輕量預測 1 條建議膠囊"
                        L10n.AppLang.ZH -> "每轮回复完成后轻量预测 1 条建议胶囊"
                    },
                    checked = prefs.nextPromptEnabled,
                    enabled = isPaired && status.available,
                    onCheckedChange = { enabled ->
                        haptic.light()
                        applyPatch(
                            prefs.copy(nextPromptEnabled = enabled),
                            buildJsonObject { put("nextPromptEnabled", enabled) }
                        )
                    }
                )
            }
        }

        // Long-Session Post-Compact Rehydration + Lifecycle Hooks section
        SettingsSection(
            title = when (L10n.currentLang) {
                L10n.AppLang.EN -> "Long-Session Continuity"
                L10n.AppLang.JA -> "長尺セッション保護"
                L10n.AppLang.TR -> "Uzun Oturum Sürekliliği"
                L10n.AppLang.VI -> "Duy trì ngữ cảnh phiên dài"
                L10n.AppLang.KO -> "긴 세션 연속성 유지"
                L10n.AppLang.PT_BR -> "Continuidade de Sessão Longa"
                L10n.AppLang.RU -> "Непрерывность длинных чатов"
                L10n.AppLang.ES -> "Continuidad de sesiones largas"
                L10n.AppLang.DE -> "Kontinuität langer Sitzungen"
                L10n.AppLang.FR -> "Continuité des longues sessions"
                L10n.AppLang.ID -> "Kontinuitas Sesi Panjang"
                L10n.AppLang.TH -> "ความต่อเนื่องของเซสชันยาว"
                L10n.AppLang.IT -> "Continuità sessioni lunghe"
                L10n.AppLang.PL -> "Ciągłość długich sesji"
                L10n.AppLang.AR -> "استمرارية الجلسات الطويلة"
                L10n.AppLang.UK -> "Безперервність довгих сесій"
                L10n.AppLang.HE -> "רציפות הפעלות ארוכות"
                L10n.AppLang.MS -> "Kesinambungan Sesi Panjang"
                L10n.AppLang.ZH_HANT -> "長對話防失憶"
                L10n.AppLang.ZH -> "长会话防失忆"
            },
            footer = when (L10n.currentLang) {
                L10n.AppLang.EN -> "Registers a local Antigravity PreInvocation hook in ~/.gemini/config/hooks.json. After /compact or auto-compaction, injects recent user turns and modified files once on the next turn."
                L10n.AppLang.JA -> "ローカルの ~/.gemini/config/hooks.json に PreInvocation フックを登録します。圧縮後の次ターンで直近の会話と変更ファイル要点を1回だけ自動再注入します。"
                L10n.AppLang.TR -> "~/.gemini/config/hooks.json içinde yerel bir Antigravity PreInvocation kancası kaydeder. /compact veya otomatik sıkıştırma sonrasında, sonraki turda son kullanıcı mesajlarını ve değişen dosyaları bir kez geri yükler."
                L10n.AppLang.VI -> "Đăng ký hook PreInvocation cục bộ trong ~/.gemini/config/hooks.json. Sau /compact hoặc tự động nén, tự chèn lại các lượt gần nhất và tệp đã sửa một lần ở lượt kế tiếp."
                L10n.AppLang.KO -> "로컬 ~/.gemini/config/hooks.json에 Antigravity PreInvocation 훅을 등록해요. /compact 또는 자동 압축 후 다음 턴에 최근 요청과 수정된 파일을 1회 자동 재주입해요."
                L10n.AppLang.PT_BR -> "Registra um hook PreInvocation local em ~/.gemini/config/hooks.json. Após /compact ou compactação automática, reinjeta turnos recentes e arquivos alterados uma vez no próximo turno."
                L10n.AppLang.RU -> "Регистрирует локальный PreInvocation-хук в ~/.gemini/config/hooks.json. После /compact или автосжатия один раз подставляет последние запросы и изменённые файлы в следующий ход."
                L10n.AppLang.ES -> "Registra un hook PreInvocation local en ~/.gemini/config/hooks.json. Tras /compact o compactación automática, reinyecta los turnos recientes y archivos modificados una vez en el siguiente turno."
                L10n.AppLang.DE -> "Registriert einen lokalen PreInvocation-Hook in ~/.gemini/config/hooks.json. Nach /compact oder Auto-Komprimierung werden letzte Eingaben und geänderte Dateien einmalig im nächsten Zug eingefügt."
                L10n.AppLang.FR -> "Enregistre un hook local PreInvocation dans ~/.gemini/config/hooks.json. Après /compact ou compactage automatique, réinjecte une fois les derniers échanges et fichiers modifiés au tour suivant."
                L10n.AppLang.ID -> "Mendaftarkan hook PreInvocation lokal di ~/.gemini/config/hooks.json. Setelah /compact atau pemadatan otomatis, menyisipkan ulang giliran terbaru dan file yang diubah satu kali pada giliran berikutnya."
                L10n.AppLang.TH -> "ลงทะเบียน PreInvocation hook ในเครื่องที่ ~/.gemini/config/hooks.json หลัง /compact หรือบีบอัดอัตโนมัติ จะเติมบริบทล่าสุดและไฟล์ที่แก้ไขกลับเข้าไปหนึ่งครั้งในรอบถัดไป"
                L10n.AppLang.IT -> "Registra un hook locale PreInvocation in ~/.gemini/config/hooks.json. Dopo /compact o la compattazione automatica, reinserisce una volta i turni recenti e i file modificati al turno successivo."
                L10n.AppLang.PL -> "Rejestruje lokalny hook PreInvocation w ~/.gemini/config/hooks.json. Po /compact lub autokompakcji jednorazowo wstrzykuje ostatnie wypowiedzi i zmodyfikowane pliki w kolejnym kroku."
                L10n.AppLang.AR -> "يسجّل PreInvocation hook محلياً في ~/.gemini/config/hooks.json. بعد /compact أو الضغط التلقائي، يُعيد حقن أحدث الجولات والملفات المعدّلة مرة واحدة في الجولة التالية."
                L10n.AppLang.UK -> "Реєструє локальний PreInvocation-хук у ~/.gemini/config/hooks.json. Після /compact або автостиснення одноразово додає останні запити та змінені файли в наступному кроці."
                L10n.AppLang.HE -> "רושם PreInvocation hook מקומי ב-~/.gemini/config/hooks.json. לאחר /compact או דחיסה אוטומטית, מזריק פעם אחת את הפניות האחרונות והקבצים שנערכו בתור הבא."
                L10n.AppLang.MS -> "Mendaftarkan cangkuk PreInvocation tempatan dalam ~/.gemini/config/hooks.json. Selepas /compact atau pemadatan automatik, menyuntik semula giliran terkini dan fail yang diubah sekali pada giliran seterusnya."
                L10n.AppLang.ZH_HANT -> "在本機 ~/.gemini/config/hooks.json 註冊輕量原生 Hook；觸發 /compact 或自動壓縮後，下一次呼叫前自動回填近期需求、變更檔案與未完成項（僅注入一次，不額外消耗模型呼叫）。"
                L10n.AppLang.ZH -> "在本机 ~/.gemini/config/hooks.json 注册轻量原生 Hook；触发 /compact 或自动压缩后，下一次调用前自动回灌近期需求、改动文件与未完成项（仅注入一次，不额外消耗模型调用）。"
            }
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                CompactSubpageToggleRow(
                    title = when (L10n.currentLang) {
                        L10n.AppLang.EN -> "Auto-Rehydrate After Compact"
                        L10n.AppLang.JA -> "圧縮後にコンテキストを自動復元"
                        L10n.AppLang.TR -> "Sıkıştırma Sonrası Otomatik Geri Yükle"
                        L10n.AppLang.VI -> "Tự khôi phục sau khi nén"
                        L10n.AppLang.KO -> "압축 후 컨텍스트 자동 복원"
                        L10n.AppLang.PT_BR -> "Reidratar Após Compactação"
                        L10n.AppLang.RU -> "Автовосстановление после сжатия"
                        L10n.AppLang.ES -> "Rehidratar tras compactación"
                        L10n.AppLang.DE -> "Nach Komprimierung wiederherstellen"
                        L10n.AppLang.FR -> "Restaurer après compactage"
                        L10n.AppLang.ID -> "Pulihkan Otomatis Usai Pemadatan"
                        L10n.AppLang.TH -> "กู้คืนบริบทอัตโนมัติหลังบีบอัด"
                        L10n.AppLang.IT -> "Ripristina dopo compattazione"
                        L10n.AppLang.PL -> "Przywracaj po kompakcji"
                        L10n.AppLang.AR -> "استعادة السياق بعد الضغط"
                        L10n.AppLang.UK -> "Автовідновлення після стиснення"
                        L10n.AppLang.HE -> "שחזור הקשר לאחר דחיסה"
                        L10n.AppLang.MS -> "Pulihkan Konteks Selepas Pemadatan"
                        L10n.AppLang.ZH_HANT -> "壓縮後自動回填上下文"
                        L10n.AppLang.ZH -> "压缩后自动回灌上下文"
                    },
                    subtitle = when {
                        prefs.postCompactRehydrateEnabled && status.rehydrateHookInstalled -> when (L10n.currentLang) {
                            L10n.AppLang.EN -> "PreInvocation hook installed in hooks.json"
                            L10n.AppLang.JA -> "hooks.json に登録済み"
                            L10n.AppLang.TR -> "PreInvocation kancası hooks.json'da kurulu"
                            L10n.AppLang.VI -> "Đã cài hook PreInvocation trong hooks.json"
                            L10n.AppLang.KO -> "hooks.json에 PreInvocation 훅 설치됨"
                            L10n.AppLang.PT_BR -> "Hook PreInvocation instalado em hooks.json"
                            L10n.AppLang.RU -> "PreInvocation-хук установлен в hooks.json"
                            L10n.AppLang.ES -> "Hook PreInvocation instalado en hooks.json"
                            L10n.AppLang.DE -> "PreInvocation-Hook in hooks.json installiert"
                            L10n.AppLang.FR -> "Hook PreInvocation installé dans hooks.json"
                            L10n.AppLang.ID -> "Hook PreInvocation terpasang di hooks.json"
                            L10n.AppLang.TH -> "ติดตั้ง PreInvocation hook ใน hooks.json แล้ว"
                            L10n.AppLang.IT -> "Hook PreInvocation installato in hooks.json"
                            L10n.AppLang.PL -> "Hook PreInvocation zainstalowany w hooks.json"
                            L10n.AppLang.AR -> "تم تثبيت PreInvocation hook في hooks.json"
                            L10n.AppLang.UK -> "PreInvocation-хук встановлено у hooks.json"
                            L10n.AppLang.HE -> "PreInvocation hook מותקן ב-hooks.json"
                            L10n.AppLang.MS -> "Cangkuk PreInvocation dipasang dalam hooks.json"
                            L10n.AppLang.ZH_HANT -> "已在本機 hooks.json 註冊生效"
                            L10n.AppLang.ZH -> "已在本机 hooks.json 注册生效"
                        }
                        else -> when (L10n.currentLang) {
                            L10n.AppLang.EN -> "Preserve recent intent & edited files after compaction"
                            L10n.AppLang.JA -> "圧縮後の文脈欠落を防ぐネイティブフック"
                            L10n.AppLang.TR -> "Sıkıştırma sonrası son amacı ve düzenlenen dosyaları korur"
                            L10n.AppLang.VI -> "Giữ lại yêu cầu gần nhất & tệp đã sửa sau khi nén"
                            L10n.AppLang.KO -> "압축 후 최근 의도와 편집한 파일 요약 유지"
                            L10n.AppLang.PT_BR -> "Preserva intenção recente e arquivos editados após compactar"
                            L10n.AppLang.RU -> "Сохраняет недавнюю цель и изменённые файлы после сжатия"
                            L10n.AppLang.ES -> "Conserva la intención reciente y archivos editados tras compactar"
                            L10n.AppLang.DE -> "Bewahrt aktuelles Ziel & bearbeitete Dateien nach Komprimierung"
                            L10n.AppLang.FR -> "Conserve l'objectif récent et les fichiers modifiés après compactage"
                            L10n.AppLang.ID -> "Menjaga tujuan terakhir & file yang diubah setelah pemadatan"
                            L10n.AppLang.TH -> "รักษาบริบทล่าสุดและไฟล์ที่แก้ไขหลังการบีบอัด"
                            L10n.AppLang.IT -> "Conserva l'intento recente e i file modificati dopo la compattazione"
                            L10n.AppLang.PL -> "Zachowuje ostatni cel i edytowane pliki po kompakcji"
                            L10n.AppLang.AR -> "يحفظ الهدف الأخير والملفات المعدّلة بعد الضغط"
                            L10n.AppLang.UK -> "Зберігає останню мету та змінені файли після стиснення"
                            L10n.AppLang.HE -> "שומר את הכוונה האחרונה והקבצים שנערכו לאחר דחיסה"
                            L10n.AppLang.MS -> "Mengekalkan tujuan terkini & fail yang disunting selepas pemadatan"
                            L10n.AppLang.ZH_HANT -> "壓縮後保留近期上下文與編輯檔案要點"
                            L10n.AppLang.ZH -> "压缩后保留近期上下文与编辑文件要点"
                        }
                    },
                    checked = prefs.postCompactRehydrateEnabled,
                    enabled = isPaired,
                    onCheckedChange = { enabled ->
                        haptic.light()
                        applyPatch(
                            prefs.copy(postCompactRehydrateEnabled = enabled),
                            buildJsonObject { put("postCompactRehydrateEnabled", enabled) }
                        )
                    }
                )
                if (isPaired && !DemoGateway.isEnabled) {
                    HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp, modifier = Modifier.padding(start = 16.dp))
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable {
                                haptic.light()
                                showHooksDialog = true
                            }
                            .padding(horizontal = 16.dp, vertical = 14.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Column(modifier = Modifier.weight(1f).padding(end = 8.dp)) {
                            Text(
                                text = "生命周期 Hooks".loc,
                                color = colors.textPrimary,
                                fontSize = 14.5.sp,
                                fontWeight = FontWeight.Medium
                            )
                            Text(
                                text = "全局、工作区与插件只读 Hooks · Fail-Open".loc,
                                color = colors.textMuted,
                                fontSize = 11.5.sp
                            )
                        }
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.dp)
                        ) {
                            Text(
                                text = hooksCount?.let { "%d 项".loc(it) } ?: "查看".loc,
                                color = colors.textSecondary,
                                fontSize = 13.5.sp
                            )
                            Icon(
                                imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                                contentDescription = null,
                                tint = colors.textMuted,
                                modifier = Modifier.size(18.dp)
                            )
                        }
                    }
                }
            }
        }

        // Primary Inference Engine Navigation Entry (drives Next-Prompt; Smart Translation follows by default)
        SettingsSection(
            title = when (L10n.currentLang) {
                L10n.AppLang.EN -> "Inference Engine"
                L10n.AppLang.JA -> "推論エンジン"
                L10n.AppLang.TR -> "Çıkarım Motoru"
                L10n.AppLang.VI -> "Công cụ suy luận"
                L10n.AppLang.KO -> "추론 엔진"
                L10n.AppLang.PT_BR -> "Motor de Inferência"
                L10n.AppLang.RU -> "Движок инференса"
                L10n.AppLang.ES -> "Motor de inferencia"
                L10n.AppLang.DE -> "Inferenz-Engine"
                L10n.AppLang.FR -> "Moteur d'inférence"
                L10n.AppLang.ID -> "Mesin Inferensi"
                L10n.AppLang.TH -> "เอนจินประมวลผล"
                L10n.AppLang.IT -> "Motore di inferenza"
                L10n.AppLang.PL -> "Silnik wnioskowania"
                L10n.AppLang.AR -> "محرك الاستدلال"
                L10n.AppLang.UK -> "Рушій інференсу"
                L10n.AppLang.HE -> "מנוע הסקה"
                L10n.AppLang.MS -> "Enjin Inferens"
                L10n.AppLang.ZH_HANT -> "推論引擎"
                L10n.AppLang.ZH -> "推理引擎"
            },
            footer = syncError ?: when {
                status.usingCustomEngine -> when (L10n.currentLang) {
                    L10n.AppLang.EN -> "Using your custom API engine (${status.modelName.ifBlank { "Custom" }}). Runs through your local gateway without consuming Antigravity quota."
                    L10n.AppLang.JA -> "独自の API エンジン（${status.modelName.ifBlank { "カスタム" }}）を使用中です。Antigravity のクォータを消費せずにローカルゲートウェイ経由で実行されます。"
                    L10n.AppLang.TR -> "Özel API motorunuz kullanılıyor (${status.modelName.ifBlank { "Özel" }}). Antigravity kotasını harcamadan yerel ağ geçidiniz üzerinden çalışır."
                    L10n.AppLang.VI -> "Đang dùng công cụ API tùy chỉnh (${status.modelName.ifBlank { "Tùy chỉnh" }}). Chạy qua Gateway cục bộ và không tiêu tốn hạn mức Antigravity."
                    L10n.AppLang.KO -> "사용자 지정 API 엔진(${status.modelName.ifBlank { "사용자 지정" }})을 사용 중이에요. Antigravity 할당량을 소비하지 않고 로컬 게이트웨이로 실행돼요."
                    L10n.AppLang.PT_BR -> "Usando sua API personalizada (${status.modelName.ifBlank { "Personalizada" }}). Executa pelo gateway local sem consumir cota do Antigravity."
                    L10n.AppLang.RU -> "Используется ваш API (${status.modelName.ifBlank { "Свой" }}). Работает через локальный шлюз без расхода квоты Antigravity."
                    L10n.AppLang.ES -> "Usando tu motor API personalizado (${status.modelName.ifBlank { "Personalizada" }}). Se ejecuta vía tu gateway local sin consumir cuota de Antigravity."
                    L10n.AppLang.DE -> "Eigene API aktiv (${status.modelName.ifBlank { "Eigene" }}). Läuft über dein lokales Gateway ohne Antigravity-Kontingent zu verbrauchen."
                    L10n.AppLang.FR -> "Votre API personnalisée est active (${status.modelName.ifBlank { "Personnalisée" }}). Exécutée via votre gateway local sans consommer de quota Antigravity."
                    L10n.AppLang.ID -> "Menggunakan mesin API kustom Anda (${status.modelName.ifBlank { "Kustom" }}). Berjalan lewat gateway lokal tanpa memakai kuota Antigravity."
                    L10n.AppLang.TH -> "กำลังใช้เอ็นจิน API กำหนดเอง (${status.modelName.ifBlank { "กำหนดเอง" }}) ทำงานผ่านเกตเวย์ในเครื่องโดยไม่ใช้โควตา Antigravity"
                    L10n.AppLang.IT -> "In uso il tuo motore API personalizzato (${status.modelName.ifBlank { "Personalizzata" }}). Funziona tramite il gateway locale senza consumare quota Antigravity."
                    L10n.AppLang.PL -> "Używany jest własny silnik API (${status.modelName.ifBlank { "Własne" }}). Działa przez lokalną bramkę bez zużywania limitu Antigravity."
                    L10n.AppLang.AR -> "يتم استخدام محرك API المخصّص لديك (${status.modelName.ifBlank { "مخصّص" }}). يعمل عبر البوابة المحلية دون استهلاك حصة Antigravity."
                    L10n.AppLang.UK -> "Використовується ваш власний API (${status.modelName.ifBlank { "Власний" }}). Працює через локальний шлюз без витрати квоти Antigravity."
                    L10n.AppLang.HE -> "נעשה שימוש במנוע ה-API המותאם שלך (${status.modelName.ifBlank { "מותאם" }}). פועל דרך ה-Gateway המקומי ללא צריכת מכסת Antigravity."
                    L10n.AppLang.MS -> "Menggunakan enjin API tersuai anda (${status.modelName.ifBlank { "Tersuai" }}). Dijalankan melalui get laluan tempatan tanpa menggunakan kuota Antigravity."
                    L10n.AppLang.ZH_HANT -> "目前已切換至自訂 API 通道（${status.modelName.ifBlank { "自訂引擎" }}），由本機閘道直連執行，不佔用 Antigravity 額度。"
                    L10n.AppLang.ZH -> "当前已切换至自有 API 通道（${status.modelName.ifBlank { "自定义引擎" }}），由本机网关直连执行，不占用 Antigravity 额度。"
                }
                !status.available -> when (L10n.currentLang) {
                    L10n.AppLang.EN -> "Tap above to configure your own API key to use AI Assist. Antigravity Built-in is never used unless explicitly selected."
                    L10n.AppLang.JA -> "上から独自の API キーを設定して AI アシストをご利用ください（手動選択しない限り内蔵 API は使用されません）。"
                    L10n.AppLang.TR -> "AI Yardım için yukarıdan kendi API anahtarınızı yapılandırın. Açıkça seçilmedikçe Antigravity Yerleşik kullanılmaz."
                    L10n.AppLang.VI -> "Chạm phía trên để cấu hình API Key riêng khi dùng Trợ lý AI."
                    L10n.AppLang.KO -> "위에서 직접 API 키를 설정해 AI 어시스트를 사용해 주세요."
                    L10n.AppLang.PT_BR -> "Toque acima para configurar sua API Key para o Assistente de IA."
                    L10n.AppLang.RU -> "Нажмите выше, чтобы настроить свой API-ключ для ИИ-ассистента."
                    L10n.AppLang.ES -> "Toca arriba para configurar tu propia API Key para el Asistente IA."
                    L10n.AppLang.DE -> "Tippe oben, um einen eigenen API-Schlüssel für den KI-Assistenten einzurichten."
                    L10n.AppLang.FR -> "Touchez ci-dessus pour configurer votre propre clé API pour l'Assistant IA."
                    L10n.AppLang.ID -> "Ketuk di atas untuk mengatur API key sendiri bagi Asisten AI."
                    L10n.AppLang.TH -> "แตะด้านบนเพื่อตั้งค่า API key ของคุณเองสำหรับผู้ช่วย AI"
                    L10n.AppLang.IT -> "Tocca sopra per configurare la tua API key per l'Assistente AI."
                    L10n.AppLang.PL -> "Stuknij powyżej, aby skonfigurować własny klucz API dla Asystenta AI."
                    L10n.AppLang.AR -> "اضغط أعلاه لإعداد مفتاح API الخاص بك لاستخدام مساعد AI."
                    L10n.AppLang.UK -> "Натисніть вище, щоб налаштувати власний API-ключ для ШІ-помічника."
                    L10n.AppLang.HE -> "הקש למעלה כדי להגדיר מפתח API משלך עבור עוזר AI."
                    L10n.AppLang.MS -> "Ketik di atas untuk mengkonfigurasi kunci API anda sendiri bagi Pembantu AI."
                    L10n.AppLang.ZH_HANT -> "請點進上方設定自訂 API Key 後使用智慧輔助（除非主動選擇 Antigravity 內建，否則不會使用內建介面）。"
                    L10n.AppLang.ZH -> "请点进上方配置自有 API Key 后使用智能辅助（除非主动选择 Antigravity 内置，否则不会使用内置接口）。"
                }
                else -> when (L10n.currentLang) {
                    L10n.AppLang.EN -> "Defaults to a custom OpenAI-compatible API engine (bring your own API key). You can also switch to Gemini, Anthropic, or Antigravity Built-in above."
                    L10n.AppLang.JA -> "既定では独自の OpenAI 互換 API エンジンを使用します（API キーを設定してください）。上から Gemini / Anthropic / Antigravity 内蔵にも切り替えられます。"
                    L10n.AppLang.TR -> "Varsayılan olarak özel OpenAI uyumlu API motoru kullanılır (kendi API anahtarınızı girin). Yukarıdan Gemini, Anthropic veya Antigravity Yerleşik seçeneğine de geçebilirsiniz."
                    L10n.AppLang.VI -> "Mặc định dùng API tương thích OpenAI tùy chỉnh (nhập API Key riêng). Bạn cũng có thể chuyển sang Gemini, Anthropic hoặc Tích hợp Antigravity ở trên."
                    L10n.AppLang.KO -> "기본값은 OpenAI 호환 사용자 지정 API 엔진이에요(직접 API 키 입력). 위에서 Gemini, Anthropic 또는 Antigravity 내장으로 전환할 수도 있어요."
                    L10n.AppLang.PT_BR -> "Usa por padrão uma API compatível com OpenAI (traga sua própria chave). Você também pode alternar para Gemini, Anthropic ou Integrado Antigravity acima."
                    L10n.AppLang.RU -> "По умолчанию используется свой OpenAI-совместимый API (укажите API-ключ). Выше можно переключиться на Gemini, Anthropic или встроенный Antigravity."
                    L10n.AppLang.ES -> "Usa por defecto una API compatible con OpenAI (con tu propia clave). También puedes cambiar a Gemini, Anthropic o Integrado de Antigravity arriba."
                    L10n.AppLang.DE -> "Standardmäßig wird eine eigene OpenAI-kompatible API genutzt (eigener API-Key). Oben kannst du auch zu Gemini, Anthropic oder Antigravity integriert wechseln."
                    L10n.AppLang.FR -> "Utilise par défaut une API compatible OpenAI (avec votre propre clé). Vous pouvez aussi choisir Gemini, Anthropic ou Antigravity intégré ci-dessus."
                    L10n.AppLang.ID -> "Secara default memakai mesin API kustom kompatibel OpenAI (dengan API key sendiri). Di atas Anda juga bisa beralih ke Gemini, Anthropic, atau Bawaan Antigravity."
                    L10n.AppLang.TH -> "ค่าเริ่มต้นใช้เอ็นจิน API ที่เข้ากันได้กับ OpenAI (ใช้ API key ของคุณเอง) และสามารถเปลี่ยนเป็น Gemini, Anthropic หรือ Antigravity ในตัวได้ที่ด้านบน"
                    L10n.AppLang.IT -> "Usa in modo predefinito un motore API compatibile OpenAI (con la tua API key). Sopra puoi anche passare a Gemini, Anthropic o Antigravity integrato."
                    L10n.AppLang.PL -> "Domyślnie używa własnego silnika API zgodnego z OpenAI (wymaga własnego klucza API). Powyżej możesz też przełączyć na Gemini, Anthropic lub wbudowany Antigravity."
                    L10n.AppLang.AR -> "يستخدم افتراضياً محرك API مخصّصاً متوافقاً مع OpenAI (أضف مفتاح API الخاص بك). يمكنك أيضاً التبديل إلى Gemini أو Anthropic أو المدمج في Antigravity أعلاه."
                    L10n.AppLang.UK -> "Типово використовується власний OpenAI-сумісний API (вкажіть свій API-ключ). Вище також можна перемкнутися на Gemini, Anthropic або вбудований Antigravity."
                    L10n.AppLang.HE -> "ברירת המחדל היא מנוע API מותאם תואם OpenAI (עם מפתח ה-API שלך). למעלה ניתן לעבור גם ל-Gemini,‏ Anthropic או Antigravity מובנה."
                    L10n.AppLang.MS -> "Secara lalai menggunakan enjin API tersuai serasi OpenAI (gunakan kunci API anda sendiri). Anda juga boleh bertukar ke Gemini, Anthropic atau Antigravity Terbina Dalam di atas."
                    L10n.AppLang.ZH_HANT -> "預設使用自訂 OpenAI 相容 API 通道（請設定自有 API Key）；也可點進上方切換 Gemini、Anthropic 或 Antigravity 內建通道。"
                    L10n.AppLang.ZH -> "默认使用自定义 OpenAI 兼容 API 通道（请配置自有 API Key）；也可点进上方切换 Gemini、Anthropic 或 Antigravity 内置通道。"
                }
            }
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable {
                            haptic.light()
                            onOpenEngineSettings()
                        }
                        .padding(horizontal = 16.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        text = when (L10n.currentLang) {
                            L10n.AppLang.EN -> "Inference Engine"
                            L10n.AppLang.JA -> "推論エンジン"
                            L10n.AppLang.TR -> "Çıkarım Motoru"
                            L10n.AppLang.VI -> "Công cụ suy luận"
                            L10n.AppLang.KO -> "추론 엔진"
                            L10n.AppLang.PT_BR -> "Motor de Inferência"
                            L10n.AppLang.RU -> "Движок инференса"
                            L10n.AppLang.ES -> "Motor de inferencia"
                            L10n.AppLang.DE -> "Inferenz-Engine"
                            L10n.AppLang.FR -> "Moteur d'inférence"
                            L10n.AppLang.ID -> "Mesin Inferensi"
                            L10n.AppLang.TH -> "เอนจินประมวลผล"
                            L10n.AppLang.IT -> "Motore di inferenza"
                            L10n.AppLang.PL -> "Silnik wnioskowania"
                            L10n.AppLang.AR -> "محرك الاستدلال"
                            L10n.AppLang.UK -> "Рушій інференсу"
                            L10n.AppLang.HE -> "מנוע הסקה"
                            L10n.AppLang.MS -> "Enjin Inferens"
                            L10n.AppLang.ZH_HANT -> "推論引擎"
                            L10n.AppLang.ZH -> "推理引擎"
                        },
                        color = colors.textPrimary,
                        fontSize = 14.5.sp,
                        fontWeight = FontWeight.Medium,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false)
                    )
                    Spacer(modifier = Modifier.width(12.dp))
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                    ) {
                        Text(
                            text = com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status),
                            color = if (status.usingCustomEngine) colors.accentIndigo else colors.textSecondary,
                            fontSize = 13.5.sp,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.widthIn(max = 170.dp)
                        )
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                            contentDescription = null,
                            tint = colors.textMuted,
                            modifier = Modifier.size(18.dp)
                        )
                    }
                }
            }
        }

        Spacer(modifier = Modifier.height(16.dp))
    }

    if (showHooksDialog) {
        LifecycleHooksSettingsDialog(
            onCountUpdated = { c -> hooksCount = c },
            onDismiss = { showHooksDialog = false }
        )
    }
}

@Composable
private fun SmartTranslationSubpageContent(
    status: com.antigravity.mobile.data.service.AIAssistStatusPayload,
    syncError: String?,
    isPaired: Boolean,
    onSyncError: (String?) -> Unit,
    onOpenTranslateEngineSettings: () -> Unit,
    onOpenTranslationLogs: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val scope = rememberCoroutineScope()
    val localeKey = LocalConfiguration.current.locales.toLanguageTags()
    val devLang = remember(L10n.getLanguagePreference(), localeKey) {
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.current()
    }
    val prefs = status.prefs
    val trEnabled = isPaired && status.effectiveTranslateAvailable

    val translationSectionHeader = when (devLang.kind) {
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SIMPLIFIED_CHINESE -> "智能翻译"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TRADITIONAL_CHINESE -> "智慧翻譯"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.JAPANESE -> "スマート翻訳"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TURKISH -> "Akıllı Çeviri"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.VIETNAMESE -> "Dịch thông minh"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.KOREAN -> "스마트 번역"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.PORTUGUESE_BR -> "Tradução Inteligente"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.RUSSIAN -> "Умный перевод"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SPANISH -> "Traducción inteligente"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.GERMAN -> "Smarte Übersetzung"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.FRENCH -> "Traduction intelligente"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.INDONESIAN -> "Terjemahan Cerdas"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.THAI -> "แปลอัจฉริยะ"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ITALIAN -> "Traduzione intelligente"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.POLISH -> "Inteligentne tłumaczenie"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ARABIC -> "الترجمة الذكية"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.UKRAINIAN -> "Розумний переклад"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.HEBREW -> "תרגום חכם"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.MALAY -> "Terjemahan Pintar"
        else -> "Smart Translation"
    }
    val titleToggleLabel = when (devLang.kind) {
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SIMPLIFIED_CHINESE -> "会话标题翻译"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TRADITIONAL_CHINESE -> "對話標題翻譯"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.JAPANESE -> "会話タイトルの翻訳"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TURKISH -> "Sohbet Başlığı Çevirisi"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.VIETNAMESE -> "Dịch tiêu đề trò chuyện"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.KOREAN -> "대화 제목 번역"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.PORTUGUESE_BR -> "Tradução de Título da Conversa"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.RUSSIAN -> "Перевод заголовков чатов"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SPANISH -> "Traducción de títulos de chat"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.GERMAN -> "Chat-Titel übersetzen"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.FRENCH -> "Traduction des titres"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.INDONESIAN -> "Terjemah Judul Percakapan"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.THAI -> "แปลชื่อการสนทนา"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ITALIAN -> "Traduzione titoli chat"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.POLISH -> "Tłumaczenie tytułów czatów"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ARABIC -> "ترجمة عناوين المحادثات"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.UKRAINIAN -> "Переклад заголовків чатів"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.HEBREW -> "תרגום כותרות שיחות"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.MALAY -> "Terjemahan Tajuk Sembang"
        else -> "Conversation Title Translation"
    }
    val titleToggleSubtitle = when (devLang.kind) {
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SIMPLIFIED_CHINESE -> "新会话生成英文标题后自动翻译为简体中文并覆盖"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TRADITIONAL_CHINESE -> "新對話產生英文標題後自動翻譯為繁體中文並覆寫"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.JAPANESE -> "新しい会話の英語タイトルを日本語に自動翻訳して上書き"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TURKISH -> "Yeni sohbetlerin İngilizce başlıklarını otomatik olarak Türkçeye çevirir"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.VIETNAMESE -> "Tự động dịch tiêu đề tiếng Anh của phiên mới sang tiếng Việt"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.KOREAN -> "새 대화의 영어 제목을 한국어로 자동 번역하여 덮어씁니다"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.PORTUGUESE_BR -> "Traduz automaticamente títulos em inglês de novas conversas para português"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.RUSSIAN -> "Автоперевод новых английских заголовков чатов на русский"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SPANISH -> "Traduce automáticamente al español los títulos en inglés de nuevos chats"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.GERMAN -> "Übersetzt neue englische Chat-Titel automatisch ins Deutsche"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.FRENCH -> "Traduit automatiquement en français les nouveaux titres anglais"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.INDONESIAN -> "Otomatis menerjemahkan judul bahasa Inggris obrolan baru ke Bahasa Indonesia"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.THAI -> "แปลชื่อการสนทนาภาษาอังกฤษของแชทใหม่เป็นภาษาไทยอัตโนมัติ"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ITALIAN -> "Traduce automaticamente in italiano i nuovi titoli in inglese"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.POLISH -> "Automatycznie tłumaczy angielskie tytuły nowych czatów na polski"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ARABIC -> "ترجمة العناوين الإنجليزية للمحادثات الجديدة تلقائياً إلى العربية"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.UKRAINIAN -> "Автопереклад нових англійських заголовків чатів українською"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.HEBREW -> "תרגום אוטומטי לעברית של כותרות באנגלית בשיחות חדשות"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.MALAY -> "Terjemah automatik tajuk bahasa Inggeris sembang baharu ke Bahasa Melayu"
        else -> "Auto-translate new English titles into ${devLang.englishDisplayName}"
    }
    val chapterToggleLabel = when (devLang.kind) {
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SIMPLIFIED_CHINESE -> "导轨标题翻译"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TRADITIONAL_CHINESE -> "大綱標題翻譯"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.JAPANESE -> "アウトライン見出しの翻訳"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TURKISH -> "Anahat Bölüm Çevirisi"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.VIETNAMESE -> "Dịch tiêu đề chương"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.KOREAN -> "개요 목차 번역"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.PORTUGUESE_BR -> "Tradução de Capítulos do Índice"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.RUSSIAN -> "Перевод разделов оглавления"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SPANISH -> "Traducción de capítulos del índice"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.GERMAN -> "Gliederungsabschnitte übersetzen"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.FRENCH -> "Traduction du plan"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.INDONESIAN -> "Terjemah Bab Kerangka"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.THAI -> "แปลหัวข้อโครงร่าง"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ITALIAN -> "Traduzione capitoli struttura"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.POLISH -> "Tłumaczenie rozdziałów spisu"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ARABIC -> "ترجمة فصول الفهرس"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.UKRAINIAN -> "Переклад розділів змісту"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.HEBREW -> "תרגום פרקי המתווה"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.MALAY -> "Terjemahan Bab Rangka"
        else -> "Outline Chapter Translation"
    }
    val chapterToggleSubtitle = when (devLang.kind) {
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SIMPLIFIED_CHINESE -> "打开对话大纲时将英文章节标题翻译为简体中文"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TRADITIONAL_CHINESE -> "開啟對話大綱時將英文章節標題翻譯為繁體中文"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.JAPANESE -> "会話アウトラインを開いた時に英語の見出しを日本語に翻訳"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TURKISH -> "Sohbet anahattı açıldığında İngilizce bölüm başlıklarını Türkçeye çevirir"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.VIETNAMESE -> "Dịch tiêu đề chương tiếng Anh sang tiếng Việt khi mở mục lục"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.KOREAN -> "대화 개요를 열 때 영어 챕터 제목을 한국어로 번역해요"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.PORTUGUESE_BR -> "Traduz títulos de capítulos em inglês para português ao abrir o índice"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.RUSSIAN -> "Переводит английские названия разделов на русский при открытии оглавления"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SPANISH -> "Traduce los títulos de capítulos en inglés al español al abrir el índice"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.GERMAN -> "Übersetzt englische Kapiteltitel beim Öffnen der Gliederung ins Deutsche"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.FRENCH -> "Traduit en français les titres de sections anglais à l'ouverture du plan"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.INDONESIAN -> "Menerjemahkan judul bab bahasa Inggris ke Bahasa Indonesia saat membuka kerangka"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.THAI -> "แปลหัวข้อบทภาษาอังกฤษเป็นภาษาไทยเมื่อเปิดโครงร่างการสนทนา"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ITALIAN -> "Traduce in italiano i titoli dei capitoli in inglese aprendo la struttura"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.POLISH -> "Tłumaczy angielskie tytuły rozdziałów na polski po otwarciu spisu"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ARABIC -> "ترجمة عناوين الفصول الإنجليزية إلى العربية عند فتح الفهرس"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.UKRAINIAN -> "Перекладає англійські заголовки розділів українською під час відкриття змісту"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.HEBREW -> "תרגום כותרות פרקים באנגלית לעברית בעת פתיחת המתווה"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.MALAY -> "Terjemah tajuk bab bahasa Inggeris ke Bahasa Melayu apabila membuka rangka"
        else -> "Translate English chapter titles into ${devLang.englishDisplayName} when opening the outline"
    }
    val liveStatusToggleLabel = when (devLang.kind) {
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SIMPLIFIED_CHINESE -> "实时状态翻译"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TRADITIONAL_CHINESE -> "即時狀態翻譯"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.JAPANESE -> "リアルタイム状況の翻訳"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TURKISH -> "Canlı Durum Çevirisi"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.VIETNAMESE -> "Dịch trạng thái trực tiếp"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.KOREAN -> "실시간 상태 번역"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.PORTUGUESE_BR -> "Tradução de Status ao Vivo"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.RUSSIAN -> "Перевод живого статуса"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SPANISH -> "Traducción de estado en vivo"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.GERMAN -> "Live-Status übersetzen"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.FRENCH -> "Traduction du statut en direct"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.INDONESIAN -> "Terjemah Status Langsung"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.THAI -> "แปลสถานะเรียลไทม์"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ITALIAN -> "Traduzione stato in tempo reale"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.POLISH -> "Tłumaczenie statusu na żywo"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ARABIC -> "ترجمة الحالة المباشرة"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.UKRAINIAN -> "Переклад живого статусу"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.HEBREW -> "תרגום סטטוס בזמן אמת"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.MALAY -> "Terjemahan Status Langsung"
        else -> "Live Status Translation"
    }
    val liveStatusToggleSubtitle = when (devLang.kind) {
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SIMPLIFIED_CHINESE -> "将执行中的英文状态摘要与步骤清单翻译为简体中文"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TRADITIONAL_CHINESE -> "將執行中的英文狀態摘要與步驟清單翻譯為繁體中文"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.JAPANESE -> "実行中の英語ステータスとステップ一覧を日本語に翻訳"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TURKISH -> "Çalışan İngilizce durum özetini ve adım listelerini Türkçeye çevirir"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.VIETNAMESE -> "Dịch trạng thái đang chạy và danh sách bước tiếng Anh sang tiếng Việt"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.KOREAN -> "실행 중인 영어 상태 요약과 단계 목록을 한국어로 번역해요"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.PORTUGUESE_BR -> "Traduz o status ao vivo e listas de etapas em inglês para português"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.RUSSIAN -> "Переводит живой статус выполнения и список шагов на русский"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SPANISH -> "Traduce el estado en vivo y las listas de pasos al español"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.GERMAN -> "Übersetzt Live-Status und Schrittlisten ins Deutsche"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.FRENCH -> "Traduit en français le statut en cours et la liste d'étapes"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.INDONESIAN -> "Menerjemahkan status langsung dan daftar langkah ke Bahasa Indonesia"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.THAI -> "แปลสรุปสถานะและรายการขั้นตอนที่กำลังทำงานเป็นภาษาไทย"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ITALIAN -> "Traduce in italiano lo stato attivo e le checklist dei passaggi"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.POLISH -> "Tłumaczy bieżący status pracy i listy kroków na polski"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ARABIC -> "ترجمة حالة التنفيذ المباشرة وقوائم الخطوات إلى العربية"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.UKRAINIAN -> "Перекладає поточний статус виконання та списки кроків українською"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.HEBREW -> "תרגום סטטוס עבודה בזמן אמת ורשימות שלבים לעברית"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.MALAY -> "Terjemah status kerja langsung dan senarai semak langkah ke Bahasa Melayu"
        else -> "Translate live working status and step checklists into ${devLang.englishDisplayName}"
    }
    val stepDetailToggleLabel = when (devLang.kind) {
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SIMPLIFIED_CHINESE -> "执行步骤翻译"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TRADITIONAL_CHINESE -> "執行步驟翻譯"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.JAPANESE -> "実行ステップの翻訳"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TURKISH -> "Çalıştırma Adımı Çevirisi"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.VIETNAMESE -> "Dịch chi tiết bước chạy"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.KOREAN -> "실행 단계 번역"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.PORTUGUESE_BR -> "Tradução de Etapas de Execução"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.RUSSIAN -> "Перевод шагов выполнения"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SPANISH -> "Traducción de pasos de ejecución"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.GERMAN -> "Ausführungsschritte übersetzen"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.FRENCH -> "Traduction des étapes"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.INDONESIAN -> "Terjemah Langkah Eksekusi"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.THAI -> "แปลขั้นตอนการทำงาน"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ITALIAN -> "Traduzione passaggi"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.POLISH -> "Tłumaczenie kroków wykonania"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ARABIC -> "ترجمة خطوات التنفيذ"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.UKRAINIAN -> "Переклад кроків виконання"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.HEBREW -> "תרגום שלבי ביצוע"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.MALAY -> "Terjemahan Langkah Pelaksanaan"
        else -> "Execution Step Translation"
    }
    val stepDetailToggleSubtitle = when (devLang.kind) {
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SIMPLIFIED_CHINESE -> "展开执行步骤与思考过程时将英文内容翻译为简体中文"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TRADITIONAL_CHINESE -> "展開執行步驟與思考過程時將英文內容翻譯為繁體中文"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.JAPANESE -> "実行ステップや思考プロセスを展開した時に英語内容を日本語に翻訳"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TURKISH -> "Adımlar ve düşünce süreçleri açıldığında İngilizce detayları Türkçeye çevirir"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.VIETNAMESE -> "Dịch nội dung tiếng Anh sang tiếng Việt khi mở rộng bước chạy và suy luận"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.KOREAN -> "실행 단계와 사고 과정을 펼칠 때 영어 내용을 한국어로 번역해요"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.PORTUGUESE_BR -> "Traduz detalhes em inglês para português ao expandir etapas e pensamentos"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.RUSSIAN -> "Переводит английские детали на русский при раскрытии шагов и размышлений"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SPANISH -> "Traduce detalles en inglés al español al expandir pasos y razonamientos"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.GERMAN -> "Übersetzt englische Details beim Aufklappen von Schritten & Gedanken ins Deutsche"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.FRENCH -> "Traduit en français les détails anglais à l'ouverture des étapes et réflexions"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.INDONESIAN -> "Menerjemahkan detail bahasa Inggris ke Bahasa Indonesia saat membuka langkah dan penalaran"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.THAI -> "แปลเนื้อหาภาษาอังกฤษเป็นภาษาไทยเมื่อกางรายละเอียดขั้นตอนและกระบวนการคิด"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ITALIAN -> "Traduce in italiano i dettagli in inglese aprendo passaggi e ragionamenti"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.POLISH -> "Tłumaczy angielskie szczegóły na polski po rozwinięciu kroków i przemyśleń"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ARABIC -> "ترجمة التفاصيل الإنجليزية إلى العربية عند توسيع الخطوات والأفكار"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.UKRAINIAN -> "Перекладає англійські деталі українською під час розгортання кроків і міркувань"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.HEBREW -> "תרגום פרטים באנגלית לעברית בעת הרחבת שלבים ותהליכי חשיבה"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.MALAY -> "Terjemah butiran bahasa Inggeris ke Bahasa Melayu apabila mengembangkan langkah dan pemikiran"
        else -> "Translate English details into ${devLang.englishDisplayName} when expanding steps and thoughts"
    }
    val swarmToggleLabel = when (devLang.kind) {
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SIMPLIFIED_CHINESE -> "蜂群界面翻译"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TRADITIONAL_CHINESE -> "蜂群介面翻譯"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.JAPANESE -> "スウォーム画面の翻訳"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TURKISH -> "Swarm Arayüzü Çevirisi"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.VIETNAMESE -> "Dịch bảng Swarm"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.KOREAN -> "스웜 보드 번역"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.PORTUGUESE_BR -> "Tradução do Quadro Swarm"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.RUSSIAN -> "Перевод доски Swarm"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SPANISH -> "Traducción del tablero Swarm"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.GERMAN -> "Swarm-Board übersetzen"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.FRENCH -> "Traduction du tableau Swarm"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.INDONESIAN -> "Terjemah Papan Swarm"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.THAI -> "แปลบอร์ด Swarm"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ITALIAN -> "Traduzione bacheca Swarm"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.POLISH -> "Tłumaczenie tablicy Swarm"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ARABIC -> "ترجمة لوحة Swarm"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.UKRAINIAN -> "Переклад дошки Swarm"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.HEBREW -> "תרגום לוח Swarm"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.MALAY -> "Terjemahan Papan Swarm"
        else -> "Swarm Board Translation"
    }
    val swarmToggleSubtitle = when (devLang.kind) {
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SIMPLIFIED_CHINESE -> "打开蜂群看板时将英文标题、目标、工作流主题、状态与协作板消息翻译为简体中文"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TRADITIONAL_CHINESE -> "開啟蜂群看板時將英文標題、目標、工作流主題、狀態與協作板訊息翻譯為繁體中文"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.JAPANESE -> "スウォームボードの英語タイトル・目標・スレッド・状況・ボード投稿を日本語に翻訳"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TURKISH -> "Swarm panosundaki İngilizce başlıkları, hedefleri, akışları, durumları ve pano mesajlarını Türkçeye çevirir"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.VIETNAMESE -> "Dịch tiêu đề, mục tiêu, luồng, trạng thái và bài đăng trên bảng Swarm sang tiếng Việt"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.KOREAN -> "스웜 보드의 영어 제목, 목표, 스레드, 상태 및 보드 게시물을 한국어로 번역해요"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.PORTUGUESE_BR -> "Traduz títulos, objetivos, fluxos, status e postagens do quadro Swarm para português"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.RUSSIAN -> "Переводит заголовки, цели, ветки, статусы и сообщения доски Swarm на русский"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SPANISH -> "Traduce títulos, objetivos, hilos, estados y mensajes del tablero Swarm al español"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.GERMAN -> "Übersetzt Titel, Ziele, Threads, Status und Beiträge des Swarm-Boards ins Deutsche"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.FRENCH -> "Traduit en français les titres, objectifs, fils, statuts et messages du tableau Swarm"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.INDONESIAN -> "Menerjemahkan judul, tujuan, utas, status, dan kiriman papan Swarm ke Bahasa Indonesia"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.THAI -> "แปลชื่อ เป้าหมาย เธรด สถานะ และข้อความบนบอร์ด Swarm เป็นภาษาไทย"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ITALIAN -> "Traduce in italiano titoli, obiettivi, thread, stati e post della bacheca Swarm"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.POLISH -> "Tłumaczy tytuły, cele, wątki, statusy i wpisy tablicy Swarm na polski"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ARABIC -> "ترجمة عناوين Swarm والأهداف والموضوعات والحالات ومنشورات اللوحة إلى العربية"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.UKRAINIAN -> "Перекладає заголовки, цілі, гілки, статуси та дописи дошки Swarm українською"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.HEBREW -> "תרגום כותרות, יעדים, שרשורים, סטטוסים ופרסומי לוח Swarm לעברית"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.MALAY -> "Terjemah tajuk, matlamat, bebenang, status dan hantaran papan Swarm ke Bahasa Melayu"
        else -> "Translate English swarm titles, goals, threads, statuses, and board posts into ${devLang.englishDisplayName}"
    }
    val voiceSummaryToggleLabel = when (devLang.kind) {
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SIMPLIFIED_CHINESE -> "通话摘要翻译"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TRADITIONAL_CHINESE -> "通話摘要翻譯"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.JAPANESE -> "通話要約の翻訳"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TURKISH -> "Arama Özeti Çevirisi"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.VIETNAMESE -> "Dịch tóm tắt cuộc gọi"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.KOREAN -> "통화 요약 번역"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.PORTUGUESE_BR -> "Tradução do Resumo da Chamada"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.RUSSIAN -> "Перевод сводки звонка"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SPANISH -> "Traducción del resumen de llamada"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.GERMAN -> "Anrufzusammenfassung übersetzen"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.FRENCH -> "Traduction du résumé d'appel"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.INDONESIAN -> "Terjemahan Ringkasan Panggilan"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.THAI -> "แปลสรุปการโทร"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ITALIAN -> "Traduzione riepilogo chiamata"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.POLISH -> "Tłumaczenie podsumowania rozmowy"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ARABIC -> "ترجمة ملخص المكالمة"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.UKRAINIAN -> "Переклад підсумку дзвінка"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.HEBREW -> "תרגום סיכום שיחה"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.MALAY -> "Terjemahan Ringkasan Panggilan"
        else -> "Call Summary Translation"
    }
    val voiceSummaryToggleSubtitle = when (devLang.kind) {
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SIMPLIFIED_CHINESE -> "展开语音通话气泡时将英文通话摘要翻译为简体中文"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TRADITIONAL_CHINESE -> "展開語音通話氣泡時將英文通話摘要翻譯為繁體中文"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.JAPANESE -> "音声通話バブルを展開した時に英語の通話要約を日本語に翻訳"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TURKISH -> "Sesli arama balonu genişletildiğinde İngilizce arama özetini Türkçeye çevirir"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.VIETNAMESE -> "Dịch tóm tắt cuộc gọi thoại tiếng Anh sang tiếng Việt khi mở rộng bong bóng cuộc gọi"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.KOREAN -> "음성 통화 말풍선을 펼칠 때 영어 통화 요약을 한국어로 번역해요"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.PORTUGUESE_BR -> "Traduz o resumo em inglês da chamada de voz para português ao expandir o balão"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.RUSSIAN -> "Переводит английскую сводку голосового звонка на русский при раскрытии карточки"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SPANISH -> "Traduce al español el resumen en inglés de la llamada de voz al expandir la burbuja"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.GERMAN -> "Übersetzt die englische Anrufzusammenfassung beim Aufklappen der Sprachblase ins Deutsche"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.FRENCH -> "Traduit en français le résumé anglais de l'appel vocal lors du dépliage de la bulle"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.INDONESIAN -> "Terjemahkan ringkasan panggilan suara bahasa Inggris ke Bahasa Indonesia saat membuka gelembung panggilan"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.THAI -> "แปลสรุปการโทรด้วยเสียงภาษาอังกฤษเป็นภาษาไทยเมื่อกดขยายการ์ดการโทร"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ITALIAN -> "Traduce in italiano il riepilogo in inglese della chiamata vocale quando espandi la bolla"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.POLISH -> "Tłumaczy angielskie podsumowanie rozmowy głosowej na polski po rozwinięciu dymka"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ARABIC -> "ترجمة ملخص المكالمة الصوتية الإنجليزي إلى العربية عند توسيع فقاعة المكالمة"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.UKRAINIAN -> "Перекладає англійський підсумок голосового дзвінка українською під час розгортання картки"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.HEBREW -> "תרגום סיכום השיחה הקולית באנגלית לעברית בעת הרחבת בועת השיחה"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.MALAY -> "Terjemah ringkasan panggilan suara bahasa Inggeris ke Bahasa Melayu apabila mengembangkan gelembung panggilan"
        else -> "Translate English voice call summaries into ${devLang.englishDisplayName} when expanding a voice call bubble"
    }
    val translationSectionFooter = when (devLang.kind) {
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SIMPLIFIED_CHINESE -> "会话标题翻译仅覆盖开启后的新会话，不改动已有会话；其余翻译仅在客户端展示译文，不修改桌面端原始记录。"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TRADITIONAL_CHINESE -> "對話標題翻譯僅覆寫開啟後的新對話，不改動既有對話；其餘翻譯僅在用戶端顯示譯文，不修改電腦端原始記錄。"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.JAPANESE -> "会話タイトル翻訳はオン後の新しい会話のみ上書き同期されます（既存会話は変更しません）。その他の翻訳は表示のみで、元の記録は保持されます。"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TURKISH -> "Başlık çevirisi yalnızca açıldıktan sonraki yeni sohbetleri günceller, mevcut sohbetlere dokunmaz. Diğer çeviriler yalnızca görüntüleme amaçlıdır."
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.VIETNAMESE -> "Dịch tiêu đề chỉ áp dụng cho phiên mới từ khi bật, không thay đổi phiên cũ. Các bản dịch khác chỉ để hiển thị trên ứng dụng."
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.KOREAN -> "제목 번역은 활성화 이후 새 대화에만 적용되며 기존 대화는 변경하지 않아요. 기타 번역은 화면 표시 전용이에요."
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.PORTUGUESE_BR -> "A tradução de títulos atualiza apenas novas conversas sem alterar as existentes. As demais traduções são apenas para exibição."
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.RUSSIAN -> "Перевод заголовков применяется только к новым чатам без изменения существующих. Остальные переводы предназначены только для отображения."
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SPANISH -> "La traducción de títulos actualiza solo los chats nuevos sin modificar los existentes. Las demás traducciones son solo para visualización."
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.GERMAN -> "Die Titelübersetzung gilt nur für neue Chats und ändert bestehende nicht. Alle anderen Übersetzungen dienen nur der Anzeige."
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.FRENCH -> "La traduction des titres s'applique uniquement aux nouvelles discussions sans modifier les existantes. Les autres traductions sont uniquement à l'affichage."
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.INDONESIAN -> "Terjemah judul hanya berlaku untuk percakapan baru tanpa mengubah yang sudah ada. Terjemahan lainnya hanya untuk tampilan."
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.THAI -> "การแปลชื่อแชทมีผลเฉพาะการสนทนาใหม่โดยไม่แก้ของเดิม ส่วนการแปลอื่นใช้เพื่อแสดงผลเท่านั้น"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ITALIAN -> "La traduzione dei titoli si applica solo alle nuove chat senza modificare quelle esistenti. Le altre traduzioni sono solo per la visualizzazione."
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.POLISH -> "Tłumaczenie tytułów dotyczy tylko nowych czatów bez zmiany istniejących. Pozostałe tłumaczenia służą wyłącznie do wyświetlania."
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ARABIC -> "تُطبَّق ترجمة العناوين على المحادثات الجديدة فقط دون تعديل السابقة. أما الترجمات الأخرى فللعرض فقط."
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.UKRAINIAN -> "Переклад заголовків застосовується лише до нових чатів без зміни наявних. Інші переклади призначені лише для відображення."
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.HEBREW -> "תרגום כותרות חל רק על שיחות חדשות מבלי לשנות קיימות. שאר התרגומים הם לתצוגה בלבד."
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.MALAY -> "Terjemahan tajuk hanya mengemas kini sembang baharu tanpa mengubah sembang sedia ada. Terjemahan lain hanya untuk paparan."
        else -> "Title translation overwrites new conversations going forward without modifying existing ones. Other translations are display-only."
    }

    fun applyPatch(optimistic: com.antigravity.mobile.data.service.AIAssistPrefsPayload, patch: kotlinx.serialization.json.JsonObject) {
        val prev = prefs
        com.antigravity.mobile.data.service.AIAssistCache.updatePrefs(optimistic)
        onSyncError(null)
        if (!isPaired) return
        scope.launch {
            val res = ApiClient.defaultInstance?.patchAIAssistPrefs(patch)
            if (res != null && res.isSuccess) {
                com.antigravity.mobile.data.service.AIAssistCache.update(res.getOrThrow())
            } else {
                com.antigravity.mobile.data.service.AIAssistCache.updatePrefs(prev)
                onSyncError(
                    when (L10n.currentLang) {
                        L10n.AppLang.EN -> "Sync failed. Check gateway connection."
                        L10n.AppLang.JA -> "同期に失敗しました。接続を確認してください。"
                        L10n.AppLang.TR -> "Eşitleme başarısız. Ağ geçidi bağlantısını kontrol edin."
                        L10n.AppLang.VI -> "Đồng bộ thất bại. Hãy kiểm tra kết nối Gateway."
                        L10n.AppLang.KO -> "동기화에 실패했어요. 게이트웨이 연결을 확인해 주세요."
                        L10n.AppLang.PT_BR -> "Falha ao sincronizar. Verifique a conexão com o gateway."
                        L10n.AppLang.RU -> "Ошибка синхронизации. Проверьте подключение к шлюзу."
                        L10n.AppLang.ES -> "Error al sincronizar. Verifica la conexión con el gateway."
                        L10n.AppLang.DE -> "Sync fehlgeschlagen. Gateway-Verbindung prüfen."
                        L10n.AppLang.FR -> "Échec de synchronisation. Vérifiez la connexion au gateway."
                        L10n.AppLang.ID -> "Sinkronisasi gagal. Periksa koneksi gateway."
                        L10n.AppLang.TH -> "ซิงก์ไม่สำเร็จ โปรดตรวจสอบการเชื่อมต่อเกตเวย์"
                        L10n.AppLang.IT -> "Sincronizzazione non riuscita. Verifica la connessione al gateway."
                        L10n.AppLang.PL -> "Synchronizacja nie powiodła się. Sprawdź połączenie z bramką."
                        L10n.AppLang.AR -> "فشلت المزامنة. تحقّق من الاتصال بالبوابة."
                        L10n.AppLang.UK -> "Помилка синхронізації. Перевірте підключення до шлюзу."
                        L10n.AppLang.HE -> "הסנכרון נכשל. בדוק את החיבור ל-Gateway."
                        L10n.AppLang.MS -> "Penyegerakan gagal. Semak sambungan get laluan."
                        L10n.AppLang.ZH_HANT -> "同步失敗，請檢查閘道連線"
                        L10n.AppLang.ZH -> "同步失败，请检查网关连接"
                    }
                )
            }
        }
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 16.dp, vertical = 14.dp)
            .navigationBarsPadding(),
        verticalArrangement = Arrangement.spacedBy(20.dp)
    ) {
        SettingsSection(
            title = translationSectionHeader,
            footer = translationSectionFooter
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                CompactSubpageToggleRow(
                    title = titleToggleLabel,
                    subtitle = titleToggleSubtitle,
                    checked = prefs.titleTranslateEnabled,
                    enabled = trEnabled,
                    onCheckedChange = { enabled ->
                        haptic.light()
                        val next = if (enabled && !devLang.isEnglish) {
                            prefs.copy(
                                titleTranslateEnabled = true,
                                titleTranslateLang = devLang.bcp47Tag,
                                titleTranslateLangName = devLang.englishDisplayName
                            )
                        } else {
                            prefs.copy(titleTranslateEnabled = enabled)
                        }
                        val patch = buildJsonObject {
                            put("titleTranslateEnabled", enabled)
                            if (enabled && !devLang.isEnglish) {
                                put("titleTranslateLang", devLang.bcp47Tag)
                                put("titleTranslateLangName", devLang.englishDisplayName)
                            }
                        }
                        applyPatch(next, patch)
                    }
                )

                HorizontalDivider(color = colors.separator.copy(alpha = 0.35f), thickness = 0.5.dp, modifier = Modifier.padding(start = 16.dp))

                CompactSubpageToggleRow(
                    title = chapterToggleLabel,
                    subtitle = chapterToggleSubtitle,
                    checked = prefs.chapterTitleTranslateEnabled,
                    enabled = trEnabled,
                    onCheckedChange = { enabled ->
                        haptic.light()
                        val next = if (enabled && !devLang.isEnglish) {
                            prefs.copy(
                                chapterTitleTranslateEnabled = true,
                                titleTranslateLang = devLang.bcp47Tag,
                                titleTranslateLangName = devLang.englishDisplayName
                            )
                        } else {
                            prefs.copy(chapterTitleTranslateEnabled = enabled)
                        }
                        val patch = buildJsonObject {
                            put("chapterTitleTranslateEnabled", enabled)
                            if (enabled && !devLang.isEnglish) {
                                put("titleTranslateLang", devLang.bcp47Tag)
                                put("titleTranslateLangName", devLang.englishDisplayName)
                            }
                        }
                        applyPatch(next, patch)
                    }
                )

                HorizontalDivider(color = colors.separator.copy(alpha = 0.35f), thickness = 0.5.dp, modifier = Modifier.padding(start = 16.dp))

                CompactSubpageToggleRow(
                    title = liveStatusToggleLabel,
                    subtitle = liveStatusToggleSubtitle,
                    checked = prefs.liveStatusTranslateEnabled,
                    enabled = trEnabled,
                    onCheckedChange = { enabled ->
                        haptic.light()
                        val next = if (enabled && !devLang.isEnglish) {
                            prefs.copy(
                                focusTranslateEnabled = true,
                                stepPlanTranslateEnabled = true,
                                titleTranslateLang = devLang.bcp47Tag,
                                titleTranslateLangName = devLang.englishDisplayName
                            )
                        } else {
                            prefs.copy(
                                focusTranslateEnabled = enabled,
                                stepPlanTranslateEnabled = enabled
                            )
                        }
                        val patch = buildJsonObject {
                            put("focusTranslateEnabled", enabled)
                            put("stepPlanTranslateEnabled", enabled)
                            if (enabled && !devLang.isEnglish) {
                                put("titleTranslateLang", devLang.bcp47Tag)
                                put("titleTranslateLangName", devLang.englishDisplayName)
                            }
                        }
                        applyPatch(next, patch)
                    }
                )

                HorizontalDivider(color = colors.separator.copy(alpha = 0.35f), thickness = 0.5.dp, modifier = Modifier.padding(start = 16.dp))

                CompactSubpageToggleRow(
                    title = stepDetailToggleLabel,
                    subtitle = stepDetailToggleSubtitle,
                    checked = prefs.stepDetailTranslateEnabled,
                    enabled = trEnabled,
                    onCheckedChange = { enabled ->
                        haptic.light()
                        val next = if (enabled && !devLang.isEnglish) {
                            prefs.copy(
                                stepDetailTranslateEnabled = true,
                                titleTranslateLang = devLang.bcp47Tag,
                                titleTranslateLangName = devLang.englishDisplayName
                            )
                        } else {
                            prefs.copy(stepDetailTranslateEnabled = enabled)
                        }
                        val patch = buildJsonObject {
                            put("stepDetailTranslateEnabled", enabled)
                            if (enabled && !devLang.isEnglish) {
                                put("titleTranslateLang", devLang.bcp47Tag)
                                put("titleTranslateLangName", devLang.englishDisplayName)
                            }
                        }
                        applyPatch(next, patch)
                    }
                )

                HorizontalDivider(color = colors.separator.copy(alpha = 0.35f), thickness = 0.5.dp, modifier = Modifier.padding(start = 16.dp))

                CompactSubpageToggleRow(
                    title = swarmToggleLabel,
                    subtitle = swarmToggleSubtitle,
                    checked = prefs.swarmTranslateEnabled,
                    enabled = trEnabled,
                    onCheckedChange = { enabled ->
                        haptic.light()
                        val next = if (enabled && !devLang.isEnglish) {
                            prefs.copy(
                                swarmTranslateEnabled = true,
                                titleTranslateLang = devLang.bcp47Tag,
                                titleTranslateLangName = devLang.englishDisplayName
                            )
                        } else {
                            prefs.copy(swarmTranslateEnabled = enabled)
                        }
                        val patch = buildJsonObject {
                            put("swarmTranslateEnabled", enabled)
                            if (enabled && !devLang.isEnglish) {
                                put("titleTranslateLang", devLang.bcp47Tag)
                                put("titleTranslateLangName", devLang.englishDisplayName)
                            }
                        }
                        applyPatch(next, patch)
                    }
                )

                HorizontalDivider(color = colors.separator.copy(alpha = 0.35f), thickness = 0.5.dp, modifier = Modifier.padding(start = 16.dp))

                CompactSubpageToggleRow(
                    title = voiceSummaryToggleLabel,
                    subtitle = voiceSummaryToggleSubtitle,
                    checked = prefs.voiceSummaryTranslateEnabled,
                    enabled = trEnabled,
                    onCheckedChange = { enabled ->
                        haptic.light()
                        val next = if (enabled && !devLang.isEnglish) {
                            prefs.copy(
                                voiceSummaryTranslateEnabled = true,
                                titleTranslateLang = devLang.bcp47Tag,
                                titleTranslateLangName = devLang.englishDisplayName
                            )
                        } else {
                            prefs.copy(voiceSummaryTranslateEnabled = enabled)
                        }
                        val patch = buildJsonObject {
                            put("voiceSummaryTranslateEnabled", enabled)
                            if (enabled && !devLang.isEnglish) {
                                put("titleTranslateLang", devLang.bcp47Tag)
                                put("titleTranslateLangName", devLang.englishDisplayName)
                            }
                        }
                        applyPatch(next, patch)
                    }
                )
            }
        }

        // Translation Inference Channel + Diagnostic Logs section
        SettingsSection(
            title = when (L10n.currentLang) {
                L10n.AppLang.EN -> "Inference Channel"
                L10n.AppLang.JA -> "推論チャネル"
                L10n.AppLang.TR -> "Çıkarım Kanalı"
                L10n.AppLang.VI -> "Kênh suy luận"
                L10n.AppLang.KO -> "추론 채널"
                L10n.AppLang.PT_BR -> "Canal de Inferência"
                L10n.AppLang.RU -> "Канал инференса"
                L10n.AppLang.ES -> "Canal de inferencia"
                L10n.AppLang.DE -> "Inferenz-Kanal"
                L10n.AppLang.FR -> "Canal d'inférence"
                L10n.AppLang.ID -> "Saluran Inferensi"
                L10n.AppLang.TH -> "ช่องทางประมวลผล"
                L10n.AppLang.IT -> "Canale di inferenza"
                L10n.AppLang.PL -> "Kanał wnioskowania"
                L10n.AppLang.AR -> "قناة الاستدلال"
                L10n.AppLang.UK -> "Канал інференсу"
                L10n.AppLang.HE -> "ערוץ הסקה"
                L10n.AppLang.MS -> "Saluran Inferens"
                L10n.AppLang.ZH_HANT -> "推論通道"
                L10n.AppLang.ZH -> "推理通道"
            },
            footer = syncError ?: when {
                prefs.translateFollowsPrimary && status.available -> when (L10n.currentLang) {
                    L10n.AppLang.EN -> "Following the primary AI Assist engine (${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}). Tap above to assign a dedicated translation model."
                    L10n.AppLang.JA -> "「AI アシスト」のメインエンジン（${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}）に追従中です。上から専用モデルを指定することもできます。"
                    L10n.AppLang.TR -> "Ana AI Yardım motorunu (${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}) izliyor. Ayrı çeviri modeli için yukarı dokunun."
                    L10n.AppLang.VI -> "Đang theo công cụ chính Trợ lý AI (${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}). Chạm phía trên để chọn mô hình dịch riêng."
                    L10n.AppLang.KO -> "AI 어시스트 기본 엔진(${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)})을 따르고 있어요. 위에서 전용 번역 모델을 지정할 수 있어요."
                    L10n.AppLang.PT_BR -> "Seguindo o motor principal de IA (${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}). Toque acima para um modelo dedicado."
                    L10n.AppLang.RU -> "Используется основной движок ИИ (${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}). Нажмите выше, чтобы выбрать отдельную модель."
                    L10n.AppLang.ES -> "Siguiendo el motor principal de IA (${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}). Toca arriba para elegir un modelo propio."
                    L10n.AppLang.DE -> "Folgt der Haupt-KI-Engine (${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}). Tippe oben für ein eigenes Modell."
                    L10n.AppLang.FR -> "Suit le moteur principal IA (${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}). Touchez ci-dessus pour un modèle dédié."
                    L10n.AppLang.ID -> "Mengikuti mesin utama Asisten AI (${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}). Ketuk di atas untuk model terjemahan khusus."
                    L10n.AppLang.TH -> "กำลังใช้ตามเอนจินหลักผู้ช่วย AI (${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}) แตะด้านบนเพื่อกำหนดโมเดลเฉพาะได้"
                    L10n.AppLang.IT -> "Segue il motore principale AI (${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}). Tocca sopra per un modello dedicato."
                    L10n.AppLang.PL -> "Korzysta z głównego silnika AI (${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}). Stuknij powyżej, aby ustawić osobny model."
                    L10n.AppLang.AR -> "يتبع المحرك الرئيسي لمساعد AI (${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}). اضغط أعلاه لتخصيص نموذج ترجمة منفصل."
                    L10n.AppLang.UK -> "Використовує основний рушій ШІ (${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}). Натисніть вище для окремої моделі."
                    L10n.AppLang.HE -> "עוקב אחר המנוע הראשי של עוזר AI (${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}). הקש למעלה למודל תרגום נפרד."
                    L10n.AppLang.MS -> "Mengikuti enjin utama Pembantu AI (${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}). Ketik di atas untuk model terjemahan khusus."
                    L10n.AppLang.ZH_HANT -> "目前跟隨「智慧輔助」主引擎（${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}），無需重複設定 API Key；亦可點進上方單獨指定翻譯模型。"
                    L10n.AppLang.ZH -> "当前跟随「智能辅助」主引擎（${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}），无需重复配置 API Key；也可点进上方单独指定翻译模型。"
                }
                prefs.translateFollowsPrimary && !status.available -> when (L10n.currentLang) {
                    L10n.AppLang.EN -> "Following the primary AI Assist engine, which is not configured yet. Tap above to configure it or choose a dedicated translation provider."
                    L10n.AppLang.JA -> "メインの AI アシストエンジンに追従中ですが未構成です。上から設定するか専用プロバイダーを選択してください。"
                    L10n.AppLang.TR -> "Ana AI Yardım motoru henüz yapılandırılmadı. Yapılandırmak veya ayrı bir çeviri kanalı seçmek için yukarı dokunun."
                    L10n.AppLang.VI -> "Công cụ chính Trợ lý AI chưa được cấu hình. Chạm phía trên để cấu hình hoặc chọn kênh dịch độc lập."
                    L10n.AppLang.KO -> "AI 어시스트 기본 엔진이 아직 미설정 상태예요. 위를 눌러 기본 엔진을 설정하거나 전용 번역 채널을 선택하세요."
                    L10n.AppLang.PT_BR -> "O motor principal de IA ainda não está configurado. Toque acima para configurá-lo ou escolher um canal dedicado."
                    L10n.AppLang.RU -> "Основной движок ИИ ещё не настроен. Нажмите выше, чтобы настроить его или выбрать отдельный канал."
                    L10n.AppLang.ES -> "El motor principal de IA aún no está configurado. Toca arriba para configurarlo o elegir un canal dedicado."
                    L10n.AppLang.DE -> "Die Haupt-KI-Engine ist noch nicht eingerichtet. Tippe oben, um sie einzurichten oder einen eigenen Kanal zu wählen."
                    L10n.AppLang.FR -> "Le moteur principal IA n'est pas encore configuré. Touchez ci-dessus pour le configurer ou choisir un canal dédié."
                    L10n.AppLang.ID -> "Mesin utama Asisten AI belum dikonfigurasi. Ketuk di atas untuk mengaturnya atau pilih kanal terjemahan mandiri."
                    L10n.AppLang.TH -> "เอนจินหลักผู้ช่วย AI ยังไม่ได้ตั้งค่า แตะด้านบนเพื่อไปตั้งค่าหรือเลือกช่องทางแปลอิสระ"
                    L10n.AppLang.IT -> "Il motore principale AI non è ancora configurato. Tocca sopra per configurarlo o scegliere un canale dedicato."
                    L10n.AppLang.PL -> "Główny silnik AI nie jest skonfigurowany. Stuknij powyżej, aby go skonfigurować lub wybrać osobny kanał."
                    L10n.AppLang.AR -> "المحرك الرئيسي لمساعد AI غير مهيأ بعد. اضغط أعلاه لتهيئته أو اختر قناة ترجمة مستقلة."
                    L10n.AppLang.UK -> "Основний рушій ШІ ще не налаштовано. Натисніть вище, щоб налаштувати його або вибрати окремий канал."
                    L10n.AppLang.HE -> "המנוע הראשי של עוזר AI טרם הוגדר. הקש למעלה כדי להגדיר אותו או לבחור ערוץ תרגום נפרד."
                    L10n.AppLang.MS -> "Enjin utama Pembantu AI belum dikonfigurasi. Ketik di atas untuk mengaturnya atau pilih saluran terjemahan berasingan."
                    L10n.AppLang.ZH_HANT -> "目前跟隨「智慧輔助」主引擎，但主引擎尚未設定；請點進上方前往設定主引擎，或直接選擇獨立翻譯通道。"
                    L10n.AppLang.ZH -> "当前跟随「智能辅助」主引擎，但主引擎尚未配置；请点进上方前往配置主引擎，或直接选择独立翻译通道。"
                }
                com.antigravity.mobile.data.service.AIAssistCache.activeMachineProviderName(status) != null -> {
                    val activeName = com.antigravity.mobile.data.service.AIAssistCache.activeMachineProviderName(status).orEmpty()
                    val trMode = prefs.translateEngineMode.trim().lowercase(java.util.Locale.ROOT)
                    val notice = status.providers.firstOrNull { it.id.equals(trMode, ignoreCase = true) }?.notice?.trim().orEmpty()
                    if (notice.isNotEmpty()) "$activeName · $notice" else activeName
                }
                !status.effectiveTranslateAvailable -> when (L10n.currentLang) {
                    L10n.AppLang.EN -> "Dedicated translation channel has no API key configured. Tap above to add credentials or follow AI Assist."
                    L10n.AppLang.JA -> "専用の翻訳チャネルに API キーが未設定です。上から設定するかメインエンジン追従に戻してください。"
                    L10n.AppLang.TR -> "Ayrı çeviri kanalında API anahtarı yok. Eklemek veya ana motoru izlemek için yukarı dokunun."
                    L10n.AppLang.VI -> "Kênh dịch độc lập chưa có API Key. Chạm phía trên để bổ sung hoặc chuyển sang theo Trợ lý AI."
                    L10n.AppLang.KO -> "전용 번역 채널에 API 키가 설정되지 않았어요. 위에서 입력하거나 AI 어시스트 따르기로 변경하세요."
                    L10n.AppLang.PT_BR -> "O canal dedicado de tradução não tem API Key. Toque acima para adicionar ou seguir o Assistente de IA."
                    L10n.AppLang.RU -> "Для отдельного канала перевода не задан API-ключ. Нажмите выше или выберите следование за ИИ-ассистентом."
                    L10n.AppLang.ES -> "El canal dedicado de traducción no tiene API Key. Toca arriba para añadirla o seguir al Asistente IA."
                    L10n.AppLang.DE -> "Für den eigenen Übersetzungskanal fehlt ein API-Key. Tippe oben zum Eintragen oder zum Folgen der Haupt-Engine."
                    L10n.AppLang.FR -> "Le canal de traduction dédié n'a pas de clé API. Touchez ci-dessus pour l'ajouter ou suivre l'Assistant IA."
                    L10n.AppLang.ID -> "Kanal terjemahan mandiri belum memiliki API Key. Ketuk di atas untuk menambahkan atau ikuti Asisten AI."
                    L10n.AppLang.TH -> "ช่องทางแปลอิสระยังไม่มี API Key แตะด้านบนเพื่อเพิ่มหรือสลับกลับไปใช้ตามผู้ช่วย AI"
                    L10n.AppLang.IT -> "Il canale di traduzione dedicato non ha una API Key. Tocca sopra per aggiungerla o seguire l'Assistente AI."
                    L10n.AppLang.PL -> "Osobny kanał tłumaczenia nie ma klucza API. Stuknij powyżej, aby go dodać lub użyć silnika Asystenta AI."
                    L10n.AppLang.AR -> "لا تحتوي قناة الترجمة المستقلة على API Key. اضغط أعلاه لإضافته أو لمتابعة مساعد AI."
                    L10n.AppLang.UK -> "Для окремого каналу перекладу не вказано API-ключ. Натисніть вище, щоб додати його або наслідувати ШІ-помічника."
                    L10n.AppLang.HE -> "לערוץ התרגום הנפרד לא הוגדר מפתח API. הקש למעלה להוספה או למעקב אחר עוזר AI."
                    L10n.AppLang.MS -> "Saluran terjemahan berasingan tiada API Key. Ketik di atas untuk menambah atau ikut Pembantu AI."
                    L10n.AppLang.ZH_HANT -> "目前獨立翻譯通道尚未設定有效 API Key，請點進上方補全憑證或切換為跟隨智慧輔助引擎。"
                    L10n.AppLang.ZH -> "当前独立翻译通道尚未配置有效 API Key，请点进上方补全凭据或切换为跟随智能辅助引擎。"
                }
                else -> when (L10n.currentLang) {
                    L10n.AppLang.EN -> "Smart Translation is using its own dedicated engine independently from AI Assist."
                    L10n.AppLang.JA -> "スマート翻訳は「AI アシスト」から独立した専用チャネルで動作中です。"
                    L10n.AppLang.TR -> "Akıllı Çeviri, AI Yardım'dan bağımsız kendi özel kanalını kullanıyor."
                    L10n.AppLang.VI -> "Dịch thông minh đang dùng kênh suy luận độc lập với Trợ lý AI."
                    L10n.AppLang.KO -> "스마트 번역이 AI 어시스트와 별도의 전용 채널을 사용 중이에요."
                    L10n.AppLang.PT_BR -> "A Tradução Inteligente está usando um canal dedicado independente."
                    L10n.AppLang.RU -> "Умный перевод использует отдельный выделенный канал независимо от ИИ-ассистента."
                    L10n.AppLang.ES -> "La Traducción inteligente usa un canal dedicado independiente del Asistente IA."
                    L10n.AppLang.DE -> "Smarte Übersetzung nutzt einen eigenen Kanal unabhängig vom KI-Assistenten."
                    L10n.AppLang.FR -> "La Traduction intelligente utilise son propre canal, indépendamment de l'Assistant IA."
                    L10n.AppLang.ID -> "Terjemahan Cerdas menggunakan kanal tersendiri yang terpisah dari Asisten AI."
                    L10n.AppLang.TH -> "การแปลอัจฉริยะกำลังใช้ช่องทางแยกอิสระจากผู้ช่วย AI"
                    L10n.AppLang.IT -> "La Traduzione intelligente usa un canale dedicato indipendente dall'Assistente AI."
                    L10n.AppLang.PL -> "Inteligentne tłumaczenie korzysta z własnego kanału niezależnie od Asystenta AI."
                    L10n.AppLang.AR -> "تستخدم الترجمة الذكية قناة مستقلة منفصلة عن مساعد AI."
                    L10n.AppLang.UK -> "Розумний переклад використовує власний канал незалежно від ШІ-помічника."
                    L10n.AppLang.HE -> "תרגום חכם משתמש בערוץ ייעודי נפרד מעוזר AI."
                    L10n.AppLang.MS -> "Terjemahan Pintar menggunakan saluran khusus berasingan daripada Pembantu AI."
                    L10n.AppLang.ZH_HANT -> "目前智慧翻譯已獨立指定推論通道，與「智慧輔助」主引擎互不影響。"
                    L10n.AppLang.ZH -> "当前智能翻译已独立指定推理通道，与「智能辅助」主引擎互不影响。"
                }
            }
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable {
                            haptic.light()
                            onOpenTranslateEngineSettings()
                        }
                        .padding(horizontal = 16.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        text = when (L10n.currentLang) {
                            L10n.AppLang.EN -> "Translation Engine"
                            L10n.AppLang.JA -> "翻訳エンジン"
                            L10n.AppLang.TR -> "Çeviri Motoru"
                            L10n.AppLang.VI -> "Công cụ dịch"
                            L10n.AppLang.KO -> "번역 엔진"
                            L10n.AppLang.PT_BR -> "Motor de Tradução"
                            L10n.AppLang.RU -> "Движок перевода"
                            L10n.AppLang.ES -> "Motor de traducción"
                            L10n.AppLang.DE -> "Übersetzungs-Engine"
                            L10n.AppLang.FR -> "Moteur de traduction"
                            L10n.AppLang.ID -> "Mesin Terjemahan"
                            L10n.AppLang.TH -> "เอ็นจินแปลภาษา"
                            L10n.AppLang.IT -> "Motore di traduzione"
                            L10n.AppLang.PL -> "Silnik tłumaczenia"
                            L10n.AppLang.AR -> "محرك الترجمة"
                            L10n.AppLang.UK -> "Рушій перекладу"
                            L10n.AppLang.HE -> "מנוע תרגום"
                            L10n.AppLang.MS -> "Enjin Terjemahan"
                            L10n.AppLang.ZH_HANT -> "翻譯推論通道"
                            L10n.AppLang.ZH -> "翻译推理通道"
                        },
                        color = colors.textPrimary,
                        fontSize = 14.5.sp,
                        fontWeight = FontWeight.Medium,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false)
                    )
                    Spacer(modifier = Modifier.width(12.dp))
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                    ) {
                        Text(
                            text = com.antigravity.mobile.data.service.AIAssistCache.translateEngineSummaryLabel(status),
                            color = if (!prefs.translateFollowsPrimary && (status.effectiveTranslateUsingCustomEngine || com.antigravity.mobile.data.service.AIAssistCache.activeMachineProviderName(status) != null)) colors.accentIndigo else colors.textSecondary,
                            fontSize = 13.5.sp,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.widthIn(max = 170.dp)
                        )
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                            contentDescription = null,
                            tint = colors.textMuted,
                            modifier = Modifier.size(18.dp)
                        )
                    }
                }
                HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp, modifier = Modifier.padding(start = 16.dp))
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable {
                            haptic.light()
                            onOpenTranslationLogs()
                        }
                        .padding(horizontal = 16.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        text = when (L10n.currentLang) {
                            L10n.AppLang.EN -> "Translation & Diagnostic Logs"
                            L10n.AppLang.JA -> "翻訳ログ・モジュール診断"
                            L10n.AppLang.TR -> "Çeviri ve Tanılama Günlükleri"
                            L10n.AppLang.VI -> "Nhật ký dịch & chẩn đoán"
                            L10n.AppLang.KO -> "번역 및 진단 로그"
                            L10n.AppLang.PT_BR -> "Logs de Tradução e Diagnóstico"
                            L10n.AppLang.RU -> "Логи перевода и диагностики"
                            L10n.AppLang.ES -> "Registros de traducción y diagnóstico"
                            L10n.AppLang.DE -> "Übersetzungs- & Diagnose-Logs"
                            L10n.AppLang.FR -> "Journaux de traduction et diagnostic"
                            L10n.AppLang.ID -> "Log Terjemahan & Diagnostik"
                            L10n.AppLang.TH -> "บันทึกการแปลและวินิจฉัย"
                            L10n.AppLang.IT -> "Log di traduzione e diagnostica"
                            L10n.AppLang.PL -> "Logi tłumaczeń i diagnostyki"
                            L10n.AppLang.AR -> "سجلات الترجمة والتشخيص"
                            L10n.AppLang.UK -> "Логи перекладу й діагностики"
                            L10n.AppLang.HE -> "יומני תרגום ואבחון"
                            L10n.AppLang.MS -> "Log Terjemahan & Diagnostik"
                            L10n.AppLang.ZH_HANT -> "翻譯日誌與模組診斷"
                            L10n.AppLang.ZH -> "翻译日志与模块诊断"
                        },
                        color = colors.textPrimary,
                        fontSize = 14.5.sp,
                        fontWeight = FontWeight.Medium,
                        modifier = Modifier.weight(1f, fill = false)
                    )
                    Icon(
                        imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                        contentDescription = null,
                        tint = colors.textMuted,
                        modifier = Modifier.size(18.dp)
                    )
                }
            }
        }

        Spacer(modifier = Modifier.height(16.dp))
    }
}

@Composable
private fun AIAssistEngineSubpageContent(
    status: com.antigravity.mobile.data.service.AIAssistStatusPayload,
    isPaired: Boolean,
    isTranslationTarget: Boolean = false,
    onGoToPrimaryEngine: (() -> Unit)? = null
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val scope = rememberCoroutineScope()

    fun t20(
        zh: String,
        zhHant: String,
        en: String,
        ja: String,
        tr: String,
        vi: String,
        ko: String,
        ptBR: String,
        ru: String,
        es: String,
        de: String,
        fr: String,
        id: String,
        th: String,
        it: String,
        pl: String,
        ar: String,
        uk: String,
        he: String,
        ms: String
    ): String = when (L10n.currentLang) {
        L10n.AppLang.EN -> en
        L10n.AppLang.JA -> ja
        L10n.AppLang.TR -> tr
        L10n.AppLang.VI -> vi
        L10n.AppLang.KO -> ko
        L10n.AppLang.PT_BR -> ptBR
        L10n.AppLang.RU -> ru
        L10n.AppLang.ES -> es
        L10n.AppLang.DE -> de
        L10n.AppLang.FR -> fr
        L10n.AppLang.ID -> id
        L10n.AppLang.TH -> th
        L10n.AppLang.IT -> it
        L10n.AppLang.PL -> pl
        L10n.AppLang.AR -> ar
        L10n.AppLang.UK -> uk
        L10n.AppLang.HE -> he
        L10n.AppLang.MS -> ms
        L10n.AppLang.ZH_HANT -> zhHant
        L10n.AppLang.ZH -> zh
    }

    val baseProviders = remember(status.providers, isTranslationTarget, L10n.currentLang) {
        com.antigravity.mobile.data.service.AIAssistCache.availableProviders(status, isTranslationTarget = isTranslationTarget)
    }
    val providers = remember(baseProviders, isTranslationTarget, L10n.currentLang) {
        if (isTranslationTarget) {
            listOf(
                com.antigravity.mobile.data.service.AIAssistProviderSpec(
                    id = "inherit",
                    name = t20("跟随智能辅助引擎", "跟隨智慧輔助引擎", "Follow AI Assist Engine", "AI アシストエンジンに追従", "AI Yardım Motorunu İzle", "Theo động cơ Trợ lý AI", "AI 어시스트 엔진 따르기", "Seguir Motor do Assistente de IA", "Как у ИИ-ассистента", "Seguir motor del asistente IA", "KI-Assistent-Engine übernehmen", "Suivre le moteur de l'assistant IA", "Ikuti Mesin Asisten AI", "ใช้ตามเอนจินผู้ช่วย AI", "Segui motore Assistente AI", "Jak silnik Asystenta AI", "متابعة محرك مساعد AI", "Як у ШІ-помічника", "עקוב אחר מנוע עוזר AI", "Ikut Enjin Pembantu AI"),
                    requiresApiKey = false,
                    usesModel = false,
                    usesBaseUrl = false,
                    acceptsApiKey = false
                )
            ) + baseProviders
        } else {
            baseProviders
        }
    }
    val savedMode = if (isTranslationTarget) {
        status.prefs.translateEngineMode.trim().lowercase(java.util.Locale.ROOT).ifEmpty { "inherit" }
    } else {
        status.prefs.engineMode.trim().lowercase(java.util.Locale.ROOT).ifEmpty { "openai" }
    }
    val savedBaseUrl = if (isTranslationTarget) status.prefs.translateCustomBaseUrl else status.prefs.customBaseUrl
    val savedModel = if (isTranslationTarget) status.prefs.translateCustomModel else status.prefs.customModel

    var draftMode by remember(isTranslationTarget) { mutableStateOf(savedMode) }
    var draftBaseUrl by remember(isTranslationTarget) { mutableStateOf(savedBaseUrl) }
    var draftModel by remember(isTranslationTarget) { mutableStateOf(savedModel) }
    var draftApiKey by remember(isTranslationTarget) { mutableStateOf("") }
    var dirty by remember(isTranslationTarget) { mutableStateOf(false) }
    var showKeyPlaintext by remember { mutableStateOf(false) }

    var isBusy by remember { mutableStateOf(false) }
    var feedbackOk by remember { mutableStateOf<Boolean?>(null) }
    var feedbackMsg by remember { mutableStateOf<String?>(null) }
    var feedbackLatencyMs by remember { mutableLongStateOf(0L) }

    var remoteModels by remember { mutableStateOf<List<com.antigravity.mobile.data.service.AIAssistRemoteModelItem>>(emptyList()) }
    var remoteModelsSlotKey by remember { mutableStateOf("") }
    var isFetchingModels by remember { mutableStateOf(false) }
    var remoteModelsError by remember { mutableStateOf<String?>(null) }
    var showRemoteModelsDialog by remember { mutableStateOf(false) }
    var remoteModelSearch by remember { mutableStateOf("") }
    var fetchModelsJob by remember { mutableStateOf<Job?>(null) }

    DisposableEffect(Unit) {
        onDispose {
            fetchModelsJob?.cancel()
            fetchModelsJob = null
        }
    }

    LaunchedEffect(savedMode, savedBaseUrl, savedModel, isTranslationTarget) {
        if (!dirty) {
            draftMode = savedMode
            draftBaseUrl = savedBaseUrl
            draftModel = savedModel
        }
    }

    val currentProvider = remember(providers, draftMode) {
        providers.firstOrNull { it.id == draftMode }
            ?: providers.firstOrNull { it.id == "openai" }
            ?: providers.firstOrNull()
            ?: com.antigravity.mobile.data.service.AIAssistProviderSpec(id = "openai", name = "OpenAI-Compatible API", requiresApiKey = true)
    }
    val usesBaseUrl = currentProvider.effectiveUsesBaseUrl
    val usesModel = currentProvider.effectiveUsesModel
    val acceptsApiKey = currentProvider.effectiveAcceptsApiKey
    val requiresApiKey = currentProvider.effectiveRequiresApiKey
    val hasFormFields = usesBaseUrl || usesModel || acceptsApiKey

    val currentSlotKey = remember(draftMode, draftBaseUrl, providers, status.savedKeySlots) {
        com.antigravity.mobile.data.service.AIAssistCache.originSlotKey(draftMode, draftBaseUrl, providers, status.savedKeySlots)
    }
    val slotSavedMasked = remember(status, draftMode, draftBaseUrl, isTranslationTarget) {
        com.antigravity.mobile.data.service.AIAssistCache.savedMaskedKey(status, draftMode, draftBaseUrl, isTranslationTarget)
    }
    val hasCachedModelsForSlot = remoteModels.isNotEmpty() && remoteModelsSlotKey == currentSlotKey

    fun invalidateRemoteModelsAndFeedback() {
        fetchModelsJob?.cancel()
        fetchModelsJob = null
        isFetchingModels = false
        remoteModelsError = null
        feedbackOk = null
        feedbackMsg = null
        feedbackLatencyMs = 0L
    }

    fun selectProviderDraft(newMode: String) {
        if (newMode == draftMode) return
        haptic.light()
        dirty = true
        draftMode = newMode
        draftApiKey = ""
        showKeyPlaintext = false
        invalidateRemoteModelsAndFeedback()
        remoteModels = emptyList()
        remoteModelsSlotKey = ""
        if (newMode == "builtin" || newMode == "inherit") {
            draftBaseUrl = ""
            draftModel = ""
        } else {
            val spec = providers.firstOrNull { it.id == newMode }
            val saved = com.antigravity.mobile.data.service.AIAssistCache.savedProfile(status, newMode, isTranslationTarget)
            draftBaseUrl = if (spec?.effectiveUsesBaseUrl == true) {
                saved?.baseUrl?.trim()?.ifEmpty { null }
                    ?: if (newMode == "deepl") "" else spec.defaultBaseUrl
            } else {
                ""
            }
            draftModel = if (spec?.effectiveUsesModel == true) {
                saved?.model?.trim()?.ifEmpty { null } ?: spec.defaultModel
            } else {
                ""
            }
        }
    }

    fun buildEnginePatch(isTest: Boolean, overrideApiKey: String? = null): kotlinx.serialization.json.JsonObject {
        val trimmedUrl = draftBaseUrl.trim()
        val isClearingKey = overrideApiKey != null && overrideApiKey.isEmpty()
        var effectiveUrl = trimmedUrl
        if (isTranslationTarget && draftMode == "deepl" && isClearingKey && effectiveUrl.isEmpty()) {
            val activeUrl = if (!status.prefs.translateFollowsPrimary &&
                status.prefs.translateEngineMode.trim().equals("deepl", ignoreCase = true)
            ) {
                status.prefs.translateCustomBaseUrl.trim()
            } else {
                ""
            }
            effectiveUrl = activeUrl.ifEmpty {
                val slot = com.antigravity.mobile.data.service.AIAssistCache.clearKeySlotKey(status, "deepl", "")
                slot.substringAfter("|", "https://api.deepl.com").ifBlank { "https://api.deepl.com" }
            }
        }
        return buildJsonObject {
            if (isTranslationTarget) {
                put("translateEngineMode", if (draftMode == "inherit") "" else draftMode)
                if (usesBaseUrl) put("translateCustomBaseUrl", effectiveUrl)
                if (usesModel) put("translateCustomModel", draftModel.trim())
                if (acceptsApiKey) {
                    if (overrideApiKey != null) {
                        put("translateCustomApiKey", overrideApiKey)
                    } else {
                        val k = draftApiKey.trim()
                        if (k.isNotEmpty()) put("translateCustomApiKey", k)
                    }
                }
                if (isTest) {
                    put("testConnection", true)
                    put("testTarget", "translate")
                }
            } else {
                put("engineMode", draftMode)
                put("customBaseUrl", trimmedUrl)
                put("customModel", draftModel.trim())
                if (overrideApiKey != null) {
                    put("customApiKey", overrideApiKey)
                } else {
                    val k = draftApiKey.trim()
                    if (k.isNotEmpty()) put("customApiKey", k)
                }
                if (isTest) {
                    put("testConnection", true)
                    put("testTarget", "assist")
                }
            }
        }
    }

    fun submitEnginePatch(
        patch: kotlinx.serialization.json.JsonObject,
        isTest: Boolean,
        isClearingKey: Boolean = false
    ) {
        if (!isPaired || isBusy) return
        if (isTranslationTarget && currentProvider.isTranslationOnly && !isClearingKey) {
            val missingUrl = usesBaseUrl && currentProvider.defaultBaseUrl.isBlank() && draftBaseUrl.trim().isEmpty()
            val hasKeyInput = draftApiKey.trim().isNotEmpty()
            val missingKey = requiresApiKey && !hasKeyInput &&
                com.antigravity.mobile.data.service.AIAssistCache.savedMaskedKey(
                    status,
                    draftMode,
                    draftBaseUrl,
                    isTranslationTarget,
                    useActiveFallback = false
                ) == null
            if (missingUrl || missingKey) {
                feedbackOk = false
                feedbackLatencyMs = 0L
                val providerLabel = currentProvider.name.ifBlank { currentProvider.id }
                val fieldLabel = if (missingUrl) "Base URL" else "API Key"
                feedbackMsg = "$providerLabel · $fieldLabel · ${"必填".loc}"
                return
            }
        }
        if (isTranslationTarget && status.engineSchemaVersion < 2 && draftMode != "inherit") {
            feedbackOk = false
            feedbackLatencyMs = 0L
            feedbackMsg = t20(
                "当前宿主机网关版本较旧，暂不支持独立配置翻译通道；请先升级宿主机网关，或在「智能辅助」中配置主引擎。",
                "目前宿主機閘道版本較舊，暫不支援獨立設定翻譯通道；請先升級宿主機閘道，或在「智慧輔助」中設定主引擎。",
                "Your host gateway is on an older version and does not support an independent translation engine yet. Upgrade the gateway or configure the primary engine in AI Assist.",
                "ホストのゲートウェイが旧バージョンのため独立した翻訳チャネルに未対応です。ゲートウェイを更新するか、AI アシストでメインエンジンを設定してください。",
                "Ana bilgisayar ağ geçidi eski sürümde; ayrı çeviri motoru için ağ geçidini güncelleyin veya AI Yardım ana motorunu yapılandırın.",
                "Gateway máy chủ phiên bản cũ chưa hỗ trợ kênh dịch độc lập. Hãy cập nhật Gateway hoặc cấu hình động cơ chính ở Trợ lý AI.",
                "호스트 게이트웨이 버전이 낮아 독립 번역 채널을 지원하지 않아요. 게이트웨이를 업데이트하거나 AI 어시스트 기본 엔진을 설정하세요.",
                "O gateway do host está desatualizado para canal de tradução independente. Atualize o gateway ou configure o motor principal.",
                "Шлюз на хосте устарел и не поддерживает отдельный движок перевода. Обновите шлюз или настройте основной движок.",
                "El gateway del host es antiguo y aún no admite un canal de traducción independiente. Actualízalo o configura el motor principal.",
                "Das Host-Gateway ist zu alt für eine eigene Übersetzungs-Engine. Bitte aktualisiere es oder richte die Haupt-Engine ein.",
                "Votre Gateway hôte est trop ancien pour un moteur de traduction dédié. Mettez-le à jour ou configurez le moteur principal.",
                "Gateway host versi lama belum mendukung saluran terjemahan mandiri. Perbarui Gateway atau atur mesin utama di Asisten AI.",
                "เกตเวย์โฮสต์เป็นเวอร์ชันเก่า ยังไม่รองรับช่องทางแปลอิสระ โปรดอัปเดตเกตเวย์หรือตั้งค่าเอนจินหลักในผู้ช่วย AI",
                "Il Gateway host è obsoleto e non supporta ancora un motore di traduzione dedicato. Aggiornalo o configura il motore principale.",
                "Gateway hosta jest starszy i nie obsługuje osobnego silnika tłumaczenia. Zaktualizuj go lub skonfiguruj główny silnik.",
                "بوابة المضيف قديمة ولا تدعم قناة ترجمة مستقلة بعد. يرجى تحديثها أو تهيئة المحرك الرئيسي في مساعد AI.",
                "Шлюз хоста застарів і ще не підтримує окремий рушій перекладу. Оновіть його або налаштуйте основний рушій.",
                "ה-Gateway המארח בגרסה ישנה ואינו תומך עדיין בערוץ תרגום נפרד. עדכנו אותו או הגדירו את המנוע הראשי בעוזר AI.",
                "Gateway hos versi lama belum menyokong saluran terjemahan berasingan. Sila kemas kini atau konfigurasi enjin utama."
            )
            return
        }
        isBusy = true
        feedbackOk = null
        feedbackMsg = null
        feedbackLatencyMs = 0L
        scope.launch {
            val res = ApiClient.defaultInstance?.patchAIAssistPrefs(patch)
            isBusy = false
            if (res != null && res.isSuccess) {
                val updated = res.getOrThrow()
                com.antigravity.mobile.data.service.AIAssistCache.update(updated)
                draftApiKey = ""
                dirty = false
                draftMode = if (isTranslationTarget) {
                    updated.prefs.translateEngineMode.trim().lowercase(java.util.Locale.ROOT).ifEmpty { "inherit" }
                } else {
                    updated.prefs.engineMode.trim().lowercase(java.util.Locale.ROOT).ifEmpty { "openai" }
                }
                draftBaseUrl = if (isTranslationTarget) updated.prefs.translateCustomBaseUrl else updated.prefs.customBaseUrl
                draftModel = if (isTranslationTarget) updated.prefs.translateCustomModel else updated.prefs.customModel
                if (isTest && updated.testOk != null) {
                    feedbackOk = updated.testOk
                    feedbackLatencyMs = updated.testLatencyMs
                    feedbackMsg = updated.testMessage.ifBlank {
                        if (updated.testOk) t20("连接测试成功", "連線測試成功", "Connection verified", "接続テストに成功しました", "Bağlantı doğrulandı", "Kiểm tra kết nối thành công", "연결 테스트 성공", "Conexão verificada", "Соединение проверено", "Conexión verificada", "Verbindung erfolgreich", "Connexion vérifiée", "Koneksi terverifikasi", "ทดสอบการเชื่อมต่อสำเร็จ", "Connessione verificata", "Połączenie zweryfikowane", "تم التحقق من الاتصال", "З’єднання перевірено", "החיבור אומת", "Sambungan disahkan")
                        else t20("连接测试失败", "連線測試失敗", "Connection test failed", "接続テストに失敗しました", "Bağlantı testi başarısız", "Kiểm tra kết nối thất bại", "연결 테스트 실패", "Falha no teste de conexão", "Ошибка проверки соединения", "Error en la prueba de conexión", "Verbindungstest fehlgeschlagen", "Échec du test de connexion", "Tes koneksi gagal", "ทดสอบการเชื่อมต่อไม่สำเร็จ", "Test di connessione non riuscito", "Test połączenia nie powiódł się", "فشل اختبار الاتصال", "Помилка перевірки з’єднання", "בדיקת החיבור נכשלה", "Ujian sambungan gagal")
                    }
                } else {
                    feedbackOk = true
                    feedbackLatencyMs = 0L
                    feedbackMsg = t20("配置已保存到本机网关", "設定已儲存至本機閘道", "Saved to local gateway", "ローカルゲートウェイに保存しました", "Yerel ağ geçidine kaydedildi", "Đã lưu vào Gateway cục bộ", "로컬 게이트웨이에 저장됨", "Salvo no gateway local", "Сохранено на локальном шлюзе", "Guardado en el gateway local", "Im lokalen Gateway gespeichert", "Enregistré sur le gateway local", "Disimpan ke gateway lokal", "บันทึกไปยังเกตเวย์ในเครื่องแล้ว", "Salvato sul gateway locale", "Zapisano w lokalnej bramce", "تم الحفظ على البوابة المحلية", "Збережено на локальному шлюзі", "נשמר ב-Gateway המקומי", "Disimpan ke get laluan tempatan")
                }
            } else {
                feedbackOk = false
                feedbackLatencyMs = 0L
                feedbackMsg = res?.exceptionOrNull()?.message
                    ?: t20("保存失败，请检查网关连接", "儲存失敗，請檢查閘道連線", "Save failed. Check gateway connection.", "保存に失敗しました。ゲートウェイ接続を確認してください。", "Kaydetme başarısız. Ağ geçidi bağlantısını kontrol edin.", "Lưu thất bại. Hãy kiểm tra kết nối Gateway.", "저장 실패. 게이트웨이 연결을 확인해 주세요.", "Falha ao salvar. Verifique a conexão com o gateway.", "Ошибка сохранения. Проверьте подключение к шлюзу.", "Error al guardar. Verifica la conexión con el gateway.", "Speichern fehlgeschlagen. Gateway-Verbindung prüfen.", "Échec de l'enregistrement. Vérifiez la connexion au gateway.", "Gagal menyimpan. Periksa koneksi gateway.", "บันทึกไม่สำเร็จ โปรดตรวจสอบการเชื่อมต่อเกตเวย์", "Salvataggio non riuscito. Verifica la connessione al gateway.", "Nie udało się zapisać. Sprawdź połączenie z bramką.", "فشل الحفظ. تحقّق من الاتصال بالبوابة.", "Помилка збереження. Перевірте підключення до шлюзу.", "השמירה נכשלה. בדוק את החיבור ל-Gateway.", "Gagal menyimpan. Semak sambungan get laluan.")
            }
        }
    }

    fun triggerFetchRemoteModels(openPickerOnSuccess: Boolean) {
        if (!isPaired || draftMode == "builtin" || draftMode == "inherit" || !usesModel || !currentProvider.supportsModelFetch) return
        val targetSlot = currentSlotKey
        fetchModelsJob?.cancel()
        isFetchingModels = true
        remoteModelsError = null
        val keyInput = draftApiKey.trim().takeIf { it.isNotEmpty() }
        val modeSnap = draftMode
        val urlSnap = draftBaseUrl.trim()
        fetchModelsJob = scope.launch {
            val res = ApiClient.defaultInstance?.fetchAIAssistRemoteModels(
                engineMode = modeSnap,
                customBaseUrl = urlSnap,
                customApiKey = keyInput
            )
            if (modeSnap != draftMode || targetSlot != com.antigravity.mobile.data.service.AIAssistCache.originSlotKey(draftMode, draftBaseUrl, providers, status.savedKeySlots)) {
                return@launch
            }
            isFetchingModels = false
            if (res != null && res.isSuccess) {
                val data = res.getOrThrow()
                if (data.error.isNotBlank() && data.models.isEmpty()) {
                    remoteModelsError = data.error
                } else {
                    remoteModels = data.models
                    remoteModelsSlotKey = targetSlot
                    if (data.error.isNotBlank()) {
                        remoteModelsError = data.error
                    } else if (data.models.isEmpty()) {
                        remoteModelsError = t20("未获取到可用模型", "未取得可用模型", "No models returned", "利用可能なモデルが見つかりませんでした", "Kullanılabilir model döndürülmedi", "Không có mô hình nào được trả về", "사용 가능한 모델이 없어요", "Nenhum modelo retornado", "Модели не найдены", "No se devolvieron modelos", "Keine Modelle erhalten", "Aucun modèle renvoyé", "Tidak ada model yang dikembalikan", "ไม่พบโมเดลที่ใช้งานได้", "Nessun modello restituito", "Nie zwrócono żadnych modeli", "لم تُرجع أي نماذج", "Моделі не знайдено", "לא הוחזרו מודלים", "Tiada model dikembalikan")
                    } else if (openPickerOnSuccess) {
                        remoteModelSearch = ""
                        showRemoteModelsDialog = true
                    }
                }
            } else {
                remoteModelsError = res?.exceptionOrNull()?.message
                    ?: t20("拉取模型列表失败", "取得模型清單失敗", "Failed to fetch models", "モデル一覧の取得に失敗しました", "Model listesi alınamadı", "Không thể tải danh sách mô hình", "모델 목록을 불러오지 못했어요", "Falha ao buscar modelos", "Не удалось загрузить модели", "Error al obtener modelos", "Modelle konnten nicht geladen werden", "Échec du chargement des modèles", "Gagal memuat daftar model", "ดึงรายการโมเดลไม่สำเร็จ", "Impossibile caricare i modelli", "Nie udało się pobrać modeli", "تعذّر جلب النماذج", "Не вдалося отримати список моделей", "טעינת המודלים נכשלה", "Gagal mendapatkan senarai model")
            }
        }
    }

    val isCustomProviderDraft = draftMode != "builtin" && draftMode != "inherit"

    Column(modifier = Modifier.fillMaxSize()) {
        Column(
            modifier = Modifier
                .weight(1f)
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 16.dp, vertical = 14.dp)
                .then(if (!isCustomProviderDraft) Modifier.navigationBarsPadding() else Modifier),
            verticalArrangement = Arrangement.spacedBy(18.dp)
        ) {
        // Section 1: Provider protocol selection (draft-only on tap, zero auto-POST)
        SettingsSection(
            title = t20("服务商协议", "服務商協定", "Provider Protocol", "プロバイダー方式", "Sağlayıcı Protokolü", "Giao thức nhà cung cấp", "공급자 프로토콜", "Protocolo do Provedor", "Протокол провайдера", "Protocolo del proveedor", "Anbieter-Protokoll", "Protocole du fournisseur", "Protokol Penyedia", "โปรโตคอลผู้ให้บริการ", "Protocollo provider", "Protokół dostawcy", "بروتوكول المزوّد", "Протокол провайдера", "פרוטוקול ספק", "Protokol Pembekal"),
            footer = t20(
                "切换服务商仅编辑草稿，不会自动覆盖网关配置；确认后点击下方按钮保存生效。",
                "切換服務商僅編輯草稿，不會自動覆蓋閘道設定；確認後點擊下方按鈕儲存生效。",
                "Switching providers only edits your local draft and never auto-saves. Tap Save below to apply.",
                "プロバイダーの切り替えは下書きのみを変更し、自動保存しません。下のボタンで保存してください。",
                "Sağlayıcı değiştirmek yalnızca yerel taslağı düzenler ve otomatik kaydetmez. Uygulamak için aşağıdan Kaydet'e dokunun.",
                "Chuyển nhà cung cấp chỉ sửa bản nháp cục bộ, không tự lưu. Chạm Lưu bên dưới để áp dụng.",
                "공급자 전환은 로컬 초안만 편집하며 자동 저장되지 않아요. 아래 저장 버튼을 눌러 적용해 주세요.",
                "Trocar de provedor edita apenas o rascunho local e não salva automaticamente. Toque em Salvar abaixo para aplicar.",
                "Выбор провайдера меняет только черновик без автосохранения. Нажмите «Сохранить» ниже для применения.",
                "Cambiar de proveedor solo edita tu borrador local y no guarda automáticamente. Toca Guardar abajo para aplicar.",
                "Der Anbieterwechsel ändert nur deinen lokalen Entwurf ohne automatisches Speichern. Unten auf Speichern tippen.",
                "Changer de fournisseur modifie uniquement le brouillon local sans enregistrer. Touchez Enregistrer ci-dessous pour appliquer.",
                "Mengganti penyedia hanya mengubah draf lokal tanpa menyimpan otomatis. Ketuk Simpan di bawah untuk menerapkan.",
                "การเปลี่ยนผู้ให้บริการจะแก้เฉพาะฉบับร่างในเครื่องโดยไม่บันทึกอัตโนมัติ แตะบันทึกด้านล่างเพื่อใช้งาน",
                "Cambiare provider modifica solo la bozza locale senza salvare automaticamente. Tocca Salva sotto per applicare.",
                "Zmiana dostawcy edytuje tylko lokalną wersję roboczą bez autozapisu. Stuknij Zapisz poniżej, aby zastosować.",
                "يعدّل تبديل المزوّد المسودة المحلية فقط دون حفظ تلقائي. اضغط «حفظ» أدناه للتطبيق.",
                "Зміна провайдера редагує лише локальну чернетку без автозбереження. Натисніть «Зберегти» нижче, щоб застосувати.",
                "החלפת ספק עורכת רק את הטיוטה המקומית ללא שמירה אוטומטית. הקש על שמירה למטה להחלה.",
                "Menukar pembekal hanya menyunting draf tempatan dan tidak disimpan automatik. Ketik Simpan di bawah untuk gunakan."
            )
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                providers.forEachIndexed { idx, spec ->
                    val selected = draftMode == spec.id
                    if (idx > 0) {
                        HorizontalDivider(
                            color = colors.separator.copy(alpha = 0.35f),
                            thickness = 0.5.dp,
                            modifier = Modifier.padding(start = 16.dp)
                        )
                    }
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable { selectProviderDraft(spec.id) }
                            .padding(horizontal = 16.dp, vertical = 13.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        val baseProviderName = com.antigravity.mobile.data.service.AIAssistCache.localizedProviderName(spec)
                        val providerLabel = if (spec.isTranslationOnly) {
                            val tag = if (spec.effectiveAcceptsApiKey) "机器翻译".loc else "免费免密钥".loc
                            "$baseProviderName · $tag"
                        } else {
                            baseProviderName
                        }
                        Text(
                            text = providerLabel,
                            color = colors.textPrimary,
                            fontSize = 14.5.sp,
                            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f).padding(end = 8.dp)
                        )
                        if (selected) {
                            Icon(
                                imageVector = Icons.Default.Check,
                                contentDescription = null,
                                tint = colors.accentIndigo,
                                modifier = Modifier.size(18.dp)
                            )
                        }
                    }
                }
                HorizontalDivider(
                    color = colors.separator.copy(alpha = 0.35f),
                    thickness = 0.5.dp,
                    modifier = Modifier.padding(start = 16.dp)
                )
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 16.dp, vertical = 12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        text = t20("当前生效模型", "目前生效模型", "Active Model", "有効なモデル", "Etkin Model", "Mô hình đang dùng", "활성 모델", "Modelo Ativo", "Активная модель", "Modelo activo", "Aktives Modell", "Modèle actif", "Model Aktif", "โมเดลที่ใช้งาน", "Modello attivo", "Aktywny model", "النموذج النشط", "Активна модель", "מודל פעיל", "Model Aktif"),
                        color = colors.textSecondary,
                        fontSize = 13.sp,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false).padding(end = 10.dp)
                    )
                    Text(
                        text = if (isTranslationTarget) {
                            com.antigravity.mobile.data.service.AIAssistCache.translateEngineSummaryLabel(status, includeResolved = true)
                        } else {
                            com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)
                        },
                        color = colors.textPrimary,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.Medium,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.widthIn(max = 180.dp)
                    )
                }
            }
        }

        // Follow-primary notice & quick-jump button when Smart Translation follows an unconfigured primary engine
        if (isTranslationTarget && draftMode == "inherit") {
            val isPrimaryReady = status.available
            val tint = if (isPrimaryReady) colors.accentIndigo else colors.accentOrange
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(10.dp))
                    .background(tint.copy(alpha = if (colors.isDark) 0.14f else 0.10f))
                    .border(0.7.dp, tint.copy(alpha = 0.36f), RoundedCornerShape(10.dp))
                    .padding(horizontal = 12.dp, vertical = 10.dp),
                verticalAlignment = Alignment.Top,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.Info,
                    contentDescription = null,
                    tint = tint,
                    modifier = Modifier.padding(top = 1.dp).size(16.dp)
                )
                Text(
                    text = if (isPrimaryReady) {
                        t20(
                            "当前翻译跟随「智能辅助」主引擎运行，无需重复填写 API Key。",
                            "目前翻譯跟隨「智慧輔助」主引擎運作，無需重複填寫 API Key。",
                            "Translation is following the primary AI Assist engine — no duplicate API key needed.",
                            "翻訳は「AI アシスト」のメインエンジンに追従して動作します。",
                            "Çeviri ana AI Yardım motorunu izliyor; API anahtarını tekrar girmeniz gerekmez.",
                            "Dịch thuật đang theo động cơ chính của Trợ lý AI, không cần nhập lại API Key.",
                            "번역이 AI 어시스트 기본 엔진을 따르므로 API 키를 중복 입력할 필요가 없어요.",
                            "A tradução segue o motor principal do Assistente de IA, sem repetir a chave de API.",
                            "Перевод использует основной движок ИИ-ассистента — повторно вводить API-ключ не нужно.",
                            "La traducción sigue el motor principal del asistente IA sin duplicar la clave API.",
                            "Übersetzung nutzt die Haupt-KI-Engine — kein doppelter API-Key nötig.",
                            "La traduction suit le moteur principal de l'assistant IA sans ressaisir la clé API.",
                            "Terjemahan mengikuti mesin utama Asisten AI tanpa perlu mengisi ulang API Key.",
                            "การแปลกำลังใช้เอนจินหลักของผู้ช่วย AI ไม่ต้องกรอก API Key ซ้ำ",
                            "La traduzione segue il motore principale AI senza reinserire la chiave API.",
                            "Tłumaczenie korzysta z głównego silnika Asystenta AI bez powtarzania klucza API.",
                            "تتبع الترجمة المحرك الرئيسي لمساعد AI دون الحاجة لإعادة إدخال API Key.",
                            "Переклад використовує основний рушій ШІ-помічника без повторного введення API Key.",
                            "התרגום עוקב אחר המנוע הראשי של עוזר AI ללא הזנה כפולה של מפתח API.",
                            "Terjemahan mengikuti enjin utama Pembantu AI tanpa perlu mengisi semula API Key."
                        )
                    } else {
                        t20(
                            "当前翻译跟随「智能辅助」主引擎，但主引擎尚未配置。您可以直接前往配置主引擎，或在上方选择独立翻译服务商。",
                            "目前翻譯跟隨「智慧輔助」主引擎，但主引擎尚未設定。您可以直接前往設定主引擎，或在上方選擇獨立翻譯服務商。",
                            "Translation is set to follow the primary AI Assist engine, which is not configured yet. Configure it below or pick an independent provider above.",
                            "翻訳はメインの AI アシストエンジンに追従設定ですが未構成です。下から設定するか、上で専用プロバイダーを選択してください。",
                            "Çeviri henüz yapılandırılmamış ana AI Yardım motorunu izliyor. Aşağıdan ana motoru yapılandırın veya yukarıdan ayrı sağlayıcı seçin.",
                            "Dịch đang theo động cơ chính Trợ lý AI nhưng chưa cấu hình. Hãy cấu hình bên dưới hoặc chọn nhà cung cấp riêng ở trên.",
                            "번역이 기본 AI 어시스트 엔진을 따르지만 아직 미설정 상태예요. 아래에서 기본 엔진을 설정하거나 위에서 독립 제공업체를 선택하세요.",
                            "A tradução segue o motor principal de IA, que ainda não foi configurado. Configure-o abaixo ou escolha um provedor acima.",
                            "Перевод следует за основным движком ИИ-ассистента, но он ещё не настроен. Настройте его ниже или выберите отдельного провайдера выше.",
                            "La traducción sigue al motor principal de IA, aún sin configurar. Configúralo abajo o elige un proveedor independiente arriba.",
                            "Die Übersetzung folgt der noch nicht eingerichteten Haupt-KI-Engine. Richte sie unten ein oder wähle oben einen eigenen Anbieter.",
                            "La traduction suit le moteur principal IA, non encore configuré. Configurez-le ci-dessous ou choisissez un fournisseur dédié ci-dessus.",
                            "Terjemahan mengikuti mesin utama Asisten AI yang belum dikonfigurasi. Atur di bawah atau pilih penyedia mandiri di atas.",
                            "การแปลตั้งค่าให้ใช้ตามเอนจินหลักผู้ช่วย AI ซึ่งยังไม่ได้ตั้งค่า ตั้งค่าด้านล่างหรือเลือกผู้ให้บริการอิสระด้านบน",
                            "La traduzione segue il motore principale AI non ancora configurato. Configuralo sotto o scegli un provider dedicato sopra.",
                            "Tłumaczenie podąża za nieskonfigurowanym głównym silnikiem AI. Skonfiguruj go poniżej lub wybierz osobnego dostawcę powyżej.",
                            "تتبع الترجمة المحرك الرئيسي لمساعد AI غير المهيأ بعد. هيّئه أدناه أو اختر مزوّدًا مستقلاً أعلاه.",
                            "Переклад слідує за ненастроєним основним рушієм ШІ-помічника. Налаштуйте його нижче або виберіть окремого провайдера вище.",
                            "התרגום עוקב אחר המנוע הראשי של עוזר AI שטרם הוגדר. הגדירו אותו למטה או בחרו ספק נפרד למעלה.",
                            "Terjemahan mengikut enjin utama Pembantu AI yang belum dikonfigurasi. Konfigurasi di bawah atau pilih pembekal berasingan di atas."
                        )
                    },
                    color = colors.textPrimary,
                    fontSize = 12.sp,
                    lineHeight = 17.sp,
                    modifier = Modifier.weight(1f)
                )
            }
            if (!isPrimaryReady && onGoToPrimaryEngine != null) {
                Button(
                    onClick = {
                        haptic.light()
                        onGoToPrimaryEngine()
                    },
                    enabled = isPaired && !isBusy,
                    colors = ButtonDefaults.buttonColors(
                        containerColor = colors.accentIndigo,
                        contentColor = Color.White
                    ),
                    shape = RoundedCornerShape(12.dp),
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(46.dp)
                ) {
                    Text(
                        text = t20(
                            "前往配置智能辅助主引擎 →",
                            "前往設定智慧輔助主引擎 →",
                            "Configure Primary AI Assist Engine →",
                            "メイン AI エンジンを設定 →",
                            "Ana AI Motorunu Yapılandır →",
                            "Cấu hình động cơ chính Trợ lý AI →",
                            "AI 어시스트 기본 엔진 설정 →",
                            "Configurar Motor Principal de IA →",
                            "Настроить основной движок ИИ →",
                            "Configurar motor principal de IA →",
                            "Haupt-KI-Engine einrichten →",
                            "Configurer le moteur principal IA →",
                            "Atur Mesin Utama Asisten AI →",
                            "ไปตั้งค่าเอนจินหลักผู้ช่วย AI →",
                            "Configura motore principale AI →",
                            "Skonfiguruj główny silnik AI →",
                            "تهيئة المحرك الرئيسي لمساعد AI →",
                            "Налаштувати основний рушій ШІ →",
                            "הגדרת המנוע הראשי של עוזר AI →",
                            "Konfigurasi Enjin Utama Pembantu AI →"
                        ),
                        fontSize = 14.5.sp,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }
        }

        // Provider notice / DeepL Free-vs-Pro hint banner (built-in quota warning, free MT disclaimer, DeepL hint)
        val providerNoticeText = when {
            draftMode == "builtin" -> currentProvider.notice.trim().ifBlank {
                t20(
                    "说明：Antigravity 内置引擎通过本地 language_server 的 GetModelResponse RPC 调用轻量模型执行翻译/推理，会消耗少量 Antigravity 订阅额度。如果您担心额度或账号风控风险，建议选择 OpenAI 兼容、Gemini 或 Anthropic 等自定义推理/翻译引擎。",
                    "說明：Antigravity 內建引擎透過本機 language_server 的 GetModelResponse RPC 呼叫輕量模型執行翻譯／推論，會消耗少量 Antigravity 訂閱額度。如果您擔心額度或帳號風控風險，建議改選 OpenAI 相容、Gemini 或 Anthropic 等自訂推論／翻譯引擎。",
                    "Note: Antigravity Built-in calls a lightweight model via the local language_server GetModelResponse RPC and consumes a small amount of your Antigravity subscription quota. If you prefer to avoid quota usage or account risk, choose a custom OpenAI-compatible, Gemini, or Anthropic engine instead.",
                    "注意：Antigravity 内蔵エンジンはローカル language_server の GetModelResponse RPC を通じて軽量モデルを呼び出し、Antigravity サブスクリプション枠を少量消費します。枠消費やアカウント制限が気になる場合は、OpenAI 互換・Gemini・Anthropic などのカスタムエンジンをご利用ください。",
                    "Not: Antigravity Yerleşik motoru, çeviri/çıkarım için yerel language_server GetModelResponse RPC üzerinden hafif bir model çağırır ve Antigravity abonelik kotanızdan az miktarda tüketir. Kota veya hesap riskinden kaçınmak isterseniz OpenAI uyumlu, Gemini veya Anthropic gibi özel bir motor seçin.",
                    "Lưu ý: Công cụ Tích hợp Antigravity gọi mô hình nhẹ qua RPC GetModelResponse của language_server cục bộ và tiêu tốn một lượng nhỏ hạn mức gói Antigravity. Nếu muốn tránh tiêu hao hạn mức, hãy chọn công cụ API tùy chỉnh như OpenAI-compatible, Gemini hoặc Anthropic.",
                    "참고: Antigravity 내장 엔진은 로컬 language_server의 GetModelResponse RPC로 경량 모델을 호출하며 Antigravity 구독 할당량을 소량 소비해요. 할당량 소비를 피하려면 OpenAI 호환, Gemini 또는 Anthropic 사용자 지정 엔진을 선택해 주세요.",
                    "Nota: O motor Integrado Antigravity chama um modelo leve via RPC GetModelResponse do language_server local e consome uma pequena parte da sua cota Antigravity. Se preferir evitar consumo de cota, escolha um motor personalizado compatível com OpenAI, Gemini ou Anthropic.",
                    "Примечание: встроенный движок Antigravity вызывает лёгкую модель через локальный RPC GetModelResponse и расходует небольшую часть вашей квоты Antigravity. Чтобы не расходовать квоту, выберите свой OpenAI-совместимый движок, Gemini или Anthropic.",
                    "Nota: el motor integrado de Antigravity llama a un modelo ligero mediante el RPC local GetModelResponse y consume una pequeña parte de tu cuota de Antigravity. Si prefieres no consumir cuota, elige un motor personalizado compatible con OpenAI, Gemini o Anthropic.",
                    "Hinweis: Die integrierte Antigravity-Engine ruft ein leichtes Modell über den lokalen GetModelResponse-RPC auf und verbraucht etwas Antigravity-Kontingent. Wenn du das vermeiden möchtest, wähle stattdessen eine eigene OpenAI-kompatible, Gemini- oder Anthropic-Engine.",
                    "Remarque : le moteur intégré Antigravity appelle un modèle léger via le RPC local GetModelResponse de language_server et consomme une petite part de votre quota Antigravity. Pour éviter d'utiliser votre quota, choisissez plutôt un moteur personnalisé compatible OpenAI, Gemini ou Anthropic.",
                    "Catatan: Mesin Bawaan Antigravity memanggil model ringan melalui RPC GetModelResponse lokal dari language_server dan menggunakan sebagian kecil kuota langganan Antigravity Anda. Jika ingin menghindari pemakaian kuota, pilih mesin kustom yang kompatibel dengan OpenAI, Gemini, atau Anthropic.",
                    "หมายเหตุ: เอ็นจินในตัว Antigravity เรียกโมเดลขนาดเล็กผ่าน RPC GetModelResponse ของ language_server ในเครื่อง และใช้โควตาสมาชิก Antigravity เล็กน้อย หากไม่ต้องการใช้โควตา แนะนำให้เลือกเอ็นจินกำหนดเองแบบ OpenAI-compatible, Gemini หรือ Anthropic แทน",
                    "Nota: Antigravity integrato chiama un modello leggero tramite l'RPC locale GetModelResponse di language_server e consuma una piccola parte della quota del tuo abbonamento Antigravity. Se preferisci evitare consumi di quota, scegli un motore personalizzato compatibile con OpenAI, Gemini o Anthropic.",
                    "Uwaga: wbudowany silnik Antigravity wywołuje lekki model przez lokalne RPC GetModelResponse w language_server i zużywa niewielką część limitu subskrypcji Antigravity. Jeśli wolisz uniknąć zużycia limitu, wybierz własny silnik zgodny z OpenAI, Gemini lub Anthropic.",
                    "ملاحظة: يستدعي محرك Antigravity المدمج نموذجاً خفيفاً عبر GetModelResponse RPC المحلي في language_server ويستهلك قدراً بسيطاً من حصة اشتراك Antigravity. إذا فضّلت تجنّب استهلاك الحصة، اختر محركاً مخصّصاً متوافقاً مع OpenAI أو Gemini أو Anthropic.",
                    "Примітка: вбудований рушій Antigravity викликає легку модель через локальний RPC GetModelResponse у language_server і витрачає невелику частину квоти Antigravity. Якщо хочете уникнути витрати квоти, виберіть власний OpenAI-сумісний рушій, Gemini або Anthropic.",
                    "הערה: מנוע Antigravity המובנה קורא למודל קל דרך GetModelResponse RPC המקומי ב-language_server וצורך חלק קטן ממכסת Antigravity שלך. אם תעדיף להימנע מצריכת מכסה, בחר במנוע מותאם תואם OpenAI,‏ Gemini או Anthropic.",
                    "Nota: Enjin Terbina Dalam Antigravity memanggil model ringan melalui RPC GetModelResponse tempatan pada language_server dan menggunakan sedikit kuota langganan Antigravity anda. Jika anda mahu mengelakkan penggunaan kuota, pilih enjin tersuai serasi OpenAI, Gemini atau Anthropic."
                )
            }
            draftMode != "inherit" -> {
                val serverNotice = currentProvider.notice.trim()
                val deeplHint = if (draftMode == "deepl") {
                    "Base URL 留空时，密钥以 :fx 结尾使用 Free，否则使用 Pro。".loc
                } else {
                    ""
                }
                listOf(serverNotice, deeplHint).filter { it.isNotEmpty() }.joinToString(" ")
            }
            else -> ""
        }
        if (providerNoticeText.isNotEmpty()) {
            val noticeTint = if (draftMode == "builtin" || currentProvider.notice.isNotBlank()) {
                colors.accentOrange
            } else {
                colors.accentIndigo
            }
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(10.dp))
                    .background(noticeTint.copy(alpha = if (colors.isDark) 0.14f else 0.10f))
                    .border(0.7.dp, noticeTint.copy(alpha = 0.38f), RoundedCornerShape(10.dp))
                    .padding(horizontal = 12.dp, vertical = 10.dp),
                verticalAlignment = Alignment.Top,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.Info,
                    contentDescription = null,
                    tint = noticeTint,
                    modifier = Modifier.padding(top = 1.dp).size(16.dp)
                )
                Text(
                    text = providerNoticeText,
                    color = colors.textPrimary,
                    fontSize = 12.sp,
                    lineHeight = 17.sp,
                    modifier = Modifier.weight(1f)
                )
            }
        }

        // Explicit switch button when draft is builtin or inherit while a different mode is active
        val showSwitchToSimpleMode = if (isTranslationTarget) {
            (draftMode == "inherit" || draftMode == "builtin") && draftMode != savedMode
        } else {
            draftMode == "builtin" && savedMode != "builtin"
        }
        if (showSwitchToSimpleMode) {
            Button(
                onClick = {
                    haptic.light()
                    val patch = if (isTranslationTarget) {
                        buildJsonObject {
                            put("translateEngineMode", if (draftMode == "inherit") "" else draftMode)
                        }
                    } else {
                        buildJsonObject { put("engineMode", "builtin") }
                    }
                    submitEnginePatch(patch, isTest = false)
                },
                enabled = isPaired && !isBusy,
                colors = ButtonDefaults.buttonColors(
                    containerColor = colors.accentIndigo,
                    contentColor = Color.White
                ),
                shape = RoundedCornerShape(12.dp),
                modifier = Modifier
                    .fillMaxWidth()
                    .height(46.dp)
            ) {
                if (isBusy) {
                    CircularProgressIndicator(
                        color = Color.White,
                        strokeWidth = 2.dp,
                        modifier = Modifier.size(16.dp)
                    )
                    Spacer(modifier = Modifier.width(8.dp))
                }
                Text(
                    text = if (isTranslationTarget && draftMode == "inherit") {
                        t20("保存为跟随智能辅助引擎", "儲存為跟隨智慧輔助引擎", "Save & Follow AI Assist Engine", "AI アシストエンジン追従で保存", "AI Yardım Motorunu İzle Olarak Kaydet", "Lưu theo động cơ Trợ lý AI", "AI 어시스트 엔진 따르기로 저장", "Salvar e Seguir Assistente de IA", "Сохранить следование за ИИ-ассистентом", "Guardar y seguir al Asistente IA", "Als KI-Assistent-Folgemodus speichern", "Enregistrer le suivi de l'Assistant IA", "Simpan & Ikuti Mesin Asisten AI", "บันทึกให้ใช้ตามเอนจินผู้ช่วย AI", "Salva e segui Assistente AI", "Zapisz i użyj silnika Asystenta AI", "حفظ كمتابعة لمحرك مساعد AI", "Зберегти як «Як у ШІ-помічника»", "שמירה כמעקב אחר מנוע עוזר AI", "Simpan & Ikut Enjin Pembantu AI")
                    } else {
                        t20("切换为 Antigravity 内置通道", "切換為 Antigravity 內建通道", "Use Antigravity Built-in", "Antigravity 内蔵を使用する", "Antigravity Dahili Kullan", "Dùng Tích hợp Antigravity", "Antigravity 내장 사용", "Usar Integrado Antigravity", "Встроенный Antigravity", "Usar integrado de Antigravity", "Antigravity integriert nutzen", "Utiliser Antigravity intégré", "Gunakan Bawaan Antigravity", "ใช้ Antigravity ในตัว", "Usa Antigravity integrato", "Użyj wbudowanego Antigravity", "استخدام المدمج في Antigravity", "Вбудований Antigravity", "שימוש ב-Antigravity מובנה", "Guna Antigravity Terbina Dalam")
                    },
                    fontSize = 14.5.sp,
                    fontWeight = FontWeight.SemiBold
                )
            }
        }

        // Section 2: Custom / Machine Engine Configuration
        if (draftMode != "builtin" && draftMode != "inherit") {
            if (usesBaseUrl && currentProvider.endpointPresets.isNotEmpty()) {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(
                        text = t20("常用接口预设", "常用端點預設", "Endpoint Presets", "エンドポイントプリセット", "Uç Nokta Ön Ayarları", "Mẫu điểm cuối", "엔드포인트 프리셋", "Predefinições de Endpoint", "Пресеты эндпоинтов", "Preajustes de endpoint", "Endpoint-Vorlagen", "Préréglages d'endpoint", "Preset Endpoint", "พรีเซ็ตปลายทาง", "Preset endpoint", "Presety endpointów", "إعدادات نقاط النهاية الجاهزة", "Пресети ендпойнтів", "תבניות נקודות קצה", "Pratetap Titik Akhir"),
                        color = colors.textSecondary,
                        fontSize = 12.5.sp,
                        fontWeight = FontWeight.Medium,
                        modifier = Modifier.padding(horizontal = 4.dp)
                    )
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .horizontalScroll(rememberScrollState()),
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        currentProvider.endpointPresets.forEach { preset ->
                            val isActivePreset = draftBaseUrl.trim().equals(preset.baseUrl.trim(), ignoreCase = true)
                            Box(
                                modifier = Modifier
                                    .clip(RoundedCornerShape(999.dp))
                                    .background(
                                        if (isActivePreset) colors.accentIndigo.copy(alpha = 0.16f)
                                        else colors.surface
                                    )
                                    .border(
                                        width = if (isActivePreset) 1.dp else 0.5.dp,
                                        color = if (isActivePreset) colors.accentIndigo else colors.border,
                                        shape = RoundedCornerShape(999.dp)
                                    )
                                    .clickable {
                                        haptic.light()
                                        dirty = true
                                        val slotSaved = com.antigravity.mobile.data.service.AIAssistCache.savedSlotProfile(
                                            status,
                                            draftMode,
                                            preset.baseUrl,
                                            isTranslationTarget
                                        )
                                        draftBaseUrl = slotSaved?.baseUrl?.trim()?.ifEmpty { null } ?: preset.baseUrl
                                        val restoredModel = slotSaved?.model?.trim()?.ifEmpty { null }
                                            ?: preset.defaultModel.trim().ifEmpty { null }
                                        if (restoredModel != null) {
                                            draftModel = restoredModel
                                        }
                                        draftApiKey = ""
                                        invalidateRemoteModelsAndFeedback()
                                    }
                                    .padding(horizontal = 12.dp, vertical = 7.dp)
                            ) {
                                Text(
                                    text = preset.label.ifBlank { preset.id },
                                    color = if (isActivePreset) colors.accentIndigo else colors.textPrimary,
                                    fontSize = 12.5.sp,
                                    fontWeight = if (isActivePreset) FontWeight.SemiBold else FontWeight.Medium
                                )
                            }
                        }
                    }
                }
            }

            if (hasFormFields) {
            SettingsSection(
                title = t20("凭据与接口", "憑證與端點", "Credentials & Endpoint", "認証情報とエンドポイント", "Kimlik Bilgileri ve Uç Nokta", "Thông tin xác thực & Điểm cuối", "자격 증명 및 엔드포인트", "Credenciais e Endpoint", "Учётные данные и эндпоинт", "Credenciales y endpoint", "Zugangsdaten & Endpoint", "Identifiants et endpoint", "Kredensial & Endpoint", "ข้อมูลยืนยันและปลายทาง", "Credenziali ed endpoint", "Dane dostępowe i endpoint", "بيانات الاعتماد ونقطة النهاية", "Облікові дані та ендпойнт", "אישורים ונקודת קצה", "Kelayakan & Titik Akhir"),
                footer = if (acceptsApiKey) t20(
                    "API Key 仅保存在本机网关配置文件（~/.multigravity/ai_assist_prefs.json，权限 0600），按服务商与域名隔离存储且不回传明文；切换服务商或地址后需重新配置对应凭据。",
                    "API Key 僅儲存在本機閘道設定檔（~/.multigravity/ai_assist_prefs.json，權限 0600），依服務商與網域隔離儲存且不回傳明文；切換服務商或位址後需重新設定對應憑證。",
                    "API keys are stored only in your local gateway file (~/.multigravity/ai_assist_prefs.json, chmod 0600), isolated per provider & host, and never echoed in cleartext.",
                    "API キーはローカルゲートウェイの設定ファイル（~/.multigravity/ai_assist_prefs.json、権限 0600）にプロバイダー・ホスト別に分離保存され、平文では返却されません。",
                    "API anahtarları yalnızca yerel ağ geçidi dosyanızda (~/.multigravity/ai_assist_prefs.json, chmod 0600) sağlayıcı ve sunucu bazında izole saklanır; düz metin olarak geri döndürülmez.",
                    "API Key chỉ lưu trong tệp Gateway cục bộ (~/.multigravity/ai_assist_prefs.json, chmod 0600), tách riêng theo nhà cung cấp & máy chủ và không bao giờ trả về dạng văn bản thuần.",
                    "API 키는 로컬 게이트웨이 파일(~/.multigravity/ai_assist_prefs.json, 권한 0600)에만 공급자·호스트별로 분리 저장되며 평문으로 반환되지 않아요.",
                    "As chaves de API são armazenadas apenas no arquivo local do gateway (~/.multigravity/ai_assist_prefs.json, chmod 0600), isoladas por provedor e host, e nunca retornadas em texto simples.",
                    "API-ключи хранятся только локально на шлюзе (~/.multigravity/ai_assist_prefs.json, права 0600), изолированно по провайдеру и хосту, и никогда не возвращаются в открытом виде.",
                    "Las claves API se guardan solo en el archivo local del gateway (~/.multigravity/ai_assist_prefs.json, chmod 0600), aisladas por proveedor y host, sin devolverse en texto plano.",
                    "API-Keys werden nur lokal in deiner Gateway-Datei (~/.multigravity/ai_assist_prefs.json, chmod 0600) pro Anbieter & Host getrennt gespeichert und nie im Klartext zurückgegeben.",
                    "Les clés API sont enregistrées uniquement dans le fichier local du gateway (~/.multigravity/ai_assist_prefs.json, chmod 0600), isolées par fournisseur et hôte, sans jamais être renvoyées en clair.",
                    "API key hanya disimpan di file gateway lokal (~/.multigravity/ai_assist_prefs.json, chmod 0600), terpisah per penyedia & host, dan tidak pernah dikembalikan dalam teks biasa.",
                    "API key จะเก็บไว้เฉพาะในไฟล์เกตเวย์ในเครื่อง (~/.multigravity/ai_assist_prefs.json, chmod 0600) แยกตามผู้ให้บริการและโฮสต์ โดยไม่ส่งคืนเป็นข้อความธรรมดา",
                    "Le API key sono salvate solo nel file locale del gateway (~/.multigravity/ai_assist_prefs.json, chmod 0600), isolate per provider e host, e mai restituite in chiaro.",
                    "Klucze API są zapisywane wyłącznie w lokalnym pliku bramki (~/.multigravity/ai_assist_prefs.json, chmod 0600), osobno dla dostawcy i hosta, i nigdy nie są zwracane jawnym tekstem.",
                    "تُحفَظ مفاتيح API فقط في ملف البوابة المحلية (~/.multigravity/ai_assist_prefs.json بصلاحيات 0600) معزولةً حسب المزوّد والمضيف ولا تُعاد كنص صريح.",
                    "API-ключі зберігаються лише локально на шлюзі (~/.multigravity/ai_assist_prefs.json, права 0600), ізольовано за провайдером і хостом, і ніколи не повертаються у відкритому вигляді.",
                    "מפתחות API נשמרים רק בקובץ ה-Gateway המקומי (~/.multigravity/ai_assist_prefs.json, הרשאות 0600), מבודדים לפי ספק ומארח, ואינם מוחזרים לעולם כטקסט גלוי.",
                    "Kunci API hanya disimpan dalam fail get laluan tempatan (~/.multigravity/ai_assist_prefs.json, chmod 0600), diasingkan mengikut pembekal & hos, dan tidak pernah dipulangkan sebagai teks biasa."
                ) else null
            ) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(12.dp))
                        .background(colors.surface)
                        .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                        .padding(14.dp),
                    verticalArrangement = Arrangement.spacedBy(14.dp)
                ) {
                    // API Key field + per-origin status badge
                    if (acceptsApiKey) {
                    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Text(
                                text = if (currentProvider.isTranslationOnly) {
                                    "API Key · ${if (requiresApiKey) "必填".loc else "选填".loc}"
                                } else {
                                    "API Key"
                                },
                                color = colors.textPrimary,
                                fontSize = 13.5.sp,
                                fontWeight = FontWeight.Medium,
                                maxLines = 1,
                                softWrap = false,
                                modifier = Modifier.padding(end = 8.dp)
                            )
                            Row(
                                modifier = Modifier.weight(1f, fill = false),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(8.dp)
                            ) {
                                if (slotSavedMasked != null) {
                                    Text(
                                        text = t20("已保存 $slotSavedMasked", "已儲存 $slotSavedMasked", "Saved $slotSavedMasked", "保存済み $slotSavedMasked", "Kayıtlı $slotSavedMasked", "Đã lưu $slotSavedMasked", "저장됨 $slotSavedMasked", "Salva $slotSavedMasked", "Сохранён $slotSavedMasked", "Guardada $slotSavedMasked", "Gespeichert $slotSavedMasked", "Enregistrée $slotSavedMasked", "Tersimpan $slotSavedMasked", "บันทึกแล้ว $slotSavedMasked", "Salvata $slotSavedMasked", "Zapisano $slotSavedMasked", "محفوظ $slotSavedMasked", "Збережено $slotSavedMasked", "נשמר $slotSavedMasked", "Disimpan $slotSavedMasked"),
                                        color = colors.accentGreen,
                                        fontSize = 11.5.sp,
                                        fontWeight = FontWeight.Medium,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier.weight(1f, fill = false)
                                    )
                                    Text(
                                        text = t20("清除", "清除", "Clear", "消去", "Temizle", "Xóa", "지우기", "Limpar", "Очистить", "Borrar", "Löschen", "Effacer", "Hapus", "ล้าง", "Cancella", "Wyczyść", "مسح", "Очистити", "ניקוי", "Kosongkan"),
                                        color = colors.accentRed,
                                        fontSize = 11.5.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        maxLines = 1,
                                        softWrap = false,
                                        modifier = Modifier
                                            .clip(RoundedCornerShape(6.dp))
                                            .clickable(enabled = isPaired && !isBusy) {
                                                haptic.light()
                                                submitEnginePatch(
                                                    buildEnginePatch(isTest = false, overrideApiKey = ""),
                                                    isTest = false,
                                                    isClearingKey = true
                                                )
                                            }
                                            .padding(horizontal = 4.dp, vertical = 2.dp)
                                    )
                                } else {
                                    Text(
                                        text = if (requiresApiKey) {
                                            t20("本域未保存", "此網域未儲存", "Not saved for host", "このホストは未保存", "Bu sunucu için kayıtlı değil", "Chưa lưu cho máy chủ này", "이 호스트에 미저장", "Não salva para este host", "Не сохранён для хоста", "No guardada para este host", "Für Host nicht gespeichert", "Non enregistrée pour cet hôte", "Belum tersimpan di host ini", "ยังไม่บันทึกสำหรับโฮสต์นี้", "Non salvata per l'host", "Nie zapisano dla hosta", "غير محفوظ لهذا المضيف", "Не збережено для хоста", "לא נשמר למארח זה", "Tidak disimpan untuk hos ini")
                                        } else {
                                            "选填".loc
                                        },
                                        color = colors.textMuted,
                                        fontSize = 11.5.sp,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                            }
                        }

                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(9.dp))
                                .background(colors.background)
                                .border(0.5.dp, colors.border, RoundedCornerShape(9.dp))
                                .padding(horizontal = 12.dp, vertical = 10.dp),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Box(modifier = Modifier.weight(1f)) {
                                if (draftApiKey.isEmpty()) {
                                    val keyHint = when {
                                        slotSavedMasked != null -> t20(
                                            "已保存在本机网关，留空仅在同域名复用",
                                            "已儲存在本機閘道，留空僅於同網域沿用",
                                            "Saved locally; leave blank for same host",
                                            "保存済み（同一ホストは空欄で再利用）",
                                            "Yerel kayıtlı; aynı sunucu için boş bırakın",
                                            "Đã lưu cục bộ; để trống để dùng lại cùng máy chủ",
                                            "로컬에 저장됨(동일 호스트는 비워 두면 재사용)",
                                            "Salva localmente; deixe vazio para o mesmo host",
                                            "Сохранён локально; оставьте пустым для этого хоста",
                                            "Guardada localmente; déjalo vacío para el mismo host",
                                            "Lokal gespeichert; für denselben Host leer lassen",
                                            "Enregistrée localement ; laisser vide pour le même hôte",
                                            "Tersimpan lokal; biarkan kosong untuk host yang sama",
                                            "บันทึกไว้ในเครื่องแล้ว เว้นว่างไว้เพื่อใช้กับโฮสต์เดิม",
                                            "Salvata in locale; lascia vuoto per lo stesso host",
                                            "Zapisano lokalnie; pozostaw puste dla tego samego hosta",
                                            "محفوظ محلياً؛ اتركه فارغاً لنفس المضيف",
                                            "Збережено локально; залиште порожнім для цього хоста",
                                            "נשמר מקומית; השאר ריק עבור אותו מארח",
                                            "Disimpan secara tempatan; biarkan kosong untuk hos yang sama"
                                        )
                                        !requiresApiKey -> currentProvider.keyPlaceholder.ifBlank {
                                            t20(
                                                "可选（本地服务通常无需 Key）",
                                                "選填（本機服務通常無需 Key）",
                                                "Optional for local endpoints",
                                                "任意（ローカルサービスでは通常不要）",
                                                "Yerel uç noktalar için isteğe bağlı",
                                                "Tùy chọn cho điểm cuối cục bộ",
                                                "로컬 엔드포인트에서는 선택 사항",
                                                "Opcional para endpoints locais",
                                                "Необязательно для локальных серверов",
                                                "Opcional para endpoints locales",
                                                "Optional für lokale Endpoints",
                                                "Optionnel pour les endpoints locaux",
                                                "Opsional untuk endpoint lokal",
                                                "ไม่บังคับสำหรับปลายทางในเครื่อง",
                                                "Opzionale per endpoint locali",
                                                "Opcjonalne dla lokalnych endpointów",
                                                "اختياري لنقاط النهاية المحلية",
                                                "Необов’язково для локальних ендпойнтів",
                                                "אופציונלי לנקודות קצה מקומיות",
                                                "Pilihan untuk titik akhir tempatan"
                                            )
                                        }
                                        else -> currentProvider.keyPlaceholder.ifBlank { "sk-..." }
                                    }
                                    Text(
                                        text = keyHint,
                                        color = colors.textMuted,
                                        fontSize = 13.sp,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                                CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
                                    BasicTextField(
                                        value = draftApiKey,
                                        onValueChange = {
                                            dirty = true
                                            draftApiKey = it
                                            feedbackMsg = null
                                            feedbackOk = null
                                        },
                                        singleLine = true,
                                        textStyle = TextStyle(
                                            color = colors.textPrimary,
                                            fontSize = 13.5.sp,
                                            fontFamily = FontFamily.Monospace
                                        ),
                                        cursorBrush = SolidColor(colors.accentIndigo),
                                        visualTransformation = if (showKeyPlaintext) VisualTransformation.None else PasswordVisualTransformation(),
                                        keyboardOptions = KeyboardOptions(
                                            autoCorrectEnabled = false,
                                            keyboardType = KeyboardType.Password
                                        ),
                                        modifier = Modifier.fillMaxWidth()
                                    )
                                }
                            }
                            Spacer(modifier = Modifier.width(8.dp))
                            Text(
                                text = if (showKeyPlaintext) t20("隐藏", "隱藏", "Hide", "隠す", "Gizle", "Ẩn", "숨기기", "Ocultar", "Скрыть", "Ocultar", "Verbergen", "Masquer", "Sembunyikan", "ซ่อน", "Nascondi", "Ukryj", "إخفاء", "Сховати", "הסתרה", "Sembunyi") else t20("显示", "顯示", "Show", "表示", "Göster", "Hiện", "표시", "Mostrar", "Показать", "Mostrar", "Zeigen", "Afficher", "Tampilkan", "แสดง", "Mostra", "Pokaż", "إظهار", "Показати", "הצגה", "Papar"),
                                color = colors.accentBlue,
                                fontSize = 12.sp,
                                fontWeight = FontWeight.Medium,
                                modifier = Modifier
                                    .clip(RoundedCornerShape(6.dp))
                                    .clickable { showKeyPlaintext = !showKeyPlaintext }
                                    .padding(horizontal = 4.dp, vertical = 2.dp)
                            )
                        }
                    }
                    }

                    // Base URL field
                    if (usesBaseUrl) {
                    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        Text(
                            text = if (draftMode == "deeplx") "Base URL · ${"必填".loc}" else "Base URL",
                            color = colors.textPrimary,
                            fontSize = 13.5.sp,
                            fontWeight = FontWeight.Medium
                        )
                        CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(9.dp))
                                    .background(colors.background)
                                    .border(0.5.dp, colors.border, RoundedCornerShape(9.dp))
                                    .padding(horizontal = 12.dp, vertical = 10.dp)
                            ) {
                                if (draftBaseUrl.isEmpty()) {
                                    Text(
                                        text = if (draftMode == "deepl") "Free / Pro" else currentProvider.defaultBaseUrl.ifBlank { "https://..." },
                                        color = colors.textMuted,
                                        fontSize = 13.sp,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                                BasicTextField(
                                    value = draftBaseUrl,
                                    onValueChange = {
                                        dirty = true
                                        draftBaseUrl = it
                                        invalidateRemoteModelsAndFeedback()
                                    },
                                    singleLine = true,
                                    textStyle = TextStyle(
                                        color = colors.textPrimary,
                                        fontSize = 13.5.sp,
                                        fontFamily = FontFamily.Monospace
                                    ),
                                    cursorBrush = SolidColor(colors.accentIndigo),
                                    keyboardOptions = KeyboardOptions(
                                        autoCorrectEnabled = false,
                                        keyboardType = KeyboardType.Uri
                                    ),
                                    modifier = Modifier.fillMaxWidth()
                                )
                            }
                        }
                    }
                    }

                    // Model ID field + Remote /models picker + Recommended pills
                    if (usesModel) {
                    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Text(
                                text = t20("轻量模型 ID", "輕量模型 ID", "Lightweight Model ID", "軽量モデル ID", "Hafif Model ID", "ID mô hình nhẹ", "경량 모델 ID", "ID do Modelo Leve", "ID лёгкой модели", "ID de modelo ligero", "Leichtgewichts-Modell-ID", "ID du modèle léger", "ID Model Ringan", "ID โมเดลขนาดเล็ก", "ID modello leggero", "ID lekkiego modelu", "معرّف النموذج الخفيف", "ID легкої моделі", "מזהה מודל קל", "ID Model Ringan"),
                                color = colors.textPrimary,
                                fontSize = 13.5.sp,
                                fontWeight = FontWeight.Medium,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f, fill = false).padding(end = 8.dp)
                            )
                            if (currentProvider.supportsModelFetch) {
                                Row(
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(999.dp))
                                        .background(colors.accentIndigo.copy(alpha = 0.12f))
                                        .clickable(enabled = isPaired && !isFetchingModels) {
                                            haptic.light()
                                            if (hasCachedModelsForSlot) {
                                                remoteModelSearch = ""
                                                showRemoteModelsDialog = true
                                            } else {
                                                triggerFetchRemoteModels(openPickerOnSuccess = true)
                                            }
                                        }
                                        .padding(horizontal = 10.dp, vertical = 5.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(5.dp)
                                ) {
                                    if (isFetchingModels) {
                                        CircularProgressIndicator(
                                            color = colors.accentIndigo,
                                            strokeWidth = 1.8.dp,
                                            modifier = Modifier.size(12.dp)
                                        )
                                    }
                                    Text(
                                        text = when {
                                            isFetchingModels -> t20("拉取中...", "取得中...", "Fetching...", "取得中...", "Alınıyor...", "Đang tải...", "불러오는 중...", "Buscando...", "Загрузка...", "Obteniendo...", "Lädt...", "Chargement...", "Memuat...", "กำลังดึง...", "Caricamento...", "Pobieranie...", "جارٍ الجلب...", "Завантаження...", "טוען...", "Mendapatkan...")
                                            hasCachedModelsForSlot -> t20(
                                                "选择模型 (${remoteModels.size})",
                                                "選擇模型 (${remoteModels.size})",
                                                "Pick Model (${remoteModels.size})",
                                                "モデル選択 (${remoteModels.size})",
                                                "Model Seç (${remoteModels.size})",
                                                "Chọn mô hình (${remoteModels.size})",
                                                "모델 선택 (${remoteModels.size})",
                                                "Escolher Modelo (${remoteModels.size})",
                                                "Модели (${remoteModels.size})",
                                                "Elegir modelo (${remoteModels.size})",
                                                "Modell (${remoteModels.size})",
                                                "Modèles (${remoteModels.size})",
                                                "Pilih Model (${remoteModels.size})",
                                                "เลือกโมเดล (${remoteModels.size})",
                                                "Modelli (${remoteModels.size})",
                                                "Modele (${remoteModels.size})",
                                                "اختيار نموذج (${remoteModels.size})",
                                                "Моделі (${remoteModels.size})",
                                                "בחירת מודל (${remoteModels.size})",
                                                "Pilih Model (${remoteModels.size})"
                                            )
                                            else -> t20("拉取可用模型", "取得可用模型", "Fetch Models", "モデル一覧を取得", "Modelleri Getir", "Tải mô hình", "모델 불러오기", "Buscar Modelos", "Загрузить модели", "Obtener modelos", "Modelle laden", "Charger modèles", "Muat Model", "ดึงโมเดล", "Carica modelli", "Pobierz modele", "جلب النماذج", "Отримати моделі", "טעינת מודלים", "Dapatkan Model")
                                        },
                                        color = colors.accentIndigo,
                                        fontSize = 12.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        maxLines = 1,
                                        softWrap = false
                                    )
                                }
                            }
                        }

                        Box(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(9.dp))
                                .background(colors.background)
                                .border(0.5.dp, colors.border, RoundedCornerShape(9.dp))
                                .padding(horizontal = 12.dp, vertical = 10.dp)
                        ) {
                            if (draftModel.isEmpty()) {
                                Text(
                                    text = currentProvider.defaultModel.ifBlank { "model-id" },
                                    color = colors.textMuted,
                                    fontSize = 13.sp,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                            BasicTextField(
                                value = draftModel,
                                onValueChange = {
                                    dirty = true
                                    draftModel = it
                                    feedbackMsg = null
                                    feedbackOk = null
                                },
                                singleLine = true,
                                textStyle = TextStyle(
                                    color = colors.textPrimary,
                                    fontSize = 13.5.sp,
                                    fontFamily = FontFamily.Monospace
                                ),
                                cursorBrush = SolidColor(colors.accentIndigo),
                                keyboardOptions = KeyboardOptions(autoCorrectEnabled = false),
                                modifier = Modifier.fillMaxWidth()
                            )
                        }

                        if (!remoteModelsError.isNullOrBlank()) {
                            Text(
                                text = remoteModelsError.orEmpty(),
                                color = colors.accentRed,
                                fontSize = 12.sp,
                                lineHeight = 16.sp
                            )
                        }

                        if (currentProvider.recommendedModels.isNotEmpty()) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .horizontalScroll(rememberScrollState()),
                                horizontalArrangement = Arrangement.spacedBy(6.dp)
                            ) {
                                currentProvider.recommendedModels.forEach { rec ->
                                    val active = draftModel.trim() == rec
                                    Box(
                                        modifier = Modifier
                                            .clip(RoundedCornerShape(8.dp))
                                            .background(
                                                if (active) colors.accentIndigo.copy(alpha = 0.16f)
                                                else colors.background
                                            )
                                            .border(
                                                width = if (active) 1.dp else 0.5.dp,
                                                color = if (active) colors.accentIndigo else colors.border,
                                                shape = RoundedCornerShape(8.dp)
                                            )
                                            .clickable {
                                                haptic.light()
                                                dirty = true
                                                draftModel = rec
                                                feedbackMsg = null
                                                feedbackOk = null
                                            }
                                            .padding(horizontal = 9.dp, vertical = 5.dp)
                                    ) {
                                        Text(
                                            text = rec,
                                            color = if (active) colors.accentIndigo else colors.textSecondary,
                                            fontSize = 11.5.sp,
                                            fontFamily = FontFamily.Monospace
                                        )
                                    }
                                }
                            }
                        }
                    }
                    }
                }
            }
            }

            Spacer(modifier = Modifier.height(8.dp))
        } else {
            // Feedback Banner for built-in / inherit draft modes
            if (!feedbackMsg.isNullOrBlank()) {
                val isSuccess = feedbackOk == true
                val accent = if (isSuccess) colors.accentGreen else colors.accentRed
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(10.dp))
                        .background(accent.copy(alpha = 0.12f))
                        .border(0.5.dp, accent.copy(alpha = 0.35f), RoundedCornerShape(10.dp))
                        .padding(horizontal = 12.dp, vertical = 10.dp),
                    verticalAlignment = Alignment.Top,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Icon(
                        imageVector = if (isSuccess) Icons.Default.Check else Icons.Default.Close,
                        contentDescription = null,
                        tint = accent,
                        modifier = Modifier
                            .padding(top = 1.dp)
                            .size(16.dp)
                    )
                    Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                        Text(
                            text = feedbackMsg.orEmpty(),
                            color = colors.textPrimary,
                            fontSize = 13.sp,
                            lineHeight = 18.sp
                        )
                        if (isSuccess && feedbackLatencyMs > 0L) {
                            Text(
                                text = L10n.formatLatencyMs(feedbackLatencyMs),
                                color = colors.textSecondary,
                                fontSize = 11.5.sp
                            )
                        }
                    }
                }
            }
            Spacer(modifier = Modifier.height(16.dp))
        }
        }

        // Pinned bottom CTA footer for custom API providers: always visible above system gesture/navigation bar
        if (isCustomProviderDraft) {
            HorizontalDivider(thickness = 0.5.dp, color = colors.border.copy(alpha = 0.7f))
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .background(colors.background)
                    .navigationBarsPadding()
                    .padding(horizontal = 16.dp, vertical = 12.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                if (!feedbackMsg.isNullOrBlank()) {
                    val isSuccess = feedbackOk == true
                    val accent = if (isSuccess) colors.accentGreen else colors.accentRed
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(10.dp))
                            .background(accent.copy(alpha = 0.12f))
                            .border(0.5.dp, accent.copy(alpha = 0.35f), RoundedCornerShape(10.dp))
                            .padding(horizontal = 12.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.Top,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Icon(
                            imageVector = if (isSuccess) Icons.Default.Check else Icons.Default.Close,
                            contentDescription = null,
                            tint = accent,
                            modifier = Modifier
                                .padding(top = 1.dp)
                                .size(16.dp)
                        )
                        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                            Text(
                                text = feedbackMsg.orEmpty(),
                                color = colors.textPrimary,
                                fontSize = 13.sp,
                                lineHeight = 18.sp
                            )
                            if (isSuccess && feedbackLatencyMs > 0L) {
                                Text(
                                    text = L10n.formatLatencyMs(feedbackLatencyMs),
                                    color = colors.textSecondary,
                                    fontSize = 11.5.sp
                                )
                            }
                        }
                    }
                }

                // Action Buttons: Save Only & Save & Test
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    OutlinedButton(
                        onClick = {
                            haptic.light()
                            submitEnginePatch(buildEnginePatch(isTest = false), isTest = false)
                        },
                        enabled = isPaired && !isBusy,
                        shape = RoundedCornerShape(12.dp),
                        contentPadding = PaddingValues(horizontal = 12.dp, vertical = 0.dp),
                        modifier = Modifier
                            .weight(1f)
                            .heightIn(min = 46.dp)
                    ) {
                        Text(
                            text = t20("仅保存", "僅儲存", "Save", "保存のみ", "Kaydet", "Lưu", "저장", "Salvar", "Сохранить", "Guardar", "Speichern", "Enregistrer", "Simpan", "บันทึก", "Salva", "Zapisz", "حفظ", "Зберегти", "שמירה", "Simpan"),
                            color = colors.textPrimary,
                            fontSize = 14.sp,
                            fontWeight = FontWeight.Medium,
                            maxLines = 1,
                            softWrap = false,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                    Button(
                        onClick = {
                            haptic.light()
                            submitEnginePatch(buildEnginePatch(isTest = true), isTest = true)
                        },
                        enabled = isPaired && !isBusy,
                        colors = ButtonDefaults.buttonColors(
                            containerColor = colors.accentIndigo,
                            contentColor = Color.White
                        ),
                        shape = RoundedCornerShape(12.dp),
                        contentPadding = PaddingValues(horizontal = 12.dp, vertical = 0.dp),
                        modifier = Modifier
                            .weight(1.35f)
                            .heightIn(min = 46.dp)
                    ) {
                        if (isBusy) {
                            CircularProgressIndicator(
                                color = Color.White,
                                strokeWidth = 2.dp,
                                modifier = Modifier.size(16.dp)
                            )
                            Spacer(modifier = Modifier.width(8.dp))
                        }
                        Text(
                            text = t20("保存并测试", "儲存並測試", "Save & Test", "保存してテスト", "Kaydet ve Test Et", "Lưu & Kiểm tra", "저장 및 테스트", "Salvar e Testar", "Сохранить и тест", "Guardar y probar", "Speichern & Testen", "Enregistrer et tester", "Simpan & Tes", "บันทึกและทดสอบ", "Salva e testa", "Zapisz i testuj", "حفظ واختبار", "Зберегти й тест", "שמירה ובדיקה", "Simpan & Uji"),
                            fontSize = 14.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            softWrap = false,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }
            }
        }
    }

    // Searchable Remote /models Picker Dialog
    if (showRemoteModelsDialog) {
        val query = remoteModelSearch.trim().lowercase(java.util.Locale.ROOT)
        val filtered = remember(remoteModels, query) {
            if (query.isEmpty()) remoteModels
            else remoteModels.filter {
                it.id.lowercase(java.util.Locale.ROOT).contains(query) ||
                    it.name.lowercase(java.util.Locale.ROOT).contains(query)
            }
        }
        AlertDialog(
            onDismissRequest = { showRemoteModelsDialog = false },
            containerColor = colors.surface,
            title = {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        text = t20("选择可用模型", "選擇可用模型", "Select Model", "モデルを選択", "Model Seç", "Chọn mô hình", "모델 선택", "Selecionar Modelo", "Выберите модель", "Seleccionar modelo", "Modell auswählen", "Choisir un modèle", "Pilih Model", "เลือกโมเดล", "Seleziona modello", "Wybierz model", "اختيار نموذج", "Виберіть модель", "בחירת מודל", "Pilih Model"),
                        color = colors.textPrimary,
                        fontSize = 16.sp,
                        fontWeight = FontWeight.SemiBold
                    )
                    IconButton(
                        onClick = {
                            haptic.light()
                            triggerFetchRemoteModels(openPickerOnSuccess = false)
                        },
                        enabled = !isFetchingModels,
                        modifier = Modifier.size(32.dp)
                    ) {
                        if (isFetchingModels) {
                            CircularProgressIndicator(
                                color = colors.accentIndigo,
                                strokeWidth = 2.dp,
                                modifier = Modifier.size(16.dp)
                            )
                        } else {
                            Icon(
                                imageVector = Icons.Default.Refresh,
                                contentDescription = t20("刷新", "重新整理", "Refresh", "更新", "Yenile", "Làm mới", "새로고침", "Atualizar", "Обновить", "Actualizar", "Aktualisieren", "Actualiser", "Muat ulang", "รีเฟรช", "Aggiorna", "Odśwież", "تحديث", "Оновити", "רענון", "Segar semula"),
                                tint = colors.accentBlue,
                                modifier = Modifier.size(18.dp)
                            )
                        }
                    }
                }
            },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(8.dp))
                            .background(colors.background)
                            .border(0.5.dp, colors.border, RoundedCornerShape(8.dp))
                            .padding(horizontal = 10.dp, vertical = 8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Default.Search,
                            contentDescription = null,
                            tint = colors.textMuted,
                            modifier = Modifier.size(16.dp)
                        )
                        Box(modifier = Modifier.weight(1f)) {
                            if (remoteModelSearch.isEmpty()) {
                                Text(
                                    text = t20("搜索模型 ID...", "搜尋模型 ID...", "Search model ID...", "モデル ID を検索...", "Model ID ara...", "Tìm ID mô hình...", "모델 ID 검색...", "Buscar ID do modelo...", "Поиск ID модели...", "Buscar ID de modelo...", "Modell-ID suchen...", "Rechercher un ID de modèle...", "Cari ID model...", "ค้นหา ID โมเดล...", "Cerca ID modello...", "Szukaj ID modelu...", "ابحث في معرّف النموذج...", "Пошук ID моделі...", "חיפוש מזהה מודל...", "Cari ID model..."),
                                    color = colors.textMuted,
                                    fontSize = 13.sp
                                )
                            }
                            BasicTextField(
                                value = remoteModelSearch,
                                onValueChange = { remoteModelSearch = it },
                                singleLine = true,
                                textStyle = TextStyle(color = colors.textPrimary, fontSize = 13.sp),
                                cursorBrush = SolidColor(colors.accentIndigo),
                                modifier = Modifier.fillMaxWidth()
                            )
                        }
                    }
                    if (!remoteModelsError.isNullOrBlank()) {
                        Text(
                            text = remoteModelsError.orEmpty(),
                            color = colors.accentRed,
                            fontSize = 12.sp
                        )
                    }
                    if (filtered.isEmpty()) {
                        Text(
                            text = t20("无匹配模型", "無符合的模型", "No matching models", "一致するモデルがありません", "Eşleşen model yok", "Không có mô hình phù hợp", "일치하는 모델이 없어요", "Nenhum modelo encontrado", "Подходящих моделей нет", "Sin modelos coincidentes", "Keine passenden Modelle", "Aucun modèle correspondant", "Tidak ada model cocok", "ไม่พบโมเดลที่ตรงกัน", "Nessun modello corrispondente", "Brak pasujących modeli", "لا توجد نماذج مطابقة", "Немає відповідних моделей", "אין מודלים תואמים", "Tiada model yang sepadan"),
                            color = colors.textSecondary,
                            fontSize = 13.sp,
                            modifier = Modifier.padding(vertical = 16.dp)
                        )
                    } else {
                        LazyColumn(
                            modifier = Modifier
                                .fillMaxWidth()
                                .heightIn(max = 300.dp)
                        ) {
                            items(filtered, key = { it.id }) { item ->
                                val isCurrent = draftModel.trim() == item.id
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clickable {
                                            haptic.light()
                                            dirty = true
                                            draftModel = item.id
                                            feedbackMsg = null
                                            feedbackOk = null
                                            showRemoteModelsDialog = false
                                        }
                                        .padding(vertical = 9.dp, horizontal = 4.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.SpaceBetween
                                ) {
                                    Column(modifier = Modifier.weight(1f)) {
                                        Text(
                                            text = item.id,
                                            color = if (isCurrent) colors.accentIndigo else colors.textPrimary,
                                            fontSize = 13.sp,
                                            fontFamily = FontFamily.Monospace,
                                            fontWeight = if (isCurrent) FontWeight.SemiBold else FontWeight.Normal,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                        if (item.name.isNotBlank() && item.name != item.id) {
                                            Text(
                                                text = item.name,
                                                color = colors.textSecondary,
                                                fontSize = 11.5.sp,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis
                                            )
                                        }
                                    }
                                    if (isCurrent) {
                                        Icon(
                                            imageVector = Icons.Default.Check,
                                            contentDescription = null,
                                            tint = colors.accentIndigo,
                                            modifier = Modifier.size(16.dp)
                                        )
                                    }
                                }
                                HorizontalDivider(color = colors.separator.copy(alpha = 0.25f), thickness = 0.5.dp)
                            }
                        }
                    }
                }
            },
            confirmButton = {
                TextButton(onClick = { showRemoteModelsDialog = false }) {
                    Text(
                        text = t20("关闭", "關閉", "Close", "閉じる", "Kapat", "Đóng", "닫기", "Fechar", "Закрыть", "Cerrar", "Schließen", "Fermer", "Tutup", "ปิด", "Chiudi", "Zamknij", "إغلاق", "Закрити", "סגירה", "Tutup"),
                        color = colors.accentBlue
                    )
                }
            }
        )
    }
}

@Composable
private fun AIAssistLogsSubpageContent(
    isPaired: Boolean
) {
    val colors = AntigravityTheme.colors
    val scope = rememberCoroutineScope()
    var logsResponse by remember { mutableStateOf<com.antigravity.mobile.data.service.TranslationLogsResponse?>(null) }
    var isLoading by remember { mutableStateOf(false) }
    var statusFilter by remember { mutableStateOf("") }
    var errorMsg by remember { mutableStateOf<String?>(null) }

    fun t20(
        zh: String,
        zhHant: String,
        en: String,
        ja: String,
        tr: String,
        vi: String,
        ko: String,
        ptBR: String,
        ru: String,
        es: String,
        de: String,
        fr: String,
        id: String,
        th: String,
        it: String,
        pl: String,
        ar: String,
        uk: String,
        he: String,
        ms: String
    ): String = when (L10n.currentLang) {
        L10n.AppLang.EN -> en
        L10n.AppLang.JA -> ja
        L10n.AppLang.TR -> tr
        L10n.AppLang.VI -> vi
        L10n.AppLang.KO -> ko
        L10n.AppLang.PT_BR -> ptBR
        L10n.AppLang.RU -> ru
        L10n.AppLang.ES -> es
        L10n.AppLang.DE -> de
        L10n.AppLang.FR -> fr
        L10n.AppLang.ID -> id
        L10n.AppLang.TH -> th
        L10n.AppLang.IT -> it
        L10n.AppLang.PL -> pl
        L10n.AppLang.AR -> ar
        L10n.AppLang.UK -> uk
        L10n.AppLang.HE -> he
        L10n.AppLang.MS -> ms
        L10n.AppLang.ZH_HANT -> zhHant
        L10n.AppLang.ZH -> zh
    }

    fun reload() {
        if (!isPaired) return
        isLoading = true
        errorMsg = null
        scope.launch {
            val res = ApiClient.defaultInstance?.fetchAIAssistLogs(limit = 100, status = statusFilter)
            isLoading = false
            if (res != null && res.isSuccess) {
                logsResponse = res.getOrThrow()
            } else {
                errorMsg = res?.exceptionOrNull()?.message ?: t20("加载失败", "載入失敗", "Failed to load", "読み込み失敗", "Yüklenemedi", "Tải thất bại", "불러오기 실패", "Falha ao carregar", "Ошибка загрузки", "Error al cargar", "Laden fehlgeschlagen", "Échec du chargement", "Gagal memuat", "โหลดไม่สำเร็จ", "Caricamento non riuscito", "Nie udało się wczytać", "فشل التحميل", "Помилка завантаження", "הטעינה נכשלה", "Gagal dimuat")
            }
        }
    }

    LaunchedEffect(isPaired, statusFilter) { reload() }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .padding(horizontal = 16.dp, vertical = 12.dp)
            .navigationBarsPadding(),
        verticalArrangement = Arrangement.spacedBy(12.dp)
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically
        ) {
            Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                listOf(
                    "" to t20("全部", "全部", "All", "すべて", "Tümü", "Tất cả", "전체", "Todos", "Все", "Todos", "Alle", "Tous", "Semua", "ทั้งหมด", "Tutti", "Wszystkie", "الكل", "Усі", "הכול", "Semua"),
                    "error" to t20("仅错误", "僅錯誤", "Errors", "エラー", "Hatalar", "Lỗi", "오류", "Erros", "Ошибки", "Errores", "Fehler", "Erreurs", "Error", "ข้อผิดพลาด", "Errori", "Błędy", "الأخطاء", "Помилки", "שגיאות", "Ralat"),
                    "cache_hit" to t20("缓存命中", "快取命中", "Cache", "キャッシュ", "Önbellek", "Bộ đệm", "캐시", "Cache", "Кэш", "Caché", "Cache", "Cache", "Cache", "แคช", "Cache", "Cache", "الذاكرة المؤقتة", "Кеш", "מטמון", "Cache")
                ).forEach { (key, label) ->
                    val selected = statusFilter == key
                    Box(
                        modifier = Modifier
                            .clip(RoundedCornerShape(999.dp))
                            .background(if (selected) colors.accentIndigo else colors.surface)
                            .border(0.5.dp, if (selected) Color.Transparent else colors.border, RoundedCornerShape(999.dp))
                            .clickable { statusFilter = key }
                            .padding(horizontal = 10.dp, vertical = 5.dp)
                    ) {
                        Text(
                            text = label,
                            color = if (selected) Color.White else colors.textSecondary,
                            fontSize = 12.sp,
                            fontWeight = FontWeight.Medium
                        )
                    }
                }
            }
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(
                    text = t20("刷新", "重新整理", "Refresh", "更新", "Yenile", "Làm mới", "새로고침", "Atualizar", "Обновить", "Actualizar", "Neu laden", "Actualiser", "Muat ulang", "รีเฟรช", "Aggiorna", "Odśwież", "تحديث", "Оновити", "רענון", "Segar semula"),
                    color = colors.accentBlue,
                    fontSize = 13.sp,
                    fontWeight = FontWeight.Medium,
                    modifier = Modifier.clickable { reload() }.padding(4.dp)
                )
                Text(
                    text = t20("清空", "清空", "Clear", "消去", "Temizle", "Xóa", "비우기", "Limpar", "Очистить", "Limpiar", "Leeren", "Vider", "Bersihkan", "ล้าง", "Svuota", "Wyczyść", "مسح", "Очистити", "ניקוי", "Kosongkan"),
                    color = colors.accentRed,
                    fontSize = 13.sp,
                    fontWeight = FontWeight.Medium,
                    modifier = Modifier.clickable {
                        scope.launch {
                            ApiClient.defaultInstance?.clearAIAssistLogs()
                            reload()
                        }
                    }.padding(4.dp)
                )
            }
        }

        if (isLoading && logsResponse == null) {
            Box(modifier = Modifier.fillMaxWidth().padding(24.dp), contentAlignment = Alignment.Center) {
                CircularProgressIndicator(color = colors.accentIndigo, strokeWidth = 2.dp, modifier = Modifier.size(22.dp))
            }
        } else if (!errorMsg.isNullOrBlank()) {
            Text(text = errorMsg.orEmpty(), color = colors.accentRed, fontSize = 13.sp)
        } else {
            val entries = logsResponse?.entries.orEmpty()
            if (entries.isEmpty()) {
                Box(modifier = Modifier.fillMaxWidth().padding(28.dp), contentAlignment = Alignment.Center) {
                    Text(
                        text = t20("暂无翻译日志记录", "暫無翻譯日誌記錄", "No translation logs yet.", "翻訳ログはまだありません。", "Henüz çeviri günlüğü yok.", "Chưa có nhật ký dịch nào.", "아직 번역 로그가 없어요.", "Ainda não há logs de tradução.", "Логов перевода пока нет.", "Aún no hay registros de traducción.", "Noch keine Übersetzungs-Logs.", "Aucun journal de traduction pour l'instant.", "Belum ada log terjemahan.", "ยังไม่มีบันทึกการแปล", "Nessun log di traduzione disponibile.", "Brak logów tłumaczeń.", "لا توجد سجلات ترجمة بعد.", "Логів перекладу ще немає.", "אין עדיין יומני תרגום.", "Tiada log terjemahan lagi."),
                        color = colors.textSecondary,
                        fontSize = 13.5.sp
                    )
                }
            } else {
                LazyColumn(
                    modifier = Modifier.weight(1f),
                    verticalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    items(entries, key = { it.id.ifBlank { "${it.timestamp}-${it.module}-${it.durationMs}" } }) { entry ->
                        val stColor = when (entry.status) {
                            "error" -> colors.accentRed
                            "cache_hit" -> colors.accentBlue
                            else -> colors.accentGreen
                        }
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(12.dp))
                                .background(colors.surface)
                                .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                                .padding(12.dp),
                            verticalArrangement = Arrangement.spacedBy(5.dp)
                        ) {
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Text(
                                    text = "${entry.module.ifBlank { entry.category }} · ${entry.client}",
                                    color = colors.textPrimary,
                                    fontSize = 12.5.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f)
                                )
                                Text(
                                    text = "${entry.status} · ${entry.durationMs}ms",
                                    color = stColor,
                                    fontSize = 11.sp,
                                    fontFamily = FontFamily.Monospace
                                )
                            }
                            val logProvider = entry.provider.ifBlank { entry.engineMode }.trim()
                            val logModel = entry.model.trim()
                            val logEngine = if (logProvider.equals(logModel, ignoreCase = true)) {
                                logProvider
                            } else {
                                listOf(logProvider, logModel).filter { it.isNotEmpty() }.joinToString(" / ")
                            }
                            Text(
                                text = "${if (logEngine.isNotEmpty()) "$logEngine · " else ""}${entry.translated}/${entry.requested} (cache ${entry.cacheHits})",
                                color = colors.textSecondary,
                                fontSize = 11.5.sp,
                                fontFamily = FontFamily.Monospace
                            )
                            if (entry.error.isNotBlank()) {
                                Text(text = entry.error, color = colors.accentRed, fontSize = 11.5.sp)
                            }
                            entry.samples.take(2).forEach { smp ->
                                Text(
                                    text = "${smp.source} → ${smp.translated}",
                                    color = colors.textMuted,
                                    fontSize = 11.5.sp,
                                    maxLines = 2,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun AgentPermissionsSubpageContent(
    prefs: PreferencesManager,
    globalPermMode: String,
    syncError: String?,
    onApplyGlobalMode: (String) -> Unit
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    var pendingTurboConfirm by remember { mutableStateOf(false) }

    fun t20Perm(
        zh: String,
        zhHant: String,
        en: String,
        ja: String,
        tr: String,
        vi: String,
        ko: String,
        ptBR: String,
        ru: String,
        es: String,
        de: String,
        fr: String,
        id: String,
        th: String,
        it: String,
        pl: String,
        ar: String,
        uk: String,
        he: String,
        ms: String
    ): String = when (L10n.currentLang) {
        L10n.AppLang.EN -> en
        L10n.AppLang.JA -> ja
        L10n.AppLang.TR -> tr
        L10n.AppLang.VI -> vi
        L10n.AppLang.KO -> ko
        L10n.AppLang.PT_BR -> ptBR
        L10n.AppLang.RU -> ru
        L10n.AppLang.ES -> es
        L10n.AppLang.DE -> de
        L10n.AppLang.FR -> fr
        L10n.AppLang.ID -> id
        L10n.AppLang.TH -> th
        L10n.AppLang.IT -> it
        L10n.AppLang.PL -> pl
        L10n.AppLang.AR -> ar
        L10n.AppLang.UK -> uk
        L10n.AppLang.HE -> he
        L10n.AppLang.MS -> ms
        L10n.AppLang.ZH_HANT -> zhHant
        L10n.AppLang.ZH -> zh
    }

    data class PermOpt(
        val id: String,
        val title: String,
        val subtitle: String,
        val icon: ImageVector,
        val tint: Color
    )

    val options = listOf(
        PermOpt(
            id = "strict",
            title = "请求审批 (沙箱)".loc,
            subtitle = t20Perm("命令与关键写入前请求审批（沙箱保护）", "指令與關鍵寫入前請求審批（沙盒保護）", "Request review before running commands or key edits (sandboxed)", "コマンド実行や主要な編集の前に承認を求める（サンドボックス保護）", "Komut çalıştırmadan veya önemli düzenlemelerden önce onay iste (sanal alan)", "Yêu cầu duyệt trước khi chạy lệnh hoặc chỉnh sửa quan trọng (Sandbox)", "명령 실행 또는 주요 편집 전 승인 요청 (샌드박스)", "Solicitar revisão antes de executar comandos ou edições principais (sandbox)", "Запрашивать проверку перед командами и важными правками (песочница)", "Solicitar revisión antes de ejecutar comandos o cambios clave (sandbox)", "Vor Befehlen oder wichtigen Änderungen Prüfung anfordern (Sandbox)", "Demander une validation avant les commandes ou modifications clés (bac à sable)", "Minta persetujuan sebelum menjalankan perintah atau edit penting (sandbox)", "ขออนุมัติก่อนรันคำสั่งหรือแก้ไขสำคัญ (แซนด์บ็อกซ์)", "Richiedi revisione prima di eseguire comandi o modifiche chiave (sandbox)", "Wymagaj zatwierdzenia przed poleceniami lub kluczowymi zmianami (sandbox)", "طلب مراجعة قبل تشغيل الأوامر أو التعديلات المهمة (Sandbox)", "Запитувати схвалення перед командами й важливими правками (пісочниця)", "בקשת אישור לפני הרצת פקודות או עריכות מפתח (Sandbox)", "Minta semakan sebelum menjalankan perintah atau suntingan penting (kotak pasir)"),
            icon = Icons.Default.Shield,
            tint = colors.accentBlue
        ),
        PermOpt(
            id = "auto",
            title = "智能自动 (沙箱)".loc,
            subtitle = t20Perm("在终端沙箱保护下自动推进", "在終端機沙盒保護下自動推進", "Proceed automatically inside terminal sandbox", "ターミナルサンドボックス内で自動進行", "Terminal sanal alanı içinde otomatik ilerle", "Tự động tiến hành trong Sandbox terminal", "터미널 샌드박스 내에서 자동 진행", "Prosseguir automaticamente dentro do sandbox do terminal", "Автоматическое выполнение внутри песочницы терминала", "Avanzar automáticamente dentro del sandbox del terminal", "Automatisch in der Terminal-Sandbox fortfahren", "Avancer automatiquement dans le bac à sable terminal", "Lanjut otomatis di dalam sandbox terminal", "ทำงานอัตโนมัติภายในแซนด์บ็อกซ์ของเทอร์มินัล", "Procedi automaticamente nella sandbox del terminale", "Kontynuuj automatycznie w sandboxie terminala", "المتابعة تلقائياً داخل Sandbox الطرفية", "Автоматичне виконання всередині пісочниці термінала", "המשך אוטומטי בתוך ה-Sandbox של הטרמינל", "Teruskan secara automatik dalam kotak pasir terminal"),
            icon = Icons.Default.AutoAwesome,
            tint = colors.accentIndigo
        ),
        PermOpt(
            id = "turbo",
            title = "全自动 (无沙箱)".loc,
            subtitle = t20Perm("关闭终端沙箱并自动放行命令与跨区写入", "關閉終端機沙盒並自動放行指令與跨區寫入", "Disable sandbox; auto-run commands & external writes", "サンドボックスを無効化し、コマンドと範囲外書込を自動許可", "Sanal alanı kapat; komutlara ve dış yazmalara izin ver", "Tắt Sandbox; tự chạy lệnh và ghi ngoài Workspace", "샌드박스 해제; 명령 및 외부 쓰기 자동 허용", "Desativar sandbox; executar comandos e escritas externas automaticamente", "Без песочницы; автозапуск команд и внешняя запись", "Sin sandbox; ejecuta comandos y escrituras externas automáticamente", "Sandbox aus; Befehle & externe Schreibzugriffe automatisch", "Désactiver le bac à sable ; commandes et écritures externes auto", "Nonaktifkan sandbox; jalankan perintah & tulis eksternal otomatis", "ปิดแซนด์บ็อกซ์ รันคำสั่งและเขียนนอกเวิร์กสเปซอัตโนมัติ", "Disattiva sandbox; esegui automaticamente comandi e scritture esterne", "Wyłącz sandbox; automatycznie uruchamiaj polecenia i zapisy zewnętrzne", "تعطيل Sandbox؛ تشغيل الأوامر والكتابة الخارجية تلقائياً", "Без пісочниці; автозапуск команд і зовнішній запис", "השבתת Sandbox; הרצה אוטומטית של פקודות וכתיבה חיצונית", "Nyahaktifkan kotak pasir; jalankan perintah & tulisan luaran secara automatik"),
            icon = Icons.Default.Bolt,
            tint = colors.accentOrange
        )
    )

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 16.dp, vertical = 14.dp)
            .navigationBarsPadding(),
        verticalArrangement = Arrangement.spacedBy(20.dp)
    ) {
        SettingsSection(
            title = t20Perm("全局默认权限", "全域預設權限", "Global Default Permission", "グローバル既定権限", "Genel Varsayılan İzin", "Quyền mặc định toàn cục", "전역 기본 권한", "Permissão Padrão Global", "Права по умолчанию", "Permiso global predeterminado", "Globale Standardberechtigung", "Permission globale par défaut", "Izin Default Global", "สิทธิ์เริ่มต้นส่วนกลาง", "Permesso globale predefinito", "Domyślne uprawnienia globalne", "الأذونات الافتراضية العامة", "Типові глобальні права", "הרשאת ברירת מחדל גלובלית", "Kebenaran Lalai Global"),
            footer = syncError ?: t20Perm(
                "同步作用于电脑端所有未单独覆盖权限的会话。进入单个对话后，长按右上角工具按钮可按需单独调整该对话权限。",
                "同步套用於電腦端所有未單獨覆寫權限的對話。進入單一對話後，長按右上角工具按鈕可依需求單獨調整該對話權限。",
                "Applies to all desktop conversations without a per-chat override. Long-press the top-right tools button inside any chat to adjust that conversation individually.",
                "個別設定がないデスクトップ上の全会話に適用されます。会話内で右上のツールボタンを長押しすると、その会話だけの権限を個別に変更できます。",
                "Özel izin atanmamış tüm masaüstü sohbetlere uygulanır. Tek bir sohbeti ayrı ayarlamak için sohbet içindeki sağ üst araçlar düğmesine uzun basın.",
                "Áp dụng cho mọi phiên trên máy tính chưa cài đặt riêng. Nhấn giữ nút công cụ góc trên phải trong cuộc trò chuyện để chỉnh riêng.",
                "개별 설정이 없는 모든 데스크톱 대화에 적용돼요. 대화 화면 우측 상단 도구 버튼을 길게 눌러 개별 조정할 수 있어요.",
                "Aplica-se a todas as conversas no desktop sem substituição individual. Segure o botão de ferramentas no canto superior direito de qualquer conversa para ajustar individualmente.",
                "Применяется ко всем чатам на компьютере без отдельной настройки. Удерживайте кнопку инструментов в правом верхнем углу чата для индивидуальной настройки.",
                "Se aplica a todas las conversaciones de escritorio sin ajuste individual. Mantén presionado el botón de herramientas arriba a la derecha dentro de un chat para cambiarlo.",
                "Gilt für alle Desktop-Chats ohne Einzel-Einstellung. Halte im Chat oben rechts den Tools-Button gedrückt, um den Chat individuell anzupassen.",
                "S'applique à toutes les discussions bureau sans réglage individuel. Maintenez le bouton Outils en haut à droite d'un chat pour l'ajuster séparément.",
                "Berlaku untuk semua percakapan desktop tanpa pengaturan khusus. Tekan lama tombol alat di kanan atas obrolan untuk mengatur per obrolan.",
                "ใช้กับการสนทนาบนเดสก์ท็อปทั้งหมดที่ไม่ได้ตั้งค่าแยก กดค้างที่ปุ่มเครื่องมือมุมขวาบนในแชทเพื่อปรับสิทธิ์เฉพาะแชทนั้น",
                "Si applica a tutte le chat desktop senza eccezione individuale. Tieni premuto il pulsante strumenti in alto a destra in una chat per regolarla singolarmente.",
                "Dotyczy wszystkich czatów na komputerze bez indywidualnych ustawień. Przytrzymaj przycisk narzędzi w prawym górnym rogu czatu, aby zmienić go osobno.",
                "يُطبَّق على جميع محادثات الحاسوب دون تجاوز فردي. اضغط مطولاً على زر الأدوات في الزاوية العلوية داخل أي محادثة لضبطها على حدة.",
                "Застосовується до всіх чатів на комп’ютері без окремого налаштування. Утримуйте кнопку інструментів у верхньому правому куті чату, щоб змінити права окремо.",
                "חל על כל השיחות במחשב ללא הגדרה פרטנית. לחיצה ארוכה על כפתור הכלים בפינה העליונה בכל שיחה תאפשר התאמה אישית.",
                "Terpakai kepada semua sembang desktop tanpa tetapan individu. Tekan lama butang alat di penjuru atas kanan dalam mana-mana sembang untuk melarasnya secara berasingan."
            )
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                options.forEachIndexed { idx, opt ->
                    if (idx > 0) {
                        HorizontalDivider(
                            color = colors.separator.copy(alpha = 0.35f),
                            thickness = 0.5.dp,
                            modifier = Modifier.padding(start = 48.dp)
                        )
                    }
                    val normalizedPermMode = if (globalPermMode == "default" || globalPermMode == "sandbox") "strict" else globalPermMode
                    val selected = normalizedPermMode == opt.id
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable {
                                if (!selected) {
                                    haptic.light()
                                    if (opt.id == "turbo") {
                                        pendingTurboConfirm = true
                                    } else {
                                        onApplyGlobalMode(opt.id)
                                    }
                                }
                            }
                            .padding(horizontal = 16.dp, vertical = 12.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Icon(
                            imageVector = opt.icon,
                            contentDescription = null,
                            tint = opt.tint,
                            modifier = Modifier.size(19.dp)
                        )
                        Spacer(modifier = Modifier.width(12.dp))
                        Column(modifier = Modifier.weight(1f)) {
                            Text(
                                text = opt.title,
                                color = if (selected && opt.id == "turbo") colors.accentOrange else colors.textPrimary,
                                fontSize = 15.sp,
                                fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium
                            )
                            Text(
                                text = opt.subtitle,
                                color = colors.textMuted,
                                fontSize = 12.sp
                            )
                        }
                        if (selected) {
                            Icon(
                                imageVector = Icons.Default.Check,
                                contentDescription = null,
                                tint = if (opt.id == "turbo") colors.accentOrange else colors.accentIndigo,
                                modifier = Modifier.size(18.dp)
                            )
                        }
                    }
                }
            }
        }

        Spacer(modifier = Modifier.height(16.dp))
    }

    if (pendingTurboConfirm) {
        AlertDialog(
            onDismissRequest = { pendingTurboConfirm = false },
            containerColor = colors.surface,
            title = { Text("开启全自动 (无沙箱)？".loc, fontWeight = FontWeight.Bold) },
            text = {
                Text(
                    "开启后 Agent 将自动执行终端命令并访问工作区外文件（同步作用于桌面端全部会话）。建议仅在可信或隔离环境中使用。".loc,
                    fontSize = 13.5.sp,
                    color = colors.textSecondary
                )
            },
            confirmButton = {
                Button(
                    onClick = {
                        pendingTurboConfirm = false
                        onApplyGlobalMode("turbo")
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = colors.accentRed)
                ) { Text("确认开启".loc) }
            },
            dismissButton = {
                TextButton(onClick = { pendingTurboConfirm = false }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            }
        )
    }
}

private data class NetworkCandidateRowItem(
    val id: String,
    val title: String,
    val urlString: String,
    val hostDisplay: String,
    val isActive: Boolean,
    val isLanOnly: Boolean
)

@Composable
private fun NetworkDiagnosticsSubpageContent(
    prefs: PreferencesManager,
    connectionManager: ConnectionManager,
    linkSnapshot: LinkSnapshot?,
    onReconnectEvents: (() -> Unit)?,
    onRunLinkProbe: (suspend () -> List<DiagnosticHopResult>)?,
    onProbeUpstreamLaunch: (suspend () -> UpstreamLaunchCapability)? = null,
    onLaunchUpstream: (suspend (targetHint: String?, onStatusUpdate: (String) -> Unit) -> UpstreamLaunchOutcome)? = null,
    onUpstreamLaunched: (() -> Unit)? = null
) {
    val colors = AntigravityTheme.colors
    val context = LocalContext.current
    val haptic = rememberHaptic()
    val scope = rememberCoroutineScope()

    val isPaired = prefs.isPaired()
    val isDemoMode by prefs.isDemoModeFlow.collectAsState()
    val endpointStatuses by connectionManager.endpointStatuses.collectAsState()
    val isProbing by connectionManager.isProbing.collectAsState()
    val lastProbeTime by connectionManager.lastProbeTime.collectAsState()
    val activeGatewayBaseUrl by prefs.gatewayBaseUrlFlow.collectAsState()

    var isReconnecting by remember { mutableStateOf(false) }
    var isRunningDiagnostic by remember { mutableStateOf(false) }
    var diagnosticHops by remember { mutableStateOf<List<DiagnosticHopResult>>(emptyList()) }
    var isCopyingDiagnostic by remember { mutableStateOf(false) }
    var copiedDiagnostic by remember { mutableStateOf(false) }
    var copiedFixedWebUrl by remember { mutableStateOf(false) }
    var canLaunchUpstream by remember { mutableStateOf(false) }
    var launchTarget by remember { mutableStateOf<String?>(null) }
    var isLaunchingUpstream by remember { mutableStateOf(false) }
    var launchStatusText by remember { mutableStateOf<String?>(null) }
    var launchFeedbackError by remember { mutableStateOf<String?>(null) }
    var launchJob by remember { mutableStateOf<Job?>(null) }
    var launchProbeTrigger by remember { mutableIntStateOf(0) }

    val nowMs by produceState(System.currentTimeMillis()) {
        while (true) {
            delay(1_000L)
            value = System.currentTimeMillis()
        }
    }

    var vpnRefreshTick by remember { mutableStateOf(0) }
    LaunchedEffect(Unit) {
        if (isPaired) {
            val vpnChanged = withContext(Dispatchers.IO) {
                connectionManager.refreshVpnStateIfChanged()
            }
            vpnRefreshTick++
            val stale = lastProbeTime == null || (System.currentTimeMillis() - (lastProbeTime ?: 0L)) > 15_000L
            if (vpnChanged || stale) {
                connectionManager.probeEndpoints(prefs)
            }
        }
    }

    LaunchedEffect(isPaired, isDemoMode, activeGatewayBaseUrl, linkSnapshot?.desktop, launchProbeTrigger) {
        if (!isPaired || isDemoMode || linkSnapshot?.desktop == "ok") {
            val wasLaunching = isLaunchingUpstream && linkSnapshot?.desktop == "ok"
            if (wasLaunching) {
                launchJob?.cancel()
                launchJob = null
                isLaunchingUpstream = false
                launchStatusText = null
            }
            canLaunchUpstream = false
            launchTarget = null
            if (!isLaunchingUpstream) {
                launchFeedbackError = null
            }
            if (wasLaunching) {
                onUpstreamLaunched?.invoke()
            }
            return@LaunchedEffect
        }
        val cap = onProbeUpstreamLaunch?.invoke()
            ?: ApiClient.defaultInstance?.probeUpstreamLaunchCapability()
            ?: UpstreamLaunchCapability(canLaunch = false)
        if (cap.alreadyConnected) {
            canLaunchUpstream = false
            launchTarget = null
            launchFeedbackError = null
        } else {
            canLaunchUpstream = cap.canLaunch
            launchTarget = cap.target
        }
    }

    DisposableEffect(Unit) {
        onDispose {
            launchJob?.cancel()
            launchJob = null
        }
    }

    val activeUrl = activeGatewayBaseUrl?.takeIf { it.isNotBlank() }
        ?: prefs.primaryCloudUrl?.takeIf { it.isNotBlank() }
        ?: prefs.lanServerUrl?.takeIf { it.isNotBlank() }
    val e2eeReady = E2eeCrypto.isReady(prefs)
    val route = activeUrl?.let {
        ConnectionManager.classifyRoute(
            urlString = it,
            lanUrl = prefs.lanServerUrl,
            customUrl = prefs.customServerUrl,
            isE2eeReady = e2eeReady
        )
    }
    val activeKey = ConnectionManager.normalizedEndpointKey(activeUrl)
    val activeStatus = activeKey?.let { key ->
        endpointStatuses.entries.firstOrNull { ConnectionManager.normalizedEndpointKey(it.key) == key }?.value
    }

    @Suppress("UNUSED_VARIABLE")
    val vpnSync = vpnRefreshTick
    val isConnectedToNet = connectionManager.isConnectedToNetwork
    val isWifiNow = connectionManager.isWifi
    val isVpnNow = connectionManager.isVpnActive
    val strictlyAvoidLanNow = connectionManager.strictlyAvoidLan
    val deviceNetworkText = when {
        !isConnectedToNet -> "无网络连接".loc
        isWifiNow -> if (isVpnNow) "Wi-Fi (VPN)" else "Wi-Fi"
        connectionManager.isCellular -> if (isVpnNow) "蜂窝网络 (VPN)".loc else "蜂窝网络".loc
        isVpnNow -> "VPN"
        else -> "已联网".loc
    }

    val linkState = when {
        linkSnapshot != null -> LinkHealth.evaluate(linkSnapshot, nowMs)
        activeStatus?.isReachable == true -> LinkHealthState.CONNECTED
        activeStatus != null -> LinkHealthState.DISCONNECTED
        else -> LinkHealthState.UNKNOWN
    }
    val linkColor = when (linkState) {
        LinkHealthState.CONNECTED -> colors.accentGreen
        LinkHealthState.ATTENTION -> colors.accentOrange
        LinkHealthState.DISCONNECTED -> colors.accentRed
        LinkHealthState.UNKNOWN -> colors.textMuted
    }
    val linkTitle = when (linkState) {
        LinkHealthState.UNKNOWN -> "连接中".loc
        LinkHealthState.CONNECTED -> "已连接电脑".loc
        LinkHealthState.ATTENTION -> "连接不稳或电脑端未就绪".loc
        LinkHealthState.DISCONNECTED -> "未连接".loc
    }
    val beatAgeSec = linkSnapshot?.lastBeatAtMs?.let { ((nowMs - it) / 1000L).coerceAtLeast(0L) }
    val beatText = when {
        beatAgeSec == null -> "—"
        beatAgeSec < 2L -> "刚刚".loc
        else -> "${beatAgeSec} 秒前".loc
    }
    val (desktopText, desktopColor) = when (linkSnapshot?.desktop) {
        "ok" -> "已就绪".loc to colors.accentGreen
        "down" -> "未就绪（请确认桌面端已打开）".loc to colors.accentOrange
        else -> "未知".loc to colors.textSecondary
    }

    val candidates = remember(
        activeUrl,
        prefs.lanServerUrl,
        prefs.customServerUrl,
        prefs.primaryCloudUrl,
        prefs.relayServerUrl,
        e2eeReady,
        lastProbeTime
    ) {
        val seen = mutableSetOf<String>()
        val list = mutableListOf<NetworkCandidateRowItem>()
        fun addCand(idPrefix: String, title: String, raw: String?) {
            val clean = raw?.trim()?.trimEnd('/')?.takeIf { it.isNotBlank() } ?: return
            val normalized = PreferencesManager.normalizeUrl(clean) ?: clean
            val key = ConnectionManager.normalizedEndpointKey(normalized) ?: return
            if (!seen.add(key)) return
            val desc = ConnectionManager.classifyRoute(
                urlString = normalized,
                lanUrl = prefs.lanServerUrl,
                customUrl = prefs.customServerUrl,
                isE2eeReady = e2eeReady
            )
            list.add(
                NetworkCandidateRowItem(
                    id = "$idPrefix:$key",
                    title = title,
                    urlString = normalized,
                    hostDisplay = desc.hostDisplay,
                    isActive = activeKey != null && activeKey == key,
                    isLanOnly = ConnectionManager.isLanHost(ConnectionManager.extractHost(normalized))
                )
            )
        }
        addCand("lan", "局域网".loc, prefs.lanServerUrl)
        addCand("custom", "自定义".loc, prefs.customServerUrl)
        addCand("cloud", "云端中继".loc, prefs.primaryCloudUrl ?: prefs.relayServerUrl)
        if (!activeUrl.isNullOrBlank()) {
            addCand("active", "当前网关".loc, activeUrl)
        }
        list
    }
    val activeIsReachableLan = route?.kind == GatewayRouteKind.LAN && activeStatus?.isReachable == true
    val fixedWebLink = remember(
        activeUrl,
        prefs.primaryCloudUrl,
        prefs.relayServerUrl,
        prefs.customServerUrl,
        prefs.lanServerUrl
    ) {
        ConnectionManager.resolveFixedWebAccessLink(
            primaryCloudUrl = prefs.primaryCloudUrl,
            relayUrl = prefs.relayServerUrl,
            customUrl = prefs.customServerUrl,
            lanUrl = prefs.lanServerUrl,
            activeUrl = activeUrl
        )
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 16.dp, vertical = 14.dp)
            .navigationBarsPadding(),
        verticalArrangement = Arrangement.spacedBy(20.dp)
    ) {
        if (!isPaired) {
            SettingsSection(
                title = "当前连接".loc,
                footer = "请先完成与电脑端网关的扫码或手动配对。".loc
            ) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(12.dp))
                        .background(colors.surface)
                        .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                ) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 16.dp, vertical = 14.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Box(
                            modifier = Modifier
                                .size(9.dp)
                                .clip(CircleShape)
                                .background(colors.textMuted)
                        )
                        Text(
                            text = "未配对".loc,
                            color = colors.textPrimary,
                            fontSize = 15.sp,
                            fontWeight = FontWeight.SemiBold
                        )
                    }
                }
            }
            return
        }

        // Section 1: 当前连接（实时心跳与生效链路）
        SettingsSection(
            title = "当前连接".loc,
            footer = "每 5 秒同步一次网关心跳；切换 Wi-Fi 与蜂窝网络时会自动重新选举最优链路。".loc
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                // Header status
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 16.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        modifier = Modifier.weight(1f)
                    ) {
                        Box(
                            modifier = Modifier
                                .size(9.dp)
                                .clip(CircleShape)
                                .background(linkColor)
                        )
                        Text(
                            text = linkTitle,
                            color = colors.textPrimary,
                            fontSize = 15.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                    if (isReconnecting || isProbing) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(16.dp),
                            strokeWidth = 2.dp,
                            color = colors.accentIndigo
                        )
                    }
                }

                if (route != null) {
                    HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                    NetworkDiagKeyValueRow(
                        label = "当前链路".loc,
                        value = route.shortLabel
                    )
                    HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                    NetworkDiagKeyValueRow(
                        label = "目标地址".loc,
                        value = route.hostDisplay,
                        monospaced = true
                    )
                    HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                    NetworkDiagKeyValueRow(
                        label = "传输安全".loc,
                        value = route.securityLabel,
                        valueColor = if (route.isE2eeActive) colors.accentGreen else colors.textSecondary
                    )
                }

                HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                NetworkDiagKeyValueRow(
                    label = "本机网络".loc,
                    value = deviceNetworkText,
                    valueColor = if (isConnectedToNet) colors.textSecondary else colors.accentRed
                )

                if (linkSnapshot != null) {
                    HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                    NetworkDiagKeyValueRow(
                        label = "最近心跳".loc,
                        value = beatText
                    )
                    HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                    NetworkDiagKeyValueRow(
                        label = "电脑端状态".loc,
                        value = desktopText,
                        valueColor = desktopColor,
                        maxValueLines = 2
                    )
                }

                if (activeStatus?.isReachable == true && activeStatus.latencyMs > 0L) {
                    HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                    NetworkDiagKeyValueRow(
                        label = "探活延迟".loc,
                        value = L10n.formatLatencyMs(activeStatus.latencyMs.coerceAtLeast(1L)),
                        monospaced = true
                    )
                }

                if (!isDemoMode && linkSnapshot?.desktop != "ok" && (canLaunchUpstream || isLaunchingUpstream)) {
                    val launchLabel = when {
                        isLaunchingUpstream -> launchStatusText
                            ?: if (launchTarget == "cli") "正在唤醒电脑端 Antigravity CLI...".loc else "正在启动电脑端 Antigravity...".loc
                        launchTarget == "cli" -> "启动电脑端 Antigravity CLI".loc
                        else -> "启动电脑端 Antigravity".loc
                    }
                    HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable(enabled = !isLaunchingUpstream) {
                                haptic.light()
                                isLaunchingUpstream = true
                                launchFeedbackError = null
                                launchStatusText = null
                                launchJob?.cancel()
                                launchJob = scope.launch {
                                    val outcome = if (onLaunchUpstream != null) {
                                        onLaunchUpstream(launchTarget) { msg ->
                                            launchStatusText = msg
                                        }
                                    } else {
                                        ApiClient.defaultInstance?.launchUpstreamAndWait(launchTarget) { msg ->
                                            launchStatusText = msg
                                        } ?: UpstreamLaunchOutcome.Failed("启动电脑端 Antigravity 失败，请检查电脑状态后重试".loc)
                                    }
                                    isLaunchingUpstream = false
                                    launchStatusText = null
                                    when (outcome) {
                                        is UpstreamLaunchOutcome.Connected -> {
                                            canLaunchUpstream = false
                                            launchFeedbackError = null
                                            onReconnectEvents?.invoke()
                                            onUpstreamLaunched?.invoke()
                                        }
                                        is UpstreamLaunchOutcome.Failed -> {
                                            launchFeedbackError = outcome.message
                                        }
                                        is UpstreamLaunchOutcome.TimedOut -> {
                                            launchFeedbackError = outcome.message
                                        }
                                    }
                                }
                            }
                            .padding(horizontal = 16.dp, vertical = 14.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.Center
                    ) {
                        if (isLaunchingUpstream) {
                            CircularProgressIndicator(
                                modifier = Modifier.size(15.dp),
                                strokeWidth = 2.dp,
                                color = colors.accentIndigo
                            )
                            Spacer(modifier = Modifier.width(8.dp))
                            Text(
                                text = launchLabel,
                                color = colors.textSecondary,
                                fontSize = 14.5.sp,
                                fontWeight = FontWeight.Medium,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        } else {
                            Icon(
                                imageVector = Icons.Default.PlayArrow,
                                contentDescription = null,
                                tint = colors.accentIndigo,
                                modifier = Modifier.size(17.dp)
                            )
                            Spacer(modifier = Modifier.width(6.dp))
                            Text(
                                text = launchLabel,
                                color = colors.accentIndigo,
                                fontSize = 14.5.sp,
                                fontWeight = FontWeight.SemiBold,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    }

                    if (!launchFeedbackError.isNullOrBlank()) {
                        HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .background(colors.accentOrange.copy(alpha = if (colors.isDark) 0.14f else 0.10f))
                                .padding(horizontal = 16.dp, vertical = 10.dp),
                            verticalAlignment = Alignment.Top,
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Default.Warning,
                                contentDescription = null,
                                tint = colors.accentOrange,
                                modifier = Modifier.size(15.dp).padding(top = 1.dp)
                            )
                            Text(
                                text = launchFeedbackError.orEmpty(),
                                color = colors.textPrimary,
                                fontSize = 12.5.sp,
                                lineHeight = 18.sp
                            )
                        }
                    }
                }

                HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable(enabled = !isReconnecting) {
                            haptic.light()
                            isReconnecting = true
                            scope.launch {
                                try {
                                    connectionManager.probeEndpoints(prefs, forceLanProbe = true)
                                    onReconnectEvents?.invoke()
                                    launchProbeTrigger++
                                } finally {
                                    isReconnecting = false
                                }
                            }
                        }
                        .padding(horizontal = 16.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.Center
                ) {
                    if (isReconnecting) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(15.dp),
                            strokeWidth = 2.dp,
                            color = colors.accentIndigo
                        )
                        Spacer(modifier = Modifier.width(8.dp))
                        Text(
                            text = "测速重连中...".loc,
                            color = colors.textSecondary,
                            fontSize = 14.5.sp,
                            fontWeight = FontWeight.Medium
                        )
                    } else {
                        Icon(
                            imageVector = Icons.Default.Refresh,
                            contentDescription = null,
                            tint = colors.accentIndigo,
                            modifier = Modifier.size(17.dp)
                        )
                        Spacer(modifier = Modifier.width(6.dp))
                        Text(
                            text = "重新测速并重连".loc,
                            color = colors.accentIndigo,
                            fontSize = 14.5.sp,
                            fontWeight = FontWeight.Medium
                        )
                    }
                }
            }
        }

        // Section 1.5: 网页工作台与 PWA 固定链接
        if (fixedWebLink != null) {
            SettingsSection(
                title = "网页工作台与 PWA".loc,
                footer = if (fixedWebLink.isPermanentPortal) {
                    "固定专属公网入口，切换中继节点免重配；电脑浏览器打开进入桌面工作台，手机或平板浏览器打开进入 PWA。".loc
                } else {
                    "使用此地址可在电脑浏览器打开桌面工作台，或在手机或平板浏览器打开 PWA。".loc
                }
            ) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(12.dp))
                        .background(colors.surface)
                        .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                ) {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 16.dp, vertical = 13.dp),
                        verticalArrangement = Arrangement.spacedBy(5.dp)
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Default.Language,
                                contentDescription = null,
                                tint = colors.accentIndigo,
                                modifier = Modifier.size(16.dp)
                            )
                            Text(
                                text = "固定访问链接".loc,
                                color = colors.textPrimary,
                                fontSize = 15.sp,
                                fontWeight = FontWeight.Medium
                            )
                        }
                        Text(
                            text = fixedWebLink.urlString,
                            color = colors.textSecondary,
                            fontSize = 13.sp,
                            fontFamily = FontFamily.Monospace,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis
                        )
                    }

                    HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)

                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(IntrinsicSize.Min),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Row(
                            modifier = Modifier
                                .weight(1f)
                                .clickable {
                                    haptic.light()
                                    val clipboard = context.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager
                                    clipboard?.setPrimaryClip(ClipData.newPlainText("Multigravity Web URL", fixedWebLink.urlString))
                                    Toast.makeText(context, "已复制链接".loc, Toast.LENGTH_SHORT).show()
                                    copiedFixedWebUrl = true
                                    scope.launch {
                                        delay(1_800L)
                                        copiedFixedWebUrl = false
                                    }
                                }
                                .padding(horizontal = 12.dp, vertical = 13.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.Center
                        ) {
                            Icon(
                                imageVector = if (copiedFixedWebUrl) Icons.Default.Check else Icons.Default.ContentCopy,
                                contentDescription = null,
                                tint = if (copiedFixedWebUrl) colors.accentGreen else colors.accentIndigo,
                                modifier = Modifier.size(16.dp)
                            )
                            Spacer(modifier = Modifier.width(6.dp))
                            Text(
                                text = if (copiedFixedWebUrl) "已复制".loc else "复制链接".loc,
                                color = if (copiedFixedWebUrl) colors.accentGreen else colors.accentIndigo,
                                fontSize = 14.sp,
                                fontWeight = FontWeight.Medium,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }

                        Box(
                            modifier = Modifier
                                .fillMaxHeight()
                                .padding(vertical = 10.dp)
                                .width(0.5.dp)
                                .background(colors.separator.copy(alpha = 0.55f))
                        )

                        Row(
                            modifier = Modifier
                                .weight(1f)
                                .clickable {
                                    haptic.light()
                                    openExternalUrl(context, fixedWebLink.urlString)
                                }
                                .padding(horizontal = 12.dp, vertical = 13.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.Center
                        ) {
                            Icon(
                                imageVector = Icons.AutoMirrored.Filled.OpenInNew,
                                contentDescription = null,
                                tint = colors.accentIndigo,
                                modifier = Modifier.size(16.dp)
                            )
                            Spacer(modifier = Modifier.width(6.dp))
                            Text(
                                text = "浏览器打开".loc,
                                color = colors.accentIndigo,
                                fontSize = 14.sp,
                                fontWeight = FontWeight.Medium,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    }
                }
            }
        }

        // Section 2: 候选路由
        if (candidates.isNotEmpty()) {
            SettingsSection(
                title = "候选路由".loc,
                footer = "优先级顺序：局域网（Wi-Fi / VPN）→ 自定义 → 云端中继。命中局域网时会跳过公网测速以节省耗时。".loc
            ) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(12.dp))
                        .background(colors.surface)
                        .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                ) {
                    candidates.forEachIndexed { idx, item ->
                        if (idx > 0) {
                            HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                        }
                        val itemKey = ConnectionManager.normalizedEndpointKey(item.urlString)
                        val itemStatus = itemKey?.let { key ->
                            endpointStatuses.entries.firstOrNull { ConnectionManager.normalizedEndpointKey(it.key) == key }?.value
                        }
                        val (badgeText, badgeColor) = when {
                            strictlyAvoidLanNow && item.isLanOnly && !connectionManager.isVerifiedLanEndpoint(item.urlString) ->
                                "蜂窝已跳过".loc to colors.textSecondary
                            itemStatus != null -> {
                                if (itemStatus.isReachable) {
                                    val ms = itemStatus.latencyMs.coerceAtLeast(1L)
                                    if (item.isActive) {
                                        L10n.formatLatencyMs(ms) to colors.accentGreen
                                    } else {
                                        "备用 · %d ms".loc(ms) to colors.textSecondary
                                    }
                                } else {
                                    val mismatchLabel = "网关身份不匹配".loc
                                    val cfAccessLabel = "Cloudflare Access 鉴权失败".loc
                                    val detail = itemStatus.errorMessage?.takeIf {
                                        it.startsWith("HTTP ") || it == mismatchLabel || it == cfAccessLabel
                                    } ?: "不可达".loc
                                    detail to (if (item.isActive) colors.accentRed else colors.accentOrange)
                                }
                            }
                            isProbing -> "测速中...".loc to colors.textSecondary
                            !item.isActive && activeIsReachableLan -> "待命".loc to colors.textSecondary
                            item.isActive -> "待测速".loc to colors.textSecondary
                            else -> "备用".loc to colors.textSecondary
                        }

                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(horizontal = 16.dp, vertical = 12.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Column(
                                modifier = Modifier.weight(1f),
                                verticalArrangement = Arrangement.spacedBy(3.dp)
                            ) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                                ) {
                                    Text(
                                        text = item.title,
                                        color = colors.textPrimary,
                                        fontSize = 15.sp,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier.weight(1f, fill = false)
                                    )
                                    if (item.isActive) {
                                        Box(
                                            modifier = Modifier
                                                .clip(CircleShape)
                                                .background(colors.accentIndigo.copy(alpha = 0.12f))
                                                .padding(horizontal = 7.dp, vertical = 2.dp)
                                        ) {
                                            Text(
                                                text = "当前生效".loc,
                                                color = colors.accentIndigo,
                                                fontSize = 10.5.sp,
                                                fontWeight = FontWeight.SemiBold,
                                                maxLines = 1,
                                                softWrap = false
                                            )
                                        }
                                    }
                                }
                                Text(
                                    text = item.hostDisplay,
                                    color = colors.textSecondary,
                                    fontSize = 12.sp,
                                    fontFamily = FontFamily.Monospace,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                            Spacer(modifier = Modifier.width(10.dp))
                            Text(
                                text = badgeText,
                                color = badgeColor,
                                fontSize = 12.5.sp,
                                fontWeight = if (item.isActive) FontWeight.SemiBold else FontWeight.Normal,
                                fontFamily = FontFamily.Monospace,
                                textAlign = TextAlign.End,
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.widthIn(max = 148.dp)
                            )
                        }
                    }
                }
            }
        }

        // Section 3: 四步链路自检
        SettingsSection(
            title = "四步链路自检".loc,
            footer = "依次检测本机网络、网关连通性、加密凭证与电脑端 Antigravity 上游服务状态。".loc
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable(enabled = !isRunningDiagnostic) {
                            haptic.light()
                            isRunningDiagnostic = true
                            scope.launch {
                                try {
                                    diagnosticHops = onRunLinkProbe?.invoke()
                                        ?: ApiClient.defaultInstance?.runLinkDiagnosticProbe()
                                        ?: emptyList()
                                    launchProbeTrigger++
                                } finally {
                                    isRunningDiagnostic = false
                                }
                            }
                        }
                        .padding(horizontal = 16.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Default.NetworkCheck,
                            contentDescription = null,
                            tint = colors.accentIndigo,
                            modifier = Modifier.size(18.dp)
                        )
                        Text(
                            text = when {
                                isRunningDiagnostic -> "检测中...".loc
                                diagnosticHops.isEmpty() -> "开始链路自检".loc
                                else -> "重新自检".loc
                            },
                            color = colors.accentIndigo,
                            fontSize = 15.sp,
                            fontWeight = FontWeight.Medium
                        )
                    }
                    if (isRunningDiagnostic) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(16.dp),
                            strokeWidth = 2.dp,
                            color = colors.accentIndigo
                        )
                    }
                }

                if (diagnosticHops.isNotEmpty() || isRunningDiagnostic) {
                    HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                    Box(modifier = Modifier.padding(12.dp)) {
                        DiagnosticProbeCard(
                            hops = diagnosticHops,
                            isProbing = isRunningDiagnostic
                        )
                    }
                }

                if (diagnosticHops.isNotEmpty() && !isRunningDiagnostic) {
                    HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable(enabled = !isCopyingDiagnostic) {
                                haptic.light()
                                val routeSummary = route?.let { "${it.shortLabel} (${it.hostDisplay}) · ${it.securityLabel}" }.orEmpty()
                                val probeReport = ErrorDiagnostics.formatProbeReport(routeSummary, diagnosticHops)
                                isCopyingDiagnostic = true
                                copiedDiagnostic = false
                                scope.launch {
                                    var exportedFile: java.io.File? = null
                                    try {
                                        val res = com.antigravity.mobile.data.service.DiagnosticLogStore.exportFieldDiagnosticMarkdownFile(
                                            context = context,
                                            prefs = prefs,
                                            connectionManager = connectionManager,
                                            apiClient = com.antigravity.mobile.data.service.ApiClient.defaultInstance,
                                            probeReportMarkdown = probeReport
                                        )
                                        exportedFile = res.file
                                    } catch (t: Throwable) {
                                        com.antigravity.mobile.data.service.DiagnosticLogStore.recordError("DiagExport", "export failed", t)
                                    } finally {
                                        isCopyingDiagnostic = false
                                    }
                                    if (exportedFile != null) {
                                        haptic.success()
                                        copiedDiagnostic = true
                                        com.antigravity.mobile.data.service.DiagnosticLogStore.shareDiagnosticMarkdownFile(
                                            context = context,
                                            file = exportedFile,
                                            chooserTitle = "导出诊断报告 (.md)".loc
                                        )
                                        delay(1800L)
                                        copiedDiagnostic = false
                                    }
                                }
                            }
                            .padding(horizontal = 16.dp, vertical = 13.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        if (isCopyingDiagnostic) {
                            CircularProgressIndicator(
                                modifier = Modifier.size(15.dp),
                                strokeWidth = 2.dp,
                                color = colors.accentIndigo
                            )
                        } else {
                            Icon(
                                imageVector = if (copiedDiagnostic) Icons.Default.Check else Icons.Default.Share,
                                contentDescription = null,
                                tint = if (copiedDiagnostic) colors.accentGreen else colors.accentIndigo,
                                modifier = Modifier.size(16.dp)
                            )
                        }
                        Text(
                            text = when {
                                isCopyingDiagnostic -> "正在生成诊断报告...".loc
                                copiedDiagnostic -> "已导出诊断报告".loc
                                else -> "导出诊断报告 (.md)".loc
                            },
                            color = when {
                                isCopyingDiagnostic -> colors.textSecondary
                                copiedDiagnostic -> colors.accentGreen
                                else -> colors.accentIndigo
                            },
                            fontSize = 14.sp,
                            fontWeight = FontWeight.Medium
                        )
                    }
                }
            }
        }

        Spacer(modifier = Modifier.height(16.dp))
    }
}

@Composable
private fun NetworkDiagKeyValueRow(
    label: String,
    value: String,
    valueColor: Color = AntigravityTheme.colors.textSecondary,
    monospaced: Boolean = false,
    maxValueLines: Int = 1
) {
    val colors = AntigravityTheme.colors
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp, vertical = 13.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween
    ) {
        Text(
            text = label,
            color = colors.textPrimary,
            fontSize = 15.sp,
            maxLines = 1
        )
        Spacer(modifier = Modifier.width(12.dp))
        Text(
            text = value,
            color = valueColor,
            fontSize = if (monospaced) 13.sp else 14.sp,
            fontFamily = if (monospaced) FontFamily.Monospace else FontFamily.Default,
            textAlign = TextAlign.End,
            maxLines = maxValueLines,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.weight(1f, fill = false)
        )
    }
}

private fun pairedHostPlatformIcon(platform: String?): ImageVector = when (platform?.lowercase()) {
    "windows", "win" -> Icons.Default.DesktopWindows
    "linux" -> Icons.Default.Dns
    "darwin", "macos", "mac" -> Icons.Default.LaptopMac
    else -> Icons.Default.Computer
}

private fun pairedHostSubtitle(profile: com.antigravity.mobile.data.model.GatewayProfile): String {
    val platformLabel = when (profile.platform?.lowercase()) {
        "darwin", "macos", "mac" -> "macOS"
        "windows", "win" -> "Windows"
        "linux" -> "Linux"
        else -> ""
    }
    val hostText = listOf(
        profile.lanServerUrl,
        profile.customServerUrl,
        profile.gatewayBaseUrl,
        profile.primaryCloudUrl
    ).firstNotNullOfOrNull { raw ->
        val clean = raw?.trim()?.takeIf { it.isNotBlank() } ?: return@firstNotNullOfOrNull null
        ConnectionManager.extractHost(clean).takeIf { it.isNotBlank() }
    }.orEmpty()
    return when {
        platformLabel.isNotBlank() && hostText.isNotBlank() -> "$platformLabel · $hostText"
        platformLabel.isNotBlank() -> platformLabel
        else -> hostText
    }
}

private fun abbreviatePairedDeviceId(raw: String): String {
    return if (raw.length > 18) "${raw.take(10)}...${raw.takeLast(4)}" else raw
}

@Composable
private fun PairedHostsSubpageContent(
    prefs: PreferencesManager,
    onAddGateway: () -> Unit,
    onSwitchDone: () -> Unit,
    onUnpairActive: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val context = LocalContext.current
    val haptic = rememberHaptic()
    val gwStore = remember { com.antigravity.mobile.data.service.GatewayProfileStore.sharedOrNull() }
    val emptyProfiles = remember { kotlinx.coroutines.flow.MutableStateFlow<List<com.antigravity.mobile.data.model.GatewayProfile>>(emptyList()) }
    val emptyActiveId = remember { kotlinx.coroutines.flow.MutableStateFlow<String?>(null) }
    val emptySummaries = remember { kotlinx.coroutines.flow.MutableStateFlow<Map<String, com.antigravity.mobile.data.model.GatewaySummarySnapshot>>(emptyMap()) }
    val profiles by (gwStore?.profilesFlow ?: emptyProfiles).collectAsState()
    val activeId by (gwStore?.activeProfileIdFlow ?: emptyActiveId).collectAsState()
    val summaries by (gwStore?.summariesFlow ?: emptySummaries).collectAsState()

    var renamingTarget by remember { mutableStateOf<com.antigravity.mobile.data.model.GatewayProfile?>(null) }
    var renameText by remember { mutableStateOf("") }
    var removingTarget by remember { mutableStateOf<com.antigravity.mobile.data.model.GatewayProfile?>(null) }

    LaunchedEffect(profiles.size) {
        if (profiles.size > 1) {
            gwStore?.refreshInactiveSummaries(force = false, minIntervalMs = 20_000L)
        }
    }

    val isMulti = profiles.size > 1

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 16.dp, vertical = 14.dp)
            .navigationBarsPadding(),
        verticalArrangement = Arrangement.spacedBy(20.dp)
    ) {
        SettingsSection(
            title = if (isMulti) "已配对主机（%d）".loc(profiles.size) else "已配对主机".loc,
            footer = if (isMulti) {
                "轻点主机即可切换当前连接；点击右侧「⋯」可重命名、复制设备 ID 或移除该主机。".loc
            } else {
                "当前已连接此电脑。点击右侧「⋯」可重命名主机或复制设备 ID。".loc
            }
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                if (profiles.isEmpty() && prefs.isPaired()) {
                    val fallbackDevId = prefs.deviceId?.takeIf { it.isNotBlank() }
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 16.dp, vertical = 14.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(12.dp)
                    ) {
                        Box(
                            modifier = Modifier
                                .size(34.dp)
                                .clip(RoundedCornerShape(8.dp))
                                .background(colors.accentIndigo.copy(alpha = 0.16f)),
                            contentAlignment = Alignment.Center
                        ) {
                            Icon(
                                imageVector = pairedHostPlatformIcon(prefs.gatewayPlatform),
                                contentDescription = null,
                                tint = colors.accentIndigo,
                                modifier = Modifier.size(18.dp)
                            )
                        }
                        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(3.dp)) {
                            Text(
                                text = when (prefs.gatewayPlatform?.lowercase()) {
                                    "windows", "win" -> "Windows 网关".loc
                                    "darwin", "macos", "mac" -> "Mac 网关".loc
                                    "linux" -> "Linux 网关".loc
                                    else -> "电脑网关".loc
                                },
                                color = colors.textPrimary,
                                fontSize = 15.sp,
                                fontWeight = FontWeight.SemiBold,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                            if (fallbackDevId != null) {
                                Text(
                                    text = "${"设备 ID".loc}: ${abbreviatePairedDeviceId(fallbackDevId)}",
                                    color = colors.textSecondary,
                                    fontSize = 11.5.sp,
                                    fontFamily = FontFamily.Monospace,
                                    maxLines = 1
                                )
                            }
                        }
                        if (fallbackDevId != null) {
                            IconButton(
                                onClick = {
                                    val clipboard = context.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager
                                    clipboard?.setPrimaryClip(ClipData.newPlainText("Device ID", fallbackDevId))
                                    Toast.makeText(context, "已复制设备 ID".loc, Toast.LENGTH_SHORT).show()
                                }
                            ) {
                                Icon(
                                    imageVector = Icons.Default.ContentCopy,
                                    contentDescription = "复制设备 ID".loc,
                                    tint = colors.textSecondary,
                                    modifier = Modifier.size(18.dp)
                                )
                            }
                        }
                    }
                } else {
                    profiles.forEachIndexed { idx, profile ->
                        if (idx > 0) {
                            HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                        }
                        val isActive = profile.id == activeId
                        val summary = summaries[profile.id]
                        val devId = remember(profile.id, isActive, prefs.deviceId) {
                            prefs.readProfileDeviceId(profile.id)?.takeIf { it.isNotBlank() }
                                ?: if (isActive) prefs.deviceId?.takeIf { it.isNotBlank() } else null
                        }
                        val subtitle = remember(profile) { pairedHostSubtitle(profile) }
                        var menuExpanded by remember(profile.id) { mutableStateOf(false) }

                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable(enabled = !isActive) {
                                    haptic.light()
                                    val switched = com.antigravity.mobile.data.service.GatewaySwitcher.switchTo(
                                        profileId = profile.id,
                                        showToast = true
                                    )
                                    if (switched) {
                                        onSwitchDone()
                                    }
                                }
                                .padding(start = 16.dp, end = 8.dp, top = 12.dp, bottom = 12.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(12.dp)
                        ) {
                            Box(
                                modifier = Modifier
                                    .size(34.dp)
                                    .clip(RoundedCornerShape(8.dp))
                                    .background(
                                        if (isActive) colors.accentIndigo.copy(alpha = 0.16f)
                                        else colors.textPrimary.copy(alpha = 0.06f)
                                    ),
                                contentAlignment = Alignment.Center
                            ) {
                                Icon(
                                    imageVector = pairedHostPlatformIcon(profile.platform),
                                    contentDescription = null,
                                    tint = if (isActive) colors.accentIndigo else colors.textSecondary,
                                    modifier = Modifier.size(18.dp)
                                )
                            }

                            Column(
                                modifier = Modifier.weight(1f),
                                verticalArrangement = Arrangement.spacedBy(2.5.dp)
                            ) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(5.dp)
                                ) {
                                    Text(
                                        text = profile.resolvedDisplayName,
                                        color = colors.textPrimary,
                                        fontSize = 15.5.sp,
                                        fontWeight = if (isActive) FontWeight.SemiBold else FontWeight.Medium,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier.weight(1f, fill = false)
                                    )
                                    if (isActive) {
                                        Icon(
                                            imageVector = Icons.Default.Check,
                                            contentDescription = null,
                                            tint = colors.accentIndigo,
                                            modifier = Modifier.size(14.dp)
                                        )
                                    }
                                }
                                if (subtitle.isNotBlank()) {
                                    Text(
                                        text = subtitle,
                                        color = colors.textSecondary,
                                        fontSize = 12.sp,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                                if (!devId.isNullOrBlank()) {
                                    Text(
                                        text = "${"设备 ID".loc}: ${abbreviatePairedDeviceId(devId)}",
                                        color = colors.textSecondary.copy(alpha = 0.85f),
                                        fontSize = 11.5.sp,
                                        fontFamily = FontFamily.Monospace,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                            }

                            if (isActive) {
                                Text(
                                    text = "当前".loc,
                                    color = colors.accentGreen,
                                    fontSize = 11.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    maxLines = 1,
                                    softWrap = false,
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(999.dp))
                                        .background(colors.accentGreen.copy(alpha = 0.14f))
                                        .padding(horizontal = 7.dp, vertical = 2.5.dp)
                                )
                            } else if (summary != null) {
                                when {
                                    !summary.isReachable -> {
                                        Text(
                                            text = "离线".loc,
                                            color = colors.textSecondary,
                                            fontSize = 11.sp,
                                            maxLines = 1,
                                            softWrap = false,
                                            modifier = Modifier
                                                .clip(RoundedCornerShape(999.dp))
                                                .background(colors.textPrimary.copy(alpha = 0.06f))
                                                .padding(horizontal = 6.dp, vertical = 2.dp)
                                        )
                                    }
                                    summary.actionCount > 0 -> {
                                        Text(
                                            text = "%d 待确认".loc(summary.actionCount),
                                            color = colors.accentOrange,
                                            fontSize = 11.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            maxLines = 1,
                                            softWrap = false,
                                            modifier = Modifier
                                                .clip(RoundedCornerShape(999.dp))
                                                .background(colors.accentOrange.copy(alpha = 0.14f))
                                                .padding(horizontal = 6.dp, vertical = 2.5.dp)
                                        )
                                    }
                                    summary.runningCount > 0 -> {
                                        Text(
                                            text = "%d 工作中".loc(summary.runningCount),
                                            color = colors.accentBlue,
                                            fontSize = 11.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            maxLines = 1,
                                            softWrap = false,
                                            modifier = Modifier
                                                .clip(RoundedCornerShape(999.dp))
                                                .background(colors.accentBlue.copy(alpha = 0.14f))
                                                .padding(horizontal = 6.dp, vertical = 2.5.dp)
                                        )
                                    }
                                    summary.unreadCount > 0 -> {
                                        Text(
                                            text = "%d 未读".loc(summary.unreadCount),
                                            color = colors.accentIndigo,
                                            fontSize = 11.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            maxLines = 1,
                                            softWrap = false,
                                            modifier = Modifier
                                                .clip(RoundedCornerShape(999.dp))
                                                .background(colors.accentIndigo.copy(alpha = 0.14f))
                                                .padding(horizontal = 6.dp, vertical = 2.5.dp)
                                        )
                                    }
                                    summary.updatedAtMs > 0L -> {
                                        Text(
                                            text = "空闲".loc,
                                            color = colors.textSecondary,
                                            fontSize = 11.sp,
                                            maxLines = 1,
                                            softWrap = false
                                        )
                                    }
                                }
                            }

                            Box {
                                IconButton(
                                    onClick = { menuExpanded = true },
                                    modifier = Modifier.size(32.dp)
                                ) {
                                    Icon(
                                        imageVector = Icons.Default.MoreHoriz,
                                        contentDescription = "更多操作".loc,
                                        tint = colors.textSecondary,
                                        modifier = Modifier.size(18.dp)
                                    )
                                }
                                DropdownMenu(
                                    expanded = menuExpanded,
                                    onDismissRequest = { menuExpanded = false },
                                    containerColor = colors.surface
                                ) {
                                    DropdownMenuItem(
                                        text = { Text("重命名主机".loc, color = colors.textPrimary) },
                                        leadingIcon = {
                                            Icon(
                                                imageVector = Icons.Default.Edit,
                                                contentDescription = null,
                                                tint = colors.textSecondary,
                                                modifier = Modifier.size(18.dp)
                                            )
                                        },
                                        onClick = {
                                            menuExpanded = false
                                            renamingTarget = profile
                                            renameText = profile.resolvedDisplayName
                                        }
                                    )
                                    if (!devId.isNullOrBlank()) {
                                        DropdownMenuItem(
                                            text = { Text("复制设备 ID".loc, color = colors.textPrimary) },
                                            leadingIcon = {
                                                Icon(
                                                    imageVector = Icons.Default.ContentCopy,
                                                    contentDescription = null,
                                                    tint = colors.textSecondary,
                                                    modifier = Modifier.size(18.dp)
                                                )
                                            },
                                            onClick = {
                                                menuExpanded = false
                                                haptic.light()
                                                val clipboard = context.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager
                                                clipboard?.setPrimaryClip(ClipData.newPlainText("Device ID", devId))
                                                Toast.makeText(context, "已复制设备 ID".loc, Toast.LENGTH_SHORT).show()
                                            }
                                        )
                                    }
                                    DropdownMenuItem(
                                        text = { Text("移除此主机".loc, color = colors.accentRed) },
                                        leadingIcon = {
                                            Icon(
                                                imageVector = Icons.Default.DeleteOutline,
                                                contentDescription = null,
                                                tint = colors.accentRed,
                                                modifier = Modifier.size(18.dp)
                                            )
                                        },
                                        onClick = {
                                            menuExpanded = false
                                            removingTarget = profile
                                        }
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }

        SettingsSection(
            title = "",
            footer = if (isMulti) {
                "绑定多台主机后，在首页长按或左右轻扫顶部标题也可快速切换主机。".loc
            } else {
                "一台手机可同时配对多台电脑。添加第 2 台主机后，在首页长按或左右轻扫顶部标题即可快速切换。".loc
            }
        ) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                    .clickable {
                        haptic.light()
                        onAddGateway()
                    }
                    .padding(horizontal = 16.dp, vertical = 14.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.AddCircle,
                    contentDescription = null,
                    tint = colors.accentIndigo,
                    modifier = Modifier.size(20.dp)
                )
                Text(
                    text = "添加新主机".loc,
                    color = colors.accentIndigo,
                    fontSize = 15.5.sp,
                    fontWeight = FontWeight.Medium,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f)
                )
                Text(
                    text = "扫码或链接配对".loc,
                    color = colors.textSecondary,
                    fontSize = 13.sp,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }
        }

        Spacer(modifier = Modifier.height(16.dp))
    }

    renamingTarget?.let { target ->
        AlertDialog(
            onDismissRequest = { renamingTarget = null },
            title = { Text("重命名主机".loc, color = colors.textPrimary, fontWeight = FontWeight.Bold) },
            text = {
                OutlinedTextField(
                    value = renameText,
                    onValueChange = { renameText = it },
                    placeholder = { Text("输入主机名称".loc, color = colors.textSecondary) },
                    singleLine = true,
                    colors = OutlinedTextFieldDefaults.colors(
                        focusedContainerColor = colors.surface,
                        unfocusedContainerColor = colors.surface,
                        focusedBorderColor = colors.accentIndigo,
                        unfocusedBorderColor = colors.border,
                        focusedTextColor = colors.textPrimary,
                        unfocusedTextColor = colors.textPrimary
                    ),
                    modifier = Modifier.fillMaxWidth()
                )
            },
            confirmButton = {
                Button(
                    onClick = {
                        if (renameText.isNotBlank()) {
                            gwStore?.renameProfile(target.id, renameText)
                        }
                        renamingTarget = null
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo)
                ) {
                    Text("保存".loc)
                }
            },
            dismissButton = {
                TextButton(
                    onClick = { renamingTarget = null },
                    colors = ButtonDefaults.textButtonColors(contentColor = colors.textSecondary)
                ) {
                    Text("取消".loc)
                }
            },
            containerColor = colors.surface
        )
    }

    removingTarget?.let { target ->
        AlertDialog(
            onDismissRequest = { removingTarget = null },
            title = { Text("移除主机".loc, color = colors.textPrimary, fontWeight = FontWeight.Bold) },
            text = {
                Text(
                    text = "确定移除「%s」吗？将通知该网关解绑此设备并清除该主机的本地缓存。".loc(target.resolvedDisplayName),
                    color = colors.textSecondary,
                    fontSize = 14.sp
                )
            },
            confirmButton = {
                Button(
                    onClick = {
                        removingTarget = null
                        haptic.medium()
                        if (target.id == activeId) {
                            onUnpairActive()
                        } else {
                            gwStore?.removeProfile(target.id)
                        }
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = colors.accentRed)
                ) {
                    Text("移除".loc)
                }
            },
            dismissButton = {
                TextButton(
                    onClick = { removingTarget = null },
                    colors = ButtonDefaults.textButtonColors(contentColor = colors.textSecondary)
                ) {
                    Text("取消".loc)
                }
            },
            containerColor = colors.surface
        )
    }
}
