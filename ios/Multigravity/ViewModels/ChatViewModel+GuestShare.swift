import Foundation
import UIKit
import UniformTypeIdentifiers

extension ChatViewModel {
    /// True while this conversation currently has an active (non-expired, non-revoked) guest share.
    @MainActor
    public var hasActiveGuestShare: Bool {
        guard let share = activeGuestShare else { return false }
        return share.isActive && !share.isEffectivelyExpired(at: Date())
    }

    /// True when the user-message context menu may offer "从此处分享对话".
    @MainActor
    public var canShareFromMessage: Bool {
        !cascadeId.isEmpty && !isDraftConversation && !isSubagentSession && !hasActiveGuestShare
    }

    @MainActor
    public func presentGuestShareCreatePrompt(for message: ChatMessage) {
        guard canShareFromMessage else { return }
        let stepIndex = max(0, message.effectiveStepIndex ?? 0)
        let outlineTurn = turnOutline.first(where: {
            $0.firstMessageId == message.id || $0.startStepIndex == stepIndex
        })?.turnIndex ?? 0
        let userMessages = messages.filter { $0.isUser }
        let fallbackTurn = (userMessages.firstIndex(where: { $0.id == message.id }).map { $0 + 1 }) ?? 0
        let turnNum = outlineTurn > 0 ? outlineTurn : fallbackTurn
        guestShareCreatePrompt = GuestShareCreatePrompt(
            cascadeId: cascadeId,
            fromStepIndex: stepIndex,
            fromTurnNumber: turnNum
        )
    }

    @MainActor
    public func refreshGuestShare() async {
        guard !cascadeId.isEmpty, !isDraftConversation, let url = settings.gatewayURL else { return }
        if let sh = try? await apiClient.fetchGuestShare(cascadeId: cascadeId, baseURL: url) {
            activeGuestShare = sh
        }
    }

    @MainActor
    public func createGuestShare(ttlSeconds: Int) async {
        guard let prompt = guestShareCreatePrompt else { return }
        guard let url = settings.gatewayURL ?? (settings.isDemoMode ? URL(string: "http://127.0.0.1") : nil) else { return }
        isGuestShareBusy = true
        defer { isGuestShareBusy = false }
        do {
            let sh = try await apiClient.createGuestShare(
                cascadeId: prompt.cascadeId,
                fromStepIndex: prompt.fromStepIndex,
                fromTurnNumber: prompt.fromTurnNumber,
                ttlSeconds: ttlSeconds,
                baseURL: url
            )
            activeGuestShare = sh
            guestShareCreatePrompt = nil
            if let shareUrl = sh.shareUrl, !shareUrl.isEmpty {
                Self.copyGuestShareLinkSecurely(shareUrl)
            }
            if sh.relayWebDisabled == true {
                guestShareBannerNotice = String(localized: "已创建分享链接并复制（注意：网关已开启 MGY_RELAY_DISABLE_WEB=1，公网中继将拦截网页访问）")
            } else {
                guestShareBannerNotice = String(localized: "已开启审批协作分享，链接已复制")
            }
            await refreshPermissionSettings()
        } catch {
            errorMessage = String(localized: "创建对话分享失败: \(error.localizedDescription)")
        }
    }

    @MainActor
    public func switchGuestShareMode(_ targetMode: String) async {
        guard let sh = activeGuestShare else { return }
        guard let url = settings.gatewayURL ?? (settings.isDemoMode ? URL(string: "http://127.0.0.1") : nil) else { return }
        // Client-side B3 pre-check: switching readonly -> collaborate while elevated triggers confirmation modal immediately.
        if sh.isReadOnly && targetMode == "collaborate" {
            let curPerm = effectiveConversationPermissionMode
            let effective = (curPerm == "auto" || curPerm == "turbo") ? curPerm : sh.normalizedPermissionMode
            if effective == "auto" || effective == "turbo" {
                guestShareRiskPrompt = GuestShareElevatedRiskPrompt(
                    targetMode: effective,
                    rawRequestMode: effective,
                    isReenablingCollaborate: true,
                    shareId: sh.shareId
                )
                return
            }
        }
        await performPatchGuestShareMode(shareId: sh.shareId, mode: targetMode, confirmElevated: false, fallbackToStrict: false, baseURL: url)
    }

