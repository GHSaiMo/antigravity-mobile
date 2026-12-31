package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.loc
import android.content.ContentValues
import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.pdf.PdfRenderer
import android.net.Uri
import android.os.Build
import android.os.Environment
import android.os.ParcelFileDescriptor
import android.provider.MediaStore
import android.util.Base64
import android.webkit.RenderProcessGoneDetail
import android.webkit.WebChromeClient
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import android.view.ViewGroup
import android.widget.FrameLayout
import android.widget.Toast
import com.antigravity.mobile.data.service.DiagnosticLogStore
import com.antigravity.mobile.ui.util.WebViewSafety
import kotlinx.coroutines.CancellationException
import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.IOException
import java.io.InputStream
import java.net.URLDecoder
import java.util.zip.ZipFile
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.InsertDriveFile
import androidx.compose.material.icons.automirrored.filled.OpenInNew
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalTextToolbar
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.core.content.FileProvider
import coil.compose.SubcomposeAsyncImage
import coil.decode.SvgDecoder
import coil.request.ImageRequest
import com.antigravity.mobile.ui.theme.AppColors
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.rememberHaptic
import android.graphics.SurfaceTexture
import android.media.AudioAttributes
import android.media.MediaPlayer
import android.view.Surface
import android.view.TextureView
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.ui.graphics.Brush
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext

/**
 * Android Document & Code Native Preview Sheet (1:1 aligned with iOS QuickLookPreviewSheet).
 * Features:
 * - Top-centered iOS-style drag handle indicator (36x5dp capsule).
 * - Top navigation bar: Top-left Apple native Save button, Center Document Title, Top-right Apple native Share button.
 * - Sheet container with 16dp rounded top corners.
 * - Supports SVG vector graphics (via Coil SVG), PPTX (multi-slide XML structure parser + theme),
 *   PDF (PdfRenderer), HTML/Marp (WebView), code & text, and Office docs (DOCX, XLSX).
 */
internal fun isInlinePreviewableExtension(ext: String): Boolean {
    return when (ext.lowercase()) {
        "svg",
        "png", "jpg", "jpeg", "webp", "gif",
        "mp4", "mov", "m4v", "webm", "3gp", "mkv", "avi",
        "m4a", "mp3", "wav", "aac", "caf", "flac", "ogg", "oga", "opus", "amr", "wma",
        "html", "htm",
        "pptx", "ppt",
        "pdf",
        "md", "markdown", "rmd", "rmarkdown", "tex", "latex",
        "txt", "json", "jsonc", "json5", "jsonl", "ndjson", "csv", "tsv", "log",
        "xml", "yaml", "yml", "toml", "ini", "cfg", "conf", "ovpn", "properties",
        "plist", "pac", "list", "rules", "sgmodule", "stoverride", "snippet",
        "srt", "vtt", "ass", "sub", "ics", "vcf", "gpx", "kml",
        "sh", "py", "js", "ts", "kt", "swift", "r" -> true
        else -> false
    }
}

private val ARCHIVE_DELIVERY_EXTS = setOf("zip", "rar", "7z", "tar", "gz", "tgz", "bz2", "xz", "zst", "lz4", "cab")
private val INSTALLER_DELIVERY_EXTS = setOf(
    "apk", "xapk", "apks", "apkm", "aab", "ipa",
    "dmg", "pkg", "exe", "msi", "deb", "rpm", "appimage",
    "jar", "war", "vsix", "crx", "xpi"
)
private val DISK_IMAGE_DELIVERY_EXTS = setOf("iso", "img")
private val EBOOK_DELIVERY_EXTS = setOf("epub", "mobi", "azw3", "fb2", "djvu", "cbz", "cbr")
private val CAD_DELIVERY_EXTS = setOf("dwg", "dxf")
private val MODEL_3D_DELIVERY_EXTS = setOf("stl", "step", "stp", "iges", "igs", "fbx", "glb", "gltf", "obj", "blend", "3mf", "usdz")

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun DocumentPreviewSheet(
    file: File,
    title: String,
    onDismiss: VoidHandler,
    colors: AppColors = AntigravityTheme.colors,
    modifier: Modifier = Modifier
) {
    val context = LocalContext.current
    val coroutineScope = rememberCoroutineScope()
    val haptic = rememberHaptic()
    val decodedTitle = remember(title, file) {
        val raw = title.ifEmpty { file.name }
        try {
            URLDecoder.decode(raw.replace("+", "%2B"), "UTF-8")
        } catch (_: Exception) {
            raw
        }
    }
    val ext = remember(file, decodedTitle) {
        file.extension.lowercase().ifEmpty {
            com.antigravity.mobile.data.service.FileIconResolver.extractSafeExtension(decodedTitle)
        }
    }
    val isInlinePreviewable = remember(ext) { isInlinePreviewableExtension(ext) }
    val isLatexExt = ext == "tex" || ext == "latex"
    val isMarkdownExt = ext == "md" || ext == "markdown" || ext == "rmd" || ext == "rmarkdown" || isLatexExt
    var showMarkdownSource by remember(file) { mutableStateOf(false) }
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val textToolbar = LocalTextToolbar.current
    DisposableEffect(Unit) {
        onDispose {
            textToolbar.hide()
        }
    }

    if (!isInlinePreviewable) {
        ModalBottomSheet(
            onDismissRequest = { onDismiss() },
            sheetState = sheetState,
            sheetMaxWidth = Dp.Unspecified,
            containerColor = colors.surface,
            shape = RoundedCornerShape(topStart = 22.dp, topEnd = 22.dp),
            tonalElevation = 0.dp,
            dragHandle = null,
            contentWindowInsets = { WindowInsets(0, 0, 0, 0) },
            modifier = modifier.fillMaxWidth()
        ) {
            CompactFileDeliverySheetContent(
                file = file,
                displayTitle = decodedTitle,
                ext = ext,
                colors = colors
            )
        }
        return
    }

    ModalBottomSheet(
        onDismissRequest = { onDismiss() },
        sheetState = sheetState,
        sheetMaxWidth = Dp.Unspecified,
        containerColor = Color.Transparent,
        shape = RectangleShape,
        tonalElevation = 0.dp,
        dragHandle = null,
        contentWindowInsets = { WindowInsets(0, 0, 0, 0) },
        modifier = modifier
            .fillMaxWidth()
            .fillMaxHeight()
    ) {
        TallSheetBody(containerColor = colors.background, onDismiss = onDismiss) {
            SheetGrabHandle(colors.textMuted.copy(alpha = 0.35f))

        Column(
            modifier = Modifier
                .fillMaxSize()
        ) {
            // Top Navigation Bar (Apple Native Component Layout)
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp, vertical = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                // Top-left: Apple native Save button
                ApplePreviewCircleButton(
                    icon = Icons.Default.FileDownload,
                    contentDescription = "保存文件".loc,
                    colors = colors,
                    onClick = {
                        haptic.light()
                        coroutineScope.launch {
                            saveFileToDownloads(context, file, resolveExportFileName(decodedTitle, file))
                        }
                    }
                )

                // Center: Title
                Text(
                    text = decodedTitle,
                    color = colors.textPrimary,
                    fontSize = 16.sp,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier
                        .weight(1f)
                        .padding(horizontal = 12.dp),
                    textAlign = TextAlign.Center
                )

                // Top-right: optional Markdown Source/Preview toggle + Apple native Share button
                Row(
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    if (isMarkdownExt) {
                        ApplePreviewCircleButton(
                            icon = if (showMarkdownSource) Icons.Default.Description else Icons.Default.Code,
                            contentDescription = if (showMarkdownSource) "文档详情".loc else "查看源码".loc,
                            colors = colors,
                            onClick = {
                                haptic.light()
                                showMarkdownSource = !showMarkdownSource
                            }
                        )
                    }
                    ApplePreviewCircleButton(
                        icon = Icons.Default.Share,
                        contentDescription = "分享文件".loc,
                        colors = colors,
                        onClick = {
                            haptic.medium()
                            shareDocument(context, file, decodedTitle)
                        }
                    )
                }
            }

            HorizontalDivider(color = colors.border.copy(alpha = 0.4f), thickness = 0.8.dp)

            // Body content based on file extension
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .weight(1f)
            ) {
                when (ext) {
                    "svg" -> {
                        SvgDocumentViewer(file = file, colors = colors)
                    }
                    "png", "jpg", "jpeg", "webp", "gif" -> {
                        ImageDocumentViewer(file = file, colors = colors)
                    }
                    "mp4", "mov", "m4v", "webm", "3gp", "mkv", "avi", "m4a", "mp3", "wav", "aac", "caf", "flac", "ogg", "oga", "opus", "amr", "wma" -> {
                        VideoDocumentViewer(file = file, colors = colors)
                    }
                    "html", "htm" -> {
                        HtmlDocumentViewer(file = file, colors = colors)
                    }
                    "pptx", "ppt" -> {
                        PptxDocumentViewer(file = file, colors = colors)
                    }
                    "pdf" -> {
                        PdfDocumentViewer(file = file, colors = colors)
                    }
                    "md", "markdown", "rmd", "rmarkdown", "tex", "latex" -> {
                        if (showMarkdownSource) {
                            TextDocumentViewer(file = file, colors = colors)
                        } else {
                            MarkdownDocumentViewer(file = file, colors = colors, isLatex = isLatexExt)
                        }
                    }
                    "txt", "json", "jsonc", "json5", "jsonl", "ndjson", "csv", "tsv", "log",
                    "xml", "yaml", "yml", "toml", "ini", "cfg", "conf", "ovpn", "properties",
                    "plist", "pac", "list", "rules", "sgmodule", "stoverride", "snippet",
                    "srt", "vtt", "ass", "sub", "ics", "vcf", "gpx", "kml",
                    "sh", "py", "js", "ts", "kt", "swift", "r" -> {
                        TextDocumentViewer(file = file, displayTitle = decodedTitle, colors = colors)
                    }
                    else -> {
                        OfficeDocumentFallback(file = file, colors = colors, displayTitle = decodedTitle)
                    }
                }
            }
        }
            }
    }
}

typealias VoidHandler = () -> Unit

/**
 * Apple Native Component Style Circular Button (translucent frosted circle with subtle hairline border).
 */
@Composable
fun ApplePreviewCircleButton(
    icon: ImageVector,
    contentDescription: String,
    colors: AppColors,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    onClick: () -> Unit
) {
    Surface(
        onClick = onClick,
        enabled = enabled,
        shape = CircleShape,
        color = colors.surfaceVariant.copy(alpha = if (enabled) 0.65f else 0.35f),
        border = androidx.compose.foundation.BorderStroke(0.5.dp, colors.border.copy(alpha = if (enabled) 0.35f else 0.18f)),
        modifier = modifier.size(36.dp)
    ) {
        Box(
            modifier = Modifier.fillMaxSize(),
            contentAlignment = Alignment.Center
        ) {
            Icon(
                imageVector = icon,
                contentDescription = contentDescription,
                tint = colors.textPrimary.copy(alpha = if (enabled) 1f else 0.35f),
                modifier = Modifier.size(19.dp)
            )
        }
    }
}

/**
 * SVG Document Viewer using Coil with SvgDecoder.
 */
@Composable
private fun SvgDocumentViewer(file: File, colors: AppColors) {
    val context = LocalContext.current
    val svgRequest = remember(context, file) {
        ImageRequest.Builder(context)
            .data(file)
            .memoryCacheKey("${file.absolutePath}:${file.lastModified()}:${file.length()}")
            .diskCachePolicy(coil.request.CachePolicy.DISABLED)
            .decoderFactory(SvgDecoder.Factory())
            .crossfade(true)
            .build()
    }
    Box(
        modifier = Modifier
            .fillMaxSize()
            .padding(16.dp),
        contentAlignment = Alignment.Center
    ) {
        SubcomposeAsyncImage(
            model = svgRequest,
            contentDescription = "SVG 预览".loc,
            modifier = Modifier.fillMaxSize(),
            contentScale = ContentScale.Fit,
            loading = {
                Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                    CircularProgressIndicator(color = colors.accentIndigo, modifier = Modifier.size(32.dp))
                }
            },
            error = {
                Column(
                    modifier = Modifier
                        .fillMaxSize()
                        .padding(24.dp),
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.Center
                ) {
                    Icon(
                        imageVector = Icons.Default.BrokenImage,
                        contentDescription = null,
                        tint = colors.textMuted,
                        modifier = Modifier.size(48.dp)
                    )
                    Spacer(modifier = Modifier.height(12.dp))
                    Text("SVG 矢量图加载失败".loc, color = colors.textSecondary, fontSize = 14.sp)
                }
            }
        )
    }
}

/**
 * Image Viewer for standard image formats.
 */
@Composable
private fun ImageDocumentViewer(file: File, colors: AppColors) {
    val context = LocalContext.current
    val imageRequest = remember(context, file) {
        ImageRequest.Builder(context)
            .data(file)
            .memoryCacheKey("${file.absolutePath}:${file.lastModified()}:${file.length()}")
            .diskCachePolicy(coil.request.CachePolicy.DISABLED)
            .crossfade(true)
            .build()
    }
    Box(
        modifier = Modifier
            .fillMaxSize()
            .padding(16.dp),
        contentAlignment = Alignment.Center
    ) {
        SubcomposeAsyncImage(
            model = imageRequest,
            contentDescription = "图片预览".loc,
            modifier = Modifier.fillMaxSize(),
            contentScale = ContentScale.Fit,
            loading = {
                Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                    CircularProgressIndicator(color = colors.accentIndigo, modifier = Modifier.size(32.dp))
                }
            },
            error = {
                Column(
                    modifier = Modifier
                        .fillMaxSize()
                        .padding(24.dp),
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.Center
                ) {
                    Icon(
                        imageVector = Icons.Default.BrokenImage,
                        contentDescription = null,
                        tint = colors.textMuted,
                        modifier = Modifier.size(48.dp)
                    )
                    Spacer(modifier = Modifier.height(12.dp))
                    Text("图片加载失败".loc, color = colors.textSecondary, fontSize = 14.sp)
                }
            }
        )
    }
}

/**
 * Android Native Video Document Viewer using MediaPlayer and TextureView.
 * Supports variable speed playback (0.5×, 0.75×, 1.0×, 1.25×, 1.5×, 2.0×),
 * draggable progress scrubber Slider with timestamps, 10s rewind/forward,
 * and auto-hiding controls overlay.
 */
