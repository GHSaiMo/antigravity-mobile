package com.antigravity.mobile.data.service

import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.ImageDecoder
import android.net.Uri
import android.os.Build
import com.google.zxing.BarcodeFormat
import com.google.zxing.BinaryBitmap
import com.google.zxing.DecodeHintType
import com.google.zxing.LuminanceSource
import com.google.zxing.RGBLuminanceSource
import com.google.zxing.common.GlobalHistogramBinarizer
import com.google.zxing.common.HybridBinarizer
import com.google.zxing.multi.qrcode.QRCodeMultiReader
import com.google.zxing.qrcode.QRCodeReader
import java.util.EnumMap
import kotlin.math.max
import kotlin.math.min
import kotlin.math.roundToInt

/**
 * Outcome of decoding QR codes from a static gallery photo or screenshot.
 */
sealed class QrImageDecodeOutcome {
    /** One or more QR code payloads were decoded; pairing-like URIs are ordered first. */
    data class Detected(val payloads: List<String>) : QrImageDecodeOutcome()
    /** The image loaded cleanly, but no QR code was detected inside it. */
    data object NoQrCodeFound : QrImageDecodeOutcome()
    /** The URI/stream could not be decoded into a valid image. */
    data object UnreadableImage : QrImageDecodeOutcome()
}

/**
 * Pure ZXing-based QR decoder for static images & screenshots.
 *
 * Designed for real-world terminal screenshots:
 * - Safe bounded bitmap loading (`ARGB_8888`, never `Bitmap.Config.HARDWARE`)
 * - Multi-scale downsampling (`1600 / 1000 / 640`)
 * - Normal + inverted luminance passes for dark-mode terminal screenshots
 * - Contrast-stretched grayscale fallback for low-contrast terminal themes
 * - Overlapping tile crops for tall/wide phone screenshots where the QR is small
 * - Multi-QR detection prioritizing valid Multigravity pairing URIs
 */
object QrBitmapDecoder {
    private const val MAX_DECODE_EDGE = 2400
    private val MULTI_SCALE_EDGES = intArrayOf(1600, 1000, 640)
    private val PAIRING_PREFIXES = listOf("agy://pair?", "multigravity://pair?", "antigravity://pair?")

    fun decodeUri(context: Context, uri: Uri): QrImageDecodeOutcome {
        val bitmap = loadSoftwareBitmap(context, uri) ?: return QrImageDecodeOutcome.UnreadableImage
        return try {
            decodeBitmap(bitmap)
        } finally {
            if (!bitmap.isRecycled) {
                bitmap.recycle()
            }
        }
    }

