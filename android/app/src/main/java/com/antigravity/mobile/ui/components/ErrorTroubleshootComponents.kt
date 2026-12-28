package com.antigravity.mobile.ui.components

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.ContentCopy
import androidx.compose.material.icons.filled.Error
import androidx.compose.material.icons.filled.ExpandLess
import androidx.compose.material.icons.filled.ExpandMore
import androidx.compose.material.icons.filled.RadioButtonUnchecked
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.service.DiagnosticHopResult
import com.antigravity.mobile.data.service.DiagnosticHopStatus
import com.antigravity.mobile.data.service.ErrorCategory
import com.antigravity.mobile.data.service.ErrorDiagnostics
import com.antigravity.mobile.data.service.ErrorSeverity
import com.antigravity.mobile.data.service.ErrorSuggestedAction
import com.antigravity.mobile.data.service.FriendlyErrorGuide
import com.antigravity.mobile.data.service.UpstreamLaunchCapability
import com.antigravity.mobile.data.service.UpstreamLaunchOutcome
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.loc
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/**
 * Full-screen diagnostic error view for empty conversation list or chat load failure.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ErrorDiagnosticStateView(
    rawError: String,
    headerOverride: String? = null,
    actionContext: String? = null,
    isTrajectoryError: Boolean = false,
    trajectoryErrorKind: String? = null,
    onRetry: (() -> Unit)? = null,
    onSmartProbe: (() -> Unit)? = null,
    onStartNewSession: (() -> Unit)? = null,
    onOpenSettings: (() -> Unit)? = null,
    onSwitchGateway: (() -> Unit)? = null,
    onRunLinkProbe: (suspend () -> List<DiagnosticHopResult>)? = null,
    onProbeUpstreamLaunch: (suspend () -> UpstreamLaunchCapability)? = null,
    onLaunchUpstream: (suspend (targetHint: String?, onStatusUpdate: (String) -> Unit) -> UpstreamLaunchOutcome)? = null,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val guide = remember(rawError, actionContext, isTrajectoryError, trajectoryErrorKind) {
        ErrorDiagnostics.diagnoseChatError(
            rawError = rawError,
            isTrajectoryError = isTrajectoryError,
            errorKind = trajectoryErrorKind,
            action = actionContext
        )
    }
    val accent = if (guide.severity == ErrorSeverity.CRITICAL) colors.accentRed else colors.accentOrange

    var showTechnical by remember(rawError) { mutableStateOf(false) }
    var copied by remember(rawError) { mutableStateOf(false) }
    var isProbing by remember(rawError) { mutableStateOf(false) }
    var probeHops by remember(rawError) { mutableStateOf<List<DiagnosticHopResult>>(emptyList()) }
    var launchCapOverride by remember(rawError) { mutableStateOf<Boolean?>(null) }
    var launchTargetOverride by remember(rawError) { mutableStateOf<String?>(null) }
    var isLaunchingUpstream by remember(rawError) { mutableStateOf(false) }
    var launchStatusText by remember(rawError) { mutableStateOf<String?>(null) }
    var launchFeedbackError by remember(rawError) { mutableStateOf<String?>(null) }
    var launchJob by remember(rawError) { mutableStateOf<Job?>(null) }

    val isLaunchableReason = guide.category == ErrorCategory.UPSTREAM_NOT_CONNECTED &&
        (guide.upstreamReason == null || guide.upstreamReason == "antigravity_not_running")
    val effectiveLaunchTarget = launchTargetOverride ?: guide.launchTarget
    val canOfferUpstreamLaunch = onLaunchUpstream != null &&
        isLaunchableReason &&
        (guide.canLaunchUpstream || launchCapOverride == true)

    LaunchedEffect(rawError, onProbeUpstreamLaunch) {
        if (isLaunchableReason && !guide.canLaunchUpstream && onProbeUpstreamLaunch != null) {
            val cap = onProbeUpstreamLaunch()
            if (cap.alreadyConnected) {
                onRetry?.invoke()
            } else {
                launchCapOverride = cap.canLaunch
                launchTargetOverride = cap.target
            }
        }
    }

    DisposableEffect(rawError) {
        onDispose {
            launchJob?.cancel()
            launchJob = null
        }
    }

    Column(
        modifier = modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 20.dp, vertical = 20.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center
    ) {
        Box(
            modifier = Modifier
                .size(54.dp)
                .clip(CircleShape)
                .background(accent.copy(alpha = 0.14f)),
            contentAlignment = Alignment.Center
        ) {
            Icon(
                imageVector = Icons.Default.Warning,
                contentDescription = "错误".loc,
                tint = accent,
                modifier = Modifier.size(28.dp)
            )
        }

        Spacer(modifier = Modifier.height(12.dp))

        Text(
            text = headerOverride ?: guide.title,
            color = colors.textPrimary,
            fontSize = 17.sp,
            fontWeight = FontWeight.SemiBold,
            textAlign = TextAlign.Center
        )

        if (headerOverride != null && headerOverride != guide.title) {
            Spacer(modifier = Modifier.height(4.dp))
            Text(
                text = guide.title,
                color = accent,
                fontSize = 14.sp,
                fontWeight = FontWeight.Medium,
                textAlign = TextAlign.Center
            )
        }

        Spacer(modifier = Modifier.height(6.dp))

        Text(
            text = guide.summary,
            color = colors.textSecondary,
            fontSize = 13.sp,
            lineHeight = 19.sp,
            textAlign = TextAlign.Center,
            modifier = Modifier.padding(horizontal = 8.dp)
        )

        if (guide.checks.isNotEmpty()) {
            Spacer(modifier = Modifier.height(14.dp))
            TroubleshootingChecklistCard(checks = guide.checks)
        }

        if (probeHops.isNotEmpty() || isProbing) {
            Spacer(modifier = Modifier.height(10.dp))
            DiagnosticProbeCard(hops = probeHops, isProbing = isProbing)
        }

        if (!launchFeedbackError.isNullOrBlank()) {
            Spacer(modifier = Modifier.height(10.dp))
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.accentOrange.copy(alpha = 0.12f))
                    .padding(horizontal = 12.dp, vertical = 10.dp),
                verticalAlignment = Alignment.Top,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.Warning,
                    contentDescription = null,
                    tint = colors.accentOrange,
                    modifier = Modifier.size(16.dp).padding(top = 2.dp)
                )
                Text(
                    text = launchFeedbackError.orEmpty(),
                    color = colors.textPrimary,
                    fontSize = 12.5.sp,
                    lineHeight = 18.sp
                )
            }
        }

        Spacer(modifier = Modifier.height(16.dp))

        val preferLaunchPrimary = canOfferUpstreamLaunch
        val preferOpenSettingsPrimary =
            !preferLaunchPrimary && guide.primaryAction == ErrorSuggestedAction.OPEN_SETTINGS && onOpenSettings != null
        val primaryRenderedSettings = preferOpenSettingsPrimary

        FlowRow(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(10.dp, Alignment.CenterHorizontally),
            verticalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            when {
                preferLaunchPrimary -> {
                    val launchLabel = when {
                        isLaunchingUpstream -> launchStatusText ?: "正在启动电脑端 Antigravity...".loc
                        effectiveLaunchTarget == "cli" -> "启动电脑端 Antigravity CLI".loc
                        else -> "启动电脑端 Antigravity".loc
                    }
                    Button(
                        enabled = !isLaunchingUpstream,
                        onClick = {
                            if (isLaunchingUpstream) return@Button
                            val launcher = onLaunchUpstream ?: return@Button
                            isLaunchingUpstream = true
                            launchFeedbackError = null
                            launchStatusText = null
                            launchJob?.cancel()
                            launchJob = scope.launch {
                                val outcome = launcher(effectiveLaunchTarget) { msg ->
                                    launchStatusText = msg
                                }
                                isLaunchingUpstream = false
                                launchStatusText = null
                                when (outcome) {
                                    is UpstreamLaunchOutcome.Connected -> onRetry?.invoke()
                                    is UpstreamLaunchOutcome.Failed -> launchFeedbackError = outcome.message
                                    is UpstreamLaunchOutcome.TimedOut -> launchFeedbackError = outcome.message
                                }
                            }
                        },
                        colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo),
                        shape = RoundedCornerShape(10.dp)
                    ) {
                        if (isLaunchingUpstream) {
                            CircularProgressIndicator(
                                modifier = Modifier.size(14.dp),
                                strokeWidth = 2.dp,
                                color = Color.White
                            )
                            Spacer(modifier = Modifier.width(8.dp))
                        }
                        Text(
                            text = launchLabel,
                            color = Color.White,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }
                preferOpenSettingsPrimary -> {
                    Button(
                        onClick = onOpenSettings!!,
                        colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo),
                        shape = RoundedCornerShape(10.dp)
                    ) {
                        Text(
                            text = "打开连接设置".loc,
                            color = Color.White,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }
                onSmartProbe != null -> {
                    Button(
                        onClick = onSmartProbe,
                        colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo),
                        shape = RoundedCornerShape(10.dp)
                    ) {
                        Text(
                            text = "智能重测端点".loc,
                            color = Color.White,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }
                guide.primaryAction == ErrorSuggestedAction.NEW_SESSION && onStartNewSession != null -> {
                    Button(
                        onClick = onStartNewSession,
                        colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo),
                        shape = RoundedCornerShape(10.dp)
                    ) {
                        Text(
                            text = "新建对话测试".loc,
                            color = Color.White,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }
                onRetry != null -> {
                    Button(
                        onClick = onRetry,
                        colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo),
                        shape = RoundedCornerShape(10.dp)
                    ) {
                        Text(
                            text = "重试".loc,
                            color = Color.White,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }
            }

            if (preferLaunchPrimary) {
                if (onRetry != null) {
                    OutlinedButton(
                        enabled = !isLaunchingUpstream,
                        onClick = onRetry,
                        shape = RoundedCornerShape(10.dp)
                    ) {
                        Text(
                            text = "重试".loc,
                            color = colors.textPrimary,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                } else if (onSmartProbe != null) {
                    OutlinedButton(
                        enabled = !isLaunchingUpstream,
                        onClick = onSmartProbe,
                        shape = RoundedCornerShape(10.dp)
                    ) {
                        Text(
                            text = "智能重测端点".loc,
                            color = colors.textPrimary,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }
            } else if (preferOpenSettingsPrimary && onSmartProbe != null) {
                OutlinedButton(
                    onClick = onSmartProbe,
                    shape = RoundedCornerShape(10.dp)
                ) {
                    Text(
                        text = "智能重测端点".loc,
                        color = colors.textPrimary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            } else if ((preferOpenSettingsPrimary || onSmartProbe != null || guide.primaryAction == ErrorSuggestedAction.NEW_SESSION) && onRetry != null) {
                OutlinedButton(
                    onClick = onRetry,
                    shape = RoundedCornerShape(10.dp)
                ) {
                    Text(
                        text = "重试".loc,
                        color = colors.textPrimary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            } else if (guide.primaryAction != ErrorSuggestedAction.NEW_SESSION &&
                onStartNewSession != null &&
                (guide.category == ErrorCategory.REQUEST_REJECTED ||
                    guide.category == ErrorCategory.CONTEXT_OVERFLOW ||
                    guide.category == ErrorCategory.NOT_FOUND ||
                    guide.category == ErrorCategory.UPSTREAM_STREAM_TIMEOUT)
            ) {
                OutlinedButton(
                    onClick = onStartNewSession,
                    shape = RoundedCornerShape(10.dp)
                ) {
                    Text(
                        text = "新建对话".loc,
                        color = colors.textPrimary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }
        }

        Spacer(modifier = Modifier.height(6.dp))

        FlowRow(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.CenterHorizontally),
            verticalArrangement = Arrangement.spacedBy(2.dp)
        ) {
            if (guide.showsLinkDiagnostics && onRunLinkProbe != null) {
                TextButton(
                    enabled = !isProbing,
                    onClick = {
                        scope.launch {
                            isProbing = true
                            probeHops = onRunLinkProbe()
                            isProbing = false
                        }
                    }
                ) {
                    Text(
                        text = if (isProbing) "检测中...".loc else "一键链路自检".loc,
                        color = colors.accentIndigo,
                        fontSize = 13.5.sp,
                        fontWeight = FontWeight.Medium,
                        maxLines = 1,
                        softWrap = false
                    )
                }
            }
            if (onSwitchGateway != null) {
                TextButton(onClick = onSwitchGateway) {
                    Text(
                        text = "切换其他主机".loc,
                        color = colors.accentIndigo,
                        fontSize = 13.5.sp,
                        fontWeight = FontWeight.Medium,
                        maxLines = 1,
                        softWrap = false
                    )
                }
            }
            if (onOpenSettings != null && !primaryRenderedSettings) {
                TextButton(onClick = onOpenSettings) {
                    Text(
                        text = "打开设置".loc,
                        color = colors.textSecondary,
                        fontSize = 13.5.sp,
                        maxLines = 1,
                        softWrap = false
                    )
                }
            }
        }

        Spacer(modifier = Modifier.height(8.dp))

        TechnicalDetailSection(
            detail = guide.technicalDetail,
            expanded = showTechnical,
            copied = copied,
            onToggle = { showTechnical = !showTechnical },
            onCopy = {
                copyTextToClipboard(context, ErrorDiagnostics.formatReport(guide, probeHops))
                copied = true
                scope.launch {
                    delay(1800L)
                    copied = false
                }
            }
        )
    }
}

/**
 * Compact 1-2 line inline error banner shown above the chat input bar when an error occurs mid-conversation.
 * Tapping opens [ErrorTroubleshootSheet].
 */
