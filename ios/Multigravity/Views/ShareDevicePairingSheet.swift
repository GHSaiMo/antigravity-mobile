import CoreImage.CIFilterBuiltins
import LocalAuthentication
import SwiftUI
import UIKit

/// Sheet allowing a paired, connected root iOS device to generate a short-lived one-time pairing
/// QR code & pairing link for another phone, iPad, or desktop browser (Web PWA).
struct ShareDevicePairingSheet: View {
    let targetProfileId: String?
    let hostDisplayName: String
    let hostPlatformIcon: String
    let routeDescription: String

    init(
        targetProfileId: String? = nil,
        hostDisplayName: String,
        hostPlatformIcon: String,
        routeDescription: String
    ) {
        self.targetProfileId = targetProfileId
        self.hostDisplayName = hostDisplayName
        self.hostPlatformIcon = hostPlatformIcon
        self.routeDescription = routeDescription
    }

    @Environment(\.dismiss) private var dismiss
    @Environment(\.colorScheme) private var colorScheme

    private enum ViewState: Equatable {
        case authenticating
        case loading
        case active(DelegatedPairSessionResponse)
        case expired(DelegatedPairSessionResponse)
        case paired(DelegatedPairSessionResponse, DelegatedPairDeviceSummary)
        case revoked(String)
        case failed(String, canRetry: Bool)
    }

    @State private var state: ViewState = .authenticating
    @State private var qrImage: UIImage? = nil
    @State private var remainingSeconds: Int = 180
    @State private var isRefreshing: Bool = false
    @State private var isRevoking: Bool = false
    @State private var showRevokeConfirm: Bool = false
    @State private var revokeErrorMessage: String? = nil
    @State private var toastText: String? = nil
    @State private var toastTask: Task<Void, Never>? = nil
    @State private var activeSessionIdForCleanup: String? = nil
    @State private var activeBaseURLForCleanup: URL? = nil
    @State private var activeContextForCleanup: GatewayRequestContext? = nil
    @State private var resolvedRouteDescription: String? = nil
    @State private var pollingTask: Task<Void, Never>? = nil
    @State private var timerTask: Task<Void, Never>? = nil