    fun decodeBitmap(bitmap: Bitmap): QrImageDecodeOutcome {
        if (bitmap.isRecycled || bitmap.width < 8 || bitmap.height < 8) {
            return QrImageDecodeOutcome.UnreadableImage
        }
        val softwareBitmap = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O && bitmap.config == Bitmap.Config.HARDWARE) {
            bitmap.copy(Bitmap.Config.ARGB_8888, false) ?: return QrImageDecodeOutcome.UnreadableImage
        } else {
            bitmap
        }
        return try {
            val width = softwareBitmap.width
            val height = softwareBitmap.height
            val pixels = IntArray(width * height)
            softwareBitmap.getPixels(pixels, 0, width, 0, 0, width, height)
            decodePixels(pixels, width, height)
        } catch (_: Throwable) {
            QrImageDecodeOutcome.UnreadableImage
        } finally {
            if (softwareBitmap !== bitmap && !softwareBitmap.isRecycled) {
                softwareBitmap.recycle()
            }
        }
    }

    /**
     * Pure JVM pixel decoding entrypoint (used both on-device and in JVM unit tests).
     */
    internal fun decodePixels(pixels: IntArray, width: Int, height: Int): QrImageDecodeOutcome {
        if (width < 8 || height < 8 || pixels.size < width * height) {
            return QrImageDecodeOutcome.UnreadableImage
        }

        val candidates = ArrayList<String>()
        val seen = LinkedHashSet<String>()

        fun collect(found: List<String>): Boolean {
            for (raw in found) {
                val trimmed = raw.trim()
                if (trimmed.isEmpty()) continue
                if (seen.add(trimmed)) {
                    candidates.add(trimmed)
                    if (containsPairingScheme(trimmed)) {
                        return true
                    }
                }
            }
            return false
        }

        val maxDim = max(width, height)

        // Pass 1: Original scale (if already <= 1600) plus multi-scale downsamples.
        val scales = ArrayList<Pair<Int, Int>>()
        if (maxDim <= 1600) {
            scales.add(width to height)
        }
        for (edge in MULTI_SCALE_EDGES) {
            if (maxDim > edge) {
                val ratio = edge.toFloat() / maxDim.toFloat()
                val sw = max(8, (width * ratio).roundToInt())
                val sh = max(8, (height * ratio).roundToInt())
                if (scales.none { it.first == sw && it.second == sh }) {
                    scales.add(sw to sh)
                }
            }
        }
        if (scales.isEmpty()) {
            scales.add(width to height)
        }

        for ((sw, sh) in scales) {
            val scaled = if (sw == width && sh == height) pixels else downsampleNearest(pixels, width, height, sw, sh)
            if (collect(decodeLuminancePasses(RGBLuminanceSource(sw, sh, scaled)))) {
                return QrImageDecodeOutcome.Detected(prioritizePairingPayloads(candidates))
            }
        }

        // Pass 2: Contrast-stretched monochrome for low-contrast dark terminal themes (e.g. Dracula/Nord/Solarized).
        val (boostW, boostH) = scales.first()
        val boostBase = if (boostW == width && boostH == height) {
            pixels
        } else {
            downsampleNearest(pixels, width, height, boostW, boostH)
        }
        val boosted = contrastStretchPixels(boostBase)
        if (collect(decodeLuminancePasses(RGBLuminanceSource(boostW, boostH, boosted)))) {
            return QrImageDecodeOutcome.Detected(prioritizePairingPayloads(candidates))
        }

        // Pass 3: Overlapping tiles along the longer axis for tall/wide screenshots with small QR codes.
        val shorter = max(1, min(width, height))
        if (maxDim.toFloat() / shorter.toFloat() >= 1.45f || maxDim >= 1200) {
            for (rect in overlappingTiles(width, height)) {
                val cropPixels = cropPixels(pixels, width, rect.left, rect.top, rect.width, rect.height)
                val cropMax = max(rect.width, rect.height)
                val targetW: Int
                val targetH: Int
                val tilePixels: IntArray
                if (cropMax > 1200) {
                    val r = 1200f / cropMax.toFloat()
                    targetW = max(8, (rect.width * r).roundToInt())
                    targetH = max(8, (rect.height * r).roundToInt())
                    tilePixels = downsampleNearest(cropPixels, rect.width, rect.height, targetW, targetH)
                } else {
                    targetW = rect.width
                    targetH = rect.height
                    tilePixels = cropPixels
                }
                if (collect(decodeLuminancePasses(RGBLuminanceSource(targetW, targetH, tilePixels)))) {
                    return QrImageDecodeOutcome.Detected(prioritizePairingPayloads(candidates))
                }
                val boostedTile = contrastStretchPixels(tilePixels)
                if (collect(decodeLuminancePasses(RGBLuminanceSource(targetW, targetH, boostedTile)))) {
                    return QrImageDecodeOutcome.Detected(prioritizePairingPayloads(candidates))
                }
            }
        }

        if (candidates.isEmpty()) {
            return QrImageDecodeOutcome.NoQrCodeFound
        }
        return QrImageDecodeOutcome.Detected(prioritizePairingPayloads(candidates))
    }

    internal fun containsPairingScheme(payload: String): Boolean {
        val lower = payload.lowercase()
        return PAIRING_PREFIXES.any { lower.contains(it) }
    }

    internal fun prioritizePairingPayloads(payloads: List<String>): List<String> {
        val pairing = payloads.filter { containsPairingScheme(it) }
        val others = payloads.filterNot { containsPairingScheme(it) }
        return pairing + others
    }

    private fun decodeLuminancePasses(source: LuminanceSource): List<String> {
        val hints = EnumMap<DecodeHintType, Any>(DecodeHintType::class.java).apply {
            put(DecodeHintType.TRY_HARDER, true)
            put(DecodeHintType.POSSIBLE_FORMATS, listOf(BarcodeFormat.QR_CODE))
            put(DecodeHintType.ALSO_INVERTED, true)
            put(DecodeHintType.CHARACTER_SET, "UTF-8")
        }
        val multiReader = QRCodeMultiReader()
        val singleReader = QRCodeReader()
        val found = ArrayList<String>()

        fun tryBitmap(binaryBitmap: BinaryBitmap) {
            try {
                val results = multiReader.decodeMultiple(binaryBitmap, hints)
                for (res in results) {
                    res.text?.takeIf { it.isNotBlank() }?.let { found.add(it) }
                }
            } catch (_: Throwable) {
                // Fall through to single reader below
            } finally {
                multiReader.reset()
            }
            if (found.any { containsPairingScheme(it) }) return
            try {
                val res = singleReader.decode(binaryBitmap, hints)
                res.text?.takeIf { it.isNotBlank() }?.let { found.add(it) }
            } catch (_: Throwable) {
                // Not found in this binarization pass
            } finally {
                singleReader.reset()
            }
        }

        // Normal polarity
        tryBitmap(BinaryBitmap(HybridBinarizer(source)))
        if (found.any { containsPairingScheme(it) }) return found

        tryBitmap(BinaryBitmap(GlobalHistogramBinarizer(source)))
        if (found.any { containsPairingScheme(it) }) return found

        // Explicit inverted polarity (guarantees dark-mode terminal screenshots decode reliably)
        val inverted = source.invert()
        tryBitmap(BinaryBitmap(HybridBinarizer(inverted)))
        if (found.any { containsPairingScheme(it) }) return found

        tryBitmap(BinaryBitmap(GlobalHistogramBinarizer(inverted)))
        return found
    }

    private data class TileRect(val left: Int, val top: Int, val width: Int, val height: Int)

    private fun overlappingTiles(width: Int, height: Int): List<TileRect> {
        val offsets = floatArrayOf(0.0f, 0.225f, 0.45f)
        val fraction = 0.55f
        return if (height >= width) {
            val tileH = max(8, (height * fraction).toInt())
            offsets.map { offset ->
                val top = (height * offset).toInt().coerceIn(0, max(0, height - 8))
                val h = min(tileH, height - top)
                TileRect(0, top, width, h)
            }
        } else {
            val tileW = max(8, (width * fraction).toInt())
            offsets.map { offset ->
                val left = (width * offset).toInt().coerceIn(0, max(0, width - 8))
                val w = min(tileW, width - left)
                TileRect(left, 0, w, height)
            }
        }
    }

    private fun cropPixels(
        src: IntArray,
        srcWidth: Int,
        left: Int,
        top: Int,
        cropWidth: Int,
        cropHeight: Int
    ): IntArray {
        val out = IntArray(cropWidth * cropHeight)
        for (row in 0 until cropHeight) {
            System.arraycopy(src, (top + row) * srcWidth + left, out, row * cropWidth, cropWidth)
        }
        return out
    }

    private fun downsampleNearest(
        src: IntArray,
        srcW: Int,
        srcH: Int,
        dstW: Int,
        dstH: Int
    ): IntArray {
        val dst = IntArray(dstW * dstH)
        val xRatio = srcW.toFloat() / dstW.toFloat()
        val yRatio = srcH.toFloat() / dstH.toFloat()
        for (y in 0 until dstH) {
            val sy = min(srcH - 1, (y * yRatio).toInt())
            val srcRow = sy * srcW
            val dstRow = y * dstW
            for (x in 0 until dstW) {
                val sx = min(srcW - 1, (x * xRatio).toInt())
                dst[dstRow + x] = src[srcRow + sx]
            }
        }
        return dst
    }

    private fun contrastStretchPixels(src: IntArray): IntArray {
        var minLum = 255
        var maxLum = 0
        val lums = IntArray(src.size)
        for (i in src.indices) {
            val px = src[i]
            val r = (px ushr 16) and 0xFF
            val g = (px ushr 8) and 0xFF
            val b = px and 0xFF
            val lum = (77 * r + 150 * g + 29 * b) ushr 8
            lums[i] = lum
            if (lum < minLum) minLum = lum
            if (lum > maxLum) maxLum = lum
        }
        val span = max(1, maxLum - minLum)
        val out = IntArray(src.size)
        for (i in lums.indices) {
            val v = (((lums[i] - minLum) * 255) / span).coerceIn(0, 255)
            out[i] = (0xFF shl 24) or (v shl 16) or (v shl 8) or v
        }
        return out
    }

    private fun loadSoftwareBitmap(context: Context, uri: Uri): Bitmap? {
        val resolver = context.contentResolver

        // Prefer ImageDecoder on API 28+ with explicit software allocator & bounded target size
        // (handles EXIF orientation, HEIF/HEIC, WebP, PNG, JPEG consistently).
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
            try {
                val source = ImageDecoder.createSource(resolver, uri)
                return ImageDecoder.decodeBitmap(source) { decoder, info, _ ->
                    decoder.allocator = ImageDecoder.ALLOCATOR_SOFTWARE
                    val w = info.size.width
                    val h = info.size.height
                    val longest = max(w, h)
                    if (longest > MAX_DECODE_EDGE) {
                        val scale = MAX_DECODE_EDGE.toFloat() / longest.toFloat()
                        decoder.setTargetSize(
                            max(8, (w * scale).roundToInt()),
                            max(8, (h * scale).roundToInt())
                        )
                    }
                }
            } catch (_: Throwable) {
                // Fall back to BitmapFactory below
            }
        }

        return try {
            val boundsOpts = BitmapFactory.Options().apply { inJustDecodeBounds = true }
            resolver.openInputStream(uri)?.use { stream ->
                BitmapFactory.decodeStream(stream, null, boundsOpts)
            }
            if (boundsOpts.outWidth <= 0 || boundsOpts.outHeight <= 0) {
                return null
            }
            var sampleSize = 1
            var longest = max(boundsOpts.outWidth, boundsOpts.outHeight)
            while (longest / sampleSize > MAX_DECODE_EDGE) {
                sampleSize *= 2
            }
            val decodeOpts = BitmapFactory.Options().apply {
                inSampleSize = sampleSize
                inPreferredConfig = Bitmap.Config.ARGB_8888
            }
            resolver.openInputStream(uri)?.use { stream ->
                BitmapFactory.decodeStream(stream, null, decodeOpts)
            }
        } catch (_: Throwable) {
            null
        }
    }
}
