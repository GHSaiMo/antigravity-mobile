package com.antigravity.mobile.ui.screen

import android.annotation.SuppressLint
import android.app.Activity
import android.content.Intent
import android.graphics.Bitmap
import android.net.Uri
import android.os.Handler
import android.os.Looper
import android.util.Log
import android.view.KeyEvent
import android.view.ViewGroup
import android.webkit.JavascriptInterface
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.systemBarsPadding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ViewSidebar
import androidx.compose.material.icons.filled.DesktopWindows
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.WarningAmber
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.ConnectionManager
import com.antigravity.mobile.data.service.DesktopWorkbenchLoopbackProxy
import com.antigravity.mobile.data.service.GatewayProfileStore
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.data.service.UpstreamLaunchOutcome
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.WebViewSafety
import com.antigravity.mobile.ui.util.loc
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONObject

private enum class WorkbenchLoadPhase {
    INITIAL_LOADING,
    READY,
    UPSTREAM_STARTING,
    UNSUPPORTED_UPSTREAM,
    ERROR,
    WEBVIEW_UNAVAILABLE
}

private class DesktopWorkbenchJsBridge(
    private val mainHandler: Handler,
    private val onExitNative: () -> Unit,
    private val onOpenSettings: () -> Unit,
    private val onReload: () -> Unit,
    private val onLaunchDesktop: () -> Unit
) {
    @JavascriptInterface
    fun postMessage(rawJson: String?) {
        val action = try {
            JSONObject(rawJson ?: "{}").optString("action").trim()
        } catch (_: Exception) {
            ""
        }
        if (action.isEmpty()) return
        mainHandler.post {
            when (action) {
                "exit_native" -> onExitNative()
                "open_settings" -> onOpenSettings()
                "reload" -> onReload()
                "launch_desktop" -> onLaunchDesktop()
            }
        }
    }
}

