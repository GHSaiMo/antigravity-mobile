import Foundation

@main
struct ScheduledPromptAccessPolicyTests {
    static func assertTrue(_ cond: Bool, _ msg: String) {
        if !cond {
            fputs("FAIL: \(msg)\n", stderr)
            exit(1)
        }
    }

    static func main() {
        // 1. Fresh/new chat with empty cascadeId must allow opening the create modal
        assertTrue(
            ScheduledPromptAccessPolicy.canCreateScheduledPrompt(isSubagentSession: false),
            "Non-subagent chats must allow creating scheduled prompts"
        )
        assertTrue(
            ScheduledPromptAccessPolicy.canOpenScheduleEditor(
                cascadeId: "",
                isDraftConversation: true,
                isSubagentSession: false,
                isEditing: false
            ),
            "Fresh new chat with empty cascadeId must allow opening scheduled prompt creator"
        )
        assertTrue(
            ScheduledPromptAccessPolicy.canOpenScheduleEditor(
                cascadeId: "draft_project_antigravity-mobile",
                isDraftConversation: true,
                isSubagentSession: false,
                isEditing: false
            ),
            "Workspace draft chat must allow opening scheduled prompt creator"
        )
        assertTrue(
            ScheduledPromptAccessPolicy.canOpenScheduleEditor(
                cascadeId: "local_draft_1234",
                isDraftConversation: true,
                isSubagentSession: false,
                isEditing: false
            ),
            "Local draft session must allow opening scheduled prompt creator"
        )

        // 2. Editing an existing scheduled prompt still requires a materialized non-draft cascadeId
        assertTrue(
            !ScheduledPromptAccessPolicy.canOpenScheduleEditor(
                cascadeId: "",
                isDraftConversation: true,
                isSubagentSession: false,
                isEditing: true
            ),
            "Editing a scheduled prompt must be blocked on empty draft cascadeId"
        )
        assertTrue(
            !ScheduledPromptAccessPolicy.canOpenScheduleEditor(
                cascadeId: "local_draft_1234",
                isDraftConversation: false,
                isSubagentSession: false,
                isEditing: true
            ),
            "Editing a scheduled prompt must be blocked on local_draft_ cascadeId even if flag is stale"
        )
        assertTrue(
            ScheduledPromptAccessPolicy.canOpenScheduleEditor(
                cascadeId: "11111111-2222-3333-4444-555555555555",
                isDraftConversation: false,
                isSubagentSession: false,
                isEditing: true
            ),
            "Editing a scheduled prompt must succeed on materialized conversations"
        )
        assertTrue(
            ScheduledPromptAccessPolicy.canOpenScheduleEditor(
                cascadeId: "11111111-2222-3333-4444-555555555555",
                isDraftConversation: false,
                isSubagentSession: false,
                isEditing: false
            ),
            "Creating a scheduled prompt must succeed on materialized conversations"
        )

        // 3. Read-only subagent sessions must always block creating and editing
        assertTrue(
            !ScheduledPromptAccessPolicy.canCreateScheduledPrompt(isSubagentSession: true),
            "Subagent sessions must not allow creating scheduled prompts"
        )
        assertTrue(
            !ScheduledPromptAccessPolicy.canOpenScheduleEditor(
                cascadeId: "11111111-2222-3333-4444-555555555555",
                isDraftConversation: false,
                isSubagentSession: true,
                isEditing: false
            ),
            "Subagent sessions must block opening scheduled prompt creator"
        )
        assertTrue(
            !ScheduledPromptAccessPolicy.canOpenScheduleEditor(
                cascadeId: "11111111-2222-3333-4444-555555555555",
                isDraftConversation: false,
                isSubagentSession: true,
                isEditing: true
            ),
            "Subagent sessions must block opening scheduled prompt editor"
        )

        print("PASS: ScheduledPromptAccessPolicyTests")
    }
}
