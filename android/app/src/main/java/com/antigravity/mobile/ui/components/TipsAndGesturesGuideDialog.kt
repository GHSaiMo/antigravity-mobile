package com.antigravity.mobile.ui.components

import android.annotation.SuppressLint
import android.view.View
import android.webkit.RenderProcessGoneDetail
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.viewinterop.AndroidView
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.WebViewSafety
import java.io.ByteArrayInputStream
import java.util.concurrent.atomic.AtomicBoolean

internal fun gestureGuideFilename(lang: L10n.AppLang): String {
    val slug = L10n.assetCodeFor(lang)?.lowercase() ?: "zh"
    val prefix = if (lang == L10n.AppLang.EN) "" else "$slug-"
    return "${prefix}gestures.html"
}

internal fun gestureGuideUrl(lang: L10n.AppLang): String =
    "https://multigravity.app/${gestureGuideFilename(lang)}#share&from=android"

internal fun gestureGuideUrl(lang: L10n.AppLang, isDark: Boolean): String {
    val theme = if (isDark) "dark" else "light"
    return "${gestureGuideUrl(lang)}&theme=$theme"
}

private val guidePath = Regex("/(?:[a-z-]+-)?gestures[.]html")
private val noStoreHeaders = mapOf("Cache-Control" to "no-store")

private fun emptyNotFoundResponse(): WebResourceResponse = WebResourceResponse(
    "text/plain",
    "utf-8",
    404,
    "Not Found",
    noStoreHeaders,
    ByteArrayInputStream(ByteArray(0))
)

private fun okResponse(mimeType: String, bytes: ByteArray): WebResourceResponse = WebResourceResponse(
    mimeType,
    "utf-8",
    200,
    "OK",
    noStoreHeaders,
    ByteArrayInputStream(bytes)
)

@SuppressLint("SetJavaScriptEnabled")
@Composable
fun TipsAndGesturesSubpageContent(isDemo: Boolean) {
    val context = LocalContext.current
    val colors = AntigravityTheme.colors
    val lang = L10n.currentLang
    val isDark = colors.isDark
    val store = remember(context) { GestureGuideCacheStore.shared(context) }
    val darkRef = remember { AtomicBoolean(isDark) }
    darkRef.set(isDark)

    var webViewRef by remember(lang) { mutableStateOf<WebView?>(null) }
    var lastAppliedDark by remember(lang) { mutableStateOf(isDark) }
    var renderCrashed by remember(lang) { mutableStateOf(false) }

    // Background silent refresh using If-None-Match (ETag).
    // Only hot-reloads if live bytes actually changed AND the user has not interacted or scrolled yet.
    LaunchedEffect(lang, isDemo) {
        if (isDemo) return@LaunchedEffect
        val changed = store.refreshIfNeeded(lang)
        if (!changed || renderCrashed) return@LaunchedEffect
        val view = webViewRef ?: return@LaunchedEffect
        view.evaluateJavascript(
            "document.documentElement.dataset.userInteracted !== '1' && window.scrollY < 24"
        ) { idle ->
            if (idle == "true") {
                view.reload()
            }
        }
    }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(colors.background)
    ) {
        key(lang) {
            val initialUrl = remember(lang) { gestureGuideUrl(lang, darkRef.get()) }
            AndroidView(
                modifier = Modifier.fillMaxSize(),
                factory = { ctx ->
                    val view = WebViewSafety.createSafeWebView(ctx, "GestureGuide")
                        ?: return@AndroidView View(ctx)
                    view.setBackgroundColor(android.graphics.Color.TRANSPARENT)
                    view.isVerticalScrollBarEnabled = false
                    view.isHorizontalScrollBarEnabled = false
                    view.overScrollMode = View.OVER_SCROLL_NEVER
                    view.isLongClickable = false
                    view.isHapticFeedbackEnabled = false
                    view.setOnLongClickListener { true }
                    view.settings.apply {
                        allowFileAccess = false
                        allowContentAccess = false
                        @Suppress("DEPRECATION")
                        allowFileAccessFromFileURLs = false
                        @Suppress("DEPRECATION")
                        allowUniversalAccessFromFileURLs = false
                        javaScriptEnabled = true
                        domStorageEnabled = false
                        databaseEnabled = false
                        mixedContentMode = WebSettings.MIXED_CONTENT_NEVER_ALLOW
                        cacheMode = WebSettings.LOAD_NO_CACHE
                        setSupportZoom(false)
                        builtInZoomControls = false
                        displayZoomControls = false
                    }
                    view.webViewClient = object : WebViewClient() {
                        override fun shouldInterceptRequest(
                            view: WebView,
                            request: WebResourceRequest
                        ): WebResourceResponse {
                            val uri = request.url
                            if (uri.scheme != "https" || uri.host != GestureGuideCacheStore.HOST || uri.port != -1) {
                                return emptyNotFoundResponse()
                            }
                            val path = uri.path.orEmpty()
                            return when {
                                path == "/css/gestures.css" -> {
                                    store.loadCss()?.let { okResponse("text/css", it) }
                                        ?: emptyNotFoundResponse()
                                }
                                path == "/js/gestures.js" -> {
                                    store.loadJs()?.let { okResponse("application/javascript", it) }
                                        ?: emptyNotFoundResponse()
                                }
                                path == "/icons/logo.svg" -> {
                                    okResponse("image/svg+xml", GestureGuideCacheStore.EMPTY_SVG_BYTES)
                                }
                                guidePath.matches(path) -> {
                                    val filename = path.removePrefix("/")
                                    store.loadHtml(filename, darkRef.get())?.let { okResponse("text/html", it) }
                                        ?: emptyNotFoundResponse()
                                }
                                else -> emptyNotFoundResponse()
                            }
                        }

                        override fun shouldOverrideUrlLoading(
                            view: WebView,
                            request: WebResourceRequest
                        ): Boolean {
                            val uri = request.url
                            return !request.isForMainFrame ||
                                uri.scheme != "https" ||
                                uri.host != GestureGuideCacheStore.HOST ||
                                uri.port != -1 ||
                                !guidePath.matches(uri.path.orEmpty())
                        }

                        override fun onRenderProcessGone(
                            view: WebView,
                            detail: RenderProcessGoneDetail
                        ): Boolean {
                            renderCrashed = true
                            if (webViewRef === view) webViewRef = null
                            WebViewSafety.releaseSafeWebView(view)
                            return true
                        }
                    }
                    renderCrashed = false
                    webViewRef = view
                    lastAppliedDark = darkRef.get()
                    view.loadUrl(initialUrl)
                    view
                },
                onRelease = { view ->
                    if (view is WebView) {
                        if (webViewRef === view) webViewRef = null
                        WebViewSafety.releaseSafeWebView(view)
                    }
                },
                update = { view ->
                    if (view is WebView && !renderCrashed && lastAppliedDark != isDark) {
                        lastAppliedDark = isDark
                        val theme = if (isDark) "dark" else "light"
                        view.evaluateJavascript("document.documentElement.dataset.theme='$theme'", null)
                    }
                }
            )
        }
    }
}
