package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.loc
import android.widget.Toast
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.ExpandLess
import androidx.compose.material.icons.filled.ExpandMore
import androidx.compose.material.icons.filled.FileDownload
import androidx.compose.material.icons.filled.Info
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Schedule
import androidx.compose.material.icons.filled.Share
import androidx.compose.material.icons.filled.Visibility
import androidx.compose.material.icons.filled.VisibilityOff
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Outline
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.graphics.Shadow
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.asAndroidBitmap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.rotate
import androidx.compose.ui.graphics.drawscope.scale
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.layer.drawLayer
import androidx.compose.ui.graphics.rememberGraphicsLayer
import androidx.compose.ui.layout.layout
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.text.PlatformTextStyle
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.AutoSwitchConfig
import com.antigravity.mobile.data.model.AutoSwitchResponse
import com.antigravity.mobile.data.model.CockpitAccountQuota
import com.antigravity.mobile.data.model.QuotaBucketKind
import com.antigravity.mobile.data.model.CockpitQuotaBucket
import com.antigravity.mobile.data.model.CockpitQuotaResponse
import com.antigravity.mobile.data.model.DailyTokenRecord
import com.antigravity.mobile.data.model.TokenHistoryResponse
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.ShareImageUtils
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import java.text.SimpleDateFormat
import java.util.*
import kotlin.math.roundToInt
import kotlinx.coroutines.launch

internal val CompactPlatformTextStyle = PlatformTextStyle(includeFontPadding = false)
internal val CompactTextStyle = TextStyle(platformStyle = CompactPlatformTextStyle)

