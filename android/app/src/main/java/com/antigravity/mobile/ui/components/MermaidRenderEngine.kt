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
import com.antigravity.mobile.MultigravityApplication
import com.antigravity.mobile.data.service.DiagnosticLogStore
import com.antigravity.mobile.ui.util.WebViewSafety
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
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
 * Cached offscreen-rendered Mermaid diagram bitmap and layout metrics for Jetpack Compose.
 */
data class RenderedMermaidDiagram(
    val imageBitmap: ImageBitmap,
    val widthDp: Float,
    val heightDp: Float
)

sealed class MermaidRenderOutcome {
    data class Success(val diagram: RenderedMermaidDiagram) : MermaidRenderOutcome()
    data class SyntaxError(val message: String) : MermaidRenderOutcome()
    data object FallbackToInlineWebView : MermaidRenderOutcome()
}

/**
 * Shared singleton offscreen Mermaid renderer backed by ONE lazily-created software-layered
 * WebView that loads the 3.2 MB bundled `mermaid.min.js` once per process and caches rendered
 * high-DPI [ImageBitmap]s in a byte-sized 24 MiB [LruCache].
 *
 * Eliminates per-card Chromium WebView creation and repeated 3.2 MB JS parsing when scrolling
 * Mermaid diagrams off/on screen in `LazyColumn`. Interactive pinch-zoom remains available via
 * the fullscreen `MermaidWebViewContainer` dialog, and any WebView failure gracefully falls back
 * to the inline `MermaidWebViewContainer`.
 */
object MermaidRenderEngine {
    private const val TAG = "MermaidRenderEngine"
    private const val MAX_CACHE_BYTES = 24 * 1024 * 1024 // 24 MiB bitmap budget
    private const val MIN_ENTRY_BYTES = 1024
    private const val MAX_BITMAP_SIDE_PX = 2048
    private const val MAX_BITMAP_BYTES = 12 * 1024 * 1024
    private const val VISUAL_STATE_FALLBACK_MS = 220L
    internal const val WEBVIEW_IDLE_RELEASE_MS = 25_000L

    private data class CacheEntry(
        val sourceCode: String,
        val diagram: RenderedMermaidDiagram?,
        val syntaxError: String?,
        val byteSize: Int = estimateEntryBytes(diagram)
    )

    private fun estimateEntryBytes(diagram: RenderedMermaidDiagram?): Int {
        if (diagram == null) return MIN_ENTRY_BYTES
        val bmp = diagram.imageBitmap
        val allocBytes = runCatching { bmp.asAndroidBitmap().allocationByteCount }.getOrNull()
        val rawBytes = allocBytes ?: (bmp.width * bmp.height * 4)
        return rawBytes.coerceAtLeast(MIN_ENTRY_BYTES)
    }

    private val cache = object : LruCache<String, CacheEntry>(MAX_CACHE_BYTES) {
        override fun sizeOf(key: String, value: CacheEntry): Int =
            value.byteSize.coerceAtLeast(MIN_ENTRY_BYTES)
    }

    private val inFlight = ConcurrentHashMap<String, CompletableDeferred<MermaidRenderOutcome>>()
    private val renderMutex = Mutex()
    private val idleReleaseLock = Any()
    @Volatile
    private var idleReleaseJob: Job? = null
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

    private data class JsRenderResult(
        val ok: Boolean,
        val widthCss: Float,
        val heightCss: Float,
        val error: String?
    )

    private val pendingRenders = ConcurrentHashMap<Long, CompletableDeferred<JsRenderResult>>()
    private val pendingBitmapCaptures = ConcurrentHashMap<Long, CompletableDeferred<Bitmap?>>()

    internal fun bucketWidthDp(widthDp: Float): Int =
        ((widthDp.coerceIn(220f, 960f) / 32f).roundToInt() * 32).coerceAtLeast(224)

    fun cacheKey(code: String, isDark: Boolean, widthDp: Int): String {
        val themeTag = if (isDark) "D" else "L"
        return "$themeTag|$widthDp|${code.length}|${code.hashCode()}"
    }

