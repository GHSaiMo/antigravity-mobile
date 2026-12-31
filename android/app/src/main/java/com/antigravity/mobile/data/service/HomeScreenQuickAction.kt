package com.antigravity.mobile.data.service

import android.content.Context
import android.content.Intent
import android.net.Uri
import android.util.Log
import androidx.annotation.DrawableRes
import androidx.core.content.pm.ShortcutInfoCompat
import androidx.core.content.pm.ShortcutManagerCompat
import androidx.core.graphics.drawable.IconCompat
import com.antigravity.mobile.MainActivity
import com.antigravity.mobile.MultigravityApplication
import com.antigravity.mobile.R
import com.antigravity.mobile.ui.util.DocumentScannerHelper
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch

/**
 * Dynamic Android Home Screen App Shortcuts aligned with iOS `HomeScreenQuickAction` and unified
 * with `multigravity://` deep links so long-press icon actions, pinned desktop shortcuts, and
 * external automation (Tasker / NFC / ADB) share one execution path.
 */
enum class HomeScreenQuickAction(
    val shortcutId: String,
    val urlHost: String,
    val labelKey: String,
    @get:DrawableRes val iconRes: Int,
) {
    NEW_CHAT(
        shortcutId = "com.antigravity.mobile.shortcut.new-chat",
        urlHost = "new-chat",
        labelKey = "新建对话",
        iconRes = R.drawable.ic_shortcut_new_chat,
    ),
    NEW_WORKSPACE(
        shortcutId = "com.antigravity.mobile.shortcut.new-workspace",
        urlHost = "new-workspace",
        labelKey = "新建工作区会话",
        iconRes = R.drawable.ic_shortcut_new_workspace,
    ),
    CAMERA(
        shortcutId = "com.antigravity.mobile.shortcut.camera",
        urlHost = "camera",
        labelKey = "拍照提问",
        iconRes = R.drawable.ic_shortcut_camera,
    ),
    SCAN(
        shortcutId = "com.antigravity.mobile.shortcut.scan",
        urlHost = "scan",
        labelKey = "扫描文稿",
        iconRes = R.drawable.ic_shortcut_scan,
    ),
    QUOTA(
        shortcutId = "com.antigravity.mobile.shortcut.quota",
        urlHost = "quota",
        labelKey = "查看额度",
        iconRes = R.drawable.ic_shortcut_quota,
    );

    /** Canonical deep-link URI (`multigravity://<urlHost>`). */
    val deepLinkUri: String
        get() = "multigravity://$urlHost"

    fun localizedLabel(): String = labelKey.loc

    /** One-shot capture/input action triggered immediately after `ChatScreen` mounts. */
    enum class ChatLaunchAction {
        CAMERA,
        DOCUMENT_SCANNER,
        DICTATE,
    }

    companion object {
        private const val TAG = "HomeScreenQuickAction"
        const val EXTRA_SHORTCUT_ID = "com.antigravity.mobile.extra.SHORTCUT_ID"

        private val syncLock = Any()

        @Volatile
        private var lastSyncedSignature: String? = null

        fun fromUrlHost(host: String?): HomeScreenQuickAction? {
            return when (host?.trim()?.lowercase()) {
                "new-chat", "newchat", "chat" -> NEW_CHAT
                "new-workspace", "newworkspace", "workspace" -> NEW_WORKSPACE
                "camera", "photo", "take-photo" -> CAMERA
                "scan", "scan-document", "scanner" -> SCAN
                "quota" -> QUOTA
                else -> null
            }
        }

        fun fromShortcutId(shortcutId: String?): HomeScreenQuickAction? {
            val clean = shortcutId?.trim().orEmpty()
            if (clean.isEmpty()) return null
            return entries.firstOrNull { it.shortcutId == clean }
        }

        /**
         * Returns up to 4 dynamic launcher shortcuts:
         * - Devices with Google Play Services / ML Kit Document Scanner match iOS 1:1
         *   (`NEW_CHAT`, `NEW_WORKSPACE`, `CAMERA`, `SCAN`).
         * - Non-GMS devices automatically replace the 4th slot with `QUOTA` so users never hit
         *   an unsupported scanner entry.
         */
        fun resolveVisibleShortcuts(documentScannerSupported: Boolean): List<HomeScreenQuickAction> {
            return if (documentScannerSupported) {
                listOf(NEW_CHAT, NEW_WORKSPACE, CAMERA, SCAN)
            } else {
                listOf(NEW_CHAT, NEW_WORKSPACE, CAMERA, QUOTA)
            }
        }

        fun buildShortcutIntent(context: Context, action: HomeScreenQuickAction): Intent {
            return Intent(Intent.ACTION_VIEW, Uri.parse(action.deepLinkUri)).apply {
                setClass(context, MainActivity::class.java)
                putExtra(EXTRA_SHORTCUT_ID, action.shortcutId)
                addFlags(Intent.FLAG_ACTIVITY_CLEAR_TOP or Intent.FLAG_ACTIVITY_SINGLE_TOP)
            }
        }

        fun reportUsed(context: Context, shortcutId: String?) {
            val id = shortcutId?.trim().orEmpty()
            if (id.isEmpty()) return
            runCatching {
                ShortcutManagerCompat.reportShortcutUsed(context.applicationContext, id)
            }.onFailure { err ->
                Log.w(TAG, "Failed to report shortcut usage for $id: ${err.message}")
            }
        }

        /**
         * Asynchronously refreshes dynamic launcher shortcuts (and any matching pinned shortcuts)
         * off the main thread so disk-backed `L10n` asset loads and `ShortcutManager` binder calls
         * never block UI rendering or trip StrictMode.
         */
        fun syncDynamicShortcutsAsync(context: Context, force: Boolean = false) {
            val appCtx = context.applicationContext ?: context
            MultigravityApplication.appScope.launch(Dispatchers.IO) {
                syncDynamicShortcuts(appCtx, force = force)
            }
        }

        fun syncDynamicShortcuts(context: Context, force: Boolean = false) {
            val appCtx = context.applicationContext ?: context
            synchronized(syncLock) {
                runCatching {
                    L10n.init(appCtx)
                    val scannerSupported = DocumentScannerHelper.isSupported(appCtx)
                    val maxAllowed = ShortcutManagerCompat.getMaxShortcutCountPerActivity(appCtx)
                        .takeIf { it > 0 } ?: 4
                    val visibleActions = resolveVisibleShortcuts(scannerSupported).take(maxAllowed)

                    val desiredSpecs = visibleActions.mapIndexed { index, action ->
                        val label = action.localizedLabel()
                        ShortcutSpec(
                            action = action,
                            label = label,
                            rank = index,
                        )
                    }
                    val signature = buildString {
                        append(L10n.currentLang.name)
                        append('|')
                        append(scannerSupported)
                        for (spec in desiredSpecs) {
                            append('|')
                            append(spec.action.shortcutId)
                            append('=')
                            append(spec.label)
                        }
                    }

                    if (!force && lastSyncedSignature == signature) {
                        return
                    }

                    val existingDynamic = ShortcutManagerCompat.getDynamicShortcuts(appCtx)
                    val alreadyMatchesDynamic = existingDynamic.size == desiredSpecs.size &&
                        existingDynamic.sortedBy { it.rank }.zip(desiredSpecs).all { (existing, spec) ->
                            existing.id == spec.action.shortcutId &&
                                existing.shortLabel?.toString() == spec.label &&
                                existing.longLabel?.toString() == spec.label
                        }

                    if (!alreadyMatchesDynamic || force) {
                        val shortcutInfos = desiredSpecs.map { spec ->
                            buildShortcutInfo(appCtx, spec.action, spec.label, spec.rank)
                        }
                        ShortcutManagerCompat.setDynamicShortcuts(appCtx, shortcutInfos)
                    }

                    // Keep labels fresh for any shortcuts the user pinned to their home screen.
                    val existingPinned = ShortcutManagerCompat.getShortcuts(
                        appCtx,
                        ShortcutManagerCompat.FLAG_MATCH_PINNED
                    )
                    if (existingPinned.isNotEmpty()) {
                        val pinnedUpdates = existingPinned.mapNotNull { pinned ->
                            val action = fromShortcutId(pinned.id) ?: return@mapNotNull null
                            val desiredLabel = action.localizedLabel()
                            if (pinned.shortLabel?.toString() == desiredLabel &&
                                pinned.longLabel?.toString() == desiredLabel
                            ) {
                                return@mapNotNull null
                            }
                            buildShortcutInfo(appCtx, action, desiredLabel, pinned.rank)
                        }
                        if (pinnedUpdates.isNotEmpty()) {
                            ShortcutManagerCompat.updateShortcuts(appCtx, pinnedUpdates)
                        }
                    }

                    lastSyncedSignature = signature
                }.onFailure { err ->
                    Log.w(TAG, "Failed to sync dynamic launcher shortcuts: ${err.message}")
                }
            }
        }

        private fun buildShortcutInfo(
            context: Context,
            action: HomeScreenQuickAction,
            label: String,
            rank: Int,
        ): ShortcutInfoCompat {
            return ShortcutInfoCompat.Builder(context, action.shortcutId)
                .setShortLabel(label)
                .setLongLabel(label)
                .setIcon(IconCompat.createWithResource(context, action.iconRes))
                .setIntent(buildShortcutIntent(context, action))
                .setRank(rank)
                .build()
        }

        private data class ShortcutSpec(
            val action: HomeScreenQuickAction,
            val label: String,
            val rank: Int,
        )
    }
}
