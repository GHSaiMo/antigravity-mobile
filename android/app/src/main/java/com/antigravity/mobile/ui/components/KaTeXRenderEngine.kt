package com.antigravity.mobile.ui.components

import android.annotation.SuppressLint
import android.app.Activity
import android.content.ComponentCallbacks2
import android.content.Context
import android.content.ContextWrapper
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color as AndroidColor
import android.os.Handler
import android.os.Looper
import android.util.LruCache
import android.view.View
import android.view.ViewGroup
import android.webkit.JavascriptInterface
import android.webkit.RenderProcessGoneDetail
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.FrameLayout
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asAndroidBitmap
import androidx.compose.ui.graphics.asImageBitmap
import com.antigravity.mobile.data.service.DiagnosticLogStore
import com.antigravity.mobile.data.service.MathSymbolProcessor
import com.antigravity.mobile.ui.util.SafeWebViewContextWrapper
import com.antigravity.mobile.ui.util.WebViewSafety
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import java.io.ByteArrayInputStream
import java.lang.ref.WeakReference
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.atomic.AtomicLong
import kotlin.math.ceil
import kotlin.math.max
import kotlin.math.min
import kotlin.math.roundToInt

/**
 * Rendered KaTeX formula bitmap and typographic layout metrics for Jetpack Compose.
 */
data class RenderedMathFormula(
    val imageBitmap: ImageBitmap,
    val widthDp: Float,
    val heightDp: Float,
    val baselineFromBottomDp: Float,
    val isMonochrome: Boolean
)

/**
 * Global singleton offscreen KaTeX renderer backed by a single lazily-created software-layered WebView.
 * Produces transparent high-DPI ImageBitmaps cached in an LruCache so LazyColumn scrolling,
 * theme switching, and share-card exports stay 120fps without embedding WebViews per formula.
 */
object KaTeXRenderEngine {
    private const val MAX_CACHE_BYTES = 24 * 1024 * 1024 // 24 MiB bitmap budget
    private const val MIN_ENTRY_BYTES = 1024

    private data class CacheEntry(
        val formula: RenderedMathFormula?,
        val byteSize: Int = estimateEntryBytes(formula)
    )

    private fun estimateEntryBytes(formula: RenderedMathFormula?): Int {
        if (formula == null) return MIN_ENTRY_BYTES
        val bmp = formula.imageBitmap
        val allocBytes = runCatching { bmp.asAndroidBitmap().allocationByteCount }.getOrNull()
        val rawBytes = allocBytes ?: (bmp.width * bmp.height * 4)
        return rawBytes.coerceAtLeast(MIN_ENTRY_BYTES)
    }

    private val cache = object : LruCache<String, CacheEntry>(MAX_CACHE_BYTES) {
        override fun sizeOf(key: String, value: CacheEntry): Int =
            value.byteSize.coerceAtLeast(MIN_ENTRY_BYTES)
    }

    fun trimMemory(level: Int) {
        @Suppress("DEPRECATION")
        when {
            level >= ComponentCallbacks2.TRIM_MEMORY_RUNNING_CRITICAL ||
                level >= ComponentCallbacks2.TRIM_MEMORY_UI_HIDDEN -> {
                cache.evictAll()
            }
            level >= ComponentCallbacks2.TRIM_MEMORY_RUNNING_LOW -> {
                cache.trimToSize(MAX_CACHE_BYTES / 2)
            }
        }
    }
    private val inFlight = ConcurrentHashMap<String, CompletableDeferred<RenderedMathFormula?>>()
    private val renderMutex = Mutex()
    private val mainHandler = Handler(Looper.getMainLooper())
    private val requestSeq = AtomicLong(1L)

    @Volatile
    private var webView: WebView? = null
    @Volatile
    private var hostContainer: FrameLayout? = null
    @Volatile
    private var hostDecorRef: WeakReference<ViewGroup>? = null
    @Volatile
    private var pageReadyDeferred: CompletableDeferred<Boolean>? = null
    private val rendererCrashGen = AtomicLong(0L)

    private data class MeasureResult(
        val ok: Boolean,
        val widthCss: Float,
        val heightCss: Float,
        val baselineFromBottomCss: Float
    )

