package com.antigravity.mobile.ui.components

import android.app.Activity
import android.content.Context
import android.content.ContextWrapper
import android.graphics.Bitmap
import android.graphics.Canvas as AndroidCanvas
import android.graphics.Matrix
import android.graphics.Paint as AndroidPaint
import android.graphics.Path as AndroidPath
import android.graphics.Rect as AndroidRect
import android.graphics.drawable.BitmapDrawable
import android.graphics.drawable.ColorDrawable
import android.media.ExifInterface
import android.net.Uri
import android.os.Build
import android.view.Gravity
import android.view.View
import android.view.ViewTreeObserver
import android.view.WindowManager
import androidx.activity.compose.BackHandler
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.scaleOut
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.displayCutout
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.systemBars
import androidx.compose.foundation.layout.union
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.systemGestureExclusion
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Redo
import androidx.compose.material.icons.automirrored.filled.Undo
import androidx.compose.material.icons.filled.Crop
import androidx.compose.material.icons.filled.Draw
import androidx.compose.material.icons.filled.RestartAlt
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathFillType
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.graphics.vector.path
import androidx.compose.ui.input.pointer.PointerId
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.compose.ui.window.DialogWindowProvider
import androidx.core.view.ViewCompat
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import coil.imageLoader
import coil.request.ImageRequest
import coil.request.SuccessResult
import coil.size.Precision
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.LightSystemGroupedBackground
import com.antigravity.mobile.ui.util.ImageDecodeSafety
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.rememberHaptic
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.ByteArrayInputStream
import kotlin.math.abs
import kotlin.math.floor
import kotlin.math.hypot
import kotlin.math.max
import kotlin.math.min
import kotlin.math.roundToInt

// ---------------------------------------------------------------------------
// Pure-Kotlin Geometry & Editing Models (100% unit-testable on JVM)
// ---------------------------------------------------------------------------

@Immutable
internal data class NormalizedCropRect(
    val left: Float,
    val top: Float,
    val right: Float,
    val bottom: Float
) {
    val width: Float get() = right - left
    val height: Float get() = bottom - top

    val isCropped: Boolean
        get() = abs(left) > 0.002f ||
            abs(top) > 0.002f ||
            abs(width - 1f) > 0.002f ||
            abs(height - 1f) > 0.002f

    fun differsFrom(other: NormalizedCropRect, epsilon: Float = 0.002f): Boolean =
        abs(left - other.left) > epsilon ||
            abs(top - other.top) > epsilon ||
            abs(right - other.right) > epsilon ||
            abs(bottom - other.bottom) > epsilon

    fun toPixelRect(imageWidth: Int, imageHeight: Int): PixelCropRect {
        val safeW = imageWidth.coerceAtLeast(1)
        val safeH = imageHeight.coerceAtLeast(1)
        val pxLeft = (left * safeW).roundToInt().coerceIn(0, safeW - 1)
        val pxTop = (top * safeH).roundToInt().coerceIn(0, safeH - 1)
        val pxRight = (right * safeW).roundToInt().coerceIn(pxLeft + 1, safeW)
        val pxBottom = (bottom * safeH).roundToInt().coerceIn(pxTop + 1, safeH)
        return PixelCropRect(
            left = pxLeft,
            top = pxTop,
            width = (pxRight - pxLeft).coerceAtLeast(1),
            height = (pxBottom - pxTop).coerceAtLeast(1)
        )
    }

    companion object {
        val FULL = NormalizedCropRect(0f, 0f, 1f, 1f)
    }
}

@Immutable
internal data class PixelCropRect(
    val left: Int,
    val top: Int,
    val width: Int,
    val height: Int
) {
    val right: Int get() = left + width
    val bottom: Int get() = top + height
}

@Immutable
internal data class EditorPoint(
    val x: Float,
    val y: Float
)

@Immutable
internal data class EditorStroke(
    val points: List<EditorPoint>,
    val colorArgb: Int,
    val strokeWidthImagePx: Float
)

internal enum class CropDragHandle {
    TOP_LEFT,
    TOP_RIGHT,
    BOTTOM_LEFT,
    BOTTOM_RIGHT,
    TOP,
    BOTTOM,
    LEFT,
    RIGHT,
    MOVE
}

@Immutable
internal data class EditorHistorySnapshot(
    val cropRect: NormalizedCropRect = NormalizedCropRect.FULL,
    val strokes: List<EditorStroke> = emptyList()
) {
    val hasDrawing: Boolean get() = strokes.isNotEmpty()
    val hasModifications: Boolean get() = cropRect.isCropped || hasDrawing
}

/**
 * Unified immutable undo/redo history covering both freehand markup strokes and free-form crop
 * changes (including undoable Reset).
 */
internal class EditorHistory(
    private val maxSteps: Int = MAX_UNDO_STEPS
) {
    private val snapshots: MutableList<EditorHistorySnapshot> = mutableListOf(EditorHistorySnapshot())
    private var cursor: Int = 0

    val current: EditorHistorySnapshot
        get() = snapshots[cursor.coerceIn(0, snapshots.lastIndex)]

    val canUndo: Boolean get() = cursor > 0
    val canRedo: Boolean get() = cursor < snapshots.lastIndex
    val hasDrawing: Boolean get() = current.hasDrawing
    val hasModifications: Boolean get() = current.hasModifications
    val size: Int get() = snapshots.size

    fun commit(next: EditorHistorySnapshot) {
        if (cursor < snapshots.lastIndex) {
            snapshots.subList(cursor + 1, snapshots.size).clear()
        }
        snapshots.add(next.copy(strokes = next.strokes.toList()))
        if (snapshots.size > maxSteps) {
            val overflow = snapshots.size - maxSteps
            snapshots.subList(0, overflow).clear()
        }
        cursor = snapshots.lastIndex
    }

    fun commitStrokes(nextStrokes: List<EditorStroke>) {
        commit(current.copy(strokes = nextStrokes))
    }

    fun commitCrop(nextCrop: NormalizedCropRect): Boolean {
        if (!nextCrop.differsFrom(current.cropRect)) return false
        commit(current.copy(cropRect = nextCrop))
        return true
    }

    fun undo(): EditorHistorySnapshot? {
        if (!canUndo) return null
        cursor -= 1
        return current
    }

    fun redo(): EditorHistorySnapshot? {
        if (!canRedo) return null
        cursor += 1
        return current
    }

    companion object {
        const val MAX_UNDO_STEPS = 50
    }
}

@Immutable
internal data class SafeEdgeInsetsPx(
    val left: Int = 0,
    val top: Int = 0,
    val right: Int = 0,
    val bottom: Int = 0
)

/**
 * Computes how many pixels a dialog/child view overlaps the host Activity's system bars and
 * display cutout in screen coordinates, taking the element-wise maximum with the Dialog's own
 * Compose WindowInsets.
 *
 * Prevents both bottom-bar clipping (when Compose 1.7.0 floating Dialog windows fail to deliver
 * `WindowInsets.navigationBars` on Android 14–16 / OEM ROMs / 3-button nav) and double padding
 * (when WindowManager already inset the Dialog window).
 */
internal fun resolveEffectiveDialogInsetsPx(
    dialogInsets: SafeEdgeInsetsPx,
    viewLeft: Int,
    viewTop: Int,
    viewWidth: Int,
    viewHeight: Int,
    activityLeft: Int,
    activityTop: Int,
    activityWidth: Int,
    activityHeight: Int,
    activityInsets: SafeEdgeInsetsPx
): SafeEdgeInsetsPx {
    if (viewWidth <= 0 || viewHeight <= 0 || activityWidth <= 0 || activityHeight <= 0) {
        return dialogInsets
    }
    val viewRight = viewLeft + viewWidth
    val viewBottom = viewTop + viewHeight
    val activityRight = activityLeft + activityWidth
    val activityBottom = activityTop + activityHeight

    val overlapLeft = ((activityLeft + activityInsets.left) - viewLeft).coerceAtLeast(0)
    val overlapTop = ((activityTop + activityInsets.top) - viewTop).coerceAtLeast(0)
    val overlapRight = (viewRight - (activityRight - activityInsets.right)).coerceAtLeast(0)
    val overlapBottom = (viewBottom - (activityBottom - activityInsets.bottom)).coerceAtLeast(0)

    return SafeEdgeInsetsPx(
        left = max(dialogInsets.left, overlapLeft),
        top = max(dialogInsets.top, overlapTop),
        right = max(dialogInsets.right, overlapRight),
        bottom = max(dialogInsets.bottom, overlapBottom)
    )
}

internal object QuickImageEditorGeometry {

    fun aspectFitSize(
        contentWidth: Float,
        contentHeight: Float,
        containerWidth: Float,
        containerHeight: Float
    ): Size {
        if (contentWidth <= 0f || contentHeight <= 0f || containerWidth <= 0f || containerHeight <= 0f) {
            return Size(containerWidth.coerceAtLeast(1f), containerHeight.coerceAtLeast(1f))
        }
        val ratio = min(containerWidth / contentWidth, containerHeight / contentHeight)
        return Size(
            width = max(1f, floor(contentWidth * ratio)),
            height = max(1f, floor(contentHeight * ratio))
        )
    }

    fun canvasScale(cropPixelRect: PixelCropRect, canvasWidth: Float): Float {
        if (cropPixelRect.width <= 0 || canvasWidth <= 0f) return 1f
        return canvasWidth / cropPixelRect.width.toFloat()
    }

    fun imageToCanvas(
        point: EditorPoint,
        cropPixelRect: PixelCropRect,
        canvasWidth: Float
    ): Offset {
        val scale = canvasScale(cropPixelRect, canvasWidth)
        return Offset(
            x = (point.x - cropPixelRect.left) * scale,
            y = (point.y - cropPixelRect.top) * scale
        )
    }