internal fun buildAndroidDesktopEmbedFallbackJS(nativeLabel: String, settingsLabel: String): String {
    val safeNative = JSONObject.quote(nativeLabel)
    val safeSettings = JSONObject.quote(settingsLabel)
    return """
        (() => {
          window.__MGY_APP_EMBED__ = true;
          if (window.__MGY_APP_EMBED_MOUNTED__) return;
          window.__MGY_APP_EMBED_MOUNTED__ = true;
          const nativeLabel = $safeNative;
          const settingsLabel = $safeSettings;
          function postNative(action) {
            try {
              if (window.MgyAndroidBridge && typeof window.MgyAndroidBridge.postMessage === "function") {
                window.MgyAndroidBridge.postMessage(JSON.stringify({ action }));
              }
            } catch (_) {}
          }
          function ensureStyles() {
            if (document.getElementById("mgy-app-embed-css")) return;
            const st = document.createElement("style");
            st.id = "mgy-app-embed-css";
            st.textContent =
              "#mgy-app-embed-bar{display:flex;align-items:center;gap:6px;width:100%;margin-bottom:6px;}" +
              "#mgy-app-embed-bar button,#mgy-app-embed-pill button{appearance:none;border:1px solid var(--mgy-border,rgba(148,163,184,0.22));background:var(--mgy-surface,rgba(148,163,184,0.08));color:var(--mgy-ink,var(--foreground,inherit));border-radius:8px;font-size:12px;font-weight:500;line-height:1.2;padding:6px 8px;cursor:pointer;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;}" +
              "#mgy-app-embed-bar button{flex:1 1 0;min-width:0;}" +
              "#mgy-app-embed-pill{position:fixed;left:10px;bottom:10px;z-index:2147483000;display:none;align-items:center;gap:4px;padding:4px;border-radius:999px;background:rgba(15,23,42,0.72);backdrop-filter:blur(10px);border:1px solid rgba(148,163,184,0.28);color:#f8fafc;opacity:0.78;}" +
              "@media (prefers-color-scheme: light){#mgy-app-embed-pill{background:rgba(255,255,255,0.88);color:#0f172a;border-color:rgba(15,23,42,0.12);}}" +
              "#mgy-app-embed-pill button{border:0;background:transparent;padding:4px 8px;border-radius:999px;color:inherit;}";
            document.head.appendChild(st);
          }
          function ensurePill() {
            let pill = document.getElementById("mgy-app-embed-pill");
            if (pill) return pill;
            pill = document.createElement("div");
            pill.id = "mgy-app-embed-pill";
            const bNative = document.createElement("button");
            bNative.type = "button";
            bNative.textContent = nativeLabel;
            bNative.addEventListener("click", () => postNative("exit_native"));
            const bSettings = document.createElement("button");
            bSettings.type = "button";
            bSettings.textContent = settingsLabel;
            bSettings.addEventListener("click", () => postNative("open_settings"));
            pill.appendChild(bNative);
            pill.appendChild(bSettings);
            (document.body || document.documentElement).appendChild(pill);
            return pill;
          }
          function isSidebarVisible() {
            const bar = document.getElementById("mgy-app-embed-bar");
            if (!bar || !bar.isConnected) return false;
            const rect = bar.getBoundingClientRect();
            return rect.width >= 60 && rect.height >= 16 && rect.right > 0 && rect.left < window.innerWidth;
          }
          function syncControls() {
            ensureStyles();
            const pill = ensurePill();
            let bar = document.getElementById("mgy-app-embed-bar");
            if (!bar || !bar.isConnected) {
              const anchor = document.getElementById("mgy-desktop-footer-row") || (() => {
                const btns = document.querySelectorAll(".bg-sidebar button");
                return btns.length > 0 ? btns[btns.length - 1] : null;
              })();
              if (anchor && anchor.parentElement) {
                bar = document.createElement("div");
                bar.id = "mgy-app-embed-bar";
                const bNative = document.createElement("button");
                bNative.type = "button";
                bNative.textContent = nativeLabel;
                bNative.addEventListener("click", () => postNative("exit_native"));
                const bSettings = document.createElement("button");
                bSettings.type = "button";
                bSettings.textContent = settingsLabel;
                bSettings.addEventListener("click", () => postNative("open_settings"));
                bar.appendChild(bNative);
                bar.appendChild(bSettings);
                anchor.parentElement.insertBefore(bar, anchor);
              }
            }
            pill.style.display = isSidebarVisible() ? "none" : "flex";
          }
          let pending = false;
          const schedule = () => {
            if (pending) return;
            pending = true;
            requestAnimationFrame(() => { pending = false; syncControls(); });
          };
          syncControls();
          new MutationObserver(schedule).observe(document.documentElement, { childList: true, subtree: true, attributes: true, attributeFilter: ["class", "style", "hidden"] });
          window.addEventListener("resize", schedule, { passive: true });
        })();
    """.trimIndent()
}

