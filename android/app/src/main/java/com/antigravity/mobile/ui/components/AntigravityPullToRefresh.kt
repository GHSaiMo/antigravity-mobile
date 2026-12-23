package com.antigravity.mobile.ui.components

import android.provider.Settings
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.material3.pulltorefresh.PullToRefreshState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.BlendMode
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.CompositingStrategy
import androidx.compose.ui.graphics.Paint
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.clipPath
import androidx.compose.ui.graphics.drawscope.drawIntoCanvas
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.nestedscroll.NestedScrollConnection
import androidx.compose.ui.input.nestedscroll.NestedScrollSource
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.antigravity.mobile.ui.util.rememberHaptic
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.first
import kotlin.math.PI
import kotlin.math.abs
import kotlin.math.exp
import kotlin.math.max
import kotlin.math.min
import kotlin.math.sin
import kotlin.math.sqrt

private const val M_ASPECT_RATIO = 1.6370f
private const val BASE_M_HEIGHT_DP = 22.0f
private const val TOP_BLEED_DP = 42.0f
private const val CONVERGE_DURATION_SEC = 0.54f
private const val MIN_ACTIVE_DURATION_MS = 880L
private const val EXIT_DURATION_SEC = 0.62f
private const val EXIT_HOLD_MS = 225L
private const val HIDE_FRACTION_THRESHOLD = 0.015f

private enum class AntigravityPullPhase {
    Idle,
    Pulling,
    Converging,
    Refreshing,
    Completing,
}

private data class RainbowSpringCoilSpec(
    val emergeStart: Float,
    val emergeEnd: Float,
    val coilFrac: Float,
    val scale: Float,
    val strokeWidthDp: Float,
    val pullStiffness: Float,
    val reboundDelaySec: Float,
    val lightColor: Color,
    val darkColor: Color,
    val lightAlpha: Float,
    val darkAlpha: Float,
)

/**
 * 7 whisper-light translucent rainbow wireframe coils stacked upward from the main M
 * (Red closest -> Orange -> Yellow -> Green -> Cyan -> Blue -> Indigo-Violet topmost; zero magenta).
 */
private val RAINBOW_COILS: List<RainbowSpringCoilSpec> = listOf(
    // 1 (closest): Coral Red
    RainbowSpringCoilSpec(
        emergeStart = 0.06f, emergeEnd = 0.30f, coilFrac = 0.15f, scale = 0.97f, strokeWidthDp = 0.92f,
        pullStiffness = 380f, reboundDelaySec = 0.072f,
        lightColor = Color(0xFFE6484F), darkColor = Color(0xFFFF636B),
        lightAlpha = 0.40f, darkAlpha = 0.44f
    ),
    // 2: Warm Orange
    RainbowSpringCoilSpec(
        emergeStart = 0.12f, emergeEnd = 0.40f, coilFrac = 0.29f, scale = 0.93f, strokeWidthDp = 0.86f,
        pullStiffness = 350f, reboundDelaySec = 0.060f,
        lightColor = Color(0xFFEA7622), darkColor = Color(0xFFFF9642),
        lightAlpha = 0.34f, darkAlpha = 0.38f
    ),
    // 3: Solar Gold Yellow
    RainbowSpringCoilSpec(
        emergeStart = 0.18f, emergeEnd = 0.50f, coilFrac = 0.43f, scale = 0.89f, strokeWidthDp = 0.81f,
        pullStiffness = 320f, reboundDelaySec = 0.048f,
        lightColor = Color(0xFFD69B06), darkColor = Color(0xFFFBD34D),
        lightAlpha = 0.29f, darkAlpha = 0.33f
    ),
    // 4: Emerald Green
    RainbowSpringCoilSpec(
        emergeStart = 0.24f, emergeEnd = 0.60f, coilFrac = 0.57f, scale = 0.85f, strokeWidthDp = 0.76f,
        pullStiffness = 292f, reboundDelaySec = 0.036f,
        lightColor = Color(0xFF12A86C), darkColor = Color(0xFF2AE096),
        lightAlpha = 0.24f, darkAlpha = 0.28f
    ),
    // 5: Teal Cyan
    RainbowSpringCoilSpec(
        emergeStart = 0.30f, emergeEnd = 0.70f, coilFrac = 0.71f, scale = 0.81f, strokeWidthDp = 0.70f,
        pullStiffness = 266f, reboundDelaySec = 0.024f,
        lightColor = Color(0xFF089EB8), darkColor = Color(0xFF24D4EE),
        lightAlpha = 0.20f, darkAlpha = 0.23f
    ),
    // 6: Sky Blue
    RainbowSpringCoilSpec(
        emergeStart = 0.36f, emergeEnd = 0.80f, coilFrac = 0.85f, scale = 0.77f, strokeWidthDp = 0.65f,
        pullStiffness = 242f, reboundDelaySec = 0.012f,
        lightColor = Color(0xFF257BE8), darkColor = Color(0xFF4CA3FF),
        lightAlpha = 0.16f, darkAlpha = 0.19f
    ),
    // 7 (topmost): Indigo-Violet (restrained cool indigo, zero magenta; recoils first on release)
    RainbowSpringCoilSpec(
        emergeStart = 0.42f, emergeEnd = 0.90f, coilFrac = 1.00f, scale = 0.73f, strokeWidthDp = 0.60f,
        pullStiffness = 220f, reboundDelaySec = 0.000f,
        lightColor = Color(0xFF5B5CE6), darkColor = Color(0xFF8183FA),
        lightAlpha = 0.12f, darkAlpha = 0.15f
    ),
)

private class RainbowSpringPhysicsState {
    val directLiftDp = FloatArray(RAINBOW_COILS.size)
    val oscDp = FloatArray(RAINBOW_COILS.size)
    val oscVelDp = FloatArray(RAINBOW_COILS.size)
    val liftDp = FloatArray(RAINBOW_COILS.size)
    val velDp = FloatArray(RAINBOW_COILS.size)
    val active = BooleanArray(RAINBOW_COILS.size)
    var mainReleaseOffsetAboveListDp: Float = 24f
    var settleReferenceGapDp: Float = 74f
    var bloomExpandDurationSec: Float = 0f
    var bloomTargetSpanDp: Float = 56f
    var lastRenderedMainYDp: Float = 0f
    var hasLastRenderedMainY: Boolean = false
    var lastRenderedScaleX: Float = 1f
    var lastRenderedScaleY: Float = 1f
    var exitStartLocalYDp: Float = 72f
    var exitStartSignedGapDp: Float = 74f
    var exitMinSignedGapDp: Float = 74f
    var exitAnchorAboveListDp: Float = 36f
    var exitLiftDistanceDp: Float = 54f
    var exitStartScaleX: Float = 1f
    var exitStartScaleY: Float = 1f
    private var hasSyncedPull = false

    fun resetCoils() {
        bloomExpandDurationSec = 0f
        hasSyncedPull = false
        for (i in liftDp.indices) {
            directLiftDp[i] = 0f
            oscDp[i] = 0f
            oscVelDp[i] = 0f
            liftDp[i] = 0f
            velDp[i] = 0f
            active[i] = false
        }
    }

    fun reset() {
        resetCoils()
        mainReleaseOffsetAboveListDp = 24f
        settleReferenceGapDp = 74f
        lastRenderedMainYDp = 0f
        hasLastRenderedMainY = false
        lastRenderedScaleX = 1f
        lastRenderedScaleY = 1f
        exitStartSignedGapDp = 74f
        exitMinSignedGapDp = 74f
        exitAnchorAboveListDp = 36f
    }

