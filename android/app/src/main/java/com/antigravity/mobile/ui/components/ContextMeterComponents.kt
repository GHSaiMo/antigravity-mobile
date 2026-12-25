package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import androidx.compose.animation.core.*
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.NavigateNext
import androidx.compose.material.icons.filled.AcUnit
import androidx.compose.material.icons.filled.AddCircleOutline
import androidx.compose.material.icons.filled.Bolt
import androidx.compose.material.icons.filled.ChevronRight
import androidx.compose.material.icons.filled.Compress
import androidx.compose.material.icons.filled.ExpandLess
import androidx.compose.material.icons.filled.ExpandMore
import androidx.compose.material.icons.filled.Hub
import androidx.compose.material.icons.filled.Memory
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.ContextMeterItem
import com.antigravity.mobile.data.model.PromptCacheWarmState
import com.antigravity.mobile.ui.theme.AntigravityTheme
import kotlinx.coroutines.delay
import java.util.Locale

@Composable
fun ContextRingCapsule(
    meter: ContextMeterItem?,
    isRunning: Boolean,
    hasPendingInteraction: Boolean = false,
    onClick: () -> Unit,
    modifier: Modifier = Modifier
) {
    if (meter == null) return
    val colors = AntigravityTheme.colors
    val pct = meter.percentage.coerceIn(0.0, 100.0)
    val isMissStreak = meter.isCacheMissStreak()
    val staleIdleMins = meter.staleIdleMinutes(
        isRunning = isRunning,
        hasPendingInteraction = hasPendingInteraction
    )
    val hasCacheWarning = isMissStreak || staleIdleMins != null
    val ringColor = when {
        meter.isOverflow || pct >= 90.0 -> colors.accentRed
        pct >= 70.0 || hasCacheWarning -> colors.accentOrange
        else -> colors.accentGreen
    }
    val shouldPulse = isRunning && (meter.isOverflow || pct >= 90.0)
    val pulseAlphaState = if (shouldPulse) {
        val pulseTransition = rememberInfiniteTransition(label = "contextPulse")
        pulseTransition.animateFloat(
            initialValue = 1f,
            targetValue = 0.55f,
            animationSpec = infiniteRepeatable(
                animation = tween(durationMillis = 700, easing = FastOutSlowInEasing),
                repeatMode = RepeatMode.Reverse
            ),
            label = "contextPulseAlpha"
        )
    } else {
        null
    }

    Row(
        modifier = modifier
            .graphicsLayer { alpha = pulseAlphaState?.value ?: 1f }
            .clip(CircleShape)
            .background(ringColor.copy(alpha = 0.12f))
            .border(0.6.dp, ringColor.copy(alpha = 0.35f), CircleShape)
            .clickable(onClick = onClick)
            .padding(horizontal = 7.dp, vertical = 2.5.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(5.dp)
    ) {
        Box(
            modifier = Modifier.size(14.dp),
            contentAlignment = Alignment.Center
        ) {
            Canvas(modifier = Modifier.fillMaxSize()) {
                val strokeWidth = 2.2.dp.toPx()
                drawArc(
                    color = ringColor.copy(alpha = 0.22f),
                    startAngle = -90f,
                    sweepAngle = 360f,
                    useCenter = false,
                    style = Stroke(width = strokeWidth, cap = StrokeCap.Round)
                )
                drawArc(
                    color = ringColor,
                    startAngle = -90f,
                    sweepAngle = (pct.toFloat() / 100f) * 360f,
                    useCenter = false,
                    style = Stroke(width = strokeWidth, cap = StrokeCap.Round)
                )
            }
        }
        Text(
            text = L10n.formatPercent(pct, decimals = 0),
            fontSize = 10.sp,
            fontWeight = FontWeight.Bold,
            fontFamily = FontFamily.Monospace,
            color = ringColor,
            maxLines = 1,
            softWrap = false
        )
        if (isMissStreak) {
            Icon(
                imageVector = Icons.Default.Warning,
                contentDescription = "Cache Miss",
                tint = colors.accentOrange,
                modifier = Modifier.size(10.dp)
            )
        } else if (staleIdleMins != null) {
            Icon(
                imageVector = Icons.Default.AcUnit,
                contentDescription = "Cold Cache",
                tint = colors.accentOrange,
                modifier = Modifier.size(10.dp)
            )
        }
        if (meter.tokensPerSecond > 0.1 && (isRunning || meter.streamingDurationSec > 0.0)) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(1.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.Bolt,
                    contentDescription = "TPS",
                    tint = colors.accentOrange,
                    modifier = Modifier.size(11.dp)
                )
                Text(
                    text = String.format(L10n.numberLocale(), "%.0f t/s", meter.tokensPerSecond),
                    fontSize = 10.sp,
                    fontWeight = FontWeight.SemiBold,
                    fontFamily = FontFamily.Monospace,
                    color = colors.textSecondary,
                    maxLines = 1,
                    softWrap = false
                )
            }
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ContextAuditSheet(
    meter: ContextMeterItem,
    configuredModelName: String? = null,
    isRunning: Boolean = false,
    hasPendingInteraction: Boolean = false,
    canCompact: Boolean,
    onCompact: () -> Unit,
    onStartNewSession: () -> Unit,
    onJumpToMessage: ((String) -> Unit)? = null,
    onDismiss: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val pct = meter.percentage.coerceIn(0.0, 100.0)
    val isMissStreak = meter.isCacheMissStreak()
    val staleIdleMins = meter.staleIdleMinutes(
        isRunning = isRunning,
        hasPendingInteraction = hasPendingInteraction
    )
    val hasCacheWarning = isMissStreak || staleIdleMins != null
    val accent = when {
        meter.isOverflow || pct >= 90.0 -> colors.accentRed
        pct >= 70.0 || hasCacheWarning -> colors.accentOrange
        else -> colors.accentGreen
    }
    val hitRate = meter.effectiveCacheHitRate()
    val cacheHitDisplay = buildString {
        append(formatTokensCompact(meter.cacheReadTokens))
        if (hitRate != null) {
            append(" (${Math.round(hitRate)}%)")
        }
    }
    val sessionHitRate = meter.effectiveSessionCacheHitRate()
    val sessionCacheHitDisplay = buildString {
        append(formatTokensCompact(meter.sessionCacheReadTokens))
        if (sessionHitRate != null) {
            append(" (${Math.round(sessionHitRate)}%)")
        }
    }
    val sessionCostDisplay = if (meter.sessionCostUsd >= 0.01) {
        String.format(L10n.numberLocale(), "≈ $%.2f", meter.sessionCostUsd)
    } else {
        null
    }
    val cacheHitColor = if (isMissStreak || (hitRate != null && meter.usedTokens >= 24_000L && hitRate < 20.0)) {
        colors.accentOrange
    } else {
        colors.textPrimary
    }

    var nowMillis by remember { mutableLongStateOf(System.currentTimeMillis()) }
    LaunchedEffect(Unit) {
        while (true) {
            delay(1_000L)
            nowMillis = System.currentTimeMillis()
        }
    }
    val cacheWarmState = meter.promptCacheWarmState(isRunning = isRunning, nowMillis = nowMillis)

    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = sheetState,
        sheetMaxWidth = Dp.Unspecified,
        containerColor = colors.background,
        shape = RoundedCornerShape(topStart = 16.dp, topEnd = 16.dp),
        tonalElevation = 0.dp,
        dragHandle = {
            SheetGrabHandle(color = colors.textMuted.copy(alpha = 0.35f))
        },
        contentWindowInsets = { WindowInsets(0, 0, 0, 0) },
        modifier = Modifier.fillMaxWidth()
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 20.dp)
                .padding(top = 6.dp, bottom = 26.dp)
                .navigationBarsPadding(),
            verticalArrangement = Arrangement.spacedBy(16.dp)
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                Column(
                    modifier = Modifier.weight(1f).padding(end = 8.dp),
                    verticalArrangement = Arrangement.spacedBy(2.dp)
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Text(
                            text = "实时上下文".loc,
                            fontSize = 17.sp,
                            fontWeight = FontWeight.Bold,
                            color = colors.textPrimary
                        )
                        if (meter.compacted) {
                            Box(
                                modifier = Modifier
                                    .clip(CircleShape)
                                    .background(colors.accentGreen.copy(alpha = 0.14f))
                                    .padding(horizontal = 7.dp, vertical = 2.dp)
                            ) {
                                Text(
                                    text = "已压缩".loc,
                                    fontSize = 10.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = colors.accentGreen
                                )
                            }
                        }
                    }
                    val tokensUnit = when (L10n.currentLang) {
                        L10n.AppLang.RU -> "токенов"
                        L10n.AppLang.ES, L10n.AppLang.PT_BR, L10n.AppLang.FR -> "tokens"
                        L10n.AppLang.ID, L10n.AppLang.IT -> "token"
                        L10n.AppLang.PL -> "tokenów"
                        L10n.AppLang.TH -> "โทเค็น"
                        L10n.AppLang.AR -> "Token"
                        L10n.AppLang.UK -> "токенів"
                        L10n.AppLang.HE -> "טוקנים"
                        L10n.AppLang.MS -> "token"
                        else -> "Tokens"
                    }
                    Text(
                        text = "${formatTokensCompact(meter.usedTokens)} / ${formatTokensCompact(meter.maxTokens)} $tokensUnit",
                        fontSize = 12.sp,
                        fontFamily = FontFamily.Monospace,
                        color = colors.textSecondary
                    )
                    meter.formattedModelRoute(configuredModelName)?.let { (routeText, isRouted) ->
                        val pillFg = if (isRouted) colors.accentIndigo else colors.textSecondary
                        val pillBg = if (isRouted) colors.accentIndigo.copy(alpha = 0.12f) else colors.surfaceVariant
                        Row(
                            modifier = Modifier
                                .padding(top = 3.dp)
                                .clip(CircleShape)
                                .background(pillBg)
                                .padding(horizontal = 7.dp, vertical = 2.5.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.dp)
                        ) {
                            Icon(
                                imageVector = if (isRouted) Icons.Default.Hub else Icons.Default.Memory,
                                contentDescription = null,
                                tint = pillFg,
                                modifier = Modifier.size(11.dp)
                            )
                            Text(
                                text = routeText,
                                fontSize = 10.5.sp,
                                fontWeight = FontWeight.Medium,
                                fontFamily = FontFamily.Monospace,
                                color = pillFg,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    }
                }
                Box(
                    modifier = Modifier
                        .clip(CircleShape)
                        .background(accent.copy(alpha = 0.14f))
                        .padding(horizontal = 10.dp, vertical = 4.dp)
                ) {
                    Text(
                        text = L10n.formatPercent(pct, decimals = 1),
                        fontSize = 14.sp,
                        fontWeight = FontWeight.Bold,
                        fontFamily = FontFamily.Monospace,
                        color = accent
                    )
                }
            }

            // Linear meter bar
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(8.dp)
                    .clip(CircleShape)
                    .background(colors.textMuted.copy(alpha = 0.16f))
            ) {
                Box(
                    modifier = Modifier
                        .fillMaxWidth((pct.toFloat() / 100f).coerceIn(0.02f, 1f))
                        .fillMaxHeight()
                        .clip(CircleShape)
                        .background(accent)
                )
            }

            // KPI grid: TPS, TTFT, Stream duration
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                val secFmt2 = if (L10n.isRu() || L10n.isUk()) "%.2f с" else "%.2fs"
                val secFmt1 = if (L10n.isRu() || L10n.isUk()) "%.1f с" else "%.1fs"
                AuditMetricTile(
                    label = "输出速度".loc,
                    value = if (meter.tokensPerSecond > 0) String.format(L10n.numberLocale(), "%.1f t/s", meter.tokensPerSecond) else "--",
                    modifier = Modifier.weight(1f)
                )
                AuditMetricTile(
                    label = "首字延迟 (TTFT)".loc,
                    value = if (meter.timeToFirstTokenSec > 0) String.format(L10n.numberLocale(), secFmt2, meter.timeToFirstTokenSec) else "--",
                    modifier = Modifier.weight(1f)
                )
                AuditMetricTile(
                    label = "流式耗时".loc,
                    value = if (meter.streamingDurationSec > 0) String.format(L10n.numberLocale(), secFmt1, meter.streamingDurationSec) else "--",
                    modifier = Modifier.weight(1f)
                )
            }

            // Token breakdown card
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                    .padding(14.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Text(
                        text = "最近一步 Token 构成".loc,
                        fontSize = 12.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = colors.textSecondary
                    )
                    cacheWarmState?.let { warm ->
                        val (icon, tint, bg) = when (warm) {
                            is PromptCacheWarmState.Warm -> Triple(
                                Icons.Default.Bolt,
                                colors.accentGreen,
                                colors.accentGreen.copy(alpha = 0.13f)
                            )
                            is PromptCacheWarmState.Cooling -> Triple(
                                Icons.Default.Bolt,
                                colors.accentOrange,
                                colors.accentOrange.copy(alpha = 0.13f)
                            )
                            is PromptCacheWarmState.Cooled -> Triple(
                                Icons.Default.AcUnit,
                                colors.textMuted,
                                colors.surfaceVariant
                            )
                        }
                        Row(
                            modifier = Modifier
                                .clip(CircleShape)
                                .background(bg)
                                .padding(horizontal = 7.dp, vertical = 2.5.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(3.dp)
                        ) {
                            Icon(
                                imageVector = icon,
                                contentDescription = null,
                                tint = tint,
                                modifier = Modifier.size(11.dp)
                            )
                            Text(
                                text = formatPromptCacheWarmLabel(warm),
                                fontSize = 10.sp,
                                fontWeight = FontWeight.Medium,
                                fontFamily = FontFamily.Monospace,
                                color = tint,
                                maxLines = 1
                            )
                        }
                    }
                }
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    AuditBreakdownCell("输入".loc, formatTokensCompact(meter.inputTokens))
                    AuditBreakdownCell("缓存命中".loc, cacheHitDisplay, valueColor = cacheHitColor)
                    AuditBreakdownCell("输出".loc, formatTokensCompact(meter.outputTokens))
                    AuditBreakdownCell("思考".loc, formatTokensCompact(meter.thinkingTokens))
                }
                if (meter.hasSessionTotals()) {
                    HorizontalDivider(
                        color = colors.border,
                        thickness = 0.5.dp,
                        modifier = Modifier.padding(vertical = 2.dp)
                    )
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Text(
                            text = formatSessionTotalsHeader(meter.sessionSteps),
                            fontSize = 12.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = colors.textSecondary
                        )
                        if (sessionCostDisplay != null) {
                            Text(
                                text = sessionCostDisplay,
                                fontSize = 11.sp,
                                fontFamily = FontFamily.Monospace,
                                color = colors.textMuted
                            )
                        }
                    }
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        AuditBreakdownCell("输入".loc, formatTokensCompact(meter.sessionInputTokens))
                        AuditBreakdownCell("缓存命中".loc, sessionCacheHitDisplay)
                        AuditBreakdownCell("输出".loc, formatTokensCompact(meter.sessionOutputTokens))
                        AuditBreakdownCell("思考".loc, formatTokensCompact(meter.sessionThinkingTokens))
                    }
                    if (meter.subagentSteps > 0 || meter.subagentTotalTokens > 0L) {
                        val mainTokens = if (meter.mainSessionTotalTokens > 0L) {
                            meter.mainSessionTotalTokens
                        } else {
                            (meter.sessionTotalTokens - meter.subagentTotalTokens).coerceAtLeast(0L)
                        }
                        val mainSteps = if (meter.mainSessionSteps > 0) {
                            meter.mainSessionSteps
                        } else {
                            (meter.sessionSteps - meter.subagentSteps).coerceAtLeast(0)
                        }
                        val subCount = maxOf(meter.subagentCount, 1)
                        HorizontalDivider(
                            color = colors.border.copy(alpha = 0.65f),
                            thickness = 0.5.dp,
                            modifier = Modifier.padding(vertical = 2.dp)
                        )
                        Text(
                            text = when (L10n.currentLang) {
                                L10n.AppLang.EN -> "Session Token Breakdown"
                                L10n.AppLang.JA -> "累計トークン内訳"
                                L10n.AppLang.TR -> "Oturum Token Dökümü"
                                L10n.AppLang.VI -> "Chi tiết token phiên"
                                L10n.AppLang.KO -> "세션 토큰 세부 내역"
                                L10n.AppLang.PT_BR -> "Detalhamento de Tokens da Sessão"
                                L10n.AppLang.RU -> "Расход токенов за сессию"
                                L10n.AppLang.ES -> "Desglose de tokens de la sesión"
                                L10n.AppLang.DE -> "Sitzungs-Token-Aufschlüsselung"
                                L10n.AppLang.FR -> "Détail des tokens de la session"
                                L10n.AppLang.ID -> "Rincian Token Sesi"
                                L10n.AppLang.TH -> "รายละเอียดโทเค็นของเซสชัน"
                                L10n.AppLang.IT -> "Dettaglio token della sessione"
                                L10n.AppLang.PL -> "Podział tokenów sesji"
                                L10n.AppLang.AR -> "تفاصيل Token للجلسة"
                                L10n.AppLang.UK -> "Розподіл токенів сесії"
                                L10n.AppLang.HE -> "פירוט טוקנים בשיחה"
                                L10n.AppLang.MS -> "Pecahan token sesi"
                                L10n.AppLang.ZH_HANT -> "累計消耗分項明細"
                                L10n.AppLang.ZH -> "累计消耗分项明细"
                            },
                            fontSize = 11.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = colors.textSecondary
                        )
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Text(
                                text = when (L10n.currentLang) {
                                    L10n.AppLang.EN -> "Main Chat ($mainSteps steps)"
                                    L10n.AppLang.JA -> "メイン会話 ($mainSteps ステップ)"
                                    L10n.AppLang.TR -> "Ana Sohbet ($mainSteps adım)"
                                    L10n.AppLang.VI -> "Trò chuyện chính ($mainSteps bước)"
                                    L10n.AppLang.KO -> "메인 대화 (${mainSteps}단계)"
                                    L10n.AppLang.PT_BR -> "Chat Principal ($mainSteps etapas)"
                                    L10n.AppLang.RU -> "Основной чат ($mainSteps шаг.)"
                                    L10n.AppLang.ES -> "Chat principal (${L10n.esPlural(mainSteps, "paso", "pasos")})"
                                    L10n.AppLang.DE -> "Haupt-Chat ($mainSteps Schr.)"
                                    L10n.AppLang.FR -> "Chat principal (${L10n.frPlural(mainSteps, "étape", "étapes")})"
                                    L10n.AppLang.ID -> "Obrolan utama ($mainSteps langkah)"
                                    L10n.AppLang.TH -> "แชทหลัก ($mainSteps ขั้นตอน)"
                                    L10n.AppLang.IT -> "Chat principale (${L10n.itPlural(mainSteps, "passo", "passi")})"
                                    L10n.AppLang.PL -> "Główny czat (${L10n.plPlural(mainSteps, "krok", "kroki", "kroków")})"
                                    L10n.AppLang.AR -> "المحادثة الرئيسية (${L10n.arPlural(mainSteps, "0 خطوات", "خطوة واحدة", "خطوتان", "$mainSteps خطوات", "$mainSteps خطوة", "$mainSteps خطوة")})"
                                    L10n.AppLang.UK -> "Головний чат (${L10n.ukPlural(mainSteps, "крок", "кроки", "кроків")})"
                                    L10n.AppLang.HE -> "צ'אט ראשי (${L10n.hePlural(mainSteps, "שלב אחד", "2 שלבים", "$mainSteps שלבים")})"
                                    L10n.AppLang.MS -> "Sembang utama ($mainSteps langkah)"
                                    L10n.AppLang.ZH_HANT -> "主對話（$mainSteps 步）"
                                    L10n.AppLang.ZH -> "主对话（$mainSteps 步）"
                                },
                                fontSize = 11.5.sp,
                                color = colors.textSecondary
                            )
                            Text(
                                text = buildString {
                                    append(formatTokensCompact(mainTokens))
                                    if (meter.mainSessionCostUsd > 0.0001) {
                                        append(" · $${String.format(L10n.numberLocale(), "%.2f", meter.mainSessionCostUsd)}")
                                    }
                                },
                                fontSize = 11.5.sp,
                                fontFamily = FontFamily.Monospace,
                                color = colors.textPrimary
                            )
                        }
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Text(
                                text = when (L10n.currentLang) {
                                    L10n.AppLang.EN -> "Subagents ×$subCount (${meter.subagentSteps} steps)"
                                    L10n.AppLang.JA -> "サブエージェント ×$subCount (${meter.subagentSteps} ステップ)"
                                    L10n.AppLang.TR -> "Alt Ajanlar ×$subCount (${meter.subagentSteps} adım)"
                                    L10n.AppLang.VI -> "Subagent ×$subCount (${meter.subagentSteps} bước)"
                                    L10n.AppLang.KO -> "서브에이전트 ×$subCount (${meter.subagentSteps}단계)"
                                    L10n.AppLang.PT_BR -> "Subagentes ×$subCount (${meter.subagentSteps} etapas)"
                                    L10n.AppLang.RU -> "Субагенты ×$subCount (${meter.subagentSteps} шаг.)"
                                    L10n.AppLang.ES -> "Subagentes ×$subCount (${L10n.esPlural(meter.subagentSteps, "paso", "pasos")})"
                                    L10n.AppLang.DE -> "Subagenten ×$subCount (${meter.subagentSteps} Schr.)"
                                    L10n.AppLang.FR -> "Sous-agents ×$subCount (${L10n.frPlural(meter.subagentSteps, "étape", "étapes")})"
                                    L10n.AppLang.ID -> "Subagen ×$subCount (${meter.subagentSteps} langkah)"
                                    L10n.AppLang.TH -> "ซับเอเจนต์ ×$subCount (${meter.subagentSteps} ขั้นตอน)"
                                    L10n.AppLang.IT -> "Sub-agenti ×$subCount (${L10n.itPlural(meter.subagentSteps, "passo", "passi")})"
                                    L10n.AppLang.PL -> "Subagenci ×$subCount (${L10n.plPlural(meter.subagentSteps, "krok", "kroki", "kroków")})"
                                    L10n.AppLang.AR -> "وكلاء فرعيون ×$subCount (${L10n.arPlural(meter.subagentSteps, "0 خطوات", "خطوة واحدة", "خطوتان", "${meter.subagentSteps} خطوات", "${meter.subagentSteps} خطوة", "${meter.subagentSteps} خطوة")})"
                                    L10n.AppLang.UK -> "Субагенти ×$subCount (${L10n.ukPlural(meter.subagentSteps, "крок", "кроки", "кроків")})"
                                    L10n.AppLang.HE -> "תת-סוכנים ×$subCount (${L10n.hePlural(meter.subagentSteps, "שלב אחד", "2 שלבים", "${meter.subagentSteps} שלבים")})"
                                    L10n.AppLang.MS -> "Subejen ×$subCount (${meter.subagentSteps} langkah)"
                                    L10n.AppLang.ZH_HANT -> "子智慧體 ×$subCount（${meter.subagentSteps} 步）"
                                    L10n.AppLang.ZH -> "子代理 ×$subCount（${meter.subagentSteps} 步）"
                                },
                                fontSize = 11.5.sp,
                                color = colors.accentIndigo
                            )
                            Text(
                                text = buildString {
                                    append(formatTokensCompact(meter.subagentTotalTokens))
                                    if (meter.subagentCostUsd > 0.0001) {
                                        append(" · $${String.format(L10n.numberLocale(), "%.2f", meter.subagentCostUsd)}")
                                    }
                                },
                                fontSize = 11.5.sp,
                                fontFamily = FontFamily.Monospace,
                                color = colors.accentIndigo
                            )
                        }
                    }
                }
            }

            if (isMissStreak) {
                val streak = maxOf(meter.cacheMissStreak, 2)
                val uncached = formatTokensCompact(if (meter.cacheMissTokens > 0L) meter.cacheMissTokens else meter.inputTokens)
                AuditCacheNoticeBanner(
                    icon = Icons.Default.Warning,
                    text = formatCacheMissNotice(streak, uncached)
                )
            } else if (staleIdleMins != null) {
                AuditCacheNoticeBanner(
                    icon = Icons.Default.AcUnit,
                    text = formatStaleCacheNotice(staleIdleMins, formatTokensCompact(meter.usedTokens))
                )
            } else if (meter.isOverflow || pct >= 95.0) {
                AuditCacheNoticeBanner(
                    icon = Icons.Default.Warning,
                    text = formatCompactionFullNotice(Math.round(pct).toInt())
                )
            } else if (pct >= 75.0) {
                AuditCacheNoticeBanner(
                    icon = Icons.Default.Compress,
                    text = formatCompactionApproachingNotice(Math.round(pct).toInt())
                )
            }

            // Collapsed-by-default Context Breakdown ("What ate the context" Top-3)
            val breakdown = meter.breakdown
            if (breakdown != null && breakdown.categories.isNotEmpty()) {
                var breakdownExpanded by remember { mutableStateOf(false) }
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(12.dp))
                        .background(colors.surface)
                        .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                ) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable { breakdownExpanded = !breakdownExpanded }
                            .padding(horizontal = 14.dp, vertical = 11.dp),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Text(
                            text = "上下文占用分布".loc,
                            fontSize = 12.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = colors.textPrimary
                        )
                        Icon(
                            imageVector = if (breakdownExpanded) Icons.Default.ExpandLess else Icons.Default.ExpandMore,
                            contentDescription = null,
                            tint = colors.textMuted,
                            modifier = Modifier.size(18.dp)
                        )
                    }
                    if (breakdownExpanded) {
                        HorizontalDivider(color = colors.border, thickness = 0.5.dp)
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(14.dp),
                            verticalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            fun categoryColor(key: String): Color = when (key) {
                                "tools" -> colors.accentOrange
                                "conversation" -> colors.accentBlue
                                "thinking" -> colors.accentIndigo
                                else -> Color(0xFF0EA5E9)
                            }
                            fun categoryLabel(key: String): String = when (key) {
                                "tools" -> when (L10n.currentLang) {
                                    L10n.AppLang.EN -> "Tools & Output"
                                    L10n.AppLang.JA -> "ツール出力"
                                    L10n.AppLang.TR -> "Araçlar ve Çıktı"
                                    L10n.AppLang.VI -> "Công cụ & Kết quả"
                                    L10n.AppLang.KO -> "도구 및 출력"
                                    L10n.AppLang.PT_BR -> "Ferramentas e Saída"
                                    L10n.AppLang.RU -> "Инструменты и вывод"
                                    L10n.AppLang.ES -> "Herramientas y salida"
                                    L10n.AppLang.DE -> "Tools & Ausgabe"
                                    L10n.AppLang.FR -> "Outils et sorties"
                                    L10n.AppLang.ID -> "Alat & Output"
                                    L10n.AppLang.TH -> "เครื่องมือและผลลัพธ์"
                                    L10n.AppLang.IT -> "Strumenti e output"
                                    L10n.AppLang.PL -> "Narzędzia i wyniki"
                                    L10n.AppLang.AR -> "الأدوات والمخرجات"
                                    L10n.AppLang.UK -> "Інструменти й вивід"
                                    L10n.AppLang.HE -> "כלים ופלטים"
                                    L10n.AppLang.MS -> "Alat & output"
                                    L10n.AppLang.ZH_HANT -> "工具與指令"
                                    L10n.AppLang.ZH -> "工具与命令"
                                }
                                "conversation" -> when (L10n.currentLang) {
                                    L10n.AppLang.EN -> "Conversation"
                                    L10n.AppLang.JA -> "会話履歴"
                                    L10n.AppLang.TR -> "Sohbet"
                                    L10n.AppLang.VI -> "Cuộc trò chuyện"
                                    L10n.AppLang.KO -> "대화 내용"
                                    L10n.AppLang.PT_BR -> "Conversa"
                                    L10n.AppLang.RU -> "Диалог"
                                    L10n.AppLang.ES -> "Conversación"
                                    L10n.AppLang.DE -> "Gespräch"
                                    L10n.AppLang.FR -> "Conversation"
                                    L10n.AppLang.ID -> "Percakapan"
                                    L10n.AppLang.TH -> "บทสนทนา"
                                    L10n.AppLang.IT -> "Conversazione"
                                    L10n.AppLang.PL -> "Rozmowa"
                                    L10n.AppLang.AR -> "المحادثة"
                                    L10n.AppLang.UK -> "Діалог"
                                    L10n.AppLang.HE -> "שיחה"
                                    L10n.AppLang.MS -> "Perbualan"
                                    L10n.AppLang.ZH_HANT -> "對話正文"
                                    L10n.AppLang.ZH -> "对话正文"
                                }
                                "thinking" -> when (L10n.currentLang) {
                                    L10n.AppLang.EN -> "Thinking"
                                    L10n.AppLang.JA -> "思考プロセス"
                                    L10n.AppLang.TR -> "Düşünme"
                                    L10n.AppLang.VI -> "Suy luận"
                                    L10n.AppLang.KO -> "사고 과정"
                                    L10n.AppLang.PT_BR -> "Pensamento"
                                    L10n.AppLang.RU -> "Размышления"
                                    L10n.AppLang.ES -> "Razonamiento"
                                    L10n.AppLang.DE -> "Denken"
                                    L10n.AppLang.FR -> "Réflexion"
                                    L10n.AppLang.ID -> "Penalaran"
                                    L10n.AppLang.TH -> "การคิดวิเคราะห์"
                                    L10n.AppLang.IT -> "Ragionamento"
                                    L10n.AppLang.PL -> "Rozumowanie"
                                    L10n.AppLang.AR -> "التفكير"
                                    L10n.AppLang.UK -> "Міркування"
                                    L10n.AppLang.HE -> "חשיבה"
                                    L10n.AppLang.MS -> "Penaakulan"
                                    L10n.AppLang.ZH_HANT -> "深度思考"
                                    L10n.AppLang.ZH -> "深度思考"
                                }
                                else -> when (L10n.currentLang) {
                                    L10n.AppLang.EN -> "System & Files"
                                    L10n.AppLang.JA -> "システム・添付"
                                    L10n.AppLang.TR -> "Sistem ve Dosyalar"
                                    L10n.AppLang.VI -> "Hệ thống & Tệp"
                                    L10n.AppLang.KO -> "시스템 및 파일"
                                    L10n.AppLang.PT_BR -> "Sistema e Arquivos"
                                    L10n.AppLang.RU -> "Система и файлы"
                                    L10n.AppLang.ES -> "Sistema y archivos"
                                    L10n.AppLang.DE -> "System & Dateien"
                                    L10n.AppLang.FR -> "Système et fichiers"
                                    L10n.AppLang.ID -> "Sistem & File"
                                    L10n.AppLang.TH -> "ระบบและไฟล์"
                                    L10n.AppLang.IT -> "Sistema e file"
                                    L10n.AppLang.PL -> "System i pliki"
                                    L10n.AppLang.AR -> "النظام والملفات"
                                    L10n.AppLang.UK -> "Система і файли"
                                    L10n.AppLang.HE -> "מערכת וקבצים"
                                    L10n.AppLang.MS -> "Sistem & fail"
                                    L10n.AppLang.ZH_HANT -> "系統與附件"
                                    L10n.AppLang.ZH -> "系统与附件"
                                }
                            }

                            // 4-color proportional bar
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .height(8.dp)
                                    .clip(CircleShape),
                                horizontalArrangement = Arrangement.spacedBy(2.dp)
                            ) {
                                breakdown.categories.filter { it.percent > 0.2 }.forEach { cat ->
                                    Box(
                                        modifier = Modifier
                                            .weight(cat.percent.toFloat().coerceAtLeast(1.5f))
                                            .fillMaxHeight()
                                            .clip(RoundedCornerShape(3.dp))
                                            .background(categoryColor(cat.key))
                                    )
                                }
                            }

                            // Category rows
                            Column(verticalArrangement = Arrangement.spacedBy(5.dp)) {
                                breakdown.categories.forEach { cat ->
                                    Row(
                                        modifier = Modifier.fillMaxWidth(),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                                    ) {
                                        Box(
                                            modifier = Modifier
                                                .size(7.dp)
                                                .clip(CircleShape)
                                                .background(categoryColor(cat.key))
                                        )
                                        Text(
                                            text = categoryLabel(cat.key),
                                            fontSize = 11.5.sp,
                                            color = colors.textSecondary,
                                            modifier = Modifier.weight(1f)
                                        )
                                        Text(
                                            text = formatTokensCompact(cat.tokens),
                                            fontSize = 11.sp,
                                            fontFamily = FontFamily.Monospace,
                                            fontWeight = FontWeight.SemiBold,
                                            color = colors.textPrimary
                                        )
                                        Text(
                                            text = L10n.formatPercent(cat.percent, decimals = 0),
                                            fontSize = 10.5.sp,
                                            fontFamily = FontFamily.Monospace,
                                            color = colors.textMuted,
                                            modifier = Modifier.width(34.dp)
                                        )
                                    }
                                }
                            }

                            if (breakdown.topConsumers.isNotEmpty()) {
                                HorizontalDivider(color = colors.border, thickness = 0.5.dp)
                                Text(
                                    text = when (L10n.currentLang) {
                                        L10n.AppLang.EN -> "Top 3 Heaviest Steps"
                                        L10n.AppLang.JA -> "消費量 Top 3 ステップ"
                                        L10n.AppLang.TR -> "En Çok Token Harcayan 3 Adım"
                                        L10n.AppLang.VI -> "Top 3 bước tốn nhiều nhất"
                                        L10n.AppLang.KO -> "토큰 소비 Top 3 단계"
                                        L10n.AppLang.PT_BR -> "Top 3 Etapas Mais Pesadas"
                                        L10n.AppLang.RU -> "Топ-3 самых тяжёлых шага"
                                        L10n.AppLang.ES -> "Top 3 pasos más pesados"
                                        L10n.AppLang.DE -> "Top 3 tokenintensivste Schritte"
                                        L10n.AppLang.FR -> "Top 3 des étapes les plus lourdes"
                                        L10n.AppLang.ID -> "3 langkah terberat"
                                        L10n.AppLang.TH -> "3 ขั้นตอนที่ใช้มากที่สุด"
                                        L10n.AppLang.IT -> "Top 3 passaggi più pesanti"
                                        L10n.AppLang.PL -> "3 najbardziej zasobożerne kroki"
                                        L10n.AppLang.AR -> "أثقل 3 خطوات استهلاكاً"
                                        L10n.AppLang.UK -> "Топ-3 найважчі кроки"
                                        L10n.AppLang.HE -> "3 השלבים הכבדים ביותר"
                                        L10n.AppLang.MS -> "3 langkah paling berat"
                                        L10n.AppLang.ZH_HANT -> "佔用最高 Top 3"
                                        L10n.AppLang.ZH -> "占用最高 Top 3"
                                    },
                                    fontSize = 11.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = colors.textMuted
                                )
                                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                                    breakdown.topConsumers.take(3).forEachIndexed { idx, consumer ->
                                        val targetId = consumer.messageId?.takeIf { it.isNotBlank() }
                                        val clickable = targetId != null && onJumpToMessage != null
                                        Row(
                                            modifier = Modifier
                                                .fillMaxWidth()
                                                .clip(RoundedCornerShape(8.dp))
                                                .background(colors.surfaceVariant.copy(alpha = 0.45f))
                                                .then(
                                                    if (clickable) {
                                                        Modifier.clickable {
                                                            onDismiss()
                                                            onJumpToMessage?.invoke(targetId!!)
                                                        }
                                                    } else {
                                                        Modifier
                                                    }
                                                )
                                                .padding(horizontal = 10.dp, vertical = 7.dp),
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(6.dp)
                                        ) {
                                            Text(
                                                text = "#${idx + 1}",
                                                fontSize = 10.5.sp,
                                                fontFamily = FontFamily.Monospace,
                                                fontWeight = FontWeight.Bold,
                                                color = colors.textMuted
                                            )
                                            Text(
                                                text = consumer.label.ifBlank { consumer.kind },
                                                fontSize = 11.5.sp,
                                                color = colors.textPrimary,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis,
                                                modifier = Modifier.weight(1f)
                                            )
                                            Text(
                                                text = "~${formatTokensCompact(consumer.tokens)}",
                                                fontSize = 11.sp,
                                                fontFamily = FontFamily.Monospace,
                                                fontWeight = FontWeight.SemiBold,
                                                color = colors.accentOrange
                                            )
                                            if (clickable) {
                                                Icon(
                                                    imageVector = Icons.AutoMirrored.Filled.NavigateNext,
                                                    contentDescription = null,
                                                    tint = colors.textMuted,
                                                    modifier = Modifier.size(14.dp)
                                                )
                                            }
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            }

            // Action buttons
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                if (canCompact) {
                    Button(
                        onClick = {
                            onDismiss()
                            onCompact()
                        },
                        colors = ButtonDefaults.buttonColors(containerColor = colors.accentOrange),
                        shape = RoundedCornerShape(12.dp),
                        contentPadding = PaddingValues(horizontal = 10.dp, vertical = 10.dp),
                        modifier = Modifier.weight(1f)
                    ) {
                        CompactChevronsIcon(
                            modifier = Modifier.size(14.dp),
                            tint = Color.White
                        )
                        Spacer(modifier = Modifier.width(5.dp))
                        Text(
                            text = "一键压缩".loc,
                            fontSize = 13.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            softWrap = false,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }
                OutlinedButton(
                    onClick = {
                        onDismiss()
                        onStartNewSession()
                    },
                    shape = RoundedCornerShape(12.dp),
                    contentPadding = PaddingValues(horizontal = 10.dp, vertical = 10.dp),
                    modifier = Modifier.weight(1f)
                ) {
                    Icon(
                        imageVector = Icons.Default.AddCircleOutline,
                        contentDescription = null,
                        modifier = Modifier.size(16.dp)
                    )
                    Spacer(modifier = Modifier.width(5.dp))
                    Text(
                        text = "开启新会话".loc,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        softWrap = false,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }
        }
    }
}

@Composable
private fun AuditMetricTile(
    label: String,
    value: String,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    Column(
        modifier = modifier
            .clip(RoundedCornerShape(10.dp))
            .background(colors.surface)
            .border(0.5.dp, colors.border, RoundedCornerShape(10.dp))
            .padding(horizontal = 10.dp, vertical = 8.dp),
        verticalArrangement = Arrangement.spacedBy(3.dp)
    ) {
        Text(text = label, fontSize = 10.sp, color = colors.textMuted, maxLines = 1)
        Text(
            text = value,
            fontSize = 14.sp,
            fontWeight = FontWeight.Bold,
            fontFamily = FontFamily.Monospace,
            color = colors.textPrimary,
            maxLines = 1
        )
    }
}

@Composable
private fun AuditBreakdownCell(
    label: String,
    value: String,
    valueColor: Color? = null
) {
    val colors = AntigravityTheme.colors
    Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
        Text(text = label, fontSize = 10.sp, color = colors.textMuted)
        Text(
            text = value,
            fontSize = 12.sp,
            fontWeight = FontWeight.SemiBold,
            fontFamily = FontFamily.Monospace,
            color = valueColor ?: colors.textPrimary,
            maxLines = 1,
            softWrap = false
        )
    }
}

@Composable
private fun AuditCacheNoticeBanner(
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    text: String
) {
    val colors = AntigravityTheme.colors
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(10.dp))
            .background(colors.accentOrange.copy(alpha = if (colors.isDark) 0.14f else 0.10f))
            .border(0.7.dp, colors.accentOrange.copy(alpha = 0.30f), RoundedCornerShape(10.dp))
            .padding(horizontal = 12.dp, vertical = 10.dp),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalAlignment = Alignment.Top
    ) {
        Icon(
            imageVector = icon,
            contentDescription = null,
            tint = colors.accentOrange,
            modifier = Modifier
                .padding(top = 1.dp)
                .size(14.dp)
        )
        Text(
            text = text,
            fontSize = 12.sp,
            lineHeight = 17.sp,
            color = colors.textPrimary.copy(alpha = 0.88f)
        )
    }
}

