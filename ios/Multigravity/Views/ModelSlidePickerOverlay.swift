import SwiftUI
import UIKit

public struct ModelPickerRow: Identifiable, Equatable {
    public let id: String
    public let title: String
    public let compactTitle: String?
    public let providerKind: ModelProviderKind
    public let isGroupStart: Bool
    public let variantsTopToBottom: [ModelVariant]
    public let defaultVariantIndex: Int
    public let hasSubmenu: Bool
    public let usesEffortLabels: Bool
}

@MainActor
@Observable
public final class ModelSlidePickerState {
    public var isPresented: Bool = false
    public var isInteractiveTapMode: Bool = false
    public var anchorRect: CGRect = .zero
    @ObservationIgnored public weak var rootCoordinateView: UIView?
    @ObservationIgnored public weak var anchorView: UIView?
    public var containerSize: CGSize = .zero
    public var providerKind: ModelProviderKind = .gemini
    public var rows: [ModelPickerRow] = []
    public var hoveredRowIndex: Int? = nil
    public var hoveredVariantIndex: Int? = nil
    public var isInRightColumn: Bool = false
    public var hasEnteredMenu: Bool = false
    public var activeModelID: String = ""

    private let selectionHaptic = UISelectionFeedbackGenerator()

    public enum Layout {
        static let defaultRowHeight: CGFloat = 34
        static let compactRowHeight: CGFloat = 30
        static let minRowHeight: CGFloat = 24
        static let defaultRowSpacing: CGFloat = 3
        static let compactRowSpacing: CGFloat = 2
        static let cardPadding: CGFloat = 5
        static let leftCardCompactMinWidth: CGFloat = 148
        static let leftCardMinWidth: CGFloat = 186
        static let leftCardMaxWidth: CGFloat = 226
        static let rightCardWidth: CGFloat = 104
        static let compactWidthThreshold: CGFloat = 420
        static let gapBetweenButtonAndMenu: CGFloat = 8
        static let gapBetweenColumns: CGFloat = 8
        static let horizontalMargin: CGFloat = 12
        static let topSafeMargin: CGFloat = 12
        static let columnLockHysteresis: CGFloat = 6
    }

    public var isCompactWidth: Bool {
        containerSize.width <= 0 || containerSize.width < Layout.compactWidthThreshold
    }

    public init() {}

    /// On-demand live chip frame in the `"chatRoot"` overlay coordinate space.
    /// Avoids per-frame `.onGeometryChange` writes while scrolling the horizontal chip bar.
    public func currentAnchorRectInRoot() -> CGRect {
        guard let chipView = anchorView,
              let rootView = rootCoordinateView,
              chipView.window != nil,
              rootView.window != nil,
              chipView.bounds.width > 0 else {
            return anchorRect
        }
        let r = chipView.convert(chipView.bounds, to: rootView)
        return CGRect(
            x: r.origin.x.rounded(),
            y: r.origin.y.rounded(),
            width: r.size.width.rounded(),
            height: r.size.height.rounded()
        )
    }

    /// 长按打开全模型一级菜单：按 Gemini(蓝) -> Claude(橙) -> Orchestrator(钛灰) -> 其他 列出全部可用模型。
    public func open(activeModel: String) {
        let families = ModelCatalogStore.shared.modelFamilies()
        var builtRows: [ModelPickerRow] = []
        var prevProvider: ModelProviderKind? = nil

        for family in families {
            let kind = ModelProviderKind(rawValue: family.provider.lowercased())
                ?? ModelDefaultsLogic.providerKind(forID: family.variants.first?.id ?? family.provider)
            let isFirstInGroup = prevProvider != nil && prevProvider != kind

            if !family.hasEffortVariants && family.variants.count > 1 && kind != .orchestrator {
                // Multi-variant non-effort family (non-Orchestrator): flatten into direct level-1 rows
                for (vIndex, variant) in family.variantsTopToBottom.enumerated() {
                    let displayTitle = variant.rawName.trimmingCharacters(in: .whitespacesAndNewlines)
                    builtRows.append(
                        ModelPickerRow(
                            id: variant.id,
                            title: displayTitle.isEmpty ? family.name : displayTitle,
                            compactTitle: nil,
                            providerKind: kind,
                            isGroupStart: vIndex == 0 ? isFirstInGroup : false,
                            variantsTopToBottom: [variant],
                            defaultVariantIndex: 0,
                            hasSubmenu: false,
                            usesEffortLabels: false
                        )
                    )
                }
            } else {
                let ordered = family.variantsTopToBottom
                let fullTitle: String
                if kind == .orchestrator {
                    let source = family.name.isEmpty ? (ordered.first?.rawName ?? "Orchestrator") : family.name
                    fullTitle = ModelDefaultsLogic.formatOrchestratorSlidePickerTitle(source)
                } else {
                    fullTitle = family.name
                }
                builtRows.append(
                    ModelPickerRow(
                        id: family.id,
                        title: fullTitle,
                        compactTitle: nil,
                        providerKind: kind,
                        isGroupStart: isFirstInGroup,
                        variantsTopToBottom: ordered,
                        defaultVariantIndex: family.defaultVariantIndexTopToBottom,
                        hasSubmenu: ordered.count > 1,
                        usesEffortLabels: family.hasEffortVariants || ordered.contains(where: { $0.effortRank != nil })
                    )
                )
            }
            prevProvider = kind
        }
        guard !builtRows.isEmpty else { return }

        self.providerKind = ModelDefaultsLogic.providerKind(forID: activeModel)
        self.activeModelID = activeModel
        self.rows = builtRows
        self.hoveredRowIndex = nil
        self.hoveredVariantIndex = nil
        self.isInRightColumn = false
        self.hasEnteredMenu = false
        self.isInteractiveTapMode = false
        self.selectionHaptic.prepare()
        withAnimation(.spring(response: 0.22, dampingFraction: 0.85)) {
            self.isPresented = true
        }
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
    }

    public func dismiss() {
        withAnimation(.easeOut(duration: 0.14)) {
            isPresented = false
        }
        isInteractiveTapMode = false
        hoveredRowIndex = nil
        hoveredVariantIndex = nil
        isInRightColumn = false
        hasEnteredMenu = false
    }

