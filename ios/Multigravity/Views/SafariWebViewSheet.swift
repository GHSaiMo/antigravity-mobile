import SwiftUI
import SafariServices

/// 应用内 Safari 沉浸式安全浏览器（保留 Safari Cookie、钥匙串密码自动填充与 Reader 阅读模式）。
/// 以全屏原生 `SFSafariViewController` 展示，避免与系统状态栏及灵动岛重叠；
/// 同时在底部右侧拇指热区悬浮一枚可随时收起的液态玻璃胶囊，支持一键切换至 iOS 系统默认浏览器
/// （Chrome / Arc / Brave / Firefox / Edge / Safari 等），并在系统分享面板中保留「在默认浏览器中打开」动作项。
public struct SafariWebViewSheet: View {
    public let url: URL
    public let onDismiss: (() -> Void)?

    @Environment(\.dismiss) private var dismiss
    @Environment(\.horizontalSizeClass) private var horizontalSizeClass
    @Environment(\.verticalSizeClass) private var verticalSizeClass

    @State private var currentURL: URL
    @State private var isDefaultBrowserPillVisible: Bool = true

    public init(url: URL, onDismiss: (() -> Void)? = nil) {
        self.url = url
        self.onDismiss = onDismiss
        self._currentURL = State(initialValue: url)
    }

    private var pillBottomPadding: CGFloat {
        // iPad and iPhone landscape place SFSafariViewController's toolbar at the top,
        // leaving the bottom-trailing corner free; iPhone portrait floats cleanly above
        // the native bottom Liquid Glass toolbar.
        (horizontalSizeClass == .regular || verticalSizeClass == .compact) ? 20 : 64
    }

    private func dismissSheet() {
        if let onDismiss {
            onDismiss()
        } else {
            dismiss()
        }
    }

    private static func isAllowedWebURL(_ url: URL) -> Bool {
        guard let scheme = url.scheme?.lowercased(),
              (scheme == "http" || scheme == "https"),
              let host = url.host,
              !host.isEmpty else {
            return false
        }
        return true
    }

    public var body: some View {
        ZStack(alignment: .bottomTrailing) {
            SafariViewControllerRepresentable(
                url: url,
                onRedirect: { redirected in
                    if Self.isAllowedWebURL(redirected) {
                        currentURL = redirected
                    }
                },
                onDismiss: dismissSheet
            )
            .ignoresSafeArea()

            if isDefaultBrowserPillVisible, Self.isAllowedWebURL(currentURL) {
                defaultBrowserFloatingPill
                    .padding(.leading, 18)
                    .padding(.trailing, 18)
                    .padding(.bottom, pillBottomPadding)
                    .transition(.move(edge: .trailing).combined(with: .opacity))
            }
        }
        .onChange(of: url) { _, newValue in
            currentURL = newValue
            isDefaultBrowserPillVisible = true
        }
    }

    private var defaultBrowserFloatingPill: some View {
        HStack(spacing: 0) {
            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                let target = currentURL
                guard Self.isAllowedWebURL(target) else { return }
                UIApplication.shared.open(target, options: [:]) { opened in
                    if opened {
                        Task { @MainActor in
                            dismissSheet()
                        }
                    }
                }
            } label: {
                HStack(spacing: 6) {
                    Image(systemName: "arrow.up.right.square.fill")
                        .font(.system(size: 14, weight: .semibold))
                        .foregroundStyle(.indigo)
                        .flipsForRightToLeftLayoutDirection(true)
                    Text(String(localized: "默认浏览器"))
                        .font(.system(size: 13.5, weight: .semibold))
                        .foregroundStyle(.primary)
                        .lineLimit(1)
                        .minimumScaleFactor(0.85)
                }
                .padding(.leading, 14)
                .padding(.trailing, 10)
                .padding(.vertical, 10)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityLabel(String(localized: "在默认浏览器中打开"))
            .accessibilityIdentifier("mgy_safari_open_default_browser")

            Rectangle()
                .fill(Color.primary.opacity(0.14))
                .frame(width: 0.5, height: 16)

            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                withAnimation(.snappy(duration: 0.24)) {
                    isDefaultBrowserPillVisible = false
                }
            } label: {
                Image(systemName: "xmark")
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(.secondary)
                    .padding(.leading, 8)
                    .padding(.trailing, 12)
                    .padding(.vertical, 10)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityLabel(String(localized: "收起"))
            .accessibilityIdentifier("mgy_safari_hide_default_browser_pill")
        }
        .modifier(SafariFloatingPillChromeModifier())
    }
}

