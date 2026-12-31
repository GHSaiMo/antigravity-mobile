import Foundation

/// Three-way composer voice dictation mode, decoupled from Real-Time Voice Calls (`enableVoiceMode`).
/// - `off`: Default zero-intrusion composer (dictation can still be invoked via Shortcuts `action=dictate`).
/// - `holdBar`: Left mic/keyboard toggle + full-width Hold-to-Talk bar (WeChat style, slide up to cancel).
/// - `alwaysMic`: Typing-only text box + always-visible mic button (Telegram style: release to send, slide up to lock, slide left to delete).
public nonisolated enum VoiceDictationMode: String, CaseIterable, Identifiable, Equatable, Sendable {
    case off = "off"
    case holdBar = "hold_bar"
    case alwaysMic = "always_mic"

    public var id: String { rawValue }
}

/// Locked 2D drag axis for the Telegram-style always-visible microphone hold gesture.
public nonisolated enum AlwaysMicDragAxis: Equatable, Sendable {
    case none
    case verticalLock
    case horizontalDelete
}

/// Result of evaluating a touch drag vector relative to the initial touch-down point.
public nonisolated struct AlwaysMicGestureEvaluation: Equatable, Sendable {
    public let axis: AlwaysMicDragAxis
    /// Visual horizontal offset in points (negative when sliding left in LTR; positive when sliding right in RTL).
    public let dragOffsetX: Double
    /// Visual vertical offset in points (negative when sliding upward toward the lock indicator).
    public let dragOffsetY: Double
    /// True once the upward slide crosses `lockTriggerDistance` along the vertical axis.
    public let shouldLock: Bool
    /// True while the inward horizontal slide is inside the delete zone (fixed physical threshold with hysteresis).
    public let shouldDelete: Bool

    public init(
        axis: AlwaysMicDragAxis,
        dragOffsetX: Double,
        dragOffsetY: Double,
        shouldLock: Bool,
        shouldDelete: Bool
    ) {
        self.axis = axis
        self.dragOffsetX = dragOffsetX
        self.dragOffsetY = dragOffsetY
        self.shouldLock = shouldLock
        self.shouldDelete = shouldDelete
    }
}

/// Outcome resolved when a touch on the always-visible microphone button ends or is cancelled.
public nonisolated enum AlwaysMicReleaseAction: Equatable, Sendable {
    /// Recording is already locked hands-free; lifting the finger keeps recording active.
    case keepLocked
    /// Quick tap released before hold started; start hands-free locked dictation immediately.
    case startLocked
    /// Slightly slower tap released right after hold started (without sliding or recognized speech);
    /// smoothly promote the live session into locked hands-free dictation instead of flashing/sending.
    case promoteToLocked
    /// Normal hold-to-talk released in place; finalize and auto-send.
    case autoSend
    /// Slide-to-delete triggered or system interruption cancelled an unlocked hold.
    case cancel
    /// Touch moved away before starting or was cancelled before recording began.
    case ignore
}

