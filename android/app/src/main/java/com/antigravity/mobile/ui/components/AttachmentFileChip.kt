package com.antigravity.mobile.ui.components

import android.graphics.Bitmap
import android.media.MediaMetadataRetriever
import android.net.Uri
import android.widget.MediaController
import android.widget.VideoView
import com.antigravity.mobile.ui.util.loc
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectVerticalDragGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Videocam
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.IntOffset
import kotlin.math.roundToInt
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.antigravity.mobile.R
import com.antigravity.mobile.data.model.AttachmentFile
import com.antigravity.mobile.data.model.UploadState
import com.antigravity.mobile.data.service.FileIconResolver
import com.antigravity.mobile.ui.theme.AntigravityTheme
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.io.File

private val ATTACHMENT_ID_PATH_REGEX = Regex("/api/v1/attachments/([^/?#]+)")

internal fun formatFileSize(bytes: Long): String = when {
    bytes >= 1L shl 20 -> String.format(java.util.Locale.US, "%.1f MB", bytes / (1024.0 * 1024.0))
    bytes >= 1L shl 10 -> String.format(java.util.Locale.US, "%d KB", Math.round(bytes / 1024.0))
    else -> "$bytes B"
}

/** Square badge showing the WeChat icon for chat archives or file extension on a tinted background. */
@Composable
internal fun FileTypeBadge(fileName: String, size: androidx.compose.ui.unit.Dp = 36.dp) {
    if (FileIconResolver.isWeChatChatArchive(fileName)) {
        Image(
            painter = painterResource(id = R.drawable.ic_file_wechat),
            contentDescription = "微信聊天记录".loc,
            contentScale = ContentScale.Crop,
            modifier = Modifier
                .size(size)
                .clip(RoundedCornerShape(8.dp))
        )
        return
    }
    val resolvedIcon = FileIconResolver.resolveIcon(fileName)
    val info = FileIconResolver.resolve(fileName)
    val cornerRadius = (size * 0.24f).coerceAtLeast(8.dp)
    if (resolvedIcon != null && FileIconResolver.isFullBleedSquareIcon(resolvedIcon)) {
        FileIconSvgView(
            iconName = resolvedIcon,
            modifier = Modifier
                .size(size)
                .clip(RoundedCornerShape(cornerRadius))
        )
        return
    }
    if (resolvedIcon != null) {
        Box(
            modifier = Modifier
                .size(size)
                .clip(RoundedCornerShape(cornerRadius))
                .background(info.color.copy(alpha = 0.14f))
                .border(0.6.dp, info.color.copy(alpha = 0.28f), RoundedCornerShape(cornerRadius)),
            contentAlignment = Alignment.Center
        ) {
            FileIconSvgView(
                iconName = resolvedIcon,
                modifier = Modifier.size(size * 0.60f)
            )
        }
        return
    }
    val ext = fileName.substringAfterLast('.', "").take(4).uppercase().ifBlank { "FILE" }
    Box(
        modifier = Modifier
            .size(size)
            .clip(RoundedCornerShape(cornerRadius))
            .background(info.color.copy(alpha = 0.16f)),
        contentAlignment = Alignment.Center
    ) {
        Text(ext, color = info.color, fontSize = 10.sp, fontWeight = FontWeight.Bold, maxLines = 1)
    }
}