private fun formatIdleDurationText(minutes: Int): String {
    val hours = minutes / 60
    val rem = minutes % 60
    return when (L10n.currentLang) {
        L10n.AppLang.EN -> when {
            minutes < 60 -> "$minutes min"
            rem == 0 -> "${hours}h"
            else -> "${hours}h ${rem}m"
        }
        L10n.AppLang.JA -> when {
            minutes < 60 -> "$minutes 分"
            rem == 0 -> "$hours 時間"
            else -> "$hours 時間 $rem 分"
        }
        L10n.AppLang.TR -> when {
            minutes < 60 -> "$minutes dk"
            rem == 0 -> "$hours sa"
            else -> "$hours sa $rem dk"
        }
        L10n.AppLang.VI -> when {
            minutes < 60 -> "$minutes phút"
            rem == 0 -> "$hours giờ"
            else -> "$hours giờ $rem phút"
        }
        L10n.AppLang.KO -> when {
            minutes < 60 -> "${minutes}분"
            rem == 0 -> "${hours}시간"
            else -> "${hours}시간 ${rem}분"
        }
        L10n.AppLang.PT_BR -> when {
            minutes < 60 -> "$minutes min"
            rem == 0 -> "${hours}h"
            else -> "${hours}h ${rem}m"
        }
        L10n.AppLang.RU -> when {
            minutes < 60 -> "$minutes мин"
            rem == 0 -> "$hours ч"
            else -> "$hours ч $rem мин"
        }
        L10n.AppLang.ES -> when {
            minutes < 60 -> "$minutes min"
            rem == 0 -> "${hours}h"
            else -> "${hours}h ${rem}m"
        }
        L10n.AppLang.DE -> when {
            minutes < 60 -> "$minutes Min."
            rem == 0 -> "$hours Std."
            else -> "$hours Std. $rem Min."
        }
        L10n.AppLang.FR -> when {
            minutes < 60 -> "$minutes min"
            rem == 0 -> "${hours}h"
            else -> "${hours}h ${rem}min"
        }
        L10n.AppLang.ID -> when {
            minutes < 60 -> "$minutes mnt"
            rem == 0 -> "$hours jam"
            else -> "$hours jam $rem mnt"
        }
        L10n.AppLang.TH -> when {
            minutes < 60 -> "$minutes นาที"
            rem == 0 -> "$hours ชม."
            else -> "$hours ชม. $rem นาที"
        }
        L10n.AppLang.IT -> when {
            minutes < 60 -> "$minutes min"
            rem == 0 -> "${hours}h"
            else -> "${hours}h ${rem}min"
        }
        L10n.AppLang.PL -> when {
            minutes < 60 -> "$minutes min"
            rem == 0 -> "$hours godz."
            else -> "$hours godz. $rem min"
        }
        L10n.AppLang.AR -> when {
            minutes < 60 -> "$minutes د"
            rem == 0 -> "$hours س"
            else -> "$hours س $rem د"
        }
        L10n.AppLang.UK -> when {
            minutes < 60 -> "$minutes хв"
            rem == 0 -> "$hours год"
            else -> "$hours год $rem хв"
        }
        L10n.AppLang.HE -> when {
            minutes < 60 -> "$minutes ד׳"
            rem == 0 -> "$hours ש׳"
            else -> "$hours ש׳ $rem ד׳"
        }
        L10n.AppLang.MS -> when {
            minutes < 60 -> "$minutes min"
            rem == 0 -> "$hours jam"
            else -> "$hours jam $rem min"
        }
        L10n.AppLang.ZH_HANT -> when {
            minutes < 60 -> "$minutes 分鐘"
            rem == 0 -> "$hours 小時"
            else -> "$hours 小時 $rem 分鐘"
        }
        L10n.AppLang.ZH -> when {
            minutes < 60 -> "$minutes 分钟"
            rem == 0 -> "$hours 小时"
            else -> "$hours 小时 $rem 分钟"
        }
    }
}

