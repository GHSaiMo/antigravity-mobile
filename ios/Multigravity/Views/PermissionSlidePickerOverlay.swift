import SwiftUI
import UIKit

public struct PermissionSlidePickerOption: Identifiable, Equatable {
    public let id: String // "inherit" | "strict" | "default" | "auto" | "turbo"
    public let title: String
    public let iconName: String
    public let accentColor: Color
    public let isGroupStart: Bool

    public init(
        id: String,
        title: String,
        iconName: String,
        accentColor: Color,
        isGroupStart: Bool = false
    ) {
        self.id = id
        self.title = title
        self.iconName = iconName
        self.accentColor = accentColor
        self.isGroupStart = isGroupStart
    }
}

@MainActor
@Observable
public final class PermissionSlidePickerState {
    public var isPresented: Bool = false
    public var isInteractiveTapMode: Bool = false
    public var anchorRect: CGRect = .zero
    @ObservationIgnored public weak var rootCoordinateView: UIView?
    public var containerSize: CGSize = .zero
    public var options: [PermissionSlidePickerOption] = []
    public var activeMode: String = "strict"
    public var isOverridden: Bool = false
    public var hoveredIndex: Int? = nil
    public var hasEnteredMenu: Bool = false

    private let selectionHaptic = UISelectionFeedbackGenerator()

    public static let cycleOrder: [String] = ["strict", "auto", "turbo"]

    public static func nextMode(after currentMode: String, consolidated: Bool = true) -> String {
        let order = consolidated ? ["strict", "auto", "turbo"] : ["strict", "default", "auto", "turbo"]
        let canonical = PermissionStateResponse.canonicalMode(from: currentMode)
        let normalized = (consolidated && canonical == "default") ? "strict" : canonical
        guard let idx = order.firstIndex(of: normalized) else {
            return order.first ?? "strict"
        }
        return order[(idx + 1) % order.count]
    }

