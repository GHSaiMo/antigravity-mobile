package com.antigravity.mobile.ui.components

import android.app.KeyguardManager
import android.content.ClipData
import android.content.ClipDescription
import android.content.ClipboardManager
import android.content.Context
import android.graphics.Bitmap
import android.hardware.biometrics.BiometricManager
import android.hardware.biometrics.BiometricPrompt
import android.os.Build
import android.os.CancellationSignal
import android.os.PersistableBundle
import android.widget.Toast
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.FilterQuality
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.core.content.ContextCompat
import com.antigravity.mobile.data.model.GatewayRequestContext
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.ConnectionManager
import com.antigravity.mobile.data.service.DelegatedPairDeviceSummary
import com.antigravity.mobile.data.service.DelegatedPairException
import com.antigravity.mobile.data.service.DelegatedPairSessionResponse
import com.antigravity.mobile.data.service.GatewayProfileStore
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.rememberHaptic
import com.google.zxing.BarcodeFormat
import com.google.zxing.EncodeHintType
import com.google.zxing.qrcode.QRCodeWriter
import com.google.zxing.qrcode.decoder.ErrorCorrectionLevel
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withContext
import kotlin.coroutines.resume
import kotlin.math.ceil

private val delegatedCleanupScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
private val delegatedTealAccent = Color(0xFF14B8A6)

private sealed class SharePairUiState {
    data object Authenticating : SharePairUiState()
    data object Loading : SharePairUiState()
    data class Active(val session: DelegatedPairSessionResponse, val qrBitmap: Bitmap?) : SharePairUiState()
    data class Expired(val session: DelegatedPairSessionResponse, val qrBitmap: Bitmap?) : SharePairUiState()
    data class Paired(val session: DelegatedPairSessionResponse, val device: DelegatedPairDeviceSummary) : SharePairUiState()
    data class Revoked(val deviceName: String) : SharePairUiState()
    data class Failed(val message: String, val canRetry: Boolean) : SharePairUiState()
}

