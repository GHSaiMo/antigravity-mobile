package com.antigravity.mobile.ui.screen

import com.antigravity.mobile.data.service.ChatComposerKeyAction
import com.antigravity.mobile.data.service.ChatEscapeAction
import com.antigravity.mobile.data.service.ChatKeyboardShortcutPolicy
import com.antigravity.mobile.data.service.PickerKeyboardNavigator
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.requestFocusSafely
import com.antigravity.mobile.ui.viewmodel.SendDeliveryOverride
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
import androidx.compose.material.icons.automirrored.filled.ViewSidebar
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
import androidx.compose.material.icons.filled.Cloud
import androidx.compose.material.icons.filled.CloudDownload
import androidx.compose.material.icons.filled.ContentCopy
import androidx.compose.material.icons.filled.CreateNewFolder
import androidx.compose.material.icons.filled.Extension
import androidx.compose.material.icons.filled.Folder
import androidx.compose.material.icons.filled.Forum
import androidx.compose.material.icons.filled.GraphicEq
import androidx.compose.material.icons.filled.Hub
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.KeyboardHide
import androidx.compose.material.icons.filled.Layers
import androidx.compose.material.icons.filled.LinearScale
import androidx.compose.material.icons.filled.Menu
import androidx.compose.material.icons.filled.Mic
import androidx.compose.material.icons.filled.OpenInFull
import androidx.compose.material.icons.filled.Shield
import androidx.compose.material.icons.filled.Terminal
import androidx.compose.material.icons.filled.UnfoldMore
import androidx.compose.material.icons.filled.ViewSidebar
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material.icons.outlined.Cloud
import com.antigravity.mobile.data.model.ConversationTurnBuilder
import com.antigravity.mobile.data.model.GatewayCompatStore
import com.antigravity.mobile.data.model.ProjectItem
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


@Composable
internal fun ChatLoadingStateView(
    progressPercent: Int = 0,
    stageLabel: String = "",
    stepDetail: String = ""
) {
    val colors = AntigravityTheme.colors
    val animatedProgress by animateFloatAsState(
        targetValue = (progressPercent.coerceIn(0, 100) / 100f),
        animationSpec = tween(durationMillis = 220),
        label = "chatLoadingProgress"
    )

    Column(
        modifier = Modifier
            .fillMaxSize()
            .padding(horizontal = 36.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center
    ) {
        if (progressPercent > 0) {
            LinearProgressIndicator(
                progress = { animatedProgress },
                modifier = Modifier
                    .width(200.dp)
                    .height(5.dp)
                    .clip(CircleShape),
                color = colors.accentIndigo,
                trackColor = colors.border.copy(alpha = 0.55f)
            )
            Spacer(modifier = Modifier.height(12.dp))
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Text(
                    text = stageLabel.ifBlank { "正在同步会话历史与步骤...".loc },
                    color = colors.textSecondary,
                    fontSize = 13.5.sp,
                    textAlign = TextAlign.Center
                )
                Text(
                    text = "$progressPercent%",
                    color = colors.accentIndigo,
                    fontSize = 12.sp,
                    fontWeight = FontWeight.SemiBold
                )
            }
            if (stepDetail.isNotBlank()) {
                Spacer(modifier = Modifier.height(4.dp))
                Text(
                    text = stepDetail,
                    color = colors.textMuted,
                    fontSize = 11.5.sp
                )
            }
        } else {
            CircularProgressIndicator(
                color = colors.accentIndigo,
                strokeWidth = 3.dp,
                modifier = Modifier.size(34.dp)
            )

            Spacer(modifier = Modifier.height(14.dp))

            Text(
                text = stageLabel.ifBlank { "正在同步会话历史与步骤...".loc },
                color = colors.textSecondary,
                fontSize = 13.5.sp,
                textAlign = TextAlign.Center
            )
        }
    }
}

@Composable
internal fun ChatErrorStateView(
    errorMessage: String,
    isTrajectoryError: Boolean = false,
    trajectoryErrorKind: String? = null,
    onRetry: () -> Unit,
    onStartNewSession: (() -> Unit)? = null,
    onRunLinkProbe: (suspend () -> List<com.antigravity.mobile.data.service.DiagnosticHopResult>)? = null,
    onProbeUpstreamLaunch: (suspend () -> com.antigravity.mobile.data.service.UpstreamLaunchCapability)? = null,
    onLaunchUpstream: (suspend (targetHint: String?, onStatusUpdate: (String) -> Unit) -> com.antigravity.mobile.data.service.UpstreamLaunchOutcome)? = null
) {
    ErrorDiagnosticStateView(
        rawError = errorMessage,
        actionContext = "loadMessages",
        isTrajectoryError = isTrajectoryError,
        trajectoryErrorKind = trajectoryErrorKind,
        onRetry = onRetry,
        onStartNewSession = onStartNewSession,
        onRunLinkProbe = onRunLinkProbe,
        onProbeUpstreamLaunch = onProbeUpstreamLaunch,
        onLaunchUpstream = onLaunchUpstream
    )
}

