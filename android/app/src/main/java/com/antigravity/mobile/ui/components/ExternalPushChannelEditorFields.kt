package com.antigravity.mobile.ui.components

import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.UnfoldMore
import androidx.compose.material.icons.filled.Visibility
import androidx.compose.material.icons.filled.VisibilityOff
import androidx.compose.material3.CircularProgressIndicator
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
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.intl.LocaleList
import androidx.compose.ui.text.style.Hyphens
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.R
import com.antigravity.mobile.data.model.ExternalPushChannel
import com.antigravity.mobile.data.model.ExternalPushChannelType
import com.antigravity.mobile.data.model.ExternalPushClickMode
import com.antigravity.mobile.data.model.ExternalPushValidator
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.AppColors
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.rememberHaptic

/**
 * 外部推送设置页与编辑页共享的表单行、选择器、反馈横幅与 L2 聚合入口组件。
 */
@Composable
internal fun PushFeedbackBanner(
    text: String,
    isError: Boolean,
    colors: AppColors
) {
    val accent = if (isError) colors.accentRed else colors.accentGreen
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(10.dp))
            .background(accent.copy(alpha = if (colors.isDark) 0.16f else 0.12f))
            .border(0.6.dp, accent.copy(alpha = 0.38f), RoundedCornerShape(10.dp))
            .padding(horizontal = 12.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        Text(
            text = text,
            color = accent,
            fontSize = 12.5.sp,
            fontWeight = FontWeight.Medium,
            lineHeight = 18.sp
        )
    }
}

/**
 * L2「提醒内容」底部的外部推送渠道聚合入口区块，零侵入 L1 主设置页。
 */
@Composable
internal fun ExternalPushChannelsEntrySection(
    channels: List<ExternalPushChannel>,
    isSupported: Boolean,
    loadedOnce: Boolean,
    onClick: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val enabledCount = channels.count { it.enabled }
    val badgeText = when {
        !isSupported -> "需升级网关".loc
        channels.isNotEmpty() -> "已启用 %1\$d/%2\$d".loc(enabledCount, channels.size)
        loadedOnce -> "未配置".loc
        else -> ""
    }
    val badgeAccent = if (!isSupported) colors.accentOrange else colors.accentIndigo

    SettingsSection(
        title = "外部推送".loc,
        footer = "配置保存在本机网关，与 App 原生推送并行触发。".loc
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(12.dp))
                .background(colors.surface)
                .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                .clickable {
                    haptic.light()
                    onClick()
                }
                .padding(horizontal = 16.dp, vertical = 13.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            Column(
                modifier = Modifier.weight(1f),
                verticalArrangement = Arrangement.spacedBy(2.dp)
            ) {
                Text(
                    text = "外部推送渠道".loc,
                    color = colors.textPrimary,
                    fontSize = 15.sp,
                    fontWeight = FontWeight.Medium
                )
                Text(
                    text = if (L10n.currentLang == L10n.AppLang.ZH) {
                        "Bark、飞书、钉钉与 Webhook"
                    } else {
                        "Telegram、Discord、Slack 与 Webhook".loc
                    },
                    color = colors.textSecondary,
                    fontSize = 12.sp,
                    lineHeight = 16.sp
                )
            }
            if (badgeText.isNotEmpty()) {
                Text(
                    text = badgeText,
                    color = badgeAccent,
                    fontSize = 11.5.sp,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    softWrap = false,
                    modifier = Modifier
                        .clip(RoundedCornerShape(999.dp))
                        .background(badgeAccent.copy(alpha = if (colors.isDark) 0.22f else 0.12f))
                        .padding(horizontal = 8.dp, vertical = 3.dp)
                )
            }
            Icon(
                imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                contentDescription = null,
                tint = colors.textMuted,
                modifier = Modifier.size(18.dp)
            )
        }
    }
}

