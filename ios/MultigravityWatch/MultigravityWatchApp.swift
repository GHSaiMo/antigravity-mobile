import SwiftUI

@main
struct MultigravityWatchApp: App {
    @WKApplicationDelegateAdaptor(WatchAppDelegate.self) private var appDelegate
    @State private var model = WatchAppModel.shared

    var body: some Scene {
        WindowGroup {
            Group {
                if let forced = model.forcedScreenArg {
                    forcedPreviewRoot(for: forced)
                } else if !model.isPairedOrDemo {
                    WatchPairingView()
                } else {
                    NavigationStack(path: $model.navigationPath) {
                        WatchHomeView()
                            .navigationDestination(for: WatchRoute.self) { route in
                                switch route {
                                case .standardApproval(let cid):
                                    WatchStandardApprovalView(cascadeId: cid)
                                case .highRiskApproval(let cid):
                                    WatchHighRiskApprovalView(cascadeId: cid)
                                case .quickReply(let cid):
                                    WatchQuickReplyView(cascadeId: cid)
                                case .voicePrompt:
                                    WatchVoicePromptView()
                                case .quotaGateway:
                                    WatchQuotaGatewayView()
                                case .sessionDetail(let cid):
                                    WatchSessionDetailView(cascadeId: cid)
                                case .complicationsPreview:
                                    WatchComplicationsPreviewView()
                                case .languageSettings:
                                    WatchLanguageSettingsView()
                                }
                            }
                    }
                }
            }
            .id(model.effectiveLanguageCode)
            .environment(\.locale, model.effectiveLocale)
            .environment(\.layoutDirection, model.isRTL ? .rightToLeft : .leftToRight)
            .overlay(alignment: .bottom) {
                if let feedback = model.actionFeedback {
                    Text(feedback)
                        .font(.system(size: 11.5, weight: .bold))
                        .foregroundStyle(.white)
                        .multilineTextAlignment(.center)
                        .lineLimit(2)
                        .minimumScaleFactor(0.8)
                        .padding(.horizontal, 10)
                        .padding(.vertical, 5)
                        .background(
                            Capsule()
                                .fill(MgyWatchColors.surfaceElevated)
                                .overlay(Capsule().strokeBorder(MgyWatchColors.indigo.opacity(0.6), lineWidth: 0.9))
                        )
                        .padding(.horizontal, 8)
                        .padding(.bottom, 6)
                        .transition(.move(edge: .bottom).combined(with: .opacity))
                }
            }
            .animation(.easeInOut(duration: 0.2), value: model.actionFeedback)
            .tint(MgyWatchColors.indigo)
            .preferredColorScheme(.dark)
            .onOpenURL { url in
                handleDeepLink(url)
            }
        }
    }

    @ViewBuilder
    private func forcedPreviewRoot(for screen: String) -> some View {
        switch screen {
        case "01_pairing":
            WatchPairingView()
        case "02_home_sessions":
            WatchHomeView()
        case "03_approval_standard":
            WatchStandardApprovalView(cascadeId: "demo-std-1")
        case "04_approval_highrisk":
            WatchHighRiskApprovalView(cascadeId: "demo-highrisk-1", initialArmed: true)
        case "05_quick_reply":
            WatchQuickReplyView(cascadeId: "demo-done-1")
        case "06_voice_prompt":
            WatchVoicePromptView(initialDraft: WatchL10n.tr("帮我检查最近 5 个提交有没有改动 E2EE 握手逻辑"))
        case "07_quota_gateway":
            WatchQuotaGatewayView()
        case "08_session_detail":
            WatchSessionDetailView(cascadeId: "demo-running-1")
        case "09_watchface_complications":
            WatchComplicationsPreviewView()
        default:
            WatchHomeView()
        }
    }

    private func handleDeepLink(_ url: URL) {
        guard let host = url.host?.lowercased() else { return }
        if !model.isPairedOrDemo { return }
        switch host {
        case "quota":
            model.navigationPath = [.quotaGateway]
        case "voice":
            model.navigationPath = [.voicePrompt]
        case "pending":
            if let pending = model.snapshot.conversations.first(where: \.hasPendingAction) {
                model.navigationPath = [pending.isHighRisk ? .highRiskApproval(cascadeId: pending.id) : .standardApproval(cascadeId: pending.id)]
            } else {
                model.navigationPath = []
            }
        case "cascade":
            let cid = url.path.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
            if !cid.isEmpty {
                model.navigationPath = [.sessionDetail(cascadeId: cid)]
            }
        default:
            break
        }
    }
}