@Composable
fun ChatErrorBanner(
    rawError: String,
    onTapTroubleshoot: () -> Unit,
    onDismiss: () -> Unit,
    modifier: Modifier = Modifier,
    onRetry: (() -> Unit)? = null,
    isTrajectoryError: Boolean = false,
    trajectoryErrorKind: String? = null
) {
    val colors = AntigravityTheme.colors
    val guide = remember(rawError, isTrajectoryError, trajectoryErrorKind) {
        ErrorDiagnostics.diagnoseChatError(
            rawError = rawError,
            isTrajectoryError = isTrajectoryError,
            errorKind = trajectoryErrorKind
        )
    }
    val accent = if (guide.severity == ErrorSeverity.CRITICAL) colors.accentRed else colors.accentOrange
    val isActionable = guide.category != ErrorCategory.GENERIC || rawError.isNotBlank()

    Row(
        modifier = modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(10.dp))
            .background(colors.surface)
            .border(1.dp, accent.copy(alpha = 0.30f), RoundedCornerShape(10.dp))
            .clickable(onClick = onTapTroubleshoot)
            .padding(horizontal = 12.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        Icon(
            imageVector = Icons.Default.Warning,
            contentDescription = "错误".loc,
            tint = accent,
            modifier = Modifier.size(16.dp)
        )
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = if (guide.category == ErrorCategory.GENERIC) rawError else guide.title,
                color = colors.textPrimary,
                fontSize = 12.5.sp,
                fontWeight = FontWeight.SemiBold,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis
            )
            val hint = guide.checks.firstOrNull()
            if (guide.category != ErrorCategory.GENERIC && !hint.isNullOrBlank()) {
                Text(
                    text = hint,
                    color = colors.textSecondary,
                    fontSize = 11.5.sp,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }
        }
        if (onRetry != null) {
            Text(
                text = "重试".loc,
                color = colors.accentIndigo,
                fontSize = 12.sp,
                fontWeight = FontWeight.SemiBold,
                modifier = Modifier
                    .clip(RoundedCornerShape(6.dp))
                    .clickable(onClick = onRetry)
                    .padding(horizontal = 6.dp, vertical = 3.dp)
            )
        }
        if (isActionable) {
            Text(
                text = "排查 ›".loc,
                color = colors.accentIndigo,
                fontSize = 11.5.sp,
                fontWeight = FontWeight.SemiBold
            )
        }
        IconButton(
            onClick = onDismiss,
            modifier = Modifier.size(24.dp)
        ) {
            Icon(
                imageVector = Icons.Default.Close,
                contentDescription = "关闭".loc,
                tint = colors.textSecondary,
                modifier = Modifier.size(15.dp)
            )
        }
    }
}