    public static func tintColor(forMode mode: String) -> Color {
        switch mode.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
        case "turbo":
            return .orange
        case "auto":
            return .indigo
        case "default":
            return .teal
        case "inherit":
            return .blue
        default:
            return Color(red: 0.45, green: 0.50, blue: 0.58)
        }
    }

    public enum Layout {
        static let rowHeight: CGFloat = 34
        static let rowSpacing: CGFloat = 3
        static let cardPadding: CGFloat = 5
        static let cardMinWidth: CGFloat = 232
        static let cardMaxWidth: CGFloat = 312
        static let gapBetweenButtonAndMenu: CGFloat = 8
        static let horizontalMargin: CGFloat = 12
        static let topSafeMargin: CGFloat = 12
    }

    public init() {}

    public func open(effectiveMode: String, isOverridden: Bool, globalMode: String, consolidated: Bool = true, showSandbox: Bool = true) {
        let normalizedGlobal = PermissionStateResponse.canonicalMode(from: globalMode)
        let globalCompact = PermissionStateResponse.compactChipLabel(forMode: normalizedGlobal, consolidated: consolidated)
        var builtOptions: [PermissionSlidePickerOption] = [
            PermissionSlidePickerOption(
                id: "inherit",
                title: String(localized: "跟随全局默认 (\(globalCompact))"),
                iconName: "arrow.triangle.branch",
                accentColor: Self.tintColor(forMode: "inherit"),
                isGroupStart: false
            ),
            PermissionSlidePickerOption(
                id: "strict",
                title: PermissionStateResponse.localizedLabel(forMode: "strict", consolidated: consolidated, showSandbox: showSandbox),
                iconName: PermissionStateResponse.systemIcon(forMode: "strict"),
                accentColor: Self.tintColor(forMode: "strict"),
                isGroupStart: true
            )
        ]
        if !consolidated {
            builtOptions.append(
                PermissionSlidePickerOption(
                    id: "default",
                    title: String(localized: "默认沙箱"),
                    iconName: PermissionStateResponse.systemIcon(forMode: "default"),
                    accentColor: Self.tintColor(forMode: "default"),
                    isGroupStart: false
                )
            )
        }
        builtOptions.append(contentsOf: [
            PermissionSlidePickerOption(
                id: "auto",
                title: PermissionStateResponse.localizedLabel(forMode: "auto", consolidated: consolidated, showSandbox: showSandbox),
                iconName: PermissionStateResponse.systemIcon(forMode: "auto"),
                accentColor: Self.tintColor(forMode: "auto"),
                isGroupStart: false
            ),
            PermissionSlidePickerOption(
                id: "turbo",
                title: PermissionStateResponse.localizedLabel(forMode: "turbo", consolidated: consolidated, showSandbox: showSandbox),
                iconName: PermissionStateResponse.systemIcon(forMode: "turbo"),
                accentColor: Self.tintColor(forMode: "turbo"),
                isGroupStart: false
            )
        ])
        self.options = builtOptions
        let canonEff = PermissionStateResponse.canonicalMode(from: effectiveMode)
        self.activeMode = (consolidated && canonEff == "default") ? "strict" : canonEff
        self.isOverridden = isOverridden
        self.hoveredIndex = nil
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
        hoveredIndex = nil
        hasEnteredMenu = false
    }

    public func isSelectedOption(_ optionId: String) -> Bool {
        if optionId == "inherit" {
            return !isOverridden
        }
        return isOverridden && activeMode == optionId
    }

    public var cardSize: CGSize {
        let count = max(options.count, 1)
        let height = CGFloat(count) * Layout.rowHeight
            + CGFloat(max(0, count - 1)) * Layout.rowSpacing
            + Layout.cardPadding * 2
        let maxRoom = containerSize.width > 0
            ? max(180, containerSize.width - Layout.horizontalMargin * 2)
            : Layout.cardMaxWidth
        let upperWidth = min(Layout.cardMaxWidth, maxRoom)
        let preferredWidth = containerSize.width > 0 ? containerSize.width * 0.76 : Layout.cardMinWidth
        let width = min(upperWidth, max(min(Layout.cardMinWidth, upperWidth), preferredWidth))
        return CGSize(width: width, height: height)
    }

    public var cardRect: CGRect {
        let size = cardSize
        let maxLeftX = max(
            Layout.horizontalMargin,
            containerSize.width - size.width - Layout.horizontalMargin
        )
        let rawMinX = AppSettings.shared.isRTLLanguage ? (anchorRect.maxX - size.width) : anchorRect.minX
        let minX = containerSize.width > 0
            ? min(max(Layout.horizontalMargin, rawMinX), maxLeftX)
            : max(Layout.horizontalMargin, rawMinX)
        let minY = max(Layout.topSafeMargin, anchorRect.minY - Layout.gapBetweenButtonAndMenu - size.height)
        return CGRect(x: minX, y: minY, width: size.width, height: size.height)
    }

    public func updateDrag(at point: CGPoint) {
        guard isPresented, !options.isEmpty else { return }
        let rect = cardRect
        let hitRect = CGRect(
            x: rect.minX - 28,
            y: rect.minY - 24,
            width: rect.width + 56,
            height: rect.height + 30
        )
        if hitRect.contains(point) {
            hasEnteredMenu = true
            let localY = point.y - (rect.minY + Layout.cardPadding)
            let step = Layout.rowHeight + Layout.rowSpacing
            let idx = min(max(0, Int(floor(localY / step))), options.count - 1)
            if hoveredIndex != idx {
                hoveredIndex = idx
                selectionHaptic.selectionChanged()
            }
            return
        }

        if anchorRect.insetBy(dx: -16, dy: -12).contains(point) {
            clearHover()
            return
        }

        clearHover()
    }

    public func endDrag(onSelectMode: (String) -> Void) {
        guard isPresented else { return }
        if let idx = hoveredIndex, options.indices.contains(idx) {
            let chosen = options[idx]
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            if !isSelectedOption(chosen.id) {
                onSelectMode(chosen.id)
            }
            dismiss()
            return
        }

        if !hasEnteredMenu {
            isInteractiveTapMode = true
        } else {
            dismiss()
        }
    }

    private func clearHover() {
        if hoveredIndex != nil {
            hoveredIndex = nil
        }
    }
}

public struct PermissionSlidePickerOverlay: View {
    @Environment(\.layoutDirection) private var layoutDirection
    @Bindable var state: PermissionSlidePickerState
    var isRunning: Bool = false
    let onSelectMode: (String) -> Void

    public init(
        state: PermissionSlidePickerState,
        isRunning: Bool = false,
        onSelectMode: @escaping (String) -> Void
    ) {
        self.state = state
        self.isRunning = isRunning
        self.onSelectMode = onSelectMode
    }

