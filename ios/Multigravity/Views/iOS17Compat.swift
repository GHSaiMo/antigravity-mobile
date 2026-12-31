import SwiftUI

// MARK: - iOS 17 Compatibility Helpers (iOS 18+ SwiftUI API & SF Symbol Fallbacks)

enum MgySymbol {
    static var expandAll: String {
        if #available(iOS 18.0, *) { return "chevron.down.2" }
        return "rectangle.expand.vertical"
    }

    static var collapseAll: String {
        if #available(iOS 18.0, *) { return "chevron.up.2" }
        return "rectangle.compress.vertical"
    }

    static var jumpToTop: String {
        if #available(iOS 18.0, *) { return "chevron.up.2" }
        return "arrow.up.to.line.compact"
    }

    static var jumpToBottom: String {
        if #available(iOS 18.0, *) { return "chevron.down.2" }
        return "arrow.down.to.line.compact"
    }
}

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

struct MgyPresentationSizingPageModifier: ViewModifier {
    func body(content: Content) -> some View {
        if #available(iOS 18.0, *) {
            content.presentationSizing(.page)
        } else {
            content
        }
    }
}

struct MgyDefaultScrollAnchorModifier: ViewModifier {
    let anchor: UnitPoint?
    let role: MgyScrollRole

    func body(content: Content) -> some View {
        if #available(iOS 18.0, *) {
            content.defaultScrollAnchor(anchor, for: role.swiftUIRole)
        } else {
            content
        }
    }
}

extension View {
    func mgyPresentationSizingPage() -> ModifiedContent<Self, MgyPresentationSizingPageModifier> {
        modifier(MgyPresentationSizingPageModifier())
    }

    func mgyDefaultScrollAnchor(_ anchor: UnitPoint?, for role: MgyScrollRole) -> ModifiedContent<Self, MgyDefaultScrollAnchorModifier> {
        modifier(MgyDefaultScrollAnchorModifier(anchor: anchor, role: role))
    }
}
