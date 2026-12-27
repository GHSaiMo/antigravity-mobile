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
import com.antigravity.mobile.ui.theme.UserBubbleStyle
import com.antigravity.mobile.ui.theme.modelProviderAccent
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.VoiceCallManager
import com.antigravity.mobile.ui.util.VoiceSpeakerAudioMode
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
internal fun HomeListSubpageContent(
    prefs: PreferencesManager,
    onOpenQuickNewChatTarget: () -> Unit = {}
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val conversationGroupBy by prefs.conversationGroupByFlow.collectAsState()
    val sortProjectFoldersByRecentActivity by prefs.sortProjectFoldersByRecentActivityFlow.collectAsState()
    val showHomeStatusFilterBar by prefs.showHomeStatusFilterBarFlow.collectAsState()
    val showConversationBranchBadge by prefs.showConversationBranchBadgeFlow.collectAsState()
    val cardIconWorkspaceFilterEnabled by prefs.cardIconWorkspaceFilterEnabledFlow.collectAsState()
    val weeklyPaceCursor by prefs.weeklyPaceCursorFlow.collectAsState()
    val showActiveHostAsHomeTitle by prefs.showActiveHostAsHomeTitleFlow.collectAsState()
    val showFloatingQuickNewChatButton by prefs.showFloatingQuickNewChatButtonFlow.collectAsState()
    val quickNewChatTargetVersion by prefs.quickNewChatTargetVersionFlow.collectAsState()
    val cachedProjects = remember(quickNewChatTargetVersion) {
        prefs.cachedProjectsJson?.let { raw ->
            runCatching {
                com.antigravity.mobile.data.service.JsonConfig.instance.decodeFromString<List<com.antigravity.mobile.data.model.ProjectItem>>(raw)
            }.getOrNull()
        }.orEmpty()
    }
    val quickNewTargetSummary = remember(quickNewChatTargetVersion, cachedProjects) {
        prefs.quickNewChatTargetSummary(cachedProjects)
    }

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
                CompactSubpageToggleRow(
                    title = "首页大标题显示当前主机名".loc,
                    subtitle = "开启后，首页顶部大标题将直接显示当前主机名称；关闭则显示 Multigravity。".loc,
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
            footer = "在首页点击搜索框左侧按钮，也可快速开关「列表分组」「状态筛选」「分支标签」「项目聚合」或查看「已归档」。".loc
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                var groupByMenuExpanded by remember { mutableStateOf(false) }
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable {
                            haptic.light()
                            groupByMenuExpanded = true
                        }
                        .padding(horizontal = 16.dp, vertical = 12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp)
                ) {
                    Column(
                        modifier = Modifier.weight(1f),
                        verticalArrangement = Arrangement.spacedBy(2.dp)
                    ) {
                        Text(
                            text = "列表分组".loc,
                            color = colors.textPrimary,
                            fontSize = 15.sp,
                            fontWeight = FontWeight.Medium
                        )
                        Text(
                            text = "按项目、Repo、环境或状态折叠分组，支持顶部工具胶囊与左侧快速抽屉".loc,
                            color = colors.textSecondary,
                            fontSize = 12.5.sp,
                            lineHeight = 16.5.sp
                        )
                    }
                    Box {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.dp),
                            modifier = Modifier
                                .clip(RoundedCornerShape(8.dp))
                                .background(colors.textPrimary.copy(alpha = if (colors.isDark) 0.08f else 0.05f))
                                .padding(horizontal = 9.dp, vertical = 5.dp)
                        ) {
                            Text(
                                text = conversationGroupBy.displayName,
                                color = if (conversationGroupBy == com.antigravity.mobile.data.service.ConversationGroupBy.NONE) {
                                    colors.textSecondary
                                } else {
                                    colors.accentIndigo
                                },
                                fontSize = 13.sp,
                                fontWeight = FontWeight.SemiBold,
                                maxLines = 1
                            )
                            Icon(
                                imageVector = Icons.Default.KeyboardArrowDown,
                                contentDescription = null,
                                tint = colors.textSecondary,
                                modifier = Modifier.size(15.dp)
                            )
                        }
                        DropdownMenu(
                            expanded = groupByMenuExpanded,
                            onDismissRequest = { groupByMenuExpanded = false },
                            containerColor = colors.surface
                        ) {
                            com.antigravity.mobile.data.service.ConversationGroupBy.entries.forEach { mode ->
                                val selected = conversationGroupBy == mode
                                DropdownMenuItem(
                                    text = {
                                        Text(
                                            text = mode.displayName,
                                            color = if (selected) colors.accentIndigo else colors.textPrimary,
                                            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                                            fontSize = 14.sp
                                        )
                                    },
                                    leadingIcon = {
                                        Icon(
                                            imageVector = if (selected) Icons.Default.Check else groupByIcon(mode),
                                            contentDescription = null,
                                            tint = if (selected) colors.accentIndigo else colors.textSecondary,
                                            modifier = Modifier.size(17.dp)
                                        )
                                    },
                                    onClick = {
                                        haptic.light()
                                        groupByMenuExpanded = false
                                        prefs.conversationGroupBy = mode
                                    }
                                )
                            }
                        }
                    }
                }
                if (conversationGroupBy == com.antigravity.mobile.data.service.ConversationGroupBy.PROJECT) {
                    HorizontalDivider(
                        color = colors.separator.copy(alpha = 0.35f),
                        thickness = 0.5.dp,
                        modifier = Modifier.padding(start = 16.dp)
                    )
                    CompactSubpageToggleRow(
                        title = "项目按最近活动排序".loc,
                        subtitle = "按项目分组且选择「最近活动」排序时，允许解除项目顺序锁定并按最近活动动态排序".loc,
                        checked = sortProjectFoldersByRecentActivity,
                        enabled = true,
                        onCheckedChange = {
                            haptic.light()
                            prefs.sortProjectFoldersByRecentActivity = it
                        }
                    )
                }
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
                HorizontalDivider(
                    color = colors.separator.copy(alpha = 0.35f),
                    thickness = 0.5.dp,
                    modifier = Modifier.padding(start = 16.dp)
                )
                CompactSubpageToggleRow(
                    title = "项目聚合".loc,
                    subtitle = "开启后轻点卡片左下角项目图标可一键聚合筛选该项目的所有会话；关闭可避免打开对话时误触".loc,
                    checked = cardIconWorkspaceFilterEnabled,
                    enabled = true,
                    onCheckedChange = {
                        haptic.light()
                        prefs.cardIconWorkspaceFilterEnabled = it
                    }
                )
            }
        }

        SettingsSection(
            title = "快捷新建会话".loc,
            footer = "开启后将在首页右侧偏下拇指区显示悬浮「+」按钮：轻点直达默认目标，原地按住滑选其他工作区，直接拖动可自由调整高度与左右吸边并自动记住。".loc
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                CompactSubpageToggleRow(
                    title = "悬浮快捷新建按钮".loc,
                    subtitle = "单手直达新建，支持自由拖动调整位置并吸边记住".loc,
                    checked = showFloatingQuickNewChatButton,
                    enabled = true,
                    onCheckedChange = {
                        haptic.light()
                        prefs.showFloatingQuickNewChatButton = it
                    }
                )
                if (showFloatingQuickNewChatButton) {
                    HorizontalDivider(
                        color = colors.separator.copy(alpha = 0.35f),
                        thickness = 0.5.dp,
                        modifier = Modifier.padding(start = 16.dp)
                    )
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable {
                                haptic.light()
                                onOpenQuickNewChatTarget()
                            }
                            .padding(horizontal = 16.dp, vertical = 13.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Text(
                            text = "默认新建目标".loc,
                            color = colors.textPrimary,
                            fontSize = 15.sp,
                            fontWeight = FontWeight.Medium,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f)
                        )
                        Text(
                            text = quickNewTargetSummary,
                            color = colors.textSecondary,
                            fontSize = 13.5.sp,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.widthIn(max = 180.dp)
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

        Spacer(modifier = Modifier.height(16.dp))
    }
}

@Composable
internal fun QuickNewChatTargetSubpageContent(prefs: PreferencesManager) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val scope = rememberCoroutineScope()
    val targetMode by prefs.quickNewChatTargetModeFlow.collectAsState()
    val targetVersion by prefs.quickNewChatTargetVersionFlow.collectAsState()
    var projects by remember {
        val cached = prefs.cachedProjectsJson?.let { raw ->
            runCatching {
                com.antigravity.mobile.data.service.JsonConfig.instance.decodeFromString<List<com.antigravity.mobile.data.model.ProjectItem>>(raw)
            }.getOrNull()
        }.orEmpty()
        mutableStateOf(cached)
    }
    var isLoading by remember { mutableStateOf(false) }

    fun refreshProjects() {
        if (isLoading) return
        scope.launch {
            isLoading = true
            try {
                val res = ApiClient.defaultInstance?.fetchProjects()
                val fetched = res?.getOrNull()
                if (!fetched.isNullOrEmpty()) {
                    projects = fetched
                    runCatching {
                        prefs.cachedProjectsJson = com.antigravity.mobile.data.service.JsonConfig.instance.encodeToString(
                            kotlinx.serialization.builtins.ListSerializer(com.antigravity.mobile.data.model.ProjectItem.serializer()),
                            fetched
                        )
                    }
                }
            } finally {
                isLoading = false
            }
        }
    }

    LaunchedEffect(Unit) {
        refreshProjects()
    }

    val workspaceProjects = remember(projects) {
        projects.filter { !it.isPureChat && !it.isCloud && !it.archived }
    }
    val resolvedWorkspaceId = remember(targetMode, targetVersion, workspaceProjects) {
        prefs.selectedQuickNewChatWorkspace(workspaceProjects)?.id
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
            title = "快捷新建方式".loc,
            footer = "未手动指定工作区时，默认跟随你最近一次新建会话所用的工作区；首次使用自动回退至首个可用工作区。".loc
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                val modes = listOf(
                    Triple(
                        com.antigravity.mobile.data.service.QuickNewChatTargetMode.LAST_USED,
                        "记住上次使用的工作区".loc to "自动跟随你最近一次新建会话所用的工作区".loc,
                        Icons.Default.History to colors.accentBlue
                    ),
                    Triple(
                        com.antigravity.mobile.data.service.QuickNewChatTargetMode.PURE_CHAT,
                        "纯对话".loc to "跳过工作区，直接发起无项目关联的自由对话".loc,
                        Icons.Default.Forum to colors.accentIndigo
                    ),
                    Triple(
                        com.antigravity.mobile.data.service.QuickNewChatTargetMode.PICKER,
                        "每次弹出工作区列表".loc to "轻点时直接打开完整工作区选择页".loc,
                        Icons.Default.GridView to colors.textSecondary
                    )
                )
                modes.forEachIndexed { idx, (mode, copy, visual) ->
                    val isSelected = targetMode == mode
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable {
                                haptic.light()
                                prefs.quickNewChatTargetMode = mode
                            }
                            .padding(horizontal = 16.dp, vertical = 12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(12.dp)
                    ) {
                        Icon(
                            imageVector = visual.first,
                            contentDescription = null,
                            tint = if (isSelected) visual.second else colors.textSecondary,
                            modifier = Modifier.size(19.dp)
                        )
                        Column(
                            modifier = Modifier.weight(1f),
                            verticalArrangement = Arrangement.spacedBy(2.dp)
                        ) {
                            Text(
                                text = copy.first,
                                color = colors.textPrimary,
                                fontSize = 15.sp,
                                fontWeight = FontWeight.Medium
                            )
                            Text(
                                text = copy.second,
                                color = colors.textSecondary,
                                fontSize = 12.5.sp,
                                lineHeight = 16.5.sp
                            )
                        }
                        if (isSelected) {
                            Icon(
                                imageVector = Icons.Default.Check,
                                contentDescription = null,
                                tint = colors.accentIndigo,
                                modifier = Modifier.size(18.dp)
                            )
                        }
                    }
                    if (idx < modes.lastIndex) {
                        HorizontalDivider(
                            color = colors.separator.copy(alpha = 0.35f),
                            thickness = 0.5.dp,
                            modifier = Modifier.padding(start = 46.dp)
                        )
                    }
                }
            }
        }

        SettingsSection(
            title = "指定默认工作区".loc,
            footer = "轻点任意工作区即锁定为默认目标；之后在首页轻点悬浮「+」会直接进入该工作区新开会话。".loc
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
                        text = if (isLoading) "正在拉取工作区列表...".loc else "%d 个工作区".loc(workspaceProjects.size),
                        color = colors.textSecondary,
                        fontSize = 12.5.sp
                    )
                    TextButton(
                        onClick = {
                            haptic.light()
                            refreshProjects()
                        },
                        enabled = !isLoading,
                        contentPadding = PaddingValues(horizontal = 8.dp, vertical = 2.dp)
                    ) {
                        Text(
                            text = "刷新".loc,
                            color = colors.accentIndigo,
                            fontSize = 13.sp,
                            fontWeight = FontWeight.Medium
                        )
                    }
                }
                HorizontalDivider(
                    color = colors.separator.copy(alpha = 0.35f),
                    thickness = 0.5.dp
                )
                if (workspaceProjects.isEmpty()) {
                    Text(
                        text = if (isLoading) "正在拉取工作区列表...".loc else "暂未获取到工作区，可先返回首页刷新后再试".loc,
                        color = colors.textSecondary,
                        fontSize = 13.5.sp,
                        modifier = Modifier.padding(horizontal = 16.dp, vertical = 14.dp)
                    )
                } else {
                    workspaceProjects.forEachIndexed { idx, project ->
                        val isSelected = targetMode == com.antigravity.mobile.data.service.QuickNewChatTargetMode.WORKSPACE &&
                            resolvedWorkspaceId == project.id
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable {
                                    haptic.light()
                                    prefs.selectQuickNewChatDefaultWorkspace(project)
                                }
                                .padding(horizontal = 16.dp, vertical = 11.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(12.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Default.Folder,
                                contentDescription = null,
                                tint = if (isSelected) colors.accentIndigo else colors.textSecondary,
                                modifier = Modifier.size(18.dp)
                            )
                            Column(
                                modifier = Modifier.weight(1f),
                                verticalArrangement = Arrangement.spacedBy(2.dp)
                            ) {
                                Text(
                                    text = project.displayName,
                                    color = colors.textPrimary,
                                    fontSize = 14.5.sp,
                                    fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Medium,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                                if (project.path.isNotBlank()) {
                                    Text(
                                        text = project.path,
                                        color = colors.textSecondary,
                                        fontSize = 12.sp,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                            }
                            if (isSelected) {
                                Icon(
                                    imageVector = Icons.Default.Check,
                                    contentDescription = null,
                                    tint = colors.accentIndigo,
                                    modifier = Modifier.size(18.dp)
                                )
                            }
                        }
                        if (idx < workspaceProjects.lastIndex) {
                            HorizontalDivider(
                                color = colors.separator.copy(alpha = 0.35f),
                                thickness = 0.5.dp,
                                modifier = Modifier.padding(start = 46.dp)
                            )
                        }
                    }
                }
            }
        }

        Spacer(modifier = Modifier.height(16.dp))
    }
}

