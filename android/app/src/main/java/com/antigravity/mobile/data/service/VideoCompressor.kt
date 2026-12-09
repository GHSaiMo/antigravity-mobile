package com.antigravity.mobile.data.service

import android.content.Context
import android.media.MediaMetadataRetriever
import android.net.Uri
import androidx.annotation.OptIn
import androidx.media3.common.Effect
import androidx.media3.common.MediaItem
import androidx.media3.common.MimeTypes
import androidx.media3.common.util.UnstableApi
import androidx.media3.effect.Presentation
import androidx.media3.transformer.Composition
import androidx.media3.transformer.DefaultEncoderFactory
import androidx.media3.transformer.EditedMediaItem
import androidx.media3.transformer.Effects
import androidx.media3.transformer.ExportException
import androidx.media3.transformer.ExportResult
import androidx.media3.transformer.ProgressHolder
import androidx.media3.transformer.Transformer
import androidx.media3.transformer.VideoEncoderSettings
import com.antigravity.mobile.ui.util.loc
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withContext
import java.io.File
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException

/**
 * Hardware-accelerated MP4 (H.264 + AAC) video compressor powered by AndroidX Media3 Transformer.
 * Computes a target video bitrate from the video's duration and the active channel's size cap
 * (64 MB on relay, 200 MB on direct connection), scaling resolution down when needed.
 */
object VideoCompressor {

    private const val AUDIO_BUDGET_BPS = 128_000L
    private const val MIN_VIDEO_BPS = 350_000
    private const val MAX_VIDEO_BPS = 8_000_000

    private data class VideoProbe(
        val durationMs: Long,
        val displayWidth: Int,
        val displayHeight: Int
    ) {
        val shortSidePx: Int
            get() = if (displayWidth > 0 && displayHeight > 0) minOf(displayWidth, displayHeight) else 0
    }

