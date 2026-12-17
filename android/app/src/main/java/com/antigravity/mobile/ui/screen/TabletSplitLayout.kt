package com.antigravity.mobile.ui.screen

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.MenuOpen
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.ChatBubbleOutline
import androidx.compose.material.icons.filled.Menu
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.ConversationStatus
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.loc

/**
 * Pure responsive breakpoint & column sizing policy for Android tablet / foldable two-pane split
 * layout, aligned with iOS `ConversationListView.usesSplitLayout` / `splitColumnMetrics`.
 */
object TabletSplitLayoutConfig {
    const val SPLIT_MIN_WIDTH_DP = 700
    const val SPLIT_MIN_HEIGHT_DP = 500
    const val WIDE_TABLET_WIDTH_DP = 1020
    const val MIN_SIDEBAR_WIDTH_DP = 316
    const val MAX_SIDEBAR_WIDTH_DP = 380

    /**
     * Activates two-pane split layout only when:
     * 1. The user has not disabled tablet split layout on this device;
     * 2. Window width is at least 700 dp (matching iOS `width >= 700 pt`);
     * 3. Window height is at least 500 dp (excludes regular phones rotated to landscape whose
     *    height is ~360–448 dp, while supporting tablets, unfolded foldables, and desktop windows).
     */
    fun shouldUseSplitLayout(
        windowWidthDp: Int,
        windowHeightDp: Int,
        enabled: Boolean
    ): Boolean {
        if (!enabled) return false
        return windowWidthDp >= SPLIT_MIN_WIDTH_DP && windowHeightDp >= SPLIT_MIN_HEIGHT_DP
    }

    /**
     * Reveals the device-local split layout toggle in Settings only on devices whose display can
     * reach two-pane geometry (tablets / unfolded foldables / wide windows), or when the user has
     * previously turned it off so they can always re-enable it. Phones see zero extra setting rows.
     */
    fun shouldShowSplitLayoutSetting(
        screenWidthDp: Int,
        screenHeightDp: Int,
        currentlyEnabled: Boolean
    ): Boolean {
        if (!currentlyEnabled) return true
        val longSide = maxOf(screenWidthDp, screenHeightDp)
        val shortSide = minOf(screenWidthDp, screenHeightDp)
        return longSide >= SPLIT_MIN_WIDTH_DP && shortSide >= SPLIT_MIN_HEIGHT_DP
    }

    /**
     * Activates the embedded Desktop Workbench WebView only on wide tablet / foldable geometry
     * when the user is paired to a real gateway (never in Demo Mode or unpaired) and explicitly
     * opted into Desktop Workbench mode.
     */
    fun shouldUseDesktopWorkbench(
        windowWidthDp: Int,
        windowHeightDp: Int,
        enabled: Boolean,
        isPaired: Boolean,
        isDemoMode: Boolean
    ): Boolean {
        if (!enabled || !isPaired || isDemoMode) return false
        return windowWidthDp >= SPLIT_MIN_WIDTH_DP && windowHeightDp >= SPLIT_MIN_HEIGHT_DP
    }

    /**
     * Reveals the Desktop Workbench toggle in Settings strictly on tablet/wide-screen devices
     * that are paired to a real gateway (hidden on phones, unpaired sessions, and Demo Mode).
     */
    fun shouldShowDesktopWorkbenchSetting(
        screenWidthDp: Int,
        screenHeightDp: Int,
        isPaired: Boolean,
        isDemoMode: Boolean,
        currentlyEnabled: Boolean
    ): Boolean {
        if (!isPaired || isDemoMode) return false
        if (currentlyEnabled) return true
        val longSide = maxOf(screenWidthDp, screenHeightDp)
        val shortSide = minOf(screenWidthDp, screenHeightDp)
        return longSide >= SPLIT_MIN_WIDTH_DP && shortSide >= SPLIT_MIN_HEIGHT_DP
    }

