package com.antigravity.mobile.ui.components

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.ExpandLess
import androidx.compose.material.icons.filled.ExpandMore
import androidx.compose.material.icons.filled.Layers
import androidx.compose.material.icons.filled.SwapHoriz
import androidx.compose.material.icons.outlined.Layers
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shadow
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.QuotaSummaryFamily
import com.antigravity.mobile.data.model.TierQuotaSummary
import com.antigravity.mobile.data.model.TierQuotaSummaryDisplayMode
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.AppColors
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.rememberHaptic

private val TabularCompactTextStyle = CompactTextStyle.copy(fontFeatureSettings = "tnum")

private fun tierSummaryQuotaColor(percent: Double, colors: AppColors): Color = when {
    percent >= 50.0 -> colors.accentGreen
    percent > 20.0 -> colors.accentOrange
    else -> colors.accentRed
}

private fun tierSummaryFamilyAccent(family: QuotaSummaryFamily, colors: AppColors): Color = when (family) {
    QuotaSummaryFamily.GEMINI -> if (colors.useNord) {
        colors.accentBlue
    } else if (colors.isDark) {
        Color(0xFF60A5FA)
    } else {
        Color(0xFF2563EB)
    }
    QuotaSummaryFamily.CLAUDE -> if (colors.useNord) {
        colors.accentOrange
    } else if (colors.isDark) {
        Color(0xFFFBBF24)
    } else {
        Color(0xFFD97706)
    }
}

@Composable
private fun SummaryTierBadge(tier: TierQuotaSummary.TierGroup) {
    when (tier) {
        TierQuotaSummary.TierGroup.ULTRA -> {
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
                    text = tier.displayName,
                    color = Color.White,
                    fontSize = 9.5.sp,
                    lineHeight = 11.sp,
                    fontWeight = FontWeight.ExtraBold,
                    letterSpacing = 0.5.sp,
                    maxLines = 1,
                    softWrap = false,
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
        TierQuotaSummary.TierGroup.PRO -> {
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
                    text = tier.displayName,
                    color = Color.White,
                    fontSize = 9.5.sp,
                    lineHeight = 11.sp,
                    fontWeight = FontWeight.Bold,
                    letterSpacing = 0.4.sp,
                    maxLines = 1,
                    softWrap = false,
                    style = CompactTextStyle
                )
            }
        }
    }
}

@Composable
private fun SegmentedSummaryBar(
    values: List<Double>,
    average: Double?,
    height: Dp = 4.5.dp
) {
    val colors = AntigravityTheme.colors
    val trackColor = colors.textPrimary.copy(alpha = 0.09f)

    CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
        if (values.size in 2..6) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(height),
                horizontalArrangement = Arrangement.spacedBy(3.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                values.forEach { value ->
                    val segColor = tierSummaryQuotaColor(value, colors)
                    val fraction = (value / 100.0).coerceIn(0.0, 1.0).toFloat()
                    Box(
                        modifier = Modifier
                            .weight(1f)
                            .fillMaxHeight()
                            .clip(CircleShape)
                            .background(trackColor),
                        contentAlignment = Alignment.CenterStart
                    ) {
                        if (fraction > 0f) {
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth(fraction)
                                    .fillMaxHeight()
                                    .clip(CircleShape)
                                    .background(segColor)
                            )
                        }
                    }
                }
            }
        } else {
            val accentColor = average?.let { tierSummaryQuotaColor(it, colors) } ?: colors.textSecondary
            val ratio = average?.let { (it / 100.0).coerceIn(0.0, 1.0).toFloat() } ?: 0f
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(height)
                    .clip(CircleShape)
                    .background(trackColor),
                contentAlignment = Alignment.CenterStart
            ) {
                if (average != null && ratio > 0f) {
                    Box(
                        modifier = Modifier
                            .fillMaxWidth(ratio)
                            .fillMaxHeight()
                            .clip(CircleShape)
                            .background(accentColor)
                    )
                }
            }
        }
    }
}

