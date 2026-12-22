// From the repo root:
// swiftc -parse-as-library ios/Multigravity/Services/NotificationPresentationPolicy.swift ios/Tests/NotificationPresentationPolicyTests.swift -o /tmp/notification-presentation-policy-tests && /tmp/notification-presentation-policy-tests && rm -f /tmp/notification-presentation-policy-tests

import Foundation

@main
enum NotificationPresentationPolicyTests {
    static func main() {
        testSuppressesOnlyWhenActivelyViewingSameConversation()
        testNeverSuppressesWhenInactiveOrBackground()
        testNeverSuppressesWithBlockingModalOrDifferentTargets()
        testNeverSuppressesWhenCascadeIdEmptyOrNil()
        print("NotificationPresentationPolicyTests passed")
    }

    private static func testSuppressesOnlyWhenActivelyViewingSameConversation() {
        precondition(
            NotificationPresentationPolicy.shouldSuppressForegroundBanner(
                isAppActive: true,
                sameGateway: true,
                cascadeId: "casc-123",
                activeViewingCascadeId: "casc-123",
                hasBlockingModalPresented: false
            ),
            "expected suppression while actively viewing the exact same conversation"
        )
    }

    private static func testNeverSuppressesWhenInactiveOrBackground() {
        precondition(
            !NotificationPresentationPolicy.shouldSuppressForegroundBanner(
                isAppActive: false,
                sameGateway: true,
                cascadeId: "casc-123",
                activeViewingCascadeId: "casc-123",
                hasBlockingModalPresented: false
            ),
            "must NOT suppress banner when app is inactive/locked/background even if activeViewingCascadeId matches"
        )
    }

    private static func testNeverSuppressesWithBlockingModalOrDifferentTargets() {
        precondition(
            !NotificationPresentationPolicy.shouldSuppressForegroundBanner(
                isAppActive: true,
                sameGateway: true,
                cascadeId: "casc-123",
                activeViewingCascadeId: "casc-123",
                hasBlockingModalPresented: true
            ),
            "must NOT suppress banner when a blocking modal covers the chat"
        )
        precondition(
            !NotificationPresentationPolicy.shouldSuppressForegroundBanner(
                isAppActive: true,
                sameGateway: false,
                cascadeId: "casc-123",
                activeViewingCascadeId: "casc-123",
                hasBlockingModalPresented: false
            ),
            "must NOT suppress banner for a different gateway"
        )
        precondition(
            !NotificationPresentationPolicy.shouldSuppressForegroundBanner(
                isAppActive: true,
                sameGateway: true,
                cascadeId: "casc-123",
                activeViewingCascadeId: "casc-999",
                hasBlockingModalPresented: false
            ),
            "must NOT suppress banner for a different conversation"
        )
    }

    private static func testNeverSuppressesWhenCascadeIdEmptyOrNil() {
        precondition(
            !NotificationPresentationPolicy.shouldSuppressForegroundBanner(
                isAppActive: true,
                sameGateway: true,
                cascadeId: nil,
                activeViewingCascadeId: nil,
                hasBlockingModalPresented: false
            ),
            "must NOT suppress banner when cascadeId is nil"
        )
        precondition(
            !NotificationPresentationPolicy.shouldSuppressForegroundBanner(
                isAppActive: true,
                sameGateway: true,
                cascadeId: "   ",
                activeViewingCascadeId: "   ",
                hasBlockingModalPresented: false
            ),
            "must NOT suppress banner when cascadeId is whitespace"
        )
    }
}
