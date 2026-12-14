package com.antigravity.mobile.ui.components

import android.content.ContentValues
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.os.Build
import android.os.SystemClock
import android.provider.MediaStore
import android.util.Base64
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.ArrowForward
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asAndroidBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.antigravity.mobile.data.model.*
import com.antigravity.mobile.data.service.*
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

// region 1. BrowserViewerDialog (Remote Live Browser Frame Stream & Touch Takeover)

@Composable
fun BrowserViewerDialog(
    initialUrl: String? = null,
    initialTabId: String? = null,
    onDismiss: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val api = ApiClient.defaultInstance

    var tabs by remember { mutableStateOf<List<BrowserViewerTab>>(emptyList()) }
    var activeTab by remember { mutableStateOf<BrowserViewerTab?>(null) }
    var sessionId by remember { mutableStateOf<String?>(null) }
    var controlToken by remember { mutableStateOf<String?>(null) }
    var frameBitmap by remember { mutableStateOf<ImageBitmap?>(null) }
    var frameWidthPx by remember { mutableIntStateOf(1280) }
    var frameHeightPx by remember { mutableIntStateOf(800) }
    var imageViewSize by remember { mutableStateOf(IntSize.Zero) }
    var urlInput by remember { mutableStateOf(initialUrl.orEmpty()) }
    var textInput by remember { mutableStateOf("") }
    var isLoading by remember { mutableStateOf(true) }
    var statusNotice by remember { mutableStateOf<String?>(null) }
    var errorMessage by remember { mutableStateOf<String?>(null) }
    var showTabMenu by remember { mutableStateOf(false) }

    suspend fun pullSingleFrame(sid: String, tid: String) {
        api?.fetchBrowserFrame(sid, tid)?.onSuccess { resp ->
            resp.tab?.let { t ->
                activeTab = t
                if (!t.url.isNullOrBlank() && urlInput.isBlank()) urlInput = t.url
            }
            if ((resp.widthPx ?: 0) > 0) frameWidthPx = resp.widthPx!!
            if ((resp.heightPx ?: 0) > 0) frameHeightPx = resp.heightPx!!
            val b64 = resp.imageData.orEmpty()
            if (b64.isNotBlank()) {
                val bmp = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.Default) {
                    runCatching {
                        val pure = if (b64.contains(",")) b64.substringAfter(",") else b64
                        val bytes = Base64.decode(pure, Base64.DEFAULT)
                        com.antigravity.mobile.ui.util.ImageDecodeSafety.safeDecodeBitmapBytes(
                            bytes = bytes,
                            maxDimension = com.antigravity.mobile.ui.util.ImageDecodeSafety.DEFAULT_PREVIEW_MAX_DIM
                        )?.asImageBitmap()
                    }.getOrNull()
                }
                if (bmp != null) {
                    frameBitmap = bmp
                    if (resp.widthPx == null || resp.widthPx <= 0) frameWidthPx = bmp.width
                    if (resp.heightPx == null || resp.heightPx <= 0) frameHeightPx = bmp.height
                }
            }
            errorMessage = resp.error
        }
    }

    suspend fun ensureControlToken(): String? {
        controlToken?.let { return it }
        val sid = sessionId ?: return null
        val tid = activeTab?.tabId ?: return null
        val res = api?.takeoverBrowserTab(sid, tid, leaseSeconds = 90)?.getOrNull()
        val tok = res?.controlToken?.takeIf { it.isNotBlank() }
        if (tok != null) {
            controlToken = tok
            statusNotice = "已接管宿主浏览器控制权".loc
        } else {
            errorMessage = res?.error ?: "接管浏览器失败".loc
        }
        return tok
    }

    suspend fun sendAction(
        action: String,
        url: String? = null,
        inputKind: String? = null,
        xPx: Int? = null,
        yPx: Int? = null,
        deltaX: Double? = null,
        deltaY: Double? = null,
        key: String? = null,
        text: String? = null
    ) {
        val sid = sessionId ?: return
        val tid = activeTab?.tabId ?: return
        val tok = ensureControlToken() ?: return
        api?.controlBrowserTab(
            sessionId = sid,
            tabId = tid,
            controlToken = tok,
            action = action,
            url = url,
            inputKind = inputKind,
            xPx = xPx,
            yPx = yPx,
            deltaX = deltaX,
            deltaY = deltaY,
            key = key,
            text = text
        )?.onFailure { err ->
            errorMessage = err.message
        }
        delay(120)
        pullSingleFrame(sid, tid)
    }

    suspend fun openTab(targetTabId: String?, navigateToUrl: String? = null) {
        if (api == null) {
            errorMessage = "未配置网关地址".loc
            isLoading = false
            return
        }
        isLoading = true
        errorMessage = null
        val prevSid = sessionId
        val prevTid = activeTab?.tabId
        if (!prevSid.isNullOrBlank() && !prevTid.isNullOrBlank()) {
            controlToken?.let { api.releaseBrowserControl(prevSid, prevTid, it) }
            api.closeBrowserView(prevSid, prevTid)
        }
        controlToken = null
        sessionId = null

        val tabsRes = api.fetchBrowserTabs().getOrNull()
        if (tabsRes != null) {
            tabs = tabsRes.tabs
        }
        val chosenId = targetTabId?.takeIf { it.isNotBlank() }
            ?: tabs.firstOrNull { it.active == true }?.tabId
            ?: tabs.firstOrNull()?.tabId
        val openRes = api.openBrowserView(tabId = chosenId, leaseSeconds = 60).getOrElse { err ->
            errorMessage = err.message ?: "无法打开远程浏览器视图".loc
            isLoading = false
            return
        }
        if (!openRes.ok || openRes.sessionId.isNullOrBlank()) {
            errorMessage = openRes.error ?: "宿主浏览器未启动或无可用标签页".loc
            isLoading = false
            return
        }
        sessionId = openRes.sessionId
        val tab = openRes.tab ?: tabs.firstOrNull { it.tabId == chosenId }
        activeTab = tab
        urlInput = navigateToUrl?.takeIf { it.isNotBlank() } ?: tab?.url.orEmpty()
        isLoading = false

        if (!navigateToUrl.isNullOrBlank() && tab?.tabId != null) {
            sendAction(action = "BROWSER_VIEWER_CONTROL_ACTION_NAVIGATE", url = navigateToUrl)
        } else if (tab?.tabId != null) {
            pullSingleFrame(openRes.sessionId, tab.tabId)
        }
    }

    LaunchedEffect(Unit) {
        openTab(initialTabId, initialUrl)
    }

    // Periodic frame polling (~1.25fps) + lease renewal
    LaunchedEffect(sessionId, activeTab?.tabId) {
        val sid = sessionId ?: return@LaunchedEffect
        val tid = activeTab?.tabId ?: return@LaunchedEffect
        var tick = 0
        while (isActive) {
            delay(800)
            pullSingleFrame(sid, tid)
            tick++
            if (tick % 18 == 0) {
                api?.renewBrowserView(sid, tid, leaseSeconds = 60)
            }
        }
    }

    DisposableEffect(Unit) {
        onDispose {
            val sid = sessionId
            val tid = activeTab?.tabId
            val tok = controlToken
            if (!sid.isNullOrBlank() && !tid.isNullOrBlank()) {
                com.antigravity.mobile.MultigravityApplication.appScope.launch {
                    kotlinx.coroutines.withTimeoutOrNull(5_000L) {
                        if (!tok.isNullOrBlank()) {
                            runCatching { api?.releaseBrowserControl(sid, tid, tok) }
                        }
                        runCatching { api?.closeBrowserView(sid, tid) }
                    }
                }
            }
        }
    }

    Dialog(
        onDismissRequest = onDismiss,
        properties = DialogProperties(usePlatformDefaultWidth = false)
    ) {
        Surface(
            modifier = Modifier.fillMaxSize(),
            color = colors.background
        ) {
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .statusBarsPadding()
                    .navigationBarsPadding()
                    .imePadding()
            ) {
                // Top toolbar
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .background(colors.surface)
                        .padding(horizontal = 10.dp, vertical = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    IconButton(onClick = onDismiss, modifier = Modifier.size(34.dp)) {
                        Icon(Icons.Default.Close, contentDescription = "关闭".loc, tint = colors.textPrimary)
                    }
                    IconButton(
                        onClick = { scope.launch { sendAction("BROWSER_VIEWER_CONTROL_ACTION_BACK") } },
                        modifier = Modifier.size(32.dp)
                    ) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = null, tint = colors.textSecondary, modifier = Modifier.size(18.dp))
                    }
                    IconButton(
                        onClick = { scope.launch { sendAction("BROWSER_VIEWER_CONTROL_ACTION_FORWARD") } },
                        modifier = Modifier.size(32.dp)
                    ) {
                        Icon(Icons.AutoMirrored.Filled.ArrowForward, contentDescription = null, tint = colors.textSecondary, modifier = Modifier.size(18.dp))
                    }
                    IconButton(
                        onClick = { scope.launch { sendAction("BROWSER_VIEWER_CONTROL_ACTION_RELOAD") } },
                        modifier = Modifier.size(32.dp)
                    ) {
                        Icon(Icons.Default.Refresh, contentDescription = null, tint = colors.textSecondary, modifier = Modifier.size(18.dp))
                    }
                    OutlinedTextField(
                        value = urlInput,
                        onValueChange = { urlInput = it },
                        singleLine = true,
                        placeholder = { Text("https://...", fontSize = 12.sp) },
                        textStyle = LocalTextStyle.current.copy(fontSize = 12.sp, fontFamily = FontFamily.Monospace),
                        modifier = Modifier.weight(1f).height(46.dp)
                    )
                    IconButton(
                        onClick = {
                            val target = urlInput.trim()
                            if (target.isNotEmpty()) {
                                val normalized = if (target.contains("://")) target else "https://$target"
                                urlInput = normalized
                                scope.launch { sendAction("BROWSER_VIEWER_CONTROL_ACTION_NAVIGATE", url = normalized) }
                            }
                        },
                        modifier = Modifier.size(34.dp)
                    ) {
                        Icon(Icons.Default.PlayArrow, contentDescription = "跳转".loc, tint = colors.accentIndigo)
                    }
                    if (tabs.size > 1) {
                        Box {
                            IconButton(onClick = { showTabMenu = true }, modifier = Modifier.size(34.dp)) {
                                Icon(Icons.Default.Tab, contentDescription = "切换标签页".loc, tint = colors.textSecondary, modifier = Modifier.size(18.dp))
                            }
                            DropdownMenu(expanded = showTabMenu, onDismissRequest = { showTabMenu = false }, containerColor = colors.surface) {
                                tabs.forEach { t ->
                                    DropdownMenuItem(
                                        text = {
                                            Text(
                                                t.displayTitle,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis,
                                                fontWeight = if (t.tabId == activeTab?.tabId) FontWeight.Bold else FontWeight.Normal
                                            )
                                        },
                                        onClick = {
                                            showTabMenu = false
                                            scope.launch { openTab(t.tabId) }
                                        }
                                    )
                                }
                            }
                        }
                    }
                }

                // Status / error strip
                if (errorMessage != null || statusNotice != null) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .background(if (errorMessage != null) colors.accentRed.copy(alpha = 0.12f) else colors.accentIndigo.copy(alpha = 0.1f))
                            .padding(horizontal = 12.dp, vertical = 5.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Text(
                            text = errorMessage ?: statusNotice.orEmpty(),
                            fontSize = 11.5.sp,
                            color = if (errorMessage != null) colors.accentRed else colors.accentIndigo,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }

                // Live Frame Viewport
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .weight(1f)
                        .background(Color.Black),
                    contentAlignment = Alignment.Center
                ) {
                    val bmp = frameBitmap
                    if (isLoading && bmp == null) {
                        Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(8.dp)) {
                            CircularProgressIndicator(color = colors.accentIndigo, modifier = Modifier.size(28.dp))
                            Text("正在连接宿主浏览器画面...".loc, color = Color.White.copy(alpha = 0.8f), fontSize = 13.sp)
                        }
                    } else if (bmp != null) {
                        Image(
                            bitmap = bmp,
                            contentDescription = "宿主浏览器实时画面".loc,
                            contentScale = ContentScale.Fit,
                            modifier = Modifier
                                .fillMaxSize()
                                .onSizeChanged { imageViewSize = it }
                                .pointerInput(frameWidthPx, frameHeightPx, imageViewSize, sessionId, activeTab?.tabId) {
                                    detectTapGestures { offset ->
                                        val vw = imageViewSize.width.toFloat()
                                        val vh = imageViewSize.height.toFloat()
                                        if (vw <= 0f || vh <= 0f || frameWidthPx <= 0 || frameHeightPx <= 0) return@detectTapGestures
                                        val imgAspect = frameWidthPx.toFloat() / frameHeightPx.toFloat()
                                        val viewAspect = vw / vh
                                        val (drawW, drawH, padX, padY) = if (imgAspect > viewAspect) {
                                            val dw = vw
                                            val dh = vw / imgAspect
                                            Quad(dw, dh, 0f, (vh - dh) / 2f)
                                        } else {
                                            val dh = vh
                                            val dw = vh * imgAspect
                                            Quad(dw, dh, (vw - dw) / 2f, 0f)
                                        }
                                        val rx = ((offset.x - padX) / drawW).coerceIn(0f, 1f)
                                        val ry = ((offset.y - padY) / drawH).coerceIn(0f, 1f)
                                        val px = (rx * frameWidthPx).toInt()
                                        val py = (ry * frameHeightPx).toInt()
                                        scope.launch {
                                            sendAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", inputKind = "KIND_POINTER_DOWN", xPx = px, yPx = py)
                                            sendAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", inputKind = "KIND_POINTER_UP", xPx = px, yPx = py)
                                        }
                                    }
                                }
                        )
                    } else {
                        Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(8.dp)) {
                            Text(errorMessage ?: "暂无浏览器画面".loc, color = Color.White.copy(alpha = 0.8f), fontSize = 13.sp)
                            OutlinedButton(onClick = { scope.launch { openTab(activeTab?.tabId) } }) {
                                Text("重新连接".loc, color = Color.White)
                            }
                        }
                    }
                }

                // Bottom Controls
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .background(colors.surface)
                        .padding(horizontal = 12.dp, vertical = 8.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        val controlling = !controlToken.isNullOrBlank()
                        FilledTonalButton(
                            onClick = {
                                scope.launch {
                                    if (controlling) {
                                        val sid = sessionId
                                        val tid = activeTab?.tabId
                                        val tok = controlToken
                                        if (sid != null && tid != null && tok != null) {
                                            api?.releaseBrowserControl(sid, tid, tok)
                                        }
                                        controlToken = null
                                        statusNotice = "已释放控制权".loc
                                    } else {
                                        ensureControlToken()
                                    }
                                }
                            },
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                            modifier = Modifier.heightIn(min = 32.dp)
                        ) {
                            Text(if (controlling) "释放接管".loc else "点击接管".loc, fontSize = 12.sp)
                        }
                        OutlinedButton(
                            onClick = {
                                scope.launch {
                                    sendAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", inputKind = "KIND_WHEEL", xPx = frameWidthPx / 2, yPx = frameHeightPx / 2, deltaY = -420.0)
                                }
                            },
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                            modifier = Modifier.heightIn(min = 32.dp)
                        ) { Text("↑ 上滚".loc, fontSize = 11.5.sp) }
                        OutlinedButton(
                            onClick = {
                                scope.launch {
                                    sendAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", inputKind = "KIND_WHEEL", xPx = frameWidthPx / 2, yPx = frameHeightPx / 2, deltaY = 420.0)
                                }
                            },
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                            modifier = Modifier.heightIn(min = 32.dp)
                        ) { Text("↓ 下滚".loc, fontSize = 11.5.sp) }
                        OutlinedButton(
                            onClick = {
                                scope.launch {
                                    sendAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", inputKind = "KIND_KEY_DOWN", key = "Enter")
                                    sendAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", inputKind = "KIND_KEY_UP", key = "Enter")
                                }
                            },
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                            modifier = Modifier.heightIn(min = 32.dp)
                        ) { Text("Enter", fontSize = 11.5.sp) }
                        OutlinedButton(
                            onClick = {
                                scope.launch {
                                    sendAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", inputKind = "KIND_KEY_DOWN", key = "Backspace")
                                    sendAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", inputKind = "KIND_KEY_UP", key = "Backspace")
                                }
                            },
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                            modifier = Modifier.heightIn(min = 32.dp)
                        ) { Text("⌫", fontSize = 12.sp) }
                        OutlinedButton(
                            onClick = {
                                scope.launch {
                                    sendAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", inputKind = "KIND_KEY_DOWN", key = "Escape")
                                    sendAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", inputKind = "KIND_KEY_UP", key = "Escape")
                                }
                            },
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                            modifier = Modifier.heightIn(min = 32.dp)
                        ) { Text("Esc", fontSize = 11.5.sp) }
                        OutlinedButton(
                            enabled = frameBitmap != null,
                            onClick = {
                                val bmp = frameBitmap?.asAndroidBitmap() ?: return@OutlinedButton
                                scope.launch {
                                    val saved = withContext(Dispatchers.IO) {
                                        runCatching {
                                            val resolver = context.contentResolver
                                            val filename = "multigravity-browser-${System.currentTimeMillis()}.png"
                                            val values = ContentValues().apply {
                                                put(MediaStore.Images.Media.DISPLAY_NAME, filename)
                                                put(MediaStore.Images.Media.MIME_TYPE, "image/png")
                                                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                                                    put(MediaStore.Images.Media.RELATIVE_PATH, "Pictures/Multigravity")
                                                    put(MediaStore.Images.Media.IS_PENDING, 1)
                                                }
                                            }
                                            val uri = resolver.insert(MediaStore.Images.Media.EXTERNAL_CONTENT_URI, values)
                                                ?: return@runCatching false
                                            resolver.openOutputStream(uri)?.use { out ->
                                                bmp.compress(Bitmap.CompressFormat.PNG, 100, out)
                                            }
                                            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                                                val done = ContentValues().apply {
                                                    put(MediaStore.Images.Media.IS_PENDING, 0)
                                                }
                                                resolver.update(uri, done, null, null)
                                            }
                                            true
                                        }.getOrDefault(false)
                                    }
                                    statusNotice = if (saved) "已保存图片到相册".loc else "保存图片失败".loc
                                }
                            },
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                            modifier = Modifier.heightIn(min = 32.dp)
                        ) { Text("保存图片".loc, fontSize = 11.5.sp) }
                    }

                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        OutlinedTextField(
                            value = textInput,
                            onValueChange = { textInput = it },
                            placeholder = { Text("输入并粘贴文本到页面焦点...".loc, fontSize = 12.5.sp) },
                            singleLine = true,
                            modifier = Modifier.weight(1f)
                        )
                        Button(
                            enabled = textInput.isNotEmpty(),
                            onClick = {
                                val txt = textInput
                                textInput = ""
                                scope.launch {
                                    sendAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", inputKind = "KIND_PASTE", text = txt)
                                }
                            }
                        ) {
                            Text("发送".loc, fontSize = 12.5.sp)
                        }
                    }
                }
            }
        }
    }
}

