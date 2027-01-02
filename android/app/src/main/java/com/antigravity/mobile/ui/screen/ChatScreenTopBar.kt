package com.antigravity.mobile.ui.screen

import com.antigravity.mobile.ui.util.loc
import androidx.compose.ui.semantics.Role
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.withTimeoutOrNull
import androidx.compose.runtime.snapshotFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.IntentSenderRequest
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.animateContentSize
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.animation.core.*
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.CallSplit
import androidx.compose.material.icons.automirrored.filled.MenuOpen
import androidx.compose.material.icons.automirrored.filled.OpenInNew
import androidx.compose.material.icons.automirrored.filled.ViewSidebar
import androidx.compose.material.icons.filled.AddComment
import androidx.compose.material.icons.filled.ArrowUpward
import androidx.compose.material.icons.filled.AttachFile
import androidx.compose.material.icons.filled.AutoAwesome
import androidx.compose.material.icons.filled.Bolt
import androidx.compose.material.icons.filled.Build
import androidx.compose.material.icons.filled.CallEnd
import androidx.compose.material.icons.filled.CallSplit
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.CloseFullscreen
import androidx.compose.material.icons.filled.CloudDownload
import androidx.compose.material.icons.filled.ContentCopy
import androidx.compose.material.icons.filled.Extension
import androidx.compose.material.icons.filled.GraphicEq
import androidx.compose.material.icons.filled.Hub
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.KeyboardHide
import androidx.compose.material.icons.filled.LinearScale
import androidx.compose.material.icons.filled.Menu
import androidx.compose.material.icons.filled.Mic
import androidx.compose.material.icons.filled.OpenInFull
import androidx.compose.material.icons.filled.Shield
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Terminal
import androidx.compose.material.icons.filled.ViewSidebar
import androidx.compose.material.icons.filled.Visibility
import androidx.compose.material.icons.filled.VisibilityOff
import androidx.compose.material.icons.filled.Warning
import com.antigravity.mobile.data.model.ConversationTurnBuilder
import com.antigravity.mobile.data.model.hasBlockingTasks
import com.antigravity.mobile.ui.components.ConversationNavigatorSheet
import androidx.compose.material3.*
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.material3.pulltorefresh.rememberPullToRefreshState
import androidx.compose.runtime.*
import androidx.compose.material.icons.automirrored.outlined.LiveHelp
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import android.net.Uri
import com.antigravity.mobile.ui.util.rememberHaptic
import com.antigravity.mobile.ui.util.DocumentScannerHelper
import com.google.mlkit.vision.documentscanner.GmsDocumentScannerOptions
import com.google.mlkit.vision.documentscanner.GmsDocumentScanning
import com.google.mlkit.vision.documentscanner.GmsDocumentScanningResult
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.draw.scale
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInRoot
import androidx.compose.ui.layout.positionInWindow
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.input.pointer.positionChange
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.LocalLifecycleOwner
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.platform.LocalTextToolbar
import androidx.compose.ui.platform.LocalView
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.input.TextFieldValue
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import java.net.URLDecoder