@Composable
internal fun EnvReadOnlyBanner(colors: AppColors) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(12.dp))
            .background(colors.accentOrange.copy(alpha = if (colors.isDark) 0.14f else 0.09f))
            .border(0.8.dp, colors.accentOrange.copy(alpha = 0.38f), RoundedCornerShape(12.dp))
            .padding(horizontal = 12.dp, vertical = 10.dp),
        verticalAlignment = Alignment.Top,
        horizontalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        Text(
            text = "环境变量".loc,
            color = colors.accentOrange,
            fontSize = 11.sp,
            fontWeight = FontWeight.SemiBold,
            modifier = Modifier
                .padding(top = 1.dp)
                .clip(RoundedCornerShape(5.dp))
                .background(colors.accentOrange.copy(alpha = if (colors.isDark) 0.22f else 0.16f))
                .padding(horizontal = 6.dp, vertical = 2.dp)
        )
        Text(
            text = "环境变量渠道不可在界面修改或删除，可点击下方「发送测试推送」验证连通性。".loc,
            color = colors.textPrimary,
            fontSize = 12.5.sp,
            lineHeight = 18.sp,
            modifier = Modifier.weight(1f)
        )
    }
}

@Composable
internal fun InlineDeleteConfirmCard(
    colors: AppColors,
    isDeleting: Boolean,
    onCancel: () -> Unit,
    onConfirm: () -> Unit
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(12.dp))
            .background(colors.accentRed.copy(alpha = if (colors.isDark) 0.14f else 0.09f))
            .border(0.8.dp, colors.accentRed.copy(alpha = 0.45f), RoundedCornerShape(12.dp))
            .padding(horizontal = 12.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        Text(
            text = "确定删除该推送渠道吗？".loc,
            color = colors.accentRed,
            fontSize = 13.sp,
            fontWeight = FontWeight.SemiBold,
            modifier = Modifier.weight(1f)
        )
        Box(
            modifier = Modifier
                .clip(RoundedCornerShape(8.dp))
                .background(colors.surfaceVariant)
                .clickable(enabled = !isDeleting, onClick = onCancel)
                .padding(horizontal = 10.dp, vertical = 6.dp)
        ) {
            Text(
                text = "取消".loc,
                color = colors.textPrimary,
                fontSize = 12.5.sp,
                fontWeight = FontWeight.Medium
            )
        }
        Box(
            modifier = Modifier
                .clip(RoundedCornerShape(8.dp))
                .background(colors.accentRed)
                .clickable(enabled = !isDeleting, onClick = onConfirm)
                .padding(horizontal = 12.dp, vertical = 6.dp),
            contentAlignment = Alignment.Center
        ) {
            if (isDeleting) {
                CircularProgressIndicator(
                    color = Color.White,
                    strokeWidth = 1.6.dp,
                    modifier = Modifier.size(14.dp)
                )
            } else {
                Text(
                    text = "删除".loc,
                    color = Color.White,
                    fontSize = 12.5.sp,
                    fontWeight = FontWeight.SemiBold
                )
            }
        }
    }
}

@Composable
internal fun ProviderTypeSegmentedBar(
    types: List<ExternalPushChannelType>,
    selected: ExternalPushChannelType,
    enabled: Boolean,
    colors: AppColors,
    onSelect: (ExternalPushChannelType) -> Unit
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(10.dp))
            .background(colors.surfaceVariant)
            .alpha(if (enabled) 1f else 0.6f)
            .padding(3.dp),
        horizontalArrangement = Arrangement.spacedBy(2.dp)
    ) {
        types.forEach { provider ->
            val active = provider == selected
            val labelText = provider.localizedSegmentLabel()
            Box(
                modifier = Modifier
                    .weight(labelText.length.coerceIn(4, 9).toFloat())
                    .clip(RoundedCornerShape(8.dp))
                    .background(if (active) colors.surface else Color.Transparent)
                    .clickable(enabled = enabled) { onSelect(provider) }
                    .padding(horizontal = 2.dp, vertical = 7.dp),
                contentAlignment = Alignment.Center
            ) {
                Text(
                    text = labelText,
                    color = if (active) colors.textPrimary else colors.textSecondary,
                    fontSize = if (types.size <= 4) 12.sp else 11.5.sp,
                    fontWeight = if (active) FontWeight.SemiBold else FontWeight.Medium,
                    maxLines = 1,
                    softWrap = false,
                    overflow = TextOverflow.Ellipsis,
                    textAlign = TextAlign.Center
                )
            }
        }
    }
}

