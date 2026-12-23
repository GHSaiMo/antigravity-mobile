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
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.antigravity.mobile.data.model.*
import com.antigravity.mobile.data.service.*
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.InAppBrowserUtils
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
    cascadeId: String? = null,
    initialUrl: String? = null,
    initialTabId: String? = null,
    onDismiss: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val api = ApiClient.defaultInstance
    val effectiveCascadeId = remember(cascadeId) { sanitizeBrowserCascadeId(cascadeId) }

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
    var emptyReasonMessage by remember { mutableStateOf<String?>(null) }
    var showTabMenu by remember { mutableStateOf(false) }

    suspend fun pullSingleFrame(sid: String, tid: String) {
        api?.fetchBrowserFrame(sid, tid, cascadeId = effectiveCascadeId)?.onSuccess { resp ->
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
        val res = api?.takeoverBrowserTab(sid, tid, cascadeId = effectiveCascadeId, leaseSeconds = 90)?.getOrNull()
        val tok = res?.controlToken?.takeIf { it.isNotBlank() }
        if (tok != null) {
            controlToken = tok
            statusNotice = "已接管内置浏览器控制权".loc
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
            cascadeId = effectiveCascadeId,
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
        emptyReasonMessage = null
        statusNotice = null
        val prevSid = sessionId
        val prevTid = activeTab?.tabId
        if (!prevTid.isNullOrBlank() && targetTabId != null && targetTabId != prevTid) {
            frameBitmap = null
        }
        if (!prevSid.isNullOrBlank() && !prevTid.isNullOrBlank()) {
            controlToken?.let { api.releaseBrowserControl(prevSid, prevTid, it, cascadeId = effectiveCascadeId) }
            api.closeBrowserView(prevSid, prevTid)
        }
        controlToken = null
        sessionId = null

        if (effectiveCascadeId == null) {
            frameBitmap = null
            emptyReasonMessage = "请先进入一个具体对话，再接管该对话的内置浏览器标签页".loc
            isLoading = false
            return
        }

        val tabsResult = api.fetchBrowserTabs(cascadeId = effectiveCascadeId)
        val tabsRes = tabsResult.getOrElse { err ->
            errorMessage = err.message ?: "无法打开远程浏览器视图".loc
            isLoading = false
            return
        }
        if (tabsRes.needsConversation) {
            frameBitmap = null
            emptyReasonMessage = "请先进入一个具体对话，再接管该对话的内置浏览器标签页".loc
            isLoading = false
            return
        }
        tabs = tabsRes.tabs
        if (tabs.isEmpty()) {
            frameBitmap = null
            emptyReasonMessage = if (tabsRes.hasBrowserHost) {
                "当前对话暂无可接管的内置浏览器标签页，请先让 Agent 在 Antigravity 内置浏览器中打开网页（不支持系统 Chrome/Safari）".loc
            } else {
                "桌面端尚未启用内置浏览器远程流（需保持 Antigravity 窗口开启，且账号已开通远程浏览器流功能）".loc
            }
            isLoading = false
            return
        }
        val chosenId = targetTabId?.takeIf { it.isNotBlank() }
            ?: tabs.firstOrNull { it.active == true }?.tabId
            ?: tabs.firstOrNull()?.tabId
        val openRes = api.openBrowserView(cascadeId = effectiveCascadeId, tabId = chosenId, leaseSeconds = 60).getOrElse { err ->
            errorMessage = err.message ?: "无法打开远程浏览器视图".loc
            isLoading = false
            return
        }
        if (!openRes.ok || openRes.sessionId.isNullOrBlank()) {
            errorMessage = openRes.error ?: "内置浏览器未启动或无可用标签页".loc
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
                            runCatching { api?.releaseBrowserControl(sid, tid, tok, cascadeId = effectiveCascadeId) }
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
                    val isRtl = LocalLayoutDirection.current == LayoutDirection.Rtl
                    Box(modifier = Modifier.weight(1f)) {
                        CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
                            OutlinedTextField(
                                value = urlInput,
                                onValueChange = { urlInput = it },
                                singleLine = true,
                                placeholder = { Text("https://...", fontSize = 12.sp) },
                                textStyle = LocalTextStyle.current.copy(fontSize = 12.sp, fontFamily = FontFamily.Monospace),
                                modifier = Modifier.fillMaxWidth().height(46.dp)
                            )
                        }
                    }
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
                        Icon(
                            Icons.Default.PlayArrow,
                            contentDescription = "跳转".loc,
                            tint = colors.accentIndigo,
                            modifier = Modifier.graphicsLayer { scaleX = if (isRtl) -1f else 1f }
                        )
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
                            maxLines = 4,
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
                            Text("正在连接内置浏览器画面...".loc, color = Color.White.copy(alpha = 0.8f), fontSize = 13.sp)
                        }
                    } else if (bmp != null) {
                        Image(
                            bitmap = bmp,
                            contentDescription = "内置浏览器实时画面".loc,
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
                        Column(
                            modifier = Modifier.padding(horizontal = 24.dp),
                            horizontalAlignment = Alignment.CenterHorizontally,
                            verticalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            Text(
                                text = emptyReasonMessage ?: errorMessage ?: "暂无浏览器画面".loc,
                                color = Color.White.copy(alpha = 0.85f),
                                fontSize = 13.sp,
                                textAlign = TextAlign.Center,
                                lineHeight = 19.sp
                            )
                            if (effectiveCascadeId != null) {
                                OutlinedButton(onClick = { scope.launch { openTab(activeTab?.tabId) } }) {
                                    Text("重新连接".loc, color = Color.White)
                                }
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
                                            api?.releaseBrowserControl(sid, tid, tok, cascadeId = effectiveCascadeId)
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
    cascadeId: String? = null,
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
    val hasBrowserCascade = remember(cascadeId) { sanitizeBrowserCascadeId(cascadeId) != null }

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
                        text = if (hasBrowserCascade) {
                            "该认证使用电脑本机回调地址 (127.0.0.1 / localhost)。推荐直接在内置浏览器接管完成登录，或在手机浏览器登录后将回调链接粘贴回此处转发给电脑端。".loc
                        } else {
                            "该认证使用电脑本机回调地址 (127.0.0.1 / localhost)。请在手机浏览器登录后，将回调链接粘贴回此处转发给电脑端。".loc
                        },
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

                val hasValidHttpAuthUrl = InAppBrowserUtils.isSafeBrowserUrl(authUrl)
                if (hasValidHttpAuthUrl) {
                    if (startResponse.isLoopbackCallback && hasBrowserCascade) {
                        Button(
                            onClick = { showHostBrowser = true },
                            modifier = Modifier.fillMaxWidth(),
                            shape = RoundedCornerShape(10.dp)
                        ) {
                            Text("在内置浏览器直接接管登录".loc, fontSize = 13.sp)
                        }
                        OutlinedButton(
                            onClick = {
                                if (InAppBrowserUtils.isSafeBrowserUrl(authUrl)) {
                                    runCatching { uriHandler.openUri(authUrl.trim()) }
                                }
                            },
                            modifier = Modifier.fillMaxWidth(),
                            shape = RoundedCornerShape(10.dp)
                        ) {
                            Text("在手机系统浏览器打开".loc, fontSize = 13.sp)
                        }
                    } else {
                        Button(
                            onClick = {
                                if (InAppBrowserUtils.isSafeBrowserUrl(authUrl)) {
                                    runCatching { uriHandler.openUri(authUrl.trim()) }
                                }
                            },
                            modifier = Modifier.fillMaxWidth(),
                            shape = RoundedCornerShape(10.dp)
                        ) {
                            Text("在手机系统浏览器打开".loc, fontSize = 13.sp)
                        }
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
                    CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
                        OutlinedTextField(
                            value = callbackUrlInput,
                            onValueChange = { callbackUrlInput = it },
                            placeholder = { Text("http://127.0.0.1:.../callback?code=...", fontSize = 11.5.sp) },
                            singleLine = true,
                            modifier = Modifier.fillMaxWidth()
                        )
                    }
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
            cascadeId = cascadeId,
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

