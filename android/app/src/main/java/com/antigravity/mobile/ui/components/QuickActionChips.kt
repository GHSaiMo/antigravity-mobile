package com.antigravity.mobile.ui.components

import android.animation.ValueAnimator
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.detectDragGesturesAfterLongPress
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.ArrowUpward
import androidx.compose.material.icons.filled.AutoAwesome
import androidx.compose.material.icons.filled.Bolt
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Shield
import androidx.compose.material.icons.filled.Tune
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.compositeOver
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import kotlin.math.PI
import kotlin.math.cos
import kotlin.math.sin
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.LayoutCoordinates
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntRect
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Popup
import androidx.compose.ui.window.PopupPositionProvider
import androidx.compose.ui.window.PopupProperties
import com.antigravity.mobile.data.model.ModelDefaults
import com.antigravity.mobile.data.model.ModelEffortRank
import com.antigravity.mobile.data.model.ModelsResponse
import com.antigravity.mobile.data.model.SlashCommandOption
import com.antigravity.mobile.data.model.WorkflowTemplateRecord
import com.antigravity.mobile.data.service.ModelPickerQuotaCache
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.modelProviderAccent

private class ChipCoordsHolder(
    var coords: LayoutCoordinates? = null
) {
    fun currentBoundsInRoot(): Rect {
        val c = coords
        return if (c != null && c.isAttached) c.boundsInRoot() else Rect.Zero
    }
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
fun QuickActionChips(
    activeModel: String,
    isAnimatingModelChip: Boolean = false,
    onToggleModel: () -> Unit,
    onSelectModel: (String) -> Unit = {},
    modelCatalog: ModelsResponse? = null,
    modelSlidePickerState: ModelSlidePickerState? = null,
    onAddImage: () -> Unit,
    onAddImageLongClick: (() -> Unit)? = null,
    suggestedResponses: List<String> = emptyList(),
    isPredictedSuggestion: Boolean = false,
    suggestedReplyTapToSend: Boolean = false,
    onSelectSuggestion: (String) -> Unit = {},
    onSendSuggestion: (String) -> Unit = {},
    onDismissSuggestion: (String) -> Unit = {},
    selectedSlashCommands: List<SlashCommandOption> = emptyList(),
    onRemoveSlashCommand: (SlashCommandOption) -> Unit = {},
    onCommitAndPush: () -> Unit,
    commitLabel: String = "Commit",
    showCommit: Boolean = true,
    canCommit: Boolean = false,
    commitSlidePickerState: CommitSlidePickerState? = null,
    onSelectCommitAction: (String) -> Unit = {},
    onShowChanges: () -> Unit,
    showChanges: Boolean = true,
    onShowWorkflowTemplates: (() -> Unit)? = null,
    workflowSlidePickerState: WorkflowSlidePickerState? = null,
    workflowTemplates: List<WorkflowTemplateRecord> = emptyList(),
    onSelectWorkflowPrompt: (String) -> Unit = {},
    onOpenWorkflowSetup: () -> Unit = {},
    showContinue: Boolean,
    onContinue: () -> Unit,
    onDismissContinue: (() -> Unit)? = null,
    showProceed: Boolean,
    onProceed: () -> Unit,
    onDismissProceed: (() -> Unit)? = null,
    allowModelLongPressTip: Boolean = true,
    onLongPressTipShown: () -> Unit = {},
    allowFavoriteModelsTip: Boolean = false,
    shownModelTipThisVisit: Boolean = false,
    onFavoriteModelsTipShown: () -> Unit = {},
    onOpenFavoriteModelSettings: (() -> Unit)? = null,
    showPermissionChip: Boolean = false,
    effectivePermissionMode: String = "strict",
    isPermissionOverridden: Boolean = false,
    globalPermissionMode: String = "strict",
    showPermissionSandboxLabels: Boolean = true,
    permissionSlidePickerState: PermissionSlidePickerState? = null,
    onSelectPermissionMode: ((String) -> Unit)? = null,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val langPref by L10n.currentLangFlow.collectAsState()
    val localeTags = LocalConfiguration.current.locales.toLanguageTags()
    val currentLang = remember(langPref, localeTags) { L10n.currentLang }
    val compactName = remember(activeModel, modelCatalog, currentLang) {
        ModelDefaults.compactDisplayName(activeModel, modelCatalog?.models.orEmpty(), currentLang)
    }
    val providerKind = remember(activeModel) {
        ModelDefaults.providerKind(activeModel)
    }
    val chipTextColor = colors.modelProviderAccent(providerKind)
    val haptic = com.antigravity.mobile.ui.util.rememberHaptic()
    val hapticFeedback = LocalHapticFeedback.current
    val density = LocalDensity.current
    val modelChipCoords = remember { ChipCoordsHolder() }
    val permissionChipCoords = remember { ChipCoordsHolder() }
    val workflowChipCoords = remember { ChipCoordsHolder() }
    val commitChipCoords = remember { ChipCoordsHolder() }
    var hasModelChipLaidOut by remember { mutableStateOf(false) }
    var favoriteTipAnchorBounds by remember { mutableStateOf(Rect.Zero) }
    var rowViewportWidthDp by remember { mutableStateOf(0.dp) }
    val latestWorkflowTemplates by rememberUpdatedState(workflowTemplates)
    val latestOnLongPressTipShown by rememberUpdatedState(onLongPressTipShown)
    val latestOnFavoriteModelsTipShown by rememberUpdatedState(onFavoriteModelsTipShown)
    val latestOnOpenFavoriteModelSettings by rememberUpdatedState(onOpenFavoriteModelSettings)
    val latestEffectivePermissionMode by rememberUpdatedState(effectivePermissionMode)
    val latestIsPermissionOverridden by rememberUpdatedState(isPermissionOverridden)
    val latestGlobalPermissionMode by rememberUpdatedState(globalPermissionMode)
    val latestShowPermissionSandboxLabels by rememberUpdatedState(showPermissionSandboxLabels)
    val latestOnSelectPermissionMode by rememberUpdatedState(onSelectPermissionMode)
    val maxSuggestionBubbleWidth = if (rowViewportWidthDp > 0.dp) {
        // 左右 16dp*2 内边距 + 34dp (+) + 8dp 间距 + 6dp 右上角小叉留白；优先单行向右延伸挤出模型胶囊，占满可视宽度后再折行
        (rowViewportWidthDp - 32.dp - 34.dp - 8.dp - 6.dp).coerceAtLeast(180.dp)
    } else {
        300.dp
    }

    val context = androidx.compose.ui.platform.LocalContext.current
    var showLongPressTip by remember { mutableStateOf(false) }
    var showFavoriteModelsTip by remember { mutableStateOf(false) }
    val canShowModelLongPressTip = allowModelLongPressTip && suggestedResponses.isEmpty()
    val canShowFavoriteModelsTip = allowFavoriteModelsTip &&
        suggestedResponses.isEmpty() &&
        onOpenFavoriteModelSettings != null

    val dismissTip: () -> Unit = {
        if (showLongPressTip) {
            showLongPressTip = false
        }
        if (showFavoriteModelsTip) {
            showFavoriteModelsTip = false
        }
    }

    LaunchedEffect(canShowModelLongPressTip) {
        if (!canShowModelLongPressTip) {
            showLongPressTip = false
            return@LaunchedEffect
        }
        val hasSeen = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
            com.antigravity.mobile.data.service.DiscoveryTooltipManager.hasSeenModelLongPressTip(context)
        }
        if (!hasSeen) {
            kotlinx.coroutines.delay(600)
            val stillUnseen = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
                !com.antigravity.mobile.data.service.DiscoveryTooltipManager.hasSeenModelLongPressTip(context)
            }
            if (stillUnseen &&
                modelSlidePickerState?.isPresented != true
            ) {
                com.antigravity.mobile.data.service.DiscoveryTooltipManager.markModelLongPressTipSeen(context)
                showLongPressTip = true
                latestOnLongPressTipShown()
                kotlinx.coroutines.delay(5000)
                showLongPressTip = false
            }
        }
    }

    LaunchedEffect(
        canShowFavoriteModelsTip,
        modelCatalog?.live,
        modelCatalog?.modelPreferences?.customized,
        shownModelTipThisVisit,
        hasModelChipLaidOut
    ) {
        val isCustomized = modelCatalog?.modelPreferences?.customized == true
        if (isCustomized) {
            com.antigravity.mobile.data.service.DiscoveryTooltipManager.markFavoriteModelsTipSeen(context)
            showFavoriteModelsTip = false
            return@LaunchedEffect
        }
        if (!canShowFavoriteModelsTip || !hasModelChipLaidOut) {
            showFavoriteModelsTip = false
            return@LaunchedEffect
        }
        val hasLiveCatalog = modelCatalog?.live == true
        val canShowInitially = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
            com.antigravity.mobile.data.service.DiscoveryTooltipManager.canShowFavoriteModelsTip(
                context = context,
                hasLiveCatalog = hasLiveCatalog,
                isCustomized = false,
                shownModelTipThisVisit = shownModelTipThisVisit
            )
        }
        if (!canShowInitially) {
            return@LaunchedEffect
        }
        kotlinx.coroutines.delay(750)
        val liveNow = modelCatalog?.live == true
        val customizedNow = modelCatalog?.modelPreferences?.customized == true
        val currentAnchor = modelChipCoords.currentBoundsInRoot()
        if (!showLongPressTip &&
            modelSlidePickerState?.isPresented != true &&
            currentAnchor.width > 0f &&
            kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
                com.antigravity.mobile.data.service.DiscoveryTooltipManager.canShowFavoriteModelsTip(
                    context = context,
                    hasLiveCatalog = liveNow,
                    isCustomized = customizedNow,
                    shownModelTipThisVisit = shownModelTipThisVisit
                )
            }
        ) {
            com.antigravity.mobile.data.service.DiscoveryTooltipManager.markFavoriteModelsTipSeen(
                context = context,
                markSessionShown = true
            )
            favoriteTipAnchorBounds = currentAnchor
            showFavoriteModelsTip = true
            latestOnFavoriteModelsTipShown()
            kotlinx.coroutines.delay(5500)
            showFavoriteModelsTip = false
        }
    }

    val chipMinHeight = if (density.fontScale > 1.15f) 38.dp else 32.dp
    com.antigravity.mobile.ui.theme.ProvideCappedFontScale(1.35f) {
    Row(
        modifier = modifier
            .fillMaxWidth()
            .onSizeChanged { size ->
                val measured = with(density) { size.width.toDp() }
                if (measured > 0.dp && kotlin.math.abs((measured - rowViewportWidthDp).value) > 0.5f) {
                    rowViewportWidthDp = measured
                }
            }
            .horizontalScroll(rememberScrollState())
            .padding(start = 16.dp, end = 16.dp, top = 8.dp, bottom = 2.dp),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalAlignment = Alignment.Top
    ) {
        // 1. Add Image ➕ (long press for @ Mention)
        Box(
            modifier = Modifier
                .height(chipMinHeight)
                .width(if (density.fontScale > 1.15f) 38.dp else 34.dp)
                .clip(RoundedCornerShape(10.dp))
                .background(colors.surface)
                .border(1.dp, colors.border, RoundedCornerShape(10.dp))
                .combinedClickable(
                    onClick = {
                        dismissTip()
                        haptic.light()
                        onAddImage()
                    },
                    onLongClick = {
                        dismissTip()
                        haptic.medium()
                        onAddImageLongClick?.invoke()
                    }
                ),
            contentAlignment = Alignment.Center
        ) {
            Icon(
                imageVector = Icons.Default.Add,
                contentDescription = "添加附件".loc,
                tint = colors.accentIndigo,
                modifier = Modifier.size(16.dp)
            )
        }

        // 1a. Continue / Proceed 主动作按钮前置到 ➕ 右侧，免去向右滑动查找
        if (showContinue) {
            Row(
                modifier = Modifier
                    .heightIn(min = chipMinHeight)
                    .clip(RoundedCornerShape(10.dp))
                    .background(colors.accentBlue)
                    .clickable {
                        haptic.medium()
                        onContinue()
                    }
                    .padding(horizontal = 14.dp, vertical = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                val continueLabel = when (L10n.currentLang) {
                    L10n.AppLang.ZH -> "继续"
                    L10n.AppLang.ZH_HANT -> "繼續"
                    L10n.AppLang.JA -> "続ける"
                    L10n.AppLang.TR -> "Devam"
                    L10n.AppLang.VI -> "Tiếp tục"
                    L10n.AppLang.KO -> "계속"
                    L10n.AppLang.PT_BR -> "Continuar"
                    L10n.AppLang.RU -> "Продолжить"
                    L10n.AppLang.ES -> "Continuar"
                    L10n.AppLang.DE -> "Weiter"
                    L10n.AppLang.FR -> "Continuer"
                    L10n.AppLang.ID -> "Lanjutkan"
                    L10n.AppLang.TH -> "ทำต่อ"
                    L10n.AppLang.IT -> "Continua"
                    L10n.AppLang.PL -> "Kontynuuj"
                    L10n.AppLang.AR -> "متابعة"
                    L10n.AppLang.UK -> "Продовжити"
                    L10n.AppLang.HE -> "המשך"
                    L10n.AppLang.MS -> "Teruskan"
                    L10n.AppLang.EN -> "Continue"
                }
                Icon(
                    imageVector = Icons.Default.PlayArrow,
                    contentDescription = continueLabel,
                    tint = Color.White,
                    modifier = Modifier.size(14.dp)
                )
                Text(
                    text = continueLabel,
                    color = Color.White,
                    fontSize = 13.sp,
                    fontWeight = FontWeight.SemiBold
                )
            }
            if (onDismissContinue != null) {
                Box(
                    modifier = Modifier
                        .heightIn(min = chipMinHeight)
                        .clip(RoundedCornerShape(10.dp))
                        .background(colors.surface)
                        .border(1.dp, colors.border, RoundedCornerShape(10.dp))
                        .clickable {
                            haptic.light()
                            onDismissContinue()
                        }
                        .padding(horizontal = 10.dp, vertical = 4.dp),
                    contentAlignment = Alignment.Center
                ) {
                    Text(
                        text = "忽略".loc,
                        color = colors.textSecondary,
                        fontSize = 12.5.sp,
                        fontWeight = FontWeight.Medium
                    )
                }
            }
        }

        if (showProceed) {
            Row(
                modifier = Modifier
                    .heightIn(min = chipMinHeight)
                    .clip(RoundedCornerShape(10.dp))
                    .background(colors.accentBlue)
                    .clickable {
                        haptic.heavy()
                        onProceed()
                    }
                    .padding(horizontal = 14.dp, vertical = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                val proceedLabel = "继续执行".loc
                Icon(
                    imageVector = Icons.Default.PlayArrow,
                    contentDescription = proceedLabel,
                    tint = Color.White,
                    modifier = Modifier.size(14.dp)
                )
                Text(
                    text = proceedLabel,
                    color = Color.White,
                    fontSize = 13.sp,
                    fontWeight = FontWeight.SemiBold
                )
            }
            if (onDismissProceed != null) {
                Box(
                    modifier = Modifier
                        .heightIn(min = chipMinHeight)
                        .clip(RoundedCornerShape(10.dp))
                        .background(colors.surface)
                        .border(1.dp, colors.border, RoundedCornerShape(10.dp))
                        .clickable {
                            haptic.light()
                            onDismissProceed()
                        }
                        .padding(horizontal = 10.dp, vertical = 4.dp),
                    contentAlignment = Alignment.Center
                ) {
                    Text(
                        text = "忽略".loc,
                        color = colors.textSecondary,
                        fontSize = 12.5.sp,
                        fontWeight = FontWeight.Medium
                    )
                }
            }
        }

        // 1b. 建议回复气泡（支持「轻点直接发送」开关：开启时轻点直接发送；关闭时轻点填框、长按 1.2 秒带进度条直发）
        suggestedResponses.forEach { suggestion ->
            SuggestedReplyChip(
                text = suggestion,
                isPredicted = isPredictedSuggestion,
                tapToSend = suggestedReplyTapToSend,
                maxBubbleWidth = maxSuggestionBubbleWidth,
                onTapFill = {
                    onSelectSuggestion(suggestion)
                },
                onHoldSend = {
                    onSendSuggestion(suggestion)
                },
                onDismiss = {
                    haptic.light()
                    onDismissSuggestion(suggestion)
                }
            )
        }

        // 2. Gemini / Claude / Orchestrator Model Switcher (Tap to cycle, Long-press + slide up/right for iOS-style picker)
        val isXHighActive = remember(activeModel, modelCatalog) {
            ModelDefaults.effortRank(activeModel, modelCatalog?.models.orEmpty()) == ModelEffortRank.EXTRA
        }
        val (xhighGlowColor, xhighRimColors) = remember(providerKind) {
            when (providerKind.lowercase()) {
                "gemini" -> Pair(
                    Color(0xFF38BDF8),
                    listOf(Color(0xFF38BDF8), Color(0xFF6366F1), Color(0xFF2563EB), Color(0xFF38BDF8))
                )
                "claude" -> Pair(
                    Color(0xFFFB923C),
                    listOf(Color(0xFFFBBF24), Color(0xFFF97316), Color(0xFFC2410C), Color(0xFFFBBF24))
                )
                "orchestrator" -> Pair(
                    Color(0xFFCBD5E1),
                    listOf(Color(0xFFE2E8F0), Color(0xFF94A3B8), Color(0xFF475569), Color(0xFFE2E8F0))
                )
                else -> Pair(
                    Color(0xFF2DD4BF),
                    listOf(Color(0xFF5EEAD4), Color(0xFF14B8A6), Color(0xFF0F766E), Color(0xFF5EEAD4))
                )
            }
        }
        val xhighRimAngleState: androidx.compose.runtime.State<Float>? =
            if (isXHighActive && isAnimatingModelChip && ValueAnimator.areAnimatorsEnabled()) {
                val transition = rememberInfiniteTransition(label = "chip_xhigh_rim")
                transition.animateFloat(
                    initialValue = 0f,
                    targetValue = 360f,
                    animationSpec = infiniteRepeatable(
                        animation = tween(durationMillis = 7200, easing = LinearEasing),
                        repeatMode = RepeatMode.Restart
                    ),
                    label = "chip_rim_angle"
                )
            } else {
                null
            }
        val chipShape = RoundedCornerShape(10.dp)
        val quotaAccount by ModelPickerQuotaCache.account.collectAsState()
        val quotaEnabled by ModelPickerQuotaCache.enabled.collectAsState()
        val quotaWeekly by ModelPickerQuotaCache.weekly.collectAsState()
        val activeQuotaPct = remember(quotaAccount, quotaEnabled, quotaWeekly, activeModel, modelCatalog) {
            if (!quotaEnabled) null
            else ModelPickerQuotaCache.remainingPercentForActiveModel(
                account = quotaAccount,
                activeModel = activeModel,
                models = modelCatalog?.models.orEmpty(),
                weekly = quotaWeekly
            )
        }
        val showLowQuotaDot = activeQuotaPct != null && activeQuotaPct <= 20.0
        Box(contentAlignment = Alignment.TopStart) {
            Box(
                modifier = Modifier
                    .heightIn(min = chipMinHeight)
                    .onGloballyPositioned { coords ->
                        modelChipCoords.coords = coords
                        if (!hasModelChipLaidOut && coords.size.width > 0) {
                            hasModelChipLaidOut = true
                        }
                    }
                    .then(
                        if (isXHighActive) {
                            Modifier.shadow(
                                elevation = 4.dp,
                                shape = chipShape,
                                ambientColor = xhighGlowColor,
                                spotColor = xhighGlowColor
                            )
                        } else {
                            Modifier
                        }
                    )
                    .clip(chipShape)
                    .then(
                        if (isXHighActive) {
                            // Match the standard model chip fill while pre-compositing onto the
                            // opaque surface color so Android's RenderNode elevation shadow
                            // (Modifier.shadow) cannot bleed through the interior.
                            Modifier.background(
                                chipTextColor.copy(alpha = 0.12f).compositeOver(colors.surface)
                            )
                        } else {
                            Modifier.background(chipTextColor.copy(alpha = 0.12f))
                        }
                    )
                    .then(
                        if (isXHighActive) {
                            Modifier.drawWithContent {
                                drawContent()
                                val strokePx = 1.35.dp.toPx()
                                val radiusPx = 10.dp.toPx()
                                val innerRadius = (radiusPx - strokePx / 2f).coerceAtLeast(0f)
                                val angle = xhighRimAngleState?.value
                                val rimBrush = if (angle != null) {
                                    val rad = angle * (PI / 180.0)
                                    val dx = (cos(rad) * size.width * 0.65).toFloat()
                                    val dy = (sin(rad) * size.height * 1.4).toFloat()
                                    Brush.linearGradient(
                                        colors = xhighRimColors,
                                        start = Offset(center.x - dx, center.y - dy),
                                        end = Offset(center.x + dx, center.y + dy)
                                    )
                                } else {
                                    Brush.linearGradient(
                                        colors = xhighRimColors,
                                        start = Offset.Zero,
                                        end = Offset(size.width, size.height)
                                    )
                                }
                                drawRoundRect(
                                    brush = rimBrush,
                                    topLeft = Offset(strokePx / 2f, strokePx / 2f),
                                    size = androidx.compose.ui.geometry.Size(
                                        size.width - strokePx,
                                        size.height - strokePx
                                    ),
                                    cornerRadius = CornerRadius(innerRadius, innerRadius),
                                    style = Stroke(width = strokePx)
                                )
                            }
                        } else {
                            Modifier.border(
                                1.dp,
                                chipTextColor.copy(alpha = 0.35f),
                                chipShape
                            )
                        }
                    )
                    .clickable {
                        dismissTip()
                        haptic.light()
                        if (modelSlidePickerState?.isPresented == true) {
                            modelSlidePickerState.dismiss()
                        } else {
                            onToggleModel()
                        }
                    }
                    .pointerInput(activeModel, modelCatalog, modelSlidePickerState) {
                        if (modelSlidePickerState == null) return@pointerInput
                        detectDragGesturesAfterLongPress(
                            onDragStart = {
                                dismissTip()
                                com.antigravity.mobile.data.service.DiscoveryTooltipManager.markModelLongPressTipSeen(context)
                                haptic.medium()
                                permissionSlidePickerState?.dismiss()
                                workflowSlidePickerState?.dismiss()
                                commitSlidePickerState?.dismiss()
                                modelSlidePickerState.anchorRect = modelChipCoords.currentBoundsInRoot()
                                modelSlidePickerState.open(
                                    activeModel = activeModel,
                                    options = modelCatalog?.models.orEmpty()
                                )
                            },
                            onDrag = { change, _ ->
                                change.consume()
                                val anchor = modelChipCoords.currentBoundsInRoot()
                                    .takeIf { it != Rect.Zero }
                                    ?: modelSlidePickerState.anchorRect
                                val rootPoint = Offset(
                                    x = anchor.left + change.position.x,
                                    y = anchor.top + change.position.y
                                )
                                modelSlidePickerState.updateDrag(rootPoint, density, hapticFeedback)
                            },
                            onDragEnd = {
                                modelSlidePickerState.endDrag(onSelect = onSelectModel)
                            },
                            onDragCancel = {
                                modelSlidePickerState.dismiss()
                            }
                        )
                    }
                    .padding(horizontal = 11.dp, vertical = 4.dp),
                contentAlignment = Alignment.Center
            ) {
                Text(
                    text = compactName,
                    color = chipTextColor,
                    fontSize = 13.sp,
                    fontWeight = if (isXHighActive) FontWeight.SemiBold else FontWeight.Medium,
                    maxLines = 1,
                    softWrap = false
                )
            }

            if (showLowQuotaDot) {
                Box(
                    modifier = Modifier
                        .align(Alignment.TopEnd)
                        .offset(x = 2.dp, y = (-2).dp)
                        .size(6.dp)
                        .clip(CircleShape)
                        .background(Color(0xFFE5484D))
                        .border(1.dp, colors.background, CircleShape)
                )
            }

            if (showLongPressTip && canShowModelLongPressTip && modelSlidePickerState?.isPresented != true) {
                val gapPx = with(density) { 8.dp.roundToPx() }
                val edgePaddingPx = with(density) { 12.dp.roundToPx() }
                val tooltipPositionProvider = remember(gapPx, edgePaddingPx) {
                    object : PopupPositionProvider {
                        override fun calculatePosition(
                            anchorBounds: IntRect,
                            windowSize: IntSize,
                            layoutDirection: LayoutDirection,
                            popupContentSize: IntSize
                        ): IntOffset {
                            val maxX = (windowSize.width - popupContentSize.width - edgePaddingPx)
                                .coerceAtLeast(edgePaddingPx)
                            val x = anchorBounds.left.coerceIn(edgePaddingPx, maxX)
                            val y = (anchorBounds.top - popupContentSize.height - gapPx)
                                .coerceAtLeast(edgePaddingPx)
                            return IntOffset(x, y)
                        }
                    }
                }
                Popup(
                    popupPositionProvider = tooltipPositionProvider,
                    properties = PopupProperties(
                        focusable = false,
                        dismissOnBackPress = false,
                        dismissOnClickOutside = false
                    )
                ) {
                    Box(
                        modifier = Modifier
                            .shadow(6.dp, RoundedCornerShape(8.dp))
                            .clip(RoundedCornerShape(8.dp))
                            .background(Color(0xFF202227))
                            .border(0.75.dp, Color.White.copy(alpha = 0.18f), RoundedCornerShape(8.dp))
                            .clickable { dismissTip() }
                            .padding(horizontal = 9.dp, vertical = 6.dp)
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Default.ArrowUpward,
                                contentDescription = null,
                                tint = Color.White,
                                modifier = Modifier.size(13.dp)
                            )
                            Text(
                                text = "长按上滑可切换更多模型".loc,
                                color = Color.White,
                                fontSize = 11.sp,
                                fontWeight = FontWeight.Medium,
                                maxLines = 1,
                                softWrap = false
                            )
                        }
                    }
                }
            } else if (showFavoriteModelsTip &&
                canShowFavoriteModelsTip &&
                modelSlidePickerState?.isPresented != true &&
                favoriteTipAnchorBounds.width > 0f
            ) {
                DiscoveryTooltipBubble(
                    anchorBoundsInRoot = favoriteTipAnchorBounds,
                    icon = Icons.Default.Tune,
                    text = "在设置页可设置常用模型".loc,
                    arrowEdge = TooltipArrowEdge.BOTTOM,
                    showTrailingChevron = true,
                    onDismiss = {
                        haptic.light()
                        dismissTip()
                        com.antigravity.mobile.data.service.DiscoveryTooltipManager.markFavoriteModelsTipSeen(context)
                        latestOnOpenFavoriteModelSettings?.invoke()
                    }
                )
            }
        }

        // 2.1 当前对话权限快捷胶囊（默认关闭，需在「设置 → Agent 权限模式」开启；轻点循环三种权限，长按上滑快捷直选）
        if (showPermissionChip && onSelectPermissionMode != null) {
            ConversationPermissionChip(
                effectiveMode = effectivePermissionMode,
                isOverridden = isPermissionOverridden,
                pickerState = permissionSlidePickerState,
                onCoordinatesChanged = { coords ->
                    permissionChipCoords.coords = coords
                },
                boundsProvider = {
                    permissionChipCoords.currentBoundsInRoot()
                        .takeIf { it != Rect.Zero }
                        ?: (permissionSlidePickerState?.anchorRect ?: Rect.Zero)
                },
                onTapCycle = {
                    if (permissionSlidePickerState?.isPresented == true) {
                        permissionSlidePickerState.dismiss()
                    } else {
                        modelSlidePickerState?.dismiss()
                        workflowSlidePickerState?.dismiss()
                        commitSlidePickerState?.dismiss()
                        val nextMode = PermissionSlidePickerState.nextMode(latestEffectivePermissionMode)
                        latestOnSelectPermissionMode?.invoke(nextMode)
                    }
                },
                onWillOpen = {
                    modelSlidePickerState?.dismiss()
                    workflowSlidePickerState?.dismiss()
                    commitSlidePickerState?.dismiss()
                },
                onOpenPicker = {
                    permissionSlidePickerState?.anchorRect = permissionChipCoords.currentBoundsInRoot()
                    permissionSlidePickerState?.open(
                        effectiveMode = latestEffectivePermissionMode,
                        isOverridden = latestIsPermissionOverridden,
                        globalMode = latestGlobalPermissionMode,
                        showSandbox = latestShowPermissionSandboxLabels
                    )
                },
                onSelectMode = { chosen ->
                    latestOnSelectPermissionMode?.invoke(chosen)
                }
            )
        }

        // 2a. 已选中的斜杠命令胶囊（按选择顺序排在模型与 Workflow 之间，样式同高对齐，右上角带小叉，轻点移除单个）
        selectedSlashCommands.forEach { command ->
            SlashCommandChip(
                command = command,
                onClear = {
                    haptic.light()
                    onRemoveSlashCommand(command)
                }
            )
        }

        // 2b. Workflow: 单击打开满屏模板页，长按上滑快捷输入（纯文字无 logo，视觉与 Commit/Changes 对齐）
        if (onShowWorkflowTemplates != null) {
            Box(
                modifier = Modifier
                    .heightIn(min = chipMinHeight)
                    .onGloballyPositioned { coords ->
                        workflowChipCoords.coords = coords
                    }
                    .clip(RoundedCornerShape(10.dp))
                    .background(colors.surface)
                    .border(
                        1.dp,
                        colors.border,
                        RoundedCornerShape(10.dp)
                    )
                    .clickable {
                        haptic.light()
                        if (workflowSlidePickerState?.isPresented == true) {
                            workflowSlidePickerState.dismiss()
                        } else {
                            onShowWorkflowTemplates()
                        }
                    }
                    .pointerInput(workflowSlidePickerState) {
                        if (workflowSlidePickerState == null) return@pointerInput
                        detectDragGesturesAfterLongPress(
                            onDragStart = {
                                haptic.medium()
                                modelSlidePickerState?.dismiss()
                                permissionSlidePickerState?.dismiss()
                                commitSlidePickerState?.dismiss()
                                workflowSlidePickerState.anchorRect = workflowChipCoords.currentBoundsInRoot()
                                workflowSlidePickerState.open(latestWorkflowTemplates)
                            },
                            onDrag = { change, _ ->
                                change.consume()
                                val anchor = workflowChipCoords.currentBoundsInRoot()
                                    .takeIf { it != Rect.Zero }
                                    ?: workflowSlidePickerState.anchorRect
                                val rootPoint = Offset(
                                    x = anchor.left + change.position.x,
                                    y = anchor.top + change.position.y
                                )
                                workflowSlidePickerState.updateDrag(rootPoint, density, hapticFeedback)
                            },
                            onDragEnd = {
                                workflowSlidePickerState.endDrag(
                                    onSelectTemplate = onSelectWorkflowPrompt,
                                    onOpenSetup = onOpenWorkflowSetup
                                )
                            },
                            onDragCancel = {
                                workflowSlidePickerState.dismiss()
                            }
                        )
                    }
                    .padding(horizontal = 14.dp, vertical = 4.dp),
                contentAlignment = Alignment.Center
            ) {
                Text(
                    text = "工作流".loc,
                    color = colors.textPrimary,
                    fontSize = 13.sp,
                    fontWeight = FontWeight.Medium,
                    maxLines = 1,
                    softWrap = false
                )
            }
        }

        // 3. Commit：打开 Git 提交浮窗（长按上滑快捷填充 Commit 命令，仅在有工作区变动时可上滑）
        if (showCommit) {
            val commitModifier = Modifier
                .heightIn(min = chipMinHeight)
                .onGloballyPositioned { coords ->
                    commitChipCoords.coords = coords
                }
                .clip(RoundedCornerShape(10.dp))
                .background(colors.surface)
                .border(1.dp, colors.border, RoundedCornerShape(10.dp))
                .clickable {
                    haptic.light()
                    if (commitSlidePickerState?.isPresented == true) {
                        commitSlidePickerState.dismiss()
                    } else {
                        onCommitAndPush()
                    }
                }
                .then(
                    if (canCommit && commitSlidePickerState != null) {
                        Modifier.pointerInput(canCommit, commitSlidePickerState) {
                            detectDragGesturesAfterLongPress(
                                onDragStart = {
                                    haptic.medium()
                                    modelSlidePickerState?.dismiss()
                                    permissionSlidePickerState?.dismiss()
                                    workflowSlidePickerState?.dismiss()
                                    commitSlidePickerState.anchorRect = commitChipCoords.currentBoundsInRoot()
                                    commitSlidePickerState.open()
                                },
                                onDrag = { change, _ ->
                                    change.consume()
                                    val anchor = commitChipCoords.currentBoundsInRoot()
                                        .takeIf { it != Rect.Zero }
                                        ?: commitSlidePickerState.anchorRect
                                    val rootPoint = Offset(
                                        x = anchor.left + change.position.x,
                                        y = anchor.top + change.position.y
                                    )
                                    commitSlidePickerState.updateDrag(rootPoint, density, hapticFeedback)
                                },
                                onDragEnd = {
                                    commitSlidePickerState.endDrag(onSelect = onSelectCommitAction)
                                },
                                onDragCancel = {
                                    commitSlidePickerState.dismiss()
                                }
                            )
                        }
                    } else {
                        Modifier
                    }
                )
                .padding(horizontal = 14.dp, vertical = 4.dp)

            Box(
                modifier = commitModifier,
                contentAlignment = Alignment.Center
            ) {
                Text(
                    text = commitLabel,
                    color = colors.textPrimary,
                    fontSize = 13.sp,
                    fontWeight = FontWeight.Medium,
                    maxLines = 1,
                    softWrap = false
                )
            }
        }

        // 3b. Changes：本会话累计改动的 diff（当前 Antigravity 缺少所需接口时隐藏）
        if (showChanges) {
            Box(
                modifier = Modifier
                    .heightIn(min = chipMinHeight)
                    .clip(RoundedCornerShape(10.dp))
                    .background(colors.surface)
                    .border(1.dp, colors.border, RoundedCornerShape(10.dp))
                    .clickable {
                        haptic.light()
                        onShowChanges()
                    }
                    .padding(horizontal = 14.dp, vertical = 4.dp),
                contentAlignment = Alignment.Center
            ) {
                Text(
                    text = when (L10n.currentLang) {
                        L10n.AppLang.ZH -> "改动"
                        L10n.AppLang.ZH_HANT -> "變更"
                        L10n.AppLang.JA -> "変更"
                        L10n.AppLang.TR -> "Değişiklikler"
                        L10n.AppLang.VI -> "Thay đổi"
                        L10n.AppLang.KO -> "변경 사항"
                        L10n.AppLang.PT_BR -> "Alterações"
                        L10n.AppLang.RU -> "Правки"
                        L10n.AppLang.ES -> "Cambios"
                        L10n.AppLang.DE -> "Änderungen"
                        L10n.AppLang.FR -> "Modifications"
                        L10n.AppLang.ID -> "Perubahan"
                        L10n.AppLang.TH -> "การเปลี่ยนแปลง"
                        L10n.AppLang.IT -> "Modifiche"
                        L10n.AppLang.PL -> "Zmiany"
                        L10n.AppLang.AR -> "التغييرات"
                        L10n.AppLang.UK -> "Зміни"
                        L10n.AppLang.HE -> "שינויים"
                        L10n.AppLang.MS -> "Perubahan"
                        L10n.AppLang.EN -> "Changes"
                    },
                    color = colors.textPrimary,
                    fontSize = 13.sp,
                    fontWeight = FontWeight.Medium,
                    maxLines = 1,
                    softWrap = false
                )
            }
        }
    }
    }
}

