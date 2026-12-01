import Foundation
import SwiftUI

/// Preserves live `ChatViewModel` and `ChatScrollHUDState` instances across dynamic container
/// layout switches (folding/unfolding iPhone Duo, rotating between single-column and split-column
/// layouts, or resizing in Split View multitasking).
///
/// Pure `peek` in `ChatView.init` avoids mutating state during SwiftUI view construction; entries
/// are registered on `onAppear` (`markMounted`) and evicted after a brief grace window on
/// `onDisappear` (`markUnmounted`) only when the same session does not immediately remount.
@MainActor
public final class ChatSessionStore {
    public static let shared = ChatSessionStore()

    struct RetainedSession {
        let viewModel: ChatViewModel
        let scrollHUD: ChatScrollHUDState
    }

    private struct Entry {
        let viewModel: ChatViewModel
        let scrollHUD: ChatScrollHUDState
        var mountCount: Int = 0
        var cleanupTask: Task<Void, Never>? = nil
    }

    private var entries: [String: Entry] = [:]

    public init() {}

    /// Read-only lookup safe to invoke from `ChatView.init`.
    func peek(sessionKey: String) -> RetainedSession? {
        guard !sessionKey.isEmpty, let entry = entries[sessionKey] else { return nil }
        return RetainedSession(viewModel: entry.viewModel, scrollHUD: entry.scrollHUD)
    }

    func markMounted(
        sessionKey: String,
        viewModel: ChatViewModel,
        scrollHUD: ChatScrollHUDState
    ) {
        guard !sessionKey.isEmpty else { return }
        if var existing = entries[sessionKey],
           ObjectIdentifier(existing.viewModel) == ObjectIdentifier(viewModel) {
            existing.cleanupTask?.cancel()
            existing.cleanupTask = nil
            existing.mountCount += 1
            entries[sessionKey] = existing
            return
        }
        entries[sessionKey]?.cleanupTask?.cancel()
        entries[sessionKey] = Entry(
            viewModel: viewModel,
            scrollHUD: scrollHUD,
            mountCount: 1,
            cleanupTask: nil
        )
    }

    /// Decrements mount count; if the session does not remount within the grace window,
    /// executes `onFinalCleanup` and evicts the entry.
    func markUnmounted(
        sessionKey: String,
        viewModel: ChatViewModel,
        graceNanoseconds: UInt64 = 250_000_000,
        onFinalCleanup: @escaping @MainActor () -> Void
    ) {
        guard !sessionKey.isEmpty,
              var entry = entries[sessionKey],
              ObjectIdentifier(entry.viewModel) == ObjectIdentifier(viewModel) else {
            onFinalCleanup()
            return
        }

        entry.mountCount = max(0, entry.mountCount - 1)
        entry.cleanupTask?.cancel()
        entry.cleanupTask = nil

        if entry.mountCount == 0 {
            let targetVMID = ObjectIdentifier(viewModel)
            entry.cleanupTask = Task { @MainActor [weak self] in
                try? await Task.sleep(nanoseconds: graceNanoseconds)
                guard !Task.isCancelled, let self else { return }
                guard let current = self.entries[sessionKey],
                      ObjectIdentifier(current.viewModel) == targetVMID,
                      current.mountCount == 0 else {
                    return
                }
                self.entries.removeValue(forKey: sessionKey)
                onFinalCleanup()
            }
        }

        entries[sessionKey] = entry
    }

    /// Evicts all retained chat sessions immediately (used when switching between decoupled gateways).
    func clearAll() {
        for entry in entries.values {
            entry.cleanupTask?.cancel()
            entry.viewModel.stopPolling()
        }
        entries.removeAll()
        ChatScrollBookmarkStore.shared.clearAll()
    }
}

/// 内存级会话阅读位置书签（仅在本次 App 运行期间有效；切换网关或重启 App 后清空）。
public struct ChatScrollBookmark: Equatable {
    /// 离开时是否处于底部（自动跟底态或距底 <= 48pt）。
    public let wasAtBottom: Bool
    /// 离开时位于视口顶部区域的锚点消息 ID（仅 `wasAtBottom == false` 时有值）。
    public let anchorMessageId: String?
    /// 锚点消息顶边相对视口顶部的偏移量（pt；负值表示已滚入该消息内部，正值表示位于顶边下方）。
    public let offsetFromTop: CGFloat
    /// 辅助像素偏移兜底（优先以 `anchorMessageId` 重定位，防止横竖屏/字号变更漂移）。
    public let fallbackContentOffsetY: CGFloat?
    /// 离开时已看到的最新步骤号（用于识别退回列表后后台是否产生了新回复）。
    public let lastSeenMaxStep: Int
    /// 离开时的消息数量。
    public let lastSeenMessageCount: Int
    /// 离开时的最后一条非乐观消息 ID。
    public let lastSeenLastMessageId: String?
}

@MainActor
public final class ChatScrollBookmarkStore {
    public static let shared = ChatScrollBookmarkStore()
    private var bookmarks: [String: ChatScrollBookmark] = [:]

    public init() {}

    public func bookmark(for cascadeId: String) -> ChatScrollBookmark? {
        guard !cascadeId.isEmpty else { return nil }
        return bookmarks[cascadeId]
    }

    public func save(_ bookmark: ChatScrollBookmark, for cascadeId: String) {
        guard !cascadeId.isEmpty,
              !cascadeId.hasPrefix("local_draft_"),
              !cascadeId.hasPrefix("draft_") else { return }
        bookmarks[cascadeId] = bookmark
    }

    public func markAtBottom(
        for cascadeId: String,
        maxStep: Int = -1,
        messageCount: Int = 0,
        lastMessageId: String? = nil
    ) {
        guard !cascadeId.isEmpty,
              !cascadeId.hasPrefix("local_draft_"),
              !cascadeId.hasPrefix("draft_") else { return }
        let existing = bookmarks[cascadeId]
        bookmarks[cascadeId] = ChatScrollBookmark(
            wasAtBottom: true,
            anchorMessageId: nil,
            offsetFromTop: 0,
            fallbackContentOffsetY: nil,
            lastSeenMaxStep: max(maxStep, existing?.lastSeenMaxStep ?? -1),
            lastSeenMessageCount: max(messageCount, existing?.lastSeenMessageCount ?? 0),
            lastSeenLastMessageId: lastMessageId ?? existing?.lastSeenLastMessageId
        )
    }

    public func remove(for cascadeId: String) {
        guard !cascadeId.isEmpty else { return }
        bookmarks.removeValue(forKey: cascadeId)
    }

    public func clearAll() {
        bookmarks.removeAll()
    }
}
