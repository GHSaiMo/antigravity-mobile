package com.antigravity.mobile.ui.components

import android.annotation.SuppressLint
import android.app.Activity
import android.content.ComponentCallbacks2
import android.content.Context
import android.content.ContextWrapper
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Canvas
import android.graphics.Color as AndroidColor
import android.os.Handler
import android.os.Looper
import android.util.LruCache
import android.view.MotionEvent
import android.view.View
import android.view.ViewGroup
import android.webkit.ConsoleMessage
import android.webkit.JavascriptInterface
import android.webkit.RenderProcessGoneDetail
import android.webkit.WebChromeClient
import android.webkit.WebResourceError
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
import com.antigravity.mobile.data.service.MathSymbolProcessor
import com.antigravity.mobile.ui.util.SafeWebViewContextWrapper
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
import java.io.ByteArrayOutputStream
import java.io.File
import java.lang.ref.WeakReference
import java.nio.ByteBuffer
import java.nio.ByteOrder
import java.security.MessageDigest
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicLong
import kotlin.math.ceil
import kotlin.math.floor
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
 * Persistent L2 disk cache for rendered KaTeX formulas.
 * Stores a 24-byte little-endian metadata header followed by lossless PNG bytes under
 * `<cacheDir>/katex_formula_cache/v2/<sha256>.mgyk`, guarded by an in-memory filename set so
 * cache misses perform zero filesystem I/O. All filesystem access is strictly off-main-thread
 * (`Dispatchers.IO`) so Compose rendering never triggers StrictMode `DiskReadViolation`.
 */
private object KaTeXDiskCache {
    private val MAGIC = byteArrayOf(0x4D, 0x47, 0x59, 0x4B) // "MGYK"
    private const val FORMAT_VERSION: Byte = 2
    private const val HEADER_SIZE = 24
    private const val MAX_DISK_BYTES = 32L * 1024L * 1024L // 32 MiB ceiling
    private const val MAX_DISK_FILES = 900
    private const val PRUNE_INTERVAL = 32

    @Volatile
    private var appContextRef: Context? = null
    @Volatile
    private var cacheDir: File? = null
    @Volatile
    private var legacyV1Dir: File? = null
    @Volatile
    private var indexLoaded = false
    private val indexLoadStarted = AtomicBoolean(false)
    private val knownHashes: MutableSet<String> = ConcurrentHashMap.newKeySet()
    private val writesSincePrune = AtomicInteger(0)
    private val pruneLock = Any()

    private fun isMainThread(): Boolean = runCatching {
        val looper = Looper.myLooper()
        looper != null && looper == Looper.getMainLooper()
    }.getOrDefault(false)

    private fun ensureDirResolvedOnIo(ctx: Context?): File? {
        cacheDir?.let { return it }
        val appCtx = ctx ?: appContextRef ?: return null
        val base = runCatching { appCtx.cacheDir }.getOrNull() ?: return null
        val root = File(base, "katex_formula_cache")
        val v2 = File(root, "v2")
        legacyV1Dir = File(root, "v1")
        cacheDir = v2
        return v2
    }

    fun init(appContext: Context) {
        val ctx = appContext.applicationContext
        appContextRef = ctx
        if (indexLoadStarted.compareAndSet(false, true)) {
            MultigravityApplication.appScope.launch(Dispatchers.IO) {
                ensureDirResolvedOnIo(ctx)
                runCatching {
                    val oldDir = legacyV1Dir
                    if (oldDir != null && oldDir.exists()) oldDir.deleteRecursively()
                }
                loadIndexAndPrune()
            }
        }
    }

    fun isDefinitelyMissing(cacheKey: String): Boolean {
        if (!indexLoaded) return false
        return !knownHashes.contains(hashKey(cacheKey))
    }

    private fun hashKey(cacheKey: String): String {
        val digest = MessageDigest.getInstance("SHA-256").digest(cacheKey.toByteArray(Charsets.UTF_8))
        val hexChars = "0123456789abcdef"
        val out = CharArray(digest.size * 2)
        for (i in digest.indices) {
            val v = digest[i].toInt() and 0xFF
            out[i * 2] = hexChars[v ushr 4]
            out[i * 2 + 1] = hexChars[v and 0x0F]
        }
        return String(out)
    }

    private fun loadIndexAndPrune() {
        val dir = cacheDir ?: run {
            indexLoaded = true
            return
        }
        runCatching {
            if (!dir.exists()) dir.mkdirs()
            val files = dir.listFiles()
            if (files != null) {
                for (f in files) {
                    if (f.isFile && f.name.endsWith(".mgyk")) {
                        knownHashes.add(f.name.removeSuffix(".mgyk"))
                    }
                }
            }
            indexLoaded = true
            pruneLocked(files)
        }.onFailure {
            indexLoaded = true
        }
    }

    fun read(cacheKey: String): RenderedMathFormula? {
        if (!KaTeXRenderEngine.shouldAllowDiskCacheRead(isMainThread = isMainThread())) {
            return null
        }
        val dir = ensureDirResolvedOnIo(appContextRef) ?: return null
        val hash = hashKey(cacheKey)
        val present = knownHashes.contains(hash)
        if (indexLoaded && !present) return null

        val file = File(dir, "$hash.mgyk")
        val bytes = try {
            if (!file.exists()) {
                if (present) knownHashes.remove(hash)
                return null
            }
            file.readBytes()
        } catch (_: Throwable) {
            if (present) knownHashes.remove(hash)
            return null
        }

        val decoded = decode(bytes)
        if (decoded == null) {
            knownHashes.remove(hash)
            MultigravityApplication.appScope.launch(Dispatchers.IO) {
                runCatching { file.delete() }
            }
        }
        return decoded
    }

    fun writeAsync(formula: RenderedMathFormula, cacheKey: String, density: Float) {
        if (cacheDir == null && appContextRef == null) return
        val hash = hashKey(cacheKey)
        MultigravityApplication.appScope.launch(Dispatchers.IO) {
            runCatching {
                val dir = ensureDirResolvedOnIo(appContextRef) ?: return@runCatching
                if (!dir.exists()) dir.mkdirs()
                val payload = encode(formula, density) ?: return@runCatching
                val target = File(dir, "$hash.mgyk")
                val tmp = File(dir, "$hash.tmp")
                tmp.writeBytes(payload)
                if (!tmp.renameTo(target)) {
                    target.writeBytes(payload)
                    tmp.delete()
                }
                knownHashes.add(hash)
                if (writesSincePrune.incrementAndGet() >= PRUNE_INTERVAL) {
                    writesSincePrune.set(0)
                    pruneLocked(null)
                }
            }
        }
    }

    private fun pruneLocked(prefetched: Array<File>?) {
        synchronized(pruneLock) {
            val dir = cacheDir ?: return
            val files = prefetched ?: dir.listFiles() ?: return
            val mgykFiles = files.filter { it.isFile && it.name.endsWith(".mgyk") }
            var totalBytes = 0L
            for (f in mgykFiles) totalBytes += f.length()
            if (totalBytes <= MAX_DISK_BYTES && mgykFiles.size <= MAX_DISK_FILES) return

            val sorted = mgykFiles.sortedBy { it.lastModified() }
            val targetBytes = (MAX_DISK_BYTES * 3L) / 4L
            val targetCount = (MAX_DISK_FILES * 3) / 4
            var curBytes = totalBytes
            var curCount = sorted.size
            for (f in sorted) {
                if (curBytes <= targetBytes && curCount <= targetCount) break
                val len = f.length()
                if (f.delete()) {
                    curBytes -= len
                    curCount--
                    knownHashes.remove(f.name.removeSuffix(".mgyk"))
                }
            }
        }
    }

    private fun encode(formula: RenderedMathFormula, density: Float): ByteArray? {
        val bmp = runCatching { formula.imageBitmap.asAndroidBitmap() }.getOrNull() ?: return null
        if (bmp.isRecycled) return null
        val pngStream = ByteArrayOutputStream(4096)
        if (!bmp.compress(Bitmap.CompressFormat.PNG, 100, pngStream)) return null
        val pngBytes = pngStream.toByteArray()
        if (pngBytes.isEmpty()) return null

        val buf = ByteBuffer.allocate(HEADER_SIZE + pngBytes.size).order(ByteOrder.LITTLE_ENDIAN)
        buf.put(MAGIC)
        buf.put(FORMAT_VERSION)
        buf.put(if (formula.isMonochrome) 1.toByte() else 0.toByte())
        buf.put(0.toByte())
        buf.put(0.toByte())
        buf.putFloat(formula.widthDp)
        buf.putFloat(formula.heightDp)
        buf.putFloat(formula.baselineFromBottomDp)
        buf.putFloat(density.coerceIn(1f, 4f))
        buf.put(pngBytes)
        return buf.array()
    }