private data class Quad(val a: Float, val b: Float, val c: Float, val d: Float)

// endregion

// region 2. OAuthHybridDialog (Plugin & MCP OAuth Hybrid Closure)

@Composable
fun OAuthHybridDialog(
    title: String,
    startResponse: OAuthStartResponse,
    mcpServerName: String? = null,
    onDismiss: () -> Unit,
    onCompleted: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val uriHandler = LocalUriHandler.current
    val scope = rememberCoroutineScope()
    val api = ApiClient.defaultInstance

    var callbackUrlInput by remember { mutableStateOf("") }
    var mcpCodeInput by remember { mutableStateOf("") }
    var isSubmitting by remember { mutableStateOf(false) }
    var notice by remember { mutableStateOf<String?>(null) }
    var errorMsg by remember { mutableStateOf<String?>(null) }
    var showHostBrowser by remember { mutableStateOf(false) }

    val authUrl = startResponse.authUrl.orEmpty()

    AlertDialog(
        onDismissRequest = onDismiss,
        containerColor = colors.surface,
        title = {
            Text(title, fontSize = 16.5.sp, fontWeight = FontWeight.Bold, color = colors.textPrimary)
        },
        text = {
            Column(
                modifier = Modifier.fillMaxWidth().verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                if (startResponse.isLoopbackCallback) {
                    Text(
                        text = "该认证使用电脑本机回调地址 (127.0.0.1 / localhost)。推荐直接在宿主浏览器接管完成登录，或在手机浏览器登录后将回调链接粘贴回此处转发给电脑端。".loc,
                        fontSize = 12.5.sp,
                        color = colors.textSecondary,
                        lineHeight = 17.sp
                    )
                } else {
                    Text(
                        text = "请打开下方授权链接完成登录，完成后点击「完成并刷新」。".loc,
                        fontSize = 12.5.sp,
                        color = colors.textSecondary
                    )
                }

                val hasValidHttpAuthUrl = authUrl.startsWith("https://", ignoreCase = true) ||
                    authUrl.startsWith("http://", ignoreCase = true)
                if (hasValidHttpAuthUrl) {
                    if (startResponse.isLoopbackCallback) {
                        Button(
                            onClick = { showHostBrowser = true },
                            modifier = Modifier.fillMaxWidth(),
                            shape = RoundedCornerShape(10.dp)
                        ) {
                            Text("在宿主浏览器直接接管登录".loc, fontSize = 13.sp)
                        }
                    }
                    OutlinedButton(
                        onClick = { runCatching { uriHandler.openUri(authUrl) } },
                        modifier = Modifier.fillMaxWidth(),
                        shape = RoundedCornerShape(10.dp)
                    ) {
                        Text("在手机系统浏览器打开".loc, fontSize = 13.sp)
                    }
                } else {
                    Text(
                        text = startResponse.error?.takeIf { it.isNotBlank() }
                            ?: "未获取到有效的授权链接，请关闭对话框后重试。".loc,
                        fontSize = 12.5.sp,
                        color = colors.accentOrange,
                        lineHeight = 17.sp
                    )
                }

                if (startResponse.isLoopbackCallback) {
                    HorizontalDivider(color = colors.border.copy(alpha = 0.5f))
                    Text("备用：粘贴回调 URL 转发至电脑".loc, fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = colors.textSecondary)
                    OutlinedTextField(
                        value = callbackUrlInput,
                        onValueChange = { callbackUrlInput = it },
                        placeholder = { Text("http://127.0.0.1:.../callback?code=...", fontSize = 11.5.sp) },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth()
                    )
                    FilledTonalButton(
                        enabled = !isSubmitting && callbackUrlInput.trim().startsWith("http"),
                        onClick = {
                            isSubmitting = true
                            errorMsg = null
                            scope.launch {
                                api?.forwardLoopbackOAuthCallback(callbackUrlInput.trim())
                                    ?.onSuccess { resp ->
                                        if (resp.ok) {
                                            notice = resp.message ?: "回调已成功转发至电脑端".loc
                                            onCompleted()
                                        } else {
                                            errorMsg = resp.error ?: "转发失败".loc
                                        }
                                    }
                                    ?.onFailure { errorMsg = it.message }
                                isSubmitting = false
                            }
                        },
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Text(if (isSubmitting) "正在转发...".loc else "转发回调完成授权".loc, fontSize = 12.5.sp)
                    }
                }

                if (!mcpServerName.isNullOrBlank()) {
                    HorizontalDivider(color = colors.border.copy(alpha = 0.5f))
                    Text("或手动提交 MCP 授权码 (Code)".loc, fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = colors.textSecondary)
                    OutlinedTextField(
                        value = mcpCodeInput,
                        onValueChange = { mcpCodeInput = it },
                        placeholder = { Text("授权码 code".loc, fontSize = 12.sp) },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth()
                    )
                    OutlinedButton(
                        enabled = !isSubmitting && mcpCodeInput.isNotBlank(),
                        onClick = {
                            isSubmitting = true
                            errorMsg = null
                            scope.launch {
                                api?.completeMcpOAuth(mcpServerName, mcpCodeInput.trim())
                                    ?.onSuccess {
                                        notice = "MCP 授权已提交".loc
                                        onCompleted()
                                    }
                                    ?.onFailure { errorMsg = it.message }
                                isSubmitting = false
                            }
                        },
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Text("提交 MCP 授权码".loc, fontSize = 12.5.sp)
                    }
                }

                notice?.let { Text(it, fontSize = 12.sp, color = colors.accentGreen) }
                errorMsg?.let { Text(it, fontSize = 12.sp, color = colors.accentRed) }
            }
        },
        confirmButton = {
            TextButton(onClick = { onCompleted(); onDismiss() }) {
                Text("完成并刷新".loc, color = colors.accentIndigo, fontWeight = FontWeight.SemiBold)
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) {
                Text("关闭".loc, color = colors.textSecondary)
            }
        }
    )

    if (showHostBrowser && authUrl.isNotBlank()) {
        BrowserViewerDialog(
            initialUrl = authUrl,
            onDismiss = {
                showHostBrowser = false
                onCompleted()
            }
        )
    }
}

// endregion

// region 3. HostUpdatesSubpageContent (Host Updates: Antigravity Desktop + mgy Gateway)

