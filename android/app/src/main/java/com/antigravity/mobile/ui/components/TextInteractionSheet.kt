package com.antigravity.mobile.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.OpenInNew
import androidx.compose.material.icons.rounded.ContentCopy
import androidx.compose.material.icons.rounded.TextFields
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.rememberHaptic
import java.util.Locale

/**
 * 聊天气泡与 Markdown 查看器共享的文本交互载体：
 * - 行内代码 / `==高亮==` 轻点复制反馈回调；
 * - 外部 `http(s)://` 链接轻点弹层模型、安全校验与原生底部操作菜单。
 */
@Immutable
data class PendingExternalLinkAction(val url: String, val label: String? = null)

@Immutable
data class TextInteractionCallbacks(
    val onInlineHighlightCopied: ((String) -> Unit)? = null,
    val onExternalLinkTapped: ((PendingExternalLinkAction) -> Unit)? = null
)

/** 跨气泡与全屏 Markdown 预览共享的文本交互回调；默认空回调保证隔离预览与测试可直接编译。 */
val LocalTextInteractionCallbacks = compositionLocalOf { TextInteractionCallbacks() }

private val INVALID_HOST_CHARS = setOf('[', ']', '<', '>', '"', '\'', '`', '{', '}', '|', '^', '\\')

private fun isUnsafeUrlControlChar(ch: Char): Boolean {
    if (ch.isWhitespace() || Character.isISOControl(ch)) return true
    val code = ch.code
    return code in 0x202A..0x202E || code in 0x2066..0x2069 || code == 0x200E || code == 0x200F || code == 0x061C
}

/**
 * 严格校验外部 Web URL：仅允许 `http://` 与 `https://` 且包含合法主机名与端口，
 * 拒绝 `javascript:`、`data:`、`intent:`、空白/控制/Bidi 欺骗字符及反斜杠主机混淆。
 */
fun isSafeExternalHttpUrl(url: String): Boolean {
    val trimmed = url.trim()
    if (trimmed.isEmpty()) return false
    if (trimmed.any(::isUnsafeUrlControlChar)) return false
    val schemeLen = when {
        trimmed.startsWith("https://", ignoreCase = true) -> 8
        trimmed.startsWith("http://", ignoreCase = true) -> 7
        else -> return false
    }
    if (trimmed.length <= schemeLen) return false
    val rest = trimmed.substring(schemeLen)
    val authorityEnd = rest.indexOfAny(charArrayOf('/', '?', '#')).let { if (it < 0) rest.length else it }
    val authority = rest.substring(0, authorityEnd)
    if (authority.isEmpty() || authority.contains('\\')) return false

    val hostPort = authority.substringAfterLast('@')
    if (hostPort.isEmpty()) return false

    if (hostPort.startsWith("[")) {
        val closeIdx = hostPort.indexOf(']')
        if (closeIdx <= 1) return false
        val ipv6Body = hostPort.substring(1, closeIdx)
        if (!ipv6Body.contains(':') || !ipv6Body.all {
                it in '0'..'9' || it in 'a'..'f' || it in 'A'..'F' || it == ':' || it == '.'
            }
        ) return false
        val afterClose = hostPort.substring(closeIdx + 1)
        if (afterClose.isNotEmpty()) {
            if (!afterClose.startsWith(":")) return false
            val port = afterClose.substring(1).takeIf { it.isNotEmpty() && it.all { ch -> ch in '0'..'9' } }?.toIntOrNull()
            if (port == null || port !in 1..65535) return false
        }
        return true
    }

    val colonIdx = hostPort.indexOf(':')
    if (colonIdx >= 0 && hostPort.indexOf(':', colonIdx + 1) >= 0) return false
    val host = if (colonIdx >= 0) hostPort.substring(0, colonIdx) else hostPort
    if (host.isEmpty() || host.startsWith(".") || host.endsWith(".") || host.contains("..")) return false
    if (host.any { it in INVALID_HOST_CHARS }) return false
    if (colonIdx >= 0) {
        val port = hostPort.substring(colonIdx + 1).takeIf { it.isNotEmpty() && it.all { ch -> ch in '0'..'9' } }?.toIntOrNull()
        if (port == null || port !in 1..65535) return false
    }
    return true
}

/** 提取防钓鱼展示主机名（去除 `@` 前 userinfo，剥离默认 80/443 端口，按 ROOT 区域小写化）。 */
fun extractDisplayHost(url: String): String {
    val trimmed = url.trim()
    if (!isSafeExternalHttpUrl(trimmed)) return trimmed.take(64)
    val isHttps = trimmed.startsWith("https://", ignoreCase = true)
    val rest = trimmed.substring(if (isHttps) 8 else 7)
    val authorityEnd = rest.indexOfAny(charArrayOf('/', '?', '#')).let { if (it < 0) rest.length else it }
    val lowerHostPort = rest.substring(0, authorityEnd).substringAfterLast('@').lowercase(Locale.ROOT)
    return lowerHostPort.removeSuffix(if (isHttps) ":443" else ":80")
}