private fun formatCacheMissNotice(streak: Int, uncached: String): String = when (L10n.currentLang) {
    L10n.AppLang.EN -> "$streak consecutive cache misses ($uncached uncached input) may drain weekly quota faster. Consider compacting or starting a new session."
    L10n.AppLang.JA -> "直近 $streak ステップ連続でキャッシュ未命中（再計算 $uncached）。週間クォータを急消費する恐れがあります。圧縮または新規チャットをおすすめします。"
    L10n.AppLang.TR -> "Art arda $streak önbellek ıskası ($uncached önbelleksiz girdi) haftalık kotayı hızlı tüketebilir. Sıkıştırma yapın veya yeni sohbet başlatın."
    L10n.AppLang.VI -> "$streak lần trượt bộ nhớ đệm liên tiếp ($uncached đầu vào không đệm) có thể tiêu hao nhanh hạn mức tuần. Nên nén ngữ cảnh hoặc mở phiên mới."
    L10n.AppLang.KO -> "${streak}회 연속 캐시 미스(미캐시 입력 $uncached)로 주간 할당량이 빠르게 소진될 수 있어요. 압축하거나 새 대화를 시작해 보세요."
    L10n.AppLang.PT_BR -> "$streak falhas consecutivas de cache ($uncached de entrada sem cache) podem consumir a cota semanal mais rápido. Considere compactar ou iniciar uma nova sessão."
    L10n.AppLang.RU -> {
        val absN = kotlin.math.abs(streak)
        val isOne = absN % 10 == 1 && absN % 100 != 11
        val verb = if (isOne) "может" else "могут"
        "${L10n.ruPlural(streak, "промах", "промаха", "промахов")} кэша подряд ($uncached без кэша) $verb ускорить расход недельной квоты. Рекомендуем сжать контекст или начать новый чат."
    }
    L10n.AppLang.ES -> if (streak == 1) {
        "1 fallo de caché consecutivo ($uncached de entrada sin caché) puede agotar la cuota semanal más rápido. Considera compactar o iniciar una nueva sesión."
    } else {
        "$streak fallos de caché consecutivos ($uncached de entrada sin caché) pueden agotar la cuota semanal más rápido. Considera compactar o iniciar una nueva sesión."
    }
    L10n.AppLang.DE -> if (streak == 1) {
        "1 Cache-Miss in Folge ($uncached ungecached) kann das Wochenkontingent schneller aufbrauchen. Komprimieren oder neuen Chat starten empfohlen."
    } else {
        "$streak Cache-Misses in Folge ($uncached ungecached) können das Wochenkontingent schneller aufbrauchen. Komprimieren oder neuen Chat starten empfohlen."
    }
    L10n.AppLang.FR -> if (streak <= 1) {
        "$streak défaut de cache consécutif ($uncached d'entrée non mise en cache) peut accélérer l'usage du quota hebdo. Envisagez de compacter ou d'ouvrir un nouveau chat."
    } else {
        "$streak défauts de cache consécutifs ($uncached d'entrée non mise en cache) peuvent accélérer l'usage du quota hebdo. Envisagez de compacter ou d'ouvrir un nouveau chat."
    }
    L10n.AppLang.ID -> "$streak cache miss berturut-turut ($uncached input tanpa cache) dapat menguras kuota mingguan lebih cepat. Pertimbangkan kompresi konteks atau mulai obrolan baru."
    L10n.AppLang.TH -> "แคชพลาดติดต่อกัน $streak ครั้ง (อินพุตไม่ติดแคช $uncached) อาจทำให้โควตารายสัปดาห์หมดเร็วขึ้น แนะนำให้บีบอัดบริบทหรือเริ่มแชทใหม่"
    L10n.AppLang.IT -> if (streak == 1) {
        "$streak cache miss consecutivo ($uncached input senza cache) può consumare più velocemente la quota settimanale. Valuta di compattare o avviare una nuova chat."
    } else {
        "$streak cache miss consecutivi ($uncached input senza cache) possono consumare più velocemente la quota settimanale. Valuta di compattare o avviare una nuova chat."
    }
    L10n.AppLang.PL -> "${L10n.plPlural(streak, "kolejne pudło", "kolejne pudła", "kolejnych pudeł")} cache ($uncached wejścia bez cache) może szybciej zużywać limit tygodniowy. Rozważ kompresję kontekstu lub nowy czat."
    L10n.AppLang.AR -> "${L10n.arPlural(streak, "0 حالات إخفاق", "إخفاق متتالٍ واحد", "إخفاقان متتاليان", "$streak حالات إخفاق متتالية", "$streak حالة إخفاق متتالية", "$streak حالة إخفاق متتالية")} في Cache ($uncached مدخلات غير مخزّنة) قد تستهلك الحصة الأسبوعية بشكل أسرع. فكّر في ضغط السياق أو بدء محادثة جديدة."
    L10n.AppLang.UK -> "${L10n.ukPlural(streak, "послідовний промах", "послідовні промахи", "послідовних промахів")} кешу ($uncached некешованого вводу) може швидше витрачати тижневу квоту. Спробуйте стиснути контекст або почати новий чат."
    L10n.AppLang.HE -> "${L10n.hePlural(streak, "החטאת מטמון רצופה אחת", "2 החטאות מטמון רצופות", "$streak החטאות מטמון רצופות")} ($uncached קלט לא שמור) עלולות לצרוך את המכסה השבועית מהר יותר. שקול לדחוס הקשר או לפתוח צ'אט חדש."
    L10n.AppLang.MS -> "$streak kegagalan cache berturut-turut ($uncached input tanpa cache) boleh menggunakan kuota mingguan dengan lebih cepat. Pertimbangkan untuk memampatkan konteks atau memulakan sembang baharu."
    L10n.AppLang.ZH_HANT -> "近 $streak 步均未命中快取（累計重算 $uncached），可能正在加速消耗週額度，建議壓縮或開啟新對話。"
    L10n.AppLang.ZH -> "近 $streak 步均未命中缓存（累计重算 $uncached），可能正在加速消耗周额度，建议压缩或开启新会话。"
}

