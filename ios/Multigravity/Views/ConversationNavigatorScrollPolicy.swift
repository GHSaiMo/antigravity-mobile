import Foundation

/// Pure scroll layout, anchoring, and multi-pass jump policy for `ConversationNavigatorSheet`.
/// Extracted into a UIKit/SwiftUI-free module so layout thresholds, remount restoration,
/// collapsed-chapter timing, and iOS 17 fallbacks can be verified via standalone `swiftc` tests.
nonisolated enum ConversationNavigatorScrollPolicy {
    /// Maximum turn count rendered with an eager `VStack` for frame-0 deterministic geometry.
    /// Above this limit, multi-chapter outlines fall back to a flattened `LazyVStack`.
    static let eagerVStackTurnLimit: Int = 200

    /// Anchor ID for the trailing bottom sentinel inside the vertical outline `ScrollView`.
    static let bottomSentinelId: String = "nav-bottom-sentinel"

    /// Settle delay (ms) after expanding a collapsed chapter so SwiftUI commits the updated
    /// `contentSize` before executing the animated `scrollTo`.
    static let collapsedExpandSettleDelayMs: Int = 40

    /// Non-animated restore pass delays (ms) when remounting an eager outline after clearing search.
    static let eagerRestorePassDelaysMs: [Int] = [0, 35]

    /// Multi-pass jump delays (ms) for `.flattenedLazyVStack` (>200 turns) when the target chapter
    /// is already expanded. Earlier passes run non-animated to force materialization & metric updates;
    /// the final pass animates smoothly.
    static let lazyJumpPassDelaysMs: [Int] = [0, 90, 200]

    /// Multi-pass jump delays (ms) for `.flattenedLazyVStack` when the target chapter was collapsed.
    static let lazyCollapsedJumpPassDelaysMs: [Int] = [40, 130, 240]

    /// Initial bottom-scroll fallback pass delays (ms) for iOS 17 where `defaultScrollAnchor(_:for:)`
    /// is unavailable.
    static let ios17InitialBottomPassDelaysMs: [Int] = [0, 80, 240]

    nonisolated enum LayoutMode: Equatable, Sendable {
        case eagerVStack
        case flattenedLazyVStack
    }

    nonisolated enum InitialAnchorEdge: Equatable, Sendable {
        case top
        case bottom
    }

    nonisolated enum MountScrollAction: Equatable, Sendable {
        case none
        case scrollToBottom(passDelaysMs: [Int])
        case restoreChapter(anchorId: String, passDelaysMs: [Int])
    }

    /// Compact header anchor ID for a chapter. Distinct from `turn.id` ("turn-..."),
    /// horizontal jump-bar tab IDs ("tab-..."), and `bottomSentinelId` ("nav-bottom-sentinel").
    static func chapterAnchorId(for chapterId: String) -> String {
        "chapter-header-\(chapterId)"
    }

    /// Selects eager `VStack` (frame-0 deterministic geometry) vs. flattened `LazyVStack`
    /// (memory-safe fallback for extreme turn counts).
    static func layoutMode(turnCount: Int, chapterCount: Int) -> LayoutMode {
        if chapterCount <= 1 || turnCount <= eagerVStackTurnLimit {
            return .eagerVStack
        }
        return .flattenedLazyVStack
    }

    /// Returns the ordered delay schedule (in milliseconds) for a chapter pill jump.
    static func chapterJumpPassDelaysMs(
        layoutMode: LayoutMode,
        wasCollapsed: Bool
    ) -> [Int] {
        switch layoutMode {
        case .eagerVStack:
            return wasCollapsed ? [collapsedExpandSettleDelayMs] : [0]
        case .flattenedLazyVStack:
            return wasCollapsed ? lazyCollapsedJumpPassDelaysMs : lazyJumpPassDelaysMs
        }
    }

    /// Determines the `.mgyDefaultScrollAnchor(..., for: .initialOffset)` edge for a freshly mounted
    /// vertical `ScrollView` (initial open or remount after clearing search).
    static func remountInitialAnchor(
        hasPerformedInitialScroll: Bool,
        allCollapsed: Bool,
        activeChapterId: String?,
        lastChapterId: String?,
        chapterCount: Int
    ) -> InitialAnchorEdge {
        guard hasPerformedInitialScroll else {
            return .bottom
        }
        if allCollapsed {
            return .top
        }
        if chapterCount > 1,
           let activeChapterId,
           activeChapterId != lastChapterId {
            return .top
        }
        return .bottom
    }

    /// Determines the non-animated mount action inside vertical `.onAppear`.
    static func mountScrollAction(
        hasPerformedInitialScroll: Bool,
        hasUserNavigated: Bool,
        supportsDefaultScrollAnchor: Bool,
        allCollapsed: Bool,
        activeChapterId: String?,
        lastChapterId: String?,
        chapterCount: Int,
        layoutMode: LayoutMode
    ) -> MountScrollAction {
        if !hasPerformedInitialScroll {
            if supportsDefaultScrollAnchor || hasUserNavigated || allCollapsed || chapterCount == 0 {
                return .none
            }
            return .scrollToBottom(passDelaysMs: ios17InitialBottomPassDelaysMs)
        }

        if allCollapsed || chapterCount == 0 {
            return .none
        }
        if chapterCount > 1,
           let activeChapterId,
           activeChapterId != lastChapterId {
            let passDelays = layoutMode == .eagerVStack
                ? eagerRestorePassDelaysMs
                : lazyJumpPassDelaysMs
            return .restoreChapter(
                anchorId: chapterAnchorId(for: activeChapterId),
                passDelaysMs: passDelays
            )
        }
        if supportsDefaultScrollAnchor {
            return .none
        }
        return .scrollToBottom(passDelaysMs: ios17InitialBottomPassDelaysMs)
    }

    /// Returns `true` only when chapters arrive late after an initially empty mount (`0 -> >0`)
    /// and the user has neither navigated nor collapsed all chapters.
    static func shouldScrollToBottomOnLateChapterLoad(
        previousCount: Int,
        newCount: Int,
        hasUserNavigated: Bool,
        allCollapsed: Bool
    ) -> Bool {
        previousCount == 0 && newCount > 0 && !hasUserNavigated && !allCollapsed
    }

    /// Resolves the active chapter ID with explicit selection priority, falling back to the
    /// current turn's chapter and finally the last chapter.
    static func resolveActiveChapterId(
        selectedChapterId: String?,
        chapterIds: [String],
        currentTurnChapterId: String?
    ) -> String? {
        if let selected = selectedChapterId, chapterIds.contains(selected) {
            return selected
        }
        if let current = currentTurnChapterId, chapterIds.contains(current) {
            return current
        }
        return chapterIds.last
    }
}
