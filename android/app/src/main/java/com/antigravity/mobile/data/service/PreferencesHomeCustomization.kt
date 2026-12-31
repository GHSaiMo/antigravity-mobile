package com.antigravity.mobile.data.service

import com.antigravity.mobile.data.model.PluginUIEntrypointItem
import com.antigravity.mobile.data.model.ProjectItem
import com.antigravity.mobile.ui.util.loc
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString
import java.util.WeakHashMap

const val QUICK_NEW_CHAT_PURE_CHAT_SENTINEL: String = "__pure_chat__"

internal const val KEY_HOME_BOTTOM_LEFT = "antigravity.home_bottom_left_v1"
internal const val KEY_HOME_BOTTOM_CENTER = "antigravity.home_bottom_center_v1"
internal const val KEY_HOME_BOTTOM_RIGHT = "antigravity.home_bottom_right_v1"
internal const val KEY_HOME_BOTTOM_LEFT_PLUGIN_TARGET = "antigravity.home_bottom_left_plugin_target_v1"
internal const val KEY_HOME_BOTTOM_RIGHT_PLUGIN_TARGET = "antigravity.home_bottom_right_plugin_target_v1"
internal const val KEY_HOME_ICON_THEME = "antigravity.home_icon_theme_v1"

enum class HomeIconTheme(val rawValue: String) {
    INDIGO("indigo"),
    MONOCHROME("monochrome");

    val localizedTitle: String
        get() = when (this) {
            INDIGO -> "Indigo"
            MONOCHROME -> "纯黑白".loc
        }

    companion object {
        fun fromRaw(raw: String?): HomeIconTheme = when (raw?.trim()?.lowercase()) {
            MONOCHROME.rawValue -> MONOCHROME
            INDIGO.rawValue -> INDIGO
            else -> INDIGO
        }
    }
}

enum class HomeBottomCenterItem(val rawValue: String) {
    SEARCH_BAR("search_bar"),
    NEW_CHAT("new_chat");

    val localizedTitle: String
        get() = when (this) {
            SEARCH_BAR -> "搜索框".loc
            NEW_CHAT -> "新建对话".loc
        }

    companion object {
        fun fromRaw(raw: String?): HomeBottomCenterItem = when (raw?.trim()?.lowercase()) {
            NEW_CHAT.rawValue -> NEW_CHAT
            SEARCH_BAR.rawValue -> SEARCH_BAR
            else -> SEARCH_BAR
        }
    }
}

enum class HomeBottomSideItem(val rawValue: String) {
    NONE("none"),
    HOME_MENU("home_menu"),
    CUSTOM_PLUGIN("custom_plugin"),
    PLUGINS("plugins"),
    SKILLS("skills"),
    ARCHIVED("archived"),
    AUTOMATIONS("automations"),
    TASKS("tasks"),
    MCP("mcp"),
    NOTIFICATION_CENTER("notification_center"),
    HOST_NETWORK("host_network"),
    COMPACT_NEW_CHAT("compact_new_chat"),
    COMPACT_SEARCH("compact_search");

    val defaultSymbolName: String
        get() = when (this) {
            NONE -> "nosign"
            HOME_MENU -> "slider.horizontal.3"
            CUSTOM_PLUGIN -> "macwindow"
            PLUGINS -> "puzzlepiece.extension"
            SKILLS -> "sparkles"
            ARCHIVED -> "archivebox"
            AUTOMATIONS -> "alarm"
            TASKS -> "terminal"
            MCP -> "hammer"
            NOTIFICATION_CENTER -> "bell"
            HOST_NETWORK -> "network"
            COMPACT_NEW_CHAT -> "square.and.pencil"
            COMPACT_SEARCH -> "magnifyingglass"
        }