@Composable
private fun SummaryMetricTile(
    label: String,
    text: String,
    values: List<Double>,
    average: Double?,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val accentColor = average?.let { tierSummaryQuotaColor(it, colors) } ?: colors.textSecondary
    val isLargeFont = LocalDensity.current.fontScale >= 1.35f

    Column(
        modifier = modifier
            .clip(RoundedCornerShape(8.dp))
            .background(colors.surfaceVariant.copy(alpha = if (colors.isDark) 0.85f else 0.55f))
            .padding(horizontal = 10.dp, vertical = 7.5.dp),
        verticalArrangement = Arrangement.spacedBy(5.dp)
    ) {
        if (isLargeFont) {
            Column(
                modifier = Modifier.fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(2.dp)
            ) {
                Text(
                    text = label,
                    color = colors.textSecondary,
                    fontSize = 10.5.sp,
                    lineHeight = 13.sp,
                    fontWeight = FontWeight.Medium,
                    style = CompactTextStyle,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
                Text(
                    text = text,
                    color = accentColor,
                    fontSize = 13.5.sp,
                    lineHeight = 16.sp,
                    fontWeight = FontWeight.Bold,
                    fontFamily = FontFamily.Monospace,
                    style = TabularCompactTextStyle,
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
                Text(
                    text = label,
                    color = colors.textSecondary,
                    fontSize = 10.5.sp,
                    lineHeight = 13.sp,
                    fontWeight = FontWeight.Medium,
                    style = CompactTextStyle,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier
                        .weight(1f)
                        .padding(end = 4.dp)
                )
                Text(
                    text = text,
                    color = accentColor,
                    fontSize = 13.5.sp,
                    lineHeight = 16.sp,
                    fontWeight = FontWeight.Bold,
                    fontFamily = FontFamily.Monospace,
                    style = TabularCompactTextStyle,
                    maxLines = 1,
                    softWrap = false
                )
            }
        }

        SegmentedSummaryBar(values = values, average = average, height = 4.5.dp)
    }
}

@Composable
private fun TierSummaryModeMenu(
    expanded: Boolean,
    currentMode: TierQuotaSummaryDisplayMode,
    onDismiss: () -> Unit,
    onSelectMode: (TierQuotaSummaryDisplayMode) -> Unit
) {
    val colors = AntigravityTheme.colors
    DropdownMenu(
        expanded = expanded,
        onDismissRequest = onDismiss,
        containerColor = colors.surface
    ) {
        Text(
            text = "顶部档位汇总".loc,
            color = colors.textMuted,
            fontSize = 11.sp,
            fontWeight = FontWeight.SemiBold,
            style = CompactTextStyle,
            modifier = Modifier.padding(horizontal = 14.dp, vertical = 6.dp)
        )
        HorizontalDivider(thickness = 0.5.dp, color = colors.border)
        TierQuotaSummaryDisplayMode.entries.forEach { mode ->
            val selected = mode == currentMode
            DropdownMenuItem(
                text = {
                    Text(
                        text = mode.shortTitle,
                        color = if (selected) colors.accentBlue else colors.textPrimary,
                        fontSize = 13.5.sp,
                        fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                        style = CompactTextStyle
                    )
                },
                trailingIcon = if (selected) {
                    {
                        Icon(
                            imageVector = Icons.Default.Check,
                            contentDescription = null,
                            tint = colors.accentBlue,
                            modifier = Modifier.size(16.dp)
                        )
                    }
                } else {
                    null
                },
                onClick = {
                    onDismiss()
                    onSelectMode(mode)
                }
            )
        }
    }
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
internal fun TierSummaryCompactStrip(
    summaries: List<TierQuotaSummary>,
    family: QuotaSummaryFamily,
    displayMode: TierQuotaSummaryDisplayMode,
    excludedFreeAccountCount: Int,
    onSelectFamily: (QuotaSummaryFamily) -> Unit,
    onSelectDisplayMode: (TierQuotaSummaryDisplayMode) -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    var isExpanded by remember { mutableStateOf(false) }
    var showModeMenu by remember { mutableStateOf(false) }
    val familyAccent = tierSummaryFamilyAccent(family, colors)
    val iconTint = if (family == QuotaSummaryFamily.GEMINI) colors.accentBlue else colors.accentOrange

    Box(modifier = modifier.fillMaxWidth()) {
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
                    .padding(horizontal = 12.dp, vertical = 10.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Row(
                    modifier = Modifier
                        .weight(1f)
                        .combinedClickable(
                            interactionSource = remember { MutableInteractionSource() },
                            indication = null,
                            onClick = {
                                haptic.light()
                                isExpanded = !isExpanded
                            },
                            onLongClick = {
                                haptic.longPress()
                                showModeMenu = true
                            }
                        ),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Icon(
                        imageVector = Icons.Default.Layers,
                        contentDescription = null,
                        tint = iconTint,
                        modifier = Modifier.size(14.dp)
                    )

                    Row(
                        modifier = Modifier
                            .weight(1f)
                            .horizontalScroll(rememberScrollState()),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        summaries.forEach { item ->
                            val valueColor = item.shortAverage
                                ?.let { tierSummaryQuotaColor(it, colors) }
                                ?: colors.textSecondary
                            Row(
                                modifier = Modifier
                                    .clip(RoundedCornerShape(7.dp))
                                    .background(colors.surfaceVariant.copy(alpha = if (colors.isDark) 0.85f else 0.55f))
                                    .combinedClickable(
                                        interactionSource = remember { MutableInteractionSource() },
                                        indication = null,
                                        onClick = {
                                            haptic.light()
                                            isExpanded = !isExpanded
                                        },
                                        onLongClick = {
                                            haptic.longPress()
                                            showModeMenu = true
                                        }
                                    )
                                    .padding(horizontal = 7.dp, vertical = 3.5.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(4.dp)
                            ) {
                                SummaryTierBadge(tier = item.tier)
                                Text(
                                    text = "×${item.accountCount}",
                                    color = colors.textSecondary,
                                    fontSize = 10.5.sp,
                                    lineHeight = 13.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    fontFamily = FontFamily.Monospace,
                                    style = TabularCompactTextStyle,
                                    maxLines = 1,
                                    softWrap = false
                                )
                                Text(
                                    text = item.shortCompactText,
                                    color = valueColor,
                                    fontSize = 12.sp,
                                    lineHeight = 14.sp,
                                    fontWeight = FontWeight.Bold,
                                    fontFamily = FontFamily.Monospace,
                                    style = TabularCompactTextStyle,
                                    maxLines = 1,
                                    softWrap = false
                                )
                            }
                        }
                    }

                    Icon(
                        imageVector = if (isExpanded) Icons.Default.ExpandLess else Icons.Default.ExpandMore,
                        contentDescription = null,
                        tint = colors.textSecondary,
                        modifier = Modifier.size(16.dp)
                    )
                }

                // Gemini / Claude quick toggle capsule
                Row(
                    modifier = Modifier
                        .clip(CircleShape)
                        .background(colors.textMuted.copy(alpha = 0.14f))
                        .clickable {
                            haptic.light()
                            val next = if (family == QuotaSummaryFamily.GEMINI) {
                                QuotaSummaryFamily.CLAUDE
                            } else {
                                QuotaSummaryFamily.GEMINI
                            }
                            onSelectFamily(next)
                        }
                        .padding(horizontal = 8.dp, vertical = 4.5.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(3.dp)
                ) {
                    Text(
                        text = family.rawValue,
                        color = familyAccent,
                        fontSize = 10.5.sp,
                        lineHeight = 13.sp,
                        fontWeight = FontWeight.SemiBold,
                        style = CompactTextStyle,
                        maxLines = 1,
                        softWrap = false
                    )
                    Icon(
                        imageVector = Icons.Default.SwapHoriz,
                        contentDescription = null,
                        tint = familyAccent,
                        modifier = Modifier.size(11.dp)
                    )
                }
            }

            AnimatedVisibility(
                visible = isExpanded,
                enter = fadeIn() + expandVertically(),
                exit = fadeOut() + shrinkVertically()
            ) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .combinedClickable(
                            interactionSource = remember { MutableInteractionSource() },
                            indication = null,
                            onClick = {},
                            onLongClick = {
                                haptic.longPress()
                                showModeMenu = true
                            }
                        )
                ) {
                    HorizontalDivider(
                        thickness = 0.5.dp,
                        color = colors.border,
                        modifier = Modifier.padding(horizontal = 12.dp)
                    )

                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(12.dp),
                        verticalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        summaries.forEachIndexed { index, item ->
                            if (index > 0) {
                                HorizontalDivider(
                                    thickness = 0.5.dp,
                                    color = colors.border.copy(alpha = 0.7f)
                                )
                            }
                            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    verticalAlignment = Alignment.CenterVertically
                                ) {
                                    SummaryTierBadge(tier = item.tier)
                                    Spacer(modifier = Modifier.width(6.dp))
                                    Text(
                                        text = "×%d 账号".loc(item.accountCount),
                                        color = colors.textSecondary,
                                        fontSize = 11.5.sp,
                                        lineHeight = 14.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        style = CompactTextStyle,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier.weight(1f)
                                    )
                                    item.shortAverage?.let { sAvg ->
                                        val avgStr = L10n.formatPercent(
                                            TierQuotaSummary.roundHalfAwayFromZero(sAvg),
                                            decimals = 0
                                        )
                                        Spacer(modifier = Modifier.width(8.dp))
                                        Text(
                                            text = "5h均 %s".loc(avgStr),
                                            color = colors.textSecondary,
                                            fontSize = 10.5.sp,
                                            lineHeight = 13.sp,
                                            fontFamily = FontFamily.Monospace,
                                            style = TabularCompactTextStyle,
                                            maxLines = 1,
                                            softWrap = false
                                        )
                                    }
                                }

                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                                ) {
                                    SummaryMetricTile(
                                        label = "5小时合计".loc,
                                        text = item.shortText,
                                        values = item.shortValues,
                                        average = item.shortAverage,
                                        modifier = Modifier.weight(1f)
                                    )
                                    SummaryMetricTile(
                                        label = "每周合计".loc,
                                        text = item.weekText,
                                        values = item.weekValues,
                                        average = item.weekAverage,
                                        modifier = Modifier.weight(1f)
                                    )
                                }
                            }
                        }

                        if (excludedFreeAccountCount > 0) {
                            Text(
                                text = "含当前账号 · 未计入 %d 个 FREE 账号".loc(excludedFreeAccountCount),
                                color = colors.textMuted,
                                fontSize = 10.5.sp,
                                lineHeight = 14.sp,
                                style = CompactTextStyle
                            )
                        }
                    }
                }
            }
        }

        TierSummaryModeMenu(
            expanded = showModeMenu,
            currentMode = displayMode,
            onDismiss = { showModeMenu = false },
            onSelectMode = { next ->
                haptic.light()
                onSelectDisplayMode(next)
            }
        )
    }
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
internal fun TierQuotaSummaryCard(
    summaries: List<TierQuotaSummary>,
    family: QuotaSummaryFamily,
    displayMode: TierQuotaSummaryDisplayMode,
    excludedFreeAccountCount: Int,
    onSelectFamily: (QuotaSummaryFamily) -> Unit,
    onSelectDisplayMode: (TierQuotaSummaryDisplayMode) -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    var showModeMenu by remember { mutableStateOf(false) }

    Column(
        modifier = modifier.fillMaxWidth(),
        verticalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        // Section header + Gemini/Claude segmented capsule switcher
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Text(
                text = "档位余量汇总".loc,
                color = colors.textSecondary,
                fontSize = 13.sp,
                lineHeight = 16.sp,
                fontWeight = FontWeight.SemiBold,
                style = CompactTextStyle,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier
                    .weight(1f)
                    .padding(end = 8.dp)
            )

            Row(
                modifier = Modifier
                    .clip(CircleShape)
                    .background(colors.textMuted.copy(alpha = 0.14f))
                    .padding(2.5.dp),
                horizontalArrangement = Arrangement.spacedBy(2.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                QuotaSummaryFamily.entries.forEach { option ->
                    val isSelected = family == option
                    val selectedTextColor = tierSummaryFamilyAccent(option, colors)
                    val pillBg = if (isSelected) {
                        if (colors.isDark) Color.White.copy(alpha = 0.14f) else colors.surface
                    } else {
                        Color.Transparent
                    }
                    Box(
                        modifier = Modifier
                            .clip(CircleShape)
                            .background(pillBg)
                            .clickable {
                                if (!isSelected) {
                                    haptic.light()
                                    onSelectFamily(option)
                                }
                            }
                            .padding(horizontal = 10.dp, vertical = 4.dp),
                        contentAlignment = Alignment.Center
                    ) {
                        Text(
                            text = option.rawValue,
                            color = if (isSelected) selectedTextColor else colors.textSecondary,
                            fontSize = 11.5.sp,
                            lineHeight = 14.sp,
                            fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Medium,
                            style = CompactTextStyle,
                            maxLines = 1,
                            softWrap = false
                        )
                    }
                }
            }
        }

        Box(modifier = Modifier.fillMaxWidth()) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(14.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(14.dp))
                    .combinedClickable(
                        interactionSource = remember { MutableInteractionSource() },
                        indication = null,
                        onClick = {},
                        onLongClick = {
                            haptic.longPress()
                            showModeMenu = true
                        }
                    )
                    .padding(12.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                summaries.forEachIndexed { index, item ->
                    if (index > 0) {
                        HorizontalDivider(
                            thickness = 0.5.dp,
                            color = colors.border.copy(alpha = 0.7f)
                        )
                    }
                    Column(verticalArrangement = Arrangement.spacedBy(7.dp)) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            SummaryTierBadge(tier = item.tier)
                            Spacer(modifier = Modifier.width(6.dp))
                            Text(
                                text = "×${item.accountCount}",
                                color = colors.textSecondary,
                                fontSize = 12.sp,
                                lineHeight = 14.sp,
                                fontWeight = FontWeight.SemiBold,
                                fontFamily = FontFamily.Monospace,
                                style = TabularCompactTextStyle,
                                maxLines = 1,
                                softWrap = false
                            )
                            val sAvg = item.shortAverage
                            val wAvg = item.weekAverage
                            if (sAvg != null && wAvg != null) {
                                val sStr = L10n.formatPercent(
                                    TierQuotaSummary.roundHalfAwayFromZero(sAvg),
                                    decimals = 0
                                )
                                val wStr = L10n.formatPercent(
                                    TierQuotaSummary.roundHalfAwayFromZero(wAvg),
                                    decimals = 0
                                )
                                Spacer(modifier = Modifier.width(8.dp))
                                Text(
                                    text = "均值 5h %s · 周 %s".loc(sStr, wStr),
                                    color = colors.textSecondary.copy(alpha = 0.85f),
                                    fontSize = 10.5.sp,
                                    lineHeight = 13.sp,
                                    fontWeight = FontWeight.Medium,
                                    fontFamily = FontFamily.Monospace,
                                    style = TabularCompactTextStyle,
                                    textAlign = TextAlign.End,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f)
                                )
                            }
                        }

                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            SummaryMetricTile(
                                label = "5小时合计".loc,
                                text = item.shortText,
                                values = item.shortValues,
                                average = item.shortAverage,
                                modifier = Modifier.weight(1f)
                            )
                            SummaryMetricTile(
                                label = "每周合计".loc,
                                text = item.weekText,
                                values = item.weekValues,
                                average = item.weekAverage,
                                modifier = Modifier.weight(1f)
                            )
                        }
                    }
                }

                if (excludedFreeAccountCount > 0) {
                    Text(
                        text = "含当前账号 · 未计入 %d 个 FREE 账号".loc(excludedFreeAccountCount),
                        color = colors.textMuted,
                        fontSize = 10.5.sp,
                        lineHeight = 14.sp,
                        style = CompactTextStyle
                    )
                }
            }

            TierSummaryModeMenu(
                expanded = showModeMenu,
                currentMode = displayMode,
                onDismiss = { showModeMenu = false },
                onSelectMode = { next ->
                    haptic.light()
                    onSelectDisplayMode(next)
                }
            )
        }
    }
}

