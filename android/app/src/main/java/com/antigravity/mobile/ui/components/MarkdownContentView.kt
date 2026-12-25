package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.loc
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.ui.draw.clip
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.text.selection.DisableSelection
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Modifier
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.*
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.antigravity.mobile.ui.theme.AntigravityTheme
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

private val CODE_LANG_WHITESPACE_REGEX = Regex("\\s+")
private const val ASYNC_PARSE_CHAR_THRESHOLD = 24_000
private const val ASYNC_PREVIEW_CHAR_LIMIT = 1_800
private const val PROGRESSIVE_MOUNT_BLOCK_THRESHOLD = 64
private const val PROGRESSIVE_MOUNT_MIN_CHARS = 32_000
private const val PROGRESSIVE_MOUNT_FORCE_CHARS = 48_000
private const val PROGRESSIVE_INITIAL_BLOCKS = 24
private const val PROGRESSIVE_STEP_BLOCKS = 12

internal fun shouldParseMarkdownAsync(
    contentLength: Int,
    isExport: Boolean,
    isStreaming: Boolean
): Boolean {
    if (isExport || isStreaming) return false
    return contentLength >= ASYNC_PARSE_CHAR_THRESHOLD
}

internal fun shouldProgressivelyMountMarkdownBlocks(
    blockCount: Int,
    contentLength: Int,
    isExport: Boolean,
    isStreaming: Boolean
): Boolean {
    if (isExport || isStreaming) return false
    // Keep ordinary structured chat reports (even 20-64 blocks) deterministic on frame 0 so
    // LazyColumn initial bottom alignment never lands on a truncated bubble and jumps later.
    // Reserve progressive frame-by-frame mounting strictly for extreme torture payloads.
    return contentLength >= PROGRESSIVE_MOUNT_FORCE_CHARS ||
        (blockCount > PROGRESSIVE_MOUNT_BLOCK_THRESHOLD && contentLength >= PROGRESSIVE_MOUNT_MIN_CHARS)
}

private fun quickPreviewMarkdownPrefix(content: String): String {
    if (content.length <= ASYNC_PREVIEW_CHAR_LIMIT) return content
    val cut = content.lastIndexOf('\n', ASYNC_PREVIEW_CHAR_LIMIT)
    return if (cut > 200) content.substring(0, cut) else content.substring(0, ASYNC_PREVIEW_CHAR_LIMIT)
}

/**
 * Android Jetpack Compose Markdown Content Renderer matching iOS MarkdownContentView 1:1.
 */
