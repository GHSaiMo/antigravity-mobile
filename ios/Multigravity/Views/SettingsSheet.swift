import ActivityKit
import AVFoundation
import SwiftUI
import UIKit
import UserNotifications

public enum SettingsInitialDestination: Hashable, Sendable {
    case hostUpdates(profileId: String? = nil)
    case pairedHosts
    case networkDiagnostics
    case notificationAlerts
}

public struct SettingsSheet: View {
    @Environment(\.dismiss) private var dismiss
    @Environment(\.colorScheme) private var colorScheme
    @Environment(\.horizontalSizeClass) private var horizontalSizeClass
    @Environment(\.openURL) private var openURL
    @State private var settings = AppSettings.shared
    @State private var gatewayStore = GatewayProfileStore.shared
    @State private var connectionManager = ConnectionManager.shared
    @State private var pushManager = PushNotificationManager.shared
    @State private var aiAssist = AIAssistManager.shared
    @State private var tipJar = TipJarManager.shared
    @State private var versionGuard = GatewayVersionGuard.shared
    @State private var navPath = NavigationPath()
    @State private var hasAppliedInitialDestination: Bool = false
    @State private var showTipJarSheet: Bool = false
    @State private var showClearCacheAlert: Bool = false
    @State private var showUnpairAlert: Bool = false
    @State private var lanAddress: String = ""
    @State private var customAddress: String = ""
    @State private var initialLanAddress: String = ""
    @State private var initialCustomAddress: String = ""
    @State private var cfAccessExpanded: Bool = false
    @State private var cfAccessClientId: String = ""
    @State private var cfAccessClientSecret: String = ""
    @State private var cfAccessSecretVisible: Bool = false
    @State private var cfAccessHasSaved: Bool = false
    @State private var cfAccessSavedFeedback: Bool = false
    @State private var openedProfileId: String?
    @State private var modelCatalog = ModelCatalogStore.shared
    @State private var showMcpSkillsSheet: Bool = false
    @State private var webSheetURL: IdentifiableURL? = nil
    @State private var showPrivacyPolicySheet: Bool = false
    @State private var showLicensesSheet: Bool = false
    @State private var desktopUpdateStatus: DesktopUpdateStatus? = nil
    @State private var gatewayUpdateStatus: GatewaySelfUpdateStatus? = nil
    @State private var permissionPreset: String
    @State private var confirmedPermissionPreset: String
    @State private var showPermissionSandboxLabels: Bool = true
    @State private var showAutoPermissionConfirm: Bool = false
    @State private var permissionErrorMessage: String? = nil
    @State private var probeTask: Task<Void, Never>? = nil
    @State private var maxPreviewMB: Int = 20
    @State private var maxDownloadMB: Int = 0
    @State private var maxUploadMB: Int = ShareExtensionHandoff.configuredMaxUploadMB()
    @State private var localCacheBytes: Int64? = nil
    @State private var settingsSearchQuery: String = ""
    public let linkMonitor: ConversationEventsClient?
    public let initialDestination: SettingsInitialDestination?
    public let onAddGateway: (() -> Void)?
    public let onUpstreamLaunched: (() -> Void)?
    
    public init(
        linkMonitor: ConversationEventsClient? = nil,
        initialDestination: SettingsInitialDestination? = nil,
        onAddGateway: (() -> Void)? = nil,
        onUpstreamLaunched: (() -> Void)? = nil
    ) {
        self.linkMonitor = linkMonitor
        self.initialDestination = initialDestination
        self.onAddGateway = onAddGateway
        self.onUpstreamLaunched = onUpstreamLaunched
        let appSettings = AppSettings.shared
        let curLan = appSettings.lanServerURL ?? ""
        let curCustom = appSettings.customServerURL ?? ""
        let savedCfId = appSettings.cfAccessClientId ?? ""
        let savedCfSecret = appSettings.cfAccessClientSecret ?? ""
        let normCached = PermissionStateResponse.canonicalMode(from: appSettings.cachedPermissionPreset)
        _openedProfileId = State(initialValue: GatewayProfileStore.shared.activeProfileId)
        _lanAddress = State(initialValue: curLan)
        _customAddress = State(initialValue: curCustom)
        _initialLanAddress = State(initialValue: Self.normalizeURLString(curLan))
        _initialCustomAddress = State(initialValue: Self.normalizeURLString(curCustom))
        _cfAccessClientId = State(initialValue: savedCfId)
        _cfAccessClientSecret = State(initialValue: savedCfSecret)
        _cfAccessHasSaved = State(initialValue: !savedCfId.isEmpty && !savedCfSecret.isEmpty)
        _permissionPreset = State(initialValue: normCached)
        _confirmedPermissionPreset = State(initialValue: normCached)
    }

    private func desktopUpdateDestinationView(requestedProfileId: String?) -> some View {
        let resolvedProfileId = requestedProfileId ?? openedProfileId ?? gatewayStore.activeProfileId
        let matchesLoadedCache = (resolvedProfileId == nil || resolvedProfileId == openedProfileId)
        return DesktopUpdateSheet(
            targetProfileId: resolvedProfileId,
            initialStatus: matchesLoadedCache ? desktopUpdateStatus : nil,
            initialGatewayStatus: matchesLoadedCache ? gatewayUpdateStatus : nil,
            onStatusUpdated: { dStatus, gStatus in
                guard resolvedProfileId == nil || resolvedProfileId == GatewayProfileStore.shared.activeProfileId else {
                    return
                }
                if let dStatus { desktopUpdateStatus = dStatus }
                if let gStatus { gatewayUpdateStatus = gStatus }
            }
        )
    }
    
    private var pairedHostsDestinationView: some View {
        PairedHostsSettingsView(
            linkMonitor: linkMonitor,
            onAddGateway: {
                if let onAddGateway {
                    onAddGateway()
                    dismiss()
                } else {
                    dismiss()
                    DispatchQueue.main.asyncAfter(deadline: .now() + 0.35) {
                        NotificationCenter.default.post(name: .requestAddGatewayFromSettings, object: nil)
                    }
                }
            },
            onDismissSettings: {
                dismiss()
            }
        )
    }

