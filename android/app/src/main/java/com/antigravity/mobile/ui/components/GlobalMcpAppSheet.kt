package com.antigravity.mobile.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Dashboard
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.antigravity.mobile.data.model.PluginUIEntrypointItem
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.JsonConfig
import com.antigravity.mobile.data.service.getMcpAppResource
import com.antigravity.mobile.data.service.launchMcpApp
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.AppColors
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.rememberHaptic
import kotlinx.coroutines.CancellationException
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.contentOrNull
import java.net.URLEncoder

internal object GlobalMcpAppParser {
    fun buildEffectiveEmbedSrc(resourceUri: String, serverName: String): String {
        val base = resourceUri.trim()
        if (base.isEmpty()) return ""
        val cleanServer = serverName.trim()
        if (cleanServer.isNotEmpty() && !base.contains("serverName=")) {
            val sep = if (base.contains("?")) "&" else "?"
            val encoded = URLEncoder.encode(cleanServer, "UTF-8").replace("+", "%20")
            return "$base$sep" + "serverName=$encoded"
        }
        return base
    }

    fun extractCallToolResultJson(raw: String): String {
        val trimmed = raw.trim()
        if (trimmed.isEmpty()) return ""
        val obj = runCatching {
            JsonConfig.instance.parseToJsonElement(trimmed) as? JsonObject
        }.getOrNull() ?: return trimmed

        val camel = (obj["callToolResultJson"] as? JsonPrimitive)?.contentOrNull?.trim()
        if (!camel.isNullOrEmpty()) return camel

        val snake = (obj["call_tool_result_json"] as? JsonPrimitive)?.contentOrNull?.trim()
        if (!snake.isNullOrEmpty()) return snake

        if (obj.containsKey("structuredContent") || obj.containsKey("content")) {
            return trimmed
        }
        return ""
    }

    fun extractResourceHtml(raw: String): String? {
        val trimmed = raw.trim()
        if (trimmed.isEmpty()) return null
        val obj = runCatching {
            JsonConfig.instance.parseToJsonElement(trimmed) as? JsonObject
        }.getOrNull() ?: return null

        for (key in listOf("content", "html", "text")) {
            val candidate = (obj[key] as? JsonPrimitive)?.contentOrNull
            if (!candidate.isNullOrBlank()) return candidate
        }
        val contents = obj["contents"] as? JsonArray ?: return null
        for (el in contents) {
            val item = el as? JsonObject ?: continue
            for (key in listOf("text", "html", "content")) {
                val candidate = (item[key] as? JsonPrimitive)?.contentOrNull
                if (!candidate.isNullOrBlank()) return candidate
            }
        }
        return null
    }
}

/**
 * Standalone full-screen container for launching an Antigravity UI plugin entrypoint via its
 * `global` surface:
 * - `sidecar_web_ui`: delegates directly to [SidecarBrowserDialog] (no conversation context).
 * - `mcp_app`: launches the tool via `POST /gateway/mcp/app/launch` with `{}` and empty `cascadeId`,
 *   fetches its `ui://` HTML resource via `POST /gateway/mcp/app/resource`, and hosts it inside
 *   [AgentEmbedWebViewContainer] with `isGlobalSurface = true` (omitting `message` capability).
 */