/// Pure, UIKit-free policy governing voice dictation settings migration and Telegram-style 2D gesture thresholds.
public nonisolated enum VoiceDictationGesturePolicy {
    /// Hold duration before live capture begins (fast enough to avoid clipping the first syllable).
    /// Taps released before this threshold start hands-free locked dictation directly.
    public static let shortTapGuardSeconds: TimeInterval = 0.14

    /// Upper bound for a single tap without drag or recognized speech to smoothly promote a just-started
    /// hold session into locked hands-free dictation rather than cancelling or flashing.
    public static let tapToLockMaxDuration: TimeInterval = 0.26

    /// Movement threshold before locking onto either the vertical-lock or horizontal-delete axis.
    public static let axisCommitThreshold: Double = 14.0

    /// Upward drag distance (pt) to lock hands-free recording.
    public static let lockTriggerDistance: Double = 56.0

    /// Fixed physical inward drag distance (pt) to enter the delete state on BOTH iPhone and wide iPad composers.
    public static let deleteTriggerDistance: Double = 96.0

    /// Hysteresis release threshold (pt) to exit delete state cleanly without flicker.
    public static let deleteReleaseHysteresis: Double = 80.0

    /// Visual clamping limits for live drag feedback.
    public static let maxVisualHorizontalDrag: Double = 116.0
    public static let maxVisualVerticalDrag: Double = 72.0

    /// Resolves the persisted 3-way dictation mode with seamless legacy migration from `enableVoiceMode` + `enableWeChatHoldToTalk`.
    public static func resolveMigratedMode(
        savedRawValue: String?,
        legacyEnableVoiceMode: Bool,
        legacyEnableWeChatHoldToTalk: Bool
    ) -> VoiceDictationMode {
        if let raw = savedRawValue?.trimmingCharacters(in: .whitespacesAndNewlines),
           !raw.isEmpty,
           let parsed = VoiceDictationMode(rawValue: raw) {
            return parsed
        }
        guard legacyEnableVoiceMode else {
            return .off
        }
        return legacyEnableWeChatHoldToTalk ? .holdBar : .alwaysMic
    }

    /// Evaluates a touch drag vector `(dx, dy)` in screen coordinates (positive X = right, positive Y = down)
    /// into a locked 2D axis, clamped visual offsets, and lock/delete triggers.
    /// Automatically mirrors horizontal delete direction for RTL layouts (`isRTL == true`).
    public static func evaluateDrag(
        dx: Double,
        dy: Double,
        currentAxis: AlwaysMicDragAxis,
        isCurrentlyDeleting: Bool,
        isRTL: Bool
    ) -> AlwaysMicGestureEvaluation {
        // Inward horizontal distance toward the center of the composer (left in LTR, right in RTL).
        let inwardX = isRTL ? dx : -dx
        // Upward vertical distance toward the floating lock badge.
        let upwardY = -dy

        var nextAxis = currentAxis
        if nextAxis == .none {
            let positiveInward = max(0, inwardX)
            let positiveUpward = max(0, upwardY)
            if positiveUpward >= axisCommitThreshold && positiveUpward >= positiveInward {
                nextAxis = .verticalLock
            } else if positiveInward >= axisCommitThreshold && positiveInward > positiveUpward {
                nextAxis = .horizontalDelete
            }
        }

        switch nextAxis {
        case .verticalLock:
            let clampedUp = min(maxVisualVerticalDrag, max(0, upwardY))
            return AlwaysMicGestureEvaluation(
                axis: .verticalLock,
                dragOffsetX: 0,
                dragOffsetY: -clampedUp,
                shouldLock: upwardY >= lockTriggerDistance,
                shouldDelete: false
            )

        case .horizontalDelete:
            let clampedInward = min(maxVisualHorizontalDrag, max(0, inwardX))
            let visualX = isRTL ? clampedInward : -clampedInward
            let deleteActive: Bool = isCurrentlyDeleting
                ? (inwardX >= deleteReleaseHysteresis)
                : (inwardX >= deleteTriggerDistance)
            return AlwaysMicGestureEvaluation(
                axis: .horizontalDelete,
                dragOffsetX: visualX,
                dragOffsetY: 0,
                shouldLock: false,
                shouldDelete: deleteActive
            )

        case .none:
            let clampedUp = min(axisCommitThreshold, max(0, upwardY))
            let clampedInward = min(axisCommitThreshold, max(0, inwardX))
            let visualX = isRTL ? clampedInward : -clampedInward
            return AlwaysMicGestureEvaluation(
                axis: .none,
                dragOffsetX: visualX,
                dragOffsetY: -clampedUp,
                shouldLock: false,
                shouldDelete: false
            )
        }
    }

    /// Resolves what should happen when a touch on the always-visible microphone ends or is cancelled.
    public static func resolveReleaseAction(
        wasLocked: Bool,
        wasHolding: Bool,
        wasMovedBeforeTrigger: Bool,
        cancelledBySystem: Bool,
        isDeleting: Bool,
        dragAxis: AlwaysMicDragAxis,
        holdDuration: TimeInterval,
        travelDistance: Double,
        didRecognizeSpeech: Bool
    ) -> AlwaysMicReleaseAction {
        if wasLocked {
            return .keepLocked
        }
        if cancelledBySystem {
            return wasHolding ? .cancel : .ignore
        }
        if !wasHolding {
            return wasMovedBeforeTrigger ? .ignore : .startLocked
        }
        if isDeleting {
            return .cancel
        }
        if dragAxis == .none
            && holdDuration <= tapToLockMaxDuration
            && travelDistance <= axisCommitThreshold
            && !didRecognizeSpeech {
            return .promoteToLocked
        }
        return .autoSend
    }
}
