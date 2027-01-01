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


@Composable
internal fun MainSettingsContent(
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
    onOpenFontSize: () -> Unit,
    onOpenHomeList: () -> Unit,
    onOpenHomeBottomBar: () -> Unit = {},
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
    fun checkSystemNotificationGranted(): Boolean =
        com.antigravity.mobile.data.service.PushPermissionSyncPolicy.isSystemNotificationsEnabled(localContext)
    var isNotificationPermissionGranted by remember { mutableStateOf(checkSystemNotificationGranted()) }
    var canPostPromotedNotifications by remember {
        mutableStateOf(LiveUpdateSupport.canPostPromotedNotifications(localContext))
    }
    DisposableEffect(lifecycleOwner, localContext) {
        val observer = LifecycleEventObserver { _, event ->
            if (event == Lifecycle.Event.ON_RESUME) {
                isNotificationPermissionGranted = checkSystemNotificationGranted()
                canPostPromotedNotifications = LiveUpdateSupport.canPostPromotedNotifications(localContext)
                com.antigravity.mobile.data.service.FcmTokenManager.syncPermissionStateIfChanged(
                    context = localContext,
                    prefs = prefs,
                    apiClient = ApiClient.defaultInstance
                )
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
            prefs.setUserLanServerUrl(null)
            lanAddress = ""
            initialLanAddress = ""
            Toast.makeText(localContext, "已清除局域网地址".loc, Toast.LENGTH_SHORT).show()
        } else {
            val normalized = PreferencesManager.normalizeUrl(clean) ?: clean
            prefs.setUserLanServerUrl(normalized)
            lanAddress = normalized
            initialLanAddress = normalized.trim().trimEnd('/')
            Toast.makeText(localContext, "已保存局域网地址".loc, Toast.LENGTH_SHORT).show()
        }
        keyboardController?.hide()
        focusManager.clearFocus()
        connectionManager.invalidatePreferredEndpointForCurrentNetwork()
        coroutineScope.launch {
            connectionManager.probeEndpoints(prefs, forceLanProbe = true, ignoreRememberedPreference = true)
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
            connectionManager.invalidatePreferredEndpointForCurrentNetwork()
            coroutineScope.launch {
                connectionManager.probeEndpoints(prefs, forceLanProbe = true, ignoreRememberedPreference = true)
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
        connectionManager.invalidatePreferredEndpointForCurrentNetwork()
        coroutineScope.launch {
            connectionManager.probeEndpoints(prefs, forceLanProbe = true, ignoreRememberedPreference = true)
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
        connectionManager.invalidatePreferredEndpointForCurrentNetwork()
        coroutineScope.launch {
            connectionManager.probeEndpoints(prefs, forceLanProbe = true, ignoreRememberedPreference = true)
        }
    }

    DisposableEffect(Unit) {
        onDispose {
            // Guard against cross-host contamination: only flush edits if the active gateway profile
            // did not change (e.g. via unpair or notification switch) and the user actually modified the field.
            if (!prefs.isPaired() || prefs.isDemoMode || openedProfileId != gwStore?.activeProfileId) {
                return@onDispose
            }
            var didEditEndpoint = false
            val cleanCustom = customAddress.trim().trimEnd('/')
            if (cleanCustom != initialCustomAddress && cleanCustom != (prefs.customServerUrl ?: "")) {
                if (cleanCustom.isBlank()) {
                    prefs.customServerUrl = null
                } else {
                    prefs.customServerUrl = PreferencesManager.normalizeUrl(cleanCustom) ?: cleanCustom
                }
                didEditEndpoint = true
            }
            val cleanLan = lanAddress.trim().trimEnd('/')
            if (cleanLan != initialLanAddress && cleanLan != (prefs.lanServerUrl ?: "")) {
                if (cleanLan.isBlank()) {
                    prefs.setUserLanServerUrl(null)
                } else {
                    prefs.setUserLanServerUrl(PreferencesManager.normalizeUrl(cleanLan) ?: cleanLan)
                }
                didEditEndpoint = true
            }
            if (didEditEndpoint) {
                connectionManager.invalidatePreferredEndpointForCurrentNetwork()
                com.antigravity.mobile.MultigravityApplication.appScope.launch {
                    try {
                        connectionManager.probeEndpoints(prefs, forceLanProbe = true, ignoreRememberedPreference = true)
                    } catch (_: Exception) {}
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
    val mainScrollState = rememberScrollState()
    val searchScrollScope = rememberCoroutineScope()

    LaunchedEffect(Unit) {
        connectionManager.probeEndpoints(prefs)
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(mainScrollState)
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
                    add(SearchTarget("字号缩放".loc, "font size text scale zoom slider preview 90 95 100 105 110 115 120 125 130 150 175 字号 字体 缩放 滑块 预览 大小") { onOpenFontSize() })
                    add(SearchTarget("图标主题".loc, "icon theme indigo monochrome black white color home appearance 图标 主题 纯黑白 配色 外观 首页") {
                        searchScrollScope.launch { mainScrollState.animateScrollTo((mainScrollState.maxValue * 3) / 4) }
                    })
                    add(SearchTarget("消息气泡".loc, "message bubble color style indigo gray blue iceblue sage teal warm appearance 消息 气泡 配色 颜色 经典靛蓝 柔和灰 沉稳蓝 雾蓝灰 松雾绿 深松石 暖沙纸 外观") {
                        searchScrollScope.launch { mainScrollState.animateScrollTo((mainScrollState.maxValue * 3) / 4) }
                    })
                    add(SearchTarget("首页界面".loc, "home interface home list title quota group workspace folder status filter git branch pace cursor host 首页 界面 列表 标题 配额 分组 工作区 状态 筛选 分支 标签 配额条 匀速 刻度 主机名") { onOpenHomeList() })
                    add(SearchTarget("首页底栏".loc, "home bottom bar slot preset search new chat plugin custom shortcut 首页 底栏 槽位 预设 搜索 新对话 插件 快捷") { onOpenHomeBottomBar() })
                    add(SearchTarget("对话界面".loc, "chat interface task assist overview hub top bar badge floating pill bottom bar tool details context meter launchpad model picker quota window 对话 界面 任务辅助 顶栏徽标 悬浮胶囊 概览 浮层 底部任务栏 工具 详情 上下文 胶囊 启动台 模型 余量 窗口") { onOpenChatInterface() })
                    add(SearchTarget("输入与交互".loc, "input interaction floating composer glass attachment popover voice call voice name dictation queue merge confirm stop 输入 交互 悬浮输入框 气泡 附件 语音 通话 音色 听写 队列 合并 停止 二次确认") { onOpenInputInteraction() })
                    add(SearchTarget("语音输入（听写）".loc, "voice dictation mic microphone hold to talk always mic tap lock 语音 输入 听写 麦克风 按住长条 常驻麦克风 说话") { onOpenInputInteraction() })
                    add(SearchTarget("Agent 权限模式".loc, "permission permission chip sandbox turbo auto strict review 权限 权限胶囊 沙箱 审批 全自动") { onOpenAgentPermissions() })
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
                    val searchConfig = LocalConfiguration.current
                    if (com.antigravity.mobile.ui.screen.TabletSplitLayoutConfig.shouldShowSplitLayoutSetting(
                            screenWidthDp = searchConfig.screenWidthDp,
                            screenHeightDp = searchConfig.screenHeightDp,
                            currentlyEnabled = prefs.tabletSplitLayoutEnabled
                        )
                    ) {
                        add(SearchTarget("大屏双栏布局".loc, "tablet split layout sidebar 大屏 双栏 布局 平板 侧边栏") {
                            searchScrollScope.launch { mainScrollState.animateScrollTo((mainScrollState.maxValue * 3) / 4) }
                        })
                    }
                    if (com.antigravity.mobile.ui.screen.TabletSplitLayoutConfig.shouldShowDesktopWorkbenchSetting(
                            screenWidthDp = searchConfig.screenWidthDp,
                            screenHeightDp = searchConfig.screenHeightDp,
                            isPaired = isPaired,
                            isDemoMode = isDemoMode,
                            currentlyEnabled = prefs.tabletDesktopWorkbenchEnabled
                        )
                    ) {
                        add(SearchTarget("桌面工作台视图".loc, "desktop workbench tablet webview 桌面 工作台 视图 平板") {
                            searchScrollScope.launch { mainScrollState.animateScrollTo((mainScrollState.maxValue * 3) / 4) }
                        })
                    }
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
                                contentDescription = "已配对".loc,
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
                                    contentDescription = "已配对".loc,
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
                    val autoCompactOn = aiAssistStatus.prefs.isAutoCompactActive
                    val rehydrateOn = aiAssistStatus.prefs.postCompactRehydrateEnabled
                    val enabledCount = listOf(nextOn, autoCompactOn, rehydrateOn).count { it }
                    when {
                        enabledCount >= 2 -> enabledCountLabel(enabledCount)
                        autoCompactOn -> "自动压缩".loc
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
        SettingsMainSystemSections(
            prefs = prefs,
            currentThemeMode = currentThemeMode,
            alertPrefs = alertPrefs,
            desktopUpdateStatus = desktopUpdateStatus,
            gatewayUpdateStatus = gatewayUpdateStatus,
            isNotificationPermissionGranted = isNotificationPermissionGranted,
            canPostPromotedNotifications = canPostPromotedNotifications,
            enablePushNotifications = enablePushNotifications,
            enableLiveActivities = enableLiveActivities,
            isPaired = isPaired,
            isDemoMode = isDemoMode,
            hasMultipleGateways = hasMultipleGateways,
            onThemeModeChange = onThemeModeChange,
            onOpenFontSize = onOpenFontSize,
            onOpenHomeList = onOpenHomeList,
            onOpenHomeBottomBar = onOpenHomeBottomBar,
            onOpenChatInterface = onOpenChatInterface,
            onOpenInputInteraction = onOpenInputInteraction,
            onOpenFilesAndStorage = onOpenFilesAndStorage,
            onOpenLiveActivities = onOpenLiveActivities,
            onOpenNotificationAlerts = onOpenNotificationAlerts,
            onOpenNotificationSounds = onOpenNotificationSounds,
            onOpenTipsGuide = onOpenTipsGuide,
            onOpenHostUpdates = onOpenHostUpdates,
            onOpenLicenses = onOpenLicenses,
            onPromptClearCache = onPromptClearCache,
        )
        Spacer(modifier = Modifier.height(24.dp))
    }
}