    fun canvasToImage(
        offset: Offset,
        cropPixelRect: PixelCropRect,
        canvasWidth: Float
    ): EditorPoint {
        val scale = canvasScale(cropPixelRect, canvasWidth)
        val inv = if (scale > 0f) 1f / scale else 1f
        return EditorPoint(
            x = cropPixelRect.left + offset.x * inv,
            y = cropPixelRect.top + offset.y * inv
        )
    }

    fun hitTestCropHandle(
        pointX: Float,
        pointY: Float,
        boxLeft: Float,
        boxTop: Float,
        boxWidth: Float,
        boxHeight: Float,
        cornerRadius: Float,
        edgeMargin: Float
    ): CropDragHandle? {
        val boxRight = boxLeft + boxWidth
        val boxBottom = boxTop + boxHeight

        val corners = listOf(
            CropDragHandle.TOP_LEFT to Offset(boxLeft, boxTop),
            CropDragHandle.TOP_RIGHT to Offset(boxRight, boxTop),
            CropDragHandle.BOTTOM_LEFT to Offset(boxLeft, boxBottom),
            CropDragHandle.BOTTOM_RIGHT to Offset(boxRight, boxBottom)
        )
        var bestCorner: Pair<CropDragHandle, Float>? = null
        for ((handle, pt) in corners) {
            val dist = hypot(pointX - pt.x, pointY - pt.y)
            if (dist <= cornerRadius && (bestCorner == null || dist < bestCorner.second)) {
                bestCorner = handle to dist
            }
        }
        if (bestCorner != null) return bestCorner.first

        val inHorizontalSpan = pointX in (boxLeft - edgeMargin)..(boxRight + edgeMargin)
        val inVerticalSpan = pointY in (boxTop - edgeMargin)..(boxBottom + edgeMargin)
        val edges = listOf(
            CropDragHandle.TOP to if (inHorizontalSpan) abs(pointY - boxTop) else Float.MAX_VALUE,
            CropDragHandle.BOTTOM to if (inHorizontalSpan) abs(pointY - boxBottom) else Float.MAX_VALUE,
            CropDragHandle.LEFT to if (inVerticalSpan) abs(pointX - boxLeft) else Float.MAX_VALUE,
            CropDragHandle.RIGHT to if (inVerticalSpan) abs(pointX - boxRight) else Float.MAX_VALUE
        )
        val bestEdge = edges.minByOrNull { it.second }
        if (bestEdge != null && bestEdge.second <= edgeMargin) {
            return bestEdge.first
        }

        if (pointX in boxLeft..boxRight && pointY in boxTop..boxBottom) {
            return CropDragHandle.MOVE
        }
        return null
    }

    fun applyCropDrag(
        start: NormalizedCropRect,
        handle: CropDragHandle,
        deltaX: Float,
        deltaY: Float,
        imageFrameWidth: Float,
        imageFrameHeight: Float,
        minBoxPx: Float
    ): NormalizedCropRect {
        if (imageFrameWidth <= 1f || imageFrameHeight <= 1f) return start
        val dx = deltaX / imageFrameWidth
        val dy = deltaY / imageFrameHeight
        val minNormW = min(0.5f, max(0.08f, minBoxPx / imageFrameWidth))
        val minNormH = min(0.5f, max(0.08f, minBoxPx / imageFrameHeight))

        var minX = start.left
        var maxX = start.right
        var minY = start.top
        var maxY = start.bottom

        when (handle) {
            CropDragHandle.TOP_LEFT -> {
                minX = min(max(0f, start.left + dx), start.right - minNormW)
                minY = min(max(0f, start.top + dy), start.bottom - minNormH)
            }
            CropDragHandle.TOP_RIGHT -> {
                maxX = max(min(1f, start.right + dx), start.left + minNormW)
                minY = min(max(0f, start.top + dy), start.bottom - minNormH)
            }
            CropDragHandle.BOTTOM_LEFT -> {
                minX = min(max(0f, start.left + dx), start.right - minNormW)
                maxY = max(min(1f, start.bottom + dy), start.top + minNormH)
            }
            CropDragHandle.BOTTOM_RIGHT -> {
                maxX = max(min(1f, start.right + dx), start.left + minNormW)
                maxY = max(min(1f, start.bottom + dy), start.top + minNormH)
            }
            CropDragHandle.TOP -> {
                minY = min(max(0f, start.top + dy), start.bottom - minNormH)
            }
            CropDragHandle.BOTTOM -> {
                maxY = max(min(1f, start.bottom + dy), start.top + minNormH)
            }
            CropDragHandle.LEFT -> {
                minX = min(max(0f, start.left + dx), start.right - minNormW)
            }
            CropDragHandle.RIGHT -> {
                maxX = max(min(1f, start.right + dx), start.left + minNormW)
            }
            CropDragHandle.MOVE -> {
                val w = start.width
                val h = start.height
                minX = min(max(0f, start.left + dx), 1f - w)
                minY = min(max(0f, start.top + dy), 1f - h)
                maxX = minX + w
                maxY = minY + h
            }
        }
        return NormalizedCropRect(left = minX, top = minY, right = maxX, bottom = maxY)
    }
}

// ---------------------------------------------------------------------------
// Native Android Image Normalization, Loading & Canvas Compositing
// ---------------------------------------------------------------------------

internal object QuickImageEditorRenderer {
    const val MAX_EDITOR_DIMENSION = 2048

    /**
     * Ensures the bitmap is software-backed ARGB_8888 and bounded to [maxDimension]
     * so Compose Canvas previews and native Android Canvas compositing never crash on
     * hardware bitmaps or oversized textures.
     */
    fun normalizeBitmap(bitmap: Bitmap, maxDimension: Int = MAX_EDITOR_DIMENSION): Bitmap {
        val softwareBitmap = if (
            Build.VERSION.SDK_INT >= Build.VERSION_CODES.O &&
            bitmap.config == Bitmap.Config.HARDWARE
        ) {
            bitmap.copy(Bitmap.Config.ARGB_8888, false) ?: bitmap
        } else {
            bitmap
        }

        val w = softwareBitmap.width.coerceAtLeast(1)
        val h = softwareBitmap.height.coerceAtLeast(1)
        val maxSide = max(w, h)
        if (maxSide <= maxDimension) {
            return softwareBitmap
        }

        val ratio = maxDimension.toFloat() / maxSide.toFloat()
        val targetW = (w * ratio).roundToInt().coerceAtLeast(1)
        val targetH = (h * ratio).roundToInt().coerceAtLeast(1)
        return Bitmap.createScaledBitmap(softwareBitmap, targetW, targetH, true)
    }

    /**
     * Loads an upright, software-backed bitmap from a content [Uri] without touching the original file.
     * Uses Coil first (native EXIF orientation, HEIF/WebP/PNG/JPEG, safe downsampling), falling back
     * to raw bytes + Android Framework ExifInterface.
     */
    suspend fun loadBitmapFromUri(
        context: Context,
        uri: Uri,
        maxDimension: Int = MAX_EDITOR_DIMENSION
    ): Bitmap? = withContext(Dispatchers.IO) {
        val coilLoaded = try {
            val request = ImageRequest.Builder(context)
                .data(uri)
                .size(maxDimension, maxDimension)
                .precision(Precision.INEXACT)
                .allowHardware(false)
                .bitmapConfig(Bitmap.Config.ARGB_8888)
                .build()
            val result = context.imageLoader.execute(request)
            if (result is SuccessResult) {
                (result.drawable as? BitmapDrawable)?.bitmap
            } else {
                null
            }
        } catch (_: Throwable) {
            null
        }
        if (coilLoaded != null && !coilLoaded.isRecycled && coilLoaded.width > 0 && coilLoaded.height > 0) {
            return@withContext normalizeBitmap(coilLoaded, maxDimension)
        }

        val bytes = try {
            context.contentResolver.openInputStream(uri)?.use { readBoundedEditorInputBytes(it) }
        } catch (_: Throwable) {
            null
        } ?: return@withContext null

        val decoded = ImageDecodeSafety.safeDecodeBitmapBytes(bytes, maxDimension) ?: return@withContext null
        val upright = applyExifOrientation(decoded, bytes)
        normalizeBitmap(upright, maxDimension)
    }

    internal const val MAX_EDITOR_INPUT_BYTES = 50 * 1024 * 1024 // 50 MiB ceiling

    internal fun readBoundedEditorInputBytes(
        input: java.io.InputStream,
        maxBytes: Int = MAX_EDITOR_INPUT_BYTES
    ): ByteArray? {
        val out = java.io.ByteArrayOutputStream()
        val buf = ByteArray(16 * 1024)
        var total = 0
        while (true) {
            val n = input.read(buf)
            if (n < 0) break
            if (n == 0) continue
            total += n
            if (total > maxBytes) return null
            out.write(buf, 0, n)
        }
        return out.toByteArray()
    }

    private fun applyExifOrientation(bitmap: Bitmap, rawBytes: ByteArray): Bitmap {
        val orientation = try {
            ExifInterface(ByteArrayInputStream(rawBytes))
                .getAttributeInt(ExifInterface.TAG_ORIENTATION, ExifInterface.ORIENTATION_NORMAL)
        } catch (_: Throwable) {
            ExifInterface.ORIENTATION_NORMAL
        }
        val matrix = Matrix()
        when (orientation) {
            ExifInterface.ORIENTATION_ROTATE_90 -> matrix.postRotate(90f)
            ExifInterface.ORIENTATION_ROTATE_180 -> matrix.postRotate(180f)
            ExifInterface.ORIENTATION_ROTATE_270 -> matrix.postRotate(270f)
            ExifInterface.ORIENTATION_FLIP_HORIZONTAL -> matrix.postScale(-1f, 1f)
            ExifInterface.ORIENTATION_FLIP_VERTICAL -> matrix.postScale(1f, -1f)
            ExifInterface.ORIENTATION_TRANSPOSE -> {
                matrix.postRotate(90f)
                matrix.postScale(-1f, 1f)
            }
            ExifInterface.ORIENTATION_TRANSVERSE -> {
                matrix.postRotate(270f)
                matrix.postScale(-1f, 1f)
            }
            else -> return bitmap
        }
        return try {
            Bitmap.createBitmap(bitmap, 0, 0, bitmap.width, bitmap.height, matrix, true)
        } catch (_: Throwable) {
            bitmap
        }
    }

