package com.antigravity.mobile.widget

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.util.Log
import android.util.SizeF
import android.view.View
import android.widget.RemoteViews
import com.antigravity.mobile.MainActivity
import com.antigravity.mobile.MultigravityApplication
import com.antigravity.mobile.R
import com.antigravity.mobile.data.model.CockpitQuotaResponse
import com.antigravity.mobile.data.model.ConversationItem
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import kotlinx.coroutines.launch
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicLong

/**
 * Central renderer and event-driven coordinator for both Multigravity Home Screen AppWidgets:
 * - [QuotaStatusWidgetProvider] (5h/7d quota + optional pace cursor + 4x4 active chats)
 * - [AgentStatusWidgetProvider] (status pills + 1..5 direct-link active chats)
 *
 * Dual-track elastic sizing:
 * - API 31+ (`S`): provides all 3 size tiers via `RemoteViews(Map<SizeF, RemoteViews>)`
 * - API 26–30: inspects `OPTION_APPWIDGET_MIN_WIDTH` / `OPTION_APPWIDGET_MIN_HEIGHT`
 */
object WidgetUpdater {
    private const val TAG = "WidgetUpdater"

    const val ACTION_REFRESH_QUOTA = "com.antigravity.mobile.widget.ACTION_REFRESH_QUOTA"
    const val ACTION_REFRESH_AGENT = "com.antigravity.mobile.widget.ACTION_REFRESH_AGENT"

    private const val MANUAL_REFRESH_COOLDOWN_MS = 3_000L
    private const val PUSH_SYNC_COOLDOWN_MS = 5_000L

    private val lastManualRefreshMs = AtomicLong(0L)
    private val lastPushSyncMs = AtomicLong(0L)
    private val refreshInFlight = AtomicBoolean(false)

    private val quotaComponent = { ctx: Context ->
        ComponentName(ctx.applicationContext, QuotaStatusWidgetProvider::class.java)
    }
    private val agentComponent = { ctx: Context ->
        ComponentName(ctx.applicationContext, AgentStatusWidgetProvider::class.java)
    }

    fun getPinnedQuotaWidgetIds(context: Context): IntArray = runCatching {
        AppWidgetManager.getInstance(context.applicationContext)
            .getAppWidgetIds(quotaComponent(context))
    }.getOrDefault(IntArray(0))

    fun getPinnedAgentWidgetIds(context: Context): IntArray = runCatching {
        AppWidgetManager.getInstance(context.applicationContext)
            .getAppWidgetIds(agentComponent(context))
    }.getOrDefault(IntArray(0))

    fun hasAnyPinnedWidgets(context: Context): Boolean =
        getPinnedQuotaWidgetIds(context).isNotEmpty() || getPinnedAgentWidgetIds(context).isNotEmpty()

    /** Called when in-app quota sync succeeds. Always updates local snapshot so newly pinned widgets start warm. */
    fun onQuotaSynced(context: Context, response: CockpitQuotaResponse) {
        val appCtx = context.applicationContext
        MultigravityApplication.appScope.launch {
            runCatching {
                WidgetSnapshotStore.recordQuotaResponse(appCtx, response)
                if (getPinnedQuotaWidgetIds(appCtx).isNotEmpty()) {
                    renderQuotaWidgets(appCtx)
                }
            }.onFailure { Log.w(TAG, "onQuotaSynced failed: ${it.message}") }
        }
    }

    /** Called when in-app conversation list syncs or updates locally. */
    fun onConversationsSynced(context: Context, items: List<ConversationItem>) {
        val appCtx = context.applicationContext
        MultigravityApplication.appScope.launch {
            runCatching {
                WidgetSnapshotStore.recordConversations(appCtx, items)
                if (hasAnyPinnedWidgets(appCtx)) {
                    renderAllPinned(appCtx)
                }
            }.onFailure { Log.w(TAG, "onConversationsSynced failed: ${it.message}") }
        }
    }

    /** Called on preference / theme / locale / privacy mask / bucket changes (zero network cost). */
    fun onAppearanceOrPrefsChanged(context: Context) {
        val appCtx = context.applicationContext
        if (!hasAnyPinnedWidgets(appCtx)) return
        MultigravityApplication.appScope.launch {
            runCatching { renderAllPinned(appCtx) }
                .onFailure { Log.w(TAG, "onAppearanceOrPrefsChanged failed: ${it.message}") }
        }
    }

    /** Called on pair/unpair, demo mode toggle, or multi-gateway switch. */
    fun onGatewayOrPairingChanged(context: Context, fetchImmediately: Boolean = true) {
        val appCtx = context.applicationContext
        MultigravityApplication.appScope.launch {
            runCatching {
                WidgetSnapshotStore.resetSnapshotsForStateChange(appCtx)
                if (!hasAnyPinnedWidgets(appCtx)) return@launch
                renderAllPinned(appCtx)
                if (fetchImmediately && PreferencesManager.shared(appCtx).isPaired()) {
                    val updated = WidgetSnapshotStore.syncFromGateway(
                        context = appCtx,
                        force = true,
                        syncQuota = true,
                        syncConversations = true
                    )
                    if (updated) {
                        renderAllPinned(appCtx)
                    }
                }
            }.onFailure { Log.w(TAG, "onGatewayOrPairingChanged failed: ${it.message}") }
        }
    }

