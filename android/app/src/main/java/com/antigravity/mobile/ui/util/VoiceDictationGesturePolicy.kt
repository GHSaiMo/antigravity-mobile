package com.antigravity.mobile.ui.util

import com.antigravity.mobile.data.service.VoiceDictationMode

/** Locked 2D drag axis for the Telegram-style always-visible microphone hold gesture. */
enum class AlwaysMicDragAxis {
    NONE,
    VERTICAL_LOCK,
    HORIZONTAL_DELETE
}

/** Result of evaluating a touch drag vector relative to the initial touch-down point. */
data class AlwaysMicGestureEvaluation(
    val axis: AlwaysMicDragAxis,
    /** Visual horizontal offset in dp (negative when sliding left in LTR; positive when sliding right in RTL). */
    val dragOffsetXDp: Float,
    /** Visual vertical offset in dp (negative when sliding upward toward the lock indicator). */
    val dragOffsetYDp: Float,
    /** True once the upward slide crosses [VoiceDictationGesturePolicy.LOCK_TRIGGER_DISTANCE_DP] along the vertical axis. */
    val shouldLock: Boolean,
    /** True while the inward horizontal slide is inside the delete zone (fixed physical threshold with hysteresis). */
    val shouldDelete: Boolean
)

/** Outcome resolved when a touch on the always-visible microphone button ends or is cancelled. */
enum class AlwaysMicReleaseAction {
    /** Recording is already locked hands-free; lifting the finger keeps recording active. */
    KEEP_LOCKED,
    /** Quick tap released before hold started; start hands-free locked dictation immediately. */
    START_LOCKED,
    /**
     * Slightly slower tap released right after hold started (without sliding or recognized speech);
     * smoothly promote the live session into locked hands-free dictation instead of flashing/sending.
     */
    PROMOTE_TO_LOCKED,
    /** Normal hold-to-talk released in place; finalize and auto-send. */
    AUTO_SEND,
    /** Slide-to-delete triggered or system interruption cancelled an unlocked hold. */
    CANCEL,
    /** Touch moved away before starting or was cancelled before recording began. */
    IGNORE
}

/**
 * Pure, Android-UI-free policy governing voice dictation settings migration and Telegram-style 2D gesture thresholds.
 * 1:1 port of iOS `VoiceDictationGesturePolicy.swift`.
 */
object VoiceDictationGesturePolicy {
    /**
     * Hold duration before live capture begins (fast enough to avoid clipping the first syllable).
     * Taps released before this threshold start hands-free locked dictation directly.
     */
    const val SHORT_TAP_GUARD_MS: Long = 140L

    /**
     * Upper bound for a single tap without drag or recognized speech to smoothly promote a just-started
     * hold session into locked hands-free dictation rather than cancelling or flashing.
     */
    const val TAP_TO_LOCK_MAX_MS: Long = 260L

    /** Movement threshold before locking onto either the vertical-lock or horizontal-delete axis. */
    const val AXIS_COMMIT_THRESHOLD_DP: Float = 14f

    /** Upward drag distance (dp) to lock hands-free recording. */
    const val LOCK_TRIGGER_DISTANCE_DP: Float = 56f

    /** Fixed physical inward drag distance (dp) to enter the delete state on both phones and wide tablets. */
    const val DELETE_TRIGGER_DISTANCE_DP: Float = 96f

    /** Hysteresis release threshold (dp) to exit delete state cleanly without flicker. */
    const val DELETE_RELEASE_HYSTERESIS_DP: Float = 80f

    /** Visual clamping limits for live drag feedback. */
    const val MAX_VISUAL_HORIZONTAL_DRAG_DP: Float = 116f
    const val MAX_VISUAL_VERTICAL_DRAG_DP: Float = 72f

    /** Pre-trigger touch slop (dp) for outward movement before hold capture begins. */
    const val PRE_TRIGGER_MOVE_SLOP_DP: Float = 22f

    /**
     * Resolves the persisted 3-way dictation mode with seamless legacy migration from
     * `enableVoiceMode` + `enableWeChatHoldToTalk`.
     */
    fun resolveMigratedMode(
        savedRawValue: String?,
        legacyEnableVoiceMode: Boolean,
        legacyEnableWeChatHoldToTalk: Boolean
    ): VoiceDictationMode {
        val parsed = VoiceDictationMode.fromRawValue(savedRawValue)
        if (parsed != null) return parsed
        if (!legacyEnableVoiceMode) return VoiceDictationMode.OFF
        return if (legacyEnableWeChatHoldToTalk) {
            VoiceDictationMode.HOLD_BAR
        } else {
            VoiceDictationMode.ALWAYS_MIC
        }
    }