    // MARK: - Geometry

    private var availableLeftHeight: CGFloat {
        if anchorRect.minY > Layout.topSafeMargin + Layout.gapBetweenButtonAndMenu + 60 {
            return anchorRect.minY - Layout.gapBetweenButtonAndMenu - Layout.topSafeMargin
        }
        if containerSize.height > 120 {
            return containerSize.height - Layout.topSafeMargin * 2
        }
        return 420
    }

    public var leftRowSpacing: CGFloat {
        rows.count > 7 ? Layout.compactRowSpacing : Layout.defaultRowSpacing
    }

    public var leftRowHeight: CGFloat {
        let count = max(rows.count, 1)
        let preferred = rows.count > 7 ? Layout.compactRowHeight : Layout.defaultRowHeight
        let fixedOverhead = Layout.cardPadding * 2 + CGFloat(max(0, count - 1)) * leftRowSpacing
        let maxRow = (availableLeftHeight - fixedOverhead) / CGFloat(count)
        return min(preferred, max(Layout.minRowHeight, floor(maxRow)))
    }

    public var rightRowHeight: CGFloat { Layout.defaultRowHeight }
    public var rightRowSpacing: CGFloat { Layout.defaultRowSpacing }

    public var leftContentNeedsScroll: Bool {
        let count = max(rows.count, 1)
        let naturalHeight = CGFloat(count) * leftRowHeight
            + CGFloat(max(0, count - 1)) * leftRowSpacing
            + Layout.cardPadding * 2
        return naturalHeight > availableLeftHeight + 1
    }

    public var leftCardSize: CGSize {
        let count = max(rows.count, 1)
        let naturalHeight = CGFloat(count) * leftRowHeight
            + CGFloat(max(0, count - 1)) * leftRowSpacing
            + Layout.cardPadding * 2
        let height = min(naturalHeight, availableLeftHeight)
        let maxRoomForLeft = containerSize.width > 0
            ? containerSize.width - Layout.rightCardWidth - Layout.gapBetweenColumns - Layout.horizontalMargin * 2
            : Layout.leftCardMaxWidth
        let minLeft = min(Layout.leftCardMinWidth, max(Layout.leftCardCompactMinWidth, maxRoomForLeft))
        let upperWidth = min(Layout.leftCardMaxWidth, max(minLeft, maxRoomForLeft))
        let preferredWidth = containerSize.width > 0 ? containerSize.width * 0.54 : minLeft
        let width = min(upperWidth, max(minLeft, preferredWidth))
        return CGSize(width: width, height: height)
    }

    private var isRTL: Bool {
        AppSettings.shared.isRTLLanguage
    }

    public var leftCardRect: CGRect {
        let size = leftCardSize
        let minX: CGFloat
        if isRTL {
            let minLeftX = Layout.horizontalMargin + Layout.rightCardWidth + Layout.gapBetweenColumns
            let maxLeftX = max(minLeftX, containerSize.width - size.width - Layout.horizontalMargin)
            let rawMinX = anchorRect.maxX - size.width
            minX = containerSize.width > 0
                ? min(max(minLeftX, rawMinX), maxLeftX)
                : max(Layout.horizontalMargin, rawMinX)
        } else {
            let maxLeftX = max(
                Layout.horizontalMargin,
                containerSize.width - size.width - Layout.rightCardWidth - Layout.gapBetweenColumns - Layout.horizontalMargin
            )
            minX = containerSize.width > 0
                ? min(max(Layout.horizontalMargin, anchorRect.minX), maxLeftX)
                : max(Layout.horizontalMargin, anchorRect.minX)
        }
        let minY = max(Layout.topSafeMargin, anchorRect.minY - Layout.gapBetweenButtonAndMenu - size.height)
        return CGRect(x: minX, y: minY, width: size.width, height: size.height)
    }

    public func leftRowCenterY(at index: Int) -> CGFloat {
        let rawY = leftCardRect.minY + Layout.cardPadding + CGFloat(index) * (leftRowHeight + leftRowSpacing) + leftRowHeight / 2
        return min(max(leftCardRect.minY + leftRowHeight / 2, rawY), leftCardRect.maxY - leftRowHeight / 2)
    }

    private var availableRightHeight: CGFloat {
        if containerSize.height > Layout.topSafeMargin + 6 + 60 {
            return containerSize.height - Layout.topSafeMargin - 6
        }
        return 420
    }

    public func rightContentNeedsScroll(for rowIndex: Int) -> Bool {
        guard rows.indices.contains(rowIndex), rows[rowIndex].hasSubmenu else { return false }
        let count = rows[rowIndex].variantsTopToBottom.count
        guard count > 1 else { return false }
        let naturalHeight = CGFloat(count) * rightRowHeight
            + CGFloat(max(0, count - 1)) * rightRowSpacing
            + Layout.cardPadding * 2
        return naturalHeight > availableRightHeight + 1
    }

    public func rightCardRect(for rowIndex: Int) -> CGRect? {
        guard rows.indices.contains(rowIndex), rows[rowIndex].hasSubmenu else { return nil }
        let row = rows[rowIndex]
        let count = row.variantsTopToBottom.count
        guard count > 1 else { return nil }

        let naturalHeight = CGFloat(count) * rightRowHeight
            + CGFloat(max(0, count - 1)) * rightRowSpacing
            + Layout.cardPadding * 2
        let height = min(naturalHeight, availableRightHeight)
        let anchorIdx = min(max(0, row.defaultVariantIndex), count - 1)
        let anchorOffset = Layout.cardPadding + CGFloat(anchorIdx) * (rightRowHeight + rightRowSpacing) + rightRowHeight / 2
        let rawMinY = leftRowCenterY(at: rowIndex) - anchorOffset
        let maxMinY = containerSize.height > 0 ? max(Layout.topSafeMargin, containerSize.height - height - 6) : rawMinY
        let minY = min(max(Layout.topSafeMargin, rawMinY), maxMinY)
        let minX = isRTL
            ? (leftCardRect.minX - Layout.gapBetweenColumns - Layout.rightCardWidth)
            : (leftCardRect.maxX + Layout.gapBetweenColumns)
        return CGRect(x: minX, y: minY, width: Layout.rightCardWidth, height: height)
    }

