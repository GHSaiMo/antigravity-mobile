package com.antigravity.mobile.ui.components

import android.content.Intent
import android.net.Uri
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ExitToApp
import androidx.compose.material.icons.automirrored.filled.NavigateNext
import androidx.compose.material.icons.filled.AutoAwesome
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Computer
import androidx.compose.material.icons.filled.ContentCopy
import androidx.compose.material.icons.filled.Link
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material.icons.filled.PlayCircle
import androidx.compose.material.icons.filled.QrCodeScanner
import androidx.compose.material.icons.filled.Share
import androidx.compose.material.icons.filled.Smartphone
import androidx.compose.material.icons.filled.Terminal
import androidx.compose.material.icons.filled.VerifiedUser
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.R
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.rememberHaptic
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

private val OnboardingBrandDark = Color(0xFF4F56DB)
private val OnboardingBrandLight = Color(0xFF4A4FD9)
private val OnboardingAccentTextDark = Color(0xFF8A94FA)
private val OnboardingTeal = Color(0xFF14B8A6)

private fun resolveAgentInstallPrompt(): String =
    "请读取 https://multigravity.app/install.md 并在这台电脑上安装和配置 Multigravity (mgy) 为后台常驻服务，然后生成配对二维码或链接让我连接手机。".loc

private fun resolveScriptBaseUrl(): String {
    val useChinaMirror = java.util.Locale.getDefault().country.equals("CN", ignoreCase = true)
    return if (useChinaMirror) {
        "https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts"
    } else {
        "https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts"
    }
}

private fun sharePlainTextToComputer(context: android.content.Context, text: String) {
    val sendIntent = Intent(Intent.ACTION_SEND).apply {
        type = "text/plain"
        putExtra(Intent.EXTRA_TEXT, text)
    }
    val chooser = Intent.createChooser(sendIntent, "发送到电脑".loc)
    runCatching { context.startActivity(chooser) }
}

enum class OnboardingPresentationMode {
    FirstLaunch,
    AddHost
}

/**
 * 1:1 Kotlin port of iOS OnboardingGuideView.swift (Option A+).
 * Single-screen onboarding exposing the AI one-click desktop setup card above the fold,
 * with progressive disclosure for manual terminal CLI commands and instant offline Demo access.
 */