    public var body: some View {
        NavigationStack(path: $navPath) {
            Form {
                if !settingsSearchQuery.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                    settingsSearchResultsSection
                }
                // MARK: - 1. 设备配对与鉴权
                let gwStore = gatewayStore
                let hostCount = gwStore.profiles.count
                let activeHostLabel = gwStore.activeProfile?.resolvedDisplayName ?? settings.gatewayPlatformDisplayName
                let canManageHosts = settings.isPaired && !settings.isDemoMode
                Section(
                    header: Text("设备配对"),
                    footer: Text(
                        settings.isDemoMode
                            ? String(localized: "当前为演示模式，数据均为模拟，不会连接任何电脑。")
                            : (canManageHosts
                                ? (hostCount > 1
                                    ? String(localized: "已配对 \(hostCount) 台主机，当前连接「\(activeHostLabel)」。点击上方可查看设备 ID、切换或添加更多电脑主机。", locale: AppUILanguage.westernDigitLocale)
                                    : String(localized: "管理当前设备与「\(activeHostLabel)」的配对状态。点击上方可查看设备 ID、切换或添加更多电脑主机。"))
                                : String(localized: "请先完成与电脑端网关的扫码或手动配对。"))
                    )
                ) {
                    if canManageHosts {
                        NavigationLink {
                            pairedHostsDestinationView
                        } label: {
                            HStack(spacing: 8) {
                                Text("已配对主机")
                                    .lineLimit(1)
                                    .layoutPriority(1)
                                Spacer(minLength: 8)
                                HStack(spacing: 5) {
                                    Image(systemName: "checkmark.circle.fill")
                                        .foregroundColor(.green)
                                        .font(.system(size: 14))
                                    Text(activeHostLabel)
                                        .foregroundColor(.secondary)
                                        .lineLimit(1)
                                        .truncationMode(.tail)
                                    if hostCount > 1 {
                                        Text("\(hostCount)")
                                            .font(.system(size: 11.5, weight: .semibold).monospacedDigit())
                                            .foregroundColor(.secondary)
                                            .padding(.horizontal, 6)
                                            .padding(.vertical, 1.5)
                                            .background(Color(uiColor: .tertiarySystemFill), in: Capsule())
                                            .fixedSize()
                                    }
                                }
                            }
                        }
                    } else {
                        HStack {
                            Text("配对状态")
                            Spacer()
                            if settings.isPaired {
                                HStack(spacing: 4) {
                                    Image(systemName: "checkmark.circle.fill")
                                        .foregroundColor(.green)
                                        .font(.system(size: 14))
                                    Text("演示模式")
                                        .foregroundColor(.secondary)
                                        .lineLimit(1)
                                }
                            } else {
                                Text("未配对")
                                    .foregroundColor(.secondary)
                            }
                        }
                    }

                    if settings.isPaired {
                        Button(role: .destructive, action: {
                            showUnpairAlert = true
                        }) {
                            Text(settings.isDemoMode ? String(localized: "退出演示模式") : String(localized: "解除设备配对"))
                        }
                        .accessibilityIdentifier("mgy_destructive_unpair")
                    }
                }
                
                // MARK: - 2. 网络 (实时连接状态 + 局域网与自定义平铺，主域名后台智能路由)
                Section(
                    header: Text("网络"),
                    footer: Text("配置局域网或自定义节点直连地址（如 Tailscale/VPN/DDNS）。点击「保存」即可保存并立即测速探活。")
                ) {
                    NavigationLink {
                        NetworkDiagnosticsSettingsView(
                            linkMonitor: linkMonitor,
                            onUpstreamLaunched: onUpstreamLaunched
                        )
                    } label: {
                        NetworkStatusEntryRow(
                            settings: settings,
                            connectionManager: connectionManager,
                            linkMonitor: linkMonitor
                        )
                    }

                    // 局域网 (扫码配对默认填写)
                    VStack(alignment: .leading, spacing: 6) {
                        HStack {
                            Text("局域网")
                            Spacer()
                            let isLanDirty = normalizeURLString(lanAddress) != (settings.lanServerURL ?? "")
                            Button(action: saveLanAddress) {
                                if !isLanDirty && settings.lanServerURL != nil {
                                    HStack(spacing: 3) {
                                        Image(systemName: "checkmark")
                                            .font(.system(size: 10, weight: .bold))
                                        Text("已保存")
                                            .font(.system(size: 12, weight: .medium))
                                    }
                                    .foregroundColor(.secondary)
                                } else {
                                    Text("保存")
                                        .font(.system(size: 12, weight: .semibold))
                                        .foregroundColor(isLanDirty ? .white : Color.accentColor)
                                        .padding(.horizontal, 10)
                                        .padding(.vertical, 3)
                                        .background(
                                            Capsule()
                                                .fill(isLanDirty ? Color.accentColor : Color.accentColor.opacity(0.12))
                                        )
                                }
                            }
                            .buttonStyle(.plain)
                        }
                        
                        TextField("如 http://192.168.1.50:58900", text: $lanAddress)
                            .font(.system(size: 13, design: .monospaced))
                            .textInputAutocapitalization(.never)
                            .autocorrectionDisabled()
                            .keyboardType(.URL)
                            .environment(\.layoutDirection, .leftToRight)
                            .onSubmit {
                                saveLanAddress()
                            }
                    }
                    .padding(.vertical, 2)
                    
                    // 自定义 (留给用户配置，如 Tailscale)
                    VStack(alignment: .leading, spacing: 6) {
                        HStack {
                            Text("自定义")
                            Spacer()
                            let isCustomDirty = normalizeURLString(customAddress) != (settings.customServerURL ?? "")
                            Button(action: saveCustomAddress) {
                                if !isCustomDirty && settings.customServerURL != nil {
                                    HStack(spacing: 3) {
                                        Image(systemName: "checkmark")
                                            .font(.system(size: 10, weight: .bold))
                                        Text("已保存")
                                            .font(.system(size: 12, weight: .medium))
                                    }
                                    .foregroundColor(.secondary)
                                } else {
                                    Text("保存")
                                        .font(.system(size: 12, weight: .semibold))
                                        .foregroundColor(isCustomDirty ? .white : Color.accentColor)
                                        .padding(.horizontal, 10)
                                        .padding(.vertical, 3)
                                        .background(
                                            Capsule()
                                                .fill(isCustomDirty ? Color.accentColor : Color.accentColor.opacity(0.12))
                                        )
                                }
                            }
                            .buttonStyle(.plain)
                        }
                        
                        TextField("如 http://100.x.x.x:58900", text: $customAddress)
                            .font(.system(size: 13, design: .monospaced))
                            .textInputAutocapitalization(.never)
                            .autocorrectionDisabled()
                            .keyboardType(.URL)
                            .environment(\.layoutDirection, .leftToRight)
                            .onSubmit {
                                saveCustomAddress()
                            }
                    }
                    .padding(.vertical, 2)

                    if let cfOrigin = cfAccessDisplayOrigin {
                        VStack(alignment: .leading, spacing: 10) {
                            Button {
                                withAnimation(.easeInOut(duration: 0.2)) {
                                    cfAccessExpanded.toggle()
                                }
                            } label: {
                                HStack(spacing: 8) {
                                    Image(systemName: cfAccessHasSaved ? "lock.shield.fill" : "lock.shield")
                                        .font(.system(size: 14, weight: .medium))
                                        .foregroundColor(cfAccessHasSaved ? .teal : .secondary)
                                    Text("Cloudflare Access")
                                        .font(.system(size: 15))
                                        .foregroundColor(.primary)
                                        .lineLimit(1)
                                    Spacer(minLength: 8)
                                    Text(cfAccessHasSaved ? String(localized: "已配置") : String(localized: "可选"))
                                        .font(.system(size: 11.5, weight: .medium))
                                        .foregroundColor(cfAccessHasSaved ? .teal : .secondary)
                                        .padding(.horizontal, 8)
                                        .padding(.vertical, 2.5)
                                        .background(
                                            Capsule()
                                                .fill(cfAccessHasSaved ? Color.teal.opacity(0.14) : Color.secondary.opacity(0.12))
                                        )
                                    AccordionChevronImage(isExpanded: cfAccessExpanded, size: 10, weight: .semibold)
                                        .foregroundColor(.secondary)
                                }
                                .contentShape(Rectangle())
                            }
                            .buttonStyle(.plain)

                            if cfAccessExpanded {
                                VStack(alignment: .leading, spacing: 10) {
                                    VStack(alignment: .leading, spacing: 4) {
                                        Text("CF-Access-Client-Id")
                                            .font(.system(size: 12, weight: .medium))
                                            .foregroundColor(.secondary)
                                        TextField("xxxxxxxx.access", text: $cfAccessClientId)
                                            .font(.system(size: 13, design: .monospaced))
                                            .textInputAutocapitalization(.never)
                                            .autocorrectionDisabled()
                                            .environment(\.layoutDirection, .leftToRight)
                                            .padding(.horizontal, 10)
                                            .padding(.vertical, 8)
                                            .background(
                                                RoundedRectangle(cornerRadius: 8, style: .continuous)
                                                    .fill(Color(.tertiarySystemFill))
                                            )
                                    }

                                    VStack(alignment: .leading, spacing: 4) {
                                        Text("CF-Access-Client-Secret")
                                            .font(.system(size: 12, weight: .medium))
                                            .foregroundColor(.secondary)
                                        HStack(spacing: 6) {
                                            Group {
                                                if cfAccessSecretVisible {
                                                    TextField("••••••••••••••••", text: $cfAccessClientSecret)
                                                } else {
                                                    SecureField("••••••••••••••••", text: $cfAccessClientSecret)
                                                }
                                            }
                                            .font(.system(size: 13, design: .monospaced))
                                            .textInputAutocapitalization(.never)
                                            .autocorrectionDisabled()
                                            .environment(\.layoutDirection, .leftToRight)

                                            Button {
                                                cfAccessSecretVisible.toggle()
                                            } label: {
                                                Image(systemName: cfAccessSecretVisible ? "eye.slash" : "eye")
                                                    .font(.system(size: 13))
                                                    .foregroundColor(.secondary)
                                            }
                                            .buttonStyle(.plain)
                                        }
                                        .padding(.horizontal, 10)
                                        .padding(.vertical, 8)
                                        .background(
                                            RoundedRectangle(cornerRadius: 8, style: .continuous)
                                                .fill(Color(.tertiarySystemFill))
                                        )
                                    }

                                    Text("仅向 \(cfOrigin) 携带 · 存入钥匙串")
                                        .font(.system(size: 11.5))
                                        .foregroundColor(.secondary)
                                        .fixedSize(horizontal: false, vertical: true)

                                    HStack(spacing: 12) {
                                        if cfAccessHasSaved || !cfAccessClientId.isEmpty || !cfAccessClientSecret.isEmpty {
                                            Button(role: .destructive) {
                                                clearCFAccessCredentials()
                                            } label: {
                                                Text("清除凭据")
                                                    .font(.system(size: 12.5, weight: .medium))
                                                    .foregroundColor(.red)
                                            }
                                            .buttonStyle(.plain)
                                        }

                                        Spacer()

                                        Button(action: saveCFAccessCredentials) {
                                            if cfAccessSavedFeedback && !isCFAccessDirty {
                                                HStack(spacing: 3) {
                                                    Image(systemName: "checkmark")
                                                        .font(.system(size: 10, weight: .bold))
                                                    Text("已保存")
                                                        .font(.system(size: 12, weight: .medium))
                                                }
                                                .foregroundColor(.teal)
                                            } else {
                                                Text("保存凭据")
                                                    .font(.system(size: 12, weight: .semibold))
                                                    .foregroundColor(cfAccessCanSave ? .white : .secondary)
                                                    .padding(.horizontal, 12)
                                                    .padding(.vertical, 5)
                                                    .background(
                                                        Capsule()
                                                            .fill(cfAccessCanSave ? Color.teal : Color.secondary.opacity(0.16))
                                                    )
                                            }
                                        }
                                        .buttonStyle(.plain)
                                        .disabled(!cfAccessCanSave)
                                    }
                                    .padding(.top, 2)
                                }
                                .padding(.top, 2)
                            }
                        }
                        .padding(.vertical, 2)
                    }
                }
                
                // MARK: - 3. 模型
                Section(
                    header: Text("模型"),
                    footer: Text(favoriteModelFooter)
                ) {
                    favoriteModelPicker(
                        title: String(localized: "首选模型"),
                        selection: $settings.favoriteModel1,
                        onSelect: { selectedID in
                            modelCatalog.saveFavoriteModels(
                                favorite1: selectedID,
                                favorite2: settings.favoriteModel2,
                                settings: settings,
                                baseURL: settings.serverURL
                            )
                        }
                    )
                    favoriteModelPicker(
                        title: String(localized: "次选模型"),
                        selection: $settings.favoriteModel2,
                        onSelect: { selectedID in
                            modelCatalog.saveFavoriteModels(
                                favorite1: settings.favoriteModel1,
                                favorite2: selectedID,
                                settings: settings,
                                baseURL: settings.serverURL
                            )
                        }
                    )
                    if !modelCatalog.orchestratorExecutorOptions.isEmpty {
                        orchestratorExecutorModelPicker()
                    }
                }
                
                // MARK: - 4. 扩展与能力
                Section(
                    header: Text("扩展与能力"),
                    footer: Text(
                        aiAssist.shouldShowSmartTranslation
                            ? String(localized: "配置 Agent 权限模式、查看 MCP 工具与技能，并按需开启智能辅助与智能翻译。")
                            : String(localized: "配置 Agent 权限模式、查看 MCP 工具与技能，并按需开启提示词建议与压缩后上下文回灌。")
                    )
                ) {
                    NavigationLink {
                        AgentPermissionSettingsView(
                            confirmedPermissionPreset: $confirmedPermissionPreset,
                            showSandboxLabels: showPermissionSandboxLabels,
                            onApplyPreset: { next in
                                applyPermissionPreset(next)
                            }
                        )
                    } label: {
                        HStack(spacing: 8) {
                            Text("Agent 权限模式")
                                .lineLimit(1)
                                .minimumScaleFactor(0.85)
                                .layoutPriority(1)
                            Spacer(minLength: 8)
                            Text(PermissionStateResponse.compactChipLabel(forMode: confirmedPermissionPreset))
                                .font(.subheadline)
                                .foregroundColor(confirmedPermissionPreset == "turbo" ? .orange : .secondary)
                                .lineLimit(1)
                                .minimumScaleFactor(0.85)
                        }
                    }
                    Button(action: {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        showMcpSkillsSheet = true
                    }) {
                        HStack {
                            Text("MCP 工具与技能看板")
                                .foregroundColor(.primary)
                            Spacer()
                            Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                                .font(.system(size: 13, weight: .semibold))
                                .foregroundColor(.secondary)
                        }
                    }

                    NavigationLink {
                        AIAssistSettingsView()
                    } label: {
                        HStack(spacing: 8) {
                            Text("智能辅助")
                                .lineLimit(1)
                                .layoutPriority(1)
                            Spacer(minLength: 8)
                            Text(aiAssist.assistSummaryText)
                                .font(.subheadline)
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .minimumScaleFactor(0.85)
                        }
                    }

                    if aiAssist.shouldShowSmartTranslation {
                        NavigationLink {
                            SmartTranslationSettingsView()
                        } label: {
                            HStack(spacing: 8) {
                                Text(String(localized: "智能翻译"))
                                    .lineLimit(1)
                                    .layoutPriority(1)
                                Spacer(minLength: 8)
                                Text(aiAssist.translationSummaryText)
                                    .font(.subheadline)
                                    .foregroundColor(.secondary)
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.85)
                            }
                        }
                    }
                }
                
                // MARK: - 4b. 通知与实时活动
                Section(
                    header: Text("通知与实时活动"),
                    footer: Text("在锁屏、通知中心与灵动岛接收审批、任务及额度预警提醒，并可自定义提醒类别与提示音。")
                ) {
                    if settings.isDemoMode {
                        HStack {
                            Text("推送通知")
                            Spacer()
                            Text("配对网关后可用")
                                .font(.subheadline)
                                .foregroundColor(.secondary)
                        }
                    } else if pushManager.authorizationStatus == .denied {
                        SystemSettingsRedirectRow(title: "推送通知")
                    } else if pushManager.authorizationStatus == .notDetermined {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            Task {
                                _ = await pushManager.requestAuthorizationAndRegister()
                            }
                        } label: {
                            HStack {
                                Text("开启推送通知")
                                Spacer()
                                Text("未开启")
                                    .font(.subheadline)
                                    .foregroundColor(.secondary)
                            }
                        }
                    } else {
                        Toggle("推送通知", isOn: $settings.enablePushNotifications)
                            .onChange(of: settings.enablePushNotifications) { _, enabled in
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                if enabled {
                                    pushManager.syncAllTokensIfPaired(force: true)
                                } else {
                                    pushManager.syncPreferencesWithGateway()
                                }
                            }
                    }

                    if PushPermissionSyncPolicy.shouldShowLiveActivitySystemSettingsPrompt(
                        isDemoMode: settings.isDemoMode,
                        systemEnabled: pushManager.liveActivityAuthorizationEnabled
                    ) {
                        SystemSettingsRedirectRow(title: "灵动岛与实时活动")
                    } else {
                        NavigationLink {
                            LiveActivitySettingsView()
                        } label: {
                            HStack(spacing: 8) {
                                Text("灵动岛与实时活动")
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.84)
                                    .layoutPriority(1)
                                Spacer(minLength: 6)
                                Text(settings.enableLiveActivities ? String(localized: "已启用") : String(localized: "已关闭"))
                                    .font(.subheadline)
                                    .foregroundColor(.secondary)
                                    .lineLimit(1)
                            }
                        }
                    }