    /** Called on App lifecycle resume/background to keep pinned widgets fresh without extra polling. */
    fun onAppLifecycleTransition(context: Context) {
        val appCtx = context.applicationContext
        if (!hasAnyPinnedWidgets(appCtx)) return
        MultigravityApplication.appScope.launch {
            runCatching {
                renderAllPinned(appCtx)
            }.onFailure { Log.w(TAG, "onAppLifecycleTransition failed: ${it.message}") }
        }
    }

    /** Called when an FCM push arrives (approval, completion, error, quota alert, dismiss). */
    fun onPushReceived(context: Context, category: String) {
        val appCtx = context.applicationContext
        if (!hasAnyPinnedWidgets(appCtx)) return
        val now = System.currentTimeMillis()
        val prev = lastPushSyncMs.get()
        if (now - prev < PUSH_SYNC_COOLDOWN_MS) return
        if (!lastPushSyncMs.compareAndSet(prev, now)) return

        val lowerCat = category.lowercase()
        val syncQuota = lowerCat.contains("quota") || getPinnedQuotaWidgetIds(appCtx).isNotEmpty()
        val syncConvs = true

        MultigravityApplication.appScope.launch {
            runCatching {
                val updated = WidgetSnapshotStore.syncFromGateway(
                    context = appCtx,
                    force = true,
                    syncQuota = syncQuota,
                    syncConversations = syncConvs
                )
                if (updated) {
                    renderAllPinned(appCtx)
                }
            }.onFailure { Log.w(TAG, "onPushReceived sync failed: ${it.message}") }
        }
    }

    /** Handles manual refresh taps with a short debounce so rapid taps cannot flood the gateway. */
    suspend fun handleManualRefresh(
        context: Context,
        syncQuota: Boolean,
        syncConversations: Boolean
    ) {
        val appCtx = context.applicationContext
        L10n.init(appCtx)
        val now = System.currentTimeMillis()
        val prev = lastManualRefreshMs.get()
        if (now - prev < MANUAL_REFRESH_COOLDOWN_MS || !refreshInFlight.compareAndSet(false, true)) {
            renderAllPinned(appCtx)
            return
        }
        lastManualRefreshMs.set(now)
        try {
            // Immediate feedback so the user sees the tap registered
            renderAllPinned(appCtx, isRefreshing = true)
            WidgetSnapshotStore.syncFromGateway(
                context = appCtx,
                force = true,
                syncQuota = syncQuota,
                syncConversations = syncConversations
            )
            renderAllPinned(appCtx, isRefreshing = false)
        } finally {
            refreshInFlight.set(false)
        }
    }

    /** Handles system periodic update: immediate cached render + conditional sync if older than 15 min. */
    suspend fun handlePeriodicUpdate(
        context: Context,
        syncQuota: Boolean,
        syncConversations: Boolean
    ) {
        val appCtx = context.applicationContext
        L10n.init(appCtx)
        renderAllPinned(appCtx)
        val updated = WidgetSnapshotStore.syncFromGateway(
            context = appCtx,
            force = false,
            syncQuota = syncQuota,
            syncConversations = syncConversations
        )
        if (updated) {
            renderAllPinned(appCtx)
        }
    }

    fun renderAllPinned(context: Context, isRefreshing: Boolean = false) {
        val appCtx = context.applicationContext
        renderQuotaWidgets(appCtx, isRefreshing = isRefreshing)
        renderAgentWidgets(appCtx, isRefreshing = isRefreshing)
    }