@Composable
private fun VideoDocumentViewer(file: File, colors: AppColors) {
    var isPlaying by remember { mutableStateOf(false) }
    var currentPosition by remember { mutableLongStateOf(0L) }
    var duration by remember { mutableLongStateOf(0L) }
    var currentSpeed by remember { mutableFloatStateOf(1.0f) }
    var controlsVisible by remember { mutableStateOf(true) }
    var isDragging by remember { mutableStateOf(false) }
    var dragPosition by remember { mutableFloatStateOf(0f) }
    var isCompleted by remember { mutableStateOf(false) }
    var showSpeedMenu by remember { mutableStateOf(false) }
    var videoWidth by remember { mutableIntStateOf(0) }
    var videoHeight by remember { mutableIntStateOf(0) }
    var mediaPlayerRef by remember { mutableStateOf<MediaPlayer?>(null) }
    var currentSurface by remember { mutableStateOf<Surface?>(null) }

    DisposableEffect(file) {
        val player = MediaPlayer().apply {
            setAudioAttributes(
                AudioAttributes.Builder()
                    .setUsage(AudioAttributes.USAGE_MEDIA)
                    .setContentType(AudioAttributes.CONTENT_TYPE_MOVIE)
                    .build()
            )
            try {
                setDataSource(file.absolutePath)
                setOnPreparedListener { mp ->
                    duration = mp.duration.toLong().coerceAtLeast(0L)
                    videoWidth = mp.videoWidth
                    videoHeight = mp.videoHeight
                    currentSurface?.let { s ->
                        if (s.isValid) {
                            mp.setSurface(s)
                        }
                    }
                    mp.start()
                    isPlaying = true
                }
                setOnCompletionListener {
                    isPlaying = false
                    isCompleted = true
                    controlsVisible = true
                }
                setOnVideoSizeChangedListener { _, w, h ->
                    if (w > 0 && h > 0) {
                        videoWidth = w
                        videoHeight = h
                    }
                }
                setOnErrorListener { _, _, _ ->
                    true
                }
                prepareAsync()
            } catch (_: Exception) {}
        }
        mediaPlayerRef = player

        onDispose {
            try {
                player.stop()
            } catch (_: Exception) {}
            try {
                player.release()
            } catch (_: Exception) {}
            mediaPlayerRef = null
            currentSurface?.release()
            currentSurface = null
        }
    }

    // Periodic progress updater
    LaunchedEffect(isPlaying, isDragging) {
        while (isActive && isPlaying && !isDragging) {
            mediaPlayerRef?.let { mp ->
                try {
                    if (mp.isPlaying) {
                        currentPosition = mp.currentPosition.toLong()
                    }
                } catch (_: Exception) {}
            }
            delay(250)
        }
    }

    // Auto-hide controls after 3.5s of playback
    LaunchedEffect(controlsVisible, isPlaying) {
        if (controlsVisible && isPlaying) {
            delay(3500)
            controlsVisible = false
        }
    }

    val changeSpeed: (Float) -> Unit = { newSpeed ->
        currentSpeed = newSpeed
        mediaPlayerRef?.let { mp ->
            try {
                val wasPlaying = mp.isPlaying
                val params = mp.playbackParams
                params.speed = newSpeed
                mp.playbackParams = params
                if (!wasPlaying) {
                    mp.pause()
                }
            } catch (_: Exception) {}
        }
    }

    val aspectRatio = if (videoWidth > 0 && videoHeight > 0) {
        videoWidth.toFloat() / videoHeight.toFloat()
    } else {
        16f / 9f
    }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(Color.Black)
            .clickable(
                interactionSource = remember { MutableInteractionSource() },
                indication = null
            ) {
                controlsVisible = !controlsVisible
            },
        contentAlignment = Alignment.Center
    ) {
        // Media Surface or Audio Artwork
        if (videoWidth > 0 && videoHeight > 0) {
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .aspectRatio(aspectRatio)
                    .clip(RectangleShape)
            ) {
                AndroidView(
                    factory = { ctx ->
                        TextureView(ctx).apply {
                            surfaceTextureListener = object : TextureView.SurfaceTextureListener {
                                override fun onSurfaceTextureAvailable(surface: SurfaceTexture, width: Int, height: Int) {
                                    val s = Surface(surface)
                                    currentSurface = s
                                    runCatching { mediaPlayerRef?.setSurface(s) }
                                }
                                override fun onSurfaceTextureSizeChanged(surface: SurfaceTexture, width: Int, height: Int) {}
                                override fun onSurfaceTextureDestroyed(surface: SurfaceTexture): Boolean {
                                    runCatching { mediaPlayerRef?.setSurface(null) }
                                    runCatching { currentSurface?.release() }
                                    currentSurface = null
                                    return true
                                }
                                override fun onSurfaceTextureUpdated(surface: SurfaceTexture) {}
                            }
                        }
                    },
                    update = { textureView ->
                        if (textureView.isAvailable && textureView.surfaceTexture != null) {
                            val s = currentSurface ?: Surface(textureView.surfaceTexture).also { currentSurface = it }
                            runCatching { mediaPlayerRef?.setSurface(s) }
                        }
                    },
                    modifier = Modifier.fillMaxSize()
                )
            }
        } else {
            Column(
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.Center,
                modifier = Modifier.padding(32.dp)
            ) {
                FileTypeBadge(fileName = file.name, size = 64.dp)
                Spacer(modifier = Modifier.height(16.dp))
                Text(
                    text = file.name,
                    color = Color.White,
                    fontSize = 15.sp,
                    fontWeight = FontWeight.Medium,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }
        }

        // Overlay Controls
        AnimatedVisibility(
            visible = controlsVisible,
            enter = fadeIn(),
            exit = fadeOut(),
            modifier = Modifier.fillMaxSize()
        ) {
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .background(Color.Black.copy(alpha = 0.35f))
            ) {
                // Center Play/Pause/Rewind/Forward Controls
                Row(
                    modifier = Modifier.align(Alignment.Center),
                    horizontalArrangement = Arrangement.spacedBy(28.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    // Rewind 10s
                    IconButton(
                        onClick = {
                            val target = (currentPosition - 10000L).coerceAtLeast(0L)
                            runCatching { mediaPlayerRef?.seekTo(target.toInt()) }
                            currentPosition = target
                            if (isCompleted) isCompleted = false
                        },
                        modifier = Modifier
                            .size(46.dp)
                            .clip(CircleShape)
                            .background(Color.Black.copy(alpha = 0.5f))
                    ) {
                        Icon(
                            imageVector = Icons.Default.Replay10,
                            contentDescription = "快退10秒".loc,
                            tint = Color.White,
                            modifier = Modifier.size(28.dp)
                        )
                    }

                    // Main Play/Pause Button
                    IconButton(
                        onClick = {
                            mediaPlayerRef?.let { mp ->
                                runCatching {
                                    if (isCompleted) {
                                        mp.seekTo(0)
                                        mp.start()
                                        isPlaying = true
                                        isCompleted = false
                                    } else if (mp.isPlaying) {
                                        mp.pause()
                                        isPlaying = false
                                    } else {
                                        mp.start()
                                        isPlaying = true
                                    }
                                }
                            }
                        },
                        modifier = Modifier
                            .size(64.dp)
                            .clip(CircleShape)
                            .background(Color.Black.copy(alpha = 0.65f))
                            .border(1.2.dp, Color.White.copy(alpha = 0.45f), CircleShape)
                    ) {
                        Icon(
                            imageVector = when {
                                isCompleted -> Icons.Default.Replay
                                isPlaying -> Icons.Default.Pause
                                else -> Icons.Default.PlayArrow
                            },
                            contentDescription = if (isPlaying) "暂停".loc else "播放".loc,
                            tint = Color.White,
                            modifier = Modifier
                                .size(36.dp)
                                .offset(x = if (!isPlaying && !isCompleted) 2.dp else 0.dp)
                        )
                    }

                    // Forward 10s
                    IconButton(
                        onClick = {
                            val target = (currentPosition + 10000L).coerceAtMost(duration)
                            runCatching { mediaPlayerRef?.seekTo(target.toInt()) }
                            currentPosition = target
                        },
                        modifier = Modifier
                            .size(46.dp)
                            .clip(CircleShape)
                            .background(Color.Black.copy(alpha = 0.5f))
                    ) {
                        Icon(
                            imageVector = Icons.Default.Forward10,
                            contentDescription = "快进10秒".loc,
                            tint = Color.White,
                            modifier = Modifier.size(28.dp)
                        )
                    }
                }

                // Bottom Scrubber Bar & Speed Selector
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .align(Alignment.BottomCenter)
                        .background(
                            brush = Brush.verticalGradient(
                                colors = listOf(Color.Transparent, Color.Black.copy(alpha = 0.85f))
                            )
                        )
                        .padding(horizontal = 16.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Text(
                        text = formatVideoTime(if (isDragging) dragPosition.toLong() else currentPosition),
                        color = Color.White.copy(alpha = 0.95f),
                        fontSize = 12.sp,
                        fontFamily = FontFamily.Monospace
                    )

                    Slider(
                        value = if (isDragging) dragPosition else currentPosition.toFloat().coerceIn(0f, maxOf(1f, duration.toFloat())),
                        onValueChange = { newVal ->
                            isDragging = true
                            dragPosition = newVal
                        },
                        onValueChangeFinished = {
                            val targetMs = dragPosition.toInt()
                            runCatching { mediaPlayerRef?.seekTo(targetMs) }
                            currentPosition = targetMs.toLong()
                            if (isCompleted && targetMs < duration) isCompleted = false
                            isDragging = false
                        },
                        valueRange = 0f..maxOf(1f, duration.toFloat()),
                        colors = SliderDefaults.colors(
                            thumbColor = colors.accentIndigo,
                            activeTrackColor = colors.accentIndigo,
                            inactiveTrackColor = Color.White.copy(alpha = 0.35f)
                        ),
                        modifier = Modifier
                            .weight(1f)
                            .padding(horizontal = 8.dp)
                    )

                    Text(
                        text = formatVideoTime(duration),
                        color = Color.White.copy(alpha = 0.95f),
                        fontSize = 12.sp,
                        fontFamily = FontFamily.Monospace
                    )

                    Spacer(modifier = Modifier.width(10.dp))

                    // Speed Pill & Dropdown Menu
                    Box {
                        Surface(
                            onClick = { showSpeedMenu = !showSpeedMenu },
                            shape = RoundedCornerShape(12.dp),
                            color = Color.White.copy(alpha = 0.2f),
                            border = androidx.compose.foundation.BorderStroke(0.6.dp, Color.White.copy(alpha = 0.4f))
                        ) {
                            Text(
                                text = "${if (currentSpeed == currentSpeed.toInt().toFloat()) "${currentSpeed.toInt()}" else "$currentSpeed"}×",
                                color = Color.White,
                                fontSize = 12.sp,
                                fontWeight = FontWeight.SemiBold,
                                fontFamily = FontFamily.Monospace,
                                modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp)
                            )
                        }

                        DropdownMenu(
                            expanded = showSpeedMenu,
                            onDismissRequest = { showSpeedMenu = false },
                            containerColor = colors.surface
                        ) {
                            listOf(0.5f, 0.75f, 1.0f, 1.25f, 1.5f, 2.0f).forEach { spd ->
                                DropdownMenuItem(
                                    text = {
                                        Text(
                                            text = "${spd}×",
                                            color = if (currentSpeed == spd) colors.accentIndigo else colors.textPrimary,
                                            fontWeight = if (currentSpeed == spd) FontWeight.Bold else FontWeight.Normal
                                        )
                                    },
                                    onClick = {
                                        changeSpeed(spd)
                                        showSpeedMenu = false
                                    }
                                )
                            }
                        }
                    }
                }
            }
        }
    }
}

private fun formatVideoTime(ms: Long): String {
    val totalSeconds = (ms / 1000).coerceAtLeast(0)
    val minutes = totalSeconds / 60
    val seconds = totalSeconds % 60
    return String.format(java.util.Locale.US, "%02d:%02d", minutes, seconds)
}

private data class PreparedHtmlDocument(
    val html: String,
    val isMarp: Boolean,
    val isGenerativeUi: Boolean,
    val initialIsDark: Boolean
)

private data class LoadedDocWebViewState(
    val html: String,
    val isDark: Boolean,
    val isGenerativeUi: Boolean
)

private sealed interface HtmlPreviewPrepState {
    data object Loading : HtmlPreviewPrepState
    data class Ready(val doc: PreparedHtmlDocument) : HtmlPreviewPrepState
    data class Fallback(val message: String) : HtmlPreviewPrepState
}

/**
 * Prepares Marp slide deck HTML for mobile preview while enforcing [GenerativeUIHtmlHelper.STRICT_CSP_META_TAG]
 * through the comment- and raw-text-aware [GenerativeUIHtmlHelper.injectIntoHead], preventing `<!-- marpit -->`
 * or `<!-- <head> -->` from bypassing CSP.
 */
internal fun prepareMarpHtmlForPreview(rawHtml: String): String {
    val mobileSlideStyle = """
        <meta name="viewport" content="width=device-width, initial-scale=1.0, maximum-scale=3.0, user-scalable=yes">
        <style id="agy-mobile-slide-adapt">
        @media screen {
            html, body {
                overflow-y: auto !important;
                overflow-x: hidden !important;
                height: auto !important;
                min-height: 100% !important;
                background-color: #f4f5f7 !important;
                margin: 0 !important;
                padding: 0 !important;
                -webkit-overflow-scrolling: touch !important;
            }
            div#\:\${'$'}p, .bespoke-marp-parent {
                display: flex !important;
                flex-direction: column !important;
                align-items: center !important;
                padding: 16px 12px !important;
                gap: 16px !important;
                position: static !important;
                inset: auto !important;
                height: auto !important;
                overflow: visible !important;
            }
            svg[data-marpit-svg], svg.bespoke-marp-slide {
                display: block !important;
                width: 100% !important;
                max-width: 680px !important;
                height: auto !important;
                opacity: 1 !important;
                visibility: visible !important;
                content-visibility: visible !important;
                position: static !important;
                box-shadow: 0 4px 14px rgba(0,0,0,0.08) !important;
                border-radius: 10px !important;
                background: #ffffff !important;
                margin: 0 auto !important;
                transform: none !important;
                filter: none !important;
            }
            svg.bespoke-marp-slide * {
                visibility: visible !important;
            }
            [data-bespoke-marp-fragment] {
                visibility: visible !important;
                opacity: 1 !important;
            }
            .bespoke-marp-osc, .bespoke-progress-parent, .bespoke-marp-overview-header {
                display: none !important;
            }
        }
        </style>
        <script id="agy-mobile-guard">
        try {
            const noop = () => {};
            window.history.replaceState = noop;
            window.history.pushState = noop;
        } catch (_) {}
        const activateAll = () => {
            try {
                document.querySelectorAll("svg[data-marpit-svg], svg.bespoke-marp-slide").forEach(s => {
                    s.classList.add("bespoke-marp-active");
                    s.removeAttribute("aria-hidden");
                });
                document.querySelectorAll("[data-bespoke-marp-fragment]").forEach(f => {
                    f.setAttribute("data-bespoke-marp-fragment", "active");
                });
            } catch (_) {}
        };
        activateAll();
        window.addEventListener("DOMContentLoaded", activateAll);
        window.addEventListener("load", () => {
            activateAll();
            setTimeout(activateAll, 100);
            setTimeout(activateAll, 500);
        });
        </script>
    """.trimIndent()

    val marpInjection = listOf(
        GenerativeUIHtmlHelper.STRICT_CSP_META_TAG,
        mobileSlideStyle,
        GenerativeUIHtmlHelper.CLIPBOARD_BRIDGE_SCRIPT_TAG
    ).joinToString("\n")

    return GenerativeUIHtmlHelper.injectIntoHead(
        html = rawHtml,
        injection = marpInjection,
        rootThemeClass = null
    )
}