import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.ui.components.*
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.viewmodel.ChatViewModel
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import coil.compose.SubcomposeAsyncImage
import coil.request.ImageRequest
import com.antigravity.mobile.ui.viewmodel.addEditedImage
import com.antigravity.mobile.ui.viewmodel.addImagesFromUris
import com.antigravity.mobile.ui.viewmodel.replaceDraftImage
import com.antigravity.mobile.ui.viewmodel.cancelExecution
import com.antigravity.mobile.ui.viewmodel.clearSlashCommands
import com.antigravity.mobile.ui.viewmodel.removeSlashCommand
import com.antigravity.mobile.ui.viewmodel.stripTrailingSlashQuery
import com.antigravity.mobile.ui.viewmodel.appendWorkflowTemplate
import com.antigravity.mobile.ui.viewmodel.ensureSlashCommands
import com.antigravity.mobile.ui.viewmodel.selectSlashCommand
import com.antigravity.mobile.ui.viewmodel.closeChangesSheet
import com.antigravity.mobile.ui.viewmodel.closeGitSheet
import com.antigravity.mobile.ui.viewmodel.commitGit
import com.antigravity.mobile.ui.viewmodel.delegateCommitToAgent
import com.antigravity.mobile.ui.viewmodel.openChangesSheet
import com.antigravity.mobile.ui.viewmodel.loadMoreCascadeChanges
import com.antigravity.mobile.ui.viewmodel.openGitSheet
import com.antigravity.mobile.ui.viewmodel.refreshActionAvailability
import com.antigravity.mobile.ui.viewmodel.refreshChapterTitles
import com.antigravity.mobile.ui.viewmodel.refreshGitStatus
import com.antigravity.mobile.ui.viewmodel.retryGitPush
import com.antigravity.mobile.ui.viewmodel.confirmUndo
import com.antigravity.mobile.ui.viewmodel.deleteQueuedMessage
import com.antigravity.mobile.ui.viewmodel.downloadAndPreviewDocument
import androidx.compose.ui.zIndex
import com.antigravity.mobile.ui.viewmodel.editQueuedMessage
import com.antigravity.mobile.ui.viewmodel.setQueueDeliveryMode
import com.antigravity.mobile.ui.viewmodel.toggleQueueDeliveryMode
import com.antigravity.mobile.ui.viewmodel.initSession
import com.antigravity.mobile.ui.viewmodel.dismissCurrentAttention
import com.antigravity.mobile.ui.viewmodel.loadMessagesThrough
import com.antigravity.mobile.ui.viewmodel.loadOlderMessages
import com.antigravity.mobile.ui.viewmodel.openAttachmentImageViewer
import com.antigravity.mobile.ui.viewmodel.openMarkdownViewer
import com.antigravity.mobile.ui.viewmodel.proceedArtifact
import com.antigravity.mobile.ui.viewmodel.refresh
import com.antigravity.mobile.ui.viewmodel.retryLiveSync
import com.antigravity.mobile.ui.viewmodel.removeImage
import com.antigravity.mobile.ui.viewmodel.removeFile
import com.antigravity.mobile.ui.viewmodel.retryFileUpload
import com.antigravity.mobile.ui.viewmodel.addAttachmentsFromUris
import com.antigravity.mobile.ui.viewmodel.confirmCompressOversizedVideos
import com.antigravity.mobile.ui.viewmodel.consumeAttachmentNotice
import com.antigravity.mobile.ui.viewmodel.dismissOversizedVideos
import com.antigravity.mobile.ui.components.AttachmentPickerSheet
import com.antigravity.mobile.ui.components.AttachmentFileChip
import com.antigravity.mobile.ui.components.AudioRecordingCard
import com.antigravity.mobile.ui.components.ComposerContextAttachmentsBar
import com.antigravity.mobile.ui.components.ContextMentionPicker
import com.antigravity.mobile.ui.viewmodel.addQuote
import com.antigravity.mobile.ui.components.VoiceCallCard
import com.antigravity.mobile.ui.components.VoiceTroubleshootBubble
import com.antigravity.mobile.ui.util.AudioRecorderManager
import com.antigravity.mobile.ui.util.VoiceCallManager
import com.antigravity.mobile.ui.viewmodel.bindVoiceCascadeId
import com.antigravity.mobile.ui.viewmodel.refreshAfterVoiceCall
import com.antigravity.mobile.ui.viewmodel.ensureCascadeForVoiceCall
import com.antigravity.mobile.ui.viewmodel.requestUndo
import com.antigravity.mobile.ui.viewmodel.retryLoadMessages
import com.antigravity.mobile.ui.viewmodel.saveDraftFor
import com.antigravity.mobile.ui.viewmodel.sendAllQueuedMergedNow
import com.antigravity.mobile.ui.viewmodel.sendQueuedMessageNow
import com.antigravity.mobile.ui.viewmodel.skipInteraction
import com.antigravity.mobile.ui.viewmodel.stopSubagent
import com.antigravity.mobile.ui.viewmodel.stopTask
import com.antigravity.mobile.ui.viewmodel.submitInteraction
import com.antigravity.mobile.ui.viewmodel.updateGlobalBackgroundTasks
import com.antigravity.mobile.ui.viewmodel.addContextMention
import com.antigravity.mobile.ui.viewmodel.closeMentionPicker
import com.antigravity.mobile.ui.viewmodel.forkConversationAt
import com.antigravity.mobile.ui.viewmodel.openMentionPicker
import com.antigravity.mobile.ui.viewmodel.prepareSession
import com.antigravity.mobile.ui.viewmodel.refreshPermissionSettings
import com.antigravity.mobile.ui.viewmodel.refreshProjectTrust
import com.antigravity.mobile.ui.viewmodel.removeContextMention
import com.antigravity.mobile.ui.viewmodel.searchContextMentions
import com.antigravity.mobile.ui.viewmodel.sendTaskToBackground
import com.antigravity.mobile.ui.viewmodel.trustCurrentProject
import com.antigravity.mobile.ui.viewmodel.checkFilesReadyForBtw
import com.antigravity.mobile.ui.viewmodel.consumeDraftForBtw
import com.antigravity.mobile.ui.viewmodel.restoreDraftForBtw
import com.antigravity.mobile.ui.viewmodel.startBtwAndOpen
import com.antigravity.mobile.ui.viewmodel.insertConclusionIntoParent
import com.antigravity.mobile.ui.viewmodel.promoteSideQuestionToStandalone
import com.antigravity.mobile.ui.viewmodel.setConversationPermissionMode
import com.antigravity.mobile.ui.viewmodel.setPermissionPreset
import com.antigravity.mobile.ui.components.BranchOriginBanner
import com.antigravity.mobile.ui.components.BranchForkDivider
import com.antigravity.mobile.ui.components.DraftConflictBanner
import com.antigravity.mobile.ui.components.SideQuestionInlineCardsSection


