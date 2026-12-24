package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.loc
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.DisableSelection
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Description
import androidx.compose.material.icons.filled.ExpandLess
import androidx.compose.material.icons.filled.ExpandMore
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.*
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import coil.compose.AsyncImagePainter
import coil.compose.SubcomposeAsyncImage
import coil.compose.SubcomposeAsyncImageContent
import coil.request.ImageRequest
import com.antigravity.mobile.ui.theme.AppColors
import android.graphics.Bitmap
import android.media.MediaMetadataRetriever
import android.os.Build
import java.io.File
import java.net.URLDecoder
import androidx.compose.foundation.Image
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Videocam
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.style.TextOverflow
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.FileIconResolver
import com.antigravity.mobile.ui.util.ImageDecodeSafety
import com.antigravity.mobile.ui.util.InAppBrowserUtils
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull

private const val VIDEO_POSTER_MAX_DIM_PX = 960
private const val VIDEO_POSTER_RETRIEVE_TIMEOUT_MS = 8_000L

internal fun isAllowedLocalVideoPreviewPath(
    candidate: File,
    appCacheDir: File?,
    appFilesDir: File?
): Boolean {
    val canonical = runCatching { candidate.canonicalFile }.getOrNull() ?: return false
    if (!canonical.isFile || !canonical.canRead()) return false
    val allowedRoots = listOfNotNull(appCacheDir, appFilesDir).mapNotNull { root ->
        runCatching { root.canonicalFile }.getOrNull()
    }
    val candPath = canonical.path
    return allowedRoots.any { root ->
        val rootPath = root.path.trimEnd(File.separatorChar) + File.separatorChar
        candPath.startsWith(rootPath)
    }
}

/**
 * Video Preview Card for Markdown content (1:1 aligned with iOS MarkdownVideoPreviewCard).
 * Displays video poster frame extracted via MediaMetadataRetriever (or elegant placeholder),
 * centered frosted play button, title, and duration / MP4 pill.
 */
