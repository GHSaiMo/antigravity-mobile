import Foundation

/// Pure-Foundation state machine and invariants for the 3-slot iPhone Home Bottom Bar
/// (Left small slot / Center large slot / Right small slot, max 3 items).
public enum HomeBottomCenterItem: String, CaseIterable, Identifiable, Codable, Equatable, Hashable, Sendable {
    case searchBar = "search_bar"
    case newChat = "new_chat"

    public var id: String { rawValue }
}

public enum HomeBottomSideItem: String, CaseIterable, Identifiable, Codable, Equatable, Hashable, Sendable {
    case none = "none"
    case homeMenu = "home_menu"
    case customPlugin = "custom_plugin"
    case plugins = "plugins"
    case skills = "skills"
    case archived = "archived"
    case automations = "automations"
    case tasks = "tasks"
    case mcp = "mcp"
    case notificationCenter = "notification_center"
    case hostNetwork = "host_network"
    case compactNewChat = "compact_new_chat"
    case compactSearch = "compact_search"

    public var id: String { rawValue }

    public var defaultSystemImage: String {
        switch self {
        case .none: return "nosign"
        case .homeMenu: return "slider.horizontal.3"
        case .customPlugin: return "macwindow"
        case .plugins: return "puzzlepiece.extension"
        case .skills: return "sparkles"
        case .archived: return "archivebox"
        case .automations: return "alarm"
        case .tasks: return "terminal"
        case .mcp: return "hammer"
        case .notificationCenter: return "bell"
        case .hostNetwork: return "network"
        case .compactNewChat: return "square.and.pencil"
        case .compactSearch: return "magnifyingglass"
        }
    }

    public var isPanelOrUtilityShortcut: Bool {
        switch self {
        case .customPlugin, .plugins, .skills, .archived, .automations, .tasks, .mcp, .notificationCenter, .hostNetwork:
            return true
        case .none, .homeMenu, .compactNewChat, .compactSearch:
            return false
        }
    }
}

/// Persisted snapshot of a bound global UI plugin entrypoint (either an Antigravity MCP App
/// declaring `_meta["com.google.antigravity/ui"].entrypoints` with `type == "global"`, or a
/// standalone enabled Web UI sidecar). Storing `title` + `symbolName` alongside canonical IDs
/// guarantees zero cold-start flicker and preserves user config across host switches.
public struct HomeBottomPluginTarget: Identifiable, Codable, Equatable, Hashable, Sendable {
    public enum Kind: String, Codable, Equatable, Hashable, Sendable {
        case mcpAppGlobal = "mcp_app_global"
        case sidecarWebUI = "sidecar_web_ui"
    }

    public let id: String
    public let kind: Kind
    public let pluginId: String
    public let serverName: String
    public let toolName: String
    public let resourceUri: String
    public let sidecarId: String
    public let title: String
    public let subtitle: String
    public var symbolName: String
    public let hasAuxPaneEntrypoint: Bool

    public static let selectableSymbols: [String] = [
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
    ]

    public init(
        id: String,
        kind: Kind,
        pluginId: String = "",
        serverName: String = "",
        toolName: String = "",
        resourceUri: String = "",
        sidecarId: String = "",
        title: String,
        subtitle: String = "",
        symbolName: String = "macwindow",
        hasAuxPaneEntrypoint: Bool = false
    ) {
        self.id = id
        self.kind = kind
        self.pluginId = pluginId
        self.serverName = serverName
        self.toolName = toolName
        self.resourceUri = resourceUri
        self.sidecarId = sidecarId
        self.title = title
        self.subtitle = subtitle
        self.symbolName = symbolName
        self.hasAuxPaneEntrypoint = hasAuxPaneEntrypoint
    }

    public static func suggestedSymbol(for pluginId: String, title: String, kind: Kind) -> String {
        let lower = (pluginId + " " + title).lowercased()
        if lower.contains("task") || lower.contains("todo") || lower.contains("kanban") || lower.contains("任务") {
            return "checklist"
        }
        if lower.contains("triage") || lower.contains("inbox") || lower.contains("feishu") || lower.contains("飞书") || lower.contains("分诊") || lower.contains("mail") {
            return "tray.full"
        }
        if lower.contains("d1") || lower.contains("sql") || lower.contains("db") || lower.contains("data") || lower.contains("cloudflare") {
            return "cylinder.split.1x2"
        }
        if lower.contains("chart") || lower.contains("metric") || lower.contains("analytics") || lower.contains("quant") {
            return "chart.bar"
        }
        if lower.contains("calendar") || lower.contains("schedule") {
            return "calendar"
        }
        if lower.contains("doc") || lower.contains("note") || lower.contains("wiki") || lower.contains("notion") {
            return "doc.text"
        }
        return kind == .sidecarWebUI ? "globe" : "macwindow"
    }
}

public struct HomeBottomBarPresetDescriptor: Identifiable, Equatable, Sendable {
    public let id: String
    public let left: HomeBottomSideItem
    public let center: HomeBottomCenterItem
    public let right: HomeBottomSideItem

    public init(
        id: String,
        left: HomeBottomSideItem,
        center: HomeBottomCenterItem,
        right: HomeBottomSideItem
    ) {
        self.id = id
        self.left = left
        self.center = center
        self.right = right
    }
}

