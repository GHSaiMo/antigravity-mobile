package com.antigravity.mobile.data.service

import android.app.NotificationChannel
import android.app.NotificationManager
import android.content.Context
import android.graphics.Color
import android.media.AudioAttributes
import android.media.RingtoneManager
import android.net.Uri
import android.os.Build
import com.antigravity.mobile.ui.util.loc

object NotificationChannelManager {
    const val CHANNEL_LIVE_ACTIVITY = "antigravity_live_activity"
    const val CHANNEL_LIVE_UPDATES = "antigravity_live_updates"
    const val CHANNEL_VOICE_CALL = "antigravity_voice_call"
    const val CHANNEL_ALERTS = "antigravity_alerts"

    fun voiceCallChannelId(): String = CHANNEL_VOICE_CALL

    fun liveActivityChannelId(sdkInt: Int = Build.VERSION.SDK_INT): String {
        return if (sdkInt >= LiveUpdateSupport.MIN_LIVE_UPDATE_SDK) {
            CHANNEL_LIVE_UPDATES
        } else {
            CHANNEL_LIVE_ACTIVITY
        }
    }

    fun isLiveActivityChannelId(channelId: String?): Boolean {
        return channelId == CHANNEL_LIVE_ACTIVITY || channelId == CHANNEL_LIVE_UPDATES
    }

