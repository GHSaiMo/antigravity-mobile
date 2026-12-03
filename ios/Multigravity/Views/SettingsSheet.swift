import ActivityKit
import SwiftUI
import UIKit
import UserNotifications

public struct SettingsSheet: View {
    @Environment(\.dismiss) private var dismiss
    @Environment(\.openURL) private var openURL
    @State private var settings = AppSettings.shared
    @State private var connectionManager = ConnectionManager.shared
    @State private var pushManager = PushNotificationManager.shared
    @State private var aiAssist = AIAssistManager.shared
    @State private var showClearCacheAlert: Bool = false
    @State private var showUnpairAlert: Bool = false
    @State private var lanAddress: String = ""
    @State private var customAddress: String = ""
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
    @State private var maxPreviewMB: Int = 50
    @State private var maxDownloadMB: Int = 0
    public let linkMonitor: ConversationEventsClient?
    
    public init(linkMonitor: ConversationEventsClient? = nil) {
        self.linkMonitor = linkMonitor
    }
    
    public var body: some View {
        NavigationStack {
            Form {
                // MARK: - 1. 设备配对与鉴权
                let gwStore = GatewayProfileStore.shared
                let showHostInSettings = settings.isPaired && !settings.isDemoMode && gwStore.hasMultipleGateways
                let activeHostLabel = gwStore.activeProfile?.resolvedDisplayName ?? settings.gatewayPlatformDisplayName
                Section(
                    header: Text("设备配对"),
                    footer: Text(settings.isDemoMode
                                 ? String(localized: "当前为演示模式，数据均为模拟，不会连接任何电脑。")
                                 : (showHostInSettings
                                    ? String(localized: "管理当前设备与「\(activeHostLabel)」的配对状态。")
                                    : String(localized: "管理当前设备与 \(settings.gatewayPlatformDisplayName) 的配对状态。")))
                ) {
                    HStack {
                        Text("配对状态")
                        Spacer()
                        if settings.isPaired {
                            HStack(spacing: 4) {
                                Image(systemName: "checkmark.circle.fill")
                                    .foregroundColor(.green)
                                    .font(.system(size: 14))
                                Text(settings.isDemoMode
                                     ? String(localized: "演示模式")
                                     : (showHostInSettings
                                        ? String(localized: "已配对 · \(activeHostLabel)")
                                        : String(localized: "已配对")))
                                    .foregroundColor(.secondary)
                                    .lineLimit(1)
                                    .truncationMode(.tail)
                            }
                        } else {
                            Text("未配对")
                                .foregroundColor(.secondary)
                        }
                    }
                    
                    if let id = settings.deviceID {
                        HStack {
                            Text("设备 ID")
                            Spacer()
                            Text(id)
                                .font(.system(size: 13, design: .monospaced))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .truncationMode(.middle)
                        }
                    }
                    
                    Button(role: .destructive, action: {
                        showUnpairAlert = true
                    }) {
                        Text(settings.isDemoMode ? String(localized: "退出演示模式") : String(localized: "解除设备配对"))
                    }
                }
                
                // MARK: - 2. 网络 (实时连接状态 + 局域网与自定义平铺，主域名后台智能路由)
                Section(
                    header: Text("网络"),
                    footer: Text("配置局域网或自定义节点直连地址（如 Tailscale/VPN/DDNS）。点击「保存」即可保存并立即测速探活。")
                ) {
                    NavigationLink {
                        NetworkDiagnosticsSettingsView(linkMonitor: linkMonitor)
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
                            .onSubmit {
                                saveCustomAddress()
                            }
                    }
                    .padding(.vertical, 2)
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
                }
                
                // MARK: - 4. 扩展与能力
                Section(
                    header: Text("扩展与能力"),
                    footer: Text("配置 Agent 权限模式、查看 MCP 工具与技能，并按需开启智能翻译、提示词建议与压缩后上下文回灌。")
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
                            Image(systemName: "chevron.right")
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
                            Text(aiAssist.summaryText)
                                .font(.subheadline)
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .minimumScaleFactor(0.85)
                        }
                    }
                }
                .task {
                    await aiAssist.fetchStatus()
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
                        HStack {
                            Text("通知提示音")
                                .layoutPriority(1)
                            Spacer(minLength: 8)
                            Text(notificationSoundSummary)
                                .font(.subheadline)
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .minimumScaleFactor(0.8)
                        }
                    }
                }
                .task {
                    await pushManager.fetchAlertPreferences()
                }
                
