package com.antigravity.mobile.ui.components

import android.widget.Toast
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.NavigateNext
import androidx.compose.material.icons.automirrored.filled.Subject
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.*
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.data.service.createAutomation
import com.antigravity.mobile.data.service.deleteAutomation
import com.antigravity.mobile.data.service.deleteMemory
import com.antigravity.mobile.data.service.deletePlugin
import com.antigravity.mobile.data.service.disconnectMcpOAuth
import com.antigravity.mobile.data.service.fetchMarketplaceFeatured
import com.antigravity.mobile.data.service.fetchMemories
import com.antigravity.mobile.data.service.refreshMcpServers
import com.antigravity.mobile.data.service.searchMarketplace
import com.antigravity.mobile.data.service.setDefaultPluginAuthAccount
import com.antigravity.mobile.data.service.signOutPluginAuthProvider
import com.antigravity.mobile.data.service.startMcpOAuthSignIn
import com.antigravity.mobile.data.service.startPluginAuthSignIn
import com.antigravity.mobile.data.service.toggleMcpServer
import com.antigravity.mobile.data.service.upsertMemory
import kotlinx.coroutines.delay
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.ProvideCappedFontScale
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.rememberHaptic
import kotlinx.coroutines.async
import kotlinx.coroutines.launch

@Composable
internal fun McpServerCard(
    server: McpServerState,
    isExpanded: Boolean,
    onToggleExpand: () -> Unit,
    expandedTools: Set<String>,
    onToggleTool: (String) -> Unit,
    onToggleEnabled: ((Boolean) -> Unit)? = null,
    onOpenPluginsTab: (() -> Unit)? = null,
    onStartOAuth: (() -> Unit)? = null,
    onDisconnectOAuth: (() -> Unit)? = null
) {
    val colors = AntigravityTheme.colors
    var showOverflow by remember { mutableStateOf(false) }
    var isErrorExpanded by remember(server.spec.serverName) { mutableStateOf(false) }
    val badgeColor = when (server.healthKind) {
        McpServerHealthKind.READY -> colors.accentGreen
        McpServerHealthKind.PENDING -> colors.accentIndigo
        McpServerHealthKind.NEEDS_AUTH, McpServerHealthKind.ERROR -> colors.accentOrange
        McpServerHealthKind.DISABLED, McpServerHealthKind.DISABLED_BY_ADMIN -> colors.textMuted
    }
    val hasTools = !server.tools.isNullOrEmpty()

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(12.dp))
            .background(colors.surface)
            .border(1.dp, colors.border, RoundedCornerShape(12.dp))
            .padding(12.dp)
    ) {
        // Server header
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clickable(enabled = hasTools) { onToggleExpand() },
            verticalAlignment = Alignment.CenterVertically
        ) {
            Column(
                modifier = Modifier
                    .weight(1f)
                    .padding(end = 8.dp)
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Text(
                        text = server.spec.serverName,
                        fontSize = 15.5.sp,
                        fontWeight = FontWeight.Bold,
                        color = colors.textPrimary,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false)
                    )
                    server.serverInfo?.version?.takeIf { it.isNotBlank() }?.let { ver ->
                        Text(
                            text = "v$ver",
                            fontSize = 10.5.sp,
                            fontFamily = FontFamily.Monospace,
                            color = colors.textSecondary,
                            maxLines = 1,
                            modifier = Modifier
                                .clip(RoundedCornerShape(4.dp))
                                .background(colors.surfaceVariant)
                                .padding(horizontal = 4.dp, vertical = 1.dp)
                        )
                    }
                }
            }
            // Status badge
            Row(
                verticalAlignment = Alignment.CenterVertically,
                modifier = Modifier
                    .clip(RoundedCornerShape(10.dp))
                    .background(badgeColor.copy(alpha = 0.12f))
                    .padding(horizontal = 6.dp, vertical = 2.dp)
            ) {
                Box(
                    modifier = Modifier
                        .size(6.dp)
                        .clip(CircleShape)
                        .background(badgeColor)
                )
                Spacer(modifier = Modifier.width(4.dp))
                Text(
                    text = server.statusTitle,
                    fontSize = 11.sp,
                    fontWeight = FontWeight.Medium,
                    maxLines = 1,
                    color = badgeColor
                )
            }
            if (onToggleEnabled != null && server.canToggle) {
                Spacer(modifier = Modifier.width(6.dp))
                Switch(
                    checked = !server.isDisabled,
                    onCheckedChange = { onToggleEnabled(it) },
                    modifier = Modifier.padding(end = 4.dp)
                )
            }
            if (onStartOAuth != null || onDisconnectOAuth != null || (onOpenPluginsTab != null && (server.spec.isPluginManaged || server.needsPluginSignIn == true))) {
                Box {
                    IconButton(onClick = { showOverflow = true }, modifier = Modifier.size(26.dp)) {
                        Icon(
                            imageVector = Icons.Default.MoreVert,
                            contentDescription = "更多操作".loc,
                            tint = colors.textMuted,
                            modifier = Modifier.size(16.dp)
                        )
                    }
                    DropdownMenu(
                        expanded = showOverflow,
                        onDismissRequest = { showOverflow = false },
                        containerColor = colors.surface
                    ) {
                        if (onOpenPluginsTab != null && (server.spec.isPluginManaged || server.needsPluginSignIn == true)) {
                            DropdownMenuItem(
                                text = {
                                    Text(
                                        if (server.needsPluginSignIn == true) "前往插件登录".loc else "前往插件管理".loc,
                                        fontSize = 13.5.sp
                                    )
                                },
                                onClick = { showOverflow = false; onOpenPluginsTab() }
                            )
                        }
                        if (onStartOAuth != null) {
                            DropdownMenuItem(
                                text = { Text("OAuth 登录认证".loc, fontSize = 13.5.sp) },
                                onClick = { showOverflow = false; onStartOAuth() }
                            )
                        }
                        if (onDisconnectOAuth != null) {
                            DropdownMenuItem(
                                text = { Text("断开 OAuth 认证".loc, fontSize = 13.5.sp, color = colors.accentRed) },
                                onClick = { showOverflow = false; onDisconnectOAuth() }
                            )
                        }
                    }
                }
            }
            if (hasTools) {
                Icon(
                    imageVector = if (isExpanded) Icons.Default.KeyboardArrowUp else Icons.Default.KeyboardArrowDown,
                    contentDescription = null,
                    tint = colors.textMuted,
                    modifier = Modifier.size(18.dp)
                )
            }
        }

        if (!server.instructions.isNullOrEmpty()) {
            Spacer(modifier = Modifier.height(4.dp))
            Text(
                text = server.instructions,
                fontSize = 12.5.sp,
                color = colors.textSecondary,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis
            )
        }

        val pluginLabel = server.spec.pluginName?.trim().orEmpty()
        val endpointLabel = server.spec.displayEndpoint?.trim().orEmpty()
        val pluginSingular = when (L10n.currentLang) {
            L10n.AppLang.ZH, L10n.AppLang.ZH_HANT -> "插件"
            L10n.AppLang.JA -> "プラグイン"
            L10n.AppLang.TR -> "Eklenti"
            L10n.AppLang.VI -> "Plugin"
            L10n.AppLang.KO -> "플러그인"
            L10n.AppLang.RU -> "Плагин"
            L10n.AppLang.TH -> "ปลั๊กอิน"
            L10n.AppLang.PL -> "Wtyczka"
            L10n.AppLang.AR -> "إضافة"
            L10n.AppLang.UK -> "Плагін"
            L10n.AppLang.HE -> "תוסף"
            L10n.AppLang.MS -> "Pemalam"
            L10n.AppLang.PT_BR, L10n.AppLang.ES, L10n.AppLang.DE, L10n.AppLang.FR, L10n.AppLang.ID, L10n.AppLang.IT, L10n.AppLang.EN -> "Plugin"
        }
        val subtitleLine = when {
            pluginLabel.isNotEmpty() && endpointLabel.isNotEmpty() -> "$pluginSingular · $pluginLabel · $endpointLabel"
            pluginLabel.isNotEmpty() -> "$pluginSingular · $pluginLabel"
            endpointLabel.isNotEmpty() -> endpointLabel
            else -> ""
        }
        if (subtitleLine.isNotEmpty()) {
            Spacer(modifier = Modifier.height(3.dp))
            Text(
                text = subtitleLine,
                fontSize = 11.sp,
                fontFamily = FontFamily.Monospace,
                color = colors.textMuted,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
        }

        if (!server.isDisabled && !server.isDisabledByAdmin && (server.healthKind == McpServerHealthKind.NEEDS_AUTH || server.primaryErrorText != null)) {
            val detailText = server.primaryErrorText
                ?: if (server.needsPluginSignIn == true) "需要插件账号登录后才能加载工具".loc
                else "需要完成 OAuth 授权后才能加载工具".loc
            Spacer(modifier = Modifier.height(6.dp))
            Text(
                text = detailText,
                fontSize = 12.sp,
                color = colors.accentOrange,
                maxLines = if (isErrorExpanded) Int.MAX_VALUE else 3,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.clickable { isErrorExpanded = !isErrorExpanded }
            )
            if (server.needsPluginSignIn == true && onOpenPluginsTab != null) {
                Spacer(modifier = Modifier.height(6.dp))
                OutlinedButton(
                    onClick = onOpenPluginsTab,
                    contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                    modifier = Modifier.heightIn(min = 30.dp)
                ) {
                    Text("前往插件登录".loc, fontSize = 12.sp, color = colors.accentIndigo)
                }
            } else if (!server.authUrl.isNullOrBlank() && onStartOAuth != null) {
                Spacer(modifier = Modifier.height(6.dp))
                OutlinedButton(
                    onClick = onStartOAuth,
                    contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                    modifier = Modifier.heightIn(min = 30.dp)
                ) {
                    Text("OAuth 授权".loc, fontSize = 12.sp, color = colors.accentIndigo)
                }
            }
        } else if (!hasTools) {
            val emptyHint = when {
                server.isDisabledByAdmin -> "管理员策略已禁用此 MCP 服务".loc
                server.isDisabled -> "服务已停用".loc
                server.healthKind == McpServerHealthKind.PENDING -> "正在连接服务并加载工具…".loc
                else -> "暂无注册工具".loc
            }
            Spacer(modifier = Modifier.height(6.dp))
            Text(
                text = emptyHint,
                fontSize = 12.sp,
                color = colors.textMuted
            )
        }

        // Tools list
        AnimatedVisibility(visible = hasTools && isExpanded) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = 10.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                HorizontalDivider(color = colors.border.copy(alpha = 0.5f))
                Text(
                    text = "可用工具清单 (%d)".loc(server.toolCount),
                    fontSize = 12.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = colors.accentIndigo
                )

                server.tools?.forEach { tool ->
                    McpToolItem(
                        tool = tool,
                        isExpanded = expandedTools.contains(tool.id),
                        onToggle = { onToggleTool(tool.id) }
                    )
                }
            }
        }
    }
}