private struct SafariFloatingPillChromeModifier: ViewModifier {
    func body(content: Content) -> some View {
        if #available(iOS 26.0, *) {
            content
                .glassEffect(.regular.interactive(), in: .capsule)
                .shadow(color: Color.black.opacity(0.12), radius: 12, x: 0, y: 4)
        } else {
            content
                .background(.ultraThinMaterial, in: Capsule())
                .overlay(
                    Capsule()
                        .strokeBorder(Color.primary.opacity(0.12), lineWidth: 0.6)
                )
                .shadow(color: Color.black.opacity(0.14), radius: 12, x: 0, y: 4)
        }
    }
}

private struct SafariViewControllerRepresentable: UIViewControllerRepresentable {
    let url: URL
    let onRedirect: ((URL) -> Void)?
    let onDismiss: (() -> Void)?

    func makeUIViewController(context: Context) -> SFSafariViewController {
        let configuration = SFSafariViewController.Configuration()
        configuration.entersReaderIfAvailable = false
        configuration.barCollapsingEnabled = true

        let safeURL = MarkdownContentView.canonicalWebURL(url)
        let controller = SFSafariViewController(url: safeURL, configuration: configuration)
        controller.preferredControlTintColor = UIColor.systemIndigo
        controller.dismissButtonStyle = .done
        controller.delegate = context.coordinator
        return controller
    }

    func updateUIViewController(_ uiViewController: SFSafariViewController, context: Context) {}

    func makeCoordinator() -> Coordinator {
        Coordinator(onRedirect: onRedirect, onDismiss: onDismiss)
    }

    final class Coordinator: NSObject, SFSafariViewControllerDelegate {
        private let onRedirect: ((URL) -> Void)?
        private let onDismiss: (() -> Void)?

        init(onRedirect: ((URL) -> Void)?, onDismiss: (() -> Void)?) {
            self.onRedirect = onRedirect
            self.onDismiss = onDismiss
        }

        func safariViewController(_ controller: SFSafariViewController, initialLoadDidRedirectTo URL: URL) {
            DispatchQueue.main.async {
                self.onRedirect?(URL)
            }
        }

        func safariViewController(_ controller: SFSafariViewController, activityItemsFor URL: URL, title: String?) -> [UIActivity] {
            [OpenInDefaultBrowserActivity(url: URL, onOpened: onDismiss)]
        }

        func safariViewControllerDidFinish(_ controller: SFSafariViewController) {
            DispatchQueue.main.async {
                self.onDismiss?()
            }
        }
    }
}

private final class OpenInDefaultBrowserActivity: UIActivity {
    private let targetURL: URL
    private let onOpened: (() -> Void)?

    init(url: URL, onOpened: (() -> Void)?) {
        self.targetURL = url
        self.onOpened = onOpened
    }

    override var activityType: UIActivity.ActivityType? {
        UIActivity.ActivityType("com.ghsaimo.antigravity.openInDefaultBrowser")
    }

    override var activityTitle: String? {
        String(localized: "在默认浏览器中打开")
    }

    override var activityImage: UIImage? {
        UIImage(systemName: "arrow.up.right.square")
    }

    override func canPerform(withActivityItems activityItems: [Any]) -> Bool {
        guard let scheme = targetURL.scheme?.lowercased() else { return false }
        return scheme == "http" || scheme == "https"
    }

    override func perform() {
        UIApplication.shared.open(targetURL, options: [:]) { opened in
            self.activityDidFinish(opened)
            if opened {
                DispatchQueue.main.async {
                    self.onOpened?()
                }
            }
        }
    }
}

public struct IdentifiableURL: Identifiable, Sendable, Hashable {
    public var id: String { url.absoluteString }
    public let url: URL

    public init(url: URL) {
        self.url = url
    }
}
