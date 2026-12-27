package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.loc
import android.Manifest
import android.content.ContentUris
import android.content.Context
import android.content.pm.PackageManager
import android.graphics.Bitmap
import android.media.MediaMetadataRetriever
import android.net.Uri
import android.os.Build
import android.os.SystemClock
import android.provider.MediaStore
import android.util.LruCache
import android.util.Size
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.Image
import androidx.compose.runtime.produceState
import androidx.compose.ui.graphics.asImageBitmap
import com.antigravity.mobile.data.service.AttachmentRules
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.scrollBy
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyGridLayoutInfo
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.grid.rememberLazyGridState
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.AlarmOn
import androidx.compose.material.icons.filled.AttachFile
import androidx.compose.material.icons.filled.CameraAlt
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.DocumentScanner
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.Mic
import androidx.compose.material.icons.filled.PhotoLibrary
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.foundation.layout.widthIn
import androidx.compose.ui.layout.SubcomposeLayout
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.input.pointer.PointerEventPass
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.ContextCompat
import coil.compose.AsyncImage
import coil.request.ImageRequest
import com.antigravity.mobile.BuildConfig
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.rememberHaptic
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlin.math.abs
import kotlin.math.floor
import kotlin.math.hypot

private const val ALBUM_ID_RECENTS = "__recents__"
private const val ALBUM_ID_VIDEOS = "__videos__"
private const val ALBUM_ID_FAVORITES = "__favorites__"

private data class PickerMediaItem(
    val uri: Uri,
    val isVideo: Boolean,
    val durationMs: Long = 0L
)

private data class PhotoAlbumItem(
    val id: String,
    val title: String,
    val count: Int,
    val coverItem: PickerMediaItem?,
    val isRecents: Boolean
)

private data class PhotoLibrarySnapshot(
    val albums: List<PhotoAlbumItem>,
    val itemsByAlbum: Map<String, List<PickerMediaItem>>
)

private class PhotoSlideSelectionSession(
    val anchorIndex: Int,
    val isSelecting: Boolean,
    val baselineSelected: List<PickerMediaItem>,
    var lastTargetIndex: Int? = null,
    var hitLimitNotified: Boolean = false
)

internal object VideoThumbnailCache {
    private val cache = object : LruCache<String, Bitmap>(12 * 1024 * 1024) {
        override fun sizeOf(key: String, value: Bitmap): Int = value.byteCount
    }

    fun get(key: String): Bitmap? = cache.get(key)
    fun put(key: String, bitmap: Bitmap) {
        cache.put(key, bitmap)
    }
    fun trimMemory() {
        cache.evictAll()
    }
}

private fun formatVideoDuration(durationMs: Long): String {
    val totalSeconds = (durationMs / 1000L).coerceAtLeast(0L)
    val hours = totalSeconds / 3600L
    val minutes = (totalSeconds % 3600L) / 60L
    val seconds = totalSeconds % 60L
    return if (hours > 0L) {
        String.format(java.util.Locale.US, "%d:%02d:%02d", hours, minutes, seconds)
    } else {
        String.format(java.util.Locale.US, "%d:%02d", minutes, seconds)
    }
}

private suspend fun loadVideoThumbnail(context: Context, uri: Uri, targetPx: Int): Bitmap? {
    val key = "${uri}_$targetPx"
    VideoThumbnailCache.get(key)?.let { return it }
    return withContext(Dispatchers.IO) {
        VideoThumbnailCache.get(key)?.let { return@withContext it }
        val bmp = try {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                context.contentResolver.loadThumbnail(uri, Size(targetPx, targetPx), null)
            } else {
                null
            }
        } catch (_: Exception) {
            null
        } ?: run {
            val retriever = MediaMetadataRetriever()
            try {
                retriever.setDataSource(context, uri)
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O_MR1) {
                    retriever.getScaledFrameAtTime(
                        0L,
                        MediaMetadataRetriever.OPTION_CLOSEST_SYNC,
                        targetPx,
                        targetPx
                    )
                } else {
                    retriever.getFrameAtTime(0L, MediaMetadataRetriever.OPTION_CLOSEST_SYNC)
                }
            } catch (_: Exception) {
                null
            } finally {
                runCatching { retriever.release() }
            }
        }
        if (bmp != null) {
            VideoThumbnailCache.put(key, bmp)
        }
        bmp
    }
}

// Ask for media access automatically only once per process; after that the grid shows an explicit tile.
private var photoAccessAskedThisProcess = false

private fun photoPermissions(): Array<String> = when {
    Build.VERSION.SDK_INT >= 34 -> arrayOf(
        Manifest.permission.READ_MEDIA_IMAGES,
        Manifest.permission.READ_MEDIA_VIDEO,
        Manifest.permission.READ_MEDIA_VISUAL_USER_SELECTED
    )
    Build.VERSION.SDK_INT >= 33 -> arrayOf(
        Manifest.permission.READ_MEDIA_IMAGES,
        Manifest.permission.READ_MEDIA_VIDEO
    )
    else -> arrayOf(Manifest.permission.READ_EXTERNAL_STORAGE)
}

/** True when the app may read at least some photos or videos (full access, or Android 14 partial access). */
private fun hasPhotoAccess(context: Context): Boolean {
    fun granted(p: String) = ContextCompat.checkSelfPermission(context, p) == PackageManager.PERMISSION_GRANTED
    return when {
        Build.VERSION.SDK_INT >= 34 ->
            granted(Manifest.permission.READ_MEDIA_IMAGES) ||
                granted(Manifest.permission.READ_MEDIA_VIDEO) ||
                granted(Manifest.permission.READ_MEDIA_VISUAL_USER_SELECTED)
        Build.VERSION.SDK_INT >= 33 ->
            granted(Manifest.permission.READ_MEDIA_IMAGES) || granted(Manifest.permission.READ_MEDIA_VIDEO)
        else -> granted(Manifest.permission.READ_EXTERNAL_STORAGE)
    }
}

/** True on Android 13+ when the user granted only partial visual media access (e.g. selected items or images-only). */
private fun hasPartialPhotoAccessOnly(context: Context): Boolean {
    fun granted(p: String) = ContextCompat.checkSelfPermission(context, p) == PackageManager.PERMISSION_GRANTED
    return when {
        Build.VERSION.SDK_INT >= 34 -> {
            val fullImages = granted(Manifest.permission.READ_MEDIA_IMAGES)
            val fullVideo = granted(Manifest.permission.READ_MEDIA_VIDEO)
            val partial = granted(Manifest.permission.READ_MEDIA_VISUAL_USER_SELECTED)
            !(fullImages && fullVideo) && (fullImages || fullVideo || partial)
        }
        Build.VERSION.SDK_INT >= 33 -> {
            val fullImages = granted(Manifest.permission.READ_MEDIA_IMAGES)
            val fullVideo = granted(Manifest.permission.READ_MEDIA_VIDEO)
            fullImages != fullVideo
        }
        else -> false
    }
}

private fun localizeBucketName(raw: String?): String {
    val trimmed = raw?.trim().orEmpty()
    if (trimmed.isEmpty()) return "其他相册".loc
    return when {
        trimmed.equals("Camera", ignoreCase = true) -> "相机".loc
        trimmed.equals("Screenshots", ignoreCase = true) -> "截屏".loc
        else -> trimmed
    }
}

private data class PhotoMediaEntry(
    val id: Long,
    val sortTimestamp: Long,
    val item: PickerMediaItem,
    val bucketId: String?,
    val bucketDisplayName: String?,
    val isFavorite: Boolean
)

/**
 * Loads image and video URIs and groups them into Recents, Videos, Favorites (Android 11+),
 * and MediaStore albums ordered by most recent descending.
 */
