import AVFoundation
import Observation
import QuartzCore
import SwiftUI


extension ConversationListView {
    @ViewBuilder
    func folderAggregateBadge(
        status: BranchAggregateStatus,
        unreadCount: Int,
        workingCount: Int
    ) -> some View {
        switch status {
        case .action:
            Text(ConversationStatusBadgeStrings.actionShort)
                .font(.system(size: 10, weight: .bold))
                .foregroundStyle(.blue)
                .padding(.horizontal, 6)
                .padding(.vertical, 2)
                .background(Color.blue.opacity(0.15), in: Capsule())
        case .error:
            Text(ConversationStatusBadgeStrings.error)
                .font(.system(size: 10, weight: .bold))
                .foregroundStyle(.red)
                .padding(.horizontal, 6)
                .padding(.vertical, 2)
                .background(Color.red.opacity(0.15), in: Capsule())
        case .working:
            HStack(spacing: 3.5) {
                ProgressView()
                    .controlSize(.mini)
                    .tint(.green)
                Text(workingCount > 1 ? "\(workingCount)" : ConversationStatusBadgeStrings.working)
                    .lineLimit(1)
            }
            .font(.system(size: 10, weight: .bold))
            .foregroundStyle(.green)
            .padding(.horizontal, 6)
            .padding(.vertical, 2)
            .background(Color.green.opacity(0.15), in: Capsule())
        case .draft:
            Text(ConversationStatusBadgeStrings.draft)
                .font(.system(size: 9.5, weight: .bold))
                .foregroundStyle(colorScheme == .dark ? Color.yellow : Color(red: 0.70, green: 0.43, blue: 0.0))
                .padding(.horizontal, 5.5)
                .padding(.vertical, 2)
                .background(colorScheme == .dark ? Color.yellow.opacity(0.15) : Color.orange.opacity(0.14), in: Capsule())
        case .unread:
            HStack(spacing: 4) {
                Circle()
                    .fill(Color.blue)
                    .frame(width: 6, height: 6)
                if unreadCount > 1 {
                    Text("\(unreadCount)")
                        .font(.system(size: 10.5, weight: .semibold).monospacedDigit())
                        .foregroundStyle(.blue)
                }
            }
            .padding(.horizontal, unreadCount > 1 ? 5.5 : 3)
            .padding(.vertical, 2)
            .background(Color.blue.opacity(unreadCount > 1 ? 0.12 : 0), in: Capsule())
        case .none:
            EmptyView()
        }
    }

    func workspaceFolderHeaderRow(
        section: ConversationListViewModel.WorkspaceSection,
        allSections: [ConversationListViewModel.WorkspaceSection],
        activeDraftIDs: Set<String>
    ) -> some View {
        let agg = aggregateFolderStatus(for: section.groups, activeDraftIDs: activeDraftIDs)
        let allCollapsed = viewModel.areAllFoldersCollapsed(in: allSections)
        let canDragFolder = viewModel.canDragReorderFolders && viewModel.reorderableFolderPeerCount(for: section.id, in: allSections) >= 2
        let folderSource: FolderOrderDragSource? = canDragFolder
            ? FolderOrderDragSource(
                id: section.id,
                isPinned: section.isPinned,
                epoch: GatewayRuntimeState.shared.epoch
            )
            : nil

        let headerBody = HStack(spacing: 8) {
            HStack(spacing: 6) {
                AccordionChevronImage(isExpanded: !section.isCollapsed, size: 10.5, weight: .bold)
                    .foregroundStyle(.secondary)
                    .animation(.snappy(duration: 0.24, extraBounce: 0), value: section.isCollapsed)
                    .frame(width: 12, height: 12)

                Image(systemName: sectionHeaderIconName(for: section))
                    .font(.system(size: 12.5, weight: .semibold))
                    .foregroundStyle(sectionHeaderIconColor(for: section))

                if section.isPinned {
                    Image(systemName: "pin.fill")
                        .font(.system(size: 9.5, weight: .bold))
                        .foregroundStyle(.orange)
                }

                Text(section.title)
                    .font(.system(size: 13.5, weight: .semibold, design: workspaceDisplayFontDesign(for: section.title, preferDefault: section.isPinnedSection || section.isPureChat || section.groupBy == .status || section.groupBy == .environment)))
                    .foregroundStyle(.primary)
                    .lineLimit(1)
                    .truncationMode(.tail)

                if let subtitle = section.subtitle, !subtitle.isEmpty {
                    Text(subtitle)
                        .font(.system(size: 11, design: .monospaced))
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                        .truncationMode(.head)
                }

                if section.isScheduledTask {
                    Image(systemName: "alarm")
                        .font(.system(size: 10.5, weight: .semibold))
                        .foregroundStyle(.secondary)
                        .fixedSize()
                }

                Text("\(section.totalConversationCount)")
                    .font(.system(size: 11, weight: .semibold).monospacedDigit())
                    .foregroundStyle(.secondary)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 1.5)
                    .background(Color(uiColor: .tertiarySystemFill), in: Capsule())
                    .fixedSize()

                Spacer(minLength: 4)

                if section.isCollapsed {
                    folderAggregateBadge(
                        status: agg.status,
                        unreadCount: agg.unreadCount,
                        workingCount: agg.workingCount
                    )
                }
            }
            .padding(.vertical, 6)
            .contentShape(Rectangle())
            .onTapGesture {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                conversationDragState.reset()
                branchSwipeCoordinator.closeAll()
                withAnimation(.snappy(duration: 0.25, extraBounce: 0)) {
                    viewModel.toggleFolderCollapse(section.id)
                }
            }

            if section.supportsProjectActions {
                Button {
                    startNewConversation(in: section)
                } label: {
                    Image(systemName: "plus")
                        .font(.system(size: 12, weight: .bold))
                        .foregroundStyle(.secondary)
                        .frame(width: 26, height: 26)
                        .background(Color(uiColor: .tertiarySystemFill).opacity(0.85), in: Circle())
                        .contentShape(Circle())
                }
                .buttonStyle(.borderless)
                .accessibilityLabel(String(localized: "在 \(section.title) 新建会话"))
            }
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 2)
        .background(
            RoundedRectangle(cornerRadius: 11, style: .continuous)
                .fill(section.isCollapsed
                      ? Color(uiColor: .secondarySystemBackground).opacity(0.88)
                      : Color.primary.opacity(colorScheme == .dark ? 0.04 : 0.03))
        )
        .contextMenu {
            if section.supportsProjectActions {
                Button {
                    startNewConversation(in: section)
                } label: {
                    Label(String(localized: "在此工作区新建会话"), systemImage: "plus.bubble")
                }

                Button {
                    let targetFilter: ConversationListViewModel.WorkspaceFilter = section.isPureChat
                        ? .chat
                        : .workspace(section.workspaceName)
                    selectWorkspaceFilter(targetFilter)
                } label: {
                    Label(String(localized: "仅看此工作区"), systemImage: "line.3.horizontal.decrease.circle")
                }

                Divider()

                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    withAnimation(.snappy(duration: 0.26, extraBounce: 0)) {
                        viewModel.togglePinFolder(section.id)
                    }
                } label: {
                    Label(
                        section.isPinned ? String(localized: "取消置顶工作区") : String(localized: "置顶工作区"),
                        systemImage: section.isPinned ? "pin.slash" : "pin"
                    )
                }

                if viewModel.canMoveFolder(section.id, down: false, in: allSections) {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        withAnimation(.snappy(duration: 0.26, extraBounce: 0)) {
                            viewModel.moveFolder(section.id, down: false, in: allSections)
                        }
                        let movedID = section.id
                        DispatchQueue.main.asyncAfter(deadline: .now() + 0.14) {
                            pendingFolderScrollAnchor = .center
                            pendingFolderScrollTargetID = movedID
                            pulseHighlightedFolder(movedID)
                        }
                    } label: {
                        Label(String(localized: "上移工作区"), systemImage: "arrow.up")
                    }
                }