    val localizedTitle: String
        get() = when (this) {
            NONE -> "关闭".loc
            HOME_MENU -> "首页功能开关".loc
            CUSTOM_PLUGIN -> "自定义插件入口".loc
            PLUGINS -> "插件".loc
            SKILLS -> "技能".loc
            ARCHIVED -> "已归档".loc
            AUTOMATIONS -> "定时".loc
            TASKS -> "任务".loc
            MCP -> "MCP"
            NOTIFICATION_CENTER -> "通知中心".loc
            HOST_NETWORK -> "主机与网络".loc
            COMPACT_NEW_CHAT -> "新对话（小）".loc
            COMPACT_SEARCH -> "搜索（小）".loc
        }

    val isPanelOrUtilityShortcut: Boolean
        get() = when (this) {
            CUSTOM_PLUGIN, PLUGINS, SKILLS, ARCHIVED, AUTOMATIONS, TASKS, MCP, NOTIFICATION_CENTER, HOST_NETWORK -> true
            NONE, HOME_MENU, COMPACT_NEW_CHAT, COMPACT_SEARCH -> false
        }

    companion object {
        fun fromRaw(raw: String?, fallback: HomeBottomSideItem = NONE): HomeBottomSideItem {
            val clean = raw?.trim()?.lowercase() ?: return fallback
            return entries.firstOrNull { it.rawValue == clean } ?: fallback
        }
    }
}

@Serializable
data class HomeBottomPluginTarget(
    val id: String,
    val kind: Kind = Kind.MCP_APP_GLOBAL,
    val pluginId: String = "",
    val serverName: String = "",
    val toolName: String = "",
    val resourceUri: String = "",
    val sidecarId: String = "",
    val title: String,
    val subtitle: String = "",
    val symbolName: String = "macwindow",
    val hasAuxPaneEntrypoint: Boolean = false
) {
    @Serializable
    enum class Kind(val rawValue: String) {
        @SerialName("mcp_app_global")
        MCP_APP_GLOBAL("mcp_app_global"),

        @SerialName("sidecar_web_ui")
        SIDECAR_WEB_UI("sidecar_web_ui")
    }

    fun toFallbackEntrypointItem(): PluginUIEntrypointItem = PluginUIEntrypointItem(
        id = id,
        kind = if (kind == Kind.SIDECAR_WEB_UI) "sidecar_web_ui" else "mcp_app",
        pluginId = pluginId,
        pluginName = title,
        serverName = serverName,
        toolName = toolName,
        resourceUri = resourceUri,
        sidecarId = sidecarId,
        title = title,
        description = subtitle,
        hasGlobal = true,
        hasAuxPane = hasAuxPaneEntrypoint,
        globalTitle = title
    )

    companion object {
        val selectableSymbols: List<String> = listOf(
            "tray.full",
            "checklist",
            "cylinder.split.1x2",
            "macwindow",
            "square.grid.2x2",
            "chart.bar",
            "globe",
            "bolt",
            "doc.text",
            "calendar"
        )

        fun suggestedSymbol(pluginId: String, title: String, kind: Kind): String {
            val lower = ("$pluginId $title").lowercase()
            if (lower.contains("task") || lower.contains("todo") || lower.contains("kanban") || lower.contains("任务")) {
                return "checklist"
            }
            if (lower.contains("triage") || lower.contains("inbox") || lower.contains("feishu") || lower.contains("飞书") || lower.contains("分诊") || lower.contains("mail")) {
                return "tray.full"
            }
            if (lower.contains("d1") || lower.contains("sql") || lower.contains("db") || lower.contains("data") || lower.contains("cloudflare")) {
                return "cylinder.split.1x2"
            }
            if (lower.contains("chart") || lower.contains("metric") || lower.contains("analytics") || lower.contains("quant")) {
                return "chart.bar"
            }
            if (lower.contains("calendar") || lower.contains("schedule")) {
                return "calendar"
            }
            if (lower.contains("doc") || lower.contains("note") || lower.contains("wiki") || lower.contains("notion")) {
                return "doc.text"
            }
            return if (kind == Kind.SIDECAR_WEB_UI) "globe" else "macwindow"
        }
    }
}

