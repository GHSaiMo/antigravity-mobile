import Foundation
import Observation
import os
import UIKit
import SwiftUI

extension ChatViewModel {
    // MARK: - Live Activity Sync
    
    @MainActor
    public func syncLiveActivity() {
        // Subagents share the parent conversation's Live Activity and never spawn separate cards.
        guard settings.enableLiveActivities, !cascadeId.isEmpty, parentConversationId == nil else { return }
        
        let isAgentBusy = self.isRunning || self.isAwaitingResponse
        // Standing daemons (IsDaemon=true) never finish on their own; keep them out of the Live Activity
        // so it can end once the turn completes.
        let blockingTasks = self.runningTasks.blockingTasks
        let hasRunningTasks = !blockingTasks.isEmpty
        let activeProceed = self.canProceed && !self.proceedDismissed && !activityManager.isProceedDismissed(cascadeId: cascadeId, stepCount: self.stepCount)
        let hasPendingAction = activeProceed || self.pendingInteraction != nil
        let shouldBeActive = isAgentBusy || hasRunningTasks || hasPendingAction
        
        if shouldBeActive {
            let primaryTask = blockingTasks.first
            let taskTitle: String? = primaryTask.map { task in
                task.toolSummary ?? task.toolAction ?? ToolLocalization.localizedName(for: task.toolName)
            }
            let taskCommand = primaryTask?.commandLine
            
            let status: String
            if hasPendingAction {
                status = "WAITING_APPROVAL"
            } else if hasRunningTasks && !isAgentBusy {
                status = "TASK_RUNNING"
            } else {
                status = "RUNNING"
            }
            
            let pendingStepIndex: Int? = self.pendingInteraction?.stepIndex ?? (activeProceed ? self.stepCount : nil)
            let pendingActionKind: String? = self.pendingInteraction?.type ?? (activeProceed ? "proceed" : nil)

            var actionText = ""
            if let interaction = self.pendingInteraction {
                let target = interaction.target?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
                let title = interaction.title.trimmingCharacters(in: .whitespacesAndNewlines)
                let summary = !target.isEmpty ? target : title
                actionText = summary.isEmpty ? String(localized: "等待用户审批操作") : String(localized: "待审批: \(summary)")
            } else if activeProceed {
                actionText = String(localized: "方案待确认，可点击 Proceed")
            } else if let title = taskTitle, !title.isEmpty {
                actionText = title
            } else if let planOrFocus = liveActivityPlanOrFocusSummary(), !planOrFocus.isEmpty {
                actionText = planOrFocus
            } else if let lastMsg = self.messages.last,
                      let resolvedAction = liveActivityMessageActionSummary(for: lastMsg, isAgentBusy: isAgentBusy),
                      !resolvedAction.isEmpty {
                actionText = resolvedAction
            } else if isAgentBusy {
                actionText = String(localized: "Agent 正在执行...")
            } else {
                actionText = String(localized: "任务运行中...")
            }
            
            let taskSnapshots: [AgentTaskSnapshot] = blockingTasks.prefix(3).map { task in
                let title = task.toolSummary ?? task.toolAction ?? ToolLocalization.localizedName(for: task.toolName)
                let cmd = task.commandLine.trimmingCharacters(in: .whitespacesAndNewlines)
                return AgentTaskSnapshot(
                    id: task.id,
                    title: title,
                    command: cmd.isEmpty ? nil : cmd,
                    isWaiting: false
                )
            }
            
            if activityManager.hasActiveActivity(for: cascadeId) {
                activityManager.updateActivity(
                    cascadeId: cascadeId,
                    title: currentTitle,
                    status: status,
                    stepCount: self.stepCount,
                    latestAction: actionText,
                    runningTaskCount: blockingTasks.count,
                    runningTasks: taskSnapshots,
                    activeTaskTitle: taskTitle,
                    activeTaskCommand: taskCommand,
                    hasPendingAction: hasPendingAction,
                    pendingStepIndex: pendingStepIndex,
                    pendingActionKind: pendingActionKind
                )
            } else {
                let knownMod = activityManager.knownLastModified(for: cascadeId)
                let dismissedAtState = !self.isAwaitingResponse
                    && activityManager.isDismissedForCurrentState(
                        cascadeId: cascadeId,
                        stepCount: self.stepCount,
                        lastModified: knownMod
                    )
                let isStalePassiveAction = !isAgentBusy && !hasRunningTasks
                    && (knownMod.map { Date().timeIntervalSince($0) > ActivityManager.autoStartNeedsActionMaxAge } ?? false)
                guard !dismissedAtState, !isStalePassiveAction else { return }
                activityManager.startActivity(
                    title: currentTitle,
                    cascadeId: cascadeId,
                    status: status,
                    stepCount: self.stepCount,
                    latestAction: actionText,
                    runningTaskCount: blockingTasks.count,
                    runningTasks: taskSnapshots,
                    activeTaskTitle: taskTitle,
                    activeTaskCommand: taskCommand,
                    hasPendingAction: hasPendingAction,
                    pendingStepIndex: pendingStepIndex,
                    pendingActionKind: pendingActionKind
                )
            }
        } else {
            if activityManager.hasActiveActivity(for: cascadeId) {
                let finalStatus = self.hasErrorState ? "FAILED" : "COMPLETED"
                activityManager.completeActivity(
                    for: cascadeId,
                    finalStatus: finalStatus,
                    stepCount: self.stepCount,
                    title: currentTitle
                )
            }
        }
    }
    