@Composable
internal fun MarkdownVideoPreviewCard(
    url: String,
    rawUri: String,
    title: String,
    colors: AppColors,
    onClick: () -> Unit
) {
    val displayTitle = remember(title, url, rawUri) {
        if (title.isNotBlank() && title != "视频预览".loc && title != "文档详情".loc) {
            title
        } else {
            val target = if (url.isNotBlank()) url else rawUri
            val clean = target.substringAfterLast('/').substringBefore('?').substringBefore('#')
            val decoded = try { URLDecoder.decode(clean, "UTF-8") } catch (_: Exception) { clean }
            if (decoded.isBlank() || decoded == "raw") "MP4 视频".loc else decoded
        }
    }

    val context = LocalContext.current
    var posterBitmap by remember(url) { mutableStateOf<Bitmap?>(null) }
    var durationMs by remember(url) { mutableStateOf<Long?>(null) }
    var isLoadingPoster by remember(url) { mutableStateOf(false) }

    LaunchedEffect(url) {
        isLoadingPoster = true
        val appContext = context.applicationContext
        val retrieved = try {
            withTimeoutOrNull(VIDEO_POSTER_RETRIEVE_TIMEOUT_MS) {
                withContext(Dispatchers.IO) {
                    val appCacheDir = appContext.cacheDir
                    val appFilesDir = appContext.filesDir
                    var retriever: MediaMetadataRetriever? = null
                    try {
                        retriever = MediaMetadataRetriever()
                        val dataSourceSet = when {
                            InAppBrowserUtils.isSafeBrowserUrl(url) -> {
                                retriever.setDataSource(url, HashMap<String, String>())
                                true
                            }
                            url.startsWith("file://") -> {
                                val f = File(url.removePrefix("file://").substringBefore('?'))
                                if (isAllowedLocalVideoPreviewPath(f, appCacheDir, appFilesDir)) {
                                    retriever.setDataSource(f.absolutePath)
                                    true
                                } else {
                                    false
                                }
                            }
                            url.startsWith("/") -> {
                                val f = File(url.substringBefore('?'))
                                if (isAllowedLocalVideoPreviewPath(f, appCacheDir, appFilesDir)) {
                                    retriever.setDataSource(f.absolutePath)
                                    true
                                } else {
                                    false
                                }
                            }
                            else -> false
                        }
                        if (!dataSourceSet) return@withContext null
                        val rawFrame = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O_MR1) {
                            retriever.getScaledFrameAtTime(
                                1_000_000L,
                                MediaMetadataRetriever.OPTION_CLOSEST_SYNC,
                                VIDEO_POSTER_MAX_DIM_PX,
                                VIDEO_POSTER_MAX_DIM_PX
                            ) ?: retriever.getScaledFrameAtTime(
                                -1L,
                                MediaMetadataRetriever.OPTION_CLOSEST_SYNC,
                                VIDEO_POSTER_MAX_DIM_PX,
                                VIDEO_POSTER_MAX_DIM_PX
                            )
                        } else {
                            retriever.getFrameAtTime(1_000_000L, MediaMetadataRetriever.OPTION_CLOSEST_SYNC)
                                ?: retriever.frameAtTime
                        }
                        val safeFrame = rawFrame?.let { bmp ->
                            val bounded = ImageDecodeSafety.ensureSafeDisplayBitmap(
                                bitmap = bmp,
                                maxDimension = VIDEO_POSTER_MAX_DIM_PX
                            )
                            if (bounded !== bmp && !bmp.isRecycled) {
                                runCatching { bmp.recycle() }
                            }
                            bounded
                        }
                        val dur = retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_DURATION)?.toLongOrNull()
                        safeFrame to dur
                    } catch (ce: CancellationException) {
                        throw ce
                    } catch (_: Exception) {
                        null
                    } finally {
                        try {
                            retriever?.release()
                        } catch (_: Exception) {}
                    }
                }
            }
        } finally {
            isLoadingPoster = false
        }
        if (retrieved != null) {
            posterBitmap = retrieved.first
            durationMs = retrieved.second
        }
    }

    DisableSelection {
    Box(
        modifier = Modifier
            .fillMaxWidth()
            .height(200.dp)
            .clip(RoundedCornerShape(14.dp))
            .background(
                brush = Brush.linearGradient(
                    colors = listOf(Color(0xFF1E2129), Color(0xFF0F1115))
                )
            )
            .border(0.8.dp, colors.border.copy(alpha = 0.5f), RoundedCornerShape(14.dp))
            .markdownMessageMenuSemantics()
            .clickable(role = androidx.compose.ui.semantics.Role.Button) { onClick() }
    ) {
        val safePoster = posterBitmap?.takeIf { ImageDecodeSafety.isBitmapSafeToDraw(it) }
        if (safePoster != null) {
            val posterImage = remember(safePoster) { safePoster.asImageBitmap() }
            Image(
                bitmap = posterImage,
                contentDescription = displayTitle,
                contentScale = ContentScale.Crop,
                modifier = Modifier.fillMaxSize()
            )
        } else {
            Box(
                modifier = Modifier.fillMaxSize(),
                contentAlignment = Alignment.Center
            ) {
                if (isLoadingPoster) {
                    CircularProgressIndicator(
                        color = Color.White.copy(alpha = 0.7f),
                        strokeWidth = 2.dp,
                        modifier = Modifier.size(24.dp)
                    )
                } else {
                    Icon(
                        imageVector = Icons.Default.Videocam,
                        contentDescription = null,
                        tint = Color.White.copy(alpha = 0.35f),
                        modifier = Modifier.size(40.dp)
                    )
                }
            }
        }

        // Vignette gradient overlay for text readability
        Box(
            modifier = Modifier
                .fillMaxSize()
                .background(
                    brush = Brush.verticalGradient(
                        colors = listOf(
                            Color.Black.copy(alpha = 0.15f),
                            Color.Transparent,
                            Color.Black.copy(alpha = 0.75f)
                        )
                    )
                )
        )

        // Centered frosted-glass Play button
        Surface(
            shape = CircleShape,
            color = Color.Black.copy(alpha = 0.45f),
            border = androidx.compose.foundation.BorderStroke(1.dp, Color.White.copy(alpha = 0.35f)),
            modifier = Modifier
                .size(52.dp)
                .align(Alignment.Center)
        ) {
            Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                Icon(
                    imageVector = Icons.Default.PlayArrow,
                    contentDescription = "播放".loc,
                    tint = Color.White,
                    modifier = Modifier.size(28.dp).offset(x = 1.5.dp)
                )
            }
        }

        // Bottom metadata overlay
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .align(Alignment.BottomStart)
                .padding(horizontal = 12.dp, vertical = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            Icon(
                imageVector = Icons.Default.Videocam,
                contentDescription = null,
                tint = Color.White.copy(alpha = 0.9f),
                modifier = Modifier.size(15.dp)
            )

            Text(
                text = displayTitle,
                color = Color.White,
                fontSize = 13.sp,
                fontWeight = FontWeight.Medium,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f)
            )

            val badgeText = durationMs?.let { ms ->
                val sec = (ms / 1000).coerceAtLeast(0)
                String.format(java.util.Locale.US, "%02d:%02d", sec / 60, sec % 60)
            } ?: "MP4"

            Surface(
                shape = RoundedCornerShape(12.dp),
                color = Color.Black.copy(alpha = 0.55f),
                border = androidx.compose.foundation.BorderStroke(0.6.dp, Color.White.copy(alpha = 0.25f))
            ) {
                Text(
                    text = badgeText,
                    color = Color.White.copy(alpha = 0.95f),
                    fontSize = 11.sp,
                    fontWeight = FontWeight.SemiBold,
                    fontFamily = FontFamily.Monospace,
                    modifier = Modifier.padding(horizontal = 7.dp, vertical = 3.dp)
                )
            }
        }
    }
    }
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
internal fun MarkdownImageView(
    alt: String,
    url: String,
    colors: AppColors,
    urlResolver: ((String) -> String)? = null,
    onImageClick: ((String) -> Unit)? = null
) {
    val context = LocalContext.current
    val currentCascadeId = LocalCurrentCascadeId.current
    val resolvedUrl = remember(url, urlResolver, currentCascadeId) { urlResolver?.invoke(url) ?: url }
    val isVideo = remember(url, resolvedUrl) {
        FileIconResolver.isVideo(url) || FileIconResolver.isVideo(resolvedUrl)
    }

    if (isVideo) {
        MarkdownVideoPreviewCard(
            url = resolvedUrl,
            rawUri = url,
            title = alt,
            colors = colors,
            onClick = { onImageClick?.invoke(resolvedUrl) }
        )
        return
    }

    val isShareExport = LocalShareExport.current
    val displayUrl = remember(resolvedUrl, isShareExport) {
        val mode = if (isShareExport) ApiClient.IMAGE_PREVIEW_FULL else ApiClient.IMAGE_PREVIEW_THUMB
        ApiClient.withImagePreview(resolvedUrl, mode)
    }
    val stableCacheKey = remember(displayUrl) { ApiClient.mediaCacheKey(displayUrl) }

    var showMenu by remember { mutableStateOf(false) }

    Box(
        modifier = Modifier.fillMaxWidth(),
        contentAlignment = Alignment.CenterStart
    ) {
        ImageActionMenu(
            expanded = showMenu,
            onDismiss = { showMenu = false },
            item = ImageViewerItem(url = resolvedUrl),
            onOpen = { onImageClick?.invoke(resolvedUrl) }
        )
        SubcomposeAsyncImage(
            model = ImageRequest.Builder(context)
                .data(displayUrl)
                .diskCacheKey(stableCacheKey)
                .memoryCacheKey(stableCacheKey)
                .crossfade(!isShareExport)
                .build(),
            contentDescription = alt.ifBlank { "图片".loc },
            contentScale = ContentScale.Fit,
            modifier = Modifier
                .heightIn(max = 280.dp)
                .clip(RoundedCornerShape(14.dp))
                .border(0.5.dp, colors.border, RoundedCornerShape(14.dp))
        ) {
            val state = painter.state
            when (state) {
                is AsyncImagePainter.State.Loading -> {
                    val loadingDesc = alt.ifBlank { "图片".loc }
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .heightIn(min = 120.dp, max = 160.dp)
                            .semantics(mergeDescendants = true) {
                                contentDescription = loadingDesc
                            }
                            .markdownMessageMenuSemantics(),
                        contentAlignment = Alignment.CenterStart
                    ) {
                        CircularProgressIndicator(
                            color = colors.accentIndigo,
                            strokeWidth = 2.dp,
                            modifier = Modifier.size(24.dp)
                        )
                    }
                }
                is AsyncImagePainter.State.Error -> {
                    DisableSelection {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(vertical = 8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Default.Description,
                            contentDescription = "执行失败".loc,
                            tint = colors.textMuted,
                            modifier = Modifier.size(16.dp)
                        )
                        Text(
                            text = if (alt.isNotBlank()) alt else "图片加载失败".loc,
                            color = colors.textSecondary,
                            fontSize = 12.sp,
                            maxLines = 2,
                            modifier = Modifier.markdownMessageMenuSemantics()
                        )
                    }
                    }
                }
                else -> {
                    SubcomposeAsyncImageContent(
                        modifier = Modifier
                            .markdownMessageMenuSemantics()
                            .combinedClickable(
                                role = androidx.compose.ui.semantics.Role.Button,
                                onLongClickLabel = "保存图片".loc,
                                onClick = { onImageClick?.invoke(resolvedUrl) },
                                onLongClick = { showMenu = true }
                            )
                    )
                }
            }
        }
    }
}