@Composable
private fun HtmlDocumentViewer(file: File, colors: AppColors = AntigravityTheme.colors) {
    val context = LocalContext.current
    val isDark = colors.isDark
    val initialIsDark = remember(file) { isDark }
    var webViewInitFailed by remember(file) { mutableStateOf(false) }
    var renderCrashed by remember(file) { mutableStateOf(false) }
    var reloadGeneration by remember(file) { mutableIntStateOf(0) }

    val prepState by produceState<HtmlPreviewPrepState>(initialValue = HtmlPreviewPrepState.Loading, key1 = file) {
        value = withContext(Dispatchers.IO) {
            try {
                val fileSize = file.length()
                if (fileSize > WebViewSafety.MAX_INLINE_HTML_PREVIEW_BYTES) {
                    DiagnosticLogStore.record(
                        "DocumentPreviewSheet",
                        "HTML file exceeds inline WebView ceiling (${fileSize}B), routing to fallback",
                        level = "WARN"
                    )
                    return@withContext HtmlPreviewPrepState.Fallback("无法加载 HTML 预览".loc)
                }

                var htmlContent = file.readText(Charsets.UTF_8).trim()
                if (!htmlContent.startsWith("<") && (htmlContent.startsWith("PCFE") || htmlContent.startsWith("PD!"))) {
                    try {
                        val decoded = String(Base64.decode(htmlContent, Base64.DEFAULT), Charsets.UTF_8)
                        if (decoded.contains("<html", ignoreCase = true) || decoded.contains("<!DOCTYPE", ignoreCase = true)) {
                            htmlContent = decoded
                        }
                    } catch (_: Throwable) {}
                }

                val isMarp = htmlContent.contains("data-marpit-svg", ignoreCase = true) ||
                    htmlContent.contains("bespoke-marp", ignoreCase = true) ||
                    htmlContent.contains("marpit", ignoreCase = true)

                val preparedDoc = if (isMarp) {
                    htmlContent = prepareMarpHtmlForPreview(htmlContent)
                    PreparedHtmlDocument(
                        html = htmlContent,
                        isMarp = true,
                        isGenerativeUi = false,
                        initialIsDark = initialIsDark
                    )
                } else {
                    val prepared = GenerativeUIHtmlHelper.prepareStandaloneHtml(htmlContent, initialIsDark)
                    PreparedHtmlDocument(
                        html = prepared.html,
                        isMarp = false,
                        isGenerativeUi = prepared.isGenerativeUi,
                        initialIsDark = initialIsDark
                    )
                }
                HtmlPreviewPrepState.Ready(preparedDoc)
            } catch (ce: CancellationException) {
                throw ce
            } catch (t: Throwable) {
                DiagnosticLogStore.recordError("DocumentPreviewSheet", "Failed to prepare HTML preview", t)
                HtmlPreviewPrepState.Fallback("无法加载 HTML 预览".loc)
            }
        }
    }

    when (val state = prepState) {
        is HtmlPreviewPrepState.Loading -> {
            Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                CircularProgressIndicator(color = colors.accentIndigo)
            }
        }
        is HtmlPreviewPrepState.Fallback -> {
            OfficeDocumentFallback(file = file, colors = colors, customMessage = state.message)
        }
        is HtmlPreviewPrepState.Ready -> {
            val currentPrepared = state.doc
            if (webViewInitFailed) {
                OfficeDocumentFallback(
                    file = file,
                    colors = colors,
                    customMessage = "无法加载 HTML 预览".loc
                )
            } else if (renderCrashed) {
                OfficeDocumentFallback(
                    file = file,
                    colors = colors,
                    customMessage = "网页渲染已重置，点击重新加载".loc,
                    onRetry = {
                        renderCrashed = false
                        reloadGeneration++
                    }
                )
            } else {
                val isReleased = remember(reloadGeneration) { java.util.concurrent.atomic.AtomicBoolean(false) }
                key(reloadGeneration) {
                    AndroidView(
                        modifier = Modifier.fillMaxSize(),
                        factory = { ctx ->
                            isReleased.set(false)
                            val container = FrameLayout(ctx).apply {
                                layoutParams = ViewGroup.LayoutParams(
                                    ViewGroup.LayoutParams.MATCH_PARENT,
                                    ViewGroup.LayoutParams.MATCH_PARENT
                                )
                            }
                            val created = WebViewSafety.createSafeWebView(ctx, "DocumentPreviewSheet")
                            if (created == null) {
                                webViewInitFailed = true
                                return@AndroidView container
                            }
                            try {
                                val activeMainOriginIsAbout = java.util.concurrent.atomic.AtomicBoolean(true)
                                val lastUserTouchAtMs = java.util.concurrent.atomic.AtomicLong(0L)
                                created.apply {
                                    layoutParams = FrameLayout.LayoutParams(
                                        ViewGroup.LayoutParams.MATCH_PARENT,
                                        ViewGroup.LayoutParams.MATCH_PARENT
                                    )
                                    // Prevent ModalBottomSheet swipe-to-dismiss from hijacking HTML scrolling
                                    // while also recording user-gesture timestamps for the clipboard bridge.
                                    @Suppress("ClickableViewAccessibility")
                                    setOnTouchListener { v, event ->
                                        if (event != null) {
                                            when (event.actionMasked) {
                                                android.view.MotionEvent.ACTION_DOWN -> {
                                                    lastUserTouchAtMs.set(android.os.SystemClock.uptimeMillis())
                                                    v.parent?.requestDisallowInterceptTouchEvent(true)
                                                }
                                                android.view.MotionEvent.ACTION_MOVE -> {
                                                    v.parent?.requestDisallowInterceptTouchEvent(true)
                                                }
                                                android.view.MotionEvent.ACTION_UP -> {
                                                    lastUserTouchAtMs.set(android.os.SystemClock.uptimeMillis())
                                                    v.parent?.requestDisallowInterceptTouchEvent(false)
                                                }
                                                android.view.MotionEvent.ACTION_CANCEL -> {
                                                    v.parent?.requestDisallowInterceptTouchEvent(false)
                                                }
                                            }
                                        }
                                        false
                                    }
                                    setBackgroundColor(
                                        when {
                                            currentPrepared.isMarp -> android.graphics.Color.parseColor("#F4F5F7")
                                            currentPrepared.isGenerativeUi -> android.graphics.Color.parseColor(
                                                if (isDark) GenerativeUIHtmlHelper.DARK_BG_HEX else GenerativeUIHtmlHelper.LIGHT_BG_HEX
                                            )
                                            else -> android.graphics.Color.WHITE
                                        }
                                    )
                                    webViewClient = object : WebViewClient() {
                                        override fun onPageStarted(view: WebView?, url: String?, favicon: Bitmap?) {
                                            super.onPageStarted(view, url, favicon)
                                            activeMainOriginIsAbout.set(url.isNullOrEmpty() || url.startsWith("about:"))
                                        }

                                        override fun shouldOverrideUrlLoading(view: WebView?, request: WebResourceRequest?): Boolean {
                                            val reqUrl = request?.url ?: return true
                                            val scheme = reqUrl.scheme?.lowercase().orEmpty()
                                            if (reqUrl.toString() == "about:blank" || scheme == "about") {
                                                return false
                                            }
                                            if (scheme == "file" || scheme == "content" || scheme == "intent" || scheme == "javascript") {
                                                return true
                                            }
                                            if (request.isForMainFrame && request.hasGesture() && (scheme == "http" || scheme == "https")) {
                                                com.antigravity.mobile.ui.util.InAppBrowserUtils.openUrl(context, reqUrl.toString())
                                            }
                                            return true
                                        }

                                        override fun shouldInterceptRequest(view: WebView?, request: WebResourceRequest?): WebResourceResponse? {
                                            val reqUrl = request?.url
                                            val allowed = GenerativeUIHtmlHelper.isAllowedSandboxedSubresource(
                                                url = reqUrl?.toString(),
                                                scheme = reqUrl?.scheme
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

                                        override fun onRenderProcessGone(
                                            view: WebView?,
                                            detail: RenderProcessGoneDetail?
                                        ): Boolean {
                                            DiagnosticLogStore.recordError(
                                                "DocumentPreviewSheet",
                                                "HTML WebView render process gone (didCrash=${detail?.didCrash()}, priority=${detail?.rendererPriorityAtExit()})",
                                                null
                                            )
                                            if (isReleased.compareAndSet(false, true)) {
                                                view?.let { dead ->
                                                    WebViewSafety.releaseSafeWebView(
                                                        dead,
                                                        listOf(GenerativeUIHtmlHelper.CLIPBOARD_BRIDGE_NAME)
                                                    )
                                                }
                                            }
                                            renderCrashed = true
                                            return true
                                        }
                                    }
                                    webChromeClient = WebChromeClient()
                                    settings.apply {
                                        @Suppress("SetJavaScriptEnabled")
                                        javaScriptEnabled = true
                                        domStorageEnabled = false
                                        databaseEnabled = false
                                        allowFileAccess = false
                                        allowContentAccess = false
                                        @Suppress("DEPRECATION")
                                        allowFileAccessFromFileURLs = false
                                        @Suppress("DEPRECATION")
                                        allowUniversalAccessFromFileURLs = false
                                        mixedContentMode = WebSettings.MIXED_CONTENT_NEVER_ALLOW
                                        builtInZoomControls = true
                                        displayZoomControls = false
                                        useWideViewPort = true
                                        loadWithOverviewMode = true
                                    }
                                    addJavascriptInterface(
                                        AndroidWebViewClipboardBridge(
                                            appContext = ctx.applicationContext,
                                            isAllowedOrigin = { activeMainOriginIsAbout.get() },
                                            isReleased = { isReleased.get() },
                                            hasRecentUserGesture = {
                                                val t = lastUserTouchAtMs.get()
                                                t > 0L && (android.os.SystemClock.uptimeMillis() - t) <= 3_000L
                                            }
                                        ),
                                        GenerativeUIHtmlHelper.CLIPBOARD_BRIDGE_NAME
                                    )
                                    tag = LoadedDocWebViewState(
                                        html = currentPrepared.html,
                                        isDark = currentPrepared.initialIsDark,
                                        isGenerativeUi = currentPrepared.isGenerativeUi
                                    )
                                    loadDataWithBaseURL("about:blank", currentPrepared.html, "text/html", "utf-8", null)
                                }
                                container.addView(created)
                            } catch (t: Throwable) {
                                DiagnosticLogStore.recordError("DocumentPreviewSheet", "HTML WebView configuration failed", t)
                                WebViewSafety.releaseSafeWebView(created, listOf(GenerativeUIHtmlHelper.CLIPBOARD_BRIDGE_NAME))
                                webViewInitFailed = true
                            }
                            container
                        },
                        update = { container ->
                            if (isReleased.get()) return@AndroidView
                            val wv = container.getChildAt(0) as? WebView ?: return@AndroidView
                            runCatching {
                                val prev = wv.tag as? LoadedDocWebViewState
                                if (prev == null || prev.html != currentPrepared.html) {
                                    wv.setBackgroundColor(
                                        when {
                                            currentPrepared.isMarp -> android.graphics.Color.parseColor("#F4F5F7")
                                            currentPrepared.isGenerativeUi -> android.graphics.Color.parseColor(
                                                if (isDark) GenerativeUIHtmlHelper.DARK_BG_HEX else GenerativeUIHtmlHelper.LIGHT_BG_HEX
                                            )
                                            else -> android.graphics.Color.WHITE
                                        }
                                    )
                                    wv.tag = LoadedDocWebViewState(
                                        html = currentPrepared.html,
                                        isDark = currentPrepared.initialIsDark,
                                        isGenerativeUi = currentPrepared.isGenerativeUi
                                    )
                                    wv.loadDataWithBaseURL("about:blank", currentPrepared.html, "text/html", "utf-8", null)
                                    if (currentPrepared.isGenerativeUi && currentPrepared.initialIsDark != isDark) {
                                        wv.tag = LoadedDocWebViewState(
                                            html = currentPrepared.html,
                                            isDark = isDark,
                                            isGenerativeUi = true
                                        )
                                        wv.evaluateJavascript(
                                            GenerativeUIHtmlHelper.liveThemeUpdateJs(isDark, GenerativeUIHtmlHelper.RenderMode.STANDALONE),
                                            null
                                        )
                                    }
                                } else if (prev.isDark != isDark && prev.isGenerativeUi) {
                                    wv.setBackgroundColor(
                                        android.graphics.Color.parseColor(
                                            if (isDark) GenerativeUIHtmlHelper.DARK_BG_HEX else GenerativeUIHtmlHelper.LIGHT_BG_HEX
                                        )
                                    )
                                    wv.tag = prev.copy(isDark = isDark)
                                    wv.evaluateJavascript(
                                        GenerativeUIHtmlHelper.liveThemeUpdateJs(isDark, GenerativeUIHtmlHelper.RenderMode.STANDALONE),
                                        null
                                    )
                                }
                            }.onFailure { t ->
                                DiagnosticLogStore.recordError("DocumentPreviewSheet", "HTML WebView update failed", t)
                            }
                        },
                        onRelease = { container ->
                            if (!isReleased.compareAndSet(false, true)) return@AndroidView
                            val wv = container.getChildAt(0) as? WebView
                            if (wv != null) {
                                WebViewSafety.releaseSafeWebView(wv, listOf(GenerativeUIHtmlHelper.CLIPBOARD_BRIDGE_NAME))
                            }
                            runCatching { container.removeAllViews() }
                        }
                    )
                }
            }
        }
    }
}

private data class PptxSlide(
    val slideNumber: Int,
    val imageEntryName: String? = null,
    val categoryBadge: String? = null,
    val title: String? = null,
    val subtitle: String? = null,
    val items: List<String> = emptyList(),
    val isDarkTheme: Boolean = true
)

/**
 * Lock-free reference-counted close gate that guarantees a native resource (ZipFile, PdfRenderer,
 * ParcelFileDescriptor) is closed exactly once after all in-flight IO workers finish, without
 * blocking the Main thread in [close] and without any TOCTOU window where an exiting worker
 * could miss a concurrent [close] call.
 */
internal class DeferredCloseGate(
    private val onClose: () -> Unit
) {
    private val state = java.util.concurrent.atomic.AtomicInteger(0)
    private val closedOnce = java.util.concurrent.atomic.AtomicBoolean(false)

    val isClosed: Boolean
        get() = (state.get() and CLOSED_BIT) != 0

    fun tryEnter(): Boolean {
        while (true) {
            val cur = state.get()
            if ((cur and CLOSED_BIT) != 0) return false
            val next = cur + 1
            if ((next and COUNT_MASK) == 0) return false
            if (state.compareAndSet(cur, next)) return true
        }
    }

    fun exit() {
        while (true) {
            val cur = state.get()
            val count = cur and COUNT_MASK
            if (count <= 0) return
            val next = (cur and CLOSED_BIT) or (count - 1)
            if (state.compareAndSet(cur, next)) {
                if ((next and CLOSED_BIT) != 0 && (next and COUNT_MASK) == 0) {
                    invokeOnCloseOnce()
                }
                return
            }
        }
    }

    fun close() {
        while (true) {
            val cur = state.get()
            if ((cur and CLOSED_BIT) != 0) return
            val next = cur or CLOSED_BIT
            if (state.compareAndSet(cur, next)) {
                if ((next and COUNT_MASK) == 0) {
                    invokeOnCloseOnce()
                }
                return
            }
        }
    }

    private fun invokeOnCloseOnce() {
        if (closedOnce.compareAndSet(false, true)) {
            onClose()
        }
    }

    companion object {
        private const val CLOSED_BIT = 1 shl 30
        private const val COUNT_MASK = CLOSED_BIT - 1
    }
}

/**
 * Lazy, byte-budgeted PPTX slide image decoder preventing OOM when opening image-heavy
 * presentations (up to 100 slides) by decoding only visible slides into a 48 MiB LRU cache.
 */
private class LazyPptxImageHolder(file: File) {
    private val zipFile = ZipFile(file)
    private val mutex = Mutex()
    private val imageCache = object : android.util.LruCache<String, Bitmap>(48 * 1024) {
        override fun sizeOf(key: String, value: Bitmap): Int {
            return ((value.allocationByteCount + 1023) / 1024).coerceIn(1, 48 * 1024)
        }
    }
    private val closeGate = DeferredCloseGate {
        runCatching { zipFile.close() }
        imageCache.evictAll()
    }

    suspend fun getOrDecodeSlide(entryName: String): Bitmap? = withContext(Dispatchers.IO) {
        if (!closeGate.tryEnter()) return@withContext null
        try {
            imageCache.get(entryName)?.let { if (!it.isRecycled) return@withContext it }
            mutex.withLock {
                if (closeGate.isClosed) return@withLock null
                imageCache.get(entryName)?.let { if (!it.isRecycled) return@withLock it }
                try {
                    val entry = runCatching { zipFile.getEntry(entryName) }.getOrNull() ?: return@withLock null
                    if (entry.size > MAX_PPTX_IMAGE_ENTRY_BYTES) return@withLock null
                    val bytes = runCatching {
                        zipFile.getInputStream(entry).use { input ->
                            readBoundedZipStream(input, MAX_PPTX_IMAGE_ENTRY_BYTES, MAX_PPTX_IMAGE_ENTRY_BYTES)
                        }
                    }.getOrNull() ?: return@withLock null

                    val boundsOptions = BitmapFactory.Options().apply { inJustDecodeBounds = true }
                    BitmapFactory.decodeByteArray(bytes, 0, bytes.size, boundsOptions)

                    var sampleSize = 1
                    val targetWidth = 1440
                    val targetHeight = 2560
                    if (boundsOptions.outWidth > 0 && boundsOptions.outHeight > 0) {
                        while (boundsOptions.outWidth / (sampleSize * 2) >= targetWidth ||
                            boundsOptions.outHeight / (sampleSize * 2) >= targetHeight
                        ) {
                            sampleSize *= 2
                        }
                    }
                    val decodeOptions = BitmapFactory.Options().apply {
                        inSampleSize = sampleSize
                        inPreferredConfig = Bitmap.Config.RGB_565
                    }
                    val bmp = try {
                        BitmapFactory.decodeByteArray(bytes, 0, bytes.size, decodeOptions)
                    } catch (_: OutOfMemoryError) {
                        imageCache.evictAll()
                        val retryOpts = BitmapFactory.Options().apply {
                            inSampleSize = sampleSize * 2
                            inPreferredConfig = Bitmap.Config.RGB_565
                        }
                        runCatching { BitmapFactory.decodeByteArray(bytes, 0, bytes.size, retryOpts) }.getOrNull()
                    }
                    if (bmp != null) {
                        if (closeGate.isClosed) {
                            runCatching { bmp.recycle() }
                            return@withLock null
                        }
                        imageCache.put(entryName, bmp)
                    }
                    bmp
                } catch (ce: CancellationException) {
                    throw ce
                } catch (t: Throwable) {
                    DiagnosticLogStore.recordError("DocumentPreviewSheet", "PPTX slide image decode failed ($entryName)", t)
                    null
                }
            }
        } finally {
            closeGate.exit()
        }
    }

    fun close() {
        closeGate.close()
        imageCache.evictAll()
    }
}

/**
 * PPTX Document Viewer.
 * Solves the previous preview bug where a blank white template dummy thumbnail in docProps/thumbnail.jpeg
 * caused all slide XML parsing to be skipped.
 * Now parses all ppt/slides/slide{N}.xml numerically, extracts structured shapes, categories, titles,
 * subtitles, bullet items, and slide theme, and renders each as a 16:9 presentation slide card.
 */
internal const val MAX_PPTX_XML_ENTRY_BYTES = 2L * 1024L * 1024L      // 2 MiB per XML/rels entry
internal const val MAX_PPTX_IMAGE_ENTRY_BYTES = 16L * 1024L * 1024L   // 16 MiB per embedded slide image
internal const val MAX_PPTX_TOTAL_DECOMPRESSED_BYTES = 64L * 1024L * 1024L // 64 MiB cumulative archive budget
internal const val MAX_PPTX_SLIDES = 100
internal const val MAX_PPTX_ZIP_ENTRIES = 2000

/**
 * Reads a ZIP entry stream with strict per-entry and cumulative uncompressed byte caps to prevent
 * ZIP-bomb OOM crashes on untrusted `.pptx` archives. Throws [IOException] if either limit is exceeded.
 */
internal fun readBoundedZipStream(
    input: InputStream,
    maxEntryBytes: Long,
    remainingArchiveBudget: Long
): ByteArray {
    val limit = minOf(maxEntryBytes, remainingArchiveBudget).coerceAtLeast(0L)
    val out = ByteArrayOutputStream()
    val buf = ByteArray(16 * 1024)
    var total = 0L
    while (true) {
        val n = input.read(buf)
        if (n < 0) break
        if (n == 0) continue
        total += n
        if (total > limit) {
            throw IOException("ZIP entry exceeded safe decompression limit (${limit}B)")
        }
        out.write(buf, 0, n)
    }
    return out.toByteArray()
}

private val PPTX_SLIDE_IMAGE_REGEX = Regex("""ppt/media/(?:slide|page)[-_]?(\d+)(?:[-_].*?)?\.(?:png|jpe?g|webp)""", RegexOption.IGNORE_CASE)
private val PPTX_SLIDE_XML_REGEX = Regex("""ppt/slides/slide(\d+)\.xml""", RegexOption.IGNORE_CASE)
private val PPTX_REL_TARGET_REGEX = Regex("""<Relationship[^>]+Id="([^"]+)"[^>]+Target="([^"]+)"""", RegexOption.IGNORE_CASE)
private val PPTX_REL_EMBED_REGEX = Regex("""r:embed="([^"]+)"""")
private val PPTX_PARAGRAPH_REGEX = Regex("""<a:p\b.*?</a:p>""", RegexOption.DOT_MATCHES_ALL)
private val PPTX_TEXT_RUN_REGEX = Regex("""<a:t\b[^>]*>(.*?)</a:t>""", RegexOption.DOT_MATCHES_ALL)
private val PPTX_DARK_HEX_REGEX = Regex("""srgbClr val="(0B0F19|111827|1E293B|0A0F1D|000000|0F172A)""", RegexOption.IGNORE_CASE)

@Composable
private fun PptxDocumentViewer(file: File, colors: AppColors) {
    val context = LocalContext.current
    val haptic = rememberHaptic()
    var slides by remember { mutableStateOf<List<PptxSlide>>(emptyList()) }
    var imageHolder by remember { mutableStateOf<LazyPptxImageHolder?>(null) }
    var isLoading by remember { mutableStateOf(true) }
    var errorMessage by remember { mutableStateOf<String?>(null) }

    DisposableEffect(file) {
        onDispose {
            // Release Compose state references without synchronously recycling published bitmaps,
            // avoiding RenderThread/HWUI "Canvas: trying to use a recycled bitmap" crashes during
            // dismiss animations; on API 26+ NativeAllocationRegistry reclaims pixels automatically.
            slides = emptyList()
            imageHolder?.close()
            imageHolder = null
        }
    }

    LaunchedEffect(file) {
        withContext(Dispatchers.IO) {
            val parsedSlides = mutableListOf<PptxSlide>()
            var openedImageHolder: LazyPptxImageHolder? = null
            try {
                var remainingBudget = MAX_PPTX_TOTAL_DECOMPRESSED_BYTES
                fun readEntryBytes(zip: ZipFile, entry: java.util.zip.ZipEntry, maxEntryBytes: Long): ByteArray {
                    if (entry.size > maxEntryBytes || entry.size > remainingBudget) {
                        throw IOException("PPTX entry too large: ${entry.name} (${entry.size}B)")
                    }
                    val data = zip.getInputStream(entry).use { input ->
                        readBoundedZipStream(input, maxEntryBytes, remainingBudget)
                    }
                    remainingBudget -= data.size.toLong()
                    return data
                }

                ZipFile(file).use { zip ->
                val entries = zip.entries().asSequence().take(MAX_PPTX_ZIP_ENTRIES).toList()

                // Check for slide-rendered image exports (e.g. ppt/media/slide_1.png, Slide-1-image-1.png, page-1.png, etc.)
                val slideImageEntries = mutableMapOf<Int, java.util.zip.ZipEntry>()
                for (entry in entries) {
                    val match = PPTX_SLIDE_IMAGE_REGEX.find(entry.name)
                    if (match != null) {
                        val num = match.groupValues[1].toIntOrNull() ?: 1
                        if (!slideImageEntries.containsKey(num)) {
                            slideImageEntries[num] = entry
                        }
                    }
                }

                // If slide images not identified by filename, check slide .rels for background/embedded images
                val xmlEntries = entries.filter { PPTX_SLIDE_XML_REGEX.matches(it.name) }
                    .sortedBy { PPTX_SLIDE_XML_REGEX.find(it.name)?.groupValues?.get(1)?.toIntOrNull() ?: 999 }
                    .take(MAX_PPTX_SLIDES)

                if (slideImageEntries.isEmpty() && xmlEntries.isNotEmpty()) {
                    for (xmlEntry in xmlEntries) {
                        val slideNum = PPTX_SLIDE_XML_REGEX.find(xmlEntry.name)?.groupValues?.get(1)?.toIntOrNull() ?: continue
                        val relEntryName = "ppt/slides/_rels/slide$slideNum.xml.rels"
                        val relEntry = zip.getEntry(relEntryName)
                        if (relEntry != null) {
                            val relXml = String(readEntryBytes(zip, relEntry, MAX_PPTX_XML_ENTRY_BYTES), Charsets.UTF_8)
                            val relTargets = PPTX_REL_TARGET_REGEX.findAll(relXml).associate {
                                it.groupValues[1] to it.groupValues[2]
                            }
                            val slideXml = String(readEntryBytes(zip, xmlEntry, MAX_PPTX_XML_ENTRY_BYTES), Charsets.UTF_8)
                            val embeds = PPTX_REL_EMBED_REGEX.findAll(slideXml).map { it.groupValues[1] }.toList()
                            for (embedId in embeds) {
                                val rawTarget = relTargets[embedId] ?: continue
                                val normalizedTarget = if (rawTarget.startsWith("../")) {
                                    "ppt/" + rawTarget.removePrefix("../")
                                } else {
                                    "ppt/slides/" + rawTarget
                                }
                                val imgEntry = zip.getEntry(normalizedTarget)
                                if (imgEntry != null && (normalizedTarget.endsWith(".png", true) || normalizedTarget.endsWith(".jpg", true) || normalizedTarget.endsWith(".jpeg", true) || normalizedTarget.endsWith(".webp", true))) {
                                    slideImageEntries[slideNum] = imgEntry
                                    break
                                }
                            }
                        }
                    }
                }

                if (slideImageEntries.isNotEmpty()) {
                    // Record slide image entry names for lazy on-demand decoding in LazyColumn.
                    val sortedKeys = slideImageEntries.keys.sorted().take(MAX_PPTX_SLIDES)
                    for (num in sortedKeys) {
                        val entry = slideImageEntries[num]!!
                        if (entry.size <= MAX_PPTX_IMAGE_ENTRY_BYTES) {
                            parsedSlides.add(PptxSlide(slideNumber = num, imageEntryName = entry.name))
                        }
                    }
                    if (parsedSlides.isNotEmpty()) {
                        openedImageHolder = LazyPptxImageHolder(file)
                    }
                } else {
                    // Parse structured XML slides from ppt/slides/slide{N}.xml (numerical order)
                    // Matches DrawingML paragraphs <a:p> globally to cover shapes, tables, group shapes, and text frames
                    for (xmlEntry in xmlEntries) {
                        val slideNum = PPTX_SLIDE_XML_REGEX.find(xmlEntry.name)?.groupValues?.get(1)?.toIntOrNull()
                            ?: (parsedSlides.size + 1)
                        val xmlContent = String(readEntryBytes(zip, xmlEntry, MAX_PPTX_XML_ENTRY_BYTES), Charsets.UTF_8)

                        val isDark = PPTX_DARK_HEX_REGEX.containsMatchIn(xmlContent) || xmlContent.contains("0B0F19", ignoreCase = true)
                        val paragraphs = PPTX_PARAGRAPH_REGEX.findAll(xmlContent).map { it.value }.toList()
                        val texts = mutableListOf<String>()

                        for (p in paragraphs) {
                            val runs = PPTX_TEXT_RUN_REGEX.findAll(p).map { m ->
                                unescapeXml(m.groupValues[1])
                            }.filter { it.isNotEmpty() }.toList()

                            if (runs.isNotEmpty()) {
                                val line = runs.joinToString("").trim()
                                if (line.isNotBlank()) {
                                    texts.add(line)
                                }
                            }
                        }

                        var categoryBadge: String? = null
                        var slideTitle: String? = null
                        var subtitle: String? = null
                        var rem = texts.toList()

                        if (rem.isNotEmpty()) {
                            val first = rem.first()
                            // Determine if first shape is category/theme badge
                            if (first.length <= 32 && (first.all { it.isUpperCase() || it.isDigit() || it.isWhitespace() || it == '-' || it == '_' || it == '/' || it == ':' }
                                    || listOf("DEMO", "SYSTEM", "EVOLUTION", "CHALLENGES", "ARCHITECTURE", "OVERVIEW", "KEYNOTE").any { first.contains(it, ignoreCase = true) })) {
                                categoryBadge = first
                                rem = rem.drop(1)
                            }
                        }

                        if (rem.isNotEmpty()) {
                            slideTitle = rem.first()
                            rem = rem.drop(1)
                        }

                        if (rem.isNotEmpty()) {
                            val candidateSub = rem.first()
                            if (candidateSub.length <= 120 && !candidateSub.startsWith("01") && !candidateSub.startsWith("第一代".loc) && !candidateSub.startsWith("•")) {
                                subtitle = candidateSub
                                rem = rem.drop(1)
                            }
                        }

                        // Filter out bottom footer boilerplate
                        val items = rem.filter { t ->
                            !listOf("PPT Master", "Tech Presentation", "Release: v", "Page 0", "• Page").any { t.contains(it, ignoreCase = true) }
                        }

                        parsedSlides.add(
                            PptxSlide(
                                slideNumber = slideNum,
                                categoryBadge = categoryBadge,
                                title = slideTitle ?: "幻灯片 %d".loc(slideNum),
                                subtitle = subtitle,
                                items = items,
                                isDarkTheme = isDark
                            )
                        )
                    }
                }

                }

                withContext(Dispatchers.Main) {
                    imageHolder?.close()
                    imageHolder = openedImageHolder
                    slides = parsedSlides
                    isLoading = false
                }
            } catch (ce: CancellationException) {
                openedImageHolder?.close()
                throw ce
            } catch (t: Throwable) {
                openedImageHolder?.close()
                DiagnosticLogStore.recordError("DocumentPreviewSheet", "Failed to parse PPTX preview", t)
                withContext(Dispatchers.Main) {
                    errorMessage = t.localizedMessage ?: "无法解析幻灯片".loc
                    isLoading = false
                }
            }
        }
    }

    if (isLoading) {
        Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
            CircularProgressIndicator(color = colors.accentIndigo, modifier = Modifier.size(32.dp))
        }
    } else if (errorMessage != null || slides.isEmpty()) {
        OfficeDocumentFallback(file = file, colors = colors, customMessage = errorMessage)
    } else {
        LazyColumn(
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(
                start = 16.dp, top = 16.dp, end = 16.dp,
                bottom = 16.dp + WindowInsets.navigationBars.asPaddingValues().calculateBottomPadding()
            ),
            verticalArrangement = Arrangement.spacedBy(16.dp)
        ) {
            itemsIndexed(
                slides,
                key = { idx, slide -> "slide_${slide.slideNumber}_$idx" },
                contentType = { _, slide -> if (slide.imageEntryName != null) "pptx_img" else "pptx_card" }
            ) { _, slide ->
                Column(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalAlignment = Alignment.CenterHorizontally
                ) {
                    val entryName = slide.imageEntryName
                    val holder = imageHolder
                    if (entryName != null && holder != null) {
                        val bmp by produceState<Bitmap?>(initialValue = null, entryName, holder) {
                            value = holder.getOrDecodeSlide(entryName)
                        }
                        val currentBmp = bmp
                        if (currentBmp != null && !currentBmp.isRecycled) {
                            val imgBitmap = remember(currentBmp) { currentBmp.asImageBitmap() }
                            Image(
                                bitmap = imgBitmap,
                                contentDescription = "幻灯片 %d".loc(slide.slideNumber),
                                contentScale = ContentScale.FillWidth,
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(12.dp))
                                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                            )
                        } else {
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .height(200.dp)
                                    .clip(RoundedCornerShape(12.dp))
                                    .background(colors.surfaceVariant.copy(alpha = 0.35f))
                                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp)),
                                contentAlignment = Alignment.Center
                            ) {
                                CircularProgressIndicator(color = colors.accentIndigo, modifier = Modifier.size(22.dp), strokeWidth = 2.dp)
                            }
                        }
                    } else {
                        // Presentation Slide Widescreen Card
                        val cardBg = if (slide.isDarkTheme) Color(0xFF0F172A) else colors.surfaceVariant.copy(alpha = 0.5f)
                        val cardBorder = if (slide.isDarkTheme) Color(0xFF334155) else colors.border
                        val titleColor = if (slide.isDarkTheme) Color(0xFFF8FAFC) else colors.textPrimary
                        val subColor = if (slide.isDarkTheme) Color(0xFF94A3B8) else colors.textSecondary
                        val textColor = if (slide.isDarkTheme) Color(0xFFE2E8F0) else colors.textPrimary

                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(14.dp))
                                .background(cardBg)
                                .border(0.8.dp, cardBorder, RoundedCornerShape(14.dp))
                                .padding(16.dp)
                        ) {
                            // Slide Top Bar
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                if (!slide.categoryBadge.isNullOrBlank()) {
                                    Surface(
                                        shape = RoundedCornerShape(4.dp),
                                        color = colors.accentIndigo.copy(alpha = 0.2f)
                                    ) {
                                        Text(
                                            text = slide.categoryBadge,
                                            color = colors.accentIndigo,
                                            fontSize = 10.sp,
                                            fontWeight = FontWeight.Bold,
                                            modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                                        )
                                    }
                                } else {
                                    Spacer(modifier = Modifier.width(1.dp))
                                }

                                Text(
                                    text = String.format(java.util.Locale.US, "%02d / %02d", slide.slideNumber, slides.size),
                                    color = colors.textMuted,
                                    fontSize = 11.sp,
                                    fontFamily = FontFamily.Monospace,
                                    fontWeight = FontWeight.Medium
                                )
                            }

                            Spacer(modifier = Modifier.height(10.dp))

                            // Slide Title
                            Text(
                                text = slide.title ?: "幻灯片 %d".loc(slide.slideNumber),
                                color = titleColor,
                                fontSize = 16.5.sp,
                                fontWeight = FontWeight.Bold,
                                lineHeight = 22.sp
                            )

                            // Slide Subtitle
                            if (!slide.subtitle.isNullOrBlank()) {
                                Spacer(modifier = Modifier.height(4.dp))
                                Text(
                                    text = slide.subtitle,
                                    color = subColor,
                                    fontSize = 12.5.sp,
                                    lineHeight = 17.sp
                                )
                            }

                            // Slide Items
                            if (slide.items.isNotEmpty()) {
                                Spacer(modifier = Modifier.height(12.dp))
                                HorizontalDivider(color = cardBorder.copy(alpha = 0.6f), thickness = 0.5.dp)
                                Spacer(modifier = Modifier.height(10.dp))

                                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                                    slide.items.take(10).forEach { item ->
                                        Row(
                                            modifier = Modifier.fillMaxWidth(),
                                            verticalAlignment = Alignment.Top
                                        ) {
                                            Box(
                                                modifier = Modifier
                                                    .padding(top = 6.dp, end = 8.dp)
                                                    .size(5.dp)
                                                    .clip(CircleShape)
                                                    .background(colors.accentIndigo)
                                            )
                                            Text(
                                                text = item,
                                                color = textColor,
                                                fontSize = 12.sp,
                                                lineHeight = 16.5.sp
                                            )
                                        }
                                    }
                                    if (slide.items.size > 10) {
                                        Text(
                                            text = "• 还有 %d 项演示内容...".loc(slide.items.size - 10),
                                            color = colors.textMuted,
                                            fontSize = 11.sp,
                                            modifier = Modifier.padding(top = 2.dp)
                                        )
                                    }
                                }
                            } else if (slide.subtitle.isNullOrBlank()) {
                                Spacer(modifier = Modifier.height(8.dp))
                                Text(
                                    text = "（本页主要包含图表、表格或版式内容，可点击下方在第三方应用中完整查看）".loc,
                                    color = subColor,
                                    fontSize = 11.5.sp,
                                    lineHeight = 16.sp
                                )
                            }
                        }
                    }

                    Text(
                        text = "第 %1\$d / %2\$d 页".loc(slide.slideNumber, slides.size),
                        color = colors.textMuted,
                        fontSize = 11.5.sp,
                        modifier = Modifier.padding(top = 6.dp)
                    )
                }
            }

            // Bottom Action: Open in External App
            item {
                Spacer(modifier = Modifier.height(8.dp))
                Button(
                    onClick = {
                        haptic.medium()
                        openInExternalApp(context, file)
                    },
                    shape = RoundedCornerShape(10.dp),
                    colors = ButtonDefaults.buttonColors(
                        containerColor = colors.surfaceVariant,
                        contentColor = colors.textPrimary
                    ),
                    border = androidx.compose.foundation.BorderStroke(0.5.dp, colors.border),
                    modifier = Modifier.fillMaxWidth()
                ) {
                    Icon(
                        imageVector = Icons.AutoMirrored.Filled.OpenInNew,
                        contentDescription = null,
                        modifier = Modifier.size(16.dp)
                    )
                    Spacer(modifier = Modifier.width(8.dp))
                    Text(
                        text = "在第三方应用中打开 (WPS / Office 完整放映)".loc,
                        fontSize = 13.5.sp,
                        fontWeight = FontWeight.Medium
                    )
                }
                Spacer(modifier = Modifier.height(16.dp))
            }
        }
    }
}

