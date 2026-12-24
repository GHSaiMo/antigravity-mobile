// From the repo root:
// swiftc -parse-as-library ios/ActivityExtension/WidgetLayoutMetrics.swift ios/Tests/WidgetLayoutBudgetTests.swift -o /tmp/mgy-widget-layout-tests && /tmp/mgy-widget-layout-tests && rm -f /tmp/mgy-widget-layout-tests

import CoreGraphics
import Foundation

private func assertEqual<T: Equatable>(_ actual: T, _ expected: T, _ message: String, line: UInt = #line) {
    if actual != expected {
        fputs("FAIL (line \(line)): \(message)\n  actual:   \(actual)\n  expected: \(expected)\n", stderr)
        exit(1)
    }
}

private func assertLessOrEqual(_ actual: CGFloat, _ limit: CGFloat, _ message: String, line: UInt = #line) {
    if actual > limit {
        fputs("FAIL (line \(line)): \(message)\n  required: \(actual) pt > available: \(limit) pt\n", stderr)
        exit(1)
    }
}

@main
enum WidgetLayoutBudgetTests {
    static func main() {
        testQuotaSmallFitsAllDevices()
        testQuotaMediumFitsAllDevices()
        testQuotaLargeFitsAllDevices()
        testQuotaExtraLargeFitsAllIpads()
        testAgentSmallFitsAllDevices()
        testAgentMediumFitsAllDevices()
        testAgentLargeFitsAllDevices()
        testZeroSizeFallsBackToRegular()
        print("WidgetLayoutBudgetTests passed (8/8)")
    }

    private static func conversationRowMinHeight(verticalPadding: CGFloat) -> CGFloat {
        // 12pt semibold title (~14.5pt) + 1.5pt spacing + 10pt medium subtitle (~12pt) = 28pt
        28.0 + verticalPadding * 2.0
    }

    private static func testQuotaSmallFitsAllDevices() {
        let sizes: [(String, CGSize)] = [
            ("iPad mini Small", CGSize(width: 136.5, height: 136.5)),
            ("iPad 10.9 / iPhone SE Small", CGSize(width: 141, height: 141)),
            ("iPad 11 Small", CGSize(width: 155, height: 155)),
            ("iPhone 6.1 Small", CGSize(width: 158, height: 158)),
            ("iPhone Pro Max / iPad Pro 13 Small", CGSize(width: 170, height: 170)),
        ]
        for (label, size) in sizes {
            let spec = QuotaSmallLayoutSpec.resolve(for: size)
            let percentLine = ceil(spec.percentFontSize * 1.2)
            let resetLine = ceil(spec.resetFontSize * 1.24) + spec.resetTopPadding
            let progressRows: CGFloat = 13.0 * 2.0 + spec.progressRowSpacing
            let footer: CGFloat = 11.5
            let total = spec.cardInsets.vertical * 2.0
                + spec.refreshButtonSize
                + spec.topSpacerMin
                + percentLine
                + resetLine
                + spec.midSpacerMin
                + progressRows
                + spec.bottomSpacerMin
                + footer
            assertLessOrEqual(total, size.height, "\(label) QuotaSmall vertical budget")
        }
    }

    private static func testQuotaMediumFitsAllDevices() {
        let sizes: [(String, CGSize)] = [
            ("iPad mini Medium", CGSize(width: 293, height: 136.5)),
            ("iPad 10.9 Medium", CGSize(width: 305.5, height: 141)),
            ("iPhone SE Medium", CGSize(width: 292, height: 141)),
            ("iPad 11 Medium", CGSize(width: 342, height: 155)),
            ("iPhone 6.1 Medium", CGSize(width: 338, height: 158)),
            ("iPhone Pro Max Medium", CGSize(width: 364, height: 170)),
            ("iPad Pro 13 Medium", CGSize(width: 378.5, height: 170)),
        ]
        for (label, size) in sizes {
            let spec = QuotaMediumLayoutSpec.resolve(for: size)
            let minCell = spec.density.estimatedIntrinsicHeight
            let maxCell = spec.density.maxCellHeight ?? minCell
            let minTotal = spec.cardInsets.vertical * 2.0
                + spec.refreshButtonSize
                + spec.outerSpacing
                + minCell * 2.0
                + spec.density.gridSpacing
            let maxTotal = spec.cardInsets.vertical * 2.0
                + spec.refreshButtonSize
                + spec.outerSpacing
                + maxCell * 2.0
                + spec.density.gridSpacing
            assertLessOrEqual(minTotal, size.height, "\(label) QuotaMedium min vertical budget")
            assertLessOrEqual(maxTotal, size.height, "\(label) QuotaMedium max vertical budget")
        }
    }

