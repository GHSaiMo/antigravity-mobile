import SwiftUI

extension McpSkillsSheet {
    // MARK: - Plugins Section

    var filteredPlugins: [CascadePluginItem] {
        let q = searchText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if q.isEmpty { return plugins }
        return plugins.filter { p in
            p.id.lowercased().contains(q) ||
            p.name.lowercased().contains(q) ||
            p.description.lowercased().contains(q)
        }
    }

    @ViewBuilder
    var pluginsSection: some View {
        if !pluginUpdates.isEmpty {
            Section(header: Text("可用插件更新 (\(pluginUpdates.count))")) {
                ForEach(pluginUpdates) { item in
                    VStack(alignment: .leading, spacing: 6) {
                        HStack(alignment: .center, spacing: 8) {
                            VStack(alignment: .leading, spacing: 2) {
                                Text(item.name)
                                    .font(.system(size: 14, weight: .semibold))
                                    .lineLimit(1)
                                let versionText = [item.installedVersion, item.availableVersion]
                                    .compactMap { $0?.isEmpty == false ? "v\($0!)" : nil }
                                    .joined(separator: " → ")
                                if !versionText.isEmpty {
                                    Text(versionText)
                                        .font(.system(size: 11, design: .monospaced))
                                        .foregroundColor(.indigo)
                                }
                            }
                            Spacer(minLength: 6)
                            Button {
                                upgradePlugin(item)
                            } label: {
                                if upgradingPluginIds.contains(item.id) {
                                    ProgressView().scaleEffect(0.7)
                                } else {
                                    Text("更新")
                                        .font(.system(size: 12, weight: .semibold))
                                }
                            }
                            .buttonStyle(.borderedProminent)
                            .tint(.indigo)
                            .controlSize(.small)
                            .disabled(upgradingPluginIds.contains(item.id) || dismissingUpdateIds.contains(item.id))

                            Button {
                                dismissPluginUpdate(item)
                            } label: {
                                if dismissingUpdateIds.contains(item.id) {
                                    ProgressView().scaleEffect(0.7)
                                } else {
                                    Text("忽略")
                                        .font(.system(size: 12, weight: .medium))
                                }
                            }
                            .buttonStyle(.bordered)
                            .controlSize(.small)
                            .disabled(upgradingPluginIds.contains(item.id) || dismissingUpdateIds.contains(item.id))
                        }
                        if !item.description.isEmpty {
                            Text(item.description)
                                .font(.system(size: 12))
                                .foregroundColor(.secondary)
                                .lineLimit(2)
                        }
                    }
                    .padding(.vertical, 2)
                }
            }
        }

        if !pluginProviders.isEmpty {
            Section(header: Text("已授权服务账号")) {
                ForEach(pluginProviders) { provider in
                    VStack(alignment: .leading, spacing: 6) {
                        HStack {
                            Image(systemName: (provider.signedIn && !provider.needsAuth) ? "checkmark.seal.fill" : "exclamationmark.circle")
                                .foregroundColor((provider.signedIn && !provider.needsAuth) ? .green : .orange)
                            VStack(alignment: .leading, spacing: 2) {
                                Text(provider.name)
                                    .font(.system(size: 14, weight: .medium))
                                if let ident = provider.identity, !ident.isEmpty {
                                    Text(ident)
                                        .font(.system(size: 11.5))
                                        .foregroundColor(.secondary)
                                        .lineLimit(1)
                                }
                            }
                            Spacer()
                            if busyAuthKeys.contains(provider.id) {
                                ProgressView().scaleEffect(0.75)
                            } else {
                                Button(provider.signedIn && !provider.needsAuth ? String(localized: "重连") : String(localized: "登录")) {
                                    startPluginAuthFlow(provider: provider, accountId: nil, addAccount: false)
                                }
                                .buttonStyle(.bordered)
                                .controlSize(.mini)
                                .tint(provider.signedIn && !provider.needsAuth ? .secondary : .indigo)
                            }
                        }

                        if !provider.accounts.isEmpty {
                            ForEach(provider.accounts) { acc in
                                HStack(spacing: 6) {
                                    Image(systemName: acc.isDefault == true ? "checkmark.circle.fill" : "person.circle")
                                        .font(.system(size: 12))
                                        .foregroundColor(acc.isDefault == true ? .green : .secondary)
                                    Text(acc.displayLabel)
                                        .font(.system(size: 12))
                                        .foregroundColor(.secondary)
                                        .lineLimit(1)
                                    Spacer()
                                    if acc.isDefault != true {
                                        Button("设为默认") {
                                            setDefaultPluginAccount(provider: provider, accountId: acc.accountId)
                                        }
                                        .font(.system(size: 11, weight: .medium))
                                        .buttonStyle(.borderless)
                                    }
                                }
                                .padding(.leading, 22)
                            }
                        }
                    }
                    .padding(.vertical, 2)
                    .contextMenu {
                        Button {
                            startPluginAuthFlow(provider: provider, accountId: nil, addAccount: false)
                        } label: {
                            Label("OAuth 重新授权", systemImage: "key.fill")
                        }
                        Button {
                            startPluginAuthFlow(provider: provider, accountId: nil, addAccount: true)
                        } label: {
                            Label("添加新账号", systemImage: "person.badge.plus")
                        }
                        if provider.signedIn {
                            Button(role: .destructive) {
                                signOutPluginAuthFlow(provider: provider, accountId: nil)
                            } label: {
                                Label("退出登录", systemImage: "rectangle.portrait.and.arrow.forward")
                            }
                        }
                    }
                }
            }
        }

        if !pluginPermissionGrants.isEmpty {
            Section(header: Text("已授权插件权限 (\(pluginPermissionGrants.count))")) {
                ForEach(pluginPermissionGrants) { item in
                    HStack(alignment: .center, spacing: 10) {
                        VStack(alignment: .leading, spacing: 3) {
                            HStack(spacing: 6) {
                                Text(item.displayTitle)
                                    .font(.system(size: 13.5, weight: .semibold))
                                    .lineLimit(2)
                                Text(item.scopeLabel)
                                    .font(.system(size: 10.5, weight: .medium))
                                    .foregroundColor(.indigo)
                                    .padding(.horizontal, 6)
                                    .padding(.vertical, 2)
                                    .background(Color.indigo.opacity(0.12))
                                    .clipShape(Capsule())
                            }
                            if let res = item.resourceName, !res.isEmpty {
                                Text(res)
                                    .font(.system(size: 11, design: .monospaced))
                                    .foregroundColor(.secondary)
                                    .lineLimit(1)
                            } else if item.anyResource {
                                Text("全部资源")
                                    .font(.system(size: 11))
                                    .foregroundColor(.secondary)
                            }
                        }
                        Spacer(minLength: 8)
                        Button(role: .destructive) {
                            revokePluginGrant(item)
                        } label: {
                            if revokingGrantIds.contains(item.id) {
                                ProgressView().scaleEffect(0.7)
                            } else {
                                Text("撤销")
                                    .font(.system(size: 12, weight: .semibold))
                            }
                        }
                        .buttonStyle(.bordered)
                        .disabled(revokingGrantIds.contains(item.id))
                    }
                    .padding(.vertical, 2)
                }
            }
        }

        if filteredPlugins.isEmpty {
            Section {
                VStack(spacing: 8) {
                    Image(systemName: "puzzlepiece.extension")
                        .font(.system(size: 32))
                        .foregroundColor(.secondary)
                    Text("暂无插件或未找到匹配项")
                        .font(.system(size: 14))
                        .foregroundColor(.secondary)
                }
                .frame(maxWidth: .infinity)
                .padding(.vertical, 24)
            }
        } else {
            Section(header: Text("已装载插件 (\(filteredPlugins.count))")) {
                ForEach(filteredPlugins) { plugin in
                    VStack(alignment: .leading, spacing: 6) {
                        HStack(alignment: .center, spacing: 8) {
                            Text(plugin.name)
                                .font(.system(size: 15, weight: .bold))
                                .lineLimit(1)
                                .minimumScaleFactor(0.9)

                            Spacer(minLength: 8)

                            if !plugin.installed {
                                Button(action: { installPlugin(plugin.id, autoResume: true) }) {
                                    if installingPluginIds.contains(plugin.id) {
                                        ProgressView().scaleEffect(0.7)
                                    } else {
                                        Text("安装")
                                            .font(.system(size: 12, weight: .semibold))
                                            .lineLimit(1)
                                    }
                                }
                                .buttonStyle(.borderedProminent)
                                .fixedSize(horizontal: true, vertical: false)
                                .layoutPriority(1)
                                .disabled(installingPluginIds.contains(plugin.id))
                            } else if (plugin.id.lowercased() == "swarm" || plugin.name.lowercased() == "swarm"),
                                      hasActiveSwarm,
                                      let onOpenSwarm {
                                Button(action: {
                                    dismiss()
                                    onOpenSwarm()
                                }) {
                                    Text("打开看板")
                                        .font(.system(size: 12, weight: .semibold))
                                        .lineLimit(1)
                                }
                                .buttonStyle(.borderedProminent)
                                .fixedSize(horizontal: true, vertical: false)
                                .layoutPriority(1)
                            } else if plugin.enabled,
                                      !plugin.blockedByOrgPolicy,
                                      !plugin.needsReview,
                                      let webSidecarId = plugin.webUiSidecarId?.trimmingCharacters(in: .whitespacesAndNewlines),
                                      !webSidecarId.isEmpty {
                                Button(action: {
                                    let isLight = SidecarURLBuilder.currentEffectiveLightTheme()
                                    let cid = currentConversationId?.trimmingCharacters(in: .whitespacesAndNewlines)
                                    let isDraft = cid == nil || cid!.isEmpty || cid!.hasPrefix("local_draft_") || cid!.hasPrefix("draft_")
                                    let displayTitle = (plugin.webUiLabel?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty == false)
                                        ? plugin.webUiLabel!
                                        : plugin.name
                                    if let launch = SidecarURLBuilder.buildLaunch(
                                        sidecarId: webSidecarId,
                                        title: displayTitle,
                                        cascadeId: cid,
                                        isDraft: isDraft,
                                        isLightTheme: isLight
                                    ) {
                                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                        activeSidecarLaunch = launch
                                    }
                                }) {
                                    Text("打开看板")
                                        .font(.system(size: 12, weight: .semibold))
                                        .lineLimit(1)
                                }
                                .buttonStyle(.borderedProminent)
                                .fixedSize(horizontal: true, vertical: false)
                                .layoutPriority(1)
                            } else if plugin.enabled,
                                      !plugin.blockedByOrgPolicy,
                                      !plugin.needsReview,
                                      let globalAppEp = PluginUIEntrypointStore.shared.globalEntrypoints.first(where: {
                                          !$0.isSidecarWebUI && ($0.pluginId?.caseInsensitiveCompare(plugin.id) == .orderedSame || $0.pluginName?.caseInsensitiveCompare(plugin.name) == .orderedSame)
                                      }),
                                      let globalTarget = globalAppEp.toHomeBottomTarget() {
                                Button(action: {
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    activeGlobalMcpAppTarget = globalTarget
                                }) {
                                    Text("打开看板")
                                        .font(.system(size: 12, weight: .semibold))
                                        .lineLimit(1)
                                }
                                .buttonStyle(.borderedProminent)
                                .fixedSize(horizontal: true, vertical: false)
                                .layoutPriority(1)
                            }
                        }

                        HStack(spacing: 6) {
                            if plugin.installed {
                                let badgeTitle: String = {
                                    if plugin.blockedByOrgPolicy { return String(localized: "组织禁用") }
                                    if plugin.needsReview { return String(localized: "待审核") }
                                    return plugin.enabled ? String(localized: "已启用") : String(localized: "已停用")
                                }()
                                let badgeColor: Color = {
                                    if plugin.blockedByOrgPolicy || plugin.needsReview { return .orange }
                                    return plugin.enabled ? .green : .secondary
                                }()
                                Text(badgeTitle)
                                    .font(.system(size: 10.5, weight: .medium))
                                    .lineLimit(1)
                                    .fixedSize(horizontal: true, vertical: false)
                                    .foregroundColor(badgeColor)
                                    .padding(.horizontal, 6)
                                    .padding(.vertical, 1.5)
                                    .background(badgeColor.opacity(0.12))
                                    .clipShape(Capsule())
                            }

                            if let ver = plugin.version, !ver.isEmpty {
                                Text("v\(ver)")
                                    .font(.system(size: 10.5, design: .monospaced))
                                    .foregroundColor(.secondary)
                                    .fixedSize(horizontal: true, vertical: false)
                            }

                            if let availVer = plugin.updateAvailableVersion, !availVer.isEmpty {
                                Text("\(String(localized: "有更新")) v\(availVer)")
                                    .font(.system(size: 10.5, weight: .medium))
                                    .lineLimit(1)
                                    .fixedSize(horizontal: true, vertical: false)
                                    .foregroundColor(.indigo)
                                    .padding(.horizontal, 6)
                                    .padding(.vertical, 1.5)
                                    .background(Color.indigo.opacity(0.14))
                                    .clipShape(Capsule())
                            }

                            Text(plugin.id)
                                .font(.system(size: 11, design: .monospaced))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .truncationMode(.middle)
                        }

                        if !plugin.description.isEmpty {
                            Text(plugin.description)
                                .font(.system(size: 12.5))
                                .foregroundColor(.secondary)
                                .lineLimit(3)
                        }
                    }
                    .padding(.vertical, 4)
                    .contextMenu {
                        if plugin.installed && plugin.kind != "builtin" {
                            Button(role: .destructive) {
                                pendingDeletePlugin = plugin
                            } label: {
                                Label("卸载插件", systemImage: "trash")
                            }
                        }
                    }
                }
            }
        }

        // Agent Marketplace Discovery & Search
        let trimmedMarketplaceQuery = searchText.trimmingCharacters(in: .whitespacesAndNewlines)
        let hasQueriedCurrentInput = hasLoadedMarketplace && lastMarketplaceQuery == trimmedMarketplaceQuery

        Section(header: HStack {
            Text(trimmedMarketplaceQuery.isEmpty ? String(localized: "插件市场推荐") : String(localized: "插件市场搜索结果"))
            Spacer()
            Button(isLoadingMarketplace ? String(localized: "加载中...") : String(localized: "搜索市场")) {
                Task { await loadMarketplace(query: searchText) }
            }
            .font(.system(size: 11.5, weight: .medium))
            .disabled(isLoadingMarketplace || marketplaceDisabledReason != nil)
        }) {
            if let disabledMsg = marketplaceDisabledReason {
                HStack(alignment: .top, spacing: 8) {
                    Image(systemName: "lock.shield")
                        .font(.system(size: 14))
                        .foregroundColor(.orange)
                    Text(disabledMsg)
                        .font(.system(size: 13))
                        .foregroundColor(.secondary)
                }
                .padding(.vertical, 4)
            } else if isLoadingMarketplace && marketplaceItems.isEmpty {
                HStack(spacing: 8) {
                    ProgressView().scaleEffect(0.8)
                    Text("正在查询官方插件市场...")
                        .font(.system(size: 13))
                        .foregroundColor(.secondary)
                }
            } else {
                if let errorMsg = marketplaceErrorMessage {
                    HStack(alignment: .top, spacing: 8) {
                        Image(systemName: "exclamationmark.triangle.fill")
                            .font(.system(size: 14))
                            .foregroundColor(.orange)
                            .padding(.top, 1)
                        VStack(alignment: .leading, spacing: 3) {
                            Text("加载插件市场失败")
                                .font(.system(size: 13, weight: .semibold))
                                .foregroundColor(.primary)
                            if !errorMsg.isEmpty && errorMsg != String(localized: "加载插件市场失败") {
                                Text(errorMsg)
                                    .font(.system(size: 12))
                                    .foregroundColor(.secondary)
                                    .fixedSize(horizontal: false, vertical: true)
                            }
                        }
                        Spacer(minLength: 8)
                        Button(String(localized: "重试")) {
                            Task { await loadMarketplace(query: searchText) }
                        }
                        .font(.system(size: 12, weight: .medium))
                        .buttonStyle(.bordered)
                        .controlSize(.small)
                        .disabled(isLoadingMarketplace)
                    }
                    .padding(.vertical, 4)
                }

                if marketplaceItems.isEmpty {
                    if marketplaceErrorMessage == nil {
                        if hasQueriedCurrentInput {
                            HStack(alignment: .center, spacing: 10) {
                                Image(systemName: trimmedMarketplaceQuery.isEmpty ? "bag" : "magnifyingglass")
                                    .font(.system(size: 14))
                                    .foregroundColor(.secondary)
                                VStack(alignment: .leading, spacing: 2) {
                                    Text("未找到市场插件")
                                        .font(.system(size: 13.5, weight: .medium))
                                        .foregroundColor(.secondary)
                                    if !trimmedMarketplaceQuery.isEmpty {
                                        Text(trimmedMarketplaceQuery)
                                            .font(.system(size: 11.5))
                                            .foregroundColor(.secondary.opacity(0.85))
                                            .lineLimit(1)
                                    }
                                }
                                Spacer(minLength: 8)
                                Button(String(localized: "重试")) {
                                    Task { await loadMarketplace(query: searchText) }
                                }
                                .font(.system(size: 12, weight: .medium))
                                .buttonStyle(.bordered)
                                .controlSize(.small)
                                .disabled(isLoadingMarketplace)
                            }
                            .padding(.vertical, 4)
                        } else {
                            Button {
                                Task { await loadMarketplace(query: searchText) }
                            } label: {
                                Label(
                                    trimmedMarketplaceQuery.isEmpty
                                        ? String(localized: "点击浏览官方精选插件")
                                        : String(localized: "在官方市场中搜索「\(trimmedMarketplaceQuery)」"),
                                    systemImage: "bag.badge.plus"
                                )
                                .font(.system(size: 13.5, weight: .medium))
                                .foregroundColor(.indigo)
                            }
                        }
                    }
                } else {
                    ForEach(marketplaceItems) { item in
                        VStack(alignment: .leading, spacing: 5) {
                            HStack(spacing: 8) {
                                Text(item.name)
                                    .font(.system(size: 14.5, weight: .semibold))
                                    .lineLimit(1)
                                Spacer()
                                if item.isInstalled {
                                    Text("已安装")
                                        .font(.system(size: 11, weight: .medium))
                                        .foregroundColor(.green)
                                } else {
                                    Button {
                                        installPlugin(item.id, autoResume: false)
                                    } label: {
                                        if installingPluginIds.contains(item.id) {
                                            ProgressView().scaleEffect(0.7)
                                        } else {
                                            Text("安装")
                                                .font(.system(size: 12, weight: .semibold))
                                        }
                                    }
                                    .buttonStyle(.borderedProminent)
                                    .controlSize(.mini)
                                    .tint(.indigo)
                                    .disabled(installingPluginIds.contains(item.id))
                                }
                            }
                            if let desc = item.description, !desc.isEmpty {
                                Text(desc)
                                    .font(.system(size: 12))
                                    .foregroundColor(.secondary)
                                    .lineLimit(2)
                            }
                            HStack(spacing: 8) {
                                if let author = item.author, !author.isEmpty {
                                    Text(author).font(.system(size: 11)).foregroundColor(.secondary)
                                }
                                Text(item.id)
                                    .font(.system(size: 10.5, design: .monospaced))
                                    .foregroundColor(.secondary)
                                    .lineLimit(1)
                                    .truncationMode(.middle)
                            }
                        }
                        .padding(.vertical, 3)
                    }
                }
            }
        }
    }

