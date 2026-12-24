import SwiftUI

/// Screen 02: Home Hub — Live connection status, pinned pending approval alert, active tasks with inline Stop, and Quota/Voice bar.
struct WatchHomeView: View {
    @State private var model = WatchAppModel.shared

    private var pinnedPending: WatchConversationSummary? {
        model.snapshot.conversations.first(where: \.hasPendingAction)
    }

    private var runningSessions: [WatchConversationSummary] {
        model.snapshot.conversations.filter { !$0.hasPendingAction && $0.isRunning }
    }

    private var completedSessions: [WatchConversationSummary] {
        model.snapshot.conversations.filter { !$0.hasPendingAction && !$0.isRunning }
    }

    var body: some View {
        ZStack {
            WatchBackdrop(accent: MgyWatchColors.indigo, strength: 0.22)

            ScrollView {
                VStack(alignment: .leading, spacing: 6) {
                    // Top status bar: Official Logo + Live connection pill
                    HStack(spacing: 6) {
                        MgyWatchLogo(width: 21, height: 14)
                        HStack(spacing: 3.5) {
                            Circle()
                                .fill(model.snapshot.isOnline ? MgyWatchColors.green : MgyWatchColors.orange)
                                .frame(width: 5.5, height: 5.5)
                            Text(model.snapshot.connectionLabel)
                                .font(.system(size: 11, weight: .bold))
                                .foregroundStyle(model.snapshot.isOnline ? MgyWatchColors.green : MgyWatchColors.orange)
                                .lineLimit(1)
                                .minimumScaleFactor(0.72)
                        }
                        .padding(.horizontal, 6.5)
                        .padding(.vertical, 2.5)
                        .background(Capsule().fill((model.snapshot.isOnline ? MgyWatchColors.green : MgyWatchColors.orange).opacity(0.16)))
                        Spacer(minLength: 42)
                    }
                    .padding(.horizontal, 2)

                    // 1. Pinned Pending Approval Alert Card
                    if let pending = pinnedPending {
                        Button {
                            let route: WatchRoute = pending.isHighRisk
                                ? .highRiskApproval(cascadeId: pending.id)
                                : .standardApproval(cascadeId: pending.id)
                            model.navigationPath.append(route)
                        } label: {
                            VStack(alignment: .leading, spacing: 4) {
                                HStack(spacing: 4) {
                                    Image(systemName: "exclamationmark.triangle.fill")
                                        .font(.system(size: 11, weight: .bold))
                                        .foregroundStyle(MgyWatchColors.orange)
                                    Text(pending.isHighRisk ? WatchL10n.tr("待审批 · 高危") : WatchL10n.tr("待审批"))
                                        .font(.system(size: 11.5, weight: .bold))
                                        .foregroundStyle(MgyWatchColors.orange)
                                        .lineLimit(1)
                                        .minimumScaleFactor(0.75)
                                    Spacer()
                                    Image(systemName: "chevron.right")
                                        .flipsForRightToLeftLayoutDirection(true)
                                        .font(.system(size: 10, weight: .bold))
                                        .foregroundStyle(MgyWatchColors.orange)
                                }
                                Text(pending.title)
                                    .font(.system(size: 13, weight: .bold))
                                    .foregroundStyle(.white)
                                    .lineLimit(1)
                                if let cmd = pending.pendingCommand ?? pending.pendingSummary, !cmd.isEmpty {
                                    Text(cmd)
                                        .font(.system(size: 11, weight: .medium, design: .monospaced))
                                        .foregroundStyle(Color.white.opacity(0.75))
                                        .lineLimit(1)
                                }
                            }
                            .padding(.horizontal, 9)
                            .padding(.vertical, 7)
                            .background(
                                RoundedRectangle(cornerRadius: 14, style: .continuous)
                                    .fill(MgyWatchColors.surface)
                                    .overlay(
                                        RoundedRectangle(cornerRadius: 14, style: .continuous)
                                            .strokeBorder(MgyWatchColors.orange.opacity(0.55), lineWidth: 1.0)
                                    )
                            )
                        }
                        .buttonStyle(.plain)
                    }

                    // 2. Active Running Session Card(s) with inline Stop button
                    ForEach(runningSessions.prefix(model.forcedScreenArg == "02_home_sessions" ? 1 : 3)) { item in
                        VStack(alignment: .leading, spacing: 4) {
                            Button {
                                model.navigationPath.append(.sessionDetail(cascadeId: item.id))
                            } label: {
                                HStack(spacing: 5) {
                                    Image(systemName: "terminal.fill")
                                        .font(.system(size: 10.5, weight: .bold))
                                        .foregroundStyle(MgyWatchColors.indigoBright)
                                    Text(item.title)
                                        .font(.system(size: 12.5, weight: .bold))
                                        .foregroundStyle(.white)
                                        .lineLimit(1)
                                    Spacer(minLength: 2)
                                    Text(WatchL10n.trFormat("%lld步", Int64(item.stepCount)))
                                        .font(.system(size: 10.5, weight: .bold, design: .monospaced))
                                        .foregroundStyle(MgyWatchColors.green)
                                }
                            }
                            .buttonStyle(.plain)

                            HStack(spacing: 5) {
                                Text(item.activeTaskCommand ?? WatchL10n.tr("运行中..."))
                                    .font(.system(size: 11, design: .monospaced))
                                    .foregroundStyle(MgyWatchColors.muted)
                                    .lineLimit(1)
                                Spacer(minLength: 2)
                                Button {
                                    Task { await model.cancelSession(cascadeId: item.id) }
                                } label: {
                                    HStack(spacing: 2.5) {
                                        Image(systemName: "stop.fill")
                                            .font(.system(size: 7.5))
                                        Text(WatchL10n.tr("停止"))
                                            .font(.system(size: 10.5, weight: .bold))
                                            .lineLimit(1)
                                            .minimumScaleFactor(0.75)
                                    }
                                    .foregroundStyle(.white)
                                    .padding(.horizontal, 7)
                                    .padding(.vertical, 2.5)
                                    .background(Capsule().fill(MgyWatchColors.red))
                                }
                                .buttonStyle(.plain)
                            }
                        }
                        .padding(.horizontal, 9)
                        .padding(.vertical, 7)
                        .background(
                            RoundedRectangle(cornerRadius: 14, style: .continuous)
                                .fill(MgyWatchColors.surface)
                                .overlay(
                                    RoundedRectangle(cornerRadius: 14, style: .continuous)
                                        .strokeBorder(MgyWatchColors.surfaceBorder, lineWidth: 0.8)
                                )
                        )
                    }

                    // 3. Bottom Quick Action Bar: Quota Glance (tightest bucket: 5h or 7d) + Voice Prompt
                    HStack(spacing: 6) {
                        Button {
                            model.navigationPath.append(.quotaGateway)
                        } label: {
                            let primaryQuota = model.snapshot.complicationPrimaryQuota
                            HStack(spacing: 4) {
                                Image(systemName: "bolt.fill")
                                    .font(.system(size: 10.5, weight: .bold))
                                    .foregroundStyle(
                                        primaryQuota.map { MgyWatchColors.quotaTint(percent: $0.bucket.remainingPercent) }
                                            ?? MgyWatchColors.muted
                                    )
                                Text(
                                    primaryQuota.map {
                                        "\($0.windowLabel) \(WatchL10n.formatPercent($0.bucket.remainingPercent, code: model.effectiveLanguageCode))"
                                    } ?? "--"
                                )
                                    .font(.system(size: 11.5, weight: .bold, design: .rounded))
                                    .foregroundStyle(.white)
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.75)
                            }
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 7.5)
                            .background(
                                Capsule()
                                    .fill(MgyWatchColors.surface)
                                    .overlay(Capsule().strokeBorder(MgyWatchColors.surfaceBorder, lineWidth: 0.7))
                            )
                        }
                        .buttonStyle(.plain)

                        Button {
                            model.navigationPath.append(.voicePrompt)
                        } label: {
                            HStack(spacing: 4) {
                                Image(systemName: "mic.fill")
                                    .font(.system(size: 11, weight: .bold))
                                    .foregroundStyle(.white)
                                Text(WatchL10n.tr("语音"))
                                    .font(.system(size: 11.5, weight: .bold))
                                    .foregroundStyle(.white)
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.75)
                            }
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 7.5)
                            .background(Capsule().fill(MgyWatchColors.indigo))
                        }
                        .buttonStyle(.plain)
                    }