    /**
     * Scales the leading sidebar column cleanly across tablets & unfolded foldables:
     * - Wide tablets (`>= 1020 dp`): fixed 380 dp sidebar;
     * - Medium tablets / unfolded foldables (`700–1019 dp`): 36% of width clamped to `[316, 380]` dp.
     */
    fun computeSidebarWidthDp(windowWidthDp: Int): Int {
        if (windowWidthDp >= WIDE_TABLET_WIDTH_DP) return MAX_SIDEBAR_WIDTH_DP
        return (windowWidthDp * 0.36f).toInt().coerceIn(MIN_SIDEBAR_WIDTH_DP, MAX_SIDEBAR_WIDTH_DP)
    }
}

/**
 * Represents one active chat entry inside the trailing pane of [TabletSplitWorkspace].
 *
 * [cascadeId] is the stable composition key so promoting a local draft (`local_draft_*`) to a
 * server cascade ID via [promotedCascadeId] updates sidebar selection and rotation handoff without
 * tearing down and remounting `ChatScreen` mid-stream.
 */
@Immutable
data class SplitChatDestination(
    val cascadeId: String,
    val title: String,
    val isNew: Boolean = false,
    val isUnread: Boolean = false,
    val status: ConversationStatus = ConversationStatus.IDLE,
    val promotedCascadeId: String? = null
) {
    val effectiveCascadeId: String
        get() = promotedCascadeId?.takeIf { it.isNotBlank() } ?: cascadeId

    fun matches(id: String): Boolean {
        val clean = id.trim()
        if (clean.isEmpty()) return false
        return cascadeId == clean || promotedCascadeId == clean
    }
}

/**
 * Pure navigation stack for the trailing detail pane in tablet two-pane mode:
 * - Empty: right pane displays [SplitDetailEmptyState].
 * - Size 1: root selected conversation (leading top-bar button toggles the left sidebar).
 * - Size >= 2: child conversation (subagent / side-question / linked chat) pushed atop root
 *   (leading top-bar button and Back pop back to parent inside the right pane).
 */
@Immutable
data class SplitDetailStack(
    val entries: List<SplitChatDestination> = emptyList()
) {
    val isEmpty: Boolean get() = entries.isEmpty()
    val isNotEmpty: Boolean get() = entries.isNotEmpty()
    val root: SplitChatDestination? get() = entries.firstOrNull()
    val top: SplitChatDestination? get() = entries.lastOrNull()
    val canPopInsideDetail: Boolean get() = entries.size > 1

    fun selectRoot(destination: SplitChatDestination): SplitDetailStack {
        return SplitDetailStack(listOf(destination))
    }

    fun openWithParent(
        parent: SplitChatDestination,
        child: SplitChatDestination
    ): SplitDetailStack {
        if (parent.matches(child.effectiveCascadeId)) {
            return SplitDetailStack(listOf(child))
        }
        return SplitDetailStack(listOf(parent, child))
    }

    fun push(destination: SplitChatDestination): SplitDetailStack {
        val cleanTarget = destination.effectiveCascadeId
        val currentTop = entries.lastOrNull()
        if (currentTop != null && currentTop.matches(cleanTarget)) {
            return this
        }
        if (entries.size >= 2 && entries[entries.lastIndex - 1].matches(cleanTarget)) {
            return SplitDetailStack(entries.dropLast(1))
        }
        return SplitDetailStack(entries + destination)
    }

    fun popInsideDetail(): SplitDetailStack {
        if (entries.size <= 1) return this
        return SplitDetailStack(entries.dropLast(1))
    }

    fun popOrClear(): SplitDetailStack {
        if (entries.isEmpty()) return this
        return SplitDetailStack(entries.dropLast(1))
    }

    fun removeCascade(cascadeId: String): SplitDetailStack {
        val clean = cascadeId.trim()
        if (clean.isEmpty() || entries.isEmpty()) return this
        val filtered = entries.filterNot { it.matches(clean) }
        return if (filtered.size == entries.size) this else SplitDetailStack(filtered)
    }

    fun promoteCascadeId(
        oldDraftId: String,
        newCascadeId: String,
        newTitle: String? = null
    ): SplitDetailStack {
        val cleanOld = oldDraftId.trim()
        val cleanNew = newCascadeId.trim()
        if (cleanOld.isEmpty() || cleanNew.isEmpty() || cleanOld == cleanNew || entries.isEmpty()) {
            return this
        }
        var changed = false
        val updated = entries.map { entry ->
            if (entry.cascadeId == cleanOld && entry.promotedCascadeId != cleanNew) {
                changed = true
                entry.copy(
                    promotedCascadeId = cleanNew,
                    isNew = false,
                    title = newTitle?.takeIf { it.isNotBlank() } ?: entry.title
                )
            } else {
                entry
            }
        }
        return if (changed) SplitDetailStack(updated) else this
    }

    companion object {
        val EMPTY = SplitDetailStack(emptyList())
    }
}

