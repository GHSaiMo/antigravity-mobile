package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.L10n
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File

class GestureGuideUrlTest {
    @get:Rule
    val tempFolder = TemporaryFolder()

    @Test
    fun localizedFilenamesAndPrivateSourceFragment() {
        val locales = "zh zh-hant en ja tr vi ko pt-br ru es de fr id th it pl ar uk he ms".split(" ")
        assertEquals(locales.size, L10n.AppLang.entries.size)
        for (locale in locales) {
            val lang = L10n.AppLang.valueOf(locale.uppercase().replace('-', '_'))
            val prefix = if (locale == "en") "" else "$locale-"
            assertEquals("https://multigravity.app/${prefix}gestures.html#share&from=android", gestureGuideUrl(lang))
            assertEquals(
                "https://multigravity.app/${prefix}gestures.html#share&from=android&theme=dark",
                gestureGuideUrl(lang, isDark = true)
            )
            assertEquals(
                "https://multigravity.app/${prefix}gestures.html#share&from=android&theme=light",
                gestureGuideUrl(lang, isDark = false)
            )
        }
    }

    @Test
    fun injectEmbeddedAttributesPreservesLangAndRtlAndReplacesExisting() {
        val input = "<!DOCTYPE html><html lang=\"ar\" dir=\"rtl\" data-theme=\"light\"><head></head></html>"
            .toByteArray(Charsets.UTF_8)
        val output = GestureGuideCacheStore.injectEmbeddedAttributes(input, platform = "android", theme = "dark")
            .toString(Charsets.UTF_8)
        assertTrue(output.contains("<html lang=\"ar\" dir=\"rtl\" data-embedded=\"android\" data-theme=\"dark\">"))
    }