    // MARK: - Continuous Drag Hit-Testing

    public func updateDrag(at point: CGPoint) {
        guard isPresented, !rows.isEmpty else { return }
        let leftRect = leftCardRect
        let rtl = isRTL

        if isInRightColumn, let rowIdx = hoveredRowIndex, let rightRect = rightCardRect(for: rowIdx) {
            let returnedToPrimary = rtl
                ? (point.x > leftRect.minX + Layout.columnLockHysteresis)
                : (point.x < leftRect.maxX - Layout.columnLockHysteresis)
            let outsideSubmenuX = rtl
                ? (point.x < rightRect.minX - 64)
                : (point.x > rightRect.maxX + 64)
            if returnedToPrimary {
                isInRightColumn = false
                // Fall through to primary column evaluation
            } else if outsideSubmenuX || point.y < rightRect.minY - 56 || point.y > rightRect.maxY + 56 {
                clearHover()
                return
            } else {
                let count = rows[rowIdx].variantsTopToBottom.count
                let localY = point.y - (rightRect.minY + Layout.cardPadding)
                let step = rightRowHeight + rightRowSpacing
                let vIdx = min(max(0, Int(floor(localY / step))), count - 1)
                if hoveredVariantIndex != vIdx {
                    hoveredVariantIndex = vIdx
                    selectionHaptic.selectionChanged()
                }
                return
            }
        }

        // Check if finger slid horizontally from an active multi-variant row into the effort column
        // (physically right in LTR, physically left in RTL).
        if let rowIdx = hoveredRowIndex,
           rows[rowIdx].hasSubmenu,
           let rightRect = rightCardRect(for: rowIdx) {
            let enteredSubmenuX = rtl
                ? (point.x < leftRect.minX - 2 && point.x >= rightRect.minX - 48)
                : (point.x > leftRect.maxX + 2 && point.x <= rightRect.maxX + 48)
            if enteredSubmenuX,
               point.y >= rightRect.minY - 24,
               point.y <= rightRect.maxY + 24 {
                isInRightColumn = true
                hasEnteredMenu = true
                let count = rows[rowIdx].variantsTopToBottom.count
                let localY = point.y - (rightRect.minY + Layout.cardPadding)
                let step = rightRowHeight + rightRowSpacing
                let vIdx = min(max(0, Int(floor(localY / step))), count - 1)
                if hoveredVariantIndex != vIdx {
                    hoveredVariantIndex = vIdx
                    selectionHaptic.selectionChanged()
                }
                return
            }
        }

        // Primary column hit zone (generous outer tolerance, tight toward effort submenu side)
        let leftHitRect = CGRect(
            x: leftRect.minX - (rtl ? 12 : 28),
            y: leftRect.minY - 24,
            width: leftRect.width + 40,
            height: leftRect.height + 30
        )
        if leftHitRect.contains(point) {
            hasEnteredMenu = true
            isInRightColumn = false
            let localY = point.y - (leftRect.minY + Layout.cardPadding)
            let step = leftRowHeight + leftRowSpacing
            let idx = min(max(0, Int(floor(localY / step))), rows.count - 1)
            if hoveredRowIndex != idx {
                hoveredRowIndex = idx
                hoveredVariantIndex = rows[idx].defaultVariantIndex
                selectionHaptic.selectionChanged()
            } else if hoveredVariantIndex != rows[idx].defaultVariantIndex {
                hoveredVariantIndex = rows[idx].defaultVariantIndex
            }
            return
        }

        // Finger still on the trigger button: keep hovered nil so lifting enters tap mode
        if anchorRect.insetBy(dx: -16, dy: -12).contains(point) {
            isInRightColumn = false
            clearHover()
            return
        }

        isInRightColumn = false
        clearHover()
    }

    public func endDrag(onSelect: (String) -> Void) {
        guard isPresented else { return }
        if let rowIdx = hoveredRowIndex, rows.indices.contains(rowIdx) {
            let row = rows[rowIdx]
            let variantIdx: Int
            if let vIdx = hoveredVariantIndex, row.variantsTopToBottom.indices.contains(vIdx) {
                variantIdx = vIdx
            } else {
                variantIdx = min(max(0, row.defaultVariantIndex), row.variantsTopToBottom.count - 1)
            }
            if row.variantsTopToBottom.indices.contains(variantIdx) {
                let chosen = row.variantsTopToBottom[variantIdx]
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                onSelect(chosen.id)
            }
            dismiss()
            return
        }

        if !hasEnteredMenu {
            // User held and released on the button without sliding up: stay open for tap selection
            isInteractiveTapMode = true
        } else {
            dismiss()
        }
    }

    private func clearHover() {
        if hoveredRowIndex != nil || hoveredVariantIndex != nil {
            hoveredRowIndex = nil
            hoveredVariantIndex = nil
        }
    }
}

/// 模型选择器行内余量的只读缓存：由首页额度拉取（`publishQuotaToWidget`）同步当前账号额度，零额外请求。
@MainActor
@Observable
public final class ModelPickerQuotaCache {
    public static let shared = ModelPickerQuotaCache()
    public var account: CockpitAccountQuota? = nil

    private init() {}

    private static let claudeOrchestratorTokens = ["claude", "opus", "sonnet", "haiku", "anthropic"]

    private static func usesClaudeQuotaPool(for row: ModelPickerRow) -> Bool {
        if let explicit = row.variantsTopToBottom
            .compactMap({ $0.quotaPool?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() })
            .first(where: { !$0.isEmpty }) {
            if explicit == "claude" { return true }
            if explicit == "gemini" { return false }
        }
        let titleLower = row.title.lowercased()
        if claudeOrchestratorTokens.contains(where: { titleLower.contains($0) }) {
            return true
        }
        for variant in row.variantsTopToBottom {
            let idLower = variant.id.lowercased()
            let rawLower = variant.rawName.lowercased()
            if ModelDefaultsLogic.isClaude(idLower)
                || claudeOrchestratorTokens.contains(where: { idLower.contains($0) || rawLower.contains($0) }) {
                return true
            }
        }
        return false
    }

