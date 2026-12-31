package com.antigravity.mobile.ui.components

import android.os.SystemClock
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ArrowUpward
import androidx.compose.material.icons.filled.ChevronLeft
import androidx.compose.material.icons.filled.ChevronRight
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.DeleteOutline
import androidx.compose.material.icons.filled.KeyboardArrowUp
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material.icons.filled.LockOpen
import androidx.compose.material.icons.filled.Mic
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.scale
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.platform.LocalLifecycleOwner
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.AlwaysMicDragAxis
import com.antigravity.mobile.ui.util.AlwaysMicReleaseAction
import com.antigravity.mobile.ui.util.AudioDictationManager
import com.antigravity.mobile.ui.util.DictationTriggerSource
import com.antigravity.mobile.ui.util.VoiceDictationGesturePolicy
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.rememberHaptic
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlin.math.abs
import kotlin.math.floor
import kotlin.math.hypot
import kotlin.math.roundToInt

/**
 * Telegram-style always-visible microphone button supporting 2D gestures even when the draft is non-empty:
 * - Single tap (< 140ms, or <= 260ms without drag or recognized speech): starts or promotes to hands-free locked dictation.
 * - Hold & release in place: finalizes and auto-sends via [onFinishAutoSend].
 * - Slide up (>= 56dp): locks hands-free recording.
 * - Slide inward (>= 96dp fixed physical distance on both phones and tablets, RTL-mirrored, 80dp hysteresis): deletes and restores draft.
 */