    fun createNotificationChannels(context: Context) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O) return

        val notificationManager = context.getSystemService(Context.NOTIFICATION_SERVICE) as? NotificationManager ?: return

        // 1. Live Activity Ongoing Channel:
        //    - API 36+ (Android 16): silent IMPORTANCE_DEFAULT channel for native Live Updates
        //      promotion (status-bar capsule/island + lock screen) without sound/vibration buzz.
        //    - API 26-35: legacy IMPORTANCE_LOW silent ongoing progress channel.
        val liveChannel = if (Build.VERSION.SDK_INT >= LiveUpdateSupport.MIN_LIVE_UPDATE_SDK) {
            NotificationChannel(
                CHANNEL_LIVE_UPDATES,
                "实时活动".loc,
                NotificationManager.IMPORTANCE_DEFAULT
            ).apply {
                description = "在锁屏与通知栏常驻展示 Agent 任务执行进度与后台指令状态".loc
                setShowBadge(false)
                enableLights(false)
                enableVibration(false)
                setSound(null, null)
            }
        } else {
            NotificationChannel(
                CHANNEL_LIVE_ACTIVITY,
                "实时活动".loc,
                NotificationManager.IMPORTANCE_LOW
            ).apply {
                description = "在锁屏与通知栏常驻展示 Agent 任务执行进度与后台指令状态".loc
                setShowBadge(false)
                enableLights(false)
                enableVibration(false)
            }
        }

        // 2. Legacy High-Priority Alerts Channel (kept as fallback for older gateways)
        val alertChannel = NotificationChannel(
            CHANNEL_ALERTS,
            "重要通知与审批".loc,
            NotificationManager.IMPORTANCE_HIGH
        ).apply {
            description = "接收 Agent 用户审批申请、方案就绪提示、任务完成与异常终止等高优先级提醒".loc
            setShowBadge(true)
            enableLights(true)
            lightColor = Color.parseColor("#4F46E5")
            enableVibration(true)
            vibrationPattern = longArrayOf(0, 250, 150, 250)

            val soundUri = RingtoneManager.getDefaultUri(RingtoneManager.TYPE_NOTIFICATION)
            setSound(soundUri, notificationAudioAttributes())
        }

        notificationManager.createNotificationChannel(liveChannel)
        notificationManager.createNotificationChannel(alertChannel)

        // 3. Ongoing Live Voice Call Channel:
        //    Silent IMPORTANCE_DEFAULT channel with VISIBILITY_PUBLIC so lock-screen controls
        //    (Mute / End Call) remain directly accessible on One UI / OEM lock screens without buzz.
        val voiceCallChannel = NotificationChannel(
            CHANNEL_VOICE_CALL,
            "实时语音对话".loc,
            NotificationManager.IMPORTANCE_DEFAULT
        ).apply {
            description = "实时语音通话期间在锁屏与通知栏保持静音与挂断控制".loc
            setShowBadge(false)
            enableLights(false)
            enableVibration(false)
            setSound(null, null)
            lockscreenVisibility = android.app.Notification.VISIBILITY_PUBLIC
        }
        notificationManager.createNotificationChannel(voiceCallChannel)

        // Remove superseded legacy low-importance channel on API 36+ so System Notification
        // Settings shows a single clean live-progress channel.
        if (Build.VERSION.SDK_INT >= LiveUpdateSupport.MIN_LIVE_UPDATE_SDK) {
            try {
                notificationManager.deleteNotificationChannel(CHANNEL_LIVE_ACTIVITY)
            } catch (_: Exception) {}
        }
    }

    /**
     * Ensures the 3 active per-category notification sound channels exist with up-to-date
     * localized titles/descriptions and deletes superseded `antigravity_(complete|action|error)_*`
     * channels so Android System Notification Settings stays clean.
     */
    fun syncSoundChannels(context: Context, prefs: PreferencesManager) {
        createNotificationChannels(context)
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O) return

        val appCtx = context.applicationContext
        val notificationManager = appCtx.getSystemService(Context.NOTIFICATION_SERVICE) as? NotificationManager ?: return

        val activeIds = mutableMapOf<AlertSoundCategory, String>()
        for (category in AlertSoundCategory.entries) {
            val soundId = configuredSoundForCategory(prefs, category)
            val systemUri = prefs.systemSoundUriFor(category)
            val systemGen = prefs.systemSoundGenFor(category)
            val activeId = ensureSoundChannel(
                context = appCtx,
                notificationManager = notificationManager,
                category = category,
                soundId = soundId,
                systemSoundUri = systemUri,
                systemSoundGen = systemGen
            )
            activeIds[category] = activeId
        }

        // Delete superseded channels for each category so Android Settings shows only the 3 active channels.
        val existingChannels = try {
            notificationManager.notificationChannels.orEmpty()
        } catch (_: Exception) {
            emptyList()
        }
        for (channel in existingChannels) {
            val chId = channel.id ?: continue
            for (category in AlertSoundCategory.entries) {
                val activeId = activeIds[category] ?: continue
                if (NotificationSoundOption.isSoundChannelForCategory(chId, category) && chId != activeId) {
                    try {
                        notificationManager.deleteNotificationChannel(chId)
                    } catch (_: Exception) {}
                }
            }
        }
    }

    /**
     * Resolves (and creates if needed) the active NotificationChannel ID for the given category.
     */
    fun channelIdForCategory(
        context: Context,
        prefs: PreferencesManager,
        category: AlertSoundCategory
    ): String {
        val soundId = configuredSoundForCategory(prefs, category)
        val systemUri = prefs.systemSoundUriFor(category)
        val systemGen = prefs.systemSoundGenFor(category)
        val channelId = NotificationSoundOption.channelIdFor(category, soundId, systemGen)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val appCtx = context.applicationContext
            val notificationManager = appCtx.getSystemService(Context.NOTIFICATION_SERVICE) as? NotificationManager
            if (notificationManager != null && notificationManager.getNotificationChannel(channelId) == null) {
                ensureSoundChannel(
                    context = appCtx,
                    notificationManager = notificationManager,
                    category = category,
                    soundId = soundId,
                    systemSoundUri = systemUri,
                    systemSoundGen = systemGen
                )
            }
        }
        return channelId
    }

    private fun configuredSoundForCategory(prefs: PreferencesManager, category: AlertSoundCategory): String {
        val raw = when (category) {
            AlertSoundCategory.COMPLETE -> prefs.notificationCompleteSound
            AlertSoundCategory.ACTION -> prefs.notificationActionSound
            AlertSoundCategory.ERROR -> prefs.notificationErrorSound
        }
        return NotificationSoundOption.normalizeSoundId(category, raw)
    }

    private fun ensureSoundChannel(
        context: Context,
        notificationManager: NotificationManager,
        category: AlertSoundCategory,
        soundId: String,
        systemSoundUri: String? = null,
        systemSoundGen: Int = 0
    ): String {
        val normalizedSound = NotificationSoundOption.normalizeSoundId(category, soundId)
        val channelId = NotificationSoundOption.channelIdFor(category, normalizedSound, systemSoundGen)
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O) return channelId

        val (name, desc, lightHex) = when (category) {
            AlertSoundCategory.COMPLETE -> Triple(
                "任务完成".loc,
                "任务执行完成时的提醒通知".loc,
                "#4F46E5"
            )
            AlertSoundCategory.ACTION -> Triple(
                "需要确认".loc,
                "审批、权限确认与计划待处理的高优先级提醒".loc,
                "#F59E0B"
            )
            AlertSoundCategory.ERROR -> Triple(
                "失败与异常".loc,
                "任务执行失败、长时间卡顿或服务离线异常时提醒".loc,
                "#EF4444"
            )
        }

        val channel = NotificationChannel(
            channelId,
            name,
            NotificationManager.IMPORTANCE_HIGH
        ).apply {
            description = desc
            setShowBadge(true)
            enableLights(true)
            lightColor = Color.parseColor(lightHex)
            if (normalizedSound == NotificationSoundOption.SOUND_SILENCE) {
                // Keep IMPORTANCE_HIGH for silent heads-up banner delivery without sound.
                enableVibration(false)
                setSound(null, null)
            } else {
                enableVibration(true)
                vibrationPattern = longArrayOf(0, 250, 150, 250)
                val uri = when (normalizedSound) {
                    NotificationSoundOption.SOUND_DEFAULT ->
                        RingtoneManager.getDefaultUri(RingtoneManager.TYPE_NOTIFICATION)
                    NotificationSoundOption.SOUND_SYSTEM_PICKED ->
                        systemSoundUri
                            ?.trim()
                            ?.takeIf { it.isNotEmpty() }
                            ?.let { runCatching { Uri.parse(it) }.getOrNull() }
                            ?: RingtoneManager.getDefaultUri(RingtoneManager.TYPE_NOTIFICATION)
                    else ->
                        NotificationSoundPlayer.rawSoundUri(context, normalizedSound)
                            ?: RingtoneManager.getDefaultUri(RingtoneManager.TYPE_NOTIFICATION)
                }
                setSound(uri, notificationAudioAttributes())
            }
        }

        notificationManager.createNotificationChannel(channel)
        return channelId
    }

    private fun notificationAudioAttributes(): AudioAttributes = AudioAttributes.Builder()
        .setContentType(AudioAttributes.CONTENT_TYPE_SONIFICATION)
        .setUsage(AudioAttributes.USAGE_NOTIFICATION)
        .build()
}