/**
 * Bottom sheet showing full troubleshooting checks, 4-hop live link probe, recovery actions,
 * and collapsible technical details when the user taps [ChatErrorBanner].
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ErrorTroubleshootSheet(
    rawError: String,
    onDismiss: () -> Unit,
    onRetry: (() -> Unit)? = null,
    onStartNewSession: (() -> Unit)? = null,
    onRunLinkProbe: (suspend () -> List<DiagnosticHopResult>)? = null,
    onProbeUpstreamLaunch: (suspend () -> UpstreamLaunchCapability)? = null,
    onLaunchUpstream: (suspend (targetHint: String?, onStatusUpdate: (String) -> Unit) -> UpstreamLaunchOutcome)? = null,
    isTrajectoryError: Boolean = false,
    trajectoryErrorKind: String? = null
) {
    val colors = AntigravityTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val guide = remember(rawError, isTrajectoryError, trajectoryErrorKind) {
        ErrorDiagnostics.diagnoseChatError(
            rawError = rawError,
            isTrajectoryError = isTrajectoryError,
            errorKind = trajectoryErrorKind
        )
    }
    val accent = if (guide.severity == ErrorSeverity.CRITICAL) colors.accentRed else colors.accentOrange

    var showTechnical by remember(rawError) { mutableStateOf(false) }
    var copied by remember(rawError) { mutableStateOf(false) }
    var isProbing by remember(rawError) { mutableStateOf(false) }
    var probeHops by remember(rawError) { mutableStateOf<List<DiagnosticHopResult>>(emptyList()) }
    var launchCapOverride by remember(rawError) { mutableStateOf<Boolean?>(null) }
    var launchTargetOverride by remember(rawError) { mutableStateOf<String?>(null) }
    var isLaunchingUpstream by remember(rawError) { mutableStateOf(false) }
    var launchStatusText by remember(rawError) { mutableStateOf<String?>(null) }
    var launchFeedbackError by remember(rawError) { mutableStateOf<String?>(null) }
    var launchJob by remember(rawError) { mutableStateOf<Job?>(null) }

    val isLaunchableReason = guide.category == ErrorCategory.UPSTREAM_NOT_CONNECTED &&
        (guide.upstreamReason == null || guide.upstreamReason == "antigravity_not_running")
    val effectiveLaunchTarget = launchTargetOverride ?: guide.launchTarget
    val canOfferUpstreamLaunch = onLaunchUpstream != null &&
        isLaunchableReason &&
        (guide.canLaunchUpstream || launchCapOverride == true)

    LaunchedEffect(rawError, onProbeUpstreamLaunch) {
        if (isLaunchableReason && !guide.canLaunchUpstream && onProbeUpstreamLaunch != null) {
            val cap = onProbeUpstreamLaunch()
            if (cap.alreadyConnected) {
                onDismiss()
                onRetry?.invoke()
            } else {
                launchCapOverride = cap.canLaunch
                launchTargetOverride = cap.target
            }
        }
    }

    DisposableEffect(rawError) {
        onDispose {
            launchJob?.cancel()
            launchJob = null
        }
    }

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        containerColor = colors.surface,
        contentColor = colors.textPrimary
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 18.dp)
                .padding(bottom = 28.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp)
        ) {
            Row(
                verticalAlignment = Alignment.Top,
                horizontalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                Box(
                    modifier = Modifier
                        .size(38.dp)
                        .clip(CircleShape)
                        .background(accent.copy(alpha = 0.14f)),
                    contentAlignment = Alignment.Center
                ) {
                    Icon(
                        imageVector = Icons.Default.Warning,
                        contentDescription = "错误".loc,
                        tint = accent,
                        modifier = Modifier.size(20.dp)
                    )
                }
                Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    Text(
                        text = guide.title,
                        color = colors.textPrimary,
                        fontSize = 16.sp,
                        fontWeight = FontWeight.SemiBold
                    )
                    Text(
                        text = guide.summary,
                        color = colors.textSecondary,
                        fontSize = 13.sp,
                        lineHeight = 18.sp
                    )
                }
            }

            if (guide.checks.isNotEmpty()) {
                TroubleshootingChecklistCard(checks = guide.checks)
            }

            if (probeHops.isNotEmpty() || isProbing) {
                DiagnosticProbeCard(hops = probeHops, isProbing = isProbing)
            }

            if (!launchFeedbackError.isNullOrBlank()) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(12.dp))
                        .background(colors.accentOrange.copy(alpha = 0.12f))
                        .padding(horizontal = 12.dp, vertical = 10.dp),
                    verticalAlignment = Alignment.Top,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Icon(
                        imageVector = Icons.Default.Warning,
                        contentDescription = null,
                        tint = colors.accentOrange,
                        modifier = Modifier.size(16.dp).padding(top = 2.dp)
                    )
                    Text(
                        text = launchFeedbackError.orEmpty(),
                        color = colors.textPrimary,
                        fontSize = 12.5.sp,
                        lineHeight = 18.sp
                    )
                }
            }

            if (canOfferUpstreamLaunch) {
                val launchLabel = when {
                    isLaunchingUpstream -> launchStatusText ?: "正在启动电脑端 Antigravity...".loc
                    effectiveLaunchTarget == "cli" -> "启动电脑端 Antigravity CLI".loc
                    else -> "启动电脑端 Antigravity".loc
                }
                Button(
                    enabled = !isLaunchingUpstream,
                    onClick = {
                        if (isLaunchingUpstream) return@Button
                        val launcher = onLaunchUpstream ?: return@Button
                        isLaunchingUpstream = true
                        launchFeedbackError = null
                        launchStatusText = null
                        launchJob?.cancel()
                        launchJob = scope.launch {
                            val outcome = launcher(effectiveLaunchTarget) { msg ->
                                launchStatusText = msg
                            }
                            isLaunchingUpstream = false
                            launchStatusText = null
                            when (outcome) {
                                is UpstreamLaunchOutcome.Connected -> {
                                    onDismiss()
                                    onRetry?.invoke()
                                }
                                is UpstreamLaunchOutcome.Failed -> launchFeedbackError = outcome.message
                                is UpstreamLaunchOutcome.TimedOut -> launchFeedbackError = outcome.message
                            }
                        }
                    },
                    modifier = Modifier.fillMaxWidth(),
                    colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo),
                    shape = RoundedCornerShape(10.dp)
                ) {
                    if (isLaunchingUpstream) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(14.dp),
                            strokeWidth = 2.dp,
                            color = Color.White
                        )
                        Spacer(modifier = Modifier.width(8.dp))
                    }
                    Text(launchLabel, color = Color.White, maxLines = 1, overflow = TextOverflow.Ellipsis)
                }

                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(IntrinsicSize.Min),
                    horizontalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    if (onRetry != null) {
                        OutlinedButton(
                            enabled = !isLaunchingUpstream,
                            onClick = {
                                onDismiss()
                                onRetry()
                            },
                            modifier = Modifier
                                .weight(1f)
                                .fillMaxHeight(),
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 10.dp),
                            shape = RoundedCornerShape(10.dp)
                        ) {
                            Text(
                                text = "重试".loc,
                                color = colors.textPrimary,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    }
                    if (guide.showsLinkDiagnostics && onRunLinkProbe != null) {
                        OutlinedButton(
                            enabled = !isProbing && !isLaunchingUpstream,
                            onClick = {
                                scope.launch {
                                    isProbing = true
                                    probeHops = onRunLinkProbe()
                                    isProbing = false
                                }
                            },
                            modifier = Modifier
                                .weight(1f)
                                .fillMaxHeight(),
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 10.dp),
                            shape = RoundedCornerShape(10.dp)
                        ) {
                            Text(
                                text = if (isProbing) "检测中...".loc else "链路自检".loc,
                                color = colors.accentIndigo,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    }
                }
            } else {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(IntrinsicSize.Min),
                    horizontalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    if (guide.primaryAction == ErrorSuggestedAction.NEW_SESSION && onStartNewSession != null) {
                        Button(
                            onClick = {
                                onDismiss()
                                onStartNewSession()
                            },
                            modifier = Modifier
                                .weight(1f)
                                .fillMaxHeight(),
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 10.dp),
                            colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo),
                            shape = RoundedCornerShape(10.dp)
                        ) {
                            Text(
                                text = "新建对话测试".loc,
                                color = Color.White,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    } else if (onRetry != null) {
                        Button(
                            onClick = {
                                onDismiss()
                                onRetry()
                            },
                            modifier = Modifier
                                .weight(1f)
                                .fillMaxHeight(),
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 10.dp),
                            colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo),
                            shape = RoundedCornerShape(10.dp)
                        ) {
                            Text(
                                text = "重试".loc,
                                color = Color.White,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    }

                    if (guide.showsLinkDiagnostics && onRunLinkProbe != null) {
                        OutlinedButton(
                            enabled = !isProbing,
                            onClick = {
                                scope.launch {
                                    isProbing = true
                                    probeHops = onRunLinkProbe()
                                    isProbing = false
                                }
                            },
                            modifier = Modifier
                                .weight(1f)
                                .fillMaxHeight(),
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 10.dp),
                            shape = RoundedCornerShape(10.dp)
                        ) {
                            Text(
                                text = if (isProbing) "检测中...".loc else "链路自检".loc,
                                color = colors.accentIndigo,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    } else if (guide.primaryAction != ErrorSuggestedAction.NEW_SESSION &&
                        onStartNewSession != null &&
                        (guide.category == ErrorCategory.REQUEST_REJECTED ||
                            guide.category == ErrorCategory.CONTEXT_OVERFLOW ||
                            guide.category == ErrorCategory.UPSTREAM_STREAM_TIMEOUT)
                    ) {
                        OutlinedButton(
                            onClick = {
                                onDismiss()
                                onStartNewSession()
                            },
                            modifier = Modifier
                                .weight(1f)
                                .fillMaxHeight(),
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 10.dp),
                            shape = RoundedCornerShape(10.dp)
                        ) {
                            Text(
                                text = "新建对话".loc,
                                color = colors.textPrimary,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    }
                }
            }

            TechnicalDetailSection(
                detail = guide.technicalDetail,
                expanded = showTechnical,
                copied = copied,
                onToggle = { showTechnical = !showTechnical },
                onCopy = {
                    copyTextToClipboard(context, ErrorDiagnostics.formatReport(guide, probeHops))
                    copied = true
                    scope.launch {
                        delay(1800L)
                        copied = false
                    }
                }
            )
        }
    }
}

/**
 * Guided in-chat error bubble card for known upstream error kinds (400 / 429 / auth / 503 / network).
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun GuidedBubbleErrorCard(
    guide: FriendlyErrorGuide,
    badgeText: String,
    rawContent: String,
    onStartNewSessionClick: (() -> Unit)? = null,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val accent = if (guide.severity == ErrorSeverity.CRITICAL) colors.accentRed else colors.accentOrange

    var showRaw by remember(rawContent) { mutableStateOf(false) }
    var copied by remember(rawContent) { mutableStateOf(false) }

    Box(
        modifier = modifier
            .fillMaxWidth()
            .padding(vertical = 4.dp),
        contentAlignment = Alignment.CenterStart
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth(0.95f)
                .clip(RoundedCornerShape(14.dp))
                .background(accent.copy(alpha = if (colors.isDark) 0.12f else 0.08f))
                .border(1.dp, accent.copy(alpha = 0.28f), RoundedCornerShape(14.dp))
                .padding(13.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            Row(
                verticalAlignment = Alignment.Top,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Box(
                    modifier = Modifier
                        .size(28.dp)
                        .clip(CircleShape)
                        .background(accent.copy(alpha = 0.18f)),
                    contentAlignment = Alignment.Center
                ) {
                    Icon(
                        imageVector = Icons.Default.Warning,
                        contentDescription = "错误".loc,
                        tint = accent,
                        modifier = Modifier.size(15.dp)
                    )
                }
                Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(3.dp)) {
                    Box(
                        modifier = Modifier
                            .clip(RoundedCornerShape(6.dp))
                            .background(accent.copy(alpha = 0.18f))
                            .padding(horizontal = 6.dp, vertical = 2.dp)
                    ) {
                        Text(
                            text = com.antigravity.mobile.ui.util.L10n.uppercaseUi(badgeText),
                            color = accent,
                            fontSize = 10.sp,
                            fontWeight = FontWeight.Bold,
                            fontFamily = FontFamily.Monospace
                        )
                    }
                    Text(
                        text = guide.title,
                        color = accent,
                        fontSize = 14.sp,
                        fontWeight = FontWeight.Bold
                    )
                    Text(
                        text = guide.summary,
                        color = colors.textSecondary,
                        fontSize = 12.sp,
                        lineHeight = 17.sp
                    )
                }
            }

            if (guide.checks.isNotEmpty()) {
                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    guide.checks.forEachIndexed { idx, check ->
                        Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                            Text(
                                text = "${idx + 1}.",
                                color = accent,
                                fontSize = 12.sp,
                                fontWeight = FontWeight.SemiBold
                            )
                            Text(
                                text = check,
                                color = colors.textPrimary.copy(alpha = 0.9f),
                                fontSize = 12.5.sp,
                                lineHeight = 18.sp
                            )
                        }
                    }
                }
            }

            FlowRow(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(10.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                if (guide.primaryAction == ErrorSuggestedAction.NEW_SESSION && onStartNewSessionClick != null) {
                    Button(
                        onClick = onStartNewSessionClick,
                        colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo),
                        contentPadding = PaddingValues(horizontal = 12.dp, vertical = 6.dp),
                        shape = RoundedCornerShape(8.dp),
                        modifier = Modifier
                            .align(Alignment.CenterVertically)
                            .heightIn(min = 32.dp)
                    ) {
                        Text(
                            text = "开启新会话".loc,
                            color = Color.White,
                            fontSize = 12.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }

                Row(
                    modifier = Modifier
                        .align(Alignment.CenterVertically)
                        .clip(RoundedCornerShape(6.dp))
                        .clickable { showRaw = !showRaw }
                        .padding(horizontal = 4.dp, vertical = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(3.dp)
                ) {
                    Text(
                        text = if (showRaw) "收起原始报错".loc else "查看原始报错".loc,
                        color = colors.textSecondary,
                        fontSize = 11.5.sp,
                        fontWeight = FontWeight.Medium,
                        maxLines = 1,
                        softWrap = false
                    )
                    Icon(
                        imageVector = if (showRaw) Icons.Default.ExpandLess else Icons.Default.ExpandMore,
                        contentDescription = null,
                        tint = colors.textSecondary,
                        modifier = Modifier.size(15.dp)
                    )
                }

                Row(
                    modifier = Modifier
                        .align(Alignment.CenterVertically)
                        .clip(RoundedCornerShape(6.dp))
                        .clickable {
                            copyTextToClipboard(context, rawContent)
                            copied = true
                            scope.launch {
                                delay(1500L)
                                copied = false
                            }
                        }
                        .padding(horizontal = 4.dp, vertical = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(3.dp)
                ) {
                    Icon(
                        imageVector = if (copied) Icons.Default.Check else Icons.Default.ContentCopy,
                        contentDescription = "复制".loc,
                        tint = if (copied) colors.accentGreen else colors.textSecondary,
                        modifier = Modifier.size(13.dp)
                    )
                    Text(
                        text = if (copied) "已复制".loc else "复制".loc,
                        color = if (copied) colors.accentGreen else colors.textSecondary,
                        fontSize = 11.5.sp,
                        maxLines = 1,
                        softWrap = false
                    )
                }
            }

            AnimatedVisibility(visible = showRaw && rawContent.isNotBlank()) {
                SelectionContainer {
                    Text(
                        text = rawContent,
                        color = colors.textSecondary,
                        fontSize = 11.5.sp,
                        fontFamily = FontFamily.Monospace,
                        lineHeight = 16.sp,
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(8.dp))
                            .background(colors.surfaceVariant)
                            .padding(8.dp)
                    )
                }
            }
        }
    }
}

@Composable
private fun TroubleshootingChecklistCard(checks: List<String>) {
    val colors = AntigravityTheme.colors
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(12.dp))
            .background(colors.surfaceVariant.copy(alpha = 0.65f))
            .padding(13.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        Text(
            text = "建议排查步骤".loc,
            color = colors.textSecondary,
            fontSize = 12.sp,
            fontWeight = FontWeight.SemiBold
        )
        checks.forEachIndexed { idx, step ->
            Row(
                verticalAlignment = Alignment.Top,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Box(
                    modifier = Modifier
                        .size(19.dp)
                        .clip(CircleShape)
                        .background(colors.accentIndigo.copy(alpha = 0.14f)),
                    contentAlignment = Alignment.Center
                ) {
                    Text(
                        text = "${idx + 1}",
                        color = colors.accentIndigo,
                        fontSize = 11.sp,
                        fontWeight = FontWeight.Bold
                    )
                }
                Text(
                    text = step,
                    color = colors.textPrimary.copy(alpha = 0.92f),
                    fontSize = 13.sp,
                    lineHeight = 19.sp,
                    modifier = Modifier.weight(1f)
                )
            }
        }
    }
}

@Composable
internal fun DiagnosticProbeCard(
    hops: List<DiagnosticHopResult>,
    isProbing: Boolean
) {
    val colors = AntigravityTheme.colors
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(12.dp))
            .background(colors.surfaceVariant.copy(alpha = 0.65f))
            .padding(12.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            Text(
                text = "链路自检结果".loc,
                color = colors.textSecondary,
                fontSize = 12.sp,
                fontWeight = FontWeight.SemiBold
            )
            if (isProbing) {
                CircularProgressIndicator(
                    modifier = Modifier.size(13.dp),
                    strokeWidth = 2.dp,
                    color = colors.accentIndigo
                )
            }
        }
        hops.forEach { hop ->
            Row(
                verticalAlignment = Alignment.Top,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                val (icon, tint) = when (hop.status) {
                    DiagnosticHopStatus.OK -> Icons.Default.CheckCircle to colors.accentGreen
                    DiagnosticHopStatus.WARNING -> Icons.Default.Warning to colors.accentOrange
                    DiagnosticHopStatus.FAILED -> Icons.Default.Error to colors.accentRed
                    DiagnosticHopStatus.RUNNING, DiagnosticHopStatus.PENDING -> Icons.Default.RadioButtonUnchecked to colors.textMuted
                }
                Icon(
                    imageVector = icon,
                    contentDescription = null,
                    tint = tint,
                    modifier = Modifier
                        .padding(top = 2.dp)
                        .size(15.dp)
                )
                Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Text(
                            text = hop.title,
                            color = colors.textPrimary,
                            fontSize = 12.5.sp,
                            fontWeight = FontWeight.SemiBold
                        )
                        hop.latencyMs?.let { ms ->
                            Text(
                                text = "${ms}ms",
                                color = colors.textSecondary,
                                fontSize = 11.sp,
                                fontFamily = FontFamily.Monospace
                            )
                        }
                    }
                    Text(
                        text = hop.detail,
                        color = colors.textSecondary,
                        fontSize = 12.sp,
                        lineHeight = 16.sp
                    )
                }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun TechnicalDetailSection(
    detail: String,
    expanded: Boolean,
    copied: Boolean,
    onToggle: () -> Unit,
    onCopy: () -> Unit
) {
    val colors = AntigravityTheme.colors
    Column(
        modifier = Modifier.fillMaxWidth(),
        verticalArrangement = Arrangement.spacedBy(6.dp)
    ) {
        FlowRow(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalArrangement = Arrangement.spacedBy(4.dp)
        ) {
            Row(
                modifier = Modifier
                    .align(Alignment.CenterVertically)
                    .clip(RoundedCornerShape(6.dp))
                    .clickable(onClick = onToggle)
                    .padding(horizontal = 4.dp, vertical = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(3.dp)
            ) {
                Text(
                    text = if (expanded) "收起技术详情".loc else "查看技术详情".loc,
                    color = colors.textSecondary,
                    fontSize = 12.sp,
                    fontWeight = FontWeight.Medium,
                    maxLines = 1,
                    softWrap = false
                )
                Icon(
                    imageVector = if (expanded) Icons.Default.ExpandLess else Icons.Default.ExpandMore,
                    contentDescription = null,
                    tint = colors.textSecondary,
                    modifier = Modifier.size(16.dp)
                )
            }

            Row(
                modifier = Modifier
                    .align(Alignment.CenterVertically)
                    .clip(RoundedCornerShape(6.dp))
                    .clickable(onClick = onCopy)
                    .padding(horizontal = 6.dp, vertical = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                Icon(
                    imageVector = if (copied) Icons.Default.Check else Icons.Default.ContentCopy,
                    contentDescription = "复制".loc,
                    tint = if (copied) colors.accentGreen else colors.accentIndigo,
                    modifier = Modifier.size(14.dp)
                )
                Text(
                    text = if (copied) "已复制诊断信息".loc else "复制诊断信息".loc,
                    color = if (copied) colors.accentGreen else colors.accentIndigo,
                    fontSize = 12.sp,
                    fontWeight = FontWeight.Medium,
                    maxLines = 1,
                    softWrap = false
                )
            }
        }

        AnimatedVisibility(visible = expanded && detail.isNotBlank()) {
            SelectionContainer {
                Text(
                    text = detail,
                    color = colors.textSecondary,
                    fontSize = 11.5.sp,
                    fontFamily = FontFamily.Monospace,
                    lineHeight = 16.sp,
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(10.dp))
                        .background(colors.surfaceVariant)
                        .padding(10.dp)
                )
            }
        }
    }
}

private fun copyTextToClipboard(context: Context, text: String) {
    val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager ?: return
    cm.setPrimaryClip(ClipData.newPlainText("Multigravity Diagnostic", text))
}
