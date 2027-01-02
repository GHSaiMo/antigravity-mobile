import SwiftUI

public struct SwarmBannerView: View {
    public let brief: SwarmBrief
    public let onTap: () -> Void
    public let onDismiss: (() -> Void)?

    public init(brief: SwarmBrief, onTap: @escaping () -> Void, onDismiss: (() -> Void)? = nil) {
        self.brief = brief
        self.onTap = onTap
        self.onDismiss = onDismiss
    }

    private var showsIdleDismiss: Bool {
        brief.isIdle && onDismiss != nil
    }

    public var body: some View {
        HStack(spacing: 8) {
            Button(action: {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                onTap()
            }) {
                HStack(spacing: 8) {
                    SwarmPixelBeeView(
                        name: "coordinator",
                        pose: brief.workingCount > 0 ? .working : .landed,
                        size: 28
                    )

                    VStack(alignment: .leading, spacing: 3) {
                        Text(brief.title.isEmpty ? String(localized: "蜂群协作") : brief.title)
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundColor(.primary)
                            .lineLimit(1)

                        if !brief.phase.isEmpty && !brief.isIdle {
                            Text(brief.phase)
                                .font(.system(size: 10, weight: .bold))
                                .foregroundColor(SwarmTheme.accent)
                                .lineLimit(1)
                                .padding(.horizontal, 6)
                                .padding(.vertical, 1.5)
                                .background(SwarmTheme.accent.opacity(0.12))
                                .clipShape(Capsule())
                        }

                        HStack(spacing: 6) {
                            Text("\(brief.workingCount)/\(brief.totalMembers) 活跃")
                                .font(.system(size: 11))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .fixedSize(horizontal: true, vertical: false)

                            Text("·")
                                .font(.system(size: 11))
                                .foregroundColor(.secondary)

                            Text("#\(brief.latestSeq) 看板")
                                .font(.system(size: 11))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .fixedSize(horizontal: true, vertical: false)

                            if !brief.headline.isEmpty {
                                Text("· \(brief.headline)")
                                    .font(.system(size: 11))
                                    .foregroundColor(.secondary)
                                    .lineLimit(1)
                            }
                        }
                    }

                    Spacer(minLength: 4)

                    if brief.attentionCount > 0 {
                        HStack(spacing: 3) {
                            Image(systemName: "exclamationmark.triangle.fill")
                                .font(.system(size: 10))
                            Text("\(brief.attentionCount) 待关注")
                                .font(.system(size: 11, weight: .medium))
                                .lineLimit(1)
                        }
                        .foregroundColor(SwarmTheme.warnAmber)
                        .padding(.horizontal, 7)
                        .padding(.vertical, 3)
                        .background(SwarmTheme.warnAmber.opacity(0.12))
                        .clipShape(Capsule())
                        .fixedSize(horizontal: true, vertical: false)
                    }

                    if !showsIdleDismiss {
                        Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                            .font(.system(size: 12, weight: .semibold))
                            .foregroundColor(.secondary)
                    }
                }
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)

            if showsIdleDismiss, let onDismiss {
                Button(action: {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    onDismiss()
                }) {
                    Image(systemName: "xmark")
                        .font(.system(size: 10.5, weight: .bold))
                        .foregroundColor(.secondary)
                        .frame(width: 24, height: 24)
                        .background(Color(uiColor: .tertiarySystemFill))
                        .clipShape(Circle())
                        .frame(width: 34, height: 34)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel(String(localized: "隐藏蜂群横幅"))
            }
        }
        .padding(.leading, 12)
        .padding(.trailing, showsIdleDismiss ? 6 : 12)
        .padding(.vertical, 8)
        .background(.ultraThinMaterial)
        .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .stroke(brief.isIdle ? Color.primary.opacity(0.12) : SwarmTheme.accent.opacity(0.28), lineWidth: 0.8)
        )
    }
}
