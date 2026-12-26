import SwiftUI

public enum OnboardingPresentationMode {
    case firstLaunch
    case addHost
}

public struct OnboardingGuideView: View {
    public var mode: OnboardingPresentationMode = .firstLaunch
    public var onScanTapped: () -> Void
    public var onManualInputTapped: (() -> Void)?
    public var onDemoTapped: (() -> Void)?
    public var onEasterEggTap: (() -> Void)?
    public var onDismiss: (() -> Void)?

    @Environment(\.openURL) private var openURL
    @Environment(\.colorScheme) private var colorScheme
    @State private var isAgentCopied = false
    @State private var showManualSheet = false

    public init(
        mode: OnboardingPresentationMode = .firstLaunch,
        onScanTapped: @escaping () -> Void,
        onManualInputTapped: (() -> Void)? = nil,
        onDemoTapped: (() -> Void)? = nil,
        onEasterEggTap: (() -> Void)? = nil,
        onDismiss: (() -> Void)? = nil
    ) {
        self.mode = mode
        self.onScanTapped = onScanTapped
        self.onManualInputTapped = onManualInputTapped
        self.onDemoTapped = onDemoTapped
        self.onEasterEggTap = onEasterEggTap
        self.onDismiss = onDismiss
    }

    private var agentInstallPrompt: String {
        String(localized: "请读取 https://multigravity.app/install.md 并在这台电脑上安装和配置 Multigravity (mgy) 为后台常驻服务，然后生成配对二维码或链接让我连接手机。")
    }

    private var primaryBrandColor: Color {
        colorScheme == .dark
            ? Color(red: 0.31, green: 0.34, blue: 0.86)
            : Color(red: 0.29, green: 0.31, blue: 0.85)
    }

    private var accentTextColor: Color {
        colorScheme == .dark
            ? Color(red: 0.54, green: 0.58, blue: 0.98)
            : Color(red: 0.29, green: 0.31, blue: 0.85)
    }

    private var cardSurfaceColor: Color {
        colorScheme == .dark
            ? Color(uiColor: .secondarySystemBackground)
            : Color(uiColor: .secondarySystemBackground).opacity(0.88)
    }

    private func copyAgentPrompt() {
        UIPasteboard.general.string = agentInstallPrompt
        UINotificationFeedbackGenerator().notificationOccurred(.success)
        withAnimation(.easeInOut(duration: 0.2)) {
            isAgentCopied = true
        }
        DispatchQueue.main.asyncAfter(deadline: .now() + 2.0) {
            withAnimation(.easeInOut(duration: 0.2)) {
                isAgentCopied = false
            }
        }
    }

