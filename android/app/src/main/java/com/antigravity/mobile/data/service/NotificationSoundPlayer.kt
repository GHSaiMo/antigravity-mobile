package com.antigravity.mobile.data.service

import android.content.ContentResolver
import android.content.Context
import android.media.AudioAttributes
import android.media.MediaPlayer
import android.media.Ringtone
import android.media.RingtoneManager
import android.net.Uri
import android.util.Log
import com.antigravity.mobile.R
import java.util.Locale

/**
 * In-app preview player for notification alert sounds (Settings -> 通知提示音).
 * Also holds static R.raw.* mappings so release builds with `isShrinkResources = true`
 * always retain all bundled OGG notification sound assets.
 */
class NotificationSoundPlayer {
    private val lock = Any()
    private var activeMediaPlayer: MediaPlayer? = null
    private var activeRingtone: Ringtone? = null

    fun preview(context: Context, soundId: String) {
        val appCtx = context.applicationContext
        val clean = soundId.trim().lowercase(Locale.ROOT)
            .removeSuffix(".caf")
            .removeSuffix(".ogg")
            .removeSuffix(".wav")
            .removeSuffix(".mp3")

        stop()

        if (clean.isEmpty() || clean == "silence" || clean == "none" || clean == "silent") {
            return
        }

        if (clean == NotificationSoundOption.SOUND_DEFAULT) {
            previewUri(appCtx, RingtoneManager.getDefaultUri(RingtoneManager.TYPE_NOTIFICATION))
            return
        }

        val resolvedSoundId = if (clean == "failure") "suspense" else clean
        val uri = rawSoundUri(appCtx, resolvedSoundId) ?: return
        var createdPlayer: MediaPlayer? = null
        try {
            val mp = MediaPlayer().also { createdPlayer = it }.apply {
                setAudioAttributes(
                    AudioAttributes.Builder()
                        .setUsage(AudioAttributes.USAGE_NOTIFICATION)
                        .setContentType(AudioAttributes.CONTENT_TYPE_SONIFICATION)
                        .build()
                )
                setDataSource(appCtx, uri)
                setOnCompletionListener { player ->
                    releasePlayerIfMatching(player)
                }
                setOnErrorListener { player, _, _ ->
                    releasePlayerIfMatching(player)
                    true
                }
                prepare()
            }
            synchronized(lock) {
                activeMediaPlayer = mp
            }
            mp.start()
        } catch (e: Exception) {
            Log.w(TAG, "Failed to preview raw sound '$resolvedSoundId': ${e.message}")
            val orphaned = createdPlayer?.takeIf { candidate ->
                synchronized(lock) { activeMediaPlayer !== candidate }
            }
            if (orphaned != null) {
                runCatching { orphaned.release() }
            }
            stop()
        }
    }

    fun previewUri(context: Context, uri: Uri?) {
        val targetUri = uri ?: return
        val appCtx = context.applicationContext
        stop()
        try {
            val ringtone = RingtoneManager.getRingtone(appCtx, targetUri) ?: return
            ringtone.audioAttributes = AudioAttributes.Builder()
                .setUsage(AudioAttributes.USAGE_NOTIFICATION)
                .setContentType(AudioAttributes.CONTENT_TYPE_SONIFICATION)
                .build()
            synchronized(lock) {
                activeRingtone = ringtone
            }
            ringtone.play()
        } catch (e: Exception) {
            Log.w(TAG, "Failed to preview notification sound URI '$targetUri': ${e.message}")
        }
    }

    fun stop() {
        val mpToRelease: MediaPlayer?
        val ringtoneToStop: Ringtone?
        synchronized(lock) {
            mpToRelease = activeMediaPlayer
            activeMediaPlayer = null
            ringtoneToStop = activeRingtone
            activeRingtone = null
        }
        try {
            if (ringtoneToStop?.isPlaying == true) {
                ringtoneToStop.stop()
            }
        } catch (_: Exception) {}
        try {
            mpToRelease?.apply {
                if (isPlaying) stop()
                release()
            }
        } catch (_: Exception) {}
    }

    private fun releasePlayerIfMatching(player: MediaPlayer) {
        synchronized(lock) {
            if (activeMediaPlayer === player) {
                activeMediaPlayer = null
            }
        }
        try {
            player.release()
        } catch (_: Exception) {}
    }

    companion object {
        private const val TAG = "NotificationSoundPlayer"

        /**
         * Explicit R.raw.* reference table. Keeps all 10 bundled OGG sounds reachable
         * for AGP resource shrinking (`isShrinkResources = true`).
         */
        fun resolveRawResId(soundId: String): Int? = when (soundId.trim().lowercase(Locale.ROOT)) {
            "alarm" -> R.raw.alarm
            "anticipate" -> R.raw.anticipate
            "bell" -> R.raw.bell
            "chime" -> R.raw.chime
            "electronic" -> R.raw.electronic
            "fanfare" -> R.raw.fanfare
            "glass" -> R.raw.glass
            "horn" -> R.raw.horn
            "paymentsuccess" -> R.raw.paymentsuccess
            "suspense", "failure" -> R.raw.suspense
            else -> null
        }

        fun resolveRingtoneTitle(context: Context, uri: Uri?): String? {
            if (uri == null) return null
            return try {
                val appCtx = context.applicationContext
                RingtoneManager.getRingtone(appCtx, uri)
                    ?.getTitle(appCtx)
                    ?.trim()
                    ?.takeIf { it.isNotEmpty() && !it.equals("Unknown ringtone", ignoreCase = true) }
            } catch (e: Exception) {
                Log.w(TAG, "Failed to resolve ringtone title for '$uri': ${e.message}")
                null
            }
        }

        /**
         * Builds a stable name-based resource URI (`android.resource://<pkg>/raw/<name>`)
         * after verifying the asset exists in `R.raw.*`, so Android NotificationChannels
         * remain valid across APK version upgrades even if integer R IDs shift.
         */
        fun rawSoundUri(context: Context, soundId: String): Uri? {
            val clean = soundId.trim().lowercase(Locale.ROOT)
                .let { if (it == "failure") "suspense" else it }
            if (resolveRawResId(clean) == null) return null
            return Uri.parse("${ContentResolver.SCHEME_ANDROID_RESOURCE}://${context.packageName}/raw/$clean")
        }
    }
}
