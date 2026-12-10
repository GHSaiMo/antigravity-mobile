package com.antigravity.mobile.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.OpenInNew
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Switch
import androidx.compose.material3.SwitchDefaults
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.ExternalPushBadge
import com.antigravity.mobile.data.model.ExternalPushBadgeTone
import com.antigravity.mobile.data.model.ExternalPushChannel
import com.antigravity.mobile.data.model.ExternalPushChannelType
import com.antigravity.mobile.data.model.ExternalPushValidator
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.DemoGateway
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.AppColors
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.rememberHaptic
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

private enum class PushRowTestState {
    IDLE,
    LOADING,
    DELIVERED,
    FAILED
}

private const val ROW_TEST_FEEDBACK_DURATION_MS = 3500L

/** 外部推送渠道服务商专属头像配色（严守 Apple HIG 语义色板，零洋红/亮紫红）。 */
internal fun ExternalPushChannelType.avatarColor(colors: AppColors): Color = when (this) {
    ExternalPushChannelType.BARK -> colors.accentRed
    ExternalPushChannelType.FEISHU -> colors.accentBlue
    ExternalPushChannelType.DINGTALK -> Color(0xFF0284C7)
    ExternalPushChannelType.TELEGRAM -> Color(0xFF0088CC)
    ExternalPushChannelType.DISCORD -> Color(0xFF5865F2)
    ExternalPushChannelType.SLACK -> Color(0xFF2EB67D)
    ExternalPushChannelType.WEBHOOK -> Color(0xFF475569)
}

internal fun ExternalPushChannelType.localizedBadgeText(lang: L10n.AppLang = L10n.currentLang): String = when (this) {
    ExternalPushChannelType.FEISHU -> when (lang) {
        L10n.AppLang.ZH -> "飞"
        L10n.AppLang.ZH_HANT -> "飛"
        else -> "FS"
    }
    ExternalPushChannelType.DINGTALK -> when (lang) {
        L10n.AppLang.ZH -> "钉"
        L10n.AppLang.ZH_HANT -> "釘"
        else -> "DT"
    }
    else -> badgeText
}

internal fun ExternalPushChannelType.localizedLabel(): String =
    if (isBrandLiteral) labelKey else labelKey.loc