    public var body: some View {
        ZStack {
            Color(uiColor: .systemBackground)
                .ignoresSafeArea()

            // Subtle ambient glow (strictly Indigo + Cyan, zero magenta)
            GeometryReader { geo in
                RadialGradient(
                    colors: [
                        Color.indigo.opacity(colorScheme == .dark ? 0.16 : 0.065),
                        Color.cyan.opacity(colorScheme == .dark ? 0.055 : 0.02),
                        Color.clear
                    ],
                    center: UnitPoint(x: 0.5, y: 0.10),
                    startRadius: 8,
                    endRadius: min(geo.size.width, 460) * 0.85
                )
                .ignoresSafeArea()
            }
            .allowsHitTesting(false)

            GeometryReader { geometry in
                ScrollView(.vertical, showsIndicators: false) {
                    VStack(spacing: 0) {
                        Spacer(minLength: 16)

                        VStack(spacing: 0) {
                            // MARK: 1. Brand Hero + 0.5s Mental Model
                            VStack(spacing: 10) {
                                logoBadge
                                    .contentShape(Rectangle())
                                    .onTapGesture {
                                        onEasterEggTap?()
                                    }

                                VStack(spacing: 4) {
                                    Text(mode == .addHost ? String(localized: "添加新主机") : "Multigravity")
                                        .font(.system(size: 26, weight: .bold))
                                        .tracking(-0.4)
                                        .foregroundColor(.primary)
                                        .multilineTextAlignment(.center)
                                        .contentShape(Rectangle())
                                        .onTapGesture {
                                            onEasterEggTap?()
                                        }

                                    Text(mode == .addHost
                                         ? String(localized: "在新电脑安装 mgy 网关后，扫码接入多主机切换")
                                         : String(localized: "Antigravity 电脑端开源移动伴侣"))
                                        .font(.system(size: 14, weight: .medium))
                                        .foregroundColor(.secondary)
                                        .multilineTextAlignment(.center)
                                        .padding(.horizontal, 16)
                                }

                                architecturePill
                            }

                            Spacer().frame(height: 22)

                            // MARK: 2. Single-Layer AI Quick-Setup Card (Zero Nested Card-in-Card)
                            aiInstallCard
                                .padding(.horizontal, 20)

                            Spacer().frame(height: 22)

                            // MARK: 3. Thumb-Zone Action Stack (Always Above the Fold)
                            VStack(spacing: 0) {
                                HStack(spacing: 5.5) {
                                    Image(systemName: "checkmark.shield.fill")
                                        .font(.system(size: 11, weight: .semibold))
                                        .foregroundColor(.teal)
                                    Text(mode == .addHost
                                         ? String(localized: "新电脑终端出码后扫码直连 · 原有主机不受影响")
                                         : String(localized: "电脑终端出码后扫码直连 · 不上传 OAuth 凭证"))
                                        .font(.system(size: 12))
                                        .foregroundColor(.secondary)
                                        .lineLimit(1)
                                        .minimumScaleFactor(0.82)
                                }
                                .padding(.bottom, 9)

                                VStack(spacing: 10) {
                                    // Primary CTA: Scan QR
                                    Button(action: onScanTapped) {
                                        HStack(spacing: 8) {
                                            Image(systemName: "qrcode.viewfinder")
                                                .font(.system(size: 17, weight: .semibold))
                                            Text(mode == .addHost
                                                 ? String(localized: "扫描新主机配对二维码")
                                                 : String(localized: "扫描电脑端配对二维码"))
                                                .font(.system(size: 16, weight: .semibold))
                                                .lineLimit(1)
                                                .minimumScaleFactor(0.85)
                                        }
                                        .padding(.horizontal, 12)
                                        .frame(maxWidth: .infinity)
                                        .frame(height: 51)
                                        .foregroundColor(.white)
                                        .background(
                                            RoundedRectangle(cornerRadius: 14.5, style: .continuous)
                                                .fill(primaryBrandColor)
                                        )
                                        .overlay(
                                            RoundedRectangle(cornerRadius: 14.5, style: .continuous)
                                                .strokeBorder(
                                                    LinearGradient(
                                                        colors: [Color.white.opacity(0.22), Color.white.opacity(0.02)],
                                                        startPoint: .top,
                                                        endPoint: .bottom
                                                    ),
                                                    lineWidth: 0.75
                                                )
                                        )
                                        .shadow(
                                            color: primaryBrandColor.opacity(colorScheme == .dark ? 0.26 : 0.18),
                                            radius: 10,
                                            x: 0,
                                            y: 4
                                        )
                                    }
                                    .buttonStyle(OnboardingScaleButtonStyle())

                                    // Secondary CTA: Offline Demo (Guideline 2.1 compliant, above the fold)
                                    if let onDemoTapped {
                                        Button(action: onDemoTapped) {
                                            HStack(spacing: 8) {
                                                Image(systemName: "play.circle.fill")
                                                    .font(.system(size: 17, weight: .medium))
                                                    .foregroundColor(accentTextColor)
                                                Text(String(localized: "体验离线演示"))
                                                    .font(.system(size: 15.5, weight: .semibold))
                                                    .foregroundColor(.primary)
                                                    .lineLimit(1)
                                                    .minimumScaleFactor(0.85)
                                                Text(String(localized: "无需电脑"))
                                                    .font(.system(size: 11, weight: .semibold))
                                                    .foregroundColor(accentTextColor)
                                                    .lineLimit(1)
                                                    .fixedSize()
                                                    .padding(.horizontal, 7)
                                                    .padding(.vertical, 2.5)
                                                    .background(
                                                        Capsule()
                                                            .fill(primaryBrandColor.opacity(colorScheme == .dark ? 0.20 : 0.10))
                                                    )
                                            }
                                            .padding(.horizontal, 12)
                                            .frame(maxWidth: .infinity)
                                            .frame(height: 48)
                                            .background(
                                                RoundedRectangle(cornerRadius: 14.5, style: .continuous)
                                                    .fill(cardSurfaceColor)
                                            )
                                            .overlay(
                                                RoundedRectangle(cornerRadius: 14.5, style: .continuous)
                                                    .stroke(Color.primary.opacity(colorScheme == .dark ? 0.12 : 0.08), lineWidth: 1)
                                            )
                                        }
                                        .buttonStyle(OnboardingScaleButtonStyle())
                                        .accessibilityIdentifier("demoModeButton")
                                    }
                                }

                                // Tertiary quiet utility links (adapt cleanly to 2 centered lines on verbose locales)
                                ViewThatFits(in: .horizontal) {
                                    HStack(spacing: 0) {
                                        if let onManualInputTapped {
                                            Button(action: onManualInputTapped) {
                                                HStack(spacing: 5) {
                                                    Image(systemName: "link")
                                                        .font(.system(size: 12, weight: .medium))
                                                    Text(String(localized: "粘贴配对链接或手动输入"))
                                                        .font(.system(size: 13, weight: .medium))
                                                        .lineLimit(1)
                                                        .fixedSize(horizontal: true, vertical: false)
                                                }
                                                .foregroundColor(.secondary)
                                                .padding(.horizontal, 10)
                                                .padding(.vertical, 7)
                                                .contentShape(Rectangle())
                                            }
                                            .buttonStyle(.plain)

                                            Text("·")
                                                .font(.system(size: 13, weight: .bold))
                                                .foregroundColor(.secondary.opacity(0.45))
                                        }

                                        Button(action: {
                                            if let url = URL(string: AppUILanguage.current.githubReadmeURLString) {
                                                openURL(url)
                                            }
                                        }) {
                                            HStack(spacing: 4) {
                                                Text(String(localized: "GitHub 指南"))
                                                    .font(.system(size: 13, weight: .medium))
                                                    .lineLimit(1)
                                                    .fixedSize()
                                                Image(systemName: "arrow.up.right")
                                                    .font(.system(size: 10.5, weight: .semibold))
                                                    .flipsForRightToLeftLayoutDirection(true)
                                            }
                                            .foregroundColor(.secondary)
                                            .padding(.horizontal, 10)
                                            .padding(.vertical, 7)
                                            .contentShape(Rectangle())
                                        }
                                        .buttonStyle(.plain)
                                    }

                                    VStack(spacing: 2) {
                                        if let onManualInputTapped {
                                            Button(action: onManualInputTapped) {
                                                HStack(spacing: 5) {
                                                    Image(systemName: "link")
                                                        .font(.system(size: 12, weight: .medium))
                                                    Text(String(localized: "粘贴配对链接或手动输入"))
                                                        .font(.system(size: 13, weight: .medium))
                                                        .lineLimit(1)
                                                        .minimumScaleFactor(0.78)
                                                }
                                                .foregroundColor(.secondary)
                                                .padding(.horizontal, 10)
                                                .padding(.vertical, 5)
                                                .contentShape(Rectangle())
                                            }
                                            .buttonStyle(.plain)
                                        }

                                        Button(action: {
                                            if let url = URL(string: AppUILanguage.current.githubReadmeURLString) {
                                                openURL(url)
                                            }
                                        }) {
                                            HStack(spacing: 4) {
                                                Text(String(localized: "GitHub 指南"))
                                                    .font(.system(size: 13, weight: .medium))
                                                    .lineLimit(1)
                                                    .fixedSize()
                                                Image(systemName: "arrow.up.right")
                                                    .font(.system(size: 10.5, weight: .semibold))
                                                    .flipsForRightToLeftLayoutDirection(true)
                                            }
                                            .foregroundColor(.secondary)
                                            .padding(.horizontal, 10)
                                            .padding(.vertical, 4)
                                            .contentShape(Rectangle())
                                        }
                                        .buttonStyle(.plain)
                                    }
                                }
                                .padding(.top, 9)
                            }
                            .padding(.horizontal, 20)
                        }

                        Spacer(minLength: 16)
                    }
                    .padding(.bottom, 24)
                    .frame(maxWidth: 460)
                    .frame(maxWidth: .infinity)
                    .frame(minHeight: geometry.size.height)
                }
            }
        }
        .overlay(alignment: .topTrailing) {
            if let onDismiss {
                Button(action: onDismiss) {
                    Image(systemName: "xmark")
                        .font(.system(size: 13.5, weight: .semibold))
                        .foregroundStyle(.secondary)
                        .frame(width: 30, height: 30)
                        .background(Circle().fill(Color(uiColor: .tertiarySystemFill)))
                }
                .buttonStyle(.plain)
                .accessibilityLabel(Text(String(localized: "关闭")))
                .padding(.top, 16)
                .padding(.trailing, 16)
            }
        }
        .sheet(isPresented: $showManualSheet) {
            DesktopGatewaySetupSheet(
                showAIPromptSection: false,
                onReadyToScan: {
                    showManualSheet = false
                    DispatchQueue.main.asyncAfter(deadline: .now() + 0.25) {
                        onScanTapped()
                    }
                }
            )
        }
        .onAppear {
            DiagnosticLogStore.shared.setCurrentScreen(mode == .addHost ? "AddHostOnboarding" : "Onboarding")
        }
    }