/** Chip for a file attached to the draft: type badge, name, size / upload state, remove button. */
@Composable
fun AttachmentFileChip(
    file: AttachmentFile,
    onRemove: () -> Unit,
    onRetry: () -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    Box(modifier = modifier.padding(top = 4.dp, end = 6.dp)) {
        Row(
            modifier = Modifier
                .heightIn(min = 52.dp)
                .widthIn(max = 220.dp)
                .clip(RoundedCornerShape(10.dp))
                .background(colors.surface)
                .border(
                    1.dp,
                    if (file.state == UploadState.FAILED) colors.accentRed else colors.border,
                    RoundedCornerShape(10.dp)
                )
                .then(if (file.state == UploadState.FAILED) Modifier.clickable { onRetry() } else Modifier)
                .padding(horizontal = 8.dp, vertical = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            Box(contentAlignment = Alignment.Center) {
                FileTypeBadge(file.name, 36.dp)
                if (file.state == UploadState.COMPRESSING || file.state == UploadState.UPLOADING || file.state == UploadState.PENDING) {
                    Box(
                        modifier = Modifier
                            .size(36.dp)
                            .clip(RoundedCornerShape(8.dp))
                            .background(Color.Black.copy(alpha = 0.35f)),
                        contentAlignment = Alignment.Center
                    ) {
                        if ((file.state == UploadState.COMPRESSING || file.state == UploadState.UPLOADING) && file.progress > 0f) {
                            CircularProgressIndicator(
                                progress = { file.progress },
                                modifier = Modifier.size(22.dp),
                                strokeWidth = 2.5.dp,
                                color = Color.White,
                                trackColor = Color.White.copy(alpha = 0.3f)
                            )
                        } else {
                            CircularProgressIndicator(
                                modifier = Modifier.size(22.dp),
                                strokeWidth = 2.5.dp,
                                color = Color.White
                            )
                        }
                    }
                }
                if (file.state == UploadState.FAILED) {
                    Box(
                        modifier = Modifier
                            .size(36.dp)
                            .clip(RoundedCornerShape(8.dp))
                            .background(Color.Black.copy(alpha = 0.45f)),
                        contentAlignment = Alignment.Center
                    ) {
                        Icon(Icons.Default.Refresh, contentDescription = "重试上传".loc, tint = Color.White, modifier = Modifier.size(20.dp))
                    }
                }
            }
            Column(modifier = Modifier.padding(end = 10.dp)) {
                Text(
                    text = file.name,
                    color = colors.textPrimary,
                    fontSize = 13.sp,
                    fontWeight = FontWeight.Medium,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
                val sizeLabel = formatFileSize(file.size)
                val estTokens = file.resolvedEstimatedTokens()
                val tokenSuffix = if (estTokens >= 10_000L) " · ~${formatTokensCompact(estTokens)} tok" else ""
                val baseSubtitle = (if (FileIconResolver.isWeChatChatArchive(file.name)) "微信聊天记录 · %s".loc(sizeLabel) else sizeLabel) + tokenSuffix
                Text(
                    text = when (file.state) {
                        UploadState.FAILED -> "上传失败，点按重试".loc
                        UploadState.DONE -> baseSubtitle
                        UploadState.COMPRESSING -> {
                            val pct = (file.progress * 100f).toInt().coerceIn(0, 99)
                            if (pct > 0) "压缩中 %d%%".loc(pct) else "视频压缩中...".loc
                        }
                        else -> "$baseSubtitle · 上传中".loc
                    },
                    color = if (file.state == UploadState.FAILED) colors.accentRed else colors.textMuted,
                    fontSize = 11.sp,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }
        }
        Box(
            modifier = Modifier
                .size(20.dp)
                .align(Alignment.TopEnd)
                .offset(x = 6.dp, y = (-6).dp)
                .clip(CircleShape)
                .background(Color.Black.copy(alpha = 0.65f))
                .clickable { onRemove() },
            contentAlignment = Alignment.Center
        ) {
            Icon(Icons.Default.Close, contentDescription = "移除文件".loc, tint = Color.White, modifier = Modifier.size(12.dp))
        }
    }
}

internal data class VideoThumbResult(val bitmap: Bitmap?, val durationLabel: String?)

internal object AndroidVideoThumbCache {
    private val lru = android.util.LruCache<String, VideoThumbResult>(32)
    fun get(key: String): VideoThumbResult? = lru.get(key)
    fun put(key: String, res: VideoThumbResult) {
        lru.put(key, res)
    }
    fun trimMemory() {
        lru.evictAll()
    }
}

private fun formatVideoDurationMs(ms: Long): String? {
    if (ms <= 0L) return null
    val totalSec = ((ms + 500L) / 1000L).coerceAtLeast(1L)
    val m = totalSec / 60L
    val s = totalSec % 60L
    return String.format(java.util.Locale.US, "%d:%02d", m, s)
}

internal fun isVideoFileName(name: String): Boolean {
    val ext = name.substringAfterLast('.', "").lowercase()
    return ext in setOf("mp4", "mov", "webm", "mkv", "m4v", "avi", "3gp")
}

@Composable
fun DraftVideoThumbnailTile(
    file: AttachmentFile,
    remotePreviewUrl: String?,
    onPreview: (source: String, title: String) -> Unit,
    onRemove: () -> Unit,
    onRetry: () -> Unit,
    tileSize: Dp = 52.dp,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    var thumbResult by remember(file.id, file.localPath) { mutableStateOf(AndroidVideoThumbCache.get(file.id)) }
    val localExists = remember(file.localPath) { file.localPath.isNotBlank() && File(file.localPath).exists() }
    val playableSource = if (localExists) Uri.fromFile(File(file.localPath)).toString() else remotePreviewUrl

    LaunchedEffect(file.id, file.localPath) {
        if (thumbResult != null || !localExists) return@LaunchedEffect
        val loaded = withContext(Dispatchers.IO) {
            val retriever = MediaMetadataRetriever()
            try {
                retriever.setDataSource(file.localPath)
                val durMs = retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_DURATION)?.toLongOrNull() ?: 0L
                val frame = if (android.os.Build.VERSION.SDK_INT >= android.os.Build.VERSION_CODES.O_MR1) {
                    retriever.getScaledFrameAtTime(200_000L, MediaMetadataRetriever.OPTION_CLOSEST_SYNC, 256, 256)
                        ?: retriever.getScaledFrameAtTime(0L, MediaMetadataRetriever.OPTION_CLOSEST_SYNC, 256, 256)
                } else {
                    retriever.getFrameAtTime(200_000L, MediaMetadataRetriever.OPTION_CLOSEST_SYNC)
                        ?: retriever.getFrameAtTime(0L)
                }
                VideoThumbResult(frame, formatVideoDurationMs(durMs))
            } catch (_: Throwable) {
                VideoThumbResult(null, null)
            } finally {
                try { retriever.release() } catch (_: Throwable) {}
            }
        }
        AndroidVideoThumbCache.put(file.id, loaded)
        thumbResult = loaded
    }

    val isBusy = file.state == UploadState.COMPRESSING || file.state == UploadState.UPLOADING || file.state == UploadState.PENDING
    val extLabel = file.name.substringAfterLast('.', "").take(4).uppercase().ifBlank { "VIDEO" }

    Box(modifier = modifier.padding(top = 8.dp, end = 8.dp)) {
        Box(
            modifier = Modifier
                .size(tileSize)
                .clip(RoundedCornerShape(10.dp))
                .background(Brush.verticalGradient(listOf(Color(0xFF2B2B30), Color(0xFF18181C))))
                .border(
                    1.dp,
                    if (file.state == UploadState.FAILED) colors.accentRed else colors.border,
                    RoundedCornerShape(10.dp)
                )
                .clickable {
                    if (file.state == UploadState.FAILED) {
                        onRetry()
                    } else if (!playableSource.isNullOrBlank()) {
                        onPreview(playableSource, file.name)
                    }
                },
            contentAlignment = Alignment.Center
        ) {
            thumbResult?.bitmap?.let { bmp ->
                Image(
                    bitmap = bmp.asImageBitmap(),
                    contentDescription = file.name,
                    contentScale = ContentScale.Crop,
                    modifier = Modifier.fillMaxSize()
                )
            }

            if (isBusy) {
                Box(
                    modifier = Modifier
                        .fillMaxSize()
                        .background(Color.Black.copy(alpha = 0.45f)),
                    contentAlignment = Alignment.Center
                ) {
                    if ((file.state == UploadState.COMPRESSING || file.state == UploadState.UPLOADING) && file.progress > 0f) {
                        CircularProgressIndicator(
                            progress = { file.progress },
                            modifier = Modifier.size(22.dp),
                            strokeWidth = 2.4.dp,
                            color = Color.White,
                            trackColor = Color.White.copy(alpha = 0.3f)
                        )
                    } else {
                        CircularProgressIndicator(
                            modifier = Modifier.size(22.dp),
                            strokeWidth = 2.4.dp,
                            color = Color.White
                        )
                    }
                }
            } else if (file.state == UploadState.FAILED) {
                Box(
                    modifier = Modifier
                        .fillMaxSize()
                        .background(Color.Black.copy(alpha = 0.50f)),
                    contentAlignment = Alignment.Center
                ) {
                    Icon(Icons.Default.Refresh, contentDescription = "重试上传".loc, tint = Color.White, modifier = Modifier.size(20.dp))
                }
            } else {
                Box(
                    modifier = Modifier
                        .size(22.dp)
                        .clip(CircleShape)
                        .background(Color.Black.copy(alpha = 0.56f)),
                    contentAlignment = Alignment.Center
                ) {
                    Icon(
                        imageVector = Icons.Default.PlayArrow,
                        contentDescription = "预览视频".loc,
                        tint = Color.White,
                        modifier = Modifier.size(14.dp)
                    )
                }
            }

            Row(
                modifier = Modifier
                    .align(Alignment.BottomStart)
                    .fillMaxWidth()
                    .background(Brush.verticalGradient(listOf(Color.Transparent, Color.Black.copy(alpha = 0.72f))))
                    .padding(horizontal = 4.dp, vertical = 2.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(2.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.Videocam,
                    contentDescription = null,
                    tint = Color.White,
                    modifier = Modifier.size(9.dp)
                )
                Text(
                    text = thumbResult?.durationLabel ?: extLabel,
                    color = Color.White,
                    fontSize = 8.5.sp,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1
                )
            }
        }

        Box(
            modifier = Modifier
                .size(20.dp)
                .align(Alignment.TopEnd)
                .offset(x = 6.dp, y = (-6).dp)
                .clip(CircleShape)
                .background(Color.Black.copy(alpha = 0.65f))
                .clickable { onRemove() },
            contentAlignment = Alignment.Center
        ) {
            Icon(
                imageVector = Icons.Default.Close,
                contentDescription = "移除视频".loc,
                tint = Color.White,
                modifier = Modifier.size(12.dp)
            )
        }
    }
}

@Composable
fun VideoPreviewDialog(
    source: String,
    title: String,
    onDismiss: () -> Unit
) {
    val context = LocalContext.current
    val density = LocalDensity.current
    val dismissThresholdPx = remember(density) { with(density) { 110.dp.toPx() } }
    var dragOffsetY by remember { mutableFloatStateOf(0f) }

    // Resolve cached local video file first, and fetch authenticated/E2EE remote URLs via ApiClient into CacheManager
    var resolvedUri by remember(source, title) { mutableStateOf<Uri?>(null) }
    var loadError by remember(source, title) { mutableStateOf<String?>(null) }
    LaunchedEffect(source, title) {
        loadError = null
        val isLocal = source.startsWith("file://", ignoreCase = true) || source.startsWith("content://", ignoreCase = true)
        if (isLocal) {
            resolvedUri = Uri.parse(source)
            return@LaunchedEffect
        }
        val cacheMgr = com.antigravity.mobile.data.service.CacheManager.shared(context)
        val ext = title.substringAfterLast('.', "").takeIf { it.isNotBlank() } ?: "mp4"
        val cached = withContext(Dispatchers.IO) {
            cacheMgr.getCachedMediaFile(source, ext)
                ?: ATTACHMENT_ID_PATH_REGEX.find(source)?.groupValues?.getOrNull(1)?.let { id ->
                    cacheMgr.getCachedMediaFile(id, ext) ?: cacheMgr.getCachedMediaFile("/api/v1/attachments/$id", ext)
                }
        }
        if (cached != null) {
            resolvedUri = Uri.fromFile(cached)
            return@LaunchedEffect
        }
        val api = com.antigravity.mobile.data.service.ApiClient.defaultInstance
        if (api != null) {
            api.downloadMediaToCache(source, cacheMgr, ext)
                .onSuccess { file -> resolvedUri = Uri.fromFile(file) }
                .onFailure { err -> loadError = err.message ?: "视频加载失败".loc }
        } else {
            resolvedUri = Uri.parse(source)
        }
    }

    val dragProgress = (dragOffsetY / (dismissThresholdPx * 2.2f)).coerceIn(0f, 1f)
    val backdropAlpha = (1f - dragProgress * 0.72f).coerceIn(0.25f, 1f)
    val contentScale = (1f - dragProgress * 0.14f).coerceIn(0.86f, 1f)

    Dialog(
        onDismissRequest = onDismiss,
        properties = DialogProperties(usePlatformDefaultWidth = false)
    ) {
        Box(
            modifier = Modifier
                .fillMaxSize()
                .background(Color.Black.copy(alpha = backdropAlpha))
                .pointerInput(Unit) {
                    detectVerticalDragGestures(
                        onDragEnd = {
                            if (dragOffsetY >= dismissThresholdPx) {
                                onDismiss()
                            } else {
                                dragOffsetY = 0f
                            }
                        },
                        onDragCancel = { dragOffsetY = 0f },
                        onVerticalDrag = { _, dragAmount ->
                            dragOffsetY = (dragOffsetY + dragAmount).coerceAtLeast(0f)
                        }
                    )
                }
        ) {
            val activeUri = resolvedUri
            if (activeUri != null) {
                AndroidView(
                    factory = { ctx ->
                        VideoView(ctx).apply {
                            val mc = MediaController(ctx)
                            mc.setAnchorView(this)
                            setMediaController(mc)
                            setVideoURI(activeUri)
                            setOnPreparedListener { mp ->
                                mp.isLooping = false
                                start()
                            }
                        }
                    },
                    update = { view ->
                        if (view.tag != activeUri) {
                            view.tag = activeUri
                            view.setVideoURI(activeUri)
                        }
                    },
                    onRelease = { view ->
                        runCatching { view.stopPlayback() }
                    },
                    modifier = Modifier
                        .fillMaxWidth()
                        .align(Alignment.Center)
                        .offset { IntOffset(0, dragOffsetY.roundToInt()) }
                        .graphicsLayer(scaleX = contentScale, scaleY = contentScale)
                )
            } else if (loadError != null) {
                Text(
                    text = loadError.orEmpty(),
                    color = Color.White.copy(alpha = 0.85f),
                    fontSize = 13.sp,
                    modifier = Modifier.align(Alignment.Center).padding(24.dp)
                )
            } else {
                CircularProgressIndicator(
                    color = Color.White,
                    strokeWidth = 2.5.dp,
                    modifier = Modifier.align(Alignment.Center).size(32.dp)
                )
            }

            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .align(Alignment.TopCenter)
                    .padding(horizontal = 16.dp, vertical = 18.dp)
                    .graphicsLayer(alpha = (1f - dragProgress * 1.4f).coerceIn(0f, 1f)),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Text(
                    text = title,
                    color = Color.White.copy(alpha = 0.9f),
                    fontSize = 14.sp,
                    fontWeight = FontWeight.Medium,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier
                        .weight(1f, fill = false)
                        .clip(CircleShape)
                        .background(Color.Black.copy(alpha = 0.45f))
                        .padding(horizontal = 12.dp, vertical = 6.dp)
                )
                Spacer(modifier = Modifier.size(12.dp))
                Box(
                    modifier = Modifier
                        .size(34.dp)
                        .clip(CircleShape)
                        .background(Color.Black.copy(alpha = 0.55f))
                        .clickable { onDismiss() },
                    contentAlignment = Alignment.Center
                ) {
                    Icon(
                        imageVector = Icons.Default.Close,
                        contentDescription = "关闭".loc,
                        tint = Color.White,
                        modifier = Modifier.size(16.dp)
                    )
                }
            }
        }
    }
}
