// From the repo root:
// swiftc -parse-as-library ios/Multigravity/Services/PushPermissionSyncPolicy.swift ios/Tests/PushPermissionSyncPolicyTests.swift -o /tmp/push-permission-sync-policy-tests && /tmp/push-permission-sync-policy-tests && rm -f /tmp/push-permission-sync-policy-tests

import Foundation

@main
enum PushPermissionSyncPolicyTests {
    static func main() {
        testEffectiveNotificationsTruthTable()
        testEffectiveLiveActivitiesTruthTable()
        testNotificationStatusChangeSyncTriggers()
        testLiveActivityAuthChangeSyncTriggers()
        testLiveActivitySystemSettingsPromptGating()
        testTokenSignatureInvalidationAfterPreferencesSync()
        print("PushPermissionSyncPolicyTests passed")
    }

    private static func testEffectiveNotificationsTruthTable() {
        let allStatuses: [SystemNotificationAuthorization] = [
            .notDetermined,
            .denied,
            .authorized,
            .provisional,
            .ephemeral,
        ]
        for status in allStatuses {
            let expectedWhenPrefOn = (status != .denied)
            precondition(
                PushPermissionSyncPolicy.effectiveNotificationsEnabled(
                    userPreference: true,
                    systemStatus: status
                ) == expectedWhenPrefOn,
                "unexpected effectiveNotificationsEnabled(true, \(status))"
            )
            precondition(
                !PushPermissionSyncPolicy.effectiveNotificationsEnabled(
                    userPreference: false,
                    systemStatus: status
                ),
                "userPreference=false must always yield false regardless of \(status)"
            )
        }
    }

    private static func testEffectiveLiveActivitiesTruthTable() {
        // Cold-start nil must be treated as non-denied so we never falsely report false to gateway.
        precondition(
            PushPermissionSyncPolicy.effectiveLiveActivitiesEnabled(userPreference: true, systemEnabled: nil),
            "nil systemEnabled with userPreference=true must remain true (cold-start safe)"
        )
        precondition(
            PushPermissionSyncPolicy.effectiveLiveActivitiesEnabled(userPreference: true, systemEnabled: true),
            "true systemEnabled with userPreference=true must be true"
        )
        precondition(
            !PushPermissionSyncPolicy.effectiveLiveActivitiesEnabled(userPreference: true, systemEnabled: false),
            "false systemEnabled must override userPreference=true to false"
        )
        for state: Bool? in [nil, true, false] {
            precondition(
                !PushPermissionSyncPolicy.effectiveLiveActivitiesEnabled(userPreference: false, systemEnabled: state),
                "userPreference=false must always yield false regardless of \(String(describing: state))"
            )
        }
    }

    private static func testNotificationStatusChangeSyncTriggers() {
        // Cold-start .notDetermined -> .denied MUST sync when userPreference == true.
        precondition(
            PushPermissionSyncPolicy.shouldSyncOnNotificationStatusChange(
                previous: .notDetermined,
                current: .denied,
                userPreference: true
            ),
            "expected sync on cold-start .notDetermined -> .denied"
        )
        // Cold-start .notDetermined -> .authorized/.provisional/.ephemeral must NOT trigger redundant sync.
        for nonDenied: SystemNotificationAuthorization in [.authorized, .provisional, .ephemeral, .notDetermined] {
            precondition(
                !PushPermissionSyncPolicy.shouldSyncOnNotificationStatusChange(
                    previous: .notDetermined,
                    current: nonDenied,
                    userPreference: true
                ),
                "must NOT trigger redundant sync on .notDetermined -> \(nonDenied)"
            )
        }
        // Runtime flips authorized/provisional/ephemeral <-> denied MUST sync when userPreference == true.
        for granted: SystemNotificationAuthorization in [.authorized, .provisional, .ephemeral] {
            precondition(
                PushPermissionSyncPolicy.shouldSyncOnNotificationStatusChange(
                    previous: granted,
                    current: .denied,
                    userPreference: true
                ),
                "expected sync on \(granted) -> .denied"
            )
            precondition(
                PushPermissionSyncPolicy.shouldSyncOnNotificationStatusChange(
                    previous: .denied,
                    current: granted,
                    userPreference: true
                ),
                "expected sync on .denied -> \(granted)"
            )
        }
        // Same-state transitions must NOT sync.
        precondition(
            !PushPermissionSyncPolicy.shouldSyncOnNotificationStatusChange(
                previous: .denied,
                current: .denied,
                userPreference: true
            ),
            "must NOT sync on .denied -> .denied"
        )
        precondition(
            !PushPermissionSyncPolicy.shouldSyncOnNotificationStatusChange(
                previous: .authorized,
                current: .provisional,
                userPreference: true
            ),
            "must NOT sync on .authorized -> .provisional"
        )
        // When userPreference == false, effective flag stays false across every transition -> never sync.
        let statuses: [SystemNotificationAuthorization] = [.notDetermined, .denied, .authorized, .provisional, .ephemeral]
        for prev in statuses {
            for curr in statuses {
                precondition(
                    !PushPermissionSyncPolicy.shouldSyncOnNotificationStatusChange(
                        previous: prev,
                        current: curr,
                        userPreference: false
                    ),
                    "must NOT sync when userPreference=false (\(prev) -> \(curr))"
                )
            }
        }
    }