    private val pendingMeasures = ConcurrentHashMap<Long, CompletableDeferred<MeasureResult>>()

    fun cacheKey(latex: String, displayMode: Boolean, fontSizeSp: Float, isDark: Boolean): String {
        val normalized = MathSymbolProcessor.sanitizeForKaTeX(latex)
        val bucketFont = (fontSizeSp * 2f).roundToInt() / 2f
        val monochrome = !MathSymbolProcessor.hasExplicitColor(normalized)
        val themeTag = if (monochrome) "M" else if (isDark) "D" else "L"
        val modeTag = if (displayMode) "B" else "I"
        return "$modeTag|$themeTag|$bucketFont|$normalized"
    }

    fun cached(latex: String, displayMode: Boolean, fontSizeSp: Float, isDark: Boolean): RenderedMathFormula? {
        val key = cacheKey(latex, displayMode, fontSizeSp, isDark)
        return cache.get(key)?.formula
    }

    suspend fun render(
        context: Context,
        latex: String,
        displayMode: Boolean,
        fontSizeSp: Float,
        density: Float,
        isDark: Boolean
    ): RenderedMathFormula? {
        val normalized = MathSymbolProcessor.sanitizeForKaTeX(latex)
        if (normalized.isEmpty()) return null

        val key = cacheKey(normalized, displayMode, fontSizeSp, isDark)
        cache.get(key)?.let { return it.formula }

        return runSingleFlight(
            inFlight = inFlight,
            key = key,
            fallbackOnCancel = null
        ) {
            try {
                renderMutex.withLock {
                    cache.get(key)?.let { return@withLock it.formula }
                    val crashGenBefore = rendererCrashGen.get()
                    renderSingleFormula(
                        context = context,
                        latex = normalized,
                        displayMode = displayMode,
                        fontSizeSp = (fontSizeSp * 2f).roundToInt() / 2f,
                        density = density.coerceIn(1f, 4f),
                        isDark = isDark
                    ).also { rendered ->
                        if (rendered != null || (webView != null && rendererCrashGen.get() == crashGenBefore)) {
                            cache.put(key, CacheEntry(rendered))
                        }
                    }
                }
            } catch (ce: CancellationException) {
                throw ce
            } catch (t: Throwable) {
                DiagnosticLogStore.recordError("KaTeXRenderEngine", "KaTeX render failed", t)
                null
            }
        }
    }

    internal suspend fun <K : Any, V> runSingleFlight(
        inFlight: ConcurrentHashMap<K, CompletableDeferred<V>>,
        key: K,
        fallbackOnCancel: V,
        block: suspend () -> V
    ): V {
        val newDeferred = CompletableDeferred<V>()
        val existing = inFlight.putIfAbsent(key, newDeferred)
        if (existing != null) {
            return existing.await()
        }
        var result: V = fallbackOnCancel
        try {
            result = block()
            return result
        } catch (ce: CancellationException) {
            throw ce
        } finally {
            inFlight.remove(key, newDeferred)
            if (!newDeferred.isCompleted) {
                newDeferred.complete(result)
            }
        }
    }

    private fun findActivity(context: Context): Activity? {
        var cur: Context? = context
        while (cur is ContextWrapper) {
            if (cur is Activity) return cur
            cur = cur.baseContext
        }
        return null
    }