@Composable
internal fun McpToolItem(
    tool: McpToolDefinition,
    isExpanded: Boolean,
    onToggle: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val params = remember(tool) { tool.parseParameters() }

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(8.dp))
            .background(colors.surfaceVariant.copy(alpha = 0.5f))
            .clickable { onToggle() }
            .padding(8.dp)
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Text(
                text = tool.name,
                fontSize = 13.sp,
                fontWeight = FontWeight.SemiBold,
                fontFamily = FontFamily.Monospace,
                color = colors.textPrimary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f, fill = false)
            )
            if (params.isNotEmpty()) {
                Spacer(modifier = Modifier.width(6.dp))
                Text(
                    text = "${params.size} 参数".loc,
                    fontSize = 10.sp,
                    color = colors.accentIndigo,
                    maxLines = 1,
                    softWrap = false,
                    modifier = Modifier
                        .clip(RoundedCornerShape(4.dp))
                        .background(colors.accentIndigo.copy(alpha = 0.12f))
                        .padding(horizontal = 4.dp, vertical = 1.dp)
                )
            }
            Spacer(modifier = Modifier.weight(1f))
            Icon(
                imageVector = if (isExpanded) Icons.Default.ExpandLess else Icons.Default.ExpandMore,
                contentDescription = null,
                tint = colors.textMuted,
                modifier = Modifier.size(16.dp)
            )
        }

        if (!tool.description.isNullOrEmpty()) {
            Spacer(modifier = Modifier.height(2.dp))
            Text(
                text = tool.description,
                fontSize = 11.5.sp,
                color = colors.textSecondary,
                maxLines = if (isExpanded) Int.MAX_VALUE else 2,
                overflow = TextOverflow.Ellipsis
            )
        }

        // Expanded parameters
        if (isExpanded) {
            Spacer(modifier = Modifier.height(6.dp))
            if (params.isEmpty()) {
                Text(
                    text = "无输入参数（直接调用）".loc,
                    fontSize = 11.sp,
                    color = colors.textMuted
                )
            } else {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(6.dp))
                        .background(colors.surface)
                        .padding(8.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Text(
                        text = "参数定义：".loc,
                        fontSize = 11.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = colors.textSecondary
                    )
                    params.forEach { param ->
                        Column(modifier = Modifier.fillMaxWidth()) {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Text(
                                    text = param.name,
                                    fontSize = 11.5.sp,
                                    fontFamily = FontFamily.Monospace,
                                    fontWeight = FontWeight.Medium,
                                    color = colors.textPrimary
                                )
                                if (param.isRequired) {
                                    Spacer(modifier = Modifier.width(4.dp))
                                    Text(
                                        text = "必填".loc,
                                        fontSize = 9.sp,
                                        fontWeight = FontWeight.Bold,
                                        color = colors.accentRed,
                                        modifier = Modifier
                                            .clip(RoundedCornerShape(3.dp))
                                            .background(colors.accentRed.copy(alpha = 0.12f))
                                            .padding(horizontal = 3.dp, vertical = 0.5.dp)
                                    )
                                }
                                Spacer(modifier = Modifier.width(4.dp))
                                Text(
                                    text = "(${param.type})",
                                    fontSize = 10.5.sp,
                                    fontFamily = FontFamily.Monospace,
                                    color = colors.textSecondary
                                )
                                param.defaultValue?.let { def ->
                                    Spacer(modifier = Modifier.weight(1f))
                                    Text(
                                        text = "默认: %s".loc(def),
                                        fontSize = 10.sp,
                                        color = colors.textMuted,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                            }
                            if (param.description.isNotEmpty()) {
                                Text(
                                    text = param.description,
                                    fontSize = 11.sp,
                                    color = colors.textSecondary,
                                    modifier = Modifier.padding(start = 6.dp, top = 1.dp)
                                )
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
internal fun SkillCard(
    skill: SkillInfo,
    onClick: () -> Unit
) {
    val colors = AntigravityTheme.colors
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(10.dp))
            .background(colors.surface)
            .border(1.dp, colors.border, RoundedCornerShape(10.dp))
            .clickable { onClick() }
            .padding(12.dp)
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Text(
                text = skill.name,
                fontSize = 14.5.sp,
                fontWeight = FontWeight.Bold,
                color = colors.textPrimary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f, fill = false)
            )
            Spacer(modifier = Modifier.width(6.dp))
            Text(
                text = skill.locationCategory,
                fontSize = 10.sp,
                color = if (skill.isBuiltin) colors.textSecondary else colors.accentIndigo,
                maxLines = 1,
                softWrap = false,
                modifier = Modifier
                    .clip(RoundedCornerShape(4.dp))
                    .background(if (skill.isBuiltin) colors.surfaceVariant else colors.accentIndigo.copy(alpha = 0.12f))
                    .padding(horizontal = 4.dp, vertical = 1.5.dp)
            )
            Spacer(modifier = Modifier.weight(1f))
            Icon(
                imageVector = Icons.AutoMirrored.Filled.NavigateNext,
                contentDescription = null,
                tint = colors.textMuted,
                modifier = Modifier.size(16.dp)
            )
        }

        if (!skill.description.isNullOrEmpty()) {
            Spacer(modifier = Modifier.height(3.dp))
            Text(
                text = skill.description,
                fontSize = 12.sp,
                color = colors.textSecondary,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis
            )
        }

        if (!skill.path.isNullOrEmpty()) {
            Spacer(modifier = Modifier.height(2.dp))
            Text(
                text = skill.path,
                fontSize = 10.sp,
                fontFamily = FontFamily.Monospace,
                color = colors.textMuted,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
        }
    }
}

@Composable
internal fun GlobalBackgroundTaskCard(
    task: GlobalBackgroundTaskItem,
    isCurrentSession: Boolean,
    isStopping: Boolean,
    isLogExpanded: Boolean,
    isLoadingLog: Boolean,
    logContent: String?,
    isCopied: Boolean,
    onCopyCommand: () -> Unit,
    onToggleLog: () -> Unit,
    onRefreshLog: () -> Unit,
    onStop: () -> Unit,
    onSelectSession: (() -> Unit)?
) {
    val colors = AntigravityTheme.colors
    val badgeTitle = when {
        task.isDaemon -> "常驻守护".loc
        task.toolName == "schedule" -> "定时任务".loc
        else -> "后台命令".loc
    }
    val badgeColor = when {
        task.isDaemon -> colors.accentBlue
        task.toolName == "schedule" -> colors.accentOrange
        else -> colors.accentIndigo
    }

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(12.dp))
            .background(colors.surface)
            .border(1.dp, colors.border, RoundedCornerShape(12.dp))
            .padding(12.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        // 1. Header Row: Badge + Title + Elapsed + Stop Button
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            Text(
                text = badgeTitle,
                fontSize = 10.5.sp,
                fontWeight = FontWeight.SemiBold,
                color = badgeColor,
                maxLines = 1,
                softWrap = false,
                modifier = Modifier
                    .clip(CircleShape)
                    .background(badgeColor.copy(alpha = 0.14f))
                    .padding(horizontal = 7.dp, vertical = 2.dp)
            )
            Text(
                text = task.displayTitle,
                fontSize = 14.sp,
                fontWeight = FontWeight.SemiBold,
                color = colors.textPrimary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f)
            )
            task.elapsedText?.let { elapsed ->
                Text(
                    text = elapsed,
                    fontSize = 11.sp,
                    fontFamily = FontFamily.Monospace,
                    color = colors.textSecondary,
                    modifier = Modifier
                        .clip(CircleShape)
                        .background(colors.surfaceVariant)
                        .padding(horizontal = 6.dp, vertical = 2.dp)
                )
            }
            if (isStopping) {
                CircularProgressIndicator(
                    color = colors.accentRed,
                    strokeWidth = 2.dp,
                    modifier = Modifier.size(18.dp)
                )
            } else {
                Icon(
                    imageVector = Icons.Default.StopCircle,
                    contentDescription = "停止任务".loc,
                    tint = colors.accentRed,
                    modifier = Modifier
                        .size(22.dp)
                        .clip(CircleShape)
                        .clickable { onStop() }
                )
            }
        }

        // 2. Session & Workspace Row
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(8.dp))
                .background(colors.surfaceVariant.copy(alpha = 0.7f))
                .let { mod ->
                    if (!isCurrentSession && onSelectSession != null) {
                        mod.clickable { onSelectSession() }
                    } else mod
                }
                .padding(horizontal = 8.dp, vertical = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(5.dp)
        ) {
            Icon(
                imageVector = if (isCurrentSession) Icons.Default.ChatBubble else Icons.Default.Folder,
                contentDescription = null,
                tint = colors.accentIndigo,
                modifier = Modifier.size(13.dp)
            )
            if (!task.workspaceName.isNullOrBlank()) {
                Text(
                    text = task.workspaceName,
                    fontSize = 11.5.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = colors.accentIndigo,
                    maxLines = 1
                )
                Text(
                    text = "·",
                    fontSize = 11.5.sp,
                    color = colors.textMuted
                )
            }
            Text(
                text = task.conversationTitle,
                fontSize = 12.sp,
                color = colors.textSecondary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f)
            )
            if (!isCurrentSession && onSelectSession != null) {
                Text(
                    text = "跳转会话 ›".loc,
                    fontSize = 11.sp,
                    fontWeight = FontWeight.Medium,
                    color = colors.accentIndigo,
                    maxLines = 1,
                    softWrap = false
                )
            }
        }

        // 3. Command Line + Action Buttons
        if (task.commandLine.isNotBlank()) {
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(8.dp))
                        .background(colors.codeBlockBg)
                        .padding(8.dp)
                ) {
                    Text(
                        text = task.commandLine,
                        fontSize = 11.5.sp,
                        fontFamily = FontFamily.Monospace,
                        color = colors.textPrimary,
                        maxLines = 3,
                        overflow = TextOverflow.Ellipsis
                    )
                }

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(14.dp)
                ) {
                    Row(
                        modifier = Modifier
                            .clip(RoundedCornerShape(4.dp))
                            .clickable { onCopyCommand() }
                            .padding(vertical = 2.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                    ) {
                        Icon(
                            imageVector = if (isCopied) Icons.Default.Check else Icons.Default.ContentCopy,
                            contentDescription = null,
                            tint = if (isCopied) colors.accentGreen else colors.textSecondary,
                            modifier = Modifier.size(13.dp)
                        )
                        Text(
                            text = if (isCopied) "已复制命令".loc else "复制命令".loc,
                            fontSize = 11.5.sp,
                            fontWeight = FontWeight.Medium,
                            color = if (isCopied) colors.accentGreen else colors.textSecondary
                        )
                    }

                    if (!task.logUri.isNullOrBlank()) {
                        Row(
                            modifier = Modifier
                                .clip(RoundedCornerShape(4.dp))
                                .clickable { onToggleLog() }
                                .padding(vertical = 2.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.dp)
                        ) {
                            Icon(
                                imageVector = Icons.AutoMirrored.Filled.Subject,
                                contentDescription = null,
                                tint = colors.accentIndigo,
                                modifier = Modifier.size(13.dp)
                            )
                            Text(
                                text = if (isLogExpanded) "收起终端日志".loc else "查看最新终端日志".loc,
                                fontSize = 11.5.sp,
                                fontWeight = FontWeight.Medium,
                                color = colors.accentIndigo
                            )
                        }
                    }

                    if (isLogExpanded) {
                        Spacer(modifier = Modifier.weight(1f))
                        Row(
                            modifier = Modifier
                                .clip(RoundedCornerShape(4.dp))
                                .clickable { onRefreshLog() }
                                .padding(vertical = 2.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(3.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Default.Refresh,
                                contentDescription = null,
                                tint = colors.textSecondary,
                                modifier = Modifier.size(12.dp)
                            )
                            Text(
                                text = "刷新".loc,
                                fontSize = 11.sp,
                                color = colors.textSecondary
                            )
                        }
                    }
                }
            }
        }

        // 4. Expanded Log Output Tail
        if (isLogExpanded) {
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .heightIn(max = 160.dp)
                    .clip(RoundedCornerShape(8.dp))
                    .background(colors.codeBlockBg)
                    .padding(8.dp)
            ) {
                if (isLoadingLog && logContent == null) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        CircularProgressIndicator(
                            color = colors.accentIndigo,
                            strokeWidth = 1.8.dp,
                            modifier = Modifier.size(14.dp)
                        )
                        Text(
                            text = "正在读取日志尾部...".loc,
                            fontSize = 11.5.sp,
                            color = colors.textSecondary
                        )
                    }
                } else {
                    val trimmed = logContent?.trim().orEmpty()
                    Text(
                        text = trimmed.ifEmpty { "（暂无终端日志输出）".loc },
                        fontSize = 11.sp,
                        fontFamily = FontFamily.Monospace,
                        color = colors.textPrimary,
                        modifier = Modifier.verticalScroll(rememberScrollState())
                    )
                }
            }
        }
    }
}

