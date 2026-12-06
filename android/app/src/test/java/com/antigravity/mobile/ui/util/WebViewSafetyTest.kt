package com.antigravity.mobile.ui.util

import android.content.Context
import android.content.ContextWrapper
import android.content.res.Resources
import kotlinx.coroutines.CancellationException
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test

class WebViewSafetyTest {

    private class FakeAppContext : ContextWrapper(null) {
        val uiModeService = Any()
        override fun getApplicationContext(): Context = this
        override fun getSystemService(name: String): Any? {
            return if (name == Context.UI_MODE_SERVICE) uiModeService else null
        }
    }

    private class FakeActivityContext(private val app: FakeAppContext) : ContextWrapper(null) {
        override fun getApplicationContext(): Context = app
    }

    @Test
    fun `first attempt uses SafeWebViewContextWrapper and delegates UI_MODE_SERVICE to applicationContext`() {
        val app = FakeAppContext()
        val activity = FakeActivityContext(app)
        var receivedContext: Context? = null

        val created = WebViewSafety.createWithVisualRetry(
            context = activity,
            logTag = "Test"
        ) { ctx ->
            receivedContext = ctx
            "webview-ok"
        }

        assertEquals("webview-ok", created)
        assertTrue(receivedContext is SafeWebViewContextWrapper)
        assertSame(app.uiModeService, receivedContext?.getSystemService(Context.UI_MODE_SERVICE))
    }

    @Test
    fun `retries once with visual wrapper when Android 16 ResourcesNotFoundException occurs on first init`() {
        val app = FakeAppContext()
        val activity = FakeActivityContext(app)
        val attempts = mutableListOf<Context>()

        val created = WebViewSafety.createWithVisualRetry(
            context = activity,
            logTag = "Test"
        ) { ctx ->
            attempts += ctx
            if (attempts.size == 1) {
                throw Resources.NotFoundException("failed to redirect ResourcesImpl")
            }
            "webview-retry-ok"
        }

        assertEquals("webview-retry-ok", created)
        assertEquals(2, attempts.size)
        assertTrue(attempts[0] is SafeWebViewContextWrapper)
        assertTrue(attempts[1] is SafeWebViewContextWrapper)
    }

    @Test
    fun `falls back to applicationContext on third attempt when both visual attempts fail`() {
        val app = FakeAppContext()
        val activity = FakeActivityContext(app)
        val attempts = mutableListOf<Context>()

        val created = WebViewSafety.createWithVisualRetry(
            context = activity,
            logTag = "Test"
        ) { ctx ->
            attempts += ctx
            if (attempts.size < 3) {
                throw IllegalStateException("visual init failed")
            }
            "webview-appctx-fallback"
        }

        assertEquals("webview-appctx-fallback", created)
        assertEquals(3, attempts.size)
        assertTrue(attempts[0] is SafeWebViewContextWrapper)
        assertTrue(attempts[1] is SafeWebViewContextWrapper)
        assertSame(app, attempts[2])
    }

    @Test
    fun `returns null instead of throwing when all init attempts fail`() {
        val app = FakeAppContext()
        val activity = FakeActivityContext(app)
        var calls = 0

        val created = WebViewSafety.createWithVisualRetry<String>(
            context = activity,
            logTag = "Test"
        ) {
            calls++
            throw RuntimeException("MissingWebViewPackageException")
        }

        assertNull(created)
        assertEquals(3, calls)
    }

    @Test(expected = CancellationException::class)
    fun `rethrows CancellationException without swallowing`() {
        val app = FakeAppContext()
        val activity = FakeActivityContext(app)

        WebViewSafety.createWithVisualRetry<String>(
            context = activity,
            logTag = "Test"
        ) {
            throw CancellationException("cancelled")
        }
    }

    @Test
    fun `second visual attempt uses resolved retry host context when dialog wrapper fails`() {
        val app = FakeAppContext()
        val hostActivity = FakeActivityContext(app)
        val dialogWrapper = FakeActivityContext(app)
        val wrappedBases = mutableListOf<Context>()

        val created = WebViewSafety.createWithVisualRetry(
            context = dialogWrapper,
            logTag = "Test",
            wrapVisual = { base ->
                wrappedBases += base
                SafeWebViewContextWrapper(base)
            },
            resolveRetryContext = { hostActivity }
        ) { _ ->
            if (wrappedBases.size == 1) {
                throw Resources.NotFoundException("dialog wrapper failed on ColorOS")
            }
            "webview-host-activity-ok"
        }

        assertEquals("webview-host-activity-ok", created)
        assertEquals(2, wrappedBases.size)
        assertSame(dialogWrapper, wrappedBases[0])
        assertSame(hostActivity, wrappedBases[1])
    }
}
