import Foundation

@main
struct ChatKeyboardShortcutPolicyTests {
    static func assertTrue(_ cond: Bool, _ msg: String) {
        if !cond {
            fputs("FAIL: \(msg)\n", stderr)
            exit(1)
        }
    }

    static func assertEqual<T: Equatable>(_ actual: T, _ expected: T, _ msg: String) {
        if actual != expected {
            fputs("FAIL: \(msg)\n  expected: \(expected)\n  actual:   \(actual)\n", stderr)
            exit(1)
        }
    }

    static func assertNil<T>(_ actual: T?, _ msg: String) {
        if actual != nil {
            fputs("FAIL: \(msg)\n  expected: nil\n  actual:   \(String(describing: actual))\n", stderr)
            exit(1)
        }
    }

    static func main() {
        // 1. Ctrl+Return and Cmd+Return always send default when draft is sendable (idle & running)
        assertEqual(
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                key: .returnKey, isRepeat: false,
                hasControl: true, hasCommand: false, hasOption: false, hasShift: false,
                isMarkedTextActive: false, now: 10.0, lastMarkedTextEndTime: 0,
                isPickerOpen: false, pickerItemCount: 0, isPickerLoading: false,
                canAlternateSend: false, hasSendableDraft: true
            ),
            .sendDefault,
            "Idle Ctrl+Return must trigger default send"
        )
        assertEqual(
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                key: .returnKey, isRepeat: false,
                hasControl: true, hasCommand: false, hasOption: false, hasShift: false,
                isMarkedTextActive: false, now: 10.0, lastMarkedTextEndTime: 0,
                isPickerOpen: false, pickerItemCount: 0, isPickerLoading: false,
                canAlternateSend: true, hasSendableDraft: true
            ),
            .sendDefault,
            "Busy Ctrl+Return must still trigger default send (parity with Android)"
        )
        assertEqual(
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                key: .returnKey, isRepeat: false,
                hasControl: false, hasCommand: true, hasOption: false, hasShift: false,
                isMarkedTextActive: false, now: 10.0, lastMarkedTextEndTime: 0,
                isPickerOpen: false, pickerItemCount: 0, isPickerLoading: false,
                canAlternateSend: true, hasSendableDraft: true
            ),
            .sendDefault,
            "Cmd+Return must trigger default send"
        )

        // 2. Ctrl/Cmd + Shift + Return triggers alternate send only when canAlternateSend is true
        assertEqual(
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                key: .returnKey, isRepeat: false,
                hasControl: true, hasCommand: false, hasOption: false, hasShift: true,
                isMarkedTextActive: false, now: 10.0, lastMarkedTextEndTime: 0,
                isPickerOpen: false, pickerItemCount: 0, isPickerLoading: false,
                canAlternateSend: true, hasSendableDraft: true
            ),
            .sendAlternate,
            "Ctrl+Shift+Return while running must trigger alternate send"
        )
        assertEqual(
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                key: .returnKey, isRepeat: false,
                hasControl: false, hasCommand: true, hasOption: false, hasShift: true,
                isMarkedTextActive: false, now: 10.0, lastMarkedTextEndTime: 0,
                isPickerOpen: false, pickerItemCount: 0, isPickerLoading: false,
                canAlternateSend: false, hasSendableDraft: true
            ),
            .sendDefault,
            "Cmd+Shift+Return when idle must fall back to default send"
        )

        // 3. Empty draft / repeat / Option modifier / IME markedText guards for Ctrl/Cmd+Return
        assertEqual(
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                key: .returnKey, isRepeat: false,
                hasControl: true, hasCommand: false, hasOption: false, hasShift: false,
                isMarkedTextActive: false, now: 10.0, lastMarkedTextEndTime: 0,
                isPickerOpen: false, pickerItemCount: 0, isPickerLoading: false,
                canAlternateSend: false, hasSendableDraft: false
            ),
            .consumeNoop,
            "Ctrl+Return on empty draft must consume without inserting newline or sending"
        )
        assertEqual(
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                key: .returnKey, isRepeat: true,
                hasControl: true, hasCommand: false, hasOption: false, hasShift: false,
                isMarkedTextActive: false, now: 10.0, lastMarkedTextEndTime: 0,
                isPickerOpen: false, pickerItemCount: 0, isPickerLoading: false,
                canAlternateSend: false, hasSendableDraft: true
            ),
            .consumeNoop,
            "Repeated Ctrl+Return keydown must be consumed as noop"
        )
        assertNil(
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                key: .returnKey, isRepeat: false,
                hasControl: true, hasCommand: false, hasOption: true, hasShift: false,
                isMarkedTextActive: false, now: 10.0, lastMarkedTextEndTime: 0,
                isPickerOpen: false, pickerItemCount: 0, isPickerLoading: false,
                canAlternateSend: false, hasSendableDraft: true
            ),
            "Ctrl+Option+Return must not trigger send"
        )
        assertNil(
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                key: .returnKey, isRepeat: false,
                hasControl: true, hasCommand: false, hasOption: false, hasShift: false,
                isMarkedTextActive: true, now: 10.0, lastMarkedTextEndTime: 0,
                isPickerOpen: false, pickerItemCount: 0, isPickerLoading: false,
                canAlternateSend: false, hasSendableDraft: true
            ),
            "Active IME markedText must never be intercepted"
        )

        // 4. Floating picker open: Tab / Return confirm, Up / Down move, Escape dismiss
        assertEqual(
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                key: .tab, isRepeat: false,
                hasControl: false, hasCommand: false, hasOption: false, hasShift: false,
                isMarkedTextActive: false, now: 10.0, lastMarkedTextEndTime: 0,
                isPickerOpen: true, pickerItemCount: 5, isPickerLoading: false,
                canAlternateSend: false, hasSendableDraft: true
            ),
            .pickerConfirm,
            "Tab while slash/mention picker open confirms highlighted or first item"
        )
        assertEqual(
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                key: .returnKey, isRepeat: false,
                hasControl: false, hasCommand: false, hasOption: false, hasShift: false,
                isMarkedTextActive: false, now: 10.0, lastMarkedTextEndTime: 0,
                isPickerOpen: true, pickerItemCount: 5, isPickerLoading: false,
                canAlternateSend: false, hasSendableDraft: true
            ),
            .pickerConfirm,
            "Bare Return while picker open confirms item"
        )
        assertEqual(
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                key: .upArrow, isRepeat: true,
                hasControl: false, hasCommand: false, hasOption: false, hasShift: false,
                isMarkedTextActive: false, now: 10.0, lastMarkedTextEndTime: 0,
                isPickerOpen: true, pickerItemCount: 5, isPickerLoading: false,
                canAlternateSend: false, hasSendableDraft: true
            ),
            .pickerMovePrev,
            "Up arrow (including repeat) moves highlight up"
        )
        assertEqual(
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                key: .downArrow, isRepeat: false,
                hasControl: false, hasCommand: false, hasOption: false, hasShift: false,
                isMarkedTextActive: false, now: 10.0, lastMarkedTextEndTime: 0,
                isPickerOpen: true, pickerItemCount: 5, isPickerLoading: false,
                canAlternateSend: false, hasSendableDraft: true
            ),
            .pickerMoveNext,
            "Down arrow moves highlight down"
        )
        assertEqual(
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                key: .escape, isRepeat: false,
                hasControl: false, hasCommand: false, hasOption: false, hasShift: false,
                isMarkedTextActive: false, now: 10.0, lastMarkedTextEndTime: 0,
                isPickerOpen: true, pickerItemCount: 5, isPickerLoading: false,
                canAlternateSend: false, hasSendableDraft: true
            ),
            .pickerDismiss,
            "Escape dismisses open picker"
        )

        // 5. Post-IME 80ms grace window guards bare Tab / Return / Escape
        assertTrue(
            ChatKeyboardShortcutPolicy.isWithinCompositionGraceWindow(now: 10.05, lastMarkedTextEndTime: 10.0),
            "50ms after markedText commit must be within 80ms grace window"
        )
        assertTrue(
            !ChatKeyboardShortcutPolicy.isWithinCompositionGraceWindow(now: 10.09, lastMarkedTextEndTime: 10.0),
            "90ms after markedText commit must be outside 80ms grace window"
        )
        assertEqual(
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                key: .tab, isRepeat: false,
                hasControl: false, hasCommand: false, hasOption: false, hasShift: false,
                isMarkedTextActive: false, now: 10.05, lastMarkedTextEndTime: 10.0,
                isPickerOpen: true, pickerItemCount: 5, isPickerLoading: false,
                canAlternateSend: false, hasSendableDraft: true
            ),
            .consumeNoop,
            "Tab inside post-IME grace window must be consumed safely without confirming"
        )
        assertEqual(
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                key: .returnKey, isRepeat: false,
                hasControl: false, hasCommand: false, hasOption: false, hasShift: false,
                isMarkedTextActive: false, now: 10.05, lastMarkedTextEndTime: 10.0,
                isPickerOpen: true, pickerItemCount: 5, isPickerLoading: false,
                canAlternateSend: false, hasSendableDraft: true
            ),
            .consumeNoop,
            "Return inside post-IME grace window must not accidentally confirm picker"
        )

        // 6. Loading / empty picker edge cases
        assertEqual(
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                key: .tab, isRepeat: false,
                hasControl: false, hasCommand: false, hasOption: false, hasShift: false,
                isMarkedTextActive: false, now: 10.0, lastMarkedTextEndTime: 0,
                isPickerOpen: true, pickerItemCount: 0, isPickerLoading: true,
                canAlternateSend: false, hasSendableDraft: true
            ),
            .consumeNoop,
            "Tab while picker is loading consumes key without leaking focus"
        )
        assertNil(
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                key: .returnKey, isRepeat: false,
                hasControl: false, hasCommand: false, hasOption: false, hasShift: false,
                isMarkedTextActive: false, now: 10.0, lastMarkedTextEndTime: 0,
                isPickerOpen: true, pickerItemCount: 0, isPickerLoading: false,
                canAlternateSend: false, hasSendableDraft: true
            ),
            "Return with 0 non-loading matches falls through to newline"
        )
        assertNil(
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                key: .tab, isRepeat: false,
                hasControl: false, hasCommand: false, hasOption: false, hasShift: false,
                isMarkedTextActive: false, now: 10.0, lastMarkedTextEndTime: 0,
                isPickerOpen: false, pickerItemCount: 0, isPickerLoading: false,
                canAlternateSend: false, hasSendableDraft: true
            ),
            "Tab when picker is closed is not intercepted"
        )

        // 7. PickerKeyboardNavigator wrap-around, default-first confirm, and clamp
        assertEqual(PickerKeyboardNavigator.resolvedConfirmIndex(current: nil, itemCount: 4), 0, "Confirm with nil highlight defaults to first option (index 0)")
        assertEqual(PickerKeyboardNavigator.resolvedConfirmIndex(current: 2, itemCount: 4), 2, "Confirm with valid highlight uses highlighted index")
        assertNil(PickerKeyboardNavigator.resolvedConfirmIndex(current: 0, itemCount: 0), "Confirm on empty list returns nil")
        assertEqual(PickerKeyboardNavigator.moveNext(current: nil, itemCount: 3), 0, "Down from nil highlights 0")
        assertEqual(PickerKeyboardNavigator.moveNext(current: 2, itemCount: 3), 0, "Down from last wraps to 0")
        assertEqual(PickerKeyboardNavigator.movePrevious(current: nil, itemCount: 3), 2, "Up from nil highlights last")
        assertEqual(PickerKeyboardNavigator.movePrevious(current: 0, itemCount: 3), 2, "Up from 0 wraps to last")
        assertEqual(PickerKeyboardNavigator.clampAfterListChange(current: 5, itemCount: 2), 1, "Clamp trims stale index to new bounds")
        assertNil(PickerKeyboardNavigator.clampAfterListChange(current: nil, itemCount: 2), "Clamp preserves nil (no spurious highlight)")
        assertNil(PickerKeyboardNavigator.clampAfterListChange(current: 0, itemCount: 0), "Clamp returns nil when list becomes empty")

        print("✅ ChatKeyboardShortcutPolicyTests passed all assertions.")
    }
}