                    NavigationLink {
                        NotificationAlertsSettingsView()
                    } label: {
                        HStack {
                            Text("提醒内容")
                            Spacer()
                            Text(pushManager.alertPreferencesSummary)
                                .font(.subheadline)
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                        }
                    }

                    NavigationLink {
                        NotificationSoundSettingsView()
                    } label: {
                        HStack(spacing: 8) {
                            Text("通知提示音")
                                .lineLimit(1)
                                .minimumScaleFactor(0.88)
                                .layoutPriority(1)
                            Spacer(minLength: 6)
                            Text(notificationSoundSummary)
                                .font(.subheadline)
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .minimumScaleFactor(0.68)
                                .allowsTightening(true)
                        }
                    }

                    if NavigationPopWorkaround.isPhoneDuoHardware {
                        Picker(selection: $settings.duoNotificationTapBehavior) {
                            ForEach(DuoNotificationTapBehavior.allCases, id: \.self) { option in
                                Text(option.localizedTitle).tag(option)
                            }
                        } label: {
                            VStack(alignment: .leading, spacing: 2) {
                                Text("点击推送通知时")
                                Text("多任务并行时可选择先打开通知中心总览全部状态")
                                    .font(.caption)
                                    .foregroundColor(.secondary)
                            }
                        }
                        .onChange(of: settings.duoNotificationTapBehavior) { _, _ in
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        }
                        .accessibilityIdentifier("mgy.duoPushTapBehaviorPicker")
                    }
                }
                
                // MARK: - 5. 外观与样式
                Section(
                    header: Text("外观与样式"),
                    footer: Text("调整深浅色主题、首页图标、消息气泡配色与全局文字字号缩放。")
                ) {
                    Picker("外观模式", selection: $settings.themeMode) {
                        Text("跟随系统").tag("system")
                        Text("浅色").tag("light")
                        Text("深色").tag("dark")
                    }
                    .pickerStyle(.segmented)
                    .onChange(of: settings.themeMode) { _, _ in
                        settings.applyAppearance()
                        ActivityManager.shared.refreshActiveActivitiesForDisplayPreference()
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    }

                    Picker("图标主题", selection: $settings.homeIconTheme) {
                        Text(verbatim: "Indigo").tag(AppSettings.HomeIconTheme.indigo)
                        Text("纯黑白").tag(AppSettings.HomeIconTheme.monochrome)
                    }
                    .onChange(of: settings.homeIconTheme) { _, _ in
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    }

                    userBubbleStyleMenuRow

                    NavigationLink {
                        FontSizeSettingsView()
                    } label: {
                        HStack(spacing: 8) {
                            Text("字号缩放")
                                .lineLimit(1)
                                .layoutPriority(1)
                            Spacer(minLength: 8)
                            Text(settings.fontSizeScale.displayName)
                                .font(.subheadline)
                                .foregroundColor(.secondary)
                                .monospacedDigit()
                                .lineLimit(1)
                                .minimumScaleFactor(0.85)
                        }
                    }
                }

                // MARK: - 5b. 界面与布局
                Section(
                    header: Text("界面与布局"),
                    footer: Text("分别自定义首页列表展示、首页底栏布局、对话界面样式与输入交互体验。")
                ) {
                    NavigationLink {
                        HomeListSettingsView()
                    } label: {
                        HStack(spacing: 8) {
                            Text("首页界面")
                                .lineLimit(1)
                                .layoutPriority(1)
                            Spacer(minLength: 8)
                            Text(homeListSummary)
                                .font(.subheadline)
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .minimumScaleFactor(0.85)
                        }
                    }

                    if #available(iOS 26.0, *) {
                        NavigationLink {
                            HomeBottomBarSettingsView()
                        } label: {
                            HStack(spacing: 8) {
                                Text("首页底栏")
                                    .lineLimit(1)
                                    .layoutPriority(1)
                                Spacer(minLength: 8)
                                Text(settings.homeBottomSummaryText())
                                    .font(.subheadline)
                                    .foregroundColor(.secondary)
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.85)
                            }
                        }
                    }

                    NavigationLink {
                        ChatInterfaceSettingsView()
                    } label: {
                        HStack(spacing: 8) {
                            Text("对话界面")
                                .lineLimit(1)
                                .layoutPriority(1)
                            Spacer(minLength: 8)
                            Text(chatInterfaceSummary)
                                .font(.subheadline)
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .minimumScaleFactor(0.85)
                        }
                    }

                    NavigationLink {
                        InputInteractionSettingsView()
                    } label: {
                        HStack(spacing: 8) {
                            Text("输入与交互")
                                .lineLimit(1)
                                .layoutPriority(1)
                            Spacer(minLength: 8)
                            Text(inputInteractionSummary)
                                .font(.subheadline)
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .minimumScaleFactor(0.85)
                        }
                    }

                    if settings.isPaired && !settings.isDemoMode &&
                        (UIDevice.current.userInterfaceIdiom == .pad || horizontalSizeClass == .regular || settings.tabletDesktopWorkbenchEnabled) {
                        Toggle(isOn: $settings.tabletDesktopWorkbenchEnabled) {
                            VStack(alignment: .leading, spacing: 2) {
                                Text("桌面工作台视图")
                                    .font(.body)
                                Text("平板接键鼠时使用电脑版完整工作台，复用 App 原生加速、加密通道与推送，可随时切回原生界面。")
                                    .font(.caption)
                                    .foregroundColor(.secondary)
                            }
                        }
                        .tint(.indigo)
                        .onChange(of: settings.tabletDesktopWorkbenchEnabled) { _, _ in
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        }
                    }
                }

                // MARK: - 6. 手势与使用技巧
                Section(
                    header: Text("手势与使用技巧"),
                    footer: Text("掌握常用快捷手势与界面隐蔽功能，大幅提升移动端操作效率。")
                ) {
                    NavigationLink {
                        TipsAndGesturesGuideView()
                    } label: {
                        Label {
                            VStack(alignment: .leading, spacing: 2) {
                                Text("功能速查与手势指南")
                                    .font(.body)
                                Text("会话手势、模型轮换、文件夹过滤、工具看板等")
                                    .font(.caption)
                                    .foregroundColor(.secondary)
                            }
                        } icon: {
                            Image(systemName: "lightbulb.fill")
                                .foregroundColor(.orange)
                        }
                    }
                }

                // MARK: - 7. 文件与存储（一级页仅保留「当前本地缓存」二级入口与「清空本地缓存」）
                Section(
                    header: Text("文件与存储"),
                    footer: Text("管理附件预览/下载/上传体积限额与本地滚动缓存策略。")
                ) {
                    NavigationLink {
                        FilesAndStorageSettingsView(
                            maxPreviewMB: $maxPreviewMB,
                            maxDownloadMB: $maxDownloadMB,
                            maxUploadMB: $maxUploadMB,
                            localCacheBytes: $localCacheBytes
                        )
                    } label: {
                        HStack(spacing: 8) {
                            Text("当前本地缓存")
                                .lineLimit(1)
                                .layoutPriority(1)
                            Spacer(minLength: 8)
                            if let bytes = localCacheBytes {
                                Text(AppUILanguage.formatByteCount(bytes))
                                    .font(.subheadline)
                                    .foregroundColor(.secondary)
                                    .monospacedDigit()
                                    .lineLimit(1)
                            }
                        }
                    }

                    Button(role: .destructive, action: {
                        showClearCacheAlert = true
                    }) {
                        Text("清空本地缓存")
                    }
                    .accessibilityIdentifier("mgy_destructive_clear_cache")
                }
                
                // MARK: - 8. 关于
                Section(header: Text("关于")) {
                    HStack {
                        Text("应用名称")
                        Spacer()
                        Text("Multigravity")
                            .foregroundColor(.secondary)
                    }
                    HStack {
                        Text("版本")
                        Spacer()
                        Text(versionGuard.clientVersionDisplay)
                            .foregroundColor(.secondary)
                    }
                    if settings.isPaired && !settings.isDemoMode {
                        let gwBehind = versionGuard.activeMismatch != nil
                        let anyHostUpdate = (desktopUpdateStatus?.hasUpdate == true) || (gatewayUpdateStatus?.hasUpdate == true) || gwBehind
                        let hasHostStatus = (desktopUpdateStatus != nil) || (gatewayUpdateStatus != nil)
                        NavigationLink {
                            desktopUpdateDestinationView(requestedProfileId: gatewayStore.activeProfileId)
                        } label: {
                            HStack(spacing: 6) {
                                Text("宿主机更新")
                                Spacer()
                                if gwBehind {
                                    Text("版本落后")
                                        .font(.system(size: 10.5, weight: .semibold))
                                        .foregroundColor(.white)
                                        .padding(.horizontal, 6)
                                        .padding(.vertical, 2)
                                        .background(Color.orange)
                                        .clipShape(Capsule())
                                } else if anyHostUpdate {
                                    Text("有新版")
                                        .font(.system(size: 10.5, weight: .semibold))
                                        .foregroundColor(.white)
                                        .padding(.horizontal, 6)
                                        .padding(.vertical, 2)
                                        .background(Color.indigo)
                                        .clipShape(Capsule())
                                } else if hasHostStatus {
                                    Text("已是最新")
                                        .font(.subheadline)
                                        .foregroundColor(.secondary)
                                }
                            }
                        }
                    }
                    if !settings.isDemoMode {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            if let url = URL(string: "https://apps.apple.com/app/id6835508934?action=write-review") {
                                openURL(url)
                            }
                        } label: {
                            HStack {
                                Text("在 App Store 评分")
                                    .foregroundColor(.primary)
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.85)
                                Spacer(minLength: 8)
                                Image(systemName: "star")
                                    .font(.caption)
                                    .foregroundColor(.secondary)
                            }
                        }
                        .accessibilityIdentifier("mgy_external_link_app_store_review")
                    }
                    if tipJar.hasAvailableProducts {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            showTipJarSheet = true
                        } label: {
                            HStack {
                                Text("支持 Multigravity")
                                    .foregroundColor(.primary)
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.85)
                                Spacer(minLength: 8)
                                Image(systemName: "cup.and.saucer")
                                    .font(.caption)
                                    .foregroundColor(.secondary)
                            }
                        }
                    }
                    if let shareURL = appShareURL {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            NativeSharePresenter.shareURL(
                                shareURL,
                                title: "Multigravity",
                                subject: "Multigravity",
                                message: appShareMessage,
                                icon: UIImage(named: "AppLogo")
                            )
                        } label: {
                            HStack {
                                Text("分享此应用")
                                    .foregroundColor(.primary)
                                Spacer()
                                Image(systemName: "square.and.arrow.up")
                                    .font(.caption)
                                    .foregroundColor(.secondary)
                            }
                        }
                    }
                    let isSimplifiedChinese = AppUILanguage.current == .zhHans
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        if isSimplifiedChinese {
                            if let url = URL(string: "https://multigravity.app/wechat") {
                                webSheetURL = IdentifiableURL(url: url)
                            }
                        } else if let url = URL(string: "https://t.me/mgyapp") {
                            openURL(url)
                        }
                    } label: {
                        HStack(spacing: 6) {
                            Text("社区与反馈")
                                .foregroundColor(.primary)
                                .lineLimit(1)
                                .minimumScaleFactor(0.85)
                            Spacer(minLength: 8)
                            Text(verbatim: isSimplifiedChinese ? "微信群" : "Telegram")
                                .font(.subheadline)
                                .foregroundColor(.secondary)
                                .fixedSize()
                            Image(systemName: "arrow.up.forward.square")
                                .font(.caption)
                                .foregroundColor(.secondary)
                        }
                    }
                    .accessibilityIdentifier("mgy_external_link_community")
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        if let url = URL(string: "https://github.com/GHSaiMo/antigravity-mobile") {
                            openURL(url)
                        }
                    } label: {
                        HStack(spacing: 6) {
                            Text("支持与源代码")
                                .foregroundColor(.primary)
                                .lineLimit(1)
                                .minimumScaleFactor(0.85)
                            Spacer(minLength: 8)
                            Text("GitHub")
                                .font(.subheadline)
                                .foregroundColor(.secondary)
                                .fixedSize()
                            Image(systemName: "arrow.up.forward.square")
                                .font(.caption)
                                .foregroundColor(.secondary)
                        }
                    }
                    .accessibilityIdentifier("mgy_external_link_github")
                    Button {
                        showPrivacyPolicySheet = true
                    } label: {
                        HStack {
                            Text("隐私政策")
                                .foregroundColor(.primary)
                            Spacer()
                            Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                                .font(.caption)
                                .foregroundColor(.secondary)
                        }
                    }
                    Button {
                        showLicensesSheet = true
                    } label: {
                        HStack {
                            Text("开源许可")
                                .foregroundColor(.primary)
                            Spacer()
                            Text("MIT")
                                .font(.subheadline)
                                .foregroundColor(.secondary)
                            Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                                .font(.caption)
                                .foregroundColor(.secondary)
                        }
                    }
                }
            }
            .searchable(text: $settingsSearchQuery, placement: .navigationBarDrawer(displayMode: .automatic), prompt: Text("搜索设置项…"))
            .navigationTitle("设置")
            .navigationBarTitleDisplayMode(.inline)
            .presentationDragIndicator(.visible)
            .navigationDestination(for: SettingsInitialDestination.self) { dest in
                switch dest {
                case .hostUpdates(let requestedProfileId):
                    desktopUpdateDestinationView(requestedProfileId: requestedProfileId)
                case .pairedHosts:
                    pairedHostsDestinationView
                case .networkDiagnostics:
                    NetworkDiagnosticsSettingsView(
                        linkMonitor: linkMonitor,
                        onUpstreamLaunched: onUpstreamLaunched
                    )
                case .notificationAlerts:
                    NotificationAlertsSettingsView()
                }
            }
        }
        .presentationDragIndicator(.visible)
        .onAppear {
            if !hasAppliedInitialDestination, let dest = initialDestination {
                hasAppliedInitialDestination = true
                let canOpenInitialDestination: Bool = switch dest {
                case .networkDiagnostics, .notificationAlerts:
                    settings.isPaired
                case .hostUpdates, .pairedHosts:
                    settings.isPaired && !settings.isDemoMode
                }
                if canOpenInitialDestination {
                    // Defer programmatic push past the initial `.onAppear` / NavigationRequestObserver frame.
                    DispatchQueue.main.async {
                        if navPath.isEmpty {
                            navPath.append(dest)
                        }
                    }
                }
            }
        }
        .onChange(of: settings.lanServerURL) { _, newValue in
            guard openedProfileId == GatewayProfileStore.shared.activeProfileId else { return }
            if normalizeURLString(lanAddress) == initialLanAddress {
                let updated = newValue ?? ""
                lanAddress = updated
                initialLanAddress = normalizeURLString(updated)
            }
        }
        .onChange(of: settings.customServerURL) { _, newValue in
            guard openedProfileId == GatewayProfileStore.shared.activeProfileId else { return }
            if normalizeURLString(customAddress) == initialCustomAddress {
                let updated = newValue ?? ""
                customAddress = updated
                initialCustomAddress = normalizeURLString(updated)
            }
        }
        .onDisappear {
            probeTask?.cancel()
            // Guard against cross-host contamination: only flush edits back to settings if the active
            // gateway profile did not change (e.g. via unpair or notification switch) and user edited the field.
            guard settings.isPaired,
                  !settings.isDemoMode,
                  openedProfileId == GatewayProfileStore.shared.activeProfileId else {
                return
            }
            var didEditEndpoint = false
            let normCustom = normalizeURLString(customAddress)
            if normCustom != initialCustomAddress && normCustom != (settings.customServerURL ?? "") {
                settings.customServerURL = normCustom.isEmpty ? nil : normCustom
                didEditEndpoint = true
            }
            let normLan = normalizeURLString(lanAddress)
            if normLan != initialLanAddress && normLan != (settings.lanServerURL ?? "") {
                settings.setUserLanServerURL(normLan.isEmpty ? nil : normLan)
                didEditEndpoint = true
            }
            if didEditEndpoint {
                settings.syncWidgetConfiguration(reloadWidget: false)
                connectionManager.invalidatePreferredEndpointForCurrentNetwork()
                Task { @MainActor in
                    await ConnectionManager.shared.probeEndpoints(forceLanProbe: true, ignoreRememberedPreference: true)
                }
            }
        }
        .task {
            DiagnosticLogStore.shared.setCurrentScreen("Settings")
            // Let the sheet presentation transition and any dismissing split-search keyboard settle
            // before mutating `@Observable` singletons read by `SettingsSheet`'s `NavigationStack`
            // and the parent `ConversationListView` (prevents NavigationRequestObserver re-entrancy).
            try? await Task.sleep(nanoseconds: 380_000_000)
            guard !Task.isCancelled else { return }
            ActivityManager.shared.reconcileActiveActivities()
            async let authRefresh: Void = pushManager.refreshAuthorizationStatus()
            async let aiAssistRefresh: Void = aiAssist.fetchStatus()
            async let alertPrefsRefresh: Void = pushManager.fetchAlertPreferences()
            async let tipJarRefresh: Void = tipJar.loadProductsIfNeeded()
            async let cacheBytesCalc: Int64 = Task.detached(priority: .utility) {
                CacheManager.shared.totalLocalCacheBytes()
            }.value
            _ = await connectionManager.probeEndpoints()
            _ = await (authRefresh, aiAssistRefresh, alertPrefsRefresh, tipJarRefresh)
            localCacheBytes = await cacheBytesCalc

            guard !Task.isCancelled else { return }
            let taskEpoch = GatewayRuntimeState.shared.epoch
            let taskProfileId = GatewayProfileStore.shared.activeProfileId
            let taskContext = gatewayStore.hasMultipleGateways
                ? taskProfileId.flatMap { GatewayProfileStore.shared.requestContext(for: $0) }
                : nil
            if let url = settings.serverURL {
                await modelCatalog.refresh(settings: settings, baseURL: url, force: true)
            }
            guard !Task.isCancelled,
                  GatewayRuntimeState.shared.epoch == taskEpoch,
                  GatewayProfileStore.shared.activeProfileId == taskProfileId else {
                return
            }
            if let gwUrl = settings.gatewayURL {
                if let state = try? await APIClient.shared.fetchPermissionSettings(baseURL: gwUrl) {
                    guard !Task.isCancelled,
                          GatewayRuntimeState.shared.epoch == taskEpoch,
                          GatewayProfileStore.shared.activeProfileId == taskProfileId else {
                        return
                    }
                    if settings.cachedPermissionPreset != state.effectiveMode {
                        settings.cachedPermissionPreset = state.effectiveMode
                    }
                    if confirmedPermissionPreset != state.effectiveMode {
                        confirmedPermissionPreset = state.effectiveMode
                    }
                    if permissionPreset != state.effectiveMode {
                        permissionPreset = state.effectiveMode
                    }
                    if showPermissionSandboxLabels != state.showSandboxLabels {
                        showPermissionSandboxLabels = state.showSandboxLabels
                    }
                }
                if !settings.isDemoMode {
                    async let desktopUpd = try? APIClient.shared.fetchDesktopUpdateStatus(baseURL: gwUrl, context: taskContext)
                    async let gwUpd = try? APIClient.shared.fetchGatewaySelfUpdateStatus(
                        baseURL: gwUrl,
                        refresh: false,
                        channel: versionGuard.effectivePreferredGatewayChannel(),
                        context: taskContext
                    )
                    async let fileLimits = try? APIClient.shared.fetchFileTransferLimits(baseURL: gwUrl)
                    async let queueModeState = try? APIClient.shared.fetchQueueModeState(baseURL: gwUrl)
                    await settings.syncUIPreferencesFromGateway(baseURL: gwUrl)
                    let resolvedDesktopUpd = await desktopUpd
                    let resolvedGwUpd = await gwUpd
                    let resolvedLimits = await fileLimits
                    let resolvedQueueState = await queueModeState
                    guard !Task.isCancelled,
                          GatewayRuntimeState.shared.epoch == taskEpoch,
                          GatewayProfileStore.shared.activeProfileId == taskProfileId else {
                        return
                    }
                    if let upd = resolvedDesktopUpd, desktopUpdateStatus != upd {
                        desktopUpdateStatus = upd
                    }
                    if let gUpd = resolvedGwUpd {
                        if gatewayUpdateStatus != gUpd {
                            gatewayUpdateStatus = gUpd
                        }
                        versionGuard.observeSelfUpdateStatus(
                            gUpd,
                            expectedEpoch: taskEpoch,
                            expectedProfileId: taskProfileId
                        )
                    }
                    if let lim = resolvedLimits {
                        maxPreviewMB = lim.maxPreviewMB
                        maxDownloadMB = lim.maxDownloadMB
                        maxUploadMB = lim.maxUploadMB
                    }
                    if let qState = resolvedQueueState {
                        if settings.messageDeliveryStrategy != qState.deliveryStrategy {
                            settings.messageDeliveryStrategy = qState.deliveryStrategy
                        }
                        if settings.managedQueueMergeEnabled != qState.enabled {
                            settings.managedQueueMergeEnabled = qState.enabled
                        }
                    }
                }
            }
        }
        .onReceive(NotificationCenter.default.publisher(for: .didSwitchGatewayProfile)) { _ in
            desktopUpdateStatus = nil
            gatewayUpdateStatus = nil
        }
        .onReceive(NotificationCenter.default.publisher(for: UIApplication.didBecomeActiveNotification)) { _ in
            ActivityManager.shared.reconcileActiveActivities()
            Task {
                await pushManager.refreshAuthorizationStatus()
            }
        }
        .onReceive(NotificationCenter.default.publisher(for: .permissionPresetDidChange)) { notif in
            if let state = notif.object as? PermissionStateResponse {
                settings.cachedPermissionPreset = state.effectiveMode
                confirmedPermissionPreset = state.effectiveMode
                permissionPreset = state.effectiveMode
                showPermissionSandboxLabels = state.showSandboxLabels
            }
        }
        .alert("开启全自动 (无沙箱)？", isPresented: $showAutoPermissionConfirm) {
            Button("取消", role: .cancel) {
                permissionPreset = confirmedPermissionPreset
            }
            Button("确认开启", role: .destructive) {
                applyPermissionPreset("turbo")
            }
        } message: {
            Text("开启后 Agent 将关闭终端沙箱并自动执行命令与工作区外写入（同步作用于桌面端全部会话）。日常离席推荐改用「智能自动 (沙箱)」。")
        }
        .alert("权限设置更新失败", isPresented: Binding(
            get: { permissionErrorMessage != nil },
            set: { if !$0 { permissionErrorMessage = nil } }
        )) {
            Button("确定", role: .cancel) { permissionErrorMessage = nil }
        } message: {
            Text(permissionErrorMessage ?? "")
        }
        .alert(settings.isDemoMode ? String(localized: "确定退出演示模式？") : String(localized: "确定解除设备配对？"), isPresented: $showUnpairAlert) {
            Button("取消", role: .cancel) {}
            Button(settings.isDemoMode ? String(localized: "退出演示") : String(localized: "解除配对"), role: .destructive) {
                UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                if settings.isDemoMode {
                    settings.unpair()
                    CacheManager.shared.clearCache()
                    DocumentCacheManager.shared.clearCache()
                    NotificationCenter.default.post(name: .deviceTokenRevoked, object: nil, userInfo: ["epoch": GatewayRuntimeState.shared.epoch])
                } else {
                    let hasRemaining = settings.unpairActiveProfile()
                    if !hasRemaining {
                        CacheManager.shared.clearCache()
                        DocumentCacheManager.shared.clearCache()
                        NotificationCenter.default.post(name: .deviceTokenRevoked, object: nil, userInfo: ["epoch": GatewayRuntimeState.shared.epoch])
                    }
                }
                dismiss()
            }
        } message: {
            if settings.isDemoMode {
                Text(String(localized: "将退出演示模式并回到欢迎页，演示数据会被清除。"))
            } else if GatewayProfileStore.shared.hasMultipleGateways,
                      let hostName = GatewayProfileStore.shared.activeProfile?.resolvedDisplayName {
                Text(String(localized: "解除与「\(hostName)」的配对将通知该网关清理此设备绑定，并自动切换至其他已配对主机。"))
            } else {
                Text(String(localized: "解除配对将通知网关清理此设备绑定，并清除本地访问令牌与网关配置。"))
            }
        }
        .alert("确定清空本地缓存？", isPresented: $showClearCacheAlert) {
            Button("取消", role: .cancel) {}
            Button("清空", role: .destructive) {
                CacheManager.shared.clearCache()
                DocumentCacheManager.shared.clearCache()
                RoamingDraftSyncManager.shared.clearUploadedImageCache()
                AppSettings.purgeTransientRenderingCaches(includeSessions: false)
                localCacheBytes = 0
                UIImpactFeedbackGenerator(style: .medium).impactOccurred()
            }
        } message: {
            Text("本地缓存的会话消息、方案及离线文档将被清理，下次访问时将从网关重新拉取。")
        }
        .sheet(isPresented: $showMcpSkillsSheet) {
            McpSkillsSheet()
        }
        .fullScreenCover(item: $webSheetURL) { item in
            SafariWebViewSheet(url: item.url) {
                webSheetURL = nil
            }
        }
        .sheet(isPresented: $showPrivacyPolicySheet) {
            PrivacyPolicySheet(onOpenWeb: { url in
                showPrivacyPolicySheet = false
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.35) {
                    webSheetURL = IdentifiableURL(url: url)
                }
            })
        }
        .sheet(isPresented: $showLicensesSheet) {
            OpenSourceLicensesSheet()
        }
        .sheet(isPresented: $showTipJarSheet) {
            TipJarSheet()
        }
    }

    private static func normalizeURLString(_ raw: String) -> String {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines).trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        guard !trimmed.isEmpty else { return "" }
        if !trimmed.lowercased().hasPrefix("http://") && !trimmed.lowercased().hasPrefix("https://") {
            return "http://" + trimmed
        }
        return trimmed
    }

    private func normalizeURLString(_ raw: String) -> String {
        Self.normalizeURLString(raw)
    }

    private func saveLanAddress() {
        let normalized = normalizeURLString(lanAddress)
        lanAddress = normalized
        initialLanAddress = normalized
        openedProfileId = GatewayProfileStore.shared.activeProfileId
        settings.setUserLanServerURL(normalized.isEmpty ? nil : normalized)
        settings.syncWidgetConfiguration(reloadWidget: false)
        connectionManager.invalidatePreferredEndpointForCurrentNetwork()
        scheduleProbeEndpoints()
    }

    private var cfAccessDisplayOrigin: String? {
        let normalized = normalizeURLString(customAddress)
        return CloudflareAccessAuth.displayOrigin(from: normalized)
    }

    private var cfAccessCanSave: Bool {
        CloudflareAccessAuth.sanitizeHeaderValue(cfAccessClientId) != nil
            && CloudflareAccessAuth.sanitizeHeaderValue(cfAccessClientSecret) != nil
    }

    private var isCFAccessDirty: Bool {
        let curId = CloudflareAccessAuth.sanitizeHeaderValue(cfAccessClientId) ?? ""
        let curSecret = CloudflareAccessAuth.sanitizeHeaderValue(cfAccessClientSecret) ?? ""
        let savedId = settings.cfAccessClientId ?? ""
        let savedSecret = settings.cfAccessClientSecret ?? ""
        return curId != savedId || curSecret != savedSecret
    }

    private func reloadCFAccessFields() {
        let savedId = settings.cfAccessClientId ?? ""
        let savedSecret = settings.cfAccessClientSecret ?? ""
        cfAccessClientId = savedId
        cfAccessClientSecret = savedSecret
        cfAccessHasSaved = !savedId.isEmpty && !savedSecret.isEmpty
        cfAccessSavedFeedback = false
    }

    private func saveCFAccessCredentials() {
        guard let cleanId = CloudflareAccessAuth.sanitizeHeaderValue(cfAccessClientId),
              let cleanSecret = CloudflareAccessAuth.sanitizeHeaderValue(cfAccessClientSecret) else {
            return
        }
        let normalized = normalizeURLString(customAddress)
        if !normalized.isEmpty {
            customAddress = normalized
            initialCustomAddress = normalized
            openedProfileId = GatewayProfileStore.shared.activeProfileId
            if settings.customServerURL != normalized {
                settings.customServerURL = normalized
            }
        }
        cfAccessClientId = cleanId
        cfAccessClientSecret = cleanSecret
        settings.saveCloudflareAccessCredentials(clientId: cleanId, clientSecret: cleanSecret)
        cfAccessHasSaved = settings.hasCloudflareAccessCredentials
        cfAccessSavedFeedback = true
        UINotificationFeedbackGenerator().notificationOccurred(.success)
        connectionManager.invalidatePreferredEndpointForCurrentNetwork()
        scheduleProbeEndpoints()
    }

    private func clearCFAccessCredentials() {
        settings.clearCloudflareAccessCredentials()
        cfAccessClientId = ""
        cfAccessClientSecret = ""
        cfAccessHasSaved = false
        cfAccessSavedFeedback = false
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        connectionManager.invalidatePreferredEndpointForCurrentNetwork()
        scheduleProbeEndpoints()
    }

    private func saveCustomAddress() {
        let normalized = normalizeURLString(customAddress)
        customAddress = normalized
        initialCustomAddress = normalized
        openedProfileId = GatewayProfileStore.shared.activeProfileId
        settings.customServerURL = normalized.isEmpty ? nil : normalized
        if CloudflareAccessAuth.isEligibleCustomOrigin(from: normalized),
           let cleanId = CloudflareAccessAuth.sanitizeHeaderValue(cfAccessClientId),
           let cleanSecret = CloudflareAccessAuth.sanitizeHeaderValue(cfAccessClientSecret),
           isCFAccessDirty {
            cfAccessClientId = cleanId
            cfAccessClientSecret = cleanSecret
            settings.saveCloudflareAccessCredentials(clientId: cleanId, clientSecret: cleanSecret)
            cfAccessHasSaved = settings.hasCloudflareAccessCredentials
            cfAccessSavedFeedback = true
        } else {
            settings.syncWidgetConfiguration(reloadWidget: false)
        }
        connectionManager.invalidatePreferredEndpointForCurrentNetwork()
        scheduleProbeEndpoints()
    }

    private func scheduleProbeEndpoints() {
        probeTask?.cancel()
        probeTask = Task {
            try? await Task.sleep(nanoseconds: 500_000_000)
            guard !Task.isCancelled else { return }
            await connectionManager.probeEndpoints(forceLanProbe: true, ignoreRememberedPreference: true)
        }
    }

    private func applyPermissionPreset(_ preset: String) {
        guard let url = settings.gatewayURL else {
            permissionPreset = confirmedPermissionPreset
            return
        }
        Task {
            do {
                let state = try await APIClient.shared.updatePermissionPreset(preset: preset, baseURL: url)
                settings.cachedPermissionPreset = state.effectiveMode
                confirmedPermissionPreset = state.effectiveMode
                permissionPreset = state.effectiveMode
                showPermissionSandboxLabels = state.showSandboxLabels
                NotificationCenter.default.post(name: .permissionPresetDidChange, object: state)
            } catch {
                permissionPreset = confirmedPermissionPreset
                permissionErrorMessage = error.localizedDescription
            }
        }
    }

    private var homeListSummary: String {
        let isDefault = settings.conversationGroupBy == .none
            && !settings.showHomeStatusFilterBar
            && !settings.showConversationBranchBadge
            && settings.cardIconWorkspaceFilterEnabled
            && settings.weeklyPaceCursorEnabled
            && !settings.showActiveHostAsHomeTitle
        return isDefault ? String(localized: "默认") : String(localized: "自定义")
    }

    private var userBubbleStyleMenuRow: some View {
        HStack(spacing: 12) {
            Text("消息气泡")
                .lineLimit(1)
                .layoutPriority(1)
            Spacer(minLength: 8)
            Menu {
                Picker("消息气泡", selection: $settings.userBubbleStyle) {
                    ForEach(UserBubbleStyle.allCases) { style in
                        Label {
                            Text(style.displayName)
                        } icon: {
                            Image(uiImage: style.menuSwatchImage(for: colorScheme))
                                .renderingMode(.original)
                        }
                        .tag(style)
                    }
                }
            } label: {
                HStack(spacing: 6) {
                    UserBubbleSwatchBadge(style: settings.userBubbleStyle)
                    Text(settings.userBubbleStyle.displayName)
                        .font(.subheadline.weight(.medium))
                        .foregroundStyle(.primary)
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)
                    Image(systemName: "chevron.up.chevron.down")
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(.secondary)
                }
                .padding(.vertical, 4)
                .contentShape(Rectangle())
            }
            .accessibilityIdentifier("mgy.userBubbleStyleMenu")
            .onChange(of: settings.userBubbleStyle) { _, _ in
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
            }
        }
    }

    private var chatInterfaceSummary: String {
        let otherCustomized = !settings.showToolExecutionDetails
            || !settings.showAlwaysContextMeter
            || settings.newChatLaunchpadEnabled
            || !settings.modelPickerQuotaEnabled
            || settings.modelPickerQuotaWeekly
        if otherCustomized {
            return String(localized: "自定义")
        }
        switch settings.taskAssistMode {
        case .topBar:
            return String(localized: "顶栏徽标")
        case .floatingPill:
            return String(localized: "悬浮胶囊")
        case .bottomBar:
            return String(localized: "底部任务栏")
        }
    }

    private var inputInteractionSummary: String {
        let isImmediate = settings.messageDeliveryStrategy == "immediate"
        let anyCustomized = settings.useFloatingComposer
            || settings.useGlassAttachmentPopover
            || settings.voiceDictationMode != .off
            || settings.enableVoiceMode
            || (!isImmediate && settings.managedQueueMergeEnabled)
            || settings.confirmBeforeStop
        return anyCustomized ? String(localized: "自定义") : String(localized: "默认")
    }

    private var notificationSoundSummary: String {
        let completeName = NotificationSoundOption.displayName(
            for: settings.notificationCompleteSound,
            in: NotificationSoundOption.completeOptions
        )
        let actionName = NotificationSoundOption.displayName(
            for: settings.notificationActionSound,
            in: NotificationSoundOption.actionOptions
        )
        let errorName = NotificationSoundOption.displayName(
            for: settings.notificationErrorSound,
            in: NotificationSoundOption.errorOptions
        )
        return "\(completeName) · \(actionName) · \(errorName)"
    }

    private var appShareURL: URL? {
        switch AppUILanguage.current {
        case .zhHans:
            return URL(string: "https://multigravity.app/zh.html")
        case .zhHant:
            return URL(string: "https://multigravity.app/zh-hant.html")
        case .ja:
            return URL(string: "https://multigravity.app/ja.html")
        case .en, .tr, .vi, .ko, .ptBR, .ru, .es, .de, .fr, .id, .th, .it, .pl, .ar, .uk, .he, .ms:
            return URL(string: "https://multigravity.app/")
        }
    }

    private var appShareMessage: String {
        String(localized: "推荐 Multigravity —— Google Antigravity 原生移动客户端，支持实时审批、任务进度与额度监控")
    }
}