private fun unescapeXml(text: String): String {
    return text.replace("&amp;", "&")
        .replace("&lt;", "<")
        .replace("&gt;", ">")
        .replace("&quot;", "\"")
        .replace("&apos;", "'")
        .replace("&#39;", "'")
}

internal const val MAX_PDF_BITMAP_DIMENSION_PX = 3600
internal const val MAX_PDF_BITMAP_PIXELS = 4_800_000L // ~19.2 MB ARGB_8888, safely below GPU texture & RecordingCanvas limits

internal fun computeSafePdfBitmapSize(pageWidth: Int, pageHeight: Int, highRes: Boolean): Pair<Int, Int>? {
    if (pageWidth <= 0 || pageHeight <= 0) return null
    val scale = if (highRes) 2f else 1.35f
    val aspect = pageHeight.toDouble() / pageWidth.toDouble()
    var width = (pageWidth * scale).toInt().coerceIn(320, 1800)
    var height = kotlin.math.round(width * aspect).toInt().coerceAtLeast(1)

    if (height > MAX_PDF_BITMAP_DIMENSION_PX) {
        val factor = MAX_PDF_BITMAP_DIMENSION_PX.toDouble() / height.toDouble()
        height = MAX_PDF_BITMAP_DIMENSION_PX
        width = kotlin.math.round(width * factor).toInt().coerceAtLeast(1)
    }
    if (width > MAX_PDF_BITMAP_DIMENSION_PX) {
        val factor = MAX_PDF_BITMAP_DIMENSION_PX.toDouble() / width.toDouble()
        width = MAX_PDF_BITMAP_DIMENSION_PX
        height = kotlin.math.round(height * factor).toInt().coerceAtLeast(1)
    }

    val pixels = width.toLong() * height.toLong()
    if (pixels > MAX_PDF_BITMAP_PIXELS) {
        val factor = kotlin.math.sqrt(MAX_PDF_BITMAP_PIXELS.toDouble() / pixels.toDouble())
        width = kotlin.math.round(width * factor).toInt().coerceAtLeast(1)
        height = kotlin.math.round(height * factor).toInt().coerceAtLeast(1)
    }
    return Pair(width.coerceAtLeast(1), height.coerceAtLeast(1))
}