    @MainActor
    private func liveActivityMessageActionSummary(for message: ChatMessage, isAgentBusy: Bool) -> String? {
        switch message.sender {
        case .toolBatch(let count, let tools):
            if let focus = message.focusText?.trimmingCharacters(in: .whitespacesAndNewlines), !focus.isEmpty {
                return focus.count > 500 ? String(focus.prefix(500)) : focus
            }
            let effectiveCount = max(message.toolDetails?.count ?? 0, max(count, tools.count))
            if effectiveCount > 0 {
                return String(localized: "已思考并执行 \(effectiveCount) 项操作", locale: AppUILanguage.westernDigitLocale)
            }
            let bestDuration = message.thinkingBlocks?.last(where: { !($0.duration ?? "").isEmpty })?.duration ?? message.thinkingDuration
            if isAgentBusy && message.thinkingBlocks?.last?.status == "running" {
                return DesktopToolSummaryFormatter.thinkingTitle(duration: nil, isRunning: true)
            }
            if let shortDur = DesktopToolSummaryFormatter.shortThinkingDuration(bestDuration) {
                return String(localized: "已深度思考 · \(shortDur)")
            }
            let hasThinking = !(message.thinking?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ?? true)
                || !(message.thinkingBlocks?.isEmpty ?? true)
            if hasThinking {
                return String(localized: "已深度思考")
            }
            return nil
        case .workflow:
            if let desc = message.workflow?.description?.trimmingCharacters(in: .whitespacesAndNewlines), !desc.isEmpty {
                return desc.count > 500 ? String(desc.prefix(500)) : desc
            }
            return nil
        case .stepPlan:
            if let plan = message.stepPlan, !plan.items.isEmpty {
                let prefix = plan.totalCount > 0 ? "\(plan.doneCount)/\(plan.totalCount)" : ""
                if let current = plan.items.first(where: { $0.status == "in_progress" })?.title.trimmingCharacters(in: .whitespacesAndNewlines),
                   !current.isEmpty {
                    return prefix.isEmpty ? current : "\(prefix) · \(current)"
                }
                return prefix.isEmpty ? nil : prefix
            }
            return nil
        case .subagent:
            let role = message.subagent?.role?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            let typeName = message.subagent?.typeName?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            let label = !role.isEmpty ? role : typeName
            guard !label.isEmpty else { return nil }
            return label.count > 500 ? String(label.prefix(500)) : label
        case .answeredQuestion:
            return nil
        case .user, .agent, .error:
            let trimmed = message.content.trimmingCharacters(in: .whitespacesAndNewlines)
            guard !trimmed.isEmpty else { return nil }
            return trimmed.count > 500 ? String(trimmed.prefix(500)) : trimmed
        }
    }

    @MainActor
    private func liveActivityPlanOrFocusSummary() -> String? {
        let focus = activeFocus?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        if let plan = activePlan, !plan.items.isEmpty {
            let prefix = plan.totalCount > 0 ? "\(plan.doneCount)/\(plan.totalCount)" : ""
            if !focus.isEmpty {
                return prefix.isEmpty ? focus : "\(prefix) · \(focus)"
            }
            if let current = plan.items.first(where: { $0.status == "in_progress" })?.title.trimmingCharacters(in: .whitespacesAndNewlines),
               !current.isEmpty {
                return prefix.isEmpty ? current : "\(prefix) · \(current)"
            }
        }
        return focus.isEmpty ? nil : focus
    }

    @MainActor
    func endBackgroundGraceTask() {
        backgroundDisconnectTask?.cancel()
        backgroundDisconnectTask = nil
        var idToEnd = backgroundTaskId
        backgroundTaskId = .invalid
        if let box = activeBackgroundTaskBox {
            activeBackgroundTaskBox = nil
            let boxedId = box.withLock { current -> UIBackgroundTaskIdentifier in
                let prev = current
                current = .invalid
                return prev
            }
            idToEnd = boxedId
        }
        if idToEnd != .invalid {
            UIApplication.shared.endBackgroundTask(idToEnd)
        }
    }

    @MainActor
    public func disconnectStream() {
        endBackgroundGraceTask()
        cancelActiveLoadMessages()
        postTurnRefreshTask?.cancel()
        postTurnRefreshTask = nil
        activeDocumentDownloadID = nil
        documentDownloadTask?.cancel()
        documentDownloadTask = nil
        if isDownloadingDocument {
            isDownloadingDocument = false
        }
        streamFrameFence.reset()
        streamClient.disconnect(intentional: true)
        stopPollingFallback()
    }
    
    @MainActor
    public func stopPolling() {
        disconnectStream()
    }
    
    func startPollingFallback() {
        guard pollTask == nil else { return }
        pollTask = Task { [weak self] in
            var idleTicks = 0
            while !Task.isCancelled {
                guard let self else { break }
                if self.streamClient.status == .connected && !DemoGateway.isEnabled {
                    self.pollTask = nil
                    break
                }
                let isBusy = self.isRunning || self.isAwaitingResponse || !self.runningTasks.blockingTasks.isEmpty
                let intervalSec: UInt64
                if isBusy {
                    idleTicks = 0
                    intervalSec = 3
                } else {
                    idleTicks += 1
                    switch idleTicks {
                    case 1...2: intervalSec = 6
                    case 3...5: intervalSec = 15
                    case 6...10: intervalSec = 30
                    default: intervalSec = 60
                    }
                }
                try? await Task.sleep(nanoseconds: intervalSec * 1_000_000_000)
                guard !Task.isCancelled else { break }
                if self.streamClient.status == .connected && !DemoGateway.isEnabled {
                    self.pollTask = nil
                    break
                }
                await self.loadMessages(isBackgroundPoll: true)
            }
        }
    }
    
    func stopPollingFallback() {
        pollTask?.cancel()
        pollTask = nil
    }
    
}
