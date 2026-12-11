import SwiftUI
import UIKit

// MARK: - Scroll Role Compatibility

enum MgyScrollRole {
    case initialOffset
    case sizeChanges
    case alignment

    @available(iOS 18.0, *)
    var swiftUIRole: ScrollAnchorRole {
        switch self {
        case .initialOffset: return .initialOffset
        case .sizeChanges: return .sizeChanges
        case .alignment: return .alignment
        }
    }
}

// MARK: - iOS 16 Compatibility View Modifiers

private struct MgyOnChangeZeroArgModifier<V: Equatable>: ViewModifier {
    let value: V
    let initial: Bool
    let action: () -> Void

    @State private var didAppear = false

    func body(content: Content) -> some View {
        content
            .onAppear {
                guard !didAppear else { return }
                didAppear = true
                if initial {
                    action()
                }
            }
            .onChange(of: value) { _ in
                action()
            }
    }
}

private struct MgyOnChangeTwoArgModifier<V: Equatable>: ViewModifier {
    let value: V
    let initial: Bool
    let action: (_ oldValue: V, _ newValue: V) -> Void

    @State private var previousValue: V
    @State private var didAppear = false

    init(value: V, initial: Bool, action: @escaping (_ oldValue: V, _ newValue: V) -> Void) {
        self.value = value
        self.initial = initial
        self.action = action
        _previousValue = State(initialValue: value)
    }

    func body(content: Content) -> some View {
        content
            .onAppear {
                guard !didAppear else { return }
                didAppear = true
                previousValue = value
                if initial {
                    action(value, value)
                }
            }
            .onChange(of: value) { newValue in
                let oldValue = previousValue
                previousValue = newValue
                action(oldValue, newValue)
            }
    }
}

/// Clears the opaque modal host view background on iOS 16.0–16.3 where `.presentationBackground(.clear)` is unavailable.
private struct MgyClearFullScreenBackgroundView: UIViewRepresentable {
    final class ClearHostView: UIView {
        override func didMoveToWindow() {
            super.didMoveToWindow()
            clearAncestorPresentationBackground()
            DispatchQueue.main.async { [weak self] in
                self?.clearAncestorPresentationBackground()
            }
        }

        override func layoutSubviews() {
            super.layoutSubviews()
            clearAncestorPresentationBackground()
        }

        private func clearAncestorPresentationBackground() {
            backgroundColor = .clear
            isOpaque = false
            superview?.backgroundColor = .clear
            superview?.isOpaque = false
            if let hostingRoot = superview?.superview {
                hostingRoot.backgroundColor = .clear
                hostingRoot.isOpaque = false
            }
            var responder: UIResponder? = next
            while let current = responder {
                if let vc = current as? UIViewController {
                    vc.view.backgroundColor = .clear
                    vc.view.isOpaque = false
                    break
                }
                if let view = current as? UIView {
                    view.backgroundColor = .clear
                    view.isOpaque = false
                }
                responder = current.next
            }
        }
    }

    func makeUIView(context: Context) -> ClearHostView {
        let view = ClearHostView()
        view.backgroundColor = .clear
        view.isOpaque = false
        view.isUserInteractionEnabled = false
        return view
    }

    func updateUIView(_ uiView: ClearHostView, context: Context) {
        uiView.backgroundColor = .clear
    }
}