internal fun ExternalPushChannelType.localizedSegmentLabel(): String = when (this) {
    ExternalPushChannelType.FEISHU -> when (L10n.currentLang) {
        L10n.AppLang.ZH -> "飞书"
        L10n.AppLang.ZH_HANT -> "飛書"
        else -> "Feishu"
    }
    else -> if (isBrandLiteral || segmentLabelKey == "Webhook") segmentLabelKey else segmentLabelKey.loc
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun ExternalPushChannelsSubpageContent(
    channels: List<ExternalPushChannel>,
    isLoading: Boolean,
    isSupported: Boolean,
    isPaired: Boolean,
    syncError: String?,
    statusBanner: String?,
    togglingIds: Set<String>,
    alertPrefs: ApiClient.AlertPreferencesPayload,
    alertPrefsError: String?,
    onRefresh: () -> Unit,
    onAddChannel: () -> Unit,
    onEditChannel: (ExternalPushChannel) -> Unit,
    onToggleChannel: (ExternalPushChannel, Boolean) -> Unit,
    onTestChannel: suspend (ExternalPushChannel) -> Result<Unit>,
    onToggleAlertPref: (String, Boolean) -> Unit
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val scope = rememberCoroutineScope()
    val isDemo = DemoGateway.isEnabled
    val showAppAutoMuteSection = isSupported && (isDemo || alertPrefs.supportsMuteAppPushWhenExternalActive)

    val rowTestStates = remember { mutableStateMapOf<String, PushRowTestState>() }
    val rowResetJobs = remember { mutableMapOf<String, Job>() }

    DisposableEffect(Unit) {
        onDispose {
            rowResetJobs.values.forEach { it.cancel() }
            rowResetJobs.clear()
        }
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 16.dp, vertical = 14.dp)
            .navigationBarsPadding(),
        verticalArrangement = Arrangement.spacedBy(16.dp)
    ) {
        when {
            !isPaired && !isDemo -> {
                UnpairedPushChannelsCard(colors = colors)
            }

            !isSupported -> {
                UnsupportedGatewayCard(
                    colors = colors,
                    isLoading = isLoading,
                    onRetry = {
                        haptic.light()
                        onRefresh()
                    }
                )
            }

            isLoading && channels.isEmpty() -> {
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(12.dp))
                        .background(colors.surface)
                        .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                        .padding(vertical = 36.dp),
                    contentAlignment = Alignment.Center
                ) {
                    CircularProgressIndicator(
                        color = colors.accentIndigo,
                        strokeWidth = 2.dp,
                        modifier = Modifier.size(24.dp)
                    )
                }
            }

            channels.isEmpty() -> {
                EmptyPushChannelsCard(
                    colors = colors,
                    onAdd = {
                        haptic.light()
                        onAddChannel()
                    }
                )
            }

            else -> {
                val enabledCount = channels.count { it.enabled }
                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 4.dp),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Text(
                            text = L10n.uppercaseUi("已配置渠道".loc),
                            color = colors.textSecondary,
                            fontSize = 12.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier
                                .weight(1f)
                                .padding(end = 8.dp)
                        )
                        Text(
                            text = "已启用 %1\$d / %2\$d".loc(enabledCount, channels.size),
                            color = colors.accentIndigo,
                            fontSize = 11.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            softWrap = false,
                            modifier = Modifier
                                .clip(RoundedCornerShape(999.dp))
                                .background(colors.accentIndigo.copy(alpha = if (colors.isDark) 0.22f else 0.12f))
                                .padding(horizontal = 8.dp, vertical = 2.dp)
                        )
                    }

                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(12.dp))
                            .background(colors.surface)
                            .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                    ) {
                        channels.forEachIndexed { idx, channel ->
                            val rowState = rowTestStates[channel.id] ?: PushRowTestState.IDLE
                            ExternalPushChannelRow(
                                channel = channel,
                                testState = rowState,
                                isToggleBusy = channel.id in togglingIds,
                                colors = colors,
                                onEdit = {
                                    haptic.light()
                                    onEditChannel(channel)
                                },
                                onTest = {
                                    if (rowState != PushRowTestState.LOADING) {
                                        haptic.light()
                                        rowResetJobs.remove(channel.id)?.cancel()
                                        rowTestStates[channel.id] = PushRowTestState.LOADING
                                        scope.launch {
                                            val res = onTestChannel(channel)
                                            rowTestStates[channel.id] = if (res.isSuccess) {
                                                PushRowTestState.DELIVERED
                                            } else {
                                                PushRowTestState.FAILED
                                            }
                                            rowResetJobs[channel.id] = launch {
                                                delay(ROW_TEST_FEEDBACK_DURATION_MS)
                                                rowTestStates[channel.id] = PushRowTestState.IDLE
                                                rowResetJobs.remove(channel.id)
                                            }
                                        }
                                    }
                                },
                                onToggle = { nextEnabled ->
                                    haptic.light()
                                    onToggleChannel(channel, nextEnabled)
                                }
                            )
                            if (idx < channels.lastIndex) {
                                HorizontalDivider(
                                    color = colors.separator.copy(alpha = 0.35f),
                                    thickness = 0.5.dp,
                                    modifier = Modifier.padding(start = 62.dp)
                                )
                            }
                        }
                    }

                    Text(
                        text = "点击卡片进入编辑页；支持右滑手势与系统预测性返回。".loc,
                        color = colors.textMuted,
                        fontSize = 12.sp,
                        lineHeight = 16.sp,
                        modifier = Modifier.padding(horizontal = 4.dp, vertical = 2.dp)
                    )
                }

                // 独立添加按钮卡片
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(12.dp))
                        .background(colors.surface)
                        .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                        .clickable {
                            haptic.light()
                            onAddChannel()
                        }
                        .padding(horizontal = 16.dp, vertical = 14.dp),
                    horizontalArrangement = Arrangement.Center,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Icon(
                        imageVector = Icons.Default.Add,
                        contentDescription = null,
                        tint = colors.accentBlue,
                        modifier = Modifier.size(18.dp)
                    )
                    Spacer(modifier = Modifier.width(4.dp))
                    Text(
                        text = "添加外部推送渠道".loc,
                        color = colors.accentBlue,
                        fontSize = 15.sp,
                        fontWeight = FontWeight.Medium
                    )
                }
            }
        }

        // App 通知自动静音开关（仅在网关支持 mute_app_push_when_external_active 或 Demo 模式下展示）
        if (showAppAutoMuteSection && (isPaired || isDemo)) {
            SettingsSection(title = "App 通知去重".loc) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(12.dp))
                        .background(colors.surface)
                        .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                        .padding(horizontal = 16.dp, vertical = 12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp)
                ) {
                    Column(
                        modifier = Modifier.weight(1f),
                        verticalArrangement = Arrangement.spacedBy(3.dp)
                    ) {
                        Text(
                            text = "外部渠道启用时关闭 App 通知".loc,
                            color = colors.textPrimary,
                            fontSize = 15.sp,
                            fontWeight = FontWeight.Medium
                        )
                        Text(
                            text = "有匹配当前事件的已启用外部渠道时暂停 APNs / FCM 推送，避免重复提醒；外部渠道关闭或未订阅该事件时自动恢复".loc,
                            color = colors.textSecondary,
                            fontSize = 12.sp,
                            lineHeight = 16.sp
                        )
                    }
                    Switch(
                        checked = alertPrefs.muteAppPushWhenExternalActive,
                        onCheckedChange = { checked ->
                            haptic.light()
                            onToggleAlertPref("mute_app_push_when_external_active", checked)
                        },
                        colors = SwitchDefaults.colors(
                            checkedThumbColor = Color.White,
                            checkedTrackColor = colors.accentIndigo
                        )
                    )
                }
            }
        }

        // 0600 安全策略与 Hub 聚合说明页脚
        Text(
            text = "凭据以 0600 权限保存在本机网关，界面仅展示脱敏摘要；Hub 模式下由 Hub 统一聚合各节点事件并分发。".loc,
            color = colors.textMuted,
            fontSize = 12.sp,
            lineHeight = 16.sp,
            modifier = Modifier.padding(horizontal = 4.dp)
        )

        val effectiveError = syncError?.takeIf { it.isNotBlank() }
            ?: alertPrefsError?.takeIf { it.isNotBlank() }
        if (effectiveError != null) {
            PushFeedbackBanner(
                text = effectiveError,
                isError = true,
                colors = colors
            )
        } else if (!statusBanner.isNullOrBlank()) {
            PushFeedbackBanner(
                text = statusBanner,
                isError = false,
                colors = colors
            )
        }

        Spacer(modifier = Modifier.height(8.dp))
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ExternalPushChannelRow(
    channel: ExternalPushChannel,
    testState: PushRowTestState,
    isToggleBusy: Boolean,
    colors: AppColors,
    onEdit: () -> Unit,
    onTest: () -> Unit,
    onToggle: (Boolean) -> Unit
) {
    val provider = channel.channelType
    val badges = remember(channel) { ExternalPushValidator.badgesFor(channel) }
    val summary = remember(channel, L10n.currentLang) {
        ExternalPushValidator.formatSummary(channel) { it.loc }
    }

    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clickable(onClick = onEdit)
            .padding(horizontal = 14.dp, vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        Box(
            modifier = Modifier
                .size(36.dp)
                .clip(RoundedCornerShape(10.dp))
                .background(provider.avatarColor(colors)),
            contentAlignment = Alignment.Center
        ) {
            val localizedBadge = provider.localizedBadgeText()
            Text(
                text = localizedBadge,
                color = Color.White,
                fontSize = if (localizedBadge.length > 1) 12.5.sp else 15.sp,
                fontWeight = FontWeight.Bold,
                maxLines = 1
            )
        }

        Column(
            modifier = Modifier.weight(1f),
            verticalArrangement = Arrangement.spacedBy(4.dp)
        ) {
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(5.dp),
                verticalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                Text(
                    text = channel.name.ifBlank { provider.localizedLabel() },
                    color = colors.textPrimary,
                    fontSize = 14.5.sp,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.align(Alignment.CenterVertically)
                )
                badges.forEach { badge ->
                    PushChannelBadgePill(
                        badge = badge,
                        colors = colors,
                        modifier = Modifier.align(Alignment.CenterVertically)
                    )
                }
            }
            if (summary.isNotBlank()) {
                Text(
                    text = summary,
                    color = colors.textSecondary,
                    fontSize = 12.sp,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }
        }

        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            PushInlineTestButton(
                state = testState,
                colors = colors,
                onClick = onTest
            )
            Switch(
                checked = channel.enabled,
                onCheckedChange = if (isToggleBusy) null else onToggle,
                enabled = !isToggleBusy,
                colors = SwitchDefaults.colors(
                    checkedThumbColor = Color.White,
                    checkedTrackColor = colors.accentIndigo,
                    disabledCheckedThumbColor = Color.White.copy(alpha = 0.9f),
                    disabledCheckedTrackColor = colors.accentIndigo.copy(alpha = if (colors.isDark) 0.48f else 0.42f),
                    disabledUncheckedThumbColor = colors.textMuted.copy(alpha = 0.7f),
                    disabledUncheckedTrackColor = colors.surfaceVariant.copy(alpha = 0.65f),
                    disabledUncheckedBorderColor = colors.border.copy(alpha = 0.65f)
                )
            )
        }
    }
}

