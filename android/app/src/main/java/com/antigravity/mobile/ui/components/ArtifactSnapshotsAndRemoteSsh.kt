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
    val compat by GatewayCompatStore.state.collectAsState()

    var remotes by remember { mutableStateOf<List<RemoteHostDescriptor>>(emptyList()) }
    var connectedIds by remember { mutableStateOf<Set<String>>(emptySet()) }
    var isLoading by remember { mutableStateOf(false) }
    var sshRemotesSupported by remember { mutableStateOf(GatewayCompatStore.isAvailable(GatewayFeature.REMOTES)) }
    val showSshRemotes = sshRemotesSupported && compat.isAvailable(GatewayFeature.REMOTES)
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
                if (resp.unsupported == true || resp.supported == false) {
                    sshRemotesSupported = false
                    remotes = emptyList()
                    connectedIds = emptySet()
                    if (statusIsError) {
                        statusNotice = null
                        statusIsError = false
                    }
                    GatewayCompatStore.markUnavailable(GatewayFeature.REMOTES)
                    return@onSuccess
                }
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
        if (showSshRemotes) {
            refreshRemotes()
        }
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

    val cloudSkillsReady = remoteSkills != null
    val cloudPluginsReady = remotePlugins != null
    if (showSshRemotes || cloudSkillsReady || cloudPluginsReady || statusNotice != null) {
    Column(
        modifier = modifier
            .fillMaxWidth()
            .padding(top = 12.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        if (showSshRemotes) {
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
        }

        statusNotice?.let {
            Text(
                it,
                fontSize = 12.sp,
                color = if (statusIsError) colors.accentOrange else colors.accentGreen,
                modifier = Modifier.padding(horizontal = 4.dp)
            )
        }

        if (showSshRemotes) {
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
                        .clickable(enabled = !isConnected) {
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
        }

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