@Composable
internal fun EditorCard(
    colors: AppColors,
    content: @Composable () -> Unit
) {
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(12.dp))
            .background(colors.surface)
            .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
    ) {
        content()
    }
}

@Composable
internal fun EditorRowDivider(colors: AppColors) {
    HorizontalDivider(
        color = colors.separator.copy(alpha = 0.35f),
        thickness = 0.5.dp,
        modifier = Modifier.padding(start = 14.dp)
    )
}

@Composable
internal fun EditorTextFieldRow(
    label: String,
    value: String,
    placeholder: String,
    enabled: Boolean,
    colors: AppColors,
    monospace: Boolean = false,
    keyboardType: KeyboardType = KeyboardType.Text,
    onValueChange: (String) -> Unit,
    belowField: (@Composable () -> Unit)? = null
) {
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 14.dp, vertical = 11.dp),
        verticalArrangement = Arrangement.spacedBy(4.dp)
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            Text(
                text = label,
                color = colors.textPrimary,
                fontSize = 14.sp,
                lineHeight = 18.sp,
                fontWeight = FontWeight.Medium,
                style = TextStyle(
                    hyphens = Hyphens.Auto,
                    localeList = LocaleList(L10n.numberLocale().toLanguageTag())
                ),
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.widthIn(max = 152.dp)
            )
            Box(
                modifier = Modifier.weight(1f),
                contentAlignment = Alignment.CenterEnd
            ) {
                val outerDir = androidx.compose.ui.platform.LocalLayoutDirection.current
                val isOuterRtl = outerDir == androidx.compose.ui.unit.LayoutDirection.Rtl
                val forceLtr = monospace || keyboardType == KeyboardType.Uri
                val fieldDirection = if (forceLtr) androidx.compose.ui.unit.LayoutDirection.Ltr else outerDir
                val outerEdgeAlign = if (isOuterRtl && forceLtr) TextAlign.Start else TextAlign.End
                CompositionLocalProvider(androidx.compose.ui.platform.LocalLayoutDirection provides fieldDirection) {
                    if (value.isEmpty() && placeholder.isNotEmpty()) {
                        Text(
                            text = placeholder,
                            color = colors.textMuted,
                            fontSize = if (monospace) 13.sp else 14.sp,
                            fontFamily = if (monospace) FontFamily.Monospace else FontFamily.Default,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            textAlign = outerEdgeAlign,
                            modifier = Modifier.fillMaxWidth()
                        )
                    }
                    BasicTextField(
                        value = value,
                        onValueChange = onValueChange,
                        enabled = enabled,
                        singleLine = true,
                        keyboardOptions = KeyboardOptions(keyboardType = keyboardType),
                        cursorBrush = SolidColor(colors.accentIndigo),
                        textStyle = TextStyle(
                            color = if (enabled) colors.textPrimary else colors.textSecondary,
                            fontSize = if (monospace) 13.sp else 14.sp,
                            fontFamily = if (monospace) FontFamily.Monospace else FontFamily.Default,
                            textAlign = outerEdgeAlign
                        ),
                        modifier = Modifier.fillMaxWidth()
                    )
                }
            }
        }
        belowField?.invoke()
    }
}