    @MainActor
    func applyPluginsResponse(_ resp: CascadePluginsResponse) {
        self.plugins = resp.plugins
        self.pluginUpdates = resp.updates
        self.pluginProviders = resp.providers
        self.pluginPermissionGrants = resp.permissionGrants
        PluginUIEntrypointStore.shared.update(from: resp)
        if resp.marketplaceDisabled {
            self.marketplaceDisabledReason = String(localized: "管理员策略已禁用官方插件市场")
            self.marketplaceDisabledFromPlugins = true
            self.marketplaceItems = []
            self.marketplaceErrorMessage = nil
        } else if self.marketplaceDisabledFromPlugins {
            self.marketplaceDisabledReason = nil
            self.marketplaceDisabledFromPlugins = false
        }
    }

    @MainActor
    func loadMarketplace(query: String) async {
        let trimmedQuery = query.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let url = settings.gatewayURL ?? settings.serverURL else {
            hasLoadedMarketplace = true
            lastMarketplaceQuery = trimmedQuery
            marketplaceItems = []
            marketplaceErrorMessage = String(localized: "未连接网关")
            return
        }
        marketplaceRequestSeq += 1
        let reqSeq = marketplaceRequestSeq
        isLoadingMarketplace = true
        marketplaceErrorMessage = nil
        defer {
            if reqSeq == marketplaceRequestSeq {
                isLoadingMarketplace = false
            }
        }
        do {
            marketplaceDisabledReason = nil
            marketplaceDisabledFromPlugins = false
            let items = try await APIClient.shared.searchMarketplace(query: trimmedQuery, baseURL: url)
            guard reqSeq == marketplaceRequestSeq else { return }
            marketplaceItems = items
            marketplaceErrorMessage = nil
            lastMarketplaceQuery = trimmedQuery
            hasLoadedMarketplace = true
        } catch is CancellationError {
            return
        } catch {
            guard reqSeq == marketplaceRequestSeq else { return }
            let desc = error.localizedDescription.trimmingCharacters(in: .whitespacesAndNewlines)
            let guide = ErrorDiagnostics.diagnose(message: desc)
            let lower = desc.lowercased()
            let isPolicyBlocked = guide.category == .policyBlocked
                || lower.contains("marketplace_disabled")
                || lower.contains("admin_policy_blocked")
                || lower.contains("administrator")
                || lower.contains("禁用插件市场")
                || lower.contains("停用外掛市場")
                || lower.contains("停用外掛市集")
                || lower.contains("policy")
            if isPolicyBlocked {
                marketplaceDisabledReason = guide.category == .policyBlocked ? guide.summary : desc
                marketplaceDisabledFromPlugins = false
                marketplaceErrorMessage = nil
                marketplaceItems = []
            } else if case APIError.serverError(let sc, _) = error, sc == 403 {
                marketplaceDisabledReason = String(localized: "管理员策略已禁用官方插件市场")
                marketplaceDisabledFromPlugins = false
                marketplaceErrorMessage = nil
                marketplaceItems = []
            } else {
                marketplaceErrorMessage = desc.isEmpty ? String(localized: "加载插件市场失败") : desc
            }
            lastMarketplaceQuery = trimmedQuery
            hasLoadedMarketplace = true
        }
    }