    fun renderCroppedPreview(baseBitmap: Bitmap, cropRect: NormalizedCropRect): Bitmap {
        if (!cropRect.isCropped) return baseBitmap
        val px = cropRect.toPixelRect(baseBitmap.width, baseBitmap.height)
        val out = Bitmap.createBitmap(px.width, px.height, Bitmap.Config.ARGB_8888)
        val canvas = AndroidCanvas(out)
        val src = AndroidRect(px.left, px.top, px.right, px.bottom)
        val dst = AndroidRect(0, 0, px.width, px.height)
        val paint = AndroidPaint(AndroidPaint.ANTI_ALIAS_FLAG or AndroidPaint.FILTER_BITMAP_FLAG)
        canvas.drawBitmap(baseBitmap, src, dst, paint)
        return out
    }

    /**
     * Composites the cropped region and all quadratic-Bezier markup strokes into a new upright
     * [Bitmap] via native [android.graphics.Canvas]. Never mutates [baseBitmap].
     */
    fun renderFinalBitmap(
        baseBitmap: Bitmap,
        cropRect: NormalizedCropRect,
        strokes: List<EditorStroke>
    ): Bitmap {
        if (!cropRect.isCropped && strokes.isEmpty()) {
            return baseBitmap
        }
        val px = cropRect.toPixelRect(baseBitmap.width, baseBitmap.height)
        val out = Bitmap.createBitmap(px.width, px.height, Bitmap.Config.ARGB_8888)
        val canvas = AndroidCanvas(out)
        val bitmapPaint = AndroidPaint(AndroidPaint.ANTI_ALIAS_FLAG or AndroidPaint.FILTER_BITMAP_FLAG)
        canvas.drawBitmap(
            baseBitmap,
            AndroidRect(px.left, px.top, px.right, px.bottom),
            AndroidRect(0, 0, px.width, px.height),
            bitmapPaint
        )

        if (strokes.isNotEmpty()) {
            canvas.save()
            canvas.translate(-px.left.toFloat(), -px.top.toFloat())
            val strokePaint = AndroidPaint(AndroidPaint.ANTI_ALIAS_FLAG or AndroidPaint.DITHER_FLAG).apply {
                style = AndroidPaint.Style.STROKE
                strokeCap = AndroidPaint.Cap.ROUND
                strokeJoin = AndroidPaint.Join.ROUND
            }
            val dotPaint = AndroidPaint(AndroidPaint.ANTI_ALIAS_FLAG or AndroidPaint.DITHER_FLAG).apply {
                style = AndroidPaint.Style.FILL
            }
            val path = AndroidPath()
            for (stroke in strokes) {
                val pts = stroke.points
                if (pts.isEmpty()) continue
                val width = stroke.strokeWidthImagePx.coerceAtLeast(1f)
                if (pts.size == 1) {
                    dotPaint.color = stroke.colorArgb
                    canvas.drawCircle(pts[0].x, pts[0].y, width * 0.5f, dotPaint)
                } else {
                    strokePaint.color = stroke.colorArgb
                    strokePaint.strokeWidth = width
                    path.reset()
                    buildSmoothAndroidPath(pts, path)
                    canvas.drawPath(path, strokePaint)
                }
            }
            canvas.restore()
        }
        return out
    }

    private fun buildSmoothAndroidPath(points: List<EditorPoint>, outPath: AndroidPath) {
        val first = points[0]
        outPath.moveTo(first.x, first.y)
        if (points.size == 2) {
            outPath.lineTo(points[1].x, points[1].y)
            return
        }
        val firstMidX = (first.x + points[1].x) * 0.5f
        val firstMidY = (first.y + points[1].y) * 0.5f
        outPath.lineTo(firstMidX, firstMidY)
        for (i in 1 until points.lastIndex) {
            val curr = points[i]
            val next = points[i + 1]
            val midX = (curr.x + next.x) * 0.5f
            val midY = (curr.y + next.y) * 0.5f
            outPath.quadTo(curr.x, curr.y, midX, midY)
        }
        val last = points.last()
        outPath.lineTo(last.x, last.y)
    }
}

// ---------------------------------------------------------------------------
// Compose Full-Screen Quick Image Editor (Markup + Free-Form Crop)
// ---------------------------------------------------------------------------

private enum class QuickEditorMode {
    MARKUP,
    CROP
}

@Immutable
private data class QuickInkSwatch(
    val id: String,
    val color: Color,
    val argb: Int,
    val labelKey: String
)

private val QUICK_EDITOR_PRIMARY_BLUE = Color(0xFF3B82F6)
private const val QUICK_EDITOR_LIGHT_CANVAS_ARGB = 0xFFF2F2F7.toInt()

@Immutable
private data class QuickEditorPalette(
    val isDark: Boolean,
    val canvasBackground: Color,
    val cancelText: Color,
    val topCapsuleFill: Color,
    val topCapsuleBorder: Color,
    val toolbarIconActive: Color,
    val toolbarIconDisabled: Color,
    val toolbarResetIcon: Color,
    val toolbarDivider: Color,
    val imageBorder: Color,
    val bottomPillFill: Color,
    val bottomPillBorder: Color,
    val paletteDivider: Color,
    val swatchWhiteBorder: Color,
    val swatchColorBorder: Color,
    val swatchSelectedRing: Color,
    val widthDotSelectedWell: Color,
    val widthDotSelectedWhiteWell: Color,
    val widthDotUnselected: Color,
    val modeInactiveForeground: Color,
    val cropScrim: Color,
    val cropHandleColor: Color,
    val cropHandleHaloColor: Color
) {
    companion object {
        fun resolve(isDark: Boolean): QuickEditorPalette = if (isDark) {
            QuickEditorPalette(
                isDark = true,
                canvasBackground = Color.Black,
                cancelText = Color.White.copy(alpha = 0.9f),
                topCapsuleFill = Color.White.copy(alpha = 0.09f),
                topCapsuleBorder = Color.Transparent,
                toolbarIconActive = Color.White.copy(alpha = 0.95f),
                toolbarIconDisabled = Color.White.copy(alpha = 0.28f),
                toolbarResetIcon = Color.White.copy(alpha = 0.9f),
                toolbarDivider = Color.White.copy(alpha = 0.16f),
                imageBorder = Color.Transparent,
                bottomPillFill = Color.White.copy(alpha = 0.10f),
                bottomPillBorder = Color.White.copy(alpha = 0.12f),
                paletteDivider = Color.White.copy(alpha = 0.18f),
                swatchWhiteBorder = Color.White.copy(alpha = 0.6f),
                swatchColorBorder = Color.White.copy(alpha = 0.18f),
                swatchSelectedRing = Color.White,
                widthDotSelectedWell = Color.White.copy(alpha = 0.18f),
                widthDotSelectedWhiteWell = Color.White.copy(alpha = 0.18f),
                widthDotUnselected = Color.White.copy(alpha = 0.75f),
                modeInactiveForeground = Color.White.copy(alpha = 0.68f),
                cropScrim = Color.Black.copy(alpha = 0.60f),
                cropHandleColor = Color.White,
                cropHandleHaloColor = Color.Black.copy(alpha = 0.48f)
            )
        } else {
            QuickEditorPalette(
                isDark = false,
                canvasBackground = LightSystemGroupedBackground,
                cancelText = Color.Black.copy(alpha = 0.88f),
                topCapsuleFill = Color.White,
                topCapsuleBorder = Color.Black.copy(alpha = 0.08f),
                toolbarIconActive = Color.Black.copy(alpha = 0.85f),
                toolbarIconDisabled = Color.Black.copy(alpha = 0.22f),
                toolbarResetIcon = Color.Black.copy(alpha = 0.82f),
                toolbarDivider = Color.Black.copy(alpha = 0.12f),
                imageBorder = Color.Black.copy(alpha = 0.08f),
                bottomPillFill = Color.White,
                bottomPillBorder = Color.Black.copy(alpha = 0.08f),
                paletteDivider = Color.Black.copy(alpha = 0.12f),
                swatchWhiteBorder = Color.Black.copy(alpha = 0.26f),
                swatchColorBorder = Color.Black.copy(alpha = 0.10f),
                swatchSelectedRing = Color.Black.copy(alpha = 0.82f),
                widthDotSelectedWell = Color.Black.copy(alpha = 0.09f),
                widthDotSelectedWhiteWell = Color.Black.copy(alpha = 0.48f),
                widthDotUnselected = Color.Black.copy(alpha = 0.45f),
                modeInactiveForeground = Color.Black.copy(alpha = 0.62f),
                cropScrim = Color.Black.copy(alpha = 0.52f),
                cropHandleColor = Color(0xFF1C1C1E),
                cropHandleHaloColor = Color.White.copy(alpha = 0.90f)
            )
        }
    }
}

private val QUICK_EDITOR_SWATCHES = listOf(
    QuickInkSwatch("red", Color(0xFFEF4444), 0xFFEF4444.toInt(), "红色"),
    QuickInkSwatch("amber", Color(0xFFF59E0B), 0xFFF59E0B.toInt(), "琥珀黄"),
    QuickInkSwatch("blue", Color(0xFF3B82F6), 0xFF3B82F6.toInt(), "蓝色"),
    QuickInkSwatch("white", Color.White, 0xFFFFFFFF.toInt(), "白色")
)

private val QUICK_EDITOR_STROKE_WIDTHS_DP = listOf(3.5f, 6.5f, 11.5f)