private fun formatStaleCacheNotice(minutes: Int, usedText: String): String {
    val idleText = formatIdleDurationText(minutes)
    return when (L10n.currentLang) {
        L10n.AppLang.EN -> "Idle for $idleText — prompt cache for ~$usedText context may have expired. Continuing may recompute full input; consider compacting or starting a new session."
        L10n.AppLang.JA -> "$idleText 間アイドル状態です。約 $usedText のキャッシュが失効している可能性があります。このまま続行すると入力を再計算するため、圧縮または新規チャットをおすすめします。"
        L10n.AppLang.TR -> "$idleText boyunca boşta kaldı — ~$usedText bağlamlık istem önbelleği süresi dolmuş olabilir. Devam etmek tüm girdiyi yeniden hesaplayabilir; sıkıştırma yapın veya yeni sohbet başlatın."
        L10n.AppLang.VI -> "Nhàn rỗi $idleText — bộ nhớ đệm cho khoảng $usedText ngữ cảnh có thể đã hết hạn. Tiếp tục có thể phải tính lại toàn bộ đầu vào; nên nén hoặc mở phiên mới."
        L10n.AppLang.KO -> "$idleText 동안 유휴 상태였어요. 약 $usedText 컨텍스트의 프롬프트 캐시가 만료되었을 수 있어요. 계속하면 전체 입력을 다시 계산하므로 압축하거나 새 대화를 시작해 보세요."
        L10n.AppLang.PT_BR -> "Ocioso por $idleText — o cache de prompt para ~$usedText de contexto pode ter expirado. Continuar pode recalcular toda a entrada; considere compactar ou iniciar uma nova sessão."
        L10n.AppLang.RU -> "Простой $idleText — кэш промпта для ~$usedText контекста мог истечь. Продолжение пересчитает весь ввод; лучше сжать контекст или начать новый чат."
        L10n.AppLang.ES -> "Inactivo durante $idleText — la caché del prompt para ~$usedText de contexto puede haber expirado. Continuar podría recalcular toda la entrada; considera compactar o iniciar una nueva sesión."
        L10n.AppLang.DE -> "Seit $idleText inaktiv — der Prompt-Cache für ~$usedText Kontext ist evtl. abgelaufen. Fortsetzen berechnet den gesamten Input neu; Komprimieren oder neuer Chat empfohlen."
        L10n.AppLang.FR -> "Inactif depuis $idleText — le cache de prompt pour ~$usedText de contexte a peut-être expiré. Continuer peut recalculer toute l'entrée ; pensez à compacter ou ouvrir un nouveau chat."
        L10n.AppLang.ID -> "Diam selama $idleText — cache prompt untuk konteks ~$usedText mungkin sudah kedaluwarsa. Melanjutkan dapat menghitung ulang seluruh input; pertimbangkan kompresi atau mulai obrolan baru."
        L10n.AppLang.TH -> "ไม่ได้ใช้งานมา $idleText — แคชพรอมต์สำหรับบริบท ~$usedText อาจหมดอายุแล้ว การทำต่ออาจต้องคำนวณอินพุตใหม่ทั้งหมด แนะนำให้บีบอัดหรือเริ่มแชทใหม่"
        L10n.AppLang.IT -> "Inattivo da $idleText — la cache del prompt per ~$usedText di contesto potrebbe essere scaduta. Continuare può ricalcolare l'intero input; valuta di compattare o aprire una nuova chat."
        L10n.AppLang.PL -> "Bezczynność przez $idleText — cache promptu dla kontekstu ~$usedText mogła wygasnąć. Kontynuacja może przeliczyć całe wejście; rozważ kompresję lub nowy czat."
        L10n.AppLang.AR -> "خامل منذ $idleText — قد تكون صلاحية ذاكرة التخزين المؤقت للسياق (~$usedText) قد انتهت. قد تؤدي المتابعة إلى إعادة حساب المدخلات بالكامل؛ فكّر في الضغط أو فتح محادثة جديدة."
        L10n.AppLang.UK -> "Бездіяльність $idleText — кеш промпта для контексту ~$usedText міг застаріти. Продовження може перерахувати весь ввід; спробуйте стиснути контекст або почати новий чат."
        L10n.AppLang.HE -> "ללא פעילות במשך $idleText — ייתכן שמטמון הפרומפט עבור הקשר של ~$usedText פג תוקף. המשך עשוי לחשב מחדש את כל הקלט; שקול לדחוס או לפתוח צ'אט חדש."
        L10n.AppLang.MS -> "Melahu selama $idleText — cache prom untuk konteks ~$usedText mungkin telah tamat tempoh. Meneruskan mungkin mengira semula keseluruhan input; pertimbangkan pemampatan atau sembang baharu."
        L10n.AppLang.ZH_HANT -> "已閒置 $idleText，約 $usedText 上下文快取可能已失效；直接續聊將重算輸入額度，建議先壓縮或開啟新對話。"
        L10n.AppLang.ZH -> "已闲置 $idleText，约 $usedText 上下文缓存可能已失效；直接续聊将重算输入额度，建议先压缩或开启新会话。"
    }
}

