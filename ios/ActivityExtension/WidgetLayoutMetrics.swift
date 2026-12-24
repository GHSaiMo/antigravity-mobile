import CoreGraphics
import Foundation

// MARK: - Pure Adaptive Layout Metrics (Zero GeometryReader)

/// Cell density presets for `WidgetQuotaMetricCell`, driven by WidgetKit's
/// `TimelineProvider.Context.displaySize` rather than `GeometryReader` to avoid
/// SwiftUICore archival assertions while adapting cleanly to compact iPad & iPhone sizes.
nonisolated enum WidgetQuotaCellDensity: Equatable, Sendable {
    case tight     // Compact .systemMedium (iPad mini / 10.9" / iPhone SE: height < 148pt)
    case compact   // Standard .systemMedium, compact .systemLarge, compact .systemExtraLarge stack
    case regular   // Full-height .systemLarge (6.3"+ iPhone, iPad Pro 13")
    case spacious  // Full-height .systemExtraLarge (iPad Pro 13": height >= 350pt)

    var titleFontSize: CGFloat {
        switch self {
        case .tight: return 9.5
        case .compact: return 10.0
        case .regular: return 10.5
        case .spacious: return 11.5
        }
    }

    var percentFontSize: CGFloat {
        switch self {
        case .tight: return 10.5
        case .compact: return 11.0
        case .regular: return 11.5
        case .spacious: return 12.5
        }
    }

    var resetFontSize: CGFloat {
        switch self {
        case .tight: return 8.5
        case .compact: return 9.0
        case .regular: return 9.5
        case .spacious: return 10.0
        }
    }

    var barHeight: CGFloat {
        switch self {
        case .tight: return 4.0
        case .compact: return 4.5
        case .regular: return 5.0
        case .spacious: return 5.5
        }
    }

    var innerSpacing: CGFloat {
        switch self {
        case .tight: return 2.0
        case .compact: return 3.0
        case .regular: return 4.5
        case .spacious: return 4.5
        }
    }

    var horizontalPadding: CGFloat {
        switch self {
        case .tight: return 7.0
        case .compact: return 7.5
        case .regular: return 8.5
        case .spacious: return 10.0
        }
    }

    var verticalPadding: CGFloat {
        switch self {
        case .tight: return 4.0
        case .compact: return 5.0
        case .regular: return 8.0
        case .spacious: return 8.5
        }
    }

    var gridSpacing: CGFloat {
        switch self {
        case .tight: return 4.5
        case .compact: return 5.5
        case .regular: return 7.5
        case .spacious: return 7.0
        }
    }

    var maxCellHeight: CGFloat? {
        switch self {
        case .tight: return 44.0
        case .compact: return 50.0
        case .regular: return 60.0
        case .spacious: return nil
        }
    }

    /// Conservative estimated intrinsic height of a single rendered `WidgetQuotaMetricCell`
    /// used by unit tests to enforce zero vertical overflow across all iPhone/iPad sizes.
    var estimatedIntrinsicHeight: CGFloat {
        let topLine = ceil(percentFontSize * 1.24)
        let bottomLine = ceil(resetFontSize * 1.24)
        return topLine + innerSpacing + barHeight + innerSpacing + bottomLine + verticalPadding * 2.0
    }
}

nonisolated struct WidgetCardInsets: Equatable, Sendable {
    let vertical: CGFloat
    let horizontal: CGFloat
}

// MARK: - QuotaStatusWidget Layout Specs

