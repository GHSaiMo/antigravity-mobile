package com.antigravity.mobile.ui.components

import android.annotation.SuppressLint
import android.content.Context
import android.os.Handler
import android.os.Looper
import android.webkit.JavascriptInterface
import android.webkit.RenderProcessGoneDetail
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import android.view.ViewGroup
import android.widget.FrameLayout
import android.widget.Toast
import com.antigravity.mobile.data.service.DiagnosticLogStore
import com.antigravity.mobile.ui.util.WebViewSafety
import java.io.ByteArrayInputStream
import java.util.Locale
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.animateContentSize
import androidx.compose.animation.core.spring
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.antigravity.mobile.ui.theme.AppColors
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.rememberHaptic

enum class MermaidViewMode {
    DIAGRAM,
    CODE;

    val label: String
        get() = when (this) {
            DIAGRAM -> "图表".loc
            CODE -> "代码".loc
        }
}

/**
 * 1:1 Jetpack Compose implementation of iOS MermaidDiagramView.swift.
 * Displays interactive, zoomable Mermaid.js architecture and sequence diagrams
 * rendered via local assets and dark-theme SVG generation.
 */
@Composable
fun MermaidDiagramView(
    code: String,
    colors: AppColors = AntigravityTheme.colors,
    modifier: Modifier = Modifier
) {
    var viewMode by remember { mutableStateOf(MermaidViewMode.DIAGRAM) }
    var diagramHeightDp by remember { mutableStateOf(220.dp) }
    var renderError by remember { mutableStateOf<String?>(null) }
    var isFullscreen by remember { mutableStateOf(false) }
    var isCopied by remember { mutableStateOf(false) }
    LaunchedEffect(isCopied) {
        if (isCopied) {
            kotlinx.coroutines.delay(1800L)
            isCopied = false
        }
    }

    val clipboardManager = LocalClipboardManager.current
    val context = LocalContext.current
    val haptic = rememberHaptic()
    val isDark = colors.isDark

    Column(
        modifier = modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(10.dp))
            .background(colors.surfaceVariant.copy(alpha = 0.4f))
            .border(0.8.dp, colors.border, RoundedCornerShape(10.dp))
            .animateContentSize(spring(dampingRatio = 0.82f))
    ) {
        // Top Header Bar
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .background(colors.surfaceVariant.copy(alpha = 0.7f))
                .padding(horizontal = 12.dp, vertical = 7.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            // Label with Schematic Icon
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.AccountTree,
                    contentDescription = null,
                    tint = colors.textMuted,
                    modifier = Modifier.size(13.dp)
                )
                Text(
                    text = "MERMAID",
                    color = colors.textMuted,
                    fontSize = 11.sp,
                    fontWeight = FontWeight.Bold,
                    fontFamily = FontFamily.Monospace,
                    modifier = Modifier.markdownMessageMenuSemantics()
                )
            }

            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                // Segmented Switcher: Diagram / Code
                Row(
                    modifier = Modifier
                        .clip(RoundedCornerShape(7.dp))
                        .background(colors.surface.copy(alpha = 0.6f))
                        .padding(2.dp)
                ) {
                    MermaidViewMode.values().forEach { mode ->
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
                                text = mode.label,
                                color = if (isSelected) colors.textPrimary else colors.textMuted,
                                fontSize = 11.sp,
                                fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Normal
                            )
                        }
                    }
                }

                // Fullscreen button (only in diagram mode when no error)
                if (viewMode == MermaidViewMode.DIAGRAM && renderError == null) {
                    Box(
                        modifier = Modifier
                            .clip(RoundedCornerShape(6.dp))
                            .clickable {
                                haptic.light()
                                isFullscreen = true
                            }
                            .padding(4.dp),
                        contentAlignment = Alignment.Center
                    ) {
                        Icon(
                            imageVector = Icons.Default.Fullscreen,
                            contentDescription = "全屏查看".loc,
                            tint = colors.textSecondary,
                            modifier = Modifier.size(16.dp)
                        )
                    }
                }

                // Copy Button
                Row(
                    modifier = Modifier
                        .clip(RoundedCornerShape(6.dp))
                        .clickable {
                            haptic.medium()
                            val formattedCode = if (code.endsWith("\n")) code else "$code\n"
                            clipboardManager.setText(AnnotatedString(formattedCode))
                            isCopied = true
                            Toast.makeText(context, "代码已复制".loc, Toast.LENGTH_SHORT).show()
                        }
                        .padding(horizontal = 6.dp, vertical = 3.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                ) {
                    Icon(
                        imageVector = if (isCopied) Icons.Default.Check else Icons.Default.ContentCopy,
                        contentDescription = "复制".loc,
                        tint = if (isCopied) colors.accentIndigo else colors.textSecondary,
                        modifier = Modifier.size(12.dp)
                    )
                    Text(
                        text = if (isCopied) "已复制".loc else "复制".loc,
                        color = if (isCopied) colors.accentIndigo else colors.textSecondary,
                        fontSize = 11.sp
                    )
                }
            }
        }

        HorizontalDivider(color = colors.border.copy(alpha = 0.4f), thickness = 0.6.dp)

        // Main Content: Diagram or Monospaced Code
        if (viewMode == MermaidViewMode.DIAGRAM) {
            if (renderError != null) {
                // Parse Error Fallback
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(12.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Default.Warning,
                                contentDescription = null,
                                tint = Color(0xFFFF9800),
                                modifier = Modifier.size(15.dp)
                            )
                            Text(
                                text = "Mermaid 语法解析失败".loc,
                                color = colors.textPrimary,
                                fontSize = 12.sp,
                                fontWeight = FontWeight.SemiBold
                            )
                        }
                        Text(
                            text = "查看源码".loc,
                            color = colors.accentIndigo,
                            fontSize = 11.sp,
                            fontWeight = FontWeight.Medium,
                            modifier = Modifier.clickable { viewMode = MermaidViewMode.CODE }
                        )
                    }

                    Text(
                        text = renderError ?: "未知错误".loc,
                        color = colors.textSecondary,
                        fontSize = 11.sp,
                        fontFamily = FontFamily.Monospace,
                        lineHeight = 15.sp
                    )
                }
            } else {
                // Shared Offscreen Cached Diagram Preview (tap to open interactive fullscreen zoom;
                // falls back to inline WebView if offscreen rendering is unavailable).
                BoxWithConstraints(
                    modifier = Modifier.fillMaxWidth()
                ) {
                    val density = LocalDensity.current
                    val availableWidthDp = maxWidth.value.coerceIn(220f, 960f)
                    val bucketW = remember(availableWidthDp) {
                        MermaidRenderEngine.bucketWidthDp(availableWidthDp)
                    }
                    var offscreenOutcome by remember(code, isDark, bucketW) {
                        mutableStateOf(MermaidRenderEngine.cachedOutcome(code, isDark, bucketW))
                    }
                    LaunchedEffect(code, isDark, bucketW) {
                        val existing = MermaidRenderEngine.cachedOutcome(code, isDark, bucketW)
                        if (existing != null) {
                            offscreenOutcome = existing
                            if (existing is MermaidRenderOutcome.SyntaxError) {
                                renderError = existing.message
                            }
                            return@LaunchedEffect
                        }
                        val rendered = MermaidRenderEngine.render(
                            context = context,
                            code = code,
                            isDark = isDark,
                            maxWidthDp = availableWidthDp,
                            density = density.density
                        )
                        offscreenOutcome = rendered
                        if (rendered is MermaidRenderOutcome.SyntaxError) {
                            renderError = rendered.message
                        }
                    }

                    when (val outcome = offscreenOutcome) {
                        is MermaidRenderOutcome.Success -> {
                            val d = outcome.diagram
                            val targetH = d.heightDp.dp.coerceIn(120.dp, 520.dp)
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .height(targetH)
                                    .clickable {
                                        haptic.light()
                                        isFullscreen = true
                                    },
                                contentAlignment = Alignment.Center
                            ) {
                                androidx.compose.foundation.Image(
                                    bitmap = d.imageBitmap,
                                    contentDescription = "Mermaid Diagram",
                                    contentScale = androidx.compose.ui.layout.ContentScale.Fit,
                                    modifier = Modifier
                                        .fillMaxSize()
                                        .padding(horizontal = 4.dp, vertical = 4.dp)
                                )
                                com.antigravity.mobile.ui.theme.ProvideCappedFontScale(1.15f) {
                                    Row(
                                        modifier = Modifier
                                            .align(Alignment.BottomEnd)
                                            .padding(8.dp)
                                            .clip(CircleShape)
                                            .background(colors.surface.copy(alpha = 0.85f))
                                            .border(0.5.dp, colors.border.copy(alpha = 0.5f), CircleShape)
                                            .padding(horizontal = 8.dp, vertical = 3.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                                    ) {
                                        Icon(
                                            imageVector = Icons.Default.ZoomIn,
                                            contentDescription = null,
                                            tint = colors.textMuted,
                                            modifier = Modifier.size(11.dp)
                                        )
                                        Text(
                                            text = "全屏查看".loc,
                                            color = colors.textSecondary,
                                            fontSize = 10.sp,
                                            fontWeight = FontWeight.Medium,
                                            maxLines = 1,
                                            softWrap = false
                                        )
                                    }
                                }
                            }
                        }

                        MermaidRenderOutcome.FallbackToInlineWebView -> {
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .height(diagramHeightDp),
                                contentAlignment = Alignment.BottomEnd
                            ) {
                                MermaidWebViewContainer(
                                    code = code,
                                    isDark = isDark,
                                    isFullscreen = false,
                                    modifier = Modifier.fillMaxSize(),
                                    onHeightMeasured = { hPx ->
                                        val dpVal = with(density) { hPx.toDp() }
                                        diagramHeightDp = dpVal.coerceIn(120.dp, 520.dp)
                                    },
                                    onError = { err ->
                                        renderError = err
                                    }
                                )

                                com.antigravity.mobile.ui.theme.ProvideCappedFontScale(1.15f) {
                                    Row(
                                        modifier = Modifier
                                            .padding(8.dp)
                                            .clip(CircleShape)
                                            .background(colors.surface.copy(alpha = 0.85f))
                                            .border(0.5.dp, colors.border.copy(alpha = 0.5f), CircleShape)
                                            .padding(horizontal = 8.dp, vertical = 3.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                                    ) {
                                        Icon(
                                            imageVector = Icons.Default.ZoomIn,
                                            contentDescription = null,
                                            tint = colors.textMuted,
                                            modifier = Modifier.size(11.dp)
                                        )
                                        Text(
                                            text = "双指可缩放".loc,
                                            color = colors.textSecondary,
                                            fontSize = 10.sp,
                                            fontWeight = FontWeight.Medium,
                                            maxLines = 1,
                                            softWrap = false
                                        )
                                    }
                                }
                            }
                        }

                        is MermaidRenderOutcome.SyntaxError -> {
                            // Error state is synced into `renderError` above.
                            Spacer(modifier = Modifier.height(1.dp))
                        }

                        null -> {
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .height(140.dp),
                                contentAlignment = Alignment.Center
                            ) {
                                CircularProgressIndicator(
                                    modifier = Modifier.size(18.dp),
                                    strokeWidth = 2.dp,
                                    color = colors.textMuted
                                )
                            }
                        }
                    }
                }
            }
        } else {
            // Code View
            SelectionContainer {
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .horizontalScroll(rememberScrollState())
                        .padding(12.dp)
                ) {
                    Text(
                        text = code.trimEnd(),
                        color = colors.textPrimary,
                        fontSize = 12.5.sp,
                        fontFamily = FontFamily.Monospace,
                        lineHeight = 18.sp
                    )
                }
            }
        }
    }

    // Fullscreen Dialog Modal
    if (isFullscreen) {
        Dialog(
            onDismissRequest = { isFullscreen = false },
            properties = DialogProperties(usePlatformDefaultWidth = false)
        ) {
            Surface(
                modifier = Modifier.fillMaxSize(),
                color = colors.background
            ) {
                Column(modifier = Modifier.fillMaxSize()) {
                    // Dialog Top Bar
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .statusBarsPadding()
                            .padding(horizontal = 8.dp, vertical = 6.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        IconButton(onClick = { isFullscreen = false }) {
                            Icon(
                                imageVector = Icons.AutoMirrored.Filled.ArrowBack,
                                contentDescription = "返回".loc,
                                tint = colors.textPrimary
                            )
                        }

                        Text(
                            text = "Mermaid 架构图".loc,
                            color = colors.textPrimary,
                            fontSize = 16.sp,
                            fontWeight = FontWeight.SemiBold
                        )

                        TextButton(onClick = {
                            val formattedCode = if (code.endsWith("\n")) code else "$code\n"
                            clipboardManager.setText(AnnotatedString(formattedCode))
                            Toast.makeText(context, "代码已复制".loc, Toast.LENGTH_SHORT).show()
                        }) {
                            Text(
                                text = "复制源码".loc,
                                color = colors.accentIndigo,
                                fontSize = 13.sp,
                                fontWeight = FontWeight.Medium
                            )
                        }
                    }

                    HorizontalDivider(color = colors.border.copy(alpha = 0.4f))

                    // Fullscreen Diagram
                    MermaidWebViewContainer(
                        code = code,
                        isDark = isDark,
                        isFullscreen = true,
                        modifier = Modifier
                            .fillMaxWidth()
                            .weight(1f)
                    )
                }
            }
        }
    }
}