@Composable
internal fun PluginUpdateCard(
    update: PluginUpdateItem,
    isUpgrading: Boolean,
    isDismissing: Boolean,
    onUpgrade: () -> Unit,
    onDismissUpdate: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val versionText = listOfNotNull(
        update.installedVersion?.takeIf { it.isNotBlank() }?.let { "v$it" },
        update.availableVersion?.takeIf { it.isNotBlank() }?.let { "v$it" }
    ).joinToString(" → ")

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(10.dp))
            .background(colors.surface)
            .border(0.5.dp, colors.border, RoundedCornerShape(10.dp))
            .padding(horizontal = 12.dp, vertical = 9.dp),
        verticalArrangement = Arrangement.spacedBy(6.dp)
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Column(modifier = Modifier.weight(1f).padding(end = 8.dp)) {
                Text(
                    text = update.name.ifBlank { update.pluginId },
                    color = colors.textPrimary,
                    fontSize = 13.5.sp,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
                if (versionText.isNotEmpty()) {
                    Text(
                        text = versionText,
                        color = colors.accentIndigo,
                        fontSize = 11.sp,
                        fontFamily = FontFamily.Monospace,
                        maxLines = 1
                    )
                }
            }
            Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
                Button(
                    enabled = !isUpgrading && !isDismissing,
                    onClick = onUpgrade,
                    contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                    modifier = Modifier.heightIn(min = 28.dp)
                ) {
                    if (isUpgrading) {
                        CircularProgressIndicator(modifier = Modifier.size(12.dp), strokeWidth = 1.5.dp)
                    } else {
                        Text("更新".loc, fontSize = 11.5.sp, maxLines = 1, softWrap = false)
                    }
                }
                OutlinedButton(
                    enabled = !isUpgrading && !isDismissing,
                    onClick = onDismissUpdate,
                    contentPadding = PaddingValues(horizontal = 8.dp, vertical = 4.dp),
                    modifier = Modifier.heightIn(min = 28.dp)
                ) {
                    if (isDismissing) {
                        CircularProgressIndicator(modifier = Modifier.size(12.dp), strokeWidth = 1.5.dp)
                    } else {
                        Text("忽略".loc, fontSize = 11.5.sp, color = colors.textSecondary, maxLines = 1, softWrap = false)
                    }
                }
            }
        }
        if (update.description.isNotBlank()) {
            Text(
                text = update.description,
                color = colors.textSecondary,
                fontSize = 12.sp,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis
            )
        }
    }
}