    private static func geminiBucket(for row: ModelPickerRow, in acc: CockpitAccountQuota, weekly: Bool) -> CockpitQuotaBucket? {
        let isArgon = row.title.lowercased().contains("argon")
            || row.variantsTopToBottom.contains { $0.id.lowercased().contains("argon") || $0.rawName.lowercased().contains("argon") }
        if isArgon, let argon = acc.gemini4Argon {
            return argon
        }
        return weekly ? acc.geminiWeekly : (acc.gemini5h ?? acc.geminiWeekly)
    }

    /// 返回该行对应额度池剩余百分比（0...100）；无数据或无法归属时返回 nil。
    /// Claude 及由 Claude 驱动的 Orchestrator（如 Orch Opus / Sonnet）归 Claude 池；
    /// 其余 Gemini / Orchestrator 归 Gemini 池（Argon 若网关单独下发则用 Argon 桶）。
    public func remainingPercent(for row: ModelPickerRow, weekly: Bool) -> Double? {
        guard let acc = account else { return nil }
        let bucket: CockpitQuotaBucket?
        switch row.providerKind {
        case .claude:
            bucket = weekly ? acc.claudeWeekly : (acc.claude5h ?? acc.claudeWeekly)
        case .gemini:
            bucket = Self.geminiBucket(for: row, in: acc, weekly: weekly)
        case .orchestrator:
            if Self.usesClaudeQuotaPool(for: row) {
                bucket = weekly ? acc.claudeWeekly : (acc.claude5h ?? acc.claudeWeekly)
            } else {
                bucket = Self.geminiBucket(for: row, in: acc, weekly: weekly)
            }
        case .other:
            bucket = nil
        }
        guard let pct = bucket?.remainingPercent, pct.isFinite else { return nil }
        return min(100, max(0, pct))
    }

    /// 返回当前已选模型 ID 对应额度池的剩余百分比（用于输入栏折叠态模型胶囊 ≤20% 低配额微点）。
    public func remainingPercent(forModelID modelID: String, providerKind: ModelProviderKind, weekly: Bool) -> Double? {
        guard let acc = account else { return nil }
        let lower = modelID.lowercased()
        let bucket: CockpitQuotaBucket?
        switch providerKind {
        case .claude:
            bucket = weekly ? acc.claudeWeekly : (acc.claude5h ?? acc.claudeWeekly)
        case .gemini:
            if lower.contains("argon"), let argon = acc.gemini4Argon {
                bucket = argon
            } else {
                bucket = weekly ? acc.geminiWeekly : (acc.gemini5h ?? acc.geminiWeekly)
            }
        case .orchestrator:
            if Self.claudeOrchestratorTokens.contains(where: { lower.contains($0) }) {
                bucket = weekly ? acc.claudeWeekly : (acc.claude5h ?? acc.claudeWeekly)
            } else if lower.contains("argon"), let argon = acc.gemini4Argon {
                bucket = argon
            } else {
                bucket = weekly ? acc.geminiWeekly : (acc.gemini5h ?? acc.geminiWeekly)
            }
        case .other:
            bucket = nil
        }
        guard let pct = bucket?.remainingPercent, pct.isFinite else { return nil }
        return min(100, max(0, pct))
    }
}

public extension ModelProviderKind {
    /// 厂商专属强调色（Gemini 蓝 / Claude 橙 / Orchestrator 石墨钛灰 / Other 青）。
    var accentColor: Color {
        switch self {
        case .claude: return .orange
        case .orchestrator:
            return Color(
                uiColor: UIColor { traits in
                    traits.userInterfaceStyle == .dark
                        ? UIColor(red: 0xCB / 255.0, green: 0xD5 / 255.0, blue: 0xE1 / 255.0, alpha: 1.0)
                        : UIColor(red: 0x33 / 255.0, green: 0x41 / 255.0, blue: 0x55 / 255.0, alpha: 1.0)
                }
            )
        case .other: return .teal
        case .gemini: return .blue
        }
    }
}

public struct ModelSlidePickerOverlay: View {
    @Environment(\.layoutDirection) private var layoutDirection
    @Environment(\.scenePhase) private var scenePhase
    @Bindable var state: ModelSlidePickerState
    var isRunning: Bool = false
    let onSelectModel: (String) -> Void

    private func accentColor(for kind: ModelProviderKind) -> Color {
        kind.accentColor
    }

    private func quotaPercent(for row: ModelPickerRow) -> Double? {
        let settings = AppSettings.shared
        guard settings.shouldShowModelPickerQuota else { return nil }
        return ModelPickerQuotaCache.shared.remainingPercent(for: row, weekly: settings.modelPickerQuotaWeekly)
    }