private fun formatSessionTotalsHeader(steps: Int): String = when (L10n.currentLang) {
    L10n.AppLang.EN -> if (steps > 0) "Session Total · $steps steps" else "Session Total"
    L10n.AppLang.JA -> if (steps > 0) "セッション累計 · $steps ステップ" else "セッション累計"
    L10n.AppLang.TR -> if (steps > 0) "Oturum Toplamı · $steps adım" else "Oturum Toplamı"
    L10n.AppLang.VI -> if (steps > 0) "Tổng phiên · $steps bước" else "Tổng phiên"
    L10n.AppLang.KO -> if (steps > 0) "세션 누적 · ${steps}단계" else "세션 누적"
    L10n.AppLang.PT_BR -> if (steps > 0) "Total da Sessão · $steps etapas" else "Total da Sessão"
    L10n.AppLang.RU -> if (steps > 0) "Итого за сессию · $steps шаг." else "Итого за сессию"
    L10n.AppLang.ES -> if (steps > 0) "Total de sesión · ${L10n.esPlural(steps, "paso", "pasos")}" else "Total de sesión"
    L10n.AppLang.DE -> if (steps > 0) "Sitzung gesamt · $steps Schr." else "Sitzung gesamt"
    L10n.AppLang.FR -> if (steps > 0) "Total session · ${L10n.frPlural(steps, "étape", "étapes")}" else "Total session"
    L10n.AppLang.ID -> if (steps > 0) "Total sesi · $steps langkah" else "Total sesi"
    L10n.AppLang.TH -> if (steps > 0) "รวมเซสชัน · $steps ขั้นตอน" else "รวมเซสชัน"
    L10n.AppLang.IT -> if (steps > 0) "Totale sessione · ${L10n.itPlural(steps, "passo", "passi")}" else "Totale sessione"
    L10n.AppLang.PL -> if (steps > 0) "Łącznie w sesji · ${L10n.plPlural(steps, "krok", "kroki", "kroków")}" else "Łącznie w sesji"
    L10n.AppLang.AR -> if (steps > 0) "إجمالي الجلسة · ${L10n.arPlural(steps, "0 خطوات", "خطوة واحدة", "خطوتان", "$steps خطوات", "$steps خطوة", "$steps خطوة")}" else "إجمالي الجلسة"
    L10n.AppLang.UK -> if (steps > 0) "Усього за сесію · ${L10n.ukPlural(steps, "крок", "кроки", "кроків")}" else "Усього за сесію"
    L10n.AppLang.HE -> if (steps > 0) "סה\"כ בשיחה · ${L10n.hePlural(steps, "שלב אחד", "2 שלבים", "$steps שלבים")}" else "סה\"כ בשיחה"
    L10n.AppLang.MS -> if (steps > 0) "Jumlah sesi · $steps langkah" else "Jumlah sesi"
    L10n.AppLang.ZH_HANT -> if (steps > 0) "本對話累計 · $steps 步" else "本對話累計"
    L10n.AppLang.ZH -> if (steps > 0) "本会话累计 · $steps 步" else "本会话累计"
}

