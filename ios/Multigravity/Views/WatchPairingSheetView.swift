import SwiftUI

/// Secondary Settings destination for independent Apple Watch pairing:
/// iPhone scans the desktop `mgy pair` QR code without consuming it and hands off the ticket
/// via encrypted WatchConnectivity so the Watch derives its own independent ECDH P-256 identity.
public struct WatchPairingSheetView: View {
    @State private var bridge = WatchPairingBridge.shared
    @State private var showScanner = false

    public init() {}

    private static let watchLanguageChoices: [(code: String, nativeName: String)] = [
        ("zh-Hans", "简体中文"),
        ("zh-Hant", "繁體中文"),
        ("en", "English"),
        ("de", "Deutsch"),
        ("ja", "日本語"),
        ("ko", "한국어"),
        ("fr", "Français"),
        ("es", "Español"),
        ("pt-BR", "Português (BR)"),
        ("it", "Italiano"),
        ("ru", "Русский"),
        ("uk", "Українська"),
        ("pl", "Polski"),
        ("tr", "Türkçe"),
        ("vi", "Tiếng Việt"),
        ("th", "ไทย"),
        ("id", "Bahasa Indonesia"),
        ("ms", "Bahasa Melayu"),
        ("ar", "العربية"),
        ("he", "עברית"),
    ]

    private var currentIOSLanguageNativeName: String {
        let code = AppUILanguage.current.rawValue
        return Self.watchLanguageChoices.first(where: { $0.code == code })?.nativeName ?? code
    }

    public var body: some View {
        Form {
            Section {
                HStack(spacing: 12) {
                    Image("AppLogoTransparent")
                        .renderingMode(.original)
                        .resizable()
                        .aspectRatio(contentMode: .fit)
                        .frame(width: 34, height: 22)
                        .padding(8)
                        .background(Color.indigo.opacity(0.12), in: RoundedRectangle(cornerRadius: 12, style: .continuous))

                    VStack(alignment: .leading, spacing: 3) {
                        Text("Apple Watch 独立直连")
                            .font(.headline)
                        Text("手表在 iPhone 身边时默认通过手机自动连接；仅在需要脱离手机 5G/Wi-Fi 独立使用时，再在此扫码启用独立直连。")
                            .font(.caption)
                            .foregroundColor(.secondary)
                    }
                }
                .padding(.vertical, 4)

                statusRow(
                    title: String(localized: "伴侣自动连接"),
                    value: bridge.isCompanionModeAvailable
                        ? String(localized: "已就绪 · 靠近手机自动连接")
                        : (bridge.isWatchPaired ? String(localized: "待安装手表端 App") : String(localized: "未配对 Apple Watch")),
                    tint: bridge.isCompanionModeAvailable ? .green : .orange
                )

                statusRow(
                    title: String(localized: "手表连接状态"),
                    value: bridge.isWatchPaired
                        ? (bridge.isWatchAppInstalled
                            ? (bridge.isReachable ? String(localized: "已连接 · 可实时传输") : String(localized: "已配对 · 后台待同步"))
                            : String(localized: "未安装手表端 App"))
                        : String(localized: "未配对 Apple Watch"),
                    tint: bridge.isWatchPaired && bridge.isWatchAppInstalled ? .green : .orange
                )

                if let devId = bridge.lastWatchDeviceId, !devId.isEmpty {
                    statusRow(
                        title: String(localized: "最近配对主机"),
                        value: bridge.lastWatchHostName ?? String(localized: "开发主机"),
                        tint: .indigo
                    )
                    HStack {
                        Text("手表设备 ID")
                        Spacer()
                        Text(String(devId.prefix(12)))
                            .font(.system(.caption, design: .monospaced))
                            .foregroundColor(.secondary)
                    }
                }

                Picker(selection: Binding(
                    get: { bridge.watchLanguagePreference },
                    set: { bridge.setWatchLanguagePreference($0) }
                )) {
                    Text(String(localized: "跟随 iPhone App") + " (\(currentIOSLanguageNativeName))")
                        .tag("follow_iphone")
                    Text("跟随手表系统")
                        .tag("system")
                    ForEach(Self.watchLanguageChoices, id: \.code) { item in
                        Text(item.nativeName).tag(item.code)
                    }
                } label: {
                    Text("手表语言")
                }
            } header: {
                Text("概览")
            }

            Section {
                stepRow(number: "1", text: String(localized: "在电脑主机终端运行 mgy pair 生成配对二维码"))
                stepRow(number: "2", text: String(localized: "点击下方按钮用 iPhone 代扫二维码（不消耗本机配对）"))
                stepRow(number: "3", text: String(localized: "手表接收加密票据后独立完成 E2EE 握手并直连主机"))
            } header: {
                Text("配对流程")
            }

            Section {
                Button {
                    bridge.resetTransferState()
                    showScanner = true
                } label: {
                    HStack {
                        Spacer()
                        Label("扫描主机二维码配对手表", systemImage: "qrcode.viewfinder")
                            .font(.headline)
                        Spacer()
                    }
                    .padding(.vertical, 4)
                }
                .buttonStyle(.borderedProminent)
                .tint(.indigo)
                .listRowBackground(Color.clear)
                .listRowInsets(EdgeInsets(top: 4, leading: 0, bottom: 4, trailing: 0))
                .disabled(!bridge.isWatchPaired)

                transferFeedbackView
            } footer: {
                Text("配对完成后可在电脑端设备管理中随时单独吊销手表，不影响当前 iPhone 的连接。")
            }
        }
        .navigationTitle("Apple Watch")
        .navigationBarTitleDisplayMode(.inline)
        .onAppear {
            bridge.activate()
        }
        .sheet(isPresented: $showScanner) {
            QRScannerView { info in
                showScanner = false
                bridge.handoffPairingToWatch(info)
            }
        }
    }

