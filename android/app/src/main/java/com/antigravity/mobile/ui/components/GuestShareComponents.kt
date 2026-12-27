package com.antigravity.mobile.ui.components

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.AutoAwesome
import androidx.compose.material.icons.filled.Bolt
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.ContentCopy
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.Link
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Schedule
import androidx.compose.material.icons.filled.Shield
import androidx.compose.material.icons.filled.Visibility
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.antigravity.mobile.data.model.GuestShareCreatePrompt
import com.antigravity.mobile.data.model.GuestShareElevatedRiskPrompt
import com.antigravity.mobile.data.model.GuestShareState
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import kotlinx.coroutines.delay

private val ShareTealDark = Color(0xFF14B8A6)
private val ShareTealLight = Color(0xFF0D9488)
private val ShareAmberDark = Color(0xFFF59E0B)
private val ShareAmberLight = Color(0xFFD97706)
private val ShareRedDark = Color(0xFFEF4444)
private val ShareRedLight = Color(0xFFDC2626)

/**
 * Refined Variant A single-row top control bar (host side).
 * Strictly zero magenta; equal-sized "复制链接" and "撤销" buttons; live 1s countdown;
 * persistent Agent permission mode display even in Read-Only mode; 2h expiry pause -> "一键延续 +2h".
 */
