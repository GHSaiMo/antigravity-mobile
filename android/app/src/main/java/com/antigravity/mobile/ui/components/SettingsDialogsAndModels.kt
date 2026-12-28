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
import androidx.compose.ui.text.style.TextDirection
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
import com.antigravity.mobile.data.service.AppUpdateChannel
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


@Composable
internal fun LifecycleHooksSettingsDialog(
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
internal fun AppUpdateDialog(
    currentVersion: String,
    state: AppUpdateState,
    selectedChannel: AppUpdateChannel,
    onSelectChannel: (AppUpdateChannel) -> Unit,
    onCheckNow: () -> Unit,
    onDismiss: () -> Unit,
    onStartDownload: (AppReleaseInfo) -> Unit,
    onCancelDownload: () -> Unit,
    onOpenInstallPermission: () -> Unit,
    onTriggerInstall: () -> Unit,
    onOpenInBrowser: (String) -> Unit
) {
    val colors = AntigravityTheme.colors
    var showBetaOptInConfirm by remember { mutableStateOf(false) }
    val release = when (state) {
        is AppUpdateState.Available -> state.release
        is AppUpdateState.Downloading -> state.release
        is AppUpdateState.ReadyToInstall -> state.release
        is AppUpdateState.NeedsInstallPermission -> state.release
        is AppUpdateState.Error -> state.release
        else -> null
    }
    val isDownloading = state is AppUpdateState.Downloading
    val normalizedCurrentVersion = remember(currentVersion) {
        AppUpdateParser.normalizeVersion(currentVersion)
    }
    val isInstalledPreRelease = remember(currentVersion) {
        AppUpdateParser.isPreReleaseVersion(currentVersion)
    }

    val langPref by L10n.currentLangFlow.collectAsState()
    val currentLang = remember(langPref) { L10n.currentLang }
    val formattedNotes = remember(release?.releaseNotes, currentLang) {
        val rawNotes = release?.releaseNotes.orEmpty()
        if (rawNotes.isBlank()) {
            ""
        } else {
            AppUpdateParser.formatReleaseNotes(
                rawNotes,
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
    }

    AlertDialog(
        onDismissRequest = onDismiss,
        containerColor = colors.surface,
        title = {
            Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                val isRtlUpdateTitle = LocalLayoutDirection.current == LayoutDirection.Rtl
                if (release != null) {
                    Text(
                        text = if (isRtlUpdateTitle) "${"发现新版本".loc} \u2066v${release.versionName}\u2069" else "${"发现新版本".loc} v${release.versionName}",
                        color = colors.textPrimary,
                        fontWeight = FontWeight.Bold,
                        fontSize = 17.sp
                    )
                    CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
                        Text(
                            text = "v$normalizedCurrentVersion → v${release.versionName}",
                            color = colors.textSecondary,
                            fontSize = 12.5.sp,
                            fontFamily = FontFamily.Monospace
                        )
                    }
                } else {
                    Text(
                        text = "应用更新".loc,
                        color = colors.textPrimary,
                        fontWeight = FontWeight.Bold,
                        fontSize = 17.sp
                    )
                    CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
                        Text(
                            text = "v$normalizedCurrentVersion",
                            color = colors.textSecondary,
                            fontSize = 12.5.sp,
                            fontFamily = FontFamily.Monospace
                        )
                    }
                }
            }
        },
        text = {
            val isRtlStatus = LocalLayoutDirection.current == LayoutDirection.Rtl
            val hasStatusFooter = state is AppUpdateState.Downloading ||
                state is AppUpdateState.NeedsInstallPermission ||
                state is AppUpdateState.ReadyToInstall ||
                state is AppUpdateState.Error
            val notesScrollState = rememberScrollState()

            Column(
                modifier = Modifier.fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(10.dp))
                        .background(colors.surfaceVariant.copy(alpha = 0.55f))
                        .border(0.5.dp, colors.border.copy(alpha = 0.6f), RoundedCornerShape(10.dp))
                        .padding(horizontal = 12.dp, vertical = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        text = "更新通道".loc,
                        fontSize = 13.sp,
                        color = colors.textSecondary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false).padding(end = 8.dp)
                    )
                    Row(
                        modifier = Modifier
                            .alpha(if (isDownloading) 0.5f else 1f)
                            .clip(RoundedCornerShape(9.dp))
                            .background(colors.surface)
                            .border(0.5.dp, colors.border.copy(alpha = 0.7f), RoundedCornerShape(9.dp))
                            .padding(2.dp),
                        horizontalArrangement = Arrangement.spacedBy(2.dp)
                    ) {
                        listOf(
                            AppUpdateChannel.STABLE to "正式版".loc,
                            AppUpdateChannel.BETA to "Beta"
                        ).forEach { (ch, chLabel) ->
                            val isSelected = selectedChannel == ch
                            Box(
                                modifier = Modifier
                                    .clip(RoundedCornerShape(7.dp))
                                    .background(if (isSelected) colors.accentIndigo else Color.Transparent)
                                    .clickable(enabled = !isDownloading && !isSelected) {
                                        if (ch == AppUpdateChannel.BETA) {
                                            showBetaOptInConfirm = true
                                        } else {
                                            onSelectChannel(AppUpdateChannel.STABLE)
                                        }
                                    }
                                    .padding(horizontal = 10.dp, vertical = 4.dp)
                            ) {
                                Text(
                                    text = chLabel,
                                    fontSize = 12.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = if (isSelected) Color.White else colors.textSecondary,
                                    maxLines = 1,
                                    softWrap = false
                                )
                            }
                        }
                    }
                }

                when (state) {
                    is AppUpdateState.Checking -> {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            modifier = Modifier.padding(vertical = 4.dp)
                        ) {
                            CircularProgressIndicator(
                                modifier = Modifier.size(15.dp),
                                strokeWidth = 1.8.dp,
                                color = colors.accentIndigo
                            )
                            Text(
                                text = "正在检查更新...".loc,
                                color = colors.textSecondary,
                                fontSize = 13.sp
                            )
                        }
                    }
                    is AppUpdateState.Idle -> {
                        Text(
                            text = "已是最新版本".loc,
                            color = colors.textSecondary,
                            fontSize = 13.sp,
                            lineHeight = 19.sp
                        )
                    }
                    is AppUpdateState.UpToDate -> {
                        val upToDateMessage = when {
                            state.channel == AppUpdateChannel.BETA ->
                                "当前暂无更新的测试版，已保留在测试版通道，有新测试版发布时将自动提醒。".loc
                            isInstalledPreRelease ->
                                "已切回正式版通道。当前测试版无法直接降级，将在下个正式版发布时自动覆盖回正；如需立即回退请卸载重装。".loc
                            else ->
                                "已是最新版本".loc
                        }
                        Text(
                            text = upToDateMessage,
                            color = colors.textSecondary,
                            fontSize = 13.sp,
                            lineHeight = 19.sp,
                            style = LocalTextStyle.current.copy(
                                textDirection = TextDirection.Content
                            )
                        )
                    }
                    else -> Unit
                }

                if (release != null && formattedNotes.isNotBlank()) {
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .weight(1f, fill = false)
                            .heightIn(max = 260.dp)
                            .verticalScroll(notesScrollState)
                    ) {
                        Text(
                            text = formattedNotes,
                            color = colors.textSecondary,
                            fontSize = 13.sp,
                            lineHeight = 19.sp,
                            style = LocalTextStyle.current.copy(
                                textDirection = TextDirection.Content
                            )
                        )
                    }
                }

                if (hasStatusFooter) {
                    if (release != null && formattedNotes.isNotBlank()) {
                        HorizontalDivider(
                            color = colors.separator.copy(alpha = 0.5f),
                            thickness = 0.5.dp
                        )
                    }
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .verticalScroll(rememberScrollState()),
                        verticalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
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
                                    val metrics = "$dlMb$totalMb$speedSuffix"
                                    val renderedMetrics = if (isRtlStatus) "\u2066$metrics\u2069" else metrics
                                    "${"正在下载".loc} ($channelLabel) · $renderedMetrics"
                                }
                                Text(
                                    text = statusText,
                                    color = colors.textMuted,
                                    fontSize = 12.sp,
                                    lineHeight = 17.sp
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
                                val fallbackReleaseUrl = release?.releasePageUrl?.takeIf { it.isNotBlank() }
                                    ?: if (selectedChannel == AppUpdateChannel.BETA) {
                                        "https://github.com/${AppUpdateParser.REPO_SLUG}/releases/tag/${AppUpdateParser.BETA_RELEASE_TAG}"
                                    } else {
                                        "https://github.com/${AppUpdateParser.REPO_SLUG}/releases/latest"
                                    }
                                Text(
                                    text = "在浏览器打开 GitHub Releases ›".loc,
                                    color = colors.accentIndigo,
                                    fontSize = 12.5.sp,
                                    fontWeight = FontWeight.Medium,
                                    modifier = Modifier.clickable { onOpenInBrowser(fallbackReleaseUrl) }
                                )
                            }
                            else -> Unit
                        }
                    }
                }
            }
        },
        confirmButton = {
            when (state) {
                is AppUpdateState.Checking -> {
                    TextButton(onClick = onDismiss) {
                        Text(text = "关闭".loc, color = colors.accentIndigo)
                    }
                }
                is AppUpdateState.Idle,
                is AppUpdateState.UpToDate -> {
                    TextButton(onClick = onCheckNow) {
                        Text(
                            text = "检查更新".loc,
                            color = colors.accentIndigo,
                            fontWeight = FontWeight.SemiBold
                        )
                    }
                }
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
                is AppUpdateState.Error -> {
                    if (release != null) {
                        TextButton(onClick = { onStartDownload(release) }) {
                            Text(
                                text = "立即更新".loc,
                                color = colors.accentIndigo,
                                fontWeight = FontWeight.SemiBold
                            )
                        }
                    } else {
                        TextButton(onClick = onCheckNow) {
                            Text(
                                text = "重试".loc,
                                color = colors.accentIndigo,
                                fontWeight = FontWeight.SemiBold
                            )
                        }
                    }
                }
                is AppUpdateState.Available -> {
                    TextButton(onClick = { onStartDownload(state.release) }) {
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
                is AppUpdateState.Checking -> Unit
                is AppUpdateState.Idle,
                is AppUpdateState.UpToDate -> {
                    TextButton(onClick = onDismiss) {
                        Text(text = "关闭".loc, color = colors.textSecondary)
                    }
                }
                is AppUpdateState.Error -> {
                    TextButton(onClick = onDismiss) {
                        Text(text = if (release != null) "稍后".loc else "关闭".loc, color = colors.textSecondary)
                    }
                }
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

    if (showBetaOptInConfirm) {
        AlertDialog(
            onDismissRequest = { showBetaOptInConfirm = false },
            containerColor = colors.surface,
            title = {
                Text(
                    text = "切换至测试版通道".loc,
                    color = colors.textPrimary,
                    fontWeight = FontWeight.Bold,
                    fontSize = 16.sp
                )
            },
            text = {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(max = 320.dp)
                        .verticalScroll(rememberScrollState()),
                    verticalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    listOf(
                        "• 原地覆盖升级：与正式版同包名与官方签名，升级后保留现有配对与设置，无需重新绑定。".loc,
                        "• 无法直接降级：受 Android 系统限制，升级测试版后无法覆盖降级回更低版本的正式版；如需在正式版发布前退回旧版，必须卸载重装并重新扫码配对。".loc,
                        "• 自动回正并留轨：后续更高版本正式版发布时会自动覆盖升级，并保持在测试版通道以接收下一轮测试版（随时可切回正式版）。".loc,
                        "• 应急备用与网关配套：如需稳定版备用，可额外从 Google Play 安装正式版双开共存；升级测试版后建议在「宿主机更新」同步切换 Beta 网关。".loc
                    ).forEach { bullet ->
                        Text(
                            text = bullet,
                            color = colors.textSecondary,
                            fontSize = 13.sp,
                            lineHeight = 19.sp,
                            style = LocalTextStyle.current.copy(
                                textDirection = TextDirection.Content
                            )
                        )
                    }
                }
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        showBetaOptInConfirm = false
                        onSelectChannel(AppUpdateChannel.BETA)
                    }
                ) {
                    Text(
                        text = "确认切换".loc,
                        color = colors.accentIndigo,
                        fontWeight = FontWeight.SemiBold
                    )
                }
            },
            dismissButton = {
                TextButton(onClick = { showBetaOptInConfirm = false }) {
                    Text(text = "取消".loc, color = colors.textSecondary)
                }
            }
        )
    }
}