@Composable
internal fun ShareDevicePairingDialog(
    apiClient: ApiClient?,
    hostDisplayName: String,
    hostPlatformIcon: ImageVector,
    routeDescription: String,
    targetProfileId: String? = null,
    targetContext: GatewayRequestContext? = null,
    onDismiss: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val context = LocalContext.current
    val haptic = rememberHaptic()
    val scope = rememberCoroutineScope()

    var uiState by remember { mutableStateOf<SharePairUiState>(SharePairUiState.Authenticating) }
    var remainingSeconds by remember { mutableIntStateOf(180) }
    var isRefreshing by remember { mutableStateOf(false) }
    var isRevoking by remember { mutableStateOf(false) }
    var showRevokeConfirm by remember { mutableStateOf(false) }
    var revokeError by remember { mutableStateOf<String?>(null) }
    var activeSessionIdForCleanup by remember { mutableStateOf<String?>(null) }
    var activeBaseUrlForCleanup by remember { mutableStateOf<String?>(null) }
    var resolvedRouteDescription by remember { mutableStateOf<String?>(null) }
    var refreshTrigger by remember { mutableIntStateOf(0) }

    fun copyToClipboard(label: String, text: String, toast: String, sensitive: Boolean = true) {
        haptic.light()
        val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager
        val clip = ClipData.newPlainText(label, text)
        if (sensitive && Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            clip.description.extras = PersistableBundle().apply {
                putBoolean(ClipDescription.EXTRA_IS_SENSITIVE, true)
            }
        }
        cm?.setPrimaryClip(clip)
        Toast.makeText(context, toast, Toast.LENGTH_SHORT).show()
    }

    suspend fun issueSession(keepCurrentCard: Boolean) {
        val client = apiClient
        if (client == null) {
            uiState = SharePairUiState.Failed("当前主机未连接，请待连接恢复后再试。".loc, canRetry = false)
            return
        }
        val previousSessionId = activeSessionIdForCleanup
        val previousBaseUrl = activeBaseUrlForCleanup
        isRefreshing = true
        if (!keepCurrentCard) {
            uiState = SharePairUiState.Loading
        }
        val res = client.createDelegatedPairSession(targetContext = targetContext)
        isRefreshing = false
        res.onSuccess { session ->
            if (!previousSessionId.isNullOrBlank() && previousSessionId != session.sessionId) {
                delegatedCleanupScope.launch {
                    client.cancelDelegatedPairSession(
                        sessionId = previousSessionId,
                        targetContext = targetContext,
                        baseUrlOverride = previousBaseUrl
                    )
                }
            }
            val bmp = withContext(Dispatchers.Default) { buildDelegatedQrBitmap(session.uri, 512) }
            activeSessionIdForCleanup = session.sessionId
            activeBaseUrlForCleanup = session.resolvedBaseUrl.takeIf { it.isNotBlank() }
            if (session.resolvedBaseUrl.isNotBlank()) {
                val host = ConnectionManager.extractHost(session.resolvedBaseUrl)
                val isLan = ConnectionManager.isLanHost(host) || ConnectionManager.isTailscaleHost(host)
                resolvedRouteDescription = if (isLan) {
                    "${"已连接".loc} · ${"局域网直连".loc}"
                } else {
                    "${"已连接".loc} · ${"E2EE 端到端加密".loc}"
                }
            }
            remainingSeconds = maxOf(0, ceil((session.expiresAtMs - System.currentTimeMillis()) / 1000.0).toInt())
            uiState = SharePairUiState.Active(session, bmp)
        }.onFailure { err ->
            val dpErr = err as? DelegatedPairException
            val retryable = dpErr?.retryable ?: true
            if (dpErr != null && dpErr.errorCode in setOf(
                    "delegation_disabled",
                    "delegation_platform_forbidden",
                    "delegation_depth_exceeded",
                    "unsupported_gateway"
                )
            ) {
                val pid = targetProfileId ?: GatewayProfileStore.sharedOrNull()?.activeProfileId
                if (!pid.isNullOrBlank()) {
                    GatewayProfileStore.sharedOrNull()?.backfillGatewayMetadata(
                        profileId = pid,
                        gatewayId = null,
                        gatewayName = null,
                        platform = null,
                        canDelegatePair = false
                    )
                }
            }
            uiState = SharePairUiState.Failed(err.message ?: "无法生成配对二维码".loc, canRetry = retryable)
        }
    }

    LaunchedEffect(refreshTrigger) {
        if (refreshTrigger == 0) {
            uiState = SharePairUiState.Authenticating
            val verified = verifyAndroidDeviceOwner(context)
            if (!verified) {
                uiState = SharePairUiState.Failed("未通过身份验证，已取消生成配对二维码。".loc, canRetry = true)
                return@LaunchedEffect
            }
            issueSession(keepCurrentCard = false)
        }
    }

    // Countdown + polling while Active
    val activeSession = (uiState as? SharePairUiState.Active)?.session
    val activeBitmap = (uiState as? SharePairUiState.Active)?.qrBitmap
    LaunchedEffect(activeSession?.sessionId) {
        val session = activeSession ?: return@LaunchedEffect
        val client = apiClient ?: return@LaunchedEffect
        val pollJob = launch {
            while (true) {
                delay(2_000L)
                val pollRes = client.pollDelegatedPairSession(
                    sessionId = session.sessionId,
                    targetContext = targetContext,
                    baseUrlOverride = activeBaseUrlForCleanup ?: session.resolvedBaseUrl.takeIf { it.isNotBlank() }
                )
                pollRes.onSuccess { outcome ->
                    when (outcome.status) {
                        "paired" -> {
                            activeSessionIdForCleanup = null
                            haptic.medium()
                            val summary = outcome.device ?: DelegatedPairDeviceSummary(
                                deviceId = "",
                                deviceName = "新设备".loc,
                                platform = "other",
                                e2eeReady = true
                            )
                            uiState = SharePairUiState.Paired(session, summary)
                            return@launch
                        }
                        "expired", "canceled" -> {
                            activeSessionIdForCleanup = null
                            uiState = SharePairUiState.Expired(session, activeBitmap)
                            return@launch
                        }
                    }
                }.onFailure { err ->
                    if ((err as? DelegatedPairException)?.errorCode == "session_not_found") {
                        activeSessionIdForCleanup = null
                        uiState = SharePairUiState.Expired(session, activeBitmap)
                        return@launch
                    }
                }
            }
        }
        try {
            while (true) {
                val left = maxOf(0, ceil((session.expiresAtMs - System.currentTimeMillis()) / 1000.0).toInt())
                remainingSeconds = left
                if (left <= 0) {
                    activeSessionIdForCleanup = null
                    pollJob.cancel()
                    uiState = SharePairUiState.Expired(session, activeBitmap)
                    break
                }
                delay(1_000L)
            }
        } finally {
            pollJob.cancel()
        }
    }

    // Cancel unconsumed pairing code immediately when dialog closes
    DisposableEffect(Unit) {
        onDispose {
            val sid = activeSessionIdForCleanup
            val baseOverride = activeBaseUrlForCleanup
            activeSessionIdForCleanup = null
            if (!sid.isNullOrBlank() && apiClient != null) {
                delegatedCleanupScope.launch {
                    apiClient.cancelDelegatedPairSession(
                        sessionId = sid,
                        targetContext = targetContext,
                        baseUrlOverride = baseOverride
                    )
                }
            }
        }
    }

    val layoutDirection = LocalLayoutDirection.current
    Dialog(
        onDismissRequest = onDismiss,
        properties = DialogProperties(
            usePlatformDefaultWidth = true,
            decorFitsSystemWindows = false
        )
    ) {
        ConfigureFullScreenDarkDialogWindow(
            opaqueBlackBackground = true,
            lightSystemBars = !colors.isDark,
            opaqueBackgroundColor = colors.background.toArgb()
        )
        val rootView = LocalView.current
        val screenLocScratch = remember(rootView) { IntArray(2) }
        var rootPositionKey by remember { mutableStateOf(0L) }
        val safeSystemPadding = rememberDialogSafeSystemBarsPadding(positionKey = rootPositionKey)
        val safeTop = safeSystemPadding.calculateTopPadding()
        val safeBottom = safeSystemPadding.calculateBottomPadding()
        val safeStart = safeSystemPadding.calculateStartPadding(layoutDirection)
        val safeEnd = safeSystemPadding.calculateEndPadding(layoutDirection)

        Surface(
            modifier = Modifier
                .fillMaxSize()
                .onGloballyPositioned { coords ->
                    rootView.getLocationOnScreen(screenLocScratch)
                    val size = coords.size
                    val key = ((screenLocScratch[0].toLong() and 0xFFFFL) shl 48) or
                        ((screenLocScratch[1].toLong() and 0xFFFFL) shl 32) or
                        ((size.width.toLong() and 0xFFFFL) shl 16) or
                        (size.height.toLong() and 0xFFFFL)
                    if (key != rootPositionKey) {
                        rootPositionKey = key
                    }
                },
            color = colors.background
        ) {
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(start = safeStart, top = safeTop, end = safeEnd, bottom = safeBottom)
            ) {
                // Top Bar
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 16.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Spacer(modifier = Modifier.width(48.dp))
                    Text(
                        text = "配对其他设备".loc,
                        color = colors.textPrimary,
                        fontSize = 17.sp,
                        fontWeight = FontWeight.SemiBold,
                        textAlign = TextAlign.Center,
                        modifier = Modifier.weight(1f)
                    )
                    TextButton(
                        onClick = onDismiss,
                        contentPadding = PaddingValues(horizontal = 8.dp, vertical = 4.dp)
                    ) {
                        Text(
                            text = "完成".loc,
                            color = colors.accentIndigo,
                            fontSize = 15.sp,
                            fontWeight = FontWeight.SemiBold
                        )
                    }
                }
                HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)

                when (val s = uiState) {
                    is SharePairUiState.Authenticating -> {
                        CenteredStatusView(
                            icon = Icons.Default.Fingerprint,
                            iconTint = colors.accentIndigo,
                            showSpinner = false,
                            title = "正在验证机主身份".loc,
                            subtitle = "验证通过后将生成一次性配对二维码".loc
                        )
                    }
                    is SharePairUiState.Loading -> {
                        CenteredStatusView(
                            icon = null,
                            iconTint = colors.accentIndigo,
                            showSpinner = true,
                            title = "正在生成配对二维码…".loc,
                            subtitle = hostDisplayName
                        )
                    }
                    is SharePairUiState.Active -> {
                        SharePairQrContent(
                            session = s.session,
                            qrBitmap = s.qrBitmap,
                            isExpired = false,
                            remainingSeconds = remainingSeconds,
                            hostDisplayName = s.session.hostName.ifBlank { hostDisplayName },
                            hostPlatformIcon = hostPlatformIcon,
                            routeDescription = resolvedRouteDescription ?: routeDescription,
                            isRefreshing = isRefreshing,
                            onCopyUri = { copyToClipboard("Pairing Link", s.session.uri, "已复制配对链接".loc) },
                            onCopyCode = { copyToClipboard("Pairing Code", s.session.code, "已复制配对码".loc) },
                            onCopyWebUrl = { copyToClipboard("Web URL", s.session.webUrl, "已复制网页地址".loc) },
                            onRefresh = { scope.launch { issueSession(keepCurrentCard = true) } }
                        )
                    }
                    is SharePairUiState.Expired -> {
                        SharePairQrContent(
                            session = s.session,
                            qrBitmap = s.qrBitmap,
                            isExpired = true,
                            remainingSeconds = 0,
                            hostDisplayName = s.session.hostName.ifBlank { hostDisplayName },
                            hostPlatformIcon = hostPlatformIcon,
                            routeDescription = resolvedRouteDescription ?: routeDescription,
                            isRefreshing = isRefreshing,
                            onCopyUri = {},
                            onCopyCode = {},
                            onCopyWebUrl = {},
                            onRefresh = { scope.launch { issueSession(keepCurrentCard = false) } }
                        )
                    }
                    is SharePairUiState.Paired -> {
                        SharePairSuccessContent(
                            hostName = s.session.hostName.ifBlank { hostDisplayName },
                            device = s.device,
                            isRevoking = isRevoking,
                            revokeError = revokeError,
                            onDone = onDismiss,
                            onRequestRevoke = { showRevokeConfirm = true }
                        )
                    }
                    is SharePairUiState.Revoked -> {
                        Column(
                            modifier = Modifier
                                .fillMaxSize()
                                .padding(horizontal = 20.dp, vertical = 20.dp),
                            horizontalAlignment = Alignment.CenterHorizontally
                        ) {
                            Spacer(modifier = Modifier.weight(1f))
                            Box(
                                modifier = Modifier
                                    .size(72.dp)
                                    .clip(CircleShape)
                                    .background(colors.accentOrange.copy(alpha = 0.14f)),
                                contentAlignment = Alignment.Center
                            ) {
                                Icon(
                                    imageVector = Icons.Default.VerifiedUser,
                                    contentDescription = null,
                                    tint = colors.accentOrange,
                                    modifier = Modifier.size(38.dp)
                                )
                            }
                            Spacer(modifier = Modifier.height(14.dp))
                            Text(
                                text = "已撤销该设备授权".loc,
                                color = colors.textPrimary,
                                fontSize = 20.sp,
                                fontWeight = FontWeight.Bold
                            )
                            Spacer(modifier = Modifier.height(8.dp))
                            Text(
                                text = "已移除「%s」的访问权限并断开连接，当前手机不受影响。".loc(s.deviceName),
                                color = colors.textSecondary,
                                fontSize = 14.sp,
                                textAlign = TextAlign.Center
                            )
                            Spacer(modifier = Modifier.weight(1f))
                            Button(
                                onClick = onDismiss,
                                colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo),
                                shape = RoundedCornerShape(13.dp),
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .height(48.dp)
                            ) {
                                Text("完成".loc, fontSize = 16.sp, fontWeight = FontWeight.SemiBold)
                            }
                        }
                    }
                    is SharePairUiState.Failed -> {
                        Column(
                            modifier = Modifier
                                .fillMaxSize()
                                .padding(horizontal = 24.dp, vertical = 20.dp),
                            horizontalAlignment = Alignment.CenterHorizontally
                        ) {
                            Spacer(modifier = Modifier.weight(1f))
                            Box(
                                modifier = Modifier
                                    .size(68.dp)
                                    .clip(CircleShape)
                                    .background(colors.accentOrange.copy(alpha = 0.14f)),
                                contentAlignment = Alignment.Center
                            ) {
                                Icon(
                                    imageVector = Icons.Default.Warning,
                                    contentDescription = null,
                                    tint = colors.accentOrange,
                                    modifier = Modifier.size(32.dp)
                                )
                            }
                            Spacer(modifier = Modifier.height(14.dp))
                            Text(
                                text = "无法生成配对二维码".loc,
                                color = colors.textPrimary,
                                fontSize = 19.sp,
                                fontWeight = FontWeight.Bold
                            )
                            Spacer(modifier = Modifier.height(8.dp))
                            Text(
                                text = s.message,
                                color = colors.textSecondary,
                                fontSize = 14.sp,
                                textAlign = TextAlign.Center
                            )
                            Spacer(modifier = Modifier.weight(1f))
                            if (s.canRetry) {
                                Button(
                                    onClick = {
                                        scope.launch {
                                            val verified = verifyAndroidDeviceOwner(context)
                                            if (verified) {
                                                issueSession(keepCurrentCard = false)
                                            }
                                        }
                                    },
                                    colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo),
                                    shape = RoundedCornerShape(13.dp),
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .height(48.dp)
                                ) {
                                    Text("重试".loc, fontSize = 16.sp, fontWeight = FontWeight.SemiBold)
                                }
                                Spacer(modifier = Modifier.height(8.dp))
                            }
                            TextButton(onClick = onDismiss) {
                                Text("关闭".loc, color = colors.textSecondary, fontSize = 15.sp)
                            }
                        }
                    }
                }
            }
        }
    }

    if (showRevokeConfirm) {
        val pairedState = uiState as? SharePairUiState.Paired
        AlertDialog(
            onDismissRequest = { showRevokeConfirm = false },
            title = { Text("撤销此设备授权".loc, color = colors.textPrimary, fontWeight = FontWeight.Bold) },
            text = {
                Text(
                    text = "将立即吊销该新设备的访问凭证并断开连接，不影响当前手机。".loc,
                    color = colors.textSecondary,
                    fontSize = 14.sp
                )
            },
            confirmButton = {
                Button(
                    onClick = {
                        showRevokeConfirm = false
                        val st = pairedState ?: return@Button
                        val client = apiClient ?: return@Button
                        scope.launch {
                            isRevoking = true
                            revokeError = null
                            val res = client.revokeDelegatedPairedDevice(
                                sessionId = st.session.sessionId,
                                targetContext = targetContext,
                                baseUrlOverride = activeBaseUrlForCleanup ?: st.session.resolvedBaseUrl.takeIf { it.isNotBlank() }
                            )
                            isRevoking = false
                            res.onSuccess {
                                haptic.medium()
                                uiState = SharePairUiState.Revoked(
                                    st.device.deviceName.ifBlank { "新设备".loc }
                                )
                            }.onFailure { err ->
                                revokeError = err.message
                            }
                        }
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = colors.accentRed)
                ) {
                    Text("立即撤销".loc)
                }
            },
            dismissButton = {
                TextButton(onClick = { showRevokeConfirm = false }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            },
            containerColor = colors.surface
        )
    }
}