    private static func testQuotaLargeFitsAllDevices() {
        let sizes: [(String, CGSize, Int)] = [
            ("iPad mini Large", CGSize(width: 293, height: 293), 2),
            ("iPad 10.9/11 Square Large (Reported Bug)", CGSize(width: 305.5, height: 305.5), 2),
            ("iPhone SE/mini Large", CGSize(width: 292, height: 311), 2),
            ("iPad 11 Landscape Large", CGSize(width: 318, height: 324), 2),
            ("Boundary Medium Tier Large", CGSize(width: 328, height: 328), 3),
            ("iPad Air/Pro 11 Large", CGSize(width: 342, height: 342), 3),
            ("iPhone 6.1 Large", CGSize(width: 338, height: 354), 3),
            ("iPhone 6.3 Pro Large", CGSize(width: 360, height: 376), 3),
            ("iPhone Pro Max Large", CGSize(width: 364, height: 382), 3),
            ("iPad Pro 13 Large", CGSize(width: 378.5, height: 378.5), 3),
        ]
        for (label, size, expectedRows) in sizes {
            let spec = QuotaLargeLayoutSpec.resolve(for: size)
            assertEqual(spec.maxConversationRows(singleRowQuota: false), expectedRows, "\(label) 2x2 conversation row count")

            let minCell = spec.density.estimatedIntrinsicHeight
            let maxCell = spec.density.maxCellHeight ?? minCell
            let quotaGridMin = minCell * 2.0 + spec.density.gridSpacing
            let quotaGridMax = maxCell * 2.0 + spec.density.gridSpacing

            let rows = CGFloat(expectedRows)
            let rowMin = conversationRowMinHeight(verticalPadding: spec.rowVerticalPadding)
            let convsMin = 14.0 + spec.sectionHeaderSpacing + rowMin * rows + spec.rowSpacing * (rows - 1.0)
            let convsMax = 14.0 + spec.sectionHeaderSpacing + spec.maxRowHeight * rows + spec.rowSpacing * (rows - 1.0)

            let minTotal = spec.cardInsets.vertical * 2.0 + spec.refreshButtonSize + spec.outerSpacing * 2.0 + quotaGridMin + convsMin
            let maxTotal = spec.cardInsets.vertical * 2.0 + spec.refreshButtonSize + spec.outerSpacing * 2.0 + quotaGridMax + convsMax
            assertLessOrEqual(minTotal, size.height, "\(label) QuotaLarge min vertical budget")
            assertLessOrEqual(maxTotal, size.height, "\(label) QuotaLarge max vertical budget")

            // Single-row quota (Free tier / single provider)
            let singleRows = CGFloat(spec.maxConversationRows(singleRowQuota: true))
            let singleMinTotal = spec.cardInsets.vertical * 2.0
                + spec.refreshButtonSize
                + spec.outerSpacing * 2.0
                + minCell
                + 14.0 + spec.sectionHeaderSpacing
                + rowMin * singleRows + spec.rowSpacing * (singleRows - 1.0)
            assertLessOrEqual(singleMinTotal, size.height, "\(label) QuotaLarge single-row-quota vertical budget")
        }
    }

    private static func testQuotaExtraLargeFitsAllIpads() {
        let sizes: [(String, CGSize)] = [
            ("iPad mini ExtraLarge", CGSize(width: 626, height: 293)),
            ("iPad 10.9 ExtraLarge", CGSize(width: 634.5, height: 305.5)),
            ("iPad 11 ExtraLarge", CGSize(width: 715.5, height: 342)),
            ("iPad Pro 13 ExtraLarge", CGSize(width: 795, height: 378.5)),
        ]
        for (label, size) in sizes {
            let spec = QuotaExtraLargeLayoutSpec.resolve(for: size)
            // Left pane: header (~18pt) + 4 stacked quota cells (2 with WeeklyPacePill ~14pt bottom row) + footer (~11.5pt)
            let cellMin = max(spec.stackDensity.estimatedIntrinsicHeight, spec.stackDensity.estimatedIntrinsicHeight + 2.5)
            let leftMinTotal = spec.cardInsets.vertical * 2.0
                + 18.0
                + spec.leftStackSpacing * 2.0
                + cellMin * 4.0
                + spec.stackCellSpacing * 3.0
                + 11.5
            assertLessOrEqual(leftMinTotal, size.height, "\(label) QuotaExtraLarge left pane vertical budget")

            // Right pane: header + 5 conversation rows
            let rows = CGFloat(spec.maxConversationRows)
            let rowMin = conversationRowMinHeight(verticalPadding: spec.rowVerticalPadding)
            let rightMinTotal = spec.cardInsets.vertical * 2.0
                + spec.refreshButtonSize
                + spec.rightStackSpacing
                + rowMin * rows
                + spec.rowSpacing * (rows - 1.0)
            assertLessOrEqual(rightMinTotal, size.height, "\(label) QuotaExtraLarge right pane vertical budget")

            // Left pane width must stay near 45% (preventing HStack layoutPriority collapse)
            if let leftW = spec.leftPaneWidth {
                assertLessOrEqual(245.0, leftW, "\(label) QuotaExtraLarge left pane width >= 245pt")
                assertLessOrEqual(leftW, size.width * 0.50, "\(label) QuotaExtraLarge left pane width <= 50%")
            } else {
                fputs("FAIL: \(label) expected non-nil leftPaneWidth\n", stderr)
                exit(1)
            }
        }
    }