@Composable
internal fun ChatInterfaceSubpageContent(prefs: PreferencesManager) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val taskAssistMode by prefs.taskAssistModeFlow.collectAsState()
    val userBubbleStyleId by prefs.userBubbleStyleFlow.collectAsState()
    val selectedBubbleStyle = remember(userBubbleStyleId) { UserBubbleStyle.fromId(userBubbleStyleId) }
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
                UserBubbleStylePickerRow(
                    selected = selectedBubbleStyle,
                    isDark = colors.isDark,
                    onSelect = { style ->
                        haptic.light()
                        prefs.userBubbleStyle = style.id
                    }
                )
                HorizontalDivider(
                    color = colors.separator.copy(alpha = 0.35f),
                    thickness = 0.5.dp,
                    modifier = Modifier.padding(start = 16.dp)
                )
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
private fun UserBubbleSwatchPill(
    style: UserBubbleStyle,
    isDark: Boolean,
    width: Dp = 28.dp,
    height: Dp = 18.dp
) {
    val resolved = remember(style, isDark) { style.resolve(isDark) }
    val borderColor = resolved.border ?: if (isDark) {
        Color.White.copy(alpha = 0.14f)
    } else {
        Color.Black.copy(alpha = 0.10f)
    }
    val shape = RoundedCornerShape(6.5.dp)
    Box(
        modifier = Modifier
            .size(width = width, height = height)
            .clip(shape)
            .background(resolved.bg)
            .border(0.8.dp, borderColor, shape),
        contentAlignment = Alignment.Center
    ) {
        Box(
            modifier = Modifier
                .width(width * 0.44f)
                .height(2.4.dp)
                .clip(RoundedCornerShape(2.dp))
                .background(resolved.fg.copy(alpha = 0.90f))
        )
    }
}