@Composable
private fun SharePairQrContent(
    session: DelegatedPairSessionResponse,
    qrBitmap: Bitmap?,
    isExpired: Boolean,
    remainingSeconds: Int,
    hostDisplayName: String,
    hostPlatformIcon: ImageVector,
    routeDescription: String,
    isRefreshing: Boolean,
    onCopyUri: () -> Unit,
    onCopyCode: () -> Unit,
    onCopyWebUrl: () -> Unit,
    onRefresh: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val isUrgent = !isExpired && remainingSeconds <= 30
    val countdownText = if (isExpired) {
        "已过期".loc
    } else {
        String.format("%02d:%02d", remainingSeconds / 60, remainingSeconds % 60)
    }
    val countdownColor = when {
        isExpired -> colors.textSecondary
        isUrgent -> colors.accentOrange
        else -> colors.accentIndigo
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 16.dp, vertical = 14.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp)
    ) {
        // 1. Host header card
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(14.dp))
                .background(colors.surface)
                .border(0.75.dp, colors.border, RoundedCornerShape(14.dp))
                .padding(horizontal = 14.dp, vertical = 12.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp)
        ) {
            Box(
                modifier = Modifier
                    .size(38.dp)
                    .clip(RoundedCornerShape(10.dp))
                    .background(colors.accentIndigo.copy(alpha = 0.14f)),
                contentAlignment = Alignment.Center
            ) {
                Icon(
                    imageVector = hostPlatformIcon,
                    contentDescription = null,
                    tint = colors.accentIndigo,
                    modifier = Modifier.size(19.dp)
                )
            }
            Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                Text(
                    text = hostDisplayName,
                    color = colors.textPrimary,
                    fontSize = 15.5.sp,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(5.dp)) {
                    Box(
                        modifier = Modifier
                            .size(7.dp)
                            .clip(CircleShape)
                            .background(colors.accentGreen)
                    )
                    Text(
                        text = routeDescription,
                        color = colors.textSecondary,
                        fontSize = 12.5.sp,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }
            Row(
                modifier = Modifier
                    .clip(RoundedCornerShape(999.dp))
                    .background(countdownColor.copy(alpha = 0.13f))
                    .padding(horizontal = 9.dp, vertical = 5.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.Schedule,
                    contentDescription = null,
                    tint = countdownColor,
                    modifier = Modifier.size(13.dp)
                )
                Text(
                    text = countdownText,
                    color = countdownColor,
                    fontSize = 12.5.sp,
                    fontWeight = FontWeight.SemiBold,
                    fontFamily = FontFamily.Monospace
                )
            }
        }

        // 2. Crisp QR card
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(18.dp))
                .background(colors.surface)
                .border(0.75.dp, colors.border, RoundedCornerShape(18.dp))
                .padding(horizontal = 18.dp, vertical = 20.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(12.dp)
        ) {
            Box(
                modifier = Modifier
                    .size(228.dp)
                    .clip(RoundedCornerShape(16.dp))
                    .background(Color.White)
                    .border(0.75.dp, Color.Black.copy(alpha = 0.08f), RoundedCornerShape(16.dp)),
                contentAlignment = Alignment.Center
            ) {
                if (qrBitmap != null) {
                    Image(
                        bitmap = qrBitmap.asImageBitmap(),
                        contentDescription = "配对二维码".loc,
                        filterQuality = FilterQuality.None,
                        modifier = Modifier
                            .size(200.dp)
                            .alpha(if (isExpired) 0.18f else 1f)
                    )
                } else {
                    CircularProgressIndicator(color = colors.accentIndigo, modifier = Modifier.size(28.dp))
                }
                if (isExpired) {
                    Column(
                        modifier = Modifier
                            .clip(RoundedCornerShape(14.dp))
                            .background(colors.surface.copy(alpha = 0.95f))
                            .padding(horizontal = 16.dp, vertical = 12.dp),
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Text(
                            text = "配对码已过期".loc,
                            color = colors.textPrimary,
                            fontSize = 14.sp,
                            fontWeight = FontWeight.SemiBold
                        )
                        Button(
                            onClick = onRefresh,
                            enabled = !isRefreshing,
                            colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo),
                            shape = RoundedCornerShape(999.dp),
                            contentPadding = PaddingValues(horizontal = 16.dp, vertical = 6.dp)
                        ) {
                            Icon(Icons.Default.Refresh, contentDescription = null, modifier = Modifier.size(15.dp))
                            Spacer(modifier = Modifier.width(5.dp))
                            Text("重新生成".loc, fontSize = 13.5.sp, fontWeight = FontWeight.SemiBold)
                        }
                    }
                }
            }

            Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Text(
                    text = "用另一台手机 / iPad 扫描二维码".loc,
                    color = colors.textPrimary,
                    fontSize = 15.sp,
                    fontWeight = FontWeight.SemiBold,
                    textAlign = TextAlign.Center
                )
                Text(
                    text = "如在电脑浏览器配对，直接复制下方链接或配对码粘贴".loc,
                    color = colors.textSecondary,
                    fontSize = 12.5.sp,
                    textAlign = TextAlign.Center
                )
            }

            Row(
                modifier = Modifier
                    .clip(RoundedCornerShape(999.dp))
                    .background(colors.textPrimary.copy(alpha = 0.06f))
                    .padding(horizontal = 12.dp, vertical = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Box(
                    modifier = Modifier
                        .size(7.dp)
                        .clip(CircleShape)
                        .background(if (isExpired) colors.textSecondary else delegatedTealAccent)
                )
                Text(
                    text = if (isExpired) "当前配对码已失效，请重新生成".loc else "等待新设备扫码或输入配对码…".loc,
                    color = colors.textSecondary,
                    fontSize = 12.sp,
                    fontWeight = FontWeight.Medium
                )
            }
        }

        // 3. Action controls
        Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Button(
                onClick = onCopyUri,
                enabled = !isExpired,
                colors = ButtonDefaults.buttonColors(
                    containerColor = colors.accentIndigo,
                    disabledContainerColor = colors.accentIndigo.copy(alpha = 0.4f)
                ),
                shape = RoundedCornerShape(13.dp),
                modifier = Modifier
                    .fillMaxWidth()
                    .height(48.dp)
            ) {
                Icon(Icons.Default.ContentCopy, contentDescription = null, modifier = Modifier.size(16.dp))
                Spacer(modifier = Modifier.width(8.dp))
                Text("复制配对链接".loc, fontSize = 15.5.sp, fontWeight = FontWeight.SemiBold)
            }

            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                Row(
                    modifier = Modifier
                        .weight(1f)
                        .clip(RoundedCornerShape(12.dp))
                        .background(colors.surface)
                        .border(0.75.dp, colors.border, RoundedCornerShape(12.dp))
                        .clickable(enabled = !isExpired, onClick = onCopyCode)
                        .padding(vertical = 12.dp, horizontal = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.Center
                ) {
                    Icon(
                        imageVector = Icons.Default.Key,
                        contentDescription = null,
                        tint = if (isExpired) colors.textSecondary else colors.textPrimary,
                        modifier = Modifier.size(15.dp)
                    )
                    Spacer(modifier = Modifier.width(6.dp))
                    Text(
                        text = "复制配对码".loc,
                        color = if (isExpired) colors.textSecondary else colors.textPrimary,
                        fontSize = 13.5.sp,
                        fontWeight = FontWeight.Medium,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }

                if (session.webUrl.isNotBlank()) {
                    Row(
                        modifier = Modifier
                            .weight(1f)
                            .clip(RoundedCornerShape(12.dp))
                            .background(colors.surface)
                            .border(0.75.dp, colors.border, RoundedCornerShape(12.dp))
                            .clickable(onClick = onCopyWebUrl)
                            .padding(vertical = 12.dp, horizontal = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.Center
                    ) {
                        Icon(
                            imageVector = Icons.Default.Language,
                            contentDescription = null,
                            tint = colors.textPrimary,
                            modifier = Modifier.size(15.dp)
                        )
                        Spacer(modifier = Modifier.width(6.dp))
                        Text(
                            text = "复制网页地址".loc,
                            color = colors.textPrimary,
                            fontSize = 13.5.sp,
                            fontWeight = FontWeight.Medium,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }
            }
        }

        // 4. Security footer + refresh
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 4.dp, vertical = 2.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Row(
                modifier = Modifier.weight(1f),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.Shield,
                    contentDescription = null,
                    tint = delegatedTealAccent,
                    modifier = Modifier.size(14.dp)
                )
                Text(
                    text = "一次性有效 · 关闭页面即作废 · 仅限本人设备".loc,
                    color = colors.textSecondary,
                    fontSize = 11.5.sp
                )
            }
            Row(
                modifier = Modifier
                    .clip(RoundedCornerShape(8.dp))
                    .clickable(enabled = !isRefreshing, onClick = onRefresh)
                    .padding(horizontal = 6.dp, vertical = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                if (isRefreshing) {
                    CircularProgressIndicator(
                        color = colors.accentIndigo,
                        strokeWidth = 1.5.dp,
                        modifier = Modifier.size(12.dp)
                    )
                } else {
                    Icon(
                        imageVector = Icons.Default.Refresh,
                        contentDescription = null,
                        tint = colors.accentIndigo,
                        modifier = Modifier.size(14.dp)
                    )
                }
                Text(
                    text = "刷新".loc,
                    color = colors.accentIndigo,
                    fontSize = 12.5.sp,
                    fontWeight = FontWeight.SemiBold
                )
            }
        }
    }
}