@Composable
internal fun McpPluginCard(
    plugin: CascadePluginItem,
    isInstalling: Boolean,
    onInstall: () -> Unit,
    onOpenSwarm: (() -> Unit)? = null,
    onOpenWebPanel: (() -> Unit)? = null,
    onUninstall: (() -> Unit)? = null
) {
    val colors = AntigravityTheme.colors

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(10.dp))
            .background(colors.surface)
            .border(0.5.dp, colors.border, RoundedCornerShape(10.dp))
            .padding(12.dp),
        verticalArrangement = Arrangement.spacedBy(6.dp)
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
            modifier = Modifier.fillMaxWidth()
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp),
                modifier = Modifier.weight(1f)
            ) {
                Text(
                    text = plugin.name,
                    color = colors.textPrimary,
                    fontSize = 14.5.sp,
                    fontWeight = FontWeight.Bold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false)
                )
                if (plugin.installed) {
                    val statusLabel = when {
                        plugin.blockedByOrgPolicy -> "组织禁用".loc
                        plugin.needsReview -> "待审核".loc
                        plugin.enabled -> "已启用".loc
                        else -> "已停用".loc
                    }
                    val statusColor = when {
                        plugin.blockedByOrgPolicy || plugin.needsReview -> colors.accentOrange
                        plugin.enabled -> colors.accentGreen
                        else -> colors.textSecondary
                    }
                    val statusBg = when {
                        plugin.blockedByOrgPolicy || plugin.needsReview -> colors.accentOrange.copy(alpha = 0.14f)
                        plugin.enabled -> colors.accentGreen.copy(alpha = 0.12f)
                        else -> colors.surfaceVariant
                    }
                    Box(
                        modifier = Modifier
                            .clip(CircleShape)
                            .background(statusBg)
                            .padding(horizontal = 6.dp, vertical = 2.dp)
                    ) {
                        Text(
                            text = statusLabel,
                            color = statusColor,
                            fontSize = 10.5.sp,
                            fontWeight = FontWeight.Medium,
                            maxLines = 1,
                            softWrap = false
                        )
                    }
                    if (!plugin.updateAvailableVersion.isNullOrBlank()) {
                        Box(
                            modifier = Modifier
                                .clip(CircleShape)
                                .background(colors.accentIndigo.copy(alpha = 0.14f))
                                .padding(horizontal = 6.dp, vertical = 2.dp)
                        ) {
                            Text(
                                text = "${"有更新".loc} v${plugin.updateAvailableVersion}",
                                color = colors.accentIndigo,
                                fontSize = 10.5.sp,
                                fontWeight = FontWeight.Medium,
                                maxLines = 1,
                                softWrap = false
                            )
                        }
                    }
                }
            }

            if (!plugin.installed) {
                Button(
                    onClick = onInstall,
                    enabled = !isInstalling,
                    contentPadding = PaddingValues(horizontal = 12.dp, vertical = 4.dp),
                    modifier = Modifier.heightIn(min = 28.dp)
                ) {
                    if (isInstalling) {
                        CircularProgressIndicator(modifier = Modifier.size(12.dp), strokeWidth = 1.5.dp)
                    } else {
                        Text("安装".loc, fontSize = 11.5.sp, maxLines = 1, softWrap = false)
                    }
                }
            } else if (onOpenSwarm != null || onOpenWebPanel != null) {
                val openAction = onOpenSwarm ?: onOpenWebPanel!!
                Row(horizontalArrangement = Arrangement.spacedBy(4.dp), verticalAlignment = Alignment.CenterVertically) {
                    Button(
                        onClick = openAction,
                        contentPadding = PaddingValues(horizontal = 12.dp, vertical = 4.dp),
                        modifier = Modifier.heightIn(min = 28.dp)
                    ) {
                        Text("打开看板".loc, fontSize = 11.5.sp, maxLines = 1, softWrap = false)
                    }
                    if (onUninstall != null) {
                        IconButton(onClick = onUninstall, modifier = Modifier.size(28.dp)) {
                            Icon(Icons.Default.DeleteOutline, contentDescription = "卸载插件".loc, tint = colors.accentRed, modifier = Modifier.size(17.dp))
                        }
                    }
                }
            } else if (onUninstall != null) {
                IconButton(onClick = onUninstall, modifier = Modifier.size(28.dp)) {
                    Icon(Icons.Default.DeleteOutline, contentDescription = "卸载插件".loc, tint = colors.accentRed, modifier = Modifier.size(17.dp))
                }
            }
        }

        Text(
            text = plugin.effectiveId,
            color = colors.textSecondary,
            fontSize = 11.sp,
            fontFamily = FontFamily.Monospace
        )

        if (plugin.description.isNotBlank()) {
            Text(
                text = plugin.description,
                color = colors.textSecondary,
                fontSize = 12.5.sp,
                maxLines = 3,
                overflow = TextOverflow.Ellipsis
            )
        }
    }
}