@OptIn(ExperimentalMaterial3Api::class, ExperimentalFoundationApi::class)
@Composable
internal fun ChatScreenUiHost.ChatScreenTopBar() {
            Surface(
                color = colors.background,
                contentColor = colors.textPrimary,
                modifier = Modifier
                    .fillMaxWidth()
                    .clickable(
                        interactionSource = remember { androidx.compose.foundation.interaction.MutableInteractionSource() },
                        indication = null
                    ) { focusManager.clearFocus() }
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .statusBarsPadding()
                        .heightIn(min = 64.dp)
                        .padding(horizontal = 4.dp, vertical = 6.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    if (isSplitDetail && onToggleSidebar != null) {
                        IconButton(onClick = {
                            haptic.light()
                            onToggleSidebar()
                        }) {
                            Icon(
                                imageVector = if (isSidebarVisible) {
                                    Icons.AutoMirrored.Filled.MenuOpen
                                } else {
                                    Icons.Default.Menu
                                },
                                contentDescription = if (isSidebarVisible) "收起侧边栏".loc else "展开侧边栏".loc,
                                tint = colors.accentIndigo
                            )
                        }
                    } else {
                        IconButton(onClick = handleBackNavigation) {
                            Icon(
                                imageVector = Icons.AutoMirrored.Filled.ArrowBack,
                                contentDescription = "返回".loc,
                                tint = colors.accentIndigo
                            )
                        }
                    }

                    Box(
                        modifier = Modifier
                            .weight(1f)
                            .padding(horizontal = 4.dp),
                        contentAlignment = Alignment.CenterStart
                    ) {
                        val branchOrigin = uiState.branchOrigin
                        if (branchOrigin != null && branchOrigin.isSideQuestion) {
                            val isSide = branchOrigin.isSideQuestion
                            Column {
                                Text(
                                    text = uiState.title,
                                    fontWeight = FontWeight.SemiBold,
                                    fontSize = 15.sp,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    color = colors.textPrimary
                                )
                                Spacer(modifier = Modifier.height(2.dp))
                                com.antigravity.mobile.ui.theme.ProvideCappedFontScale(1.3f) {
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                                    ) {
                                        Row(
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(3.dp),
                                            modifier = Modifier
                                                .clip(RoundedCornerShape(10.dp))
                                                .background(colors.accentIndigo.copy(alpha = 0.11f))
                                                .clickable {
                                                    if (branchOrigin.parentCascadeId.isNotBlank()) {
                                                        haptic.light()
                                                        onOpenConversation(branchOrigin.parentCascadeId, branchOrigin.parentTitle.orEmpty())
                                                    }
                                                }
                                                .padding(horizontal = 7.dp, vertical = 1.5.dp)
                                        ) {
                                            Icon(
                                                imageVector = if (isSide) Icons.AutoMirrored.Outlined.LiveHelp else Icons.AutoMirrored.Filled.CallSplit,
                                                contentDescription = null,
                                                tint = colors.accentIndigo,
                                                modifier = Modifier.size(11.dp)
                                            )
                                            val parentTitleText = branchOrigin.parentTitle?.trim().orEmpty()
                                            Text(
                                                text = when {
                                                    isSide && parentTitleText.isNotEmpty() -> "主对话 · %s".loc(parentTitleText)
                                                    isSide -> "旁路提问 · 回主会话".loc
                                                    parentTitleText.isNotEmpty() -> "分叉自 · %s".loc(parentTitleText)
                                                    else -> "返回原会话".loc
                                                },
                                                fontSize = 10.sp,
                                                fontWeight = FontWeight.SemiBold,
                                                color = colors.accentIndigo,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis
                                            )
                                        }
                                    }
                                }
                            }
                        } else if (turns.size >= 2) {
                            Column(
                                modifier = Modifier.clickable(
                                    interactionSource = remember { androidx.compose.foundation.interaction.MutableInteractionSource() },
                                    indication = null
                                ) {
                                    haptic.light()
                                    showNavigatorSheet = true
                                }
                            ) {
                                Text(
                                    text = uiState.title,
                                    fontWeight = FontWeight.SemiBold,
                                    fontSize = 15.sp,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    color = colors.textPrimary
                                )
                                Spacer(modifier = Modifier.height(2.dp))
                                com.antigravity.mobile.ui.theme.ProvideCappedFontScale(1.3f) {
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                                    ) {
                                        Row(
                                            verticalAlignment = Alignment.CenterVertically,
                                            modifier = Modifier
                                                .clip(RoundedCornerShape(10.dp))
                                                .background(colors.accentIndigo.copy(alpha = 0.09f))
                                                .padding(horizontal = 6.dp, vertical = 1.5.dp)
                                        ) {
                                            Text(
                                                text = "第 %1\$d/%2\$d 轮".loc(currentTurnIndex, turns.size),
                                                fontSize = 10.sp,
                                                fontWeight = FontWeight.SemiBold,
                                                color = colors.accentIndigo,
                                                maxLines = 1,
                                                softWrap = false
                                            )
                                            Spacer(modifier = Modifier.width(2.dp))
                                            Icon(
                                                imageVector = Icons.Default.KeyboardArrowDown,
                                                contentDescription = null,
                                                tint = colors.accentIndigo,
                                                modifier = Modifier.size(11.dp)
                                            )
                                        }
                                        if (shouldShowRealtimeContext) {
                                            ContextRingCapsule(
                                                meter = uiState.contextMeter,
                                                isRunning = isSessionRunning,
                                                hasPendingInteraction = hasPendingApproval,
                                                onClick = {
                                                    haptic.light()
                                                    showContextAuditSheet = true
                                                }
                                            )
                                        }
                                    }
                                }
                            }
                        } else {
                            Column {
                                Text(
                                    text = uiState.title,
                                    fontWeight = FontWeight.SemiBold,
                                    fontSize = 16.sp,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    color = colors.textPrimary
                                )
                                if (shouldShowRealtimeContext && uiState.contextMeter != null) {
                                    Spacer(modifier = Modifier.height(2.dp))
                                    com.antigravity.mobile.ui.theme.ProvideCappedFontScale(1.3f) {
                                        ContextRingCapsule(
                                            meter = uiState.contextMeter,
                                            isRunning = isSessionRunning,
                                            hasPendingInteraction = hasPendingApproval,
                                            onClick = {
                                                haptic.light()
                                                showContextAuditSheet = true
                                            }
                                        )
                                    }
                                }
                            }
                        }
                    }

                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.End
                    ) {
                        val hasAnyBgTasks = uiState.runningTasks.isNotEmpty() || uiState.globalBackgroundTasks.isNotEmpty()
                        val isReadOnlySubagent = !uiState.parentConversationId.isNullOrBlank()
                    LaunchedEffect(
                        cascadeId,
                        isReadOnlySubagent,
                        shownModelTipThisVisit,
                        toolsButtonBoundsInRoot.width > 0f,
                        showPermissionMenu,
                        showMcpSkillsSheet,
                        showAttachmentSheet,
                        isOverviewHubExpanded,
                        isInputExpanded,
                        uiState.pendingInteraction != null
                    ) {
                        if (showPermissionMenu || showMcpSkillsSheet || showAttachmentSheet || isOverviewHubExpanded || isInputExpanded || uiState.pendingInteraction != null || isReadOnlySubagent) {
                            showToolsPermissionTip = false
                            return@LaunchedEffect
                        }
                        if (toolsButtonBoundsInRoot.width <= 0f) return@LaunchedEffect
                        val canShowInitially = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
                            com.antigravity.mobile.data.service.DiscoveryTooltipManager.canShowChatToolsPermissionTip(
                                context = context,
                                shownModelTipThisVisit = shownModelTipThisVisit
                            )
                        }
                        if (!canShowInitially) {
                            return@LaunchedEffect
                        }
                        kotlinx.coroutines.delay(1100L)
                        if (showPermissionMenu || showMcpSkillsSheet || showAttachmentSheet || isOverviewHubExpanded || isInputExpanded || uiState.pendingInteraction != null || isReadOnlySubagent) {
                            return@LaunchedEffect
                        }
                        val canShowNow = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
                            com.antigravity.mobile.data.service.DiscoveryTooltipManager.canShowChatToolsPermissionTip(
                                context = context,
                                shownModelTipThisVisit = shownModelTipThisVisit
                            )
                        }
                        if (canShowNow) {
                            kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
                                com.antigravity.mobile.data.service.DiscoveryTooltipManager.markChatToolsPermissionTipSeen(
                                    context = context,
                                    markSessionShown = true
                                )
                            }
                            showToolsPermissionTip = true
                            kotlinx.coroutines.delay(5500L)
                            showToolsPermissionTip = false
                        }
                    }
                    val activeTasksCount = uiState.runningTasks.size
                    val activeSubagentsCount = uiState.subagents.count { it.isRunning }
                    val totalActiveTasksAndSubs = activeTasksCount + activeSubagentsCount
                    val swarmBrief = uiState.swarmBrief
                    val hasLiveSwarm = swarmBrief?.isLive == true
                    val showCompactTopBarBadge = useTopBarTaskBadge && !isOverviewHubExpanded && totalActiveTasksAndSubs > 0
                    val showCompactSwarmBadge = useTopBarTaskBadge && !isOverviewHubExpanded &&
                        !showCompactTopBarBadge && hasLiveSwarm && isSwarmBannerHidden
                    val showAnyCompactTopBarBadge = showCompactTopBarBadge || showCompactSwarmBadge
                    val topBarBadgeDescription = when {
                        activeTasksCount > 0 && activeSubagentsCount > 0 ->
                            "终端 %1\$d · 子智能体 %2\$d".loc(activeTasksCount, activeSubagentsCount)
                        activeTasksCount > 0 ->
                            "终端运行 %d".loc(activeTasksCount)
                        activeSubagentsCount > 0 ->
                            "子智能体 %d".loc(activeSubagentsCount)
                        showCompactSwarmBadge -> "蜂群协作".loc
                        else -> "打开会话概览".loc
                    }
                    Box {
                        val openPermissionMenu: () -> Unit = {
                            showToolsPermissionTip = false
                            com.antigravity.mobile.data.service.DiscoveryTooltipManager.markChatToolsPermissionTipSeen(context)
                            haptic.medium()
                            showPermissionMenu = true
                        }
                        Box(
                            modifier = Modifier
                                .heightIn(min = 40.dp)
                                .widthIn(min = 40.dp)
                                .padding(end = if (showAnyCompactTopBarBadge) 4.dp else 0.dp)
                                .animateContentSize()
                                .onGloballyPositioned { coords ->
                                    val rect = coords.boundsInRoot()
                                    if (rect.width > 0f && (kotlin.math.abs(toolsButtonBoundsInRoot.left - rect.left) > 1f || kotlin.math.abs(toolsButtonBoundsInRoot.top - rect.top) > 1f)) {
                                        toolsButtonBoundsInRoot = rect
                                    }
                                }
                                .clip(CircleShape)
                                .combinedClickable(
                                    role = Role.Button,
                                    onLongClickLabel = "Agent 权限模式".loc,
                                    onClick = {
                                        showToolsPermissionTip = false
                                        haptic.light()
                                        if (useFloatingOverviewHub) {
                                            dismissKeyboard()
                                            isOverviewHubExpanded = !isOverviewHubExpanded
                                        } else {
                                            showMcpSkillsSheet = true
                                        }
                                    },
                                    onLongClick = openPermissionMenu
                                ),
                            contentAlignment = Alignment.Center
                        ) {
                            if (useFloatingOverviewHub) {
                                val isSessionTurbo = uiState.effectiveConversationPermissionMode == "turbo"
                                val hasLiveHubActivity = totalActiveTasksAndSubs > 0 || hasLiveSwarm
                                if (showAnyCompactTopBarBadge) {
                                    val pulseTransition = rememberInfiniteTransition(label = "topBarTaskBadgeDot")
                                    val dotAlphaState = pulseTransition.animateFloat(
                                        initialValue = 0.42f,
                                        targetValue = 1.0f,
                                        animationSpec = infiniteRepeatable(
                                            animation = tween(900, easing = FastOutSlowInEasing),
                                            repeatMode = RepeatMode.Reverse
                                        ),
                                        label = "topBarTaskBadgeDotAlpha"
                                    )
                                    val isSwarmOnly = !showCompactTopBarBadge && showCompactSwarmBadge
                                    val swarmAttn = swarmBrief?.attentionCount ?: 0
                                    val swarmHasAttn = isSwarmOnly && swarmAttn > 0
                                    val badgeTint = when {
                                        swarmHasAttn -> colors.accentOrange
                                        isSessionTurbo -> colors.accentOrange
                                        isSwarmOnly -> colors.accentIndigo
                                        else -> colors.accentGreen
                                    }
                                    val badgeDotColor = if (swarmHasAttn) colors.accentOrange else colors.accentGreen
                                    val badgeContentColor = if (isSessionTurbo || swarmHasAttn) colors.accentOrange else colors.textPrimary
                                    com.antigravity.mobile.ui.theme.ProvideCappedFontScale(1.15f) {
                                        Row(
                                            modifier = Modifier
                                                .height(28.dp)
                                                .clip(CircleShape)
                                                .background(badgeTint.copy(alpha = if (isSessionTurbo || swarmHasAttn) 0.14f else 0.13f))
                                                .border(
                                                    width = 0.8.dp,
                                                    color = badgeTint.copy(alpha = if (isSessionTurbo || swarmHasAttn) 0.44f else 0.36f),
                                                    shape = CircleShape
                                                )
                                                .padding(horizontal = 8.dp),
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(4.dp)
                                        ) {
                                            Box(
                                                modifier = Modifier
                                                    .size(6.5.dp)
                                                    .graphicsLayer { alpha = dotAlphaState.value }
                                                    .clip(CircleShape)
                                                    .background(badgeDotColor)
                                            )
                                            Icon(
                                                imageVector = when {
                                                    isSwarmOnly -> Icons.Default.Hub
                                                    activeTasksCount > 0 -> Icons.Default.Terminal
                                                    else -> Icons.Default.Hub
                                                },
                                                contentDescription = topBarBadgeDescription,
                                                tint = if (isSwarmOnly) {
                                                    if (swarmHasAttn) colors.accentOrange else colors.accentIndigo
                                                } else badgeContentColor,
                                                modifier = Modifier.size(13.dp)
                                            )
                                            Text(
                                                text = if (isSwarmOnly) {
                                                    if (swarmHasAttn) "!$swarmAttn"
                                                    else "${swarmBrief?.workingCount ?: 0}/${swarmBrief?.totalMembers ?: 0}"
                                                } else totalActiveTasksAndSubs.toString(),
                                                color = badgeContentColor,
                                                fontSize = 11.5.sp,
                                                fontWeight = FontWeight.Bold,
                                                maxLines = 1,
                                                softWrap = false,
                                                style = TextStyle(fontFeatureSettings = "tnum")
                                            )
                                        }
                                    }
                                } else {
                                    Box(
                                        modifier = Modifier.size(28.dp),
                                        contentAlignment = Alignment.Center
                                    ) {
                                        Icon(
                                            imageVector = if (isSessionTurbo && !isOverviewHubExpanded) Icons.Default.Bolt else Icons.AutoMirrored.Filled.ViewSidebar,
                                            contentDescription = "打开会话概览".loc,
                                            tint = when {
                                                isOverviewHubExpanded -> colors.accentIndigo
                                                isSessionTurbo -> colors.accentOrange
                                                else -> colors.textPrimary
                                            },
                                            modifier = Modifier.size(20.dp)
                                        )
                                        if (hasLiveHubActivity && !isOverviewHubExpanded) {
                                            Box(
                                                modifier = Modifier
                                                    .align(Alignment.TopEnd)
                                                    .offset(x = 1.dp, y = 1.dp)
                                                    .size(8.dp)
                                                    .clip(CircleShape)
                                                    .background(colors.accentGreen)
                                                    .border(1.4.dp, colors.background, CircleShape)
                                            )
                                        }
                                    }
                                }
                            } else if (hasAnyBgTasks) {
                                com.antigravity.mobile.ui.theme.ProvideCappedFontScale(1.05f) {
                                    Box(
                                        modifier = Modifier
                                            .size(26.dp)
                                            .clip(RoundedCornerShape(6.dp))
                                            .border(1.5.dp, colors.accentBlue, RoundedCornerShape(6.dp)),
                                        contentAlignment = Alignment.Center
                                    ) {
                                        androidx.compose.runtime.CompositionLocalProvider(
                                            androidx.compose.ui.platform.LocalLayoutDirection provides androidx.compose.ui.unit.LayoutDirection.Ltr
                                        ) {
                                            Text(
                                                text = ">_",
                                                fontSize = 11.sp,
                                                lineHeight = 12.sp,
                                                fontFamily = androidx.compose.ui.text.font.FontFamily.Monospace,
                                                fontWeight = FontWeight.Bold,
                                                color = colors.accentBlue,
                                                maxLines = 1,
                                                softWrap = false,
                                                style = TextStyle(platformStyle = androidx.compose.ui.text.PlatformTextStyle(includeFontPadding = false))
                                            )
                                        }
                                    }
                                }
                            } else {
                                val isSessionTurbo = uiState.effectiveConversationPermissionMode == "turbo"
                                Icon(
                                    imageVector = if (isSessionTurbo) Icons.Default.Bolt else Icons.Default.Build,
                                    contentDescription = "MCP 工具与技能看板".loc,
                                    tint = if (isSessionTurbo) colors.accentOrange else colors.accentBlue
                                )
                            }
                        }

                        if (showToolsPermissionTip &&
                            toolsButtonBoundsInRoot.width > 0f &&
                            !showPermissionMenu &&
                            !showAttachmentSheet &&
                            !isOverviewHubExpanded &&
                            !isInputExpanded
                        ) {
                            com.antigravity.mobile.ui.components.DiscoveryTooltipBubble(
                                anchorBoundsInRoot = toolsButtonBoundsInRoot,
                                icon = Icons.Default.Shield,
                                text = "长按可快切 Agent 权限".loc,
                                arrowEdge = com.antigravity.mobile.ui.components.TooltipArrowEdge.TOP,
                                onDismiss = { showToolsPermissionTip = false }
                            )
                        }

                        var swarmSubmenuExpanded by remember(showPermissionMenu) { mutableStateOf(false) }
                        DropdownMenu(
                            expanded = showPermissionMenu,
                            onDismissRequest = {
                                showPermissionMenu = false
                                swarmSubmenuExpanded = false
                            },
                            containerColor = colors.surface
                        ) {
                            if (swarmBrief != null && swarmBrief.active) {
                                val swarmMenuLabel = when {
                                    swarmBrief.attentionCount > 0 -> "${"蜂群协作".loc} · !${swarmBrief.attentionCount}"
                                    swarmBrief.workingCount > 0 -> "${"蜂群协作".loc} · ${swarmBrief.workingCount}/${swarmBrief.totalMembers}"
                                    else -> "${"蜂群协作".loc} · ${"已静默".loc}"
                                }
                                DropdownMenuItem(
                                    text = {
                                        Text(
                                            text = swarmMenuLabel,
                                            fontWeight = FontWeight.Medium,
                                            color = colors.textPrimary
                                        )
                                    },
                                    leadingIcon = {
                                        Icon(
                                            imageVector = Icons.Default.Hub,
                                            contentDescription = "蜂群协作".loc,
                                            tint = if (swarmBrief.isLive) colors.accentIndigo else colors.textSecondary,
                                            modifier = Modifier.size(18.dp)
                                        )
                                    },
                                    trailingIcon = {
                                        Icon(
                                            imageVector = if (swarmSubmenuExpanded) Icons.Default.KeyboardArrowDown else Icons.AutoMirrored.Filled.KeyboardArrowRight,
                                            contentDescription = null,
                                            tint = colors.textMuted,
                                            modifier = Modifier.size(16.dp)
                                        )
                                    },
                                    onClick = {
                                        haptic.light()
                                        swarmSubmenuExpanded = !swarmSubmenuExpanded
                                    }
                                )
                                if (swarmSubmenuExpanded) {
                                    DropdownMenuItem(
                                        text = {
                                            Text(
                                                text = "打开蜂群看板".loc,
                                                color = colors.textPrimary,
                                                modifier = Modifier.padding(start = 12.dp)
                                            )
                                        },
                                        leadingIcon = {
                                            Icon(
                                                imageVector = Icons.Default.Hub,
                                                contentDescription = "打开蜂群看板".loc,
                                                tint = colors.accentIndigo,
                                                modifier = Modifier.size(16.dp)
                                            )
                                        },
                                        onClick = {
                                            showPermissionMenu = false
                                            swarmSubmenuExpanded = false
                                            pendingTurboModeConfirm = false
                                            haptic.light()
                                            showSwarmSheet = true
                                        }
                                    )
                                    DropdownMenuItem(
                                        text = {
                                            Text(
                                                text = if (isShowingSwarmBanner) "隐藏顶部蜂群横幅".loc else "显示顶部蜂群横幅".loc,
                                                color = colors.textPrimary,
                                                modifier = Modifier.padding(start = 12.dp)
                                            )
                                        },
                                        leadingIcon = {
                                            Icon(
                                                imageVector = if (isShowingSwarmBanner) Icons.Default.VisibilityOff else Icons.Default.Visibility,
                                                contentDescription = null,
                                                tint = colors.accentIndigo,
                                                modifier = Modifier.size(16.dp)
                                            )
                                        },
                                        onClick = {
                                            showPermissionMenu = false
                                            swarmSubmenuExpanded = false
                                            pendingTurboModeConfirm = false
                                            haptic.light()
                                            toggleSwarmBannerVisibility(showToastOnHide = false)
                                        }
                                    )
                                }
                                HorizontalDivider(color = colors.border.copy(alpha = 0.4f))
                            }
                            if (uiState.branchOrigin?.isSideQuestion == true) {
                                val promoteDisabled = uiState.isRunning || uiState.isAwaitingResponse || uiState.isPromotingSideQuestion
                                DropdownMenuItem(
                                    text = {
                                        Text(
                                            text = if (uiState.isPromotingSideQuestion) "转换中…".loc else "转为独立对话".loc,
                                            color = if (promoteDisabled) colors.textMuted else colors.textPrimary
                                        )
                                    },
                                    leadingIcon = {
                                        Icon(
                                            imageVector = Icons.AutoMirrored.Filled.OpenInNew,
                                            contentDescription = "转为独立对话".loc,
                                            tint = if (promoteDisabled) colors.textMuted else colors.accentIndigo,
                                            modifier = Modifier.size(18.dp)
                                        )
                                    },
                                    enabled = !promoteDisabled,
                                    onClick = {
                                        showPermissionMenu = false
                                        pendingTurboModeConfirm = false
                                        haptic.medium()
                                        showPromoteSideQuestionDialog = true
                                    }
                                )
                            }
                            if (uiState.parentConversationId.isNullOrBlank()) {
                                DropdownMenuItem(
                                    text = { Text("在此工作区新开会话".loc) },
                                    leadingIcon = {
                                        Icon(
                                            imageVector = Icons.Default.AddComment,
                                            contentDescription = "在此工作区新开会话".loc,
                                            tint = colors.accentIndigo,
                                            modifier = Modifier.size(18.dp)
                                        )
                                    },
                                    onClick = {
                                        showPermissionMenu = false
                                        pendingTurboModeConfirm = false
                                        haptic.light()
                                        onStartNewSession()
                                    }
                                )
                            }
                            DropdownMenuItem(
                                text = { Text("旁路提问".loc) },
                                leadingIcon = {
                                    Icon(
                                        imageVector = Icons.AutoMirrored.Outlined.LiveHelp,
                                        contentDescription = "旁路提问".loc,
                                        tint = colors.accentIndigo,
                                        modifier = Modifier.size(18.dp)
                                    )
                                },
                                onClick = {
                                    showPermissionMenu = false
            pendingTurboModeConfirm = false
                                    btwAnchorStepIndex = null
                                    btwAnchorPreview = null
                                    btwSelectedQuote = null
                                    showBtwSheet = true
                                }
                            )
                            val effectiveCascadeId = uiState.cascadeId.ifBlank { cascadeId }.trim()
                            val isCopyableSession = effectiveCascadeId.isNotEmpty() &&
                                !effectiveCascadeId.startsWith("local_draft_") &&
                                !effectiveCascadeId.startsWith("draft_")
                            if (isCopyableSession) {
                                DropdownMenuItem(
                                    text = { Text("复制会话 ID".loc) },
                                    leadingIcon = {
                                        Icon(
                                            imageVector = Icons.Default.ContentCopy,
                                            contentDescription = "复制会话 ID".loc,
                                            tint = colors.textSecondary,
                                            modifier = Modifier.size(18.dp)
                                        )
                                    },
                                    onClick = {
                                        showPermissionMenu = false
                                        pendingTurboModeConfirm = false
                                        val cm = context.getSystemService(android.content.Context.CLIPBOARD_SERVICE) as? android.content.ClipboardManager
                                        cm?.setPrimaryClip(android.content.ClipData.newPlainText("Conversation ID", effectiveCascadeId))
                                        haptic.light()
                                        phase3Notice = "已复制会话 ID".loc
                                    }
                                )
                            }
                            if (useFloatingOverviewHub) {
                                DropdownMenuItem(
                                    text = { Text("打开插件与任务中心".loc) },
                                    leadingIcon = {
                                        Icon(
                                            imageVector = Icons.Default.Extension,
                                            contentDescription = "打开插件与任务中心".loc,
                                            tint = colors.accentIndigo,
                                            modifier = Modifier.size(18.dp)
                                        )
                                    },
                                    onClick = {
                                        showPermissionMenu = false
                                        pendingTurboModeConfirm = false
                                        isOverviewHubExpanded = false
                                        showMcpSkillsSheet = true
                                    }
                                )
                            }
                            HorizontalDivider(color = colors.border.copy(alpha = 0.4f))
                            val curSessionMode = uiState.effectiveConversationPermissionMode
                            val hasSessionOverride = uiState.isConversationPermissionOverridden
                            DropdownMenuItem(
                                text = {
                                    val suffix = if (uiState.isRunning) " · 下轮生效".loc else ""
                                    Text(
                                        text = "当前对话审核模式".loc + suffix,
                                        fontSize = 11.5.sp,
                                        color = if (uiState.isRunning) colors.accentOrange else colors.textMuted,
                                        fontWeight = FontWeight.Medium
                                    )
                                },
                                enabled = false,
                                onClick = {}
                            )
                            DropdownMenuItem(
                                text = {
                                    Text(
                                        text = "跟随全局默认 (%s)".loc(
                                            com.antigravity.mobile.data.model.PermissionStateResponse.compactLabel(
                                                uiState.permissionState.effectiveGlobalMode
                                            )
                                        ),
                                        fontWeight = if (!hasSessionOverride) FontWeight.SemiBold else FontWeight.Normal,
                                        color = colors.textPrimary
                                    )
                                },
                                trailingIcon = if (!hasSessionOverride) {
                                    {
                                        Icon(
                                            imageVector = Icons.Default.Check,
                                            contentDescription = null,
                                            tint = colors.accentIndigo,
                                            modifier = Modifier.size(16.dp)
                                        )
                                    }
                                } else null,
                                onClick = {
                                    showPermissionMenu = false
                                    pendingTurboModeConfirm = false
                                    viewModel.setConversationPermissionMode("inherit") { msg -> phase3Notice = msg }
                                }
                            )
                            val normalizedSessionMode = if (curSessionMode == "default") "strict" else curSessionMode
                            val showSandbox = uiState.permissionState.showSandboxLabels
                            listOf(
                                "strict" to com.antigravity.mobile.data.model.PermissionStateResponse.localizedLabel("strict", showSandbox = showSandbox),
                                "auto" to com.antigravity.mobile.data.model.PermissionStateResponse.localizedLabel("auto", showSandbox = showSandbox),
                                "turbo" to com.antigravity.mobile.data.model.PermissionStateResponse.localizedLabel("turbo", showSandbox = showSandbox)
                            ).forEach { (mode, label) ->
                                val selected = hasSessionOverride && normalizedSessionMode == mode
                                val selectedTint = when (mode) {
                                    "strict" -> colors.accentIndigo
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
                                        {
                                            Icon(
                                                imageVector = Icons.Default.Check,
                                                contentDescription = null,
                                                tint = selectedTint,
                                                modifier = Modifier.size(16.dp)
                                            )
                                        }
                                    } else null,
                                    onClick = {
                                        showPermissionMenu = false
                                        pendingTurboModeConfirm = false
                                        if (mode == "turbo" && !(hasSessionOverride && normalizedSessionMode == "turbo")) {
                                            if (uiState.activeGuestShare?.isActive == true) {
                                                viewModel.setConversationPermissionMode("turbo") { msg -> phase3Notice = msg }
                                            } else {
                                                pendingTurboModeConfirm = true
                                            }
                                        } else {
                                            viewModel.setConversationPermissionMode(mode) { msg -> phase3Notice = msg }
                                        }
                                    }
                                )
                            }
                        }
                    }
                    }
                }
            }
}