    fun cachedOutcome(code: String, isDark: Boolean, widthDp: Int): MermaidRenderOutcome? {
        val key = cacheKey(code, isDark, widthDp)
        val entry = cache.get(key) ?: return null
        if (entry.sourceCode != code) return null
        return when {
            entry.diagram != null -> MermaidRenderOutcome.Success(entry.diagram)
            entry.syntaxError != null -> MermaidRenderOutcome.SyntaxError(entry.syntaxError)
            else -> null
        }
    }

    internal fun shouldReleaseWebViewOnTrim(level: Int): Boolean {
        @Suppress("DEPRECATION")
        return level >= ComponentCallbacks2.TRIM_MEMORY_BACKGROUND ||
            level == ComponentCallbacks2.TRIM_MEMORY_RUNNING_CRITICAL
    }

    fun trimMemory(level: Int) {
        @Suppress("DEPRECATION")
        when {
            shouldReleaseWebViewOnTrim(level) -> {
                cache.evictAll()
                releaseIdleWebViewAsync()
            }
            level >= ComponentCallbacks2.TRIM_MEMORY_UI_HIDDEN -> {
                cache.evictAll()
            }
            level >= ComponentCallbacks2.TRIM_MEMORY_RUNNING_LOW -> {
                cache.trimToSize(MAX_CACHE_BYTES / 2)
            }
        }
    }

    internal fun canReleaseIdleWebView(
        hasWebView: Boolean,
        inFlightCount: Int,
        pendingRenderCount: Int
    ): Boolean = hasWebView && inFlightCount == 0 && pendingRenderCount == 0

    private fun cancelIdleWebViewRelease() {
        synchronized(idleReleaseLock) {
            idleReleaseJob?.cancel()
            idleReleaseJob = null
        }
    }

    private fun scheduleIdleWebViewReleaseIfNeeded() {
        if (webView == null) return
        synchronized(idleReleaseLock) {
            idleReleaseJob?.cancel()
            idleReleaseJob = MultigravityApplication.appScope.launch(Dispatchers.Default) {
                delay(WEBVIEW_IDLE_RELEASE_MS)
                releaseIdleWebViewIfUnused()
            }
        }
    }

    private fun releaseIdleWebViewAsync() {
        cancelIdleWebViewRelease()
        if (webView == null) return
        MultigravityApplication.appScope.launch(Dispatchers.Default) {
            releaseIdleWebViewIfUnused()
        }
    }

    private suspend fun releaseIdleWebViewIfUnused() {
        renderMutex.withLock {
            if (!canReleaseIdleWebView(webView != null, inFlight.size, pendingRenders.size)) {
                return@withLock
            }
            withContext(Dispatchers.Main) {
                if (canReleaseIdleWebView(webView != null, inFlight.size, pendingRenders.size)) {
                    resetRendererOnMain()
                }
            }
        }
    }

    suspend fun render(
        context: Context,
        code: String,
        isDark: Boolean,
        maxWidthDp: Float,
        density: Float
    ): MermaidRenderOutcome {
        val trimmed = code.trim()
        if (trimmed.isEmpty()) return MermaidRenderOutcome.FallbackToInlineWebView

        val bucketW = bucketWidthDp(maxWidthDp)
        cachedOutcome(code, isDark, bucketW)?.let { return it }

        val key = cacheKey(code, isDark, bucketW)
        cancelIdleWebViewRelease()
        return try {
            KaTeXRenderEngine.runSingleFlight(
                inFlight = inFlight,
                key = key,
                fallbackOnCancel = MermaidRenderOutcome.FallbackToInlineWebView
            ) {
                try {
                    renderMutex.withLock {
                        cachedOutcome(code, isDark, bucketW)?.let { return@withLock it }
                        val crashGenBefore = rendererCrashGen.get()
                        renderSingleDiagram(
                            context = context,
                            code = code,
                            isDark = isDark,
                            widthDp = bucketW,
                            density = density.coerceIn(1f, 3.5f)
                        ).also { res ->
                            if (rendererCrashGen.get() == crashGenBefore) {
                                when (res) {
                                    is MermaidRenderOutcome.Success -> {
                                        cache.put(key, CacheEntry(code, res.diagram, null))
                                    }
                                    is MermaidRenderOutcome.SyntaxError -> {
                                        cache.put(key, CacheEntry(code, null, res.message))
                                    }
                                    MermaidRenderOutcome.FallbackToInlineWebView -> Unit
                                }
                            }
                        }
                    }
                } catch (ce: CancellationException) {
                    throw ce
                } catch (t: Throwable) {
                    DiagnosticLogStore.recordError(TAG, "Offscreen Mermaid render failed", t)
                    MermaidRenderOutcome.FallbackToInlineWebView
                }
            }
        } finally {
            scheduleIdleWebViewReleaseIfNeeded()
        }
    }