    private fun decode(bytes: ByteArray): RenderedMathFormula? {
        if (bytes.size <= HEADER_SIZE) return null
        if (bytes[0] != MAGIC[0] || bytes[1] != MAGIC[1] || bytes[2] != MAGIC[2] ||
            bytes[3] != MAGIC[3] || bytes[4] != FORMAT_VERSION
        ) {
            return null
        }
        val isMonochrome = (bytes[5].toInt() and 1) != 0
        val bb = ByteBuffer.wrap(bytes, 8, 16).order(ByteOrder.LITTLE_ENDIAN)
        val widthDp = bb.float
        val heightDp = bb.float
        val baselineDp = bb.float
        val savedDensity = bb.float
        if (!widthDp.isFinite() || !heightDp.isFinite() || !baselineDp.isFinite() || !savedDensity.isFinite()) {
            return null
        }
        if (widthDp <= 1f || heightDp <= 1f || widthDp > 2400f || heightDp > 1600f) {
            return null
        }
        val opts = BitmapFactory.Options().apply {
            inPreferredConfig = Bitmap.Config.ARGB_8888
            inScaled = false
        }
        val bmp = BitmapFactory.decodeByteArray(bytes, HEADER_SIZE, bytes.size - HEADER_SIZE, opts)
            ?: return null
        return RenderedMathFormula(
            imageBitmap = bmp.asImageBitmap(),
            widthDp = widthDp,
            heightDp = heightDp,
            baselineFromBottomDp = baselineDp.coerceIn(0f, heightDp),
            isMonochrome = isMonochrome
        )
    }
}

/**
 * Global singleton offscreen KaTeX renderer backed by a single lazily-created software-layered WebView.
 * Produces transparent high-DPI ImageBitmaps cached in L1 LruCache + L2 persistent disk cache, and
 * coalesces concurrent same-frame requests into single-draw Batch Atlas passes so LazyColumn scrolling,
 * app switching, and share-card exports stay fast and flicker-free.
 */
object KaTeXRenderEngine {
    private const val MAX_CACHE_BYTES = 36 * 1024 * 1024 // 36 MiB bitmap budget
    private const val MIN_ENTRY_BYTES = 1024
    private const val BATCH_COALESCE_MS = 6L
    private const val MAX_BATCH_JOBS = 24
    private const val WEBVIEW_IDLE_RELEASE_MS = 25_000L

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

    /** Initializes persistent disk cache index asynchronously without blocking main thread startup. */
    fun init(context: Context) {
        KaTeXDiskCache.init(context.applicationContext)
    }

    /**
     * Prewarms the offscreen KaTeX WebView and core math fonts as soon as math content enters view,
     * eliminating cold-start wait for uncached formulas while incurring zero cost for non-math sessions.
     */
    fun prewarm(context: Context) {
        val appCtx = context.applicationContext
        KaTeXDiskCache.init(appCtx)
        cancelIdleWebViewRelease()
        if (webView != null) return
        if (!prewarmInFlight.compareAndSet(false, true)) return
        val actRef = WeakReference(findActivity(context))
        MultigravityApplication.appScope.launch(Dispatchers.Default) {
            try {
                ensureWebViewReady(actRef.get() ?: appCtx)
            } finally {
                prewarmInFlight.set(false)
                scheduleIdleWebViewReleaseIfNeeded()
            }
        }
    }

    internal fun shouldAllowDiskCacheRead(isMainThread: Boolean): Boolean = !isMainThread

    internal fun shouldReleaseWebViewOnTrim(level: Int): Boolean {
        @Suppress("DEPRECATION")
        return level >= ComponentCallbacks2.TRIM_MEMORY_COMPLETE ||
            level == ComponentCallbacks2.TRIM_MEMORY_RUNNING_CRITICAL
    }

