package com.antigravity.mobile.ui.components

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.scaleOut
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.semantics.CustomAccessibilityAction
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.customActions
import androidx.compose.ui.semantics.semantics
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Bolt
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Computer
import androidx.compose.material.icons.filled.Description
import androidx.compose.material.icons.filled.Difference
import androidx.compose.material.icons.filled.Extension
import androidx.compose.material.icons.filled.FolderOpen
import androidx.compose.material.icons.filled.Hub
import androidx.compose.material.icons.filled.Public
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.KeyboardArrowUp
import androidx.compose.material.icons.filled.Movie
import androidx.compose.material.icons.filled.Shield
import androidx.compose.material.icons.filled.Terminal
import androidx.compose.material.icons.filled.Visibility
import androidx.compose.material.icons.filled.VisibilityOff
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.ArtifactItem
import com.antigravity.mobile.data.model.CascadeChangesResponse
import com.antigravity.mobile.data.model.GatewayMessageItem
import com.antigravity.mobile.data.model.PendingInteraction
import com.antigravity.mobile.data.model.PermissionStateResponse
import com.antigravity.mobile.data.model.RunningTaskItem
import com.antigravity.mobile.data.model.SideQuestionCardItem
import com.antigravity.mobile.data.model.SUBAGENT_INITIAL_PAGE_SIZE
import com.antigravity.mobile.data.model.SubagentItem
import com.antigravity.mobile.data.model.SubagentListCategory
import com.antigravity.mobile.data.model.nextSubagentVisibleLimit
import com.antigravity.mobile.data.model.partitionSubagents
import com.antigravity.mobile.data.model.resolveSubagentCategory
import com.antigravity.mobile.data.service.AIAssistCache
import com.antigravity.mobile.data.service.AIAssistTranslateItem
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.DemoGateway
import com.antigravity.mobile.data.service.FileIconResolver
import com.antigravity.mobile.data.service.openTerminalWebSocket
import com.antigravity.mobile.data.service.sendTerminalInput
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.rememberHaptic
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import org.json.JSONObject

/**
 * Extracts unique deliverable artifacts from chat messages in reverse chronological order
 * for the top-right Overview Floating Hub (1:1 parity with iOS `extractOverviewDeliverables`).
 */
internal fun extractOverviewDeliverables(messages: List<GatewayMessageItem>): List<ArtifactItem> {
    if (messages.isEmpty()) return emptyList()
    val seenUris = HashSet<String>()
    val items = mutableListOf<ArtifactItem>()
    for (i in messages.lastIndex downTo 0) {
        val arts = messages[i].artifacts ?: continue
        for (art in arts) {
            val cleanUri = art.uri.trim()
            if (cleanUri.isNotEmpty() && seenUris.add(cleanUri)) {
                items.add(art)
            }
        }
    }
    return items
}

private data class HubDiffStats(
    val files: Int,
    val additions: Int,
    val deletions: Int
)

/**
 * Top-Right Collapsible Overview Floating Hub (`概览` 浮层).
 * Anchored top-end over the chat content area (never blocking the input bar):
 * - Collapsed: compact live pill whenever tasks or subagents are running (parity with iOS; Swarm and Pending
 *   Interactions already have dedicated top/bottom banners and remain accessible inside the expanded panel).
 * - Expanded: translucent elevated card over a dismissible scrim with Quick Actions (Review / Files / Git Commit /
 *   Plugins / Background Tasks), Pending Interactions, Swarm summary, Running Tasks with Stop + Send-to-Background
 *   + inline interactive terminal, Subagents (tap to inspect `SubagentDetailBottomSheet` + Stop), Side Questions,
 *   Deliverables, and per-session Permission Mode switcher.
 *
 * Every Stop action strictly honors `confirmBeforeStop`.
 */
