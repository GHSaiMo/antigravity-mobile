package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import android.annotation.SuppressLint
import android.os.Handler
import android.os.Looper
import android.net.Uri
import android.util.LruCache
import android.webkit.JavascriptInterface
import android.webkit.RenderProcessGoneDetail
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import android.view.ViewGroup
import android.widget.FrameLayout
import com.antigravity.mobile.data.service.DiagnosticLogStore
import com.antigravity.mobile.ui.util.WebViewSafety
import java.io.ByteArrayInputStream
import androidx.compose.animation.animateContentSize
import androidx.compose.animation.core.spring
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.antigravity.mobile.data.model.FileContentResponse
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.data.service.callMcpAppTool
import com.antigravity.mobile.data.service.getMcpAppResource
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.AppColors
import com.antigravity.mobile.ui.util.rememberHaptic
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.Json
import okhttp3.OkHttpClient
import okhttp3.Request
import org.json.JSONObject

data class AgentEmbedMcpContext(
    val serverName: String = "",
    val toolName: String = "",
    val toolInput: String = "",
    val toolResult: String = ""
) {
    val isEmpty: Boolean
        get() = serverName.isBlank() && toolName.isBlank() && toolInput.isBlank() && toolResult.isBlank()
}

/**
 * In-memory cache for loaded Agent Embed HTML content.
 */
object AgentEmbedCache {
    private val cache = LruCache<String, String>(100)
    private val mcpContextCache = LruCache<String, AgentEmbedMcpContext>(100)

    fun cacheKey(src: String, cascadeId: String? = null): String {
        val cid = cascadeId?.trim().orEmpty()
        return "$cid|$src"
    }

    fun get(src: String, cascadeId: String? = null): String? = cache.get(cacheKey(src, cascadeId))
    fun put(src: String, content: String, cascadeId: String? = null) {
        cache.put(cacheKey(src, cascadeId), content)
    }
    fun getMcpContext(src: String, cascadeId: String? = null): AgentEmbedMcpContext? =
        mcpContextCache.get(cacheKey(src, cascadeId))
    fun putMcpContext(src: String, ctx: AgentEmbedMcpContext?, cascadeId: String? = null) {
        val key = cacheKey(src, cascadeId)
        if (ctx != null && !ctx.isEmpty) {
            mcpContextCache.put(key, ctx)
        } else {
            mcpContextCache.remove(key)
        }
    }
    fun remove(src: String, cascadeId: String? = null) {
        val key = cacheKey(src, cascadeId)
        cache.remove(key)
        mcpContextCache.remove(key)
    }
    fun clear() {
        cache.evictAll()
        mcpContextCache.evictAll()
    }
}

/**
 * Shared client for the no-[ApiClient] fallback path, so repeated loads reuse one connection pool
 * and dispatcher instead of building a new [OkHttpClient] per card.
 */
private val fallbackHttpClient: OkHttpClient by lazy {
    com.antigravity.mobile.data.service.SharedOkHttpClient.root
}

internal fun resolveAgentEmbedDefaultTitle(src: String, fallback: String): String {
    val clean = src.trim('`', '"', '\'', '(', ')', '[', ']', '<', '>')
        .substringBefore('#')
        .substringBefore('?')
        .replace('\\', '/')
    val rawFileName = clean.substringAfterLast('/')
    val fileName = try {
        java.net.URLDecoder.decode(rawFileName.replace("+", "%2B"), "UTF-8")
    } catch (_: Exception) {
        rawFileName
    }
    val nameWithoutExt = fileName.substringBeforeLast('.')
    return if (nameWithoutExt.isNotBlank() && nameWithoutExt != "interactive_preview" && nameWithoutExt != "widget") {
        nameWithoutExt
    } else {
        fallback
    }
}

/**
 * 1:1 Jetpack Compose implementation of iOS AgentEmbedView.swift.
 * Displays interactive, embedded HTML cards generated by agents (Generative UI).
 */