@SuppressLint("SetJavaScriptEnabled")
@Composable
fun TabletDesktopWorkbenchScreen(
    apiClient: ApiClient,
    prefs: PreferencesManager,
    connectionManager: ConnectionManager?,
    targetCascadeId: String?,
    onConsumeTargetCascadeId: () -> Unit,
    onExitToNative: () -> Unit,
    onOpenSettings: () -> Unit
) {
    val context = LocalContext.current
    val lifecycleOwner = LocalLifecycleOwner.current
    val colors = AntigravityTheme.colors
    val scope = rememberCoroutineScope()
    val mainHandler = remember { Handler(Looper.getMainLooper()) }

    val appLang by L10n.currentLangFlow.collectAsState()
    val activeProfileIdFlow = remember { GatewayProfileStore.sharedOrNull()?.activeProfileIdFlow }
    val activeProfileId by (activeProfileIdFlow?.collectAsState() ?: remember { mutableStateOf<String?>(null) })

    var phase by remember { mutableStateOf(WorkbenchLoadPhase.INITIAL_LOADING) }
    var errorDetail by remember { mutableStateOf<String?>(null) }
    var canRemoteLaunch by remember { mutableStateOf(false) }
    var isLaunchingDesktop by remember { mutableStateOf(false) }
    var launchStatusText by remember { mutableStateOf<String?>(null) }
    var reloadNonce by remember { mutableIntStateOf(0) }
    var webViewRef by remember { mutableStateOf<WebView?>(null) }

    // File chooser state for <input type="file"> inside Desktop Workbench
    var pendingFileCallback by remember { mutableStateOf<ValueCallback<Array<Uri>>?>(null) }
    val filePickerLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.StartActivityForResult()
    ) { result ->
        val callback = pendingFileCallback
        pendingFileCallback = null
        if (callback == null) return@rememberLauncherForActivityResult
        val uris = parseFileChooserResult(result.resultCode, result.data)
        callback.onReceiveValue(uris)
    }

    val proxy = remember(apiClient, prefs, connectionManager) {
        DesktopWorkbenchLoopbackProxy(
            apiClient = apiClient,
            prefs = prefs,
            connectionManager = connectionManager,
            onDesktopStatusObserved = { status ->
                mainHandler.post {
                    when (status) {
                        "upstream_starting" -> {
                            phase = WorkbenchLoadPhase.UPSTREAM_STARTING
                            errorDetail = null
                        }
                        "unsupported_upstream" -> {
                            phase = WorkbenchLoadPhase.UNSUPPORTED_UPSTREAM
                            errorDetail = null
                        }
                    }
                }
            }
        )
    }

    val triggerLaunchDesktop: () -> Unit = {
        if (!isLaunchingDesktop) {
            isLaunchingDesktop = true
            launchStatusText = "正在唤醒电脑端 Antigravity...".loc
            scope.launch {
                val outcome = apiClient.launchUpstreamAndWait("desktop") { msg ->
                    mainHandler.post { launchStatusText = msg }
                }
                isLaunchingDesktop = false
                when (outcome) {
                    is UpstreamLaunchOutcome.Connected -> {
                        launchStatusText = null
                        phase = WorkbenchLoadPhase.INITIAL_LOADING
                        reloadNonce += 1
                    }
                    is UpstreamLaunchOutcome.Failed -> {
                        launchStatusText = outcome.message
                    }
                    is UpstreamLaunchOutcome.TimedOut -> {
                        launchStatusText = outcome.message
                    }
                }
            }
        }
    }

    // Probe remote launch capability whenever desktop upstream is starting or errored.
    LaunchedEffect(phase, activeProfileId, reloadNonce) {
        if (phase == WorkbenchLoadPhase.UPSTREAM_STARTING || phase == WorkbenchLoadPhase.ERROR) {
            val cap = withContext(Dispatchers.IO) { apiClient.probeUpstreamLaunchCapability() }
            canRemoteLaunch = cap.canLaunch
            if (cap.alreadyConnected && phase == WorkbenchLoadPhase.UPSTREAM_STARTING) {
                phase = WorkbenchLoadPhase.INITIAL_LOADING
                reloadNonce += 1
            }
        } else {
            canRemoteLaunch = false
        }
    }

    // Start & stop local loopback proxy with composition lifecycle.
    DisposableEffect(proxy) {
        runCatching { proxy.ensureStarted() }
            .onFailure { e ->
                Log.e("DesktopWorkbenchUI", "Failed to start loopback proxy: ${e.message}", e)
                phase = WorkbenchLoadPhase.ERROR
                errorDetail = e.message
            }
        onDispose {
            pendingFileCallback?.onReceiveValue(null)
            pendingFileCallback = null
            webViewRef?.let { wv ->
                WebViewSafety.releaseSafeWebView(wv)
            }
            webViewRef = null
            proxy.stop()
        }
    }

    // Resume loopback & wake rpc-mux on foreground resume; react to route failover.
    DisposableEffect(lifecycleOwner, proxy, connectionManager) {
        val routeListener: (String) -> Unit = { _ ->
            mainHandler.post {
                webViewRef?.evaluateJavascript(
                    "window.dispatchEvent(new CustomEvent('mgy:app-resume',{detail:{forceReset:true}}));",
                    null
                )
            }
        }
        connectionManager?.addOnRouteChangedListener(routeListener)

        val observer = LifecycleEventObserver { _, event ->
            when (event) {
                Lifecycle.Event.ON_RESUME -> {
                    webViewRef?.onResume()
                    val restarted = runCatching { proxy.ensureStarted() }.getOrDefault(false)
                    if (restarted) {
                        reloadNonce += 1
                    } else {
                        webViewRef?.evaluateJavascript(
                            "window.dispatchEvent(new CustomEvent('mgy:app-resume',{detail:{forceReset:false}}));",
                            null
                        )
                    }
                }
                Lifecycle.Event.ON_PAUSE -> {
                    webViewRef?.onPause()
                }
                else -> {}
            }
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        onDispose {
            connectionManager?.removeOnRouteChangedListener(routeListener)
            lifecycleOwner.lifecycle.removeObserver(observer)
        }
    }

    // Initial load & reload on gateway switch / language switch / manual retry.
    LaunchedEffect(activeProfileId, appLang, reloadNonce, webViewRef) {
        val wv = webViewRef ?: return@LaunchedEffect
        val bootUrl = withContext(Dispatchers.IO) {
            runCatching { proxy.ensureStarted() }
            proxy.bootstrapUrl(cascadeId = targetCascadeId, langPref = appLang)
        }
        if (bootUrl == null) {
            phase = WorkbenchLoadPhase.ERROR
            errorDetail = "本地代理启动失败".loc
            return@LaunchedEffect
        }
        if (targetCascadeId != null) {
            onConsumeTargetCascadeId()
        }
        phase = WorkbenchLoadPhase.INITIAL_LOADING
        errorDetail = null
        wv.loadUrl(bootUrl)
    }

    // Handle incoming push notification cascade deep-links while workbench is already open.
    LaunchedEffect(targetCascadeId, webViewRef, phase) {
        val cid = targetCascadeId?.trim()?.takeIf { it.isNotEmpty() } ?: return@LaunchedEffect
        val wv = webViewRef ?: return@LaunchedEffect
        if (phase != WorkbenchLoadPhase.READY) return@LaunchedEffect
        val targetUrl = proxy.cascadeUrl(cid)
        onConsumeTargetCascadeId()
        if (targetUrl != null) {
            wv.loadUrl(targetUrl)
        }
    }

    BackHandler(enabled = true) {
        val wv = webViewRef
        if (wv != null && wv.canGoBack()) {
            wv.goBack()
        } else {
            onExitToNative()
        }
    }

    val nativeLabel = "原生视图".loc
    val settingsLabel = "App 设置".loc

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(colors.background)
            .systemBarsPadding()
            .imePadding()
    ) {
        if (phase != WorkbenchLoadPhase.WEBVIEW_UNAVAILABLE) {
            AndroidView(
                modifier = Modifier.fillMaxSize(),
                factory = { ctx ->
                    val created = WebViewSafety.createSafeWebView(ctx, "TabletDesktopWorkbench")
                    if (created == null) {
                        phase = WorkbenchLoadPhase.WEBVIEW_UNAVAILABLE
                        android.view.View(ctx)
                    } else {
                        configureWorkbenchWebView(
                            webView = created,
                            proxy = proxy,
                            bridge = DesktopWorkbenchJsBridge(
                                mainHandler = mainHandler,
                                onExitNative = onExitToNative,
                                onOpenSettings = onOpenSettings,
                                onReload = { reloadNonce += 1 },
                                onLaunchDesktop = triggerLaunchDesktop
                            ),
                            nativeLabel = nativeLabel,
                            settingsLabel = settingsLabel,
                            appLangProvider = { appLang },
                            onLaunchFilePicker = { callback, intent ->
                                pendingFileCallback?.onReceiveValue(null)
                                pendingFileCallback = callback
                                runCatching {
                                    filePickerLauncher.launch(intent)
                                }.onFailure {
                                    pendingFileCallback = null
                                    callback.onReceiveValue(null)
                                }
                            },
                            onOpenExternalUrl = { uri ->
                                runCatching {
                                    val viewIntent = Intent(Intent.ACTION_VIEW, uri).apply {
                                        addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                                    }
                                    context.startActivity(viewIntent)
                                }
                            },
                            onPageReady = {
                                if (phase == WorkbenchLoadPhase.INITIAL_LOADING || phase == WorkbenchLoadPhase.ERROR) {
                                    phase = WorkbenchLoadPhase.READY
                                    errorDetail = null
                                }
                            },
                            onLoadError = { msg ->
                                if (phase != WorkbenchLoadPhase.UPSTREAM_STARTING && phase != WorkbenchLoadPhase.UNSUPPORTED_UPSTREAM) {
                                    phase = WorkbenchLoadPhase.ERROR
                                    errorDetail = msg
                                }
                            }
                        )
                        webViewRef = created
                        created
                    }
                }
            )
        }

        if (phase != WorkbenchLoadPhase.READY) {
            WorkbenchStatusOverlay(
                phase = phase,
                errorDetail = errorDetail,
                canRemoteLaunch = canRemoteLaunch,
                isLaunchingDesktop = isLaunchingDesktop,
                launchStatusText = launchStatusText,
                onLaunchDesktop = triggerLaunchDesktop,
                onRetry = {
                    launchStatusText = null
                    phase = WorkbenchLoadPhase.INITIAL_LOADING
                    errorDetail = null
                    reloadNonce += 1
                },
                onOpenSettings = onOpenSettings,
                onExitToNative = onExitToNative
            )
        }
    }
}