    private var logoBadge: some View {
        ZStack {
            RoundedRectangle(cornerRadius: 18, style: .continuous)
                .fill(colorScheme == .dark ? Color(white: 0.11) : Color.white)
                .frame(width: 62, height: 62)
                .overlay(
                    RoundedRectangle(cornerRadius: 18, style: .continuous)
                        .strokeBorder(
                            LinearGradient(
                                colors: colorScheme == .dark
                                    ? [Color.white.opacity(0.20), Color.white.opacity(0.05)]
                                    : [Color.black.opacity(0.04), Color.black.opacity(0.09)],
                                startPoint: .topLeading,
                                endPoint: .bottomTrailing
                            ),
                            lineWidth: 1
                        )
                )
                .shadow(
                    color: colorScheme == .dark
                        ? Color.indigo.opacity(0.24)
                        : Color.black.opacity(0.09),
                    radius: 14,
                    x: 0,
                    y: 6
                )

            Image("AppLogoTransparent")
                .resizable()
                .aspectRatio(contentMode: .fit)
                .frame(width: 40, height: 40)
        }
    }

    private var architecturePill: some View {
        HStack(spacing: 8) {
            HStack(spacing: 4.5) {
                Image(systemName: "desktopcomputer")
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundColor(accentTextColor)
                Text(mode == .addHost
                     ? String(localized: "新电脑端 mgy")
                     : String(localized: "电脑端 mgy"))
                    .font(.system(size: 11.5, weight: .medium))
                    .foregroundColor(.primary.opacity(0.84))
                    .lineLimit(1)
                    .minimumScaleFactor(0.82)
            }

            HStack(spacing: 3) {
                Circle()
                    .fill(Color.secondary.opacity(0.35))
                    .frame(width: 2.5, height: 2.5)
                Image(systemName: "lock.fill")
                    .font(.system(size: 9, weight: .semibold))
                    .foregroundColor(.teal)
                Circle()
                    .fill(Color.secondary.opacity(0.35))
                    .frame(width: 2.5, height: 2.5)
            }

            HStack(spacing: 4.5) {
                Image(systemName: "iphone")
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundColor(accentTextColor)
                Text(String(localized: "手机远程操控"))
                    .font(.system(size: 11.5, weight: .medium))
                    .foregroundColor(.primary.opacity(0.84))
                    .lineLimit(1)
                    .minimumScaleFactor(0.82)
            }
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 5.5)
        .background(Capsule().fill(cardSurfaceColor))
        .overlay(
            Capsule()
                .stroke(Color.primary.opacity(colorScheme == .dark ? 0.10 : 0.07), lineWidth: 0.8)
        )
    }