@Composable
fun HostUpdatesSubpageContent(
    initialDesktopStatus: DesktopUpdateStatus? = null,
    initialGatewayStatus: GatewaySelfUpdateStatus? = null,
    targetProfileId: String? = null,
    refreshSignal: Int = 0,
    connectionManager: ConnectionManager? = null,
    prefs: PreferencesManager? = null,
    onBusyChange: ((Boolean) -> Unit)? = null,
    onStatusUpdated: ((DesktopUpdateStatus?, GatewaySelfUpdateStatus?) -> Unit)? = null,
    onHandoffGatewayUpgradeToAgent: ((String) -> Unit)? = null
) {
    val colors = AntigravityTheme.colors
    val scope = rememberCoroutineScope()
    val context = LocalContext.current
    val api = ApiClient.defaultInstance
    val gwStore = remember { GatewayProfileStore.sharedOrNull() }
    val profiles by (gwStore?.profilesFlow?.collectAsState() ?: remember { mutableStateOf(emptyList()) })
    val activeProfileIdState by (gwStore?.activeProfileIdFlow?.collectAsState() ?: remember { mutableStateOf<String?>(null) })
    val hasMultipleGateways = profiles.size > 1
    val effectiveTargetProfileId = remember(targetProfileId) {
        targetProfileId ?: gwStore?.activeProfileId
    }
    val targetHostName = remember(effectiveTargetProfileId, profiles) {
        effectiveTargetProfileId?.let { id ->
            profiles.firstOrNull { it.id == id }?.resolvedDisplayName?.takeIf { it.isNotBlank() }
        }
    }
    var pinnedBaseUrl by remember(effectiveTargetProfileId) { mutableStateOf<String?>(null) }

    fun isTargetStillActive(): Boolean {
        val tid = effectiveTargetProfileId ?: return true
        val aid = gwStore?.activeProfileId ?: return true
        return tid == aid
    }

    suspend fun resolveTargetRequest(
        requireIdentityCheck: Boolean
    ): Pair<Pair<String?, GatewayRequestContext?>?, String?> {
        val store = gwStore
        if (store == null || !store.hasMultipleGateways || effectiveTargetProfileId == null) {
            return (null to null) to null
        }
        val targetCtx = store.requestContext(effectiveTargetProfileId)
            ?: return null to "目标主机已被移除，请返回后重新选择".loc
        val liveApi = ApiClient.defaultInstance
            ?: return null to "未配置网关地址".loc
        val (verifiedBase, err) = liveApi.resolveVerifiedContextBaseUrl(
            context = targetCtx,
            preferredBaseUrl = pinnedBaseUrl,
            connectionManager = connectionManager,
            requireIdentityCheck = requireIdentityCheck
        )
        if (verifiedBase == null) {
            return null to (err ?: "连接超时".loc)
        }
        pinnedBaseUrl = verifiedBase
        return (verifiedBase to targetCtx) to null
    }

    var desktopStatus by remember { mutableStateOf(initialDesktopStatus) }
    var changelog by remember { mutableStateOf<String?>(null) }
    var isLoading by remember { mutableStateOf(true) }
    var isApplyingDesktop by remember { mutableStateOf(false) }
    var showConfirmDesktopApply by remember { mutableStateOf(false) }
    var desktopResultNotice by remember { mutableStateOf<String?>(null) }
    var desktopErrorMsg by remember { mutableStateOf<String?>(null) }

    var gatewayStatus by remember { mutableStateOf(initialGatewayStatus) }
    var selectedGatewayChannel by remember {
        mutableStateOf(
            com.antigravity.mobile.data.service.GatewayVersionGuard.effectivePreferredGatewayChannel(
                initialChannel = initialGatewayStatus?.channel,
                gatewayVersion = initialGatewayStatus?.currentVersion
            )
        )
    }
    var loadedGatewayChannel by remember { mutableStateOf(initialGatewayStatus?.channel) }
    var loadJob by remember { mutableStateOf<Job?>(null) }
    var loadGeneration by remember { mutableIntStateOf(0) }
    var isApplyingGateway by remember { mutableStateOf(false) }
    var isWaitingGatewayReconnect by remember { mutableStateOf(false) }
    var showConfirmGatewayApply by remember { mutableStateOf(false) }
    var gatewayResultNotice by remember { mutableStateOf<String?>(null) }
    var gatewayErrorMsg by remember { mutableStateOf<String?>(null) }
    var gatewayUnsupported by remember { mutableStateOf(false) }
    var copiedUpgradeCmd by remember { mutableStateOf(false) }
    var pollJob by remember { mutableStateOf<Job?>(null) }
    val lastKnownGwVer by com.antigravity.mobile.data.service.GatewayVersionGuard.lastKnownGatewayVersion.collectAsState()
    val activeGwMismatch by com.antigravity.mobile.data.service.GatewayVersionGuard.activeMismatch.collectAsState()
    val targetMatchesActive = effectiveTargetProfileId == null ||
        activeProfileIdState == null ||
        effectiveTargetProfileId == activeProfileIdState

    val effectiveGwVer = gatewayStatus?.currentVersion?.takeIf { it.isNotBlank() }
        ?: if (targetMatchesActive) lastKnownGwVer.orEmpty() else ""
    val clientVer = com.antigravity.mobile.data.service.GatewayVersionGuard.clientReleaseVersion
    val gatewayStatusMatchesSelectedChannel = gatewayStatus != null && loadedGatewayChannel == selectedGatewayChannel
    val matchedGatewayStatus = if (gatewayStatusMatchesSelectedChannel) gatewayStatus else null
    val gatewayHasMatchedUpdate = matchedGatewayStatus?.updateAvailable == true
    val rawGatewayBehindClient = com.antigravity.mobile.data.service.GatewayVersionGuard.isGatewayBehindClient(
        effectiveGwVer,
        clientVer
    )
    val scopedActiveGwMismatch = if (targetMatchesActive) activeGwMismatch else null
    val knownSameCorePrereleaseBehind = scopedActiveGwMismatch?.let { m ->
        com.antigravity.mobile.data.service.GatewayVersionGuard.normalizeVersion(m.gatewayVersion) ==
            com.antigravity.mobile.data.service.GatewayVersionGuard.normalizeVersion(effectiveGwVer) &&
            com.antigravity.mobile.data.service.GatewayVersionGuard.normalizeVersion(m.clientVersion) ==
            com.antigravity.mobile.data.service.GatewayVersionGuard.normalizeVersion(clientVer)
    } == true
    val isGatewayBehindClient = when {
        !rawGatewayBehindClient -> false
        !com.antigravity.mobile.data.service.GatewayVersionGuard.isSameCorePrereleaseBehind(effectiveGwVer, clientVer) -> true
        matchedGatewayStatus != null -> !com.antigravity.mobile.data.service.GatewayVersionGuard.isSameCorePrereleaseSatisfied(
            gatewayStatus = matchedGatewayStatus,
            gatewayVersion = effectiveGwVer,
            clientVersion = clientVer,
            knownPrereleaseBehind = knownSameCorePrereleaseBehind
        )
        isLoading -> knownSameCorePrereleaseBehind
        else -> true
    }
    val isLegacyBetaUnsupported = !isLoading &&
        selectedGatewayChannel == "beta" &&
        loadedGatewayChannel == "beta" &&
        isGatewayBehindClient &&
        matchedGatewayStatus != null &&
        matchedGatewayStatus.channel != "beta" &&
        !gatewayHasMatchedUpdate
    val isGatewayBusy = isApplyingGateway || isWaitingGatewayReconnect || (gatewayStatus?.isInProgress == true)
    val shouldShowAgentFallback = !isGatewayBusy && (
        gatewayUnsupported ||
            !gatewayErrorMsg.isNullOrBlank() ||
            !matchedGatewayStatus?.checkError.isNullOrBlank() ||
            (gatewayHasMatchedUpdate && matchedGatewayStatus?.canSelfUpdate != true) ||
            isLegacyBetaUnsupported
        )
    val anyHasUpdate = (desktopStatus?.updateAvailable == true) || gatewayHasMatchedUpdate || isGatewayBehindClient
    val hasAnyLoadedData = desktopStatus != null || gatewayStatus != null
    val bothFailed = !isLoading && !hasAnyLoadedData && (desktopErrorMsg != null || gatewayErrorMsg != null)

    LaunchedEffect(isLoading, isGatewayBusy) {
        onBusyChange?.invoke(isLoading || isGatewayBusy)
    }

    fun startPollingGateway(
        previousVersion: String,
        expectedVersion: String?,
        resumingActiveUpdate: Boolean = false,
        initialTargetBase: String? = null,
        initialTargetCtx: GatewayRequestContext? = null
    ) {
        pollJob?.cancel()
        pollJob = scope.launch {
            var pollTargetBase = initialTargetBase ?: pinnedBaseUrl
            var pollTargetCtx = initialTargetCtx
            var sawRestarting = (gatewayStatus?.state == "restarting")
            var sawActiveUpdate = resumingActiveUpdate || isApplyingGateway || (gatewayStatus?.isInProgress == true)
            var consecutiveErrors = 0
            var errorStartedAtMs = 0L
            val startedAtMs = SystemClock.elapsedRealtime()
            val baseTimeoutMs = 300_000L // 5 min base budget
            val maxTimeoutMs = 360_000L  // extend up to 6 min while live progress keeps advancing
            val reconnectGraceMs = 90_000L // 90s wall-clock reconnect grace during gateway restart
            var deadlineMs = startedAtMs + baseTimeoutMs
            var lastStageMsg = gatewayStatus?.stageMessage.orEmpty()
            var lastState = gatewayStatus?.state.orEmpty()

            while (isActive && SystemClock.elapsedRealtime() < deadlineMs) {
                delay(1200)
                if (!isActive) return@launch

                val liveApi = ApiClient.defaultInstance
                val pollChannel = selectedGatewayChannel
                val res = liveApi?.fetchGatewaySelfUpdateStatus(
                    refresh = false,
                    channel = pollChannel,
                    baseUrlOverride = pollTargetBase,
                    context = pollTargetCtx
                )
                if (res != null && res.isSuccess) {
                    val st = res.getOrNull() ?: continue
                    consecutiveErrors = 0
                    errorStartedAtMs = 0L
                    gatewayStatus = st
                    loadedGatewayChannel = pollChannel

                    val curStageMsg = st.stageMessage.orEmpty()
                    val curState = st.state.orEmpty()
                    if (st.isInProgress && (curStageMsg != lastStageMsg || curState != lastState)) {
                        lastStageMsg = curStageMsg
                        lastState = curState
                        val extended = minOf(startedAtMs + maxTimeoutMs, SystemClock.elapsedRealtime() + 90_000L)
                        if (extended > deadlineMs) {
                            deadlineMs = extended
                        }
                    }

                    if (st.state == "restarting") {
                        sawRestarting = true
                        sawActiveUpdate = true
                        isWaitingGatewayReconnect = true
                        continue
                    }
                    if (st.isInProgress) {
                        sawActiveUpdate = true
                        continue
                    }
                    if (st.state == "failed") {
                        isApplyingGateway = false
                        isWaitingGatewayReconnect = false
                        gatewayErrorMsg = st.error?.takeIf { it.isNotBlank() } ?: "mgy 网关更新失败".loc
                        if (isTargetStillActive()) {
                            onStatusUpdated?.invoke(desktopStatus, st)
                        }
                        return@launch
                    }

                    val cur = st.currentVersion.orEmpty()
                    val versionChanged = cur.isNotBlank() && previousVersion.isNotBlank() && cur != previousVersion
                    val reachedExpected = !expectedVersion.isNullOrBlank() && cur == expectedVersion
                    if (sawRestarting || versionChanged || reachedExpected || st.state == "completed") {
                        isApplyingGateway = false
                        isWaitingGatewayReconnect = false
                        gatewayResultNotice = if (cur.isNotBlank() && (sawRestarting || versionChanged || reachedExpected)) {
                            "mgy 网关已升级至 v%s".loc(cur)
                        } else {
                            st.stageMessage?.takeIf { it.isNotBlank() } ?: "mgy 网关更新完成".loc
                        }
                        val refreshed = liveApi.fetchGatewaySelfUpdateStatus(
                            refresh = true,
                            channel = pollChannel,
                            baseUrlOverride = pollTargetBase,
                            context = pollTargetCtx
                        ).getOrNull()
                        val finalStatus = refreshed ?: st
                        if (refreshed != null) {
                            gatewayStatus = refreshed
                            loadedGatewayChannel = pollChannel
                        }
                        if (isTargetStillActive()) {
                            com.antigravity.mobile.data.service.GatewayVersionGuard.observeSelfUpdateStatus(
                                status = finalStatus,
                                context = context,
                                prefs = prefs,
                                expectedEpoch = GatewayRuntimeState.epoch,
                                expectedProfileId = effectiveTargetProfileId
                            )
                            onStatusUpdated?.invoke(desktopStatus, finalStatus)
                        }
                        return@launch
                    }
                } else {
                    consecutiveErrors++
                    val nowMs = SystemClock.elapsedRealtime()
                    if (errorStartedAtMs == 0L) errorStartedAtMs = nowMs
                    if (consecutiveErrors % 3 == 0) {
                        if (pollTargetCtx != null) {
                            val (reResolved, _) = resolveTargetRequest(requireIdentityCheck = true)
                            if (reResolved != null) {
                                pollTargetBase = reResolved.first
                                pollTargetCtx = reResolved.second
                            }
                        } else if (isTargetStillActive() && connectionManager != null && prefs != null) {
                            runCatching { connectionManager.probeEndpoints(prefs) }
                        }
                    }
                    if (sawRestarting || isApplyingGateway || sawActiveUpdate) {
                        isWaitingGatewayReconnect = true
                        if (nowMs - errorStartedAtMs >= reconnectGraceMs && consecutiveErrors >= 15) {
                            isApplyingGateway = false
                            isWaitingGatewayReconnect = false
                            gatewayErrorMsg = "网关重启重连超时，请刷新检查状态".loc
                            return@launch
                        }
                    } else if (consecutiveErrors >= 5) {
                        isApplyingGateway = false
                        isWaitingGatewayReconnect = false
                        gatewayErrorMsg = res?.exceptionOrNull()?.message ?: "检查更新失败".loc
                        return@launch
                    }
                }
            }
            isApplyingGateway = false
            isWaitingGatewayReconnect = false
            gatewayErrorMsg = "等待更新超时，请刷新检查当前版本".loc
        }
    }

    fun loadAll(forceGatewayRefresh: Boolean) {
        loadJob?.cancel()
        loadGeneration += 1
        val gen = loadGeneration
        val reqChannel = selectedGatewayChannel
        val loadEpoch = GatewayRuntimeState.epoch
        isLoading = true
        loadJob = scope.launch {
            desktopErrorMsg = null
            gatewayErrorMsg = null

            val (resolved, resolveErr) = resolveTargetRequest(requireIdentityCheck = true)
            if (gen != loadGeneration) return@launch
            if (resolved == null) {
                desktopErrorMsg = resolveErr
                gatewayErrorMsg = resolveErr
                isLoading = false
                return@launch
            }
            val (targetBase, targetCtx) = resolved

            val desktopJob = launch {
                val desktopRes = api?.fetchDesktopUpdateStatus(
                    baseUrlOverride = targetBase,
                    context = targetCtx
                )
                if (gen != loadGeneration) return@launch
                desktopRes
                    ?.onSuccess { desktopStatus = it }
                    ?.onFailure { desktopErrorMsg = it.message }
                val changelogRes = api?.fetchDesktopChangelog(
                    baseUrlOverride = targetBase,
                    context = targetCtx
                )
                if (gen != loadGeneration) return@launch
                changelogRes?.onSuccess { changelog = it.markdown }
            }
            val gatewayJob = launch {
                val gwRes = api?.fetchGatewaySelfUpdateStatus(
                    refresh = forceGatewayRefresh,
                    channel = reqChannel,
                    baseUrlOverride = targetBase,
                    context = targetCtx
                )
                if (gen != loadGeneration) return@launch
                gwRes
                    ?.onSuccess { st ->
                        gatewayUnsupported = false
                        gatewayStatus = st
                        loadedGatewayChannel = reqChannel
                        if (isTargetStillActive()) {
                            com.antigravity.mobile.data.service.GatewayVersionGuard.observeSelfUpdateStatus(
                                status = st,
                                context = context,
                                prefs = prefs,
                                expectedEpoch = loadEpoch,
                                expectedProfileId = effectiveTargetProfileId
                            )
                        }
                        if (st.state == "failed" && !st.error.isNullOrBlank()) {
                            gatewayErrorMsg = st.error
                        }
                        if (st.isInProgress) {
                            startPollingGateway(
                                previousVersion = st.currentVersion.orEmpty(),
                                expectedVersion = st.targetVersion ?: st.latestVersion,
                                resumingActiveUpdate = true,
                                initialTargetBase = targetBase,
                                initialTargetCtx = targetCtx
                            )
                        }
                    }
                    ?.onFailure { err ->
                        val msg = err.message.orEmpty()
                        if (msg.contains("HTTP 404")) {
                            gatewayUnsupported = true
                            loadedGatewayChannel = null
                            if (isTargetStillActive() && prefs != null) {
                                com.antigravity.mobile.data.service.GatewayVersionGuard.checkIfNeeded(context, prefs, force = false, allowAlert = false)
                            }
                        } else {
                            gatewayErrorMsg = msg
                        }
                    }
            }
            desktopJob.join()
            gatewayJob.join()
            if (gen != loadGeneration) return@launch
            if (isTargetStillActive()) {
                onStatusUpdated?.invoke(desktopStatus, gatewayStatus)
            }
            isLoading = false
        }
    }

    LaunchedEffect(Unit) {
        if (desktopStatus == null && initialDesktopStatus != null) desktopStatus = initialDesktopStatus
        if (gatewayStatus == null && initialGatewayStatus != null) {
            gatewayStatus = initialGatewayStatus
            loadedGatewayChannel = initialGatewayStatus.channel
        }
        loadAll(forceGatewayRefresh = false)
    }

    LaunchedEffect(refreshSignal) {
        if (refreshSignal > 0 && !isLoading && !isGatewayBusy) {
            loadAll(forceGatewayRefresh = true)
        }
    }

    DisposableEffect(Unit) {
        onDispose {
            loadJob?.cancel()
            loadJob = null
            pollJob?.cancel()
            pollJob = null
        }
    }

    val dCur = desktopStatus?.currentVersion?.takeIf { it.isNotBlank() }?.let { "v$it" }
        ?: if (desktopErrorMsg != null) "未连接".loc else "-"
    val dLatest = desktopStatus?.latestVersion?.takeIf { it.isNotBlank() }?.let { "v$it" }
    val gCur = effectiveGwVer.takeIf { it.isNotBlank() }?.let { "v$it" } ?: "-"
    val gLatest = matchedGatewayStatus?.latestVersion?.takeIf { it.isNotBlank() }?.let { "v$it" }
    val clientVerDisplay = com.antigravity.mobile.data.service.GatewayVersionGuard.clientVersionDisplay

    val heroAccentColor = when {
        isLoading && !hasAnyLoadedData -> colors.textSecondary
        bothFailed -> colors.accentOrange
        isGatewayBehindClient && !gatewayHasMatchedUpdate && !isGatewayBusy -> colors.accentOrange
        anyHasUpdate || isGatewayBusy -> colors.accentIndigo
        else -> colors.accentGreen
    }
    val heroTitle = when {
        isLoading && !hasAnyLoadedData -> "正在检查更新...".loc
        bothFailed -> "检查更新失败".loc
        isWaitingGatewayReconnect -> "正在重启网关...".loc
        isGatewayBehindClient && !gatewayHasMatchedUpdate -> "网关版本落后于手机端".loc
        anyHasUpdate -> "发现新版本".loc
        else -> "已是最新版本".loc
    }
    val rawHeroSubtitle: String? = when {
        isLoading && !hasAnyLoadedData -> null
        bothFailed -> null
        isWaitingGatewayReconnect -> "mgy 网关正在重启并恢复连接，请稍候".loc
        isGatewayBehindClient && !gatewayHasMatchedUpdate ->
            "手机端 %s 高于当前网关 %s，版本不匹配可能导致部分新功能缺失或异常".loc(clientVerDisplay, gCur)
        desktopStatus?.updateAvailable == true && gatewayHasMatchedUpdate ->
            "Antigravity 桌面端与 mgy 网关均有新版本".loc
        desktopStatus?.updateAvailable == true ->
            if (dLatest != null) "桌面端可升级至 %s".loc(dLatest) else "检测到可用的桌面端新版本".loc
        gatewayHasMatchedUpdate ->
            if (gLatest != null) "mgy 网关可升级至 %s".loc(gLatest) else "检测到可用的 mgy 网关新版本".loc
        desktopStatus != null && gatewayStatus != null ->
            "宿主机 Antigravity 与 mgy 网关均已是最新版本".loc
        gatewayStatus != null -> "宿主机 mgy 网关已是最新版本".loc
        desktopStatus != null -> "宿主机 Antigravity 已是最新版本".loc
        else -> null
    }
    val heroSubtitle: String? = when {
        hasMultipleGateways && !targetHostName.isNullOrBlank() && !rawHeroSubtitle.isNullOrBlank() ->
            "$targetHostName · $rawHeroSubtitle"
        hasMultipleGateways && !targetHostName.isNullOrBlank() && (isLoading || bothFailed) ->
            targetHostName
        else -> rawHeroSubtitle
    }

    val gatewayStageLabel = when {
        isWaitingGatewayReconnect -> "正在重启网关并自动重连...".loc
        !gatewayStatus?.stageMessage.isNullOrBlank() -> gatewayStatus?.stageMessage.orEmpty()
        gatewayStatus?.state == "checking" -> "正在检查 mgy 最新版本...".loc
        gatewayStatus?.state == "downloading" -> "正在下载 mgy 新版本...".loc
        gatewayStatus?.state == "verifying" -> "正在校验文件完整性...".loc
        gatewayStatus?.state == "replacing" -> "正在替换网关程序...".loc
        gatewayStatus?.state == "restarting" -> "正在重启网关并自动重连...".loc
        else -> "正在更新 mgy 网关...".loc
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 18.dp, vertical = 22.dp)
            .navigationBarsPadding(),
        verticalArrangement = Arrangement.spacedBy(20.dp),
        horizontalAlignment = Alignment.CenterHorizontally
    ) {
        // Hero Status Section (aligned with iOS DesktopUpdateSheet)
        Column(
            modifier = Modifier.fillMaxWidth().padding(top = 8.dp, bottom = 4.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(14.dp)
        ) {
            Box(contentAlignment = Alignment.BottomEnd) {
                Box(
                    modifier = Modifier
                        .size(76.dp)
                        .clip(CircleShape)
                        .background(heroAccentColor.copy(alpha = 0.13f))
                        .border(1.dp, heroAccentColor.copy(alpha = 0.22f), CircleShape),
                    contentAlignment = Alignment.Center
                ) {
                    if ((isLoading && !hasAnyLoadedData) || isGatewayBusy) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(26.dp),
                            strokeWidth = 2.5.dp,
                            color = heroAccentColor
                        )
                    } else {
                        Icon(
                            imageVector = Icons.Default.Computer,
                            contentDescription = null,
                            tint = if (anyHasUpdate) colors.accentIndigo else colors.textPrimary,
                            modifier = Modifier.size(32.dp)
                        )
                    }
                }
                if (!isGatewayBusy && !(isLoading && !hasAnyLoadedData) && (bothFailed || anyHasUpdate || hasAnyLoadedData)) {
                    val badgeIcon = when {
                        bothFailed -> Icons.Default.Error
                        anyHasUpdate -> Icons.Default.ArrowCircleDown
                        else -> Icons.Default.CheckCircle
                    }
                    Box(
                        modifier = Modifier
                            .offset(x = 2.dp, y = 2.dp)
                            .size(26.dp)
                            .clip(CircleShape)
                            .background(colors.background),
                        contentAlignment = Alignment.Center
                    ) {
                        Icon(
                            imageVector = badgeIcon,
                            contentDescription = null,
                            tint = heroAccentColor,
                            modifier = Modifier.size(22.dp)
                        )
                    }
                }
            }

            Column(
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(6.dp),
                modifier = Modifier.padding(horizontal = 12.dp)
            ) {
                Text(
                    text = heroTitle,
                    fontSize = 20.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = colors.textPrimary,
                    textAlign = TextAlign.Center
                )
                if (!heroSubtitle.isNullOrBlank()) {
                    Text(
                        text = heroSubtitle,
                        fontSize = 13.5.sp,
                        color = colors.textSecondary,
                        textAlign = TextAlign.Center,
                        lineHeight = 19.sp
                    )
                }
            }
        }

        if (hasAnyLoadedData || !isLoading) {
            // Section 1: Antigravity Desktop
            Column(
                modifier = Modifier.fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth().padding(horizontal = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Text(
                        text = "Antigravity 桌面端".loc,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = colors.textSecondary
                    )
                    if (desktopStatus?.updateAvailable == true) {
                        Text(
                            text = "有更新".loc,
                            color = Color.White,
                            fontSize = 10.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            modifier = Modifier
                                .clip(RoundedCornerShape(999.dp))
                                .background(colors.accentIndigo)
                                .padding(horizontal = 7.dp, vertical = 2.dp)
                        )
                    }
                }

                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(14.dp))
                        .background(colors.surface)
                        .border(0.5.dp, colors.border, RoundedCornerShape(14.dp))
                ) {
                    HostUpdateVersionRow(
                        label = "当前桌面端版本".loc,
                        value = dCur,
                        valueColor = if (desktopStatus != null) colors.textPrimary else colors.textSecondary,
                        bold = true
                    )
                    if (dLatest != null) {
                        HorizontalDivider(
                            modifier = Modifier.padding(start = 16.dp),
                            color = colors.separator.copy(alpha = 0.45f),
                            thickness = 0.5.dp
                        )
                        HostUpdateVersionRow(
                            label = "最新可用版本".loc,
                            value = dLatest,
                            valueColor = if (desktopStatus?.updateAvailable == true) colors.accentIndigo else colors.textSecondary,
                            bold = desktopStatus?.updateAvailable == true
                        )
                    }
                }

                if ((desktopStatus?.runningCount ?: 0) > 0 && desktopStatus?.updateAvailable == true) {
                    Text(
                        text = "注意：电脑端当前有 %d 个活跃会话运行中，应用更新会重启 Antigravity 桌面客户端。".loc(desktopStatus?.runningCount ?: 0),
                        fontSize = 12.5.sp,
                        color = colors.accentOrange,
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(12.dp))
                            .background(colors.accentOrange.copy(alpha = 0.11f))
                            .padding(horizontal = 14.dp, vertical = 10.dp)
                    )
                }
                desktopResultNotice?.let {
                    Text(
                        text = it,
                        fontSize = 13.sp,
                        color = colors.accentGreen,
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(12.dp))
                            .background(colors.accentGreen.copy(alpha = 0.11f))
                            .padding(horizontal = 14.dp, vertical = 10.dp)
                    )
                }
                desktopErrorMsg?.let {
                    val errColor = if (desktopStatus == null) colors.accentOrange else colors.accentRed
                    Text(
                        text = it,
                        fontSize = 13.sp,
                        color = errColor,
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(12.dp))
                            .background(errColor.copy(alpha = 0.11f))
                            .padding(horizontal = 14.dp, vertical = 10.dp)
                    )
                }

                if (desktopStatus?.updateAvailable == true && desktopResultNotice == null) {
                    Button(
                        enabled = !isApplyingDesktop,
                        onClick = { showConfirmDesktopApply = true },
                        modifier = Modifier.fillMaxWidth().height(46.dp),
                        shape = RoundedCornerShape(13.dp),
                        colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo)
                    ) {
                        Text(
                            text = if (isApplyingDesktop) "正在触发更新...".loc else "立即更新桌面端".loc,
                            fontSize = 14.5.sp,
                            fontWeight = FontWeight.SemiBold
                        )
                    }
                }
            }

            // Section 2: mgy Gateway
            Column(
                modifier = Modifier.fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth().padding(horizontal = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Text(
                        text = "mgy 网关".loc,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = colors.textSecondary
                    )
                    if (isGatewayBehindClient && !isGatewayBusy) {
                        Text(
                            text = "版本落后".loc,
                            color = Color.White,
                            fontSize = 10.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            modifier = Modifier
                                .clip(RoundedCornerShape(999.dp))
                                .background(colors.accentOrange)
                                .padding(horizontal = 7.dp, vertical = 2.dp)
                        )
                    } else if (gatewayHasMatchedUpdate && !isGatewayBusy) {
                        Text(
                            text = "有更新".loc,
                            color = Color.White,
                            fontSize = 10.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            modifier = Modifier
                                .clip(RoundedCornerShape(999.dp))
                                .background(colors.accentIndigo)
                                .padding(horizontal = 7.dp, vertical = 2.dp)
                        )
                    }
                }

                if (gatewayUnsupported) {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(14.dp))
                            .background(colors.surface)
                            .border(0.5.dp, colors.border, RoundedCornerShape(14.dp))
                    ) {
                        HostUpdateVersionRow(
                            label = "当前手机端版本".loc,
                            value = clientVerDisplay,
                            valueColor = colors.textPrimary,
                            bold = true
                        )
                        HorizontalDivider(
                            modifier = Modifier.padding(start = 16.dp),
                            color = colors.separator.copy(alpha = 0.45f),
                            thickness = 0.5.dp
                        )
                        HostUpdateVersionRow(
                            label = "当前网关版本".loc,
                            value = gCur,
                            valueColor = if (isGatewayBehindClient) colors.accentOrange else colors.textSecondary,
                            bold = true
                        )
                    }
                    Text(
                        text = "当前网关版本暂不支持远程自更新检测，请在电脑端执行 mgy update 升级，或一键转发给 Agent 协助升级。".loc,
                        fontSize = 13.sp,
                        color = colors.accentOrange,
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(12.dp))
                            .background(colors.accentOrange.copy(alpha = 0.11f))
                            .padding(horizontal = 14.dp, vertical = 10.dp)
                    )
                } else {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(14.dp))
                            .background(colors.surface)
                            .border(0.5.dp, colors.border, RoundedCornerShape(14.dp))
                    ) {
                        HostUpdateVersionRow(
                            label = "当前手机端版本".loc,
                            value = clientVerDisplay,
                            valueColor = colors.textPrimary,
                            bold = true
                        )
                        HorizontalDivider(
                            modifier = Modifier.padding(start = 16.dp),
                            color = colors.separator.copy(alpha = 0.45f),
                            thickness = 0.5.dp
                        )
                        HostUpdateVersionRow(
                            label = "当前网关版本".loc,
                            value = gCur,
                            valueColor = when {
                                isGatewayBehindClient -> colors.accentOrange
                                gatewayStatus != null -> colors.textPrimary
                                else -> colors.textSecondary
                            },
                            bold = true
                        )
                        HorizontalDivider(
                            modifier = Modifier.padding(start = 16.dp),
                            color = colors.separator.copy(alpha = 0.45f),
                            thickness = 0.5.dp
                        )
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(horizontal = 16.dp, vertical = 10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Text(
                                text = "更新通道".loc,
                                fontSize = 14.sp,
                                color = colors.textSecondary,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f, fill = false).padding(end = 8.dp)
                            )
                            Row(
                                modifier = Modifier
                                    .clip(RoundedCornerShape(9.dp))
                                    .background(colors.surfaceVariant)
                                    .padding(2.dp),
                                horizontalArrangement = Arrangement.spacedBy(2.dp)
                            ) {
                                listOf("stable" to "正式版".loc, "beta" to "Beta").forEach { (chKey, chLabel) ->
                                    val selected = selectedGatewayChannel == chKey
                                    Box(
                                        modifier = Modifier
                                            .clip(RoundedCornerShape(7.dp))
                                            .background(if (selected) colors.accentIndigo else Color.Transparent)
                                            .clickable(enabled = !isLoading && !isGatewayBusy && !selected) {
                                                selectedGatewayChannel = chKey
                                                loadedGatewayChannel = null
                                                gatewayResultNotice = null
                                                gatewayErrorMsg = null
                                                loadAll(forceGatewayRefresh = true)
                                            }
                                            .padding(horizontal = 11.dp, vertical = 5.dp)
                                    ) {
                                        Text(
                                            text = chLabel,
                                            fontSize = 12.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            color = if (selected) Color.White else colors.textSecondary,
                                            maxLines = 1,
                                            softWrap = false
                                        )
                                    }
                                }
                            }
                        }
                        if (gLatest != null) {
                            HorizontalDivider(
                                modifier = Modifier.padding(start = 16.dp),
                                color = colors.separator.copy(alpha = 0.45f),
                                thickness = 0.5.dp
                            )
                            HostUpdateVersionRow(
                                label = "最新可用版本".loc,
                                value = gLatest,
                                valueColor = if (gatewayHasMatchedUpdate) colors.accentIndigo else colors.textSecondary,
                                bold = gatewayHasMatchedUpdate
                            )
                        } else if (!matchedGatewayStatus?.checkError.isNullOrBlank()) {
                            HorizontalDivider(
                                modifier = Modifier.padding(start = 16.dp),
                                color = colors.separator.copy(alpha = 0.45f),
                                thickness = 0.5.dp
                            )
                            HostUpdateVersionRow(
                                label = "最新可用版本".loc,
                                value = "检测失败".loc,
                                valueColor = colors.accentOrange,
                                bold = false
                            )
                        }
                    }

                    if (isGatewayBehindClient && !isGatewayBusy) {
                        Text(
                            text = if (isLegacyBetaUnsupported) {
                                "当前网关版本落后于手机端，可能导致部分新功能缺失或接口异常；旧版网关暂不支持远程直切 Beta 通道，可点击下方按钮转发给 Agent 协助升级。".loc
                            } else {
                                "当前网关版本落后于手机端，版本不匹配可能导致部分新功能缺失或接口异常，建议升级至匹配版本。".loc
                            },
                            fontSize = 12.5.sp,
                            color = colors.accentOrange,
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(12.dp))
                                .background(colors.accentOrange.copy(alpha = 0.11f))
                                .padding(horizontal = 14.dp, vertical = 10.dp)
                        )
                    }

                    if (isGatewayBusy) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(12.dp))
                                .background(colors.accentIndigo.copy(alpha = 0.11f))
                                .padding(horizontal = 14.dp, vertical = 11.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            CircularProgressIndicator(
                                modifier = Modifier.size(16.dp),
                                strokeWidth = 2.dp,
                                color = colors.accentIndigo
                            )
                            Text(
                                text = gatewayStageLabel,
                                fontSize = 13.sp,
                                fontWeight = FontWeight.Medium,
                                color = colors.accentIndigo
                            )
                        }
                    }

                    if ((matchedGatewayStatus?.runningCount ?: 0) > 0 && gatewayHasMatchedUpdate && !isGatewayBusy) {
                        Text(
                            text = "当前有 %d 个活跃会话运行中，重启网关会短暂断开重连，不会中断电脑端任务。".loc(matchedGatewayStatus?.runningCount ?: 0),
                            fontSize = 12.5.sp,
                            color = colors.accentOrange,
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(12.dp))
                                .background(colors.accentOrange.copy(alpha = 0.11f))
                                .padding(horizontal = 14.dp, vertical = 10.dp)
                        )
                    }

                    gatewayResultNotice?.let {
                        Text(
                            text = it,
                            fontSize = 13.sp,
                            color = colors.accentGreen,
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(12.dp))
                                .background(colors.accentGreen.copy(alpha = 0.11f))
                                .padding(horizontal = 14.dp, vertical = 10.dp)
                        )
                    }
                    gatewayErrorMsg?.let {
                        Text(
                            text = it,
                            fontSize = 13.sp,
                            color = colors.accentRed,
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(12.dp))
                                .background(colors.accentRed.copy(alpha = 0.11f))
                                .padding(horizontal = 14.dp, vertical = 10.dp)
                        )
                    }

                    if (gatewayHasMatchedUpdate && !isLoading && !isGatewayBusy) {
                        if (matchedGatewayStatus?.canSelfUpdate == true) {
                            Button(
                                onClick = { showConfirmGatewayApply = true },
                                modifier = Modifier.fillMaxWidth().height(46.dp),
                                shape = RoundedCornerShape(13.dp),
                                colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo)
                            ) {
                                Text(
                                    text = if (selectedGatewayChannel == "beta") {
                                        "升级并重启 mgy 网关 (Beta)".loc
                                    } else {
                                        "升级并重启 mgy 网关".loc
                                    },
                                    fontSize = 14.5.sp,
                                    fontWeight = FontWeight.SemiBold
                                )
                            }
                        } else {
                            Text(
                                text = matchedGatewayStatus?.cannotUpdateReason?.takeIf { it.isNotBlank() }
                                    ?: "当前安装环境不支持一键覆盖，请在电脑端执行 mgy update 升级。".loc,
                                fontSize = 12.5.sp,
                                color = colors.accentOrange,
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(12.dp))
                                    .background(colors.accentOrange.copy(alpha = 0.11f))
                                    .padding(horizontal = 14.dp, vertical = 10.dp)
                            )
                        }
                    }
                }

                if (shouldShowAgentFallback) {
                    val cmd = com.antigravity.mobile.data.service.GatewayVersionGuard.recommendedUpgradeCommand(
                        gatewayStatus = gatewayStatus,
                        isBeta = selectedGatewayChannel == "beta",
                        prefs = prefs
                    )
                    Column(
                        modifier = Modifier.fillMaxWidth(),
                        verticalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        if (onHandoffGatewayUpgradeToAgent != null) {
                            Button(
                                onClick = {
                                    if (effectiveTargetProfileId != null && effectiveTargetProfileId != gwStore?.activeProfileId) {
                                        GatewaySwitcher.switchTo(
                                            profileId = effectiveTargetProfileId,
                                            showToast = false
                                        )
                                    }
                                    val prompt = com.antigravity.mobile.data.service.GatewayVersionGuard.buildAgentUpgradePrompt(
                                        gatewayStatus = gatewayStatus,
                                        errorMessage = gatewayErrorMsg,
                                        unsupported = gatewayUnsupported,
                                        isBeta = selectedGatewayChannel == "beta",
                                        prefs = prefs
                                    )
                                    onHandoffGatewayUpgradeToAgent(prompt)
                                },
                                modifier = Modifier.fillMaxWidth().height(46.dp),
                                shape = RoundedCornerShape(13.dp),
                                colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo)
                            ) {
                                Text(
                                    text = "转发给 Agent 协助升级/排查".loc,
                                    fontSize = 14.5.sp,
                                    fontWeight = FontWeight.SemiBold
                                )
                            }
                        }
                        OutlinedButton(
                            onClick = {
                                val cm = context.getSystemService(android.content.Context.CLIPBOARD_SERVICE) as? android.content.ClipboardManager
                                cm?.setPrimaryClip(android.content.ClipData.newPlainText("mgy update", cmd))
                                copiedUpgradeCmd = true
                                scope.launch {
                                    delay(2000L)
                                    copiedUpgradeCmd = false
                                }
                            },
                            modifier = Modifier.fillMaxWidth().height(42.dp),
                            shape = RoundedCornerShape(12.dp)
                        ) {
                            Text(
                                text = if (copiedUpgradeCmd) {
                                    "已复制命令：%s".loc(cmd)
                                } else {
                                    "复制升级命令：%s".loc(cmd)
                                },
                                fontSize = 12.5.sp,
                                fontFamily = FontFamily.Monospace,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                color = colors.textSecondary
                            )
                        }
                    }
                }
            }

            val md = changelog?.trim().orEmpty()
            if (md.isNotEmpty()) {
                Column(
                    modifier = Modifier.fillMaxWidth(),
                    verticalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Text(
                        text = "桌面端更新日志".loc,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = colors.textSecondary,
                        modifier = Modifier.padding(horizontal = 4.dp)
                    )
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(14.dp))
                            .background(colors.surface)
                            .border(0.5.dp, colors.border, RoundedCornerShape(14.dp))
                            .padding(16.dp)
                    ) {
                        MarkdownContentView(content = md)
                    }
                }
            }
        }

        Spacer(modifier = Modifier.height(12.dp))
    }

    if (showConfirmDesktopApply) {
        val confirmDesktopTitle = if (hasMultipleGateways && !targetHostName.isNullOrBlank()) {
            "确认更新并重启「%s」的 Antigravity？".loc(targetHostName)
        } else {
            "确认重启并更新桌面端？".loc
        }
        val confirmDesktopMessage = if (hasMultipleGateways && !targetHostName.isNullOrBlank()) {
            "更新期间「%s」上的 Antigravity 将短暂重启，移动端网关会在重启完成后自动重连。".loc(targetHostName)
        } else {
            "更新期间电脑端 Antigravity 将短暂重启，移动端网关会在重启完成后自动重连。".loc
        }
        AlertDialog(
            onDismissRequest = { showConfirmDesktopApply = false },
            containerColor = colors.surface,
            title = { Text(confirmDesktopTitle, fontSize = 16.sp, fontWeight = FontWeight.Bold) },
            text = {
                Text(
                    confirmDesktopMessage,
                    fontSize = 13.sp,
                    color = colors.textSecondary
                )
            },
            confirmButton = {
                Button(
                    onClick = {
                        showConfirmDesktopApply = false
                        isApplyingDesktop = true
                        desktopErrorMsg = null
                        scope.launch {
                            val (resolved, resolveErr) = resolveTargetRequest(requireIdentityCheck = true)
                            if (resolved == null) {
                                desktopErrorMsg = resolveErr ?: "目标主机地址与网关身份不匹配，已阻止误发升级指令".loc
                                isApplyingDesktop = false
                                return@launch
                            }
                            val (targetBase, targetCtx) = resolved
                            api?.applyDesktopUpdate(
                                baseUrlOverride = targetBase,
                                context = targetCtx
                            )
                                ?.onSuccess { resp ->
                                    if (resp.ok) desktopResultNotice = resp.message ?: "已下发桌面端更新指令".loc
                                    else desktopErrorMsg = resp.error ?: "触发更新失败".loc
                                }
                                ?.onFailure { desktopErrorMsg = it.message }
                            isApplyingDesktop = false
                        }
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = colors.accentOrange)
                ) {
                    Text("确认更新".loc)
                }
            },
            dismissButton = {
                TextButton(onClick = { showConfirmDesktopApply = false }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            }
        )
    }

    if (showConfirmGatewayApply) {
        val confirmGatewayTitle = if (hasMultipleGateways && !targetHostName.isNullOrBlank()) {
            "确认更新并重启「%s」的 mgy 网关？".loc(targetHostName)
        } else {
            "确认更新并重启 mgy 网关？".loc
        }
        val confirmGatewayMessage = if (hasMultipleGateways && !targetHostName.isNullOrBlank()) {
            "「%s」将下载校验最新 mgy 网关并重启，期间手机会短暂断开并自动恢复连接。".loc(targetHostName)
        } else {
            "电脑端将下载校验最新 mgy 网关并重启，期间手机会短暂断开并自动恢复连接。".loc
        }
        AlertDialog(
            onDismissRequest = { showConfirmGatewayApply = false },
            containerColor = colors.surface,
            title = { Text(confirmGatewayTitle, fontSize = 16.sp, fontWeight = FontWeight.Bold) },
            text = {
                Text(
                    confirmGatewayMessage,
                    fontSize = 13.sp,
                    color = colors.textSecondary
                )
            },
            confirmButton = {
                Button(
                    onClick = {
                        showConfirmGatewayApply = false
                        isApplyingGateway = true
                        gatewayErrorMsg = null
                        gatewayResultNotice = null
                        val prevVer = gatewayStatus?.currentVersion.orEmpty()
                        val expectedVer = matchedGatewayStatus?.latestVersion
                        scope.launch {
                            val (resolved, resolveErr) = resolveTargetRequest(requireIdentityCheck = true)
                            if (resolved == null) {
                                isApplyingGateway = false
                                gatewayErrorMsg = resolveErr ?: "目标主机地址与网关身份不匹配，已阻止误发升级指令".loc
                                return@launch
                            }
                            val (targetBase, targetCtx) = resolved
                            api?.applyGatewaySelfUpdate(
                                channel = selectedGatewayChannel,
                                baseUrlOverride = targetBase,
                                context = targetCtx
                            )
                                ?.onSuccess { resp ->
                                    if (resp.ok) {
                                        startPollingGateway(
                                            previousVersion = prevVer,
                                            expectedVersion = expectedVer,
                                            initialTargetBase = targetBase,
                                            initialTargetCtx = targetCtx
                                        )
                                    } else {
                                        isApplyingGateway = false
                                        gatewayErrorMsg = resp.error ?: "触发 mgy 网关更新失败".loc
                                    }
                                }
                                ?.onFailure {
                                    isApplyingGateway = false
                                    gatewayErrorMsg = it.message ?: "触发 mgy 网关更新失败".loc
                                }
                        }
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo)
                ) {
                    Text("确认升级并重启".loc)
                }
            },
            dismissButton = {
                TextButton(onClick = { showConfirmGatewayApply = false }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            }
        )
    }
}

@Composable
private fun HostUpdateVersionRow(
    label: String,
    value: String,
    valueColor: Color,
    bold: Boolean = false
) {
    val colors = AntigravityTheme.colors
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp, vertical = 14.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween
    ) {
        Text(label, fontSize = 14.5.sp, color = colors.textSecondary)
        Text(
            text = value,
            fontSize = 15.sp,
            fontFamily = FontFamily.Monospace,
            fontWeight = if (bold) FontWeight.SemiBold else FontWeight.Medium,
            color = valueColor
        )
    }
}