@Composable
fun ChatActivityFloatingHub(
    isExpanded: Boolean,
    onExpandedChange: (Boolean) -> Unit,
    showCollapsedPill: Boolean = true,
    cascadeId: String,
    isDraftConversation: Boolean,
    runningTasks: List<RunningTaskItem>,
    globalBackgroundTasksCount: Int,
    subagents: List<SubagentItem>,
    sideQuestions: List<SideQuestionCardItem>,
    pendingInteraction: PendingInteraction?,
    deliverables: List<ArtifactItem>,
    sidecarLinks: List<OverviewSidecarLinkItem> = emptyList(),
    onOpenSidecarLink: (OverviewSidecarLinkItem) -> Unit = {},
    devPreviewLinks: List<OverviewDevPreviewItem> = emptyList(),
    onOpenDevPreview: (OverviewDevPreviewItem) -> Unit = {},
    isSwarmActive: Boolean,
    swarmWorkingCount: Int,
    swarmTotalCount: Int,
    swarmAttentionCount: Int = 0,
    isSwarmBannerVisible: Boolean = true,
    onToggleSwarmBanner: (() -> Unit)? = null,
    permissionCompactLabel: String,
    effectivePermissionMode: String,
    isPermissionOverridden: Boolean,
    globalPermissionMode: String,
    showPermissionSandboxLabels: Boolean = true,
    cachedChangesData: CascadeChangesResponse?,
    messageCount: Int,
    canStopSubagents: Boolean,
    confirmBeforeStop: Boolean,
    maxAvailableHeight: Dp,
    onOpenReview: () -> Unit,
    onOpenWorkspaceFiles: () -> Unit,
    onOpenGitCommit: () -> Unit,
    onOpenPluginsCenter: () -> Unit,
    onOpenBackgroundTasksCenter: () -> Unit,
    onOpenSwarm: () -> Unit,
    onStartSideQuestion: () -> Unit,
    onOpenSideQuestion: (cascadeId: String, title: String) -> Unit,
    onOpenSubagentDetail: (SubagentItem) -> Unit,
    onOpenDeliverable: (uri: String, title: String) -> Unit,
    onJumpPendingInteraction: () -> Unit,
    onSelectPermissionMode: (String) -> Unit,
    onStopTask: (RunningTaskItem) -> Unit,
    onSendTaskToBackground: ((RunningTaskItem) -> Unit)?,
    onStopSubagent: (SubagentItem) -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val clipboard = LocalClipboardManager.current
    val coroutineScope = rememberCoroutineScope()
    val screenWidthDp = LocalConfiguration.current.screenWidthDp.dp

    val subagentPartition = remember(subagents) { partitionSubagents(subagents) }
    val runningSubagents = subagentPartition.running
    val finishedSubagents = subagentPartition.finished
    val hasHiddenLiveSwarm = isSwarmActive && !isSwarmBannerVisible && (swarmWorkingCount > 0 || swarmAttentionCount > 0)
    val hasLiveCollapsedIndicator = showCollapsedPill && (runningTasks.isNotEmpty() || runningSubagents.isNotEmpty() || hasHiddenLiveSwarm)
    val shouldRenderContainer = isExpanded || hasLiveCollapsedIndicator

    var isTasksCollapsed by remember(cascadeId) { mutableStateOf(false) }
    var isSubagentsCollapsed by remember(cascadeId) { mutableStateOf(runningSubagents.isEmpty()) }
    var userToggledSubagents by remember(cascadeId) { mutableStateOf(false) }
    var subagentCategory by remember(cascadeId) { mutableStateOf(subagentPartition.defaultCategory) }
    var userSelectedSubagentCategory by remember(cascadeId) { mutableStateOf(false) }
    var subagentVisibleLimit by remember(cascadeId) { mutableStateOf(SUBAGENT_INITIAL_PAGE_SIZE) }
    val effectiveSubagentCategory = resolveSubagentCategory(
        current = subagentCategory,
        userSelected = userSelectedSubagentCategory,
        runningCount = runningSubagents.size,
        finishedCount = finishedSubagents.size
    )
    val activeCategorySubagents = subagentPartition.itemsFor(effectiveSubagentCategory)
    val visibleSubagents = remember(activeCategorySubagents, subagentVisibleLimit) {
        activeCategorySubagents.take(subagentVisibleLimit.coerceAtLeast(1))
    }
    LaunchedEffect(runningSubagents.isEmpty()) {
        val empty = runningSubagents.isEmpty()
        if (!userToggledSubagents) {
            isSubagentsCollapsed = empty
        }
        if (!userSelectedSubagentCategory) {
            subagentCategory = if (empty) SubagentListCategory.FINISHED else SubagentListCategory.RUNNING
            subagentVisibleLimit = SUBAGENT_INITIAL_PAGE_SIZE
        }
    }
    var isSideQuestionsCollapsed by remember(cascadeId) { mutableStateOf(false) }
    var isDeliverablesCollapsed by remember(cascadeId) { mutableStateOf(false) }
    var isSidecarPanelsCollapsed by remember(cascadeId) { mutableStateOf(false) }
    var isDevPreviewCollapsed by remember(cascadeId) { mutableStateOf(false) }
    var expandedCommandIds by remember(cascadeId) { mutableStateOf(setOf<String>()) }
    var activeTerminalTaskId by remember(cascadeId) { mutableStateOf<String?>(null) }
    var liveTerminalTitle by remember(cascadeId) { mutableStateOf<String?>(null) }
    var terminalLog by remember(cascadeId) { mutableStateOf("") }
    var terminalInput by remember(cascadeId) { mutableStateOf("") }
    var copiedCommandId by remember(cascadeId) { mutableStateOf<String?>(null) }
    var pendingStopTask by remember { mutableStateOf<RunningTaskItem?>(null) }
    var pendingStopSubagent by remember { mutableStateOf<SubagentItem?>(null) }
    var showPermissionDropdown by remember { mutableStateOf(false) }

    var liveDiffStats by remember(cascadeId) { mutableStateOf<HubDiffStats?>(null) }
    var lastDiffFetchedKey by remember(cascadeId) { mutableStateOf("") }

    val aiAssistStatus by AIAssistCache.statusFlow.collectAsState()
    val contentTranslateActive = AIAssistCache.isLiveStatusTranslateActive(aiAssistStatus)
    var translatedLabels by remember(cascadeId) { mutableStateOf<Map<String, String>>(emptyMap()) }

    DisposableEffect(activeTerminalTaskId, isExpanded) {
        val tid = if (isExpanded) activeTerminalTaskId else null
        liveTerminalTitle = null
        var ws: WebSocket? = null
        if (!tid.isNullOrBlank()) {
            ws = ApiClient.defaultInstance?.openTerminalWebSocket(tid, object : WebSocketListener() {
                override fun onMessage(webSocket: WebSocket, text: String) {
                    val chunk = try {
                        val obj = JSONObject(text)
                        if (obj.optString("type") == "title") {
                            val titleVal = obj.optString("title").trim()
                            if (titleVal.isNotEmpty()) liveTerminalTitle = titleVal
                            return
                        }
                        val dynTitle = obj.optString("displayTitle").ifBlank { obj.optString("windowTitle") }.trim()
                        if (dynTitle.isNotEmpty()) liveTerminalTitle = dynTitle
                        obj.optString("output").ifBlank { obj.optString("data").ifBlank { obj.optString("chunk") } }
                    } catch (_: Exception) {
                        text
                    }
                    if (chunk.isNotBlank()) {
                        terminalLog = (terminalLog + chunk).takeLast(6000)
                    }
                }
            })
        }
        onDispose {
            try { ws?.close(1000, "closed") } catch (_: Exception) {}
        }
    }

    LaunchedEffect(copiedCommandId) {
        if (copiedCommandId != null) {
            delay(1500L)
            copiedCommandId = null
        }
    }

    // Refresh diff stats lazily on expand when not already cached by ChangesSheet
    LaunchedEffect(cascadeId, isExpanded, messageCount, cachedChangesData == null) {
        if (!isExpanded || isDraftConversation || cascadeId.isBlank() || cachedChangesData != null || DemoGateway.isEnabled) {
            return@LaunchedEffect
        }
        val key = "$cascadeId#$messageCount"
        if (key == lastDiffFetchedKey) return@LaunchedEffect
        lastDiffFetchedKey = key
        ApiClient.defaultInstance?.getCascadeChanges(cascadeId)?.onSuccess { res ->
            liveDiffStats = HubDiffStats(
                files = res.files.size,
                additions = res.additions,
                deletions = res.deletions
            )
        }
    }

    // Seamless AI Assist translation for Hub labels (bounded strictly to currently visible rows)
    val labelSig = remember(
        cascadeId, isExpanded, isSubagentsCollapsed, effectiveSubagentCategory, subagentVisibleLimit,
        runningTasks, visibleSubagents, deliverables, sideQuestions, contentTranslateActive
    ) {
        buildString {
            append(cascadeId).append('#').append(isExpanded).append('#').append(isSubagentsCollapsed)
                .append('#').append(effectiveSubagentCategory.name).append('#').append(subagentVisibleLimit)
                .append('#').append(contentTranslateActive)
            runningTasks.forEach { append('|').append(it.toolSummary.orEmpty()) }
            if (isExpanded) {
                if (!isSubagentsCollapsed) {
                    visibleSubagents.forEach { append('|').append(it.displayName) }
                }
                deliverables.forEach { append('|').append(it.title) }
                sideQuestions.forEach { append('|').append(it.displayTitle) }
            }
        }
    }
    LaunchedEffect(labelSig) {
        if (!contentTranslateActive) return@LaunchedEffect
        val candidates = LinkedHashSet<String>()
        runningTasks.forEach { t -> t.toolSummary?.trim()?.takeIf { it.isNotEmpty() }?.let { candidates.add(it) } }
        if (isExpanded) {
            if (!isSubagentsCollapsed) {
                visibleSubagents.forEach { sa -> sa.displayName.trim().takeIf { it.isNotEmpty() }?.let { candidates.add(it) } }
            }
            deliverables.forEach { art -> art.title.trim().takeIf { it.isNotEmpty() }?.let { candidates.add(it) } }
            sideQuestions.forEach { sq -> sq.displayTitle.trim().takeIf { it.isNotEmpty() }?.let { candidates.add(it) } }
        }
        val uncached = candidates.filter { s ->
            AIAssistCache.needsStepDetailTranslation(s) &&
                translatedLabels[s] == null &&
                AIAssistCache.cachedStepDetailTranslation("title", s) == null
        }
        if (uncached.isEmpty()) return@LaunchedEffect
        val reqItems = uncached.mapIndexed { idx, text ->
            AIAssistTranslateItem(id = "hl_$idx", kind = "title", text = text)
        }
        val res = AIAssistCache.translateStepDetailsOnDemand(
            items = reqItems,
            sourceModule = "android.activity_hub",
            cascadeId = cascadeId.ifBlank { null },
            allowLiveStatusGate = true
        )
        if (res.isNotEmpty()) {
            val next = translatedLabels.toMutableMap()
            uncached.forEachIndexed { idx, src ->
                res["hl_$idx"]?.takeIf { it.isNotBlank() }?.let { next[src] = it }
            }
            translatedLabels = next
        }
    }

    fun resolvedLabel(raw: String): String {
        val trimmed = raw.trim()
        if (trimmed.isEmpty() || !contentTranslateActive) return raw
        return translatedLabels[trimmed]
            ?: AIAssistCache.cachedStepDetailTranslation("title", trimmed)
            ?: raw
    }

    val effectiveDiffStats = remember(cachedChangesData, liveDiffStats) {
        cachedChangesData?.let { HubDiffStats(it.files.size, it.additions, it.deletions) } ?: liveDiffStats
    }
    val totalBackgroundTaskBadgeCount = maxOf(runningTasks.size, globalBackgroundTasksCount)

    val currentLang = L10n.currentLang
    val collapsedSummary = remember(runningTasks.size, runningSubagents.size, hasHiddenLiveSwarm, swarmWorkingCount, swarmTotalCount, swarmAttentionCount, pendingInteraction != null, currentLang) {
        val taskCount = runningTasks.size
        val subCount = runningSubagents.size
        when {
            taskCount > 0 && subCount > 0 -> "终端 %1\$d · 子智能体 %2\$d".loc(taskCount, subCount)
            taskCount > 0 -> "终端运行 %d".loc(taskCount)
            subCount > 0 -> "子智能体 %d".loc(subCount)
            hasHiddenLiveSwarm && swarmAttentionCount > 0 -> "${"蜂群协作".loc} · !$swarmAttentionCount"
            hasHiddenLiveSwarm -> "${"蜂群协作".loc} $swarmWorkingCount/$swarmTotalCount"
            pendingInteraction != null -> "待审批".loc
            else -> "概览".loc
        }
    }

    if (shouldRenderContainer) {
        Box(modifier = modifier.fillMaxSize()) {
            // Dismissible scrim when expanded
            if (isExpanded) {
                Box(
                    modifier = Modifier
                        .fillMaxSize()
                        .background(Color.Black.copy(alpha = if (colors.isDark) 0.42f else 0.18f))
                        .clickable(
                            interactionSource = remember { MutableInteractionSource() },
                            indication = null
                        ) {
                            haptic.light()
                            onExpandedChange(false)
                        }
                )
            }

            // Collapsed live pill
            AnimatedVisibility(
                visible = !isExpanded && hasLiveCollapsedIndicator,
                enter = fadeIn(tween(180)) + scaleIn(
                    initialScale = 0.92f,
                    transformOrigin = TransformOrigin(1f, 0f)
                ),
                exit = fadeOut(tween(140)) + scaleOut(
                    targetScale = 0.92f,
                    transformOrigin = TransformOrigin(1f, 0f)
                ),
                modifier = Modifier
                    .align(Alignment.TopEnd)
                    .padding(top = 8.dp, end = 12.dp)
            ) {
                val pulseTransition = rememberInfiniteTransition(label = "hubLiveDot")
                val dotAlphaState = pulseTransition.animateFloat(
                    initialValue = 0.45f,
                    targetValue = 1.0f,
                    animationSpec = infiniteRepeatable(
                        animation = tween(900, easing = FastOutSlowInEasing),
                        repeatMode = RepeatMode.Reverse
                    ),
                    label = "hubDotAlpha"
                )
                val dotColor = when {
                    runningTasks.isNotEmpty() || runningSubagents.isNotEmpty() -> colors.accentGreen
                    hasHiddenLiveSwarm && swarmAttentionCount > 0 -> colors.accentOrange
                    hasHiddenLiveSwarm -> colors.accentGreen
                    else -> colors.accentOrange
                }
                Row(
                    modifier = Modifier
                        .shadow(
                            elevation = 8.dp,
                            shape = RoundedCornerShape(999.dp),
                            ambientColor = Color.Black.copy(alpha = if (colors.isDark) 0.30f else 0.10f),
                            spotColor = Color.Black.copy(alpha = if (colors.isDark) 0.34f else 0.14f)
                        )
                        .clip(RoundedCornerShape(999.dp))
                        .background(if (colors.isDark) Color(0xFF222328) else colors.surface)
                        .border(0.8.dp, colors.border, RoundedCornerShape(999.dp))
                        .clickable {
                            haptic.light()
                            onExpandedChange(true)
                        }
                        .padding(horizontal = 11.dp, vertical = 6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Box(
                        modifier = Modifier
                            .size(7.dp)
                            .graphicsLayer { alpha = dotAlphaState.value }
                            .clip(CircleShape)
                            .background(dotColor)
                    )
                    Text(
                        text = collapsedSummary,
                        color = colors.textPrimary,
                        fontSize = 12.sp,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        style = TextStyle(fontFeatureSettings = "tnum")
                    )
                    Icon(
                        imageVector = Icons.Default.KeyboardArrowDown,
                        contentDescription = "打开会话概览".loc,
                        tint = colors.textSecondary,
                        modifier = Modifier.size(14.dp)
                    )
                }
            }

            // Expanded floating overview card
            AnimatedVisibility(
                visible = isExpanded,
                enter = fadeIn(tween(180)) + scaleIn(
                    initialScale = 0.92f,
                    animationSpec = spring(dampingRatio = 0.86f, stiffness = Spring.StiffnessMedium),
                    transformOrigin = TransformOrigin(1f, 0f)
                ),
                exit = fadeOut(tween(140)) + scaleOut(
                    targetScale = 0.95f,
                    transformOrigin = TransformOrigin(1f, 0f)
                ),
                modifier = Modifier
                    .align(Alignment.TopEnd)
                    .padding(top = 8.dp, end = 12.dp)
            ) {
                val panelWidth = (screenWidthDp - 24.dp).coerceAtMost(340.dp).coerceAtLeast(240.dp)
                val maxCardHeight = (maxAvailableHeight - 16.dp).coerceIn(260.dp, 520.dp)
                val cardShape = RoundedCornerShape(16.dp)

                Column(
                    modifier = Modifier
                        .width(panelWidth)
                        .heightIn(max = maxCardHeight)
                        .shadow(
                            elevation = 16.dp,
                            shape = cardShape,
                            ambientColor = Color.Black.copy(alpha = if (colors.isDark) 0.42f else 0.14f),
                            spotColor = Color.Black.copy(alpha = if (colors.isDark) 0.46f else 0.18f)
                        )
                        .clip(cardShape)
                        .background(if (colors.isDark) Color(0xFF1F2024) else colors.surface)
                        .border(0.8.dp, colors.border, cardShape)
                        .clickable(
                            interactionSource = remember { MutableInteractionSource() },
                            indication = null
                        ) {} // absorb taps inside card
                ) {
                    // 1. Header: 概览 + Per-session Permission Quick Switcher + Collapse button
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 14.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Text(
                            text = "概览".loc,
                            color = colors.textSecondary,
                            fontSize = 13.sp,
                            fontWeight = FontWeight.SemiBold
                        )
                        Spacer(modifier = Modifier.weight(1f))

                        if (permissionCompactLabel.isNotBlank()) {
                            val isTurbo = effectivePermissionMode == "turbo"
                            Box {
                                Row(
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(999.dp))
                                        .background(
                                            if (isTurbo) colors.accentOrange.copy(alpha = 0.14f)
                                            else colors.surfaceVariant
                                        )
                                        .clickable {
                                            haptic.light()
                                            showPermissionDropdown = true
                                        }
                                        .padding(horizontal = 8.dp, vertical = 4.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(3.dp)
                                ) {
                                    Icon(
                                        imageVector = if (isTurbo) Icons.Default.Bolt else Icons.Default.Shield,
                                        contentDescription = null,
                                        tint = if (isTurbo) colors.accentOrange else colors.textSecondary,
                                        modifier = Modifier.size(12.dp)
                                    )
                                    Text(
                                        text = permissionCompactLabel,
                                        color = if (isTurbo) colors.accentOrange else colors.textSecondary,
                                        fontSize = 11.sp,
                                        fontWeight = FontWeight.Medium,
                                        maxLines = 1
                                    )
                                    Icon(
                                        imageVector = Icons.Default.KeyboardArrowDown,
                                        contentDescription = null,
                                        tint = if (isTurbo) colors.accentOrange else colors.textSecondary,
                                        modifier = Modifier.size(12.dp)
                                    )
                                }

                                DropdownMenu(
                                    expanded = showPermissionDropdown,
                                    onDismissRequest = { showPermissionDropdown = false },
                                    containerColor = colors.surface
                                ) {
                                    val globalCompact = PermissionStateResponse.compactLabel(globalPermissionMode)
                                    DropdownMenuItem(
                                        text = {
                                            Text(
                                                text = "跟随全局默认 (%s)".loc(globalCompact),
                                                fontWeight = if (!isPermissionOverridden) FontWeight.SemiBold else FontWeight.Normal,
                                                color = colors.textPrimary
                                            )
                                        },
                                        trailingIcon = if (!isPermissionOverridden) {
                                            { Icon(Icons.Default.Check, null, tint = colors.accentIndigo, modifier = Modifier.size(16.dp)) }
                                        } else null,
                                        onClick = {
                                            showPermissionDropdown = false
                                            onSelectPermissionMode("inherit")
                                        }
                                    )
                                    val normalizedEffectiveMode = if (effectivePermissionMode == "default") "strict" else effectivePermissionMode
                                    listOf(
                                        "strict" to PermissionStateResponse.localizedLabel("strict", showSandbox = showPermissionSandboxLabels),
                                        "auto" to PermissionStateResponse.localizedLabel("auto", showSandbox = showPermissionSandboxLabels),
                                        "turbo" to PermissionStateResponse.localizedLabel("turbo", showSandbox = showPermissionSandboxLabels)
                                    ).forEach { (mode, label) ->
                                        val selected = isPermissionOverridden && normalizedEffectiveMode == mode
                                        val selectedTint = when (mode) {
                                            "turbo" -> colors.accentOrange
                                            else -> colors.accentIndigo
                                        }
                                        DropdownMenuItem(
                                            text = {
                                                Text(
                                                    text = label,
                                                    fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                                                    color = if (selected && mode == "turbo") colors.accentOrange else colors.textPrimary
                                                )
                                            },
                                            trailingIcon = if (selected) {
                                                { Icon(Icons.Default.Check, null, tint = selectedTint, modifier = Modifier.size(16.dp)) }
                                            } else null,
                                            onClick = {
                                                showPermissionDropdown = false
                                                onSelectPermissionMode(mode)
                                            }
                                        )
                                    }
                                }
                            }
                        }

                        Box(
                            modifier = Modifier
                                .size(24.dp)
                                .clip(CircleShape)
                                .background(colors.surfaceVariant)
                                .clickable {
                                    haptic.light()
                                    onExpandedChange(false)
                                },
                            contentAlignment = Alignment.Center
                        ) {
                            Icon(
                                imageVector = Icons.Default.KeyboardArrowUp,
                                contentDescription = "收起概览".loc,
                                tint = colors.textSecondary,
                                modifier = Modifier.size(15.dp)
                            )
                        }
                    }

                    HorizontalDivider(thickness = 0.5.dp, color = colors.separator.copy(alpha = 0.4f))

                    // Scrollable Body
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .verticalScroll(rememberScrollState())
                    ) {
                        // 2. Quick Actions Section (审核+提交 / 文件 / 插件 / 后台任务)
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(horizontal = 8.dp, vertical = 6.dp),
                            verticalArrangement = Arrangement.spacedBy(2.dp)
                        ) {
                            // Review + Git Commit row
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(9.dp)),
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Row(
                                    modifier = Modifier
                                        .weight(1f)
                                        .clip(RoundedCornerShape(9.dp))
                                        .clickable(enabled = !isDraftConversation) {
                                            haptic.light()
                                            onOpenReview()
                                        }
                                        .padding(horizontal = 8.dp, vertical = 7.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(9.dp)
                                ) {
                                    Icon(
                                        imageVector = Icons.Default.Difference,
                                        contentDescription = null,
                                        tint = colors.textSecondary,
                                        modifier = Modifier.size(16.dp)
                                    )
                                    Text(
                                        text = "审核".loc,
                                        color = if (isDraftConversation) colors.textMuted else colors.textPrimary,
                                        fontSize = 13.5.sp,
                                        fontWeight = FontWeight.Medium
                                    )
                                    effectiveDiffStats?.takeIf { it.additions > 0 || it.deletions > 0 || it.files > 0 }?.let { stats ->
                                        Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                                            Text(
                                                text = "+${stats.additions}",
                                                color = colors.accentGreen,
                                                fontSize = 12.sp,
                                                fontWeight = FontWeight.SemiBold,
                                                fontFamily = FontFamily.Monospace
                                            )
                                            Text(
                                                text = "-${stats.deletions}",
                                                color = colors.accentRed,
                                                fontSize = 12.sp,
                                                fontWeight = FontWeight.SemiBold,
                                                fontFamily = FontFamily.Monospace
                                            )
                                        }
                                    }
                                }
                                if (!isDraftConversation) {
                                    Box(
                                        modifier = Modifier
                                            .padding(end = 6.dp)
                                            .clip(RoundedCornerShape(6.dp))
                                            .background(colors.surfaceVariant)
                                            .clickable {
                                                haptic.light()
                                                onOpenGitCommit()
                                            }
                                            .padding(horizontal = 8.dp, vertical = 4.dp)
                                    ) {
                                        Text(
                                            text = "提交".loc,
                                            color = colors.textSecondary,
                                            fontSize = 11.sp,
                                            fontWeight = FontWeight.Medium
                                        )
                                    }
                                }
                            }

                            // Workspace Files row
                            HubQuickActionRow(
                                icon = Icons.Default.FolderOpen,
                                label = "文件".loc,
                                enabled = !isDraftConversation,
                                onClick = {
                                    haptic.light()
                                    onOpenWorkspaceFiles()
                                }
                            )

                            // Plugins / MCP & Skills row
                            HubQuickActionRow(
                                icon = Icons.Default.Extension,
                                label = "插件".loc,
                                enabled = true,
                                onClick = {
                                    haptic.light()
                                    onOpenPluginsCenter()
                                }
                            )

                            // Background Tasks Center quick row (when tasks section below isn't shown)
                            if (runningTasks.isEmpty() && totalBackgroundTaskBadgeCount == 0) {
                                HubQuickActionRow(
                                    icon = Icons.Default.Terminal,
                                    label = "后台任务".loc,
                                    enabled = true,
                                    onClick = {
                                        haptic.light()
                                        onOpenBackgroundTasksCenter()
                                    }
                                )
                            }
                        }

                        // 3. Pending Interaction quick-jump banner (when active)
                        if (pendingInteraction != null) {
                            HorizontalDivider(thickness = 0.5.dp, color = colors.separator.copy(alpha = 0.4f))
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clickable {
                                        haptic.light()
                                        onJumpPendingInteraction()
                                    }
                                    .padding(horizontal = 14.dp, vertical = 9.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(8.dp)
                            ) {
                                Icon(
                                    imageVector = Icons.Default.Warning,
                                    contentDescription = null,
                                    tint = colors.accentOrange,
                                    modifier = Modifier.size(16.dp)
                                )
                                Column(modifier = Modifier.weight(1f)) {
                                    Text(
                                        text = "待审批".loc,
                                        color = colors.accentOrange,
                                        fontSize = 11.sp,
                                        fontWeight = FontWeight.SemiBold
                                    )
                                    Text(
                                        text = pendingInteraction.title.takeIf { it.isNotBlank() }
                                            ?: pendingInteraction.prompt?.takeIf { it.isNotBlank() }
                                            ?: "需要审批操作".loc,
                                        color = colors.textPrimary,
                                        fontSize = 12.5.sp,
                                        fontWeight = FontWeight.Medium,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                                Icon(
                                    imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                                    contentDescription = null,
                                    tint = colors.textMuted,
                                    modifier = Modifier.size(15.dp)
                                )
                            }
                        }

                        // 4. Swarm summary (when conversation has a swarm)
                        if (isSwarmActive) {
                            val swarmLive = swarmWorkingCount > 0 || swarmAttentionCount > 0
                            val hasAttention = swarmAttentionCount > 0
                            HorizontalDivider(thickness = 0.5.dp, color = colors.separator.copy(alpha = 0.4f))
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 14.dp, vertical = 9.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(8.dp)
                            ) {
                                Row(
                                    modifier = Modifier
                                        .weight(1f)
                                        .clickable {
                                            haptic.light()
                                            onOpenSwarm()
                                        },
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(7.dp)
                                ) {
                                    Icon(
                                        imageVector = Icons.Default.Hub,
                                        contentDescription = null,
                                        tint = when {
                                            hasAttention -> colors.accentOrange
                                            swarmLive -> colors.accentIndigo
                                            else -> colors.textSecondary
                                        },
                                        modifier = Modifier.size(16.dp)
                                    )
                                    Text(
                                        text = "蜂群协作".loc,
                                        color = colors.textPrimary,
                                        fontSize = 13.sp,
                                        fontWeight = FontWeight.Medium,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                    val badgeText = when {
                                        hasAttention -> "!$swarmAttentionCount"
                                        swarmLive && swarmTotalCount > 0 -> "$swarmWorkingCount/$swarmTotalCount"
                                        swarmTotalCount > 0 -> "${"已静默".loc} · $swarmTotalCount"
                                        else -> "已静默".loc
                                    }
                                    val badgeBg = when {
                                        hasAttention -> colors.accentOrange.copy(alpha = 0.14f)
                                        swarmLive -> colors.accentIndigo.copy(alpha = 0.12f)
                                        else -> colors.surfaceVariant
                                    }
                                    val badgeFg = when {
                                        hasAttention -> colors.accentOrange
                                        swarmLive -> colors.accentIndigo
                                        else -> colors.textSecondary
                                    }
                                    Box(
                                        modifier = Modifier
                                            .clip(RoundedCornerShape(999.dp))
                                            .background(badgeBg)
                                            .padding(horizontal = 6.dp, vertical = 1.5.dp)
                                    ) {
                                        Text(
                                            text = badgeText,
                                            color = badgeFg,
                                            fontSize = 10.5.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            maxLines = 1,
                                            softWrap = false,
                                            style = TextStyle(fontFeatureSettings = "tnum")
                                        )
                                    }
                                }

                                if (onToggleSwarmBanner != null) {
                                    Row(
                                        modifier = Modifier
                                            .clip(RoundedCornerShape(999.dp))
                                            .background(
                                                if (isSwarmBannerVisible) colors.surfaceVariant
                                                else colors.accentIndigo.copy(alpha = 0.12f)
                                            )
                                            .clickable {
                                                haptic.light()
                                                onToggleSwarmBanner()
                                            }
                                            .padding(horizontal = 7.dp, vertical = 3.5.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(3.dp)
                                    ) {
                                        Icon(
                                            imageVector = if (isSwarmBannerVisible) Icons.Default.VisibilityOff else Icons.Default.Visibility,
                                            contentDescription = null,
                                            tint = if (isSwarmBannerVisible) colors.textSecondary else colors.accentIndigo,
                                            modifier = Modifier.size(12.dp)
                                        )
                                        Text(
                                            text = if (isSwarmBannerVisible) "藏横幅".loc else "显横幅".loc,
                                            color = if (isSwarmBannerVisible) colors.textSecondary else colors.accentIndigo,
                                            fontSize = 10.5.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            maxLines = 1,
                                            softWrap = false
                                        )
                                    }
                                }

                                Icon(
                                    imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                                    contentDescription = null,
                                    tint = colors.textMuted,
                                    modifier = Modifier
                                        .size(15.dp)
                                        .clickable {
                                            haptic.light()
                                            onOpenSwarm()
                                        }
                                )
                            }
                        }

                        // 4.5. Plugin Sidecar Panels Section (插件面板)
                        if (sidecarLinks.isNotEmpty()) {
                            HorizontalDivider(thickness = 0.5.dp, color = colors.separator.copy(alpha = 0.4f))
                            Column(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 14.dp, vertical = 9.dp),
                                verticalArrangement = Arrangement.spacedBy(6.dp)
                            ) {
                                HubCollapsibleSectionHeader(
                                    title = "插件面板".loc,
                                    count = sidecarLinks.size,
                                    isCollapsed = isSidecarPanelsCollapsed,
                                    onToggle = { isSidecarPanelsCollapsed = !isSidecarPanelsCollapsed }
                                )
                                if (!isSidecarPanelsCollapsed) {
                                    Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                                        sidecarLinks.forEach { item ->
                                            val displayTitle = resolvedLabel(item.label)
                                            Row(
                                                modifier = Modifier
                                                    .fillMaxWidth()
                                                    .clip(RoundedCornerShape(8.dp))
                                                    .clickable {
                                                        haptic.light()
                                                        onOpenSidecarLink(item)
                                                    }
                                                    .padding(vertical = 4.5.dp),
                                                verticalAlignment = Alignment.CenterVertically,
                                                horizontalArrangement = Arrangement.spacedBy(8.dp)
                                            ) {
                                                Icon(
                                                    imageVector = Icons.Default.Public,
                                                    contentDescription = null,
                                                    tint = colors.accentIndigo,
                                                    modifier = Modifier.size(15.dp)
                                                )
                                                Column(modifier = Modifier.weight(1f)) {
                                                    Text(
                                                        text = displayTitle,
                                                        color = colors.textPrimary,
                                                        fontSize = 12.5.sp,
                                                        fontWeight = FontWeight.Medium,
                                                        maxLines = 1,
                                                        overflow = TextOverflow.Ellipsis
                                                    )
                                                    Text(
                                                        text = item.displayPath,
                                                        color = colors.textMuted,
                                                        fontSize = 10.5.sp,
                                                        fontFamily = FontFamily.Monospace,
                                                        maxLines = 1,
                                                        overflow = TextOverflow.Ellipsis
                                                    )
                                                }
                                                Icon(
                                                    imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                                                    contentDescription = null,
                                                    tint = colors.textMuted,
                                                    modifier = Modifier.size(14.dp)
                                                )
                                            }
                                        }
                                    }
                                }
                            }
                        }

                        // 4.6. Local Dev Preview Section (本地预览)
                        if (devPreviewLinks.isNotEmpty()) {
                            HorizontalDivider(thickness = 0.5.dp, color = colors.separator.copy(alpha = 0.4f))
                            Column(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 14.dp, vertical = 9.dp),
                                verticalArrangement = Arrangement.spacedBy(6.dp)
                            ) {
                                HubCollapsibleSectionHeader(
                                    title = "本地预览".loc,
                                    count = devPreviewLinks.size,
                                    isCollapsed = isDevPreviewCollapsed,
                                    onToggle = { isDevPreviewCollapsed = !isDevPreviewCollapsed }
                                )
                                if (!isDevPreviewCollapsed) {
                                    Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                                        devPreviewLinks.forEach { item ->
                                            Row(
                                                modifier = Modifier
                                                    .fillMaxWidth()
                                                    .clip(RoundedCornerShape(8.dp))
                                                    .clickable {
                                                        haptic.light()
                                                        onOpenDevPreview(item)
                                                    }
                                                    .padding(horizontal = 4.dp, vertical = 6.dp),
                                                verticalAlignment = Alignment.CenterVertically,
                                                horizontalArrangement = Arrangement.spacedBy(8.dp)
                                            ) {
                                                Icon(
                                                    imageVector = Icons.Default.Computer,
                                                    contentDescription = null,
                                                    tint = colors.accentIndigo,
                                                    modifier = Modifier.size(15.dp)
                                                )
                                                Column(modifier = Modifier.weight(1f)) {
                                                    Row(
                                                        verticalAlignment = Alignment.CenterVertically,
                                                        horizontalArrangement = Arrangement.spacedBy(5.dp)
                                                    ) {
                                                        Text(
                                                            text = item.title,
                                                            color = colors.textPrimary,
                                                            fontSize = 12.5.sp,
                                                            fontWeight = FontWeight.Medium,
                                                            maxLines = 1,
                                                            overflow = TextOverflow.Ellipsis,
                                                            modifier = Modifier.weight(1f, fill = false)
                                                        )
                                                        if (item.hmrLikely) {
                                                            Text(
                                                                text = "HMR",
                                                                color = Color(0xFF14B8A6),
                                                                fontSize = 9.5.sp,
                                                                fontWeight = FontWeight.SemiBold,
                                                                fontFamily = FontFamily.Monospace,
                                                                modifier = Modifier
                                                                    .clip(RoundedCornerShape(99.dp))
                                                                    .background(Color(0xFF14B8A6).copy(alpha = 0.14f))
                                                                    .padding(horizontal = 5.dp, vertical = 1.dp)
                                                            )
                                                        }
                                                    }
                                                    Text(
                                                        text = item.displayHostPath,
                                                        color = colors.textMuted,
                                                        fontSize = 10.5.sp,
                                                        fontFamily = FontFamily.Monospace,
                                                        maxLines = 1,
                                                        overflow = TextOverflow.Ellipsis
                                                    )
                                                }
                                                Icon(
                                                    imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                                                    contentDescription = null,
                                                    tint = colors.textMuted,
                                                    modifier = Modifier.size(14.dp)
                                                )
                                            }
                                        }
                                    }
                                }
                            }
                        }

                        // 5. Running Tasks / Background Tasks Section (后台任务)
                        if (runningTasks.isNotEmpty() || totalBackgroundTaskBadgeCount > 0) {
                            HorizontalDivider(thickness = 0.5.dp, color = colors.separator.copy(alpha = 0.4f))
                            Column(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 14.dp, vertical = 9.dp),
                                verticalArrangement = Arrangement.spacedBy(6.dp)
                            ) {
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    verticalAlignment = Alignment.CenterVertically
                                ) {
                                    Row(
                                        modifier = Modifier
                                            .clickable { isTasksCollapsed = !isTasksCollapsed }
                                            .padding(vertical = 2.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                                    ) {
                                        Text(
                                            text = "后台任务".loc,
                                            color = colors.textSecondary,
                                            fontSize = 11.5.sp,
                                            fontWeight = FontWeight.SemiBold
                                        )
                                        HubCountCapsule(totalBackgroundTaskBadgeCount)
                                        Icon(
                                            imageVector = if (isTasksCollapsed) Icons.AutoMirrored.Filled.KeyboardArrowRight else Icons.Default.KeyboardArrowDown,
                                            contentDescription = null,
                                            tint = colors.textMuted,
                                            modifier = Modifier.size(14.dp)
                                        )
                                    }
                                    Spacer(modifier = Modifier.weight(1f))
                                    Row(
                                        modifier = Modifier
                                            .clip(RoundedCornerShape(6.dp))
                                            .clickable {
                                                haptic.light()
                                                onOpenBackgroundTasksCenter()
                                            }
                                            .padding(horizontal = 4.dp, vertical = 2.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(2.dp)
                                    ) {
                                        Text(
                                            text = "全部".loc,
                                            color = colors.textSecondary,
                                            fontSize = 11.sp,
                                            fontWeight = FontWeight.Medium
                                        )
                                        Icon(
                                            imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                                            contentDescription = null,
                                            tint = colors.textMuted,
                                            modifier = Modifier.size(13.dp)
                                        )
                                    }
                                }

                                if (!isTasksCollapsed) {
                                    if (runningTasks.isNotEmpty()) {
                                        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                                            runningTasks.forEachIndexed { idx, task ->
                                                val cleanCmd = task.commandLine.ifBlank { task.displayCommand }.trim()
                                                val isCmdExpanded = expandedCommandIds.contains(task.id)
                                                val isCopied = copiedCommandId == task.id
                                                val isLong = cleanCmd.length > 90 || cleanCmd.lines().size > 3
                                                val displayTitle = resolvedLabel(task.displayTitle).ifBlank { "终端命令".loc }

                                                Column(
                                                    modifier = Modifier
                                                        .fillMaxWidth()
                                                        .padding(vertical = 2.dp),
                                                    verticalArrangement = Arrangement.spacedBy(5.dp)
                                                ) {
                                                    Row(
                                                        modifier = Modifier.fillMaxWidth(),
                                                        verticalAlignment = Alignment.CenterVertically,
                                                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                                                    ) {
                                                        Box(
                                                            modifier = Modifier
                                                                .size(6.5.dp)
                                                                .clip(CircleShape)
                                                                .background(if (task.isDaemon) colors.accentIndigo else colors.accentGreen)
                                                        )
                                                        Text(
                                                            text = displayTitle,
                                                            color = colors.textPrimary,
                                                            fontSize = 12.5.sp,
                                                            fontWeight = FontWeight.Medium,
                                                            maxLines = 1,
                                                            overflow = TextOverflow.Ellipsis,
                                                            modifier = Modifier.weight(1f)
                                                        )
                                                        if (!task.isDaemon && onSendTaskToBackground != null) {
                                                            Text(
                                                                text = "转后台".loc,
                                                                color = colors.accentIndigo,
                                                                fontSize = 10.sp,
                                                                fontWeight = FontWeight.SemiBold,
                                                                modifier = Modifier
                                                                    .clip(RoundedCornerShape(6.dp))
                                                                    .background(colors.accentIndigo.copy(alpha = 0.13f))
                                                                    .clickable {
                                                                        haptic.light()
                                                                        onSendTaskToBackground(task)
                                                                    }
                                                                    .padding(horizontal = 6.dp, vertical = 2.5.dp)
                                                            )
                                                        }
                                                        if (task.id.isNotBlank()) {
                                                            val isTermOpen = activeTerminalTaskId == task.id
                                                            Text(
                                                                text = if (isTermOpen) "收起终端".loc else "终端".loc,
                                                                color = colors.accentBlue,
                                                                fontSize = 10.sp,
                                                                fontWeight = FontWeight.Medium,
                                                                modifier = Modifier
                                                                    .clip(RoundedCornerShape(6.dp))
                                                                    .background(colors.accentBlue.copy(alpha = 0.12f))
                                                                    .clickable {
                                                                        haptic.light()
                                                                        terminalLog = ""
                                                                        activeTerminalTaskId = if (isTermOpen) null else task.id
                                                                    }
                                                                    .padding(horizontal = 6.dp, vertical = 2.5.dp)
                                                            )
                                                        }
                                                        // Stop Task button — strictly honors confirmBeforeStop (and always confirms daemons)
                                                        Box(
                                                            modifier = Modifier
                                                                .size(26.dp)
                                                                .clip(CircleShape)
                                                                .semantics {
                                                                    contentDescription = "停止任务".loc
                                                                }
                                                                .clickable(role = Role.Button) {
                                                                    haptic.medium()
                                                                    if (task.isDaemon || confirmBeforeStop) {
                                                                        pendingStopTask = task
                                                                    } else {
                                                                        onStopTask(task)
                                                                    }
                                                                },
                                                            contentAlignment = Alignment.Center
                                                        ) {
                                                            Box(
                                                                modifier = Modifier
                                                                    .size(19.dp)
                                                                    .clip(CircleShape)
                                                                    .background(colors.accentRed.copy(alpha = 0.9f)),
                                                                contentAlignment = Alignment.Center
                                                            ) {
                                                                Box(
                                                                    modifier = Modifier
                                                                        .size(6.5.dp)
                                                                        .clip(RoundedCornerShape(1.5.dp))
                                                                        .background(colors.surface)
                                                                )
                                                            }
                                                        }
                                                    }

                                                    if (cleanCmd.isNotEmpty()) {
                                                        val copyCmdActionLabel = "复制".loc
                                                        Box(
                                                            modifier = Modifier
                                                                .fillMaxWidth()
                                                                .clip(RoundedCornerShape(8.dp))
                                                                .background(colors.surfaceVariant.copy(alpha = 0.75f))
                                                                .pointerInput(task.id, cleanCmd) {
                                                                    detectTapGestures(
                                                                        onLongPress = {
                                                                            haptic.light()
                                                                            clipboard.setText(AnnotatedString(cleanCmd))
                                                                            copiedCommandId = task.id
                                                                        }
                                                                    )
                                                                }
                                                                .padding(horizontal = 8.dp, vertical = 5.dp)
                                                        ) {
                                                            Column(
                                                                modifier = Modifier.fillMaxWidth(),
                                                                verticalArrangement = Arrangement.spacedBy(3.dp)
                                                            ) {
                                                                Text(
                                                                    text = highlightHubCommand(cleanCmd, colors.accentIndigo, colors.textPrimary),
                                                                    fontSize = 10.5.sp,
                                                                    fontFamily = FontFamily.Monospace,
                                                                    maxLines = if (isCmdExpanded) Int.MAX_VALUE else 2,
                                                                    overflow = TextOverflow.Ellipsis,
                                                                    modifier = Modifier.semantics {
                                                                        customActions = listOf(
                                                                            CustomAccessibilityAction(copyCmdActionLabel) {
                                                                                haptic.light()
                                                                                clipboard.setText(AnnotatedString(cleanCmd))
                                                                                copiedCommandId = task.id
                                                                                true
                                                                            }
                                                                        )
                                                                    }
                                                                )
                                                                if (isLong) {
                                                                    Row(
                                                                        modifier = Modifier
                                                                            .clickable(role = Role.Button) {
                                                                                expandedCommandIds = if (isCmdExpanded) {
                                                                                    expandedCommandIds - task.id
                                                                                } else {
                                                                                    expandedCommandIds + task.id
                                                                                }
                                                                            },
                                                                        verticalAlignment = Alignment.CenterVertically,
                                                                        horizontalArrangement = Arrangement.spacedBy(2.dp)
                                                                    ) {
                                                                        Text(
                                                                            text = if (isCmdExpanded) "收起".loc else "展开完整命令".loc,
                                                                            color = colors.accentIndigo,
                                                                            fontSize = 10.sp,
                                                                            fontWeight = FontWeight.Medium
                                                                        )
                                                                        Icon(
                                                                            imageVector = if (isCmdExpanded) Icons.Default.KeyboardArrowUp else Icons.Default.KeyboardArrowDown,
                                                                            contentDescription = null,
                                                                            tint = colors.accentIndigo,
                                                                            modifier = Modifier.size(11.dp)
                                                                        )
                                                                    }
                                                                }
                                                            }

                                                            if (isCopied) {
                                                                Row(
                                                                    modifier = Modifier
                                                                        .align(Alignment.TopEnd)
                                                                        .clip(RoundedCornerShape(999.dp))
                                                                        .background(colors.accentGreen.copy(alpha = 0.92f))
                                                                        .padding(horizontal = 6.dp, vertical = 1.5.dp),
                                                                    verticalAlignment = Alignment.CenterVertically,
                                                                    horizontalArrangement = Arrangement.spacedBy(2.dp)
                                                                ) {
                                                                    Icon(
                                                                        imageVector = Icons.Default.Check,
                                                                        contentDescription = null,
                                                                        tint = Color.White,
                                                                        modifier = Modifier.size(10.dp)
                                                                    )
                                                                    Text(
                                                                        text = "已复制".loc,
                                                                        color = Color.White,
                                                                        fontSize = 9.5.sp,
                                                                        fontWeight = FontWeight.SemiBold
                                                                    )
                                                                }
                                                            }
                                                        }
                                                    }

                                                    if (activeTerminalTaskId == task.id && task.id.isNotBlank()) {
                                                        Column(
                                                            modifier = Modifier
                                                                .fillMaxWidth()
                                                                .clip(RoundedCornerShape(10.dp))
                                                                .background(Color(0xFF121418))
                                                                .padding(8.dp),
                                                            verticalArrangement = Arrangement.spacedBy(6.dp)
                                                        ) {
                                                            if (!liveTerminalTitle.isNullOrBlank()) {
                                                                Row(
                                                                    verticalAlignment = Alignment.CenterVertically,
                                                                    horizontalArrangement = Arrangement.spacedBy(5.dp),
                                                                    modifier = Modifier.fillMaxWidth()
                                                                ) {
                                                                    Icon(
                                                                        imageVector = Icons.Default.Terminal,
                                                                        contentDescription = null,
                                                                        tint = Color(0xFF14B8A6),
                                                                        modifier = Modifier.size(11.dp)
                                                                    )
                                                                    Text(
                                                                        text = liveTerminalTitle.orEmpty(),
                                                                        color = Color(0xFF8BE9FD),
                                                                        fontSize = 10.sp,
                                                                        fontWeight = FontWeight.SemiBold,
                                                                        fontFamily = FontFamily.Monospace,
                                                                        maxLines = 1,
                                                                        overflow = TextOverflow.Ellipsis
                                                                    )
                                                                }
                                                            }
                                                            Text(
                                                                text = terminalLog.ifBlank { "等待终端输出流…".loc },
                                                                color = Color(0xFFE5E5EA),
                                                                fontSize = 10.sp,
                                                                fontFamily = FontFamily.Monospace,
                                                                maxLines = 8
                                                            )
                                                            Row(horizontalArrangement = Arrangement.spacedBy(5.dp)) {
                                                                listOf("y" to "y\n", "n" to "n\n", "Enter" to "\n", "Ctrl+C" to "\u0003").forEach { (lbl, seq) ->
                                                                    Surface(
                                                                        shape = RoundedCornerShape(6.dp),
                                                                        color = Color(0xFF2C2C2E),
                                                                        modifier = Modifier.clickable {
                                                                            coroutineScope.launch {
                                                                                ApiClient.defaultInstance?.sendTerminalInput(task.id, seq, cascadeId)
                                                                            }
                                                                        }
                                                                    ) {
                                                                        Text(
                                                                            text = lbl,
                                                                            color = if (lbl == "Ctrl+C") Color(0xFFFF453A) else Color.White,
                                                                            fontSize = 10.sp,
                                                                            modifier = Modifier.padding(horizontal = 7.dp, vertical = 3.5.dp)
                                                                        )
                                                                    }
                                                                }
                                                            }
                                                            Row(
                                                                verticalAlignment = Alignment.CenterVertically,
                                                                horizontalArrangement = Arrangement.spacedBy(6.dp)
                                                            ) {
                                                                OutlinedTextField(
                                                                    value = terminalInput,
                                                                    onValueChange = { terminalInput = it },
                                                                    placeholder = { Text("输入命令或回答…".loc, fontSize = 10.5.sp, color = Color.Gray) },
                                                                    singleLine = true,
                                                                    textStyle = TextStyle(color = Color.White, fontSize = 10.5.sp, fontFamily = FontFamily.Monospace),
                                                                    modifier = Modifier.weight(1f)
                                                                )
                                                                TextButton(onClick = {
                                                                    val cmdText = terminalInput
                                                                    if (cmdText.isNotEmpty()) {
                                                                        terminalInput = ""
                                                                        coroutineScope.launch {
                                                                            ApiClient.defaultInstance?.sendTerminalInput(task.id, "$cmdText\n", cascadeId)
                                                                        }
                                                                    }
                                                                }) {
                                                                    Text("发送".loc, color = colors.accentBlue, fontSize = 11.sp)
                                                                }
                                                            }
                                                        }
                                                    }
                                                }

                                                if (idx < runningTasks.lastIndex) {
                                                    HorizontalDivider(thickness = 0.5.dp, color = colors.border.copy(alpha = 0.35f))
                                                }
                                            }
                                        }
                                    } else if (globalBackgroundTasksCount > 0) {
                                        Row(
                                            modifier = Modifier
                                                .fillMaxWidth()
                                                .clip(RoundedCornerShape(8.dp))
                                                .clickable {
                                                    haptic.light()
                                                    onOpenBackgroundTasksCenter()
                                                }
                                                .padding(vertical = 4.dp),
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(6.dp)
                                        ) {
                                            Box(
                                                modifier = Modifier
                                                    .size(6.dp)
                                                    .clip(CircleShape)
                                                    .background(colors.accentIndigo)
                                            )
                                            Text(
                                                text = "工作区共有 %d 个后台任务运行中".loc(globalBackgroundTasksCount),
                                                color = colors.textPrimary,
                                                fontSize = 12.sp,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis,
                                                modifier = Modifier.weight(1f)
                                            )
                                            Icon(
                                                imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                                                contentDescription = null,
                                                tint = colors.textMuted,
                                                modifier = Modifier.size(14.dp)
                                            )
                                        }
                                    }
                                }
                            }
                        }

                        // 6. Subagents Section (子智能体 · 运行中 / 已结束分类 + 分页懒加载)
                        if (subagents.isNotEmpty()) {
                            val remainingSubagents = (activeCategorySubagents.size - visibleSubagents.size).coerceAtLeast(0)
                            HorizontalDivider(thickness = 0.5.dp, color = colors.separator.copy(alpha = 0.4f))
                            Column(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 14.dp, vertical = 9.dp),
                                verticalArrangement = Arrangement.spacedBy(6.dp)
                            ) {
                                HubCollapsibleSectionHeader(
                                    title = "子智能体".loc,
                                    count = subagents.size,
                                    isCollapsed = isSubagentsCollapsed,
                                    onToggle = {
                                        userToggledSubagents = true
                                        isSubagentsCollapsed = !isSubagentsCollapsed
                                    }
                                )
                                if (!isSubagentsCollapsed) {
                                    Row(
                                        modifier = Modifier.fillMaxWidth(),
                                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                                        verticalAlignment = Alignment.CenterVertically
                                    ) {
                                        listOf(
                                            Triple(SubagentListCategory.RUNNING, "运行中".loc, runningSubagents.size),
                                            Triple(SubagentListCategory.FINISHED, "已结束".loc, finishedSubagents.size)
                                        ).forEach { (cat, label, count) ->
                                            val selected = effectiveSubagentCategory == cat
                                            val enabled = count > 0 || selected
                                            Row(
                                                modifier = Modifier
                                                    .alpha(if (enabled) 1f else 0.55f)
                                                    .clip(RoundedCornerShape(999.dp))
                                                    .background(
                                                        if (selected) colors.accentIndigo.copy(alpha = 0.13f)
                                                        else colors.surfaceVariant.copy(alpha = 0.85f)
                                                    )
                                                    .then(
                                                        if (enabled) {
                                                            Modifier.clickable {
                                                                haptic.light()
                                                                userSelectedSubagentCategory = true
                                                                subagentCategory = cat
                                                                subagentVisibleLimit = SUBAGENT_INITIAL_PAGE_SIZE
                                                            }
                                                        } else Modifier
                                                    )
                                                    .padding(horizontal = 8.5.dp, vertical = 4.dp),
                                                verticalAlignment = Alignment.CenterVertically,
                                                horizontalArrangement = Arrangement.spacedBy(4.dp)
                                            ) {
                                                if (cat == SubagentListCategory.RUNNING && count > 0) {
                                                    Box(
                                                        modifier = Modifier
                                                            .size(5.5.dp)
                                                            .clip(CircleShape)
                                                            .background(colors.accentGreen)
                                                    )
                                                }
                                                Text(
                                                    text = label,
                                                    color = if (selected) colors.accentIndigo else colors.textSecondary,
                                                    fontSize = 11.sp,
                                                    fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
                                                    maxLines = 1
                                                )
                                                Text(
                                                    text = "$count",
                                                    color = (if (selected) colors.accentIndigo else colors.textSecondary).copy(alpha = if (selected) 0.9f else 0.72f),
                                                    fontSize = 10.sp,
                                                    fontWeight = FontWeight.Bold,
                                                    style = TextStyle(fontFeatureSettings = "tnum")
                                                )
                                            }
                                        }
                                    }

                                    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                                        visibleSubagents.forEachIndexed { idx, item ->
                                            val displayRole = resolvedLabel(item.displayName)
                                            val typeBadge = localizeSubagentTypeBadge(item.typeName, displayRole)
                                            Row(
                                                modifier = Modifier
                                                    .fillMaxWidth()
                                                    .padding(vertical = 3.dp),
                                                verticalAlignment = Alignment.CenterVertically,
                                                horizontalArrangement = Arrangement.spacedBy(8.dp)
                                            ) {
                                                Row(
                                                    modifier = Modifier
                                                        .weight(1f)
                                                        .clip(RoundedCornerShape(8.dp))
                                                        .then(
                                                            if (!item.isGone) {
                                                                Modifier.clickable {
                                                                    haptic.light()
                                                                    onExpandedChange(false)
                                                                    onOpenSubagentDetail(item)
                                                                }
                                                            } else Modifier
                                                        )
                                                        .padding(vertical = 2.dp),
                                                    verticalAlignment = Alignment.CenterVertically,
                                                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                                                ) {
                                                    Box(
                                                        modifier = Modifier
                                                            .size(6.5.dp)
                                                            .clip(CircleShape)
                                                            .background(
                                                                if (item.isRunning) colors.accentGreen
                                                                else colors.textMuted.copy(alpha = 0.5f)
                                                            )
                                                    )
                                                    Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                                                        Row(
                                                            verticalAlignment = Alignment.CenterVertically,
                                                            horizontalArrangement = Arrangement.spacedBy(5.dp)
                                                        ) {
                                                            Text(
                                                                text = displayRole,
                                                                color = if (item.isGone) colors.textSecondary else colors.textPrimary,
                                                                fontSize = 12.5.sp,
                                                                fontWeight = FontWeight.Medium,
                                                                maxLines = 1,
                                                                overflow = TextOverflow.Ellipsis,
                                                                modifier = Modifier.weight(1f, fill = false)
                                                            )
                                                            if (typeBadge != null) {
                                                                Box(
                                                                    modifier = Modifier
                                                                        .clip(RoundedCornerShape(999.dp))
                                                                        .background(colors.surfaceVariant)
                                                                        .padding(horizontal = 5.5.dp, vertical = 1.5.dp)
                                                                ) {
                                                                    Text(
                                                                        text = typeBadge,
                                                                        color = colors.textSecondary,
                                                                        fontSize = 9.5.sp,
                                                                        fontWeight = FontWeight.Medium,
                                                                        maxLines = 1
                                                                    )
                                                                }
                                                            }
                                                        }
                                                        val modelBadge = item.modelBadgeText?.takeIf { it.isNotBlank() }
                                                        val restMeta = buildString {
                                                            append(item.statusText)
                                                            item.stepCount?.takeIf { it > 0 }?.let {
                                                                if (isNotEmpty()) append(" · ")
                                                                append("$it 步".loc)
                                                            }
                                                        }
                                                        if (modelBadge != null || restMeta.isNotEmpty()) {
                                                            Row(
                                                                verticalAlignment = Alignment.CenterVertically,
                                                                horizontalArrangement = Arrangement.spacedBy(4.dp)
                                                            ) {
                                                                if (modelBadge != null) {
                                                                    Text(
                                                                        text = modelBadge,
                                                                        color = colors.accentIndigo,
                                                                        fontSize = 10.5.sp,
                                                                        fontWeight = FontWeight.Medium,
                                                                        maxLines = 1,
                                                                        overflow = TextOverflow.Ellipsis,
                                                                        modifier = Modifier.weight(1f, fill = false)
                                                                    )
                                                                }
                                                                if (modelBadge != null && restMeta.isNotEmpty()) {
                                                                    Text(
                                                                        text = "·",
                                                                        color = colors.textSecondary,
                                                                        fontSize = 10.5.sp
                                                                    )
                                                                }
                                                                if (restMeta.isNotEmpty()) {
                                                                    Text(
                                                                        text = restMeta,
                                                                        color = colors.textSecondary,
                                                                        fontSize = 10.5.sp,
                                                                        maxLines = 1
                                                                    )
                                                                }
                                                            }
                                                        }
                                                    }
                                                    if (!item.isGone) {
                                                        Icon(
                                                            imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                                                            contentDescription = null,
                                                            tint = colors.textMuted,
                                                            modifier = Modifier.size(14.dp)
                                                        )
                                                    }
                                                }

                                                if (item.isRunning && canStopSubagents) {
                                                    Box(
                                                        modifier = Modifier
                                                            .size(26.dp)
                                                            .clip(CircleShape)
                                                            .clickable {
                                                                haptic.medium()
                                                                if (confirmBeforeStop) {
                                                                    pendingStopSubagent = item
                                                                } else {
                                                                    onStopSubagent(item)
                                                                }
                                                            },
                                                        contentAlignment = Alignment.Center
                                                    ) {
                                                        Box(
                                                            modifier = Modifier
                                                                .size(19.dp)
                                                                .clip(CircleShape)
                                                                .background(colors.accentRed.copy(alpha = 0.9f)),
                                                            contentAlignment = Alignment.Center
                                                        ) {
                                                            Box(
                                                                modifier = Modifier
                                                                    .size(6.5.dp)
                                                                    .clip(RoundedCornerShape(1.5.dp))
                                                                    .background(colors.surface)
                                                            )
                                                        }
                                                    }
                                                }
                                            }
                                            if (idx < visibleSubagents.lastIndex) {
                                                HorizontalDivider(thickness = 0.5.dp, color = colors.border.copy(alpha = 0.3f))
                                            }
                                        }
                                    }

                                    if (remainingSubagents > 0 || subagentVisibleLimit > SUBAGENT_INITIAL_PAGE_SIZE) {
                                        Row(
                                            modifier = Modifier.padding(top = 4.dp),
                                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                                            verticalAlignment = Alignment.CenterVertically
                                        ) {
                                            if (remainingSubagents > 0) {
                                                Text(
                                                    text = "${"加载更多".loc} ($remainingSubagents)",
                                                    color = colors.accentIndigo,
                                                    fontSize = 11.sp,
                                                    fontWeight = FontWeight.Medium,
                                                    style = TextStyle(fontFeatureSettings = "tnum"),
                                                    modifier = Modifier
                                                        .clip(RoundedCornerShape(999.dp))
                                                        .background(colors.accentIndigo.copy(alpha = 0.11f))
                                                        .clickable {
                                                            haptic.light()
                                                            subagentVisibleLimit = nextSubagentVisibleLimit(
                                                                current = subagentVisibleLimit,
                                                                total = activeCategorySubagents.size
                                                            )
                                                        }
                                                        .padding(horizontal = 9.dp, vertical = 4.dp)
                                                )
                                            }
                                            if (subagentVisibleLimit > SUBAGENT_INITIAL_PAGE_SIZE) {
                                                Text(
                                                    text = "收起".loc,
                                                    color = colors.textSecondary,
                                                    fontSize = 11.sp,
                                                    fontWeight = FontWeight.Medium,
                                                    modifier = Modifier
                                                        .clip(RoundedCornerShape(999.dp))
                                                        .background(colors.surfaceVariant)
                                                        .clickable {
                                                            haptic.light()
                                                            subagentVisibleLimit = SUBAGENT_INITIAL_PAGE_SIZE
                                                        }
                                                        .padding(horizontal = 8.dp, vertical = 4.dp)
                                                )
                                            }
                                        }
                                    }
                                }
                            }
                        }

                        // 7. Side Questions Section (旁路提问)
                        if (!isDraftConversation) {
                            HorizontalDivider(thickness = 0.5.dp, color = colors.separator.copy(alpha = 0.4f))
                            Column(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 14.dp, vertical = 9.dp),
                                verticalArrangement = Arrangement.spacedBy(6.dp)
                            ) {
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    verticalAlignment = Alignment.CenterVertically
                                ) {
                                    Row(
                                        modifier = Modifier
                                            .clickable {
                                                if (sideQuestions.isNotEmpty()) {
                                                    isSideQuestionsCollapsed = !isSideQuestionsCollapsed
                                                } else {
                                                    onStartSideQuestion()
                                                }
                                            }
                                            .padding(vertical = 2.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                                    ) {
                                        Text(
                                            text = "旁路提问".loc,
                                            color = colors.textSecondary,
                                            fontSize = 11.5.sp,
                                            fontWeight = FontWeight.SemiBold
                                        )
                                        if (sideQuestions.isNotEmpty()) {
                                            HubCountCapsule(sideQuestions.size)
                                            Icon(
                                                imageVector = if (isSideQuestionsCollapsed) Icons.AutoMirrored.Filled.KeyboardArrowRight else Icons.Default.KeyboardArrowDown,
                                                contentDescription = null,
                                                tint = colors.textMuted,
                                                modifier = Modifier.size(14.dp)
                                            )
                                        }
                                    }
                                    Spacer(modifier = Modifier.weight(1f))
                                    Row(
                                        modifier = Modifier
                                            .clip(RoundedCornerShape(999.dp))
                                            .background(colors.accentIndigo.copy(alpha = 0.11f))
                                            .clickable {
                                                haptic.light()
                                                onStartSideQuestion()
                                            }
                                            .padding(horizontal = 7.dp, vertical = 3.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(2.dp)
                                    ) {
                                        Icon(
                                            imageVector = Icons.Default.Add,
                                            contentDescription = null,
                                            tint = colors.accentIndigo,
                                            modifier = Modifier.size(11.dp)
                                        )
                                        Text(
                                            text = "新建".loc,
                                            color = colors.accentIndigo,
                                            fontSize = 11.sp,
                                            fontWeight = FontWeight.Medium
                                        )
                                    }
                                }

                                if (sideQuestions.isNotEmpty() && !isSideQuestionsCollapsed) {
                                    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                                        sideQuestions.forEachIndexed { idx, sq ->
                                            val label = resolvedLabel(sq.displayTitle)
                                            Row(
                                                modifier = Modifier
                                                    .fillMaxWidth()
                                                    .clip(RoundedCornerShape(8.dp))
                                                    .clickable {
                                                        haptic.light()
                                                        onOpenSideQuestion(sq.cascadeId, sq.displayTitle)
                                                    }
                                                    .padding(vertical = 4.dp),
                                                verticalAlignment = Alignment.CenterVertically,
                                                horizontalArrangement = Arrangement.spacedBy(8.dp)
                                            ) {
                                                Box(
                                                    modifier = Modifier
                                                        .size(6.dp)
                                                        .clip(CircleShape)
                                                        .background(
                                                            when {
                                                                sq.isRunning -> colors.accentGreen
                                                                sq.isError -> colors.accentRed
                                                                else -> colors.accentIndigo.copy(alpha = 0.65f)
                                                            }
                                                        )
                                                )
                                                Text(
                                                    text = label,
                                                    color = colors.textPrimary,
                                                    fontSize = 12.5.sp,
                                                    fontWeight = FontWeight.Medium,
                                                    maxLines = 1,
                                                    overflow = TextOverflow.Ellipsis,
                                                    modifier = Modifier.weight(1f)
                                                )
                                                Icon(
                                                    imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                                                    contentDescription = null,
                                                    tint = colors.textMuted,
                                                    modifier = Modifier.size(14.dp)
                                                )
                                            }
                                            if (idx < sideQuestions.lastIndex) {
                                                HorizontalDivider(thickness = 0.5.dp, color = colors.border.copy(alpha = 0.3f))
                                            }
                                        }
                                    }
                                }
                            }
                        }

                        // 8. Deliverables / Artifacts Section (产物)
                        if (deliverables.isNotEmpty()) {
                            HorizontalDivider(thickness = 0.5.dp, color = colors.separator.copy(alpha = 0.4f))
                            Column(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 14.dp, vertical = 9.dp),
                                verticalArrangement = Arrangement.spacedBy(6.dp)
                            ) {
                                HubCollapsibleSectionHeader(
                                    title = "产物".loc,
                                    count = deliverables.size,
                                    isCollapsed = isDeliverablesCollapsed,
                                    onToggle = { isDeliverablesCollapsed = !isDeliverablesCollapsed }
                                )
                                if (!isDeliverablesCollapsed) {
                                    Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                                        deliverables.forEach { art ->
                                            val isVid = FileIconResolver.isVideo(art.uri) || FileIconResolver.isVideo(art.title)
                                            val rawTitle = art.title.ifBlank { "文档详情".loc }
                                            val displayTitle = resolvedLabel(rawTitle)
                                            Row(
                                                modifier = Modifier
                                                    .fillMaxWidth()
                                                    .clip(RoundedCornerShape(8.dp))
                                                    .clickable {
                                                        haptic.light()
                                                        onOpenDeliverable(art.uri, rawTitle)
                                                    }
                                                    .padding(vertical = 5.dp),
                                                verticalAlignment = Alignment.CenterVertically,
                                                horizontalArrangement = Arrangement.spacedBy(8.dp)
                                            ) {
                                                Icon(
                                                    imageVector = if (isVid) Icons.Default.Movie else Icons.Default.Description,
                                                    contentDescription = null,
                                                    tint = colors.textSecondary,
                                                    modifier = Modifier.size(15.dp)
                                                )
                                                Text(
                                                    text = displayTitle,
                                                    color = colors.textPrimary,
                                                    fontSize = 12.5.sp,
                                                    fontWeight = FontWeight.Medium,
                                                    maxLines = 1,
                                                    overflow = TextOverflow.Ellipsis,
                                                    modifier = Modifier.weight(1f)
                                                )
                                                Icon(
                                                    imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                                                    contentDescription = null,
                                                    tint = colors.textMuted,
                                                    modifier = Modifier.size(14.dp)
                                                )
                                            }
                                        }
                                    }
                                }
                            }
                        }

                        Spacer(modifier = Modifier.height(4.dp))
                    }
                }
            }
        }
    }

    // Confirmation Dialog for Stopping Task (honoring confirmBeforeStop + daemon protection)
    pendingStopTask?.let { task ->
        val title = resolvedLabel(task.displayTitle)
        AlertDialog(
            onDismissRequest = { pendingStopTask = null },
            containerColor = colors.surface,
            title = {
                Text(
                    text = if (task.isDaemon) "停止常驻服务？".loc else "停止后台任务？".loc,
                    fontWeight = FontWeight.Bold
                )
            },
            text = {
                Text(
                    text = if (task.isDaemon) {
                        "「%s」为常驻服务任务，终止后对应本地端口或开发服务将下线。".loc(title)
                    } else {
                        "确定要终止「%s」吗？".loc(title)
                    },
                    fontSize = 13.5.sp,
                    color = colors.textSecondary
                )
            },
            confirmButton = {
                Button(
                    onClick = {
                        pendingStopTask = null
                        onStopTask(task)
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = colors.accentRed)
                ) {
                    Text(if (task.isDaemon) "停止服务".loc else "确认停止".loc)
                }
            },
            dismissButton = {
                TextButton(onClick = { pendingStopTask = null }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            }
        )
    }

    // Confirmation Dialog for Stopping Subagent (honoring confirmBeforeStop)
    pendingStopSubagent?.let { item ->
        val name = resolvedLabel(item.displayName)
        AlertDialog(
            onDismissRequest = { pendingStopSubagent = null },
            containerColor = colors.surface,
            title = { Text("关停子代理？".loc, fontWeight = FontWeight.Bold) },
            text = {
                Text(
                    text = "「%s」正在进行的工作会被中断，已完成的内容会保留。".loc(name),
                    fontSize = 13.5.sp,
                    color = colors.textSecondary
                )
            },
            confirmButton = {
                Button(
                    onClick = {
                        pendingStopSubagent = null
                        onStopSubagent(item)
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = colors.accentRed)
                ) {
                    Text("关停".loc)
                }
            },
            dismissButton = {
                TextButton(onClick = { pendingStopSubagent = null }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            }
        )
    }
}

@Composable
private fun HubQuickActionRow(
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    label: String,
    enabled: Boolean,
    onClick: () -> Unit
) {
    val colors = AntigravityTheme.colors
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(9.dp))
            .clickable(enabled = enabled, onClick = onClick)
            .padding(horizontal = 8.dp, vertical = 7.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(9.dp)
    ) {
        Icon(
            imageVector = icon,
            contentDescription = null,
            tint = colors.textSecondary,
            modifier = Modifier.size(16.dp)
        )
        Text(
            text = label,
            color = if (enabled) colors.textPrimary else colors.textMuted,
            fontSize = 13.5.sp,
            fontWeight = FontWeight.Medium,
            modifier = Modifier.weight(1f)
        )
        Icon(
            imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
            contentDescription = null,
            tint = colors.textMuted.copy(alpha = 0.7f),
            modifier = Modifier.size(15.dp)
        )
    }
}