    private var aiInstallCard: some View {
        let manualCliButton = Button(action: {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            showManualSheet = true
        }) {
            HStack(spacing: 2.5) {
                Text(String(localized: "手动命令"))
                    .font(.system(size: 12, weight: .medium))
                    .lineLimit(1)
                    .fixedSize()
                Image(systemName: "chevron.right")
                    .font(.system(size: 9.5, weight: .semibold))
                    .flipsForRightToLeftLayoutDirection(true)
            }
            .foregroundColor(.secondary)
            .padding(.vertical, 2)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)

        let recommendedPill = Text(String(localized: "推荐"))
            .font(.system(size: 10, weight: .semibold))
            .foregroundColor(accentTextColor)
            .lineLimit(1)
            .fixedSize()
            .padding(.horizontal, 6)
            .padding(.vertical, 2)
            .background(
                Capsule()
                    .fill(primaryBrandColor.opacity(colorScheme == .dark ? 0.22 : 0.10))
            )

        return VStack(alignment: .leading, spacing: 10) {
            ViewThatFits(in: .horizontal) {
                HStack(spacing: 6) {
                    Image(systemName: "sparkles")
                        .font(.system(size: 12.5, weight: .semibold))
                        .foregroundColor(accentTextColor)

                    Text(String(localized: "发给电脑 AI 一键安装网关"))
                        .font(.system(size: 14, weight: .semibold))
                        .foregroundColor(.primary)
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)

                    recommendedPill

                    Spacer(minLength: 4)

                    manualCliButton
                }

                VStack(alignment: .leading, spacing: 5) {
                    HStack(spacing: 6) {
                        Image(systemName: "sparkles")
                            .font(.system(size: 12.5, weight: .semibold))
                            .foregroundColor(accentTextColor)

                        Text(String(localized: "发给电脑 AI 一键安装网关"))
                            .font(.system(size: 14, weight: .semibold))
                            .foregroundColor(.primary)
                            .lineLimit(1)
                            .minimumScaleFactor(0.84)

                        Spacer(minLength: 6)

                        manualCliButton
                    }

                    recommendedPill
                }
            }

            Button(action: copyAgentPrompt) {
                Text(agentInstallPrompt)
                    .font(.system(size: 12.5, weight: .regular))
                    .foregroundColor(.primary.opacity(0.90))
                    .lineSpacing(3.0)
                    .multilineTextAlignment(.leading)
                    .fixedSize(horizontal: false, vertical: true)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(.horizontal, 12)
                    .padding(.vertical, 10)
                    .background(
                        RoundedRectangle(cornerRadius: 11, style: .continuous)
                            .fill(colorScheme == .dark
                                  ? Color(uiColor: .tertiarySystemBackground).opacity(0.95)
                                  : Color.white)
                    )
                    .overlay(
                        RoundedRectangle(cornerRadius: 11, style: .continuous)
                            .stroke(
                                isAgentCopied
                                    ? Color.green.opacity(0.45)
                                    : primaryBrandColor.opacity(colorScheme == .dark ? 0.24 : 0.14),
                                lineWidth: 0.9
                            )
                    )
            }
            .buttonStyle(.plain)

            HStack(spacing: 9) {
                Button(action: copyAgentPrompt) {
                    HStack(spacing: 5) {
                        Image(systemName: isAgentCopied ? "checkmark" : "doc.on.doc")
                            .font(.system(size: 12, weight: .semibold))
                        Text(isAgentCopied ? String(localized: "已复制") : String(localized: "一键复制"))
                            .font(.system(size: 13, weight: .semibold))
                            .lineLimit(1)
                            .minimumScaleFactor(0.85)
                    }
                    .padding(.horizontal, 8)
                    .frame(maxWidth: .infinity)
                    .frame(height: 37)
                    .foregroundColor(isAgentCopied ? .green : accentTextColor)
                    .background(
                        RoundedRectangle(cornerRadius: 10, style: .continuous)
                            .fill((isAgentCopied ? Color.green : primaryBrandColor).opacity(colorScheme == .dark ? 0.18 : 0.10))
                    )
                }
                .buttonStyle(.plain)

                ShareLink(item: agentInstallPrompt) {
                    HStack(spacing: 5) {
                        Image(systemName: "square.and.arrow.up")
                            .font(.system(size: 12, weight: .semibold))
                        Text(String(localized: "发送到电脑"))
                            .font(.system(size: 13, weight: .semibold))
                            .lineLimit(1)
                            .minimumScaleFactor(0.85)
                    }
                    .padding(.horizontal, 8)
                    .frame(maxWidth: .infinity)
                    .frame(height: 37)
                    .foregroundColor(.primary.opacity(0.88))
                    .background(
                        RoundedRectangle(cornerRadius: 10, style: .continuous)
                            .fill(Color(uiColor: .tertiarySystemFill).opacity(colorScheme == .dark ? 0.85 : 0.70))
                    )
                }
                .buttonStyle(.plain)
            }

            Text(String(localized: "支持 macOS / Windows / Linux · 自动安装并后台常驻"))
                .font(.system(size: 11))
                .foregroundColor(.secondary.opacity(0.85))
                .multilineTextAlignment(.center)
                .frame(maxWidth: .infinity, alignment: .center)
                .padding(.top, -1)
        }
        .padding(14)
        .background(
            RoundedRectangle(cornerRadius: 17, style: .continuous)
                .fill(cardSurfaceColor)
        )
        .overlay(
            RoundedRectangle(cornerRadius: 17, style: .continuous)
                .stroke(Color.primary.opacity(colorScheme == .dark ? 0.10 : 0.07), lineWidth: 0.9)
        )
    }
}