                // MARK: - 5. 外观与主题
                Section(
                    header: Text("外观与主题"),
                    footer: Text("调整外观模式与字号缩放；点进「界面显示」与「额度显示」可按需自定义对话详情、启动台及配额指示。")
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
                        InterfaceDisplaySettingsView()
                    } label: {
                        HStack(spacing: 8) {
                            Text("界面显示")
                                .lineLimit(1)
                                .layoutPriority(1)
                            Spacer(minLength: 8)
                            Text(interfaceDisplaySummary)
                                .font(.subheadline)
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .minimumScaleFactor(0.85)
                        }
                    }

                    NavigationLink {
                        QuotaDisplaySettingsView()
                    } label: {
                        HStack(spacing: 8) {
                            Text("额度显示")
                                .lineLimit(1)
                                .layoutPriority(1)
                            Spacer(minLength: 8)
                            Text(quotaDisplaySummary)
                                .font(.subheadline)
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .minimumScaleFactor(0.85)
                        }
                    }
                }

                // MARK: - 5a. 实时语音对话
                Section(
                    header: Text("语音"),
                    footer: Text("开启后，输入框为空且空闲时右侧按钮支持单击实时双工语音通话、长按原生流式语音听写。")
                ) {
                    Toggle("实时语音对话", isOn: $settings.enableVoiceMode)
                        .onChange(of: settings.enableVoiceMode) { _, enabled in
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            if !enabled && VoiceCallManager.shared.isInCall {
                                VoiceCallManager.shared.endCall()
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

                // MARK: - 6.5 文件传输限额（跨端同步 /gateway/file-limits）
                if settings.isPaired && !settings.isDemoMode {
                    Section(
                        header: Text("文件传输限额"),
                        footer: Text("与桌面端和网页端共享同一套限额。超过在线预览上限的文件将提示直接下载，避免占用客户端内存。")
                    ) {
                        Picker("在线预览上限", selection: $maxPreviewMB) {
                            Text("20 MB").tag(20)
                            Text("50 MB").tag(50)
                            Text("100 MB").tag(100)
                            Text("200 MB").tag(200)
                            Text("500 MB").tag(500)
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
                            Text("200 MB").tag(200)
                            Text("500 MB").tag(500)
                            Text("1 GB").tag(1024)
                            Text("2 GB").tag(2048)
                            Text("不限制").tag(0)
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

                // MARK: - 7. 存储 (整体下移一行，放在关于的上面)
                Section(
                    header: Text("存储"),
                    footer: Text("清除本地缓存的会话与文档数据，下次访问时将从网关重新拉取。")
                ) {
                    Button(role: .destructive, action: {
                        showClearCacheAlert = true
                    }) {
                        Text("清空本地缓存")
                    }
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
                        Text(Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String ?? "1.3.0")
                            .foregroundColor(.secondary)
                    }
                    if settings.isPaired && !settings.isDemoMode {
                        let anyHostUpdate = (desktopUpdateStatus?.hasUpdate == true) || (gatewayUpdateStatus?.hasUpdate == true)
                        let hasHostStatus = (desktopUpdateStatus != nil) || (gatewayUpdateStatus != nil)
                        NavigationLink {
                            DesktopUpdateSheet(
                                initialStatus: desktopUpdateStatus,
                                initialGatewayStatus: gatewayUpdateStatus,
                                onStatusUpdated: { dStatus, gStatus in
                                    if let dStatus { desktopUpdateStatus = dStatus }
                                    if let gStatus { gatewayUpdateStatus = gStatus }
                                }
                            )
                        } label: {
                            HStack(spacing: 6) {
                                Text("宿主机更新")
                                Spacer()
                                if anyHostUpdate {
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
                            Image(systemName: "chevron.right")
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
                            Image(systemName: "chevron.right")
                                .font(.caption)
                                .foregroundColor(.secondary)
                        }
                    }
                }
            }
            .navigationTitle("设置")
            .navigationBarTitleDisplayMode(.inline)
            .presentationDragIndicator(.visible)
        }
        .presentationDragIndicator(.visible)
        .onAppear {
            lanAddress = settings.lanServerURL ?? ""
            customAddress = settings.customServerURL ?? ""
            let normCached = PermissionStateResponse.canonicalMode(from: settings.cachedPermissionPreset)
            permissionPreset = normCached
            confirmedPermissionPreset = normCached
        }
        .onDisappear {
            probeTask?.cancel()
            let normCustom = normalizeURLString(customAddress)
            if normCustom != (settings.customServerURL ?? "") {
                settings.customServerURL = normCustom.isEmpty ? nil : normCustom
            }
            let normLan = normalizeURLString(lanAddress)
            if normLan != (settings.lanServerURL ?? "") {
                settings.lanServerURL = normLan.isEmpty ? nil : normLan
            }
        }
        .task {
            DiagnosticLogStore.shared.setCurrentScreen("Settings")
            async let authRefresh: Void = pushManager.refreshAuthorizationStatus()
            _ = await connectionManager.probeEndpoints()
            await authRefresh

            guard !Task.isCancelled else { return }
            if let url = settings.serverURL {
                await modelCatalog.refresh(settings: settings, baseURL: url, force: true)
            }
            if let gwUrl = settings.gatewayURL {
                if let state = try? await APIClient.shared.fetchPermissionSettings(baseURL: gwUrl) {
                    settings.cachedPermissionPreset = state.effectiveMode
                    confirmedPermissionPreset = state.effectiveMode
                    permissionPreset = state.effectiveMode
                }
                if !settings.isDemoMode {
                    async let desktopUpd = try? APIClient.shared.fetchDesktopUpdateStatus(baseURL: gwUrl)
                    async let gwUpd = try? APIClient.shared.fetchGatewaySelfUpdateStatus(baseURL: gwUrl, refresh: false)
                    async let fileLim = try? APIClient.shared.fetchFileTransferLimits(baseURL: gwUrl)
                    await settings.syncUIPreferencesFromGateway(baseURL: gwUrl)
                    if let upd = await desktopUpd {
                        desktopUpdateStatus = upd
                    }
                    if let gUpd = await gwUpd {
                        gatewayUpdateStatus = gUpd
                    }
                    if let lim = await fileLim {
                        let validPreview = [20, 50, 100, 200, 500]
                        let validDownload = [200, 500, 1024, 2048, 0]
                        maxPreviewMB = validPreview.contains(lim.maxPreviewMB) ? lim.maxPreviewMB : 50
                        maxDownloadMB = validDownload.contains(lim.maxDownloadMB) ? lim.maxDownloadMB : 0
                    }
                }
            }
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
        settings.lanServerURL = normalized.isEmpty ? nil : normalized
        scheduleProbeEndpoints()
    }

    private func saveCustomAddress() {
        let normalized = normalizeURLString(customAddress)
        customAddress = normalized
        settings.customServerURL = normalized.isEmpty ? nil : normalized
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

    private var interfaceDisplaySummary: String {
        let workbenchCustomized = settings.groupConversationsByWorkspace
            || settings.showHomeStatusFilterBar
            || settings.showConversationBranchBadge
            || settings.useFloatingOverviewHub
            || settings.useGlassAttachmentPopover
        if workbenchCustomized {
            return String(localized: "自定义")
        }
        let states = [
            settings.showToolExecutionDetails,
            settings.showRunningTasksExpanded,
            settings.showAlwaysContextMeter,
            settings.newChatLaunchpadEnabled
        ]
        let count = states.filter { $0 }.count
        if count == states.count {
            return String(localized: "全部开启")
        } else if count == 0 {
            return String(localized: "全部关闭")
        }
        return String(localized: "已开 \(count)/\(states.count)")
    }

    private var quotaDisplaySummary: String {
        let pace = settings.weeklyPaceCursorEnabled
        let picker = settings.modelPickerQuotaEnabled
        let window = settings.modelPickerQuotaWeekly ? String(localized: "每周") : "5h"
        switch (pace, picker) {
        case (true, true):
            return "\(String(localized: "匀速")) · \(window)"
        case (true, false):
            return String(localized: "匀速游标")
        case (false, true):
            return "\(String(localized: "余量")) · \(window)"
        case (false, false):
            return String(localized: "已关闭")
        }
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
        return "\(completeName) · \(actionName)"
    }

    private var appShareURL: URL? {
        switch AppUILanguage.current {
        case .zhHans:
            return URL(string: "https://multigravity.app/zh.html")
        case .zhHant:
            return URL(string: "https://multigravity.app/zh-hant.html")
        case .ja:
            return URL(string: "https://multigravity.app/ja.html")
        case .en, .tr:
            return URL(string: "https://multigravity.app/")
        }
    }

    private var appShareMessage: String {
        String(localized: "推荐 Multigravity —— Google Antigravity 原生移动客户端，支持实时审批、任务进度与额度监控")
    }
}

// MARK: - 网络连接与诊断二级页

private struct NetworkStatusEntryRow: View {
    let settings: AppSettings
    let connectionManager: ConnectionManager
    let linkMonitor: ConversationEventsClient?

    var body: some View {
        TimelineView(.periodic(from: .now, by: 1)) { context in
            let summary = resolvedSummary(at: context.date)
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

    private func resolvedSummary(at now: Date) -> (dotColor: Color, text: String, textColor: Color) {
        if settings.isDemoMode {
            return (.green, String(localized: "演示模式"), .secondary)
        }
        guard settings.isPaired else {
            return (.gray, String(localized: "未配对"), .secondary)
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
                return (.green, "\(base)\(latencySuffix)", .secondary)
            case .attention:
                if monitor.desktopState == "down" {
                    return (.orange, String(localized: "电脑端未就绪"), .orange)
                }
                if !monitor.isConnected {
                    return (.orange, String(localized: "重连中"), .orange)
                }
                return (.orange, String(localized: "连接不稳"), .orange)
            case .disconnected:
                return (.red, String(localized: "未连接"), .red)
            case .unknown:
                if connectionManager.isProbing {
                    return (.gray, String(localized: "测速中..."), .secondary)
                }
                if let st = activeStatus, st.isReachable, let route {
                    return (.green, "\(route.shortLabel)\(latencySuffix)", .secondary)
                }
                return (.gray, String(localized: "连接中"), .secondary)
            }
        }

        if connectionManager.isProbing {
            return (.gray, String(localized: "测速中..."), .secondary)
        }
        if let st = activeStatus {
            if st.isReachable {
                let base = route?.shortLabel ?? String(localized: "已连接电脑")
                return (.green, "\(base)\(latencySuffix)", .secondary)
            }
            return (.red, String(localized: "未连接"), .red)
        }
        return (.gray, route?.shortLabel ?? String(localized: "连接中"), .secondary)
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
    @State private var settings = AppSettings.shared
    @State private var connectionManager = ConnectionManager.shared
    let linkMonitor: ConversationEventsClient?

    @State private var isReconnecting = false
    @State private var isRunningDiagnostic = false
    @State private var isCopyingDiagnostic = false
    @State private var diagnosticHops: [DiagnosticHopResult] = []
    @State private var copiedDiagnostic = false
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
        return seconds < 2 ? String(localized: "刚刚") : String(localized: "\(seconds) 秒前")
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
        if strictlyAvoidLan && item.isLanOnly {
            return (String(localized: "蜂窝已跳过"), .secondary)
        }
        if let status = connectionManager.endpointStatus(for: item.urlString) {
            if status.isReachable {
                let ms = max(1, Int(status.latencyMs.rounded()))
                if item.isActive {
                    return ("\(ms) ms", .green)
                }
                return (String(localized: "备用 · \(ms) ms"), .secondary)
            }
            let detail: String
            if let err = status.errorMessage, err.hasPrefix("HTTP ") {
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
                            copyDiagnosticReport(route: route)
                        } label: {
                            HStack(spacing: 6) {
                                if isCopyingDiagnostic {
                                    ProgressView()
                                        .controlSize(.small)
                                } else {
                                    Image(systemName: copiedDiagnostic ? "checkmark" : "doc.on.doc")
                                        .font(.system(size: 13.5, weight: .medium))
                                }
                                Text(copiedDiagnostic ? String(localized: "已复制诊断报告") : String(localized: "复制诊断报告"))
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

    private func triggerReconnectAndProbe() {
        guard !isReconnecting else { return }
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        isReconnecting = true
        Task {
            _ = await connectionManager.probeEndpoints(forceLanProbe: true)
            linkMonitor?.reconnect()
            isReconnecting = false
        }
    }

    private func runFullDiagnostic() {
        guard !isRunningDiagnostic else { return }
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        isRunningDiagnostic = true
        Task {
            diagnosticHops = await LinkDiagnosticRunner.runFullProbe()
            isRunningDiagnostic = false
        }
    }

    private func copyDiagnosticReport(route: GatewayRouteDescriptor?) {
        guard !isCopyingDiagnostic else { return }
        let routeSummary = route.map { "\($0.shortLabel) (\($0.hostDisplay)) · \($0.securityLabel)" } ?? ""
        isCopyingDiagnostic = true
        Task { @MainActor in
            _ = await DiagnosticLogStore.shared.copyFieldLogsToClipboard(
                routeSummaryOverride: routeSummary,
                probeHops: diagnosticHops
            )
            isCopyingDiagnostic = false
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            copiedDiagnostic = true
            try? await Task.sleep(nanoseconds: 1_800_000_000)
            copiedDiagnostic = false
        }
    }
}

// MARK: - 提醒内容二级页

private struct NotificationAlertsSettingsView: View {
    @State private var pushManager = PushNotificationManager.shared
    @State private var settings = AppSettings.shared

    private var stallThresholdMinutes: Int {
        let m = pushManager.alertPreferences.stallMinutes
        return m > 0 ? m : 8
    }

    var body: some View {
        Form {
            Section(
                header: Text("任务与会话提醒"),
                footer: Text("审批请求与 Agent 提问在推送开启时始终提醒，确保离席不漏批。")
            ) {
                alertToggleRow(
                    title: String(localized: "任务完成与失败"),
                    subtitle: String(localized: "任务执行完毕或异常终止时提醒"),
                    key: "task_completion",
                    isOn: pushManager.alertPreferences.taskCompletion
                )
                alertToggleRow(
                    title: String(localized: "长任务疑似卡死"),
                    subtitle: String(localized: "连续 \(stallThresholdMinutes) 分钟无新输出或步骤推进时提醒"),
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

            Section(
                header: Text("实时活动与灵动岛"),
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
        }
        .navigationTitle("提醒内容")
        .navigationBarTitleDisplayMode(.inline)
        .task {
            await pushManager.fetchAlertPreferences()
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

            if settings.notificationCompleteSound != "glass" || settings.notificationActionSound != "alarm" {
                Section {
                    Button {
                        settings.notificationActionSound = "alarm"
                        selectCompleteSound("glass")
                    } label: {
                        HStack {
                            Spacer()
                            Text("恢复默认提示音（叮叮 / 滴嘟）")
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

private struct InterfaceDisplaySettingsView: View {
    @State private var settings = AppSettings.shared

    private var workbenchSummary: String {
        let states = [
            settings.groupConversationsByWorkspace,
            settings.showHomeStatusFilterBar,
            settings.showConversationBranchBadge,
            settings.useFloatingOverviewHub,
            settings.useGlassAttachmentPopover
        ]
        let count = states.filter { $0 }.count
        if count == 0 {
            return String(localized: "已关闭")
        } else if count == states.count {
            return String(localized: "全部开启")
        }
        return String(localized: "已开 \(count)/\(states.count)")
    }

    var body: some View {
        Form {
            Section(
                footer: Text("默认关闭以保持极简移动端布局；点进开启后可一键启用或按需勾选工作区折叠分组、状态筛选、分支标签、概览浮层与气泡附件菜单。")
            ) {
                NavigationLink {
                    WorkbenchModeSettingsView()
                } label: {
                    HStack(spacing: 8) {
                        Text("工作台模式")
                            .lineLimit(1)
                            .layoutPriority(1)
                        Spacer(minLength: 8)
                        Text(workbenchSummary)
                            .font(.subheadline)
                            .foregroundColor(.secondary)
                            .lineLimit(1)
                            .minimumScaleFactor(0.85)
                    }
                }
            }

            Section("对话界面") {
                if !settings.useFloatingOverviewHub {
                    settingsDisplayToggle(
                        title: "底部任务辅助栏",
                        subtitle: "完整展示运行中的任务；关闭后单行折叠并保留终止按钮",
                        isOn: $settings.showRunningTasksExpanded
                    )
                }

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
        }
        .navigationTitle("界面显示")
        .navigationBarTitleDisplayMode(.inline)
    }
}

// MARK: - 工作台模式三级页

private struct WorkbenchModeSettingsView: View {
    @State private var settings = AppSettings.shared

    private var isWorkbenchEnabled: Binding<Bool> {
        Binding(
            get: {
                settings.groupConversationsByWorkspace
                    || settings.showHomeStatusFilterBar
                    || settings.showConversationBranchBadge
                    || settings.useFloatingOverviewHub
                    || settings.useGlassAttachmentPopover
            },
            set: { enabled in
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                withAnimation(.snappy(duration: 0.22, extraBounce: 0)) {
                    settings.groupConversationsByWorkspace = enabled
                    settings.showHomeStatusFilterBar = enabled
                    settings.showConversationBranchBadge = enabled
                    settings.useFloatingOverviewHub = enabled
                    settings.useGlassAttachmentPopover = enabled
                }
            }
        )
    }

    var body: some View {
        Form {
            Section(
                footer: Text("仅作用于当前设备，默认关闭以维持移动端极简布局；开启后自动勾选下方全部模块，也可按需单独调整。")
            ) {
                Toggle("工作台模式", isOn: isWorkbenchEnabled)
            }

            Section("首页列表") {
                settingsDisplayToggle(
                    title: "工作区折叠分组与抽屉",
                    subtitle: "按工作区折叠分组，启用顶部工具胶囊、左侧工作区抽屉与长按拖动排序",
                    isOn: $settings.groupConversationsByWorkspace
                )
                settingsDisplayToggle(
                    title: "状态快捷筛选条",
                    subtitle: "在首页顶部显示全部、运行中、待处理与草稿快捷筛选胶囊",
                    isOn: $settings.showHomeStatusFilterBar
                )
                settingsDisplayToggle(
                    title: "卡片 Git 分支标签",
                    subtitle: "在首页会话卡片上显示当前所属分支（如 main）",
                    isOn: $settings.showConversationBranchBadge
                )
            }

            Section("对话界面") {
                settingsDisplayToggle(
                    title: "右上角「概览」浮层",
                    subtitle: "将运行中任务、子代理与工具收纳至右上角「概览」浮层，释放底部正文阅读空间",
                    isOn: $settings.useFloatingOverviewHub
                )
                settingsDisplayToggle(
                    title: "轻量气泡附件菜单",
                    subtitle: "点 + 弹出轻巧玻璃气泡菜单，通过系统选择器选图，无需完整相册权限",
                    isOn: $settings.useGlassAttachmentPopover
                )
            }
        }
        .navigationTitle("工作台模式")
        .navigationBarTitleDisplayMode(.inline)
    }
}

// MARK: - 额度显示二级页

private struct QuotaDisplaySettingsView: View {
    @State private var settings = AppSettings.shared

    var body: some View {
        Form {
            Section("配额条") {
                settingsDisplayToggle(
                    title: "配额条匀速刻度针",
                    subtitle: "在首页与配额条上显示时间均速基准刻度针",
                    isOn: $settings.weeklyPaceCursorEnabled
                )
            }

            Section("模型选择器") {
                settingsDisplayToggle(
                    title: "模型选择器余量",
                    subtitle: "长按模型胶囊上滑时，在各模型右侧显示剩余百分比（低于 20% 标红）",
                    isOn: $settings.modelPickerQuotaEnabled
                )

                HStack(spacing: 8) {
                    Text("余量窗口")
                        .lineLimit(1)
                        .minimumScaleFactor(0.85)
                    Spacer(minLength: 8)
                    Picker("余量窗口", selection: $settings.modelPickerQuotaWeekly) {
                        Text("5h").tag(false)
                        Text("每周").tag(true)
                    }
                    .pickerStyle(.segmented)
                    .labelsHidden()
                    .frame(width: 140)
                    .onChange(of: settings.modelPickerQuotaWeekly) { _, _ in
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    }
                }
                .disabled(!settings.modelPickerQuotaEnabled)
                .opacity(settings.modelPickerQuotaEnabled ? 1.0 : 0.48)
            }
        }
        .navigationTitle("额度显示")
        .navigationBarTitleDisplayMode(.inline)
    }
}


// MARK: - 模型

extension SettingsSheet {
    fileprivate var favoriteModelFooter: String {
        if modelCatalog.isLoading && modelCatalog.catalog == nil { return String(localized: "正在读取可用模型...") }
        if modelCatalog.loadFailed && modelCatalog.catalog == nil {
            return String(localized: "暂时无法读取实时模型列表，可先从内置列表中选择模型；新会话默认使用首选模型，已有会话自动同步电脑端最新模型；短按模型胶囊切换首选与次选，长按可任选模型。")
        }
        return String(localized: "新会话默认使用首选模型，已有会话自动同步电脑端最新模型；短按模型胶囊切换首选与次选，长按可任选模型。")
    }

    private func providerSectionTitle(_ key: String) -> String {
        switch key {
        case "gemini": return "Gemini"
        case "claude": return "Claude"
        case "orchestrator": return "Orchestrator"
        default: return String(localized: "其他模型")
        }
    }

    /// 列表来自网关实时取到的全部可用模型（离线回退到内置列表），按厂商分组并保留全部思考强度。
    @ViewBuilder
    fileprivate func favoriteModelPicker(
        title: String,
        subtitle: String? = nil,
        selection: Binding<String>,
        onSelect: ((String) -> Void)? = nil
    ) -> some View {
        let all = modelCatalog.allOptions
        let groups: [(key: String, items: [ModelOption])] = ["gemini", "claude", "orchestrator", "other"].compactMap { key in
            let items = all.filter { opt in
                let kind = ModelDefaultsLogic.providerKind(forID: opt.id).rawValue
                let resolved = (kind == "orchestrator" || opt.provider.isEmpty) ? kind : opt.provider.lowercased()
                if key == "other" {
                    return !["gemini", "claude", "orchestrator"].contains(resolved)
                }
                return resolved == key
            }
            return items.isEmpty ? nil : (key, items)
        }
        let selectedDisplayLabel: String = {
            if let opt = all.first(where: { $0.id == selection.wrappedValue }) {
                return ModelDefaultsLogic.formatPickerLabel(name: opt.name, tag: opt.tag)
            }
            return modelCatalog.resolvedDisplayName(forID: selection.wrappedValue)
        }()

        HStack(spacing: 8) {
            VStack(alignment: .leading, spacing: 2) {
                Text(title)
                    .lineLimit(1)
                    .fixedSize(horizontal: true, vertical: false)
                if let subtitle {
                    Text(subtitle)
                        .font(.caption)
                        .foregroundColor(.secondary)
                }
            }
            .layoutPriority(1)

            Spacer(minLength: 8)

            Menu {
                if !all.contains(where: { $0.id == selection.wrappedValue }) {
                    Button {
                        if let onSelect {
                            onSelect(selection.wrappedValue)
                        } else {
                            selection.wrappedValue = selection.wrappedValue
                        }
                    } label: {
                        Label(modelCatalog.resolvedDisplayName(forID: selection.wrappedValue), systemImage: "checkmark")
                    }
                }
                ForEach(groups, id: \.key) { group in
                    Section(providerSectionTitle(group.key)) {
                        ForEach(group.items) { option in
                            let label = ModelDefaultsLogic.formatPickerLabel(name: option.name, tag: option.tag)
                            Button {
                                if let onSelect {
                                    onSelect(option.id)
                                } else {
                                    selection.wrappedValue = option.id
                                }
                            } label: {
                                if selection.wrappedValue == option.id {
                                    Label(label, systemImage: "checkmark")
                                } else {
                                    Text(label)
                                }
                            }
                        }
                    }
                }
            } label: {
                HStack(spacing: 4) {
                    Text(selectedDisplayLabel)
                        .foregroundColor(.secondary)
                        .lineLimit(1)
                        .minimumScaleFactor(0.8)
                    Image(systemName: "chevron.up.chevron.down")
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundColor(.secondary.opacity(0.75))
                }
                .contentShape(Rectangle())
            }
            .disabled(all.isEmpty)
        }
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
                title: String(localized: "严格审批"),
                subtitle: String(localized: "命令与文件修改前均需确认"),
                icon: "lock.shield",
                tint: .secondary
            ),
            PresetOption(
                id: "default",
                title: String(localized: "默认沙箱"),
                subtitle: String(localized: "安全命令自动执行，其余需确认"),
                icon: "shield.lefthalf.filled",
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
                    let isSelected = confirmedPermissionPreset == opt.id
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

            Section(
                header: Text("会话内快捷入口"),
                footer: Text("开启后在聊天底边栏模型胶囊旁显示当前对话权限胶囊，轻点循环切换四种权限，长按上滑可快速直选；关闭时保持底边栏简洁，仍可长按右上角工具按钮修改当前会话权限。")
            ) {
                Toggle("输入栏显示单会话权限胶囊", isOn: $settings.showInputBarPermissionChip)
                    .onChange(of: settings.showInputBarPermissionChip) { _, _ in
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    }
            }

            Section(
                header: Text("安全确认"),
                footer: Text("开启后，点击对话停止、终止工作流、后台任务或子代理等任意停止按钮时，均会先弹窗二次确认，防止误触中断任务。")
            ) {
                Toggle("点击停止时二次确认", isOn: $settings.confirmBeforeStop)
                    .onChange(of: settings.confirmBeforeStop) { _, _ in
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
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
