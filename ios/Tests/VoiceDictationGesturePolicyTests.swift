// From the repo root:
// swiftc -parse-as-library ios/Multigravity/Services/VoiceDictationGesturePolicy.swift ios/Tests/VoiceDictationGesturePolicyTests.swift -o /tmp/mgy-voice-dictation-policy-tests && /tmp/mgy-voice-dictation-policy-tests && rm -f /tmp/mgy-voice-dictation-policy-tests

import Foundation

private func assertEqual<T: Equatable>(_ actual: T, _ expected: T, _ message: String, line: UInt = #line) {
    if actual != expected {
        fputs("FAIL (line \(line)): \(message)\n  actual:   \(actual)\n  expected: \(expected)\n", stderr)
        exit(1)
    }
}

private func assertTrue(_ cond: Bool, _ message: String, line: UInt = #line) {
    if !cond {
        fputs("FAIL (line \(line)): \(message)\n", stderr)
        exit(1)
    }
}

@main
enum VoiceDictationGesturePolicyTests {
    static func main() {
        testLegacyMigration()
        testVerticalLockAxisAndTrigger()
        testHorizontalDeleteFixedThresholdAndHysteresis()
        testDiagonalAxisIsolation()
        testRTLHorizontalMirroring()
        testTapToLockAndHoldReleaseResolution()
        print("VoiceDictationGesturePolicyTests passed")
    }

    private static func testLegacyMigration() {
        assertEqual(
            VoiceDictationGesturePolicy.resolveMigratedMode(
                savedRawValue: nil,
                legacyEnableVoiceMode: false,
                legacyEnableWeChatHoldToTalk: true
            ),
            .off,
            "fresh install with voice mode off should stay off (zero UI intrusion)"
        )
        assertEqual(
            VoiceDictationGesturePolicy.resolveMigratedMode(
                savedRawValue: nil,
                legacyEnableVoiceMode: true,
                legacyEnableWeChatHoldToTalk: true
            ),
            .holdBar,
            "legacy voice mode + hold-to-talk bar should migrate seamlessly to holdBar"
        )
        assertEqual(
            VoiceDictationGesturePolicy.resolveMigratedMode(
                savedRawValue: nil,
                legacyEnableVoiceMode: true,
                legacyEnableWeChatHoldToTalk: false
            ),
            .alwaysMic,
            "legacy voice mode with hold-to-talk bar disabled should migrate to alwaysMic"
        )
        assertEqual(
            VoiceDictationGesturePolicy.resolveMigratedMode(
                savedRawValue: "always_mic",
                legacyEnableVoiceMode: false,
                legacyEnableWeChatHoldToTalk: true
            ),
            .alwaysMic,
            "explicit saved mode must be decoupled from enableVoiceMode"
        )
        assertEqual(
            VoiceDictationGesturePolicy.resolveMigratedMode(
                savedRawValue: "off",
                legacyEnableVoiceMode: true,
                legacyEnableWeChatHoldToTalk: true
            ),
            .off,
            "explicit off mode must stay off even when Real-Time Voice Mode is enabled"
        )
    }

    private static func testVerticalLockAxisAndTrigger() {
        let small = VoiceDictationGesturePolicy.evaluateDrag(
            dx: -4, dy: -10, currentAxis: .none, isCurrentlyDeleting: false, isRTL: false
        )
        assertEqual(small.axis, .none, "small movement below 14pt should not lock axis yet")
        assertTrue(!small.shouldLock && !small.shouldDelete, "small movement must not trigger lock or delete")

        let commit = VoiceDictationGesturePolicy.evaluateDrag(
            dx: -5, dy: -22, currentAxis: .none, isCurrentlyDeleting: false, isRTL: false
        )
        assertEqual(commit.axis, .verticalLock, "upward drag >= 14pt should commit verticalLock axis")
        assertTrue(!commit.shouldLock, "22pt upward drag should not trigger lock yet")
        assertEqual(commit.dragOffsetX, 0, "verticalLock axis must zero horizontal drag offset")

        let locked = VoiceDictationGesturePolicy.evaluateDrag(
            dx: -120, dy: -56, currentAxis: .verticalLock, isCurrentlyDeleting: false, isRTL: false
        )
        assertEqual(locked.axis, .verticalLock, "committed vertical axis must not jump to horizontalDelete on diagonal drift")
        assertTrue(locked.shouldLock, "56pt upward drag must trigger lock")
        assertTrue(!locked.shouldDelete, "vertical axis must never trigger delete")
    }