/** 建议回复气泡按钮：优先沿首行向右延伸，占满可视宽度后再折成多行；关闭轻点直发时短按填框、长按 1.2 秒进度条直发，开启轻点直发时短按直接发送。 */
@Composable
private fun SuggestedReplyChip(
    text: String,
    isPredicted: Boolean,
    tapToSend: Boolean,
    maxBubbleWidth: Dp,
    onTapFill: () -> Unit,
    onHoldSend: () -> Unit,
    onDismiss: () -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val haptic = com.antigravity.mobile.ui.util.rememberHaptic()
    val shape = RoundedCornerShape(10.dp)
    val holdProgress = remember { Animatable(0f) }
    var isHoldEngaged by remember { mutableStateOf(false) }
    val latestTapToSend by rememberUpdatedState(tapToSend)
    val latestOnTapFill by rememberUpdatedState(onTapFill)
    val latestOnHoldSend by rememberUpdatedState(onHoldSend)
    val scope = rememberCoroutineScope()

    Box(
        modifier = modifier.padding(end = 4.dp)
    ) {
        Row(
            modifier = Modifier
                .defaultMinSize(minHeight = 32.dp)
                .widthIn(max = maxBubbleWidth)
                .graphicsLayer {
                    val s = if (isHoldEngaged) 0.98f else 1f
                    scaleX = s
                    scaleY = s
                }
                .clip(shape)
                .background(colors.accentIndigo.copy(alpha = 0.12f))
                .drawBehind {
                    val p = holdProgress.value
                    if (p > 0.001f) {
                        val w = size.width * p
                        val startX = if (layoutDirection == androidx.compose.ui.unit.LayoutDirection.Rtl) size.width - w else 0f
                        drawRect(
                            color = colors.accentIndigo.copy(alpha = 0.22f),
                            topLeft = Offset(startX, 0f),
                            size = androidx.compose.ui.geometry.Size(w, size.height)
                        )
                        val barH = 2.5.dp.toPx()
                        drawRect(
                            color = colors.accentIndigo,
                            topLeft = Offset(startX, size.height - barH),
                            size = androidx.compose.ui.geometry.Size(w, barH)
                        )
                    }
                }
                .border(
                    width = if (isHoldEngaged) 1.25.dp else 1.dp,
                    color = colors.accentIndigo.copy(alpha = if (isHoldEngaged) 0.78f else 0.35f),
                    shape = shape
                )
                .pointerInput(text, tapToSend) {
                    awaitEachGesture {
                        val down = awaitFirstDown(requireUnconsumed = false)
                        val touchSlop = viewConfiguration.touchSlop
                        var cancelled = false
                        var completed = false
                        var engaged = false

                        val holdJob = if (!latestTapToSend) {
                            scope.launch {
                                delay(180L)
                                engaged = true
                                isHoldEngaged = true
                                haptic.light()
                                holdProgress.snapTo(0f)
                                holdProgress.animateTo(
                                    targetValue = 1f,
                                    animationSpec = tween(durationMillis = 1020, easing = LinearEasing)
                                )
                                completed = true
                                isHoldEngaged = false
                                haptic.medium()
                                latestOnHoldSend()
                                holdProgress.snapTo(0f)
                            }
                        } else null

                        while (true) {
                            val event = awaitPointerEvent()
                            val change = event.changes.firstOrNull { it.id == down.id }
                            if (change == null || !change.pressed) {
                                break
                            }
                            if (change.isConsumed || (change.position - down.position).getDistance() > touchSlop) {
                                cancelled = true
                                break
                            }
                            if (completed) {
                                change.consume()
                                break
                            }
                        }

                        holdJob?.cancel()
                        if (!completed) {
                            isHoldEngaged = false
                            if (!latestTapToSend) {
                                scope.launch {
                                    holdProgress.animateTo(0f, animationSpec = tween(durationMillis = 160))
                                }
                            }
                            if (!cancelled && !engaged) {
                                haptic.light()
                                if (latestTapToSend) {
                                    latestOnHoldSend()
                                } else {
                                    latestOnTapFill()
                                }
                            }
                        }
                    }
                }
                .padding(start = 11.dp, end = 14.dp, top = 7.dp, bottom = 7.dp),
            verticalAlignment = Alignment.Top,
            horizontalArrangement = Arrangement.spacedBy(5.dp)
        ) {
            if (isPredicted) {
                Icon(
                    imageVector = Icons.Default.AutoAwesome,
                    contentDescription = null,
                    tint = colors.accentIndigo.copy(alpha = 0.95f),
                    modifier = Modifier
                        .padding(top = 2.5.dp)
                        .size(13.dp)
                )
            }
            Text(
                text = text,
                color = colors.accentIndigo,
                fontSize = 13.sp,
                lineHeight = 18.sp,
                fontWeight = FontWeight.Medium
            )
        }

        Box(
            modifier = Modifier
                .size(20.dp)
                .align(Alignment.TopEnd)
                .offset(x = 6.dp, y = (-6).dp)
                .clip(CircleShape)
                .clickable(onClick = onDismiss),
            contentAlignment = Alignment.Center
        ) {
            Box(
                modifier = Modifier
                    .size(16.dp)
                    .clip(CircleShape)
                    .background(colors.surface),
                contentAlignment = Alignment.Center
            ) {
                Box(
                    modifier = Modifier
                        .size(14.dp)
                        .clip(CircleShape)
                        .background(colors.accentIndigo.copy(alpha = 0.85f)),
                    contentAlignment = Alignment.Center
                ) {
                    Icon(
                        imageVector = Icons.Default.Close,
                        contentDescription = when (com.antigravity.mobile.ui.util.L10n.currentLang) {
                            com.antigravity.mobile.ui.util.L10n.AppLang.EN -> "Dismiss suggestion"
                            com.antigravity.mobile.ui.util.L10n.AppLang.JA -> "提案を閉じる"
                            com.antigravity.mobile.ui.util.L10n.AppLang.TR -> "Öneriyi kapat"
                            com.antigravity.mobile.ui.util.L10n.AppLang.VI -> "Đóng gợi ý"
                            com.antigravity.mobile.ui.util.L10n.AppLang.KO -> "제안 닫기"
                            com.antigravity.mobile.ui.util.L10n.AppLang.PT_BR -> "Dispensar sugestão"
                            com.antigravity.mobile.ui.util.L10n.AppLang.RU -> "Скрыть подсказку"
                            com.antigravity.mobile.ui.util.L10n.AppLang.ES -> "Descartar sugerencia"
                            com.antigravity.mobile.ui.util.L10n.AppLang.DE -> "Vorschlag schließen"
                            com.antigravity.mobile.ui.util.L10n.AppLang.FR -> "Masquer la suggestion"
                            com.antigravity.mobile.ui.util.L10n.AppLang.ID -> "Tutup saran"
                            com.antigravity.mobile.ui.util.L10n.AppLang.TH -> "ปิดคำแนะนำ"
                            com.antigravity.mobile.ui.util.L10n.AppLang.IT -> "Chiudi suggerimento"
                            com.antigravity.mobile.ui.util.L10n.AppLang.PL -> "Ukryj podpowiedź"
                            com.antigravity.mobile.ui.util.L10n.AppLang.AR -> "إغلاق الاقتراح"
                            com.antigravity.mobile.ui.util.L10n.AppLang.UK -> "Приховати підказку"
                            com.antigravity.mobile.ui.util.L10n.AppLang.HE -> "סגירת הצעה"
                            com.antigravity.mobile.ui.util.L10n.AppLang.MS -> "Tutup cadangan"
                            com.antigravity.mobile.ui.util.L10n.AppLang.ZH_HANT -> "關閉建議"
                            com.antigravity.mobile.ui.util.L10n.AppLang.ZH -> "关闭建议"
                        },
                        tint = Color.White,
                        modifier = Modifier.size(10.dp)
                    )
                }
            }
        }
    }
}