fun PluginUIEntrypointItem.toHomeBottomPluginTarget(
    preservingSymbol: String? = null
): HomeBottomPluginTarget? {
    if (!hasGlobal || id.isBlank()) return null
    val resolvedKind = if (isSidecarWebUi) {
        HomeBottomPluginTarget.Kind.SIDECAR_WEB_UI
    } else {
        HomeBottomPluginTarget.Kind.MCP_APP_GLOBAL
    }
    val resolvedTitle = displayTitle
    val resolvedSubtitle = description.ifBlank {
        if (isSidecarWebUi) "Web UI" else pluginName.ifBlank { serverName }
    }
    val chosenSymbol = preservingSymbol
        ?.takeIf { it.isNotBlank() && it in HomeBottomPluginTarget.selectableSymbols }
        ?: HomeBottomPluginTarget.suggestedSymbol(pluginId, resolvedTitle, resolvedKind)
    return HomeBottomPluginTarget(
        id = id,
        kind = resolvedKind,
        pluginId = pluginId,
        serverName = serverName,
        toolName = toolName,
        resourceUri = resourceUri,
        sidecarId = sidecarId,
        title = resolvedTitle,
        subtitle = resolvedSubtitle,
        symbolName = chosenSymbol,
        hasAuxPaneEntrypoint = hasAuxPane
    )
}

data class HomeBottomBarPreset(
    val id: String,
    val left: HomeBottomSideItem,
    val center: HomeBottomCenterItem,
    val right: HomeBottomSideItem
) {
    val localizedTitle: String
        get() = when (id) {
            "classic" -> "经典搜索（默认）".loc
            "newchat_tri" -> "新对话三元".loc
            "plugin_direct" -> "插件直达".loc
            "skill_archive" -> "技能与归档".loc
            "duo_ops" -> "运维双翼".loc
            "minimal_newchat" -> "纯净新对话".loc
            else -> id
        }

    val localizedSubtitle: String
        get() = when (id) {
            "classic" -> "左开关 + 长搜索框".loc
            "newchat_tri" -> "左开关 + 等宽新对话 + 右搜索".loc
            "plugin_direct" -> "左开关 + 新对话 + 右自定义插件".loc
            "skill_archive" -> "左技能 + 新对话 + 右已归档".loc
            "duo_ops" -> "左通知 + 新对话 + 右主机网络".loc
            "minimal_newchat" -> "全宽新对话胶囊".loc
            else -> ""
        }
}

data class HomeBottomBarSlots(
    val left: HomeBottomSideItem = HomeBottomSideItem.HOME_MENU,
    val center: HomeBottomCenterItem = HomeBottomCenterItem.SEARCH_BAR,
    val right: HomeBottomSideItem = HomeBottomSideItem.NONE,
    val leftPluginTarget: HomeBottomPluginTarget? = null,
    val rightPluginTarget: HomeBottomPluginTarget? = null
) {
    val effectiveRight: HomeBottomSideItem
        get() = if (left == HomeBottomSideItem.NONE) HomeBottomSideItem.NONE else right

    val hasAnySearch: Boolean
        get() = center == HomeBottomCenterItem.SEARCH_BAR || effectiveRight == HomeBottomSideItem.COMPACT_SEARCH
}

object HomeBottomBarPolicy {
    val leftOptions: List<HomeBottomSideItem> = listOf(
        HomeBottomSideItem.HOME_MENU,
        HomeBottomSideItem.CUSTOM_PLUGIN,
        HomeBottomSideItem.PLUGINS,
        HomeBottomSideItem.SKILLS,
        HomeBottomSideItem.ARCHIVED,
        HomeBottomSideItem.AUTOMATIONS,
        HomeBottomSideItem.TASKS,
        HomeBottomSideItem.MCP,
        HomeBottomSideItem.NOTIFICATION_CENTER,
        HomeBottomSideItem.HOST_NETWORK,
        HomeBottomSideItem.NONE
    )