@Composable
private fun PushChannelBadgePill(
    badge: ExternalPushBadge,
    colors: AppColors,
    modifier: Modifier = Modifier
) {
    val (bg, fg) = when (badge.tone) {
        ExternalPushBadgeTone.ENV ->
            colors.accentOrange.copy(alpha = if (colors.isDark) 0.20f else 0.14f) to colors.accentOrange
        ExternalPushBadgeTone.E2EE ->
            colors.accentGreen.copy(alpha = if (colors.isDark) 0.20f else 0.14f) to colors.accentGreen
        ExternalPushBadgeTone.RECALL ->
            colors.accentBlue.copy(alpha = if (colors.isDark) 0.20f else 0.12f) to colors.accentBlue
        ExternalPushBadgeTone.SIGNED,
        ExternalPushBadgeTone.WEB ->
            colors.textPrimary.copy(alpha = if (colors.isDark) 0.10f else 0.07f) to colors.textSecondary
    }
    Text(
        text = if (badge.skipI18n) badge.labelKey else badge.labelKey.loc,
        color = fg,
        fontSize = 10.5.sp,
        fontWeight = FontWeight.SemiBold,
        maxLines = 1,
        softWrap = false,
        modifier = modifier
            .clip(RoundedCornerShape(5.dp))
            .background(bg)
            .padding(horizontal = 5.dp, vertical = 1.5.dp)
    )
}

