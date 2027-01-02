import Foundation
import Observation
import os
import SwiftUI
import UIKit

public enum TaskAssistMode: String, CaseIterable, Identifiable, Equatable, Sendable {
    /// 方案 A：运行态收纳至顶栏右侧「概览」动态紧凑徽标，正文零遮挡，点击展开概览浮层
    case topBar = "top_bar"
    /// 经典概览浮层：正文右上角悬浮运行状态胶囊，点击展开概览浮层
    case floatingPill = "floating_pill"
    /// 经典底部任务栏：输入框上方完整展示运行中任务与子代理卡片
    case bottomBar = "bottom_bar"

    public var id: String { rawValue }

    public var usesOverviewHub: Bool {
        self != .bottomBar
    }
}

public enum GatewayRouteKind: Equatable, Sendable {
    case lan
    case tailscale
    case custom
    case e2eeRelay
    case cloudflareTunnel
    case publicDirect
}

public struct GatewayRouteDescriptor: Equatable, Sendable {
    public let kind: GatewayRouteKind
    public let relayNodeId: String?
    public let hostDisplay: String
    public let isHTTPS: Bool
    public let isE2EEActive: Bool

    public var shortLabel: String {
        switch kind {
        case .lan:
            return String(localized: "局域网直连")
        case .tailscale:
            return String(localized: "Tailscale 专网")
        case .custom:
            return String(localized: "自定义节点")
        case .e2eeRelay:
            if let node = relayNodeId {
                return isE2EEActive
                    ? String(localized: "E2EE 中继 (\(node))")
                    : String(localized: "云中继 (\(node))")
            }
            return isE2EEActive
                ? String(localized: "E2EE 中继")
                : String(localized: "云中继")
        case .cloudflareTunnel:
            return String(localized: "Cloudflare 隧道")
        case .publicDirect:
            return isHTTPS ? String(localized: "公网 HTTPS") : String(localized: "公网直连")
        }
    }

    public var securityLabel: String {
        if isE2EEActive {
            return String(localized: "E2EE 端到端加密")
        }
        switch kind {
        case .lan:
            return isHTTPS ? String(localized: "局域网 TLS") : String(localized: "局域网直连")
        case .tailscale:
            return String(localized: "WireGuard 专网加密")
        case .custom, .e2eeRelay, .cloudflareTunnel, .publicDirect:
            return isHTTPS ? String(localized: "TLS 传输加密") : String(localized: "明文直连")
        }
    }
}

public struct ServerEndpointItem: Identifiable, Equatable, Sendable {
    public let id: String
    public let type: String // "lan", "ddns", "primary", "custom"
    public let urlString: String
    
    public init(type: String, urlString: String) {
        self.id = "\(type):\(urlString)"
        self.type = type
        self.urlString = urlString
    }
}

public struct NotificationSoundOption: Identifiable, Hashable, Sendable {
    public let id: String
    public let displayName: String
    public let subtitle: String

    public static let completeOptions: [NotificationSoundOption] = [
        NotificationSoundOption(id: "glass", displayName: String(localized: "玻璃清脆"), subtitle: String(localized: "默认 · 清脆叮叮声")),
        NotificationSoundOption(id: "chime", displayName: String(localized: "清脆风铃"), subtitle: String(localized: "柔和双音风铃")),
        NotificationSoundOption(id: "bell", displayName: String(localized: "经典铃铛"), subtitle: String(localized: "明亮单音提醒")),
        NotificationSoundOption(id: "paymentsuccess", displayName: String(localized: "清脆双响"), subtitle: String(localized: "轻快确认音效")),
        NotificationSoundOption(id: "fanfare", displayName: String(localized: "欢快号角"), subtitle: String(localized: "阶段性里程碑")),
        NotificationSoundOption(id: "default", displayName: String(localized: "系统默认"), subtitle: String(localized: "跟随 iOS 系统提示音")),
        NotificationSoundOption(id: "silence", displayName: String(localized: "静音"), subtitle: String(localized: "仅横幅提醒不发声")),
    ]

    public static let actionOptions: [NotificationSoundOption] = [
        NotificationSoundOption(id: "alarm", displayName: String(localized: "急促滴嘟"), subtitle: String(localized: "默认 · 强提醒警报")),
        NotificationSoundOption(id: "electronic", displayName: String(localized: "电子警示"), subtitle: String(localized: "科技感高频双音")),
        NotificationSoundOption(id: "anticipate", displayName: String(localized: "温和期待"), subtitle: String(localized: "不刺耳的渐进提示")),
        NotificationSoundOption(id: "horn", displayName: String(localized: "号角提醒"), subtitle: String(localized: "穿透力强")),
        NotificationSoundOption(id: "default", displayName: String(localized: "系统默认"), subtitle: String(localized: "跟随 iOS 系统提示音")),
        NotificationSoundOption(id: "silence", displayName: String(localized: "静音"), subtitle: String(localized: "仅横幅提醒不发声")),
    ]

    public static let errorOptions: [NotificationSoundOption] = [
        NotificationSoundOption(id: "suspense", displayName: String(localized: "悬疑低音"), subtitle: String(localized: "默认 · 低沉警示音效")),
        NotificationSoundOption(id: "electronic", displayName: String(localized: "电子警示"), subtitle: String(localized: "科技感高频双音")),
        NotificationSoundOption(id: "alarm", displayName: String(localized: "急促滴嘟"), subtitle: String(localized: "强提醒警报")),
        NotificationSoundOption(id: "horn", displayName: String(localized: "号角提醒"), subtitle: String(localized: "穿透力强")),
        NotificationSoundOption(id: "bell", displayName: String(localized: "经典铃铛"), subtitle: String(localized: "明亮单音提醒")),
        NotificationSoundOption(id: "default", displayName: String(localized: "系统默认"), subtitle: String(localized: "跟随 iOS 系统提示音")),
        NotificationSoundOption(id: "silence", displayName: String(localized: "静音"), subtitle: String(localized: "仅横幅提醒不发声")),
    ]

    public static func displayName(for id: String, in options: [NotificationSoundOption]) -> String {
        options.first(where: { $0.id == id })?.displayName ?? id
    }
}

extension Notification.Name {
    public static let networkRoutingPreferenceChanged = Notification.Name("antigravity.network_routing_preference_changed")
    public static let conversationSortOrderChanged = Notification.Name("antigravity.conversation_sort_order_changed")
}

@Observable
public final class AppSettings {
    public static let shared = AppSettings()
    
    private let serverURLKey = "antigravity.server_url"
    private let primaryCloudURLKey = "antigravity.primary_cloud_url"
    private let lanServerURLKey = "antigravity.lan_server_url"
    private let lanServerURLPinnedKey = "antigravity.lan_server_url_pinned"
    private let relayServerURLKey = "antigravity.relay_server_url"
    private let customServerURLKey = "antigravity.custom_server_url"
    private let activeServerURLKey = "antigravity.active_server_url"
    private let enableLiveActivityKey = "antigravity.enable_live_activity"
    private let liveActivitySummaryVisibilityKey = QuotaWidgetConstants.liveActivitySummaryVisibilityKey
    private let liveActivityShowStopButtonKey = QuotaWidgetConstants.liveActivityShowStopButtonKey
    private let liveActivityShowApprovalButtonsKey = QuotaWidgetConstants.liveActivityShowApprovalButtonsKey
    private let enablePushNotificationsKey = "antigravity.enable_push_notifications"
    private let notificationCompleteSoundKey = "antigravity.notification_complete_sound"
    private let notificationActionSoundKey = "antigravity.notification_action_sound"
    private let notificationErrorSoundKey = "antigravity.notification_error_sound"
    private let activeModelKey = "antigravity.active_model"
    private let favoriteModel1Key = "antigravity.favorite_model_1"
    private let favoriteModel2Key = "antigravity.favorite_model_2"
    private let defaultGeminiModelKey = "antigravity.default_gemini_model"
    private let defaultClaudeModelKey = "antigravity.default_claude_model"
    private let defaultOrchestratorModelKey = "antigravity.default_orchestrator_model"
    private let defaultNewSessionProviderKey = "antigravity.default_new_session_provider"
    private let enableVoiceModeKey = "antigravity.enable_voice_mode"
    private let voiceDictationModeKey = "antigravity.voice_dictation_mode"
    private let enableWeChatHoldToTalkKey = "antigravity.enable_wechat_hold_to_talk"
    private let suggestedReplyTapToSendKey = "antigravity.suggested_reply_tap_to_send"
    private let dictationHoldToTalkAutoSendKey = "antigravity.dictation_hold_to_talk_auto_send"
    private let wechatVoiceBarActiveKey = "antigravity.wechat_voice_bar_active"
    private let voiceTroubleshootBubbleShownKey = "antigravity.voice_troubleshoot_bubble_shown"
    private let weeklyPaceCursorKey = "antigravity.weekly_pace_cursor"
    private let selectedQuotaBucketKey = "antigravity.selected_quota_bucket"
    private let modelPickerQuotaEnabledKey = "antigravity.model_picker_quota_enabled"
    private let modelPickerQuotaWeeklyKey = "antigravity.model_picker_quota_weekly"
    private let themeModeKey = "antigravity.theme_mode"
    private let homeIconThemeKey = "antigravity.home_icon_theme_v1"
    private let userBubbleStyleKey = "antigravity.user_bubble_style"
    private let appLanguageKey = "antigravity.app_language"
    private let tabletDesktopWorkbenchEnabledKey = "antigravity.tablet_desktop_workbench_enabled"
    private let shareCardSkinKey = "antigravity.share_card_skin_id"
    private let displayCurrencyKey = "antigravity.display_currency"
    private let tokenHistoryChartKey = "antigravity.token_history_chart_type"
    private let fontSizeScaleKey = "antigravity.font_size_scale"
    private let knowledgeModeKey = "antigravity.knowledge_mode_enabled"
    private let compactCollapseToolsKey = "antigravity.compact_collapse_tools"
    private let compactCollapseTasksKey = "antigravity.compact_collapse_tasks"
    private let compactHideHealthyContextKey = "antigravity.compact_hide_healthy_context"
    private let showToolDetailsKey = "antigravity.show_tool_details"
    private let showRunningTasksExpandedKey = "antigravity.show_running_tasks_expanded"
    private let showAlwaysContextMeterKey = "antigravity.show_always_context_meter"
    private let displayOptionsMigratedKey = "antigravity.display_options_migrated_v1"
    private let taskAssistCollapseMigratedKey = "antigravity.task_assist_collapse_migrated_v1"
    private let newChatLaunchpadEnabledKey = "antigravity.new_chat_launchpad_enabled"
    private let conversationSortOrderKey = "antigravity.conversation_sort_order"
    private let gatewayPlatformKey = "antigravity.gateway_platform"
    private let demoModeKey = "antigravity.demo_mode"
    private let workspaceNotesKey = "antigravity.workspace_notes"
    private let cachedPermissionPresetKey = "antigravity.cached_permission_preset"
    private let showInputBarPermissionChipKey = "antigravity.show_input_bar_permission_chip"
    private let confirmBeforeStopKey = "antigravity.confirm_before_stop"
    private let voiceNameKey = "antigravity.voice_name"
    public static let defaultVoiceName = "Fola"
    public static let defaultAvailableVoices = ["Arlo", "Cleo", "Finn", "Fola", "Gero", "Lora", "Neno", "Olin", "Tari"]
    private let showFloatingQuickNewChatButtonKey = "antigravity.show_floating_quick_new_chat_button"
    private let floatingQuickNewChatVerticalRatioKey = "antigravity.floating_quick_new_chat_vertical_ratio"
    private let floatingQuickNewChatOnLeadingEdgeKey = "antigravity.floating_quick_new_chat_on_leading_edge"
    private let quickNewChatTargetModeKey = "antigravity.quick_new_chat_target_mode"
    private let quickNewChatWorkspaceURIByScopeKey = "antigravity.quick_new_chat_workspace_uri_by_scope"
    private let quickNewChatWorkspaceNameByScopeKey = "antigravity.quick_new_chat_workspace_name_by_scope"
    private let lastUsedQuickNewWorkspaceURIByScopeKey = "antigravity.last_used_quick_new_workspace_uri_by_scope"
    private let lastUsedQuickNewWorkspaceNameByScopeKey = "antigravity.last_used_quick_new_workspace_name_by_scope"
    private let quickNewChatWorkspaceURIKey = "antigravity.quick_new_chat_workspace_uri"
    private let quickNewChatWorkspaceNameKey = "antigravity.quick_new_chat_workspace_name"
    private let lastUsedQuickNewWorkspaceURIKey = "antigravity.last_used_quick_new_workspace_uri"
    private let lastUsedQuickNewWorkspaceNameKey = "antigravity.last_used_quick_new_workspace_name"
    private var isHydratingQuickNewChatScope: Bool = false

    /// Guard flag set during atomic gateway profile switches so intermediate property assignments
    /// do not recursively write back or trigger redundant route-change broadcasts.
    @ObservationIgnored private var isApplyingGatewayProfile: Bool = false

    private func mirrorToActiveGatewayProfileIfNeeded() {
        guard !isApplyingGatewayProfile, !isDemoMode else { return }
        if Thread.isMainThread {
            MainActor.assumeIsolated {
                GatewayProfileStore.shared.updateActiveProfileFromSettings(self)
            }
        } else {
            let expectedEpoch = GatewayRuntimeState.shared.epoch
            let expectedProfileId = GatewayRuntimeState.shared.activeProfileId
            Task { @MainActor in
                guard !self.isApplyingGatewayProfile,
                      !self.isDemoMode,
                      GatewayRuntimeState.shared.epoch == expectedEpoch,
                      GatewayRuntimeState.shared.activeProfileId == expectedProfileId else {
                    return
                }
                GatewayProfileStore.shared.updateActiveProfileFromSettings(self)
            }
        }
    }

    public var workspaceNotes: [String: String] {
        didSet {
            UserDefaults.standard.set(workspaceNotes, forKey: workspaceNotesKey)
            mirrorToActiveGatewayProfileIfNeeded()
        }
    }

    public func workspaceNote(for pathOrUri: String) -> String {
        workspaceNotes[pathOrUri] ?? ""
    }

    public func setWorkspaceNote(_ note: String, for pathOrUri: String) {
        let trimmed = note.trimmingCharacters(in: .whitespacesAndNewlines)
        var next = workspaceNotes
        if trimmed.isEmpty {
            next.removeValue(forKey: pathOrUri)
        } else {
            next[pathOrUri] = trimmed
        }
        workspaceNotes = next
    }

    public enum ConversationSortOrder: String, CaseIterable, Identifiable, Sendable {
        case recent = "recent"
        case lastPrompt = "last_prompt"
        case created = "created"

        public var id: String { rawValue }

        public var displayName: String {
            switch self {
            case .recent: return String(localized: "最近更新")
            case .lastPrompt: return String(localized: "最近提问")
            case .created: return String(localized: "手动排序")
            }
        }

        public var shortDisplayName: String {
            switch self {
            case .recent: return String(localized: "sort.short.updated", defaultValue: "更新")
            case .lastPrompt: return String(localized: "sort.short.prompt", defaultValue: "提问")
            case .created: return String(localized: "sort.short.manual", defaultValue: "手动")
            }
        }

        public var iconName: String {
            switch self {
            case .recent: return "clock.arrow.circlepath"
            case .lastPrompt: return "text.bubble"
            case .created: return "arrow.up.arrow.down"
            }
        }
    }

    public enum QuickNewChatTargetMode: String, CaseIterable, Identifiable, Sendable {
        case workspace = "workspace"
        case lastUsed = "last_used"
        case pureChat = "pure_chat"
        case picker = "picker"

        public var id: String { rawValue }

        public var displayName: String {
            switch self {
            case .workspace: return String(localized: "指定默认工作区")
            case .lastUsed: return String(localized: "记住上次使用的工作区")
            case .pureChat: return String(localized: "独立对话")
            case .picker: return String(localized: "每次弹出工作区列表")
            }
        }
    }

    public var showFloatingQuickNewChatButton: Bool {
        didSet {
            UserDefaults.standard.set(showFloatingQuickNewChatButton, forKey: showFloatingQuickNewChatButtonKey)
        }
    }

    /// 首页快捷新建悬浮钮的垂直位置比例（0.0 = 顶部，1.0 = 底部；默认 0.64 位于右侧边缘偏下拇指舒适区）。
    public var floatingQuickNewChatVerticalRatio: Double {
        didSet {
            let clamped = min(max(floatingQuickNewChatVerticalRatio, 0.12), 0.88)
            if clamped != floatingQuickNewChatVerticalRatio {
                floatingQuickNewChatVerticalRatio = clamped
                return
            }
            UserDefaults.standard.set(clamped, forKey: floatingQuickNewChatVerticalRatioKey)
        }
    }

    /// 首页快捷新建悬浮钮吸附边缘：false = 右侧边缘（默认），true = 左侧边缘。
    public var floatingQuickNewChatOnLeadingEdge: Bool {
        didSet {
            UserDefaults.standard.set(floatingQuickNewChatOnLeadingEdge, forKey: floatingQuickNewChatOnLeadingEdgeKey)
        }
    }

    public var quickNewChatTargetMode: QuickNewChatTargetMode {
        didSet {
            UserDefaults.standard.set(quickNewChatTargetMode.rawValue, forKey: quickNewChatTargetModeKey)
        }
    }

    private var activeQuickNewChatScopeKey: String {
        if isDemoMode {
            return "__demo__"
        }
        if let profileId = GatewayRuntimeState.shared.activeProfileId, !profileId.isEmpty {
            return "profile:\(profileId)"
        }
        return "default"
    }