/**
 * 「常用模型」：设置页配置的两个常用模型，均可在全部可用模型与全部思考强度中任选。
 * 进入新会话首选常用模型 1，单击输入框上方模型胶囊在常用模型 1 与常用模型 2 间快速切换。
 */
@Composable
internal fun DefaultModelSection(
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
internal fun OrchestratorExecutorModelPickerRow(
    selectedId: String,
    options: List<ModelOption>,
    onSelect: (String) -> Unit
) {
    val colors = AntigravityTheme.colors
    val langPref by L10n.currentLangFlow.collectAsState()
    val localeTags = LocalConfiguration.current.locales.toLanguageTags()
    val currentLang = remember(langPref, localeTags) { L10n.currentLang }
    val autoLabel = "自动（默认）".loc
    val selectedName = if (selectedId.isBlank()) {
        autoLabel
    } else {
        options.firstOrNull { it.id == selectedId }?.let {
            ModelDefaults.formatPickerLabel(it.name, it.tag, currentLang)
        } ?: ModelDefaults.formatPickerLabel(ModelDefaults.displayName(selectedId, options), null, currentLang)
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
                    label = ModelDefaults.formatPickerLabel(opt.name, opt.tag, currentLang),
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
internal fun FavoriteModelPickerRow(
    label: String,
    subtitle: String? = null,
    selectedId: String,
    options: List<ModelOption>,
    onMenuOpened: (() -> Unit)? = null,
    onSelect: (String) -> Unit
) {
    val colors = AntigravityTheme.colors
    val langPref by L10n.currentLangFlow.collectAsState()
    val localeTags = LocalConfiguration.current.locales.toLanguageTags()
    val currentLang = remember(langPref, localeTags) { L10n.currentLang }
    val selectedName = options.firstOrNull { it.id == selectedId }?.let {
        ModelDefaults.formatPickerLabel(it.name, it.tag, currentLang)
    } ?: ModelDefaults.formatPickerLabel(ModelDefaults.displayName(selectedId, options), null, currentLang)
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
                label = ModelDefaults.formatPickerLabel(opt.name, opt.tag, currentLang),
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
internal fun ThemeModeSegmentedRow(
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


@Composable
internal fun OpenSourceLicensesDialog(onDismiss: () -> Unit) {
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

