package com.antigravity.mobile.ui.components

import android.content.ComponentCallbacks2
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class SecurityWave2KaTeXTest {

    @Test
    fun rendererHtml_usesSyntheticHttpsOriginStrictCspAndNoInlineScript() {
        val html = KaTeXRenderEngine.RENDERER_HTML

        assertTrue(
            "KaTeX renderer HTML must enforce strict CSP meta tag",
            html.contains(KaTeXRenderEngine.KATEX_STRICT_CSP_META_TAG)
        )
        assertTrue(
            "KaTeX CSP script-src must restrict to synthetic origin without unsafe-inline or unsafe-eval",
            KaTeXRenderEngine.KATEX_STRICT_CSP_META_TAG.contains("script-src https://katex.local;")
        )
        assertFalse(
            "KaTeX renderer HTML must not reference file:// URLs",
            html.contains("file://", ignoreCase = true)
        )
        assertTrue(html.contains("""href="https://katex.local/katex.min.css""""))
        assertTrue(html.contains("""src="https://katex.local/katex.min.js""""))
        assertTrue(html.contains("""src="https://katex.local/mhchem.min.js""""))
        assertTrue(html.contains("""src="https://katex.local/bootstrap.js""""))

        // Every <script> tag in the template must load from https://katex.local/ (zero inline script blocks).
        val scriptTags = Regex("""<script\b[^>]*>""", RegexOption.IGNORE_CASE).findAll(html).map { it.value }.toList()
        assertEquals(3, scriptTags.size)
        for (tag in scriptTags) {
            assertTrue("Script tag must load from synthetic HTTPS origin: $tag", tag.contains("""src="https://katex.local/"""))
        }
    }

    @Test
    fun resolveKaTeXAsset_servesAllowlistedAssetsAndFontsOnly() {
        val css = KaTeXRenderEngine.resolveKaTeXAsset("https", "katex.local", "/katex.min.css")
        assertNotNull(css)
        assertEquals("katex/katex.min.css", css!!.assetPath)
        assertEquals("text/css", css.mimeType)
        assertEquals("UTF-8", css.encoding)

        val js = KaTeXRenderEngine.resolveKaTeXAsset("https", "katex.local", "/katex.min.js")
        assertNotNull(js)
        assertEquals("katex/katex.min.js", js!!.assetPath)
        assertEquals("application/javascript", js.mimeType)

        val mhchem = KaTeXRenderEngine.resolveKaTeXAsset("https", "katex.local", "/mhchem.min.js")
        assertNotNull(mhchem)
        assertEquals("katex/mhchem.min.js", mhchem!!.assetPath)

        val bootstrap = KaTeXRenderEngine.resolveKaTeXAsset("https", "katex.local", "/bootstrap.js")
        assertNotNull(bootstrap)
        assertNull(bootstrap!!.assetPath)
        assertNotNull(bootstrap.inlineBody)
        assertTrue(bootstrap.inlineBody!!.contains("trust: false"))

        val font = KaTeXRenderEngine.resolveKaTeXAsset("https", "katex.local", "/fonts/KaTeX_Main-Regular.woff2")
        assertNotNull(font)
        assertEquals("katex/fonts/KaTeX_Main-Regular.woff2", font!!.assetPath)
        assertEquals("font/woff2", font.mimeType)
        assertNull(font.encoding)
    }

    @Test
    fun resolveKaTeXAsset_rejectsPathTraversalExternalOriginsAndNonHttpsSchemes() {
        val deniedCases = listOf(
            // Non-HTTPS schemes
            Triple("http", "katex.local", "/katex.min.js"),
            Triple("file", "", "/android_asset/katex/katex.min.js"),
            Triple("content", "com.example", "/secret"),
            Triple("javascript", "katex.local", "/katex.min.js"),
            // External or spoofed hosts
            Triple("https", "evil.example.com", "/katex.min.js"),
            Triple("https", "katex.local.evil.com", "/katex.min.js"),
            Triple("https", "cdn.jsdelivr.net", "/katex.min.css"),
            // Path traversal & percent-encoding tricks
            Triple("https", "katex.local", "/../mermaid.min.js"),
            Triple("https", "katex.local", "/fonts/../../etc/passwd"),
            Triple("https", "katex.local", "/fonts/%2e%2e/katex.min.js"),
            Triple("https", "katex.local", "/fonts/..%2fsecret.woff2"),
            Triple("https", "katex.local", "/fonts/sub/KaTeX_Main-Regular.woff2"),
            Triple("https", "katex.local", "/fonts/KaTeX_Main-Regular.js"),
            Triple("https", "katex.local", "/fonts/KaTeX\\Main.woff2"),
            Triple("https", "katex.local", "//katex.min.js"),
            Triple("https", "katex.local", "/katex.min.js?foo=1"),
            Triple("https", "katex.local", "/katex.min.js#frag"),
            Triple("https", "katex.local", "/katex.min.js\u0000"),
            // Unmapped bundled files
            Triple("https", "katex.local", "/LICENSE"),
            Triple("https", "katex.local", "/"),
            Triple("https", "katex.local", "/index.html")
        )
        for ((scheme, host, path) in deniedCases) {
            assertNull(
                "Expected denial for $scheme://$host$path",
                KaTeXRenderEngine.resolveKaTeXAsset(scheme, host, path)
            )
        }
    }

    @Test
    fun buildRenderFormulaCall_escapesClosingScriptTagsAndLineSeparators() {
        val maliciousLatex = """\text{</script><script>alert(1)</script>}\u2028\u2029""" + "\u2028\u2029"
        val call = KaTeXRenderEngine.buildRenderFormulaCall(
            reqId = 42L,
            latex = maliciousLatex,
            displayMode = true,
            fontSizeSp = 16.5f,
            colorHex = "#000000</script>"
        )

        assertFalse("Must never contain raw </script>", call.contains("</script>", ignoreCase = true))
        assertFalse("Must never contain raw <", call.contains('<'))
        assertFalse("Must never contain raw >", call.contains('>'))
        assertFalse("Must never contain raw U+2028", call.contains('\u2028'))
        assertFalse("Must never contain raw U+2029", call.contains('\u2029'))
        assertTrue(call.contains("""\u003c/script\u003e"""))
        assertTrue(call.startsWith("window.__renderFormula(42, "))

        // Non-finite fontSizeSp must fall back to a finite positive default.
        val nanCall = KaTeXRenderEngine.buildRenderFormulaCall(
            reqId = 7L,
            latex = "x^2",
            displayMode = false,
            fontSizeSp = Float.NaN,
            colorHex = "#000000"
        )
        assertFalse(nanCall.contains("NaN"))
        assertTrue(nanCall.contains("14.0"))
    }

    @Test
    fun buildRenderBatchCall_escapesScriptBreakoutAndParsesBatchRowsPayload() {
        val call = KaTeXRenderEngine.buildRenderBatchCall(
            reqId = 99L,
            items = listOf(
                KaTeXRenderEngine.BatchJsItem(
                    latex = """\frac{1}{2}</script><script>evil()</script>""" + "\u2028\u2029",
                    displayMode = true,
                    fontSizeSp = 16.5f
                ),
                KaTeXRenderEngine.BatchJsItem(
                    latex = "x^2",
                    displayMode = false,
                    fontSizeSp = Float.NaN
                )
            )
        )
        assertTrue(call.startsWith("window.__renderBatch(99,["))
        assertFalse(call.contains("</script>", ignoreCase = true))
        assertFalse(call.contains('<'))
        assertFalse(call.contains('>'))
        assertFalse(call.contains('\u2028'))
        assertFalse(call.contains('\u2029'))
        assertFalse(call.contains("NaN"))
        assertTrue(call.contains("14.0"))

        val bootstrap = KaTeXRenderEngine.BOOTSTRAP_JS
        assertTrue(bootstrap.contains("window.__renderBatch"))
        assertTrue(bootstrap.contains("warmCoreFonts"))
        assertEquals(2, Regex("""trust:\s*false""").findAll(bootstrap).count())

        val rows = KaTeXRenderEngine.parseBatchRowsPayload("1,4,6,120,38,9.50;0;D;S")
        assertEquals(4, rows.size)
        assertTrue(rows[0].ok)
        assertEquals(4f, rows[0].leftCss, 0.01f)
        assertEquals(6f, rows[0].topCss, 0.01f)
        assertEquals(120f, rows[0].widthCss, 0.01f)
        assertEquals(38f, rows[0].heightCss, 0.01f)
        assertEquals(9.5f, rows[0].baselineFromBottomCss, 0.01f)
        assertFalse(rows[1].ok || rows[1].deferred || rows[1].fallbackSingle)
        assertTrue(rows[2].deferred)
        assertTrue(rows[3].fallbackSingle)
    }

    @Test
    fun shouldCacheNegativeResult_onlyCachesVerifiedSyntaxErrors() {
        assertTrue(
            KaTeXRenderEngine.shouldCacheNegativeResult(
                rendered = false,
                isSyntaxError = true,
                webViewAlive = true,
                crashGenUnchanged = true
            )
        )
        // Timeouts, blank bitmaps, and transient WebView failures must NEVER poison L1 cache.
        assertFalse(
            KaTeXRenderEngine.shouldCacheNegativeResult(
                rendered = false,
                isSyntaxError = false,
                webViewAlive = true,
                crashGenUnchanged = true
            )
        )
        assertFalse(
            KaTeXRenderEngine.shouldCacheNegativeResult(
                rendered = false,
                isSyntaxError = true,
                webViewAlive = false,
                crashGenUnchanged = true
            )
        )
        assertFalse(
            KaTeXRenderEngine.shouldCacheNegativeResult(
                rendered = false,
                isSyntaxError = true,
                webViewAlive = true,
                crashGenUnchanged = false
            )
        )
        assertFalse(
            KaTeXRenderEngine.shouldCacheNegativeResult(
                rendered = true,
                isSyntaxError = true,
                webViewAlive = true,
                crashGenUnchanged = true
            )
        )
    }

    @Test
    fun readyPageUrlAndBootstrapGuards_preventOffscreenStalls() {
        assertTrue(KaTeXRenderEngine.shouldPassThroughMainFrameDataDocument("data", isForMainFrame = true))
        assertTrue(KaTeXRenderEngine.shouldPassThroughMainFrameDataDocument("DATA", isForMainFrame = true))
        assertFalse(KaTeXRenderEngine.shouldPassThroughMainFrameDataDocument("data", isForMainFrame = false))
        assertFalse(KaTeXRenderEngine.shouldPassThroughMainFrameDataDocument("file", isForMainFrame = true))
        assertFalse(KaTeXRenderEngine.shouldPassThroughMainFrameDataDocument("https", isForMainFrame = true))

        assertFalse(KaTeXRenderEngine.isValidReadyPageUrl(null))
        assertFalse(KaTeXRenderEngine.isValidReadyPageUrl(""))
        assertFalse(KaTeXRenderEngine.isValidReadyPageUrl("about:blank"))
        assertFalse(KaTeXRenderEngine.isValidReadyPageUrl("ABOUT:BLANK"))
        assertFalse(KaTeXRenderEngine.isValidReadyPageUrl("chrome-error://chromewebdata/"))
        assertTrue(KaTeXRenderEngine.isValidReadyPageUrl("https://katex.local/"))
        assertTrue(KaTeXRenderEngine.isValidReadyPageUrl("data:text/html;charset=utf-8;base64,"))

        val bootstrap = KaTeXRenderEngine.BOOTSTRAP_JS
        assertTrue("Font readiness wait must be bounded by timeout", bootstrap.contains("__raceTimeout"))
        assertTrue("Paint wait must not deadlock when rAF is throttled offscreen", bootstrap.contains("__waitPaint"))
        assertTrue("Undefined katex must report non-syntax error code", bootstrap.contains("katex_undefined"))
        assertTrue(KaTeXRenderEngine.formatDiagnosticSummary().contains("ready="))
    }

    @Test
    fun rendererHtmlAndInlineMathLayout_alignScaleAndCapWideFormulas() {
        val html = KaTeXRenderEngine.RENDERER_HTML
        assertTrue(
            "KaTeX CSS must normalize default 1.21em down to match CJK/Latin body text",
            html.contains("font-size: 1.04em !important;")
        )

        // Subscript-heavy inline formula gets positive top padding so baseline aligns with text.
        val subLayout = computeInlineMathLayout(
            widthDp = 48f,
            heightDp = 18f,
            baselineFromBottomDp = 6.5f,
            bodyFontSizeDp = 15f,
            maxWidthDp = 320f
        )
        assertEquals(48f, subLayout.placeholderWidthDp, 0.01f)
        assertTrue("Subscript formula should add top padding to raise baseline", subLayout.padTopDp > 0f)
        assertEquals(0f, subLayout.padBottomDp, 0.01f)

        // Tall inline formula (e.g. integral/sum) receives vertical breathing room on both top and bottom.
        val tallLayout = computeInlineMathLayout(
            widthDp = 96f,
            heightDp = 34f,
            baselineFromBottomDp = 13f,
            bodyFontSizeDp = 15f,
            maxWidthDp = 320f
        )
        assertTrue("Tall formula must preserve breathing room above", tallLayout.padTopDp >= 1.5f)
        assertTrue("Tall formula must preserve breathing room below", tallLayout.padBottomDp >= 1.5f)
        assertEquals(34f + tallLayout.padTopDp + tallLayout.padBottomDp, tallLayout.placeholderHeightDp, 0.01f)

        // Indivisible wide formula wider than available viewport must scale down instead of clipping.
        val wideLayout = computeInlineMathLayout(
            widthDp = 500f,
            heightDp = 28f,
            baselineFromBottomDp = 8f,
            bodyFontSizeDp = 15f,
            maxWidthDp = 250f
        )
        assertEquals(250f, wideLayout.placeholderWidthDp, 0.01f)
        assertTrue("Scaled height must shrink proportionally", wideLayout.placeholderHeightDp < 24f)
    }

    @Test
    fun diskCacheReadGuard_blocksMainThreadAndReleasesWebViewOnCriticalTrim() {
        assertFalse(
            "KaTeX disk cache reads must never execute on Android main thread (StrictMode DiskReadViolation)",
            KaTeXRenderEngine.shouldAllowDiskCacheRead(isMainThread = true)
        )
        assertTrue(
            "KaTeX disk cache reads must remain allowed on background Dispatchers.IO threads",
            KaTeXRenderEngine.shouldAllowDiskCacheRead(isMainThread = false)
        )

        @Suppress("DEPRECATION")
        assertTrue(
            "Critical memory trim should release idle offscreen WebView",
            KaTeXRenderEngine.shouldReleaseWebViewOnTrim(ComponentCallbacks2.TRIM_MEMORY_RUNNING_CRITICAL)
        )
        @Suppress("DEPRECATION")
        assertTrue(
            "Complete memory trim should release idle offscreen WebView",
            KaTeXRenderEngine.shouldReleaseWebViewOnTrim(ComponentCallbacks2.TRIM_MEMORY_COMPLETE)
        )
        @Suppress("DEPRECATION")
        assertFalse(
            "Ordinary background UI-hidden trim must keep hot WebView until idle timer expires",
            KaTeXRenderEngine.shouldReleaseWebViewOnTrim(ComponentCallbacks2.TRIM_MEMORY_UI_HIDDEN)
        )
        @Suppress("DEPRECATION")
        assertFalse(
            "Background trim must not prematurely drop hot WebView",
            KaTeXRenderEngine.shouldReleaseWebViewOnTrim(ComponentCallbacks2.TRIM_MEMORY_BACKGROUND)
        )
    }
}
