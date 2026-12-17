package com.antigravity.mobile.ui.components

import android.content.ContentValues
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.os.Build
import android.os.SystemClock
import android.provider.MediaStore
import android.util.Base64
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.ArrowForward
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asAndroidBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.antigravity.mobile.data.model.*
import com.antigravity.mobile.data.service.*
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

// region 1. BrowserViewerDialog (Remote Live Browser Frame Stream & Touch Takeover)

@Composable
fun HostUpdatesSubpageContent(
    initialDesktopStatus: DesktopUpdateStatus? = null,
    initialGatewayStatus: GatewaySelfUpdateStatus? = null,
    targetProfileId: String? = null,
    refreshSignal: Int = 0,
    connectionManager: ConnectionManager? = null,
    prefs: PreferencesManager? = null,
    onBusyChange: ((Boolean) -> Unit)? = null,
    onStatusUpdated: ((DesktopUpdateStatus?, GatewaySelfUpdateStatus?) -> Unit)? = null,
    onHandoffGatewayUpgradeToAgent: ((String) -> Unit)? = null
) {
    val colors = AntigravityTheme.colors
    val scope = rememberCoroutineScope()
    val context = LocalContext.current
    val api = ApiClient.defaultInstance
    val gwStore = remember { GatewayProfileStore.sharedOrNull() }
    val profiles by (gwStore?.profilesFlow?.collectAsState() ?: remember { mutableStateOf(emptyList()) })
    val activeProfileIdState by (gwStore?.activeProfileIdFlow?.collectAsState() ?: remember { mutableStateOf<String?>(null) })
    val hasMultipleGateways = profiles.size > 1
    val effectiveTargetProfileId = remember(targetProfileId) {
        targetProfileId ?: gwStore?.activeProfileId
    }
    val targetHostName = remember(effectiveTargetProfileId, profiles) {
        effectiveTargetProfileId?.let { id ->
            profiles.firstOrNull { it.id == id }?.resolvedDisplayName?.takeIf { it.isNotBlank() }
        }
    }
    var pinnedBaseUrl by remember(effectiveTargetProfileId) { mutableStateOf<String?>(null) }

    fun isTargetStillActive(): Boolean {
        val tid = effectiveTargetProfileId ?: return true
        val aid = gwStore?.activeProfileId ?: return true
        return tid == aid
    }

    suspend fun resolveTargetRequest(
        requireIdentityCheck: Boolean
    ): Pair<Pair<String?, GatewayRequestContext?>?, String?> {
        val store = gwStore
        if (store == null || !store.hasMultipleGateways || effectiveTargetProfileId == null) {
            return (null to null) to null
        }
        val targetCtx = store.requestContext(effectiveTargetProfileId)
            ?: return null to "目标主机已被移除，请返回后重新选择".loc
        val liveApi = ApiClient.defaultInstance
            ?: return null to "未配置网关地址".loc
        val (verifiedBase, err) = liveApi.resolveVerifiedContextBaseUrl(
            context = targetCtx,
            preferredBaseUrl = pinnedBaseUrl,
            connectionManager = connectionManager,
            requireIdentityCheck = requireIdentityCheck
        )
        if (verifiedBase == null) {
            return null to (err ?: "连接超时".loc)
        }
        pinnedBaseUrl = verifiedBase
        return (verifiedBase to targetCtx) to null
    }

    var desktopStatus by remember { mutableStateOf(initialDesktopStatus) }
    var changelog by remember { mutableStateOf<String?>(null) }
    var isLoading by remember { mutableStateOf(true) }
    var isApplyingDesktop by remember { mutableStateOf(false) }
    var showConfirmDesktopApply by remember { mutableStateOf(false) }
    var desktopResultNotice by remember { mutableStateOf<String?>(null) }
    var desktopErrorMsg by remember { mutableStateOf<String?>(null) }

    var gatewayStatus by remember { mutableStateOf(initialGatewayStatus) }
    var selectedGatewayChannel by remember {
        mutableStateOf(
            com.antigravity.mobile.data.service.GatewayVersionGuard.effectivePreferredGatewayChannel(
                initialChannel = initialGatewayStatus?.channel,
                gatewayVersion = initialGatewayStatus?.currentVersion
            )
        )
    }
    var loadedGatewayChannel by remember { mutableStateOf(initialGatewayStatus?.channel) }
    var loadJob by remember { mutableStateOf<Job?>(null) }
    var loadGeneration by remember { mutableIntStateOf(0) }
    var isApplyingGateway by remember { mutableStateOf(false) }
    var isWaitingGatewayReconnect by remember { mutableStateOf(false) }
    var showConfirmGatewayApply by remember { mutableStateOf(false) }
    var gatewayResultNotice by remember { mutableStateOf<String?>(null) }
    var gatewayErrorMsg by remember { mutableStateOf<String?>(null) }
    var gatewayUnsupported by remember { mutableStateOf(false) }
    var copiedUpgradeCmd by remember { mutableStateOf(false) }
    var pollJob by remember { mutableStateOf<Job?>(null) }
    val lastKnownGwVer by com.antigravity.mobile.data.service.GatewayVersionGuard.lastKnownGatewayVersion.collectAsState()
    val activeGwMismatch by com.antigravity.mobile.data.service.GatewayVersionGuard.activeMismatch.collectAsState()
    val targetMatchesActive = effectiveTargetProfileId == null ||
        activeProfileIdState == null ||
        effectiveTargetProfileId == activeProfileIdState

    val effectiveGwVer = gatewayStatus?.currentVersion?.takeIf { it.isNotBlank() }
        ?: if (targetMatchesActive) lastKnownGwVer.orEmpty() else ""
    val clientVer = com.antigravity.mobile.data.service.GatewayVersionGuard.clientReleaseVersion
    val gatewayStatusMatchesSelectedChannel = gatewayStatus != null && loadedGatewayChannel == selectedGatewayChannel
    val matchedGatewayStatus = if (gatewayStatusMatchesSelectedChannel) gatewayStatus else null
    val gatewayHasMatchedUpdate = matchedGatewayStatus?.updateAvailable == true
    val rawGatewayBehindClient = com.antigravity.mobile.data.service.GatewayVersionGuard.isGatewayBehindClient(
        effectiveGwVer,
        clientVer
    )
    val scopedActiveGwMismatch = if (targetMatchesActive) activeGwMismatch else null
    val knownSameCorePrereleaseBehind = scopedActiveGwMismatch?.let { m ->
        com.antigravity.mobile.data.service.GatewayVersionGuard.normalizeVersion(m.gatewayVersion) ==
            com.antigravity.mobile.data.service.GatewayVersionGuard.normalizeVersion(effectiveGwVer) &&
            com.antigravity.mobile.data.service.GatewayVersionGuard.normalizeVersion(m.clientVersion) ==
            com.antigravity.mobile.data.service.GatewayVersionGuard.normalizeVersion(clientVer)
    } == true
    val isGatewayBehindClient = when {
        !rawGatewayBehindClient -> false
        !com.antigravity.mobile.data.service.GatewayVersionGuard.isSameCorePrereleaseBehind(effectiveGwVer, clientVer) -> true
        matchedGatewayStatus != null -> !com.antigravity.mobile.data.service.GatewayVersionGuard.isSameCorePrereleaseSatisfied(
            gatewayStatus = matchedGatewayStatus,
            gatewayVersion = effectiveGwVer,
            clientVersion = clientVer,
            knownPrereleaseBehind = knownSameCorePrereleaseBehind
        )
        isLoading -> knownSameCorePrereleaseBehind
        else -> true
    }
    val isLegacyBetaUnsupported = !isLoading &&
        selectedGatewayChannel == "beta" &&
        loadedGatewayChannel == "beta" &&
        isGatewayBehindClient &&
        matchedGatewayStatus != null &&
        matchedGatewayStatus.channel != "beta" &&
        !gatewayHasMatchedUpdate
    val effectiveInstallMethod = (matchedGatewayStatus?.installMethod ?: gatewayStatus?.installMethod).orEmpty().lowercase()
    val isHostManualOnlyInstall = effectiveInstallMethod == "container" ||
        effectiveInstallMethod == "bind_mount" ||
        effectiveInstallMethod == "noexec"
    val isHeadlessHubGateway = (matchedGatewayStatus?.hubHeadless ?: gatewayStatus?.hubHeadless) == true
    val isGatewayBusy = isApplyingGateway || isWaitingGatewayReconnect || (gatewayStatus?.isInProgress == true)
    val shouldShowAgentFallback = !isGatewayBusy && (
        gatewayUnsupported ||
            !gatewayErrorMsg.isNullOrBlank() ||
            !matchedGatewayStatus?.checkError.isNullOrBlank() ||
            (gatewayHasMatchedUpdate && matchedGatewayStatus?.canSelfUpdate != true) ||
            isLegacyBetaUnsupported
        )
    val anyHasUpdate = (desktopStatus?.updateAvailable == true) || gatewayHasMatchedUpdate || isGatewayBehindClient
    val hasAnyLoadedData = desktopStatus != null || gatewayStatus != null
    val bothFailed = !isLoading && !hasAnyLoadedData && (desktopErrorMsg != null || gatewayErrorMsg != null)

    LaunchedEffect(isLoading, isGatewayBusy) {
        onBusyChange?.invoke(isLoading || isGatewayBusy)
    }

    fun startPollingGateway(
        previousVersion: String,
        expectedVersion: String?,
        resumingActiveUpdate: Boolean = false,
        initialTargetBase: String? = null,
        initialTargetCtx: GatewayRequestContext? = null
    ) {
        pollJob?.cancel()
        pollJob = scope.launch {
            var pollTargetBase = initialTargetBase ?: pinnedBaseUrl
            var pollTargetCtx = initialTargetCtx
            var sawRestarting = (gatewayStatus?.state == "restarting")
            var sawActiveUpdate = resumingActiveUpdate || isApplyingGateway || (gatewayStatus?.isInProgress == true)
            var consecutiveErrors = 0
            var errorStartedAtMs = 0L
            val startedAtMs = SystemClock.elapsedRealtime()
            val baseTimeoutMs = 300_000L // 5 min base budget
            val maxTimeoutMs = 360_000L  // extend up to 6 min while live progress keeps advancing
            val reconnectGraceMs = 90_000L // 90s wall-clock reconnect grace during gateway restart
            var deadlineMs = startedAtMs + baseTimeoutMs
            var lastStageMsg = gatewayStatus?.stageMessage.orEmpty()
            var lastState = gatewayStatus?.state.orEmpty()

            while (isActive && SystemClock.elapsedRealtime() < deadlineMs) {
                delay(1200)
                if (!isActive) return@launch

                val liveApi = ApiClient.defaultInstance
                val pollChannel = selectedGatewayChannel
                val res = liveApi?.fetchGatewaySelfUpdateStatus(
                    refresh = false,
                    channel = pollChannel,
                    baseUrlOverride = pollTargetBase,
                    context = pollTargetCtx
                )
                if (res != null && res.isSuccess) {
                    val st = res.getOrNull() ?: continue
                    consecutiveErrors = 0
                    errorStartedAtMs = 0L
                    gatewayStatus = st
                    loadedGatewayChannel = pollChannel

                    val curStageMsg = st.stageMessage.orEmpty()
                    val curState = st.state.orEmpty()
                    if (st.isInProgress && (curStageMsg != lastStageMsg || curState != lastState)) {
                        lastStageMsg = curStageMsg
                        lastState = curState
                        val extended = minOf(startedAtMs + maxTimeoutMs, SystemClock.elapsedRealtime() + 90_000L)
                        if (extended > deadlineMs) {
                            deadlineMs = extended
                        }
                    }

                    if (st.state == "restarting") {
                        sawRestarting = true
                        sawActiveUpdate = true
                        isWaitingGatewayReconnect = true
                        continue
                    }
                    if (st.isInProgress) {
                        sawActiveUpdate = true
                        continue
                    }
                    if (st.state == "failed") {
                        isApplyingGateway = false
                        isWaitingGatewayReconnect = false
                        gatewayErrorMsg = st.error?.takeIf { it.isNotBlank() } ?: "mgy 网关更新失败".loc
                        if (isTargetStillActive()) {
                            onStatusUpdated?.invoke(desktopStatus, st)
                        }
                        return@launch
                    }

                    val cur = st.currentVersion.orEmpty()
                    val versionChanged = cur.isNotBlank() && previousVersion.isNotBlank() && cur != previousVersion
                    val reachedExpected = !expectedVersion.isNullOrBlank() && cur == expectedVersion
                    if (sawRestarting || versionChanged || reachedExpected || st.state == "completed") {
                        isApplyingGateway = false
                        isWaitingGatewayReconnect = false
                        gatewayResultNotice = if (cur.isNotBlank() && (sawRestarting || versionChanged || reachedExpected)) {
                            "mgy 网关已升级至 v%s".loc(cur)
                        } else {
                            st.stageMessage?.takeIf { it.isNotBlank() } ?: "mgy 网关更新完成".loc
                        }
                        val refreshed = liveApi.fetchGatewaySelfUpdateStatus(
                            refresh = true,
                            channel = pollChannel,
                            baseUrlOverride = pollTargetBase,
                            context = pollTargetCtx
                        ).getOrNull()
                        val finalStatus = refreshed ?: st
                        if (refreshed != null) {
                            gatewayStatus = refreshed
                            loadedGatewayChannel = pollChannel
                        }
                        if (isTargetStillActive()) {
                            com.antigravity.mobile.data.service.GatewayVersionGuard.observeSelfUpdateStatus(
                                status = finalStatus,
                                context = context,
                                prefs = prefs,
                                expectedEpoch = GatewayRuntimeState.epoch,
                                expectedProfileId = effectiveTargetProfileId
                            )
                            onStatusUpdated?.invoke(desktopStatus, finalStatus)
                        }
                        return@launch
                    }
                } else {
                    consecutiveErrors++
                    val nowMs = SystemClock.elapsedRealtime()
                    if (errorStartedAtMs == 0L) errorStartedAtMs = nowMs
                    if (consecutiveErrors % 3 == 0) {
                        if (pollTargetCtx != null) {
                            val (reResolved, _) = resolveTargetRequest(requireIdentityCheck = true)
                            if (reResolved != null) {
                                pollTargetBase = reResolved.first
                                pollTargetCtx = reResolved.second
                            }
                        } else if (isTargetStillActive() && connectionManager != null && prefs != null) {
                            runCatching { connectionManager.probeEndpoints(prefs) }
                        }
                    }
                    if (sawRestarting || isApplyingGateway || sawActiveUpdate) {
                        isWaitingGatewayReconnect = true
                        if (nowMs - errorStartedAtMs >= reconnectGraceMs && consecutiveErrors >= 15) {
                            isApplyingGateway = false
                            isWaitingGatewayReconnect = false
                            gatewayErrorMsg = "网关重启重连超时，请刷新检查状态".loc
                            return@launch
                        }
                    } else if (consecutiveErrors >= 5) {
                        isApplyingGateway = false
                        isWaitingGatewayReconnect = false
                        gatewayErrorMsg = res?.exceptionOrNull()?.message ?: "检查更新失败".loc
                        return@launch
                    }
                }
            }
            isApplyingGateway = false
            isWaitingGatewayReconnect = false
            gatewayErrorMsg = "等待更新超时，请刷新检查当前版本".loc
        }
    }

    fun loadAll(forceGatewayRefresh: Boolean) {
        loadJob?.cancel()
        loadGeneration += 1
        val gen = loadGeneration
        val reqChannel = selectedGatewayChannel
        val loadEpoch = GatewayRuntimeState.epoch
        isLoading = true
        loadJob = scope.launch {
            desktopErrorMsg = null
            gatewayErrorMsg = null

            val (resolved, resolveErr) = resolveTargetRequest(requireIdentityCheck = true)
            if (gen != loadGeneration) return@launch
            if (resolved == null) {
                desktopErrorMsg = resolveErr
                gatewayErrorMsg = resolveErr
                isLoading = false
                return@launch
            }
            val (targetBase, targetCtx) = resolved

            val desktopJob = launch {
                val desktopRes = api?.fetchDesktopUpdateStatus(
                    baseUrlOverride = targetBase,
                    context = targetCtx
                )
                if (gen != loadGeneration) return@launch
                desktopRes
                    ?.onSuccess { desktopStatus = it }
                    ?.onFailure { desktopErrorMsg = it.message }
                val changelogRes = api?.fetchDesktopChangelog(
                    baseUrlOverride = targetBase,
                    context = targetCtx
                )
                if (gen != loadGeneration) return@launch
                changelogRes?.onSuccess { changelog = it.markdown }
            }
            val gatewayJob = launch {
                val gwRes = api?.fetchGatewaySelfUpdateStatus(
                    refresh = forceGatewayRefresh,
                    channel = reqChannel,
                    baseUrlOverride = targetBase,
                    context = targetCtx
                )
                if (gen != loadGeneration) return@launch
                gwRes
                    ?.onSuccess { st ->
                        gatewayUnsupported = false
                        gatewayStatus = st
                        loadedGatewayChannel = reqChannel
                        if (isTargetStillActive()) {
                            com.antigravity.mobile.data.service.GatewayVersionGuard.observeSelfUpdateStatus(
                                status = st,
                                context = context,
                                prefs = prefs,
                                expectedEpoch = loadEpoch,
                                expectedProfileId = effectiveTargetProfileId
                            )
                        }
                        if (st.state == "failed" && !st.error.isNullOrBlank()) {
                            gatewayErrorMsg = st.error
                        }
                        if (st.isInProgress) {
                            startPollingGateway(
                                previousVersion = st.currentVersion.orEmpty(),
                                expectedVersion = st.targetVersion ?: st.latestVersion,
                                resumingActiveUpdate = true,
                                initialTargetBase = targetBase,
                                initialTargetCtx = targetCtx
                            )
                        }
                    }
                    ?.onFailure { err ->
                        val msg = err.message.orEmpty()
                        if (msg.contains("HTTP 404")) {
                            gatewayUnsupported = true
                            loadedGatewayChannel = null
                            if (isTargetStillActive() && prefs != null) {
                                com.antigravity.mobile.data.service.GatewayVersionGuard.checkIfNeeded(context, prefs, force = false, allowAlert = false)
                            }
                        } else {
                            gatewayErrorMsg = msg
                        }
                    }
            }
            desktopJob.join()
            gatewayJob.join()
            if (gen != loadGeneration) return@launch
            if (isTargetStillActive()) {
                onStatusUpdated?.invoke(desktopStatus, gatewayStatus)
            }
            isLoading = false
        }
    }

    LaunchedEffect(Unit) {
        if (desktopStatus == null && initialDesktopStatus != null) desktopStatus = initialDesktopStatus
        if (gatewayStatus == null && initialGatewayStatus != null) {
            gatewayStatus = initialGatewayStatus
            loadedGatewayChannel = initialGatewayStatus.channel
        }
        loadAll(forceGatewayRefresh = false)
    }

    LaunchedEffect(refreshSignal) {
        if (refreshSignal > 0 && !isLoading && !isGatewayBusy) {
            loadAll(forceGatewayRefresh = true)
        }
    }

    DisposableEffect(Unit) {
        onDispose {
            loadJob?.cancel()
            loadJob = null
            pollJob?.cancel()
            pollJob = null
        }
    }

    val dCur = desktopStatus?.currentVersion?.takeIf { it.isNotBlank() }?.let { "v$it" }
        ?: if (desktopErrorMsg != null) "未连接".loc else "-"
    val dLatest = desktopStatus?.latestVersion?.takeIf { it.isNotBlank() }?.let { "v$it" }
    val gCur = effectiveGwVer.takeIf { it.isNotBlank() }?.let { "v$it" } ?: "-"
    val gLatest = matchedGatewayStatus?.latestVersion?.takeIf { it.isNotBlank() }?.let { "v$it" }
    val clientVerDisplay = com.antigravity.mobile.data.service.GatewayVersionGuard.clientVersionDisplay

    val heroAccentColor = when {
        isLoading && !hasAnyLoadedData -> colors.textSecondary
        bothFailed -> colors.accentOrange
        isGatewayBehindClient && !gatewayHasMatchedUpdate && !isGatewayBusy -> colors.accentOrange
        anyHasUpdate || isGatewayBusy -> colors.accentIndigo
        else -> colors.accentGreen
    }
    val heroTitle = when {
        isLoading && !hasAnyLoadedData -> "正在检查更新...".loc
        bothFailed -> "检查更新失败".loc
        isWaitingGatewayReconnect -> "正在重启网关...".loc
        isGatewayBehindClient && !gatewayHasMatchedUpdate -> "网关版本落后于手机端".loc
        anyHasUpdate -> "发现新版本".loc
        else -> "已是最新版本".loc
    }
    val rawHeroSubtitle: String? = when {
        isLoading && !hasAnyLoadedData -> null
        bothFailed -> null
        isWaitingGatewayReconnect -> "mgy 网关正在重启并恢复连接，请稍候".loc
        isGatewayBehindClient && !gatewayHasMatchedUpdate ->
            "手机端 %s 高于当前网关 %s，版本不匹配可能导致部分新功能缺失或异常".loc(clientVerDisplay, gCur)
        desktopStatus?.updateAvailable == true && gatewayHasMatchedUpdate ->
            "Antigravity 桌面端与 mgy 网关均有新版本".loc
        desktopStatus?.updateAvailable == true ->
            if (dLatest != null) "桌面端可升级至 %s".loc(dLatest) else "检测到可用的桌面端新版本".loc
        gatewayHasMatchedUpdate ->
            if (gLatest != null) "mgy 网关可升级至 %s".loc(gLatest) else "检测到可用的 mgy 网关新版本".loc
        desktopStatus != null && gatewayStatus != null ->
            "宿主机 Antigravity 与 mgy 网关均已是最新版本".loc
        gatewayStatus != null -> "宿主机 mgy 网关已是最新版本".loc
        desktopStatus != null -> "宿主机 Antigravity 已是最新版本".loc
        else -> null
    }
    val heroSubtitle: String? = when {
        hasMultipleGateways && !targetHostName.isNullOrBlank() && !rawHeroSubtitle.isNullOrBlank() ->
            "$targetHostName · $rawHeroSubtitle"
        hasMultipleGateways && !targetHostName.isNullOrBlank() && (isLoading || bothFailed) ->
            targetHostName
        else -> rawHeroSubtitle
    }

    val gatewayStageLabel = when {
        isWaitingGatewayReconnect -> "正在重启网关并自动重连...".loc
        !gatewayStatus?.stageMessage.isNullOrBlank() -> gatewayStatus?.stageMessage.orEmpty()
        gatewayStatus?.state == "checking" -> "正在检查 mgy 最新版本...".loc
        gatewayStatus?.state == "downloading" -> "正在下载 mgy 新版本...".loc
        gatewayStatus?.state == "verifying" -> "正在校验文件完整性...".loc
        gatewayStatus?.state == "replacing" -> "正在替换网关程序...".loc
        gatewayStatus?.state == "restarting" -> "正在重启网关并自动重连...".loc
        else -> "正在更新 mgy 网关...".loc
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 18.dp, vertical = 22.dp)
            .navigationBarsPadding(),
        verticalArrangement = Arrangement.spacedBy(20.dp),
        horizontalAlignment = Alignment.CenterHorizontally
    ) {
        // Hero Status Section (aligned with iOS DesktopUpdateSheet)
        Column(
            modifier = Modifier.fillMaxWidth().padding(top = 8.dp, bottom = 4.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(14.dp)
        ) {
            Box(contentAlignment = Alignment.BottomEnd) {
                Box(
                    modifier = Modifier
                        .size(76.dp)
                        .clip(CircleShape)
                        .background(heroAccentColor.copy(alpha = 0.13f))
                        .border(1.dp, heroAccentColor.copy(alpha = 0.22f), CircleShape),
                    contentAlignment = Alignment.Center
                ) {
                    if ((isLoading && !hasAnyLoadedData) || isGatewayBusy) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(26.dp),
                            strokeWidth = 2.5.dp,
                            color = heroAccentColor
                        )
                    } else {
                        Icon(
                            imageVector = Icons.Default.Computer,
                            contentDescription = null,
                            tint = if (anyHasUpdate) colors.accentIndigo else colors.textPrimary,
                            modifier = Modifier.size(32.dp)
                        )
                    }
                }
                if (!isGatewayBusy && !(isLoading && !hasAnyLoadedData) && (bothFailed || anyHasUpdate || hasAnyLoadedData)) {
                    val badgeIcon = when {
                        bothFailed -> Icons.Default.Error
                        anyHasUpdate -> Icons.Default.ArrowCircleDown
                        else -> Icons.Default.CheckCircle
                    }
                    Box(
                        modifier = Modifier
                            .offset(x = 2.dp, y = 2.dp)
                            .size(26.dp)
                            .clip(CircleShape)
                            .background(colors.background),
                        contentAlignment = Alignment.Center
                    ) {
                        Icon(
                            imageVector = badgeIcon,
                            contentDescription = null,
                            tint = heroAccentColor,
                            modifier = Modifier.size(22.dp)
                        )
                    }
                }
            }

            Column(
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(6.dp),
                modifier = Modifier.padding(horizontal = 12.dp)
            ) {
                Text(
                    text = heroTitle,
                    fontSize = 20.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = colors.textPrimary,
                    textAlign = TextAlign.Center
                )
                if (!heroSubtitle.isNullOrBlank()) {
                    Text(
                        text = heroSubtitle,
                        fontSize = 13.5.sp,
                        color = colors.textSecondary,
                        textAlign = TextAlign.Center,
                        lineHeight = 19.sp
                    )
                }
            }
        }

        if (hasAnyLoadedData || !isLoading) {
            // Section 1: Antigravity Desktop
            Column(
                modifier = Modifier.fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth().padding(horizontal = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Text(
                        text = "Antigravity 桌面端".loc,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = colors.textSecondary
                    )
                    if (desktopStatus?.updateAvailable == true) {
                        Text(
                            text = "有更新".loc,
                            color = Color.White,
                            fontSize = 10.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            modifier = Modifier
                                .clip(RoundedCornerShape(999.dp))
                                .background(colors.accentIndigo)
                                .padding(horizontal = 7.dp, vertical = 2.dp)
                        )
                    }
                }

                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(14.dp))
                        .background(colors.surface)
                        .border(0.5.dp, colors.border, RoundedCornerShape(14.dp))
                ) {
                    HostUpdateVersionRow(
                        label = "当前桌面端版本".loc,
                        value = dCur,
                        valueColor = if (desktopStatus != null) colors.textPrimary else colors.textSecondary,
                        bold = true
                    )
                    if (dLatest != null) {
                        HorizontalDivider(
                            modifier = Modifier.padding(start = 16.dp),
                            color = colors.separator.copy(alpha = 0.45f),
                            thickness = 0.5.dp
                        )
                        HostUpdateVersionRow(
                            label = "最新可用版本".loc,
                            value = dLatest,
                            valueColor = if (desktopStatus?.updateAvailable == true) colors.accentIndigo else colors.textSecondary,
                            bold = desktopStatus?.updateAvailable == true
                        )
                    }
                }

                if ((desktopStatus?.runningCount ?: 0) > 0 && desktopStatus?.updateAvailable == true) {
                    Text(
                        text = "注意：电脑端当前有 %d 个活跃会话运行中，应用更新会重启 Antigravity 桌面客户端。".loc(desktopStatus?.runningCount ?: 0),
                        fontSize = 12.5.sp,
                        color = colors.accentOrange,
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(12.dp))
                            .background(colors.accentOrange.copy(alpha = 0.11f))
                            .padding(horizontal = 14.dp, vertical = 10.dp)
                    )
                }
                desktopResultNotice?.let {
                    Text(
                        text = it,
                        fontSize = 13.sp,
                        color = colors.accentGreen,
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(12.dp))
                            .background(colors.accentGreen.copy(alpha = 0.11f))
                            .padding(horizontal = 14.dp, vertical = 10.dp)
                    )
                }
                desktopErrorMsg?.let {
                    val errColor = if (desktopStatus == null) colors.accentOrange else colors.accentRed
                    Text(
                        text = it,
                        fontSize = 13.sp,
                        color = errColor,
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(12.dp))
                            .background(errColor.copy(alpha = 0.11f))
                            .padding(horizontal = 14.dp, vertical = 10.dp)
                    )
                }

                if (desktopStatus?.updateAvailable == true && desktopResultNotice == null) {
                    Button(
                        enabled = !isApplyingDesktop,
                        onClick = { showConfirmDesktopApply = true },
                        modifier = Modifier.fillMaxWidth().height(46.dp),
                        shape = RoundedCornerShape(13.dp),
                        colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo)
                    ) {
                        Text(
                            text = if (isApplyingDesktop) "正在触发更新...".loc else "立即更新桌面端".loc,
                            fontSize = 14.5.sp,
                            fontWeight = FontWeight.SemiBold
                        )
                    }
                }
            }

            // Section 2: mgy Gateway
            Column(
                modifier = Modifier.fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth().padding(horizontal = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Text(
                        text = "mgy 网关".loc,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = colors.textSecondary
                    )
                    if (isGatewayBehindClient && !isGatewayBusy) {
                        Text(
                            text = "版本落后".loc,
                            color = Color.White,
                            fontSize = 10.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            modifier = Modifier
                                .clip(RoundedCornerShape(999.dp))
                                .background(colors.accentOrange)
                                .padding(horizontal = 7.dp, vertical = 2.dp)
                        )
                    } else if (gatewayHasMatchedUpdate && !isGatewayBusy) {
                        Text(
                            text = "有更新".loc,
                            color = Color.White,
                            fontSize = 10.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            modifier = Modifier
                                .clip(RoundedCornerShape(999.dp))
                                .background(colors.accentIndigo)
                                .padding(horizontal = 7.dp, vertical = 2.dp)
                        )
                    }
                }

                if (gatewayUnsupported) {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(14.dp))
                            .background(colors.surface)
                            .border(0.5.dp, colors.border, RoundedCornerShape(14.dp))
                    ) {
                        HostUpdateVersionRow(
                            label = "当前手机端版本".loc,
                            value = clientVerDisplay,
                            valueColor = colors.textPrimary,
                            bold = true
                        )
                        HorizontalDivider(
                            modifier = Modifier.padding(start = 16.dp),
                            color = colors.separator.copy(alpha = 0.45f),
                            thickness = 0.5.dp
                        )
                        HostUpdateVersionRow(
                            label = "当前网关版本".loc,
                            value = gCur,
                            valueColor = if (isGatewayBehindClient) colors.accentOrange else colors.textSecondary,
                            bold = true
                        )
                    }
                    Text(
                        text = "当前网关版本暂不支持远程自更新检测，请在电脑端执行 mgy update 升级，或一键转发给 Agent 协助升级。".loc,
                        fontSize = 13.sp,
                        color = colors.accentOrange,
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(12.dp))
                            .background(colors.accentOrange.copy(alpha = 0.11f))
                            .padding(horizontal = 14.dp, vertical = 10.dp)
                    )
                } else {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(14.dp))
                            .background(colors.surface)
                            .border(0.5.dp, colors.border, RoundedCornerShape(14.dp))
                    ) {
                        HostUpdateVersionRow(
                            label = "当前手机端版本".loc,
                            value = clientVerDisplay,
                            valueColor = colors.textPrimary,
                            bold = true
                        )
                        HorizontalDivider(
                            modifier = Modifier.padding(start = 16.dp),
                            color = colors.separator.copy(alpha = 0.45f),
                            thickness = 0.5.dp
                        )
                        HostUpdateVersionRow(
                            label = "当前网关版本".loc,
                            value = gCur,
                            valueColor = when {
                                isGatewayBehindClient -> colors.accentOrange
                                gatewayStatus != null -> colors.textPrimary
                                else -> colors.textSecondary
                            },
                            bold = true
                        )
                        HorizontalDivider(
                            modifier = Modifier.padding(start = 16.dp),
                            color = colors.separator.copy(alpha = 0.45f),
                            thickness = 0.5.dp
                        )
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(horizontal = 16.dp, vertical = 10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Text(
                                text = "更新通道".loc,
                                fontSize = 14.sp,
                                color = colors.textSecondary,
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
                                listOf("stable" to "正式版".loc, "beta" to "Beta").forEach { (chKey, chLabel) ->
                                    val selected = selectedGatewayChannel == chKey
                                    Box(
                                        modifier = Modifier
                                            .clip(RoundedCornerShape(7.dp))
                                            .background(if (selected) colors.accentIndigo else Color.Transparent)
                                            .clickable(enabled = !isLoading && !isGatewayBusy && !selected) {
                                                selectedGatewayChannel = chKey
                                                loadedGatewayChannel = null
                                                gatewayResultNotice = null
                                                gatewayErrorMsg = null
                                                loadAll(forceGatewayRefresh = true)
                                            }
                                            .padding(horizontal = 11.dp, vertical = 5.dp)
                                    ) {
                                        Text(
                                            text = chLabel,
                                            fontSize = 12.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            color = if (selected) Color.White else colors.textSecondary,
                                            maxLines = 1,
                                            softWrap = false
                                        )
                                    }
                                }
                            }
                        }
                        if (gLatest != null) {
                            HorizontalDivider(
                                modifier = Modifier.padding(start = 16.dp),
                                color = colors.separator.copy(alpha = 0.45f),
                                thickness = 0.5.dp
                            )
                            HostUpdateVersionRow(
                                label = "最新可用版本".loc,
                                value = gLatest,
                                valueColor = if (gatewayHasMatchedUpdate) colors.accentIndigo else colors.textSecondary,
                                bold = gatewayHasMatchedUpdate
                            )
                        } else if (!matchedGatewayStatus?.checkError.isNullOrBlank()) {
                            HorizontalDivider(
                                modifier = Modifier.padding(start = 16.dp),
                                color = colors.separator.copy(alpha = 0.45f),
                                thickness = 0.5.dp
                            )
                            HostUpdateVersionRow(
                                label = "最新可用版本".loc,
                                value = "检测失败".loc,
                                valueColor = colors.accentOrange,
                                bold = false
                            )
                        }
                    }

                    if (isGatewayBehindClient && !isGatewayBusy) {
                        Text(
                            text = if (isLegacyBetaUnsupported) {
                                "当前网关版本落后于手机端，可能导致部分新功能缺失或接口异常；旧版网关暂不支持远程直切 Beta 通道，可点击下方按钮转发给 Agent 协助升级。".loc
                            } else {
                                "当前网关版本落后于手机端，版本不匹配可能导致部分新功能缺失或接口异常，建议升级至匹配版本。".loc
                            },
                            fontSize = 12.5.sp,
                            color = colors.accentOrange,
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(12.dp))
                                .background(colors.accentOrange.copy(alpha = 0.11f))
                                .padding(horizontal = 14.dp, vertical = 10.dp)
                        )
                    }

                    if (isGatewayBusy) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(12.dp))
                                .background(colors.accentIndigo.copy(alpha = 0.11f))
                                .padding(horizontal = 14.dp, vertical = 11.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            CircularProgressIndicator(
                                modifier = Modifier.size(16.dp),
                                strokeWidth = 2.dp,
                                color = colors.accentIndigo
                            )
                            Text(
                                text = gatewayStageLabel,
                                fontSize = 13.sp,
                                fontWeight = FontWeight.Medium,
                                color = colors.accentIndigo
                            )
                        }
                    }

                    if ((matchedGatewayStatus?.runningCount ?: 0) > 0 && gatewayHasMatchedUpdate && !isGatewayBusy) {
                        Text(
                            text = "当前有 %d 个活跃会话运行中，重启网关会短暂断开重连，不会中断电脑端任务。".loc(matchedGatewayStatus?.runningCount ?: 0),
                            fontSize = 12.5.sp,
                            color = colors.accentOrange,
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(12.dp))
                                .background(colors.accentOrange.copy(alpha = 0.11f))
                                .padding(horizontal = 14.dp, vertical = 10.dp)
                        )
                    }

                    gatewayResultNotice?.let {
                        Text(
                            text = it,
                            fontSize = 13.sp,
                            color = colors.accentGreen,
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(12.dp))
                                .background(colors.accentGreen.copy(alpha = 0.11f))
                                .padding(horizontal = 14.dp, vertical = 10.dp)
                        )
                    }
                    gatewayErrorMsg?.let {
                        Text(
                            text = it,
                            fontSize = 13.sp,
                            color = colors.accentRed,
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(12.dp))
                                .background(colors.accentRed.copy(alpha = 0.11f))
                                .padding(horizontal = 14.dp, vertical = 10.dp)
                        )
                    }

                    if (gatewayHasMatchedUpdate && !isLoading && !isGatewayBusy) {
                        if (matchedGatewayStatus?.canSelfUpdate == true) {
                            Button(
                                onClick = { showConfirmGatewayApply = true },
                                modifier = Modifier.fillMaxWidth().height(46.dp),
                                shape = RoundedCornerShape(13.dp),
                                colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo)
                            ) {
                                Text(
                                    text = if (selectedGatewayChannel == "beta") {
                                        "升级并重启 mgy 网关 (Beta)".loc
                                    } else {
                                        "升级并重启 mgy 网关".loc
                                    },
                                    fontSize = 14.5.sp,
                                    fontWeight = FontWeight.SemiBold
                                )
                            }
                        } else {
                            Text(
                                text = matchedGatewayStatus?.cannotUpdateReason?.takeIf { it.isNotBlank() }
                                    ?: "当前安装环境不支持一键覆盖，请在电脑端执行 mgy update 升级。".loc,
                                fontSize = 12.5.sp,
                                color = colors.accentOrange,
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(12.dp))
                                    .background(colors.accentOrange.copy(alpha = 0.11f))
                                    .padding(horizontal = 14.dp, vertical = 10.dp)
                            )
                        }
                    }
                }

                val showAgentFallbackButton = onHandoffGatewayUpgradeToAgent != null && !isHostManualOnlyInstall && !isHeadlessHubGateway
                val showCopyCmdFallbackButton = !isHostManualOnlyInstall
                if (shouldShowAgentFallback && (showAgentFallbackButton || showCopyCmdFallbackButton)) {
                    val cmd = com.antigravity.mobile.data.service.GatewayVersionGuard.recommendedUpgradeCommand(
                        gatewayStatus = gatewayStatus,
                        isBeta = selectedGatewayChannel == "beta",
                        prefs = prefs
                    )
                    Column(
                        modifier = Modifier.fillMaxWidth(),
                        verticalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        if (showAgentFallbackButton) {
                            Button(
                                onClick = {
                                    if (effectiveTargetProfileId != null && effectiveTargetProfileId != gwStore?.activeProfileId) {
                                        GatewaySwitcher.switchTo(
                                            profileId = effectiveTargetProfileId,
                                            showToast = false
                                        )
                                    }
                                    val prompt = com.antigravity.mobile.data.service.GatewayVersionGuard.buildAgentUpgradePrompt(
                                        gatewayStatus = gatewayStatus,
                                        errorMessage = gatewayErrorMsg,
                                        unsupported = gatewayUnsupported,
                                        isBeta = selectedGatewayChannel == "beta",
                                        prefs = prefs
                                    )
                                    onHandoffGatewayUpgradeToAgent?.invoke(prompt)
                                },
                                modifier = Modifier.fillMaxWidth().height(46.dp),
                                shape = RoundedCornerShape(13.dp),
                                colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo)
                            ) {
                                Text(
                                    text = "转发给 Agent 协助升级/排查".loc,
                                    fontSize = 14.5.sp,
                                    fontWeight = FontWeight.SemiBold
                                )
                            }
                        }
                        if (showCopyCmdFallbackButton) {
                            OutlinedButton(
                                onClick = {
                                    val cm = context.getSystemService(android.content.Context.CLIPBOARD_SERVICE) as? android.content.ClipboardManager
                                    cm?.setPrimaryClip(android.content.ClipData.newPlainText("mgy update", cmd))
                                    copiedUpgradeCmd = true
                                    scope.launch {
                                        delay(2000L)
                                        copiedUpgradeCmd = false
                                    }
                                },
                                modifier = Modifier.fillMaxWidth().height(42.dp),
                                shape = RoundedCornerShape(12.dp)
                            ) {
                                Text(
                                    text = if (copiedUpgradeCmd) {
                                        "已复制命令：%s".loc(cmd)
                                    } else {
                                        "复制升级命令：%s".loc(cmd)
                                    },
                                    fontSize = 12.5.sp,
                                    fontFamily = FontFamily.Monospace,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    color = colors.textSecondary
                                )
                            }
                        }
                    }
                }
            }

            val md = changelog?.trim().orEmpty()
            if (md.isNotEmpty()) {
                Column(
                    modifier = Modifier.fillMaxWidth(),
                    verticalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Text(
                        text = "桌面端更新日志".loc,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = colors.textSecondary,
                        modifier = Modifier.padding(horizontal = 4.dp)
                    )
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(14.dp))
                            .background(colors.surface)
                            .border(0.5.dp, colors.border, RoundedCornerShape(14.dp))
                            .padding(16.dp)
                    ) {
                        MarkdownContentView(content = md)
                    }
                }
            }
        }

        Spacer(modifier = Modifier.height(12.dp))
    }

    if (showConfirmDesktopApply) {
        val confirmDesktopTitle = if (hasMultipleGateways && !targetHostName.isNullOrBlank()) {
            "确认更新并重启「%s」的 Antigravity？".loc(targetHostName)
        } else {
            "确认重启并更新桌面端？".loc
        }
        val confirmDesktopMessage = if (hasMultipleGateways && !targetHostName.isNullOrBlank()) {
            "更新期间「%s」上的 Antigravity 将短暂重启，移动端网关会在重启完成后自动重连。".loc(targetHostName)
        } else {
            "更新期间电脑端 Antigravity 将短暂重启，移动端网关会在重启完成后自动重连。".loc
        }
        AlertDialog(
            onDismissRequest = { showConfirmDesktopApply = false },
            containerColor = colors.surface,
            title = { Text(confirmDesktopTitle, fontSize = 16.sp, fontWeight = FontWeight.Bold) },
            text = {
                Text(
                    confirmDesktopMessage,
                    fontSize = 13.sp,
                    color = colors.textSecondary
                )
            },
            confirmButton = {
                Button(
                    onClick = {
                        showConfirmDesktopApply = false
                        isApplyingDesktop = true
                        desktopErrorMsg = null
                        scope.launch {
                            val (resolved, resolveErr) = resolveTargetRequest(requireIdentityCheck = true)
                            if (resolved == null) {
                                desktopErrorMsg = resolveErr ?: "目标主机地址与网关身份不匹配，已阻止误发升级指令".loc
                                isApplyingDesktop = false
                                return@launch
                            }
                            val (targetBase, targetCtx) = resolved
                            api?.applyDesktopUpdate(
                                baseUrlOverride = targetBase,
                                context = targetCtx
                            )
                                ?.onSuccess { resp ->
                                    if (resp.ok) desktopResultNotice = resp.message ?: "已下发桌面端更新指令".loc
                                    else desktopErrorMsg = resp.error ?: "触发更新失败".loc
                                }
                                ?.onFailure { desktopErrorMsg = it.message }
                            isApplyingDesktop = false
                        }
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = colors.accentOrange)
                ) {
                    Text("确认更新".loc)
                }
            },
            dismissButton = {
                TextButton(onClick = { showConfirmDesktopApply = false }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            }
        )
    }

    if (showConfirmGatewayApply) {
        val confirmGatewayTitle = if (hasMultipleGateways && !targetHostName.isNullOrBlank()) {
            "确认更新并重启「%s」的 mgy 网关？".loc(targetHostName)
        } else {
            "确认更新并重启 mgy 网关？".loc
        }
        val confirmGatewayMessage = if (hasMultipleGateways && !targetHostName.isNullOrBlank()) {
            "「%s」将下载校验最新 mgy 网关并重启，期间手机会短暂断开并自动恢复连接。".loc(targetHostName)
        } else {
            "电脑端将下载校验最新 mgy 网关并重启，期间手机会短暂断开并自动恢复连接。".loc
        }
        AlertDialog(
            onDismissRequest = { showConfirmGatewayApply = false },
            containerColor = colors.surface,
            title = { Text(confirmGatewayTitle, fontSize = 16.sp, fontWeight = FontWeight.Bold) },
            text = {
                Text(
                    confirmGatewayMessage,
                    fontSize = 13.sp,
                    color = colors.textSecondary
                )
            },
            confirmButton = {
                Button(
                    onClick = {
                        showConfirmGatewayApply = false
                        isApplyingGateway = true
                        gatewayErrorMsg = null
                        gatewayResultNotice = null
                        val prevVer = gatewayStatus?.currentVersion.orEmpty()
                        val expectedVer = matchedGatewayStatus?.latestVersion
                        scope.launch {
                            val (resolved, resolveErr) = resolveTargetRequest(requireIdentityCheck = true)
                            if (resolved == null) {
                                isApplyingGateway = false
                                gatewayErrorMsg = resolveErr ?: "目标主机地址与网关身份不匹配，已阻止误发升级指令".loc
                                return@launch
                            }
                            val (targetBase, targetCtx) = resolved
                            api?.applyGatewaySelfUpdate(
                                channel = selectedGatewayChannel,
                                baseUrlOverride = targetBase,
                                context = targetCtx
                            )
                                ?.onSuccess { resp ->
                                    if (resp.ok) {
                                        startPollingGateway(
                                            previousVersion = prevVer,
                                            expectedVersion = expectedVer,
                                            initialTargetBase = targetBase,
                                            initialTargetCtx = targetCtx
                                        )
                                    } else {
                                        isApplyingGateway = false
                                        gatewayErrorMsg = resp.error ?: "触发 mgy 网关更新失败".loc
                                    }
                                }
                                ?.onFailure {
                                    isApplyingGateway = false
                                    gatewayErrorMsg = it.message ?: "触发 mgy 网关更新失败".loc
                                }
                        }
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo)
                ) {
                    Text("确认升级并重启".loc)
                }
            },
            dismissButton = {
                TextButton(onClick = { showConfirmGatewayApply = false }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            }
        )
    }
}

@Composable
private fun HostUpdateVersionRow(
    label: String,
    value: String,
    valueColor: Color,
    bold: Boolean = false
) {
    val colors = AntigravityTheme.colors
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp, vertical = 14.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween
    ) {
        Text(
            text = label,
            fontSize = 14.5.sp,
            color = colors.textSecondary,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.weight(1f, fill = false).padding(end = 12.dp)
        )
        Text(
            text = value,
            fontSize = 15.sp,
            fontFamily = FontFamily.Monospace,
            fontWeight = if (bold) FontWeight.SemiBold else FontWeight.Medium,
            color = valueColor,
            maxLines = 1,
            softWrap = false,
            overflow = TextOverflow.Ellipsis
        )
    }
}

// endregion

// region 4. WorkspaceSearchTab (Embedded inside CascadeChangesSheet)

