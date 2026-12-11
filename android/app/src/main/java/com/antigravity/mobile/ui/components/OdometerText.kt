package com.antigravity.mobile.ui.components

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.CubicBezierEasing
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.graphics.BlendMode
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.CompositingStrategy
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.TextUnit
import kotlin.math.abs
import kotlin.math.roundToInt

/**
 * Pure odometer tokenization & step-planning engine mirroring iOS `OdometerMath`.
 * Splits a formatted numeric string into a left-anchored non-digit prefix (e.g. `"$"`)
 * and a right-aligned body so decimal places, separators, and unit suffixes stay aligned
 * across length changes (e.g. `"99.85M"` -> `"101.20M"`, `"$999.50"` -> `"$1,004.20"`).
 */
internal object OdometerMath {
    data class Tokenized(
        val prefix: List<Char>,
        val body: List<Char>
    ) {
        val hasDigits: Boolean get() = body.isNotEmpty()
    }

    data class SlotUpdate(
        val rightIndex: Int,
        val digit: Int,
        val initialPositionIfNew: Float?,
        val steps: Int,
        val animatedColumnOrder: Int
    )

    data class Plan(
        val direction: Int,
        val slotUpdates: List<SlotUpdate>
    )

    fun isAsciiDigit(ch: Char): Boolean = ch in '0'..'9'

    fun digitValue(ch: Char): Int? = if (ch in '0'..'9') ch - '0' else null

    fun tokenize(text: String): Tokenized {
        val firstDigitIdx = text.indexOfFirst { isAsciiDigit(it) }
        if (firstDigitIdx < 0) {
            return Tokenized(prefix = text.toList(), body = emptyList())
        }
        return Tokenized(
            prefix = text.substring(0, firstDigitIdx).toList(),
            body = text.substring(firstDigitIdx).toList()
        )
    }

    private fun trailingLetters(body: List<Char>): String {
        val sb = StringBuilder()
        for (i in body.indices.reversed()) {
            val ch = body[i]
            if (ch.isLetter()) {
                sb.append(ch)
            } else {
                break
            }
        }
        return sb.reverse().toString()
    }

    fun plan(
        oldText: String,
        newText: String,
        oldNumeric: Double?,
        newNumeric: Double?,
        existingTargetPositions: Map<Int, Float>
    ): Plan {
        val oldTok = tokenize(oldText)
        val newTok = tokenize(newText)
        if (!newTok.hasDigits) {
            return Plan(direction = 1, slotUpdates = emptyList())
        }

        val direction = when {
            oldNumeric != null && newNumeric != null && oldNumeric != newNumeric ->
                if (newNumeric > oldNumeric) 1 else -1
            oldText != newText ->
                if (newText > oldText) 1 else -1
            else -> 1
        }

        val oldDigitByRight = HashMap<Int, Int>()
        val oldCount = oldTok.body.size
        oldTok.body.forEachIndexed { idx, ch ->
            val d = digitValue(ch)
            if (d != null) {
                oldDigitByRight[oldCount - 1 - idx] = d
            }
        }

        val oldUnit = trailingLetters(oldTok.body)
        val newUnit = trailingLetters(newTok.body)
        var hasHigherChange = (oldCount != newTok.body.size) || (oldUnit != newUnit)

        val updates = ArrayList<SlotUpdate>()
        var animatedOrder = 0
        val newCount = newTok.body.size

        newTok.body.forEachIndexed { idx, ch ->
            val newDigit = digitValue(ch)
            if (newDigit == null) {
                if (ch != '.' && ch != ',') hasHigherChange = false
                return@forEachIndexed
            }
            val rightIdx = newCount - 1 - idx
            val oldDigit = oldDigitByRight[rightIdx]

            if (oldDigit != null && existingTargetPositions.containsKey(rightIdx)) {
                val rawDelta = if (direction >= 0) {
                    (newDigit - oldDigit + 10) % 10
                } else {
                    (oldDigit - newDigit + 10) % 10
                }
                val steps = when {
                    rawDelta != 0 -> {
                        hasHigherChange = true
                        if (direction >= 0) rawDelta else -rawDelta
                    }
                    hasHigherChange -> if (direction >= 0) 10 else -10
                    else -> 0
                }
                val order = if (steps != 0) animatedOrder++ else -1
                updates.add(
                    SlotUpdate(
                        rightIndex = rightIdx,
                        digit = newDigit,
                        initialPositionIfNew = null,
                        steps = steps,
                        animatedColumnOrder = order
                    )
                )
            } else {
                hasHigherChange = true
                val steps = if (direction >= 0) 3 else -3
                val startPos = newDigit.toFloat() - steps.toFloat()
                val order = animatedOrder++
                updates.add(
                    SlotUpdate(
                        rightIndex = rightIdx,
                        digit = newDigit,
                        initialPositionIfNew = startPos,
                        steps = steps,
                        animatedColumnOrder = order
                    )
                )
            }
        }

        return Plan(direction = direction, slotUpdates = updates)
    }

