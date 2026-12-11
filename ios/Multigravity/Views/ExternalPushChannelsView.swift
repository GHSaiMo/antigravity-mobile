import Foundation
import SwiftUI
import UIKit

// MARK: - Provider & Badge Semantic Colors (Zero Magenta / Fuchsia)

extension ExternalPushChannelType {
    var avatarColor: Color {
        switch self {
        case .bark: return .red
        case .feishu: return .blue
        case .dingtalk: return Color(red: 2.0 / 255.0, green: 132.0 / 255.0, blue: 199.0 / 255.0)
        case .telegram: return Color(red: 0.0 / 255.0, green: 136.0 / 255.0, blue: 204.0 / 255.0)
        case .discord: return Color(red: 88.0 / 255.0, green: 101.0 / 255.0, blue: 242.0 / 255.0)
        case .slack: return Color(red: 46.0 / 255.0, green: 182.0 / 255.0, blue: 125.0 / 255.0)
        case .webhook: return Color(red: 71.0 / 255.0, green: 85.0 / 255.0, blue: 105.0 / 255.0)
        }
    }
}

extension ExternalPushBadgeTone {
    var foregroundColor: Color {
        switch self {
        case .env: return .orange
        case .e2ee: return .green
        case .recall: return .blue
        case .signed, .web: return .secondary
        }
    }

    var backgroundColor: Color {
        switch self {
        case .env: return Color.orange.opacity(0.15)
        case .e2ee: return Color.green.opacity(0.15)
        case .recall: return Color.blue.opacity(0.14)
        case .signed, .web: return Color(uiColor: .tertiarySystemFill)
        }
    }
}

// MARK: - L3 External Push Channels Settings View

/// L3「外部推送渠道」独立设置页（Bark、飞书、钉钉、Telegram 与通用 Webhook）。
public struct ExternalPushChannelsView: View {
    private enum EditorTarget: Identifiable {
        case create
        case edit(ExternalPushChannel)

        var id: String {
            switch self {
            case .create: return "create"
            case .edit(let ch): return "edit:\(ch.id)"
            }
        }
    }

    private enum InlineTestState: Equatable {
        case idle
        case testing
        case delivered
        case failed
    }

    private struct StatusBanner: Equatable {
        let message: String
        let isError: Bool
    }

    @ObservedObject private var store = ExternalPushChannelsStore.shared
    @ObservedObject private var pushManager = PushNotificationManager.shared
    @ObservedObject private var settings = AppSettings.shared

    @State private var editorTarget: EditorTarget? = nil
    @State private var inlineTestStates: [String: InlineTestState] = [:]
    @State private var inlineTestTimers: [String: Task<Void, Never>] = [:]
    @State private var togglingChannelIDs: Set<String> = []
    @State private var statusBanner: StatusBanner? = nil
    @State private var bannerTimer: Task<Void, Never>? = nil

    public init() {}