@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)
@Composable
fun OnboardingGuideView(
    onScanTapped: () -> Unit,
    onManualInputTapped: () -> Unit,
    onDemoTapped: (() -> Unit)? = null,
    onEasterEggTap: (() -> Unit)? = null,
    mode: OnboardingPresentationMode = OnboardingPresentationMode.FirstLaunch,
    onDismiss: (() -> Unit)? = null,
    modifier: Modifier = Modifier
) {
    val isAddHost = mode == OnboardingPresentationMode.AddHost
    val context = LocalContext.current
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val clipboardManager = LocalClipboardManager.current
    val coroutineScope = rememberCoroutineScope()

    val isDark = colors.isDark
    val primaryBrandColor = if (isDark) OnboardingBrandDark else OnboardingBrandLight
    val accentTextColor = if (isDark) OnboardingAccentTextDark else OnboardingBrandLight
    val cardSurfaceColor = if (isDark) colors.surface else colors.surface.copy(alpha = 0.92f)
    val cardBorderColor = colors.textPrimary.copy(alpha = if (isDark) 0.10f else 0.08f)

    val agentInstallPrompt = resolveAgentInstallPrompt()
    var isAgentCopied by remember { mutableStateOf(false) }
    var showManualSheet by remember { mutableStateOf(false) }

    val copyAgentPrompt: () -> Unit = {
        clipboardManager.setText(AnnotatedString(agentInstallPrompt))
        haptic.success()
        isAgentCopied = true
        coroutineScope.launch {
            delay(2000L)
            isAgentCopied = false
        }
    }

    Box(
        modifier = modifier
            .fillMaxSize()
            .background(colors.background)
    ) {
        // Restrained Indigo + Cyan ambient backdrop (strictly zero magenta)
        Box(
            modifier = Modifier
                .fillMaxSize()
                .background(
                    Brush.radialGradient(
                        colors = listOf(
                            OnboardingBrandDark.copy(alpha = if (isDark) 0.16f else 0.065f),
                            Color(0xFF06B6D4).copy(alpha = if (isDark) 0.055f else 0.02f),
                            Color.Transparent
                        ),
                        center = Offset(540f, 220f),
                        radius = 960f
                    )
                )
        )

        BoxWithConstraints(
            modifier = Modifier
                .fillMaxSize()
                .then(if (isAddHost) Modifier else Modifier.statusBarsPadding())
                .navigationBarsPadding()
        ) {
            val minHeight = maxHeight
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .verticalScroll(rememberScrollState())
                    .heightIn(min = minHeight)
                    .padding(
                        start = 20.dp,
                        end = 20.dp,
                        top = if (isAddHost) 36.dp else 16.dp,
                        bottom = 32.dp
                    ),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(22.dp, Alignment.CenterVertically)
            ) {
                Column(
                    modifier = Modifier
                        .widthIn(max = 460.dp)
                        .fillMaxWidth(),
                    horizontalAlignment = Alignment.CenterHorizontally
                ) {

                    // MARK: 1. Brand Hero + 0.5s Mental Model
                    Box(
                        modifier = Modifier
                            .size(62.dp)
                            .shadow(
                                elevation = if (isDark) 12.dp else 8.dp,
                                shape = RoundedCornerShape(18.dp),
                                ambientColor = if (isDark) OnboardingBrandDark.copy(alpha = 0.35f) else Color.Black.copy(alpha = 0.14f),
                                spotColor = if (isDark) OnboardingBrandDark.copy(alpha = 0.35f) else Color.Black.copy(alpha = 0.14f)
                            )
                            .clip(RoundedCornerShape(18.dp))
                            .background(if (isDark) Color(0xFF1C1C1E) else Color.White)
                            .border(
                                width = 1.dp,
                                brush = Brush.linearGradient(
                                    colors = if (isDark) {
                                        listOf(Color.White.copy(alpha = 0.20f), Color.White.copy(alpha = 0.05f))
                                    } else {
                                        listOf(Color.Black.copy(alpha = 0.04f), Color.Black.copy(alpha = 0.09f))
                                    }
                                ),
                                shape = RoundedCornerShape(18.dp)
                            )
                            .clickable(
                                interactionSource = remember { MutableInteractionSource() },
                                indication = null,
                                enabled = onEasterEggTap != null,
                                onClick = { onEasterEggTap?.invoke() }
                            ),
                        contentAlignment = Alignment.Center
                    ) {
                        Image(
                            painter = painterResource(id = R.drawable.app_logo_transparent),
                            contentDescription = "Multigravity Logo",
                            modifier = Modifier.size(40.dp)
                        )
                    }

                    Spacer(modifier = Modifier.height(10.dp))

                    Text(
                        text = if (isAddHost) "添加新主机".loc else "Multigravity",
                        fontSize = 26.sp,
                        fontWeight = FontWeight.Bold,
                        letterSpacing = (-0.4).sp,
                        color = colors.textPrimary,
                        textAlign = TextAlign.Center,
                        modifier = Modifier.clickable(
                            interactionSource = remember { MutableInteractionSource() },
                            indication = null,
                            enabled = onEasterEggTap != null,
                            onClick = { onEasterEggTap?.invoke() }
                        )
                    )

                    Spacer(modifier = Modifier.height(4.dp))

                    Text(
                        text = if (isAddHost) {
                            "在新电脑安装 mgy 网关后，扫码接入多主机切换".loc
                        } else {
                            "Antigravity 电脑端开源移动伴侣".loc
                        },
                        fontSize = 14.sp,
                        fontWeight = FontWeight.Medium,
                        color = colors.textSecondary,
                        textAlign = TextAlign.Center,
                        modifier = Modifier.padding(horizontal = 12.dp)
                    )

                    Spacer(modifier = Modifier.height(10.dp))

                    // Architecture pill: Desktop <-> Phone mental model
                    Row(
                        modifier = Modifier
                            .clip(CircleShape)
                            .background(cardSurfaceColor)
                            .border(0.8.dp, cardBorderColor, CircleShape)
                            .padding(horizontal = 12.dp, vertical = 6.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Row(
                            modifier = Modifier.weight(1f, fill = false),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Default.Computer,
                                contentDescription = null,
                                tint = accentTextColor,
                                modifier = Modifier.size(13.dp)
                            )
                            Text(
                                text = if (isAddHost) "新电脑端 mgy".loc else "电脑端 mgy".loc,
                                fontSize = 11.5.sp,
                                fontWeight = FontWeight.Medium,
                                color = colors.textPrimary.copy(alpha = 0.84f),
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }

                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(3.dp)
                        ) {
                            Box(
                                modifier = Modifier
                                    .size(2.5.dp)
                                    .clip(CircleShape)
                                    .background(colors.textSecondary.copy(alpha = 0.35f))
                            )
                            Icon(
                                imageVector = Icons.Default.Lock,
                                contentDescription = null,
                                tint = OnboardingTeal,
                                modifier = Modifier.size(10.dp)
                            )
                            Box(
                                modifier = Modifier
                                    .size(2.5.dp)
                                    .clip(CircleShape)
                                    .background(colors.textSecondary.copy(alpha = 0.35f))
                            )
                        }

                        Row(
                            modifier = Modifier.weight(1f, fill = false),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Default.Smartphone,
                                contentDescription = null,
                                tint = accentTextColor,
                                modifier = Modifier.size(13.dp)
                            )
                            Text(
                                text = "手机远程操控".loc,
                                fontSize = 11.5.sp,
                                fontWeight = FontWeight.Medium,
                                color = colors.textPrimary.copy(alpha = 0.84f),
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    }

                    Spacer(modifier = Modifier.height(22.dp))

                    // MARK: 2. Single-Layer AI Quick-Setup Card
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(17.dp))
                            .background(cardSurfaceColor)
                            .border(0.9.dp, cardBorderColor, RoundedCornerShape(17.dp))
                            .padding(14.dp),
                        verticalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            Row(
                                modifier = Modifier.weight(1f),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp)
                            ) {
                                Icon(
                                    imageVector = Icons.Default.AutoAwesome,
                                    contentDescription = null,
                                    tint = accentTextColor,
                                    modifier = Modifier.size(14.dp)
                                )
                                Text(
                                    text = "发给电脑 AI 一键安装网关".loc,
                                    fontSize = 14.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = colors.textPrimary,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f, fill = false)
                                )
                                Box(
                                    modifier = Modifier
                                        .clip(CircleShape)
                                        .background(primaryBrandColor.copy(alpha = if (isDark) 0.22f else 0.10f))
                                        .padding(horizontal = 6.dp, vertical = 2.dp)
                                ) {
                                    Text(
                                        text = "推荐".loc,
                                        fontSize = 10.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        color = accentTextColor,
                                        maxLines = 1,
                                        softWrap = false
                                    )
                                }
                            }

                            Row(
                                modifier = Modifier
                                    .clip(RoundedCornerShape(6.dp))
                                    .clickable {
                                        haptic.light()
                                        showManualSheet = true
                                    }
                                    .padding(horizontal = 4.dp, vertical = 2.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(1.dp)
                            ) {
                                Text(
                                    text = "手动命令".loc,
                                    fontSize = 12.sp,
                                    fontWeight = FontWeight.Medium,
                                    color = colors.textSecondary,
                                    maxLines = 1,
                                    softWrap = false
                                )
                                Icon(
                                    imageVector = Icons.AutoMirrored.Filled.NavigateNext,
                                    contentDescription = null,
                                    tint = colors.textSecondary,
                                    modifier = Modifier.size(14.dp)
                                )
                            }
                        }

                        // Direct single-layer prompt box (tap to copy)
                        Box(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(11.dp))
                                .background(if (isDark) colors.surfaceVariant else Color.White)
                                .border(
                                    width = 0.9.dp,
                                    color = if (isAgentCopied) {
                                        colors.accentGreen.copy(alpha = 0.45f)
                                    } else {
                                        primaryBrandColor.copy(alpha = if (isDark) 0.24f else 0.14f)
                                    },
                                    shape = RoundedCornerShape(11.dp)
                                )
                                .clickable { copyAgentPrompt() }
                                .padding(horizontal = 12.dp, vertical = 10.dp)
                        ) {
                            Text(
                                text = agentInstallPrompt,
                                fontSize = 12.5.sp,
                                lineHeight = 18.sp,
                                color = colors.textPrimary.copy(alpha = 0.90f)
                            )
                        }

                        // Dual direct actions: Copy + Send to Computer
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(9.dp)
                        ) {
                            Row(
                                modifier = Modifier
                                    .weight(1f)
                                    .height(38.dp)
                                    .clip(RoundedCornerShape(10.dp))
                                    .background(
                                        (if (isAgentCopied) colors.accentGreen else primaryBrandColor)
                                            .copy(alpha = if (isDark) 0.18f else 0.10f)
                                    )
                                .clickable { copyAgentPrompt() }
                                .padding(horizontal = 6.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.Center
                            ) {
                                Icon(
                                    imageVector = if (isAgentCopied) Icons.Default.Check else Icons.Default.ContentCopy,
                                    contentDescription = null,
                                    tint = if (isAgentCopied) colors.accentGreen else accentTextColor,
                                    modifier = Modifier.size(14.dp)
                                )
                                Spacer(modifier = Modifier.width(5.dp))
                                Text(
                                    text = if (isAgentCopied) "已复制".loc else "一键复制".loc,
                                    fontSize = 12.5.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = if (isAgentCopied) colors.accentGreen else accentTextColor,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }

                            Row(
                                modifier = Modifier
                                    .weight(1f)
                                    .height(38.dp)
                                    .clip(RoundedCornerShape(10.dp))
                                    .background(colors.textPrimary.copy(alpha = if (isDark) 0.08f else 0.06f))
                                    .clickable {
                                        haptic.light()
                                        sharePlainTextToComputer(context, agentInstallPrompt)
                                    }
                                    .padding(horizontal = 6.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.Center
                            ) {
                                Icon(
                                    imageVector = Icons.Default.Share,
                                    contentDescription = null,
                                    tint = colors.textPrimary.copy(alpha = 0.85f),
                                    modifier = Modifier.size(14.dp)
                                )
                                Spacer(modifier = Modifier.width(5.dp))
                                Text(
                                    text = "发送到电脑".loc,
                                    fontSize = 12.5.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = colors.textPrimary.copy(alpha = 0.88f),
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                        }

                        Text(
                            text = "支持 macOS / Windows / Linux · 自动安装并后台常驻".loc,
                            fontSize = 11.sp,
                            color = colors.textSecondary.copy(alpha = 0.85f),
                            textAlign = TextAlign.Center,
                            modifier = Modifier.fillMaxWidth()
                        )
                    }
                }

                // MARK: 3. Thumb-Zone Action Stack (Always Above the Fold)
                Column(
                    modifier = Modifier
                        .widthIn(max = 460.dp)
                        .fillMaxWidth(),
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(5.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Default.VerifiedUser,
                            contentDescription = null,
                            tint = OnboardingTeal,
                            modifier = Modifier.size(13.dp)
                        )
                        Text(
                            text = if (isAddHost) {
                                "新电脑终端出码后扫码直连 · 原有主机不受影响".loc
                            } else {
                                "电脑终端出码后扫码直连 · 不上传 OAuth 凭证".loc
                            },
                            fontSize = 12.sp,
                            color = colors.textSecondary,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis
                        )
                    }

                    // Primary CTA: Scan Pairing QR Code
                    Button(
                        onClick = {
                            haptic.medium()
                            onScanTapped()
                        },
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(51.dp)
                            .shadow(
                                elevation = if (isDark) 8.dp else 6.dp,
                                shape = RoundedCornerShape(14.5.dp),
                                ambientColor = primaryBrandColor.copy(alpha = 0.25f),
                                spotColor = primaryBrandColor.copy(alpha = 0.25f)
                            )
                            .border(
                                width = 0.75.dp,
                                brush = Brush.verticalGradient(
                                    listOf(Color.White.copy(alpha = 0.22f), Color.White.copy(alpha = 0.02f))
                                ),
                                shape = RoundedCornerShape(14.5.dp)
                            ),
                        shape = RoundedCornerShape(14.5.dp),
                        colors = ButtonDefaults.buttonColors(
                            containerColor = primaryBrandColor,
                            contentColor = Color.White
                        )
                    ) {
                        Icon(
                            imageVector = Icons.Default.QrCodeScanner,
                            contentDescription = null,
                            tint = Color.White,
                            modifier = Modifier.size(19.dp)
                        )
                        Spacer(modifier = Modifier.width(8.dp))
                        Text(
                            text = if (isAddHost) {
                                "扫描新主机配对二维码".loc
                            } else {
                                "扫描电脑端配对二维码".loc
                            },
                            fontSize = 15.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = Color.White,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }

                    // Secondary CTA: Offline Demo (above the fold)
                    if (onDemoTapped != null) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .height(48.dp)
                                .clip(RoundedCornerShape(14.5.dp))
                                .background(cardSurfaceColor)
                                .border(1.dp, colors.textPrimary.copy(alpha = if (isDark) 0.12f else 0.08f), RoundedCornerShape(14.5.dp))
                                .clickable {
                                    haptic.light()
                                    onDemoTapped()
                                }
                                .padding(horizontal = 14.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.Center
                        ) {
                            Icon(
                                imageVector = Icons.Default.PlayCircle,
                                contentDescription = null,
                                tint = accentTextColor,
                                modifier = Modifier.size(19.dp)
                            )
                            Spacer(modifier = Modifier.width(8.dp))
                            Text(
                                text = "体验离线演示".loc,
                                fontSize = 15.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = colors.textPrimary,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f, fill = false)
                            )
                            Spacer(modifier = Modifier.width(8.dp))
                            Box(
                                modifier = Modifier
                                    .clip(CircleShape)
                                    .background(primaryBrandColor.copy(alpha = if (isDark) 0.20f else 0.10f))
                                    .padding(horizontal = 7.dp, vertical = 2.5.dp)
                            ) {
                                Text(
                                    text = "无需电脑".loc,
                                    fontSize = 11.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = accentTextColor,
                                    maxLines = 1,
                                    softWrap = false
                                )
                            }
                        }
                    }

                    // Quiet utility links row (wraps gracefully on narrow 360dp-411dp phones for verbose locales)
                    FlowRow(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(10.dp, Alignment.CenterHorizontally),
                        verticalArrangement = Arrangement.spacedBy(0.dp)
                    ) {
                        Row(
                            modifier = Modifier
                                .clip(RoundedCornerShape(8.dp))
                                .clickable {
                                    haptic.light()
                                    onManualInputTapped()
                                }
                                .padding(horizontal = 8.dp, vertical = 6.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(5.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Default.Link,
                                contentDescription = null,
                                tint = colors.textSecondary,
                                modifier = Modifier.size(14.dp)
                            )
                            Text(
                                text = "粘贴配对链接或手动输入".loc,
                                fontSize = 12.5.sp,
                                fontWeight = FontWeight.Medium,
                                color = colors.textSecondary,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }

                        Row(
                            modifier = Modifier
                                .clip(RoundedCornerShape(8.dp))
                                .clickable {
                                    haptic.light()
                                    val intent = Intent(Intent.ACTION_VIEW, Uri.parse(L10n.githubReadmeUrl()))
                                    runCatching { context.startActivity(intent) }
                                }
                                .padding(horizontal = 8.dp, vertical = 6.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.dp)
                        ) {
                            Text(
                                text = "GitHub 指南".loc,
                                fontSize = 12.5.sp,
                                fontWeight = FontWeight.Medium,
                                color = colors.textSecondary,
                                maxLines = 1,
                                softWrap = false
                            )
                            Icon(
                                painter = painterResource(id = R.drawable.ic_arrow_up_right),
                                contentDescription = null,
                                tint = colors.textSecondary,
                                modifier = Modifier.size(11.dp)
                            )
                        }
                    }
                }
            }
        }

        if (isAddHost) {
            Box(
                modifier = Modifier
                    .align(Alignment.TopCenter)
                    .padding(top = 10.dp)
                    .size(width = 36.dp, height = 4.5.dp)
                    .clip(CircleShape)
                    .background(colors.textSecondary.copy(alpha = 0.35f))
            )
        }

        if (onDismiss != null) {
            Box(
                modifier = Modifier
                    .align(Alignment.TopEnd)
                    .padding(top = 14.dp, end = 16.dp)
                    .size(30.dp)
                    .clip(CircleShape)
                    .background(colors.textPrimary.copy(alpha = if (isDark) 0.12f else 0.08f))
                    .clickable {
                        haptic.light()
                        onDismiss()
                    },
                contentAlignment = Alignment.Center
            ) {
                Icon(
                    imageVector = Icons.Default.Close,
                    contentDescription = "关闭".loc,
                    tint = colors.textSecondary,
                    modifier = Modifier.size(16.dp)
                )
            }
        }
    }

    if (showManualSheet) {
        DesktopGatewaySetupBottomSheet(
            showAIPromptSection = false,
            onDismiss = { showManualSheet = false },
            onReadyToScan = {
                showManualSheet = false
                onScanTapped()
            }
        )
    }
}