public struct HomeBottomBarSlots: Equatable, Sendable {
    public var left: HomeBottomSideItem
    public var center: HomeBottomCenterItem
    public var right: HomeBottomSideItem
    public var leftPluginTarget: HomeBottomPluginTarget?
    public var rightPluginTarget: HomeBottomPluginTarget?

    public init(
        left: HomeBottomSideItem = .homeMenu,
        center: HomeBottomCenterItem = .searchBar,
        right: HomeBottomSideItem = .none,
        leftPluginTarget: HomeBottomPluginTarget? = nil,
        rightPluginTarget: HomeBottomPluginTarget? = nil
    ) {
        self.left = left
        self.center = center
        self.right = right
        self.leftPluginTarget = leftPluginTarget
        self.rightPluginTarget = rightPluginTarget
    }

    public var effectiveRight: HomeBottomSideItem {
        left == .none ? .none : right
    }

    public var hasAnySearch: Bool {
        center == .searchBar || effectiveRight == .compactSearch
    }
}

public enum HomeBottomBarPolicy {
    public static let leftOptions: [HomeBottomSideItem] = [
        .homeMenu,
        .customPlugin,
        .plugins,
        .skills,
        .archived,
        .automations,
        .tasks,
        .mcp,
        .notificationCenter,
        .hostNetwork,
        .none
    ]

    public static let presets: [HomeBottomBarPresetDescriptor] = [
        .init(id: "classic", left: .homeMenu, center: .searchBar, right: .none),
        .init(id: "newchat_tri", left: .homeMenu, center: .newChat, right: .compactSearch),
        .init(id: "plugin_direct", left: .homeMenu, center: .newChat, right: .customPlugin),
        .init(id: "skill_archive", left: .skills, center: .newChat, right: .archived),
        .init(id: "duo_ops", left: .notificationCenter, center: .newChat, right: .hostNetwork),
        .init(id: "minimal_newchat", left: .none, center: .newChat, right: .none)
    ]

    /// Valid right-slot options given the active center & left items.
    /// - Left OFF locks Right strictly to `[.none]`.
    /// - Contextually offers `.compactNewChat` when Center == `.searchBar`, or `.compactSearch` when Center == `.newChat`.
    /// - Allows `.customPlugin` on BOTH Left and Right simultaneously (distinct entrypoints are enforced in the picker & reconcile).
    /// - Dedupes all singleton side buttons against `left`.
    public static func rightOptions(
        center: HomeBottomCenterItem,
        left: HomeBottomSideItem
    ) -> [HomeBottomSideItem] {
        guard left != .none else { return [.none] }
        var out: [HomeBottomSideItem] = [.none]
        out.append(center == .searchBar ? .compactNewChat : .compactSearch)
        let pool: [HomeBottomSideItem] = [
            .customPlugin,
            .plugins,
            .skills,
            .archived,
            .automations,
            .tasks,
            .mcp,
            .notificationCenter,
            .hostNetwork,
            .homeMenu
        ]
        for item in pool {
            if item == .customPlugin || item != left {
                out.append(item)
            }
        }
        return out
    }

    /// Reconciles slot invariants after any mutation to left, center, right, or bound plugin targets.
    /// Guarantees zero invalid states, zero duplicate singletons, and zero duplicate plugin bindings.
    public static func reconcile(
        _ slots: HomeBottomBarSlots,
        previousCenter: HomeBottomCenterItem? = nil
    ) -> HomeBottomBarSlots {
        var next = slots

        // Left slot can never hold right-only contextual buttons.
        if next.left == .compactNewChat || next.left == .compactSearch {
            next.left = .homeMenu
        }

        // Left OFF forces Right OFF (center becomes centered full-width).
        if next.left == .none {
            next.right = .none
            return next
        }

        // Prevent duplicate singleton buttons across Left & Right.
        if next.right == next.left && next.left != .customPlugin {
            next.right = .none
        }

        // Prevent binding the exact same plugin entrypoint on both Left & Right.
        if next.left == .customPlugin && next.right == .customPlugin,
           let l = next.leftPluginTarget,
           let r = next.rightPluginTarget,
           l.id == r.id {
            next.right = .none
        }

        // Reconcile contextual right buttons against center choice.
        if next.center == .searchBar && next.right == .compactSearch {
            next.right = .none
        } else if next.center == .newChat && next.right == .compactNewChat {
            next.right = (previousCenter == .searchBar) ? .compactSearch : .none
        }

        return next
    }

    /// Selects the single highest-priority quick utility shortcut to mirror onto iPad split sidebar's
    /// top-trailing toolbar (since iPad split uses a clean sidebar without a 3-slot bottom bar).
    public static func splitSidebarMirrorShortcut(
        from slots: HomeBottomBarSlots
    ) -> (item: HomeBottomSideItem, isRightSlot: Bool)? {
        if slots.effectiveRight.isPanelOrUtilityShortcut {
            return (slots.effectiveRight, true)
        }
        if slots.left.isPanelOrUtilityShortcut {
            return (slots.left, false)
        }
        return nil
    }
}
