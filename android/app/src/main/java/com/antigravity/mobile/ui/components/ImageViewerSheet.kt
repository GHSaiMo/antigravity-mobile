package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.loc
import android.content.ContentValues
import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.net.Uri
import android.os.Build
import android.os.Environment
import android.provider.MediaStore
import android.widget.Toast
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.gestures.detectTransformGestures
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.ContentCopy
import androidx.compose.material.icons.filled.FileDownload
import androidx.compose.material.icons.filled.Share
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.*
import com.antigravity.mobile.ui.util.rememberHaptic
import com.antigravity.mobile.ui.util.ShareImageUtils
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import coil.compose.AsyncImagePainter
import coil.compose.SubcomposeAsyncImage
import coil.compose.SubcomposeAsyncImageContent
import coil.imageLoader
import coil.request.ImageRequest
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.ui.theme.AntigravityTheme
import coil.request.SuccessResult
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.OutputStream
import androidx.compose.foundation.gestures.Orientation
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.calculateCentroidSize
import androidx.compose.foundation.gestures.calculatePan
import androidx.compose.foundation.gestures.calculateZoom
import androidx.compose.foundation.gestures.draggable
import androidx.compose.foundation.gestures.rememberDraggableState
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.ui.input.pointer.PointerInputScope
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.zIndex
import kotlin.math.abs
import kotlin.math.roundToInt

data class ImageViewerItem(
    val bitmap: Bitmap? = null,
    val url: String? = null,
    val title: String? = null,
    val bytes: ByteArray? = null
)

data class ImageViewerData(
    val items: List<ImageViewerItem> = emptyList(),
    val initialIndex: Int = 0,
    val isEditableDraft: Boolean = false
) {
    constructor(bitmap: Bitmap? = null, url: String? = null, title: String? = null, bytes: ByteArray? = null) : this(
        items = listOf(ImageViewerItem(bitmap = bitmap, url = url, title = title, bytes = bytes)),
        initialIndex = 0,
        isEditableDraft = false
    )

    val bitmap: Bitmap? get() = items.getOrNull(initialIndex)?.bitmap
    val url: String? get() = items.getOrNull(initialIndex)?.url
    val title: String? get() = items.getOrNull(initialIndex)?.title
    val bytes: ByteArray? get() = items.getOrNull(initialIndex)?.bytes
}

