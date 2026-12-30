import SwiftUI
import UIKit

/// 统一发送键长按上滑菜单动作（自上而下固定排布：立即发送 → 队列发送 → 定时发送）。
public enum SendSlideAction: String, CaseIterable, Identifiable, Sendable, Equatable {
    case immediate
    case queue
    case schedule

    public var id: String { rawValue }

    public var title: String {
        switch self {
        case .immediate:
            return String(localized: "立即发送")
        case .queue:
            return String(localized: "队列发送")
        case .schedule:
            return String(localized: "定时发送")
        }
    }

    public var iconName: String {
        switch self {
        case .immediate:
            return "bolt.fill"
        case .queue:
            return "text.append"
        case .schedule:
            return "clock.fill"
        }
    }

    public func accentColor(for colorScheme: ColorScheme) -> Color {
        switch self {
        case .immediate:
            return colorScheme == .dark
                ? Color(red: 0.96, green: 0.62, blue: 0.08)
                : Color(red: 0.85, green: 0.47, blue: 0.02)
        case .queue:
            return Color.indigo
        case .schedule:
            return colorScheme == .dark
                ? Color(red: 0.12, green: 0.78, blue: 0.70)
                : Color(red: 0.05, green: 0.58, blue: 0.53)
        }
    }
}

/// 打开发送键上滑菜单时的实时能力快照。
public struct SendSlidePickerOptions: Equatable, Sendable {
    public let canQueue: Bool
    public let canSchedule: Bool
    public let defaultAction: SendSlideAction

    public init(canQueue: Bool, canSchedule: Bool, isImmediateDeliveryStrategy: Bool) {
        self.canQueue = canQueue
        self.canSchedule = canSchedule
        self.defaultAction = (canQueue && !isImmediateDeliveryStrategy) ? .queue : .immediate
    }

    public static let idleDefault = SendSlidePickerOptions(
        canQueue: false,
        canSchedule: true,
        isImmediateDeliveryStrategy: false
    )

    public func isEnabled(_ action: SendSlideAction) -> Bool {
        switch action {
        case .immediate:
            return true
        case .queue:
            return canQueue
        case .schedule:
            return canSchedule
        }
    }

    public func disabledHint(for action: SendSlideAction) -> String? {
        guard !isEnabled(action) else { return nil }
        switch action {
        case .immediate:
            return nil
        case .queue:
            return String(localized: "运行中可用")
        case .schedule:
            return String(localized: "暂不可用")
        }
    }
}

@MainActor
@Observable
public final class SendSlidePickerState {
    public var isPresented: Bool = false
    public var isInteractiveTapMode: Bool = false
    public var anchorRect: CGRect = .zero
    @ObservationIgnored public weak var rootCoordinateView: UIView?
    public var containerSize: CGSize = .zero
    public var hoveredAction: SendSlideAction? = nil
    public var hasEnteredMenu: Bool = false
    public var options: SendSlidePickerOptions = .idleDefault

    private let selectionHaptic = UISelectionFeedbackGenerator()

    public enum Layout {
        static let rowHeight: CGFloat = 42
        static let rowSpacing: CGFloat = 4
        static let cardPadding: CGFloat = 6
        static let cardWidth: CGFloat = 212
        static let gapBetweenButtonAndMenu: CGFloat = 10
        static let horizontalMargin: CGFloat = 12
        static let topSafeMargin: CGFloat = 12
    }

    public init() {}

    public func open(options: SendSlidePickerOptions) {
        self.options = options
        self.hoveredAction = nil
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
        hoveredAction = nil
        hasEnteredMenu = false
    }

    public var cardSize: CGSize {
        let count = SendSlideAction.allCases.count
        let height = CGFloat(count) * Layout.rowHeight
            + CGFloat(count - 1) * Layout.rowSpacing
            + Layout.cardPadding * 2
        return CGSize(width: Layout.cardWidth, height: height)
    }

