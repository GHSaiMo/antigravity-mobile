import Foundation

/// Self-contained offline Demo Mode data for Apple Watch App Review (Guideline 2.1) and previews.
/// Uses platform-neutral host labels (`直连主机` / `开发主机`) matching Mac, Windows, and Linux gateways.
nonisolated public enum WatchDemoData {
    public static func detail(for cascadeId: String) -> WatchConversationDetail {
        switch cascadeId {
        case "demo-highrisk-1":
            return WatchConversationDetail(
                cascadeId: cascadeId,
                title: String(localized: "发布 v1.4.2 流水线"),
                status: "WAITING_APPROVAL",
                stepCount: 18,
                elapsedText: "04:12",
                latestAgentText: String(localized: "强制推送分支到远端发布分支，请确认后执行。"),
                pendingInteraction: WatchPendingInteraction(
                    trajectoryId: "demo-traj-hr",
                    stepIndex: 18,
                    type: "run_command",
                    title: String(localized: "强制推送分支"),
                    commandOrTarget: "git push --force origin release/v1.4",
                    riskLevel: "high",
                    defaultOptionId: "1",
                    options: [
                        WatchInteractionOption(id: "1", label: String(localized: "允许本次"), scope: 1, isDeny: false),
                        WatchInteractionOption(id: "5", label: String(localized: "拒绝"), scope: 1, isDeny: true)
                    ],
                    target: "git push --force origin release/v1.4",
                    isSingleQuestion: false
                ),
                canProceed: false,
                proceedArtifactUri: nil,
                activeModel: "gemini-4-neon",
                cascadeConfigRaw: nil,
                recentSteps: [
                    WatchStepItem(id: "hr-1", kind: "done", text: String(localized: "已校验构建产物哈希")),
                    WatchStepItem(id: "hr-2", kind: "running", text: "git push --force origin release/v1.4")
                ]
            )
        case "demo-std-1":
            return WatchConversationDetail(
                cascadeId: cascadeId,
                title: String(localized: "核心协议回归测试"),
                status: "WAITING_APPROVAL",
                stepCount: 14,
                elapsedText: "02:08",
                latestAgentText: String(localized: "需要运行端到端加密与代理测试。"),
                pendingInteraction: WatchPendingInteraction(
                    trajectoryId: "demo-traj-std",
                    stepIndex: 14,
                    type: "run_command",
                    title: String(localized: "运行终端命令"),
                    commandOrTarget: "go test ./internal/e2ee ./internal/proxy",
                    riskLevel: "low",
                    defaultOptionId: "1",
                    options: [
                        WatchInteractionOption(id: "1", label: String(localized: "允许本次"), scope: 1, isDeny: false),
                        WatchInteractionOption(id: "5", label: String(localized: "拒绝"), scope: 1, isDeny: true)
                    ],
                    target: "go test ./internal/e2ee ./internal/proxy",
                    isSingleQuestion: false
                ),
                canProceed: false,
                proceedArtifactUri: nil,
                activeModel: "gemini-4-neon",
                cascadeConfigRaw: nil,
                recentSteps: [
                    WatchStepItem(id: "s-1", kind: "done", text: String(localized: "已更新测试夹具")),
                    WatchStepItem(id: "s-2", kind: "running", text: "go test ./internal/e2ee ./internal/proxy")
                ]
            )
        case "demo-done-1":
            return WatchConversationDetail(
                cascadeId: cascadeId,
                title: String(localized: "发布说明自动整理"),
                status: "COMPLETED",
                stepCount: 9,
                elapsedText: "01:45",
                latestAgentText: String(localized: "测试全绿，是否生成双语发布说明？"),
                pendingInteraction: nil,
                canProceed: false,
                proceedArtifactUri: nil,
                activeModel: "gemini-4-neon",
                cascadeConfigRaw: nil,
                recentSteps: [
                    WatchStepItem(id: "d-1", kind: "done", text: String(localized: "已通过全部单元测试")),
                    WatchStepItem(id: "d-2", kind: "done", text: String(localized: "已整理变更清单"))
                ]
            )
        default:
            return WatchConversationDetail(
                cascadeId: cascadeId,
                title: String(localized: "重构 E2EE"),
                status: "RUNNING",
                stepCount: 14,
                elapsedText: "02:36",
                latestAgentText: String(localized: "正在执行竞态检查与客户端校验..."),
                pendingInteraction: nil,
                canProceed: false,
                proceedArtifactUri: nil,
                activeModel: "gemini-4-neon",
                cascadeConfigRaw: nil,
                recentSteps: [
                    WatchStepItem(id: "r-1", kind: "done", text: String(localized: "已更新 handshake.go")),
                    WatchStepItem(id: "r-2", kind: "running", text: "go test -race ./internal/..."),
                    WatchStepItem(id: "r-3", kind: "queued", text: String(localized: "排队：构建 iOS 校验"))
                ]
            )
        }
    }

    public static let workspaces: [WatchWorkspaceItem] = [
        WatchWorkspaceItem(id: "file:///workspace/antigravity", name: "antigravity", uri: "file:///workspace/antigravity", hostName: String(localized: "开发主机")),
        WatchWorkspaceItem(id: "file:///workspace/backend-gateway", name: "backend-gateway", uri: "file:///workspace/backend-gateway", hostName: String(localized: "开发主机"))
    ]

    public static let presetQuickReplies: [String] = [
        String(localized: "继续下一步，默认执行"),
        String(localized: "再跑一次 Linux 容器验证"),
        String(localized: "先停这里，回电脑再看")
    ]
}