    val presets: List<HomeBottomBarPreset> = listOf(
        HomeBottomBarPreset("classic", HomeBottomSideItem.HOME_MENU, HomeBottomCenterItem.SEARCH_BAR, HomeBottomSideItem.NONE),
        HomeBottomBarPreset("newchat_tri", HomeBottomSideItem.HOME_MENU, HomeBottomCenterItem.NEW_CHAT, HomeBottomSideItem.COMPACT_SEARCH),
        HomeBottomBarPreset("plugin_direct", HomeBottomSideItem.HOME_MENU, HomeBottomCenterItem.NEW_CHAT, HomeBottomSideItem.CUSTOM_PLUGIN),
        HomeBottomBarPreset("skill_archive", HomeBottomSideItem.SKILLS, HomeBottomCenterItem.NEW_CHAT, HomeBottomSideItem.ARCHIVED),
        HomeBottomBarPreset("duo_ops", HomeBottomSideItem.NOTIFICATION_CENTER, HomeBottomCenterItem.NEW_CHAT, HomeBottomSideItem.HOST_NETWORK),
        HomeBottomBarPreset("minimal_newchat", HomeBottomSideItem.NONE, HomeBottomCenterItem.NEW_CHAT, HomeBottomSideItem.NONE)
    )

    fun rightOptions(
        center: HomeBottomCenterItem,
        left: HomeBottomSideItem
    ): List<HomeBottomSideItem> {
        if (left == HomeBottomSideItem.NONE) return listOf(HomeBottomSideItem.NONE)
        val out = mutableListOf(HomeBottomSideItem.NONE)
        out.add(
            if (center == HomeBottomCenterItem.SEARCH_BAR) {
                HomeBottomSideItem.COMPACT_NEW_CHAT
            } else {
                HomeBottomSideItem.COMPACT_SEARCH
            }
        )
        val pool = listOf(
            HomeBottomSideItem.CUSTOM_PLUGIN,
            HomeBottomSideItem.PLUGINS,
            HomeBottomSideItem.SKILLS,
            HomeBottomSideItem.ARCHIVED,
            HomeBottomSideItem.AUTOMATIONS,
            HomeBottomSideItem.TASKS,
            HomeBottomSideItem.MCP,
            HomeBottomSideItem.NOTIFICATION_CENTER,
            HomeBottomSideItem.HOST_NETWORK,
            HomeBottomSideItem.HOME_MENU
        )
        for (item in pool) {
            if (item == HomeBottomSideItem.CUSTOM_PLUGIN || item != left) {
                out.add(item)
            }
        }
        return out
    }

    fun reconcile(
        slots: HomeBottomBarSlots,
        previousCenter: HomeBottomCenterItem? = null
    ): HomeBottomBarSlots {
        var nextLeft = slots.left
        val nextCenter = slots.center
        var nextRight = slots.right

        if (nextLeft == HomeBottomSideItem.COMPACT_NEW_CHAT || nextLeft == HomeBottomSideItem.COMPACT_SEARCH) {
            nextLeft = HomeBottomSideItem.HOME_MENU
        }

        if (nextLeft == HomeBottomSideItem.NONE) {
            return slots.copy(left = nextLeft, center = nextCenter, right = HomeBottomSideItem.NONE)
        }

        if (nextRight == nextLeft && nextLeft != HomeBottomSideItem.CUSTOM_PLUGIN) {
            nextRight = HomeBottomSideItem.NONE
        }

        if (nextLeft == HomeBottomSideItem.CUSTOM_PLUGIN &&
            nextRight == HomeBottomSideItem.CUSTOM_PLUGIN &&
            slots.leftPluginTarget != null &&
            slots.rightPluginTarget != null &&
            slots.leftPluginTarget.id == slots.rightPluginTarget.id
        ) {
            nextRight = HomeBottomSideItem.NONE
        }

        if (nextCenter == HomeBottomCenterItem.SEARCH_BAR && nextRight == HomeBottomSideItem.COMPACT_SEARCH) {
            nextRight = HomeBottomSideItem.NONE
        } else if (nextCenter == HomeBottomCenterItem.NEW_CHAT && nextRight == HomeBottomSideItem.COMPACT_NEW_CHAT) {
            nextRight = if (previousCenter == HomeBottomCenterItem.SEARCH_BAR) {
                HomeBottomSideItem.COMPACT_SEARCH
            } else {
                HomeBottomSideItem.NONE
            }
        }

        return slots.copy(left = nextLeft, center = nextCenter, right = nextRight)
    }

