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
        let useLazyMessagesStack: Bool
    }

    private struct Entry {
        let viewModel: ChatViewModel
        var scrollHUD: ChatScrollHUDState
        var useLazyMessagesStack: Bool
        var mountCount: Int = 0
        var cleanupTask: Task<Void, Never>? = nil
    }

    private var entries: [String: Entry] = [:]

    public init() {}

    /// Currently mounted chat session keys (so background Top-10 active prefetch skips the live open chat).
    public var activeMountedSessionKeys: Set<String> {
        Set(entries.compactMap { $0.value.mountCount > 0 ? $0.key : nil })
    }

    /// Read-only lookup safe to invoke from `ChatView.init`.
    func peek(sessionKey: String) -> RetainedSession? {
        guard !sessionKey.isEmpty, let entry = entries[sessionKey] else { return nil }
        return RetainedSession(
            viewModel: entry.viewModel,
            scrollHUD: entry.scrollHUD,
            useLazyMessagesStack: entry.useLazyMessagesStack
        )
    }

    /// Returns true if `scrollHUD` is still the active mounted HUD for `sessionKey` (not superseded
    /// by a newly mounted `ChatView` during a split/stack container switch such as iPhone Duo fold/unfold).
    func isActiveScrollHUD(_ scrollHUD: ChatScrollHUDState, for sessionKey: String) -> Bool {
        guard !sessionKey.isEmpty, let entry = entries[sessionKey] else { return true }
        return entry.scrollHUD === scrollHUD
    }

    func updateUseLazyMessagesStack(_ useLazy: Bool, for sessionKey: String) {
        guard !sessionKey.isEmpty, var entry = entries[sessionKey] else { return }
        if entry.useLazyMessagesStack != useLazy {
            entry.useLazyMessagesStack = useLazy
            entries[sessionKey] = entry
        }
    }

    func markMounted(
        sessionKey: String,
        viewModel: ChatViewModel,
        scrollHUD: ChatScrollHUDState,
        useLazyMessagesStack: Bool
    ) {
        guard !sessionKey.isEmpty else { return }
        if var existing = entries[sessionKey],
           ObjectIdentifier(existing.viewModel) == ObjectIdentifier(viewModel) {
            existing.cleanupTask?.cancel()
            existing.cleanupTask = nil
            existing.scrollHUD = scrollHUD
            existing.useLazyMessagesStack = useLazyMessagesStack
            existing.mountCount += 1
            entries[sessionKey] = existing
            return
        }
        entries[sessionKey]?.cleanupTask?.cancel()
        entries[sessionKey] = Entry(
            viewModel: viewModel,
            scrollHUD: scrollHUD,
            useLazyMessagesStack: useLazyMessagesStack,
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

    /// Removes a deleted/promoted side question from any retained parent view models.
    func pruneSideQuestion(cascadeId: String) {
        guard !cascadeId.isEmpty else { return }
        for entry in entries.values {
            if entry.viewModel.sideQuestions.contains(where: { $0.cascadeId == cascadeId }) {
                entry.viewModel.sideQuestions.removeAll { $0.cascadeId == cascadeId }
            }
        }
    }

    /// Evicts all retained chat sessions immediately (used when switching between decoupled gateways).
    func clearAll() {
        for entry in entries.values {
            entry.cleanupTask?.cancel()
            entry.viewModel.stopPolling()
        }
        entries.removeAll()
        ChatScrollBookmarkStore.shared.clearAll()
        PendingOptimisticSendStore.shared.clearAll()
    }
}

/// Delivery receipt state for a recently sent user message or queued follow-up item.
public enum MessageDeliveryStatus: Equatable, Hashable, Sendable {
    case sending
    case delivered
    case confirming
}

/// Short-lived in-memory bridge preserving just-sent optimistic user messages across rapid
/// "send -> back to list -> re-enter conversation" navigation before upstream trajectory confirms.
@MainActor
public final class PendingOptimisticSendStore {
    public static let shared = PendingOptimisticSendStore()

    public struct Record {
        public let cascadeId: String
        public let message: ChatMessage
        public let preSendMaxStepIndex: Int
        public let knownServerMessageIds: Set<String>
        public let sentAt: Date
        public var isInFlight: Bool
        public var deliveryStatus: MessageDeliveryStatus
        public var deliveredAt: Date?
    }

    private static let recordTTL: TimeInterval = 180.0
    private var recordsByCascade: [String: Record] = [:]

    private init() {}

    public func record(
        cascadeId: String,
        message: ChatMessage,
        preSendMaxStepIndex: Int,
        knownServerMessageIds: Set<String>
    ) {
        guard !cascadeId.isEmpty else { return }
        recordsByCascade[cascadeId] = Record(
            cascadeId: cascadeId,
            message: message,
            preSendMaxStepIndex: preSendMaxStepIndex,
            knownServerMessageIds: knownServerMessageIds,
            sentAt: Date(),
            isInFlight: true,
            deliveryStatus: .sending,
            deliveredAt: nil
        )
    }

    public func markDispatched(cascadeId: String, messageId: String) {
        guard !cascadeId.isEmpty, var existing = recordsByCascade[cascadeId], existing.message.id == messageId else { return }
        existing.isInFlight = false
        existing.deliveryStatus = .delivered
        existing.deliveredAt = existing.deliveredAt ?? Date()
        recordsByCascade[cascadeId] = existing
    }

    public func markConfirming(cascadeId: String, messageId: String) {
        guard !cascadeId.isEmpty, var existing = recordsByCascade[cascadeId], existing.message.id == messageId else { return }
        existing.isInFlight = false
        existing.deliveryStatus = .confirming
        recordsByCascade[cascadeId] = existing
    }

    public func activeRecord(for cascadeId: String, now: Date = Date()) -> Record? {
        guard !cascadeId.isEmpty, let rec = recordsByCascade[cascadeId] else { return nil }
        if !rec.isInFlight && now.timeIntervalSince(rec.sentAt) > Self.recordTTL {
            recordsByCascade.removeValue(forKey: cascadeId)
            return nil
        }
        return rec
    }

    public func clear(cascadeId: String, messageId: String? = nil) {
        guard !cascadeId.isEmpty else { return }
        if let messageId, recordsByCascade[cascadeId]?.message.id != messageId {
            return
        }
        recordsByCascade.removeValue(forKey: cascadeId)
    }

    public func clearAll() {
        recordsByCascade.removeAll()
    }
}

/// 内存级会话阅读位置书签（仅在本次 App 运行期间有效；切换网关或重启 App 后清空）。
/// 仅在用户主动离开底部停留时存储；处于底部、回底或发送消息后直接移除（无书签即默认落底）。
public struct ChatScrollBookmark: Equatable {
    /// 离开时位于可见视口顶部区域的锚点消息 ID。
    public let anchorMessageId: String
    /// 锚点消息顶边相对可见视口顶边（扣除 adjustedContentInset.top 后）的偏移量（pt；负值表示已滚入该消息内部）。
    public let offsetFromTop: CGFloat
    /// 辅助内容偏移兜底（仅用于 LazyVStack 尚未挂载目标行时的首步唤醒）。
    public let fallbackContentOffsetY: CGFloat?

    public init(
        anchorMessageId: String,
        offsetFromTop: CGFloat,
        fallbackContentOffsetY: CGFloat? = nil
    ) {
        self.anchorMessageId = anchorMessageId
        self.offsetFromTop = offsetFromTop
        self.fallbackContentOffsetY = fallbackContentOffsetY
    }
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

    public func clear(for cascadeId: String) {
        guard !cascadeId.isEmpty else { return }
        bookmarks.removeValue(forKey: cascadeId)
    }

    public func clearAll() {
        bookmarks.removeAll()
    }
}
