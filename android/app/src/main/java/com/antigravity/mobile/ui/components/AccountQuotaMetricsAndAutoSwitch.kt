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

internal fun carbonAuroraColors(isDark: Boolean): List<Color> = if (isDark) {
    listOf(Color(0xFF38BDF8), Color(0xFF6366F1), Color(0xFF2DD4BF))
} else {
    listOf(Color(0xFF0284C7), Color(0xFF4F46E5), Color(0xFF0D9488))
}

@Composable
internal fun TierBadge(tier: String?) {
    val norm = tier?.trim()?.uppercase(Locale.US) ?: return
    val colors = AntigravityTheme.colors
    when (norm) {
        "ULTRA" -> {
            Spacer(modifier = Modifier.width(6.dp))
            Box(
                modifier = Modifier
                    .clip(RoundedCornerShape(5.dp))
                    .background(
                        Brush.linearGradient(
                            colors = listOf(
                                Color(0xFFD97706),
                                Color(0xFFF59E0B),
                                Color(0xFFEA580C)
                            )
                        )
                    )
                    .padding(horizontal = 6.dp, vertical = 2.dp),
                contentAlignment = Alignment.Center
            ) {
                Text(
                    text = "ULTRA",
                    color = Color.White,
                    fontSize = 9.5.sp,
                    lineHeight = 11.sp,
                    fontWeight = FontWeight.ExtraBold,
                    letterSpacing = 0.5.sp,
                    style = TextStyle(
                        platformStyle = CompactPlatformTextStyle,
                        shadow = Shadow(
                            color = Color(0x557C2D12),
                            offset = Offset(0f, 1f),
                            blurRadius = 1.5f
                        )
                    )
                )
            }
        }
        "PRO" -> {
            Spacer(modifier = Modifier.width(6.dp))
            Box(
                modifier = Modifier
                    .clip(RoundedCornerShape(5.dp))
                    .background(
                        Brush.linearGradient(
                            colors = listOf(Color(0xFF1D4ED8), Color(0xFF0EA5A5))
                        )
                    )
                    .padding(horizontal = 6.dp, vertical = 2.dp),
                contentAlignment = Alignment.Center
            ) {
                Text(
                    text = "PRO",
                    color = Color.White,
                    fontSize = 9.5.sp,
                    lineHeight = 11.sp,
                    fontWeight = FontWeight.Bold,
                    letterSpacing = 0.4.sp,
                    style = CompactTextStyle
                )
            }
        }
        "FREE" -> {
            Spacer(modifier = Modifier.width(6.dp))
            Box(
                modifier = Modifier
                    .clip(RoundedCornerShape(5.dp))
                    .background(colors.textSecondary.copy(alpha = 0.16f))
                    .border(0.5.dp, colors.textSecondary.copy(alpha = 0.32f), RoundedCornerShape(5.dp))
                    .padding(horizontal = 6.dp, vertical = 2.dp),
                contentAlignment = Alignment.Center
            ) {
                Text(
                    text = "FREE",
                    color = colors.textSecondary,
                    fontSize = 9.5.sp,
                    lineHeight = 11.sp,
                    fontWeight = FontWeight.Bold,
                    letterSpacing = 0.4.sp,
                    style = CompactTextStyle
                )
            }
        }
    }
}

