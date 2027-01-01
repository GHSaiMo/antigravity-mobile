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
import com.antigravity.mobile.data.service.HomeIconTheme
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.data.service.VoiceDictationMode
import com.antigravity.mobile.data.service.homeBottomCenterFlow
import com.antigravity.mobile.data.service.homeBottomLeftFlow
import com.antigravity.mobile.data.service.homeBottomRightFlow
import com.antigravity.mobile.data.service.homeBottomSummaryText
import com.antigravity.mobile.data.service.homeIconTheme
import com.antigravity.mobile.data.service.homeIconThemeFlow
import com.antigravity.mobile.data.service.voiceDictationModeFlow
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
internal fun ColumnScope.SettingsMainSystemSections(
    prefs: PreferencesManager,
    currentThemeMode: String,
    alertPrefs: ApiClient.AlertPreferencesPayload,
    desktopUpdateStatus: com.antigravity.mobile.data.model.DesktopUpdateStatus?,
    gatewayUpdateStatus: com.antigravity.mobile.data.model.GatewaySelfUpdateStatus?,
    isNotificationPermissionGranted: Boolean,
    canPostPromotedNotifications: Boolean,
    enablePushNotifications: Boolean,
    enableLiveActivities: Boolean,
    isPaired: Boolean,
    isDemoMode: Boolean,
    hasMultipleGateways: Boolean,
    onThemeModeChange: (String) -> Unit,
    onOpenFontSize: () -> Unit,
    onOpenHomeList: () -> Unit,
    onOpenHomeBottomBar: () -> Unit = {},
    onOpenChatInterface: () -> Unit,
    onOpenInputInteraction: () -> Unit,
    onOpenFilesAndStorage: () -> Unit,
    onOpenLiveActivities: () -> Unit,
    onOpenNotificationAlerts: () -> Unit,
    onOpenNotificationSounds: () -> Unit,
    onOpenTipsGuide: () -> Unit,
    onOpenHostUpdates: () -> Unit,
    onOpenLicenses: () -> Unit,
    onPromptClearCache: () -> Unit,
) {
    val colors = AntigravityTheme.colors
    val localContext = LocalContext.current
    val coroutineScope = rememberCoroutineScope()
    val haptic = rememberHaptic()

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
                val liveSystemPrompt = com.antigravity.mobile.data.service.PushPermissionSyncPolicy
                    .resolveLiveActivitySystemSettingsPrompt(
                        isDemoMode = isDemoMode,
                        sdkInt = Build.VERSION.SDK_INT,
                        systemNotificationsEnabled = isNotificationPermissionGranted,
                        liveActivitiesEnabled = enableLiveActivities,
                        canPostPromoted = canPostPromotedNotifications
                    )
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                ) {
                    Text(
                        text = when {
                            !enableLiveActivities -> "已关闭".loc
                            liveSystemPrompt != com.antigravity.mobile.data.service.PushPermissionSyncPolicy.LiveActivitySettingsPrompt.NONE -> "前往系统设置开启".loc
                            else -> "已开启".loc
                        },
                        color = if (enableLiveActivities && liveSystemPrompt != com.antigravity.mobile.data.service.PushPermissionSyncPolicy.LiveActivitySettingsPrompt.NONE) {
                            colors.accentIndigo
                        } else {
                            colors.textSecondary
                        },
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
            val completeSystemTitle by prefs.notificationCompleteSystemSoundTitleFlow.collectAsState()
            val actionSystemTitle by prefs.notificationActionSystemSoundTitleFlow.collectAsState()
            val errorSystemTitle by prefs.notificationErrorSystemSoundTitleFlow.collectAsState()
            val soundSummary = remember(
                completeSound,
                actionSound,
                errorSound,
                completeSystemTitle,
                actionSystemTitle,
                errorSystemTitle,
                L10n.currentLang
            ) {
                val completeName = NotificationSoundOption.displayName(
                    AlertSoundCategory.COMPLETE,
                    completeSound,
                    completeSystemTitle
                )
                val actionName = NotificationSoundOption.displayName(
                    AlertSoundCategory.ACTION,
                    actionSound,
                    actionSystemTitle
                )
                val errorName = NotificationSoundOption.displayName(
                    AlertSoundCategory.ERROR,
                    errorSound,
                    errorSystemTitle
                )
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
    val userBubbleStyle by prefs.userBubbleStyleFlow.collectAsState()
    val selectedBubbleStyle = remember(userBubbleStyle) {
        com.antigravity.mobile.ui.theme.UserBubbleStyle.fromId(userBubbleStyle)
    }
    val showAlwaysContextMeter by prefs.showAlwaysContextMeterFlow.collectAsState()
    val newChatLaunchpadEnabled by prefs.newChatLaunchpadEnabledFlow.collectAsState()
    val weeklyPaceCursor by prefs.weeklyPaceCursorFlow.collectAsState()
    val pickerQuotaEnabled by prefs.modelPickerQuotaEnabledFlow.collectAsState()
    val pickerQuotaWeekly by com.antigravity.mobile.data.service.ModelPickerQuotaCache.weekly.collectAsState()
    val groupConversationsByWorkspace by prefs.groupConversationsByWorkspaceFlow.collectAsState()
    val showHomeStatusFilterBar by prefs.showHomeStatusFilterBarFlow.collectAsState()
    val showConversationBranchBadge by prefs.showConversationBranchBadgeFlow.collectAsState()
    val cardIconWorkspaceFilterEnabled by prefs.cardIconWorkspaceFilterEnabledFlow.collectAsState()
    val showActiveHostAsHomeTitle by prefs.showActiveHostAsHomeTitleFlow.collectAsState()
    val taskAssistMode by prefs.taskAssistModeFlow.collectAsState()
    val useGlassAttachmentPopover by prefs.useGlassAttachmentPopoverFlow.collectAsState()
    val useFloatingComposer by prefs.useFloatingComposerFlow.collectAsState()
    val enableVoiceModePref by prefs.enableVoiceModeFlow.collectAsState()
    val voiceDictationModePref by prefs.voiceDictationModeFlow.collectAsState()
    val managedQueueMergeEnabled by prefs.managedQueueMergeEnabledFlow.collectAsState()
    val messageDeliveryStrategy by prefs.messageDeliveryStrategyFlow.collectAsState()
    val confirmBeforeStop by prefs.confirmBeforeStopFlow.collectAsState()
    val currentFontScale by prefs.fontSizeScaleFlow.collectAsState()
    val homeIconTheme by prefs.homeIconThemeFlow.collectAsState()
    val homeBottomLeft by prefs.homeBottomLeftFlow.collectAsState()
    val homeBottomCenter by prefs.homeBottomCenterFlow.collectAsState()
    val homeBottomRight by prefs.homeBottomRightFlow.collectAsState()
    val tabletSplitLayoutEnabled by prefs.tabletSplitLayoutEnabledFlow.collectAsState()
    val tabletDesktopWorkbenchEnabled by prefs.tabletDesktopWorkbenchEnabledFlow.collectAsState()
    val settingsIsDemoMode by prefs.isDemoModeFlow.collectAsState()
    val settingsConfig = LocalConfiguration.current
    val showTabletSplitLayoutToggle = com.antigravity.mobile.ui.screen.TabletSplitLayoutConfig.shouldShowSplitLayoutSetting(
        screenWidthDp = settingsConfig.screenWidthDp,
        screenHeightDp = settingsConfig.screenHeightDp,
        currentlyEnabled = tabletSplitLayoutEnabled
    )
    val showTabletDesktopWorkbenchToggle = com.antigravity.mobile.ui.screen.TabletSplitLayoutConfig.shouldShowDesktopWorkbenchSetting(
        screenWidthDp = settingsConfig.screenWidthDp,
        screenHeightDp = settingsConfig.screenHeightDp,
        isPaired = prefs.isPaired(),
        isDemoMode = settingsIsDemoMode,
        currentlyEnabled = tabletDesktopWorkbenchEnabled
    )

    val homeListSummary = remember(
        groupConversationsByWorkspace,
        showHomeStatusFilterBar,
        showConversationBranchBadge,
        cardIconWorkspaceFilterEnabled,
        weeklyPaceCursor,
        showActiveHostAsHomeTitle,
        currentLang
    ) {
        val isDefault = !groupConversationsByWorkspace &&
            !showHomeStatusFilterBar &&
            !showConversationBranchBadge &&
            cardIconWorkspaceFilterEnabled &&
            weeklyPaceCursor &&
            !showActiveHostAsHomeTitle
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
        enableVoiceModePref,
        voiceDictationModePref,
        managedQueueMergeEnabled,
        messageDeliveryStrategy,
        confirmBeforeStop,
        currentLang
    ) {
        val isImmediate = messageDeliveryStrategy == "immediate"
        val anyCustomized = useFloatingComposer ||
            useGlassAttachmentPopover ||
            enableVoiceModePref ||
            voiceDictationModePref != VoiceDictationMode.OFF ||
            (!isImmediate && managedQueueMergeEnabled) ||
            confirmBeforeStop
        if (anyCustomized) "自定义".loc else "默认".loc
    }

    val fontSizeSummary = remember(currentFontScale, currentLang) {
        localizedFontSizeSummary(currentFontScale)
    }
    val homeBottomSummary = remember(homeBottomLeft, homeBottomCenter, homeBottomRight, currentLang) {
        prefs.homeBottomSummaryText()
    }

    // MARK: - 5a. 外观与样式
    SettingsSection(
        title = "外观与样式".loc,
        footer = "调整深浅色主题、首页图标、消息气泡配色与全局文字字号缩放。".loc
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
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp, vertical = 10.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Text(
                    text = "图标主题".loc,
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
                    listOf(
                        HomeIconTheme.INDIGO to "Indigo",
                        HomeIconTheme.MONOCHROME to "纯黑白".loc
                    ).forEach { (theme, label) ->
                        val selected = homeIconTheme == theme
                        Box(
                            modifier = Modifier
                                .clip(RoundedCornerShape(7.dp))
                                .background(if (selected) colors.surface else Color.Transparent)
                                .clickable {
                                    if (!selected) {
                                        haptic.light()
                                        prefs.homeIconTheme = theme
                                    }
                                }
                                .padding(horizontal = 10.dp, vertical = 5.dp),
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
            HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
            UserBubbleStylePickerRow(
                selected = selectedBubbleStyle,
                isDark = colors.isDark,
                onSelect = { style ->
                    haptic.light()
                    prefs.userBubbleStyle = style.id
                }
            )
            HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clickable { onOpenFontSize() }
                    .padding(horizontal = 16.dp, vertical = 14.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Text(
                    text = "字号缩放".loc,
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
                        text = fontSizeSummary,
                        color = colors.textSecondary,
                        fontSize = 14.sp,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                    Icon(
                        imageVector = Icons.AutoMirrored.Filled.NavigateNext,
                        contentDescription = null,
                        tint = colors.textMuted,
                        modifier = Modifier.size(18.dp)
                    )
                }
            }
        }
    }

    // MARK: - 5b. 界面与布局
    SettingsSection(
        title = "界面与布局".loc,
        footer = "分别自定义首页列表展示、首页底栏布局、对话界面样式与输入交互体验。".loc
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
                    .clickable { onOpenHomeBottomBar() }
                    .padding(horizontal = 16.dp, vertical = 14.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Text(
                    text = "首页底栏".loc,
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
                        text = homeBottomSummary,
                        color = colors.textSecondary,
                        fontSize = 14.sp,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.widthIn(max = 175.dp)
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
            if (showTabletDesktopWorkbenchToggle) {
                HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                CompactSubpageToggleRow(
                    title = "桌面工作台视图".loc,
                    subtitle = "平板接键鼠时使用电脑版完整工作台，复用 App 原生加速、加密通道与推送，可随时切回原生界面。".loc,
                    checked = tabletDesktopWorkbenchEnabled,
                    enabled = true,
                    onCheckedChange = {
                        haptic.light()
                        prefs.tabletDesktopWorkbenchEnabled = it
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
        footer = "管理附件预览/下载/上传体积限额与本地滚动缓存策略。".loc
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
    val appUpdateChannel by AppUpdateInstaller.channel.collectAsState()
    val updateHaptic = rememberHaptic()
    var showAppUpdateDialog by remember { mutableStateOf(false) }

    if (AppUpdateInstaller.isSupported) {
        LaunchedEffect(Unit) {
            withContext(Dispatchers.IO) {
                AppUpdateInstaller.ensureChannelLoaded(localContext)
            }
        }
    }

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
                        showAppUpdateDialog = true
                        when (val current = appUpdateState) {
                            is AppUpdateState.Checking,
                            is AppUpdateState.Available,
                            is AppUpdateState.Downloading,
                            is AppUpdateState.ReadyToInstall,
                            is AppUpdateState.NeedsInstallPermission -> Unit
                            is AppUpdateState.Error -> {
                                if (current.release == null) {
                                    AppUpdateInstaller.checkNow(localContext, silent = false)
                                }
                            }
                            else -> {
                                AppUpdateInstaller.checkNow(localContext, silent = false)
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
                                if (appUpdateChannel == AppUpdateChannel.BETA) {
                                    Text(
                                        text = "Beta",
                                        color = colors.accentIndigo,
                                        fontSize = 11.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        maxLines = 1,
                                        softWrap = false,
                                        modifier = Modifier
                                            .clip(RoundedCornerShape(999.dp))
                                            .background(colors.accentIndigo.copy(alpha = 0.12f))
                                            .padding(horizontal = 6.dp, vertical = 1.5.dp)
                                    )
                                }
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
            selectedChannel = appUpdateChannel,
            onSelectChannel = { targetChannel ->
                AppUpdateInstaller.setUpdateChannel(
                    context = localContext,
                    target = targetChannel,
                    checkImmediately = true
                )
            },
            onCheckNow = {
                AppUpdateInstaller.checkNow(
                    context = localContext,
                    silent = false,
                    forceRestart = true
                )
            },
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

}
