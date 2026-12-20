package com.antigravity.mobile.ui.components

import android.annotation.SuppressLint
import android.app.Activity
import android.content.Intent
import android.graphics.Bitmap
import android.net.Uri
import android.view.ViewGroup
import android.webkit.CookieManager
import android.webkit.RenderProcessGoneDetail
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.ArrowForward
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material.icons.filled.OpenInBrowser
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.WifiOff
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.antigravity.mobile.data.model.GatewayMessageItem
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.ConnectionManager
import com.antigravity.mobile.data.service.DesktopWorkbenchLoopbackProxy
import com.antigravity.mobile.data.service.DiagnosticLogStore
import com.antigravity.mobile.data.service.E2eeCrypto
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.InAppBrowserUtils
import com.antigravity.mobile.ui.util.WebViewSafety
import com.antigravity.mobile.ui.util.loc
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.ByteArrayInputStream
import java.net.URI
import java.util.Locale

data class SidecarPanelLaunch(
    val scopeSegment: String,
    val title: String,
    val relativeTargetPath: String,
    val rawSidecarUrl: String
)

data class OverviewSidecarLinkItem(
    val id: String,
    val sidecarId: String,
    val label: String,
    val url: String,
    val displayPath: String
)

object SidecarUrlHelper {
    val RESERVED_BUILTIN_IDS = setOf(
        "swarm", "swarm_board", "dashboard", "automations", "sidecars", "schedule", "schedules"
    )

    private val FENCE_REGEX = Regex("```[\\s\\S]*?```")
    private val INLINE_CODE_REGEX = Regex("`[^`\\n]+`")
    private val MD_LINK_REGEX = Regex("\\[([^\\]\\n]{1,80})\\]\\((sidecar://[^\\s)\\\"'<>]+)\\)")

    /**
     * Parses and validates a `sidecar://` URI into a scoped `/gateway/sidecar-ui/<scopeSegment>...`
     * launch spec, delegating traversal and query-parameter sanitization to [buildSafeSidecarGatewayUrl].
     */
    fun buildLaunch(
        rawSidecarUrl: String,
        title: String? = null,
        cascadeId: String? = null,
        isDraft: Boolean = false,
        isDarkTheme: Boolean = true
    ): SidecarPanelLaunch? {
        val cleanRaw = rawSidecarUrl.trim()
        if (!cleanRaw.startsWith("sidecar://", ignoreCase = true)) return null
        val cleanCascade = cascadeId?.trim()
            ?.takeIf { !isDraft && it.isNotEmpty() && !it.startsWith("local_draft_") && !it.startsWith("draft_") }
        val safeAbsolute = buildSafeSidecarGatewayUrl(
            baseUrl = "https://sidecar.invalid",
            rawSidecarUrl = cleanRaw,
            ticket = null,
            mgyCascade = cleanCascade,
            mgyTheme = if (isDarkTheme) "dark" else "light"
        ) ?: return null

        val parsed = runCatching { URI(safeAbsolute) }.getOrNull() ?: return null
        val rawPath = parsed.rawPath?.takeIf { it.startsWith("/gateway/sidecar-ui/") } ?: return null
        val afterPrefix = rawPath.removePrefix("/gateway/sidecar-ui/")
        val scopeSegment = afterPrefix.substringBefore('/').trim()
        if (scopeSegment.isEmpty()) return null

        val normalizedPath = if (afterPrefix == scopeSegment) "$rawPath/" else rawPath
        val queryPart = parsed.rawQuery?.takeIf { it.isNotEmpty() }?.let { "?$it" }.orEmpty()
        val fragmentPart = parsed.rawFragment?.takeIf { it.isNotEmpty() }?.let { "#$it" }.orEmpty()
        val relativeTarget = "$normalizedPath$queryPart$fragmentPart"

        if (!DesktopWorkbenchLoopbackProxy.isPathAllowedByScope(relativeTarget, "/gateway/sidecar-ui/$scopeSegment")) {
            return null
        }

        val displayFallback = afterPrefix.trim('/').ifBlank { scopeSegment }
        val resolvedTitle = title?.trim()?.takeIf { it.isNotEmpty() } ?: displayFallback
        return SidecarPanelLaunch(
            scopeSegment = scopeSegment,
            title = resolvedTitle,
            relativeTargetPath = relativeTarget,
            rawSidecarUrl = cleanRaw
        )
    }