@Composable
private fun SharePairSuccessContent(
    hostName: String,
    device: DelegatedPairDeviceSummary,
    isRevoking: Boolean,
    revokeError: String?,
    onDone: () -> Unit,
    onRequestRevoke: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val platformLabel = when (device.platform.lowercase()) {
        "pwa", "web" -> "Web PWA"
        "ios" -> "iOS"
        "ipados", "ipad" -> "iPadOS"
        "android" -> "Android"
        "macos", "darwin" -> "macOS"
        "watchos" -> "watchOS"
        else -> device.platform.ifBlank { "Unknown" }
    }
    val shortId = if (device.deviceId.length > 18) {
        "${device.deviceId.take(10)}...${device.deviceId.takeLast(4)}"
    } else {
        device.deviceId
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .padding(horizontal = 16.dp, vertical = 18.dp),
        horizontalAlignment = Alignment.CenterHorizontally
    ) {
        Spacer(modifier = Modifier.height(16.dp))
        Box(
            modifier = Modifier
                .size(74.dp)
                .clip(CircleShape)
                .background(colors.accentGreen.copy(alpha = 0.14f)),
            contentAlignment = Alignment.Center
        ) {
            Icon(
                imageVector = Icons.Default.CheckCircle,
                contentDescription = null,
                tint = colors.accentGreen,
                modifier = Modifier.size(44.dp)
            )
        }
        Spacer(modifier = Modifier.height(12.dp))
        Text(
            text = "新设备已配对成功".loc,
            color = colors.textPrimary,
            fontSize = 21.sp,
            fontWeight = FontWeight.Bold
        )
        Spacer(modifier = Modifier.height(6.dp))
        Text(
            text = "已安全接入「%s」，当前二维码已自动作废。".loc(hostName),
            color = colors.textSecondary,
            fontSize = 13.5.sp,
            textAlign = TextAlign.Center
        )

        Spacer(modifier = Modifier.height(20.dp))

        Column(
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(16.dp))
                .background(colors.surface)
                .border(0.75.dp, colors.border, RoundedCornerShape(16.dp))
        ) {
            DetailInfoRow("新设备名称".loc, device.deviceName.ifBlank { "新设备".loc }, colors.textPrimary, false)
            HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp, modifier = Modifier.padding(start = 16.dp))
            DetailInfoRow("客户端类型".loc, platformLabel, colors.textSecondary, false)
            HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp, modifier = Modifier.padding(start = 16.dp))
            DetailInfoRow("新设备 ID".loc, shortId, colors.textSecondary, true)
            HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp, modifier = Modifier.padding(start = 16.dp))
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp, vertical = 13.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Text("通信加密".loc, color = colors.textPrimary, fontSize = 14.sp)
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(5.dp)) {
                    Icon(
                        imageVector = if (device.e2eeReady) Icons.Default.Lock else Icons.Default.Wifi,
                        contentDescription = null,
                        tint = if (device.e2eeReady) colors.accentGreen else colors.textSecondary,
                        modifier = Modifier.size(14.dp)
                    )
                    Text(
                        text = if (device.e2eeReady) "E2EE 端到端加密已就绪".loc else "局域网直连".loc,
                        color = if (device.e2eeReady) colors.accentGreen else colors.textSecondary,
                        fontSize = 13.5.sp,
                        fontWeight = FontWeight.Medium
                    )
                }
            }
            HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp, modifier = Modifier.padding(start = 16.dp))
            DetailInfoRow("授权来源".loc, "本机 · 刚刚".loc, colors.textSecondary, false)
        }

        Spacer(modifier = Modifier.height(14.dp))
        Text(
            text = revokeError ?: "此次授权已写入电脑端审计日志，随时可在电脑终端执行 mgy devices 管理或吊销设备。".loc,
            color = if (revokeError != null) colors.accentRed else colors.textSecondary,
            fontSize = 12.sp,
            textAlign = TextAlign.Center,
            modifier = Modifier.padding(horizontal = 12.dp)
        )

        Spacer(modifier = Modifier.weight(1f))

        Button(
            onClick = onDone,
            colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo),
            shape = RoundedCornerShape(13.dp),
            modifier = Modifier
                .fillMaxWidth()
                .height(48.dp)
        ) {
            Text("完成".loc, fontSize = 16.sp, fontWeight = FontWeight.SemiBold)
        }
        Spacer(modifier = Modifier.height(10.dp))
        TextButton(
            onClick = onRequestRevoke,
            enabled = !isRevoking
        ) {
            if (isRevoking) {
                CircularProgressIndicator(
                    color = colors.accentRed,
                    strokeWidth = 1.5.dp,
                    modifier = Modifier.size(14.dp)
                )
                Spacer(modifier = Modifier.width(6.dp))
            } else {
                Icon(
                    imageVector = Icons.Default.RemoveModerator,
                    contentDescription = null,
                    tint = colors.accentRed,
                    modifier = Modifier.size(15.dp)
                )
                Spacer(modifier = Modifier.width(5.dp))
            }
            Text(
                text = "不是本人操作？立即撤销此设备".loc,
                color = colors.accentRed,
                fontSize = 14.sp,
                fontWeight = FontWeight.Medium
            )
        }
    }
}

