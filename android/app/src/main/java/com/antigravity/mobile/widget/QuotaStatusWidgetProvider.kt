package com.antigravity.mobile.widget

import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.Context
import android.content.Intent
import android.os.Bundle
import com.antigravity.mobile.MultigravityApplication
import kotlinx.coroutines.launch

/**
 * Android Home Screen AppWidget showing 5-hour and 7-day quota balances, reset countdowns,
 * optional even-pace cursor markers, and (in 4x4 Large tier) top active conversations.
 */
class QuotaStatusWidgetProvider : AppWidgetProvider() {

    override fun onUpdate(
        context: Context,
        appWidgetManager: AppWidgetManager,
        appWidgetIds: IntArray
    ) {
        if (appWidgetIds.isEmpty()) return
        val appCtx = context.applicationContext
        val pendingResult = goAsync()
        MultigravityApplication.appScope.launch {
            try {
                WidgetUpdater.handlePeriodicUpdate(
                    context = appCtx,
                    syncQuota = true,
                    syncConversations = true
                )
            } finally {
                runCatching { pendingResult.finish() }
            }
        }
    }

    override fun onAppWidgetOptionsChanged(
        context: Context,
        appWidgetManager: AppWidgetManager,
        appWidgetId: Int,
        newOptions: Bundle
    ) {
        super.onAppWidgetOptionsChanged(context, appWidgetManager, appWidgetId, newOptions)
        WidgetUpdater.renderQuotaWidgets(context.applicationContext, specificIds = intArrayOf(appWidgetId))
    }

    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action == WidgetUpdater.ACTION_REFRESH_QUOTA) {
            val appCtx = context.applicationContext
            val pendingResult = goAsync()
            MultigravityApplication.appScope.launch {
                try {
                    WidgetUpdater.handleManualRefresh(
                        context = appCtx,
                        syncQuota = true,
                        syncConversations = true
                    )
                } finally {
                    runCatching { pendingResult.finish() }
                }
            }
            return
        }
        super.onReceive(context, intent)
    }
}