    @MainActor
    private func performPatchGuestShareMode(
        shareId: String,
        mode: String,
        confirmElevated: Bool,
        fallbackToStrict: Bool,
        baseURL: URL
    ) async {
        isGuestShareBusy = true
        defer { isGuestShareBusy = false }
        do {
            let result = try await apiClient.updateGuestShareMode(
                shareId: shareId,
                mode: mode,
                confirmElevatedPermission: confirmElevated,
                fallbackToStrict: fallbackToStrict,
                baseURL: baseURL
            )
            switch result {
            case .updated(let updated):
                activeGuestShare = updated
                if fallbackToStrict {
                    await refreshPermissionSettings()
                }
            case .elevatedConfirmationRequired(let permMode):
                guestShareRiskPrompt = GuestShareElevatedRiskPrompt(
                    targetMode: permMode,
                    rawRequestMode: permMode,
                    isReenablingCollaborate: true,
                    shareId: shareId
                )
            }
        } catch {
            errorMessage = String(localized: "切换分享模式失败: \(error.localizedDescription)")
        }
    }

    @MainActor
    public func confirmGuestShareElevatedRisk() async {
        guard let prompt = guestShareRiskPrompt else { return }
        guestShareRiskPrompt = nil
        if prompt.isReenablingCollaborate, let sid = prompt.shareId {
            guard let url = settings.gatewayURL ?? (settings.isDemoMode ? URL(string: "http://127.0.0.1") : nil) else { return }
            await performPatchGuestShareMode(
                shareId: sid,
                mode: "collaborate",
                confirmElevated: true,
                fallbackToStrict: false,
                baseURL: url
            )
        } else {
            await updateConversationPermissionMode(prompt.rawRequestMode, triggerHaptic: false, bypassShareRiskConfirm: true)
        }
    }

    @MainActor
    public func cancelOrFallbackGuestShareElevatedRisk() async {
        guard let prompt = guestShareRiskPrompt else { return }
        guestShareRiskPrompt = nil
        if prompt.isReenablingCollaborate, let sid = prompt.shareId {
            // B3: user chose "切回请求审批" when returning from readonly to collaborate.
            guard let url = settings.gatewayURL ?? (settings.isDemoMode ? URL(string: "http://127.0.0.1") : nil) else { return }
            await performPatchGuestShareMode(
                shareId: sid,
                mode: "collaborate",
                confirmElevated: false,
                fallbackToStrict: true,
                baseURL: url
            )
        }
    }

    @MainActor
    public func renewGuestShare() async {
        guard let sh = activeGuestShare else { return }
        guard let url = settings.gatewayURL ?? (settings.isDemoMode ? URL(string: "http://127.0.0.1") : nil) else { return }
        isGuestShareBusy = true
        defer { isGuestShareBusy = false }
        do {
            let resp = try await apiClient.renewGuestShare(shareId: sh.shareId, ttlSeconds: 7200, baseURL: url)
            activeGuestShare = resp.share
            await refreshPermissionSettings()
            if resp.resetToStrict {
                guestShareBannerNotice = String(localized: "已延续 2 小时，并安全切回「请求审批」模式")
            } else {
                guestShareBannerNotice = String(localized: "已一键延续 2 小时（原链接自动恢复）")
            }
        } catch {
            errorMessage = String(localized: "延续分享失败: \(error.localizedDescription)")
        }
    }

    @MainActor
    public func revokeGuestShare() async {
        guard let sh = activeGuestShare else { return }
        guard let url = settings.gatewayURL ?? (settings.isDemoMode ? URL(string: "http://127.0.0.1") : nil) else { return }
        isGuestShareBusy = true
        defer { isGuestShareBusy = false }
        do {
            try await apiClient.revokeGuestShare(shareId: sh.shareId, baseURL: url)
            activeGuestShare = nil
            await refreshPermissionSettings()
        } catch {
            errorMessage = String(localized: "撤销分享失败: \(error.localizedDescription)")
        }
    }

    private static func copyGuestShareLinkSecurely(_ shareUrl: String) {
        UIPasteboard.general.setItems(
            [[UTType.utf8PlainText.identifier: shareUrl]],
            options: [
                .localOnly: true,
                .expirationDate: Date().addingTimeInterval(120)
            ]
        )
    }

    @MainActor
    public func copyActiveGuestShareURL() {
        guard let urlStr = activeGuestShare?.shareUrl, !urlStr.isEmpty else { return }
        Self.copyGuestShareLinkSecurely(urlStr)
    }
}
