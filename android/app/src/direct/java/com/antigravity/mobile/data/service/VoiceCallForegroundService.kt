package com.antigravity.mobile.data.service

import android.Manifest
import android.app.Notification
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.content.pm.ServiceInfo
import android.net.Uri
import android.net.wifi.WifiManager
import android.os.Build
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.os.PowerManager
import android.util.Log
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.app.ServiceCompat
import androidx.core.content.ContextCompat
import com.antigravity.mobile.MainActivity
import com.antigravity.mobile.R
import com.antigravity.mobile.ui.util.VoiceCallManager
import com.antigravity.mobile.ui.util.loc

/**
 * Direct-flavor Foreground Service that keeps active real-time voice calls (/voice/ws)
 * alive while the user switches to another app (e.g., watching short videos), exposing
 * silent ongoing notification controls for quick mic mute/unmute and hang-up.
 *
 * Strictly isolated to the `direct` flavor; `play` ships a zero-permission no-op shim.
 */
class VoiceCallForegroundService : Service() {

    @Volatile
    private var isInForeground: Boolean = false
    private val wakeLockGuard = Any()
    private var partialWakeLock: PowerManager.WakeLock? = null
    private var wifiLock: WifiManager.WifiLock? = null
    private val wakeLockRenewHandler = Handler(Looper.getMainLooper())
    private val wakeLockRenewRunnable = object : Runnable {
        override fun run() {
            if (!isInForeground) return
            ensureWakeLockHeld()
            scheduleWakeLockRenewal()
        }
    }

    private fun scheduleWakeLockRenewal() {
        wakeLockRenewHandler.removeCallbacks(wakeLockRenewRunnable)
        if (isInForeground) {
            wakeLockRenewHandler.postDelayed(wakeLockRenewRunnable, WAKE_LOCK_RENEW_INTERVAL_MS)
        }
    }

