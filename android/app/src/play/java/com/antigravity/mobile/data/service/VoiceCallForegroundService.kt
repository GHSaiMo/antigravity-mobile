package com.antigravity.mobile.data.service

import android.content.Context

/**
 * Google Play distribution flavor no-op shim for [VoiceCallForegroundService].
 *
 * Play builds intentionally omit FOREGROUND_SERVICE_MICROPHONE / FOREGROUND_SERVICE_MEDIA_PLAYBACK
 * to preserve zero foreground-service policy friction during Play Production onboarding.
 */
object VoiceCallForegroundService {
    const val isSupported: Boolean = false
    val isRunning: Boolean = false
    val isActiveOrPending: Boolean = false

    fun startOrUpdate(
        context: Context,
        cascadeId: String,
        isMicMuted: Boolean,
        isBackgroundStandby: Boolean,
        isAgentSpeaking: Boolean,
        isScreenOffActive: Boolean = false
    ): Boolean = false

    fun stop(context: Context) = Unit
}
