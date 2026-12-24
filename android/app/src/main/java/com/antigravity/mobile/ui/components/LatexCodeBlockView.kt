package com.antigravity.mobile.ui.components

import android.widget.Toast
import androidx.compose.animation.animateContentSize
import androidx.compose.animation.core.spring
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.DisableSelection
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.ContentCopy
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ColorFilter
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.service.FileIconResolver
import com.antigravity.mobile.data.service.LaTeXDocumentConverter
import com.antigravity.mobile.data.service.MathSymbolProcessor
import com.antigravity.mobile.ui.theme.AppColors
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.rememberHaptic

private enum class LatexBlockMode {
    RENDERED,
    CODE
}

/**
 * Interactive fenced LaTeX / TeX code block card aligned 1:1 with MermaidDiagramView & CodeBlockView.
 * - Pure math formulas default to rendered KaTeX with a compact header toggle (`公式` | `代码`);
 *   if KaTeX rejects the syntax, it silently falls back to highlighted source with no error banner.
 * - LaTeX documents containing math default to syntax-highlighted code with a compact toggle (`代码` | `预览`).
 */
@Composable
internal fun LatexCodeBlockView(
    lang: String,
    code: String,
    kind: LaTeXDocumentConverter.LatexCodeBlockKind,
    colors: AppColors,
    onPlanClick: ((uri: String, title: String) -> Unit)? = null,
    urlResolver: ((String) -> String)? = null,
    onImageClick: ((url: String) -> Unit)? = null,
    modifier: Modifier = Modifier
) {
    val isPureFormula = kind is LaTeXDocumentConverter.LatexCodeBlockKind.PureFormula
    val formulaLatex = (kind as? LaTeXDocumentConverter.LatexCodeBlockKind.PureFormula)?.latex.orEmpty()

    val clipboardManager = LocalClipboardManager.current
    val context = LocalContext.current
    val densityObj = LocalDensity.current
    val density = densityObj.density
    val haptic = rememberHaptic()
    val isExport = LocalShareExport.current
    val bodyScale = if (isExport) 1.0f else LocalMarkdownBodyScale.current
    val codeScale = if (isExport) 1.0f else LocalMarkdownCodeScale.current
    val effectiveFontScale = if (isExport) 1.0f else densityObj.fontScale.coerceIn(0.75f, 1.8f)
    val fontSizeSp = 15.5f * bodyScale * effectiveFontScale

    var viewMode by remember(code, isPureFormula) {
        mutableStateOf(if (isPureFormula) LatexBlockMode.RENDERED else LatexBlockMode.CODE)
    }
    var formulaFailed by remember(code, isPureFormula) { mutableStateOf(false) }
    var copied by remember { mutableStateOf(false) }

    var rendered by remember(formulaLatex, fontSizeSp, colors.isDark, isPureFormula) {
        mutableStateOf(
            if (isPureFormula && formulaLatex.isNotEmpty()) {
                KaTeXRenderEngine.cached(
                    latex = formulaLatex,
                    displayMode = true,
                    fontSizeSp = fontSizeSp,
                    isDark = colors.isDark
                )
            } else {
                null
            }
        )
    }

    if (isPureFormula && formulaLatex.isNotEmpty()) {
        LaunchedEffect(formulaLatex, fontSizeSp, colors.isDark, isExport) {
            if (isExport || rendered != null) return@LaunchedEffect
            val res = KaTeXRenderEngine.render(
                context = context,
                latex = formulaLatex,
                displayMode = true,
                fontSizeSp = fontSizeSp,
                density = density,
                isDark = colors.isDark
            )
            rendered = res
            if (res == null) {
                formulaFailed = true
                viewMode = LatexBlockMode.CODE
            }
        }
    }

    val shape = RoundedCornerShape(10.dp)
    val fileType = remember(lang) { FileIconResolver.resolve(lang.ifBlank { "latex" }) }

    Column(
        modifier = modifier
            .fillMaxWidth()
            .clip(shape)
            .background(colors.codeBlockBg)
            .border(0.8.dp, colors.border, shape)
            .animateContentSize(spring(dampingRatio = 0.85f))
    ) {
        DisableSelection {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .background(colors.surfaceVariant.copy(alpha = 0.6f))
                    .padding(horizontal = 12.dp, vertical = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Box(
                        modifier = Modifier
                            .size(7.dp)
                            .clip(CircleShape)
                            .background(fileType.color)
                    )
                    Text(
                        text = fileType.displayName,
                        color = fileType.color,
                        fontSize = 11.sp,
                        fontWeight = FontWeight.Bold,
                        fontFamily = FontFamily.Monospace,
                        modifier = Modifier.markdownMessageMenuSemantics()
                    )
                }

                if (!isExport) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        if (!(isPureFormula && formulaFailed)) {
                            val tabs = if (isPureFormula) {
                                listOf(
                                    LatexBlockMode.RENDERED to "公式".loc,
                                    LatexBlockMode.CODE to "代码".loc
                                )
                            } else {
                                listOf(
                                    LatexBlockMode.CODE to "代码".loc,
                                    LatexBlockMode.RENDERED to "预览".loc
                                )
                            }
                            Row(
                                modifier = Modifier
                                    .clip(RoundedCornerShape(7.dp))
                                    .background(colors.surface.copy(alpha = 0.6f))
                                    .padding(2.dp)
                            ) {
                                tabs.forEach { (mode, label) ->
                                    val isSelected = viewMode == mode
                                    Box(
                                        modifier = Modifier
                                            .clip(RoundedCornerShape(5.dp))
                                            .background(if (isSelected) colors.surfaceVariant else Color.Transparent)
                                            .clickable {
                                                haptic.light()
                                                viewMode = mode
                                            }
                                            .padding(horizontal = 8.dp, vertical = 3.dp),
                                        contentAlignment = Alignment.Center
                                    ) {
                                        Text(
                                            text = label,
                                            color = if (isSelected) colors.textPrimary else colors.textMuted,
                                            fontSize = 11.sp,
                                            fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Normal,
                                            maxLines = 1,
                                            softWrap = false
                                        )
                                    }
                                }
                            }
                        }

                        Row(
                            modifier = Modifier
                                .clip(RoundedCornerShape(6.dp))
                                .clickable {
                                    haptic.medium()
                                    clipboardManager.setText(AnnotatedString(code.trimEnd('\r', '\n')))
                                    copied = true
                                    Toast.makeText(context, "已复制到剪贴板".loc, Toast.LENGTH_SHORT).show()
                                }
                                .padding(horizontal = 6.dp, vertical = 3.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.dp)
                        ) {
                            Icon(
                                imageVector = if (copied) Icons.Default.Check else Icons.Default.ContentCopy,
                                contentDescription = "复制".loc,
                                tint = if (copied) colors.accentIndigo else colors.textSecondary,
                                modifier = Modifier.size(12.dp)
                            )
                            Text(
                                text = if (copied) "已复制".loc else "复制".loc,
                                color = if (copied) colors.accentIndigo else colors.textSecondary,
                                fontSize = 11.sp,
                                maxLines = 1,
                                softWrap = false
                            )
                        }
                    }
                }
            }
        }

        HorizontalDivider(color = colors.border.copy(alpha = 0.4f), thickness = 0.5.dp)

        if (viewMode == LatexBlockMode.RENDERED && !(isPureFormula && formulaFailed)) {
            if (isPureFormula) {
                DisableSelection {
                    BoxWithConstraints(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(vertical = 12.dp),
                        contentAlignment = Alignment.Center
                    ) {
                        val availWidthDp = (maxWidth - 28.dp).coerceAtLeast(1.dp)
                        val formula = rendered
                        if (formula != null) {
                            val colorFilter = if (formula.isMonochrome) ColorFilter.tint(colors.textPrimary) else null
                            val needsScroll = !isExport && formula.widthDp.dp > availWidthDp
                            if (needsScroll) {
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .horizontalScroll(rememberScrollState())
                                        .padding(horizontal = 14.dp),
                                    verticalAlignment = Alignment.CenterVertically
                                ) {
                                    Image(
                                        bitmap = formula.imageBitmap,
                                        contentDescription = null,
                                        contentScale = ContentScale.Fit,
                                        colorFilter = colorFilter,
                                        modifier = Modifier.size(
                                            width = formula.widthDp.dp,
                                            height = formula.heightDp.dp
                                        )
                                    )
                                }
                            } else {
                                Image(
                                    bitmap = formula.imageBitmap,
                                    contentDescription = null,
                                    contentScale = ContentScale.Fit,
                                    colorFilter = colorFilter,
                                    modifier = Modifier
                                        .padding(horizontal = 14.dp)
                                        .size(
                                            width = formula.widthDp.dp,
                                            height = formula.heightDp.dp
                                        )
                                )
                            }
                        } else {
                            val fallbackText = remember(formulaLatex) {
                                MathSymbolProcessor.cleanMathExpression(formulaLatex.replace("\\\\", "\n"))
                            }
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .horizontalScroll(rememberScrollState())
                                    .padding(horizontal = 14.dp),
                                contentAlignment = Alignment.Center
                            ) {
                                Text(
                                    text = fallbackText,
                                    color = colors.textPrimary,
                                    fontSize = (15.5f * bodyScale).sp,
                                    fontFamily = FontFamily.Serif,
                                    lineHeight = (22f * bodyScale).sp,
                                    textAlign = TextAlign.Center
                                )
                            }
                        }
                    }
                }
            } else {
                val previewMarkdown = remember(code) { LaTeXDocumentConverter.toMarkdown(code) }
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(12.dp)
                ) {
                    MarkdownContentView(
                        content = previewMarkdown,
                        onPlanClick = onPlanClick,
                        urlResolver = urlResolver,
                        onImageClick = onImageClick,
                        blockSpacing = 8.dp
                    )
                }
            }
        } else {
            val trimmedCode = remember(code) { code.trimEnd() }
            val isDark = colors.codeBlockBg.luminance() < 0.5f
            val effectiveLang = lang.ifBlank { "latex" }
            val syncHighlighted = remember(trimmedCode, effectiveLang, isDark, colors.themeId, isExport) {
                CodeSyntaxHighlighter.cachedHighlight(trimmedCode, effectiveLang, isDark, colors.useNord, colors.themeId)
                    ?: if (isExport || trimmedCode.length < CodeSyntaxHighlighter.ASYNC_HIGHLIGHT_CHAR_THRESHOLD) {
                        CodeSyntaxHighlighter.highlight(trimmedCode, effectiveLang, isDark, colors.useNord, colors.themeId)
                    } else {
                        null
                    }
            }
            var asyncHighlighted by remember(trimmedCode, effectiveLang, isDark, colors.themeId) {
                mutableStateOf<AnnotatedString?>(syncHighlighted)
            }
            LaunchedEffect(trimmedCode, effectiveLang, isDark, colors.themeId) {
                if (syncHighlighted != null) {
                    asyncHighlighted = syncHighlighted
                    return@LaunchedEffect
                }
                asyncHighlighted = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.Default) {
                    CodeSyntaxHighlighter.highlight(trimmedCode, effectiveLang, isDark, colors.useNord, colors.themeId)
                }
            }
            val highlighted = syncHighlighted ?: asyncHighlighted ?: remember(trimmedCode) { AnnotatedString(trimmedCode) }
            val codeLayoutRef = remember { TextLayoutRef() }
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .then(if (isExport) Modifier else Modifier.horizontalScroll(rememberScrollState()))
                    .padding(12.dp)
            ) {
                Text(
                    text = highlighted,
                    color = colors.textPrimary,
                    fontSize = (12.5f * codeScale).sp,
                    fontFamily = FontFamily.Monospace,
                    lineHeight = (18f * codeScale).sp,
                    modifier = Modifier.registerTextHit(codeLayoutRef),
                    onTextLayout = { codeLayoutRef.value = it }
                )
            }
        }
    }
}