extension SettingsSheet {
    fileprivate var favoriteModelFooter: String {
        let base: String
        if modelCatalog.catalog == nil {
            if modelCatalog.isLoading { return String(localized: "正在读取可用模型...") }
            if modelCatalog.loadFailed {
                base = String(localized: "暂时无法读取实时模型列表，可先从内置列表中选择模型；新会话默认使用首选模型，已有会话自动同步电脑端最新模型；短按模型胶囊切换首选与次选，长按可任选模型。")
            } else {
                base = String(localized: "新会话默认使用首选模型，已有会话自动同步电脑端最新模型；短按模型胶囊切换首选与次选，长按可任选模型。")
            }
        } else {
            base = String(localized: "新会话默认使用首选模型，已有会话自动同步电脑端最新模型；短按模型胶囊切换首选与次选，长按可任选模型。")
        }
        if !modelCatalog.orchestratorExecutorOptions.isEmpty {
            return base + "\n" + String(localized: "编排执行模型与电脑端 Antigravity 全局同步，若与当前编排模型相同将自动顺延。")
        }
        return base
    }

    private func providerSectionTitle(_ key: String) -> String {
        switch key {
        case "gemini": return "Gemini"
        case "claude": return "Claude"
        case "orchestrator": return "Orchestrator"
        default: return String(localized: "其他模型")
        }
    }