@Composable
fun AgentEmbedView(
    src: String,
    colors: AppColors = AntigravityTheme.colors,
    urlResolver: ((String) -> String)? = null,
    isGlobalSurface: Boolean = false,
    modifier: Modifier = Modifier
) {
    var htmlContent by remember { mutableStateOf<String?>(null) }
    var mcpContext by remember { mutableStateOf<AgentEmbedMcpContext?>(null) }
    var isLoading by remember { mutableStateOf(false) }
    var errorMessage by remember { mutableStateOf<String?>(null) }
    var detectedTitle by remember { mutableStateOf<String?>(null) }
    var embedHeightDp by remember { mutableStateOf(340.dp) }
    var isFullscreen by remember { mutableStateOf(false) }
    var reloadTrigger by remember { mutableStateOf(0) }

    val haptic = rememberHaptic()
    val isDark = colors.isDark
    val context = LocalContext.current
    val hostCascadeId = LocalCurrentCascadeId.current.orEmpty()
    val addQuoteFromEmbed = LocalAddQuoteFromEmbed.current

    val defaultTitle = remember(src) {
        resolveAgentEmbedDefaultTitle(src, "交互预览".loc)
    }

    LaunchedEffect(src, hostCascadeId, reloadTrigger) {
        val cached = AgentEmbedCache.get(src, hostCascadeId)
        if (cached != null) {
            htmlContent = cached
            mcpContext = AgentEmbedCache.getMcpContext(src, hostCascadeId)
            errorMessage = null
            return@LaunchedEffect
        }

        isLoading = true
        errorMessage = null

        // Try primary ApiClient instance first
        val clientInstance = ApiClient.defaultInstance
        if (clientInstance != null) {
            val result: Result<FileContentResponse> = clientInstance.fetchFileContent(
                uri = src,
                cascadeId = hostCascadeId.ifBlank { null }
            )
            isLoading = false
            result.onSuccess { resp ->
                val ctx = AgentEmbedMcpContext(
                    serverName = resp.mcpServerName.orEmpty(),
                    toolName = resp.mcpToolName.orEmpty(),
                    toolInput = resp.mcpToolInput.orEmpty(),
                    toolResult = resp.mcpToolResult.orEmpty()
                ).takeUnless { it.isEmpty }
                AgentEmbedCache.put(src, resp.content, hostCascadeId)
                AgentEmbedCache.putMcpContext(src, ctx, hostCascadeId)
                htmlContent = resp.content
                mcpContext = ctx
                errorMessage = null
            }.onFailure { err ->
                val raw = err.localizedMessage ?: "加载失败".loc
                errorMessage = raw.replace("[mcp_app_resource_failed]", "").trim().ifBlank { raw }
            }
        } else if (urlResolver != null) {
            // Fallback via resolved media raw/content URL
            val resolvedUrl = urlResolver(src)
            val contentUrl = if (resolvedUrl.contains("/api/v1/files/raw")) {
                resolvedUrl.replace("/api/v1/files/raw", "/api/v1/files/content")
            } else {
                resolvedUrl
            }
            try {
                val req = Request.Builder().url(contentUrl).build()
                val respStr = withContext(Dispatchers.IO) {
                    fallbackHttpClient.newCall(req).execute().use { resp ->
                        if (!resp.isSuccessful) throw RuntimeException("HTTP ${resp.code}")
                        val body = resp.body ?: return@use ""
                        val maxBytes = WebViewSafety.MAX_INLINE_HTML_PREVIEW_BYTES
                        val declared = body.contentLength()
                        if (declared > maxBytes) {
                            throw java.io.IOException("Embed HTML exceeds inline safety ceiling (${declared}B)")
                        }
                        val out = java.io.ByteArrayOutputStream()
                        val buf = ByteArray(16 * 1024)
                        var total = 0L
                        body.byteStream().use { input ->
                            while (true) {
                                val n = input.read(buf)
                                if (n < 0) break
                                total += n
                                if (total > maxBytes) {
                                    throw java.io.IOException("Embed HTML exceeds inline safety ceiling (${maxBytes}B)")
                                }
                                out.write(buf, 0, n)
                            }
                        }
                        out.toString(Charsets.UTF_8.name())
                    }
                }
                isLoading = false
                val content = if (respStr.trim().startsWith("{") && respStr.contains("\"content\":")) {
                    val jsonObj = org.json.JSONObject(respStr)
                    jsonObj.optString("content", respStr)
                } else {
                    respStr
                }
                AgentEmbedCache.put(src, content, hostCascadeId)
                AgentEmbedCache.putMcpContext(src, null, hostCascadeId)
                htmlContent = content
                mcpContext = null
                errorMessage = null
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                isLoading = false
                errorMessage = e.localizedMessage ?: "网络异常".loc
            }
        } else {
            isLoading = false
            errorMessage = "未配置网关连接".loc
        }
    }

    Column(
        modifier = modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(12.dp))
            .background(colors.surfaceVariant.copy(alpha = 0.45f))
            .border(0.8.dp, colors.border.copy(alpha = 0.4f), RoundedCornerShape(12.dp))
            .animateContentSize(spring(dampingRatio = 0.82f))
    ) {
        // Header Bar
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .background(colors.surfaceVariant.copy(alpha = 0.75f))
                .padding(horizontal = 12.dp, vertical = 7.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.Tune,
                    contentDescription = null,
                    tint = colors.accentIndigo,
                    modifier = Modifier.size(13.dp)
                )

                Text(
                    text = detectedTitle ?: defaultTitle,
                    color = colors.textPrimary,
                    fontSize = 12.sp,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    modifier = Modifier.markdownMessageMenuSemantics()
                )

                Box(
                    modifier = Modifier
                        .clip(CircleShape)
                        .background(colors.accentIndigo.copy(alpha = 0.12f))
                        .padding(horizontal = 5.dp, vertical = 1.5.dp)
                ) {
                    Text(
                        text = when (L10n.currentLang) {
                            L10n.AppLang.ZH -> "交互"
                            L10n.AppLang.ZH_HANT -> "互動"
                            L10n.AppLang.JA -> "対話"
                            L10n.AppLang.TR -> "ETKİLEŞİMLİ"
                            L10n.AppLang.VI -> "TƯƠNG TÁC"
                            L10n.AppLang.KO -> "대화형"
                            L10n.AppLang.PT_BR -> "INTERATIVO"
                            L10n.AppLang.RU -> "ИНТЕРАКТИВ"
                            L10n.AppLang.ES -> "INTERACTIVO"
                            L10n.AppLang.DE -> "INTERAKTIV"
                            L10n.AppLang.FR -> "INTERACTIF"
                            L10n.AppLang.ID -> "INTERAKTIF"
                            L10n.AppLang.TH -> "โต้ตอบได้"
                            L10n.AppLang.IT -> "INTERATTIVO"
                            L10n.AppLang.PL -> "INTERAKTYWNY"
                            L10n.AppLang.AR -> "تفاعلي"
                            L10n.AppLang.UK -> "ІНТЕРАКТИВНИЙ"
                            L10n.AppLang.HE -> "אינטראקטיבי"
                            L10n.AppLang.MS -> "INTERAKTIF"
                            L10n.AppLang.EN -> "INTERACTIVE"
                        },
                        color = colors.accentIndigo,
                        fontSize = 9.5.sp,
                        fontWeight = FontWeight.Bold,
                        fontFamily = FontFamily.Monospace
                    )
                }
            }

            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                // Refresh Button
                IconButton(
                    onClick = {
                        haptic.light()
                        AgentEmbedCache.remove(src, hostCascadeId)
                        reloadTrigger++
                    },
                    modifier = Modifier.size(24.dp)
                ) {
                    Icon(
                        imageVector = Icons.Default.Refresh,
                        contentDescription = "刷新".loc,
                        tint = colors.textSecondary,
                        modifier = Modifier.size(14.dp)
                    )
                }

                // Fullscreen Button
                if (htmlContent != null && errorMessage == null) {
                    IconButton(
                        onClick = {
                            haptic.light()
                            isFullscreen = true
                        },
                        modifier = Modifier.size(24.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Default.Fullscreen,
                            contentDescription = "全屏查看".loc,
                            tint = colors.textSecondary,
                            modifier = Modifier.size(16.dp)
                        )
                    }
                }
            }
        }

        HorizontalDivider(color = colors.border.copy(alpha = 0.35f), thickness = 0.6.dp)

        // Main Content Area
        Box(
            modifier = Modifier.fillMaxWidth(),
            contentAlignment = Alignment.BottomEnd
        ) {
            when {
                errorMessage != null -> {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(140.dp)
                            .padding(16.dp),
                        verticalArrangement = Arrangement.Center,
                        horizontalAlignment = Alignment.CenterHorizontally
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Default.Warning,
                                contentDescription = null,
                                tint = Color(0xFFFF9800),
                                modifier = Modifier.size(15.dp)
                            )
                            Text(
                                text = "交互卡片加载失败".loc,
                                color = colors.textPrimary,
                                fontSize = 12.5.sp,
                                fontWeight = FontWeight.SemiBold
                            )
                        }

                        Spacer(modifier = Modifier.height(4.dp))

                        Text(
                            text = errorMessage ?: "未知错误".loc,
                            color = colors.textSecondary,
                            fontSize = 11.sp,
                            maxLines = 2
                        )

                        Spacer(modifier = Modifier.height(8.dp))

                        Button(
                            onClick = {
                                AgentEmbedCache.remove(src, hostCascadeId)
                                reloadTrigger++
                            },
                            contentPadding = PaddingValues(horizontal = 14.dp, vertical = 4.dp),
                            shape = CircleShape,
                            colors = ButtonDefaults.buttonColors(
                                containerColor = colors.accentIndigo.copy(alpha = 0.15f),
                                contentColor = colors.accentIndigo
                            ),
                            modifier = Modifier.height(30.dp)
                        ) {
                            Text(text = "重试".loc, fontSize = 11.sp, fontWeight = FontWeight.Medium)
                        }
                    }
                }

                htmlContent != null -> {
                    AgentEmbedWebViewContainer(
                        htmlContent = htmlContent!!,
                        isDark = isDark,
                        embedSrc = src,
                        boundCascadeId = if (isGlobalSurface) "" else hostCascadeId,
                        mcpContext = mcpContext,
                        reloadKey = reloadTrigger,
                        isGlobalSurface = isGlobalSurface,
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(embedHeightDp),
                        onHeightMeasured = { hCssPx ->
                            val dpVal = hCssPx.dp
                            embedHeightDp = dpVal.coerceIn(160.dp, 520.dp)
                        },
                        onTitleDetected = { t ->
                            if (detectedTitle == null && t.isNotBlank()) {
                                detectedTitle = t
                            }
                        },
                        onQuoteText = addQuoteFromEmbed?.let { quoteCb ->
                            { snippet ->
                                haptic.light()
                                quoteCb(snippet)
                            }
                        }
                    )

                    // Subtle hint pill for full-screen expanded action if large
                    if (embedHeightDp >= 480.dp) {
                        Row(
                            modifier = Modifier
                                .padding(8.dp)
                                .clip(CircleShape)
                                .background(colors.surface.copy(alpha = 0.88f))
                                .border(0.5.dp, colors.border.copy(alpha = 0.5f), CircleShape)
                                .clickable {
                                    haptic.light()
                                    isFullscreen = true
                                }
                                .padding(horizontal = 8.dp, vertical = 3.5.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Default.Fullscreen,
                                contentDescription = null,
                                tint = colors.textMuted,
                                modifier = Modifier.size(11.dp)
                            )
                            Text(
                                text = "全屏操作".loc,
                                color = colors.textSecondary,
                                fontSize = 10.sp,
                                fontWeight = FontWeight.Medium
                            )
                        }
                    }
                }

                else -> {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(160.dp),
                        verticalArrangement = Arrangement.Center,
                        horizontalAlignment = Alignment.CenterHorizontally
                    ) {
                        CircularProgressIndicator(
                            color = colors.accentIndigo,
                            strokeWidth = 2.dp,
                            modifier = Modifier.size(24.dp)
                        )
                        Spacer(modifier = Modifier.height(8.dp))
                        Text(
                            text = "正在加载交互组件...".loc,
                            color = colors.textSecondary,
                            fontSize = 11.sp
                        )
                    }
                }
            }
        }
    }

    // Fullscreen Dialog Modal
    if (isFullscreen && htmlContent != null) {
        Dialog(
            onDismissRequest = { isFullscreen = false },
            properties = DialogProperties(usePlatformDefaultWidth = false)
        ) {
            Surface(
                modifier = Modifier.fillMaxSize(),
                color = colors.background
            ) {
                Column(modifier = Modifier.fillMaxSize()) {
                    // Top Bar
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .statusBarsPadding()
                            .padding(horizontal = 8.dp, vertical = 6.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        IconButton(onClick = { isFullscreen = false }) {
                            Icon(
                                imageVector = Icons.AutoMirrored.Filled.ArrowBack,
                                contentDescription = "返回".loc,
                                tint = colors.textPrimary
                            )
                        }

                        Text(
                            text = detectedTitle ?: defaultTitle,
                            color = colors.textPrimary,
                            fontSize = 15.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            modifier = Modifier.weight(1f).padding(horizontal = 6.dp)
                        )

                        IconButton(onClick = {
                            haptic.light()
                            AgentEmbedCache.remove(src, hostCascadeId)
                            reloadTrigger++
                        }) {
                            Icon(
                                imageVector = Icons.Default.Refresh,
                                contentDescription = "刷新".loc,
                                tint = colors.accentIndigo
                            )
                        }
                    }

                    HorizontalDivider(color = colors.border.copy(alpha = 0.4f))

                    // Fullscreen WebView
                    AgentEmbedWebViewContainer(
                        htmlContent = htmlContent!!,
                        isDark = isDark,
                        embedSrc = src,
                        boundCascadeId = if (isGlobalSurface) "" else hostCascadeId,
                        mcpContext = mcpContext,
                        reloadKey = reloadTrigger,
                        isGlobalSurface = isGlobalSurface,
                        modifier = Modifier
                            .fillMaxWidth()
                            .weight(1f),
                        onHeightMeasured = null,
                        onTitleDetected = null,
                        onQuoteText = addQuoteFromEmbed?.let { quoteCb ->
                            { snippet ->
                                haptic.light()
                                quoteCb(snippet)
                                isFullscreen = false
                            }
                        }
                    )
                }
            }
        }
    }
}