@Composable
internal fun TierSummaryBottomSettingCard(
    displayMode: TierQuotaSummaryDisplayMode,
    onSelectDisplayMode: (TierQuotaSummaryDisplayMode) -> Unit,
    onExpandedChange: (Boolean) -> Unit = {},
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    var expanded by remember { mutableStateOf(false) }
    val isOn = displayMode != TierQuotaSummaryDisplayMode.OFF
    val statusTint = if (isOn) colors.accentBlue else colors.textMuted

    Column(
        modifier = modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(14.dp))
            .background(colors.surface)
            .border(0.5.dp, colors.border, RoundedCornerShape(14.dp))
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clickable {
                    haptic.light()
                    val next = !expanded
                    expanded = next
                    onExpandedChange(next)
                }
                .padding(horizontal = 13.dp, vertical = 11.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically
        ) {
            Row(
                modifier = Modifier
                    .weight(1f)
                    .padding(end = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(7.dp)
            ) {
                Icon(
                    imageVector = if (isOn) Icons.Default.Layers else Icons.Outlined.Layers,
                    contentDescription = null,
                    tint = statusTint,
                    modifier = Modifier.size(16.dp)
                )
                Text(
                    text = "顶部档位汇总".loc,
                    fontSize = 13.sp,
                    lineHeight = 16.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = colors.textPrimary,
                    style = CompactTextStyle,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false)
                )
            }

            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Box(
                    modifier = Modifier
                        .clip(CircleShape)
                        .background(statusTint.copy(alpha = 0.14f))
                        .padding(horizontal = 7.dp, vertical = 2.dp)
                ) {
                    Text(
                        text = displayMode.shortTitle,
                        fontSize = 10.sp,
                        lineHeight = 13.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = statusTint,
                        style = CompactTextStyle,
                        maxLines = 1,
                        softWrap = false
                    )
                }
                Icon(
                    imageVector = if (expanded) Icons.Default.ExpandLess else Icons.Default.ExpandMore,
                    contentDescription = null,
                    tint = colors.textMuted,
                    modifier = Modifier.size(18.dp)
                )
            }
        }

        AnimatedVisibility(
            visible = expanded,
            enter = fadeIn() + expandVertically(),
            exit = fadeOut() + shrinkVertically()
        ) {
            Column(modifier = Modifier.fillMaxWidth()) {
                HorizontalDivider(color = colors.border, thickness = 0.5.dp)
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(13.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(9.dp))
                            .background(colors.textMuted.copy(alpha = 0.12f))
                            .padding(3.dp),
                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                    ) {
                        TierQuotaSummaryDisplayMode.entries.forEach { option ->
                            val active = displayMode == option
                            Box(
                                modifier = Modifier
                                    .weight(1f)
                                    .clip(RoundedCornerShape(7.dp))
                                    .background(if (active) colors.surface else Color.Transparent)
                                    .clickable {
                                        if (!active) {
                                            haptic.light()
                                            onSelectDisplayMode(option)
                                        }
                                    }
                                    .padding(horizontal = 6.dp, vertical = 6.dp),
                                contentAlignment = Alignment.Center
                            ) {
                                Text(
                                    text = option.shortTitle,
                                    fontSize = 12.sp,
                                    lineHeight = 15.sp,
                                    fontWeight = if (active) FontWeight.SemiBold else FontWeight.Medium,
                                    color = if (active) colors.textPrimary else colors.textSecondary,
                                    style = CompactTextStyle,
                                    textAlign = TextAlign.Center,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                        }
                    }

                    Text(
                        text = "默认「摘要条」仅占一行且支持点按临时展开；选「展开卡片」则常驻显示完整 5h 与每周分段余量；单账号模式自动隐藏。".loc,
                        fontSize = 11.sp,
                        lineHeight = 15.sp,
                        color = colors.textSecondary
                    )
                }
            }
        }
    }
}