    private static func testAgentSmallFitsAllDevices() {
        let sizes: [(String, CGSize)] = [
            ("iPad mini Small", CGSize(width: 136.5, height: 136.5)),
            ("iPad 10.9 Small", CGSize(width: 141, height: 141)),
            ("iPad 11 Small", CGSize(width: 155, height: 155)),
            ("iPhone Pro Max Small", CGSize(width: 170, height: 170)),
        ]
        for (label, size) in sizes {
            let spec = AgentSmallLayoutSpec.resolve(for: size)
            let twoLineTitle = ceil(spec.titleFontSize * 1.22) * 2.0 + spec.titleLineSpacing
            let bodyBlock = twoLineTitle + 5.0 + 17.0
            let total = spec.cardInsets.vertical * 2.0
                + spec.refreshButtonSize
                + spec.spacerMin * 2.0
                + bodyBlock
                + 12.0
            assertLessOrEqual(total, size.height, "\(label) AgentSmall vertical budget")
        }
    }

    private static func testAgentMediumFitsAllDevices() {
        let sizes: [(String, CGSize)] = [
            ("iPad mini Medium", CGSize(width: 293, height: 136.5)),
            ("iPad 10.9 Medium", CGSize(width: 305.5, height: 141)),
            ("iPad 11 Medium", CGSize(width: 342, height: 155)),
            ("iPhone Pro Max Medium", CGSize(width: 364, height: 170)),
        ]
        for (label, size) in sizes {
            let spec = AgentMediumLayoutSpec.resolve(for: size)
            let rows = CGFloat(spec.maxRows)
            let rowMin: CGFloat = 14.5 + spec.rowVerticalPadding * 2.0
            let minTotal = spec.cardInsets.vertical * 2.0
                + spec.refreshButtonSize
                + spec.outerSpacing
                + rowMin * rows
                + spec.rowSpacing * (rows - 1.0)
            let maxTotal = spec.cardInsets.vertical * 2.0
                + spec.refreshButtonSize
                + spec.outerSpacing
                + spec.maxRowHeight * rows
                + spec.rowSpacing * (rows - 1.0)
            assertLessOrEqual(minTotal, size.height, "\(label) AgentMedium min vertical budget")
            assertLessOrEqual(maxTotal, size.height, "\(label) AgentMedium max vertical budget")
        }
    }

    private static func testAgentLargeFitsAllDevices() {
        let sizes: [(String, CGSize, Int)] = [
            ("iPad mini Large", CGSize(width: 293, height: 293), 4),
            ("iPad 10.9/11 Square Large", CGSize(width: 305.5, height: 305.5), 4),
            ("iPad 11 Landscape Large", CGSize(width: 318, height: 324), 4),
            ("iPad Air/Pro 11 Large", CGSize(width: 342, height: 342), 5),
            ("iPhone 6.1 Large", CGSize(width: 338, height: 354), 5),
            ("iPhone 6.3 Pro Large", CGSize(width: 360, height: 376), 6),
            ("iPhone Pro Max Large", CGSize(width: 364, height: 382), 6),
            ("iPad Pro 13 Large", CGSize(width: 378.5, height: 378.5), 6),
        ]
        for (label, size, expectedRows) in sizes {
            let spec = AgentLargeLayoutSpec.resolve(for: size)
            assertEqual(spec.maxRows, expectedRows, "\(label) AgentLarge row count")
            let rows = CGFloat(expectedRows)
            let rowMin = conversationRowMinHeight(verticalPadding: spec.rowVerticalPadding)
            let minTotal = spec.cardInsets.vertical * 2.0
                + spec.refreshButtonSize
                + spec.outerSpacing * 2.0
                + rowMin * rows
                + spec.rowSpacing * (rows - 1.0)
                + 12.0
            let maxTotal = spec.cardInsets.vertical * 2.0
                + spec.refreshButtonSize
                + spec.outerSpacing * 2.0
                + spec.maxRowHeight * rows
                + spec.rowSpacing * (rows - 1.0)
                + 12.0
            assertLessOrEqual(minTotal, size.height, "\(label) AgentLarge min vertical budget")
            assertLessOrEqual(maxTotal, size.height, "\(label) AgentLarge max vertical budget")
        }
    }

    private static func testZeroSizeFallsBackToRegular() {
        assertEqual(QuotaLargeLayoutSpec.resolve(for: .zero).density, .regular, "zero size QuotaLarge falls back to regular")
        assertEqual(QuotaExtraLargeLayoutSpec.resolve(for: .zero).stackDensity, .spacious, "zero size QuotaExtraLarge falls back to spacious")
        assertEqual(AgentLargeLayoutSpec.resolve(for: .zero).maxRows, 6, "zero size AgentLarge falls back to 6 rows")
    }
}