    private static func testLiveActivityAuthChangeSyncTriggers() {
        // Cold-start nil -> false MUST sync when userPreference == true; nil -> true must NOT.
        precondition(
            PushPermissionSyncPolicy.shouldSyncOnLiveActivityAuthChange(
                previous: nil,
                current: false,
                userPreference: true
            ),
            "expected sync on cold-start nil -> false"
        )
        precondition(
            !PushPermissionSyncPolicy.shouldSyncOnLiveActivityAuthChange(
                previous: nil,
                current: true,
                userPreference: true
            ),
            "must NOT trigger redundant sync on cold-start nil -> true"
        )
        // Runtime true <-> false MUST sync when userPreference == true.
        precondition(
            PushPermissionSyncPolicy.shouldSyncOnLiveActivityAuthChange(
                previous: true,
                current: false,
                userPreference: true
            ),
            "expected sync on true -> false"
        )
        precondition(
            PushPermissionSyncPolicy.shouldSyncOnLiveActivityAuthChange(
                previous: false,
                current: true,
                userPreference: true
            ),
            "expected sync on false -> true"
        )
        // Same-state transitions must NOT sync.
        precondition(
            !PushPermissionSyncPolicy.shouldSyncOnLiveActivityAuthChange(
                previous: true,
                current: true,
                userPreference: true
            ),
            "must NOT sync on true -> true"
        )
        precondition(
            !PushPermissionSyncPolicy.shouldSyncOnLiveActivityAuthChange(
                previous: false,
                current: false,
                userPreference: true
            ),
            "must NOT sync on false -> false"
        )
        // When userPreference == false, effective flag stays false -> never sync.
        for prev: Bool? in [nil, true, false] {
            for curr in [true, false] {
                precondition(
                    !PushPermissionSyncPolicy.shouldSyncOnLiveActivityAuthChange(
                        previous: prev,
                        current: curr,
                        userPreference: false
                    ),
                    "must NOT sync when userPreference=false (\(String(describing: prev)) -> \(curr))"
                )
            }
        }
    }

    private static func testLiveActivitySystemSettingsPromptGating() {
        // Only prompt when NOT in Demo Mode and systemEnabled is explicitly false.
        precondition(
            PushPermissionSyncPolicy.shouldShowLiveActivitySystemSettingsPrompt(
                isDemoMode: false,
                systemEnabled: false
            ),
            "expected prompt when non-demo and systemEnabled == false"
        )
        precondition(
            !PushPermissionSyncPolicy.shouldShowLiveActivitySystemSettingsPrompt(
                isDemoMode: false,
                systemEnabled: nil
            ),
            "must NOT prompt before initial hydration (nil)"
        )
        precondition(
            !PushPermissionSyncPolicy.shouldShowLiveActivitySystemSettingsPrompt(
                isDemoMode: false,
                systemEnabled: true
            ),
            "must NOT prompt when systemEnabled == true"
        )
        for state: Bool? in [nil, true, false] {
            precondition(
                !PushPermissionSyncPolicy.shouldShowLiveActivitySystemSettingsPrompt(
                    isDemoMode: true,
                    systemEnabled: state
                ),
                "must NEVER prompt in Demo Mode regardless of \(String(describing: state))"
            )
        }
    }

    private static func testTokenSignatureInvalidationAfterPreferencesSync() {
        precondition(
            PushPermissionSyncPolicy.shouldInvalidateTokenSignaturesAfterPreferencesSync(
                previousPreferencesSignature: nil,
                newPreferencesSignature: "p1|preferences|false|true"
            ),
            "initial preferences sync must invalidate any stale token signatures"
        )
        precondition(
            PushPermissionSyncPolicy.shouldInvalidateTokenSignaturesAfterPreferencesSync(
                previousPreferencesSignature: "p1|preferences|true|true",
                newPreferencesSignature: "p1|preferences|true|false"
            ),
            "changed preferences signature must invalidate alert/start token signatures"
        )
        precondition(
            !PushPermissionSyncPolicy.shouldInvalidateTokenSignaturesAfterPreferencesSync(
                previousPreferencesSignature: "p1|preferences|true|false",
                newPreferencesSignature: "p1|preferences|true|false"
            ),
            "identical preferences signature should not churn cached token signatures"
        )
    }
}