/**
 * Centered placeholder shown in the trailing pane of tablet two-pane layout before a conversation
 * is selected (aligned with iOS `ConversationListView.splitLayout` & Web PWA `.split-empty-state`).
 */
@Composable
fun SplitDetailEmptyState(
    isSidebarVisible: Boolean,
    onToggleSidebar: () -> Unit,
    onNewConversation: () -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    Column(
        modifier = modifier
            .fillMaxSize()
            .background(colors.background)
    ) {
        Surface(
            color = colors.background,
            contentColor = colors.textPrimary,
            modifier = Modifier.fillMaxWidth()
        ) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .statusBarsPadding()
                    .heightIn(min = 56.dp)
                    .padding(horizontal = 8.dp, vertical = 4.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                IconButton(onClick = onToggleSidebar) {
                    Icon(
                        imageVector = if (isSidebarVisible) {
                            Icons.AutoMirrored.Filled.MenuOpen
                        } else {
                            Icons.Default.Menu
                        },
                        contentDescription = if (isSidebarVisible) "收起侧边栏".loc else "展开侧边栏".loc,
                        tint = colors.accentIndigo
                    )
                }
            }
        }

        Box(
            modifier = Modifier
                .weight(1f)
                .fillMaxWidth()
                .padding(horizontal = 32.dp),
            contentAlignment = Alignment.Center
        ) {
            Column(
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.Center
            ) {
                Box(
                    modifier = Modifier
                        .size(64.dp)
                        .clip(CircleShape)
                        .background(colors.accentIndigo.copy(alpha = if (colors.isDark) 0.16f else 0.10f)),
                    contentAlignment = Alignment.Center
                ) {
                    Icon(
                        imageVector = Icons.Default.ChatBubbleOutline,
                        contentDescription = null,
                        tint = colors.accentIndigo,
                        modifier = Modifier.size(30.dp)
                    )
                }

                Spacer(modifier = Modifier.height(16.dp))

                Text(
                    text = "选择一个会话".loc,
                    color = colors.textPrimary,
                    fontSize = 18.sp,
                    fontWeight = FontWeight.SemiBold,
                    textAlign = TextAlign.Center
                )

                Spacer(modifier = Modifier.height(6.dp))

                Text(
                    text = "从左侧选择会话查看，或新建一个会话".loc,
                    color = colors.textSecondary,
                    fontSize = 14.sp,
                    lineHeight = 20.sp,
                    textAlign = TextAlign.Center
                )

                Spacer(modifier = Modifier.height(20.dp))

                Button(
                    onClick = onNewConversation,
                    colors = ButtonDefaults.buttonColors(
                        containerColor = colors.accentIndigo,
                        contentColor = Color.White
                    ),
                    shape = RoundedCornerShape(12.dp),
                    contentPadding = PaddingValues(horizontal = 18.dp, vertical = 10.dp)
                ) {
                    Icon(
                        imageVector = Icons.Default.Add,
                        contentDescription = null,
                        modifier = Modifier.size(18.dp)
                    )
                    Spacer(modifier = Modifier.width(6.dp))
                    Text(
                        text = "新建会话".loc,
                        fontSize = 14.5.sp,
                        fontWeight = FontWeight.SemiBold
                    )
                }
            }
        }
    }
}