    fun splitSidebarMirrorShortcut(
        slots: HomeBottomBarSlots
    ): Pair<HomeBottomSideItem, Boolean>? {
        if (slots.effectiveRight.isPanelOrUtilityShortcut) {
            return slots.effectiveRight to true
        }
        if (slots.left.isPanelOrUtilityShortcut) {
            return slots.left to false
        }
        return null
    }
}

private class HomeCustomizationHolder(
    initialSlots: HomeBottomBarSlots,
    initialIconTheme: HomeIconTheme
) {
    val left = MutableStateFlow(initialSlots.left)
    val center = MutableStateFlow(initialSlots.center)
    val right = MutableStateFlow(initialSlots.right)
    val leftPluginTarget = MutableStateFlow(initialSlots.leftPluginTarget)
    val rightPluginTarget = MutableStateFlow(initialSlots.rightPluginTarget)
    val iconTheme = MutableStateFlow(initialIconTheme)

    fun snapshotSlots(): HomeBottomBarSlots = HomeBottomBarSlots(
        left = left.value,
        center = center.value,
        right = right.value,
        leftPluginTarget = leftPluginTarget.value,
        rightPluginTarget = rightPluginTarget.value
    )

    fun applySlots(slots: HomeBottomBarSlots) {
        left.value = slots.left
        center.value = slots.center
        right.value = slots.right
        leftPluginTarget.value = slots.leftPluginTarget
        rightPluginTarget.value = slots.rightPluginTarget
    }
}

private val homeCustomizationLock = Any()
private val homeCustomizationHolders = WeakHashMap<PreferencesManager, HomeCustomizationHolder>()

private fun PreferencesManager.decodePluginTarget(key: String): HomeBottomPluginTarget? {
    val raw = prefs.getString(key, null)?.trim().orEmpty()
    if (raw.isEmpty()) return null
    return runCatching {
        JsonConfig.instance.decodeFromString<HomeBottomPluginTarget>(raw)
    }.getOrNull()
}

private fun PreferencesManager.encodePluginTarget(key: String, target: HomeBottomPluginTarget?) {
    val editor = prefs.edit()
    if (target == null) {
        editor.remove(key)
    } else {
        runCatching { JsonConfig.instance.encodeToString(target) }.getOrNull()?.let { encoded ->
            editor.putString(key, encoded)
        }
    }
    editor.apply()
}

private fun PreferencesManager.homeCustomizationHolder(): HomeCustomizationHolder {
    synchronized(homeCustomizationLock) {
        homeCustomizationHolders[this]?.let { return it }
        val rawSlots = HomeBottomBarSlots(
            left = HomeBottomSideItem.fromRaw(prefs.getString(KEY_HOME_BOTTOM_LEFT, null), HomeBottomSideItem.HOME_MENU),
            center = HomeBottomCenterItem.fromRaw(prefs.getString(KEY_HOME_BOTTOM_CENTER, null)),
            right = HomeBottomSideItem.fromRaw(prefs.getString(KEY_HOME_BOTTOM_RIGHT, null), HomeBottomSideItem.NONE),
            leftPluginTarget = decodePluginTarget(KEY_HOME_BOTTOM_LEFT_PLUGIN_TARGET),
            rightPluginTarget = decodePluginTarget(KEY_HOME_BOTTOM_RIGHT_PLUGIN_TARGET)
        )
        val reconciled = HomeBottomBarPolicy.reconcile(rawSlots)
        val theme = HomeIconTheme.fromRaw(prefs.getString(KEY_HOME_ICON_THEME, null))
        val holder = HomeCustomizationHolder(reconciled, theme)
        homeCustomizationHolders[this] = holder
        return holder
    }
}