@Composable
internal fun QuotaMetricCell(
    title: String,
    bucket: CockpitQuotaBucket?,
    isArgon: Boolean = false,
    isCarbon: Boolean = false,
    tier: String? = null,
    showPaceCursor: Boolean = true,
    isCurrentAccount: Boolean = false,
    isSelected: Boolean = false,
    onSelect: (() -> Unit)? = null,
    onWeeklyClick: ((com.antigravity.mobile.data.model.WeeklyPaceInfo) -> Unit)? = null,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val percent = bucket?.remainingPercent?.coerceIn(0.0, 100.0) ?: 0.0
    val isPaceSupported = title.contains("Weekly", ignoreCase = true) ||
        title.contains("5h", ignoreCase = true) ||
        isArgon ||
        isCarbon ||
        title.contains("Argon", ignoreCase = true) ||
        title.contains("Carbon", ignoreCase = true)
    val paceInfo = remember(bucket, title, tier) {
        if (isPaceSupported) bucket?.calculatePaceForTitle(title, tier) else null
    }
    val argonAccent = if (colors.isDark) Color(0xFFFF9F0A) else Color(0xFFD97706)
    val carbonAccent = if (colors.isDark) Color(0xFF818CF8) else Color(0xFF4F46E5)
    val carbonAuroraColors = carbonAuroraColors(colors.isDark)
    val carbonTitleColors = if (colors.isDark) {
        listOf(Color(0xFF60A5FA), Color(0xFF818CF8), Color(0xFF2DD4BF))
    } else {
        listOf(Color(0xFF2563EB), Color(0xFF4F46E5), Color(0xFF0D9488))
    }
    val isDanger = percent <= 20.0
    val color = when {
        isCarbon -> if (isDanger) colors.accentRed else carbonAccent
        isArgon -> if (isDanger) colors.accentRed else argonAccent
        percent >= 50 -> colors.accentGreen
        percent > 20 -> colors.accentOrange
        else -> colors.accentRed
    }
    val isSpecial = isArgon || isCarbon
    val cellShape = RoundedCornerShape(if (isSpecial) 10.dp else 8.dp)
    var baseModifier = when {
        isCarbon -> {
            modifier
                .clip(cellShape)
                .background(
                    Brush.linearGradient(
                        colors = listOf(
                            Color(0xFF2563EB).copy(alpha = if (colors.isDark) 0.12f else 0.08f),
                            Color(0xFF4F46E5).copy(alpha = if (colors.isDark) 0.10f else 0.07f),
                            Color(0xFF0D9488).copy(alpha = if (colors.isDark) 0.08f else 0.06f)
                        )
                    )
                )
                .border(
                    1.dp,
                    Brush.linearGradient(
                        colors = listOf(
                            Color(0xFF3B82F6).copy(alpha = if (colors.isDark) 0.45f else 0.42f),
                            Color(0xFF6366F1).copy(alpha = if (colors.isDark) 0.42f else 0.38f),
                            Color(0xFF14B8A6).copy(alpha = if (colors.isDark) 0.38f else 0.36f)
                        )
                    ),
                    cellShape
                )
                .padding(horizontal = 11.dp, vertical = 10.dp)
        }
        isArgon -> {
            modifier
                .clip(cellShape)
                .background(
                    Brush.linearGradient(
                        colors = listOf(
                            Color(0xFFFF9F0A).copy(alpha = if (colors.isDark) 0.13f else 0.11f),
                            Color(0xFFF97316).copy(alpha = if (colors.isDark) 0.06f else 0.05f)
                        )
                    )
                )
                .border(
                    1.dp,
                    Brush.linearGradient(
                        colors = listOf(
                            Color(0xFFFFCA28).copy(alpha = if (colors.isDark) 0.42f else 0.48f),
                            Color(0xFFFF9F0A).copy(alpha = if (colors.isDark) 0.22f else 0.28f)
                        )
                    ),
                    cellShape
                )
                .padding(horizontal = 11.dp, vertical = 10.dp)
        }
        else -> {
            val cellMod = modifier
                .clip(cellShape)
                .background(colors.surfaceVariant.copy(alpha = if (colors.isDark) 0.85f else 0.55f))
                .let { mod ->
                    if (isSelected) {
                        mod.border(1.5.dp, colors.accentBlue.copy(alpha = if (colors.isDark) 0.85f else 0.75f), cellShape)
                    } else {
                        mod
                    }
                }
            cellMod.padding(horizontal = 9.dp, vertical = 9.5.dp)
        }
    }

    if (isCurrentAccount && !isSelected && onSelect != null) {
        baseModifier = baseModifier.clickable { onSelect() }
    } else if (isPaceSupported && paceInfo != null && onWeeklyClick != null) {
        baseModifier = baseModifier.clickable { onWeeklyClick(paceInfo) }
    }

    val cardDensity = LocalDensity.current
    val isLargeFontCard = cardDensity.fontScale >= 1.35f

    Column(
        modifier = baseModifier,
        verticalArrangement = Arrangement.spacedBy(if (isSpecial) 5.5.dp else 5.dp)
    ) {
        val displayTitle = L10n.localizeQuotaTitle(title)
        val renderTitle: @Composable () -> Unit = {
            if (isCarbon) {
                Text(
                    text = buildAnnotatedString {
                        withStyle(SpanStyle(brush = Brush.horizontalGradient(carbonTitleColors))) {
                            append(displayTitle)
                        }
                    },
                    fontSize = 11.5.sp,
                    lineHeight = 13.sp,
                    fontWeight = FontWeight.SemiBold,
                    style = CompactTextStyle,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            } else {
                Text(
                    text = displayTitle,
                    color = if (isArgon) argonAccent else colors.textSecondary,
                    fontSize = if (isSpecial) 11.5.sp else 11.sp,
                    lineHeight = 13.sp,
                    fontWeight = if (isSpecial) FontWeight.SemiBold else FontWeight.Medium,
                    style = CompactTextStyle,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }
        }
        if (isLargeFontCard) {
            Column(
                modifier = Modifier.fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(2.dp)
            ) {
                renderTitle()
                Text(
                    text = L10n.formatPercent(percent, decimals = 1),
                    color = color,
                    fontSize = 12.sp,
                    lineHeight = 14.sp,
                    fontWeight = FontWeight.Bold,
                    fontFamily = FontFamily.Monospace,
                    style = CompactTextStyle,
                    maxLines = 1,
                    softWrap = false
                )
            }
        } else {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(5.dp),
                    modifier = Modifier.weight(1f, fill = false)
                ) {
                    renderTitle()
                }
                Spacer(modifier = Modifier.width(6.dp))
                Text(
                    text = L10n.formatPercent(percent, decimals = 1),
                    color = color,
                    fontSize = 12.sp,
                    lineHeight = 13.sp,
                    fontWeight = FontWeight.Bold,
                    fontFamily = FontFamily.Monospace,
                    style = CompactTextStyle,
                    maxLines = 1,
                    softWrap = false
                )
            }
        }

        // Mini progress bar with quota pace cursor (strict LTR fill & pace needle)
        val hasCursor = isPaceSupported && showPaceCursor && paceInfo != null
        androidx.compose.runtime.CompositionLocalProvider(
            androidx.compose.ui.platform.LocalLayoutDirection provides LayoutDirection.Ltr
        ) {
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .height(if (hasCursor) 7.5.dp else 4.5.dp),
            contentAlignment = Alignment.CenterStart
        ) {
            // Track base
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(4.5.dp)
                    .clip(CircleShape)
                    .background(
                        when {
                            isCarbon -> Color(0xFF6366F1).copy(alpha = if (colors.isDark) 0.18f else 0.14f)
                            isArgon -> Color(0xFFFF9F0A).copy(alpha = if (colors.isDark) 0.16f else 0.18f)
                            else -> colors.border.copy(alpha = 0.5f)
                        }
                    )
            ) {
                val fillModifier = Modifier
                    .fillMaxWidth(fraction = (percent / 100.0).toFloat().coerceIn(0f, 1f))
                    .fillMaxHeight()
                    .clip(CircleShape)
                Box(
                    modifier = when {
                        isCarbon && !isDanger -> {
                            fillModifier.background(Brush.horizontalGradient(colors = carbonAuroraColors))
                        }
                        isArgon && !isDanger -> {
                            fillModifier.background(
                                Brush.horizontalGradient(
                                    colors = listOf(Color(0xFFFF9F0A), Color(0xFFFFD60A))
                                )
                            )
                        }
                        else -> {
                            fillModifier.background(color)
                        }
                    }
                )
            }

            // Vertical Pace Cursor Needle (drawn directly on Canvas to avoid per-cell BoxWithConstraints subcomposition)
            if (hasCursor) {
                val expectedFrac = (paceInfo.expectedRemainingPercent / 100.0).toFloat().coerceIn(0f, 1f)
                val needleColor = if (paceInfo.isOverPacing) Color(0xFFFF9F0A) else Color.White.copy(alpha = 0.92f)
                androidx.compose.foundation.Canvas(
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(7.5.dp)
                ) {
                    val needleW = 1.5.dp.toPx()
                    val needleH = 7.5.dp.toPx()
                    val radius = 0.75.dp.toPx()
                    val x = (size.width * expectedFrac - needleW / 2f)
                        .coerceIn(0f, (size.width - needleW).coerceAtLeast(0f))
                    drawRoundRect(
                        color = needleColor,
                        topLeft = Offset(x, 0f),
                        size = Size(needleW, needleH),
                        cornerRadius = androidx.compose.ui.geometry.CornerRadius(radius, radius)
                    )
                }
            }
        }
        }

        // Countdown & reset description
        val rawDisplayText = bucket?.resetCountdownDisplay?.takeIf { it.isNotBlank() } ?: "配额充足".loc
        val isRtlCountdown = androidx.compose.ui.platform.LocalLayoutDirection.current == LayoutDirection.Rtl
        val displayText = if (isRtlCountdown && rawDisplayText.contains("(")) {
            rawDisplayText.replace(Regex("""\((\d{2}/\d{2}\s+\d{2}:\d{2})\)"""), "(\u2066$1\u2069)")
        } else {
            rawDisplayText
        }
        com.antigravity.mobile.ui.theme.ProvideCappedFontScale(1.45f) {
            Text(
                text = displayText,
                color = if (rawDisplayText == "配额充足".loc) colors.textMuted.copy(alpha = 0.7f) else colors.textSecondary,
                fontSize = 9.5.sp,
                lineHeight = 11.5.sp,
                style = CompactTextStyle,
                maxLines = if (isLargeFontCard) 2 else 1,
                overflow = TextOverflow.Ellipsis
            )
        }
    }
}