@OptIn(ExperimentalFoundationApi::class, ExperimentalMaterial3Api::class)
@Composable
fun ImageViewerSheet(
    data: ImageViewerData,
    onDismiss: () -> Unit,
    onReplaceImage: ((index: Int, edited: Bitmap) -> Unit)? = null
) {
    val context = LocalContext.current
    val coroutineScope = rememberCoroutineScope()
    val haptic = rememberHaptic()
    var showSaveSheet by remember { mutableStateOf(false) }
    var editingTarget by remember { mutableStateOf<Pair<Int, Bitmap>?>(null) }
    var isLoadingForEdit by remember { mutableStateOf(false) }

    DisposableEffect(Unit) {
        com.antigravity.mobile.data.service.DiagnosticLogStore.setCurrentScreen("ImageViewer")
        onDispose { }
    }

    val effectiveItems = remember(data) {
        if (data.items.isNotEmpty()) data.items
        else listOf(ImageViewerItem(bitmap = data.bitmap, url = data.url, title = data.title, bytes = data.bytes))
    }

    val pagerState = rememberPagerState(
        initialPage = data.initialIndex.coerceIn(0, maxOf(0, effectiveItems.size - 1)),
        pageCount = { effectiveItems.size }
    )

    val scaleAnim = remember { Animatable(1f) }
    val offsetXAnim = remember { Animatable(0f) }
    val offsetYAnim = remember { Animatable(0f) }
    val dismissOffsetY = remember { Animatable(0f) }

    // Reset zoom and pan when switching pages
    LaunchedEffect(pagerState.currentPage) {
        scaleAnim.snapTo(1f)
        offsetXAnim.snapTo(0f)
        offsetYAnim.snapTo(0f)
    }

    val isZoomedOut by remember {
        derivedStateOf { scaleAnim.value <= 1.01f }
    }

    val springSpec = remember {
        spring<Float>(dampingRatio = 0.82f, stiffness = Spring.StiffnessMediumLow)
    }

    Dialog(
        onDismissRequest = {
            if (editingTarget != null) {
                editingTarget = null
            } else {
                onDismiss()
            }
        },
        properties = DialogProperties(
            usePlatformDefaultWidth = false,
            decorFitsSystemWindows = false
        )
    ) {
        val isAppDark = AntigravityTheme.colors.isDark
        val isEditorOpen = editingTarget != null
        ConfigureFullScreenDarkDialogWindow(
            opaqueBlackBackground = isEditorOpen,
            lightSystemBars = isEditorOpen && !isAppDark,
            opaqueBackgroundColor = if (isAppDark) android.graphics.Color.BLACK else 0xFFF2F2F7.toInt()
        )
        val viewerView = LocalView.current
        val viewerLocScratch = remember(viewerView) { IntArray(2) }
        var viewerPositionKey by remember { mutableStateOf(0L) }
        val viewerSafePadding = rememberDialogSafeSystemBarsPadding(positionKey = viewerPositionKey)

        Box(
            modifier = Modifier
                .fillMaxSize()
                .onGloballyPositioned { coords ->
                    viewerView.getLocationOnScreen(viewerLocScratch)
                    val size = coords.size
                    val key = ((viewerLocScratch[0].toLong() and 0xFFFFL) shl 48) or
                        ((viewerLocScratch[1].toLong() and 0xFFFFL) shl 32) or
                        ((size.width.toLong() and 0xFFFFL) shl 16) or
                        (size.height.toLong() and 0xFFFFL)
                    if (key != viewerPositionKey) {
                        viewerPositionKey = key
                    }
                }
                .drawBehind {
                    val dragDist = kotlin.math.abs(dismissOffsetY.value)
                    val bgAlpha = (1f - (dragDist / 400f)).coerceIn(0.2f, 1f)
                    drawRect(Color.Black.copy(alpha = bgAlpha))
                }
                .draggable(
                    state = rememberDraggableState { delta ->
                        coroutineScope.launch {
                            dismissOffsetY.snapTo(dismissOffsetY.value + delta)
                        }
                    },
                    orientation = Orientation.Vertical,
                    enabled = (isZoomedOut && editingTarget == null),
                    onDragStopped = { velocity ->
                        if (kotlin.math.abs(dismissOffsetY.value) > 180f || kotlin.math.abs(velocity) > 800f) {
                            onDismiss()
                        } else {
                            coroutineScope.launch {
                                dismissOffsetY.animateTo(0f, springSpec)
                            }
                        }
                    }
                )
        ) {
            // Dismiss drag and bounce-back watcher
            LaunchedEffect(scaleAnim) {
                snapshotFlow { scaleAnim.value < 1.0f && !scaleAnim.isRunning }
                    .distinctUntilChanged()
                    .collect { needsBounceBack ->
                        if (needsBounceBack) {
                            scaleAnim.animateTo(1.0f, springSpec)
                            offsetXAnim.animateTo(0f, springSpec)
                            offsetYAnim.animateTo(0f, springSpec)
                        }
                    }
            }

            // Paged image display container
            HorizontalPager(
                state = pagerState,
                modifier = Modifier
                    .fillMaxSize()
                    .offset { IntOffset(0, dismissOffsetY.value.toInt()) },
                userScrollEnabled = isZoomedOut
            ) { page ->
                val item = effectiveItems.getOrNull(page)
                val isCurrent = (page == pagerState.currentPage)

                Box(
                    modifier = Modifier
                        .fillMaxSize()
                        .pointerInput(page) {
                            detectTapGestures(
                                onTap = {
                                    if (scaleAnim.value <= 1.05f) {
                                        onDismiss()
                                    }
                                },
                                onDoubleTap = {
                                    coroutineScope.launch {
                                        val targetScale = if (scaleAnim.value > 1.05f) 1f else 2.5f
                                        launch { scaleAnim.animateTo(targetScale, springSpec) }
                                        launch { offsetXAnim.animateTo(0f, springSpec) }
                                        launch { offsetYAnim.animateTo(0f, springSpec) }
                                        launch { dismissOffsetY.animateTo(0f, springSpec) }
                                    }
                                },
                                onLongPress = {
                                    haptic.longPress()
                                    showSaveSheet = true
                                }
                            )
                        }
                        .then(
                            if (isCurrent) {
                                Modifier.pointerInput(page) {
                                    detectZoomAndPan(
                                        currentScale = { scaleAnim.value },
                                        onZoom = { zoom ->
                                            coroutineScope.launch {
                                                val newScale = (scaleAnim.value * zoom).coerceIn(0.7f, 6.0f)
                                                scaleAnim.snapTo(newScale)
                                            }
                                        },
                                        onPan = { pan ->
                                            coroutineScope.launch {
                                                if (scaleAnim.value > 1.01f) {
                                                    val maxOffsetX = 600f * (scaleAnim.value - 1f)
                                                    val maxOffsetY = 800f * (scaleAnim.value - 1f)
                                                    val newX = (offsetXAnim.value + pan.x).coerceIn(-maxOffsetX, maxOffsetX)
                                                    val newY = (offsetYAnim.value + pan.y).coerceIn(-maxOffsetY, maxOffsetY)
                                                    offsetXAnim.snapTo(newX)
                                                    offsetYAnim.snapTo(newY)
                                                }
                                            }
                                        }
                                    )
                                }
                            } else Modifier
                        )
                        .graphicsLayer {
                            if (isCurrent) {
                                scaleX = scaleAnim.value
                                scaleY = scaleAnim.value
                                translationX = offsetXAnim.value
                                translationY = offsetYAnim.value
                            }
                        },
                    contentAlignment = Alignment.Center
                ) {
                    val safeDirectBitmap = remember(item?.bitmap, item?.bytes) {
                        if (item?.bitmap != null) {
                            com.antigravity.mobile.ui.util.ImageDecodeSafety.ensureSafeDisplayBitmap(
                                bitmap = item.bitmap,
                                fallbackBytes = item.bytes,
                                maxDimension = com.antigravity.mobile.ui.util.ImageDecodeSafety.DEFAULT_PREVIEW_MAX_DIM
                            )
                        } else null
                    }
                    if (com.antigravity.mobile.ui.util.ImageDecodeSafety.isBitmapSafeToDraw(safeDirectBitmap)) {
                        Image(
                            bitmap = safeDirectBitmap!!.asImageBitmap(),
                            contentDescription = "Full image preview",
                            contentScale = ContentScale.Fit,
                            modifier = Modifier.fillMaxSize()
                        )
                    } else if (!item?.url.isNullOrBlank()) {
                        val imgUrl = item!!.url!!
                        val fullUrl = remember(imgUrl) {
                            ApiClient.withImagePreview(imgUrl, ApiClient.IMAGE_PREVIEW_FULL)
                        }
                        val fullKey = remember(fullUrl) { ApiClient.mediaCacheKey(fullUrl) }
                        val bubbleKey = remember(imgUrl) {
                            ApiClient.mediaCacheKey(ApiClient.withImagePreview(imgUrl, ApiClient.IMAGE_PREVIEW_THUMB))
                        }
                        var needFallbackThumb by remember(item.bytes, fullKey) { mutableStateOf(false) }
                        val fallbackThumb by produceState<Bitmap?>(initialValue = null, item.bytes, needFallbackThumb) {
                            value = if (needFallbackThumb && item.bytes != null) {
                                withContext(Dispatchers.Default) {
                                    com.antigravity.mobile.ui.util.ImageDecodeSafety.safeDecodeBitmapBytes(
                                        bytes = item.bytes,
                                        maxDimension = com.antigravity.mobile.ui.util.ImageDecodeSafety.FALLBACK_THUMB_MAX_DIM
                                    )
                                }
                            } else {
                                null
                            }
                        }
                        val fullRequest = remember(context, fullUrl, fullKey, bubbleKey) {
                            ImageRequest.Builder(context)
                                .data(fullUrl)
                                .size(
                                    com.antigravity.mobile.ui.util.ImageDecodeSafety.DEFAULT_PREVIEW_MAX_DIM,
                                    com.antigravity.mobile.ui.util.ImageDecodeSafety.DEFAULT_PREVIEW_MAX_DIM
                                )
                                .precision(coil.size.Precision.INEXACT)
                                .diskCacheKey(fullKey)
                                .memoryCacheKey(fullKey)
                                .placeholderMemoryCacheKey(bubbleKey)
                                .crossfade(false)
                                .build()
                        }
                        SubcomposeAsyncImage(
                            model = fullRequest,
                            contentDescription = "Full image preview",
                            contentScale = ContentScale.Fit,
                            modifier = Modifier.fillMaxSize()
                        ) {
                            val state = painter.state
                            if (state is AsyncImagePainter.State.Loading) {
                                if (state.painter != null) {
                                    SubcomposeAsyncImageContent()
                                } else {
                                    if (item.bytes != null && !needFallbackThumb) {
                                        SideEffect { needFallbackThumb = true }
                                    }
                                    if (com.antigravity.mobile.ui.util.ImageDecodeSafety.isBitmapSafeToDraw(fallbackThumb)) {
                                        Image(
                                            bitmap = fallbackThumb!!.asImageBitmap(),
                                            contentDescription = "Full image preview",
                                            contentScale = ContentScale.Fit,
                                            modifier = Modifier.fillMaxSize()
                                        )
                                    } else {
                                        Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                                            CircularProgressIndicator(color = Color.White, strokeWidth = 2.dp)
                                        }
                                    }
                                }
                            } else if (state is AsyncImagePainter.State.Error) {
                                if (item.bytes != null && !needFallbackThumb) {
                                    SideEffect { needFallbackThumb = true }
                                }
                                LaunchedEffect(state) {
                                    com.antigravity.mobile.data.service.DiagnosticLogStore.recordError(
                                        "ImageViewer",
                                        "Failed loading full image",
                                        state.result.throwable
                                    )
                                }
                                if (com.antigravity.mobile.ui.util.ImageDecodeSafety.isBitmapSafeToDraw(fallbackThumb)) {
                                    Image(
                                        bitmap = fallbackThumb!!.asImageBitmap(),
                                        contentDescription = "Full image preview",
                                        contentScale = ContentScale.Fit,
                                        modifier = Modifier.fillMaxSize()
                                    )
                                } else {
                                    Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                                        Text("图片加载失败".loc, color = Color.White.copy(alpha = 0.7f), fontSize = 14.sp)
                                    }
                                }
                            } else {
                                SubcomposeAsyncImageContent()
                            }
                        }
                    } else if (item?.bytes != null) {
                        SubcomposeAsyncImage(
                            model = ImageRequest.Builder(context)
                                .data(item.bytes)
                                .size(
                                    com.antigravity.mobile.ui.util.ImageDecodeSafety.DEFAULT_PREVIEW_MAX_DIM,
                                    com.antigravity.mobile.ui.util.ImageDecodeSafety.DEFAULT_PREVIEW_MAX_DIM
                                )
                                .precision(coil.size.Precision.INEXACT)
                                .crossfade(true)
                                .build(),
                            contentDescription = "Full image preview",
                            contentScale = ContentScale.Fit,
                            modifier = Modifier.fillMaxSize()
                        ) {
                            val state = painter.state
                            if (state is AsyncImagePainter.State.Loading) {
                                Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                                    CircularProgressIndicator(color = Color.White, strokeWidth = 2.dp)
                                }
                            } else if (state is AsyncImagePainter.State.Error) {
                                LaunchedEffect(state) {
                                    com.antigravity.mobile.data.service.DiagnosticLogStore.recordError(
                                        "ImageViewer",
                                        "Failed decoding raw image bytes",
                                        state.result.throwable
                                    )
                                }
                                Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                                    Text("图片加载失败".loc, color = Color.White.copy(alpha = 0.7f), fontSize = 14.sp)
                                }
                            } else {
                                SubcomposeAsyncImageContent()
                            }
                        }
                    } else {
                        Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                            Text("图片加载失败".loc, color = Color.White.copy(alpha = 0.7f), fontSize = 14.sp)
                        }
                    }
                }
            }

            // Floating "编辑" pill for composer draft previews (aligned with iOS FullScreenGalleryViewController)
            val showEditPill = data.isEditableDraft &&
                onReplaceImage != null &&
                editingTarget == null &&
                scaleAnim.value <= 1.05f &&
                abs(dismissOffsetY.value) <= 12f
            AnimatedVisibility(
                visible = showEditPill,
                enter = fadeIn(),
                exit = fadeOut(),
                modifier = Modifier
                    .align(Alignment.BottomCenter)
                    .padding(bottom = viewerSafePadding.calculateBottomPadding() + 22.dp)
            ) {
                Row(
                    modifier = Modifier
                        .heightIn(min = 44.dp)
                        .clip(CircleShape)
                        .background(Color(0xCC1C1C1E))
                        .border(0.75.dp, Color.White.copy(alpha = 0.22f), CircleShape)
                        .clickable(enabled = !isLoadingForEdit) {
                            val pageIndex = pagerState.currentPage
                            val currentItem = effectiveItems.getOrNull(pageIndex) ?: return@clickable
                            haptic.light()
                            isLoadingForEdit = true
                            coroutineScope.launch {
                                val resolved = resolveBitmap(context, currentItem)
                                isLoadingForEdit = false
                                if (resolved != null && !resolved.isRecycled) {
                                    editingTarget = pageIndex to resolved
                                } else {
                                    Toast.makeText(context, "图片加载失败".loc, Toast.LENGTH_SHORT).show()
                                }
                            }
                        }
                        .padding(horizontal = 18.dp, vertical = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    if (isLoadingForEdit) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(16.dp),
                            color = Color.White,
                            strokeWidth = 2.dp
                        )
                    } else {
                        Icon(
                            imageVector = QuickEditCropBrushIcon,
                            contentDescription = null,
                            tint = Color.White,
                            modifier = Modifier.size(17.dp)
                        )
                    }
                    Text(
                        text = "编辑".loc,
                        color = Color.White,
                        fontSize = 15.sp,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1
                    )
                }
            }

            // In-place Quick Image Editor overlay (avoids nested modal/dialog flicker)
            editingTarget?.let { (targetIndex, targetBitmap) ->
                Box(
                    modifier = Modifier
                        .fillMaxSize()
                        .zIndex(10f)
                ) {
                    QuickImageEditorContent(
                        bitmap = targetBitmap,
                        confirmTitle = "完成".loc,
                        onCancel = { editingTarget = null },
                        onComplete = { edited ->
                            editingTarget = null
                            onReplaceImage?.invoke(targetIndex, edited)
                            onDismiss()
                        }
                    )
                }
            }

            // Native ModalBottomSheet for Save to Album on long press
            if (showSaveSheet) {
                ModalBottomSheet(
                    onDismissRequest = { showSaveSheet = false },
                    sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
                    sheetMaxWidth = Dp.Unspecified,
                    containerColor = Color(0xFF1E1E1E),
                    dragHandle = {
                        Box(
                            modifier = Modifier
                                .padding(top = 10.dp, bottom = 12.dp)
                                .width(36.dp)
                                .height(4.dp)
                                .clip(CircleShape)
                                .background(Color.White.copy(alpha = 0.35f))
                        )
                    },
                    shape = RoundedCornerShape(topStart = 16.dp, topEnd = 16.dp),
                    contentWindowInsets = { WindowInsets(0, 0, 0, 0) }
                ) {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .navigationBarsPadding()
                            .padding(bottom = 16.dp)
                    ) {
                        val sheetItem = effectiveItems.getOrNull(pagerState.currentPage)
                            ?: ImageViewerItem(data.bitmap, data.url, data.title, bytes = data.bytes)
                        ViewerActionRow(Icons.Default.FileDownload, "保存图片".loc) {
                            showSaveSheet = false
                            coroutineScope.launch { saveImageToGallery(context, sheetItem) }
                        }
                        ViewerActionRow(Icons.Default.Share, "分享图片".loc) {
                            showSaveSheet = false
                            coroutineScope.launch { shareImage(context, sheetItem) }
                        }
                    }
                }
            }
        }
    }
}