private data class LoadedHtmlState(
    val url: String,
    val rawHtml: String,
    val isDark: Boolean,
    val embedSrc: String,
    val boundCascadeId: String,
    val mcpContext: AgentEmbedMcpContext?,
    val reloadKey: Int,
    val quoteLabel: String? = null,
    val isGlobalSurface: Boolean = false
)

private data class PendingEmbedMessageConfirmation(
    val cascadeId: String,
    val message: String,
    val onConfirm: () -> Unit,
    val onCancel: () -> Unit
)

private const val EMBED_USER_GESTURE_WINDOW_MS = 2_500L

internal object AgentEmbedSecurityPolicy {
    /**
     * Extracts an explicit server override from `?serverName=` / `?server=` OR from an `mcp://<server>/...`
     * host (never treats `ui://<widget-id>` host as a server name since MCP Apps widget IDs can differ from
     * the hosting server name). Parses raw URI strings directly so spaces or unencoded path characters
     * never cause strict `java.net.URI` parsing to fail open.
     */
    fun extractExplicitMcpServer(rawUri: String, depth: Int = 0): String {
        if (depth > 4) return ""
        val clean = rawUri.trim().trim('`', '"', '\'', '(', ')', '[', ']', '<', '>')
        if (clean.isEmpty()) return ""
        val withoutFragment = clean.substringBefore('#')
        val qIdx = withoutFragment.indexOf('?')
        if (qIdx >= 0 && qIdx + 1 < withoutFragment.length) {
            val query = withoutFragment.substring(qIdx + 1)
            val params = query.split('&')
            for (pair in params) {
                val eq = pair.indexOf('=')
                if (eq <= 0) continue
                val key = pair.substring(0, eq).trim()
                val rawVal = pair.substring(eq + 1)
                val value = runCatching {
                    java.net.URLDecoder.decode(rawVal, "UTF-8")
                }.getOrDefault(rawVal).trim()
                if ((key == "serverName" || key == "server") && value.isNotEmpty()) {
                    return value
                }
            }
            for (pair in params) {
                val eq = pair.indexOf('=')
                if (eq <= 0) continue
                val key = pair.substring(0, eq).trim()
                if (key == "uri" || key == "appUri") {
                    val rawVal = pair.substring(eq + 1)
                    val nested = runCatching {
                        java.net.URLDecoder.decode(rawVal, "UTF-8")
                    }.getOrDefault(rawVal).trim()
                    if (nested.isNotEmpty()) {
                        val extracted = extractExplicitMcpServer(nested, depth + 1)
                        if (extracted.isNotEmpty()) return extracted
                    }
                }
            }
        }
        val basePart = if (qIdx >= 0) withoutFragment.substring(0, qIdx) else withoutFragment
        if (basePart.startsWith("mcp://", ignoreCase = true)) {
            val afterScheme = basePart.substring(6)
            val authority = afterScheme.substringBefore('/').substringBefore('\\').trim()
            val hostPart = authority.substringAfterLast('@')
            val host = if (hostPart.startsWith("[")) {
                hostPart.substringBefore(']') + "]"
            } else {
                hostPart.substringBefore(':')
            }.trim()
            if (host.isNotEmpty()) return host
        }
        return ""
    }

    /**
     * Rejects dangerous local/script schemes (`file:`, `content:`, `javascript:`, `data:`, `intent:`),
     * control characters, and cross-server MCP resource URIs before forwarding `resources/read` to the gateway.
     */
    fun isAllowedResourceReadUri(rawUri: String, boundServer: String): Boolean {
        val clean = rawUri.trim().trim('`', '"', '\'', '(', ')', '[', ']', '<', '>')
        if (clean.isEmpty() || boundServer.isBlank()) return false
        if (clean.any { it.isISOControl() }) return false
        val colonIdx = clean.indexOf(':')
        if (colonIdx > 0) {
            val scheme = clean.substring(0, colonIdx).lowercase()
            if (isBlockedSubresourceScheme(scheme) || scheme == "data") {
                return false
            }
        }
        val explicitServer = extractExplicitMcpServer(clean)
        if (explicitServer.isNotEmpty() && !explicitServer.equals(boundServer, ignoreCase = true)) {
            return false
        }
        return true
    }

    fun extractMcpServer(rawUri: String): String {
        val explicit = extractExplicitMcpServer(rawUri)
        if (explicit.isNotEmpty()) return explicit
        val clean = rawUri.trim().trim('`', '"', '\'', '(', ')', '[', ']', '<', '>')
        if (clean.isEmpty()) return ""
        val lower = clean.lowercase()
        if (lower.startsWith("ui://") || lower.startsWith("mcp://")) {
            val parsed = runCatching { Uri.parse(clean) }.getOrNull() ?: return ""
            return parsed.host?.trim().orEmpty()
        }
        val parsed = runCatching { Uri.parse(clean) }.getOrNull() ?: return ""
        val nested = parsed.getQueryParameter("uri") ?: parsed.getQueryParameter("appUri")
        if (!nested.isNullOrBlank()) {
            val extracted = extractMcpServer(nested)
            if (extracted.isNotEmpty()) return extracted
        }
        return ""
    }

    fun isToolAllowed(toolName: String, boundServer: String): Boolean {
        val cleanTool = toolName.trim()
        if (cleanTool.isEmpty() || boundServer.isEmpty()) return false
        val expectedLower = boundServer.lowercase()
        val slashIdx = cleanTool.indexOf('/')
        if (slashIdx >= 0) {
            return cleanTool.substring(0, slashIdx).lowercase() == expectedLower
        }
        val colonIdx = cleanTool.indexOf(':')
        if (colonIdx >= 0) {
            return cleanTool.substring(0, colonIdx).lowercase() == expectedLower
        }
        val lowerTool = cleanTool.lowercase()
        if (lowerTool.startsWith("mcp_")) {
            val prefix1 = "mcp_${expectedLower}_"
            val prefix2 = "mcp_${expectedLower.replace('-', '_')}_"
            return lowerTool.startsWith(prefix1) || lowerTool.startsWith(prefix2)
        }
        return true
    }

