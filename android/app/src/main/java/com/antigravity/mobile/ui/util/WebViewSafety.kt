package com.antigravity.mobile.ui.util

import android.app.Activity
import android.content.Context
import android.content.ContextWrapper
import android.content.MutableContextWrapper
import android.view.ViewGroup
import android.webkit.WebView
import android.webkit.WebViewClient
import com.antigravity.mobile.data.service.DiagnosticLogStore
import kotlinx.coroutines.CancellationException

/**
 * Visual Context wrapper for [WebView] instances that avoids both:
 * 1. Passing a non-visual `applicationContext` directly to [WebView], which causes fatal crashes on
 *    Android 14–16 and MIUI/HyperOS (`UnsupportedOperationException` on `getDisplay()`,
 *    `Resources$NotFoundException: failed to redirect ResourcesImpl`, `BadTokenException`, or theme/ForceDark
 *    redirection failures when WebView initializes or attaches inside a `ModalBottomSheet` dialog window).
 * 2. Retaining `MainActivity` via Android 14+ Chromium `UiModeManager` listeners or post-destroy
 *    context references: [Context.UI_MODE_SERVICE] is delegated to `applicationContext`, and
 *    [detachFromActivity] swaps [baseContext] to `applicationContext` right after [WebView.destroy].
 */
internal class SafeWebViewContextWrapper(
    visualContext: Context
) : MutableContextWrapper(visualContext) {
    private val appContext: Context = visualContext.applicationContext ?: visualContext

    override fun getSystemService(name: String): Any? {
        if (name == Context.UI_MODE_SERVICE) {
            return appContext.getSystemService(name)
        }
        return super.getSystemService(name)
    }

    fun detachFromActivity() {
        if (baseContext !== appContext) {
            baseContext = appContext
        }
    }
}

internal object WebViewSafety {
    /**
     * Maximum HTML file size (8 MB) loaded as an inline string into [WebView.loadDataWithBaseURL].
     * Larger HTML documents route directly to external browser / download fallback instead of risking
     * `OutOfMemoryError` or Chromium renderer OOM kills.
     */
    const val MAX_INLINE_HTML_PREVIEW_BYTES: Long = 8L * 1024L * 1024L

    internal fun findActivity(context: Context): Activity? {
        var cur: Context? = context
        var depth = 0
        while (cur is ContextWrapper && depth < 16) {
            if (cur is Activity) return cur
            val next = cur.baseContext
            if (next === cur) break
            cur = next
            depth++
        }
        return null
    }

    /**
     * Instantiates a [WebView] safely with visual-context wrapping, a single visual retry
     * (preferring the unwrapped host [Activity] when [context] is a Dialog `ContextThemeWrapper`,
     * mitigating Android 15/16 & ColorOS/HyperOS `ResourcesImpl` redirection failures inside
     * `ModalBottomSheet` windows), and an `applicationContext` last-resort fallback. Returns `null`
     * instead of crashing the host app when System WebView is unavailable, mid-update, or incompatible.
     */
    fun createSafeWebView(
        context: Context,
        logTag: String,
        factory: (Context) -> WebView = { WebView(it) }
    ): WebView? = createWithVisualRetry(
        context = context,
        logTag = logTag,
        factory = factory
    )

    internal fun <T : Any> createWithVisualRetry(
        context: Context,
        logTag: String,
        wrapVisual: (Context) -> Context = { SafeWebViewContextWrapper(it) },
        resolveRetryContext: (Context) -> Context = { ctx ->
            findActivity(ctx)?.takeIf { it !== ctx && !it.isFinishing && !it.isDestroyed } ?: ctx
        },
        factory: (Context) -> T
    ): T? {
        val appContext = context.applicationContext ?: context

        val firstAttempt = try {
            return factory(wrapVisual(context))
        } catch (ce: CancellationException) {
            throw ce
        } catch (t: Throwable) {
            t
        }
        DiagnosticLogStore.recordError(
            logTag,
            "WebView init attempt 1 (visual wrapper) failed: ${firstAttempt.javaClass.simpleName}",
            firstAttempt
        )

        // Retry once with visual wrapper (preferring the unwrapped host Activity when invoked from
        // a ModalBottomSheet Dialog ContextThemeWrapper); also resolves Android 16 first-init races.
        val retryVisualContext = runCatching { resolveRetryContext(context) }.getOrDefault(context)
        val secondAttempt = try {
            return factory(wrapVisual(retryVisualContext))
        } catch (ce: CancellationException) {
            throw ce
        } catch (t: Throwable) {
            t
        }
        DiagnosticLogStore.recordError(
            logTag,
            "WebView init attempt 2 (visual retry) failed: ${secondAttempt.javaClass.simpleName}",
            secondAttempt
        )

        if (appContext !== context && appContext !== retryVisualContext) {
            val thirdAttempt = try {
                return factory(appContext)
            } catch (ce: CancellationException) {
                throw ce
            } catch (t: Throwable) {
                t
            }
            DiagnosticLogStore.recordError(
                logTag,
                "WebView init attempt 3 (applicationContext fallback) failed: ${thirdAttempt.javaClass.simpleName}",
                thirdAttempt
            )
        }
        return null
    }

    /**
     * Safely tears down a [WebView] and detaches any [SafeWebViewContextWrapper] from its Activity
     * so Chromium listeners never retain `MainActivity` after disposal.
     */
    fun releaseSafeWebView(
        webView: WebView,
        jsInterfaceNames: List<String> = emptyList(),
        clearTouchListener: Boolean = true
    ) {
        val wrapper = webView.context as? SafeWebViewContextWrapper
        runCatching {
            if (clearTouchListener) {
                webView.setOnTouchListener(null)
            }
            webView.stopLoading()
            for (name in jsInterfaceNames) {
                runCatching { webView.removeJavascriptInterface(name) }
            }
            webView.webChromeClient = null
            webView.webViewClient = WebViewClient()
            (webView.parent as? ViewGroup)?.removeView(webView)
            webView.clearHistory()
            webView.loadUrl("about:blank")
            webView.onPause()
            webView.destroy()
        }
        runCatching {
            wrapper?.detachFromActivity()
        }
    }
}