private class LazyPdfHolder(
    private val fileDescriptor: ParcelFileDescriptor,
    private val renderer: PdfRenderer
) {
    val pageCount: Int = renderer.pageCount
    private val mutex = Mutex()
    // Byte-budgeted LRU (48 MiB measured in KiB) so high-res ARGB_8888 pages (~19 MB each)
    // never accumulate ~230 MB in native bitmap memory.
    private val pageCache = object : android.util.LruCache<Int, Bitmap>(48 * 1024) {
        override fun sizeOf(key: Int, value: Bitmap): Int {
            return ((value.allocationByteCount + 1023) / 1024).coerceIn(1, 48 * 1024)
        }
    }
    private val closeGate = DeferredCloseGate {
        runCatching { renderer.close() }
        runCatching { fileDescriptor.close() }
        pageCache.evictAll()
    }

    suspend fun getOrRenderPage(index: Int, highRes: Boolean): Bitmap? = withContext(Dispatchers.IO) {
        if (!closeGate.tryEnter()) return@withContext null
        try {
            val cacheKey = if (highRes) index + 100_000 else index
            pageCache.get(cacheKey)?.let { if (!it.isRecycled) return@withContext it }
            mutex.withLock {
                if (closeGate.isClosed) return@withLock null
                pageCache.get(cacheKey)?.let { if (!it.isRecycled) return@withLock it }
                if (index < 0 || index >= pageCount) return@withLock null
                try {
                    val page = renderer.openPage(index)
                    try {
                        val (targetWidth, targetHeight) = computeSafePdfBitmapSize(page.width, page.height, highRes)
                            ?: return@withLock null
                        val bitmap = Bitmap.createBitmap(targetWidth, targetHeight, Bitmap.Config.ARGB_8888)
                        bitmap.eraseColor(android.graphics.Color.WHITE)
                        page.render(bitmap, null, null, PdfRenderer.Page.RENDER_MODE_FOR_DISPLAY)
                        if (closeGate.isClosed) {
                            runCatching { bitmap.recycle() }
                            null
                        } else {
                            pageCache.put(cacheKey, bitmap)
                            bitmap
                        }
                    } finally {
                        runCatching { page.close() }
                    }
                } catch (ce: CancellationException) {
                    throw ce
                } catch (t: Throwable) {
                    DiagnosticLogStore.recordError("DocumentPreviewSheet", "PDF page render failed (page=$index)", t)
                    null
                }
            }
        } finally {
            closeGate.exit()
        }
    }

    fun close() {
        closeGate.close()
        pageCache.evictAll()
    }
}