    fun syncDirectPull(visibleSlotDp: Float, topBleedDp: Float, progress: Float) {
        val mainYDp = computePullMainCenterYDp(visibleSlotDp, topBleedDp, progress)
        val targetSpanDp = computePullSpringSpanDp(visibleSlotDp, mainYDp, topBleedDp)
        val resetOsc = !hasSyncedPull
        hasSyncedPull = true

        for (i in RAINBOW_COILS.indices) {
            val spec = RAINBOW_COILS[i]
            val target = targetSpanDp * spec.coilFrac
            if (resetOsc) {
                directLiftDp[i] = target
                oscDp[i] = 0f
                oscVelDp[i] = 0f
            } else {
                val delta = target - directLiftDp[i]
                directLiftDp[i] = target
                val rawOsc = oscDp[i] - delta * (0.14f + spec.coilFrac * 0.10f)
                val negBound = min(7.0f, target * 0.16f)
                val posBound = min(9.5f, target * 0.22f)
                oscDp[i] = rawOsc.coerceIn(-negBound, posBound)
            }
            liftDp[i] = max(0f, directLiftDp[i] + oscDp[i])
            active[i] = target > 0.5f || liftDp[i] > 0.5f
        }
    }

    fun stepPull(dt: Float, visibleSlotDp: Float, topBleedDp: Float, progress: Float) {
        syncDirectPull(visibleSlotDp, topBleedDp, progress)
        val substeps = if (dt > 1f / 90f) 2 else 1
        val subDt = dt / substeps
        val zeta = 0.46f

        for (i in RAINBOW_COILS.indices) {
            val spec = RAINBOW_COILS[i]
            val target = directLiftDp[i]
            val stiffness = spec.pullStiffness * 2.35f
            val damping = 2f * zeta * sqrt(stiffness)
            var o = oscDp[i]
            var v = oscVelDp[i]
            repeat(substeps) {
                val a = -stiffness * o - damping * v
                v += a * subDt
                o += v * subDt
            }
            val negBound = min(7.5f, max(0f, target * 0.18f))
            val posBound = min(10.0f, max(0f, target * 0.24f))
            o = o.coerceIn(-negBound, posBound)
            oscDp[i] = o
            oscVelDp[i] = v
            liftDp[i] = max(0f, target + o)
            active[i] = target > 0.4f || abs(o) > 0.15f
        }
    }

    fun prepareLiftOff(signedSlotGapDp: Float, topBleedDp: Float) {
        val currentListTopYDp = topBleedDp + signedSlotGapDp
        val defaultAnchorDp = (settleReferenceGapDp * 0.50f).coerceIn(22f, 46f)
        val fallbackY = currentListTopYDp - defaultAnchorDp
        exitStartSignedGapDp = signedSlotGapDp
        exitMinSignedGapDp = signedSlotGapDp
        exitStartLocalYDp = if (hasLastRenderedMainY) {
            min(lastRenderedMainYDp, currentListTopYDp - 14f)
        } else {
            fallbackY
        }
        exitAnchorAboveListDp = max(18f, currentListTopYDp - exitStartLocalYDp)
        exitStartScaleX = lastRenderedScaleX
        exitStartScaleY = lastRenderedScaleY
        exitLiftDistanceDp = (max(exitStartLocalYDp, topBleedDp) - topBleedDp * 0.20f).coerceIn(48f, 64f)
        resetCoils()
    }

    /**
     * Prepares the release choreography directly from the live stretched Y-axis spring.
     * Inserts a short bloom-out beat ONLY if an ultra-shallow rapid flick released before coils opened.
     */
    fun prepareRebound(
        signedSlotGapDp: Float,
        topBleedDp: Float,
        progress: Float,
        reduceMotion: Boolean,
    ): Float {
        val initialSlotDp = max(signedSlotGapDp, 64f)
        settleReferenceGapDp = signedSlotGapDp.coerceIn(64f, 92f)
        val mainYDp = computePullMainCenterYDp(initialSlotDp, topBleedDp, progress)
        val minOffsetAboveList = 12f + BASE_M_HEIGHT_DP * 0.5f
        mainReleaseOffsetAboveListDp = max(minOffsetAboveList, (topBleedDp + initialSlotDp) - mainYDp)

        val spanDp = computePullSpringSpanDp(initialSlotDp, mainYDp, topBleedDp)
        for (i in RAINBOW_COILS.indices) {
            val direct = spanDp * RAINBOW_COILS[i].coilFrac
            if (!active[i] || liftDp[i] < direct * 0.78f) {
                liftDp[i] = direct
                velDp[i] = 0f
            } else {
                velDp[i] = oscVelDp[i] * 0.35f
            }
            active[i] = liftDp[i] > 0.5f
        }

        val currentTopLift = liftDp.lastOrNull() ?: 0f
        val minFullBloomLift = 44f
        val deficit = ((minFullBloomLift - currentTopLift) / minFullBloomLift).coerceIn(0f, 1f)

        if (!reduceMotion && deficit > 0.18f) {
            bloomExpandDurationSec = 0.16f + deficit * 0.08f
            val lowMainYDp = topBleedDp + max(BASE_M_HEIGHT_DP * 0.5f + 4f, initialSlotDp - 10f - BASE_M_HEIGHT_DP * 0.5f)
            bloomTargetSpanDp = min(max(50f, lowMainYDp - (topBleedDp * 0.42f)), 72f)
            for (i in RAINBOW_COILS.indices) {
                val spec = RAINBOW_COILS[i]
                active[i] = true
                val desired = bloomTargetSpanDp * spec.coilFrac
                val gap = max(0f, desired - liftDp[i])
                velDp[i] = max(velDp[i], gap * 7.8f)
            }
        } else {
            bloomExpandDurationSec = 0f
        }
        return bloomExpandDurationSec
    }

    fun stepConverge(dt: Float, elapsedSec: Float) {
        val substeps = if (dt > 1f / 90f) 2 else 1
        val subDt = dt / substeps

        if (elapsedSec < bloomExpandDurationSec) {
            // Beat 1 (Fast Flick Only): Spring coils swiftly bloom open upward into full rainbow fan.
            val stiffness = 440f
            val zeta = 0.66f
            val damping = 2f * zeta * sqrt(stiffness)
            for (i in RAINBOW_COILS.indices) {
                if (!active[i]) continue
                val target = bloomTargetSpanDp * RAINBOW_COILS[i].coilFrac
                var x = liftDp[i]
                var v = velDp[i]
                repeat(substeps) {
                    val a = stiffness * (target - x) - damping * v
                    v += a * subDt
                    x += v * subDt
                }
                liftDp[i] = x
                velDp[i] = v
            }
            return
        }

        // Beat 2: Underdamped elastic rebound snapping top-down into the solid brand M.
        val reboundElapsed = elapsedSec - bloomExpandDurationSec
        val stiffness = 350f
        val zeta = 0.42f
        val damping = 2f * zeta * sqrt(stiffness)

        for (i in RAINBOW_COILS.indices) {
            val spec = RAINBOW_COILS[i]
            if (!active[i] || reboundElapsed < spec.reboundDelaySec) continue
            var x = liftDp[i]
            var v = velDp[i]
            repeat(substeps) {
                val a = -stiffness * x - damping * v
                v += a * subDt
                x += v * subDt
            }
            liftDp[i] = x
            velDp[i] = v
        }
    }
}

private fun computePullMainCenterYDp(visibleSlotDp: Float, topBleedDp: Float, progress: Float): Float {
    val reveal = smoothstep(0.05f, 0.28f, progress)
    val mainScale = lerpF(0.84f, 1.0f, reveal)
    val mH = BASE_M_HEIGHT_DP * mainScale
    val bottomMargin = min(14f, max(7f, visibleSlotDp * 0.18f))
    return topBleedDp + visibleSlotDp - bottomMargin - mH * 0.5f
}