@Composable
internal fun AccountQuotaCard(
    account: CockpitAccountQuota,
    isCurrent: Boolean,
    isMasked: Boolean,
    showWeeklyPaceCursor: Boolean = true,
    selectedQuotaBucket: QuotaBucketKind = QuotaBucketKind.GEMINI_5H,
    onSelectQuotaBucket: ((QuotaBucketKind) -> Unit)? = null,
    onWeeklyClick: ((String, com.antigravity.mobile.data.model.WeeklyPaceInfo, CockpitQuotaBucket?) -> Unit)? = null,
    isSwitching: Boolean = false,
    switchEnabled: Boolean = true,
    onSwitch: (() -> Unit)?,
    isClaimingBankedReset: Boolean = false,
    onTapUseBankedReset: ((com.antigravity.mobile.data.model.BankedQuotaReset, Int) -> Unit)? = null
) {
    val colors = AntigravityTheme.colors

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(14.dp))
            .background(colors.surface)
            .border(
                if (isCurrent) 1.5.dp else 0.5.dp,
                if (isCurrent) colors.accentBlue.copy(alpha = 0.45f) else colors.border,
                RoundedCornerShape(14.dp)
            )
            .padding(horizontal = 12.dp, vertical = 11.dp),
        verticalArrangement = Arrangement.spacedBy(9.dp)
    ) {
        // Header row: Email + Tier Badge + iOS-style Switch button for non-current accounts
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Row(
                modifier = Modifier.weight(1f),
                verticalAlignment = Alignment.CenterVertically
            ) {
                val displayEmail = if (isMasked) maskEmail(account.email) else account.email
                Text(
                    text = displayEmail,
                    color = colors.textPrimary,
                    fontSize = 15.sp,
                    lineHeight = 18.sp,
                    fontWeight = FontWeight.SemiBold,
                    style = CompactTextStyle,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false)
                )
                TierBadge(tier = account.subscriptionTier)
            }

            if (!isCurrent && onSwitch != null) {
                Spacer(modifier = Modifier.width(8.dp))
                IosSwitchButton(
                    isLoading = isSwitching,
                    enabled = switchEnabled && !isSwitching,
                    onClick = onSwitch
                )
            }
        }

        HorizontalDivider(color = colors.separator.copy(alpha = 0.25f), thickness = 0.5.dp)

        val isFree = account.isFreeTier
        val resolvedSelectedKind = if (isCurrent) {
            account.resolvedQuotaDisplay(selectedQuotaBucket)?.first
        } else {
            null
        }

        // Metrics Grid: Free accounts show 2 weekly quotas; others show 4 metrics (5h + weekly)
        Column(
            modifier = Modifier.fillMaxWidth(),
            verticalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            if (isFree) {
                // Free 账号仅展示两个 weekly 数值：Row 1: Left Gemini · Weekly, Right Claude · Weekly
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    QuotaMetricCell(
                        title = "Gemini · Weekly",
                        bucket = account.geminiWeekly,
                        tier = account.subscriptionTier,
                        showPaceCursor = showWeeklyPaceCursor,
                        isCurrentAccount = isCurrent,
                        isSelected = isCurrent && resolvedSelectedKind == QuotaBucketKind.GEMINI_WEEKLY,
                        onSelect = onSelectQuotaBucket?.let { cb -> { cb(QuotaBucketKind.GEMINI_WEEKLY) } },
                        onWeeklyClick = onWeeklyClick?.let { cb -> { cb("Gemini · Weekly", it, account.geminiWeekly) } },
                        modifier = Modifier.weight(1f)
                    )
                    QuotaMetricCell(
                        title = "Claude · Weekly",
                        bucket = account.claudeWeekly,
                        tier = account.subscriptionTier,
                        showPaceCursor = showWeeklyPaceCursor,
                        isCurrentAccount = isCurrent,
                        isSelected = isCurrent && resolvedSelectedKind == QuotaBucketKind.CLAUDE_WEEKLY,
                        onSelect = onSelectQuotaBucket?.let { cb -> { cb(QuotaBucketKind.CLAUDE_WEEKLY) } },
                        onWeeklyClick = onWeeklyClick?.let { cb -> { cb("Claude · Weekly", it, account.claudeWeekly) } },
                        modifier = Modifier.weight(1f)
                    )
                }
            } else {
                // Row 1: Gemini (5h in left, Weekly in right)
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    QuotaMetricCell(
                        title = "Gemini · 5h",
                        bucket = account.gemini5h,
                        tier = account.subscriptionTier,
                        showPaceCursor = showWeeklyPaceCursor,
                        isCurrentAccount = isCurrent,
                        isSelected = isCurrent && resolvedSelectedKind == QuotaBucketKind.GEMINI_5H,
                        onSelect = onSelectQuotaBucket?.let { cb -> { cb(QuotaBucketKind.GEMINI_5H) } },
                        onWeeklyClick = onWeeklyClick?.let { cb -> { cb("Gemini · 5h", it, account.gemini5h) } },
                        modifier = Modifier.weight(1f)
                    )
                    QuotaMetricCell(
                        title = "Gemini · Weekly",
                        bucket = account.geminiWeekly,
                        tier = account.subscriptionTier,
                        showPaceCursor = showWeeklyPaceCursor,
                        isCurrentAccount = isCurrent,
                        isSelected = isCurrent && resolvedSelectedKind == QuotaBucketKind.GEMINI_WEEKLY,
                        onSelect = onSelectQuotaBucket?.let { cb -> { cb(QuotaBucketKind.GEMINI_WEEKLY) } },
                        onWeeklyClick = onWeeklyClick?.let { cb -> { cb("Gemini · Weekly", it, account.geminiWeekly) } },
                        modifier = Modifier.weight(1f)
                    )
                }

                // Row 2: Claude (5h in left, Weekly in right)
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    QuotaMetricCell(
                        title = "Claude · 5h",
                        bucket = account.claude5h,
                        tier = account.subscriptionTier,
                        showPaceCursor = showWeeklyPaceCursor,
                        isCurrentAccount = isCurrent,
                        isSelected = isCurrent && resolvedSelectedKind == QuotaBucketKind.CLAUDE_5H,
                        onSelect = onSelectQuotaBucket?.let { cb -> { cb(QuotaBucketKind.CLAUDE_5H) } },
                        onWeeklyClick = onWeeklyClick?.let { cb -> { cb("Claude · 5h", it, account.claude5h) } },
                        modifier = Modifier.weight(1f)
                    )
                    QuotaMetricCell(
                        title = "Claude · Weekly",
                        bucket = account.claudeWeekly,
                        tier = account.subscriptionTier,
                        showPaceCursor = showWeeklyPaceCursor,
                        isCurrentAccount = isCurrent,
                        isSelected = isCurrent && resolvedSelectedKind == QuotaBucketKind.CLAUDE_WEEKLY,
                        onSelect = onSelectQuotaBucket?.let { cb -> { cb(QuotaBucketKind.CLAUDE_WEEKLY) } },
                        onWeeklyClick = onWeeklyClick?.let { cb -> { cb("Claude · Weekly", it, account.claudeWeekly) } },
                        modifier = Modifier.weight(1f)
                    )
                }
            }
        }

        val activeResets = account.activeBankedResets
        if (activeResets.isNotEmpty()) {
            HorizontalDivider(color = colors.separator.copy(alpha = 0.25f), thickness = 0.5.dp)
            if (isCurrent && onTapUseBankedReset != null) {
                BankedResetsVaultSection(
                    resets = activeResets,
                    isClaiming = isClaimingBankedReset,
                    onTapUseReset = onTapUseBankedReset
                )
            } else {
                BankedResetsReadOnlySection(resets = activeResets)
            }
        }
    }
}

