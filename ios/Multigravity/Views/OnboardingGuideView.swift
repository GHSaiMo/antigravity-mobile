import SwiftUI

public struct OnboardingGuideView: View {
    public var onScanTapped: () -> Void
    public var onManualInputTapped: (() -> Void)?
    public var onDemoTapped: (() -> Void)?
    public var onEasterEggTap: (() -> Void)?
    
    @Environment(\.openURL) private var openURL
    
    private enum CopyTarget {
        case agent
        case unix
        case win
    }

    private var agentInstallPrompt: String {
        String(localized: "请读取 https://multigravity.app/install.md，在这台电脑上安装并配置 Multigravity (mgy) 为后台常驻服务，然后生成配对二维码或链接让我连接手机。")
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
    private let runCommand = "mgy"
    @State private var isAgentCopied = false
    @State private var isUnixCopied = false
    @State private var isWinCopied = false
    @State private var showManualCommands = false
    
    public init(
        onScanTapped: @escaping () -> Void,
        onManualInputTapped: (() -> Void)? = nil,
        onDemoTapped: (() -> Void)? = nil,
        onEasterEggTap: (() -> Void)? = nil
    ) {
        self.onScanTapped = onScanTapped
        self.onManualInputTapped = onManualInputTapped
        self.onDemoTapped = onDemoTapped
        self.onEasterEggTap = onEasterEggTap
    }
    
    private func copyCommand(_ command: String, target: CopyTarget) {
        UIPasteboard.general.string = command
        let generator = UINotificationFeedbackGenerator()
        generator.notificationOccurred(.success)
        switch target {
        case .agent:
            isAgentCopied = true
        case .unix:
            isUnixCopied = true
        case .win:
            isWinCopied = true
        }
        DispatchQueue.main.asyncAfter(deadline: .now() + 2.0) {
            switch target {
            case .agent:
                isAgentCopied = false
            case .unix:
                isUnixCopied = false
            case .win:
                isWinCopied = false
            }
        }
    }
    
    public var body: some View {
        GeometryReader { geometry in
            ScrollView(.vertical, showsIndicators: false) {
                VStack(spacing: 18) {
                    // Header & Branding
                    VStack(spacing: 10) {
                        Image("AppLogo")
                            .resizable()
                            .aspectRatio(contentMode: .fit)
                            .frame(width: 68, height: 68)
                            .clipShape(RoundedRectangle(cornerRadius: 16, style: .continuous))
                            .overlay(
                                RoundedRectangle(cornerRadius: 16, style: .continuous)
                                    .stroke(Color.primary.opacity(0.08), lineWidth: 1)
                            )
                            .shadow(color: Color.black.opacity(0.15), radius: 10, x: 0, y: 5)
                            .contentShape(Rectangle())
                            .onTapGesture {
                                onEasterEggTap?()
                            }
                        
                        Text("欢迎使用 Multigravity")
                            .font(.system(size: 23, weight: .bold))
                            .foregroundColor(.primary)
                            .contentShape(Rectangle())
                            .onTapGesture {
                                onEasterEggTap?()
                            }
                        
                        Text("本地 AI Agent 移动伴侣\n随时随地监控任务状态、下发指令")
                            .font(.system(size: 13.5))
                            .foregroundColor(.secondary)
                            .multilineTextAlignment(.center)
                            .lineSpacing(4)
                            .padding(.horizontal, 16)
                    }
                    .padding(.top, 4)

                    // Demo mode: prominent CTA above the fold so users and reviewers can try without a desktop gateway
                    if let onDemoTapped {
                        Button(action: onDemoTapped) {
                            HStack(spacing: 10) {
                                Image(systemName: "play.circle.fill")
                                    .font(.system(size: 20))
                                    .foregroundColor(.indigo)
                                VStack(alignment: .leading, spacing: 2) {
                                    Text("体验演示模式（无需连接电脑）")
                                        .font(.system(size: 14.5, weight: .semibold))
                                        .foregroundColor(.primary)
                                        .multilineTextAlignment(.leading)
                                        .fixedSize(horizontal: false, vertical: true)
                                    Text("离线预览完整会话、任务流、终端与项目切换")
                                        .font(.system(size: 11.5))
                                        .foregroundColor(.secondary)
                                        .multilineTextAlignment(.leading)
                                        .fixedSize(horizontal: false, vertical: true)
                                }
                                Spacer()
                                Image(systemName: "chevron.right")
                                    .font(.system(size: 12, weight: .semibold))
                                    .foregroundColor(.indigo)
                            }
                            .padding(.vertical, 12)
                            .padding(.horizontal, 14)
                            .background(Color.indigo.opacity(0.08))
                            .overlay(
                                RoundedRectangle(cornerRadius: 12)
                                    .stroke(Color.indigo.opacity(0.28), lineWidth: 1)
                            )
                            .cornerRadius(12)
                        }
                        .accessibilityIdentifier("demoModeButton")
                        .padding(.horizontal, 18)
                    }
                    
                    // Step 1: Download & Run Gateway
                    VStack(alignment: .leading, spacing: 12) {
                        HStack(spacing: 9) {
                            ZStack {
                                Circle()
                                    .fill(Color.blue.opacity(0.15))
                                    .frame(width: 26, height: 26)
                                Text("1")
                                    .font(.system(size: 13.5, weight: .bold))
                                    .foregroundColor(.blue)
                            }
                            Text("在电脑上启动网关服务")
                                .font(.system(size: 16, weight: .semibold))
                                .foregroundColor(.primary)
                        }
                        
                        Text("手机端需配合运行在 Mac、Linux 或 Windows 电脑上的开源本地网关协同工作，打通安全直连。")
                            .font(.system(size: 12.5))
                            .foregroundColor(.secondary)
                            .lineSpacing(3.5)
                            .lineLimit(nil)
                            .fixedSize(horizontal: false, vertical: true)
                        
                        // Primary: One-click AI Agent setup prompt (cross-platform + background daemon)
                        VStack(alignment: .leading, spacing: 10) {
                            VStack(alignment: .leading, spacing: 7) {
                                HStack(spacing: 6) {
                                    HStack(spacing: 5) {
                                        Image(systemName: "sparkles")
                                            .font(.system(size: 11.5, weight: .semibold))
                                            .foregroundColor(.indigo)
                                        Text("发给电脑上的 AI Agent")
                                            .font(.system(size: 12, weight: .semibold))
                                            .foregroundColor(.primary)
                                            .lineLimit(1)
                                        Text("推荐")
                                            .font(.system(size: 10, weight: .semibold))
                                            .foregroundColor(.indigo)
                                            .padding(.horizontal, 5)
                                            .padding(.vertical, 1.5)
                                            .background(
                                                Capsule()
                                                    .fill(Color.indigo.opacity(0.12))
                                            )
                                    }
                                    Spacer(minLength: 4)
                                    Button(action: { copyCommand(agentInstallPrompt, target: .agent) }) {
                                        HStack(spacing: 4) {
                                            Image(systemName: isAgentCopied ? "checkmark" : "doc.on.doc")
                                                .font(.system(size: 11, weight: .semibold))
                                                .frame(width: 13, height: 13)
                                            Text(isAgentCopied ? String(localized: "已复制") : String(localized: "一键复制"))
                                                .font(.system(size: 11, weight: .semibold))
                                                .lineLimit(1)
                                        }
                                        .fixedSize(horizontal: true, vertical: false)
                                        .foregroundColor(isAgentCopied ? .green : .blue)
                                        .padding(.horizontal, 8)
                                        .frame(minWidth: 70, minHeight: 24)
                                        .background(
                                            RoundedRectangle(cornerRadius: 6, style: .continuous)
                                                .fill(isAgentCopied ? Color.green.opacity(0.12) : Color.blue.opacity(0.1))
                                        )
                                    }
                                    .buttonStyle(.plain)
                                    .animation(.easeInOut(duration: 0.2), value: isAgentCopied)
                                }
                                .frame(minHeight: 24)
                                
                                Button(action: { copyCommand(agentInstallPrompt, target: .agent) }) {
                                    Text(agentInstallPrompt)
                                        .font(.system(size: 12, weight: .regular))
                                        .foregroundColor(.primary)
                                        .lineSpacing(3.5)
                                        .multilineTextAlignment(.leading)
                                        .fixedSize(horizontal: false, vertical: true)
                                        .frame(maxWidth: .infinity, alignment: .leading)
                                        .padding(.horizontal, 10)
                                        .padding(.vertical, 9)
                                        .background(
                                            RoundedRectangle(cornerRadius: 8, style: .continuous)
                                                .fill(Color(uiColor: .tertiarySystemBackground))
                                        )
                                        .overlay(
                                            RoundedRectangle(cornerRadius: 8, style: .continuous)
                                                .stroke(Color.indigo.opacity(0.18), lineWidth: 1)
                                        )
                                }
                                .buttonStyle(.plain)
                                
                                Text("支持 macOS / Windows / Linux · 自动安装并后台常驻")
                                    .font(.system(size: 11))
                                    .foregroundColor(.secondary)
                                    .fixedSize(horizontal: false, vertical: true)
                                    .padding(.horizontal, 2)
                            }
                            
                            Divider()
                                .opacity(0.5)
                            
                            // Collapsible fallback: manual terminal installation scripts
                            Button(action: {
                                withAnimation(.easeInOut(duration: 0.2)) {
                                    showManualCommands.toggle()
                                }
                            }) {
                                HStack(spacing: 6) {
                                    Image(systemName: "terminal")
                                        .font(.system(size: 11, weight: .medium))
                                        .foregroundColor(.secondary)
                                    Text("手动终端安装命令")
                                        .font(.system(size: 12, weight: .medium))
                                        .foregroundColor(.secondary)
                                    Spacer()
                                    Image(systemName: showManualCommands ? "chevron.up" : "chevron.down")
                                        .font(.system(size: 11, weight: .semibold))
                                        .foregroundColor(.secondary)
                                }
                                .contentShape(Rectangle())
                                .padding(.vertical, 2)
                            }
                            .buttonStyle(.plain)
                            
                            if showManualCommands {
                                VStack(alignment: .leading, spacing: 11) {
                                    // macOS / Linux
                                    VStack(alignment: .leading, spacing: 6) {
                                        HStack {
                                            HStack(spacing: 4.5) {
                                                Image(systemName: "applelogo")
                                                    .font(.system(size: 11.5))
                                                    .foregroundColor(.secondary)
                                                    .frame(width: 12, height: 12)
                                                Text("macOS")
                                                    .font(.system(size: 11.5, weight: .semibold))
                                                    .foregroundColor(.primary)
                                                Text("/")
                                                    .font(.system(size: 11.5, weight: .semibold))
                                                    .foregroundColor(.secondary)
                                                LinuxLogoView(size: 11.5)
                                                    .frame(width: 12, height: 12)
                                                Text("Linux")
                                                    .font(.system(size: 11.5, weight: .semibold))
                                                    .foregroundColor(.primary)
                                            }
                                            .lineLimit(1)
                                            Spacer()
                                            Button(action: { copyCommand(unixInstallCommand, target: .unix) }) {
                                                HStack(spacing: 4) {
                                                    Image(systemName: isUnixCopied ? "checkmark" : "doc.on.doc")
                                                        .font(.system(size: 11, weight: .semibold))
                                                        .frame(width: 13, height: 13)
                                                    Text(isUnixCopied ? String(localized: "已复制") : String(localized: "一键复制"))
                                                        .font(.system(size: 11, weight: .semibold))
                                                        .lineLimit(1)
                                                }
                                                .fixedSize(horizontal: true, vertical: false)
                                                .foregroundColor(isUnixCopied ? .green : .blue)
                                                .padding(.horizontal, 8)
                                                .frame(minWidth: 70, minHeight: 24)
                                                .background(
                                                    RoundedRectangle(cornerRadius: 6, style: .continuous)
                                                        .fill(isUnixCopied ? Color.green.opacity(0.12) : Color.blue.opacity(0.1))
                                                )
                                            }
                                            .buttonStyle(.plain)
                                            .animation(.easeInOut(duration: 0.2), value: isUnixCopied)
                                        }
                                        .frame(height: 24)
                                        
                                        Button(action: { copyCommand(unixInstallCommand, target: .unix) }) {
                                            ScrollView(.horizontal, showsIndicators: false) {
                                                Text(unixInstallCommand)
                                                    .font(.system(size: 11.5, weight: .regular, design: .monospaced))
                                                    .foregroundColor(.primary)
                                                    .lineLimit(1)
                                                    .padding(.horizontal, 9)
                                                    .padding(.vertical, 8.5)
                                            }
                                            .frame(maxWidth: .infinity, alignment: .leading)
                                            .background(
                                                RoundedRectangle(cornerRadius: 7, style: .continuous)
                                                    .fill(Color(uiColor: .tertiarySystemBackground))
                                            )
                                            .overlay(
                                                RoundedRectangle(cornerRadius: 7, style: .continuous)
                                                    .stroke(Color.primary.opacity(0.06), lineWidth: 1)
                                            )
                                        }
                                        .buttonStyle(.plain)
                                    }
                                    
                                    // Windows (PowerShell)
                                    VStack(alignment: .leading, spacing: 6) {
                                        HStack {
                                            HStack(spacing: 5) {
                                                WindowsLogoView(size: 11.5)
                                                    .frame(width: 12, height: 12)
                                                Text("Windows (PowerShell)")
                                                    .font(.system(size: 11.5, weight: .semibold))
                                                    .foregroundColor(.primary)
                                                    .lineLimit(1)
                                            }
                                            Spacer()
                                            Button(action: { copyCommand(winInstallCommand, target: .win) }) {
                                                HStack(spacing: 4) {
                                                    Image(systemName: isWinCopied ? "checkmark" : "doc.on.doc")
                                                        .font(.system(size: 11, weight: .semibold))
                                                        .frame(width: 13, height: 13)
                                                    Text(isWinCopied ? String(localized: "已复制") : String(localized: "一键复制"))
                                                        .font(.system(size: 11, weight: .semibold))
                                                        .lineLimit(1)
                                                }
                                                .fixedSize(horizontal: true, vertical: false)
                                                .foregroundColor(isWinCopied ? .green : .blue)
                                                .padding(.horizontal, 8)
                                                .frame(minWidth: 70, minHeight: 24)
                                                .background(
                                                    RoundedRectangle(cornerRadius: 6, style: .continuous)
                                                        .fill(isWinCopied ? Color.green.opacity(0.12) : Color.blue.opacity(0.1))
                                                )
                                            }
                                            .buttonStyle(.plain)
                                            .animation(.easeInOut(duration: 0.2), value: isWinCopied)
                                        }
                                        .frame(height: 24)
                                        
                                        Button(action: { copyCommand(winInstallCommand, target: .win) }) {
                                            ScrollView(.horizontal, showsIndicators: false) {
                                                Text(winInstallCommand)
                                                    .font(.system(size: 11.5, weight: .regular, design: .monospaced))
                                                    .foregroundColor(.primary)
                                                    .lineLimit(1)
                                                    .padding(.horizontal, 9)
                                                    .padding(.vertical, 8.5)
                                            }
                                            .frame(maxWidth: .infinity, alignment: .leading)
                                            .background(
                                                RoundedRectangle(cornerRadius: 7, style: .continuous)
                                                    .fill(Color(uiColor: .tertiarySystemBackground))
                                            )
                                            .overlay(
                                                RoundedRectangle(cornerRadius: 7, style: .continuous)
                                                    .stroke(Color.primary.opacity(0.06), lineWidth: 1)
                                            )
                                        }
                                        .buttonStyle(.plain)
                                    }
                                    
                                    // Run command helper row for mgy (no copy button)
                                    HStack(spacing: 6) {
                                        Text("若已安装网关，直接在终端执行")
                                            .font(.system(size: 12))
                                            .foregroundColor(.secondary)
                                        Text(runCommand)
                                            .font(.system(size: 12, weight: .bold, design: .monospaced))
                                            .foregroundColor(.indigo)
                                            .padding(.horizontal, 7)
                                            .padding(.vertical, 2)
                                            .background(
                                                RoundedRectangle(cornerRadius: 5, style: .continuous)
                                                    .fill(Color(uiColor: .tertiarySystemBackground))
                                            )
                                    }
                                    .padding(.horizontal, 2)
                                    .padding(.top, 2)
                                }
                                .transition(.opacity.combined(with: .move(edge: .top)))
                            }
                        }
                        .padding(12)
                        .background(
                            RoundedRectangle(cornerRadius: 12, style: .continuous)
                                .fill(Color(uiColor: .tertiarySystemFill).opacity(0.5))
                        )
                        
                        // GitHub guide button
                        Button(action: {
                            if let url = URL(string: "https://github.com/GHSaiMo/antigravity-mobile#readme") {
                                openURL(url)
                            }
                        }) {
                            HStack {
                                Image(systemName: "arrow.down.circle.fill")
                                    .font(.system(size: 14))
                                Text("查看 GitHub 部署指南与下载")
                                    .font(.system(size: 13.5, weight: .medium))
                                Spacer()
                                Image(systemName: "arrow.up.right")
                                    .font(.system(size: 11.5))
                            }
                            .foregroundColor(.blue)
                            .padding(.horizontal, 14)
                            .padding(.vertical, 10)
                            .background(Color.blue.opacity(0.08))
                            .cornerRadius(9)
                        }
                    }
                    .padding(16)
                    .background(Color(uiColor: .secondarySystemBackground))
                    .cornerRadius(16)
                    .padding(.horizontal, 18)
                    
                    // Step 2: Scan QR Code & Pair
                    VStack(alignment: .leading, spacing: 12) {
                        HStack(spacing: 9) {
                            ZStack {
                                Circle()
                                    .fill(Color.indigo.opacity(0.15))
                                    .frame(width: 26, height: 26)
                                Text("2")
                                    .font(.system(size: 13.5, weight: .bold))
                                    .foregroundColor(.indigo)
                            }
                            Text("扫码一键自动配对")
                                .font(.system(size: 16, weight: .semibold))
                                .foregroundColor(.primary)
                        }
                        
                        Text("电脑终端运行网关后会自动生成复合二维码，手机扫码即可直接交换凭证并绑定，零手动配置。")
                            .font(.system(size: 12.5))
                            .foregroundColor(.secondary)
                            .lineSpacing(3.5)
                            .lineLimit(nil)
                            .fixedSize(horizontal: false, vertical: true)
                        
                        Button(action: onScanTapped) {
                            HStack(spacing: 8) {
                                Image(systemName: "qrcode.viewfinder")
                                    .font(.system(size: 17, weight: .bold))
                                Text("扫描电脑端配对二维码")
                                    .font(.system(size: 15.5, weight: .semibold))
                            }
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 14)
                            .foregroundColor(.white)
                            .background(
                                LinearGradient(
                                    colors: [Color.indigo, Color.blue],
                                    startPoint: .leading,
                                    endPoint: .trailing
                                )
                            )
                            .cornerRadius(12)
                            .shadow(color: Color.indigo.opacity(0.25), radius: 6, x: 0, y: 3)
                        }
                        .padding(.top, 2)

                        if let onManualInputTapped {
                            Button(action: onManualInputTapped) {
                                HStack(spacing: 6) {
                                    Image(systemName: "link")
                                        .font(.system(size: 13.5, weight: .medium))
                                    Text("粘贴配对链接或手动输入")
                                        .font(.system(size: 13.5, weight: .medium))
                                }
                                .frame(maxWidth: .infinity)
                                .padding(.vertical, 10)
                                .foregroundColor(.primary)
                                .background(Color(uiColor: .tertiarySystemFill).opacity(0.7))
                                .cornerRadius(10)
                            }
                            .buttonStyle(.plain)
                        }
                    }
                    .padding(16)
                    .background(Color(uiColor: .secondarySystemBackground))
                    .cornerRadius(16)
                    .padding(.horizontal, 18)
                }
                .padding(.top, 16)
                .padding(.bottom, 24)
                .frame(maxWidth: .infinity)
                .frame(minHeight: geometry.size.height)
            }
            .safeAreaInset(edge: .top, spacing: 0) {
                Color(uiColor: .systemBackground)
                    .frame(height: 0.5)
                    .background(Color(uiColor: .systemBackground).ignoresSafeArea(edges: .top))
            }
        }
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
