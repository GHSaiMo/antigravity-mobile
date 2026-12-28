package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.loc
import android.content.Intent
import android.net.Uri
import android.widget.Toast
import java.net.URLDecoder
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.InlineTextContent
import androidx.compose.foundation.text.appendInlineContent
import androidx.compose.foundation.text.selection.DisableSelection
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.filled.Check
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.RoundRect
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ColorFilter
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.semantics.CustomAccessibilityAction
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.customActions
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.*
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.Placeholder
import androidx.compose.ui.text.PlaceholderVerticalAlign
import androidx.compose.ui.text.TextLayoutResult
import com.antigravity.mobile.data.service.FileIconResolver
import androidx.compose.ui.unit.TextUnit
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import coil.compose.AsyncImage
import coil.request.ImageRequest
import com.antigravity.mobile.data.service.MathSymbolProcessor
import com.antigravity.mobile.ui.theme.AppColors
import com.antigravity.mobile.ui.util.rememberHaptic
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope

@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun ParagraphBlockView(
    text: String,
    colors: AppColors,
    onPlanClick: ((String, String) -> Unit)?
) {
    val cleanText = replaceHtmlBreaks(text).trim()
    val segments = remember(cleanText) { parsePlanSegments(cleanText) }

    val bodyScale = if (LocalShareExport.current) 1.0f else LocalMarkdownBodyScale.current
    val scaledBaseSize = (15f * bodyScale).sp
    if (segments.size <= 1 && segments.firstOrNull() !is PlanSegment.PlanButton) {
        RichTextRenderer(
            text = cleanText,
            colors = colors,
            baseFontSize = scaledBaseSize,
            onPlanClick = onPlanClick
        )
    } else {
        FlowRow(
            horizontalArrangement = Arrangement.spacedBy(4.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            segments.forEach { segment ->
                when (segment) {
                    is PlanSegment.Text -> {
                        val trimmed = segment.content.trim()
                        if (trimmed.isNotEmpty()) {
                            RichTextRenderer(
                                text = trimmed,
                                colors = colors,
                                baseFontSize = scaledBaseSize,
                                onPlanClick = onPlanClick
                            )
                        }
                    }
                    is PlanSegment.PlanButton -> {
                        PlanButtonView(
                            title = segment.title,
                            uri = segment.uri,
                            colors = colors,
                            onClick = {
                                onPlanClick?.invoke(segment.uri, segment.title)
                            },
                            modifier = Modifier.markdownMessageMenuSemantics()
                        )
                    }
                }
            }
        }
    }
}

@Composable
fun FileIconSvgView(
    iconName: String,
    modifier: Modifier = Modifier
) {
    val context = LocalContext.current
    val request = remember(context, iconName) {
        ImageRequest.Builder(context)
            .data("file:///android_asset/file_icons/$iconName.svg")
            .decoderFactory(coil.decode.SvgDecoder.Factory())
            .crossfade(false)
            .build()
    }
    AsyncImage(
        model = request,
        contentDescription = null,
        modifier = modifier,
        contentScale = ContentScale.Fit
    )
}

internal data class RichTextRenderData(
    val annotatedString: AnnotatedString,
    val inlineContent: Map<String, InlineTextContent>
)

/**
 * Bounded process-wide LRU cache for inline Markdown [RichTextRenderData] (text blocks without
 * inline KaTeX bitmap formulas), eliminating redundant regex/path/URL/AnnotatedString rebuilding
 * when `LazyColumn` recycles chat rows during scroll.
 */
internal object RichTextRenderCache {
    private const val MAX_ENTRIES = 512
    private const val MAX_CACHED_TEXT_LEN = 16_384
    private val map = object : LinkedHashMap<String, RichTextRenderData>(MAX_ENTRIES, 0.75f, true) {
        override fun removeEldestEntry(eldest: MutableMap.MutableEntry<String, RichTextRenderData>?): Boolean {
            return size > MAX_ENTRIES
        }
    }

    internal fun buildKey(
        rawText: String,
        colors: AppColors,
        baseFontSize: TextUnit,
        baseFontWeight: FontWeight
    ): String {
        val darkBit = if (colors.isDark) 1 else 0
        val rtlBit = if (com.antigravity.mobile.ui.util.L10n.isRtl) 1 else 0
        return "$darkBit|$rtlBit|${colors.themeId}|${colors.accentBlue.value}|${baseFontSize.value}|${baseFontWeight.weight}|$rawText"
    }

    internal fun isCacheable(rawText: String, inlineMathImages: Map<String, RenderedMathFormula>): Boolean {
        return inlineMathImages.isEmpty() &&
            rawText.length <= MAX_CACHED_TEXT_LEN &&
            !rawText.contains("MEDIA:")
    }

    fun getOrCompute(
        rawText: String,
        colors: AppColors,
        baseFontSize: TextUnit,
        baseFontWeight: FontWeight,
        inlineMathImages: Map<String, RenderedMathFormula>,
        fontScale: Float,
        mathFontSizeDp: Float = baseFontSize.value,
        maxInlineWidthDp: Float? = null,
        cacheResult: Boolean
    ): RichTextRenderData {
        if (!isCacheable(rawText, inlineMathImages)) {
            return buildRichTextRenderData(
                rawText = rawText,
                colors = colors,
                baseFontSize = baseFontSize,
                baseFontWeight = baseFontWeight,
                inlineMathImages = inlineMathImages,
                fontScale = fontScale,
                mathFontSizeDp = mathFontSizeDp,
                maxInlineWidthDp = maxInlineWidthDp
            )
        }
        val key = buildKey(rawText, colors, baseFontSize, baseFontWeight)
        synchronized(map) {
            map[key]?.let { return it }
        }
        val computed = buildRichTextRenderData(
            rawText = rawText,
            colors = colors,
            baseFontSize = baseFontSize,
            baseFontWeight = baseFontWeight,
            inlineMathImages = inlineMathImages,
            fontScale = fontScale,
            mathFontSizeDp = mathFontSizeDp,
            maxInlineWidthDp = maxInlineWidthDp
        )
        if (cacheResult && computed.inlineContent.keys.none { it.startsWith("math_") }) {
            synchronized(map) {
                map[key] = computed
            }
        }
        return computed
    }

    fun trimMemory() {
        synchronized(map) { map.clear() }
    }

    internal fun sizeForTest(): Int = synchronized(map) { map.size }
}

internal const val MAX_DIRECT_LINK_CUSTOM_ACTIONS = 16

internal data class RichTextAccessibleLink(
    val url: String,
    val label: String?,
    val decodedTitle: String,
    val displayLabel: String,
    val isExternalWeb: Boolean,
    val start: Int,
    val end: Int
)

internal data class AccessibleLinkCustomActionEntry(
    val label: String,
    val link: RichTextAccessibleLink
)

internal fun decodeLinkTitlePreservingPlus(rawTitle: String): String {
    if (!rawTitle.contains('%')) return rawTitle
    return runCatching {
        URLDecoder.decode(rawTitle.replace("+", "%2B"), "UTF-8")
    }.getOrDefault(rawTitle)
}

internal fun formatRichTextLinkActionLabel(
    openPrefix: String,
    fallbackOpenLinkLabel: String,
    displayLabel: String
): String {
    val normalized = displayLabel.replace('\r', ' ').replace('\n', ' ').trim()
    if (normalized.isEmpty()) return fallbackOpenLinkLabel
    val compact = if (normalized.length > 64) normalized.take(63) + "…" else normalized
    val trimmedPrefix = openPrefix.trim()
    return if (trimmedPrefix.isEmpty() || compact.startsWith(trimmedPrefix, ignoreCase = true)) {
        compact
    } else {
        "$trimmedPrefix $compact"
    }
}

private fun resolveLinkDisambiguationHint(link: RichTextAccessibleLink): String {
    val rawHint = if (link.isExternalWeb) {
        extractDisplayHost(canonicalWebUrlString(link.url))
    } else {
        FileIconResolver.extractFileNameFromUri(link.url).ifBlank { link.url }
    }.replace('\r', ' ').replace('\n', ' ').trim()
    return if (rawHint.length > 36) rawHint.take(35) + "…" else rawHint
}

/**
 * Builds unique, bounded [CustomAccessibilityAction] labels for multi-link text blocks.
 * - Caps direct custom actions to [maxCount] (strictly below Compose 1.7's 32-action limit per node,
 *   leaving room for the sibling "More actions" item). Remaining links stay reachable via double-tap
 *   -> [AccessibleLinkPickerDialog].
 * - Disambiguates duplicate labels and collisions with [reservedLabels] so Compose's label-keyed
 *   custom-action registry never invokes the wrong link.
 */
internal fun buildAccessibleLinkCustomActionEntries(
    links: List<RichTextAccessibleLink>,
    openPrefix: String,
    fallbackOpenLinkLabel: String,
    reservedLabels: Set<String> = emptySet(),
    maxCount: Int = MAX_DIRECT_LINK_CUSTOM_ACTIONS
): List<AccessibleLinkCustomActionEntry> {
    if (links.isEmpty() || maxCount <= 0) return emptyList()
    val capped = links.take(maxCount)
    val baseLabels = capped.map { link ->
        formatRichTextLinkActionLabel(
            openPrefix = openPrefix,
            fallbackOpenLinkLabel = fallbackOpenLinkLabel,
            displayLabel = link.displayLabel
        )
    }
    val baseCounts = HashMap<String, Int>(capped.size)
    for (label in baseLabels) {
        baseCounts[label] = (baseCounts[label] ?: 0) + 1
    }
    val usedLabels = HashSet<String>(reservedLabels.size + capped.size).apply {
        addAll(reservedLabels)
    }
    val result = ArrayList<AccessibleLinkCustomActionEntry>(capped.size)
    for (i in capped.indices) {
        val link = capped[i]
        val base = baseLabels[i]
        val needsDisambiguation = (baseCounts[base] ?: 0) > 1 || base in usedLabels
        var candidate = base
        if (needsDisambiguation) {
            val hint = resolveLinkDisambiguationHint(link)
            if (hint.isNotEmpty() && !hint.equals(link.displayLabel, ignoreCase = true)) {
                candidate = "$base ($hint)"
            }
            if (candidate in usedLabels) {
                var suffix = 2
                val stem = candidate
                while ("$stem (#$suffix)" in usedLabels) {
                    suffix++
                }
                candidate = "$stem (#$suffix)"
            }
        }
        usedLabels.add(candidate)
        result.add(AccessibleLinkCustomActionEntry(label = candidate, link = link))
    }
    return result
}

private fun resolveRichTextAccessibleLink(
    annotatedString: AnnotatedString,
    urlAnnotation: AnnotatedString.Range<String>,
    hasPlanClick: Boolean,
    canResolveSidecarFallback: (String) -> Boolean
): RichTextAccessibleLink? {
    val url = urlAnnotation.item
    if (UNSAFE_LINK_SCHEME_REGEX.containsMatchIn(url)) return null

    val titleAnnotations = annotatedString.getStringAnnotations(
        tag = "URL_TITLE",
        start = urlAnnotation.start,
        end = urlAnnotation.end
    )
    val titleAnnotation = titleAnnotations.firstOrNull {
        it.start == urlAnnotation.start && it.end == urlAnnotation.end
    } ?: titleAnnotations.firstOrNull()
    val linkLabel = titleAnnotation?.item?.trim()?.takeIf { it.isNotEmpty() }
    val rawTitle = linkLabel ?: url.substringAfterLast('/')
    val decodedTitle = decodeLinkTitlePreservingPlus(rawTitle)

    val isExternalWeb = isExternalWebUrl(url)
    val isActionable = if (isExternalWeb) {
        isSafeExternalHttpUrl(canonicalWebUrlString(url))
    } else if (url.startsWith("conversation://", ignoreCase = true)) {
        hasPlanClick
    } else {
        // Script and code files do not need to be accessible (safety filter).
        // Only inspect decodedTitle when the URL itself has no filename segment, so descriptive
        // link labels mentioning a source filename don't block opening .html / .md / .pdf targets.
        val urlHasFileName = FileIconResolver.extractFileNameFromUri(url).isNotEmpty()
        val isBlocked = FileIconResolver.isBlockedExecutableFile(url) ||
            (!urlHasFileName && FileIconResolver.isBlockedExecutableFile(decodedTitle))
        if (isBlocked) {
            false
        } else if (url.startsWith("sidecar://", ignoreCase = true)) {
            hasPlanClick || canResolveSidecarFallback(url)
        } else if (hasPlanClick && FileIconResolver.isAccessibleDocument(url)) {
            true
        } else if (isSafeExternalHttpUrl(url)) {
            true
        } else {
            hasPlanClick && !FileIconResolver.isScriptFile(url)
        }
    }
    if (!isActionable) return null

    val displayLabel = decodedTitle.trim().ifEmpty {
        if (isExternalWeb) extractDisplayHost(canonicalWebUrlString(url)) else url.trim()
    }
    return RichTextAccessibleLink(
        url = url,
        label = linkLabel,
        decodedTitle = decodedTitle,
        displayLabel = displayLabel,
        isExternalWeb = isExternalWeb,
        start = urlAnnotation.start,
        end = urlAnnotation.end
    )
}

internal fun extractActionableRichTextLinks(
    annotatedString: AnnotatedString,
    hasPlanClick: Boolean,
    canResolveSidecarFallback: (String) -> Boolean = { false }
): List<RichTextAccessibleLink> {
    if (annotatedString.isEmpty()) return emptyList()
    val urlAnnotations = annotatedString.getStringAnnotations(
        tag = "URL",
        start = 0,
        end = annotatedString.length
    )
    if (urlAnnotations.isEmpty()) return emptyList()

    val seenUrls = HashSet<String>(urlAnnotations.size)
    val result = ArrayList<RichTextAccessibleLink>(urlAnnotations.size)
    for (ann in urlAnnotations.sortedBy { it.start }) {
        val resolved = resolveRichTextAccessibleLink(
            annotatedString = annotatedString,
            urlAnnotation = ann,
            hasPlanClick = hasPlanClick,
            canResolveSidecarFallback = canResolveSidecarFallback
        ) ?: continue
        val dedupeKey = if (resolved.isExternalWeb) {
            canonicalWebUrlString(resolved.url).trim()
        } else {
            resolved.url.trim()
        }
        if (seenUrls.add(dedupeKey)) {
            result.add(resolved)
        }
    }
    return result
}

internal fun resolveAccessibleLinkPickerSubtitle(
    link: RichTextAccessibleLink,
    hasDuplicateDisplayLabel: Boolean
): String? {
    val primary = if (link.isExternalWeb) {
        extractDisplayHost(canonicalWebUrlString(link.url))
    } else {
        FileIconResolver.extractFileNameFromUri(link.url).ifBlank { link.url }
    }.replace('\r', ' ').replace('\n', ' ').trim()

    if (!hasDuplicateDisplayLabel) {
        return primary.takeIf { it.isNotEmpty() && !it.equals(link.displayLabel, ignoreCase = true) }
    }

    val detailed = if (link.isExternalWeb) {
        val canonical = canonicalWebUrlString(link.url).trim()
        val host = extractDisplayHost(canonical)
        val afterScheme = canonical.substringAfter("://", "")
        val pathIdx = afterScheme.indexOfAny(charArrayOf('/', '?', '#'))
        val suffix = if (pathIdx >= 0) afterScheme.substring(pathIdx) else ""
        if (suffix.isNotEmpty() && suffix != "/") "$host$suffix" else host
    } else {
        val cleanRaw = FileIconResolver.extractCleanFilePath(link.url)
        val clean = (if (cleanRaw.startsWith("file://", ignoreCase = true)) cleanRaw.substring(7) else cleanRaw)
            .replace('\\', '/')
            .trimEnd('/')
        val segments = clean.split('/').filter { it.isNotEmpty() }
        if (segments.size >= 2) {
            val parent = decodeLinkTitlePreservingPlus(segments[segments.size - 2])
            val leaf = decodeLinkTitlePreservingPlus(segments.last())
            "$parent/$leaf"
        } else {
            decodeLinkTitlePreservingPlus(clean).ifBlank { link.url }
        }
    }.replace('\r', ' ').replace('\n', ' ').trim()

    if (detailed.isNotEmpty() && !detailed.equals(link.displayLabel, ignoreCase = true)) {
        return detailed
    }
    return primary.takeIf { it.isNotEmpty() && !it.equals(link.displayLabel, ignoreCase = true) }
}

@Composable
internal fun AccessibleLinkPickerDialog(
    links: List<RichTextAccessibleLink>,
    colors: AppColors,
    onSelect: (RichTextAccessibleLink) -> Unit,
    onDismiss: () -> Unit
) {
    val duplicateDisplayLabels = remember(links) {
        val counts = HashMap<String, Int>(links.size)
        for (link in links) {
            val key = link.displayLabel.trim().lowercase(java.util.Locale.ROOT)
            counts[key] = (counts[key] ?: 0) + 1
        }
        counts.filterValues { it > 1 }.keys
    }
    DisableSelection {
        AlertDialog(
            onDismissRequest = onDismiss,
            containerColor = colors.surface,
            titleContentColor = colors.textPrimary,
            textContentColor = colors.textPrimary,
            title = {
                Text(
                    text = "打开链接".loc,
                    fontSize = 17.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = colors.textPrimary
                )
            },
            text = {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(max = 360.dp)
                        .verticalScroll(rememberScrollState()),
                    verticalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    links.forEach { link ->
                        val hasDuplicate = link.displayLabel.trim().lowercase(java.util.Locale.ROOT) in duplicateDisplayLabels
                        val subtitle = remember(link, hasDuplicate) {
                            resolveAccessibleLinkPickerSubtitle(link, hasDuplicate)
                        }
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .heightIn(min = 48.dp)
                                .clip(RoundedCornerShape(10.dp))
                                .background(colors.surfaceVariant.copy(alpha = 0.65f))
                                .clickable(role = Role.Button) {
                                    onDismiss()
                                    onSelect(link)
                                }
                                .padding(horizontal = 12.dp, vertical = 10.dp),
                            verticalArrangement = Arrangement.spacedBy(2.dp, Alignment.CenterVertically)
                        ) {
                            Text(
                                text = link.displayLabel,
                                color = colors.accentBlue,
                                fontSize = 14.sp,
                                fontWeight = FontWeight.Medium,
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis
                            )
                            if (subtitle != null) {
                                Text(
                                    text = subtitle,
                                    color = colors.textSecondary,
                                    fontSize = 12.sp,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                        }
                    }
                }
            },
            confirmButton = {
                TextButton(onClick = onDismiss) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            }
        )
    }
}

/**
 * Parses and renders inline markdown formatting:
 * - Bold: `**text**` or `__text__`
 * - Italic: `*text*` or `_text_`
 * - Inline code: `` `code` `` in Desktop Amber (#E5C07B dark / #D97706 light)
 * - Links: `[text](url)` with inline file icon SVG, compact monospace font, and script filtering
 * - LaTeX Arrows: `\to` -> `→`, etc.
 */
@Composable
internal fun RichTextRenderer(
    text: String,
    colors: AppColors,
    baseFontSize: TextUnit = 15.sp,
    baseFontWeight: FontWeight = FontWeight.Normal,
    onPlanClick: ((String, String) -> Unit)? = null,
    interactive: Boolean = true,
    isHeading: Boolean = false
) {
    val context = LocalContext.current
    val density = LocalDensity.current
    val focusManager = LocalFocusManager.current
    val haptic = LocalHapticFeedback.current
    val hapticManager = rememberHaptic()
    val clipboardManager = LocalClipboardManager.current
    val latestTextCallbacks by rememberUpdatedState(LocalTextInteractionCallbacks.current)
    val latestOnPlanClick by rememberUpdatedState(onPlanClick)
    val pillEdgeSlopPx = with(density) { 6.dp.toPx() }
    val isSelectable = LocalMarkdownSelectable.current
    val isExport = LocalShareExport.current
    val onLongPress = if (isSelectable) null else LocalMarkdownLongPress.current
    val messageMenuAction = LocalMarkdownMessageMenuAction.current

    val effectiveFontScale = if (isExport) 1.0f else density.fontScale.coerceIn(0.75f, 1.8f)
    val mathFontSizeDp = baseFontSize.value * effectiveFontScale
    val availableWidthProvider = LocalMarkdownAvailableWidthDp.current
    val complexFormulas = remember(text) { MathSymbolProcessor.complexInlineFormulas(text) }
    var inlineMathMap by remember(text, mathFontSizeDp, colors.isDark) {
        val initial: Map<String, RenderedMathFormula> = if (complexFormulas.isEmpty()) {
            emptyMap()
        } else {
            buildMap {
                for ((latex, isDisplay) in complexFormulas) {
                    val hit = KaTeXRenderEngine.cached(
                        latex = latex,
                        displayMode = isDisplay,
                        fontSizeSp = mathFontSizeDp,
                        isDark = colors.isDark
                    )
                    if (hit != null) {
                        put(KaTeXRenderEngine.cacheKey(latex, isDisplay, mathFontSizeDp, colors.isDark), hit)
                    }
                }
            }
        }
        mutableStateOf(initial)
    }

    if (complexFormulas.isNotEmpty() && !isExport) {
        LaunchedEffect(text, mathFontSizeDp, colors.isDark) {
            val updated = inlineMathMap.toMutableMap()
            val uncached = LinkedHashMap<String, Pair<String, Boolean>>()
            var changed = false
            for ((latex, isDisplay) in complexFormulas) {
                val key = KaTeXRenderEngine.cacheKey(latex, isDisplay, mathFontSizeDp, colors.isDark)
                if (updated.containsKey(key) || uncached.containsKey(key)) continue
                val hit = KaTeXRenderEngine.cached(
                    latex = latex,
                    displayMode = isDisplay,
                    fontSizeSp = mathFontSizeDp,
                    isDark = colors.isDark
                )
                if (hit != null) {
                    updated[key] = hit
                    changed = true
                } else {
                    uncached[key] = latex to isDisplay
                }
            }
            if (uncached.isNotEmpty()) {
                val diskHits = KaTeXRenderEngine.loadFromDiskCacheBatch(
                    context = context,
                    items = uncached.values.toList(),
                    fontSizeSp = mathFontSizeDp,
                    isDark = colors.isDark
                )
                if (diskHits.isNotEmpty()) {
                    for ((key, formula) in diskHits) {
                        updated[key] = formula
                        uncached.remove(key)
                        changed = true
                    }
                }
            }
            if (changed) {
                inlineMathMap = updated.toMap()
            }
            if (uncached.isEmpty()) return@LaunchedEffect

            // Submit all uncached inline formulas concurrently so KaTeXRenderEngine coalesces
            // them into a single Batch Atlas render instead of serializing one by one.
            val renderedBatch = coroutineScope {
                uncached.entries.map { (key, item) ->
                    async {
                        key to KaTeXRenderEngine.render(
                            context = context,
                            latex = item.first,
                            displayMode = item.second,
                            fontSizeSp = mathFontSizeDp,
                            density = density.density,
                            isDark = colors.isDark
                        )
                    }
                }.awaitAll()
            }
            var newlyRendered = false
            for ((key, rendered) in renderedBatch) {
                if (rendered != null) {
                    updated[key] = rendered
                    newlyRendered = true
                }
            }
            if (newlyRendered) {
                inlineMathMap = updated.toMap()
            }
        }
    }

    val isStreamingTail = LocalMarkdownStreamingTail.current
    // Defer reading measured width state unless inline KaTeX math bitmaps are present so standard
    // text-only bubbles do not double-compose when MarkdownContentView measures its initial width.
    val availableWidthDp = if (inlineMathMap.isEmpty()) {
        0f
    } else {
        availableWidthProvider()
            ?: (LocalConfiguration.current.screenWidthDp - 44).coerceAtLeast(160).toFloat()
    }
    val renderData = remember(text, colors, baseFontSize, baseFontWeight, inlineMathMap, density.fontScale, mathFontSizeDp, availableWidthDp, isStreamingTail) {
        RichTextRenderCache.getOrCompute(
            rawText = text,
            colors = colors,
            baseFontSize = baseFontSize,
            baseFontWeight = baseFontWeight,
            inlineMathImages = inlineMathMap,
            fontScale = density.fontScale,
            mathFontSizeDp = mathFontSizeDp,
            maxInlineWidthDp = availableWidthDp,
            cacheResult = !isStreamingTail
        )
    }

    val layoutRef = remember { TextLayoutRef() }
    val inlineCodeRanges = remember(renderData.annotatedString) {
        renderData.annotatedString.getStringAnnotations(
            tag = INLINE_CODE_ANNOTATION_TAG,
            start = 0,
            end = renderData.annotatedString.length
        )
    }
    val hasPlanClick = onPlanClick != null
    val actionableLinks = remember(
        renderData.annotatedString,
        hasPlanClick,
        interactive,
        isExport
    ) {
        if (!interactive || isExport) {
            emptyList()
        } else {
            extractActionableRichTextLinks(
                annotatedString = renderData.annotatedString,
                hasPlanClick = hasPlanClick,
                canResolveSidecarFallback = { url -> resolveSidecarGatewayUrl(url) != null }
            )
        }
    }
    var showLinkPickerDialog by remember(actionableLinks) { mutableStateOf(false) }

    fun openRichTextLink(link: RichTextAccessibleLink) {
        val url = link.url
        val decodedTitle = link.decodedTitle
        if (link.isExternalWeb) {
            val canonicalUrl = canonicalWebUrlString(url)
            if (!isSafeExternalHttpUrl(canonicalUrl)) return
            val onExternalTap = latestTextCallbacks.onExternalLinkTapped
            if (onExternalTap != null) {
                hapticManager.light()
                onExternalTap(PendingExternalLinkAction(url = canonicalUrl, label = link.label))
            } else {
                try {
                    val intent = Intent(Intent.ACTION_VIEW, Uri.parse(canonicalUrl)).apply {
                        flags = Intent.FLAG_ACTIVITY_NEW_TASK
                    }
                    context.startActivity(intent)
                } catch (_: Exception) {
                    latestOnPlanClick?.invoke(canonicalUrl, decodedTitle)
                }
            }
            return
        }

        val planClick = latestOnPlanClick
        if (url.startsWith("conversation://", ignoreCase = true)) {
            planClick?.invoke(url, decodedTitle)
            return
        }

        if (url.startsWith("sidecar://", ignoreCase = true)) {
            if (planClick != null) {
                planClick(url, decodedTitle)
            } else {
                val resolved = resolveSidecarGatewayUrl(url)
                if (resolved != null) {
                    try {
                        val intent = Intent(Intent.ACTION_VIEW, Uri.parse(resolved)).apply {
                            flags = Intent.FLAG_ACTIVITY_NEW_TASK
                        }
                        context.startActivity(intent)
                    } catch (_: Exception) {}
                }
            }
        } else if (planClick != null && FileIconResolver.isAccessibleDocument(url)) {
            planClick(url, decodedTitle)
        } else if (isSafeExternalHttpUrl(url)) {
            try {
                val intent = Intent(Intent.ACTION_VIEW, Uri.parse(url)).apply {
                    flags = Intent.FLAG_ACTIVITY_NEW_TASK
                }
                context.startActivity(intent)
            } catch (_: Exception) {
                planClick?.invoke(url, decodedTitle)
            }
        } else if (planClick != null && !FileIconResolver.isScriptFile(url)) {
            planClick(url, decodedTitle)
        }
    }

    Text(
        text = renderData.annotatedString,
        modifier = Modifier
            .then(
                if (inlineCodeRanges.isNotEmpty()) {
                    Modifier.drawWithCache {
                        val pillBgColor = if (colors.isDark) {
                            colors.textPrimary.copy(alpha = 0.11f)
                        } else {
                            colors.textPrimary.copy(alpha = 0.065f)
                        }
                        val pillBorderColor = if (colors.isDark) {
                            colors.textPrimary.copy(alpha = 0.09f)
                        } else {
                            colors.textPrimary.copy(alpha = 0.07f)
                        }
                        val hPadPx = 3.5.dp.toPx()
                        val wrapContPadPx = 2.5.dp.toPx()
                        val maxCornerRadiusPx = 4.8.dp.toPx()
                        val stroke = Stroke(width = 0.5.dp.toPx())
                        val codeSizePx = (baseFontSize.value * 0.88f).sp.toPx()
                        val minLineMarginPx = 1.0.dp.toPx()
                        val annotated = renderData.annotatedString
                        val ranges = inlineCodeRanges

                        var cachedForLayout: TextLayoutResult? = null
                        var cachedPaths: List<Path> = emptyList()

                        fun buildPaths(layout: TextLayoutResult): List<Path> {
                            val textLen = annotated.length
                            if (textLen == 0) return emptyList()
                            val paths = ArrayList<Path>(ranges.size)
                            for (ann in ranges) {
                                val spanStart = ann.start.coerceIn(0, textLen - 1)
                                val spanEndExclusive = ann.end.coerceIn(spanStart + 1, textLen)
                                val lastCharIndex = spanEndExclusive - 1

                                val startLine = layout.getLineForOffset(spanStart)
                                val endLine = layout.getLineForOffset(lastCharIndex)

                                for (line in startLine..endLine) {
                                    val lineStartOffset = layout.getLineStart(line)
                                    val lineEndOffset = layout.getLineEnd(line, visibleEnd = true)
                                    val segStart = maxOf(spanStart, lineStartOffset)
                                    val segEndExclusive = minOf(spanEndExclusive, lineEndOffset)
                                    if (segEndExclusive <= segStart) continue

                                    var segLeft = Float.POSITIVE_INFINITY
                                    var segRight = Float.NEGATIVE_INFINITY
                                    for (charIdx in segStart until segEndExclusive) {
                                        val box = layout.getBoundingBox(charIdx)
                                        if (box.right > box.left) {
                                            if (box.left < segLeft) segLeft = box.left
                                            if (box.right > segRight) segRight = box.right
                                        }
                                    }
                                    if (segLeft == Float.POSITIVE_INFINITY || segRight <= segLeft) continue

                                    val isFirstSegment = (line == startLine)
                                    val isLastSegment = (line == endLine)

                                    val left = segLeft - if (isFirstSegment) hPadPx else wrapContPadPx
                                    val right = segRight + if (isLastSegment) hPadPx else wrapContPadPx

                                    val lineTop = layout.getLineTop(line)
                                    val lineBottom = layout.getLineBottom(line)
                                    val baseline = layout.getLineBaseline(line)
                                    val pillTop = maxOf(lineTop + minLineMarginPx, baseline - codeSizePx * 1.00f)
                                    val pillBottom = minOf(lineBottom - minLineMarginPx, baseline + codeSizePx * 0.34f)
                                    if (pillBottom <= pillTop) continue

                                    val pillHeight = pillBottom - pillTop
                                    val cornerRadiusPx = minOf(maxCornerRadiusPx, pillHeight * 0.28f)
                                    val rect = Rect(left, pillTop, right, pillBottom)
                                    val leftRadius = CornerRadius(if (isFirstSegment) cornerRadiusPx else cornerRadiusPx * 0.35f)
                                    val rightRadius = CornerRadius(if (isLastSegment) cornerRadiusPx else cornerRadiusPx * 0.35f)
                                    val path = Path().apply {
                                        addRoundRect(
                                            RoundRect(
                                                rect = rect,
                                                topLeft = leftRadius,
                                                bottomLeft = leftRadius,
                                                topRight = rightRadius,
                                                bottomRight = rightRadius
                                            )
                                        )
                                    }
                                    paths.add(path)
                                }
                            }
                            return paths
                        }

                        onDrawBehind {
                            val layout = layoutRef.value ?: return@onDrawBehind
                            if (layout.layoutInput.text != annotated) return@onDrawBehind
                            val paths = if (cachedForLayout === layout) {
                                cachedPaths
                            } else {
                                buildPaths(layout).also {
                                    cachedForLayout = layout
                                    cachedPaths = it
                                }
                            }
                            for (i in 0 until paths.size) {
                                val path = paths[i]
                                drawPath(path = path, color = pillBgColor)
                                drawPath(path = path, color = pillBorderColor, style = stroke)
                            }
                        }
                    }
                } else {
                    Modifier
                }
            )
            .registerTextHit(layoutRef)
            .then(
                if (isExport || !interactive) {
                    Modifier
                } else {
                    Modifier.pointerInput(renderData.annotatedString, onLongPress) {
            detectTapGestures(
                onLongPress = onLongPress?.let { cb ->
                    {
                        haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                        cb()
                    }
                },
                onTap = { pos ->
                    var handledTap = false
                    layoutRef.value?.let { layout ->
                        val offset = layout.getOffsetForPosition(pos)
                        // 优先级 1：URL 链接（外部 http(s) 弹操作菜单，工作区/内部链接直达预览）
                        renderData.annotatedString.getStringAnnotations(tag = "URL", start = offset, end = offset)
                            .firstOrNull()?.let { annotation ->
                                handledTap = true
                                resolveRichTextAccessibleLink(
                                    annotatedString = renderData.annotatedString,
                                    urlAnnotation = annotation,
                                    hasPlanClick = latestOnPlanClick != null,
                                    canResolveSidecarFallback = { url -> resolveSidecarGatewayUrl(url) != null }
                                )?.let { openRichTextLink(it) }
                            }

                        // 优先级 2：行内代码胶囊 / ==高亮==（未命中 URL 且点击落在当前行有效范围内时触发即点即复制）
                        if (!handledTap) {
                            val line = layout.getLineForVerticalPosition(pos.y)
                            val inLineBounds = pos.y >= layout.getLineTop(line) - pillEdgeSlopPx &&
                                pos.y <= layout.getLineBottom(line) + pillEdgeSlopPx &&
                                pos.x >= layout.getLineLeft(line) - pillEdgeSlopPx &&
                                pos.x <= layout.getLineRight(line) + pillEdgeSlopPx
                            if (inLineBounds) {
                                fun findInlineAnn(tag: String): AnnotatedString.Range<String>? {
                                    renderData.annotatedString
                                        .getStringAnnotations(tag = tag, start = offset, end = offset)
                                        .firstOrNull()
                                        ?.let { return it }
                                    if (offset > 0) {
                                        val prevOffset = offset - 1
                                        if (layout.getLineForOffset(prevOffset) == line) {
                                            val prevBox = layout.getBoundingBox(prevOffset)
                                            if (pos.x >= prevBox.left - pillEdgeSlopPx &&
                                                pos.x <= prevBox.right + pillEdgeSlopPx &&
                                                pos.y >= prevBox.top - pillEdgeSlopPx &&
                                                pos.y <= prevBox.bottom + pillEdgeSlopPx
                                            ) {
                                                return renderData.annotatedString
                                                    .getStringAnnotations(tag = tag, start = prevOffset, end = prevOffset)
                                                    .firstOrNull()
                                            }
                                        }
                                    }
                                    return null
                                }
                                val codeAnn = findInlineAnn(INLINE_CODE_ANNOTATION_TAG)
                                val highlightAnn = if (codeAnn == null) {
                                    findInlineAnn(INLINE_HIGHLIGHT_ANNOTATION_TAG)
                                } else {
                                    null
                                }
                                val targetAnn = codeAnn ?: highlightAnn
                                if (targetAnn != null) {
                                    val isCode = codeAnn != null
                                    val copied = extractAnnotatedCopyText(
                                        renderData.annotatedString,
                                        targetAnn.start,
                                        targetAnn.end
                                    )
                                    if (copied.isNotEmpty()) {
                                        handledTap = true
                                        clipboardManager.setText(AnnotatedString(copied))
                                        hapticManager.light()
                                        val hint = if (isCode) "已复制代码".loc else "已复制高亮文本".loc
                                        val onCopied = latestTextCallbacks.onInlineHighlightCopied
                                        if (onCopied != null) {
                                            onCopied(hint)
                                        } else {
                                            Toast.makeText(context, hint, Toast.LENGTH_SHORT).show()
                                        }
                                    }
                                }
                            }
                        }
                    }
                    if (!handledTap && onLongPress != null) {
                        focusManager.clearFocus()
                    }
                }
            )
                    }
                }
            )
            .then(
                if (isHeading || (messageMenuAction != null && !isExport) || actionableLinks.isNotEmpty()) {
                    val menuLabel = if (messageMenuAction != null && !isExport) "更多操作".loc else null
                    val openPrefix = if (actionableLinks.isNotEmpty()) "打开".loc else ""
                    val openLinkLabel = if (actionableLinks.isNotEmpty()) "打开链接".loc else ""
                    val linkActionEntries = if (actionableLinks.size > 1) {
                        buildAccessibleLinkCustomActionEntries(
                            links = actionableLinks,
                            openPrefix = openPrefix,
                            fallbackOpenLinkLabel = openLinkLabel,
                            reservedLabels = menuLabel?.let { setOf(it) } ?: emptySet()
                        )
                    } else {
                        emptyList()
                    }
                    Modifier.semantics {
                        if (isHeading) heading()
                        if (actionableLinks.size == 1) {
                            val singleLink = actionableLinks[0]
                            onClick(
                                label = formatRichTextLinkActionLabel(
                                    openPrefix = openPrefix,
                                    fallbackOpenLinkLabel = openLinkLabel,
                                    displayLabel = singleLink.displayLabel
                                )
                            ) {
                                openRichTextLink(singleLink)
                                true
                            }
                        } else if (actionableLinks.size > 1) {
                            onClick(label = openLinkLabel) {
                                showLinkPickerDialog = true
                                true
                            }
                        }
                        val actions = buildList {
                            linkActionEntries.forEach { entry ->
                                add(
                                    CustomAccessibilityAction(entry.label) {
                                        openRichTextLink(entry.link)
                                        true
                                    }
                                )
                            }
                            if (menuLabel != null && messageMenuAction != null) {
                                add(
                                    CustomAccessibilityAction(menuLabel) {
                                        messageMenuAction()
                                        true
                                    }
                                )
                            }
                        }
                        if (actions.isNotEmpty()) {
                            customActions = actions
                        }
                    }
                } else {
                    Modifier
                }
            ),
        style = TextStyle(
            color = colors.textPrimary,
            fontSize = baseFontSize,
            fontWeight = baseFontWeight,
            lineHeight = (baseFontSize.value * 1.45f).sp
        ),
        inlineContent = renderData.inlineContent,
        onTextLayout = { layoutRef.value = it }
    )

    if (showLinkPickerDialog && actionableLinks.size > 1) {
        AccessibleLinkPickerDialog(
            links = actionableLinks,
            colors = colors,
            onSelect = { openRichTextLink(it) },
            onDismiss = { showLinkPickerDialog = false }
        )
    }
}

internal fun unwrapBacktickBold(text: String): String {
    if (!text.contains('`') || !text.contains("**")) return text
    val segments = splitCodeSpans(text)
    val sb = java.lang.StringBuilder()
    for ((content, isCode) in segments) {
        if (!isCode) {
            sb.append(content)
        } else {
            val trimmed = content.trim('`')
            val innerTrimmed = trimmed.trim(' ', '\t')
            if (innerTrimmed.startsWith("***") && innerTrimmed.endsWith("***") && innerTrimmed.length >= 6) {
                val boldContent = innerTrimmed.substring(3, innerTrimmed.length - 3).trim(' ', '\t')
                sb.append("***$boldContent***")
            } else if (innerTrimmed.startsWith("**") && innerTrimmed.endsWith("**") && innerTrimmed.length >= 4) {
                val boldContent = innerTrimmed.substring(2, innerTrimmed.length - 2).trim(' ', '\t')
                sb.append("**$boldContent**")
            } else {
                sb.append(content)
            }
        }
    }
    return sb.toString()
}

internal val DELIMITER_SPACE_REGEX = Regex("""(?<!\*)(\*{2,3}|_{2}|~~)((?:[^\*_\~]|\*(?!\*)|\_(?!\_)|~(?!~))+?)\1(?!\*|~|_)""")

internal fun normalizeBoldSpaces(text: String): String {
    if (!text.contains("**") && !text.contains("__") && !text.contains("~~")) return text
    return DELIMITER_SPACE_REGEX.replace(text) { match ->
        val delim = match.groups[1]?.value.orEmpty()
        val inner = match.groups[2]?.value.orEmpty()
        val trimmed = inner.trim(' ', '\t', '\u3000')
        if (trimmed.isEmpty()) {
            match.value
        } else {
            val leading = inner.takeWhile { it == ' ' || it == '\t' || it == '\u3000' }
            val trailing = inner.takeLastWhile { it == ' ' || it == '\t' || it == '\u3000' }
            "$leading$delim$trimmed$delim$trailing"
        }
    }
}

internal val INLINE_TOKEN_REGEX = Regex(
    """(?<!\!)\[([^\]]+)\]\(([^)]+)\)|`([^`]+)`|\*\*\*([^\n]+?)\*\*\*|(?<![A-Za-z0-9_])___([^\n]+?)___(?![A-Za-z0-9_])|\*\*([^\n]+?)\*\*|(?<![A-Za-z0-9_])__([^\n]+?)__(?![A-Za-z0-9_])|(?<!\*)\*([^*\n]+?)\*(?!\*)|(?<![A-Za-z0-9_\\\{\}])_([^_\n\{\}]+?)_(?![A-Za-z0-9_\{])|~~([^\n]+?)~~|<([Hh][Tt][Tt][Pp][Ss]?://[^<>\s]+)>|(?<!=)==(?![=\s])((?:[^=\n]|=(?!=))*?[^\s=])==(?!=)|\uE022([^\n\uE022\uE023]+)\uE023"""
)

internal const val INLINE_CODE_ANNOTATION_TAG = "INLINE_CODE"
internal const val INLINE_HIGHLIGHT_ANNOTATION_TAG = "INLINE_HIGHLIGHT"
internal const val INLINE_CODE_SPACER_ANNOTATION_TAG = "INLINE_CODE_SPACER"
internal const val INLINE_MATH_LATEX_ANNOTATION_TAG = "INLINE_MATH_LATEX"

internal data class InlineMathCopyMeta(
    val formulaOrdinal: Int,
    val chunkIndex: Int,
    val chunkCount: Int,
    val isDisplay: Boolean,
    val rawSlice: String,
    val fullLatex: String
) {
    fun encode(): String {
        val disp = if (isDisplay) "1" else "0"
        return "$formulaOrdinal:$chunkIndex:$chunkCount:$disp:${rawSlice.length}:$rawSlice$fullLatex"
    }

    companion object {
        fun decode(encoded: String): InlineMathCopyMeta? {
            var pos = 0
            fun nextInt(): Int? {
                val colon = encoded.indexOf(':', pos)
                if (colon <= pos) return null
                val v = encoded.substring(pos, colon).toIntOrNull() ?: return null
                pos = colon + 1
                return v
            }
            val ordinal = nextInt() ?: return null
            val chunkIdx = nextInt() ?: return null
            val chunkCnt = nextInt() ?: return null
            val disp = nextInt() ?: return null
            val sliceLen = nextInt() ?: return null
            if (sliceLen < 0 || pos + sliceLen > encoded.length) return null
            val rawSlice = encoded.substring(pos, pos + sliceLen)
            val fullLatex = encoded.substring(pos + sliceLen)
            return InlineMathCopyMeta(
                formulaOrdinal = ordinal,
                chunkIndex = chunkIdx,
                chunkCount = chunkCnt,
                isDisplay = disp == 1,
                rawSlice = rawSlice,
                fullLatex = fullLatex
            )
        }
    }
}

internal data class ResolvedAnnotatedSelection(
    val text: String,
    val hasInlineMath: Boolean
)

/**
 * Extracts text from a Compose `SelectionContainer` [AnnotatedString] while:
 * - Restoring inline/embedded LaTeX formulas from [INLINE_MATH_LATEX_ANNOTATION_TAG] (merging
 *   strictly contiguous multi-chunk split formulas with increasing `chunkIndex` and zero-width
 *   separators, without falsely merging identical formulas across adjacent paragraphs).
 * - Stripping synthetic [INLINE_CODE_SPACER_ANNOTATION_TAG] spacers and file-icon thin spaces.
 */
internal fun resolveAnnotatedSelectionText(
    annotated: AnnotatedString,
    start: Int = 0,
    end: Int = annotated.length
): ResolvedAnnotatedSelection {
    val safeStart = start.coerceIn(0, annotated.length)
    val safeEnd = end.coerceIn(safeStart, annotated.length)
    if (safeEnd <= safeStart) return ResolvedAnnotatedSelection("", hasInlineMath = false)

    val mathAnns = annotated.getStringAnnotations(
        tag = INLINE_MATH_LATEX_ANNOTATION_TAG,
        start = safeStart,
        end = safeEnd
    ).sortedBy { it.start }

    val spacerAnns = annotated.getStringAnnotations(
        tag = INLINE_CODE_SPACER_ANNOTATION_TAG,
        start = safeStart,
        end = safeEnd
    ).sortedBy { it.start }

    fun appendPlainWithoutSpacers(sb: StringBuilder, segStart: Int, segEnd: Int) {
        if (segEnd <= segStart) return
        if (spacerAnns.isEmpty()) {
            sb.append(
                annotated.text.substring(segStart, segEnd)
                    .replace(" \u2009", "")
                    .replace("\u2009", "")
                    .replace("\u200B", "")
            )
            return
        }
        val tmp = StringBuilder(segEnd - segStart)
        var cur = segStart
        for (sp in spacerAnns) {
            if (sp.end <= segStart) continue
            if (sp.start >= segEnd) break
            val s = sp.start.coerceIn(cur, segEnd)
            val e = sp.end.coerceIn(s, segEnd)
            if (s > cur) tmp.append(annotated.text, cur, s)
            cur = e
        }
        if (cur < segEnd) tmp.append(annotated.text, cur, segEnd)
        sb.append(
            tmp.toString()
                .replace(" \u2009", "")
                .replace("\u2009", "")
                .replace("\u200B", "")
        )
    }

    if (mathAnns.isEmpty()) {
        val sb = StringBuilder(safeEnd - safeStart)
        appendPlainWithoutSpacers(sb, safeStart, safeEnd)
        return ResolvedAnnotatedSelection(sb.toString(), hasInlineMath = false)
    }

    class PendingFormula(
        val formulaOrdinal: Int,
        val chunkCount: Int,
        val isDisplay: Boolean,
        val fullLatex: String,
        var lastChunkIndex: Int,
        val rawSlices: MutableList<String>
    )

    val out = StringBuilder(safeEnd - safeStart + 32)
    var pending: PendingFormula? = null
    var hasAnyMath = false
    var cursor = safeStart

    fun flushPending() {
        val group = pending ?: return
        pending = null
        val body = if (group.chunkCount > 0 && group.rawSlices.size >= group.chunkCount) {
            group.fullLatex
        } else {
            group.rawSlices.filter { it.isNotEmpty() }.joinToString(" ")
        }
        out.append(MathSymbolProcessor.formatLatexWithDelimiters(body, group.isDisplay))
    }

    for (ann in mathAnns) {
        val aStart = ann.start.coerceIn(cursor, safeEnd)
        val aEnd = ann.end.coerceIn(aStart, safeEnd)
        if (aEnd <= aStart) continue
        val meta = InlineMathCopyMeta.decode(ann.item) ?: continue

        val gapText = if (aStart > cursor) annotated.text.substring(cursor, aStart) else ""
        val gapIsZeroWidthOnly = gapText.all { it == '\u200B' || it == '\u2060' }

        val active = pending
        if (active != null &&
            gapIsZeroWidthOnly &&
            active.formulaOrdinal == meta.formulaOrdinal &&
            active.chunkCount == meta.chunkCount &&
            active.isDisplay == meta.isDisplay &&
            active.fullLatex == meta.fullLatex &&
            meta.chunkIndex == active.lastChunkIndex + 1
        ) {
            active.rawSlices.add(meta.rawSlice)
            active.lastChunkIndex = meta.chunkIndex
        } else {
            flushPending()
            if (aStart > cursor) {
                appendPlainWithoutSpacers(out, cursor, aStart)
            }
            pending = PendingFormula(
                formulaOrdinal = meta.formulaOrdinal,
                chunkCount = meta.chunkCount,
                isDisplay = meta.isDisplay,
                fullLatex = meta.fullLatex,
                lastChunkIndex = meta.chunkIndex,
                rawSlices = mutableListOf(meta.rawSlice)
            )
        }
        hasAnyMath = true
        cursor = aEnd
    }

    flushPending()
    if (cursor < safeEnd) {
        appendPlainWithoutSpacers(out, cursor, safeEnd)
    }

    return ResolvedAnnotatedSelection(out.toString(), hasInlineMath = hasAnyMath)
}
private const val HTML_MARK_OPEN = "\uE022"
private const val HTML_MARK_CLOSE = "\uE023"
private val UNSAFE_LINK_SCHEME_REGEX = Regex("""^\s*(?:javascript|vbscript|data|intent):""", RegexOption.IGNORE_CASE)
private const val INLINE_CODE_OPEN_BRACKETS = "([{\"'（【「『《"
private const val INLINE_CODE_CLOSE_PUNCT = ")]}\"',.;:!?）】。，；：！？、」』》"
private val INLINE_MATH_TOKEN_REGEX = Regex("""\uE020M(\d+)\uE021""")

/**
 * 从 AnnotatedString 的指定注解区间提取可直接复制的纯文本（不额外追加换行，剔除行内代码合成间距与文件图标薄空格）。
 */
internal fun extractAnnotatedCopyText(annotated: AnnotatedString, start: Int, end: Int): String {
    val safeStart = start.coerceIn(0, annotated.length)
    val safeEnd = end.coerceIn(safeStart, annotated.length)
    if (safeEnd <= safeStart) return ""
    val spacers = annotated.getStringAnnotations(
        tag = INLINE_CODE_SPACER_ANNOTATION_TAG,
        start = safeStart,
        end = safeEnd
    ).sortedBy { it.start }
    val raw = if (spacers.isEmpty()) {
        annotated.text.substring(safeStart, safeEnd)
    } else {
        buildString(safeEnd - safeStart) {
            var cursor = safeStart
            for (sp in spacers) {
                val spStart = sp.start.coerceIn(cursor, safeEnd)
                val spEnd = sp.end.coerceIn(spStart, safeEnd)
                if (spStart > cursor) {
                    append(annotated.text, cursor, spStart)
                }
                cursor = spEnd
            }
            if (cursor < safeEnd) {
                append(annotated.text, cursor, safeEnd)
            }
        }
    }.replace("\u2009", "").replace("\u200B", "")
    return if (raw.isBlank()) "" else raw
}

internal data class InlineMathLayoutMetrics(
    val placeholderWidthDp: Float,
    val placeholderHeightDp: Float,
    val padTopDp: Float,
    val padBottomDp: Float
)

/**
 * Computes Compose [InlineTextContent] placeholder dimensions and asymmetric vertical padding so
 * the rendered KaTeX math baseline aligns accurately with surrounding CJK/Latin text under
 * [PlaceholderVerticalAlign.TextCenter], tall formulas keep comfortable line breathing room,
 * and indivisible wide chunks never clip past the viewport edge.
 */
internal fun computeInlineMathLayout(
    widthDp: Float,
    heightDp: Float,
    baselineFromBottomDp: Float,
    bodyFontSizeDp: Float,
    maxWidthDp: Float?
): InlineMathLayoutMetrics {
    val safeW = widthDp.coerceAtLeast(1f)
    val safeH = heightDp.coerceAtLeast(1f)
    val safeBase = baselineFromBottomDp.coerceIn(0f, safeH)
    val scale = if (maxWidthDp != null && maxWidthDp > 24f && safeW > maxWidthDp) {
        (maxWidthDp / safeW).coerceIn(0.35f, 1f)
    } else {
        1f
    }
    val scaledW = safeW * scale
    val scaledH = safeH * scale
    val descent = safeBase * scale
    val ascent = (scaledH - descent).coerceAtLeast(0f)
    val textMidAboveBaseline = bodyFontSizeDp * 0.32f
    val rawDelta = 2f * textMidAboveBaseline + descent - ascent
    val maxShift = minOf(scaledH * 0.45f, 10f)
    val delta = rawDelta.coerceIn(-maxShift, maxShift)
    val breathing = if (scaledH > bodyFontSizeDp * 1.35f) 1.5f else 0f
    val padTop = (if (delta > 0f) delta else 0f) + breathing
    val padBottom = (if (delta < 0f) -delta else 0f) + breathing
    return InlineMathLayoutMetrics(
        placeholderWidthDp = scaledW,
        placeholderHeightDp = scaledH + padTop + padBottom,
        padTopDp = padTop,
        padBottomDp = padBottom
    )
}

internal fun buildRichTextRenderData(
    rawText: String,
    colors: AppColors,
    baseFontSize: TextUnit,
    baseFontWeight: FontWeight,
    inlineMathImages: Map<String, RenderedMathFormula> = emptyMap(),
    fontScale: Float = 1f,
    mathFontSizeDp: Float = baseFontSize.value * fontScale.coerceIn(0.75f, 1.8f),
    maxInlineWidthDp: Float? = null
): RichTextRenderData {
    data class ExtractedInlineMath(
        val token: String,
        val latex: String,
        val isDisplay: Boolean,
        val fallback: String,
        val meta: InlineMathCopyMeta
    )

    val extractedMath = ArrayList<ExtractedInlineMath>()
    var nextFormulaOrdinal = 0
    var processed = if (rawText.contains('$') || rawText.contains("\\(") || rawText.contains("\\[")) {
        val segments = MathSymbolProcessor.splitInlineMathPreservingCodeSpans(rawText)
        val sb = StringBuilder(rawText.length)
        for (seg in segments) {
            when (seg) {
                is MathSymbolProcessor.InlineMathSegment.Text -> {
                    val s = seg.value
                    if (s.contains('\\')) {
                        if (s.contains('`')) {
                            for ((content, isCode) in splitCodeSpans(s)) {
                                sb.append(if (isCode) content else MathSymbolProcessor.processBareLatex(content))
                            }
                        } else {
                            sb.append(MathSymbolProcessor.processBareLatex(s))
                        }
                    } else {
                        sb.append(s)
                    }
                }
                is MathSymbolProcessor.InlineMathSegment.Math -> {
                    val trimmedFull = seg.latex.trim()
                    val chunks = MathSymbolProcessor.inlineKaTeXChunks(seg.latex, seg.isDisplay)
                    val formulaOrdinal = nextFormulaOrdinal
                    if (chunks.isNotEmpty()) {
                        nextFormulaOrdinal++
                    }
                    chunks.forEachIndexed { chunkIdx, chunk ->
                        if (chunkIdx > 0) sb.append('\u200B')
                        val token = "\uE020M${extractedMath.size}\uE021"
                        extractedMath.add(
                            ExtractedInlineMath(
                                token = token,
                                latex = chunk.renderLatex,
                                isDisplay = chunk.isDisplay,
                                fallback = chunk.fallbackText,
                                meta = InlineMathCopyMeta(
                                    formulaOrdinal = formulaOrdinal,
                                    chunkIndex = chunkIdx,
                                    chunkCount = chunks.size,
                                    isDisplay = chunk.isDisplay,
                                    rawSlice = chunk.rawSlice,
                                    fullLatex = trimmedFull
                                )
                            )
                        )
                        sb.append(token)
                    }
                }
            }
        }
        sb.toString()
    } else if (rawText.contains('\\')) {
        if (rawText.contains('`')) {
            val sb = StringBuilder(rawText.length)
            for ((content, isCode) in splitCodeSpans(rawText)) {
                sb.append(if (isCode) content else MathSymbolProcessor.processBareLatex(content))
            }
            sb.toString()
        } else {
            MathSymbolProcessor.processBareLatex(rawText)
        }
    } else {
        rawText
    }
    processed = replaceHtmlBreaks(processed)
    processed = unwrapBacktickBold(processed)
    processed = normalizeBoldSpaces(processed)

    val safeFontScale = fontScale.coerceAtLeast(0.5f)
    fun expandMathTokensToPlain(s: String): String {
        if (extractedMath.isEmpty() || !s.contains('\uE020')) return s
        return INLINE_MATH_TOKEN_REGEX.replace(s) { m ->
            val idx = m.groupValues[1].toIntOrNull() ?: return@replace m.value
            extractedMath.getOrNull(idx)?.fallback ?: m.value
        }
    }

    // Auto-link bare implementation_plan.md, walkthrough.md, task.md if not already in markdown link and outside code spans
    if (processed.contains("implementation_plan.md") || processed.contains("walkthrough.md") || processed.contains("task.md")) {
        val segments = splitCodeSpans(processed)
        val sb = StringBuilder()
        for ((content, isCode) in segments) {
            if (isCode) {
                sb.append(content)
            } else {
                var seg = content
                if (seg.contains("implementation_plan.md") && !seg.contains("[implementation_plan.md]") && !seg.contains("](implementation_plan.md)")) {
                    seg = seg.replace("implementation_plan.md", "[implementation_plan.md](implementation_plan.md)")
                }
                if (seg.contains("walkthrough.md") && !seg.contains("[walkthrough.md]") && !seg.contains("](walkthrough.md)")) {
                    seg = seg.replace("walkthrough.md", "[walkthrough.md](walkthrough.md)")
                }
                if (seg.contains("task.md") && !seg.contains("[task.md]") && !seg.contains("](task.md)")) {
                    seg = seg.replace("task.md", "[task.md](task.md)")
                }
                sb.append(seg)
            }
        }
        processed = sb.toString()
    }

    // Auto-link MEDIA: paths into clickable image links
    if (processed.contains("MEDIA:")) {
        processed = MEDIA_AUTOLINK_REGEX.replace(processed) { match ->
            val rawPath = match.groups[1]?.value.orEmpty()
            val clean = rawPath.trim('`', '"', '\'', '(', ')', '[', ']', '<', '>')
            val fn = clean.substringAfterLast('/')
            val linkTarget = if (clean.startsWith("file://") || clean.startsWith("http://") || clean.startsWith("https://")) clean else "file://$clean"
            val actionText = if (com.antigravity.mobile.data.service.FileIconResolver.isVideo(clean)) "点击预览并播放视频".loc else "点击放大查看图片".loc
            "\n[$actionText ($fn)]($linkTarget)"
        }
    }

    // Auto-link bare http(s):// URLs (and standalone URL code spans) outside existing links
    if (containsWebUrlScheme(processed)) {
        processed = autoLinkBareWebUrls(processed)
    }

    // Auto-link bare local previewable file paths (POSIX / ~/ / Windows) outside code spans & existing links
    if (processed.contains('/') || processed.contains('\\')) {
        processed = autoLinkBareLocalPaths(processed)
    }

    val inlineContentMap = mutableMapOf<String, InlineTextContent>()
    val codeColor = if (colors.isDark) Color(0xFFE5C07B) else Color(0xFFD97706) // Dark Amber / Light Vibrant Amber Gold
    val highlightBgColor = if (colors.isDark) Color(0x3DFFD60A) else Color(0x52FFD60A)
    var iconIndex = 0

    val annotatedString = buildAnnotatedString {
        var mathInlineIndex = 0
        var lastEmittedChar: Char? = null

        fun appendPlainRun(
            plain: String,
            isBold: Boolean,
            isItalic: Boolean,
            isStrike: Boolean,
            isHighlight: Boolean
        ) {
            if (plain.isEmpty()) return
            val displayPlain = FileIconResolver.strippingWeChatDisplayPrefix(plain)
            if (displayPlain.isEmpty()) return
            val start = length
            append(displayPlain)
            lastEmittedChar = displayPlain.last()
            if (isBold || isItalic || isStrike || isHighlight) {
                addStyle(
                    SpanStyle(
                        fontWeight = if (isBold) FontWeight.Bold else baseFontWeight,
                        fontStyle = if (isItalic) FontStyle.Italic else FontStyle.Normal,
                        textDecoration = if (isStrike) TextDecoration.LineThrough else TextDecoration.None,
                        background = if (isHighlight) highlightBgColor else Color.Unspecified
                    ),
                    start,
                    length
                )
            }
        }

        fun appendStyledText(
            plain: String,
            isBold: Boolean,
            isItalic: Boolean,
            isStrike: Boolean,
            isHighlight: Boolean
        ) {
            if (plain.isEmpty()) return
            if (extractedMath.isEmpty() || !plain.contains('\uE020')) {
                appendPlainRun(plain, isBold, isItalic, isStrike, isHighlight)
                return
            }
            var cursor = 0
            for (match in INLINE_MATH_TOKEN_REGEX.findAll(plain)) {
                val range = match.range
                if (range.first > cursor) {
                    appendPlainRun(plain.substring(cursor, range.first), isBold, isItalic, isStrike, isHighlight)
                }
                val idx = match.groupValues[1].toIntOrNull()
                val item = idx?.let { extractedMath.getOrNull(it) }
                if (item != null) {
                    val shouldUseRich = item.isDisplay || MathSymbolProcessor.shouldRenderInlineKaTeX(item.latex)
                    val formula = if (shouldUseRich) {
                        val key = KaTeXRenderEngine.cacheKey(item.latex, item.isDisplay, mathFontSizeDp, colors.isDark)
                        inlineMathImages[key] ?: KaTeXRenderEngine.cached(item.latex, item.isDisplay, mathFontSizeDp, colors.isDark)
                    } else {
                        null
                    }
                    if (formula != null) {
                        val inlineId = "math_${mathInlineIndex++}"
                        val mathStart = length
                        appendInlineContent(id = inlineId, alternateText = item.fallback.ifEmpty { " " })
                        if (length > mathStart) {
                            addStringAnnotation(
                                tag = INLINE_MATH_LATEX_ANNOTATION_TAG,
                                annotation = item.meta.encode(),
                                start = mathStart,
                                end = length
                            )
                        }
                        lastEmittedChar = item.fallback.lastOrNull() ?: ' '
                        val tintFilter = if (formula.isMonochrome) ColorFilter.tint(colors.textPrimary) else null
                        val layout = computeInlineMathLayout(
                            widthDp = formula.widthDp,
                            heightDp = formula.heightDp,
                            baselineFromBottomDp = formula.baselineFromBottomDp,
                            bodyFontSizeDp = mathFontSizeDp,
                            maxWidthDp = maxInlineWidthDp
                        )
                        inlineContentMap[inlineId] = InlineTextContent(
                            placeholder = Placeholder(
                                width = (layout.placeholderWidthDp / safeFontScale).sp,
                                height = (layout.placeholderHeightDp / safeFontScale).sp,
                                placeholderVerticalAlign = PlaceholderVerticalAlign.TextCenter
                            )
                        ) {
                            Box(
                                modifier = Modifier
                                    .fillMaxSize()
                                    .padding(top = layout.padTopDp.dp, bottom = layout.padBottomDp.dp),
                                contentAlignment = Alignment.Center
                            ) {
                                Image(
                                    bitmap = formula.imageBitmap,
                                    contentDescription = item.fallback,
                                    contentScale = ContentScale.Fit,
                                    colorFilter = tintFilter,
                                    modifier = Modifier.fillMaxSize()
                                )
                            }
                        }
                    } else {
                        val mathStart = length
                        appendPlainRun(item.fallback, isBold, isItalic, isStrike, isHighlight)
                        if (length > mathStart) {
                            addStringAnnotation(
                                tag = INLINE_MATH_LATEX_ANNOTATION_TAG,
                                annotation = item.meta.encode(),
                                start = mathStart,
                                end = length
                            )
                        }
                    }
                } else {
                    appendPlainRun(match.value, isBold, isItalic, isStrike, isHighlight)
                }
                cursor = range.last + 1
            }
            if (cursor < plain.length) {
                appendPlainRun(plain.substring(cursor), isBold, isItalic, isStrike, isHighlight)
            }
        }

        fun appendInline(
            text: String,
            isBold: Boolean = false,
            isItalic: Boolean = false,
            isStrike: Boolean = false,
            isHighlight: Boolean = false,
            depth: Int = 0,
            nextOuterChar: Char? = null
        ) {
            if (text.isEmpty()) return
            if (depth > 5) {
                appendStyledText(text, isBold, isItalic, isStrike, isHighlight)
                return
            }

            var lastIndex = 0
            val matches = INLINE_TOKEN_REGEX.findAll(text)

            for (match in matches) {
                val range = match.range
                if (range.first > lastIndex) {
                    appendStyledText(
                        plain = text.substring(lastIndex, range.first),
                        isBold = isBold,
                        isItalic = isItalic,
                        isStrike = isStrike,
                        isHighlight = isHighlight
                    )
                }

                val linkText = match.groups[1]?.value
                val linkUrl = match.groups[2]?.value
                val inlineCode = match.groups[3]?.value
                val boldItalic1 = match.groups[4]?.value
                val boldItalic2 = match.groups[5]?.value
                val boldText1 = match.groups[6]?.value
                val boldText2 = match.groups[7]?.value
                val italicText1 = match.groups[8]?.value
                val italicText2 = match.groups[9]?.value
                val strikeText = match.groups[10]?.value
                val angleUrl = match.groups[11]?.value
                val highlightText = match.groups[12]?.value ?: match.groups[13]?.value
                val followingChar: Char? = if (range.last + 1 < text.length) text[range.last + 1] else nextOuterChar

                when {
                    angleUrl != null -> {
                        val isolateRtlUrl = com.antigravity.mobile.ui.util.L10n.isRtl && angleUrl.isNotEmpty()
                        if (isolateRtlUrl) append("\u2066")
                        val start = length
                        append(angleUrl)
                        if (angleUrl.isNotEmpty()) lastEmittedChar = angleUrl.last()
                        addStyle(
                            style = SpanStyle(
                                color = colors.accentBlue,
                                fontFamily = FontFamily.Monospace,
                                fontSize = (baseFontSize.value * 0.88f).sp,
                                fontWeight = if (isBold || baseFontWeight == FontWeight.Bold) FontWeight.Bold else FontWeight.Medium,
                                fontStyle = if (isItalic) FontStyle.Italic else FontStyle.Normal,
                                textDecoration = if (isStrike) TextDecoration.LineThrough else TextDecoration.None,
                                background = if (isHighlight) highlightBgColor else Color.Unspecified
                            ),
                            start = start,
                            end = length
                        )
                        addStringAnnotation(
                            tag = "URL",
                            annotation = canonicalWebUrlString(angleUrl),
                            start = start,
                            end = length
                        )
                        addStringAnnotation(
                            tag = "URL_TITLE",
                            annotation = angleUrl,
                            start = start,
                            end = length
                        )
                        if (isolateRtlUrl) append("\u2069")
                    }

                    linkText != null && linkUrl != null -> {
                        val isInnerBold = (linkText.startsWith("**") && linkText.endsWith("**") && linkText.length >= 4) ||
                                (linkText.startsWith("__") && linkText.endsWith("__") && linkText.length >= 4)
                        val rawCleanTitle = expandMathTokensToPlain(linkText).trim('`', '\'', '"', '*', '_', ' ').ifEmpty {
                            linkUrl.substringAfterLast('/').ifEmpty { expandMathTokensToPlain(linkText) }
                        }
                        val cleanTitle = FileIconResolver.strippingWeChatDisplayPrefix(rawCleanTitle)
                        val effectiveBold = isBold || isInnerBold
                        val isExternalWeb = isExternalWebUrl(linkUrl)
                        val isPlan = !isExternalWeb && (linkUrl.contains("implementation_plan") || linkUrl.contains("walkthrough"))
                        val isScript = !isExternalWeb && (FileIconResolver.isBlockedExecutableFile(linkUrl) || FileIconResolver.isBlockedExecutableFile(cleanTitle))

                        // 1. Resolve SVG Icon (1:1 with iOS resolveIcon); skip local file icons on external web URLs
                        val iconName = if (isExternalWeb) null else (FileIconResolver.resolveIcon(cleanTitle) ?: FileIconResolver.resolveIcon(linkUrl))
                        val isolateRtlFileChip = com.antigravity.mobile.ui.util.L10n.isRtl && iconName != null
                        if (isolateRtlFileChip) append("\u2066")
                        val linkAnnotationStart = length
                        if (iconName != null) {
                            val inlineId = "icon_${iconName}_${iconIndex++}"
                            val iconSp = (baseFontSize.value * 0.9f).sp
                            appendInlineContent(id = inlineId, alternateText = " ")
                            append("\u2009") // Thin space (Unicode U+2009) identical to iOS
                            inlineContentMap[inlineId] = InlineTextContent(
                                placeholder = Placeholder(
                                    width = iconSp,
                                    height = iconSp,
                                    placeholderVerticalAlign = PlaceholderVerticalAlign.TextCenter
                                )
                            ) {
                                FileIconSvgView(
                                    iconName = iconName,
                                    modifier = Modifier
                                        .fillMaxSize()
                                        .graphicsLayer {
                                            translationY = 0.2f * density
                                        }
                                )
                            }
                        }

                        // 2. Append link text with scaled down font, monospaced, Apple Blue, no underline
                        val start = length
                        append(cleanTitle)
                        if (cleanTitle.isNotEmpty()) lastEmittedChar = cleanTitle.last()
                        addStyle(
                            style = SpanStyle(
                                color = colors.accentBlue,
                                fontFamily = FontFamily.Monospace,
                                fontSize = (baseFontSize.value * 0.88f).sp,
                                fontWeight = if (effectiveBold || baseFontWeight == FontWeight.Bold) FontWeight.Bold else FontWeight.Medium,
                                fontStyle = if (isItalic) FontStyle.Italic else FontStyle.Normal,
                                textDecoration = if (isStrike) TextDecoration.LineThrough else TextDecoration.None,
                                background = when {
                                    isPlan -> colors.accentBlue.copy(alpha = 0.12f)
                                    isHighlight -> highlightBgColor
                                    else -> Color.Transparent
                                }
                            ),
                            start = start,
                            end = length
                        )

                        // 3. Script files do NOT need to be accessible, so do not add URL annotation.
                        // Cover the leading file icon too so tapping either the icon or label opens the link.
                        if (!isScript) {
                            addStringAnnotation(
                                tag = "URL",
                                annotation = linkUrl,
                                start = linkAnnotationStart,
                                end = length
                            )
                            addStringAnnotation(
                                tag = "URL_TITLE",
                                annotation = cleanTitle,
                                start = linkAnnotationStart,
                                end = length
                            )
                        }
                        if (isolateRtlFileChip) append("\u2069")
                    }

                    inlineCode != null -> {
                        val displayCode = FileIconResolver.strippingWeChatDisplayPrefix(inlineCode)
                        // Standard inline code symbol (including bare filenames like `foo.png` or `Main.kt`) in Amber.
                        // Never disguise unlinked inline code as blue file-icon links (matches iOS & Web behavior).
                        // Keep the code span itself 100% pure (zero NBSP inside code) so selection/copy stays clean
                        // and long wrapped tokens never orphan a spacer; reserve outer breathing room outside the span
                        // while drawBehind expands horizontally by ~3.5dp for the neutral rounded pill.
                        fun appendOuterSpacer(ch: String, sizeFactor: Float) {
                            val s = length
                            append(ch)
                            lastEmittedChar = ch[0]
                            addStyle(
                                SpanStyle(
                                    fontFamily = FontFamily.Monospace,
                                    fontSize = (baseFontSize.value * sizeFactor).sp
                                ),
                                s,
                                length
                            )
                            addStringAnnotation(
                                tag = INLINE_CODE_SPACER_ANNOTATION_TAG,
                                annotation = "1",
                                start = s,
                                end = length
                            )
                        }

                        val prevChar = lastEmittedChar
                        if (prevChar != null) {
                            when {
                                prevChar.isWhitespace() -> appendOuterSpacer(" ", 0.35f)
                                prevChar in INLINE_CODE_OPEN_BRACKETS -> appendOuterSpacer("\u00A0", 0.60f)
                                else -> appendOuterSpacer(" ", 0.68f)
                            }
                        }

                        val isolateRtlCode = com.antigravity.mobile.ui.util.L10n.isRtl && displayCode.isNotEmpty()
                        if (isolateRtlCode) append("\u2066")
                        val codeStart = length
                        append(displayCode)
                        if (displayCode.isNotEmpty()) lastEmittedChar = displayCode.last()
                        addStyle(
                            style = SpanStyle(
                                color = codeColor,
                                fontFamily = FontFamily.Monospace,
                                fontWeight = if (isBold || baseFontWeight == FontWeight.Bold) FontWeight.Bold else FontWeight.Medium,
                                fontSize = (baseFontSize.value * 0.88f).sp,
                                fontStyle = if (isItalic) FontStyle.Italic else FontStyle.Normal,
                                textDecoration = if (isStrike) TextDecoration.LineThrough else TextDecoration.None
                            ),
                            start = codeStart,
                            end = length
                        )
                        if (length > codeStart) {
                            addStringAnnotation(
                                tag = INLINE_CODE_ANNOTATION_TAG,
                                annotation = "1",
                                start = codeStart,
                                end = length
                            )
                        }
                        if (isolateRtlCode) append("\u2069")

                        if (followingChar != null) {
                            when {
                                followingChar.isWhitespace() -> appendOuterSpacer(" ", 0.35f)
                                followingChar in INLINE_CODE_CLOSE_PUNCT -> appendOuterSpacer("\u00A0", 0.60f)
                                else -> appendOuterSpacer(" ", 0.68f)
                            }
                        }
                    }

                    (boldItalic1 != null || boldItalic2 != null) -> {
                        val content = boldItalic1 ?: boldItalic2 ?: ""
                        appendInline(
                            text = content,
                            isBold = true,
                            isItalic = true,
                            isStrike = isStrike,
                            isHighlight = isHighlight,
                            depth = depth + 1,
                            nextOuterChar = followingChar
                        )
                    }

                    (boldText1 != null || boldText2 != null) -> {
                        val content = boldText1 ?: boldText2 ?: ""
                        appendInline(
                            text = content,
                            isBold = true,
                            isItalic = isItalic,
                            isStrike = isStrike,
                            isHighlight = isHighlight,
                            depth = depth + 1,
                            nextOuterChar = followingChar
                        )
                    }

                    (italicText1 != null || italicText2 != null) -> {
                        val content = italicText1 ?: italicText2 ?: ""
                        appendInline(
                            text = content,
                            isBold = isBold,
                            isItalic = true,
                            isStrike = isStrike,
                            isHighlight = isHighlight,
                            depth = depth + 1,
                            nextOuterChar = followingChar
                        )
                    }

                    strikeText != null -> {
                        appendInline(
                            text = strikeText,
                            isBold = isBold,
                            isItalic = isItalic,
                            isStrike = true,
                            isHighlight = isHighlight,
                            depth = depth + 1,
                            nextOuterChar = followingChar
                        )
                    }

                    highlightText != null -> {
                        val highlightStart = length
                        appendInline(
                            text = highlightText,
                            isBold = isBold,
                            isItalic = isItalic,
                            isStrike = isStrike,
                            isHighlight = true,
                            depth = depth + 1,
                            nextOuterChar = followingChar
                        )
                        if (length > highlightStart) {
                            addStringAnnotation(
                                tag = INLINE_HIGHLIGHT_ANNOTATION_TAG,
                                annotation = "1",
                                start = highlightStart,
                                end = length
                            )
                        }
                    }

                    else -> {
                        appendStyledText(
                            plain = match.value,
                            isBold = isBold,
                            isItalic = isItalic,
                            isStrike = isStrike,
                            isHighlight = isHighlight
                        )
                    }
                }

                lastIndex = range.last + 1
            }

            if (lastIndex < text.length) {
                appendStyledText(
                    plain = text.substring(lastIndex),
                    isBold = isBold,
                    isItalic = isItalic,
                    isStrike = isStrike,
                    isHighlight = isHighlight
                )
            }
        }

        appendInline(processed)
    }

    return RichTextRenderData(annotatedString, inlineContentMap)
}

private val BARE_LOCAL_PATH_ROOTS = listOf(
    "/Users/", "/home/", "/tmp/", "/var/", "/private/tmp/", "/private/var/",
    "/Volumes/", "/opt/", "/mnt/", "/root/", "/vol1/", "~/"
)

private val BARE_LOCAL_PATH_SAFE_EXTENSIONS = setOf(
    "md", "markdown",
    "pdf", "pptx", "ppt", "key", "docx", "doc", "xlsx", "xls",
    "numbers", "pages", "ipynb", "html", "htm", "txt", "csv", "json", "log",
    "rmd", "rmarkdown", "tex", "latex",
    "png", "jpg", "jpeg", "webp", "gif", "heic", "heif", "bmp", "svg", "ico", "tiff", "tif",
    "mp4", "mov", "m4v", "webm", "avi", "mkv", "3gp", "flv",
    "m4a", "mp3", "wav", "aac", "caf", "flac", "ogg", "oga", "opus", "amr", "wma",
    "zip"
) + com.antigravity.mobile.data.service.LocalFileLinkRouter.bareLocalPathExtraExtensions

private val BARE_LOCAL_PATH_STOP_CHARS = setOf(
    '<', '>', '"', '\'', '`', ']', '}',
    '\uE010', '\uE011', '\uE014', '\uE015', '\uE020', '\uE021', '\uE022', '\uE023',
    '（', '）', '【', '】', '「', '」', '『', '』', '《', '》',
    '，', '。', '；', '：', '、', '！', '？', '“', '”', '‘', '’'
)

private val BARE_LOCAL_PATH_TRAILING_PUNCT = setOf(
    '.', ',', ';', ':', '!', '?', ')', ']', '}', '\'', '"', '*', '~'
)

private val BARE_LOCAL_PATH_ALLOWED_BEFORE = setOf(
    '(', '[', '{', '（', '【', '「', '『', '《',
    ':', '：', ',', '，', '、', ';', '；',
    '—', '–', '=', '>', '"', '\'', '“', '‘', '*', '~', '\uE022'
)

private val BARE_LOCAL_PATH_LINE_SUFFIX_REGEX = Regex(
    """(?:#L?\d+(?:-L?\d+)?|:\d+(?::\d+)?)$""",
    RegexOption.IGNORE_CASE
)

private fun percentEncodeLocalPath(path: String): String {
    val bytes = path.toByteArray(Charsets.UTF_8)
    val sb = StringBuilder(bytes.size + 16)
    val hex = "0123456789ABCDEF"
    for (b in bytes) {
        val code = b.toInt() and 0xFF
        val ch = code.toChar()
        val keep = (ch in 'A'..'Z') || (ch in 'a'..'z') || (ch in '0'..'9') ||
            ch == '/' || ch == ':' || ch == '~' || ch == '-' || ch == '_' ||
            ch == '.' || ch == '@' || ch == '+'
        if (keep) {
            sb.append(ch)
        } else {
            sb.append('%')
            sb.append(hex[(code ushr 4) and 0x0F])
            sb.append(hex[code and 0x0F])
        }
    }
    return sb.toString()
}

private fun scanMarkdownLinkEnd(text: String, start: Int): Int? {
    if (start >= text.length || text[start] != '[') return null
    var i = start + 1
    var bracketDepth = 1
    while (i < text.length) {
        val ch = text[i]
        if (ch == '\\' && i + 1 < text.length) {
            i += 2
            continue
        }
        if (ch == '[') {
            bracketDepth++
        } else if (ch == ']') {
            bracketDepth--
            if (bracketDepth == 0) break
        }
        i++
    }
    if (bracketDepth != 0 || i + 1 >= text.length || text[i + 1] != '(') return null
    var j = i + 2
    var parenDepth = 1
    while (j < text.length) {
        val ch = text[j]
        if (ch == '\\' && j + 1 < text.length) {
            j += 2
            continue
        }
        if (ch == '\n' || ch == '\r') return null
        if (ch == '(') {
            parenDepth++
        } else if (ch == ')') {
            parenDepth--
            if (parenDepth == 0) return j + 1
        }
        j++
    }
    return null
}

private fun scanAngleUrlEnd(text: String, start: Int): Int? {
    if (start >= text.length || text[start] != '<') return null
    val hasScheme = text.startsWith("conversation://", start + 1, ignoreCase = true) ||
        text.startsWith("https://", start + 1, ignoreCase = true) ||
        text.startsWith("http://", start + 1, ignoreCase = true) ||
        text.startsWith("file://", start + 1, ignoreCase = true) ||
        text.startsWith("sidecar://", start + 1, ignoreCase = true)
    if (!hasScheme) return null
    var i = start + 1
    while (i < text.length) {
        val ch = text[i]
        if (ch.isWhitespace() || ch == '<') return null
        if (ch == '>') return i + 1
        i++
    }
    return null
}

internal fun containsWebUrlScheme(text: String): Boolean {
    return text.contains("http://", ignoreCase = true) || text.contains("https://", ignoreCase = true)
}

internal fun canonicalWebUrlString(url: String): String {
    return when {
        url.startsWith("https://", ignoreCase = true) -> "https://" + url.substring(8)
        url.startsWith("http://", ignoreCase = true) -> "http://" + url.substring(7)
        else -> url
    }
}

internal fun isExternalWebUrl(url: String): Boolean {
    val lower = url.trim().lowercase()
    if (!lower.startsWith("http://") && !lower.startsWith("https://")) return false
    if (lower.contains("/api/v1/files/raw") || lower.contains("/static/artifacts/")) return false
    return true
}

private val BARE_WEB_URL_STOP_CHARS = setOf(
    '<', '>', '"', '\'', '`',
    '\uE010', '\uE011', '\uE014', '\uE015', '\uE020', '\uE021', '\uE022', '\uE023',
    '（', '）', '【', '】', '「', '」', '『', '』', '《', '》',
    '，', '。', '；', '：', '、', '！', '？', '“', '”', '‘', '’'
)

private val BARE_WEB_URL_TRAILING_PUNCT = setOf(
    '.', ',', ';', ':', '!', '?', '\'', '"', '*', '~',
    '。', '，', '；', '：', '、', '！', '？', '”', '’',
    '）', '】', '」', '』', '》'
)

private val CODE_URL_DISALLOWED_CHARS = setOf(
    '{', '}', '<', '>', '"', '\'', '`', '$', '*', '\\', '|', ';', ','
)

private fun scanBareWebUrlEnd(text: String, start: Int): Int? {
    if (start > 0) {
        val prev = text[start - 1]
        if (prev.code < 128 && (prev.isLetterOrDigit() || prev == '_')) return null
    }
    val schemeLen = when {
        text.startsWith("https://", start, ignoreCase = true) -> 8
        text.startsWith("http://", start, ignoreCase = true) -> 7
        else -> return null
    }
    var i = start + schemeLen
    var parenDepth = 0
    var bracketDepth = 0
    while (i < text.length) {
        val ch = text[i]
        if (ch.isWhitespace() || ch in BARE_WEB_URL_STOP_CHARS) break
        when (ch) {
            '(' -> parenDepth++
            ')' -> {
                if (parenDepth == 0) break
                parenDepth--
            }
            '[' -> bracketDepth++
            ']' -> {
                if (bracketDepth == 0) break
                bracketDepth--
            }
        }
        i++
    }
    return if (i > start + schemeLen) i else null
}

internal fun trimBareWebUrl(raw: String): Pair<String, String> {
    var end = raw.length
    while (end > 0) {
        val ch = raw[end - 1]
        if (ch in BARE_WEB_URL_TRAILING_PUNCT || ch in BARE_WEB_URL_STOP_CHARS) {
            end--
            continue
        }
        if (ch == ')') {
            val openCount = raw.substring(0, end).count { it == '(' }
            val closeCount = raw.substring(0, end).count { it == ')' }
            if (closeCount > openCount) {
                end--
                continue
            }
        }
        if (ch == ']') {
            val openCount = raw.substring(0, end).count { it == '[' }
            val closeCount = raw.substring(0, end).count { it == ']' }
            if (closeCount > openCount) {
                end--
                continue
            }
        }
        if (ch == '}') {
            val openCount = raw.substring(0, end).count { it == '{' }
            val closeCount = raw.substring(0, end).count { it == '}' }
            if (closeCount > openCount) {
                end--
                continue
            }
        }
        break
    }
    return raw.substring(0, end) to raw.substring(end)
}

private fun hasValidWebUrlHost(url: String): Boolean {
    val schemeLen = when {
        url.startsWith("https://", ignoreCase = true) -> 8
        url.startsWith("http://", ignoreCase = true) -> 7
        else -> return false
    }
    if (url.length <= schemeLen) return false
    val rest = url.substring(schemeLen)
    val hostEnd = rest.indexOfAny(charArrayOf('/', '?', '#')).let { if (it < 0) rest.length else it }
    val authority = rest.substring(0, hostEnd)
    val hostPort = authority.substringAfterLast('@')
    if (hostPort.isEmpty()) return false
    if (hostPort.startsWith("[")) {
        val closeIdx = hostPort.indexOf(']')
        if (closeIdx <= 1) return false
        val afterClose = hostPort.substring(closeIdx + 1)
        if (afterClose.isNotEmpty()) {
            if (!afterClose.startsWith(":")) return false
            val port = afterClose.substring(1).toIntOrNull() ?: return false
            if (port !in 1..65535) return false
        }
        return true
    }
    val colonIdx = hostPort.indexOf(':')
    val host = if (colonIdx >= 0) hostPort.substring(0, colonIdx) else hostPort
    if (host.isEmpty() || host.startsWith(".") || host.endsWith(".") || host.contains("..")) return false
    if (colonIdx >= 0) {
        val portStr = hostPort.substring(colonIdx + 1)
        if (portStr.isEmpty() || !portStr.all { it in '0'..'9' }) return false
        val port = portStr.toIntOrNull() ?: return false
        if (port !in 1..65535) return false
    }
    return true
}

private fun standaloneClickableCodeUrl(rawCode: String): String? {
    val trimmed = rawCode.trim()
    if (trimmed.isEmpty() || !containsWebUrlScheme(trimmed)) return null
    if (!trimmed.startsWith("http://", ignoreCase = true) && !trimmed.startsWith("https://", ignoreCase = true)) return null
    var parenDepth = 0
    var bracketDepth = 0
    for (ch in trimmed) {
        if (ch.isWhitespace() || ch in CODE_URL_DISALLOWED_CHARS) return null
        when (ch) {
            '(' -> parenDepth++
            ')' -> {
                if (parenDepth == 0) return null
                parenDepth--
            }
            '[' -> bracketDepth++
            ']' -> {
                if (bracketDepth == 0) return null
                bracketDepth--
            }
        }
    }
    if (parenDepth != 0 || bracketDepth != 0) return null
    if (!hasValidWebUrlHost(trimmed) || !isExternalWebUrl(trimmed)) return null
    return trimmed
}

internal fun findBareWebUrlRanges(text: String): List<Pair<IntRange, String>> {
    if (!containsWebUrlScheme(text)) return emptyList()
    val results = mutableListOf<Pair<IntRange, String>>()
    var i = 0
    while (i < text.length) {
        val bareEnd = scanBareWebUrlEnd(text, i)
        if (bareEnd != null) {
            val rawSpan = text.substring(i, bareEnd)
            val (urlPart, _) = trimBareWebUrl(rawSpan)
            if (hasValidWebUrlHost(urlPart)) {
                results.add((i until (i + urlPart.length)) to canonicalWebUrlString(urlPart))
            }
            i = bareEnd
            continue
        }
        i++
    }
    return results
}

/** 判断当前行在 [pos] 之前是否存在尚未闭合的 `==` 高亮起止符，避免把高亮闭标吞入裸 URL 或路径。 */
private fun hasUnclosedHighlightBefore(text: String, pos: Int): Boolean {
    if (pos < 2) return false
    val lineStart = text.lastIndexOf('\n', pos - 1).let { if (it < 0) 0 else it + 1 }
    var open = false
    var inCode = false
    var idx = lineStart
    while (idx < pos) {
        if (text[idx] == '\\' && idx + 1 < pos) {
            idx += 2
            continue
        }
        if (text[idx] == '`') {
            inCode = !inCode
            idx++
            continue
        }
        if (!inCode && idx + 1 < pos && text[idx] == '=' && text[idx + 1] == '=') {
            val prevEq = idx > lineStart && text[idx - 1] == '='
            val nextEq = idx + 2 < text.length && text[idx + 2] == '='
            if (!prevEq && !nextEq) {
                if (!open) {
                    val nextChar = text.getOrNull(idx + 2)
                    if (nextChar != null && !nextChar.isWhitespace() && nextChar != '=') {
                        open = true
                    }
                } else {
                    val prevChar = text.getOrNull(idx - 1)
                    if (prevChar != null && !prevChar.isWhitespace() && prevChar != '=') {
                        open = false
                    }
                }
            }
            idx += 2
            continue
        }
        idx++
    }
    return open
}

internal fun autoLinkBareWebUrls(text: String): String {
    if (!containsWebUrlScheme(text)) return text
    val out = StringBuilder(text.length + 16)
    var i = 0
    while (i < text.length) {
        if (text[i] == '\\' && i + 1 < text.length) {
            out.append(text[i]).append(text[i + 1])
            i += 2
            continue
        }
        if (text[i] == '!' && i + 1 < text.length && text[i + 1] == '[') {
            val imgEnd = scanMarkdownLinkEnd(text, i + 1)
            if (imgEnd != null) {
                out.append(text, i, imgEnd)
                i = imgEnd
                continue
            }
        }
        if (text[i] == '[') {
            val linkEnd = scanMarkdownLinkEnd(text, i)
            if (linkEnd != null) {
                out.append(text, i, linkEnd)
                i = linkEnd
                continue
            }
        }
        if (text[i] == '`') {
            val tickStart = i
            var tickEnd = i
            while (tickEnd < text.length && text[tickEnd] == '`') tickEnd++
            val tickLen = tickEnd - tickStart
            var j = tickEnd
            var closeEnd: Int? = null
            while (j < text.length) {
                if (text[j] == '`') {
                    val cStart = j
                    while (j < text.length && text[j] == '`') j++
                    if (j - cStart == tickLen) {
                        closeEnd = j
                        break
                    }
                } else {
                    j++
                }
            }
            if (closeEnd != null) {
                val inner = text.substring(tickEnd, closeEnd - tickLen)
                val standalone = standaloneClickableCodeUrl(inner)
                if (standalone != null) {
                    out.append('<').append(standalone).append('>')
                } else {
                    out.append(text, tickStart, closeEnd)
                }
                i = closeEnd
                continue
            } else {
                out.append(text, tickStart, tickEnd)
                i = tickEnd
                continue
            }
        }
        if (text[i] == '<') {
            val autoEnd = scanAngleUrlEnd(text, i)
            if (autoEnd != null) {
                out.append(text, i, autoEnd)
                i = autoEnd
                continue
            }
        }
        val bareEnd = scanBareWebUrlEnd(text, i)
        if (bareEnd != null) {
            val rawSpan = text.substring(i, bareEnd)
            var (urlPart, trailing) = trimBareWebUrl(rawSpan)
            if (urlPart.endsWith("==") && !urlPart.endsWith("===") && hasUnclosedHighlightBefore(text, i)) {
                val (cleanUrl, innerTrailing) = trimBareWebUrl(urlPart.dropLast(2))
                urlPart = cleanUrl
                trailing = innerTrailing + "==" + trailing
            }
            if (hasValidWebUrlHost(urlPart)) {
                out.append('<').append(urlPart).append('>').append(trailing)
            } else {
                out.append(rawSpan)
            }
            i = bareEnd
            continue
        }
        out.append(text[i])
        i++
    }
    return out.toString()
}

private fun scanBareUrlEnd(text: String, start: Int): Int? {
    if (start > 0) {
        val prev = text[start - 1]
        if (prev.isLetterOrDigit() || prev == '_') return null
    }
    val schemeLen = when {
        text.startsWith("conversation://", start, ignoreCase = true) -> 15
        text.startsWith("sidecar://", start, ignoreCase = true) -> 10
        text.startsWith("https://", start, ignoreCase = true) -> 8
        text.startsWith("http://", start, ignoreCase = true) || text.startsWith("file://", start, ignoreCase = true) -> 7
        else -> return null
    }
    var i = start + schemeLen
    var parenDepth = 0
    var bracketDepth = 0
    while (i < text.length) {
        val ch = text[i]
        if (ch.isWhitespace() || ch == '<' || ch == '>') break
        when (ch) {
            '(' -> parenDepth++
            ')' -> {
                if (parenDepth == 0) break
                parenDepth--
            }
            '[' -> bracketDepth++
            ']' -> {
                if (bracketDepth == 0) break
                bracketDepth--
            }
        }
        i++
    }
    return if (i > start + schemeLen) i else null
}

/**
 * Automatically converts bare absolute local previewable file paths (POSIX roots, `~/`, or
 * Windows drive paths) in prose into clickable Markdown `file://` links while strictly skipping
 * inline code spans, existing links/images, URLs, source/script files, and API routes.
 */
internal fun autoLinkBareLocalPaths(text: String): String {
    if (!text.contains('/') && !text.contains('\\')) return text

    fun matchedRootLength(segment: String, start: Int): Int? {
        if (start > 0) {
            val prev = segment[start - 1]
            if (!prev.isWhitespace() && prev !in BARE_LOCAL_PATH_ALLOWED_BEFORE) {
                return null
            }
        }
        val ch = segment[start]
        if (ch == '/' || ch == '~') {
            for (root in BARE_LOCAL_PATH_ROOTS) {
                if (start + root.length < segment.length && segment.startsWith(root, start)) {
                    return root.length
                }
            }
            return null
        }
        if (((ch in 'A'..'Z') || (ch in 'a'..'z')) &&
            start + 3 < segment.length &&
            segment[start + 1] == ':' &&
            (segment[start + 2] == '\\' || segment[start + 2] == '/')
        ) {
            return 3
        }
        return null
    }

    fun buildFileUri(basePath: String): String {
        return when {
            basePath.startsWith("~/") -> "file://~/" + percentEncodeLocalPath(basePath.substring(2))
            basePath.startsWith("/") -> "file://" + percentEncodeLocalPath(basePath)
            else -> "file:///" + percentEncodeLocalPath(basePath.replace('\\', '/'))
        }
    }

    fun processNonCodeSegment(segment: String): String {
        if (!segment.contains('/') && !segment.contains('\\')) return segment
        val out = StringBuilder(segment.length + 32)
        var i = 0
        while (i < segment.length) {
            if (segment[i] == '\\' && i + 1 < segment.length) {
                out.append(segment[i])
                out.append(segment[i + 1])
                i += 2
                continue
            }
            if (segment[i] == '!' && i + 1 < segment.length && segment[i + 1] == '[') {
                val imgEnd = scanMarkdownLinkEnd(segment, i + 1)
                if (imgEnd != null) {
                    out.append(segment, i, imgEnd)
                    i = imgEnd
                    continue
                }
            }
            if (segment[i] == '[') {
                val linkEnd = scanMarkdownLinkEnd(segment, i)
                if (linkEnd != null) {
                    out.append(segment, i, linkEnd)
                    i = linkEnd
                    continue
                }
            }
            if (segment[i] == '<') {
                val autoEnd = scanAngleUrlEnd(segment, i)
                if (autoEnd != null) {
                    out.append(segment, i, autoEnd)
                    i = autoEnd
                    continue
                }
            }
            val bareEnd = scanBareUrlEnd(segment, i)
            if (bareEnd != null) {
                out.append(segment, i, bareEnd)
                i = bareEnd
                continue
            }
            val rootLen = matchedRootLength(segment, i)
            if (rootLen != null) {
                var j = i + rootLen
                var parenDepth = 0
                while (j < segment.length) {
                    val c = segment[j]
                    if (c.isWhitespace() || c in BARE_LOCAL_PATH_STOP_CHARS) break
                    if (c == '(') {
                        parenDepth++
                    } else if (c == ')') {
                        if (parenDepth == 0) break
                        parenDepth--
                    }
                    j++
                }
                var end = j
                while (end > i + rootLen && segment[end - 1] in BARE_LOCAL_PATH_TRAILING_PUNCT) {
                    end--
                }
                if (end > i + rootLen + 2 &&
                    segment[end - 1] == '=' &&
                    segment[end - 2] == '=' &&
                    (end - 3 < i || segment[end - 3] != '=') &&
                    hasUnclosedHighlightBefore(segment, i)
                ) {
                    end -= 2
                    while (end > i + rootLen && segment[end - 1] in BARE_LOCAL_PATH_TRAILING_PUNCT) {
                        end--
                    }
                }
                if (end > i + rootLen) {
                    val candidate = segment.substring(i, end)
                    val basePath = BARE_LOCAL_PATH_LINE_SUFFIX_REGEX.replace(candidate, "")
                    if (basePath.length > rootLen) {
                        val lastSep = maxOf(basePath.lastIndexOf('/'), basePath.lastIndexOf('\\'))
                        val fileName = if (lastSep >= 0) basePath.substring(lastSep + 1) else basePath
                        val dotIdx = fileName.lastIndexOf('.')
                        if (dotIdx > 0 && dotIdx < fileName.length - 1) {
                            val ext = fileName.substring(dotIdx + 1).lowercase()
                            if (ext in BARE_LOCAL_PATH_SAFE_EXTENSIONS &&
                                !com.antigravity.mobile.data.service.LocalFileLinkRouter.isSensitiveOrUnsafePath(basePath, basePath, fileName)
                            ) {
                                val uri = buildFileUri(basePath)
                                out.append('[').append(candidate).append("](").append(uri).append(')')
                                i = end
                                continue
                            }
                        }
                    }
                }
            }
            out.append(segment[i])
            i++
        }
        return out.toString()
    }

    if (!text.contains('`')) return processNonCodeSegment(text)
    val sb = StringBuilder(text.length + 32)
    for ((content, isCode) in splitCodeSpans(text)) {
        sb.append(if (isCode) content else processNonCodeSegment(content))
    }
    return sb.toString()
}

private val COMPACT_PREVIEW_HR_REGEX = Regex("""^([-*_]\s*){3,}$""")
private val COMPACT_PREVIEW_TABLE_SEP_REGEX = Regex("""^\|?[\s:]*-{3,}[\s:]*(?:\|[\s:]*-{3,}[\s:]*)+\|?$""")
private val COMPACT_PREVIEW_QUOTE_REGEX = Regex("""^(?:>\s*)+""")
private val COMPACT_PREVIEW_HEADING_REGEX = Regex("""^#{1,6}\s+""")
private val COMPACT_PREVIEW_BULLET_REGEX = Regex("""^[-*+]\s+""")
private val COMPACT_PREVIEW_IMAGE_REGEX = Regex("""!\[([^\]]*)\]\([^)]*\)""")
private val COMPACT_PREVIEW_HTML_BR_REGEX = Regex("""<br\s*/?>""", RegexOption.IGNORE_CASE)
private val COMPACT_PREVIEW_INLINE_FENCE_REGEX = Regex("""(?:^|\s)(?:```|~~~)[A-Za-z0-9_-]*(?=\s|$)""")
private val COMPACT_PREVIEW_BROKEN_IMG_REGEX = Regex("""!\[[^\]]*(?:\]\([^)]*)?$""")
private val COMPACT_PREVIEW_BROKEN_LINK_REGEX = Regex("""\[([^\[\]]+)\]\([^\)]*$""")
private val COMPACT_PREVIEW_WHITESPACE_REGEX = Regex("""\s+""")

/**
 * Normalizes multi-line or truncated Markdown into a compact single-paragraph inline Markdown string
 * safe for 1-2 line card previews (strips block markers and repairs unclosed trailing delimiters).
 */
internal fun normalizeCompactPreviewMarkdown(raw: String): String {
    val trimmed = raw.trim()
    if (trimmed.isEmpty()) return ""

    val unified = trimmed.replace("\r\n", "\n").replace("\r", "\n")
    val cleanedLines = ArrayList<String>()
    for (line in unified.split('\n')) {
        var t = line.trim()
        if (t.isEmpty() || t.startsWith("```") || t.startsWith("~~~")) continue
        if (COMPACT_PREVIEW_HR_REGEX.matches(t) || COMPACT_PREVIEW_TABLE_SEP_REGEX.matches(t)) continue
        t = COMPACT_PREVIEW_QUOTE_REGEX.replace(t, "").trimStart()
        t = COMPACT_PREVIEW_HEADING_REGEX.replace(t, "")
        t = COMPACT_PREVIEW_BULLET_REGEX.replace(t, "• ")
        if (t.startsWith("|") && t.endsWith("|") && t.count { it == '|' } >= 2) {
            t = t.trim('|').split('|').map { it.trim() }.filter { it.isNotEmpty() }.joinToString(" · ")
        }
        t = COMPACT_PREVIEW_IMAGE_REGEX.replace(t) { it.groups[1]?.value?.trim().orEmpty() }
        t = COMPACT_PREVIEW_HTML_BR_REGEX.replace(t, " ")
        t = COMPACT_PREVIEW_INLINE_FENCE_REGEX.replace(t, " ")
        t = t.trim()
        if (t.isNotEmpty()) cleanedLines.add(t)
    }
    if (cleanedLines.isEmpty()) return ""
    val flat = COMPACT_PREVIEW_WHITESPACE_REGEX.replace(cleanedLines.joinToString(" "), " ").trim()
    return repairTruncatedInlineMarkdown(flat)
}

private fun repairTruncatedInlineMarkdown(text: String): String {
    var suffix = ""
    var body = text
    when {
        body.endsWith("…") -> {
            suffix = "…"
            body = body.dropLast(1)
        }
        body.endsWith("...") -> {
            suffix = "..."
            body = body.dropLast(3)
        }
    }

    body = COMPACT_PREVIEW_BROKEN_IMG_REGEX.replace(body, "")
    body = COMPACT_PREVIEW_BROKEN_LINK_REGEX.replace(body, "$1")

    var inCode = false
    var lastBacktick = -1
    var i = 0
    while (i < body.length) {
        if (body[i] == '\\' && i + 1 < body.length) {
            i += 2
            continue
        }
        if (body[i] == '`') {
            inCode = !inCode
            if (inCode) lastBacktick = i
        }
        i++
    }
    if (inCode && lastBacktick >= 0) {
        val after = body.substring(lastBacktick + 1).trim()
        body = if (after.isEmpty()) {
            body.substring(0, lastBacktick).trimEnd()
        } else {
            body.trimEnd() + "`"
        }
    }

    data class DelimEntry(var delim: String, val pos: Int)
    val stack = ArrayDeque<DelimEntry>()
    inCode = false
    i = 0
    while (i < body.length) {
        if (body[i] == '\\' && i + 1 < body.length) {
            i += 2
            continue
        }
        if (body[i] == '`') {
            inCode = !inCode
            i++
            continue
        }
        if (inCode) {
            i++
            continue
        }
        when {
            body.startsWith("***", i) -> {
                if (stack.lastOrNull()?.delim == "***") stack.removeLast() else stack.addLast(DelimEntry("***", i))
                i += 3
            }
            body.startsWith("**", i) -> {
                when (stack.lastOrNull()?.delim) {
                    "**" -> stack.removeLast()
                    "***" -> stack.last().delim = "*"
                    else -> stack.addLast(DelimEntry("**", i))
                }
                i += 2
            }
            body.startsWith("~~", i) -> {
                if (stack.lastOrNull()?.delim == "~~") stack.removeLast() else stack.addLast(DelimEntry("~~", i))
                i += 2
            }
            body.startsWith("==", i) -> {
                val prevEq = i > 0 && body[i - 1] == '='
                val nextEq = i + 2 < body.length && body[i + 2] == '='
                if (!prevEq && !nextEq) {
                    if (stack.lastOrNull()?.delim == "==") {
                        val prevSpace = i == 0 || body[i - 1].isWhitespace()
                        if (!prevSpace) stack.removeLast()
                    } else {
                        val nextSpace = i + 2 >= body.length || body[i + 2].isWhitespace()
                        if (!nextSpace) stack.addLast(DelimEntry("==", i))
                    }
                }
                i += 2
            }
            body[i] == '*' -> {
                val prevSpace = i == 0 || body[i - 1].isWhitespace()
                val nextSpace = i + 1 >= body.length || body[i + 1].isWhitespace()
                if (!(prevSpace && nextSpace)) {
                    when (stack.lastOrNull()?.delim) {
                        "*" -> stack.removeLast()
                        "***" -> stack.last().delim = "**"
                        else -> stack.addLast(DelimEntry("*", i))
                    }
                }
                i++
            }
            else -> i++
        }
    }

    while (stack.isNotEmpty()) {
        val top = stack.removeLast()
        val afterIdx = top.pos + top.delim.length
        body = if (afterIdx <= body.length && body.substring(afterIdx).trim().isEmpty()) {
            body.substring(0, top.pos).trimEnd()
        } else {
            body.trimEnd() + top.delim
        }
    }

    body = body.trim()
    return if (body.isEmpty()) "" else body + suffix
}

/**
 * Renders compact inline Markdown (bold, italic, strikethrough, inline code, non-interactive link label)
 * into a lightweight AnnotatedString suitable for 1-2 line clickable cards (e.g. /btw side-question previews).
 */
internal fun buildCompactMarkdownPreview(
    rawText: String,
    colors: AppColors,
    baseFontSize: TextUnit = 12.sp
): AnnotatedString {
    val normalized = normalizeCompactPreviewMarkdown(rawText)
    if (normalized.isEmpty()) return AnnotatedString("")

    var processed = MathSymbolProcessor.process(normalized)
    processed = replaceHtmlBreaks(processed)
    processed = unwrapBacktickBold(processed)
    processed = normalizeBoldSpaces(processed)

    val codeColor = if (colors.isDark) Color(0xFFE5C07B) else Color(0xFFD97706) // Dark Amber / Light Vibrant Amber Gold
    val highlightBgColor = if (colors.isDark) Color(0x3DFFD60A) else Color(0x52FFD60A)

    return buildAnnotatedString {
        fun appendPlain(plain: String, isBold: Boolean, isItalic: Boolean, isStrike: Boolean, isHighlight: Boolean) {
            if (plain.isEmpty()) return
            val displayPlain = FileIconResolver.strippingWeChatDisplayPrefix(plain)
            val start = length
            append(displayPlain)
            if (isBold || isItalic || isStrike || isHighlight) {
                addStyle(
                    SpanStyle(
                        fontWeight = if (isBold) FontWeight.Bold else FontWeight.Normal,
                        fontStyle = if (isItalic) FontStyle.Italic else FontStyle.Normal,
                        textDecoration = if (isStrike) TextDecoration.LineThrough else TextDecoration.None,
                        background = if (isHighlight) highlightBgColor else Color.Unspecified
                    ),
                    start,
                    length
                )
            }
        }

        fun appendInline(
            text: String,
            isBold: Boolean = false,
            isItalic: Boolean = false,
            isStrike: Boolean = false,
            isHighlight: Boolean = false,
            depth: Int = 0
        ) {
            if (text.isEmpty()) return
            if (depth > 5) {
                appendPlain(text, isBold, isItalic, isStrike, isHighlight)
                return
            }

            var lastIndex = 0
            for (match in INLINE_TOKEN_REGEX.findAll(text)) {
                val range = match.range
                if (range.first > lastIndex) {
                    appendPlain(text.substring(lastIndex, range.first), isBold, isItalic, isStrike, isHighlight)
                }

                val linkText = match.groups[1]?.value
                val linkUrl = match.groups[2]?.value
                val inlineCode = match.groups[3]?.value
                val boldItalic1 = match.groups[4]?.value
                val boldItalic2 = match.groups[5]?.value
                val boldText1 = match.groups[6]?.value
                val boldText2 = match.groups[7]?.value
                val italicText1 = match.groups[8]?.value
                val italicText2 = match.groups[9]?.value
                val strikeText = match.groups[10]?.value
                val angleUrl = match.groups[11]?.value
                val highlightText = match.groups[12]?.value ?: match.groups[13]?.value

                when {
                    angleUrl != null -> {
                        val start = length
                        append(angleUrl)
                        addStyle(
                            SpanStyle(
                                color = colors.accentBlue,
                                fontFamily = FontFamily.Monospace,
                                fontSize = (baseFontSize.value * 0.9f).sp,
                                fontWeight = if (isBold) FontWeight.Bold else FontWeight.Medium,
                                fontStyle = if (isItalic) FontStyle.Italic else FontStyle.Normal,
                                textDecoration = if (isStrike) TextDecoration.LineThrough else TextDecoration.None,
                                background = if (isHighlight) highlightBgColor else Color.Unspecified
                            ),
                            start,
                            length
                        )
                    }
                    linkText != null && linkUrl != null -> {
                        val isInnerBold = (linkText.startsWith("**") && linkText.endsWith("**") && linkText.length >= 4) ||
                            (linkText.startsWith("__") && linkText.endsWith("__") && linkText.length >= 4)
                        val cleanTitle = FileIconResolver.strippingWeChatDisplayPrefix(
                            linkText.trim('`', '\'', '"', '*', '_', ' ').ifEmpty {
                                linkUrl.substringAfterLast('/').ifEmpty { linkText }
                            }
                        )
                        val start = length
                        append(cleanTitle)
                        addStyle(
                            SpanStyle(
                                color = colors.accentBlue,
                                fontFamily = FontFamily.Monospace,
                                fontSize = (baseFontSize.value * 0.9f).sp,
                                fontWeight = if (isBold || isInnerBold) FontWeight.Bold else FontWeight.Medium,
                                fontStyle = if (isItalic) FontStyle.Italic else FontStyle.Normal,
                                textDecoration = if (isStrike) TextDecoration.LineThrough else TextDecoration.None,
                                background = if (isHighlight) highlightBgColor else Color.Unspecified
                            ),
                            start,
                            length
                        )
                    }
                    inlineCode != null -> {
                        val displayCode = FileIconResolver.strippingWeChatDisplayPrefix(inlineCode)
                        val isolateRtlCode = com.antigravity.mobile.ui.util.L10n.isRtl && displayCode.isNotEmpty()
                        if (isolateRtlCode) append("\u2066")
                        val start = length
                        append(displayCode)
                        addStyle(
                            SpanStyle(
                                color = codeColor,
                                fontFamily = FontFamily.Monospace,
                                fontSize = (baseFontSize.value * 0.9f).sp,
                                fontWeight = if (isBold) FontWeight.Bold else FontWeight.Medium,
                                fontStyle = if (isItalic) FontStyle.Italic else FontStyle.Normal,
                                textDecoration = if (isStrike) TextDecoration.LineThrough else TextDecoration.None
                            ),
                            start,
                            length
                        )
                        if (isolateRtlCode) append("\u2069")
                    }
                    boldItalic1 != null || boldItalic2 != null -> {
                        appendInline(boldItalic1 ?: boldItalic2.orEmpty(), true, true, isStrike, isHighlight, depth + 1)
                    }
                    boldText1 != null || boldText2 != null -> {
                        appendInline(boldText1 ?: boldText2.orEmpty(), true, isItalic, isStrike, isHighlight, depth + 1)
                    }
                    italicText1 != null || italicText2 != null -> {
                        appendInline(italicText1 ?: italicText2.orEmpty(), isBold, true, isStrike, isHighlight, depth + 1)
                    }
                    strikeText != null -> {
                        appendInline(strikeText, isBold, isItalic, true, isHighlight, depth + 1)
                    }
                    highlightText != null -> {
                        appendInline(highlightText, isBold, isItalic, isStrike, true, depth + 1)
                    }
                    else -> {
                        appendPlain(match.value, isBold, isItalic, isStrike, isHighlight)
                    }
                }
                lastIndex = range.last + 1
            }
            if (lastIndex < text.length) {
                appendPlain(text.substring(lastIndex), isBold, isItalic, isStrike, isHighlight)
            }
        }

        appendInline(processed)
    }
}

private val MEDIA_AUTOLINK_REGEX = Regex("""(?:^|\s|<br\s*/?>)MEDIA:\s*([^\s\)\<\>\"\'\`]+)""", RegexOption.IGNORE_CASE)
private val ARROW_RIGHT_REGEX = Regex("""\\(?:to|rightarrow)\b""")
private val ARROW_LEFT_REGEX = Regex("""\\(?:gets|leftarrow)\b""")
private val ARROW_IMPLIES_REGEX = Regex("""\\(?:implies|Rightarrow)\b""")
private val ARROW_IFF_REGEX = Regex("""\\(?:iff|Leftrightarrow)\b""")

/**
 * Preprocesses bare LaTeX arrow commands into native Unicode arrows.
 */
internal fun preprocessArrows(text: String): String {
    if (!text.contains('\\')) return text
    return text
        .replace(ARROW_RIGHT_REGEX, "→")
        .replace(ARROW_LEFT_REGEX, "←")
        .replace(ARROW_IMPLIES_REGEX, "⇒")
        .replace(ARROW_IFF_REGEX, "⇔")
}

private val HTML_BREAK_REGEX = Regex("""[ \t]*<(?:\/br|br\b[^>]*\/?)>[ \t]*\n?""", RegexOption.IGNORE_CASE)
private val HTML_BOLD_REGEX = Regex("""<(b|strong)\b[^>]*>([\s\S]*?)<\/\1>""", RegexOption.IGNORE_CASE)
private val HTML_ITALIC_REGEX = Regex("""<(i|em)\b[^>]*>([\s\S]*?)<\/\1>""", RegexOption.IGNORE_CASE)
private val HTML_STRIKE_REGEX = Regex("""<(s|del|strike)\b[^>]*>([\s\S]*?)<\/\1>""", RegexOption.IGNORE_CASE)
private val HTML_CODE_REGEX = Regex("""<(code|kbd)\b[^>]*>([\s\S]*?)<\/\1>""", RegexOption.IGNORE_CASE)
private val HTML_MARK_REGEX = Regex("""<mark\b[^>]*>([\s\S]*?)<\/mark>""", RegexOption.IGNORE_CASE)
private val HTML_UNDERLINE_REGEX = Regex("""<(u|ins)\b[^>]*>([\s\S]*?)<\/\1>""", RegexOption.IGNORE_CASE)
private val HTML_SUP_REGEX = Regex("""<sup\b[^>]*>([\s\S]*?)<\/sup>""", RegexOption.IGNORE_CASE)
private val HTML_SUB_REGEX = Regex("""<sub\b[^>]*>([\s\S]*?)<\/sub>""", RegexOption.IGNORE_CASE)
// Orphaned residual <summary>/<details> tag fallback when not parsed as a block-level MarkdownBlock.Details node.
private val HTML_SUMMARY_REGEX = Regex("""<summary\b[^>]*>([\s\S]*?)<\/summary>""", RegexOption.IGNORE_CASE)
private val HTML_ORPHAN_SUMMARY_TAG_REGEX = Regex("""<\/?summary\b[^>]*>""", RegexOption.IGNORE_CASE)
private val HTML_DETAILS_TAG_REGEX = Regex("""<\/?details\b[^>]*>""", RegexOption.IGNORE_CASE)

/**
 * Replaces HTML line breaks, common inline HTML tags (normalizing `<mark>` into `==highlight==`),
 * and HTML entities while protecting inline code spans.
 */
internal fun replaceHtmlBreaks(text: String): String {
    if (!text.contains('<') && !text.contains('&')) return text

    val replaceInSegment: (String) -> String = { s ->
        var out = s
        if (out.contains('<')) {
            out = HTML_BREAK_REGEX.replace(out, "\n")
            out = HTML_BOLD_REGEX.replace(out, "**$2**")
            out = HTML_ITALIC_REGEX.replace(out, "*$2*")
            out = HTML_STRIKE_REGEX.replace(out, "~~$2~~")
            out = HTML_CODE_REGEX.replace(out, "`$2`")
            out = HTML_MARK_REGEX.replace(out) { m ->
                val inner = m.groupValues[1].trim()
                if (inner.isEmpty()) {
                    ""
                } else {
                    inner.lines().joinToString("\n") { line ->
                        val trimmedLine = line.trim()
                        if (trimmedLine.isEmpty()) "" else "$HTML_MARK_OPEN$trimmedLine$HTML_MARK_CLOSE"
                    }
                }
            }
            out = HTML_UNDERLINE_REGEX.replace(out, "$2")
            out = HTML_SUP_REGEX.replace(out) { m ->
                MathSymbolProcessor.cleanMathExpression("^{${m.groupValues[1]}}")
            }
            out = HTML_SUB_REGEX.replace(out) { m ->
                MathSymbolProcessor.cleanMathExpression("_{${m.groupValues[1]}}")
            }
            val summaryTri = if (com.antigravity.mobile.ui.util.L10n.isRtl) "◂" else "▸"
            out = HTML_SUMMARY_REGEX.replace(out, "**$summaryTri $1**\n")
            out = HTML_ORPHAN_SUMMARY_TAG_REGEX.replace(out, "")
            out = HTML_DETAILS_TAG_REGEX.replace(out, "")
        }
        if (out.contains('&')) {
            out = out
                .replace("&nbsp;", "\u00A0", ignoreCase = true)
                .replace("&#160;", "\u00A0")
                .replace("&mdash;", "—")
                .replace("&ndash;", "–")
                .replace("&hellip;", "…")
                .replace("&rarr;", "→")
                .replace("&larr;", "←")
                .replace("&harr;", "↔")
                .replace("&rArr;", "⇒")
                .replace("&lArr;", "⇐")
                .replace("&hArr;", "⇔")
                .replace("&times;", "×")
                .replace("&divide;", "÷")
                .replace("&plusmn;", "±")
                .replace("&le;", "≤")
                .replace("&ge;", "≥")
                .replace("&ne;", "≠")
                .replace("&approx;", "≈")
                .replace("&equiv;", "≡")
                .replace("&infin;", "∞")
                .replace("&bull;", "•")
                .replace("&middot;", "·")
                .replace("&deg;", "°")
                .replace("&copy;", "©")
                .replace("&reg;", "®")
                .replace("&trade;", "™")
                .replace("&lt;", "<")
                .replace("&gt;", ">")
                .replace("&quot;", "\"")
                .replace("&#39;", "'")
                .replace("&#039;", "'")
                .replace("&apos;", "'")
                .replace("&amp;", "&")
        }
        out
    }

    if (!text.contains('`')) {
        return replaceInSegment(text)
    }

    return splitCodeSpans(text).joinToString("") { (content, isCode) ->
        if (isCode) content else replaceInSegment(content)
    }
}

private val SIDECAR_ID_REGEX = Regex("^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$")

/**
 * Safely constructs `/gateway/sidecar-ui/<sidecarId>[/<subpath>][?query][#fragment]` from a
 * `sidecar://` link, blocking path traversal (`..`, `%2e`, `\`), control/whitespace characters,
 * and malformed sidecar IDs so an authenticated `?ticket=...` is never leaked to arbitrary gateway routes.
 * When [ticket] is supplied, it is always inserted into the query component BEFORE any `#fragment`.
 */
internal fun buildSafeSidecarGatewayUrl(
    baseUrl: String,
    rawSidecarUrl: String,
    ticket: String? = null,
    mgyCascade: String? = null,
    mgyTheme: String? = null
): String? {
    val cleanBase = baseUrl.trim().trimEnd('/')
    if (cleanBase.isEmpty() ||
        (!cleanBase.startsWith("http://", ignoreCase = true) && !cleanBase.startsWith("https://", ignoreCase = true))
    ) {
        return null
    }
    val raw = rawSidecarUrl.trim()
    if (!raw.startsWith("sidecar://", ignoreCase = true)) return null
    val rest = raw.substring("sidecar://".length).trimStart('/')
    if (rest.isEmpty()) return null
    if (rest.any { it.isWhitespace() || it.code < 0x20 || it.code == 0x7F || it == '\\' }) {
        return null
    }

    val hashIdx = rest.indexOf('#')
    val beforeHash = if (hashIdx >= 0) rest.substring(0, hashIdx) else rest
    val fragment = if (hashIdx >= 0) rest.substring(hashIdx + 1) else null

    val queryIdx = beforeHash.indexOf('?')
    val pathPart = if (queryIdx >= 0) beforeHash.substring(0, queryIdx) else beforeHash
    val queryPart = if (queryIdx >= 0) beforeHash.substring(queryIdx + 1) else null

    val rawSegments = pathPart.split('/')
    val sidecarId = rawSegments.firstOrNull().orEmpty()
    if (!SIDECAR_ID_REGEX.matches(sidecarId)) return null

    for (seg in rawSegments) {
        if (seg.isEmpty()) continue
        val lowerSeg = seg.lowercase()
        if (seg == "." || seg == ".." ||
            lowerSeg.contains("%2e") || lowerSeg.contains("%2f") || lowerSeg.contains("%5c")
        ) {
            return null
        }
        val decoded = runCatching { URLDecoder.decode(seg.replace("+", "%2B"), "UTF-8") }.getOrNull() ?: return null
        if (decoded == "." || decoded == ".." || decoded.contains('/') || decoded.contains('\\')) {
            return null
        }
    }

    val sb = StringBuilder(cleanBase)
        .append("/gateway/sidecar-ui/")
        .append(pathPart)

    val cleanTicket = ticket?.trim()?.takeIf { it.isNotEmpty() }
    val cleanCascade = mgyCascade?.trim()?.takeIf { it.isNotEmpty() }
    val cleanTheme = mgyTheme?.trim()?.takeIf { it.isNotEmpty() }

    val queryItems = mutableListOf<String>()
    if (!queryPart.isNullOrEmpty()) {
        for (item in queryPart.split('&')) {
            if (item.isEmpty()) continue
            val rawKey = item.substringBefore('=')
            val decodedKey = runCatching {
                URLDecoder.decode(rawKey.replace("+", "%2B"), "UTF-8")
            }.getOrDefault(rawKey).trim().lowercase()
            if (decodedKey == "ticket" || decodedKey == "mgy_cascade" || decodedKey == "mgy_theme") {
                continue
            }
            queryItems.add(item)
        }
    }
    if (cleanCascade != null) {
        queryItems.add("mgy_cascade=" + java.net.URLEncoder.encode(cleanCascade, "UTF-8"))
    }
    if (cleanTheme != null) {
        queryItems.add("mgy_theme=" + java.net.URLEncoder.encode(cleanTheme, "UTF-8"))
    }
    if (cleanTicket != null) {
        queryItems.add("ticket=" + java.net.URLEncoder.encode(cleanTicket, "UTF-8"))
    }
    if (queryItems.isNotEmpty()) {
        sb.append('?').append(queryItems.joinToString("&"))
    }
    if (fragment != null) {
        sb.append('#').append(fragment)
    }
    return sb.toString()
}

private fun resolveSidecarGatewayUrl(rawUrl: String): String? {
    val base = com.antigravity.mobile.data.service.ApiClient.defaultInstance?.currentBaseUrl?.trimEnd('/') ?: return null
    return buildSafeSidecarGatewayUrl(base, rawUrl)
}