@Composable
internal fun BankedResetsVaultSection(
    resets: List<com.antigravity.mobile.data.model.BankedQuotaReset>,
    isClaiming: Boolean,
    onTapUseReset: (com.antigravity.mobile.data.model.BankedQuotaReset, Int) -> Unit
) {
    val colors = AntigravityTheme.colors
    val isDark = colors.isDark
    val density = LocalDensity.current.density
    val totalCount = remember(resets) { resets.sumOf { it.remainingCount.coerceAtLeast(0) } }
    val nextClaimable = remember(resets) { resets.firstOrNull { it.effectiveClaimable } }
    val highlightId = nextClaimable?.resetId ?: resets.firstOrNull()?.resetId.orEmpty()
    val vaultKey = if (nextClaimable != null) "claim:${nextClaimable.resetId}" else "__locked__"
    val isSoonAccent = nextClaimable?.isExpiringSoon == true

    val accentColor = when {
        isSoonAccent -> if (isDark) Color(0xFFF59E0B) else Color(0xFFD97706)
        else -> if (isDark) Color(0xFF14B8A6) else Color(0xFF0D9488)
    }
    val amberWarn = if (isDark) Color(0xFFF59E0B) else Color(0xFFD97706)

    val ineligibleNote = remember(resets, nextClaimable) {
        if (nextClaimable != null) null
        else {
            val first = resets.firstOrNull()
            when {
                first?.isUsageBelowThreshold == true -> "当前覆盖额度已满 100%，暂无需重置".loc
                first?.isPlanManagerOnly == true -> "仅 Google One 家庭组管理员可核销重置券".loc
                else -> "当前暂不可使用重置券".loc
            }
        }
    }

    var isOpen by remember(vaultKey) { mutableStateOf(false) }
    var handleSpun by remember(vaultKey) { mutableStateOf(false) }
    var coinPopped by remember(vaultKey) { mutableStateOf(false) }

    LaunchedEffect(vaultKey, nextClaimable != null) {
        if (nextClaimable != null) {
            kotlinx.coroutines.delay(420L)
            handleSpun = true
            kotlinx.coroutines.delay(220L)
            isOpen = true
            kotlinx.coroutines.delay(280L)
            coinPopped = true
        } else {
            coinPopped = false
            isOpen = false
            handleSpun = false
        }
    }

    val handleDeg by animateFloatAsState(
        targetValue = if (handleSpun) -210f else 0f,
        animationSpec = tween(durationMillis = 520, easing = FastOutSlowInEasing),
        label = "vaultHandleDeg"
    )
    val doorDeg by animateFloatAsState(
        targetValue = if (isOpen) -112f else 0f,
        animationSpec = spring(dampingRatio = 0.72f, stiffness = Spring.StiffnessLow),
        label = "vaultDoorDeg"
    )
    val stageShiftX by animateFloatAsState(
        targetValue = if (isOpen) 10f else 0f,
        animationSpec = spring(dampingRatio = 0.76f, stiffness = Spring.StiffnessLow),
        label = "vaultStageShiftX"
    )
    val coinScale by animateFloatAsState(
        targetValue = if (coinPopped) 1.08f else 0.54f,
        animationSpec = spring(dampingRatio = 0.62f, stiffness = Spring.StiffnessMediumLow),
        label = "vaultCoinScale"
    )
    val coin2Scale by animateFloatAsState(
        targetValue = if (coinPopped) 0.56f else 0.42f,
        animationSpec = spring(dampingRatio = 0.70f, stiffness = Spring.StiffnessMediumLow),
        label = "vaultCoin2Scale"
    )
    val glowAlpha by animateFloatAsState(
        targetValue = if (isOpen) 0.28f else 0f,
        animationSpec = tween(durationMillis = 480),
        label = "vaultGlowAlpha"
    )
    val infiniteTransition = rememberInfiniteTransition(label = "vaultFloat")
    val floatOffset by infiniteTransition.animateFloat(
        initialValue = 0f,
        targetValue = -3.2f,
        animationSpec = infiniteRepeatable(
            animation = tween(1700, easing = FastOutSlowInEasing),
            repeatMode = RepeatMode.Reverse
        ),
        label = "vaultCoinFloat"
    )
    val starPulse by infiniteTransition.animateFloat(
        initialValue = 0.25f,
        targetValue = 1.0f,
        animationSpec = infiniteRepeatable(
            animation = tween(1700, easing = FastOutSlowInEasing),
            repeatMode = RepeatMode.Reverse
        ),
        label = "vaultStarPulse"
    )

    val doorFill = if (isDark) Color(0xFF242730) else Color(0xFFECEFF4)
    val doorStroke = colors.textPrimary.copy(alpha = if (isDark) 0.24f else 0.22f)
    val insideFill = if (isDark) Color(0xFF12151C) else Color(0xFFD2DAE2)
    val deepFill = if (isDark) Color(0xFF0C0F16) else Color(0xFFC2CCD7)
    val plateFill = colors.surface
    val cardBorder = if (nextClaimable != null) {
        accentColor.copy(alpha = if (isDark) 0.36f else 0.30f)
    } else {
        colors.border
    }

    Column(
        modifier = Modifier.fillMaxWidth(),
        verticalArrangement = Arrangement.spacedBy(7.dp)
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Text(
                text = "额度重置保险库".loc,
                color = colors.textPrimary,
                fontSize = 12.5.sp,
                fontWeight = FontWeight.SemiBold,
                style = CompactTextStyle
            )
            Text(
                text = "优先消耗最早过期".loc,
                color = colors.textMuted,
                fontSize = 11.sp,
                style = CompactTextStyle
            )
        }

        Column(
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(12.dp))
                .background(colors.surfaceVariant.copy(alpha = if (isDark) 0.88f else 0.62f))
                .border(0.8.dp, cardBorder, RoundedCornerShape(12.dp))
        ) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(10.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(14.dp)
            ) {
                // Interactive 3D Vault Stage (144x128 dp)
                Box(
                    modifier = Modifier
                        .width(144.dp)
                        .height(128.dp)
                        .clip(RoundedCornerShape(10.dp))
                        .background(accentColor.copy(alpha = if (isDark) 0.16f else 0.12f))
                        .clickable {
                            val next = !isOpen
                            isOpen = next
                            handleSpun = next
                            coinPopped = next
                        },
                    contentAlignment = Alignment.Center
                ) {
                    Box(
                        modifier = Modifier
                            .size(116.dp)
                            .graphicsLayer { translationX = stageShiftX * density },
                        contentAlignment = Alignment.Center
                    ) {
                        // Vault body, hinges, depth, interior & glow
                        Canvas(modifier = Modifier.fillMaxSize()) {
                            val cx = size.width / 2f
                            val cy = size.height / 2f
                            val r = size.minDimension * 0.415f

                            // Hinges
                            val hingeW = 11.dp.toPx()
                            val hingeH = 14.dp.toPx()
                            drawRoundRect(
                                color = doorFill,
                                topLeft = Offset(cx - r - hingeW * 0.62f, cy - r * 0.46f - hingeH / 2f),
                                size = Size(hingeW, hingeH),
                                cornerRadius = androidx.compose.ui.geometry.CornerRadius(3.dp.toPx())
                            )
                            drawRoundRect(
                                color = doorFill,
                                topLeft = Offset(cx - r - hingeW * 0.62f, cy + r * 0.46f - hingeH / 2f),
                                size = Size(hingeW, hingeH),
                                cornerRadius = androidx.compose.ui.geometry.CornerRadius(3.dp.toPx())
                            )

                            // Shadow depth + outer frame + chamber interior + glow
                            drawCircle(color = Color.Black.copy(alpha = if (isDark) 0.45f else 0.14f), radius = r, center = Offset(cx + 3.dp.toPx(), cy + 3.dp.toPx()))
                            drawCircle(color = doorFill, radius = r, center = Offset(cx, cy))
                            drawCircle(color = doorStroke, radius = r, center = Offset(cx, cy), style = Stroke(width = 1.4.dp.toPx()))
                            drawCircle(color = insideFill, radius = r * 0.80f, center = Offset(cx, cy))
                            drawCircle(color = deepFill, radius = r * 0.60f, center = Offset(cx, cy))
                            if (glowAlpha > 0.01f) {
                                drawCircle(color = accentColor.copy(alpha = glowAlpha), radius = r * 0.78f, center = Offset(cx, cy))
                            }
                        }

                        // Secondary coin when count > 1
                        if (totalCount > 1) {
                            Box(
                                modifier = Modifier
                                    .size(50.dp)
                                    .graphicsLayer {
                                        scaleX = coin2Scale
                                        scaleY = coin2Scale
                                        translationX = (if (coinPopped) 16f else 8f) * density
                                        translationY = (if (coinPopped) -14f else -8f) * density
                                        alpha = if (coinPopped) 0.72f else 0.45f
                                    }
                                    .clip(CircleShape)
                                    .background(accentColor.copy(alpha = 0.85f))
                                    .border(1.5.dp, Color.White.copy(alpha = 0.35f), CircleShape)
                            )
                        }

                        // Primary floating 100% coin
                        Box(
                            modifier = Modifier
                                .size(50.dp)
                                .graphicsLayer {
                                    scaleX = coinScale
                                    scaleY = coinScale
                                    translationY = (if (coinPopped) floatOffset else 3f) * density
                                    alpha = if (coinPopped) 1f else 0.58f
                                }
                                .clip(CircleShape)
                                .background(accentColor)
                                .border(2.dp, Color.White.copy(alpha = 0.42f), CircleShape),
                            contentAlignment = Alignment.Center
                        ) {
                            CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
                                Row(verticalAlignment = Alignment.Bottom) {
                                    Text(
                                        text = "100",
                                        color = Color.White,
                                        fontSize = 13.sp,
                                        fontWeight = FontWeight.Bold,
                                        style = CompactTextStyle
                                    )
                                    Text(
                                        text = "%",
                                        color = Color.White,
                                        fontSize = 8.5.sp,
                                        fontWeight = FontWeight.Bold,
                                        style = CompactTextStyle,
                                        modifier = Modifier.padding(bottom = 1.dp)
                                    )
                                }
                            }
                        }

                        // 3D swinging door layer
                        Canvas(
                            modifier = Modifier
                                .fillMaxSize()
                                .graphicsLayer {
                                    rotationY = doorDeg
                                    cameraDistance = 12f * density
                                    transformOrigin = TransformOrigin(0.09f, 0.5f)
                                }
                        ) {
                            val cx = size.width / 2f
                            val cy = size.height / 2f
                            val r = size.minDimension * 0.415f

                            // 3D door rim shadow + front face
                            drawCircle(color = colors.textPrimary.copy(alpha = if (isDark) 0.10f else 0.16f), radius = r, center = Offset(cx + 2.dp.toPx(), cy + 1.5.dp.toPx()))
                            drawCircle(color = doorFill, radius = r, center = Offset(cx, cy))
                            drawCircle(color = doorStroke, radius = r, center = Offset(cx, cy), style = Stroke(width = 1.4.dp.toPx()))

                            // 8 bolts
                            val boltR = r * 0.86f
                            for (i in 0 until 8) {
                                val rad = Math.toRadians(i * 45.0)
                                val bx = cx + (kotlin.math.cos(rad) * boltR).toFloat()
                                val by = cy + (kotlin.math.sin(rad) * boltR).toFloat()
                                drawCircle(color = colors.textPrimary.copy(alpha = 0.30f), radius = 2.2.dp.toPx(), center = Offset(bx, by))
                            }

                            // Inner plate + dial ticks + accent meter ring
                            drawCircle(color = plateFill, radius = r * 0.71f, center = Offset(cx, cy))
                            drawCircle(color = colors.textPrimary.copy(alpha = 0.14f), radius = r * 0.71f, center = Offset(cx, cy), style = Stroke(width = 1.dp.toPx()))
                            drawCircle(
                                color = colors.textPrimary.copy(alpha = 0.32f),
                                radius = r * 0.62f,
                                center = Offset(cx, cy),
                                style = Stroke(
                                    width = 3.dp.toPx(),
                                    pathEffect = PathEffect.dashPathEffect(floatArrayOf(1.4.dp.toPx(), 7.8.dp.toPx()), 0f)
                                )
                            )
                            drawCircle(color = accentColor, radius = r * 0.45f, center = Offset(cx, cy), style = Stroke(width = 6.dp.toPx()))

                            // 3-spoke rotating handle wheel
                            rotate(degrees = handleDeg, pivot = Offset(cx, cy)) {
                                val spokeLen = r * 0.28f
                                for (s in 0 until 3) {
                                    val rad = Math.toRadians(-90.0 + s * 120.0)
                                    val sx = cx + (kotlin.math.cos(rad) * spokeLen).toFloat()
                                    val sy = cy + (kotlin.math.sin(rad) * spokeLen).toFloat()
                                    drawLine(
                                        color = colors.textPrimary.copy(alpha = 0.82f),
                                        start = Offset(cx, cy),
                                        end = Offset(sx, sy),
                                        strokeWidth = 3.dp.toPx(),
                                        cap = StrokeCap.Round
                                    )
                                }
                                drawCircle(color = colors.textPrimary.copy(alpha = 0.86f), radius = 4.5.dp.toPx(), center = Offset(cx, cy))
                            }
                        }

                        // Twinkling 4-point sparkles when opened
                        if (coinPopped) {
                            Canvas(modifier = Modifier.fillMaxSize()) {
                                fun drawSparkle(center: Offset, rad: Float, a: Float) {
                                    val p = Path().apply {
                                        moveTo(center.x, center.y - rad)
                                        lineTo(center.x + rad * 0.28f, center.y - rad * 0.28f)
                                        lineTo(center.x + rad, center.y)
                                        lineTo(center.x + rad * 0.28f, center.y + rad * 0.28f)
                                        lineTo(center.x, center.y + rad)
                                        lineTo(center.x - rad * 0.28f, center.y + rad * 0.28f)
                                        lineTo(center.x - rad, center.y)
                                        lineTo(center.x - rad * 0.28f, center.y - rad * 0.28f)
                                        close()
                                    }
                                    drawPath(p, color = accentColor.copy(alpha = a))
                                }
                                drawSparkle(Offset(size.width * 0.86f, size.height * 0.16f), 5.dp.toPx(), starPulse)
                                drawSparkle(Offset(size.width * 0.92f, size.height * 0.74f), 3.8.dp.toPx(), 1.2f - starPulse)
                                drawSparkle(Offset(size.width * 0.16f, size.height * 0.84f), 4.2.dp.toPx(), starPulse * 0.9f)
                            }
                        }
                    }
                }

                // Right column: Big tabular count + primary Use reset button
                Column(
                    modifier = Modifier.weight(1f),
                    verticalArrangement = Arrangement.Center,
                    horizontalAlignment = Alignment.Start
                ) {
                    Text(
                        text = "$totalCount",
                        color = colors.textPrimary,
                        fontSize = 38.sp,
                        lineHeight = 40.sp,
                        fontWeight = FontWeight.SemiBold,
                        style = CompactTextStyle.copy(fontFeatureSettings = "tnum")
                    )
                    Text(
                        text = "可用".loc,
                        color = colors.textMuted,
                        fontSize = 12.sp,
                        style = CompactTextStyle,
                        modifier = Modifier.padding(top = 2.dp, bottom = 12.dp)
                    )
                    Button(
                        onClick = {
                            nextClaimable?.let { onTapUseReset(it, totalCount) }
                        },
                        enabled = nextClaimable != null && !isClaiming,
                        colors = ButtonDefaults.buttonColors(
                            containerColor = accentColor,
                            contentColor = Color.White,
                            disabledContainerColor = accentColor.copy(alpha = 0.42f),
                            disabledContentColor = Color.White.copy(alpha = 0.85f)
                        ),
                        shape = RoundedCornerShape(8.dp),
                        contentPadding = PaddingValues(horizontal = 14.dp, vertical = 6.dp),
                        modifier = Modifier.height(34.dp)
                    ) {
                        if (isClaiming) {
                            CircularProgressIndicator(
                                color = Color.White,
                                strokeWidth = 1.8.dp,
                                modifier = Modifier.size(13.dp)
                            )
                            Spacer(modifier = Modifier.width(5.dp))
                        }
                        Text(
                            text = if (isClaiming) "重置中...".loc else "使用重置".loc,
                            fontSize = 12.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1
                        )
                    }
                }
            }

            if (ineligibleNote != null) {
                HorizontalDivider(color = colors.separator.copy(alpha = 0.25f), thickness = 0.5.dp)
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 11.dp, vertical = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Icon(
                        imageVector = Icons.Default.Info,
                        contentDescription = null,
                        tint = colors.textMuted,
                        modifier = Modifier.size(14.dp)
                    )
                    Text(
                        text = ineligibleNote,
                        color = colors.textMuted,
                        fontSize = 12.sp,
                        lineHeight = 16.sp
                    )
                }
            }

            HorizontalDivider(color = colors.separator.copy(alpha = 0.25f), thickness = 0.5.dp)

            resets.forEachIndexed { idx, card ->
                if (idx > 0) {
                    HorizontalDivider(color = colors.separator.copy(alpha = 0.20f), thickness = 0.5.dp)
                }
                val isNext = card.resetId == highlightId
                val longExp = card.formattedExpireMmDd?.let { mmdd ->
                    if (card.isExpired) "已过期".loc
                    else "%1\$s 过期（剩 %2\$d 天）".loc(mmdd, card.expireDaysLeft ?: 0)
                }
                val descParts = listOfNotNull(card.formattedBuckets, longExp)
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .background(
                            if (isNext && coinPopped) accentColor.copy(alpha = 0.05f) else Color.Transparent
                        )
                        .padding(horizontal = 11.dp, vertical = 8.dp),
                    verticalArrangement = Arrangement.spacedBy(2.dp)
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Text(
                            text = card.resolvedTitle,
                            color = colors.textPrimary,
                            fontSize = 12.5.sp,
                            lineHeight = 16.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f)
                        )
                        if (card.remainingCount > 1) {
                            Spacer(modifier = Modifier.width(6.dp))
                            Text(
                                text = "剩 %d 张".loc(card.remainingCount),
                                color = colors.textPrimary,
                                fontSize = 10.5.sp,
                                fontWeight = FontWeight.SemiBold,
                                style = CompactTextStyle,
                                modifier = Modifier
                                    .clip(RoundedCornerShape(999.dp))
                                    .background(colors.textSecondary.copy(alpha = if (isDark) 0.18f else 0.12f))
                                    .padding(horizontal = 7.dp, vertical = 2.dp)
                            )
                        }
                    }
                    if (descParts.isNotEmpty()) {
                        Text(
                            text = descParts.joinToString(" · "),
                            color = if (card.isExpiringSoon) amberWarn else colors.textMuted,
                            fontSize = 11.5.sp,
                            lineHeight = 15.sp,
                            fontWeight = if (card.isExpiringSoon) FontWeight.SemiBold else FontWeight.Normal,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }
            }
        }
    }
}