private struct OnboardingScaleButtonStyle: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .scaleEffect(configuration.isPressed ? 0.98 : 1.0)
            .opacity(configuration.isPressed ? 0.92 : 1.0)
            .animation(.spring(response: 0.22, dampingFraction: 0.8), value: configuration.isPressed)
    }
}

// MARK: - Progressive Disclosure Desktop Gateway Setup Sheet

public struct DesktopGatewaySetupSheet: View {
    @Environment(\.dismiss) private var dismiss
    @Environment(\.openURL) private var openURL
    @Environment(\.colorScheme) private var colorScheme

    public var showAIPromptSection: Bool
    public var onReadyToScan: () -> Void

    private enum PlatformTab: Int, CaseIterable {
        case unix = 0
        case windows = 1
    }

    @State private var selectedPlatform: PlatformTab = .unix
    @State private var copiedTarget: String? = nil

    public init(showAIPromptSection: Bool = false, onReadyToScan: @escaping () -> Void) {
        self.showAIPromptSection = showAIPromptSection
        self.onReadyToScan = onReadyToScan
    }

    private var primaryBrandColor: Color {
        colorScheme == .dark
            ? Color(red: 0.31, green: 0.34, blue: 0.86)
            : Color(red: 0.29, green: 0.31, blue: 0.85)
    }