/**
 * Custom crisp vector icon combining a crop frame with a diagonal markup pen (mirroring iOS
 * `pencil.tip.crop.circle`) so users immediately see that Edit supports both markup and cropping.
 */
internal val QuickEditCropBrushIcon: ImageVector by lazy {
    ImageVector.Builder(
        name = "QuickEditCropBrush",
        defaultWidth = 24.dp,
        defaultHeight = 24.dp,
        viewportWidth = 24f,
        viewportHeight = 24f
    ).apply {
        val white = SolidColor(Color.White)
        // Left vertical + bottom horizontal crop L-frame
        path(
            stroke = white,
            strokeLineWidth = 2.0f,
            strokeLineCap = StrokeCap.Round,
            strokeLineJoin = StrokeJoin.Round
        ) {
            moveTo(6f, 2.5f)
            lineTo(6f, 17f)
            quadTo(6f, 18f, 7f, 18f)
            lineTo(21.5f, 18f)
        }
        // Top-left crop tick
        path(
            stroke = white,
            strokeLineWidth = 2.0f,
            strokeLineCap = StrokeCap.Round
        ) {
            moveTo(2.5f, 6f)
            lineTo(11.5f, 6f)
        }
        // Bottom-right crop tick
        path(
            stroke = white,
            strokeLineWidth = 2.0f,
            strokeLineCap = StrokeCap.Round
        ) {
            moveTo(18f, 13.5f)
            lineTo(18f, 21.5f)
        }
        // Diagonal markup pencil body + tip
        path(fill = white) {
            moveTo(10.3f, 13.7f)
            lineTo(11.2f, 10.6f)
            lineTo(17.9f, 3.9f)
            lineTo(20.1f, 6.1f)
            lineTo(13.4f, 12.8f)
            close()
        }
        // Pencil eraser cap separated by clean visual gap
        path(fill = white) {
            moveTo(18.6f, 3.2f)
            lineTo(19.7f, 2.1f)
            lineTo(21.9f, 4.3f)
            lineTo(20.8f, 5.4f)
            close()
        }
    }.build()
}

private tailrec fun Context.findHostActivity(): Activity? = when (this) {
    is Activity -> this
    is ContextWrapper -> baseContext.findHostActivity()
    else -> null
}

/**
 * Configures a Jetpack Compose full-screen [Dialog] window so edge-to-edge rendering,
 * display cutouts, and light/dark system bar icons behave consistently across API 26–36 and OEM ROMs.
 */
@Composable
internal fun ConfigureFullScreenDarkDialogWindow(
    opaqueBlackBackground: Boolean = true,
    lightSystemBars: Boolean = false,
    opaqueBackgroundColor: Int = android.graphics.Color.BLACK
) {
    val view = LocalView.current
    DisposableEffect(view, opaqueBlackBackground, lightSystemBars, opaqueBackgroundColor) {
        val window = (view.parent as? DialogWindowProvider)?.window
        if (window != null) {
            if (opaqueBlackBackground && !lightSystemBars) {
                window.addFlags(WindowManager.LayoutParams.FLAG_DIM_BEHIND)
                window.setDimAmount(1f)
            } else {
                window.clearFlags(WindowManager.LayoutParams.FLAG_DIM_BEHIND)
                window.setDimAmount(0f)
            }
            window.addFlags(
                WindowManager.LayoutParams.FLAG_DRAWS_SYSTEM_BAR_BACKGROUNDS or
                    WindowManager.LayoutParams.FLAG_LAYOUT_IN_SCREEN
            )
            window.setGravity(Gravity.FILL)
            window.setLayout(
                WindowManager.LayoutParams.MATCH_PARENT,
                WindowManager.LayoutParams.MATCH_PARENT
            )
            window.setElevation(0f)
            (view.parent as? View)?.elevation = 0f
            window.setBackgroundDrawable(
                ColorDrawable(
                    if (opaqueBlackBackground) opaqueBackgroundColor
                    else android.graphics.Color.TRANSPARENT
                )
            )
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                window.attributes = window.attributes.apply {
                    layoutInDisplayCutoutMode =
                        WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_ALWAYS
                    fitInsetsTypes = 0
                    fitInsetsSides = 0
                }
            } else if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
                window.attributes = window.attributes.apply {
                    layoutInDisplayCutoutMode =
                        WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_SHORT_EDGES
                }
            }
            if (Build.VERSION.SDK_INT < Build.VERSION_CODES.VANILLA_ICE_CREAM) {
                @Suppress("DEPRECATION")
                window.statusBarColor = android.graphics.Color.TRANSPARENT
                @Suppress("DEPRECATION")
                window.navigationBarColor = android.graphics.Color.TRANSPARENT
            }
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                window.isStatusBarContrastEnforced = false
                window.isNavigationBarContrastEnforced = false
            }
            WindowCompat.setDecorFitsSystemWindows(window, false)
            WindowCompat.getInsetsController(window, view).apply {
                isAppearanceLightStatusBars = lightSystemBars
                isAppearanceLightNavigationBars = lightSystemBars
            }
            ViewCompat.requestApplyInsets(window.decorView)
        }
        onDispose {}
    }
}

/**
 * Computes resilient system-bar & cutout padding inside a Compose [Dialog], merging the Dialog's
 * own Compose [WindowInsets] with exact screen-coordinate overlap against the host Activity's
 * authoritative root insets so bottom toolbars never disappear behind 3-button or gesture nav bars.
 */
@Composable
internal fun rememberDialogSafeSystemBarsPadding(
    positionKey: Long = 0L
): PaddingValues {
    val context = LocalContext.current
    val view = LocalView.current
    val density = LocalDensity.current
    val layoutDirection = LocalLayoutDirection.current

    val composeSystemInsets = WindowInsets.systemBars.union(WindowInsets.displayCutout)
    val dialogInsetsPx = SafeEdgeInsetsPx(
        left = composeSystemInsets.getLeft(density, layoutDirection),
        top = composeSystemInsets.getTop(density),
        right = composeSystemInsets.getRight(density, layoutDirection),
        bottom = composeSystemInsets.getBottom(density)
    )

    var viewLayoutRevision by remember(view) { mutableIntStateOf(0) }
    DisposableEffect(view, context) {
        val lastScreenRect = IntArray(4) { Int.MIN_VALUE }
        val scratchLoc = IntArray(2)
        val syncScreenRect = {
            view.getLocationOnScreen(scratchLoc)
            val w = view.width
            val h = view.height
            if (scratchLoc[0] != lastScreenRect[0] ||
                scratchLoc[1] != lastScreenRect[1] ||
                w != lastScreenRect[2] ||
                h != lastScreenRect[3]
            ) {
                lastScreenRect[0] = scratchLoc[0]
                lastScreenRect[1] = scratchLoc[1]
                lastScreenRect[2] = w
                lastScreenRect[3] = h
                viewLayoutRevision += 1
            }
        }
        val listener = View.OnLayoutChangeListener { _, _, _, _, _, _, _, _, _ ->
            viewLayoutRevision += 1
        }
        val globalLayoutListener = ViewTreeObserver.OnGlobalLayoutListener {
            syncScreenRect()
        }
        view.addOnLayoutChangeListener(listener)
        val viewTreeObserver = view.viewTreeObserver
        viewTreeObserver.addOnGlobalLayoutListener(globalLayoutListener)
        val activityDecor = context.findHostActivity()?.window?.decorView
        activityDecor?.addOnLayoutChangeListener(listener)
        onDispose {
            view.removeOnLayoutChangeListener(listener)
            if (viewTreeObserver.isAlive) {
                viewTreeObserver.removeOnGlobalLayoutListener(globalLayoutListener)
            }
            activityDecor?.removeOnLayoutChangeListener(listener)
        }
    }

    val effectivePx = remember(dialogInsetsPx, viewLayoutRevision, positionKey, view, context) {
        val activityDecor = context.findHostActivity()?.window?.decorView
        val rootInsets = activityDecor?.let { ViewCompat.getRootWindowInsets(it) }
            ?.getInsets(WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.displayCutout())
        if (activityDecor == null || rootInsets == null || view.width <= 0 || view.height <= 0) {
            dialogInsetsPx
        } else {
            val viewLoc = IntArray(2)
            val actLoc = IntArray(2)
            view.getLocationOnScreen(viewLoc)
            activityDecor.getLocationOnScreen(actLoc)
            resolveEffectiveDialogInsetsPx(
                dialogInsets = dialogInsetsPx,
                viewLeft = viewLoc[0],
                viewTop = viewLoc[1],
                viewWidth = view.width,
                viewHeight = view.height,
                activityLeft = actLoc[0],
                activityTop = actLoc[1],
                activityWidth = activityDecor.width,
                activityHeight = activityDecor.height,
                activityInsets = SafeEdgeInsetsPx(
                    left = rootInsets.left,
                    top = rootInsets.top,
                    right = rootInsets.right,
                    bottom = rootInsets.bottom
                )
            )
        }
    }

    return with(density) {
        PaddingValues(
            start = if (layoutDirection == androidx.compose.ui.unit.LayoutDirection.Ltr) {
                effectivePx.left.toDp()
            } else {
                effectivePx.right.toDp()
            },
            top = effectivePx.top.toDp(),
            end = if (layoutDirection == androidx.compose.ui.unit.LayoutDirection.Ltr) {
                effectivePx.right.toDp()
            } else {
                effectivePx.left.toDp()
            },
            bottom = effectivePx.bottom.toDp()
        )
    }
}

/**
 * Presents [QuickImageEditorContent] inside a dedicated full-screen edge-to-edge [Dialog]
 * (used when launching from [AttachmentPickerSheet]).
 */
