package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.loc
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.LiveHelp
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.ContentCopy
import androidx.compose.material.icons.filled.FormatQuote
import androidx.compose.material.icons.filled.TouchApp
import com.antigravity.mobile.data.model.ContextMentionItem
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.data.service.TextSelectionSheetMode
import com.antigravity.mobile.data.service.textSelectionSheetMode
import com.antigravity.mobile.ui.theme.AntigravityTheme
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

private enum class TextSelectionMode(val storageMode: TextSelectionSheetMode) {
    BIG_BANG(TextSelectionSheetMode.TOKENS),
    FREE(TextSelectionSheetMode.FREE);

    companion object {
        fun fromStorage(storageMode: TextSelectionSheetMode): TextSelectionMode = when (storageMode) {
            TextSelectionSheetMode.TOKENS -> BIG_BANG
            TextSelectionSheetMode.FREE -> FREE
        }
    }
}

internal fun shouldBuildBigBangDocument(
    mode: TextSelectionSheetMode,
    cachedDocument: BigBangDocument?
): Boolean = mode == TextSelectionSheetMode.TOKENS && cachedDocument == null

/**
 * Dual-mode text selection bottom sheet aligned 1:1 with iOS TextSelectionSheet:
 * - Big Bang ("分词") default mode: tokenized word & code-line chips with tap-to-range and
 *   press-and-sweep drag selection, lossless UTF-16 slicing, and one-tap Copy / Quote / Side Question.
 * - Free ("自由") fallback mode: native SelectionContainer for character-level precision.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun TextSelectionSheet(
    content: String,
    onDismiss: () -> Unit,
    title: String = "选择文本".loc,
    markdownContent: String? = null,
    stepIndex: Int? = null,
    onQuote: ((String) -> Unit)? = null,
    onSideQuestion: ((Int?, String) -> Unit)? = null,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val isDark = colors.isDark
    val sheetAccent = if (isDark) colors.accentIndigo else BigBangPalette.LightAccent
    val clipboard = LocalClipboardManager.current
    val context = LocalContext.current
    val haptic = LocalHapticFeedback.current
    val prefs = remember(context) { PreferencesManager.shared(context) }
    var copiedHintVisible by remember { mutableStateOf(false) }
    var mode by remember(prefs) {
        mutableStateOf(TextSelectionMode.fromStorage(prefs.textSelectionSheetMode))
    }
    var selectedRange by remember(content, markdownContent) { mutableStateOf<IntRange?>(null) }
    var document by remember(content, markdownContent) { mutableStateOf<BigBangDocument?>(null) }

    LaunchedEffect(mode, content, markdownContent) {
        if (shouldBuildBigBangDocument(mode.storageMode, document)) {
            document = withContext(Dispatchers.Default) {
                BigBangTokenizer.build(plainText = content, markdownContent = markdownContent)
            }
        }
    }

    val switchMode: (TextSelectionMode) -> Unit = { newMode ->
        if (newMode != mode) {
            selectedRange = null
            mode = newMode
            prefs.textSelectionSheetMode = newMode.storageMode
        }
    }

    val selectedText = remember(mode, document, selectedRange) {
        if (mode != TextSelectionMode.BIG_BANG) {
            ""
        } else {
            val doc = document
            val range = selectedRange
            if (doc != null && range != null) doc.extractText(range).trim() else ""
        }
    }

    val sheetSurfaceColor = if (isDark) colors.background else colors.surface
    val layoutDirection = LocalLayoutDirection.current

    Dialog(
        onDismissRequest = onDismiss,
        properties = DialogProperties(
            // Keep usePlatformDefaultWidth = true so Compose 1.7.0 DialogLayout does not clamp
            // height to configuration.screenHeightDp or overwrite MATCH_PARENT on layout passes;
            // ConfigureFullScreenDarkDialogWindow explicitly sets MATCH_PARENT + Gravity.FILL.
            usePlatformDefaultWidth = true,
            decorFitsSystemWindows = false
        )
    ) {
        ConfigureFullScreenDarkDialogWindow(
            opaqueBlackBackground = true,
            lightSystemBars = !isDark,
            opaqueBackgroundColor = sheetSurfaceColor.toArgb()
        )
        val rootView = LocalView.current
        val screenLocScratch = remember(rootView) { IntArray(2) }
        var rootPositionKey by remember { mutableStateOf(0L) }
        val safeSystemPadding = rememberDialogSafeSystemBarsPadding(positionKey = rootPositionKey)
        val safeTop = safeSystemPadding.calculateTopPadding()
        val safeBottom = safeSystemPadding.calculateBottomPadding()
        val safeStart = safeSystemPadding.calculateStartPadding(layoutDirection)
        val safeEnd = safeSystemPadding.calculateEndPadding(layoutDirection)

        Surface(
            modifier = modifier
                .fillMaxSize()
                .onGloballyPositioned { coords ->
                    rootView.getLocationOnScreen(screenLocScratch)
                    val size = coords.size
                    val key = ((screenLocScratch[0].toLong() and 0xFFFFL) shl 48) or
                        ((screenLocScratch[1].toLong() and 0xFFFFL) shl 32) or
                        ((size.width.toLong() and 0xFFFFL) shl 16) or
                        (size.height.toLong() and 0xFFFFL)
                    if (key != rootPositionKey) {
                        rootPositionKey = key
                    }
                },
            color = sheetSurfaceColor
        ) {
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(top = safeTop)
            ) {
            // Top Bar: deselect/close | segmented mode switcher (分词 / 自由) | copy all
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(
                        start = safeStart + 12.dp,
                        end = safeEnd + 12.dp,
                        top = 8.dp,
                        bottom = 8.dp
                    )
            ) {
                val showDeselect = mode == TextSelectionMode.BIG_BANG && selectedRange != null
                Text(
                    text = if (showDeselect) "取消选择".loc else "关闭".loc,
                    color = if (showDeselect) sheetAccent else colors.textSecondary,
                    fontSize = 15.sp,
                    fontWeight = if (showDeselect) FontWeight.Medium else FontWeight.Normal,
                    modifier = Modifier
                        .align(Alignment.CenterStart)
                        .clip(RoundedCornerShape(8.dp))
                        .clickable {
                            if (showDeselect) {
                                haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                                selectedRange = null
                            } else {
                                onDismiss()
                            }
                        }
                        .padding(horizontal = 8.dp, vertical = 6.dp)
                )

                // Compact segmented toggle ("分词" / "自由")
                Row(
                    modifier = Modifier
                        .align(Alignment.Center)
                        .clip(RoundedCornerShape(9.dp))
                        .background(if (isDark) colors.surfaceVariant else Color(0xFFEEEEF2))
                        .padding(2.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    ModeSegmentButton(
                        label = "分词".loc,
                        selected = mode == TextSelectionMode.BIG_BANG,
                        accentColor = sheetAccent,
                        textPrimary = colors.textPrimary,
                        textSecondary = colors.textSecondary,
                        surfaceColor = colors.surface,
                        onClick = { switchMode(TextSelectionMode.BIG_BANG) }
                    )
                    ModeSegmentButton(
                        label = "自由".loc,
                        selected = mode == TextSelectionMode.FREE,
                        accentColor = sheetAccent,
                        textPrimary = colors.textPrimary,
                        textSecondary = colors.textSecondary,
                        surfaceColor = colors.surface,
                        onClick = { switchMode(TextSelectionMode.FREE) }
                    )
                }

                Row(
                    modifier = Modifier
                        .align(Alignment.CenterEnd)
                        .clip(RoundedCornerShape(8.dp))
                        .clickable {
                            clipboard.setText(AnnotatedString(content))
                            haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                            copiedHintVisible = true
                        }
                        .padding(horizontal = 8.dp, vertical = 6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                ) {
                    Icon(
                        imageVector = Icons.Default.ContentCopy,
                        contentDescription = "全部复制".loc,
                        tint = sheetAccent,
                        modifier = Modifier.size(14.dp)
                    )
                    Text(
                        text = "全部复制".loc,
                        color = sheetAccent,
                        fontSize = 14.sp,
                        fontWeight = FontWeight.Medium
                    )
                }
            }

            // Contextual Hint Banner
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .background(if (isDark) colors.surfaceVariant.copy(alpha = 0.6f) else BigBangPalette.LightHintStrip)
                    .padding(
                        start = safeStart + 16.dp,
                        end = safeEnd + 16.dp,
                        top = 7.dp,
                        bottom = 7.dp
                    ),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.TouchApp,
                    contentDescription = null,
                    tint = colors.textSecondary,
                    modifier = Modifier.size(14.dp)
                )
                Text(
                    text = if (mode == TextSelectionMode.BIG_BANG) {
                        "轻点首尾词块或按住滑动选区".loc
                    } else {
                        "长按拖动手柄可精细选择局部文本".loc
                    },
                    color = colors.textSecondary,
                    fontSize = 12.sp,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f)
                )
                if (mode == TextSelectionMode.BIG_BANG && selectedText.isNotEmpty()) {
                    Text(
                        text = "已选 %d 字".loc(selectedText.length),
                        color = sheetAccent,
                        fontSize = 11.5.sp,
                        fontWeight = FontWeight.SemiBold
                    )
                }
            }

            HorizontalDivider(
                color = colors.border.copy(alpha = 0.5f),
                thickness = 0.5.dp
            )

            // Main content area
            val bodyScale = LocalMarkdownBodyScale.current
            val contentBg = when {
                isDark -> colors.background
                mode == TextSelectionMode.BIG_BANG -> BigBangPalette.LightCanvas
                else -> colors.surface
            }
            Box(
                modifier = Modifier
                    .weight(1f)
                    .fillMaxWidth()
                    .background(contentBg)
                    .padding(start = safeStart, end = safeEnd)
            ) {
                if (mode == TextSelectionMode.BIG_BANG) {
                    val doc = document
                    if (doc == null) {
                        Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                            CircularProgressIndicator(
                                modifier = Modifier.size(22.dp),
                                strokeWidth = 2.dp,
                                color = colors.accentIndigo
                            )
                        }
                    } else {
                        BigBangTokenGrid(
                            document = doc,
                            selectedRange = selectedRange,
                            onSelectionChange = { selectedRange = it },
                            bodyScale = bodyScale,
                            modifier = Modifier.fillMaxSize()
                        )
                    }
                } else {
                    val freeOnQuote = remember(onQuote, onDismiss) {
                        onQuote?.let { cb ->
                            { snippet: String ->
                                cb(snippet)
                                onDismiss()
                            }
                        }
                    }
                    val freeOnSideQuestion = remember(onSideQuestion, stepIndex, onDismiss) {
                        onSideQuestion?.let { cb ->
                            { snippet: String ->
                                cb(stepIndex, snippet)
                                onDismiss()
                            }
                        }
                    }
                    Box(
                        modifier = Modifier
                            .fillMaxSize()
                            .verticalScroll(rememberScrollState())
                            .padding(start = 16.dp, end = 16.dp, top = 14.dp, bottom = 24.dp)
                    ) {
                        WithSelectionActionToolbar(
                            rawMarkdown = null,
                            onQuote = freeOnQuote,
                            onSideQuestion = freeOnSideQuestion
                        ) {
                            SelectionContainer {
                                Text(
                                    text = content,
                                    color = colors.textPrimary,
                                    fontSize = (15.5f * bodyScale).sp,
                                    lineHeight = (23f * bodyScale).sp,
                                    modifier = Modifier.fillMaxWidth()
                                )
                            }
                        }
                    }
                }
            }

            // Sticky Bottom Action Bar (Big Bang actions: Copy / Quote / Side Question)
            if (mode == TextSelectionMode.BIG_BANG) {
                val hasSelection = selectedText.isNotEmpty()
                HorizontalDivider(
                    color = colors.border.copy(alpha = 0.55f),
                    thickness = 0.5.dp
                )
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .background(colors.surface)
                        .padding(
                            start = safeStart + 14.dp,
                            end = safeEnd + 14.dp,
                            top = 10.dp,
                            bottom = safeBottom + 10.dp
                        ),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    BigBangActionButton(
                        label = "复制".loc,
                        icon = Icons.Default.ContentCopy,
                        enabled = hasSelection,
                        style = BigBangActionStyle.NEUTRAL,
                        isDark = isDark,
                        accentColor = sheetAccent,
                        textPrimary = colors.textPrimary,
                        surfaceFill = colors.surfaceVariant,
                        modifier = Modifier.weight(1f),
                        onClick = {
                            if (selectedText.isNotEmpty()) {
                                clipboard.setText(AnnotatedString(selectedText))
                                haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                copiedHintVisible = true
                            }
                        }
                    )

                    if (onQuote != null) {
                        BigBangActionButton(
                            label = "引用回复".loc,
                            icon = Icons.Default.FormatQuote,
                            enabled = hasSelection,
                            style = BigBangActionStyle.PRIMARY,
                            isDark = isDark,
                            accentColor = sheetAccent,
                            textPrimary = colors.textPrimary,
                            surfaceFill = colors.surfaceVariant,
                            modifier = Modifier.weight(1f),
                            onClick = {
                                if (selectedText.isNotEmpty()) {
                                    haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                    val snippet = selectedText
                                    onQuote(snippet)
                                    onDismiss()
                                }
                            }
                        )
                    }

                    if (onSideQuestion != null) {
                        BigBangActionButton(
                            label = "旁路提问".loc,
                            icon = Icons.AutoMirrored.Outlined.LiveHelp,
                            enabled = hasSelection,
                            style = BigBangActionStyle.TINTED,
                            isDark = isDark,
                            accentColor = sheetAccent,
                            textPrimary = colors.textPrimary,
                            surfaceFill = colors.surfaceVariant,
                            modifier = Modifier.weight(1f),
                            onClick = {
                                if (selectedText.isNotEmpty()) {
                                    haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                    val snippet = selectedText
                                    onSideQuestion(stepIndex, snippet)
                                    onDismiss()
                                }
                            }
                        )
                    }
                }
            } else {
                Spacer(
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(safeBottom)
                )
            }

            CopiedHint(
                visible = copiedHintVisible,
                onHidden = { copiedHintVisible = false }
            )
            }
        }
    }
}

@Composable
private fun ModeSegmentButton(
    label: String,
    selected: Boolean,
    accentColor: Color,
    textPrimary: Color,
    textSecondary: Color,
    surfaceColor: Color,
    onClick: () -> Unit
) {
    Box(
        modifier = Modifier
            .clip(RoundedCornerShape(7.dp))
            .background(if (selected) surfaceColor else Color.Transparent)
            .clickable(onClick = onClick)
            .padding(horizontal = 14.dp, vertical = 5.dp),
        contentAlignment = Alignment.Center
    ) {
        Text(
            text = label,
            color = if (selected) accentColor else textSecondary,
            fontSize = 13.sp,
            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
            maxLines = 1
        )
    }
}

private enum class BigBangActionStyle {
    NEUTRAL,
    PRIMARY,
    TINTED
}

@Composable
private fun BigBangActionButton(
    label: String,
    icon: ImageVector,
    enabled: Boolean,
    style: BigBangActionStyle,
    isDark: Boolean,
    accentColor: Color,
    textPrimary: Color,
    surfaceFill: Color,
    onClick: () -> Unit,
    modifier: Modifier = Modifier
) {
    val shape = RoundedCornerShape(11.dp)
    val bg: Color
    val fg: Color
    val borderMod: Modifier

    when (style) {
        BigBangActionStyle.PRIMARY -> {
            bg = when {
                enabled -> accentColor
                isDark -> accentColor.copy(alpha = 0.22f)
                else -> BigBangPalette.LightDisabledQuoteBg
            }
            fg = when {
                enabled -> Color.White
                isDark -> accentColor.copy(alpha = 0.55f)
                else -> BigBangPalette.LightDisabledQuoteFg
            }
            borderMod = Modifier
        }
        BigBangActionStyle.TINTED -> {
            bg = when {
                enabled && isDark -> accentColor.copy(alpha = 0.14f)
                enabled -> BigBangPalette.LightActiveSideBtnBg
                isDark -> surfaceFill.copy(alpha = 0.6f)
                else -> BigBangPalette.LightNeutralBtnBg.copy(alpha = 0.68f)
            }
            fg = if (enabled) accentColor else textPrimary.copy(alpha = 0.38f)
            borderMod = if (enabled) {
                Modifier.border(0.8.dp, accentColor.copy(alpha = 0.32f), shape)
            } else {
                Modifier
            }
        }
        BigBangActionStyle.NEUTRAL -> {
            bg = if (isDark) surfaceFill else BigBangPalette.LightNeutralBtnBg
            fg = if (enabled) textPrimary else textPrimary.copy(alpha = 0.38f)
            borderMod = Modifier
        }
    }

    Row(
        modifier = modifier
            .clip(shape)
            .background(bg)
            .then(borderMod)
            .clickable(enabled = enabled, onClick = onClick)
            .padding(horizontal = 10.dp, vertical = 10.dp),
        horizontalArrangement = Arrangement.Center,
        verticalAlignment = Alignment.CenterVertically
    ) {
        Icon(
            imageVector = icon,
            contentDescription = label,
            tint = fg,
            modifier = Modifier.size(16.dp)
        )
        Spacer(modifier = Modifier.width(5.dp))
        Text(
            text = label,
            color = fg,
            fontSize = 13.5.sp,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis
        )
    }
}

/**
 * Style A Composer Context Bar: renders Quote items as compact left-accent indigo quote strips
 * (tap to inspect full snippet, X to remove) and regular @ mentions as horizontal capsules.
 */