    public var body: some View {
        Form {
            if !store.isSupported {
                legacyGatewaySection
            } else if store.channels.isEmpty {
                emptyStateSection
            } else {
                configuredChannelsSection
            }

            if settings.isDemoMode || pushManager.alertPreferences.supportsMuteAppPushWhenExternalActive {
                appAutoMuteSection
            }

            if store.isSupported && !store.channels.isEmpty {
                addChannelActionSection
            }
        }
        .navigationTitle("外部推送渠道")
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    editorTarget = .create
                } label: {
                    Image(systemName: "plus")
                }
                .disabled(!store.isSupported)
                .accessibilityLabel("添加外部推送渠道")
            }
        }
        .safeAreaInset(edge: .bottom) {
            bottomBannerOverlay
        }
        .refreshable {
            await refreshAll()
        }
        .task {
            await refreshAll()
        }
        .onDisappear {
            cancelAllTimers()
        }
        .sheet(item: $editorTarget) { target in
            switch target {
            case .create:
                ExternalPushChannelEditorSheet(existingChannel: nil) { message in
                    showBanner(message, isError: false)
                }
            case .edit(let channel):
                ExternalPushChannelEditorSheet(existingChannel: channel) { message in
                    showBanner(message, isError: false)
                }
            }
        }
    }

    // MARK: - Sections

    private var legacyGatewaySection: some View {
        Section {
            VStack(alignment: .leading, spacing: 12) {
                HStack(spacing: 10) {
                    Image(systemName: "exclamationmark.triangle.fill")
                        .font(.title3)
                        .foregroundStyle(.orange)
                    Text("需升级网关")
                        .font(.headline)
                }
                Text("当前连接的网关版本暂不支持外部推送渠道管理，请升级电脑端 mgy 至最新版本后重试。")
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    Task { await refreshAll() }
                } label: {
                    HStack(spacing: 6) {
                        if store.isLoading {
                            ProgressView().controlSize(.small)
                        } else {
                            Image(systemName: "arrow.clockwise")
                        }
                        Text("重试")
                    }
                    .font(.subheadline.weight(.medium))
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 8)
                }
                .buttonStyle(.bordered)
                .tint(.orange)
                .disabled(store.isLoading)
            }
            .padding(.vertical, 6)
        }
    }

    private var emptyStateSection: some View {
        Section {
            if store.isLoading && !store.hasLoadedOnce {
                HStack(spacing: 10) {
                    ProgressView()
                    Text("正在加载推送渠道…")
                        .font(.subheadline)
                        .foregroundStyle(.secondary)
                }
                .frame(maxWidth: .infinity, alignment: .center)
                .padding(.vertical, 20)
            } else {
                VStack(spacing: 12) {
                    ZStack {
                        Circle()
                            .fill(Color.indigo.opacity(0.12))
                            .frame(width: 48, height: 48)
                        Image(systemName: "bell.badge.fill")
                            .font(.title3)
                            .foregroundStyle(.indigo)
                    }
                    Text("暂未配置外部推送渠道")
                        .font(.headline)
                    Text(
                        ExternalPushChannelType.isSimplifiedChineseLocale
                            ? String(localized: "支持 Bark、飞书、钉钉与通用 Webhook，配置以 0600 权限保存于本机网关")
                            : String(localized: "支持 Telegram、Discord、Slack 与通用 Webhook，配置以 0600 权限保存于本机网关")
                    )
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .multilineTextAlignment(.center)
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        editorTarget = .create
                    } label: {
                        Label("添加第一个渠道", systemImage: "plus")
                            .font(.subheadline.weight(.semibold))
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 10)
                            .foregroundStyle(.white)
                            .background(Color.indigo, in: RoundedRectangle(cornerRadius: 10, style: .continuous))
                    }
                    .buttonStyle(.plain)
                    .padding(.top, 2)
                }
                .frame(maxWidth: .infinity)
                .padding(.vertical, 14)
            }
        } footer: {
            if !(store.isLoading && !store.hasLoadedOnce) {
                credentialsPrivacyFooter
            }
        }
    }

    private var configuredChannelsSection: some View {
        Section {
            ForEach(store.channels) { channel in
                channelRow(channel)
            }
        } header: {
            HStack(spacing: 8) {
                Text("已配置渠道")
                Spacer()
                if !store.headerBadgeText.isEmpty {
                    Text(store.headerBadgeText)
                        .font(.caption2.weight(.semibold))
                        .foregroundStyle(.indigo)
                        .padding(.horizontal, 8)
                        .padding(.vertical, 2)
                        .background(Color.indigo.opacity(0.12), in: Capsule())
                        .textCase(nil)
                }
            }
        } footer: {
            Text("点击任一渠道查看或编辑配置；环境变量渠道支持开关与连通性测试。")
        }
    }

    private var appAutoMuteSection: some View {
        Section {
            Toggle(isOn: Binding(
                get: { pushManager.alertPreferences.muteAppPushWhenExternalActive },
                set: { newValue in
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    Task {
                        await pushManager.updateAlertPreference(
                            key: "mute_app_push_when_external_active",
                            value: newValue
                        )
                    }
                }
            )) {
                VStack(alignment: .leading, spacing: 3) {
                    Text("外部渠道启用时关闭 App 通知")
                    Text("有匹配当前事件的已启用外部渠道时暂停 APNs / FCM 推送，避免重复提醒；外部渠道关闭或未订阅该事件时自动恢复")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
        } footer: {
            if let syncErr = pushManager.alertPreferencesSyncError, !syncErr.isEmpty {
                Text(syncErr)
                    .foregroundStyle(.red)
            }
        }
    }

    private var addChannelActionSection: some View {
        Section {
            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                editorTarget = .create
            } label: {
                HStack(spacing: 6) {
                    Image(systemName: "plus")
                    Text("添加外部推送渠道")
                }
                .font(.subheadline.weight(.medium))
                .foregroundStyle(.indigo)
                .frame(maxWidth: .infinity, alignment: .center)
                .padding(.vertical, 2)
            }
        } footer: {
            credentialsPrivacyFooter
        }
    }

    private var credentialsPrivacyFooter: some View {
        Text("凭据以 0600 权限保存在本机网关，界面仅展示脱敏摘要；编辑时留空密钥字段将自动保留原凭据。多机 Hub 模式下统一由当前主网关聚合分发。")
    }

    // MARK: - Channel Row

    private func channelRow(_ channel: ExternalPushChannel) -> some View {
        let testState = inlineTestStates[channel.id] ?? .idle
        let isToggling = togglingChannelIDs.contains(channel.id)

        return HStack(spacing: 12) {
            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                editorTarget = .edit(channel)
            } label: {
                HStack(spacing: 11) {
                    Text(channel.channelType.avatarText)
                        .font(.system(size: 13, weight: .bold))
                        .foregroundStyle(.white)
                        .frame(width: 34, height: 34)
                        .background(
                            channel.channelType.avatarColor,
                            in: RoundedRectangle(cornerRadius: 9, style: .continuous)
                        )

                    VStack(alignment: .leading, spacing: 4) {
                        FlowLayout(horizontalSpacing: 5, verticalSpacing: 4) {
                            Text(channel.displayName)
                                .font(.subheadline.weight(.semibold))
                                .foregroundStyle(.primary)
                                .lineLimit(1)

                            ForEach(channel.badges) { badge in
                                Text(badge.text)
                                    .font(.caption2.weight(.medium))
                                    .foregroundStyle(badge.tone.foregroundColor)
                                    .padding(.horizontal, 6)
                                    .padding(.vertical, 2)
                                    .background(badge.tone.backgroundColor, in: Capsule())
                            }
                        }

                        if !channel.summaryLine.isEmpty {
                            Text(channel.summaryLine)
                                .font(.caption)
                                .foregroundStyle(.secondary)
                                .lineLimit(1)
                                .truncationMode(.tail)
                        }
                    }
                    Spacer(minLength: 4)
                }
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)

            HStack(spacing: 8) {
                inlineTestButton(for: channel, state: testState)

                Toggle("", isOn: Binding(
                    get: { channel.enabled },
                    set: { newValue in
                        guard !isToggling else { return }
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        Task { await performToggle(channel, enabled: newValue) }
                    }
                ))
                .labelsHidden()
                .fixedSize()
                .disabled(isToggling)
            }
        }
        .padding(.vertical, 3)
    }

    @ViewBuilder
    private func inlineTestButton(for channel: ExternalPushChannel, state: InlineTestState) -> some View {
        Button {
            guard state != .testing else { return }
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            Task { await performInlineTest(channel) }
        } label: {
            Group {
                switch state {
                case .idle:
                    Text("测试")
                        .foregroundStyle(.primary)
                case .testing:
                    ProgressView()
                        .controlSize(.mini)
                case .delivered:
                    Text(verbatim: "✓ " + String(localized: "已送达"))
                        .foregroundStyle(.green)
                case .failed:
                    Text("发送失败")
                        .foregroundStyle(.red)
                }
            }
            .font(.caption.weight(.medium))
            .padding(.horizontal, 10)
            .padding(.vertical, 6)
            .background(testButtonBackground(for: state), in: Capsule())
        }
        .buttonStyle(.plain)
        .disabled(state == .testing)
        .fixedSize(horizontal: true, vertical: false)
    }

    private func testButtonBackground(for state: InlineTestState) -> Color {
        switch state {
        case .idle, .testing: return Color(uiColor: .secondarySystemFill)
        case .delivered: return Color.green.opacity(0.16)
        case .failed: return Color.red.opacity(0.14)
        }
    }

    // MARK: - Bottom Status / Error Banner

    @ViewBuilder
    private var bottomBannerOverlay: some View {
        let activeBanner: StatusBanner? = {
            if let banner = statusBanner { return banner }
            if let err = store.lastError, !err.isEmpty {
                return StatusBanner(message: err, isError: true)
            }
            return nil
        }()

        if let banner = activeBanner {
            HStack(spacing: 8) {
                Image(systemName: banner.isError ? "exclamationmark.circle.fill" : "checkmark.circle.fill")
                    .foregroundStyle(banner.isError ? Color.red : Color.green)
                Text(banner.message)
                    .font(.caption.weight(.medium))
                    .foregroundStyle(banner.isError ? Color.red : Color.green)
                    .lineLimit(2)
                Spacer(minLength: 4)
                Button {
                    statusBanner = nil
                    store.clearError()
                } label: {
                    Image(systemName: "xmark")
                        .font(.caption2.weight(.semibold))
                        .foregroundStyle(.secondary)
                }
                .buttonStyle(.plain)
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 10)
            .background(
                (banner.isError ? Color.red : Color.green).opacity(0.14),
                in: RoundedRectangle(cornerRadius: 12, style: .continuous)
            )
            .overlay(
                RoundedRectangle(cornerRadius: 12, style: .continuous)
                    .strokeBorder((banner.isError ? Color.red : Color.green).opacity(0.28), lineWidth: 0.75)
            )
            .background(.ultraThinMaterial, in: RoundedRectangle(cornerRadius: 12, style: .continuous))
            .padding(.horizontal, 16)
            .padding(.bottom, 8)
            .transition(.move(edge: .bottom).combined(with: .opacity))
        }
    }

    // MARK: - Actions

    private func refreshAll() async {
        async let channelsTask: Void = store.fetchChannels()
        async let prefsTask: Void = pushManager.fetchAlertPreferences()
        _ = await (channelsTask, prefsTask)
    }

    private func performToggle(_ channel: ExternalPushChannel, enabled: Bool) async {
        togglingChannelIDs.insert(channel.id)
        defer { togglingChannelIDs.remove(channel.id) }
        let ok = await store.toggleChannel(channel, enabled: enabled)
        if !ok, let err = store.lastError, !err.isEmpty {
            showBanner(err, isError: true)
        }
    }

    private func performInlineTest(_ channel: ExternalPushChannel) async {
        inlineTestTimers[channel.id]?.cancel()
        inlineTestStates[channel.id] = .testing

        let result = await store.testSavedChannel(id: channel.id)
        switch result {
        case .success:
            inlineTestStates[channel.id] = .delivered
            showBanner(String(localized: "\(channel.displayName) 测试推送已送达"), isError: false)
        case .failure(let err):
            inlineTestStates[channel.id] = .failed
            showBanner(err.localizedDescription, isError: true)
        }

        let channelID = channel.id
        inlineTestTimers[channelID] = Task { @MainActor in
            try? await Task.sleep(nanoseconds: 3_500_000_000)
            guard !Task.isCancelled else { return }
            inlineTestStates[channelID] = .idle
            inlineTestTimers.removeValue(forKey: channelID)
        }
    }

    private func showBanner(_ message: String, isError: Bool) {
        bannerTimer?.cancel()
        withAnimation(.easeInOut(duration: 0.2)) {
            statusBanner = StatusBanner(message: message, isError: isError)
        }
        if !isError {
            bannerTimer = Task { @MainActor in
                try? await Task.sleep(nanoseconds: 4_000_000_000)
                guard !Task.isCancelled else { return }
                withAnimation(.easeInOut(duration: 0.2)) {
                    statusBanner = nil
                }
            }
        }
    }

    private func cancelAllTimers() {
        bannerTimer?.cancel()
        bannerTimer = nil
        for (_, task) in inlineTestTimers {
            task.cancel()
        }
        inlineTestTimers.removeAll()
    }
}
