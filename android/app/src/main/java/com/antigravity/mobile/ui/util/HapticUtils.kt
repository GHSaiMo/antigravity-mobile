package com.antigravity.mobile.ui.util

import android.content.Context
import android.os.Build
import android.os.VibrationEffect
import android.os.Vibrator
import android.os.VibratorManager
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.hapticfeedback.HapticFeedback
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalHapticFeedback

class HapticManager(
    private val hapticFeedback: HapticFeedback,
    private val context: Context
) {
    private val vibrator: Vibrator? by lazy {
        try {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                val vibratorManager = context.getSystemService(Context.VIBRATOR_MANAGER_SERVICE) as? VibratorManager
                vibratorManager?.defaultVibrator
            } else {
                @Suppress("DEPRECATION")
                context.getSystemService(Context.VIBRATOR_SERVICE) as? Vibrator
            }
        } catch (_: Exception) {
            null
        }
    }

    /**
     * Light tick — equivalent to iOS UIImpactFeedbackGenerator(style: .light)
     */
    fun light() {
        try {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q && vibrator?.hasVibrator() == true) {
                vibrator?.vibrate(VibrationEffect.createPredefined(VibrationEffect.EFFECT_TICK))
            } else {
                hapticFeedback.performHapticFeedback(HapticFeedbackType.TextHandleMove)
            }
        } catch (_: Exception) {
            hapticFeedback.performHapticFeedback(HapticFeedbackType.TextHandleMove)
        }
    }

    /**
     * Medium click — equivalent to iOS UIImpactFeedbackGenerator(style: .medium)
     */
    fun medium() {
        try {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q && vibrator?.hasVibrator() == true) {
                vibrator?.vibrate(VibrationEffect.createPredefined(VibrationEffect.EFFECT_CLICK))
            } else {
                hapticFeedback.performHapticFeedback(HapticFeedbackType.LongPress)
            }
        } catch (_: Exception) {
            hapticFeedback.performHapticFeedback(HapticFeedbackType.LongPress)
        }
    }

    /**
     * Heavy confirmation feedback
     */
    fun heavy() {
        try {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q && vibrator?.hasVibrator() == true) {
                vibrator?.vibrate(VibrationEffect.createPredefined(VibrationEffect.EFFECT_HEAVY_CLICK))
            } else {
                hapticFeedback.performHapticFeedback(HapticFeedbackType.LongPress)
            }
        } catch (_: Exception) {
            hapticFeedback.performHapticFeedback(HapticFeedbackType.LongPress)
        }
    }

    /**
     * Success confirmation feedback
     */
    fun success() {
        heavy()
    }

    /**
     * Long press tactile feedback
     */
    fun longPress() {
        hapticFeedback.performHapticFeedback(HapticFeedbackType.LongPress)
    }
}

@Composable
fun rememberHaptic(): HapticManager {
    val hapticFeedback = LocalHapticFeedback.current
    val context = LocalContext.current.applicationContext
    return remember(hapticFeedback, context) {
        HapticManager(hapticFeedback, context)
    }
}

enum class ForegroundHapticKind {
    COMPLETED,
    ACTION_REQUIRED,
    ERROR
}

/**
 * Deduplicated foreground completion/attention haptic feedback (mirrors iOS `63c186fa`).
 * Fires a subtle tactile cue via [Vibrator] even when the device is in silent/vibrate mode,
 * suppressing duplicate triggers across WebSocket, HTTP polling, and foreground push within 12s.
 */
object ForegroundCompletionHaptic {
    private const val DEDUP_WINDOW_MS = 12_000L

    private data class Record(
        val timestampMs: Long,
        val stepCount: Int,
        val kind: ForegroundHapticKind
    )

    private val lock = Any()
    private val lastByCascade = LinkedHashMap<String, Record>()

    internal fun shouldFire(
        cascadeId: String,
        stepCount: Int,
        kind: ForegroundHapticKind,
        nowMs: Long = System.currentTimeMillis()
    ): Boolean {
        val cleanId = cascadeId.trim()
        if (cleanId.isEmpty()) return false
        synchronized(lock) {
            val prev = lastByCascade[cleanId]
            if (prev != null &&
                nowMs - prev.timestampMs in 0L until DEDUP_WINDOW_MS &&
                prev.stepCount == stepCount &&
                prev.kind == kind
            ) {
                return false
            }
            lastByCascade[cleanId] = Record(nowMs, stepCount, kind)
            if (lastByCascade.size > 64) {
                val oldestKey = lastByCascade.keys.firstOrNull()
                if (oldestKey != null) lastByCascade.remove(oldestKey)
            }
            return true
        }
    }

    internal fun resetForTesting() {
        synchronized(lock) { lastByCascade.clear() }
    }

    fun triggerIfNeeded(
        context: Context?,
        cascadeId: String,
        stepCount: Int,
        kind: ForegroundHapticKind
    ) {
        val appCtx = context?.applicationContext ?: return
        if (!shouldFire(cascadeId, stepCount, kind)) return
        try {
            val vibrator = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                (appCtx.getSystemService(Context.VIBRATOR_MANAGER_SERVICE) as? VibratorManager)?.defaultVibrator
            } else {
                @Suppress("DEPRECATION")
                appCtx.getSystemService(Context.VIBRATOR_SERVICE) as? Vibrator
            } ?: return
            if (!vibrator.hasVibrator()) return
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                val effectId = when (kind) {
                    ForegroundHapticKind.COMPLETED -> VibrationEffect.EFFECT_CLICK
                    ForegroundHapticKind.ACTION_REQUIRED -> VibrationEffect.EFFECT_DOUBLE_CLICK
                    ForegroundHapticKind.ERROR -> VibrationEffect.EFFECT_HEAVY_CLICK
                }
                vibrator.vibrate(VibrationEffect.createPredefined(effectId))
            } else {
                val durationMs = when (kind) {
                    ForegroundHapticKind.COMPLETED -> 28L
                    ForegroundHapticKind.ACTION_REQUIRED -> 48L
                    ForegroundHapticKind.ERROR -> 65L
                }
                @Suppress("DEPRECATION")
                vibrator.vibrate(VibrationEffect.createOneShot(durationMs, VibrationEffect.DEFAULT_AMPLITUDE))
            }
        } catch (_: Exception) {
        }
    }
}


object HapticUtils {
    fun lightTap(context: Context) {
        try {
            val vibrator = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                val vm = context.getSystemService(Context.VIBRATOR_MANAGER_SERVICE) as? VibratorManager
                vm?.defaultVibrator
            } else {
                @Suppress("DEPRECATION")
                context.getSystemService(Context.VIBRATOR_SERVICE) as? Vibrator
            }
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q && vibrator?.hasVibrator() == true) {
                vibrator.vibrate(VibrationEffect.createPredefined(VibrationEffect.EFFECT_TICK))
            }
        } catch (_: Exception) {}
    }

    fun heavyClick(context: Context) {
        try {
            val vibrator = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                val vm = context.getSystemService(Context.VIBRATOR_MANAGER_SERVICE) as? VibratorManager
                vm?.defaultVibrator
            } else {
                @Suppress("DEPRECATION")
                context.getSystemService(Context.VIBRATOR_SERVICE) as? Vibrator
            }
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q && vibrator?.hasVibrator() == true) {
                vibrator.vibrate(VibrationEffect.createPredefined(VibrationEffect.EFFECT_HEAVY_CLICK))
            }
        } catch (_: Exception) {}
    }
}
