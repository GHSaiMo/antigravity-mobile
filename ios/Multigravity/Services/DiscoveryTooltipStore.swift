import Foundation
import Combine
import SwiftUI

/// Manages full-lifecycle one-time discovery tooltips with a 24-hour maturity delay and strict staggering
/// so tooltips never stack on the same screen or disturb users who already discovered a feature.
@MainActor
public final class DiscoveryTooltipStore: ObservableObject {
    public static let shared = DiscoveryTooltipStore()

    private static let firstLaunchKey = "antigravity.app_first_launch_at"
    private static let workspaceFilterSeenKey = "has_seen_workspace_filter_tooltip"
    private static let chatToolsPermissionSeenKey = "has_seen_chat_tools_permission_tooltip"
    private static let modelLongPressSeenKey = "has_seen_model_long_press_tooltip"
    private static let favoriteModelsSeenKey = "has_seen_favorite_models_tooltip"

    /// Wait 24 hours after first launch before surfacing hidden-gesture discovery tooltips.
    public static let maturityInterval: TimeInterval = 24 * 60 * 60

    @Published public private(set) var hasShownHomeTipThisSession: Bool = false
    @Published public private(set) var hasShownChatTipThisSession: Bool = false

    private let defaults: UserDefaults

    public init(defaults: UserDefaults = .standard) {
        self.defaults = defaults
        if defaults.double(forKey: Self.firstLaunchKey) <= 0 {
            defaults.set(Date().timeIntervalSince1970, forKey: Self.firstLaunchKey)
        }
    }

    public var firstLaunchDate: Date {
        let ts = defaults.double(forKey: Self.firstLaunchKey)
        if ts <= 0 {
            let now = Date()
            defaults.set(now.timeIntervalSince1970, forKey: Self.firstLaunchKey)
            return now
        }
        return Date(timeIntervalSince1970: ts)
    }

    public func isEligibleAfterOneDay(now: Date = Date()) -> Bool {
        now.timeIntervalSince(firstLaunchDate) >= Self.maturityInterval
    }

    public var hasSeenWorkspaceFilterTooltip: Bool {
        defaults.bool(forKey: Self.workspaceFilterSeenKey)
    }

    public var hasSeenChatToolsPermissionTooltip: Bool {
        defaults.bool(forKey: Self.chatToolsPermissionSeenKey)
    }

    public var hasSeenModelLongPressTooltip: Bool {
        defaults.bool(forKey: Self.modelLongPressSeenKey)
    }

    public var hasSeenFavoriteModelsTooltip: Bool {
        defaults.bool(forKey: Self.favoriteModelsSeenKey)
    }

    public func markHomeTipShownThisSession() {
        hasShownHomeTipThisSession = true
    }

    public func markChatTipShownThisSession() {
        hasShownChatTipThisSession = true
    }

    public func markWorkspaceFilterUsed() {
        objectWillChange.send()
        defaults.set(true, forKey: Self.workspaceFilterSeenKey)
    }

    public func markChatToolsPermissionUsed() {
        objectWillChange.send()
        defaults.set(true, forKey: Self.chatToolsPermissionSeenKey)
    }

    public func markModelLongPressUsed() {
        objectWillChange.send()
        defaults.set(true, forKey: Self.modelLongPressSeenKey)
    }

    public func markFavoriteModelsSettingUsed() {
        objectWillChange.send()
        defaults.set(true, forKey: Self.favoriteModelsSeenKey)
    }

    /// Eligible on Home after 24h when user has never clicked workspace filter and has multiple workspaces/sessions.
    public func canShowWorkspaceFilterTip(
        distinctWorkspaceCount: Int,
        conversationCount: Int,
        now: Date = Date()
    ) -> Bool {
        guard isEligibleAfterOneDay(now: now),
              !hasSeenWorkspaceFilterTooltip,
              !hasShownHomeTipThisSession else {
            return false
        }
        return distinctWorkspaceCount >= 2 || conversationCount >= 3
    }