private fun PreferencesManager.commitHomeBottomSlots(
    next: HomeBottomBarSlots,
    previousCenter: HomeBottomCenterItem? = null
) {
    val reconciled = HomeBottomBarPolicy.reconcile(next, previousCenter = previousCenter)
    val editor = prefs.edit()
        .putString(KEY_HOME_BOTTOM_LEFT, reconciled.left.rawValue)
        .putString(KEY_HOME_BOTTOM_CENTER, reconciled.center.rawValue)
        .putString(KEY_HOME_BOTTOM_RIGHT, reconciled.right.rawValue)
    if (reconciled.leftPluginTarget == null) {
        editor.remove(KEY_HOME_BOTTOM_LEFT_PLUGIN_TARGET)
    } else {
        runCatching { JsonConfig.instance.encodeToString(reconciled.leftPluginTarget) }.getOrNull()?.let {
            editor.putString(KEY_HOME_BOTTOM_LEFT_PLUGIN_TARGET, it)
        }
    }
    if (reconciled.rightPluginTarget == null) {
        editor.remove(KEY_HOME_BOTTOM_RIGHT_PLUGIN_TARGET)
    } else {
        runCatching { JsonConfig.instance.encodeToString(reconciled.rightPluginTarget) }.getOrNull()?.let {
            editor.putString(KEY_HOME_BOTTOM_RIGHT_PLUGIN_TARGET, it)
        }
    }
    editor.apply()
    synchronized(homeCustomizationLock) {
        homeCustomizationHolder().applySlots(reconciled)
        for ((mgr, h) in homeCustomizationHolders) {
            if (mgr.prefs === this.prefs) {
                h.applySlots(reconciled)
            }
        }
    }
}

var PreferencesManager.homeBottomLeft: HomeBottomSideItem
    get() = homeCustomizationHolder().left.value
    set(value) {
        val current = homeCustomizationHolder().snapshotSlots()
        commitHomeBottomSlots(current.copy(left = value))
    }

val PreferencesManager.homeBottomLeftFlow: StateFlow<HomeBottomSideItem>
    get() = homeCustomizationHolder().left.asStateFlow()

var PreferencesManager.homeBottomCenter: HomeBottomCenterItem
    get() = homeCustomizationHolder().center.value
    set(value) {
        val current = homeCustomizationHolder().snapshotSlots()
        commitHomeBottomSlots(current.copy(center = value), previousCenter = current.center)
    }

val PreferencesManager.homeBottomCenterFlow: StateFlow<HomeBottomCenterItem>
    get() = homeCustomizationHolder().center.asStateFlow()

var PreferencesManager.homeBottomRight: HomeBottomSideItem
    get() = homeCustomizationHolder().right.value
    set(value) {
        val current = homeCustomizationHolder().snapshotSlots()
        commitHomeBottomSlots(current.copy(right = value))
    }

val PreferencesManager.homeBottomRightFlow: StateFlow<HomeBottomSideItem>
    get() = homeCustomizationHolder().right.asStateFlow()

var PreferencesManager.homeBottomLeftPluginTarget: HomeBottomPluginTarget?
    get() = homeCustomizationHolder().leftPluginTarget.value
    set(value) {
        val current = homeCustomizationHolder().snapshotSlots()
        commitHomeBottomSlots(current.copy(leftPluginTarget = value))
    }

val PreferencesManager.homeBottomLeftPluginTargetFlow: StateFlow<HomeBottomPluginTarget?>
    get() = homeCustomizationHolder().leftPluginTarget.asStateFlow()