                    // 4. Below-the-fold Completed / Other Sessions (scrolled via Digital Crown)
                    if model.forcedScreenArg == nil && !completedSessions.isEmpty {
                        ForEach(completedSessions.prefix(4)) { done in
                            Button {
                                model.navigationPath.append(.sessionDetail(cascadeId: done.id))
                            } label: {
                                HStack(spacing: 6) {
                                    Image(systemName: done.status == "FAILED" ? "xmark.circle.fill" : "checkmark.circle.fill")
                                        .font(.system(size: 11.5))
                                        .foregroundStyle(done.status == "FAILED" ? MgyWatchColors.red : MgyWatchColors.green)
                                    Text(done.title)
                                        .font(.system(size: 12, weight: .medium))
                                        .foregroundStyle(Color.white.opacity(0.86))
                                        .lineLimit(1)
                                    Spacer(minLength: 2)
                                    Image(systemName: "chevron.right")
                                        .flipsForRightToLeftLayoutDirection(true)
                                        .font(.system(size: 9.5, weight: .bold))
                                        .foregroundStyle(MgyWatchColors.muted)
                                }
                                .padding(.horizontal, 9)
                                .padding(.vertical, 7)
                                .background(
                                    RoundedRectangle(cornerRadius: 12, style: .continuous)
                                        .fill(MgyWatchColors.surface)
                                )
                            }
                            .buttonStyle(.plain)
                        }
                    }
                }
                .padding(.horizontal, 8)
                .padding(.bottom, 6)
            }
            .refreshable {
                await model.refreshDashboard()
            }
        }
        .task {
            if model.forcedScreenArg == nil {
                await model.refreshDashboard()
            }
        }
    }
}