// endregion

// region 4. WorkspaceSearchTab (Embedded inside CascadeChangesSheet)

enum class WorkspaceSearchMode { CODE, FILES }

@Composable
fun WorkspaceSearchTab(
    cascadeId: String,
    mode: WorkspaceSearchMode,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val scope = rememberCoroutineScope()
    val api = ApiClient.defaultInstance

    var query by remember { mutableStateOf("") }
    var isRegex by remember { mutableStateOf(false) }
    var caseSensitive by remember { mutableStateOf(false) }
    var isSearching by remember { mutableStateOf(false) }
    var codeHits by remember { mutableStateOf<List<CodeSearchHit>>(emptyList()) }
    var fileHits by remember { mutableStateOf<List<FileSearchHit>>(emptyList()) }
    var errorMsg by remember { mutableStateOf<String?>(null) }

    var previewTitle by remember { mutableStateOf<String?>(null) }
    var previewUri by remember { mutableStateOf<String?>(null) }
    var previewContent by remember { mutableStateOf<String?>(null) }
    var previewError by remember { mutableStateOf<String?>(null) }
    var previewHighlightLine by remember { mutableStateOf<Int?>(null) }
    var previewLoading by remember { mutableStateOf(false) }
    var previewShowSource by remember { mutableStateOf(false) }

    fun runSearch() {
        val q = query.trim()
        if (q.isEmpty() || cascadeId.isBlank()) return
        scope.launch {
            isSearching = true
            errorMsg = null
            if (mode == WorkspaceSearchMode.CODE) {
                api?.searchWorkspaceCode(cascadeId, q, isRegex = isRegex, caseSensitive = caseSensitive)
                    ?.onSuccess { codeHits = it }
                    ?.onFailure { errorMsg = it.message }
            } else {
                api?.searchWorkspaceFiles(cascadeId, q)
                    ?.onSuccess { fileHits = it }
                    ?.onFailure { errorMsg = it.message }
            }
            isSearching = false
        }
    }

    fun openPreview(title: String, uri: String, line: Int?) {
        val isMd = com.antigravity.mobile.data.service.FileIconResolver.isMarkdownDocument(title) ||
            com.antigravity.mobile.data.service.FileIconResolver.isMarkdownDocument(uri)
        previewTitle = title
        previewUri = uri
        previewHighlightLine = line
        previewContent = null
        previewError = null
        previewShowSource = !isMd || line != null
        previewLoading = true
        scope.launch {
            api?.fetchFileContent(uri, cascadeId)
                ?.onSuccess { previewContent = it.content }
                ?.onFailure { previewError = "读取文件失败: %s".loc(it.message.orEmpty()) }
            previewLoading = false
        }
    }

    Column(modifier = modifier.fillMaxSize(), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            OutlinedTextField(
                value = query,
                onValueChange = { query = it },
                placeholder = {
                    Text(
                        if (mode == WorkspaceSearchMode.CODE) "输入代码关键字或正则...".loc else "输入文件名关键字...".loc,
                        fontSize = 13.sp
                    )
                },
                singleLine = true,
                modifier = Modifier.weight(1f)
            )
            Button(
                enabled = query.isNotBlank() && !isSearching,
                onClick = { runSearch() },
                shape = RoundedCornerShape(10.dp),
                contentPadding = PaddingValues(horizontal = 14.dp, vertical = 10.dp)
            ) {
                Text("搜索".loc, fontSize = 13.sp)
            }
        }

        if (mode == WorkspaceSearchMode.CODE) {
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                FilterChip(
                    selected = isRegex,
                    onClick = { isRegex = !isRegex },
                    label = { Text("正则 .*".loc, fontSize = 11.5.sp) }
                )
                FilterChip(
                    selected = caseSensitive,
                    onClick = { caseSensitive = !caseSensitive },
                    label = { Text("区分大小写 Aa".loc, fontSize = 11.5.sp) }
                )
            }
        }

        if (isSearching) {
            Row(
                modifier = Modifier.fillMaxWidth().padding(vertical = 20.dp),
                horizontalArrangement = Arrangement.Center,
                verticalAlignment = Alignment.CenterVertically
            ) {
                CircularProgressIndicator(modifier = Modifier.size(18.dp), strokeWidth = 2.dp, color = colors.accentIndigo)
                Spacer(Modifier.width(8.dp))
                Text("正在检索工作区...".loc, fontSize = 13.sp, color = colors.textSecondary)
            }
        } else if (errorMsg != null) {
            Text(errorMsg.orEmpty(), fontSize = 12.5.sp, color = colors.accentRed)
        } else if (mode == WorkspaceSearchMode.CODE) {
            if (codeHits.isEmpty()) {
                Text(
                    text = if (query.isBlank()) "输入关键词检索工作区代码".loc else "未找到匹配的代码片段".loc,
                    fontSize = 13.sp,
                    color = colors.textMuted,
                    modifier = Modifier.padding(top = 12.dp)
                )
            } else {
                LazyColumn(
                    modifier = Modifier.fillMaxWidth().weight(1f),
                    verticalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    items(codeHits, key = { it.stableId }) { hit ->
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(10.dp))
                                .background(colors.surfaceVariant)
                                .clickable { openPreview(hit.relativePath.ifBlank { hit.path }, hit.uri, hit.lineNumber) }
                                .padding(10.dp),
                            verticalArrangement = Arrangement.spacedBy(4.dp)
                        ) {
                            CompositionLocalProvider(androidx.compose.ui.platform.LocalLayoutDirection provides androidx.compose.ui.unit.LayoutDirection.Ltr) {
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    horizontalArrangement = Arrangement.SpaceBetween,
                                    verticalAlignment = Alignment.CenterVertically
                                ) {
                                    Text(
                                        text = hit.relativePath.ifBlank { hit.path },
                                        fontSize = 12.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        fontFamily = FontFamily.Monospace,
                                        color = colors.accentIndigo,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier.weight(1f)
                                    )
                                    Text(
                                        text = "L${hit.lineNumber}",
                                        fontSize = 11.sp,
                                        fontFamily = FontFamily.Monospace,
                                        color = colors.textMuted
                                    )
                                }
                                Text(
                                    text = hit.snippet.trim(),
                                    fontSize = 11.5.sp,
                                    fontFamily = FontFamily.Monospace,
                                    color = colors.textPrimary,
                                    maxLines = 3,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                        }
                    }
                }
            }
        } else {
            if (fileHits.isEmpty()) {
                Text(
                    text = if (query.isBlank()) "输入文件名快速定位文件".loc else "未找到匹配的文件".loc,
                    fontSize = 13.sp,
                    color = colors.textMuted,
                    modifier = Modifier.padding(top = 12.dp)
                )
            } else {
                LazyColumn(
                    modifier = Modifier.fillMaxWidth().weight(1f),
                    verticalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    items(fileHits, key = { it.path.ifBlank { it.uri } }) { hit ->
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(10.dp))
                                .background(colors.surfaceVariant)
                                .clickable(enabled = !hit.isDirectory) {
                                    openPreview(hit.relativePath.ifBlank { hit.path }, hit.uri, null)
                                }
                                .padding(horizontal = 12.dp, vertical = 10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            Icon(
                                imageVector = if (hit.isDirectory) Icons.Default.Folder else Icons.Default.Description,
                                contentDescription = null,
                                tint = if (hit.isDirectory) colors.accentOrange else colors.accentIndigo,
                                modifier = Modifier.size(16.dp)
                            )
                            CompositionLocalProvider(androidx.compose.ui.platform.LocalLayoutDirection provides androidx.compose.ui.unit.LayoutDirection.Ltr) {
                                Text(
                                    text = hit.relativePath.ifBlank { hit.path },
                                    fontSize = 12.5.sp,
                                    fontFamily = FontFamily.Monospace,
                                    color = colors.textPrimary,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f)
                                )
                            }
                        }
                    }
                }
            }
        }
    }

    previewTitle?.let { title ->
        val isMdPreview = com.antigravity.mobile.data.service.FileIconResolver.isMarkdownDocument(title) ||
            com.antigravity.mobile.data.service.FileIconResolver.isMarkdownDocument(previewUri.orEmpty())
        AlertDialog(
            onDismissRequest = { previewTitle = null },
            containerColor = colors.surface,
            title = {
                Text(title, fontSize = 14.5.sp, fontWeight = FontWeight.Bold, fontFamily = FontFamily.Monospace, maxLines = 2, overflow = TextOverflow.Ellipsis)
            },
            text = {
                if (previewLoading) {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp, color = colors.accentIndigo)
                        Text("正在加载文件...".loc, fontSize = 13.sp)
                    }
                } else if (previewError != null) {
                    Text(
                        text = previewError.orEmpty(),
                        fontSize = 13.sp,
                        color = colors.accentRed
                    )
                } else if (isMdPreview && !previewShowSource) {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .heightIn(max = 420.dp)
                            .verticalScroll(rememberScrollState())
                    ) {
                        MarkdownContentView(
                            content = previewContent.orEmpty(),
                            selectable = true,
                            blockSpacing = 8.dp
                        )
                    }
                } else {
                    val lines = (previewContent ?: "").lines()
                    val targetLine = previewHighlightLine
                    val startIdx = if (targetLine != null && lines.size > 160) (targetLine - 40).coerceAtLeast(0) else 0
                    val endIdx = (startIdx + 240).coerceAtMost(lines.size)
                    CompositionLocalProvider(androidx.compose.ui.platform.LocalLayoutDirection provides androidx.compose.ui.unit.LayoutDirection.Ltr) {
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .heightIn(max = 380.dp)
                                .verticalScroll(rememberScrollState())
                                .horizontalScroll(rememberScrollState()),
                            verticalArrangement = Arrangement.spacedBy(2.dp)
                        ) {
                            for (i in startIdx until endIdx) {
                                val lineNo = i + 1
                                val isHit = targetLine == lineNo
                                Text(
                                    text = "${lineNo.toString().padStart(4)}  ${lines[i]}",
                                    fontSize = 11.sp,
                                    fontFamily = FontFamily.Monospace,
                                    color = if (isHit) colors.accentOrange else colors.textPrimary,
                                    fontWeight = if (isHit) FontWeight.Bold else FontWeight.Normal,
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .background(if (isHit) colors.accentOrange.copy(alpha = 0.16f) else Color.Transparent)
                                )
                            }
                        }
                    }
                }
            },
            dismissButton = if (isMdPreview && !previewLoading && previewError == null) {
                {
                    TextButton(onClick = { previewShowSource = !previewShowSource }) {
                        Text(
                            text = if (previewShowSource) "文档详情".loc else "查看源码".loc,
                            color = colors.textSecondary
                        )
                    }
                }
            } else {
                null
            },
            confirmButton = {
                TextButton(onClick = { previewTitle = null }) {
                    Text("关闭".loc, color = colors.accentIndigo)
                }
            }
        )
    }
}