                if viewModel.canMoveFolder(section.id, down: true, in: allSections) {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        withAnimation(.snappy(duration: 0.26, extraBounce: 0)) {
                            viewModel.moveFolder(section.id, down: true, in: allSections)
                        }
                        let movedID = section.id
                        DispatchQueue.main.asyncAfter(deadline: .now() + 0.14) {
                            pendingFolderScrollAnchor = .center
                            pendingFolderScrollTargetID = movedID
                            pulseHighlightedFolder(movedID)
                        }
                    } label: {
                        Label(String(localized: "下移工作区"), systemImage: "arrow.down")
                    }
                }

                if viewModel.hasCustomFolderOrder {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        withAnimation(.snappy(duration: 0.26, extraBounce: 0)) {
                            viewModel.resetCustomFolderOrder()
                        }
                    } label: {
                        Label(String(localized: "恢复默认工作区顺序"), systemImage: "arrow.counterclockwise.circle")
                    }
                }

                if settings.conversationListOrder == .creationTime && section.hasCustomOrder {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        viewModel.resetManualOrder(forFolderID: section.id)
                    } label: {
                        Label(String(localized: "恢复默认创建时间顺序"), systemImage: "arrow.counterclockwise")
                    }
                }

                if let pid = section.projectID, !pid.isEmpty, pid != "outside-of-project" {
                    Divider()
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        pendingArchiveProjectId = pid
                        pendingArchiveProjectName = section.title
                        showArchiveProjectAlert = true
                    } label: {
                        Label(String(localized: "归档项目"), systemImage: "archivebox")
                    }
                }
            }

            if allSections.count > 1 {
                if section.supportsProjectActions {
                    Divider()
                }
                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    withAnimation(.snappy(duration: 0.26, extraBounce: 0)) {
                        viewModel.toggleAllFoldersCollapse(in: allSections)
                    }
                } label: {
                    Label(
                        allCollapsed ? String(localized: "展开全部分组") : String(localized: "折叠全部分组"),
                        systemImage: allCollapsed ? "rectangle.expand.vertical" : "rectangle.compress.vertical"
                    )
                }
            }
        }

        return WorkspaceFolderOrderDrop(
            source: folderSource,
            isHighlighted: highlightedFolderID == section.id,
            dragState: conversationDragState,
            header: headerBody,
            onDropFolder: { dragged, after in
                let currentSections = viewModel.makeWorkspaceSections(from: viewModel.filteredConversations)
                return withAnimation(.snappy(duration: 0.28, extraBounce: 0)) {
                    viewModel.moveFolder(
                        dragged.id,
                        relativeTo: section.id,
                        after: after,
                        in: currentSections,
                        gatewayEpoch: dragged.epoch
                    )
                }
            }
        )
    }

    func workspaceOverflowRow(
        section: ConversationListViewModel.WorkspaceSection,
        activeDraftIDs: Set<String>
    ) -> some View {
        let hiddenAgg = aggregateFolderStatus(for: section.hiddenGroups, activeDraftIDs: activeDraftIDs)
        let isExpanded = section.isOverflowExpanded
        let topLayerShape = UnevenRoundedRectangle(
            topLeadingRadius: 0,
            bottomLeadingRadius: 11,
            bottomTrailingRadius: 11,
            topTrailingRadius: 0,
            style: .continuous
        )
        let secondLayerShape = UnevenRoundedRectangle(
            topLeadingRadius: 0,
            bottomLeadingRadius: 9,
            bottomTrailingRadius: 9,
            topTrailingRadius: 0,
            style: .continuous
        )
        let drawerBg = colorScheme == .dark
            ? Color(uiColor: .tertiarySystemBackground).opacity(0.92)
            : Color(uiColor: .secondarySystemBackground).opacity(0.92)
        let stackPeekBg = colorScheme == .dark
            ? Color(uiColor: .tertiarySystemBackground).opacity(0.50)
            : Color(uiColor: .secondarySystemBackground).opacity(0.55)
        let hairline = Color.primary.opacity(colorScheme == .dark ? 0.10 : 0.08)

        return Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            withAnimation(.snappy(duration: 0.25, extraBounce: 0)) {
                viewModel.toggleFolderOverflow(section.id)
            }
        } label: {
            if isExpanded {
                HStack(spacing: 6) {
                    Image(systemName: "chevron.up")
                        .font(.system(size: 10.5, weight: .semibold))
                        .foregroundStyle(.secondary)
                    Text(String(localized: "收起较早会话（默认显示前 5 条）"))
                        .font(.system(size: 12, weight: .medium))
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                    Spacer(minLength: 4)
                }
                .padding(.horizontal, 13)
                .padding(.vertical, 8.5)
                .background(
                    RoundedRectangle(cornerRadius: 10, style: .continuous)
                        .fill(Color(uiColor: .secondarySystemBackground).opacity(0.68))
                        .overlay(
                            RoundedRectangle(cornerRadius: 10, style: .continuous)
                                .strokeBorder(hairline, lineWidth: 0.7)
                        )
                )
                .contentShape(Rectangle())
            } else {
                VStack(spacing: 0) {
                    HStack(spacing: 7) {
                        Image(systemName: "rectangle.stack")
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundStyle(.secondary)
                        Text(String(localized: "展开其余 \(section.hiddenOverflowCount) 个会话", locale: AppUILanguage.westernDigitLocale))
                            .font(.system(size: 12, weight: .medium))
                            .foregroundStyle(.primary.opacity(0.76))
                            .lineLimit(1)

                        if hiddenAgg.status != .none {
                            folderAggregateBadge(
                                status: hiddenAgg.status,
                                unreadCount: hiddenAgg.unreadCount,
                                workingCount: hiddenAgg.workingCount
                            )
                        }

                        Spacer(minLength: 4)

                        Image(systemName: "chevron.down")
                            .font(.system(size: 10, weight: .semibold))
                            .foregroundStyle(.secondary.opacity(0.8))
                    }
                    .padding(.horizontal, 13)
                    .padding(.vertical, 8)
                    .background(drawerBg, in: topLayerShape)
                    .overlay(
                        topLayerShape.stroke(hairline, lineWidth: 0.75)
                    )
                    .overlay(alignment: .top) {
                        Rectangle()
                            .fill(Color.primary.opacity(colorScheme == .dark ? 0.14 : 0.08))
                            .frame(height: 0.5)
                    }

                    if section.hiddenOverflowCount >= 2 {
                        secondLayerShape
                            .fill(stackPeekBg)
                            .overlay(
                                secondLayerShape.stroke(hairline.opacity(0.8), lineWidth: 0.65)
                            )
                            .frame(height: 5)
                            .padding(.horizontal, 10)
                    }
                }
                .contentShape(Rectangle())
            }
        }
        .buttonStyle(.plain)
    }

    func branchGroupDrawer(
        parentId: String,
        branches: [ConversationItem],
        isExpanded: Bool,
        aggregateStatus: BranchAggregateStatus
    ) -> some View {
        let _ = draftsVersion
        let countLabel = branches.count == 1
            ? String(localized: "1 个旁路")
            : String(localized: "\(branches.count) 个旁路", locale: AppUILanguage.westernDigitLocale)
        let previewTitle = branches.first?.title.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        let drawerShape = UnevenRoundedRectangle(
            topLeadingRadius: 0,
            bottomLeadingRadius: 12,
            bottomTrailingRadius: 12,
            topTrailingRadius: 0,
            style: .continuous
        )
        let trayBackground = colorScheme == .dark
            ? Color(red: 0.095, green: 0.095, blue: 0.112)
            : Color(red: 0.922, green: 0.925, blue: 0.955)
        // Opaque pre-blended connector tone eliminates any alpha double-compositing at T-junctions
        let connectorColor = colorScheme == .dark
            ? Color(red: 0.23, green: 0.23, blue: 0.45)
            : Color(red: 0.72, green: 0.72, blue: 0.90)

        return VStack(spacing: 0) {
            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                branchSwipeCoordinator.closeAll()
                withAnimation(.snappy(duration: 0.28, extraBounce: 0)) {
                    viewModel.toggleBranchGroup(parentId: parentId, hasAction: aggregateStatus == .action)
                }
            } label: {
                HStack(alignment: .center, spacing: 5) {
                    Image(systemName: "questionmark.bubble")
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundColor(.indigo)
                        .frame(width: 12, height: 12)

                    Text(countLabel)
                        .font(.system(size: 11.5, weight: .semibold))
                        .foregroundColor(.indigo)
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)

                    if !isExpanded && !previewTitle.isEmpty {
                        Text("·")
                            .font(.system(size: 11.5, weight: .medium))
                            .foregroundColor(.secondary.opacity(0.75))
                        Text(previewTitle)
                            .font(.system(size: 12))
                            .foregroundColor(.secondary)
                            .lineLimit(1)
                            .truncationMode(.tail)
                    }

                    Spacer(minLength: 4)

                    ZStack(alignment: .trailing) {
                        Group {
                            switch aggregateStatus {
                            case .action:
                                Text(ConversationStatusBadgeStrings.actionShort)
                                    .font(.system(size: 10, weight: .bold))
                                    .lineLimit(1)
                                    .fixedSize(horizontal: true, vertical: false)
                                    .foregroundColor(.blue)
                                    .padding(.horizontal, 5.5)
                                    .padding(.vertical, 1.5)
                                    .background(Color.blue.opacity(0.15))
                                    .cornerRadius(5)
                            case .error:
                                Text(ConversationStatusBadgeStrings.error)
                                    .font(.system(size: 10, weight: .bold))
                                    .lineLimit(1)
                                    .fixedSize(horizontal: true, vertical: false)
                                    .foregroundColor(.red)
                                    .padding(.horizontal, 5.5)
                                    .padding(.vertical, 1.5)
                                    .background(Color.red.opacity(0.15))
                                    .cornerRadius(5)
                            case .working:
                                HStack(spacing: 3.5) {
                                    ProgressView()
                                        .controlSize(.mini)
                                        .tint(.green)
                                    Text(ConversationStatusBadgeStrings.working)
                                        .lineLimit(1)
                                }
                                .fixedSize(horizontal: true, vertical: false)
                                .font(.system(size: 10, weight: .bold))
                                .foregroundColor(.green)
                                .padding(.horizontal, 5.5)
                                .padding(.vertical, 1.5)
                                .background(Color.green.opacity(0.15))
                                .cornerRadius(5)
                            case .draft:
                                Text(ConversationStatusBadgeStrings.draft)
                                    .font(.system(size: 9.5, weight: .bold))
                                    .lineLimit(1)
                                    .fixedSize(horizontal: true, vertical: false)
                                    .foregroundColor(.yellow)
                                    .padding(.horizontal, 5)
                                    .padding(.vertical, 1.5)
                                    .background(Color.yellow.opacity(0.15))
                                    .cornerRadius(5)
                            case .unread:
                                ZStack {
                                    Circle()
                                        .fill(Color.blue.opacity(0.16))
                                        .frame(width: 12, height: 12)
                                    Circle()
                                        .fill(Color.blue)
                                        .frame(width: 5.5, height: 5.5)
                                }
                                .frame(width: 14, height: 14)
                            case .none:
                                EmptyView()
                            }
                        }
                        .opacity(isExpanded ? 0 : 1)
                        .animation(.easeOut(duration: 0.12), value: isExpanded)

                        Text("收起")
                            .font(.system(size: 11, weight: .medium))
                            .foregroundColor(.secondary)
                            .lineLimit(1)
                            .fixedSize(horizontal: true, vertical: false)
                            .opacity(isExpanded ? 1 : 0)
                            .animation(.easeIn(duration: 0.14), value: isExpanded)
                    }

                    Image(systemName: "chevron.down")
                        .font(.system(size: 9.5, weight: .semibold))
                        .foregroundColor(.secondary.opacity(0.85))
                        .rotationEffect(.degrees(isExpanded ? 180 : 0))
                        .animation(.snappy(duration: 0.26, extraBounce: 0), value: isExpanded)
                }
                .padding(.horizontal, 10)
                .frame(maxWidth: .infinity)
                .frame(height: 34)
                .overlay(alignment: .bottomLeading) {
                    Rectangle()
                        .fill(connectorColor)
                        .frame(width: 1.5, height: 6.5)
                        .offset(x: 15.25, y: 0)
                        .opacity(isExpanded ? 1 : 0)
                }
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)

            VerticalRevealLayout(progress: isExpanded ? 1 : 0) {
                VStack(spacing: 0) {
                    ForEach(Array(branches.enumerated()), id: \.element.id) { idx, child in
                        let isLast = idx == branches.count - 1
                        let bottomPad: CGFloat = isLast ? 8 : 6
                        let childHasDraft = child.isDraft || CacheManager.shared.hasDraft(for: child.id)

                        BranchChildSwipeRow(
                            item: child,
                            hasDraft: childHasDraft,
                            isSelected: usesSplitLayout && selectedConversationID == child.id,
                            isRecentlyReturned: isRecentlyReturnedCard(child.id),
                            swipeCoordinator: branchSwipeCoordinator,
                            onTap: {
                                if branchSwipeCoordinator.hasOpenRow {
                                    branchSwipeCoordinator.closeAll()
                                } else {
                                    openConversation(child)
                                }
                            },
                            onCopyId: {
                                branchSwipeCoordinator.closeAll()
                                copyConversationId(child.id)
                            },
                            onDelete: {
                                branchSwipeCoordinator.closeAll()
                                let impact = viewModel.deleteCascadeImpact(for: child)
                                presentRowConfirmation(
                                    .delete(child, sideBranchCount: impact.totalCount, runningSideBranchCount: impact.runningCount),
                                    delay: 0.08
                                )
                            },
                            isSplit: usesSplitLayout,
                            statusBadge: {
                                sideQuestionStatusBadge(item: child, hasDraft: childHasDraft)
                            }
                        )
                        .modifier(rowConfirmationModifier(for: child.id))
                        .padding(.leading, 28)
                        .padding(.trailing, 8)
                        .padding(.bottom, bottomPad)
                        .background(alignment: .leading) {
                            BranchInternalTreeConnector(
                                continuesBelow: !isLast,
                                bottomPadding: bottomPad,
                                spineX: 16,
                                endX: 27,
                                cornerRadius: 6
                            )
                            .stroke(
                                connectorColor,
                                style: StrokeStyle(lineWidth: 1.5, lineCap: .round, lineJoin: .round)
                            )
                            .frame(width: 28)
                        }
                    }
                }
                .opacity(isExpanded ? 1 : 0)
            }
            .allowsHitTesting(isExpanded)
            .accessibilityHidden(!isExpanded)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
        .background(trayBackground)
        .overlay(alignment: .top) {
            VStack(spacing: 0) {
                Rectangle()
                    .fill(colorScheme == .dark ? Color.white.opacity(0.08) : Color.black.opacity(0.07))
                    .frame(height: 0.5)
                LinearGradient(
                    colors: [
                        Color.black.opacity(colorScheme == .dark ? 0.28 : 0.055),
                        Color.clear
                    ],
                    startPoint: .top,
                    endPoint: .bottom
                )
                .frame(height: 3.5)
            }
            .allowsHitTesting(false)
        }
        .overlay {
            DrawerTraySideBottomBorder(bottomRadius: 12)
                .stroke(
                    Color.indigo.opacity(colorScheme == .dark ? 0.24 : 0.17),
                    lineWidth: 0.75
                )
                .allowsHitTesting(false)
        }
        .clipShape(drawerShape)
    }

    func isRecentlyReturnedCard(_ id: String) -> Bool {
        !usesSplitLayout && !viewModel.isGroupedByWorkspace && lastReturnedConversationID == id
    }

    @ViewBuilder
    func conversationCard(
        for item: ConversationItem,
        isInWorkspaceFolder: Bool = false,
        isTooltipAnchorCard: Bool = false,
        precomputedHasDraft: Bool? = nil
    ) -> some View {
        let _ = draftsVersion
        let hasDraft = precomputedHasDraft ?? (item.isDraft || CacheManager.shared.hasDraft(for: item.id))
        let isRecording = audioRecorder.isRecording && audioRecorder.currentCascadeId == item.id
        let isRecentlyReturned = !isInWorkspaceFolder && isRecentlyReturnedCard(item.id)

        if item.isSideQuestion {
            sideQuestionStandaloneCard(item: item, hasDraft: hasDraft, isRecentlyReturned: isRecentlyReturned)
        } else {
            standardConversationCard(
                for: item,
                hasDraft: hasDraft,
                isRecording: isRecording,
                isInWorkspaceFolder: isInWorkspaceFolder,
                isTooltipAnchorCard: isTooltipAnchorCard,
                isRecentlyReturned: isRecentlyReturned
            )
        }
    }

    @ViewBuilder
    func sideQuestionStatusBadge(item: ConversationItem, hasDraft: Bool) -> some View {
        let hasPrimary = item.status.needsAction || item.status.isError || item.isWorking || item.status == .cancelled
        HStack(spacing: 4) {
            if hasDraft && hasPrimary {
                Text(ConversationStatusBadgeStrings.draft)
                    .font(.system(size: 10, weight: .bold))
                    .lineLimit(1)
                    .fixedSize(horizontal: true, vertical: false)
                    .foregroundColor(colorScheme == .dark ? .yellow : Color(red: 0.70, green: 0.43, blue: 0.0))
                    .padding(.horizontal, 5)
                    .padding(.vertical, 2)
                    .background(colorScheme == .dark ? Color.yellow.opacity(0.15) : Color.orange.opacity(0.14))
                    .cornerRadius(5)
            }
            if item.status.needsAction {
                Text(ConversationStatusBadgeStrings.actionLabel(for: item.actionKind, short: true))
                    .font(.system(size: 10.5, weight: .bold))
                    .lineLimit(1)
                    .fixedSize(horizontal: true, vertical: false)
                    .foregroundColor(.blue)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 2)
                    .background(Color.blue.opacity(0.15))
                    .cornerRadius(5)
            } else if item.status.isError {
                Text(ConversationStatusBadgeStrings.error)
                    .font(.system(size: 10.5, weight: .bold))
                    .lineLimit(1)
                    .fixedSize(horizontal: true, vertical: false)
                    .foregroundColor(.red)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 2)
                    .background(Color.red.opacity(0.15))
                    .cornerRadius(5)
            } else if item.isWorking {
                HStack(spacing: 4) {
                    ProgressView()
                        .controlSize(.mini)
                        .tint(.green)
                    Text(ConversationStatusBadgeStrings.working)
                        .lineLimit(1)
                }
                .fixedSize(horizontal: true, vertical: false)
                .font(.system(size: 10.5, weight: .bold))
                .foregroundColor(.green)
                .padding(.horizontal, 6)
                .padding(.vertical, 2)
                .background(Color.green.opacity(0.15))
                .cornerRadius(5)
            } else if item.status == .cancelled {
                Text(ConversationStatusBadgeStrings.cancelled)
                    .font(.system(size: 10, weight: .semibold))
                    .lineLimit(1)
                    .fixedSize(horizontal: true, vertical: false)
                    .foregroundColor(.secondary)
                    .padding(.horizontal, 5.5)
                    .padding(.vertical, 2)
                    .background(Color.primary.opacity(0.07))
                    .cornerRadius(5)
            } else if hasDraft {
                Text(ConversationStatusBadgeStrings.draft)
                    .font(.system(size: 10, weight: .bold))
                    .lineLimit(1)
                    .fixedSize(horizontal: true, vertical: false)
                    .foregroundColor(colorScheme == .dark ? .yellow : Color(red: 0.70, green: 0.43, blue: 0.0))
                    .padding(.horizontal, 5)
                    .padding(.vertical, 2)
                    .background(colorScheme == .dark ? Color.yellow.opacity(0.15) : Color.orange.opacity(0.14))
                    .cornerRadius(5)
            } else if item.attentionDismissed {
                Text(ConversationStatusBadgeStrings.ignored)
                    .font(.system(size: 10, weight: .semibold))
                    .lineLimit(1)
                    .fixedSize(horizontal: true, vertical: false)
                    .foregroundColor(.secondary)
                    .padding(.horizontal, 5.5)
                    .padding(.vertical, 2)
                    .background(Color.primary.opacity(0.07))
                    .cornerRadius(5)
            }
        }
    }

    func sideQuestionStandaloneCard(
        item: ConversationItem,
        hasDraft: Bool,
        isRecentlyReturned: Bool = false
    ) -> some View {
        VStack(alignment: .leading, spacing: 5) {
            HStack(alignment: .center, spacing: 6) {
                Image(systemName: "questionmark.bubble")
                    .font(.system(size: 11.5, weight: .semibold))
                    .foregroundColor(.indigo)

                Text("旁路")
                    .font(.system(size: 10, weight: .semibold))
                    .lineLimit(1)
                    .fixedSize(horizontal: true, vertical: false)
                    .foregroundColor(.indigo)
                    .padding(.horizontal, 5)
                    .padding(.vertical, 1.5)
                    .background(Color.indigo.opacity(0.12))
                    .clipShape(Capsule())

                Text(item.title)
                    .font(.system(size: 14, weight: .semibold))
                    .lineLimit(1)
                    .truncationMode(.tail)
                    .foregroundColor(.primary)

                Spacer(minLength: 4)

                sideQuestionStatusBadge(item: item, hasDraft: hasDraft)
            }

            HStack(spacing: 6) {
                if let parentTitle = item.branchParentTitle?.trimmingCharacters(in: .whitespacesAndNewlines), !parentTitle.isEmpty {
                    if let pid = item.branchParentId?.trimmingCharacters(in: .whitespacesAndNewlines), !pid.isEmpty {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            NotificationCenter.default.post(name: .openConversationById, object: pid)
                        } label: {
                            HStack(spacing: 3) {
                                Image(systemName: "arrow.uturn.backward")
                                    .flipsForRightToLeftLayoutDirection(true)
                                    .font(.system(size: 9.5, weight: .semibold))
                                Text("来自「\(parentTitle)」")
                                    .font(.system(size: 11.5, weight: .medium))
                                    .lineLimit(1)
                            }
                            .foregroundColor(.indigo)
                        }
                        .buttonStyle(.plain)
                    } else {
                        Text("来自「\(parentTitle)」")
                            .font(.system(size: 11.5))
                            .foregroundColor(.secondary)
                            .lineLimit(1)
                    }
                } else {
                    HStack(spacing: 4) {
                        let wsLabel = item.isPureChat ? String(localized: "独立对话") : item.workspaceName
                        Text(wsLabel)
                            .font(.system(size: 11.5, design: workspaceDisplayFontDesign(for: wsLabel, preferDefault: item.isPureChat)))
                            .foregroundColor(.secondary)
                            .lineLimit(1)
                        if item.isScheduledTask && !item.isPureChat {
                            Image(systemName: "alarm")
                                .font(.system(size: 10, weight: .medium))
                                .foregroundColor(.secondary)
                                .fixedSize()
                                .accessibilityLabel(String(localized: "定时任务"))
                        }
                    }
                }

                if let rcHost = item.normalizedRemoteControlHost {
                    remoteControlHostBadge(rcHost)
                }

                Spacer(minLength: 4)

                if !item.relativeTimeString.isEmpty {
                    Text(item.relativeTimeString)
                        .font(.system(size: 11.5))
                        .foregroundColor(.secondary)
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)
                }
            }
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 10)
        .background {
            ZStack {
                Color(uiColor: .secondarySystemBackground).opacity(0.85)
                if isRecentlyReturned {
                    RecentlyReturnedCardStyle.surfaceOverlay(for: colorScheme)
                }
            }
        }
        .overlay(
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .stroke(
                    isRecentlyReturned
                        ? RecentlyReturnedCardStyle.borderColor(for: colorScheme)
                        : Color.indigo.opacity(0.20),
                    lineWidth: 0.8
                )
        )
        .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
        .animation(.easeOut(duration: 0.18), value: isRecentlyReturned)
        .overlay {
            if usesSplitLayout && selectedConversationID == item.id {
                RoundedRectangle(cornerRadius: 12, style: .continuous)
                    .fill(Color.accentColor.opacity(0.10))
                RoundedRectangle(cornerRadius: 12, style: .continuous)
                    .stroke(Color.accentColor.opacity(0.55), lineWidth: 1.5)
            }
        }
        .contentShape(.hoverEffect, RoundedRectangle(cornerRadius: 12, style: .continuous))
        .hoverEffect(.highlight)
    }

    @ViewBuilder
    func remoteControlHostBadge(_ host: String) -> some View {
        HStack(spacing: 3) {
            Image(systemName: "laptopcomputer")
                .font(.system(size: 9, weight: .medium))
                .foregroundStyle(.secondary)
                .fixedSize()
            Text(host)
                .font(.system(size: 10.5, weight: .medium))
                .foregroundStyle(.secondary)
                .lineLimit(1)
                .truncationMode(.tail)
        }
        .padding(.horizontal, 6)
        .padding(.vertical, 2)
        .background(
            Color.primary.opacity(colorScheme == .dark ? 0.11 : 0.065),
            in: Capsule()
        )
        .layoutPriority(0.2)
        .allowsHitTesting(false)
    }

    func standardConversationCard(
        for item: ConversationItem,
        hasDraft: Bool,
        isRecording: Bool,
        isInWorkspaceFolder: Bool = false,
        isTooltipAnchorCard: Bool = false,
        isRecentlyReturned: Bool = false
    ) -> some View {
        let indent = CGFloat(min(item.nestingDepth, 3) * 14)
        
        return VStack(alignment: .leading, spacing: 8) {
            HStack(alignment: .center, spacing: 6) {
                if item.isPinned {
                    Image(systemName: "pin.fill")
                        .font(.system(size: 11, weight: .bold))
                        .foregroundColor(.orange)
                }
                
                if item.nestingDepth > 0 || (item.parentConversationId != nil && !item.parentConversationId!.isEmpty) {
                    Image(systemName: "arrow.turn.down.right")
                        .flipsForRightToLeftLayoutDirection(true)
                        .font(.system(size: 13, weight: .bold))
                        .foregroundColor(.indigo)
                }

                if item.hasSwarm {
                    SwarmPixelBeeSpriteView(
                        name: "coordinator",
                        pose: item.isSwarmWorking ? .working : .landed,
                        width: 22,
                        height: 18
                    )
                    .fixedSize()
                    .accessibilityLabel(String(localized: "蜂群会话"))
                }
                
                Text(item.title)
                    .font(.system(size: 15.5, weight: .semibold))
                    .lineLimit(1)
                    .truncationMode(.tail)
                    .foregroundColor(.primary)

                if item.isCloud {
                    Image(systemName: "cloud")
                        .font(.system(size: 13, weight: .medium))
                        .foregroundColor(.secondary)
                        .fixedSize()
                        .accessibilityLabel(String(localized: "云端对话"))
                }

                Spacer(minLength: 4)
                
                let hasPrimaryBadge = item.status.needsAction || item.status.isError || item.isWorking || isRecording || item.status == .cancelled || item.isUnread
                if hasDraft && hasPrimaryBadge {
                    Text(ConversationStatusBadgeStrings.draft)
                        .font(.system(size: 11, weight: .bold))
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)
                        .layoutPriority(1)
                        .foregroundColor(colorScheme == .dark ? .yellow : Color(red: 0.70, green: 0.43, blue: 0.0))
                        .padding(.horizontal, 7)
                        .padding(.vertical, 3)
                        .background(colorScheme == .dark ? Color.yellow.opacity(0.15) : Color.orange.opacity(0.14))
                        .cornerRadius(6)
                }

                if item.status.needsAction {
                    Text(ConversationStatusBadgeStrings.actionLabel(for: item.actionKind, short: false))
                        .font(.system(size: 11, weight: .bold))
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)
                        .layoutPriority(1)
                        .foregroundColor(.blue)
                        .padding(.horizontal, 7)
                        .padding(.vertical, 3)
                        .background(Color.blue.opacity(0.15))
                        .cornerRadius(6)
                } else if item.status.isError {
                    Text(ConversationStatusBadgeStrings.error)
                        .font(.system(size: 11, weight: .bold))
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)
                        .layoutPriority(1)
                        .foregroundColor(.red)
                        .padding(.horizontal, 7)
                        .padding(.vertical, 3)
                        .background(Color.red.opacity(0.15))
                        .cornerRadius(6)
                } else if item.isWorking {
                    let isTerminal = item.hasRunningTasks
                    let label = isTerminal ? ConversationStatusBadgeStrings.runningCommand : ConversationStatusBadgeStrings.working
                    HStack(spacing: 4) {
                        if isTerminal {
                            TerminalRunningIndicator(size: 12, color: .green)
                        } else {
                            ProgressView()
                                .controlSize(.mini)
                                .tint(.green)
                        }
                        Text(label)
                            .lineLimit(1)
                    }
                    .fixedSize(horizontal: true, vertical: false)
                    .layoutPriority(1)
                    .font(.system(size: 11, weight: .bold))
                    .foregroundColor(.green)
                    .padding(.horizontal, 7)
                    .padding(.vertical, 3)
                    .background(Color.green.opacity(0.15))
                    .cornerRadius(6)
                } else if isRecording {
                    HStack(spacing: 4) {
                        Circle()
                            .fill(Color.red)
                            .frame(width: 6, height: 6)
                        Text("录音中")
                            .lineLimit(1)
                    }
                    .fixedSize(horizontal: true, vertical: false)
                    .layoutPriority(1)
                    .font(.system(size: 11, weight: .bold))
                    .foregroundColor(.red)
                    .padding(.horizontal, 7)
                    .padding(.vertical, 3)
                    .background(Color.red.opacity(0.15))
                    .cornerRadius(6)
                } else if item.status == .cancelled {
                    Text(ConversationStatusBadgeStrings.cancelled)
                        .font(.system(size: 10.5, weight: .semibold))
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)
                        .layoutPriority(1)
                        .foregroundColor(.secondary)
                        .padding(.horizontal, 6.5)
                        .padding(.vertical, 2.5)
                        .background(Color.primary.opacity(0.07))
                        .cornerRadius(6)
                } else if item.isUnread {
                    ZStack {
                        Circle()
                            .fill(Color.blue.opacity(0.15))
                            .frame(width: 14, height: 14)
                        Circle()
                            .fill(Color.blue)
                            .frame(width: 6, height: 6)
                    }
                    .frame(width: 16, height: 16)
                } else if hasDraft {
                    Text(ConversationStatusBadgeStrings.draft)
                        .font(.system(size: 11, weight: .bold))
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)
                        .layoutPriority(1)
                        .foregroundColor(colorScheme == .dark ? .yellow : Color(red: 0.70, green: 0.43, blue: 0.0))
                        .padding(.horizontal, 7)
                        .padding(.vertical, 3)
                        .background(colorScheme == .dark ? Color.yellow.opacity(0.15) : Color.orange.opacity(0.14))
                        .cornerRadius(6)
                } else if item.attentionDismissed {
                    Text(ConversationStatusBadgeStrings.ignored)
                        .font(.system(size: 10.5, weight: .semibold))
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)
                        .layoutPriority(1)
                        .foregroundColor(.secondary)
                        .padding(.horizontal, 6.5)
                        .padding(.vertical, 2.5)
                        .background(Color.primary.opacity(0.07))
                        .cornerRadius(6)
                }
            }
            
            HStack {
                HStack(spacing: 4) {
                    if isInWorkspaceFolder && settings.conversationGroupBy == .project {
                        if let rcHost = item.normalizedRemoteControlHost {
                            remoteControlHostBadge(rcHost)
                        }
                        if let pr = item.pullRequest {
                            GitHubPRPillBadge(item: pr, compact: true)
                        } else if settings.showConversationBranchBadge, let branch = item.normalizedBranchName {
                            HStack(spacing: 3) {
                                Image(systemName: "arrow.triangle.branch")
                                    .font(.system(size: 9.5, weight: .semibold))
                                Text(branch)
                                    .font(.system(size: 11, weight: .medium, design: .monospaced))
                                    .lineLimit(1)
                                    .truncationMode(.middle)
                            }
                            .padding(.horizontal, 6)
                            .padding(.vertical, 2)
                            .background(Color.primary.opacity(0.06), in: Capsule())
                        } else if settings.conversationListOrder == .creationTime, !item.createdTimeDisplayString.isEmpty {
                            HStack(spacing: 3.5) {
                                Image(systemName: "calendar")
                                    .font(.system(size: 10))
                                Text(String(localized: "创建 \(item.createdTimeDisplayString)"))
                                    .font(.system(size: 11.5))
                                    .lineLimit(1)
                            }
                        } else if item.isScheduledTask && !item.isPureChat {
                            HStack(spacing: 3.5) {
                                Image(systemName: "alarm")
                                    .font(.system(size: 10.5, weight: .medium))
                                Text("定时任务")
                                    .font(.system(size: 11.5))
                                    .lineLimit(1)
                            }
                        }
                    } else {
                        let displayWs = item.isPureChat ? String(localized: "独立对话") : item.workspaceName
                        if settings.cardIconWorkspaceFilterEnabled {
                            Button {
                                toggleWorkspaceFilter(for: item)
                            } label: {
                                Image(systemName: item.isPureChat ? "bubble.left" : "folder")
                                    .font(.system(size: item.isPureChat ? 10.5 : 11))
                                    .frame(width: 15, height: 14)
                                    .padding(.vertical, 6)
                                    .padding(.horizontal, 5)
                                    .contentShape(Rectangle())
                                    .modifier(OptionalGlobalRectReporter(isEnabled: isTooltipAnchorCard && navigationPath.isEmpty) { newRect in
                                        guard newRect.width > 0 else { return }
                                        if abs(firstCardWorkspaceIconRect.minY - newRect.minY) > 1 || abs(firstCardWorkspaceIconRect.minX - newRect.minX) > 1 {
                                            tooltipAnchorCoalescer.schedule {
                                                guard navigationPath.isEmpty else { return }
                                                if abs(firstCardWorkspaceIconRect.minY - newRect.minY) > 1 || abs(firstCardWorkspaceIconRect.minX - newRect.minX) > 1 {
                                                    firstCardWorkspaceIconRect = newRect
                                                    scheduleHomeDiscoveryTooltipIfNeeded()
                                                }
                                            }
                                        }
                                    })
                            }
                            .buttonStyle(.borderless)
                            .padding(.vertical, -6)
                            .padding(.horizontal, -5)
                            .accessibilityLabel(String(localized: "筛选 \(displayWs) 的会话"))
                        } else {
                            Image(systemName: item.isPureChat ? "bubble.left" : "folder")
                                .font(.system(size: item.isPureChat ? 10.5 : 11))
                                .frame(width: 15, height: 14)
                                .allowsHitTesting(false)
                        }

                        Text(displayWs)
                            .font(.system(size: 12, design: workspaceDisplayFontDesign(for: displayWs, preferDefault: item.isPureChat)))
                            .lineLimit(1)
                            .allowsHitTesting(false)

                        if item.isScheduledTask && !item.isPureChat {
                            Image(systemName: "alarm")
                                .font(.system(size: 10.5, weight: .medium))
                                .fixedSize()
                                .allowsHitTesting(false)
                                .accessibilityLabel(String(localized: "定时任务"))
                        }

                        if !(isInWorkspaceFolder && settings.conversationGroupBy == .environment),
                           let rcHost = item.normalizedRemoteControlHost {
                            remoteControlHostBadge(rcHost)
                        }

                        if let pr = item.pullRequest {
                            GitHubPRPillBadge(item: pr, compact: true)
                        } else if settings.showConversationBranchBadge, let branch = item.normalizedBranchName {
                            HStack(spacing: 2.5) {
                                Image(systemName: "arrow.triangle.branch")
                                    .font(.system(size: 9, weight: .semibold))
                                Text(branch)
                                    .font(.system(size: 10.5, weight: .medium, design: .monospaced))
                                    .lineLimit(1)
                                    .truncationMode(.middle)
                            }
                            .padding(.horizontal, 5)
                            .padding(.vertical, 1.5)
                            .background(Color.primary.opacity(0.06), in: Capsule())
                        }
                    }
                }
                .foregroundColor(.secondary)
                
                Spacer(minLength: 6)

                if item.queuedCount > 0 {
                    HStack(spacing: 3) {
                        Image(systemName: "text.line.first.and.arrowtriangle.forward")
                            .font(.system(size: 9, weight: .semibold))
                        Text(ConversationStatusBadgeStrings.queued(item.queuedCount))
                            .font(.system(size: 10.5, weight: .semibold))
                            .lineLimit(1)
                    }
                    .foregroundColor(.secondary)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 2)
                    .background(Color.primary.opacity(0.06), in: Capsule())
                    .fixedSize(horizontal: true, vertical: false)
                }

                if item.scheduledCount > 0 && item.scheduledErrorCount == 0 {
                    HStack(spacing: 3) {
                        Image(systemName: "clock")
                            .font(.system(size: 9, weight: .semibold))
                        Text("\(item.scheduledCount)")
                            .font(.system(size: 10.5, weight: .semibold).monospacedDigit())
                            .lineLimit(1)
                    }
                    .foregroundColor(.indigo)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 2)
                    .background(Color.indigo.opacity(colorScheme == .dark ? 0.18 : 0.11), in: Capsule())
                    .fixedSize(horizontal: true, vertical: false)
                    .accessibilityLabel(String(localized: "待定时发送 \(item.scheduledCount) 条", locale: AppUILanguage.westernDigitLocale))
                }

                HStack(spacing: 4) {
                    if item.isMuted {
                        Image(systemName: "bell.slash.fill")
                            .font(.system(size: 10.5))
                            .foregroundColor(.secondary.opacity(0.75))
                            .fixedSize()
                            .accessibilityLabel(String(localized: "已静音"))
                    }
                    if item.isDraft || (item.stepCount == 0 && hasDraft) {
                        if !item.relativeTimeString.isEmpty {
                            Text("草稿 • \(item.relativeTimeString)")
                                .font(.system(size: 12))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .fixedSize(horizontal: true, vertical: false)
                        } else {
                            Text("草稿")
                                .font(.system(size: 12))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .fixedSize(horizontal: true, vertical: false)
                        }
                    } else {
                        if !item.relativeTimeString.isEmpty {
                            Text("\(item.stepCount) 步骤 • \(item.relativeTimeString)")
                                .font(.system(size: 12))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .fixedSize(horizontal: true, vertical: false)
                        } else {
                            Text("\(item.stepCount) 步骤")
                                .font(.system(size: 12))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .fixedSize(horizontal: true, vertical: false)
                        }
                    }
                }
            }

            if item.scheduledErrorCount > 0 {
                let isMissedOnly = item.scheduledErrorKind == "missed"
                let accent: Color = isMissedOnly
                    ? (colorScheme == .dark ? Color(red: 245/255.0, green: 158/255.0, blue: 11/255.0) : Color(red: 194/255.0, green: 106/255.0, blue: 6/255.0))
                    : .red
                let fallbackText = isMissedOnly
                    ? String(localized: "定时发送已错过预定时间，等待确认")
                    : String(localized: "定时发送失败，点进会话可立即发送或改期")
                let detailText: String = {
                    if let msg = item.scheduledErrorMessage?.trimmingCharacters(in: .whitespacesAndNewlines), !msg.isEmpty {
                        return msg
                    }
                    return fallbackText
                }()
                HStack(spacing: 5) {
                    Image(systemName: isMissedOnly ? "clock.badge.exclamationmark" : "exclamationmark.triangle.fill")
                        .font(.system(size: 10.5, weight: .semibold))
                        .foregroundStyle(accent)
                    Text(detailText)
                        .font(.system(size: 11.5, weight: .medium))
                        .foregroundStyle(accent)
                        .lineLimit(1)
                        .truncationMode(.tail)
                }
                .padding(.horizontal, 8)
                .padding(.vertical, 4)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(accent.opacity(colorScheme == .dark ? 0.14 : 0.09), in: RoundedRectangle(cornerRadius: 8, style: .continuous))
            }
        }
        .padding(14)
        .background {
            ZStack {
                Color(uiColor: .secondarySystemBackground)
                if isRecentlyReturned {
                    RecentlyReturnedCardStyle.surfaceOverlay(for: colorScheme)
                }
            }
        }
        .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
        .modifier(RecentlyReturnedCardBorder(isActive: isRecentlyReturned, cornerRadius: 14))
        .animation(.easeOut(duration: 0.18), value: isRecentlyReturned)
        .padding(.leading, indent)
        .overlay {
            if usesSplitLayout && selectedConversationID == item.id {
                RoundedRectangle(cornerRadius: 14, style: .continuous)
                    .fill(Color.accentColor.opacity(0.10))
                RoundedRectangle(cornerRadius: 14, style: .continuous)
                    .stroke(Color.accentColor.opacity(0.55), lineWidth: 1.5)
            }
        }
        .contentShape(.hoverEffect, RoundedRectangle(cornerRadius: 14, style: .continuous))
        .hoverEffect(.highlight)
    }
    
    static let trashActionImage: UIImage = {
        let size: CGFloat = 40
        let circleDiameter: CGFloat = 38
        
        let format = UIGraphicsImageRendererFormat()
        format.opaque = false
        let renderer = UIGraphicsImageRenderer(size: CGSize(width: size, height: size), format: format)
        
        let img = renderer.image { ctx in
            // 1. Draw solid red circle centered with 1pt inset for anti-aliasing
            let circleOffset = (size - circleDiameter) / 2
            let circleRect = CGRect(x: circleOffset, y: circleOffset, width: circleDiameter, height: circleDiameter)
            UIColor.systemRed.setFill()
            ctx.cgContext.fillEllipse(in: circleRect)
            
            // 2. Draw white trash icon centered inside the circle
            let config = UIImage.SymbolConfiguration(pointSize: 16, weight: .semibold)
            if let baseSymbol = UIImage(systemName: "trash", withConfiguration: config) {
                let symbol = baseSymbol.withTintColor(.white, renderingMode: .alwaysOriginal)
                let trashX = (size - symbol.size.width) / 2
                let trashY = (size - symbol.size.height) / 2
                symbol.draw(at: CGPoint(x: trashX, y: trashY))
            }
        }
        return img.withRenderingMode(.alwaysOriginal)
    }()

    static func makeSwipeCircleImage(fill: UIColor, symbolName: String, pointSize: CGFloat = 15) -> UIImage {
        let size: CGFloat = 40
        let circleDiameter: CGFloat = 38
        let format = UIGraphicsImageRendererFormat()
        format.opaque = false
        let renderer = UIGraphicsImageRenderer(size: CGSize(width: size, height: size), format: format)
        let img = renderer.image { ctx in
            let circleOffset = (size - circleDiameter) / 2
            let circleRect = CGRect(x: circleOffset, y: circleOffset, width: circleDiameter, height: circleDiameter)
            fill.setFill()
            ctx.cgContext.fillEllipse(in: circleRect)
            let config = UIImage.SymbolConfiguration(pointSize: pointSize, weight: .semibold)
            if let baseSymbol = UIImage(systemName: symbolName, withConfiguration: config) {
                let symbol = baseSymbol.withTintColor(.white, renderingMode: .alwaysOriginal)
                let iconX = (size - symbol.size.width) / 2
                let iconY = (size - symbol.size.height) / 2
                symbol.draw(at: CGPoint(x: iconX, y: iconY))
            }
        }
        return img.withRenderingMode(.alwaysOriginal)
    }

    static let pinActiveImage: UIImage = makeSwipeCircleImage(fill: .systemGray, symbolName: "pin.slash.fill")
    static let pinInactiveImage: UIImage = makeSwipeCircleImage(fill: .systemOrange, symbolName: "pin.fill")
    static let archiveActiveImage: UIImage = makeSwipeCircleImage(fill: .systemIndigo, symbolName: "tray.and.arrow.up.fill")
    static let archiveInactiveImage: UIImage = makeSwipeCircleImage(fill: .systemSlateGrayCompatible, symbolName: "archivebox.fill")
    static let ignoreMuteImage: UIImage = makeSwipeCircleImage(fill: .systemGray, symbolName: "bell.slash.fill")
    static let ignoreRestoreImage: UIImage = makeSwipeCircleImage(fill: .systemTeal, symbolName: "bell.badge.fill")

    static func pinActionImage(isPinned: Bool) -> UIImage {
        isPinned ? pinActiveImage : pinInactiveImage
    }

    static func archiveActionImage(isArchived: Bool) -> UIImage {
        isArchived ? archiveActiveImage : archiveInactiveImage
    }

    static func ignoreActionImage(isRestoring: Bool) -> UIImage {
        isRestoring ? ignoreRestoreImage : ignoreMuteImage
    }
}