    /**
     * Evaluates a touch drag vector `(dxDp, dyDp)` in screen coordinates (positive X = right, positive Y = down)
     * into a locked 2D axis, clamped visual offsets, and lock/delete triggers.
     * Automatically mirrors horizontal delete direction for RTL layouts (`isRtl == true`).
     */
    fun evaluateDrag(
        dxDp: Float,
        dyDp: Float,
        currentAxis: AlwaysMicDragAxis,
        isCurrentlyDeleting: Boolean,
        isRtl: Boolean
    ): AlwaysMicGestureEvaluation {
        // Inward horizontal distance toward the center of the composer (left in LTR, right in RTL).
        val inwardX = if (isRtl) dxDp else -dxDp
        // Upward vertical distance toward the floating lock badge.
        val upwardY = -dyDp

        var nextAxis = currentAxis
        if (nextAxis == AlwaysMicDragAxis.NONE) {
            val positiveInward = maxOf(0f, inwardX)
            val positiveUpward = maxOf(0f, upwardY)
            if (positiveUpward >= AXIS_COMMIT_THRESHOLD_DP && positiveUpward >= positiveInward) {
                nextAxis = AlwaysMicDragAxis.VERTICAL_LOCK
            } else if (positiveInward >= AXIS_COMMIT_THRESHOLD_DP && positiveInward > positiveUpward) {
                nextAxis = AlwaysMicDragAxis.HORIZONTAL_DELETE
            }
        }

        return when (nextAxis) {
            AlwaysMicDragAxis.VERTICAL_LOCK -> {
                val clampedUp = minOf(MAX_VISUAL_VERTICAL_DRAG_DP, maxOf(0f, upwardY))
                AlwaysMicGestureEvaluation(
                    axis = AlwaysMicDragAxis.VERTICAL_LOCK,
                    dragOffsetXDp = 0f,
                    dragOffsetYDp = if (clampedUp == 0f) 0f else -clampedUp,
                    shouldLock = upwardY >= LOCK_TRIGGER_DISTANCE_DP,
                    shouldDelete = false
                )
            }

            AlwaysMicDragAxis.HORIZONTAL_DELETE -> {
                val clampedInward = minOf(MAX_VISUAL_HORIZONTAL_DRAG_DP, maxOf(0f, inwardX))
                val visualX = when {
                    clampedInward == 0f -> 0f
                    isRtl -> clampedInward
                    else -> -clampedInward
                }
                val deleteActive = if (isCurrentlyDeleting) {
                    inwardX >= DELETE_RELEASE_HYSTERESIS_DP
                } else {
                    inwardX >= DELETE_TRIGGER_DISTANCE_DP
                }
                AlwaysMicGestureEvaluation(
                    axis = AlwaysMicDragAxis.HORIZONTAL_DELETE,
                    dragOffsetXDp = visualX,
                    dragOffsetYDp = 0f,
                    shouldLock = false,
                    shouldDelete = deleteActive
                )
            }

            AlwaysMicDragAxis.NONE -> {
                val clampedUp = minOf(AXIS_COMMIT_THRESHOLD_DP, maxOf(0f, upwardY))
                val clampedInward = minOf(AXIS_COMMIT_THRESHOLD_DP, maxOf(0f, inwardX))
                val visualX = when {
                    clampedInward == 0f -> 0f
                    isRtl -> clampedInward
                    else -> -clampedInward
                }
                AlwaysMicGestureEvaluation(
                    axis = AlwaysMicDragAxis.NONE,
                    dragOffsetXDp = visualX,
                    dragOffsetYDp = if (clampedUp == 0f) 0f else -clampedUp,
                    shouldLock = false,
                    shouldDelete = false
                )
            }
        }
    }

    /** Resolves what should happen when a touch on the always-visible microphone ends or is cancelled. */
    fun resolveReleaseAction(
        wasLocked: Boolean,
        wasHolding: Boolean,
        wasMovedBeforeTrigger: Boolean,
        cancelledBySystem: Boolean,
        isDeleting: Boolean,
        dragAxis: AlwaysMicDragAxis,
        holdDurationMs: Long,
        travelDistanceDp: Float,
        didRecognizeSpeech: Boolean
    ): AlwaysMicReleaseAction {
        if (wasLocked) {
            return AlwaysMicReleaseAction.KEEP_LOCKED
        }
        if (cancelledBySystem) {
            return if (wasHolding) AlwaysMicReleaseAction.CANCEL else AlwaysMicReleaseAction.IGNORE
        }
        if (!wasHolding) {
            return if (wasMovedBeforeTrigger) {
                AlwaysMicReleaseAction.IGNORE
            } else {
                AlwaysMicReleaseAction.START_LOCKED
            }
        }
        if (isDeleting) {
            return AlwaysMicReleaseAction.CANCEL
        }
        if (dragAxis == AlwaysMicDragAxis.NONE &&
            holdDurationMs <= TAP_TO_LOCK_MAX_MS &&
            travelDistanceDp <= AXIS_COMMIT_THRESHOLD_DP &&
            !didRecognizeSpeech
        ) {
            return AlwaysMicReleaseAction.PROMOTE_TO_LOCKED
        }
        return AlwaysMicReleaseAction.AUTO_SEND
    }

    /**
     * Returns the pre-existing draft prefix within [committedText] so deleting previews keep the
     * existing draft in primary color and tint ONLY newly dictated speech red.
     */
    fun matchExistingDraftPrefix(sessionInitialText: String, committedText: String): String? {
        val trimmedBase = sessionInitialText.trim()
        if (trimmedBase.isEmpty()) return null
        return when {
            committedText.startsWith(sessionInitialText) -> sessionInitialText
            committedText.startsWith(trimmedBase) -> trimmedBase
            else -> null
        }
    }
}