// endregion

// region 5. ArtifactSnapshotsDialog

@Composable
fun ArtifactSnapshotsDialog(
    snapshots: List<ArtifactSnapshotItem>,
    onSelectSnapshot: (ArtifactSnapshotItem) -> Unit,
    onDismiss: () -> Unit
) {
    val colors = AntigravityTheme.colors
    var selectedIdx by remember(snapshots) { mutableIntStateOf((snapshots.size - 1).coerceAtLeast(0)) }
    val current = snapshots.getOrNull(selectedIdx)

    AlertDialog(
        onDismissRequest = onDismiss,
        containerColor = colors.surface,
        title = {
            Text("历史版本快照 (%d)".loc(snapshots.size), fontSize = 16.sp, fontWeight = FontWeight.Bold)
        },
        text = {
            Column(
                modifier = Modifier.fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    snapshots.forEachIndexed { idx, snap ->
                        val selected = idx == selectedIdx
                        FilterChip(
                            selected = selected,
                            onClick = { selectedIdx = idx },
                            label = { Text("v${idx + 1}", fontSize = 12.sp) }
                        )
                    }
                }
                if (current != null) {
                    current.lastEdited?.takeIf { it.isNotBlank() }?.let {
                        Text(it, fontSize = 11.sp, fontFamily = FontFamily.Monospace, color = colors.textMuted)
                    }
                    current.summary?.takeIf { it.isNotBlank() }?.let {
                        Text(it, fontSize = 12.sp, color = colors.textSecondary)
                    }
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .heightIn(max = 300.dp)
                            .clip(RoundedCornerShape(10.dp))
                            .background(colors.background)
                            .padding(10.dp)
                            .verticalScroll(rememberScrollState())
                    ) {
                        MarkdownContentView(content = current.content)
                    }
                }
            }
        },
        confirmButton = {
            if (current != null) {
                TextButton(onClick = { onSelectSnapshot(current); onDismiss() }) {
                    Text("在当前视图查看".loc, color = colors.accentIndigo, fontWeight = FontWeight.SemiBold)
                }
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) {
                Text("关闭".loc, color = colors.textSecondary)
            }
        }
    )
}