    fun buildLaunchForSidecarId(
        sidecarId: String,
        title: String? = null,
        cascadeId: String? = null,
        isDraft: Boolean = false,
        isDarkTheme: Boolean = true
    ): SidecarPanelLaunch? {
        val cleanId = sidecarId.trim().trim('/')
        if (cleanId.isEmpty()) return null
        return buildLaunch(
            rawSidecarUrl = "sidecar://$cleanId/",
            title = title,
            cascadeId = cascadeId,
            isDraft = isDraft,
            isDarkTheme = isDarkTheme
        )
    }

    /**
     * Scans in-memory Agent messages in reverse chronological order for valid non-builtin `sidecar://` links.
     * Skips fenced code blocks and inline code spans, deduplicates by `scopeSegment` (latest wins), and caps at [maxCount].
     */
    fun extractOverviewSidecarLinks(
        messages: List<GatewayMessageItem>,
        maxCount: Int = 5
    ): List<OverviewSidecarLinkItem> {
        if (messages.isEmpty() || maxCount <= 0) return emptyList()
        val seenIds = HashSet<String>()
        val results = mutableListOf<OverviewSidecarLinkItem>()
        for (i in messages.lastIndex downTo 0) {
            val msg = messages[i]
            if (!msg.isAgent) continue
            val rawText = msg.text.ifBlank { msg.content }
            if (rawText.isBlank() || !rawText.contains("sidecar://", ignoreCase = true)) continue
            val cleaned = INLINE_CODE_REGEX.replace(FENCE_REGEX.replace(rawText, ""), "")
            val matches = MD_LINK_REGEX.findAll(cleaned).toList()
            for (m in matches.asReversed()) {
                val rawLabel = m.groupValues[1].trim()
                val rawUrl = m.groupValues[2].trim()
                val launch = buildLaunch(rawSidecarUrl = rawUrl, title = rawLabel) ?: continue
                val lowerScope = launch.scopeSegment.lowercase(Locale.US)
                if (lowerScope in RESERVED_BUILTIN_IDS || !seenIds.add(lowerScope)) continue
                val displayPath = displayPathSummary(rawUrl, launch.scopeSegment)
                results.add(
                    OverviewSidecarLinkItem(
                        id = lowerScope,
                        sidecarId = launch.scopeSegment,
                        label = rawLabel.ifBlank { launch.scopeSegment },
                        url = rawUrl,
                        displayPath = displayPath
                    )
                )
                if (results.size >= maxCount) return results
            }
        }
        return results
    }

    private fun displayPathSummary(rawUrl: String, fallback: String): String {
        val stripped = rawUrl.substring("sidecar://".length)
        val noFrag = stripped.substringBefore('#')
        val noQuery = noFrag.substringBefore('?').trim('/')
        return noQuery.ifBlank { fallback }
    }
}

private fun isSidecarSubresourceAllowed(scheme: String?): Boolean {
    return when (scheme?.lowercase(Locale.US)) {
        "http", "https", "about", "blob", "data" -> true
        else -> false
    }
}