private fun formatCompactionFullNotice(pct: Int): String = when (L10n.currentLang) {
    L10n.AppLang.EN -> "Context window is nearly full ($pct%) — auto-compaction or truncation may trigger at any time. Consider compacting now or starting a new session."
    L10n.AppLang.JA -> "コンテキスト上限間近（$pct%）です。自動圧縮や切り詰めが発生する恐れがあるため、今すぐ圧縮するか新規チャットをおすすめします。"
    L10n.AppLang.TR -> "Bağlam penceresi dolmak üzere (%$pct) — otomatik sıkıştırma veya kırpma her an tetiklenebilir. Şimdi sıkıştırın veya yeni sohbet başlatın."
    L10n.AppLang.VI -> "Cửa sổ ngữ cảnh sắp đầy ($pct%) — tự động nén hoặc cắt bớt có thể kích hoạt bất kỳ lúc nào. Nên nén ngay hoặc mở phiên mới."
    L10n.AppLang.KO -> "컨텍스트 창이 거의 가득 찼어요($pct%). 언제든 자동 압축이나 잘림이 발생할 수 있으니 지금 압축하거나 새 대화를 시작해 보세요."
    L10n.AppLang.PT_BR -> "A janela de contexto está quase cheia ($pct%) — a compactação automática ou o truncamento podem ocorrer a qualquer momento. Considere compactar agora ou iniciar uma nova sessão."
    L10n.AppLang.RU -> "Окно контекста почти заполнено ($pct%) — в любой момент может сработать автосжатие или обрезка. Рекомендуем сжать контекст сейчас или начать новый чат."
    L10n.AppLang.ES -> "La ventana de contexto está casi llena ($pct%) — la compactación automática o el recorte pueden activarse en cualquier momento. Considera compactar ahora o iniciar una nueva sesión."
    L10n.AppLang.DE -> "Kontextfenster fast voll ($pct%) — automatische Komprimierung oder Kürzung kann jederzeit auslösen. Jetzt komprimieren oder neuen Chat starten."
    L10n.AppLang.FR -> "Fenêtre de contexte presque pleine ($pct%) — une compaction automatique ou troncature peut se déclencher. Pensez à compacter maintenant ou à ouvrir un nouveau chat."
    L10n.AppLang.ID -> "Jendela konteks hampir penuh ($pct%) — kompresi otomatis atau pemotongan dapat terjadi sewaktu-waktu. Pertimbangkan kompresi sekarang atau mulai obrolan baru."
    L10n.AppLang.TH -> "หน้าต่างบริบทใกล้เต็มแล้ว ($pct%) — ระบบอาจบีบอัดหรือตัดทอนอัตโนมัติได้ทุกเมื่อ แนะนำให้บีบอัดตอนนี้หรือเริ่มแชทใหม่"
    L10n.AppLang.IT -> "Finestra di contesto quasi piena ($pct%) — la compattazione automatica o il troncamento può attivarsi in qualsiasi momento. Valuta di compattare ora o aprire una nuova chat."
    L10n.AppLang.PL -> "Okno kontekstu prawie pełne ($pct%) — automatyczna kompresja lub przycięcie może nastąpić w każdej chwili. Rozważ kompresję teraz lub rozpoczęcie nowego czatu."
    L10n.AppLang.AR -> "نافذة السياق شبه ممتلئة ($pct%) — قد يُفعَّل الضغط التلقائي أو الاقتطاع في أي لحظة. فكّر في الضغط الآن أو فتح محادثة جديدة."
    L10n.AppLang.UK -> "Вікно контексту майже заповнене ($pct%) — автоматичне стиснення або обрізання може спрацювати будь-коли. Спробуйте стиснути зараз або відкрити новий чат."
    L10n.AppLang.HE -> "חלון ההקשר כמעט מלא ($pct%) — דחיסה אוטומטית או קיצוץ עלולים להתרחש בכל רגע. שקול לדחוס עכשיו או לפתוח צ'אט חדש."
    L10n.AppLang.MS -> "Tetingkap konteks hampir penuh ($pct%) — pemampatan atau pemotongan automatik boleh berlaku pada bila-bila masa. Pertimbangkan untuk memampatkan sekarang atau memulakan sembang baharu."
    L10n.AppLang.ZH_HANT -> "上下文視窗已接近上限（$pct%），隨時可能觸發自動壓縮或截斷，建議先一鍵壓縮保留關鍵上下文，或開啟新對話。"
    L10n.AppLang.ZH -> "上下文窗口已接近上限（$pct%），随时可能触发自动压缩或截断，建议先一键压缩保留关键上下文，或开启新会话。"
}