@Composable
internal fun FrontmatterCard(
    rawContent: String,
    lineCount: Int,
    colors: AppColors
) {
    var expanded by remember { mutableStateOf(false) }

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(8.dp))
            .background(colors.surfaceVariant.copy(alpha = 0.4f))
            .border(0.5.dp, colors.border, RoundedCornerShape(8.dp))
            .markdownMessageMenuSemantics()
            .clickable(role = androidx.compose.ui.semantics.Role.Button) { expanded = !expanded }
            .padding(horizontal = 12.dp, vertical = 8.dp)
    ) {
        DisableSelection {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.Description,
                    contentDescription = null,
                    tint = colors.textMuted,
                    modifier = Modifier.size(14.dp)
                )
                Text(
                    text = "YAML 配置 / 元数据 (%d 行)".loc(lineCount),
                    color = colors.textSecondary,
                    fontSize = 12.sp,
                    fontWeight = FontWeight.Medium
                )
            }
            Icon(
                imageVector = if (expanded) Icons.Default.ExpandLess else Icons.Default.ExpandMore,
                contentDescription = null,
                tint = colors.textMuted,
                modifier = Modifier.size(16.dp)
            )
        }
        }

        AnimatedVisibility(
            visible = expanded,
            enter = expandVertically(
                animationSpec = spring(
                    dampingRatio = 0.82f,
                    stiffness = Spring.StiffnessMediumLow
                )
            ) + fadeIn(
                animationSpec = spring(dampingRatio = 0.82f)
            ),
            exit = shrinkVertically(
                animationSpec = spring(
                    dampingRatio = 0.82f,
                    stiffness = Spring.StiffnessMediumLow
                )
            ) + fadeOut(
                animationSpec = spring(dampingRatio = 0.82f)
            )
        ) {
            val fmLayoutRef = remember { TextLayoutRef() }
            val fmBody: @Composable () -> Unit = {
                Text(
                    text = rawContent,
                    color = colors.textSecondary,
                    fontFamily = FontFamily.Monospace,
                    fontSize = 11.5.sp,
                    lineHeight = 16.sp,
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(top = 8.dp)
                        .registerTextHit(fmLayoutRef),
                    onTextLayout = { fmLayoutRef.value = it }
                )
            }
            if (LocalMarkdownSelectable.current && !LocalInsideSelectionContainer.current && !LocalShareExport.current) {
                SelectionContainer {
                    fmBody()
                }
            } else {
                fmBody()
            }
        }
    }
}