    public var body: some View {
        if state.isPresented {
            ZStack(alignment: .topLeading) {
                // Keep ZStack origin aligned 1:1 with "chatRoot" (without expanding into safe areas)
                Color.clear
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                    .background(
                        Color.black.opacity(state.isInteractiveTapMode ? 0.08 : 0.03)
                            .ignoresSafeArea()
                    )
                    .contentShape(Rectangle())
                    .onTapGesture {
                        state.dismiss()
                    }

                // Primary upward menu: All models color-coded by provider
                let isRTL = layoutDirection == .rightToLeft
                let leftRect = state.leftCardRect
                if isRunning {
                    HStack(spacing: 5) {
                        Image(systemName: "clock.arrow.circlepath")
                            .font(.system(size: 10.5, weight: .semibold))
                        Text("运行中 · 切换下轮生效")
                            .font(.system(size: 11, weight: .medium))
                    }
                    .environment(\.layoutDirection, layoutDirection)
                    .foregroundColor(.orange)
                    .padding(.horizontal, 10)
                    .padding(.vertical, 4)
                    .background(cardSurface(tint: .orange))
                    .clipShape(Capsule())
                    .overlay(Capsule().stroke(Color.orange.opacity(0.28), lineWidth: 0.8))
                    .position(x: leftRect.midX, y: max(18, leftRect.minY - 16))
                    .allowsHitTesting(false)
                    .transition(.opacity)
                }
                leftColumnCard(size: leftRect.size)
                    .environment(\.layoutDirection, layoutDirection)
                    .position(x: leftRect.midX, y: leftRect.midY)
                    .transition(
                        .asymmetric(
                            insertion: .opacity.combined(with: .scale(scale: 0.94, anchor: isRTL ? .bottomTrailing : .bottomLeading)),
                            removal: .opacity
                        )
                    )

                // Effort column: Thinking intensity None..Ultra (top to bottom)
                if let hoveredIdx = state.hoveredRowIndex,
                   state.rows.indices.contains(hoveredIdx),
                   let rightRect = state.rightCardRect(for: hoveredIdx) {
                    let row = state.rows[hoveredIdx]
                    rightColumnCard(for: row, rowIndex: hoveredIdx, size: rightRect.size)
                        .environment(\.layoutDirection, layoutDirection)
                        .position(x: rightRect.midX, y: rightRect.midY)
                        .transition(.opacity.combined(with: .scale(scale: 0.95, anchor: isRTL ? .trailing : .leading)))
                }
            }
            .environment(\.layoutDirection, .leftToRight)
            .zIndex(500)
            .task(id: state.isPresented) {
                guard state.isPresented else { return }
                await refreshQuotaOnce()
                while !Task.isCancelled && state.isPresented {
                    try? await Task.sleep(nanoseconds: 5_000_000_000)
                    guard !Task.isCancelled && state.isPresented else { break }
                    if scenePhase == .active {
                        await refreshQuotaOnce()
                    }
                }
            }
        }
    }

    private func refreshQuotaOnce() async {
        let settings = AppSettings.shared
        guard settings.isPaired, settings.shouldShowModelPickerQuota, let url = settings.serverURL else { return }
        if let fetched = try? await APIClient.shared.fetchCockpitQuotas(baseURL: url),
           let acc = fetched.currentAccount, acc.hasDisplayableQuota {
            ModelPickerQuotaCache.shared.account = acc
        }
    }

    @ViewBuilder
    private func leftColumnCard(size: CGSize) -> some View {
        let content = VStack(alignment: .leading, spacing: state.leftRowSpacing) {
            ForEach(Array(state.rows.enumerated()), id: \.element.id) { index, row in
                let rowColor = accentColor(for: row.providerKind)
                let isHovered = state.hoveredRowIndex == index
                let isCurrentActive = row.variantsTopToBottom.contains(where: {
                    $0.id.caseInsensitiveCompare(state.activeModelID) == .orderedSame
                })

                Button {
                    if !row.hasSubmenu, let only = row.variantsTopToBottom.first {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        onSelectModel(only.id)
                        state.dismiss()
                    } else if state.hoveredRowIndex == index {
                        if isCurrentActive {
                            // Keep currently active effort tier instead of downgrading to default
                            state.dismiss()
                        } else {
                            // Second tap on another family picks its default tier (e.g. Medium)
                            let defIdx = min(max(0, row.defaultVariantIndex), row.variantsTopToBottom.count - 1)
                            if row.variantsTopToBottom.indices.contains(defIdx) {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                onSelectModel(row.variantsTopToBottom[defIdx].id)
                                state.dismiss()
                            }
                        }
                    } else {
                        UISelectionFeedbackGenerator().selectionChanged()
                        state.hoveredRowIndex = index
                        state.hoveredVariantIndex = nil
                    }
                } label: {
                    HStack(spacing: 6) {
                        if isCurrentActive {
                            Image(systemName: "checkmark")
                                .font(.system(size: 11, weight: .bold))
                                .foregroundColor(rowColor)
                        }
                        let displayTitle = state.isCompactWidth ? (row.compactTitle ?? row.title) : row.title
                        Text(displayTitle)
                            .font(.system(size: state.leftRowHeight < 29 ? 12.5 : 13.5, weight: (isHovered || isCurrentActive) ? .semibold : .medium))
                            .foregroundColor(rowColor)
                            .lineLimit(1)
                            .minimumScaleFactor(0.8)
                        Spacer(minLength: 4)
                        if let pct = quotaPercent(for: row) {
                            let pctColor = pct <= 20 ? Color.red : rowColor
                            Text("\(Int(pct.rounded()))%")
                                .font(.system(size: 10.5, weight: .semibold).monospacedDigit())
                                .foregroundColor(pctColor.opacity(isHovered || isCurrentActive ? 1.0 : 0.85))
                                .lineLimit(1)
                                .fixedSize()
                                .padding(.horizontal, 5)
                                .frame(height: 16)
                                .background(Capsule().fill(pctColor.opacity(0.12)))
                        }
                        if row.hasSubmenu {
                            Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                                .font(.system(size: 10.5, weight: .semibold))
                                .foregroundColor(rowColor.opacity(isHovered ? 0.95 : 0.65))
                        }
                    }
                    .padding(.horizontal, 10)
                    .frame(maxWidth: .infinity)
                    .frame(height: state.leftRowHeight)
                    .background(rowBackground(color: rowColor, isHovered: isHovered, isCurrentActive: isCurrentActive))
                    .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                    .overlay(
                        RoundedRectangle(cornerRadius: 8, style: .continuous)
                            .stroke(rowBorderColor(color: rowColor, isHovered: isHovered, isCurrentActive: isCurrentActive), lineWidth: isHovered ? 1.25 : 1)
                    )
                    .contentShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                }
                .contentShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                .buttonStyle(.plain)
                .overlay(alignment: .top) {
                    if row.isGroupStart {
                        Rectangle()
                            .fill(Color.primary.opacity(0.09))
                            .frame(height: 0.75)
                            .padding(.horizontal, 6)
                            .offset(y: -(state.leftRowSpacing / 2))
                            .allowsHitTesting(false)
                    }
                }
            }
        }
        .padding(ModelSlidePickerState.Layout.cardPadding)

        Group {
            if state.leftContentNeedsScroll {
                ScrollView(.vertical, showsIndicators: false) {
                    content
                }
            } else {
                content
            }
        }
        .frame(width: size.width, height: size.height)
        .background(
            cardSurface(tint: nil)
                .contentShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
                .onTapGesture {}
                .accessibilityHidden(true)
        )
        .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .stroke(Color.primary.opacity(0.14), lineWidth: 1)
        )
        .shadow(color: Color.black.opacity(0.14), radius: 14, x: 0, y: 6)
    }

    @ViewBuilder
    private func rightColumnCard(for row: ModelPickerRow, rowIndex: Int, size: CGSize) -> some View {
        let rowColor = accentColor(for: row.providerKind)
        let needsScroll = state.rightContentNeedsScroll(for: rowIndex)
        let content = VStack(alignment: .leading, spacing: state.rightRowSpacing) {
            ForEach(Array(row.variantsTopToBottom.enumerated()), id: \.element.id) { vIdx, variant in
                let isHovered = !state.isInteractiveTapMode && state.hoveredRowIndex == rowIndex && state.hoveredVariantIndex == vIdx
                let isCurrentActive = variant.id.caseInsensitiveCompare(state.activeModelID) == .orderedSame
                let label = row.usesEffortLabels ? variant.effortDisplayLabel : variant.label

                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    onSelectModel(variant.id)
                    state.dismiss()
                } label: {
                    HStack(spacing: 4) {
                        Text(label)
                            .font(.system(size: 13.5, weight: (isHovered || isCurrentActive) ? .semibold : .medium))
                            .foregroundColor(rowColor)
                            .lineLimit(1)
                            .minimumScaleFactor(0.85)
                        Spacer(minLength: 2)
                        if isCurrentActive {
                            Image(systemName: "checkmark")
                                .font(.system(size: 10.5, weight: .bold))
                                .foregroundColor(rowColor)
                        }
                    }
                    .padding(.horizontal, 10)
                    .frame(maxWidth: .infinity)
                    .frame(height: state.rightRowHeight)
                    .background(rowBackground(color: rowColor, isHovered: isHovered, isCurrentActive: isCurrentActive))
                    .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                    .overlay(
                        RoundedRectangle(cornerRadius: 8, style: .continuous)
                            .stroke(rowBorderColor(color: rowColor, isHovered: isHovered, isCurrentActive: isCurrentActive), lineWidth: isHovered ? 1.25 : 1)
                    )
                    .contentShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                }
                .contentShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                .buttonStyle(.plain)
            }
        }
        .padding(ModelSlidePickerState.Layout.cardPadding)

        Group {
            if needsScroll {
                ScrollView(.vertical, showsIndicators: false) {
                    content
                }
                .frame(width: size.width, height: size.height)
            } else {
                content
                    .frame(width: size.width)
            }
        }
        .background(
            cardSurface(tint: rowColor)
                .contentShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
                .onTapGesture {}
                .accessibilityHidden(true)
        )
        .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .stroke(rowColor.opacity(0.35), lineWidth: 1)
        )
        .shadow(color: Color.black.opacity(0.14), radius: 14, x: 0, y: 6)
    }

    @ViewBuilder
    private func cardSurface(tint: Color?) -> some View {
        ZStack {
            Rectangle().fill(.ultraThinMaterial)
            Color(uiColor: .systemBackground).opacity(0.80)
            if let tint {
                tint.opacity(0.08)
            }
        }
    }

    private func rowBackground(color: Color, isHovered: Bool, isCurrentActive: Bool) -> Color {
        if isHovered {
            return color.opacity(0.24)
        }
        if isCurrentActive {
            return color.opacity(0.11)
        }
        return Color.clear
    }

    private func rowBorderColor(color: Color, isHovered: Bool, isCurrentActive: Bool) -> Color {
        if isHovered {
            return color.opacity(0.80)
        }
        if isCurrentActive {
            return color.opacity(0.42)
        }
        return Color.clear
    }
}

