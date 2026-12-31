import Foundation

@main
struct QuickNewChatTargetPolicyTests {
    static func assertTrue(_ cond: Bool, _ msg: String) {
        if !cond {
            fputs("FAIL: \(msg)\n", stderr)
            exit(1)
        }
    }

    static func assertEqual<T: Equatable>(_ actual: T, _ expected: T, _ msg: String) {
        if actual != expected {
            fputs("FAIL: \(msg) (expected: \(expected), actual: \(actual))\n", stderr)
            exit(1)
        }
    }

    static func main() {
        let projA = QuickNewChatTargetPolicy.Candidate(
            id: "ws-a",
            uri: "file:///Users/dev/antigravity-mobile",
            rawId: "pid-a",
            name: "antigravity-mobile",
            displayName: "antigravity-mobile"
        )
        let projB = QuickNewChatTargetPolicy.Candidate(
            id: "ws-b",
            uri: "file:///Users/dev/risk-engine",
            rawId: "pid-b",
            name: "risk-engine",
            displayName: "风控引擎"
        )
        let pure = QuickNewChatTargetPolicy.Candidate(
            id: "pure-chat",
            uri: "",
            name: "Chat",
            displayName: "独立对话",
            isPureChat: true
        )
        let cloud = QuickNewChatTargetPolicy.Candidate(
            id: "cloud",
            uri: "",
            name: "Cloud",
            isCloud: true
        )
        let archived = QuickNewChatTargetPolicy.Candidate(
            id: "ws-arch",
            uri: "file:///Users/dev/old",
            name: "old",
            archived: true
        )
        let candidates = [projA, projB, pure, cloud, archived]

        // 1. Recording Pure Chat persists sentinel so `.lastUsed` remembers standalone chats
        let recordedPure = QuickNewChatTargetPolicy.recordLastUsed(for: pure)
        assertEqual(
            recordedPure,
            QuickNewChatTargetPolicy.RecordedLastUsed(uri: QuickNewChatTargetPolicy.pureChatSentinel, name: ""),
            "Recording Pure Chat should persist sentinel URI"
        )

        // 2. `.lastUsed` resolves back to `.pureChat` when sentinel is stored
        let resolvedLastUsedPure = QuickNewChatTargetPolicy.resolveTarget(
            mode: .lastUsed,
            selectedWorkspaceURI: "",
            selectedWorkspaceName: "",
            lastUsedURI: QuickNewChatTargetPolicy.pureChatSentinel,
            lastUsedName: "",
            candidates: candidates
        )
        assertEqual(resolvedLastUsedPure, .pureChat, ".lastUsed must resolve to .pureChat when sentinel is recorded")
        assertEqual(
            QuickNewChatTargetPolicy.bottomButtonSubtitle(resolved: resolvedLastUsedPure, pureChatLabel: "独立对话"),
            "独立对话",
            "Bottom capsule subtitle should display localized Pure Chat label"
        )

        // 3. `.lastUsed` resolves to project after switching back from Pure Chat to a workspace
        let recordedB = QuickNewChatTargetPolicy.recordLastUsed(for: projB)
        assertEqual(
            recordedB,
            QuickNewChatTargetPolicy.RecordedLastUsed(uri: projB.uri, name: projB.name),
            "Recording workspace should persist URI and name"
        )
        let resolvedLastUsedB = QuickNewChatTargetPolicy.resolveTarget(
            mode: .lastUsed,
            selectedWorkspaceURI: "",
            selectedWorkspaceName: "",
            lastUsedURI: recordedB?.uri ?? "",
            lastUsedName: recordedB?.name ?? "",
            candidates: candidates
        )
        assertEqual(
            resolvedLastUsedB,
            .workspace(id: projB.id, displayName: projB.displayName),
            ".lastUsed must resolve back to the last used workspace"
        )
        assertEqual(
            QuickNewChatTargetPolicy.bottomButtonSubtitle(resolved: resolvedLastUsedB, pureChatLabel: "独立对话"),
            "风控引擎",
            "Bottom capsule subtitle should display workspace displayName"
        )

        // 4. Cloud and archived projects must not overwrite last-used memory
        assertTrue(QuickNewChatTargetPolicy.recordLastUsed(for: cloud) == nil, "Cloud must be ignored")
        assertTrue(QuickNewChatTargetPolicy.recordLastUsed(for: archived) == nil, "Archived workspace must be ignored")

        // 5. `.workspace` mode must NOT fall back to `.pureChat` if sentinel is in lastUsedURI
        let resolvedWorkspaceFallback = QuickNewChatTargetPolicy.resolveTarget(
            mode: .workspace,
            selectedWorkspaceURI: "file:///Users/dev/deleted",
            selectedWorkspaceName: "deleted",
            lastUsedURI: QuickNewChatTargetPolicy.pureChatSentinel,
            lastUsedName: "",
            candidates: candidates
        )
        assertEqual(
            resolvedWorkspaceFallback,
            .workspace(id: projA.id, displayName: projA.displayName),
            ".workspace fallback must skip pureChat sentinel and fall back to first real workspace"
        )

        // 6. `.picker` mode collapses bottom button subtitle to nil (single-line "新对话")
        let resolvedPicker = QuickNewChatTargetPolicy.resolveTarget(
            mode: .picker,
            selectedWorkspaceURI: projA.uri,
            selectedWorkspaceName: projA.name,
            lastUsedURI: QuickNewChatTargetPolicy.pureChatSentinel,
            lastUsedName: "",
            candidates: candidates
        )
        assertEqual(resolvedPicker, .picker, ".picker must return .picker")
        assertTrue(
            QuickNewChatTargetPolicy.bottomButtonSubtitle(resolved: resolvedPicker, pureChatLabel: "独立对话") == nil,
            ".picker mode must return nil subtitle so bottom capsule renders centered single-line"
        )

        print("✅ QuickNewChatTargetPolicyTests passed (6 assertions groups)")
    }
}
