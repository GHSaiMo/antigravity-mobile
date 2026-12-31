import SwiftUI

/// Compatibility wrapper for iOS 26+ `GlassEffectContainer` that passes content through unchanged on iOS 18.
struct GlassEffectContainerCompat<Content: View>: View {
    let spacing: CGFloat?
    @ViewBuilder let content: () -> Content

    init(spacing: CGFloat? = nil, @ViewBuilder content: @escaping () -> Content) {
        self.spacing = spacing
        self.content = content
    }

    var body: some View {
        if #available(iOS 26.0, *) {
            if let spacing {
                GlassEffectContainer(spacing: spacing) {
                    content()
                }
            } else {
                GlassEffectContainer {
                    content()
                }
            }
        } else {
            content()
        }
    }
}

struct MgyGlassCapsuleModifier: ViewModifier {
    let tint: Color?
    let interactive: Bool

    func body(content: Content) -> some View {
        if #available(iOS 26.0, *) {
            if let tint {
                content.glassEffect(
                    interactive ? .regular.tint(tint).interactive() : .regular.tint(tint),
                    in: .capsule
                )
            } else {
                content.glassEffect(
                    interactive ? .regular.interactive() : .regular,
                    in: .capsule
                )
            }
        } else {
            content
                .background {
                    ZStack {
                        Capsule().fill(.regularMaterial)
                        if let tint {
                            Capsule().fill(tint)
                        }
                    }
                }
                .overlay {
                    Capsule()
                        .strokeBorder(Color.primary.opacity(0.12), lineWidth: 0.5)
                }
                .shadow(color: Color.black.opacity(0.10), radius: 8, x: 0, y: 3)
        }
    }
}

struct MgyGlassCircleModifier: ViewModifier {
    let tint: Color?
    let interactive: Bool

    func body(content: Content) -> some View {
        if #available(iOS 26.0, *) {
            if let tint {
                content.glassEffect(
                    interactive ? .regular.tint(tint).interactive() : .regular.tint(tint),
                    in: .circle
                )
            } else {
                content.glassEffect(
                    interactive ? .regular.interactive() : .regular,
                    in: .circle
                )
            }
        } else {
            content
                .background {
                    ZStack {
                        Circle().fill(.regularMaterial)
                        if let tint {
                            Circle().fill(tint)
                        }
                    }
                }
                .overlay {
                    Circle()
                        .strokeBorder(Color.primary.opacity(0.12), lineWidth: 0.5)
                }
                .shadow(color: Color.black.opacity(0.10), radius: 8, x: 0, y: 3)
        }
    }
}

struct MgyGlassButtonStyleModifier: ViewModifier {
    let prominent: Bool

    func body(content: Content) -> some View {
        if #available(iOS 26.0, *) {
            if prominent {
                content.buttonStyle(.glassProminent)
            } else {
                content.buttonStyle(.glass)
            }
        } else {
            if prominent {
                content.buttonStyle(.borderedProminent)
                    .buttonBorderShape(.capsule)
            } else {
                content.buttonStyle(.bordered)
                    .buttonBorderShape(.capsule)
            }
        }
    }
}

extension View {
    /// Applies native Liquid Glass capsule styling on iOS 26+ and a frosted material capsule fallback on iOS 18.
    func mgyGlassCapsule(tint: Color? = nil, interactive: Bool = true) -> ModifiedContent<Self, MgyGlassCapsuleModifier> {
        modifier(MgyGlassCapsuleModifier(tint: tint, interactive: interactive))
    }

    /// Applies native Liquid Glass circle styling on iOS 26+ and a frosted material circle fallback on iOS 18.
    func mgyGlassCircle(tint: Color? = nil, interactive: Bool = true) -> ModifiedContent<Self, MgyGlassCircleModifier> {
        modifier(MgyGlassCircleModifier(tint: tint, interactive: interactive))
    }

    /// Applies `.glass` / `.glassProminent` button style on iOS 26+ and capsule `.bordered` / `.borderedProminent` on iOS 18.
    func mgyGlassButtonStyle(prominent: Bool = false) -> ModifiedContent<Self, MgyGlassButtonStyleModifier> {
        modifier(MgyGlassButtonStyleModifier(prominent: prominent))
    }
}