    private fun ensureWakeLockHeld() {
        synchronized(wakeLockGuard) {
            try {
                val pm = getSystemService(Context.POWER_SERVICE) as? PowerManager
                if (pm != null) {
                    val wl = partialWakeLock ?: pm.newWakeLock(
                        PowerManager.PARTIAL_WAKE_LOCK,
                        "Multigravity:VoiceCallKeepAlive"
                    ).apply {
                        setReferenceCounted(false)
                        partialWakeLock = this
                    }
                    wl.acquire(WAKE_LOCK_TIMEOUT_MS)
                }
            } catch (e: Exception) {
                Log.w(TAG, "Failed to acquire voice call WakeLock: ${e.message}")
            }
            try {
                val wm = applicationContext.getSystemService(Context.WIFI_SERVICE) as? WifiManager
                if (wm != null) {
                    val lock = wifiLock ?: run {
                        val mode = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
                            WifiManager.WIFI_MODE_FULL_LOW_LATENCY
                        } else {
                            @Suppress("DEPRECATION")
                            WifiManager.WIFI_MODE_FULL_HIGH_PERF
                        }
                        wm.createWifiLock(mode, "Multigravity:VoiceCallWifiKeepAlive").apply {
                            setReferenceCounted(false)
                            wifiLock = this
                        }
                    }
                    if (!lock.isHeld) {
                        lock.acquire()
                    }
                }
            } catch (e: Exception) {
                Log.w(TAG, "Failed to acquire voice call WifiLock: ${e.message}")
            }
        }
        scheduleWakeLockRenewal()
    }

    private fun releaseWakeLock() {
        wakeLockRenewHandler.removeCallbacks(wakeLockRenewRunnable)
        synchronized(wakeLockGuard) {
            try {
                val wl = partialWakeLock
                partialWakeLock = null
                if (wl != null && wl.isHeld) {
                    wl.release()
                }
            } catch (e: Exception) {
                Log.w(TAG, "Failed to release voice call WakeLock: ${e.message}")
            }
            try {
                val lock = wifiLock
                wifiLock = null
                if (lock != null && lock.isHeld) {
                    lock.release()
                }
            } catch (e: Exception) {
                Log.w(TAG, "Failed to release voice call WifiLock: ${e.message}")
            }
        }
    }

    override fun onCreate() {
        super.onCreate()
        instance = this
        NotificationChannelManager.createNotificationChannels(applicationContext)
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val action = intent?.action ?: ACTION_START_OR_UPDATE
        when (action) {
            ACTION_STOP -> {
                if (!isInForeground) {
                    // Satisfy Android's startForeground contract if invoked via startForegroundService
                    // right before the call ended.
                    val fallback = buildCallNotification(
                        cascadeId = "",
                        isMicMuted = true,
                        isBackgroundStandby = true,
                        isAgentSpeaking = false
                    )
                    promoteForegroundIfPossible(fallback)
                }
                stopForegroundAndSelf(startId)
                return START_NOT_STICKY
            }
            ACTION_TOGGLE_MIC -> {
                val mgr = VoiceCallManager.getInstance(applicationContext)
                if (mgr.isInCall.value) {
                    mgr.toggleMicMute()
                    ensureWakeLockHeld()
                    val notif = buildCallNotification(
                        cascadeId = mgr.activeCallCascadeId.value,
                        isMicMuted = mgr.isMicMuted.value,
                        isBackgroundStandby = mgr.isBackgroundStandbyActive(),
                        isAgentSpeaking = mgr.isAgentSpeaking.value,
                        isScreenOffActive = mgr.isScreenOffActiveCall()
                    )
                    postOrPromoteNotification(notif)
                } else {
                    stopForegroundAndSelf(startId)
                }
                return START_NOT_STICKY
            }
            ACTION_END_CALL -> {
                VoiceCallManager.getInstance(applicationContext).endCall()
                stopForegroundAndSelf(startId)
                return START_NOT_STICKY
            }
        }

        val cascadeId = intent?.getStringExtra(EXTRA_CASCADE_ID).orEmpty()
        val isMicMuted = intent?.getBooleanExtra(EXTRA_MIC_MUTED, false) ?: false
        val isBackgroundStandby = intent?.getBooleanExtra(EXTRA_BG_STANDBY, false) ?: false
        val isAgentSpeaking = intent?.getBooleanExtra(EXTRA_AGENT_SPEAKING, false) ?: false
        val isScreenOffActive = intent?.getBooleanExtra(EXTRA_SCREEN_OFF_ACTIVE, false) ?: false

        val notif = buildCallNotification(
            cascadeId = cascadeId,
            isMicMuted = isMicMuted,
            isBackgroundStandby = isBackgroundStandby,
            isAgentSpeaking = isAgentSpeaking,
            isScreenOffActive = isScreenOffActive
        )

        if (!VoiceCallManager.getInstance(applicationContext).isInCall.value) {
            // Fast hang-up race: satisfy startForeground briefly before stopping.
            promoteForegroundIfPossible(notif)
            stopForegroundAndSelf(startId)
            return START_NOT_STICKY
        }

        if (!postOrPromoteNotification(notif)) {
            isPendingStart = false
            stopSelfResult(startId)
            return START_NOT_STICKY
        }
        isPendingStart = false
        ensureWakeLockHeld()
        return START_NOT_STICKY
    }

    private fun postOrPromoteNotification(notification: Notification): Boolean {
        if (isInForeground) {
            try {
                NotificationManagerCompat.from(applicationContext).notify(NOTIFICATION_ID, notification)
                return true
            } catch (e: SecurityException) {
                Log.w(TAG, "Failed to update voice call notification: ${e.message}")
                return false
            }
        }
        return promoteForegroundIfPossible(notification)
    }

    private fun promoteForegroundIfPossible(notification: Notification): Boolean {
        return try {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                val hasMicPerm = ContextCompat.checkSelfPermission(
                    applicationContext,
                    Manifest.permission.RECORD_AUDIO
                ) == PackageManager.PERMISSION_GRANTED
                val fgsType = if (hasMicPerm) {
                    ServiceInfo.FOREGROUND_SERVICE_TYPE_MICROPHONE or ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PLAYBACK
                } else {
                    ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PLAYBACK
                }
                ServiceCompat.startForeground(this, NOTIFICATION_ID, notification, fgsType)
            } else if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                ServiceCompat.startForeground(
                    this,
                    NOTIFICATION_ID,
                    notification,
                    ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PLAYBACK
                )
            } else {
                startForeground(NOTIFICATION_ID, notification)
            }
            isInForeground = true
            true
        } catch (e: Exception) {
            Log.w(TAG, "Failed to promote VoiceCallForegroundService: ${e.message}")
            false
        }
    }

    private fun buildCallNotification(
        cascadeId: String,
        isMicMuted: Boolean,
        isBackgroundStandby: Boolean,
        isAgentSpeaking: Boolean,
        isScreenOffActive: Boolean = false
    ): Notification {
        val contentIntent = Intent(applicationContext, MainActivity::class.java).apply {
            if (cascadeId.isNotBlank()) {
                action = Intent.ACTION_VIEW
                data = Uri.parse("antigravity://cascade/$cascadeId")
            }
            flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP or Intent.FLAG_ACTIVITY_SINGLE_TOP
        }
        val openPendingIntent = PendingIntent.getActivity(
            applicationContext,
            NOTIFICATION_ID,
            contentIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )

        val toggleMicIntent = Intent(applicationContext, VoiceCallForegroundService::class.java).apply {
            action = ACTION_TOGGLE_MIC
        }
        val toggleMicPendingIntent = PendingIntent.getService(
            applicationContext,
            NOTIFICATION_ID + 1,
            toggleMicIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )

        val endCallIntent = Intent(applicationContext, VoiceCallForegroundService::class.java).apply {
            action = ACTION_END_CALL
        }
        val endCallPendingIntent = PendingIntent.getService(
            applicationContext,
            NOTIFICATION_ID + 2,
            endCallIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )

        val title = "实时语音对话".loc
        val body = when {
            isAgentSpeaking -> "语音播报中...".loc
            isMicMuted && isBackgroundStandby -> "静音麦克风".loc
            isMicMuted -> "静音麦克风".loc
            isScreenOffActive -> "息屏通话中".loc
            else -> "语音通话".loc
        }
        val micActionLabel = if (isMicMuted) "取消静音麦克风".loc else "静音麦克风".loc
        val hangupActionLabel = "挂断实时语音通话".loc

        return NotificationCompat.Builder(applicationContext, NotificationChannelManager.voiceCallChannelId())
            .setContentTitle(title)
            .setContentText(body)
            .setSubText("Multigravity")
            .setSmallIcon(R.drawable.ic_stat_antigravity)
            .setColor(0xFF4F46E5.toInt())
            .setContentIntent(openPendingIntent)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setSilent(true)
            .setCategory(NotificationCompat.CATEGORY_CALL)
            .setPriority(NotificationCompat.PRIORITY_DEFAULT)
            .setVisibility(NotificationCompat.VISIBILITY_PUBLIC)
            .setForegroundServiceBehavior(NotificationCompat.FOREGROUND_SERVICE_IMMEDIATE)
            .addAction(0, micActionLabel, toggleMicPendingIntent)
            .addAction(0, hangupActionLabel, endCallPendingIntent)
            .build()
    }

    private fun stopForegroundAndSelf(startId: Int? = null) {
        releaseWakeLock()
        isPendingStart = false
        val wasForeground = isInForeground
        isInForeground = false
        if (wasForeground) {
            try {
                ServiceCompat.stopForeground(this, ServiceCompat.STOP_FOREGROUND_REMOVE)
            } catch (e: Exception) {
                Log.w(TAG, "stopForeground failed: ${e.message}")
            }
        }
        try {
            NotificationManagerCompat.from(applicationContext).cancel(NOTIFICATION_ID)
        } catch (_: Exception) {}
        try {
            if (startId != null) {
                stopSelfResult(startId)
            } else {
                stopSelf()
            }
        } catch (_: Exception) {}
    }

    override fun onTimeout(startId: Int, fgsType: Int) {
        Log.w(TAG, "VoiceCallForegroundService timed out (startId=$startId, fgsType=$fgsType); stopping")
        stopForegroundAndSelf(startId)
        VoiceCallManager.getInstance(applicationContext).onForegroundServiceStopped()
    }

    override fun onDestroy() {
        releaseWakeLock()
        isPendingStart = false
        isInForeground = false
        if (instance === this) {
            instance = null
        }
        super.onDestroy()
    }

    override fun onBind(intent: Intent?): IBinder? = null

    companion object {
        private const val TAG = "VoiceCallFGS"
        private const val NOTIFICATION_ID = 1102
        private const val WAKE_LOCK_TIMEOUT_MS = 2L * 60L * 60L * 1000L
        private const val WAKE_LOCK_RENEW_INTERVAL_MS = 90L * 60L * 1000L
        const val ACTION_START_OR_UPDATE = "com.antigravity.mobile.action.VOICE_CALL_START_OR_UPDATE"
        const val ACTION_TOGGLE_MIC = "com.antigravity.mobile.action.VOICE_CALL_TOGGLE_MIC"
        const val ACTION_END_CALL = "com.antigravity.mobile.action.VOICE_CALL_END"
        const val ACTION_STOP = "com.antigravity.mobile.action.VOICE_CALL_STOP"
        const val EXTRA_CASCADE_ID = "extra_cascade_id"
        const val EXTRA_MIC_MUTED = "extra_mic_muted"
        const val EXTRA_BG_STANDBY = "extra_bg_standby"
        const val EXTRA_AGENT_SPEAKING = "extra_agent_speaking"
        const val EXTRA_SCREEN_OFF_ACTIVE = "extra_screen_off_active"

        const val isSupported: Boolean = true

        @Volatile
        private var instance: VoiceCallForegroundService? = null

        @Volatile
        private var isPendingStart: Boolean = false

        val isRunning: Boolean
            get() = instance?.isInForeground == true

        val isActiveOrPending: Boolean
            get() = isRunning || isPendingStart

        fun startOrUpdate(
            context: Context,
            cascadeId: String,
            isMicMuted: Boolean,
            isBackgroundStandby: Boolean,
            isAgentSpeaking: Boolean,
            isScreenOffActive: Boolean = false
        ): Boolean {
            val appContext = context.applicationContext
            val running = instance
            if (running != null && running.isInForeground) {
                running.ensureWakeLockHeld()
                val notif = running.buildCallNotification(
                    cascadeId = cascadeId,
                    isMicMuted = isMicMuted,
                    isBackgroundStandby = isBackgroundStandby,
                    isAgentSpeaking = isAgentSpeaking,
                    isScreenOffActive = isScreenOffActive
                )
                return running.postOrPromoteNotification(notif)
            }

            // Never attempt to cold-start a microphone FGS when already in background (Android 14+ throws).
            if (isBackgroundStandby || isScreenOffActive) {
                return false
            }

            val intent = Intent(appContext, VoiceCallForegroundService::class.java).apply {
                action = ACTION_START_OR_UPDATE
                putExtra(EXTRA_CASCADE_ID, cascadeId)
                putExtra(EXTRA_MIC_MUTED, isMicMuted)
                putExtra(EXTRA_BG_STANDBY, isBackgroundStandby)
                putExtra(EXTRA_AGENT_SPEAKING, isAgentSpeaking)
                putExtra(EXTRA_SCREEN_OFF_ACTIVE, isScreenOffActive)
            }
            return try {
                isPendingStart = true
                ContextCompat.startForegroundService(appContext, intent)
                true
            } catch (e: Exception) {
                isPendingStart = false
                Log.w(TAG, "Unable to start VoiceCallForegroundService: ${e.message}")
                false
            }
        }

        fun stop(context: Context) {
            isPendingStart = false
            val running = instance
            if (running != null) {
                running.stopForegroundAndSelf()
                return
            }
            try {
                NotificationManagerCompat.from(context.applicationContext).cancel(NOTIFICATION_ID)
            } catch (_: Exception) {}
        }
    }
}
