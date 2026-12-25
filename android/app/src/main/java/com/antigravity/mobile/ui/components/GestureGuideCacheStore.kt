package com.antigravity.mobile.ui.components

import android.content.Context
import com.antigravity.mobile.ui.util.L10n
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.withContext
import okhttp3.OkHttpClient
import okhttp3.Request
import java.io.File
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.TimeUnit

internal sealed class GestureGuideFetchResult {
    data class Ok(val bytes: ByteArray, val etag: String?) : GestureGuideFetchResult()
    data object NotModified : GestureGuideFetchResult()
    data object Failed : GestureGuideFetchResult()
}

/**
 * Three-tier local-first store for the embedded official gesture guide:
 * - L0: Bundled snapshot of the current official website pages (`assets/gestures/`)
 * - L1: Persistent disk cache (`cacheDir/gesture_guide_cache`) invalidated on app baseline upgrades
 * - L2: Silent background `If-None-Match` (ETag) refresh from `https://multigravity.app`
 */
internal class GestureGuideCacheStore(
    private val cacheDir: File,
    private val assetReader: (String) -> ByteArray?,
    private val httpFetcher: suspend (url: String, ifNoneMatch: String?) -> GestureGuideFetchResult
) {
    private enum class ValidationType { HTML, CSS, JS }

    private data class AssetSpec(
        val cacheRelativePath: String,
        val assetFilename: String,
        val validationType: ValidationType
    ) {
        val remoteUrl: String get() = "https://$HOST/$cacheRelativePath"
    }

    private val lock = Any()
    private val memoryCache = ConcurrentHashMap<String, ByteArray>()
    private val baselineVersion: String by lazy { readBaselineVersion(assetReader) }
    @Volatile
    private var baselineReconciled: Boolean = false

    fun loadHtml(filename: String, isDark: Boolean): ByteArray? {
        val raw = readAsset(htmlSpec(filename)) ?: readAsset(htmlSpec("gestures.html")) ?: return null
        return injectEmbeddedAttributes(
            htmlBytes = raw,
            platform = "android",
            theme = if (isDark) "dark" else "light"
        )
    }

    fun loadCss(): ByteArray? = readAsset(CSS_SPEC)

    fun loadJs(): ByteArray? = readAsset(JS_SPEC)

    /**
     * Silently checks `https://multigravity.app` for newer HTML/CSS/JS using `If-None-Match`.
     * Commits all three assets atomically only if every response succeeds and validates.
     * Returns `true` ONLY when live bytes actually differ from what was previously served.
     */
    suspend fun refreshIfNeeded(lang: L10n.AppLang): Boolean = withContext(Dispatchers.IO) {
        val triplet = listOf(htmlSpec(gestureGuideFilename(lang)), CSS_SPEC, JS_SPEC)

        data class FetchedItem(
            val spec: AssetSpec,
            val newBytes: ByteArray?, // null means 304 Not Modified
            val etag: String?,
            val previousBytes: ByteArray?
        )

        val fetched: List<FetchedItem?> = coroutineScope {
            triplet.map { spec ->
                async {
                    val previousBytes = readAsset(spec)
                    val existingEtag = readDiskEtagIfCached(spec)
                    when (val result = httpFetcher(spec.remoteUrl, existingEtag)) {
                        is GestureGuideFetchResult.NotModified -> {
                            if (!hasDiskCache(spec)) return@async null
                            FetchedItem(spec, null, existingEtag, previousBytes)
                        }
                        is GestureGuideFetchResult.Ok -> {
                            if (!isValidPayload(result.bytes, spec.validationType)) return@async null
                            FetchedItem(spec, result.bytes, result.etag, previousBytes)
                        }
                        is GestureGuideFetchResult.Failed -> null
                    }
                }
            }.awaitAll()
        }

        if (fetched.any { it == null }) return@withContext false

        var didVisualContentChange = false
        for (item in fetched) {
            val nonNull = item ?: continue
            val newBytes = nonNull.newBytes ?: continue
            if (nonNull.previousBytes == null || !nonNull.previousBytes.contentEquals(newBytes)) {
                didVisualContentChange = true
            }
            writeDiskAsset(newBytes, nonNull.etag, nonNull.spec)
        }
        didVisualContentChange
    }

    private fun ensureBaselineReconciledLocked() {
        if (baselineReconciled) return
        val version = baselineVersion
        val marker = File(cacheDir, "baseline.txt")
        val stored = runCatching { marker.takeIf { it.isFile }?.readText(Charsets.UTF_8)?.trim() }.getOrNull()
        if (stored != version) {
            runCatching { cacheDir.deleteRecursively() }
            runCatching {
                cacheDir.mkdirs()
                writeAtomic(marker, version.toByteArray(Charsets.UTF_8))
            }
            memoryCache.clear()
        }
        baselineReconciled = true
    }

    private fun diskFile(spec: AssetSpec): File = File(cacheDir, spec.cacheRelativePath)

    private fun etagFile(spec: AssetSpec): File = File(cacheDir, "${spec.cacheRelativePath}.etag")

    private fun hasDiskCache(spec: AssetSpec): Boolean = synchronized(lock) {
        ensureBaselineReconciledLocked()
        diskFile(spec).isFile
    }

    private fun readDiskEtagIfCached(spec: AssetSpec): String? = synchronized(lock) {
        ensureBaselineReconciledLocked()
        if (!diskFile(spec).isFile) return null
        val tagFile = etagFile(spec)
        if (!tagFile.isFile) return null
        runCatching { tagFile.readText(Charsets.UTF_8).trim() }.getOrNull()?.takeIf { it.isNotEmpty() }
    }

    private fun readAsset(spec: AssetSpec): ByteArray? {
        if (baselineReconciled) {
            memoryCache[spec.cacheRelativePath]?.let { return it }
        }
        synchronized(lock) {
            ensureBaselineReconciledLocked()
            memoryCache[spec.cacheRelativePath]?.let { return it }
            val file = diskFile(spec)
            if (file.isFile) {
                val diskBytes = runCatching { file.readBytes() }.getOrNull()
                if (diskBytes != null && isValidPayload(diskBytes, spec.validationType)) {
                    memoryCache[spec.cacheRelativePath] = diskBytes
                    return diskBytes
                }
            }
        }
        val bundled = runCatching { assetReader(spec.assetFilename) }.getOrNull() ?: return null
        memoryCache.putIfAbsent(spec.cacheRelativePath, bundled)
        return memoryCache[spec.cacheRelativePath] ?: bundled
    }

    private fun writeDiskAsset(bytes: ByteArray, etag: String?, spec: AssetSpec) {
        synchronized(lock) {
            ensureBaselineReconciledLocked()
            memoryCache[spec.cacheRelativePath] = bytes
            val target = diskFile(spec)
            runCatching {
                target.parentFile?.mkdirs()
                writeAtomic(target, bytes)
            }
            val tagTarget = etagFile(spec)
            runCatching {
                if (!etag.isNullOrBlank()) {
                    tagTarget.parentFile?.mkdirs()
                    writeAtomic(tagTarget, etag.trim().toByteArray(Charsets.UTF_8))
                } else if (tagTarget.exists()) {
                    tagTarget.delete()
                }
            }
        }
    }

    private fun writeAtomic(target: File, bytes: ByteArray) {
        val parent = target.parentFile
        if (parent != null && !parent.exists()) parent.mkdirs()
        val tmp = File(parent ?: cacheDir, ".${target.name}.${System.nanoTime()}.tmp")
        try {
            tmp.writeBytes(bytes)
            if (!tmp.renameTo(target)) {
                target.writeBytes(bytes)
                tmp.delete()
            }
        } finally {
            if (tmp.exists()) tmp.delete()
        }
    }

    companion object {
        const val HOST = "multigravity.app"
        const val MAX_ASSET_BYTES = 512 * 1024
        val EMPTY_SVG_BYTES: ByteArray = "<svg xmlns=\"http://www.w3.org/2000/svg\"/>".toByteArray(Charsets.UTF_8)

        private val CSS_SPEC = AssetSpec("css/gestures.css", "gestures.css", ValidationType.CSS)
        private val JS_SPEC = AssetSpec("js/gestures.js", "gestures.js", ValidationType.JS)
        private val HTML_TAG_REGEX = Regex("<html\\b([^>]*)>", RegexOption.IGNORE_CASE)
        private val EMBEDDED_ATTR_REGEX = Regex("\\s+data-(?:embedded|theme)\\s*=\\s*\"[^\"]*\"", RegexOption.IGNORE_CASE)
        private val BASELINE_JSON_REGEX = Regex("\"baselineVersion\"\\s*:\\s*\"([^\"]+)\"")

        @Volatile
        private var sharedInstance: GestureGuideCacheStore? = null

        private val defaultHttpClient: OkHttpClient by lazy {
            com.antigravity.mobile.data.service.SharedOkHttpClient.newBuilder()
                .connectTimeout(8, TimeUnit.SECONDS)
                .readTimeout(10, TimeUnit.SECONDS)
                .callTimeout(12, TimeUnit.SECONDS)
                .retryOnConnectionFailure(false)
                .cache(null)
                .build()
        }

        fun shared(context: Context): GestureGuideCacheStore {
            sharedInstance?.let { return it }
            return synchronized(this) {
                sharedInstance?.let { return it }
                val appContext = context.applicationContext ?: context
                val store = GestureGuideCacheStore(
                    cacheDir = File(appContext.cacheDir, "gesture_guide_cache"),
                    assetReader = { filename ->
                        runCatching {
                            appContext.assets.open("gestures/$filename").use { it.readBytes() }
                        }.getOrNull()
                    },
                    httpFetcher = { url, ifNoneMatch -> fetchWithOkHttp(url, ifNoneMatch) }
                )
                sharedInstance = store
                store
            }
        }

        private fun htmlSpec(filename: String): AssetSpec =
            AssetSpec(filename, filename, ValidationType.HTML)

        private fun readBaselineVersion(assetReader: (String) -> ByteArray?): String {
            val manifestBytes = runCatching { assetReader("gestures-manifest.json") }.getOrNull() ?: return "v1"
            val text = manifestBytes.toString(Charsets.UTF_8)
            return BASELINE_JSON_REGEX.find(text)?.groupValues?.getOrNull(1)?.takeIf { it.isNotBlank() } ?: "v1"
        }

        internal fun readBoundedBytes(input: java.io.InputStream, maxBytes: Int = MAX_ASSET_BYTES): ByteArray? {
            val out = java.io.ByteArrayOutputStream()
            val buf = ByteArray(8192)
            var total = 0
            while (true) {
                val read = input.read(buf)
                if (read < 0) break
                total += read
                if (total > maxBytes) return null
                out.write(buf, 0, read)
            }
            return out.toByteArray()
        }

        private fun fetchWithOkHttp(url: String, ifNoneMatch: String?): GestureGuideFetchResult {
            val reqBuilder = Request.Builder()
                .url(url)
                .header("Cache-Control", "no-cache")
            if (!ifNoneMatch.isNullOrBlank()) {
                reqBuilder.header("If-None-Match", ifNoneMatch)
            }
            return try {
                defaultHttpClient.newCall(reqBuilder.build()).execute().use { resp ->
                    when (resp.code) {
                        304 -> GestureGuideFetchResult.NotModified
                        200 -> {
                            val body = resp.body ?: return GestureGuideFetchResult.Failed
                            val contentLen = body.contentLength()
                            if (contentLen > MAX_ASSET_BYTES) return GestureGuideFetchResult.Failed
                            val bytes = body.byteStream().use { readBoundedBytes(it, MAX_ASSET_BYTES) }
                                ?: return GestureGuideFetchResult.Failed
                            GestureGuideFetchResult.Ok(
                                bytes = bytes,
                                etag = resp.header("ETag")?.trim()
                            )
                        }
                        else -> GestureGuideFetchResult.Failed
                    }
                }
            } catch (_: Throwable) {
                GestureGuideFetchResult.Failed
            }
        }

        internal fun isValidHtmlPayload(bytes: ByteArray): Boolean =
            isValidPayload(bytes, ValidationType.HTML)

        internal fun isValidCssPayload(bytes: ByteArray): Boolean =
            isValidPayload(bytes, ValidationType.CSS)

        internal fun isValidJsPayload(bytes: ByteArray): Boolean =
            isValidPayload(bytes, ValidationType.JS)

        private fun isValidPayload(bytes: ByteArray, type: ValidationType): Boolean {
            if (bytes.isEmpty() || bytes.size > MAX_ASSET_BYTES) return false
            val text = bytes.toString(Charsets.UTF_8)
            return when (type) {
                ValidationType.HTML -> {
                    val lower = text.lowercase()
                    lower.contains("<!doctype html>") &&
                        text.contains("class=\"lesson\"") &&
                        text.contains("css/gestures.css") &&
                        text.contains("js/gestures.js")
                }
                ValidationType.CSS -> text.contains("--gesture-guide")
                ValidationType.JS -> text.contains("dataset.gestures")
            }
        }

        internal fun injectEmbeddedAttributes(
            htmlBytes: ByteArray,
            platform: String,
            theme: String
        ): ByteArray {
            val html = htmlBytes.toString(Charsets.UTF_8)
            val match = HTML_TAG_REGEX.find(html) ?: return htmlBytes
            val cleanedAttrs = EMBEDDED_ATTR_REGEX.replace(match.groupValues[1], "")
            val replacement = "<html$cleanedAttrs data-embedded=\"$platform\" data-theme=\"$theme\">"
            val updated = html.replaceRange(match.range, replacement)
            return updated.toByteArray(Charsets.UTF_8)
        }
    }
}
