package com.antigravity.mobile.widget

import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.Context
import android.content.Intent
import android.os.Bundle
import com.antigravity.mobile.MultigravityApplication
import kotlinx.coroutines.launch

/**
 * Android Home Screen AppWidget displaying pending approvals, running/error/unread Agent status pills,
 * and 1–5 direct-link conversation rows that jump straight into the target chat.
 */
class AgentStatusWidgetProvider : AppWidgetProvider() {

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
                    syncQuota = false,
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
        WidgetUpdater.renderAgentWidgets(context.applicationContext, specificIds = intArrayOf(appWidgetId))
    }

    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action == WidgetUpdater.ACTION_REFRESH_AGENT) {
            val appCtx = context.applicationContext
            val pendingResult = goAsync()
            MultigravityApplication.appScope.launch {
                try {
                    WidgetUpdater.handleManualRefresh(
                        context = appCtx,
                        syncQuota = false,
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