    @SuppressLint("SetJavaScriptEnabled")
    private suspend fun ensureWebViewReady(context: Context): WebView? {
        val ready = withContext(Dispatchers.Main) {
            val existing = webView
            if (existing != null) {
                attachToActivityDecorIfNeeded(context, existing)
                return@withContext pageReadyDeferred
            }

            val deferred = CompletableDeferred<Boolean>()
            pageReadyDeferred = deferred

            val appCtx = context.applicationContext
            val created = WebViewSafety.createSafeWebView(context, "KaTeXRenderEngine")
            if (created == null) {
                pageReadyDeferred = null
                deferred.complete(false)
                return@withContext null
            }
            val wv = try {
                created.apply {
                    setBackgroundColor(AndroidColor.TRANSPARENT)
                    // Software layer guarantees deterministic synchronous Canvas drawing even offscreen.
                    // Keep WebView at alpha = 1.0f inside an offscreen 1x1 container so drawn pixels stay 100% opaque.
                    setLayerType(View.LAYER_TYPE_SOFTWARE, null)
                    alpha = 1.0f
                    isClickable = false
                    isFocusable = false
                    importantForAccessibility = View.IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS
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
                        cacheMode = WebSettings.LOAD_NO_CACHE
                        textZoom = 100
                        useWideViewPort = false
                        loadWithOverviewMode = false
                        builtInZoomControls = false
                        displayZoomControls = false
                    }
                    addJavascriptInterface(JsBridge(), "KaTeXBridge")
                    webViewClient = object : WebViewClient() {
                        override fun shouldOverrideUrlLoading(view: WebView?, request: WebResourceRequest?): Boolean {
                            // Block all external and script-initiated navigations inside the KaTeX renderer.
                            return true
                        }

                        override fun shouldInterceptRequest(view: WebView?, request: WebResourceRequest?): WebResourceResponse? {
                            val reqUrl = request?.url
                            val rawPath = reqUrl?.encodedPath ?: reqUrl?.path
                            val resolved = resolveKaTeXAsset(reqUrl?.scheme, reqUrl?.host, rawPath)
                                ?: return WebResourceResponse(
                                    "text/plain",
                                    "UTF-8",
                                    403,
                                    "Forbidden",
                                    emptyMap(),
                                    ByteArrayInputStream(ByteArray(0))
                                )
                            resolved.inlineBody?.let { body ->
                                return WebResourceResponse(
                                    resolved.mimeType,
                                    resolved.encoding,
                                    200,
                                    "OK",
                                    mapOf("Cache-Control" to "no-store"),
                                    ByteArrayInputStream(body.toByteArray(Charsets.UTF_8))
                                )
                            }
                            val assetPath = resolved.assetPath ?: return WebResourceResponse(
                                "text/plain",
                                "UTF-8",
                                404,
                                "Not Found",
                                emptyMap(),
                                ByteArrayInputStream(ByteArray(0))
                            )
                            return try {
                                val stream = appCtx.assets.open(assetPath)
                                WebResourceResponse(
                                    resolved.mimeType,
                                    resolved.encoding,
                                    200,
                                    "OK",
                                    mapOf("Cache-Control" to "no-store"),
                                    stream
                                )
                            } catch (t: Throwable) {
                                DiagnosticLogStore.recordError("KaTeXRenderEngine", "Failed to load bundled KaTeX asset: $assetPath", t)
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

                        override fun onPageFinished(view: WebView?, url: String?) {
                            super.onPageFinished(view, url)
                            deferred.complete(true)
                        }

                        override fun onRenderProcessGone(view: WebView?, detail: RenderProcessGoneDetail?): Boolean {
                            handleRendererCrashLocked(view)
                            deferred.complete(false)
                            return true
                        }
                    }
                    val initPxW = 1200
                    val initPxH = 600
                    layoutParams = FrameLayout.LayoutParams(initPxW, initPxH)
                    measure(
                        View.MeasureSpec.makeMeasureSpec(initPxW, View.MeasureSpec.EXACTLY),
                        View.MeasureSpec.makeMeasureSpec(initPxH, View.MeasureSpec.EXACTLY)
                    )
                    layout(0, 0, initPxW, initPxH)
                }
            } catch (t: Throwable) {
                DiagnosticLogStore.recordError("KaTeXRenderEngine", "KaTeX WebView setup failed", t)
                WebViewSafety.releaseSafeWebView(created, listOf("KaTeXBridge"), clearTouchListener = false)
                pageReadyDeferred = null
                deferred.complete(false)
                return@withContext null
            }

            try {
                val container = FrameLayout(appCtx).apply {
                    layoutParams = FrameLayout.LayoutParams(1, 1)
                    translationX = -20000f
                    clipChildren = true
                    clipToPadding = true
                    isClickable = false
                    isFocusable = false
                    importantForAccessibility = View.IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS
                    addView(wv)
                }

                webView = wv
                hostContainer = container
                attachToActivityDecorIfNeeded(context, wv)
                wv.loadDataWithBaseURL(
                    KATEX_BASE_URL,
                    RENDERER_HTML,
                    "text/html",
                    "UTF-8",
                    null
                )
                deferred
            } catch (t: Throwable) {
                DiagnosticLogStore.recordError("KaTeXRenderEngine", "KaTeX WebView attach/load failed", t)
                handleRendererCrashLocked(wv)
                deferred.complete(false)
                null
            }
        } ?: return null

        val ok = withTimeoutOrNull(6000L) { ready.await() } == true
        return if (ok) webView else null
    }

    private fun attachToActivityDecorIfNeeded(context: Context, wv: WebView) {
        val container = hostContainer ?: return
        val activity = findActivity(context) ?: return
        if (activity.isFinishing || activity.isDestroyed) return
        val decor = activity.window?.decorView as? ViewGroup ?: return
        val currentHost = hostDecorRef?.get()
        if (currentHost === decor && container.parent === decor) return
        runCatching {
            (container.parent as? ViewGroup)?.removeView(container)
            decor.addView(container, 0)
            hostDecorRef = WeakReference(decor)
        }
    }

    /** Cleanly tears down a crashed offscreen WebView so the app process survives and next render recreates it. */
    private fun handleRendererCrashLocked(crashedView: WebView?) {
        rendererCrashGen.incrementAndGet()
        val current = webView
        val target = crashedView ?: current
        if (current == null || target === current) {
            webView = null
            val container = hostContainer
            hostContainer = null
            hostDecorRef = null
            pageReadyDeferred?.complete(false)
            pageReadyDeferred = null
            runCatching {
                (container?.parent as? ViewGroup)?.removeView(container)
            }
        }
        target?.let { wv ->
            WebViewSafety.releaseSafeWebView(wv, listOf("KaTeXBridge"), clearTouchListener = false)
        }
        val failed = MeasureResult(false, 0f, 0f, 0f)
        val keys = pendingMeasures.keys.toList()
        for (id in keys) {
            pendingMeasures.remove(id)?.complete(failed)
        }
    }

    /** Detaches the singleton offscreen host container from a destroying Activity's DecorView. */
    fun detachFromActivity(activity: Activity) {
        val container = hostContainer ?: return
        val decor = activity.window?.decorView as? ViewGroup
        if (decor != null && container.parent === decor) {
            decor.removeView(container)
        }
        if (decor == null || hostDecorRef?.get() === decor) {
            hostDecorRef = null
        }
        (webView?.context as? SafeWebViewContextWrapper)?.detachFromActivity()
    }

    private suspend fun renderSingleFormula(
        context: Context,
        latex: String,
        displayMode: Boolean,
        fontSizeSp: Float,
        density: Float,
        isDark: Boolean
    ): RenderedMathFormula? {
        val wv = ensureWebViewReady(context) ?: return null
        val isMonochrome = !MathSymbolProcessor.hasExplicitColor(latex)
        val colorHex = if (isMonochrome) "#000000" else if (isDark) "#F2F2F7" else "#1C1C1E"
        val reqId = requestSeq.getAndIncrement()
        val measureDeferred = CompletableDeferred<MeasureResult>()
        pendingMeasures[reqId] = measureDeferred

        val measure = try {
            withContext(Dispatchers.Main) {
                runCatching {
                    attachToActivityDecorIfNeeded(context, wv)
                    val script = buildRenderFormulaCall(
                        reqId = reqId,
                        latex = latex,
                        displayMode = displayMode,
                        fontSizeSp = fontSizeSp,
                        colorHex = colorHex
                    )
                    wv.evaluateJavascript(script, null)
                }.onFailure { t ->
                    DiagnosticLogStore.recordError("KaTeXRenderEngine", "KaTeX evaluateJavascript failed", t)
                    measureDeferred.complete(MeasureResult(false, 0f, 0f, 0f))
                }
            }

            withTimeoutOrNull(4000L) { measureDeferred.await() }
        } finally {
            pendingMeasures.remove(reqId)
        }
        if (measure == null || !measure.ok || measure.widthCss <= 1f || measure.heightCss <= 1f) {
            return null
        }

        val targetDpW = min(ceil(measure.widthCss.toDouble()).toFloat(), 2200f)
        val targetDpH = min(ceil(measure.heightCss.toDouble()).toFloat(), 1400f)
        val pxW = max(2, min(ceil((targetDpW * density).toDouble()).toInt(), 3600))
        val pxH = max(2, min(ceil((targetDpH * density).toDouble()).toInt(), 2400))

        val bitmapDeferred = CompletableDeferred<Bitmap?>()
        withContext(Dispatchers.Main) {
            val needW = max(pxW + 16, (1000 * density).toInt())
            val needH = max(pxH + 16, (400 * density).toInt())
            if (wv.width < pxW || wv.height < pxH) {
                wv.layoutParams = FrameLayout.LayoutParams(needW, needH)
                wv.measure(
                    View.MeasureSpec.makeMeasureSpec(needW, View.MeasureSpec.EXACTLY),
                    View.MeasureSpec.makeMeasureSpec(needH, View.MeasureSpec.EXACTLY)
                )
                wv.layout(0, 0, needW, needH)
            }
            wv.invalidate()

            val captureAction = Runnable {
                try {
                    val bmp = Bitmap.createBitmap(pxW, pxH, Bitmap.Config.ARGB_8888)
                    val canvas = Canvas(bmp)
                    wv.scrollTo(0, 0)
                    wv.draw(canvas)
                    bitmapDeferred.complete(bmp)
                } catch (_: Throwable) {
                    bitmapDeferred.complete(null)
                }
            }

            try {
                wv.postVisualStateCallback(reqId, object : WebView.VisualStateCallback() {
                    override fun onComplete(requestId: Long) {
                        mainHandler.postDelayed(captureAction, 16L)
                    }
                })
            } catch (_: Throwable) {
                mainHandler.postDelayed(captureAction, 32L)
            }
        }

        val rawBitmap = withTimeoutOrNull(2500L) { bitmapDeferred.await() } ?: return null
        val finalBitmap = withContext(Dispatchers.Default) {
            normalizeBitmapTransparency(rawBitmap, isMonochrome)
        } ?: return null
        return RenderedMathFormula(
            imageBitmap = finalBitmap.asImageBitmap(),
            widthDp = targetDpW,
            heightDp = targetDpH,
            baselineFromBottomDp = measure.baselineFromBottomCss.coerceIn(0f, targetDpH),
            isMonochrome = isMonochrome
        )
    }

    /**
     * Verifies the captured bitmap has visible pixels; if a device's WebView baked an opaque white
     * background onto a monochrome formula, converts white-matte luminance into crisp transparent alpha.
     */
    private fun normalizeBitmapTransparency(bmp: Bitmap, isMonochrome: Boolean): Bitmap? {
        val w = bmp.width
        val h = bmp.height
        if (w <= 0 || h <= 0) return null
        val pixels = IntArray(w * h)
        bmp.getPixels(pixels, 0, w, 0, 0, w, h)

        val corners = intArrayOf(pixels[0], pixels[w - 1], pixels[(h - 1) * w], pixels[w * h - 1])
        val hasOpaqueWhiteBg = isMonochrome && corners.all { p ->
            val a = (p ushr 24) and 0xFF
            val r = (p ushr 16) and 0xFF
            val g = (p ushr 8) and 0xFF
            val b = p and 0xFF
            a >= 250 && r >= 250 && g >= 250 && b >= 250
        }

        var visibleCount = 0
        if (hasOpaqueWhiteBg) {
            for (i in pixels.indices) {
                val p = pixels[i]
                val r = (p ushr 16) and 0xFF
                val g = (p ushr 8) and 0xFF
                val b = p and 0xFF
                val luma = (r * 77 + g * 150 + b * 29) shr 8
                val alpha = (255 - luma).coerceIn(0, 255)
                if (alpha <= 2) {
                    pixels[i] = 0
                } else {
                    pixels[i] = (alpha shl 24)
                    visibleCount++
                }
            }
            if (visibleCount == 0) return null
            bmp.setPixels(pixels, 0, w, 0, 0, w, h)
            return bmp
        }

        for (p in pixels) {
            if (((p ushr 24) and 0xFF) > 8) {
                visibleCount++
                break
            }
        }
        return if (visibleCount > 0) bmp else null
    }

    private class JsBridge {
        @JavascriptInterface
        fun onRendered(reqId: Long, ok: Boolean, widthCss: Float, heightCss: Float, baselineFromBottomCss: Float) {
            pendingMeasures[reqId]?.complete(
                MeasureResult(
                    ok = ok,
                    widthCss = widthCss,
                    heightCss = heightCss,
                    baselineFromBottomCss = baselineFromBottomCss
                )
            )
        }
    }

    internal const val KATEX_SYNTHETIC_HOST = "katex.local"
    internal const val KATEX_BASE_ORIGIN = "https://$KATEX_SYNTHETIC_HOST"
    internal const val KATEX_BASE_URL = "$KATEX_BASE_ORIGIN/"
    internal const val KATEX_STRICT_CSP_META_TAG =
        """<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src https://katex.local; style-src https://katex.local 'unsafe-inline'; font-src https://katex.local; img-src 'none'; connect-src 'none'; frame-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none';">"""

    private val SAFE_FONT_PATH_REGEX = Regex("""^/fonts/([A-Za-z0-9_-]+)\.(woff2|woff|ttf)$""")

    internal data class ResolvedKaTeXAsset(
        val assetPath: String?,
        val inlineBody: String?,
        val mimeType: String,
        val encoding: String?
    )

    /**
     * Resolves requests against the synthetic HTTPS origin `https://katex.local/` to strictly
     * allowlisted bundled KaTeX assets or the in-memory bootstrap script. Any external origin,
     * non-HTTPS scheme, path traversal, percent-encoding trick, or unmapped path returns `null`
     * so `shouldInterceptRequest` responds with `403 Forbidden`.
     */
    internal fun resolveKaTeXAsset(scheme: String?, host: String?, rawPath: String?): ResolvedKaTeXAsset? {
        if (!scheme.equals("https", ignoreCase = true)) return null
        if (!host.equals(KATEX_SYNTHETIC_HOST, ignoreCase = true)) return null
        val path = rawPath ?: return null
        if (!path.startsWith("/") || path.contains("..") || path.contains('\\') ||
            path.contains('%') || path.contains("//") || path.contains('?') ||
            path.contains('#') || path.any { it.code < 0x20 }
        ) {
            return null
        }
        return when (path) {
            "/katex.min.css" -> ResolvedKaTeXAsset(
                assetPath = "katex/katex.min.css",
                inlineBody = null,
                mimeType = "text/css",
                encoding = "UTF-8"
            )
            "/katex.min.js" -> ResolvedKaTeXAsset(
                assetPath = "katex/katex.min.js",
                inlineBody = null,
                mimeType = "application/javascript",
                encoding = "UTF-8"
            )
            "/mhchem.min.js" -> ResolvedKaTeXAsset(
                assetPath = "katex/mhchem.min.js",
                inlineBody = null,
                mimeType = "application/javascript",
                encoding = "UTF-8"
            )
            "/bootstrap.js" -> ResolvedKaTeXAsset(
                assetPath = null,
                inlineBody = BOOTSTRAP_JS,
                mimeType = "application/javascript",
                encoding = "UTF-8"
            )
            else -> {
                val match = SAFE_FONT_PATH_REGEX.matchEntire(path) ?: return null
                val fontBase = match.groupValues[1]
                val ext = match.groupValues[2].lowercase()
                val mime = when (ext) {
                    "woff2" -> "font/woff2"
                    "woff" -> "font/woff"
                    "ttf" -> "font/ttf"
                    else -> return null
                }
                ResolvedKaTeXAsset(
                    assetPath = "katex/fonts/$fontBase.$ext",
                    inlineBody = null,
                    mimeType = mime,
                    encoding = null
                )
            }
        }
    }

    internal fun buildRenderFormulaCall(
        reqId: Long,
        latex: String,
        displayMode: Boolean,
        fontSizeSp: Float,
        colorHex: String
    ): String {
        val safeFontSize = if (fontSizeSp.isFinite() && fontSizeSp > 0f) fontSizeSp else 14f
        val jsLatex = escapeJsStringForInlineScript(latex)
        val jsColor = escapeJsStringForInlineScript(colorHex)
        return "window.__renderFormula($reqId, $jsLatex, $displayMode, $safeFontSize, $jsColor);"
    }

    internal const val BOOTSTRAP_JS = """
window.__renderFormula = async function(reqId, latex, displayMode, fontSizePx, textColorHex) {
  try {
    if (typeof katex === 'undefined') {
      KaTeXBridge.onRendered(reqId, false, 0, 0, 0);
      return;
    }
    const stage = document.getElementById('stage');
    const formulaEl = document.getElementById('formula');
    const probe = document.getElementById('baseline-probe');
    stage.className = displayMode ? 'display-mode' : '';
    stage.style.fontSize = fontSizePx + 'px';
    stage.style.color = textColorHex || '#000000';
    formulaEl.textContent = '';
    katex.render(latex, formulaEl, {
      displayMode: !!displayMode,
      throwOnError: true,
      strict: 'ignore',
      trust: false,
      output: 'html',
      maxSize: 50,
      maxExpand: 300
    });
    void formulaEl.offsetWidth;
    if (document.fonts && document.fonts.ready) {
      try { await document.fonts.ready; } catch (_) {}
    }
    await new Promise(function(resolve) {
      requestAnimationFrame(function() {
        requestAnimationFrame(resolve);
      });
    });
    if (document.fonts && document.fonts.ready) {
      try { await document.fonts.ready; } catch (_) {}
    }
    const stageRect = stage.getBoundingClientRect();
    const katexEl = formulaEl.querySelector('.katex-html') || formulaEl;
    const formulaRect = formulaEl.getBoundingClientRect();
    const katexRect = katexEl.getBoundingClientRect();
    const probeRect = probe.getBoundingClientRect();
    const w = Math.ceil(Math.max(stageRect.width, formulaRect.right, katexRect.right) + 4);
    const h = Math.ceil(Math.max(stageRect.height, formulaRect.bottom, katexRect.bottom) + 2);
    const baselineFromBottom = Math.max(0, h - probeRect.bottom);
    KaTeXBridge.onRendered(reqId, true, w, h, baselineFromBottom);
  } catch (e) {
    KaTeXBridge.onRendered(reqId, false, 0, 0, 0);
  }
};
"""

    internal const val RENDERER_HTML = """
<!DOCTYPE html>
<html>
<head>
  <meta charset="utf-8" />
  $KATEX_STRICT_CSP_META_TAG
  <meta name="viewport" content="width=device-width, initial-scale=1.0, maximum-scale=1.0" />
  <link rel="stylesheet" href="https://katex.local/katex.min.css" />
  <style>
    * { box-sizing: border-box; }
    html, body {
      margin: 0;
      padding: 0;
      background: transparent !important;
      overflow: hidden;
      font-family: "Noto Sans CJK TC", "Noto Sans CJK SC", "Noto Sans", Roboto, sans-serif;
    }
    #stage {
      position: fixed;
      top: 0;
      left: 0;
      display: inline-flex;
      align-items: baseline;
      padding: 1px 2px;
      background: transparent;
      color: #000000;
      white-space: nowrap;
    }
    #stage.display-mode {
      padding: 3px 5px;
    }
    #stage .katex-display {
      margin: 0 !important;
      padding: 0 !important;
      display: inline-block !important;
    }
    #stage .katex-display > .katex {
      display: inline-block !important;
      text-align: left !important;
    }
    #baseline-probe {
      display: inline-block;
      width: 0;
      height: 0;
      overflow: hidden;
    }
  </style>
  <script src="https://katex.local/katex.min.js"></script>
  <script src="https://katex.local/mhchem.min.js"></script>
  <script src="https://katex.local/bootstrap.js"></script>
</head>
<body>
  <div id="stage"><span id="formula"></span><span id="baseline-probe"></span></div>
</body>
</html>
"""
}