nonisolated struct QuotaSmallLayoutSpec: Equatable, Sendable {
    let cardInsets: WidgetCardInsets
    let titleFontSize: CGFloat
    let refreshButtonSize: CGFloat
    let percentFontSize: CGFloat
    let resetFontSize: CGFloat
    let resetTopPadding: CGFloat
    let topSpacerMin: CGFloat
    let midSpacerMin: CGFloat
    let bottomSpacerMin: CGFloat
    let progressRowSpacing: CGFloat

    static func resolve(for displaySize: CGSize) -> QuotaSmallLayoutSpec {
        let h = displaySize.height
        if h > 0 && h < 152 {
            return QuotaSmallLayoutSpec(
                cardInsets: WidgetCardInsets(vertical: 11, horizontal: 11),
                titleFontSize: 11.5,
                refreshButtonSize: 18,
                percentFontSize: 21,
                resetFontSize: 9.0,
                resetTopPadding: 1.0,
                topSpacerMin: 2,
                midSpacerMin: 2,
                bottomSpacerMin: 2,
                progressRowSpacing: 3.5
            )
        }
        return QuotaSmallLayoutSpec(
            cardInsets: WidgetCardInsets(vertical: 14, horizontal: 14),
            titleFontSize: 13.0,
            refreshButtonSize: 20,
            percentFontSize: 25,
            resetFontSize: 9.5,
            resetTopPadding: 2.0,
            topSpacerMin: 4,
            midSpacerMin: 5,
            bottomSpacerMin: 4,
            progressRowSpacing: 5.0
        )
    }
}

nonisolated struct QuotaMediumLayoutSpec: Equatable, Sendable {
    let cardInsets: WidgetCardInsets
    let outerSpacing: CGFloat
    let refreshButtonSize: CGFloat
    let density: WidgetQuotaCellDensity

    static func resolve(for displaySize: CGSize) -> QuotaMediumLayoutSpec {
        let h = displaySize.height
        if h > 0 && h < 148 {
            return QuotaMediumLayoutSpec(
                cardInsets: WidgetCardInsets(vertical: 10, horizontal: 12),
                outerSpacing: 4.5,
                refreshButtonSize: 18,
                density: .tight
            )
        }
        if h > 0 && h < 164 {
            return QuotaMediumLayoutSpec(
                cardInsets: WidgetCardInsets(vertical: 12, horizontal: 14),
                outerSpacing: 5.5,
                refreshButtonSize: 19,
                density: .compact
            )
        }
        return QuotaMediumLayoutSpec(
            cardInsets: WidgetCardInsets(vertical: 14, horizontal: 14),
            outerSpacing: 6.0,
            refreshButtonSize: 20,
            density: .compact
        )
    }
}

nonisolated struct QuotaLargeLayoutSpec: Equatable, Sendable {
    let cardInsets: WidgetCardInsets
    let outerSpacing: CGFloat
    let refreshButtonSize: CGFloat
    let density: WidgetQuotaCellDensity
    let sectionHeaderSpacing: CGFloat
    let rowSpacing: CGFloat
    let rowVerticalPadding: CGFloat
    let maxRowHeight: CGFloat
    let maxConversationRowsTwoRowQuota: Int
    let maxConversationRowsSingleRowQuota: Int

    func maxConversationRows(singleRowQuota: Bool) -> Int {
        singleRowQuota ? maxConversationRowsSingleRowQuota : maxConversationRowsTwoRowQuota
    }

    static func resolve(for displaySize: CGSize) -> QuotaLargeLayoutSpec {
        let h = displaySize.height
        // Compact square iPad (.systemLarge on iPad mini 293×293, iPad 10.9"/11" 305.5×305.5 & 318×324)
        // and compact iPhone (SE/mini 292×311).
        if h > 0 && h < 328 {
            return QuotaLargeLayoutSpec(
                cardInsets: WidgetCardInsets(vertical: 12, horizontal: 12),
                outerSpacing: 6.0,
                refreshButtonSize: 20,
                density: .compact,
                sectionHeaderSpacing: 5.0,
                rowSpacing: 5.5,
                rowVerticalPadding: 5.5,
                maxRowHeight: 49,
                maxConversationRowsTwoRowQuota: 2,
                maxConversationRowsSingleRowQuota: 3
            )
        }
        // Mid-height Large (iPad Air/Pro 11" 342×342, 329×345, iPhone 6.1" 338×354).
        if h > 0 && h < 358 {
            return QuotaLargeLayoutSpec(
                cardInsets: WidgetCardInsets(vertical: 13, horizontal: 14),
                outerSpacing: 7.0,
                refreshButtonSize: 20,
                density: .compact,
                sectionHeaderSpacing: 5.5,
                rowSpacing: 5.5,
                rowVerticalPadding: 5.0,
                maxRowHeight: 42,
                maxConversationRowsTwoRowQuota: 3,
                maxConversationRowsSingleRowQuota: 4
            )
        }
        // Full-height Large (iPhone 6.3"/6.7"/6.9" 360×376–364×382, iPad Pro 13" 378.5×378.5).
        return QuotaLargeLayoutSpec(
            cardInsets: WidgetCardInsets(vertical: 15, horizontal: 15),
            outerSpacing: 8.5,
            refreshButtonSize: 22,
            density: .regular,
            sectionHeaderSpacing: 6.5,
            rowSpacing: 6.5,
            rowVerticalPadding: 7.0,
            maxRowHeight: 48,
            maxConversationRowsTwoRowQuota: 3,
            maxConversationRowsSingleRowQuota: 4
        )
    }
}

