package com.antigravity.mobile.ui.util

import android.graphics.Bitmap
import android.graphics.BitmapFactory
import com.antigravity.mobile.data.service.DiagnosticLogStore

/**
 * Defensive bitmap decoding and Canvas/GPU texture guards to prevent
 * OutOfMemoryError and "Canvas: trying to draw too large bitmap" crashes
 * when opening high-resolution or ultra-tall mobile screenshots.
 */
object ImageDecodeSafety {
    const val DEFAULT_PREVIEW_MAX_DIM = 2048
    const val FALLBACK_THUMB_MAX_DIM = 1440
    private const val MAX_SAFE_TEXTURE_DIM = 4096
    private const val MAX_SAFE_BYTE_COUNT = 24 * 1024 * 1024 // 24 MiB

    fun isBitmapSafeToDraw(bitmap: Bitmap?): Boolean {
        if (bitmap == null || bitmap.isRecycled) return false
        val w = bitmap.width
        val h = bitmap.height
        if (w <= 0 || h <= 0) return false
        if (w > MAX_SAFE_TEXTURE_DIM || h > MAX_SAFE_TEXTURE_DIM) return false
        return try {
            bitmap.byteCount <= MAX_SAFE_BYTE_COUNT
        } catch (_: Throwable) {
            false
        }
    }

    fun safeDecodeBitmapBytes(
        bytes: ByteArray?,
        maxDimension: Int = DEFAULT_PREVIEW_MAX_DIM
    ): Bitmap? {
        if (bytes == null || bytes.isEmpty()) return null
        val targetMax = maxDimension.coerceIn(256, MAX_SAFE_TEXTURE_DIM)
        return try {
            val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
            BitmapFactory.decodeByteArray(bytes, 0, bytes.size, bounds)
            val srcW = bounds.outWidth
            val srcH = bounds.outHeight
            if (srcW <= 0 || srcH <= 0) return null

            var sampleSize = 1
            val maxDim = maxOf(srcW, srcH)
            while ((maxDim / sampleSize) > targetMax) {
                sampleSize *= 2
            }

            val opts = BitmapFactory.Options().apply {
                inSampleSize = sampleSize
                inPreferredConfig = Bitmap.Config.ARGB_8888
            }
            val decoded = try {
                BitmapFactory.decodeByteArray(bytes, 0, bytes.size, opts)
            } catch (oom: OutOfMemoryError) {
                DiagnosticLogStore.recordError("ImageDecode", "OOM decoding ${srcW}x${srcH} sample=$sampleSize, retrying RGB_565", oom)
                val retryOpts = BitmapFactory.Options().apply {
                    inSampleSize = sampleSize * 2
                    inPreferredConfig = Bitmap.Config.RGB_565
                }
                BitmapFactory.decodeByteArray(bytes, 0, bytes.size, retryOpts)
            }

            if (decoded == null) return null
            val safe = ensureWithinDisplayLimits(decoded, targetMax)
            if (safe !== decoded && !decoded.isRecycled) {
                runCatching { decoded.recycle() }
            }
            safe
        } catch (t: Throwable) {
            DiagnosticLogStore.recordError("ImageDecode", "safeDecodeBitmapBytes failed (len=${bytes.size})", t)
            null
        }
    }

    fun ensureSafeDisplayBitmap(
        bitmap: Bitmap?,
        fallbackBytes: ByteArray? = null,
        maxDimension: Int = DEFAULT_PREVIEW_MAX_DIM
    ): Bitmap? {
        if (isBitmapSafeToDraw(bitmap)) return bitmap
        if (bitmap != null && !bitmap.isRecycled && bitmap.width > 0 && bitmap.height > 0) {
            val scaled = ensureWithinDisplayLimits(bitmap, maxDimension)
            if (isBitmapSafeToDraw(scaled)) return scaled
        }
        return safeDecodeBitmapBytes(fallbackBytes, maxDimension)
    }

    private fun ensureWithinDisplayLimits(bitmap: Bitmap, maxDimension: Int): Bitmap? {
        if (bitmap.isRecycled || bitmap.width <= 0 || bitmap.height <= 0) return null
        val targetMax = maxDimension.coerceIn(256, MAX_SAFE_TEXTURE_DIM)
        val maxSide = maxOf(bitmap.width, bitmap.height)
        val byteCount = try { bitmap.byteCount } catch (_: Throwable) { Int.MAX_VALUE }
        if (maxSide <= targetMax && byteCount <= MAX_SAFE_BYTE_COUNT) {
            return bitmap
        }
        return try {
            val dimRatio = targetMax.toFloat() / maxSide.toFloat()
            val byteRatio = if (byteCount > MAX_SAFE_BYTE_COUNT) {
                kotlin.math.sqrt(MAX_SAFE_BYTE_COUNT.toDouble() / byteCount.toDouble()).toFloat()
            } else {
                1f
            }
            val ratio = minOf(dimRatio, byteRatio).coerceAtMost(1f)
            val targetW = (bitmap.width * ratio).toInt().coerceAtLeast(1)
            val targetH = (bitmap.height * ratio).toInt().coerceAtLeast(1)
            if (targetW == bitmap.width && targetH == bitmap.height) {
                if (isBitmapSafeToDraw(bitmap)) bitmap else null
            } else {
                Bitmap.createScaledBitmap(bitmap, targetW, targetH, true)
            }
        } catch (t: Throwable) {
            DiagnosticLogStore.recordError(
                "ImageDecode",
                "createScaledBitmap failed (${bitmap.width}x${bitmap.height})",
                t
            )
            if (isBitmapSafeToDraw(bitmap)) bitmap else null
        }
    }
}
