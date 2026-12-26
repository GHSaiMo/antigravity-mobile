package com.antigravity.mobile.ui.components

import android.content.Context
import java.io.File
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.atomic.AtomicBoolean

/**
 * Pure local-bundle store for the embedded gesture guide.
 * Serves only the version-matched snapshot packaged inside `assets/gestures/`
 * with zero network requests and no remote override. Any leftover disk cache
 * from older versions (`cacheDir/gesture_guide_cache`) is removed lazily on
 * first asset load (off the main thread inside WebView's request interceptor).
 */
internal class GestureGuideCacheStore(
    private val legacyCacheDir: File?,
    private val assetReader: (String) -> ByteArray?
) {
    private val memoryCache = ConcurrentHashMap<String, ByteArray>()
    private val legacyCleanupDone = AtomicBoolean(false)

    fun loadHtml(filename: String, isDark: Boolean): ByteArray? {
        cleanupLegacyCacheOnce()
        val raw = readBundledAsset(filename) ?: readBundledAsset("gestures.html") ?: return null
        return injectEmbeddedAttributes(
            htmlBytes = raw,
            platform = "android",
            theme = if (isDark) "dark" else "light"
        )
    }

    fun loadCss(): ByteArray? {
        cleanupLegacyCacheOnce()
        return readBundledAsset("gestures.css")
    }

    fun loadJs(): ByteArray? {
        cleanupLegacyCacheOnce()
        return readBundledAsset("gestures.js")
    }

    private fun cleanupLegacyCacheOnce() {
        val dir = legacyCacheDir ?: return
        if (legacyCleanupDone.compareAndSet(false, true)) {
            runCatching {
                if (dir.exists()) dir.deleteRecursively()
            }
        }
    }

    fun trimMemory() {
        memoryCache.clear()
    }

    private fun readBundledAsset(filename: String): ByteArray? {
        memoryCache[filename]?.let { return it }
        val bundled = runCatching { assetReader(filename) }.getOrNull() ?: return null
        memoryCache.putIfAbsent(filename, bundled)
        return memoryCache[filename] ?: bundled
    }

    companion object {
        const val HOST = "multigravity.app"
        val EMPTY_SVG_BYTES: ByteArray = "<svg xmlns=\"http://www.w3.org/2000/svg\"/>".toByteArray(Charsets.UTF_8)

        private val HTML_TAG_REGEX = Regex("<html\\b([^>]*)>", RegexOption.IGNORE_CASE)
        private val EMBEDDED_ATTR_REGEX = Regex("\\s+data-(?:embedded|theme)\\s*=\\s*\"[^\"]*\"", RegexOption.IGNORE_CASE)

        @Volatile
        private var sharedInstance: GestureGuideCacheStore? = null

        fun trimMemoryIfInitialized() {
            sharedInstance?.trimMemory()
        }

        fun shared(context: Context): GestureGuideCacheStore {
            sharedInstance?.let { return it }
            return synchronized(this) {
                sharedInstance?.let { return it }
                val appContext = context.applicationContext ?: context
                val store = GestureGuideCacheStore(
                    legacyCacheDir = File(appContext.cacheDir, "gesture_guide_cache"),
                    assetReader = { filename ->
                        runCatching {
                            appContext.assets.open("gestures/$filename").use { it.readBytes() }
                        }.getOrNull()
                    }
                )
                sharedInstance = store
                store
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