/**
 * Native Android WebView wrapper rendering Mermaid.js.
 */
@SuppressLint("SetJavaScriptEnabled")
@Composable
private fun MermaidWebViewContainer(
    code: String,
    isDark: Boolean = false,
    isFullscreen: Boolean = false,
    modifier: Modifier = Modifier,
    onHeightMeasured: ((Int) -> Unit)? = null,
    onError: ((String) -> Unit)? = null
) {
    val context = LocalContext.current
    val colors = AntigravityTheme.colors
    val htmlContent = remember(code, isDark, isFullscreen) {
        buildMermaidHtml(code = code, isDark = isDark, isFullscreen = isFullscreen)
    }
    val latestOnHeightMeasured by rememberUpdatedState(onHeightMeasured)
    val latestOnError by rememberUpdatedState(onError)
    val isReleased = remember { java.util.concurrent.atomic.AtomicBoolean(false) }
    var renderCrashed by remember(code, isDark, isFullscreen) { mutableStateOf(false) }
    var reloadGeneration by remember(code, isDark, isFullscreen) { mutableIntStateOf(0) }

    if (renderCrashed) {
        Box(
            modifier = modifier.padding(12.dp),
            contentAlignment = Alignment.Center
        ) {
            Row(
                modifier = Modifier
                    .clip(RoundedCornerShape(10.dp))
                    .background(colors.surface)
                    .border(0.7.dp, colors.border, RoundedCornerShape(10.dp))
                    .clickable {
                        renderCrashed = false
                        reloadGeneration++
                    }
                    .padding(horizontal = 14.dp, vertical = 10.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.Refresh,
                    contentDescription = null,
                    tint = colors.accentIndigo,
                    modifier = Modifier.size(16.dp)
                )
                Text(
                    text = "网页渲染已重置，点击重新加载".loc,
                    color = colors.textPrimary,
                    fontSize = 12.5.sp,
                    fontWeight = FontWeight.Medium
                )
            }
        }
        return
    }

    key(reloadGeneration) {
    AndroidView(
        modifier = modifier,
        factory = { ctx ->
            isReleased.set(false)
            val container = FrameLayout(ctx).apply {
                layoutParams = ViewGroup.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT,
                    ViewGroup.LayoutParams.MATCH_PARENT
                )
            }
            val created = WebViewSafety.createSafeWebView(ctx, "MermaidDiagramView")
            if (created == null) {
                renderCrashed = true
                return@AndroidView container
            }
            try {
            val appContext = ctx.applicationContext
            created.apply {
                layoutParams = FrameLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT,
                    ViewGroup.LayoutParams.MATCH_PARENT
                )
                setBackgroundColor(android.graphics.Color.TRANSPARENT)
                isVerticalScrollBarEnabled = false
                isHorizontalScrollBarEnabled = true

                webViewClient = object : WebViewClient() {
                    override fun shouldOverrideUrlLoading(view: WebView?, request: WebResourceRequest?): Boolean {
                        // Block all external and script-initiated navigations inside the Mermaid renderer.
                        return true
                    }

                    override fun shouldInterceptRequest(view: WebView?, request: WebResourceRequest?): WebResourceResponse? {
                        val reqUrl = request?.url
                        val scheme = reqUrl?.scheme?.lowercase().orEmpty()
                        val host = reqUrl?.host?.lowercase().orEmpty()
                        val path = reqUrl?.path.orEmpty()
                        if (scheme == "https" && host == MERMAID_SYNTHETIC_HOST && path == MERMAID_ASSET_PATH) {
                            return try {
                                val stream = appContext.assets.open("mermaid.min.js")
                                WebResourceResponse(
                                    "application/javascript",
                                    "UTF-8",
                                    200,
                                    "OK",
                                    mapOf("Cache-Control" to "public, max-age=86400, immutable"),
                                    stream
                                )
                            } catch (t: Throwable) {
                                DiagnosticLogStore.recordError("MermaidDiagramView", "Failed to load bundled mermaid.min.js", t)
                                WebResourceResponse(
                                    "text/plain",
                                    "UTF-8",
                                    404,
                                    "Not Found",
                                    emptyMap(),
                                    ByteArrayInputStream(ByteArray(0))
                                )
                            }
                        }
                        if (scheme == "data" || scheme == "blob") {
                            return super.shouldInterceptRequest(view, request)
                        }
                        return WebResourceResponse(
                            "text/plain",
                            "UTF-8",
                            403,
                            "Forbidden",
                            emptyMap(),
                            ByteArrayInputStream(ByteArray(0))
                        )
                    }

                    override fun onRenderProcessGone(view: WebView?, detail: RenderProcessGoneDetail?): Boolean {
                        DiagnosticLogStore.recordError(
                            "MermaidDiagramView",
                            "Mermaid WebView render process gone (didCrash=${detail?.didCrash()}, priority=${detail?.rendererPriorityAtExit()})",
                            null
                        )
                        if (isReleased.compareAndSet(false, true)) {
                            view?.let { wv ->
                                WebViewSafety.releaseSafeWebView(wv, listOf("AndroidBridge"), clearTouchListener = false)
                            }
                        }
                        renderCrashed = true
                        return true
                    }
                }

                settings.apply {
                    javaScriptEnabled = true
                    domStorageEnabled = false
                    databaseEnabled = false
                    allowFileAccess = false
                    allowContentAccess = false
                    @Suppress("DEPRECATION")
                    allowFileAccessFromFileURLs = false
                    @Suppress("DEPRECATION")
                    allowUniversalAccessFromFileURLs = false
                    mixedContentMode = WebSettings.MIXED_CONTENT_NEVER_ALLOW
                    loadWithOverviewMode = true
                    useWideViewPort = true
                    builtInZoomControls = true
                    displayZoomControls = false
                    cacheMode = WebSettings.LOAD_DEFAULT
                }

                addJavascriptInterface(
                    object {
                        private val bridgeMainHandler = Handler(Looper.getMainLooper())

                        @JavascriptInterface
                        fun postSize(height: Int, width: Int) {
                            if (isReleased.get()) return
                            bridgeMainHandler.post {
                                if (!isReleased.get()) {
                                    latestOnHeightMeasured?.invoke(height)
                                }
                            }
                        }

                        @JavascriptInterface
                        fun postError(error: String) {
                            if (isReleased.get()) return
                            bridgeMainHandler.post {
                                if (!isReleased.get()) {
                                    latestOnError?.invoke(error)
                                }
                            }
                        }
                    },
                    "AndroidBridge"
                )

                tag = htmlContent
                loadDataWithBaseURL(MERMAID_BASE_URL, htmlContent, "text/html", "UTF-8", null)
            }
            container.addView(created)
            } catch (t: Throwable) {
                DiagnosticLogStore.recordError("MermaidDiagramView", "Mermaid WebView configuration failed", t)
                WebViewSafety.releaseSafeWebView(created, listOf("AndroidBridge"), clearTouchListener = false)
                renderCrashed = true
            }
            container
        },
        update = { container ->
            if (!isReleased.get()) {
                val webView = container.getChildAt(0) as? WebView ?: return@AndroidView
                if (webView.tag != htmlContent) {
                    runCatching {
                        webView.tag = htmlContent
                        webView.loadDataWithBaseURL(MERMAID_BASE_URL, htmlContent, "text/html", "UTF-8", null)
                    }
                }
            }
        },
        onRelease = { container ->
            if (!isReleased.compareAndSet(false, true)) return@AndroidView
            (container.getChildAt(0) as? WebView)?.let { webView ->
                WebViewSafety.releaseSafeWebView(webView, listOf("AndroidBridge"), clearTouchListener = false)
            }
            runCatching { container.removeAllViews() }
        }
    )
    }
}