@Composable
private fun UserBubbleStylePickerRow(
    selected: UserBubbleStyle,
    isDark: Boolean,
    onSelect: (UserBubbleStyle) -> Unit
) {
    val colors = AntigravityTheme.colors
    var expanded by remember { mutableStateOf(false) }

    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clickable { expanded = true }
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
                text = "消息气泡配色".loc,
                color = colors.textPrimary,
                fontSize = 15.sp,
                fontWeight = FontWeight.Medium
            )
            Text(
                text = "切换自己发出消息的气泡背景色（深浅模式自动适配）".loc,
                color = colors.textSecondary,
                fontSize = 12.sp,
                lineHeight = 16.sp
            )
        }
        Box {
            Row(
                modifier = Modifier
                    .widthIn(max = 156.dp)
                    .clip(RoundedCornerShape(9.dp))
                    .background(colors.surfaceVariant.copy(alpha = if (isDark) 0.72f else 0.85f))
                    .clickable { expanded = true }
                    .padding(horizontal = 9.dp, vertical = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                UserBubbleSwatchPill(
                    style = selected,
                    isDark = isDark,
                    width = 24.dp,
                    height = 15.dp
                )
                Text(
                    text = selected.labelKey.loc,
                    color = colors.textPrimary,
                    fontSize = 13.sp,
                    fontWeight = FontWeight.Medium,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false)
                )
                Icon(
                    imageVector = Icons.Default.UnfoldMore,
                    contentDescription = null,
                    tint = colors.textMuted,
                    modifier = Modifier.size(15.dp)
                )
            }
            DropdownMenu(
                expanded = expanded,
                onDismissRequest = { expanded = false },
                containerColor = colors.surface,
                shape = RoundedCornerShape(14.dp)
            ) {
                UserBubbleStyle.entries.forEach { style ->
                    val isSelected = style == selected
                    DropdownMenuItem(
                        leadingIcon = {
                            UserBubbleSwatchPill(
                                style = style,
                                isDark = isDark,
                                width = 30.dp,
                                height = 19.dp
                            )
                        },
                        text = {
                            Text(
                                text = style.labelKey.loc,
                                color = colors.textPrimary,
                                fontSize = 14.5.sp,
                                fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Normal
                            )
                        },
                        trailingIcon = {
                            if (isSelected) {
                                Icon(
                                    imageVector = Icons.Default.Check,
                                    contentDescription = null,
                                    tint = colors.accentIndigo,
                                    modifier = Modifier.size(18.dp)
                                )
                            }
                        },
                        onClick = {
                            expanded = false
                            if (!isSelected) {
                                onSelect(style)
                            }
                        }
                    )
                }
            }
        }
    }
}