/** 当链接显示文字非空且与目标 URL 实质不同时，才展示「复制文字」操作项。 */
fun shouldOfferCopyLabel(url: String, label: String?): Boolean {
    val cleanLabel = label?.trim().orEmpty()
    if (cleanLabel.isEmpty()) return false
    val cleanUrl = url.trim()
    if (cleanLabel.equals(cleanUrl, ignoreCase = true)) return false
    val normLabel = canonicalWebUrlString(cleanLabel).trimEnd('/')
    val normUrl = canonicalWebUrlString(cleanUrl).trimEnd('/')
    return !normLabel.equals(normUrl, ignoreCase = true)
}

/**
 * 外部 Web 链接操作弹层（Light / Dark / Nord 自适应，零洋红）：
 * 顶部呈现防钓鱼主机头、HTTPS 安全标识与完整等宽 URL 预览，下方提供打开/复制/取消动作。
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ExternalLinkActionSheet(
    action: PendingExternalLinkAction,
    onOpenLink: (PendingExternalLinkAction) -> Unit,
    onCopied: (String) -> Unit,
    onDismiss: () -> Unit,
    onPreviewLocalhost: ((PendingExternalLinkAction) -> Unit)? = null,
    onTakeoverInHostBrowser: ((PendingExternalLinkAction) -> Unit)? = null,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val clipboard = LocalClipboardManager.current
    val haptic = rememberHaptic()
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)

    val canonicalUrl = remember(action.url) { canonicalWebUrlString(action.url.trim()) }
    val displayHost = remember(canonicalUrl) { extractDisplayHost(canonicalUrl) }
    val isHttps = remember(canonicalUrl) { canonicalUrl.startsWith("https://", ignoreCase = true) }
    val isLocalhostDev = remember(canonicalUrl) { DevPreviewUrlHelper.isLocalhostDevUrl(canonicalUrl) }
    val cleanLabel = remember(action.label) { action.label?.trim().orEmpty() }
    val offerCopyLabel = remember(canonicalUrl, cleanLabel) { shouldOfferCopyLabel(canonicalUrl, cleanLabel) }

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = sheetState,
        sheetMaxWidth = Dp.Unspecified,
        containerColor = Color.Transparent,
        shape = RectangleShape,
        tonalElevation = 0.dp,
        dragHandle = null,
        contentWindowInsets = { WindowInsets(0, 0, 0, 0) },
        modifier = modifier.fillMaxWidth()
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(topStart = 16.dp, topEnd = 16.dp))
                .background(colors.background)
                .navigationBarsPadding()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 16.dp)
                .padding(bottom = 16.dp)
        ) {
            SheetGrabHandle(colors.textMuted.copy(alpha = 0.35f))
            Spacer(modifier = Modifier.height(4.dp))

            // 防钓鱼主机头 + HTTPS 标识
            Row(
                modifier = Modifier.fillMaxWidth().padding(horizontal = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Text(
                    text = displayHost,
                    color = colors.textPrimary,
                    fontSize = 15.5.sp,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false)
                )
                if (isLocalhostDev) {
                    Box(
                        modifier = Modifier
                            .clip(RoundedCornerShape(6.dp))
                            .background(colors.accentIndigo.copy(alpha = 0.14f))
                            .padding(horizontal = 6.dp, vertical = 2.dp)
                    ) {
                        Text(
                            text = "DEV PREVIEW",
                            color = colors.accentIndigo,
                            fontSize = 10.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            softWrap = false
                        )
                    }
                } else if (isHttps) {
                    Box(
                        modifier = Modifier
                            .clip(RoundedCornerShape(6.dp))
                            .background(colors.accentGreen.copy(alpha = 0.14f))
                            .padding(horizontal = 6.dp, vertical = 2.dp)
                    ) {
                        Text(
                            text = "HTTPS",
                            color = colors.accentGreen,
                            fontSize = 10.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            softWrap = false
                        )
                    }
                }
            }

            Spacer(modifier = Modifier.height(8.dp))

            // 完整等宽 URL 预览（防钓鱼）
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(10.dp))
                    .background(colors.surfaceVariant.copy(alpha = if (colors.isDark) 0.72f else 0.6f))
                    .border(0.5.dp, colors.border, RoundedCornerShape(10.dp))
                    .padding(horizontal = 12.dp, vertical = 9.dp)
            ) {
                Text(
                    text = canonicalUrl,
                    color = colors.textSecondary,
                    fontSize = 12.sp,
                    lineHeight = 16.5.sp,
                    fontFamily = FontFamily.Monospace,
                    maxLines = 4,
                    overflow = TextOverflow.Ellipsis
                )
            }

            Spacer(modifier = Modifier.height(14.dp))

            // 分组操作卡（12dp 圆角 + 0.5dp 描边）
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                if (isLocalhostDev && onPreviewLocalhost != null) {
                    ExternalLinkActionRow(
                        icon = Icons.AutoMirrored.Rounded.OpenInNew,
                        iconTint = colors.accentIndigo,
                        iconBg = colors.accentIndigo.copy(alpha = 0.14f),
                        title = "实时预览电脑端页面".loc,
                        titleColor = colors.accentIndigo,
                        titleWeight = FontWeight.SemiBold,
                        onClick = {
                            haptic.light()
                            onDismiss()
                            onPreviewLocalhost(action.copy(url = canonicalUrl))
                        }
                    )
                    if (onTakeoverInHostBrowser != null) {
                        HorizontalDivider(thickness = 0.5.dp, color = colors.separator.copy(alpha = 0.55f), modifier = Modifier.padding(start = 52.dp))
                        ExternalLinkActionRow(
                            icon = Icons.AutoMirrored.Rounded.OpenInNew,
                            iconTint = Color(0xFF14B8A6),
                            iconBg = Color(0xFF14B8A6).copy(alpha = 0.14f),
                            title = "在宿主机浏览器中接管查看".loc,
                            titleColor = colors.textPrimary,
                            titleWeight = FontWeight.Medium,
                            onClick = {
                                haptic.light()
                                onDismiss()
                                onTakeoverInHostBrowser(action.copy(url = canonicalUrl))
                            }
                        )
                    }
                } else {
                    ExternalLinkActionRow(
                        icon = Icons.AutoMirrored.Rounded.OpenInNew,
                        iconTint = colors.accentBlue,
                        iconBg = colors.accentBlue.copy(alpha = 0.12f),
                        title = "打开链接".loc,
                        titleColor = colors.accentBlue,
                        titleWeight = FontWeight.SemiBold,
                        onClick = {
                            haptic.light()
                            onDismiss()
                            onOpenLink(action.copy(url = canonicalUrl))
                        }
                    )
                }
                HorizontalDivider(thickness = 0.5.dp, color = colors.separator.copy(alpha = 0.55f), modifier = Modifier.padding(start = 52.dp))
                ExternalLinkActionRow(
                    icon = Icons.Rounded.ContentCopy,
                    iconTint = colors.accentIndigo,
                    iconBg = colors.accentIndigo.copy(alpha = 0.12f),
                    title = "复制链接".loc,
                    titleColor = colors.textPrimary,
                    titleWeight = FontWeight.Medium,
                    onClick = {
                        clipboard.setText(AnnotatedString(canonicalUrl))
                        haptic.light()
                        onDismiss()
                        onCopied("已复制链接".loc)
                    }
                )
                if (offerCopyLabel) {
                    HorizontalDivider(thickness = 0.5.dp, color = colors.separator.copy(alpha = 0.55f), modifier = Modifier.padding(start = 52.dp))
                    ExternalLinkActionRow(
                        icon = Icons.Rounded.TextFields,
                        iconTint = colors.textSecondary,
                        iconBg = colors.surfaceVariant,
                        title = "复制文字".loc,
                        subtitle = cleanLabel,
                        titleColor = colors.textPrimary,
                        titleWeight = FontWeight.Medium,
                        onClick = {
                            clipboard.setText(AnnotatedString(cleanLabel))
                            haptic.light()
                            onDismiss()
                            onCopied("已复制文字".loc)
                        }
                    )
                }
            }

            Spacer(modifier = Modifier.height(10.dp))

            // 独立取消卡
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                    .clickable { haptic.light(); onDismiss() }
                    .padding(vertical = 13.dp),
                contentAlignment = Alignment.Center
            ) {
                Text(
                    text = "取消".loc,
                    color = colors.textPrimary,
                    fontSize = 15.sp,
                    fontWeight = FontWeight.SemiBold,
                    textAlign = TextAlign.Center
                )
            }
        }
    }
}

@Composable
private fun ExternalLinkActionRow(
    icon: ImageVector,
    iconTint: Color,
    iconBg: Color,
    title: String,
    titleColor: Color,
    titleWeight: FontWeight,
    subtitle: String? = null,
    onClick: () -> Unit
) {
    val colors = AntigravityTheme.colors
    Row(
        modifier = Modifier.fillMaxWidth().clickable(onClick = onClick).padding(horizontal = 14.dp, vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp)
    ) {
        Box(
            modifier = Modifier.size(28.dp).clip(RoundedCornerShape(8.dp)).background(iconBg),
            contentAlignment = Alignment.Center
        ) {
            Icon(imageVector = icon, contentDescription = null, tint = iconTint, modifier = Modifier.size(16.dp))
        }
        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(1.dp)) {
            Text(text = title, color = titleColor, fontSize = 15.sp, fontWeight = titleWeight, maxLines = 1, overflow = TextOverflow.Ellipsis)
            if (!subtitle.isNullOrBlank()) {
                Text(text = subtitle, color = colors.textMuted, fontSize = 12.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        }
    }
}
