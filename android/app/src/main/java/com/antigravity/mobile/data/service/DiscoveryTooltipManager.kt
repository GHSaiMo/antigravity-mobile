package com.antigravity.mobile.data.service

import android.content.Context
import android.content.SharedPreferences
import java.util.WeakHashMap
import java.util.concurrent.Executors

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

    private data class CachedTipState(
        var loadedFromDisk: Boolean = false,
        var firstLaunchAtMs: Long = 0L,
        var modelLongPressTipSeen: Boolean = false,
        var favoriteModelsTipSeen: Boolean = false,
        var workspaceFilterTipSeen: Boolean = false,
        var chatToolsPermissionTipSeen: Boolean = false
    )

    private val cacheLock = Any()
    private val stateByContext = WeakHashMap<Context, CachedTipState>()
    private val ioExecutor = Executors.newSingleThreadExecutor { runnable ->
        Thread(runnable, "mgy-discovery-tips-io").apply { isDaemon = true }
    }

    @Volatile
    private var hasShownHomeTipThisSession: Boolean = false

    @Volatile
    private var hasShownChatDiscoveryTipThisSession: Boolean = false

    private fun resolveAppContext(context: Context): Context =
        context.applicationContext ?: context

    private fun prefs(context: Context): SharedPreferences =
        resolveAppContext(context).getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)

    private fun stateForLocked(appCtx: Context): CachedTipState =
        stateByContext.getOrPut(appCtx) { CachedTipState() }

    /**
     * 水合并返回状态快照；首次读取由调用方在 Dispatchers.IO 触发，水合后全会话命中内存快照、零磁盘 I/O。
     */
    private fun snapshotFor(context: Context): CachedTipState {
        val appCtx = resolveAppContext(context)
        synchronized(cacheLock) {
            val existing = stateByContext[appCtx]
            if (existing != null && existing.loadedFromDisk) {
                return existing.copy()
            }
        }
        val sp = prefs(appCtx)
        val diskFirstLaunch = sp.getLong(KEY_APP_FIRST_LAUNCH_AT_MS, 0L)
        val diskModelLongPress = sp.getBoolean(KEY_MODEL_LONG_PRESS_TIP, false)
        val diskFavoriteModels = sp.getBoolean(KEY_FAVORITE_MODELS_TIP, false)
        val diskWorkspaceFilter = sp.getBoolean(KEY_WORKSPACE_FILTER_TIP, false)
        val diskChatToolsPerm = sp.getBoolean(KEY_CHAT_TOOLS_PERMISSION_TIP, false)
        return synchronized(cacheLock) {
            val state = stateForLocked(appCtx)
            if (!state.loadedFromDisk) {
                if (diskFirstLaunch > 0L && (state.firstLaunchAtMs <= 0L || diskFirstLaunch < state.firstLaunchAtMs)) {
                    state.firstLaunchAtMs = diskFirstLaunch
                }
                state.modelLongPressTipSeen = state.modelLongPressTipSeen || diskModelLongPress
                state.favoriteModelsTipSeen = state.favoriteModelsTipSeen || diskFavoriteModels
                state.workspaceFilterTipSeen = state.workspaceFilterTipSeen || diskWorkspaceFilter
                state.chatToolsPermissionTipSeen = state.chatToolsPermissionTipSeen || diskChatToolsPerm
                state.loadedFromDisk = true
            }
            state.copy()
        }
    }

    private fun persistBooleanAsync(appCtx: Context, key: String, value: Boolean) {
        ioExecutor.execute {
            prefs(appCtx).edit().putBoolean(key, value).apply()
        }
    }

    private fun persistFirstLaunchAsync(appCtx: Context, nowMs: Long) {
        ioExecutor.execute {
            val sp = prefs(appCtx)
            if (sp.getLong(KEY_APP_FIRST_LAUNCH_AT_MS, 0L) <= 0L) {
                sp.edit().putLong(KEY_APP_FIRST_LAUNCH_AT_MS, nowMs).apply()
            }
        }
    }

    internal fun flushPendingIoForTest() {
        ioExecutor.submit {}.get()
    }

    internal fun resetSessionStateForTest() {
        flushPendingIoForTest()
        synchronized(cacheLock) {
            stateByContext.clear()
        }
        hasShownHomeTipThisSession = false
        hasShownChatDiscoveryTipThisSession = false
    }

    fun ensureFirstLaunchRecorded(context: Context, nowMs: Long = System.currentTimeMillis()): Long {
        val appCtx = resolveAppContext(context)
        val snap = snapshotFor(appCtx)
        if (snap.firstLaunchAtMs > 0L) return snap.firstLaunchAtMs
        var shouldPersist = false
        val resolved = synchronized(cacheLock) {
            val state = stateForLocked(appCtx)
            if (state.firstLaunchAtMs > 0L) {
                state.firstLaunchAtMs
            } else {
                state.firstLaunchAtMs = nowMs
                shouldPersist = true
                nowMs
            }
        }
        if (shouldPersist) {
            persistFirstLaunchAsync(appCtx, resolved)
        }
        return resolved
    }

    fun isMatureForDiscovery(context: Context, nowMs: Long = System.currentTimeMillis()): Boolean {
        val first = ensureFirstLaunchRecorded(context, nowMs)
        return (nowMs - first) >= MATURITY_INTERVAL_MS
    }

    fun hasSeenModelLongPressTip(context: Context): Boolean =
        snapshotFor(context).modelLongPressTipSeen

    fun hasSeenFavoriteModelsTip(context: Context): Boolean =
        snapshotFor(context).favoriteModelsTipSeen

    fun hasSeenWorkspaceFilterTip(context: Context): Boolean =
        snapshotFor(context).workspaceFilterTipSeen

    fun hasSeenChatToolsPermissionTip(context: Context): Boolean =
        snapshotFor(context).chatToolsPermissionTipSeen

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
        val appCtx = resolveAppContext(context)
        synchronized(cacheLock) {
            stateForLocked(appCtx).workspaceFilterTipSeen = true
        }
        persistBooleanAsync(appCtx, KEY_WORKSPACE_FILTER_TIP, true)
        if (markSessionShown) {
            hasShownHomeTipThisSession = true
        }
    }

    fun markFavoriteModelsTipSeen(context: Context, markSessionShown: Boolean = false) {
        val appCtx = resolveAppContext(context)
        synchronized(cacheLock) {
            stateForLocked(appCtx).favoriteModelsTipSeen = true
        }
        persistBooleanAsync(appCtx, KEY_FAVORITE_MODELS_TIP, true)
        if (markSessionShown) {
            hasShownChatDiscoveryTipThisSession = true
        }
    }

    fun markChatToolsPermissionTipSeen(context: Context, markSessionShown: Boolean = false) {
        val appCtx = resolveAppContext(context)
        synchronized(cacheLock) {
            stateForLocked(appCtx).chatToolsPermissionTipSeen = true
        }
        persistBooleanAsync(appCtx, KEY_CHAT_TOOLS_PERMISSION_TIP, true)
        if (markSessionShown) {
            hasShownChatDiscoveryTipThisSession = true
        }
    }

    fun markModelLongPressTipSeen(context: Context) {
        val appCtx = resolveAppContext(context)
        synchronized(cacheLock) {
            stateForLocked(appCtx).modelLongPressTipSeen = true
        }
        persistBooleanAsync(appCtx, KEY_MODEL_LONG_PRESS_TIP, true)
    }
}