    /// Eligible in Chat after 24h when the user has never opened/customized favorite models in Settings.
    /// Strictly staggered after the first-day model long-press tooltip and limited to one 24h chat tip per session.
    public func canShowFavoriteModelsTip(
        hasLiveCatalog: Bool,
        isCustomized: Bool,
        shownModelTipThisVisit: Bool,
        now: Date = Date()
    ) -> Bool {
        guard isEligibleAfterOneDay(now: now),
              hasSeenModelLongPressTooltip,
              !shownModelTipThisVisit,
              !hasShownChatTipThisSession,
              !hasSeenFavoriteModelsTooltip,
              hasLiveCatalog,
              !isCustomized else {
            return false
        }
        return true
    }

    /// Eligible in Chat after 24h, strictly staggered after the existing bottom model tooltips.
    public func canShowChatToolsPermissionTip(
        shownModelTipThisVisit: Bool,
        now: Date = Date()
    ) -> Bool {
        guard isEligibleAfterOneDay(now: now),
              hasSeenModelLongPressTooltip,
              !shownModelTipThisVisit,
              !hasShownChatTipThisSession,
              !hasSeenChatToolsPermissionTooltip else {
            return false
        }
        return true
    }
}

public enum DiscoveryTooltipArrowEdge {
    case top
    case bottom
}

/// Compact non-modal dark translucent coachmark bubble matching ModelSwitchChipButton's existing tooltip style.
public struct DiscoveryTooltipBubbleView: View {
    let icon: String
    let text: String
    let arrowEdge: DiscoveryTooltipArrowEdge
    let arrowHorizontalAlignment: HorizontalAlignment
    let arrowHorizontalInset: CGFloat
    let maxWidth: CGFloat?
    let showTrailingChevron: Bool
    let onDismiss: () -> Void

    public init(
        icon: String,
        text: String,
        arrowEdge: DiscoveryTooltipArrowEdge,
        arrowHorizontalAlignment: HorizontalAlignment = .leading,
        arrowHorizontalInset: CGFloat = 14,
        maxWidth: CGFloat? = nil,
        showTrailingChevron: Bool = false,
        onDismiss: @escaping () -> Void
    ) {
        self.icon = icon
        self.text = text
        self.arrowEdge = arrowEdge
        self.arrowHorizontalAlignment = arrowHorizontalAlignment
        self.arrowHorizontalInset = arrowHorizontalInset
        self.maxWidth = maxWidth
        self.showTrailingChevron = showTrailingChevron
        self.onDismiss = onDismiss
    }

    public var body: some View {
        let fillColor = Color(red: 0.14, green: 0.15, blue: 0.17)
        VStack(alignment: arrowHorizontalAlignment, spacing: 0) {
            if arrowEdge == .top {
                Image(systemName: "arrowtriangle.up.fill")
                    .font(.system(size: 7))
                    .foregroundColor(fillColor)
                    .padding(arrowHorizontalAlignment == .trailing ? .trailing : .leading, arrowHorizontalInset)
                    .offset(y: 1)
            }

            HStack(spacing: 5) {
                Image(systemName: icon)
                    .font(.system(size: 10.5, weight: .semibold))
                Text(text)
                    .font(.system(size: 11.5, weight: .medium))
                    .lineLimit(1)
                    .minimumScaleFactor(0.84)
                if showTrailingChevron {
                    Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                        .font(.system(size: 9.5, weight: .semibold))
                        .foregroundColor(.white.opacity(0.72))
                }
            }
            .foregroundColor(.white)
            .padding(.horizontal, 10)
            .padding(.vertical, 6.5)
            .background(
                RoundedRectangle(cornerRadius: 8, style: .continuous)
                    .fill(fillColor)
                    .overlay(
                        RoundedRectangle(cornerRadius: 8, style: .continuous)
                            .stroke(Color.white.opacity(0.14), lineWidth: 0.6)
                    )
                    .shadow(color: .black.opacity(0.20), radius: 6, x: 0, y: 3)
            )
            .frame(maxWidth: maxWidth, alignment: arrowHorizontalAlignment == .trailing ? .trailing : .leading)

            if arrowEdge == .bottom {
                Image(systemName: "arrowtriangle.down.fill")
                    .font(.system(size: 7))
                    .foregroundColor(fillColor)
                    .padding(arrowHorizontalAlignment == .trailing ? .trailing : .leading, arrowHorizontalInset)
                    .offset(y: -1)
            }
        }
        .fixedSize(horizontal: maxWidth == nil, vertical: true)
        .contentShape(Rectangle())
        .onTapGesture {
            onDismiss()
        }
    }
}
