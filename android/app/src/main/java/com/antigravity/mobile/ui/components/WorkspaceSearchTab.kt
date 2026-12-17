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