    @ViewBuilder
    private var transferFeedbackView: some View {
        switch bridge.transferState {
        case .idle:
            EmptyView()
        case .sending:
            HStack(spacing: 8) {
                ProgressView()
                Text("正在向 Apple Watch 加密转交配对票据...")
                    .font(.subheadline)
                    .foregroundColor(.secondary)
            }
        case .queuedForWatch(let hostLabel):
            Label {
                Text("已向手表发送「\(hostLabel)」配对票据，请在手表打开 Multigravity 自动完成独立握手。")
                    .font(.subheadline)
            } icon: {
                Image(systemName: "arrow.triangle.2.circlepath.circle.fill")
                    .foregroundColor(.indigo)
            }
        case .pairedOnWatch(let hostLabel, _):
            Label {
                Text("Apple Watch 已独立完成 E2EE 握手并直连「\(hostLabel)」。")
                    .font(.subheadline)
            } icon: {
                Image(systemName: "checkmark.circle.fill")
                    .foregroundColor(.green)
            }
        case .failed(let msg):
            Label {
                Text(msg)
                    .font(.subheadline)
                    .foregroundColor(.red)
            } icon: {
                Image(systemName: "exclamationmark.triangle.fill")
                    .foregroundColor(.red)
            }
        }
    }

    private func statusRow(title: String, value: String, tint: Color) -> some View {
        ViewThatFits(in: .horizontal) {
            HStack(spacing: 10) {
                Text(title)
                    .lineLimit(1)
                    .fixedSize(horizontal: true, vertical: false)
                Spacer(minLength: 8)
                HStack(spacing: 5) {
                    Circle()
                        .fill(tint)
                        .frame(width: 7, height: 7)
                    Text(value)
                        .font(.subheadline)
                        .foregroundColor(.secondary)
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)
                }
            }

            VStack(alignment: .leading, spacing: 4) {
                Text(title)
                    .fixedSize(horizontal: false, vertical: true)
                HStack(alignment: .center, spacing: 5) {
                    Circle()
                        .fill(tint)
                        .frame(width: 7, height: 7)
                    Text(value)
                        .font(.subheadline)
                        .foregroundColor(.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
        }
    }

    private func stepRow(number: String, text: String) -> some View {
        HStack(alignment: .top, spacing: 10) {
            Text(number)
                .font(.caption.bold())
                .foregroundColor(.white)
                .frame(width: 20, height: 20)
                .background(Color.indigo, in: Circle())
            Text(text)
                .font(.subheadline)
                .foregroundColor(.primary)
        }
        .padding(.vertical, 2)
    }
}
