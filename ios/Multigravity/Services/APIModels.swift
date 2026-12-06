import Foundation

public enum APIError: LocalizedError, Sendable {
    case invalidURL
    case upstreamNotConnected(reason: String?, canLaunch: Bool = false, launchTarget: String? = nil)
    case serverError(statusCode: Int, message: String)
    case networkError(String)
    case decodingError(String)

    public static func upstreamUnavailableIfMatched(
        statusCode: Int,
        headers: [AnyHashable: Any],
        data: Data
    ) -> APIError? {
        guard statusCode == 503 else { return nil }
        let mgyErrorHeader = headers.first { key, _ in
            String(describing: key).caseInsensitiveCompare("X-Mgy-Error") == .orderedSame
        }.map { String(describing: $0.value).trimmingCharacters(in: .whitespacesAndNewlines).lowercased() }

        var code: String?
        var reason: String?
        var canLaunch = false
        var launchTarget: String?
        var textHint = ""
        if !data.isEmpty,
           let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any] {
            code = (obj["code"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            reason = (obj["reason"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            canLaunch = (obj["can_launch_upstream"] as? Bool) ?? false
            launchTarget = (obj["launch_target"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            let errStr = (obj["error"] as? String) ?? ""
            let msgStr = (obj["message"] as? String) ?? ""
            textHint = "\(errStr) \(msgStr)".lowercased()
        } else if !data.isEmpty {
            textHint = (String(data: data.prefix(256), encoding: .utf8) ?? "").lowercased()
        }

        let isUpstreamUnavailable =
            mgyErrorHeader == "upstream_not_connected" ||
            code == "upstream_not_connected" ||
            textHint.contains("antigravity upstream not connected") ||
            textHint.contains("language_server is not connected") ||
            textHint.contains("language_server not connected") ||
            textHint.contains("upstream not connected")
        guard isUpstreamUnavailable else { return nil }
        return .upstreamNotConnected(reason: reason, canLaunch: canLaunch, launchTarget: launchTarget)
    }

    /// True when Cloudflare edge returns HTTP 530 for a disconnected Argo Tunnel (e.g. `error code: 1033`).
    public static func isCloudflareTunnelOffline(statusCode: Int, message: String) -> Bool {
        guard statusCode == 530 else { return false }
        let lower = message.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        return lower.isEmpty ||
            lower == "http 530" ||
            lower.contains("1033") ||
            lower.contains("cloudflare") ||
            lower.contains("argo tunnel") ||
            lower.contains("tunnel")
    }
    
    public var errorDescription: String? {
        switch self {
        case .invalidURL:
            return String(localized: "无效的服务器地址，请在设置中检查")
        case .upstreamNotConnected(let reason, let canLaunch, let launchTarget):
            let desc: String
            switch reason {
            case "ls_access_denied":
                desc = String(localized: "检测到电脑端 Antigravity 权限隔离（如管理员权限启动），请以相同权限运行 mgy 或用普通权限重启 Antigravity 后重试")
            case "ls_not_ready":
                desc = String(localized: "已检测到电脑端 Antigravity，正在等待服务就绪（请确认已登录并进入主界面），请稍后重试")
            case "cli_missing_csrf":
                desc = String(localized: "检测到手动启动的 agy 缺少 --csrf_token，请改用 mgy -cli 或在 .env 中配置 MGY_AUTO_START_CLI=1")
            default:
                desc = String(localized: "电脑端 Antigravity 未打开或尚未连接，请先在电脑上启动 Antigravity 后重试")
            }
            let rawDetail = (reason?.isEmpty == false) ? "[\(reason!)] \(desc)" : desc
            ErrorDiagnostics.recordStructuredContext(
                StructuredErrorContext(
                    statusCode: 503,
                    mgyError: "upstream_not_connected",
                    upstreamReason: reason,
                    canLaunchUpstream: canLaunch,
                    launchTarget: launchTarget,
                    isNetworkError: false,
                    rawDetail: rawDetail
                ),
                forDescription: desc
            )
            return desc
        case .serverError(let code, let msg):
            if Self.isCloudflareTunnelOffline(statusCode: code, message: msg) {
                let desc = String(localized: "电脑端隧道未连接（Cloudflare 1033），请确认电脑上 mgy 正在运行并已联网，或升级 mgy 至最新版本后重试")
                ErrorDiagnostics.recordStructuredContext(
                    StructuredErrorContext(
                        statusCode: code,
                        mgyError: "cloudflare_1033",
                        upstreamReason: nil,
                        isNetworkError: false,
                        rawDetail: msg.isEmpty ? "HTTP \(code) (Cloudflare 1033)" : msg
                    ),
                    forDescription: desc
                )
                return desc
            }
            return ErrorDiagnostics.conciseServerErrorDescription(statusCode: code, rawMessage: msg)
        case .networkError(let msg):
            let desc = String(localized: "网络连接失败: \(msg)")
            ErrorDiagnostics.recordStructuredContext(
                StructuredErrorContext(
                    statusCode: nil,
                    mgyError: nil,
                    upstreamReason: nil,
                    isNetworkError: true,
                    rawDetail: msg
                ),
                forDescription: desc
            )
            return desc
        case .decodingError(let msg):
            return String(localized: "数据解析失败: \(msg)")
        }
    }
}

public struct EmptyResponse: Codable, Sendable {
    public init() {}
}

public struct EmptyRequest: Codable, Sendable {
    public init() {}
}

public struct FileContentResponse: Codable, Sendable {
    public let uri: String
    public let filename: String
    public let content: String
    public let summary: String?
    public let requestFeedback: Bool?
    public let userFacing: Bool?
    public let mcpServerName: String?
    public let mcpToolName: String?
    public let mcpToolInput: String?
    public let mcpToolResult: String?

    public init(
        uri: String,
        filename: String,
        content: String,
        summary: String? = nil,
        requestFeedback: Bool? = nil,
        userFacing: Bool? = nil,
        mcpServerName: String? = nil,
        mcpToolName: String? = nil,
        mcpToolInput: String? = nil,
        mcpToolResult: String? = nil
    ) {
        self.uri = uri
        self.filename = filename
        self.content = content
        self.summary = summary
        self.requestFeedback = requestFeedback
        self.userFacing = userFacing
        self.mcpServerName = mcpServerName
        self.mcpToolName = mcpToolName
        self.mcpToolInput = mcpToolInput
        self.mcpToolResult = mcpToolResult
    }
    
    enum CodingKeys: String, CodingKey {
        case uri
        case filename
        case content
        case summary
        case requestFeedback = "request_feedback"
        case userFacing = "user_facing"
        case mcpServerName = "mcp_server_name"
        case mcpToolName = "mcp_tool_name"
        case mcpToolInput = "mcp_tool_input"
        case mcpToolResult = "mcp_tool_result"
    }
}

public struct GatewayStatusResponse: Codable, Sendable {
    public let status: String
    public let os: String?
    public let platform: String?
    public let upstream: UpstreamInfo?
    public let upstreamReason: String?
    public let canLaunchUpstream: Bool?
    public let launchTarget: String?
    public let launchState: String?
    public var usedInterface: String?
    public var connectionDescription: String?
    public var unifiedCursor: UnifiedCursorInfo?
    
    enum CodingKeys: String, CodingKey {
        case status
        case os
        case platform
        case upstream
        case upstreamReason = "upstream_reason"
        case canLaunchUpstream = "can_launch_upstream"
        case launchTarget = "launch_target"
        case launchState = "launch_state"
        case usedInterface
        case connectionDescription
        case unifiedCursor = "unified_cursor"
    }
    
    public struct UpstreamInfo: Codable, Sendable {
        public let pid: Int?
        public let port: Int?
        public let is_healthy: Bool?
    }
    
    public struct UnifiedCursorInfo: Codable, Sendable {
        public let cascadeId: String
        public let title: String?
        public let source: String
        public let updatedAt: String?
        public let isSticky: Bool?
        public let timeSkewMs: Int64?
        
        enum CodingKeys: String, CodingKey {
            case cascadeId = "cascade_id"
            case title
            case source
            case updatedAt = "updated_at"
            case isSticky = "is_sticky"
            case timeSkewMs = "time_skew_ms"
        }
    }
}

public struct UpstreamLaunchResponse: Codable, Sendable {
    public let ok: Bool
    public let status: String?
    public let target: String?
    public let code: String?
    public let error: String?
    public let message: String?
    public let cooldownRemainingSec: Int?

    enum CodingKeys: String, CodingKey {
        case ok
        case status
        case target
        case code
        case error
        case message
        case cooldownRemainingSec = "cooldown_remaining_sec"
    }
}

public struct PaginatedMessagesResponse: Codable, Sendable {
    public let cascadeId: String
    public let title: String?
    public let status: String
    public let duration: String
    public let totalSteps: Int
    public let totalTools: Int
    public let totalMessages: Int
    public let hasMore: Bool
    public let nextOffset: Int
    public let historyEpoch: String?
    public let incremental: Bool?
    public let deltaFromOffset: Int?
    public let truncated: Bool?
    public let messages: [GatewayMessageItem]?
    public let turnOutline: [TurnOutlineItem]?
    public let cascadeConfigRaw: String?
    public let canProceed: Bool?
    public let proceedDismissed: Bool?
    public let proceedArtifactUri: String?
    public let pendingInteraction: PendingInteraction?
    public let queuedMessages: [QueuedMessageItem]?
    public let queueMode: String?
    public let managedQueueEnabled: Bool?
    public let runningTasks: [RunningTaskItem]?
    public let activeModel: String?
    public let activeModelName: String?
    public let modelDisplayName: String?
    public let desktopActiveModel: String?
    public let desktopActiveModelName: String?
    public let startedAt: String?
    public let hasError: Bool?
    public let errorMessage: String?
    public let swarm: SwarmBrief?
    public let contextMeter: ContextMeterItem?
    public let subagents: [SubagentItem]?
    public let parentConversationId: String?
    public let subagentRole: String?
    public let subagentModel: String?
    public let suggestedResponses: [String]?
    public let suggestedResponseSource: String?
    public let activeFocus: String?
    public let activeFocusStartedAt: String?
    public let activePlan: StepPlanItem?
    public let branchOrigin: SideQuestionOrigin?
    public let sideQuestions: [SideQuestionCardItem]?
    public let isScheduledTask: Bool?
    
    public struct GatewayMessageItem: Codable, Sendable {
        public let id: String
        public let type: String
        public let text: String
        public let thinking: String?
        public let thinkingDuration: String?
        public let thinkingBlocks: [ThinkingBlockItem]?
        public let focusText: String?
        public let startedAt: String?
        public let toolCount: Int?
        public let toolNames: [String]?
        public let toolDetails: [ToolDetailItem]?
        public let media: [String]?
        public let imageUrls: [String]?
        public let artifacts: [ArtifactItem]?
        public let stepIndex: Int?
        public let attemptCount: Int?
        public let maxAttempts: Int?
        /// 生成这条回复的模型 id 与展示名（仅 Agent 消息；未知时为空）。
        public let model: String?
        public let modelName: String?
        public let timestamp: String?
        public let completedAt: String?
        public let durationMs: Int64?
        /// type == "subagent" 时的子代理卡片数据（状态由网关实时补全）。
        public let subagent: SubagentItem?
        /// type == "workflow" 时的动态多智能体工作流数据 (Antigravity 2.26+)。
        public let workflow: WorkflowItem?
        /// type == "step_plan" 时的实时步骤清单卡片数据 (update_steps)。
        public let stepPlan: StepPlanItem?
        /// type == "ask_question" 时的已完成问答卡片数据。
        public let answeredQuestion: AnsweredQuestionItem?
        /// type == "user" 时引用的斜杠命令 / 技能列表。
        public let slashCommands: [SlashCommandMention]?
        /// 客户端发送时生成的幂等标识（Antigravity 2.30+）。
        public let clientMessageId: String?
        public let errorKind: String?
        public let isOverflow: Bool?
        public let isScheduledTask: Bool?
    }
}

public struct FetchMessagesResult: Sendable {
    public let status: String
    public let messages: [ChatMessage]
    public let totalSteps: Int
    public let totalTools: Int
    public let duration: String
    public let hasMore: Bool
    public let nextOffset: Int
    public let historyEpoch: String?
    public let incremental: Bool
    public let deltaFromOffset: Int
    public let truncated: Bool
    public let turnOutline: [TurnOutlineItem]?
    public let cascadeConfigRaw: String?
    public let title: String?
    public let canProceed: Bool
    public let proceedDismissed: Bool
    public let proceedArtifactUri: String?
    public let pendingInteraction: PendingInteraction?
    public let queuedMessages: [QueuedMessageItem]
    public let queueMode: String?
    public let managedQueueEnabled: Bool?
    public let runningTasks: [RunningTaskItem]
    public let activeModel: String?
    public let activeModelName: String?
    public let modelDisplayName: String?
    public let desktopActiveModel: String?
    public let desktopActiveModelName: String?
    public let startedAt: String?
    public let hasError: Bool
    public let errorMessage: String?
    public let swarm: SwarmBrief?
    public let contextMeter: ContextMeterItem?
    public let subagents: [SubagentItem]?
    public let parentConversationId: String?
    public let subagentRole: String?
    public let subagentModel: String?
    public let suggestedResponses: [String]?
    public let suggestedResponseSource: String?
    public let activeFocus: String?
    public let activeFocusStartedAt: String?
    public let activePlan: StepPlanItem?
    public let branchOrigin: SideQuestionOrigin?
    public let sideQuestions: [SideQuestionCardItem]?
    public let isScheduledTask: Bool?
}