@Composable
internal fun EditorSecretFieldRow(
    label: String,
    value: String,
    emptyPlaceholder: String,
    hasPreservableStored: Boolean,
    clearChecked: Boolean,
    showPlaintext: Boolean,
    enabled: Boolean,
    isEnv: Boolean,
    colors: AppColors,
    onValueChange: (String) -> Unit,
    onClearChange: (Boolean) -> Unit,
    onToggleVisibility: () -> Unit
) {
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 14.dp, vertical = 11.dp),
        verticalArrangement = Arrangement.spacedBy(6.dp)
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            Text(
                text = label,
                color = colors.textPrimary,
                fontSize = 14.sp,
                lineHeight = 18.sp,
                fontWeight = FontWeight.Medium,
                style = TextStyle(
                    hyphens = Hyphens.Auto,
                    localeList = LocaleList(L10n.numberLocale().toLanguageTag())
                ),
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.widthIn(max = 152.dp)
            )
            Box(
                modifier = Modifier.weight(1f),
                contentAlignment = Alignment.CenterEnd
            ) {
                if (value.isEmpty()) {
                    val showConfiguredGreen = hasPreservableStored && !clearChecked
                    val configuredPlaceholder = if (isEnv) "已配置".loc else "已配置（留空不变）".loc
                    Text(
                        text = if (showConfiguredGreen) configuredPlaceholder else emptyPlaceholder,
                        color = if (showConfiguredGreen) colors.accentGreen else colors.textMuted,
                        fontSize = 13.sp,
                        fontWeight = if (showConfiguredGreen) FontWeight.Medium else FontWeight.Normal,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        textAlign = TextAlign.End,
                        modifier = Modifier.fillMaxWidth()
                    )
                }
                val isOuterRtlSecret = androidx.compose.ui.platform.LocalLayoutDirection.current == androidx.compose.ui.unit.LayoutDirection.Rtl
                val secretAlign = if (isOuterRtlSecret) TextAlign.Start else TextAlign.End
                CompositionLocalProvider(androidx.compose.ui.platform.LocalLayoutDirection provides androidx.compose.ui.unit.LayoutDirection.Ltr) {
                    BasicTextField(
                        value = value,
                        onValueChange = onValueChange,
                        enabled = enabled,
                        singleLine = true,
                        visualTransformation = if (showPlaintext) VisualTransformation.None else PasswordVisualTransformation(),
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password),
                        cursorBrush = SolidColor(colors.accentIndigo),
                        textStyle = TextStyle(
                            color = if (enabled) colors.textPrimary else colors.textSecondary,
                            fontSize = 13.sp,
                            fontFamily = FontFamily.Monospace,
                            textAlign = secretAlign
                        ),
                        modifier = Modifier.fillMaxWidth()
                    )
                }
            }
            if (value.isNotEmpty()) {
                Icon(
                    imageVector = if (showPlaintext) Icons.Default.VisibilityOff else Icons.Default.Visibility,
                    contentDescription = if (showPlaintext) "隐藏密钥".loc else "显示密钥".loc,
                    tint = colors.textMuted,
                    modifier = Modifier
                        .size(18.dp)
                        .clickable(enabled = enabled, onClick = onToggleVisibility)
                )
            }
        }

        if (hasPreservableStored && !isEnv) {
            Row(
                modifier = Modifier
                    .clip(RoundedCornerShape(6.dp))
                    .clickable(enabled = enabled) { onClearChange(!clearChecked) }
                    .padding(vertical = 2.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Box(
                    modifier = Modifier
                        .size(16.dp)
                        .clip(RoundedCornerShape(4.dp))
                        .background(if (clearChecked) colors.accentIndigo else Color.Transparent)
                        .border(
                            width = 1.2.dp,
                            color = if (clearChecked) colors.accentIndigo else colors.textMuted,
                            shape = RoundedCornerShape(4.dp)
                        ),
                    contentAlignment = Alignment.Center
                ) {
                    if (clearChecked) {
                        Icon(
                            imageVector = Icons.Default.Check,
                            contentDescription = null,
                            tint = Color.White,
                            modifier = Modifier.size(11.dp)
                        )
                    }
                }
                Text(
                    text = "清除已存密钥".loc,
                    color = colors.textSecondary,
                    fontSize = 12.sp
                )
            }
        }
    }
}

@Composable
internal fun BarkStatusIconsPreviewRow(colors: AppColors) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 14.dp, vertical = 11.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween
    ) {
        Text(
            text = "状态图标".loc,
            color = colors.textPrimary,
            fontSize = 14.sp,
            fontWeight = FontWeight.Medium
        )
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            val iconResIds = listOf(
                R.drawable.push_success,
                R.drawable.push_action,
                R.drawable.push_alert,
                R.drawable.push_quota
            )
            iconResIds.forEach { resId ->
                Image(
                    painter = painterResource(id = resId),
                    contentDescription = null,
                    contentScale = ContentScale.Crop,
                    modifier = Modifier
                        .size(22.dp)
                        .clip(RoundedCornerShape(6.dp))
                        .border(
                            width = 0.5.dp,
                            color = colors.textPrimary.copy(alpha = 0.09f),
                            shape = RoundedCornerShape(6.dp)
                        )
                )
            }
            Spacer(modifier = Modifier.width(2.dp))
            Text(
                text = "内置 4 色".loc,
                color = colors.textSecondary,
                fontSize = 12.sp,
                maxLines = 1
            )
        }
    }
}

