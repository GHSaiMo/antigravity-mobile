package com.antigravity.mobile.ui.components

import android.content.ComponentCallbacks2
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class MermaidRenderEngineTest {

    @Test
    fun idleWebViewReclaimPolicy_matchesKaTeXWindowAndGuardsBusyRenders() {
        assertEquals(
            "Mermaid offscreen WebView idle timeout should match KaTeX 25s reclaim window",
            25_000L,
            MermaidRenderEngine.WEBVIEW_IDLE_RELEASE_MS
        )

        assertTrue(
            "Idle WebView with no active renders should be eligible for reclaim",
            MermaidRenderEngine.canReleaseIdleWebView(
                hasWebView = true,
                inFlightCount = 0,
                pendingRenderCount = 0
            )
        )
        assertFalse(
            "Null WebView must not trigger teardown",
            MermaidRenderEngine.canReleaseIdleWebView(
                hasWebView = false,
                inFlightCount = 0,
                pendingRenderCount = 0
            )
        )
        assertFalse(
            "WebView with active single-flight render must not be reclaimed mid-flight",
            MermaidRenderEngine.canReleaseIdleWebView(
                hasWebView = true,
                inFlightCount = 1,
                pendingRenderCount = 0
            )
        )
        assertFalse(
            "WebView with pending JS callback must not be reclaimed mid-flight",
            MermaidRenderEngine.canReleaseIdleWebView(
                hasWebView = true,
                inFlightCount = 0,
                pendingRenderCount = 1
            )
        )
    }

    @Test
    fun trimMemoryPolicy_releasesWebViewOnBackgroundAndCriticalTrim() {
        @Suppress("DEPRECATION")
        assertTrue(
            "Background trim should release Mermaid WebView holding 3.2MB JS runtime",
            MermaidRenderEngine.shouldReleaseWebViewOnTrim(ComponentCallbacks2.TRIM_MEMORY_BACKGROUND)
        )
        @Suppress("DEPRECATION")
        assertTrue(
            "Critical memory trim should release Mermaid WebView",
            MermaidRenderEngine.shouldReleaseWebViewOnTrim(ComponentCallbacks2.TRIM_MEMORY_RUNNING_CRITICAL)
        )
        @Suppress("DEPRECATION")
        assertFalse(
            "Ordinary UI-hidden trim should keep Mermaid WebView warm until idle timer expires",
            MermaidRenderEngine.shouldReleaseWebViewOnTrim(ComponentCallbacks2.TRIM_MEMORY_UI_HIDDEN)
        )
        @Suppress("DEPRECATION")
        assertFalse(
            "Running-low trim should only shrink bitmap cache without tearing down WebView",
            MermaidRenderEngine.shouldReleaseWebViewOnTrim(ComponentCallbacks2.TRIM_MEMORY_RUNNING_LOW)
        )
    }
}