// endregion

// region 6. RemoteSshSection (Embedded inside NewConversationSheet)

@Composable
fun RemoteSshSection(
    onConnected: () -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val scope = rememberCoroutineScope()
    val api = ApiClient.defaultInstance

    var remotes by remember { mutableStateOf<List<RemoteHostDescriptor>>(emptyList()) }
    var connectedIds by remember { mutableStateOf<Set<String>>(emptySet()) }
    var isLoading by remember { mutableStateOf(false) }
    var activeJob by remember { mutableStateOf<RemoteConnectJob?>(null) }
    var promptInput by remember { mutableStateOf("") }
    var showAddHostDialog by remember { mutableStateOf(false) }
    var newName by remember { mutableStateOf("") }
    var newHost by remember { mutableStateOf("") }
    var newUser by remember { mutableStateOf("") }
    var newPort by remember { mutableStateOf("22") }
    var statusNotice by remember { mutableStateOf<String?>(null) }
    var statusIsError by remember { mutableStateOf(false) }
    var remoteSkills by remember { mutableStateOf<RemoteSkillsListResponse?>(null) }
    var remotePlugins by remember { mutableStateOf<RemotePluginsListResponse?>(null) }
    var showCloudSkillsDialog by remember { mutableStateOf(false) }
    var showCloudPluginsDialog by remember { mutableStateOf(false) }
    var cloudActionBusy by remember { mutableStateOf(false) }

    fun refreshCloudExtras() {
        scope.launch {
            api?.fetchRemoteSkills()?.onSuccess { resp ->
                if (resp.unsupported != true && resp.supported == true) remoteSkills = resp else remoteSkills = null
            }
            api?.fetchRemotePlugins()?.onSuccess { resp ->
                if (resp.unsupported != true && resp.supported == true) remotePlugins = resp else remotePlugins = null
            }
        }
    }

    fun refreshRemotes() {
        scope.launch {
            isLoading = true
            api?.fetchRemotes()?.onSuccess { resp ->
                remotes = resp.remotes
                val ids = HashSet<String>()
                resp.connected.forEach { c ->
                    ids.add(c.stableId)
                    c.remoteId?.takeIf { it.isNotBlank() }?.let { ids.add(it) }
                    c.effectiveMultiHopRaw?.takeIf { it.isNotBlank() }?.let { ids.add(it) }
                    c.name?.takeIf { it.isNotBlank() }?.let { ids.add(it) }
                }
                connectedIds = ids
                when {
                    !resp.ok && !resp.error.isNullOrBlank() -> {
                        statusNotice = resp.error
                        statusIsError = true
                    }
                    !resp.connectedError.isNullOrBlank() -> {
                        statusNotice = resp.connectedError
                        statusIsError = true
                    }
                    statusIsError -> {
                        statusNotice = null
                        statusIsError = false
                    }
                }
            }?.onFailure { err ->
                statusNotice = err.message?.takeIf { it.isNotBlank() }
                statusIsError = true
            }
            isLoading = false
        }
    }

    LaunchedEffect(Unit) {
        refreshRemotes()
        refreshCloudExtras()
    }

    // Poll active SSH connection job while connecting/prompt
    LaunchedEffect(activeJob?.jobId) {
        val jid = activeJob?.jobId ?: return@LaunchedEffect
        while (isActive) {
            val cur = activeJob ?: break
            if (cur.done || cur.status == "connected" || cur.status == "error") break
            delay(900)
            api?.fetchRemoteConnectStatus(jid)?.onSuccess { resp ->
                resp.job?.let { updated ->
                    activeJob = updated
                    if (updated.status == "connected") {
                        statusNotice = "已连接远程主机：%s".loc(updated.name ?: updated.remoteId.orEmpty())
                        statusIsError = false
                        refreshRemotes()
                        onConnected()
                    }
                }
            }
        }
    }

    Column(
        modifier = modifier
            .fillMaxWidth()
            .padding(top = 12.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(horizontal = 4.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically
        ) {
            Text(
                text = "SSH 远端主机".loc,
                fontSize = 13.sp,
                fontWeight = FontWeight.SemiBold,
                color = colors.textSecondary
            )
            TextButton(
                onClick = { showAddHostDialog = true },
                contentPadding = PaddingValues(horizontal = 8.dp, vertical = 2.dp)
            ) {
                Text("+ 添加主机".loc, fontSize = 12.sp, color = colors.accentIndigo)
            }
        }

        statusNotice?.let {
            Text(
                it,
                fontSize = 12.sp,
                color = if (statusIsError) colors.accentOrange else colors.accentGreen,
                modifier = Modifier.padding(horizontal = 4.dp)
            )
        }

        if (isLoading && remotes.isEmpty()) {
            Row(
                modifier = Modifier.fillMaxWidth().padding(vertical = 8.dp),
                horizontalArrangement = Arrangement.Center
            ) {
                CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp, color = colors.accentIndigo)
            }
        } else if (remotes.isEmpty()) {
            Text(
                text = "暂未配置 SSH 远端主机，可点击「+ 添加主机」连接远端工作区。".loc,
                fontSize = 12.sp,
                color = colors.textMuted,
                modifier = Modifier.padding(horizontal = 4.dp)
            )
        } else {
            remotes.forEach { remote ->
                val isConnected = connectedIds.contains(remote.stableId) ||
                    (remote.remoteId?.let { connectedIds.contains(it) } == true) ||
                    (remote.effectiveMultiHopRaw?.let { connectedIds.contains(it) } == true) ||
                    (remote.name?.let { connectedIds.contains(it) } == true)
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(12.dp))
                        .background(colors.surfaceVariant)
                        .clickable {
                            val hop = remote.remoteMultiHop?.hops?.firstOrNull()
                            scope.launch {
                                api?.connectRemoteHost(
                                    name = remote.displayName,
                                    host = hop?.host,
                                    user = hop?.user,
                                    port = hop?.port,
                                    remoteId = remote.remoteId,
                                    remoteMultiHop = remote.effectiveMultiHopRaw
                                )?.onSuccess { resp ->
                                    activeJob = resp.job
                                }?.onFailure { err ->
                                    statusNotice = "连接失败: %s".loc(err.message.orEmpty())
                                    statusIsError = true
                                }
                            }
                        }
                        .padding(horizontal = 12.dp, vertical = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    Box(
                        modifier = Modifier
                            .size(36.dp)
                            .clip(CircleShape)
                            .background((if (isConnected) colors.accentGreen else colors.accentBlue).copy(alpha = 0.14f)),
                        contentAlignment = Alignment.Center
                    ) {
                        Icon(
                            imageVector = Icons.Default.Terminal,
                            contentDescription = null,
                            tint = if (isConnected) colors.accentGreen else colors.accentBlue,
                            modifier = Modifier.size(18.dp)
                        )
                    }
                    Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                        Text(
                            text = remote.displayName,
                            fontSize = 14.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = colors.textPrimary,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                        if (remote.hostSummary.isNotBlank()) {
                            Text(
                                text = remote.hostSummary,
                                fontSize = 11.sp,
                                fontFamily = FontFamily.Monospace,
                                color = colors.textSecondary,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    }
                    if (isConnected) {
                        TextButton(
                            onClick = {
                                scope.launch {
                                    api?.disconnectRemoteHost(remote.remoteId ?: remote.stableId, remote.name)
                                    refreshRemotes()
                                }
                            },
                            contentPadding = PaddingValues(horizontal = 8.dp, vertical = 2.dp)
                        ) {
                            Text("断开".loc, fontSize = 11.5.sp, color = colors.accentOrange)
                        }
                    } else {
                        Text("连接".loc, fontSize = 12.sp, fontWeight = FontWeight.Medium, color = colors.accentIndigo)
                    }
                }
            }
        }

        val cloudSkillsReady = remoteSkills != null
        val cloudPluginsReady = remotePlugins != null
        if (cloudSkillsReady || cloudPluginsReady) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = 4.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                if (cloudSkillsReady) {
                    OutlinedButton(
                        enabled = !cloudActionBusy,
                        onClick = { showCloudSkillsDialog = true },
                        contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                        modifier = Modifier.weight(1f).heightIn(min = 34.dp)
                    ) {
                        Text("上传本地 Skill".loc, fontSize = 11.5.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    }
                }
                if (cloudPluginsReady) {
                    val defName = remotePlugins?.plugins?.firstOrNull { it.isDefault == true }?.resolvedTitle
                    OutlinedButton(
                        enabled = !cloudActionBusy,
                        onClick = { showCloudPluginsDialog = true },
                        contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                        modifier = Modifier.weight(1f).heightIn(min = 34.dp)
                    ) {
                        Text(
                            text = if (!defName.isNullOrBlank()) "默认云插件: %s".loc(defName) else "云端默认插件".loc,
                            fontSize = 11.5.sp,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }
            }
        }
    }

    if (showCloudSkillsDialog) {
        val candidates = remoteSkills?.localSkills.orEmpty()
        AlertDialog(
            onDismissRequest = { showCloudSkillsDialog = false },
            containerColor = colors.surface,
            title = { Text("上传本地 Skill 到云端".loc, fontSize = 16.sp, fontWeight = FontWeight.Bold) },
            text = {
                if (candidates.isEmpty()) {
                    Text("未检测到可上传的本地 Skill。".loc, fontSize = 13.sp, color = colors.textSecondary)
                } else {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .heightIn(max = 320.dp)
                            .verticalScroll(rememberScrollState()),
                        verticalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        candidates.forEach { sk ->
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(10.dp))
                                    .background(colors.surfaceVariant)
                                    .clickable(enabled = !cloudActionBusy) {
                                        showCloudSkillsDialog = false
                                        cloudActionBusy = true
                                        scope.launch {
                                            api?.uploadRemoteSkill(skillPath = sk.path, name = sk.name)?.onSuccess { res ->
                                                val ok = res.ok == true
                                                statusNotice = if (ok) "已上传 Skill：%s".loc(sk.name) else (res.error ?: "上传失败".loc)
                                                statusIsError = !ok
                                                refreshCloudExtras()
                                            }?.onFailure { err ->
                                                statusNotice = err.message ?: "上传失败".loc
                                                statusIsError = true
                                            }
                                            cloudActionBusy = false
                                        }
                                    }
                                    .padding(horizontal = 12.dp, vertical = 10.dp),
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Column(modifier = Modifier.weight(1f)) {
                                    Text(sk.name, fontSize = 13.5.sp, fontWeight = FontWeight.SemiBold, color = colors.textPrimary)
                                    if (sk.scope.isNotBlank()) {
                                        Text(sk.scope, fontSize = 11.sp, color = colors.textSecondary)
                                    }
                                }
                                Text("上传".loc, fontSize = 12.sp, color = colors.accentIndigo, fontWeight = FontWeight.Medium)
                            }
                        }
                    }
                }
            },
            confirmButton = {
                TextButton(onClick = { showCloudSkillsDialog = false }) {
                    Text("关闭".loc, color = colors.textSecondary)
                }
            }
        )
    }

    if (showCloudPluginsDialog) {
        val plugins = remotePlugins?.plugins.orEmpty()
        AlertDialog(
            onDismissRequest = { showCloudPluginsDialog = false },
            containerColor = colors.surface,
            title = { Text("云端默认远程插件".loc, fontSize = 16.sp, fontWeight = FontWeight.Bold) },
            text = {
                if (plugins.isEmpty()) {
                    Text("暂无已连接的云端远程插件。".loc, fontSize = 13.sp, color = colors.textSecondary)
                } else {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .heightIn(max = 320.dp)
                            .verticalScroll(rememberScrollState()),
                        verticalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        plugins.forEach { pl ->
                            val isDef = pl.isDefault == true
                            val pid = pl.resolvedId
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(10.dp))
                                    .background(colors.surfaceVariant)
                                    .clickable(enabled = !cloudActionBusy && pid.isNotBlank()) {
                                        showCloudPluginsDialog = false
                                        cloudActionBusy = true
                                        scope.launch {
                                            api?.setDefaultRemotePlugin(pid)?.onSuccess { res ->
                                                val ok = res.ok == true
                                                statusNotice = if (ok) "已设为默认远程插件：%s".loc(pl.resolvedTitle) else (res.error ?: "设置失败".loc)
                                                statusIsError = !ok
                                                refreshCloudExtras()
                                            }?.onFailure { err ->
                                                statusNotice = err.message ?: "设置失败".loc
                                                statusIsError = true
                                            }
                                            cloudActionBusy = false
                                        }
                                    }
                                    .padding(horizontal = 12.dp, vertical = 10.dp),
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Text(
                                    text = pl.resolvedTitle,
                                    fontSize = 13.5.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = colors.textPrimary,
                                    modifier = Modifier.weight(1f)
                                )
                                Text(
                                    text = if (isDef) "默认".loc else "设为默认".loc,
                                    fontSize = 12.sp,
                                    color = if (isDef) colors.accentGreen else colors.accentIndigo,
                                    fontWeight = FontWeight.Medium
                                )
                            }
                        }
                    }
                }
            },
            confirmButton = {
                TextButton(onClick = { showCloudPluginsDialog = false }) {
                    Text("关闭".loc, color = colors.textSecondary)
                }
            }
        )
    }

    // Active SSH Connect / Interactive Prompt Dialog
    activeJob?.let { job ->
        AlertDialog(
            onDismissRequest = { if (job.done || job.status == "error" || job.status == "connected") activeJob = null },
            containerColor = colors.surface,
            title = {
                Text(
                    text = "SSH 连接 · %s".loc(job.name ?: job.remoteId.orEmpty()),
                    fontSize = 16.sp,
                    fontWeight = FontWeight.Bold
                )
            },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    when (job.status) {
                        "prompt" -> {
                            Text(
                                text = job.prompt?.message?.ifBlank { "请输入认证信息".loc } ?: "请输入认证信息".loc,
                                fontSize = 13.sp,
                                color = colors.textPrimary
                            )
                            OutlinedTextField(
                                value = promptInput,
                                onValueChange = { promptInput = it },
                                singleLine = true,
                                visualTransformation = if (job.prompt?.isSecret == true) PasswordVisualTransformation() else VisualTransformation.None,
                                placeholder = { Text(if (job.prompt?.isSecret == true) "密码 / 密钥口令".loc else "输入回复...".loc) },
                                modifier = Modifier.fillMaxWidth()
                            )
                        }
                        "connected" -> {
                            Text("连接成功，工作区已同步。".loc, fontSize = 13.sp, color = colors.accentGreen)
                        }
                        "error" -> {
                            Text(job.error ?: "SSH 连接失败".loc, fontSize = 13.sp, color = colors.accentRed)
                        }
                        else -> {
                            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp, color = colors.accentIndigo)
                                Text(job.message?.ifBlank { "正在建立 SSH 隧道...".loc } ?: "正在建立 SSH 隧道...".loc, fontSize = 13.sp)
                            }
                        }
                    }
                }
            },
            confirmButton = {
                if (job.status == "prompt") {
                    Button(
                        onClick = {
                            val ans = promptInput
                            promptInput = ""
                            scope.launch {
                                api?.respondRemotePrompt(job.jobId, ans)
                                activeJob = job.copy(status = "connecting", message = "正在校验...".loc)
                            }
                        }
                    ) {
                        Text(
                            when (L10n.currentLang) {
                                L10n.AppLang.ZH, L10n.AppLang.ZH_HANT -> "提交"
                                L10n.AppLang.JA -> "送信"
                                L10n.AppLang.TR -> "Gönder"
                                L10n.AppLang.VI -> "Gửi"
                                L10n.AppLang.KO -> "제출"
                                L10n.AppLang.PT_BR -> "Enviar"
                                L10n.AppLang.RU -> "Отправить"
                                L10n.AppLang.ES -> "Enviar"
                                L10n.AppLang.DE -> "Senden"
                                L10n.AppLang.FR -> "Envoyer"
                                L10n.AppLang.ID -> "Kirim"
                                L10n.AppLang.TH -> "ส่ง"
                                L10n.AppLang.IT -> "Invia"
                                L10n.AppLang.PL -> "Wyślij"
                                L10n.AppLang.AR -> "إرسال"
                                L10n.AppLang.UK -> "Надіслати"
                                L10n.AppLang.HE -> "שליחה"
                                L10n.AppLang.MS -> "Hantar"
                                L10n.AppLang.EN -> "Submit"
                            }
                        )
                    }
                } else {
                    TextButton(onClick = { activeJob = null }) {
                        Text("关闭".loc, color = colors.accentIndigo)
                    }
                }
            },
            dismissButton = {
                if (job.status == "prompt") {
                    TextButton(onClick = { activeJob = null }) {
                        Text("取消".loc, color = colors.textSecondary)
                    }
                }
            }
        )
    }

    // Add SSH Host Dialog
    if (showAddHostDialog) {
        AlertDialog(
            onDismissRequest = { showAddHostDialog = false },
            containerColor = colors.surface,
            title = { Text("添加 SSH 远端主机".loc, fontSize = 16.sp, fontWeight = FontWeight.Bold) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(value = newName, onValueChange = { newName = it }, label = { Text("主机名称".loc) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                    OutlinedTextField(value = newHost, onValueChange = { newHost = it }, label = { Text("主机地址 (IP / 域名)".loc) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        OutlinedTextField(value = newUser, onValueChange = { newUser = it }, label = { Text("用户名".loc) }, singleLine = true, modifier = Modifier.weight(1f))
                        OutlinedTextField(value = newPort, onValueChange = { newPort = it }, label = { Text("端口".loc) }, singleLine = true, modifier = Modifier.width(90.dp))
                    }
                }
            },
            confirmButton = {
                Button(
                    enabled = newHost.isNotBlank(),
                    onClick = {
                        val h = newHost.trim()
                        val n = newName.trim().ifBlank { h }
                        val u = newUser.trim().ifBlank { null }
                        val p = newPort.trim().toIntOrNull() ?: 22
                        showAddHostDialog = false
                        newName = ""; newHost = ""; newUser = ""; newPort = "22"
                        scope.launch {
                            api?.saveRemoteHost(n, h, u, p)?.onSuccess {
                                statusIsError = false
                                refreshRemotes()
                            }?.onFailure { err ->
                                statusNotice = err.message?.takeIf { it.isNotBlank() }
                                statusIsError = true
                            }
                        }
                    }
                ) { Text("保存".loc) }
            },
            dismissButton = {
                TextButton(onClick = { showAddHostDialog = false }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            }
        )
    }
}

// endregion
