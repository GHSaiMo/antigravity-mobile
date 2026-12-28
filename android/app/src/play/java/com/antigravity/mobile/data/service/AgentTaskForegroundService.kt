package com.antigravity.mobile.data.service

import android.app.Notification
import android.content.Context

/**
 * Play distribution flavor no-op shim for AgentTaskForegroundService.
 *
 * Google Play builds intentionally omit FOREGROUND_SERVICE / FOREGROUND_SERVICE_DATA_SYNC
 * permissions and rely on standard progress/alert notifications, FCM push, and the in-process
 * fallback watcher inside [LiveActivityNotificationManager].
 */
object AgentTaskForegroundService {
    fun init(context: Context) = Unit

    val isRunning: Boolean = false

    fun isForegroundFor(notifId: Int): Boolean = false

    fun startOrEnsure(
        context: Context,
        cascadeId: String,
        notifId: Int,
        notification: Notification
    ): Boolean = false

    fun rebindForeground(
        cascadeId: String,
        notifId: Int,
        notification: Notification
    ): Boolean = false

    fun detachAndStop(context: Context, removeNotification: Boolean = false) = Unit
}