    public var cardRect: CGRect {
        let size = cardSize
        let maxLeftX = max(
            Layout.horizontalMargin,
            containerSize.width - size.width - Layout.horizontalMargin
        )
        // 右下角发送键：LTR 右对齐发送键右缘，RTL 左对齐发送键左缘
        let rawMinX = AppSettings.shared.isRTLLanguage
            ? anchorRect.minX
            : (anchorRect.maxX - size.width)
        let minX = containerSize.width > 0
            ? min(max(Layout.horizontalMargin, rawMinX), maxLeftX)
            : max(Layout.horizontalMargin, rawMinX)
        let minY = max(Layout.topSafeMargin, anchorRect.minY - Layout.gapBetweenButtonAndMenu - size.height)
        return CGRect(x: minX, y: minY, width: size.width, height: size.height)
    }

    public func updateDrag(at point: CGPoint) {
        guard isPresented else { return }
        let rect = cardRect
        let hitRect = CGRect(
            x: rect.minX - 28,
            y: rect.minY - 24,
            width: rect.width + 56,
            height: rect.height + 34
        )
        if hitRect.contains(point) {
            hasEnteredMenu = true
            let actions = SendSlideAction.allCases
            let localY = point.y - (rect.minY + Layout.cardPadding)
            let step = Layout.rowHeight + Layout.rowSpacing
            let idx = min(max(0, Int(floor(localY / step))), actions.count - 1)
            let candidate = actions[idx]
            if options.isEnabled(candidate) {
                if hoveredAction != candidate {
                    hoveredAction = candidate
                    selectionHaptic.selectionChanged()
                }
            } else {
                clearHover()
            }
            return
        }

        if anchorRect.insetBy(dx: -16, dy: -12).contains(point) {
            clearHover()
            return
        }

        clearHover()
    }

    public func endDrag(onSelect: (SendSlideAction) -> Void) {
        guard isPresented else { return }
        if let chosen = hoveredAction, options.isEnabled(chosen) {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            dismiss()
            onSelect(chosen)
            return
        }

        if !hasEnteredMenu {
            isInteractiveTapMode = true
        } else {
            dismiss()
        }
    }

    private func clearHover() {
        if hoveredAction != nil {
            hoveredAction = nil
        }
    }
}

public struct SendSlidePickerOverlay: View {
    @Environment(\.colorScheme) private var colorScheme
    @Environment(\.layoutDirection) private var layoutDirection
    @Bindable var state: SendSlidePickerState
    let onSelect: (SendSlideAction) -> Void

    public init(state: SendSlidePickerState, onSelect: @escaping (SendSlideAction) -> Void) {
        self.state = state
        self.onSelect = onSelect
    }