    data class ReelFrame(
        val primaryDigit: Int,
        val primaryOffsetFactor: Float,
        val neighborDigit: Int,
        val neighborOffsetFactor: Float,
        val showNeighbor: Boolean
    )

    /**
     * Maps a continuous wheel coordinate onto a primary centered digit and its adjacent neighbor.
     * Anchoring on the nearest integer keeps the target digit continuously visible through the
     * ease-out tail (`... -> N-0.0004 -> N.0`), preventing blank-frame flashes near integer stops.
     */
    fun reelFrame(position: Float): ReelFrame {
        val nearestIndex = position.roundToInt()
        val delta = position - nearestIndex.toFloat() // [-0.5, 0.5]
        val primaryDigit = ((nearestIndex % 10) + 10) % 10
        val neighborStep = if (delta >= 0f) 1 else -1
        val neighborDigit = (((nearestIndex + neighborStep) % 10) + 10) % 10
        return ReelFrame(
            primaryDigit = primaryDigit,
            primaryOffsetFactor = -delta,
            neighborDigit = neighborDigit,
            neighborOffsetFactor = neighborStep.toFloat() - delta,
            showNeighbor = abs(delta) > 0.001f
        )
    }

    fun durationMs(steps: Int): Int {
        val absSteps = abs(steps)
        return when {
            absSteps <= 2 -> 460
            absSteps <= 6 -> 620
            else -> 760
        }
    }

    fun staggerDelayMs(order: Int): Int {
        if (order <= 0) return 0
        return (order * 32).coerceAtMost(160)
    }
}

private val OdometerEasing = CubicBezierEasing(0.22f, 1.0f, 0.36f, 1.0f)

private data class OdometerReelSpec(
    val initialPosition: Float,
    val targetPosition: Float,
    val durationMs: Int,
    val delayMs: Int
)

private data class OdometerUiState(
    val renderedText: String,
    val renderedNumeric: Double?,
    val direction: Int,
    val targetPositions: Map<Int, Float>,
    val reels: Map<Int, OdometerReelSpec>
) {
    companion object {
        fun static(text: String, numericValue: Double?): OdometerUiState {
            val tok = OdometerMath.tokenize(text)
            val targets = HashMap<Int, Float>()
            val reels = HashMap<Int, OdometerReelSpec>()
            val count = tok.body.size
            tok.body.forEachIndexed { idx, ch ->
                val d = OdometerMath.digitValue(ch)
                if (d != null) {
                    val r = count - 1 - idx
                    val pos = d.toFloat()
                    targets[r] = pos
                    reels[r] = OdometerReelSpec(pos, pos, 0, 0)
                }
            }
            return OdometerUiState(
                renderedText = text,
                renderedNumeric = numericValue,
                direction = 1,
                targetPositions = targets,
                reels = reels
            )
        }
    }
}

/**
 * Mechanical odometer-style rolling numeric text for Compose.
 * Renders statically on first paint and identical refreshes; rolls smoothly through intermediate
 * digits when transitioning between two numeric values.
 */