    fun trimMemory(level: Int) {
        @Suppress("DEPRECATION")
        when {
            // Only clear hot L1 bitmaps and release the offscreen WebView under critical/complete
            // memory pressure. Switching apps (TRIM_MEMORY_UI_HIDDEN=20) or sitting in background
            // (TRIM_MEMORY_BACKGROUND=40) must NOT wipe cached formulas and cause LaTeX re-renders.
            shouldReleaseWebViewOnTrim(level) -> {
                cache.evictAll()
                releaseIdleWebViewAsync()
            }
            level >= ComponentCallbacks2.TRIM_MEMORY_MODERATE ||
                level == ComponentCallbacks2.TRIM_MEMORY_RUNNING_LOW -> {
                cache.trimToSize(MAX_CACHE_BYTES / 2)
            }
        }
    }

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
            val busy = synchronized(queueLock) {
                pendingQueue.isNotEmpty() || isDrainingQueue || inFlight.isNotEmpty() || prewarmInFlight.get()
            }
            if (busy || webView == null) return@withLock
            withContext(Dispatchers.Main) {
                val stillBusy = synchronized(queueLock) {
                    pendingQueue.isNotEmpty() || isDrainingQueue || inFlight.isNotEmpty() || prewarmInFlight.get()
                }
                if (!stillBusy && webView != null) {
                    releaseWebViewCleanlyOnMainLocked()
                }
            }
        }
    }

    private val inFlight = ConcurrentHashMap<String, CompletableDeferred<RenderedMathFormula?>>()
    private val renderMutex = Mutex()
    private val idleReleaseLock = Any()
    @Volatile
    private var idleReleaseJob: Job? = null
    private val mainHandler = Handler(Looper.getMainLooper())
    private val requestSeq = AtomicLong(1L)
    private val prewarmInFlight = AtomicBoolean(false)
    private val diagOkCount = AtomicInteger(0)
    private val diagSyntaxErrCount = AtomicInteger(0)
    private val diagTimeoutCount = AtomicInteger(0)
    private val diagBlankCount = AtomicInteger(0)
    private val diagBlankRetryOkCount = AtomicInteger(0)
    private val diagWebViewErrCount = AtomicInteger(0)
    private val diagLoggedFailures = AtomicInteger(0)
    @Volatile
    private var lastDiagError: String = ""
    @Volatile
    private var preferUnlayeredSoftwareDraw: Boolean = false

    private const val MAX_DIAG_FAILURE_LOGS = 10
    private const val VISUAL_STATE_FALLBACK_MS = 220L
    private const val BLANK_RETRY_DELAY_MS = 64L

    private class OffscreenMathHostLayout(context: Context) : FrameLayout(context) {
        override fun onInterceptTouchEvent(ev: MotionEvent?): Boolean = false
        override fun dispatchTouchEvent(ev: MotionEvent?): Boolean = false
    }

    private data class SingleRenderOutcome(
        val formula: RenderedMathFormula?,
        val isSyntaxError: Boolean = false
    )

    internal fun shouldCacheNegativeResult(
        rendered: Boolean,
        isSyntaxError: Boolean,
        webViewAlive: Boolean,
        crashGenUnchanged: Boolean
    ): Boolean = !rendered && isSyntaxError && webViewAlive && crashGenUnchanged

    internal fun shouldPassThroughMainFrameDataDocument(
        scheme: String?,
        isForMainFrame: Boolean
    ): Boolean = isForMainFrame && scheme.equals("data", ignoreCase = true)

    internal fun isValidReadyPageUrl(url: String?): Boolean {
        val clean = url?.trim().orEmpty()
        if (clean.isEmpty()) return false
        if (clean.equals("about:blank", ignoreCase = true)) return false
        if (clean.startsWith("chrome-error://", ignoreCase = true)) return false
        return clean.startsWith(KATEX_BASE_URL, ignoreCase = true) ||
            clean.startsWith("data:", ignoreCase = true)
    }

    private fun recordDiagnosticFailure(kind: String, detail: String, throwable: Throwable? = null) {
        val summary = "$kind: ${detail.trim().take(180)}"
        lastDiagError = summary
        val count = diagLoggedFailures.incrementAndGet()
        if (count <= MAX_DIAG_FAILURE_LOGS) {
            DiagnosticLogStore.recordError("KaTeXRenderEngine", summary, throwable)
        }
    }

    fun formatDiagnosticSummary(): String {
        val wvReady = webView != null && pageReadyDeferred?.isCompleted == true
        val mode = if (preferUnlayeredSoftwareDraw) "unlayered" else "software"
        val errTail = if (lastDiagError.isBlank()) "" else " · lastErr=$lastDiagError"
        return "ready=$wvReady · draw=$mode · ok=${diagOkCount.get()} · syntaxErr=${diagSyntaxErrCount.get()} · timeout=${diagTimeoutCount.get()} · blank=${diagBlankCount.get()}(retryOk=${diagBlankRetryOkCount.get()}) · wvErr=${diagWebViewErrCount.get()}$errTail"
    }

    private data class RenderJob(
        val cacheKey: String,
        val latex: String,
        val displayMode: Boolean,
        val fontSizeSp: Float,
        val density: Float,
        val isDark: Boolean,
        val isMonochrome: Boolean,
        val activityRef: WeakReference<Activity>,
        val appContext: Context,
        val deferred: CompletableDeferred<RenderedMathFormula?>
    )

    private val queueLock = Any()
    private val pendingQueue = ArrayDeque<RenderJob>()
    private var isDrainingQueue = false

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
        val baselineFromBottomCss: Float,
        val isSyntaxError: Boolean = false,
        val error: String = ""
    )

    internal data class BatchRowMeasure(
        val ok: Boolean,
        val deferred: Boolean,
        val fallbackSingle: Boolean,
        val leftCss: Float,
        val topCss: Float,
        val widthCss: Float,
        val heightCss: Float,
        val baselineFromBottomCss: Float
    )

    private data class BatchMeasureResult(
        val ok: Boolean,
        val batchWidthCss: Float,
        val batchHeightCss: Float,
        val rows: List<BatchRowMeasure>,
        val error: String = ""
    )

    internal data class BatchJsItem(
        val latex: String,
        val displayMode: Boolean,
        val fontSizeSp: Float
    )

    private val pendingMeasures = ConcurrentHashMap<Long, CompletableDeferred<MeasureResult>>()
    private val pendingBatchMeasures = ConcurrentHashMap<Long, CompletableDeferred<BatchMeasureResult>>()

    fun cacheKey(latex: String, displayMode: Boolean, fontSizeSp: Float, isDark: Boolean): String {
        val normalized = MathSymbolProcessor.sanitizeForKaTeX(latex)
        val bucketFont = (fontSizeSp * 2f).roundToInt() / 2f
        val monochrome = !MathSymbolProcessor.hasExplicitColor(normalized)
        val themeTag = if (monochrome) "M" else if (isDark) "D" else "L"
        val modeTag = if (displayMode) "B" else "I"
        return "$modeTag|$themeTag|$bucketFont|$normalized"
    }

    /**
     * Pure in-memory L1 cache lookup safe to call synchronously during Jetpack Compose composition.
     * Never performs filesystem I/O (L2 disk cache hits are hydrated off-main-thread via
     * [loadFromDiskCacheBatch] and [render]).
     */
    fun cached(latex: String, displayMode: Boolean, fontSizeSp: Float, isDark: Boolean): RenderedMathFormula? {
        val key = cacheKey(latex, displayMode, fontSizeSp, isDark)
        return cache.get(key)?.formula
    }

    /**
     * Hydrates a batch of formulas from the persistent L2 disk cache strictly on [Dispatchers.IO]
     * and promotes hits into the L1 memory cache without instantiating the offscreen WebView.
     */
    suspend fun loadFromDiskCacheBatch(
        context: Context,
        items: List<Pair<String, Boolean>>,
        fontSizeSp: Float,
        isDark: Boolean
    ): Map<String, RenderedMathFormula> {
        if (items.isEmpty()) return emptyMap()
        KaTeXDiskCache.init(context.applicationContext)

        val hits = LinkedHashMap<String, RenderedMathFormula>()
        val diskCandidates = ArrayList<String>()
        val seenKeys = HashSet<String>(items.size)
        for ((latex, displayMode) in items) {
            val normalized = MathSymbolProcessor.sanitizeForKaTeX(latex)
            if (normalized.isEmpty()) continue
            val key = cacheKey(normalized, displayMode, fontSizeSp, isDark)
            if (!seenKeys.add(key)) continue
            val memEntry = cache.get(key)
            if (memEntry != null) {
                memEntry.formula?.let { hits[key] = it }
                continue
            }
            if (!KaTeXDiskCache.isDefinitelyMissing(key)) {
                diskCandidates.add(key)
            }
        }
        if (diskCandidates.isEmpty()) return hits

        val loadedFromDisk = withContext(Dispatchers.IO) {
            val decoded = LinkedHashMap<String, RenderedMathFormula>()
            for (key in diskCandidates) {
                val formula = KaTeXDiskCache.read(key)
                if (formula != null) {
                    decoded[key] = formula
                }
            }
            decoded
        }
        for ((key, formula) in loadedFromDisk) {
            cache.put(key, CacheEntry(formula))
            hits[key] = formula
        }
        return hits
    }

    suspend fun render(
        context: Context,
        latex: String,
        displayMode: Boolean,
        fontSizeSp: Float,
        density: Float,
        isDark: Boolean
    ): RenderedMathFormula? {
        val appCtx = context.applicationContext
        KaTeXDiskCache.init(appCtx)

        val normalized = MathSymbolProcessor.sanitizeForKaTeX(latex)
        if (normalized.isEmpty()) return null

        val key = cacheKey(normalized, displayMode, fontSizeSp, isDark)
        cache.get(key)?.let { return it.formula }
        if (!KaTeXDiskCache.isDefinitelyMissing(key)) {
            val diskHit = withContext(Dispatchers.IO) {
                KaTeXDiskCache.read(key)
            }
            if (diskHit != null) {
                cache.put(key, CacheEntry(diskHit))
                return diskHit
            }
        }

        cancelIdleWebViewRelease()

        val newDeferred = CompletableDeferred<RenderedMathFormula?>()
        val existing = inFlight.putIfAbsent(key, newDeferred)
        if (existing != null) {
            return existing.await()
        }

        val job = RenderJob(
            cacheKey = key,
            latex = normalized,
            displayMode = displayMode,
            fontSizeSp = (fontSizeSp * 2f).roundToInt() / 2f,
            density = density.coerceIn(1f, 4f),
            isDark = isDark,
            isMonochrome = !MathSymbolProcessor.hasExplicitColor(normalized),
            activityRef = WeakReference(findActivity(context)),
            appContext = appCtx,
            deferred = newDeferred
        )

        var shouldStartDrain = false
        synchronized(queueLock) {
            pendingQueue.addLast(job)
            if (!isDrainingQueue) {
                isDrainingQueue = true
                shouldStartDrain = true
            }
        }
        if (shouldStartDrain) {
            MultigravityApplication.appScope.launch(Dispatchers.Default) {
                drainPendingQueue()
            }
        }

        return newDeferred.await()
    }

    private fun finishJob(job: RenderJob, rendered: RenderedMathFormula?, cacheNegative: Boolean) {
        if (rendered != null) {
            cache.put(job.cacheKey, CacheEntry(rendered))
            KaTeXDiskCache.writeAsync(rendered, job.cacheKey, job.density)
        } else if (cacheNegative) {
            cache.put(job.cacheKey, CacheEntry(null))
        }
        inFlight.remove(job.cacheKey, job.deferred)
        if (!job.deferred.isCompleted) {
            job.deferred.complete(rendered)
        }
    }

    private fun dequeueNextBatch(): List<RenderJob> {
        synchronized(queueLock) {
            if (pendingQueue.isEmpty()) return emptyList()
            val first = pendingQueue.removeFirst()
            if (!first.isMonochrome) return listOf(first)
            val batch = ArrayList<RenderJob>(min(MAX_BATCH_JOBS, pendingQueue.size + 1))
            batch.add(first)
            val remaining = ArrayDeque<RenderJob>(pendingQueue.size)
            while (pendingQueue.isNotEmpty()) {
                val candidate = pendingQueue.removeFirst()
                if (batch.size < MAX_BATCH_JOBS &&
                    candidate.isMonochrome &&
                    candidate.density == first.density
                ) {
                    batch.add(candidate)
                } else {
                    remaining.addLast(candidate)
                }
            }
            pendingQueue.addAll(remaining)
            return batch
        }
    }

    private fun prependToQueue(jobs: List<RenderJob>) {
        if (jobs.isEmpty()) return
        synchronized(queueLock) {
            for (i in jobs.indices.reversed()) {
                pendingQueue.addFirst(jobs[i])
            }
        }
    }

    private suspend fun drainPendingQueue() {
        try {
            while (true) {
                val firstPeek: RenderJob? = synchronized(queueLock) { pendingQueue.firstOrNull() }
                if (firstPeek == null) break

                // Warm WebView first so sibling Compose LaunchedEffects accumulate into pendingQueue
                // while WebView initializes; when already warm and only 1 item queued, coalesce briefly.
                val wasReady = (webView != null && pageReadyDeferred?.isCompleted == true)
                if (!wasReady) {
                    ensureWebViewReady(firstPeek.activityRef.get() ?: firstPeek.appContext)
                }
                val shouldCoalesce = synchronized(queueLock) {
                    pendingQueue.size == 1 && pendingQueue.first().isMonochrome
                }
                if (shouldCoalesce) {
                    delay(BATCH_COALESCE_MS)
                }

                val batch = dequeueNextBatch()
                if (batch.isEmpty()) continue

                renderMutex.withLock {
                    if (batch.size == 1) {
                        executeSingleJobLocked(batch[0])
                    } else {
                        executeMonochromeBatchLocked(batch)
                    }
                }
            }
        } finally {
            var restart = false
            synchronized(queueLock) {
                if (pendingQueue.isNotEmpty()) {
                    restart = true
                } else {
                    isDrainingQueue = false
                }
            }
            if (restart) {
                MultigravityApplication.appScope.launch(Dispatchers.Default) {
                    drainPendingQueue()
                }
            } else {
                scheduleIdleWebViewReleaseIfNeeded()
            }
        }
    }

    private suspend fun executeSingleJobLocked(job: RenderJob) {
        cache.get(job.cacheKey)?.let {
            finishJob(job, it.formula, cacheNegative = false)
            return
        }
        val crashGenBefore = rendererCrashGen.get()
        val outcome = try {
            renderSingleFormula(
                context = job.activityRef.get() ?: job.appContext,
                latex = job.latex,
                displayMode = job.displayMode,
                fontSizeSp = job.fontSizeSp,
                density = job.density,
                isDark = job.isDark
            )
        } catch (t: Throwable) {
            diagWebViewErrCount.incrementAndGet()
            recordDiagnosticFailure("single_exception", "KaTeX render failed", t)
            SingleRenderOutcome(null, isSyntaxError = false)
        }
        if (outcome.formula != null) {
            diagOkCount.incrementAndGet()
        } else if (outcome.isSyntaxError) {
            diagSyntaxErrCount.incrementAndGet()
        }
        val cacheNegative = shouldCacheNegativeResult(
            rendered = outcome.formula != null,
            isSyntaxError = outcome.isSyntaxError,
            webViewAlive = webView != null,
            crashGenUnchanged = rendererCrashGen.get() == crashGenBefore
        )
        finishJob(job, outcome.formula, cacheNegative = cacheNegative)
    }

    private suspend fun executeMonochromeBatchLocked(batch: List<RenderJob>) {
        // Resolve any entries that hit cache while waiting in queue.
        val activeJobs = ArrayList<RenderJob>(batch.size)
        for (job in batch) {
            val cachedEntry = cache.get(job.cacheKey)
            if (cachedEntry != null) {
                finishJob(job, cachedEntry.formula, cacheNegative = false)
            } else {
                activeJobs.add(job)
            }
        }
        if (activeJobs.isEmpty()) return
        if (activeJobs.size == 1) {
            executeSingleJobLocked(activeJobs[0])
            return
        }

        val hostContext = activeJobs.firstNotNullOfOrNull { it.activityRef.get() } ?: activeJobs[0].appContext
        val density = activeJobs[0].density
        val crashGenBefore = rendererCrashGen.get()

        val wv = ensureWebViewReady(hostContext)
        if (wv == null) {
            for (job in activeJobs) finishJob(job, null, cacheNegative = false)
            return
        }

        val reqId = requestSeq.getAndIncrement()
        val measureDeferred = CompletableDeferred<BatchMeasureResult>()
        pendingBatchMeasures[reqId] = measureDeferred

        val batchMeasure = try {
            withContext(Dispatchers.Main) {
                runCatching {
                    attachToActivityDecorIfNeeded(hostContext, wv)
                    val script = buildRenderBatchCall(
                        reqId = reqId,
                        items = activeJobs.map { BatchJsItem(it.latex, it.displayMode, it.fontSizeSp) }
                    )
                    wv.evaluateJavascript(script, null)
                }.onFailure { t ->
                    diagWebViewErrCount.incrementAndGet()
                    recordDiagnosticFailure("batch_eval", "KaTeX batch evaluateJavascript failed", t)
                    measureDeferred.complete(BatchMeasureResult(false, 0f, 0f, emptyList(), error = "eval_failed"))
                }
            }
            withTimeoutOrNull(4500L) { measureDeferred.await() }
        } finally {
            pendingBatchMeasures.remove(reqId)
        }

        if (batchMeasure == null || !batchMeasure.ok || batchMeasure.rows.size != activeJobs.size) {
            if (batchMeasure == null) {
                diagTimeoutCount.incrementAndGet()
                recordDiagnosticFailure("batch_measure_timeout", "batch measure timed out (count=${activeJobs.size})")
            } else if (!batchMeasure.ok) {
                diagWebViewErrCount.incrementAndGet()
                recordDiagnosticFailure("batch_js_fail", batchMeasure.error.ifBlank { "batch ok=false" })
                if (batchMeasure.error.contains("katex_undefined", ignoreCase = true)) {
                    withContext(Dispatchers.Main) { handleRendererCrashLocked(wv) }
                }
            }
            for (job in activeJobs) executeSingleJobLocked(job)
            return
        }

        val deferredJobs = ArrayList<RenderJob>()
        val fallbackSingleJobs = ArrayList<RenderJob>()
        val validIndices = ArrayList<Int>(activeJobs.size)

        for (i in activeJobs.indices) {
            val row = batchMeasure.rows[i]
            when {
                row.fallbackSingle -> fallbackSingleJobs.add(activeJobs[i])
                row.deferred -> deferredJobs.add(activeJobs[i])
                row.ok && row.widthCss > 1f && row.heightCss > 1f -> validIndices.add(i)
                else -> {
                    // Token "0" in batch payload comes strictly from per-item katex.render() parse failure.
                    diagSyntaxErrCount.incrementAndGet()
                    val cacheNeg = shouldCacheNegativeResult(
                        rendered = false,
                        isSyntaxError = true,
                        webViewAlive = webView != null,
                        crashGenUnchanged = rendererCrashGen.get() == crashGenBefore
                    )
                    finishJob(activeJobs[i], null, cacheNegative = cacheNeg)
                }
            }
        }

        // Forward-progress safety invariant: if every item was deferred, run the first alone.
        if (deferredJobs.size == activeJobs.size) {
            val first = deferredJobs.removeAt(0)
            prependToQueue(deferredJobs)
            executeSingleJobLocked(first)
            return
        }
        if (deferredJobs.isNotEmpty()) {
            prependToQueue(deferredJobs)
        }

        if (validIndices.isNotEmpty()) {
            var maxRightCss = batchMeasure.batchWidthCss
            var maxBottomCss = batchMeasure.batchHeightCss
            for (idx in validIndices) {
                val r = batchMeasure.rows[idx]
                maxRightCss = max(maxRightCss, r.leftCss + r.widthCss)
                maxBottomCss = max(maxBottomCss, r.topCss + r.heightCss)
            }
            val snapDpW = min(ceil(maxRightCss.toDouble()).toFloat(), 1400f)
            val snapDpH = min(ceil(maxBottomCss.toDouble()).toFloat(), 1200f)
            val pxW = max(2, min(ceil((snapDpW * density).toDouble()).toInt(), 3600))
            val pxH = max(2, min(ceil((snapDpH * density).toDouble()).toInt(), 3200))
            val needW = max(pxW + 16, min((900 * density).toInt(), 3600))
            val needH = max(pxH + 16, min((700 * density).toInt(), 3200))

            val batchBitmap = captureBitmapWithBlankRecovery(
                wv = wv,
                reqId = reqId,
                needW = needW,
                needH = needH,
                pxW = pxW,
                pxH = pxH,
                isMonochrome = true,
                timeoutMs = 3000L
            )
            if (batchBitmap == null) {
                for (idx in validIndices) fallbackSingleJobs.add(activeJobs[idx])
            } else {
                val sliced: List<Pair<Int, RenderedMathFormula?>> = withContext(Dispatchers.Default) {
                    try {
                        validIndices.map { idx ->
                            val r = batchMeasure.rows[idx]
                            val targetDpW = min(ceil(r.widthCss.toDouble()).toFloat(), 1400f)
                            val targetDpH = min(ceil(r.heightCss.toDouble()).toFloat(), 1200f)
                            val sx = max(0, floor((r.leftCss * density).toDouble()).toInt())
                            val sy = max(0, floor((r.topCss * density).toDouble()).toInt())
                            val sw = min(batchBitmap.width - sx, ceil((targetDpW * density).toDouble()).toInt())
                            val sh = min(batchBitmap.height - sy, ceil((targetDpH * density).toDouble()).toInt())
                            if (sw < 2 || sh < 2) {
                                idx to null
                            } else {
                                val subBmp = Bitmap.createBitmap(batchBitmap, sx, sy, sw, sh)
                                val normalizedBmp = normalizeBitmapTransparency(subBmp, isMonochrome = true)
                                if (normalizedBmp != null) {
                                    idx to RenderedMathFormula(
                                        imageBitmap = normalizedBmp.asImageBitmap(),
                                        widthDp = targetDpW,
                                        heightDp = targetDpH,
                                        baselineFromBottomDp = r.baselineFromBottomCss.coerceIn(0f, targetDpH),
                                        isMonochrome = true
                                    )
                                } else {
                                    if (!subBmp.isRecycled) subBmp.recycle()
                                    idx to null
                                }
                            }
                        }
                    } finally {
                        if (!batchBitmap.isRecycled) batchBitmap.recycle()
                    }
                }
                for ((idx, formula) in sliced) {
                    if (formula != null) {
                        diagOkCount.incrementAndGet()
                        finishJob(activeJobs[idx], formula, cacheNegative = false)
                    } else {
                        fallbackSingleJobs.add(activeJobs[idx])
                    }
                }
            }
        }

        for (job in fallbackSingleJobs) {
            executeSingleJobLocked(job)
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
    @OptIn(kotlinx.coroutines.ExperimentalCoroutinesApi::class)
    private suspend fun ensureWebViewReady(context: Context): WebView? {
        val ready = withContext(Dispatchers.Main) {
            val existing = webView
            val existingReady = pageReadyDeferred
            if (existing != null && existingReady != null) {
                if (existingReady.isCompleted) {
                    val wasOk = runCatching { existingReady.getCompleted() }.getOrDefault(false)
                    if (wasOk) {
                        attachToActivityDecorIfNeeded(context, existing)
                        runCatching { existing.onResume() }
                        return@withContext existingReady
                    }
                    // Previous WebView failed to become ready; tear down cleanly so we can recreate it.
                    handleRendererCrashLocked(existing)
                } else {
                    attachToActivityDecorIfNeeded(context, existing)
                    return@withContext existingReady
                }
            } else if (existing != null) {
                handleRendererCrashLocked(existing)
            }

            val deferred = CompletableDeferred<Boolean>()
            pageReadyDeferred = deferred

            val appCtx = context.applicationContext
            val created = WebViewSafety.createSafeWebView(context, "KaTeXRenderEngine")
            if (created == null) {
                diagWebViewErrCount.incrementAndGet()
                recordDiagnosticFailure("webview_create_null", "WebViewSafety.createSafeWebView returned null")
                pageReadyDeferred = null
                deferred.complete(false)
                return@withContext null
            }
            val initPxW = 1200
            val initPxH = 900
            val wv = try {
                created.apply {
                    setBackgroundColor(AndroidColor.TRANSPARENT)
                    // Prefer software layer for deterministic offscreen Canvas draws; auto-switches
                    // to LAYER_TYPE_NONE if a device ROM (e.g. Android 16) outputs blank software frames.
                    setLayerType(
                        if (preferUnlayeredSoftwareDraw) View.LAYER_TYPE_NONE else View.LAYER_TYPE_SOFTWARE,
                        null
                    )
                    alpha = 1.0f
                    isClickable = false
                    isFocusable = false
                    isFocusableInTouchMode = false
                    importantForAccessibility = View.IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS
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
                        cacheMode = WebSettings.LOAD_NO_CACHE
                        textZoom = 100
                        useWideViewPort = false
                        loadWithOverviewMode = false
                        builtInZoomControls = false
                        displayZoomControls = false
                    }
                    addJavascriptInterface(JsBridge(), "KaTeXBridge")
                    webChromeClient = object : WebChromeClient() {
                        override fun onConsoleMessage(consoleMessage: ConsoleMessage?): Boolean {
                            if (consoleMessage != null && consoleMessage.messageLevel() == ConsoleMessage.MessageLevel.ERROR) {
                                diagWebViewErrCount.incrementAndGet()
                                recordDiagnosticFailure(
                                    "js_console",
                                    "${consoleMessage.message()} (${consoleMessage.sourceId()}:${consoleMessage.lineNumber()})"
                                )
                            }
                            return super.onConsoleMessage(consoleMessage)
                        }
                    }
                    webViewClient = object : WebViewClient() {
                        override fun shouldOverrideUrlLoading(view: WebView?, request: WebResourceRequest?): Boolean {
                            // Block all external and script-initiated navigations inside the KaTeX renderer.
                            return true
                        }

                        override fun shouldInterceptRequest(view: WebView?, request: WebResourceRequest?): WebResourceResponse? {
                            val reqUrl = request?.url
                            // loadDataWithBaseURL() delivers the initial main-frame HTML as a data:
                            // URL to shouldInterceptRequest; allow only that main-frame document while
                            // strictly denying all data:/non-allowlisted subresources with 403.
                            if (shouldPassThroughMainFrameDataDocument(reqUrl?.scheme, request?.isForMainFrame == true)) {
                                return super.shouldInterceptRequest(view, request)
                            }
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
                            val responseHeaders = mapOf(
                                "Cache-Control" to "no-store",
                                "Access-Control-Allow-Origin" to "*"
                            )
                            resolved.inlineBody?.let { body ->
                                return WebResourceResponse(
                                    resolved.mimeType,
                                    resolved.encoding,
                                    200,
                                    "OK",
                                    responseHeaders,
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
                                    responseHeaders,
                                    stream
                                )
                            } catch (t: Throwable) {
                                diagWebViewErrCount.incrementAndGet()
                                recordDiagnosticFailure("asset_open", "Failed to load bundled KaTeX asset: $assetPath", t)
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

                        override fun onReceivedError(
                            view: WebView?,
                            request: WebResourceRequest?,
                            error: WebResourceError?
                        ) {
                            super.onReceivedError(view, request, error)
                            diagWebViewErrCount.incrementAndGet()
                            recordDiagnosticFailure(
                                "res_error",
                                "code=${error?.errorCode} desc=${error?.description} url=${request?.url}"
                            )
                        }

                        override fun onReceivedHttpError(
                            view: WebView?,
                            request: WebResourceRequest?,
                            errorResponse: WebResourceResponse?
                        ) {
                            super.onReceivedHttpError(view, request, errorResponse)
                            val status = errorResponse?.statusCode ?: 0
                            if (status >= 400) {
                                diagWebViewErrCount.incrementAndGet()
                                recordDiagnosticFailure("http_error", "status=$status url=${request?.url}")
                            }
                        }

                        override fun onPageFinished(view: WebView?, url: String?) {
                            super.onPageFinished(view, url)
                            if (view !== webView) return
                            if (!isValidReadyPageUrl(url)) return
                            deferred.complete(true)
                        }

                        override fun onRenderProcessGone(view: WebView?, detail: RenderProcessGoneDetail?): Boolean {
                            diagWebViewErrCount.incrementAndGet()
                            recordDiagnosticFailure(
                                "render_process_gone",
                                "didCrash=${detail?.didCrash()}"
                            )
                            handleRendererCrashLocked(view)
                            deferred.complete(false)
                            return true
                        }
                    }
                    layoutParams = FrameLayout.LayoutParams(initPxW, initPxH)
                    measure(
                        View.MeasureSpec.makeMeasureSpec(initPxW, View.MeasureSpec.EXACTLY),
                        View.MeasureSpec.makeMeasureSpec(initPxH, View.MeasureSpec.EXACTLY)
                    )
                    layout(0, 0, initPxW, initPxH)
                }
            } catch (t: Throwable) {
                diagWebViewErrCount.incrementAndGet()
                recordDiagnosticFailure("webview_setup", "KaTeX WebView setup failed", t)
                WebViewSafety.releaseSafeWebView(created, listOf("KaTeXBridge"), clearTouchListener = false)
                pageReadyDeferred = null
                deferred.complete(false)
                return@withContext null
            }

            try {
                // Keep the host full-sized and in-window at index 0 (behind the opaque Compose root)
                // with sub-quantization alpha (0.001f -> 0/255 visually) and clipChildren=false.
                // Using a 1x1 container translated to -20000px causes Android 16 / Chromium 130+
                // WebView to see an empty globalVisibleRect, stall rAF/VisualStateCallback, and
                // rasterize blank software tiles.
                val container = OffscreenMathHostLayout(appCtx).apply {
                    layoutParams = FrameLayout.LayoutParams(initPxW, initPxH)
                    alpha = 0.001f
                    clipChildren = false
                    clipToPadding = false
                    isClickable = false
                    isFocusable = false
                    isFocusableInTouchMode = false
                    importantForAccessibility = View.IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS
                    addView(wv)
                }

                webView = wv
                hostContainer = container
                attachToActivityDecorIfNeeded(context, wv)
                runCatching { wv.onResume() }
                wv.loadDataWithBaseURL(
                    KATEX_BASE_URL,
                    RENDERER_HTML,
                    "text/html",
                    "UTF-8",
                    null
                )
                deferred
            } catch (t: Throwable) {
                diagWebViewErrCount.incrementAndGet()
                recordDiagnosticFailure("webview_attach", "KaTeX WebView attach/load failed", t)
                handleRendererCrashLocked(wv)
                deferred.complete(false)
                null
            }
        } ?: return null

        val ok = withTimeoutOrNull(6000L) { ready.await() } == true
        if (!ok) {
            diagTimeoutCount.incrementAndGet()
            recordDiagnosticFailure("page_ready_timeout", "KaTeX WebView did not reach ready state within 6s")
            withContext(Dispatchers.Main) {
                if (pageReadyDeferred === ready) {
                    handleRendererCrashLocked(webView)
                }
            }
            return null
        }
        return webView
    }

    private fun resizeOffscreenHostOnMain(wv: WebView, needW: Int, needH: Int) {
        val container = hostContainer
        if (container != null) {
            val cLp = container.layoutParams
            if (cLp == null || cLp.width < needW || cLp.height < needH) {
                val targetW = max(cLp?.width ?: 0, needW)
                val targetH = max(cLp?.height ?: 0, needH)
                container.layoutParams = FrameLayout.LayoutParams(targetW, targetH)
                container.measure(
                    View.MeasureSpec.makeMeasureSpec(targetW, View.MeasureSpec.EXACTLY),
                    View.MeasureSpec.makeMeasureSpec(targetH, View.MeasureSpec.EXACTLY)
                )
                container.layout(0, 0, targetW, targetH)
            }
        }
        val wvLp = wv.layoutParams
        if (wvLp == null || wv.width < needW || wv.height < needH || wvLp.width < needW || wvLp.height < needH) {
            val targetW = max(wv.width, needW)
            val targetH = max(wv.height, needH)
            wv.layoutParams = FrameLayout.LayoutParams(targetW, targetH)
            wv.measure(
                View.MeasureSpec.makeMeasureSpec(targetW, View.MeasureSpec.EXACTLY),
                View.MeasureSpec.makeMeasureSpec(targetH, View.MeasureSpec.EXACTLY)
            )
            wv.layout(0, 0, targetW, targetH)
        }
    }

    private fun hasVisiblePixels(bmp: Bitmap, isMonochrome: Boolean): Boolean {
        val w = bmp.width
        val h = bmp.height
        if (w <= 0 || h <= 0) return false
        val corners = intArrayOf(
            bmp.getPixel(0, 0),
            bmp.getPixel(w - 1, 0),
            bmp.getPixel(0, h - 1),
            bmp.getPixel(w - 1, h - 1)
        )
        val hasOpaqueWhiteBg = isMonochrome && corners.all { p ->
            val a = (p ushr 24) and 0xFF
            val r = (p ushr 16) and 0xFF
            val g = (p ushr 8) and 0xFF
            val b = p and 0xFF
            a >= 250 && r >= 250 && g >= 250 && b >= 250
        }
        val row = IntArray(w)
        for (y in 0 until h) {
            bmp.getPixels(row, 0, w, 0, y, w, 1)
            if (hasOpaqueWhiteBg) {
                for (p in row) {
                    val r = (p ushr 16) and 0xFF
                    val g = (p ushr 8) and 0xFF
                    val b = p and 0xFF
                    val luma = (r * 77 + g * 150 + b * 29) shr 8
                    if (255 - luma > 2) return true
                }
            } else {
                for (p in row) {
                    if (((p ushr 24) and 0xFF) > 8) return true
                }
            }
        }
        return false
    }

    private suspend fun captureRawWebViewBitmapOnce(
        wv: WebView,
        reqId: Long,
        needW: Int,
        needH: Int,
        pxW: Int,
        pxH: Int,
        useUnlayeredDraw: Boolean,
        timeoutMs: Long
    ): Bitmap? {
        val bitmapDeferred = CompletableDeferred<Bitmap?>()
        withContext(Dispatchers.Main) {
            if (wv !== webView) {
                bitmapDeferred.complete(null)
                return@withContext
            }
            val targetLayer = if (useUnlayeredDraw) View.LAYER_TYPE_NONE else View.LAYER_TYPE_SOFTWARE
            if (wv.layerType != targetLayer) {
                wv.setLayerType(targetLayer, null)
            }
            runCatching { wv.onResume() }
            resizeOffscreenHostOnMain(wv, needW, needH)
            wv.invalidate()

            val captured = AtomicBoolean(false)
            val captureOnce = Runnable {
                if (!captured.compareAndSet(false, true)) return@Runnable
                if (wv !== webView) {
                    bitmapDeferred.complete(null)
                    return@Runnable
                }
                try {
                    val bmp = Bitmap.createBitmap(pxW, pxH, Bitmap.Config.ARGB_8888)
                    val canvas = Canvas(bmp)
                    wv.scrollTo(0, 0)
                    wv.draw(canvas)
                    bitmapDeferred.complete(bmp)
                } catch (t: Throwable) {
                    diagWebViewErrCount.incrementAndGet()
                    recordDiagnosticFailure("draw_exception", "wv.draw failed", t)
                    bitmapDeferred.complete(null)
                }
            }

            // Guarantee capture still executes promptly even if Chromium throttles
            // postVisualStateCallback on an occluded / offscreen WebView.
            mainHandler.postDelayed(captureOnce, VISUAL_STATE_FALLBACK_MS)
            try {
                wv.postVisualStateCallback(reqId, object : WebView.VisualStateCallback() {
                    override fun onComplete(requestId: Long) {
                        mainHandler.postDelayed(captureOnce, 16L)
                    }
                })
            } catch (_: Throwable) {
                mainHandler.postDelayed(captureOnce, 32L)
            }
        }
        val bmp = withTimeoutOrNull(timeoutMs) { bitmapDeferred.await() }
        if (bmp == null) {
            diagTimeoutCount.incrementAndGet()
            recordDiagnosticFailure("capture_timeout", "bitmap capture timed out (${pxW}x${pxH})")
        }
        return bmp
    }

    private suspend fun captureBitmapWithBlankRecovery(
        wv: WebView,
        reqId: Long,
        needW: Int,
        needH: Int,
        pxW: Int,
        pxH: Int,
        isMonochrome: Boolean,
        timeoutMs: Long
    ): Bitmap? {
        val primaryUnlayered = preferUnlayeredSoftwareDraw
        val first = captureRawWebViewBitmapOnce(
            wv = wv,
            reqId = reqId,
            needW = needW,
            needH = needH,
            pxW = pxW,
            pxH = pxH,
            useUnlayeredDraw = primaryUnlayered,
            timeoutMs = timeoutMs
        ) ?: return null

        val firstHasInk = withContext(Dispatchers.Default) { hasVisiblePixels(first, isMonochrome) }
        if (firstHasInk) return first

        runCatching { first.recycle() }
        delay(BLANK_RETRY_DELAY_MS)
        val altUnlayered = !primaryUnlayered
        val second = captureRawWebViewBitmapOnce(
            wv = wv,
            reqId = requestSeq.getAndIncrement(),
            needW = needW,
            needH = needH,
            pxW = pxW,
            pxH = pxH,
            useUnlayeredDraw = altUnlayered,
            timeoutMs = timeoutMs
        ) ?: return null

        val secondHasInk = withContext(Dispatchers.Default) { hasVisiblePixels(second, isMonochrome) }
        if (secondHasInk) {
            preferUnlayeredSoftwareDraw = altUnlayered
            if (diagBlankRetryOkCount.incrementAndGet() == 1) {
                DiagnosticLogStore.record(
                    "KaTeXRenderEngine",
                    "Recovered from blank draw by switching layerType=${if (altUnlayered) "NONE" else "SOFTWARE"}"
                )
            }
            return second
        }

        runCatching { second.recycle() }
        diagBlankCount.incrementAndGet()
        recordDiagnosticFailure(
            "blank_bitmap",
            "captured blank bitmap twice (${pxW}x${pxH}, primaryUnlayered=$primaryUnlayered)"
        )
        return null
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

    /** Intentionally releases the idle offscreen WebView to reclaim Chromium memory without failing jobs. */
    private fun releaseWebViewCleanlyOnMainLocked() {
        val current = webView ?: return
        webView = null
        val container = hostContainer
        hostContainer = null
        hostDecorRef = null
        pageReadyDeferred?.complete(false)
        pageReadyDeferred = null
        runCatching {
            (container?.parent as? ViewGroup)?.removeView(container)
        }
        WebViewSafety.releaseSafeWebView(current, listOf("KaTeXBridge"), clearTouchListener = false)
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
        for (id in pendingMeasures.keys.toList()) {
            pendingMeasures.remove(id)?.complete(failed)
        }
        val failedBatch = BatchMeasureResult(false, 0f, 0f, emptyList())
        for (id in pendingBatchMeasures.keys.toList()) {
            pendingBatchMeasures.remove(id)?.complete(failedBatch)
        }
    }

    /** Detaches the singleton offscreen host container from a destroying Activity's DecorView. */
    fun detachFromActivity(activity: Activity) {
        val decor = activity.window?.decorView as? ViewGroup
        val container = hostContainer
        if (container != null && decor != null && container.parent === decor) {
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
    ): SingleRenderOutcome {
        val wv = ensureWebViewReady(context) ?: return SingleRenderOutcome(null, isSyntaxError = false)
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
                    diagWebViewErrCount.incrementAndGet()
                    recordDiagnosticFailure("single_eval", "KaTeX evaluateJavascript failed", t)
                    measureDeferred.complete(MeasureResult(false, 0f, 0f, 0f, isSyntaxError = false, error = "eval_failed"))
                }
            }

            withTimeoutOrNull(4000L) { measureDeferred.await() }
        } finally {
            pendingMeasures.remove(reqId)
        }
        if (measure == null) {
            diagTimeoutCount.incrementAndGet()
            recordDiagnosticFailure("single_measure_timeout", "single measure timed out (display=$displayMode, len=${latex.length})")
            return SingleRenderOutcome(null, isSyntaxError = false)
        }
        if (!measure.ok) {
            if (!measure.isSyntaxError) {
                diagWebViewErrCount.incrementAndGet()
                recordDiagnosticFailure("single_js_fail", measure.error.ifBlank { "measure ok=false" })
                if (measure.error.contains("katex_undefined", ignoreCase = true)) {
                    withContext(Dispatchers.Main) { handleRendererCrashLocked(wv) }
                }
            }
            return SingleRenderOutcome(null, isSyntaxError = measure.isSyntaxError)
        }
        if (measure.widthCss <= 1f || measure.heightCss <= 1f) {
            recordDiagnosticFailure("single_empty_box", "box=${measure.widthCss}x${measure.heightCss}")
            return SingleRenderOutcome(null, isSyntaxError = false)
        }

        val targetDpW = min(ceil(measure.widthCss.toDouble()).toFloat(), 2200f)
        val targetDpH = min(ceil(measure.heightCss.toDouble()).toFloat(), 1400f)
        val pxW = max(2, min(ceil((targetDpW * density).toDouble()).toInt(), 3600))
        val pxH = max(2, min(ceil((targetDpH * density).toDouble()).toInt(), 2400))
        val needW = max(pxW + 16, min((1000 * density).toInt(), 3600))
        val needH = max(pxH + 16, min((400 * density).toInt(), 2400))

        val rawBitmap = captureBitmapWithBlankRecovery(
            wv = wv,
            reqId = reqId,
            needW = needW,
            needH = needH,
            pxW = pxW,
            pxH = pxH,
            isMonochrome = isMonochrome,
            timeoutMs = 2500L
        ) ?: return SingleRenderOutcome(null, isSyntaxError = false)

        val finalBitmap = withContext(Dispatchers.Default) {
            normalizeBitmapTransparency(rawBitmap, isMonochrome)
        }
        if (finalBitmap == null) {
            runCatching { rawBitmap.recycle() }
            diagBlankCount.incrementAndGet()
            recordDiagnosticFailure("normalize_blank", "normalizeBitmapTransparency returned null (${pxW}x${pxH})")
            return SingleRenderOutcome(null, isSyntaxError = false)
        }
        return SingleRenderOutcome(
            formula = RenderedMathFormula(
                imageBitmap = finalBitmap.asImageBitmap(),
                widthDp = targetDpW,
                heightDp = targetDpH,
                baselineFromBottomDp = measure.baselineFromBottomCss.coerceIn(0f, targetDpH),
                isMonochrome = isMonochrome
            ),
            isSyntaxError = false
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

    internal fun parseBatchRowsPayload(payload: String): List<BatchRowMeasure> {
        if (payload.isEmpty()) return emptyList()
        val tokens = payload.split(';')
        val out = ArrayList<BatchRowMeasure>(tokens.size)
        for (tok in tokens) {
            when {
                tok == "D" -> out.add(BatchRowMeasure(false, deferred = true, fallbackSingle = false, 0f, 0f, 0f, 0f, 0f))
                tok == "S" -> out.add(BatchRowMeasure(false, deferred = false, fallbackSingle = true, 0f, 0f, 0f, 0f, 0f))
                tok.startsWith("1,") -> {
                    val parts = tok.split(',')
                    if (parts.size >= 6) {
                        val l = parts[1].toFloatOrNull() ?: 0f
                        val t = parts[2].toFloatOrNull() ?: 0f
                        val w = parts[3].toFloatOrNull() ?: 0f
                        val h = parts[4].toFloatOrNull() ?: 0f
                        val bl = parts[5].toFloatOrNull() ?: 0f
                        out.add(BatchRowMeasure(true, deferred = false, fallbackSingle = false, l, t, w, h, bl))
                    } else {
                        out.add(BatchRowMeasure(false, deferred = false, fallbackSingle = false, 0f, 0f, 0f, 0f, 0f))
                    }
                }
                else -> out.add(BatchRowMeasure(false, deferred = false, fallbackSingle = false, 0f, 0f, 0f, 0f, 0f))
            }
        }
        return out
    }

    private class JsBridge {
        @JavascriptInterface
        fun onRendered(
            reqId: Long,
            ok: Boolean,
            widthCss: Float,
            heightCss: Float,
            baselineFromBottomCss: Float,
            isSyntaxError: Boolean,
            errorMsg: String?
        ) {
            pendingMeasures[reqId]?.complete(
                MeasureResult(
                    ok = ok,
                    widthCss = widthCss,
                    heightCss = heightCss,
                    baselineFromBottomCss = baselineFromBottomCss,
                    isSyntaxError = isSyntaxError,
                    error = errorMsg.orEmpty()
                )
            )
        }

        @JavascriptInterface
        fun onBatchRendered(
            reqId: Long,
            ok: Boolean,
            batchWidthCss: Float,
            batchHeightCss: Float,
            rowsPayload: String
        ) {
            val rows = if (ok) parseBatchRowsPayload(rowsPayload) else emptyList()
            pendingBatchMeasures[reqId]?.complete(
                BatchMeasureResult(
                    ok = ok,
                    batchWidthCss = batchWidthCss,
                    batchHeightCss = batchHeightCss,
                    rows = rows,
                    error = if (ok) "" else rowsPayload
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

    internal fun buildRenderBatchCall(
        reqId: Long,
        items: List<BatchJsItem>
    ): String {
        val sb = StringBuilder(items.size * 64 + 48)
        sb.append("window.__renderBatch(").append(reqId).append(",[")
        for (i in items.indices) {
            if (i > 0) sb.append(',')
            val it = items[i]
            val safeFontSize = if (it.fontSizeSp.isFinite() && it.fontSizeSp > 0f) it.fontSizeSp else 14f
            sb.append('[')
                .append(escapeJsStringForInlineScript(it.latex))
                .append(',')
                .append(it.displayMode)
                .append(',')
                .append(safeFontSize)
                .append(']')
        }
        sb.append("]);")
        return sb.toString()
    }

    internal const val BOOTSTRAP_JS = """
window.__fontsWarmed = false;
(function warmCoreFonts() {
  if (!document.fonts || typeof document.fonts.load !== 'function') return;
  Promise.all([
    document.fonts.load('400 16px KaTeX_Main'),
    document.fonts.load('700 16px KaTeX_Main'),
    document.fonts.load('italic 400 16px KaTeX_Main'),
    document.fonts.load('italic 400 16px KaTeX_Math'),
    document.fonts.load('400 16px KaTeX_AMS'),
    document.fonts.load('400 16px KaTeX_Size1'),
    document.fonts.load('400 16px KaTeX_Size2')
  ]).then(function() {
    window.__fontsWarmed = true;
  }).catch(function() {});
})();

function __raceTimeout(promise, ms) {
  return Promise.race([
    promise,
    new Promise(function(resolve) { setTimeout(resolve, ms); })
  ]);
}

function __waitPaint(timeoutMs) {
  return new Promise(function(resolve) {
    var done = false;
    var finish = function() {
      if (done) return;
      done = true;
      resolve();
    };
    var timer = setTimeout(finish, timeoutMs);
    if (typeof requestAnimationFrame === 'function') {
      requestAnimationFrame(function() {
        clearTimeout(timer);
        finish();
      });
    }
  });
}

async function __waitLayoutAndFonts(el) {
  void el.offsetWidth;
  var neededFontWait = false;
  if (document.fonts && document.fonts.status !== 'loaded') {
    neededFontWait = true;
    try { await __raceTimeout(document.fonts.ready, 350); } catch (_) {}
  }
  if (neededFontWait || !window.__fontsWarmed) {
    await __waitPaint(32);
    await __waitPaint(32);
    if (document.fonts && document.fonts.status !== 'loaded') {
      try { await __raceTimeout(document.fonts.ready, 200); } catch (_) {}
    }
  } else {
    await __waitPaint(32);
  }
}

window.__renderFormula = async function(reqId, latex, displayMode, fontSizePx, textColorHex) {
  try {
    if (typeof katex === 'undefined') {
      KaTeXBridge.onRendered(reqId, false, 0, 0, 0, false, 'katex_undefined');
      return;
    }
    const batchStage = document.getElementById('batch-stage');
    if (batchStage) {
      batchStage.style.display = 'none';
      batchStage.textContent = '';
    }
    const stage = document.getElementById('stage');
    const formulaEl = document.getElementById('formula');
    const probe = document.getElementById('baseline-probe');
    stage.style.display = 'inline-flex';
    stage.className = displayMode ? 'display-mode' : '';
    stage.style.fontSize = fontSizePx + 'px';
    stage.style.color = textColorHex || '#000000';
    formulaEl.textContent = '';
    try {
      katex.render(latex, formulaEl, {
        displayMode: !!displayMode,
        throwOnError: true,
        strict: 'ignore',
        trust: false,
        output: 'html',
        maxSize: 50,
        maxExpand: 300
      });
    } catch (parseErr) {
      var errText = String((parseErr && parseErr.message) || parseErr || 'parse_error');
      var isSyntax = !!(parseErr && (parseErr.name === 'ParseError' || /KaTeX parse error/i.test(errText)));
      KaTeXBridge.onRendered(reqId, false, 0, 0, 0, isSyntax, errText);
      return;
    }
    await __waitLayoutAndFonts(formulaEl);
    const stageRect = stage.getBoundingClientRect();
    const katexEl = formulaEl.querySelector('.katex-html') || formulaEl;
    const formulaRect = formulaEl.getBoundingClientRect();
    const katexRect = katexEl.getBoundingClientRect();
    const probeRect = probe.getBoundingClientRect();
    const w = Math.ceil(Math.max(stageRect.width, formulaRect.right, katexRect.right) + 2);
    const h = Math.ceil(Math.max(stageRect.height, formulaRect.bottom, katexRect.bottom) + 2);
    const baselineFromBottom = Math.max(0, h - probeRect.bottom);
    KaTeXBridge.onRendered(reqId, true, w, h, baselineFromBottom, false, '');
  } catch (e) {
    KaTeXBridge.onRendered(reqId, false, 0, 0, 0, false, String((e && e.message) || e || 'render_exception'));
  }
};

window.__renderBatch = async function(reqId, items) {
  try {
    if (typeof katex === 'undefined' || !Array.isArray(items)) {
      KaTeXBridge.onBatchRendered(reqId, false, 0, 0, 'err:katex_undefined');
      return;
    }
    const singleStage = document.getElementById('stage');
    if (singleStage) {
      singleStage.style.display = 'none';
    }
    const batchStage = document.getElementById('batch-stage');
    batchStage.textContent = '';
    batchStage.style.display = 'flex';

    const nodes = [];
    for (var i = 0; i < items.length; i++) {
      var it = items[i];
      var row = document.createElement('div');
      row.className = it[1] ? 'batch-row display-mode' : 'batch-row';
      row.style.fontSize = it[2] + 'px';
      var formulaEl = document.createElement('span');
      var probe = document.createElement('span');
      probe.className = 'batch-probe';
      row.appendChild(formulaEl);
      row.appendChild(probe);
      var parseOk = true;
      try {
        katex.render(it[0], formulaEl, {
          displayMode: !!it[1],
          throwOnError: true,
          strict: 'ignore',
          trust: false,
          output: 'html',
          maxSize: 50,
          maxExpand: 300
        });
      } catch (_) {
        parseOk = false;
      }
      if (parseOk) {
        batchStage.appendChild(row);
      }
      nodes.push({ ok: parseOk, row: row, formulaEl: formulaEl, probe: probe });
    }

    await __waitLayoutAndFonts(batchStage);

    var tokens = new Array(items.length);
    var maxW = 0;
    var maxH = 0;
    var prevBottom = -1;
    var overflowed = false;
    var acceptedCount = 0;

    for (var j = 0; j < nodes.length; j++) {
      var n = nodes[j];
      if (!n.ok) {
        tokens[j] = '0';
        continue;
      }
      if (overflowed) {
        tokens[j] = 'D';
        continue;
      }
      var rowRect = n.row.getBoundingClientRect();
      var formulaRect = n.formulaEl.getBoundingClientRect();
      var katexEl = n.formulaEl.querySelector('.katex-html') || n.formulaEl;
      var katexRect = katexEl.getBoundingClientRect();
      var probeRect = n.probe.getBoundingClientRect();
      var left = Math.max(0, Math.floor(Math.min(rowRect.left, formulaRect.left, katexRect.left)));
      var top = Math.max(0, Math.floor(Math.min(rowRect.top, formulaRect.top, katexRect.top)));
      var right = Math.ceil(Math.max(rowRect.right, formulaRect.right, katexRect.right) + 2);
      var bottom = Math.ceil(Math.max(rowRect.bottom, formulaRect.bottom, katexRect.bottom) + 2);
      var w = Math.max(1, right - left);
      var h = Math.max(1, bottom - top);
      var nextW = Math.max(maxW, right);
      var nextH = Math.max(maxH, bottom);

      if (acceptedCount === 0 && (bottom > 1100 || right > 1200)) {
        tokens[j] = 'S';
        continue;
      }
      if (acceptedCount > 0 && (bottom > 1000 || right > 1150 || (nextW * nextH) > 750000 || top <= prevBottom)) {
        overflowed = true;
        tokens[j] = 'D';
        continue;
      }

      var baselineFromBottom = Math.max(0, bottom - probeRect.bottom);
      tokens[j] = '1,' + left + ',' + top + ',' + w + ',' + h + ',' + baselineFromBottom.toFixed(2);
      maxW = nextW;
      maxH = nextH;
      prevBottom = bottom;
      acceptedCount++;
    }

    KaTeXBridge.onBatchRendered(reqId, true, maxW, maxH, tokens.join(';'));
  } catch (e) {
    KaTeXBridge.onBatchRendered(reqId, false, 0, 0, 'err:' + String((e && e.message) || e || 'batch_exception'));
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
    #stage .katex,
    .batch-row .katex {
      font-size: 1.04em !important;
      line-height: 1.18 !important;
    }
    #stage.display-mode {
      padding: 3px 4px;
    }
    #stage .katex-display,
    .batch-row .katex-display {
      margin: 0 !important;
      padding: 0 !important;
      display: inline-block !important;
    }
    #stage .katex-display > .katex,
    .batch-row .katex-display > .katex {
      display: inline-block !important;
      text-align: left !important;
    }
    #baseline-probe,
    .batch-probe {
      display: inline-block;
      width: 0;
      height: 0;
      overflow: hidden;
    }
    #batch-stage {
      position: fixed;
      top: 0;
      left: 0;
      display: none;
      flex-direction: column;
      align-items: flex-start;
      padding: 4px;
      gap: 20px;
      background: transparent;
      color: #000000;
    }
    .batch-row {
      display: inline-flex;
      align-items: baseline;
      padding: 1px 2px;
      background: transparent;
      color: #000000;
      white-space: nowrap;
    }
    .batch-row.display-mode {
      padding: 3px 4px;
    }
  </style>
  <script src="https://katex.local/katex.min.js"></script>
  <script src="https://katex.local/mhchem.min.js"></script>
  <script src="https://katex.local/bootstrap.js"></script>
</head>
<body>
  <div id="stage"><span id="formula"></span><span id="baseline-probe"></span></div>
  <div id="batch-stage"></div>
</body>
</html>
"""
}