    public var body: some View {
        ZStack(alignment: .topLeading) {
            // 始终挂载坐标系锚点并同步容器尺寸，使经典输入栏、悬浮输入栏与全屏展开输入栏共享绝对一致的坐标空间。
            CoordinateSpaceAnchorView { view in
                state.rootCoordinateView = view
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .allowsHitTesting(false)

            if state.isPresented {
                Color.clear
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                    .background(
                        Color.black.opacity(state.isInteractiveTapMode ? 0.10 : 0.04)
                            .ignoresSafeArea()
                    )
                    .contentShape(Rectangle())
                    .onTapGesture {
                        state.dismiss()
                    }

                let rect = state.cardRect
                VStack(alignment: .leading, spacing: SendSlidePickerState.Layout.rowSpacing) {
                    ForEach(SendSlideAction.allCases) { action in
                        let enabled = state.options.isEnabled(action)
                        let isHovered = enabled && state.hoveredAction == action
                        let isDefault = enabled && state.options.defaultAction == action
                        let accent = action.accentColor(for: colorScheme)
                        let disabledHint = state.options.disabledHint(for: action)

                        Button {
                            guard enabled else { return }
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            state.dismiss()
                            onSelect(action)
                        } label: {
                            HStack(spacing: 9) {
                                ZStack {
                                    RoundedRectangle(cornerRadius: 7, style: .continuous)
                                        .fill(
                                            enabled
                                                ? accent.opacity(isHovered ? 0.22 : 0.14)
                                                : Color.secondary.opacity(0.10)
                                        )
                                        .frame(width: 26, height: 26)
                                    Image(systemName: action.iconName)
                                        .font(.system(size: 12.5, weight: .semibold))
                                        .foregroundColor(enabled ? accent : Color(uiColor: .tertiaryLabel))
                                }

                                Text(action.title)
                                    .font(.system(size: 13.5, weight: isHovered ? .semibold : .medium))
                                    .foregroundColor(enabled ? .primary : Color(uiColor: .tertiaryLabel))
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.82)

                                Spacer(minLength: 4)

                                if let disabledHint {
                                    Text(disabledHint)
                                        .font(.system(size: 10.5, weight: .medium))
                                        .foregroundColor(Color(uiColor: .tertiaryLabel))
                                        .lineLimit(1)
                                        .minimumScaleFactor(0.8)
                                } else if isDefault {
                                    Text(String(localized: "默认"))
                                        .font(.system(size: 10.5, weight: .medium))
                                        .foregroundColor(.secondary)
                                        .padding(.horizontal, 6)
                                        .padding(.vertical, 2)
                                        .background(
                                            Capsule()
                                                .fill(Color.primary.opacity(colorScheme == .dark ? 0.10 : 0.06))
                                        )
                                        .lineLimit(1)
                                }
                            }
                            .padding(.horizontal, 9)
                            .frame(maxWidth: .infinity)
                            .frame(height: SendSlidePickerState.Layout.rowHeight)
                            .background(
                                isHovered
                                    ? accent.opacity(colorScheme == .dark ? 0.20 : 0.13)
                                    : Color.clear
                            )
                            .clipShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
                            .overlay(
                                RoundedRectangle(cornerRadius: 9, style: .continuous)
                                    .stroke(
                                        isHovered ? accent.opacity(0.45) : Color.clear,
                                        lineWidth: 1
                                    )
                            )
                            .opacity(enabled ? 1.0 : 0.52)
                            .contentShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
                        }
                        .disabled(!enabled)
                        .buttonStyle(.plain)
                    }
                }
                .padding(SendSlidePickerState.Layout.cardPadding)
                .frame(width: rect.width, height: rect.height)
                .background(
                    RoundedRectangle(cornerRadius: 14, style: .continuous)
                        .fill(Color(uiColor: .secondarySystemGroupedBackground).opacity(0.97))
                        .contentShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
                        .onTapGesture {}
                        .accessibilityHidden(true)
                )
                .overlay(
                    RoundedRectangle(cornerRadius: 14, style: .continuous)
                        .stroke(Color.secondary.opacity(0.24), lineWidth: 1)
                )
                .shadow(color: Color.black.opacity(0.16), radius: 12, x: 0, y: 4)
                .environment(\.layoutDirection, layoutDirection)
                .offset(x: rect.minX, y: rect.minY)
                .transition(.asymmetric(
                    insertion: .scale(
                        scale: 0.92,
                        anchor: layoutDirection == .rightToLeft ? .bottomLeading : .bottomTrailing
                    ).combined(with: .opacity),
                    removal: .opacity
                ))
            }
        }
        .environment(\.layoutDirection, .leftToRight)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .onGeometryChange(for: CGSize.self) { proxy in
            CGSize(width: proxy.size.width.rounded(), height: proxy.size.height.rounded())
        } action: { newSize in
            if state.containerSize != newSize {
                state.containerSize = newSize
            }
        }
        .ignoresSafeArea(.container, edges: .bottom)
        .allowsHitTesting(state.isPresented)
        .zIndex(520)
    }
}