    private func saveQuickNewChatScopedValue(_ value: String, mapKey: String) {
        guard !isHydratingQuickNewChatScope else { return }
        let scope = activeQuickNewChatScopeKey
        var map = (UserDefaults.standard.dictionary(forKey: mapKey) as? [String: String]) ?? [:]
        if value.isEmpty {
            map.removeValue(forKey: scope)
        } else {
            map[scope] = value
        }
        UserDefaults.standard.set(map, forKey: mapKey)
    }

    private func loadQuickNewChatScopedValue(mapKey: String, legacyKey: String, scope: String) -> String {
        let defaults = UserDefaults.standard
        if let map = defaults.dictionary(forKey: mapKey) as? [String: String],
           let scoped = map[scope] {
            return scoped
        }
        if scope == "__demo__" {
            return ""
        }
        return defaults.string(forKey: legacyKey) ?? ""
    }

    public func hydrateQuickNewChatWorkspaceForActiveScope() {
        isHydratingQuickNewChatScope = true
        defer { isHydratingQuickNewChatScope = false }
        let scope = activeQuickNewChatScopeKey
        let nextURI = loadQuickNewChatScopedValue(mapKey: quickNewChatWorkspaceURIByScopeKey, legacyKey: quickNewChatWorkspaceURIKey, scope: scope)
        let nextName = loadQuickNewChatScopedValue(mapKey: quickNewChatWorkspaceNameByScopeKey, legacyKey: quickNewChatWorkspaceNameKey, scope: scope)
        let nextLastURI = loadQuickNewChatScopedValue(mapKey: lastUsedQuickNewWorkspaceURIByScopeKey, legacyKey: lastUsedQuickNewWorkspaceURIKey, scope: scope)
        let nextLastName = loadQuickNewChatScopedValue(mapKey: lastUsedQuickNewWorkspaceNameByScopeKey, legacyKey: lastUsedQuickNewWorkspaceNameKey, scope: scope)
        if quickNewChatWorkspaceURI != nextURI { quickNewChatWorkspaceURI = nextURI }
        if quickNewChatWorkspaceName != nextName { quickNewChatWorkspaceName = nextName }
        if lastUsedQuickNewWorkspaceURI != nextLastURI { lastUsedQuickNewWorkspaceURI = nextLastURI }
        if lastUsedQuickNewWorkspaceName != nextLastName { lastUsedQuickNewWorkspaceName = nextLastName }
    }

    public var quickNewChatWorkspaceURI: String {
        didSet {
            saveQuickNewChatScopedValue(quickNewChatWorkspaceURI, mapKey: quickNewChatWorkspaceURIByScopeKey)
        }
    }

    public var quickNewChatWorkspaceName: String {
        didSet {
            saveQuickNewChatScopedValue(quickNewChatWorkspaceName, mapKey: quickNewChatWorkspaceNameByScopeKey)
        }
    }

    public var lastUsedQuickNewWorkspaceURI: String {
        didSet {
            saveQuickNewChatScopedValue(lastUsedQuickNewWorkspaceURI, mapKey: lastUsedQuickNewWorkspaceURIByScopeKey)
        }
    }

    public var lastUsedQuickNewWorkspaceName: String {
        didSet {
            saveQuickNewChatScopedValue(lastUsedQuickNewWorkspaceName, mapKey: lastUsedQuickNewWorkspaceNameByScopeKey)
        }
    }

    private func quickNewChatPolicyMode() -> QuickNewChatTargetPolicy.Mode {
        switch quickNewChatTargetMode {
        case .workspace: return .workspace
        case .lastUsed: return .lastUsed
        case .pureChat: return .pureChat
        case .picker: return .picker
        }
    }

    private static func quickNewChatCandidate(from project: ProjectItem) -> QuickNewChatTargetPolicy.Candidate {
        QuickNewChatTargetPolicy.Candidate(
            id: project.id,
            uri: project.uri,
            rawId: project.rawId,
            name: project.name,
            displayName: project.displayName,
            isPureChat: project.isPureChat,
            isCloud: project.isCloud,
            archived: project.archived
        )
    }

    public func selectQuickNewChatDefaultWorkspace(_ project: ProjectItem) {
        guard !project.isPureChat && !project.isCloud && !project.archived else { return }
        let key = !project.uri.isEmpty ? project.uri : (project.rawId ?? "")
        quickNewChatWorkspaceURI = key
        quickNewChatWorkspaceName = project.name
        quickNewChatTargetMode = .workspace
    }

    public func recordLastUsedQuickNewWorkspace(_ project: ProjectItem) {
        guard let recorded = QuickNewChatTargetPolicy.recordLastUsed(
            for: Self.quickNewChatCandidate(from: project)
        ) else {
            return
        }
        if recorded.uri == QuickNewChatTargetPolicy.pureChatSentinel {
            lastUsedQuickNewWorkspaceURI = recorded.uri
            lastUsedQuickNewWorkspaceName = ""
            return
        }
        if !recorded.uri.isEmpty {
            lastUsedQuickNewWorkspaceURI = recorded.uri
        }
        if !recorded.name.isEmpty {
            lastUsedQuickNewWorkspaceName = recorded.name
        }
    }

    private func matchWorkspaceProject(
        uriOrId: String,
        name: String,
        in projects: [ProjectItem]
    ) -> ProjectItem? {
        let candidates = projects.map(Self.quickNewChatCandidate(from:))
        guard let matched = QuickNewChatTargetPolicy.matchWorkspace(
            uriOrId: uriOrId,
            name: name,
            in: candidates
        ) else {
            return nil
        }
        return projects.first(where: { $0.id == matched.id })
    }

    public func selectedQuickNewChatWorkspace(from projects: [ProjectItem]) -> ProjectItem? {
        guard quickNewChatTargetMode == .workspace else { return nil }
        return matchWorkspaceProject(
            uriOrId: quickNewChatWorkspaceURI,
            name: quickNewChatWorkspaceName,
            in: projects
        )
    }

    public func resolveQuickNewChatProject(from projects: [ProjectItem]) -> ProjectItem? {
        let candidates = projects.map(Self.quickNewChatCandidate(from:))
        let resolved = QuickNewChatTargetPolicy.resolveTarget(
            mode: quickNewChatPolicyMode(),
            selectedWorkspaceURI: quickNewChatWorkspaceURI,
            selectedWorkspaceName: quickNewChatWorkspaceName,
            lastUsedURI: lastUsedQuickNewWorkspaceURI,
            lastUsedName: lastUsedQuickNewWorkspaceName,
            candidates: candidates
        )
        switch resolved {
        case .picker, .none:
            return nil
        case .pureChat:
            return .pureChat
        case .workspace(let id, _):
            return projects.first(where: { $0.id == id })
        }
    }

    public func quickNewChatButtonSubtitle(from projects: [ProjectItem]) -> String? {
        let candidates = projects.map(Self.quickNewChatCandidate(from:))
        let resolved = QuickNewChatTargetPolicy.resolveTarget(
            mode: quickNewChatPolicyMode(),
            selectedWorkspaceURI: quickNewChatWorkspaceURI,
            selectedWorkspaceName: quickNewChatWorkspaceName,
            lastUsedURI: lastUsedQuickNewWorkspaceURI,
            lastUsedName: lastUsedQuickNewWorkspaceName,
            candidates: candidates
        )
        return QuickNewChatTargetPolicy.bottomButtonSubtitle(
            resolved: resolved,
            pureChatLabel: String(localized: "独立对话")
        )
    }

    public func quickNewChatTargetSummary(from projects: [ProjectItem]) -> String {
        let workspaceOnly = projects.filter { !$0.isPureChat && !$0.isCloud && !$0.archived }
        switch quickNewChatTargetMode {
        case .workspace:
            let savedKey = quickNewChatWorkspaceURI.trimmingCharacters(in: .whitespacesAndNewlines)
            let savedName = quickNewChatWorkspaceName.trimmingCharacters(in: .whitespacesAndNewlines)
            if let matched = matchWorkspaceProject(uriOrId: savedKey, name: savedName, in: workspaceOnly) {
                return matched.displayName
            }
            return String(localized: "未指定工作区")
        case .lastUsed:
            if let resolved = resolveQuickNewChatProject(from: workspaceOnly) {
                let targetLabel = resolved.isPureChat ? String(localized: "独立对话") : resolved.displayName
                return "\(String(localized: "上次")) · \(targetLabel)"
            }
            return String(localized: "记住上次工作区")
        case .pureChat:
            return String(localized: "独立对话")
        case .picker:
            return String(localized: "每次弹出工作区列表")
        }
    }

    public var conversationSortOrder: ConversationSortOrder {
        didSet {
            UserDefaults.standard.set(conversationSortOrder.rawValue, forKey: conversationSortOrderKey)
            if oldValue != conversationSortOrder {
                NotificationCenter.default.post(name: .conversationSortOrderChanged, object: conversationSortOrder)
            }
        }
    }

    public enum ConversationListOrder: String, Hashable, Sendable {
        case recentActivity
        case lastPrompt
        case creationTime
    }

    /// Unified compatibility bridge over upstream `conversationSortOrder` so both Settings,
    /// toolbar menus, and manual folder drag-reorder stay in complete sync.
    public var conversationListOrder: ConversationListOrder {
        get {
            switch conversationSortOrder {
            case .created: return .creationTime
            case .lastPrompt: return .lastPrompt
            case .recent: return .recentActivity
            }
        }
        set {
            switch newValue {
            case .creationTime: conversationSortOrder = .created
            case .lastPrompt: conversationSortOrder = .lastPrompt
            case .recentActivity: conversationSortOrder = .recent
            }
        }
    }

    public enum ConversationGroupBy: String, CaseIterable, Identifiable, Sendable {
        case project = "project"
        case repo = "repo"
        case environment = "environment"
        case status = "status"
        case none = "none"

        public var id: String { rawValue }

        public var displayName: String {
            switch self {
            case .project: return String(localized: "项目")
            case .repo: return "Repo"
            case .environment: return String(localized: "环境")
            case .status: return String(localized: "状态")
            case .none: return String(localized: "无")
            }
        }

        public var iconName: String {
            switch self {
            case .project: return "folder.fill"
            case .repo: return "arrow.triangle.branch"
            case .environment: return "desktopcomputer"
            case .status: return "circle.dotted.and.circle"
            case .none: return "list.bullet"
            }
        }
    }

    private let conversationGroupByKey = "antigravity.conversation_group_by"
    private let lastActiveConversationGroupByKey = "antigravity.last_active_conversation_group_by"
    private let groupConversationsByWorkspaceKey = "antigravity.group_conversations_by_workspace"
    private let sortProjectFoldersByRecentActivityKey = "antigravity.sort_project_folders_by_recent_activity"
    private let showHomeStatusFilterBarKey = "antigravity.show_home_status_filter_bar"
    private let duoNotificationTapBehaviorKey = "antigravity.duo_notification_tap_behavior"
    private let showConversationBranchBadgeKey = "antigravity.show_conversation_branch_badge"
    private let cardIconWorkspaceFilterEnabledKey = "antigravity.card_icon_workspace_filter_enabled"
    private let showActiveHostAsHomeTitleKey = "antigravity.show_active_host_as_home_title"
    private let homeBottomLeftKey = "antigravity.home_bottom_left_v1"
    private let homeBottomCenterKey = "antigravity.home_bottom_center_v1"
    private let homeBottomRightKey = "antigravity.home_bottom_right_v1"
    private let homeBottomLeftPluginTargetKey = "antigravity.home_bottom_left_plugin_target_v1"
    private let homeBottomRightPluginTargetKey = "antigravity.home_bottom_right_plugin_target_v1"
    private let taskAssistModeKey = "antigravity.task_assist_mode"
    private let useFloatingOverviewHubKey = "antigravity.use_floating_overview_hub"
    private let useGlassAttachmentPopoverKey = "antigravity.use_glass_attachment_popover"
    private let useFloatingComposerKey = "antigravity.use_floating_composer"
    private let managedQueueMergeEnabledKey = "antigravity.managed_queue_merge_enabled"
    private let messageDeliveryStrategyKey = "antigravity.message_delivery_strategy"
    private let cacheRetentionDaysKey = "antigravity.cache_retention_days"
    private let mediaCacheMaxMBKey = "antigravity.media_cache_max_mb"

    /// 上一次启用的非「无」分组依据，便于通过快捷开关关闭分组后再次开启时原样恢复（默认「项目」）
    public var lastActiveConversationGroupBy: ConversationGroupBy {
        didSet {
            if lastActiveConversationGroupBy == .none {
                lastActiveConversationGroupBy = .project
                return
            }
            UserDefaults.standard.set(lastActiveConversationGroupBy.rawValue, forKey: lastActiveConversationGroupByKey)
        }
    }

    /// 首页分组依据（对齐 Antigravity 桌面端：项目 / Repo / 环境 / 状态 / 无）
    public var conversationGroupBy: ConversationGroupBy {
        didSet {
            UserDefaults.standard.set(conversationGroupBy.rawValue, forKey: conversationGroupByKey)
            if conversationGroupBy != .none && lastActiveConversationGroupBy != conversationGroupBy {
                lastActiveConversationGroupBy = conversationGroupBy
            }
            let grouped = conversationGroupBy != .none
            if groupConversationsByWorkspace != grouped {
                groupConversationsByWorkspace = grouped
            }
        }
    }

    /// 首页工作区工作台模式（兼容原有布尔开关；开启时自动恢复上次分组依据，关闭时切为「无」）
    public var groupConversationsByWorkspace: Bool {
        didSet {
            UserDefaults.standard.set(groupConversationsByWorkspace, forKey: groupConversationsByWorkspaceKey)
            if groupConversationsByWorkspace && conversationGroupBy == .none {
                conversationGroupBy = lastActiveConversationGroupBy == .none ? .project : lastActiveConversationGroupBy
            } else if !groupConversationsByWorkspace && conversationGroupBy != .none {
                conversationGroupBy = .none
            }
        }
    }

    /// 快捷开启或关闭首页列表分组；开启时自动恢复最近一次使用的分组依据（首次默认「项目」）
    public func setConversationGroupingEnabled(_ enabled: Bool) {
        if enabled {
            let target = lastActiveConversationGroupBy == .none ? .project : lastActiveConversationGroupBy
            conversationGroupBy = target
        } else {
            conversationGroupBy = .none
        }
    }

    /// 按项目分组且选择「最近活动」排序时，允许解除项目顺序锁定并按最近活动动态排序（本机偏好，默认关闭）
    public var sortProjectFoldersByRecentActivity: Bool {
        didSet {
            UserDefaults.standard.set(sortProjectFoldersByRecentActivity, forKey: sortProjectFoldersByRecentActivityKey)
        }
    }

    /// 首页状态快捷筛选条（全部 / 运行中 / 待处理 / 已完成 / 草稿；本机偏好，默认关闭）
    public var showHomeStatusFilterBar: Bool {
        didSet {
            UserDefaults.standard.set(showHomeStatusFilterBar, forKey: showHomeStatusFilterBarKey)
        }
    }

    /// iPhone Duo 点击系统推送通知的跳转目标（直达对应会话 / 打开通知中心；默认直达对应会话）
    public var duoNotificationTapBehavior: DuoNotificationTapBehavior {
        didSet {
            UserDefaults.standard.set(duoNotificationTapBehavior.rawValue, forKey: duoNotificationTapBehaviorKey)
        }
    }

    /// 首页会话卡片 Git 分支标签（如 main；本机偏好，默认关闭）
    public var showConversationBranchBadge: Bool {
        didSet {
            UserDefaults.standard.set(showConversationBranchBadge, forKey: showConversationBranchBadgeKey)
        }
    }

    /// 首页会话卡片左下角项目图标点击聚合筛选（本机偏好，默认开启；关闭后图标仅作展示，避免打开会话时误触）
    public var cardIconWorkspaceFilterEnabled: Bool {
        didSet {
            UserDefaults.standard.set(cardIconWorkspaceFilterEnabled, forKey: cardIconWorkspaceFilterEnabledKey)
        }
    }

    /// 首页大标题显示当前主机名（本机偏好，默认关闭；开启后首页大标题直接显示当前已连接主机名称）
    public var showActiveHostAsHomeTitle: Bool {
        didSet {
            UserDefaults.standard.set(showActiveHostAsHomeTitle, forKey: showActiveHostAsHomeTitleKey)
        }
    }

    private var isReconcilingHomeBottomSlots: Bool = false

    /// 首页底栏左侧小按钮（默认：首页功能开关；关闭后右侧锁定关闭，中间主按钮全宽居中）
    public var homeBottomLeft: HomeBottomSideItem {
        didSet {
            UserDefaults.standard.set(homeBottomLeft.rawValue, forKey: homeBottomLeftKey)
            reconcileHomeBottomSlots()
        }
    }

    /// 首页底栏中间主按钮（大按钮：搜索框 / 新建对话，默认：搜索框）
    public var homeBottomCenter: HomeBottomCenterItem {
        didSet {
            UserDefaults.standard.set(homeBottomCenter.rawValue, forKey: homeBottomCenterKey)
            reconcileHomeBottomSlots(previousCenter: oldValue)
        }
    }

    /// 首页底栏右侧小按钮（默认关闭，关闭时中间主按钮自动延伸至最右边）
    public var homeBottomRight: HomeBottomSideItem {
        didSet {
            UserDefaults.standard.set(homeBottomRight.rawValue, forKey: homeBottomRightKey)
            reconcileHomeBottomSlots()
        }
    }