@Composable
private fun HubCountCapsule(count: Int) {
    val colors = AntigravityTheme.colors
    Box(
        modifier = Modifier
            .clip(RoundedCornerShape(999.dp))
            .background(colors.surfaceVariant)
            .padding(horizontal = 6.dp, vertical = 1.5.dp)
    ) {
        Text(
            text = "$count",
            color = colors.textSecondary,
            fontSize = 10.5.sp,
            fontWeight = FontWeight.Bold,
            style = TextStyle(fontFeatureSettings = "tnum")
        )
    }
}

@Composable
private fun HubCollapsibleSectionHeader(
    title: String,
    count: Int,
    isCollapsed: Boolean,
    onToggle: () -> Unit
) {
    val colors = AntigravityTheme.colors
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clickable(onClick = onToggle)
            .padding(vertical = 2.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(6.dp)
    ) {
        Text(
            text = title,
            color = colors.textSecondary,
            fontSize = 11.5.sp,
            fontWeight = FontWeight.SemiBold
        )
        HubCountCapsule(count)
        Spacer(modifier = Modifier.weight(1f))
        Icon(
            imageVector = if (isCollapsed) Icons.AutoMirrored.Filled.KeyboardArrowRight else Icons.Default.KeyboardArrowDown,
            contentDescription = null,
            tint = colors.textMuted,
            modifier = Modifier.size(14.dp)
        )
    }
}

private fun highlightHubCommand(command: String, accentColor: Color, defaultTextColor: Color): AnnotatedString {
    return buildAnnotatedString {
        withStyle(SpanStyle(color = Color(0xFF4CAF50), fontWeight = FontWeight.Bold)) {
            append("$ ")
        }
        val parts = command.split(" ")
        var isFirstWord = true
        parts.forEachIndexed { idx, part ->
            if (idx > 0) append(" ")
            when {
                part.startsWith("-") -> {
                    withStyle(SpanStyle(color = Color(0xFFFF9800))) {
                        append(part)
                    }
                }
                part in listOf("&&", "||", "|", ";") -> {
                    withStyle(SpanStyle(color = Color(0xFF38BDF8))) {
                        append(part)
                    }
                    isFirstWord = true
                }
                isFirstWord && part.isNotEmpty() -> {
                    withStyle(SpanStyle(color = accentColor, fontWeight = FontWeight.SemiBold)) {
                        append(part)
                    }
                    isFirstWord = false
                }
                else -> {
                    withStyle(SpanStyle(color = defaultTextColor.copy(alpha = 0.85f))) {
                        append(part)
                    }
                }
            }
        }
    }
}
