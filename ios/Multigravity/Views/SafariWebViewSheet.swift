import SwiftUI
import SafariServices

/// 应用内 Safari 沉浸式安全浏览器（保留 Safari Cookie、钥匙串密码自动填充与 Reader 阅读模式），
/// 同时在顶部提供一键切换至 iOS 系统默认浏览器（Chrome / Arc / Brave / Firefox / Safari 等）的按钮。
public struct SafariWebViewSheet: View {
    public let url: URL
    public let onDismiss: (() -> Void)?

    @State private var currentURL: URL

    public init(url: URL, onDismiss: (() -> Void)? = nil) {
        self.url = url
        self.onDismiss = onDismiss
        self._currentURL = State(initialValue: url)
    }

    private var displayHost: String {
        if let host = currentURL.host, !host.isEmpty {
            if let port = currentURL.port {
                let isDefaultPort = (currentURL.scheme?.lowercased() == "https" && port == 443)
                    || (currentURL.scheme?.lowercased() == "http" && port == 80)
                if !isDefaultPort {
                    return "\(host):\(port)"
                }
            }
            return host
        }
        return currentURL.absoluteString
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
        VStack(spacing: 0) {
            HStack(spacing: 8) {
                Image(systemName: "safari")
                    .font(.system(size: 13, weight: .medium))
                    .foregroundStyle(.secondary)

                Text(displayHost)
                    .font(.system(size: 12.5, weight: .medium))
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
                    .truncationMode(.middle)

                Spacer(minLength: 8)

                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    let target = currentURL
                    guard Self.isAllowedWebURL(target) else { return }
                    UIApplication.shared.open(target, options: [:]) { opened in
                        if opened {
                            onDismiss?()
                        }
                    }
                } label: {
                    Label(String(localized: "默认浏览器"), systemImage: "arrow.up.right.square")
                        .font(.system(size: 12.5, weight: .semibold))
                        .foregroundColor(.indigo)
                        .padding(.horizontal, 10)
                        .padding(.vertical, 5)
                        .background(Color.indigo.opacity(0.12), in: Capsule())
                }
                .buttonStyle(.plain)
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 8)
            .background(Color(uiColor: .secondarySystemBackground))

            Divider()

            SafariViewControllerRepresentable(
                url: url,
                onRedirect: { redirected in
                    if Self.isAllowedWebURL(redirected) {
                        currentURL = redirected
                    }
                },
                onDismiss: onDismiss
            )
            .ignoresSafeArea(edges: .bottom)
        }
        .background(Color(uiColor: .secondarySystemBackground))
        .mgyOnChange(of: url) { _, newValue in
            currentURL = newValue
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
            onDismiss?()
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
        String(localized: "默认浏览器")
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
                self.onOpened?()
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