internal fun buildBankedResetTicketPath(
    size: Size,
    cornerRadiusPx: Float,
    stubWidthPx: Float,
    notchRadiusPx: Float,
    layoutDirection: LayoutDirection = LayoutDirection.Ltr
): Pair<Path, Float> {
    val w = size.width
    val h = size.height
    val r = minOf(cornerRadiusPx, w / 2f, h / 2f)
    val nr = minOf(notchRadiusPx, h / 3f)
    val minCutX = r + nr + 2f
    val maxCutX = (w - r - nr - 2f).coerceAtLeast(minCutX)
    val rawCutX = if (layoutDirection == LayoutDirection.Rtl) stubWidthPx else (w - stubWidthPx)
    val cutX = rawCutX.coerceIn(minCutX, maxCutX)

    val path = Path().apply {
        moveTo(r, 0f)
        lineTo(cutX - nr, 0f)
        arcTo(
            rect = Rect(cutX - nr, -nr, cutX + nr, nr),
            startAngleDegrees = 180f,
            sweepAngleDegrees = -180f,
            forceMoveTo = false
        )
        lineTo(w - r, 0f)
        arcTo(
            rect = Rect(w - 2f * r, 0f, w, 2f * r),
            startAngleDegrees = -90f,
            sweepAngleDegrees = 90f,
            forceMoveTo = false
        )
        lineTo(w, h - r)
        arcTo(
            rect = Rect(w - 2f * r, h - 2f * r, w, h),
            startAngleDegrees = 0f,
            sweepAngleDegrees = 90f,
            forceMoveTo = false
        )
        lineTo(cutX + nr, h)
        arcTo(
            rect = Rect(cutX - nr, h - nr, cutX + nr, h + nr),
            startAngleDegrees = 0f,
            sweepAngleDegrees = -180f,
            forceMoveTo = false
        )
        lineTo(r, h)
        arcTo(
            rect = Rect(0f, h - 2f * r, 2f * r, h),
            startAngleDegrees = 90f,
            sweepAngleDegrees = 90f,
            forceMoveTo = false
        )
        lineTo(0f, r)
        arcTo(
            rect = Rect(0f, 0f, 2f * r, 2f * r),
            startAngleDegrees = 180f,
            sweepAngleDegrees = 90f,
            forceMoveTo = false
        )
        close()
    }
    return path to cutX
}

