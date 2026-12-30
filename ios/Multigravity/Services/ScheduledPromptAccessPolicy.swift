import Foundation

/// Pure, UI-independent gating rules for opening and submitting scheduled prompts
/// across existing conversations, new/fresh draft chats, and read-only subagent sessions.
public nonisolated enum ScheduledPromptAccessPolicy {
    public static func isDraftCascadeId(_ cascadeId: String) -> Bool {
        let trimmed = cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        return trimmed.isEmpty
            || trimmed.hasPrefix("local_draft_")
            || trimmed.hasPrefix("draft_")
    }

    /// Whether the "+" attachment popover / classic sheet and composer allow creating
    /// a scheduled prompt (both existing chats and new/fresh draft chats are supported).
    public static func canCreateScheduledPrompt(isSubagentSession: Bool) -> Bool {
        !isSubagentSession
    }

    /// Whether opening the full-screen scheduled prompt composer/editor is permitted.
    /// - Creating (`isEditing == false`): allowed for existing and new/draft chats; blocked only for subagent sessions.
    /// - Editing (`isEditing == true`): additionally requires a materialized non-draft `cascadeId`.
    public static func canOpenScheduleEditor(
        cascadeId: String,
        isDraftConversation: Bool,
        isSubagentSession: Bool,
        isEditing: Bool
    ) -> Bool {
        guard canCreateScheduledPrompt(isSubagentSession: isSubagentSession) else {
            return false
        }
        if isEditing {
            return !isDraftConversation && !isDraftCascadeId(cascadeId)
        }
        return true
    }
}
