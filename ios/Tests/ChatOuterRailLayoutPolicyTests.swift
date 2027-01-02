import Foundation

@main
struct ChatOuterRailLayoutPolicyTests {
    static func assertEqual<T: Equatable>(_ actual: T, _ expected: T, _ label: String) {
        guard actual == expected else {
            fputs("FAIL [\(label)]: expected \(expected), got \(actual)\n", stderr)
            exit(1)
        }
    }

    static func main() {
        // 1. Standard iPhone (no vertical toolbar rail, compact horizontal size class)
        let standardPhone = ChatOuterRailLayoutPolicy.resolve(
            hasVerticalToolbarEdge: false,
            isRegularHorizontalSizeClass: false
        )
        assertEqual(standardPhone, .standard, "standard iPhone uses standard metrics")
        assertEqual(standardPhone.isCompactOuterRail, false, "standard iPhone not compact")
        assertEqual(standardPhone.agentMarkdownWidthDeduction, 88, "standard deduction preserves legacy 88pt")
        assertEqual(standardPhone.agentMarkdownWidth(for: 393), 305, "standard iPhone 393pt markdown width")

        // 2. iPhone Duo folded outer display (vertical toolbar rail active + compact horizontal size class)
        let duoOuter = ChatOuterRailLayoutPolicy.resolve(
            hasVerticalToolbarEdge: true,
            isRegularHorizontalSizeClass: false
        )
        assertEqual(duoOuter, .compactOuterRail, "Duo outer display activates compact outer-rail metrics")
        assertEqual(duoOuter.isCompactOuterRail, true, "Duo outer isCompactOuterRail")
        assertEqual(duoOuter.messageRowHorizontalPadding, 8, "Duo outer row horizontal padding")
        assertEqual(duoOuter.agentBubbleInnerHorizontalPadding, 10, "Duo outer agent bubble inner padding")
        assertEqual(duoOuter.agentBubbleTrailingSpacerMin, 0, "Duo outer removes redundant agent trailing spacer")
        assertEqual(duoOuter.agentBubbleRowSpacing, 0, "Duo outer removes redundant agent row spacing")
        assertEqual(duoOuter.userBubbleLeadingSpacerMin, 20, "Duo outer tightens user bubble leading spacer")
        assertEqual(duoOuter.userBubbleInnerHorizontalPadding, 12, "Duo outer tightens user bubble inner padding")
        assertEqual(duoOuter.errorCardTrailingSpacerMin, 0, "Duo outer removes redundant error card spacer")
        assertEqual(duoOuter.classicInputHorizontalPadding, 8, "Duo outer aligns classic input padding")
        assertEqual(duoOuter.floatingInputHorizontalPadding, 8, "Duo outer aligns floating input padding")
        assertEqual(duoOuter.bannerHorizontalPadding, 8, "Duo outer aligns banner padding")
        assertEqual(duoOuter.agentMarkdownWidthDeduction, 36, "Duo outer deduction is 36pt (+52pt net gain)")
        assertEqual(duoOuter.agentMarkdownWidth(for: 382), 346, "Duo outer 382pt viewport expands 294 -> 346pt")

        // 3. Regular horizontal size class (iPhone Duo unfolded / iPad split) stays standard even if rail reported
        let regularWide = ChatOuterRailLayoutPolicy.resolve(
            hasVerticalToolbarEdge: true,
            isRegularHorizontalSizeClass: true
        )
        assertEqual(regularWide, .standard, "regular width never compacts even with vertical rail")

        // 4. Share image export always uses standard comfortable margins
        let shareExport = ChatOuterRailLayoutPolicy.resolve(
            hasVerticalToolbarEdge: true,
            isRegularHorizontalSizeClass: false,
            isShareExport: true
        )
        assertEqual(shareExport, .standard, "share card export always uses standard metrics")

        // 5. Minimum markdown width floor is preserved on ultra-narrow viewports
        assertEqual(duoOuter.agentMarkdownWidth(for: 180), 200, "compact floor remains 200pt")
        assertEqual(standardPhone.agentMarkdownWidth(for: 220), 200, "standard floor remains 200pt")

        print("✅ ChatOuterRailLayoutPolicyTests passed (5 test groups).")
    }
}