    /// 列表来自网关实时取到的全部可用模型（离线回退到内置列表），
    /// 顺序严格对齐模型胶囊上拉菜单：厂商分组 Gemini -> Claude -> Orchestrator -> Other，
    /// 同模型家族内按 低 -> 中 -> 高 -> 极高 从上到下排列。
    @ViewBuilder
    fileprivate func favoriteModelPicker(
        title: String,
        subtitle: String? = nil,
        selection: Binding<String>,
        onSelect: ((String) -> Void)? = nil
    ) -> some View {
        let grouped = modelCatalog.groupedPickerOptions
        let all = grouped.flatMap(\.items)
        let selectedID = selection.wrappedValue
        let selectedDisplayLabel: String = {
            if let opt = all.first(where: { $0.id == selectedID }) {
                return ModelDefaultsLogic.formatPickerLabel(name: opt.name, tag: opt.tag)
            }
            return modelCatalog.resolvedDisplayName(forID: selectedID)
        }()
        let missingSelectedLabel: String? = all.contains(where: { $0.id == selectedID })
            ? nil
            : modelCatalog.resolvedDisplayName(forID: selectedID)
        let sections: [FavoriteModelMenuSection] = grouped.map { group in
            FavoriteModelMenuSection(
                id: group.provider,
                title: providerSectionTitle(group.provider),
                items: group.items.map { option in
                    FavoriteModelMenuItem(
                        id: option.id,
                        label: ModelDefaultsLogic.formatPickerLabel(name: option.name, tag: option.tag)
                    )
                }
            )
        }
        let snapshot = FavoriteModelMenuSnapshot(
            selectedID: selectedID,
            missingSelectedLabel: missingSelectedLabel,
            sections: sections
        )

        FavoriteModelPickerRow(
            title: title,
            subtitle: subtitle,
            selectedDisplayLabel: selectedDisplayLabel,
            snapshot: snapshot,
            isDisabled: all.isEmpty,
            onMenuWillDisplay: {
                DiscoveryTooltipStore.shared.markFavoriteModelsSettingUsed()
            },
            onSelect: { chosenID in
                DiscoveryTooltipStore.shared.markFavoriteModelsSettingUsed()
                if let onSelect {
                    onSelect(chosenID)
                } else {
                    selection.wrappedValue = chosenID
                }
            }
        )
        .equatable()
    }