    fun isBlockedSubresourceScheme(scheme: String?): Boolean {
        val s = scheme?.lowercase() ?: return false
        return s == "file" || s == "content" || s == "intent" || s == "javascript"
    }

    /**
     * Capability names advertised by `ui/initialize`. Global surfaces (`isGlobalSurface == true`)
     * have no bound conversation context, so `message` is omitted and only `openLinks`,
     * `serverTools`, and `serverResources` are exposed.
     */
    fun hostCapabilityNames(isGlobalSurface: Boolean): Set<String> =
        if (isGlobalSurface) {
            setOf("openLinks", "serverTools", "serverResources")
        } else {
            setOf("openLinks", "serverTools", "serverResources", "message")
        }

    fun buildHostCapabilities(isGlobalSurface: Boolean): JSONObject =
        JSONObject().apply {
            put("openLinks", JSONObject())
            put("serverTools", JSONObject())
            put("serverResources", JSONObject())
            if (!isGlobalSurface) {
                put("message", JSONObject().put("text", JSONObject()))
            }
        }

    /**
     * Per-embed sliding-window rate limiter + concurrent in-flight cap for MCP App
     * `tools/call` and `resources/read` bridge requests.
     */
    internal class EmbedMcpRateLimiter(
        private val maxCallsPerWindow: Int = 20,
        private val windowMs: Long = 10_000L,
        private val maxInFlight: Int = 4,
        private val clockMs: () -> Long = { android.os.SystemClock.uptimeMillis() }
    ) {
        private val lock = Any()
        private val timestamps = ArrayDeque<Long>()
        private var inFlight = 0

        fun tryAcquire(): Boolean = synchronized(lock) {
            val now = clockMs()
            val cutoff = now - windowMs
            while (timestamps.isNotEmpty() && timestamps.first() <= cutoff) {
                timestamps.removeFirst()
            }
            if (inFlight >= maxInFlight || timestamps.size >= maxCallsPerWindow) {
                return false
            }
            timestamps.addLast(now)
            inFlight += 1
            true
        }

        fun release() = synchronized(lock) {
            if (inFlight > 0) inFlight -= 1
        }
    }
}

/**
 * Native Android WebView wrapper rendering Agent Embed HTML in an isolated about:blank sandbox.
 */
