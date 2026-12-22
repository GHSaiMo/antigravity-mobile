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
import kotlin.math.pow
import kotlin.math.sin

private const val M_ASPECT_RATIO = 1.6370f
private const val LAUNCH_DURATION_SEC = 0.44f
private const val MIN_ACTIVE_DURATION_MS = 720L
private const val WARP_OUT_DURATION_SEC = 0.34f
private const val WARP_OUT_HOLD_MS = 280L
private const val HIDE_FRACTION_THRESHOLD = 0.015f

private enum class AntigravityPullPhase {
    Idle,
    Pulling,
    Launching,
    Refreshing,
    Completing,
}

private sealed interface HorizonWaveMode {
    data object Flat : HorizonWaveMode
    data class PullBump(val heightPx: Float) : HorizonWaveMode
    data class Ripple(val ageSec: Float, val amplitudePx: Float) : HorizonWaveMode
}

private data class EchoRingSpec(
    val sx: Float,
    val sy: Float,
    val offsetYPx: Float,
    val alpha: Float,
    val strokeWidthDp: Float,
)

/**
 * Custom "Antigravity M Lift-Off" pull-to-refresh container for the home conversation list.
 *
 * Pushes list content downward smoothly via GPU [graphicsLayer] translation (zero relayout) and
 * renders the four-stage choreography synced with iOS and Web PWA:
 * 1. Pulling: Elastic horizon crest + vertically stretched brand gradient double-arch "M" + echoes.
 * 2. Launching: Squash anticipation -> elastic upward launch + two echo trails + damped horizon ripple.
 * 3. Refreshing: Weightless anti-gravity hover + periodic contour pulse + gentle traveling wave.
 * 4. Completing: 8-ray starburst warp-out + bottom leg feathering dissolve upward behind the top bar.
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
    revealHeight: Dp = 74.dp,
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

    // Extended visual refreshing state keeps PullToRefreshBox open through the minimum active beat
    // and the Stage 4 starburst warp-out before collapsing back to 0.
    var visualRefreshing by remember { mutableStateOf(isRefreshing) }
    var phase by remember { mutableStateOf(if (isRefreshing) AntigravityPullPhase.Refreshing else AntigravityPullPhase.Idle) }
    var phaseStartNanos by remember { mutableLongStateOf(0L) }
    var launchOriginNanos by remember { mutableLongStateOf(0L) }
    var frameNanos by remember { mutableLongStateOf(0L) }
    var launchStartProgress by remember { mutableFloatStateOf(1f) }
    var wasRefreshing by remember { mutableStateOf(isRefreshing) }
    var sawRealRefreshing by remember { mutableStateOf(isRefreshing) }
    var activeStartMs by remember { mutableLongStateOf(0L) }
    var didFireThresholdHaptic by remember { mutableStateOf(false) }

    fun startLaunchCycle() {
        val nowNanos = System.nanoTime()
        activeStartMs = System.currentTimeMillis()
        launchStartProgress = state.distanceFraction.coerceIn(0.85f, 1.45f)
        launchOriginNanos = nowNanos
        phaseStartNanos = nowNanos
        frameNanos = nowNanos
        visualRefreshing = true
        wasRefreshing = true
        phase = if (reduceMotion) AntigravityPullPhase.Refreshing else AntigravityPullPhase.Launching
        if (!didFireThresholdHaptic) {
            didFireThresholdHaptic = true
            haptic.light()
        }
    }

    // Trigger threshold haptic once per drag gesture when crossing distanceFraction >= 1.0f.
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

    // Orchestrate Phase 2 (Launching) -> Phase 3 (Refreshing) -> Phase 4 (Completing) -> Collapse.
    LaunchedEffect(isRefreshing, refreshTriggerToken) {
        if (isRefreshing) {
            sawRealRefreshing = true
            if (!wasRefreshing) {
                startLaunchCycle()
            }
        } else if (wasRefreshing) {
            // If triggered via pull gesture, give ViewModel a brief window to flip isRefreshing = true
            // before concluding it early-returned (guards against AOSP b/359949836).
            if (!sawRealRefreshing) {
                delay(120L)
                if (currentIsRefreshing) return@LaunchedEffect
            }
            // Ensure minimum graceful launch + hover duration before starburst warp-out.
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

            delay(WARP_OUT_HOLD_MS)
            if (currentIsRefreshing) return@LaunchedEffect

            visualRefreshing = false
            wasRefreshing = false
            sawRealRefreshing = false

            // Cooperative cleanup so Material3 PullToRefreshModifierNode returns cleanly to 0f.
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

    // Drive smooth VSync frames ONLY while an animated cycle is active (0% idle CPU).
    val needsFrameLoop = phase == AntigravityPullPhase.Launching ||
        phase == AntigravityPullPhase.Refreshing ||
        phase == AntigravityPullPhase.Completing

    LaunchedEffect(needsFrameLoop, phase) {
        if (!needsFrameLoop) return@LaunchedEffect
        while (true) {
            val now = withFrameNanos { it }
            frameNanos = now
            if (phase == AntigravityPullPhase.Launching) {
                val elapsedSec = ((now - phaseStartNanos).coerceAtLeast(0L)) / 1_000_000_000f
                if (elapsedSec >= LAUNCH_DURATION_SEC) {
                    phase = AntigravityPullPhase.Refreshing
                    phaseStartNanos = now
                }
            }
        }
    }

    val effectivePhase by remember(state) {
        derivedStateOf {
            when (phase) {
                AntigravityPullPhase.Launching,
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
            startLaunchCycle()
            onRefresh()
        },
        modifier = modifier.clipToBounds(),
        state = state,
        indicator = {
            if (effectivePhase != AntigravityPullPhase.Idle) {
                val indicatorHeightDp = with(density) {
                    max(dampedTranslationPx, if (effectivePhase != AntigravityPullPhase.Pulling) revealPx else 0f).toDp()
                }
                if (indicatorHeightDp > 2.dp) {
                    AntigravityPullRefreshCanvas(
                        phase = effectivePhase,
                        pullFraction = state.distanceFraction,
                        launchStartProgress = launchStartProgress,
                        phaseElapsedSec = ((frameNanos - phaseStartNanos).coerceAtLeast(0L)) / 1_000_000_000f,
                        totalRippleAgeSec = ((frameNanos - launchOriginNanos).coerceAtLeast(0L)) / 1_000_000_000f,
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
    launchStartProgress: Float,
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
        val baseH = 22.dp.toPx()
        val baseW = baseH * M_ASPECT_RATIO

        if (reduceMotion) {
            val alpha = when (phase) {
                AntigravityPullPhase.Idle -> 0f
                AntigravityPullPhase.Pulling -> smoothstep(0.15f, 0.85f, pullFraction)
                AntigravityPullPhase.Launching,
                AntigravityPullPhase.Refreshing -> 0.72f + 0.28f * sin(phaseElapsedSec * 3.0f)
                AntigravityPullPhase.Completing -> (1f - (phaseElapsedSec / WARP_OUT_DURATION_SEC).coerceIn(0f, 1f))
            }
            if (alpha > 0.01f) {
                drawBrandM(
                    mPath = mPath,
                    layerPaint = layerPaint,
                    center = Offset(centerX, h * 0.48f),
                    width = baseW,
                    height = baseH,
                    alpha = alpha,
                    featherProgress = 0f
                )
            }
            return@Canvas
        }

        var scaleX = 1f
        var scaleY = 1f
        var mCenterY = horizonY * 0.50f
        var mAlpha = 1f
        var featherProgress = 0f

        var waveAlpha = 0f
        var waveMode: HorizonWaveMode = HorizonWaveMode.Flat

        val echoes = ArrayList<EchoRingSpec>(2)
        var starburstStrength = 0f
        var starburstProgress = 0f

        when (phase) {
            AntigravityPullPhase.Idle -> return@Canvas

            AntigravityPullPhase.Pulling -> {
                val p = pullFraction.coerceIn(0f, 1.55f)
                waveAlpha = (p * 1.45f).coerceIn(0f, 1f) * (if (isDark) 0.30f else 0.34f)
                val bumpH = smoothstep(0.06f, 1.0f, p) * min(14.dp.toPx(), h * 0.24f)
                waveMode = HorizonWaveMode.PullBump(bumpH)

                val reveal = smoothstep(0.10f, 0.45f, p)
                val tension = smoothstep(0.25f, 1.35f, p)
                scaleX = lerpF(0.84f, 0.68f, tension) * lerpF(0.65f, 1.0f, reveal)
                scaleY = lerpF(0.55f, 1.46f, tension) * lerpF(0.55f, 1.0f, reveal)
                val drawnH = baseH * scaleY
                val crestY = horizonY - bumpH
                val detachLift = smoothstep(0.75f, 1.35f, p) * 6.dp.toPx()
                val rawCenterY = crestY - drawnH * 0.46f - detachLift
                mCenterY = max(drawnH * 0.5f + 3.dp.toPx(), rawCenterY)
                mAlpha = smoothstep(0.10f, 0.34f, p)

                if (p > 0.50f) {
                    val e1 = smoothstep(0.50f, 1.10f, p)
                    echoes.add(
                        EchoRingSpec(
                            sx = scaleX * lerpF(1.08f, 1.24f, e1),
                            sy = scaleY * lerpF(1.08f, 1.24f, e1),
                            offsetYPx = 0f,
                            alpha = e1 * (if (isDark) 0.44f else 0.38f),
                            strokeWidthDp = 1.35f
                        )
                    )
                }
                if (p > 0.74f) {
                    val e2 = smoothstep(0.74f, 1.30f, p)
                    echoes.add(
                        EchoRingSpec(
                            sx = scaleX * lerpF(1.20f, 1.46f, e2),
                            sy = scaleY * lerpF(1.20f, 1.44f, e2),
                            offsetYPx = 0f,
                            alpha = e2 * (if (isDark) 0.26f else 0.22f),
                            strokeWidthDp = 1.1f
                        )
                    )
                }
            }

            AntigravityPullPhase.Launching -> {
                val elapsed = phaseElapsedSec.coerceAtLeast(0f)
                val u = (elapsed / LAUNCH_DURATION_SEC).coerceIn(0f, 1f)
                val baseCenterY = horizonY * 0.50f

                waveAlpha = if (isDark) 0.30f else 0.34f
                waveMode = HorizonWaveMode.Ripple(
                    ageSec = elapsed,
                    amplitudePx = 4.8.dp.toPx() * exp(-elapsed * 2.1f)
                )

                val squashEnd = 0.32f
                if (u < squashEnd) {
                    val s = easeInOutCubic(u / squashEnd)
                    val tensionSeed = (launchStartProgress - 0.8f).coerceIn(0f, 1f)
                    val startSX = lerpF(0.74f, 0.68f, tensionSeed)
                    val startSY = lerpF(1.32f, 1.48f, tensionSeed)
                    scaleX = lerpF(startSX, 1.24f, s)
                    scaleY = lerpF(startSY, 0.62f, s)
                    mCenterY = baseCenterY + lerpF(1.dp.toPx(), 5.5.dp.toPx(), s)
                } else {
                    val k = (u - squashEnd) / (1f - squashEnd)
                    val rocketPeak = sin(k * PI.toFloat()) * exp(-k * 2.15f)
                    val settle = easeOutBack(k, 0.9f).coerceIn(0f, 1.15f)
                    scaleX = lerpF(1.24f, 1.0f, settle) - rocketPeak * 0.34f
                    scaleY = lerpF(0.62f, 1.0f, settle) + rocketPeak * 0.58f
                    mCenterY = baseCenterY + lerpF(5.5.dp.toPx(), 0f, easeOutCubic(k)) - rocketPeak * 11.5.dp.toPx()
                }

                val echo1U = ((u - 0.08f) / 0.82f).coerceIn(0f, 1f)
                if (echo1U > 0f && echo1U < 1f) {
                    val grow = easeOutCubic(echo1U)
                    val fade = sin(echo1U * PI.toFloat()) * (1f - echo1U * 0.32f)
                    echoes.add(
                        EchoRingSpec(
                            sx = scaleX * (1.06f + grow * 0.34f),
                            sy = scaleY * (1.06f + grow * 0.32f),
                            offsetYPx = 1.5.dp.toPx() * grow,
                            alpha = fade * (if (isDark) 0.48f else 0.42f),
                            strokeWidthDp = 1.4f
                        )
                    )
                }
                val echo2U = ((u - 0.22f) / 0.78f).coerceIn(0f, 1f)
                if (echo2U > 0f && echo2U < 1f) {
                    val grow = easeOutCubic(echo2U)
                    val fade = sin(echo2U * PI.toFloat()) * (1f - echo2U * 0.38f)
                    echoes.add(
                        EchoRingSpec(
                            sx = scaleX * (1.10f + grow * 0.56f),
                            sy = scaleY * (1.10f + grow * 0.54f),
                            offsetYPx = 2.5.dp.toPx() * grow,
                            alpha = fade * (if (isDark) 0.30f else 0.25f),
                            strokeWidthDp = 1.1f
                        )
                    )
                }
            }

            AntigravityPullPhase.Refreshing -> {
                val hoverAge = phaseElapsedSec.coerceAtLeast(0f)
                val baseCenterY = horizonY * 0.50f

                val floatWave = sin(hoverAge * 3.6f)
                val breathWave = sin(hoverAge * 3.6f - 0.75f)
                scaleX = 1f + breathWave * 0.028f
                scaleY = 1f + breathWave * 0.032f
                mCenterY = baseCenterY + floatWave * 2.4.dp.toPx()

                waveAlpha = if (isDark) 0.25f else 0.28f
                val residualAmp = (2.0f + 1.8f * exp(-hoverAge * 1.6f)).dp.toPx()
                waveMode = HorizonWaveMode.Ripple(ageSec = totalRippleAgeSec, amplitudePx = residualAmp)

                val cycle = (hoverAge % 1.35f) / 1.35f
                if (cycle < 0.75f) {
                    val eu = cycle / 0.75f
                    val grow = easeOutCubic(eu)
                    val fade = sin(eu * PI.toFloat()) * (1f - eu * 0.4f)
                    echoes.add(
                        EchoRingSpec(
                            sx = 1.03f + grow * 0.46f,
                            sy = 1.03f + grow * 0.44f,
                            offsetYPx = 0f,
                            alpha = fade * (if (isDark) 0.24f else 0.20f),
                            strokeWidthDp = 1.15f
                        )
                    )
                }
            }

            AntigravityPullPhase.Completing -> {
                val elapsed = phaseElapsedSec.coerceAtLeast(0f)
                val u = (elapsed / WARP_OUT_DURATION_SEC).coerceIn(0f, 1f)
                val baseCenterY = horizonY * 0.50f

                waveAlpha = (1f - smoothstep(0.15f, 0.90f, u)) * (if (isDark) 0.25f else 0.28f)
                waveMode = HorizonWaveMode.Ripple(
                    ageSec = totalRippleAgeSec,
                    amplitudePx = 1.8.dp.toPx() * (1f - u)
                )

                starburstProgress = u
                starburstStrength = sin(u * PI.toFloat()).coerceAtLeast(0f).pow(0.72f)

                val climb = u * u
                scaleX = lerpF(1.0f, 0.80f, climb)
                scaleY = lerpF(1.0f, 1.15f, easeOutCubic(u))
                mCenterY = baseCenterY - climb * 22.dp.toPx()
                featherProgress = smoothstep(0.08f, 0.95f, u)
                mAlpha = 1f - smoothstep(0.55f, 1.0f, u)
            }
        }

        // 1. Elastic Horizon Membrane
        if (waveAlpha > 0.005f) {
            drawHorizonWave(
                path = wavePath,
                width = w,
                centerX = centerX,
                horizonY = horizonY,
                mode = waveMode,
                alpha = waveAlpha,
                isDark = isDark
            )
        }

        // 2. Starburst Warp-Out Glow & 8 Tapered Light Beams
        if (starburstStrength > 0.01f) {
            drawStarburst(
                center = Offset(centerX, mCenterY),
                strength = starburstStrength,
                progress = starburstProgress,
                isDark = isDark
            )
        }

        // 3. Concentric Echo M Contour Outlines
        for (echo in echoes) {
            if (echo.alpha > 0.01f) {
                drawEchoOutline(
                    path = echoPath,
                    center = Offset(centerX, mCenterY + echo.offsetYPx),
                    width = baseW * echo.sx,
                    height = baseH * echo.sy,
                    alpha = echo.alpha,
                    strokeWidthPx = echo.strokeWidthDp.dp.toPx(),
                    isDark = isDark
                )
            }
        }

        // 4. Multigravity Brand Gradient Double-Arch M
        if (mAlpha > 0.01f) {
            drawBrandM(
                mPath = mPath,
                layerPaint = layerPaint,
                center = Offset(centerX, mCenterY),
                width = baseW * scaleX,
                height = baseH * scaleY,
                alpha = mAlpha,
                featherProgress = featherProgress
            )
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

private fun DrawScope.drawStarburst(
    center: Offset,
    strength: Float,
    progress: Float,
    isDark: Boolean,
) {
    val haloRadius = (44f + progress * 20f).dp.toPx()
    val haloCoreAlpha = strength * (if (isDark) 0.24f else 0.14f)
    val haloCore = if (isDark) {
        Color(0.48f, 0.72f, 0.98f, haloCoreAlpha)
    } else {
        Color(0.37f, 0.55f, 0.88f, haloCoreAlpha)
    }
    val haloMid = haloCore.copy(alpha = haloCoreAlpha * 0.32f)
    drawCircle(
        brush = Brush.radialGradient(
            colorStops = arrayOf(
                0.00f to haloCore,
                0.42f to haloMid,
                1.00f to Color(0.45f, 0.65f, 0.95f, 0f)
            ),
            center = center,
            radius = haloRadius
        ),
        radius = haloRadius,
        center = center
    )

    val stretch = 0.68f + 0.52f * easeOutCubic(progress)
    val baseColor = if (isDark) Color(0.78f, 0.88f, 1.00f) else Color(0.42f, 0.49f, 0.60f)
    val rays = arrayOf(
        floatArrayOf(0f, 102f * stretch, 1.5f, 0.58f),
        floatArrayOf(180f, 102f * stretch, 1.5f, 0.58f),
        floatArrayOf(-90f, 42f * stretch, 1.15f, 0.38f),
        floatArrayOf(90f, 38f * stretch, 1.15f, 0.36f),
        floatArrayOf(-30f, 42f * stretch, 0.95f, 0.28f),
        floatArrayOf(30f, 42f * stretch, 0.95f, 0.28f),
        floatArrayOf(-150f, 42f * stretch, 0.95f, 0.28f),
        floatArrayOf(150f, 42f * stretch, 0.95f, 0.28f),
    )

    val startOffset = 4.dp.toPx()
    for (ray in rays) {
        val rad = ray[0] * (PI.toFloat() / 180f)
        val dx = cos(rad)
        val dy = sin(rad)
        val lenPx = ray[1].dp.toPx()
        val strokePx = ray[2].dp.toPx()
        val a = (strength * ray[3]).coerceIn(0f, 1f)
        val start = Offset(center.x + dx * startOffset, center.y + dy * startOffset)
        val end = Offset(center.x + dx * lenPx, center.y + dy * lenPx)
        drawLine(
            brush = Brush.linearGradient(
                colorStops = arrayOf(
                    0.00f to baseColor.copy(alpha = a),
                    0.38f to baseColor.copy(alpha = a * 0.42f),
                    1.00f to baseColor.copy(alpha = 0f)
                ),
                start = start,
                end = end
            ),
            start = start,
            end = end,
            strokeWidth = strokePx,
            cap = StrokeCap.Round
        )
    }
}

private fun DrawScope.drawEchoOutline(
    path: Path,
    center: Offset,
    width: Float,
    height: Float,
    alpha: Float,
    strokeWidthPx: Float,
    isDark: Boolean,
) {
    if (width <= 2f || height <= 2f) return
    val left = center.x - width * 0.5f
    val top = center.y - height * 0.5f
    buildMultigravityMPath(path, left, top, width, height)
    val color = if (isDark) {
        Color(0.72f, 0.82f, 0.96f, alpha)
    } else {
        Color(0.45f, 0.50f, 0.58f, alpha)
    }
    drawPath(
        path = path,
        color = color,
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
    featherProgress: Float,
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
        }
        if (featherProgress > 0.01f) {
            val clearStop = lerpF(1.05f, 0.22f, featherProgress).coerceIn(0.05f, 1f)
            val opaqueStop = (clearStop - 0.42f).coerceIn(0f, clearStop - 0.01f)
            val featherBrush = Brush.verticalGradient(
                colorStops = arrayOf(
                    0.0f to Color.White,
                    opaqueStop to Color.White,
                    clearStop to Color.Transparent,
                    1.0f to Color.Transparent
                ),
                startY = top,
                endY = top + height
            )
            drawRect(
                brush = featherBrush,
                topLeft = Offset(left, top),
                size = Size(width, height),
                blendMode = BlendMode.DstIn
            )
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

private fun easeInOutCubic(t: Float): Float =
    if (t < 0.5f) 4f * t * t * t else 1f - (-2f * t + 2f).pow(3) / 2f

private fun easeOutBack(t: Float, overshoot: Float = 1.2f): Float {
    val c3 = overshoot + 1f
    val u = t - 1f
    return 1f + c3 * u * u * u + overshoot * u * u
}