private suspend fun loadPhotoLibrary(context: Context): PhotoLibrarySnapshot = withContext(Dispatchers.IO) {
    val entries = mutableListOf<PhotoMediaEntry>()
    val supportsFavorite = Build.VERSION.SDK_INT >= Build.VERSION_CODES.R

    fun granted(p: String) = ContextCompat.checkSelfPermission(context, p) == PackageManager.PERMISSION_GRANTED
    val canQueryImages = when {
        Build.VERSION.SDK_INT >= 34 ->
            granted(Manifest.permission.READ_MEDIA_IMAGES) || granted(Manifest.permission.READ_MEDIA_VISUAL_USER_SELECTED)
        Build.VERSION.SDK_INT >= 33 -> granted(Manifest.permission.READ_MEDIA_IMAGES)
        else -> granted(Manifest.permission.READ_EXTERNAL_STORAGE)
    }
    val canQueryVideos = when {
        Build.VERSION.SDK_INT >= 34 ->
            granted(Manifest.permission.READ_MEDIA_VIDEO) || granted(Manifest.permission.READ_MEDIA_VISUAL_USER_SELECTED)
        Build.VERSION.SDK_INT >= 33 -> granted(Manifest.permission.READ_MEDIA_VIDEO)
        else -> granted(Manifest.permission.READ_EXTERNAL_STORAGE)
    }

    if (canQueryImages) {
        try {
            val projection = if (supportsFavorite) {
                arrayOf(
                    MediaStore.Images.Media._ID,
                    MediaStore.Images.Media.DATE_ADDED,
                    MediaStore.Images.Media.DATE_MODIFIED,
                    MediaStore.Images.Media.BUCKET_ID,
                    MediaStore.Images.Media.BUCKET_DISPLAY_NAME,
                    MediaStore.Images.Media.IS_FAVORITE
                )
            } else {
                arrayOf(
                    MediaStore.Images.Media._ID,
                    MediaStore.Images.Media.DATE_ADDED,
                    MediaStore.Images.Media.DATE_MODIFIED,
                    MediaStore.Images.Media.BUCKET_ID,
                    MediaStore.Images.Media.BUCKET_DISPLAY_NAME
                )
            }
            val sortOrder = "${MediaStore.Images.Media.DATE_ADDED} DESC, ${MediaStore.Images.Media._ID} DESC"

            context.contentResolver.query(
                MediaStore.Images.Media.EXTERNAL_CONTENT_URI,
                projection,
                null,
                null,
                sortOrder
            )?.use { c ->
                val idCol = c.getColumnIndexOrThrow(MediaStore.Images.Media._ID)
                val dateAddedCol = c.getColumnIndex(MediaStore.Images.Media.DATE_ADDED)
                val dateModifiedCol = c.getColumnIndex(MediaStore.Images.Media.DATE_MODIFIED)
                val bucketIdCol = c.getColumnIndex(MediaStore.Images.Media.BUCKET_ID)
                val bucketNameCol = c.getColumnIndex(MediaStore.Images.Media.BUCKET_DISPLAY_NAME)
                val favoriteCol = if (supportsFavorite) c.getColumnIndex(MediaStore.Images.Media.IS_FAVORITE) else -1

                while (c.moveToNext()) {
                    val id = c.getLong(idCol)
                    val dateAdded = if (dateAddedCol >= 0) c.getLong(dateAddedCol) else 0L
                    val dateModified = if (dateModifiedCol >= 0) c.getLong(dateModifiedCol) else 0L
                    val sortTimestamp = if (dateAdded > 0L) dateAdded else dateModified
                    val uri = ContentUris.withAppendedId(MediaStore.Images.Media.EXTERNAL_CONTENT_URI, id)
                    val bucketId = if (bucketIdCol >= 0) c.getString(bucketIdCol)?.takeIf { it.isNotBlank() } else null
                    val bucketDisplayName = if (bucketNameCol >= 0) c.getString(bucketNameCol) else null
                    val isFavorite = favoriteCol >= 0 && c.getInt(favoriteCol) == 1

                    entries.add(
                        PhotoMediaEntry(
                            id = id,
                            sortTimestamp = sortTimestamp,
                            item = PickerMediaItem(uri = uri, isVideo = false, durationMs = 0L),
                            bucketId = bucketId,
                            bucketDisplayName = bucketDisplayName,
                            isFavorite = isFavorite
                        )
                    )
                }
            }
        } catch (_: Exception) {
            // Permission revoked mid-flight or provider error.
        }
    }

    if (canQueryVideos) {
        try {
            val projection = if (supportsFavorite) {
                arrayOf(
                    MediaStore.Video.Media._ID,
                    MediaStore.Video.Media.DATE_ADDED,
                    MediaStore.Video.Media.DATE_MODIFIED,
                    MediaStore.Video.Media.BUCKET_ID,
                    MediaStore.Video.Media.BUCKET_DISPLAY_NAME,
                    MediaStore.Video.Media.DURATION,
                    MediaStore.Video.Media.IS_FAVORITE
                )
            } else {
                arrayOf(
                    MediaStore.Video.Media._ID,
                    MediaStore.Video.Media.DATE_ADDED,
                    MediaStore.Video.Media.DATE_MODIFIED,
                    MediaStore.Video.Media.BUCKET_ID,
                    MediaStore.Video.Media.BUCKET_DISPLAY_NAME,
                    MediaStore.Video.Media.DURATION
                )
            }
            val sortOrder = "${MediaStore.Video.Media.DATE_ADDED} DESC, ${MediaStore.Video.Media._ID} DESC"

            context.contentResolver.query(
                MediaStore.Video.Media.EXTERNAL_CONTENT_URI,
                projection,
                null,
                null,
                sortOrder
            )?.use { c ->
                val idCol = c.getColumnIndexOrThrow(MediaStore.Video.Media._ID)
                val dateAddedCol = c.getColumnIndex(MediaStore.Video.Media.DATE_ADDED)
                val dateModifiedCol = c.getColumnIndex(MediaStore.Video.Media.DATE_MODIFIED)
                val bucketIdCol = c.getColumnIndex(MediaStore.Video.Media.BUCKET_ID)
                val bucketNameCol = c.getColumnIndex(MediaStore.Video.Media.BUCKET_DISPLAY_NAME)
                val durationCol = c.getColumnIndex(MediaStore.Video.Media.DURATION)
                val favoriteCol = if (supportsFavorite) c.getColumnIndex(MediaStore.Video.Media.IS_FAVORITE) else -1

                while (c.moveToNext()) {
                    val id = c.getLong(idCol)
                    val dateAdded = if (dateAddedCol >= 0) c.getLong(dateAddedCol) else 0L
                    val dateModified = if (dateModifiedCol >= 0) c.getLong(dateModifiedCol) else 0L
                    val sortTimestamp = if (dateAdded > 0L) dateAdded else dateModified
                    val uri = ContentUris.withAppendedId(MediaStore.Video.Media.EXTERNAL_CONTENT_URI, id)
                    val bucketId = if (bucketIdCol >= 0) c.getString(bucketIdCol)?.takeIf { it.isNotBlank() } else null
                    val bucketDisplayName = if (bucketNameCol >= 0) c.getString(bucketNameCol) else null
                    val durationMs = if (durationCol >= 0) c.getLong(durationCol).coerceAtLeast(0L) else 0L
                    val isFavorite = favoriteCol >= 0 && c.getInt(favoriteCol) == 1

                    entries.add(
                        PhotoMediaEntry(
                            id = id,
                            sortTimestamp = sortTimestamp,
                            item = PickerMediaItem(uri = uri, isVideo = true, durationMs = durationMs),
                            bucketId = bucketId,
                            bucketDisplayName = bucketDisplayName,
                            isFavorite = isFavorite
                        )
                    )
                }
            }
        } catch (_: Exception) {
            // Permission revoked mid-flight or provider error.
        }
    }

    // Guarantee newest-first merged ordering across Images and Videos.
    if (entries.size > 1) {
        entries.sortWith(
            compareByDescending<PhotoMediaEntry> { it.sortTimestamp }
                .thenByDescending { it.id }
        )
    }

    val allItems = ArrayList<PickerMediaItem>(entries.size)
    val videoItems = mutableListOf<PickerMediaItem>()
    val favoriteItems = mutableListOf<PickerMediaItem>()
    val bucketNames = LinkedHashMap<String, String>()
    val bucketItems = LinkedHashMap<String, MutableList<PickerMediaItem>>()

    for (entry in entries) {
        allItems.add(entry.item)
        if (entry.item.isVideo) {
            videoItems.add(entry.item)
        }
        if (entry.isFavorite) {
            favoriteItems.add(entry.item)
        }
        val bucketId = entry.bucketId ?: continue
        val list = bucketItems.getOrPut(bucketId) {
            bucketNames[bucketId] = localizeBucketName(entry.bucketDisplayName)
            mutableListOf()
        }
        list.add(entry.item)
    }

    val albums = mutableListOf<PhotoAlbumItem>()
    val itemsByAlbum = HashMap<String, List<PickerMediaItem>>()

    albums.add(
        PhotoAlbumItem(
            id = ALBUM_ID_RECENTS,
            title = "最近项目".loc,
            count = allItems.size,
            coverItem = allItems.firstOrNull(),
            isRecents = true
        )
    )
    itemsByAlbum[ALBUM_ID_RECENTS] = allItems

    if (videoItems.isNotEmpty()) {
        albums.add(
            PhotoAlbumItem(
                id = ALBUM_ID_VIDEOS,
                title = "视频".loc,
                count = videoItems.size,
                coverItem = videoItems.firstOrNull(),
                isRecents = false
            )
        )
        itemsByAlbum[ALBUM_ID_VIDEOS] = videoItems
    }

    if (favoriteItems.isNotEmpty()) {
        albums.add(
            PhotoAlbumItem(
                id = ALBUM_ID_FAVORITES,
                title = "个人收藏".loc,
                count = favoriteItems.size,
                coverItem = favoriteItems.firstOrNull(),
                isRecents = false
            )
        )
        itemsByAlbum[ALBUM_ID_FAVORITES] = favoriteItems
    }

    for ((bucketId, list) in bucketItems) {
        if (list.isEmpty()) continue
        val albumKey = "bucket:$bucketId"
        albums.add(
            PhotoAlbumItem(
                id = albumKey,
                title = bucketNames[bucketId] ?: "其他相册".loc,
                count = list.size,
                coverItem = list.firstOrNull(),
                isRecents = false
            )
        )
        itemsByAlbum[albumKey] = list
    }

    PhotoLibrarySnapshot(albums = albums, itemsByAlbum = itemsByAlbum)
}