@Composable
private fun DetailInfoRow(title: String, value: String, valueColor: Color, monospaced: Boolean) {
    val colors = AntigravityTheme.colors
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp, vertical = 13.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween
    ) {
        Text(title, color = colors.textPrimary, fontSize = 14.sp)
        Spacer(modifier = Modifier.width(12.dp))
        Text(
            text = value,
            color = valueColor,
            fontSize = if (monospaced) 12.5.sp else 14.sp,
            fontFamily = if (monospaced) FontFamily.Monospace else FontFamily.Default,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis
        )
    }
}

@Composable
private fun CenteredStatusView(
    icon: ImageVector?,
    iconTint: Color,
    showSpinner: Boolean,
    title: String,
    subtitle: String
) {
    val colors = AntigravityTheme.colors
    Column(
        modifier = Modifier
            .fillMaxSize()
            .padding(horizontal = 28.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center
    ) {
        if (showSpinner) {
            CircularProgressIndicator(color = iconTint, modifier = Modifier.size(34.dp))
        } else if (icon != null) {
            Icon(imageVector = icon, contentDescription = null, tint = iconTint, modifier = Modifier.size(40.dp))
        }
        Spacer(modifier = Modifier.height(14.dp))
        Text(title, color = colors.textPrimary, fontSize = 16.sp, fontWeight = FontWeight.SemiBold)
        Spacer(modifier = Modifier.height(6.dp))
        Text(subtitle, color = colors.textSecondary, fontSize = 13.5.sp, textAlign = TextAlign.Center)
    }
}

private fun buildDelegatedQrBitmap(text: String, size: Int = 512): Bitmap? = try {
    val matrix = QRCodeWriter().encode(
        text,
        BarcodeFormat.QR_CODE,
        size,
        size,
        mapOf(
            EncodeHintType.MARGIN to 0,
            EncodeHintType.ERROR_CORRECTION to ErrorCorrectionLevel.M
        )
    )
    val pixels = IntArray(size * size) { i ->
        if (matrix[i % size, i / size]) android.graphics.Color.BLACK else android.graphics.Color.WHITE
    }
    Bitmap.createBitmap(pixels, size, size, Bitmap.Config.ARGB_8888)
} catch (_: Exception) {
    null
}

internal fun shouldAllowBiometricAuthErrorPassthrough(errorCode: Int): Boolean =
    errorCode == BiometricPrompt.BIOMETRIC_ERROR_NO_DEVICE_CREDENTIAL

@Suppress("DEPRECATION")
private suspend fun verifyAndroidDeviceOwner(context: Context): Boolean {
    val km = context.getSystemService(Context.KEYGUARD_SERVICE) as? KeyguardManager
    if (km == null || !km.isDeviceSecure) {
        // Gracefully degrade when device lock screen is not configured (e.g. emulator).
        return true
    }
    if (Build.VERSION.SDK_INT < Build.VERSION_CODES.P) {
        return true
    }
    return suspendCancellableCoroutine { cont ->
        try {
            val cancelSignal = CancellationSignal()
            cont.invokeOnCancellation { cancelSignal.cancel() }

            val builder = BiometricPrompt.Builder(context)
                .setTitle("配对其他设备".loc)
                .setSubtitle("验证身份以生成一次性配对二维码".loc)

            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                builder.setAllowedAuthenticators(
                    BiometricManager.Authenticators.BIOMETRIC_WEAK or
                        BiometricManager.Authenticators.DEVICE_CREDENTIAL
                )
            } else {
                builder.setDeviceCredentialAllowed(true)
            }

            val prompt = builder.build()
            prompt.authenticate(
                cancelSignal,
                ContextCompat.getMainExecutor(context),
                object : BiometricPrompt.AuthenticationCallback() {
                    override fun onAuthenticationSucceeded(result: BiometricPrompt.AuthenticationResult?) {
                        if (cont.isActive) cont.resume(true)
                    }

                    override fun onAuthenticationError(errorCode: Int, errString: CharSequence?) {
                        if (!cont.isActive) return
                        // Fail closed whenever a lock screen credential is configured; only allow
                        // passthrough if Android reports no device credential exists at all.
                        cont.resume(shouldAllowBiometricAuthErrorPassthrough(errorCode))
                    }
                }
            )
        } catch (_: Exception) {
            if (cont.isActive) cont.resume(false)
        }
    }
}