@SuppressLint("SetJavaScriptEnabled")
@Composable
internal fun AgentEmbedWebViewContainer(
    htmlContent: String,
    isDark: Boolean,
    embedSrc: String,
    boundCascadeId: String,
    mcpContext: AgentEmbedMcpContext? = null,
    reloadKey: Int = 0,
    isGlobalSurface: Boolean = false,
    apiClientOverride: ApiClient? = null,
    modifier: Modifier = Modifier,
    onHeightMeasured: ((Int) -> Unit)? = null,
    onTitleDetected: ((String) -> Unit)? = null,
    onQuoteText: ((String) -> Unit)? = null
) {
    val initialIsDark = remember(htmlContent) { isDark }
    val quoteLabel = if (onQuoteText != null) "引用到对话".loc else null
    val enhancedHtml = remember(htmlContent, initialIsDark, quoteLabel) {
        AgentEmbedHtmlBuilder.build(htmlContent, initialIsDark, quoteLabel)
    }
    val targetBaseUrl = "about:blank"
    val latestSrc by rememberUpdatedState(embedSrc)
    val latestCascadeId by rememberUpdatedState(boundCascadeId)
    val latestIsDark by rememberUpdatedState(isDark)
    val latestIsGlobalSurface by rememberUpdatedState(isGlobalSurface)
    val latestApiClientOverride by rememberUpdatedState(apiClientOverride)
    val latestMcpContext by rememberUpdatedState(mcpContext)
    val latestOnHeight by rememberUpdatedState(onHeightMeasured)
    val latestOnTitle by rememberUpdatedState(onTitleDetected)
    val latestOnQuote by rememberUpdatedState(onQuoteText)
    val colors = AntigravityTheme.colors
    var renderCrashed by remember(htmlContent) { mutableStateOf(false) }
    var reloadGeneration by remember(htmlContent) { mutableIntStateOf(0) }
    val isReleased = remember(htmlContent, reloadGeneration) { java.util.concurrent.atomic.AtomicBoolean(false) }
    val bridgeScopeRef = remember(htmlContent, reloadGeneration) {
        java.util.concurrent.atomic.AtomicReference<CoroutineScope?>(null)
    }
    var pendingMessageConfirmation by remember(htmlContent, reloadGeneration) {
        mutableStateOf<PendingEmbedMessageConfirmation?>(null)
    }

    if (renderCrashed) {
        Box(
            modifier = modifier.padding(12.dp),
            contentAlignment = Alignment.Center
        ) {
            Row(
                modifier = Modifier
                    .clip(RoundedCornerShape(10.dp))
                    .background(colors.surface)
                    .border(0.7.dp, colors.border, RoundedCornerShape(10.dp))
                    .clickable {
                        renderCrashed = false
                        reloadGeneration++
                    }
                    .padding(horizontal = 14.dp, vertical = 10.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.Refresh,
                    contentDescription = null,
                    tint = colors.accentIndigo,
                    modifier = Modifier.size(16.dp)
                )
                Text(
                    text = "网页渲染已重置，点击重新加载".loc,
                    color = colors.textPrimary,
                    fontSize = 12.5.sp,
                    fontWeight = FontWeight.Medium
                )
            }
        }
        return
    }

    key(reloadGeneration) {
    AndroidView(
        modifier = modifier,
        factory = { ctx ->
            isReleased.set(false)
            val container = FrameLayout(ctx).apply {
                layoutParams = ViewGroup.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT,
                    ViewGroup.LayoutParams.MATCH_PARENT
                )
            }
            val created = WebViewSafety.createSafeWebView(ctx, "AgentEmbedView")
            if (created == null) {
                renderCrashed = true
                return@AndroidView container
            }
            val activeBridgeScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
            bridgeScopeRef.getAndSet(activeBridgeScope)?.cancel()
            try {
            created.apply {
                layoutParams = FrameLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT,
                    ViewGroup.LayoutParams.MATCH_PARENT
                )
                setBackgroundColor(android.graphics.Color.TRANSPARENT)
                isVerticalScrollBarEnabled = true
                isHorizontalScrollBarEnabled = false

                settings.apply {
                    javaScriptEnabled = true
                    domStorageEnabled = false
                    allowFileAccess = false
                    allowContentAccess = false
                    @Suppress("DEPRECATION")
                    allowFileAccessFromFileURLs = false
                    @Suppress("DEPRECATION")
                    allowUniversalAccessFromFileURLs = false
                    loadWithOverviewMode = true
                    useWideViewPort = true
                    setSupportZoom(false)
                    builtInZoomControls = false
                    displayZoomControls = false
                    mixedContentMode = WebSettings.MIXED_CONTENT_NEVER_ALLOW
                    cacheMode = WebSettings.LOAD_NO_CACHE
                }

                val selfWebView = this
                val activeMainOriginIsAbout = java.util.concurrent.atomic.AtomicBoolean(true)
                webViewClient = object : WebViewClient() {
                    override fun onPageStarted(view: WebView?, url: String?, favicon: android.graphics.Bitmap?) {
                        super.onPageStarted(view, url, favicon)
                        activeMainOriginIsAbout.set(url.isNullOrEmpty() || url.startsWith("about:"))
                    }

                    override fun shouldOverrideUrlLoading(view: WebView?, request: WebResourceRequest?): Boolean {
                        val reqUrl = request?.url ?: return true
                        val scheme = reqUrl.scheme?.lowercase().orEmpty()
                        if (reqUrl.toString() == "about:blank" || scheme == "about") {
                            return false
                        }
                        if (request.isForMainFrame && request.hasGesture() && (scheme == "http" || scheme == "https")) {
                            com.antigravity.mobile.ui.util.InAppBrowserUtils.openUrl(ctx, reqUrl.toString())
                        }
                        return true
                    }

                    override fun shouldInterceptRequest(view: WebView?, request: WebResourceRequest?): WebResourceResponse? {
                        val reqUrl = request?.url
                        val scheme = reqUrl?.scheme?.lowercase()
                        val allowed = !AgentEmbedSecurityPolicy.isBlockedSubresourceScheme(scheme) &&
                            GenerativeUIHtmlHelper.isAllowedSandboxedSubresource(
                                url = reqUrl?.toString(),
                                scheme = scheme
                            )
                        if (!allowed) {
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

                    override fun onRenderProcessGone(view: WebView?, detail: RenderProcessGoneDetail?): Boolean {
                        DiagnosticLogStore.recordError(
                            "AgentEmbedView",
                            "Embed WebView render process gone (didCrash=${detail?.didCrash()}, priority=${detail?.rendererPriorityAtExit()})",
                            null
                        )
                        pendingMessageConfirmation = null
                        if (isReleased.compareAndSet(false, true)) {
                            bridgeScopeRef.getAndSet(null)?.cancel()
                            view?.let { dead ->
                                WebViewSafety.releaseSafeWebView(
                                    dead,
                                    listOf("AndroidAgentEmbedBridge", GenerativeUIHtmlHelper.CLIPBOARD_BRIDGE_NAME)
                                )
                            }
                        }
                        renderCrashed = true
                        return true
                    }
                }
                val lastEmbedTouchAtMs = java.util.concurrent.atomic.AtomicLong(0L)
                val mcpRateLimiter = AgentEmbedSecurityPolicy.EmbedMcpRateLimiter()
                fun hasRecentEmbedTouch(): Boolean {
                    val t = lastEmbedTouchAtMs.get()
                    return t > 0L && (android.os.SystemClock.uptimeMillis() - t) <= EMBED_USER_GESTURE_WINDOW_MS
                }
                setOnTouchListener { _, event ->
                    if (event != null && (event.actionMasked == android.view.MotionEvent.ACTION_DOWN || event.actionMasked == android.view.MotionEvent.ACTION_UP)) {
                        lastEmbedTouchAtMs.set(android.os.SystemClock.uptimeMillis())
                    }
                    false
                }

                addJavascriptInterface(
                    object {
                        private val bridgeMainHandler = Handler(Looper.getMainLooper())

                        private fun mcpHostContextJson(dark: Boolean): JSONObject {
                            val vars = JSONObject()
                            if (dark) {
                                vars.put("--color-background-primary", "#0c0d10")
                                vars.put("--color-background-secondary", "#16181e")
                                vars.put("--color-background-tertiary", "#1f222a")
                                vars.put("--color-text-primary", "#f3f4f6")
                                vars.put("--color-text-secondary", "#9ca3af")
                                vars.put("--color-text-tertiary", "#6b7280")
                                vars.put("--color-border-primary", "rgba(255,255,255,0.12)")
                                vars.put("--color-border-secondary", "rgba(255,255,255,0.08)")
                                vars.put("--color-ring-primary", "#6366f1")
                            } else {
                                vars.put("--color-background-primary", "#ffffff")
                                vars.put("--color-background-secondary", "#f8fafc")
                                vars.put("--color-background-tertiary", "#f1f5f9")
                                vars.put("--color-text-primary", "#111827")
                                vars.put("--color-text-secondary", "#4b5563")
                                vars.put("--color-text-tertiary", "#6b7280")
                                vars.put("--color-border-primary", "rgba(15,23,42,0.12)")
                                vars.put("--color-border-secondary", "rgba(15,23,42,0.08)")
                                vars.put("--color-ring-primary", "#4f46e5")
                            }
                            vars.put("--font-sans", "Roboto, system-ui, sans-serif")
                            return JSONObject().apply {
                                put("theme", if (dark) "dark" else "light")
                                put("platform", "mobile")
                                put("displayMode", "inline")
                                put("locale", java.util.Locale.getDefault().toLanguageTag())
                                put("timeZone", java.util.TimeZone.getDefault().id)
                                put("containerDimensions", JSONObject().put("maxHeight", 520))
                                put("styles", JSONObject().put("variables", vars))
                            }
                        }

                        private fun dispatchBridgeEnvelope(env: JSONObject) {
                            val js = "window.dispatchEvent(new MessageEvent('message', { data: $env, source: window.parent }));"
                            if (isReleased.get()) return
                            bridgeMainHandler.post {
                                if (!isReleased.get()) {
                                    runCatching { selfWebView.evaluateJavascript(js, null) }
                                }
                            }
                        }

                        private fun dispatchBridgeNotification(method: String, params: Any) {
                            val env = JSONObject().apply {
                                put("jsonrpc", "2.0")
                                put("method", method)
                                put("params", params)
                            }
                            dispatchBridgeEnvelope(env)
                        }

                        private fun unwrapMcpToolResult(rawJson: String?): Any? {
                            val rawObj = rawJson?.let { runCatching { JSONObject(it) }.getOrNull() } ?: return null
                            rawObj.opt("toolResult")?.takeIf { it != JSONObject.NULL }?.let { return it }
                            val resStr = rawObj.optString("callToolResultJson").trim()
                            if (resStr.isNotEmpty()) {
                                runCatching { org.json.JSONTokener(resStr).nextValue() }.getOrNull()?.let { return it }
                            }
                            return rawObj
                        }

                        private fun dispatchBridgeReply(
                            reqId: Any?,
                            jsonrpc: String?,
                            ok: Boolean,
                            resultObj: Any? = null,
                            rawJson: String? = null,
                            unwrapToolResult: Boolean = false,
                            error: String? = null
                        ) {
                            val env = JSONObject()
                            if (!jsonrpc.isNullOrBlank()) {
                                env.put("jsonrpc", jsonrpc)
                            } else {
                                env.put("ok", ok)
                            }
                            if (reqId != null && reqId != JSONObject.NULL) env.put("id", reqId)
                            if (ok) {
                                val parsed = resultObj
                                    ?: (if (unwrapToolResult) unwrapMcpToolResult(rawJson) else null)
                                    ?: rawJson?.let { runCatching { JSONObject(it) }.getOrNull() }
                                    ?: JSONObject()
                                env.put("result", parsed)
                            } else {
                                val errMsg = error ?: "request failed"
                                if (!jsonrpc.isNullOrBlank()) {
                                    env.put("error", JSONObject().put("code", -32000).put("message", errMsg))
                                } else {
                                    env.put("error", errMsg)
                                }
                            }
                            dispatchBridgeEnvelope(env)
                        }

                        private fun extractMessageText(payload: JSONObject): String {
                            val direct = payload.optString("text").ifBlank { payload.optString("message") }.trim()
                            if (direct.isNotEmpty()) return direct
                            val contentVal = payload.opt("content")
                            if (contentVal is String && contentVal.isNotBlank()) return contentVal.trim()
                            if (contentVal is org.json.JSONArray) {
                                val parts = mutableListOf<String>()
                                for (i in 0 until contentVal.length()) {
                                    val block = contentVal.optJSONObject(i) ?: continue
                                    val txt = block.optString("text").trim()
                                    if (txt.isNotEmpty()) parts.add(txt)
                                }
                                if (parts.isNotEmpty()) return parts.joinToString("\n")
                            }
                            return ""
                        }

                        @JavascriptInterface
                        fun postSize(height: Int) {
                            if (isReleased.get()) return
                            bridgeMainHandler.post {
                                if (isReleased.get()) return@post
                                val currentUrl = runCatching { selfWebView.url.orEmpty() }.getOrDefault("")
                                if (currentUrl.isEmpty() || currentUrl.startsWith("about:")) {
                                    latestOnHeight?.invoke(height)
                                }
                            }
                        }

                        @JavascriptInterface
                        fun postTitle(title: String) {
                            if (isReleased.get()) return
                            bridgeMainHandler.post {
                                if (isReleased.get()) return@post
                                val currentUrl = runCatching { selfWebView.url.orEmpty() }.getOrDefault("")
                                if (currentUrl.isEmpty() || currentUrl.startsWith("about:")) {
                                    latestOnTitle?.invoke(title)
                                }
                            }
                        }

                        @JavascriptInterface
                        fun postQuote(rawText: String) {
                            if (isReleased.get()) return
                            val cleaned = rawText.replace("\r\n", "\n").trim()
                            if (cleaned.isEmpty() || cleaned.length > 4000) return
                            bridgeMainHandler.post {
                                if (isReleased.get()) return@post
                                val currentUrl = runCatching { selfWebView.url.orEmpty() }.getOrDefault("")
                                if (currentUrl.isEmpty() || currentUrl.startsWith("about:")) {
                                    latestOnQuote?.invoke(cleaned)
                                }
                            }
                        }

                        @JavascriptInterface
                        fun postMessage(jsonStr: String) {
                            if (isReleased.get() || !activeMainOriginIsAbout.get()) return
                            try {
                                val obj = JSONObject(jsonStr)
                                val kind = obj.optString("method").ifBlank { obj.optString("type") }
                                val payload = obj.optJSONObject("params") ?: obj.optJSONObject("payload") ?: obj
                                val reqId = obj.opt("id")
                                val jsonrpc = obj.optString("jsonrpc").takeIf { it.isNotBlank() }
                                val srcSnapshot = latestSrc
                                val cascadeSnapshot = latestCascadeId
                                val mcpCtxSnapshot = latestMcpContext
                                val boundServer = mcpCtxSnapshot?.serverName?.takeIf { it.isNotBlank() }
                                    ?: AgentEmbedSecurityPolicy.extractMcpServer(srcSnapshot)
                                when (kind) {
                                    "ui/initialize" -> {
                                        val reqProto = payload.optString("protocolVersion").trim().ifBlank { "2026-01-26" }
                                        val initRes = JSONObject().apply {
                                            put("protocolVersion", reqProto)
                                            put("hostInfo", JSONObject().put("name", "Multigravity").put("version", "1.0"))
                                            put(
                                                "hostCapabilities",
                                                AgentEmbedSecurityPolicy.buildHostCapabilities(latestIsGlobalSurface)
                                            )
                                            put("hostContext", mcpHostContextJson(latestIsDark))
                                        }
                                        dispatchBridgeReply(reqId, jsonrpc ?: "2.0", ok = true, resultObj = initRes)
                                    }
                                    "ui/notifications/initialized" -> {
                                        if (mcpCtxSnapshot != null) {
                                            if (mcpCtxSnapshot.toolInput.isNotBlank()) {
                                                runCatching { org.json.JSONTokener(mcpCtxSnapshot.toolInput).nextValue() }.getOrNull()?.let { parsedArgs ->
                                                    dispatchBridgeNotification("ui/notifications/tool-input", JSONObject().put("arguments", parsedArgs))
                                                }
                                            }
                                            if (mcpCtxSnapshot.toolResult.isNotBlank()) {
                                                runCatching { JSONObject(mcpCtxSnapshot.toolResult) }.getOrNull()?.let { parsedRes ->
                                                    dispatchBridgeNotification("ui/notifications/tool-result", parsedRes)
                                                }
                                            }
                                        }
                                    }
                                    "ui/notifications/size-changed" -> {
                                        val h = payload.optDouble("height", 0.0)
                                        if (h > 0.0) {
                                            bridgeMainHandler.post {
                                                if (!isReleased.get()) {
                                                    latestOnHeight?.invoke(h.toInt())
                                                }
                                            }
                                        }
                                    }
                                    "ui/open-link" -> {
                                        if (!hasRecentEmbedTouch()) {
                                            dispatchBridgeReply(reqId, jsonrpc, ok = false, error = "User gesture required")
                                            return
                                        }
                                        val rawUrl = payload.optString("url").trim()
                                        val parsed = runCatching { Uri.parse(rawUrl) }.getOrNull()
                                        val scheme = parsed?.scheme?.lowercase().orEmpty()
                                        if (rawUrl.isNotEmpty() && (scheme == "http" || scheme == "https")) {
                                            bridgeMainHandler.post {
                                                if (!isReleased.get()) {
                                                    com.antigravity.mobile.ui.util.InAppBrowserUtils.openUrl(ctx, rawUrl)
                                                }
                                            }
                                            dispatchBridgeReply(reqId, jsonrpc, ok = true, resultObj = JSONObject())
                                        } else {
                                            dispatchBridgeReply(reqId, jsonrpc, ok = false, error = "Unsupported link URL")
                                        }
                                    }
                                    "ping" -> {
                                        dispatchBridgeReply(reqId, jsonrpc ?: "2.0", ok = true, resultObj = JSONObject())
                                    }
                                    "sendMessage", "send_message", "ui/message" -> {
                                        if (latestIsGlobalSurface) {
                                            dispatchBridgeReply(reqId, jsonrpc, ok = false, error = "Messaging unavailable on global surface")
                                            return
                                        }
                                        if (!hasRecentEmbedTouch()) {
                                            dispatchBridgeReply(reqId, jsonrpc, ok = false, error = "User gesture required")
                                            return
                                        }
                                        val inst = latestApiClientOverride ?: ApiClient.defaultInstance
                                        if (inst == null) {
                                            dispatchBridgeReply(reqId, jsonrpc, ok = false, error = "Gateway client unavailable")
                                            return
                                        }
                                        val msg = extractMessageText(payload)
                                        // Ignore JS-supplied cascadeId; bind strictly to host conversation.
                                        val cid = cascadeSnapshot.ifBlank { ApiClient.currentCascadeId.orEmpty() }
                                        if (msg.isNotBlank() && cid.isNotBlank()) {
                                            bridgeMainHandler.post {
                                                if (isReleased.get()) return@post
                                                if (pendingMessageConfirmation != null) {
                                                    dispatchBridgeReply(reqId, jsonrpc, ok = false, error = "Confirmation already pending")
                                                    return@post
                                                }
                                                pendingMessageConfirmation = PendingEmbedMessageConfirmation(
                                                    cascadeId = cid,
                                                    message = msg,
                                                    onConfirm = {
                                                        pendingMessageConfirmation = null
                                                        if (!isReleased.get()) {
                                                            activeBridgeScope.launch {
                                                                val res = inst.sendMessage(cid, msg)
                                                                if (res.isSuccess) {
                                                                    dispatchBridgeReply(reqId, jsonrpc, ok = true, resultObj = JSONObject())
                                                                } else {
                                                                    dispatchBridgeReply(reqId, jsonrpc, ok = false, error = res.exceptionOrNull()?.message)
                                                                }
                                                            }
                                                        }
                                                    },
                                                    onCancel = {
                                                        pendingMessageConfirmation = null
                                                        if (!isReleased.get() && reqId != null && reqId != JSONObject.NULL) {
                                                            dispatchBridgeReply(reqId, jsonrpc, ok = false, error = "User cancelled")
                                                        }
                                                    }
                                                )
                                            }
                                        } else {
                                            dispatchBridgeReply(reqId, jsonrpc, ok = false, error = "No active conversation bound")
                                        }
                                    }
                                    "callServerTool", "tools/call" -> {
                                        val inst = latestApiClientOverride ?: ApiClient.defaultInstance ?: return
                                        val tool = payload.optString("name").ifBlank { payload.optString("toolName") }.trim()
                                        val argsRaw = payload.opt("arguments")?.toString()
                                        val reqServer = payload.optString("serverName").trim()
                                        val reqAppUri = payload.optString("appUri").ifBlank { payload.optString("uri") }.trim()
                                        if (tool.isBlank()) return
                                        if (boundServer.isEmpty()) {
                                            dispatchBridgeReply(reqId, jsonrpc, ok = false, error = "MCP tool execution denied outside bound MCP App")
                                            return
                                        }
                                        if (reqServer.isNotEmpty() && !reqServer.equals(boundServer, ignoreCase = true)) {
                                            dispatchBridgeReply(reqId, jsonrpc, ok = false, error = "Cross-server MCP tool execution denied")
                                            return
                                        }
                                        val reqUriExplicitServer = AgentEmbedSecurityPolicy.extractExplicitMcpServer(reqAppUri)
                                        if (reqUriExplicitServer.isNotEmpty() && !reqUriExplicitServer.equals(boundServer, ignoreCase = true)) {
                                            dispatchBridgeReply(reqId, jsonrpc, ok = false, error = "Cross-server MCP appUri denied")
                                            return
                                        }
                                        if (!AgentEmbedSecurityPolicy.isToolAllowed(tool, boundServer)) {
                                            dispatchBridgeReply(reqId, jsonrpc, ok = false, error = "Tool namespace mismatch for MCP server")
                                            return
                                        }
                                        if (!mcpRateLimiter.tryAcquire()) {
                                            dispatchBridgeReply(reqId, jsonrpc, ok = false, error = "MCP tool rate limit exceeded")
                                            return
                                        }
                                        val argsEl = argsRaw?.let { runCatching { Json.parseToJsonElement(it) }.getOrNull() }
                                        val lockedAppUri = srcSnapshot.trim()
                                        val cid = if (latestIsGlobalSurface) {
                                            ""
                                        } else {
                                            cascadeSnapshot.ifBlank { ApiClient.currentCascadeId.orEmpty() }
                                        }
                                        try {
                                            activeBridgeScope.launch {
                                                try {
                                                    val res = inst.callMcpAppTool(tool, argsEl, lockedAppUri, boundServer, cid)
                                                    res.onSuccess { raw ->
                                                        dispatchBridgeReply(
                                                            reqId,
                                                            jsonrpc,
                                                            ok = true,
                                                            rawJson = raw,
                                                            unwrapToolResult = !jsonrpc.isNullOrBlank()
                                                        )
                                                    }.onFailure { err ->
                                                        dispatchBridgeReply(reqId, jsonrpc, ok = false, error = err.message)
                                                    }
                                                } finally {
                                                    mcpRateLimiter.release()
                                                }
                                            }
                                        } catch (t: Throwable) {
                                            mcpRateLimiter.release()
                                            throw t
                                        }
                                    }
                                    "resources/read" -> {
                                        val inst = latestApiClientOverride ?: ApiClient.defaultInstance ?: return
                                        val uri = payload.optString("uri").trim()
                                        val reqServer = payload.optString("serverName").trim()
                                        if (uri.isBlank()) return
                                        if (boundServer.isEmpty()) {
                                            dispatchBridgeReply(reqId, jsonrpc, ok = false, error = "MCP resource read denied outside bound MCP App")
                                            return
                                        }
                                        if (reqServer.isNotEmpty() && !reqServer.equals(boundServer, ignoreCase = true)) {
                                            dispatchBridgeReply(reqId, jsonrpc, ok = false, error = "Cross-server MCP resource read denied")
                                            return
                                        }
                                        if (!AgentEmbedSecurityPolicy.isAllowedResourceReadUri(uri, boundServer)) {
                                            dispatchBridgeReply(reqId, jsonrpc, ok = false, error = "Cross-server or disallowed MCP resource URI denied")
                                            return
                                        }
                                        if (!mcpRateLimiter.tryAcquire()) {
                                            dispatchBridgeReply(reqId, jsonrpc, ok = false, error = "MCP resource rate limit exceeded")
                                            return
                                        }
                                        try {
                                            activeBridgeScope.launch {
                                                try {
                                                    val res = inst.getMcpAppResource(uri, boundServer)
                                                    res.onSuccess { raw ->
                                                        dispatchBridgeReply(reqId, jsonrpc, ok = true, rawJson = raw)
                                                    }.onFailure { err ->
                                                        dispatchBridgeReply(reqId, jsonrpc, ok = false, error = err.message)
                                                    }
                                                } finally {
                                                    mcpRateLimiter.release()
                                                }
                                            }
                                        } catch (t: Throwable) {
                                            mcpRateLimiter.release()
                                            throw t
                                        }
                                    }
                                }
                            } catch (_: Throwable) {}
                        }
                    },
                    "AndroidAgentEmbedBridge"
                )
                addJavascriptInterface(
                    AndroidWebViewClipboardBridge(
                        appContext = ctx.applicationContext,
                        isAllowedOrigin = { activeMainOriginIsAbout.get() },
                        isReleased = { isReleased.get() },
                        hasRecentUserGesture = {
                            val t = lastEmbedTouchAtMs.get()
                            t > 0L && (android.os.SystemClock.uptimeMillis() - t) <= 3_000L
                        }
                    ),
                    GenerativeUIHtmlHelper.CLIPBOARD_BRIDGE_NAME
                )

                tag = LoadedHtmlState(targetBaseUrl, htmlContent, isDark, embedSrc, boundCascadeId, mcpContext, reloadKey, quoteLabel, isGlobalSurface)
                loadDataWithBaseURL(targetBaseUrl, enhancedHtml, "text/html", "UTF-8", null)
            }
            container.addView(created)
            } catch (t: Throwable) {
                DiagnosticLogStore.recordError("AgentEmbedView", "Embed WebView configuration failed", t)
                activeBridgeScope.cancel()
                bridgeScopeRef.compareAndSet(activeBridgeScope, null)
                WebViewSafety.releaseSafeWebView(
                    created,
                    listOf("AndroidAgentEmbedBridge", GenerativeUIHtmlHelper.CLIPBOARD_BRIDGE_NAME)
                )
                renderCrashed = true
            }
            container
        },
        update = { container ->
            if (!isReleased.get()) {
                val webView = container.getChildAt(0) as? WebView ?: return@AndroidView
                runCatching {
                    val lastState = webView.tag as? LoadedHtmlState
                    if (lastState?.url != targetBaseUrl ||
                        lastState.rawHtml != htmlContent ||
                        lastState.embedSrc != embedSrc ||
                        lastState.boundCascadeId != boundCascadeId ||
                        lastState.mcpContext != mcpContext ||
                        lastState.reloadKey != reloadKey ||
                        lastState.quoteLabel != quoteLabel ||
                        lastState.isGlobalSurface != isGlobalSurface
                    ) {
                        val reloadHtml = AgentEmbedHtmlBuilder.build(htmlContent, isDark, quoteLabel)
                        webView.tag = LoadedHtmlState(targetBaseUrl, htmlContent, isDark, embedSrc, boundCascadeId, mcpContext, reloadKey, quoteLabel, isGlobalSurface)
                        webView.loadDataWithBaseURL(targetBaseUrl, reloadHtml, "text/html", "UTF-8", null)
                    } else if (lastState.isDark != isDark) {
                        webView.tag = lastState.copy(isDark = isDark)
                        webView.evaluateJavascript(
                            GenerativeUIHtmlHelper.liveThemeUpdateJs(isDark, GenerativeUIHtmlHelper.RenderMode.INLINE_EMBED),
                            null
                        )
                        val ctxTheme = JSONObject().put("theme", if (isDark) "dark" else "light")
                        val notif = JSONObject()
                            .put("jsonrpc", "2.0")
                            .put("method", "ui/notifications/host-context-changed")
                            .put("params", ctxTheme)
                        webView.evaluateJavascript(
                            "window.dispatchEvent(new MessageEvent('message', { data: $notif, source: window.parent }));",
                            null
                        )
                    }
                }.onFailure { t ->
                    DiagnosticLogStore.recordError("AgentEmbedView", "Embed WebView update failed", t)
                }
            }
        },
        onRelease = { container ->
            pendingMessageConfirmation = null
            if (!isReleased.compareAndSet(false, true)) return@AndroidView
            bridgeScopeRef.getAndSet(null)?.cancel()
            (container.getChildAt(0) as? WebView)?.let { webView ->
                WebViewSafety.releaseSafeWebView(
                    webView,
                    listOf("AndroidAgentEmbedBridge", GenerativeUIHtmlHelper.CLIPBOARD_BRIDGE_NAME)
                )
            }
            runCatching { container.removeAllViews() }
        }
    )
    }

    pendingMessageConfirmation?.let { pending ->
        AlertDialog(
            onDismissRequest = { pending.onCancel() },
            containerColor = colors.surface,
            title = {
                Text(
                    text = "确认发送消息".loc,
                    color = colors.textPrimary,
                    fontSize = 16.sp,
                    fontWeight = FontWeight.SemiBold
                )
            },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(
                        text = "交互组件请求向当前对话发送以下消息，请确认内容无误后再发送：".loc,
                        color = colors.textSecondary,
                        fontSize = 13.sp,
                        lineHeight = 18.sp
                    )
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .heightIn(max = 240.dp)
                            .clip(RoundedCornerShape(8.dp))
                            .background(colors.surfaceVariant)
                            .border(0.7.dp, colors.border, RoundedCornerShape(8.dp))
                            .verticalScroll(rememberScrollState())
                            .padding(10.dp)
                    ) {
                        Text(
                            text = pending.message,
                            color = colors.textPrimary,
                            fontSize = 13.sp,
                            lineHeight = 18.sp
                        )
                    }
                }
            },
            confirmButton = {
                TextButton(onClick = { pending.onConfirm() }) {
                    Text(
                        text = "发送".loc,
                        color = colors.accentIndigo,
                        fontWeight = FontWeight.SemiBold
                    )
                }
            },
            dismissButton = {
                TextButton(onClick = { pending.onCancel() }) {
                    Text(
                        text = "取消".loc,
                        color = colors.textSecondary
                    )
                }
            }
        )
    }
}