/**
 * Rising bottom sheet reusing [OnboardingGuideView] verbatim in [OnboardingPresentationMode.AddHost]
 * so users adding another computer can copy the AI/CLI install command right before scanning.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun AddHostOnboardingBottomSheet(
    onDismiss: () -> Unit,
    onScanTapped: () -> Unit,
    onManualInputTapped: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = sheetState,
        sheetMaxWidth = Dp.Unspecified,
        containerColor = colors.background,
        shape = RoundedCornerShape(topStart = 26.dp, topEnd = 26.dp),
        dragHandle = null,
        contentWindowInsets = { WindowInsets(0, 0, 0, 0) }
    ) {
        OnboardingGuideView(
            onScanTapped = onScanTapped,
            onManualInputTapped = onManualInputTapped,
            onDemoTapped = null,
            mode = OnboardingPresentationMode.AddHost,
            onDismiss = onDismiss,
            modifier = Modifier
                .fillMaxWidth()
                .fillMaxHeight(0.92f)
        )
    }
}

/**
 * Progressive-disclosure bottom sheet for desktop gateway setup.
 * Used from Onboarding ("CLI >", showAIPromptSection = false) and from Demo Mode ribbon ("Desktop Setup Guide", showAIPromptSection = true).
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun DesktopGatewaySetupBottomSheet(
    showAIPromptSection: Boolean,
    onDismiss: () -> Unit,
    onReadyToScan: () -> Unit
) {
    val context = LocalContext.current
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val clipboardManager = LocalClipboardManager.current
    val coroutineScope = rememberCoroutineScope()
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)

    val isDark = colors.isDark
    val primaryBrandColor = if (isDark) OnboardingBrandDark else OnboardingBrandLight
    val accentTextColor = if (isDark) OnboardingAccentTextDark else OnboardingBrandLight

    var selectedPlatform by remember { mutableIntStateOf(0) } // 0 = macOS/Linux, 1 = Windows
    var copiedTarget by remember { mutableStateOf<String?>(null) }

    val agentInstallPrompt = resolveAgentInstallPrompt()
    val scriptBaseUrl = resolveScriptBaseUrl()
    val unixCmd = "curl -fsSL $scriptBaseUrl/install.sh | bash"
    val winCmd = "irm $scriptBaseUrl/install.ps1 | iex"
    val currentCmd = if (selectedPlatform == 0) unixCmd else winCmd

    val copyWithFeedback: (String, String) -> Unit = { text, id ->
        clipboardManager.setText(AnnotatedString(text))
        haptic.success()
        copiedTarget = id
        coroutineScope.launch {
            delay(2000L)
            if (copiedTarget == id) copiedTarget = null
        }
    }

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = sheetState,
        containerColor = colors.background,
        dragHandle = { BottomSheetDefaults.DragHandle(color = colors.textSecondary.copy(alpha = 0.4f)) }
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 18.dp)
                .padding(bottom = 24.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp)
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically
            ) {
                Text(
                    text = if (showAIPromptSection) "查看电脑端安装指引".loc else "手动终端安装".loc,
                    fontSize = 18.sp,
                    fontWeight = FontWeight.Bold,
                    color = colors.textPrimary,
                    modifier = Modifier.weight(1f)
                )
                IconButton(onClick = onDismiss) {
                    Icon(
                        imageVector = Icons.Default.Close,
                        contentDescription = null,
                        tint = colors.textSecondary
                    )
                }
            }

            Text(
                text = "在电脑终端粘贴并运行下方命令，即可安装并启动开源本地网关 mgy，终端将自动打印配对二维码。".loc,
                fontSize = 13.sp,
                lineHeight = 19.sp,
                color = colors.textSecondary
            )

            if (showAIPromptSection) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(16.dp))
                        .background(colors.surface)
                        .border(0.8.dp, colors.border.copy(alpha = 0.55f), RoundedCornerShape(16.dp))
                        .padding(14.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Default.AutoAwesome,
                            contentDescription = null,
                            tint = accentTextColor,
                            modifier = Modifier.size(14.dp)
                        )
                        Text(
                            text = "发给电脑 AI 一键安装网关".loc,
                            fontSize = 14.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = colors.textPrimary,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f, fill = false)
                        )
                        Box(
                            modifier = Modifier
                                .clip(CircleShape)
                                .background(primaryBrandColor.copy(alpha = 0.16f))
                                .padding(horizontal = 6.dp, vertical = 2.dp)
                        ) {
                            Text(
                                text = "推荐".loc,
                                fontSize = 10.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = accentTextColor,
                                maxLines = 1,
                                softWrap = false
                            )
                        }
                    }

                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(11.dp))
                            .background(if (isDark) colors.surfaceVariant else Color.White)
                            .border(0.9.dp, primaryBrandColor.copy(alpha = 0.22f), RoundedCornerShape(11.dp))
                            .clickable { copyWithFeedback(agentInstallPrompt, "agent") }
                            .padding(12.dp)
                    ) {
                        Text(
                            text = agentInstallPrompt,
                            fontSize = 12.5.sp,
                            lineHeight = 18.sp,
                            color = colors.textPrimary.copy(alpha = 0.92f)
                        )
                    }

                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        val agentCopied = copiedTarget == "agent"
                        Row(
                            modifier = Modifier
                                .weight(1f)
                                .height(38.dp)
                                .clip(RoundedCornerShape(10.dp))
                                .background((if (agentCopied) colors.accentGreen else primaryBrandColor).copy(alpha = 0.15f))
                                .clickable { copyWithFeedback(agentInstallPrompt, "agent") }
                                .padding(horizontal = 8.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.Center
                        ) {
                            Icon(
                                imageVector = if (agentCopied) Icons.Default.Check else Icons.Default.ContentCopy,
                                contentDescription = null,
                                tint = if (agentCopied) colors.accentGreen else accentTextColor,
                                modifier = Modifier.size(14.dp)
                            )
                            Spacer(modifier = Modifier.width(5.dp))
                            Text(
                                text = if (agentCopied) "已复制".loc else "一键复制".loc,
                                fontSize = 13.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = if (agentCopied) colors.accentGreen else accentTextColor,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                        Row(
                            modifier = Modifier
                                .weight(1f)
                                .height(38.dp)
                                .clip(RoundedCornerShape(10.dp))
                                .background(colors.textPrimary.copy(alpha = if (isDark) 0.08f else 0.06f))
                                .clickable {
                                    haptic.light()
                                    sharePlainTextToComputer(context, agentInstallPrompt)
                                }
                                .padding(horizontal = 8.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.Center
                        ) {
                            Icon(
                                imageVector = Icons.Default.Share,
                                contentDescription = null,
                                tint = colors.textPrimary.copy(alpha = 0.88f),
                                modifier = Modifier.size(14.dp)
                            )
                            Spacer(modifier = Modifier.width(5.dp))
                            Text(
                                text = "发送到电脑".loc,
                                fontSize = 13.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = colors.textPrimary.copy(alpha = 0.88f),
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    }
                }
            }

            // Manual Terminal Card with Segmented Platform Switcher
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(16.dp))
                    .background(colors.surface)
                    .border(0.8.dp, colors.border.copy(alpha = 0.55f), RoundedCornerShape(16.dp))
                    .padding(14.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp)
            ) {
                if (showAIPromptSection) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Default.Terminal,
                            contentDescription = null,
                            tint = colors.textSecondary,
                            modifier = Modifier.size(15.dp)
                        )
                        Text(
                            text = "手动终端安装".loc,
                            fontSize = 14.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = colors.textPrimary
                        )
                    }
                }

                // Segmented switcher: macOS / Linux | Windows
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(CircleShape)
                        .background(colors.textPrimary.copy(alpha = if (isDark) 0.08f else 0.06f))
                        .padding(3.dp),
                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                ) {
                    listOf("macOS / Linux", "Windows").forEachIndexed { idx, label ->
                        val active = selectedPlatform == idx
                        Box(
                            modifier = Modifier
                                .weight(1f)
                                .clip(CircleShape)
                                .background(
                                    if (active) {
                                        if (isDark) Color(0xFF48484A) else Color.White
                                    } else {
                                        Color.Transparent
                                    }
                                )
                                .clickable {
                                    haptic.light()
                                    selectedPlatform = idx
                                }
                                .padding(vertical = 7.dp),
                            contentAlignment = Alignment.Center
                        ) {
                            Text(
                                text = label,
                                fontSize = 13.sp,
                                fontWeight = if (active) FontWeight.SemiBold else FontWeight.Medium,
                                color = if (active) colors.textPrimary else colors.textSecondary,
                                maxLines = 1
                            )
                        }
                    }
                }

                CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(11.dp))
                            .background(if (isDark) colors.surfaceVariant else Color.White)
                            .border(0.8.dp, colors.border.copy(alpha = 0.55f), RoundedCornerShape(11.dp))
                            .clickable { copyWithFeedback(currentCmd, "cli") }
                            .horizontalScroll(rememberScrollState())
                            .padding(horizontal = 12.dp, vertical = 12.dp)
                    ) {
                        Text(
                            text = currentCmd,
                            fontSize = 12.5.sp,
                            fontFamily = FontFamily.Monospace,
                            color = colors.textPrimary,
                            maxLines = 1
                        )
                    }
                }

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    val cliCopied = copiedTarget == "cli"
                    Row(
                        modifier = Modifier
                            .weight(1f)
                            .height(38.dp)
                            .clip(RoundedCornerShape(10.dp))
                            .background((if (cliCopied) colors.accentGreen else primaryBrandColor).copy(alpha = 0.15f))
                            .clickable { copyWithFeedback(currentCmd, "cli") }
                            .padding(horizontal = 8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.Center
                    ) {
                        Icon(
                            imageVector = if (cliCopied) Icons.Default.Check else Icons.Default.ContentCopy,
                            contentDescription = null,
                            tint = if (cliCopied) colors.accentGreen else accentTextColor,
                            modifier = Modifier.size(14.dp)
                        )
                        Spacer(modifier = Modifier.width(5.dp))
                        Text(
                            text = if (cliCopied) "已复制命令".loc else "复制命令".loc,
                            fontSize = 13.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = if (cliCopied) colors.accentGreen else accentTextColor,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }

                    Row(
                        modifier = Modifier
                            .weight(1f)
                            .height(38.dp)
                            .clip(RoundedCornerShape(10.dp))
                            .background(colors.textPrimary.copy(alpha = if (isDark) 0.08f else 0.06f))
                            .clickable {
                                haptic.light()
                                sharePlainTextToComputer(context, currentCmd)
                            }
                            .padding(horizontal = 8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.Center
                    ) {
                        Icon(
                            imageVector = Icons.Default.Share,
                            contentDescription = null,
                            tint = colors.textPrimary.copy(alpha = 0.88f),
                            modifier = Modifier.size(14.dp)
                        )
                        Spacer(modifier = Modifier.width(5.dp))
                        Text(
                            text = "发送到电脑".loc,
                            fontSize = 13.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = colors.textPrimary.copy(alpha = 0.88f),
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Row(
                        modifier = Modifier.weight(1f),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Text(
                            text = "若已安装网关，直接在终端执行".loc,
                            fontSize = 12.sp,
                            color = colors.textSecondary,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f, fill = false)
                        )
                        Box(
                            modifier = Modifier
                                .clip(RoundedCornerShape(5.dp))
                                .background(primaryBrandColor.copy(alpha = 0.15f))
                                .padding(horizontal = 7.dp, vertical = 2.dp)
                        ) {
                            Text(
                                text = "mgy",
                                fontSize = 12.sp,
                                fontFamily = FontFamily.Monospace,
                                fontWeight = FontWeight.Bold,
                                color = accentTextColor
                            )
                        }
                    }
                    Row(
                        modifier = Modifier
                            .clip(RoundedCornerShape(6.dp))
                            .clickable {
                                haptic.light()
                                val intent = Intent(Intent.ACTION_VIEW, Uri.parse(L10n.githubReadmeUrl()))
                                runCatching { context.startActivity(intent) }
                            }
                            .padding(horizontal = 4.dp, vertical = 2.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(3.dp)
                    ) {
                        Text(
                            text = "GitHub",
                            fontSize = 12.sp,
                            fontWeight = FontWeight.Medium,
                            color = colors.textSecondary
                        )
                        Icon(
                            painter = painterResource(id = R.drawable.ic_arrow_up_right),
                            contentDescription = null,
                            tint = colors.textSecondary,
                            modifier = Modifier.size(10.dp)
                        )
                    }
                }
            }

            // Bottom primary CTA: Ready to scan
            Button(
                onClick = {
                    haptic.medium()
                    onReadyToScan()
                },
                modifier = Modifier
                    .fillMaxWidth()
                    .height(50.dp),
                shape = RoundedCornerShape(14.dp),
                colors = ButtonDefaults.buttonColors(
                    containerColor = primaryBrandColor,
                    contentColor = Color.White
                )
            ) {
                Icon(
                    imageVector = Icons.Default.QrCodeScanner,
                    contentDescription = null,
                    tint = Color.White,
                    modifier = Modifier.size(18.dp)
                )
                Spacer(modifier = Modifier.width(8.dp))
                Text(
                    text = "电脑已出码？立即扫码配对".loc,
                    fontSize = 15.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = Color.White,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }
        }
    }
}

/**
 * Compact 36dp-class top ribbon shown ONLY in Offline Demo Mode on ConversationListScreen.
 * Zero visual footprint for real paired users; provides an instant 4-option connect menu.
 */