@Composable
internal fun QuickImageEditorDialog(
    bitmap: Bitmap,
    confirmTitle: String = "完成".loc,
    onCancel: () -> Unit,
    onComplete: (Bitmap) -> Unit
) {
    val isDark = AntigravityTheme.colors.isDark
    Dialog(
        onDismissRequest = onCancel,
        properties = DialogProperties(
            usePlatformDefaultWidth = false,
            decorFitsSystemWindows = false,
            dismissOnBackPress = true,
            dismissOnClickOutside = false
        )
    ) {
        ConfigureFullScreenDarkDialogWindow(
            opaqueBlackBackground = true,
            lightSystemBars = !isDark,
            opaqueBackgroundColor = if (isDark) android.graphics.Color.BLACK else QUICK_EDITOR_LIGHT_CANVAS_ARGB
        )
        QuickImageEditorContent(
            bitmap = bitmap,
            confirmTitle = confirmTitle,
            isDark = isDark,
            onCancel = onCancel,
            onComplete = onComplete
        )
    }
}

private fun Modifier.editorPillChrome(
    isDark: Boolean,
    fillColor: Color,
    borderColor: Color,
    elevationDp: androidx.compose.ui.unit.Dp,
    borderInDark: Boolean = true
): Modifier {
    val withShadow = if (isDark) {
        this
    } else {
        this.shadow(
            elevation = elevationDp,
            shape = CircleShape,
            ambientColor = Color.Black.copy(alpha = 0.12f),
            spotColor = Color.Black.copy(alpha = 0.12f)
        )
    }
    val clipped = withShadow.clip(CircleShape).background(fillColor)
    return if (!isDark || borderInDark) {
        clipped.border(0.6.dp, borderColor, CircleShape)
    } else {
        clipped
    }
}

private fun Modifier.editorStageFrameShadow(
    palette: QuickEditorPalette,
    includeLightBorder: Boolean
): Modifier {
    val shadowMod = this.shadow(
        elevation = if (palette.isDark) 14.dp else 8.dp,
        ambientColor = Color.Black.copy(alpha = if (palette.isDark) 0.45f else 0.18f),
        spotColor = Color.Black.copy(alpha = if (palette.isDark) 0.45f else 0.18f)
    )
    return if (includeLightBorder && !palette.isDark) {
        shadowMod.border(0.5.dp, palette.imageBorder)
    } else {
        shadowMod
    }
}

/**
 * Lightweight, native Android screenshot/photo quick editor built on Jetpack Compose Canvas
 * (quadratic-Bezier smoothed freehand markup) + free-form crop + native android.graphics.Canvas
 * compositing. Opens directly in red-pen markup mode without modifying original gallery assets.
 */