private const val MERMAID_SYNTHETIC_HOST = "appassets.androidplatform.net"
private const val MERMAID_BASE_ORIGIN = "https://$MERMAID_SYNTHETIC_HOST"
internal const val MERMAID_BASE_URL = "$MERMAID_BASE_ORIGIN/"
private const val MERMAID_ASSET_PATH = "/assets/mermaid.min.js"
internal const val MERMAID_SCRIPT_URL = "$MERMAID_BASE_ORIGIN$MERMAID_ASSET_PATH"
internal const val MERMAID_STRICT_CSP_META_TAG =
    """<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline' https://appassets.androidplatform.net; style-src 'unsafe-inline'; img-src data: blob:; font-src data:;">"""

/**
 * Serializes [value] as a JS/JSON double-quoted string literal safe to embed inside an inline
 * HTML `<script>` tag. Escapes `<` as `\u003c`, `>` as `\u003e`, plus `\u2028` and `\u2029` so
 * untrusted Mermaid code containing `</script>` cannot break out of the script element.
 */
internal fun escapeJsStringForInlineScript(value: String): String {
    val sb = StringBuilder(value.length + 16)
    sb.append('"')
    for (ch in value) {
        when (ch) {
            '\\' -> sb.append("\\\\")
            '"' -> sb.append("\\\"")
            '\b' -> sb.append("\\b")
            '\u000C' -> sb.append("\\f")
            '\n' -> sb.append("\\n")
            '\r' -> sb.append("\\r")
            '\t' -> sb.append("\\t")
            '<' -> sb.append("\\u003c")
            '>' -> sb.append("\\u003e")
            '\u2028' -> sb.append("\\u2028")
            '\u2029' -> sb.append("\\u2029")
            else -> {
                if (ch.code < 0x20) {
                    sb.append(String.format(Locale.US, "\\u%04x", ch.code))
                } else {
                    sb.append(ch)
                }
            }
        }
    }
    sb.append('"')
    return sb.toString()
}