extension View {
    @ViewBuilder
    func mgyOnChange<V: Equatable>(
        of value: V,
        initial: Bool = false,
        _ action: @escaping () -> Void
    ) -> some View {
        if #available(iOS 17.0, *) {
            self.onChange(of: value, initial: initial, action)
        } else {
            self.modifier(MgyOnChangeZeroArgModifier(value: value, initial: initial, action: action))
        }
    }

    @ViewBuilder
    func mgyOnChange<V: Equatable>(
        of value: V,
        initial: Bool = false,
        _ action: @escaping (_ oldValue: V, _ newValue: V) -> Void
    ) -> some View {
        if #available(iOS 17.0, *) {
            self.onChange(of: value, initial: initial, action)
        } else {
            self.modifier(MgyOnChangeTwoArgModifier(value: value, initial: initial, action: action))
        }
    }

    @ViewBuilder
    func mgyClearFullScreenBackground() -> some View {
        if #available(iOS 16.4, *) {
            self.presentationBackground(.clear)
        } else {
            self.background(MgyClearFullScreenBackgroundView())
        }
    }

    @ViewBuilder
    func mgyPresentationBackground<S: ShapeStyle>(_ style: S) -> some View {
        if #available(iOS 16.4, *) {
            self.presentationBackground(style)
        } else {
            self
        }
    }

    @ViewBuilder
    func mgyPresentationCornerRadius(_ radius: CGFloat?) -> some View {
        if #available(iOS 16.4, *) {
            self.presentationCornerRadius(radius)
        } else {
            self
        }
    }

    @ViewBuilder
    func mgyScrollBounceBasedOnSize(axes: Axis.Set = [.vertical]) -> some View {
        if #available(iOS 16.4, *) {
            self.scrollBounceBehavior(.basedOnSize, axes: axes)
        } else {
            self
        }
    }

    @ViewBuilder
    func mgyPresentationSizingPage() -> some View {
        if #available(iOS 18.0, *) {
            self.presentationSizing(.page)
        } else {
            self
        }
    }

    @ViewBuilder
    func mgyListSectionSpacing(_ spacing: CGFloat) -> some View {
        if #available(iOS 17.0, *) {
            self.listSectionSpacing(spacing)
        } else {
            self
        }
    }

    @ViewBuilder
    func mgyScrollTargetLayout(isEnabled: Bool = true) -> some View {
        if #available(iOS 17.0, *) {
            self.scrollTargetLayout(isEnabled: isEnabled)
        } else {
            self
        }
    }

    @ViewBuilder
    func mgyDefaultScrollAnchor(_ anchor: UnitPoint?) -> some View {
        if #available(iOS 17.0, *) {
            self.defaultScrollAnchor(anchor)
        } else {
            self
        }
    }

    @ViewBuilder
    func mgyDefaultScrollAnchor(_ anchor: UnitPoint?, for role: MgyScrollRole) -> some View {
        if #available(iOS 18.0, *) {
            self.defaultScrollAnchor(anchor, for: role.swiftUIRole)
        } else {
            self
        }
    }
}

// MARK: - ContentUnavailableView Compatibility (iOS 16+)

private struct MgyContentUnavailableLabelStyle: LabelStyle {
    func makeBody(configuration: Configuration) -> some View {
        VStack(spacing: 12) {
            configuration.icon
                .font(.system(size: 42, weight: .regular))
                .foregroundStyle(.secondary)
            configuration.title
                .font(.title2.weight(.bold))
                .foregroundStyle(.primary)
                .multilineTextAlignment(.center)
        }
    }
}

struct MgyOptionalTextView: View {
    let text: Text?

    var body: some View {
        if let text {
            text
        }
    }
}

struct MgyContentUnavailableView<Label: View, Description: View, Actions: View>: View {
    private let label: Label
    private let description: Description
    private let actions: Actions

    init(
        @ViewBuilder label: () -> Label,
        @ViewBuilder description: () -> Description,
        @ViewBuilder actions: () -> Actions
    ) {
        self.label = label()
        self.description = description()
        self.actions = actions()
    }

    var body: some View {
        if #available(iOS 17.0, *) {
            ContentUnavailableView {
                label
            } description: {
                description
            } actions: {
                actions
            }
        } else {
            VStack(spacing: 12) {
                label
                    .labelStyle(MgyContentUnavailableLabelStyle())

                description
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
                    .multilineTextAlignment(.center)

                actions
                    .padding(.top, 4)
            }
            .padding(.horizontal, 32)
            .padding(.vertical, 24)
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
    }
}

extension MgyContentUnavailableView where Actions == EmptyView {
    init(
        @ViewBuilder label: () -> Label,
        @ViewBuilder description: () -> Description
    ) {
        self.init(label: label, description: description, actions: { EmptyView() })
    }
}

extension MgyContentUnavailableView where Label == SwiftUI.Label<Text, Image>, Description == MgyOptionalTextView, Actions == EmptyView {
    init(_ title: LocalizedStringKey, systemImage: String, description: Text? = nil) {
        self.init(
            label: { SwiftUI.Label(title, systemImage: systemImage) },
            description: { MgyOptionalTextView(text: description) },
            actions: { EmptyView() }
        )
    }

    init<S: StringProtocol>(_ title: S, systemImage: String, description: Text? = nil) {
        self.init(
            label: { SwiftUI.Label(title, systemImage: systemImage) },
            description: { MgyOptionalTextView(text: description) },
            actions: { EmptyView() }
        )
    }
}
