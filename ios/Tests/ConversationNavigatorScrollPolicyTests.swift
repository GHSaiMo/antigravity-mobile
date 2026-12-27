// Run with:
// swiftc -parse-as-library ios/Multigravity/Views/ConversationNavigatorScrollPolicy.swift ios/Tests/ConversationNavigatorScrollPolicyTests.swift -o /tmp/conversation-navigator-scroll-policy-tests && /tmp/conversation-navigator-scroll-policy-tests && rm -f /tmp/conversation-navigator-scroll-policy-tests

import Foundation

private func assertTrue(_ cond: Bool, _ message: String, line: UInt = #line) {
    if !cond {
        fputs("FAIL (line \(line)): \(message)\n", stderr)
        exit(1)
    }
}

private func assertEqual<T: Equatable>(_ actual: T, _ expected: T, _ message: String, line: UInt = #line) {
    if actual != expected {
        fputs("FAIL (line \(line)): \(message)\n  actual:   \(actual)\n  expected: \(expected)\n", stderr)
        exit(1)
    }
}

@main
enum ConversationNavigatorScrollPolicyTests {
    static func main() {
        testLayoutModeThresholds()
        testChapterJumpPassDelays()
        testRemountInitialAnchor()
        testMountScrollAction()
        testShouldScrollToBottomOnLateChapterLoad()
        testChapterAnchorIdAndResolveActiveChapterId()
        print("ConversationNavigatorScrollPolicyTests passed")
    }

    static func testLayoutModeThresholds() {
        assertEqual(ConversationNavigatorScrollPolicy.eagerVStackTurnLimit, 200, "eagerVStackTurnLimit should be 200")

        // Multi-chapter sessions up to and including 200 turns use eager VStack for deterministic geometry.
        for turnCount in [1, 6, 42, 150, 200] {
            assertEqual(
                ConversationNavigatorScrollPolicy.layoutMode(turnCount: turnCount, chapterCount: 9),
                .eagerVStack,
                "turnCount=\(turnCount) with 9 chapters must use .eagerVStack"
            )
        }

        // Extreme multi-chapter sessions (>200 turns) fall back to flattened LazyVStack.
        for turnCount in [201, 500, 1000] {
            assertEqual(
                ConversationNavigatorScrollPolicy.layoutMode(turnCount: turnCount, chapterCount: 40),
                .flattenedLazyVStack,
                "turnCount=\(turnCount) with 40 chapters must use .flattenedLazyVStack"
            )
        }

        // Single-chapter or empty-chapter outlines always use .eagerVStack regardless of turn count.
        for chapterCount in [0, 1] {
            for turnCount in [0, 3, 42, 201, 500] {
                assertEqual(
                    ConversationNavigatorScrollPolicy.layoutMode(turnCount: turnCount, chapterCount: chapterCount),
                    .eagerVStack,
                    "chapterCount=\(chapterCount), turnCount=\(turnCount) must use .eagerVStack"
                )
            }
        }
    }

    static func testChapterJumpPassDelays() {
        assertEqual(
            ConversationNavigatorScrollPolicy.chapterJumpPassDelaysMs(layoutMode: .eagerVStack, wasCollapsed: false),
            [0],
            "eager expanded jump must be single immediate pass [0]"
        )
        assertEqual(
            ConversationNavigatorScrollPolicy.chapterJumpPassDelaysMs(layoutMode: .eagerVStack, wasCollapsed: true),
            [40],
            "eager collapsed jump must settle 40ms before scrolling [40]"
        )
        assertEqual(
            ConversationNavigatorScrollPolicy.chapterJumpPassDelaysMs(layoutMode: .flattenedLazyVStack, wasCollapsed: false),
            [0, 90, 200],
            "lazy expanded jump must use multi-pass [0, 90, 200]"
        )
        assertEqual(
            ConversationNavigatorScrollPolicy.chapterJumpPassDelaysMs(layoutMode: .flattenedLazyVStack, wasCollapsed: true),
            [40, 130, 240],
            "lazy collapsed jump must use multi-pass [40, 130, 240]"
        )
    }