@OptIn(ExperimentalComposeUiApi::class)
@Composable
internal fun QuickImageEditorContent(
    bitmap: Bitmap,
    confirmTitle: String = "完成".loc,
    isDark: Boolean = AntigravityTheme.colors.isDark,
    onCancel: () -> Unit,
    onComplete: (Bitmap) -> Unit
) {
    val palette = remember(isDark) { QuickEditorPalette.resolve(isDark) }
    val haptic = rememberHaptic()
    val density = LocalDensity.current
    val coroutineScope = rememberCoroutineScope()

    val baseBitmap = remember(bitmap) {
        QuickImageEditorRenderer.normalizeBitmap(bitmap, QuickImageEditorRenderer.MAX_EDITOR_DIMENSION)
    }
    val baseImageBitmap = remember(baseBitmap) { baseBitmap.asImageBitmap() }

    var mode by remember(baseBitmap) { mutableStateOf(QuickEditorMode.MARKUP) }
    var cropRect by remember(baseBitmap) { mutableStateOf(NormalizedCropRect.FULL) }
    var croppedDisplayBitmap by remember(baseBitmap) { mutableStateOf(baseBitmap) }
    val croppedImageBitmap = remember(croppedDisplayBitmap) { croppedDisplayBitmap.asImageBitmap() }

    val editorHistory = remember(baseBitmap) { EditorHistory() }
    var historyVersion by remember(baseBitmap) { mutableIntStateOf(0) }
    val activeStrokePoints = remember(baseBitmap) { mutableStateListOf<EditorPoint>() }
    var activeStrokeColorArgb by remember(baseBitmap) { mutableIntStateOf(QUICK_EDITOR_SWATCHES[0].argb) }
    var activeStrokeWidthImagePx by remember(baseBitmap) { mutableStateOf(6.5f) }

    var selectedSwatchId by remember(baseBitmap) { mutableStateOf("red") }
    var selectedWidthIndex by remember(baseBitmap) { mutableIntStateOf(1) }
    var isDraggingCrop by remember(baseBitmap) { mutableStateOf(false) }
    var isExporting by remember(baseBitmap) { mutableStateOf(false) }
    val rootView = LocalView.current
    val screenLocScratch = remember(rootView) { IntArray(2) }
    var rootPositionKey by remember { mutableStateOf(0L) }
    val safeSystemPadding = rememberDialogSafeSystemBarsPadding(positionKey = rootPositionKey)

    // Reference historyVersion so Compose recomposes when undo/redo/commit mutates editorHistory
    val committedStrokes = remember(historyVersion, baseBitmap) { editorHistory.current.strokes }
    val canUndo = remember(historyVersion, baseBitmap) { editorHistory.canUndo }
    val canRedo = remember(historyVersion, baseBitmap) { editorHistory.canRedo }
    val hasModifications = cropRect.isCropped || committedStrokes.isNotEmpty()

    val selectedSwatch = QUICK_EDITOR_SWATCHES.firstOrNull { it.id == selectedSwatchId } ?: QUICK_EDITOR_SWATCHES[0]
    val selectedStrokeWidthPx = with(density) {
        QUICK_EDITOR_STROKE_WIDTHS_DP[selectedWidthIndex.coerceIn(0, QUICK_EDITOR_STROKE_WIDTHS_DP.lastIndex)].dp.toPx()
    }

    val cropPixelRect = remember(baseBitmap, cropRect) {
        cropRect.toPixelRect(baseBitmap.width, baseBitmap.height)
    }

    // Keep Markup preview bitmap aligned off-main whenever mode or cropRect changes (including undo/redo/reset)
    LaunchedEffect(baseBitmap, mode, cropRect) {
        if (mode == QuickEditorMode.MARKUP) {
            croppedDisplayBitmap = withContext(Dispatchers.Default) {
                QuickImageEditorRenderer.renderCroppedPreview(baseBitmap, cropRect)
            }
        }
    }

    BackHandler(enabled = !isExporting) {
        onCancel()
    }

    fun switchMode(target: QuickEditorMode) {
        if (mode == target || isDraggingCrop || isExporting) return
        haptic.light()
        mode = target
    }

    fun performUndo() {
        if (!canUndo || isDraggingCrop || isExporting) return
        haptic.light()
        val restored = editorHistory.undo() ?: return
        cropRect = restored.cropRect
        historyVersion += 1
    }

    fun performRedo() {
        if (!canRedo || isDraggingCrop || isExporting) return
        haptic.light()
        val restored = editorHistory.redo() ?: return
        cropRect = restored.cropRect
        historyVersion += 1
    }

    fun resetAllEdits() {
        if (!hasModifications || isDraggingCrop || isExporting) return
        haptic.light()
        cropRect = NormalizedCropRect.FULL
        croppedDisplayBitmap = baseBitmap
        if (editorHistory.hasModifications) {
            editorHistory.commit(EditorHistorySnapshot())
            historyVersion += 1
        }
    }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(palette.canvasBackground)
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
            }
            .clickable(
                interactionSource = remember { MutableInteractionSource() },
                indication = null,
                onClick = {}
            )
    ) {
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(safeSystemPadding)
        ) {
            // Top bar: Cancel | Undo / Redo / Reset | Confirm
            QuickImageEditorTopBar(
                palette = palette,
                confirmTitle = confirmTitle,
                canUndo = canUndo,
                canRedo = canRedo,
                hasModifications = hasModifications,
                isExporting = isExporting,
                isDraggingCrop = isDraggingCrop,
                onCancel = {
                    haptic.light()
                    onCancel()
                },
                onUndo = ::performUndo,
                onRedo = ::performRedo,
                onReset = ::resetAllEdits,
                onConfirm = {
                    if (isExporting || isDraggingCrop) return@QuickImageEditorTopBar
                    haptic.medium()
                    isExporting = true
                    val finalCrop = cropRect
                    val finalStrokes = committedStrokes
                    coroutineScope.launch {
                        val rendered = withContext(Dispatchers.Default) {
                            QuickImageEditorRenderer.renderFinalBitmap(
                                baseBitmap = baseBitmap,
                                cropRect = finalCrop,
                                strokes = finalStrokes
                            )
                        }
                        isExporting = false
                        onComplete(rendered)
                    }
                }
            )

            // Center Editor Stage
            BoxWithConstraints(
                modifier = Modifier
                    .weight(1f)
                    .fillMaxWidth()
            ) {
                val stageWidthPx = constraints.maxWidth.toFloat().coerceAtLeast(1f)
                val stageHeightPx = constraints.maxHeight.toFloat().coerceAtLeast(1f)
                // Extra horizontal clearance in Crop mode avoids edge-back gesture zones on Android phones
                val horizontalInsetPx = with(density) { (if (mode == QuickEditorMode.CROP) 28.dp else 10.dp).toPx() }
                val verticalInsetPx = with(density) { (if (mode == QuickEditorMode.CROP) 24.dp else 10.dp).toPx() }
                val availableW = (stageWidthPx - horizontalInsetPx * 2f).coerceAtLeast(1f)
                val availableH = (stageHeightPx - verticalInsetPx * 2f).coerceAtLeast(1f)

                if (mode == QuickEditorMode.MARKUP) {
                    val displaySize = QuickImageEditorGeometry.aspectFitSize(
                        contentWidth = cropPixelRect.width.toFloat(),
                        contentHeight = cropPixelRect.height.toFloat(),
                        containerWidth = availableW,
                        containerHeight = availableH
                    )
                    val displayWdp = with(density) { displaySize.width.toDp() }
                    val displayHdp = with(density) { displaySize.height.toDp() }

                    val latestCropPixelRect by rememberUpdatedState(cropPixelRect)
                    val latestDisplayWidthPx by rememberUpdatedState(displaySize.width)
                    val latestDisplayHeightPx by rememberUpdatedState(displaySize.height)
                    val latestSwatchArgb by rememberUpdatedState(selectedSwatch.argb)
                    val latestStrokeWidthPx by rememberUpdatedState(selectedStrokeWidthPx)
                    val latestIsExporting by rememberUpdatedState(isExporting)

                    Box(
                        modifier = Modifier
                            .align(Alignment.Center)
                            .size(width = displayWdp, height = displayHdp)
                            .editorStageFrameShadow(palette, includeLightBorder = true)
                            .clipToBounds()
                    ) {
                        Image(
                            bitmap = croppedImageBitmap,
                            contentDescription = null,
                            contentScale = ContentScale.FillBounds,
                            modifier = Modifier.fillMaxSize()
                        )

                        Canvas(
                            modifier = Modifier
                                .fillMaxSize()
                                .pointerInput(baseBitmap) {
                                    awaitEachGesture {
                                        val down = awaitFirstDown(requireUnconsumed = false)
                                        if (latestIsExporting) return@awaitEachGesture
                                        down.consume()

                                        val activePointerId: PointerId = down.id
                                        val currentCrop = latestCropPixelRect
                                        val canvasW = latestDisplayWidthPx.coerceAtLeast(1f)
                                        val canvasH = latestDisplayHeightPx.coerceAtLeast(1f)
                                        val scale = QuickImageEditorGeometry.canvasScale(currentCrop, canvasW)
                                        val strokeWidthImagePx = (latestStrokeWidthPx / scale.coerceAtLeast(0.01f))
                                            .coerceAtLeast(1f)
                                        val colorArgb = latestSwatchArgb

                                        fun clampToCanvas(pos: Offset): Offset = Offset(
                                            x = pos.x.coerceIn(0f, canvasW),
                                            y = pos.y.coerceIn(0f, canvasH)
                                        )

                                        activeStrokeColorArgb = colorArgb
                                        activeStrokeWidthImagePx = strokeWidthImagePx
                                        activeStrokePoints.clear()

                                        var lastCanvasPos = clampToCanvas(down.position)
                                        activeStrokePoints.add(
                                            QuickImageEditorGeometry.canvasToImage(lastCanvasPos, currentCrop, canvasW)
                                        )

                                        var cancelled = false
                                        while (true) {
                                            val event = awaitPointerEvent()
                                            val change = event.changes.firstOrNull { it.id == activePointerId }
                                            if (change == null) {
                                                break
                                            }
                                            if (!change.pressed) {
                                                change.consume()
                                                break
                                            }
                                            // Consume batched 120Hz/240Hz historical touch samples first for silky curves
                                            for (hist in change.historical) {
                                                val hPos = clampToCanvas(hist.position)
                                                if (hypot(hPos.x - lastCanvasPos.x, hPos.y - lastCanvasPos.y) >= 1.5f) {
                                                    lastCanvasPos = hPos
                                                    activeStrokePoints.add(
                                                        QuickImageEditorGeometry.canvasToImage(hPos, currentCrop, canvasW)
                                                    )
                                                }
                                            }
                                            val curPos = clampToCanvas(change.position)
                                            if (hypot(curPos.x - lastCanvasPos.x, curPos.y - lastCanvasPos.y) >= 1.5f) {
                                                lastCanvasPos = curPos
                                                activeStrokePoints.add(
                                                    QuickImageEditorGeometry.canvasToImage(curPos, currentCrop, canvasW)
                                                )
                                            }
                                            change.consume()
                                            // If a second finger touches down mid-stroke, finish gracefully rather than jumping
                                            if (event.changes.count { it.pressed } > 1) {
                                                cancelled = false
                                                break
                                            }
                                        }

                                        if (!cancelled && activeStrokePoints.isNotEmpty()) {
                                            val finished = EditorStroke(
                                                points = activeStrokePoints.toList(),
                                                colorArgb = colorArgb,
                                                strokeWidthImagePx = strokeWidthImagePx
                                            )
                                            activeStrokePoints.clear()
                                            editorHistory.commitStrokes(editorHistory.current.strokes + finished)
                                            historyVersion += 1
                                        } else {
                                            activeStrokePoints.clear()
                                        }
                                    }
                                }
                        ) {
                            val scale = QuickImageEditorGeometry.canvasScale(cropPixelRect, size.width)
                            for (stroke in committedStrokes) {
                                drawSmoothEditorStroke(stroke, cropPixelRect, size.width, scale)
                            }
                            if (activeStrokePoints.isNotEmpty()) {
                                drawSmoothEditorStroke(
                                    stroke = EditorStroke(
                                        points = activeStrokePoints,
                                        colorArgb = activeStrokeColorArgb,
                                        strokeWidthImagePx = activeStrokeWidthImagePx
                                    ),
                                    cropPixelRect = cropPixelRect,
                                    canvasWidth = size.width,
                                    scale = scale
                                )
                            }
                        }
                    }
                } else {
                    // Crop Mode: full base image + live drawing overlay + free-form crop handles
                    val fullDisplaySize = QuickImageEditorGeometry.aspectFitSize(
                        contentWidth = baseBitmap.width.toFloat(),
                        contentHeight = baseBitmap.height.toFloat(),
                        containerWidth = availableW,
                        containerHeight = availableH
                    )
                    val imageLeft = (stageWidthPx - fullDisplaySize.width) * 0.5f
                    val imageTop = (stageHeightPx - fullDisplaySize.height) * 0.5f
                    val imageFrame = Rect(
                        offset = Offset(imageLeft, imageTop),
                        size = fullDisplaySize
                    )
                    val fullPixelRect = PixelCropRect(0, 0, baseBitmap.width, baseBitmap.height)
                    val fullWdp = with(density) { fullDisplaySize.width.toDp() }
                    val fullHdp = with(density) { fullDisplaySize.height.toDp() }

                    Box(modifier = Modifier.fillMaxSize()) {
                        Box(
                            modifier = Modifier
                                .offset { IntOffset(imageLeft.roundToInt(), imageTop.roundToInt()) }
                                .size(width = fullWdp, height = fullHdp)
                                .editorStageFrameShadow(palette, includeLightBorder = false)
                                .clipToBounds()
                        ) {
                            Image(
                                bitmap = baseImageBitmap,
                                contentDescription = null,
                                contentScale = ContentScale.FillBounds,
                                modifier = Modifier.fillMaxSize()
                            )
                            if (committedStrokes.isNotEmpty()) {
                                Canvas(modifier = Modifier.fillMaxSize()) {
                                    val scale = QuickImageEditorGeometry.canvasScale(fullPixelRect, size.width)
                                    for (stroke in committedStrokes) {
                                        drawSmoothEditorStroke(stroke, fullPixelRect, size.width, scale)
                                    }
                                }
                            }
                        }

                        FreeCropOverlay(
                            imageFrame = imageFrame,
                            cropRect = cropRect,
                            isDragging = isDraggingCrop,
                            scrimColor = palette.cropScrim,
                            handleColor = palette.cropHandleColor,
                            handleHaloColor = palette.cropHandleHaloColor,
                            onCropRectChange = { cropRect = it },
                            onCropDragFinished = { finalRect ->
                                if (editorHistory.commitCrop(finalRect)) {
                                    historyVersion += 1
                                }
                            },
                            onDraggingChange = { dragging ->
                                if (dragging && !isDraggingCrop) {
                                    haptic.light()
                                }
                                isDraggingCrop = dragging
                            }
                        )
                    }
                }
            }

            // Bottom Controls: Color/Width strip (Markup only) + Mode toggle pill
            QuickImageEditorBottomControls(
                palette = palette,
                mode = mode,
                selectedSwatch = selectedSwatch,
                selectedSwatchId = selectedSwatchId,
                selectedWidthIndex = selectedWidthIndex,
                onSelectSwatch = { id ->
                    haptic.light()
                    selectedSwatchId = id
                },
                onSelectWidthIndex = { idx ->
                    haptic.light()
                    selectedWidthIndex = idx
                },
                onSwitchMode = ::switchMode
            )
        }
    }
}