private struct XHighChipBorderStyle {
    let glowColor: Color
    let rimColors: [Color]

    static func forProvider(_ kind: ModelProviderKind) -> XHighChipBorderStyle {
        switch kind {
        case .gemini:
            return XHighChipBorderStyle(
                glowColor: Color(red: 0x38 / 255.0, green: 0xBD / 255.0, blue: 0xF8 / 255.0),
                rimColors: [
                    Color(red: 0x38 / 255.0, green: 0xBD / 255.0, blue: 0xF8 / 255.0),
                    Color(red: 0x63 / 255.0, green: 0x66 / 255.0, blue: 0xF1 / 255.0),
                    Color(red: 0x25 / 255.0, green: 0x63 / 255.0, blue: 0xEB / 255.0),
                    Color(red: 0x38 / 255.0, green: 0xBD / 255.0, blue: 0xF8 / 255.0)
                ]
            )
        case .claude:
            return XHighChipBorderStyle(
                glowColor: Color(red: 0xFB / 255.0, green: 0x92 / 255.0, blue: 0x3C / 255.0),
                rimColors: [
                    Color(red: 0xFB / 255.0, green: 0xBF / 255.0, blue: 0x24 / 255.0),
                    Color(red: 0xF9 / 255.0, green: 0x73 / 255.0, blue: 0x16 / 255.0),
                    Color(red: 0xC2 / 255.0, green: 0x41 / 255.0, blue: 0x0C / 255.0),
                    Color(red: 0xFB / 255.0, green: 0xBF / 255.0, blue: 0x24 / 255.0)
                ]
            )
        case .orchestrator:
            return XHighChipBorderStyle(
                glowColor: Color(red: 0xCB / 255.0, green: 0xD5 / 255.0, blue: 0xE1 / 255.0),
                rimColors: [
                    Color(red: 0xE2 / 255.0, green: 0xE8 / 255.0, blue: 0xF0 / 255.0),
                    Color(red: 0x94 / 255.0, green: 0xA3 / 255.0, blue: 0xB8 / 255.0),
                    Color(red: 0x47 / 255.0, green: 0x55 / 255.0, blue: 0x69 / 255.0),
                    Color(red: 0xE2 / 255.0, green: 0xE8 / 255.0, blue: 0xF0 / 255.0)
                ]
            )
        case .other:
            return XHighChipBorderStyle(
                glowColor: Color(red: 0x2D / 255.0, green: 0xD4 / 255.0, blue: 0xBF / 255.0),
                rimColors: [
                    Color(red: 0x5E / 255.0, green: 0xEA / 255.0, blue: 0xD4 / 255.0),
                    Color(red: 0x14 / 255.0, green: 0xB8 / 255.0, blue: 0xA6 / 255.0),
                    Color(red: 0x0F / 255.0, green: 0x76 / 255.0, blue: 0x6E / 255.0),
                    Color(red: 0x5E / 255.0, green: 0xEA / 255.0, blue: 0xD4 / 255.0)
                ]
            )
        }
    }
}