    /// 左侧自定义插件入口绑定目标（含标题与图标快照，切主机或停用时不清空）
    public var homeBottomLeftPluginTarget: HomeBottomPluginTarget? {
        didSet {
            if let target = homeBottomLeftPluginTarget,
               let data = try? JSONEncoder().encode(target) {
                UserDefaults.standard.set(data, forKey: homeBottomLeftPluginTargetKey)
            } else {
                UserDefaults.standard.removeObject(forKey: homeBottomLeftPluginTargetKey)
            }
            reconcileHomeBottomSlots()
        }
    }

    /// 右侧自定义插件入口绑定目标（含标题与图标快照，切主机或停用时不清空）
    public var homeBottomRightPluginTarget: HomeBottomPluginTarget? {
        didSet {
            if let target = homeBottomRightPluginTarget,
               let data = try? JSONEncoder().encode(target) {
                UserDefaults.standard.set(data, forKey: homeBottomRightPluginTargetKey)
            } else {
                UserDefaults.standard.removeObject(forKey: homeBottomRightPluginTargetKey)
            }
            reconcileHomeBottomSlots()
        }
    }

    public var homeBottomSlots: HomeBottomBarSlots {
        HomeBottomBarSlots(
            left: homeBottomLeft,
            center: homeBottomCenter,
            right: homeBottomRight,
            leftPluginTarget: homeBottomLeftPluginTarget,
            rightPluginTarget: homeBottomRightPluginTarget
        )
    }

    public var effectiveHomeBottomRight: HomeBottomSideItem {
        homeBottomSlots.effectiveRight
    }

    public var homeBottomHasAnySearch: Bool {
        homeBottomSlots.hasAnySearch
    }

    public func applyHomeBottomPreset(_ preset: HomeBottomBarPresetDescriptor) {
        isReconcilingHomeBottomSlots = true
        homeBottomLeft = preset.left
        homeBottomCenter = preset.center
        homeBottomRight = preset.left == .none ? .none : preset.right
        isReconcilingHomeBottomSlots = false
        reconcileHomeBottomSlots()
    }

    public func homeBottomSummaryText() -> String {
        let slots = homeBottomSlots
        if let matched = HomeBottomBarPolicy.presets.first(where: {
            $0.left == slots.left && $0.center == slots.center && $0.right == slots.effectiveRight
        }) {
            return matched.localizedTitle
        }
        return String(localized: "自定义")
    }

    private func reconcileHomeBottomSlots(previousCenter: HomeBottomCenterItem? = nil) {
        guard !isReconcilingHomeBottomSlots else { return }
        isReconcilingHomeBottomSlots = true
        defer { isReconcilingHomeBottomSlots = false }
        let reconciled = HomeBottomBarPolicy.reconcile(homeBottomSlots, previousCenter: previousCenter)
        if homeBottomLeft != reconciled.left {
            homeBottomLeft = reconciled.left
        }
        if homeBottomCenter != reconciled.center {
            homeBottomCenter = reconciled.center
        }
        if homeBottomRight != reconciled.right {
            homeBottomRight = reconciled.right
        }
    }

    /// 对话页任务辅助形态：顶栏徽标 / 悬浮胶囊 / 底部任务栏（新装与原概览浮层用户默认升级为顶栏徽标）
    public var taskAssistMode: TaskAssistMode {
        didSet {
            UserDefaults.standard.set(taskAssistMode.rawValue, forKey: taskAssistModeKey)
            let expectedHub = taskAssistMode.usesOverviewHub
            if useFloatingOverviewHub != expectedHub {
                useFloatingOverviewHub = expectedHub
            }
        }
    }

    /// 对话页是否启用右上角「概览」浮层体系（兼容派生属性，与 taskAssistMode 双向同步）
    public var useFloatingOverviewHub: Bool {
        didSet {
            UserDefaults.standard.set(useFloatingOverviewHub, forKey: useFloatingOverviewHubKey)
            if useFloatingOverviewHub && taskAssistMode == .bottomBar {
                taskAssistMode = .topBar
            } else if !useFloatingOverviewHub && taskAssistMode != .bottomBar {
                taskAssistMode = .bottomBar
            }
        }
    }

    /// 对话页附件选择方式：false = 经典相册直选抽屉（默认），true = 轻量玻璃气泡菜单（免完整相册权限）
    public var useGlassAttachmentPopover: Bool {
        didSet {
            UserDefaults.standard.set(useGlassAttachmentPopover, forKey: useGlassAttachmentPopoverKey)
        }
    }

    /// 工作台子选项：底部 24pt 圆角悬浮输入框（默认关闭，仅由用户手动开启，开启后在待确认/异常态提供「忽略」按钮）
    public var useFloatingComposer: Bool {
        didSet {
            UserDefaults.standard.set(useFloatingComposer, forKey: useFloatingComposerKey)
        }
    }

    /// 界面显示子选项：队列合并发送（默认关闭保持经典上游直通队列，开启后与网关 /gateway/queue-mode 同步）
    public var managedQueueMergeEnabled: Bool {
        didSet {
            UserDefaults.standard.set(managedQueueMergeEnabled, forKey: managedQueueMergeEnabledKey)
        }
    }

    /// 运行中发送消息策略（与 Antigravity 桌面端 queuedMessageDeliveryStrategy 双向同步："immediate" | "queue"）
    public var messageDeliveryStrategy: String {
        didSet {
            let norm = (messageDeliveryStrategy == "immediate") ? "immediate" : "queue"
            if norm != messageDeliveryStrategy {
                messageDeliveryStrategy = norm
                return
            }
            UserDefaults.standard.set(norm, forKey: messageDeliveryStrategyKey)
        }
    }

    /// 实时语音音色（与桌面端 ~/.gemini/config/config.json userSettings.voiceName 同步，下次会话生效）
    public var voiceName: String {
        didSet {
            let clean = voiceName.trimmingCharacters(in: .whitespacesAndNewlines)
            let resolved = clean.isEmpty ? Self.defaultVoiceName : clean
            if resolved != voiceName {
                voiceName = resolved
                return
            }
            UserDefaults.standard.set(resolved, forKey: voiceNameKey)
        }
    }

    /// 网关返回的可用实时语音音色列表（含上游未来新增自定义音色）
    public var availableVoices: [String] = AppSettings.defaultAvailableVoices

    public func updateAvailableVoices(_ voices: [String]) {
        var dedup: [String] = []
        var seen: Set<String> = []
        for raw in voices {
            let clean = raw.trimmingCharacters(in: .whitespacesAndNewlines)
            guard !clean.isEmpty else { continue }
            let key = clean.lowercased()
            if seen.insert(key).inserted {
                dedup.append(clean)
            }
        }
        if !dedup.isEmpty {
            availableVoices = dedup
        }
    }

    /// 本地历史消息与发送媒体滚动缓存保留天数（默认 2 天，可设 1/2/3/7/14/30 天）
    public var cacheRetentionDays: Int {
        didSet {
            let clamped = max(1, min(30, cacheRetentionDays))
            if clamped != cacheRetentionDays {
                cacheRetentionDays = clamped
                return
            }
            UserDefaults.standard.set(clamped, forKey: cacheRetentionDaysKey)
        }
    }

    /// 本地图片与视频缓存空间上限（MB，默认 1024 MB = 1 GB，按最久未访问滚动清理）
    public var mediaCacheMaxMB: Int {
        didSet {
            let clamped = max(100, min(4096, mediaCacheMaxMB))
            if clamped != mediaCacheMaxMB {
                mediaCacheMaxMB = clamped
                return
            }
            UserDefaults.standard.set(clamped, forKey: mediaCacheMaxMBKey)
        }
    }

    public enum FontSizeScale: String, CaseIterable, Identifiable, Sendable {
        case compact = "compact"
        case scale95 = "scale95"
        case standard = "standard"
        case scale105 = "scale105"
        case scale110 = "scale110"
        case comfortable = "comfortable"
        case scale120 = "scale120"
        case scale125 = "scale125"
        case large = "large"
        case scale150 = "scale150"
        case scale175 = "scale175"

        public var id: String { rawValue }

        public var percent: Int {
            switch self {
            case .compact: return 90
            case .scale95: return 95
            case .standard: return 100
            case .scale105: return 105
            case .scale110: return 110
            case .comfortable: return 115
            case .scale120: return 120
            case .scale125: return 125
            case .large: return 130
            case .scale150: return 150
            case .scale175: return 175
            }
        }

        public var stepIndex: Int {
            Self.allCases.firstIndex(of: self) ?? 2
        }

        public static func from(stepIndex: Int) -> FontSizeScale {
            let cases = Self.allCases
            let clamped = max(0, min(cases.count - 1, stepIndex))
            return cases[clamped]
        }

        public static func fromPersisted(_ raw: String?) -> FontSizeScale {
            guard let trimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines), !trimmed.isEmpty else {
                return .standard
            }
            if trimmed == "default" { return .standard }
            return FontSizeScale(rawValue: trimmed) ?? .standard
        }

        public var displayName: String {
            switch self {
            case .compact: return String(localized: "紧凑 (90%)")
            case .standard: return String(localized: "标准 (100%)")
            case .comfortable: return String(localized: "舒适 (115%)")
            case .large: return String(localized: "大号 (130%)")
            case .scale95, .scale105, .scale110, .scale120, .scale125, .scale150, .scale175:
                return "\(percent)%"
            }
        }

        public var bodyScale: CGFloat {
            CGFloat(percent) / 100.0
        }