    public var body: some View {
        if state.isPresented {
            ZStack(alignment: .topLeading) {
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

                let rect = state.cardRect
                if isRunning {
                    let maxPillWidth = state.containerSize.width > 0
                        ? max(160, state.containerSize.width - PermissionSlidePickerState.Layout.horizontalMargin * 2)
                        : rect.width
                    let pillAnchorWidth = min(rect.width, maxPillWidth)
                    let clampedMidX: CGFloat = {
                        guard state.containerSize.width > 0 else { return rect.midX }
                        let half = pillAnchorWidth / 2
                        let minCenter = PermissionSlidePickerState.Layout.horizontalMargin + half
                        let maxCenter = max(minCenter, state.containerSize.width - PermissionSlidePickerState.Layout.horizontalMargin - half)
                        return min(max(rect.midX, minCenter), maxCenter)
                    }()
                    HStack(spacing: 5) {
                        Image(systemName: "clock.arrow.circlepath")
                            .font(.system(size: 10.5, weight: .semibold))
                        Text("运行中 · 切换下轮生效")
                            .font(.system(size: 11, weight: .medium))
                            .lineLimit(1)
                            .minimumScaleFactor(0.84)
                    }
                    .environment(\.layoutDirection, layoutDirection)
                    .foregroundColor(.orange)
                    .padding(.horizontal, 10)
                    .padding(.vertical, 4)
                    .background(
                        ZStack {
                            Rectangle().fill(.ultraThinMaterial)
                            Color(uiColor: .systemBackground).opacity(0.80)
                            Color.orange.opacity(0.08)
                        }
                    )
                    .clipShape(Capsule())
                    .overlay(Capsule().stroke(Color.orange.opacity(0.28), lineWidth: 0.8))
                    .frame(maxWidth: maxPillWidth)
                    .position(x: clampedMidX, y: max(18, rect.minY - 16))
                    .allowsHitTesting(false)
                    .transition(.opacity)
                }

                menuCard(size: rect.size)
                    .environment(\.layoutDirection, layoutDirection)
                    .position(x: rect.midX, y: rect.midY)
                    .transition(
                        .asymmetric(
                            insertion: .opacity.combined(with: .scale(scale: 0.94, anchor: layoutDirection == .rightToLeft ? .bottomTrailing : .bottomLeading)),
                            removal: .opacity
                        )
                    )
            }
            .environment(\.layoutDirection, .leftToRight)
            .zIndex(500)
        }
    }

    @ViewBuilder
    private func menuCard(size: CGSize) -> some View {
        VStack(alignment: .leading, spacing: PermissionSlidePickerState.Layout.rowSpacing) {
            ForEach(Array(state.options.enumerated()), id: \.element.id) { index, option in
                let isHovered = state.hoveredIndex == index
                let isSelected = state.isSelectedOption(option.id)
                let rowColor = option.accentColor

                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    if !isSelected {
                        onSelectMode(option.id)
                    }
                    state.dismiss()
                } label: {
                    HStack(spacing: 8) {
                        ZStack {
                            RoundedRectangle(cornerRadius: 6, style: .continuous)
                                .fill(rowColor.opacity(0.15))
                                .frame(width: 22, height: 22)
                            Image(systemName: option.iconName)
                                .font(.system(size: 12, weight: .semibold))
                                .foregroundColor(rowColor)
                        }

                        Text(option.title)
                            .font(.system(size: 13.5, weight: (isHovered || isSelected) ? .semibold : .medium))
                            .foregroundColor(option.id == "turbo" && (isHovered || isSelected) ? .orange : .primary)
                            .lineLimit(1)
                            .minimumScaleFactor(0.82)

                        Spacer(minLength: 4)

                        if isSelected {
                            Image(systemName: "checkmark")
                                .font(.system(size: 11, weight: .bold))
                                .foregroundColor(rowColor)
                        }
                    }
                    .padding(.horizontal, 10)
                    .frame(maxWidth: .infinity)
                    .frame(height: PermissionSlidePickerState.Layout.rowHeight)
                    .background(rowBackground(color: rowColor, isHovered: isHovered, isSelected: isSelected))
                    .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                    .overlay(
                        RoundedRectangle(cornerRadius: 8, style: .continuous)
                            .stroke(
                                rowBorderColor(color: rowColor, isHovered: isHovered, isSelected: isSelected),
                                lineWidth: isHovered ? 1.25 : 1
                            )
                    )
                    .contentShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                }
                .contentShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                .buttonStyle(.plain)
                .overlay(alignment: .top) {
                    if option.isGroupStart {
                        Rectangle()
                            .fill(Color.primary.opacity(0.09))
                            .frame(height: 0.75)
                            .padding(.horizontal, 6)
                            .offset(y: -(PermissionSlidePickerState.Layout.rowSpacing / 2))
                            .allowsHitTesting(false)
                    }
                }
            }
        }
        .padding(PermissionSlidePickerState.Layout.cardPadding)
        .frame(width: size.width, height: size.height)
        .background(
            ZStack {
                Rectangle().fill(.ultraThinMaterial)
                Color(uiColor: .systemBackground).opacity(0.80)
            }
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

    private func rowBackground(color: Color, isHovered: Bool, isSelected: Bool) -> Color {
        if isHovered {
            return color.opacity(0.18)
        }
        if isSelected {
            return color.opacity(0.08)
        }
        return Color.clear
    }

    private func rowBorderColor(color: Color, isHovered: Bool, isSelected: Bool) -> Color {
        if isHovered {
            return color.opacity(0.55)
        }
        if isSelected {
            return color.opacity(0.28)
        }
        return Color.clear
    }
}

public struct PermissionChipButton: View {
    let effectiveMode: String
    let compactLabel: String
    let isOverridden: Bool
    let globalMode: String
    let showSandbox: Bool
    @Bindable var pickerState: PermissionSlidePickerState
    let onCycleMode: () -> Void
    let onSelectMode: (String) -> Void
    var onWillOpen: (() -> Void)? = nil

