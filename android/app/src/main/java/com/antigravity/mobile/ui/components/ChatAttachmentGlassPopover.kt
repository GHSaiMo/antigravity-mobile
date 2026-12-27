package com.antigravity.mobile.ui.components

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.scaleOut
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.AlarmOn
import androidx.compose.material.icons.filled.AlternateEmail
import androidx.compose.material.icons.filled.AttachFile
import androidx.compose.material.icons.filled.CameraAlt
import androidx.compose.material.icons.filled.ChevronRight
import androidx.compose.material.icons.filled.Code
import androidx.compose.material.icons.filled.Description
import androidx.compose.material.icons.filled.DocumentScanner
import androidx.compose.material.icons.filled.Mic
import androidx.compose.material.icons.filled.PhotoLibrary
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.rememberHaptic
import kotlin.math.roundToInt

/**
 * Play-safe SAF MIME filters for the Glass Attachment Popover document & code/media rows.
 * Zero broad media storage permissions are ever requested; Photos & Videos use Android's system
 * `PickVisualMedia` / `PickMultipleVisualMedia` photo picker contract hoisted in `ChatScreen`.
 */
object GlassAttachmentMimeTypes {
    val DOCUMENTS: Array<String> = arrayOf(
        "application/pdf",
        "text/plain",
        "text/markdown",
        "text/html",
        "text/csv",
        "text/tab-separated-values",
        "application/rtf",
        "application/msword",
        "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
        "application/vnd.ms-excel",
        "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
        "application/vnd.ms-powerpoint",
        "application/vnd.openxmlformats-officedocument.presentationml.presentation",
        "application/epub+zip"
    )

    val CODE_AND_MEDIA: Array<String> = arrayOf(
        "text/*",
        "application/json",
        "application/xml",
        "application/javascript",
        "application/x-sh",
        "audio/*",
        "video/*"
    )

    val ALL_FILES: Array<String> = arrayOf("*/*")
}

/**
 * Workbench Module 5: Lightweight Glass Attachment Popover (`轻量气泡附件菜单`).
 * Anchored bottom-start directly above the composer `+` button over a dismissible transparent scrim,
 * rotating the `+` icon smoothly 45° to `×` while open, with 5 clean rows aligned with iOS:
 * 1. Camera (`相机`) + trailing Document Scan (`扫描文稿`)
 * 2. Photos & Videos (`照片与视频`) -> system `PickVisualMedia`/`PickMultipleVisualMedia` (100% Play-safe)
 * 3. Documents (`文档与表格`) -> system `OpenMultipleDocuments`
 * 4. Code & Media (`代码与媒体`) + trailing Audio Recorder (`录制语音`)
 * 5. All Files (`全部文件`) + trailing `@` Context Mention (`引用上下文`)
 */