    @ViewBuilder
    fileprivate func orchestratorExecutorModelPicker() -> some View {
        let options = modelCatalog.orchestratorExecutorOptions
        let selectedID = modelCatalog.orchestratorExecutorModel
        let autoLabel = String(localized: "自动（默认）")
        let selectedDisplayLabel: String = {
            if selectedID.isEmpty {
                return autoLabel
            }
            if let opt = options.first(where: { $0.id == selectedID }) {
                return ModelDefaultsLogic.formatPickerLabel(name: opt.name, tag: opt.tag)
            }
            return modelCatalog.resolvedDisplayName(forID: selectedID)
        }()
        let missingSelectedLabel: String? = (selectedID.isEmpty || options.contains(where: { $0.id == selectedID }))
            ? nil
            : modelCatalog.resolvedDisplayName(forID: selectedID)

        let groupedSections: [FavoriteModelMenuSection] = {
            var res: [FavoriteModelMenuSection] = [
                FavoriteModelMenuSection(
                    id: "auto",
                    title: "",
                    items: [FavoriteModelMenuItem(id: "", label: autoLabel)]
                )
            ]
            var bucketOrder: [String] = []
            var buckets: [String: [ModelOption]] = [:]
            for opt in options {
                let kind = ModelDefaultsLogic.providerKind(forID: opt.id).rawValue
                let key = (opt.provider.isEmpty ? kind : opt.provider.lowercased())
                let groupKey = (key == "gemini" || key == "claude") ? key : "other"
                if buckets[groupKey] == nil {
                    bucketOrder.append(groupKey)
                    buckets[groupKey] = []
                }
                buckets[groupKey]?.append(opt)
            }
            for key in bucketOrder {
                guard let items = buckets[key], !items.isEmpty else { continue }
                res.append(
                    FavoriteModelMenuSection(
                        id: key,
                        title: providerSectionTitle(key),
                        items: items.map { opt in
                            FavoriteModelMenuItem(
                                id: opt.id,
                                label: ModelDefaultsLogic.formatPickerLabel(name: opt.name, tag: opt.tag)
                            )
                        }
                    )
                )
            }
            return res
        }()

        let snapshot = FavoriteModelMenuSnapshot(
            selectedID: selectedID,
            missingSelectedLabel: missingSelectedLabel,
            sections: groupedSections
        )

        FavoriteModelPickerRow(
            title: String(localized: "编排执行模型"),
            subtitle: nil,
            selectedDisplayLabel: selectedDisplayLabel,
            snapshot: snapshot,
            isDisabled: options.isEmpty,
            onMenuWillDisplay: nil,
            onSelect: { chosenID in
                modelCatalog.saveOrchestratorExecutorModel(chosenID, baseURL: settings.serverURL)
            }
        )
        .equatable()
    }
}