@Composable
fun ComposerContextAttachmentsBar(
    items: List<ContextMentionItem>,
    onRemove: (String) -> Unit,
    horizontalPadding: Dp = 16.dp,
    modifier: Modifier = Modifier
) {
    if (items.isEmpty()) return
    val colors = AntigravityTheme.colors
    val quoteItems = remember(items) { items.filter { it.isQuote } }
    val mentionItems = remember(items) { items.filterNot { it.isQuote } }
    var previewingQuote by remember { mutableStateOf<ContextMentionItem?>(null) }

    previewingQuote?.let { item ->
        AlertDialog(
            onDismissRequest = { previewingQuote = null },
            containerColor = colors.surface,
            title = {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Icon(
                        imageVector = Icons.Default.FormatQuote,
                        contentDescription = null,
                        tint = colors.accentIndigo,
                        modifier = Modifier.size(18.dp)
                    )
                    Text("引用内容".loc, color = colors.textPrimary, fontSize = 16.sp, fontWeight = FontWeight.SemiBold)
                }
            },
            text = {
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(max = 360.dp)
                        .verticalScroll(rememberScrollState())
                ) {
                    SelectionContainer {
                        Text(
                            text = item.quoteText,
                            color = colors.textPrimary,
                            fontSize = 14.sp,
                            lineHeight = 20.sp
                        )
                    }
                }
            },
            confirmButton = {
                TextButton(onClick = { previewingQuote = null }) {
                    Text("关闭".loc, color = colors.accentIndigo)
                }
            },
            dismissButton = {
                TextButton(
                    onClick = {
                        previewingQuote = null
                        onRemove(item.id)
                    }
                ) {
                    Text("移除引用".loc, color = colors.accentRed)
                }
            }
        )
    }

    Column(
        modifier = modifier.fillMaxWidth(),
        verticalArrangement = Arrangement.spacedBy(6.dp)
    ) {
        if (quoteItems.isNotEmpty()) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = horizontalPadding),
                verticalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                quoteItems.forEach { q ->
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(12.dp))
                            .background(colors.accentIndigo.copy(alpha = 0.08f))
                            .border(0.6.dp, colors.accentIndigo.copy(alpha = 0.22f), RoundedCornerShape(12.dp))
                            .clickable { previewingQuote = q }
                            .padding(horizontal = 10.dp, vertical = 7.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Box(
                            modifier = Modifier
                                .width(2.5.dp)
                                .height(22.dp)
                                .clip(RoundedCornerShape(2.dp))
                                .background(colors.accentIndigo)
                        )
                        Icon(
                            imageVector = Icons.Default.FormatQuote,
                            contentDescription = null,
                            tint = colors.accentIndigo,
                            modifier = Modifier.size(14.dp)
                        )
                        Text(
                            text = q.quoteCompactPreview,
                            color = colors.textPrimary.copy(alpha = 0.88f),
                            fontSize = 12.5.sp,
                            lineHeight = 17.sp,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f)
                        )
                        Icon(
                            imageVector = Icons.Default.Close,
                            contentDescription = "移除引用".loc,
                            tint = colors.textSecondary,
                            modifier = Modifier
                                .size(18.dp)
                                .clip(RoundedCornerShape(9.dp))
                                .clickable { onRemove(q.id) }
                                .padding(2.dp)
                        )
                    }
                }
            }
        }

        if (mentionItems.isNotEmpty()) {
            LazyRow(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = horizontalPadding),
                horizontalArrangement = Arrangement.spacedBy(6.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                items(mentionItems, key = { it.id }) { item ->
                    Row(
                        modifier = Modifier
                            .clip(RoundedCornerShape(12.dp))
                            .background(colors.accentIndigo.copy(alpha = 0.14f))
                            .padding(horizontal = 8.dp, vertical = 4.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                    ) {
                        Text(
                            text = "@${item.label}",
                            fontSize = 12.sp,
                            color = colors.accentIndigo,
                            maxLines = 1
                        )
                        Icon(
                            imageVector = Icons.Default.Close,
                            contentDescription = "移除引用".loc,
                            tint = colors.accentIndigo,
                            modifier = Modifier
                                .size(13.dp)
                                .clickable { onRemove(item.id) }
                        )
                    }
                }
            }
        }
    }
}

