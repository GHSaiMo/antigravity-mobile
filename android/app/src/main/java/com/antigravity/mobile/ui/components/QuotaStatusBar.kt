package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Bolt
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.text.PlatformTextStyle
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.CockpitAccountQuota
import com.antigravity.mobile.data.model.QuotaBucketKind
import com.antigravity.mobile.ui.theme.AntigravityTheme

private val StatusBarCompactTextStyle = TextStyle(
    platformStyle = PlatformTextStyle(includeFontPadding = false),
    fontFeatureSettings = "tnum"
)

@OptIn(ExperimentalFoundationApi::class)
@Composable
fun QuotaStatusBar(
    account: CockpitAccountQuota?,
    onTap: () -> Unit,
    onLongPress: (() -> Unit)? = null,
    selectedBucket: QuotaBucketKind = QuotaBucketKind.GEMINI_5H,
    showPaceCursor: Boolean = true,
    linkSnapshot: com.antigravity.mobile.data.service.LinkSnapshot? = null,
    modifier: Modifier = Modifier
) {
    val resolved = account?.resolvedQuotaDisplay(selectedBucket) ?: return
    val resolvedKind = resolved.first
    val isWeekly = resolvedKind == QuotaBucketKind.GEMINI_WEEKLY || resolvedKind == QuotaBucketKind.CLAUDE_WEEKLY
    val bucket = resolved.second
    val titleText = when (resolvedKind) {
        QuotaBucketKind.AUTO -> "自动最紧".loc
        QuotaBucketKind.GEMINI_5H -> "Gemini · 5h"
        QuotaBucketKind.CLAUDE_5H -> "Claude · 5h"
        QuotaBucketKind.GEMINI_WEEKLY -> "Gemini"
        QuotaBucketKind.CLAUDE_WEEKLY -> "Claude"
    }
    val percent = bucket.remainingPercent.coerceIn(0.0, 100.0)
    val paceInfo = androidx.compose.runtime.remember(bucket, resolvedKind, account?.subscriptionTier) {
        bucket.calculatePaceForTitle(resolvedKind.displayTitle, account?.subscriptionTier)
    }
    val hasCursor = showPaceCursor && paceInfo != null
    val colors = AntigravityTheme.colors

    val progressColor = when {
        percent >= 50 -> colors.accentGreen
        percent > 20 -> colors.accentOrange
        else -> colors.accentRed
    }

    val density = LocalDensity.current
    val useTwoLineLayout = density.fontScale >= 1.35f
    val countdownText = if (isWeekly) {
        bucket.formattedResetClockTime
            ?: bucket.resetFriendly
                ?.let { L10n.localizeResetFriendly(it) }
                ?.takeIf { it == "已就绪".loc || it == "未知".loc || it == "配额充足".loc }
    } else {
        bucket.compactResetCountdownDisplay
    }
    val compactCountdown = if (useTwoLineLayout) {
        countdownText?.substringBefore(" (")?.trim()?.takeIf { it.isNotEmpty() } ?: countdownText
    } else {
        countdownText
    }

    val progressBar: @Composable (Modifier) -> Unit = { barModifier ->
        Box(
            modifier = barModifier.height(if (hasCursor) 9.dp else 6.dp),
            contentAlignment = Alignment.CenterStart
        ) {
            // Base track & fill
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(6.dp)
                    .clip(CircleShape)
                    .background(colors.border.copy(alpha = 0.5f))
            ) {
                Box(
                    modifier = Modifier
                        .fillMaxWidth(fraction = (percent / 100.0).toFloat())
                        .fillMaxHeight()
                        .clip(CircleShape)
                        .background(progressColor)
                )
            }

            // Vertical Pace Cursor Needle (drawn directly on Canvas to avoid BoxWithConstraints subcomposition)
            if (hasCursor) {
                val expectedFrac = (paceInfo.expectedRemainingPercent / 100.0).toFloat().coerceIn(0f, 1f)
                val needleColor = if (paceInfo.isOverPacing) Color(0xFFFF9F0A) else Color.White.copy(alpha = 0.92f)
                androidx.compose.foundation.Canvas(
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(9.dp)
                ) {
                    val needleW = 1.5.dp.toPx()
                    val needleH = 9.dp.toPx()
                    val radius = 0.75.dp.toPx()
                    val x = (size.width * expectedFrac - needleW / 2f)
                        .coerceIn(0f, (size.width - needleW).coerceAtLeast(0f))
                    drawRoundRect(
                        color = needleColor,
                        topLeft = androidx.compose.ui.geometry.Offset(x, 0f),
                        size = androidx.compose.ui.geometry.Size(needleW, needleH),
                        cornerRadius = androidx.compose.ui.geometry.CornerRadius(radius, radius)
                    )
                }
            }
        }
    }

    CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
    Box(
        modifier = modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(12.dp))
            .background(colors.surface)
            .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            .combinedClickable(
                onClick = onTap,
                onLongClick = onLongPress
            )
            .padding(horizontal = 12.dp, vertical = if (useTwoLineLayout) 8.dp else 7.dp)
    ) {
        if (useTwoLineLayout) {
            Column(
                modifier = Modifier.fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Icon(
                        imageVector = Icons.Default.Bolt,
                        contentDescription = "配额".loc,
                        tint = progressColor,
                        modifier = Modifier.size(14.dp)
                    )
                    Text(
                        text = titleText,
                        color = colors.textPrimary,
                        fontSize = 12.sp,
                        lineHeight = 14.sp,
                        fontWeight = FontWeight.Medium,
                        style = StatusBarCompactTextStyle,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f)
                    )
                    Text(
                        text = L10n.formatPercent(percent, decimals = 0),
                        color = progressColor,
                        fontSize = 12.sp,
                        lineHeight = 14.sp,
                        fontWeight = FontWeight.SemiBold,
                        fontFamily = FontFamily.Monospace,
                        style = StatusBarCompactTextStyle,
                        maxLines = 1,
                        softWrap = false
                    )
                    compactCountdown?.let { countdown ->
                        Text(
                            text = countdown,
                            color = colors.textSecondary,
                            fontSize = 10.sp,
                            lineHeight = 12.sp,
                            style = StatusBarCompactTextStyle,
                            maxLines = 1,
                            softWrap = false,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                    if (linkSnapshot != null) {
                        LinkHealthDot(snapshot = linkSnapshot)
                    }
                }
                progressBar(Modifier.fillMaxWidth())
            }
        } else {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.Bolt,
                    contentDescription = "配额".loc,
                    tint = progressColor,
                    modifier = Modifier.size(14.dp)
                )

                Text(
                    text = titleText,
                    color = colors.textPrimary,
                    fontSize = 12.sp,
                    lineHeight = 14.sp,
                    fontWeight = FontWeight.Medium,
                    style = StatusBarCompactTextStyle,
                    maxLines = 1,
                    softWrap = false
                )

                // Dynamic width capsule progress bar with pace needle
                progressBar(Modifier.weight(1f).widthIn(min = 32.dp))

                Text(
                    text = L10n.formatPercent(percent, decimals = 0),
                    color = progressColor,
                    fontSize = 12.sp,
                    lineHeight = 14.sp,
                    fontWeight = FontWeight.SemiBold,
                    fontFamily = FontFamily.Monospace,
                    style = StatusBarCompactTextStyle,
                    maxLines = 1,
                    softWrap = false
                )

                compactCountdown?.let { countdown ->
                    Text(
                        text = countdown,
                        color = colors.textSecondary,
                        fontSize = 10.sp,
                        lineHeight = 12.sp,
                        style = StatusBarCompactTextStyle,
                        maxLines = 1,
                        softWrap = false,
                        overflow = TextOverflow.Ellipsis
                    )
                }

                if (linkSnapshot != null) {
                    LinkHealthDot(snapshot = linkSnapshot)
                }
            }
        }
    }
    }
}