private suspend fun PointerInputScope.detectZoomAndPan(
    currentScale: () -> Float,
    onZoom: (zoom: Float) -> Unit,
    onPan: (pan: Offset) -> Unit
) {
    awaitEachGesture {
        var zoom = 1f
        var pan = Offset.Zero
        var pastTouchSlop = false
        val touchSlop = viewConfiguration.touchSlop

        awaitFirstDown(requireUnconsumed = false)
        do {
            val event = awaitPointerEvent()
            val canceled = event.changes.any { it.isConsumed }
            if (!canceled) {
                val pointerCount = event.changes.size
                val isZoomed = currentScale() > 1.01f

                if (pointerCount >= 2 || isZoomed) {
                    val zoomChange = event.calculateZoom()
                    val panChange = event.calculatePan()

                    if (!pastTouchSlop) {
                        zoom *= zoomChange
                        pan += panChange

                        val centroidSize = event.calculateCentroidSize(useCurrent = false)
                        val zoomMotion = abs(1 - zoom) * centroidSize
                        val panMotion = pan.getDistance()

                        if (zoomMotion > touchSlop || panMotion > touchSlop) {
                            pastTouchSlop = true
                        }
                    }

                    if (pastTouchSlop) {
                        if (zoomChange != 1f) {
                            onZoom(zoomChange)
                        }
                        if (panChange != Offset.Zero) {
                            onPan(panChange)
                        }
                        event.changes.forEach { it.consume() }
                    }
                }
            }
        } while (!canceled && event.changes.any { it.pressed })
    }
}

private suspend fun resolveBitmap(context: Context, item: ImageViewerItem): Bitmap? =
    ShareImageUtils.resolveBitmap(context, item)

private suspend fun saveImageToGallery(context: Context, item: ImageViewerItem) {
    ShareImageUtils.saveBitmapToGallery(context, resolveBitmap(context, item))
}

private suspend fun shareImage(context: Context, item: ImageViewerItem) {
    ShareImageUtils.shareBitmap(context, resolveBitmap(context, item), fallbackUrl = item.url)
}

private suspend fun copyImage(context: Context, item: ImageViewerItem) {
    ShareImageUtils.copyBitmapToClipboard(context, resolveBitmap(context, item))
}

@Composable
private fun ViewerActionRow(icon: androidx.compose.ui.graphics.vector.ImageVector, label: String, onClick: () -> Unit) {
    Surface(
        onClick = onClick,
        color = Color.Transparent,
        modifier = Modifier.fillMaxWidth()
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 20.dp, vertical = 14.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(16.dp)
        ) {
            Icon(imageVector = icon, contentDescription = label, tint = Color.White, modifier = Modifier.size(24.dp))
            Text(text = label, color = Color.White, fontSize = 16.sp, fontWeight = FontWeight.Medium)
        }
    }
}
