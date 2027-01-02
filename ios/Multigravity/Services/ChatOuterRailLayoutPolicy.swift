import Foundation

/// Horizontal layout metrics for the chat screen.
///
/// On standard iPhones, iPads, and iPhone Duo's unfolded inner screen, the chat uses `.standard`
/// spacing (`88pt` total horizontal chrome around Agent Markdown text).
///
/// On iPhone Duo's folded outer display (iOS 27.1+ vertical system rail, `toolbarVerticalEdge != nil`
/// with a compact horizontal size class), the system already reserves an `~84pt` trailing rail.
/// Keeping the standard `88pt` chat insets on top of that rail double-pads the right edge and squeezes
/// Agent replies down to ~15 CJK characters per line. `.compactOuterRail` trims redundant horizontal
/// padding and trailing spacers without altering the system vertical rail, preserving Home screen
/// vertical-rail shortcuts (#237/#256) and one-handed navigation.
public struct ChatOuterRailLayoutMetrics: Equatable, Sendable {
    public let isCompactOuterRail: Bool
    public let messageRowHorizontalPadding: Double
    public let agentBubbleInnerHorizontalPadding: Double
    public let agentBubbleTrailingSpacerMin: Double
    public let agentBubbleRowSpacing: Double
    public let userBubbleLeadingSpacerMin: Double
    public let userBubbleInnerHorizontalPadding: Double
    public let errorCardTrailingSpacerMin: Double
    public let classicInputHorizontalPadding: Double
    public let floatingInputHorizontalPadding: Double
    public let bannerHorizontalPadding: Double

    public static let minimumAgentMarkdownWidth: Double = 200

    public static let standard = ChatOuterRailLayoutMetrics(
        isCompactOuterRail: false,
        messageRowHorizontalPadding: 16,
        agentBubbleInnerHorizontalPadding: 14,
        agentBubbleTrailingSpacerMin: 20,
        agentBubbleRowSpacing: 8,
        userBubbleLeadingSpacerMin: 40,
        userBubbleInnerHorizontalPadding: 14,
        errorCardTrailingSpacerMin: 20,
        classicInputHorizontalPadding: 16,
        floatingInputHorizontalPadding: 12,
        bannerHorizontalPadding: 16
    )

    public static let compactOuterRail = ChatOuterRailLayoutMetrics(
        isCompactOuterRail: true,
        messageRowHorizontalPadding: 8,
        agentBubbleInnerHorizontalPadding: 10,
        agentBubbleTrailingSpacerMin: 0,
        agentBubbleRowSpacing: 0,
        userBubbleLeadingSpacerMin: 20,
        userBubbleInnerHorizontalPadding: 12,
        errorCardTrailingSpacerMin: 0,
        classicInputHorizontalPadding: 8,
        floatingInputHorizontalPadding: 8,
        bannerHorizontalPadding: 8
    )

    /// Total horizontal chrome subtracted from the chat list width to compute Agent Markdown width.
    public var agentMarkdownWidthDeduction: Double {
        (messageRowHorizontalPadding * 2)
            + agentBubbleTrailingSpacerMin
            + agentBubbleRowSpacing
            + (agentBubbleInnerHorizontalPadding * 2)
    }

    public func agentMarkdownWidth(for resolvedListWidth: Double) -> Double {
        max(resolvedListWidth - agentMarkdownWidthDeduction, Self.minimumAgentMarkdownWidth)
    }
}

public enum ChatOuterRailLayoutPolicy {
    /// Resolves chat horizontal layout metrics for the active window geometry.
    ///
    /// Compact outer-rail spacing activates only when a vertical system toolbar rail is present
    /// AND the horizontal size class is compact AND we are not rendering an offscreen share export.
    public static func resolve(
        hasVerticalToolbarEdge: Bool,
        isRegularHorizontalSizeClass: Bool,
        isShareExport: Bool = false
    ) -> ChatOuterRailLayoutMetrics {
        guard hasVerticalToolbarEdge, !isRegularHorizontalSizeClass, !isShareExport else {
            return .standard
        }
        return .compactOuterRail
    }
}