@Composable
fun GuestShareControlBar(
    share: GuestShareState,
    isBusy: Boolean,
    onSwitchMode: (String) -> Unit,
    onCopyLink: () -> Unit,
    onRenew: () -> Unit,
    onRevoke: () -> Unit,
    modifier: Modifier = Modifier,
    effectiveGlobalPermissionMode: String = "strict",
    isPermissionOverridden: Boolean = false,
    showPermissionSandboxLabels: Boolean = true,
    isTurnRunning: Boolean = false,
    onSelectPermissionMode: ((String) -> Unit)? = null
) {
    val colors = AntigravityTheme.colors
    var nowMs by remember(share.shareId, share.expiresAt, share.status) {
        mutableLongStateOf(System.currentTimeMillis())
    }
    var showPermissionMenu by remember(share.shareId) { mutableStateOf(false) }
    LaunchedEffect(share.shareId, share.expiresAt, share.status) {
        while (true) {
            delay(1000L)
            nowMs = System.currentTimeMillis()
        }
    }

    val expired = share.isEffectivelyExpired(nowMs)
    val isReadOnly = share.isReadOnly
    val perm = share.normalizedPermission

    LaunchedEffect(expired, isReadOnly) {
        if (expired || isReadOnly) showPermissionMenu = false
    }

    val tealColor = if (colors.isDark) ShareTealDark else ShareTealLight
    val amberColor = if (colors.isDark) ShareAmberDark else ShareAmberLight
    val redColor = if (colors.isDark) ShareRedDark else ShareRedLight

    val permTint = when (perm) {
        "auto" -> amberColor
        "turbo" -> redColor
        else -> colors.accentIndigo
    }
    val permIcon: ImageVector = when (perm) {
        "auto" -> Icons.Default.AutoAwesome
        "turbo" -> Icons.Default.Bolt
        else -> Icons.Default.Shield
    }

    val barBg = when {
        expired -> amberColor.copy(alpha = if (colors.isDark) 0.14f else 0.11f)
        isReadOnly -> tealColor.copy(alpha = if (colors.isDark) 0.13f else 0.10f)
        perm == "auto" -> amberColor.copy(alpha = if (colors.isDark) 0.13f else 0.10f)
        perm == "turbo" -> redColor.copy(alpha = if (colors.isDark) 0.14f else 0.10f)
        else -> colors.accentIndigo.copy(alpha = if (colors.isDark) 0.14f else 0.10f)
    }
    val barBorder = when {
        expired -> amberColor.copy(alpha = 0.36f)
        isReadOnly -> tealColor.copy(alpha = 0.34f)
        perm == "auto" -> amberColor.copy(alpha = 0.34f)
        perm == "turbo" -> redColor.copy(alpha = 0.36f)
        else -> colors.accentIndigo.copy(alpha = 0.32f)
    }

    com.antigravity.mobile.ui.theme.ProvideCappedFontScale(1.12f) {
        val textMeasurer = rememberTextMeasurer()
        val density = androidx.compose.ui.platform.LocalDensity.current

        Surface(
            modifier = modifier
                .fillMaxWidth()
                .heightIn(min = 42.dp),
            shape = RoundedCornerShape(12.dp),
            color = barBg,
            border = BorderStroke(0.8.dp, barBorder)
        ) {
            BoxWithConstraints(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 8.dp, vertical = 6.dp)
            ) {
                val availPx = with(density) { maxWidth.toPx() }
                if (expired) {
                    val expiredLabel = "已到期暂停".loc
                    val renewLabel = "一键延续 +2h".loc
                    val revokeLabel = "撤销".loc
                    val expiredWidthPx = textMeasurer.measure(
                        expiredLabel,
                        TextStyle(fontSize = 11.5.sp, fontWeight = FontWeight.SemiBold)
                    ).size.width + with(density) { 24.dp.toPx() }
                    val renewWidthPx = textMeasurer.measure(
                        renewLabel,
                        TextStyle(fontSize = 11.sp, fontWeight = FontWeight.SemiBold)
                    ).size.width + with(density) { 36.dp.toPx() }
                    val revokeWidthPx = textMeasurer.measure(
                        revokeLabel,
                        TextStyle(fontSize = 11.sp, fontWeight = FontWeight.SemiBold)
                    ).size.width + with(density) { 18.dp.toPx() }
                    val useTwoRows = (expiredWidthPx + renewWidthPx + revokeWidthPx + with(density) { 14.dp.toPx() }) > availPx

                    @Composable
                    fun ExpiredTitle(mod: Modifier = Modifier) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(5.dp),
                            modifier = mod
                        ) {
                            Icon(
                                imageVector = Icons.Default.Schedule,
                                contentDescription = null,
                                tint = amberColor,
                                modifier = Modifier.size(14.dp)
                            )
                            Text(
                                text = expiredLabel,
                                color = amberColor,
                                fontSize = 11.5.sp,
                                fontWeight = FontWeight.SemiBold,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    }

                    @Composable
                    fun ExpiredActions() {
                        Surface(
                            onClick = { if (!isBusy) onRenew() },
                            shape = RoundedCornerShape(8.dp),
                            color = colors.accentIndigo,
                            enabled = !isBusy
                        ) {
                            Row(
                                modifier = Modifier
                                    .height(28.dp)
                                    .padding(horizontal = 9.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(4.dp)
                            ) {
                                Icon(
                                    imageVector = Icons.Default.Refresh,
                                    contentDescription = null,
                                    tint = Color.White,
                                    modifier = Modifier.size(13.dp)
                                )
                                Text(
                                    text = renewLabel,
                                    color = Color.White,
                                    fontSize = 11.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                        }
                        ShareActionPill(
                            label = revokeLabel,
                            tint = redColor,
                            bg = redColor.copy(alpha = if (colors.isDark) 0.18f else 0.13f),
                            border = redColor.copy(alpha = 0.34f),
                            enabled = !isBusy,
                            onClick = onRevoke
                        )
                    }

                    if (useTwoRows) {
                        Column(
                            modifier = Modifier.fillMaxWidth(),
                            verticalArrangement = Arrangement.spacedBy(6.dp)
                        ) {
                            ExpiredTitle(Modifier.fillMaxWidth())
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.spacedBy(6.dp, Alignment.End),
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                ExpiredActions()
                            }
                        }
                    } else {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(5.dp)
                        ) {
                            ExpiredTitle(Modifier.weight(1f))
                            ExpiredActions()
                        }
                    }
                } else {
                    // Active state: live mode/permission segmented switch + countdown + equal-sized "复制链接" & "撤销"
                    val collabSelected = !isReadOnly
                    val canOpenPermMenu = collabSelected && onSelectPermissionMode != null
                    val leftLabel = if (collabSelected) share.activeCollaborateLabel else share.compactPermissionLabel
                    val roSelected = isReadOnly
                    val rightLabel = if (roSelected) "仅围观".loc else "围观".loc
                    val countdownText = "\u2066${share.formattedCountdown(nowMs)}\u2069"
                    val copyLabel = "复制链接".loc
                    val revokeLabel = "撤销".loc

                    val leftW = textMeasurer.measure(
                        leftLabel,
                        TextStyle(fontSize = 10.5.sp, fontWeight = FontWeight.SemiBold)
                    ).size.width + with(density) { (if (canOpenPermMenu) 40.dp else 27.dp).toPx() }
                    val rightW = textMeasurer.measure(
                        rightLabel,
                        TextStyle(fontSize = 10.5.sp, fontWeight = FontWeight.SemiBold)
                    ).size.width + with(density) { 27.dp.toPx() }
                    val countdownW = textMeasurer.measure(
                        countdownText,
                        TextStyle(fontSize = 11.sp, fontWeight = FontWeight.Medium)
                    ).size.width + with(density) { 6.dp.toPx() }
                    val copyW = textMeasurer.measure(
                        copyLabel,
                        TextStyle(fontSize = 11.sp, fontWeight = FontWeight.SemiBold)
                    ).size.width + with(density) { 18.dp.toPx() }
                    val revokeW = textMeasurer.measure(
                        revokeLabel,
                        TextStyle(fontSize = 11.sp, fontWeight = FontWeight.SemiBold)
                    ).size.width + with(density) { 18.dp.toPx() }
                    val totalOneRowPx = leftW + rightW + countdownW + copyW + revokeW + with(density) { 24.dp.toPx() }
                    val useTwoRows = totalOneRowPx > availPx

                    @Composable
                    fun SegmentedModeSwitch(mod: Modifier = Modifier) {
                        Row(
                            modifier = mod
                                .height(28.dp)
                                .clip(RoundedCornerShape(8.dp))
                                .background(colors.surface.copy(alpha = if (colors.isDark) 0.52f else 0.72f))
                                .border(0.6.dp, colors.border.copy(alpha = 0.5f), RoundedCornerShape(8.dp))
                                .padding(2.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(2.dp)
                        ) {
                            Box(modifier = Modifier.weight(1f, fill = false)) {
                                Row(
                                    modifier = Modifier
                                        .height(24.dp)
                                        .clip(RoundedCornerShape(6.dp))
                                        .background(if (collabSelected) permTint else Color.Transparent)
                                        .clickable(enabled = !isBusy && (!collabSelected || canOpenPermMenu)) {
                                            if (!collabSelected) {
                                                onSwitchMode("collaborate")
                                            } else if (canOpenPermMenu) {
                                                showPermissionMenu = true
                                            }
                                        }
                                        .padding(horizontal = 6.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(3.dp)
                                ) {
                                    Icon(
                                        imageVector = permIcon,
                                        contentDescription = null,
                                        tint = if (collabSelected) Color.White else permTint.copy(alpha = 0.85f),
                                        modifier = Modifier.size(11.5.dp)
                                    )
                                    Text(
                                        text = leftLabel,
                                        color = if (collabSelected) Color.White else colors.textSecondary,
                                        fontSize = 10.5.sp,
                                        fontWeight = if (collabSelected) FontWeight.SemiBold else FontWeight.Medium,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                    if (canOpenPermMenu) {
                                        Icon(
                                            imageVector = Icons.Default.KeyboardArrowDown,
                                            contentDescription = null,
                                            tint = Color.White.copy(alpha = 0.88f),
                                            modifier = Modifier.size(13.dp)
                                        )
                                    }
                                }

                                if (canOpenPermMenu) {
                                    DropdownMenu(
                                        expanded = showPermissionMenu,
                                        onDismissRequest = { showPermissionMenu = false },
                                        containerColor = colors.surface
                                    ) {
                                        DropdownMenuItem(
                                            text = {
                                                val suffix = if (isTurnRunning) " · 下轮生效".loc else ""
                                                Text(
                                                    text = "当前对话审核模式".loc + suffix,
                                                    fontSize = 11.5.sp,
                                                    color = if (isTurnRunning) colors.accentOrange else colors.textMuted,
                                                    fontWeight = FontWeight.Medium
                                                )
                                            },
                                            enabled = false,
                                            onClick = {}
                                        )
                                        DropdownMenuItem(
                                            text = {
                                                Text(
                                                    text = "跟随全局默认 (%s)".loc(
                                                        com.antigravity.mobile.data.model.PermissionStateResponse.compactLabel(
                                                            effectiveGlobalPermissionMode
                                                        )
                                                    ),
                                                    fontWeight = if (!isPermissionOverridden) FontWeight.SemiBold else FontWeight.Normal,
                                                    color = colors.textPrimary
                                                )
                                            },
                                            trailingIcon = if (!isPermissionOverridden) {
                                                {
                                                    Icon(
                                                        imageVector = Icons.Default.Check,
                                                        contentDescription = null,
                                                        tint = colors.accentIndigo,
                                                        modifier = Modifier.size(16.dp)
                                                    )
                                                }
                                            } else null,
                                            onClick = {
                                                showPermissionMenu = false
                                                onSelectPermissionMode?.invoke("inherit")
                                            }
                                        )
                                        listOf(
                                            "strict" to com.antigravity.mobile.data.model.PermissionStateResponse.localizedLabel("strict", showSandbox = showPermissionSandboxLabels),
                                            "auto" to com.antigravity.mobile.data.model.PermissionStateResponse.localizedLabel("auto", showSandbox = showPermissionSandboxLabels),
                                            "turbo" to com.antigravity.mobile.data.model.PermissionStateResponse.localizedLabel("turbo", showSandbox = showPermissionSandboxLabels)
                                        ).forEach { (mode, label) ->
                                            val selected = isPermissionOverridden && perm == mode
                                            val selectedTint = when (mode) {
                                                "turbo" -> colors.accentOrange
                                                else -> colors.accentIndigo
                                            }
                                            DropdownMenuItem(
                                                text = {
                                                    Text(
                                                        text = label,
                                                        fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                                                        color = if (selected && mode == "turbo") colors.accentOrange else colors.textPrimary
                                                    )
                                                },
                                                trailingIcon = if (selected) {
                                                    {
                                                        Icon(
                                                            imageVector = Icons.Default.Check,
                                                            contentDescription = null,
                                                            tint = selectedTint,
                                                            modifier = Modifier.size(16.dp)
                                                        )
                                                    }
                                                } else null,
                                                onClick = {
                                                    showPermissionMenu = false
                                                    onSelectPermissionMode?.invoke(mode)
                                                }
                                            )
                                        }
                                    }
                                }
                            }

                            Row(
                                modifier = Modifier
                                    .weight(1f, fill = false)
                                    .height(24.dp)
                                    .clip(RoundedCornerShape(6.dp))
                                    .background(if (roSelected) tealColor else Color.Transparent)
                                    .clickable(enabled = !isBusy && !roSelected) {
                                        onSwitchMode("readonly")
                                    }
                                    .padding(horizontal = 6.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(3.dp)
                            ) {
                                Icon(
                                    imageVector = Icons.Default.Visibility,
                                    contentDescription = null,
                                    tint = if (roSelected) Color.White else colors.textSecondary,
                                    modifier = Modifier.size(11.5.dp)
                                )
                                Text(
                                    text = rightLabel,
                                    color = if (roSelected) Color.White else colors.textSecondary,
                                    fontSize = 10.5.sp,
                                    fontWeight = if (roSelected) FontWeight.SemiBold else FontWeight.Medium,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                        }
                    }

                    @Composable
                    fun CountdownLabel() {
                        Text(
                            text = countdownText,
                            color = colors.textSecondary,
                            fontSize = 11.sp,
                            fontWeight = FontWeight.Medium,
                            maxLines = 1,
                            softWrap = false,
                            style = TextStyle(fontFeatureSettings = "tnum")
                        )
                    }

                    @Composable
                    fun ActionButtons() {
                        ShareActionPill(
                            label = copyLabel,
                            tint = colors.accentIndigo,
                            bg = colors.accentIndigo.copy(alpha = if (colors.isDark) 0.22f else 0.14f),
                            border = colors.accentIndigo.copy(alpha = 0.36f),
                            enabled = !isBusy && !share.shareUrl.isNullOrBlank(),
                            onClick = onCopyLink
                        )
                        ShareActionPill(
                            label = revokeLabel,
                            tint = redColor,
                            bg = redColor.copy(alpha = if (colors.isDark) 0.18f else 0.13f),
                            border = redColor.copy(alpha = 0.34f),
                            enabled = !isBusy,
                            onClick = onRevoke
                        )
                    }

                    if (useTwoRows) {
                        Column(
                            modifier = Modifier.fillMaxWidth(),
                            verticalArrangement = Arrangement.spacedBy(6.dp)
                        ) {
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.SpaceBetween
                            ) {
                                SegmentedModeSwitch(
                                    Modifier
                                        .weight(1f, fill = false)
                                        .padding(end = 8.dp)
                                )
                                CountdownLabel()
                            }
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp, Alignment.End)
                            ) {
                                ActionButtons()
                            }
                        }
                    } else {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(5.dp)
                        ) {
                            Row(
                                modifier = Modifier
                                    .weight(1f)
                                    .padding(end = 2.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(5.dp)
                            ) {
                                SegmentedModeSwitch(Modifier.weight(1f, fill = false))
                                CountdownLabel()
                            }
                            ActionButtons()
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun ShareActionPill(
    label: String,
    tint: Color,
    bg: Color,
    border: Color,
    enabled: Boolean,
    maxWidth: androidx.compose.ui.unit.Dp = androidx.compose.ui.unit.Dp.Unspecified,
    onClick: () -> Unit
) {
    Surface(
        onClick = onClick,
        enabled = enabled,
        shape = RoundedCornerShape(8.dp),
        color = bg,
        border = BorderStroke(0.8.dp, border)
    ) {
        Box(
            modifier = Modifier
                .height(28.dp)
                .then(if (maxWidth != androidx.compose.ui.unit.Dp.Unspecified) Modifier.widthIn(max = maxWidth) else Modifier)
                .padding(horizontal = 8.dp),
            contentAlignment = Alignment.Center
        ) {
            Text(
                text = label,
                color = if (enabled) tint else tint.copy(alpha = 0.45f),
                fontSize = 11.sp,
                fontWeight = FontWeight.SemiBold,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
        }
    }
}

/**
 * Single-line share start anchor divider placed directly above the starting user message.
 */
@Composable
fun GuestShareStartDivider(
    share: GuestShareState,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val tealColor = if (colors.isDark) ShareTealDark else ShareTealLight
    val amberColor = if (colors.isDark) ShareAmberDark else ShareAmberLight
    val expired = share.isEffectivelyExpired()
    val tint = when {
        expired -> amberColor
        share.isReadOnly -> tealColor
        else -> colors.accentIndigo
    }

    Row(
        modifier = modifier
            .fillMaxWidth()
            .padding(vertical = 8.dp, horizontal = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        HorizontalDivider(
            modifier = Modifier.weight(1f),
            thickness = 0.7.dp,
            color = tint.copy(alpha = 0.28f)
        )
        Surface(
            modifier = Modifier.widthIn(max = 280.dp),
            shape = CircleShape,
            color = tint.copy(alpha = if (colors.isDark) 0.15f else 0.10f),
            border = BorderStroke(0.7.dp, tint.copy(alpha = 0.32f))
        ) {
            Row(
                modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(5.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.Link,
                    contentDescription = null,
                    tint = tint,
                    modifier = Modifier.size(12.dp)
                )
                Text(
                    text = share.dividerLabel,
                    color = tint,
                    fontSize = 11.sp,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }
        }
        HorizontalDivider(
            modifier = Modifier.weight(1f),
            thickness = 0.7.dp,
            color = tint.copy(alpha = 0.28f)
        )
    }
}

/**
 * Mandatory secondary confirmation modal shown after tapping "从此处分享对话".
 * Offers TTL presets (30 分钟 / 1 小时 / 2 小时 · 默认 / 6 小时) in a 2×2 grid, amber LLM context memory notice,
 * and indigo REQUEST_REVIEW safeguard notice.
 */
@Composable
fun GuestShareCreateDialog(
    prompt: GuestShareCreatePrompt,
    isBusy: Boolean,
    onDismiss: () -> Unit,
    onConfirm: (ttlSeconds: Int) -> Unit
) {
    val colors = AntigravityTheme.colors
    val amberColor = if (colors.isDark) ShareAmberDark else ShareAmberLight
    var selectedTtl by remember(prompt) { mutableIntStateOf(7200) }
    val currentLang = L10n.currentLang
    val ttlOptions = remember(currentLang) {
        listOf(
            1800 to "30 分钟".loc,
            3600 to "1 小时".loc,
            7200 to "2 小时 · 默认".loc,
            21600 to "6 小时".loc
        )
    }

    Dialog(
        onDismissRequest = { if (!isBusy) onDismiss() },
        properties = DialogProperties(usePlatformDefaultWidth = false)
    ) {
        Surface(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 20.dp),
            shape = RoundedCornerShape(20.dp),
            color = colors.surface,
            border = BorderStroke(0.8.dp, colors.border.copy(alpha = 0.65f)),
            tonalElevation = 6.dp
        ) {
            Column(
                modifier = Modifier.padding(20.dp),
                verticalArrangement = Arrangement.spacedBy(14.dp)
            ) {
                // Header
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    Box(
                        modifier = Modifier
                            .size(36.dp)
                            .clip(RoundedCornerShape(10.dp))
                            .background(colors.accentIndigo.copy(alpha = 0.16f)),
                        contentAlignment = Alignment.Center
                    ) {
                        Icon(
                            imageVector = Icons.Default.Link,
                            contentDescription = null,
                            tint = colors.accentIndigo,
                            modifier = Modifier.size(19.dp)
                        )
                    }
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            text = "创建对话分享链接".loc,
                            color = colors.textPrimary,
                            fontSize = 16.sp,
                            fontWeight = FontWeight.Bold
                        )
                        val sub = if (prompt.fromTurnNumber > 0) {
                            "仅从第 %d 轮起对访客可见".loc(prompt.fromTurnNumber)
                        } else {
                            "仅从此轮及之后内容对访客可见".loc
                        }
                        Text(
                            text = sub,
                            color = colors.textSecondary,
                            fontSize = 12.sp
                        )
                    }
                }

                // Message preview snippet
                if (prompt.messagePreview.isNotBlank()) {
                    Surface(
                        shape = RoundedCornerShape(10.dp),
                        color = colors.surfaceVariant.copy(alpha = 0.55f),
                        border = BorderStroke(0.6.dp, colors.border.copy(alpha = 0.4f))
                    ) {
                        val isolatedPreview = "\u2068${prompt.messagePreview}\u2069"
                        val quotedPreview = when (currentLang) {
                            L10n.AppLang.ZH, L10n.AppLang.ZH_HANT, L10n.AppLang.JA -> "「$isolatedPreview」"
                            L10n.AppLang.FR, L10n.AppLang.RU, L10n.AppLang.UK, L10n.AppLang.AR -> "«$isolatedPreview»"
                            else -> "“$isolatedPreview”"
                        }
                        Text(
                            text = quotedPreview,
                            color = colors.textSecondary,
                            fontSize = 12.sp,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(horizontal = 12.dp, vertical = 8.dp)
                        )
                    }
                }

                // TTL duration chips
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(
                        text = "授权有效期".loc,
                        color = colors.textSecondary,
                        fontSize = 12.sp,
                        fontWeight = FontWeight.SemiBold
                    )
                    Column(
                        modifier = Modifier.fillMaxWidth(),
                        verticalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        ttlOptions.chunked(2).forEach { rowItems ->
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.spacedBy(8.dp)
                            ) {
                                rowItems.forEach { (sec, label) ->
                                    val selected = selectedTtl == sec
                                    Surface(
                                        onClick = { selectedTtl = sec },
                                        modifier = Modifier.weight(1f),
                                        shape = RoundedCornerShape(10.dp),
                                        color = if (selected) {
                                            colors.accentIndigo.copy(alpha = if (colors.isDark) 0.24f else 0.14f)
                                        } else {
                                            colors.surfaceVariant.copy(alpha = 0.55f)
                                        },
                                        border = BorderStroke(
                                            width = if (selected) 1.3.dp else 0.7.dp,
                                            color = if (selected) colors.accentIndigo else colors.border.copy(alpha = 0.5f)
                                        )
                                    ) {
                                        Box(
                                            modifier = Modifier
                                                .heightIn(min = 38.dp)
                                                .padding(horizontal = 6.dp, vertical = 6.dp),
                                            contentAlignment = Alignment.Center
                                        ) {
                                            Text(
                                                text = label,
                                                color = if (selected) colors.accentIndigo else colors.textPrimary,
                                                fontSize = 11.5.sp,
                                                lineHeight = 14.sp,
                                                fontWeight = if (selected) FontWeight.Bold else FontWeight.Medium,
                                                maxLines = 2,
                                                overflow = TextOverflow.Ellipsis,
                                                textAlign = TextAlign.Center
                                            )
                                        }
                                    }
                                }
                            }
                        }
                    }
                }

                // Mandatory Amber Warning: LLM still remembers prior context
                Surface(
                    shape = RoundedCornerShape(12.dp),
                    color = amberColor.copy(alpha = if (colors.isDark) 0.13f else 0.10f),
                    border = BorderStroke(0.8.dp, amberColor.copy(alpha = 0.34f))
                ) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 12.dp, vertical = 10.dp),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        verticalAlignment = Alignment.Top
                    ) {
                        Icon(
                            imageVector = Icons.Default.Warning,
                            contentDescription = null,
                            tint = amberColor,
                            modifier = Modifier
                                .padding(top = 1.dp)
                                .size(16.dp)
                        )
                        Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                            Text(
                                text = "AI 仍会记得本会话前文".loc,
                                color = amberColor,
                                fontSize = 12.5.sp,
                                fontWeight = FontWeight.SemiBold
                            )
                            Text(
                                text = "访客界面不会展示此消息之前的记录，但对话模型上下文仍包含更早轮次；如前文含敏感密钥或私密信息，请勿直接分享。".loc,
                                color = colors.textSecondary,
                                fontSize = 11.5.sp,
                                lineHeight = 16.sp
                            )
                        }
                    }
                }

                // Indigo Safeguard note: Default REQUEST_REVIEW + expiry pause
                Surface(
                    shape = RoundedCornerShape(12.dp),
                    color = colors.accentIndigo.copy(alpha = if (colors.isDark) 0.12f else 0.08f),
                    border = BorderStroke(0.8.dp, colors.accentIndigo.copy(alpha = 0.28f))
                ) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 12.dp, vertical = 10.dp),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        verticalAlignment = Alignment.Top
                    ) {
                        Icon(
                            imageVector = Icons.Default.Shield,
                            contentDescription = null,
                            tint = colors.accentIndigo,
                            modifier = Modifier
                                .padding(top = 1.dp)
                                .size(16.dp)
                        )
                        Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                            Text(
                                text = "默认进入「请求审批」模式".loc,
                                color = colors.accentIndigo,
                                fontSize = 12.5.sp,
                                fontWeight = FontWeight.SemiBold
                            )
                            Text(
                                text = "外链采用端到端加密，Agent 执行本地命令或改文件必须由你的手机审批；分享期间可点顶部「审批协作」调整权限，到期自动暂停或随时撤销。".loc,
                                color = colors.textSecondary,
                                fontSize = 11.5.sp,
                                lineHeight = 16.sp
                            )
                        }
                    }
                }

                // Footer buttons
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    Surface(
                        onClick = onDismiss,
                        enabled = !isBusy,
                        modifier = Modifier
                            .weight(1f)
                            .heightIn(min = 42.dp),
                        shape = RoundedCornerShape(12.dp),
                        color = colors.surfaceVariant.copy(alpha = 0.7f)
                    ) {
                        Box(
                            modifier = Modifier.padding(horizontal = 8.dp, vertical = 8.dp),
                            contentAlignment = Alignment.Center
                        ) {
                            Text(
                                text = "取消".loc,
                                color = colors.textPrimary,
                                fontSize = 14.sp,
                                fontWeight = FontWeight.SemiBold,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    }
                    Button(
                        onClick = { onConfirm(selectedTtl) },
                        enabled = !isBusy,
                        modifier = Modifier
                            .weight(1.45f)
                            .heightIn(min = 42.dp),
                        shape = RoundedCornerShape(12.dp),
                        colors = ButtonDefaults.buttonColors(
                            containerColor = colors.accentIndigo,
                            contentColor = Color.White
                        ),
                        contentPadding = PaddingValues(horizontal = 10.dp, vertical = 8.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Default.ContentCopy,
                            contentDescription = null,
                            modifier = Modifier.size(15.dp)
                        )
                        Spacer(modifier = Modifier.width(6.dp))
                        Text(
                            text = "创建并复制链接".loc,
                            fontSize = 13.sp,
                            lineHeight = 15.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                            textAlign = TextAlign.Center
                        )
                    }
                }
            }
        }
    }
}