    static func testRemountInitialAnchor() {
        // First open always anchors to .bottom regardless of active chapter.
        assertEqual(
            ConversationNavigatorScrollPolicy.remountInitialAnchor(
                hasPerformedInitialScroll: false,
                allCollapsed: false,
                activeChapterId: "ch-5",
                lastChapterId: "ch-9",
                chapterCount: 9
            ),
            .bottom,
            "first open must use .bottom initialOffset"
        )
        assertEqual(
            ConversationNavigatorScrollPolicy.remountInitialAnchor(
                hasPerformedInitialScroll: false,
                allCollapsed: true,
                activeChapterId: "ch-5",
                lastChapterId: "ch-9",
                chapterCount: 9
            ),
            .bottom,
            "first open before initial scroll defaults to .bottom"
        )

        // Remount with allCollapsed preserves top-alignment (2ec8b6b6 guardrail).
        assertEqual(
            ConversationNavigatorScrollPolicy.remountInitialAnchor(
                hasPerformedInitialScroll: true,
                allCollapsed: true,
                activeChapterId: "ch-9",
                lastChapterId: "ch-9",
                chapterCount: 9
            ),
            .top,
            "remount with allCollapsed must use .top"
        )

        // Remount with active != last avoids snapping fresh ScrollView to bottom §9.
        assertEqual(
            ConversationNavigatorScrollPolicy.remountInitialAnchor(
                hasPerformedInitialScroll: true,
                allCollapsed: false,
                activeChapterId: "ch-5",
                lastChapterId: "ch-9",
                chapterCount: 9
            ),
            .top,
            "remount with active != last must use .top"
        )

        // Remount with active == last stays at .bottom.
        assertEqual(
            ConversationNavigatorScrollPolicy.remountInitialAnchor(
                hasPerformedInitialScroll: true,
                allCollapsed: false,
                activeChapterId: "ch-9",
                lastChapterId: "ch-9",
                chapterCount: 9
            ),
            .bottom,
            "remount with active == last must use .bottom"
        )

        // Single chapter stays at .bottom (top-aligned by .alignment when short).
        assertEqual(
            ConversationNavigatorScrollPolicy.remountInitialAnchor(
                hasPerformedInitialScroll: true,
                allCollapsed: false,
                activeChapterId: "ch-1",
                lastChapterId: "ch-1",
                chapterCount: 1
            ),
            .bottom,
            "single chapter remount must use .bottom"
        )
    }