    private static func testHorizontalDeleteFixedThresholdAndHysteresis() {
        let commit = VoiceDictationGesturePolicy.evaluateDrag(
            dx: -24, dy: -6, currentAxis: .none, isCurrentlyDeleting: false, isRTL: false
        )
        assertEqual(commit.axis, .horizontalDelete, "leftward drag >= 14pt in LTR should commit horizontalDelete axis")
        assertTrue(!commit.shouldDelete, "24pt leftward drag should not trigger delete yet")

        let justShort = VoiceDictationGesturePolicy.evaluateDrag(
            dx: -95, dy: -80, currentAxis: .horizontalDelete, isCurrentlyDeleting: false, isRTL: false
        )
        assertTrue(!justShort.shouldDelete, "95pt leftward drag is just under fixed 96pt delete threshold")
        assertTrue(!justShort.shouldLock, "horizontal axis must never trigger vertical lock")

        let trigger = VoiceDictationGesturePolicy.evaluateDrag(
            dx: -96, dy: 0, currentAxis: .horizontalDelete, isCurrentlyDeleting: false, isRTL: false
        )
        assertTrue(trigger.shouldDelete, "fixed 96pt physical leftward drag must trigger delete on iPhone and iPad alike")

        let holdHysteresis = VoiceDictationGesturePolicy.evaluateDrag(
            dx: -84, dy: 0, currentAxis: .horizontalDelete, isCurrentlyDeleting: true, isRTL: false
        )
        assertTrue(holdHysteresis.shouldDelete, "sliding slightly back to 84pt should remain in delete state via 80pt hysteresis")

        let exitHysteresis = VoiceDictationGesturePolicy.evaluateDrag(
            dx: -79, dy: 0, currentAxis: .horizontalDelete, isCurrentlyDeleting: true, isRTL: false
        )
        assertTrue(!exitHysteresis.shouldDelete, "sliding back below 80pt hysteresis should exit delete state")
    }

    private static func testDiagonalAxisIsolation() {
        let rightOutward = VoiceDictationGesturePolicy.evaluateDrag(
            dx: 40, dy: 20, currentAxis: .none, isCurrentlyDeleting: false, isRTL: false
        )
        assertEqual(rightOutward.axis, .none, "outward right/down drag in LTR should stay uncommitted")
        assertTrue(!rightOutward.shouldLock && !rightOutward.shouldDelete, "outward drag must trigger nothing")
    }

    private static func testRTLHorizontalMirroring() {
        let rtlLeft = VoiceDictationGesturePolicy.evaluateDrag(
            dx: -110, dy: 0, currentAxis: .none, isCurrentlyDeleting: false, isRTL: true
        )
        assertEqual(rtlLeft.axis, .none, "leftward outward drag in RTL must not commit delete")
        assertTrue(!rtlLeft.shouldDelete, "leftward drag in RTL must not trigger delete")

        let rtlRight = VoiceDictationGesturePolicy.evaluateDrag(
            dx: 96, dy: 0, currentAxis: .none, isCurrentlyDeleting: false, isRTL: true
        )
        assertEqual(rtlRight.axis, .horizontalDelete, "rightward inward drag in RTL should commit horizontalDelete")
        assertTrue(rtlRight.shouldDelete, "96pt rightward inward drag in RTL should trigger delete")
        assertTrue(rtlRight.dragOffsetX > 0, "RTL visual horizontal drag offset should be positive")
    }