    func uninstallPlugin(_ plugin: CascadePluginItem) {
        guard let url = settings.gatewayURL ?? settings.serverURL else { return }
        deletingPluginIds.insert(plugin.id)
        Task { @MainActor in
            defer { deletingPluginIds.remove(plugin.id) }
            do {
                try await APIClient.shared.deletePlugin(pluginId: plugin.id, baseURL: url)
                PluginCardCatalogCache.shared.invalidate()
                plugins.removeAll { $0.id == plugin.id }
                if marketplaceDisabledReason == nil && (hasLoadedMarketplace || !marketplaceItems.isEmpty) {
                    await loadMarketplace(query: searchText)
                }
                showNoticeToast(String(localized: "已卸载插件 \(plugin.name)"))
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    func startPluginAuthFlow(provider: PluginAuthProviderItem, accountId: String?, addAccount: Bool) {
        guard let url = settings.gatewayURL ?? settings.serverURL else { return }
        let pluginKey = provider.plugin.isEmpty ? provider.id : provider.plugin
        let providerKey = provider.provider.isEmpty ? provider.id : provider.provider
        busyAuthKeys.insert(provider.id)
        Task { @MainActor in
            defer { busyAuthKeys.remove(provider.id) }
            do {
                let resp = try await APIClient.shared.startPluginAuthSignIn(
                    plugin: pluginKey,
                    provider: providerKey,
                    accountId: accountId,
                    addAccount: addAccount,
                    baseURL: url
                )
                if let authUrl = resp.authUrl, !authUrl.isEmpty {
                    oauthSheetContext = OAuthSheetContext(
                        title: provider.name,
                        authUrl: authUrl,
                        isLoopbackCallback: resp.isLoopbackCallback ?? false,
                        mcpServerName: nil
                    )
                } else {
                    actionErrorMessage = String(localized: "未获取到插件授权链接，请点击重试。")
                }
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    func signOutPluginAuthFlow(provider: PluginAuthProviderItem, accountId: String?) {
        guard let url = settings.gatewayURL ?? settings.serverURL else { return }
        let pluginKey = provider.plugin.isEmpty ? provider.id : provider.plugin
        let providerKey = provider.provider.isEmpty ? provider.id : provider.provider
        busyAuthKeys.insert(provider.id)
        Task { @MainActor in
            defer { busyAuthKeys.remove(provider.id) }
            do {
                try await APIClient.shared.signOutPluginAuth(plugin: pluginKey, provider: providerKey, accountId: accountId, baseURL: url)
                PluginCardCatalogCache.shared.invalidate()
                await loadData()
                showNoticeToast(String(localized: "已退出 \(provider.name)"))
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    func setDefaultPluginAccount(provider: PluginAuthProviderItem, accountId: String) {
        guard let url = settings.gatewayURL ?? settings.serverURL else { return }
        let pluginKey = provider.plugin.isEmpty ? provider.id : provider.plugin
        let providerKey = provider.provider.isEmpty ? provider.id : provider.provider
        busyAuthKeys.insert(provider.id)
        Task { @MainActor in
            defer { busyAuthKeys.remove(provider.id) }
            do {
                try await APIClient.shared.setDefaultPluginAuthAccount(plugin: pluginKey, provider: providerKey, accountId: accountId, baseURL: url)
                await loadData()
                showNoticeToast(String(localized: "已切换默认账号"))
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    func startMcpOAuthFlow(serverName: String) {
        guard let url = settings.gatewayURL ?? settings.serverURL else { return }
        Task { @MainActor in
            do {
                let resp = try await APIClient.shared.startMcpOAuth(serverName: serverName, baseURL: url)
                if let authUrl = resp.authUrl, !authUrl.isEmpty {
                    oauthSheetContext = OAuthSheetContext(
                        title: "MCP: \(serverName)",
                        authUrl: authUrl,
                        isLoopbackCallback: resp.isLoopbackCallback ?? false,
                        mcpServerName: serverName
                    )
                } else {
                    actionErrorMessage = String(localized: "未获取到 MCP 授权链接，请点击重试。")
                }
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    func disconnectMcpOAuthFlow(serverName: String) {
        guard let url = settings.gatewayURL ?? settings.serverURL else { return }
        Task { @MainActor in
            do {
                try await APIClient.shared.disconnectMcpOAuth(serverName: serverName, baseURL: url)
                await loadData()
                showNoticeToast(String(localized: "已断开 \(serverName) OAuth"))
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    func installPlugin(_ id: String, autoResume: Bool = false) {
        guard let url = settings.gatewayURL ?? settings.serverURL else { return }
        installingPluginIds.insert(id)
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        Task { @MainActor in
            defer { installingPluginIds.remove(id) }
            do {
                let resp = try await APIClient.shared.installPlugin(
                    id: id,
                    conversationId: autoResume ? currentConversationId : nil,
                    autoResume: autoResume,
                    baseURL: url
                )
                guard resp.isSuccess else {
                    let msg = resp.message?.trimmingCharacters(in: .whitespacesAndNewlines)
                    actionErrorMessage = (msg?.isEmpty == false) ? msg : String(localized: "安装插件失败")
                    return
                }
                UINotificationFeedbackGenerator().notificationOccurred(.success)
                PluginCardCatalogCache.shared.invalidate()
                if let refreshed = try? await APIClient.shared.fetchPlugins(baseURL: url) {
                    applyPluginsResponse(refreshed)
                }
                if marketplaceDisabledReason == nil && (hasLoadedMarketplace || !marketplaceItems.isEmpty) {
                    await loadMarketplace(query: searchText)
                }
                showNoticeToast(String(localized: "插件安装成功。"))
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    func upgradePlugin(_ item: PluginUpdateItem) {
        guard let url = settings.gatewayURL ?? settings.serverURL else { return }
        upgradingPluginIds.insert(item.id)
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        Task { @MainActor in
            defer { upgradingPluginIds.remove(item.id) }
            do {
                let resp = try await APIClient.shared.installPlugin(
                    id: item.upgradeTargetId,
                    conversationId: nil,
                    autoResume: false,
                    isUpgrade: true,
                    baseURL: url
                )
                guard resp.isSuccess else {
                    let msg = resp.message?.trimmingCharacters(in: .whitespacesAndNewlines)
                    actionErrorMessage = (msg?.isEmpty == false) ? msg : String(localized: "更新失败")
                    return
                }
                UINotificationFeedbackGenerator().notificationOccurred(.success)
                PluginCardCatalogCache.shared.invalidate()
                if let refreshed = try? await APIClient.shared.fetchPlugins(baseURL: url) {
                    applyPluginsResponse(refreshed)
                } else {
                    self.pluginUpdates.removeAll { $0.id == item.id }
                }
                showNoticeToast(String(localized: "插件已更新"))
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    func dismissPluginUpdate(_ item: PluginUpdateItem) {
        guard let url = settings.gatewayURL ?? settings.serverURL else { return }
        dismissingUpdateIds.insert(item.id)
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        Task { @MainActor in
            defer { dismissingUpdateIds.remove(item.id) }
            do {
                try await APIClient.shared.dismissPluginUpdates(ids: [item.id], baseURL: url)
                self.pluginUpdates.removeAll { $0.id == item.id }
                showNoticeToast(String(localized: "已忽略此更新"))
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    func revokePluginGrant(_ item: PluginPermissionGrantItem) {
        guard let url = settings.serverURL else { return }
        revokingGrantIds.insert(item.id)
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        Task {
            do {
                try await APIClient.shared.revokePluginPermissionGrant(item, baseURL: url)
                self.pluginPermissionGrants.removeAll { $0.id == item.id }
            } catch {
                self.errorMessage = error.localizedDescription
            }
            revokingGrantIds.remove(item.id)
        }
    }

    // MARK: - Automations Section

    var filteredAutomations: [AutomationSidecarItem] {
        let q = searchText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if q.isEmpty { return automations }
        return automations.filter { a in
            a.name.lowercased().contains(q) ||
            (a.description?.lowercased().contains(q) == true) ||
            (a.cronExpression?.lowercased().contains(q) == true) ||
            (a.prompt?.lowercased().contains(q) == true)
        }
    }

    var scheduledAutomations: [AutomationSidecarItem] {
        filteredAutomations
            .filter { $0.isRunning }
            .sorted { a, b in
                let da = a.nextRunAt.flatMap(AutomationCronHelper.parseDate) ?? .distantFuture
                let db = b.nextRunAt.flatMap(AutomationCronHelper.parseDate) ?? .distantFuture
                if da != db { return da < db }
                return a.name.localizedCaseInsensitiveCompare(b.name) == .orderedAscending
            }
    }

    var pausedAutomations: [AutomationSidecarItem] {
        filteredAutomations
            .filter { !$0.isRunning }
            .sorted { $0.name.localizedCaseInsensitiveCompare($1.name) == .orderedAscending }
    }

    @ViewBuilder
    var automationsSection: some View {
        // Desktop-aligned dual creation bar: Create with Prompt (primary) + Manual New
        Section {
            HStack(spacing: 10) {
                Button {
                    UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                    dismiss()
                    DispatchQueue.main.asyncAfter(deadline: .now() + 0.12) {
                        NotificationCenter.default.post(name: .startAutomationPromptSession, object: nil)
                    }
                } label: {
                    HStack(spacing: 6) {
                        Image(systemName: "sparkles")
                            .font(.system(size: 13.5, weight: .semibold))
                        Text("通过提示词创建")
                            .font(.system(size: 13.5, weight: .semibold))
                            .lineLimit(1)
                            .minimumScaleFactor(0.85)
                    }
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 9)
                    .padding(.horizontal, 10)
                    .background(Color.indigo.opacity(0.14))
                    .foregroundColor(.indigo)
                    .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                }
                .buttonStyle(.borderless)

                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    showCreateAutomation = true
                } label: {
                    HStack(spacing: 5) {
                        Image(systemName: "plus")
                            .font(.system(size: 13, weight: .semibold))
                        Text("手动新建")
                            .font(.system(size: 13.5, weight: .medium))
                            .lineLimit(1)
                            .minimumScaleFactor(0.85)
                    }
                    .padding(.vertical, 9)
                    .padding(.horizontal, 12)
                    .background(Color(.tertiarySystemFill))
                    .foregroundColor(.primary)
                    .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                }
                .buttonStyle(.borderless)
            }
            .padding(.vertical, 2)
        }

        if filteredAutomations.isEmpty && automationEvents.isEmpty {
            Section {
                VStack(spacing: 8) {
                    Image(systemName: "clock.arrow.2.circlepath")
                        .font(.system(size: 32))
                        .foregroundColor(.secondary)
                    Text("暂无定时自动化任务或未找到匹配项")
                        .font(.system(size: 14))
                        .foregroundColor(.secondary)
                }
                .frame(maxWidth: .infinity)
                .padding(.vertical, 24)
            }
        } else {
            if !scheduledAutomations.isEmpty {
                Section(header: Text("计划运行 (\(scheduledAutomations.count))")) {
                    ForEach(scheduledAutomations) { sidecar in
                        automationRow(sidecar)
                    }
                }
            }

            if !pausedAutomations.isEmpty {
                Section(header: Text("已暂停 (\(pausedAutomations.count))")) {
                    ForEach(pausedAutomations) { sidecar in
                        automationRow(sidecar)
                    }
                }
            }

            if !automationEvents.isEmpty {
                Section(header: Text("最近触发记录")) {
                    ForEach(automationEvents) { ev in
                        Button(action: {
                            handleAutomationEventTap(ev)
                        }) {
                            VStack(alignment: .leading, spacing: 4) {
                                HStack(spacing: 6) {
                                    Circle()
                                        .fill(ev.effectiveRunStatus == "failed" ? Color.red : (ev.effectiveRunStatus == "needs_input" ? Color.orange : (ev.effectiveRunStatus == "running" ? Color.indigo : Color.green)))
                                        .frame(width: 7, height: 7)
                                    Text(ev.scheduleId)
                                        .font(.system(size: 13.5, weight: .semibold))
                                        .foregroundColor(.primary)
                                        .lineLimit(1)
                                    Spacer()
                                    if !ev.timestamp.isEmpty {
                                        Text(AutomationCronHelper.formatTimestamp(ev.timestamp))
                                            .font(.system(size: 11, design: .monospaced))
                                            .foregroundColor(.secondary)
                                    }
                                }
                                let sub = (ev.conversationTitle?.isEmpty == false ? ev.conversationTitle : ev.message) ?? ""
                                if !sub.isEmpty {
                                    Text(sub)
                                        .font(.system(size: 12))
                                        .foregroundColor(ev.effectiveRunStatus == "failed" ? .red : .secondary)
                                        .lineLimit(2)
                                }
                            }
                            .padding(.vertical, 2)
                        }
                        .disabled(ev.conversationId?.isEmpty != false)
                    }
                }
            }
        }
    }

    @ViewBuilder
    func automationRow(_ sidecar: AutomationSidecarItem) -> some View {
        let isBusy = managingAutomationNames.contains(sidecar.id)
        let hasError = sidecar.status.uppercased() == "ERROR" || (sidecar.lastError?.isEmpty == false)
        let previewText = [sidecar.description, sidecar.prompt]
            .compactMap { $0?.trimmingCharacters(in: .whitespacesAndNewlines) }
            .first { !$0.isEmpty }

        HStack(alignment: .center, spacing: 8) {
            // Full tappable content button with native press feedback (zero dead zones)
            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                selectedAutomation = AutomationNavSelection(sidecarId: sidecar.id, openPromptEditor: false)
            } label: {
                VStack(alignment: .leading, spacing: 5) {
                    HStack(spacing: 6) {
                        Text(sidecar.name)
                            .font(.system(size: 15, weight: .semibold))
                            .foregroundColor(.primary)
                            .lineLimit(2)
                            .fixedSize(horizontal: false, vertical: true)
                        if hasError {
                            Image(systemName: "exclamationmark.triangle.fill")
                                .font(.system(size: 12))
                                .foregroundColor(.red)
                        }
                    }

                    HStack(spacing: 6) {
                        if let cron = sidecar.cronExpression, !cron.isEmpty {
                            HStack(spacing: 3) {
                                Image(systemName: "clock")
                                    .font(.system(size: 10))
                                Text(AutomationCronHelper.humanSummary(cron))
                                    .font(.system(size: 11.5))
                                    .lineLimit(1)
                            }
                            .foregroundColor(.secondary)
                        }
                        if let projectName = sidecar.projectName, !projectName.isEmpty {
                            Text("· \(projectName)")
                                .font(.system(size: 11.5))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                        }
                    }

                    if let lastErr = sidecar.lastError?.trimmingCharacters(in: .whitespacesAndNewlines), !lastErr.isEmpty {
                        Text(lastErr)
                            .font(.system(size: 11.5))
                            .foregroundColor(.red)
                            .lineLimit(2)
                    }

                    if (!hasError && sidecar.isRunning && sidecar.nextRunAt?.isEmpty == false) || sidecar.lastRunAt?.isEmpty == false {
                        HStack(spacing: 6) {
                            if !hasError && sidecar.isRunning, let next = sidecar.nextRunAt, !next.isEmpty {
                                Text("下次: \(AutomationCronHelper.formatTimestamp(next))")
                                    .font(.system(size: 11, design: .monospaced))
                                    .foregroundColor(.secondary)
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.75)
                            }
                            if let last = sidecar.lastRunAt, !last.isEmpty {
                                Text("上次: \(AutomationCronHelper.formatTimestamp(last))")
                                    .font(.system(size: 11, design: .monospaced))
                                    .foregroundColor(.secondary.opacity(0.8))
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.75)
                            }
                        }
                    }

                    if let preview = previewText {
                        Text(preview)
                            .font(.system(size: 12))
                            .foregroundColor(.secondary)
                            .lineLimit(2)
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)

            HStack(spacing: 6) {
                if sidecar.isRunning {
                    Button {
                        runNowAutomation(sidecar)
                    } label: {
                        Image(systemName: "play.fill")
                            .font(.system(size: 11, weight: .semibold))
                            .frame(width: 28, height: 28)
                            .background(Color.indigo.opacity(0.12))
                            .foregroundColor(.indigo)
                            .clipShape(Circle())
                    }
                    .buttonStyle(.borderless)
                    .accessibilityLabel(String(localized: "立即运行 \(sidecar.name)"))
                    .disabled(isBusy)
                }

                if isBusy {
                    ProgressView().scaleEffect(0.75)
                        .frame(width: 44)
                } else {
                    Toggle("", isOn: Binding(
                        get: { sidecar.isRunning },
                        set: { _ in toggleAutomation(sidecar) }
                    ))
                    .labelsHidden()
                    .scaleEffect(0.82)
                    .frame(width: 44)
                }

                Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundColor(.secondary.opacity(0.65))
            }
        }
        .padding(.vertical, 4)
        .contextMenu {
            Button {
                selectedAutomation = AutomationNavSelection(sidecarId: sidecar.id, openPromptEditor: true)
            } label: {
                Label("编辑执行指令", systemImage: "pencil")
            }
            Button {
                selectedAutomation = AutomationNavSelection(sidecarId: sidecar.id, openPromptEditor: false)
            } label: {
                Label("任务详情", systemImage: "info.circle")
            }
            if sidecar.isRunning {
                Button {
                    runNowAutomation(sidecar)
                } label: {
                    Label("立即运行", systemImage: "play.fill")
                }
            }
            Divider()
            Button(role: .destructive) {
                pendingDeleteAutomation = sidecar
            } label: {
                Label("删除任务", systemImage: "trash")
            }
        }
        .swipeActions(edge: .trailing, allowsFullSwipe: false) {
            Button(role: .destructive) {
                pendingDeleteAutomation = sidecar
            } label: {
                Label("删除", systemImage: "trash")
            }
            Button {
                selectedAutomation = AutomationNavSelection(sidecarId: sidecar.id, openPromptEditor: true)
            } label: {
                Label("编辑", systemImage: "pencil")
            }
            .tint(.indigo)
        }
    }

    func handleAutomationEventTap(_ ev: AutomationEventItem) {
        guard let cid = ev.conversationId, !cid.isEmpty else { return }
        if ev.conversationExists == false {
            UINotificationFeedbackGenerator().notificationOccurred(.warning)
            showNoticeToast(String(localized: "该触发记录对应的会话已删除"))
            return
        }
        dismiss()
        onSelectConversation?(cid)
    }

    func showNoticeToast(_ msg: String) {
        noticeToastSeq += 1
        let seq = noticeToastSeq
        withAnimation(.spring(response: 0.3, dampingFraction: 0.82)) {
            noticeToastMessage = msg
        }
        DispatchQueue.main.asyncAfter(deadline: .now() + 2.2) {
            if noticeToastSeq == seq {
                withAnimation(.easeOut(duration: 0.2)) {
                    noticeToastMessage = nil
                }
            }
        }
    }

    func toggleAutomation(_ sidecar: AutomationSidecarItem) {
        guard let url = settings.serverURL else { return }
        let action = sidecar.isRunning ? "stop" : "start"
        managingAutomationNames.insert(sidecar.id)
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        Task {
            defer { managingAutomationNames.remove(sidecar.id) }
            do {
                _ = try await APIClient.shared.manageAutomation(action: action, sidecarId: sidecar.id, baseURL: url)
                if let refreshed = try? await APIClient.shared.fetchAutomations(baseURL: url) {
                    self.automations = refreshed.automations
                    self.automationEvents = refreshed.events
                }
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    func runNowAutomation(_ sidecar: AutomationSidecarItem) {
        guard let url = settings.serverURL else { return }
        managingAutomationNames.insert(sidecar.id)
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        Task {
            defer { managingAutomationNames.remove(sidecar.id) }
            do {
                _ = try await APIClient.shared.manageAutomation(action: "run_now", sidecarId: sidecar.id, baseURL: url)
                if let refreshed = try? await APIClient.shared.fetchAutomations(baseURL: url) {
                    self.automations = refreshed.automations
                    self.automationEvents = refreshed.events
                }
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    // MARK: - Background Tasks Section

    var filteredBackgroundTasks: [GlobalBackgroundTaskItem] {
        let q = searchText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if q.isEmpty { return backgroundTasks }
        return backgroundTasks.filter { t in
            t.displayTitle.lowercased().contains(q) ||
            t.commandLine.lowercased().contains(q) ||
            t.conversationTitle.lowercased().contains(q) ||
            (t.workspaceName?.lowercased().contains(q) == true)
        }
    }

    func refreshDevPreviewPorts(forceRefresh: Bool) async {
        guard let url = settings.gatewayURL ?? settings.serverURL else { return }
        let extraPorts = DevPreviewURLBuilder.extractPorts(from: backgroundTasks.map { "\($0.commandLine) \($0.toolSummary ?? "")" })
        isLoadingDevPreviewPorts = true
        defer { isLoadingDevPreviewPorts = false }
        if let portsRes = try? await APIClient.shared.fetchDevPreviewPorts(extraPorts: extraPorts, refresh: forceRefresh, baseURL: url) {
            self.devPreviewPorts = portsRes.ports
        }
    }

    @ViewBuilder
    var localPreviewSection: some View {
        Section(
            header: HStack {
                Text(String(localized: "本地预览"))
                Spacer()
                if isLoadingDevPreviewPorts {
                    ProgressView()
                        .scaleEffect(0.65)
                } else {
                    Button {
                        Task { await refreshDevPreviewPorts(forceRefresh: true) }
                    } label: {
                        Image(systemName: "arrow.clockwise")
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundColor(.secondary)
                    }
                    .buttonStyle(.plain)
                }
            },
            footer: Text(String(localized: "仅代理电脑端白名单 localhost 开发端口（经既有 E2EE 隧道加密）。"))
                .font(.system(size: 11.5))
        ) {
            // 1. Auto-detected live dev ports
            ForEach(devPreviewPorts) { item in
                HStack(spacing: 11) {
                    ZStack {
                        RoundedRectangle(cornerRadius: 8, style: .continuous)
                            .fill(Color.indigo.opacity(0.14))
                            .frame(width: 32, height: 32)
                        Image(systemName: "desktopcomputer")
                            .font(.system(size: 14, weight: .semibold))
                            .foregroundColor(.indigo)
                    }
                    VStack(alignment: .leading, spacing: 2) {
                        HStack(spacing: 6) {
                            Text(item.displayHost)
                                .font(.system(size: 13.5, weight: .semibold, design: .monospaced))
                                .foregroundColor(.primary)
                                .lineLimit(1)
                            if item.hmrLikely {
                                Text("HMR")
                                    .font(.system(size: 9.5, weight: .bold, design: .monospaced))
                                    .foregroundColor(.teal)
                                    .padding(.horizontal, 5)
                                    .padding(.vertical, 1)
                                    .background(Color.teal.opacity(0.14))
                                    .clipShape(Capsule())
                            }
                        }
                        Text("\(item.framework) · \(item.title)")
                            .font(.system(size: 11.5))
                            .foregroundColor(.secondary)
                            .lineLimit(1)
                    }
                    Spacer(minLength: 6)
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        if let launch = DevPreviewURLBuilder.buildLaunch(port: item.port, path: "/", title: item.title) {
                            activeDevPreviewLaunch = launch
                        }
                    } label: {
                        Text(String(localized: "预览"))
                            .font(.system(size: 12.5, weight: .semibold))
                            .foregroundColor(.white)
                            .padding(.horizontal, 12)
                            .padding(.vertical, 5.5)
                            .background(Color.indigo)
                            .clipShape(Capsule())
                    }
                    .buttonStyle(.plain)
                }
                .padding(.vertical, 2)
            }

            // 2. Manual local port entry
            HStack(spacing: 10) {
                Image(systemName: "number")
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundColor(.secondary)
                    .frame(width: 24)
                TextField(String(localized: "输入本地端口，如 3000 / 5173"), text: $manualPreviewPortInput)
                    .font(.system(size: 13.5))
                    .keyboardType(.numberPad)
                    .submitLabel(.go)
                    .onSubmit {
                        openManualPreviewPort()
                    }
                Button {
                    openManualPreviewPort()
                } label: {
                    Text(String(localized: "打开"))
                        .font(.system(size: 12.5, weight: .semibold))
                        .foregroundColor(.indigo)
                        .padding(.horizontal, 10)
                        .padding(.vertical, 5)
                        .background(Color.indigo.opacity(0.13))
                        .clipShape(Capsule())
                }
                .buttonStyle(.plain)
            }
            .padding(.vertical, 1)
        }
    }

    private func openManualPreviewPort() {
        let trimmed = manualPreviewPortInput.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let port = Int(trimmed), let launch = DevPreviewURLBuilder.buildLaunch(port: port) else {
            showNoticeToast(String(localized: "请输入有效的白名单开发端口（如 3000、5173、8080）"))
            return
        }
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        manualPreviewPortInput = ""
        activeDevPreviewLaunch = launch
    }

    @ViewBuilder
    var currentSessionSwarmSection: some View {
        if hasActiveSwarm, let brief = swarmBrief {
            let live = brief.isLive
            Section(header: Text(String(localized: "当前会话蜂群"))) {
                HStack(spacing: 11) {
                    SwarmPixelBeeView(
                        name: "coordinator",
                        pose: brief.workingCount > 0 ? .working : .landed,
                        size: 32
                    )
                    VStack(alignment: .leading, spacing: 3) {
                        Text(brief.title.isEmpty ? String(localized: "蜂群协作") : brief.title)
                            .font(.system(size: 14, weight: .semibold))
                            .foregroundColor(.primary)
                            .lineLimit(1)
                        let statusPart: String = {
                            if live {
                                return "\(brief.workingCount)/\(brief.totalMembers) \(String(localized: "活跃"))"
                            }
                            return brief.totalMembers > 0
                                ? "\(String(localized: "已静默")) · \(brief.totalMembers)"
                                : String(localized: "已静默")
                        }()
                        Text("\(statusPart) · #\(brief.latestSeq)")
                            .font(.system(size: 11.5).monospacedDigit())
                            .foregroundColor(.secondary)
                            .lineLimit(1)
                    }
                    Spacer(minLength: 4)
                    if let onToggleSwarmBanner {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            onToggleSwarmBanner()
                            dismiss()
                        } label: {
                            Text(isSwarmBannerVisible ? String(localized: "藏横幅") : String(localized: "显横幅"))
                                .font(.system(size: 11.5, weight: .semibold))
                                .foregroundColor(isSwarmBannerVisible ? .secondary : .indigo)
                                .padding(.horizontal, 9)
                                .padding(.vertical, 5)
                                .background(isSwarmBannerVisible ? Color(uiColor: .tertiarySystemFill) : Color.indigo.opacity(0.12))
                                .clipShape(Capsule())
                                .fixedSize(horizontal: true, vertical: false)
                        }
                        .buttonStyle(.plain)
                    }
                    if let onOpenSwarm {
                        Button {
                            dismiss()
                            onOpenSwarm()
                        } label: {
                            Text(String(localized: "打开看板"))
                                .font(.system(size: 11.5, weight: .semibold))
                                .lineLimit(1)
                        }
                        .buttonStyle(.borderedProminent)
                        .controlSize(.small)
                        .fixedSize(horizontal: true, vertical: false)
                    }
                }
                .padding(.vertical, 2)
            }
        }
    }

    @ViewBuilder
    var backgroundTasksSection: some View {
        let list = filteredBackgroundTasks
        if searchText.isEmpty {
            currentSessionSwarmSection
            localPreviewSection
        }
        if isLoading && backgroundTasks.isEmpty {
            Section {
                VStack(spacing: 10) {
                    ProgressView()
                    Text("正在同步后台任务...")
                        .font(.system(size: 13))
                        .foregroundColor(.secondary)
                }
                .frame(maxWidth: .infinity)
                .padding(.vertical, 28)
            }
        } else if list.isEmpty {
            Section {
                VStack(spacing: 10) {
                    Image(systemName: "terminal")
                        .font(.system(size: 32))
                        .foregroundColor(.secondary)
                    Text(searchText.isEmpty ? String(localized: "当前没有正在运行的后台任务") : String(localized: "未找到匹配的后台任务"))
                        .font(.system(size: 14, weight: .medium))
                        .foregroundColor(.secondary)
                    if searchText.isEmpty {
                        Text("各会话中执行的后台终端命令、常驻开发服务器与定时任务会实时汇总在此处")
                            .font(.system(size: 12))
                            .foregroundColor(Color(.tertiaryLabel))
                            .multilineTextAlignment(.center)
                            .padding(.horizontal, 24)
                    }
                }
                .frame(maxWidth: .infinity)
                .padding(.vertical, 28)
            }
        } else {
            if list.count > 1 {
                Section {
                    Button(role: .destructive) {
                        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                        showStopAllTasksConfirm = true
                    } label: {
                        HStack {
                            Image(systemName: "stop.circle.fill")
                            Text("一键停止全部后台任务 (\(list.count))")
                                .font(.system(size: 14, weight: .semibold))
                            Spacer()
                        }
                    }
                }
            }

            let currentTasks = list.filter { $0.conversationId == currentConversationId }
            let otherTasks = list.filter { $0.conversationId != currentConversationId }

            if !currentTasks.isEmpty {
                Section(header: Text("当前会话任务 (\(currentTasks.count))")) {
                    ForEach(currentTasks) { task in
                        backgroundTaskRow(task, isCurrentSession: true)
                    }
                }
            }

            if !otherTasks.isEmpty {
                Section(header: Text(currentConversationId != nil ? String(localized: "其他会话任务 (\(otherTasks.count))", locale: AppUILanguage.westernDigitLocale) : String(localized: "正在运行的后台任务 (\(otherTasks.count))", locale: AppUILanguage.westernDigitLocale))) {
                    ForEach(otherTasks) { task in
                        backgroundTaskRow(task, isCurrentSession: false)
                    }
                }
            }
        }
    }

    @ViewBuilder
    func backgroundTaskRow(_ task: GlobalBackgroundTaskItem, isCurrentSession: Bool) -> some View {
        let isStopping = stoppingTaskIds.contains(task.id)
        let isLogExpanded = expandedLogTaskIds.contains(task.id)
        let isLoadingLog = loadingLogTaskIds.contains(task.id)
        let isCopied = copiedTaskId == task.id

        VStack(alignment: .leading, spacing: 8) {
            // 1. Header: Type Badge + Title + Elapsed + Stop Button
            HStack(alignment: .center, spacing: 6) {
                let badgeTitle = task.isDaemon ? String(localized: "常驻守护") : (task.toolName == "schedule" ? String(localized: "定时任务") : String(localized: "后台命令"))
                let badgeColor: Color = task.isDaemon ? .blue : (task.toolName == "schedule" ? .orange : .indigo)

                Text(badgeTitle)
                    .font(.system(size: 10.5, weight: .semibold))
                    .lineLimit(1)
                    .fixedSize(horizontal: true, vertical: false)
                    .foregroundColor(badgeColor)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 2)
                    .background(badgeColor.opacity(0.12))
                    .clipShape(Capsule())

                Text(task.displayTitle)
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundColor(.primary)
                    .lineLimit(1)

                if let elapsed = task.elapsedText {
                    Text(elapsed)
                        .font(.system(size: 11, weight: .medium, design: .monospaced))
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)
                        .foregroundColor(.secondary)
                        .padding(.horizontal, 6)
                        .padding(.vertical, 2)
                        .background(Color(.tertiarySystemFill))
                        .clipShape(Capsule())
                }

                Spacer()

                Button {
                    UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                    if task.isDaemon || settings.confirmBeforeStop {
                        pendingStopTask = task
                    } else {
                        Task { await stopSingleTask(task) }
                    }
                } label: {
                    if isStopping {
                        ProgressView().controlSize(.small)
                    } else {
                        Image(systemName: "stop.circle.fill")
                            .font(.system(size: 20))
                            .foregroundColor(.red.opacity(0.9))
                    }
                }
                .buttonStyle(.plain)
                .accessibilityLabel(String(localized: "停止任务 \(task.displayTitle)"))
                .disabled(isStopping)
            }

            // 2. Session & Workspace Bar (Clickable to jump when not current session)
            Button {
                guard !isCurrentSession, let onSelect = onSelectConversation else { return }
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                dismiss()
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.15) {
                    onSelect(task.conversationId)
                }
            } label: {
                HStack(spacing: 5) {
                    Image(systemName: isCurrentSession ? "bubble.left.fill" : "folder.fill")
                        .font(.system(size: 11))
                        .foregroundColor(.indigo)
                    if let ws = task.workspaceName, !ws.isEmpty {
                        Text(ws)
                            .font(.system(size: 11.5, weight: .semibold))
                            .foregroundColor(.indigo)
                        Text("·")
                            .font(.system(size: 11.5))
                            .foregroundColor(.secondary)
                    }
                    Text(task.conversationTitle)
                        .font(.system(size: 12))
                        .foregroundColor(.secondary)
                        .lineLimit(1)
                    Spacer()
                    if !isCurrentSession && onSelectConversation != nil {
                        HStack(spacing: 2) {
                            Text("跳转会话")
                                .font(.system(size: 11, weight: .medium))
                                .lineLimit(1)
                            Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                                .font(.system(size: 9.5, weight: .bold))
                        }
                        .fixedSize(horizontal: true, vertical: false)
                        .layoutPriority(1)
                        .foregroundColor(.indigo)
                    }
                }
                .padding(.horizontal, 8)
                .padding(.vertical, 5)
                .background(Color(.secondarySystemBackground))
                .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
            }
            .buttonStyle(.plain)

            // 3. Command Line + Copy + Log Toggle
            if !task.commandLine.isEmpty {
                VStack(alignment: .leading, spacing: 6) {
                    Text(task.commandLine)
                        .font(.system(size: 11.5, design: .monospaced))
                        .foregroundColor(.primary.opacity(0.88))
                        .lineLimit(3)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(8)
                        .background(Color(.tertiarySystemFill))
                        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))

                    HStack(spacing: 12) {
                        Button {
                            UIPasteboard.general.string = task.commandLine
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            copiedTaskId = task.id
                            DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) {
                                if copiedTaskId == task.id { copiedTaskId = nil }
                            }
                        } label: {
                            HStack(spacing: 3) {
                                Image(systemName: isCopied ? "checkmark" : "doc.on.doc")
                                    .font(.system(size: 11))
                                Text(isCopied ? String(localized: "已复制命令") : String(localized: "复制命令"))
                                    .font(.system(size: 11.5, weight: .medium))
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.85)
                            }
                            .foregroundColor(isCopied ? .green : .secondary)
                        }
                        .buttonStyle(.plain)

                        if let logUri = task.logUri, !logUri.isEmpty {
                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                if isLogExpanded {
                                    expandedLogTaskIds.remove(task.id)
                                } else {
                                    expandedLogTaskIds.insert(task.id)
                                    Task { await fetchTaskLog(task) }
                                }
                            } label: {
                                HStack(spacing: 3) {
                                    Image(systemName: "text.alignleft")
                                        .flipsForRightToLeftLayoutDirection(true)
                                        .font(.system(size: 11))
                                    Text(isLogExpanded ? String(localized: "收起终端日志") : String(localized: "查看最新终端日志"))
                                        .font(.system(size: 11.5, weight: .medium))
                                        .lineLimit(1)
                                        .minimumScaleFactor(0.85)
                                }
                                .foregroundColor(.indigo)
                            }
                            .buttonStyle(.plain)
                        }

                        if isLogExpanded {
                            Spacer(minLength: 4)
                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                Task { await fetchTaskLog(task) }
                            } label: {
                                HStack(spacing: 3) {
                                    Image(systemName: "arrow.clockwise")
                                        .font(.system(size: 10.5, weight: .semibold))
                                    Text("刷新")
                                        .font(.system(size: 11, weight: .medium))
                                        .lineLimit(1)
                                }
                                .fixedSize(horizontal: true, vertical: false)
                                .foregroundColor(.secondary)
                            }
                            .buttonStyle(.plain)
                        }
                    }
                }
            }

            // 4. Expanded Log Output Tail
            if isLogExpanded {
                VStack(alignment: .leading, spacing: 4) {
                    if isLoadingLog && taskLogs[task.id] == nil {
                        HStack(spacing: 6) {
                            ProgressView().controlSize(.small)
                            Text("正在读取日志尾部...")
                                .font(.system(size: 11.5))
                                .foregroundColor(.secondary)
                        }
                        .padding(8)
                    } else {
                        let logText = (taskLogs[task.id] ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                        ScrollView(.vertical, showsIndicators: true) {
                            Text(logText.isEmpty ? String(localized: "（暂无终端日志输出）") : logText)
                                .font(.system(size: 11, design: .monospaced))
                                .foregroundColor(.primary.opacity(0.85))
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .textSelection(.enabled)
                        }
                        .frame(maxHeight: 160)
                        .padding(8)
                        .background(Color(.secondarySystemBackground))
                        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                    }
                }
            }
        }
        .padding(.vertical, 4)
    }

    func fetchTaskLog(_ task: GlobalBackgroundTaskItem) async {
        guard let url = settings.serverURL else { return }
        loadingLogTaskIds.insert(task.id)
        defer { loadingLogTaskIds.remove(task.id) }
        if let resp = try? await APIClient.shared.fetchBackgroundTaskLog(
            conversationId: task.conversationId,
            taskId: task.taskId,
            logUri: task.logUri,
            baseURL: url
        ) {
            taskLogs[task.id] = resp.content
        }
    }

    func stopSingleTask(_ task: GlobalBackgroundTaskItem) async {
        guard let url = settings.serverURL else { return }
        stoppingTaskIds.insert(task.id)
        defer { stoppingTaskIds.remove(task.id) }
        do {
            try await APIClient.shared.stopTask(
                cascadeId: task.conversationId,
                stepIndex: task.stepIndex,
                taskId: task.taskId,
                baseURL: url
            )
            backgroundTasks.removeAll { $0.id == task.id }
            onTasksChanged?(backgroundTasks)
            if let refreshed = try? await APIClient.shared.fetchGlobalBackgroundTasks(baseURL: url) {
                backgroundTasks = refreshed
                onTasksChanged?(refreshed)
            }
        } catch {
            actionErrorMessage = error.localizedDescription
        }
    }

    func stopAllBackgroundTasks(_ tasks: [GlobalBackgroundTaskItem]) async {
        guard let url = settings.serverURL else { return }
        for t in tasks {
            stoppingTaskIds.insert(t.id)
        }
        var firstError: Error? = nil
        for t in tasks {
            do {
                try await APIClient.shared.stopTask(
                    cascadeId: t.conversationId,
                    stepIndex: t.stepIndex,
                    taskId: t.taskId,
                    baseURL: url
                )
            } catch {
                if firstError == nil { firstError = error }
            }
        }
        stoppingTaskIds.removeAll()
        if let refreshed = try? await APIClient.shared.fetchGlobalBackgroundTasks(baseURL: url) {
            backgroundTasks = refreshed
            onTasksChanged?(refreshed)
        } else if firstError == nil {
            backgroundTasks.removeAll()
            onTasksChanged?([])
        }
        if let firstError {
            actionErrorMessage = firstError.localizedDescription
        }
    }

}
