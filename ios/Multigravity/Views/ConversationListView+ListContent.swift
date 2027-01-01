import AVFoundation
import Observation
import QuartzCore
import SwiftUI


extension ConversationListView {
    var demoModeRibbonRow: some View {
        HStack(spacing: 8) {
            Image(systemName: "play.circle.fill")
                .font(.system(size: 13, weight: .semibold))
                .foregroundColor(.indigo)

            Text(String(localized: "离线演示模式 · 本地示例数据"))
                .font(.system(size: 12.5, weight: .medium))
                .foregroundColor(.primary.opacity(0.88))
                .lineLimit(1)
                .minimumScaleFactor(0.82)

            Spacer(minLength: 4)

            Menu {
                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    showQRScanner = true
                } label: {
                    Label(String(localized: "扫描电脑端配对二维码"), systemImage: "qrcode.viewfinder")
                }

                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    showDemoDesktopSetupSheet = true
                } label: {
                    Label(String(localized: "查看电脑端安装指引"), systemImage: "desktopcomputer")
                }

                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    showManualInput = true
                } label: {
                    Label(String(localized: "粘贴配对链接或手动输入"), systemImage: "link")
                }

                Divider()

                Button(role: .destructive) {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    showExitDemoAlert = true
                } label: {
                    Label(String(localized: "退出演示模式"), systemImage: "rectangle.portrait.and.arrow.right")
                }
            } label: {
                HStack(spacing: 3) {
                    Text(String(localized: "连接电脑"))
                        .font(.system(size: 12, weight: .semibold))
                        .lineLimit(1)
                    Image(systemName: "chevron.right")
                        .flipsForRightToLeftLayoutDirection(true)
                        .font(.system(size: 9.5, weight: .bold))
                }
                .fixedSize(horizontal: true, vertical: false)
                .foregroundColor(.indigo)
                .padding(.horizontal, 9)
                .padding(.vertical, 4)
                .background(Capsule().fill(Color.indigo.opacity(0.14)))
            }
            .buttonStyle(.borderless)
            .layoutPriority(1)
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 7)
        .background(Color(uiColor: .secondarySystemBackground))
        .clipShape(Capsule())
        .overlay(
            Capsule()
                .stroke(Color.indigo.opacity(0.28), lineWidth: 0.8)
        )
    }

    var globalBackgroundTasksCapsule: some View {
        let count = viewModel.globalBackgroundTasks.count
        let daemonCount = viewModel.globalBackgroundTasks.filter(\.isDaemon).count
        return Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            showBackgroundTasksSheet = true
        } label: {
            HStack(spacing: 8) {
                Image(systemName: "terminal.fill")
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundColor(.indigo)

                Text(daemonCount > 0
                     ? (daemonCount == 1
                        ? String(localized: "\(count) 个后台任务运行中（1 个常驻）", locale: AppUILanguage.westernDigitLocale)
                        : String(localized: "\(count) 个后台任务运行中（\(daemonCount) 个常驻）", locale: AppUILanguage.westernDigitLocale))
                     : (count == 1
                        ? String(localized: "1 个后台任务运行中")
                        : String(localized: "\(count) 个后台任务运行中", locale: AppUILanguage.westernDigitLocale)))
                    .font(.system(size: 12, weight: .medium))
                    .foregroundColor(.primary)
                    .lineLimit(1)
                    .minimumScaleFactor(0.85)
                    .contentTransition(.numericText())
                    .animation(.spring(response: 0.35, dampingFraction: 0.8), value: count)
                    .animation(.spring(response: 0.35, dampingFraction: 0.8), value: daemonCount)

                Spacer(minLength: 4)

                HStack(spacing: 3) {
                    Text("管理")
                        .font(.system(size: 11.5, weight: .semibold))
                        .lineLimit(1)
                    Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                        .font(.system(size: 9.5, weight: .bold))
                }
                .fixedSize(horizontal: true, vertical: false)
                .layoutPriority(1)
                .foregroundColor(.indigo)
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 8)
            .background(Color(uiColor: .secondarySystemBackground))
            .clipShape(Capsule())
            .overlay(
                Capsule()
                    .stroke(Color.indigo.opacity(0.28), lineWidth: 0.8)
            )
        }
        .buttonStyle(.plain)
    }

    func hiddenPendingApprovalCapsule(count: Int) -> some View {
        Button {
            clearWorkspaceFilter()
        } label: {
            HStack(spacing: 8) {
                Image(systemName: "exclamationmark.circle.fill")
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundColor(.orange)

                Text(count == 1
                     ? String(localized: "其他工作区有 1 个待审批")
                     : String(localized: "其他工作区有 \(count) 个待审批", locale: AppUILanguage.westernDigitLocale))
                    .font(.system(size: 12, weight: .medium))
                    .foregroundColor(.primary)
                    .lineLimit(1)
                    .minimumScaleFactor(0.85)
                    .contentTransition(.numericText())

                Spacer(minLength: 4)

                HStack(spacing: 2) {
                    Text("查看")
                        .font(.system(size: 11.5, weight: .semibold))
                        .foregroundColor(.orange)
                        .lineLimit(1)
                    Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                        .font(.system(size: 9.5, weight: .bold))
                        .foregroundColor(.orange.opacity(0.85))
                }
                .fixedSize(horizontal: true, vertical: false)
                .layoutPriority(1)
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 8)
            .background(Color.orange.opacity(0.10))
            .clipShape(Capsule())
            .overlay(
                Capsule()
                    .stroke(Color.orange.opacity(0.32), lineWidth: 0.8)
            )
        }
        .buttonStyle(.plain)
    }
    

    func workspaceFilterCapsule(for filter: ConversationListViewModel.WorkspaceFilter) -> some View {
        let totalCount = viewModel.workspaceTotalCount
        let options = viewModel.availableWorkspaceFilters
        return HStack(spacing: 8) {
            Menu {
                Button {
                    clearWorkspaceFilter()
                } label: {
                    Label(String(localized: "全部会话 (\(viewModel.totalVisibleCount))", locale: AppUILanguage.westernDigitLocale), systemImage: "tray.full")
                }

                if !options.isEmpty {
                    Divider()
                    ForEach(options) { opt in
                        Button {
                            selectWorkspaceFilter(opt.filter)
                        } label: {
                            HStack {
                                Label(
                                    "\(opt.filter.displayName) (\(opt.count))",
                                    systemImage: opt.filter.isArchived ? "archivebox" : (opt.filter.isStarred ? "star" : (opt.filter.isPureChat ? "bubble.left" : (opt.isScheduledTask ? "alarm" : "folder")))
                                )
                                if opt.filter == filter {
                                    Image(systemName: "checkmark")
                                }
                            }
                        }
                    }
                }

                Divider()
                Section(String(localized: "会话排序")) {
                    ForEach(AppSettings.ConversationSortOrder.allCases) { sortMode in
                        Button {
                            selectConversationSortOrder(sortMode)
                        } label: {
                            Label(
                                sortMode.displayName,
                                systemImage: settings.conversationSortOrder == sortMode ? "checkmark" : sortMode.iconName
                            )
                        }
                    }
                }
            } label: {
                HStack(spacing: 6) {
                    Image(systemName: filter.isArchived ? "archivebox.fill" : (filter.isStarred ? "star.fill" : (filter.isPureChat ? "bubble.left.fill" : "folder.fill")))
                        .font(.system(size: 11.5, weight: .semibold))
                        .foregroundColor(filter.isStarred ? .yellow : .indigo)
                    Text(filter.displayName)
                        .font(.system(size: 12.5, weight: .semibold, design: workspaceDisplayFontDesign(for: filter.displayName, preferDefault: filter.isPureChat || filter.isArchived || filter.isStarred)))
                        .foregroundColor(.primary)
                        .lineLimit(1)
                    if viewModel.isScheduledWorkspaceFilter(filter) {
                        Image(systemName: "alarm")
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundColor(.secondary)
                            .fixedSize()
                            .accessibilityLabel(String(localized: "定时任务"))
                    }
                    Image(systemName: "chevron.down")
                        .font(.system(size: 9.5, weight: .bold))
                        .foregroundColor(.secondary)
                }
                .padding(.vertical, 2)
                .contentShape(Rectangle())
            }
            .buttonStyle(.borderless)

            Spacer(minLength: 4)

            Text(String(localized: "\(totalCount) 个会话", locale: AppUILanguage.westernDigitLocale))
                .font(.system(size: 11.5, weight: .medium))
                .foregroundColor(.secondary)
                .lineLimit(1)
                .fixedSize(horizontal: true, vertical: false)
                .contentTransition(.numericText())

            Button {
                clearWorkspaceFilter()
            } label: {
                Image(systemName: "xmark.circle.fill")
                    .font(.system(size: 15))
                    .foregroundColor(.secondary)
                    .padding(.leading, 2)
                    .contentShape(Circle())
            }
            .buttonStyle(.borderless)
            .accessibilityLabel(String(localized: "退出项目筛选"))
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 8)
        .background(Color(uiColor: .secondarySystemBackground))
        .clipShape(Capsule())
        .overlay(
            Capsule()
                .stroke(Color.indigo.opacity(0.28), lineWidth: 0.8)
        )
    }

    var shouldUseCollapsedHostHeader: Bool {
        settings.isPaired && !settings.isDemoMode && gatewayStore.hasMultipleGateways
    }

    var resolvedHomeLargeTitle: String {
        guard settings.showActiveHostAsHomeTitle, settings.isPaired, !settings.isDemoMode else {
            return "Multigravity"
        }
        let hostName = gatewayStore.activeProfile?.resolvedDisplayName
            .trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        return hostName.isEmpty ? "Multigravity" : hostName
    }

    var collapsedNavigationTitleView: some View {
        let isMultiHost = shouldUseCollapsedHostHeader
        let titleText = isMultiHost
            ? (gatewayStore.activeProfile?.resolvedDisplayName ?? "Multigravity")
            : resolvedHomeLargeTitle
        let hasPendingAction = isMultiHost && gatewayStore.hasInactivePendingAction
        return CollapsedNavigationTitleView(
            navTitleState: navTitleState,
            isMultiHost: isMultiHost,
            titleText: titleText,
            hasPendingAction: hasPendingAction,
            gatewayPickerState: gatewayPickerState,
            onTap: { anchorRectInWindow, windowSize in
                if shouldUseCollapsedHostHeader {
                    let columnRect: CGRect? = usesSplitLayout
                        ? CGRect(x: 0, y: 0, width: splitColumnMetrics.sidebarWidth, height: windowSize.height)
                        : nil
                    handleMultiHostTitleTap(
                        anchorRect: anchorRectInWindow,
                        containerSize: windowSize,
                        columnRect: columnRect
                    )
                } else {
                    handleEasterEggTap()
                }
            },
            canBeginLongPress: {
                AppSettings.shared.isPaired && !AppSettings.shared.isDemoMode
            },
            onLongPressBegan: { anchorRectInWindow, windowSize in
                resetEasterEggTapStreak()
                gatewayPickerState.containerSize = windowSize
                GatewayProfileStore.shared.updateActiveSummary(from: viewModel.conversations)
                let columnRect: CGRect? = usesSplitLayout
                    ? CGRect(x: 0, y: 0, width: splitColumnMetrics.sidebarWidth, height: windowSize.height)
                    : nil
                gatewayPickerState.open(
                    anchorRect: anchorRectInWindow,
                    centered: true,
                    columnRect: columnRect
                )
            },
            onLongPressChanged: { pointInWindow in
                gatewayPickerState.updateDrag(
                    at: pointInWindow,
                    profileCount: GatewayProfileStore.shared.profiles.count
                )
            },
            onLongPressEnded: {
                gatewayPickerState.endDrag(
                    profiles: GatewayProfileStore.shared.profiles,
                    onSelectProfile: { profile in
                        _ = GatewaySwitcher.shared.switchTo(
                            profileId: profile.id,
                            currentConversations: viewModel.conversations,
                            showToast: true
                        )
                    },
                    onAddGateway: {
                        openAddGatewayFlow()
                    }
                )
            },
            onLongPressCancelled: {
                gatewayPickerState.dismiss()
            },
            canHorizontalSwipe: {
                AppSettings.shared.isPaired
                    && !AppSettings.shared.isDemoMode
                    && GatewayProfileStore.shared.hasMultipleGateways
                    && !gatewayPickerState.isPresented
            },
            onHorizontalSwipe: { step in
                resetEasterEggTapStreak()
                UIImpactFeedbackGenerator(style: .rigid).impactOccurred()
                _ = GatewaySwitcher.shared.cycle(
                    step: step,
                    currentConversations: viewModel.conversations,
                    showToast: true
                )
            }
        )
    }


    var listView: some View {
        let snapshot = viewModel.derivedListSnapshot(draftsVersion: draftsVersion)
        let activeDraftIDs = snapshot.activeDraftIDs
        let statusCounts = snapshot.statusCounts
        let pendingUnreadItems = viewModel.unreadMarkableItems(in: snapshot.workspaceFiltered)
        let isQueryEmpty = snapshot.isQueryEmpty
        let filtered = snapshot.filtered
        let workspaceSections = snapshot.workspaceSections
        let headerSections = snapshot.headerSections
        let displayRows = snapshot.displayRows
        let firstConversationId = snapshot.firstConversationId
        let overflowExpandedFolderIDs = snapshot.overflowExpandedFolderIDs
        let showWorkbenchToolbar = viewModel.isGroupedByWorkspace
        let showStatusFilter = settings.showHomeStatusFilterBar
        let showPinnedWorkbenchChrome = isQueryEmpty && (!viewModel.conversations.isEmpty || viewModel.selectedWorkspaceFilter == .archived) && (showWorkbenchToolbar || showStatusFilter)
        let embedsBackgroundTasksInToolbar = showPinnedWorkbenchChrome && showWorkbenchToolbar
        let hasDemoRibbon = settings.isDemoMode
        let hasQuotaBar = viewModel.quotaResponse?.currentAccount?.resolvedQuotaDisplay(preferred: settings.selectedQuotaBucket) != nil
        let hasSyncWarning = !(viewModel.syncWarningMessage ?? "").isEmpty
        let activeWorkspaceFilter = viewModel.selectedWorkspaceFilter
        let hasHiddenPendingApproval = activeWorkspaceFilter != nil && viewModel.hiddenPendingApprovalCount > 0
        // Exact 0-based row index of `InlineWorkbenchChromeRow` in Section 0 so sticky pinning
        // triggers at the exact edge where the workbench chrome reaches the collapsed nav bar
        // (after the Quota bar and any top notices above it have scrolled smoothly out of view).
        let workbenchChromeRowIndex: Int? = showPinnedWorkbenchChrome
            ? (hasDemoRibbon ? 1 : 0)
                + (hasQuotaBar ? 1 : 0)
                + (hasSyncWarning ? 1 : 0)
                + (activeWorkspaceFilter != nil ? 1 : 0)
                + (hasHiddenPendingApproval ? 1 : 0)
            : nil

        return ScrollViewReader { listScrollProxy in
        List {
            // Section 1: Quota bar sits at top and scrolls away naturally; sync warnings / active
            // workspace filter follow; then the inline workbench chrome (grouping toolbar + status
            // filter tabs) sits underneath and pins cleanly once it reaches the collapsed nav bar.
            // Keep the workbench chrome inside Section 1 instead of `List.safeAreaInset(edge: .top)`:
            // on iOS 26/27 `UIKit.NavigationBarLargeTitleView` is pulled downward inside the scroll view
            // during pull-to-refresh, so any top `safeAreaInset` / `safeAreaBar` stays fixed while the
            // large title slides behind/below it and slices the vertical scroll indicator in half.
            Section {
                if hasDemoRibbon {
                    demoModeRibbonRow
                        .listRowInsets(EdgeInsets(top: 4, leading: 16, bottom: 4, trailing: 16))
                        .listRowSeparator(.hidden)
                        .listRowBackground(Color.clear)
                }

                if hasQuotaBar {
                    QuotaStatusBarView(account: viewModel.quotaResponse?.currentAccount, linkMonitor: viewModel.linkMonitor) {
                        showAccountQuota = true
                    }
                    .contentShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
                    .listRowInsets(EdgeInsets(top: 4, leading: 16, bottom: 4, trailing: 16))
                    .listRowSeparator(.hidden)
                    .listRowBackground(Color.clear)
                }

                if let syncWarn = viewModel.syncWarningMessage, !syncWarn.isEmpty {
                    let showSyncLaunch = viewModel.syncWarningCanLaunchUpstream || viewModel.isLaunchingUpstreamFromSyncWarning
                    let detailText = viewModel.syncWarningDetail?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
                    let canTroubleshoot = !(viewModel.syncWarningRawError ?? "").isEmpty
                    let launchTitle: String = {
                        if viewModel.isLaunchingUpstreamFromSyncWarning {
                            return viewModel.syncWarningLaunchStatusText
                                ?? (viewModel.syncWarningLaunchTarget == "cli"
                                    ? String(localized: "正在唤醒电脑端 Antigravity CLI...")
                                    : String(localized: "正在启动电脑端 Antigravity..."))
                        }
                        return viewModel.syncWarningLaunchTarget == "cli"
                            ? String(localized: "启动电脑端 Antigravity CLI")
                            : String(localized: "启动电脑端 Antigravity")
                    }()
                    VStack(alignment: .leading, spacing: 6) {
                        HStack(spacing: 8) {
                            let headerContent = HStack(spacing: 6) {
                                Image(systemName: "icloud.and.arrow.down")
                                    .font(.system(size: 13, weight: .semibold))
                                    .foregroundStyle(canTroubleshoot ? Color.orange : Color.secondary)
                                Text(syncWarn)
                                    .font(.system(size: 12.5, weight: .medium))
                                    .foregroundStyle(.primary)
                                    .lineLimit(2)
                                if canTroubleshoot, let updatedAtText = viewModel.syncWarningUpdatedAtText, !updatedAtText.isEmpty {
                                    Text(updatedAtText)
                                        .font(.system(size: 11, weight: .regular))
                                        .monospacedDigit()
                                        .foregroundStyle(.secondary)
                                        .lineLimit(1)
                                        .fixedSize()
                                        .contentTransition(.numericText())
                                }
                            }
                            if canTroubleshoot {
                                Button {
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    syncWarningTroubleshootError = viewModel.syncWarningRawError
                                    showSyncWarningTroubleshootSheet = true
                                } label: {
                                    headerContent
                                        .contentShape(Rectangle())
                                }
                                .buttonStyle(.plain)
                            } else {
                                headerContent
                            }
                            Spacer(minLength: 4)
                            if !showSyncLaunch {
                                Button {
                                    guard !viewModel.isRetryingSync else { return }
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    Task { await viewModel.retrySync() }
                                } label: {
                                    HStack(spacing: 4) {
                                        if viewModel.isRetryingSync {
                                            ProgressView()
                                                .controlSize(.mini)
                                        }
                                        Text(viewModel.isRetryingSync ? String(localized: "更新中…") : String(localized: "刷新"))
                                    }
                                    .font(.system(size: 12, weight: .semibold))
                                }
                                .disabled(viewModel.isRetryingSync)
                                .buttonStyle(.borderless)
                            }
                            Button {
                                withAnimation(.snappy(duration: 0.2)) {
                                    viewModel.clearSyncWarning()
                                }
                            } label: {
                                Image(systemName: "xmark")
                                    .font(.system(size: 11, weight: .semibold))
                                    .foregroundStyle(.secondary)
                            }
                            .buttonStyle(.plain)
                        }

                        if !detailText.isEmpty || canTroubleshoot {
                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                syncWarningTroubleshootError = viewModel.syncWarningRawError
                                showSyncWarningTroubleshootSheet = true
                            } label: {
                                HStack(alignment: .firstTextBaseline, spacing: 6) {
                                    if !detailText.isEmpty {
                                        Text(detailText)
                                            .font(.system(size: 11.5))
                                            .foregroundStyle(.secondary)
                                            .lineLimit(2)
                                            .multilineTextAlignment(.leading)
                                    }
                                    Spacer(minLength: 4)
                                    if canTroubleshoot {
                                        Text(String(localized: "排查 ›"))
                                            .font(.system(size: 11.5, weight: .semibold))
                                            .foregroundStyle(.indigo)
                                            .fixedSize()
                                    }
                                }
                                .contentShape(Rectangle())
                            }
                            .buttonStyle(.plain)
                            .disabled(!canTroubleshoot)
                        }

                        if showSyncLaunch {
                            HStack(spacing: 8) {
                                Button {
                                    guard !viewModel.isLaunchingUpstreamFromSyncWarning else { return }
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    viewModel.launchUpstreamFromSyncWarning()
                                } label: {
                                    HStack(spacing: 5) {
                                        if viewModel.isLaunchingUpstreamFromSyncWarning {
                                            ProgressView()
                                                .controlSize(.mini)
                                                .tint(.white)
                                        } else {
                                            Image(systemName: "play.fill")
                                                .font(.system(size: 10.5, weight: .semibold))
                                        }
                                        Text(launchTitle)
                                            .font(.system(size: 12, weight: .semibold))
                                            .lineLimit(1)
                                    }
                                    .foregroundColor(.white)
                                    .padding(.horizontal, 10)
                                    .padding(.vertical, 6)
                                    .background(
                                        RoundedRectangle(cornerRadius: 8, style: .continuous)
                                            .fill(Color.indigo.opacity(viewModel.isLaunchingUpstreamFromSyncWarning ? 0.72 : 1.0))
                                    )
                                }
                                .disabled(viewModel.isLaunchingUpstreamFromSyncWarning)
                                .buttonStyle(.plain)

                                Button {
                                    guard !viewModel.isRetryingSync, !viewModel.isLaunchingUpstreamFromSyncWarning else { return }
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    Task { await viewModel.retrySync() }
                                } label: {
                                    HStack(spacing: 4) {
                                        if viewModel.isRetryingSync {
                                            ProgressView()
                                                .controlSize(.mini)
                                        }
                                        Text(viewModel.isRetryingSync ? String(localized: "更新中…") : String(localized: "刷新"))
                                    }
                                    .font(.system(size: 12, weight: .semibold))
                                }
                                .disabled(viewModel.isRetryingSync || viewModel.isLaunchingUpstreamFromSyncWarning)
                                .buttonStyle(.borderless)
                            }

                            if let launchErr = viewModel.syncWarningLaunchError, !launchErr.isEmpty {
                                Text(launchErr)
                                    .font(.system(size: 11.5))
                                    .foregroundStyle(.orange)
                                    .fixedSize(horizontal: false, vertical: true)
                            }
                        }
                    }
                    .padding(.horizontal, 12)
                    .padding(.vertical, 8)
                    .background(
                        RoundedRectangle(cornerRadius: 10, style: .continuous)
                            .fill(Color(uiColor: .secondarySystemBackground))
                            .overlay(
                                RoundedRectangle(cornerRadius: 10, style: .continuous)
                                    .strokeBorder(Color.primary.opacity(0.10), lineWidth: 0.8)
                            )
                    )
                    .listRowInsets(EdgeInsets(top: 4, leading: 16, bottom: 4, trailing: 16))
                    .listRowSeparator(.hidden)
                    .listRowBackground(Color.clear)
                }

                if let activeFilter = activeWorkspaceFilter {
                    workspaceFilterCapsule(for: activeFilter)
                        .listRowInsets(EdgeInsets(top: 2, leading: 16, bottom: 4, trailing: 16))
                        .listRowSeparator(.hidden)
                        .listRowBackground(Color.clear)
                        .transition(.opacity.combined(with: .scale(scale: 0.96, anchor: .top)).combined(with: .move(edge: .top)))

                    if hasHiddenPendingApproval {
                        hiddenPendingApprovalCapsule(count: viewModel.hiddenPendingApprovalCount)
                            .listRowInsets(EdgeInsets(top: 0, leading: 16, bottom: 4, trailing: 16))
                            .listRowSeparator(.hidden)
                            .listRowBackground(Color.clear)
                            .transition(.opacity.combined(with: .scale(scale: 0.96, anchor: .top)).combined(with: .move(edge: .top)))
                    }
                }

                if showPinnedWorkbenchChrome {
                    InlineWorkbenchChromeRow(pinState: workbenchChromePinState) {
                        workbenchChromeContent(
                            showWorkbenchToolbar: showWorkbenchToolbar,
                            showStatusFilter: showStatusFilter,
                            headerSections: headerSections,
                            statusCounts: statusCounts,
                            pendingUnreadItems: pendingUnreadItems
                        )
                    }
                    .id("inline-workbench-chrome")
                    .listRowInsets(EdgeInsets())
                    .listRowSeparator(.hidden)
                    .listRowBackground(Color.clear)
                }

                if viewModel.selectedStatusFilter == .needsAction && !pendingUnreadItems.isEmpty && isQueryEmpty {
                    pendingUnreadActionBar(items: pendingUnreadItems)
                        .listRowInsets(EdgeInsets(top: 0, leading: 16, bottom: 4, trailing: 16))
                        .listRowSeparator(.hidden)
                        .listRowBackground(Color.clear)
                }

                if !viewModel.globalBackgroundTasks.isEmpty && !embedsBackgroundTasksInToolbar {
                    Group {
                        if settings.groupConversationsByWorkspace {
                            compactBackgroundTasksPill
                        } else {
                            globalBackgroundTasksCapsule
                        }
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .listRowInsets(EdgeInsets(top: 4, leading: 16, bottom: 4, trailing: 16))
                    .listRowSeparator(.hidden)
                    .listRowBackground(Color.clear)
                }
            }
            .listSectionSeparator(.hidden)

            // Section 2: Conversation rows (avoid `.listStyle(.plain)` sticky Section `header:` —
            // on iOS 27, hiding a pinned `ListCollectionViewHeaderFooter` while scrolled leaves its
            // `_UIScrollPocketContainerInteraction` active in the reuse pool and causes a persistent
            // top frosted-glass occlusion when scrolling back up).
            Section {
                if let activeFilter = viewModel.selectedWorkspaceFilter,
                   !viewModel.isAutoExitingArchive,
                   filtered.isEmpty && unmatchedContentHits.isEmpty && !viewModel.isSearchingContent {
                    if activeFilter.isArchived && viewModel.isLoadingArchivedPage {
                        HStack(spacing: 10) {
                            ProgressView()
                                .controlSize(.small)
                            Text(String(localized: "正在加载归档会话…"))
                                .font(.system(size: 13.5, weight: .medium))
                                .foregroundColor(.secondary)
                        }
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 44)
                        .listRowInsets(EdgeInsets(top: 6, leading: 16, bottom: 6, trailing: 16))
                        .listRowSeparator(.hidden)
                        .listRowBackground(Color.clear)
                    } else {
                        VStack(spacing: 10) {
                            Image(systemName: viewModel.searchQuery.isEmpty ? (activeFilter.isArchived ? "archivebox" : (activeFilter.isStarred ? "star" : (activeFilter.isPureChat ? "bubble.left" : "folder"))) : "magnifyingglass")
                                .font(.system(size: 28))
                                .foregroundColor(.secondary)
                            Text(viewModel.searchQuery.isEmpty
                                 ? (viewModel.selectedStatusFilter == .all
                                    ? String(localized: "「\(activeFilter.displayName)」暂无会话")
                                    : String(localized: "「\(activeFilter.displayName)」暂无\(viewModel.selectedStatusFilter.title)会话"))
                                 : String(localized: "在「\(activeFilter.displayName)」中未找到匹配会话"))
                                .font(.system(size: 14, weight: .medium))
                                .foregroundColor(.secondary)
                            Button(viewModel.selectedStatusFilter != .all ? String(localized: "清除状态筛选") : String(localized: "查看全部会话")) {
                                if viewModel.selectedStatusFilter != .all {
                                    withAnimation(.snappy(duration: 0.22, extraBounce: 0)) {
                                        viewModel.selectedStatusFilter = .all
                                    }
                                } else {
                                    clearWorkspaceFilter()
                                }
                            }
                            .font(.system(size: 13.5, weight: .semibold))
                            .buttonStyle(.bordered)
                            .padding(.top, 2)
                        }
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 44)
                        .listRowInsets(EdgeInsets(top: 6, leading: 16, bottom: 6, trailing: 16))
                        .listRowSeparator(.hidden)
                        .listRowBackground(Color.clear)
                    }
                } else if viewModel.selectedWorkspaceFilter == nil,
                          viewModel.selectedStatusFilter != .all,
                          filtered.isEmpty && unmatchedContentHits.isEmpty && !viewModel.isSearchingContent {
                    VStack(spacing: 10) {
                        Image(systemName: "line.3.horizontal.decrease.circle")
                            .font(.system(size: 28))
                            .foregroundColor(.secondary)
                        Text(String(localized: "暂无「\(viewModel.selectedStatusFilter.title)」状态的会话"))
                            .font(.system(size: 14, weight: .medium))
                            .foregroundColor(.secondary)
                        Button(String(localized: "查看全部会话")) {
                            withAnimation(.snappy(duration: 0.22, extraBounce: 0)) {
                                viewModel.selectedStatusFilter = .all
                            }
                        }
                        .font(.system(size: 13.5, weight: .semibold))
                        .buttonStyle(.bordered)
                        .padding(.top, 2)
                    }
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 44)
                    .listRowInsets(EdgeInsets(top: 6, leading: 16, bottom: 6, trailing: 16))
                    .listRowSeparator(.hidden)
                    .listRowBackground(Color.clear)
                }

                ForEach(displayRows) { row in
                    switch row {
                    case .workspaceHeader(let section, let isFirstSection):
                        let canMoveFolder = viewModel.canDragReorderFolders
                            && viewModel.reorderableFolderPeerCount(for: section.id, in: workspaceSections) >= 2
                        workspaceFolderHeaderRow(section: section, allSections: workspaceSections, activeDraftIDs: activeDraftIDs)
                            .moveDisabled(!canMoveFolder)
                            .listRowInsets(EdgeInsets(
                                top: isFirstSection ? 4 : 10,
                                leading: 16,
                                bottom: section.isCollapsed ? 2 : 2,
                                trailing: 16
                            ))
                            .listRowSeparator(.hidden)
                            .listRowBackground(Color.clear)

                    case .workspaceOverflow(let section):
                        workspaceOverflowRow(section: section, activeDraftIDs: activeDraftIDs)
                            .moveDisabled(true)
                            .modifier(OptionalOverflowVisibilityModifier(
                                overflowFolderID: section.isOverflowExpanded ? section.id : nil,
                                rowID: "ws-overflow-\(section.id)",
                                tracker: overflowCollapseBarState
                            ))
                            .listRowInsets(EdgeInsets(
                                top: section.isOverflowExpanded ? 4 : 0,
                                leading: section.isOverflowExpanded ? 16 : 24,
                                bottom: section.isOverflowExpanded ? 6 : 8,
                                trailing: section.isOverflowExpanded ? 16 : 24
                            ))
                            .listRowSeparator(.hidden)
                            .listRowBackground(Color.clear)

                    case .branchDrawer(let parentId, let branches, let isExpanded, let aggregateStatus):
                        branchGroupDrawer(
                            parentId: parentId,
                            branches: branches,
                            isExpanded: isExpanded,
                            aggregateStatus: aggregateStatus
                        )
                        .moveDisabled(true)
                        .listRowInsets(EdgeInsets(
                            top: 0,
                            leading: 28,
                            bottom: 6,
                            trailing: 28
                        ))
                        .listRowSeparator(.hidden)
                        .listRowBackground(Color.clear)

                    case .conversation(let item, let hasAttachedBranches, let isInWorkspaceFolder, let overflowFolderID, let peerIndex, let peerCount):
                        let canMoveConv = viewModel.canDragReorderConversations && !item.isDraft && peerCount >= 2
                        reorderableConversationCard(
                            item,
                            isFirstPeekCard: item.id == firstConversationId,
                            isInWorkspaceFolder: isInWorkspaceFolder,
                            hasDraft: activeDraftIDs.contains(item.id),
                            peerIndex: peerIndex,
                            peerCount: peerCount
                        )
                        .moveDisabled(!canMoveConv)
                        .modifier(rowConfirmationModifier(for: item.id))
                        .modifier(OptionalOverflowVisibilityModifier(
                            overflowFolderID: overflowFolderID,
                            rowID: item.id,
                            tracker: overflowCollapseBarState
                        ))
                        .listRowInsets(EdgeInsets(
                            top: isInWorkspaceFolder ? 4 : 6,
                            leading: 16,
                            bottom: hasAttachedBranches ? 0 : (isInWorkspaceFolder ? 4 : 6),
                            trailing: 16
                        ))
                        .listRowSeparator(.hidden)
                        .listRowBackground(Color.clear)
                        .swipeActions(edge: .leading, allowsFullSwipe: false) {
                            if !item.isSideQuestion {
                                Button {
                                    UserDefaults.standard.set(true, forKey: "has_seen_swipe_gesture_hint")
                                    presentRowConfirmation(.pin(item), delay: 0.12)
                                } label: {
                                    Image(uiImage: Self.pinActionImage(isPinned: item.isPinned))
                                }
                                .tint(.clear)
                            }
                        }
                        .swipeActions(edge: .trailing, allowsFullSwipe: false) {
                            Button {
                                UserDefaults.standard.set(true, forKey: "has_seen_swipe_gesture_hint")
                                let impact = viewModel.deleteCascadeImpact(for: item)
                                presentRowConfirmation(
                                    .delete(item, sideBranchCount: impact.totalCount, runningSideBranchCount: impact.runningCount),
                                    delay: 0.12
                                )
                            } label: {
                                Image(uiImage: Self.trashActionImage)
                            }
                            .tint(.clear)

                            if !item.isDraft && !item.isSideQuestion {
                                Button {
                                    UserDefaults.standard.set(true, forKey: "has_seen_swipe_gesture_hint")
                                    presentRowConfirmation(.archive(item), delay: 0.12)
                                } label: {
                                    Image(uiImage: Self.archiveActionImage(isArchived: item.isArchived))
                                }
                                .tint(.clear)
                            }

                            if settings.useFloatingComposer && (item.status.isError || item.status.needsAction || item.attentionDismissed) {
                                let shouldRestore = item.attentionDismissed && !item.status.isError && !item.status.needsAction
                                Button {
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    Task { await viewModel.dismissAttention(for: item, restore: shouldRestore) }
                                } label: {
                                    Image(uiImage: Self.ignoreActionImage(isRestoring: shouldRestore))
                                }
                                .tint(.clear)
                            }
                        }
                    }
                }
                .onMove { source, destination in
                    let snapshotRows = displayRows
                    let snapshotSections = workspaceSections
                    DispatchQueue.main.async {
                        handleDisplayRowMove(
                            from: source,
                            to: destination,
                            rows: snapshotRows,
                            sections: snapshotSections
                        )
                    }
                }
                .id(reorderVisualSyncToken)

                if viewModel.selectedWorkspaceFilter == .archived,
                   viewModel.serverArchivedCount != nil,
                   (viewModel.archivedHasMore || viewModel.isLoadingArchivedPage),
                   !filtered.isEmpty {
                    Group {
                        if viewModel.isLoadingArchivedPage {
                            HStack(spacing: 8) {
                                ProgressView()
                                    .controlSize(.small)
                                Text(String(localized: "正在加载归档会话…"))
                                    .font(.system(size: 12.5, weight: .medium))
                                    .foregroundColor(.secondary)
                            }
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 12)
                        } else {
                            Button {
                                Task { await viewModel.loadArchivedConversationsPage(reset: false) }
                            } label: {
                                HStack(spacing: 6) {
                                    Image(systemName: "arrow.down.circle")
                                        .font(.system(size: 12.5, weight: .medium))
                                    Text(String(localized: "加载更多已归档会话 (\(viewModel.archivedConversations.count)/\(viewModel.archivedTotalCount))", locale: AppUILanguage.westernDigitLocale))
                                        .font(.system(size: 12.5, weight: .medium))
                                }
                                .foregroundColor(.secondary)
                                .frame(maxWidth: .infinity)
                                .padding(.vertical, 12)
                            }
                            .buttonStyle(.plain)
                            .onAppear {
                                Task { await viewModel.loadArchivedConversationsPage(reset: false) }
                            }
                        }
                    }
                    .listRowInsets(EdgeInsets(top: 4, leading: 16, bottom: 12, trailing: 16))
                    .listRowSeparator(.hidden)
                    .listRowBackground(Color.clear)
                }

                if viewModel.selectedWorkspaceFilter == nil,
                   viewModel.searchQuery.trimmingCharacters(in: .whitespaces).isEmpty,
                   viewModel.archivedCount > 0 {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        showArchivedModalSheet = true
                    } label: {
                        HStack(spacing: 6) {
                            Image(systemName: "archivebox")
                                .font(.system(size: 12, weight: .medium))
                            Text(String(localized: "已归档会话 (\(viewModel.archivedCount))", locale: AppUILanguage.westernDigitLocale))
                                .font(.system(size: 12.5, weight: .medium))
                            Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                                .font(.system(size: 10, weight: .semibold))
                        }
                        .foregroundColor(.secondary)
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 10)
                    }
                    .buttonStyle(.plain)
                    .listRowInsets(EdgeInsets(top: 4, leading: 16, bottom: 10, trailing: 16))
                    .listRowSeparator(.hidden)
                    .listRowBackground(Color.clear)
                }
            }
            .listSectionSeparator(.hidden)

            // 对话内容命中（language_server 全文搜索），与上面的标题/工作区匹配并列
            if !viewModel.searchQuery.trimmingCharacters(in: .whitespaces).isEmpty,
               !unmatchedContentHits.isEmpty || viewModel.isSearchingContent {
                Section {
                    HStack(spacing: 8) {
                        Text("对话内容匹配")
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundColor(.secondary)
                        if viewModel.isSearchingContent {
                            ProgressView().scaleEffect(0.6)
                        }
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .listRowInsets(EdgeInsets(top: 12, leading: 16, bottom: 4, trailing: 16))
                    .listRowSeparator(.hidden)
                    .listRowBackground(Color.clear)

                    ForEach(unmatchedContentHits) { hit in
                        contentHitRow(hit)
                            .contentShape(Rectangle())
                            .onTapGesture { openConversation(hit.item, includeSideQuestionParent: true) }
                            .listRowInsets(EdgeInsets(top: 6, leading: 16, bottom: 6, trailing: 16))
                            .listRowSeparator(.hidden)
                            .listRowBackground(Color.clear)
                    }
                }
                .listSectionSeparator(.hidden)
            }
        }
        .listStyle(.plain)
        .listRowSpacing(0)
        .listSectionSpacing(0)
        .environment(\.defaultMinListRowHeight, 0)
        .overlay(alignment: .top) {
            if showPinnedWorkbenchChrome {
                PinnedWorkbenchChromeOverlay(pinState: workbenchChromePinState) {
                    workbenchChromeContent(
                        showWorkbenchToolbar: showWorkbenchToolbar,
                        showStatusFilter: showStatusFilter,
                        headerSections: headerSections,
                        statusCounts: statusCounts,
                        pendingUnreadItems: pendingUnreadItems
                    )
                }
            }
        }
        .animation(.spring(response: 0.34, dampingFraction: 0.86), value: viewModel.selectedWorkspaceFilter)
        .background(
            ListScrollMetricsBridge(
                state: listEdgeJumpState,
                workbenchPinState: workbenchChromePinState,
                workbenchRowIndex: workbenchChromeRowIndex,
                onPullRefresh: {
                    await viewModel.pullToRefresh()
                }
            )
        )
        .safeAreaInset(edge: .bottom, spacing: 0) {
            ListBottomFloatingOverlayView(
                tracker: overflowCollapseBarState,
                viewModel: viewModel,
                validOverflowFolderIDs: overflowExpandedFolderIDs,
                onCollapseOverflow: { folderID in
                    conversationDragState.reset()
                    withAnimation(.snappy(duration: 0.25, extraBounce: 0)) {
                        viewModel.toggleFolderOverflow(folderID)
                    }
                    overflowCollapseBarState.clear(folderID: folderID)
                    pendingFolderScrollAnchor = .top
                    pendingFolderScrollTargetID = folderID
                }
            )
        }
        .overlay(alignment: .bottomTrailing) {
            ListEdgeJumpFloatingButtonView(
                state: listEdgeJumpState,
                isSuppressed: !viewModel.searchQuery.trimmingCharacters(in: .whitespaces).isEmpty
                    || viewModel.isFolderReorderCollapseActive,
                iconTheme: settings.homeIconTheme,
                onJumpToTop: {
                    scrollToTopAnimatedToken += 1
                },
                onJumpToBottom: {
                    scrollToBottomToken += 1
                }
            )
        }
        .onChange(of: viewModel.selectedStatusFilter) { _, _ in
            overflowCollapseBarState.clearAll()
        }
        .onChange(of: showPinnedWorkbenchChrome) { _, isShown in
            if !isShown {
                workbenchChromePinState.reset()
            }
        }
        .onChange(of: pendingFolderScrollTargetID) { _, targetID in
            guard let targetID else { return }
            let anchor = pendingFolderScrollAnchor
            let shouldClearPinnedBar = (anchor == .top) && showPinnedWorkbenchChrome
            let isFirstSection = workspaceSections.first?.id == targetID
            let pinnedBarHeight: CGFloat = (showWorkbenchToolbar && showStatusFilter) ? 84 : 44
            let availableH = max(360, (layoutGeometry.height > 0 ? layoutGeometry.height : 700) - 200)
            let resolvedAnchor: UnitPoint = shouldClearPinnedBar
                ? UnitPoint(x: 0.5, y: min(0.24, max(0.06, pinnedBarHeight / availableH)))
                : anchor
            DispatchQueue.main.async {
                withAnimation(.snappy(duration: 0.32, extraBounce: 0)) {
                    if shouldClearPinnedBar && isFirstSection {
                        listScrollProxy.scrollTo("inline-workbench-chrome", anchor: .top)
                    } else {
                        listScrollProxy.scrollTo("ws-header-\(targetID)", anchor: resolvedAnchor)
                    }
                }
                pendingFolderScrollTargetID = nil
            }
        }
        }
    }

    var hasActiveHomeQuickViewOption: Bool {
        settings.showActiveHostAsHomeTitle
            || settings.conversationGroupBy != .none
            || settings.showHomeStatusFilterBar
            || settings.showConversationBranchBadge
    }

    var homeQuickViewMenuToolbarButton: some View {
        // Use a semantic `Label` so iOS 26/27 bridges the bottom-bar `Menu` to a native
        // `_UIButtonBarButton` covering the full 48×48 Liquid Glass circle (a styled bare `Image`
        // falls back to a custom `HostingUIButton` at ~28.7×36pt, leaving dead rings around edges).
        // `.menuOrder(.fixed)` keeps top-to-bottom order even when opening upward from `.bottomBar`.
        Menu {
            homeQuickViewMenuContent()
        } label: {
            Label(String(localized: "列表展示"), systemImage: "slider.horizontal.3")
                .labelStyle(.iconOnly)
        }
        .tint(settings.homeIconTheme.swiftUIColor)
        .menuOrder(.fixed)
        .accessibilityLabel(String(localized: "列表展示"))
        .accessibilityIdentifier("mgy.homeQuickViewMenuButton")
    }

    var homeQuickViewMenuSplitCircleButton: some View {
        Menu {
            homeQuickViewMenuContent()
        } label: {
            Image(systemName: "slider.horizontal.3")
                .font(.system(size: 17, weight: .semibold))
                .foregroundStyle(settings.homeIconTheme.swiftUIColor)
                .frame(width: 48, height: 48)
                .contentShape(Circle())
        }
        .menuOrder(.fixed)
        .buttonStyle(.plain)
        .contentShape(Circle())
        .mgyGlassCircle()
        .accessibilityLabel(String(localized: "列表展示"))
        .accessibilityIdentifier("mgy.homeQuickViewMenuButton")
    }

    @ViewBuilder
    func homeBottomNewChatMenuContent() -> some View {
        let options = buildQuickNewChatPickerOptions()
        let workspaceOptions = options.filter {
            if case .project = $0.action { return true }
            return false
        }
        let actionOptions = options.filter {
            if case .project = $0.action { return false }
            return true
        }

        ForEach(workspaceOptions) { option in
            if option.isDefault {
                Toggle(isOn: Binding(
                    get: { true },
                    set: { _ in
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        handleQuickNewChatPickerSelect(option)
                    }
                )) {
                    Label(option.title, systemImage: option.iconName)
                }
            } else {
                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    handleQuickNewChatPickerSelect(option)
                } label: {
                    Label(option.title, systemImage: option.iconName)
                }
            }
        }

        if !workspaceOptions.isEmpty && !actionOptions.isEmpty {
            Divider()
        }

        ForEach(actionOptions) { option in
            if option.isDefault {
                Toggle(isOn: Binding(
                    get: { true },
                    set: { _ in
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        handleQuickNewChatPickerSelect(option)
                    }
                )) {
                    Label(option.title, systemImage: option.iconName)
                }
            } else {
                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    handleQuickNewChatPickerSelect(option)
                } label: {
                    Label(option.title, systemImage: option.iconName)
                }
            }
        }
    }

    var homeBottomNewChatTargetSubtitle: String? {
        settings.quickNewChatButtonSubtitle(from: availableQuickNewChatProjects())
    }

    @ViewBuilder
    func homeQuickViewMenuContent() -> some View {
        let currentGroupBy = settings.conversationGroupBy
        let isGrouped = currentGroupBy != .none
        let preferredGroupBy = isGrouped ? currentGroupBy : settings.lastActiveConversationGroupBy

        // 第一组：主机名大标题
        Toggle(isOn: Binding(
            get: { settings.showActiveHostAsHomeTitle },
            set: { newValue in
                dismissHomeDiscoveryTooltips()
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                withAnimation(.snappy(duration: 0.22, extraBounce: 0)) {
                    settings.showActiveHostAsHomeTitle = newValue
                }
            }
        )) {
            Label(
                String(localized: "主机名大标题"),
                systemImage: "rectangle.topthird.inset.filled"
            )
        }

        Divider()

        // 第二组：配额匀速刻度针
        Toggle(isOn: Binding(
            get: { settings.weeklyPaceCursorEnabled },
            set: { newValue in
                dismissHomeDiscoveryTooltips()
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                withAnimation(.snappy(duration: 0.22, extraBounce: 0)) {
                    settings.weeklyPaceCursorEnabled = newValue
                }
            }
        )) {
            Label(
                String(localized: "配额匀速刻度针"),
                systemImage: "gauge.with.needle"
            )
        }

        Divider()

        // 第三组：列表展示（列表分组 / 状态筛选 / 分支标签 / 项目聚合）
        Toggle(isOn: Binding(
            get: { settings.conversationGroupBy != .none },
            set: { newValue in
                dismissHomeDiscoveryTooltips()
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                conversationDragState.reset()
                if newValue, let active = viewModel.selectedWorkspaceFilter, !active.isArchived {
                    clearWorkspaceFilter()
                }
                withAnimation(.snappy(duration: 0.26, extraBounce: 0)) {
                    settings.setConversationGroupingEnabled(newValue)
                }
            }
        )) {
            Label(
                String(localized: "列表分组"),
                systemImage: preferredGroupBy.iconName
            )
        }

        Toggle(isOn: Binding(
            get: { settings.showHomeStatusFilterBar },
            set: { newValue in
                dismissHomeDiscoveryTooltips()
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                withAnimation(.snappy(duration: 0.24, extraBounce: 0)) {
                    settings.showHomeStatusFilterBar = newValue
                }
            }
        )) {
            Label(
                String(localized: "状态筛选"),
                systemImage: "line.3.horizontal.decrease.circle"
            )
        }

        Toggle(isOn: Binding(
            get: { settings.showConversationBranchBadge },
            set: { newValue in
                dismissHomeDiscoveryTooltips()
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                withAnimation(.snappy(duration: 0.22, extraBounce: 0)) {
                    settings.showConversationBranchBadge = newValue
                }
            }
        )) {
            Label(
                String(localized: "分支标签"),
                systemImage: "arrow.triangle.branch"
            )
        }

        Toggle(isOn: Binding(
            get: { settings.cardIconWorkspaceFilterEnabled },
            set: { newValue in
                dismissHomeDiscoveryTooltips()
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                withAnimation(.snappy(duration: 0.22, extraBounce: 0)) {
                    settings.cardIconWorkspaceFilterEnabled = newValue
                }
            }
        )) {
            Label(
                String(localized: "项目聚合"),
                systemImage: "folder.badge.gearshape"
            )
        }

        Divider()

        // 第四组：已归档
        Button {
            dismissHomeDiscoveryTooltips()
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            showArchivedModalSheet = true
        } label: {
            let archivedCount = viewModel.archivedCount
            let archivedTitle = archivedCount > 0
                ? "\(String(localized: "已归档")) (\(archivedCount))"
                : String(localized: "已归档")
            Label(archivedTitle, systemImage: "archivebox")
        }
    }

    @ViewBuilder
    func workbenchChromeContent(
        showWorkbenchToolbar: Bool,
        showStatusFilter: Bool,
        headerSections: [ConversationListViewModel.WorkspaceSection],
        statusCounts: ConversationListViewModel.StatusFilterCounts,
        pendingUnreadItems: [ConversationItem]
    ) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            if showWorkbenchToolbar {
                workspaceSectionsToolbar(sections: headerSections)
            }
            if showStatusFilter {
                statusQuickFilterBar(counts: statusCounts, pendingUnreadItems: pendingUnreadItems)
            }
        }
        .padding(.horizontal, 16)
        .padding(.top, 4)
        .padding(.bottom, 6)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    func presentRowConfirmation(_ confirmation: ConversationRowConfirmation, delay: TimeInterval = 0) {
        pendingRowConfirmationTask?.cancel()
        pendingRowConfirmationTask = nil
        if delay <= 0 {
            pendingRowConfirmation = confirmation
            return
        }
        pendingRowConfirmationTask = Task { @MainActor in
            try? await Task.sleep(nanoseconds: UInt64(delay * 1_000_000_000))
            guard !Task.isCancelled else { return }
            pendingRowConfirmationTask = nil
            pendingRowConfirmation = confirmation
        }
    }

    func clearRowConfirmation(matching targetId: String? = nil) {
        if let targetId {
            if pendingRowConfirmation?.targetId == targetId {
                pendingRowConfirmation = nil
            }
            return
        }
        pendingRowConfirmationTask?.cancel()
        pendingRowConfirmationTask = nil
        pendingRowConfirmation = nil
    }

    func rowConfirmationModifier(for rowId: String) -> ConversationRowConfirmationDialogModifier {
        ConversationRowConfirmationDialogModifier(
            confirmation: pendingRowConfirmation?.targetId == rowId ? pendingRowConfirmation : nil,
            onDismiss: {
                clearRowConfirmation(matching: rowId)
            },
            onTogglePin: { target in
                UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                viewModel.togglePin(item: target)
            },
            onToggleArchive: { target in
                UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                if lastReturnedConversationID == target.id { lastReturnedConversationID = nil }
                viewModel.toggleArchive(item: target)
            },
            onDelete: { target in
                let removedIds = Set([target.id] + viewModel.deleteCascadeImpact(for: target).descendantIds)
                if let returnedId = lastReturnedConversationID, removedIds.contains(returnedId) {
                    lastReturnedConversationID = nil
                }
                if let activeId = navigationPath.last?.id, removedIds.contains(activeId) {
                    suppressNextReturnedHighlight = true
                    clearNavigationPathSafely()
                }
                Task {
                    await viewModel.deleteConversation(item: target)
                }
            }
        )
    }

    /// 内容命中里去掉已经按标题/工作区出现在上面列表中的会话，同时遵守当前项目筛选。
    var unmatchedContentHits: [ConversationListViewModel.ContentSearchHit] {
        let shown = Set(viewModel.filteredConversations.map(\.id))
        let activeFilter = viewModel.selectedWorkspaceFilter
        return viewModel.contentHits.filter { hit in
            !shown.contains(hit.item.id) && (activeFilter?.matches(hit.item) ?? true)
        }
    }

    func contentHitRow(_ hit: ConversationListViewModel.ContentSearchHit) -> some View {
        var highlight = AttributeContainer()
        highlight.backgroundColor = Color.orange.opacity(0.28)
        let snippet = SearchSnippetHighlighter.attributed(
            snippet: hit.result.snippet,
            ranges: hit.result.snippetMatchRanges,
            highlight: highlight
        )
        return VStack(alignment: .leading, spacing: 6) {
            Text(hit.item.title.isEmpty ? String(localized: "未命名会话") : hit.item.title)
                .font(.system(size: 15, weight: .semibold))
                .foregroundColor(.primary)
                .lineLimit(1)
            if !hit.result.snippet.isEmpty {
                Text(snippet)
                    .font(.system(size: 13))
                    .foregroundColor(.secondary)
                    .lineLimit(3)
            }
            let isSide = hit.result.isSideQuestion == true || hit.item.isSideQuestion
            let displayWs = hit.item.isPureChat ? String(localized: "独立对话") : hit.item.workspaceName
            let metaText: String = {
                if isSide && !displayWs.isEmpty {
                    return "↳ /btw · \(displayWs)"
                } else if isSide {
                    return "↳ /btw"
                } else {
                    return displayWs
                }
            }()
            if !metaText.isEmpty {
                HStack(spacing: 4) {
                    Text(metaText)
                        .font(.system(size: 11.5))
                        .foregroundColor(.secondary.opacity(0.8))
                        .lineLimit(1)
                    if hit.item.isScheduledTask && !hit.item.isPureChat {
                        Image(systemName: "alarm")
                            .font(.system(size: 10, weight: .medium))
                            .foregroundColor(.secondary.opacity(0.8))
                            .fixedSize()
                            .accessibilityLabel(String(localized: "定时任务"))
                    }
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.horizontal, 14)
        .padding(.vertical, 12)
        .background(Color(uiColor: .secondarySystemBackground))
        .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
    }


    var compactBackgroundTasksPill: some View {
        compactBackgroundTasksPillView(iconOnlyCount: false)
    }

    func compactBackgroundTasksPillView(iconOnlyCount: Bool, fixedHeight: CGFloat? = nil) -> some View {
        let total = viewModel.globalBackgroundTasks.count
        return Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            showBackgroundTasksSheet = true
        } label: {
            HStack(spacing: iconOnlyCount ? 3.5 : 4.5) {
                TerminalRunningIndicator(size: 11, color: .indigo)
                Text(iconOnlyCount ? "\(total)" : String(localized: "\(total) 后台", locale: AppUILanguage.westernDigitLocale))
                    .font(.system(size: 11.5, weight: .semibold).monospacedDigit())
                    .foregroundStyle(.indigo)
                    .lineLimit(1)
            }
            .fixedSize(horizontal: true, vertical: false)
            .padding(.horizontal, iconOnlyCount ? 7.5 : 8.5)
            .padding(.vertical, fixedHeight == nil ? 5 : 0)
            .frame(height: fixedHeight)
            .background(Color.indigo.opacity(colorScheme == .dark ? 0.16 : 0.11), in: Capsule())
            .overlay(
                Capsule()
                    .stroke(Color.indigo.opacity(0.28), lineWidth: 0.7)
            )
            .contentShape(Capsule())
        }
        .buttonStyle(.borderless)
        .accessibilityLabel(String(localized: "\(total) 个后台任务运行中", locale: AppUILanguage.westernDigitLocale))
    }

    func statusQuickFilterBar(
        counts: ConversationListViewModel.StatusFilterCounts,
        pendingUnreadItems: [ConversationItem]
    ) -> some View {
        let visibleFilters = ConversationListViewModel.StatusQuickFilter.allCases

        return ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 6) {
                ForEach(visibleFilters, id: \.rawValue) { filter in
                    let isSelected = viewModel.selectedStatusFilter == filter
                    let count = counts.count(for: filter)
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        conversationDragState.reset()
                        withAnimation(.snappy(duration: 0.22, extraBounce: 0)) {
                            viewModel.selectedStatusFilter = (isSelected && filter != .all) ? .all : filter
                        }
                    } label: {
                        HStack(spacing: 4.5) {
                            if filter == .running && count > 0 {
                                Circle()
                                    .fill(isSelected ? Color.white : Color.green)
                                    .frame(width: 5.5, height: 5.5)
                            } else if filter == .needsAction && count > 0 {
                                Circle()
                                    .fill(isSelected ? Color.white : Color.blue)
                                    .frame(width: 5.5, height: 5.5)
                            } else if filter == .error && count > 0 {
                                Circle()
                                    .fill(isSelected ? Color.white : Color.red)
                                    .frame(width: 5.5, height: 5.5)
                            }
                            Text(filter.title)
                                .font(.system(size: 12, weight: isSelected ? .semibold : .medium))
                                .lineLimit(1)
                            if count > 0 || filter == .all {
                                Text("\(count)")
                                    .font(.system(size: 11, weight: .semibold).monospacedDigit())
                                    .opacity(isSelected ? 0.92 : 0.58)
                            }
                        }
                        .foregroundStyle(isSelected ? Color.white : Color.primary.opacity(0.78))
                        .padding(.horizontal, 10)
                        .padding(.vertical, 5.5)
                        .background(
                            Capsule()
                                .fill(isSelected ? Color.indigo : Color(uiColor: .secondarySystemBackground))
                        )
                        .overlay(
                            Capsule()
                                .stroke(
                                    isSelected ? Color.white.opacity(0.16) : Color.primary.opacity(0.06),
                                    lineWidth: 0.7
                                )
                        )
                        .contentShape(Capsule())
                    }
                    .buttonStyle(.plain)
                    .modifier(
                        PendingFilterContextMenuModifier(
                            isEnabled: filter == .needsAction && !pendingUnreadItems.isEmpty,
                            unreadCount: pendingUnreadItems.count,
                            onMarkAllRead: {
                                requestMarkAllUnreadAsRead(pendingUnreadItems)
                            }
                        )
                    )
                }
            }
            .padding(.vertical, 1)
        }
    }

    @ViewBuilder
    func pendingUnreadActionBar(items: [ConversationItem]) -> some View {
        let count = items.count
        HStack(spacing: 8) {
            HStack(spacing: 6) {
                Circle()
                    .fill(Color.blue)
                    .frame(width: 6, height: 6)
                Text(String(localized: "\(count) 条未读", locale: AppUILanguage.westernDigitLocale))
                    .font(.system(size: 12.5, weight: .medium).monospacedDigit())
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
                    .minimumScaleFactor(0.85)
            }
            Spacer(minLength: 8)
            Button {
                requestMarkAllUnreadAsRead(items)
            } label: {
                HStack(spacing: 4) {
                    if viewModel.isMarkingAllRead {
                        ProgressView()
                            .controlSize(.mini)
                            .tint(.indigo)
                    } else {
                        Image(systemName: "checkmark.circle")
                            .font(.system(size: 12, weight: .semibold))
                    }
                    Text(String(localized: "全部已读"))
                        .font(.system(size: 12.5, weight: .semibold))
                        .lineLimit(1)
                }
                .foregroundStyle(.indigo)
                .padding(.horizontal, 10)
                .padding(.vertical, 4.5)
                .background(Color.indigo.opacity(colorScheme == .dark ? 0.16 : 0.10), in: Capsule())
                .overlay(
                    Capsule()
                        .stroke(Color.indigo.opacity(0.24), lineWidth: 0.7)
                )
                .contentShape(Capsule())
            }
            .buttonStyle(.plain)
            .disabled(viewModel.isMarkingAllRead)
            .accessibilityLabel(String(localized: "全部已读"))
            .accessibilityHint(
                String(
                    localized: "将当前待处理列表中的 \(count) 条未读会话全部标为已读",
                    locale: AppUILanguage.westernDigitLocale
                )
            )
        }
        .padding(.horizontal, 2)
        .padding(.vertical, 1)
    }

    func requestMarkAllUnreadAsRead(_ items: [ConversationItem]) {
        guard !viewModel.isMarkingAllRead, !items.isEmpty else { return }
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        if ConversationBatchReadPolicy.requiresConfirmation(count: items.count) {
            pendingMarkAllReadItems = items
            showMarkAllReadConfirmation = true
        } else {
            performMarkAllUnreadAsRead(items)
        }
    }

    func performMarkAllUnreadAsRead(_ items: [ConversationItem]) {
        guard !items.isEmpty else { return }
        Task {
            let failedCount = await viewModel.markAllUnreadAsRead(in: items)
            if failedCount > 0 {
                UINotificationFeedbackGenerator().notificationOccurred(.warning)
                showCopyToast(
                    String(localized: "部分会话未读状态同步失败，请稍后重试"),
                    isWarning: true,
                    durationNs: 2_400_000_000
                )
            }
        }
    }

    @ViewBuilder
    func groupingDisplayMenuContent() -> some View {
        let currentGroupBy = settings.conversationGroupBy
        let currentSortOrder = settings.conversationSortOrder
        let isCreation = settings.conversationListOrder == .creationTime
        let isArchivedOnly = viewModel.selectedWorkspaceFilter == .archived

        Menu {
            ForEach(AppSettings.ConversationGroupBy.allCases) { mode in
                Button {
                    guard settings.conversationGroupBy != mode else { return }
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    conversationDragState.reset()
                    if let active = viewModel.selectedWorkspaceFilter, !active.isArchived {
                        clearWorkspaceFilter()
                    }
                    withAnimation(.snappy(duration: 0.26, extraBounce: 0)) {
                        settings.conversationGroupBy = mode
                    }
                } label: {
                    Label(
                        mode.displayName,
                        systemImage: currentGroupBy == mode ? "checkmark" : mode.iconName
                    )
                }
            }
        } label: {
            Label(
                String(localized: "分组依据：\(currentGroupBy.displayName)"),
                systemImage: currentGroupBy.iconName
            )
        }

        Menu {
            ForEach(AppSettings.ConversationSortOrder.allCases) { sortMode in
                Button {
                    guard settings.conversationSortOrder != sortMode else { return }
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    withAnimation(.snappy(duration: 0.26, extraBounce: 0)) {
                        settings.conversationSortOrder = sortMode
                    }
                    viewModel.handleLocalOrderModeChanged()
                } label: {
                    Label(
                        sortMode.displayName,
                        systemImage: currentSortOrder == sortMode ? "checkmark" : sortMode.iconName
                    )
                }
            }
        } label: {
            let sortLabel: String = {
                switch currentSortOrder {
                case .recent: return String(localized: "排序方式：最近更新")
                case .lastPrompt: return String(localized: "排序方式：最近提问")
                case .created: return String(localized: "排序方式：手动排序")
                }
            }()
            Label(
                sortLabel,
                systemImage: currentSortOrder.iconName
            )
        }

        if currentGroupBy == .project && !isCreation {
            let projectsFollowActivity = settings.sortProjectFoldersByRecentActivity
            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                conversationDragState.reset()
                withAnimation(.snappy(duration: 0.26, extraBounce: 0)) {
                    settings.sortProjectFoldersByRecentActivity.toggle()
                }
            } label: {
                Label(
                    String(localized: "项目按最近活动排序"),
                    systemImage: projectsFollowActivity ? "checkmark.circle.fill" : "arrow.up.arrow.down"
                )
            }
        }

        Divider()

        Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            if isArchivedOnly {
                clearWorkspaceFilter()
            } else {
                selectWorkspaceFilter(.archived)
            }
        } label: {
            Label(
                String(localized: "仅已归档"),
                systemImage: isArchivedOnly ? "checkmark.circle.fill" : "archivebox"
            )
        }
    }

    func groupCountSummaryText(count: Int, groupBy: AppSettings.ConversationGroupBy) -> String {
        switch groupBy {
        case .project:
            return String(localized: "\(count) 个项目", locale: AppUILanguage.westernDigitLocale)
        case .repo:
            return String(localized: "\(count) 个代码库", locale: AppUILanguage.westernDigitLocale)
        case .environment:
            return String(localized: "\(count) 个环境", locale: AppUILanguage.westernDigitLocale)
        case .status:
            return String(localized: "\(count) 个状态", locale: AppUILanguage.westernDigitLocale)
        case .none:
            return String(localized: "全部会话")
        }
    }

    func sectionHeaderIconName(for section: ConversationListViewModel.WorkspaceSection) -> String {
        if section.isPinnedSection {
            return "pin.fill"
        }
        if section.groupBy == .project {
            return section.isPureChat ? "bubble.left.and.bubble.right.fill" : "folder.fill"
        }
        return section.iconName
    }

    func sectionHeaderIconColor(for section: ConversationListViewModel.WorkspaceSection) -> Color {
        if section.isPinnedSection {
            return .orange
        }
        switch section.groupBy {
        case .project:
            return section.isPinned ? .orange : .indigo
        case .repo:
            return section.isPureChat ? .secondary : .teal
        case .environment:
            if section.id == "env:cloud" { return .cyan }
            if section.id == "env:scheduled" { return .orange }
            if section.id.hasPrefix("env:remote:") { return .teal }
            return .indigo
        case .status:
            switch section.id {
            case "status:action": return .blue
            case "status:running": return .green
            case "status:error": return .red
            case "status:unread": return .blue
            default: return .secondary
            }
        case .none:
            return .indigo
        }
    }

    @ViewBuilder
    func groupByDirectMenuContent() -> some View {
        let currentGroupBy = settings.conversationGroupBy
        let isArchivedOnly = viewModel.selectedWorkspaceFilter == .archived

        Section(String(localized: "分组依据")) {
            ForEach(AppSettings.ConversationGroupBy.allCases) { mode in
                Button {
                    guard settings.conversationGroupBy != mode else { return }
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    conversationDragState.reset()
                    if let active = viewModel.selectedWorkspaceFilter, !active.isArchived {
                        clearWorkspaceFilter()
                    }
                    withAnimation(.snappy(duration: 0.26, extraBounce: 0)) {
                        settings.conversationGroupBy = mode
                    }
                } label: {
                    Label(
                        mode.displayName,
                        systemImage: currentGroupBy == mode ? "checkmark" : mode.iconName
                    )
                }
            }
        }

        Divider()

        Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            if isArchivedOnly {
                clearWorkspaceFilter()
            } else {
                selectWorkspaceFilter(.archived)
            }
        } label: {
            Label(
                String(localized: "仅已归档"),
                systemImage: isArchivedOnly ? "checkmark.circle.fill" : "archivebox"
            )
        }
    }

    @ViewBuilder
    func sortOrderDirectMenuContent() -> some View {
        let currentGroupBy = settings.conversationGroupBy
        let currentSortOrder = settings.conversationSortOrder
        let isCreation = settings.conversationListOrder == .creationTime

        Section(String(localized: "排序方式")) {
            ForEach(AppSettings.ConversationSortOrder.allCases) { sortMode in
                Button {
                    guard settings.conversationSortOrder != sortMode else { return }
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    withAnimation(.snappy(duration: 0.26, extraBounce: 0)) {
                        settings.conversationSortOrder = sortMode
                    }
                    viewModel.handleLocalOrderModeChanged()
                } label: {
                    Label(
                        sortMode.displayName,
                        systemImage: currentSortOrder == sortMode ? "checkmark" : sortMode.iconName
                    )
                }
            }
        }

        if currentGroupBy == .project && !isCreation {
            let projectsFollowActivity = settings.sortProjectFoldersByRecentActivity
            Divider()
            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                conversationDragState.reset()
                withAnimation(.snappy(duration: 0.26, extraBounce: 0)) {
                    settings.sortProjectFoldersByRecentActivity.toggle()
                }
            } label: {
                Label(
                    String(localized: "项目按最近活动排序"),
                    systemImage: projectsFollowActivity ? "checkmark.circle.fill" : "arrow.up.arrow.down"
                )
            }
        }
    }

    enum ToolbarCollapseButtonMode {
        case full
        case short
        case iconOnly
    }

    func workspaceSectionsToolbar(sections: [ConversationListViewModel.WorkspaceSection]) -> some View {
        let isGrouped = viewModel.isGroupedByWorkspace
        let groupBy = settings.conversationGroupBy
        let sortOrder = settings.conversationSortOrder
        let allCollapsed = isGrouped && viewModel.areAllFoldersCollapsed(in: sections)
        let sortFullLabel = sortOrder.displayName
        let sortShortLabel = sortOrder.shortDisplayName
        let groupLabel = (groupBy == .repo && settings.isRTLLanguage)
            ? "\u{2066}\(groupBy.displayName)\u{2069}"
            : groupBy.displayName
        let projectDisplayCount = groupBy == .project
            ? sections.filter { !$0.isPinnedSection }.count
            : sections.count
        let countSummary: String = (groupBy == .project && projectDisplayCount == 0 && sections.first?.isPinnedSection == true)
            ? String(localized: "已固定")
            : groupCountSummaryText(count: projectDisplayCount, groupBy: groupBy)
        let hasBackgroundTasks = !viewModel.globalBackgroundTasks.isEmpty
        // Unified height locked across EVERY pill in the toolbar (drawer, 3-state collapse incl. icon-only,
        // split/merged group+sort, and full/compact background tasks) so shrinking to an icon or count never
        // causes vertical height jitter.
        let toolbarPillHeight: CGFloat = 26

        @ViewBuilder
        func leadingControlView(compact: Bool) -> some View {
            if isGrouped && sections.count > 1 {
                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    workspaceDrawer.open(animated: true)
                } label: {
                    HStack(spacing: compact ? 4 : 5) {
                        Image(systemName: "sidebar.leading")
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundStyle(.indigo)
                        Text(compact ? "\(projectDisplayCount)" : countSummary)
                            .font(.system(size: 12, weight: .semibold))
                            .foregroundStyle(.primary.opacity(0.88))
                            .lineLimit(1)
                    }
                    .fixedSize(horizontal: true, vertical: false)
                    .padding(.horizontal, compact ? 7.5 : 9.5)
                    .frame(height: toolbarPillHeight)
                    .background(Color(uiColor: .secondarySystemBackground), in: Capsule())
                    .overlay(
                        Capsule()
                            .stroke(Color.primary.opacity(0.06), lineWidth: 0.7)
                    )
                    .contentShape(Capsule())
                }
                .buttonStyle(.borderless)
                .accessibilityLabel(countSummary)
                .accessibilityHint(String(localized: "打开左侧分组快速定位抽屉，也可从屏幕左边缘右滑唤出"))
            } else {
                HStack(spacing: 5) {
                    Image(systemName: isGrouped ? groupBy.iconName : "tray.full.fill")
                        .font(.system(size: 10.5, weight: .semibold))
                        .foregroundStyle(.secondary)
                    Text(countSummary)
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                }
                .fixedSize(horizontal: true, vertical: false)
                .frame(height: toolbarPillHeight)
            }
        }

        @ViewBuilder
        func collapseControlView(mode: ToolbarCollapseButtonMode) -> some View {
            if isGrouped && sections.count > 1 && viewModel.selectedStatusFilter == .all {
                let isIconOnly = (mode == .iconOnly)
                let labelText: String = {
                    switch mode {
                    case .full: return allCollapsed ? String(localized: "全部展开") : String(localized: "全部收起")
                    case .short: return allCollapsed ? String(localized: "展开") : String(localized: "收起")
                    case .iconOnly: return ""
                    }
                }()
                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    conversationDragState.reset()
                    withAnimation(.snappy(duration: 0.26, extraBounce: 0)) {
                        viewModel.toggleAllFoldersCollapse(in: sections)
                    }
                } label: {
                    HStack(spacing: 3.5) {
                        Image(systemName: allCollapsed ? MgySymbol.expandAll : MgySymbol.collapseAll)
                            .font(.system(size: isIconOnly ? 10.5 : 9.5, weight: .bold))
                        if !isIconOnly {
                            Text(labelText)
                                .font(.system(size: 11.5, weight: .medium))
                                .lineLimit(1)
                        }
                    }
                    .fixedSize(horizontal: true, vertical: false)
                    .foregroundStyle(.secondary)
                    .padding(.horizontal, isIconOnly ? 0 : 8.5)
                    .frame(width: isIconOnly ? toolbarPillHeight : nil, height: toolbarPillHeight)
                    .background(Color(uiColor: .secondarySystemBackground), in: Capsule())
                    .overlay(
                        Capsule()
                            .stroke(Color.primary.opacity(0.06), lineWidth: 0.7)
                    )
                    .contentShape(Capsule())
                }
                .buttonStyle(.borderless)
                .accessibilityLabel(allCollapsed ? String(localized: "全部展开") : String(localized: "全部收起"))
            }
        }

        func groupByMenuView() -> some View {
            Menu {
                groupByDirectMenuContent()
            } label: {
                HStack(spacing: 4) {
                    Image(systemName: groupBy.iconName)
                        .font(.system(size: 10, weight: .semibold))
                    Text(groupLabel)
                        .font(.system(size: 11.5, weight: .semibold))
                        .lineLimit(1)
                    Image(systemName: "chevron.down")
                        .font(.system(size: 8.5, weight: .bold))
                }
                .fixedSize(horizontal: true, vertical: false)
                .foregroundStyle(.secondary)
                .padding(.horizontal, 8.5)
                .frame(height: toolbarPillHeight)
                .background(Color(uiColor: .secondarySystemBackground), in: Capsule())
                .overlay(
                    Capsule()
                        .stroke(Color.primary.opacity(0.06), lineWidth: 0.7)
                )
                .contentShape(Capsule())
            }
            .buttonStyle(.borderless)
        }

        func sortOrderMenuView(shortLabel: Bool) -> some View {
            Menu {
                sortOrderDirectMenuContent()
            } label: {
                HStack(spacing: 4) {
                    Image(systemName: sortOrder.iconName)
                        .font(.system(size: 10, weight: .semibold))
                    Text(shortLabel ? sortShortLabel : sortFullLabel)
                        .font(.system(size: 11.5, weight: .semibold))
                        .lineLimit(1)
                    Image(systemName: "chevron.down")
                        .font(.system(size: 8.5, weight: .bold))
                }
                .fixedSize(horizontal: true, vertical: false)
                .foregroundStyle(.secondary)
                .padding(.horizontal, 8.5)
                .frame(height: toolbarPillHeight)
                .background(Color(uiColor: .secondarySystemBackground), in: Capsule())
                .overlay(
                    Capsule()
                        .stroke(Color.primary.opacity(0.06), lineWidth: 0.7)
                )
                .contentShape(Capsule())
            }
            .buttonStyle(.borderless)
        }

        func sortMenuView(compact: Bool, allowShrink: Bool = false) -> some View {
            Menu {
                groupingDisplayMenuContent()
            } label: {
                HStack(spacing: compact ? 3.5 : 4) {
                    Image(systemName: groupBy.iconName)
                        .font(.system(size: 10, weight: .semibold))
                    Text("\(groupLabel) · \(sortShortLabel)")
                        .font(.system(size: compact ? 11 : 11.5, weight: .semibold))
                        .lineLimit(1)
                        .minimumScaleFactor(allowShrink ? 0.75 : 1.0)
                        .truncationMode(.tail)
                    Image(systemName: "chevron.down")
                        .font(.system(size: 8.5, weight: .bold))
                }
                .fixedSize(horizontal: !allowShrink, vertical: false)
                .foregroundStyle(.secondary)
                .padding(.horizontal, compact ? 7.5 : 9)
                .frame(height: toolbarPillHeight)
                .background(Color(uiColor: .secondarySystemBackground), in: Capsule())
                .overlay(
                    Capsule()
                        .stroke(Color.primary.opacity(0.06), lineWidth: 0.7)
                )
                .contentShape(Capsule())
            }
            .buttonStyle(.borderless)
        }

        @ViewBuilder
        func tierRow(
            spacing: CGFloat,
            collapseMode: ToolbarCollapseButtonMode,
            splitMenus: Bool,
            shortSplitSort: Bool,
            compactDrawer: Bool,
            compactBg: Bool,
            compactMerged: Bool,
            allowShrink: Bool = false
        ) -> some View {
            HStack(spacing: spacing) {
                leadingControlView(compact: compactDrawer)
                collapseControlView(mode: collapseMode)
                if splitMenus {
                    groupByMenuView()
                    sortOrderMenuView(shortLabel: shortSplitSort)
                } else {
                    sortMenuView(compact: compactMerged, allowShrink: allowShrink)
                }
                if hasBackgroundTasks {
                    compactBackgroundTasksPillView(iconOnlyCount: compactBg, fixedHeight: toolbarPillHeight)
                }
            }
            .padding(.vertical, 1)
        }

        return ViewThatFits(in: .horizontal) {
            // T0: Full collapse + Split full sort
            tierRow(spacing: 6, collapseMode: .full, splitMenus: true, shortSplitSort: false, compactDrawer: false, compactBg: false, compactMerged: false)
            // T1: Short collapse + Split full sort
            tierRow(spacing: 6, collapseMode: .short, splitMenus: true, shortSplitSort: false, compactDrawer: false, compactBg: false, compactMerged: false)
            // T2: Short collapse + Split short sort
            tierRow(spacing: 6, collapseMode: .short, splitMenus: true, shortSplitSort: true, compactDrawer: false, compactBg: false, compactMerged: false)
            // T3: Full collapse + Merged group·sort
            tierRow(spacing: 6, collapseMode: .full, splitMenus: false, shortSplitSort: false, compactDrawer: false, compactBg: false, compactMerged: false)
            // T4: Short collapse + Merged group·sort
            tierRow(spacing: 6, collapseMode: .short, splitMenus: false, shortSplitSort: false, compactDrawer: false, compactBg: false, compactMerged: false)
            // T5: Icon-only collapse + Merged group·sort
            tierRow(spacing: 5, collapseMode: .iconOnly, splitMenus: false, shortSplitSort: false, compactDrawer: false, compactBg: false, compactMerged: false)
            // T6: Icon-only collapse + Merged + count-only bg
            tierRow(spacing: 5, collapseMode: .iconOnly, splitMenus: false, shortSplitSort: false, compactDrawer: false, compactBg: true, compactMerged: false)
            // T7: Icon-only collapse + Compact merged + count-only bg
            tierRow(spacing: 5, collapseMode: .iconOnly, splitMenus: false, shortSplitSort: false, compactDrawer: false, compactBg: true, compactMerged: true)
            // T8: Count-only drawer + Icon-only + Compact shrink/ellipsis merged + count-only bg (zero scroll)
            tierRow(spacing: 4, collapseMode: .iconOnly, splitMenus: false, shortSplitSort: false, compactDrawer: true, compactBg: true, compactMerged: true, allowShrink: true)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

private struct PendingFilterContextMenuModifier: ViewModifier {
    let isEnabled: Bool
    let unreadCount: Int
    let onMarkAllRead: () -> Void

    @ViewBuilder
    func body(content: Content) -> some View {
        if isEnabled {
            content.contextMenu {
                Button {
                    onMarkAllRead()
                } label: {
                    Label(
                        String(localized: "全部标为已读 (\(unreadCount))", locale: AppUILanguage.westernDigitLocale),
                        systemImage: "checkmark.circle"
                    )
                }
            }
        } else {
            content
        }
    }
}