extension SettingsSheet {
    @ViewBuilder
    fileprivate var settingsSearchResultsSection: some View {
        let q = settingsSearchQuery.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let entries: [(id: String, title: String, keywords: String)] = {
            var list: [(id: String, title: String, keywords: String)] = [
                ("userBubbleStyle", String(localized: "消息气泡"), "message bubble color style indigo gray blue iceblue sage teal warm appearance 消息 气泡 配色 颜色 经典靛蓝 柔和灰 沉稳蓝 雾蓝灰 松雾绿 深松石 暖沙纸 外观"),
                ("fontSize", String(localized: "字号缩放"), "font size text scale zoom slider preview 90 95 100 105 110 115 120 125 130 150 175 字号 字体 缩放 滑块 预览 大小"),
                ("homeList", String(localized: "首页界面"), "home interface home list title quota group workspace folder status filter git branch pace cursor host aggregate project icon archived 首页 界面 列表 标题 配额 分组 工作区 状态 筛选 分支 标签 配额条 匀速 刻度 主机名 项目聚合 聚合 卡片 图标 已归档"),
                ("homeBottomBar", String(localized: "首页底栏"), "home bottom bar dock toolbar search new chat plugin skill archived automation task mcp notification host custom entrypoint global 首页 底栏 底部菜单 搜索框 新建对话 插件 技能 已归档 定时 任务 通知中心 主机 自定义 入口"),
                ("chatInterface", String(localized: "对话界面"), "chat interface task assist overview hub top bar badge floating pill bottom bar tool details context meter launchpad model picker quota window 对话 界面 任务辅助 顶栏徽标 悬浮胶囊 概览 浮层 底部任务栏 工具 详情 上下文 胶囊 启动台 模型 余量 窗口"),
                ("inputInteraction", String(localized: "输入与交互"), "input interaction floating composer glass attachment popover voice call voice name dictation queue merge confirm stop 输入 交互 悬浮输入框 气泡 附件 语音 通话 音色 听写 队列 合并 停止 二次确认"),
                ("perm", String(localized: "Agent 权限模式"), "permission permission chip preset request review auto turbo sandbox 权限 权限胶囊 审批 沙箱 全自动"),
                ("mcp", String(localized: "MCP 工具与技能看板"), "mcp skills plugins automations 技能 插件 定时任务"),
                ("ai", String(localized: "AI 辅助与生命周期 Hooks"), "ai assist hooks prompt rehydrate engine api key 钩子 回灌 提示词 智能辅助 推理引擎"),
                ("liveActivity", String(localized: "灵动岛与实时活动"), "live activity dynamic island lock screen stop approve button summary 灵动岛 实时活动 锁屏 停止 审批 按钮 标题 摘要"),
                ("alerts", String(localized: "提醒内容"), ExternalPushChannelType.isSimplifiedChineseLocale
                    ? "notification alert push approval error fail bark feishu dingtalk webhook 通知 提醒 推送 审批 提问 失败 错误 异常 外部推送 飞书 钉钉"
                    : "notification alert push approval error fail telegram discord slack webhook 通知 提醒 推送 审批 提问 失败 错误 异常 外部推送"),
                ("sounds", String(localized: "通知提示音"), "sound ringtone audio 提示音 声音 铃声"),
                ("network", String(localized: "网络连接与诊断"), "network lan custom url probe diagnostics 网络 诊断 局域网 测速"),
                ("files", String(localized: "文件与存储"), "files storage cache preview download 文件 存储 缓存 预览 下载"),
                ("tips", String(localized: "功能速查与手势指南"), "tips gestures guide help 手势 技巧 指南"),
            ]
            if settings.isPaired && !settings.isDemoMode &&
                (UIDevice.current.userInterfaceIdiom == .pad || horizontalSizeClass == .regular || settings.tabletDesktopWorkbenchEnabled) {
                list.insert(
                    ("desktopWorkbench", String(localized: "桌面工作台视图"), "desktop workbench tablet ipad webview native 桌面 工作台 平板 视图 原生"),
                    at: 0
                )
            }
            if aiAssist.shouldShowSmartTranslation {
                list.insert(
                    ("translate", String(localized: "智能翻译"), "smart translation translate title outline status step swarm voice logs 翻译 智能翻译 标题 导轨 状态 步骤 蜂群 通话摘要 日志 诊断"),
                    at: 6
                )
            }
            if NavigationPopWorkaround.isPhoneDuoHardware {
                list.append(
                    ("duoPushTap", String(localized: "点击推送通知时"), "notification center push tap behavior duo open session directly 通知中心 点击 推送 跳转 行为")
                )
            }
            return list.filter { entry in
                entry.title.lowercased().contains(q) || entry.keywords.lowercased().contains(q)
            }
        }()
        Section(header: Text("搜索结果")) {
            if entries.isEmpty {
                Text("未找到匹配的快捷设置项")
                    .font(.subheadline)
                    .foregroundColor(.secondary)
            } else {
                ForEach(entries, id: \.id) { item in
                    switch item.id {
                    case "desktopWorkbench":
                        Toggle(isOn: $settings.tabletDesktopWorkbenchEnabled) {
                            Text("桌面工作台视图")
                                .font(.body)
                        }
                        .onChange(of: settings.tabletDesktopWorkbenchEnabled) { _, _ in
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        }
                    case "userBubbleStyle":
                        userBubbleStyleMenuRow
                    case "fontSize":
                        NavigationLink(item.title) {
                            FontSizeSettingsView()
                        }
                    case "homeList":
                        NavigationLink(item.title) {
                            HomeListSettingsView()
                        }
                    case "homeBottomBar":
                        if #available(iOS 26.0, *) {
                            NavigationLink(item.title) {
                                HomeBottomBarSettingsView()
                            }
                        }
                    case "chatInterface":
                        NavigationLink(item.title) {
                            ChatInterfaceSettingsView()
                        }
                    case "inputInteraction":
                        NavigationLink(item.title) {
                            InputInteractionSettingsView()
                        }
                    case "perm":
                        NavigationLink(item.title) {
                            AgentPermissionSettingsView(
                                confirmedPermissionPreset: $confirmedPermissionPreset,
                                showSandboxLabels: showPermissionSandboxLabels,
                                onApplyPreset: { applyPermissionPreset($0) }
                            )
                        }
                    case "mcp":
                        Button(item.title) { showMcpSkillsSheet = true }
                            .foregroundColor(.primary)
                    case "liveActivity":
                        NavigationLink(item.title) {
                            LiveActivitySettingsView()
                        }
                    case "alerts":
                        NavigationLink(item.title) {
                            NotificationAlertsSettingsView()
                        }
                    case "sounds":
                        NavigationLink(item.title) {
                            NotificationSoundSettingsView()
                        }
                    case "duoPushTap":
                        Picker(item.title, selection: $settings.duoNotificationTapBehavior) {
                            ForEach(DuoNotificationTapBehavior.allCases, id: \.self) { option in
                                Text(option.localizedTitle).tag(option)
                            }
                        }
                        .onChange(of: settings.duoNotificationTapBehavior) { _, _ in
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        }
                    case "network":
                        NavigationLink(item.title) {
                            NetworkDiagnosticsSettingsView(
                                linkMonitor: linkMonitor,
                                onUpstreamLaunched: onUpstreamLaunched
                            )
                        }
                    case "files":
                        NavigationLink(item.title) {
                            FilesAndStorageSettingsView(
                                maxPreviewMB: $maxPreviewMB,
                                maxDownloadMB: $maxDownloadMB,
                                maxUploadMB: $maxUploadMB,
                                localCacheBytes: $localCacheBytes
                            )
                        }
                    case "tips":
                        NavigationLink(item.title) {
                            TipsAndGesturesGuideView()
                        }
                    case "translate":
                        NavigationLink(item.title) {
                            SmartTranslationSettingsView()
                        }
                    default:
                        NavigationLink(item.title) {
                            AIAssistSettingsView()
                        }
                    }
                }
            }
        }
    }
}