@Composable
private fun PdfDocumentViewer(file: File, colors: AppColors) {
    var holder by remember { mutableStateOf<LazyPdfHolder?>(null) }
    var isLoading by remember { mutableStateOf(true) }
    var errorMessage by remember { mutableStateOf<String?>(null) }
    var highResMode by remember { mutableStateOf(false) }

    DisposableEffect(file) {
        onDispose {
            holder?.close()
            holder = null
        }
    }

    LaunchedEffect(file) {
        holder?.close()
        holder = null
        isLoading = true
        errorMessage = null
        withContext(Dispatchers.IO) {
            var openedFd: ParcelFileDescriptor? = null
            var createdHolder: LazyPdfHolder? = null
            var handedOff = false
            try {
                val fd = ParcelFileDescriptor.open(file, ParcelFileDescriptor.MODE_READ_ONLY)
                openedFd = fd
                val renderer = PdfRenderer(fd)
                val h = LazyPdfHolder(fd, renderer)
                createdHolder = h
                openedFd = null
                withContext(Dispatchers.Main) {
                    holder = h
                    handedOff = true
                    isLoading = false
                }
            } catch (ce: CancellationException) {
                if (!handedOff) {
                    createdHolder?.close()
                    runCatching { openedFd?.close() }
                }
                throw ce
            } catch (t: Throwable) {
                if (!handedOff) {
                    createdHolder?.close()
                    runCatching { openedFd?.close() }
                }
                DiagnosticLogStore.recordError("DocumentPreviewSheet", "Failed to open PDF preview", t)
                withContext(Dispatchers.Main) {
                    errorMessage = t.localizedMessage ?: "无法解析 PDF".loc
                    isLoading = false
                }
            }
        }
    }

    val activeHolder = holder
    if (isLoading) {
        Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
            CircularProgressIndicator(color = colors.accentIndigo, modifier = Modifier.size(32.dp))
        }
    } else if (errorMessage != null) {
        OfficeDocumentFallback(file = file, colors = colors, customMessage = errorMessage)
    } else if (activeHolder != null) {
        Column(modifier = Modifier.fillMaxSize()) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .background(colors.surfaceVariant)
                    .padding(horizontal = 12.dp, vertical = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Text(
                    text = "共 %d 页 · 按需懒加载".loc(activeHolder.pageCount),
                    color = colors.textSecondary,
                    fontSize = 12.sp
                )
                FilterChip(
                    selected = highResMode,
                    onClick = { highResMode = !highResMode },
                    label = { Text(if (highResMode) "超清渲染中".loc else "标准流畅".loc, fontSize = 11.5.sp) }
                )
            }
            LazyColumn(
                modifier = Modifier
                    .fillMaxWidth()
                    .weight(1f),
                contentPadding = PaddingValues(
                    start = 16.dp, top = 12.dp, end = 16.dp,
                    bottom = 16.dp + WindowInsets.navigationBars.asPaddingValues().calculateBottomPadding()
                ),
                verticalArrangement = Arrangement.spacedBy(16.dp)
            ) {
                items(activeHolder.pageCount) { index ->
                    val bitmap by produceState<Bitmap?>(initialValue = null, index, highResMode, activeHolder) {
                        value = activeHolder.getOrRenderPage(index, highResMode)
                    }
                    Column(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalAlignment = Alignment.CenterHorizontally
                    ) {
                        val pageBitmap = bitmap
                        if (pageBitmap != null && !pageBitmap.isRecycled) {
                            val pageImage = remember(pageBitmap) { pageBitmap.asImageBitmap() }
                            Image(
                                bitmap = pageImage,
                                contentDescription = "Page ${index + 1}",
                                contentScale = ContentScale.FillWidth,
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(8.dp))
                                    .border(0.5.dp, colors.border, RoundedCornerShape(8.dp))
                            )
                        } else {
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .height(360.dp)
                                    .clip(RoundedCornerShape(8.dp))
                                    .background(colors.surfaceVariant)
                                    .border(0.5.dp, colors.border, RoundedCornerShape(8.dp)),
                                contentAlignment = Alignment.Center
                            ) {
                                CircularProgressIndicator(modifier = Modifier.size(24.dp), strokeWidth = 2.dp, color = colors.accentIndigo)
                            }
                        }
                        Text(
                            text = "第 %1\$d / %2\$d 页".loc(index + 1, activeHolder.pageCount),
                            color = colors.textMuted,
                            fontSize = 11.sp,
                            modifier = Modifier.padding(top = 4.dp)
                        )
                    }
                }
            }
        }
    }
}

internal fun buildSafeTextPreviewChunks(
    lines: Sequence<String>,
    maxPreviewBytes: Long = 8L * 1024L * 1024L,
    maxSingleLineChars: Int = 2048,
    maxLinesPerChunk: Int = 40,
    maxCharsPerChunk: Int = 8192,
    truncatedNotice: String = "... [文件过大，已截断后续内容预览] ..."
): List<String> {
    val chunks = ArrayList<String>(64)
    val currentChunk = StringBuilder(1024)
    var linesInChunk = 0
    var totalBytes = 0L
    var truncated = false

    fun flushChunk() {
        if (currentChunk.isNotEmpty() || linesInChunk > 0) {
            chunks.add(currentChunk.toString())
            currentChunk.setLength(0)
            linesInChunk = 0
        }
    }

    fun appendSegment(segment: String) {
        if (linesInChunk > 0 &&
            (linesInChunk >= maxLinesPerChunk || currentChunk.length + segment.length + 1 > maxCharsPerChunk)
        ) {
            flushChunk()
        }
        if (linesInChunk > 0) {
            currentChunk.append('\n')
        }
        currentChunk.append(segment)
        linesInChunk++
    }

    for (line in lines) {
        totalBytes += (line.length.toLong() + 1L) * 2L
        if (totalBytes > maxPreviewBytes) {
            truncated = true
            break
        }
        if (line.length <= maxSingleLineChars) {
            appendSegment(line)
        } else {
            var offset = 0
            while (offset < line.length) {
                val end = minOf(offset + maxSingleLineChars, line.length)
                appendSegment(line.substring(offset, end))
                offset = end
            }
        }
    }
    if (truncated) {
        appendSegment(truncatedNotice)
    }
    flushChunk()
    return if (chunks.isEmpty()) listOf("") else chunks
}

private const val MAX_RENDERED_MARKDOWN_PREVIEW_BYTES = 1_048_576L // 1 MB safety cap

@Composable
private fun MarkdownDocumentViewer(file: File, colors: AppColors, isLatex: Boolean = false) {
    val contentState by produceState<Pair<String?, Boolean>?>(initialValue = null, key1 = file, key2 = isLatex) {
        value = withContext(Dispatchers.IO) {
            try {
                if (file.length() > MAX_RENDERED_MARKDOWN_PREVIEW_BYTES) {
                    Pair(null, true)
                } else {
                    val raw = file.readText(Charsets.UTF_8)
                    val rendered = if (isLatex) {
                        com.antigravity.mobile.data.service.LaTeXDocumentConverter.toMarkdown(raw)
                    } else {
                        raw
                    }
                    Pair(rendered, false)
                }
            } catch (ce: CancellationException) {
                throw ce
            } catch (t: Throwable) {
                DiagnosticLogStore.recordError("DocumentPreviewSheet", "Failed to read markdown preview", t)
                Pair(null, true)
            }
        }
    }

    val state = contentState
    when {
        state == null -> {
            Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                CircularProgressIndicator(color = colors.accentIndigo)
            }
        }
        state.second || state.first == null -> {
            TextDocumentViewer(file = file, colors = colors)
        }
        state.first.isNullOrBlank() -> {
            Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                Text(
                    text = "文档内容为空".loc,
                    color = colors.textSecondary,
                    fontSize = 14.sp
                )
            }
        }
        else -> {
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .verticalScroll(rememberScrollState())
                    .padding(horizontal = 20.dp, vertical = 14.dp)
            ) {
                MarkdownContentView(
                    content = state.first!!,
                    selectable = true
                )
                Spacer(modifier = Modifier.navigationBarsPadding().height(16.dp))
            }
        }
    }
}

private sealed class TextPreviewLoadState {
    data object Loading : TextPreviewLoadState()
    data object BinaryFallback : TextPreviewLoadState()
    data class Loaded(val chunks: List<String>) : TextPreviewLoadState()
}

private fun hasBinaryNullBytePrefix(file: File, sampleBytes: Int = 8192): Boolean {
    return runCatching {
        file.inputStream().use { input ->
            val buf = ByteArray(sampleBytes)
            val n = input.read(buf)
            if (n <= 0) return@use false
            for (i in 0 until n) {
                if (buf[i] == 0.toByte()) return@use true
            }
            false
        }
    }.getOrDefault(false)
}

@Composable
private fun TextDocumentViewer(file: File, colors: AppColors, displayTitle: String = file.name) {
    val truncatedNotice = "... [文件过大，已截断后续内容预览] ...".loc
    val readErrorFormat = "无法读取文件内容: %s".loc
    val previewState by produceState<TextPreviewLoadState>(initialValue = TextPreviewLoadState.Loading, key1 = file) {
        value = withContext(Dispatchers.IO) {
            try {
                if (hasBinaryNullBytePrefix(file)) {
                    TextPreviewLoadState.BinaryFallback
                } else {
                    val chunks = file.bufferedReader(Charsets.UTF_8).useLines { seq ->
                        buildSafeTextPreviewChunks(
                            lines = seq,
                            truncatedNotice = truncatedNotice
                        )
                    }
                    TextPreviewLoadState.Loaded(chunks)
                }
            } catch (ce: CancellationException) {
                throw ce
            } catch (t: Throwable) {
                DiagnosticLogStore.recordError("DocumentPreviewSheet", "Failed to read text preview", t)
                TextPreviewLoadState.Loaded(listOf(String.format(readErrorFormat, t.message.orEmpty())))
            }
        }
    }
    when (val state = previewState) {
        TextPreviewLoadState.Loading -> {
            Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                CircularProgressIndicator(color = colors.accentIndigo)
            }
        }
        TextPreviewLoadState.BinaryFallback -> {
            OfficeDocumentFallback(file = file, colors = colors, displayTitle = displayTitle)
        }
        is TextPreviewLoadState.Loaded -> {
            val currentChunks = state.chunks
            CompositionLocalProvider(androidx.compose.ui.platform.LocalLayoutDirection provides androidx.compose.ui.unit.LayoutDirection.Ltr) {
                val horizScroll = rememberScrollState()
                LazyColumn(
                    modifier = Modifier.fillMaxSize(),
                    contentPadding = PaddingValues(vertical = 12.dp)
                ) {
                    itemsIndexed(currentChunks, key = { index, _ -> index }) { _, chunk ->
                        SelectionContainer {
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .horizontalScroll(horizScroll)
                                    .padding(horizontal = 16.dp)
                            ) {
                                Text(
                                    text = chunk,
                                    color = colors.textPrimary,
                                    fontSize = 12.5.sp,
                                    fontFamily = FontFamily.Monospace,
                                    lineHeight = 18.sp,
                                    softWrap = false
                                )
                            }
                        }
                    }
                    item(key = "bottom_nav_spacer") {
                        Spacer(modifier = Modifier.navigationBarsPadding().height(8.dp))
                    }
                }
            }
        }
    }
}

private data class UnpreviewableFilePresentation(
    val formatLabel: String,
    val accentColor: Color,
    val caption: String
)

private fun resolveUnpreviewablePresentation(ext: String, colors: AppColors): UnpreviewableFilePresentation {
    val lower = ext.lowercase()
    val upper = lower.uppercase()
    return when {
        lower == "dwg" -> UnpreviewableFilePresentation(
            formatLabel = "DWG 图纸".loc,
            accentColor = if (colors.isDark) Color(0xFF38BDF8) else Color(0xFF0284C7),
            caption = "手机端暂不支持直接渲染 CAD 图纸，可直接一键转发或交给专业看图软件打开。".loc
        )
        lower == "dxf" -> UnpreviewableFilePresentation(
            formatLabel = "DXF 图纸".loc,
            accentColor = if (colors.isDark) Color(0xFF2DD4BF) else Color(0xFF0D9488),
            caption = "手机端暂不支持直接渲染 CAD 图纸，可直接一键转发或交给专业看图软件打开。".loc
        )
        lower in ARCHIVE_DELIVERY_EXTS -> UnpreviewableFilePresentation(
            formatLabel = "%s 压缩包".loc(upper),
            accentColor = if (colors.isDark) Color(0xFFFBBF24) else Color(0xFFD97706),
            caption = "手机端暂不支持直接展开此压缩包，可直接一键转发或用其他应用打开。".loc
        )
        lower == "docx" || lower == "doc" || lower == "pages" -> UnpreviewableFilePresentation(
            formatLabel = "Word 文档".loc,
            accentColor = if (colors.isDark) Color(0xFF60A5FA) else Color(0xFF185ABD),
            caption = "手机端暂不支持直接预览此格式，可直接一键转发或用其他应用打开。".loc
        )
        lower == "xlsx" || lower == "xls" || lower == "numbers" -> UnpreviewableFilePresentation(
            formatLabel = "Excel 表格".loc,
            accentColor = if (colors.isDark) Color(0xFF4ADE80) else Color(0xFF16A34A),
            caption = "手机端暂不支持直接预览此格式，可直接一键转发或用其他应用打开。".loc
        )
        lower in INSTALLER_DELIVERY_EXTS -> UnpreviewableFilePresentation(
            formatLabel = "%s 安装包".loc(upper),
            accentColor = when (lower) {
                "apk", "xapk", "apks", "apkm", "aab" -> if (colors.isDark) Color(0xFF4ADE80) else Color(0xFF16A34A)
                "ipa", "vsix", "crx", "xpi" -> if (colors.isDark) Color(0xFF60A5FA) else Color(0xFF2563EB)
                "exe", "msi" -> if (colors.isDark) Color(0xFF38BDF8) else Color(0xFF0369A1)
                "deb", "rpm", "appimage", "jar", "war" -> if (colors.isDark) Color(0xFFFB923C) else Color(0xFFEA580C)
                else -> if (colors.isDark) Color(0xFF94A3B8) else Color(0xFF475569)
            },
            caption = "手机端暂不支持直接预览此格式，可直接一键转发或用其他应用打开。".loc
        )
        lower in DISK_IMAGE_DELIVERY_EXTS -> UnpreviewableFilePresentation(
            formatLabel = "%s 磁盘镜像".loc(upper),
            accentColor = if (colors.isDark) Color(0xFF94A3B8) else Color(0xFF334155),
            caption = "手机端暂不支持直接预览此格式，可直接一键转发或用其他应用打开。".loc
        )
        lower in EBOOK_DELIVERY_EXTS -> UnpreviewableFilePresentation(
            formatLabel = "%s 电子书".loc(upper),
            accentColor = if (colors.isDark) Color(0xFF2DD4BF) else Color(0xFF0F766E),
            caption = "手机端暂不支持直接预览此格式，可直接一键转发或用其他应用打开。".loc
        )
        lower in MODEL_3D_DELIVERY_EXTS -> UnpreviewableFilePresentation(
            formatLabel = "3D 模型".loc,
            accentColor = if (colors.isDark) Color(0xFF38BDF8) else Color(0xFF0284C7),
            caption = "手机端暂不支持直接预览此格式，可直接一键转发或用其他应用打开。".loc
        )
        else -> UnpreviewableFilePresentation(
            formatLabel = if (upper.isNotEmpty()) "%s 文件".loc(upper) else "文件".loc,
            accentColor = if (lower.isNotEmpty()) {
                com.antigravity.mobile.data.service.FileIconResolver.resolve("f.$lower").color
            } else {
                colors.accentIndigo
            },
            caption = "手机端暂不支持直接预览此格式，可直接一键转发或用其他应用打开。".loc
        )
    }
}