@SuppressLint("SetJavaScriptEnabled")
private fun configureWorkbenchWebView(
    webView: WebView,
    proxy: DesktopWorkbenchLoopbackProxy,
    bridge: DesktopWorkbenchJsBridge,
    nativeLabel: String,
    settingsLabel: String,
    appLangProvider: () -> String,
    onLaunchFilePicker: (ValueCallback<Array<Uri>>, Intent) -> Unit,
    onOpenExternalUrl: (Uri) -> Unit,
    onPageReady: () -> Unit,
    onLoadError: (String) -> Unit
) {
    webView.layoutParams = ViewGroup.LayoutParams(
        ViewGroup.LayoutParams.MATCH_PARENT,
        ViewGroup.LayoutParams.MATCH_PARENT
    )
    webView.setBackgroundColor(android.graphics.Color.TRANSPARENT)
    webView.isFocusable = true
    webView.isFocusableInTouchMode = true

    // Let physical keyboard Escape reach the workbench DOM (closing popovers/cancelling inputs)
    // instead of letting Android treat Escape as a system Back exit.
    webView.setOnKeyListener { view, keyCode, event ->
        if (keyCode == KeyEvent.KEYCODE_ESCAPE) {
            if (event.action == KeyEvent.ACTION_DOWN) {
                (view as? WebView)?.evaluateJavascript(
                    "document.dispatchEvent(new KeyboardEvent('keydown',{key:'Escape',code:'Escape',keyCode:27,which:27,bubbles:true,cancelable:true}));",
                    null
                )
            }
            true
        } else {
            false
        }
    }

    webView.settings.apply {
        javaScriptEnabled = true
        domStorageEnabled = true
        useWideViewPort = true
        loadWithOverviewMode = true
        setSupportZoom(true)
        builtInZoomControls = false
        displayZoomControls = false
        mediaPlaybackRequiresUserGesture = false
        allowFileAccess = false
        allowContentAccess = true
        @Suppress("DEPRECATION")
        allowFileAccessFromFileURLs = false
        @Suppress("DEPRECATION")
        allowUniversalAccessFromFileURLs = false
        mixedContentMode = WebSettings.MIXED_CONTENT_NEVER_ALLOW
        cacheMode = WebSettings.LOAD_DEFAULT
        // Remove the "Mobile" UA token so desktop web UI treats the tablet as a desktop viewport.
        val defaultUa = userAgentString.orEmpty()
        userAgentString = defaultUa
            .replace(" Mobile", "")
            .replace("; wv)", ")")
    }

    webView.addJavascriptInterface(bridge, "MgyAndroidBridge")

    webView.webChromeClient = object : WebChromeClient() {
        override fun onShowFileChooser(
            view: WebView?,
            filePathCallback: ValueCallback<Array<Uri>>?,
            fileChooserParams: FileChooserParams?
        ): Boolean {
            val cb = filePathCallback ?: return false
            val intent = try {
                fileChooserParams?.createIntent()?.apply {
                    if (fileChooserParams.mode == FileChooserParams.MODE_OPEN_MULTIPLE) {
                        putExtra(Intent.EXTRA_ALLOW_MULTIPLE, true)
                    }
                }
            } catch (_: Exception) {
                null
            } ?: Intent(Intent.ACTION_GET_CONTENT).apply {
                addCategory(Intent.CATEGORY_OPENABLE)
                type = "*/*"
                putExtra(Intent.EXTRA_ALLOW_MULTIPLE, true)
            }
            onLaunchFilePicker(cb, intent)
            return true
        }
    }

    webView.setDownloadListener { url, _, _, _, _ ->
        val parsed = runCatching { Uri.parse(url) }.getOrNull() ?: return@setDownloadListener
        val scheme = parsed.scheme?.lowercase().orEmpty()
        if ((scheme == "http" || scheme == "https") && !proxy.isOwnOrigin(url)) {
            onOpenExternalUrl(parsed)
        }
    }

    webView.webViewClient = object : WebViewClient() {
        override fun shouldOverrideUrlLoading(view: WebView?, request: WebResourceRequest?): Boolean {
            val uri = request?.url ?: return false
            val raw = uri.toString()
            if (proxy.isOwnOrigin(raw)) {
                // Guard against older gateways redirecting tablets back to /?view=pwa.
                val viewParam = uri.getQueryParameter("view")?.lowercase()
                if (viewParam == "pwa" || viewParam == "mobile") {
                    proxy.bootstrapUrl(langPref = appLangProvider())?.let { view?.loadUrl(it) }
                    return true
                }
                return false
            }
            val scheme = uri.scheme?.lowercase().orEmpty()
            if (scheme == "http" || scheme == "https") {
                onOpenExternalUrl(uri)
            }
            return true
        }

        override fun onPageStarted(view: WebView?, url: String?, favicon: Bitmap?) {
            super.onPageStarted(view, url, favicon)
        }

        override fun onPageFinished(view: WebView?, url: String?) {
            super.onPageFinished(view, url)
            if (url != null && proxy.isOwnOrigin(url) && !url.contains(DesktopWorkbenchLoopbackProxy.BOOTSTRAP_PATH)) {
                view?.evaluateJavascript(
                    buildAndroidDesktopEmbedFallbackJS(nativeLabel, settingsLabel),
                    null
                )
                onPageReady()
            }
        }

        override fun onReceivedError(
            view: WebView?,
            request: WebResourceRequest?,
            error: WebResourceError?
        ) {
            if (request?.isForMainFrame == true) {
                val desc = error?.description?.toString()?.takeIf { it.isNotBlank() } ?: "工作台加载失败".loc
                onLoadError(desc)
            }
        }

        override fun onReceivedHttpError(
            view: WebView?,
            request: WebResourceRequest?,
            errorResponse: WebResourceResponse?
        ) {
            if (request?.isForMainFrame == true && errorResponse != null) {
                val status = errorResponse.statusCode
                if (status >= 500 || status == 401 || status == 403 || status == 409) {
                    val hdr = errorResponse.responseHeaders?.entries
                        ?.firstOrNull { it.key.equals("X-Mgy-Desktop-Status", ignoreCase = true) }
                        ?.value
                    if (hdr == "unsupported_upstream" || status == 409) {
                        return
                    }
                    onLoadError("HTTP $status")
                }
            }
        }
    }
}