@Composable
internal fun ChatEmptyStateView(
    title: String,
    workspaceName: String = "",
    draftProject: ProjectItem? = null,
    canSwitchDraftWorkspace: Boolean = false,
    availableProjects: List<ProjectItem> = emptyList(),
    isLoadingProjects: Boolean = false,
    onMenuExpand: () -> Unit = {},
    onSelectProject: (ProjectItem) -> Unit = {},
    onOpenAllWorkspaces: () -> Unit = {}
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val compat by GatewayCompatStore.state.collectAsState()
    var menuExpanded by remember { mutableStateOf(false) }

    val isPureChat = draftProject?.isPureChat
        ?: (workspaceName.isBlank() || workspaceName == "Chat")
    val isCurrentCloudChat = draftProject?.isCloud == true
    val isCurrentPureLocalChat = isPureChat && !isCurrentCloudChat

    val pillTint = if (isCurrentCloudChat) colors.accentBlue else colors.accentIndigo
    val currentPillTitle = when {
        isCurrentCloudChat -> "云端对话".loc
        isPureChat -> "独立对话".loc
        draftProject != null && !draftProject.isPureChat -> draftProject.displayName
        workspaceName.isNotBlank() && workspaceName != "Chat" -> workspaceName
        else -> title
    }
    val currentPillIcon = when {
        isCurrentCloudChat -> Icons.Default.Cloud
        isPureChat -> Icons.Default.Forum
        draftProject?.isCloud == true -> Icons.Default.Cloud
        draftProject?.isVirtualProject == true -> Icons.Default.Layers
        else -> Icons.Default.Folder
    }
    val emptyStateSubtitle = when {
        isCurrentCloudChat -> "在云端环境运行".loc
        isPureChat || title == "新对话".loc -> "新对话模式，在下方输入指令开启对话".loc
        else -> "已连接工作区，在下方输入指令开启对话".loc
    }

    val selectableWorkspaces = remember(availableProjects, draftProject) {
        val result = ArrayList<ProjectItem>()
        val seen = HashSet<String>()
        fun dedupKey(p: ProjectItem): String {
            val uri = p.uri.trim().lowercase()
            if (uri.isNotEmpty()) return "uri:$uri"
            val rawId = p.rawId?.trim()?.lowercase().orEmpty()
            if (rawId.isNotEmpty() && rawId != "outside-of-project") return "id:$rawId"
            return "name:${p.name.trim().lowercase()}"
        }
        fun appendIfEligible(p: ProjectItem) {
            if (p.isPureChat || p.archived) return
            val key = dedupKey(p)
            if (key.isNotEmpty() && seen.add(key)) {
                result.add(p)
            }
        }
        availableProjects.forEach(::appendIfEligible)
        if (draftProject != null && !draftProject.isPureChat) {
            appendIfEligible(draftProject)
        }
        result
    }

    fun isProjectSelected(project: ProjectItem): Boolean {
        if (isPureChat) return false
        val curUri = draftProject?.uri?.trim()?.lowercase().orEmpty()
        val projUri = project.uri.trim().lowercase()
        if (curUri.isNotEmpty() && projUri.isNotEmpty()) return curUri == projUri
        val curId = draftProject?.rawId?.trim()?.lowercase().orEmpty()
        val projId = project.rawId?.trim()?.lowercase().orEmpty()
        if (curId.isNotEmpty() && curId != "outside-of-project" &&
            projId.isNotEmpty() && projId != "outside-of-project"
        ) {
            return curId == projId
        }
        val curName = (draftProject?.name ?: workspaceName).trim().lowercase()
        return curName.isNotEmpty() && curName == project.name.trim().lowercase()
    }

    fun handleSelect(project: ProjectItem) {
        val alreadySelected = if (project.isPureChat) {
            if (project.isCloud) isCurrentCloudChat else isCurrentPureLocalChat
        } else {
            isProjectSelected(project)
        }
        menuExpanded = false
        if (alreadySelected) return
        haptic.light()
        onSelectProject(project)
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .padding(horizontal = 32.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center
    ) {
        if (canSwitchDraftWorkspace) {
            Box(contentAlignment = Alignment.Center) {
                Row(
                    modifier = Modifier
                        .clip(CircleShape)
                        .background(pillTint.copy(alpha = if (colors.isDark) 0.16f else 0.08f))
                        .border(
                            width = 1.dp,
                            color = pillTint.copy(alpha = if (colors.isDark) 0.34f else 0.22f),
                            shape = CircleShape
                        )
                        .clickable {
                            haptic.light()
                            onMenuExpand()
                            menuExpanded = true
                        }
                        .padding(horizontal = 16.dp, vertical = 9.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(7.dp)
                ) {
                    Icon(
                        imageVector = currentPillIcon,
                        contentDescription = null,
                        tint = pillTint,
                        modifier = Modifier.size(15.dp)
                    )
                    Text(
                        text = currentPillTitle,
                        color = pillTint,
                        fontSize = 15.sp,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false)
                    )
                    Icon(
                        imageVector = Icons.Default.UnfoldMore,
                        contentDescription = null,
                        tint = pillTint.copy(alpha = 0.62f),
                        modifier = Modifier.size(15.dp)
                    )
                }

                DropdownMenu(
                    expanded = menuExpanded,
                    onDismissRequest = { menuExpanded = false },
                    containerColor = colors.surface,
                    shape = RoundedCornerShape(16.dp),
                    modifier = Modifier.widthIn(min = 228.dp, max = 304.dp)
                ) {
                    DropdownMenuItem(
                        text = {
                            Column {
                                Text(
                                    text = "独立对话".loc,
                                    color = colors.textPrimary,
                                    fontSize = 14.5.sp,
                                    fontWeight = if (isCurrentPureLocalChat) FontWeight.SemiBold else FontWeight.Medium,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                                Text(
                                    text = "不关联任何工作区".loc,
                                    color = colors.textSecondary,
                                    fontSize = 11.5.sp,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                        },
                        leadingIcon = {
                            Icon(
                                imageVector = Icons.Default.Forum,
                                contentDescription = null,
                                tint = colors.accentIndigo,
                                modifier = Modifier.size(18.dp)
                            )
                        },
                        trailingIcon = if (isCurrentPureLocalChat) {
                            {
                                Icon(
                                    imageVector = Icons.Default.Check,
                                    contentDescription = null,
                                    tint = colors.accentIndigo,
                                    modifier = Modifier.size(17.dp)
                                )
                            }
                        } else null,
                        onClick = { handleSelect(ProjectItem.PURE_CHAT) }
                    )

                    if (compat.cloudConversations || isCurrentCloudChat) {
                        DropdownMenuItem(
                            text = {
                                Column {
                                    Text(
                                        text = "云端对话".loc,
                                        color = colors.textPrimary,
                                        fontSize = 14.5.sp,
                                        fontWeight = if (isCurrentCloudChat) FontWeight.SemiBold else FontWeight.Medium,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                    Text(
                                        text = "在云端环境运行".loc,
                                        color = colors.textSecondary,
                                        fontSize = 11.5.sp,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                            },
                            leadingIcon = {
                                Icon(
                                    imageVector = Icons.Outlined.Cloud,
                                    contentDescription = null,
                                    tint = colors.accentBlue,
                                    modifier = Modifier.size(18.dp)
                                )
                            },
                            trailingIcon = if (isCurrentCloudChat) {
                                {
                                    Icon(
                                        imageVector = Icons.Default.Check,
                                        contentDescription = null,
                                        tint = colors.accentBlue,
                                        modifier = Modifier.size(17.dp)
                                    )
                                }
                            } else null,
                            onClick = { handleSelect(ProjectItem.cloudChat(backend = compat.cloudBackend)) }
                        )
                    }

                    if (selectableWorkspaces.isNotEmpty()) {
                        HorizontalDivider(thickness = 0.5.dp, color = colors.border)
                        selectableWorkspaces.forEach { project ->
                            val selected = isProjectSelected(project)
                            val itemIcon = when {
                                project.isCloud -> Icons.Outlined.Cloud
                                project.isVirtualProject -> Icons.Default.Layers
                                else -> Icons.Default.Folder
                            }
                            DropdownMenuItem(
                                text = {
                                    Column {
                                        Text(
                                            text = project.displayName,
                                            color = colors.textPrimary,
                                            fontSize = 14.5.sp,
                                            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                        if (project.hasCustomAlias) {
                                            Text(
                                                text = project.name,
                                                color = colors.textSecondary,
                                                fontSize = 11.5.sp,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis
                                            )
                                        }
                                    }
                                },
                                leadingIcon = {
                                    Icon(
                                        imageVector = itemIcon,
                                        contentDescription = null,
                                        tint = if (project.isCloud) colors.accentBlue else colors.accentIndigo,
                                        modifier = Modifier.size(18.dp)
                                    )
                                },
                                trailingIcon = if (selected) {
                                    {
                                        Icon(
                                            imageVector = Icons.Default.Check,
                                            contentDescription = null,
                                            tint = colors.accentIndigo,
                                            modifier = Modifier.size(17.dp)
                                        )
                                    }
                                } else null,
                                onClick = { handleSelect(project) }
                            )
                        }
                    } else if (isLoadingProjects) {
                        HorizontalDivider(thickness = 0.5.dp, color = colors.border)
                        DropdownMenuItem(
                            text = {
                                Text(
                                    text = "正在拉取工作区列表...".loc,
                                    color = colors.textSecondary,
                                    fontSize = 13.5.sp
                                )
                            },
                            enabled = false,
                            onClick = {}
                        )
                    }

                    HorizontalDivider(thickness = 0.5.dp, color = colors.border)

                    DropdownMenuItem(
                        text = {
                            Text(
                                text = "全部工作区…".loc,
                                color = colors.textPrimary,
                                fontSize = 14.5.sp,
                                fontWeight = FontWeight.Medium,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        },
                        leadingIcon = {
                            Icon(
                                imageVector = Icons.Default.CreateNewFolder,
                                contentDescription = null,
                                tint = colors.accentIndigo,
                                modifier = Modifier.size(18.dp)
                            )
                        },
                        onClick = {
                            menuExpanded = false
                            haptic.light()
                            onOpenAllWorkspaces()
                        }
                    )
                }
            }

            Spacer(modifier = Modifier.height(22.dp))

            Text(
                text = emptyStateSubtitle,
                color = colors.textSecondary,
                fontSize = 13.5.sp,
                textAlign = TextAlign.Center
            )
        } else {
            Text(
                text = title,
                color = colors.textPrimary,
                fontSize = 16.5.sp,
                fontWeight = FontWeight.SemiBold,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )

            Spacer(modifier = Modifier.height(8.dp))

            Text(
                text = emptyStateSubtitle,
                color = colors.textSecondary,
                fontSize = 13.sp,
                textAlign = TextAlign.Center
            )
        }
    }
}

@Composable
internal fun AgentThinkingBubble(
    focusText: String? = null,
    startedAt: String? = null
) {
    val resolvedFocus = focusText?.trim().orEmpty().ifEmpty { "工作中".loc }
    ActiveFocusToolRow(
        focusText = resolvedFocus,
        startedAt = startedAt,
        isExpandable = false
    )
}

/**
 * 1:1 对齐 Antigravity 桌面端（main.js tuc() 组件）的 3 波形条 + 4 芒星矢量图标
 */
@Composable
fun AntigravityVoiceIcon(
    modifier: Modifier = Modifier,
    tint: Color = Color.White
) {
    androidx.compose.foundation.Canvas(modifier = modifier) {
        val w = size.width
        val h = size.height

        val r1 = CornerRadius(w * 0.04271f, w * 0.04271f)
        // Bar 1
        drawRoundRect(
            color = tint,
            topLeft = Offset(w * 0.21021f, h * 0.35083f),
            size = Size(w * 0.08542f, h * 0.36458f),
            cornerRadius = r1
        )

        // Bar 2
        drawRoundRect(
            color = tint,
            topLeft = Offset(w * 0.41021f, h * 0.25969f),
            size = Size(w * 0.08542f, h * 0.54688f),
            cornerRadius = r1
        )

        // Bar 3
        drawRoundRect(
            color = tint,
            topLeft = Offset(w * 0.61021f, h * 0.41594f),
            size = Size(w * 0.08542f, h * 0.23438f),
            cornerRadius = r1
        )

        // Sparkle 4-point star
        val star = Path().apply {
            moveTo(w * 0.78958f, h * 0.37400f)
            quadraticBezierTo(w * 0.78358f, h * 0.37400f, w * 0.78158f, h * 0.36800f)
            quadraticBezierTo(w * 0.76635f, h * 0.30969f, w * 0.72416f, h * 0.26750f)
            quadraticBezierTo(w * 0.68197f, h * 0.22531f, w * 0.62366f, h * 0.21008f)
            quadraticBezierTo(w * 0.61766f, h * 0.20808f, w * 0.61766f, h * 0.20208f)
            quadraticBezierTo(w * 0.61766f, h * 0.19508f, w * 0.62366f, h * 0.19408f)
            quadraticBezierTo(w * 0.68197f, h * 0.17885f, w * 0.72416f, h * 0.13666f)
            quadraticBezierTo(w * 0.76635f, h * 0.09447f, w * 0.78158f, h * 0.03616f)
            quadraticBezierTo(w * 0.78358f, h * 0.03016f, w * 0.78958f, h * 0.03016f)
            quadraticBezierTo(w * 0.79658f, h * 0.03016f, w * 0.79758f, h * 0.03616f)
            quadraticBezierTo(w * 0.81343f, h * 0.09447f, w * 0.85538f, h * 0.13669f)
            quadraticBezierTo(w * 0.89733f, h * 0.17891f, w * 0.95550f, h * 0.19409f)
            quadraticBezierTo(w * 0.96150f, h * 0.19509f, w * 0.96150f, h * 0.20209f)
            quadraticBezierTo(w * 0.96150f, h * 0.20809f, w * 0.95550f, h * 0.21009f)
            quadraticBezierTo(w * 0.89719f, h * 0.22532f, w * 0.85500f, h * 0.26751f)
            quadraticBezierTo(w * 0.81281f, h * 0.30970f, w * 0.79758f, h * 0.36801f)
            quadraticBezierTo(w * 0.79658f, h * 0.37401f, w * 0.78958f, h * 0.37401f)
            close()
        }
        drawPath(star, tint)
    }
}

internal data class MessageTimestampDecoration(
    val divider: String?,
    val prevTimestamp: String?,
    val railTime: String?,
    val railDuration: String?
)

internal class TimestampDecorationsMemo {
    private var lastMessages: List<com.antigravity.mobile.data.model.GatewayMessageItem> = emptyList()
    private var lastLocaleKey: String = ""
    private var lastMap: Map<String, MessageTimestampDecoration> = emptyMap()

    fun getOrCompute(
        messages: List<com.antigravity.mobile.data.model.GatewayMessageItem>,
        localeKey: String
    ): Map<String, MessageTimestampDecoration> {
        if (localeKey == lastLocaleKey && hasMatchingTimestampSignature(lastMessages, messages)) {
            return lastMap
        }
        val computed = buildMessageTimestampDecorations(messages)
        lastMessages = messages
        lastLocaleKey = localeKey
        lastMap = computed
        return computed
    }
}

internal fun hasMatchingTimestampSignature(
    a: List<com.antigravity.mobile.data.model.GatewayMessageItem>,
    b: List<com.antigravity.mobile.data.model.GatewayMessageItem>
): Boolean {
    if (a === b) return true
    if (a.size != b.size) return false
    for (i in a.indices) {
        val ma = a[i]
        val mb = b[i]
        if (ma === mb) continue
        if (ma.id != mb.id ||
            ma.timestamp != mb.timestamp ||
            ma.durationMs != mb.durationMs ||
            ma.isUser != mb.isUser ||
            ma.isAgent != mb.isAgent
        ) {
            return false
        }
    }
    return true
}

@Composable
internal fun rememberTimestampDecorations(
    messages: List<com.antigravity.mobile.data.model.GatewayMessageItem>
): Map<String, MessageTimestampDecoration> {
    val memo = remember { TimestampDecorationsMemo() }
    val localeKey = com.antigravity.mobile.ui.util.L10n.getLanguagePreference() + "|" + java.util.TimeZone.getDefault().id
    return memo.getOrCompute(messages, localeKey)
}

internal fun buildMessageTimestampDecorations(
    messages: List<com.antigravity.mobile.data.model.GatewayMessageItem>
): Map<String, MessageTimestampDecoration> {
    if (messages.isEmpty()) return emptyMap()
    val result = HashMap<String, MessageTimestampDecoration>(messages.size)
    val now = java.time.ZonedDateTime.now()
    var prevZoned: java.time.ZonedDateTime? = null
    var prevIso: String? = null
    for (msg in messages) {
        if (!msg.isUser && !msg.isAgent) continue
        val zoned = com.antigravity.mobile.data.model.MessageTimestampFormatter.parseZoned(msg.timestamp)
        val divider = zoned?.let {
            com.antigravity.mobile.data.model.MessageTimestampFormatter.dividerLabel(it, prevZoned, now)
        }
        val railTime = com.antigravity.mobile.data.model.MessageTimestampFormatter.railTimeLabelFromParsed(zoned)
        val railDuration = if (msg.isAgent) {
            com.antigravity.mobile.data.model.MessageTimestampFormatter.durationLabelFromParsed(
                msg.durationMs,
                zoned,
                prevZoned
            )
        } else null
        result[msg.id] = MessageTimestampDecoration(
            divider = divider,
            prevTimestamp = prevIso,
            railTime = railTime,
            railDuration = railDuration
        )
        if (zoned != null) {
            prevZoned = zoned
            prevIso = msg.timestamp
        }
    }
    return result
}

@Composable
internal fun MessageTimeDividerPill(text: String) {
    val colors = AntigravityTheme.colors
    Box(
        modifier = Modifier
            .fillMaxWidth()
            .padding(top = 14.dp, bottom = 14.dp),
        contentAlignment = Alignment.Center
    ) {
        Text(
            text = text,
            fontSize = 12.sp,
            fontWeight = FontWeight.Normal,
            color = colors.textSecondary.copy(alpha = 0.82f),
            style = LocalTextStyle.current.copy(fontFeatureSettings = "tnum")
        )
    }
}

/**
 * Pure-GPU left-swipe timestamp reveal wrapper: reads [revealPxProvider] ONLY inside `graphicsLayer`,
 * keeping 120Hz drags and spring returns completely free of Compose recomposition.
 * Always translates [content] (including Todolist StepPlan cards, tool batches, subagents, workflows,
 * and thinking indicators) so the entire conversation stream moves cohesively; renders the compact
 * trailing timestamp rail only when [timeText] is present.
 */
@Composable
internal fun MessageTimestampSwipeRow(
    revealPxProvider: () -> Float,
    maxRevealPx: Float,
    offsetFactor: Float = 1f,
    timeText: String?,
    durationText: String?,
    content: @Composable () -> Unit
) {
    // Keep a single stable outer+inner Box topology whether timeText is present or not,
    // so late-arriving timestamps on optimistic/streaming messages never dispose MessageBubble state.
    val tsDirSign = if (androidx.compose.ui.platform.LocalLayoutDirection.current == androidx.compose.ui.unit.LayoutDirection.Rtl) -1f else 1f
    Box(modifier = Modifier.fillMaxWidth()) {
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .graphicsLayer {
                    translationX = -tsDirSign * revealPxProvider() * offsetFactor
                }
        ) {
            content()
        }
        if (!timeText.isNullOrBlank()) {
            val colors = AntigravityTheme.colors
            val density = LocalDensity.current
            val slideInPx = remember(density) { with(density) { 14.dp.toPx() } }
            val railEdgeShiftPx = remember(density) { with(density) { 6.dp.toPx() } }
            val fadeStartPx = remember(density) { with(density) { 8.dp.toPx() } }
            val fadeSpanPx = remember(density, maxRevealPx) { (maxRevealPx - fadeStartPx - with(density) { 10.dp.toPx() }).coerceAtLeast(1f) }
            val railFontScaleFactor = if (density.fontScale > 1.15f) 1.15f / density.fontScale else 1f
            Column(
                modifier = Modifier
                    .align(Alignment.BottomEnd)
                    .padding(bottom = 8.dp)
                    .width(56.dp)
                    .graphicsLayer {
                        val drag = revealPxProvider()
                        val progress = ((drag - fadeStartPx) / fadeSpanPx).coerceIn(0f, 1f)
                        alpha = progress
                        translationX = tsDirSign * (railEdgeShiftPx + (1f - progress) * slideInPx)
                    },
                horizontalAlignment = Alignment.End
            ) {
                Text(
                    text = timeText,
                    fontSize = (10.5f * railFontScaleFactor).sp,
                    fontWeight = FontWeight.Medium,
                    color = colors.textSecondary,
                    maxLines = 1,
                    softWrap = false,
                    overflow = TextOverflow.Ellipsis,
                    style = LocalTextStyle.current.copy(fontFeatureSettings = "tnum")
                )
                if (!durationText.isNullOrBlank()) {
                    Text(
                        text = durationText,
                        fontSize = (9.5f * railFontScaleFactor).sp,
                        color = colors.textSecondary.copy(alpha = 0.78f),
                        maxLines = 1,
                        softWrap = false,
                        overflow = TextOverflow.Ellipsis,
                        style = LocalTextStyle.current.copy(fontFeatureSettings = "tnum")
                    )
                }
            }
        }
    }
}

/**
 * Pure visibility predicate deciding whether the inline composer row should show the
 * WeChat-style "Hold to Talk" voice bar instead of the editable [BasicTextField].
 */
internal fun shouldShowWeChatVoiceBar(
    isWeChatFeatureEnabled: Boolean,
    isInVoiceCall: Boolean,
    wechatVoiceBarActive: Boolean,
    isDictatingFromInputBox: Boolean,
    isDictationFinalizing: Boolean,
    dictationHoldToTalkAutoSend: Boolean,
    suppressDraftTextBox: Boolean,
    stayInTextEditor: Boolean,
    inputText: String
): Boolean {
    if (!isWeChatFeatureEnabled || isInVoiceCall || !wechatVoiceBarActive) {
        return false
    }
    if (isDictatingFromInputBox) {
        return true
    }
    if (dictationHoldToTalkAutoSend && isDictationFinalizing) {
        return true
    }
    if (suppressDraftTextBox) {
        return true
    }
    if (stayInTextEditor) {
        return false
    }
    if (!dictationHoldToTalkAutoSend && isDictationFinalizing) {
        return false
    }
    return inputText.isEmpty()
}

/**
 * Stable state holder isolating composer text/cursor/slash-command state from [ChatScreen] root so
 * per-keystroke updates never invalidate the message list, layout builders, or visible bubbles.
 */
@Stable
internal class ChatComposerState(initialText: String) {
    var fieldValue by mutableStateOf(TextFieldValue(initialText))
    var pendingSlashCursor by mutableStateOf<Int?>(null)
    var pendingSelectFirstPlaceholder by mutableStateOf(false)
    var pendingPlaceholderSearchStart by mutableIntStateOf(0)
    var isSlashPickerDismissed by mutableStateOf(false)
    var activeSlashMatch by mutableStateOf<com.antigravity.mobile.data.model.SlashQueryMatch?>(null)
    var slashHighlightedIndex by mutableStateOf<Int?>(null)
    var mentionHighlightedIndex by mutableStateOf<Int?>(null)
    var suppressDraftTextBox by mutableStateOf(false)
    var stayInTextEditor by mutableStateOf(false)
    var isInlineInputMounted by mutableStateOf(false)
    var hasPendingInlineFocus by mutableStateOf(false)
        private set
    var pendingInlineFocusNonce by mutableIntStateOf(0)
        private set
    var pendingInlineFocusShowKeyboard by mutableStateOf(false)
        private set
    private var wasComposing: Boolean = false
    var lastCompositionEndUptimeMs: Long = 0L
        private set

    fun updateFieldValue(
        newValue: TextFieldValue,
        nowUptimeMs: Long = android.os.SystemClock.uptimeMillis()
    ) {
        val nowComposing = newValue.composition != null
        if (wasComposing && !nowComposing) {
            lastCompositionEndUptimeMs = nowUptimeMs
        }
        wasComposing = nowComposing
        fieldValue = newValue
    }

    fun isComposingOrRecentlyEnded(
        nowUptimeMs: Long = android.os.SystemClock.uptimeMillis()
    ): Boolean {
        return ChatKeyboardShortcutPolicy.isComposingOrRecentlyEnded(
            isComposing = fieldValue.composition != null,
            nowUptimeMs = nowUptimeMs,
            lastCompositionEndUptimeMs = lastCompositionEndUptimeMs
        )
    }

    fun requestInlineInputFocus(
        showKeyboard: Boolean = true,
        revealTextEditor: Boolean = false
    ) {
        if (revealTextEditor) {
            suppressDraftTextBox = false
            stayInTextEditor = true
        }
        pendingInlineFocusShowKeyboard = showKeyboard
        hasPendingInlineFocus = true
        pendingInlineFocusNonce += 1
    }

    fun cancelPendingInlineInputFocus() {
        hasPendingInlineFocus = false
        pendingInlineFocusShowKeyboard = false
    }

    fun consumePendingInlineInputFocus(targetNonce: Int) {
        if (pendingInlineFocusNonce == targetNonce) {
            hasPendingInlineFocus = false
            pendingInlineFocusShowKeyboard = false
        }
    }
}

internal fun ChatScreenUiHost.isBtwComposerDraft(inputText: String): Boolean {
    val slashCmds = uiState.selectedSlashCommands
    return (slashCmds.size == 1 && slashCmds[0].name.equals("btw", ignoreCase = true)) ||
        (slashCmds.isEmpty() && com.antigravity.mobile.data.model.SlashCommandFilter.parseTypedBtw(inputText.trim()) != null)
}

internal fun ChatScreenUiHost.canScheduleCurrentDraft(inputText: String): Boolean {
    return uiState.parentConversationId.isNullOrBlank() && !isBtwComposerDraft(inputText)
}

internal fun ChatScreenUiHost.handleSendSlideAction(
    action: com.antigravity.mobile.ui.components.SendSlideAction
) {
    when (action) {
        com.antigravity.mobile.ui.components.SendSlideAction.IMMEDIATE -> {
            dispatchComposerSend(
                deliveryOverride = com.antigravity.mobile.ui.viewmodel.SendDeliveryOverride.IMMEDIATE,
                collapseExpandedOnSend = isInputExpanded
            )
        }
        com.antigravity.mobile.ui.components.SendSlideAction.QUEUE -> {
            dispatchComposerSend(
                deliveryOverride = com.antigravity.mobile.ui.viewmodel.SendDeliveryOverride.QUEUE,
                collapseExpandedOnSend = isInputExpanded
            )
        }
        com.antigravity.mobile.ui.components.SendSlideAction.SCHEDULE -> {
            dismissKeyboard()
            isInputExpanded = false
            editingScheduledPrompt = null
            showSchedulePromptDialog = true
        }
    }
}

internal fun ChatScreenUiHost.canAlternateSendDraft(
    inputText: String,
    isActivelyRunning: Boolean
): Boolean {
    val hasAttachments = uiState.selectedImages.isNotEmpty() ||
        uiState.selectedFiles.isNotEmpty() ||
        uiState.selectedSlashCommands.isNotEmpty() ||
        uiState.selectedContextItems.isNotEmpty()
    val hasSendableDraft = inputText.isNotBlank() || hasAttachments
    val hasUnuploadedFiles = uiState.selectedFiles.any { !it.isUploaded }
    if (!hasSendableDraft || hasUnuploadedFiles) return false
    val isBusyOrQueued = isActivelyRunning || uiState.queuedMessages.isNotEmpty()
    val cid = uiState.cascadeId
    val isDraftCid = cid.isBlank() || cid.startsWith("local_draft_") || cid.startsWith("draft_")
    return isBusyOrQueued && !isDraftCid && !isBtwComposerDraft(inputText)
}

internal fun ChatScreenUiHost.dispatchComposerSend(
    deliveryOverride: SendDeliveryOverride,
    collapseExpandedOnSend: Boolean
) {
    val rawInput = viewModel.inputText.value
    val hasAttachments = uiState.selectedImages.isNotEmpty() ||
        uiState.selectedFiles.isNotEmpty() ||
        uiState.selectedSlashCommands.isNotEmpty() ||
        uiState.selectedContextItems.isNotEmpty()
    val hasSendableDraft = rawInput.isNotBlank() || hasAttachments
    val hasUnuploadedFiles = uiState.selectedFiles.any { !it.isUploaded }
    if (!hasSendableDraft || hasUnuploadedFiles) return

    val performSend: (String) -> Unit = { effectiveText ->
        val trimmedSend = effectiveText.trim()
        val slashCmds = uiState.selectedSlashCommands
        val isSlashBtw = slashCmds.size == 1 && slashCmds[0].name.equals("btw", ignoreCase = true)
        val parsedTypedBtw = if (slashCmds.isEmpty()) {
            com.antigravity.mobile.data.model.SlashCommandFilter.parseTypedBtw(trimmedSend)
        } else {
            null
        }
        val cid = uiState.cascadeId
        val isDraftCid = cid.isBlank() || cid.startsWith("local_draft_") || cid.startsWith("draft_")

        if (isSlashBtw || parsedTypedBtw != null) {
            val q = if (isSlashBtw) trimmedSend else (parsedTypedBtw ?: "")
            val hasExtras = uiState.selectedImages.isNotEmpty() ||
                uiState.selectedFiles.isNotEmpty() ||
                uiState.selectedContextItems.isNotEmpty()
            if (!viewModel.checkFilesReadyForBtw()) {
                // attachmentNotice already updated; keep draft intact
            } else if ((q.isNotEmpty() || hasExtras) && !isDraftCid) {
                dismissKeyboard()
                if (collapseExpandedOnSend) isInputExpanded = false
                composerState.stayInTextEditor = false
                composerState.suppressDraftTextBox = false
                val snap = viewModel.consumeDraftForBtw(effectiveText)
                coroutineScope.launch {
                    val ok = viewModel.startBtwAndOpen(
                        question = q,
                        images = snap.images,
                        files = snap.files,
                        contextItems = snap.contextItems
                    ) { newId, newTitle ->
                        openChildConversation(newId, newTitle)
                    }
                    if (!ok) viewModel.restoreDraftForBtw(snap)
                }
            } else {
                dismissKeyboard()
                if (collapseExpandedOnSend) isInputExpanded = false
                composerState.stayInTextEditor = false
                composerState.suppressDraftTextBox = false
                if (!hasExtras) {
                    viewModel.onInputTextChanged("")
                    viewModel.clearSlashCommands()
                }
                btwAnchorStepIndex = null
                btwAnchorPreview = null
                btwSelectedQuote = null
                showBtwSheet = true
            }
        } else {
            val hasActiveBgWork = uiState.runningTasks.hasBlockingTasks || uiState.subagents.any { it.isRunning }
            if (deliveryOverride == SendDeliveryOverride.IMMEDIATE && hasActiveBgWork && !isDraftCid) {
                queuedItemToSendNow = null
                pendingSendAllMergedConfirm = false
                pendingForceImmediateDraftConfirm = true
                showSendQueuedNowConfirmDialog = true
            } else {
                dismissKeyboard()
                if (collapseExpandedOnSend) isInputExpanded = false
                composerState.stayInTextEditor = false
                composerState.suppressDraftTextBox = false
                viewModel.sendCurrentMessage(deliveryOverride = deliveryOverride)
            }
        }
    }

    if (dictationManager.isDictating.value || dictationManager.isFinalizing.value) {
        coroutineScope.launch {
            val result = dictationManager.stopAndFlushResult(timeoutMs = 15_000L)
            val currentDraft = viewModel.inputText.value
            val finalDraft = if (result.userEditedManually) {
                currentDraft
            } else {
                result.text.ifBlank { currentDraft }
            }
            if (finalDraft != currentDraft) {
                viewModel.onInputTextChanged(finalDraft)
            }
            performSend(finalDraft)
        }
    } else {
        performSend(rawInput)
    }
}

internal fun ChatScreenUiHost.handleFinishAlwaysMicAutoSend() {
    if (!dictationManager.isDictating.value && !dictationManager.isFinalizing.value) return
    if (dictationManager.isAutoSendingHoldResult.value) return
    dictationManager.setAutoSendingHoldResult(true)
    coroutineScope.launch {
        try {
            val result = dictationManager.stopAndFlushResult(timeoutMs = 15_000L)
            dictationManager.setAutoSendingHoldResult(false)
            val trimmed = result.text.trim()
            if (result.canAutoSend) {
                viewModel.onInputTextChanged(trimmed)
                composerState.suppressDraftTextBox = false
                composerState.stayInTextEditor = false
                dispatchComposerSend(
                    deliveryOverride = SendDeliveryOverride.AUTO,
                    collapseExpandedOnSend = false
                )
            } else if (trimmed.isNotEmpty()) {
                viewModel.onInputTextChanged(trimmed)
                composerState.requestInlineInputFocus(showKeyboard = true, revealTextEditor = true)
            }
        } finally {
            dictationManager.setAutoSendingHoldResult(false)
        }
    }
}

internal fun ChatScreenUiHost.handleStopLockedDictationToEdit() {
    dictationManager.setHoldLocked(false)
    dictationManager.stop()
    composerState.requestInlineInputFocus(showKeyboard = true, revealTextEditor = true)
}

internal fun ChatScreenUiHost.handleSendLockedDictation() {
    if (dictationManager.isAutoSendingHoldResult.value) return
    dictationManager.setAutoSendingHoldResult(true)
    coroutineScope.launch {
        try {
            val result = dictationManager.stopAndFlushResult(timeoutMs = 15_000L)
            dictationManager.setAutoSendingHoldResult(false)
            if (!result.userEditedManually && result.text.trim().isNotEmpty()) {
                viewModel.onInputTextChanged(result.text)
            }
            dispatchComposerSend(
                deliveryOverride = SendDeliveryOverride.AUTO,
                collapseExpandedOnSend = false
            )
        } finally {
            dictationManager.setAutoSendingHoldResult(false)
        }
    }
}

internal fun ChatScreenUiHost.selectSlashOptionFromComposer(
    option: com.antigravity.mobile.data.model.SlashCommandOption,
    cursorForStrip: Int,
    fromExpandedOverlay: Boolean
) {
    composerState.isSlashPickerDismissed = false
    composerState.slashHighlightedIndex = null
    if (option.name.equals("workflow", ignoreCase = true)) {
        val nextCursor = viewModel.stripTrailingSlashQuery(cursorForStrip)
        composerState.pendingSlashCursor = nextCursor
        if (fromExpandedOverlay) isInputExpanded = false
        showWorkflowTemplateSheet = true
    } else {
        com.antigravity.mobile.ui.components.SlashUsageLocalStore.record(context, option.name)
        val nextCursor = viewModel.selectSlashCommand(option, cursorForStrip)
        composerState.pendingSlashCursor = nextCursor
    }
}

internal fun ChatScreenUiHost.selectMentionItemFromComposer(
    item: com.antigravity.mobile.data.model.ContextMentionItem
) {
    val curInput = viewModel.inputText.value
    val fv = composerState.fieldValue
    val cursor = if (fv.selection.collapsed) fv.selection.start else curInput.length
    val (stripped, nextCursor) = com.antigravity.mobile.data.model.SlashCommandFilter.stripActiveAtMention(curInput, cursor)
    if (stripped != curInput) {
        composerState.pendingSlashCursor = nextCursor
        viewModel.onInputTextChanged(stripped)
    }
    composerState.mentionHighlightedIndex = null
    viewModel.addContextMention(item)
}

internal fun ChatScreenUiHost.isSlashPickerCurrentlyVisible(): Boolean {
    val slashQuery = composerState.activeSlashMatch?.query?.takeIf { !composerState.isSlashPickerDismissed }
    return slashQuery != null && !uiState.showMentionPicker
}

internal fun ChatScreenUiHost.hasAnyActiveChatSlidePicker(): Boolean {
    return modelSlidePickerState.isPresented ||
        permissionSlidePickerState.isPresented ||
        workflowSlidePickerState.isPresented ||
        commitSlidePickerState.isPresented ||
        sendSlidePickerState.isPresented
}

internal fun ChatScreenUiHost.isChatInWindowOverlayBlockingGlobalShortcuts(): Boolean {
    return isInputExpanded ||
        hasAnyActiveChatSlidePicker() ||
        (showAttachmentSheet && useGlassAttachmentPopover) ||
        isOverviewHubExpanded ||
        uiState.showMentionPicker ||
        isSlashPickerCurrentlyVisible()
}

internal fun ChatScreenUiHost.handleComposerPreviewKeyEvent(
    keyEvent: androidx.compose.ui.input.key.KeyEvent,
    fromExpandedOverlay: Boolean
): Boolean {
    val native = keyEvent.nativeKeyEvent
    val isMentionOpen = uiState.showMentionPicker
    val activeSlashMatch = composerState.activeSlashMatch
    val slashQuery = activeSlashMatch?.query?.takeIf { !composerState.isSlashPickerDismissed }
    val isSlashOpen = slashQuery != null && !isMentionOpen
    val filteredSlashCommands = if (!isMentionOpen && slashQuery != null) {
        com.antigravity.mobile.data.model.SlashCommandFilter.filter(uiState.slashCommands, slashQuery)
    } else {
        emptyList()
    }
    val isActivelyRunning = uiState.isRunning ||
        uiState.isAwaitingResponse ||
        uiState.runningTasks.hasBlockingTasks ||
        (fromExpandedOverlay && (uiState.subagents.any { it.isRunning } || uiState.queuedMessages.isNotEmpty()))
    val inputNow = viewModel.inputText.value
    val canAlternate = canAlternateSendDraft(inputNow, isActivelyRunning)

    val action = ChatKeyboardShortcutPolicy.resolveComposerKey(
        action = native.action,
        keyCode = native.keyCode,
        repeatCount = native.repeatCount,
        isCtrlPressed = native.isCtrlPressed,
        isMetaPressed = native.isMetaPressed,
        isAltPressed = native.isAltPressed,
        isShiftPressed = native.isShiftPressed,
        isComposing = composerState.fieldValue.composition != null,
        nowUptimeMs = native.eventTime,
        lastCompositionEndUptimeMs = composerState.lastCompositionEndUptimeMs,
        isPickerOpen = isMentionOpen || isSlashOpen,
        canAlternateSend = canAlternate
    ) ?: return false

    return when (action) {
        ChatComposerKeyAction.SEND_DEFAULT -> {
            if (fromExpandedOverlay) haptic.light()
            dispatchComposerSend(
                deliveryOverride = SendDeliveryOverride.AUTO,
                collapseExpandedOnSend = fromExpandedOverlay
            )
            true
        }
        ChatComposerKeyAction.SEND_ALTERNATE -> {
            haptic.medium()
            val override = if (!isImmediateDeliveryStrategy) {
                SendDeliveryOverride.IMMEDIATE
            } else {
                SendDeliveryOverride.QUEUE
            }
            dispatchComposerSend(
                deliveryOverride = override,
                collapseExpandedOnSend = fromExpandedOverlay
            )
            true
        }
        ChatComposerKeyAction.PICKER_MOVE_PREV -> {
            if (isMentionOpen) {
                composerState.mentionHighlightedIndex = PickerKeyboardNavigator.movePrevious(
                    composerState.mentionHighlightedIndex,
                    uiState.mentionCandidates.size
                )
            } else {
                composerState.slashHighlightedIndex = PickerKeyboardNavigator.movePrevious(
                    composerState.slashHighlightedIndex,
                    filteredSlashCommands.size
                )
            }
            true
        }
        ChatComposerKeyAction.PICKER_MOVE_NEXT -> {
            if (isMentionOpen) {
                composerState.mentionHighlightedIndex = PickerKeyboardNavigator.moveNext(
                    composerState.mentionHighlightedIndex,
                    uiState.mentionCandidates.size
                )
            } else {
                composerState.slashHighlightedIndex = PickerKeyboardNavigator.moveNext(
                    composerState.slashHighlightedIndex,
                    filteredSlashCommands.size
                )
            }
            true
        }
        ChatComposerKeyAction.PICKER_CONFIRM -> {
            if (isMentionOpen) {
                val idx = PickerKeyboardNavigator.resolvedConfirmIndex(
                    composerState.mentionHighlightedIndex,
                    uiState.mentionCandidates.size
                ) ?: return false
                haptic.light()
                selectMentionItemFromComposer(uiState.mentionCandidates[idx])
                true
            } else {
                val idx = PickerKeyboardNavigator.resolvedConfirmIndex(
                    composerState.slashHighlightedIndex,
                    filteredSlashCommands.size
                ) ?: return false
                haptic.light()
                val cursorForStrip = activeSlashMatch?.endIndex ?: composerState.fieldValue.selection.start
                selectSlashOptionFromComposer(
                    option = filteredSlashCommands[idx],
                    cursorForStrip = cursorForStrip,
                    fromExpandedOverlay = fromExpandedOverlay
                )
                true
            }
        }
        ChatComposerKeyAction.PICKER_DISMISS -> {
            if (isMentionOpen) {
                composerState.mentionHighlightedIndex = null
                viewModel.closeMentionPicker(userDismissed = true)
            } else {
                composerState.slashHighlightedIndex = null
                composerState.isSlashPickerDismissed = true
            }
            true
        }
    }
}

internal fun ChatScreenUiHost.hasDismissibleChatEscapeTarget(): Boolean {
    val action = ChatKeyboardShortcutPolicy.resolveChatEscapeAction(
        isComposingOrGrace = composerState.isComposingOrRecentlyEnded(),
        hasActiveSlidePicker = hasAnyActiveChatSlidePicker(),
        isGlassAttachmentPopoverOpen = showAttachmentSheet && useGlassAttachmentPopover,
        isOverviewHubExpanded = isOverviewHubExpanded,
        isMentionPickerOpen = uiState.showMentionPicker,
        isSlashPickerVisible = isSlashPickerCurrentlyVisible(),
        isInputExpanded = isInputExpanded,
        isInputFocused = isInputFocused || isExpandedInputFocused
    )
    return action != null && action != ChatEscapeAction.CONSUME_NOOP
}

internal fun ChatScreenUiHost.handleChatInWindowEscape(): Boolean {
    val action = ChatKeyboardShortcutPolicy.resolveChatEscapeAction(
        isComposingOrGrace = composerState.isComposingOrRecentlyEnded(),
        hasActiveSlidePicker = hasAnyActiveChatSlidePicker(),
        isGlassAttachmentPopoverOpen = showAttachmentSheet && useGlassAttachmentPopover,
        isOverviewHubExpanded = isOverviewHubExpanded,
        isMentionPickerOpen = uiState.showMentionPicker,
        isSlashPickerVisible = isSlashPickerCurrentlyVisible(),
        isInputExpanded = isInputExpanded,
        isInputFocused = isInputFocused || isExpandedInputFocused
    ) ?: return false

    when (action) {
        ChatEscapeAction.DISMISS_SLIDE_PICKER -> {
            modelSlidePickerState.dismiss()
            permissionSlidePickerState.dismiss()
            workflowSlidePickerState.dismiss()
            commitSlidePickerState.dismiss()
            sendSlidePickerState.dismiss()
        }
        ChatEscapeAction.DISMISS_ATTACHMENT_POPOVER -> {
            showAttachmentSheet = false
        }
        ChatEscapeAction.DISMISS_OVERVIEW_HUB -> {
            isOverviewHubExpanded = false
        }
        ChatEscapeAction.DISMISS_MENTION_PICKER -> {
            composerState.mentionHighlightedIndex = null
            viewModel.closeMentionPicker(userDismissed = true)
        }
        ChatEscapeAction.DISMISS_SLASH_PICKER -> {
            composerState.slashHighlightedIndex = null
            composerState.isSlashPickerDismissed = true
        }
        ChatEscapeAction.COLLAPSE_EXPANDED_INPUT -> {
            isInputExpanded = false
        }
        ChatEscapeAction.CLEAR_INPUT_FOCUS -> {
            focusManager.clearFocus()
        }
        ChatEscapeAction.CONSUME_NOOP -> {
            // Swallow bare Escape inside ChatScreen so OEM ROMs never map it to Back exit,
            // and never skip/reject InteractionCard approvals or cancel active runs.
        }
    }
    return true
}

/**
 * Non-inline restartable recomposition boundary used to isolate narrow state slices (composer
 * text, draft conflicts, voice narration ticks, slash picker) from [ChatScreen] root.
 */
@Composable
internal fun ChatScopedBoundary(content: @Composable () -> Unit) {
    content()
}

@Composable
internal fun ChatDraftConflictBannerSlot(
    viewModel: ChatViewModel
) {
    val activeDraftConflict by viewModel.activeDraftConflict.collectAsStateWithLifecycle()
    activeDraftConflict?.let { conflict ->
        DraftConflictBanner(
            conflict = conflict,
            onUseRemote = { viewModel.resolveDraftConflictUseRemote() },
            onKeepLocal = { viewModel.resolveDraftConflictKeepLocal() },
            onMergeBoth = { viewModel.resolveDraftConflictMergeBoth() }
        )
    }
}

@Composable
internal fun ChatComposerStateSync(
    viewModel: ChatViewModel,
    composerState: ChatComposerState,
    compat: com.antigravity.mobile.data.model.GatewayCompat,
    showMentionPicker: Boolean,
    focusRequester: FocusRequester,
    keyboardController: androidx.compose.ui.platform.SoftwareKeyboardController?
) {
    val inputText by viewModel.inputText.collectAsStateWithLifecycle()
    val fieldValue = composerState.fieldValue
    val pendingSelect = composerState.pendingSelectFirstPlaceholder

    LaunchedEffect(inputText) {
        val latestModelText = viewModel.inputText.value
        if (composerState.fieldValue.text != latestModelText) {
            val targetCursor = (composerState.pendingSlashCursor ?: latestModelText.length).coerceIn(0, latestModelText.length)
            composerState.pendingSlashCursor = null
            composerState.fieldValue = TextFieldValue(
                text = latestModelText,
                selection = TextRange(targetCursor)
            )
        }
    }

    val hasPendingInlineFocus = composerState.hasPendingInlineFocus
    val pendingInlineFocusNonce = composerState.pendingInlineFocusNonce
    val isInlineInputMounted = composerState.isInlineInputMounted

    LaunchedEffect(hasPendingInlineFocus, pendingInlineFocusNonce, isInlineInputMounted) {
        if (!hasPendingInlineFocus) return@LaunchedEffect
        val targetNonce = pendingInlineFocusNonce
        if (!isInlineInputMounted) {
            // Wait briefly for BasicTextField to attach (e.g., right after toggling out of the
            // WeChat hold-to-talk voice bar). Expire stale requests if the text field never mounts
            // (e.g., subagent read-only bar) so they cannot hijack focus later.
            kotlinx.coroutines.delay(500L)
            composerState.consumePendingInlineInputFocus(targetNonce)
            return@LaunchedEffect
        }
        val showKeyboard = composerState.pendingInlineFocusShowKeyboard
        androidx.compose.runtime.withFrameNanos { }
        if (!composerState.isInlineInputMounted ||
            !composerState.hasPendingInlineFocus ||
            composerState.pendingInlineFocusNonce != targetNonce
        ) {
            return@LaunchedEffect
        }
        val focused = focusRequester.requestFocusSafely()
        if (focused && showKeyboard) {
            keyboardController?.show()
        }
        composerState.consumePendingInlineInputFocus(targetNonce)
    }

    LaunchedEffect(pendingSelect, inputText) {
        if (composerState.pendingSelectFirstPlaceholder) {
            composerState.pendingSelectFirstPlaceholder = false
            val searchStart = composerState.pendingPlaceholderSearchStart.coerceIn(0, inputText.length)
            composerState.pendingPlaceholderSearchStart = 0
            val firstMatch = BracketPlaceholderRegex.find(inputText, startIndex = searchStart)
            if (firstMatch != null) {
                kotlinx.coroutines.delay(80)
                composerState.fieldValue = TextFieldValue(
                    text = inputText,
                    selection = TextRange(firstMatch.range.first, firstMatch.range.last + 1)
                )
                composerState.requestInlineInputFocus(showKeyboard = true, revealTextEditor = true)
            } else {
                composerState.fieldValue = TextFieldValue(
                    text = inputText,
                    selection = TextRange(inputText.length)
                )
                composerState.requestInlineInputFocus(showKeyboard = true, revealTextEditor = true)
            }
        }
    }

    var previousSlashStartForReset by remember { mutableStateOf<Int?>(null) }
    var previousInputLenForSlash by remember { mutableIntStateOf(inputText.length) }
    val computedSlashMatch = remember(fieldValue, inputText, compat) {
        if (!compat.isAvailable(com.antigravity.mobile.data.model.GatewayFeature.SLASH)) {
            null
        } else if (fieldValue.text == inputText && fieldValue.selection.collapsed && fieldValue.composition == null) {
            com.antigravity.mobile.data.model.SlashCommandFilter.match(
                fieldValue.text,
                fieldValue.selection.start
            )
        } else {
            null
        }
    }
    LaunchedEffect(computedSlashMatch, fieldValue.text, fieldValue.selection.start) {
        if (composerState.activeSlashMatch != computedSlashMatch) {
            composerState.activeSlashMatch = computedSlashMatch
        }
        val len = fieldValue.text.length
        val cursor = fieldValue.selection.start
        val typedSlashAtCursor = len > previousInputLenForSlash &&
            cursor > 0 &&
            cursor <= len &&
            fieldValue.text[cursor - 1] == '/'
        if (computedSlashMatch == null) {
            composerState.isSlashPickerDismissed = false
            previousSlashStartForReset = null
        } else if (typedSlashAtCursor || previousSlashStartForReset != computedSlashMatch.slashIndex) {
            composerState.isSlashPickerDismissed = false
            previousSlashStartForReset = computedSlashMatch.slashIndex
        }
        previousInputLenForSlash = len
    }

    var previousInputLenForMention by remember { mutableIntStateOf(inputText.length) }
    val latestShowMentionPicker by rememberUpdatedState(showMentionPicker)
    LaunchedEffect(fieldValue, inputText) {
        if (fieldValue.text != inputText) return@LaunchedEffect
        val len = fieldValue.text.length
        if (!fieldValue.selection.collapsed) {
            if (latestShowMentionPicker && !viewModel.isMentionPickerManual) {
                viewModel.closeMentionPicker(userDismissed = false)
            }
            previousInputLenForMention = len
            return@LaunchedEffect
        }
        if (fieldValue.composition != null) {
            previousInputLenForMention = len
            return@LaunchedEffect
        }
        val cursor = fieldValue.selection.start
        val query = com.antigravity.mobile.data.model.SlashCommandFilter.atMentionQuery(fieldValue.text, cursor)
        if (query != null) {
            if (query.isEmpty() && len > previousInputLenForMention) {
                viewModel.isMentionPickerDismissedForCurrentAt = false
            }
            if (!viewModel.isMentionPickerDismissedForCurrentAt) {
                if (!latestShowMentionPicker) {
                    viewModel.openMentionPicker(query, manual = false)
                } else if (!viewModel.isMentionPickerManual) {
                    viewModel.searchContextMentions(query)
                }
            }
        } else {
            viewModel.isMentionPickerDismissedForCurrentAt = false
            if (latestShowMentionPicker && !viewModel.isMentionPickerManual) {
                viewModel.closeMentionPicker(userDismissed = false)
            }
        }
        previousInputLenForMention = len
    }
}
