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
import com.antigravity.mobile.data.service.MathSymbolProcessor
import com.antigravity.mobile.ui.util.SafeWebViewContextWrapper
import com.antigravity.mobile.ui.util.WebViewSafety
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Dispatchers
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
 * `<cacheDir>/katex_formula_cache/v1/<sha256>.mgyk`, guarded by an in-memory filename set so
 * cache misses perform zero filesystem I/O while hits decode synchronously on Frame 0.
 */
private object KaTeXDiskCache {
    private val MAGIC = byteArrayOf(0x4D, 0x47, 0x59, 0x4B) // "MGYK"
    private const val FORMAT_VERSION: Byte = 1
    private const val HEADER_SIZE = 24
    private const val MAX_DISK_BYTES = 32L * 1024L * 1024L // 32 MiB ceiling
    private const val MAX_DISK_FILES = 900
    private const val PRUNE_INTERVAL = 32

    @Volatile
    private var cacheDir: File? = null
    @Volatile
    private var indexLoaded = false
    private val indexLoadStarted = AtomicBoolean(false)
    private val knownHashes: MutableSet<String> = ConcurrentHashMap.newKeySet()
    private val writesSincePrune = AtomicInteger(0)
    private val pruneLock = Any()

    fun init(appContext: Context) {
        if (cacheDir == null) {
            val base = runCatching { appContext.cacheDir }.getOrNull() ?: return
            cacheDir = File(File(base, "katex_formula_cache"), "v1")
        }
        if (indexLoadStarted.compareAndSet(false, true)) {
            MultigravityApplication.appScope.launch(Dispatchers.IO) {
                loadIndexAndPrune()
            }
        }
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

    private fun fileForHash(hash: String): File? {
        val dir = cacheDir ?: return null
        return File(dir, "$hash.mgyk")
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
        if (cacheDir == null) return null
        val hash = hashKey(cacheKey)
        val present = knownHashes.contains(hash)
        if (indexLoaded && !present) return null

        val file = fileForHash(hash) ?: return null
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
        if (cacheDir == null) return
        val hash = hashKey(cacheKey)
        MultigravityApplication.appScope.launch(Dispatchers.IO) {
            runCatching {
                val dir = cacheDir ?: return@runCatching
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
    private const val MAX_BATCH_JOBS = 16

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
        if (webView != null) return
        if (!prewarmInFlight.compareAndSet(false, true)) return
        val actRef = WeakReference(findActivity(context))
        MultigravityApplication.appScope.launch(Dispatchers.Default) {
            try {
                ensureWebViewReady(actRef.get() ?: appCtx)
            } finally {
                prewarmInFlight.set(false)
            }
        }
    }

    fun trimMemory(level: Int) {
        @Suppress("DEPRECATION")
        when {
            // Only clear hot L1 bitmaps under critical/complete memory pressure.
            // Switching apps (TRIM_MEMORY_UI_HIDDEN=20) or sitting in background (TRIM_MEMORY_BACKGROUND=40)
            // must NOT wipe cached formulas and cause LaTeX re-renders every time the user returns.
            level >= ComponentCallbacks2.TRIM_MEMORY_COMPLETE ||
                level == ComponentCallbacks2.TRIM_MEMORY_RUNNING_CRITICAL -> {
                cache.evictAll()
            }
            level >= ComponentCallbacks2.TRIM_MEMORY_MODERATE ||
                level == ComponentCallbacks2.TRIM_MEMORY_RUNNING_LOW -> {
                cache.trimToSize(MAX_CACHE_BYTES / 2)
            }
        }
    }

    private val inFlight = ConcurrentHashMap<String, CompletableDeferred<RenderedMathFormula?>>()
    private val renderMutex = Mutex()
    private val mainHandler = Handler(Looper.getMainLooper())
    private val requestSeq = AtomicLong(1L)
    private val prewarmInFlight = AtomicBoolean(false)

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
        val baselineFromBottomCss: Float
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
        val rows: List<BatchRowMeasure>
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

    fun cached(latex: String, displayMode: Boolean, fontSizeSp: Float, isDark: Boolean): RenderedMathFormula? {
        val key = cacheKey(latex, displayMode, fontSizeSp, isDark)
        cache.get(key)?.let { return it.formula }
        val diskHit = KaTeXDiskCache.read(key)
        if (diskHit != null) {
            cache.put(key, CacheEntry(diskHit))
            return diskHit
        }
        return null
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
        KaTeXDiskCache.read(key)?.let { hit ->
            cache.put(key, CacheEntry(hit))
            return hit
        }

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
            }
        }
    }

    private suspend fun executeSingleJobLocked(job: RenderJob) {
        cache.get(job.cacheKey)?.let {
            finishJob(job, it.formula, cacheNegative = false)
            return
        }
        val crashGenBefore = rendererCrashGen.get()
        val rendered = try {
            renderSingleFormula(
                context = job.activityRef.get() ?: job.appContext,
                latex = job.latex,
                displayMode = job.displayMode,
                fontSizeSp = job.fontSizeSp,
                density = job.density,
                isDark = job.isDark
            )
        } catch (t: Throwable) {
            DiagnosticLogStore.recordError("KaTeXRenderEngine", "KaTeX render failed", t)
            null
        }
        val cacheNegative = (rendered == null && webView != null && rendererCrashGen.get() == crashGenBefore)
        finishJob(job, rendered, cacheNegative = cacheNegative)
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
                    DiagnosticLogStore.recordError("KaTeXRenderEngine", "KaTeX batch evaluateJavascript failed", t)
                    measureDeferred.complete(BatchMeasureResult(false, 0f, 0f, emptyList()))
                }
            }
            withTimeoutOrNull(4500L) { measureDeferred.await() }
        } finally {
            pendingBatchMeasures.remove(reqId)
        }

        if (batchMeasure == null || !batchMeasure.ok || batchMeasure.rows.size != activeJobs.size) {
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
                    val cacheNeg = (webView != null && rendererCrashGen.get() == crashGenBefore)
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

            val bitmapDeferred = CompletableDeferred<Bitmap?>()
            withContext(Dispatchers.Main) {
                val needW = max(pxW + 16, min((900 * density).toInt(), 3600))
                val needH = max(pxH + 16, min((700 * density).toInt(), 3200))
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

            val batchBitmap = withTimeoutOrNull(3000L) { bitmapDeferred.await() }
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
                    val initPxH = 900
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
            val needW = max(pxW + 16, min((1000 * density).toInt(), 3600))
            val needH = max(pxH + 16, min((400 * density).toInt(), 2400))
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
                    rows = rows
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

async function __waitLayoutAndFonts(el) {
  void el.offsetWidth;
  var neededFontWait = false;
  if (document.fonts && document.fonts.status !== 'loaded') {
    neededFontWait = true;
    try { await document.fonts.ready; } catch (_) {}
  }
  if (neededFontWait || !window.__fontsWarmed) {
    await new Promise(function(resolve) {
      requestAnimationFrame(function() {
        requestAnimationFrame(resolve);
      });
    });
    if (document.fonts && document.fonts.status !== 'loaded') {
      try { await document.fonts.ready; } catch (_) {}
    }
  } else {
    await new Promise(function(resolve) {
      requestAnimationFrame(resolve);
    });
  }
}

window.__renderFormula = async function(reqId, latex, displayMode, fontSizePx, textColorHex) {
  try {
    if (typeof katex === 'undefined') {
      KaTeXBridge.onRendered(reqId, false, 0, 0, 0);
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
    katex.render(latex, formulaEl, {
      displayMode: !!displayMode,
      throwOnError: true,
      strict: 'ignore',
      trust: false,
      output: 'html',
      maxSize: 50,
      maxExpand: 300
    });
    await __waitLayoutAndFonts(formulaEl);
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

window.__renderBatch = async function(reqId, items) {
  try {
    if (typeof katex === 'undefined' || !Array.isArray(items)) {
      KaTeXBridge.onBatchRendered(reqId, false, 0, 0, '');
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
      var right = Math.ceil(Math.max(rowRect.right, formulaRect.right, katexRect.right) + 4);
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
    KaTeXBridge.onBatchRendered(reqId, false, 0, 0, '');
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
      padding: 3px 5px;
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