@Composable
private fun QuickImageEditorTopBar(
    palette: QuickEditorPalette,
    confirmTitle: String,
    canUndo: Boolean,
    canRedo: Boolean,
    hasModifications: Boolean,
    isExporting: Boolean,
    isDraggingCrop: Boolean,
    onCancel: () -> Unit,
    onUndo: () -> Unit,
    onRedo: () -> Unit,
    onReset: () -> Unit,
    onConfirm: () -> Unit
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        Box(
            modifier = Modifier
                .clip(RoundedCornerShape(10.dp))
                .clickable(enabled = !isExporting, onClick = onCancel)
                .padding(horizontal = 8.dp, vertical = 7.dp),
            contentAlignment = Alignment.Center
        ) {
            Text(
                text = "取消".loc,
                color = palette.cancelText,
                fontSize = 16.sp,
                fontWeight = FontWeight.Medium,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
        }

        Spacer(modifier = Modifier.weight(1f))

        // Compact Undo / Redo / Reset capsule
        Row(
            modifier = Modifier
                .editorPillChrome(
                    isDark = palette.isDark,
                    fillColor = palette.topCapsuleFill,
                    borderColor = palette.topCapsuleBorder,
                    elevationDp = 4.dp,
                    borderInDark = false
                )
                .padding(horizontal = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(2.dp)
        ) {
            Box(
                modifier = Modifier
                    .size(34.dp)
                    .clip(CircleShape)
                    .clickable(enabled = canUndo && !isExporting && !isDraggingCrop, role = Role.Button, onClick = onUndo),
                contentAlignment = Alignment.Center
            ) {
                Icon(
                    imageVector = Icons.AutoMirrored.Filled.Undo,
                    contentDescription = "撤销上一步".loc,
                    tint = if (canUndo) palette.toolbarIconActive else palette.toolbarIconDisabled,
                    modifier = Modifier.size(18.dp)
                )
            }

            Box(
                modifier = Modifier
                    .size(34.dp)
                    .clip(CircleShape)
                    .clickable(enabled = canRedo && !isExporting && !isDraggingCrop, role = Role.Button, onClick = onRedo),
                contentAlignment = Alignment.Center
            ) {
                Icon(
                    imageVector = Icons.AutoMirrored.Filled.Redo,
                    contentDescription = "重做".loc,
                    tint = if (canRedo) palette.toolbarIconActive else palette.toolbarIconDisabled,
                    modifier = Modifier.size(18.dp)
                )
            }

            AnimatedVisibility(
                visible = hasModifications,
                enter = fadeIn() + scaleIn(initialScale = 0.85f),
                exit = fadeOut() + scaleOut(targetScale = 0.85f)
            ) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Box(
                        modifier = Modifier
                            .padding(horizontal = 2.dp)
                            .width(1.dp)
                            .height(16.dp)
                            .background(palette.toolbarDivider)
                    )
                    Box(
                        modifier = Modifier
                            .size(34.dp)
                            .clip(CircleShape)
                            .clickable(enabled = !isExporting && !isDraggingCrop, role = Role.Button, onClick = onReset),
                        contentAlignment = Alignment.Center
                    ) {
                        Icon(
                            imageVector = Icons.Default.RestartAlt,
                            contentDescription = "还原".loc,
                            tint = palette.toolbarResetIcon,
                            modifier = Modifier.size(18.dp)
                        )
                    }
                }
            }
        }

        Spacer(modifier = Modifier.weight(1f))

        // Confirm pill
        Box(
            modifier = Modifier
                .clip(CircleShape)
                .background(QUICK_EDITOR_PRIMARY_BLUE)
                .clickable(enabled = !isExporting && !isDraggingCrop, role = Role.Button, onClick = onConfirm)
                .padding(horizontal = 16.dp, vertical = 8.dp),
            contentAlignment = Alignment.Center
        ) {
            if (isExporting) {
                CircularProgressIndicator(
                    modifier = Modifier.size(16.dp),
                    color = Color.White,
                    strokeWidth = 2.dp
                )
            } else {
                Text(
                    text = confirmTitle,
                    color = Color.White,
                    fontSize = 15.sp,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }
        }
    }
}

@Composable
private fun QuickImageEditorBottomControls(
    palette: QuickEditorPalette,
    mode: QuickEditorMode,
    selectedSwatch: QuickInkSwatch,
    selectedSwatchId: String,
    selectedWidthIndex: Int,
    onSelectSwatch: (String) -> Unit,
    onSelectWidthIndex: (Int) -> Unit,
    onSwitchMode: (QuickEditorMode) -> Unit
) {
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp, vertical = 12.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(12.dp)
    ) {
        AnimatedVisibility(
            visible = mode == QuickEditorMode.MARKUP,
            enter = fadeIn() + slideInVertically { it / 3 },
            exit = fadeOut() + slideOutVertically { it / 3 }
        ) {
            Row(
                modifier = Modifier
                    .editorPillChrome(
                        isDark = palette.isDark,
                        fillColor = palette.bottomPillFill,
                        borderColor = palette.bottomPillBorder,
                        elevationDp = 5.dp,
                        borderInDark = true
                    )
                    .padding(horizontal = 14.dp, vertical = 7.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(14.dp)
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(11.dp)
                ) {
                    QUICK_EDITOR_SWATCHES.forEach { swatch ->
                        val isSelected = swatch.id == selectedSwatchId
                        Box(
                            modifier = Modifier
                                .size(32.dp)
                                .clip(CircleShape)
                                .semantics { contentDescription = swatch.labelKey.loc }
                                .clickable(role = Role.Button) {
                                    onSelectSwatch(swatch.id)
                                },
                            contentAlignment = Alignment.Center
                        ) {
                            Box(
                                modifier = Modifier
                                    .size(24.dp)
                                    .clip(CircleShape)
                                    .background(swatch.color)
                                    .border(
                                        width = 1.dp,
                                        color = if (swatch.id == "white") {
                                            palette.swatchWhiteBorder
                                        } else {
                                            palette.swatchColorBorder
                                        },
                                        shape = CircleShape
                                    )
                            )
                            if (isSelected) {
                                Box(
                                    modifier = Modifier
                                        .size(31.dp)
                                        .border(2.2.dp, palette.swatchSelectedRing, CircleShape)
                                )
                            }
                        }
                    }
                }

                Box(
                    modifier = Modifier
                        .width(1.dp)
                        .height(20.dp)
                        .background(palette.paletteDivider)
                )

                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    val selectedWellColor = if (selectedSwatch.id == "white") {
                        palette.widthDotSelectedWhiteWell
                    } else {
                        palette.widthDotSelectedWell
                    }
                    QUICK_EDITOR_STROKE_WIDTHS_DP.indices.forEach { idx ->
                        val isSelected = idx == selectedWidthIndex
                        val dotSize = when (idx) {
                            0 -> 6.dp
                            1 -> 10.dp
                            else -> 14.dp
                        }
                        Box(
                            modifier = Modifier
                                .size(28.dp)
                                .clip(CircleShape)
                                .background(if (isSelected) selectedWellColor else Color.Transparent)
                                .semantics { contentDescription = "画笔粗细".loc }
                                .clickable(role = Role.Button) {
                                    onSelectWidthIndex(idx)
                                },
                            contentAlignment = Alignment.Center
                        ) {
                            Box(
                                modifier = Modifier
                                    .size(dotSize)
                                    .clip(CircleShape)
                                    .background(if (isSelected) selectedSwatch.color else palette.widthDotUnselected)
                            )
                        }
                    }
                }
            }
        }

        // Mode Switcher: Markup vs Crop
        Row(
            modifier = Modifier
                .editorPillChrome(
                    isDark = palette.isDark,
                    fillColor = palette.bottomPillFill,
                    borderColor = palette.bottomPillBorder,
                    elevationDp = 5.dp,
                    borderInDark = true
                )
                .padding(4.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            EditorModeTabButton(
                title = "标记".loc,
                icon = Icons.Default.Draw,
                isActive = mode == QuickEditorMode.MARKUP,
                inactiveColor = palette.modeInactiveForeground,
                onClick = { onSwitchMode(QuickEditorMode.MARKUP) }
            )
            EditorModeTabButton(
                title = "裁剪".loc,
                icon = Icons.Default.Crop,
                isActive = mode == QuickEditorMode.CROP,
                inactiveColor = palette.modeInactiveForeground,
                onClick = { onSwitchMode(QuickEditorMode.CROP) }
            )
        }
    }
}