@Composable
private fun ConversationPermissionChip(
    effectiveMode: String,
    isOverridden: Boolean,
    pickerState: PermissionSlidePickerState?,
    onCoordinatesChanged: (LayoutCoordinates) -> Unit,
    boundsProvider: () -> Rect,
    onTapCycle: () -> Unit,
    onWillOpen: () -> Unit,
    onOpenPicker: () -> Unit,
    onSelectMode: (String) -> Unit
) {
    val colors = AntigravityTheme.colors
    val haptic = com.antigravity.mobile.ui.util.rememberHaptic()
    val hapticFeedback = LocalHapticFeedback.current
    val density = LocalDensity.current

    val compactLabel = com.antigravity.mobile.data.model.PermissionStateResponse.compactLabel(effectiveMode)
    val iconVec = PermissionSlidePickerState.iconForMode(effectiveMode)
    val tintColor = PermissionSlidePickerState.tintColor(effectiveMode, colors)
    val iconTint = when {
        effectiveMode == "turbo" -> colors.accentOrange
        isOverridden -> tintColor
        else -> colors.textSecondary
    }
    val textColor = if (effectiveMode == "turbo") colors.accentOrange else colors.textPrimary
    val bgColor = if (isOverridden) tintColor.copy(alpha = if (effectiveMode == "turbo") 0.14f else 0.10f) else colors.surface
    val borderColor = if (isOverridden) tintColor.copy(alpha = if (effectiveMode == "turbo") 0.45f else 0.35f) else colors.border

    val chipMinHeight = if (density.fontScale > 1.15f) 38.dp else 32.dp
    Row(
        modifier = Modifier
            .heightIn(min = chipMinHeight)
            .onGloballyPositioned { coords ->
                onCoordinatesChanged(coords)
            }
            .clip(RoundedCornerShape(10.dp))
            .background(bgColor)
            .border(1.dp, borderColor, RoundedCornerShape(10.dp))
            .clickable {
                haptic.light()
                onTapCycle()
            }
            .pointerInput(pickerState) {
                if (pickerState == null) return@pointerInput
                detectDragGesturesAfterLongPress(
                    onDragStart = {
                        haptic.medium()
                        onWillOpen()
                        onOpenPicker()
                    },
                    onDrag = { change, _ ->
                        change.consume()
                        val bounds = boundsProvider()
                        val rootPoint = Offset(
                            x = bounds.left + change.position.x,
                            y = bounds.top + change.position.y
                        )
                        pickerState.updateDrag(rootPoint, density, hapticFeedback)
                    },
                    onDragEnd = {
                        pickerState.endDrag(onSelectMode = onSelectMode)
                    },
                    onDragCancel = {
                        pickerState.dismiss()
                    }
                )
            }
            .padding(horizontal = 11.dp, vertical = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(5.dp)
    ) {
        Icon(
            imageVector = iconVec,
            contentDescription = null,
            tint = iconTint,
            modifier = Modifier.size(13.dp)
        )
        Text(
            text = compactLabel,
            color = textColor,
            fontSize = 13.sp,
            fontWeight = if (isOverridden) FontWeight.SemiBold else FontWeight.Medium,
            maxLines = 1,
            softWrap = false
        )
        if (isOverridden) {
            Box(
                modifier = Modifier
                    .size(5.dp)
                    .clip(CircleShape)
                    .background(tintColor)
            )
        }
    }
}