@Composable
internal fun WeeklyPaceDetailDialog(
    title: String,
    info: com.antigravity.mobile.data.model.WeeklyPaceInfo,
    bucket: CockpitQuotaBucket? = null,
    onDismiss: () -> Unit
) {
    val colors = AntigravityTheme.colors
    AlertDialog(
        onDismissRequest = onDismiss,
        title = {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Box(
                    modifier = Modifier
                        .size(10.dp)
                        .clip(CircleShape)
                        .background(if (info.isOverPacing) Color(0xFFFF9F0A) else colors.accentGreen)
                )
                Text(
                    text = "${L10n.localizeQuotaTitle(title)} 消耗节奏分析".loc,
                    fontSize = 17.sp,
                    fontWeight = FontWeight.Bold,
                    color = colors.textPrimary
                )
            }
        },
        text = {
            Column(
                modifier = Modifier.fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(12.dp)
            ) {
                // 状态卡片
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(10.dp))
                        .background(
                            if (info.isOverPacing) Color(0xFFFF9F0A).copy(alpha = 0.12f)
                            else colors.accentGreen.copy(alpha = 0.12f)
                        )
                        .border(
                            1.dp,
                            if (info.isOverPacing) Color(0xFFFF9F0A).copy(alpha = 0.35f)
                            else colors.accentGreen.copy(alpha = 0.35f),
                            RoundedCornerShape(10.dp)
                        )
                        .padding(12.dp)
                ) {
                    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                        Text(
                            text = if (info.isOverPacing) "⚠️ 消耗偏快 (超速透支)".loc else "✅ 节奏健康 (额度充裕)".loc,
                            fontSize = 14.sp,
                            fontWeight = FontWeight.Bold,
                            color = if (info.isOverPacing) Color(0xFFFF9F0A) else colors.accentGreen
                        )
                        Text(
                            text = if (info.isOverPacing) {
                                "当前额度已消耗 ${L10n.formatPercent(info.usedPercent, decimals = 1)}，快于 ${info.windowLabel}时间匀速基准线 (${L10n.formatPercent(info.expectedUsedPercent, decimals = 1)})。若保持此速率可能在周期结束前提前耗尽。".loc
                            } else {
                                "当前额度已消耗 ${L10n.formatPercent(info.usedPercent, decimals = 1)}，低于或符合 ${info.windowLabel}时间匀速基准线 (${L10n.formatPercent(info.expectedUsedPercent, decimals = 1)})。剩余额度充足，无需担心断粮。".loc
                            },
                            fontSize = 12.sp,
                            lineHeight = 16.sp,
                            color = colors.textSecondary
                        )
                    }
                }

                // 数值对比明细表
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(10.dp))
                        .background(colors.surfaceVariant.copy(alpha = 0.6f))
                        .padding(12.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    PaceDetailRow("当前实际剩余".loc, L10n.formatPercent(info.actualRemainingPercent, decimals = 1), colors.textPrimary)
                    PaceDetailRow("当前实际已用".loc, L10n.formatPercent(info.usedPercent, decimals = 1), colors.textPrimary)
                    HorizontalDivider(thickness = 0.5.dp, color = colors.border.copy(alpha = 0.4f))
                    PaceDetailRow("${info.windowLabel}匀速应剩 (游标位)".loc, L10n.formatPercent(info.expectedRemainingPercent, decimals = 1), colors.textSecondary)
                    PaceDetailRow("${info.windowLabel}匀速应耗基准".loc, L10n.formatPercent(info.expectedUsedPercent, decimals = 1), colors.textSecondary)
                    HorizontalDivider(thickness = 0.5.dp, color = colors.border.copy(alpha = 0.4f))
                    PaceDetailRow(
                        label = "节奏差值 (实际 - 理论)".loc,
                        value = (if (info.paceDeltaPercent >= 0) "+" else "-") + L10n.formatPercent(Math.abs(info.paceDeltaPercent), decimals = 1),
                        color = if (info.isOverPacing) Color(0xFFFF9F0A) else colors.accentGreen
                    )
                    PaceDetailRow("重置倒计时".loc, info.resetCountdownDisplay, colors.textSecondary)
                    if (bucket != null && (bucket.estCycleUsedTokens > 0L || bucket.estReliable)) {
                        HorizontalDivider(thickness = 0.5.dp, color = colors.border.copy(alpha = 0.4f))
                        if (bucket.estCycleUsedTokens > 0L) {
                            PaceDetailRow(
                                label = when (L10n.currentLang) {
                                    L10n.AppLang.EN -> "Observed Cycle Used"
                                    L10n.AppLang.JA -> "今周期の観測消費量"
                                    L10n.AppLang.TR -> "Dönemde Gözlenen Kullanım"
                                    L10n.AppLang.VI -> "Đã dùng ghi nhận kỳ này"
                                    L10n.AppLang.KO -> "이번 주기 관측 사용량"
                                    L10n.AppLang.PT_BR -> "Uso Observado no Ciclo"
                                    L10n.AppLang.RU -> "Наблюдаемый расход за цикл"
                                    L10n.AppLang.ES -> "Uso observado en el ciclo"
                                    L10n.AppLang.DE -> "Beobachteter Zyklusverbrauch"
                                    L10n.AppLang.FR -> "Usage observé du cycle"
                                    L10n.AppLang.ID -> "Penggunaan siklus terpantau"
                                    L10n.AppLang.TH -> "การใช้งานที่ตรวจพบในรอบนี้"
                                    L10n.AppLang.IT -> "Consumo osservato nel ciclo"
                                    L10n.AppLang.PL -> "Zaobserwowane zużycie cyklu"
                                    L10n.AppLang.AR -> "الاستهلاك المرصود في الدورة"
                                    L10n.AppLang.UK -> "Спостережувані витрати циклу"
                                    L10n.AppLang.HE -> "שימוש שנצפה במחזור"
                                    L10n.AppLang.MS -> "Penggunaan kitaran dicerap"
                                    L10n.AppLang.ZH_HANT -> "本週期觀測已耗"
                                    L10n.AppLang.ZH -> "本周期观测已耗"
                                },
                                value = "~${formatTokensCompact(bucket.estCycleUsedTokens)}",
                                color = colors.textPrimary
                            )
                        }
                        if (bucket.estReliable && bucket.estRemainingTokens > 0L) {
                            PaceDetailRow(
                                label = when (L10n.currentLang) {
                                    L10n.AppLang.EN -> "Estimated Remaining"
                                    L10n.AppLang.JA -> "残り推定トークン"
                                    L10n.AppLang.TR -> "Tahmini Kalan"
                                    L10n.AppLang.VI -> "Ước tính còn lại"
                                    L10n.AppLang.KO -> "예상 잔여 토큰"
                                    L10n.AppLang.PT_BR -> "Restante Estimado"
                                    L10n.AppLang.RU -> "Оценка остатка"
                                    L10n.AppLang.ES -> "Restante estimado"
                                    L10n.AppLang.DE -> "Geschätzter Rest"
                                    L10n.AppLang.FR -> "Restant estimé"
                                    L10n.AppLang.ID -> "Perkiraan sisa"
                                    L10n.AppLang.TH -> "คงเหลือโดยประมาณ"
                                    L10n.AppLang.IT -> "Residuo stimato"
                                    L10n.AppLang.PL -> "Szacowany zapas"
                                    L10n.AppLang.AR -> "المتبقي التقديري"
                                    L10n.AppLang.UK -> "Орієнтовний залишок"
                                    L10n.AppLang.HE -> "יתרה משוערת"
                                    L10n.AppLang.MS -> "Anggaran baki"
                                    L10n.AppLang.ZH_HANT -> "本週期估算約剩"
                                    L10n.AppLang.ZH -> "本周期估算约剩"
                                },
                                value = "~${formatTokensCompact(bucket.estRemainingTokens)}",
                                color = colors.accentBlue
                            )
                        }
                    }
                }
            }
        },
        confirmButton = {
            TextButton(onClick = onDismiss) {
                Text("知道了".loc, fontWeight = FontWeight.SemiBold, color = colors.accentBlue)
            }
        },
        containerColor = colors.surface
    )
}