private fun formatCompactionApproachingNotice(pct: Int): String = when (L10n.currentLang) {
    L10n.AppLang.EN -> "Context is at $pct%, approaching auto-compaction. Compacting before the next long step helps avoid redundant input cost."
    L10n.AppLang.JA -> "コンテキスト使用率が $pct% に達し、自動圧縮のしきい値に近づいています。長い作業の前に圧縮すると再入力コストを抑えられます。"
    L10n.AppLang.TR -> "Bağlam %$pct düzeyinde ve otomatik sıkıştırma eşiğine yaklaşıyor. Sonraki uzun adımdan önce sıkıştırmak gereksiz girdi maliyetini önler."
    L10n.AppLang.VI -> "Ngữ cảnh đã đạt $pct%, gần ngưỡng tự động nén. Nén trước bước dài tiếp theo giúp tránh chi phí tính lại đầu vào."
    L10n.AppLang.KO -> "컨텍스트가 $pct%에 도달해 자동 압축 임계값에 근접했어요. 다음 긴 작업 전에 압축하면 중복 입력 비용을 줄일 수 있어요."
    L10n.AppLang.PT_BR -> "O contexto está em $pct%, aproximando-se da compactação automática. Compactar antes da próxima etapa longa ajuda a evitar custos redundantes de entrada."
    L10n.AppLang.RU -> "Контекст заполнен на $pct% и приближается к автосжатию. Сжатие перед следующим длинным шагом снизит повторный расход токенов."
    L10n.AppLang.ES -> "El contexto está al $pct%, cerca de la compactación automática. Compactar antes del próximo paso largo ayuda a evitar costos redundantes de entrada."
    L10n.AppLang.DE -> "Kontext bei $pct%, nahe der automatischen Komprimierung. Vor dem nächsten großen Schritt zu komprimieren spart doppelten Input."
    L10n.AppLang.FR -> "Contexte à $pct%, proche de la compaction auto. Compacter avant la prochaine étape longue évite des coûts d'entrée redondants."
    L10n.AppLang.ID -> "Konteks di $pct%, mendekati kompresi otomatis. Kompresi sebelum langkah panjang berikutnya membantu menghindari biaya input berulang."
    L10n.AppLang.TH -> "บริบทอยู่ที่ $pct% ใกล้ถึงเกณฑ์บีบอัดอัตโนมัติ การบีบอัดก่อนเริ่มขั้นตอนยาวถัดไปจะช่วยลดต้นทุนอินพุตซ้ำซ้อน"
    L10n.AppLang.IT -> "Contesto al $pct%, vicino alla compattazione automatica. Compattare prima del prossimo passaggio lungo evita costi di input ridondanti."
    L10n.AppLang.PL -> "Kontekst zajęty w $pct%, blisko automatycznej kompresji. Kompresja przed kolejnym długim krokiem ograniczy zbędne zużycie wejścia."
    L10n.AppLang.AR -> "السياق عند $pct%، قريب من الضغط التلقائي. الضغط قبل الخطوة الطويلة التالية يجنّبك تكلفة مدخلات مكررة."
    L10n.AppLang.UK -> "Контекст заповнено на $pct%, близько до автоматичного стиснення. Стиснення перед наступним довгим кроком зменшить зайві витрати вводу."
    L10n.AppLang.HE -> "ההקשר עומד על $pct%, קרוב לדחיסה אוטומטית. דחיסה לפני השלב הארוך הבא תחסוך עלויות קלט מיותרות."
    L10n.AppLang.MS -> "Konteks pada $pct%, menghampiri pemampatan automatik. Pemampatan sebelum langkah panjang seterusnya mengelakkan kos input berulang."
    L10n.AppLang.ZH_HANT -> "上下文已用 $pct%，臨近自動壓縮閾值；繼續長任務前建議先一鍵壓縮，減少後續重複輸入消耗。"
    L10n.AppLang.ZH -> "上下文已用 $pct%，临近自动压缩阈值；继续长任务前建议先一键压缩，减少后续重复输入消耗。"
}