    static func testMountScrollAction() {
        // First open on iOS 18+ relies natively on defaultScrollAnchor(.bottom, for: .initialOffset).
        assertEqual(
            ConversationNavigatorScrollPolicy.mountScrollAction(
                hasPerformedInitialScroll: false,
                hasUserNavigated: false,
                supportsDefaultScrollAnchor: true,
                allCollapsed: false,
                activeChapterId: "ch-9",
                lastChapterId: "ch-9",
                chapterCount: 9,
                layoutMode: .eagerVStack
            ),
            .none,
            "first open on iOS 18+ must be .none"
        )

        // First open on iOS 17 falls back to multi-pass scrollToBottom.
        assertEqual(
            ConversationNavigatorScrollPolicy.mountScrollAction(
                hasPerformedInitialScroll: false,
                hasUserNavigated: false,
                supportsDefaultScrollAnchor: false,
                allCollapsed: false,
                activeChapterId: "ch-9",
                lastChapterId: "ch-9",
                chapterCount: 9,
                layoutMode: .eagerVStack
            ),
            .scrollToBottom(passDelaysMs: [0, 80, 240]),
            "first open on iOS 17 must scrollToBottom([0, 80, 240])"
        )

        // First open with early user interaction must NOT fight user navigation.
        assertEqual(
            ConversationNavigatorScrollPolicy.mountScrollAction(
                hasPerformedInitialScroll: false,
                hasUserNavigated: true,
                supportsDefaultScrollAnchor: false,
                allCollapsed: false,
                activeChapterId: "ch-5",
                lastChapterId: "ch-9",
                chapterCount: 9,
                layoutMode: .eagerVStack
            ),
            .none,
            "first open with hasUserNavigated == true must be .none"
        )

        // First open with empty chapters must not emit bottom scroll.
        assertEqual(
            ConversationNavigatorScrollPolicy.mountScrollAction(
                hasPerformedInitialScroll: false,
                hasUserNavigated: false,
                supportsDefaultScrollAnchor: false,
                allCollapsed: false,
                activeChapterId: nil,
                lastChapterId: nil,
                chapterCount: 0,
                layoutMode: .eagerVStack
            ),
            .none,
            "first open with 0 chapters must be .none"
        )

        // Search-clear remount on §5 restores §5 non-animated (eager vs lazy).
        assertEqual(
            ConversationNavigatorScrollPolicy.mountScrollAction(
                hasPerformedInitialScroll: true,
                hasUserNavigated: true,
                supportsDefaultScrollAnchor: true,
                allCollapsed: false,
                activeChapterId: "ch-5",
                lastChapterId: "ch-9",
                chapterCount: 9,
                layoutMode: .eagerVStack
            ),
            .restoreChapter(anchorId: "chapter-header-ch-5", passDelaysMs: [0, 35]),
            "eager search-clear remount on §5 must restore with [0, 35]"
        )
        assertEqual(
            ConversationNavigatorScrollPolicy.mountScrollAction(
                hasPerformedInitialScroll: true,
                hasUserNavigated: true,
                supportsDefaultScrollAnchor: true,
                allCollapsed: false,
                activeChapterId: "ch-5",
                lastChapterId: "ch-40",
                chapterCount: 40,
                layoutMode: .flattenedLazyVStack
            ),
            .restoreChapter(anchorId: "chapter-header-ch-5", passDelaysMs: [0, 90, 200]),
            "lazy search-clear remount on §5 must restore with [0, 90, 200]"
        )

        // Search-clear remount with allCollapsed stays top-aligned without scrolling.
        assertEqual(
            ConversationNavigatorScrollPolicy.mountScrollAction(
                hasPerformedInitialScroll: true,
                hasUserNavigated: true,
                supportsDefaultScrollAnchor: true,
                allCollapsed: true,
                activeChapterId: "ch-5",
                lastChapterId: "ch-9",
                chapterCount: 9,
                layoutMode: .eagerVStack
            ),
            .none,
            "search-clear remount with allCollapsed must be .none"
        )

        // Search-clear remount on last chapter §9: .none on iOS 18+, .scrollToBottom on iOS 17.
        assertEqual(
            ConversationNavigatorScrollPolicy.mountScrollAction(
                hasPerformedInitialScroll: true,
                hasUserNavigated: true,
                supportsDefaultScrollAnchor: true,
                allCollapsed: false,
                activeChapterId: "ch-9",
                lastChapterId: "ch-9",
                chapterCount: 9,
                layoutMode: .eagerVStack
            ),
            .none,
            "search-clear remount on §9 (iOS 18+) must be .none"
        )
        assertEqual(
            ConversationNavigatorScrollPolicy.mountScrollAction(
                hasPerformedInitialScroll: true,
                hasUserNavigated: true,
                supportsDefaultScrollAnchor: false,
                allCollapsed: false,
                activeChapterId: "ch-9",
                lastChapterId: "ch-9",
                chapterCount: 9,
                layoutMode: .eagerVStack
            ),
            .scrollToBottom(passDelaysMs: [0, 80, 240]),
            "search-clear remount on §9 (iOS 17) must scrollToBottom"
        )
    }

