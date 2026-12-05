package com.antigravity.mobile.data.service

import android.content.Context
import android.content.SharedPreferences

/**
 * 全生命周期一次性功能发现气泡的状态协调器（跨重连 / 解除配对持久保留，存于独立 SharedPreferences）。
 *
 * 规则：
 * 1. 所有发现气泡全生命周期最多展示 1 次；
 * 2. 至少距首次使用 24 小时后才允许弹出（新用户首日保持清爽，不打扰）；
 * 3. 若用户在弹出前已自行触发过该功能，则永久跳过，不再打扰；
 * 4. 严格错峰：单次会话（进程）首页最多展示 1 条，不与左右滑卡片提示或底部模型长按气泡同屏竞争。
 */
object DiscoveryTooltipManager {
    private const val PREFS_NAME = "antigravity_tips"
    private const val KEY_APP_FIRST_LAUNCH_AT_MS = "app_first_launch_at_ms"
    private const val KEY_MODEL_LONG_PRESS_TIP = "has_seen_model_long_press_tooltip"
    private const val KEY_FAVORITE_MODELS_TIP = "has_seen_favorite_models_tooltip"
    private const val KEY_WORKSPACE_FILTER_TIP = "has_seen_workspace_filter_tooltip"
    private const val KEY_CHAT_TOOLS_PERMISSION_TIP = "has_seen_chat_tools_permission_tooltip"

    internal const val MATURITY_INTERVAL_MS = 24L * 60L * 60L * 1000L

    @Volatile
    private var hasShownHomeTipThisSession: Boolean = false

    @Volatile
    private var hasShownChatDiscoveryTipThisSession: Boolean = false

    private fun prefs(context: Context): SharedPreferences =
        context.applicationContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)

    internal fun resetSessionStateForTest() {
        hasShownHomeTipThisSession = false
        hasShownChatDiscoveryTipThisSession = false
    }

    fun ensureFirstLaunchRecorded(context: Context, nowMs: Long = System.currentTimeMillis()): Long {
        val sp = prefs(context)
        val existing = sp.getLong(KEY_APP_FIRST_LAUNCH_AT_MS, 0L)
        if (existing > 0L) return existing
        sp.edit().putLong(KEY_APP_FIRST_LAUNCH_AT_MS, nowMs).apply()
        return nowMs
    }

    fun isMatureForDiscovery(context: Context, nowMs: Long = System.currentTimeMillis()): Boolean {
        val first = ensureFirstLaunchRecorded(context, nowMs)
        return (nowMs - first) >= MATURITY_INTERVAL_MS
    }

    fun hasSeenModelLongPressTip(context: Context): Boolean =
        prefs(context).getBoolean(KEY_MODEL_LONG_PRESS_TIP, false)

    fun hasSeenFavoriteModelsTip(context: Context): Boolean =
        prefs(context).getBoolean(KEY_FAVORITE_MODELS_TIP, false)

    fun hasSeenWorkspaceFilterTip(context: Context): Boolean =
        prefs(context).getBoolean(KEY_WORKSPACE_FILTER_TIP, false)

    fun hasSeenChatToolsPermissionTip(context: Context): Boolean =
        prefs(context).getBoolean(KEY_CHAT_TOOLS_PERMISSION_TIP, false)

    /** 首页本次启动若播放了首卡滑动提示动画，占用本次首页教学名额，避免与发现气泡重叠。 */
    fun noteHomeSwipeHintPlayedThisSession() {
        hasShownHomeTipThisSession = true
    }

    fun canShowWorkspaceFilterTip(context: Context, nowMs: Long = System.currentTimeMillis()): Boolean {
        if (hasShownHomeTipThisSession) return false
        if (hasSeenWorkspaceFilterTip(context)) return false
        return isMatureForDiscovery(context, nowMs)
    }

    fun canShowFavoriteModelsTip(
        context: Context,
        hasLiveCatalog: Boolean,
        isCustomized: Boolean,
        shownModelTipThisVisit: Boolean,
        nowMs: Long = System.currentTimeMillis()
    ): Boolean {
        if (shownModelTipThisVisit) return false
        if (hasShownChatDiscoveryTipThisSession) return false
        if (hasSeenFavoriteModelsTip(context)) return false
        if (!hasSeenModelLongPressTip(context)) return false
        if (!hasLiveCatalog || isCustomized) return false
        return isMatureForDiscovery(context, nowMs)
    }

    fun canShowChatToolsPermissionTip(
        context: Context,
        shownModelTipThisVisit: Boolean,
        nowMs: Long = System.currentTimeMillis()
    ): Boolean {
        if (shownModelTipThisVisit) return false
        if (hasShownChatDiscoveryTipThisSession) return false
        if (hasSeenChatToolsPermissionTip(context)) return false
        if (!hasSeenModelLongPressTip(context)) return false
        return isMatureForDiscovery(context, nowMs)
    }

    fun markWorkspaceFilterTipSeen(context: Context, markSessionShown: Boolean = false) {
        prefs(context).edit().putBoolean(KEY_WORKSPACE_FILTER_TIP, true).apply()
        if (markSessionShown) {
            hasShownHomeTipThisSession = true
        }
    }

    fun markFavoriteModelsTipSeen(context: Context, markSessionShown: Boolean = false) {
        prefs(context).edit().putBoolean(KEY_FAVORITE_MODELS_TIP, true).apply()
        if (markSessionShown) {
            hasShownChatDiscoveryTipThisSession = true
        }
    }

    fun markChatToolsPermissionTipSeen(context: Context, markSessionShown: Boolean = false) {
        prefs(context).edit().putBoolean(KEY_CHAT_TOOLS_PERMISSION_TIP, true).apply()
        if (markSessionShown) {
            hasShownChatDiscoveryTipThisSession = true
        }
    }

    fun markModelLongPressTipSeen(context: Context) {
        prefs(context).edit().putBoolean(KEY_MODEL_LONG_PRESS_TIP, true).apply()
    }
}