@Composable
fun MarkdownContentView(
    content: String,
    modifier: Modifier = Modifier,
    onPlanClick: ((uri: String, title: String) -> Unit)? = null,
    urlResolver: ((String) -> String)? = null,
    onImageClick: ((url: String) -> Unit)? = null,
    selectable: Boolean = LocalMarkdownSelectable.current,
    onLongPress: (() -> Unit)? = LocalMarkdownLongPress.current,
    blockSpacing: Dp = 10.dp,
    isStreaming: Boolean = false,
    onQuoteSelection: ((String) -> Unit)? = null,
    onSideQuestionSelection: ((String) -> Unit)? = null,
    onOpenMessageMenu: (() -> Unit)? = LocalMarkdownMessageMenuAction.current
) {
    val colors = AntigravityTheme.colors
    val isExport = LocalShareExport.current
    val context = LocalContext.current

    val syncBlocks = remember(content, isStreaming, isExport) {
        when {
            !shouldParseMarkdownAsync(content.length, isExport = isExport, isStreaming = isStreaming) ->
                MarkdownParser.parse(content, cacheResult = !isStreaming, isStreaming = isStreaming)
            else -> MarkdownParser.cachedParse(content)
        }
    }
    var asyncParsedBlocks by remember(content) { mutableStateOf<List<MarkdownBlock>?>(null) }
    LaunchedEffect(content, syncBlocks) {
        if (syncBlocks == null) {
            asyncParsedBlocks = withContext(Dispatchers.Default) {
                MarkdownParser.parse(content, cacheResult = true)
            }
        }
    }
    val blocks = syncBlocks ?: asyncParsedBlocks ?: remember(content) {
        MarkdownParser.parse(quickPreviewMarkdownPrefix(content), cacheResult = false)
    }

    val useProgressiveMount = shouldProgressivelyMountMarkdownBlocks(
        blockCount = blocks.size,
        contentLength = content.length,
        isExport = isExport,
        isStreaming = isStreaming
    )
    var mountedBlockCount by remember(blocks, useProgressiveMount) {
        mutableIntStateOf(if (useProgressiveMount) PROGRESSIVE_INITIAL_BLOCKS else blocks.size)
    }
    LaunchedEffect(blocks, useProgressiveMount) {
        if (!useProgressiveMount) return@LaunchedEffect
        var count = PROGRESSIVE_INITIAL_BLOCKS
        while (count < blocks.size) {
            withFrameNanos { }
            count = minOf(blocks.size, count + PROGRESSIVE_STEP_BLOCKS)
            mountedBlockCount = count
        }
    }
    val visibleBlockCount = if (useProgressiveMount) minOf(mountedBlockCount, blocks.size) else blocks.size

    // Do not eagerly prewarm the offscreen KaTeX WebView on mere '$' presence:
    // messages with currency/shell variables or formulas already cached in L1/L2 disk cache
    // should never spin up Chromium (~80-120 MB PSS). Actual L1+L2 misses warm the WebView
    // on demand inside KaTeXRenderEngine.render() while still coalescing into one Batch Atlas.

    val densityPx = LocalDensity.current.density
    val measuredWidthDpState = remember { mutableStateOf<Float?>(null) }
    val widthProvider = remember(measuredWidthDpState) { { measuredWidthDpState.value } }
    val inheritedDetailsOwnerId = LocalMarkdownDetailsOwnerId.current
    val fallbackDetailsOwnerId = rememberSaveable { java.util.UUID.randomUUID().toString() }
    val effectiveDetailsOwnerId = inheritedDetailsOwnerId ?: fallbackDetailsOwnerId

    val body: @Composable () -> Unit = {
    CompositionLocalProvider(
        LocalMarkdownAvailableWidthDp provides widthProvider,
        LocalMarkdownDetailsOwnerId provides effectiveDetailsOwnerId,
        LocalMarkdownMessageMenuAction provides onOpenMessageMenu
    ) {
    Column(
        modifier = modifier
            .fillMaxWidth()
            .onSizeChanged { sz ->
                if (sz.width > 0 && densityPx > 0f) {
                    val dpW = sz.width / densityPx
                    val prev = measuredWidthDpState.value
                    if (prev == null || kotlin.math.abs(prev - dpW) > 1f) {
                        measuredWidthDpState.value = dpW
                    }
                }
            },
        verticalArrangement = Arrangement.spacedBy(blockSpacing)
    ) {
        val lastBlock = blocks.lastOrNull()
        for (blockIdx in 0 until visibleBlockCount) {
            val block = blocks[blockIdx]
            key(block.id) {
            val isTrailingBlock = isStreaming && block === lastBlock
            CompositionLocalProvider(LocalMarkdownStreamingTail provides isTrailingBlock) {
            when (block) {
                is MarkdownBlock.Frontmatter -> {
                    FrontmatterCard(
                        rawContent = block.rawContent,
                        lineCount = block.lineCount,
                        colors = colors
                    )
                }

                is MarkdownBlock.Heading -> {
                    HeadingBlockView(
                        level = block.level,
                        text = block.text,
                        colors = colors,
                        onPlanClick = onPlanClick
                    )
                }

                is MarkdownBlock.Divider -> {
                    HorizontalDivider(
                        color = colors.border.copy(alpha = 0.5f),
                        thickness = 0.8.dp,
                        modifier = Modifier.padding(vertical = 4.dp)
                    )
                }

                is MarkdownBlock.CodeBlock -> {
                    val primaryLang = remember(block.lang) {
                        block.lang.trim().split(CODE_LANG_WHITESPACE_REGEX).firstOrNull()?.lowercase().orEmpty()
                    }
                    val isTrailingStreamingBlock = isStreaming && block === blocks.lastOrNull()
                    val cacheHighlight = !isTrailingStreamingBlock
                    if (isExport && (primaryLang == "mermaid" || primaryLang == "diagram")) {
                        ShareExportPlaceholder("Mermaid 图表，请在 App 中查看".loc)
                    } else if (primaryLang == "mermaid" || primaryLang == "diagram") {
                        if (!block.isClosed || isTrailingStreamingBlock) {
                            CodeBlockView(
                                lang = block.lang,
                                code = block.code,
                                colors = colors,
                                cacheHighlight = false,
                                isStreaming = true
                            )
                        } else {
                            MermaidDiagramView(
                                code = block.code,
                                colors = colors
                            )
                        }
                    } else if (primaryLang == "math" || primaryLang == "katex") {
                        val cls = remember(block.code) {
                            com.antigravity.mobile.data.service.LaTeXDocumentConverter.classifyLatexCodeBlock(block.code)
                        }
                        when (cls) {
                            is com.antigravity.mobile.data.service.LaTeXDocumentConverter.LatexCodeBlockKind.PureFormula -> {
                                MathBlockView(latex = cls.latex, colors = colors)
                            }
                            is com.antigravity.mobile.data.service.LaTeXDocumentConverter.LatexCodeBlockKind.DocumentWithMath -> {
                                if (isExport) {
                                    ShareExportPlaceholder("代码块（%d 行），请在 App 中查看".loc(block.code.trimEnd().lines().size))
                                } else {
                                    LatexCodeBlockView(
                                        lang = primaryLang,
                                        code = block.code,
                                        kind = cls,
                                        colors = colors,
                                        onPlanClick = onPlanClick,
                                        urlResolver = urlResolver,
                                        onImageClick = onImageClick
                                    )
                                }
                            }
                            else -> {
                                if (isExport) {
                                    ShareExportPlaceholder("代码块（%d 行），请在 App 中查看".loc(block.code.trimEnd().lines().size))
                                } else {
                                    CodeBlockView(
                                        lang = block.lang,
                                        code = block.code,
                                        colors = colors,
                                        cacheHighlight = cacheHighlight,
                                        isStreaming = isTrailingStreamingBlock
                                    )
                                }
                            }
                        }
                    } else if (primaryLang == "latex" || primaryLang == "tex") {
                        val cls = remember(block.code) {
                            com.antigravity.mobile.data.service.LaTeXDocumentConverter.classifyLatexCodeBlock(block.code)
                        }
                        when (cls) {
                            is com.antigravity.mobile.data.service.LaTeXDocumentConverter.LatexCodeBlockKind.PureFormula -> {
                                if (isExport) {
                                    MathBlockView(latex = cls.latex, colors = colors)
                                } else {
                                    LatexCodeBlockView(
                                        lang = primaryLang,
                                        code = block.code,
                                        kind = cls,
                                        colors = colors,
                                        onPlanClick = onPlanClick,
                                        urlResolver = urlResolver,
                                        onImageClick = onImageClick
                                    )
                                }
                            }
                            is com.antigravity.mobile.data.service.LaTeXDocumentConverter.LatexCodeBlockKind.DocumentWithMath -> {
                                if (isExport) {
                                    ShareExportPlaceholder("代码块（%d 行），请在 App 中查看".loc(block.code.trimEnd().lines().size))
                                } else {
                                    LatexCodeBlockView(
                                        lang = primaryLang,
                                        code = block.code,
                                        kind = cls,
                                        colors = colors,
                                        onPlanClick = onPlanClick,
                                        urlResolver = urlResolver,
                                        onImageClick = onImageClick
                                    )
                                }
                            }
                            else -> {
                                if (isExport) {
                                    ShareExportPlaceholder("代码块（%d 行），请在 App 中查看".loc(block.code.trimEnd().lines().size))
                                } else {
                                    CodeBlockView(
                                        lang = block.lang,
                                        code = block.code,
                                        colors = colors,
                                        cacheHighlight = cacheHighlight,
                                        isStreaming = isTrailingStreamingBlock
                                    )
                                }
                            }
                        }
                    } else if (isExport) {
                        ShareExportPlaceholder("代码块（%d 行），请在 App 中查看".loc(block.code.trimEnd().lines().size))
                    } else {
                        CodeBlockView(
                            lang = block.lang,
                            code = block.code,
                            colors = colors,
                            cacheHighlight = cacheHighlight,
                            isStreaming = isTrailingStreamingBlock
                        )
                    }
                }

                is MarkdownBlock.MathBlock -> {
                    MathBlockView(
                        latex = block.latex,
                        colors = colors
                    )
                }

                is MarkdownBlock.Table -> {
                    val columns = maxOf(block.headers.size, block.rows.maxOfOrNull { it.size } ?: 0)
                    if (isExport && (columns >= 4 || block.rows.size > 12)) {
                        ShareExportPlaceholder("表格（%1\$d 行 × %2\$d 列），请在 App 中查看".loc(block.rows.size, columns))
                    } else
                    DisableSelection {
                    TableBlockView(
                        headers = block.headers,
                        rows = block.rows,
                        alignments = block.alignments,
                        colors = colors,
                        onPlanClick = onPlanClick
                    )
                    }
                }

                is MarkdownBlock.BulletList -> {
                    BulletListBlockView(
                        items = block.items,
                        indents = block.indents,
                        colors = colors,
                        onPlanClick = onPlanClick
                    )
                }

                is MarkdownBlock.OrderedList -> {
                    OrderedListBlockView(
                        startIndex = block.startIndex,
                        items = block.items,
                        colors = colors,
                        onPlanClick = onPlanClick
                    )
                }

                is MarkdownBlock.Alert -> {
                    AlertBlockView(
                        type = block.type,
                        content = block.content,
                        colors = colors,
                        scopeId = block.id,
                        onPlanClick = onPlanClick,
                        urlResolver = urlResolver,
                        onImageClick = onImageClick
                    )
                }

                is MarkdownBlock.Blockquote -> {
                    BlockquoteBlockView(
                        content = block.content,
                        colors = colors,
                        scopeId = block.id,
                        onPlanClick = onPlanClick,
                        urlResolver = urlResolver,
                        onImageClick = onImageClick
                    )
                }

                is MarkdownBlock.Details -> {
                    DetailsBlockView(
                        blockId = block.id,
                        summary = block.summary,
                        content = block.content,
                        defaultOpen = block.isOpen,
                        colors = colors,
                        isStreaming = isTrailingBlock,
                        onPlanClick = onPlanClick,
                        urlResolver = urlResolver,
                        onImageClick = onImageClick
                    )
                }

                is MarkdownBlock.Paragraph -> {
                    ParagraphBlockView(
                        text = block.text,
                        colors = colors,
                        onPlanClick = onPlanClick
                    )
                }

                is MarkdownBlock.Image -> {
                    MarkdownImageView(
                        alt = block.alt,
                        url = block.url,
                        colors = colors,
                        urlResolver = urlResolver,
                        onImageClick = onImageClick
                    )
                }

                is MarkdownBlock.AgentEmbed -> {
                    if (isExport) {
                        ShareExportPlaceholder("交互内容，请在 App 中查看".loc)
                    } else {
                        AgentEmbedView(
                            src = block.src,
                            colors = colors,
                            urlResolver = urlResolver
                        )
                    }
                }

                is MarkdownBlock.PluginCard -> {
                    if (isExport) {
                        ShareExportPlaceholder("推荐插件：%s，请在 App 中查看".loc(block.pluginId))
                    } else {
                        PluginCardBlockView(
                            pluginId = block.pluginId,
                            colors = colors
                        )
                    }
                }

                is MarkdownBlock.AutomationCard -> {
                    if (isExport) {
                        ShareExportPlaceholder("${"定时自动化".loc}：${block.sidecarId}")
                    } else {
                        AutomationCardBlockView(
                            sidecarId = block.sidecarId,
                            colors = colors
                        )
                    }
                }

                is MarkdownBlock.Carousel -> {
                    if (isExport) {
                        ShareExportPlaceholder("图片轮播（%d 张），请在 App 中查看".loc(block.slides.size))
                    } else {
                        CarouselBlockView(
                            slides = block.slides,
                            colors = colors,
                            onPlanClick = onPlanClick,
                            urlResolver = urlResolver,
                            onImageClick = onImageClick
                        )
                    }
                }
            }
            }
            }
        }
    }
    }
    }

    val alreadyInsideSelection = LocalInsideSelectionContainer.current
    val shouldWrapSelection = selectable && !isExport && !alreadyInsideSelection

    CompositionLocalProvider(
        LocalMarkdownSelectable provides selectable,
        LocalMarkdownLongPress provides onLongPress
    ) {
        if (shouldWrapSelection) {
            WithCleanCopyToolbar(
                rawMarkdown = content,
                onQuote = onQuoteSelection,
                onSideQuestion = onSideQuestionSelection
            ) {
                SelectionContainer {
                    CompositionLocalProvider(LocalInsideSelectionContainer provides true) {
                        body()
                    }
                }
            }
        } else {
            body()
        }
    }
}

/** 长图导出时，WebView / 交互类块无法离屏绘制，用占位提示代替。 */
@Composable
private fun ShareExportPlaceholder(text: String) {
    val colors = AntigravityTheme.colors
    androidx.compose.material3.Text(
        text = text,
        color = colors.textSecondary,
        fontSize = androidx.compose.ui.unit.TextUnit(12f, androidx.compose.ui.unit.TextUnitType.Sp),
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(10.dp))
            .background(colors.surfaceVariant.copy(alpha = 0.5f))
            .padding(10.dp)
    )
}