private fun formatDeliveryFileSize(bytes: Long): String {
    return when {
        bytes < 1024L -> "$bytes B"
        bytes < 1024L * 1024L -> "${bytes / 1024L} KB"
        bytes < 10L * 1024L * 1024L -> String.format(java.util.Locale.US, "%.2f MB", bytes.toDouble() / (1024.0 * 1024.0))
        else -> String.format(java.util.Locale.US, "%.1f MB", bytes.toDouble() / (1024.0 * 1024.0))
    }
}

@Composable
private fun UnpreviewableFileBadge(
    fileName: String,
    ext: String,
    accentColor: Color,
    colors: AppColors,
    size: Dp = 48.dp
) {
    val iconName = remember(fileName) {
        com.antigravity.mobile.data.service.FileIconResolver.resolveIcon(fileName)
    }
    if (iconName != null && com.antigravity.mobile.data.service.FileIconResolver.isFullBleedSquareIcon(iconName)) {
        FileIconSvgView(
            iconName = iconName,
            modifier = Modifier
                .size(size)
                .clip(RoundedCornerShape(12.dp))
        )
        return
    }
    if (iconName != null) {
        Box(
            modifier = Modifier
                .size(size)
                .clip(RoundedCornerShape(12.dp))
                .background(accentColor.copy(alpha = 0.14f))
                .border(0.6.dp, accentColor.copy(alpha = 0.28f), RoundedCornerShape(12.dp)),
            contentAlignment = Alignment.Center
        ) {
            FileIconSvgView(
                iconName = iconName,
                modifier = Modifier.size(size * 0.62f)
            )
        }
        return
    }
    val lower = ext.lowercase()
    val categoryIcon = when {
        lower in ARCHIVE_DELIVERY_EXTS -> Icons.Default.FolderZip
        lower == "docx" || lower == "doc" || lower == "pages" || lower == "rtf" || lower == "epub" -> Icons.Default.Description
        lower == "xlsx" || lower == "xls" || lower == "numbers" -> Icons.Default.GridOn
        lower in MODEL_3D_DELIVERY_EXTS -> Icons.Default.ViewInAr
        else -> Icons.AutoMirrored.Filled.InsertDriveFile
    }
    val shortExt = lower.take(4).uppercase()
    Box(
        modifier = Modifier
            .size(size)
            .clip(RoundedCornerShape(12.dp))
            .background(accentColor.copy(alpha = 0.14f))
            .border(0.6.dp, accentColor.copy(alpha = 0.28f), RoundedCornerShape(12.dp)),
        contentAlignment = Alignment.Center
    ) {
        Column(
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.Center
        ) {
            Icon(
                imageVector = categoryIcon,
                contentDescription = null,
                tint = accentColor,
                modifier = Modifier.size(if (shortExt.isNotEmpty()) 21.dp else 24.dp)
            )
            if (shortExt.isNotEmpty()) {
                Text(
                    text = shortExt,
                    color = accentColor,
                    fontSize = 8.5.sp,
                    fontWeight = FontWeight.Bold,
                    maxLines = 1,
                    lineHeight = 10.sp
                )
            }
        }
    }
}

/**
 * Compact half-screen file delivery sheet for formats that cannot be rendered inline on mobile
 * (e.g. .dwg, .dxf, non-WeChat .zip/.rar/.7z, .docx/.xlsx, .psd, 3D models).
 * Uses only the top drag handle (pull down or tap scrim to dismiss) with one-tap forwarding first.
 */
@Composable
private fun CompactFileDeliverySheetContent(
    file: File,
    displayTitle: String,
    ext: String,
    colors: AppColors
) {
    val context = LocalContext.current
    val coroutineScope = rememberCoroutineScope()
    val haptic = rememberHaptic()
    val shownName = displayTitle.ifBlank { file.name }
    val sizeStr = remember(file) { formatDeliveryFileSize(file.length()) }
    val presentation = remember(ext, colors.isDark) { resolveUnpreviewablePresentation(ext, colors) }
    val hasWeChat = remember(context) { com.antigravity.mobile.ui.util.ShareImageUtils.isWeChatInstalled(context) }

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .navigationBarsPadding()
            .padding(horizontal = 20.dp)
            .padding(bottom = 18.dp)
    ) {
        SheetGrabHandle(colors.textMuted.copy(alpha = 0.38f))

        Spacer(modifier = Modifier.height(6.dp))

        // Compact file identity card
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(14.dp))
                .background(colors.background.copy(alpha = if (colors.isDark) 0.55f else 0.72f))
                .border(0.5.dp, colors.border, RoundedCornerShape(14.dp))
                .padding(14.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp)
        ) {
            UnpreviewableFileBadge(
                fileName = shownName,
                ext = ext,
                accentColor = presentation.accentColor,
                colors = colors,
                size = 48.dp
            )
            Column(
                modifier = Modifier.weight(1f),
                verticalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                Text(
                    text = "\u2066$shownName\u2069",
                    color = colors.textPrimary,
                    fontSize = 15.sp,
                    fontWeight = FontWeight.SemiBold,
                    lineHeight = 20.sp,
                    maxLines = 3,
                    overflow = TextOverflow.Ellipsis
                )
                Row(
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Text(
                        text = presentation.formatLabel,
                        color = presentation.accentColor,
                        fontSize = 12.sp,
                        fontWeight = FontWeight.Medium,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false)
                    )
                    Text(text = "·", color = colors.textMuted, fontSize = 12.sp)
                    Text(
                        text = "\u2066$sizeStr\u2069",
                        color = colors.textSecondary,
                        fontSize = 12.sp,
                        maxLines = 1,
                        softWrap = false
                    )
                    Text(text = "·", color = colors.textMuted, fontSize = 12.sp)
                    Text(
                        text = "已就绪".loc,
                        color = colors.accentGreen,
                        fontSize = 12.sp,
                        maxLines = 1,
                        softWrap = false
                    )
                }
            }
        }

        Spacer(modifier = Modifier.height(12.dp))

        Text(
            text = presentation.caption,
            color = colors.textMuted,
            fontSize = 12.5.sp,
            lineHeight = 18.sp
        )

        Spacer(modifier = Modifier.height(16.dp))

        // Primary CTA: One-tap Forward / Share
        val primaryCtaLabel = if (hasWeChat) "一键转发到微信".loc else "一键转发 / 分享原文件".loc
        Button(
            onClick = {
                haptic.medium()
                shareDocument(context, file, shownName)
            },
            colors = ButtonDefaults.buttonColors(
                containerColor = colors.accentIndigo,
                contentColor = Color.White
            ),
            shape = RoundedCornerShape(14.dp),
            modifier = Modifier
                .fillMaxWidth()
                .heightIn(min = 50.dp)
        ) {
            Icon(
                imageVector = Icons.Default.Share,
                contentDescription = null,
                modifier = Modifier.size(18.dp)
            )
            Spacer(modifier = Modifier.width(8.dp))
            Text(
                text = primaryCtaLabel,
                fontSize = if (primaryCtaLabel.length > 26) 13.5.sp else 15.sp,
                fontWeight = FontWeight.SemiBold,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
                textAlign = TextAlign.Center
            )
        }

        Spacer(modifier = Modifier.height(10.dp))

        // Balanced secondary actions
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            OutlinedButton(
                onClick = {
                    haptic.medium()
                    openInExternalApp(context, file, shownName)
                },
                shape = RoundedCornerShape(12.dp),
                border = BorderStroke(0.7.dp, colors.border),
                colors = ButtonDefaults.outlinedButtonColors(
                    containerColor = colors.surfaceVariant.copy(alpha = 0.45f),
                    contentColor = colors.textPrimary
                ),
                contentPadding = PaddingValues(horizontal = 10.dp, vertical = 8.dp),
                modifier = Modifier
                    .weight(1f)
                    .heightIn(min = 44.dp)
            ) {
                Icon(
                    imageVector = Icons.AutoMirrored.Filled.OpenInNew,
                    contentDescription = null,
                    modifier = Modifier.size(15.dp)
                )
                Spacer(modifier = Modifier.width(6.dp))
                Text(
                    text = "第三方应用打开".loc,
                    fontSize = 12.5.sp,
                    lineHeight = 15.sp,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    textAlign = TextAlign.Center
                )
            }

            OutlinedButton(
                onClick = {
                    haptic.light()
                    coroutineScope.launch {
                        saveFileToDownloads(context, file, resolveExportFileName(shownName, file))
                    }
                },
                shape = RoundedCornerShape(12.dp),
                border = BorderStroke(0.7.dp, colors.border),
                colors = ButtonDefaults.outlinedButtonColors(
                    containerColor = colors.surfaceVariant.copy(alpha = 0.45f),
                    contentColor = colors.textPrimary
                ),
                contentPadding = PaddingValues(horizontal = 10.dp, vertical = 8.dp),
                modifier = Modifier
                    .weight(1f)
                    .heightIn(min = 44.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.FileDownload,
                    contentDescription = null,
                    modifier = Modifier.size(15.dp)
                )
                Spacer(modifier = Modifier.width(6.dp))
                Text(
                    text = "保存到下载".loc,
                    fontSize = 12.5.sp,
                    lineHeight = 15.sp,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    textAlign = TextAlign.Center
                )
            }
        }
    }
}

@Composable
private fun OfficeDocumentFallback(
    file: File,
    colors: AppColors,
    customMessage: String? = null,
    displayTitle: String = file.name,
    onRetry: (() -> Unit)? = null
) {
    val context = LocalContext.current
    val coroutineScope = rememberCoroutineScope()
    val haptic = rememberHaptic()
    val shownName = displayTitle.ifBlank { file.name }
    val ext = remember(file, shownName) {
        file.extension.lowercase().ifEmpty {
            com.antigravity.mobile.data.service.FileIconResolver.extractSafeExtension(shownName)
        }
    }
    val sizeStr = remember(file) { formatDeliveryFileSize(file.length()) }
    val presentation = remember(ext, colors.isDark) { resolveUnpreviewablePresentation(ext, colors) }
    val hasWeChat = remember(context) { com.antigravity.mobile.ui.util.ShareImageUtils.isWeChatInstalled(context) }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .padding(24.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center
    ) {
        UnpreviewableFileBadge(
            fileName = shownName,
            ext = ext,
            accentColor = presentation.accentColor,
            colors = colors,
            size = 64.dp
        )

        Spacer(modifier = Modifier.height(16.dp))

        Text(
            text = shownName,
            color = colors.textPrimary,
            fontSize = 17.sp,
            fontWeight = FontWeight.Bold,
            textAlign = TextAlign.Center
        )

        Text(
            text = "文件大小: %s".loc(sizeStr),
            color = colors.textMuted,
            fontSize = 13.sp,
            modifier = Modifier.padding(top = 4.dp)
        )

        if (customMessage != null) {
            Text(
                text = customMessage,
                color = Color(0xFFFF9800),
                fontSize = 12.sp,
                textAlign = TextAlign.Center,
                modifier = Modifier.padding(top = 8.dp)
            )
        }

        Spacer(modifier = Modifier.height(28.dp))

        if (onRetry != null) {
            Button(
                onClick = {
                    haptic.light()
                    onRetry()
                },
                colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo),
                shape = RoundedCornerShape(12.dp),
                modifier = Modifier.fillMaxWidth(0.78f).height(46.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.Refresh,
                    contentDescription = null,
                    modifier = Modifier.size(16.dp)
                )
                Spacer(modifier = Modifier.width(8.dp))
                Text(text = "重新加载".loc, fontSize = 14.sp, fontWeight = FontWeight.SemiBold)
            }

            Spacer(modifier = Modifier.height(12.dp))
        }

        Button(
            onClick = {
                haptic.medium()
                shareDocument(context, file, shownName)
            },
            colors = ButtonDefaults.buttonColors(
                containerColor = if (onRetry != null) colors.surfaceVariant else colors.accentIndigo,
                contentColor = if (onRetry != null) colors.textPrimary else Color.White
            ),
            shape = RoundedCornerShape(12.dp),
            modifier = Modifier.fillMaxWidth(0.78f).heightIn(min = 46.dp)
        ) {
            Icon(
                imageVector = Icons.Default.Share,
                contentDescription = null,
                modifier = Modifier.size(16.dp)
            )
            Spacer(modifier = Modifier.width(8.dp))
            Text(
                text = if (hasWeChat) "一键转发到微信".loc else "一键转发 / 分享原文件".loc,
                fontSize = 14.sp,
                fontWeight = FontWeight.SemiBold,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
                textAlign = TextAlign.Center
            )
        }

        Spacer(modifier = Modifier.height(10.dp))

        Row(
            modifier = Modifier.fillMaxWidth(0.78f),
            horizontalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            OutlinedButton(
                onClick = {
                    haptic.medium()
                    openInExternalApp(context, file, shownName)
                },
                shape = RoundedCornerShape(12.dp),
                border = BorderStroke(0.7.dp, colors.border),
                contentPadding = PaddingValues(horizontal = 8.dp, vertical = 8.dp),
                modifier = Modifier.weight(1f).heightIn(min = 44.dp)
            ) {
                Icon(
                    imageVector = Icons.AutoMirrored.Filled.OpenInNew,
                    contentDescription = null,
                    modifier = Modifier.size(15.dp)
                )
                Spacer(modifier = Modifier.width(5.dp))
                Text(
                    text = "第三方应用打开".loc,
                    fontSize = 12.sp,
                    lineHeight = 14.5.sp,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    textAlign = TextAlign.Center
                )
            }

            OutlinedButton(
                onClick = {
                    haptic.light()
                    coroutineScope.launch {
                        saveFileToDownloads(context, file, resolveExportFileName(shownName, file))
                    }
                },
                shape = RoundedCornerShape(12.dp),
                border = BorderStroke(0.7.dp, colors.border),
                contentPadding = PaddingValues(horizontal = 8.dp, vertical = 8.dp),
                modifier = Modifier.weight(1f).heightIn(min = 44.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.FileDownload,
                    contentDescription = null,
                    modifier = Modifier.size(15.dp)
                )
                Spacer(modifier = Modifier.width(5.dp))
                Text(
                    text = "保存到下载".loc,
                    fontSize = 12.sp,
                    lineHeight = 14.5.sp,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    textAlign = TextAlign.Center
                )
            }
        }
    }
}

