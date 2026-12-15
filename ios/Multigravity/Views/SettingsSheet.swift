import ActivityKit
import AVFoundation
import SwiftUI
import UIKit
import UserNotifications

public enum SettingsInitialDestination: Hashable, Sendable {
    case hostUpdates(profileId: String? = nil)
}

public struct SettingsSheet: View {
    @Environment(\.dismiss) private var dismiss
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
    @State private var openedProfileId: String? = nil
    @State private var modelCatalog = ModelCatalogStore.shared
    @State private var showMcpSkillsSheet: Bool = false
    @State private var webSheetURL: IdentifiableURL? = nil
    @State private var showPrivacyPolicySheet: Bool = false
    @State private var showLicensesSheet: Bool = false
    @State private var desktopUpdateStatus: DesktopUpdateStatus? = nil
    @State private var gatewayUpdateStatus: GatewaySelfUpdateStatus? = nil
    @State private var permissionPreset: String = AppSettings.shared.cachedPermissionPreset
    @State private var confirmedPermissionPreset: String = AppSettings.shared.cachedPermissionPreset
    @State private var showAutoPermissionConfirm: Bool = false
    @State private var permissionErrorMessage: String? = nil
    @State private var probeTask: Task<Void, Never>? = nil
    @State private var maxPreviewMB: Int = 20
    @State private var maxDownloadMB: Int = 0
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
                            PairedHostsSettingsView(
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
                        Button {
                            if let url = URL(string: UIApplication.openSettingsURLString) {
                                UIApplication.shared.open(url)
                            }
                        } label: {
                            HStack {
                                Text("推送通知")
                                    .foregroundColor(.primary)
                                Spacer()
                                Text("前往系统设置开启")
                                    .font(.subheadline)
                                    .foregroundColor(.indigo)
                            }
                        }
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
                }
                