    fun detachFromActivity(activity: Activity?) {
        if (activity == null) return
        val detachAction = {
            val currentDecor = hostDecorRef?.get()
            val targetDecor = runCatching { activity.window?.decorView as? ViewGroup }.getOrNull()
            if (currentDecor == null || targetDecor == null || currentDecor === targetDecor) {
                resetRendererOnMain()
            }
        }
        if (Looper.myLooper() == Looper.getMainLooper()) {
            detachAction()
        } else {
            mainHandler.post(detachAction)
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

    private fun resetRendererOnMain() {
        cancelIdleWebViewRelease()
        rendererCrashGen.incrementAndGet()
        val oldWebView = webView
        val oldContainer = hostContainer
        val oldDecor = hostDecorRef?.get()
        webView = null
        hostContainer = null
        hostDecorRef = null
        pageReadyDeferred?.complete(false)
        pageReadyDeferred = null

        val pendingSnapshot = pendingRenders.values.toList()
        pendingRenders.clear()
        for (deferred in pendingSnapshot) {
            deferred.complete(JsRenderResult(false, 0f, 0f, null))
        }
        val pendingCaptures = pendingBitmapCaptures.values.toList()
        pendingBitmapCaptures.clear()
        for (capture in pendingCaptures) {
            capture.complete(null)
        }

        if (oldWebView != null) {
            WebViewSafety.releaseSafeWebView(oldWebView, listOf("AndroidBridge"), clearTouchListener = false)
        }
        if (oldContainer != null) {
            runCatching { oldContainer.removeAllViews() }
            runCatching { oldDecor?.removeView(oldContainer) }
        }
    }

    @SuppressLint("SetJavaScriptEnabled")
    @OptIn(kotlinx.coroutines.ExperimentalCoroutinesApi::class)
    private suspend fun ensureReady(context: Context): Boolean {
        val currentWebView = webView
        val currentReady = pageReadyDeferred
        if (currentWebView != null && currentReady != null) {
            if (currentReady.isCompleted) {
                if (runCatching { currentReady.getCompleted() }.getOrDefault(false)) {
                    return true
                }
            } else {
                val ready = withTimeoutOrNull(8000L) { currentReady.await() } ?: false
                if (ready) return true
            }
            withContext(Dispatchers.Main) { resetRendererOnMain() }
        }

        val deferred = CompletableDeferred<Boolean>()
        withContext(Dispatchers.Main) {
            val appCtx = context.applicationContext ?: context
            val hostActivity = findActivity(context)?.takeUnless { it.isFinishing || it.isDestroyed }
            val created = WebViewSafety.createWithVisualRetry(
                context = hostActivity ?: context,
                logTag = TAG
            ) { wvCtx ->
                WebView(wvCtx)
            } ?: run {
                deferred.complete(false)
                return@withContext
            }

            try {
                created.apply {
                    setBackgroundColor(AndroidColor.TRANSPARENT)
                    setLayerType(View.LAYER_TYPE_SOFTWARE, null)
                    isVerticalScrollBarEnabled = false
                    isHorizontalScrollBarEnabled = false
                    isFocusable = false
                    isClickable = false
                    settings.apply {
                        javaScriptEnabled = true
                        domStorageEnabled = false
                        @Suppress("DEPRECATION")
                        databaseEnabled = false
                        allowFileAccess = false
                        allowContentAccess = false
                        @Suppress("DEPRECATION")
                        allowFileAccessFromFileURLs = false
                        @Suppress("DEPRECATION")
                        allowUniversalAccessFromFileURLs = false
                        mixedContentMode = WebSettings.MIXED_CONTENT_NEVER_ALLOW
                        loadWithOverviewMode = false
                        useWideViewPort = false
                        builtInZoomControls = false
                        displayZoomControls = false
                        cacheMode = WebSettings.LOAD_DEFAULT
                    }
                    addJavascriptInterface(JsBridge(), "AndroidBridge")
                    webViewClient = object : WebViewClient() {
                        override fun shouldOverrideUrlLoading(view: WebView?, request: WebResourceRequest?): Boolean = true

                        override fun shouldInterceptRequest(view: WebView?, request: WebResourceRequest?): WebResourceResponse? {
                            val reqUrl = request?.url
                            val scheme = reqUrl?.scheme?.lowercase().orEmpty()
                            val host = reqUrl?.host?.lowercase().orEmpty()
                            val path = reqUrl?.path.orEmpty()
                            if (scheme == "https" && host == "appassets.androidplatform.net" && path == "/assets/mermaid.min.js") {
                                return try {
                                    WebResourceResponse(
                                        "application/javascript",
                                        "UTF-8",
                                        200,
                                        "OK",
                                        mapOf("Cache-Control" to "public, max-age=86400, immutable"),
                                        appCtx.assets.open("mermaid.min.js")
                                    )
                                } catch (t: Throwable) {
                                    DiagnosticLogStore.recordError(TAG, "Failed to load bundled mermaid.min.js", t)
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

                        override fun onPageFinished(view: WebView?, url: String?) {
                            super.onPageFinished(view, url)
                            if (view === webView) {
                                deferred.complete(true)
                            }
                        }

                        override fun onRenderProcessGone(view: WebView?, detail: RenderProcessGoneDetail?): Boolean {
                            DiagnosticLogStore.recordError(
                                TAG,
                                "Offscreen Mermaid WebView render process gone (didCrash=${detail?.didCrash()})",
                                null
                            )
                            if (view == null || view === webView) {
                                resetRendererOnMain()
                            } else {
                                WebViewSafety.releaseSafeWebView(view, listOf("AndroidBridge"), clearTouchListener = false)
                            }
                            return true
                        }
                    }
                }

                val decor = runCatching { hostActivity?.window?.decorView as? ViewGroup }.getOrNull()
                if (decor != null) {
                    val container = FrameLayout(appCtx).apply {
                        alpha = 0f
                        isClickable = false
                        isFocusable = false
                        importantForAccessibility = View.IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS
                        translationX = -10000f
                        addView(created, FrameLayout.LayoutParams(900, 900))
                    }
                    decor.addView(container, ViewGroup.LayoutParams(900, 900))
                    hostContainer = container
                    hostDecorRef = WeakReference(decor)
                } else {
                    created.measure(
                        View.MeasureSpec.makeMeasureSpec(900, View.MeasureSpec.EXACTLY),
                        View.MeasureSpec.makeMeasureSpec(900, View.MeasureSpec.EXACTLY)
                    )
                    created.layout(0, 0, 900, 900)
                }

                webView = created
                pageReadyDeferred = deferred
                created.loadDataWithBaseURL(MERMAID_BASE_URL, OFFSCREEN_HOST_HTML, "text/html", "UTF-8", null)
            } catch (t: Throwable) {
                DiagnosticLogStore.recordError(TAG, "Failed to initialize offscreen Mermaid WebView", t)
                WebViewSafety.releaseSafeWebView(created, listOf("AndroidBridge"), clearTouchListener = false)
                deferred.complete(false)
            }
        }

        val ready = withTimeoutOrNull(8000L) { deferred.await() } ?: false
        if (!ready) {
            withContext(Dispatchers.Main) { resetRendererOnMain() }
        }
        return ready
    }

    private suspend fun renderSingleDiagram(
        context: Context,
        code: String,
        isDark: Boolean,
        widthDp: Int,
        density: Float
    ): MermaidRenderOutcome {
        if (!ensureReady(context)) return MermaidRenderOutcome.FallbackToInlineWebView
        val wv = webView ?: return MermaidRenderOutcome.FallbackToInlineWebView

        val reqId = requestSeq.getAndIncrement()
        val measureDeferred = CompletableDeferred<JsRenderResult>()
        pendingRenders[reqId] = measureDeferred

        val initPxW = (widthDp * density).roundToInt().coerceIn(320, MAX_BITMAP_SIDE_PX)
        val initPxH = (480 * density).roundToInt().coerceIn(320, MAX_BITMAP_SIDE_PX)
        val jsCall = buildOffscreenRenderCall(reqId, code, isDark, widthDp)

        val result = try {
            withContext(Dispatchers.Main) {
                if (wv !== webView) {
                    measureDeferred.complete(JsRenderResult(false, 0f, 0f, null))
                    return@withContext
                }
                resizeOffscreenHostOnMain(wv, initPxW, initPxH)
                runCatching { wv.evaluateJavascript(jsCall, null) }.onFailure {
                    measureDeferred.complete(JsRenderResult(false, 0f, 0f, null))
                }
            }
            withTimeoutOrNull(6500L) { measureDeferred.await() }
        } finally {
            pendingRenders.remove(reqId)
        } ?: return MermaidRenderOutcome.FallbackToInlineWebView

        if (!result.ok) {
            val err = result.error?.trim()
            return if (!err.isNullOrEmpty() && !err.contains("mermaid.min.js", ignoreCase = true)) {
                MermaidRenderOutcome.SyntaxError(err)
            } else {
                MermaidRenderOutcome.FallbackToInlineWebView
            }
        }

        val targetDpW = max(120f, min(widthDp.toFloat(), ceil(result.widthCss)))
        val targetDpH = max(80f, min(960f, ceil(result.heightCss)))
        var scale = density.coerceIn(1f, 3f)
        var targetPxW = (targetDpW * scale).roundToInt().coerceAtLeast(16)
        var targetPxH = (targetDpH * scale).roundToInt().coerceAtLeast(16)
        val maxSide = max(targetPxW, targetPxH)
        if (maxSide > MAX_BITMAP_SIDE_PX) {
            val down = MAX_BITMAP_SIDE_PX.toFloat() / maxSide.toFloat()
            targetPxW = (targetPxW * down).roundToInt().coerceAtLeast(16)
            targetPxH = (targetPxH * down).roundToInt().coerceAtLeast(16)
        }
        val totalBytes = targetPxW.toLong() * targetPxH.toLong() * 4L
        if (totalBytes > MAX_BITMAP_BYTES) {
            val down = kotlin.math.sqrt(MAX_BITMAP_BYTES.toDouble() / totalBytes.toDouble()).toFloat()
            targetPxW = (targetPxW * down).roundToInt().coerceAtLeast(16)
            targetPxH = (targetPxH * down).roundToInt().coerceAtLeast(16)
        }

        val bitmapDeferred = CompletableDeferred<Bitmap?>()
        pendingBitmapCaptures[reqId] = bitmapDeferred
        val captureOnce = java.util.concurrent.atomic.AtomicBoolean(false)
        var captureAction: Runnable? = null
        val rawBitmap = try {
            withContext(Dispatchers.Main) {
                if (wv !== webView) {
                    bitmapDeferred.complete(null)
                    return@withContext
                }
                resizeOffscreenHostOnMain(wv, targetPxW, targetPxH)
                val action = Runnable {
                    if (!captureOnce.compareAndSet(false, true)) return@Runnable
                    if (wv !== webView) {
                        bitmapDeferred.complete(null)
                        return@Runnable
                    }
                    try {
                        val bmp = Bitmap.createBitmap(targetPxW, targetPxH, Bitmap.Config.ARGB_8888)
                        val canvas = Canvas(bmp)
                        wv.scrollTo(0, 0)
                        wv.draw(canvas)
                        bitmapDeferred.complete(bmp)
                    } catch (_: Throwable) {
                        bitmapDeferred.complete(null)
                    }
                }
                captureAction = action
                mainHandler.postDelayed(action, VISUAL_STATE_FALLBACK_MS)
                try {
                    wv.postVisualStateCallback(reqId, object : WebView.VisualStateCallback() {
                        override fun onComplete(requestId: Long) {
                            mainHandler.postDelayed(action, 24L)
                        }
                    })
                } catch (_: Throwable) {
                    mainHandler.postDelayed(action, 48L)
                }
            }

            withTimeoutOrNull(3000L) { bitmapDeferred.await() }
        } finally {
            pendingBitmapCaptures.remove(reqId)
            captureAction?.let { mainHandler.removeCallbacks(it) }
        } ?: return MermaidRenderOutcome.FallbackToInlineWebView

        val hasVisiblePixels = withContext(Dispatchers.Default) {
            hasNonTransparentPixels(rawBitmap)
        }
        if (!hasVisiblePixels) {
            runCatching { rawBitmap.recycle() }
            return MermaidRenderOutcome.FallbackToInlineWebView
        }

        return MermaidRenderOutcome.Success(
            RenderedMermaidDiagram(
                imageBitmap = rawBitmap.asImageBitmap(),
                widthDp = targetDpW,
                heightDp = targetDpH
            )
        )
    }

    private fun resizeOffscreenHostOnMain(wv: WebView, widthPx: Int, heightPx: Int) {
        val container = hostContainer
        if (container != null) {
            val lp = container.layoutParams
            if (lp != null && (lp.width != widthPx || lp.height != heightPx)) {
                lp.width = widthPx
                lp.height = heightPx
                container.layoutParams = lp
            }
            val wvLp = wv.layoutParams
            if (wvLp != null && (wvLp.width != widthPx || wvLp.height != heightPx)) {
                wvLp.width = widthPx
                wvLp.height = heightPx
                wv.layoutParams = wvLp
            }
        }
        wv.measure(
            View.MeasureSpec.makeMeasureSpec(widthPx, View.MeasureSpec.EXACTLY),
            View.MeasureSpec.makeMeasureSpec(heightPx, View.MeasureSpec.EXACTLY)
        )
        wv.layout(0, 0, widthPx, heightPx)
    }

    private fun hasNonTransparentPixels(bmp: Bitmap): Boolean {
        val w = bmp.width
        val h = bmp.height
        if (w <= 0 || h <= 0) return false
        val row = IntArray(w)
        val stepY = max(1, h / 24)
        var y = 0
        while (y < h) {
            bmp.getPixels(row, 0, w, 0, y, w, 1)
            for (p in row) {
                if (((p ushr 24) and 0xFF) > 8) return true
            }
            y += stepY
        }
        return false
    }

    internal fun buildOffscreenRenderCall(reqId: Long, code: String, isDark: Boolean, maxWidthCss: Int): String {
        val escapedCode = escapeJsStringForInlineScript(code)
        return "window.__renderMermaid($reqId, $escapedCode, ${if (isDark) "true" else "false"}, $maxWidthCss);"
    }

    private class JsBridge {
        @JavascriptInterface
        fun onMermaidRendered(reqId: Long, ok: Boolean, widthCss: Float, heightCss: Float, errorMsg: String?) {
            pendingRenders[reqId]?.complete(
                JsRenderResult(
                    ok = ok,
                    widthCss = widthCss,
                    heightCss = heightCss,
                    error = errorMsg
                )
            )
        }
    }

    internal val OFFSCREEN_HOST_HTML = """
        <!DOCTYPE html>
        <html>
        <head>
          <meta charset="utf-8">
          $MERMAID_STRICT_CSP_META_TAG
          <style>
            * { box-sizing: border-box; }
            html, body {
              margin: 0;
              padding: 0;
              width: 100%;
              background: transparent;
              font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif;
            }
            #wrapper {
              width: 100%;
              display: flex;
              justify-content: center;
              align-items: flex-start;
              padding: 12px 8px;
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
          </style>
          <script src="$MERMAID_SCRIPT_URL"></script>
        </head>
        <body>
          <div id="wrapper"><div id="container"></div></div>
          <script>
            (function() {
              function report(reqId, ok, w, h, err) {
                if (window.AndroidBridge && window.AndroidBridge.onMermaidRendered) {
                  window.AndroidBridge.onMermaidRendered(reqId, !!ok, Math.round(w || 0), Math.round(h || 0), err ? String(err) : null);
                }
              }

              function cleanupTemp(id) {
                if (id) {
                  ['d' + id, id, 'i' + id].forEach(function(elId) {
                    var el = document.getElementById(elId);
                    if (el) el.remove();
                  });
                }
                document.querySelectorAll('body > [id^="dmermaid_"], body > svg[id^="mermaid_"], body > iframe[id^="imermaid_"]').forEach(function(el) {
                  el.remove();
                });
              }

              function repairMermaid(code) {
                if (!code || typeof code !== 'string') return code;
                try {
                  return code.split('\n').map(function(line) {
                    var l = line;
                    var trimmed = l.trim();
                    if (trimmed.indexOf('%%') === 0 || trimmed.indexOf('graph ') === 0 || trimmed.indexOf('flowchart ') === 0 || trimmed.indexOf('sequenceDiagram') === 0 || trimmed.indexOf('classDiagram') === 0 || trimmed.indexOf('stateDiagram') === 0 || trimmed.indexOf('erDiagram') === 0) {
                      return l;
                    }
                    var stashedStrings = [];
                    l = l.replace(/"([^"\\]*(?:\\.[^"\\]*)*)"/g, function(match) {
                      var token = '___STR_' + stashedStrings.length + '___';
                      stashedStrings.push(match);
                      return token;
                    });
                    l = l.replace(/^(\s*subgraph\s+)([A-Za-z0-9_\-\u4e00-\u9fa5]+)\s*\[([^\[\]\r\n]+)\](?=[^\]]|${'$'})/g, function(match, prefix, id, content) {
                      var cTrim = content.trim();
                      if (cTrim.indexOf('___STR_') === 0 && cTrim.slice(-3) === '___') return match;
                      if (/[()[\]{}+*#;:]/.test(cTrim)) {
                        var token = '___STR_' + stashedStrings.length + '___';
                        stashedStrings.push('"' + cTrim.replace(/"/g, "'") + '"');
                        return prefix + id + '[' + token + ']';
                      }
                      return match;
                    });
                    l = l.replace(/(^|[>\s\-|&,;])([A-Za-z0-9_\-\u4e00-\u9fa5]+)\s*\[([^\[\]\r\n]+)\](?=[^\]]|${'$'})/g, function(match, prefix, id, content) {
                      var cTrim = content.trim();
                      if (cTrim.indexOf('___STR_') === 0 && cTrim.slice(-3) === '___') return match;
                      if (cTrim.indexOf('(') === 0 && cTrim.slice(-1) === ')') return match;
                      if (/[()[\]{}+*#;:]/.test(cTrim)) {
                        var token = '___STR_' + stashedStrings.length + '___';
                        stashedStrings.push('"' + cTrim.replace(/"/g, "'") + '"');
                        return prefix + id + '[' + token + ']';
                      }
                      return match;
                    });
                    for (var i = 0; i < stashedStrings.length; i++) {
                      l = l.split('___STR_' + i + '___').join(stashedStrings[i]);
                    }
                    return l;
                  }).join('\n');
                } catch (e) {
                  return code;
                }
              }

              window.__renderMermaid = function(reqId, rawCode, isDark, maxWidthCss) {
                try {
                  if (typeof mermaid === 'undefined') {
                    report(reqId, false, 0, 0, 'mermaid.min.js unavailable');
                    return;
                  }
                  document.documentElement.style.colorScheme = isDark ? 'dark' : 'light';
                  var wrapper = document.getElementById('wrapper');
                  wrapper.style.width = maxWidthCss + 'px';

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

                  var container = document.getElementById('container');
                  container.innerHTML = '';

                  function doRender(targetCode, isRetry) {
                    var id = 'mermaid_' + reqId + '_' + Math.random().toString(36).substring(2, 7);
                    mermaid.render(id, targetCode).then(function(result) {
                      cleanupTemp(id);
                      container.innerHTML = result.svg;
                      setTimeout(function() {
                        var h = 200, w = maxWidthCss;
                        var svgEl = container.querySelector('svg');
                        if (svgEl) {
                          var rect = svgEl.getBoundingClientRect();
                          h = Math.ceil(rect.height || svgEl.clientHeight || 200) + 24;
                          w = Math.ceil(rect.width || svgEl.clientWidth || maxWidthCss) + 16;
                        } else {
                          h = Math.ceil(document.body.scrollHeight || 200);
                        }
                        report(reqId, true, Math.min(w, maxWidthCss), h, null);
                      }, 40);
                    }).catch(function(err) {
                      cleanupTemp(id);
                      if (!isRetry) {
                        var repaired = repairMermaid(targetCode);
                        if (repaired && repaired !== targetCode) {
                          doRender(repaired, true);
                          return;
                        }
                      }
                      report(reqId, false, 0, 0, (err && err.message) ? err.message : String(err));
                    });
                  }

                  doRender(rawCode, false);
                } catch (e) {
                  report(reqId, false, 0, 0, String(e));
                }
              };
            })();
          </script>
        </body>
        </html>
    """.trimIndent()
}