private fun openInExternalApp(context: Context, file: File, displayTitle: String = file.name) {
    val safeName = resolveExportFileName(displayTitle, file)
    com.antigravity.mobile.MultigravityApplication.appScope.launch(Dispatchers.IO) {
        val openFile = stageCleanShareFile(context, file, safeName)
        withContext(Dispatchers.Main) {
            try {
                val uri = FileProvider.getUriForFile(
                    context,
                    "${context.packageName}.fileprovider",
                    openFile
                )
                val mimeType = com.antigravity.mobile.data.service.FlavorFileOpenPolicy.externalOpenMimeType(
                    openFile.extension,
                    getMimeType(openFile)
                )
                val intent = Intent(Intent.ACTION_VIEW).apply {
                    setDataAndType(uri, mimeType)
                    addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
                    addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                }
                val chooser = Intent.createChooser(intent, "打开文件".loc).apply {
                    if (context !is android.app.Activity) {
                        addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                    }
                }
                context.startActivity(chooser)
            } catch (e: Exception) {
                Toast.makeText(context, "未找到可打开此文件的应用: %s".loc(e.message.orEmpty()), Toast.LENGTH_SHORT).show()
            }
        }
    }
}

private const val MAX_STAGED_EXPORT_FILES = 16

private fun stageCleanShareFile(context: Context, source: File, cleanName: String): File {
    if (source.name == cleanName) return source
    val appCtx = context.applicationContext
    val exportDir = File(appCtx.cacheDir, "exports").apply { mkdirs() }
    val target = com.antigravity.mobile.data.service.CacheManager.resolveContainedChild(exportDir, cleanName)
        ?: return source
    return runCatching {
        if (target.exists()) target.delete()
        try {
            android.system.Os.link(source.absolutePath, target.absolutePath)
        } catch (_: Throwable) {
            // Fall back to copy only for modest files; huge cross-device files share directly without stalling UI.
            if (source.length() <= 32L * 1024L * 1024L) {
                source.copyTo(target, overwrite = true)
            } else {
                return@runCatching source
            }
        }
        val existing = exportDir.listFiles { f -> f.isFile && f != target }
        if (existing != null && existing.size >= MAX_STAGED_EXPORT_FILES) {
            existing.sortedByDescending { it.lastModified() }
                .drop(MAX_STAGED_EXPORT_FILES - 1)
                .forEach { old -> runCatching { old.delete() } }
        }
        if (target.exists() && target.length() == source.length()) target else source
    }.getOrDefault(source)
}

internal fun resolveShareMimeType(file: File): String {
    val rawMime = getMimeType(file)
    if (rawMime == "*/*" || com.antigravity.mobile.data.service.AttachmentRules.isNonRasterImageMime(rawMime, file.name)) {
        return "application/octet-stream"
    }
    return rawMime
}

internal enum class DownloadSaveTarget {
    IMAGES,
    VIDEO,
    DOWNLOADS
}

internal fun resolveDownloadSaveTarget(file: File, mimeType: String): DownloadSaveTarget {
    return when {
        com.antigravity.mobile.data.service.AttachmentRules.isRasterImage(mimeType, file.name) -> DownloadSaveTarget.IMAGES
        mimeType.startsWith("video/") -> DownloadSaveTarget.VIDEO
        else -> DownloadSaveTarget.DOWNLOADS
    }
}

internal fun shareDocument(context: Context, file: File, title: String) {
    val safeName = resolveExportFileName(title, file)
    com.antigravity.mobile.MultigravityApplication.appScope.launch(Dispatchers.IO) {
        val shareFile = stageCleanShareFile(context, file, safeName)
        withContext(Dispatchers.Main) {
            try {
                val uri = FileProvider.getUriForFile(
                    context,
                    "${context.packageName}.fileprovider",
                    shareFile
                )
                val mimeType = resolveShareMimeType(shareFile)
                val shareIntent = Intent(Intent.ACTION_SEND).apply {
                    type = mimeType
                    putExtra(Intent.EXTRA_STREAM, uri)
                    putExtra(Intent.EXTRA_SUBJECT, safeName)
                    clipData = android.content.ClipData.newRawUri(safeName, uri)
                    addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
                }
                com.antigravity.mobile.ui.util.ShareImageUtils.startShare(context, shareIntent, "分享文件".loc)
            } catch (e: Exception) {
                Toast.makeText(context, "分享失败: %s".loc(e.message.orEmpty()), Toast.LENGTH_SHORT).show()
            }
        }
    }
}

private val EXPORT_UNSAFE_CHARS_REGEX = Regex("""[/\\:?*"<>|\u0000-\u001f]""")
private val EXPORT_SAFE_EXT_REGEX = Regex("^[a-z0-9]{1,16}$")

suspend fun saveFileToDownloads(context: Context, file: File, displayName: String) {
    withContext(Dispatchers.IO) {
        val safeDisplayName = resolveExportFileName(displayName, file)
            .takeIf { it.isNotBlank() && it != "." && it != ".." && !it.contains('/') && !it.contains('\\') }
            ?: "export_${System.currentTimeMillis()}"
        var insertedUri: Uri? = null
        try {
            val mimeType = getMimeType(file)
            // MediaStore rejects wildcard "*/*" on some Android Q+ builds and appends ".txt" if an unknown
            // extension is paired with "text/plain"; FlavorFileOpenPolicy also enforces Play/Direct APK rules.
            val mediaStoreMimeType = com.antigravity.mobile.data.service.FlavorFileOpenPolicy.mediaStoreMimeType(
                file.extension,
                mimeType
            )
            val saveTarget = resolveDownloadSaveTarget(file, mimeType)
            val isImage = saveTarget == DownloadSaveTarget.IMAGES
            val isVideo = saveTarget == DownloadSaveTarget.VIDEO
            val resolver = context.contentResolver
            val contentValues = ContentValues().apply {
                put(MediaStore.MediaColumns.DISPLAY_NAME, safeDisplayName)
                put(MediaStore.MediaColumns.MIME_TYPE, mediaStoreMimeType)
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                    val relativePath = when {
                        isImage -> Environment.DIRECTORY_PICTURES + "/Antigravity"
                        isVideo -> Environment.DIRECTORY_MOVIES + "/Antigravity"
                        else -> Environment.DIRECTORY_DOWNLOADS + "/Antigravity"
                    }
                    put(MediaStore.MediaColumns.RELATIVE_PATH, relativePath)
                    put(MediaStore.MediaColumns.IS_PENDING, 1)
                }
            }

            val collectionUri = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                when {
                    isImage -> MediaStore.Images.Media.EXTERNAL_CONTENT_URI
                    isVideo -> MediaStore.Video.Media.EXTERNAL_CONTENT_URI
                    else -> MediaStore.Downloads.EXTERNAL_CONTENT_URI
                }
            } else {
                when {
                    isImage -> MediaStore.Images.Media.EXTERNAL_CONTENT_URI
                    isVideo -> MediaStore.Video.Media.EXTERNAL_CONTENT_URI
                    else -> MediaStore.Files.getContentUri("external")
                }
            }

            val itemUri = resolver.insert(collectionUri, contentValues)
            if (itemUri != null) {
                insertedUri = itemUri
                val outStream = resolver.openOutputStream(itemUri)
                    ?: throw IOException("Unable to open destination stream")
                outStream.use { out ->
                    file.inputStream().use { input ->
                        input.copyTo(out)
                    }
                }
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                    contentValues.clear()
                    contentValues.put(MediaStore.MediaColumns.IS_PENDING, 0)
                    resolver.update(itemUri, contentValues, null, null)
                }
                insertedUri = null
                withContext(Dispatchers.Main) {
                    val destDesc = when {
                        isImage -> "相册".loc
                        isVideo -> "视频相册".loc
                        else -> "下载目录".loc
                    }
                    Toast.makeText(context, "已保存到%s".loc(destDesc), Toast.LENGTH_SHORT).show()
                }
            } else {
                val targetDir = Environment.getExternalStoragePublicDirectory(
                    when {
                        isImage -> Environment.DIRECTORY_PICTURES
                        isVideo -> Environment.DIRECTORY_MOVIES
                        else -> Environment.DIRECTORY_DOWNLOADS
                    }
                ).apply { mkdirs() }
                val destFile = com.antigravity.mobile.data.service.CacheManager.resolveContainedChild(
                    targetDir,
                    safeDisplayName
                ) ?: throw IOException("Unsafe export file name")
                file.copyTo(destFile, overwrite = true)
                withContext(Dispatchers.Main) {
                    val destDesc = when {
                        isImage -> "相册".loc
                        isVideo -> "视频相册".loc
                        else -> "下载目录".loc
                    }
                    Toast.makeText(context, "已保存到%s".loc(destDesc), Toast.LENGTH_SHORT).show()
                }
            }
        } catch (ce: CancellationException) {
            insertedUri?.let { uri -> runCatching { context.contentResolver.delete(uri, null, null) } }
            throw ce
        } catch (e: Exception) {
            insertedUri?.let { uri -> runCatching { context.contentResolver.delete(uri, null, null) } }
            withContext(Dispatchers.Main) {
                Toast.makeText(context, "保存失败: %s".loc(e.localizedMessage ?: e.message.orEmpty()), Toast.LENGTH_SHORT).show()
            }
        }
    }
}

internal fun resolveExportFileName(displayTitle: String, file: File): String {
    val sanitized = displayTitle
        .replace(EXPORT_UNSAFE_CHARS_REGEX, "_")
        .trim(' ', '.')
        .take(120)
    val safeExt = file.extension.lowercase().takeIf { it.matches(EXPORT_SAFE_EXT_REGEX) }
    if (sanitized.isEmpty() || sanitized == "." || sanitized == "..") {
        val fallbackName = file.name.replace(EXPORT_UNSAFE_CHARS_REGEX, "_").trim(' ', '.')
        return fallbackName.ifEmpty { "file" }
    }
    if (safeExt != null && !sanitized.endsWith(".$safeExt", ignoreCase = true)) {
        return "$sanitized.$safeExt"
    }
    return sanitized
}

private fun getMimeType(file: File): String {
    return when (file.extension.lowercase()) {
        "pdf" -> "application/pdf"
        "pptx" -> "application/vnd.openxmlformats-officedocument.presentationml.presentation"
        "ppt" -> "application/vnd.ms-powerpoint"
        "docx" -> "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
        "doc" -> "application/msword"
        "xlsx" -> "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
        "xls" -> "application/vnd.ms-excel"
        "html", "htm" -> "text/html"
        "svg" -> "image/svg+xml"
        "png" -> "image/png"
        "jpg", "jpeg" -> "image/jpeg"
        "webp" -> "image/webp"
        "gif" -> "image/gif"
        "bmp" -> "image/bmp"
        "heic" -> "image/heic"
        "heif" -> "image/heif"
        "avif" -> "image/avif"
        "mp4" -> "video/mp4"
        "mov" -> "video/quicktime"
        "m4v" -> "video/x-m4v"
        "webm" -> "video/webm"
        "3gp" -> "video/3gpp"
        "mkv" -> "video/x-matroska"
        "avi" -> "video/x-msvideo"
        "txt", "log", "csv" -> "text/plain"
        "json" -> "application/json"
        "md" -> "text/markdown"
        "zip" -> "application/zip"
        "rar" -> "application/vnd.rar"
        "7z" -> "application/x-7z-compressed"
        "tar" -> "application/x-tar"
        "gz", "tgz" -> "application/gzip"
        "bz2" -> "application/x-bzip2"
        "xz" -> "application/x-xz"
        "zst" -> "application/zstd"
        "dmg" -> "application/x-apple-diskimage"
        "pkg" -> "application/x-newton-compatible-pkg"
        "exe" -> "application/vnd.microsoft.portable-executable"
        "msi" -> "application/x-msi"
        "deb" -> "application/vnd.debian.binary-package"
        "rpm" -> "application/x-rpm"
        "iso", "img" -> "application/x-iso9660-image"
        "jar", "war" -> "application/java-archive"
        "epub" -> "application/epub+zip"
        "rtf" -> "application/rtf"
        "odt" -> "application/vnd.oasis.opendocument.text"
        "ods" -> "application/vnd.oasis.opendocument.spreadsheet"
        "odp" -> "application/vnd.oasis.opendocument.presentation"
        "dwg", "dxf" -> "application/octet-stream"
        "ttf" -> "font/ttf"
        "otf" -> "font/otf"
        "woff" -> "font/woff"
        "woff2" -> "font/woff2"
        "cer", "crt" -> "application/pkix-cert"
        "pcap", "pcapng" -> "application/vnd.tcpdump.pcap"
        "mp3" -> "audio/mpeg"
        "m4a" -> "audio/mp4"
        "wav" -> "audio/wav"
        "aac" -> "audio/aac"
        "flac" -> "audio/flac"
        "ogg", "oga" -> "audio/ogg"
        "opus" -> "audio/opus"
        "amr" -> "audio/amr"
        "caf" -> "audio/x-caf"
        "wma" -> "audio/x-ms-wma"
        else -> "*/*"
    }
}
