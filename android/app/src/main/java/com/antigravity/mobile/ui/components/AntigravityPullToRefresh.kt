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
import androidx.compose.ui.graphics.Paint
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.clipPath
import androidx.compose.ui.graphics.drawscope.drawIntoCanvas
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.antigravity.mobile.ui.util.rememberHaptic
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.first
import kotlin.math.PI
import kotlin.math.abs
import kotlin.math.cos
import kotlin.math.exp
import kotlin.math.max
import kotlin.math.min
import kotlin.math.sin

private const val M_ASPECT_RATIO = 1.6370f
private const val CONVERGE_DURATION_SEC = 0.48f
private const val MIN_ACTIVE_DURATION_MS = 780L
private const val EXIT_DURATION_SEC = 0.36f
private const val EXIT_HOLD_MS = 295L
private const val HIDE_FRACTION_THRESHOLD = 0.015f

private enum class AntigravityPullPhase {
    Idle,
    Pulling,
    Converging,
    Refreshing,
    Completing,
}

private sealed interface HorizonWaveMode {
    data object Flat : HorizonWaveMode
    data class PullBump(val heightPx: Float) : HorizonWaveMode
    data class Ripple(val ageSec: Float, val amplitudePx: Float) : HorizonWaveMode
}

private data class RainbowPhantomSpec(
    val emergeStart: Float,
    val emergeEnd: Float,
    val maxLiftDp: Float,
    val scale: Float,
    val strokeWidthDp: Float,
    val convergeDelay: Float,
    val lightColor: Color,
    val darkColor: Color,
    val lightAlpha: Float,
    val darkAlpha: Float,
)

/**
 * 7 feather-light translucent rainbow wireframe layers stacked upward from the main M
 * (Red -> Orange -> Yellow -> Green -> Cyan -> Blue -> Indigo-Violet; Red closest, zero magenta).
 */
private val RAINBOW_PHANTOMS: List<RainbowPhantomSpec> = listOf(
    // 1 (closest): Coral Red
    RainbowPhantomSpec(
        emergeStart = 0.14f, emergeEnd = 0.48f, maxLiftDp = 7.5f, scale = 0.97f, strokeWidthDp = 0.95f,
        convergeDelay = 0.144f,
        lightColor = Color(0xFFE6484F), darkColor = Color(0xFFFF636B),
        lightAlpha = 0.48f, darkAlpha = 0.54f
    ),
    // 2: Warm Orange
    RainbowPhantomSpec(
        emergeStart = 0.22f, emergeEnd = 0.58f, maxLiftDp = 14.5f, scale = 0.93f, strokeWidthDp = 0.90f,
        convergeDelay = 0.120f,
        lightColor = Color(0xFFEA7622), darkColor = Color(0xFFFF9642),
        lightAlpha = 0.42f, darkAlpha = 0.48f
    ),
    // 3: Solar Gold Yellow
    RainbowPhantomSpec(
        emergeStart = 0.30f, emergeEnd = 0.68f, maxLiftDp = 21.5f, scale = 0.89f, strokeWidthDp = 0.85f,
        convergeDelay = 0.096f,
        lightColor = Color(0xFFD99E08), darkColor = Color(0xFFFBD34D),
        lightAlpha = 0.37f, darkAlpha = 0.42f
    ),
    // 4: Emerald Green
    RainbowPhantomSpec(
        emergeStart = 0.38f, emergeEnd = 0.78f, maxLiftDp = 28.5f, scale = 0.85f, strokeWidthDp = 0.80f,
        convergeDelay = 0.072f,
        lightColor = Color(0xFF12A86C), darkColor = Color(0xFF2AE096),
        lightAlpha = 0.32f, darkAlpha = 0.36f
    ),
    // 5: Teal Cyan
    RainbowPhantomSpec(
        emergeStart = 0.46f, emergeEnd = 0.88f, maxLiftDp = 35.0f, scale = 0.81f, strokeWidthDp = 0.75f,
        convergeDelay = 0.048f,
        lightColor = Color(0xFF089EB8), darkColor = Color(0xFF24D4EE),
        lightAlpha = 0.26f, darkAlpha = 0.30f
    ),
    // 6: Sky Blue
    RainbowPhantomSpec(
        emergeStart = 0.54f, emergeEnd = 0.98f, maxLiftDp = 41.5f, scale = 0.77f, strokeWidthDp = 0.70f,
        convergeDelay = 0.024f,
        lightColor = Color(0xFF257BE8), darkColor = Color(0xFF4CA3FF),
        lightAlpha = 0.20f, darkAlpha = 0.24f
    ),
    // 7 (topmost): Indigo-Violet (restrained cool indigo, zero magenta; dives first on rebound)
    RainbowPhantomSpec(
        emergeStart = 0.62f, emergeEnd = 1.08f, maxLiftDp = 47.5f, scale = 0.73f, strokeWidthDp = 0.65f,
        convergeDelay = 0.000f,
        lightColor = Color(0xFF5B5CE6), darkColor = Color(0xFF8183FA),
        lightAlpha = 0.15f, darkAlpha = 0.18f
    ),
)