public struct ModelSwitchChipButton: View {
    let displayName: String
    let foregroundColor: Color
    let backgroundColor: Color
    let borderColor: Color
    let providerKind: ModelProviderKind
    let activeModelID: String
    var isAnimating: Bool = false
    @Bindable var pickerState: ModelSlidePickerState
    let onToggle: () -> Void
    let onSelectModel: (String) -> Void
    var onChipInteracted: (() -> Void)? = nil
    var onLongPressUsed: (() -> Void)? = nil
    var onAnchorMounted: (() -> Void)? = nil

    @Environment(\.colorScheme) private var colorScheme
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @State private var isPressing: Bool = false

    public init(
        displayName: String,
        foregroundColor: Color,
        backgroundColor: Color,
        borderColor: Color,
        providerKind: ModelProviderKind,
        activeModelID: String,
        isAnimating: Bool = false,
        pickerState: ModelSlidePickerState,
        onToggle: @escaping () -> Void,
        onSelectModel: @escaping (String) -> Void,
        onChipInteracted: (() -> Void)? = nil,
        onLongPressUsed: (() -> Void)? = nil,
        onAnchorMounted: (() -> Void)? = nil
    ) {
        self.displayName = displayName
        self.foregroundColor = foregroundColor
        self.backgroundColor = backgroundColor
        self.borderColor = borderColor
        self.providerKind = providerKind
        self.activeModelID = activeModelID
        self.isAnimating = isAnimating
        self.pickerState = pickerState
        self.onToggle = onToggle
        self.onSelectModel = onSelectModel
        self.onChipInteracted = onChipInteracted
        self.onLongPressUsed = onLongPressUsed
        self.onAnchorMounted = onAnchorMounted
    }

    private var isXHighActive: Bool {
        ModelDefaultsLogic.effortRank(forID: activeModelID) == .extra
    }

    private var isActiveQuotaLow: Bool {
        let settings = AppSettings.shared
        guard settings.shouldShowModelPickerQuota else { return false }
        guard let pct = ModelPickerQuotaCache.shared.remainingPercent(
            forModelID: activeModelID,
            providerKind: providerKind,
            weekly: settings.modelPickerQuotaWeekly
        ) else { return false }
        return pct <= 20.0
    }

    public var body: some View {
        let isDark = colorScheme == .dark
        let xhighStyle = XHighChipBorderStyle.forProvider(providerKind)
        let isXHigh = isXHighActive
        let isQuotaLow = isActiveQuotaLow

        Text(displayName)
            .font(.system(size: 13, weight: isXHigh ? .semibold : .medium))
            .foregroundColor(foregroundColor)
            .padding(.horizontal, 11)
            .frame(height: 32)
            .background(backgroundColor)
            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
            .overlay {
                if isXHigh {
                    xhighChipShimmerBorder(style: xhighStyle, isDark: isDark)
                } else {
                    RoundedRectangle(cornerRadius: 10, style: .continuous)
                        .strokeBorder(borderColor, lineWidth: 1)
                }
            }
            .overlay(alignment: .topTrailing) {
                if isQuotaLow {
                    Circle()
                        .fill(Color(red: 229.0 / 255.0, green: 72.0 / 255.0, blue: 77.0 / 255.0))
                        .frame(width: 5.5, height: 5.5)
                        .overlay(
                            Circle()
                                .stroke(Color(uiColor: .systemBackground), lineWidth: 1)
                        )
                        .offset(x: -3, y: 3)
                        .allowsHitTesting(false)
                }
            }
            .scaleEffect(isPressing ? 0.96 : 1.0)
            .animation(.easeOut(duration: 0.12), value: isPressing)
            .contentShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
            .overlay {
                ChipLongPressSlideGestureOverlay(
                    isLongPressEnabled: true,
                    deferPressFeedbackInScrollView: true,
                    minimumPressDuration: 0.22,
                    anchorRectProvider: { pickerState.currentAnchorRectInRoot() },
                    coordinateSpaceViewProvider: { pickerState.rootCoordinateView },
                    onHostViewAttached: { view in
                        pickerState.anchorView = view
                        if let onAnchorMounted {
                            DispatchQueue.main.async {
                                onAnchorMounted()
                            }
                        }
                    },
                    onLongPressAnchorResolved: { rect in
                        pickerState.anchorRect = rect
                    },
                    onPressingChanged: { pressing in
                        isPressing = pressing
                        if pressing {
                            onChipInteracted?()
                        }
                    },
                    onTap: {
                        onChipInteracted?()
                        if pickerState.isPresented {
                            pickerState.dismiss()
                        } else {
                            onToggle()
                        }
                    },
                    onLongPressBegan: { point in
                        onLongPressUsed?()
                        if !pickerState.isPresented {
                            pickerState.open(activeModel: activeModelID)
                        }
                        pickerState.updateDrag(at: point)
                    },
                    onLongPressChanged: { point in
                        pickerState.updateDrag(at: point)
                    },
                    onLongPressEnded: {
                        pickerState.endDrag(onSelect: onSelectModel)
                    },
                    onLongPressCancelled: {
                        pickerState.dismiss()
                    }
                )
            }
            .accessibilityLabel("切换模型，当前 \(displayName)，长按上滑选择模型与思考强度")
    }