@Composable
fun OdometerText(
    text: String,
    numericValue: Double? = null,
    fontSize: TextUnit,
    color: Color,
    modifier: Modifier = Modifier,
    fontWeight: FontWeight? = null,
    fontFamily: FontFamily? = FontFamily.Monospace,
    animateUpdates: Boolean = true,
    horizontalAlignment: Alignment.Horizontal = Alignment.Start
) {
    if (!animateUpdates) {
        Text(
            text = text,
            fontSize = fontSize,
            fontWeight = fontWeight,
            fontFamily = fontFamily,
            color = color,
            maxLines = 1,
            textAlign = if (horizontalAlignment == Alignment.End) TextAlign.End else TextAlign.Start,
            modifier = modifier
        )
        return
    }

    var state by remember { mutableStateOf(OdometerUiState.static(text, numericValue)) }

    LaunchedEffect(text) {
        val oldValue = state.renderedText
        if (oldValue == text) {
            if (state.renderedNumeric != numericValue) {
                state = state.copy(renderedNumeric = numericValue)
            }
            return@LaunchedEffect
        }
        val oldTok = OdometerMath.tokenize(oldValue)
        val newTok = OdometerMath.tokenize(text)
        if (!oldTok.hasDigits || !newTok.hasDigits) {
            state = OdometerUiState.static(text, numericValue)
            return@LaunchedEffect
        }

        val plan = OdometerMath.plan(
            oldText = oldValue,
            newText = text,
            oldNumeric = state.renderedNumeric,
            newNumeric = numericValue,
            existingTargetPositions = state.targetPositions
        )

        val nextTargets = HashMap<Int, Float>()
        val nextReels = HashMap<Int, OdometerReelSpec>()
        for (update in plan.slotUpdates) {
            val dur = OdometerMath.durationMs(update.steps)
            val delay = OdometerMath.staggerDelayMs(update.animatedColumnOrder)
            val startPos = update.initialPositionIfNew
            if (startPos != null) {
                val target = startPos + update.steps.toFloat()
                nextTargets[update.rightIndex] = target
                nextReels[update.rightIndex] = OdometerReelSpec(
                    initialPosition = startPos,
                    targetPosition = target,
                    durationMs = dur,
                    delayMs = delay
                )
            } else {
                val prevTarget = state.targetPositions[update.rightIndex] ?: update.digit.toFloat()
                val target = prevTarget + update.steps.toFloat()
                nextTargets[update.rightIndex] = target
                nextReels[update.rightIndex] = OdometerReelSpec(
                    initialPosition = prevTarget,
                    targetPosition = target,
                    durationMs = if (update.steps != 0) dur else 0,
                    delayMs = delay
                )
            }
        }

        state = OdometerUiState(
            renderedText = text,
            renderedNumeric = numericValue,
            direction = plan.direction,
            targetPositions = nextTargets,
            reels = nextReels
        )
    }

    val tok = OdometerMath.tokenize(state.renderedText)
    if (!tok.hasDigits) {
        Text(
            text = state.renderedText,
            fontSize = fontSize,
            fontWeight = fontWeight,
            fontFamily = fontFamily,
            color = color,
            maxLines = 1,
            modifier = modifier
        )
        return
    }

    Box(
        modifier = modifier.clearAndSetSemantics { contentDescription = text },
        contentAlignment = when (horizontalAlignment) {
            Alignment.End -> Alignment.CenterEnd
            Alignment.CenterHorizontally -> Alignment.Center
            else -> Alignment.CenterStart
        }
    ) {
        CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                tok.prefix.forEachIndexed { idx, ch ->
                    key("p-$idx") {
                        Text(
                            text = ch.toString(),
                            fontSize = fontSize,
                            fontWeight = fontWeight,
                            fontFamily = fontFamily,
                            color = color,
                            maxLines = 1
                        )
                    }
                }

                val bodyCount = tok.body.size
                tok.body.forEachIndexed { idx, ch ->
                    val rightIdx = bodyCount - 1 - idx
                    val digit = OdometerMath.digitValue(ch)
                    if (digit != null) {
                        key("r-$rightIdx-d") {
                            val reel = state.reels[rightIdx]
                                ?: OdometerReelSpec(digit.toFloat(), digit.toFloat(), 0, 0)
                            OdometerDigitReel(
                                initialPosition = reel.initialPosition,
                                targetPosition = reel.targetPosition,
                                durationMs = reel.durationMs,
                                delayMs = reel.delayMs,
                                fontSize = fontSize,
                                fontWeight = fontWeight,
                                fontFamily = fontFamily,
                                color = color
                            )
                        }
                    } else {
                        key("r-$rightIdx-s") {
                            OdometerSymbolSlot(
                                character = ch,
                                direction = state.direction,
                                fontSize = fontSize,
                                fontWeight = fontWeight,
                                fontFamily = fontFamily,
                                color = color
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun OdometerDigitReel(
    initialPosition: Float,
    targetPosition: Float,
    durationMs: Int,
    delayMs: Int,
    fontSize: TextUnit,
    fontWeight: FontWeight?,
    fontFamily: FontFamily?,
    color: Color
) {
    val anim = remember { Animatable(initialPosition) }
    var isRolling by remember { mutableStateOf(false) }

    LaunchedEffect(targetPosition, durationMs, delayMs) {
        if (durationMs <= 0 || abs(anim.value - targetPosition) < 0.0005f) {
            anim.snapTo(targetPosition)
            isRolling = false
        } else {
            isRolling = true
            try {
                anim.animateTo(
                    targetValue = targetPosition,
                    animationSpec = tween(
                        durationMillis = durationMs,
                        delayMillis = delayMs,
                        easing = OdometerEasing
                    )
                )
            } finally {
                isRolling = false
            }
        }
    }

    val frame = OdometerMath.reelFrame(anim.value)
    var slotHeightPx by remember { mutableIntStateOf(0) }

    Box(
        contentAlignment = Alignment.Center,
        modifier = Modifier
            .onSizeChanged { slotHeightPx = it.height }
            .clipToBounds()
            .then(
                if (isRolling && frame.showNeighbor) {
                    Modifier
                        .graphicsLayer(compositingStrategy = CompositingStrategy.Offscreen)
                        .drawWithContent {
                            drawContent()
                            drawRect(
                                brush = Brush.verticalGradient(
                                    0.0f to Color.Transparent,
                                    0.10f to Color.Black,
                                    0.90f to Color.Black,
                                    1.0f to Color.Transparent
                                ),
                                blendMode = BlendMode.DstIn
                            )
                        }
                } else {
                    Modifier
                }
            )
    ) {
        Text(
            text = "8",
            fontSize = fontSize,
            fontWeight = fontWeight,
            fontFamily = fontFamily,
            color = Color.Transparent,
            maxLines = 1
        )
        val stride = slotHeightPx.toFloat() * 1.04f
        Text(
            text = frame.primaryDigit.toString(),
            fontSize = fontSize,
            fontWeight = fontWeight,
            fontFamily = fontFamily,
            color = color,
            maxLines = 1,
            modifier = Modifier.graphicsLayer {
                translationY = frame.primaryOffsetFactor * stride
            }
        )
        if (frame.showNeighbor) {
            Text(
                text = frame.neighborDigit.toString(),
                fontSize = fontSize,
                fontWeight = fontWeight,
                fontFamily = fontFamily,
                color = color,
                maxLines = 1,
                modifier = Modifier.graphicsLayer {
                    translationY = frame.neighborOffsetFactor * stride
                }
            )
        }
    }
}

@Composable
private fun OdometerSymbolSlot(
    character: Char,
    direction: Int,
    fontSize: TextUnit,
    fontWeight: FontWeight?,
    fontFamily: FontFamily?,
    color: Color
) {
    AnimatedContent(
        targetState = character,
        transitionSpec = {
            val enter = slideInVertically(
                animationSpec = tween(durationMillis = 360, easing = OdometerEasing),
                initialOffsetY = { fullHeight -> if (direction >= 0) fullHeight else -fullHeight }
            ) + fadeIn(animationSpec = tween(220))
            val exit = slideOutVertically(
                animationSpec = tween(durationMillis = 360, easing = OdometerEasing),
                targetOffsetY = { fullHeight -> if (direction >= 0) -fullHeight else fullHeight }
            ) + fadeOut(animationSpec = tween(220))
            enter togetherWith exit
        },
        label = "odometerSymbol"
    ) { ch ->
        Text(
            text = ch.toString(),
            fontSize = fontSize,
            fontWeight = fontWeight,
            fontFamily = fontFamily,
            color = color,
            maxLines = 1
        )
    }
}

/**
 * Renders a localized label containing one formatted numeric token (e.g. `"峰值 1.18B"` / `"Peak 1.18B"`)
 * with odometer rolling applied only to the numeric substring.
 */
@Composable
fun OdometerInlineFormattedText(
    localizedFullText: String,
    formattedNumber: String,
    numericValue: Double? = null,
    fontSize: TextUnit,
    color: Color,
    fontWeight: FontWeight? = null,
    fontFamily: FontFamily? = FontFamily.Monospace,
    animateUpdates: Boolean = true
) {
    val startIdx = if (animateUpdates && formattedNumber.isNotEmpty()) {
        localizedFullText.indexOf(formattedNumber)
    } else {
        -1
    }
    if (startIdx >= 0) {
        val prefix = localizedFullText.substring(0, startIdx)
        val suffix = localizedFullText.substring(startIdx + formattedNumber.length)
        Row(verticalAlignment = Alignment.CenterVertically) {
            if (prefix.isNotEmpty()) {
                Text(
                    text = prefix,
                    fontSize = fontSize,
                    fontWeight = fontWeight,
                    fontFamily = fontFamily,
                    color = color,
                    maxLines = 1
                )
            }
            OdometerText(
                text = formattedNumber,
                numericValue = numericValue,
                fontSize = fontSize,
                fontWeight = fontWeight,
                fontFamily = fontFamily,
                color = color,
                animateUpdates = true
            )
            if (suffix.isNotEmpty()) {
                Text(
                    text = suffix,
                    fontSize = fontSize,
                    fontWeight = fontWeight,
                    fontFamily = fontFamily,
                    color = color,
                    maxLines = 1
                )
            }
        }
    } else {
        Text(
            text = localizedFullText,
            fontSize = fontSize,
            fontWeight = fontWeight,
            fontFamily = fontFamily,
            color = color,
            maxLines = 1
        )
    }
}