@Composable
internal fun PaceDetailRow(label: String, value: String, color: Color) {
    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically
    ) {
        Text(
            text = label,
            fontSize = 12.sp,
            color = AntigravityTheme.colors.textSecondary,
            modifier = Modifier.weight(1f).padding(end = 8.dp)
        )
        Text(
            text = value,
            fontSize = 12.sp,
            fontWeight = FontWeight.SemiBold,
            color = color,
            maxLines = 1,
            softWrap = false
        )
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun AutoSwitchCollapsibleCard() {
    val colors = AntigravityTheme.colors
    val scope = rememberCoroutineScope()
    var expanded by remember { mutableStateOf(false) }
    var state by remember { mutableStateOf<AutoSwitchResponse?>(null) }
    var isSaving by remember { mutableStateOf(false) }
    var errorMsg by remember { mutableStateOf<String?>(null) }

    LaunchedEffect(Unit) {
        ApiClient.defaultInstance?.fetchAutoSwitchConfig()?.onSuccess {
            state = it
        }
    }

    fun updatePatch(patch: kotlinx.serialization.json.JsonObject) {
        scope.launch {
            isSaving = true
            errorMsg = null
            val res = ApiClient.defaultInstance?.updateAutoSwitchConfig(patch)
            res?.onSuccess { state = it }?.onFailure { errorMsg = it.message }
            isSaving = false
        }
    }

    val cfg = state?.config ?: AutoSwitchConfig()
    val statusText = when (state?.status?.state) {
        "watching" -> when (L10n.currentLang) {
            L10n.AppLang.EN -> "Watching"
            L10n.AppLang.JA -> "監視中"
            L10n.AppLang.TR -> "İzleniyor"
            L10n.AppLang.VI -> "Đang theo dõi"
            L10n.AppLang.KO -> "모니터링 중"
            L10n.AppLang.PT_BR -> "Monitorando"
            L10n.AppLang.RU -> "Наблюдение"
            L10n.AppLang.ES -> "Supervisando"
            L10n.AppLang.DE -> "Aktiv"
            L10n.AppLang.FR -> "Surveillance"
            L10n.AppLang.ID -> "Memantau"
            L10n.AppLang.TH -> "กำลังเฝ้าดู"
            L10n.AppLang.IT -> "Monitoraggio"
            L10n.AppLang.PL -> "Monitorowanie"
            L10n.AppLang.AR -> "قيد المراقبة"
            L10n.AppLang.UK -> "Моніторинг"
            L10n.AppLang.HE -> "בניטור"
            L10n.AppLang.MS -> "Memantau"
            L10n.AppLang.ZH_HANT -> "監控中"
            L10n.AppLang.ZH -> "监控中"
        }
        "pending_debounce" -> when (L10n.currentLang) {
            L10n.AppLang.EN -> "Pending"
            L10n.AppLang.JA -> "確認中"
            L10n.AppLang.TR -> "Bekliyor"
            L10n.AppLang.VI -> "Đang chờ xác nhận"
            L10n.AppLang.KO -> "확인 대기"
            L10n.AppLang.PT_BR -> "Pendente"
            L10n.AppLang.RU -> "Ожидание"
            L10n.AppLang.ES -> "Pendiente"
            L10n.AppLang.DE -> "Ausstehend"
            L10n.AppLang.FR -> "En attente"
            L10n.AppLang.ID -> "Menunggu"
            L10n.AppLang.TH -> "รอยืนยัน"
            L10n.AppLang.IT -> "In attesa"
            L10n.AppLang.PL -> "Oczekuje"
            L10n.AppLang.AR -> "قيد التحقق"
            L10n.AppLang.UK -> "Очікування"
            L10n.AppLang.HE -> "ממתין"
            L10n.AppLang.MS -> "Menunggu"
            L10n.AppLang.ZH_HANT -> "防抖確認"
            L10n.AppLang.ZH -> "防抖确认"
        }
        "cooldown" -> when (L10n.currentLang) {
            L10n.AppLang.EN -> "Cooldown"
            L10n.AppLang.JA -> "クールダウン"
            L10n.AppLang.TR -> "Bekleme Süresi"
            L10n.AppLang.VI -> "Đang hồi chiêu"
            L10n.AppLang.KO -> "대기 시간"
            L10n.AppLang.PT_BR -> "Aguardando"
            L10n.AppLang.RU -> "Пауза"
            L10n.AppLang.ES -> "En pausa"
            L10n.AppLang.DE -> "Abklingzeit"
            L10n.AppLang.FR -> "En pause"
            L10n.AppLang.ID -> "Jeda"
            L10n.AppLang.TH -> "พักรอ"
            L10n.AppLang.IT -> "In pausa"
            L10n.AppLang.PL -> "Wstrzymano"
            L10n.AppLang.AR -> "فترة تهدئة"
            L10n.AppLang.UK -> "Пауза"
            L10n.AppLang.HE -> "השהיה"
            L10n.AppLang.MS -> "Tempoh bertenang"
            L10n.AppLang.ZH_HANT -> "冷卻中"
            L10n.AppLang.ZH -> "冷却中"
        }
        "waiting_idle" -> when (L10n.currentLang) {
            L10n.AppLang.EN -> "Waiting Idle"
            L10n.AppLang.JA -> "待機中"
            L10n.AppLang.TR -> "Boşta Bekliyor"
            L10n.AppLang.VI -> "Chờ rảnh"
            L10n.AppLang.KO -> "유휴 대기"
            L10n.AppLang.PT_BR -> "Aguardando ociosidade"
            L10n.AppLang.RU -> "Ждёт простоя"
            L10n.AppLang.ES -> "Esperando inactividad"
            L10n.AppLang.DE -> "Wartet auf Leerlauf"
            L10n.AppLang.FR -> "Attente d'inactivité"
            L10n.AppLang.ID -> "Menunggu idle"
            L10n.AppLang.TH -> "รอเครื่องว่าง"
            L10n.AppLang.IT -> "Attesa inattività"
            L10n.AppLang.PL -> "Czeka na bezczynność"
            L10n.AppLang.AR -> "بانتظار الخمول"
            L10n.AppLang.UK -> "Очікує простою"
            L10n.AppLang.HE -> "ממתין לחוסר פעילות"
            L10n.AppLang.MS -> "Menunggu melahu"
            L10n.AppLang.ZH_HANT -> "等待閒置"
            L10n.AppLang.ZH -> "等待空闲"
        }
        "no_candidates" -> when (L10n.currentLang) {
            L10n.AppLang.EN -> "No Backup"
            L10n.AppLang.JA -> "候補なし"
            L10n.AppLang.TR -> "Yedek Yok"
            L10n.AppLang.VI -> "Không có tài khoản dự phòng"
            L10n.AppLang.KO -> "예비 계정 없음"
            L10n.AppLang.PT_BR -> "Sem Backup"
            L10n.AppLang.RU -> "Нет резерва"
            L10n.AppLang.ES -> "Sin respaldo"
            L10n.AppLang.DE -> "Kein Ersatz"
            L10n.AppLang.FR -> "Aucun secours"
            L10n.AppLang.ID -> "Tanpa cadangan"
            L10n.AppLang.TH -> "ไม่มีบัญชีสำรอง"
            L10n.AppLang.IT -> "Nessuna riserva"
            L10n.AppLang.PL -> "Brak zapasowego"
            L10n.AppLang.AR -> "لا يوجد بديل"
            L10n.AppLang.UK -> "Немає резервного"
            L10n.AppLang.HE -> "אין גיבוי"
            L10n.AppLang.MS -> "Tiada sandaran"
            L10n.AppLang.ZH_HANT -> "無可用備號"
            L10n.AppLang.ZH -> "无可用备号"
        }
        "switched" -> when (L10n.currentLang) {
            L10n.AppLang.EN -> "Switched"
            L10n.AppLang.JA -> "切替済"
            L10n.AppLang.TR -> "Değiştirildi"
            L10n.AppLang.VI -> "Đã chuyển"
            L10n.AppLang.KO -> "전환됨"
            L10n.AppLang.PT_BR -> "Alternado"
            L10n.AppLang.RU -> "Переключён"
            L10n.AppLang.ES -> "Cambiado"
            L10n.AppLang.DE -> "Gewechselt"
            L10n.AppLang.FR -> "Basculé"
            L10n.AppLang.ID -> "Dialihkan"
            L10n.AppLang.TH -> "สลับแล้ว"
            L10n.AppLang.IT -> "Cambiato"
            L10n.AppLang.PL -> "Przełączono"
            L10n.AppLang.AR -> "تم التبديل"
            L10n.AppLang.UK -> "Перемкнуто"
            L10n.AppLang.HE -> "הוחלף"
            L10n.AppLang.MS -> "Ditukar"
            L10n.AppLang.ZH_HANT -> "已切換"
            L10n.AppLang.ZH -> "已切换"
        }
        "error" -> when (L10n.currentLang) {
            L10n.AppLang.EN -> "Error"
            L10n.AppLang.JA -> "エラー"
            L10n.AppLang.TR -> "Hata"
            L10n.AppLang.VI -> "Lỗi"
            L10n.AppLang.KO -> "오류"
            L10n.AppLang.PT_BR -> "Erro"
            L10n.AppLang.RU -> "Ошибка"
            L10n.AppLang.ES -> "Error"
            L10n.AppLang.DE -> "Fehler"
            L10n.AppLang.FR -> "Erreur"
            L10n.AppLang.ID -> "Error"
            L10n.AppLang.TH -> "ผิดพลาด"
            L10n.AppLang.IT -> "Errore"
            L10n.AppLang.PL -> "Błąd"
            L10n.AppLang.AR -> "خطأ"
            L10n.AppLang.UK -> "Помилка"
            L10n.AppLang.HE -> "שגיאה"
            L10n.AppLang.MS -> "Ralat"
            L10n.AppLang.ZH_HANT -> "切換異常"
            L10n.AppLang.ZH -> "切换异常"
        }
        else -> when (L10n.currentLang) {
            L10n.AppLang.EN -> "Off"
            L10n.AppLang.JA -> "オフ"
            L10n.AppLang.TR -> "Kapalı"
            L10n.AppLang.VI -> "Tắt"
            L10n.AppLang.KO -> "꺼짐"
            L10n.AppLang.PT_BR -> "Desativado"
            L10n.AppLang.RU -> "Выкл."
            L10n.AppLang.ES -> "Desactivado"
            L10n.AppLang.DE -> "Aus"
            L10n.AppLang.FR -> "Désactivé"
            L10n.AppLang.ID -> "Nonaktif"
            L10n.AppLang.TH -> "ปิดอยู่"
            L10n.AppLang.IT -> "Disattivo"
            L10n.AppLang.PL -> "Wył."
            L10n.AppLang.AR -> "متوقف"
            L10n.AppLang.UK -> "Вимк."
            L10n.AppLang.HE -> "כבוי"
            L10n.AppLang.MS -> "Mati"
            L10n.AppLang.ZH_HANT -> "已關閉"
            L10n.AppLang.ZH -> "已关闭"
        }
    }

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(14.dp))
            .background(colors.surface)
            .border(0.5.dp, colors.border, RoundedCornerShape(14.dp))
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clickable { expanded = !expanded }
                .padding(horizontal = 13.dp, vertical = 11.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically
        ) {
            Row(
                modifier = Modifier
                    .weight(1f)
                    .padding(end = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Text(
                    text = when (L10n.currentLang) {
                        L10n.AppLang.EN -> "Threshold Auto-Switch"
                        L10n.AppLang.JA -> "しきい値自動アカウント切替"
                        L10n.AppLang.TR -> "Eşikli Otomatik Geçiş"
                        L10n.AppLang.VI -> "Tự động chuyển theo ngưỡng"
                        L10n.AppLang.KO -> "임계값 자동 계정 전환"
                        L10n.AppLang.PT_BR -> "Troca Automática por Limite"
                        L10n.AppLang.RU -> "Автопереключение по порогу"
                        L10n.AppLang.ES -> "Cambio automático por umbral"
                        L10n.AppLang.DE -> "Auto-Wechsel bei Schwellenwert"
                        L10n.AppLang.FR -> "Bascule auto par seuil"
                        L10n.AppLang.ID -> "Pindah Otomatis Berdasarkan Ambang"
                        L10n.AppLang.TH -> "สลับบัญชีอัตโนมัติตามเกณฑ์"
                        L10n.AppLang.IT -> "Cambio automatico per soglia"
                        L10n.AppLang.PL -> "Auto-przełączanie wg progu"
                        L10n.AppLang.AR -> "التبديل التلقائي حسب الحد"
                        L10n.AppLang.UK -> "Автоперемикання за порогом"
                        L10n.AppLang.HE -> "החלפה אוטומטית לפי סף"
                        L10n.AppLang.MS -> "Tukar automatik mengikut ambang"
                        L10n.AppLang.ZH_HANT -> "閾值自動切換帳號"
                        L10n.AppLang.ZH -> "阈值自动切号"
                    },
                    fontSize = 13.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = colors.textPrimary,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false)
                )
                Box(
                    modifier = Modifier
                        .clip(CircleShape)
                        .background(
                            if (cfg.enabled) colors.accentGreen.copy(alpha = 0.14f)
                            else colors.textMuted.copy(alpha = 0.14f)
                        )
                        .padding(horizontal = 7.dp, vertical = 2.dp)
                ) {
                    Text(
                        text = statusText,
                        fontSize = 10.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = if (cfg.enabled) colors.accentGreen else colors.textMuted,
                        maxLines = 1,
                        softWrap = false
                    )
                }
            }
            Icon(
                imageVector = if (expanded) Icons.Default.ExpandLess else Icons.Default.ExpandMore,
                contentDescription = null,
                tint = colors.textMuted,
                modifier = Modifier.size(18.dp)
            )
        }

        if (expanded) {
            HorizontalDivider(color = colors.border, thickness = 0.5.dp)
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(13.dp),
                verticalArrangement = Arrangement.spacedBy(11.dp)
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Text(
                        text = when (L10n.currentLang) {
                            L10n.AppLang.EN -> "Enable Auto-Switch"
                            L10n.AppLang.JA -> "自動切替を有効にする"
                            L10n.AppLang.TR -> "Otomatik Geçişi Etkinleştir"
                            L10n.AppLang.VI -> "Bật tự động chuyển"
                            L10n.AppLang.KO -> "자동 전환 활성화"
                            L10n.AppLang.PT_BR -> "Ativar Troca Automática"
                            L10n.AppLang.RU -> "Включить автопереключение"
                            L10n.AppLang.ES -> "Activar cambio automático"
                            L10n.AppLang.DE -> "Auto-Wechsel aktivieren"
                            L10n.AppLang.FR -> "Activer la bascule auto"
                            L10n.AppLang.ID -> "Aktifkan Pindah Otomatis"
                            L10n.AppLang.TH -> "เปิดการสลับบัญชีอัตโนมัติ"
                            L10n.AppLang.IT -> "Attiva cambio automatico"
                            L10n.AppLang.PL -> "Włącz auto-przełączanie"
                            L10n.AppLang.AR -> "تفعيل التبديل التلقائي"
                            L10n.AppLang.UK -> "Увімкнути автоперемикання"
                            L10n.AppLang.HE -> "הפעלת החלפה אוטומטית"
                            L10n.AppLang.MS -> "Dayakan penukaran automatik"
                            L10n.AppLang.ZH_HANT -> "啟用閾值自動切換"
                            L10n.AppLang.ZH -> "启用阈值自动切换"
                        },
                        fontSize = 13.sp,
                        color = colors.textPrimary,
                        modifier = Modifier
                            .weight(1f)
                            .padding(end = 8.dp)
                    )
                    Switch(
                        checked = cfg.enabled,
                        enabled = !isSaving,
                        onCheckedChange = { checked ->
                            updatePatch(buildJsonObject { put("enabled", checked) })
                        }
                    )
                }

                // Target bucket chips
                Text(
                    text = when (L10n.currentLang) {
                        L10n.AppLang.EN -> "Monitored Bucket"
                        L10n.AppLang.JA -> "監視バケット"
                        L10n.AppLang.TR -> "İzlenen Kota Havuzu"
                        L10n.AppLang.VI -> "Nhóm hạn mức theo dõi"
                        L10n.AppLang.KO -> "모니터링 할당량 풀"
                        L10n.AppLang.PT_BR -> "Cota Monitorada"
                        L10n.AppLang.RU -> "Отслеживаемая квота"
                        L10n.AppLang.ES -> "Cuota supervisada"
                        L10n.AppLang.DE -> "Überwachtes Kontingent"
                        L10n.AppLang.FR -> "Quota surveillé"
                        L10n.AppLang.ID -> "Kuota yang Dipantau"
                        L10n.AppLang.TH -> "โควตาที่ติดตาม"
                        L10n.AppLang.IT -> "Quota monitorata"
                        L10n.AppLang.PL -> "Monitorowany limit"
                        L10n.AppLang.AR -> "الحصة المراقَبة"
                        L10n.AppLang.UK -> "Відстежувана квота"
                        L10n.AppLang.HE -> "מכסה מנוטרת"
                        L10n.AppLang.MS -> "Kuota dipantau"
                        L10n.AppLang.ZH_HANT -> "監控額度維度"
                        L10n.AppLang.ZH -> "监控额度维度"
                    },
                    fontSize = 11.5.sp,
                    color = colors.textSecondary
                )
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    listOf(
                        "gemini_5h" to "Gemini · 5h",
                        "gemini_weekly" to "Gemini · Weekly",
                        "claude_5h" to "Claude · 5h",
                        "claude_weekly" to "Claude · Weekly"
                    ).forEach { (key, label) ->
                        val active = cfg.targetBucket == key
                        Box(
                            modifier = Modifier
                                .clip(RoundedCornerShape(8.dp))
                                .background(if (active) colors.accentBlue.copy(alpha = 0.15f) else colors.surfaceVariant.copy(alpha = 0.55f))
                                .border(0.8.dp, if (active) colors.accentBlue else colors.border, RoundedCornerShape(8.dp))
                                .clickable(enabled = !isSaving) {
                                    updatePatch(buildJsonObject { put("target_bucket", key) })
                                }
                                .padding(horizontal = 9.dp, vertical = 5.dp)
                        ) {
                            Text(
                                text = L10n.localizeQuotaTitle(label),
                                fontSize = 11.sp,
                                fontWeight = if (active) FontWeight.SemiBold else FontWeight.Normal,
                                color = if (active) colors.accentBlue else colors.textSecondary
                            )
                        }
                    }
                }

                // Threshold chips
                Text(
                    text = when (L10n.currentLang) {
                        L10n.AppLang.EN -> "Switch Below Remaining (%)"
                        L10n.AppLang.JA -> "残量しきい値 (%)"
                        L10n.AppLang.TR -> "Kalan Şunun Altına Düşünce Geç (%)"
                        L10n.AppLang.VI -> "Chuyển khi còn dưới (%)"
                        L10n.AppLang.KO -> "잔여 임계값 미만 시 전환 (%)"
                        L10n.AppLang.PT_BR -> "Alternar Abaixo de (%)"
                        L10n.AppLang.RU -> "Переключать ниже (%)"
                        L10n.AppLang.ES -> "Cambiar por debajo de (%)"
                        L10n.AppLang.DE -> "Wechseln unter (%)"
                        L10n.AppLang.FR -> "Basculer sous (%)"
                        L10n.AppLang.ID -> "Pindah di bawah (%)"
                        L10n.AppLang.TH -> "สลับเมื่อต่ำกว่า (%)"
                        L10n.AppLang.IT -> "Cambia sotto (%)"
                        L10n.AppLang.PL -> "Przełącz poniżej (%)"
                        L10n.AppLang.AR -> "التبديل دون (%)"
                        L10n.AppLang.UK -> "Перемикати нижче (%)"
                        L10n.AppLang.HE -> "החלפה מתחת ל-(%)"
                        L10n.AppLang.MS -> "Tukar di bawah (%)"
                        L10n.AppLang.ZH_HANT -> "剩餘低於閾值時切換"
                        L10n.AppLang.ZH -> "剩余低于阈值时切换"
                    },
                    fontSize = 11.5.sp,
                    color = colors.textSecondary
                )
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    listOf(5, 10, 15, 20, 30).forEach { pct ->
                        val active = cfg.thresholdPercent.roundToInt() == pct
                        Box(
                            modifier = Modifier
                                .clip(RoundedCornerShape(8.dp))
                                .background(if (active) colors.accentOrange.copy(alpha = 0.16f) else colors.surfaceVariant.copy(alpha = 0.55f))
                                .border(0.8.dp, if (active) colors.accentOrange else colors.border, RoundedCornerShape(8.dp))
                                .clickable(enabled = !isSaving) {
                                    updatePatch(buildJsonObject { put("threshold_percent", pct.toDouble()) })
                                }
                                .padding(horizontal = 10.dp, vertical = 5.dp)
                        ) {
                            Text(
                                text = "≤$pct%",
                                fontSize = 11.sp,
                                fontFamily = FontFamily.Monospace,
                                fontWeight = if (active) FontWeight.SemiBold else FontWeight.Normal,
                                color = if (active) colors.accentOrange else colors.textSecondary
                            )
                        }
                    }
                }

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Column(modifier = Modifier.weight(1f).padding(end = 8.dp)) {
                        Text(
                            text = when (L10n.currentLang) {
                                L10n.AppLang.EN -> "Wait Until Idle"
                                L10n.AppLang.JA -> "実行完了まで待機"
                                L10n.AppLang.TR -> "Boşta Olana Kadar Bekle"
                                L10n.AppLang.VI -> "Chờ đến khi rảnh"
                                L10n.AppLang.KO -> "유휴 상태까지 대기"
                                L10n.AppLang.PT_BR -> "Aguardar Ociosidade"
                                L10n.AppLang.RU -> "Ждать простоя"
                                L10n.AppLang.ES -> "Esperar inactividad"
                                L10n.AppLang.DE -> "Auf Leerlauf warten"
                                L10n.AppLang.FR -> "Attendre l'inactivité"
                                L10n.AppLang.ID -> "Tunggu hingga idle"
                                L10n.AppLang.TH -> "รอจนเครื่องว่าง"
                                L10n.AppLang.IT -> "Attendi inattività"
                                L10n.AppLang.PL -> "Czekaj na bezczynność"
                                L10n.AppLang.AR -> "الانتظار حتى الخمول"
                                L10n.AppLang.UK -> "Чекати простою"
                                L10n.AppLang.HE -> "המתנה לחוסר פעילות"
                                L10n.AppLang.MS -> "Tunggu sehingga melahu"
                                L10n.AppLang.ZH_HANT -> "僅在閒置時切換"
                                L10n.AppLang.ZH -> "仅在空闲时切换"
                            },
                            fontSize = 12.5.sp,
                            color = colors.textPrimary
                        )
                        Text(
                            text = when (L10n.currentLang) {
                                L10n.AppLang.EN -> "Avoid restarting IDE while a task is running"
                                L10n.AppLang.JA -> "タスク実行中の IDE 再起動を防止します"
                                L10n.AppLang.TR -> "Görev çalışırken IDE'nin yeniden başlatılmasını önler"
                                L10n.AppLang.VI -> "Tránh khởi động lại IDE khi tác vụ đang chạy"
                                L10n.AppLang.KO -> "작업 실행 중 IDE 재시작을 방지해요"
                                L10n.AppLang.PT_BR -> "Evita reiniciar o IDE enquanto uma tarefa está em execução"
                                L10n.AppLang.RU -> "Не перезапускать IDE во время выполнения задачи"
                                L10n.AppLang.ES -> "Evita reiniciar el IDE mientras hay una tarea en ejecución"
                                L10n.AppLang.DE -> "Verhindert einen IDE-Neustart während laufender Aufgaben"
                                L10n.AppLang.FR -> "Évite de redémarrer l'IDE pendant qu'une tâche est en cours"
                                L10n.AppLang.ID -> "Hindari memulai ulang IDE saat tugas sedang berjalan"
                                L10n.AppLang.TH -> "หลีกเลี่ยงการรีสตาร์ต IDE ขณะที่มีงานกำลังทำงานอยู่"
                                L10n.AppLang.IT -> "Evita di riavviare l'IDE mentre è in corso un'attività"
                                L10n.AppLang.PL -> "Unika restartu IDE podczas wykonywania zadania"
                                L10n.AppLang.AR -> "تجنّب إعادة تشغيل IDE أثناء تنفيذ أي مهمة"
                                L10n.AppLang.UK -> "Уникає перезапуску IDE під час виконання завдання"
                                L10n.AppLang.HE -> "מונע הפעלה מחדש של ה-IDE בזמן שמשימה רצה"
                                L10n.AppLang.MS -> "Elakkan mula semula IDE semasa tugasan sedang berjalan"
                                L10n.AppLang.ZH_HANT -> "避免在任務執行中重新啟動 Antigravity"
                                L10n.AppLang.ZH -> "避免在任务执行中重启 Antigravity"
                            },
                            fontSize = 11.sp,
                            color = colors.textMuted
                        )
                    }
                    Switch(
                        checked = cfg.waitUntilIdle,
                        enabled = !isSaving,
                        onCheckedChange = { checked ->
                            updatePatch(buildJsonObject { put("wait_until_idle", checked) })
                        }
                    )
                }

                state?.status?.reason?.takeIf { it.isNotBlank() }?.let { reason ->
                    Text(
                        text = reason,
                        fontSize = 11.sp,
                        color = colors.textMuted
                    )
                }
                errorMsg?.let { err ->
                    Text(
                        text = err,
                        fontSize = 11.sp,
                        color = colors.accentRed
                    )
                }
            }
        }
    }
}