@Composable
private fun EditorModeTabButton(
    title: String,
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    isActive: Boolean,
    inactiveColor: Color,
    onClick: () -> Unit
) {
    Row(
        modifier = Modifier
            .clip(CircleShape)
            .background(if (isActive) QUICK_EDITOR_PRIMARY_BLUE else Color.Transparent)
            .clickable(role = Role.Tab, onClick = onClick)
            .padding(horizontal = 18.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(6.dp)
    ) {
        Icon(
            imageVector = icon,
            contentDescription = null,
            tint = if (isActive) Color.White else inactiveColor,
            modifier = Modifier.size(16.dp)
        )
        Text(
            text = title,
            color = if (isActive) Color.White else inactiveColor,
            fontSize = 14.5.sp,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1,
            softWrap = false,
            overflow = TextOverflow.Ellipsis
        )
    }
}

private fun DrawScope.drawSmoothEditorStroke(
    stroke: EditorStroke,
    cropPixelRect: PixelCropRect,
    canvasWidth: Float,
    scale: Float
) {
    val pts = stroke.points
    if (pts.isEmpty()) return
    val color = Color(stroke.colorArgb)
    val displayWidth = (stroke.strokeWidthImagePx * scale).coerceAtLeast(1f)
    if (pts.size == 1) {
        val center = QuickImageEditorGeometry.imageToCanvas(pts[0], cropPixelRect, canvasWidth)
        drawCircle(color = color, radius = displayWidth * 0.5f, center = center)
        return
    }
    val path = Path()
    val p0 = QuickImageEditorGeometry.imageToCanvas(pts[0], cropPixelRect, canvasWidth)
    path.moveTo(p0.x, p0.y)
    if (pts.size == 2) {
        val p1 = QuickImageEditorGeometry.imageToCanvas(pts[1], cropPixelRect, canvasWidth)
        path.lineTo(p1.x, p1.y)
    } else {
        val p1 = QuickImageEditorGeometry.imageToCanvas(pts[1], cropPixelRect, canvasWidth)
        path.lineTo((p0.x + p1.x) * 0.5f, (p0.y + p1.y) * 0.5f)
        for (i in 1 until pts.lastIndex) {
            val curr = QuickImageEditorGeometry.imageToCanvas(pts[i], cropPixelRect, canvasWidth)
            val next = QuickImageEditorGeometry.imageToCanvas(pts[i + 1], cropPixelRect, canvasWidth)
            path.quadraticTo(
                curr.x,
                curr.y,
                (curr.x + next.x) * 0.5f,
                (curr.y + next.y) * 0.5f
            )
        }
        val last = QuickImageEditorGeometry.imageToCanvas(pts.last(), cropPixelRect, canvasWidth)
        path.lineTo(last.x, last.y)
    }
    drawPath(
        path = path,
        color = color,
        style = Stroke(
            width = displayWidth,
            cap = StrokeCap.Round,
            join = StrokeJoin.Round
        )
    )
}

@Composable
private fun FreeCropOverlay(
    imageFrame: Rect,
    cropRect: NormalizedCropRect,
    isDragging: Boolean,
    scrimColor: Color,
    handleColor: Color,
    handleHaloColor: Color,
    onCropRectChange: (NormalizedCropRect) -> Unit,
    onCropDragFinished: (NormalizedCropRect) -> Unit,
    onDraggingChange: (Boolean) -> Unit
) {
    val density = LocalDensity.current
    val cornerRadiusPx = with(density) { 34.dp.toPx() }
    val edgeMarginPx = with(density) { 26.dp.toPx() }
    val minBoxPx = with(density) { 52.dp.toPx() }
    val cornerArmMaxPx = with(density) { 22.dp.toPx() }
    val handleStrokePx = with(density) { 3.5.dp.toPx() }
    val handleShadowStrokePx = with(density) { 5.8.dp.toPx() }
    val borderStrokePx = with(density) { 1.dp.toPx() }
    val borderShadowStrokePx = with(density) { 2.4.dp.toPx() }
    val gridStrokePx = with(density) { 0.75.dp.toPx() }
    val gridShadowStrokePx = with(density) { 1.75.dp.toPx() }
    val minTickSpanPx = with(density) { 76.dp.toPx() }
    val exclusionHalfBandPx = with(density) { 32.dp.toPx() }

    val latestImageFrame by rememberUpdatedState(imageFrame)
    val latestCropRect by rememberUpdatedState(cropRect)
    val latestOnCropRectChange by rememberUpdatedState(onCropRectChange)
    val latestOnCropDragFinished by rememberUpdatedState(onCropDragFinished)
    val latestOnDraggingChange by rememberUpdatedState(onDraggingChange)

    val activeBoxTop = imageFrame.top + cropRect.top * imageFrame.height
    val activeBoxBottom = imageFrame.top + cropRect.bottom * imageFrame.height
    val activeBoxMidY = (activeBoxTop + activeBoxBottom) * 0.5f

    Canvas(
        modifier = Modifier
            .fillMaxSize()
            // Protect top/mid/bottom crop handle bands (3 * 64dp = 192dp <= Android's 200dp/edge cap)
            // so dragging left/right crop handles never triggers the system edge-back gesture.
            .systemGestureExclusion { coords ->
                val w = coords.size.width.toFloat()
                val h = coords.size.height.toFloat()
                Rect(
                    left = 0f,
                    top = (activeBoxTop - exclusionHalfBandPx).coerceIn(0f, h),
                    right = w,
                    bottom = (activeBoxTop + exclusionHalfBandPx).coerceIn(0f, h)
                )
            }
            .systemGestureExclusion { coords ->
                val w = coords.size.width.toFloat()
                val h = coords.size.height.toFloat()
                Rect(
                    left = 0f,
                    top = (activeBoxMidY - exclusionHalfBandPx).coerceIn(0f, h),
                    right = w,
                    bottom = (activeBoxMidY + exclusionHalfBandPx).coerceIn(0f, h)
                )
            }
            .systemGestureExclusion { coords ->
                val w = coords.size.width.toFloat()
                val h = coords.size.height.toFloat()
                Rect(
                    left = 0f,
                    top = (activeBoxBottom - exclusionHalfBandPx).coerceIn(0f, h),
                    right = w,
                    bottom = (activeBoxBottom + exclusionHalfBandPx).coerceIn(0f, h)
                )
            }
            .pointerInput(Unit) {
                awaitEachGesture {
                    val down = awaitFirstDown(requireUnconsumed = false)
                    val frame = latestImageFrame
                    val startCrop = latestCropRect
                    val boxLeft = frame.left + startCrop.left * frame.width
                    val boxTop = frame.top + startCrop.top * frame.height
                    val boxW = startCrop.width * frame.width
                    val boxH = startCrop.height * frame.height

                    val handle = QuickImageEditorGeometry.hitTestCropHandle(
                        pointX = down.position.x,
                        pointY = down.position.y,
                        boxLeft = boxLeft,
                        boxTop = boxTop,
                        boxWidth = boxW,
                        boxHeight = boxH,
                        cornerRadius = cornerRadiusPx,
                        edgeMargin = edgeMarginPx
                    ) ?: return@awaitEachGesture

                    down.consume()
                    latestOnDraggingChange(true)
                    val startPos = down.position
                    val pointerId = down.id
                    var finalCrop = startCrop

                    try {
                        while (true) {
                            val event = awaitPointerEvent()
                            val change = event.changes.firstOrNull { it.id == pointerId } ?: break
                            if (!change.pressed) {
                                change.consume()
                                break
                            }
                            // Finish gracefully if a second finger touches down mid-drag
                            if (event.changes.count { it.pressed } > 1) {
                                break
                            }
                            val dx = change.position.x - startPos.x
                            val dy = change.position.y - startPos.y
                            val next = QuickImageEditorGeometry.applyCropDrag(
                                start = startCrop,
                                handle = handle,
                                deltaX = dx,
                                deltaY = dy,
                                imageFrameWidth = frame.width,
                                imageFrameHeight = frame.height,
                                minBoxPx = minBoxPx
                            )
                            finalCrop = next
                            latestOnCropRectChange(next)
                            change.consume()
                        }
                    } finally {
                        latestOnDraggingChange(false)
                        latestOnCropDragFinished(finalCrop)
                    }
                }
            }
    ) {
        val box = Rect(
            left = imageFrame.left + cropRect.left * imageFrame.width,
            top = imageFrame.top + cropRect.top * imageFrame.height,
            right = imageFrame.left + cropRect.right * imageFrame.width,
            bottom = imageFrame.top + cropRect.bottom * imageFrame.height
        )

        // Dimmed backdrop outside active crop cutout (EvenOdd rule)
        val dimPath = Path().apply {
            fillType = PathFillType.EvenOdd
            addRect(imageFrame)
            addRect(box)
        }
        drawPath(path = dimPath, color = scrimColor)

        // Rule-of-thirds gridlines with subtle dark contrast halo for pure-white screenshots
        val thirdW = box.width / 3f
        val thirdH = box.height / 3f
        val gridShadowColor = Color.Black.copy(alpha = if (isDragging) 0.24f else 0.12f)
        val gridColor = Color.White.copy(alpha = if (isDragging) 0.48f else 0.22f)
        for (i in 1..2) {
            val gx = box.left + thirdW * i
            drawLine(gridShadowColor, Offset(gx, box.top), Offset(gx, box.bottom), strokeWidth = gridShadowStrokePx)
            drawLine(gridColor, Offset(gx, box.top), Offset(gx, box.bottom), strokeWidth = gridStrokePx)
            val gy = box.top + thirdH * i
            drawLine(gridShadowColor, Offset(box.left, gy), Offset(box.right, gy), strokeWidth = gridShadowStrokePx)
            drawLine(gridColor, Offset(box.left, gy), Offset(box.right, gy), strokeWidth = gridStrokePx)
        }

        // Crisp outer border with dark contrast backing (matches iOS legibility on light backgrounds)
        drawRect(
            color = Color.Black.copy(alpha = 0.42f),
            topLeft = box.topLeft,
            size = box.size,
            style = Stroke(width = borderShadowStrokePx)
        )
        drawRect(
            color = Color.White.copy(alpha = 0.94f),
            topLeft = box.topLeft,
            size = box.size,
            style = Stroke(width = borderStrokePx)
        )

        // 4 corner L-brackets + 4 centered edge ticks
        val cornerArm = min(cornerArmMaxPx, min(box.width, box.height) * 0.35f)
        val edgeTick = min(cornerArmMaxPx, min(box.width, box.height) * 0.28f)
        val pad = 0.5f
        val minX = box.left - pad
        val maxX = box.right + pad
        val minY = box.top - pad
        val maxY = box.bottom + pad

        val handlesPath = Path().apply {
            // Top-left L
            moveTo(minX, minY + cornerArm)
            lineTo(minX, minY)
            lineTo(minX + cornerArm, minY)
            // Top-right L
            moveTo(maxX - cornerArm, minY)
            lineTo(maxX, minY)
            lineTo(maxX, minY + cornerArm)
            // Bottom-left L
            moveTo(minX, maxY - cornerArm)
            lineTo(minX, maxY)
            lineTo(minX + cornerArm, maxY)
            // Bottom-right L
            moveTo(maxX - cornerArm, maxY)
            lineTo(maxX, maxY)
            lineTo(maxX, maxY - cornerArm)

            if (box.width > minTickSpanPx) {
                val midX = (minX + maxX) * 0.5f
                moveTo(midX - edgeTick * 0.5f, minY)
                lineTo(midX + edgeTick * 0.5f, minY)
                moveTo(midX - edgeTick * 0.5f, maxY)
                lineTo(midX + edgeTick * 0.5f, maxY)
            }
            if (box.height > minTickSpanPx) {
                val midY = (minY + maxY) * 0.5f
                moveTo(minX, midY - edgeTick * 0.5f)
                lineTo(minX, midY + edgeTick * 0.5f)
                moveTo(maxX, midY - edgeTick * 0.5f)
                lineTo(maxX, midY + edgeTick * 0.5f)
            }
        }
        // Contrast halo backing underneath handles (matches iOS QuickImageEditorView)
        drawPath(
            path = handlesPath,
            color = handleHaloColor,
            style = Stroke(
                width = handleShadowStrokePx,
                cap = StrokeCap.Square,
                join = StrokeJoin.Miter
            )
        )
        drawPath(
            path = handlesPath,
            color = handleColor,
            style = Stroke(
                width = handleStrokePx,
                cap = StrokeCap.Square,
                join = StrokeJoin.Miter
            )
        )
    }
}