/**
 * Builds HTML template bundling Mermaid.js served over a synthetic HTTPS origin via `shouldInterceptRequest`.
 */
internal fun buildMermaidHtml(code: String, isDark: Boolean, isFullscreen: Boolean): String {
    val escapedCodeJson = escapeJsStringForInlineScript(code)
    val escapedLoadErrorJson = escapeJsStringForInlineScript("未能加载 mermaid.min.js 引擎".loc)

    return """
        <!DOCTYPE html>
        <html>
        <head>
          <meta charset="utf-8">
          $MERMAID_STRICT_CSP_META_TAG
          <meta name="viewport" content="width=device-width, initial-scale=1.0, maximum-scale=5.0, user-scalable=yes">
          <style>
            :root {
              color-scheme: ${if (isDark) "dark" else "light"};
            }
            * {
              box-sizing: border-box;
              -webkit-touch-callout: none;
            }
            html, body {
              margin: 0;
              padding: 0;
              width: 100%;
              min-height: 100%;
              background: transparent;
              font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif;
              display: flex;
              justify-content: center;
              align-items: center;
            }
            #wrapper {
              width: 100%;
              display: flex;
              justify-content: center;
              align-items: center;
              padding: ${if (isFullscreen) "24px 16px" else "12px 8px"};
              overflow-x: auto;
              -webkit-overflow-scrolling: touch;
            }
            #container {
              display: block;
              width: 100%;
              max-width: 100%;
              text-align: center;
            }
            svg {
              max-width: 100%;
              height: auto !important;
              display: block;
              margin: 0 auto;
            }
            ${if (isFullscreen) "body.fullscreen svg { max-width: 95vw; }" else ""}
          </style>
          <script src="$MERMAID_SCRIPT_URL"></script>
        </head>
        <body class="${if (isFullscreen) "fullscreen" else ""}">
          <div id="wrapper">
            <div id="container"></div>
          </div>
          <script>
            (function() {
              const isDark = ${if (isDark) "true" else "false"};
              const rawCode = $escapedCodeJson;

              function reportError(err) {
                if (window.AndroidBridge && window.AndroidBridge.postError) {
                  window.AndroidBridge.postError(String(err));
                }
              }
              function reportSize(h, w) {
                if (window.AndroidBridge && window.AndroidBridge.postSize) {
                  window.AndroidBridge.postSize(Math.round(h), Math.round(w));
                }
              }

              if (typeof mermaid === 'undefined') {
                reportError($escapedLoadErrorJson);
                return;
              }

              function repairMermaid(code) {
                if (!code || typeof code !== 'string') return code;
                try {
                  const lines = code.split('\n');
                  const repairedLines = lines.map(function(line) {
                    let l = line;
                    const trimmed = l.trim();
                    if (trimmed.indexOf('%%') === 0 || trimmed.indexOf('graph ') === 0 || trimmed.indexOf('flowchart ') === 0 || trimmed.indexOf('sequenceDiagram') === 0 || trimmed.indexOf('classDiagram') === 0 || trimmed.indexOf('stateDiagram') === 0 || trimmed.indexOf('erDiagram') === 0) {
                      return l;
                    }

                    const stashedStrings = [];
                    l = l.replace(/"([^"\\]*(?:\\.[^"\\]*)*)"/g, function(match) {
                      const token = '___STR_' + stashedStrings.length + '___';
                      stashedStrings.push(match);
                      return token;
                    });

                    // Subgraph with unquoted sensitive characters: subgraph ID[content]
                    l = l.replace(/^(\s*subgraph\s+)([A-Za-z0-9_\-\u4e00-\u9fa5]+)\s*\[([^\[\]\r\n]+)\](?=[^\]]|${'$'})/g, function(match, prefix, id, content) {
                      const cTrim = content.trim();
                      if (cTrim.indexOf('___STR_') === 0 && cTrim.slice(-3) === '___') return match;
                      if (/[()[\]{}+*#;:]/.test(cTrim)) {
                        const safe = cTrim.replace(/"/g, "'");
                        const token = '___STR_' + stashedStrings.length + '___';
                        stashedStrings.push('"' + safe + '"');
                        return prefix + id + '[' + token + ']';
                      }
                      return match;
                    });

                    // Bare subgraph title without brackets containing sensitive characters (e.g. subgraph Container 1: 40ft FCL (4,000 Gallons))
                    l = l.replace(/^(\s*subgraph\s+)([^\r\n]+)${'$'}/g, function(match, prefix, rest) {
                      const rTrim = rest.trim();
                      if (!rTrim || rTrim.indexOf('[') !== -1) return match;
                      if (rTrim.indexOf('___STR_') === 0 && rTrim.slice(-3) === '___') return match;
                      if (/[()[\]{}+*#;:,]/.test(rTrim)) {
                        const safe = rTrim.replace(/"/g, "'");
                        const token = '___STR_' + stashedStrings.length + '___';
                        stashedStrings.push('"' + safe + '"');
                        return prefix + token;
                      }
                      return match;
                    });

                    // Double curly braces (Hexagon): ID{{content}}
                    l = l.replace(/(^|[>\s\-|&,;])([A-Za-z0-9_\-\u4e00-\u9fa5]+)\s*\{\{([^{}\r\n]+)\}\}(?=[^}]|${'$'})/g, function(match, prefix, id, content) {
                      const cTrim = content.trim();
                      if (cTrim.indexOf('___STR_') === 0 && cTrim.slice(-3) === '___') return match;
                      if (/[()[\]{}+*#;:]/.test(cTrim)) {
                        const safe = cTrim.replace(/"/g, "'");
                        const token = '___STR_' + stashedStrings.length + '___';
                        stashedStrings.push('"' + safe + '"');
                        return prefix + id + '{{' + token + '}}';
                      }
                      return match;
                    });

                    // Single curly braces (Rhombus/Diamond): ID{content}
                    l = l.replace(/(^|[>\s\-|&,;])([A-Za-z0-9_\-\u4e00-\u9fa5]+)\s*\{([^{}\r\n]+)\}(?=[^}]|${'$'})/g, function(match, prefix, id, content) {
                      const cTrim = content.trim();
                      if (cTrim.indexOf('___STR_') === 0 && cTrim.slice(-3) === '___') return match;
                      if (/[()[\]{}+*#;:]/.test(cTrim)) {
                        const safe = cTrim.replace(/"/g, "'");
                        const token = '___STR_' + stashedStrings.length + '___';
                        stashedStrings.push('"' + safe + '"');
                        return prefix + id + '{' + token + '}';
                      }
                      return match;
                    });

                    // Square brackets: ID[content]
                    l = l.replace(/(^|[>\s\-|&,;])([A-Za-z0-9_\-\u4e00-\u9fa5]+)\s*\[([^\[\]\r\n]+)\](?=[^\]]|${'$'})/g, function(match, prefix, id, content) {
                      const cTrim = content.trim();
                      if (cTrim.indexOf('___STR_') === 0 && cTrim.slice(-3) === '___') return match;
                      if (cTrim.indexOf('(') === 0 && cTrim.slice(-1) === ')') return match;
                      if (/[()[\]{}+*#;:]/.test(cTrim)) {
                        const safe = cTrim.replace(/"/g, "'");
                        const token = '___STR_' + stashedStrings.length + '___';
                        stashedStrings.push('"' + safe + '"');
                        return prefix + id + '[' + token + ']';
                      }
                      return match;
                    });

                    // Round parentheses with nested parentheses: ID(outer (inner) tail)
                    l = l.replace(/(^|[>\s\-|&,;])([A-Za-z0-9_\-\u4e00-\u9fa5]+)\s*\((?![(\[])([^()\r\n]*\([^()\r\n]*\)[^()\r\n]*)\)/g, function(match, prefix, id, content) {
                      const cTrim = content.trim();
                      if (cTrim.indexOf('___STR_') === 0 && cTrim.slice(-3) === '___') return match;
                      const safe = cTrim.replace(/"/g, "'");
                      const token = '___STR_' + stashedStrings.length + '___';
                      stashedStrings.push('"' + safe + '"');
                      return prefix + id + '(' + token + ')';
                    });

                    // Round parentheses: ID(content)
                    l = l.replace(/(^|[>\s\-|&,;])([A-Za-z0-9_\-\u4e00-\u9fa5]+)\s*\(([^()\r\n]+)\)(?=[^)]|${'$'})/g, function(match, prefix, id, content) {
                      const cTrim = content.trim();
                      if (cTrim.indexOf('___STR_') === 0 && cTrim.slice(-3) === '___') return match;
                      if (cTrim.indexOf('[') === 0 && cTrim.slice(-1) === ']') return match;
                      if (/[()[\]{}+*#;:]/.test(cTrim)) {
                        const safe = cTrim.replace(/"/g, "'");
                        const token = '___STR_' + stashedStrings.length + '___';
                        stashedStrings.push('"' + safe + '"');
                        return prefix + id + '(' + token + ')';
                      }
                      return match;
                    });

                    // Restore stashed strings
                    for (let i = 0; i < stashedStrings.length; i++) {
                      l = l.split('___STR_' + i + '___').join(stashedStrings[i]);
                    }

                    return l;
                  });

                  return repairedLines.join('\n');
                } catch (e) {
                  return code;
                }
              }

              try {
                mermaid.initialize({
                  startOnLoad: false,
                  securityLevel: 'strict',
                  theme: isDark ? 'dark' : 'default',
                  themeVariables: isDark ? {
                    darkMode: true,
                    background: 'transparent',
                    primaryColor: '#1e293b',
                    primaryTextColor: '#f8fafc',
                    primaryBorderColor: '#475569',
                    lineColor: '#94a3b8',
                    secondaryColor: '#334155',
                    tertiaryColor: '#0f172a'
                  } : {
                    darkMode: false,
                    background: 'transparent',
                    primaryColor: '#f1f5f9',
                    primaryTextColor: '#0f172a',
                    primaryBorderColor: '#cbd5e1',
                    lineColor: '#64748b',
                    secondaryColor: '#f8fafc',
                    tertiaryColor: '#ffffff'
                  }
                });

                function cleanupMermaidTemp(id) {
                  if (id) {
                    ['d' + id, id, 'i' + id].forEach(function(elId) {
                      const el = document.getElementById(elId);
                      if (el) el.remove();
                    });
                  }
                  document.querySelectorAll('body > [id^="dmermaid_"], body > svg[id^="mermaid_"], body > iframe[id^="imermaid_"]').forEach(function(el) {
                    el.remove();
                  });
                }

                function doRender(targetCode, isRetry) {
                  const id = 'mermaid_' + Math.random().toString(36).substring(2, 9);
                  mermaid.render(id, targetCode).then(function(result) {
                    cleanupMermaidTemp(id);
                    const container = document.getElementById('container');
                    container.innerHTML = result.svg;

                    setTimeout(function() {
                      let h = 200, w = 300;
                      const svgEl = container.querySelector('svg');
                      if (svgEl) {
                        const rect = svgEl.getBoundingClientRect();
                        h = Math.ceil(rect.height || svgEl.clientHeight || 200) + 20;
                        w = Math.ceil(rect.width || svgEl.clientWidth || 300);
                      } else {
                        h = Math.ceil(document.body.scrollHeight || 200);
                      }
                      reportSize(h, w);
                    }, 60);
                  }).catch(function(err) {
                    cleanupMermaidTemp(id);
                    if (!isRetry) {
                      const repaired = repairMermaid(targetCode);
                      if (repaired && repaired !== targetCode) {
                        doRender(repaired, true);
                        return;
                      }
                    }
                    const msg = (err && err.message) ? err.message : String(err);
                    reportError(msg);
                  });
                }

                if (typeof mermaid.parse === 'function') {
                  Promise.resolve().then(function() {
                    return mermaid.parse(rawCode);
                  }).then(function(ok) {
                    if (ok === false) throw new Error('Mermaid syntax error');
                    doRender(rawCode, false);
                  }).catch(function(parseErr) {
                    const repaired = repairMermaid(rawCode);
                    if (repaired && repaired !== rawCode) {
                      Promise.resolve().then(function() {
                        return mermaid.parse(repaired);
                      }).then(function(ok) {
                        if (ok === false) throw parseErr;
                        doRender(repaired, true);
                      }).catch(function(retryParseErr) {
                        const msg = (retryParseErr && retryParseErr.message) ? retryParseErr.message : String(retryParseErr);
                        reportError(msg);
                      });
                    } else {
                      const msg = (parseErr && parseErr.message) ? parseErr.message : String(parseErr);
                      reportError(msg);
                    }
                  });
                } else {
                  doRender(rawCode, false);
                }
              } catch (e) {
                reportError(String(e));
              }
            })();
          </script>
        </body>
        </html>
    """.trimIndent()
}
