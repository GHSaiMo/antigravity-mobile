package com.antigravity.mobile.tile

import android.app.PendingIntent
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.service.quicksettings.Tile
import android.service.quicksettings.TileService
import com.antigravity.mobile.MainActivity
import com.antigravity.mobile.data.service.ControlDeepLinkPolicy
import com.antigravity.mobile.data.service.ControlNewChatTarget
import com.antigravity.mobile.data.service.ControlRouteAction
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc

/**
 * Shared base for Multigravity Android Quick Settings Tiles.
 * Routes clicks cleanly via [ControlDeepLinkPolicy] semantic deep links and uses the
 * Android 14+ (`PendingIntent`) `startActivityAndCollapse` API to remain compliant on targetSdk 36.
 */
abstract class BaseMultigravityTileService : TileService() {

    protected abstract val requestCode: Int
    protected abstract fun targetDeepLinkUri(): Uri
    protected abstract fun tileTitle(): String
    protected abstract fun tileSubtitle(isPaired: Boolean): String

    override fun onStartListening() {
        super.onStartListening()
        L10n.init(applicationContext)
        updateTileAppearance()
    }

    override fun onClick() {
        super.onClick()
        L10n.init(applicationContext)
        val launchIntent = Intent(Intent.ACTION_VIEW, targetDeepLinkUri(), applicationContext, MainActivity::class.java).apply {
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP or Intent.FLAG_ACTIVITY_SINGLE_TOP)
        }
        val launch = {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
                val pendingIntent = PendingIntent.getActivity(
                    applicationContext,
                    requestCode,
                    launchIntent,
                    PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
                )
                startActivityAndCollapse(pendingIntent)
            } else {
                @Suppress("DEPRECATION")
                startActivityAndCollapse(launchIntent)
            }
        }
        if (isLocked) {
            unlockAndRun { launch() }
        } else {
            launch()
        }
    }

    private fun updateTileAppearance() {
        val tile = qsTile ?: return
        val isPaired = runCatching { PreferencesManager.shared(applicationContext).isPaired() }.getOrDefault(false)
        tile.label = tileTitle()
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            tile.subtitle = tileSubtitle(isPaired)
        }
        tile.state = if (isPaired) Tile.STATE_ACTIVE else Tile.STATE_INACTIVE
        tile.updateTile()
    }
}

class PendingApprovalTileService : BaseMultigravityTileService() {
    override val requestCode: Int = 9401
    override fun targetDeepLinkUri(): Uri = ControlDeepLinkPolicy.deepLinkUri(ControlRouteAction.PENDING_APPROVAL)
    override fun tileTitle(): String = "待审批".loc
    override fun tileSubtitle(isPaired: Boolean): String =
        if (isPaired) "跳转待处理会话".loc else "请先配对网关".loc
}

class QuickNewChatTileService : BaseMultigravityTileService() {
    override val requestCode: Int = 9402
    override fun targetDeepLinkUri(): Uri = ControlDeepLinkPolicy.deepLinkUri(
        action = ControlRouteAction.NEW_CHAT,
        newChatTarget = ControlNewChatTarget.DEFAULT_WORKSPACE
    )
    override fun tileTitle(): String = "快捷新建".loc
    override fun tileSubtitle(isPaired: Boolean): String =
        if (isPaired) "新建 Agent 会话".loc else "请先配对网关".loc
}

class ActiveSessionTileService : BaseMultigravityTileService() {
    override val requestCode: Int = 9403
    override fun targetDeepLinkUri(): Uri = ControlDeepLinkPolicy.deepLinkUri(ControlRouteAction.ACTIVE_SESSION)
    override fun tileTitle(): String = "当前会话".loc
    override fun tileSubtitle(isPaired: Boolean): String =
        if (isPaired) "继续运行中会话".loc else "请先配对网关".loc
}