    @ViewBuilder
    private func xhighChipShimmerBorder(style: XHighChipBorderStyle, isDark: Bool) -> some View {
        if reduceMotion || !isAnimating {
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .strokeBorder(
                    LinearGradient(
                        colors: style.rimColors,
                        startPoint: .topLeading,
                        endPoint: .bottomTrailing
                    ),
                    lineWidth: 1.35
                )
        } else {
            XHighShimmerBorderView(
                providerKind: providerKind,
                rimColors: style.rimColors,
                glowColor: style.glowColor,
                isDark: isDark,
                isAnimating: isAnimating
            )
            .allowsHitTesting(false)
        }
    }
}

/// 零主线程刷新的 GPU 级锥形渐变流光边框（替代 24fps TimelineView + 离屏 shadow），
/// 仅在 Agent 运行/发送中以 15fps 旋转；空闲或切后台时停止动画，允许 ProMotion LTPO 回落至 1Hz。
private struct XHighShimmerBorderView: UIViewRepresentable {
    let providerKind: ModelProviderKind
    let rimColors: [Color]
    let glowColor: Color
    let isDark: Bool
    let isAnimating: Bool

    func makeUIView(context: Context) -> ShimmerUIView {
        let view = ShimmerUIView()
        view.apply(providerKind: providerKind, rimColors: rimColors, glowColor: glowColor, isDark: isDark, isAnimating: isAnimating)
        return view
    }

    func updateUIView(_ uiView: ShimmerUIView, context: Context) {
        uiView.apply(providerKind: providerKind, rimColors: rimColors, glowColor: glowColor, isDark: isDark, isAnimating: isAnimating)
    }

    final class ShimmerUIView: UIView {
        private let haloLayer = CAShapeLayer()
        private let shimmerHostLayer = CALayer()
        private let conicLayer = CAGradientLayer()
        private let rimMaskLayer = CAShapeLayer()
        private var lastProviderKind: ModelProviderKind?
        private var lastIsDark: Bool?
        private var lastLaidOutBounds: CGRect = .zero
        private var shouldAnimate: Bool = false
        private var isAppActive: Bool = UIApplication.shared.applicationState == .active
        private var lifecycleObservers: [NSObjectProtocol] = []

        override init(frame: CGRect) {
            super.init(frame: frame)
            isUserInteractionEnabled = false
            backgroundColor = .clear
            clipsToBounds = false

            haloLayer.fillColor = nil
            haloLayer.lineWidth = 2.8
            layer.addSublayer(haloLayer)

            conicLayer.type = .conic
            conicLayer.startPoint = CGPoint(x: 0.5, y: 0.5)
            conicLayer.endPoint = CGPoint(x: 1.0, y: 0.5)
            shimmerHostLayer.addSublayer(conicLayer)

            rimMaskLayer.fillColor = nil
            rimMaskLayer.strokeColor = UIColor.white.cgColor
            rimMaskLayer.lineWidth = 1.35
            shimmerHostLayer.mask = rimMaskLayer
            layer.addSublayer(shimmerHostLayer)

            let nc = NotificationCenter.default
            lifecycleObservers.append(
                nc.addObserver(forName: UIApplication.willResignActiveNotification, object: nil, queue: .main) { [weak self] _ in
                    self?.isAppActive = false
                    self?.syncAnimationState()
                }
            )
            lifecycleObservers.append(
                nc.addObserver(forName: UIApplication.didBecomeActiveNotification, object: nil, queue: .main) { [weak self] _ in
                    self?.isAppActive = true
                    self?.syncAnimationState()
                }
            )
        }

        deinit {
            let nc = NotificationCenter.default
            for obs in lifecycleObservers {
                nc.removeObserver(obs)
            }
        }

        required init?(coder: NSCoder) {
            fatalError("init(coder:) has not been implemented")
        }

        func apply(providerKind: ModelProviderKind, rimColors: [Color], glowColor: Color, isDark: Bool, isAnimating: Bool) {
            if lastProviderKind != providerKind || lastIsDark != isDark {
                lastProviderKind = providerKind
                lastIsDark = isDark
                CATransaction.begin()
                CATransaction.setDisableActions(true)
                conicLayer.colors = rimColors.map { UIColor($0).cgColor }
                haloLayer.strokeColor = UIColor(glowColor).withAlphaComponent(isDark ? 0.24 : 0.16).cgColor
                CATransaction.commit()
            }
            if shouldAnimate != isAnimating {
                shouldAnimate = isAnimating
                syncAnimationState()
            }
        }

        override func layoutSubviews() {
            super.layoutSubviews()
            guard bounds.width > 1, bounds.height > 1 else { return }
            guard bounds != lastLaidOutBounds else { return }
            lastLaidOutBounds = bounds

            CATransaction.begin()
            CATransaction.setDisableActions(true)
            let insetRect = bounds.insetBy(dx: 0.675, dy: 0.675)
            let path = UIBezierPath(roundedRect: insetRect, cornerRadius: 10).cgPath
            haloLayer.frame = bounds
            haloLayer.path = path
            shimmerHostLayer.frame = bounds
            rimMaskLayer.frame = bounds
            rimMaskLayer.path = path

            let diameter = ceil(hypot(bounds.width, bounds.height)) + 4
            conicLayer.bounds = CGRect(x: 0, y: 0, width: diameter, height: diameter)
            conicLayer.position = CGPoint(x: bounds.midX, y: bounds.midY)
            CATransaction.commit()
        }

        override func didMoveToWindow() {
            super.didMoveToWindow()
            syncAnimationState()
        }

        private func syncAnimationState() {
            if shouldAnimate && window != nil && isAppActive {
                startRotationIfNeeded()
            } else {
                conicLayer.removeAnimation(forKey: "xhighRimSpin")
            }
        }

        private func startRotationIfNeeded() {
            guard conicLayer.animation(forKey: "xhighRimSpin") == nil else { return }
            let spin = CABasicAnimation(keyPath: "transform.rotation.z")
            spin.fromValue = 0.0
            spin.toValue = Double.pi * 2.0
            spin.duration = 7.5
            spin.repeatCount = .infinity
            spin.isRemovedOnCompletion = false
            spin.preferredFrameRateRange = CAFrameRateRange(minimum: 10, maximum: 15, preferred: 15)
            conicLayer.add(spin, forKey: "xhighRimSpin")
        }
    }
}