    @Test
    fun cacheStoreServesBundledBaselineAndRefreshesWithEtag() = runBlocking {
        val bundledHtml = """<!DOCTYPE html><html lang="zh-Hans" dir="ltr"><head><link href="css/gestures.css"><script src="js/gestures.js"></script></head><body><article class="lesson">v1</article></body></html>""".toByteArray()
        val bundledCss = ":root { --gesture-guide: 1; }".toByteArray()
        val bundledJs = "document.documentElement.dataset.gestures = 'ready';".toByteArray()
        val manifest = """{"baselineVersion":"base-v1"}""".toByteArray()

        val bundled = mapOf(
            "zh-gestures.html" to bundledHtml,
            "gestures.css" to bundledCss,
            "gestures.js" to bundledJs,
            "gestures-manifest.json" to manifest
        )

        var remoteHtml = bundledHtml
        var remoteHtmlEtag = "\"etag-v1\""
        var sentIfNoneMatch: String? = null
        val cacheDir = File(tempFolder.root, "guide_cache")

        val store = GestureGuideCacheStore(
            cacheDir = cacheDir,
            assetReader = { bundled[it] },
            httpFetcher = { url, ifNoneMatch ->
                when {
                    url.endsWith("/zh-gestures.html") -> {
                        sentIfNoneMatch = ifNoneMatch
                        if (ifNoneMatch == remoteHtmlEtag) GestureGuideFetchResult.NotModified
                        else GestureGuideFetchResult.Ok(remoteHtml, remoteHtmlEtag)
                    }
                    url.endsWith("/css/gestures.css") -> {
                        if (ifNoneMatch == "\"css-v1\"") GestureGuideFetchResult.NotModified
                        else GestureGuideFetchResult.Ok(bundledCss, "\"css-v1\"")
                    }
                    url.endsWith("/js/gestures.js") -> {
                        if (ifNoneMatch == "\"js-v1\"") GestureGuideFetchResult.NotModified
                        else GestureGuideFetchResult.Ok(bundledJs, "\"js-v1\"")
                    }
                    else -> GestureGuideFetchResult.Failed
                }
            }
        )

        // 1. Offline / cold start serves L0 bundled baseline with zero-flash embedded attributes.
        val initialHtml = store.loadHtml("zh-gestures.html", isDark = true)?.toString(Charsets.UTF_8)
        assertNotNull(initialHtml)
        assertTrue(initialHtml!!.contains("data-embedded=\"android\" data-theme=\"dark\""))
        assertTrue(initialHtml.contains(">v1<"))

        // 2. First online refresh with identical bytes writes L1 + ETags without requesting a visual reload.
        assertFalse(store.refreshIfNeeded(L10n.AppLang.ZH))
        assertEquals(null, sentIfNoneMatch)

        // 3. Subsequent refresh sends stored If-None-Match and receives 304.
        assertFalse(store.refreshIfNeeded(L10n.AppLang.ZH))
        assertEquals("\"etag-v1\"", sentIfNoneMatch)

        // 4. Remote updates to v2 -> store commits atomically and signals visual change.
        remoteHtml = """<!DOCTYPE html><html lang="zh-Hans" dir="ltr"><head><link href="css/gestures.css"><script src="js/gestures.js"></script></head><body><article class="lesson">v2</article></body></html>""".toByteArray()
        remoteHtmlEtag = "\"etag-v2\""
        assertTrue(store.refreshIfNeeded(L10n.AppLang.ZH))

        val updatedHtml = store.loadHtml("zh-gestures.html", isDark = false)?.toString(Charsets.UTF_8)
        assertTrue(updatedHtml!!.contains("data-embedded=\"android\" data-theme=\"light\""))
        assertTrue(updatedHtml.contains(">v2<"))

        // 5. Restarting store while offline still serves L1 v2 from disk.
        val offlineRestarted = GestureGuideCacheStore(
            cacheDir = cacheDir,
            assetReader = { bundled[it] },
            httpFetcher = { _, _ -> GestureGuideFetchResult.Failed }
        )
        assertTrue(offlineRestarted.loadHtml("zh-gestures.html", isDark = false)!!.toString(Charsets.UTF_8).contains(">v2<"))
        assertFalse(offlineRestarted.refreshIfNeeded(L10n.AppLang.ZH))

        // 6. Captive portal / invalid payload never poisons L1 cache.
        val poisonedAttempt = GestureGuideCacheStore(
            cacheDir = cacheDir,
            assetReader = { bundled[it] },
            httpFetcher = { _, _ -> GestureGuideFetchResult.Ok("<html>WiFi Login</html>".toByteArray(), "\"bad\"") }
        )
        assertFalse(poisonedAttempt.refreshIfNeeded(L10n.AppLang.ZH))
        assertTrue(poisonedAttempt.loadHtml("zh-gestures.html", isDark = false)!!.toString(Charsets.UTF_8).contains(">v2<"))

        // 7. App upgrade with newer baselineVersion invalidates older L1 and serves new L0.
        val upgradedBundled = bundled.toMutableMap().apply {
            this["gestures-manifest.json"] = """{"baselineVersion":"base-v2"}""".toByteArray()
            this["zh-gestures.html"] = """<!DOCTYPE html><html lang="zh-Hans" dir="ltr"><head><link href="css/gestures.css"><script src="js/gestures.js"></script></head><body><article class="lesson">v3-bundled</article></body></html>""".toByteArray()
        }
        val upgradedStore = GestureGuideCacheStore(
            cacheDir = cacheDir,
            assetReader = { upgradedBundled[it] },
            httpFetcher = { _, _ -> GestureGuideFetchResult.Failed }
        )
        assertTrue(upgradedStore.loadHtml("zh-gestures.html", isDark = true)!!.toString(Charsets.UTF_8).contains(">v3-bundled<"))
    }

    @Test
    fun cacheStoreDefersBaselineReconciliationOutOfInitAndBoundsStreamReads() {
        var manifestReads = 0
        val cacheDir = File(tempFolder.root, "lazy_guide_cache")
        val store = GestureGuideCacheStore(
            cacheDir = cacheDir,
            assetReader = { name ->
                if (name == "gestures-manifest.json") manifestReads++
                when (name) {
                    "gestures-manifest.json" -> """{"baselineVersion":"base-lazy"}""".toByteArray()
                    "gestures.css" -> ":root { --ok: 1; }".toByteArray()
                    else -> null
                }
            },
            httpFetcher = { _, _ -> GestureGuideFetchResult.Failed }
        )
        // Construction (invoked on Main during Compose remember) must perform zero disk/asset I/O.
        assertEquals(0, manifestReads)
        assertFalse(cacheDir.exists())

        // First asset read reconciles baseline lazily and serves CSS.
        assertNotNull(store.loadCss())
        assertEquals(1, manifestReads)
        assertTrue(File(cacheDir, "baseline.txt").isFile)

        // Streaming reader rejects payloads exceeding MAX_ASSET_BYTES without reading unbounded data.
        val exactOk = ByteArray(1024) { 0x41 }
        assertEquals(1024, GestureGuideCacheStore.readBoundedBytes(exactOk.inputStream(), maxBytes = 1024)?.size)
        val tooLarge = ByteArray(1025) { 0x41 }
        assertEquals(null, GestureGuideCacheStore.readBoundedBytes(tooLarge.inputStream(), maxBytes = 1024))
    }
}