@Composable
internal fun EditorLanguagePickerRow(
    selectedCode: String,
    enabled: Boolean,
    colors: AppColors,
    onSelect: (String) -> Unit
) {
    var expanded by remember { mutableStateOf(false) }
    val normalized = ExternalPushValidator.normalizeChannelLang(selectedCode)
    val currentOption = ExternalPushValidator.supportedLanguages.firstOrNull { it.code == normalized }
        ?: ExternalPushValidator.supportedLanguages.first()
    val currentDisplay = if (currentOption.isGatewayDefault) currentOption.label.loc else currentOption.label

    Box {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clickable(enabled = enabled) { expanded = true }
                .padding(horizontal = 14.dp, vertical = 12.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Text(
                text = "通知语言".loc,
                color = colors.textPrimary,
                fontSize = 14.sp,
                fontWeight = FontWeight.Medium,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier
                    .weight(1f, fill = false)
                    .padding(end = 8.dp)
            )
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                Text(
                    text = currentDisplay,
                    color = colors.textSecondary,
                    fontSize = 14.sp,
                    maxLines = 1,
                    softWrap = false,
                    overflow = TextOverflow.Ellipsis
                )
                Icon(
                    imageVector = Icons.Default.UnfoldMore,
                    contentDescription = null,
                    tint = colors.textMuted,
                    modifier = Modifier.size(16.dp)
                )
            }
        }
        DropdownMenu(
            expanded = expanded,
            onDismissRequest = { expanded = false },
            containerColor = colors.surface
        ) {
            ExternalPushValidator.supportedLanguages.forEach { opt ->
                val isSelected = opt.code == normalized
                DropdownMenuItem(
                    text = {
                        Text(
                            text = if (opt.isGatewayDefault) opt.label.loc else opt.label,
                            color = if (isSelected) colors.accentIndigo else colors.textPrimary,
                            fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Normal,
                            fontSize = 14.sp
                        )
                    },
                    trailingIcon = if (isSelected) {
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
                        expanded = false
                        onSelect(opt.code)
                    }
                )
            }
        }
    }
}

@Composable
internal fun EditorClickModePickerRow(
    selected: ExternalPushClickMode,
    enabled: Boolean,
    colors: AppColors,
    onSelect: (ExternalPushClickMode) -> Unit
) {
    var expanded by remember { mutableStateOf(false) }

    Box {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clickable(enabled = enabled) { expanded = true }
                .padding(horizontal = 14.dp, vertical = 12.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Text(
                text = "点击跳转".loc,
                color = colors.textPrimary,
                fontSize = 14.sp,
                fontWeight = FontWeight.Medium,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier
                    .weight(1f, fill = false)
                    .padding(end = 8.dp)
            )
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                Text(
                    text = selected.labelKey.loc,
                    color = colors.textSecondary,
                    fontSize = 14.sp,
                    maxLines = 1,
                    softWrap = false,
                    overflow = TextOverflow.Ellipsis
                )
                Icon(
                    imageVector = Icons.Default.UnfoldMore,
                    contentDescription = null,
                    tint = colors.textMuted,
                    modifier = Modifier.size(16.dp)
                )
            }
        }
        DropdownMenu(
            expanded = expanded,
            onDismissRequest = { expanded = false },
            containerColor = colors.surface
        ) {
            ExternalPushClickMode.entries.forEach { mode ->
                val isSelected = mode == selected
                DropdownMenuItem(
                    text = {
                        Text(
                            text = mode.labelKey.loc,
                            color = if (isSelected) colors.accentIndigo else colors.textPrimary,
                            fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Normal,
                            fontSize = 14.sp
                        )
                    },
                    trailingIcon = if (isSelected) {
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
                        expanded = false
                        onSelect(mode)
                    }
                )
            }
        }
    }
}