@Composable
internal fun IosSwitchButton(
    onClick: () -> Unit,
    isLoading: Boolean = false,
    enabled: Boolean = true,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val interactionSource = remember { MutableInteractionSource() }
    val isPressed by interactionSource.collectIsPressedAsState()
    val animatedAlpha by animateFloatAsState(
        targetValue = when {
            isLoading -> 0.85f
            !enabled -> 0.45f
            isPressed -> 0.65f
            else -> 1f
        },
        label = "iosSwitchButtonAlpha"
    )

    Box(
        modifier = modifier
            .graphicsLayer { alpha = animatedAlpha }
            .clip(CircleShape)
            .background(colors.accentBlue)
            .clickable(
                enabled = enabled && !isLoading,
                interactionSource = interactionSource,
                indication = null, // Authentic iOS touch feedback: smooth opacity fade, no Android ink ripple
                onClick = onClick
            )
            .defaultMinSize(minWidth = 42.dp, minHeight = 20.dp)
            .padding(horizontal = 10.dp, vertical = 3.5.dp),
        contentAlignment = Alignment.Center
    ) {
        if (isLoading) {
            CircularProgressIndicator(
                modifier = Modifier.size(13.dp),
                strokeWidth = 1.8.dp,
                color = Color.White
            )
        } else {
            Text(
                text = "切换".loc,
                color = Color.White,
                fontSize = 11.sp,
                lineHeight = 13.sp,
                fontWeight = FontWeight.SemiBold,
                letterSpacing = (-0.2).sp,
                style = CompactTextStyle,
                maxLines = 1,
                softWrap = false
            )
        }
    }
}

internal fun maskEmail(email: String): String {
    val parts = email.split("@")
    if (parts.size != 2) return email
    val local = parts[0]
    val domain = parts[1]

    val maskedLocal = if (local.length <= 2) {
        "${local.first()}*"
    } else {
        "${local.first()}${local.drop(1).dropLast(1).map { '*' }.joinToString("")}${local.last()}"
    }

    val dotIdx = domain.lastIndexOf('.')
    if (dotIdx > 0) {
        val domainName = domain.substring(0, dotIdx)
        val domainExt = domain.substring(dotIdx)
        val maskedDomain = if (domainName.length <= 2) {
            "${domainName.first()}*"
        } else {
            "${domainName.first()}${domainName.drop(1).dropLast(1).map { '*' }.joinToString("")}${domainName.last()}"
        }
        return "$maskedLocal@$maskedDomain$domainExt"
    }
    return "$maskedLocal@$domain"
}

