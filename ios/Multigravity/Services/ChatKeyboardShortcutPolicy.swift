import Foundation

public enum ChatComposerHardwareKey: Equatable, Sendable {
    case returnKey
    case tab
    case upArrow
    case downArrow
    case escape
    case other
}

public enum ChatComposerKeyAction: Equatable, Sendable {
    case sendDefault
    case sendAlternate
    case pickerMovePrev
    case pickerMoveNext
    case pickerConfirm
    case pickerDismiss
    case consumeNoop
}

/// Pure hardware-keyboard policy for iOS/iPadOS chat composers (`DraftAwareUITextView`),
/// floating `/` & `@` pickers, and `Ctrl`/`Cmd + Return` (+ `Shift` alternate) send shortcuts.
/// Kept free of UIKit/SwiftUI dependencies so every branch, IME grace window, repeat guard,
/// and wrap-around rule is verified by fast standalone Swift regression tests.
public enum ChatKeyboardShortcutPolicy {
    /// Post-IME marked-text commit grace window (seconds), aligned with Android's 80ms window.
    public static let compositionGraceWindowSeconds: TimeInterval = 0.08

    public static func isWithinCompositionGraceWindow(
        now: TimeInterval,
        lastMarkedTextEndTime: TimeInterval
    ) -> Bool {
        guard lastMarkedTextEndTime > 0 else { return false }
        let elapsed = now - lastMarkedTextEndTime
        return elapsed >= 0 && elapsed < compositionGraceWindowSeconds
    }

    public static func resolveComposerKey(
        key: ChatComposerHardwareKey,
        isRepeat: Bool,
        hasControl: Bool,
        hasCommand: Bool,
        hasOption: Bool,
        hasShift: Bool,
        isMarkedTextActive: Bool,
        now: TimeInterval,
        lastMarkedTextEndTime: TimeInterval,
        isPickerOpen: Bool,
        pickerItemCount: Int,
        isPickerLoading: Bool,
        canAlternateSend: Bool,
        hasSendableDraft: Bool
    ) -> ChatComposerKeyAction? {
        if isMarkedTextActive {
            return nil
        }

        let hasCtrlOrCmd = hasControl || hasCommand
        let withinGrace = isWithinCompositionGraceWindow(
            now: now,
            lastMarkedTextEndTime: lastMarkedTextEndTime
        )

        // Ctrl/Cmd + Return (and Shift variant for alternate delivery strategy)
        if key == .returnKey && hasCtrlOrCmd && !hasOption {
            if isRepeat || !hasSendableDraft {
                return .consumeNoop
            }
            return (hasShift && canAlternateSend) ? .sendAlternate : .sendDefault
        }

        // Floating `/` or `@` picker keyboard navigation while composer holds focus
        if isPickerOpen && !hasCtrlOrCmd && !hasOption && !hasShift {
            switch key {
            case .upArrow:
                if pickerItemCount > 0 { return .pickerMovePrev }
                return isPickerLoading ? .consumeNoop : nil
            case .downArrow:
                if pickerItemCount > 0 { return .pickerMoveNext }
                return isPickerLoading ? .consumeNoop : nil
            case .tab:
                if isRepeat || withinGrace { return .consumeNoop }
                return pickerItemCount > 0 ? .pickerConfirm : .consumeNoop
            case .returnKey:
                if pickerItemCount > 0 {
                    return (isRepeat || withinGrace) ? .consumeNoop : .pickerConfirm
                }
                if isPickerLoading {
                    return .consumeNoop
                }
                return nil
            case .escape:
                return (isRepeat || withinGrace) ? .consumeNoop : .pickerDismiss
            case .other:
                return nil
            }
        }

        return nil
    }
}

public enum PickerKeyboardNavigator {
    public static func movePrevious(current: Int?, itemCount: Int) -> Int? {
        guard itemCount > 0 else { return nil }
        guard let cur = current, (0..<itemCount).contains(cur) else {
            return itemCount - 1
        }
        return cur <= 0 ? itemCount - 1 : cur - 1
    }

    public static func moveNext(current: Int?, itemCount: Int) -> Int? {
        guard itemCount > 0 else { return nil }
        guard let cur = current, (0..<itemCount).contains(cur) else {
            return 0
        }
        return (cur + 1) % itemCount
    }

    public static func resolvedConfirmIndex(current: Int?, itemCount: Int) -> Int? {
        guard itemCount > 0 else { return nil }
        if let cur = current, (0..<itemCount).contains(cur) {
            return cur
        }
        return 0
    }

    public static func clampAfterListChange(current: Int?, itemCount: Int) -> Int? {
        guard itemCount > 0, let cur = current else { return nil }
        return min(max(0, cur), itemCount - 1)
    }
}