/**
 * Full-height pull-up sheet behind the chat "+" button: quick action tiles in Recents,
 * WeChat-style album switcher in the title bar, and lazy photo + video grid with
 * dual-track slot limits and cross-album multi-selection.
 */
@OptIn(androidx.compose.material3.ExperimentalMaterial3Api::class)
@Composable
fun AttachmentPickerSheet(
    remainingImageSlots: Int,
    remainingFileSlots: Int = AttachmentRules.MAX_FILES_PER_MESSAGE,
    onDismiss: () -> Unit,
    onPhotosPicked: (List<Uri>) -> Unit,
    onEditedImagePicked: ((Bitmap) -> Unit)? = null,
    isDocumentScannerSupported: Boolean = false,
    onScanDocument: () -> Unit = {},
    onRecordAudio: () -> Unit = {},
    onOpenCamera: () -> Unit,
    onPickFiles: () -> Unit,
    canSchedulePrompt: Boolean = false,
    scheduledPromptCount: Int = 0,
    onOpenSchedulePrompt: (() -> Unit)? = null
) {
    if (!BuildConfig.ENABLE_INLINE_PHOTO_LIBRARY) {
        PlayAttachmentPickerSheet(
            remainingImageSlots = remainingImageSlots,
            remainingFileSlots = remainingFileSlots,
            onDismiss = onDismiss,
            onPhotosPicked = onPhotosPicked,
            isDocumentScannerSupported = isDocumentScannerSupported,
            onScanDocument = onScanDocument,
            onRecordAudio = onRecordAudio,
            onOpenCamera = onOpenCamera,
            onPickFiles = onPickFiles,
            canSchedulePrompt = canSchedulePrompt,
            scheduledPromptCount = scheduledPromptCount,
            onOpenSchedulePrompt = onOpenSchedulePrompt
        )
        return
    }

    val colors = AntigravityTheme.colors
    val context = LocalContext.current
    val haptic = rememberHaptic()
    val coroutineScope = rememberCoroutineScope()
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val gridState = rememberLazyGridState()

    var hasAccess by remember { mutableStateOf(hasPhotoAccess(context)) }
    var isPartialOnly by remember { mutableStateOf(hasPartialPhotoAccessOnly(context)) }
    var libraryReloadTick by remember { mutableStateOf(0) }
    var library by remember { mutableStateOf(PhotoLibrarySnapshot(emptyList(), emptyMap())) }
    var selectedAlbumId by remember { mutableStateOf(ALBUM_ID_RECENTS) }
    var showAlbumDrawer by remember { mutableStateOf(false) }
    val selected = remember { mutableStateListOf<PickerMediaItem>() }
    var editingBitmap by remember { mutableStateOf<Bitmap?>(null) }
    var isLoadingImageForEdit by remember { mutableStateOf(false) }
    var hasConfirmedSelection by remember { mutableStateOf(false) }

    val permissionLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestMultiplePermissions()
    ) {
        hasAccess = hasPhotoAccess(context)
        isPartialOnly = hasPartialPhotoAccessOnly(context)
        libraryReloadTick++
    }

    LaunchedEffect(Unit) {
        if (!hasAccess && !photoAccessAskedThisProcess) {
            photoAccessAskedThisProcess = true
            permissionLauncher.launch(photoPermissions())
        }
    }
    LaunchedEffect(hasAccess, libraryReloadTick) {
        if (hasAccess) {
            val loaded = loadPhotoLibrary(context)
            library = loaded
            if (loaded.albums.none { it.id == selectedAlbumId }) {
                selectedAlbumId = loaded.albums.firstOrNull()?.id ?: ALBUM_ID_RECENTS
            }
        } else {
            library = PhotoLibrarySnapshot(emptyList(), emptyMap())
            selectedAlbumId = ALBUM_ID_RECENTS
            showAlbumDrawer = false
        }
    }

    val currentAlbum = library.albums.firstOrNull { it.id == selectedAlbumId } ?: library.albums.firstOrNull()
    val isShowingRecents = currentAlbum?.isRecents ?: true
    val currentAlbumTitle = currentAlbum?.title ?: "最近项目".loc
    val currentPhotos = library.itemsByAlbum[currentAlbum?.id ?: ALBUM_ID_RECENTS].orEmpty()
    val canSwitchAlbum = hasAccess && library.albums.size > 1
    val showScheduleTile = canSchedulePrompt && onOpenSchedulePrompt != null
    val leadingItemCount = remember(isShowingRecents, isDocumentScannerSupported, showScheduleTile, hasAccess) {
        var count = 0
        if (isShowingRecents) {
            count += 3 // files, record, camera
            if (isDocumentScannerSupported) count += 1
            if (showScheduleTile) count += 1
        }
        if (!hasAccess) count += 1
        count
    }

    val density = LocalDensity.current
    val horizontalPaddingPx = with(density) { 12.dp.toPx() }
    val spacingPx = with(density) { 6.dp.toPx() }
    val autoScrollEdgeZonePx = with(density) { 68.dp.toPx() }
    val autoScrollMinSpeedPxPerSec = with(density) { 140.dp.toPx() }
    val autoScrollExtraSpeedPxPerSec = with(density) { 420.dp.toPx() }

    val latestPhotos by rememberUpdatedState(currentPhotos)
    val latestLeadingItemCount by rememberUpdatedState(leadingItemCount)
    val latestRemainingImageSlots by rememberUpdatedState(remainingImageSlots)
    val latestRemainingFileSlots by rememberUpdatedState(remainingFileSlots)
    val latestShowAlbumDrawer by rememberUpdatedState(showAlbumDrawer)
    val latestHasAccess by rememberUpdatedState(hasAccess)

    fun canAcceptMore(item: PickerMediaItem, list: List<PickerMediaItem>): Boolean {
        return if (item.isVideo) {
            list.count { it.isVideo } < latestRemainingFileSlots
        } else {
            list.count { !it.isVideo } < latestRemainingImageSlots
        }
    }

    var slideSession by remember { mutableStateOf<PhotoSlideSelectionSession?>(null) }
    var activeSlidePointer by remember { mutableStateOf<Offset?>(null) }
    var lastSlideEndUptimeMs by remember { mutableStateOf(0L) }

    fun computeXOrigin(layoutInfo: LazyGridLayoutInfo): Float {
        val col0 = layoutInfo.visibleItemsInfo.firstOrNull { it.column == 0 } ?: return horizontalPaddingPx
        return if (col0.offset.x == 0) horizontalPaddingPx else 0f
    }

    fun strictPhotoIndexAt(position: Offset): Int? {
        val photos = latestPhotos
        if (photos.isEmpty()) return null
        val layoutInfo = gridState.layoutInfo
        val visible = layoutInfo.visibleItemsInfo
        if (visible.isEmpty()) return null
        val xOrigin = computeXOrigin(layoutInfo)
        val yOrigin = layoutInfo.beforeContentPadding.toFloat()
        val halfGap = spacingPx * 0.5f
        val hit = visible.firstOrNull { item ->
            val left = item.offset.x + xOrigin - halfGap
            val right = item.offset.x + xOrigin + item.size.width + halfGap
            val top = item.offset.y + yOrigin - halfGap
            val bottom = item.offset.y + yOrigin + item.size.height + halfGap
            position.x in left..right && position.y in top..bottom
        } ?: return null
        val photoIdx = hit.index - latestLeadingItemCount
        return photoIdx.takeIf { it in photos.indices }
    }

    fun clampedPhotoIndexAt(position: Offset): Int? {
        val photos = latestPhotos
        if (photos.isEmpty()) return null
        val layoutInfo = gridState.layoutInfo
        val visible = layoutInfo.visibleItemsInfo
        if (visible.isEmpty()) return null
        val xOrigin = computeXOrigin(layoutInfo)
        val yOrigin = layoutInfo.beforeContentPadding.toFloat()
        val halfGap = spacingPx * 0.5f

        val direct = visible.firstOrNull { item ->
            val left = item.offset.x + xOrigin - halfGap
            val right = item.offset.x + xOrigin + item.size.width + halfGap
            val top = item.offset.y + yOrigin - halfGap
            val bottom = item.offset.y + yOrigin + item.size.height + halfGap
            position.x in left..right && position.y in top..bottom
        }
        if (direct != null) {
            return (direct.index - latestLeadingItemCount).coerceIn(0, photos.lastIndex)
        }

        val ref = visible.firstOrNull { it.size.width > 0 && it.size.height > 0 } ?: return null
        val colPitch = ref.size.width + spacingPx
        val rowPitch = ref.size.height + spacingPx
        val refRow = ref.index / 4
        val gridTopY = (ref.offset.y + yOrigin) - refRow * rowPitch

        val col = floor((position.x - xOrigin) / colPitch).toInt().coerceIn(0, 3)
        val row = floor((position.y - gridTopY) / rowPitch).toInt().coerceAtLeast(0)
        val slot = row * 4 + col
        return (slot - latestLeadingItemCount).coerceIn(0, photos.lastIndex)
    }

    fun updateSlideSelection(targetIndex: Int) {
        val session = slideSession ?: return
        val photos = latestPhotos
        if (photos.isEmpty()) return
        val clampedTarget = targetIndex.coerceIn(0, photos.lastIndex)
        if (session.lastTargetIndex == clampedTarget) return
        session.lastTargetIndex = clampedTarget

        val orderedIndices = if (clampedTarget >= session.anchorIndex) {
            session.anchorIndex..clampedTarget
        } else {
            session.anchorIndex downTo clampedTarget
        }

        val nextSelected: List<PickerMediaItem>
        var didHitLimit = false

        if (session.isSelecting) {
            val result = ArrayList<PickerMediaItem>(session.baselineSelected.size + abs(clampedTarget - session.anchorIndex) + 1)
            result.addAll(session.baselineSelected)
            val existing = HashSet<Uri>(result.map { it.uri })
            for (idx in orderedIndices) {
                val item = photos.getOrNull(idx) ?: continue
                if (existing.contains(item.uri)) continue
                if (canAcceptMore(item, result)) {
                    result.add(item)
                    existing.add(item.uri)
                } else {
                    didHitLimit = true
                }
            }
            nextSelected = result
        } else {
            val removeSet = HashSet<Uri>()
            for (idx in orderedIndices) {
                photos.getOrNull(idx)?.let { removeSet.add(it.uri) }
            }
            nextSelected = session.baselineSelected.filter { !removeSet.contains(it.uri) }
        }

        val changed = nextSelected.size != selected.size ||
            nextSelected.indices.any { nextSelected[it].uri != selected[it].uri }
        if (changed) {
            selected.clear()
            selected.addAll(nextSelected)
            haptic.light()
        }

        if (didHitLimit) {
            if (!session.hitLimitNotified) {
                session.hitLimitNotified = true
                haptic.heavy()
            }
        } else {
            session.hitLimitNotified = false
        }
    }

    fun beginSlideSelection(anchorIndex: Int) {
        val anchorItem = latestPhotos.getOrNull(anchorIndex) ?: return
        val isSelecting = selected.none { it.uri == anchorItem.uri }
        slideSession = PhotoSlideSelectionSession(
            anchorIndex = anchorIndex,
            isSelecting = isSelecting,
            baselineSelected = selected.toList()
        )
        updateSlideSelection(anchorIndex)
    }

    fun endSlideSelection() {
        if (slideSession != null) {
            slideSession = null
            activeSlidePointer = null
            lastSlideEndUptimeMs = SystemClock.uptimeMillis()
        }
    }

    LaunchedEffect(slideSession != null) {
        if (slideSession == null) return@LaunchedEffect
        var lastFrameNanos = 0L
        while (isActive && slideSession != null) {
            val frameNanos = withFrameNanos { it }
            if (lastFrameNanos == 0L) {
                lastFrameNanos = frameNanos
                continue
            }
            val dtSec = ((frameNanos - lastFrameNanos) / 1_000_000_000f).coerceIn(0f, 1f / 20f)
            lastFrameNanos = frameNanos

            val pointer = activeSlidePointer ?: continue
            val viewportHeight = gridState.layoutInfo.viewportSize.height.toFloat()
            if (viewportHeight <= 0f) continue

            val speedPxPerSec = when {
                pointer.y < autoScrollEdgeZonePx -> {
                    val t = ((autoScrollEdgeZonePx - pointer.y) / autoScrollEdgeZonePx).coerceIn(0f, 1f)
                    -(autoScrollMinSpeedPxPerSec + autoScrollExtraSpeedPxPerSec * t * t)
                }
                pointer.y > viewportHeight - autoScrollEdgeZonePx -> {
                    val t = ((pointer.y - (viewportHeight - autoScrollEdgeZonePx)) / autoScrollEdgeZonePx).coerceIn(0f, 1f)
                    autoScrollMinSpeedPxPerSec + autoScrollExtraSpeedPxPerSec * t * t
                }
                else -> 0f
            }

            if (speedPxPerSec != 0f) {
                val scrolled = gridState.scrollBy(speedPxPerSec * dtSec)
                if (abs(scrolled) > 0.01f) {
                    clampedPhotoIndexAt(pointer)?.let { updateSlideSelection(it) }
                }
            }
        }
    }

    val chevronRotation by animateFloatAsState(
        targetValue = if (showAlbumDrawer) 180f else 0f,
        animationSpec = spring(dampingRatio = Spring.DampingRatioNoBouncy, stiffness = Spring.StiffnessMedium),
        label = "albumChevronRotation"
    )

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = sheetState,
        sheetMaxWidth = Dp.Unspecified,
        containerColor = Color.Transparent,
        shape = RectangleShape,
        tonalElevation = 0.dp,
        dragHandle = null,
        contentWindowInsets = { WindowInsets(0, 0, 0, 0) },
        modifier = Modifier
            .fillMaxWidth()
            .fillMaxHeight()
    ) {
        TallSheetBody(containerColor = colors.surface, onDismiss = onDismiss) {
            BackHandler {
                if (showAlbumDrawer) {
                    showAlbumDrawer = false
                } else {
                    onDismiss()
                }
            }

            // Grab handle + centered title (WeChat-style album dropdown trigger)
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = 10.dp, bottom = 14.dp),
                contentAlignment = Alignment.Center
            ) {
                Box(
                    modifier = Modifier
                        .size(width = 38.dp, height = 5.dp)
                        .clip(CircleShape)
                        .background(colors.textMuted.copy(alpha = 0.35f))
                )
            }

            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(bottom = 10.dp),
                contentAlignment = Alignment.Center
            ) {
                if (canSwitchAlbum) {
                    Row(
                        modifier = Modifier
                            .clip(CircleShape)
                            .clickable(
                                interactionSource = remember { MutableInteractionSource() },
                                indication = null
                            ) {
                                haptic.light()
                                showAlbumDrawer = !showAlbumDrawer
                            }
                            .padding(horizontal = 12.dp, vertical = 4.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                    ) {
                        Text(
                            text = currentAlbumTitle,
                            fontSize = 18.sp,
                            fontWeight = FontWeight.Bold,
                            color = colors.textPrimary,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                        Icon(
                            imageVector = Icons.Default.KeyboardArrowDown,
                            contentDescription = "切换相册".loc,
                            tint = colors.textSecondary,
                            modifier = Modifier
                                .size(20.dp)
                                .graphicsLayer { rotationZ = chevronRotation }
                        )
                    }
                } else {
                    Text(
                        text = currentAlbumTitle,
                        fontSize = 18.sp,
                        fontWeight = FontWeight.Bold,
                        color = colors.textPrimary,
                        textAlign = TextAlign.Center,
                        modifier = Modifier.padding(vertical = 4.dp)
                    )
                }
            }

            HorizontalDivider(thickness = 0.5.dp, color = colors.border)

            // Photo grid + WeChat-style slide-down album drawer overlay
            BoxWithConstraints(
                modifier = Modifier
                    .weight(1f)
                    .fillMaxWidth()
                    .clipToBounds()
            ) {
                val drawerMaxHeight = minOf(maxHeight * 0.66f, 520.dp)

                Column(modifier = Modifier.fillMaxSize()) {
                    if (isPartialOnly) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(horizontal = 16.dp, vertical = 8.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Text(
                                text = "已允许访问部分照片和视频".loc,
                                fontSize = 13.sp,
                                color = colors.textSecondary
                            )
                            Text(
                                text = "管理".loc,
                                fontSize = 13.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = colors.accentIndigo,
                                modifier = Modifier
                                    .clip(RoundedCornerShape(6.dp))
                                    .clickable {
                                        haptic.light()
                                        permissionLauncher.launch(photoPermissions())
                                    }
                                    .padding(horizontal = 4.dp, vertical = 2.dp)
                            )
                        }
                    }

                    if (hasAccess && currentPhotos.isEmpty() && !isShowingRecents) {
                        Box(
                            modifier = Modifier
                                .weight(1f)
                                .fillMaxWidth(),
                            contentAlignment = Alignment.Center
                        ) {
                            Column(
                                horizontalAlignment = Alignment.CenterHorizontally,
                                verticalArrangement = Arrangement.spacedBy(10.dp)
                            ) {
                                Icon(
                                    imageVector = Icons.Default.PhotoLibrary,
                                    contentDescription = null,
                                    tint = colors.textMuted,
                                    modifier = Modifier.size(34.dp)
                                )
                                Text(
                                    text = "该相册暂无内容".loc,
                                    color = colors.textSecondary,
                                    fontSize = 14.sp,
                                    fontWeight = FontWeight.Medium
                                )
                            }
                        }
                    } else {
                        LazyVerticalGrid(
                            state = gridState,
                            columns = GridCells.Fixed(4),
                            modifier = Modifier
                                .weight(1f)
                                .fillMaxWidth()
                                .pointerInput(currentAlbum?.id, hasAccess) {
                                    awaitEachGesture {
                                        val down = awaitFirstDown(
                                            requireUnconsumed = false,
                                            pass = PointerEventPass.Initial
                                        )
                                        if (!latestHasAccess || latestShowAlbumDrawer || latestPhotos.isEmpty()) {
                                            return@awaitEachGesture
                                        }
                                        val anchorIndex = strictPhotoIndexAt(down.position)
                                            ?: return@awaitEachGesture
                                        val touchSlop = viewConfiguration.touchSlop
                                        var slideActive = false
                                        try {
                                            while (true) {
                                                val event = awaitPointerEvent(PointerEventPass.Initial)
                                                val change = event.changes.firstOrNull { it.id == down.id }
                                                    ?: break
                                                if (!change.pressed || latestShowAlbumDrawer || !latestHasAccess) {
                                                    if (slideActive && !change.pressed) {
                                                        change.consume()
                                                    }
                                                    break
                                                }
                                                if (!slideActive) {
                                                    val dx = change.position.x - down.position.x
                                                    val dy = change.position.y - down.position.y
                                                    if (hypot(dx, dy) < touchSlop) continue
                                                    if (abs(dx) > abs(dy) * 1.15f) {
                                                        slideActive = true
                                                        change.consume()
                                                        activeSlidePointer = change.position
                                                        beginSlideSelection(anchorIndex)
                                                        clampedPhotoIndexAt(change.position)?.let {
                                                            updateSlideSelection(it)
                                                        }
                                                    } else {
                                                        // Vertical scroll or sheet drag: yield immediately.
                                                        break
                                                    }
                                                } else {
                                                    change.consume()
                                                    activeSlidePointer = change.position
                                                    clampedPhotoIndexAt(change.position)?.let {
                                                        updateSlideSelection(it)
                                                    }
                                                }
                                            }
                                        } finally {
                                            if (slideActive) {
                                                endSlideSelection()
                                            }
                                        }
                                    }
                                },
                            contentPadding = PaddingValues(horizontal = 12.dp, vertical = 8.dp),
                            horizontalArrangement = Arrangement.spacedBy(6.dp),
                            verticalArrangement = Arrangement.spacedBy(6.dp)
                        ) {
                            if (isShowingRecents) {
                                item(key = "files") {
                                    TileFrame(
                                        modifier = Modifier
                                            .background(colors.surfaceVariant)
                                            .clickable {
                                                haptic.light()
                                                onPickFiles()
                                            }
                                    ) {
                                        Column(
                                            modifier = Modifier.fillMaxSize(),
                                            horizontalAlignment = Alignment.CenterHorizontally,
                                            verticalArrangement = Arrangement.Center
                                        ) {
                                            Icon(
                                                imageVector = Icons.Default.AttachFile,
                                                contentDescription = "文件".loc,
                                                tint = colors.textPrimary,
                                                modifier = Modifier.size(28.dp)
                                            )
                                            Spacer(Modifier.height(4.dp))
                                            Text("文件".loc, color = colors.textPrimary, fontSize = 13.sp, fontWeight = FontWeight.Medium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                        }
                                    }
                                }
                                item(key = "record") {
                                    TileFrame(
                                        modifier = Modifier
                                            .background(colors.surfaceVariant)
                                            .clickable {
                                                haptic.light()
                                                onRecordAudio()
                                            }
                                    ) {
                                        Column(
                                            modifier = Modifier.fillMaxSize(),
                                            horizontalAlignment = Alignment.CenterHorizontally,
                                            verticalArrangement = Arrangement.Center
                                        ) {
                                            Icon(
                                                imageVector = Icons.Default.Mic,
                                                contentDescription = "录音".loc,
                                                tint = colors.textPrimary,
                                                modifier = Modifier.size(28.dp)
                                            )
                                            Spacer(Modifier.height(4.dp))
                                            Text("录音".loc, color = colors.textPrimary, fontSize = 13.sp, fontWeight = FontWeight.Medium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                        }
                                    }
                                }
                                if (isDocumentScannerSupported) {
                                    item(key = "document_scanner") {
                                        TileFrame(
                                            modifier = Modifier
                                                .background(colors.surfaceVariant)
                                                .clickable {
                                                    haptic.light()
                                                    onScanDocument()
                                                }
                                        ) {
                                            Column(
                                                modifier = Modifier.fillMaxSize(),
                                                horizontalAlignment = Alignment.CenterHorizontally,
                                                verticalArrangement = Arrangement.Center
                                            ) {
                                                Icon(
                                                    imageVector = Icons.Default.DocumentScanner,
                                                    contentDescription = "文稿".loc,
                                                    tint = colors.textPrimary,
                                                    modifier = Modifier.size(28.dp)
                                                )
                                                Spacer(Modifier.height(4.dp))
                                                Text("文稿".loc, color = colors.textPrimary, fontSize = 13.sp, fontWeight = FontWeight.Medium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                            }
                                        }
                                    }
                                }
                                item(key = "camera") {
                                    TileFrame(
                                        modifier = Modifier
                                            .background(colors.surfaceVariant)
                                            .clickable {
                                                haptic.light()
                                                onOpenCamera()
                                            }
                                    ) {
                                        Column(
                                            modifier = Modifier.fillMaxSize(),
                                            horizontalAlignment = Alignment.CenterHorizontally,
                                            verticalArrangement = Arrangement.Center
                                        ) {
                                            Icon(
                                                imageVector = Icons.Default.CameraAlt,
                                                contentDescription = "相机".loc,
                                                tint = colors.textPrimary,
                                                modifier = Modifier.size(28.dp)
                                            )
                                            Spacer(Modifier.height(4.dp))
                                            Text("相机".loc, color = colors.textPrimary, fontSize = 13.sp, fontWeight = FontWeight.Medium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                        }
                                    }
                                }
                                if (showScheduleTile) {
                                    item(key = "scheduled_prompt") {
                                        TileFrame(
                                            modifier = Modifier
                                                .background(colors.accentIndigo.copy(alpha = if (colors.isDark) 0.14f else 0.09f))
                                                .border(
                                                    width = 0.85.dp,
                                                    color = colors.accentIndigo.copy(alpha = if (colors.isDark) 0.36f else 0.24f),
                                                    shape = RoundedCornerShape(10.dp)
                                                )
                                                .clickable {
                                                    haptic.light()
                                                    onDismiss()
                                                    onOpenSchedulePrompt?.invoke()
                                                }
                                        ) {
                                            Column(
                                                modifier = Modifier
                                                    .fillMaxSize()
                                                    .padding(horizontal = 4.dp),
                                                horizontalAlignment = Alignment.CenterHorizontally,
                                                verticalArrangement = Arrangement.Center
                                            ) {
                                                Icon(
                                                    imageVector = Icons.Default.AlarmOn,
                                                    contentDescription = "定时发送".loc,
                                                    tint = colors.accentIndigo,
                                                    modifier = Modifier.size(28.dp)
                                                )
                                                Spacer(Modifier.height(4.dp))
                                                Text(
                                                    text = "定时发送".loc,
                                                    color = colors.accentIndigo,
                                                    fontSize = 12.5.sp,
                                                    fontWeight = FontWeight.SemiBold,
                                                    maxLines = 1,
                                                    overflow = TextOverflow.Ellipsis
                                                )
                                            }
                                            if (scheduledPromptCount > 0) {
                                                Box(
                                                    modifier = Modifier
                                                        .align(Alignment.TopEnd)
                                                        .padding(5.dp)
                                                        .clip(CircleShape)
                                                        .background(colors.accentIndigo)
                                                        .padding(horizontal = 5.dp, vertical = 1.dp),
                                                    contentAlignment = Alignment.Center
                                                ) {
                                                    Text(
                                                        text = "$scheduledPromptCount",
                                                        color = Color.White,
                                                        fontSize = 10.sp,
                                                        fontWeight = FontWeight.Bold
                                                    )
                                                }
                                            }
                                        }
                                    }
                                }
                            }
                            if (!hasAccess) {
                                item(key = "grant") {
                                    TileFrame(
                                        modifier = Modifier
                                            .background(colors.surfaceVariant)
                                            .clickable { permissionLauncher.launch(photoPermissions()) }
                                    ) {
                                        Column(
                                            modifier = Modifier
                                                .fillMaxSize()
                                                .padding(4.dp),
                                            horizontalAlignment = Alignment.CenterHorizontally,
                                            verticalArrangement = Arrangement.Center
                                        ) {
                                            Icon(
                                                imageVector = Icons.Default.PhotoLibrary,
                                                contentDescription = null,
                                                tint = colors.textSecondary,
                                                modifier = Modifier.size(22.dp)
                                            )
                                            Spacer(Modifier.height(3.dp))
                                            Text(
                                                "允许访问照片".loc,
                                                color = colors.textSecondary,
                                                fontSize = 11.sp,
                                                lineHeight = 13.sp,
                                                maxLines = 2,
                                                overflow = TextOverflow.Ellipsis,
                                                textAlign = TextAlign.Center
                                            )
                                        }
                                    }
                                }
                            }
                            items(currentPhotos, key = { "${currentAlbum?.id ?: ALBUM_ID_RECENTS}_${it.uri}" }) { item ->
                                val order = selected.indexOfFirst { it.uri == item.uri }
                                val isSelected = order >= 0
                                TileFrame(
                                    modifier = Modifier.clickable {
                                        if (slideSession != null || SystemClock.uptimeMillis() - lastSlideEndUptimeMs < 120L) {
                                            return@clickable
                                        }
                                        if (isSelected) {
                                            haptic.light()
                                            selected.removeAt(order)
                                        } else if (canAcceptMore(item, selected)) {
                                            haptic.light()
                                            selected.add(item)
                                        } else {
                                            haptic.heavy()
                                        }
                                    }
                                ) {
                                    MediaGridThumbnail(
                                        item = item,
                                        targetPx = 240,
                                        modifier = Modifier
                                            .fillMaxSize()
                                            .background(colors.surfaceVariant)
                                    )
                                    if (item.isVideo) {
                                        Box(
                                            modifier = Modifier
                                                .align(Alignment.BottomEnd)
                                                .padding(4.dp)
                                                .clip(RoundedCornerShape(4.dp))
                                                .background(Color.Black.copy(alpha = 0.62f))
                                                .padding(horizontal = 4.dp, vertical = 1.dp)
                                        ) {
                                            Text(
                                                text = formatVideoDuration(item.durationMs),
                                                color = Color.White,
                                                fontSize = 10.sp,
                                                fontWeight = FontWeight.Medium,
                                                maxLines = 1
                                            )
                                        }
                                    }
                                    if (isSelected) {
                                        Box(
                                            modifier = Modifier
                                                .fillMaxSize()
                                                .background(Color.Black.copy(alpha = 0.25f))
                                        )
                                    }
                                    Box(
                                        modifier = Modifier
                                            .align(Alignment.TopEnd)
                                            .padding(6.dp)
                                            .size(22.dp)
                                            .clip(CircleShape)
                                            .background(if (isSelected) colors.accentIndigo else Color.Black.copy(alpha = 0.18f))
                                            .border(1.5.dp, Color.White, CircleShape),
                                        contentAlignment = Alignment.Center
                                    ) {
                                        if (isSelected) {
                                            Text("${order + 1}", color = Color.White, fontSize = 12.sp, fontWeight = FontWeight.Bold)
                                        }
                                    }
                                }
                            }
                        }
                    }
                }

                // Dimming scrim behind the slide-down album drawer
                androidx.compose.animation.AnimatedVisibility(
                    visible = showAlbumDrawer,
                    enter = fadeIn(),
                    exit = fadeOut(),
                    modifier = Modifier.fillMaxSize()
                ) {
                    Box(
                        modifier = Modifier
                            .fillMaxSize()
                            .background(Color.Black.copy(alpha = 0.32f))
                            .clickable(
                                interactionSource = remember { MutableInteractionSource() },
                                indication = null
                            ) {
                                showAlbumDrawer = false
                            }
                    )
                }

                // WeChat-style slide-down album list
                androidx.compose.animation.AnimatedVisibility(
                    visible = showAlbumDrawer,
                    enter = slideInVertically(
                        initialOffsetY = { -it },
                        animationSpec = spring(dampingRatio = Spring.DampingRatioNoBouncy, stiffness = Spring.StiffnessMediumLow)
                    ) + fadeIn(),
                    exit = slideOutVertically(
                        targetOffsetY = { -it },
                        animationSpec = spring(dampingRatio = Spring.DampingRatioNoBouncy, stiffness = Spring.StiffnessMedium)
                    ) + fadeOut(),
                    modifier = Modifier.align(Alignment.TopCenter)
                ) {
                    val drawerShape = RoundedCornerShape(bottomStart = 18.dp, bottomEnd = 18.dp)
                    LazyColumn(
                        modifier = Modifier
                            .fillMaxWidth()
                            .heightIn(max = drawerMaxHeight)
                            .shadow(12.dp, drawerShape)
                            .clip(drawerShape)
                            .background(colors.surface),
                        contentPadding = PaddingValues(vertical = 6.dp)
                    ) {
                        itemsIndexed(library.albums, key = { _, album -> album.id }) { idx, album ->
                            val isSelectedAlbum = album.id == (currentAlbum?.id ?: ALBUM_ID_RECENTS)
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clickable {
                                        haptic.light()
                                        selectedAlbumId = album.id
                                        showAlbumDrawer = false
                                        coroutineScope.launch {
                                            gridState.scrollToItem(0)
                                        }
                                    }
                                    .padding(horizontal = 16.dp, vertical = 9.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(12.dp)
                            ) {
                                Box(
                                    modifier = Modifier
                                        .size(52.dp)
                                        .clip(RoundedCornerShape(8.dp))
                                        .background(colors.surfaceVariant),
                                    contentAlignment = Alignment.Center
                                ) {
                                    val cover = album.coverItem
                                    if (cover != null) {
                                        MediaGridThumbnail(
                                            item = cover,
                                            targetPx = 160,
                                            modifier = Modifier.fillMaxSize()
                                        )
                                    } else {
                                        Icon(
                                            imageVector = Icons.Default.PhotoLibrary,
                                            contentDescription = null,
                                            tint = colors.textMuted,
                                            modifier = Modifier.size(20.dp)
                                        )
                                    }
                                }

                                Column(
                                    modifier = Modifier.weight(1f),
                                    verticalArrangement = Arrangement.spacedBy(2.dp)
                                ) {
                                    Text(
                                        text = album.title,
                                        color = colors.textPrimary,
                                        fontSize = 15.5.sp,
                                        fontWeight = FontWeight.Medium,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                    Text(
                                        text = "${album.count}",
                                        color = colors.textSecondary,
                                        fontSize = 13.sp
                                    )
                                }

                                if (isSelectedAlbum) {
                                    Icon(
                                        imageVector = Icons.Default.Check,
                                        contentDescription = null,
                                        tint = colors.accentIndigo,
                                        modifier = Modifier.size(18.dp)
                                    )
                                }
                            }

                            if (idx < library.albums.lastIndex) {
                                HorizontalDivider(
                                    thickness = 0.5.dp,
                                    color = colors.border,
                                    modifier = Modifier.padding(start = 80.dp)
                                )
                            }
                        }
                    }
                }
            }

            // Confirm bar: primary "添加 (N)" pill pinned to horizontal center; when exactly one image
            // is selected, a leading "编辑" capsule appears to its left (matching iOS AttachmentPickerSheet).
            if (selected.isNotEmpty() && !showAlbumDrawer) {
                val singleEditableImageItem = if (
                    onEditedImagePicked != null &&
                    selected.size == 1 &&
                    !selected[0].isVideo
                ) {
                    selected[0]
                } else {
                    null
                }
                val canQuickEdit = singleEditableImageItem != null

                fun openQuickEditorForSelection() {
                    val target = singleEditableImageItem ?: return
                    if (isLoadingImageForEdit || hasConfirmedSelection) return
                    haptic.light()
                    isLoadingImageForEdit = true
                    coroutineScope.launch {
                        val loaded = QuickImageEditorRenderer.loadBitmapFromUri(context, target.uri)
                        isLoadingImageForEdit = false
                        if (hasConfirmedSelection) return@launch
                        if (loaded != null) {
                            editingBitmap = loaded
                        } else {
                            android.widget.Toast.makeText(
                                context,
                                "图片加载失败".loc,
                                android.widget.Toast.LENGTH_SHORT
                            ).show()
                        }
                    }
                }

                HorizontalDivider(thickness = 0.5.dp, color = colors.border)
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .background(colors.surface)
                        .navigationBarsPadding()
                        .padding(vertical = 10.dp)
                ) {
                    CenteredPrimaryAttachmentFooter(
                        showLeadingAction = canQuickEdit,
                        primaryContent = {
                            Box(
                                modifier = Modifier
                                    .widthIn(min = 136.dp)
                                    .height(44.dp)
                                    .clip(CircleShape)
                                    .background(colors.accentIndigo)
                                    .clickable(enabled = !hasConfirmedSelection) {
                                        if (hasConfirmedSelection) return@clickable
                                        hasConfirmedSelection = true
                                        haptic.medium()
                                        onPhotosPicked(selected.map { it.uri })
                                    }
                                    .padding(horizontal = 24.dp),
                                contentAlignment = Alignment.Center
                            ) {
                                Text(
                                    text = "添加 (%d)".loc(selected.size),
                                    color = Color.White,
                                    fontSize = 15.5.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    maxLines = 1
                                )
                            }
                        },
                        leadingFull = {
                            QuickEditFooterPill(
                                colors = colors,
                                isLoading = isLoadingImageForEdit,
                                showTitle = true,
                                fontSizeSp = 15f,
                                horizontalPaddingDp = 14.dp,
                                onClick = ::openQuickEditorForSelection
                            )
                        },
                        leadingCompact = {
                            QuickEditFooterPill(
                                colors = colors,
                                isLoading = isLoadingImageForEdit,
                                showTitle = true,
                                fontSizeSp = 13.5f,
                                horizontalPaddingDp = 10.dp,
                                onClick = ::openQuickEditorForSelection
                            )
                        },
                        leadingIconOnly = {
                            QuickEditFooterPill(
                                colors = colors,
                                isLoading = isLoadingImageForEdit,
                                showTitle = false,
                                fontSizeSp = 15f,
                                horizontalPaddingDp = 0.dp,
                                onClick = ::openQuickEditorForSelection
                            )
                        }
                    )
                }
            }
        }
    }

    editingBitmap?.let { bmp ->
        QuickImageEditorDialog(
            bitmap = bmp,
            confirmTitle = "添加".loc,
            onCancel = { editingBitmap = null },
            onComplete = { edited ->
                if (hasConfirmedSelection) {
                    editingBitmap = null
                    return@QuickImageEditorDialog
                }
                hasConfirmedSelection = true
                editingBitmap = null
                onEditedImagePicked?.invoke(edited)
            }
        )
    }
}

@Composable
private fun QuickEditFooterPill(
    colors: com.antigravity.mobile.ui.theme.AppColors,
    isLoading: Boolean,
    showTitle: Boolean,
    fontSizeSp: Float,
    horizontalPaddingDp: Dp,
    onClick: () -> Unit
) {
    Row(
        modifier = Modifier
            .height(44.dp)
            .then(if (showTitle) Modifier else Modifier.size(44.dp))
            .clip(CircleShape)
            .background(colors.surfaceVariant)
            .border(0.75.dp, colors.border, CircleShape)
            .semantics { contentDescription = "编辑".loc }
            .clickable(enabled = !isLoading, role = Role.Button, onClick = onClick)
            .padding(horizontal = horizontalPaddingDp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(if (showTitle) 5.dp else 0.dp, Alignment.CenterHorizontally)
    ) {
        if (isLoading) {
            CircularProgressIndicator(
                modifier = Modifier.size(16.dp),
                color = colors.textPrimary,
                strokeWidth = 2.dp
            )
        } else {
            Icon(
                imageVector = QuickEditCropBrushIcon,
                contentDescription = null,
                tint = colors.textPrimary,
                modifier = Modifier.size(17.dp)
            )
        }
        if (showTitle) {
            Text(
                text = "编辑".loc,
                color = colors.textPrimary,
                fontSize = fontSizeSp.sp,
                fontWeight = FontWeight.SemiBold,
                maxLines = 1,
                softWrap = false
            )
        }
    }
}

/**
 * Pins the primary footer action ("添加 (N)") to exact horizontal center while placing any
 * leading secondary action ("编辑") immediately to its left, falling back to compact or icon-only
 * pills on narrow widths / long locales so the primary button never shifts or collides.
 */
@Composable
private fun CenteredPrimaryAttachmentFooter(
    showLeadingAction: Boolean,
    primaryContent: @Composable () -> Unit,
    leadingFull: @Composable () -> Unit,
    leadingCompact: @Composable () -> Unit,
    leadingIconOnly: @Composable () -> Unit,
    modifier: Modifier = Modifier
) {
    val density = LocalDensity.current
    val spacingPx = with(density) { 10.dp.roundToPx() }
    val edgeInsetPx = with(density) { 12.dp.roundToPx() }

    SubcomposeLayout(modifier = modifier.fillMaxWidth()) { constraints ->
        val totalWidth = constraints.maxWidth
        val loosePrimary = constraints.copy(
            minWidth = 0,
            maxWidth = (totalWidth - edgeInsetPx * 2).coerceAtLeast(0),
            minHeight = 0
        )
        val primaryPlaceable = subcompose("primary", primaryContent)
            .firstOrNull()
            ?.measure(loosePrimary)

        val primaryW = primaryPlaceable?.width ?: 0
        val primaryH = primaryPlaceable?.height ?: 0
        val primaryX = ((totalWidth - primaryW) / 2).coerceAtLeast(edgeInsetPx)

        val leadingBudget = (primaryX - edgeInsetPx - spacingPx).coerceAtLeast(0)
        val leadingPlaceable = if (showLeadingAction && leadingBudget > 0) {
            val unbounded = constraints.copy(minWidth = 0, maxWidth = androidx.compose.ui.unit.Constraints.Infinity, minHeight = 0)
            val full = subcompose("leading_full", leadingFull).firstOrNull()?.measure(unbounded)
            if (full != null && full.width <= leadingBudget) {
                full
            } else {
                val compact = subcompose("leading_compact", leadingCompact).firstOrNull()?.measure(unbounded)
                if (compact != null && compact.width <= leadingBudget) {
                    compact
                } else {
                    val iconConstraints = constraints.copy(minWidth = 0, maxWidth = leadingBudget, minHeight = 0)
                    subcompose("leading_icon", leadingIconOnly).firstOrNull()?.measure(iconConstraints)
                }
            }
        } else {
            null
        }

        val layoutHeight = maxOf(primaryH, leadingPlaceable?.height ?: 0)
        layout(totalWidth, layoutHeight) {
            primaryPlaceable?.placeRelative(
                x = primaryX,
                y = (layoutHeight - primaryPlaceable.height) / 2
            )
            leadingPlaceable?.placeRelative(
                x = (primaryX - spacingPx - leadingPlaceable.width).coerceAtLeast(edgeInsetPx),
                y = (layoutHeight - leadingPlaceable.height) / 2
            )
        }
    }
}

private data class QuickAttachmentAction(
    val key: String,
    val label: String,
    val icon: ImageVector,
    val enabled: Boolean = true,
    val highlightedIndigo: Boolean = false,
    val badgeCount: Int = 0,
    val onClick: () -> Unit
)

/**
 * Compact Google Play-compliant attachment sheet: launches Android's permission-less system
 * Photo Picker (PickVisualMedia / PickMultipleVisualMedia) instead of requesting broad
 * READ_MEDIA_IMAGES or storage permissions.
 */
@OptIn(androidx.compose.material3.ExperimentalMaterial3Api::class)
@Composable
private fun PlayAttachmentPickerSheet(
    remainingImageSlots: Int,
    remainingFileSlots: Int,
    onDismiss: () -> Unit,
    onPhotosPicked: (List<Uri>) -> Unit,
    isDocumentScannerSupported: Boolean,
    onScanDocument: () -> Unit,
    onRecordAudio: () -> Unit,
    onOpenCamera: () -> Unit,
    onPickFiles: () -> Unit,
    canSchedulePrompt: Boolean = false,
    scheduledPromptCount: Int = 0,
    onOpenSchedulePrompt: (() -> Unit)? = null
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)

    val totalMediaSlots = (remainingImageSlots + remainingFileSlots).coerceAtLeast(0)
    val multiPickerMaxItems = totalMediaSlots.coerceAtLeast(2)
    val multiPhotoPickerContract = remember(multiPickerMaxItems) {
        ActivityResultContracts.PickMultipleVisualMedia(multiPickerMaxItems)
    }
    val multiPhotoPickerLauncher = rememberLauncherForActivityResult(multiPhotoPickerContract) { uris ->
        if (uris.isNotEmpty()) {
            onPhotosPicked(uris.take(totalMediaSlots))
        }
    }
    val singlePhotoPickerLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.PickVisualMedia()
    ) { uri ->
        if (uri != null) {
            onPhotosPicked(listOf(uri))
        }
    }

    val actions = buildList {
        add(
            QuickAttachmentAction(
                key = "photos",
                label = "相册".loc,
                icon = Icons.Default.PhotoLibrary,
                enabled = totalMediaSlots > 0,
                onClick = {
                    if (totalMediaSlots <= 0) {
                        haptic.heavy()
                        return@QuickAttachmentAction
                    }
                    haptic.light()
                    val request = PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageAndVideo)
                    if (totalMediaSlots == 1) {
                        singlePhotoPickerLauncher.launch(request)
                    } else {
                        multiPhotoPickerLauncher.launch(request)
                    }
                }
            )
        )
        add(
            QuickAttachmentAction(
                key = "camera",
                label = "相机".loc,
                icon = Icons.Default.CameraAlt,
                onClick = {
                    haptic.light()
                    onOpenCamera()
                }
            )
        )
        add(
            QuickAttachmentAction(
                key = "files",
                label = "文件".loc,
                icon = Icons.Default.AttachFile,
                onClick = {
                    haptic.light()
                    onPickFiles()
                }
            )
        )
        add(
            QuickAttachmentAction(
                key = "record",
                label = "录音".loc,
                icon = Icons.Default.Mic,
                onClick = {
                    haptic.light()
                    onRecordAudio()
                }
            )
        )
        if (isDocumentScannerSupported) {
            add(
                QuickAttachmentAction(
                    key = "document_scanner",
                    label = "文稿".loc,
                    icon = Icons.Default.DocumentScanner,
                    onClick = {
                        haptic.light()
                        onScanDocument()
                    }
                )
            )
        }
        if (canSchedulePrompt && onOpenSchedulePrompt != null) {
            add(
                QuickAttachmentAction(
                    key = "scheduled_prompt",
                    label = "定时发送".loc,
                    icon = Icons.Default.AlarmOn,
                    highlightedIndigo = true,
                    badgeCount = scheduledPromptCount,
                    onClick = {
                        haptic.light()
                        onDismiss()
                        onOpenSchedulePrompt()
                    }
                )
            )
        }
    }

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = sheetState,
        containerColor = colors.surface,
        shape = RoundedCornerShape(topStart = 20.dp, topEnd = 20.dp),
        tonalElevation = 0.dp,
        dragHandle = null,
        contentWindowInsets = { WindowInsets(0, 0, 0, 0) }
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .navigationBarsPadding()
                .padding(bottom = 16.dp)
        ) {
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = 10.dp, bottom = 14.dp),
                contentAlignment = Alignment.Center
            ) {
                Box(
                    modifier = Modifier
                        .size(width = 38.dp, height = 5.dp)
                        .clip(CircleShape)
                        .background(colors.textMuted.copy(alpha = 0.35f))
                )
            }

            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(bottom = 10.dp),
                contentAlignment = Alignment.Center
            ) {
                Text(
                    text = "添加附件".loc,
                    fontSize = 18.sp,
                    fontWeight = FontWeight.Bold,
                    color = colors.textPrimary,
                    textAlign = TextAlign.Center,
                    modifier = Modifier.padding(vertical = 4.dp)
                )
            }

            HorizontalDivider(thickness = 0.5.dp, color = colors.border)

            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 12.dp, vertical = 14.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                actions.chunked(4).forEach { rowItems ->
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        rowItems.forEach { action ->
                            val tileBg = if (action.highlightedIndigo) {
                                colors.accentIndigo.copy(alpha = if (colors.isDark) 0.14f else 0.09f)
                            } else {
                                colors.surfaceVariant
                            }
                            val tileTint = if (action.highlightedIndigo) colors.accentIndigo else colors.textPrimary
                            TileFrame(
                                modifier = Modifier
                                    .weight(1f)
                                    .alpha(if (action.enabled) 1f else 0.45f)
                                    .clip(RoundedCornerShape(10.dp))
                                    .background(tileBg)
                                    .then(
                                        if (action.highlightedIndigo) {
                                            Modifier.border(
                                                width = 0.85.dp,
                                                color = colors.accentIndigo.copy(alpha = if (colors.isDark) 0.36f else 0.24f),
                                                shape = RoundedCornerShape(10.dp)
                                            )
                                        } else {
                                            Modifier
                                        }
                                    )
                                    .clickable(onClick = action.onClick)
                            ) {
                                Column(
                                    modifier = Modifier
                                        .fillMaxSize()
                                        .padding(horizontal = 4.dp),
                                    horizontalAlignment = Alignment.CenterHorizontally,
                                    verticalArrangement = Arrangement.Center
                                ) {
                                    Icon(
                                        imageVector = action.icon,
                                        contentDescription = action.label,
                                        tint = tileTint,
                                        modifier = Modifier.size(28.dp)
                                    )
                                    Spacer(Modifier.height(4.dp))
                                    Text(
                                        text = action.label,
                                        color = tileTint,
                                        fontSize = 12.5.sp,
                                        fontWeight = if (action.highlightedIndigo) FontWeight.SemiBold else FontWeight.Medium,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                                if (action.badgeCount > 0) {
                                    Box(
                                        modifier = Modifier
                                            .align(Alignment.TopEnd)
                                            .padding(5.dp)
                                            .clip(CircleShape)
                                            .background(colors.accentIndigo)
                                            .padding(horizontal = 5.dp, vertical = 1.dp),
                                        contentAlignment = Alignment.Center
                                    ) {
                                        Text(
                                            text = "${action.badgeCount}",
                                            color = Color.White,
                                            fontSize = 10.sp,
                                            fontWeight = FontWeight.Bold
                                        )
                                    }
                                }
                            }
                        }
                        repeat(4 - rowItems.size) {
                            Spacer(modifier = Modifier.weight(1f))
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun MediaGridThumbnail(
    item: PickerMediaItem,
    targetPx: Int,
    modifier: Modifier = Modifier
) {
    val context = LocalContext.current
    if (!item.isVideo) {
        val thumbnailModel = remember(item.uri, targetPx) {
            ImageRequest.Builder(context)
                .data(item.uri)
                .size(targetPx)
                .build()
        }
        AsyncImage(
            model = thumbnailModel,
            contentDescription = null,
            contentScale = ContentScale.Crop,
            modifier = modifier
        )
    } else {
        val bitmap by produceState<Bitmap?>(
            initialValue = VideoThumbnailCache.get("${item.uri}_$targetPx"),
            key1 = item.uri,
            key2 = targetPx
        ) {
            if (value == null) {
                value = loadVideoThumbnail(context, item.uri, targetPx)
            }
        }
        val bmp = bitmap
        if (bmp != null) {
            Image(
                bitmap = bmp.asImageBitmap(),
                contentDescription = null,
                contentScale = ContentScale.Crop,
                modifier = modifier
            )
        } else {
            Box(modifier = modifier)
        }
    }
}

@Composable
private fun TileFrame(
    modifier: Modifier = Modifier,
    content: @Composable androidx.compose.foundation.layout.BoxScope.() -> Unit
) {
    Box(
        modifier = modifier
            .aspectRatio(1f)
            .clip(RoundedCornerShape(10.dp)),
        content = content
    )
}