nonisolated struct QuotaExtraLargeLayoutSpec: Equatable, Sendable {
    let cardInsets: WidgetCardInsets
    let paneSpacing: CGFloat
    let leftStackSpacing: CGFloat
    let rightStackSpacing: CGFloat
    let refreshButtonSize: CGFloat
    let stackDensity: WidgetQuotaCellDensity
    let stackCellSpacing: CGFloat
    let rowSpacing: CGFloat
    let rowVerticalPadding: CGFloat
    let maxRowHeight: CGFloat?
    let maxConversationRows: Int
    let showPaceTagInStack: Bool
    let leftPaneWidth: CGFloat?

    static func resolve(for displaySize: CGSize) -> QuotaExtraLargeLayoutSpec {
        let h = displaySize.height
        let w = displaySize.width
        func computeLeftWidth(horizontalInset: CGFloat, paneSpacing: CGFloat) -> CGFloat? {
            guard w > 0 else { return nil }
            let innerWidth = w - horizontalInset * 2.0 - paneSpacing * 2.0 - 1.0
            guard innerWidth > 200 else { return nil }
            return floor(innerWidth * 0.45)
        }
        // Compact iPad ExtraLarge (iPad mini 626×293, iPad 10.9"/11" 634.5×305.5).
        if h > 0 && h < 320 {
            return QuotaExtraLargeLayoutSpec(
                cardInsets: WidgetCardInsets(vertical: 12, horizontal: 13),
                paneSpacing: 12,
                leftStackSpacing: 5.5,
                rightStackSpacing: 6.0,
                refreshButtonSize: 20,
                stackDensity: .compact,
                stackCellSpacing: 4.5,
                rowSpacing: 4.5,
                rowVerticalPadding: 4.5,
                maxRowHeight: 42,
                maxConversationRows: 5,
                showPaceTagInStack: true,
                leftPaneWidth: computeLeftWidth(horizontalInset: 13, paneSpacing: 12)
            )
        }
        // Mid-height iPad ExtraLarge (iPad 11" 715.5×342).
        if h > 0 && h < 355 {
            return QuotaExtraLargeLayoutSpec(
                cardInsets: WidgetCardInsets(vertical: 13, horizontal: 14),
                paneSpacing: 13,
                leftStackSpacing: 6.5,
                rightStackSpacing: 7.0,
                refreshButtonSize: 21,
                stackDensity: .compact,
                stackCellSpacing: 5.5,
                rowSpacing: 5.5,
                rowVerticalPadding: 5.5,
                maxRowHeight: 46,
                maxConversationRows: 5,
                showPaceTagInStack: true,
                leftPaneWidth: computeLeftWidth(horizontalInset: 14, paneSpacing: 13)
            )
        }
        // Full-height iPad Pro 13" (795×378.5).
        return QuotaExtraLargeLayoutSpec(
            cardInsets: WidgetCardInsets(vertical: 15, horizontal: 16),
            paneSpacing: 14,
            leftStackSpacing: 8.5,
            rightStackSpacing: 8.0,
            refreshButtonSize: 22,
            stackDensity: .spacious,
            stackCellSpacing: 7.0,
            rowSpacing: 6.0,
            rowVerticalPadding: 6.5,
            maxRowHeight: nil,
            maxConversationRows: 5,
            showPaceTagInStack: true,
            leftPaneWidth: computeLeftWidth(horizontalInset: 16, paneSpacing: 14)
        )
    }
}

// MARK: - AgentStatusWidget Layout Specs