    private var accentTextColor: Color {
        colorScheme == .dark
            ? Color(red: 0.54, green: 0.58, blue: 0.98)
            : Color(red: 0.29, green: 0.31, blue: 0.85)
    }

    private var agentInstallPrompt: String {
        String(localized: "请读取 https://multigravity.app/install.md 并在这台电脑上安装和配置 Multigravity (mgy) 为后台常驻服务，然后生成配对二维码或链接让我连接手机。")
    }

    private var useChinaMirror: Bool {
        Locale.current.region?.identifier == "CN"
    }

    private var unixInstallCommand: String {
        let rawURL = "https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh"
        let url = useChinaMirror ? "https://ghfast.top/\(rawURL)" : rawURL
        return "curl -fsSL \(url) | bash"
    }

    private var winInstallCommand: String {
        let rawURL = "https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1"
        let url = useChinaMirror ? "https://ghfast.top/\(rawURL)" : rawURL
        return "irm \(url) | iex"
    }

    private var currentCLICommand: String {
        selectedPlatform == .unix ? unixInstallCommand : winInstallCommand
    }

    private func copyText(_ text: String, id: String) {
        UIPasteboard.general.string = text
        UINotificationFeedbackGenerator().notificationOccurred(.success)
        withAnimation(.easeInOut(duration: 0.2)) {
            copiedTarget = id
        }
        DispatchQueue.main.asyncAfter(deadline: .now() + 2.0) {
            if copiedTarget == id {
                withAnimation(.easeInOut(duration: 0.2)) {
                    copiedTarget = nil
                }
            }
        }
    }