@Composable
internal fun InputInteractionSubpageContent(prefs: PreferencesManager) {
    val colors = AntigravityTheme.colors
    val context = LocalContext.current
    val haptic = rememberHaptic()
    val useFloatingComposer by prefs.useFloatingComposerFlow.collectAsState()
    val useGlassAttachmentPopover by prefs.useGlassAttachmentPopoverFlow.collectAsState()
    val enableVoiceMode by prefs.enableVoiceModeFlow.collectAsState()
    val enableWeChatHoldToTalk by prefs.enableWeChatHoldToTalkFlow.collectAsState()
    val dictationHoldToTalkAutoSend by prefs.dictationHoldToTalkAutoSendFlow.collectAsState()
    val voiceName by prefs.voiceNameFlow.collectAsState()
    val availableVoices by prefs.availableVoicesFlow.collectAsState()
    val voiceSpeakerAudioMode by prefs.voiceSpeakerAudioModeFlow.collectAsState()
    val isDemoMode by prefs.isDemoModeFlow.collectAsState()
    val isPaired = prefs.isPaired()
    val managedQueueMergeEnabled by prefs.managedQueueMergeEnabledFlow.collectAsState()
    val messageDeliveryStrategy by prefs.messageDeliveryStrategyFlow.collectAsState()
    val confirmBeforeStop by prefs.confirmBeforeStopFlow.collectAsState()
    var isSyncingDeliveryStrategy by remember { mutableStateOf(false) }
    var gatewaySupportsDeliveryStrategy by remember { mutableStateOf<Boolean?>(null) }
    var deliveryStrategyNotice by remember { mutableStateOf<String?>(null) }
    var deliveryStrategyNoticeIsWarning by remember { mutableStateOf(false) }
    var voiceSettingsSupported by remember { mutableStateOf<Boolean?>(null) }
    var isSyncingVoiceName by remember { mutableStateOf(false) }
    var showVoiceMenu by remember { mutableStateOf(false) }
    var showSpeakerAudioModeMenu by remember { mutableStateOf(false) }
    val queueScope = rememberCoroutineScope()

    LaunchedEffect(isPaired, isDemoMode) {
        if (isPaired && !isDemoMode) {
            ApiClient.defaultInstance?.fetchQueueModeState()?.onSuccess { qState ->
                gatewaySupportsDeliveryStrategy = qState.supportsDeliveryStrategy
                prefs.messageDeliveryStrategy = qState.deliveryStrategy
                prefs.managedQueueMergeEnabled = qState.enabled
            }
            ApiClient.defaultInstance?.fetchVoiceSettings()?.onSuccess { vState ->
                voiceSettingsSupported = vState.supported
                prefs.voiceName = vState.voiceName
                prefs.updateAvailableVoices(vState.availableVoices)
            }?.onFailure { err ->
                if (err is ApiClient.VoiceSettingsUnsupportedException) {
                    voiceSettingsSupported = false
                }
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
                    title = "实时语音对话".loc,
                    subtitle = "开启后，输入框为空且空闲时右侧按钮支持单击实时双工语音通话、长按原生流式语音听写。".loc,
                    checked = enableVoiceMode,
                    enabled = true,
                    onCheckedChange = {
                        haptic.light()
                        prefs.enableVoiceMode = it
                    }
                )
                if (enableVoiceMode) {
                    HorizontalDivider(
                        color = colors.separator.copy(alpha = 0.35f),
                        thickness = 0.5.dp,
                        modifier = Modifier.padding(start = 16.dp)
                    )
                    CompactSubpageToggleRow(
                        title = "独立语音输入按钮".loc,
                        subtitle = "在输入框左侧显示语音切换键，切换后按住长条零延迟说话，并记住上次的语音/键盘状态；键盘态自动隐藏框内重叠语音入口。".loc,
                        checked = enableWeChatHoldToTalk,
                        enabled = true,
                        onCheckedChange = {
                            haptic.light()
                            prefs.enableWeChatHoldToTalk = it
                        }
                    )
                    if (enableWeChatHoldToTalk) {
                        HorizontalDivider(
                            color = colors.separator.copy(alpha = 0.35f),
                            thickness = 0.5.dp,
                            modifier = Modifier.padding(start = 16.dp)
                        )
                        CompactSubpageToggleRow(
                            title = "松手后直接发送".loc,
                            subtitle = "默认关闭：松手后将识别文字填入输入框确认后再发；开启后松手定稿将自动发送。".loc,
                            checked = dictationHoldToTalkAutoSend,
                            enabled = true,
                            onCheckedChange = {
                                haptic.light()
                                prefs.dictationHoldToTalkAutoSend = it
                            }
                        )
                    }
                }
                if (enableVoiceMode && isPaired && !isDemoMode && voiceSettingsSupported != false) {
                    HorizontalDivider(
                        color = colors.separator.copy(alpha = 0.35f),
                        thickness = 0.5.dp,
                        modifier = Modifier.padding(start = 16.dp)
                    )
                    Box(modifier = Modifier.fillMaxWidth()) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .alpha(if (isSyncingVoiceName) 0.65f else 1f)
                                .clickable(enabled = !isSyncingVoiceName) {
                                    haptic.light()
                                    showVoiceMenu = true
                                }
                                .padding(horizontal = 16.dp, vertical = 12.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Column(
                                modifier = Modifier.weight(1f),
                                verticalArrangement = Arrangement.spacedBy(2.dp)
                            ) {
                                Text(
                                    text = "语音音色".loc,
                                    color = colors.textPrimary,
                                    fontSize = 15.sp,
                                    fontWeight = FontWeight.Medium
                                )
                                Text(
                                    text = "与桌面端同步，下次实时语音会话生效".loc,
                                    color = colors.textSecondary,
                                    fontSize = 12.5.sp,
                                    lineHeight = 17.sp
                                )
                            }
                            Spacer(modifier = Modifier.width(12.dp))
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(4.dp)
                            ) {
                                Text(
                                    text = voiceName,
                                    color = colors.accentIndigo,
                                    fontSize = 14.sp,
                                    fontWeight = FontWeight.Medium,
                                    maxLines = 1,
                                    softWrap = false
                                )
                                Icon(
                                    Icons.Default.UnfoldMore,
                                    contentDescription = null,
                                    tint = colors.textMuted,
                                    modifier = Modifier.size(16.dp)
                                )
                            }
                        }
                        DropdownMenu(
                            expanded = showVoiceMenu,
                            onDismissRequest = { showVoiceMenu = false }
                        ) {
                            availableVoices.forEach { option ->
                                val selected = option.equals(voiceName, ignoreCase = true)
                                DropdownMenuItem(
                                    text = {
                                        Row(
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.SpaceBetween,
                                            modifier = Modifier.fillMaxWidth()
                                        ) {
                                            Text(
                                                text = option,
                                                color = if (selected) colors.accentIndigo else colors.textPrimary,
                                                fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal
                                            )
                                            if (selected) {
                                                Spacer(modifier = Modifier.width(12.dp))
                                                Icon(
                                                    imageVector = Icons.Default.Check,
                                                    contentDescription = null,
                                                    tint = colors.accentIndigo,
                                                    modifier = Modifier.size(16.dp)
                                                )
                                            }
                                        }
                                    },
                                    onClick = {
                                        showVoiceMenu = false
                                        if (selected) return@DropdownMenuItem
                                        haptic.light()
                                        val previous = voiceName
                                        prefs.voiceName = option
                                        isSyncingVoiceName = true
                                        queueScope.launch {
                                            try {
                                                val res = ApiClient.defaultInstance?.setVoiceName(option)
                                                if (res == null) {
                                                    prefs.voiceName = previous
                                                    Toast.makeText(context, "同步失败，请检查网关连接".loc, Toast.LENGTH_SHORT).show()
                                                } else {
                                                    res.onSuccess { confirmed ->
                                                        voiceSettingsSupported = confirmed.supported
                                                        prefs.voiceName = confirmed.voiceName
                                                        prefs.updateAvailableVoices(confirmed.availableVoices)
                                                        Toast.makeText(
                                                            context,
                                                            "${confirmed.voiceName} · ${"下次实时语音会话生效".loc}",
                                                            Toast.LENGTH_SHORT
                                                        ).show()
                                                    }.onFailure { err ->
                                                        prefs.voiceName = previous
                                                        val msg = if (err is ApiClient.VoiceSettingsUnsupportedException) {
                                                            voiceSettingsSupported = false
                                                            "当前电脑网关版本较旧，不支持切换「语音音色」，请先运行 mgy update 升级网关。".loc
                                                        } else {
                                                            "同步失败，请检查网关连接".loc
                                                        }
                                                        Toast.makeText(context, msg, Toast.LENGTH_LONG).show()
                                                    }
                                                }
                                            } finally {
                                                isSyncingVoiceName = false
                                            }
                                        }
                                    }
                                )
                            }
                        }
                    }
                }
                if (enableVoiceMode) {
                    val activeSpeakerMode = VoiceSpeakerAudioMode.fromPref(voiceSpeakerAudioMode)
                    val speakerModeLabel = if (activeSpeakerMode == VoiceSpeakerAudioMode.MEDIA) {
                        "媒体高音质".loc
                    } else {
                        "通话模式".loc
                    }
                    val speakerModeSubtitle = if (activeSpeakerMode == VoiceSpeakerAudioMode.MEDIA) {
                        "外放更清晰，播报时自动防回声（轻点波形可打断）".loc
                    } else {
                        "支持随时插话打断；部分机型外放接近电话音质".loc
                    }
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
                                    showSpeakerAudioModeMenu = true
                                }
                                .padding(horizontal = 16.dp, vertical = 12.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Column(
                                modifier = Modifier.weight(1f),
                                verticalArrangement = Arrangement.spacedBy(2.dp)
                            ) {
                                Text(
                                    text = "外放音频模式".loc,
                                    color = colors.textPrimary,
                                    fontSize = 15.sp,
                                    fontWeight = FontWeight.Medium
                                )
                                Text(
                                    text = speakerModeSubtitle,
                                    color = colors.textSecondary,
                                    fontSize = 12.5.sp,
                                    lineHeight = 17.sp
                                )
                            }
                            Spacer(modifier = Modifier.width(12.dp))
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(4.dp)
                            ) {
                                Text(
                                    text = speakerModeLabel,
                                    color = colors.accentIndigo,
                                    fontSize = 14.sp,
                                    fontWeight = FontWeight.Medium,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.widthIn(max = 150.dp)
                                )
                                Icon(
                                    Icons.Default.UnfoldMore,
                                    contentDescription = null,
                                    tint = colors.textMuted,
                                    modifier = Modifier.size(16.dp)
                                )
                            }
                        }
                        DropdownMenu(
                            expanded = showSpeakerAudioModeMenu,
                            onDismissRequest = { showSpeakerAudioModeMenu = false }
                        ) {
                            val speakerOptions = listOf(
                                Triple(
                                    VoiceSpeakerAudioMode.CALL,
                                    "通话模式".loc,
                                    "支持随时插话打断，兼容所有设备".loc
                                ),
                                Triple(
                                    VoiceSpeakerAudioMode.MEDIA,
                                    "媒体高音质".loc,
                                    "扬声器更清晰，播报时自动防回声；蓝牙耳机自动回退".loc
                                )
                            )
                            speakerOptions.forEach { (option, title, desc) ->
                                val selected = option == activeSpeakerMode
                                DropdownMenuItem(
                                    text = {
                                        Row(
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.SpaceBetween,
                                            modifier = Modifier.fillMaxWidth()
                                        ) {
                                            Column(
                                                modifier = Modifier.weight(1f, fill = false),
                                                verticalArrangement = Arrangement.spacedBy(2.dp)
                                            ) {
                                                Text(
                                                    text = title,
                                                    color = if (selected) colors.accentIndigo else colors.textPrimary,
                                                    fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal
                                                )
                                                Text(
                                                    text = desc,
                                                    color = colors.textSecondary,
                                                    fontSize = 11.5.sp,
                                                    lineHeight = 15.sp
                                                )
                                            }
                                            if (selected) {
                                                Spacer(modifier = Modifier.width(12.dp))
                                                Icon(
                                                    imageVector = Icons.Default.Check,
                                                    contentDescription = null,
                                                    tint = colors.accentIndigo,
                                                    modifier = Modifier.size(16.dp)
                                                )
                                            }
                                        }
                                    },
                                    onClick = {
                                        showSpeakerAudioModeMenu = false
                                        if (selected) return@DropdownMenuItem
                                        haptic.light()
                                        prefs.voiceSpeakerAudioMode = option.prefValue
                                        VoiceCallManager.getInstance(context.applicationContext).onSpeakerAudioModeChanged()
                                    }
                                )
                            }
                        }
                    }
                }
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
                    Text(
                        text = if (isImmediateStrategy) {
                            "快捷操作：运行中长按发送键可直接加入队列，无需修改此设置".loc
                        } else {
                            "快捷操作：运行中长按发送键可直接立即发送，无需修改此设置".loc
                        },
                        color = colors.textSecondary,
                        fontSize = 12.sp,
                        lineHeight = 16.5.sp
                    )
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
internal fun FilesAndStorageSubpageContent(prefs: PreferencesManager) {
    val colors = AntigravityTheme.colors
    val localContext = LocalContext.current
    val isPaired = prefs.isPaired()
    val isDemoMode by prefs.isDemoModeFlow.collectAsState()
    val cacheRetentionDays by prefs.cacheRetentionDaysFlow.collectAsState()
    val mediaCacheMaxMB by prefs.mediaCacheMaxMBFlow.collectAsState()

    var maxPreviewMB by remember { mutableIntStateOf(20) }
    var maxDownloadMB by remember { mutableIntStateOf(0) }
    var maxUploadMB by remember { mutableIntStateOf(prefs.maxUploadMB) }
    var showPreviewMenu by remember { mutableStateOf(false) }
    var showDownloadMenu by remember { mutableStateOf(false) }
    var showUploadMenu by remember { mutableStateOf(false) }
    val limitsScope = rememberCoroutineScope()
    val previewOptions = remember { listOf(20, 50, 100, 200, 500) }
    val downloadOptions = remember { listOf(64, 200, 500, 1024, 2048, 0) }
    val uploadOptions = remember { listOf(64, 200, 500, 1024, 2048) }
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
                maxUploadMB = lim.maxUploadMB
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
                                                maxUploadMB = lim.maxUploadMB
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
                                                maxUploadMB = lim.maxUploadMB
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
                                .clickable { showUploadMenu = true }
                                .padding(horizontal = 16.dp, vertical = 14.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Text(
                                text = "单文件上传上限".loc,
                                color = colors.textPrimary,
                                fontSize = 15.sp,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f, fill = false)
                            )
                            Spacer(modifier = Modifier.width(12.dp))
                            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                                Text(text = formatLimitMB(maxUploadMB, true), color = colors.textSecondary, fontSize = 14.sp, maxLines = 1, softWrap = false)
                                Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, contentDescription = null, tint = colors.textMuted, modifier = Modifier.size(16.dp))
                            }
                        }
                        DropdownMenu(expanded = showUploadMenu, onDismissRequest = { showUploadMenu = false }) {
                            uploadOptions.forEach { mb ->
                                DropdownMenuItem(
                                    text = { Text(formatLimitMB(mb, true), color = if (mb == maxUploadMB) colors.accentBlue else colors.textPrimary) },
                                    onClick = {
                                        showUploadMenu = false
                                        maxUploadMB = mb
                                        prefs.maxUploadMB = mb
                                        limitsScope.launch {
                                            ApiClient.defaultInstance?.updateFileTransferLimits(maxUploadMB = mb)?.onSuccess { lim ->
                                                maxPreviewMB = lim.maxPreviewMB
                                                maxDownloadMB = lim.maxDownloadMB
                                                maxUploadMB = lim.maxUploadMB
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
internal fun AgentPermissionsSubpageContent(
    prefs: PreferencesManager,
    globalPermMode: String,
    showSandboxLabels: Boolean = true,
    syncError: String?,
    onApplyGlobalMode: (String) -> Unit
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    var pendingTurboConfirm by remember { mutableStateOf(false) }
    val showInputBarPermissionChip by prefs.showInputBarPermissionChipFlow.collectAsState()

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
            title = com.antigravity.mobile.data.model.PermissionStateResponse.localizedLabel("strict", showSandbox = showSandboxLabels),
            subtitle = if (showSandboxLabels) {
                t20Perm("命令与关键写入前请求审批（沙箱保护）", "指令與關鍵寫入前請求審批（沙盒保護）", "Request review before running commands or key edits (sandboxed)", "コマンド実行や主要な編集の前に承認を求める（サンドボックス保護）", "Komut çalıştırmadan veya önemli düzenlemelerden önce onay iste (sanal alan)", "Yêu cầu duyệt trước khi chạy lệnh hoặc chỉnh sửa quan trọng (Sandbox)", "명령 실행 또는 주요 편집 전 승인 요청 (샌드박스)", "Solicitar revisão antes de executar comandos ou edições principais (sandbox)", "Запрашивать проверку перед командами и важными правками (песочница)", "Solicitar revisión antes de ejecutar comandos o cambios clave (sandbox)", "Vor Befehlen oder wichtigen Änderungen Prüfung anfordern (Sandbox)", "Demander une validation avant les commandes ou modifications clés (bac à sable)", "Minta persetujuan sebelum menjalankan perintah atau edit penting (sandbox)", "ขออนุมัติก่อนรันคำสั่งหรือแก้ไขสำคัญ (แซนด์บ็อกซ์)", "Richiedi revisione prima di eseguire comandi o modifiche chiave (sandbox)", "Wymagaj akceptacji przed poleceniami lub kluczowymi zmianami (sandbox)", "طلب مراجعة قبل تشغيل الأوامر أو التعديلات المهمة (معزول)", "Запит перевірки перед командами й важливими правками (пісочниця)", "בקשת אישור לפני הרצת פקודות או עריכות מפתח (ארגז חול)", "Minta semakan sebelum menjalankan perintah atau suntingan penting (kotak pasir)")
            } else {
                "命令与文件修改前均需确认".loc
            },
            icon = Icons.Default.Shield,
            tint = colors.accentBlue
        ),
        PermOpt(
            id = "auto",
            title = com.antigravity.mobile.data.model.PermissionStateResponse.localizedLabel("auto", showSandbox = showSandboxLabels),
            subtitle = if (showSandboxLabels) {
                t20Perm("在终端沙箱保护下自动推进", "在終端機沙盒保護下自動推進", "Proceed automatically inside terminal sandbox", "ターミナルサンドボックス内で自動進行", "Terminal sanal alanı içinde otomatik ilerle", "Tự động tiến hành trong Sandbox terminal", "터미널 샌드박스 내에서 자동 진행", "Prosseguir automaticamente dentro do sandbox do terminal", "Автоматическое выполнение внутри песочницы терминала", "Avanzar automáticamente dentro del sandbox del terminal", "Automatisch in der Terminal-Sandbox fortfahren", "Avancer automatiquement dans le bac à sable terminal", "Lanjut otomatis di dalam sandbox terminal", "ทำงานอัตโนมัติภายในแซนด์บ็อกซ์ของเทอร์มินัล", "Procedi automaticamente nella sandbox del terminale", "Kontynuuj automatycznie w sandboxie terminala", "المتابعة تلقائيًا داخل البيئة المعزولة للطرفية", "Автоматичне виконання всередині пісочниці термінала", "המשך אוטומטי בתוך ארגז החול של הטרמינל", "Teruskan secara automatik dalam kotak pasir terminal")
            } else {
                "自动判断并放行常规命令".loc
            },
            icon = Icons.Default.AutoAwesome,
            tint = colors.accentIndigo
        ),
        PermOpt(
            id = "turbo",
            title = com.antigravity.mobile.data.model.PermissionStateResponse.localizedLabel("turbo", showSandbox = showSandboxLabels),
            subtitle = t20Perm("关闭终端沙箱并自动放行命令与跨区写入", "關閉終端機沙盒並自動放行指令與跨區寫入", "Disable sandbox; auto-run commands & external writes", "サンドボックスを無効化し、コマンドと範囲外書込を自動許可", "Sanal alanı kapat; komutlara ve dış yazmalara izin ver", "Tắt Sandbox; tự chạy lệnh và ghi ngoài Workspace", "샌드박스 해제; 명령 및 외부 쓰기 자동 허용", "Desativar sandbox; executar comandos e escritas externas automaticamente", "Без песочницы; автозапуск команд и внешняя запись", "Sin sandbox; ejecuta comandos y escrituras externas automáticamente", "Sandbox aus; Befehle & externe Schreibzugriffe automatisch", "Désactiver le bac à sable ; commandes et écritures externes auto", "Nonaktifkan sandbox; jalankan perintah & tulis eksternal otomatis", "ปิดแซนด์บ็อกซ์ รันคำสั่งและเขียนนอกเวิร์กสเปซอัตโนมัติ", "Disattiva sandbox; esegui automaticamente comandi e scritture esterne", "Wyłącz sandbox; automatycznie uruchamiaj polecenia i zapisy zewnętrzne", "تعطيل العزل؛ تشغيل الأوامر والكتابة الخارجية تلقائيًا", "Без пісочниці; автозапуск команд і зовнішній запис", "השבתת ארגז החול; הרצה אוטומטית של פקודות וכתיבה חיצונית", "Nyahaktifkan kotak pasir; jalankan perintah & tulisan luaran secara automatik"),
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
                "개별 설정이 없는 모든 데스크톱 대화에 적용됩니다. 대화 화면 우측 상단 도구 버튼을 길게 눌러 개별 조정할 수 있습니다.",
                "Aplica-se a todas as conversas no desktop sem substituição individual. Segure o botão de ferramentas no canto superior direito de qualquer conversa para ajustar individualmente.",
                "Применяется ко всем чатам на компьютере без отдельной настройки. Удерживайте кнопку инструментов в правом верхнем углу чата для индивидуальной настройки.",
                "Se aplica a todas las conversaciones de escritorio sin ajuste individual. Mantén presionado el botón de herramientas arriba a la derecha dentro de un chat para cambiarlo.",
                "Gilt für alle Desktop-Chats ohne Einzel-Einstellung. Halte im Chat oben rechts den Tools-Button gedrückt, um den Chat individuell anzupassen.",
                "S'applique à toutes les discussions bureau sans réglage individuel. Maintenez le bouton Outils en haut à droite d'un chat pour l'ajuster séparément.",
                "Berlaku untuk semua percakapan desktop tanpa pengaturan khusus. Tekan lama tombol alat di kanan atas obrolan untuk mengatur per obrolan.",
                "ใช้กับการสนทนาบนเดสก์ท็อปทั้งหมดที่ไม่ได้ตั้งค่าแยก กดค้างที่ปุ่มเครื่องมือมุมขวาบนในแชทเพื่อปรับสิทธิ์เฉพาะแชทนั้น",
                "Si applica a tutte le chat desktop senza eccezione individuale. Tieni premuto il pulsante strumenti in alto a destra in una chat per regolarla singolarmente.",
                "Dotyczy wszystkich czatów na komputerze bez indywidualnych ustawień. Przytrzymaj przycisk narzędzi w prawym górnym rogu czatu, aby zmienić go osobno.",
                "يُطبَّق على جميع محادثات الحاسوب دون تجاوز فردي. اضغط مطولًا على زر الأدوات في الزاوية العلوية داخل أي محادثة لضبطها على حدة.",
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

        SettingsSection(title = "单会话快捷入口".loc) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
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