@Composable
fun AlwaysVisibleMicHoldButton(
    dictationManager: AudioDictationManager,
    onStartDictation: () -> Boolean,
    onFinishAutoSend: () -> Unit,
    onCancelDictation: () -> Unit,
    onStartLockedDictation: () -> Unit,
    modifier: Modifier = Modifier,
    diameter: Dp = 30.dp
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val density = LocalDensity.current
    val layoutDirection = LocalLayoutDirection.current
    val lifecycleOwner = LocalLifecycleOwner.current
    val scope = rememberCoroutineScope()

    val isRtl = layoutDirection == LayoutDirection.Rtl
    val latestIsRtl by rememberUpdatedState(isRtl)
    val latestOnStartDictation by rememberUpdatedState(onStartDictation)
    val latestOnFinishAutoSend by rememberUpdatedState(onFinishAutoSend)
    val latestOnCancelDictation by rememberUpdatedState(onCancelDictation)
    val latestOnStartLockedDictation by rememberUpdatedState(onStartLockedDictation)
    val latestHaptic by rememberUpdatedState(haptic)

    var isPressing by remember { mutableStateOf(false) }

    // Cancel uncommitted unlocked holds if the Activity resigns active / backgrounds (locked stays alive).
    DisposableEffect(lifecycleOwner, dictationManager) {
        val observer = LifecycleEventObserver { _, event ->
            if (event == Lifecycle.Event.ON_PAUSE) {
                if (dictationManager.isDictating.value &&
                    dictationManager.triggerSource.value == DictationTriggerSource.ALWAYS_MIC &&
                    !dictationManager.isHoldLocked.value
                ) {
                    latestOnCancelDictation()
                }
            }
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        onDispose {
            lifecycleOwner.lifecycle.removeObserver(observer)
        }
    }

    val iconTint = if (colors.isDark) {
        lerp(colors.accentIndigo, Color.White, 0.44f)
    } else {
        colors.accentIndigo
    }
    val bgAlpha = if (colors.isDark) {
        if (isPressing) 0.36f else 0.24f
    } else {
        if (isPressing) 0.22f else 0.12f
    }
    val iconSize = (diameter.value * 0.54f).coerceAtLeast(15f).dp
    val scale by animateFloatAsState(
        targetValue = if (isPressing) 0.92f else 1f,
        animationSpec = tween(durationMillis = 120),
        label = "always_mic_press_scale"
    )

    val accessibilityLabel = "按住说话".loc
    val accessibilityHint = "轻点锁定听写，或按住说话松手即发、上滑锁定、左滑删除".loc

    Box(
        modifier = modifier
            .size(diameter)
            .scale(scale)
            .clip(CircleShape)
            .background(colors.accentIndigo.copy(alpha = bgAlpha))
            .semantics(mergeDescendants = true) {
                role = Role.Button
                contentDescription = accessibilityLabel
                stateDescription = accessibilityHint
                onClick(label = accessibilityLabel) {
                    latestOnStartLockedDictation()
                    true
                }
            }
            .pointerInput(dictationManager) {
                val densityPx = density.density.coerceAtLeast(1f)
                awaitEachGesture {
                    val down = awaitFirstDown(requireUnconsumed = false)
                    if (dictationManager.isHoldLocked.value || dictationManager.isAutoSendingHoldResult.value) {
                        return@awaitEachGesture
                    }
                    down.consume()
                    isPressing = true
                    val startPos = down.position
                    val pressStartUptimeMs = SystemClock.uptimeMillis()
                    var hasTriggeredHold = false
                    var didLockInPress = false
                    var cancelledBeforeTrigger = false
                    var dragAxis = AlwaysMicDragAxis.NONE
                    var lastPos = startPos
                    var cancelledBySystem = false

                    val holdJob = scope.launch {
                        delay(VoiceDictationGesturePolicy.SHORT_TAP_GUARD_MS)
                        if (!cancelledBeforeTrigger && !hasTriggeredHold && !didLockInPress) {
                            val started = latestOnStartDictation()
                            if (started) {
                                hasTriggeredHold = true
                                latestHaptic.medium()
                            } else {
                                cancelledBeforeTrigger = true
                            }
                        }
                    }

                    try {
                        while (true) {
                            val event = awaitPointerEvent()
                            val change = event.changes.firstOrNull { it.id == down.id } ?: event.changes.firstOrNull()
                            if (change == null) {
                                cancelledBySystem = true
                                break
                            }
                            lastPos = change.position
                            if (!change.pressed) {
                                change.consume()
                                break
                            }
                            change.consume()

                            val dxDp = (change.position.x - startPos.x) / densityPx
                            val dyDp = (change.position.y - startPos.y) / densityPx

                            if (!hasTriggeredHold) {
                                val inward = if (latestIsRtl) dxDp else -dxDp
                                val upward = -dyDp
                                if (maxOf(inward, upward) >= VoiceDictationGesturePolicy.AXIS_COMMIT_THRESHOLD_DP) {
                                    holdJob.cancel()
                                    val started = latestOnStartDictation()
                                    if (started) {
                                        hasTriggeredHold = true
                                        latestHaptic.medium()
                                    } else {
                                        cancelledBeforeTrigger = true
                                        continue
                                    }
                                } else if (hypot(dxDp.toDouble(), dyDp.toDouble()) > VoiceDictationGesturePolicy.PRE_TRIGGER_MOVE_SLOP_DP) {
                                    cancelledBeforeTrigger = true
                                    holdJob.cancel()
                                    continue
                                } else {
                                    continue
                                }
                            }

                            if (didLockInPress ||
                                !dictationManager.isDictating.value ||
                                dictationManager.triggerSource.value != DictationTriggerSource.ALWAYS_MIC
                            ) {
                                continue
                            }

                            val eval = VoiceDictationGesturePolicy.evaluateDrag(
                                dxDp = dxDp,
                                dyDp = dyDp,
                                currentAxis = dragAxis,
                                isCurrentlyDeleting = dictationManager.isCancellingHold.value,
                                isRtl = latestIsRtl
                            )
                            dragAxis = eval.axis
                            dictationManager.setHoldDragOffset(eval.dragOffsetXDp, eval.dragOffsetYDp)

                            if (eval.shouldLock) {
                                didLockInPress = true
                                latestHaptic.medium()
                                dictationManager.lockHoldDictation()
                                continue
                            }

                            if (dictationManager.isCancellingHold.value != eval.shouldDelete) {
                                if (eval.shouldDelete) {
                                    latestHaptic.heavy()
                                } else {
                                    latestHaptic.light()
                                }
                                dictationManager.setCancellingHold(eval.shouldDelete)
                            }
                        }
                    } catch (ce: CancellationException) {
                        cancelledBySystem = true
                        throw ce
                    } finally {
                        holdJob.cancel()
                        isPressing = false
                        val wasLocked = didLockInPress || dictationManager.isHoldLocked.value
                        val wasHolding = hasTriggeredHold
                        val holdDurationMs = (SystemClock.uptimeMillis() - pressStartUptimeMs).coerceAtLeast(0L)
                        val dxDp = (lastPos.x - startPos.x) / densityPx
                        val dyDp = (lastPos.y - startPos.y) / densityPx
                        val travelDp = hypot(dxDp.toDouble(), dyDp.toDouble()).toFloat()
                        val finalEval = VoiceDictationGesturePolicy.evaluateDrag(
                            dxDp = dxDp,
                            dyDp = dyDp,
                            currentAxis = dragAxis,
                            isCurrentlyDeleting = dictationManager.isCancellingHold.value,
                            isRtl = latestIsRtl
                        )
                        val isDeleting = dictationManager.isCancellingHold.value || finalEval.shouldDelete
                        val didRecognizeSpeech = dictationManager.didReceiveTranscriptInSession

                        val action = VoiceDictationGesturePolicy.resolveReleaseAction(
                            wasLocked = wasLocked,
                            wasHolding = wasHolding,
                            wasMovedBeforeTrigger = cancelledBeforeTrigger,
                            cancelledBySystem = cancelledBySystem,
                            isDeleting = isDeleting,
                            dragAxis = finalEval.axis,
                            holdDurationMs = holdDurationMs,
                            travelDistanceDp = travelDp,
                            didRecognizeSpeech = didRecognizeSpeech
                        )

                        when (action) {
                            AlwaysMicReleaseAction.KEEP_LOCKED,
                            AlwaysMicReleaseAction.IGNORE -> Unit
                            AlwaysMicReleaseAction.START_LOCKED -> {
                                latestHaptic.medium()
                                latestOnStartLockedDictation()
                            }
                            AlwaysMicReleaseAction.PROMOTE_TO_LOCKED -> {
                                if (dictationManager.isDictating.value) {
                                    latestHaptic.medium()
                                    dictationManager.lockHoldDictation()
                                }
                            }
                            AlwaysMicReleaseAction.CANCEL -> {
                                dictationManager.setHoldDragOffset(0f, 0f)
                                if (!cancelledBySystem) {
                                    latestHaptic.light()
                                }
                                latestOnCancelDictation()
                            }
                            AlwaysMicReleaseAction.AUTO_SEND -> {
                                dictationManager.setHoldDragOffset(0f, 0f)
                                latestHaptic.medium()
                                latestOnFinishAutoSend()
                            }
                        }
                    }
                }
            },
        contentAlignment = Alignment.Center
    ) {
        Icon(
            imageVector = Icons.Default.Mic,
            contentDescription = null,
            tint = iconTint,
            modifier = Modifier.size(iconSize)
        )
    }
}

/**
 * Draft-prefix-preserving, auto-scrolling live transcript preview used by both
 * [AlwaysVisibleMicGestureCard] and [HoldBarDictationPreviewCard].
 *
 * Existing pre-dictation draft remains visible in primary color; when sliding to cancel/delete,
 * ONLY newly added speech turns red so the user sees their original draft is preserved.
 */
@Composable
fun DraftPreservingTranscriptPreview(
    sessionInitialText: String,
    liveCommittedText: String,
    liveInterimText: String,
    isDeleting: Boolean,
    isLocked: Boolean,
    maxHeight: Dp,
    modifier: Modifier = Modifier,
    emptyListeningOverride: String? = null
) {
    val colors = AntigravityTheme.colors
    val hasLiveSpeech = liveCommittedText.isNotEmpty() || liveInterimText.isNotEmpty()
    val hasExistingDraft = sessionInitialText.trim().isNotEmpty()
    val scrollState = rememberScrollState()

    LaunchedEffect(sessionInitialText, liveCommittedText, liveInterimText, isDeleting, isLocked) {
        scrollState.scrollTo(scrollState.maxValue)
    }

    val listeningStatusText = emptyListeningOverride ?: when {
        isDeleting -> "松开手指即可丢弃本次录音".loc
        isLocked -> "已锁定录音，正在聆听...".loc
        else -> "正在聆听，请说话...".loc
    }

    Box(
        modifier = modifier
            .fillMaxWidth()
            .heightIn(max = maxHeight)
            .verticalScroll(scrollState)
    ) {
        when {
            hasLiveSpeech -> {
                val annotated = buildAnnotatedString {
                    if (isDeleting) {
                        val matchedPrefix = VoiceDictationGesturePolicy.matchExistingDraftPrefix(
                            sessionInitialText = sessionInitialText,
                            committedText = liveCommittedText
                        )
                        if (matchedPrefix != null) {
                            val addedCommitted = liveCommittedText.drop(matchedPrefix.length)
                            withStyle(SpanStyle(color = colors.textPrimary.copy(alpha = 0.76f))) {
                                append(matchedPrefix)
                            }
                            if (addedCommitted.isNotEmpty()) {
                                withStyle(SpanStyle(color = colors.accentRed.copy(alpha = 0.42f))) {
                                    append(addedCommitted)
                                }
                            }
                            if (liveInterimText.isNotEmpty()) {
                                withStyle(SpanStyle(color = colors.accentRed.copy(alpha = 0.36f))) {
                                    append(liveInterimText)
                                }
                            }
                        } else {
                            if (liveCommittedText.isNotEmpty()) {
                                withStyle(SpanStyle(color = colors.accentRed.copy(alpha = 0.45f))) {
                                    append(liveCommittedText)
                                }
                            }
                            if (liveInterimText.isNotEmpty()) {
                                withStyle(SpanStyle(color = colors.accentRed.copy(alpha = 0.36f))) {
                                    append(liveInterimText)
                                }
                            }
                        }
                    } else {
                        if (liveCommittedText.isNotEmpty()) {
                            withStyle(SpanStyle(color = colors.textPrimary)) {
                                append(liveCommittedText)
                            }
                        }
                        if (liveInterimText.isNotEmpty()) {
                            withStyle(SpanStyle(color = colors.textSecondary.copy(alpha = 0.82f))) {
                                append(liveInterimText)
                            }
                        }
                    }
                }
                Text(
                    text = annotated,
                    fontSize = 15.5.sp,
                    lineHeight = 21.5.sp,
                    modifier = Modifier.fillMaxWidth()
                )
            }

            hasExistingDraft -> {
                Column(
                    modifier = Modifier.fillMaxWidth(),
                    verticalArrangement = Arrangement.spacedBy(4.dp)
                ) {
                    Text(
                        text = sessionInitialText,
                        color = if (isDeleting) colors.textPrimary.copy(alpha = 0.76f) else colors.textPrimary,
                        fontSize = 15.5.sp,
                        lineHeight = 21.5.sp
                    )
                    Text(
                        text = listeningStatusText,
                        color = if (isDeleting) colors.accentRed.copy(alpha = 0.75f) else colors.textSecondary.copy(alpha = 0.78f),
                        fontSize = 13.sp,
                        lineHeight = 18.sp
                    )
                }
            }

            else -> {
                Text(
                    text = listeningStatusText,
                    color = if (isDeleting) colors.accentRed.copy(alpha = 0.72f) else colors.textSecondary,
                    fontSize = 15.5.sp,
                    lineHeight = 21.5.sp,
                    modifier = Modifier.fillMaxWidth()
                )
            }
        }
    }
}

/**
 * Unified in-composer dictation card for Telegram-style always-visible mic mode
 * (Holding / Deleting / Finalizing / Locked) and `action=dictate` locked sessions.
 *
 * Uses strict Indigo / Red / Neutral palette (zero magenta) and adapts wide tablet layouts
 * so the slide-to-delete cue sits beside the right-hand thumb (~110dp).
 */
@Composable
fun AlwaysVisibleMicGestureCard(
    dictationManager: AudioDictationManager,
    onDelete: () -> Unit,
    onStopToEdit: () -> Unit,
    onSend: () -> Unit,
    modifier: Modifier = Modifier,
    isWidePad: Boolean = LocalConfiguration.current.screenWidthDp >= 600
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val density = LocalDensity.current
    val isRtl = LocalLayoutDirection.current == LayoutDirection.Rtl

    val isDictating by dictationManager.isDictating.collectAsState()
    val isFinalizing by dictationManager.isFinalizing.collectAsState()
    val isHoldLocked by dictationManager.isHoldLocked.collectAsState()
    val isCancellingHold by dictationManager.isCancellingHold.collectAsState()
    val isAutoSendingHoldResult by dictationManager.isAutoSendingHoldResult.collectAsState()
    val holdDragOffsetX by dictationManager.holdDragOffsetX.collectAsState()
    val holdDragOffsetY by dictationManager.holdDragOffsetY.collectAsState()
    val sessionInitialText by dictationManager.sessionInitialText.collectAsState()
    val liveCommittedText by dictationManager.liveCommittedText.collectAsState()
    val liveInterimText by dictationManager.liveInterimText.collectAsState()
    val soundLevels by dictationManager.soundLevels.collectAsState()

    val isDeleting = !isHoldLocked && isCancellingHold
    val isLocked = isHoldLocked && !isAutoSendingHoldResult
    val isFinalizingSend = isAutoSendingHoldResult || (!isDictating && isFinalizing)
    val isHoldingActive = !isLocked && !isFinalizingSend && !isDeleting

    val cardBackground = when {
        isDeleting -> lerp(colors.surface, colors.accentRed, if (colors.isDark) 0.14f else 0.04f)
        colors.isDark -> lerp(colors.surface, colors.accentIndigo, 0.06f)
        else -> colors.surface
    }
    val cardBorderColor = if (isDeleting) {
        colors.accentRed.copy(alpha = if (colors.isDark) 0.80f else 0.72f)
    } else {
        colors.accentIndigo.copy(alpha = if (colors.isDark) 0.65f else 0.55f)
    }
    val accentIndigo = if (colors.isDark) {
        lerp(colors.accentIndigo, Color.White, 0.36f)
    } else {
        colors.accentIndigo
    }

    val displayedLevels = remember(soundLevels, isWidePad) {
        val targetCount = if (isWidePad) 24 else 16
        if (soundLevels.isEmpty()) {
            List(targetCount) { 0.12f }
        } else if (!isWidePad) {
            soundLevels
        } else {
            List(targetCount) { i ->
                val pos = i.toDouble() * (soundLevels.size - 1).toDouble() / (targetCount - 1).toDouble()
                val lo = floor(pos).toInt().coerceIn(0, soundLevels.lastIndex)
                val hi = (lo + 1).coerceAtMost(soundLevels.lastIndex)
                val frac = (pos - lo).toFloat()
                soundLevels[lo] * (1f - frac) + soundLevels[hi] * frac
            }
        }
    }

    val cardShape = RoundedCornerShape(22.dp)
    val blockUnderlyingClicks = isLocked || isFinalizingSend

    Box(
        modifier = modifier.fillMaxWidth()
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .shadow(
                    elevation = if (colors.isDark) 10.dp else 8.dp,
                    shape = cardShape,
                    ambientColor = Color.Black.copy(alpha = if (colors.isDark) 0.32f else 0.10f),
                    spotColor = (if (isDeleting) colors.accentRed else colors.accentIndigo)
                        .copy(alpha = if (colors.isDark) 0.24f else 0.14f)
                )
                .clip(cardShape)
                .background(cardBackground)
                .border(1.35.dp, cardBorderColor, cardShape)
                .then(
                    if (blockUnderlyingClicks) {
                        Modifier.clickable(
                            interactionSource = remember { MutableInteractionSource() },
                            indication = null,
                            onClick = {}
                        )
                    } else {
                        Modifier
                    }
                )
                .padding(horizontal = 14.dp, vertical = 12.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp)
        ) {
            DraftPreservingTranscriptPreview(
                sessionInitialText = sessionInitialText,
                liveCommittedText = liveCommittedText,
                liveInterimText = liveInterimText,
                isDeleting = isDeleting,
                isLocked = isLocked,
                maxHeight = if (isWidePad) 156.dp else 128.dp,
                modifier = Modifier.padding(end = if (isHoldingActive) 48.dp else 0.dp)
            )

            // Bottom Control Row
            when {
                isFinalizingSend -> {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(40.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        CircularProgressIndicator(
                            color = colors.accentIndigo,
                            strokeWidth = 2.dp,
                            modifier = Modifier.size(16.dp)
                        )
                        Text(
                            text = "正在定稿发送…".loc,
                            color = colors.textSecondary,
                            fontSize = 13.5.sp,
                            fontWeight = FontWeight.Medium,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }

                isLocked -> {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(40.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        Box(
                            modifier = Modifier
                                .size(36.dp)
                                .clip(CircleShape)
                                .background(colors.textPrimary.copy(alpha = if (colors.isDark) 0.10f else 0.06f))
                                .semantics {
                                    role = Role.Button
                                    contentDescription = "删除本次语音".loc
                                }
                                .clickable {
                                    haptic.light()
                                    onDelete()
                                },
                            contentAlignment = Alignment.Center
                        ) {
                            Icon(
                                imageVector = Icons.Default.DeleteOutline,
                                contentDescription = null,
                                tint = colors.textSecondary,
                                modifier = Modifier.size(18.dp)
                            )
                        }

                        Box(
                            modifier = Modifier
                                .size(36.dp)
                                .clip(CircleShape)
                                .background(colors.textPrimary.copy(alpha = if (colors.isDark) 0.12f else 0.08f))
                                .semantics {
                                    role = Role.Button
                                    contentDescription = "停止录音并编辑文字".loc
                                }
                                .clickable {
                                    haptic.light()
                                    onStopToEdit()
                                },
                            contentAlignment = Alignment.Center
                        ) {
                            Box(
                                modifier = Modifier
                                    .size(12.dp)
                                    .clip(RoundedCornerShape(3.5.dp))
                                    .background(colors.textPrimary.copy(alpha = 0.85f))
                            )
                        }

                        Icon(
                            imageVector = Icons.Default.Lock,
                            contentDescription = null,
                            tint = accentIndigo,
                            modifier = Modifier.size(14.dp)
                        )

                        Spacer(modifier = Modifier.weight(1f))

                        VoiceDictationWaveformBars(
                            levels = displayedLevels,
                            color = accentIndigo,
                            barWidth = 2.6.dp,
                            spacing = 2.4.dp,
                            maxBarHeight = 22.dp,
                            minBarHeight = 4.dp
                        )

                        Spacer(modifier = Modifier.weight(1f))

                        Box(
                            modifier = Modifier
                                .size(40.dp)
                                .clip(CircleShape)
                                .background(colors.accentIndigo)
                                .semantics {
                                    role = Role.Button
                                    contentDescription = "发送".loc
                                }
                                .clickable {
                                    haptic.medium()
                                    onSend()
                                },
                            contentAlignment = Alignment.Center
                        ) {
                            Icon(
                                imageVector = Icons.Default.ArrowUpward,
                                contentDescription = null,
                                tint = Color.White,
                                modifier = Modifier.size(19.dp)
                            )
                        }
                    }
                }

                isDeleting -> {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(40.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        if (isWidePad) {
                            Spacer(modifier = Modifier.weight(1f))
                        }

                        Box(
                            modifier = Modifier
                                .size(40.dp)
                                .clip(CircleShape)
                                .background(colors.accentRed.copy(alpha = if (colors.isDark) 0.24f else 0.12f))
                                .border(1.5.dp, colors.accentRed, CircleShape),
                            contentAlignment = Alignment.Center
                        ) {
                            Icon(
                                imageVector = Icons.Default.DeleteOutline,
                                contentDescription = null,
                                tint = colors.accentRed,
                                modifier = Modifier.size(19.dp)
                            )
                        }

                        DeletingWaveformBars(
                            levels = soundLevels,
                            barCount = if (isWidePad) 14 else 11,
                            color = colors.accentRed
                        )

                        if (!isWidePad) {
                            Spacer(modifier = Modifier.weight(1f))
                        }

                        Box(
                            modifier = Modifier.size(38.dp),
                            contentAlignment = Alignment.Center
                        ) {
                            val dashColor = colors.accentRed.copy(alpha = 0.75f)
                            Canvas(modifier = Modifier.size(38.dp)) {
                                drawCircle(
                                    color = dashColor,
                                    style = Stroke(
                                        width = 1.4.dp.toPx(),
                                        pathEffect = PathEffect.dashPathEffect(
                                            floatArrayOf(4.dp.toPx(), 3.dp.toPx()),
                                            0f
                                        )
                                    )
                                )
                            }
                        }

                        Text(
                            text = "松手删除".loc,
                            color = colors.accentRed,
                            fontSize = 14.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            softWrap = false
                        )
                    }
                }

                else -> {
                    // Holding active (release to send, slide up >= 56dp to lock, slide inward >= 96dp to delete).
                    val slideHintIcon = if (isRtl) Icons.Default.ChevronRight else Icons.Default.ChevronLeft
                    val thumbShiftPx = with(density) { (holdDragOffsetX * 0.45f).dp.toPx().roundToInt() }

                    if (isWidePad) {
                        val hintShiftPx = with(density) { (holdDragOffsetX * 0.18f).dp.toPx().roundToInt() }
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .height(40.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(12.dp)
                        ) {
                            VoiceDictationWaveformBars(
                                levels = displayedLevels,
                                color = accentIndigo,
                                barWidth = 2.6.dp,
                                spacing = 2.4.dp,
                                maxBarHeight = 22.dp,
                                minBarHeight = 4.dp
                            )

                            Text(
                                text = "松开立即发送".loc,
                                color = colors.textSecondary,
                                fontSize = 13.5.sp,
                                fontWeight = FontWeight.Medium,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )

                            Spacer(modifier = Modifier.weight(1f))

                            Row(
                                modifier = Modifier
                                    .offset { IntOffset(hintShiftPx, 0) }
                                    .clip(RoundedCornerShape(999.dp))
                                    .background(colors.textPrimary.copy(alpha = if (colors.isDark) 0.08f else 0.05f))
                                    .padding(horizontal = 11.dp, vertical = 6.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(4.dp)
                            ) {
                                Icon(
                                    imageVector = Icons.Default.DeleteOutline,
                                    contentDescription = null,
                                    tint = colors.textSecondary,
                                    modifier = Modifier.size(15.dp)
                                )
                                Icon(
                                    imageVector = slideHintIcon,
                                    contentDescription = null,
                                    tint = colors.textSecondary.copy(alpha = 0.75f),
                                    modifier = Modifier.size(14.dp)
                                )
                                Text(
                                    text = "左滑删除".loc,
                                    color = colors.textSecondary,
                                    fontSize = 13.sp,
                                    fontWeight = FontWeight.Medium,
                                    maxLines = 1,
                                    softWrap = false
                                )
                            }

                            Box(
                                modifier = Modifier
                                    .offset { IntOffset(thumbShiftPx, 0) }
                                    .size(40.dp)
                                    .shadow(
                                        elevation = 6.dp,
                                        shape = CircleShape,
                                        spotColor = colors.accentIndigo.copy(alpha = 0.35f)
                                    )
                                    .clip(CircleShape)
                                    .background(colors.accentIndigo),
                                contentAlignment = Alignment.Center
                            ) {
                                Icon(
                                    imageVector = Icons.Default.ArrowUpward,
                                    contentDescription = null,
                                    tint = Color.White,
                                    modifier = Modifier.size(19.dp)
                                )
                            }
                        }
                    } else {
                        val hintShiftPx = with(density) { (holdDragOffsetX * 0.15f).dp.toPx().roundToInt() }
                        val showDeleteCue = abs(holdDragOffsetX) > 12f
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .height(40.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            Box(
                                modifier = Modifier
                                    .size(34.dp)
                                    .clip(CircleShape)
                                    .background(colors.textPrimary.copy(alpha = if (colors.isDark) 0.10f else 0.06f)),
                                contentAlignment = Alignment.Center
                            ) {
                                Icon(
                                    imageVector = Icons.Default.DeleteOutline,
                                    contentDescription = null,
                                    tint = colors.textSecondary,
                                    modifier = Modifier.size(17.dp)
                                )
                            }

                            Row(
                                modifier = Modifier
                                    .weight(1f)
                                    .offset { IntOffset(hintShiftPx, 0) },
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(2.dp)
                            ) {
                                if (showDeleteCue) {
                                    Icon(
                                        imageVector = slideHintIcon,
                                        contentDescription = null,
                                        tint = colors.textSecondary.copy(alpha = 0.75f),
                                        modifier = Modifier.size(14.dp)
                                    )
                                }
                                Text(
                                    text = if (showDeleteCue) "左滑删除".loc else "松开立即发送".loc,
                                    color = colors.textSecondary,
                                    fontSize = 13.sp,
                                    fontWeight = FontWeight.Medium,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }

                            VoiceDictationWaveformBars(
                                levels = displayedLevels.takeLast(12),
                                color = accentIndigo,
                                barWidth = 2.4.dp,
                                spacing = 2.dp,
                                maxBarHeight = 20.dp,
                                minBarHeight = 4.dp
                            )

                            Box(
                                modifier = Modifier
                                    .offset { IntOffset(thumbShiftPx, 0) }
                                    .size(40.dp)
                                    .shadow(
                                        elevation = 6.dp,
                                        shape = CircleShape,
                                        spotColor = colors.accentIndigo.copy(alpha = 0.35f)
                                    )
                                    .clip(CircleShape)
                                    .background(colors.accentIndigo),
                                contentAlignment = Alignment.Center
                            ) {
                                Icon(
                                    imageVector = Icons.Default.ArrowUpward,
                                    contentDescription = null,
                                    tint = Color.White,
                                    modifier = Modifier.size(19.dp)
                                )
                            }
                        }
                    }
                }
            }
        }

        // Floating slide-up lock badge (unclipped above the top-end corner during unlocked hold).
        if (isHoldingActive) {
            val pullProgress = ((-holdDragOffsetY) / VoiceDictationGesturePolicy.LOCK_TRIGGER_DISTANCE_DP)
                .coerceIn(0f, 1f)
            val lockScale = 1f + pullProgress * 0.08f
            val badgeOffsetYPx = with(density) { (-58f + holdDragOffsetY * 0.25f).dp.toPx().roundToInt() }
            val badgeOffsetXPx = with(density) { (-14).dp.toPx().roundToInt() }
            val pillShape = RoundedCornerShape(999.dp)
            Column(
                modifier = Modifier
                    .align(Alignment.TopEnd)
                    .offset { IntOffset(if (isRtl) -badgeOffsetXPx else badgeOffsetXPx, badgeOffsetYPx) }
                    .scale(lockScale)
                    .width(40.dp)
                    .height(64.dp)
                    .shadow(
                        elevation = 8.dp,
                        shape = pillShape,
                        ambientColor = Color.Black.copy(alpha = if (colors.isDark) 0.45f else 0.14f),
                        spotColor = Color.Black.copy(alpha = if (colors.isDark) 0.45f else 0.14f)
                    )
                    .clip(pillShape)
                    .background(if (colors.isDark) lerp(colors.surface, colors.accentIndigo, 0.10f) else colors.surface)
                    .border(
                        width = 0.9.dp,
                        color = colors.accentIndigo.copy(alpha = if (colors.isDark) 0.42f else 0.24f),
                        shape = pillShape
                    ),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.Center
            ) {
                Icon(
                    imageVector = if (pullProgress >= 0.75f) Icons.Default.Lock else Icons.Default.LockOpen,
                    contentDescription = null,
                    tint = accentIndigo,
                    modifier = Modifier.size(16.dp)
                )
                Spacer(modifier = Modifier.height(3.dp))
                Icon(
                    imageVector = Icons.Default.KeyboardArrowUp,
                    contentDescription = null,
                    tint = accentIndigo.copy(alpha = 0.85f),
                    modifier = Modifier.size(15.dp)
                )
            }
        }
    }
}

/**
 * Live draft-preserving auto-scrolling preview card shown above the WeChat-style Hold-to-Talk bar.
 */
@Composable
fun HoldBarDictationPreviewCard(
    sessionInitialText: String,
    liveCommittedText: String,
    liveInterimText: String,
    soundLevels: List<Float>,
    isCancelling: Boolean,
    isFinalizingOnly: Boolean,
    holdPromptText: String,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val cardShape = RoundedCornerShape(14.dp)

    Column(
        modifier = modifier
            .fillMaxWidth()
            .clip(cardShape)
            .background(
                if (isCancelling) colors.accentRed.copy(alpha = 0.11f)
                else colors.surface
            )
            .border(
                width = 0.75.dp,
                color = if (isCancelling) colors.accentRed.copy(alpha = 0.38f)
                else colors.accentIndigo.copy(alpha = 0.24f),
                shape = cardShape
            )
            .padding(horizontal = 13.dp, vertical = 10.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        DraftPreservingTranscriptPreview(
            sessionInitialText = sessionInitialText,
            liveCommittedText = liveCommittedText,
            liveInterimText = liveInterimText,
            isDeleting = isCancelling,
            isLocked = false,
            maxHeight = 112.dp
        )

        HorizontalDivider(
            thickness = 0.5.dp,
            color = colors.separator.copy(alpha = 0.45f)
        )

        Row(
            modifier = Modifier
                .fillMaxWidth()
                .heightIn(min = 18.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            when {
                isCancelling -> {
                    Icon(
                        imageVector = Icons.Default.Close,
                        contentDescription = null,
                        tint = colors.accentRed,
                        modifier = Modifier.size(14.dp)
                    )
                    Text(
                        text = "松手取消本次语音".loc,
                        color = colors.accentRed,
                        fontSize = 12.sp,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f)
                    )
                }

                isFinalizingOnly -> {
                    CircularProgressIndicator(
                        color = colors.accentIndigo,
                        strokeWidth = 1.8.dp,
                        modifier = Modifier.size(13.dp)
                    )
                    Text(
                        text = "正在定稿发送…".loc,
                        color = colors.textSecondary,
                        fontSize = 12.sp,
                        fontWeight = FontWeight.Medium,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f)
                    )
                }

                else -> {
                    VoiceDictationWaveformBars(
                        levels = soundLevels.takeLast(10),
                        color = colors.accentIndigo,
                        barWidth = 2.2.dp,
                        spacing = 1.8.dp,
                        maxBarHeight = 15.dp,
                        minBarHeight = 3.dp
                    )
                    Text(
                        text = holdPromptText,
                        color = colors.textSecondary,
                        fontSize = 12.sp,
                        fontWeight = FontWeight.Medium,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f)
                    )
                }
            }
        }
    }
}

@Composable
private fun VoiceDictationWaveformBars(
    levels: List<Float>,
    color: Color,
    barWidth: Dp,
    spacing: Dp,
    maxBarHeight: Dp,
    minBarHeight: Dp,
    modifier: Modifier = Modifier
) {
    Row(
        modifier = modifier.height(maxBarHeight),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(spacing)
    ) {
        levels.forEachIndexed { idx, rawLevel ->
            val clamped = rawLevel.coerceIn(0f, 1f)
            val animated by animateFloatAsState(
                targetValue = clamped,
                animationSpec = tween(durationMillis = 70, easing = FastOutSlowInEasing),
                label = "voice_wave_$idx"
            )
            val barH = minBarHeight + (maxBarHeight - minBarHeight) * animated
            Box(
                modifier = Modifier
                    .width(barWidth)
                    .height(barH)
                    .clip(RoundedCornerShape(barWidth / 2))
                    .background(color.copy(alpha = 0.50f + 0.50f * animated))
            )
        }
    }
}

@Composable
private fun DeletingWaveformBars(
    levels: List<Float>,
    barCount: Int,
    color: Color,
    modifier: Modifier = Modifier
) {
    val minHeight = 4.5.dp
    val maxHeight = 20.dp
    Row(
        modifier = modifier.height(maxHeight),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(2.6.dp)
    ) {
        for (idx in 0 until barCount) {
            val sample = if (idx < levels.size) levels[idx].coerceIn(0.15f, 1f) else 0.25f
            val progress = idx.toFloat() / maxOf(1, barCount - 1).toFloat()
            val alpha = maxOf(0.22f, 0.92f - progress * 0.68f)
            val barH = minHeight + (maxHeight - minHeight) * sample * (1f - progress * 0.35f)
            Box(
                modifier = Modifier
                    .width(2.6.dp)
                    .height(barH)
                    .clip(RoundedCornerShape(1.3.dp))
                    .background(color.copy(alpha = alpha))
            )
        }
    }
}