@Composable
fun GlobalMcpAppSheet(
    entrypoint: PluginUIEntrypointItem,
    apiClient: ApiClient,
    isDemoMode: Boolean = false,
    onDismiss: () -> Unit,
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()

    // Live Web UI sidecars delegate directly to SidecarBrowserDialog (full loopback proxy + toolbar).
    if (!isDemoMode && entrypoint.isSidecarWebUi) {
        val sidecarLaunch = remember(entrypoint.sidecarId, entrypoint.displayTitle, colors.isDark) {
            SidecarUrlHelper.buildLaunchForSidecarId(
                sidecarId = entrypoint.sidecarId,
                title = entrypoint.displayTitle,
                cascadeId = null,
                isDraft = true,
                isDarkTheme = colors.isDark
            )
        }
        if (sidecarLaunch != null) {
            SidecarBrowserDialog(
                launch = sidecarLaunch,
                apiClient = apiClient,
                onDismiss = onDismiss
            )
            return
        }
    }

    var htmlContent by remember(entrypoint.id) { mutableStateOf<String?>(null) }
    var mcpContext by remember(entrypoint.id) { mutableStateOf<AgentEmbedMcpContext?>(null) }
    var detectedTitle by remember(entrypoint.id) { mutableStateOf<String?>(null) }
    var isLoading by remember(entrypoint.id) { mutableStateOf(!isDemoMode) }
    var errorMessage by remember(entrypoint.id) { mutableStateOf<String?>(null) }
    var reloadKey by remember(entrypoint.id) { mutableIntStateOf(0) }
    var loadTrigger by remember(entrypoint.id) { mutableIntStateOf(0) }

    val resolvedTitle = detectedTitle?.trim()?.takeIf { it.isNotEmpty() } ?: entrypoint.displayTitle
    val effectiveEmbedSrc = remember(entrypoint.resourceUri, entrypoint.serverName) {
        GlobalMcpAppParser.buildEffectiveEmbedSrc(entrypoint.resourceUri, entrypoint.serverName)
    }

    LaunchedEffect(entrypoint.id, isDemoMode, loadTrigger) {
        if (isDemoMode) {
            isLoading = false
            errorMessage = null
            return@LaunchedEffect
        }
        if (entrypoint.isSidecarWebUi) {
            isLoading = false
            errorMessage = "插件面板加载失败".loc
            return@LaunchedEffect
        }
        if (apiClient.currentBaseUrl.isNullOrBlank()) {
            isLoading = false
            errorMessage = "未连接网关".loc
            return@LaunchedEffect
        }
        isLoading = true
        errorMessage = null
        try {
            // 1. Per Antigravity MCP App spec, global entrypoints invoke the tool with `{}` and no cascadeId.
            var toolResultJson = ""
            if (entrypoint.serverName.isNotBlank() && entrypoint.toolName.isNotBlank()) {
                val rawLaunch = apiClient.launchMcpApp(
                    serverName = entrypoint.serverName,
                    toolName = entrypoint.toolName,
                    arguments = emptyMap(),
                    cascadeId = ""
                ).getOrThrow()
                toolResultJson = GlobalMcpAppParser.extractCallToolResultJson(rawLaunch)
            }

            // 2. Fetch the `ui://` HTML resource directly from the plugin MCP server.
            val resourceUri = entrypoint.resourceUri.trim()
            if (resourceUri.isEmpty()) {
                throw IllegalStateException("插件未返回有效的 HTML 界面".loc)
            }
            val rawResource = apiClient.getMcpAppResource(
                uri = resourceUri,
                serverName = entrypoint.serverName
            ).getOrThrow()
            val html = GlobalMcpAppParser.extractResourceHtml(rawResource)
                ?: throw IllegalStateException("插件未返回有效的 HTML 界面".loc)

            mcpContext = AgentEmbedMcpContext(
                serverName = entrypoint.serverName,
                toolName = entrypoint.toolName,
                toolInput = "{}",
                toolResult = toolResultJson
            )
            htmlContent = html
            reloadKey += 1
        } catch (ce: CancellationException) {
            throw ce
        } catch (e: Exception) {
            errorMessage = e.message?.takeIf { it.isNotBlank() } ?: "全局插件视图加载失败".loc
        } finally {
            isLoading = false
        }
    }

    val layoutDirection = LocalLayoutDirection.current
    val sheetBackgroundColor = colors.background

    Dialog(
        onDismissRequest = onDismiss,
        properties = DialogProperties(
            usePlatformDefaultWidth = true,
            decorFitsSystemWindows = false,
            dismissOnBackPress = true,
            dismissOnClickOutside = false
        )
    ) {
        ConfigureFullScreenDarkDialogWindow(
            opaqueBlackBackground = true,
            lightSystemBars = !colors.isDark,
            opaqueBackgroundColor = sheetBackgroundColor.toArgb()
        )
        val rootView = LocalView.current
        val screenLocScratch = remember(rootView) { IntArray(2) }
        var rootPositionKey by remember { mutableStateOf(0L) }
        val safeSystemPadding = rememberDialogSafeSystemBarsPadding(positionKey = rootPositionKey)
        val safeTop = safeSystemPadding.calculateTopPadding()
        val safeBottom = safeSystemPadding.calculateBottomPadding()
        val safeStart = safeSystemPadding.calculateStartPadding(layoutDirection)
        val safeEnd = safeSystemPadding.calculateEndPadding(layoutDirection)
        val imeBottom = WindowInsets.ime.asPaddingValues().calculateBottomPadding()
        val effectiveBottom = maxOf(safeBottom, imeBottom)

        Surface(
            modifier = Modifier
                .fillMaxSize()
                .onGloballyPositioned { coords ->
                    rootView.getLocationOnScreen(screenLocScratch)
                    val size = coords.size
                    val key = ((screenLocScratch[0].toLong() and 0xFFFFL) shl 48) or
                        ((screenLocScratch[1].toLong() and 0xFFFFL) shl 32) or
                        ((size.width.toLong() and 0xFFFFL) shl 16) or
                        (size.height.toLong() and 0xFFFFL)
                    if (key != rootPositionKey) {
                        rootPositionKey = key
                    }
                },
            color = sheetBackgroundColor
        ) {
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(bottom = effectiveBottom)
            ) {
                // Top Bar
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .background(colors.surface)
                        .padding(
                            start = safeStart + 6.dp,
                            end = safeEnd + 6.dp,
                            top = safeTop + 6.dp,
                            bottom = 6.dp
                        ),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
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

                    Text(
                        text = resolvedTitle,
                        color = colors.textPrimary,
                        fontSize = 15.sp,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        textAlign = TextAlign.Center,
                        modifier = Modifier
                            .weight(1f)
                            .padding(horizontal = 8.dp)
                    )

                    IconButton(
                        enabled = !isLoading,
                        onClick = {
                            haptic.light()
                            reloadKey += 1
                            loadTrigger += 1
                        },
                        modifier = Modifier.size(36.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Default.Refresh,
                            contentDescription = "刷新".loc,
                            tint = if (isLoading) colors.textMuted else colors.textPrimary,
                            modifier = Modifier.size(19.dp)
                        )
                    }
                }

                if (isLoading && htmlContent != null) {
                    LinearProgressIndicator(
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(2.dp),
                        color = colors.accentIndigo,
                        trackColor = Color.Transparent
                    )
                } else {
                    HorizontalDivider(thickness = 0.5.dp, color = colors.border)
                }

                Box(
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxWidth()
                        .padding(start = safeStart, end = safeEnd)
                ) {
                    when {
                        isDemoMode -> {
                            DemoGlobalBoardPreview(
                                entrypoint = entrypoint,
                                colors = colors
                            )
                        }

                        isLoading && htmlContent == null -> {
                            Column(
                                modifier = Modifier.fillMaxSize(),
                                horizontalAlignment = Alignment.CenterHorizontally,
                                verticalArrangement = Arrangement.Center
                            ) {
                                CircularProgressIndicator(
                                    color = colors.accentIndigo,
                                    strokeWidth = 2.5.dp,
                                    modifier = Modifier.size(28.dp)
                                )
                                Spacer(modifier = Modifier.height(12.dp))
                                Text(
                                    text = "正在启动全局插件视图…".loc,
                                    fontSize = 13.5.sp,
                                    color = colors.textSecondary
                                )
                            }
                        }

                        errorMessage != null && htmlContent == null -> {
                            Column(
                                modifier = Modifier
                                    .fillMaxSize()
                                    .padding(horizontal = 28.dp),
                                horizontalAlignment = Alignment.CenterHorizontally,
                                verticalArrangement = Arrangement.Center
                            ) {
                                Icon(
                                    imageVector = Icons.Default.Warning,
                                    contentDescription = null,
                                    tint = colors.accentOrange,
                                    modifier = Modifier.size(34.dp)
                                )
                                Spacer(modifier = Modifier.height(12.dp))
                                Text(
                                    text = "全局插件视图加载失败".loc,
                                    fontSize = 15.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = colors.textPrimary,
                                    textAlign = TextAlign.Center
                                )
                                Spacer(modifier = Modifier.height(6.dp))
                                Text(
                                    text = errorMessage.orEmpty(),
                                    fontSize = 12.5.sp,
                                    color = colors.textSecondary,
                                    textAlign = TextAlign.Center
                                )
                                Spacer(modifier = Modifier.height(14.dp))
                                Button(
                                    onClick = {
                                        haptic.light()
                                        loadTrigger += 1
                                    },
                                    shape = RoundedCornerShape(10.dp),
                                    colors = ButtonDefaults.buttonColors(
                                        containerColor = colors.accentIndigo,
                                        contentColor = Color.White
                                    )
                                ) {
                                    Text(
                                        text = "重试".loc,
                                        fontSize = 13.5.sp,
                                        fontWeight = FontWeight.SemiBold
                                    )
                                }
                            }
                        }

                        htmlContent != null -> {
                            AgentEmbedWebViewContainer(
                                htmlContent = htmlContent!!,
                                isDark = colors.isDark,
                                embedSrc = effectiveEmbedSrc,
                                boundCascadeId = "",
                                mcpContext = mcpContext,
                                reloadKey = reloadKey,
                                isGlobalSurface = true,
                                apiClientOverride = apiClient,
                                modifier = Modifier.fillMaxSize(),
                                onHeightMeasured = null,
                                onTitleDetected = { title ->
                                    if (title.isNotBlank()) {
                                        detectedTitle = title
                                    }
                                },
                                onQuoteText = null
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun DemoGlobalBoardPreview(
    entrypoint: PluginUIEntrypointItem,
    colors: AppColors
) {
    val tealAccent = if (colors.isDark) Color(0xFF14B8A6) else Color(0xFF0D9488)
    val schemeBadge = if (entrypoint.isSidecarWebUi) "sidecar://" else "ui://"

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp)
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(14.dp))
                .background(colors.surface)
                .border(0.5.dp, colors.border, RoundedCornerShape(14.dp))
                .padding(horizontal = 14.dp, vertical = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            Icon(
                imageVector = Icons.Default.Dashboard,
                contentDescription = null,
                tint = tealAccent,
                modifier = Modifier.size(16.dp)
            )
            Text(
                text = "已通过 global 入口独立启动（无会话上下文）".loc,
                fontSize = 12.sp,
                fontWeight = FontWeight.Medium,
                color = colors.textSecondary,
                modifier = Modifier.weight(1f)
            )
            Box(
                modifier = Modifier
                    .clip(CircleShape)
                    .background(colors.accentIndigo.copy(alpha = 0.14f))
                    .padding(horizontal = 7.dp, vertical = 2.dp)
            ) {
                Text(
                    text = schemeBadge,
                    fontSize = 10.5.sp,
                    fontWeight = FontWeight.SemiBold,
                    fontFamily = FontFamily.Monospace,
                    color = colors.accentIndigo
                )
            }
        }

        Column(
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(16.dp))
                .background(colors.surface)
                .border(0.5.dp, colors.border, RoundedCornerShape(16.dp))
                .padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            Text(
                text = entrypoint.displayTitle,
                fontSize = 16.sp,
                fontWeight = FontWeight.SemiBold,
                color = colors.textPrimary
            )
            if (entrypoint.description.isNotBlank()) {
                Text(
                    text = entrypoint.description,
                    fontSize = 13.sp,
                    color = colors.textSecondary
                )
            }
            Text(
                text = "演示模式预览：配对真实网关后，此处会直接加载该插件的实时交互页面。".loc,
                fontSize = 13.5.sp,
                lineHeight = 20.sp,
                color = colors.textSecondary
            )
        }
    }
}
