import SwiftUI

/// Screen 01: Independent E2EE Pairing (iPhone QR scan -> encrypted handoff -> Watch P-256 handshake)
struct WatchPairingView: View {
    @State private var model = WatchAppModel.shared

    private var step1Done: Bool {
        switch model.pairingProgress {
        case .waitingForQR: return model.forcedScreenArg == "01_pairing"
        case .ticketReceived, .handshaking, .completed: return true
        case .failed: return true
        }
    }

    private var step2Done: Bool {
        switch model.pairingProgress {
        case .waitingForQR: return model.forcedScreenArg == "01_pairing"
        case .ticketReceived: return false
        case .handshaking, .completed: return true
        case .failed: return true
        }
    }

    private var step3Active: Bool {
        switch model.pairingProgress {
        case .handshaking: return true
        case .waitingForQR: return model.forcedScreenArg == "01_pairing"
        default: return false
        }
    }

    private var step3Done: Bool {
        if case .completed = model.pairingProgress { return true }
        return false
    }

    var body: some View {
        ZStack {
            WatchBackdrop(accent: MgyWatchColors.indigo, strength: 0.26)

            ScrollView {
                VStack(alignment: .leading, spacing: 7) {
                    WatchTopHeader(title: String(localized: "独立配对"), showLogo: true)

                    VStack(alignment: .leading, spacing: 6) {
                        pairStepRow(done: step1Done, active: !step1Done, text: String(localized: "iPhone 扫描桌面二维码"))
                        pairStepRow(done: step2Done, active: step1Done && !step2Done, text: String(localized: "加密转交配对票据"))
                        pairStepRow(done: step3Done, active: step3Active, text: String(localized: "手表独立 P-256 握手"))
                    }
                    .padding(.horizontal, 9)
                    .padding(.vertical, 8)
                    .background(
                        RoundedRectangle(cornerRadius: 14, style: .continuous)
                            .fill(MgyWatchColors.surface)
                            .overlay(
                                RoundedRectangle(cornerRadius: 14, style: .continuous)
                                    .strokeBorder(MgyWatchColors.indigo.opacity(0.40), lineWidth: 0.8)
                            )
                    )

                    if case .failed(let msg) = model.pairingProgress {
                        Text(msg)
                            .font(.system(size: 11, weight: .medium))
                            .foregroundStyle(MgyWatchColors.redLight)
                            .lineLimit(2)
                            .padding(.horizontal, 2)
                    } else {
                        HStack(spacing: 5) {
                            Image(systemName: "lock.shield.fill")
                                .font(.system(size: 11, weight: .semibold))
                                .foregroundStyle(MgyWatchColors.indigoBright)
                            Text("iPhone 配对后自动直连 · 亦可扫码独立配对")
                                .font(.system(size: 11, weight: .medium))
                                .foregroundStyle(MgyWatchColors.muted)
                                .lineLimit(2)
                                .minimumScaleFactor(0.85)
                        }
                        .padding(.horizontal, 2)
                    }

                    Button {
                        if model.forcedScreenArg == nil {
                            model.enterDemoMode()
                        }
                    } label: {
                        HStack(spacing: 6) {
                            Image(systemName: "checkmark.shield.fill")
                                .font(.system(size: 12, weight: .bold))
                            Text(model.forcedScreenArg == "01_pairing" ? String(localized: "直连主机") : String(localized: "直连主机 · 演示体验"))
                                .font(.system(size: 13, weight: .bold))
                                .lineLimit(1)
                                .minimumScaleFactor(0.85)
                        }
                        .foregroundStyle(.white)
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 9)
                        .background(Capsule().fill(MgyWatchColors.indigo))
                    }
                    .buttonStyle(.plain)
                    .padding(.top, 2)
                }
                .padding(.horizontal, 8)
                .padding(.bottom, 6)
            }
        }
        .onAppear {
            if model.forcedScreenArg == nil {
                WatchConnectivityClient.shared.requestCompanionSyncFromPhone()
            }
        }
    }

    private func pairStepRow(done: Bool, active: Bool, text: String) -> some View {
        HStack(spacing: 7) {
            if done {
                Image(systemName: "checkmark.circle.fill")
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundStyle(MgyWatchColors.green)
            } else if active {
                Image(systemName: "key.radiowaves.forward.fill")
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(MgyWatchColors.indigoBright)
            } else {
                Circle()
                    .strokeBorder(MgyWatchColors.muted, lineWidth: 1.2)
                    .frame(width: 12, height: 12)
            }
            Text(text)
                .font(.system(size: 12, weight: active ? .bold : .medium))
                .foregroundStyle(active ? .white : Color.white.opacity(0.82))
                .lineLimit(1)
                .minimumScaleFactor(0.85)
            Spacer(minLength: 0)
        }
    }
}