    static func testShouldScrollToBottomOnLateChapterLoad() {
        assertTrue(
            ConversationNavigatorScrollPolicy.shouldScrollToBottomOnLateChapterLoad(
                previousCount: 0,
                newCount: 9,
                hasUserNavigated: false,
                allCollapsed: false
            ),
            "0 -> 9 untouched late load must scroll to bottom"
        )
        assertTrue(
            !ConversationNavigatorScrollPolicy.shouldScrollToBottomOnLateChapterLoad(
                previousCount: 9,
                newCount: 10,
                hasUserNavigated: false,
                allCollapsed: false
            ),
            "live 9 -> 10 chapter growth must NOT reset scroll to bottom"
        )
        assertTrue(
            !ConversationNavigatorScrollPolicy.shouldScrollToBottomOnLateChapterLoad(
                previousCount: 0,
                newCount: 9,
                hasUserNavigated: true,
                allCollapsed: false
            ),
            "0 -> 9 with hasUserNavigated must NOT scroll to bottom"
        )
        assertTrue(
            !ConversationNavigatorScrollPolicy.shouldScrollToBottomOnLateChapterLoad(
                previousCount: 0,
                newCount: 9,
                hasUserNavigated: false,
                allCollapsed: true
            ),
            "0 -> 9 with allCollapsed must NOT scroll to bottom"
        )
        assertTrue(
            !ConversationNavigatorScrollPolicy.shouldScrollToBottomOnLateChapterLoad(
                previousCount: 0,
                newCount: 0,
                hasUserNavigated: false,
                allCollapsed: false
            ),
            "0 -> 0 must NOT scroll to bottom"
        )
    }

    static func testChapterAnchorIdAndResolveActiveChapterId() {
        let sampleChapterIds = ["chapter-1", "day-2026-12-27-1", "turn-1", "tab-1", "nav-bottom-sentinel"]
        var seenAnchors: Set<String> = []
        for id in sampleChapterIds {
            let anchor = ConversationNavigatorScrollPolicy.chapterAnchorId(for: id)
            assertTrue(anchor == "chapter-header-\(id)", "anchor format mismatch for \(id)")
            assertTrue(!anchor.hasPrefix("turn-"), "anchor must not collide with turn- prefix")
            assertTrue(!anchor.hasPrefix("tab-"), "anchor must not collide with tab- prefix")
            assertTrue(anchor != ConversationNavigatorScrollPolicy.bottomSentinelId, "anchor must not collide with bottom sentinel")
            assertTrue(seenAnchors.insert(anchor).inserted, "anchor IDs must stay unique for distinct chapter IDs")
        }

        let chapterIds = ["ch-1", "ch-2", "ch-3", "ch-9"]
        // 1. Explicit valid selection wins over currentTurnChapterId and last.
        assertEqual(
            ConversationNavigatorScrollPolicy.resolveActiveChapterId(
                selectedChapterId: "ch-2",
                chapterIds: chapterIds,
                currentTurnChapterId: "ch-3"
            ),
            "ch-2",
            "valid selectedChapterId must take priority"
        )
        // 2. Stale/nil selection falls back to valid currentTurnChapterId.
        assertEqual(
            ConversationNavigatorScrollPolicy.resolveActiveChapterId(
                selectedChapterId: "ch-missing",
                chapterIds: chapterIds,
                currentTurnChapterId: "ch-3"
            ),
            "ch-3",
            "invalid selectedChapterId must fall back to valid currentTurnChapterId"
        )
        assertEqual(
            ConversationNavigatorScrollPolicy.resolveActiveChapterId(
                selectedChapterId: nil,
                chapterIds: chapterIds,
                currentTurnChapterId: "ch-1"
            ),
            "ch-1",
            "nil selectedChapterId must fall back to valid currentTurnChapterId"
        )
        // 3. Invalid currentTurnChapterId falls back to last chapter.
        assertEqual(
            ConversationNavigatorScrollPolicy.resolveActiveChapterId(
                selectedChapterId: nil,
                chapterIds: chapterIds,
                currentTurnChapterId: "ch-missing"
            ),
            "ch-9",
            "invalid currentTurnChapterId must fall back to last chapter"
        )
        assertEqual(
            ConversationNavigatorScrollPolicy.resolveActiveChapterId(
                selectedChapterId: nil,
                chapterIds: chapterIds,
                currentTurnChapterId: nil
            ),
            "ch-9",
            "nil selection and nil currentTurnChapterId must fall back to last chapter"
        )
        // 4. Empty chapter list returns nil.
        assertEqual(
            ConversationNavigatorScrollPolicy.resolveActiveChapterId(
                selectedChapterId: "ch-1",
                chapterIds: [],
                currentTurnChapterId: "ch-1"
            ),
            nil,
            "empty chapterIds must return nil"
        )
    }
}
