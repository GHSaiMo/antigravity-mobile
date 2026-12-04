package com.antigravity.mobile.ui.components

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class MarkdownWebLinkTest {

    @Test
    fun `autoLinkBareWebUrls wraps plain http and https URLs and strips trailing punctuation`() {
        val input = "Check https://multigravity.app/guide-mobile.html, and http://example.com:8080/a?b=1!"
        val out = autoLinkBareWebUrls(input)
        assertEquals(
            "Check <https://multigravity.app/guide-mobile.html>, and <http://example.com:8080/a?b=1>!",
            out
        )
    }

    @Test
    fun `autoLinkBareWebUrls handles CJK adjacent text and punctuation`() {
        val input = "请访问https://multigravity.app/zh.html，以及（https://github.com/GHSaiMo/antigravity-mobile）。"
        val out = autoLinkBareWebUrls(input)
        assertEquals(
            "请访问<https://multigravity.app/zh.html>，以及（<https://github.com/GHSaiMo/antigravity-mobile>）。",
            out
        )
    }

    @Test
    fun `autoLinkBareWebUrls preserves balanced parens and skips inline code or existing links`() {
        val input = "See https://en.wikipedia.org/wiki/Swift_(programming_language) and `https://code.example.com` and [docs](https://multigravity.app) and <https://already.example.com>."
        val out = autoLinkBareWebUrls(input)
        assertEquals(
            "See <https://en.wikipedia.org/wiki/Swift_(programming_language)> and `https://code.example.com` and [docs](https://multigravity.app) and <https://already.example.com>.",
            out
        )
    }

    @Test
    fun `isExternalWebUrl distinguishes public URLs from gateway file endpoints and local paths`() {
        assertTrue(isExternalWebUrl("https://multigravity.app/guide-mobile.html"))
        assertTrue(isExternalWebUrl("https://github.com/GHSaiMo/antigravity-mobile/blob/main/README.md"))
        assertTrue(isExternalWebUrl("https://github.com/GHSaiMo/antigravity-mobile/blob/main/main.go"))
        assertFalse(isExternalWebUrl("file:///Users/demo/README.md"))
        assertFalse(isExternalWebUrl("https://127.0.0.1:58900/api/v1/files/raw?uri=file:///a.pdf"))
        assertFalse(isExternalWebUrl("https://r-abc.hk1.multigravity.app/static/artifacts/report.html"))
        assertFalse(isExternalWebUrl("sidecar://swarm/board"))
    }

    @Test
    fun `MarkdownPlainText strips angle autolinks cleanly`() {
        assertEquals(
            "Open https://multigravity.app now",
            MarkdownPlainText.inline("Open <https://multigravity.app> now")
        )
    }
}