@SuppressLint("SetJavaScriptEnabled")
@Composable
fun SidecarBrowserDialog(
    launch: SidecarPanelLaunch,
    apiClient: ApiClient,
    onDismiss: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val prefs = remember { PreferencesManager.shared(context.applicationContext) }

    val isRelayMode = remember(apiClient.currentBaseUrl) {
        val host = ConnectionManager.extractHost(apiClient.currentBaseUrl.orEmpty())
        host.isNotEmpty() && E2eeCrypto.isRelayHost(host)
    }

    val proxy = remember(launch.scopeSegment) {
        DesktopWorkbenchLoopbackProxy(
            apiClient = apiClient,
            prefs = prefs,
            allowedPathPrefix = "/gateway/sidecar-ui/${launch.scopeSegment}",
            injectDesktopCookies = false
        )
    }

    var pageTitle by remember(launch) { mutableStateOf(launch.title) }
    var canGoBack by remember { mutableStateOf(false) }
    var canGoForward by remember { mutableStateOf(false) }
    var isLoading by remember { mutableStateOf(true) }
    var progress by remember { mutableStateOf(0.1f) }
    var errorMessage by remember { mutableStateOf<String?>(null) }
    var lastRelativeTarget by remember(launch) { mutableStateOf(launch.relativeTargetPath) }
    var bootstrapUrlToLoad by remember(launch) { mutableStateOf<String?>(null) }
    var webViewRef by remember { mutableStateOf<WebView?>(null) }
    var pendingFileCallback by remember { mutableStateOf<ValueCallback<Array<Uri>>?>(null) }

    val filePickerLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.StartActivityForResult()
    ) { result ->
        val cb = pendingFileCallback
        pendingFileCallback = null
        if (cb == null) return@rememberLauncherForActivityResult
        if (result.resultCode != Activity.RESULT_OK || result.data == null) {
            cb.onReceiveValue(null)
            return@rememberLauncherForActivityResult
        }
        val data = result.data
        val clip = data?.clipData
        val uris = when {
            clip != null && clip.itemCount > 0 -> Array(clip.itemCount) { i -> clip.getItemAt(i).uri }
            data?.data != null -> arrayOf(data.data!!)
            else -> null
        }
        cb.onReceiveValue(uris)
    }

    fun startProxyAndLoad(targetPath: String) {
        errorMessage = null
        isLoading = true
        scope.launch {
            val bootUrl = withContext(Dispatchers.IO) {
                runCatching {
                    proxy.ensureStarted()
                    proxy.bootstrapUrl(targetPath = targetPath)
                }.getOrNull()
            }
            if (bootUrl == null) {
                errorMessage = "无法启动本地通道".loc
                isLoading = false
            } else {
                bootstrapUrlToLoad = bootUrl
                webViewRef?.loadUrl(bootUrl)
            }
        }
    }

    LaunchedEffect(launch) {
        startProxyAndLoad(launch.relativeTargetPath)
    }

    DisposableEffect(proxy) {
        onDispose {
            pendingFileCallback?.onReceiveValue(null)
            pendingFileCallback = null
            runCatching {
                webViewRef?.stopLoading()
                webViewRef?.destroy()
            }
            webViewRef = null
            proxy.stop()
        }
    }

    Dialog(
        onDismissRequest = onDismiss,
        properties = DialogProperties(
            usePlatformDefaultWidth = false,
            dismissOnBackPress = true,
            dismissOnClickOutside = false
        )
    ) {
        Surface(
            modifier = Modifier.fillMaxSize(),
            color = colors.background
        ) {
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .windowInsetsPadding(WindowInsets.statusBars)
                    .windowInsetsPadding(WindowInsets.navigationBars)
            ) {
                // Top toolbar
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .background(colors.surface)
                        .padding(horizontal = 6.dp, vertical = 6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(2.dp)
                ) {
                    IconButton(
                        onClick = { webViewRef?.goBack() },
                        enabled = canGoBack,
                        modifier = Modifier.size(36.dp)
                    ) {
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.ArrowBack,
                            contentDescription = "后退".loc,
                            tint = if (canGoBack) colors.textPrimary else colors.textMuted.copy(alpha = 0.45f),
                            modifier = Modifier.size(19.dp)
                        )
                    }
                    IconButton(
                        onClick = { webViewRef?.goForward() },
                        enabled = canGoForward,
                        modifier = Modifier.size(36.dp)
                    ) {
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.ArrowForward,
                            contentDescription = "前进".loc,
                            tint = if (canGoForward) colors.textPrimary else colors.textMuted.copy(alpha = 0.45f),
                            modifier = Modifier.size(19.dp)
                        )
                    }

                    Column(
                        modifier = Modifier
                            .weight(1f)
                            .padding(horizontal = 6.dp),
                        horizontalAlignment = Alignment.CenterHorizontally
                    ) {
                        Text(
                            text = pageTitle,
                            color = colors.textPrimary,
                            fontSize = 14.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.dp)
                        ) {
                            if (isRelayMode) {
                                Icon(
                                    imageVector = Icons.Default.Lock,
                                    contentDescription = null,
                                    tint = colors.accentIndigo,
                                    modifier = Modifier.size(10.dp)
                                )
                            }
                            Text(
                                text = launch.scopeSegment,
                                color = colors.textSecondary,
                                fontSize = 10.5.sp,
                                fontFamily = FontFamily.Monospace,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    }

                    IconButton(
                        onClick = {
                            val wv = webViewRef
                            if (wv != null && proxy.isOwnOrigin(wv.url)) {
                                errorMessage = null
                                wv.reload()
                            } else {
                                startProxyAndLoad(lastRelativeTarget)
                            }
                        },
                        modifier = Modifier.size(36.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Default.Refresh,
                            contentDescription = "刷新".loc,
                            tint = colors.textPrimary,
                            modifier = Modifier.size(19.dp)
                        )
                    }

                    if (!isRelayMode) {
                        IconButton(
                            onClick = {
                                val base = apiClient.currentBaseUrl?.trimEnd('/').orEmpty()
                                if (base.isEmpty()) return@IconButton
                                scope.launch {
                                    val ticket = apiClient.getWsTicket().getOrNull()
                                    val full = buildSafeSidecarGatewayUrl(
                                        baseUrl = base,
                                        rawSidecarUrl = launch.rawSidecarUrl,
                                        ticket = ticket,
                                        mgyTheme = if (colors.isDark) "dark" else "light"
                                    )
                                    if (full != null) {
                                        InAppBrowserUtils.openUrl(context, full)
                                    }
                                }
                            },
                            modifier = Modifier.size(36.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Default.OpenInBrowser,
                                contentDescription = "在浏览器中打开".loc,
                                tint = colors.textPrimary,
                                modifier = Modifier.size(19.dp)
                            )
                        }
                    }

                    IconButton(
                        onClick = onDismiss,
                        modifier = Modifier.size(36.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Default.Close,
                            contentDescription = "关闭".loc,
                            tint = colors.textPrimary,
                            modifier = Modifier.size(20.dp)
                        )
                    }
                }

                if (isLoading && progress < 0.99f) {
                    LinearProgressIndicator(
                        progress = { progress.coerceIn(0.08f, 1f) },
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(2.dp),
                        color = colors.accentIndigo,
                        trackColor = Color.Transparent
                    )
                } else {
                    HorizontalDivider(thickness = 0.5.dp, color = colors.border)
                }

                Box(modifier = Modifier.weight(1f).fillMaxWidth()) {
                    AndroidView(
                        modifier = Modifier.fillMaxSize(),
                        factory = { ctx ->
                            val wv = WebViewSafety.createSafeWebView(ctx, "SidecarBrowser") ?: WebView(ctx)
                            wv.layoutParams = ViewGroup.LayoutParams(
                                ViewGroup.LayoutParams.MATCH_PARENT,
                                ViewGroup.LayoutParams.MATCH_PARENT
                            )
                            wv.setBackgroundColor(android.graphics.Color.TRANSPARENT)
                            runCatching {
                                CookieManager.getInstance().setAcceptCookie(true)
                                CookieManager.getInstance().setAcceptThirdPartyCookies(wv, false)
                            }
                            wv.settings.apply {
                                javaScriptEnabled = true
                                domStorageEnabled = true
                                useWideViewPort = true
                                loadWithOverviewMode = true
                                setSupportZoom(true)
                                builtInZoomControls = false
                                displayZoomControls = false
                                mediaPlaybackRequiresUserGesture = false
                                allowFileAccess = false
                                allowContentAccess = false
                                @Suppress("DEPRECATION")
                                allowFileAccessFromFileURLs = false
                                @Suppress("DEPRECATION")
                                allowUniversalAccessFromFileURLs = false
                                mixedContentMode = WebSettings.MIXED_CONTENT_NEVER_ALLOW
                                cacheMode = WebSettings.LOAD_DEFAULT
                            }

                            wv.webChromeClient = object : WebChromeClient() {
                                override fun onProgressChanged(view: WebView?, newProgress: Int) {
                                    progress = newProgress / 100f
                                    if (newProgress >= 100) isLoading = false
                                }

                                override fun onReceivedTitle(view: WebView?, title: String?) {
                                    val clean = title?.trim().orEmpty()
                                    if (clean.isNotEmpty() && !clean.startsWith("127.0.0.1")) {
                                        pageTitle = clean
                                    }
                                }

                                override fun onShowFileChooser(
                                    webView: WebView?,
                                    filePathCallback: ValueCallback<Array<Uri>>?,
                                    fileChooserParams: FileChooserParams?
                                ): Boolean {
                                    val cb = filePathCallback ?: return false
                                    pendingFileCallback?.onReceiveValue(null)
                                    pendingFileCallback = cb
                                    val intent = runCatching {
                                        fileChooserParams?.createIntent()
                                    }.getOrNull() ?: Intent(Intent.ACTION_GET_CONTENT).apply {
                                        addCategory(Intent.CATEGORY_OPENABLE)
                                        type = "*/*"
                                    }
                                    runCatching { filePickerLauncher.launch(intent) }
                                        .onFailure {
                                            pendingFileCallback = null
                                            cb.onReceiveValue(null)
                                        }
                                    return true
                                }
                            }

                            wv.webViewClient = object : WebViewClient() {
                                override fun shouldOverrideUrlLoading(
                                    view: WebView?,
                                    request: WebResourceRequest?
                                ): Boolean {
                                    val uri = request?.url ?: return true
                                    val raw = uri.toString()
                                    if (proxy.isOwnOrigin(raw)) return false
                                    if (request.isForMainFrame && InAppBrowserUtils.isSafeBrowserUrl(raw)) {
                                        InAppBrowserUtils.openUrl(ctx, raw)
                                    }
                                    return true
                                }

                                override fun shouldInterceptRequest(
                                    view: WebView?,
                                    request: WebResourceRequest?
                                ): WebResourceResponse? {
                                    val scheme = request?.url?.scheme?.lowercase(Locale.US)
                                    if (!isSidecarSubresourceAllowed(scheme)) {
                                        return WebResourceResponse(
                                            "text/plain",
                                            "UTF-8",
                                            403,
                                            "Forbidden",
                                            emptyMap(),
                                            ByteArrayInputStream(ByteArray(0))
                                        )
                                    }
                                    return super.shouldInterceptRequest(view, request)
                                }

                                override fun onPageStarted(view: WebView?, url: String?, favicon: Bitmap?) {
                                    super.onPageStarted(view, url, favicon)
                                    isLoading = true
                                    errorMessage = null
                                    canGoBack = view?.canGoBack() == true
                                    canGoForward = view?.canGoForward() == true
                                }

                                override fun onPageFinished(view: WebView?, url: String?) {
                                    super.onPageFinished(view, url)
                                    isLoading = false
                                    canGoBack = view?.canGoBack() == true
                                    canGoForward = view?.canGoForward() == true
                                    if (url != null && proxy.isOwnOrigin(url) && !url.contains(DesktopWorkbenchLoopbackProxy.BOOTSTRAP_PATH)) {
                                        runCatching {
                                            val u = URI(url)
                                            val p = u.rawPath?.takeIf { it.isNotEmpty() } ?: "/"
                                            val q = u.rawQuery?.let { "?$it" }.orEmpty()
                                            val f = u.rawFragment?.let { "#$it" }.orEmpty()
                                            val rel = "$p$q$f"
                                            if (DesktopWorkbenchLoopbackProxy.isPathAllowedByScope(rel, "/gateway/sidecar-ui/${launch.scopeSegment}")) {
                                                lastRelativeTarget = rel
                                            }
                                        }
                                    }
                                }

                                override fun onReceivedError(
                                    view: WebView?,
                                    request: WebResourceRequest?,
                                    error: WebResourceError?
                                ) {
                                    if (request?.isForMainFrame == true) {
                                        isLoading = false
                                        errorMessage = error?.description?.toString()?.takeIf { it.isNotBlank() }
                                            ?: "插件面板加载失败".loc
                                    }
                                }

                                override fun onRenderProcessGone(
                                    view: WebView?,
                                    detail: RenderProcessGoneDetail?
                                ): Boolean {
                                    DiagnosticLogStore.recordError(
                                        "SidecarBrowser",
                                        "Sidecar WebView render process gone (didCrash=${detail?.didCrash()})",
                                        null
                                    )
                                    startProxyAndLoad(lastRelativeTarget)
                                    return true
                                }
                            }

                            webViewRef = wv
                            bootstrapUrlToLoad?.let { wv.loadUrl(it) }
                            wv
                        }
                    )

                    errorMessage?.let { err ->
                        Column(
                            modifier = Modifier
                                .fillMaxSize()
                                .background(colors.background.copy(alpha = 0.94f))
                                .padding(24.dp),
                            horizontalAlignment = Alignment.CenterHorizontally,
                            verticalArrangement = Arrangement.Center
                        ) {
                            Icon(
                                imageVector = Icons.Default.WifiOff,
                                contentDescription = null,
                                tint = colors.textSecondary,
                                modifier = Modifier.size(34.dp)
                            )
                            Spacer(modifier = Modifier.height(10.dp))
                            Text(
                                text = "插件面板加载失败".loc,
                                color = colors.textPrimary,
                                fontSize = 15.sp,
                                fontWeight = FontWeight.SemiBold
                            )
                            Spacer(modifier = Modifier.height(6.dp))
                            Text(
                                text = err,
                                color = colors.textSecondary,
                                fontSize = 12.5.sp,
                                textAlign = TextAlign.Center
                            )
                            Spacer(modifier = Modifier.height(14.dp))
                            Button(
                                onClick = { startProxyAndLoad(lastRelativeTarget) },
                                shape = RoundedCornerShape(10.dp)
                            ) {
                                Text("重试".loc, fontSize = 13.5.sp, fontWeight = FontWeight.SemiBold)
                            }
                        }
                    }
                }
            }
        }
    }
}