/**
 * Injects Antigravity theme variables and mobile viewport into HTML content.
 */
private object AgentEmbedHtmlBuilder {
    fun build(html: String, isDark: Boolean, quoteButtonLabel: String? = null): String {
        val viewportMeta = """<meta name="viewport" content="width=device-width, initial-scale=1.0, maximum-scale=1.0, minimum-scale=1.0, user-scalable=no, viewport-fit=cover">"""

        val quoteBridgeScript = if (!quoteButtonLabel.isNullOrBlank()) {
            val safeLabelJson = JSONObject.quote(quoteButtonLabel)
            """
            <script id="antigravity-embed-quote-bridge">
              (function() {
                if (window.__mgyQuoteBridgeInstalled) return;
                window.__mgyQuoteBridgeInstalled = true;
                var LABEL = $safeLabelJson;
                var btn = null, lastText = '', rafId = 0;
                function ensureBtn() {
                  if (btn && btn.isConnected) return btn;
                  btn = document.createElement('button');
                  btn.type = 'button';
                  btn.textContent = LABEL;
                  btn.style.cssText = 'position:fixed;z-index:2147483647;display:none;align-items:center;padding:6px 11px;border:none;border-radius:999px;background:#4F46E5;color:#fff;font-size:12px;font-weight:600;line-height:1.2;font-family:sans-serif;box-shadow:0 4px 14px rgba(15,23,42,0.3);-webkit-user-select:none;user-select:none;white-space:nowrap;';
                  var pick = function(ev) {
                    ev.preventDefault();
                    ev.stopPropagation();
                    var txt = lastText;
                    hideBtn();
                    try { var sel = window.getSelection && window.getSelection(); if (sel && sel.removeAllRanges) sel.removeAllRanges(); } catch(_) {}
                    if (txt && window.AndroidAgentEmbedBridge && window.AndroidAgentEmbedBridge.postQuote) {
                      try { window.AndroidAgentEmbedBridge.postQuote(txt); } catch(_) {}
                    }
                  };
                  btn.addEventListener('touchstart', pick, { passive: false, capture: true });
                  btn.addEventListener('mousedown', pick, true);
                  (document.body || document.documentElement).appendChild(btn);
                  return btn;
                }
                function hideBtn() { lastText = ''; if (btn) btn.style.display = 'none'; }
                function updatePos() {
                  rafId = 0;
                  try {
                    var sel = window.getSelection && window.getSelection();
                    if (!sel || sel.isCollapsed || sel.rangeCount === 0) { hideBtn(); return; }
                    var raw = String(sel.toString() || '').replace(/\r\n/g, '\n').trim();
                    if (!raw || raw.length > 4000) { hideBtn(); return; }
                    var rect = sel.getRangeAt(0).getBoundingClientRect();
                    if (!rect || (rect.width === 0 && rect.height === 0)) { hideBtn(); return; }
                    lastText = raw;
                    var el = ensureBtn();
                    el.style.display = 'inline-flex';
                    var bw = el.offsetWidth || 92, bh = el.offsetHeight || 30;
                    var vw = window.innerWidth || document.documentElement.clientWidth || 320;
                    var vh = window.innerHeight || document.documentElement.clientHeight || 320;
                    var left = Math.max(8, Math.min(vw - bw - 8, rect.left + rect.width / 2 - bw / 2));
                    var top = rect.bottom + 8;
                    if (top + bh > vh - 6) top = Math.max(6, rect.top - bh - 8);
                    el.style.left = Math.round(left) + 'px';
                    el.style.top = Math.round(top) + 'px';
                  } catch(_) { hideBtn(); }
                }
                function schedule() { if (!rafId) rafId = requestAnimationFrame(updatePos); }
                document.addEventListener('selectionchange', schedule, true);
                document.addEventListener('touchend', function() { setTimeout(schedule, 80); }, true);
                document.addEventListener('mouseup', schedule, true);
                window.addEventListener('scroll', hideBtn, true);
              })();
            </script>
            """.trimIndent()
        } else {
            ""
        }

        val reporterScript = """
            <script id="antigravity-embed-injected-reporter">
              (function() {
                // Prevent gesture zoom
                document.addEventListener('gesturestart', function(e) { e.preventDefault(); }, { passive: false });
                document.addEventListener('gesturechange', function(e) { e.preventDefault(); }, { passive: false });
                document.addEventListener('gestureend', function(e) { e.preventDefault(); });

                // Phase 3: interactive postMessage bridge for sendMessage / callServerTool
                window.parent = window.parent || {};
                window.parent.postMessage = function(data) {
                  try {
                    if (window.AndroidAgentEmbedBridge && window.AndroidAgentEmbedBridge.postMessage) {
                      window.AndroidAgentEmbedBridge.postMessage(typeof data === 'string' ? data : JSON.stringify(data || {}));
                    }
                  } catch(e) {}
                };

                function reportSize() {
                  try {
                    var body = document.body;
                    var html = document.documentElement;
                    if (!body) return;
                    var card = body.firstElementChild || body;
                    var rect = card.getBoundingClientRect();
                    var h = Math.ceil(Math.max(rect.height || 0, card.scrollHeight || 0, body.scrollHeight || 0, body.offsetHeight || 0)) + 16;
                    if (!h || h < 80) {
                      h = Math.max(body.scrollHeight, body.offsetHeight, html.clientHeight, html.scrollHeight, html.offsetHeight);
                    }
                    if (h > 0 && window.AndroidAgentEmbedBridge && window.AndroidAgentEmbedBridge.postSize) {
                      window.AndroidAgentEmbedBridge.postSize(Math.round(h));
                    }
                  } catch(e) {}
                }

                function reportTitle() {
                  try {
                    var el = document.querySelector('h1, h2, h3, h4, title');
                    if (el && el.innerText) {
                      var t = el.innerText.trim();
                      if (t.length > 0 && t.length < 50 && window.AndroidAgentEmbedBridge && window.AndroidAgentEmbedBridge.postTitle) {
                        window.AndroidAgentEmbedBridge.postTitle(t);
                      }
                    }
                  } catch(e) {}
                }

                if (document.readyState === 'complete' || document.readyState === 'interactive') {
                  reportSize();
                  reportTitle();
                } else {
                  window.addEventListener('DOMContentLoaded', function() { reportSize(); reportTitle(); });
                  window.addEventListener('load', function() { reportSize(); reportTitle(); });
                }

                if (window.ResizeObserver && document.body) {
                  var ro = new ResizeObserver(function() { reportSize(); });
                  ro.observe(document.body);
                }

                try {
                  Array.from(document.images || []).forEach(function(img) {
                    if (!img.complete) {
                      img.addEventListener('load', reportSize);
                      img.addEventListener('error', reportSize);
                    }
                  });
                } catch(e) {}

                setTimeout(reportSize, 120);
                setTimeout(reportSize, 400);
                setTimeout(reportSize, 1200);
              })();
            </script>
        """.trimIndent()

        return GenerativeUIHtmlHelper.prepareInlineEmbedHtml(
            html = html,
            isDark = isDark,
            viewportMeta = viewportMeta,
            reporterScript = if (quoteBridgeScript.isNotEmpty()) "$reporterScript\n$quoteBridgeScript" else reporterScript
        )
    }
}