@Composable
private fun PushInlineTestButton(
    state: PushRowTestState,
    colors: AppColors,
    onClick: () -> Unit
) {
    val (bg, fg, label) = when (state) {
        PushRowTestState.IDLE -> Triple(
            colors.surfaceVariant,
            colors.textPrimary,
            "测试".loc
        )
        PushRowTestState.LOADING -> Triple(
            colors.surfaceVariant,
            colors.textSecondary,
            ""
        )
        PushRowTestState.DELIVERED -> Triple(
            colors.accentGreen.copy(alpha = if (colors.isDark) 0.22f else 0.15f),
            colors.accentGreen,
            "✓ ${"已送达".loc}"
        )
        PushRowTestState.FAILED -> Triple(
            colors.accentRed.copy(alpha = if (colors.isDark) 0.22f else 0.15f),
            colors.accentRed,
            "发送失败".loc
        )
    }

    Box(
        modifier = Modifier
            .clip(RoundedCornerShape(8.dp))
            .background(bg)
            .clickable(enabled = state != PushRowTestState.LOADING, onClick = onClick)
            .padding(horizontal = 10.dp, vertical = 6.dp),
        contentAlignment = Alignment.Center
    ) {
        if (state == PushRowTestState.LOADING) {
            CircularProgressIndicator(
                color = colors.accentIndigo,
                strokeWidth = 1.6.dp,
                modifier = Modifier.size(13.dp)
            )
        } else {
            Text(
                text = label,
                color = fg,
                fontSize = 12.sp,
                fontWeight = FontWeight.SemiBold,
                maxLines = 1,
                softWrap = false
            )
        }
    }
}