nonisolated struct AgentSmallLayoutSpec: Equatable, Sendable {
    let cardInsets: WidgetCardInsets
    let refreshButtonSize: CGFloat
    let titleFontSize: CGFloat
    let titleLineSpacing: CGFloat
    let spacerMin: CGFloat

    static func resolve(for displaySize: CGSize) -> AgentSmallLayoutSpec {
        let h = displaySize.height
        if h > 0 && h < 152 {
            return AgentSmallLayoutSpec(
                cardInsets: WidgetCardInsets(vertical: 11, horizontal: 11),
                refreshButtonSize: 18,
                titleFontSize: 13.0,
                titleLineSpacing: 1.0,
                spacerMin: 3.0
            )
        }
        return AgentSmallLayoutSpec(
            cardInsets: WidgetCardInsets(vertical: 14, horizontal: 14),
            refreshButtonSize: 22,
            titleFontSize: 14.0,
            titleLineSpacing: 1.5,
            spacerMin: 6.0
        )
    }
}

nonisolated struct AgentMediumLayoutSpec: Equatable, Sendable {
    let cardInsets: WidgetCardInsets
    let outerSpacing: CGFloat
    let refreshButtonSize: CGFloat
    let rowSpacing: CGFloat
    let rowVerticalPadding: CGFloat
    let maxRowHeight: CGFloat
    let maxRows: Int

    static func resolve(for displaySize: CGSize) -> AgentMediumLayoutSpec {
        let h = displaySize.height
        if h > 0 && h < 148 {
            return AgentMediumLayoutSpec(
                cardInsets: WidgetCardInsets(vertical: 10, horizontal: 12),
                outerSpacing: 5.0,
                refreshButtonSize: 18,
                rowSpacing: 4.0,
                rowVerticalPadding: 4.0,
                maxRowHeight: 28,
                maxRows: 3
            )
        }
        if h > 0 && h < 164 {
            return AgentMediumLayoutSpec(
                cardInsets: WidgetCardInsets(vertical: 12, horizontal: 14),
                outerSpacing: 6.0,
                refreshButtonSize: 20,
                rowSpacing: 4.5,
                rowVerticalPadding: 5.0,
                maxRowHeight: 31,
                maxRows: 3
            )
        }
        return AgentMediumLayoutSpec(
            cardInsets: WidgetCardInsets(vertical: 14, horizontal: 14),
            outerSpacing: 7.0,
            refreshButtonSize: 22,
            rowSpacing: 5.0,
            rowVerticalPadding: 6.0,
            maxRowHeight: 34,
            maxRows: 3
        )
    }
}

nonisolated struct AgentLargeLayoutSpec: Equatable, Sendable {
    let cardInsets: WidgetCardInsets
    let outerSpacing: CGFloat
    let refreshButtonSize: CGFloat
    let rowSpacing: CGFloat
    let rowVerticalPadding: CGFloat
    let maxRowHeight: CGFloat
    let maxRows: Int

    static func resolve(for displaySize: CGSize) -> AgentLargeLayoutSpec {
        let h = displaySize.height
        if h > 0 && h < 328 {
            return AgentLargeLayoutSpec(
                cardInsets: WidgetCardInsets(vertical: 12, horizontal: 12),
                outerSpacing: 6.0,
                refreshButtonSize: 20,
                rowSpacing: 5.5,
                rowVerticalPadding: 5.5,
                maxRowHeight: 46,
                maxRows: 4
            )
        }
        if h > 0 && h < 366 {
            return AgentLargeLayoutSpec(
                cardInsets: WidgetCardInsets(vertical: 13, horizontal: 14),
                outerSpacing: 7.0,
                refreshButtonSize: 20,
                rowSpacing: 5.5,
                rowVerticalPadding: 5.5,
                maxRowHeight: 43,
                maxRows: 5
            )
        }
        return AgentLargeLayoutSpec(
            cardInsets: WidgetCardInsets(vertical: 15, horizontal: 15),
            outerSpacing: 7.5,
            refreshButtonSize: 22,
            rowSpacing: 5.5,
            rowVerticalPadding: 5.5,
            maxRowHeight: 43,
            maxRows: 6
        )
    }
}