    private static func testTapToLockAndHoldReleaseResolution() {
        // 1. Quick single tap (< 140ms) starts locked recording directly without auto-sending.
        assertEqual(
            VoiceDictationGesturePolicy.resolveReleaseAction(
                wasLocked: false,
                wasHolding: false,
                wasMovedBeforeTrigger: false,
                cancelledBySystem: false,
                isDeleting: false,
                dragAxis: .none,
                holdDuration: 0.08,
                travelDistance: 2,
                didRecognizeSpeech: false
            ),
            .startLocked,
            "quick single tap without drag must start locked hands-free recording"
        )

        // 2. Slightly slower tap (140ms..260ms) that already started hold capture but has no drag or speech
        //    smoothly promotes to locked hands-free recording instead of flashing/cancelling.
        assertEqual(
            VoiceDictationGesturePolicy.resolveReleaseAction(
                wasLocked: false,
                wasHolding: true,
                wasMovedBeforeTrigger: false,
                cancelledBySystem: false,
                isDeleting: false,
                dragAxis: .none,
                holdDuration: 0.20,
                travelDistance: 4,
                didRecognizeSpeech: false
            ),
            .promoteToLocked,
            "slow tap (<= 260ms) without movement or recognized speech must promote into locked recording"
        )

        // 3. Even inside 260ms, if speech was already recognized, release in place still auto-sends.
        assertEqual(
            VoiceDictationGesturePolicy.resolveReleaseAction(
                wasLocked: false,
                wasHolding: true,
                wasMovedBeforeTrigger: false,
                cancelledBySystem: false,
                isDeleting: false,
                dragAxis: .none,
                holdDuration: 0.22,
                travelDistance: 2,
                didRecognizeSpeech: true
            ),
            .autoSend,
            "hold release after speech is already recognized should auto-send"
        )

        // 4. Normal hold (> 260ms) released in place auto-sends.
        assertEqual(
            VoiceDictationGesturePolicy.resolveReleaseAction(
                wasLocked: false,
                wasHolding: true,
                wasMovedBeforeTrigger: false,
                cancelledBySystem: false,
                isDeleting: false,
                dragAxis: .none,
                holdDuration: 1.1,
                travelDistance: 3,
                didRecognizeSpeech: false
            ),
            .autoSend,
            "normal hold released in place must auto-send"
        )

        // 5. Already locked stays locked on finger lift.
        assertEqual(
            VoiceDictationGesturePolicy.resolveReleaseAction(
                wasLocked: true,
                wasHolding: true,
                wasMovedBeforeTrigger: false,
                cancelledBySystem: false,
                isDeleting: false,
                dragAxis: .verticalLock,
                holdDuration: 0.35,
                travelDistance: 64,
                didRecognizeSpeech: false
            ),
            .keepLocked,
            "locked session must remain active when finger lifts"
        )

        // 6. Slide-to-delete cancels regardless of short duration.
        assertEqual(
            VoiceDictationGesturePolicy.resolveReleaseAction(
                wasLocked: false,
                wasHolding: true,
                wasMovedBeforeTrigger: false,
                cancelledBySystem: false,
                isDeleting: true,
                dragAxis: .horizontalDelete,
                holdDuration: 0.20,
                travelDistance: 100,
                didRecognizeSpeech: false
            ),
            .cancel,
            "delete zone release must always cancel"
        )

        // 7. Moving away before hold triggers ignores accidental touch-off.
        assertEqual(
            VoiceDictationGesturePolicy.resolveReleaseAction(
                wasLocked: false,
                wasHolding: false,
                wasMovedBeforeTrigger: true,
                cancelledBySystem: false,
                isDeleting: false,
                dragAxis: .none,
                holdDuration: 0.09,
                travelDistance: 28,
                didRecognizeSpeech: false
            ),
            .ignore,
            "sliding off before hold triggers must be ignored rather than starting locked dictation"
        )

        // 8. System interruption cancels active unlocked hold and ignores uncommitted touch.
        assertEqual(
            VoiceDictationGesturePolicy.resolveReleaseAction(
                wasLocked: false,
                wasHolding: true,
                wasMovedBeforeTrigger: false,
                cancelledBySystem: true,
                isDeleting: false,
                dragAxis: .none,
                holdDuration: 0.18,
                travelDistance: 0,
                didRecognizeSpeech: false
            ),
            .cancel,
            "system cancellation during unlocked hold must cancel"
        )
        assertEqual(
            VoiceDictationGesturePolicy.resolveReleaseAction(
                wasLocked: false,
                wasHolding: false,
                wasMovedBeforeTrigger: false,
                cancelledBySystem: true,
                isDeleting: false,
                dragAxis: .none,
                holdDuration: 0.05,
                travelDistance: 0,
                didRecognizeSpeech: false
            ),
            .ignore,
            "system cancellation before hold triggers must be ignored"
        )
    }
}