internal class BankedResetTicketShape(
    private val cornerRadius: Dp,
    private val stubWidth: Dp,
    private val notchRadius: Dp
) : Shape {
    override fun createOutline(
        size: Size,
        layoutDirection: LayoutDirection,
        density: Density
    ): Outline = with(density) {
        val (path, _) = buildBankedResetTicketPath(
            size = size,
            cornerRadiusPx = cornerRadius.toPx(),
            stubWidthPx = stubWidth.toPx(),
            notchRadiusPx = notchRadius.toPx(),
            layoutDirection = layoutDirection
        )
        Outline.Generic(path)
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun BankedResetsReadOnlySection(
    resets: List<com.antigravity.mobile.data.model.BankedQuotaReset>
) {
    val colors = AntigravityTheme.colors
    val isDark = colors.isDark
    val tealAccent = if (isDark) Color(0xFF14B8A6) else Color(0xFF0D9488)
    val amberWarn = if (isDark) Color(0xFFF59E0B) else Color(0xFFD97706)
    val pillBg = colors.textSecondary.copy(alpha = if (isDark) 0.16f else 0.12f)
    val stubWidth = 80.dp
    val cornerRadius = 10.dp
    val notchRadius = 5.dp
    val ticketShape = remember(cornerRadius, stubWidth, notchRadius) {
        BankedResetTicketShape(cornerRadius, stubWidth, notchRadius)
    }

    Column(
        modifier = Modifier.fillMaxWidth(),
        verticalArrangement = Arrangement.spacedBy(6.dp)
    ) {
        resets.forEach { card ->
            val isReady = card.effectiveClaimable
            val isReadySoon = isReady && card.isExpiringSoon
            val stubAccent = when {
                isReadySoon -> amberWarn
                isReady -> tealAccent
                else -> colors.textSecondary
            }
            val stubFill = when {
                isReadySoon -> amberWarn.copy(alpha = if (isDark) 0.15f else 0.12f)
                isReady -> tealAccent.copy(alpha = if (isDark) 0.15f else 0.11f)
                else -> Color.Transparent
            }
            val borderColor = when {
                isReadySoon -> amberWarn.copy(alpha = if (isDark) 0.44f else 0.40f)
                isReady -> tealAccent.copy(alpha = if (isDark) 0.38f else 0.34f)
                else -> colors.border
            }
            val dashColor = when {
                isReadySoon -> amberWarn.copy(alpha = 0.45f)
                isReady -> tealAccent.copy(alpha = if (isDark) 0.42f else 0.36f)
                else -> colors.textSecondary.copy(alpha = 0.24f)
            }
            val borderWidthDp = if (isReady) 0.9.dp else 0.6.dp
            val pills = card.scopePills
            val expireText = card.formattedExpireMmDd?.let { mmdd ->
                if (card.isExpiringSoon) "%s 临期".loc(mmdd) else "%s 过期".loc(mmdd)
            }
            val statusText = when {
                card.isExpired -> "已过期".loc
                isReady -> "可核销".loc
                card.isUsageBelowThreshold -> "未达阈值".loc
                card.isPlanManagerOnly -> "仅方案管理员".loc
                else -> "暂不可用".loc
            }

            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(IntrinsicSize.Min)
                    .clip(ticketShape)
                    .background(colors.surfaceVariant.copy(alpha = if (isDark) 0.85f else 0.58f))
                    .drawWithContent {
                        drawContent()
                        val nrPx = minOf(notchRadius.toPx(), size.height / 3f)
                        val (borderPath, cutX) = buildBankedResetTicketPath(
                            size = size,
                            cornerRadiusPx = cornerRadius.toPx(),
                            stubWidthPx = stubWidth.toPx(),
                            notchRadiusPx = notchRadius.toPx(),
                            layoutDirection = layoutDirection
                        )
                        val dashStartY = nrPx + 1.dp.toPx()
                        val dashEndY = (size.height - nrPx - 1.dp.toPx()).coerceAtLeast(dashStartY)
                        drawLine(
                            color = dashColor,
                            start = Offset(cutX, dashStartY),
                            end = Offset(cutX, dashEndY),
                            strokeWidth = 1.dp.toPx(),
                            pathEffect = PathEffect.dashPathEffect(
                                floatArrayOf(3.dp.toPx(), 2.5.dp.toPx()),
                                0f
                            )
                        )
                        drawPath(
                            path = borderPath,
                            color = borderColor,
                            style = Stroke(width = borderWidthDp.toPx())
                        )
                    },
                verticalAlignment = Alignment.CenterVertically
            ) {
                Column(
                    modifier = Modifier
                        .weight(1f)
                        .padding(start = 11.dp, end = 10.dp, top = 8.dp, bottom = 8.dp),
                    verticalArrangement = Arrangement.spacedBy(4.dp)
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Text(
                            text = card.resolvedTitle,
                            color = colors.textPrimary,
                            fontSize = 12.5.sp,
                            lineHeight = 15.sp,
                            fontWeight = FontWeight.SemiBold,
                            style = CompactTextStyle,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f)
                        )
                        if (expireText != null) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(2.5.dp)
                            ) {
                                if (card.isExpiringSoon) {
                                    Icon(
                                        imageVector = Icons.Default.Schedule,
                                        contentDescription = null,
                                        tint = amberWarn,
                                        modifier = Modifier.size(10.dp)
                                    )
                                }
                                Text(
                                    text = expireText,
                                    color = if (card.isExpiringSoon) amberWarn else colors.textSecondary,
                                    fontSize = 10.sp,
                                    lineHeight = 12.sp,
                                    fontWeight = if (card.isExpiringSoon) FontWeight.Bold else FontWeight.Medium,
                                    style = CompactTextStyle,
                                    maxLines = 1,
                                    softWrap = false
                                )
                            }
                        }
                    }

                    if (pills.isNotEmpty()) {
                        FlowRow(
                            horizontalArrangement = Arrangement.spacedBy(4.dp),
                            verticalArrangement = Arrangement.spacedBy(3.dp)
                        ) {
                            pills.forEachIndexed { idx, pill ->
                                Box(
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(4.dp))
                                        .background(pillBg)
                                        .padding(horizontal = 6.dp, vertical = 1.5.dp)
                                ) {
                                    val pillIsRtlScript = androidx.compose.ui.platform.LocalLayoutDirection.current == LayoutDirection.Rtl &&
                                        pill.any { it in '\u0590'..'\u05FF' || it in '\u0600'..'\u06FF' }
                                    Text(
                                        text = if (pillIsRtlScript) "\u200F$pill" else pill,
                                        color = if (idx == 0) colors.textPrimary.copy(alpha = 0.86f) else colors.textSecondary,
                                        fontSize = 10.sp,
                                        lineHeight = 12.sp,
                                        fontWeight = if (idx == 0) FontWeight.SemiBold else FontWeight.Medium,
                                        style = if (pillIsRtlScript) {
                                            CompactTextStyle.copy(textDirection = androidx.compose.ui.text.style.TextDirection.Rtl)
                                        } else {
                                            CompactTextStyle
                                        },
                                        maxLines = 1,
                                        softWrap = false
                                    )
                                }
                            }
                        }
                    }
                }

                Column(
                    modifier = Modifier
                        .width(stubWidth)
                        .fillMaxHeight()
                        .background(stubFill)
                        .padding(horizontal = 4.dp, vertical = 7.dp),
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.Center
                ) {
                    androidx.compose.runtime.CompositionLocalProvider(
                        androidx.compose.ui.platform.LocalLayoutDirection provides LayoutDirection.Ltr
                    ) {
                        Text(
                            text = "×${card.remainingCount}",
                            color = stubAccent,
                            fontSize = 15.5.sp,
                            lineHeight = 17.sp,
                            fontWeight = FontWeight.ExtraBold,
                            style = CompactTextStyle,
                            maxLines = 1,
                            softWrap = false
                        )
                    }
                    Spacer(modifier = Modifier.height(2.dp))
                    val isLongStubLabel = statusText.length >= 11
                    Text(
                        text = statusText,
                        color = stubAccent,
                        fontSize = if (isLongStubLabel) 8.5.sp else 9.5.sp,
                        lineHeight = if (isLongStubLabel) 10.sp else 11.sp,
                        fontWeight = FontWeight.SemiBold,
                        style = CompactTextStyle,
                        textAlign = TextAlign.Center,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }
        }
    }
}