    @State private var isPressing: Bool = false

    public init(
        effectiveMode: String,
        compactLabel: String,
        isOverridden: Bool,
        globalMode: String,
        showSandbox: Bool = true,
        pickerState: PermissionSlidePickerState,
        onCycleMode: @escaping () -> Void,
        onSelectMode: @escaping (String) -> Void,
        onWillOpen: (() -> Void)? = nil
    ) {
        self.effectiveMode = effectiveMode
        self.compactLabel = compactLabel
        self.isOverridden = isOverridden
        self.globalMode = globalMode
        self.showSandbox = showSandbox
        self.pickerState = pickerState
        self.onCycleMode = onCycleMode
        self.onSelectMode = onSelectMode
        self.onWillOpen = onWillOpen
    }

    private var tintColor: Color {
        PermissionSlidePickerState.tintColor(forMode: effectiveMode)
    }

    public var body: some View {
        HStack(spacing: 5) {
            Image(systemName: PermissionStateResponse.systemIcon(forMode: effectiveMode))
                .font(.system(size: 11.5, weight: .semibold))
                .foregroundStyle(effectiveMode == "turbo" ? Color.orange : (isOverridden ? tintColor : Color.secondary))

            Text(compactLabel)
                .font(.system(size: 13, weight: isOverridden ? .semibold : .medium))
                .foregroundStyle(effectiveMode == "turbo" ? Color.orange : Color.primary)
                .lineLimit(1)
                .fixedSize(horizontal: true, vertical: false)

            if isOverridden {
                Circle()
                    .fill(tintColor)
                    .frame(width: 5, height: 5)
            }
        }
        .padding(.horizontal, 9.5)
        .frame(height: 32)
        .background(
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .fill(
                    isOverridden
                        ? tintColor.opacity(effectiveMode == "turbo" ? 0.13 : 0.10)
                        : Color(uiColor: .secondarySystemBackground)
                )
        )
        .overlay(
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .stroke(
                    isOverridden
                        ? tintColor.opacity(effectiveMode == "turbo" ? 0.45 : 0.35)
                        : Color.secondary.opacity(0.25),
                    lineWidth: 1
                )
        )
        .scaleEffect(isPressing ? 0.96 : 1.0)
        .animation(.easeOut(duration: 0.12), value: isPressing)
        .animation(.easeInOut(duration: 0.15), value: effectiveMode)
        .animation(.easeInOut(duration: 0.15), value: isOverridden)
        .contentShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        .overlay {
            ChipLongPressSlideGestureOverlay(
                isLongPressEnabled: true,
                deferPressFeedbackInScrollView: true,
                minimumPressDuration: 0.22,
                anchorRectProvider: { pickerState.anchorRect },
                coordinateSpaceViewProvider: { pickerState.rootCoordinateView },
                onLongPressAnchorResolved: { rect in
                    pickerState.anchorRect = rect
                },
                onPressingChanged: { pressing in
                    isPressing = pressing
                },
                onTap: {
                    if pickerState.isPresented {
                        pickerState.dismiss()
                    } else {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        onCycleMode()
                    }
                },
                onLongPressBegan: { point in
                    if !pickerState.isPresented {
                        onWillOpen?()
                        pickerState.open(
                            effectiveMode: effectiveMode,
                            isOverridden: isOverridden,
                            globalMode: globalMode,
                            showSandbox: showSandbox
                        )
                    }
                    pickerState.updateDrag(at: point)
                },
                onLongPressChanged: { point in
                    pickerState.updateDrag(at: point)
                },
                onLongPressEnded: {
                    pickerState.endDrag(onSelectMode: onSelectMode)
                },
                onLongPressCancelled: {
                    pickerState.dismiss()
                }
            )
        }
        .accessibilityLabel(String(localized: "当前对话审核模式：\(compactLabel)"))
        .accessibilityHint(String(localized: "轻点循环切换三种权限，长按上滑快速选择"))
    }
}