/**
 * Custom "Multigravity Rainbow Phantom Convergence" pull-to-refresh container for the home list.
 *
 * Pushes list content downward smoothly via GPU [graphicsLayer] translation (zero relayout) and
 * renders the four-stage choreography synced with iOS and Web PWA:
 * 1. Pulling: Elastic horizon crest + steady brand gradient double-arch "M" + 4 rising rainbow
 *    wireframe phantoms (Sky Blue -> Emerald -> Amber-Gold -> Coral Red) symbolizing multi-device nodes.
 * 2. Converging: Horizon rebounds with a damped cosine ripple while all 4 rainbow phantoms cascade
 *    downward and fuse back into the main M with a brief pop, sheen, and single brand contour ring.
 * 3. Refreshing: Unified M hovers weightlessly above a calm flowing wave.
 * 4. Completing (Plan B): Diagonal specular sheen sweeps across the M + single delicate echo contour,
 *    then the M lifts weightlessly upward and fades out as the horizon flattens.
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
    revealHeight: Dp = 84.dp,
    content: @Composable BoxScope.() -> Unit,
) {
    val context = LocalContext.current
    val density = LocalDensity.current
    val haptic = rememberHaptic()
    val currentIsRefreshing by rememberUpdatedState(isRefreshing)

    val reduceMotion = remember(context) {
        runCatching {
            Settings.Global.getFloat(
                context.contentResolver,
                Settings.Global.ANIMATOR_DURATION_SCALE,
                1f
            ) == 0f
        }.getOrDefault(false)
    }

    var visualRefreshing by remember { mutableStateOf(isRefreshing) }
    var phase by remember { mutableStateOf(if (isRefreshing) AntigravityPullPhase.Refreshing else AntigravityPullPhase.Idle) }
    var phaseStartNanos by remember { mutableLongStateOf(0L) }
    var convergeOriginNanos by remember { mutableLongStateOf(0L) }
    var frameNanos by remember { mutableLongStateOf(0L) }
    var convergeStartProgress by remember { mutableFloatStateOf(1f) }
    var wasRefreshing by remember { mutableStateOf(isRefreshing) }
    var sawRealRefreshing by remember { mutableStateOf(isRefreshing) }
    var activeStartMs by remember { mutableLongStateOf(0L) }
    var didFireThresholdHaptic by remember { mutableStateOf(false) }

    fun startConvergeCycle() {
        val nowNanos = System.nanoTime()
        activeStartMs = System.currentTimeMillis()
        convergeStartProgress = state.distanceFraction.coerceIn(0.85f, 1.45f)
        convergeOriginNanos = nowNanos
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
            val waitMs = (MIN_ACTIVE_DURATION_MS - elapsedMs).coerceAtLeast(0L)
            if (waitMs > 0L) {
                delay(waitMs)
            }
            if (currentIsRefreshing) return@LaunchedEffect

            val nowNanos = System.nanoTime()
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
            delay(80L)
            if (!currentIsRefreshing) {
                phase = AntigravityPullPhase.Idle
                didFireThresholdHaptic = false
            }
        } else if (state.distanceFraction > 0f && !state.isAnimating) {
            state.snapTo(0f)
            phase = AntigravityPullPhase.Idle
        }
    }

    val needsFrameLoop = phase == AntigravityPullPhase.Converging ||
        phase == AntigravityPullPhase.Refreshing ||
        phase == AntigravityPullPhase.Completing

    LaunchedEffect(needsFrameLoop, phase) {
        if (!needsFrameLoop) return@LaunchedEffect
        while (true) {
            val now = withFrameNanos { it }
            frameNanos = now
            if (phase == AntigravityPullPhase.Converging) {
                val elapsedSec = ((now - phaseStartNanos).coerceAtLeast(0L)) / 1_000_000_000f
                if (elapsedSec >= CONVERGE_DURATION_SEC) {
                    phase = AntigravityPullPhase.Refreshing
                    phaseStartNanos = now
                }
            }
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
                    1f + (1f - exp(-(raw - 1f) * 1.45f)) * 0.45f
                }
                revealPx * damped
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
                val holdPx = with(density) { 74.dp.toPx() }
                val indicatorHeightDp = with(density) {
                    max(dampedTranslationPx, if (effectivePhase != AntigravityPullPhase.Pulling) holdPx else 0f).toDp()
                }
                if (indicatorHeightDp > 2.dp) {
                    AntigravityPullRefreshCanvas(
                        phase = effectivePhase,
                        pullFraction = state.distanceFraction,
                        convergeStartProgress = convergeStartProgress,
                        phaseElapsedSec = ((frameNanos - phaseStartNanos).coerceAtLeast(0L)) / 1_000_000_000f,
                        totalRippleAgeSec = ((frameNanos - convergeOriginNanos).coerceAtLeast(0L)) / 1_000_000_000f,
                        isDark = isDark,
                        reduceMotion = reduceMotion,
                        modifier = Modifier
                            .align(Alignment.TopCenter)
                            .padding(top = topBarHeight)
                            .fillMaxWidth()
                            .height(indicatorHeightDp)
                    )
                }
            }
        }
    ) {
        Box(
            modifier = Modifier
                .fillMaxSize()
                .graphicsLayer {
                    translationY = dampedTranslationPx
                },
            content = content
        )
    }
}

@Composable
private fun AntigravityPullRefreshCanvas(
    phase: AntigravityPullPhase,
    pullFraction: Float,
    convergeStartProgress: Float,
    phaseElapsedSec: Float,
    totalRippleAgeSec: Float,
    isDark: Boolean,
    reduceMotion: Boolean,
    modifier: Modifier = Modifier,
) {
    val wavePath = remember { Path() }
    val mPath = remember { Path() }
    val echoPath = remember { Path() }
    val layerPaint = remember { Paint() }

    Canvas(modifier = modifier) {
        val w = size.width
        val h = size.height
        if (w < 10f || h < 4f) return@Canvas

        val centerX = w * 0.5f
        val horizonY = h - 6.dp.toPx()
        val baseH = 21.5.dp.toPx()
        val baseW = baseH * M_ASPECT_RATIO

        if (reduceMotion) {
            val alpha = when (phase) {
                AntigravityPullPhase.Idle -> 0f
                AntigravityPullPhase.Pulling -> smoothstep(0.15f, 0.85f, pullFraction)
                AntigravityPullPhase.Converging,
                AntigravityPullPhase.Refreshing -> 0.72f + 0.28f * sin(phaseElapsedSec * 3.0f)
                AntigravityPullPhase.Completing -> (1f - (phaseElapsedSec / EXIT_DURATION_SEC).coerceIn(0f, 1f))
            }
            if (alpha > 0.01f) {
                drawBrandM(
                    mPath = mPath,
                    layerPaint = layerPaint,
                    center = Offset(centerX, h * 0.50f),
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
                val p = pullFraction.coerceIn(0f, 1.55f)
                val waveAlpha = (p * 1.45f).coerceIn(0f, 1f) * (if (isDark) 0.32f else 0.36f)
                val bumpH = smoothstep(0.06f, 1.0f, p) * min(11.5.dp.toPx(), h * 0.18f)

                if (waveAlpha > 0.005f) {
                    drawHorizonWave(
                        path = wavePath, width = w, centerX = centerX, horizonY = horizonY,
                        mode = HorizonWaveMode.PullBump(bumpH), alpha = waveAlpha, isDark = isDark
                    )
                }

                val reveal = smoothstep(0.08f, 0.38f, p)
                val mainScale = lerpF(0.84f, 1.0f, reveal)
                val mainAlpha = smoothstep(0.08f, 0.30f, p)
                val crestY = horizonY - bumpH
                val rawMainY = crestY - (baseH * mainScale) * 0.56f - 2.dp.toPx()
                val mainCenterY = max((baseH * mainScale) * 0.5f + 3.dp.toPx(), rawMainY)

                val availableHeadroom = max(0f, mainCenterY - 7.dp.toPx())
                val liftScale = min(1f, availableHeadroom / 48.dp.toPx())
                for (i in RAINBOW_PHANTOMS.lastIndex downTo 0) {
                    val spec = RAINBOW_PHANTOMS[i]
                    val k = smoothstep(spec.emergeStart, spec.emergeEnd, p)
                    if (k <= 0.01f) continue
                    val lift = spec.maxLiftDp.dp.toPx() * liftScale * easeOutCubic(k)
                    val py = mainCenterY - lift
                    if (py <= 5.dp.toPx()) continue
                    val s = lerpF(0.98f, spec.scale, easeOutCubic(k))
                    val c = if (isDark) spec.darkColor else spec.lightColor
                    val maxA = if (isDark) spec.darkAlpha else spec.lightAlpha
                    drawColoredOutline(
                        path = echoPath,
                        center = Offset(centerX, py),
                        width = baseW * s,
                        height = baseH * s,
                        color = c.copy(alpha = (k * maxA).coerceIn(0f, 1f)),
                        strokeWidthPx = spec.strokeWidthDp.dp.toPx()
                    )
                }

                if (mainAlpha > 0.01f) {
                    drawBrandM(
                        mPath = mPath,
                        layerPaint = layerPaint,
                        center = Offset(centerX, mainCenterY),
                        width = baseW * mainScale,
                        height = baseH * mainScale,
                        alpha = mainAlpha,
                        shimmerProgress = null
                    )
                }
            }

            AntigravityPullPhase.Converging -> {
                val elapsed = phaseElapsedSec.coerceAtLeast(0f)
                val t = (elapsed / CONVERGE_DURATION_SEC).coerceIn(0f, 1f)

                val waveAlpha = if (isDark) 0.32f else 0.36f
                drawHorizonWave(
                    path = wavePath, width = w, centerX = centerX, horizonY = horizonY,
                    mode = HorizonWaveMode.Ripple(elapsed, 4.6.dp.toPx() * exp(-elapsed * 2.0f)),
                    alpha = waveAlpha, isDark = isDark
                )

                val startMainY = horizonY - 22.dp.toPx()
                val settleMainY = horizonY * 0.50f
                val baseMainY = lerpF(startMainY, settleMainY, easeOutCubic((t / 0.72f).coerceIn(0f, 1f)))

                val mergeImpulse = ((t - 0.50f) / 0.42f).coerceIn(0f, 1f)
                val popWave = sin(mergeImpulse * PI.toFloat()) * exp(-mergeImpulse * 1.1f)
                val mainScale = 1f + popWave * 0.095f
                val mainCenterY = baseMainY + popWave * 1.8.dp.toPx()

                val availableHeadroom = max(14.dp.toPx(), mainCenterY - 6.dp.toPx())
                val liftScale = min(1f, availableHeadroom / 48.dp.toPx())
                for (i in RAINBOW_PHANTOMS.lastIndex downTo 0) {
                    val spec = RAINBOW_PHANTOMS[i]
                    val startK = smoothstep(spec.emergeStart, spec.emergeEnd, convergeStartProgress)
                    if (startK <= 0.01f) continue
                    val localT = ((t - spec.convergeDelay) / 0.50f).coerceIn(0f, 1f)
                    if (localT >= 0.99f) continue
                    val dive = localT * localT * localT
                    val remaining = (1f - dive) * startK
                    val py = mainCenterY - spec.maxLiftDp.dp.toPx() * liftScale * remaining
                    val s = lerpF(spec.scale, 1.0f, dive)
                    val c = if (isDark) spec.darkColor else spec.lightColor
                    val maxA = if (isDark) spec.darkAlpha else spec.lightAlpha
                    val boost = 1f + sin(localT * PI.toFloat()) * 0.22f
                    val fade = 1f - smoothstep(0.74f, 1.0f, localT)
                    drawColoredOutline(
                        path = echoPath,
                        center = Offset(centerX, py),
                        width = baseW * s,
                        height = baseH * s,
                        color = c.copy(alpha = (maxA * startK * boost * fade).coerceIn(0f, 0.72f)),
                        strokeWidthPx = spec.strokeWidthDp.dp.toPx()
                    )
                }

                val ringU = ((t - 0.50f) / 0.48f).coerceIn(0f, 1f)
                if (ringU > 0.01f && ringU < 0.99f) {
                    val grow = easeOutCubic(ringU)
                    val fade = sin(ringU * PI.toFloat()) * (1f - ringU * 0.30f)
                    drawBrandGradientOutline(
                        path = echoPath,
                        center = Offset(centerX, mainCenterY),
                        width = baseW * (1.03f + grow * 0.44f),
                        height = baseH * (1.03f + grow * 0.42f),
                        alpha = fade * (if (isDark) 0.64f else 0.56f),
                        strokeWidthPx = 1.45.dp.toPx()
                    )
                }

                val mergeSheen = if (t > 0.52f && t < 0.92f) ((t - 0.52f) / 0.40f).coerceIn(0f, 1f) else null
                drawBrandM(
                    mPath = mPath,
                    layerPaint = layerPaint,
                    center = Offset(centerX, mainCenterY),
                    width = baseW * mainScale,
                    height = baseH * mainScale,
                    alpha = 1f,
                    shimmerProgress = mergeSheen
                )
            }

            AntigravityPullPhase.Refreshing -> {
                val hoverAge = phaseElapsedSec.coerceAtLeast(0f)
                val baseCenterY = horizonY * 0.50f
                val floatWave = sin(hoverAge * 3.6f)
                val breathWave = sin(hoverAge * 3.6f - 0.75f)
                val sx = 1f + breathWave * 0.025f
                val sy = 1f + breathWave * 0.028f
                val mCenterY = baseCenterY + floatWave * 2.2.dp.toPx()

                val waveAlpha = if (isDark) 0.28f else 0.31f
                val residualAmp = (2.0f + 1.8f * exp(-hoverAge * 1.6f)).dp.toPx()
                drawHorizonWave(
                    path = wavePath, width = w, centerX = centerX, horizonY = horizonY,
                    mode = HorizonWaveMode.Ripple(totalRippleAgeSec, residualAmp),
                    alpha = waveAlpha, isDark = isDark
                )

                val cycle = (hoverAge % 1.35f) / 1.35f
                if (cycle < 0.72f) {
                    val eu = cycle / 0.72f
                    val grow = easeOutCubic(eu)
                    val fade = sin(eu * PI.toFloat()) * (1f - eu * 0.42f)
                    val nc = if (isDark) Color(0.76f, 0.84f, 0.96f) else Color(0.45f, 0.50f, 0.58f)
                    drawColoredOutline(
                        path = echoPath,
                        center = Offset(centerX, mCenterY),
                        width = baseW * (1.04f + grow * 0.38f),
                        height = baseH * (1.04f + grow * 0.36f),
                        color = nc.copy(alpha = (fade * (if (isDark) 0.26f else 0.22f)).coerceIn(0f, 1f)),
                        strokeWidthPx = 1.15.dp.toPx()
                    )
                }

                drawBrandM(
                    mPath = mPath,
                    layerPaint = layerPaint,
                    center = Offset(centerX, mCenterY),
                    width = baseW * sx,
                    height = baseH * sy,
                    alpha = 1f,
                    shimmerProgress = null
                )
            }

            AntigravityPullPhase.Completing -> {
                // Stage 4: Plan B — Prism Shimmer + Weightless Lift-Off
                val elapsed = phaseElapsedSec.coerceAtLeast(0f)
                val t = (elapsed / EXIT_DURATION_SEC).coerceIn(0f, 1f)
                val baseCenterY = horizonY * 0.50f

                val shimmerU = (t / 0.54f).coerceIn(0f, 1f)
                val pop = sin((t / 0.50f).coerceIn(0f, 1f) * PI.toFloat())
                val lift = ((t - 0.34f) / 0.66f).coerceIn(0f, 1f).let { it * it }

                val sx = 1f + pop * 0.075f - lift * 0.14f
                val sy = 1f + pop * 0.075f - lift * 0.10f
                val mCenterY = baseCenterY - pop * 2.5.dp.toPx() - lift * 18.dp.toPx()
                val mAlpha = 1f - smoothstep(0.56f, 0.98f, t)

                val waveAlpha = (1f - smoothstep(0.26f, 0.92f, t)) * (if (isDark) 0.28f else 0.31f)
                if (waveAlpha > 0.005f) {
                    drawHorizonWave(
                        path = wavePath, width = w, centerX = centerX, horizonY = horizonY,
                        mode = HorizonWaveMode.Ripple(totalRippleAgeSec, 2.0.dp.toPx() * (1f - t)),
                        alpha = waveAlpha, isDark = isDark
                    )
                }

                val eu = ((t - 0.08f) / 0.78f).coerceIn(0f, 1f)
                if (eu > 0f && eu < 1f) {
                    val grow = easeOutCubic(eu)
                    val fade = sin(eu * PI.toFloat()) * (1f - eu * 0.35f)
                    val nc = if (isDark) Color(0.76f, 0.84f, 0.96f) else Color(0.45f, 0.50f, 0.58f)
                    drawColoredOutline(
                        path = echoPath,
                        center = Offset(centerX, mCenterY),
                        width = baseW * (1.05f + grow * 0.42f),
                        height = baseH * (1.05f + grow * 0.40f),
                        color = nc.copy(alpha = (fade * (if (isDark) 0.44f else 0.38f)).coerceIn(0f, 1f)),
                        strokeWidthPx = 1.35.dp.toPx()
                    )
                }

                if (mAlpha > 0.01f) {
                    drawBrandM(
                        mPath = mPath,
                        layerPaint = layerPaint,
                        center = Offset(centerX, mCenterY),
                        width = baseW * sx,
                        height = baseH * sy,
                        alpha = mAlpha,
                        shimmerProgress = if (shimmerU > 0.01f && shimmerU < 0.99f) shimmerU else null
                    )
                }
            }
        }
    }
}

private fun DrawScope.drawHorizonWave(
    path: Path,
    width: Float,
    centerX: Float,
    horizonY: Float,
    mode: HorizonWaveMode,
    alpha: Float,
    isDark: Boolean,
) {
    path.reset()
    val steps = 72
    val sigma = max(46.dp.toPx(), width * 0.165f)
    val spatialNorm = max(120.dp.toPx(), width * 0.42f)
    val dpPx = 1.dp.toPx()

    for (i in 0..steps) {
        val t = i.toFloat() / steps.toFloat()
        val x = t * width
        val dx = x - centerX
        val yOffset = when (mode) {
            HorizonWaveMode.Flat -> 0f
            is HorizonWaveMode.PullBump -> {
                val g = exp(-(dx * dx) / (2f * sigma * sigma))
                -mode.heightPx * g
            }
            is HorizonWaveMode.Ripple -> {
                val dist = abs(dx)
                val decay = exp(-dist / spatialNorm)
                val phaseVal = (dist / dpPx) * 0.048f - mode.ageSec * 11.5f
                mode.amplitudePx * cos(phaseVal) * decay
            }
        }
        val y = horizonY + yOffset
        if (i == 0) path.moveTo(x, y) else path.lineTo(x, y)
    }

    val color = if (isDark) {
        Color(0.80f, 0.85f, 0.94f, alpha)
    } else {
        Color(0.48f, 0.52f, 0.58f, alpha)
    }
    drawPath(
        path = path,
        color = color,
        style = Stroke(width = 1.dp.toPx(), cap = StrokeCap.Round)
    )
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
) {
    if (width <= 2f || height <= 2f) return
    val left = center.x - width * 0.5f
    val top = center.y - height * 0.5f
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