private fun computePullSpringSpanDp(visibleSlotDp: Float, mainCenterYDp: Float, topBleedDp: Float): Float {
    val effectiveY = max(0f, visibleSlotDp - 12f)
    val headroom = max(0f, mainCenterYDp - (topBleedDp * 0.34f + BASE_M_HEIGHT_DP * 0.36f))
    val onset = smoothstep(0f, 12f, effectiveY)
    val rawSpan = min(headroom * 0.92f, effectiveY * 0.98f) * onset
    return if (rawSpan <= 116f) {
        rawSpan
    } else {
        116f + (1f - exp(-(rawSpan - 116f) / 52f)) * 48f
    }
}

/**
 * Custom "Multigravity 7-Color Rainbow Spring" pull-to-refresh container for the home list.
 *
 * Pushes list content downward smoothly via GPU [graphicsLayer] translation (zero relayout) and
 * renders the four-stage choreography synced with iOS and Web PWA (zero horizontal wave line):
 * 1. Pulling: Solid brand "M" rides near the bottom of the open pull gap while 7 feather-light
 *    translucent rainbow wireframe coils (Red closest -> Indigo-Violet topmost) stretch upward
 *    like a real damped spring with subtle inertial lag.
 * 2. Converging: Releasing above threshold fires a staggered top-down underdamped spring recoil
 *    into the main M with elastic overshoot, squash-and-bounce, sheen, and a brand contour ring.
 * 3. Refreshing: Unified M floats weightlessly in clean negative space with a gentle contour breath.
 * 4. Completing (Plan B): Diagonal specular sheen sweeps across the M + single delicate echo contour,
 *    then the M lifts weightlessly upward and dissolves cleanly.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun AntigravityPullToRefreshBox(
    isRefreshing: Boolean,
    onRefresh: () -> Unit,
    state: PullToRefreshState,
    refreshTriggerToken: Int,
    topBarHeight: Dp,
    isDark: Boolean,
    modifier: Modifier = Modifier,
    revealHeight: Dp = 92.dp,
    listScrollOffsetPxProvider: () -> Float = { 0f },
    content: @Composable BoxScope.() -> Unit,
) {
    val context = LocalContext.current
    val density = LocalDensity.current
    val haptic = rememberHaptic()
    val currentIsRefreshing by rememberUpdatedState(isRefreshing)
    val currentScrollOffsetProvider by rememberUpdatedState(listScrollOffsetPxProvider)

    val reduceMotion = remember(context) {
        runCatching {
            Settings.Global.getFloat(
                context.contentResolver,
                Settings.Global.ANIMATOR_DURATION_SCALE,
                1f
            ) == 0f
        }.getOrDefault(false)
    }

    val springPhysics = remember { RainbowSpringPhysicsState() }
    var visualRefreshing by remember { mutableStateOf(isRefreshing) }
    var phase by remember { mutableStateOf(if (isRefreshing) AntigravityPullPhase.Refreshing else AntigravityPullPhase.Idle) }
    var phaseStartNanos by remember { mutableLongStateOf(0L) }
    var frameNanos by remember { mutableLongStateOf(0L) }
    var convergeStartProgress by remember { mutableFloatStateOf(1f) }
    var wasRefreshing by remember { mutableStateOf(isRefreshing) }
    var sawRealRefreshing by remember { mutableStateOf(isRefreshing) }
    var activeStartMs by remember { mutableLongStateOf(0L) }
    var requiredActiveDurationMs by remember { mutableLongStateOf(MIN_ACTIVE_DURATION_MS) }
    var didFireThresholdHaptic by remember { mutableStateOf(false) }
    var upwardDismissPx by remember { mutableFloatStateOf(0f) }

    val topBleedDp = min(TOP_BLEED_DP, topBarHeight.value).dp
    val topBleedPx = with(density) { topBleedDp.toPx() }
    val revealPx = with(density) { revealHeight.toPx() }
    val dampedTranslationPx by remember(state, revealPx) {
        derivedStateOf {
            val raw = state.distanceFraction.coerceAtLeast(0f)
            if (raw <= 0.001f) {
                0f
            } else {
                val damped = if (raw <= 1f) {
                    raw
                } else {
                    1f + (1f - exp(-(raw - 1f) * 1.15f)) * 0.85f
                }
                revealPx * damped
            }
        }
    }
    val effectiveTranslationPx by remember(state, revealPx) {
        derivedStateOf {
            (dampedTranslationPx - upwardDismissPx).coerceAtLeast(0f)
        }
    }
    val signedSlotGapPx by remember(state, revealPx) {
        derivedStateOf {
            effectiveTranslationPx - currentScrollOffsetProvider()
        }
    }

    val activeRefreshDismissNestedScroll = remember(state, revealPx) {
        object : NestedScrollConnection {
            override fun onPreScroll(available: Offset, source: NestedScrollSource): Offset {
                val currentPhase = phase
                val isActiveOrCompleting = currentPhase == AntigravityPullPhase.Converging ||
                    currentPhase == AntigravityPullPhase.Refreshing ||
                    currentPhase == AntigravityPullPhase.Completing
                if (!isActiveOrCompleting) return Offset.Zero

                val rawTrans = dampedTranslationPx
                if (rawTrans <= 0.5f) return Offset.Zero

                // Synchronously fold the active refresh gap 1:1 with the user's upward drag/fling
                // before LazyColumn scrolls, so the list body and rainbow M move upward together
                // without hovering over cards or jumping when the refresh finishes.
                if (available.y < 0f) {
                    val remainingGap = (rawTrans - upwardDismissPx).coerceAtLeast(0f)
                    if (remainingGap > 0f) {
                        val consume = min(-available.y, remainingGap)
                        upwardDismissPx += consume
                        return Offset(0f, -consume)
                    }
                } else if (available.y > 0f &&
                    currentPhase != AntigravityPullPhase.Completing &&
                    upwardDismissPx > 0f &&
                    currentScrollOffsetProvider() <= 0.5f
                ) {
                    val restore = min(available.y, upwardDismissPx)
                    upwardDismissPx = (upwardDismissPx - restore).coerceAtLeast(0f)
                    return Offset(0f, restore)
                }
                return Offset.Zero
            }
        }
    }

    fun startConvergeCycle() {
        val nowNanos = System.nanoTime()
        activeStartMs = System.currentTimeMillis()
        upwardDismissPx = 0f
        val p = state.distanceFraction.coerceIn(0.85f, 2.4f)
        convergeStartProgress = p
        val signedGapDp = with(density) { (dampedTranslationPx - currentScrollOffsetProvider()).toDp().value }
        val slotDp = max(signedGapDp, 72f)
        val bloomSec = springPhysics.prepareRebound(
            signedSlotGapDp = slotDp,
            topBleedDp = topBleedDp.value,
            progress = p,
            reduceMotion = reduceMotion
        )
        requiredActiveDurationMs = max(MIN_ACTIVE_DURATION_MS, (bloomSec * 1000f).toLong() + 800L)
        phaseStartNanos = nowNanos
        frameNanos = nowNanos
        visualRefreshing = true
        wasRefreshing = true
        phase = if (reduceMotion) AntigravityPullPhase.Refreshing else AntigravityPullPhase.Converging
        if (!didFireThresholdHaptic) {
            didFireThresholdHaptic = true
            haptic.light()
        }
    }

    LaunchedEffect(state) {
        snapshotFlow { state.distanceFraction }.collect { frac ->
            if (!visualRefreshing && phase != AntigravityPullPhase.Completing) {
                if (frac >= 1f && !didFireThresholdHaptic) {
                    didFireThresholdHaptic = true
                    haptic.light()
                } else if (frac < 0.72f) {
                    didFireThresholdHaptic = false
                }
            }
        }
    }

    LaunchedEffect(isRefreshing, refreshTriggerToken) {
        if (isRefreshing) {
            sawRealRefreshing = true
            if (!wasRefreshing) {
                startConvergeCycle()
            }
        } else if (wasRefreshing) {
            if (!sawRealRefreshing) {
                delay(120L)
                if (currentIsRefreshing) return@LaunchedEffect
            }
            val elapsedMs = System.currentTimeMillis() - activeStartMs
            val waitMs = (requiredActiveDurationMs - elapsedMs).coerceAtLeast(0L)
            if (waitMs > 0L) {
                delay(waitMs)
            }
            if (currentIsRefreshing) return@LaunchedEffect

            val nowNanos = System.nanoTime()
            val currentSignedGapDp = with(density) { signedSlotGapPx.toDp().value }
            springPhysics.prepareLiftOff(signedSlotGapDp = currentSignedGapDp, topBleedDp = topBleedDp.value)
            phaseStartNanos = nowNanos
            frameNanos = nowNanos
            phase = AntigravityPullPhase.Completing

            delay(EXIT_HOLD_MS)
            if (currentIsRefreshing) return@LaunchedEffect

            visualRefreshing = false
            wasRefreshing = false
            sawRealRefreshing = false

            withFrameNanos { }
            withFrameNanos { }
            if (state.isAnimating) {
                snapshotFlow { state.isAnimating }.first { !it }
            }
            if (!currentIsRefreshing && state.distanceFraction > 0f && !state.isAnimating) {
                state.animateToHidden()
                if (state.distanceFraction != 0f) {
                    state.snapTo(0f)
                }
            }
            val elapsedExitMs = ((System.nanoTime() - phaseStartNanos).coerceAtLeast(0L)) / 1_000_000L
            val remainExitMs = ((EXIT_DURATION_SEC * 1000f).toLong() + 30L - elapsedExitMs).coerceAtLeast(0L)
            if (remainExitMs > 0L) {
                delay(remainExitMs)
            }
            if (!currentIsRefreshing && !wasRefreshing && phase == AntigravityPullPhase.Completing) {
                springPhysics.reset()
                upwardDismissPx = 0f
                phase = AntigravityPullPhase.Idle
                didFireThresholdHaptic = false
            }
        } else if (state.distanceFraction > 0f && !state.isAnimating) {
            state.snapTo(0f)
            springPhysics.reset()
            upwardDismissPx = 0f
            phase = AntigravityPullPhase.Idle
        }
    }

    val effectivePhase by remember(state) {
        derivedStateOf {
            when (phase) {
                AntigravityPullPhase.Converging,
                AntigravityPullPhase.Refreshing,
                AntigravityPullPhase.Completing -> phase
                AntigravityPullPhase.Idle,
                AntigravityPullPhase.Pulling -> {
                    if (state.distanceFraction > HIDE_FRACTION_THRESHOLD) {
                        AntigravityPullPhase.Pulling
                    } else {
                        AntigravityPullPhase.Idle
                    }
                }
            }
        }
    }

    LaunchedEffect(effectivePhase, reduceMotion) {
        if (effectivePhase == AntigravityPullPhase.Idle) {
            springPhysics.reset()
            if (dampedTranslationPx <= 0.5f) {
                upwardDismissPx = 0f
            }
            return@LaunchedEffect
        }
        if (effectivePhase == AntigravityPullPhase.Pulling) {
            upwardDismissPx = 0f
        }
        if (reduceMotion && effectivePhase == AntigravityPullPhase.Pulling) return@LaunchedEffect

        var prevNanos = 0L
        while (true) {
            val now = withFrameNanos { it }
            val dt = if (prevNanos == 0L) {
                1f / 60f
            } else {
                ((now - prevNanos) / 1_000_000_000f).coerceIn(1f / 240f, 1f / 30f)
            }
            prevNanos = now
            frameNanos = now

            when (effectivePhase) {
                AntigravityPullPhase.Pulling -> {
                    val slotDp = with(density) { max(0f, signedSlotGapPx).toDp().value }
                    val prog = state.distanceFraction.coerceIn(0f, 2.6f)
                    springPhysics.stepPull(
                        dt = dt,
                        visibleSlotDp = slotDp,
                        topBleedDp = topBleedDp.value,
                        progress = prog
                    )
                }
                AntigravityPullPhase.Converging -> {
                    val elapsedSec = ((now - phaseStartNanos).coerceAtLeast(0L)) / 1_000_000_000f
                    springPhysics.stepConverge(dt = dt, elapsedSec = elapsedSec)
                    if (elapsedSec >= springPhysics.bloomExpandDurationSec + CONVERGE_DURATION_SEC) {
                        springPhysics.resetCoils()
                        phase = AntigravityPullPhase.Refreshing
                        phaseStartNanos = now
                    }
                }
                AntigravityPullPhase.Refreshing -> {
                    val liveGapDp = with(density) { signedSlotGapPx.toDp().value }
                    if (upwardDismissPx <= 0.5f && liveGapDp >= 56f) {
                        springPhysics.settleReferenceGapDp = liveGapDp.coerceIn(64f, 92f)
                    }
                }
                AntigravityPullPhase.Completing -> {
                    if (!visualRefreshing && dampedTranslationPx <= 0.5f && upwardDismissPx > 0f) {
                        upwardDismissPx = 0f
                    }
                    val liveGapDp = with(density) { signedSlotGapPx.toDp().value }
                    springPhysics.exitMinSignedGapDp = min(springPhysics.exitMinSignedGapDp, liveGapDp)
                }
                else -> Unit
            }
        }
    }

    PullToRefreshBox(
        isRefreshing = visualRefreshing,
        onRefresh = {
            sawRealRefreshing = false
            startConvergeCycle()
            onRefresh()
        },
        modifier = modifier.clipToBounds(),
        state = state,
        indicator = {
            if (effectivePhase != AntigravityPullPhase.Idle) {
                val hideThresholdPx = -(topBleedPx + with(density) { 24.dp.toPx() })
                if (signedSlotGapPx > hideThresholdPx) {
                    val visibleSlotDp = with(density) { max(0f, signedSlotGapPx).toDp() }
                    val signedGapDp = with(density) { signedSlotGapPx.toDp().value }
                    AntigravityPullRefreshCanvas(
                        phase = effectivePhase,
                        pullFraction = state.distanceFraction,
                        signedSlotGapDp = signedGapDp,
                        springPhysics = springPhysics,
                        topBleedDp = topBleedDp,
                        frameTick = frameNanos,
                        phaseElapsedSec = ((frameNanos - phaseStartNanos).coerceAtLeast(0L)) / 1_000_000_000f,
                        isDark = isDark,
                        reduceMotion = reduceMotion,
                        modifier = Modifier
                            .align(Alignment.TopCenter)
                            .padding(top = (topBarHeight - topBleedDp).coerceAtLeast(0.dp))
                            .fillMaxWidth()
                            .height(visibleSlotDp + topBleedDp)
                    )
                }
            }
        }
    ) {
        Box(
            modifier = Modifier
                .fillMaxSize()
                .nestedScroll(activeRefreshDismissNestedScroll)
                .graphicsLayer {
                    translationY = effectiveTranslationPx
                },
            content = content
        )
    }
}

@Composable
private fun AntigravityPullRefreshCanvas(
    phase: AntigravityPullPhase,
    pullFraction: Float,
    signedSlotGapDp: Float,
    springPhysics: RainbowSpringPhysicsState,
    topBleedDp: Dp,
    frameTick: Long,
    phaseElapsedSec: Float,
    isDark: Boolean,
    reduceMotion: Boolean,
    modifier: Modifier = Modifier,
) {
    val mPath = remember { Path() }
    val echoPath = remember { Path() }
    val layerPaint = remember { Paint() }

    Canvas(
        modifier = modifier.graphicsLayer {
            compositingStrategy = CompositingStrategy.Offscreen
        }
    ) {
        @Suppress("UNUSED_EXPRESSION")
        frameTick // Observe frame invalidation for live spring physics redraws
        val w = size.width
        val h = size.height
        if (w < 10f || h < 4f) return@Canvas

        val dpPx = 1.dp.toPx()
        val topBleedPx = topBleedDp.toPx()
        val visibleSlotPx = max(0f, h - topBleedPx)
        val visibleSlotDp = visibleSlotPx / dpPx
        val bleedDp = topBleedDp.value
        val listTopLocalYDp = bleedDp + signedSlotGapDp
        val listTopLocalYPx = listTopLocalYDp * dpPx
        val settleRefDp = springPhysics.settleReferenceGapDp
        val refreshAnchorAboveListDp = (settleRefDp * 0.50f).coerceIn(22f, 46f)
        val centerX = w * 0.5f
        val baseH = BASE_M_HEIGHT_DP * dpPx
        val baseW = baseH * M_ASPECT_RATIO

        val pullCollapseAlpha = smoothstep(4f, 26f, visibleSlotDp)
        val pullCollapseFrost = 1f - smoothstep(10f, 42f, visibleSlotDp)

        fun topEdgeVisibility(centerYDp: Float): Float {
            return if (bleedDp > 10f) {
                smoothstep(2f, max(14f, bleedDp * 0.85f), centerYDp)
            } else {
                smoothstep(-BASE_M_HEIGHT_DP * 0.35f, 14f, centerYDp)
            }
        }

        if (reduceMotion) {
            val mCenterYDp = when (phase) {
                AntigravityPullPhase.Idle -> return@Canvas
                AntigravityPullPhase.Pulling -> listTopLocalYDp - min(refreshAnchorAboveListDp, max(12f, visibleSlotDp * 0.50f))
                AntigravityPullPhase.Converging,
                AntigravityPullPhase.Refreshing -> {
                    val anchor = if (signedSlotGapDp >= settleRefDp) signedSlotGapDp * 0.50f else refreshAnchorAboveListDp
                    listTopLocalYDp - anchor
                }
                AntigravityPullPhase.Completing -> {
                    val anchoredTopDp = bleedDp + min(springPhysics.exitMinSignedGapDp, signedSlotGapDp)
                    anchoredTopDp - springPhysics.exitAnchorAboveListDp
                }
            }
            if (mCenterYDp + BASE_M_HEIGHT_DP * 0.70f <= 0f) return@Canvas
            val alpha = when (phase) {
                AntigravityPullPhase.Idle -> 0f
                AntigravityPullPhase.Pulling -> smoothstep(0.15f, 0.85f, pullFraction)
                AntigravityPullPhase.Converging,
                AntigravityPullPhase.Refreshing -> 0.72f + 0.28f * sin(phaseElapsedSec * 3.0f)
                AntigravityPullPhase.Completing -> (1f - (phaseElapsedSec / EXIT_DURATION_SEC).coerceIn(0f, 1f))
            } * topEdgeVisibility(mCenterYDp)
            if (alpha > 0.01f) {
                drawBrandM(
                    mPath = mPath,
                    layerPaint = layerPaint,
                    center = Offset(centerX, mCenterYDp * dpPx),
                    width = baseW,
                    height = baseH,
                    alpha = alpha,
                    shimmerProgress = null
                )
            }
            return@Canvas
        }

        when (phase) {
            AntigravityPullPhase.Idle -> return@Canvas

            AntigravityPullPhase.Pulling -> {
                if (pullCollapseAlpha <= 0.01f) return@Canvas
                val p = pullFraction.coerceIn(0f, 2.6f)
                val reveal = smoothstep(0.05f, 0.28f, p)
                val mainScale = lerpF(0.84f, 1.0f, reveal)
                val mainCenterYDp = computePullMainCenterYDp(visibleSlotDp, bleedDp, p) + min(0f, signedSlotGapDp)
                if (mainCenterYDp + BASE_M_HEIGHT_DP * 0.70f <= 0f) return@Canvas
                val topVis = topEdgeVisibility(mainCenterYDp)
                val mainAlpha = smoothstep(0.05f, 0.22f, p) * pullCollapseAlpha * topVis
                val mainCenterY = mainCenterYDp * dpPx
                val liveSpanDp = computePullSpringSpanDp(visibleSlotDp, mainCenterYDp, bleedDp)

                val armedBoost = if (p >= 1f) 1.06f else 1f
                for (i in RAINBOW_COILS.lastIndex downTo 0) {
                    val spec = RAINBOW_COILS[i]
                    val liftDp = max(0f, liveSpanDp * spec.coilFrac + springPhysics.oscDp[i])
                    if (liftDp <= 0.8f) continue
                    val py = mainCenterY - liftDp * dpPx
                    if (py <= 2f * dpPx || py >= h - 2f * dpPx) continue

                    val revealK = smoothstep(1.5f, 10.0f + spec.coilFrac * 18.0f, liftDp)
                    if (revealK <= 0.01f) continue

                    val stretchRatio = ((liftDp - spec.coilFrac * 42f) / 95f).coerceIn(0f, 1f)
                    val scaleK = (liftDp / max(12f, spec.coilFrac * 56f)).coerceIn(0f, 1f)
                    val s = lerpF(0.98f, spec.scale, easeOutCubic(scaleK))
                    val sx = s * (1f - stretchRatio * 0.045f)
                    val sy = s * (1f + stretchRatio * 0.055f)
                    val c = if (isDark) spec.darkColor else spec.lightColor
                    val maxA = (if (isDark) spec.darkAlpha else spec.lightAlpha) * armedBoost
                    val alpha = (revealK * maxA).coerceIn(0f, 0.56f) * pullCollapseAlpha * topVis
                    drawColoredOutline(
                        path = echoPath,
                        center = Offset(centerX, py),
                        width = baseW * sx,
                        height = baseH * sy,
                        color = c.copy(alpha = alpha),
                        strokeWidthPx = spec.strokeWidthDp * dpPx
                    )
                }

                if (mainAlpha > 0.01f) {
                    val topEdgeFrost = 1f - smoothstep(bleedDp * 0.20f, bleedDp + 22f, mainCenterYDp)
                    springPhysics.lastRenderedMainYDp = mainCenterYDp
                    springPhysics.hasLastRenderedMainY = true
                    springPhysics.lastRenderedScaleX = mainScale
                    springPhysics.lastRenderedScaleY = mainScale
                    drawBrandM(
                        mPath = mPath,
                        layerPaint = layerPaint,
                        center = Offset(centerX, mainCenterY),
                        width = baseW * mainScale,
                        height = baseH * mainScale,
                        alpha = mainAlpha,
                        shimmerProgress = null,
                        frostBlur = max(pullCollapseFrost * 0.65f, topEdgeFrost * 0.85f)
                    )
                }
            }

            AntigravityPullPhase.Converging -> {
                val elapsed = phaseElapsedSec.coerceAtLeast(0f)
                val bloomDur = springPhysics.bloomExpandDurationSec
                val isBlooming = elapsed < bloomDur
                val reboundElapsed = max(0f, elapsed - bloomDur)
                val t = (reboundElapsed / CONVERGE_DURATION_SEC).coerceIn(0f, 1f)

                val lowOffsetAboveListDp = 12f + BASE_M_HEIGHT_DP * 0.5f
                val settleOffsetAboveListDp = if (signedSlotGapDp >= settleRefDp) {
                    signedSlotGapDp * 0.50f
                } else {
                    refreshAnchorAboveListDp
                }
                val startOffsetAboveListDp = max(lowOffsetAboveListDp, springPhysics.mainReleaseOffsetAboveListDp)

                val lowMainY = listTopLocalYPx - lowOffsetAboveListDp * dpPx
                val settleMainY = listTopLocalYPx - settleOffsetAboveListDp * dpPx
                val startMainY = listTopLocalYPx - startOffsetAboveListDp * dpPx
                val baseMainY = if (isBlooming) {
                    val bu = (elapsed / max(bloomDur, 0.01f)).coerceIn(0f, 1f)
                    lerpF(startMainY, lowMainY, easeOutCubic(bu))
                } else {
                    val reboundStartY = if (bloomDur > 0f) lowMainY else startMainY
                    lerpF(reboundStartY, settleMainY, easeOutCubic((t / 0.55f).coerceIn(0f, 1f)))
                }

                val impactT = if (isBlooming) 0f else ((t - 0.18f) / 0.68f).coerceIn(0f, 1f)
                val bounceWave = sin(impactT * 2.5f * PI.toFloat()) * exp(-impactT * 3.2f)
                val mainScaleX = 1f + bounceWave * 0.115f
                val mainScaleY = 1f - bounceWave * 0.095f
                val mainCenterY = baseMainY + bounceWave * 4.0f * dpPx
                val mainCenterYDp = mainCenterY / dpPx

                springPhysics.lastRenderedMainYDp = mainCenterYDp
                springPhysics.hasLastRenderedMainY = true
                springPhysics.lastRenderedScaleX = mainScaleX
                springPhysics.lastRenderedScaleY = mainScaleY

                if (mainCenterYDp + BASE_M_HEIGHT_DP * 0.85f <= 0f) return@Canvas
                val visibility = topEdgeVisibility(mainCenterYDp)
                if (visibility <= 0.01f) return@Canvas
                val topEdgeFrost = 1f - smoothstep(bleedDp * 0.18f, bleedDp + 18f, mainCenterYDp)

                val bloomVisibility = if (isBlooming) {
                    smoothstep(0f, 0.35f, (elapsed / max(bloomDur, 0.01f)).coerceIn(0f, 1f))
                } else {
                    1f
                }
                for (i in RAINBOW_COILS.lastIndex downTo 0) {
                    val spec = RAINBOW_COILS[i]
                    if (!springPhysics.active[i]) continue
                    val localRebound = max(0f, reboundElapsed - spec.reboundDelaySec)
                    val localT = (localRebound / (CONVERGE_DURATION_SEC - spec.reboundDelaySec)).coerceIn(0f, 1f)
                    if (!isBlooming && localT >= 0.96f) continue

                    val liftDp = springPhysics.liftDp[i]
                    val py = mainCenterY - liftDp * dpPx
                    if (py <= 1f * dpPx || py >= h - 1f * dpPx) continue
                    val proximity = (abs(liftDp) / max(18f, spec.coilFrac * 70f)).coerceIn(0f, 1f)
                    val s = lerpF(1f, spec.scale, proximity)
                    val bloomStretch = if (isBlooming) (liftDp / 90f).coerceIn(0f, 1f) else 0f
                    val sx = s * (1f - bloomStretch * 0.04f)
                    val sy = s * (1f + bloomStretch * 0.05f)
                    val c = if (isDark) spec.darkColor else spec.lightColor
                    val maxA = if (isDark) spec.darkAlpha else spec.lightAlpha
                    val alpha = if (isBlooming) {
                        (maxA * 1.06f * max(bloomVisibility, (liftDp / 16f).coerceIn(0f, 1f))).coerceIn(0f, 0.56f)
                    } else {
                        val boost = 1f + sin((localT / 0.55f).coerceIn(0f, 1f) * PI.toFloat()) * 0.16f
                        val fade = 1f - smoothstep(0.52f, 0.94f, localT)
                        (maxA * boost * fade).coerceIn(0f, 0.56f)
                    } * visibility
                    if (alpha <= 0.01f) continue

                    drawColoredOutline(
                        path = echoPath,
                        center = Offset(centerX, py),
                        width = baseW * sx,
                        height = baseH * sy,
                        color = c.copy(alpha = alpha),
                        strokeWidthPx = spec.strokeWidthDp * dpPx
                    )
                }

                val ringU = if (isBlooming) 0f else ((t - 0.26f) / 0.56f).coerceIn(0f, 1f)
                if (ringU > 0.01f && ringU < 0.99f) {
                    val grow = easeOutCubic(ringU)
                    val fade = sin(ringU * PI.toFloat()) * (1f - ringU * 0.30f)
                    drawBrandGradientOutline(
                        path = echoPath,
                        center = Offset(centerX, mainCenterY),
                        width = baseW * (1.03f + grow * 0.46f),
                        height = baseH * (1.03f + grow * 0.44f),
                        alpha = fade * (if (isDark) 0.64f else 0.58f) * visibility,
                        strokeWidthPx = 1.45f * dpPx
                    )
                }

                val mergeSheen = if (!isBlooming && t > 0.28f && t < 0.72f) ((t - 0.28f) / 0.44f).coerceIn(0f, 1f) else null
                drawBrandM(
                    mPath = mPath,
                    layerPaint = layerPaint,
                    center = Offset(centerX, mainCenterY),
                    width = baseW * mainScaleX,
                    height = baseH * mainScaleY,
                    alpha = visibility,
                    shimmerProgress = mergeSheen,
                    frostBlur = topEdgeFrost * 0.75f
                )
            }

            AntigravityPullPhase.Refreshing -> {
                val hoverAge = phaseElapsedSec.coerceAtLeast(0f)
                val hoverAnchorDp = if (signedSlotGapDp >= settleRefDp) {
                    signedSlotGapDp * 0.50f
                } else {
                    refreshAnchorAboveListDp
                }
                val baseCenterY = listTopLocalYPx - hoverAnchorDp * dpPx
                val idleBobDamping = smoothstep(settleRefDp - 22f, settleRefDp - 4f, signedSlotGapDp)
                val floatWave = sin(hoverAge * 3.6f) * idleBobDamping
                val breathWave = sin(hoverAge * 3.6f - 0.75f) * idleBobDamping
                val sx = 1f + breathWave * 0.026f
                val sy = 1f + breathWave * 0.028f
                val mCenterY = baseCenterY + floatWave * 2.4f * dpPx
                val mCenterYDp = mCenterY / dpPx

                springPhysics.lastRenderedMainYDp = mCenterYDp
                springPhysics.hasLastRenderedMainY = true
                springPhysics.lastRenderedScaleX = sx
                springPhysics.lastRenderedScaleY = sy

                if (mCenterYDp + BASE_M_HEIGHT_DP * 0.85f <= 0f) return@Canvas
                val visibility = topEdgeVisibility(mCenterYDp)
                if (visibility <= 0.01f) return@Canvas
                val topEdgeFrost = 1f - smoothstep(bleedDp * 0.18f, bleedDp + 18f, mCenterYDp)

                val cycle = (hoverAge % 1.35f) / 1.35f
                if (cycle < 0.72f && idleBobDamping > 0.15f) {
                    val eu = cycle / 0.72f
                    val grow = easeOutCubic(eu)
                    val fade = sin(eu * PI.toFloat()) * (1f - eu * 0.42f) * idleBobDamping
                    val nc = if (isDark) Color(0.76f, 0.84f, 0.96f) else Color(0.45f, 0.50f, 0.58f)
                    drawColoredOutline(
                        path = echoPath,
                        center = Offset(centerX, mCenterY),
                        width = baseW * (1.04f + grow * 0.38f),
                        height = baseH * (1.04f + grow * 0.36f),
                        color = nc.copy(alpha = (fade * (if (isDark) 0.26f else 0.22f) * visibility).coerceIn(0f, 1f)),
                        strokeWidthPx = 1.15f * dpPx
                    )
                }

                drawBrandM(
                    mPath = mPath,
                    layerPaint = layerPaint,
                    center = Offset(centerX, mCenterY),
                    width = baseW * sx,
                    height = baseH * sy,
                    alpha = visibility,
                    shimmerProgress = null,
                    frostBlur = topEdgeFrost * 0.75f
                )
            }

            AntigravityPullPhase.Completing -> {
                // Stage 4: Anti-Gravity Weightless Upward Float & Slow Frosted Dissolve,
                // constrained above the real moving list top so a rapid upward scroll always
                // carries M upward off-screen instead of hovering over scrolled cards.
                val elapsed = phaseElapsedSec.coerceAtLeast(0f)
                val t = (elapsed / EXIT_DURATION_SEC).coerceIn(0f, 1f)

                val lift = 0.35f * (t * t) + 0.65f * smoothstep(0f, 1f, t)
                val naturalYDp = springPhysics.exitStartLocalYDp - lift * springPhysics.exitLiftDistanceDp
                val anchoredListTopYDp = bleedDp + min(springPhysics.exitMinSignedGapDp, signedSlotGapDp)
                val maxYAnchoredToListDp = anchoredListTopYDp - springPhysics.exitAnchorAboveListDp
                val mCenterYDp = min(naturalYDp, maxYAnchoredToListDp)
                if (mCenterYDp + BASE_M_HEIGHT_DP * 0.85f <= 0f) return@Canvas
                val mCenterY = mCenterYDp * dpPx

                val launchBreath = sin((t / 0.36f).coerceIn(0f, 1f) * PI.toFloat()) * 0.032f
                val sx = lerpF(springPhysics.exitStartScaleX, 0.86f, lift) + launchBreath
                val sy = lerpF(springPhysics.exitStartScaleY, 0.88f, lift) + launchBreath

                val shimmerU = (t / 0.42f).coerceIn(0f, 1f)
                val fadeU = smoothstep(0.18f, 0.96f, t)
                val topVis = topEdgeVisibility(mCenterYDp)
                val mAlpha = (1f - fadeU).let { it * sqrt(max(0f, it)) } * topVis
                val topEdgeFrost = 1f - smoothstep(bleedDp * 0.15f, bleedDp * 0.95f, mCenterYDp)
                val frostAmount = max(topEdgeFrost, smoothstep(0.24f, 0.92f, t)) * 0.85f

                val eu = ((t - 0.04f) / 0.56f).coerceIn(0f, 1f)
                if (eu > 0f && eu < 1f && topVis > 0.01f) {
                    val grow = easeOutCubic(eu)
                    val fade = sin(eu * PI.toFloat()) * (1f - eu * 0.38f) * topVis
                    val nc = if (isDark) Color(0.76f, 0.84f, 0.96f) else Color(0.45f, 0.50f, 0.58f)
                    drawColoredOutline(
                        path = echoPath,
                        center = Offset(centerX, mCenterY),
                        width = baseW * (1.04f + grow * 0.42f),
                        height = baseH * (1.04f + grow * 0.40f),
                        color = nc.copy(alpha = (fade * (if (isDark) 0.36f else 0.30f)).coerceIn(0f, 1f)),
                        strokeWidthPx = 1.25f * dpPx
                    )
                }

                if (mAlpha > 0.008f) {
                    drawBrandM(
                        mPath = mPath,
                        layerPaint = layerPaint,
                        center = Offset(centerX, mCenterY),
                        width = baseW * sx,
                        height = baseH * sy,
                        alpha = mAlpha,
                        shimmerProgress = if (shimmerU > 0.01f && shimmerU < 0.99f) shimmerU else null,
                        frostBlur = frostAmount
                    )
                }
            }
        }

        // Fixed physical top frosted-glass dissolve corridor so the mist line never shifts while collapsing.
        val topFadePx = min(topBleedPx * 0.72f, 30f * dpPx)
        val topEnd = min(0.85f, topFadePx / h)
        val botFeather = min(8f * dpPx, max(0f, h - topFadePx - 2f * dpPx))
        val botStart = max(topEnd + 0.02f, 1f - botFeather / h)
        val botMid = botStart + (1f - botStart) * 0.52f
        val featherMask = Brush.verticalGradient(
            colorStops = arrayOf(
                0.00f to Color.Black.copy(alpha = 0.00f),
                (topEnd * 0.28f) to Color.Black.copy(alpha = 0.08f),
                (topEnd * 0.56f) to Color.Black.copy(alpha = 0.38f),
                (topEnd * 0.81f) to Color.Black.copy(alpha = 0.82f),
                topEnd to Color.Black.copy(alpha = 1.00f),
                botStart to Color.Black.copy(alpha = 1.00f),
                botMid to Color.Black.copy(alpha = 0.48f),
                1.00f to Color.Black.copy(alpha = 0.00f),
            ),
            startY = 0f,
            endY = h
        )
        drawRect(
            brush = featherMask,
            topLeft = Offset.Zero,
            size = Size(w, h),
            blendMode = BlendMode.DstIn
        )
    }
}

private fun DrawScope.drawColoredOutline(
    path: Path,
    center: Offset,
    width: Float,
    height: Float,
    color: Color,
    strokeWidthPx: Float,
) {
    if (width <= 2f || height <= 2f || color.alpha <= 0.008f) return
    val left = center.x - width * 0.5f
    val top = center.y - height * 0.5f
    buildMultigravityMPath(path, left, top, width, height)
    drawPath(
        path = path,
        color = color,
        style = Stroke(width = strokeWidthPx, cap = StrokeCap.Round, join = StrokeJoin.Round)
    )
}

private fun DrawScope.drawBrandGradientOutline(
    path: Path,
    center: Offset,
    width: Float,
    height: Float,
    alpha: Float,
    strokeWidthPx: Float,
) {
    if (width <= 2f || height <= 2f || alpha <= 0.008f) return
    val left = center.x - width * 0.5f
    val top = center.y - height * 0.5f
    buildMultigravityMPath(path, left, top, width, height)
    val brush = Brush.linearGradient(
        colorStops = arrayOf(
            0.00f to Color(0xFF00D390),
            0.28f to Color(0xFF2EA6FB),
            0.52f to Color(0xFFF8CC46),
            0.76f to Color(0xFFFB925B),
            1.00f to Color(0xFF788CF0),
        ),
        start = Offset(left, top),
        end = Offset(left + width, top + height)
    )
    drawPath(
        path = path,
        brush = brush,
        alpha = alpha.coerceIn(0f, 1f),
        style = Stroke(width = strokeWidthPx, cap = StrokeCap.Round, join = StrokeJoin.Round)
    )
}

private fun DrawScope.drawBrandM(
    mPath: Path,
    layerPaint: Paint,
    center: Offset,
    width: Float,
    height: Float,
    alpha: Float,
    shimmerProgress: Float?,
    frostBlur: Float = 0f,
) {
    if (width <= 2f || height <= 2f) return
    val left = center.x - width * 0.5f
    val top = center.y - height * 0.5f

    if (frostBlur > 0.03f) {
        val f = frostBlur.coerceIn(0f, 1f)
        val haloRadius = max(width, height) * (0.72f + f * 0.36f)
        val haloBrush = Brush.radialGradient(
            colorStops = arrayOf(
                0.00f to Color(0xFF6B9EF2).copy(alpha = (alpha * f * 0.24f).coerceIn(0f, 1f)),
                0.55f to Color(0xFF6B9EF2).copy(alpha = (alpha * f * 0.10f).coerceIn(0f, 1f)),
                1.00f to Color.Transparent,
            ),
            center = center,
            radius = haloRadius
        )
        drawCircle(brush = haloBrush, radius = haloRadius, center = center)
    }

    buildMultigravityMPath(mPath, left, top, width, height)

    val topBrush = Brush.linearGradient(
        colorStops = arrayOf(
            0.00f to Color(0xFF00D390),
            0.26f to Color(0xFF90D874),
            0.50f to Color(0xFFF8CC46),
            0.72f to Color(0xFFFB925B),
            1.00f to Color(0xFFE34365),
        ),
        start = Offset(left, top + height * 0.20f),
        end = Offset(left + width, top + height * 0.25f)
    )

    val botBrush = Brush.linearGradient(
        colorStops = arrayOf(
            0.00f to Color(0x002EA6FB),
            0.48f to Color(0xBD2EA6FB),
            0.80f to Color(0xE65B87E8),
            1.00f to Color(0xF0788CF0),
        ),
        start = Offset(left + width * 0.50f, top + height * 0.38f),
        end = Offset(left + width * 0.56f, top + height * 1.02f)
    )

    val leftBlueCenter = Offset(left + width * 0.32f, top + height * 0.94f)
    val leftBlueBrush = Brush.radialGradient(
        colorStops = arrayOf(
            0.00f to Color(0xF52FA6FC),
            0.55f to Color(0x7A28A3F6),
            1.00f to Color(0x0028A3F6),
        ),
        center = leftBlueCenter,
        radius = width * 0.46f
    )

    val bounds = Rect(left - 4f, top - 4f, left + width + 4f, top + height + 4f)
    drawIntoCanvas { canvas ->
        layerPaint.alpha = alpha.coerceIn(0f, 1f)
        canvas.saveLayer(bounds, layerPaint)
        clipPath(mPath) {
            drawRect(brush = topBrush, topLeft = Offset(left, top), size = Size(width, height))
            drawRect(brush = botBrush, topLeft = Offset(left, top), size = Size(width, height))
            drawRect(brush = leftBlueBrush, topLeft = Offset(left, top), size = Size(width, height))
            if (shimmerProgress != null) {
                val sweepX = lerpF(left - width * 0.45f, left + width * 1.45f, shimmerProgress)
                val bandW = width * 0.34f
                val sheenAlpha = (sin(shimmerProgress * PI.toFloat()) * 0.74f).coerceIn(0f, 1f)
                val shimmerBrush = Brush.linearGradient(
                    colorStops = arrayOf(
                        0.00f to Color.White.copy(alpha = 0f),
                        0.50f to Color.White.copy(alpha = sheenAlpha),
                        1.00f to Color.White.copy(alpha = 0f)
                    ),
                    start = Offset(sweepX - bandW, top - height * 0.2f),
                    end = Offset(sweepX + bandW, top + height * 1.2f)
                )
                drawRect(
                    brush = shimmerBrush,
                    topLeft = Offset(left, top),
                    size = Size(width, height),
                    blendMode = BlendMode.Screen
                )
            }
        }
        canvas.restore()
    }
}

/** 42 cubic Bezier segments normalized to [0, 1] x [0, 1] directly from `web/icons/icon.svg`. */
private val MULTIGRAVITY_M_CUBICS: FloatArray = floatArrayOf(
    0.49923f, 0.39655f, 0.49751f, 0.39705f, 0.49581f, 0.39571f,
    0.48780f, 0.38938f, 0.48283f, 0.37304f, 0.47868f, 0.36090f,
    0.46852f, 0.33127f, 0.46174f, 0.29831f, 0.45470f, 0.26645f,
    0.43859f, 0.19352f, 0.41953f, 0.09783f, 0.38326f, 0.04503f,
    0.37453f, 0.03231f, 0.36436f, 0.02240f, 0.35365f, 0.01481f,
    0.34880f, 0.01137f, 0.34392f, 0.00767f, 0.33877f, 0.00564f,
    0.32842f, 0.00159f, 0.31815f, 0.00063f, 0.30753f, 0.00128f,
    0.29467f, 0.00208f, 0.28210f, 0.00749f, 0.27026f, 0.01563f,
    0.22912f, 0.04393f, 0.20510f, 0.11936f, 0.18864f, 0.18296f,
    0.18115f, 0.21194f, 0.17518f, 0.24132f, 0.16936f, 0.27129f,
    0.14594f, 0.39195f, 0.13175f, 0.51676f, 0.10825f, 0.63737f,
    0.09553f, 0.70261f, 0.08076f, 0.76867f, 0.05820f, 0.82676f,
    0.05067f, 0.84614f, 0.04238f, 0.86479f, 0.03331f, 0.88233f,
    0.02651f, 0.89544f, 0.01898f, 0.90760f, 0.01296f, 0.92177f,
    0.00318f, 0.94476f, 0.00000f, 0.97642f, 0.01850f, 0.99034f,
    0.03132f, 1.00000f, 0.04539f, 0.99552f, 0.05810f, 0.98800f,
    0.08239f, 0.97365f, 0.10319f, 0.94575f, 0.12110f, 0.91588f,
    0.16721f, 0.83903f, 0.19313f, 0.74214f, 0.22531f, 0.64993f,
    0.24082f, 0.60551f, 0.26472f, 0.54127f, 0.29543f, 0.52292f,
    0.33530f, 0.49914f, 0.35896f, 0.56866f, 0.37235f, 0.61743f,
    0.39405f, 0.69656f, 0.40652f, 0.78180f, 0.43412f, 0.85653f,
    0.44842f, 0.89523f, 0.47052f, 0.93110f, 0.49972f, 0.93233f,
    0.52753f, 0.93351f, 0.54852f, 0.89959f, 0.56308f, 0.86465f,
    0.58522f, 0.81150f, 0.59736f, 0.74894f, 0.61071f, 0.68897f,
    0.61567f, 0.66667f, 0.62112f, 0.64454f, 0.62665f, 0.62260f,
    0.63705f, 0.58118f, 0.65748f, 0.51667f, 0.68952f, 0.51761f,
    0.72244f, 0.51859f, 0.74768f, 0.57448f, 0.76353f, 0.61621f,
    0.80205f, 0.71760f, 0.82905f, 0.83114f, 0.88108f, 0.91733f,
    0.89981f, 0.94834f, 0.92169f, 0.97617f, 0.94723f, 0.98995f,
    0.95994f, 0.99681f, 0.97596f, 0.99882f, 0.98715f, 0.98466f,
    1.00000f, 0.96838f, 0.99491f, 0.94128f, 0.98716f, 0.92266f,
    0.97833f, 0.90142f, 0.96664f, 0.88400f, 0.95727f, 0.86341f,
    0.94048f, 0.82650f, 0.92700f, 0.78666f, 0.91583f, 0.74446f,
    0.86949f, 0.56950f, 0.85854f, 0.37520f, 0.81585f, 0.20018f,
    0.79636f, 0.12027f, 0.77000f, 0.03001f, 0.71452f, 0.00614f,
    0.70368f, 0.00147f, 0.69273f, 0.00000f, 0.68154f, 0.00085f,
    0.66939f, 0.00177f, 0.65794f, 0.00657f, 0.64679f, 0.01453f,
    0.63979f, 0.01953f, 0.63276f, 0.02515f, 0.62656f, 0.03253f,
    0.58429f, 0.08279f, 0.56244f, 0.18994f, 0.54559f, 0.26783f,
    0.53890f, 0.29872f, 0.53162f, 0.33558f, 0.52112f, 0.36342f,
    0.51705f, 0.37422f, 0.51272f, 0.38871f, 0.50569f, 0.39512f,
    0.50413f, 0.39655f, 0.50243f, 0.39640f, 0.50089f, 0.39744f,
)

private fun buildMultigravityMPath(
    path: Path,
    left: Float,
    top: Float,
    width: Float,
    height: Float,
) {
    path.reset()
    path.moveTo(left + 0.50089f * width, top + 0.39744f * height)
    var i = 0
    while (i < MULTIGRAVITY_M_CUBICS.size) {
        path.cubicTo(
            left + MULTIGRAVITY_M_CUBICS[i] * width,
            top + MULTIGRAVITY_M_CUBICS[i + 1] * height,
            left + MULTIGRAVITY_M_CUBICS[i + 2] * width,
            top + MULTIGRAVITY_M_CUBICS[i + 3] * height,
            left + MULTIGRAVITY_M_CUBICS[i + 4] * width,
            top + MULTIGRAVITY_M_CUBICS[i + 5] * height,
        )
        i += 6
    }
    path.close()
}

private fun lerpF(a: Float, b: Float, t: Float): Float = a + (b - a) * t

private fun smoothstep(edge0: Float, edge1: Float, x: Float): Float {
    val t = ((x - edge0) / (edge1 - edge0)).coerceIn(0f, 1f)
    return t * t * (3f - 2f * t)
}

private fun easeOutCubic(t: Float): Float {
    val u = 1f - t
    return 1f - u * u * u
}