@Composable
fun RescueBubbleCard(
    errorText: String,
    onCompactClick: (() -> Unit)?,
    onStartNewSessionClick: (() -> Unit)?,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    Column(
        modifier = modifier
            .fillMaxWidth()
            .padding(vertical = 4.dp)
            .clip(RoundedCornerShape(14.dp))
            .background(colors.accentOrange.copy(alpha = if (colors.isDark) 0.14f else 0.09f))
            .border(1.dp, colors.accentOrange.copy(alpha = 0.35f), RoundedCornerShape(14.dp))
            .padding(14.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            Box(
                modifier = Modifier
                    .size(28.dp)
                    .clip(CircleShape)
                    .background(colors.accentOrange.copy(alpha = 0.18f)),
                contentAlignment = Alignment.Center
            ) {
                Icon(
                    imageVector = Icons.Default.Warning,
                    contentDescription = "Context Overflow",
                    tint = colors.accentOrange,
                    modifier = Modifier.size(16.dp)
                )
            }
            Column(verticalArrangement = Arrangement.spacedBy(1.dp)) {
                Text(
                    text = "上下文窗口已触及上限".loc,
                    fontSize = 14.sp,
                    fontWeight = FontWeight.Bold,
                    color = colors.accentOrange
                )
                Text(
                    text = "建议立即压缩历史对话或开启新会话继续工作".loc,
                    fontSize = 12.sp,
                    color = colors.textSecondary
                )
            }
        }

        if (errorText.isNotBlank()) {
            Text(
                text = errorText,
                fontSize = 11.sp,
                fontFamily = FontFamily.Monospace,
                color = colors.textMuted,
                maxLines = 3
            )
        }

        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            if (onCompactClick != null) {
                Button(
                    onClick = onCompactClick,
                    colors = ButtonDefaults.buttonColors(containerColor = colors.accentOrange),
                    shape = RoundedCornerShape(10.dp),
                    contentPadding = PaddingValues(horizontal = 12.dp, vertical = 6.dp),
                    modifier = Modifier.weight(1f)
                ) {
                    CompactChevronsIcon(
                        modifier = Modifier.size(13.dp),
                        tint = Color.White
                    )
                    Spacer(modifier = Modifier.width(5.dp))
                    Text("一键压缩 /compact".loc, fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
                }
            }
            if (onStartNewSessionClick != null) {
                OutlinedButton(
                    onClick = onStartNewSessionClick,
                    shape = RoundedCornerShape(10.dp),
                    contentPadding = PaddingValues(horizontal = 12.dp, vertical = 6.dp),
                    modifier = Modifier.weight(1f)
                ) {
                    Text("开启新会话".loc, fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
                }
            }
        }
    }
}

/**
 * 客户端风格的一键压缩上下收缩双箭头图标（chevron.down + chevron.up）
 */
@Composable
fun CompactChevronsIcon(
    modifier: Modifier = Modifier,
    tint: Color = LocalContentColor.current
) {
    Canvas(modifier = modifier) {
        val w = size.width
        val h = size.height
        val strokeWidth = 1.6f.dp.toPx()

        // Top chevron pointing down (v)
        val topPath = Path().apply {
            moveTo(w * 0.16f, h * 0.22f)
            lineTo(w * 0.5f, h * 0.44f)
            lineTo(w * 0.84f, h * 0.22f)
        }
        drawPath(
            path = topPath,
            color = tint,
            style = Stroke(width = strokeWidth, cap = StrokeCap.Round, join = StrokeJoin.Round)
        )

        // Bottom chevron pointing up (^)
        val bottomPath = Path().apply {
            moveTo(w * 0.16f, h * 0.78f)
            lineTo(w * 0.5f, h * 0.56f)
            lineTo(w * 0.84f, h * 0.78f)
        }
        drawPath(
            path = bottomPath,
            color = tint,
            style = Stroke(width = strokeWidth, cap = StrokeCap.Round, join = StrokeJoin.Round)
        )
    }
}

private fun formatPromptCacheWarmLabel(state: PromptCacheWarmState): String {
    fun fmtCountdown(sec: Int): String {
        val c = sec.coerceAtLeast(0)
        return String.format(Locale.US, "%d:%02d", c / 60, c % 60)
    }
    fun fmtElapsed(sec: Int): String {
        val mins = (sec / 60).coerceAtLeast(1)
        val h = mins / 60
        val rem = mins % 60
        if (mins < 60) return "$mins 分钟前".loc
        if (rem == 0) return "$h 小时前".loc
        val base = L10n.localizeResetFriendly("${h}h ${rem}m")
        return when (L10n.currentLang) {
            L10n.AppLang.ZH_HANT -> "$base 前"
            L10n.AppLang.JA -> "${base}前"
            L10n.AppLang.KO -> "$base 전"
            L10n.AppLang.TR -> "$base önce"
            L10n.AppLang.VI -> "$base trước"
            L10n.AppLang.PT_BR -> "há $base"
            L10n.AppLang.RU -> "$base назад"
            L10n.AppLang.ES -> "hace $base"
            L10n.AppLang.DE -> "vor $base"
            L10n.AppLang.FR -> "il y a $base"
            L10n.AppLang.ID -> "$base lalu"
            L10n.AppLang.TH -> "$base ที่แล้ว"
            L10n.AppLang.IT -> "$base fa"
            L10n.AppLang.PL -> "$base temu"
            L10n.AppLang.AR -> "منذ $base"
            L10n.AppLang.UK -> "$base тому"
            L10n.AppLang.HE -> "לפני $base"
            L10n.AppLang.MS -> "$base lalu"
            L10n.AppLang.EN -> "$base ago"
            L10n.AppLang.ZH -> "$base 前"
        }
    }
    return when (state) {
        is PromptCacheWarmState.Warm -> {
            val t = fmtCountdown(state.remainingSeconds)
            when (L10n.currentLang) {
                L10n.AppLang.EN -> "Cache warm · $t left"
                L10n.AppLang.ZH_HANT -> "快取溫熱 · 剩餘 $t"
                L10n.AppLang.JA -> "キャッシュ温存 · 残り $t"
                L10n.AppLang.KO -> "캐시 유지 · $t 남음"
                L10n.AppLang.TR -> "Önbellek sıcak · $t"
                L10n.AppLang.VI -> "Cache ấm · còn $t"
                L10n.AppLang.PT_BR -> "Cache ativo · $t"
                L10n.AppLang.RU -> "Кэш тёплый · $t"
                L10n.AppLang.ES -> "Caché activa · $t"
                L10n.AppLang.DE -> "Cache warm · $t"
                L10n.AppLang.FR -> "Cache chaud · $t"
                L10n.AppLang.ID -> "Cache hangat · $t"
                L10n.AppLang.TH -> "แคชอุ่น · เหลือ $t"
                L10n.AppLang.IT -> "Cache attiva · $t"
                L10n.AppLang.PL -> "Cache ciepły · $t"
                L10n.AppLang.AR -> "Cache نشط · $t"
                L10n.AppLang.UK -> "Кеш теплий · $t"
                L10n.AppLang.HE -> "מטמון חם · $t"
                L10n.AppLang.MS -> "Cache hangat · $t"
                L10n.AppLang.ZH -> "缓存温热 · 剩余 $t"
            }
        }
        is PromptCacheWarmState.Cooling -> {
            val t = fmtCountdown(state.remainingSeconds)
            when (L10n.currentLang) {
                L10n.AppLang.EN -> "Cooling soon · $t"
                L10n.AppLang.ZH_HANT -> "即將冷卻 · 剩餘 $t"
                L10n.AppLang.JA -> "まもなく失効 · $t"
                L10n.AppLang.KO -> "곧 만료 · $t"
                L10n.AppLang.TR -> "Yakında soğuyacak · $t"
                L10n.AppLang.VI -> "Sắp hết hạn · $t"
                L10n.AppLang.PT_BR -> "Expirando · $t"
                L10n.AppLang.RU -> "Скоро остынет · $t"
                L10n.AppLang.ES -> "Por expirar · $t"
                L10n.AppLang.DE -> "Kühlt ab · $t"
                L10n.AppLang.FR -> "Expire bientôt · $t"
                L10n.AppLang.ID -> "Segera dingin · $t"
                L10n.AppLang.TH -> "ใกล้หมดอายุ · $t"
                L10n.AppLang.IT -> "In scadenza · $t"
                L10n.AppLang.PL -> "Zaraz wygaśnie · $t"
                L10n.AppLang.AR -> "يبرد قريبًا · $t"
                L10n.AppLang.UK -> "Скоро охолоне · $t"
                L10n.AppLang.HE -> "עומד לפוג · $t"
                L10n.AppLang.MS -> "Hampir tamat · $t"
                L10n.AppLang.ZH -> "即将冷却 · 剩余 $t"
            }
        }
        is PromptCacheWarmState.Cooled -> {
            val e = fmtElapsed(state.elapsedSeconds)
            when (L10n.currentLang) {
                L10n.AppLang.EN -> "Cache cooled · $e"
                L10n.AppLang.ZH_HANT -> "快取已冷卻 · $e"
                L10n.AppLang.JA -> "キャッシュ失効 · $e"
                L10n.AppLang.KO -> "캐시 만료 · $e"
                L10n.AppLang.TR -> "Önbellek soğudu · $e"
                L10n.AppLang.VI -> "Cache đã nguội · $e"
                L10n.AppLang.PT_BR -> "Cache expirado · $e"
                L10n.AppLang.RU -> "Кэш остыл · $e"
                L10n.AppLang.ES -> "Caché fría · $e"
                L10n.AppLang.DE -> "Cache kalt · $e"
                L10n.AppLang.FR -> "Cache froid · $e"
                L10n.AppLang.ID -> "Cache dingin · $e"
                L10n.AppLang.TH -> "แคชหมดอายุ · $e"
                L10n.AppLang.IT -> "Cache scaduta · $e"
                L10n.AppLang.PL -> "Cache wygasł · $e"
                L10n.AppLang.AR -> "انتهت Cache · $e"
                L10n.AppLang.UK -> "Кеш охолов · $e"
                L10n.AppLang.HE -> "מטמון קר · $e"
                L10n.AppLang.MS -> "Cache sejuk · $e"
                L10n.AppLang.ZH -> "缓存已冷却 · $e"
            }
        }
    }
}