@Composable
private fun EmptyPushChannelsCard(
    colors: AppColors,
    onAdd: () -> Unit
) {
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(12.dp))
            .background(colors.surface)
            .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            .padding(horizontal = 20.dp, vertical = 28.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        Box(
            modifier = Modifier
                .size(44.dp)
                .clip(RoundedCornerShape(12.dp))
                .background(colors.accentIndigo.copy(alpha = if (colors.isDark) 0.22f else 0.12f)),
            contentAlignment = Alignment.Center
        ) {
            Icon(
                imageVector = Icons.AutoMirrored.Filled.OpenInNew,
                contentDescription = null,
                tint = colors.accentIndigo,
                modifier = Modifier.size(22.dp)
            )
        }
        Text(
            text = "暂未配置外部推送渠道".loc,
            color = colors.textPrimary,
            fontSize = 15.5.sp,
            fontWeight = FontWeight.SemiBold,
            textAlign = TextAlign.Center
        )
        Text(
            text = if (L10n.currentLang == L10n.AppLang.ZH) {
                "支持 Bark、飞书、钉钉与通用 Webhook，配置以 0600 权限保存于本机网关"
            } else {
                "支持 Telegram、Discord、Slack 与通用 Webhook，配置以 0600 权限保存于本机网关".loc
            },
            color = colors.textSecondary,
            fontSize = 12.5.sp,
            lineHeight = 18.sp,
            textAlign = TextAlign.Center
        )
        Spacer(modifier = Modifier.height(2.dp))
        Row(
            modifier = Modifier
                .clip(RoundedCornerShape(9.dp))
                .clickable(onClick = onAdd)
                .padding(horizontal = 12.dp, vertical = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(4.dp)
        ) {
            Icon(
                imageVector = Icons.Default.Add,
                contentDescription = null,
                tint = colors.accentBlue,
                modifier = Modifier.size(16.dp)
            )
            Text(
                text = "添加第一个渠道".loc,
                color = colors.accentBlue,
                fontSize = 14.5.sp,
                fontWeight = FontWeight.SemiBold
            )
        }
    }
}

@Composable
private fun UnsupportedGatewayCard(
    colors: AppColors,
    isLoading: Boolean,
    onRetry: () -> Unit
) {
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(12.dp))
            .background(colors.accentOrange.copy(alpha = if (colors.isDark) 0.12f else 0.08f))
            .border(0.8.dp, colors.accentOrange.copy(alpha = 0.38f), RoundedCornerShape(12.dp))
            .padding(14.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            Text(
                text = "需升级网关".loc,
                color = colors.accentOrange,
                fontSize = 11.5.sp,
                fontWeight = FontWeight.SemiBold,
                modifier = Modifier
                    .clip(RoundedCornerShape(6.dp))
                    .background(colors.accentOrange.copy(alpha = if (colors.isDark) 0.22f else 0.16f))
                    .padding(horizontal = 7.dp, vertical = 2.dp)
            )
            Icon(
                imageVector = Icons.Default.Warning,
                contentDescription = null,
                tint = colors.accentOrange,
                modifier = Modifier.size(15.dp)
            )
        }
        Text(
            text = "当前连接的 mgy 网关暂不支持外部推送渠道接口，请将宿主机网关升级至最新版本后重试。".loc,
            color = colors.textPrimary,
            fontSize = 13.sp,
            lineHeight = 19.sp
        )
        Row(
            modifier = Modifier
                .clip(RoundedCornerShape(8.dp))
                .background(colors.surface)
                .border(0.5.dp, colors.border, RoundedCornerShape(8.dp))
                .clickable(enabled = !isLoading, onClick = onRetry)
                .padding(horizontal = 12.dp, vertical = 7.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(5.dp)
        ) {
            Icon(
                imageVector = Icons.Default.Refresh,
                contentDescription = null,
                tint = colors.accentBlue,
                modifier = Modifier.size(15.dp)
            )
            Text(
                text = "重试".loc,
                color = colors.accentBlue,
                fontSize = 13.sp,
                fontWeight = FontWeight.Medium
            )
        }
    }
}

@Composable
private fun UnpairedPushChannelsCard(colors: AppColors) {
    Box(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(12.dp))
            .background(colors.surface)
            .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            .padding(16.dp)
    ) {
        Text(
            text = "请先完成主机配对后管理外部推送渠道。".loc,
            color = colors.textSecondary,
            fontSize = 13.5.sp,
            lineHeight = 19.sp
        )
    }
}