@Composable
internal fun AutomationCard(
    sidecar: AutomationSidecarItem,
    isManaging: Boolean,
    onOpenDetail: () -> Unit,
    onEditPrompt: () -> Unit,
    onDelete: () -> Unit,
    onToggle: () -> Unit,
    onRunNow: (() -> Unit)? = null
) {
    val colors = AntigravityTheme.colors
    val isRunning = sidecar.isRunning
    val hasError = sidecar.status.equals("ERROR", ignoreCase = true) || !sidecar.lastError.isNullOrBlank()
    var menuExpanded by remember { mutableStateOf(false) }

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(14.dp))
            .background(colors.surface)
            .border(0.5.dp, colors.border, RoundedCornerShape(14.dp))
            .clickable { onOpenDetail() }
            .padding(14.dp),
        verticalArrangement = Arrangement.spacedBy(7.dp)
    ) {
        // Line 1: Title + Error badge + Run Now + Switch + Quick Overflow Menu
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
            modifier = Modifier.fillMaxWidth()
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp),
                modifier = Modifier.weight(1f)
            ) {
                Text(
                    text = sidecar.name.ifBlank { sidecar.targetSidecarId },
                    color = colors.textPrimary,
                    fontSize = 15.sp,
                    fontWeight = FontWeight.Bold,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false)
                )
                if (hasError) {
                    Icon(
                        imageVector = Icons.Default.Error,
                        contentDescription = null,
                        tint = Color(0xFFF44336),
                        modifier = Modifier.size(15.dp)
                    )
                }
            }

            Spacer(modifier = Modifier.width(6.dp))

            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                if (isRunning && onRunNow != null) {
                    Box(
                        modifier = Modifier
                            .size(28.dp)
                            .clip(CircleShape)
                            .background(colors.accentIndigo.copy(alpha = 0.12f))
                            .clickable(enabled = !isManaging, onClick = onRunNow),
                        contentAlignment = Alignment.Center
                    ) {
                        Icon(
                            imageVector = Icons.Default.PlayArrow,
                            contentDescription = "立即运行".loc,
                            tint = colors.accentIndigo,
                            modifier = Modifier.size(16.dp)
                        )
                    }
                }
                if (isManaging) {
                    CircularProgressIndicator(
                        modifier = Modifier.size(18.dp).padding(2.dp),
                        strokeWidth = 2.dp,
                        color = colors.accentIndigo
                    )
                } else {
                    Switch(
                        checked = isRunning,
                        onCheckedChange = { onToggle() },
                        modifier = Modifier.height(28.dp)
                    )
                }
                Box {
                    IconButton(
                        onClick = { menuExpanded = true },
                        modifier = Modifier.size(28.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Default.MoreVert,
                            contentDescription = "更多操作".loc,
                            tint = colors.textSecondary,
                            modifier = Modifier.size(17.dp)
                        )
                    }
                    DropdownMenu(
                        expanded = menuExpanded,
                        onDismissRequest = { menuExpanded = false },
                        containerColor = colors.surface
                    ) {
                        DropdownMenuItem(
                            text = { Text("编辑执行指令".loc) },
                            leadingIcon = { Icon(Icons.Default.Edit, contentDescription = null) },
                            onClick = {
                                menuExpanded = false
                                onEditPrompt()
                            }
                        )
                        DropdownMenuItem(
                            text = { Text("任务详情".loc) },
                            leadingIcon = { Icon(Icons.Default.Info, contentDescription = null) },
                            onClick = {
                                menuExpanded = false
                                onOpenDetail()
                            }
                        )
                        if (isRunning && onRunNow != null) {
                            DropdownMenuItem(
                                text = { Text("立即运行".loc) },
                                leadingIcon = { Icon(Icons.Default.PlayArrow, contentDescription = null) },
                                onClick = {
                                    menuExpanded = false
                                    onRunNow()
                                }
                            )
                        }
                        HorizontalDivider()
                        DropdownMenuItem(
                            text = { Text("删除任务".loc, color = Color(0xFFF44336)) },
                            leadingIcon = { Icon(Icons.Default.Delete, contentDescription = null, tint = Color(0xFFF44336)) },
                            onClick = {
                                menuExpanded = false
                                onDelete()
                            }
                        )
                    }
                }
            }
        }

        // Line 2: Schedule summary + Project tag
        if (!sidecar.cronExpression.isNullOrBlank() || !sidecar.projectName.isNullOrBlank()) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                if (!sidecar.cronExpression.isNullOrBlank()) {
                    Icon(
                        imageVector = Icons.Default.Schedule,
                        contentDescription = null,
                        tint = colors.textSecondary,
                        modifier = Modifier.size(11.dp)
                    )
                    Text(
                        text = AutomationCronHelper.humanSummary(sidecar.cronExpression),
                        color = colors.textSecondary,
                        fontSize = 11.5.sp,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
                if (!sidecar.projectName.isNullOrBlank()) {
                    Text(
                        text = "· ${sidecar.projectName}",
                        color = colors.textSecondary,
                        fontSize = 11.5.sp,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }
        }

        // Line 2.5: Active startup / runtime error message (Antigravity 2.41 parity)
        val errText = sidecar.lastError?.trim().orEmpty()
        if (errText.isNotEmpty()) {
            Text(
                text = errText,
                color = colors.accentRed,
                fontSize = 11.5.sp,
                lineHeight = 16.sp,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis
            )
        }

        // Line 3: Next & Last Run Times (hide misleading nextRunAt when automation has active error)
        if ((!hasError && isRunning && !sidecar.nextRunAt.isNullOrBlank()) || !sidecar.lastRunAt.isNullOrBlank()) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(10.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                if (!hasError && isRunning && !sidecar.nextRunAt.isNullOrBlank()) {
                    Text(
                        text = "下次: %s".loc(sidecar.nextRunAt),
                        color = colors.textSecondary,
                        fontSize = 11.sp,
                        fontFamily = FontFamily.Monospace,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
                if (!sidecar.lastRunAt.isNullOrBlank()) {
                    Text(
                        text = "上次: %s".loc(sidecar.lastRunAt),
                        color = colors.textMuted,
                        fontSize = 11.sp,
                        fontFamily = FontFamily.Monospace,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }
        }

        // Line 4: Prompt / Description preview
        val desc = sidecar.description.takeIf { !it.isNullOrBlank() } ?: sidecar.prompt
        if (!desc.isNullOrBlank()) {
            Text(
                text = desc,
                color = colors.textSecondary,
                fontSize = 12.5.sp,
                lineHeight = 17.sp,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis
            )
        }
    }
}