                // MARK: - 5. 外观与界面
                Section(
                    header: Text("外观与界面"),
                    footer: Text("调整外观模式与字号缩放，并按首页界面、对话界面与输入交互分别自定义体验。")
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

                    Picker("字号缩放", selection: $settings.fontSizeScale) {
                        ForEach(AppSettings.FontSizeScale.allCases) { scale in
                            Text(scale.displayName).tag(scale)
                        }
                    }
                    .pickerStyle(.menu)
                    .onChange(of: settings.fontSizeScale) { _, _ in
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    }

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
                    footer: Text("管理附件预览/下载体积限额与本地滚动缓存策略。")
                ) {
                    NavigationLink {
                        FilesAndStorageSettingsView(
                            maxPreviewMB: $maxPreviewMB,
                            maxDownloadMB: $maxDownloadMB,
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
                        NavigationLink(value: SettingsInitialDestination.hostUpdates(profileId: gatewayStore.activeProfileId)) {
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
                            Image(systemName: "arrow.up.right.square")
                                .font(.caption)
                                .foregroundColor(.secondary)
                        }
                    }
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
                            Image(systemName: "arrow.up.right.square")
                                .font(.caption)
                                .foregroundColor(.secondary)
                        }
                    }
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
                    let resolvedProfileId = requestedProfileId ?? openedProfileId ?? gatewayStore.activeProfileId
                    let matchesLoadedCache = (resolvedProfileId == nil || resolvedProfileId == openedProfileId)
                    DesktopUpdateSheet(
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
            }
        }
        .presentationDragIndicator(.visible)
        .onAppear {
            if !hasAppliedInitialDestination, let dest = initialDestination {
                hasAppliedInitialDestination = true
                if settings.isPaired && !settings.isDemoMode {
                    navPath.append(dest)
                }
            }
            openedProfileId = GatewayProfileStore.shared.activeProfileId
            let curLan = settings.lanServerURL ?? ""
            let curCustom = settings.customServerURL ?? ""
            lanAddress = curLan
            customAddress = curCustom
            initialLanAddress = normalizeURLString(curLan)
            initialCustomAddress = normalizeURLString(curCustom)
            reloadCFAccessFields()
            if !settings.isDemoMode {
                Task { await tipJar.loadProductsIfNeeded() }
            }
            let normCached = PermissionStateResponse.canonicalMode(from: settings.cachedPermissionPreset)
            permissionPreset = normCached
            confirmedPermissionPreset = normCached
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
            let normCustom = normalizeURLString(customAddress)
            if normCustom != initialCustomAddress && normCustom != (settings.customServerURL ?? "") {
                settings.customServerURL = normCustom.isEmpty ? nil : normCustom
            }
            let normLan = normalizeURLString(lanAddress)
            if normLan != initialLanAddress && normLan != (settings.lanServerURL ?? "") {
                settings.lanServerURL = normLan.isEmpty ? nil : normLan
            }
        }
        .task {
            DiagnosticLogStore.shared.setCurrentScreen("Settings")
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
            Task {
                await pushManager.refreshAuthorizationStatus()
            }
        }
        .onReceive(NotificationCenter.default.publisher(for: .permissionPresetDidChange)) { notif in
            if let state = notif.object as? PermissionStateResponse {
                settings.cachedPermissionPreset = state.effectiveMode
                confirmedPermissionPreset = state.effectiveMode
                permissionPreset = state.effectiveMode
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
        .sheet(item: $webSheetURL) { item in
            SafariWebViewSheet(url: item.url)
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

    private func normalizeURLString(_ raw: String) -> String {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines).trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        guard !trimmed.isEmpty else { return "" }
        if !trimmed.lowercased().hasPrefix("http://") && !trimmed.lowercased().hasPrefix("https://") {
            return "http://" + trimmed
        }
        return trimmed
    }

    private func saveLanAddress() {
        let normalized = normalizeURLString(lanAddress)
        lanAddress = normalized
        initialLanAddress = normalized
        openedProfileId = GatewayProfileStore.shared.activeProfileId
        settings.lanServerURL = normalized.isEmpty ? nil : normalized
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
        scheduleProbeEndpoints()
    }

    private func clearCFAccessCredentials() {
        settings.clearCloudflareAccessCredentials()
        cfAccessClientId = ""
        cfAccessClientSecret = ""
        cfAccessHasSaved = false
        cfAccessSavedFeedback = false
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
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
        scheduleProbeEndpoints()
    }

    private func scheduleProbeEndpoints() {
        probeTask?.cancel()
        probeTask = Task {
            try? await Task.sleep(nanoseconds: 500_000_000)
            guard !Task.isCancelled else { return }
            await connectionManager.probeEndpoints(forceLanProbe: true)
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
            && settings.weeklyPaceCursorEnabled
            && !(gatewayStore.profiles.count > 1 && settings.showActiveHostAsHomeTitle)
        return isDefault ? String(localized: "默认") : String(localized: "自定义")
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
            || settings.showInputBarPermissionChip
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

// MARK: - 网络连接与诊断二级页

private struct NetworkStatusSummary: Equatable {
    let dotColor: Color
    let text: String
    let textColor: Color
}

private struct NetworkStatusSummaryRowContent: View, Equatable {
    let summary: NetworkStatusSummary

    var body: some View {
        HStack(spacing: 8) {
            Text("连接状态")
                .lineLimit(1)
                .layoutPriority(1)
            Spacer(minLength: 8)
            HStack(spacing: 6) {
                Circle()
                    .fill(summary.dotColor)
                    .frame(width: 8, height: 8)
                Text(summary.text)
                    .font(.subheadline)
                    .foregroundColor(summary.textColor)
                    .lineLimit(1)
                    .minimumScaleFactor(0.85)
            }
        }
    }
}

private struct NetworkStatusEntryRow: View {
    let settings: AppSettings
    let connectionManager: ConnectionManager
    let linkMonitor: ConversationEventsClient?

    var body: some View {
        let dates = nextTransitionDates()
        TimelineView(.explicit(dates)) { context in
            NetworkStatusSummaryRowContent(summary: resolvedSummary(at: context.date))
                .equatable()
        }
    }

    /// 仅在连接状态可能发生离散跃迁的时间点唤醒刷新（10s 连接宽限 / 12s 不稳 / 30s 断连），
    /// 避免 Form 内每 1 秒无效刷新连带重置打开中的菜单滚动位置。
    /// 注意：必须以当前时间 `now` 作为首项锚点，否则 `TimelineView(.explicit)` 在所有日期
    /// 均晚于当前时间时会直接拿第一个未来阈值（如 `lastBeatAt + 12.1s`）作为 `context.date`
    /// 渲染当下画面，导致正常连接被误判为「连接不稳」。
    private func nextTransitionDates() -> [Date] {
        guard !settings.isDemoMode, settings.isPaired,
              let monitor = linkMonitor, monitor.isStarted else {
            return []
        }
        let now = Date()
        var dates: [Date] = [now]
        if !monitor.isConnected {
            if let started = monitor.startedAt {
                let deadline = started.addingTimeInterval(LinkHealthState.connectingGrace + 0.1)
                if deadline > now {
                    dates.append(deadline)
                }
            }
        } else if monitor.supportsBeat, let last = monitor.lastBeatAt {
            let warn = last.addingTimeInterval(LinkHealthState.attentionAfter + 0.1)
            let drop = last.addingTimeInterval(LinkHealthState.disconnectedAfter + 0.1)
            if warn > now { dates.append(warn) }
            if drop > now { dates.append(drop) }
        }
        return dates
    }

    private func resolvedSummary(at now: Date) -> NetworkStatusSummary {
        if settings.isDemoMode {
            return NetworkStatusSummary(dotColor: .green, text: String(localized: "演示模式"), textColor: .secondary)
        }
        guard settings.isPaired else {
            return NetworkStatusSummary(dotColor: .gray, text: String(localized: "未配对"), textColor: .secondary)
        }

        let activeURL = settings.serverURL
        let route = activeURL.map {
            AppSettings.classifyRoute(
                url: $0,
                lanURL: settings.lanServerURL,
                customURL: settings.customServerURL
            )
        }
        let activeStatus = connectionManager.endpointStatus(for: activeURL?.absoluteString)
        let latencySuffix: String = {
            guard let st = activeStatus, st.isReachable, st.latencyMs > 0 else { return "" }
            return " · \(max(1, Int(st.latencyMs.rounded())))ms"
        }()

        if let monitor = linkMonitor {
            let state = monitor.linkState(at: now)
            switch state {
            case .connected:
                let base = route?.shortLabel ?? String(localized: "已连接电脑")
                return NetworkStatusSummary(dotColor: .green, text: "\(base)\(latencySuffix)", textColor: .secondary)
            case .attention:
                if monitor.desktopState == "down" {
                    return NetworkStatusSummary(dotColor: .orange, text: String(localized: "电脑端未就绪"), textColor: .orange)
                }
                if !monitor.isConnected {
                    return NetworkStatusSummary(dotColor: .orange, text: String(localized: "重连中"), textColor: .orange)
                }
                return NetworkStatusSummary(dotColor: .orange, text: String(localized: "连接不稳"), textColor: .orange)
            case .disconnected:
                return NetworkStatusSummary(dotColor: .red, text: String(localized: "未连接"), textColor: .red)
            case .unknown:
                if connectionManager.isProbing {
                    return NetworkStatusSummary(dotColor: .gray, text: String(localized: "测速中..."), textColor: .secondary)
                }
                if let st = activeStatus, st.isReachable, let route {
                    return NetworkStatusSummary(dotColor: .green, text: "\(route.shortLabel)\(latencySuffix)", textColor: .secondary)
                }
                return NetworkStatusSummary(dotColor: .gray, text: String(localized: "连接中"), textColor: .secondary)
            }
        }

        if connectionManager.isProbing {
            return NetworkStatusSummary(dotColor: .gray, text: String(localized: "测速中..."), textColor: .secondary)
        }
        if let st = activeStatus {
            if st.isReachable {
                let base = route?.shortLabel ?? String(localized: "已连接电脑")
                return NetworkStatusSummary(dotColor: .green, text: "\(base)\(latencySuffix)", textColor: .secondary)
            }
            return NetworkStatusSummary(dotColor: .red, text: String(localized: "未连接"), textColor: .red)
        }
        return NetworkStatusSummary(dotColor: .gray, text: route?.shortLabel ?? String(localized: "连接中"), textColor: .secondary)
    }
}

private struct NetworkCandidateRowModel: Identifiable {
    let id: String
    let title: String
    let urlString: String
    let hostDisplay: String
    let isActive: Bool
    let isLanOnly: Bool
}

private struct NetworkDiagnosticsSettingsView: View {
    @Environment(\.openURL) private var openURL
    @State private var settings = AppSettings.shared
    @State private var connectionManager = ConnectionManager.shared
    let linkMonitor: ConversationEventsClient?
    var onUpstreamLaunched: (() -> Void)? = nil

    @State private var isReconnecting = false
    @State private var isRunningDiagnostic = false
    @State private var isCopyingDiagnostic = false
    @State private var diagnosticHops: [DiagnosticHopResult] = []
    @State private var copiedDiagnostic = false
    @State private var copiedFixedWebURL = false
    @State private var fixedWebCopyTask: Task<Void, Never>?
    @State private var canLaunchUpstream = false
    @State private var launchTarget: String? = nil
    @State private var isLaunchingUpstream = false
    @State private var launchStatusText: String? = nil
    @State private var launchErrorText: String? = nil
    @State private var launchTask: Task<Void, Never>?
    @State private var launchProbeTick = 0
    @State private var nowDate = Date()

    private static func normalizedKey(_ raw: String?) -> String? {
        guard let trimmed = raw?
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .trimmingCharacters(in: CharacterSet(charactersIn: "/"))
            .lowercased(),
              !trimmed.isEmpty else {
            return nil
        }
        return trimmed
    }

    private func beatAgeText(_ date: Date?, now: Date) -> String {
        guard let date else { return "—" }
        let seconds = max(0, Int(now.timeIntervalSince(date)))
        return seconds < 2 ? String(localized: "刚刚") : String(localized: "\(seconds) 秒前", locale: AppUILanguage.westernDigitLocale)
    }

    private var deviceNetworkText: String {
        if !connectionManager.isConnectedToNetwork {
            return String(localized: "无网络连接")
        }
        if connectionManager.isWifi {
            return connectionManager.isVpnActive ? "Wi-Fi (VPN)" : "Wi-Fi"
        }
        if connectionManager.isCellular {
            return connectionManager.isVpnActive
                ? String(localized: "蜂窝网络 (VPN)")
                : String(localized: "蜂窝网络")
        }
        if connectionManager.isVpnActive {
            return "VPN"
        }
        return String(localized: "已联网")
    }

    private func desktopStatusPresentation(desktopState: String?) -> (text: String, color: Color) {
        switch desktopState {
        case "ok":
            return (String(localized: "已就绪"), .green)
        case "down":
            return (String(localized: "未就绪（请确认桌面端已打开）"), .orange)
        default:
            return (String(localized: "未知"), .secondary)
        }
    }

    private func candidateRoutes(activeURL: URL?) -> [NetworkCandidateRowModel] {
        let activeKey = Self.normalizedKey(activeURL?.absoluteString)
        var seen = Set<String>()
        var items: [NetworkCandidateRowModel] = []

        func appendCandidate(idPrefix: String, title: String, raw: String?) {
            guard let rawTrimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines),
                  !rawTrimmed.isEmpty,
                  let normalizedURL = AppSettings.normalize(raw: rawTrimmed) else {
                return
            }
            let normalizedStr = normalizedURL.absoluteString.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
            guard let key = Self.normalizedKey(normalizedStr), seen.insert(key).inserted else {
                return
            }
            let desc = AppSettings.classifyRoute(
                url: normalizedURL,
                lanURL: settings.lanServerURL,
                customURL: settings.customServerURL
            )
            items.append(
                NetworkCandidateRowModel(
                    id: "\(idPrefix):\(key)",
                    title: title,
                    urlString: normalizedStr,
                    hostDisplay: desc.hostDisplay,
                    isActive: activeKey != nil && activeKey == key,
                    isLanOnly: NetworkTransport.isLanOnlyHost(normalizedStr)
                )
            )
        }

        appendCandidate(idPrefix: "lan", title: String(localized: "局域网"), raw: settings.lanServerURL)
        appendCandidate(idPrefix: "custom", title: String(localized: "自定义"), raw: settings.customServerURL)
        let cloudRaw = settings.primaryCloudURL ?? settings.relayServerURL
        appendCandidate(idPrefix: "cloud", title: String(localized: "云端中继"), raw: cloudRaw)
        if let activeURL {
            appendCandidate(idPrefix: "active", title: String(localized: "当前网关"), raw: activeURL.absoluteString)
        } else if items.isEmpty {
            appendCandidate(idPrefix: "raw", title: String(localized: "默认网关"), raw: settings.rawServerURL)
        }
        return items
    }

    private func candidateStatusBadge(
        for item: NetworkCandidateRowModel,
        strictlyAvoidLan: Bool,
        activeIsReachableLan: Bool
    ) -> (text: String, color: Color) {
        if strictlyAvoidLan && item.isLanOnly && !connectionManager.isVerifiedLanEndpoint(item.urlString) {
            return (String(localized: "蜂窝已跳过"), .secondary)
        }
        if let status = connectionManager.endpointStatus(for: item.urlString) {
            if status.isReachable {
                let ms = max(1, Int(status.latencyMs.rounded()))
                if item.isActive {
                    return ("\(ms) ms", .green)
                }
                return (String(localized: "备用 · \(ms) ms", locale: AppUILanguage.westernDigitLocale), .secondary)
            }
            let detail: String
            let mismatchLabel = String(localized: "网关身份不匹配")
            let cfAccessLabel = String(localized: "Cloudflare Access 鉴权失败")
            if let err = status.errorMessage, err.hasPrefix("HTTP ") || err == mismatchLabel || err == cfAccessLabel {
                detail = err
            } else {
                detail = String(localized: "不可达")
            }
            return (detail, item.isActive ? .red : .orange)
        }
        if connectionManager.isProbing {
            return (String(localized: "测速中..."), .secondary)
        }
        if !item.isActive && activeIsReachableLan {
            return (String(localized: "待命"), .secondary)
        }
        return (item.isActive ? String(localized: "待测速") : String(localized: "备用"), .secondary)
    }

    var body: some View {
        Form {
            if settings.isDemoMode {
                Section(
                    header: Text("当前连接"),
                    footer: Text("当前为演示模式，所有会话与心跳状态均为本地模拟，未连接真实电脑网关。")
                ) {
                    HStack(spacing: 8) {
                        Circle().fill(Color.green).frame(width: 9, height: 9)
                        Text("演示模式")
                            .font(.system(size: 15, weight: .semibold))
                        Spacer()
                        Text("本地模拟")
                            .font(.subheadline)
                            .foregroundColor(.secondary)
                    }
                }
            } else if !settings.isPaired {
                Section(
                    header: Text("当前连接"),
                    footer: Text("请先完成与电脑端网关的扫码或手动配对。")
                ) {
                    HStack(spacing: 8) {
                        Circle().fill(Color.gray).frame(width: 9, height: 9)
                        Text("未配对")
                            .font(.system(size: 15, weight: .semibold))
                    }
                }
            } else {
                let activeURL = settings.serverURL
                let route = activeURL.map {
                    AppSettings.classifyRoute(
                        url: $0,
                        lanURL: settings.lanServerURL,
                        customURL: settings.customServerURL
                    )
                }
                let activeStatus = connectionManager.endpointStatus(for: activeURL?.absoluteString)
                let strictlyAvoidLanNow = connectionManager.strictlyAvoidLan
                let activeIsReachableLan = (route?.kind == .lan) && (activeStatus?.isReachable == true)
                let linkState: LinkHealthState = {
                    if let monitor = linkMonitor {
                        return monitor.linkState(at: nowDate)
                    }
                    if let st = activeStatus {
                        return st.isReachable ? .connected : .disconnected
                    }
                    return .unknown
                }()
                let desktop = desktopStatusPresentation(desktopState: linkMonitor?.desktopState)

                Section(
                    header: Text("当前连接"),
                    footer: Text("每 5 秒同步一次网关心跳；切换 Wi-Fi 与蜂窝网络时会自动重新选举最优链路。")
                ) {
                    HStack(spacing: 8) {
                        Circle()
                            .fill(linkState.dotColor)
                            .frame(width: 9, height: 9)
                        Text(linkState.title)
                            .font(.system(size: 15, weight: .semibold))
                        Spacer()
                        if isReconnecting || connectionManager.isProbing {
                            ProgressView()
                                .controlSize(.small)
                        }
                    }

                    if let route {
                        HStack(spacing: 8) {
                            Text("当前链路")
                                .layoutPriority(1)
                            Spacer(minLength: 8)
                            Text(route.shortLabel)
                                .font(.subheadline)
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                        }

                        HStack(spacing: 8) {
                            Text("目标地址")
                                .layoutPriority(1)
                            Spacer(minLength: 8)
                            Text(route.hostDisplay)
                                .font(.system(size: 13, design: .monospaced))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .truncationMode(.middle)
                                .environment(\.layoutDirection, .leftToRight)
                        }

                        HStack(spacing: 8) {
                            Text("传输安全")
                                .layoutPriority(1)
                            Spacer(minLength: 8)
                            Text(route.securityLabel)
                                .font(.subheadline)
                                .foregroundColor(route.isE2EEActive ? .green : .secondary)
                                .lineLimit(1)
                        }
                    }

                    HStack(spacing: 8) {
                        Text("本机网络")
                            .layoutPriority(1)
                        Spacer(minLength: 8)
                        Text(deviceNetworkText)
                            .font(.subheadline)
                            .foregroundColor(connectionManager.isConnectedToNetwork ? .secondary : .red)
                    }

                    if let monitor = linkMonitor {
                        HStack(spacing: 8) {
                            Text("最近心跳")
                                .layoutPriority(1)
                            Spacer(minLength: 8)
                            Text(beatAgeText(monitor.lastBeatAt, now: nowDate))
                                .font(.subheadline)
                                .monospacedDigit()
                                .foregroundColor(.secondary)
                        }

                        HStack(spacing: 8) {
                            Text("电脑端状态")
                                .layoutPriority(1)
                            Spacer(minLength: 8)
                            Text(desktop.text)
                                .font(.subheadline)
                                .foregroundColor(desktop.color)
                                .multilineTextAlignment(.trailing)
                        }
                    }

                    if let st = activeStatus, st.isReachable, st.latencyMs > 0 {
                        HStack(spacing: 8) {
                            Text("探活延迟")
                                .layoutPriority(1)
                            Spacer(minLength: 8)
                            Text("\(max(1, Int(st.latencyMs.rounded()))) ms")
                                .font(.system(size: 13, design: .monospaced))
                                .monospacedDigit()
                                .foregroundColor(.secondary)
                        }
                    }

                    if linkMonitor?.desktopState != "ok" && (canLaunchUpstream || isLaunchingUpstream) {
                        let launchLabel: String = {
                            if isLaunchingUpstream {
                                return launchStatusText
                                    ?? (launchTarget == "cli"
                                        ? String(localized: "正在唤醒电脑端 Antigravity CLI...")
                                        : String(localized: "正在启动电脑端 Antigravity..."))
                            }
                            return launchTarget == "cli"
                                ? String(localized: "启动电脑端 Antigravity CLI")
                                : String(localized: "启动电脑端 Antigravity")
                        }()
                        Button {
                            triggerLaunchUpstream()
                        } label: {
                            HStack(spacing: 6) {
                                Spacer()
                                if isLaunchingUpstream {
                                    ProgressView()
                                        .controlSize(.small)
                                    Text(launchLabel)
                                        .foregroundColor(.secondary)
                                        .lineLimit(1)
                                } else {
                                    Image(systemName: "play.fill")
                                        .font(.system(size: 12.5, weight: .semibold))
                                    Text(launchLabel)
                                        .fontWeight(.semibold)
                                        .lineLimit(1)
                                }
                                Spacer()
                            }
                            .foregroundColor(.indigo)
                        }
                        .disabled(isLaunchingUpstream)

                        if let err = launchErrorText, !err.isEmpty {
                            HStack(alignment: .top, spacing: 8) {
                                Image(systemName: "exclamationmark.triangle.fill")
                                    .font(.system(size: 13))
                                    .foregroundColor(.orange)
                                    .padding(.top, 2)
                                Text(err)
                                    .font(.system(size: 12.5))
                                    .foregroundColor(.primary)
                                    .fixedSize(horizontal: false, vertical: true)
                            }
                            .padding(.vertical, 2)
                        }
                    }

                    Button {
                        triggerReconnectAndProbe()
                    } label: {
                        HStack(spacing: 6) {
                            Spacer()
                            if isReconnecting {
                                ProgressView()
                                    .controlSize(.small)
                                Text("测速重连中...")
                                    .foregroundColor(.secondary)
                            } else {
                                Image(systemName: "arrow.clockwise")
                                    .font(.system(size: 13.5, weight: .semibold))
                                Text("重新测速并重连")
                                    .fontWeight(.medium)
                            }
                            Spacer()
                        }
                        .foregroundColor(.indigo)
                    }
                    .disabled(isReconnecting)
                }

                let fixedWebLink = AppSettings.resolveFixedWebAccessLink(
                    primaryCloudURL: settings.primaryCloudURL,
                    relayURL: settings.relayServerURL,
                    customURL: settings.customServerURL,
                    lanURL: settings.lanServerURL,
                    activeURL: activeURL?.absoluteString,
                    rawURL: settings.rawServerURL
                )
                if let fixedWebLink {
                    Section(
                        header: Text("网页工作台与 PWA"),
                        footer: Text(
                            fixedWebLink.isPermanentPortal
                                ? String(localized: "固定专属公网入口，切换中继节点免重配；电脑浏览器打开进入桌面工作台，手机或平板浏览器打开进入 PWA。")
                                : String(localized: "使用此地址可在电脑浏览器打开桌面工作台，或在手机或平板浏览器打开 PWA。")
                        )
                    ) {
                        VStack(alignment: .leading, spacing: 4) {
                            HStack(spacing: 6) {
                                Image(systemName: "globe")
                                    .font(.system(size: 13.5, weight: .semibold))
                                    .foregroundColor(.indigo)
                                Text("固定访问链接")
                                    .font(.system(size: 15, weight: .medium))
                            }
                            Text(fixedWebLink.urlString)
                                .font(.system(size: 13, design: .monospaced))
                                .foregroundColor(.secondary)
                                .lineLimit(2)
                                .textSelection(.enabled)
                                .environment(\.layoutDirection, .leftToRight)
                        }
                        .padding(.vertical, 2)

                        HStack(spacing: 0) {
                            Button {
                                copyFixedWebLink(fixedWebLink.urlString)
                            } label: {
                                HStack(spacing: 6) {
                                    Spacer()
                                    Image(systemName: copiedFixedWebURL ? "checkmark" : "doc.on.doc")
                                        .font(.system(size: 13.5, weight: .semibold))
                                    Text(copiedFixedWebURL ? String(localized: "已复制") : String(localized: "复制链接"))
                                        .font(.system(size: 14.5, weight: .medium))
                                        .lineLimit(1)
                                        .minimumScaleFactor(0.85)
                                    Spacer()
                                }
                                .foregroundColor(copiedFixedWebURL ? .green : .indigo)
                                .padding(.vertical, 2)
                                .contentShape(Rectangle())
                            }
                            .buttonStyle(.borderless)

                            Divider()
                                .frame(height: 20)

                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                openURL(fixedWebLink.url)
                            } label: {
                                HStack(spacing: 6) {
                                    Spacer()
                                    Image(systemName: "safari")
                                        .font(.system(size: 13.5, weight: .semibold))
                                    Text("浏览器打开")
                                        .font(.system(size: 14.5, weight: .medium))
                                        .lineLimit(1)
                                        .minimumScaleFactor(0.85)
                                    Spacer()
                                }
                                .foregroundColor(.indigo)
                                .padding(.vertical, 2)
                                .contentShape(Rectangle())
                            }
                            .buttonStyle(.borderless)
                        }
                    }
                }

                let candidates = candidateRoutes(activeURL: activeURL)
                if !candidates.isEmpty {
                    Section(
                        header: Text("候选路由"),
                        footer: Text("优先级顺序：局域网（Wi-Fi / VPN）→ 自定义 → 云端中继。命中局域网时会跳过公网测速以节省耗时。")
                    ) {
                        ForEach(candidates) { item in
                            let badge = candidateStatusBadge(
                                for: item,
                                strictlyAvoidLan: strictlyAvoidLanNow,
                                activeIsReachableLan: activeIsReachableLan
                            )
                            HStack(alignment: .center, spacing: 10) {
                                VStack(alignment: .leading, spacing: 3) {
                                    HStack(spacing: 6) {
                                        Text(item.title)
                                            .font(.system(size: 15))
                                        if item.isActive {
                                            Text("当前生效")
                                                .font(.system(size: 10.5, weight: .semibold))
                                                .foregroundColor(.indigo)
                                                .padding(.horizontal, 6)
                                                .padding(.vertical, 2)
                                                .background(Color.indigo.opacity(0.12))
                                                .clipShape(Capsule())
                                        }
                                    }
                                    Text(item.hostDisplay)
                                        .font(.system(size: 12, design: .monospaced))
                                        .foregroundColor(.secondary)
                                        .lineLimit(1)
                                        .truncationMode(.middle)
                                }
                                Spacer(minLength: 8)
                                Text(badge.text)
                                    .font(.system(size: 12.5, weight: item.isActive ? .semibold : .regular, design: .monospaced))
                                    .foregroundColor(badge.color)
                                    .lineLimit(1)
                            }
                            .padding(.vertical, 2)
                        }
                    }
                }

                Section(
                    header: Text("四步链路自检"),
                    footer: Text("依次检测本机网络、网关连通性、加密凭证与电脑端 Antigravity 上游服务状态。")
                ) {
                    Button {
                        runFullDiagnostic()
                    } label: {
                        HStack(spacing: 6) {
                            Image(systemName: "stethoscope")
                                .font(.system(size: 14, weight: .semibold))
                            Text(
                                isRunningDiagnostic
                                    ? String(localized: "检测中...")
                                    : (diagnosticHops.isEmpty
                                       ? String(localized: "开始链路自检")
                                       : String(localized: "重新自检"))
                            )
                            .fontWeight(.medium)
                            Spacer()
                            if isRunningDiagnostic {
                                ProgressView()
                                    .controlSize(.small)
                            }
                        }
                        .foregroundColor(.indigo)
                    }
                    .disabled(isRunningDiagnostic)

                    if !diagnosticHops.isEmpty || isRunningDiagnostic {
                        DiagnosticProbeCard(hops: diagnosticHops, isProbing: isRunningDiagnostic)
                            .listRowInsets(EdgeInsets(top: 8, leading: 12, bottom: 8, trailing: 12))
                    }

                    if !diagnosticHops.isEmpty && !isRunningDiagnostic {
                        Button {
                            exportDiagnosticReport(route: route)
                        } label: {
                            HStack(spacing: 6) {
                                if isCopyingDiagnostic {
                                    ProgressView()
                                        .controlSize(.small)
                                } else {
                                    Image(systemName: copiedDiagnostic ? "checkmark" : "square.and.arrow.up")
                                        .font(.system(size: 13.5, weight: .medium))
                                }
                                Text(copiedDiagnostic ? String(localized: "已导出诊断报告") : String(localized: "导出诊断报告 (.md)"))
                                Spacer()
                            }
                            .foregroundColor(copiedDiagnostic ? .green : (isCopyingDiagnostic ? .secondary : .indigo))
                        }
                        .disabled(isCopyingDiagnostic)
                    }
                }
            }
        }
        .navigationTitle("网络连接与诊断")
        .navigationBarTitleDisplayMode(.inline)
        .onAppear {
            DiagnosticLogStore.shared.setCurrentScreen("NetworkDiagnostics")
            let vpnChanged = connectionManager.refreshVpnStateIfChanged()
            if vpnChanged, settings.isPaired, !settings.isDemoMode {
                Task {
                    _ = await connectionManager.probeEndpoints()
                }
            }
        }
        .onDisappear {
            fixedWebCopyTask?.cancel()
            fixedWebCopyTask = nil
            launchTask?.cancel()
            launchTask = nil
        }
        .task(id: "\(settings.isPaired)|\(settings.isDemoMode)|\(settings.serverURL?.absoluteString ?? "")|\(linkMonitor?.desktopState ?? "")|\(launchProbeTick)") {
            guard settings.isPaired, !settings.isDemoMode else {
                canLaunchUpstream = false
                launchTarget = nil
                return
            }
            if linkMonitor?.desktopState == "ok" {
                let wasLaunching = isLaunchingUpstream
                launchTask?.cancel()
                launchTask = nil
                isLaunchingUpstream = false
                launchStatusText = nil
                canLaunchUpstream = false
                launchTarget = nil
                launchErrorText = nil
                if wasLaunching {
                    onUpstreamLaunched?()
                }
                return
            }
            let cap = await UpstreamLaunchRunner.probeCapability()
            guard !Task.isCancelled else { return }
            if cap.alreadyConnected {
                canLaunchUpstream = false
                launchTarget = nil
                launchErrorText = nil
            } else {
                canLaunchUpstream = cap.canLaunch
                launchTarget = cap.target
            }
        }
        .task {
            while !Task.isCancelled {
                try? await Task.sleep(nanoseconds: 1_000_000_000)
                guard !Task.isCancelled else { break }
                nowDate = Date()
            }
        }
        .task {
            guard settings.isPaired, !settings.isDemoMode else { return }
            let stale = connectionManager.lastProbeDate.map { Date().timeIntervalSince($0) > 15 } ?? true
            if stale {
                _ = await connectionManager.probeEndpoints()
            }
        }
    }

    private func copyFixedWebLink(_ urlString: String) {
        UIPasteboard.general.string = urlString
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        fixedWebCopyTask?.cancel()
        withAnimation(.easeInOut(duration: 0.15)) {
            copiedFixedWebURL = true
        }
        fixedWebCopyTask = Task { @MainActor in
            try? await Task.sleep(nanoseconds: 1_800_000_000)
            guard !Task.isCancelled else { return }
            withAnimation(.easeInOut(duration: 0.2)) {
                copiedFixedWebURL = false
            }
        }
    }

    private func triggerLaunchUpstream() {
        guard !isLaunchingUpstream else { return }
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        isLaunchingUpstream = true
        launchStatusText = nil
        launchErrorText = nil
        let targetHint = launchTarget
        launchTask?.cancel()
        launchTask = Task { @MainActor in
            let outcome = await UpstreamLaunchRunner.launchAndWait(targetHint: targetHint) { msg in
                launchStatusText = msg
            }
            guard !Task.isCancelled else { return }
            isLaunchingUpstream = false
            launchStatusText = nil
            switch outcome {
            case .connected:
                UINotificationFeedbackGenerator().notificationOccurred(.success)
                canLaunchUpstream = false
                launchErrorText = nil
                linkMonitor?.reconnect()
                onUpstreamLaunched?()
            case .failed(let msg), .timedOut(let msg):
                launchErrorText = msg
            case .cancelled:
                break
            }
        }
    }

    private func triggerReconnectAndProbe() {
        guard !isReconnecting else { return }
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        isReconnecting = true
        Task {
            _ = await connectionManager.probeEndpoints(forceLanProbe: true)
            linkMonitor?.reconnect()
            launchProbeTick += 1
            isReconnecting = false
        }
    }

    private func runFullDiagnostic() {
        guard !isRunningDiagnostic else { return }
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        isRunningDiagnostic = true
        Task {
            diagnosticHops = await LinkDiagnosticRunner.runFullProbe()
            launchProbeTick += 1
            isRunningDiagnostic = false
        }
    }

    private func exportDiagnosticReport(route: GatewayRouteDescriptor?) {
        guard !isCopyingDiagnostic else { return }
        let routeSummary = route.map { "\($0.shortLabel) (\($0.hostDisplay)) · \($0.securityLabel)" } ?? ""
        isCopyingDiagnostic = true
        Task { @MainActor in
            let res = await DiagnosticLogStore.shared.exportFieldDiagnosticMarkdownFile(
                routeSummaryOverride: routeSummary,
                probeHops: diagnosticHops
            )
            isCopyingDiagnostic = false
            UINotificationFeedbackGenerator().notificationOccurred(.success)
            copiedDiagnostic = true
            NativeSharePresenter.shareURL(
                res.fileURL,
                title: res.fileURL.lastPathComponent,
                subject: "Multigravity Diagnostic Report"
            )
            try? await Task.sleep(nanoseconds: 1_800_000_000)
            copiedDiagnostic = false
        }
    }
}

// MARK: - 提醒内容二级页

private struct NotificationAlertsSettingsView: View {
    @State private var pushManager = PushNotificationManager.shared
    @State private var settings = AppSettings.shared
    @State private var pushChannelsStore = ExternalPushChannelsStore.shared

    private static let presetDesktopIdleSeconds: [Int] = [30, 60, 120, 300, 600]

    private var stallThresholdMinutes: Int {
        let m = pushManager.alertPreferences.stallMinutes
        return m > 0 ? m : 8
    }

    private var effectiveDesktopIdleSeconds: Int {
        let s = pushManager.alertPreferences.desktopIdleSeconds
        return s > 0 ? s : 60
    }

    private var desktopIdleOptions: [Int] {
        let current = effectiveDesktopIdleSeconds
        if Self.presetDesktopIdleSeconds.contains(current) {
            return Self.presetDesktopIdleSeconds
        }
        return (Self.presetDesktopIdleSeconds + [current]).sorted()
    }

    private var isDesktopMuteHostUnsupported: Bool {
        !settings.isDemoMode && !pushManager.alertPreferences.desktopPresenceSupported
    }

    private var supportsApprovalDelayPicker: Bool {
        settings.isDemoMode || pushManager.alertPreferences.supportsDesktopApprovalDelay
    }

    private var currentApprovalStrategySummary: String {
        if !pushManager.alertPreferences.desktopActiveMuteApprovals {
            return String(localized: "立即提醒")
        }
        let delay = pushManager.alertPreferences.desktopApprovalDelaySeconds
        if delay <= 0 {
            return String(localized: "始终静默")
        }
        return Self.approvalDelaySummaryLabel(for: delay)
    }

    fileprivate static func approvalDelaySummaryLabel(for seconds: Int) -> String {
        switch seconds {
        case 15: return String(localized: "15 秒后补推")
        case 30: return String(localized: "30 秒后补推")
        case 60: return String(localized: "1 分钟后补推")
        case 120: return String(localized: "2 分钟后补推")
        case 300: return String(localized: "5 分钟后补推")
        default:
            if seconds >= 60 && seconds % 60 == 0 {
                let mins = seconds / 60
                return String(localized: "\(mins) 分钟后补推", locale: AppUILanguage.westernDigitLocale)
            }
            return String(localized: "\(seconds) 秒后补推", locale: AppUILanguage.westernDigitLocale)
        }
    }

    private var taskSectionFooterText: String {
        let prefs = pushManager.alertPreferences
        if prefs.desktopActiveMute && prefs.desktopActiveMuteApprovals {
            if supportsApprovalDelayPicker && prefs.desktopApprovalDelaySeconds > 0 {
                let summary = Self.approvalDelaySummaryLabel(for: prefs.desktopApprovalDelaySeconds)
                return String(localized: "已开启在席待审批延时补推（\(summary)），Antigravity 在前台时暂缓，超时未批或离席自动补推。")
            }
            return String(localized: "已开启「待审批也一起静默」，人在电脑前时审批与提问也会暂停推送，锁屏或离席后自动恢复。")
        }
        return String(localized: "审批请求与 Agent 提问在推送开启时始终提醒，确保离席不漏批。")
    }

    private func desktopIdleLabel(for seconds: Int) -> String {
        switch seconds {
        case 30: return String(localized: "30 秒")
        case 60: return String(localized: "1 分钟")
        case 120: return String(localized: "2 分钟")
        case 300: return String(localized: "5 分钟")
        case 600: return String(localized: "10 分钟")
        default:
            if seconds >= 60 && seconds % 60 == 0 {
                let mins = seconds / 60
                return String(localized: "\(mins) 分钟", locale: AppUILanguage.westernDigitLocale)
            }
            return String(localized: "\(seconds) 秒", locale: AppUILanguage.westernDigitLocale)
        }
    }

    var body: some View {
        Form {
            Section(
                header: Text("任务与会话提醒"),
                footer: Text(taskSectionFooterText)
            ) {
                alertToggleRow(
                    title: String(localized: "任务完成与失败"),
                    subtitle: String(localized: "任务执行完毕或异常终止时提醒"),
                    key: "task_completion",
                    isOn: pushManager.alertPreferences.taskCompletion
                )
                alertToggleRow(
                    title: String(localized: "长任务疑似卡死"),
                    subtitle: String(localized: "连续 \(stallThresholdMinutes) 分钟无新输出或步骤推进时提醒", locale: AppUILanguage.westernDigitLocale),
                    key: "task_stall",
                    isOn: pushManager.alertPreferences.taskStall
                )
                if pushManager.alertPreferences.isCacheMissLive {
                    alertToggleRow(
                        title: String(localized: "缓存连续未命中"),
                        subtitle: String(localized: "长任务连续 3 步大上下文未命中缓存时提醒"),
                        key: "cache_miss",
                        isOn: pushManager.alertPreferences.cacheMiss
                    )
                }
            }

            Section(
                header: Text("额度与配额提醒"),
                footer: Text(
                    pushManager.alertPreferencesSyncError
                        ?? (settings.isDemoMode
                            ? String(localized: "演示模式下仅预览开关状态，配对网关后实时生效。")
                            : String(localized: "开关实时同步至本机网关并跨设备生效。"))
                )
            ) {
                alertToggleRow(
                    title: String(localized: "低额度预警"),
                    subtitle: String(localized: "任一额度池降至 20% 或 5% 以下时提醒"),
                    key: "quota_low",
                    isOn: pushManager.alertPreferences.quotaLow
                )
                alertToggleRow(
                    title: String(localized: "额度提前重置提醒"),
                    subtitle: String(localized: "检测到官方非周期提前回满额度时提醒"),
                    key: "quota_bonus_reset",
                    isOn: pushManager.alertPreferences.quotaBonusReset
                )
                alertToggleRow(
                    title: String(localized: "异常骤降与静默扣额"),
                    subtitle: String(localized: "短时骤降或无活跃会话却发生扣额时提醒"),
                    key: "quota_anomaly",
                    isOn: pushManager.alertPreferences.quotaAnomaly
                )
            }

            if settings.isDemoMode || pushManager.alertPreferences.supportsDesktopActiveMute {
                Section(
                    header: Text(String(localized: "电脑在席静音")),
                    footer: Text(
                        pushManager.alertPreferencesSyncError
                            ?? (isDesktopMuteHostUnsupported
                                ? String(localized: "当前宿主机不支持桌面活跃检测（如无头 Linux 服务器），开启后将自动保持正常推送。")
                                : (supportsApprovalDelayPicker
                                    ? String(localized: "电脑未锁屏且有键鼠操作时自动静默；待审批仅在 Antigravity 位于前台时暂缓，超时未批、切离窗口或锁屏将立即补推。")
                                    : String(localized: "电脑未锁屏且最近有键鼠操作时自动静默；锁屏或离开超时后自动恢复。")))
                    )
                ) {
                    alertToggleRow(
                        title: String(localized: "电脑活跃时静默手机推送"),
                        subtitle: String(localized: "人在电脑前时暂停手机推送"),
                        key: "desktop_active_mute",
                        isOn: pushManager.alertPreferences.desktopActiveMute
                    )
                    .disabled(isDesktopMuteHostUnsupported && !pushManager.alertPreferences.desktopActiveMute)

                    if pushManager.alertPreferences.desktopActiveMute {
                        Picker(
                            String(localized: "离开判定时长"),
                            selection: Binding(
                                get: { effectiveDesktopIdleSeconds },
                                set: { newValue in
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    Task {
                                        await pushManager.updateAlertPreference(key: "desktop_idle_seconds", intValue: newValue)
                                    }
                                }
                            )
                        ) {
                            ForEach(desktopIdleOptions, id: \.self) { seconds in
                                Text(desktopIdleLabel(for: seconds)).tag(seconds)
                            }
                        }

                        if supportsApprovalDelayPicker {
                            NavigationLink {
                                DesktopApprovalStrategySettingsView()
                            } label: {
                                HStack(spacing: 10) {
                                    VStack(alignment: .leading, spacing: 2) {
                                        Text(String(localized: "在席待审批"))
                                        Text(String(localized: "仅 Antigravity 在前台时暂缓，切离或锁屏立即提醒"))
                                            .font(.caption)
                                            .foregroundColor(.secondary)
                                    }
                                    Spacer(minLength: 8)
                                    Text(currentApprovalStrategySummary)
                                        .font(.subheadline)
                                        .foregroundColor(.secondary)
                                        .fixedSize(horizontal: true, vertical: false)
                                }
                            }
                        } else {
                            alertToggleRow(
                                title: String(localized: "待审批也一起静默"),
                                subtitle: String(localized: "开启后全部静默；关闭则仍会推送待审批提醒"),
                                key: "desktop_active_mute_approvals",
                                isOn: pushManager.alertPreferences.desktopActiveMuteApprovals
                            )
                        }
                    }
                }
            }

            Section(
                header: Text("外部推送"),
                footer: Text("配置保存在本机网关，支持与 APNs / FCM 并行送达；未配置时完全不影响既有推送。")
            ) {
                NavigationLink {
                    ExternalPushChannelsView()
                } label: {
                    HStack(spacing: 10) {
                        VStack(alignment: .leading, spacing: 2) {
                            Text("外部推送渠道")
                            Text(
                                ExternalPushChannelType.isSimplifiedChineseLocale
                                    ? String(localized: "Bark、飞书、钉钉与 Webhook")
                                    : String(localized: "Telegram、Discord、Slack 与 Webhook")
                            )
                                .font(.caption)
                                .foregroundColor(.secondary)
                        }
                        Spacer(minLength: 8)
                        if !pushChannelsStore.entrySummary.isEmpty {
                            Text(pushChannelsStore.entrySummary)
                                .font(.caption.weight(.medium))
                                .foregroundColor(pushChannelsStore.isSupported ? .indigo : .orange)
                                .lineLimit(1)
                                .padding(.horizontal, 8)
                                .padding(.vertical, 3)
                                .background((pushChannelsStore.isSupported ? Color.indigo : Color.orange).opacity(0.12))
                                .clipShape(Capsule())
                                .fixedSize(horizontal: true, vertical: false)
                        }
                    }
                }
            }
        }
        .navigationTitle("提醒内容")
        .navigationBarTitleDisplayMode(.inline)
        .task {
            async let prefsRefresh: Void = pushManager.fetchAlertPreferences()
            async let channelsRefresh: Void = pushChannelsStore.refreshIfNeeded()
            _ = await (prefsRefresh, channelsRefresh)
        }
    }

    private func alertToggleRow(title: String, subtitle: String, key: String, isOn: Bool) -> some View {
        Toggle(isOn: Binding(
            get: { isOn },
            set: { newValue in
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                Task {
                    await pushManager.updateAlertPreference(key: key, value: newValue)
                }
            }
        )) {
            VStack(alignment: .leading, spacing: 2) {
                Text(title)
                Text(subtitle)
                    .font(.caption)
                    .foregroundColor(.secondary)
            }
        }
    }
}

private struct DesktopApprovalStrategySettingsView: View {
    @State private var pushManager = PushNotificationManager.shared

    private struct StrategyOption: Identifiable {
        let id: String
        let muteApprovals: Bool
        let delaySeconds: Int?
        let title: String
        let subtitle: String
        let isRecommended: Bool
    }

    private static let presetDelaySeconds: [Int] = [15, 30, 60, 120, 300]

    private var options: [StrategyOption] {
        var list: [StrategyOption] = [
            StrategyOption(
                id: "immediate",
                muteApprovals: false,
                delaySeconds: nil,
                title: String(localized: "立即提醒"),
                subtitle: String(localized: "在电脑前也照常实时推送审批与提问，零延迟"),
                isRecommended: false
            ),
            StrategyOption(
                id: "delay_15",
                muteApprovals: true,
                delaySeconds: 15,
                title: String(localized: "15 秒后补推"),
                subtitle: String(localized: "适合盯着屏幕快速确认，15 秒未点即通知手机"),
                isRecommended: false
            ),
            StrategyOption(
                id: "delay_30",
                muteApprovals: true,
                delaySeconds: 30,
                title: String(localized: "30 秒后补推"),
                subtitle: String(localized: "足够读完命令并点击允许，漏看半分钟内兜底提醒"),
                isRecommended: true
            ),
            StrategyOption(
                id: "delay_60",
                muteApprovals: true,
                delaySeconds: 60,
                title: String(localized: "1 分钟后补推"),
                subtitle: String(localized: "适合细看代码改动或审阅长命令后再审批"),
                isRecommended: false
            ),
            StrategyOption(
                id: "delay_120",
                muteApprovals: true,
                delaySeconds: 120,
                title: String(localized: "2 分钟后补推"),
                subtitle: String(localized: "允许短暂切去查资料，减少短时中断"),
                isRecommended: false
            ),
            StrategyOption(
                id: "delay_300",
                muteApprovals: true,
                delaySeconds: 300,
                title: String(localized: "5 分钟后补推"),
                subtitle: String(localized: "深度专注模式，仅在长时间未处理时兜底提醒"),
                isRecommended: false
            ),
        ]
        let curDelay = pushManager.alertPreferences.desktopApprovalDelaySeconds
        if pushManager.alertPreferences.desktopActiveMuteApprovals,
           curDelay > 0,
           !Self.presetDelaySeconds.contains(curDelay) {
            list.append(
                StrategyOption(
                    id: "delay_custom_\(curDelay)",
                    muteApprovals: true,
                    delaySeconds: curDelay,
                    title: NotificationAlertsSettingsView.approvalDelaySummaryLabel(for: curDelay),
                    subtitle: String(localized: "来自宿主机自定义配置的延时补推间隔"),
                    isRecommended: false
                )
            )
        }
        list.append(
            StrategyOption(
                id: "always_mute",
                muteApprovals: true,
                delaySeconds: 0,
                title: String(localized: "始终静默（不补推）"),
                subtitle: String(localized: "在席期间不补推审批，仅锁屏或离席后恢复提醒"),
                isRecommended: false
            )
        )
        return list
    }

    private func isSelected(_ opt: StrategyOption) -> Bool {
        if !opt.muteApprovals {
            return !pushManager.alertPreferences.desktopActiveMuteApprovals
        }
        guard pushManager.alertPreferences.desktopActiveMuteApprovals,
              let targetDelay = opt.delaySeconds else {
            return false
        }
        return pushManager.alertPreferences.desktopApprovalDelaySeconds == targetDelay
    }

    var body: some View {
        Form {
            Section(
                header: Text(String(localized: "延时补推间隔")),
                footer: Text(
                    pushManager.alertPreferencesSyncError
                        ?? String(localized: "仅在 Antigravity 位于桌面最前台时暂缓推送；若在电脑端完成审批则静默取消，若切离窗口、锁屏或离开电脑则立即补推，绝不漏批。")
                )
            ) {
                ForEach(options) { opt in
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        Task {
                            await pushManager.updateDesktopApprovalStrategy(
                                muteApprovals: opt.muteApprovals,
                                delaySeconds: opt.delaySeconds
                            )
                        }
                    } label: {
                        HStack(spacing: 12) {
                            VStack(alignment: .leading, spacing: 3) {
                                HStack(spacing: 6) {
                                    Text(opt.title)
                                        .foregroundColor(.primary)
                                    if opt.isRecommended {
                                        Text(String(localized: "推荐"))
                                            .font(.caption2.weight(.medium))
                                            .foregroundColor(.indigo)
                                            .padding(.horizontal, 6)
                                            .padding(.vertical, 2)
                                            .background(Color.indigo.opacity(0.12))
                                            .clipShape(Capsule())
                                    }
                                }
                                Text(opt.subtitle)
                                    .font(.caption)
                                    .foregroundColor(.secondary)
                            }
                            Spacer(minLength: 8)
                            if isSelected(opt) {
                                Image(systemName: "checkmark")
                                    .font(.body.weight(.semibold))
                                    .foregroundColor(.indigo)
                            }
                        }
                        .padding(.vertical, 2)
                    }
                }
            }
        }
        .navigationTitle(String(localized: "在席待审批"))
        .navigationBarTitleDisplayMode(.inline)
    }
}

private extension LiveActivitySummaryVisibility {
    var displayName: String {
        switch self {
        case .always:
            return String(localized: "全部显示")
        case .lockScreenHidden:
            return String(localized: "锁屏隐藏")
        case .never:
            return String(localized: "全部隐藏")
        }
    }

    var footerDescription: String {
        switch self {
        case .always:
            return String(localized: "锁屏实时活动与灵动岛均显示会话标题、命令与操作进度（默认）。仅在本机生效，切换后立即刷新。")
        case .lockScreenHidden:
            return String(localized: "锁屏卡片仅展示通用状态与步数并收起审批按钮，隐藏会话标题与详情；使用手机时长按顶部灵动岛仍可查看完整进展。仅在本机生效。")
        case .never:
            return String(localized: "锁屏实时活动与灵动岛均仅展示通用状态与步数，隐藏会话标题、命令与摘要，待审批操作需进入 App 确认。仅在本机生效。")
        }
    }
}

// MARK: - 灵动岛与实时活动二级页

private struct LiveActivitySettingsView: View {
    @State private var settings = AppSettings.shared
    @State private var pushManager = PushNotificationManager.shared

    var body: some View {
        Form {
            Section(
                footer: Text("在灵动岛和锁屏上显示任务进展及后台命令。")
            ) {
                Toggle(isOn: $settings.enableLiveActivities) {
                    Text("灵动岛与实时活动")
                        .lineLimit(1)
                        .minimumScaleFactor(0.84)
                }
                .onChange(of: settings.enableLiveActivities) { _, enabled in
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    if !enabled {
                        ActivityManager.shared.endAllActivities(finalStatus: "CANCELLED", dismissalPolicy: .immediate)
                    }
                    pushManager.syncPreferencesWithGateway()
                }
            }

            if settings.enableLiveActivities {
                Section(
                    footer: Text(settings.liveActivitySummaryVisibility.footerDescription)
                ) {
                    VStack(alignment: .leading, spacing: 10) {
                        HStack(spacing: 6) {
                            Text("标题与摘要显示")
                            Spacer()
                            if settings.liveActivitySummaryVisibility == .always {
                                Text("默认")
                                    .font(.caption2.weight(.medium))
                                    .foregroundColor(.indigo)
                                    .padding(.horizontal, 6)
                                    .padding(.vertical, 2)
                                    .background(Color.indigo.opacity(0.12))
                                    .clipShape(Capsule())
                            }
                        }

                        Picker("标题与摘要显示", selection: $settings.liveActivitySummaryVisibility) {
                            ForEach(LiveActivitySummaryVisibility.allCases) { mode in
                                Text(mode.displayName).tag(mode)
                            }
                        }
                        .pickerStyle(.segmented)
                        .labelsHidden()
                        .onChange(of: settings.liveActivitySummaryVisibility) { _, _ in
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            ActivityManager.shared.refreshActiveActivitiesForDisplayPreference()
                        }
                    }
                    .padding(.vertical, 2)
                }

                Section(
                    header: Text("快捷操作按钮"),
                    footer: Text("关闭后，锁屏实时活动与灵动岛将不显示对应按钮也无法快捷操作，轻点卡片直接进入会话。")
                ) {
                    Toggle(isOn: $settings.liveActivityShowStopButton) {
                        Text("显示停止按钮")
                    }
                    .onChange(of: settings.liveActivityShowStopButton) { _, _ in
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        ActivityManager.shared.refreshActiveActivitiesForDisplayPreference()
                    }

                    Toggle(isOn: $settings.liveActivityShowApprovalButtons) {
                        VStack(alignment: .leading, spacing: 2) {
                            Text("显示审批按钮")
                            if settings.liveActivitySummaryVisibility == .never {
                                Text("当前已隐藏全部摘要，待审批将统一进入 App 确认。")
                                    .font(.caption)
                                    .foregroundColor(.secondary)
                            } else if settings.liveActivitySummaryVisibility == .lockScreenHidden {
                                Text("当前已隐藏锁屏摘要，审批按钮仅在灵动岛展开态显示。")
                                    .font(.caption)
                                    .foregroundColor(.secondary)
                            }
                        }
                    }
                    .onChange(of: settings.liveActivityShowApprovalButtons) { _, _ in
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        ActivityManager.shared.refreshActiveActivitiesForDisplayPreference()
                    }
                }
            }
        }
        .navigationTitle(String(localized: "灵动岛与实时活动"))
        .navigationBarTitleDisplayMode(.inline)
    }
}

// MARK: - 通知提示音二级页

private struct NotificationSoundSettingsView: View {
    @State private var settings = AppSettings.shared
    @State private var pushManager = PushNotificationManager.shared

    var body: some View {
        Form {
            Section(
                header: Text("任务完成"),
                footer: Text("AI 完成全部步骤时播放。点击任意选项可立即试听并自动同步至网关。")
            ) {
                ForEach(NotificationSoundOption.completeOptions) { option in
                    soundRow(
                        option: option,
                        isSelected: settings.notificationCompleteSound == option.id
                    ) {
                        selectCompleteSound(option.id)
                    }
                }
            }

            Section(
                header: Text("需要确认"),
                footer: Text("命令审批、文件权限或计划待确认时播放，建议使用辨识度较高的提醒音。")
            ) {
                ForEach(NotificationSoundOption.actionOptions) { option in
                    soundRow(
                        option: option,
                        isSelected: settings.notificationActionSound == option.id
                    ) {
                        selectActionSound(option.id)
                    }
                }
            }

            Section(
                header: Text("失败与异常"),
                footer: Text("任务执行失败、长时间卡顿或服务离线异常时播放。")
            ) {
                ForEach(NotificationSoundOption.errorOptions) { option in
                    soundRow(
                        option: option,
                        isSelected: settings.notificationErrorSound == option.id
                    ) {
                        selectErrorSound(option.id)
                    }
                }
            }

            if settings.notificationCompleteSound != "glass"
                || settings.notificationActionSound != "alarm"
                || settings.notificationErrorSound != "suspense" {
                Section {
                    Button {
                        settings.notificationActionSound = "alarm"
                        settings.notificationErrorSound = "suspense"
                        selectCompleteSound("glass")
                    } label: {
                        HStack {
                            Spacer()
                            Text("恢复默认提示音")
                                .foregroundColor(.indigo)
                            Spacer()
                        }
                    }
                }
            }
        }
        .navigationTitle("通知提示音")
        .navigationBarTitleDisplayMode(.inline)
    }

    @ViewBuilder
    private func soundRow(
        option: NotificationSoundOption,
        isSelected: Bool,
        onTap: @escaping () -> Void
    ) -> some View {
        Button(action: onTap) {
            HStack(spacing: 12) {
                VStack(alignment: .leading, spacing: 2) {
                    Text(option.displayName)
                        .font(.system(size: 15))
                        .foregroundColor(.primary)
                    Text(option.subtitle)
                        .font(.system(size: 12))
                        .foregroundColor(.secondary)
                }

                Spacer()

                if option.id != "silence" {
                    Image(systemName: isSelected ? "speaker.wave.2.fill" : "speaker.wave.2")
                        .font(.system(size: 13))
                        .foregroundColor(isSelected ? .indigo : .secondary.opacity(0.65))
                }

                Image(systemName: "checkmark")
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundColor(.indigo)
                    .opacity(isSelected ? 1 : 0)
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }

    private func selectCompleteSound(_ soundId: String) {
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        settings.notificationCompleteSound = soundId
        pushManager.previewNotificationSound(soundId)
        pushManager.syncPreferencesWithGateway()
    }

    private func selectActionSound(_ soundId: String) {
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        settings.notificationActionSound = soundId
        pushManager.previewNotificationSound(soundId)
        pushManager.syncPreferencesWithGateway()
    }

    private func selectErrorSound(_ soundId: String) {
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        settings.notificationErrorSound = soundId
        pushManager.previewNotificationSound(soundId)
        pushManager.syncPreferencesWithGateway()
    }
}

// MARK: - 界面显示二级页

@ViewBuilder
private func settingsDisplayToggle(
    title: LocalizedStringKey,
    subtitle: LocalizedStringKey,
    isOn: Binding<Bool>
) -> some View {
    Toggle(isOn: Binding(
        get: { isOn.wrappedValue },
        set: { newValue in
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            isOn.wrappedValue = newValue
        }
    )) {
        VStack(alignment: .leading, spacing: 2) {
            Text(title)
            Text(subtitle)
                .font(.caption)
                .foregroundColor(.secondary)
        }
    }
}

private struct FilesAndStorageSettingsView: View {
    @State private var settings = AppSettings.shared
    @Binding var maxPreviewMB: Int
    @Binding var maxDownloadMB: Int
    @Binding var localCacheBytes: Int64?

    var body: some View {
        Form {
            if settings.isPaired && !settings.isDemoMode {
                Section(
                    header: Text("文件传输限额"),
                    footer: Text("与桌面端和网页端共享同一套限额。超过在线预览上限的文件将提示直接下载；E2EE 中继链路单文件硬上限 64 MB，局域网直连可按需放宽。")
                ) {
                    Picker("在线预览上限", selection: $maxPreviewMB) {
                        Text("20 MB").tag(20)
                        Text("50 MB").tag(50)
                        Text("100 MB (仅局域网)").tag(100)
                        Text("200 MB (仅局域网)").tag(200)
                        Text("500 MB (仅局域网)").tag(500)
                    }
                    .onChange(of: maxPreviewMB) { _, newValue in
                        guard let gwUrl = settings.gatewayURL else { return }
                        Task {
                            if let updated = try? await APIClient.shared.updateFileTransferLimits(maxPreviewMB: newValue, baseURL: gwUrl) {
                                await MainActor.run {
                                    maxPreviewMB = updated.maxPreviewMB
                                    maxDownloadMB = updated.maxDownloadMB
                                }
                            }
                        }
                    }

                    Picker("单文件下载上限", selection: $maxDownloadMB) {
                        Text("64 MB (Relay 上限)").tag(64)
                        Text("200 MB (仅局域网)").tag(200)
                        Text("500 MB (仅局域网)").tag(500)
                        Text("1 GB (仅局域网)").tag(1024)
                        Text("2 GB (仅局域网)").tag(2048)
                        Text("不限制 (仅局域网)").tag(0)
                    }
                    .onChange(of: maxDownloadMB) { _, newValue in
                        guard let gwUrl = settings.gatewayURL else { return }
                        Task {
                            if let updated = try? await APIClient.shared.updateFileTransferLimits(maxDownloadMB: newValue, baseURL: gwUrl) {
                                await MainActor.run {
                                    maxPreviewMB = updated.maxPreviewMB
                                    maxDownloadMB = updated.maxDownloadMB
                                }
                            }
                        }
                    }
                }
            }

            Section(
                header: Text("本地滚动缓存"),
                footer: Text("历史对话与发送/查看过的图片、视频将按设定天数与上限自动时间滚动清理，无需重复请求网关。")
            ) {
                Picker(String(localized: "缓存保留时长"), selection: $settings.cacheRetentionDays) {
                    Text(String(localized: "1 天")).tag(1)
                    Text(String(localized: "2 天（默认）")).tag(2)
                    Text(String(localized: "3 天")).tag(3)
                    Text(String(localized: "7 天")).tag(7)
                    Text(String(localized: "14 天")).tag(14)
                    Text(String(localized: "30 天")).tag(30)
                }

                Picker(String(localized: "媒体缓存上限"), selection: $settings.mediaCacheMaxMB) {
                    Text("300 MB").tag(300)
                    Text("512 MB").tag(512)
                    Text(String(localized: "1 GB（默认）")).tag(1024)
                    Text("2 GB").tag(2048)
                }

                HStack {
                    Text(String(localized: "当前本地缓存"))
                    Spacer()
                    if let bytes = localCacheBytes {
                        Text(AppUILanguage.formatByteCount(bytes))
                            .foregroundColor(.secondary)
                            .monospacedDigit()
                    } else {
                        ProgressView()
                            .controlSize(.small)
                    }
                }
            }
        }
        .navigationTitle("文件与存储")
        .navigationBarTitleDisplayMode(.inline)
        .task {
            let bytes = await Task.detached(priority: .utility) {
                CacheManager.shared.totalLocalCacheBytes()
            }.value
            localCacheBytes = bytes
        }
    }
}

// MARK: - 首页界面二级页

private struct HomeListSettingsView: View {
    @State private var settings = AppSettings.shared
    @State private var gatewayStore = GatewayProfileStore.shared

    var body: some View {
        let isMultiHost = gatewayStore.profiles.count > 1 && !settings.isDemoMode
        Form {
            Section("标题与配额") {
                if isMultiHost {
                    settingsDisplayToggle(
                        title: "首页大标题显示当前主机名",
                        subtitle: "开启后，首页顶部大标题将直接显示当前活跃主机名称；仅保留 1 台主机时自动恢复为 Multigravity。",
                        isOn: $settings.showActiveHostAsHomeTitle
                    )
                }
                settingsDisplayToggle(
                    title: "配额条匀速刻度针",
                    subtitle: "在首页与配额条上显示时间均速基准刻度针",
                    isOn: $settings.weeklyPaceCursorEnabled
                )
            }

            Section(
                header: Text("列表展示"),
                footer: Text("在首页长按配额条，也可快速开关「列表分组」「状态筛选」与「分支标签」。")
            ) {
                VStack(alignment: .leading, spacing: 4) {
                    Picker(String(localized: "列表分组"), selection: $settings.conversationGroupBy) {
                        ForEach(AppSettings.ConversationGroupBy.allCases) { mode in
                            Label(mode.displayName, systemImage: mode.iconName)
                                .tag(mode)
                        }
                    }
                    Text(String(localized: "选择「项目 / Repo / 环境 / 状态」时自动启用折叠分组、顶部工具胶囊与左侧快速定位抽屉"))
                        .font(.system(size: 12))
                        .foregroundStyle(.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                }
                .padding(.vertical, 2)

                settingsDisplayToggle(
                    title: "状态筛选",
                    subtitle: "在首页顶部显示全部、运行中、待处理、异常与已完成快捷筛选胶囊",
                    isOn: $settings.showHomeStatusFilterBar
                )
                settingsDisplayToggle(
                    title: "分支标签",
                    subtitle: "在首页会话卡片上显示当前所属分支（如 main）",
                    isOn: $settings.showConversationBranchBadge
                )
            }
        }
        .navigationTitle("首页界面")
        .navigationBarTitleDisplayMode(.inline)
    }
}

// MARK: - 对话界面二级页

private struct ChatInterfaceSettingsView: View {
    @State private var settings = AppSettings.shared

    private var taskAssistFooter: String {
        switch settings.taskAssistMode {
        case .topBar:
            return String(localized: "将运行中任务与子代理状态融入顶栏右上角概览徽标，正文零遮挡，点击展开概览浮层。")
        case .floatingPill:
            return String(localized: "在聊天正文右上角悬浮显示运行状态胶囊，点击展开概览浮层，释放底部阅读空间。")
        case .bottomBar:
            return String(localized: "在输入框上方完整展示运行中的任务与子代理卡片，方便随时查看与终止。")
        }
    }

    var body: some View {
        Form {
            Section(
                header: Text("任务辅助"),
                footer: Text(taskAssistFooter)
            ) {
                Picker("任务辅助", selection: $settings.taskAssistMode) {
                    Text("顶栏徽标").tag(TaskAssistMode.topBar)
                    Text("悬浮胶囊").tag(TaskAssistMode.floatingPill)
                    Text("底部任务栏").tag(TaskAssistMode.bottomBar)
                }
                .pickerStyle(.segmented)
                .onChange(of: settings.taskAssistMode) { _, _ in
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                }
            }

            Section("消息与顶栏") {
                settingsDisplayToggle(
                    title: "工具执行详情",
                    subtitle: "展开检索与命令步骤；关闭后收起为单行摘要",
                    isOn: $settings.showToolExecutionDetails
                )
                settingsDisplayToggle(
                    title: "常驻上下文胶囊",
                    subtitle: "顶栏始终显示占用比例；关闭后仅在 ≥ 70% 或预警时显示",
                    isOn: $settings.showAlwaysContextMeter
                )
                settingsDisplayToggle(
                    title: "新建对话启动台",
                    subtitle: "展示快捷指令与常用模板；关闭后切回空白态并自动拉起键盘",
                    isOn: $settings.newChatLaunchpadEnabled
                )
            }

            Section("模型余量") {
                settingsDisplayToggle(
                    title: "模型选择器余量",
                    subtitle: "长按模型胶囊上滑时，在各模型右侧显示剩余百分比（低于 20% 标红）",
                    isOn: $settings.modelPickerQuotaEnabled
                )

                ViewThatFits(in: .horizontal) {
                    HStack(spacing: 8) {
                        Text("余量窗口")
                            .lineLimit(1)
                            .fixedSize(horizontal: true, vertical: false)
                        Spacer(minLength: 8)
                        Picker("余量窗口", selection: $settings.modelPickerQuotaWeekly) {
                            Text("5h").tag(false)
                            Text("每周").tag(true)
                        }
                        .pickerStyle(.segmented)
                        .labelsHidden()
                        .fixedSize(horizontal: true, vertical: false)
                        .frame(minWidth: 140)
                    }

                    VStack(alignment: .leading, spacing: 8) {
                        Text("余量窗口")
                            .lineLimit(1)
                        Picker("余量窗口", selection: $settings.modelPickerQuotaWeekly) {
                            Text("5h").tag(false)
                            Text("每周").tag(true)
                        }
                        .pickerStyle(.segmented)
                        .labelsHidden()
                    }
                }
                .onChange(of: settings.modelPickerQuotaWeekly) { _, _ in
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                }
                .disabled(!settings.modelPickerQuotaEnabled)
                .opacity(settings.modelPickerQuotaEnabled ? 1.0 : 0.48)
            }
        }
        .navigationTitle("对话界面")
        .navigationBarTitleDisplayMode(.inline)
    }
}

// MARK: - 输入与交互二级页

private struct InputInteractionSettingsView: View {
    @State private var settings = AppSettings.shared
    @State private var isSyncingQueueMerge = false
    @State private var isSyncingDeliveryStrategy = false
    @State private var gatewaySupportsDeliveryStrategy: Bool? = nil
    @State private var deliveryStrategyNotice: String? = nil
    @State private var deliveryStrategyNoticeIsWarning: Bool = false

    private var messageDeliveryStrategyBinding: Binding<String> {
        Binding(
            get: { settings.messageDeliveryStrategy },
            set: { newValue in
                let normalized = (newValue == "immediate") ? "immediate" : "queue"
                let previous = settings.messageDeliveryStrategy
                guard normalized != previous else { return }
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                deliveryStrategyNotice = nil
                withAnimation(.easeInOut(duration: 0.2)) {
                    settings.messageDeliveryStrategy = normalized
                }
                guard settings.isPaired, !settings.isDemoMode, let gwUrl = settings.gatewayURL else { return }
                isSyncingDeliveryStrategy = true
                Task {
                    defer {
                        Task { @MainActor in isSyncingDeliveryStrategy = false }
                    }
                    do {
                        let confirmed = try await APIClient.shared.setMessageDeliveryStrategy(normalized, baseURL: gwUrl)
                        await MainActor.run {
                            gatewaySupportsDeliveryStrategy = confirmed.supportsDeliveryStrategy
                            withAnimation(.easeInOut(duration: 0.2)) {
                                deliveryStrategyNotice = nil
                                settings.messageDeliveryStrategy = confirmed.deliveryStrategy
                                settings.managedQueueMergeEnabled = confirmed.enabled
                            }
                        }
                    } catch {
                        let isUnsupported: Bool = {
                            if case let APIError.serverError(code, msg) = error,
                               code == 501 || msg == "deliveryStrategy_unsupported" {
                                return true
                            }
                            return gatewaySupportsDeliveryStrategy == false
                        }()
                        await MainActor.run {
                            UINotificationFeedbackGenerator().notificationOccurred(.warning)
                            if isUnsupported {
                                gatewaySupportsDeliveryStrategy = false
                            }
                            withAnimation(.easeInOut(duration: 0.2)) {
                                settings.messageDeliveryStrategy = previous
                                deliveryStrategyNoticeIsWarning = isUnsupported
                                deliveryStrategyNotice = isUnsupported
                                    ? String(localized: "当前电脑网关版本较旧，不支持切换「运行中发送消息」，请先运行 mgy update 升级网关。")
                                    : String(localized: "同步失败，请检查网关连接")
                            }
                        }
                    }
                }
            }
        )
    }

    private var voiceModeBinding: Binding<Bool> {
        Binding(
            get: { settings.enableVoiceMode },
            set: { enabled in
                settings.enableVoiceMode = enabled
                if !enabled && VoiceCallManager.shared.isInCall {
                    VoiceCallManager.shared.endCall()
                }
            }
        )
    }

    private var managedQueueMergeBinding: Binding<Bool> {
        Binding(
            get: { settings.managedQueueMergeEnabled },
            set: { newValue in
                let previous = settings.managedQueueMergeEnabled
                guard newValue != previous else { return }
                settings.managedQueueMergeEnabled = newValue
                guard settings.isPaired, !settings.isDemoMode, let gwUrl = settings.gatewayURL else { return }
                isSyncingQueueMerge = true
                Task {
                    defer {
                        Task { @MainActor in isSyncingQueueMerge = false }
                    }
                    do {
                        let confirmed = try await APIClient.shared.setManagedQueueEnabled(newValue, baseURL: gwUrl)
                        await MainActor.run {
                            settings.managedQueueMergeEnabled = confirmed
                        }
                    } catch {
                        await MainActor.run {
                            settings.managedQueueMergeEnabled = previous
                        }
                    }
                }
            }
        )
    }

    var body: some View {
        Form {
            Section("输入栏") {
                settingsDisplayToggle(
                    title: "底部悬浮输入框",
                    subtitle: "24pt 圆角悬浮输入卡片，并在待确认/异常状态提供「忽略」快捷操作",
                    isOn: $settings.useFloatingComposer
                )
                settingsDisplayToggle(
                    title: "轻量气泡附件菜单",
                    subtitle: "点 + 弹出轻巧玻璃气泡菜单，通过系统选择器选图，无需完整相册权限",
                    isOn: $settings.useGlassAttachmentPopover
                )
                settingsDisplayToggle(
                    title: "输入栏显示单会话权限胶囊",
                    subtitle: "开启后在聊天底边栏模型胶囊旁显示当前对话权限胶囊，轻点循环切换三种权限，长按上滑可快速直选；关闭时保持底边栏简洁，仍可长按右上角工具按钮修改当前会话权限。",
                    isOn: $settings.showInputBarPermissionChip
                )
                settingsDisplayToggle(
                    title: "实时语音对话",
                    subtitle: "开启后，输入框为空且空闲时右侧按钮支持单击实时双工语音通话、长按原生流式语音听写。",
                    isOn: voiceModeBinding
                )
            }

            Section("发送与停止") {
                VStack(alignment: .leading, spacing: 8) {
                    VStack(alignment: .leading, spacing: 3) {
                        Text("运行中发送消息")
                        Text(
                            settings.messageDeliveryStrategy == "immediate"
                                ? String(localized: "与桌面端同步：在当前工具调用结束后立即发送，不进入队列")
                                : String(localized: "与桌面端同步：等当前回复全部完成后再发送")
                        )
                        .font(.caption)
                        .foregroundStyle(.secondary)
                    }
                    Picker("运行中发送消息", selection: messageDeliveryStrategyBinding) {
                        Text("立即发送").tag("immediate")
                        Text("排队等待").tag("queue")
                    }
                    .pickerStyle(.segmented)
                    .labelsHidden()
                    .disabled(isSyncingDeliveryStrategy)

                    if let notice = deliveryStrategyNotice, !notice.isEmpty {
                        HStack(alignment: .top, spacing: 6) {
                            Image(systemName: "exclamationmark.triangle.fill")
                                .font(.system(size: 12.5, weight: .semibold))
                                .foregroundColor(deliveryStrategyNoticeIsWarning ? .orange : .red)
                                .padding(.top, 1)
                            Text(notice)
                                .font(.caption)
                                .foregroundColor(deliveryStrategyNoticeIsWarning ? .orange : .red)
                                .fixedSize(horizontal: false, vertical: true)
                        }
                        .padding(.top, 2)
                        .transition(.opacity)
                    }
                }
                .padding(.vertical, 2)

                if settings.messageDeliveryStrategy != "immediate" {
                    settingsDisplayToggle(
                        title: "队列合并发送",
                        subtitle: "开启后支持多条排队消息合并发送与模式切换；关闭保持经典队列",
                        isOn: managedQueueMergeBinding
                    )
                    .disabled(isSyncingQueueMerge)
                }

                settingsDisplayToggle(
                    title: "点击停止时二次确认",
                    subtitle: "开启后，点击对话停止、终止工作流、后台任务或子代理等任意停止按钮时，均会先弹窗二次确认，防止误触中断任务。",
                    isOn: $settings.confirmBeforeStop
                )
            }
        }
        .navigationTitle("输入与交互")
        .navigationBarTitleDisplayMode(.inline)
        .task {
            guard settings.isPaired, !settings.isDemoMode, let gwUrl = settings.gatewayURL else { return }
            if let qState = try? await APIClient.shared.fetchQueueModeState(baseURL: gwUrl) {
                gatewaySupportsDeliveryStrategy = qState.supportsDeliveryStrategy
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


// MARK: - 模型

private struct FavoriteModelMenuItem: Equatable, Identifiable {
    let id: String
    let label: String
}

private struct FavoriteModelMenuSection: Equatable, Identifiable {
    let id: String
    let title: String
    let items: [FavoriteModelMenuItem]
}

private struct FavoriteModelMenuSnapshot: Equatable {
    let selectedID: String
    let missingSelectedLabel: String?
    let sections: [FavoriteModelMenuSection]
}

/// 隔离于 SettingsSheet.body 的模型选择行：
/// 1. `Equatable` 拦截与菜单内容无关的父视图刷新；
/// 2. 底层使用原生 `UIButton(showsMenuAsPrimaryAction = true)` 并固定 `preferredMenuElementOrder = .fixed`；
/// 3. 在 `UIMenu` 展开期间严格冻结 `button.menu` 重建（延后至关闭后再应用），彻底杜绝滚动中跳回顶部。
private struct FavoriteModelPickerRow: View, Equatable {
    let title: String
    let subtitle: String?
    let selectedDisplayLabel: String
    let snapshot: FavoriteModelMenuSnapshot
    let isDisabled: Bool
    let onMenuWillDisplay: (() -> Void)?
    let onSelect: (String) -> Void

    static func == (lhs: Self, rhs: Self) -> Bool {
        lhs.title == rhs.title
            && lhs.subtitle == rhs.subtitle
            && lhs.selectedDisplayLabel == rhs.selectedDisplayLabel
            && lhs.snapshot == rhs.snapshot
            && lhs.isDisabled == rhs.isDisabled
    }

    var body: some View {
        HStack(spacing: 6) {
            VStack(alignment: .leading, spacing: 2) {
                Text(title)
                    .lineLimit(1)
                    .minimumScaleFactor(0.84)
                if let subtitle {
                    Text(subtitle)
                        .font(.caption)
                        .foregroundColor(.secondary)
                }
            }
            .layoutPriority(1)

            Spacer(minLength: 6)

            StableModelMenuButton(
                accessibilityRowTitle: title,
                selectedDisplayLabel: selectedDisplayLabel,
                snapshot: snapshot,
                isDisabled: isDisabled,
                onMenuWillDisplay: onMenuWillDisplay,
                onSelect: onSelect
            )
        }
    }
}

private final class StableMenuUIButton: UIButton {
    private(set) var isMenuPresented: Bool = false
    private var presentationGeneration: UInt64 = 0
    private var appliedTitle: String?
    private var appliedSnapshot: FavoriteModelMenuSnapshot?
    private var pendingSnapshot: FavoriteModelMenuSnapshot?
    var onMenuWillDisplay: (() -> Void)?
    var onSelect: ((String) -> Void)?

    override init(frame: CGRect) {
        super.init(frame: frame)
        showsMenuAsPrimaryAction = true
        changesSelectionAsPrimaryAction = false
        preferredMenuElementOrder = .fixed
        contentHorizontalAlignment = .trailing
        setContentHuggingPriority(.required, for: .horizontal)
        setContentCompressionResistancePriority(.defaultLow, for: .horizontal)
        setContentHuggingPriority(.required, for: .vertical)
    }

    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    override func point(inside point: CGPoint, with event: UIEvent?) -> Bool {
        let expanded = bounds.inset(by: UIEdgeInsets(top: -10, left: -16, bottom: -10, right: -8))
        return expanded.contains(point)
    }

    func applyTitle(_ title: String, accessibilityRowTitle: String, isDisabled: Bool) {
        isEnabled = !isDisabled
        alpha = isDisabled ? 0.5 : 1.0
        accessibilityLabel = "\(accessibilityRowTitle), \(title)"
        guard appliedTitle != title else { return }
        appliedTitle = title

        var config = UIButton.Configuration.plain()
        config.contentInsets = .zero
        config.imagePlacement = .trailing
        config.imagePadding = 4
        config.titleLineBreakMode = .byTruncatingTail
        config.baseForegroundColor = .secondaryLabel
        config.title = title
        config.titleTextAttributesTransformer = UIConfigurationTextAttributesTransformer { incoming in
            var out = incoming
            out.font = UIFont.preferredFont(forTextStyle: .body)
            out.foregroundColor = UIColor.secondaryLabel
            return out
        }
        let symbolConfig = UIImage.SymbolConfiguration(pointSize: 11, weight: .semibold)
        config.image = UIImage(systemName: "chevron.up.chevron.down", withConfiguration: symbolConfig)
        config.imageColorTransformer = UIConfigurationColorTransformer { _ in
            UIColor.secondaryLabel.withAlphaComponent(0.75)
        }
        configuration = config

        titleLabel?.numberOfLines = 1
        titleLabel?.adjustsFontForContentSizeCategory = true
        titleLabel?.adjustsFontSizeToFitWidth = true
        titleLabel?.minimumScaleFactor = 0.8
        titleLabel?.lineBreakMode = .byTruncatingTail
        invalidateIntrinsicContentSize()
    }

    func applyMenuSnapshot(_ snapshot: FavoriteModelMenuSnapshot) {
        guard snapshot != appliedSnapshot else {
            pendingSnapshot = nil
            return
        }
        if isMenuPresented {
            // 菜单展开期间绝不替换 `self.menu`，防止 UIKit 触发 updateVisibleMenu 导致列表跳回顶部。
            pendingSnapshot = snapshot
            return
        }
        commitMenuSnapshot(snapshot)
    }

    private func commitMenuSnapshot(_ snapshot: FavoriteModelMenuSnapshot) {
        appliedSnapshot = snapshot
        pendingSnapshot = nil
        menu = buildMenu(from: snapshot)
    }

    private func flushPendingMenuIfNeeded() {
        guard !isMenuPresented, let pending = pendingSnapshot else { return }
        pendingSnapshot = nil
        if pending != appliedSnapshot {
            commitMenuSnapshot(pending)
        }
    }

    private func buildMenu(from snapshot: FavoriteModelMenuSnapshot) -> UIMenu {
        var topChildren: [UIMenuElement] = []
        if let missingLabel = snapshot.missingSelectedLabel {
            let selectedID = snapshot.selectedID
            topChildren.append(
                UIAction(title: missingLabel, state: .on) { [weak self] _ in
                    self?.onSelect?(selectedID)
                }
            )
        }
        for section in snapshot.sections {
            let actions: [UIAction] = section.items.map { item in
                let itemID = item.id
                let isSelected = (itemID == snapshot.selectedID)
                return UIAction(title: item.label, state: isSelected ? .on : .off) { [weak self] _ in
                    self?.onSelect?(itemID)
                }
            }
            topChildren.append(
                UIMenu(title: section.title, options: .displayInline, children: actions)
            )
        }
        return UIMenu(title: "", children: topChildren)
    }

    override func contextMenuInteraction(
        _ interaction: UIContextMenuInteraction,
        willDisplayMenuFor configuration: UIContextMenuConfiguration,
        animator: (any UIContextMenuInteractionAnimating)?
    ) {
        super.contextMenuInteraction(interaction, willDisplayMenuFor: configuration, animator: animator)
        presentationGeneration &+= 1
        isMenuPresented = true
        onMenuWillDisplay?()
    }

    override func contextMenuInteraction(
        _ interaction: UIContextMenuInteraction,
        willEndFor configuration: UIContextMenuConfiguration,
        animator: (any UIContextMenuInteractionAnimating)?
    ) {
        super.contextMenuInteraction(interaction, willEndFor: configuration, animator: animator)
        let endGen = presentationGeneration
        let finishDismissal: @MainActor () -> Void = { [weak self] in
            guard let self, self.presentationGeneration == endGen else { return }
            self.isMenuPresented = false
            self.flushPendingMenuIfNeeded()
        }
        if let animator {
            animator.addCompletion {
                Task { @MainActor in
                    finishDismissal()
                }
            }
        } else {
            DispatchQueue.main.async {
                finishDismissal()
            }
        }
    }
}

private struct StableModelMenuButton: UIViewRepresentable {
    let accessibilityRowTitle: String
    let selectedDisplayLabel: String
    let snapshot: FavoriteModelMenuSnapshot
    let isDisabled: Bool
    let onMenuWillDisplay: (() -> Void)?
    let onSelect: (String) -> Void

    func makeUIView(context: Context) -> StableMenuUIButton {
        let button = StableMenuUIButton(frame: .zero)
        button.onMenuWillDisplay = onMenuWillDisplay
        button.onSelect = onSelect
        button.applyTitle(selectedDisplayLabel, accessibilityRowTitle: accessibilityRowTitle, isDisabled: isDisabled)
        button.applyMenuSnapshot(snapshot)
        return button
    }

    func updateUIView(_ uiView: StableMenuUIButton, context: Context) {
        uiView.onMenuWillDisplay = onMenuWillDisplay
        uiView.onSelect = onSelect
        uiView.applyTitle(selectedDisplayLabel, accessibilityRowTitle: accessibilityRowTitle, isDisabled: isDisabled)
        uiView.applyMenuSnapshot(snapshot)
    }

    func sizeThatFits(_ proposal: ProposedViewSize, uiView: StableMenuUIButton, context: Context) -> CGSize? {
        let maxW = proposal.width ?? .greatestFiniteMagnitude
        let maxH = proposal.height ?? .greatestFiniteMagnitude
        let fitting = uiView.sizeThatFits(CGSize(width: maxW, height: maxH))
        let width = proposal.width.map { min(fitting.width, $0) } ?? fitting.width
        return CGSize(width: max(0, width), height: max(22, fitting.height))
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

// MARK: - 隐私政策与开源许可

private struct PrivacyPolicySheet: View {
    let onOpenWeb: (URL) -> Void

    var body: some View {
        NavigationStack {
            List {
                Section(header: Text("数据收集与连接方式")) {
                    Text("Multigravity 不包含任何第三方广告 SDK、行为追踪或开发者云端遥测服务。所有会话消息、项目文件与终端输出仅在您的 iOS 设备与您手动配对的自托管网关之间直接传输。")
                        .font(.subheadline)
                        .foregroundColor(.secondary)
                        .padding(.vertical, 4)
                }

                Section(header: Text("本地存储")) {
                    Text("设备仅在本地保存网关主机地址、TLS 选项、配对鉴权凭证以及会话/UI 偏好缓存。您可以随时在设置中清空缓存或解除配对。")
                        .font(.subheadline)
                        .foregroundColor(.secondary)
                        .padding(.vertical, 4)
                }

                Section(header: Text("系统权限用途")) {
                    Text("相机仅用于扫描配对二维码；本地网络仅用于发现与连接局域网/VPN 网关；麦克风与语音识别仅用于语音输入；相册仅用于选取附件或保存图片。")
                        .font(.subheadline)
                        .foregroundColor(.secondary)
                        .padding(.vertical, 4)
                }

                Section(header: Text("演示模式")) {
                    Text("开启演示模式时，所有示例工程与会话均在设备本地离线生成，不会发起网络请求。")
                        .font(.subheadline)
                        .foregroundColor(.secondary)
                        .padding(.vertical, 4)
                }

                Section {
                    Button {
                        if let url = URL(string: "https://github.com/GHSaiMo/antigravity-mobile/blob/main/PRIVACY.md") {
                            onOpenWeb(url)
                        }
                    } label: {
                        HStack {
                            Text("在浏览器中查看完整英文/中文隐私政策")
                            Spacer()
                            Image(systemName: "arrow.up.right.square")
                                .font(.caption)
                                .foregroundColor(.secondary)
                        }
                    }
                }
            }
            .navigationTitle("隐私政策")
            .navigationBarTitleDisplayMode(.inline)
        }
        .presentationDragIndicator(.visible)
    }
}

private struct OpenSourceLicensesSheet: View {
    private let items: [(name: String, license: String, summary: String)] = [
        ("Multigravity", "MIT License", "Copyright (c) 2026 Multigravity Contributors"),
        ("ZLPhotoBrowser", "MIT License", "Lightweight iOS photo picker framework used for attachment selection."),
        ("Mermaid", "MIT License", "Diagram and flowchart rendering engine bundled for offline preview."),
        ("highlight.js", "BSD-3-Clause License", "Syntax highlighting library used in code and file preview."),
        ("Bark Sounds", "MIT License", "Notification alert sound effects by Finb/Bark.")
    ]

    var body: some View {
        NavigationStack {
            List {
                ForEach(items, id: \.name) { item in
                    VStack(alignment: .leading, spacing: 4) {
                        HStack {
                            Text(item.name)
                                .font(.headline)
                            Spacer()
                            Text(item.license)
                                .font(.caption)
                                .foregroundColor(.secondary)
                                .padding(.horizontal, 8)
                                .padding(.vertical, 2)
                                .background(Color.secondary.opacity(0.12))
                                .clipShape(Capsule())
                        }
                        Text(item.summary)
                            .font(.subheadline)
                            .foregroundColor(.secondary)
                    }
                    .padding(.vertical, 4)
                }
            }
            .navigationTitle("开源许可")
            .navigationBarTitleDisplayMode(.inline)
        }
        .presentationDragIndicator(.visible)
    }
}

private struct AgentPermissionSettingsView: View {
    @Bindable var settings = AppSettings.shared
    @Binding var confirmedPermissionPreset: String
    @State private var showTurboConfirm = false
    let onApplyPreset: (String) -> Void

    private struct PresetOption: Identifiable {
        let id: String
        let title: String
        let subtitle: String
        let icon: String
        let tint: Color
    }

    private var presetOptions: [PresetOption] {
        [
            PresetOption(
                id: "strict",
                title: String(localized: "请求审批 (沙箱)"),
                subtitle: String(localized: "沙箱内自动运行命令，敏感操作前询问"),
                icon: "lock.shield",
                tint: .teal
            ),
            PresetOption(
                id: "auto",
                title: String(localized: "智能自动 (沙箱)"),
                subtitle: String(localized: "在终端沙箱保护下自动推进"),
                icon: "sparkles",
                tint: .indigo
            ),
            PresetOption(
                id: "turbo",
                title: String(localized: "全自动 (无沙箱)"),
                subtitle: String(localized: "关闭终端沙箱并自动放行命令与跨区写入"),
                icon: "bolt.shield",
                tint: .orange
            )
        ]
    }

    var body: some View {
        Form {
            Section(
                header: Text("全局默认权限"),
                footer: Text("同步作用于电脑端所有未单独覆盖权限的会话。进入单个对话后，长按右上角工具按钮可按需单独调整该对话权限。")
            ) {
                ForEach(presetOptions) { opt in
                    let normalizedConfirmed = (confirmedPermissionPreset == "default" || confirmedPermissionPreset == "sandbox") ? "strict" : confirmedPermissionPreset
                    let isSelected = normalizedConfirmed == opt.id
                    Button {
                        guard !isSelected else { return }
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        if opt.id == "turbo" {
                            showTurboConfirm = true
                        } else {
                            onApplyPreset(opt.id)
                        }
                    } label: {
                        HStack(spacing: 12) {
                            Image(systemName: opt.icon)
                                .font(.system(size: 16, weight: .medium))
                                .foregroundColor(opt.tint)
                                .frame(width: 24)
                            VStack(alignment: .leading, spacing: 2) {
                                Text(opt.title)
                                    .font(.body)
                                    .foregroundColor(opt.id == "turbo" && isSelected ? .orange : .primary)
                                Text(opt.subtitle)
                                    .font(.caption)
                                    .foregroundColor(.secondary)
                            }
                            Spacer()
                            if isSelected {
                                Image(systemName: "checkmark")
                                    .font(.system(size: 14, weight: .semibold))
                                    .foregroundColor(opt.id == "turbo" ? .orange : .indigo)
                            }
                        }
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                }
            }
        }
        .navigationTitle("Agent 权限模式")
        .navigationBarTitleDisplayMode(.inline)
        .alert("开启全自动 (无沙箱)？", isPresented: $showTurboConfirm) {
            Button("取消", role: .cancel) {}
            Button("确认开启", role: .destructive) {
                onApplyPreset("turbo")
            }
        } message: {
            Text("开启后 Agent 将关闭终端沙箱并自动执行命令与工作区外写入（同步作用于桌面端全部会话）。日常离席推荐改用「智能自动 (沙箱)」。")
        }
    }
}

// MARK: - 已配对主机二级管理页

private struct PairedHostsSettingsView: View {
    @State private var store = GatewayProfileStore.shared
    @State private var settings = AppSettings.shared
    let onAddGateway: () -> Void
    let onDismissSettings: () -> Void

    @State private var gatewayToRename: GatewayProfile? = nil
    @State private var gatewayRenameText: String = ""
    @State private var showRenameAlert: Bool = false
    @State private var gatewayToRemove: GatewayProfile? = nil
    @State private var showRemoveAlert: Bool = false
    @State private var copiedToastText: String? = nil
    @State private var toastTask: Task<Void, Never>? = nil

    private var cameraRestricted: Bool {
        AVCaptureDevice.authorizationStatus(for: .video) == .restricted
    }

    var body: some View {
        let profiles = store.profiles
        let isMulti = profiles.count > 1

        Form {
            Section(
                header: Text(isMulti ? String(localized: "已配对主机（\(profiles.count)）", locale: AppUILanguage.westernDigitLocale) : String(localized: "已配对主机")),
                footer: Text(
                    isMulti
                        ? String(localized: "轻点主机即可切换当前连接；点击右侧「⋯」可重命名、复制设备 ID 或移除该主机。")
                        : String(localized: "当前已连接此电脑。点击右侧「⋯」可重命名主机或复制设备 ID。")
                )
            ) {
                if profiles.isEmpty && settings.isPaired {
                    legacySingleHostRow
                } else {
                    ForEach(profiles) { profile in
                        hostRow(profile: profile)
                    }
                }
            }

            Section(
                footer: Text(
                    isMulti
                        ? String(localized: "绑定多台主机后，在首页长按或左右轻扫顶部标题也可快速切换主机。")
                        : String(localized: "一台手机可同时配对多台电脑。添加第 2 台主机后，在首页长按或左右轻扫顶部标题即可快速切换。")
                )
            ) {
                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    onAddGateway()
                } label: {
                    HStack(spacing: 10) {
                        Image(systemName: "plus.circle.fill")
                            .font(.system(size: 18, weight: .semibold))
                            .foregroundColor(.indigo)
                        Text("添加新主机")
                            .font(.system(size: 16, weight: .medium))
                            .foregroundColor(.indigo)
                            .lineLimit(1)
                            .minimumScaleFactor(0.85)
                            .layoutPriority(1)
                        Spacer(minLength: 8)
                        Text(cameraRestricted ? String(localized: "链接配对") : String(localized: "扫码或链接配对"))
                            .font(.system(size: 13))
                            .foregroundColor(.secondary)
                            .lineLimit(1)
                            .minimumScaleFactor(0.85)
                    }
                    .padding(.vertical, 2)
                    .contentShape(Rectangle())
                }
            }
        }
        .navigationTitle("已配对主机")
        .navigationBarTitleDisplayMode(.inline)
        .overlay(alignment: .bottom) {
            if let toast = copiedToastText {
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
                .padding(.bottom, 22)
                .transition(.move(edge: .bottom).combined(with: .opacity))
            }
        }
        .animation(.spring(response: 0.28, dampingFraction: 0.85), value: copiedToastText)
        .onAppear {
            if store.profiles.count > 1 {
                store.refreshInactiveSummaries(force: false, minInterval: 20.0)
            }
        }
        .onDisappear {
            toastTask?.cancel()
            toastTask = nil
        }
        .alert("重命名主机", isPresented: $showRenameAlert) {
            TextField("输入主机名称", text: $gatewayRenameText)
            Button("取消", role: .cancel) {
                gatewayToRename = nil
            }
            Button("保存") {
                if let target = gatewayToRename {
                    store.renameProfile(id: target.id, newName: gatewayRenameText)
                }
                gatewayToRename = nil
            }
        }
        .alert("移除主机", isPresented: $showRemoveAlert) {
            Button("取消", role: .cancel) {
                gatewayToRemove = nil
            }
            Button("移除", role: .destructive) {
                if let target = gatewayToRemove {
                    UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                    if target.id == store.activeProfileId {
                        let hasRemaining = settings.unpairActiveProfile()
                        if !hasRemaining {
                            CacheManager.shared.clearCache()
                            DocumentCacheManager.shared.clearCache()
                            NotificationCenter.default.post(
                                name: .deviceTokenRevoked,
                                object: nil,
                                userInfo: ["epoch": GatewayRuntimeState.shared.epoch]
                            )
                            onDismissSettings()
                        }
                    } else {
                        store.removeProfile(id: target.id)
                    }
                }
                gatewayToRemove = nil
            }
        } message: {
            if let target = gatewayToRemove {
                Text(String(localized: "确定移除「\(target.resolvedDisplayName)」吗？将通知该网关解绑此设备并清除该主机的本地缓存。"))
            }
        }
    }

    @ViewBuilder
    private func hostRow(profile: GatewayProfile) -> some View {
        let isActive = store.activeProfileId == profile.id
        let summary = store.summaries[profile.id]
        let devId = resolvedDeviceId(for: profile, isActive: isActive)
        let subtitle = hostSubtitle(for: profile)

        HStack(spacing: 10) {
            Button {
                guard !isActive else { return }
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                let switched = GatewaySwitcher.shared.switchTo(profileId: profile.id, showToast: true)
                if switched {
                    onDismissSettings()
                }
            } label: {
                HStack(spacing: 12) {
                    ZStack {
                        RoundedRectangle(cornerRadius: 8, style: .continuous)
                            .fill(isActive ? Color.indigo.opacity(0.16) : Color.primary.opacity(0.06))
                            .frame(width: 34, height: 34)
                        Image(systemName: profile.platformIconName)
                            .font(.system(size: 15, weight: .semibold))
                            .foregroundColor(isActive ? .indigo : .secondary)
                    }

                    VStack(alignment: .leading, spacing: 3) {
                        HStack(spacing: 5) {
                            Text(profile.resolvedDisplayName)
                                .font(.system(size: 15.5, weight: isActive ? .semibold : .medium))
                                .foregroundColor(.primary)
                                .lineLimit(1)
                                .truncationMode(.tail)
                            if isActive {
                                Image(systemName: "checkmark")
                                    .font(.system(size: 11, weight: .bold))
                                    .foregroundColor(.indigo)
                            }
                        }
                        if !subtitle.isEmpty {
                            Text(subtitle)
                                .font(.system(size: 12))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .truncationMode(.middle)
                        }
                        if let devId, !devId.isEmpty {
                            Text("\(String(localized: "设备 ID")): \(abbreviatedDeviceId(devId))")
                                .font(.system(size: 11.5, design: .monospaced))
                                .foregroundColor(.secondary.opacity(0.85))
                                .lineLimit(1)
                        }
                    }

                    Spacer(minLength: 4)

                    if isActive {
                        Text("当前")
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundColor(.green)
                            .padding(.horizontal, 7)
                            .padding(.vertical, 2.5)
                            .background(Capsule().fill(Color.green.opacity(0.14)))
                            .fixedSize()
                    } else {
                        inactiveStatusView(summary: summary)
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)

            Image(systemName: "ellipsis")
                .font(.system(size: 13, weight: .semibold))
                .foregroundColor(.secondary)
                .frame(width: 28, height: 32)
                .accessibilityHidden(true)
                .overlay {
                    Menu {
                        Button {
                            gatewayToRename = profile
                            gatewayRenameText = profile.resolvedDisplayName
                            showRenameAlert = true
                        } label: {
                            Label(String(localized: "重命名主机"), systemImage: "pencil")
                        }

                        if let devId, !devId.isEmpty {
                            Button {
                                copyDeviceId(devId)
                            } label: {
                                Label(String(localized: "复制设备 ID"), systemImage: "doc.on.doc")
                            }
                        }

                        Divider()

                        Button(role: .destructive) {
                            gatewayToRemove = profile
                            showRemoveAlert = true
                        } label: {
                            Label(String(localized: "移除此主机"), systemImage: "trash")
                        }
                        .accessibilityIdentifier("mgy_destructive_remove_gateway")
                    } label: {
                        Color.primary.opacity(0.001)
                            .frame(width: 28, height: 32)
                            .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .frame(width: 28, height: 32)
                    .accessibilityLabel(String(localized: "更多操作"))
                }
                .frame(width: 28, height: 32)
                .fixedSize()
                .layoutPriority(1)
        }
        .padding(.vertical, 3)
    }

    @ViewBuilder
    private var legacySingleHostRow: some View {
        let devId = settings.deviceID
        HStack(spacing: 12) {
            ZStack {
                RoundedRectangle(cornerRadius: 8, style: .continuous)
                    .fill(Color.indigo.opacity(0.16))
                    .frame(width: 34, height: 34)
                Image(systemName: "desktopcomputer")
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundColor(.indigo)
            }
            VStack(alignment: .leading, spacing: 3) {
                Text(settings.gatewayPlatformDisplayName)
                    .font(.system(size: 15.5, weight: .semibold))
                    .foregroundColor(.primary)
                if let devId, !devId.isEmpty {
                    Text("\(String(localized: "设备 ID")): \(abbreviatedDeviceId(devId))")
                        .font(.system(size: 11.5, design: .monospaced))
                        .foregroundColor(.secondary.opacity(0.85))
                        .lineLimit(1)
                }
            }
            Spacer()
            if let devId, !devId.isEmpty {
                Button {
                    copyDeviceId(devId)
                } label: {
                    Image(systemName: "doc.on.doc")
                        .font(.system(size: 13))
                        .foregroundColor(.secondary)
                }
                .buttonStyle(.borderless)
                .accessibilityLabel(String(localized: "复制设备 ID"))
            }
        }
        .padding(.vertical, 3)
    }

    @ViewBuilder
    private func inactiveStatusView(summary: GatewaySummarySnapshot?) -> some View {
        if let summary {
            if !summary.isReachable {
                Text("离线")
                    .font(.system(size: 11, weight: .medium))
                    .foregroundColor(.secondary)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 2)
                    .background(Capsule().fill(Color.primary.opacity(0.06)))
                    .fixedSize()
            } else if summary.isRefreshing && summary.updatedAt == .distantPast {
                ProgressView()
                    .controlSize(.mini)
                    .tint(.secondary)
            } else if summary.actionCount > 0 {
                Text(String(localized: "\(summary.actionCount) 待确认", locale: AppUILanguage.westernDigitLocale))
                    .font(.system(size: 11, weight: .semibold).monospacedDigit())
                    .foregroundColor(.orange)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 2.5)
                    .background(Capsule().fill(Color.orange.opacity(0.14)))
                    .fixedSize()
            } else if summary.runningCount > 0 {
                Text(String(localized: "\(summary.runningCount) 工作中", locale: AppUILanguage.westernDigitLocale))
                    .font(.system(size: 11, weight: .semibold).monospacedDigit())
                    .foregroundColor(.blue)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 2.5)
                    .background(Capsule().fill(Color.blue.opacity(0.14)))
                    .fixedSize()
            } else if summary.unreadCount > 0 {
                Text(String(localized: "\(summary.unreadCount) 未读", locale: AppUILanguage.westernDigitLocale))
                    .font(.system(size: 11, weight: .semibold).monospacedDigit())
                    .foregroundColor(.indigo)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 2.5)
                    .background(Capsule().fill(Color.indigo.opacity(0.14)))
                    .fixedSize()
            } else if summary.updatedAt != .distantPast {
                Text("空闲")
                    .font(.system(size: 11, weight: .medium))
                    .foregroundColor(.secondary)
                    .fixedSize()
            }
        }
    }

    private func resolvedDeviceId(for profile: GatewayProfile, isActive: Bool) -> String? {
        if let id = KeychainHelper.shared.read(key: .deviceID, profileId: profile.id), !id.isEmpty {
            return id
        }
        return isActive ? settings.deviceID : nil
    }

    private func abbreviatedDeviceId(_ raw: String) -> String {
        guard raw.count > 18 else { return raw }
        return "\(raw.prefix(10))...\(raw.suffix(4))"
    }

    private func hostSubtitle(for profile: GatewayProfile) -> String {
        let platformLabel: String = {
            switch profile.platform?.lowercased() {
            case "darwin", "macos", "mac": return "macOS"
            case "windows", "win": return "Windows"
            case "linux": return "Linux"
            default: return ""
            }
        }()
        let hostText: String = {
            let candidates = [
                profile.lanServerURL,
                profile.customServerURL,
                profile.activeServerURL,
                profile.primaryCloudURL,
                profile.rawServerURL
            ]
            for raw in candidates {
                guard let trimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines),
                      !trimmed.isEmpty,
                      let url = AppSettings.normalize(raw: trimmed),
                      let host = url.host,
                      !host.isEmpty else {
                    continue
                }
                return host
            }
            return ""
        }()
        if !platformLabel.isEmpty && !hostText.isEmpty {
            return "\(platformLabel) · \(hostText)"
        }
        return !platformLabel.isEmpty ? platformLabel : hostText
    }

    private func copyDeviceId(_ id: String) {
        UIPasteboard.general.string = id
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        toastTask?.cancel()
        copiedToastText = String(localized: "已复制设备 ID")
        toastTask = Task { @MainActor in
            try? await Task.sleep(nanoseconds: 1_800_000_000)
            guard !Task.isCancelled else { return }
            copiedToastText = nil
        }
    }
}

extension SettingsSheet {
    @ViewBuilder
    fileprivate var settingsSearchResultsSection: some View {
        let q = settingsSearchQuery.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let entries: [(id: String, title: String, keywords: String)] = {
            var list: [(id: String, title: String, keywords: String)] = [
                ("homeList", String(localized: "首页界面"), "home interface home list title quota group workspace folder status filter git branch pace cursor host 首页 界面 列表 标题 配额 分组 工作区 状态 筛选 分支 标签 配额条 匀速 刻度 主机名"),
                ("chatInterface", String(localized: "对话界面"), "chat interface task assist overview hub top bar badge floating pill bottom bar tool details context meter launchpad model picker quota window 对话 界面 任务辅助 顶栏徽标 悬浮胶囊 概览 浮层 底部任务栏 工具 详情 上下文 胶囊 启动台 模型 余量 窗口"),
                ("inputInteraction", String(localized: "输入与交互"), "input interaction floating composer glass attachment popover permission chip voice call dictation queue merge confirm stop 输入 交互 悬浮输入框 气泡 附件 权限胶囊 语音 通话 听写 队列 合并 停止 二次确认"),
                ("perm", String(localized: "Agent 权限模式"), "permission preset request review auto turbo sandbox 权限 审批 沙箱 全自动"),
                ("mcp", String(localized: "MCP 工具与技能看板"), "mcp skills plugins automations 技能 插件 定时任务"),
                ("ai", String(localized: "AI 辅助与生命周期 Hooks"), "ai assist hooks prompt rehydrate engine api key 钩子 回灌 提示词 智能辅助 推理引擎"),
                ("liveActivity", String(localized: "灵动岛与实时活动"), "live activity dynamic island lock screen stop approve button summary 灵动岛 实时活动 锁屏 停止 审批 按钮 标题 摘要"),
                ("alerts", String(localized: "提醒内容"), ExternalPushChannelType.isSimplifiedChineseLocale
                    ? "notification alert push bark feishu dingtalk webhook 通知 提醒 推送 外部推送 飞书 钉钉"
                    : "notification alert push telegram discord slack webhook 通知 提醒 推送 外部推送"),
                ("sounds", String(localized: "通知提示音"), "sound ringtone audio 提示音 声音 铃声"),
                ("network", String(localized: "网络连接与诊断"), "network lan custom url probe diagnostics 网络 诊断 局域网 测速"),
                ("files", String(localized: "文件与存储"), "files storage cache preview download 文件 存储 缓存 预览 下载"),
                ("tips", String(localized: "功能速查与手势指南"), "tips gestures guide help 手势 技巧 指南"),
            ]
            if aiAssist.shouldShowSmartTranslation {
                list.insert(
                    ("translate", String(localized: "智能翻译"), "smart translation translate title outline status step swarm voice logs 翻译 智能翻译 标题 导轨 状态 步骤 蜂群 通话摘要 日志 诊断"),
                    at: 6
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
                    case "homeList":
                        NavigationLink(item.title) {
                            HomeListSettingsView()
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