    public var body: some View {
        NavigationStack {
            ScrollView(.vertical, showsIndicators: false) {
                VStack(alignment: .leading, spacing: 16) {
                    Text(String(localized: "在电脑终端粘贴并运行下方命令，即可安装并启动开源本地网关 mgy，终端将自动打印配对二维码。"))
                        .font(.system(size: 13.5))
                        .foregroundColor(.secondary)
                        .lineSpacing(3)

                    if showAIPromptSection {
                        VStack(alignment: .leading, spacing: 11) {
                            HStack(spacing: 6) {
                                Image(systemName: "sparkles")
                                    .font(.system(size: 12.5, weight: .semibold))
                                    .foregroundColor(accentTextColor)
                                Text(String(localized: "发给电脑 AI 一键安装网关"))
                                    .font(.system(size: 14.5, weight: .semibold))
                                    .foregroundColor(.primary)
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.85)
                                Text(String(localized: "推荐"))
                                    .font(.system(size: 10, weight: .semibold))
                                    .foregroundColor(accentTextColor)
                                    .padding(.horizontal, 6)
                                    .padding(.vertical, 2)
                                    .background(Capsule().fill(primaryBrandColor.opacity(0.16)))
                                    .fixedSize()
                            }

                            Button(action: { copyText(agentInstallPrompt, id: "agent") }) {
                                Text(agentInstallPrompt)
                                    .font(.system(size: 12.5))
                                    .foregroundColor(.primary.opacity(0.92))
                                    .lineSpacing(3.5)
                                    .multilineTextAlignment(.leading)
                                    .frame(maxWidth: .infinity, alignment: .leading)
                                    .padding(12)
                                    .background(
                                        RoundedRectangle(cornerRadius: 11, style: .continuous)
                                            .fill(Color(uiColor: .tertiarySystemBackground))
                                    )
                                    .overlay(
                                        RoundedRectangle(cornerRadius: 11, style: .continuous)
                                            .stroke(primaryBrandColor.opacity(0.22), lineWidth: 0.9)
                                    )
                            }
                            .buttonStyle(.plain)

                            HStack(spacing: 10) {
                                Button(action: { copyText(agentInstallPrompt, id: "agent") }) {
                                    HStack(spacing: 5) {
                                        Image(systemName: copiedTarget == "agent" ? "checkmark" : "doc.on.doc")
                                            .font(.system(size: 12.5, weight: .semibold))
                                        Text(copiedTarget == "agent" ? String(localized: "已复制") : String(localized: "一键复制"))
                                            .font(.system(size: 13.5, weight: .semibold))
                                            .lineLimit(1)
                                            .minimumScaleFactor(0.85)
                                    }
                                    .frame(maxWidth: .infinity)
                                    .frame(height: 38)
                                    .foregroundColor(copiedTarget == "agent" ? .green : accentTextColor)
                                    .background(
                                        RoundedRectangle(cornerRadius: 10, style: .continuous)
                                            .fill((copiedTarget == "agent" ? Color.green : primaryBrandColor).opacity(0.15))
                                    )
                                }
                                .buttonStyle(.plain)

                                ShareLink(item: agentInstallPrompt) {
                                    HStack(spacing: 5) {
                                        Image(systemName: "square.and.arrow.up")
                                            .font(.system(size: 12.5, weight: .semibold))
                                        Text(String(localized: "发送到电脑"))
                                            .font(.system(size: 13.5, weight: .semibold))
                                            .lineLimit(1)
                                            .minimumScaleFactor(0.85)
                                    }
                                    .frame(maxWidth: .infinity)
                                    .frame(height: 38)
                                    .foregroundColor(.primary)
                                    .background(
                                        RoundedRectangle(cornerRadius: 10, style: .continuous)
                                            .fill(Color(uiColor: .tertiarySystemFill))
                                    )
                                }
                                .buttonStyle(.plain)
                            }
                        }
                        .padding(14)
                        .background(
                            RoundedRectangle(cornerRadius: 16, style: .continuous)
                                .fill(Color(uiColor: .secondarySystemBackground))
                        )
                    }

                    VStack(alignment: .leading, spacing: 12) {
                        if showAIPromptSection {
                            HStack(spacing: 6) {
                                Image(systemName: "terminal")
                                    .font(.system(size: 12, weight: .semibold))
                                    .foregroundColor(.secondary)
                                Text(String(localized: "手动终端安装"))
                                    .font(.system(size: 14, weight: .semibold))
                                    .foregroundColor(.primary)
                            }
                        }

                        Picker("", selection: $selectedPlatform) {
                            Text("macOS / Linux").tag(PlatformTab.unix)
                            Text("Windows").tag(PlatformTab.windows)
                        }
                        .pickerStyle(.segmented)

                        Button(action: { copyText(currentCLICommand, id: "cli") }) {
                            ScrollView(.horizontal, showsIndicators: false) {
                                Text(currentCLICommand)
                                    .font(.system(size: 12.5, weight: .regular, design: .monospaced))
                                    .foregroundColor(.primary)
                                    .lineLimit(1)
                                    .padding(.horizontal, 12)
                                    .padding(.vertical, 12)
                            }
                            .environment(\.layoutDirection, .leftToRight)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .background(
                                RoundedRectangle(cornerRadius: 11, style: .continuous)
                                    .fill(Color(uiColor: .tertiarySystemBackground))
                            )
                            .overlay(
                                RoundedRectangle(cornerRadius: 11, style: .continuous)
                                    .stroke(Color.primary.opacity(0.08), lineWidth: 0.8)
                            )
                        }
                        .buttonStyle(.plain)

                        HStack(spacing: 10) {
                            Button(action: { copyText(currentCLICommand, id: "cli") }) {
                                HStack(spacing: 5) {
                                    Image(systemName: copiedTarget == "cli" ? "checkmark" : "doc.on.doc")
                                        .font(.system(size: 12.5, weight: .semibold))
                                    Text(copiedTarget == "cli" ? String(localized: "已复制命令") : String(localized: "复制命令"))
                                        .font(.system(size: 13.5, weight: .semibold))
                                        .lineLimit(1)
                                        .minimumScaleFactor(0.85)
                                }
                                .frame(maxWidth: .infinity)
                                .frame(height: 38)
                                .foregroundColor(copiedTarget == "cli" ? .green : accentTextColor)
                                .background(
                                    RoundedRectangle(cornerRadius: 10, style: .continuous)
                                        .fill((copiedTarget == "cli" ? Color.green : primaryBrandColor).opacity(0.15))
                                )
                            }
                            .buttonStyle(.plain)

                            ShareLink(item: currentCLICommand) {
                                HStack(spacing: 5) {
                                    Image(systemName: "square.and.arrow.up")
                                        .font(.system(size: 12.5, weight: .semibold))
                                    Text(String(localized: "发送到电脑"))
                                        .font(.system(size: 13.5, weight: .semibold))
                                        .lineLimit(1)
                                        .minimumScaleFactor(0.85)
                                }
                                .frame(maxWidth: .infinity)
                                .frame(height: 38)
                                .foregroundColor(.primary)
                                .background(
                                    RoundedRectangle(cornerRadius: 10, style: .continuous)
                                        .fill(Color(uiColor: .tertiarySystemFill))
                                )
                            }
                            .buttonStyle(.plain)
                        }

                        HStack(spacing: 6) {
                            Text(String(localized: "若已安装网关，直接在终端执行"))
                                .font(.system(size: 12))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .minimumScaleFactor(0.85)
                            Text("mgy")
                                .font(.system(size: 12, weight: .bold, design: .monospaced))
                                .foregroundColor(accentTextColor)
                                .padding(.horizontal, 7)
                                .padding(.vertical, 2)
                                .background(
                                    RoundedRectangle(cornerRadius: 5, style: .continuous)
                                        .fill(primaryBrandColor.opacity(0.15))
                                )
                                .fixedSize()
                            Spacer(minLength: 4)
                            Button(action: {
                                if let url = URL(string: AppUILanguage.current.githubReadmeURLString) {
                                    openURL(url)
                                }
                            }) {
                                HStack(spacing: 3) {
                                    Text("GitHub")
                                        .font(.system(size: 12, weight: .medium))
                                    Image(systemName: "arrow.up.right")
                                        .font(.system(size: 10, weight: .semibold))
                                        .flipsForRightToLeftLayoutDirection(true)
                                }
                                .foregroundColor(.secondary)
                                .fixedSize()
                            }
                            .buttonStyle(.plain)
                        }
                        .padding(.top, 2)
                    }
                    .padding(14)
                    .background(
                        RoundedRectangle(cornerRadius: 16, style: .continuous)
                            .fill(Color(uiColor: .secondarySystemBackground))
                    )
                }
                .padding(.horizontal, 18)
                .padding(.top, 6)
                .padding(.bottom, 16)
            }
            .safeAreaInset(edge: .bottom) {
                VStack(spacing: 0) {
                    Divider().opacity(0.4)
                    Button(action: onReadyToScan) {
                        HStack(spacing: 8) {
                            Image(systemName: "qrcode.viewfinder")
                                .font(.system(size: 16, weight: .semibold))
                            Text(String(localized: "电脑已出码？立即扫码配对"))
                                .font(.system(size: 15.5, weight: .semibold))
                                .lineLimit(1)
                                .minimumScaleFactor(0.85)
                        }
                        .padding(.horizontal, 12)
                        .frame(maxWidth: .infinity)
                        .frame(height: 50)
                        .foregroundColor(.white)
                        .background(
                            RoundedRectangle(cornerRadius: 14, style: .continuous)
                                .fill(primaryBrandColor)
                        )
                        .overlay(
                            RoundedRectangle(cornerRadius: 14, style: .continuous)
                                .strokeBorder(Color.white.opacity(0.18), lineWidth: 0.75)
                        )
                    }
                    .buttonStyle(OnboardingScaleButtonStyle())
                    .padding(.horizontal, 18)
                    .padding(.vertical, 12)
                }
                .background(.ultraThinMaterial)
            }
            .navigationTitle(showAIPromptSection
                             ? String(localized: "查看电脑端安装指引")
                             : String(localized: "手动终端安装"))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button(action: { dismiss() }) {
                        Image(systemName: "xmark")
                            .font(.system(size: 13.5, weight: .semibold))
                            .foregroundStyle(.secondary)
                    }
                }
            }
        }
        .presentationDetents(showAIPromptSection ? [.fraction(0.80), .large] : [.fraction(0.56), .large])
        .presentationDragIndicator(.visible)
        .presentationCornerRadius(26)
    }
}