var PreferencesManager.homeBottomRightPluginTarget: HomeBottomPluginTarget?
    get() = homeCustomizationHolder().rightPluginTarget.value
    set(value) {
        val current = homeCustomizationHolder().snapshotSlots()
        commitHomeBottomSlots(current.copy(rightPluginTarget = value))
    }

val PreferencesManager.homeBottomRightPluginTargetFlow: StateFlow<HomeBottomPluginTarget?>
    get() = homeCustomizationHolder().rightPluginTarget.asStateFlow()

val PreferencesManager.homeBottomSlots: HomeBottomBarSlots
    get() = homeCustomizationHolder().snapshotSlots()

val PreferencesManager.effectiveHomeBottomRight: HomeBottomSideItem
    get() = homeBottomSlots.effectiveRight

val PreferencesManager.homeBottomHasAnySearch: Boolean
    get() = homeBottomSlots.hasAnySearch

fun PreferencesManager.applyHomeBottomPreset(preset: HomeBottomBarPreset) {
    val current = homeCustomizationHolder().snapshotSlots()
    commitHomeBottomSlots(
        current.copy(
            left = preset.left,
            center = preset.center,
            right = if (preset.left == HomeBottomSideItem.NONE) HomeBottomSideItem.NONE else preset.right
        ),
        previousCenter = current.center
    )
}

fun PreferencesManager.homeBottomSummaryText(): String {
    val slots = homeBottomSlots
    val matched = HomeBottomBarPolicy.presets.firstOrNull {
        it.left == slots.left && it.center == slots.center && it.right == slots.effectiveRight
    }
    return matched?.localizedTitle ?: "自定义".loc
}

var PreferencesManager.homeIconTheme: HomeIconTheme
    get() = homeCustomizationHolder().iconTheme.value
    set(value) {
        prefs.edit().putString(KEY_HOME_ICON_THEME, value.rawValue).apply()
        synchronized(homeCustomizationLock) {
            homeCustomizationHolder().iconTheme.value = value
            for ((mgr, h) in homeCustomizationHolders) {
                if (mgr.prefs === this.prefs) {
                    h.iconTheme.value = value
                }
            }
        }
    }

val PreferencesManager.homeIconThemeFlow: StateFlow<HomeIconTheme>
    get() = homeCustomizationHolder().iconTheme.asStateFlow()

/** Synchronizes all home-customization reactive flows after `prefs.clear()`. */
fun PreferencesManager.refreshHomeCustomizationFlows() {
    val rawSlots = HomeBottomBarSlots(
        left = HomeBottomSideItem.fromRaw(prefs.getString(KEY_HOME_BOTTOM_LEFT, null), HomeBottomSideItem.HOME_MENU),
        center = HomeBottomCenterItem.fromRaw(prefs.getString(KEY_HOME_BOTTOM_CENTER, null)),
        right = HomeBottomSideItem.fromRaw(prefs.getString(KEY_HOME_BOTTOM_RIGHT, null), HomeBottomSideItem.NONE),
        leftPluginTarget = decodePluginTarget(KEY_HOME_BOTTOM_LEFT_PLUGIN_TARGET),
        rightPluginTarget = decodePluginTarget(KEY_HOME_BOTTOM_RIGHT_PLUGIN_TARGET)
    )
    val reconciled = HomeBottomBarPolicy.reconcile(rawSlots)
    val theme = HomeIconTheme.fromRaw(prefs.getString(KEY_HOME_ICON_THEME, null))
    synchronized(homeCustomizationLock) {
        for ((mgr, holder) in homeCustomizationHolders) {
            if (mgr.prefs === this.prefs) {
                holder.applySlots(reconciled)
                holder.iconTheme.value = theme
            }
        }
    }
}

fun PreferencesManager.quickNewChatBottomSubtitle(projects: List<ProjectItem>): String? {
    val resolved = resolveQuickNewChatProject(projects) ?: return null
    return if (resolved.isPureChat) {
        "独立对话".loc
    } else {
        resolved.displayName.trim().ifEmpty { null }
    }
}