private fun parseFileChooserResult(resultCode: Int, data: Intent?): Array<Uri>? {
    if (resultCode != Activity.RESULT_OK || data == null) return null
    val clip = data.clipData
    if (clip != null && clip.itemCount > 0) {
        val list = ArrayList<Uri>(clip.itemCount)
        for (i in 0 until clip.itemCount) {
            clip.getItemAt(i)?.uri?.let { list.add(it) }
        }
        return if (list.isNotEmpty()) list.toTypedArray() else null
    }
    return data.data?.let { arrayOf(it) }
}

@Composable
private fun WorkbenchStatusOverlay(
    phase: WorkbenchLoadPhase,
    errorDetail: String?,
    canRemoteLaunch: Boolean,
    isLaunchingDesktop: Boolean,
    launchStatusText: String?,
    onLaunchDesktop: () -> Unit,
    onRetry: () -> Unit,
    onOpenSettings: () -> Unit,
    onExitToNative: () -> Unit
) {
    val colors = AntigravityTheme.colors
    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(colors.background.copy(alpha = 0.96f))
            .padding(24.dp),
        contentAlignment = Alignment.Center
    ) {
        Column(
            modifier = Modifier
                .widthIn(max = 460.dp)
                .fillMaxWidth()
                .clip(RoundedCornerShape(20.dp))
                .background(colors.surface)
                .border(0.8.dp, colors.border, RoundedCornerShape(20.dp))
                .padding(horizontal = 24.dp, vertical = 28.dp),
            horizontalAlignment = Alignment.CenterHorizontally
        ) {
            when (phase) {
                WorkbenchLoadPhase.INITIAL_LOADING -> {
                    CircularProgressIndicator(
                        modifier = Modifier.size(32.dp),
                        color = colors.accentIndigo,
                        strokeWidth = 3.dp
                    )
                    Spacer(modifier = Modifier.height(16.dp))
                    Text(
                        text = "正在加载桌面工作台...".loc,
                        color = colors.textPrimary,
                        fontSize = 17.sp,
                        fontWeight = FontWeight.SemiBold,
                        textAlign = TextAlign.Center
                    )
                    Spacer(modifier = Modifier.height(6.dp))
                    Text(
                        text = "通过 App 原生加速与加密通道连接电脑端工作台".loc,
                        color = colors.textSecondary,
                        fontSize = 13.5.sp,
                        textAlign = TextAlign.Center
                    )
                }

                WorkbenchLoadPhase.UPSTREAM_STARTING -> {
                    Icon(
                        imageVector = Icons.Default.DesktopWindows,
                        contentDescription = null,
                        tint = colors.accentIndigo,
                        modifier = Modifier.size(34.dp)
                    )
                    Spacer(modifier = Modifier.height(14.dp))
                    Text(
                        text = "电脑端 Antigravity 尚未运行".loc,
                        color = colors.textPrimary,
                        fontSize = 17.sp,
                        fontWeight = FontWeight.SemiBold,
                        textAlign = TextAlign.Center
                    )
                    Spacer(modifier = Modifier.height(6.dp))
                    Text(
                        text = launchStatusText
                            ?: "桌面工作台需要电脑端 Antigravity 运行后才能载入，可直接远程唤醒或先切回原生界面。".loc,
                        color = colors.textSecondary,
                        fontSize = 13.5.sp,
                        textAlign = TextAlign.Center
                    )
                }

                WorkbenchLoadPhase.UNSUPPORTED_UPSTREAM -> {
                    Icon(
                        imageVector = Icons.Default.WarningAmber,
                        contentDescription = null,
                        tint = Color(0xFFF59E0B),
                        modifier = Modifier.size(34.dp)
                    )
                    Spacer(modifier = Modifier.height(14.dp))
                    Text(
                        text = "当前上游不支持桌面工作台".loc,
                        color = colors.textPrimary,
                        fontSize = 17.sp,
                        fontWeight = FontWeight.SemiBold,
                        textAlign = TextAlign.Center
                    )
                    Spacer(modifier = Modifier.height(6.dp))
                    Text(
                        text = "当前仅连接了 CLI 上游或不含工作台页面的版本，请切回原生视图以查看所有对话。".loc,
                        color = colors.textSecondary,
                        fontSize = 13.5.sp,
                        textAlign = TextAlign.Center
                    )
                }

                WorkbenchLoadPhase.WEBVIEW_UNAVAILABLE -> {
                    Icon(
                        imageVector = Icons.Default.WarningAmber,
                        contentDescription = null,
                        tint = Color(0xFFF59E0B),
                        modifier = Modifier.size(34.dp)
                    )
                    Spacer(modifier = Modifier.height(14.dp))
                    Text(
                        text = "系统 WebView 不可用".loc,
                        color = colors.textPrimary,
                        fontSize = 17.sp,
                        fontWeight = FontWeight.SemiBold,
                        textAlign = TextAlign.Center
                    )
                    Spacer(modifier = Modifier.height(6.dp))
                    Text(
                        text = "当前设备的 Android System WebView 正在更新或被禁用，请先切回原生视图使用。".loc,
                        color = colors.textSecondary,
                        fontSize = 13.5.sp,
                        textAlign = TextAlign.Center
                    )
                }

                WorkbenchLoadPhase.ERROR, WorkbenchLoadPhase.READY -> {
                    Icon(
                        imageVector = Icons.Default.WarningAmber,
                        contentDescription = null,
                        tint = Color(0xFFF59E0B),
                        modifier = Modifier.size(34.dp)
                    )
                    Spacer(modifier = Modifier.height(14.dp))
                    Text(
                        text = "桌面工作台连接中断".loc,
                        color = colors.textPrimary,
                        fontSize = 17.sp,
                        fontWeight = FontWeight.SemiBold,
                        textAlign = TextAlign.Center
                    )
                    Spacer(modifier = Modifier.height(6.dp))
                    Text(
                        text = launchStatusText ?: errorDetail ?: "无法连接电脑端工作台，请检查网络或尝试重试。".loc,
                        color = colors.textSecondary,
                        fontSize = 13.5.sp,
                        textAlign = TextAlign.Center
                    )
                }
            }

            Spacer(modifier = Modifier.height(20.dp))

            if ((phase == WorkbenchLoadPhase.UPSTREAM_STARTING || phase == WorkbenchLoadPhase.ERROR) && canRemoteLaunch) {
                Button(
                    onClick = onLaunchDesktop,
                    enabled = !isLaunchingDesktop,
                    colors = ButtonDefaults.buttonColors(
                        containerColor = colors.accentIndigo,
                        contentColor = Color.White
                    ),
                    shape = RoundedCornerShape(12.dp),
                    modifier = Modifier.fillMaxWidth()
                ) {
                    if (isLaunchingDesktop) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(16.dp),
                            color = Color.White,
                            strokeWidth = 2.dp
                        )
                    } else {
                        Icon(
                            imageVector = Icons.Default.PlayArrow,
                            contentDescription = null,
                            modifier = Modifier.size(18.dp)
                        )
                    }
                    Spacer(modifier = Modifier.size(6.dp))
                    Text(
                        text = (if (isLaunchingDesktop) "正在启动电脑端 Antigravity..." else "启动电脑端 Antigravity").loc,
                        fontSize = 14.sp,
                        fontWeight = FontWeight.SemiBold
                    )
                }
                Spacer(modifier = Modifier.height(10.dp))
            }

            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                if (phase != WorkbenchLoadPhase.INITIAL_LOADING && phase != WorkbenchLoadPhase.WEBVIEW_UNAVAILABLE) {
                    OutlinedButton(
                        onClick = onRetry,
                        shape = RoundedCornerShape(12.dp),
                        modifier = Modifier.weight(1f)
                    ) {
                        Icon(
                            imageVector = Icons.Default.Refresh,
                            contentDescription = null,
                            modifier = Modifier.size(16.dp)
                        )
                        Spacer(modifier = Modifier.size(6.dp))
                        Text(text = "重试".loc, fontSize = 13.5.sp)
                    }
                }
                Button(
                    onClick = onExitToNative,
                    colors = ButtonDefaults.buttonColors(
                        containerColor = if (canRemoteLaunch) colors.surfaceVariant else colors.accentIndigo,
                        contentColor = if (canRemoteLaunch) colors.textPrimary else Color.White
                    ),
                    shape = RoundedCornerShape(12.dp),
                    modifier = Modifier.weight(1f)
                ) {
                    Icon(
                        imageVector = Icons.AutoMirrored.Filled.ViewSidebar,
                        contentDescription = null,
                        modifier = Modifier.size(16.dp)
                    )
                    Spacer(modifier = Modifier.size(6.dp))
                    Text(
                        text = "切回原生界面".loc,
                        fontSize = 13.5.sp,
                        fontWeight = FontWeight.SemiBold
                    )
                }
            }

            Spacer(modifier = Modifier.height(8.dp))
            TextButton(onClick = onOpenSettings) {
                Icon(
                    imageVector = Icons.Default.Settings,
                    contentDescription = null,
                    tint = colors.textSecondary,
                    modifier = Modifier.size(15.dp)
                )
                Spacer(modifier = Modifier.size(5.dp))
                Text(
                    text = "App 设置".loc,
                    color = colors.textSecondary,
                    fontSize = 13.sp
                )
            }
        }
    }
}