/**
 * Mandatory Risk Confirmation Modal when elevating permission to Auto/Turbo while sharing,
 * or when resuming Collaborate mode from Read-Only while permission is already Auto/Turbo (B3).
 */
@Composable
fun GuestShareRiskConfirmDialog(
    prompt: GuestShareElevatedRiskPrompt,
    isBusy: Boolean,
    onDismiss: () -> Unit,
    onFallbackOrCancel: () -> Unit,
    onConfirmProceed: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val amberColor = if (colors.isDark) ShareAmberDark else ShareAmberLight
    val redColor = if (colors.isDark) ShareRedDark else ShareRedLight
    val accent = if (prompt.isTurbo) redColor else amberColor
    val modeLabel = if (prompt.isTurbo) "Turbo（全自动无沙箱）".loc else "Auto（智能自动）".loc

    Dialog(
        onDismissRequest = { if (!isBusy) onDismiss() },
        properties = DialogProperties(usePlatformDefaultWidth = false)
    ) {
        Surface(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 20.dp),
            shape = RoundedCornerShape(20.dp),
            color = colors.surface,
            border = BorderStroke(1.dp, accent.copy(alpha = 0.45f)),
            tonalElevation = 6.dp
        ) {
            Column(
                modifier = Modifier.padding(20.dp),
                verticalArrangement = Arrangement.spacedBy(14.dp)
            ) {
                // Header
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    Box(
                        modifier = Modifier
                            .size(38.dp)
                            .clip(RoundedCornerShape(10.dp))
                            .background(accent.copy(alpha = 0.16f)),
                        contentAlignment = Alignment.Center
                    ) {
                        Icon(
                            imageVector = if (prompt.isTurbo) Icons.Default.Bolt else Icons.Default.Warning,
                            contentDescription = null,
                            tint = accent,
                            modifier = Modifier.size(21.dp)
                        )
                    }
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            text = if (prompt.isFromReadOnlyResume) {
                                "当前处于高权限 · 确认恢复协作？".loc
                            } else if (prompt.isTurbo) {
                                "分享中开启 Turbo 风险确认".loc
                            } else {
                                "分享中切换 Auto 风险确认".loc
                            },
                            color = colors.textPrimary,
                            fontSize = 15.5.sp,
                            fontWeight = FontWeight.Bold
                        )
                        Text(
                            text = "本会话正在对外分享 · 目标权限：%s".loc(modeLabel),
                            color = accent,
                            fontSize = 12.sp,
                            fontWeight = FontWeight.Medium
                        )
                    }
                }

                // Risk body card
                Surface(
                    shape = RoundedCornerShape(12.dp),
                    color = accent.copy(alpha = if (colors.isDark) 0.12f else 0.08f),
                    border = BorderStroke(0.8.dp, accent.copy(alpha = 0.30f))
                ) {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(12.dp),
                        verticalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        val line1 = if (prompt.isTurbo) {
                            "• 访客发出的指令可能触发 Agent 不经审批直接执行本机终端命令或修改工作区外文件。".loc
                        } else {
                            "• 访客发出的指令可能触发 Agent 在沙箱内自动读写文件或执行常规命令，无需逐条手机审批。".loc
                        }
                        Text(
                            text = line1,
                            color = colors.textPrimary,
                            fontSize = 12.5.sp,
                            lineHeight = 18.sp
                        )
                        Text(
                            text = "• 请确保你完全信任该分享链接的持有者，并在旁实时关注协作过程；随时可在顶部栏切回「仅围观」或一键撤销。".loc,
                            color = colors.textSecondary,
                            fontSize = 12.sp,
                            lineHeight = 17.sp
                        )
                        Text(
                            text = "• 到期后若点击「一键延续」，权限将自动安全回落为「请求审批」。".loc,
                            color = colors.textSecondary,
                            fontSize = 11.5.sp,
                            lineHeight = 16.sp
                        )
                    }
                }

                // Actions
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    Surface(
                        onClick = onFallbackOrCancel,
                        enabled = !isBusy,
                        modifier = Modifier
                            .weight(1f)
                            .heightIn(min = 42.dp),
                        shape = RoundedCornerShape(12.dp),
                        color = if (prompt.isFromReadOnlyResume) {
                            colors.accentIndigo.copy(alpha = if (colors.isDark) 0.20f else 0.12f)
                        } else {
                            colors.surfaceVariant.copy(alpha = 0.7f)
                        },
                        border = if (prompt.isFromReadOnlyResume) {
                            BorderStroke(0.8.dp, colors.accentIndigo.copy(alpha = 0.4f))
                        } else null
                    ) {
                        Box(
                            modifier = Modifier.padding(horizontal = 8.dp, vertical = 8.dp),
                            contentAlignment = Alignment.Center
                        ) {
                            Text(
                                text = if (prompt.isFromReadOnlyResume) "切回请求审批".loc else "保持请求审批".loc,
                                color = if (prompt.isFromReadOnlyResume) colors.accentIndigo else colors.textPrimary,
                                fontSize = 12.5.sp,
                                lineHeight = 15.sp,
                                fontWeight = FontWeight.SemiBold,
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis,
                                textAlign = TextAlign.Center
                            )
                        }
                    }

                    Button(
                        onClick = onConfirmProceed,
                        enabled = !isBusy,
                        modifier = Modifier
                            .weight(1.25f)
                            .heightIn(min = 42.dp),
                        shape = RoundedCornerShape(12.dp),
                        colors = ButtonDefaults.buttonColors(
                            containerColor = accent,
                            contentColor = Color.White
                        ),
                        contentPadding = PaddingValues(horizontal = 10.dp, vertical = 8.dp)
                    ) {
                        Text(
                            text = when {
                                prompt.isFromReadOnlyResume -> "信任对方，继续协作".loc
                                prompt.isTurbo -> "信任对方，开 Turbo".loc
                                else -> "信任对方，切 Auto".loc
                            },
                            fontSize = 12.5.sp,
                            lineHeight = 15.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                            textAlign = TextAlign.Center
                        )
                    }
                }
            }
        }
    }
}