    var body: some View {
        NavigationStack {
            Group {
                switch state {
                case .authenticating:
                    centeredLoadingBody(
                        icon: "faceid",
                        title: String(localized: "正在验证机主身份"),
                        subtitle: String(localized: "验证通过后将生成一次性配对二维码")
                    )
                case .loading:
                    centeredLoadingBody(
                        icon: nil,
                        title: String(localized: "正在生成配对二维码…"),
                        subtitle: hostDisplayName
                    )
                case .active(let session):
                    qrBody(session: session, isExpired: false)
                case .expired(let session):
                    qrBody(session: session, isExpired: true)
                case .paired(let session, let device):
                    pairedSuccessBody(session: session, device: device)
                case .revoked(let deviceName):
                    revokedBody(deviceName: deviceName)
                case .failed(let message, let canRetry):
                    errorBody(message: message, canRetry: canRetry)
                }
            }
            .background(Color(uiColor: .systemGroupedBackground).ignoresSafeArea())
            .navigationTitle("配对其他设备")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button("完成") {
                        dismiss()
                    }
                    .fontWeight(.semibold)
                    .foregroundColor(.indigo)
                }
            }
            .overlay(alignment: .bottom) {
                if let toast = toastText {
                    HStack(spacing: 6) {
                        Image(systemName: "checkmark.circle.fill")
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundColor(.green)
                        Text(toast)
                            .font(.system(size: 13, weight: .medium))
                            .foregroundColor(.primary)
                    }
                    .padding(.horizontal, 14)
                    .padding(.vertical, 8)
                    .background(.ultraThinMaterial, in: Capsule())
                    .overlay(
                        Capsule()
                            .stroke(Color.primary.opacity(0.1), lineWidth: 0.75)
                    )
                    .shadow(color: Color.black.opacity(0.12), radius: 10, x: 0, y: 4)
                    .padding(.bottom, 20)
                    .transition(.move(edge: .bottom).combined(with: .opacity))
                }
            }
            .animation(.spring(response: 0.28, dampingFraction: 0.85), value: toastText)
            .alert("撤销此设备授权", isPresented: $showRevokeConfirm) {
                Button("取消", role: .cancel) {}
                Button("立即撤销", role: .destructive) {
                    Task { await performRevoke() }
                }
            } message: {
                Text("将立即吊销该新设备的访问凭证并断开连接，不影响当前手机。")
            }
            .task {
                await authenticateAndIssue()
            }
            .onDisappear {
                pollingTask?.cancel()
                pollingTask = nil
                timerTask?.cancel()
                timerTask = nil
                toastTask?.cancel()
                toastTask = nil
                if let sid = activeSessionIdForCleanup, let baseURL = activeBaseURLForCleanup {
                    let cleanupCtx = activeContextForCleanup
                    activeSessionIdForCleanup = nil
                    activeBaseURLForCleanup = nil
                    activeContextForCleanup = nil
                    Task.detached(priority: .utility) {
                        await APIClient.shared.cancelDelegatedPairSession(baseURL: baseURL, sessionId: sid, context: cleanupCtx)
                    }
                }
            }
        }
    }

    // MARK: - Active & Expired QR View

    @ViewBuilder
    private func qrBody(session: DelegatedPairSessionResponse, isExpired: Bool) -> some View {
        let isUrgent = !isExpired && remainingSeconds <= 30
        let cleanWebURL = session.webURL?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""

        ScrollView {
            VStack(spacing: 16) {
                // 1. Host status header + countdown pill
                HStack(spacing: 12) {
                    ZStack {
                        RoundedRectangle(cornerRadius: 10, style: .continuous)
                            .fill(Color.indigo.opacity(0.14))
                            .frame(width: 38, height: 38)
                        Image(systemName: hostPlatformIcon)
                            .font(.system(size: 17, weight: .semibold))
                            .foregroundColor(.indigo)
                    }

                    VStack(alignment: .leading, spacing: 3) {
                        Text(resolvedHostTitle(session))
                            .font(.system(size: 15.5, weight: .semibold))
                            .foregroundColor(.primary)
                            .lineLimit(1)
                        HStack(spacing: 5) {
                            Circle()
                                .fill(Color.green)
                                .frame(width: 7, height: 7)
                            Text(resolvedRouteDescription ?? routeDescription)
                                .font(.system(size: 12.5))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                        }
                    }

                    Spacer(minLength: 8)

                    HStack(spacing: 4) {
                        Image(systemName: isExpired ? "clock.badge.exclamationmark" : "clock")
                            .font(.system(size: 11, weight: .semibold))
                        Text(isExpired ? String(localized: "已过期") : formattedCountdown(remainingSeconds))
                            .font(.system(size: 12.5, weight: .semibold, design: .monospaced))
                            .monospacedDigit()
                    }
                    .foregroundColor(isExpired ? .secondary : (isUrgent ? .orange : .indigo))
                    .padding(.horizontal, 9)
                    .padding(.vertical, 5)
                    .background(
                        (isExpired ? Color.primary.opacity(0.08) : (isUrgent ? Color.orange.opacity(0.14) : Color.indigo.opacity(0.12))),
                        in: Capsule()
                    )
                }
                .padding(.horizontal, 14)
                .padding(.vertical, 12)
                .background(Color(uiColor: .secondarySystemGroupedBackground), in: RoundedRectangle(cornerRadius: 14, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: 14, style: .continuous)
                        .stroke(Color.primary.opacity(colorScheme == .dark ? 0.08 : 0.06), lineWidth: 0.75)
                )

                // 2. Crisp QR card
                VStack(spacing: 14) {
                    ZStack {
                        RoundedRectangle(cornerRadius: 16, style: .continuous)
                            .fill(Color.white)
                            .frame(width: 232, height: 232)
                            .shadow(color: Color.black.opacity(colorScheme == .dark ? 0.25 : 0.08), radius: 12, x: 0, y: 4)
                            .overlay(
                                RoundedRectangle(cornerRadius: 16, style: .continuous)
                                    .stroke(Color.black.opacity(0.06), lineWidth: 0.75)
                            )

                        if let img = qrImage {
                            Image(uiImage: img)
                                .interpolation(.none)
                                .resizable()
                                .scaledToFit()
                                .frame(width: 204, height: 204)
                                .blur(radius: isExpired ? 8 : 0)
                                .opacity(isExpired ? 0.3 : 1.0)
                        } else {
                            ProgressView()
                                .tint(.indigo)
                        }

                        if isExpired {
                            VStack(spacing: 10) {
                                Text("配对码已过期")
                                    .font(.system(size: 14, weight: .semibold))
                                    .foregroundColor(.primary)
                                Button {
                                    Task { await issueNewSession() }
                                } label: {
                                    Label("重新生成", systemImage: "arrow.clockwise")
                                        .font(.system(size: 14, weight: .semibold))
                                        .foregroundColor(.white)
                                        .padding(.horizontal, 16)
                                        .padding(.vertical, 8)
                                        .background(Color.indigo, in: Capsule())
                                }
                                .buttonStyle(.plain)
                                .disabled(isRefreshing)
                            }
                            .padding(14)
                            .background(.ultraThinMaterial, in: RoundedRectangle(cornerRadius: 14, style: .continuous))
                        }
                    }
                    .padding(.top, 6)

                    VStack(spacing: 4) {
                        Text("用另一台手机 / iPad 扫描二维码")
                            .font(.system(size: 15, weight: .semibold))
                            .foregroundColor(.primary)
                        Text("如在电脑浏览器配对，直接复制下方链接或配对码粘贴")
                            .font(.system(size: 12.5))
                            .foregroundColor(.secondary)
                            .multilineTextAlignment(.center)
                    }

                    HStack(spacing: 6) {
                        Circle()
                            .fill(isExpired ? Color.secondary : Color.teal)
                            .frame(width: 7, height: 7)
                        Text(isExpired ? String(localized: "当前配对码已失效，请重新生成") : String(localized: "等待新设备扫码或输入配对码…"))
                            .font(.system(size: 12, weight: .medium))
                            .foregroundColor(.secondary)
                    }
                    .padding(.horizontal, 12)
                    .padding(.vertical, 6)
                    .background(Color.primary.opacity(colorScheme == .dark ? 0.06 : 0.045), in: Capsule())
                }
                .frame(maxWidth: .infinity)
                .padding(.horizontal, 18)
                .padding(.vertical, 20)
                .background(Color(uiColor: .secondarySystemGroupedBackground), in: RoundedRectangle(cornerRadius: 18, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: 18, style: .continuous)
                        .stroke(Color.primary.opacity(colorScheme == .dark ? 0.08 : 0.06), lineWidth: 0.75)
                )

                // 3. Copy controls
                VStack(spacing: 10) {
                    Button {
                        copyText(session.uri, toast: String(localized: "已复制配对链接"))
                    } label: {
                        HStack(spacing: 8) {
                            Image(systemName: "doc.on.doc.fill")
                                .font(.system(size: 15, weight: .semibold))
                            Text("复制配对链接")
                                .font(.system(size: 16, weight: .semibold))
                        }
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 13)
                        .foregroundColor(.white)
                        .background(isExpired ? Color.indigo.opacity(0.4) : Color.indigo, in: RoundedRectangle(cornerRadius: 13, style: .continuous))
                    }
                    .buttonStyle(.plain)
                    .disabled(isExpired)

                    HStack(spacing: 10) {
                        Button {
                            copyText(session.code, toast: String(localized: "已复制配对码"))
                        } label: {
                            HStack(spacing: 6) {
                                Image(systemName: "key.horizontal")
                                    .font(.system(size: 14, weight: .medium))
                                Text("复制配对码")
                                    .font(.system(size: 14, weight: .medium))
                                    .lineLimit(1)
                            }
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 11)
                            .foregroundColor(isExpired ? .secondary : .primary)
                            .background(Color(uiColor: .secondarySystemGroupedBackground), in: RoundedRectangle(cornerRadius: 12, style: .continuous))
                            .overlay(
                                RoundedRectangle(cornerRadius: 12, style: .continuous)
                                    .stroke(Color.primary.opacity(colorScheme == .dark ? 0.1 : 0.08), lineWidth: 0.75)
                            )
                        }
                        .buttonStyle(.plain)
                        .disabled(isExpired)

                        if !cleanWebURL.isEmpty {
                            Button {
                                copyText(cleanWebURL, toast: String(localized: "已复制网页地址"))
                            } label: {
                                HStack(spacing: 6) {
                                    Image(systemName: "safari")
                                        .font(.system(size: 14, weight: .medium))
                                    Text("复制网页地址")
                                        .font(.system(size: 14, weight: .medium))
                                        .lineLimit(1)
                                }
                                .frame(maxWidth: .infinity)
                                .padding(.vertical, 11)
                                .foregroundColor(.primary)
                                .background(Color(uiColor: .secondarySystemGroupedBackground), in: RoundedRectangle(cornerRadius: 12, style: .continuous))
                                .overlay(
                                    RoundedRectangle(cornerRadius: 12, style: .continuous)
                                        .stroke(Color.primary.opacity(colorScheme == .dark ? 0.1 : 0.08), lineWidth: 0.75)
                                )
                            }
                            .buttonStyle(.plain)
                        }
                    }
                }

                // 4. Security footer + refresh
                HStack(alignment: .center, spacing: 10) {
                    Label {
                        Text("一次性有效 · 关闭页面即作废 · 仅限本人设备")
                            .font(.system(size: 12))
                            .foregroundColor(.secondary)
                    } icon: {
                        Image(systemName: "lock.shield")
                            .font(.system(size: 13, weight: .medium))
                            .foregroundColor(.teal)
                    }

                    Spacer(minLength: 4)

                    Button {
                        Task { await issueNewSession() }
                    } label: {
                        HStack(spacing: 4) {
                            if isRefreshing {
                                ProgressView()
                                    .controlSize(.mini)
                                    .tint(.indigo)
                            } else {
                                Image(systemName: "arrow.clockwise")
                                    .font(.system(size: 12, weight: .semibold))
                            }
                            Text("刷新")
                                .font(.system(size: 12.5, weight: .semibold))
                        }
                        .foregroundColor(.indigo)
                    }
                    .buttonStyle(.plain)
                    .disabled(isRefreshing)
                }
                .padding(.horizontal, 4)
                .padding(.top, 2)
            }
            .padding(.horizontal, 16)
            .padding(.vertical, 14)
        }
    }

    // MARK: - Paired Success View

    @ViewBuilder
    private func pairedSuccessBody(session: DelegatedPairSessionResponse, device: DelegatedPairDeviceSummary) -> some View {
        VStack(spacing: 20) {
            Spacer(minLength: 18)

            VStack(spacing: 12) {
                ZStack {
                    Circle()
                        .fill(Color.green.opacity(0.14))
                        .frame(width: 76, height: 76)
                    Image(systemName: "checkmark.circle.fill")
                        .font(.system(size: 46, weight: .semibold))
                        .foregroundColor(.green)
                }

                Text("新设备已配对成功")
                    .font(.system(size: 22, weight: .bold))
                    .foregroundColor(.primary)

                Text(String(localized: "已安全接入「\(resolvedHostTitle(session))」，当前二维码已自动作废。"))
                    .font(.system(size: 14))
                    .foregroundColor(.secondary)
                    .multilineTextAlignment(.center)
                    .padding(.horizontal, 20)
            }

            VStack(spacing: 0) {
                infoRow(title: String(localized: "新设备名称"), value: device.deviceName.isEmpty ? String(localized: "新设备") : device.deviceName, valueColor: .primary, monospaced: false)
                Divider().padding(.leading, 16)
                infoRow(title: String(localized: "客户端类型"), value: formattedPlatform(device.platform), valueColor: .secondary, monospaced: false)
                Divider().padding(.leading, 16)
                infoRow(title: String(localized: "新设备 ID"), value: abbreviatedId(device.deviceId), valueColor: .secondary, monospaced: true)
                Divider().padding(.leading, 16)
                HStack {
                    Text("通信加密")
                        .font(.system(size: 14.5))
                        .foregroundColor(.primary)
                    Spacer()
                    HStack(spacing: 5) {
                        Image(systemName: device.e2eeReady == true ? "lock.fill" : "network")
                            .font(.system(size: 11, weight: .semibold))
                        Text(device.e2eeReady == true ? String(localized: "E2EE 端到端加密已就绪") : String(localized: "局域网直连"))
                            .font(.system(size: 13.5, weight: .medium))
                    }
                    .foregroundColor(device.e2eeReady == true ? .green : .secondary)
                }
                .padding(.horizontal, 16)
                .padding(.vertical, 13)
                Divider().padding(.leading, 16)
                infoRow(title: String(localized: "授权来源"), value: String(localized: "本机 · 刚刚"), valueColor: .secondary, monospaced: false)
            }
            .background(Color(uiColor: .secondarySystemGroupedBackground), in: RoundedRectangle(cornerRadius: 16, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 16, style: .continuous)
                    .stroke(Color.primary.opacity(colorScheme == .dark ? 0.08 : 0.06), lineWidth: 0.75)
            )
            .padding(.horizontal, 16)

            if let revErr = revokeErrorMessage {
                Text(revErr)
                    .font(.system(size: 12.5))
                    .foregroundColor(.red)
                    .multilineTextAlignment(.center)
                    .padding(.horizontal, 24)
            } else {
                Text("此次授权已写入电脑端审计日志，随时可在电脑终端执行 mgy devices 管理或吊销设备。")
                    .font(.system(size: 12.5))
                    .foregroundColor(.secondary)
                    .multilineTextAlignment(.center)
                    .padding(.horizontal, 28)
            }

            Spacer()

            VStack(spacing: 12) {
                Button {
                    dismiss()
                } label: {
                    Text("完成")
                        .font(.system(size: 16, weight: .semibold))
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 13)
                        .foregroundColor(.white)
                        .background(Color.indigo, in: RoundedRectangle(cornerRadius: 13, style: .continuous))
                }
                .buttonStyle(.plain)

                Button {
                    showRevokeConfirm = true
                } label: {
                    HStack(spacing: 5) {
                        if isRevoking {
                            ProgressView()
                                .controlSize(.mini)
                                .tint(.red)
                        } else {
                            Image(systemName: "xmark.shield")
                                .font(.system(size: 13.5, weight: .medium))
                        }
                        Text("不是本人操作？立即撤销此设备")
                            .font(.system(size: 14, weight: .medium))
                    }
                    .foregroundColor(.red)
                    .padding(.vertical, 6)
                }
                .buttonStyle(.plain)
                .disabled(isRevoking)
            }
            .padding(.horizontal, 16)
            .padding(.bottom, 16)
        }
    }

    // MARK: - Auxiliary States

    @ViewBuilder
    private func revokedBody(deviceName: String) -> some View {
        VStack(spacing: 18) {
            Spacer()
            ZStack {
                Circle()
                    .fill(Color.orange.opacity(0.14))
                    .frame(width: 72, height: 72)
                Image(systemName: "checkmark.shield.fill")
                    .font(.system(size: 38, weight: .semibold))
                    .foregroundColor(.orange)
            }
            Text("已撤销该设备授权")
                .font(.system(size: 20, weight: .bold))
            Text(String(localized: "已移除「\(deviceName)」的访问权限并断开连接，当前手机不受影响。"))
                .font(.system(size: 14))
                .foregroundColor(.secondary)
                .multilineTextAlignment(.center)
                .padding(.horizontal, 28)
            Spacer()
            Button {
                dismiss()
            } label: {
                Text("完成")
                    .font(.system(size: 16, weight: .semibold))
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 13)
                    .foregroundColor(.white)
                    .background(Color.indigo, in: RoundedRectangle(cornerRadius: 13, style: .continuous))
            }
            .buttonStyle(.plain)
            .padding(.horizontal, 16)
            .padding(.bottom, 20)
        }
    }

    @ViewBuilder
    private func errorBody(message: String, canRetry: Bool) -> some View {
        VStack(spacing: 16) {
            Spacer()
            ZStack {
                Circle()
                    .fill(Color.orange.opacity(0.14))
                    .frame(width: 68, height: 68)
                Image(systemName: "exclamationmark.triangle.fill")
                    .font(.system(size: 32, weight: .semibold))
                    .foregroundColor(.orange)
            }
            Text("无法生成配对二维码")
                .font(.system(size: 19, weight: .bold))
            Text(message)
                .font(.system(size: 14))
                .foregroundColor(.secondary)
                .multilineTextAlignment(.center)
                .padding(.horizontal, 28)
            Spacer()
            VStack(spacing: 10) {
                if canRetry {
                    Button {
                        Task { await authenticateAndIssue() }
                    } label: {
                        Text("重试")
                            .font(.system(size: 16, weight: .semibold))
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 13)
                            .foregroundColor(.white)
                            .background(Color.indigo, in: RoundedRectangle(cornerRadius: 13, style: .continuous))
                    }
                    .buttonStyle(.plain)
                }
                Button {
                    dismiss()
                } label: {
                    Text("关闭")
                        .font(.system(size: 15, weight: .medium))
                        .foregroundColor(.secondary)
                        .padding(.vertical, 8)
                }
                .buttonStyle(.plain)
            }
            .padding(.horizontal, 16)
            .padding(.bottom, 20)
        }
    }

    @ViewBuilder
    private func centeredLoadingBody(icon: String?, title: String, subtitle: String) -> some View {
        VStack(spacing: 14) {
            Spacer()
            if let icon {
                Image(systemName: icon)
                    .font(.system(size: 38, weight: .light))
                    .foregroundColor(.indigo)
            } else {
                ProgressView()
                    .controlSize(.large)
                    .tint(.indigo)
            }
            Text(title)
                .font(.system(size: 16, weight: .semibold))
                .foregroundColor(.primary)
            Text(subtitle)
                .font(.system(size: 13.5))
                .foregroundColor(.secondary)
                .multilineTextAlignment(.center)
                .padding(.horizontal, 28)
            Spacer()
        }
        .frame(maxWidth: .infinity)
    }

    private func infoRow(title: String, value: String, valueColor: Color, monospaced: Bool) -> some View {
        HStack {
            Text(title)
                .font(.system(size: 14.5))
                .foregroundColor(.primary)
            Spacer(minLength: 12)
            Text(value)
                .font(monospaced ? .system(size: 13, design: .monospaced) : .system(size: 14.5))
                .foregroundColor(valueColor)
                .lineLimit(1)
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 13)
    }

    // MARK: - Logic

    @MainActor
    private func authenticateAndIssue() async {
        state = .authenticating
        let passed = await verifyLocalDeviceOwner()
        guard !Task.isCancelled else { return }
        if !passed {
            state = .failed(String(localized: "未通过身份验证，已取消生成配对二维码。"), canRetry: true)
            return
        }
        await issueNewSession()
    }

    private func verifyLocalDeviceOwner() async -> Bool {
        let context = LAContext()
        context.localizedCancelTitle = String(localized: "取消")
        var authError: NSError?
        guard context.canEvaluatePolicy(.deviceOwnerAuthentication, error: &authError) else {
            // Only degrade gracefully when the device has no passcode configured (e.g. simulator or lab device).
            // Any other policy error (e.g. .notInteractive, .invalidContext, system failure) must fail closed.
            if let err = authError,
               err.domain == LAError.errorDomain,
               LAError.Code(rawValue: err.code) == .passcodeNotSet {
                return true
            }
            return false
        }
        let reason = String(localized: "验证身份以生成一次性配对二维码")
        return await withCheckedContinuation { continuation in
            context.evaluatePolicy(.deviceOwnerAuthentication, localizedReason: reason) { success, _ in
                continuation.resume(returning: success)
            }
        }
    }

    @MainActor
    private func resolveTargetHost() -> (candidates: [URL], context: GatewayRequestContext?, profileId: String?) {
        let store = GatewayProfileStore.shared
        let effectiveId = targetProfileId ?? store.activeProfileId
        let isActive = (effectiveId == nil || effectiveId == store.activeProfileId)
        let context = effectiveId.flatMap { store.requestContext(for: $0) }
        var candidates: [URL] = []
        if isActive, let activeURL = AppSettings.shared.serverURL {
            candidates.append(activeURL)
        }
        if let context {
            let isCell = !NetworkStatus.shared.isDirectWifi
            let allowVpn = NetworkStatus.shared.isVpnActive
            for cand in context.candidateURLs(isCellular: isCell, allowVpnLan: allowVpn) {
                if !candidates.contains(where: { $0.absoluteString.caseInsensitiveCompare(cand.absoluteString) == .orderedSame }) {
                    candidates.append(cand)
                }
            }
        }
        return (candidates, isActive ? nil : context, effectiveId)
    }

    @MainActor
    private func issueNewSession() async {
        guard !AppSettings.shared.isDemoMode else {
            state = .failed(DelegatedPairError.gatewayUnavailable.localizedDescription, canRetry: false)
            return
        }
        let target = resolveTargetHost()
        guard !target.candidates.isEmpty else {
            state = .failed(DelegatedPairError.gatewayUnavailable.localizedDescription, canRetry: false)
            return
        }
        pollingTask?.cancel()
        timerTask?.cancel()
        isRefreshing = true
        if case .active = state {
            // Keep current card visible while refreshing
        } else {
            state = .loading
        }
        defer { isRefreshing = false }

        let supersededSessionId = activeSessionIdForCleanup
        let supersededBaseURL = activeBaseURLForCleanup
        let supersededContext = activeContextForCleanup

        do {
            let result = try await APIClient.shared.createDelegatedPairSession(
                candidates: target.candidates,
                context: target.context
            )
            guard !Task.isCancelled else { return }
            let session = result.session
            let resolvedURL = result.baseURL
            if let oldId = supersededSessionId,
               !oldId.isEmpty,
               oldId != session.sessionId,
               let oldURL = supersededBaseURL {
                Task {
                    await APIClient.shared.cancelDelegatedPairSession(
                        baseURL: oldURL,
                        sessionId: oldId,
                        context: supersededContext
                    )
                }
            }
            qrImage = Self.renderQRImage(from: session.uri)
            activeSessionIdForCleanup = session.sessionId
            activeBaseURLForCleanup = resolvedURL
            activeContextForCleanup = target.context
            let profile = target.profileId.flatMap { GatewayProfileStore.shared.profile(for: $0) }
            let route = AppSettings.classifyRoute(
                url: resolvedURL,
                lanURL: profile?.lanServerURL ?? AppSettings.shared.lanServerURL,
                customURL: profile?.customServerURL ?? AppSettings.shared.customServerURL
            )
            resolvedRouteDescription = "\(String(localized: "已连接")) · \(route.shortLabel)"
            remainingSeconds = max(0, Int(ceil(session.expiresAt.timeIntervalSinceNow)))
            state = .active(session)
            startCountdownAndPolling(baseURL: resolvedURL, context: target.context, session: session)
        } catch let err as DelegatedPairError {
            let retryable: Bool
            switch err {
            case .unsupportedGateway, .delegationDisabled, .platformForbidden, .depthExceeded:
                retryable = false
                if let pid = target.profileId {
                    GatewayProfileStore.shared.backfillGatewayMetadata(
                        profileId: pid,
                        gatewayId: nil,
                        gatewayName: nil,
                        platform: nil,
                        canDelegatePair: false
                    )
                }
            default:
                retryable = true
            }
            state = .failed(err.localizedDescription, canRetry: retryable)
        } catch {
            state = .failed(error.localizedDescription, canRetry: true)
        }
    }

    @MainActor
    private func startCountdownAndPolling(
        baseURL: URL,
        context: GatewayRequestContext?,
        session: DelegatedPairSessionResponse
    ) {
        timerTask?.cancel()
        timerTask = Task { @MainActor in
            while !Task.isCancelled {
                let left = max(0, Int(ceil(session.expiresAt.timeIntervalSinceNow)))
                remainingSeconds = left
                if left <= 0 {
                    activeSessionIdForCleanup = nil
                    pollingTask?.cancel()
                    state = .expired(session)
                    return
                }
                try? await Task.sleep(nanoseconds: 1_000_000_000)
            }
        }

        pollingTask?.cancel()
        pollingTask = Task { @MainActor in
            while !Task.isCancelled {
                try? await Task.sleep(nanoseconds: 2_000_000_000)
                guard !Task.isCancelled else { return }
                do {
                    let outcome = try await APIClient.shared.pollDelegatedPairSession(
                        baseURL: baseURL,
                        sessionId: session.sessionId,
                        context: context
                    )
                    guard !Task.isCancelled else { return }
                    switch outcome.status {
                    case "paired":
                        activeSessionIdForCleanup = nil
                        timerTask?.cancel()
                        UINotificationFeedbackGenerator().notificationOccurred(.success)
                        let summary = outcome.device ?? DelegatedPairDeviceSummary(
                            deviceId: "",
                            deviceName: String(localized: "新设备"),
                            platform: "other",
                            pairedAtRaw: nil,
                            e2eeReady: true
                        )
                        state = .paired(session, summary)
                        return
                    case "expired", "canceled":
                        activeSessionIdForCleanup = nil
                        timerTask?.cancel()
                        state = .expired(session)
                        return
                    default:
                        break
                    }
                } catch DelegatedPairError.sessionNotFound {
                    activeSessionIdForCleanup = nil
                    timerTask?.cancel()
                    state = .expired(session)
                    return
                } catch {
                    // Transient network blip; keep polling until expiry
                }
            }
        }
    }

    @MainActor
    private func performRevoke() async {
        guard case .paired(let session, let device) = state else {
            return
        }
        let targetURL = activeBaseURLForCleanup ?? resolveTargetHost().candidates.first
        guard let baseURL = targetURL else { return }
        let ctx = activeContextForCleanup
        isRevoking = true
        revokeErrorMessage = nil
        defer { isRevoking = false }
        do {
            try await APIClient.shared.revokeDelegatedPairedDevice(
                baseURL: baseURL,
                sessionId: session.sessionId,
                context: ctx
            )
            UINotificationFeedbackGenerator().notificationOccurred(.warning)
            state = .revoked(device.deviceName.isEmpty ? String(localized: "新设备") : device.deviceName)
        } catch {
            revokeErrorMessage = error.localizedDescription
        }
    }

    private func resolvedHostTitle(_ session: DelegatedPairSessionResponse) -> String {
        if let name = session.hostName?.trimmingCharacters(in: .whitespacesAndNewlines), !name.isEmpty {
            return name
        }
        return hostDisplayName
    }

    private func formattedCountdown(_ secs: Int) -> String {
        let clamped = max(0, secs)
        return String(format: "%02d:%02d", clamped / 60, clamped % 60)
    }

    private func formattedPlatform(_ raw: String) -> String {
        switch raw.lowercased() {
        case "pwa", "web": return "Web PWA"
        case "ios": return "iOS"
        case "ipados", "ipad": return "iPadOS"
        case "android": return "Android"
        case "macos", "darwin": return "macOS"
        case "watchos": return "watchOS"
        default: return raw.isEmpty ? "Unknown" : raw
        }
    }

    private func abbreviatedId(_ raw: String) -> String {
        guard raw.count > 18 else { return raw }
        return "\(raw.prefix(10))...\(raw.suffix(4))"
    }

    private func copyText(_ text: String, toast: String) {
        let now = Date()
        let expiry: Date
        if case .active(let session) = state {
            let clampedSeconds = max(15.0, min(180.0, session.expiresAt.timeIntervalSince(now)))
            expiry = now.addingTimeInterval(clampedSeconds)
        } else {
            expiry = now.addingTimeInterval(180.0)
        }
        UIPasteboard.general.setItems(
            [[UIPasteboard.typeAutomatic: text]],
            options: [.expirationDate: expiry]
        )
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        toastTask?.cancel()
        toastText = toast
        toastTask = Task { @MainActor in
            try? await Task.sleep(nanoseconds: 1_800_000_000)
            guard !Task.isCancelled else { return }
            toastText = nil
        }
    }

    private static let qrCIContext = CIContext()

    private static func renderQRImage(from content: String) -> UIImage? {
        let filter = CIFilter.qrCodeGenerator()
        filter.message = Data(content.utf8)
        filter.correctionLevel = "M"
        guard let output = filter.outputImage else { return nil }
        let scaled = output.transformed(by: CGAffineTransform(scaleX: 12, y: 12))
        guard let cg = Self.qrCIContext.createCGImage(scaled, from: scaled.extent) else { return nil }
        return UIImage(cgImage: cg)
    }
}