@Composable
fun DemoModeRibbonRow(
    onScan: () -> Unit,
    onOpenSetupGuide: () -> Unit,
    onManualPair: () -> Unit,
    onExitDemo: () -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val isDark = colors.isDark
    val primaryBrandColor = if (isDark) OnboardingBrandDark else OnboardingBrandLight
    val accentTextColor = if (isDark) OnboardingAccentTextDark else OnboardingBrandLight
    var menuExpanded by remember { mutableStateOf(false) }

    Row(
        modifier = modifier
            .fillMaxWidth()
            .clip(CircleShape)
            .background(colors.surface)
            .border(0.8.dp, primaryBrandColor.copy(alpha = 0.28f), CircleShape)
            .padding(horizontal = 12.dp, vertical = 7.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        Icon(
            imageVector = Icons.Default.PlayCircle,
            contentDescription = null,
            tint = accentTextColor,
            modifier = Modifier.size(15.dp)
        )
        Text(
            text = "离线演示模式 · 本地示例数据".loc,
            fontSize = 12.5.sp,
            fontWeight = FontWeight.Medium,
            color = colors.textPrimary.copy(alpha = 0.88f),
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.weight(1f)
        )

        Box {
            Row(
                modifier = Modifier
                    .clip(CircleShape)
                    .background(primaryBrandColor.copy(alpha = if (isDark) 0.20f else 0.12f))
                    .clickable {
                        haptic.light()
                        menuExpanded = true
                    }
                    .padding(horizontal = 9.dp, vertical = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(2.dp)
            ) {
                Text(
                    text = "连接电脑".loc,
                    fontSize = 12.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = accentTextColor,
                    maxLines = 1,
                    softWrap = false
                )
                Icon(
                    imageVector = Icons.AutoMirrored.Filled.NavigateNext,
                    contentDescription = null,
                    tint = accentTextColor,
                    modifier = Modifier.size(13.dp)
                )
            }

            DropdownMenu(
                expanded = menuExpanded,
                onDismissRequest = { menuExpanded = false },
                containerColor = colors.surface
            ) {
                DropdownMenuItem(
                    text = { Text("扫描电脑端配对二维码".loc, color = colors.textPrimary) },
                    leadingIcon = {
                        Icon(
                            imageVector = Icons.Default.QrCodeScanner,
                            contentDescription = null,
                            tint = accentTextColor,
                            modifier = Modifier.size(18.dp)
                        )
                    },
                    onClick = {
                        menuExpanded = false
                        haptic.light()
                        onScan()
                    }
                )
                DropdownMenuItem(
                    text = { Text("查看电脑端安装指引".loc, color = colors.textPrimary) },
                    leadingIcon = {
                        Icon(
                            imageVector = Icons.Default.Computer,
                            contentDescription = null,
                            tint = colors.textSecondary,
                            modifier = Modifier.size(18.dp)
                        )
                    },
                    onClick = {
                        menuExpanded = false
                        haptic.light()
                        onOpenSetupGuide()
                    }
                )
                DropdownMenuItem(
                    text = { Text("粘贴配对链接或手动输入".loc, color = colors.textPrimary) },
                    leadingIcon = {
                        Icon(
                            imageVector = Icons.Default.Link,
                            contentDescription = null,
                            tint = colors.textSecondary,
                            modifier = Modifier.size(18.dp)
                        )
                    },
                    onClick = {
                        menuExpanded = false
                        haptic.light()
                        onManualPair()
                    }
                )
                HorizontalDivider(color = colors.border.copy(alpha = 0.5f))
                DropdownMenuItem(
                    text = { Text("退出演示模式".loc, color = colors.accentRed) },
                    leadingIcon = {
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.ExitToApp,
                            contentDescription = null,
                            tint = colors.accentRed,
                            modifier = Modifier.size(18.dp)
                        )
                    },
                    onClick = {
                        menuExpanded = false
                        haptic.light()
                        onExitDemo()
                    }
                )
            }
        }
    }
}