    private fun probeVideo(context: Context, sourceUri: Uri): VideoProbe {
        val retriever = MediaMetadataRetriever()
        return try {
            retriever.setDataSource(context, sourceUri)
            val durationMs = retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_DURATION)
                ?.toLongOrNull()?.coerceAtLeast(1_000L) ?: 30_000L
            val rawW = retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_VIDEO_WIDTH)
                ?.toIntOrNull() ?: 0
            val rawH = retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_VIDEO_HEIGHT)
                ?.toIntOrNull() ?: 0
            val rotation = retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_VIDEO_ROTATION)
                ?.toIntOrNull() ?: 0
            val swapped = (rotation % 180) != 0
            val dispW = if (swapped) rawH else rawW
            val dispH = if (swapped) rawW else rawH
            VideoProbe(durationMs = durationMs, displayWidth = dispW, displayHeight = dispH)
        } catch (_: Exception) {
            VideoProbe(durationMs = 30_000L, displayWidth = 0, displayHeight = 0)
        } finally {
            runCatching { retriever.release() }
        }
    }

    /**
     * Compresses [sourceUri] into [outputFile] aiming to fit safely within [maxAllowedBytes].
     * Calls [onProgress] with 0f..0.99f as transcoding runs; cleans up [outputFile] on failure/cancel.
     */
    @OptIn(UnstableApi::class)
    suspend fun compressToFit(
        context: Context,
        sourceUri: Uri,
        outputFile: File,
        maxAllowedBytes: Long,
        onProgress: (Float) -> Unit = {}
    ): File {
        val probe = withContext(Dispatchers.IO) { probeVideo(context, sourceUri) }
        val durationSec = (probe.durationMs / 1000.0).coerceAtLeast(1.0)

        // Reserve ~12% headroom for MP4 container overhead & VBR spikes.
        val firstBudgetBytes = (maxAllowedBytes * 0.88).toLong().coerceAtLeast(1L * 1024 * 1024)
        val firstBitrate = computeVideoBitrate(firstBudgetBytes, durationSec)
        val firstHeight = chooseTargetHeight(probe, firstBitrate)

        try {
            runTransformPass(
                context = context,
                sourceUri = sourceUri,
                outputFile = outputFile,
                targetVideoBps = firstBitrate,
                targetHeight = firstHeight,
                onProgress = onProgress
            )
            if (outputFile.exists() && outputFile.length() in 1L..maxAllowedBytes) {
                return outputFile
            }

            // If VBR overshoot still pushed the file slightly over the cap, retry once with tighter budget + 480p.
            val overSize = outputFile.length()
            outputFile.delete()
            if (overSize > maxAllowedBytes) {
                val ratio = (maxAllowedBytes.toDouble() * 0.82 / overSize.toDouble()).coerceIn(0.25, 0.80)
                val secondBitrate = (firstBitrate * ratio).toInt().coerceIn(MIN_VIDEO_BPS, MAX_VIDEO_BPS)
                val secondHeight = computeHeightForShortSide(probe, 480)
                runTransformPass(
                    context = context,
                    sourceUri = sourceUri,
                    outputFile = outputFile,
                    targetVideoBps = secondBitrate,
                    targetHeight = secondHeight,
                    onProgress = onProgress
                )
                if (outputFile.exists() && outputFile.length() in 1L..maxAllowedBytes) {
                    return outputFile
                }
            }

            val finalSizeMB = outputFile.length() / (1024.0 * 1024.0)
            val capMB = maxAllowedBytes / (1024L * 1024L)
            outputFile.delete()
            throw IllegalStateException(
                "压缩后仍超过 %1\$dMB 上限（约 %2\$.1fMB），请裁剪视频时长后再试".loc(capMB, finalSizeMB)
            )
        } catch (ce: CancellationException) {
            runCatching { outputFile.delete() }
            throw ce
        } catch (t: Throwable) {
            runCatching { outputFile.delete() }
            throw t
        }
    }

    private fun computeVideoBitrate(targetBytes: Long, durationSec: Double): Int {
        val totalBps = ((targetBytes * 8.0) / durationSec).toLong()
        val videoBps = (totalBps - AUDIO_BUDGET_BPS).coerceIn(MIN_VIDEO_BPS.toLong(), MAX_VIDEO_BPS.toLong())
        return videoBps.toInt()
    }

    private fun chooseTargetHeight(probe: VideoProbe, targetVideoBps: Int): Int? {
        val desiredShortSide = when {
            targetVideoBps < 900_000 -> 480
            targetVideoBps < 2_200_000 -> 720
            else -> 1080
        }
        return computeHeightForShortSide(probe, desiredShortSide)
    }

    private fun computeHeightForShortSide(probe: VideoProbe, desiredShortSide: Int): Int? {
        val srcShort = probe.shortSidePx
        if (srcShort <= 0) return desiredShortSide
        if (srcShort <= desiredShortSide) return null
        val scale = desiredShortSide.toDouble() / srcShort.toDouble()
        val scaledH = (probe.displayHeight * scale).toInt()
        val evenH = (scaledH and 1.inv()).coerceAtLeast(240)
        return evenH
    }

    @OptIn(UnstableApi::class)
    private suspend fun runTransformPass(
        context: Context,
        sourceUri: Uri,
        outputFile: File,
        targetVideoBps: Int,
        targetHeight: Int?,
        onProgress: (Float) -> Unit
    ) = withContext(Dispatchers.Main.immediate) {
        outputFile.parentFile?.mkdirs()
        if (outputFile.exists()) outputFile.delete()

        coroutineScope {
            suspendCancellableCoroutine<Unit> { cont ->
                val videoEffects: List<Effect> = if (targetHeight != null) {
                    listOf(Presentation.createForHeight(targetHeight))
                } else {
                    emptyList()
                }
                val editedItem = EditedMediaItem.Builder(MediaItem.fromUri(sourceUri))
                    .setEffects(Effects(emptyList(), videoEffects))
                    .build()

                val encoderSettings = VideoEncoderSettings.Builder()
                    .setBitrate(targetVideoBps)
                    .build()
                val encoderFactory = DefaultEncoderFactory.Builder(context.applicationContext)
                    .setRequestedVideoEncoderSettings(encoderSettings)
                    .build()

                var progressJob: kotlinx.coroutines.Job? = null
                val listener = object : Transformer.Listener {
                    override fun onCompleted(composition: Composition, exportResult: ExportResult) {
                        progressJob?.cancel()
                        if (cont.isActive) {
                            onProgress(0.99f)
                            cont.resume(Unit)
                        }
                    }

                    override fun onError(
                        composition: Composition,
                        exportResult: ExportResult,
                        exportException: ExportException
                    ) {
                        progressJob?.cancel()
                        if (cont.isActive) {
                            cont.resumeWithException(exportException)
                        }
                    }
                }

                val transformer = Transformer.Builder(context.applicationContext)
                    .setVideoMimeType(MimeTypes.VIDEO_H264)
                    .setAudioMimeType(MimeTypes.AUDIO_AAC)
                    .setEncoderFactory(encoderFactory)
                    .addListener(listener)
                    .build()

                cont.invokeOnCancellation {
                    progressJob?.cancel()
                    val cancelBlock = {
                        runCatching { transformer.cancel() }
                        runCatching { outputFile.delete() }
                    }
                    if (android.os.Looper.myLooper() == android.os.Looper.getMainLooper()) {
                        cancelBlock()
                    } else {
                        android.os.Handler(android.os.Looper.getMainLooper()).post {
                            cancelBlock()
                        }
                    }
                }

                try {
                    transformer.start(editedItem, outputFile.absolutePath)
                    progressJob = launch(Dispatchers.Main.immediate) {
                        val holder = ProgressHolder()
                        var lastEmitted = -1
                        while (isActive && cont.isActive) {
                            val state = runCatching { transformer.getProgress(holder) }
                                .getOrDefault(Transformer.PROGRESS_STATE_NOT_STARTED)
                            if (state == Transformer.PROGRESS_STATE_AVAILABLE) {
                                val pct = holder.progress.coerceIn(0, 99)
                                if (pct > lastEmitted) {
                                    lastEmitted = pct
                                    onProgress(pct / 100f)
                                }
                            }
                            delay(150L)
                        }
                    }
                } catch (t: Throwable) {
                    progressJob?.cancel()
                    if (cont.isActive) {
                        cont.resumeWithException(t)
                    }
                }
            }
        }
    }

    /** Replaces the extension with `.mp4` for compressed output display names. */
    fun compressedDisplayName(originalName: String): String {
        val base = originalName.substringBeforeLast('.', originalName).ifBlank { "video" }
        return "$base.mp4"
    }
}
