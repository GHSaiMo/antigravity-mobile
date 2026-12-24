import Foundation

/// Self-contained offline Demo Mode data for Apple Watch App Review (Guideline 2.1) and previews.
/// Uses platform-neutral host labels (`直连主机` / `开发主机`) matching Mac, Windows, and Linux gateways.
nonisolated public enum WatchDemoData {
    public static func detail(for cascadeId: String) -> WatchConversationDetail {
        switch cascadeId {
        case "demo-highrisk-1":
            return WatchConversationDetail(
                cascadeId: cascadeId,
                title: WatchL10n.tr("发布 v1.4.2 流水线"),
                status: "WAITING_APPROVAL",
                stepCount: 18,
                elapsedText: "04:12",
                latestAgentText: WatchL10n.tr("强制推送分支到远端发布分支，请确认后执行。"),
                pendingInteraction: WatchPendingInteraction(
                    trajectoryId: "demo-traj-hr",
                    stepIndex: 18,
                    type: "run_command",
                    title: WatchL10n.tr("强制推送分支"),
                    commandOrTarget: "git push --force origin release/v1.4",
                    riskLevel: "high",
                    defaultOptionId: "1",
                    options: [
                        WatchInteractionOption(id: "1", label: WatchL10n.tr("允许本次"), scope: 1, isDeny: false),
                        WatchInteractionOption(id: "5", label: WatchL10n.tr("拒绝"), scope: 1, isDeny: true)
                    ],
                    target: "git push --force origin release/v1.4",
                    isSingleQuestion: false
                ),
                canProceed: false,
                proceedArtifactUri: nil,
                activeModel: "gemini-4-neon",
                cascadeConfigRaw: nil,
                recentSteps: [
                    WatchStepItem(id: "hr-1", kind: "done", text: WatchL10n.tr("已校验构建产物哈希")),
                    WatchStepItem(id: "hr-2", kind: "running", text: "git push --force origin release/v1.4")
                ],
                recentMessages: [
                    WatchChatMessage(id: "hr-m1", role: "agent", text: WatchL10n.tr("强制推送分支到远端发布分支，请确认后执行。"))
                ]
            )
        case "demo-std-1":
            return WatchConversationDetail(
                cascadeId: cascadeId,
                title: WatchL10n.tr("核心协议回归测试"),
                status: "WAITING_APPROVAL",
                stepCount: 14,
                elapsedText: "02:08",
                latestAgentText: WatchL10n.tr("需要运行端到端加密与代理测试。"),
                pendingInteraction: WatchPendingInteraction(
                    trajectoryId: "demo-traj-std",
                    stepIndex: 14,
                    type: "run_command",
                    title: WatchL10n.tr("运行终端命令"),
                    commandOrTarget: "go test ./internal/e2ee ./internal/proxy",
                    riskLevel: "low",
                    defaultOptionId: "1",
                    options: [
                        WatchInteractionOption(id: "1", label: WatchL10n.tr("允许本次"), scope: 1, isDeny: false),
                        WatchInteractionOption(id: "5", label: WatchL10n.tr("拒绝"), scope: 1, isDeny: true)
                    ],
                    target: "go test ./internal/e2ee ./internal/proxy",
                    isSingleQuestion: false
                ),
                canProceed: false,
                proceedArtifactUri: nil,
                activeModel: "gemini-4-neon",
                cascadeConfigRaw: nil,
                recentSteps: [
                    WatchStepItem(id: "s-1", kind: "done", text: WatchL10n.tr("已更新测试夹具")),
                    WatchStepItem(id: "s-2", kind: "running", text: "go test ./internal/e2ee ./internal/proxy")
                ],
                recentMessages: [
                    WatchChatMessage(id: "s-m1", role: "user", text: WatchL10n.tr("帮我检查最近 5 个提交有没有改动 E2EE 握手逻辑")),
                    WatchChatMessage(id: "s-m2", role: "agent", text: WatchL10n.tr("需要运行端到端加密与代理测试。"))
                ]
            )
        case "demo-done-1":
            return WatchConversationDetail(
                cascadeId: cascadeId,
                title: WatchL10n.tr("发布说明自动整理"),
                status: "COMPLETED",
                stepCount: 9,
                elapsedText: "01:45",
                latestAgentText: WatchL10n.tr("测试全绿，是否生成双语发布说明？"),
                pendingInteraction: nil,
                canProceed: false,
                proceedArtifactUri: nil,
                activeModel: "gemini-4-neon",
                cascadeConfigRaw: nil,
                recentSteps: [
                    WatchStepItem(id: "d-1", kind: "done", text: WatchL10n.tr("已通过全部单元测试")),
                    WatchStepItem(id: "d-2", kind: "done", text: WatchL10n.tr("已整理变更清单"))
                ],
                recentMessages: [
                    WatchChatMessage(id: "d-m1", role: "user", text: WatchL10n.tr("帮我检查最近 5 个提交有没有改动 E2EE 握手逻辑")),
                    WatchChatMessage(id: "d-m2", role: "agent", text: WatchL10n.tr("测试全绿，是否生成双语发布说明？"))
                ]
            )
        default:
            return WatchConversationDetail(
                cascadeId: cascadeId,
                title: WatchL10n.tr("重构 E2EE"),
                status: "RUNNING",
                stepCount: 14,
                elapsedText: "02:36",
                latestAgentText: WatchL10n.tr("正在执行竞态检查与客户端校验..."),
                pendingInteraction: nil,
                canProceed: false,
                proceedArtifactUri: nil,
                activeModel: "gemini-4-neon",
                cascadeConfigRaw: nil,
                recentSteps: [
                    WatchStepItem(id: "r-1", kind: "done", text: WatchL10n.tr("已更新 handshake.go")),
                    WatchStepItem(id: "r-2", kind: "running", text: "go test -race ./internal/..."),
                    WatchStepItem(id: "r-3", kind: "queued", text: WatchL10n.tr("排队：构建 iOS 校验"))
                ],
                recentMessages: [
                    WatchChatMessage(id: "r-m1", role: "user", text: WatchL10n.tr("帮我检查最近 5 个提交有没有改动 E2EE 握手逻辑")),
                    WatchChatMessage(id: "r-m2", role: "agent", text: WatchL10n.tr("正在执行竞态检查与客户端校验..."))
                ]
            )
        }
    }

    public static var workspaces: [WatchWorkspaceItem] {
        [
            WatchWorkspaceItem(id: "file:///workspace/antigravity", name: "antigravity", uri: "file:///workspace/antigravity", hostName: WatchL10n.tr("开发主机")),
            WatchWorkspaceItem(id: "file:///workspace/backend-gateway", name: "backend-gateway", uri: "file:///workspace/backend-gateway", hostName: WatchL10n.tr("开发主机"))
        ]
    }

    public static var presetQuickReplies: [String] {
        [
            WatchL10n.tr("继续下一步，默认执行"),
            WatchL10n.tr("展开详细说明"),
            WatchL10n.tr("先停这里，回电脑再看")
        ]
    }
}
