import Foundation

public nonisolated enum APIError: LocalizedError, Sendable {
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

public nonisolated struct EmptyResponse: Codable, Sendable {
    public init() {}
}

public nonisolated struct EmptyRequest: Codable, Sendable {
    public init() {}
}

public nonisolated struct FileContentResponse: Codable, Sendable {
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

public nonisolated struct GatewayStatusResponse: Codable, Sendable {
    public let status: String
    public let os: String?
    public let platform: String?
    public let gatewayId: String?
    public let gatewayName: String?
    public let gatewayVersion: String?
    public let gatewayArch: String?
    public let upstream: UpstreamInfo?
    public let upstreamReason: String?
    public let canLaunchUpstream: Bool?
    public let launchTarget: String?
    public let launchState: String?
    public let canStopUpstream: Bool?
    public let stopTarget: String?
    public let stopState: String?
    public var usedInterface: String?
    public var connectionDescription: String?
    public var unifiedCursor: UnifiedCursorInfo?
    
    enum CodingKeys: String, CodingKey {
        case status
        case os
        case platform
        case gatewayId = "gateway_id"
        case gatewayName = "gateway_name"
        case gatewayVersion = "gateway_version"
        case gatewayArch = "gateway_arch"
        case upstream
        case upstreamReason = "upstream_reason"
        case canLaunchUpstream = "can_launch_upstream"
        case launchTarget = "launch_target"
        case launchState = "launch_state"
        case canStopUpstream = "can_stop_upstream"
        case stopTarget = "stop_target"
        case stopState = "stop_state"
        case usedInterface
        case connectionDescription
        case unifiedCursor = "unified_cursor"
    }
    
    public nonisolated struct UpstreamInfo: Codable, Sendable {
        public let pid: Int?
        public let port: Int?
        public let is_healthy: Bool?
    }
    
    public nonisolated struct UnifiedCursorInfo: Codable, Sendable {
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

public nonisolated struct UpstreamLaunchResponse: Codable, Sendable {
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

public nonisolated struct UpstreamStopResponse: Codable, Sendable {
    public let ok: Bool
    public let status: String?
    public let target: String?
    public let code: String?
    public let error: String?
    public let message: String?
    public let activeTaskCount: Int?

    enum CodingKeys: String, CodingKey {
        case ok
        case status
        case target
        case code
        case error
        case message
        case activeTaskCount = "active_task_count"
    }
}

public nonisolated struct PaginatedMessagesResponse: Codable, Sendable {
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
    public let errorDismissed: Bool?
    public let interactionDismissed: Bool?
    public let attentionRev: Int64?
    public let proceedArtifactUri: String?
    public let pendingInteraction: PendingInteraction?
    public let queuedMessages: [QueuedMessageItem]?
    public let scheduledMessages: [ScheduledPromptItem]?
    public let queueMode: String?
    public let managedQueueEnabled: Bool?
    public let deliveryStrategy: String?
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
    public let ciRuns: [CIRunItem]?
    
    public nonisolated struct GatewayMessageItem: Codable, Sendable {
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
        /// type == "user" 时引用的原生文本片段列表 (`ContextScopeItem.textBlock`)。
        public let quotes: [QuotedTextItem]?
        /// 客户端发送时生成的幂等标识（Antigravity 2.30+）。
        public let clientMessageId: String?
        public let errorKind: String?
        public let isOverflow: Bool?
        public let isScheduledTask: Bool?
        public let voiceChat: VoiceChatItem?
        /// delta=2 append-only streaming fields (UTF-16 code unit base length + appended suffix).
        public let textAppend: String?
        public let textBaseLen: Int?
        public let thinkingAppend: String?
        public let thinkingBaseLen: Int?

        enum CodingKeys: String, CodingKey {
            case id, type, text, thinking, thinkingDuration, thinkingBlocks
            case focusText, startedAt, toolCount, toolNames, toolDetails
            case media, imageUrls, artifacts, stepIndex, attemptCount, maxAttempts
            case model, modelName, timestamp, completedAt, durationMs
            case subagent, workflow, stepPlan, answeredQuestion, slashCommands, quotes
            case clientMessageId, errorKind, isOverflow, isScheduledTask, voiceChat
            case textAppend, textBaseLen, thinkingAppend, thinkingBaseLen
        }

        public init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: CodingKeys.self)
            self.id = try c.decode(String.self, forKey: .id)
            self.type = try c.decode(String.self, forKey: .type)
            // delta=2 frames omit `text` when `textAppend` + `textBaseLen` carry the suffix.
            self.text = try c.decodeIfPresent(String.self, forKey: .text) ?? ""
            self.thinking = try c.decodeIfPresent(String.self, forKey: .thinking)
            self.thinkingDuration = try c.decodeIfPresent(String.self, forKey: .thinkingDuration)
            self.thinkingBlocks = try c.decodeIfPresent([ThinkingBlockItem].self, forKey: .thinkingBlocks)
            self.focusText = try c.decodeIfPresent(String.self, forKey: .focusText)
            self.startedAt = try c.decodeIfPresent(String.self, forKey: .startedAt)
            self.toolCount = try c.decodeIfPresent(Int.self, forKey: .toolCount)
            self.toolNames = try c.decodeIfPresent([String].self, forKey: .toolNames)
            self.toolDetails = try c.decodeIfPresent([ToolDetailItem].self, forKey: .toolDetails)
            self.media = try c.decodeIfPresent([String].self, forKey: .media)
            self.imageUrls = try c.decodeIfPresent([String].self, forKey: .imageUrls)
            self.artifacts = try c.decodeIfPresent([ArtifactItem].self, forKey: .artifacts)
            self.stepIndex = try c.decodeIfPresent(Int.self, forKey: .stepIndex)
            self.attemptCount = try c.decodeIfPresent(Int.self, forKey: .attemptCount)
            self.maxAttempts = try c.decodeIfPresent(Int.self, forKey: .maxAttempts)
            self.model = try c.decodeIfPresent(String.self, forKey: .model)
            self.modelName = try c.decodeIfPresent(String.self, forKey: .modelName)
            self.timestamp = try c.decodeIfPresent(String.self, forKey: .timestamp)
            self.completedAt = try c.decodeIfPresent(String.self, forKey: .completedAt)
            self.durationMs = try c.decodeIfPresent(Int64.self, forKey: .durationMs)
            self.subagent = try c.decodeIfPresent(SubagentItem.self, forKey: .subagent)
            self.workflow = try c.decodeIfPresent(WorkflowItem.self, forKey: .workflow)
            self.stepPlan = try c.decodeIfPresent(StepPlanItem.self, forKey: .stepPlan)
            self.answeredQuestion = try c.decodeIfPresent(AnsweredQuestionItem.self, forKey: .answeredQuestion)
            self.slashCommands = try c.decodeIfPresent([SlashCommandMention].self, forKey: .slashCommands)
            self.quotes = try c.decodeIfPresent([QuotedTextItem].self, forKey: .quotes)
            self.clientMessageId = try c.decodeIfPresent(String.self, forKey: .clientMessageId)
            self.errorKind = try c.decodeIfPresent(String.self, forKey: .errorKind)
            self.isOverflow = try c.decodeIfPresent(Bool.self, forKey: .isOverflow)
            self.isScheduledTask = try c.decodeIfPresent(Bool.self, forKey: .isScheduledTask)
            self.voiceChat = try c.decodeIfPresent(VoiceChatItem.self, forKey: .voiceChat)
            self.textAppend = try c.decodeIfPresent(String.self, forKey: .textAppend)
            self.textBaseLen = try c.decodeIfPresent(Int.self, forKey: .textBaseLen)
            self.thinkingAppend = try c.decodeIfPresent(String.self, forKey: .thinkingAppend)
            self.thinkingBaseLen = try c.decodeIfPresent(Int.self, forKey: .thinkingBaseLen)
        }

        public init(
            id: String,
            type: String,
            text: String,
            thinking: String? = nil,
            thinkingDuration: String? = nil,
            thinkingBlocks: [ThinkingBlockItem]? = nil,
            focusText: String? = nil,
            startedAt: String? = nil,
            toolCount: Int? = nil,
            toolNames: [String]? = nil,
            toolDetails: [ToolDetailItem]? = nil,
            media: [String]? = nil,
            imageUrls: [String]? = nil,
            artifacts: [ArtifactItem]? = nil,
            stepIndex: Int? = nil,
            attemptCount: Int? = nil,
            maxAttempts: Int? = nil,
            model: String? = nil,
            modelName: String? = nil,
            timestamp: String? = nil,
            completedAt: String? = nil,
            durationMs: Int64? = nil,
            subagent: SubagentItem? = nil,
            workflow: WorkflowItem? = nil,
            stepPlan: StepPlanItem? = nil,
            answeredQuestion: AnsweredQuestionItem? = nil,
            slashCommands: [SlashCommandMention]? = nil,
            quotes: [QuotedTextItem]? = nil,
            clientMessageId: String? = nil,
            errorKind: String? = nil,
            isOverflow: Bool? = nil,
            isScheduledTask: Bool? = nil,
            voiceChat: VoiceChatItem? = nil,
            textAppend: String? = nil,
            textBaseLen: Int? = nil,
            thinkingAppend: String? = nil,
            thinkingBaseLen: Int? = nil
        ) {
            self.id = id
            self.type = type
            self.text = text
            self.thinking = thinking
            self.thinkingDuration = thinkingDuration
            self.thinkingBlocks = thinkingBlocks
            self.focusText = focusText
            self.startedAt = startedAt
            self.toolCount = toolCount
            self.toolNames = toolNames
            self.toolDetails = toolDetails
            self.media = media
            self.imageUrls = imageUrls
            self.artifacts = artifacts
            self.stepIndex = stepIndex
            self.attemptCount = attemptCount
            self.maxAttempts = maxAttempts
            self.model = model
            self.modelName = modelName
            self.timestamp = timestamp
            self.completedAt = completedAt
            self.durationMs = durationMs
            self.subagent = subagent
            self.workflow = workflow
            self.stepPlan = stepPlan
            self.answeredQuestion = answeredQuestion
            self.slashCommands = slashCommands
            self.quotes = quotes
            self.clientMessageId = clientMessageId
            self.errorKind = errorKind
            self.isOverflow = isOverflow
            self.isScheduledTask = isScheduledTask
            self.voiceChat = voiceChat
            self.textAppend = textAppend
            self.textBaseLen = textBaseLen
            self.thinkingAppend = thinkingAppend
            self.thinkingBaseLen = thinkingBaseLen
        }

        /// Reconstructs a full message item from a `delta=2` append-only delta against `existing`.
        /// Returns `nil` if the UTF-16 base length does not match (signaling the caller to resync).
        public func mergingDeltaAppend(onto existing: GatewayMessageItem?) -> GatewayMessageItem? {
            let hasTextAppend = (textAppend != nil || textBaseLen != nil)
            let hasThinkingAppend = (thinkingAppend != nil || thinkingBaseLen != nil)
            guard hasTextAppend || hasThinkingAppend else {
                return self
            }
            guard let prev = existing else {
                return nil
            }
            let mergedText: String
            if hasTextAppend {
                guard let append = textAppend,
                      let baseLen = textBaseLen,
                      text.isEmpty,
                      prev.text.utf16.count == baseLen else {
                    return nil
                }
                mergedText = prev.text + append
            } else {
                mergedText = text
            }
            let mergedThinking: String?
            if hasThinkingAppend {
                let prevThinking = prev.thinking ?? ""
                guard let append = thinkingAppend,
                      let baseLen = thinkingBaseLen,
                      (thinking == nil || thinking?.isEmpty == true),
                      prevThinking.utf16.count == baseLen else {
                    return nil
                }
                mergedThinking = prevThinking + append
            } else {
                mergedThinking = thinking
            }
            return GatewayMessageItem(
                id: id,
                type: type,
                text: mergedText,
                thinking: mergedThinking,
                thinkingDuration: thinkingDuration ?? prev.thinkingDuration,
                thinkingBlocks: thinkingBlocks ?? prev.thinkingBlocks,
                focusText: focusText ?? prev.focusText,
                startedAt: startedAt ?? prev.startedAt,
                toolCount: toolCount ?? prev.toolCount,
                toolNames: toolNames ?? prev.toolNames,
                toolDetails: toolDetails ?? prev.toolDetails,
                media: media ?? prev.media,
                imageUrls: imageUrls ?? prev.imageUrls,
                artifacts: artifacts ?? prev.artifacts,
                stepIndex: stepIndex ?? prev.stepIndex,
                attemptCount: attemptCount ?? prev.attemptCount,
                maxAttempts: maxAttempts ?? prev.maxAttempts,
                model: model ?? prev.model,
                modelName: modelName ?? prev.modelName,
                timestamp: timestamp ?? prev.timestamp,
                completedAt: completedAt ?? prev.completedAt,
                durationMs: durationMs ?? prev.durationMs,
                subagent: subagent ?? prev.subagent,
                workflow: workflow ?? prev.workflow,
                stepPlan: stepPlan ?? prev.stepPlan,
                answeredQuestion: answeredQuestion ?? prev.answeredQuestion,
                slashCommands: slashCommands ?? prev.slashCommands,
                quotes: quotes ?? prev.quotes,
                clientMessageId: clientMessageId ?? prev.clientMessageId,
                errorKind: errorKind ?? prev.errorKind,
                isOverflow: isOverflow ?? prev.isOverflow,
                isScheduledTask: isScheduledTask ?? prev.isScheduledTask,
                voiceChat: voiceChat ?? prev.voiceChat,
                textAppend: nil,
                textBaseLen: nil,
                thinkingAppend: nil,
                thinkingBaseLen: nil
            )
        }
    }
}

public nonisolated struct FetchMessagesResult: Sendable {
    public let status: String
    public let messages: [ChatMessage]
    public let totalSteps: Int
    public let totalTools: Int
    public let totalMessages: Int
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
    public let errorDismissed: Bool
    public let interactionDismissed: Bool
    public let attentionRev: Int64
    public let proceedArtifactUri: String?
    public let pendingInteraction: PendingInteraction?
    public let queuedMessages: [QueuedMessageItem]
    public var scheduledMessages: [ScheduledPromptItem] = []
    public let queueMode: String?
    public let managedQueueEnabled: Bool?
    public let deliveryStrategy: String?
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
    public var ciRuns: [CIRunItem]? = nil
}