    fun renderQuotaWidgets(
        context: Context,
        specificIds: IntArray? = null,
        isRefreshing: Boolean = false
    ) {
        val appCtx = context.applicationContext
        val ids = specificIds ?: getPinnedQuotaWidgetIds(appCtx)
        if (ids.isEmpty()) return
        L10n.init(appCtx)

        val manager = AppWidgetManager.getInstance(appCtx)
        val prefs = PreferencesManager.shared(appCtx)
        val palette = WidgetPalette.resolve(appCtx, prefs)
        val quotaSnap = WidgetSnapshotStore.loadQuotaSnapshot(appCtx)
        val convsSnap = WidgetSnapshotStore.loadConversationsSnapshot(appCtx)
        val now = System.currentTimeMillis()

        for (widgetId in ids) {
            runCatching {
                val rv = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                    val compact = buildQuotaRemoteViews(
                        appCtx, WidgetSizeTier.COMPACT_2X2, quotaSnap, convsSnap, prefs, palette, now, isRefreshing
                    )
                    val medium = buildQuotaRemoteViews(
                        appCtx, WidgetSizeTier.MEDIUM_4X2, quotaSnap, convsSnap, prefs, palette, now, isRefreshing
                    )
                    val large = buildQuotaRemoteViews(
                        appCtx, WidgetSizeTier.LARGE_4X4, quotaSnap, convsSnap, prefs, palette, now, isRefreshing
                    )
                    RemoteViews(
                        mapOf(
                            SizeF(110f, 110f) to compact,
                            SizeF(240f, 110f) to medium,
                            SizeF(240f, 220f) to large
                        )
                    )
                } else {
                    val opts = manager.getAppWidgetOptions(widgetId)
                    val minW = opts.getInt(AppWidgetManager.OPTION_APPWIDGET_MIN_WIDTH, 250).toFloat()
                    val minH = opts.getInt(AppWidgetManager.OPTION_APPWIDGET_MIN_HEIGHT, 110).toFloat()
                    val tier = WidgetSizeTier.resolve(minW, minH)
                    buildQuotaRemoteViews(appCtx, tier, quotaSnap, convsSnap, prefs, palette, now, isRefreshing)
                }
                manager.updateAppWidget(widgetId, rv)
            }.onFailure { Log.w(TAG, "Failed updating quota widget $widgetId: ${it.message}") }
        }
    }

    fun renderAgentWidgets(
        context: Context,
        specificIds: IntArray? = null,
        isRefreshing: Boolean = false
    ) {
        val appCtx = context.applicationContext
        val ids = specificIds ?: getPinnedAgentWidgetIds(appCtx)
        if (ids.isEmpty()) return
        L10n.init(appCtx)

        val manager = AppWidgetManager.getInstance(appCtx)
        val prefs = PreferencesManager.shared(appCtx)
        val palette = WidgetPalette.resolve(appCtx, prefs)
        val convsSnap = WidgetSnapshotStore.loadConversationsSnapshot(appCtx)
        val now = System.currentTimeMillis()

        for (widgetId in ids) {
            runCatching {
                val rv = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                    val compact = buildAgentRemoteViews(
                        appCtx, WidgetSizeTier.COMPACT_2X2, convsSnap, palette, now, isRefreshing
                    )
                    val medium = buildAgentRemoteViews(
                        appCtx, WidgetSizeTier.MEDIUM_4X2, convsSnap, palette, now, isRefreshing
                    )
                    val large = buildAgentRemoteViews(
                        appCtx, WidgetSizeTier.LARGE_4X4, convsSnap, palette, now, isRefreshing
                    )
                    RemoteViews(
                        mapOf(
                            SizeF(110f, 110f) to compact,
                            SizeF(240f, 110f) to medium,
                            SizeF(240f, 220f) to large
                        )
                    )
                } else {
                    val opts = manager.getAppWidgetOptions(widgetId)
                    val minW = opts.getInt(AppWidgetManager.OPTION_APPWIDGET_MIN_WIDTH, 250).toFloat()
                    val minH = opts.getInt(AppWidgetManager.OPTION_APPWIDGET_MIN_HEIGHT, 110).toFloat()
                    val tier = WidgetSizeTier.resolve(minW, minH)
                    buildAgentRemoteViews(appCtx, tier, convsSnap, palette, now, isRefreshing)
                }
                manager.updateAppWidget(widgetId, rv)
            }.onFailure { Log.w(TAG, "Failed updating agent widget $widgetId: ${it.message}") }
        }
    }

    // ==================== Quota Widget Rendering ====================

    private fun buildQuotaRemoteViews(
        context: Context,
        tier: WidgetSizeTier,
        quotaSnap: QuotaWidgetSnapshot,
        convsSnap: AgentConversationsWidgetSnapshot,
        prefs: PreferencesManager,
        palette: WidgetPalette,
        nowEpochMs: Long,
        isRefreshing: Boolean
    ): RemoteViews {
        val layoutRes = when (tier) {
            WidgetSizeTier.COMPACT_2X2 -> R.layout.widget_quota_compact
            WidgetSizeTier.MEDIUM_4X2 -> R.layout.widget_quota_medium
            WidgetSizeTier.LARGE_4X4 -> R.layout.widget_quota_large
        }
        val rv = RemoteViews(context.packageName, layoutRes)

        // Card container & deep link
        rv.setInt(R.id.widget_root, "setBackgroundResource", palette.cardBgRes)
        val quotaDeepLink = buildDeepLinkUri("quota", quotaSnap.activeGatewayId)
        rv.setOnClickPendingIntent(R.id.widget_root, createActivityPendingIntent(context, quotaDeepLink))

        // Refresh button
        rv.setInt(R.id.widget_refresh_btn, "setColorFilter", palette.iconTint)
        rv.setOnClickPendingIntent(
            R.id.widget_refresh_btn,
            createRefreshPendingIntent(context, QuotaStatusWidgetProvider::class.java, ACTION_REFRESH_QUOTA)
        )

        val preferredPool = quotaSnap.resolvePreferredPool(prefs.selectedQuotaBucket)
        val brandTint = preferredPool?.let { palette.poolAccent(it.kindKey) } ?: palette.accentIndigo
        rv.setInt(R.id.widget_brand_icon, "setColorFilter", brandTint)

        val headerTitle = when {
            !quotaSnap.isPaired -> "额度监控".loc
            preferredPool != null -> preferredPool.label
            else -> "额度监控".loc
        }
        rv.setTextViewText(R.id.quota_header_title, headerTitle)
        rv.setTextColor(R.id.quota_header_title, palette.textPrimary)

        // Tier badge
        val tierLabel = if (quotaSnap.isDemoMode) "演示模式".loc else quotaSnap.shortTierLabel()
        if (!tierLabel.isNullOrBlank() && quotaSnap.isPaired) {
            rv.setViewVisibility(R.id.quota_tier_badge, View.VISIBLE)
            rv.setTextViewText(R.id.quota_tier_badge, tierLabel)
            rv.setTextColor(R.id.quota_tier_badge, if (quotaSnap.isDemoMode) palette.accentTeal else palette.accentIndigo)
            rv.setInt(R.id.quota_tier_badge, "setBackgroundResource", palette.pillNeutralBgRes)
        } else {
            rv.setViewVisibility(R.id.quota_tier_badge, View.GONE)
        }

        // Multi-host badge (strictly shown only when user has >1 paired gateway)
        if (!quotaSnap.activeHostLabel.isNullOrBlank() && quotaSnap.isPaired) {
            rv.setViewVisibility(R.id.quota_host_badge, View.VISIBLE)
            rv.setTextViewText(R.id.quota_host_badge, quotaSnap.activeHostLabel)
            rv.setTextColor(R.id.quota_host_badge, palette.textSecondary)
            if (tier != WidgetSizeTier.COMPACT_2X2) {
                rv.setInt(R.id.quota_host_badge, "setBackgroundResource", palette.pillNeutralBgRes)
            }
        } else {
            rv.setViewVisibility(R.id.quota_host_badge, View.GONE)
        }

        // Updated clock / stale badge
        val stale = quotaSnap.isStale(nowEpochMs)
        val updatedLabel = formatUpdatedOrStaleLabel(quotaSnap.updatedAtEpochMs, stale, isRefreshing)
        rv.setTextViewText(R.id.widget_updated_text, updatedLabel)
        rv.setTextColor(
            R.id.widget_updated_text,
            when {
                isRefreshing -> palette.accentBlue
                stale -> palette.accentAmber
                else -> palette.textMuted
            }
        )

        val showEmpty = !quotaSnap.isPaired || preferredPool == null
        if (showEmpty) {
            rv.setViewVisibility(R.id.quota_content_container, View.GONE)
            rv.setViewVisibility(R.id.quota_footer_row, View.GONE)
            rv.setViewVisibility(R.id.widget_empty_container, View.VISIBLE)
            if (tier == WidgetSizeTier.LARGE_4X4) {
                rv.setViewVisibility(R.id.quota_chats_section, View.GONE)
            }
            val (emptyTitle, emptySub) = if (!quotaSnap.isPaired) {
                "尚未配对网关".loc to "点击打开 App 扫码配对本机网关".loc
            } else {
                "等待同步额度".loc to "点击打开 App 获取最新 5h/7d 额度".loc
            }
            rv.setTextViewText(R.id.widget_empty_title, emptyTitle)
            rv.setTextColor(R.id.widget_empty_title, palette.textPrimary)
            rv.setTextViewText(R.id.widget_empty_subtitle, emptySub)
            rv.setTextColor(R.id.widget_empty_subtitle, palette.textSecondary)
            return rv
        }

        rv.setViewVisibility(R.id.widget_empty_container, View.GONE)
        rv.setViewVisibility(R.id.quota_content_container, View.VISIBLE)
        rv.setViewVisibility(R.id.quota_footer_row, View.VISIBLE)

        val paceEnabled = prefs.weeklyPaceCursorEnabled
        val isRtl = L10n.isRtl
        val barWidthPx = if (tier == WidgetSizeTier.COMPACT_2X2) 180 else 220
        val barHeightPx = if (tier == WidgetSizeTier.COMPACT_2X2) 16 else 20
        val haloColor = if (palette.isDark) 0xCC1C1C1E.toInt() else 0xCCFFFFFF.toInt()

        // Render 5h bucket
        bindQuotaBucket(
            rv = rv,
            blockId = R.id.quota_5h_block,
            labelId = R.id.quota_5h_label,
            valueId = R.id.quota_5h_value,
            barId = R.id.quota_5h_bar,
            resetId = R.id.quota_5h_reset,
            bucketLabel = "5h",
            bucket = preferredPool.fiveHour,
            windowHours = WidgetSnapshotBuilder.FIVE_HOUR_WINDOW_HOURS,
            showTileBg = tier != WidgetSizeTier.COMPACT_2X2,
            paceEnabled = paceEnabled,
            isRtl = isRtl,
            barWidthPx = barWidthPx,
            barHeightPx = barHeightPx,
            haloColor = haloColor,
            palette = palette,
            nowEpochMs = nowEpochMs
        )

        // Render 7d bucket
        bindQuotaBucket(
            rv = rv,
            blockId = R.id.quota_7d_block,
            labelId = R.id.quota_7d_label,
            valueId = R.id.quota_7d_value,
            barId = R.id.quota_7d_bar,
            resetId = R.id.quota_7d_reset,
            bucketLabel = "7d",
            bucket = preferredPool.weekly,
            windowHours = WidgetSnapshotBuilder.WEEKLY_WINDOW_HOURS,
            showTileBg = tier != WidgetSizeTier.COMPACT_2X2,
            paceEnabled = paceEnabled,
            isRtl = isRtl,
            barWidthPx = barWidthPx,
            barHeightPx = barHeightPx,
            haloColor = haloColor,
            palette = palette,
            nowEpochMs = nowEpochMs
        )

        if (tier != WidgetSizeTier.COMPACT_2X2) {
            val bothVisible = preferredPool.fiveHour?.isAvailable == true && preferredPool.weekly?.isAvailable == true
            rv.setViewVisibility(R.id.quota_tile_gap, if (bothVisible) View.VISIBLE else View.GONE)

            // Account email (honoring cockpitEmailMasked)
            val accountText = quotaSnap.displayAccountEmail(prefs.cockpitEmailMasked) ?: "Multigravity"
            rv.setTextViewText(R.id.quota_account_text, accountText)
            rv.setTextColor(R.id.quota_account_text, palette.textMuted)

            // Secondary pool quick glance
            val secondary = quotaSnap.resolveSecondaryPool(prefs.selectedQuotaBucket)
            if (secondary != null) {
                val parts = buildList {
                    secondary.fiveHour?.takeIf { it.isAvailable }?.let { add("5h ${it.roundedPercent}%") }
                    secondary.weekly?.takeIf { it.isAvailable }?.let { add("7d ${it.roundedPercent}%") }
                }
                if (parts.isNotEmpty()) {
                    rv.setViewVisibility(R.id.quota_secondary_pool_text, View.VISIBLE)
                    rv.setTextViewText(R.id.quota_secondary_pool_text, "${secondary.label} ${parts.joinToString(" · ")}")
                    rv.setTextColor(R.id.quota_secondary_pool_text, palette.textSecondary)
                } else {
                    rv.setViewVisibility(R.id.quota_secondary_pool_text, View.GONE)
                }
            } else {
                rv.setViewVisibility(R.id.quota_secondary_pool_text, View.GONE)
            }
        }

        // Large 4x4 bottom half: top 3 active conversations
        if (tier == WidgetSizeTier.LARGE_4X4) {
            rv.setViewVisibility(R.id.quota_chats_section, View.VISIBLE)
            rv.setInt(R.id.quota_section_divider, "setBackgroundColor", palette.divider)
            rv.setTextViewText(R.id.quota_chats_section_title, "活跃对话".loc)
            rv.setTextColor(R.id.quota_chats_section_title, palette.textSecondary)

            val convsDeepLink = buildDeepLinkUri("conversations", convsSnap.activeGatewayId)
            rv.setOnClickPendingIntent(R.id.quota_chats_header, createActivityPendingIntent(context, convsDeepLink))

            val summaryText = formatCompactSummaryBadge(convsSnap)
            rv.setTextViewText(R.id.quota_chats_summary_badge, summaryText)
            rv.setTextColor(R.id.quota_chats_summary_badge, summaryBadgeColor(convsSnap, palette))

            val rowSpecs = listOf(
                ChatRowIds(R.id.chat_row_0, R.id.chat_row_0_dot, R.id.chat_row_0_title, R.id.chat_row_0_meta, R.id.chat_row_0_status),
                ChatRowIds(R.id.chat_row_1, R.id.chat_row_1_dot, R.id.chat_row_1_title, R.id.chat_row_1_meta, R.id.chat_row_1_status),
                ChatRowIds(R.id.chat_row_2, R.id.chat_row_2_dot, R.id.chat_row_2_title, R.id.chat_row_2_meta, R.id.chat_row_2_status)
            )
            if (convsSnap.items.isEmpty()) {
                rowSpecs.forEach { rv.setViewVisibility(it.containerId, View.GONE) }
                rv.setViewVisibility(R.id.quota_chats_empty, View.VISIBLE)
                rv.setTextViewText(R.id.quota_chats_empty, "暂无活跃对话，轻点打开 Multigravity".loc)
                rv.setTextColor(R.id.quota_chats_empty, palette.textMuted)
                rv.setOnClickPendingIntent(R.id.quota_chats_empty, createActivityPendingIntent(context, convsDeepLink))
            } else {
                rv.setViewVisibility(R.id.quota_chats_empty, View.GONE)
                bindConversationRows(context, rv, rowSpecs, convsSnap.items, palette, nowEpochMs, compactMeta = false)
            }
        }

        return rv
    }

    private fun bindQuotaBucket(
        rv: RemoteViews,
        blockId: Int,
        labelId: Int,
        valueId: Int,
        barId: Int,
        resetId: Int,
        bucketLabel: String,
        bucket: QuotaWidgetBucketSnapshot?,
        windowHours: Double,
        showTileBg: Boolean,
        paceEnabled: Boolean,
        isRtl: Boolean,
        barWidthPx: Int,
        barHeightPx: Int,
        haloColor: Int,
        palette: WidgetPalette,
        nowEpochMs: Long
    ) {
        if (bucket == null || !bucket.isAvailable) {
            rv.setViewVisibility(blockId, View.GONE)
            return
        }
        rv.setViewVisibility(blockId, View.VISIBLE)
        if (showTileBg) {
            rv.setInt(blockId, "setBackgroundResource", palette.tileBgRes)
        }
        val barColor = palette.quotaBarColor(bucket.remainingPercent)
        rv.setTextViewText(labelId, bucketLabel)
        rv.setTextColor(labelId, palette.textSecondary)
        rv.setTextViewText(valueId, "${bucket.roundedPercent}%")
        rv.setTextColor(valueId, barColor)

        val pace = if (paceEnabled) bucket.evaluatePace(windowHours, nowEpochMs) else null
        val paceExpectedFraction = pace?.let { (it.expectedRemainingPercent / 100.0).toFloat() }
        val tickColor = if (pace?.isOverPacing == true) palette.paceTickOver else palette.paceTickNormal

        val barBmp = WidgetBitmapRenderer.renderQuotaBar(
            remainingFraction = bucket.clampedFraction,
            fillColor = barColor,
            trackColor = palette.trackBg,
            paceExpectedFraction = paceExpectedFraction,
            paceTickColor = tickColor,
            haloColor = haloColor,
            isRtl = isRtl,
            widthPx = barWidthPx,
            heightPx = barHeightPx
        )
        rv.setImageViewBitmap(barId, barBmp)

        val resetStr = bucket.formatCompactReset(nowEpochMs)
        if (resetStr.isNotEmpty()) {
            rv.setViewVisibility(resetId, View.VISIBLE)
            rv.setTextViewText(resetId, "↻ $resetStr")
            rv.setTextColor(resetId, palette.textMuted)
        } else {
            rv.setViewVisibility(resetId, View.GONE)
        }
    }

    // ==================== Active Chats Widget Rendering ====================

    private fun buildAgentRemoteViews(
        context: Context,
        tier: WidgetSizeTier,
        snapshot: AgentConversationsWidgetSnapshot,
        palette: WidgetPalette,
        nowEpochMs: Long,
        isRefreshing: Boolean
    ): RemoteViews {
        val layoutRes = when (tier) {
            WidgetSizeTier.COMPACT_2X2 -> R.layout.widget_agent_compact
            WidgetSizeTier.MEDIUM_4X2 -> R.layout.widget_agent_medium
            WidgetSizeTier.LARGE_4X4 -> R.layout.widget_agent_large
        }
        val rv = RemoteViews(context.packageName, layoutRes)

        rv.setInt(R.id.widget_root, "setBackgroundResource", palette.cardBgRes)
        val convsDeepLink = buildDeepLinkUri("conversations", snapshot.activeGatewayId)
        rv.setOnClickPendingIntent(R.id.widget_root, createActivityPendingIntent(context, convsDeepLink))

        val headerAccent = summaryBadgeColor(snapshot, palette)
        rv.setInt(R.id.widget_brand_icon, "setColorFilter", headerAccent)
        rv.setTextViewText(R.id.agent_header_title, "活跃对话".loc)
        rv.setTextColor(R.id.agent_header_title, palette.textPrimary)

        rv.setInt(R.id.widget_refresh_btn, "setColorFilter", palette.iconTint)
        rv.setOnClickPendingIntent(
            R.id.widget_refresh_btn,
            createRefreshPendingIntent(context, AgentStatusWidgetProvider::class.java, ACTION_REFRESH_AGENT)
        )

        // Multi-host badge (shown only when >1 paired gateway)
        if (!snapshot.activeHostLabel.isNullOrBlank() && snapshot.isPaired) {
            rv.setViewVisibility(R.id.agent_host_badge, View.VISIBLE)
            rv.setTextViewText(R.id.agent_host_badge, snapshot.activeHostLabel)
            rv.setTextColor(R.id.agent_host_badge, palette.textSecondary)
            if (tier != WidgetSizeTier.COMPACT_2X2) {
                rv.setInt(R.id.agent_host_badge, "setBackgroundResource", palette.pillNeutralBgRes)
            }
        } else {
            rv.setViewVisibility(R.id.agent_host_badge, View.GONE)
        }

        // Updated clock / stale badge
        val stale = snapshot.isStale(nowEpochMs)
        val updatedLabel = formatUpdatedOrStaleLabel(snapshot.updatedAtEpochMs, stale, isRefreshing)
        rv.setTextViewText(R.id.widget_updated_text, updatedLabel)
        rv.setTextColor(
            R.id.widget_updated_text,
            when {
                isRefreshing -> palette.accentBlue
                stale -> palette.accentAmber
                else -> palette.textMuted
            }
        )

        // Empty / Unpaired states
        val isUnpaired = !snapshot.isPaired
        val isEmpty = snapshot.items.isEmpty()
        if (isUnpaired || isEmpty) {
            when (tier) {
                WidgetSizeTier.COMPACT_2X2 -> {
                    rv.setViewVisibility(R.id.agent_summary_strip, View.GONE)
                    rv.setViewVisibility(R.id.chat_row_0, View.GONE)
                    rv.setViewVisibility(R.id.agent_footer_row, View.GONE)
                }
                WidgetSizeTier.MEDIUM_4X2 -> {
                    rv.setViewVisibility(R.id.agent_summary_text, View.GONE)
                    rv.setViewVisibility(R.id.agent_rows_container, View.GONE)
                }
                WidgetSizeTier.LARGE_4X4 -> {
                    rv.setViewVisibility(R.id.agent_pills_row, View.GONE)
                    rv.setViewVisibility(R.id.agent_section_divider, View.GONE)
                    rv.setViewVisibility(R.id.agent_rows_container, View.GONE)
                }
            }
            rv.setViewVisibility(R.id.widget_empty_container, View.VISIBLE)
            val (emptyTitle, emptySub) = when {
                isUnpaired -> "尚未配对网关".loc to "点击打开 App 扫码配对本机网关".loc
                snapshot.updatedAtEpochMs == 0L -> "等待同步对话".loc to "点击打开 App 同步最近活跃对话与任务状态".loc
                else -> "全部空闲".loc to "暂无活跃对话，轻点打开 Multigravity".loc
            }
            rv.setTextViewText(R.id.widget_empty_title, emptyTitle)
            rv.setTextColor(R.id.widget_empty_title, palette.textPrimary)
            rv.setTextViewText(R.id.widget_empty_subtitle, emptySub)
            rv.setTextColor(R.id.widget_empty_subtitle, palette.textSecondary)
            return rv
        }

        rv.setViewVisibility(R.id.widget_empty_container, View.GONE)

        when (tier) {
            WidgetSizeTier.COMPACT_2X2 -> {
                rv.setViewVisibility(R.id.agent_summary_strip, View.VISIBLE)
                rv.setViewVisibility(R.id.agent_footer_row, View.VISIBLE)
                val summaryColor = summaryBadgeColor(snapshot, palette)
                rv.setInt(R.id.agent_summary_dot, "setColorFilter", summaryColor)
                rv.setTextViewText(R.id.agent_summary_text, formatCompactSummaryBadge(snapshot))
                rv.setTextColor(R.id.agent_summary_text, summaryColor)

                val topSpec = listOf(
                    ChatRowIds(R.id.chat_row_0, R.id.chat_row_0_dot, R.id.chat_row_0_title, R.id.chat_row_0_meta, R.id.chat_row_0_status)
                )
                bindConversationRows(context, rv, topSpec, snapshot.items, palette, nowEpochMs, compactMeta = false)
            }
            WidgetSizeTier.MEDIUM_4X2 -> {
                rv.setViewVisibility(R.id.agent_rows_container, View.VISIBLE)
                rv.setViewVisibility(R.id.agent_summary_text, View.VISIBLE)
                val summaryColor = summaryBadgeColor(snapshot, palette)
                rv.setInt(R.id.agent_summary_text, "setBackgroundResource", palette.pillNeutralBgRes)
                rv.setTextViewText(R.id.agent_summary_text, formatCompactSummaryBadge(snapshot))
                rv.setTextColor(R.id.agent_summary_text, summaryColor)

                val rowSpecs = listOf(
                    ChatRowIds(R.id.chat_row_0, R.id.chat_row_0_dot, R.id.chat_row_0_title, R.id.chat_row_0_meta, R.id.chat_row_0_status),
                    ChatRowIds(R.id.chat_row_1, R.id.chat_row_1_dot, R.id.chat_row_1_title, R.id.chat_row_1_meta, R.id.chat_row_1_status),
                    ChatRowIds(R.id.chat_row_2, R.id.chat_row_2_dot, R.id.chat_row_2_title, R.id.chat_row_2_meta, R.id.chat_row_2_status)
                )
                bindConversationRows(context, rv, rowSpecs, snapshot.items, palette, nowEpochMs, compactMeta = true)
            }
            WidgetSizeTier.LARGE_4X4 -> {
                rv.setViewVisibility(R.id.agent_pills_row, View.VISIBLE)
                rv.setViewVisibility(R.id.agent_section_divider, View.VISIBLE)
                rv.setViewVisibility(R.id.agent_rows_container, View.VISIBLE)
                rv.setInt(R.id.agent_section_divider, "setBackgroundColor", palette.divider)

                bindSummaryPill(rv, R.id.pill_action, R.id.pill_action_dot, R.id.pill_action_text, snapshot.actionCount, "待审批".loc, palette.accentAmber, palette)
                bindSummaryPill(rv, R.id.pill_running, R.id.pill_running_dot, R.id.pill_running_text, snapshot.runningCount, "运行中".loc, palette.accentBlue, palette)
                bindSummaryPill(rv, R.id.pill_error, R.id.pill_error_dot, R.id.pill_error_text, snapshot.errorCount, "异常".loc, palette.accentRed, palette)
                bindSummaryPill(rv, R.id.pill_unread, R.id.pill_unread_dot, R.id.pill_unread_text, snapshot.unreadCount, "未读".loc, palette.accentIndigo, palette)

                val rowSpecs = listOf(
                    ChatRowIds(R.id.chat_row_0, R.id.chat_row_0_dot, R.id.chat_row_0_title, R.id.chat_row_0_meta, R.id.chat_row_0_status),
                    ChatRowIds(R.id.chat_row_1, R.id.chat_row_1_dot, R.id.chat_row_1_title, R.id.chat_row_1_meta, R.id.chat_row_1_status),
                    ChatRowIds(R.id.chat_row_2, R.id.chat_row_2_dot, R.id.chat_row_2_title, R.id.chat_row_2_meta, R.id.chat_row_2_status),
                    ChatRowIds(R.id.chat_row_3, R.id.chat_row_3_dot, R.id.chat_row_3_title, R.id.chat_row_3_meta, R.id.chat_row_3_status),
                    ChatRowIds(R.id.chat_row_4, R.id.chat_row_4_dot, R.id.chat_row_4_title, R.id.chat_row_4_meta, R.id.chat_row_4_status)
                )
                bindConversationRows(context, rv, rowSpecs, snapshot.items, palette, nowEpochMs, compactMeta = false)
            }
        }

        return rv
    }

    private data class ChatRowIds(
        val containerId: Int,
        val dotId: Int,
        val titleId: Int,
        val metaId: Int,
        val statusId: Int
    )

    private fun bindSummaryPill(
        rv: RemoteViews,
        pillId: Int,
        dotId: Int,
        textId: Int,
        count: Int,
        label: String,
        activeColor: Int,
        palette: WidgetPalette
    ) {
        rv.setInt(pillId, "setBackgroundResource", palette.pillNeutralBgRes)
        val dotColor = if (count > 0) activeColor else palette.textMuted
        val textColor = if (count > 0) activeColor else palette.textMuted
        rv.setInt(dotId, "setColorFilter", dotColor)
        rv.setTextViewText(textId, "$count $label")
        rv.setTextColor(textId, textColor)
    }

    private fun bindConversationRows(
        context: Context,
        rv: RemoteViews,
        rowSpecs: List<ChatRowIds>,
        items: List<AgentWidgetConversationItem>,
        palette: WidgetPalette,
        nowEpochMs: Long,
        compactMeta: Boolean
    ) {
        val justNow = "刚刚".loc
        for (i in rowSpecs.indices) {
            val spec = rowSpecs[i]
            val item = items.getOrNull(i)
            if (item == null) {
                rv.setViewVisibility(spec.containerId, View.GONE)
                continue
            }
            rv.setViewVisibility(spec.containerId, View.VISIBLE)
            rv.setInt(spec.containerId, "setBackgroundResource", palette.tileBgRes)

            val statusColor = palette.statusColor(item.status)
            rv.setInt(spec.dotId, "setColorFilter", statusColor)

            val title = item.title.ifBlank { "未命名会话".loc }
            rv.setTextViewText(spec.titleId, title)
            rv.setTextColor(spec.titleId, palette.textPrimary)

            val age = WidgetSnapshotBuilder.formatCompactAge(item.lastModifiedEpochMs, nowEpochMs, justNow)
            val metaText = if (compactMeta) {
                item.workspaceName.takeIf { it.isNotBlank() && it != "Chat" } ?: age
            } else {
                buildList {
                    if (item.workspaceName.isNotBlank()) add(item.workspaceName)
                    if (item.hasSwarm && item.swarmWorkingCount > 0) {
                        add("Swarm ${item.swarmWorkingCount}")
                    } else if (item.stepCount > 0) {
                        add("${item.stepCount} ${"步".loc}")
                    }
                    if (age.isNotEmpty()) add(age)
                }.joinToString(" · ")
            }
            rv.setTextViewText(spec.metaId, metaText)
            rv.setTextColor(spec.metaId, palette.textMuted)

            val statusText = localizedStatusLabel(item.status)
            rv.setTextViewText(spec.statusId, statusText)
            rv.setTextColor(spec.statusId, statusColor)

            val rowDeepLink = buildDeepLinkUri("cascade/${Uri.encode(item.id)}", item.gatewayId)
            rv.setOnClickPendingIntent(spec.containerId, createActivityPendingIntent(context, rowDeepLink))
        }
    }

    private fun localizedStatusLabel(status: AgentWidgetConversationStatus): String = when (status) {
        AgentWidgetConversationStatus.ACTION -> "待审批".loc
        AgentWidgetConversationStatus.RUNNING -> "运行中".loc
        AgentWidgetConversationStatus.ERROR -> "异常".loc
        AgentWidgetConversationStatus.UNREAD -> "未读".loc
        AgentWidgetConversationStatus.CANCELLED -> "已取消".loc
        AgentWidgetConversationStatus.IDLE -> "空闲".loc
    }

    private fun formatCompactSummaryBadge(snapshot: AgentConversationsWidgetSnapshot): String = when {
        snapshot.actionCount > 0 -> "${snapshot.actionCount} ${"待审批".loc}"
        snapshot.runningCount > 0 -> "${snapshot.runningCount} ${"运行中".loc}"
        snapshot.errorCount > 0 -> "${snapshot.errorCount} ${"异常".loc}"
        snapshot.unreadCount > 0 -> "${snapshot.unreadCount} ${"未读".loc}"
        else -> "全部空闲".loc
    }

    private fun summaryBadgeColor(snapshot: AgentConversationsWidgetSnapshot, palette: WidgetPalette): Int = when {
        snapshot.actionCount > 0 -> palette.accentAmber
        snapshot.errorCount > 0 -> palette.accentRed
        snapshot.runningCount > 0 -> palette.accentBlue
        snapshot.unreadCount > 0 -> palette.accentIndigo
        else -> palette.textSecondary
    }

    private fun formatUpdatedOrStaleLabel(
        updatedAtEpochMs: Long,
        stale: Boolean,
        isRefreshing: Boolean
    ): String {
        if (isRefreshing) return "更新中…".loc
        val clock = WidgetSnapshotBuilder.formatUpdatedClock(updatedAtEpochMs)
        return when {
            stale && clock.isNotEmpty() -> "$clock · ${"数据可能滞后".loc}"
            stale -> "数据可能滞后".loc
            else -> clock
        }
    }

    private fun buildDeepLinkUri(path: String, gatewayId: String?): Uri {
        val base = "antigravity://$path"
        val cleanGw = gatewayId?.trim()?.takeIf { it.isNotEmpty() && it != "demo" }
        return if (cleanGw != null) {
            Uri.parse("$base?gw=${Uri.encode(cleanGw)}")
        } else {
            Uri.parse(base)
        }
    }

    private fun createActivityPendingIntent(context: Context, uri: Uri): PendingIntent {
        val intent = Intent(Intent.ACTION_VIEW, uri, context.applicationContext, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP or Intent.FLAG_ACTIVITY_SINGLE_TOP
        }
        val requestCode = uri.toString().hashCode() and 0x7FFFFFFF
        return PendingIntent.getActivity(
            context.applicationContext,
            requestCode,
            intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )
    }

    private fun createRefreshPendingIntent(
        context: Context,
        providerClass: Class<*>,
        action: String
    ): PendingIntent {
        val intent = Intent(context.applicationContext, providerClass).apply {
            this.action = action
        }
        val requestCode = action.hashCode() and 0x7FFFFFFF
        return PendingIntent.getBroadcast(
            context.applicationContext,
            requestCode,
            intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )
    }
}