        public var codeScale: CGFloat {
            switch self {
            case .compact: return 0.88
            case .scale95: return 0.94
            case .standard: return 1.00
            case .scale105: return 1.04
            case .scale110: return 1.08
            case .comfortable: return 1.12
            case .scale120: return 1.16
            case .scale125: return 1.20
            case .large: return 1.24
            case .scale150: return 1.40
            case .scale175: return 1.60
            }
        }
    }
    
    public nonisolated static func normalizedGatewayPlatform(_ raw: String?) -> String? {
        ConnectionRoutePolicy.normalizedGatewayPlatform(raw)
    }

    public func updateGatewayPlatformIfChanged(_ raw: String?) {
        guard let normalized = Self.normalizedGatewayPlatform(raw) else { return }
        if gatewayPlatform != normalized {
            gatewayPlatform = normalized
        }
    }

    public var gatewayPlatform: String? {
        didSet {
            if let normalized = Self.normalizedGatewayPlatform(gatewayPlatform) {
                UserDefaults.standard.set(normalized, forKey: gatewayPlatformKey)
            } else {
                UserDefaults.standard.removeObject(forKey: gatewayPlatformKey)
            }
            mirrorToActiveGatewayProfileIfNeeded()
        }
    }

    public var gatewayPlatformDisplayName: String {
        switch Self.normalizedGatewayPlatform(gatewayPlatform) {
        case "windows":
            return String(localized: "Windows 网关")
        case "darwin":
            return String(localized: "Mac 网关")
        case "linux":
            return String(localized: "Linux 网关")
        default:
            return String(localized: "电脑网关")
        }
    }
    
    public var rawServerURL: String {
        didSet {
            UserDefaults.standard.set(rawServerURL, forKey: serverURLKey)
            if !isApplyingGatewayProfile && activeServerURL != rawServerURL {
                activeServerURL = rawServerURL
            }
            mirrorToActiveGatewayProfileIfNeeded()
        }
    }
    
    public var primaryCloudURL: String? {
        didSet {
            if let val = primaryCloudURL?.trimmingCharacters(in: .whitespacesAndNewlines), !val.isEmpty {
                if !NetworkTransport.isLocalOrPrivateHost(val) {
                    UserDefaults.standard.set(val, forKey: primaryCloudURLKey)
                } else {
                    UserDefaults.standard.removeObject(forKey: primaryCloudURLKey)
                }
            } else {
                UserDefaults.standard.removeObject(forKey: primaryCloudURLKey)
            }
            mirrorToActiveGatewayProfileIfNeeded()
        }
    }
    
    public var lanServerURL: String? {
        didSet {
            if let val = lanServerURL, !val.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                UserDefaults.standard.set(val, forKey: lanServerURLKey)
            } else {
                UserDefaults.standard.removeObject(forKey: lanServerURLKey)
                if !isApplyingGatewayProfile && lanServerURLPinned {
                    lanServerURLPinned = false
                }
            }
            mirrorToActiveGatewayProfileIfNeeded()
        }
    }

    /// Marks `lanServerURL` as explicitly saved by the user so automatic `/api/v1/auth/endpoints`
    /// or `X-Antigravity-Lan-URL` self-healing never overwrites custom RFC1918/Subnet Router addresses.
    public var lanServerURLPinned: Bool {
        didSet {
            UserDefaults.standard.set(lanServerURLPinned, forKey: lanServerURLPinnedKey)
            mirrorToActiveGatewayProfileIfNeeded()
        }
    }

    /// Saves or clears a user-entered LAN address from Settings, updating `lanServerURLPinned` atomically.
    public func setUserLanServerURL(_ raw: String?) {
        let trimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        let normalized = trimmed.isEmpty ? nil : trimmed
        self.lanServerURL = normalized
        self.lanServerURLPinned = (normalized != nil)
    }

    public var relayServerURL: String? {
        didSet {
            if let val = relayServerURL {
                UserDefaults.standard.set(val, forKey: relayServerURLKey)
            } else {
                UserDefaults.standard.removeObject(forKey: relayServerURLKey)
            }
            mirrorToActiveGatewayProfileIfNeeded()
        }
    }
    
    public var customServerURL: String? {
        didSet {
            if let val = customServerURL {
                UserDefaults.standard.set(val, forKey: customServerURLKey)
            } else {
                UserDefaults.standard.removeObject(forKey: customServerURLKey)
            }
            mirrorToActiveGatewayProfileIfNeeded()
        }
    }

    public var cfAccessClientId: String? {
        guard !isDemoMode else { return nil }
        return CloudflareAccessAuth.sanitizeHeaderValue(KeychainHelper.shared.read(key: .cfAccessClientId))
    }

    public var cfAccessClientSecret: String? {
        guard !isDemoMode else { return nil }
        return CloudflareAccessAuth.sanitizeHeaderValue(KeychainHelper.shared.read(key: .cfAccessClientSecret))
    }

    public var hasCloudflareAccessCredentials: Bool {
        cfAccessClientId != nil && cfAccessClientSecret != nil
    }

    public func saveCloudflareAccessCredentials(clientId: String, clientSecret: String) {
        guard !isDemoMode else { return }
        guard let cleanId = CloudflareAccessAuth.sanitizeHeaderValue(clientId),
              let cleanSecret = CloudflareAccessAuth.sanitizeHeaderValue(clientSecret) else {
            return
        }
        KeychainHelper.shared.save(key: .cfAccessClientId, value: cleanId)
        KeychainHelper.shared.save(key: .cfAccessClientSecret, value: cleanSecret)
        syncWidgetConfiguration(reloadWidget: true)
        DispatchQueue.main.async {
            NotificationCenter.default.post(name: .networkRoutingPreferenceChanged, object: nil)
        }
    }

    public func clearCloudflareAccessCredentials() {
        guard !isDemoMode else { return }
        KeychainHelper.shared.delete(key: .cfAccessClientId)
        KeychainHelper.shared.delete(key: .cfAccessClientSecret)
        syncWidgetConfiguration(reloadWidget: true)
        DispatchQueue.main.async {
            NotificationCenter.default.post(name: .networkRoutingPreferenceChanged, object: nil)
        }
    }
    
    public var activeServerURL: String? {
        didSet {
            if let val = activeServerURL {
                UserDefaults.standard.set(val, forKey: activeServerURLKey)
            } else {
                UserDefaults.standard.removeObject(forKey: activeServerURLKey)
            }
            mirrorToActiveGatewayProfileIfNeeded()
            guard !isApplyingGatewayProfile else { return }
            let oldClean = oldValue?
                .trimmingCharacters(in: .whitespacesAndNewlines)
                .trimmingCharacters(in: CharacterSet(charactersIn: "/"))
                .lowercased()
            let newClean = activeServerURL?
                .trimmingCharacters(in: .whitespacesAndNewlines)
                .trimmingCharacters(in: CharacterSet(charactersIn: "/"))
                .lowercased()
            if oldClean != newClean {
                DispatchQueue.main.async {
                    NotificationCenter.default.post(name: .networkRoutingPreferenceChanged, object: nil)
                }
            }
        }
    }
    
    public var enableLiveActivities: Bool {
        didSet {
            UserDefaults.standard.set(enableLiveActivities, forKey: enableLiveActivityKey)
        }
    }

    /// 实时活动与灵动岛标题与摘要显示模式（全部显示 / 锁屏隐藏 / 全部隐藏），仅本机生效并双写至 App Group。
    public var liveActivitySummaryVisibility: LiveActivitySummaryVisibility {
        didSet {
            UserDefaults.standard.set(liveActivitySummaryVisibility.rawValue, forKey: liveActivitySummaryVisibilityKey)
            QuotaWidgetStore.shared.saveLiveActivitySummaryVisibility(liveActivitySummaryVisibility)
        }
    }

    /// 灵动岛与锁屏实时活动是否显示停止按钮（默认开启），仅本机生效并双写至 App Group。
    public var liveActivityShowStopButton: Bool {
        didSet {
            UserDefaults.standard.set(liveActivityShowStopButton, forKey: liveActivityShowStopButtonKey)
            QuotaWidgetStore.shared.saveLiveActivityShowStopButton(liveActivityShowStopButton)
        }
    }

    /// 灵动岛与锁屏实时活动是否显示审批按钮（默认开启），仅本机生效并双写至 App Group。
    public var liveActivityShowApprovalButtons: Bool {
        didSet {
            UserDefaults.standard.set(liveActivityShowApprovalButtons, forKey: liveActivityShowApprovalButtonsKey)
            QuotaWidgetStore.shared.saveLiveActivityShowApprovalButtons(liveActivityShowApprovalButtons)
        }
    }

    public var enablePushNotifications: Bool {
        didSet {
            UserDefaults.standard.set(enablePushNotifications, forKey: enablePushNotificationsKey)
        }
    }

    public var notificationCompleteSound: String {
        didSet {
            UserDefaults.standard.set(notificationCompleteSound, forKey: notificationCompleteSoundKey)
        }
    }

    public var notificationActionSound: String {
        didSet {
            UserDefaults.standard.set(notificationActionSound, forKey: notificationActionSoundKey)
        }
    }

    public var notificationErrorSound: String {
        didSet {
            UserDefaults.standard.set(notificationErrorSound, forKey: notificationErrorSoundKey)
        }
    }
    
    public var activeModel: String {
        didSet {
            UserDefaults.standard.set(activeModel, forKey: activeModelKey)
        }
    }
    
    /// 是否在输入框右侧显示「实时语音对话」入口按钮（默认关闭，独立于语音转文字听写模式）
    public var enableVoiceMode: Bool {
        didSet {
            UserDefaults.standard.set(enableVoiceMode, forKey: enableVoiceModeKey)
        }
    }

    /// 底部输入栏语音听写三选一模式（默认关闭；与「实时语音对话」解耦）：
    /// - `.off`: 关闭（默认，零 UI 侵入）
    /// - `.holdBar`: 按住长条（微信式左侧切换键 + 按住说话长条）
    /// - `.alwaysMic`: 常驻麦克风（Telegram 式按住即发、上滑锁定、左滑删除）
    public var voiceDictationMode: VoiceDictationMode {
        didSet {
            UserDefaults.standard.set(voiceDictationMode.rawValue, forKey: voiceDictationModeKey)
            let legacyHoldBar = (voiceDictationMode == .holdBar)
            if enableWeChatHoldToTalk != legacyHoldBar {
                enableWeChatHoldToTalk = legacyHoldBar
            }
        }
    }

    /// 建议提示词胶囊是否支持轻点直接发送上屏（默认关闭；开启后轻点直接发送，关闭时轻点填框、长按 1.2 秒发送）
    public var suggestedReplyTapToSend: Bool {
        didSet {
            UserDefaults.standard.set(suggestedReplyTapToSend, forKey: suggestedReplyTapToSendKey)
        }
    }

    /// 历史兼容字段：与 `voiceDictationMode == .holdBar` 保持同步
    public var enableWeChatHoldToTalk: Bool {
        didSet {
            UserDefaults.standard.set(enableWeChatHoldToTalk, forKey: enableWeChatHoldToTalkKey)
        }
    }

    /// 是否处于「按住说话长条」听写模式（已与「实时语音对话」解耦）
    public var isWeChatHoldToTalkEnabled: Bool {
        voiceDictationMode == .holdBar
    }

    /// 是否处于「常驻麦克风」Telegram 手势听写模式（已与「实时语音对话」解耦）
    public var isAlwaysVisibleMicEnabled: Bool {
        voiceDictationMode == .alwaysMic
    }

    /// 输入栏是否开启了任意一种语音听写模式
    public var isDictationEnabled: Bool {
        voiceDictationMode != .off
    }

    /// 微信同款按住说话松手后是否直接发送（默认关闭：填入输入框确认后再发）
    public var dictationHoldToTalkAutoSend: Bool {
        didSet {
            UserDefaults.standard.set(dictationHoldToTalkAutoSend, forKey: dictationHoldToTalkAutoSendKey)
        }
    }

    /// 底部输入栏当前是否处于微信同款「按住说话」语音长条模式
    public var wechatVoiceBarActive: Bool {
        didSet {
            UserDefaults.standard.set(wechatVoiceBarActive, forKey: wechatVoiceBarActiveKey)
        }
    }

    /// 语音连接失败排查气泡是否已展示过（安装后永久只弹一次，解除配对不重置）
    public var hasShownVoiceTroubleshootBubble: Bool {
        didSet {
            UserDefaults.standard.set(hasShownVoiceTroubleshootBubble, forKey: voiceTroubleshootBubbleShownKey)
        }
    }

    /// 是否在 Weekly 额度条上显示时间匀速流逝刻度游标（默认开启）
    public var weeklyPaceCursorEnabled: Bool {
        didSet {
            UserDefaults.standard.set(weeklyPaceCursorEnabled, forKey: weeklyPaceCursorKey)
            syncWidgetConfiguration()
            pushRoamingUIPrefPatch(.init(weeklyPaceCursor: weeklyPaceCursorEnabled))
        }
    }

    /// 长按模型选择器的行内是否显示对应额度池剩余百分比（默认开启）
    public var modelPickerQuotaEnabled: Bool {
        didSet {
            UserDefaults.standard.set(modelPickerQuotaEnabled, forKey: modelPickerQuotaEnabledKey)
            pushRoamingUIPrefPatch(.init(modelPickerQuotaEnabled: modelPickerQuotaEnabled))
        }
    }

    /// 模型选择器余量窗口：false = 5h（默认），true = Weekly
    public var modelPickerQuotaWeekly: Bool {
        didSet {
            UserDefaults.standard.set(modelPickerQuotaWeekly, forKey: modelPickerQuotaWeeklyKey)
            pushRoamingUIPrefPatch(.init(modelPickerQuotaWindow: modelPickerQuotaWeekly ? "weekly" : "5h"))
        }
    }

    /// 新建对话页是否展示快捷启动台（默认关闭；开启后展示快捷指令与常用模板，关闭后切回纯空白态并自动拉起键盘）
    public var newChatLaunchpadEnabled: Bool {
        didSet {
            UserDefaults.standard.set(newChatLaunchpadEnabled, forKey: newChatLaunchpadEnabledKey)
            pushRoamingUIPrefPatch(.init(newChatLaunchpadEnabled: newChatLaunchpadEnabled))
        }
    }

    /// 首页额度条默认对齐显示的配额框（默认 Gemini · 5h）
    public var selectedQuotaBucket: QuotaBucketKind {
        didSet {
            UserDefaults.standard.set(selectedQuotaBucket.rawValue, forKey: selectedQuotaBucketKey)
            syncWidgetConfiguration()
            pushRoamingUIPrefPatch(.init(selectedQuotaBucket: selectedQuotaBucket.rawValue))
        }
    }

    /// 规范化漫游应用语言标签，与 Gateway `ui_preferences.go:normalizeAppLanguage` 严格对齐。
    public static func normalizeAppLanguage(_ raw: String?) -> String {
        let trimmed = (raw ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        let low = trimmed.replacingOccurrences(of: "_", with: "-").lowercased()
        if low.isEmpty || low == "system" {
            return "system"
        }
        if low == "zh-hant" || low.hasPrefix("zh-hant-") || low == "zh-tw" || low == "zh-hk" || low == "zh-mo" {
            return "zh-Hant"
        }
        if low == "zh" || low == "zh-cn" || low.hasPrefix("zh-hans") {
            return "zh-CN"
        }
        if low == "en" || low.hasPrefix("en-") {
            return "en"
        }
        if low == "ja" || low.hasPrefix("ja-") {
            return "ja"
        }
        if low == "tr" || low.hasPrefix("tr-") {
            return "tr"
        }
        if low == "vi" || low.hasPrefix("vi-") {
            return "vi"
        }
        if low == "ko" || low.hasPrefix("ko-") {
            return "ko"
        }
        if low == "pt" || low.hasPrefix("pt-") {
            return "pt-BR"
        }
        if low == "ru" || low.hasPrefix("ru-") {
            return "ru"
        }
        if low == "es" || low.hasPrefix("es-") {
            return "es"
        }
        if low == "de" || low.hasPrefix("de-") {
            return "de"
        }
        if low == "fr" || low.hasPrefix("fr-") {
            return "fr"
        }
        if low == "id" || low.hasPrefix("id-") || low == "in" || low.hasPrefix("in-") {
            return "id"
        }
        if low == "th" || low.hasPrefix("th-") {
            return "th"
        }
        if low == "it" || low.hasPrefix("it-") {
            return "it"
        }
        if low == "pl" || low.hasPrefix("pl-") {
            return "pl"
        }
        if low == "ar" || low.hasPrefix("ar-") {
            return "ar"
        }
        if low == "uk" || low.hasPrefix("uk-") {
            return "uk"
        }
        if low == "he" || low.hasPrefix("he-") || low == "iw" || low.hasPrefix("iw-") {
            return "he"
        }
        if low == "ms" || low.hasPrefix("ms-") {
            return "ms"
        }
        return "system"
    }

    /// 跨端漫游应用语言偏好："system" | "zh-CN" | "zh-Hant" | "en" | "ja" | "tr" | "vi" | "ko" | "pt-BR" | "ru" | "es" | "de" | "fr" | "id" | "th" | "it" | "pl" | "ar" | "uk" | "he" | "ms"（与 Gateway / Web / Android 对齐）
    /// 平板/宽屏可选：内嵌电脑端桌面工作台模式（默认关闭，仅已配对且非演示模式下生效）
    public var tabletDesktopWorkbenchEnabled: Bool {
        didSet {
            UserDefaults.standard.set(tabletDesktopWorkbenchEnabled, forKey: tabletDesktopWorkbenchEnabledKey)
        }
    }

    public var appLanguage: String {
        didSet {
            let normalized = Self.normalizeAppLanguage(appLanguage)
            if appLanguage != normalized {
                appLanguage = normalized
                return
            }
            UserDefaults.standard.set(normalized, forKey: appLanguageKey)
            pushRoamingUIPrefPatch(.init(appLanguage: normalized))
        }
    }

    /// Whether the active native iOS UI language is RTL (Arabic `ar` or Hebrew `he`; all 18 LTR languages return `false`).
    /// Always follows the active native `Bundle.main` localization (`AppUILanguage.current`) rather than the
    /// cross-device Web/Android roaming `appLanguage` preference so native UI strings and layout direction never mismatch.
    public var isRTLLanguage: Bool {
        AppUILanguage.current.isRTL
    }

    /// Locale enforcing Western ASCII digits (`0-9`) when an RTL locale (`ar` / `he`) is active
    /// while preserving that locale's translations; returns `nil` for all 18 LTR languages.
    public var rtlWesternDigitsLocale: Locale? {
        switch AppUILanguage.current {
        case .ar: return Locale(identifier: "ar-u-nu-latn")
        case .he: return Locale(identifier: "he-u-nu-latn")
        default: return nil
        }
    }

    /// 外观主题模式："system"（跟随系统）、"light"（浅色）、"dark"（深色）
    public var themeMode: String {
        didSet {
            if themeMode == "nord" {
                themeMode = "dark"
                return
            }
            UserDefaults.standard.set(themeMode, forKey: themeModeKey)
            QuotaWidgetStore.shared.saveAppThemeMode(rawValue: themeMode)
            applyAppearance()
        }
    }

    /// 首页全局图标配色主题（控制顶栏设置/+、底栏所有操作图标与回顶/回底悬浮图标）
    public enum HomeIconTheme: String, CaseIterable, Identifiable, Codable, Equatable, Hashable, Sendable {
        case indigo = "indigo"
        case monochrome = "monochrome"

        public var id: String { rawValue }

        public var swiftUIColor: Color {
            switch self {
            case .indigo: return .indigo
            case .monochrome: return .primary
            }
        }

        public var uiKitColor: UIColor {
            switch self {
            case .indigo: return .systemIndigo
            case .monochrome: return .label
            }
        }
    }

    /// 首页全局图标主题：默认 Indigo，可切为纯黑白（深色白 / 浅色黑）
    public var homeIconTheme: HomeIconTheme {
        didSet {
            UserDefaults.standard.set(homeIconTheme.rawValue, forKey: homeIconThemeKey)
        }
    }

    /// 对话界面用户消息气泡配色（默认 .indigo，保持老用户升级视觉一致）
    public var userBubbleStyle: UserBubbleStyle {
        didSet {
            UserDefaults.standard.set(userBubbleStyle.rawValue, forKey: userBubbleStyleKey)
        }
    }

    /// 分享长图卡片（对话分享 & Token 历史分享共用）皮肤 ID；"auto" 表示跟随当前系统明暗
    public var shareCardSkinID: String {
        didSet {
            UserDefaults.standard.set(shareCardSkinID, forKey: shareCardSkinKey)
            pushRoamingUIPrefPatch(.init(shareCardSkinId: shareCardSkinID))
        }
    }

    /// 用量参考费用显示币种；"auto" 表示跟随当前界面语言自动折算本币
    public var displayCurrency: String {
        didSet {
            let norm = DisplayCurrencyFormatter.normalize(displayCurrency)
            if norm != displayCurrency {
                displayCurrency = norm
                return
            }
            UserDefaults.standard.set(displayCurrency, forKey: displayCurrencyKey)
            pushRoamingUIPrefPatch(.init(displayCurrency: displayCurrency))
        }
    }

    /// Token 历史页用户手动选择过的图表类型（空字符串表示自动按活跃天数决定）
    public var tokenHistoryChartType: String {
        didSet {
            UserDefaults.standard.set(tokenHistoryChartType, forKey: tokenHistoryChartKey)
        }
    }

    /// 字体缩放比例：紧凑、标准、舒适
    public var fontSizeScale: FontSizeScale {
        didSet {
            UserDefaults.standard.set(fontSizeScale.rawValue, forKey: fontSizeScaleKey)
        }
    }

    /// 对话界面：展开工具执行详情（默认开启；关闭后收起为单行摘要）
    public var showToolExecutionDetails: Bool {
        didSet {
            UserDefaults.standard.set(showToolExecutionDetails, forKey: showToolDetailsKey)
            pushRoamingUIPrefPatch(.init(showToolDetails: showToolExecutionDetails))
        }
    }

    /// 对话界面：完整展开底部运行任务辅助栏（默认开启；关闭后单行折叠并保留终止按钮）
    public var showRunningTasksExpanded: Bool {
        didSet {
            UserDefaults.standard.set(showRunningTasksExpanded, forKey: showRunningTasksExpandedKey)
            pushRoamingUIPrefPatch(.init(showRunningTasksExpanded: showRunningTasksExpanded))
        }
    }

    /// 对话界面：顶栏常驻上下文胶囊（默认开启；关闭后仅在 ≥ 70% 或预警时显示）
    public var showAlwaysContextMeter: Bool {
        didSet {
            UserDefaults.standard.set(showAlwaysContextMeter, forKey: showAlwaysContextMeterKey)
            pushRoamingUIPrefPatch(.init(showAlwaysContextMeter: showAlwaysContextMeter))
        }
    }

    /// 电脑端同步缓存的 Agent 权限预设模式（"strict" / "default" / "auto" / "turbo"），避免每次打开设置跳变刷新
    public var cachedPermissionPreset: String {
        didSet {
            UserDefaults.standard.set(cachedPermissionPreset, forKey: cachedPermissionPresetKey)
            mirrorToActiveGatewayProfileIfNeeded()
        }
    }

    /// 是否在聊天底边栏显示单会话权限快捷胶囊（默认关闭，保持底边栏零侵入；关闭时仍可长按右上角工具按钮修改当前会话权限）
    public var showInputBarPermissionChip: Bool {
        didSet {
            UserDefaults.standard.set(showInputBarPermissionChip, forKey: showInputBarPermissionChipKey)
            pushRoamingUIPrefPatch(.init(showInputBarPermissionChip: showInputBarPermissionChip))
        }
    }

    /// 点击停止按钮时是否弹窗进行二次确认（默认关闭；开启后所有停止按钮均先弹窗确认，防止误触中断任务）
    public var confirmBeforeStop: Bool {
        didSet {
            UserDefaults.standard.set(confirmBeforeStop, forKey: confirmBeforeStopKey)
            pushRoamingUIPrefPatch(.init(confirmBeforeStop: confirmBeforeStop))
        }
    }

    private var isApplyingRemoteUIPrefs: Bool = false
    private var lastRemoteUIPrefsUpdatedAtMs: Int64 = 0

    public func pushCockpitEmailMaskedToGateway(_ masked: Bool) {
        pushRoamingUIPrefPatch(.init(cockpitEmailMasked: masked))
    }

    private func pushRoamingUIPrefPatch(_ patch: APIClient.RoamingUIPreferencesPatch) {
        guard !isApplyingRemoteUIPrefs, !isDemoMode, isPaired, let gwUrl = gatewayURL else { return }
        Task {
            if let resp = try? await APIClient.shared.updateUIPreferences(patch, baseURL: gwUrl) {
                await MainActor.run {
                    if resp.updatedAtMs > self.lastRemoteUIPrefsUpdatedAtMs {
                        self.lastRemoteUIPrefsUpdatedAtMs = resp.updatedAtMs
                    }
                }
            }
        }
    }

    @MainActor
    public func syncUIPreferencesFromGateway(baseURL: URL) async {
        guard !isDemoMode, isPaired else { return }
        async let remoteTask = try? APIClient.shared.fetchUIPreferences(baseURL: baseURL)
        async let queueStateTask = try? APIClient.shared.fetchQueueModeState(baseURL: baseURL)
        async let fileLimitsTask = try? APIClient.shared.fetchFileTransferLimits(baseURL: baseURL)
        _ = await fileLimitsTask
        if let queueState = await queueStateTask {
            if messageDeliveryStrategy != queueState.deliveryStrategy {
                messageDeliveryStrategy = queueState.deliveryStrategy
            }
            if managedQueueMergeEnabled != queueState.enabled {
                managedQueueMergeEnabled = queueState.enabled
            }
        }
        guard let remote = await remoteTask else { return }
        if remote.updatedAtMs == 0 {
            let masked = UserDefaults.standard.bool(forKey: "cockpit_email_masked")
            let seed = APIClient.RoamingUIPreferencesPatch(
                showToolDetails: showToolExecutionDetails,
                showRunningTasksExpanded: showRunningTasksExpanded,
                showAlwaysContextMeter: showAlwaysContextMeter,
                newChatLaunchpadEnabled: newChatLaunchpadEnabled,
                weeklyPaceCursor: weeklyPaceCursorEnabled,
                modelPickerQuotaEnabled: modelPickerQuotaEnabled,
                modelPickerQuotaWindow: modelPickerQuotaWeekly ? "weekly" : "5h",
                showInputBarPermissionChip: showInputBarPermissionChip,
                confirmBeforeStop: confirmBeforeStop,
                // Keep mobile home workspace workbench mode device-local so iOS's default false never flips Desktop Web's default true on fresh gateways.
                groupByWorkspace: nil,
                selectedQuotaBucket: selectedQuotaBucket.rawValue,
                cockpitEmailMasked: masked,
                shareCardSkinId: shareCardSkinID,
                displayCurrency: displayCurrency,
                appLanguage: appLanguage,
                ifUnsetOnly: true
            )
            if let seeded = try? await APIClient.shared.updateUIPreferences(seed, baseURL: baseURL) {
                lastRemoteUIPrefsUpdatedAtMs = max(lastRemoteUIPrefsUpdatedAtMs, seeded.updatedAtMs)
                // Always reconcile against returned server snapshot so losing a first-seed race converges immediately.
                applyRemoteUIPreferences(seeded)
            }
            return
        }
        guard remote.updatedAtMs > lastRemoteUIPrefsUpdatedAtMs else { return }
        lastRemoteUIPrefsUpdatedAtMs = remote.updatedAtMs
        applyRemoteUIPreferences(remote)
    }

    @MainActor
    private func applyRemoteUIPreferences(_ remote: APIClient.RoamingUIPreferences) {
        isApplyingRemoteUIPrefs = true
        defer { isApplyingRemoteUIPrefs = false }

        if showToolExecutionDetails != remote.showToolDetails {
            showToolExecutionDetails = remote.showToolDetails
        }
        // Retired single-line collapse preference: ignore remote false so bottom task bar always stays expanded.
        if !showRunningTasksExpanded {
            showRunningTasksExpanded = true
        }
        if showAlwaysContextMeter != remote.showAlwaysContextMeter {
            showAlwaysContextMeter = remote.showAlwaysContextMeter
        }
        if newChatLaunchpadEnabled != remote.newChatLaunchpadEnabled {
            newChatLaunchpadEnabled = remote.newChatLaunchpadEnabled
        }
        if weeklyPaceCursorEnabled != remote.weeklyPaceCursor {
            weeklyPaceCursorEnabled = remote.weeklyPaceCursor
        }
        if modelPickerQuotaEnabled != remote.modelPickerQuotaEnabled {
            modelPickerQuotaEnabled = remote.modelPickerQuotaEnabled
        }
        let remoteWeekly = (remote.modelPickerQuotaWindow.lowercased() == "weekly")
        if modelPickerQuotaWeekly != remoteWeekly {
            modelPickerQuotaWeekly = remoteWeekly
        }
        if showInputBarPermissionChip != remote.showInputBarPermissionChip {
            showInputBarPermissionChip = remote.showInputBarPermissionChip
        }
        if let remoteConfirmStop = remote.confirmBeforeStop, confirmBeforeStop != remoteConfirmStop {
            confirmBeforeStop = remoteConfirmStop
        }
        // Keep mobile home workspace workbench mode device-local so Desktop Web's default
        // groupByWorkspace=true never hijacks iOS's minimalist default home feed.
        if let bucket = QuotaBucketKind(rawValue: remote.selectedQuotaBucket), selectedQuotaBucket != bucket {
            selectedQuotaBucket = bucket
        }
        if UserDefaults.standard.bool(forKey: "cockpit_email_masked") != remote.cockpitEmailMasked {
            UserDefaults.standard.set(remote.cockpitEmailMasked, forKey: "cockpit_email_masked")
            syncWidgetConfiguration()
        }
        if !remote.shareCardSkinId.isEmpty && shareCardSkinID != remote.shareCardSkinId {
            shareCardSkinID = remote.shareCardSkinId
        }
        if let rawCur = remote.displayCurrency, !rawCur.isEmpty {
            let normCur = DisplayCurrencyFormatter.normalize(rawCur)
            if displayCurrency != normCur {
                displayCurrency = normCur
            }
        }
        let normalizedLang = Self.normalizeAppLanguage(remote.appLanguage)
        if appLanguage != normalizedLang {
            appLanguage = normalizedLang
        }
    }

    public var shouldCollapseTools: Bool {
        !showToolExecutionDetails
    }

    public var shouldCollapseRunningTasks: Bool {
        false
    }

    /// 是否展示新建对话启动台（默认关闭）
    public var shouldShowNewChatLaunchpad: Bool {
        newChatLaunchpadEnabled
    }

    /// 是否在首页与配额条上显示时间均速基准刻度针（默认开启）
    public var shouldShowWeeklyPaceCursor: Bool {
        weeklyPaceCursorEnabled
    }

    /// 是否在模型选择器行内显示额度池余量（默认开启）
    public var shouldShowModelPickerQuota: Bool {
        modelPickerQuotaEnabled
    }

    public func shouldShowContextMeter(
        _ meter: ContextMeterItem?,
        isRunning: Bool = false,
        hasPendingInteraction: Bool = false
    ) -> Bool {
        guard let meter else { return false }
        guard !showAlwaysContextMeter else { return true }
        return meter.isOverflow == true
            || meter.percentage >= 70
            || meter.hasCacheWarning(isRunning: isRunning, hasPendingInteraction: hasPendingInteraction)
    }

    public func resolvedShareCardSkin(for systemScheme: ColorScheme) -> ThemePreset {
        let fallbackDark: Bool
        switch themeMode {
        case "light": fallbackDark = false
        case "dark": fallbackDark = true
        default: fallbackDark = (systemScheme == .dark)
        }
        if shareCardSkinID == "auto" || shareCardSkinID.isEmpty {
            return fallbackDark ? ThemePresetCatalog.defaultDark : ThemePresetCatalog.defaultLight
        }
        return ThemePresetCatalog.findByThemeKey(shareCardSkinID, fallbackIsDark: fallbackDark)
    }

    public var isNordTheme: Bool { false }

    /// 供需要显式读取目标 ColorScheme 的组件使用。
    /// 注意：不要在根视图上挂载 `.preferredColorScheme(settings.colorScheme)`，
    /// SwiftUI 在 `.dark/.light -> nil` 切换时不会重置已弹出 `.sheet` 的外观，
    /// 全应用外观统一由 `applyAppearance()` 通过 `UIWindow.overrideUserInterfaceStyle` 驱动。
    public var colorScheme: ColorScheme? {
        switch themeMode {
        case "light": return .light
        case "dark": return .dark
        default: return nil
        }
    }

    public var userInterfaceStyle: UIUserInterfaceStyle {
        switch themeMode {
        case "light": return .light
        case "dark": return .dark
        default: return .unspecified
        }
    }

    public func applyAppearance() {
        let update = {
            let style = self.userInterfaceStyle
            let scenes = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }
            for scene in scenes {
                for window in scene.windows {
                    if window.overrideUserInterfaceStyle != style {
                        window.overrideUserInterfaceStyle = style
                    }
                    if let rootVC = window.rootViewController {
                        Self.clearViewControllerAppearanceOverrides(from: rootVC)
                    }
                }
            }
        }
        if Thread.isMainThread {
            update()
        } else {
            DispatchQueue.main.async(execute: update)
        }
    }

    /// 让所有非强制深色画廊的视图控制器保持 `.unspecified`，统一从所属 `UIWindow` 实时继承外观，
    /// 避免已弹出的 `.sheet` 或 `NavigationStack` 子控制器残留旧的 `overrideUserInterfaceStyle`。
    private static func clearViewControllerAppearanceOverrides(from vc: UIViewController) {
        if vc is SingleImagePreviewController || vc is FullScreenGalleryViewController {
            return
        }
        if vc.overrideUserInterfaceStyle != .unspecified {
            vc.overrideUserInterfaceStyle = .unspecified
        }
        for child in vc.children {
            clearViewControllerAppearanceOverrides(from: child)
        }
        if let presented = vc.presentedViewController {
            clearViewControllerAppearanceOverrides(from: presented)
        }
    }
    
    /// 「常用模型」：设置页配置的两个常用模型（全模型全思考强度可选）。
    /// 常用模型 1 为进入新会话的首选模型；单击输入框上方模型胶囊在常用模型 1 与常用模型 2 间快速切换。
    public var favoriteModel1: String {
        didSet { UserDefaults.standard.set(favoriteModel1, forKey: favoriteModel1Key) }
    }

    public var favoriteModel2: String {
        didSet { UserDefaults.standard.set(favoriteModel2, forKey: favoriteModel2Key) }
    }

    /// 新建会话默认选用的具体模型（首选常用模型 1）
    public var defaultNewSessionModel: String { favoriteModel1 }

    public var activeModelEnum: String {
        if let known = ModelCatalogStore.shared.modelEnum(forID: activeModel) { return known }
        if let plannerID = ModelDefaultsLogic.resolvedPlannerModelID(forOrchestratorID: activeModel),
           let knownPlanner = ModelCatalogStore.shared.modelEnum(forID: plannerID) {
            return knownPlanner
        }
        if let staticPlanner = ModelDefaultsLogic.resolvedPlannerEnum(forID: activeModel) {
            return staticPlanner
        }
        switch activeModelProviderKind {
        case .claude: return "MODEL_PLACEHOLDER_M26"
        case .orchestrator: return "MODEL_PLACEHOLDER_M537"
        case .gemini, .other: return "MODEL_PLACEHOLDER_M532"
        }
    }

    public var activeModelDisplayName: String {
        ModelDefaultsLogic.compactDisplayName(forID: activeModel)
    }

    public var activeModelProviderKind: ModelProviderKind {
        ModelDefaultsLogic.providerKind(forID: activeModel)
    }

    public var isClaudeActive: Bool {
        ModelDefaultsLogic.isClaude(activeModel)
    }

    public func toggleActiveModel() {
        activeModel = ModelDefaultsLogic.toggleFavoriteTarget(
            current: activeModel,
            favorite1: favoriteModel1,
            favorite2: favoriteModel2
        )
    }

    public func syncModel(from raw: String?) {
        let target = ModelDefaultsLogic.resolveActive(
            raw: raw,
            current: activeModel,
            geminiDefault: favoriteModel1,
            claudeDefault: favoriteModel2
        )
        if activeModel != target {
            activeModel = target
        }
    }
    
    public var candidateEndpoints: [ServerEndpointItem] {
        var items: [ServerEndpointItem] = []
        if let lan = lanServerURL, !lan.isEmpty {
            let normalized = Self.normalize(raw: lan)?.absoluteString ?? lan
            items.append(ServerEndpointItem(type: "lan", urlString: normalized))
        }
        if let custom = customServerURL, !custom.isEmpty {
            let normalized = Self.normalize(raw: custom)?.absoluteString ?? custom
            items.append(ServerEndpointItem(type: "custom", urlString: normalized))
        }
        if let cloud = primaryCloudURL, !cloud.isEmpty {
            let normalized = Self.normalize(raw: cloud)?.absoluteString ?? cloud
            items.append(ServerEndpointItem(type: "cloudflare", urlString: normalized))
        }
        if items.isEmpty && !rawServerURL.isEmpty {
            let normalized = Self.normalize(raw: rawServerURL)?.absoluteString ?? rawServerURL
            items.append(ServerEndpointItem(type: "primary", urlString: normalized))
        }
        return items
    }
    
    /// Extracts the VPS relay node ID (e.g. `tw2`, `hk1`, `jp1`, `la2`) from `r-<sid>.<node>.<domain>`.
    public static func extractRelayNodeId(from host: String) -> String? {
        let clean = NetworkTransport.extractHost(from: host)
        guard !clean.isEmpty else { return nil }
        let parts = clean.split(separator: ".").map(String.init)
        guard parts.count >= 4, parts[0].hasPrefix("r-") else { return nil }
        let candidate = parts[1].lowercased()
        let reserved: Set<String> = ["mgy", "relay", "ctl", "dispatcher", "www", "api"]
        guard !reserved.contains(candidate),
              candidate.count >= 2, candidate.count <= 8,
              candidate.allSatisfy({ $0.isASCII && ($0.isLetter || $0.isNumber || $0 == "-") }) else {
            return nil
        }
        return candidate
    }

    private static func normalizedEndpointComparisonKey(_ raw: String?) -> String? {
        guard let trimmed = raw?
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .trimmingCharacters(in: CharacterSet(charactersIn: "/"))
            .lowercased(),
              !trimmed.isEmpty else {
            return nil
        }
        return trimmed
    }

    public struct FixedWebAccessLink: Equatable, Sendable {
        public let url: URL
        public let urlString: String
        public let isPermanentPortal: Bool
    }

    /// Derives the permanent dedicated web portal URL (`https://<8hex>.multigravity.app`)
    /// from an official Multigravity E2EE relay endpoint (e.g. `https://r-825a5a50.tw2.multigravity.app`).
    public static func officialRelayPortalURL(from raw: String?) -> String? {
        guard let trimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines),
              !trimmed.isEmpty else {
            return nil
        }
        let host: String = {
            if let parsed = normalize(raw: trimmed), let h = parsed.host, !h.isEmpty {
                return h.trimmingCharacters(in: CharacterSet(charactersIn: "[]")).lowercased()
            }
            var s = trimmed.lowercased()
            if let schemeRange = s.range(of: "://") {
                s = String(s[schemeRange.upperBound...])
            }
            if let slashIdx = s.firstIndex(of: "/") {
                s = String(s[..<slashIdx])
            }
            if let colonIdx = s.firstIndex(of: ":") {
                s = String(s[..<colonIdx])
            }
            return s.trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
        }()

        guard host.hasSuffix(".multigravity.app") || host.hasSuffix(".jiuge.space") else {
            return nil
        }
        let labels = host.split(separator: ".")
        guard let first = labels.first else { return nil }
        let firstStr = String(first)

        let sid: String
        if firstStr.hasPrefix("r-") {
            sid = String(firstStr.dropFirst(2))
        } else if host.hasSuffix(".multigravity.app") && labels.count == 3 {
            sid = firstStr
        } else {
            return nil
        }
        guard sid.count == 8,
              sid.unicodeScalars.allSatisfy({ ($0 >= "0" && $0 <= "9") || ($0 >= "a" && $0 <= "f") }) else {
            return nil
        }
        return "https://\(sid).multigravity.app"
    }

    /// Resolves the best fixed Desktop Web / Mobile PWA link for the currently paired gateway.
    /// Priority: official permanent portal URL > custom/BYO/legacy HTTPS > LAN/active URL.
    public static func resolveFixedWebAccessLink(
        primaryCloudURL: String?,
        relayURL: String?,
        customURL: String?,
        lanURL: String?,
        activeURL: String?,
        rawURL: String?
    ) -> FixedWebAccessLink? {
        for candidate in [primaryCloudURL, relayURL, activeURL, rawURL, customURL] {
            if let portalStr = officialRelayPortalURL(from: candidate),
               let portalURL = URL(string: portalStr) {
                return FixedWebAccessLink(url: portalURL, urlString: portalStr, isPermanentPortal: true)
            }
        }
        for candidate in [customURL, primaryCloudURL, relayURL, lanURL, activeURL, rawURL] {
            guard let trimmed = candidate?.trimmingCharacters(in: .whitespacesAndNewlines),
                  !trimmed.isEmpty,
                  let normalizedURL = normalize(raw: trimmed),
                  let host = normalizedURL.host,
                  !host.isEmpty else {
                continue
            }
            let cleanStr = normalizedURL.absoluteString.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
            guard let finalURL = URL(string: cleanStr) else { continue }
            return FixedWebAccessLink(url: finalURL, urlString: cleanStr, isPermanentPortal: false)
        }
        return nil
    }

    /// Unified classifier for active and candidate gateway routes across settings, diagnostics, and status UI.
    public static func classifyRoute(
        url: URL,
        lanURL: String? = nil,
        customURL: String? = nil,
        isE2EEReady: Bool = E2EECrypto.shared.isReady
    ) -> GatewayRouteDescriptor {
        let rawHost = url.host ?? ""
        let cleanHost = rawHost.trimmingCharacters(in: CharacterSet(charactersIn: "[]")).lowercased()
        let hostDisplay: String = {
            if let port = url.port {
                return cleanHost.contains(":") ? "[\(cleanHost)]:\(port)" : "\(cleanHost):\(port)"
            }
            return cleanHost.isEmpty ? url.absoluteString : cleanHost
        }()
        let isHTTPS = (url.scheme?.lowercased() == "https" || url.scheme?.lowercased() == "wss")
        let targetKey = normalizedEndpointComparisonKey(url.absoluteString)
        let matchesLan = targetKey != nil && targetKey == normalizedEndpointComparisonKey(lanURL)
        let matchesCustom = targetKey != nil && targetKey == normalizedEndpointComparisonKey(customURL)
        let isRelay = E2EECrypto.shared.isRelayHost(cleanHost)
        let isE2EEActive = isHTTPS && isE2EEReady && isRelay

        let kind: GatewayRouteKind
        let relayNodeId: String?
        if matchesLan || NetworkTransport.isLanOnlyHost(cleanHost) {
            kind = .lan
            relayNodeId = nil
        } else if NetworkTransport.isTailscaleHost(cleanHost) {
            kind = .tailscale
            relayNodeId = nil
        } else if matchesCustom {
            kind = .custom
            relayNodeId = nil
        } else if isRelay {
            kind = .e2eeRelay
            relayNodeId = extractRelayNodeId(from: cleanHost)
        } else if CloudflareAnycastAccelerator.isCloudflareTunnelHost(cleanHost)
                    || cleanHost.hasSuffix(".trycloudflare.com")
                    || cleanHost.hasSuffix(".multigravity.app")
                    || cleanHost.hasSuffix(".jiuge.space") {
            kind = .cloudflareTunnel
            relayNodeId = nil
        } else {
            kind = .publicDirect
            relayNodeId = nil
        }

        return GatewayRouteDescriptor(
            kind: kind,
            relayNodeId: relayNodeId,
            hostDisplay: hostDisplay,
            isHTTPS: isHTTPS,
            isE2EEActive: isE2EEActive
        )
    }

    /// Accurately describes the connection channel based on target endpoint and active interface
    public static func describeEndpoint(url: URL, isCellular: Bool) -> String {
        guard let host = url.host, !host.isEmpty else {
            return isCellular ? String(localized: "蜂窝网络") : String(localized: "Wi-Fi")
        }
        let route = classifyRoute(
            url: url,
            lanURL: AppSettings.shared.lanServerURL,
            customURL: AppSettings.shared.customServerURL
        )
        if route.kind == .lan {
            return isCellular
                ? String(localized: "蜂窝网络 (VPN 局域网)")
                : String(localized: "Wi-Fi 局域网直连")
        }
        return isCellular
            ? String(localized: "蜂窝网络 (\(route.shortLabel))")
            : String(localized: "Wi-Fi (\(route.shortLabel))")
    }
    
    /// HTTP is allowed only for loopback, RFC1918, Tailscale CGNAT (100.x), and .local.
    public static func allowsCleartextHTTP(_ hostPort: String) -> Bool {
        NetworkTransport.isLocalOrPrivateHost(hostPort)
    }
    
    public static func normalize(raw: String) -> URL? {
        var clean = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        if clean.isEmpty { return nil }
        
        // 1. Separate scheme if already provided
        var scheme = ""
        if let range = clean.range(of: "://") {
            let parsedScheme = String(clean[..<range.lowerBound]).lowercased()
            // M-2: Strictly enforce http and https schemes
            guard parsedScheme == "http" || parsedScheme == "https" else {
                return nil
            }
            scheme = parsedScheme + "://"
            clean = String(clean[range.upperBound...])
        }
        
        // 2. Determine scheme if not present: HTTP only for loopback / RFC1918 / Tailscale / .local.
        if scheme.isEmpty {
            scheme = allowsCleartextHTTP(clean) ? "http://" : "https://"
        }
        
        guard let url = URL(string: scheme + clean),
              url.user == nil,
              url.password == nil,
              let host = url.host,
              !host.isEmpty else {
            return nil
        }
        return url
    }
    
    public var serverURL: URL? {
        if isDemoMode { return DemoGateway.baseURL }
        let isDirectWifi = NetworkStatus.shared.isDirectWifi
        
        if !isDirectWifi {
            // Cellular / non-direct-Wi-Fi mode:
            // - Plain cellular (no VPN): strictly avoid unverified LAN-only addresses (RFC1918 / .local).
            // - Cellular + active VPN (e.g. Tailscale Subnet Router / WireGuard) or explicitly verified LAN
            //   (e.g. travel router running Tailscale): allow LAN-only addresses ONLY after `/healthz` +
            //   `gateway_id` verified reachability under the current path (cleared on any network change).
            // - Tailscale virtual IPs (100.64/10, *.ts.net) and public hosts are always allowed in any slot.
            func canUseOnCellular(_ raw: String, url: URL) -> Bool {
                if !NetworkTransport.isLanOnlyHost(url.host ?? "") {
                    return true
                }
                return NetworkStatus.shared.isVerifiedLanEndpoint(raw)
            }

            // Priority 1: Dynamic activeServerURL (if non-LAN or VPN-verified LAN)
            if let active = activeServerURL, let url = Self.normalize(raw: active), canUseOnCellular(active, url: url) {
                return url
            }
            
            // Priority 2: Custom (if non-LAN or VPN-verified LAN)
            if let custom = customServerURL, let url = Self.normalize(raw: custom), canUseOnCellular(custom, url: url) {
                return url
            }

            // Priority 3: LAN slot if it holds a non-LAN address (e.g. Tailscale 100.x) or VPN-verified LAN
            if let lan = lanServerURL, let url = Self.normalize(raw: lan), canUseOnCellular(lan, url: url) {
                return url
            }
            
            // Priority 4: Primary Cloudflare / E2EE Relay HTTPS Domain (default fallback on cellular)
            if let cloud = primaryCloudURL, let url = Self.normalize(raw: cloud), canUseOnCellular(cloud, url: url) {
                return url
            }
            
            // Priority 5: rawServerURL only if permitted
            if let raw = Self.normalize(raw: rawServerURL), canUseOnCellular(rawServerURL, url: raw) {
                return raw
            }
            
            return nil
        } else {
            // Wi-Fi mode:
            // Priority 1: Dynamic activeServerURL (if elected and reachable)
            if let active = activeServerURL, let url = Self.normalize(raw: active) {
                return url
            }
            
            // Priority 2: LAN (local direct connection for lowest latency)
            if let lan = lanServerURL, let url = Self.normalize(raw: lan) {
                return url
            }
            
            // Priority 3: Custom
            if let custom = customServerURL, let url = Self.normalize(raw: custom) {
                return url
            }
            
            // Priority 4: Primary Cloudflare HTTPS Domain
            if let cloud = primaryCloudURL, let url = Self.normalize(raw: cloud) {
                return url
            }
            
            return Self.normalize(raw: rawServerURL)
        }
    }
    
    public var gatewayURL: URL? {
        serverURL
    }
    
    public var deviceToken: String? {
        KeychainHelper.shared.read(key: .deviceToken)
    }
    
    public var deviceID: String? {
        KeychainHelper.shared.read(key: .deviceID)
    }
    
    public private(set) var isPaired: Bool
    
    /// Demo mode: the app talks to the built-in `DemoGateway` instead of a real gateway
    /// (used for App Review and for trying the app without a desktop).
    public private(set) var isDemoMode: Bool = false
    
    public func enterDemoMode() {
        DemoGateway.shared.reset()
        DemoGateway.isEnabled = true
        URLProtocol.registerClass(DemoURLProtocol.self)
        DemoGateway.seedDrafts()
        UserDefaults.standard.set(true, forKey: demoModeKey)
        self.tabletDesktopWorkbenchEnabled = false
        self.isDemoMode = true
        self.isPaired = true
        hydrateQuickNewChatWorkspaceForActiveScope()
        syncWidgetConfiguration()
        WatchPairingBridge.shared.syncCompanionContext()
    }
    
    public func refreshPairedState() {
        let token = KeychainHelper.shared.read(key: .deviceToken)
        let nextPaired = isDemoMode || (token != nil && !token!.isEmpty)
        if self.isPaired != nextPaired {
            self.isPaired = nextPaired
        }
        syncWidgetConfiguration()
    }
    
    public func updateEndpoints(
        lan: String? = nil,
        relay: String? = nil,
        custom: String? = nil,
        active: String? = nil,
        primaryCloud: String? = nil
    ) {
        let token = KeychainHelper.shared.read(key: .deviceToken)
        let nextPaired = isDemoMode || (token != nil && !token!.isEmpty)
        if self.isPaired != nextPaired {
            self.isPaired = nextPaired
        }
        if let lan = lan, !lan.isEmpty {
            self.lanServerURL = lan
            self.lanServerURLPinned = false
        }
        if let relay = relay, !relay.isEmpty {
            self.relayServerURL = relay
            if self.primaryCloudURL == nil || self.primaryCloudURL!.isEmpty {
                self.primaryCloudURL = relay
            }
        }
        if let cloud = primaryCloud, !cloud.isEmpty, !NetworkTransport.isLocalOrPrivateHost(cloud) {
            self.primaryCloudURL = cloud
        }
        if let custom = custom, !custom.isEmpty {
            let cleanCustom = custom.trimmingCharacters(in: CharacterSet(charactersIn: "/")).lowercased()
            let cleanLan = self.lanServerURL?.trimmingCharacters(in: CharacterSet(charactersIn: "/")).lowercased()
            let cleanCloud = self.primaryCloudURL?.trimmingCharacters(in: CharacterSet(charactersIn: "/")).lowercased()
            if cleanCustom != cleanLan && cleanCustom != cleanCloud {
                self.customServerURL = custom
            }
        }
        if let active = active, !active.isEmpty {
            self.activeServerURL = active
            self.rawServerURL = active
            if !NetworkTransport.isLocalOrPrivateHost(active) {
                self.primaryCloudURL = active
            }
        }
        syncWidgetConfiguration()
    }

    /// Silently hot-updates `primaryCloudURL` (and `relayServerURL` for `r-*` hosts) when a paired gateway
    /// advertises a migrated cloud/relay endpoint, and switches `activeServerURL` when the device is currently
    /// pinned to the previous cloud/official tunnel route (never clobbering active LAN, Tailscale, or custom routes).
    /// Never allows a non-E2EE (`trustedByE2EE == false`) update to downgrade an E2EE-paired device or existing
    /// E2EE route to a non-E2EE cloud URL.
    @MainActor
    public func applyAdvertisedCloudURL(
        _ rawCloudURL: String,
        syncWidget: Bool = true,
        trustedByE2EE: Bool = false
    ) {
        let clean = rawCloudURL
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        guard !clean.isEmpty,
              NetworkTransport.isValidAdvertisedCloudURL(clean, trustedByE2EE: trustedByE2EE),
              let parsed = URL(string: clean),
              let newHost = parsed.host?.trimmingCharacters(in: CharacterSet(charactersIn: "[]")).lowercased(),
              !newHost.isEmpty,
              !NetworkTransport.isLocalOrPrivateHost(newHost) else {
            return
        }

        // Prevent non-E2EE downgrade of an E2EE-paired device or active E2EE route to a non-E2EE cloud host.
        let existingRelayHost = relayServerURL.map { NetworkTransport.extractHost(from: $0) } ?? ""
        let existingCloudHost = primaryCloudURL.map { NetworkTransport.extractHost(from: $0) } ?? ""
        let existingActiveHost = activeServerURL.map { NetworkTransport.extractHost(from: $0) } ?? ""
        let hasExistingE2EERoute = E2EECrypto.shared.isReady
            || (!existingRelayHost.isEmpty && E2EECrypto.shared.isRelayHost(existingRelayHost))
            || (!existingCloudHost.isEmpty && E2EECrypto.shared.isRelayHost(existingCloudHost))
            || (!existingActiveHost.isEmpty && E2EECrypto.shared.isRelayHost(existingActiveHost))
        let newIsE2EEHost = newHost.hasPrefix("r-") || E2EECrypto.shared.isRelayHost(newHost)
        if !trustedByE2EE && hasExistingE2EERoute && !newIsE2EEHost {
            return
        }

        var changed = false
        if newHost.hasPrefix("r-") {
            E2EECrypto.shared.markHostRequiresE2EE(newHost)
            let curRelay = relayServerURL?
                .trimmingCharacters(in: .whitespacesAndNewlines)
                .trimmingCharacters(in: CharacterSet(charactersIn: "/"))
            if curRelay?.caseInsensitiveCompare(clean) != .orderedSame {
                relayServerURL = clean
                changed = true
            }
        }

        let previousCloud = primaryCloudURL?
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        if previousCloud?.caseInsensitiveCompare(clean) != .orderedSame {
            primaryCloudURL = clean
            changed = true
        }

        if let active = activeServerURL?
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .trimmingCharacters(in: CharacterSet(charactersIn: "/")),
           !active.isEmpty,
           active.caseInsensitiveCompare(clean) != .orderedSame {
            let activeHost = NetworkTransport.extractHost(from: active)
            let custom = customServerURL?
                .trimmingCharacters(in: .whitespacesAndNewlines)
                .trimmingCharacters(in: CharacterSet(charactersIn: "/"))
            let isCustom = (custom != nil && !custom!.isEmpty && active.caseInsensitiveCompare(custom!) == .orderedSame)
            let isUsingPreviousCloud = (previousCloud != nil && !previousCloud!.isEmpty && active.caseInsensitiveCompare(previousCloud!) == .orderedSame)
            let isUsingOldCloudRoute =
                !NetworkTransport.isLocalOrPrivateHost(activeHost) &&
                !isCustom &&
                (E2EECrypto.shared.isRelayHost(activeHost) || RelayPoolResolver.shared.isOfficialOrPoolHost(activeHost))
            if isUsingPreviousCloud || isUsingOldCloudRoute {
                let newRequiresE2EE = E2EECrypto.shared.isRelayHost(newHost)
                if !newRequiresE2EE || E2EECrypto.shared.isReady {
                    activeServerURL = clean
                    changed = true
                }
            }
        }

        if syncWidget && changed {
            syncWidgetConfiguration(reloadWidget: false)
        }
    }

    /// Silently hot-updates `lanServerURL` when the authenticated active gateway advertises a refreshed
    /// LAN HTTP endpoint (e.g. after DHCP renewal, Ethernet/Wi-Fi switch, or healing a stale IP).
    /// Never overwrites a user-pinned LAN address (e.g. Tailscale Subnet Router `10.x.x.x`) or a
    /// Tailscale address (`100.x` / `*.ts.net`) stored in the LAN slot, and never forces
    /// `activeServerURL` blindly without `/healthz` + `gateway_id` verification.
    @MainActor
    @discardableResult
    public func applyAdvertisedLanURL(_ rawLanURL: String, syncWidget: Bool = true) -> Bool {
        let clean = rawLanURL
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        guard NetworkTransport.isValidAdvertisedLanURL(clean),
              !GatewayRuntimeState.shared.isOriginOwnedByInactiveProfile(URL(string: clean)) else {
            return false
        }
        let currentLan = lanServerURL
        let isCurrentTailscale = currentLan.map { NetworkTransport.isTailscaleHost($0) } ?? false
        guard ConnectionRoutePolicy.shouldAllowLanAutoOverwrite(
            currentLanURL: currentLan,
            advertisedLanURL: clean,
            isUserPinned: lanServerURLPinned,
            isCurrentTailscale: isCurrentTailscale
        ) else {
            return false
        }
        lanServerURL = clean
        lanServerURLPinned = false
        if syncWidget {
            syncWidgetConfiguration(reloadWidget: false)
        }
        return true
    }
    
    /// Hydrates AppSettings endpoints and per-gateway metadata from an activated `GatewayProfile`
    /// without firing intermediate `.networkRoutingPreferenceChanged` notifications.
    @MainActor
    public func applyProfile(_ profile: GatewayProfile) {
        isApplyingGatewayProfile = true
        defer { isApplyingGatewayProfile = false }

        DemoGateway.isEnabled = false
        UserDefaults.standard.removeObject(forKey: demoModeKey)
        if self.isDemoMode != false { self.isDemoMode = false }
        if self.rawServerURL != profile.rawServerURL { self.rawServerURL = profile.rawServerURL }
        if self.primaryCloudURL != profile.primaryCloudURL { self.primaryCloudURL = profile.primaryCloudURL }
        if self.lanServerURL != profile.lanServerURL { self.lanServerURL = profile.lanServerURL }
        let nextLanPinned = (profile.lanServerURL?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty == false)
            && profile.lanServerURLPinned
        if self.lanServerURLPinned != nextLanPinned { self.lanServerURLPinned = nextLanPinned }
        if self.relayServerURL != profile.relayServerURL { self.relayServerURL = profile.relayServerURL }
        if self.customServerURL != profile.customServerURL { self.customServerURL = profile.customServerURL }
        let nextActiveURL = profile.activeServerURL ?? (profile.rawServerURL.isEmpty ? nil : profile.rawServerURL)
        if self.activeServerURL != nextActiveURL { self.activeServerURL = nextActiveURL }
        let normalizedProfilePlatform = Self.normalizedGatewayPlatform(profile.platform)
        if self.gatewayPlatform != normalizedProfilePlatform { self.gatewayPlatform = normalizedProfilePlatform }
        if self.workspaceNotes != profile.workspaceNotes { self.workspaceNotes = profile.workspaceNotes }
        if self.cachedPermissionPreset != profile.cachedPermissionPreset { self.cachedPermissionPreset = profile.cachedPermissionPreset }
        if self.lastRemoteUIPrefsUpdatedAtMs != 0 { self.lastRemoteUIPrefsUpdatedAtMs = 0 }

        let token = KeychainHelper.shared.read(key: .deviceToken, profileId: profile.id)
        let nextPaired = (token != nil && !token!.isEmpty)
        if self.isPaired != nextPaired { self.isPaired = nextPaired }
        hydrateQuickNewChatWorkspaceForActiveScope()
        WatchPairingBridge.shared.syncCompanionContext()
    }

    /// Releases transient in-memory rendering, image, syntax, KaTeX, and retained chat session caches
    /// when unpairing, clearing caches, or switching gateways so RSS drops promptly.
    public static func purgeTransientRenderingCaches(includeSessions: Bool = true) {
        MarkdownBlockCache.shared.clearAll()
        MarkdownContentView.InlineMarkdownCache.shared.clearAll()
        MarkdownContentView.RichTextPreparedCache.shared.clearAll()
        CodeSyntaxHighlighter.clearCache()
        MarkdownImageCache.shared.clearAll()
        VideoThumbnailCache.shared.clearAll()
        DraftVideoThumbnailCache.shared.clearAll()
        AgentEmbedCache.shared.removeAll()
        URLCache.shared.removeAllCachedResponses()
        if includeSessions {
            CacheManager.shared.handleMemoryWarning()
            WeChatArchiveCacheManager.shared.handleMemoryWarning()
        }
        let mainCleanup: @MainActor () -> Void = {
            if includeSessions {
                ChatSessionStore.shared.clearAll()
            }
            InlineSelectableRenderCache.shared.clearAll()
            KaTeXRenderEngine.shared.clearMemoryCaches()
        }
        if Thread.isMainThread {
            MainActor.assumeIsolated {
                mainCleanup()
            }
        } else {
            DispatchQueue.main.async {
                MainActor.assumeIsolated {
                    mainCleanup()
                }
            }
        }
    }

    public func unpair() {
        clearActiveEndpointDefaults()
        if Thread.isMainThread {
            MainActor.assumeIsolated {
                GatewayProfileStore.shared.clearAllProfiles()
            }
        } else {
            KeychainHelper.shared.clearAll()
            KeychainHelper.shared.clearLegacy()
        }
        Self.purgeTransientRenderingCaches(includeSessions: true)
        clearWidgetStoreSerialized(reloadWidget: true)
        Task { @MainActor in
            WatchPairingBridge.shared.syncCompanionContext()
        }
    }

    /// Unpairs ONLY the currently active gateway profile; if another profile remains, smoothly switches to it
    /// and returns `true`. Returns `false` if no paired gateways remain (caller should return to onboarding).
    @MainActor
    @discardableResult
    public func unpairActiveProfile() -> Bool {
        if isDemoMode {
            clearActiveEndpointDefaults()
            Self.purgeTransientRenderingCaches(includeSessions: true)
            clearWidgetStoreSerialized(reloadWidget: true)
            return false
        }
        let store = GatewayProfileStore.shared
        guard let activeId = store.activeProfileId else {
            unpair()
            return false
        }
        let (_, nextActive) = store.removeProfile(id: activeId)
        if let next = nextActive {
            _ = GatewaySwitcher.shared.switchTo(profileId: next.id, showToast: true, force: true, snapshotCurrent: false)
            return true
        }
        clearActiveEndpointDefaults()
        Self.purgeTransientRenderingCaches(includeSessions: true)
        clearWidgetStoreSerialized(reloadWidget: true)
        WatchPairingBridge.shared.syncCompanionContext()
        return false
    }

    private func clearActiveEndpointDefaults() {
        isApplyingGatewayProfile = true
        defer { isApplyingGatewayProfile = false }
        DemoGateway.isEnabled = false
        UserDefaults.standard.removeObject(forKey: demoModeKey)
        self.tabletDesktopWorkbenchEnabled = false
        self.isDemoMode = false
        self.isPaired = false
        hydrateQuickNewChatWorkspaceForActiveScope()
        self.rawServerURL = ""
        self.primaryCloudURL = nil
        self.lanServerURL = nil
        self.lanServerURLPinned = false
        self.relayServerURL = nil
        self.customServerURL = nil
        self.activeServerURL = nil
        self.gatewayPlatform = nil
        self.workspaceNotes = [:]
        self.cachedPermissionPreset = "strict"
        self.lastRemoteUIPrefsUpdatedAtMs = 0
        UserDefaults.standard.removeObject(forKey: serverURLKey)
        UserDefaults.standard.removeObject(forKey: primaryCloudURLKey)
        UserDefaults.standard.removeObject(forKey: lanServerURLKey)
        UserDefaults.standard.removeObject(forKey: lanServerURLPinnedKey)
        UserDefaults.standard.removeObject(forKey: "antigravity.ipv6_server_url")
        UserDefaults.standard.removeObject(forKey: relayServerURLKey)
        UserDefaults.standard.removeObject(forKey: customServerURLKey)
        UserDefaults.standard.removeObject(forKey: activeServerURLKey)
        UserDefaults.standard.removeObject(forKey: gatewayPlatformKey)
        UserDefaults.standard.removeObject(forKey: workspaceNotesKey)
        UserDefaults.standard.removeObject(forKey: cachedPermissionPresetKey)
    }

    /// Mirrors gateway endpoints, auth token, and preferred provider into the shared App Group container
    /// so `QuotaStatusWidget` can refresh in the background while the phone is locked.
    public func syncWidgetConfiguration(reloadWidget: Bool = true) {
        var urls: [String] = []
        var seen = Set<String>()
        let rawCandidates: [String?] = [
            serverURL?.absoluteString,
            activeServerURL,
            primaryCloudURL,
            lanServerURL,
            customServerURL,
            relayServerURL,
            rawServerURL,
        ]
        for raw in rawCandidates {
            guard let trimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines),
                  !trimmed.isEmpty,
                  trimmed.hasPrefix("http://") || trimmed.hasPrefix("https://") else {
                continue
            }
            let normalized = trimmed.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
            let key = normalized.lowercased()
            if seen.insert(key).inserted {
                urls.append(normalized)
            }
        }

        let preferClaude = (selectedQuotaBucket == .claude5h || selectedQuotaBucket == .claudeWeekly)
        let isEmailMasked = UserDefaults.standard.bool(forKey: "cockpit_email_masked")
        let cfOrigin: String? = isDemoMode ? nil : (
            CloudflareAccessAuth.normalizedCustomOrigin(from: customServerURL)
                ?? CloudflareAccessAuth.normalizedCustomOrigin(from: primaryCloudURL)
        )
        let cfId = cfOrigin != nil ? cfAccessClientId : nil
        let cfSecret = cfOrigin != nil ? cfAccessClientSecret : nil
        let hasValidCF = (cfOrigin != nil && cfId != nil && cfSecret != nil)
        let activeGwId = isDemoMode ? nil : (GatewayRuntimeState.shared.activeGatewayId ?? GatewayRuntimeState.shared.activeProfileId)
        let hostSummaries: [WidgetGatewayHostSummary] = isDemoMode ? [] : GatewayRuntimeState.shared.allProfilesSnapshot()
            .sorted { $0.createdAt < $1.createdAt }
            .map { profile in
                let resolvedGw = profile.gatewayId?.trimmingCharacters(in: .whitespacesAndNewlines)
                return WidgetGatewayHostSummary(
                    id: profile.id,
                    gatewayId: (resolvedGw?.isEmpty == false ? resolvedGw! : profile.id),
                    displayName: profile.resolvedDisplayName,
                    platform: profile.platform,
                    isActive: profile.id == GatewayRuntimeState.shared.activeProfileId
                )
            }
        let config = QuotaWidgetEndpointConfig(
            candidateBaseURLs: urls,
            deviceToken: isDemoMode ? nil : deviceToken,
            deviceID: isDemoMode ? nil : E2EECrypto.shared.currentDeviceID,
            e2eeKeyB64: isDemoMode ? nil : E2EECrypto.shared.currentDeviceKeyB64,
            e2eeRequiredHosts: isDemoMode ? [] : E2EECrypto.shared.snapshotRequiredHosts(),
            cfAccessOrigin: hasValidCF ? cfOrigin : nil,
            cfAccessClientId: hasValidCF ? cfId : nil,
            cfAccessClientSecret: hasValidCF ? cfSecret : nil,
            preferClaude: preferClaude,
            selectedBucketRaw: selectedQuotaBucket.rawValue,
            paceCursorEnabled: shouldShowWeeklyPaceCursor,
            isEmailMasked: isEmailMasked,
            isDemoMode: isDemoMode,
            isPaired: isPaired,
            activeGatewayId: activeGwId
        )
        let demoMode = isDemoMode
        let syncGeneration = Self.widgetSyncGenerationLock.withLock { gen -> UInt64 in
            gen &+= 1
            return gen
        }
        Self.widgetSyncQueue.async {
            guard Self.widgetSyncGenerationLock.withLock({ $0 }) == syncGeneration else { return }
            QuotaWidgetStore.shared.saveConfig(config)
            QuotaWidgetStore.shared.saveGatewayHosts(hostSummaries)
            if demoMode {
                let now = Date()
                QuotaWidgetStore.shared.saveSnapshot(QuotaWidgetSnapshot.demoPlaceholder(now: now))
                QuotaWidgetStore.shared.saveConversationsSnapshot(AgentConversationsWidgetSnapshot.demoPlaceholder(now: now))
            }
            if reloadWidget {
                QuotaWidgetStore.shared.reloadWidgetTimelines()
            }
        }
    }

    private func clearWidgetStoreSerialized(reloadWidget: Bool = true) {
        _ = Self.widgetSyncGenerationLock.withLock { gen -> UInt64 in
            gen &+= 1
            return gen
        }
        Self.widgetSyncQueue.async {
            QuotaWidgetStore.shared.clearAll()
            if reloadWidget {
                QuotaWidgetStore.shared.reloadWidgetTimelines()
            }
        }
    }

    private static let widgetSyncGenerationLock = OSAllocatedUnfairLock<UInt64>(initialState: 0)
    private static let widgetSyncQueue = DispatchQueue(label: "com.multigravity.widget_config_sync", qos: .utility)
    
    public init() {
        // Clean up legacy keys
        UserDefaults.standard.removeObject(forKey: "antigravity.prefer_cellular_network")
        UserDefaults.standard.removeObject(forKey: "antigravity.prefer_cellular_v2_migrated")
        UserDefaults.standard.removeObject(forKey: "antigravity.cf_token")
        UserDefaults.standard.removeObject(forKey: "antigravity.cf_access_client_id")
        UserDefaults.standard.removeObject(forKey: "antigravity.cf_access_client_secret")
        UserDefaults.standard.removeObject(forKey: "antigravity.ipv6_server_url")
        
        let demo = UserDefaults.standard.bool(forKey: demoModeKey)
        self.isDemoMode = demo
        DemoGateway.isEnabled = demo
        if demo { URLProtocol.registerClass(DemoURLProtocol.self) }
        // Defensive cold-launch bootstrap: if AppSettings is touched before GatewayProfileStore,
        // align KeychainHelper's active profile scope first so non-legacy profiles still resolve isPaired.
        if KeychainHelper.shared.activeProfileId == nil,
           let savedActiveProfileId = UserDefaults.standard.string(forKey: "antigravity.active_gateway_profile_id_v1"),
           !savedActiveProfileId.isEmpty {
            KeychainHelper.shared.setActiveProfileId(savedActiveProfileId)
        }
        let token = KeychainHelper.shared.read(key: .deviceToken)
        let initialIsPaired = demo || (token != nil && !token!.isEmpty)
        self.isPaired = initialIsPaired
        
        let savedURL = UserDefaults.standard.string(forKey: serverURLKey) ?? "http://127.0.0.1:58900"
        let savedCloud = UserDefaults.standard.string(forKey: primaryCloudURLKey)
        let savedLan = UserDefaults.standard.string(forKey: lanServerURLKey)
        let savedLanPinned = (savedLan?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty == false)
            && UserDefaults.standard.bool(forKey: lanServerURLPinnedKey)
        let savedRelay = UserDefaults.standard.string(forKey: relayServerURLKey)
        let savedCustom = UserDefaults.standard.string(forKey: customServerURLKey)
        let savedActive = UserDefaults.standard.string(forKey: activeServerURLKey)
        let savedLive = UserDefaults.standard.object(forKey: enableLiveActivityKey) as? Bool ?? true
        
        self.rawServerURL = savedURL
        var effectiveCloud = savedCloud
        if let s = effectiveCloud, NetworkTransport.isLocalOrPrivateHost(s) {
            effectiveCloud = nil
            UserDefaults.standard.removeObject(forKey: primaryCloudURLKey)
        }
        if (effectiveCloud == nil || effectiveCloud!.isEmpty) {
            if let savedActive = savedActive, !savedActive.isEmpty,
               !NetworkTransport.isLocalOrPrivateHost(savedActive) {
                effectiveCloud = savedActive
            } else if !savedURL.isEmpty, !NetworkTransport.isLocalOrPrivateHost(savedURL) {
                effectiveCloud = savedURL
            } else if let savedCustom = savedCustom, !savedCustom.isEmpty,
                      !NetworkTransport.isLocalOrPrivateHost(savedCustom) {
                effectiveCloud = savedCustom
            } else if let savedRelay = savedRelay, !savedRelay.isEmpty,
                      !NetworkTransport.isLocalOrPrivateHost(savedRelay) {
                effectiveCloud = savedRelay
            }
        }
        self.primaryCloudURL = effectiveCloud
        self.lanServerURL = savedLan
        self.lanServerURLPinned = savedLanPinned
        self.relayServerURL = savedRelay
        if let savedCustom = savedCustom {
            let cleanCustom = savedCustom.trimmingCharacters(in: CharacterSet(charactersIn: "/")).lowercased()
            let cleanLan = savedLan?.trimmingCharacters(in: CharacterSet(charactersIn: "/")).lowercased()
            let cleanCloud = savedCloud?.trimmingCharacters(in: CharacterSet(charactersIn: "/")).lowercased()
            
            if cleanCustom == cleanLan ||
               cleanCustom == cleanCloud ||
               cleanCustom.hasSuffix(".mgy.jiuge.space") {
                self.customServerURL = nil
                UserDefaults.standard.removeObject(forKey: customServerURLKey)
            } else {
                self.customServerURL = savedCustom
            }
        } else {
            self.customServerURL = nil
        }
        self.activeServerURL = savedActive
        self.enableLiveActivities = savedLive
        let savedSummaryVisibility: LiveActivitySummaryVisibility
        if let raw = UserDefaults.standard.string(forKey: QuotaWidgetConstants.liveActivitySummaryVisibilityKey),
           let parsed = LiveActivitySummaryVisibility.fromStored(raw) {
            savedSummaryVisibility = parsed
        } else {
            savedSummaryVisibility = QuotaWidgetStore.shared.loadLiveActivitySummaryVisibility()
        }
        self.liveActivitySummaryVisibility = savedSummaryVisibility
        UserDefaults.standard.set(savedSummaryVisibility.rawValue, forKey: QuotaWidgetConstants.liveActivitySummaryVisibilityKey)
        QuotaWidgetStore.shared.saveLiveActivitySummaryVisibility(savedSummaryVisibility)
        let savedShowStopButton = (UserDefaults.standard.object(forKey: QuotaWidgetConstants.liveActivityShowStopButtonKey) as? Bool)
            ?? QuotaWidgetStore.shared.loadLiveActivityShowStopButton()
        self.liveActivityShowStopButton = savedShowStopButton
        UserDefaults.standard.set(savedShowStopButton, forKey: QuotaWidgetConstants.liveActivityShowStopButtonKey)
        QuotaWidgetStore.shared.saveLiveActivityShowStopButton(savedShowStopButton)
        let savedShowApprovalButtons = (UserDefaults.standard.object(forKey: QuotaWidgetConstants.liveActivityShowApprovalButtonsKey) as? Bool)
            ?? QuotaWidgetStore.shared.loadLiveActivityShowApprovalButtons()
        self.liveActivityShowApprovalButtons = savedShowApprovalButtons
        UserDefaults.standard.set(savedShowApprovalButtons, forKey: QuotaWidgetConstants.liveActivityShowApprovalButtonsKey)
        QuotaWidgetStore.shared.saveLiveActivityShowApprovalButtons(savedShowApprovalButtons)
        let savedPush = UserDefaults.standard.object(forKey: enablePushNotificationsKey) as? Bool ?? true
        self.enablePushNotifications = savedPush
        let savedCompleteSound = UserDefaults.standard.string(forKey: notificationCompleteSoundKey).flatMap { $0.isEmpty ? nil : $0 } ?? "glass"
        self.notificationCompleteSound = NotificationSoundOption.completeOptions.contains(where: { $0.id == savedCompleteSound }) ? savedCompleteSound : "glass"
        let savedActionSound = UserDefaults.standard.string(forKey: notificationActionSoundKey).flatMap { $0.isEmpty ? nil : $0 } ?? "alarm"
        self.notificationActionSound = NotificationSoundOption.actionOptions.contains(where: { $0.id == savedActionSound }) ? savedActionSound : "alarm"
        let savedErrorSound = UserDefaults.standard.string(forKey: notificationErrorSoundKey).flatMap { $0.isEmpty ? nil : $0 } ?? "suspense"
        self.notificationErrorSound = NotificationSoundOption.errorOptions.contains(where: { $0.id == savedErrorSound }) ? savedErrorSound : "suspense"
        
        let legacyGemini = UserDefaults.standard.string(forKey: defaultGeminiModelKey).flatMap { $0.isEmpty ? nil : $0 } ?? ModelDefaultsLogic.fallbackGemini
        let legacyClaude = UserDefaults.standard.string(forKey: defaultClaudeModelKey).flatMap { $0.isEmpty ? nil : $0 } ?? ModelDefaultsLogic.fallbackClaude
        let legacyOrch = UserDefaults.standard.string(forKey: defaultOrchestratorModelKey).flatMap { $0.isEmpty ? nil : $0 } ?? ModelDefaultsLogic.fallbackOrchestrator
        let legacyProvider = UserDefaults.standard.string(forKey: defaultNewSessionProviderKey).flatMap { $0.isEmpty ? nil : $0 } ?? "gemini"
        let migratedFav1: String = {
            switch legacyProvider {
            case "claude": return legacyClaude
            case "orchestrator": return legacyOrch
            default: return legacyGemini
            }
        }()
        let migratedFav2 = migratedFav1.caseInsensitiveCompare(legacyClaude) == .orderedSame ? legacyGemini : legacyClaude
        let resolvedFav1 = UserDefaults.standard.string(forKey: favoriteModel1Key).flatMap { $0.isEmpty ? nil : $0 } ?? migratedFav1
        let resolvedFav2 = UserDefaults.standard.string(forKey: favoriteModel2Key).flatMap { $0.isEmpty ? nil : $0 } ?? migratedFav2
        self.favoriteModel1 = resolvedFav1
        self.favoriteModel2 = resolvedFav2
        let savedModel = UserDefaults.standard.string(forKey: activeModelKey).flatMap { $0.isEmpty ? nil : $0 } ?? resolvedFav1
        self.activeModel = savedModel
        
        let savedVoiceMode = UserDefaults.standard.bool(forKey: enableVoiceModeKey)
        self.enableVoiceMode = savedVoiceMode
        let legacyHoldToTalk: Bool
        if UserDefaults.standard.object(forKey: enableWeChatHoldToTalkKey) == nil {
            legacyHoldToTalk = true
        } else {
            legacyHoldToTalk = UserDefaults.standard.bool(forKey: enableWeChatHoldToTalkKey)
        }
        let savedDictationModeRaw = UserDefaults.standard.string(forKey: voiceDictationModeKey)
        let resolvedDictationMode = VoiceDictationGesturePolicy.resolveMigratedMode(
            savedRawValue: savedDictationModeRaw,
            legacyEnableVoiceMode: savedVoiceMode,
            legacyEnableWeChatHoldToTalk: legacyHoldToTalk
        )
        self.voiceDictationMode = resolvedDictationMode
        if savedDictationModeRaw == nil && resolvedDictationMode != .off {
            UserDefaults.standard.set(resolvedDictationMode.rawValue, forKey: voiceDictationModeKey)
        }
        self.enableWeChatHoldToTalk = (resolvedDictationMode == .holdBar) || (resolvedDictationMode == .off && legacyHoldToTalk)
        self.suggestedReplyTapToSend = UserDefaults.standard.bool(forKey: suggestedReplyTapToSendKey)
        self.dictationHoldToTalkAutoSend = UserDefaults.standard.bool(forKey: dictationHoldToTalkAutoSendKey)
        self.wechatVoiceBarActive = UserDefaults.standard.bool(forKey: wechatVoiceBarActiveKey)
        self.hasShownVoiceTroubleshootBubble = UserDefaults.standard.bool(forKey: voiceTroubleshootBubbleShownKey)
        if UserDefaults.standard.object(forKey: weeklyPaceCursorKey) == nil {
            self.weeklyPaceCursorEnabled = true
        } else {
            self.weeklyPaceCursorEnabled = UserDefaults.standard.bool(forKey: weeklyPaceCursorKey)
        }
        if UserDefaults.standard.object(forKey: modelPickerQuotaEnabledKey) == nil {
            self.modelPickerQuotaEnabled = true
        } else {
            self.modelPickerQuotaEnabled = UserDefaults.standard.bool(forKey: modelPickerQuotaEnabledKey)
        }
        self.modelPickerQuotaWeekly = UserDefaults.standard.bool(forKey: modelPickerQuotaWeeklyKey)
        self.newChatLaunchpadEnabled = UserDefaults.standard.bool(forKey: newChatLaunchpadEnabledKey)
        let savedQuotaBucket = UserDefaults.standard.string(forKey: selectedQuotaBucketKey) ?? QuotaBucketKind.gemini5h.rawValue
        self.selectedQuotaBucket = QuotaBucketKind(rawValue: savedQuotaBucket) ?? .gemini5h
        let rawThemeMode = UserDefaults.standard.string(forKey: themeModeKey) ?? "system"
        let resolvedThemeMode: String
        if rawThemeMode == "nord" {
            resolvedThemeMode = "dark"
            UserDefaults.standard.set("dark", forKey: themeModeKey)
        } else {
            resolvedThemeMode = rawThemeMode
        }
        self.themeMode = resolvedThemeMode
        self.homeIconTheme = HomeIconTheme(rawValue: UserDefaults.standard.string(forKey: homeIconThemeKey) ?? "") ?? .indigo
        self.userBubbleStyle = UserBubbleStyle.normalized(UserDefaults.standard.string(forKey: userBubbleStyleKey))
        QuotaWidgetStore.shared.saveAppThemeMode(rawValue: resolvedThemeMode)
        self.appLanguage = Self.normalizeAppLanguage(UserDefaults.standard.string(forKey: appLanguageKey))
        let savedDemoMode = UserDefaults.standard.bool(forKey: demoModeKey)
        self.tabletDesktopWorkbenchEnabled = !savedDemoMode && UserDefaults.standard.bool(forKey: tabletDesktopWorkbenchEnabledKey)
        self.shareCardSkinID = UserDefaults.standard.string(forKey: shareCardSkinKey) ?? "auto"
        self.displayCurrency = DisplayCurrencyFormatter.normalize(UserDefaults.standard.string(forKey: displayCurrencyKey))
        self.tokenHistoryChartType = UserDefaults.standard.string(forKey: tokenHistoryChartKey) ?? ""
        let savedScale = UserDefaults.standard.string(forKey: fontSizeScaleKey)
        self.fontSizeScale = FontSizeScale.fromPersisted(savedScale)
        let savedSortOrder = UserDefaults.standard.string(forKey: conversationSortOrderKey) ?? ConversationSortOrder.recent.rawValue
        self.conversationSortOrder = ConversationSortOrder(rawValue: savedSortOrder) ?? .recent
        let defaults = UserDefaults.standard
        let hadDisplayOptionsMigratedV1 = defaults.bool(forKey: displayOptionsMigratedKey)
        if !hadDisplayOptionsMigratedV1 {
            let legacyCompact = defaults.bool(forKey: knowledgeModeKey)
            let legacyCollapseTools = defaults.object(forKey: compactCollapseToolsKey) == nil
                ? true
                : defaults.bool(forKey: compactCollapseToolsKey)
            let legacyCollapseTasks = defaults.object(forKey: compactCollapseTasksKey) == nil
                ? true
                : defaults.bool(forKey: compactCollapseTasksKey)
            let legacyHideHealthyCtx = defaults.bool(forKey: compactHideHealthyContextKey)

            let migratedShowTools = !(legacyCompact && legacyCollapseTools)
            let migratedShowTasks = !(legacyCompact && legacyCollapseTasks)
            let migratedShowCtx = !(legacyCompact && legacyHideHealthyCtx)
            defaults.set(migratedShowTools, forKey: showToolDetailsKey)
            defaults.set(migratedShowTasks, forKey: showRunningTasksExpandedKey)
            defaults.set(migratedShowCtx, forKey: showAlwaysContextMeterKey)
            defaults.set(true, forKey: displayOptionsMigratedKey)
        }
        self.showToolExecutionDetails = defaults.object(forKey: showToolDetailsKey) == nil
            ? true
            : defaults.bool(forKey: showToolDetailsKey)
        let savedShowRunningTasksExpanded = defaults.object(forKey: showRunningTasksExpandedKey) == nil
            ? true
            : defaults.bool(forKey: showRunningTasksExpandedKey)
        self.showAlwaysContextMeter = defaults.object(forKey: showAlwaysContextMeterKey) == nil
            ? true
            : defaults.bool(forKey: showAlwaysContextMeterKey)
        self.gatewayPlatform = Self.normalizedGatewayPlatform(UserDefaults.standard.string(forKey: gatewayPlatformKey))
        self.workspaceNotes = (UserDefaults.standard.dictionary(forKey: workspaceNotesKey) as? [String: String]) ?? [:]
        self.cachedPermissionPreset = UserDefaults.standard.string(forKey: cachedPermissionPresetKey) ?? "strict"
        self.showInputBarPermissionChip = UserDefaults.standard.bool(forKey: showInputBarPermissionChipKey)
        self.confirmBeforeStop = UserDefaults.standard.bool(forKey: confirmBeforeStopKey)
        let savedVoice = (UserDefaults.standard.string(forKey: voiceNameKey) ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        self.voiceName = savedVoice.isEmpty ? Self.defaultVoiceName : savedVoice
        self.showFloatingQuickNewChatButton = defaults.bool(forKey: showFloatingQuickNewChatButtonKey)
        if defaults.object(forKey: floatingQuickNewChatVerticalRatioKey) != nil {
            let savedRatio = defaults.double(forKey: floatingQuickNewChatVerticalRatioKey)
            self.floatingQuickNewChatVerticalRatio = min(max(savedRatio, 0.12), 0.88)
        } else {
            self.floatingQuickNewChatVerticalRatio = 0.64
        }
        self.floatingQuickNewChatOnLeadingEdge = defaults.bool(forKey: floatingQuickNewChatOnLeadingEdgeKey)
        if let rawQuickMode = defaults.string(forKey: quickNewChatTargetModeKey),
           let parsedQuickMode = QuickNewChatTargetMode(rawValue: rawQuickMode) {
            self.quickNewChatTargetMode = parsedQuickMode
        } else {
            self.quickNewChatTargetMode = .lastUsed
        }
        let initialQuickScope: String = {
            if savedDemoMode { return "__demo__" }
            if let pid = GatewayRuntimeState.shared.activeProfileId, !pid.isEmpty { return "profile:\(pid)" }
            return "default"
        }()
        let initUriMap = (defaults.dictionary(forKey: quickNewChatWorkspaceURIByScopeKey) as? [String: String]) ?? [:]
        let initNameMap = (defaults.dictionary(forKey: quickNewChatWorkspaceNameByScopeKey) as? [String: String]) ?? [:]
        let initLastUriMap = (defaults.dictionary(forKey: lastUsedQuickNewWorkspaceURIByScopeKey) as? [String: String]) ?? [:]
        let initLastNameMap = (defaults.dictionary(forKey: lastUsedQuickNewWorkspaceNameByScopeKey) as? [String: String]) ?? [:]
        self.quickNewChatWorkspaceURI = initUriMap[initialQuickScope] ?? (savedDemoMode ? "" : (defaults.string(forKey: quickNewChatWorkspaceURIKey) ?? ""))
        self.quickNewChatWorkspaceName = initNameMap[initialQuickScope] ?? (savedDemoMode ? "" : (defaults.string(forKey: quickNewChatWorkspaceNameKey) ?? ""))
        self.lastUsedQuickNewWorkspaceURI = initLastUriMap[initialQuickScope] ?? (savedDemoMode ? "" : (defaults.string(forKey: lastUsedQuickNewWorkspaceURIKey) ?? ""))
        self.lastUsedQuickNewWorkspaceName = initLastNameMap[initialQuickScope] ?? (savedDemoMode ? "" : (defaults.string(forKey: lastUsedQuickNewWorkspaceNameKey) ?? ""))
        let savedGroupedBool = defaults.bool(forKey: groupConversationsByWorkspaceKey)
        let savedLastActiveGroupBy: ConversationGroupBy
        if let raw = defaults.string(forKey: lastActiveConversationGroupByKey),
           let parsed = ConversationGroupBy(rawValue: raw),
           parsed != .none {
            savedLastActiveGroupBy = parsed
        } else {
            savedLastActiveGroupBy = .project
        }
        if let rawGroupBy = defaults.string(forKey: conversationGroupByKey),
           let parsedGroupBy = ConversationGroupBy(rawValue: rawGroupBy) {
            self.lastActiveConversationGroupBy = parsedGroupBy != .none ? parsedGroupBy : savedLastActiveGroupBy
            self.conversationGroupBy = parsedGroupBy
            self.groupConversationsByWorkspace = parsedGroupBy != .none
        } else {
            self.lastActiveConversationGroupBy = savedLastActiveGroupBy
            self.conversationGroupBy = savedGroupedBool ? savedLastActiveGroupBy : .none
            self.groupConversationsByWorkspace = savedGroupedBool
        }
        if defaults.object(forKey: sortProjectFoldersByRecentActivityKey) == nil {
            self.sortProjectFoldersByRecentActivity = true
        } else {
            self.sortProjectFoldersByRecentActivity = defaults.bool(forKey: sortProjectFoldersByRecentActivityKey)
        }
        self.showHomeStatusFilterBar = defaults.bool(forKey: showHomeStatusFilterBarKey)
        self.duoNotificationTapBehavior = DuoNotificationTapBehavior.normalized(defaults.string(forKey: duoNotificationTapBehaviorKey))
        self.showConversationBranchBadge = defaults.bool(forKey: showConversationBranchBadgeKey)
        if defaults.object(forKey: cardIconWorkspaceFilterEnabledKey) == nil {
            self.cardIconWorkspaceFilterEnabled = true
        } else {
            self.cardIconWorkspaceFilterEnabled = defaults.bool(forKey: cardIconWorkspaceFilterEnabledKey)
        }
        self.showActiveHostAsHomeTitle = defaults.bool(forKey: showActiveHostAsHomeTitleKey)
        let parsedLeftPlugin: HomeBottomPluginTarget? = defaults.data(forKey: homeBottomLeftPluginTargetKey).flatMap {
            try? JSONDecoder().decode(HomeBottomPluginTarget.self, from: $0)
        }
        let parsedRightPlugin: HomeBottomPluginTarget? = defaults.data(forKey: homeBottomRightPluginTargetKey).flatMap {
            try? JSONDecoder().decode(HomeBottomPluginTarget.self, from: $0)
        }
        let rawBottomSlots = HomeBottomBarSlots(
            left: HomeBottomSideItem(rawValue: defaults.string(forKey: homeBottomLeftKey) ?? "") ?? .homeMenu,
            center: HomeBottomCenterItem(rawValue: defaults.string(forKey: homeBottomCenterKey) ?? "") ?? .searchBar,
            right: HomeBottomSideItem(rawValue: defaults.string(forKey: homeBottomRightKey) ?? "") ?? .none,
            leftPluginTarget: parsedLeftPlugin,
            rightPluginTarget: parsedRightPlugin
        )
        let reconciledBottomSlots = HomeBottomBarPolicy.reconcile(rawBottomSlots)
        self.homeBottomLeft = reconciledBottomSlots.left
        self.homeBottomCenter = reconciledBottomSlots.center
        self.homeBottomRight = reconciledBottomSlots.right
        self.homeBottomLeftPluginTarget = reconciledBottomSlots.leftPluginTarget
        self.homeBottomRightPluginTarget = reconciledBottomSlots.rightPluginTarget
        var resolvedOverviewHub: Bool
        if defaults.object(forKey: useFloatingOverviewHubKey) != nil {
            resolvedOverviewHub = defaults.bool(forKey: useFloatingOverviewHubKey)
        } else {
            let hasExistingInstallSignals = hadDisplayOptionsMigratedV1
                || initialIsPaired
                || defaults.string(forKey: serverURLKey) != nil
                || defaults.string(forKey: activeServerURLKey) != nil
                || defaults.string(forKey: "antigravity.gateway_profiles_v1") != nil
                || defaults.string(forKey: "antigravity.active_gateway_profile_id_v1") != nil
            resolvedOverviewHub = !hasExistingInstallSignals
        }
        // One-time migration: single-line task-bar collapse is retired.
        // Existing users who had bottom task bar collapsed migrate to Floating Overview Hub;
        // users with expanded bottom task bar stay on bottom task bar (always expanded).
        if !defaults.bool(forKey: taskAssistCollapseMigratedKey) {
            if !resolvedOverviewHub && !savedShowRunningTasksExpanded {
                resolvedOverviewHub = true
            }
            defaults.set(true, forKey: showRunningTasksExpandedKey)
            defaults.set(true, forKey: taskAssistCollapseMigratedKey)
        }
        defaults.set(resolvedOverviewHub, forKey: useFloatingOverviewHubKey)
        let resolvedTaskAssistMode: TaskAssistMode
        if let rawMode = defaults.string(forKey: taskAssistModeKey),
           let parsedMode = TaskAssistMode(rawValue: rawMode) {
            resolvedTaskAssistMode = parsedMode
        } else {
            resolvedTaskAssistMode = resolvedOverviewHub ? .topBar : .bottomBar
            defaults.set(resolvedTaskAssistMode.rawValue, forKey: taskAssistModeKey)
        }
        self.taskAssistMode = resolvedTaskAssistMode
        self.useFloatingOverviewHub = resolvedTaskAssistMode.usesOverviewHub
        defaults.set(resolvedTaskAssistMode.usesOverviewHub, forKey: useFloatingOverviewHubKey)
        self.showRunningTasksExpanded = true
        self.useGlassAttachmentPopover = defaults.bool(forKey: useGlassAttachmentPopoverKey)
        self.useFloatingComposer = defaults.bool(forKey: useFloatingComposerKey)
        self.managedQueueMergeEnabled = defaults.bool(forKey: managedQueueMergeEnabledKey)
        self.messageDeliveryStrategy = (defaults.string(forKey: messageDeliveryStrategyKey) == "immediate") ? "immediate" : "queue"
        let savedRetention = defaults.integer(forKey: cacheRetentionDaysKey)
        self.cacheRetentionDays = (savedRetention >= 1 && savedRetention <= 30) ? savedRetention : 2
        let savedMediaCap = defaults.integer(forKey: mediaCacheMaxMBKey)
        self.mediaCacheMaxMB = (savedMediaCap >= 100 && savedMediaCap <= 4096) ? savedMediaCap : 1024
        syncWidgetConfiguration(reloadWidget: false)
    }
}