@Composable
fun ChatAttachmentGlassPopover(
    visible: Boolean,
    remainingImageSlots: Int,
    remainingFileSlots: Int,
    isDocumentScannerSupported: Boolean,
    plusButtonOffsetInRoot: Offset?,
    rootContainerSize: IntSize,
    isExpandedComposer: Boolean,
    onDismiss: () -> Unit,
    onOpenCamera: () -> Unit,
    onOpenDocumentScanner: () -> Unit,
    onPickVisualMedia: () -> Unit,
    onPickDocuments: () -> Unit,
    onPickCodeAndMedia: () -> Unit,
    onOpenAudioRecorder: () -> Unit,
    onPickAllFiles: () -> Unit,
    onOpenContextMention: () -> Unit,
    canSchedulePrompt: Boolean = false,
    scheduledPromptCount: Int = 0,
    onOpenSchedulePrompt: (() -> Unit)? = null,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val density = LocalDensity.current
    val canPickMedia = remainingImageSlots > 0 || remainingFileSlots > 0

    // Animate the overlaid "+" button smoothly from 0° to 45° ("×") whenever popover opens.
    val iconRotation = remember { Animatable(0f) }
    LaunchedEffect(visible) {
        if (visible) {
            iconRotation.snapTo(0f)
            iconRotation.animateTo(
                targetValue = 45f,
                animationSpec = spring(dampingRatio = 0.78f, stiffness = Spring.StiffnessMedium)
            )
        } else {
            iconRotation.animateTo(
                targetValue = 0f,
                animationSpec = tween(durationMillis = 150)
            )
        }
    }

    AnimatedVisibility(
        visible = visible,
        enter = fadeIn(tween(150)),
        exit = fadeOut(tween(130)),
        modifier = modifier.fillMaxSize()
    ) {
        Box(modifier = Modifier.fillMaxSize()) {
            // Full-screen dismissible scrim
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .background(Color.Black.copy(alpha = if (colors.isDark) 0.38f else 0.16f))
                    .clickable(
                        interactionSource = remember { MutableInteractionSource() },
                        indication = null
                    ) {
                        haptic.light()
                        onDismiss()
                    }
            )

            // Animated "+" -> "×" button aligned directly on top of the composer "+" button
            val anchor = plusButtonOffsetInRoot
            if (!isExpandedComposer && anchor != null && anchor.y > 0f) {
                Box(
                    modifier = Modifier
                        .offset { IntOffset(anchor.x.roundToInt(), anchor.y.roundToInt()) }
                        .height(32.dp)
                        .width(34.dp)
                        .clip(RoundedCornerShape(10.dp))
                        .background(colors.surface)
                        .border(1.dp, colors.accentIndigo.copy(alpha = 0.55f), RoundedCornerShape(10.dp))
                        .clickable {
                            haptic.light()
                            onDismiss()
                        },
                    contentAlignment = Alignment.Center
                ) {
                    Icon(
                        imageVector = Icons.Default.Add,
                        contentDescription = "关闭".loc,
                        tint = colors.accentIndigo,
                        modifier = Modifier
                            .size(16.dp)
                            .rotate(iconRotation.value)
                    )
                }
            }

            // Compute exact bottom offset so the popover always floats right above the "+" button
            val bottomOffsetDp = remember(anchor, rootContainerSize, isExpandedComposer, density) {
                if (!isExpandedComposer && anchor != null && rootContainerSize.height > 0 && anchor.y > 0f) {
                    val distFromBottomPx = (rootContainerSize.height - anchor.y).coerceAtLeast(0f)
                    with(density) { distFromBottomPx.toDp() + 10.dp }
                } else {
                    82.dp
                }
            }

            val cardShape = RoundedCornerShape(26.dp)
            val borderBrush = Brush.linearGradient(
                colors = if (colors.isDark) {
                    listOf(Color.White.copy(alpha = 0.22f), Color.White.copy(alpha = 0.07f))
                } else {
                    listOf(Color.Black.copy(alpha = 0.12f), Color.Black.copy(alpha = 0.05f))
                }
            )

            Box(
                modifier = Modifier
                    .align(Alignment.BottomStart)
                    .then(
                        if (!isExpandedComposer && anchor != null && rootContainerSize.height > 0 && anchor.y > 0f) {
                            Modifier.padding(start = 14.dp, bottom = bottomOffsetDp)
                        } else {
                            Modifier.navigationBarsPadding().padding(start = 14.dp, bottom = bottomOffsetDp)
                        }
                    )
            ) {
                AnimatedVisibility(
                    visible = visible,
                    enter = fadeIn(tween(170)) + scaleIn(
                        initialScale = 0.86f,
                        animationSpec = spring(dampingRatio = 0.84f, stiffness = Spring.StiffnessMedium),
                        transformOrigin = TransformOrigin(0f, 1f)
                    ),
                    exit = fadeOut(tween(120)) + scaleOut(
                        targetScale = 0.90f,
                        transformOrigin = TransformOrigin(0f, 1f)
                    )
                ) {
                    Column(
                        modifier = Modifier
                            .width(268.dp)
                            .shadow(
                                elevation = 18.dp,
                                shape = cardShape,
                                ambientColor = Color.Black.copy(alpha = if (colors.isDark) 0.40f else 0.14f),
                                spotColor = Color.Black.copy(alpha = if (colors.isDark) 0.44f else 0.18f)
                            )
                            .clip(cardShape)
                            .background(if (colors.isDark) Color(0xFF222328) else colors.surface)
                            .border(0.9.dp, borderBrush, cardShape)
                            .clickable(
                                interactionSource = remember { MutableInteractionSource() },
                                indication = null
                            ) {}
                            .padding(horizontal = 12.dp, vertical = 12.dp),
                        verticalArrangement = Arrangement.spacedBy(4.dp)
                    ) {
                        // 1. Camera + trailing Document Scan
                        GlassAttachmentMenuRow(
                            icon = Icons.Default.CameraAlt,
                            title = "相机".loc,
                            isDisabled = remainingImageSlots <= 0,
                            trailingIcon = if (isDocumentScannerSupported) Icons.Default.DocumentScanner else null,
                            trailingDescription = "扫描文稿".loc,
                            onTap = {
                                if (remainingImageSlots <= 0) {
                                    haptic.heavy()
                                    return@GlassAttachmentMenuRow
                                }
                                haptic.light()
                                onDismiss()
                                onOpenCamera()
                            },
                            onTrailingTap = if (isDocumentScannerSupported) {
                                {
                                    if (remainingImageSlots <= 0) {
                                        haptic.heavy()
                                    } else {
                                        haptic.light()
                                        onDismiss()
                                        onOpenDocumentScanner()
                                    }
                                }
                            } else null
                        )

                        // 2. Photos & Videos (system PickVisualMedia / PickMultipleVisualMedia — Play-safe)
                        GlassAttachmentMenuRow(
                            icon = Icons.Default.PhotoLibrary,
                            title = "照片与视频".loc,
                            isDisabled = !canPickMedia,
                            onTap = {
                                if (!canPickMedia) {
                                    haptic.heavy()
                                    return@GlassAttachmentMenuRow
                                }
                                haptic.light()
                                onDismiss()
                                onPickVisualMedia()
                            }
                        )

                        // 3. Documents (SAF OpenMultipleDocuments for PDF/Office/Markdown/text)
                        GlassAttachmentMenuRow(
                            icon = Icons.Default.Description,
                            title = "文档与表格".loc,
                            onTap = {
                                haptic.light()
                                onDismiss()
                                onPickDocuments()
                            }
                        )

                        // 4. Code & Media + trailing Audio Recorder
                        GlassAttachmentMenuRow(
                            icon = Icons.Default.Code,
                            title = "代码与媒体".loc,
                            trailingIcon = Icons.Default.Mic,
                            trailingDescription = "录制语音".loc,
                            onTap = {
                                haptic.light()
                                onDismiss()
                                onPickCodeAndMedia()
                            },
                            onTrailingTap = {
                                haptic.light()
                                onDismiss()
                                onOpenAudioRecorder()
                            }
                        )

                        // 5. All Files + trailing @ Context Mention
                        GlassAttachmentMenuRow(
                            icon = Icons.Default.AttachFile,
                            title = "全部文件".loc,
                            trailingIcon = Icons.Default.AlternateEmail,
                            trailingDescription = "引用上下文".loc,
                            onTap = {
                                haptic.light()
                                onDismiss()
                                onPickAllFiles()
                            },
                            onTrailingTap = {
                                haptic.light()
                                onDismiss()
                                onOpenContextMention()
                            }
                        )

                        // 6. Scheduled Prompt (hidden on unsent draft conversations)
                        if (canSchedulePrompt && onOpenSchedulePrompt != null) {
                            HorizontalDivider(
                                thickness = 0.5.dp,
                                color = colors.border.copy(alpha = 0.65f),
                                modifier = Modifier.padding(horizontal = 6.dp, vertical = 4.dp)
                            )
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(14.dp))
                                    .clickable {
                                        haptic.light()
                                        onDismiss()
                                        onOpenSchedulePrompt()
                                    }
                                    .padding(start = 4.dp, top = 5.dp, bottom = 5.dp, end = 4.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(12.dp)
                            ) {
                                Box(
                                    modifier = Modifier
                                        .size(38.dp)
                                        .clip(CircleShape)
                                        .background(colors.accentIndigo.copy(alpha = if (colors.isDark) 0.20f else 0.12f)),
                                    contentAlignment = Alignment.Center
                                ) {
                                    Icon(
                                        imageVector = Icons.Default.AlarmOn,
                                        contentDescription = null,
                                        tint = colors.accentIndigo,
                                        modifier = Modifier.size(19.dp)
                                    )
                                }
                                Row(
                                    modifier = Modifier.weight(1f),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                                ) {
                                    Text(
                                        text = "定时发送".loc,
                                        color = colors.textPrimary,
                                        fontSize = 15.sp,
                                        fontWeight = FontWeight.Medium,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                    if (scheduledPromptCount > 0) {
                                        Box(
                                            modifier = Modifier
                                                .clip(CircleShape)
                                                .background(colors.accentIndigo)
                                                .padding(horizontal = 6.dp, vertical = 1.dp),
                                            contentAlignment = Alignment.Center
                                        ) {
                                            Text(
                                                text = "$scheduledPromptCount",
                                                color = Color.White,
                                                fontSize = 10.5.sp,
                                                fontWeight = FontWeight.Bold
                                            )
                                        }
                                    }
                                }
                                Icon(
                                    imageVector = Icons.Default.ChevronRight,
                                    contentDescription = null,
                                    tint = colors.textMuted,
                                    modifier = Modifier.size(18.dp)
                                )
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun GlassAttachmentMenuRow(
    icon: ImageVector,
    title: String,
    isDisabled: Boolean = false,
    trailingIcon: ImageVector? = null,
    trailingDescription: String = "",
    onTap: () -> Unit,
    onTrailingTap: (() -> Unit)? = null
) {
    val colors = AntigravityTheme.colors
    val iconCircleBg = colors.textPrimary.copy(alpha = if (colors.isDark) 0.11f else 0.07f)
    val trailingCircleBg = colors.textPrimary.copy(alpha = if (colors.isDark) 0.09f else 0.055f)
    val contentTint = if (isDisabled) colors.textMuted else colors.textPrimary

    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        Row(
            modifier = Modifier
                .weight(1f)
                .clip(RoundedCornerShape(14.dp))
                .alpha(if (isDisabled) 0.55f else 1f)
                .clickable(onClick = onTap)
                .padding(start = 4.dp, top = 5.dp, bottom = 5.dp, end = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp)
        ) {
            Box(
                modifier = Modifier
                    .size(38.dp)
                    .clip(CircleShape)
                    .background(iconCircleBg),
                contentAlignment = Alignment.Center
            ) {
                Icon(
                    imageVector = icon,
                    contentDescription = null,
                    tint = contentTint,
                    modifier = Modifier.size(18.dp)
                )
            }
            Text(
                text = title,
                color = contentTint,
                fontSize = 15.sp,
                fontWeight = FontWeight.Medium,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f)
            )
        }

        if (trailingIcon != null && onTrailingTap != null) {
            Box(
                modifier = Modifier
                    .padding(end = 2.dp)
                    .size(32.dp)
                    .clip(CircleShape)
                    .background(trailingCircleBg)
                    .semantics { contentDescription = trailingDescription }
                    .clickable(onClick = onTrailingTap),
                contentAlignment = Alignment.Center
            ) {
                Icon(
                    imageVector = trailingIcon,
                    contentDescription = trailingDescription,
                    tint = colors.textSecondary,
                    modifier = Modifier.size(15.dp)
                )
            }
        }
    }
}