public struct WindowsLogoView: View {
    public var size: CGFloat
    public var color: Color?

    public init(size: CGFloat = 11.5, color: Color? = nil) {
        self.size = size
        self.color = color
    }

    public var body: some View {
        let gap: CGFloat = max(1.2, size * 0.14)
        let blockSize: CGFloat = (size - gap) / 2
        let cornerRadius: CGFloat = max(0.6, size * 0.08)
        let fillColor = color ?? Color.secondary

        VStack(spacing: gap) {
            HStack(spacing: gap) {
                RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
                    .fill(fillColor)
                    .frame(width: blockSize, height: blockSize)
                RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
                    .fill(fillColor)
                    .frame(width: blockSize, height: blockSize)
            }
            HStack(spacing: gap) {
                RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
                    .fill(fillColor)
                    .frame(width: blockSize, height: blockSize)
                RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
                    .fill(fillColor)
                    .frame(width: blockSize, height: blockSize)
            }
        }
        .frame(width: size, height: size)
    }
}

public struct LinuxLogoView: View {
    public var size: CGFloat
    public var color: Color?

    public init(size: CGFloat = 11.5, color: Color? = nil) {
        self.size = size
        self.color = color
    }

    public var body: some View {
        Image("LinuxLogo")
            .renderingMode(.template)
            .resizable()
            .aspectRatio(contentMode: .fit)
            .foregroundColor(color ?? .secondary)
            .frame(width: size, height: size)
    }
}
