package com.antigravity.mobile

import android.content.ComponentCallbacks2
import com.antigravity.mobile.ui.components.AgentEmbedSecurityPolicy
import com.antigravity.mobile.ui.components.MermaidRenderEngine
import com.antigravity.mobile.ui.components.isAllowedLocalVideoPreviewPath
import com.antigravity.mobile.ui.util.InAppBrowserUtils
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File
import java.nio.file.Files

class SwarmAuditPhase2RegressionTest {

    @Test
    fun inAppBrowserUtils_strictlyAllowsOnlyHttpAndHttpsWithHost() {
        assertTrue(InAppBrowserUtils.isSafeBrowserUrl("https://github.com/org/repo/pull/42"))
        assertTrue(InAppBrowserUtils.isSafeBrowserUrl("http://example.com/path?a=1#frag"))
        assertTrue(InAppBrowserUtils.isSafeBrowserUrl("  HTTPS://oauth.example.org/authorize?state=xyz  "))

        assertFalse(InAppBrowserUtils.isSafeBrowserUrl(null))
        assertFalse(InAppBrowserUtils.isSafeBrowserUrl(""))
        assertFalse(InAppBrowserUtils.isSafeBrowserUrl("intent://scan/#Intent;scheme=zxing;end"))
        assertFalse(InAppBrowserUtils.isSafeBrowserUrl("file:///data/data/com.antigravity.mobile/shared_prefs/a.xml"))
        assertFalse(InAppBrowserUtils.isSafeBrowserUrl("content://com.antigravity.mobile.fileprovider/cache/a.png"))
        assertFalse(InAppBrowserUtils.isSafeBrowserUrl("javascript:alert(1)"))
        assertFalse(InAppBrowserUtils.isSafeBrowserUrl("agy://pair?code=1234&host=1.2.3.4"))
        assertFalse(InAppBrowserUtils.isSafeBrowserUrl("https:///missing-host"))
        assertFalse(InAppBrowserUtils.isSafeBrowserUrl("https://example.com/a\r\nX-Inject: 1"))
    }

    @Test
    fun embedMcpRateLimiter_enforcesInFlightAndSlidingWindowCaps() {
        var nowMs = 1_000L
        val limiter = AgentEmbedSecurityPolicy.EmbedMcpRateLimiter(
            maxCallsPerWindow = 3,
            windowMs = 10_000L,
            maxInFlight = 2,
            clockMs = { nowMs }
        )

        // Up to maxInFlight (2) concurrent calls succeed; 3rd concurrent call is rejected.
        assertTrue(limiter.tryAcquire())
        assertTrue(limiter.tryAcquire())
        assertFalse(limiter.tryAcquire())

        // Releasing one slot allows the 3rd call within the window.
        limiter.release()
        assertTrue(limiter.tryAcquire())

        // Even after releasing both in-flight slots, 4th call within 10s window is rejected.
        limiter.release()
        limiter.release()
        assertFalse(limiter.tryAcquire())

        // Advancing past windowMs expires old timestamps and permits new calls.
        nowMs += 10_001L
        assertTrue(limiter.tryAcquire())
        limiter.release()
        // Extra release must not underflow or break future in-flight accounting.
        limiter.release()
        assertTrue(limiter.tryAcquire())
        assertTrue(limiter.tryAcquire())
        assertFalse(limiter.tryAcquire())
    }

    @Test
    fun localVideoPreviewPath_allowsOnlyReadableFilesInsideAppCacheOrFilesDir() {
        val sandboxRoot = Files.createTempDirectory("mgy-video-test").toFile()
        try {
            val cacheDir = File(sandboxRoot, "cache").apply { mkdirs() }
            val filesDir = File(sandboxRoot, "files").apply { mkdirs() }
            val secretDir = File(sandboxRoot, "shared_prefs").apply { mkdirs() }

            val cachedVideo = File(cacheDir, "clip.mp4").apply { writeBytes(byteArrayOf(1, 2, 3)) }
            val storedVideo = File(File(filesDir, "nested").apply { mkdirs() }, "demo.mp4")
                .apply { writeBytes(byteArrayOf(4, 5, 6)) }
            val secretFile = File(secretDir, "tokens.xml").apply { writeText("<secret/>") }
            val traversal = File(cacheDir, "../shared_prefs/tokens.xml")
            val missingFile = File(cacheDir, "does-not-exist.mp4")

            assertTrue(isAllowedLocalVideoPreviewPath(cachedVideo, cacheDir, filesDir))
            assertTrue(isAllowedLocalVideoPreviewPath(storedVideo, cacheDir, filesDir))
            assertFalse(isAllowedLocalVideoPreviewPath(secretFile, cacheDir, filesDir))
            assertFalse(isAllowedLocalVideoPreviewPath(traversal, cacheDir, filesDir))
            assertFalse(isAllowedLocalVideoPreviewPath(missingFile, cacheDir, filesDir))
            assertFalse(isAllowedLocalVideoPreviewPath(cacheDir, cacheDir, filesDir))
        } finally {
            sandboxRoot.deleteRecursively()
        }
    }

    @Suppress("DEPRECATION")
    @Test
    fun mermaidRenderEngine_releasesIdleWebViewOnlyOnBackgroundOrCriticalMemoryTrim() {
        assertFalse(MermaidRenderEngine.shouldReleaseWebViewOnTrim(ComponentCallbacks2.TRIM_MEMORY_UI_HIDDEN))
        assertFalse(MermaidRenderEngine.shouldReleaseWebViewOnTrim(ComponentCallbacks2.TRIM_MEMORY_RUNNING_MODERATE))
        assertFalse(MermaidRenderEngine.shouldReleaseWebViewOnTrim(ComponentCallbacks2.TRIM_MEMORY_RUNNING_LOW))
        assertTrue(MermaidRenderEngine.shouldReleaseWebViewOnTrim(ComponentCallbacks2.TRIM_MEMORY_RUNNING_CRITICAL))
        assertTrue(MermaidRenderEngine.shouldReleaseWebViewOnTrim(ComponentCallbacks2.TRIM_MEMORY_BACKGROUND))
        assertTrue(MermaidRenderEngine.shouldReleaseWebViewOnTrim(ComponentCallbacks2.TRIM_MEMORY_MODERATE))
        assertTrue(MermaidRenderEngine.shouldReleaseWebViewOnTrim(ComponentCallbacks2.TRIM_MEMORY_COMPLETE))
    }
}
