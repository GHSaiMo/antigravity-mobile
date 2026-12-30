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
import com.antigravity.mobile.data.service.UpstreamStopOutcome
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


internal data class NetworkCandidateRowItem(
    val id: String,
    val title: String,
    val urlString: String,
    val hostDisplay: String,
    val isActive: Boolean,
    val isLanOnly: Boolean
)

@Composable
internal fun NetworkDiagnosticsSubpageContent(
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
    val lastElectionReasons by connectionManager.lastElectionReasons.collectAsState()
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
    var canStopUpstream by remember { mutableStateOf(false) }
    var stopTarget by remember { mutableStateOf<String?>(null) }
    var isStoppingUpstream by remember { mutableStateOf(false) }
    var stopStatusText by remember { mutableStateOf<String?>(null) }
    var stopFeedbackError by remember { mutableStateOf<String?>(null) }
    var stopJob by remember { mutableStateOf<Job?>(null) }
    var showStopConfirmDialog by remember { mutableStateOf(false) }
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
        if (!isPaired || isDemoMode) {
            canLaunchUpstream = false
            launchTarget = null
            canStopUpstream = false
            stopTarget = null
            return@LaunchedEffect
        }
        if (linkSnapshot?.desktop == "ok") {
            val wasLaunching = isLaunchingUpstream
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
            val cap = onProbeUpstreamLaunch?.invoke()
                ?: ApiClient.defaultInstance?.probeUpstreamLaunchCapability()
                ?: UpstreamLaunchCapability(canLaunch = false)
            canStopUpstream = cap.canStop
            stopTarget = cap.stopTarget
            return@LaunchedEffect
        }
        canStopUpstream = false
        stopTarget = null
        if (!isStoppingUpstream) {
            stopFeedbackError = null
        }
        val cap = onProbeUpstreamLaunch?.invoke()
            ?: ApiClient.defaultInstance?.probeUpstreamLaunchCapability()
            ?: UpstreamLaunchCapability(canLaunch = false)
        if (cap.alreadyConnected) {
            canLaunchUpstream = false
            launchTarget = null
            launchFeedbackError = null
            canStopUpstream = cap.canStop
            stopTarget = cap.stopTarget
        } else {
            canLaunchUpstream = cap.canLaunch
            launchTarget = cap.target
            canStopUpstream = false
            stopTarget = null
        }
    }

    DisposableEffect(Unit) {
        onDispose {
            launchJob?.cancel()
            launchJob = null
            stopJob?.cancel()
            stopJob = null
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
    val activeIsReachableDirect = (route?.kind == GatewayRouteKind.LAN || route?.kind == GatewayRouteKind.TAILSCALE) &&
        activeStatus?.isReachable == true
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

                if (!isDemoMode && (linkSnapshot?.desktop == "ok" || isStoppingUpstream) && (canStopUpstream || isStoppingUpstream)) {
                    val stopLabel = when {
                        isStoppingUpstream -> stopStatusText
                            ?: if (stopTarget == "cli") "正在退出电脑端 Antigravity CLI...".loc else "正在退出电脑端 Antigravity...".loc
                        stopTarget == "cli" -> "退出电脑端 Antigravity CLI".loc
                        else -> "退出电脑端 Antigravity".loc
                    }
                    HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable(enabled = !isStoppingUpstream) {
                                haptic.light()
                                showStopConfirmDialog = true
                            }
                            .padding(horizontal = 16.dp, vertical = 14.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.Center
                    ) {
                        if (isStoppingUpstream) {
                            CircularProgressIndicator(
                                modifier = Modifier.size(15.dp),
                                strokeWidth = 2.dp,
                                color = colors.accentRed
                            )
                            Spacer(modifier = Modifier.width(8.dp))
                            Text(
                                text = stopLabel,
                                color = colors.textSecondary,
                                fontSize = 14.5.sp,
                                fontWeight = FontWeight.Medium,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        } else {
                            Icon(
                                imageVector = Icons.Default.PowerSettingsNew,
                                contentDescription = null,
                                tint = colors.accentRed,
                                modifier = Modifier.size(17.dp)
                            )
                            Spacer(modifier = Modifier.width(6.dp))
                            Text(
                                text = stopLabel,
                                color = colors.accentRed,
                                fontSize = 14.5.sp,
                                fontWeight = FontWeight.SemiBold,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    }

                    if (!stopFeedbackError.isNullOrBlank()) {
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
                                text = stopFeedbackError.orEmpty(),
                                color = colors.textPrimary,
                                fontSize = 12.5.sp,
                                lineHeight = 18.sp
                            )
                        }
                    }
                }

                if (showStopConfirmDialog) {
                    val dialogTitle = if (stopTarget == "cli") "退出电脑端 Antigravity CLI".loc else "退出电脑端 Antigravity".loc
                    val dialogMessage = if (stopTarget == "cli") {
                        "确定要停止电脑端 Antigravity CLI 吗？网关会保持运行，稍后可随时重新启动。".loc
                    } else {
                        "确定要退出电脑端 Antigravity 吗？网关会保持运行，如存在运行中的 Agent 任务或未保存弹窗将自动中止退出以保护数据。".loc
                    }
                    AlertDialog(
                        onDismissRequest = { showStopConfirmDialog = false },
                        containerColor = colors.surface,
                        titleContentColor = colors.textPrimary,
                        textContentColor = colors.textSecondary,
                        title = { Text(text = dialogTitle, fontWeight = FontWeight.SemiBold) },
                        text = { Text(text = dialogMessage, fontSize = 14.sp, lineHeight = 20.sp) },
                        confirmButton = {
                            TextButton(
                                onClick = {
                                    showStopConfirmDialog = false
                                    if (isStoppingUpstream) return@TextButton
                                    haptic.medium()
                                    isStoppingUpstream = true
                                    stopFeedbackError = null
                                    stopStatusText = null
                                    val targetHint = stopTarget
                                    stopJob?.cancel()
                                    stopJob = scope.launch {
                                        val outcome = ApiClient.defaultInstance?.stopUpstreamAndWait(targetHint) { msg ->
                                            stopStatusText = msg
                                        } ?: UpstreamStopOutcome.Failed("退出电脑端 Antigravity 失败，请检查电脑状态后重试".loc)
                                        isStoppingUpstream = false
                                        stopStatusText = null
                                        when (outcome) {
                                            is UpstreamStopOutcome.Stopped -> {
                                                canStopUpstream = false
                                                stopTarget = null
                                                stopFeedbackError = null
                                                onReconnectEvents?.invoke()
                                                launchProbeTrigger++
                                            }
                                            is UpstreamStopOutcome.Failed -> {
                                                stopFeedbackError = outcome.message
                                            }
                                            is UpstreamStopOutcome.TimedOut -> {
                                                stopFeedbackError = outcome.message
                                            }
                                        }
                                    }
                                }
                            ) {
                                Text(
                                    text = "确认退出".loc,
                                    color = colors.accentRed,
                                    fontWeight = FontWeight.SemiBold
                                )
                            }
                        },
                        dismissButton = {
                            TextButton(onClick = { showStopConfirmDialog = false }) {
                                Text(text = "取消".loc, color = colors.textSecondary)
                            }
                        }
                    )
                }

                HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable(enabled = !isReconnecting) {
                            haptic.light()
                            isReconnecting = true
                            connectionManager.invalidatePreferredEndpointForCurrentNetwork()
                            scope.launch {
                                try {
                                    connectionManager.probeEndpoints(
                                        prefs = prefs,
                                        forceLanProbe = true,
                                        ignoreRememberedPreference = true
                                    )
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
                            !item.isActive && activeIsReachableDirect -> "待命".loc to colors.textSecondary
                            item.isActive -> "待测速".loc to colors.textSecondary
                            else -> "备用".loc to colors.textSecondary
                        }
                        val nonSelectionReasonLabel: String? = if (!item.isActive && itemStatus?.isReachable == true) {
                            when (lastElectionReasons[itemKey]) {
                                com.antigravity.mobile.data.service.RouteNonSelectionReason.SLOWER_DIRECT,
                                com.antigravity.mobile.data.service.RouteNonSelectionReason.HIGHER_LATENCY -> "延迟较高".loc
                                com.antigravity.mobile.data.service.RouteNonSelectionReason.DIRECT_PREFERRED_OVER_PUBLIC -> "直连优先".loc
                                com.antigravity.mobile.data.service.RouteNonSelectionReason.STICKY_DIRECT_TIE_KEPT,
                                com.antigravity.mobile.data.service.RouteNonSelectionReason.STICKY_PUBLIC_KEPT -> "记忆锁定".loc
                                else -> null
                            }
                        } else {
                            null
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
                            Column(
                                horizontalAlignment = Alignment.End,
                                verticalArrangement = Arrangement.spacedBy(2.dp),
                                modifier = Modifier.widthIn(max = 148.dp)
                            ) {
                                Text(
                                    text = badgeText,
                                    color = badgeColor,
                                    fontSize = 12.5.sp,
                                    fontWeight = if (item.isActive) FontWeight.SemiBold else FontWeight.Normal,
                                    fontFamily = FontFamily.Monospace,
                                    textAlign = TextAlign.End,
                                    maxLines = 2,
                                    overflow = TextOverflow.Ellipsis
                                )
                                if (!nonSelectionReasonLabel.isNullOrEmpty()) {
                                    Text(
                                        text = nonSelectionReasonLabel,
                                        color = colors.textSecondary.copy(alpha = 0.82f),
                                        fontSize = 11.sp,
                                        textAlign = TextAlign.End,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                            }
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
internal fun NetworkDiagKeyValueRow(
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

internal fun pairedHostPlatformIcon(platform: String?): ImageVector = when (platform?.lowercase()) {
    "windows", "win" -> Icons.Default.DesktopWindows
    "linux" -> Icons.Default.Dns
    "darwin", "macos", "mac" -> Icons.Default.LaptopMac
    else -> Icons.Default.Computer
}

internal fun pairedHostSubtitle(profile: com.antigravity.mobile.data.model.GatewayProfile): String {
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

internal fun abbreviatePairedDeviceId(raw: String): String {
    return if (raw.length > 18) "${raw.take(10)}...${raw.takeLast(4)}" else raw
}

@Composable
internal fun PairedHostsSubpageContent(
    prefs: PreferencesManager,
    connectionManager: ConnectionManager? = null,
    linkSnapshot: com.antigravity.mobile.data.service.LinkSnapshot? = null,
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
    val emptyStatuses = remember { kotlinx.coroutines.flow.MutableStateFlow<Map<String, com.antigravity.mobile.data.service.EndpointHealthStatus>>(emptyMap()) }
    val profiles by (gwStore?.profilesFlow ?: emptyProfiles).collectAsState()
    val activeId by (gwStore?.activeProfileIdFlow ?: emptyActiveId).collectAsState()
    val summaries by (gwStore?.summariesFlow ?: emptySummaries).collectAsState()
    val endpointStatuses by (connectionManager?.endpointStatuses ?: emptyStatuses).collectAsState()
    val isDemoMode by prefs.isDemoModeFlow.collectAsState()
    val activeGatewayBaseUrl by prefs.gatewayBaseUrlFlow.collectAsState()

    var renamingTarget by remember { mutableStateOf<com.antigravity.mobile.data.model.GatewayProfile?>(null) }
    var renameText by remember { mutableStateOf("") }
    var removingTarget by remember { mutableStateOf<com.antigravity.mobile.data.model.GatewayProfile?>(null) }
    var sharePairTarget by remember { mutableStateOf<com.antigravity.mobile.data.model.GatewayProfile?>(null) }

    val isActiveHostConnected = remember(prefs.isPaired(), isDemoMode, linkSnapshot, endpointStatuses, activeGatewayBaseUrl) {
        if (!prefs.isPaired() || isDemoMode) {
            false
        } else {
            val linkConnected = linkSnapshot != null &&
                com.antigravity.mobile.data.service.LinkHealth.evaluate(linkSnapshot, System.currentTimeMillis()) ==
                com.antigravity.mobile.data.service.LinkHealthState.CONNECTED
            val endpointReachable = activeGatewayBaseUrl?.let { url ->
                endpointStatuses[url]?.isReachable == true
            } ?: false
            linkConnected || endpointReachable
        }
    }

    fun routeDescFor(profile: com.antigravity.mobile.data.model.GatewayProfile): String {
        val isActive = (profile.id == activeId)
        val url = if (isActive) {
            activeGatewayBaseUrl.orEmpty()
        } else {
            profile.lanServerUrl?.takeIf { it.isNotBlank() }
                ?: profile.gatewayBaseUrl?.takeIf { it.isNotBlank() }
                ?: profile.primaryCloudUrl.orEmpty()
        }
        return if (url.contains("multigravity.app", ignoreCase = true) || url.startsWith("https://", ignoreCase = true)) {
            "${"已连接".loc} · ${"E2EE 端到端加密".loc}"
        } else {
            "${"已连接".loc} · ${"局域网直连".loc}"
        }
    }

    LaunchedEffect(Unit) {
        if (prefs.isPaired() && !isDemoMode) {
            gwStore?.runtimeApiClient()?.refreshGatewayCompat(force = true)
        }
    }

    LaunchedEffect(profiles.size) {
        if (profiles.size > 1) {
            gwStore?.refreshInactiveSummaries(force = false, minIntervalMs = 10_000L)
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
            if (profiles.isEmpty() && prefs.isPaired()) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(12.dp))
                        .background(colors.surface)
                        .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                ) {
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
                }
            } else {
                Column(
                    modifier = Modifier.fillMaxWidth(),
                    verticalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    profiles.forEach { profile ->
                        val isActive = profile.id == activeId
                        val summary = summaries[profile.id]
                        val devId = remember(profile.id, isActive, prefs.deviceId) {
                            prefs.readProfileDeviceId(profile.id)?.takeIf { it.isNotBlank() }
                                ?: if (isActive) prefs.deviceId?.takeIf { it.isNotBlank() } else null
                        }
                        val subtitle = remember(profile) { pairedHostSubtitle(profile) }
                        var menuExpanded by remember(profile.id) { mutableStateOf(false) }

                        val isHostChecking = !isActive && (summary == null || (summary.isRefreshing && summary.updatedAtMs == 0L))
                        val isHostOnline = if (isActive) isActiveHostConnected else (summary?.isReachable == true && !isHostChecking)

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

                            if (!isDemoMode && profile.canDelegatePair) {
                                HorizontalDivider(
                                    color = colors.separator.copy(alpha = 0.4f),
                                    thickness = 0.5.dp,
                                    modifier = Modifier.padding(start = 16.dp)
                                )
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clickable(enabled = isHostOnline) {
                                            haptic.light()
                                            sharePairTarget = profile
                                        }
                                        .padding(horizontal = 16.dp, vertical = 12.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(12.dp)
                                ) {
                                    Box(
                                        modifier = Modifier.width(34.dp),
                                        contentAlignment = Alignment.Center
                                    ) {
                                        Icon(
                                            imageVector = Icons.Default.QrCode2,
                                            contentDescription = null,
                                            tint = if (isHostOnline) colors.accentIndigo else colors.textSecondary,
                                            modifier = Modifier.size(19.dp)
                                        )
                                    }
                                    Text(
                                        text = "配对其他设备".loc,
                                        color = if (isHostOnline) colors.textPrimary else colors.textSecondary,
                                        fontSize = 14.5.sp,
                                        fontWeight = FontWeight.Medium,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier.weight(1f)
                                    )
                                    if (isHostChecking) {
                                        CircularProgressIndicator(
                                            color = colors.textSecondary,
                                            strokeWidth = 1.5.dp,
                                            modifier = Modifier.size(14.dp)
                                        )
                                    } else {
                                        Text(
                                            text = if (isHostOnline) "生成二维码或链接".loc else "主机离线".loc,
                                            color = colors.textSecondary,
                                            fontSize = 12.5.sp,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                    }
                                    if (isHostOnline) {
                                        Icon(
                                            imageVector = Icons.AutoMirrored.Filled.NavigateNext,
                                            contentDescription = null,
                                            tint = colors.textSecondary.copy(alpha = 0.6f),
                                            modifier = Modifier.size(17.dp)
                                        )
                                    }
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

    sharePairTarget?.let { target ->
        val isTargetActive = (target.id == activeId)
        val targetCtx = remember(target.id, isTargetActive) {
            if (isTargetActive) null else gwStore?.requestContext(target.id)
        }
        ShareDevicePairingDialog(
            apiClient = gwStore?.runtimeApiClient(),
            hostDisplayName = target.resolvedDisplayName,
            hostPlatformIcon = pairedHostPlatformIcon(target.platform),
            routeDescription = routeDescFor(target),
            targetProfileId = target.id,
            targetContext = targetCtx,
            onDismiss = { sharePairTarget = null }
        )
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
