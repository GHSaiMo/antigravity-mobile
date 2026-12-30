import Foundation

private nonisolated struct EmptyBody: Encodable, Sendable {}

/// 网关统一错误体 {"error": "..."}。
private nonisolated struct GatewayErrorBody: Decodable, Sendable { let error: String? }

extension APIClient {
    // MARK: - 改动 diff / Git / 搜索 / 导出

    /// POST JSON 到网关的非 RPC 接口，失败时优先取网关 {"error": "..."} 里的说明。
    private func gatewayPost<Req: Encodable, Resp: Decodable>(
        path: String,
        body: Req,
        baseURL: URL,
        timeout: TimeInterval = 20,
        failurePrefix: String
    ) async throws -> Resp {
        var request = URLRequest(url: baseURL.appendingPathComponent(path))
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try JSONEncoder().encode(body)
        request.timeoutInterval = timeout

        let reqEpoch = GatewayRuntimeState.shared.epoch
        let data: Data
        let response: URLResponse
        do {
            (data, response) = try await transport.send(request: request)
        } catch {
            throw APIError.networkError(error.localizedDescription)
        }
        guard let http = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid response type")
        }
        guard (200...299).contains(http.statusCode) else {
            if http.statusCode == 401 {
                postTokenRevokedIfCurrentEpoch(reqEpoch, url: request.url, data: data, response: http)
            }
            if let upstreamErr = APIError.upstreamUnavailableIfMatched(statusCode: http.statusCode, headers: http.allHeaderFields, data: data) {
                throw upstreamErr
            }
            let parsed = ErrorDiagnostics.extractBodySummary(from: data, headers: http.allHeaderFields, statusCode: http.statusCode)
            let baseDetail = parsed.detail.isEmpty ? "HTTP \(http.statusCode)" : parsed.detail
            let combined: String
            if let mgy = parsed.mgyError, !mgy.isEmpty, !baseDetail.lowercased().contains(mgy) {
                combined = "[\(mgy)] \(baseDetail)"
            } else if !failurePrefix.isEmpty && !baseDetail.hasPrefix(failurePrefix) {
                combined = "\(failurePrefix): \(baseDetail)"
            } else {
                combined = baseDetail
            }
            throw APIError.serverError(statusCode: http.statusCode, message: combined)
        }
        do {
            return try JSONDecoder().decode(Resp.self, from: data)
        } catch {
            throw APIError.decodingError(error.localizedDescription)
        }
    }

    /// 可选模型目录（网关从 language_server 实时取，失败时返回内置兜底）。
    public func fetchModels(baseURL: URL, refresh: Bool = false) async throws -> ModelsResponse {
        var components = URLComponents(url: baseURL.appendingPathComponent("gateway/models"), resolvingAgainstBaseURL: false)
        if refresh { components?.queryItems = [URLQueryItem(name: "refresh", value: "1")] }
        guard let url = components?.url else { throw APIError.invalidURL }
        var request = URLRequest(url: url)
        request.httpMethod = "GET"
        request.timeoutInterval = 15
        let data: Data
        let response: URLResponse
        do {
            (data, response) = try await transport.send(request: request)
        } catch {
            throw APIError.networkError(error.localizedDescription)
        }
        guard let http = response as? HTTPURLResponse, (200...299).contains(http.statusCode) else {
            let code = (response as? HTTPURLResponse)?.statusCode ?? -1
            throw APIError.serverError(statusCode: code, message: String(localized: "获取模型列表失败"))
        }
        do {
            return try JSONDecoder().decode(ModelsResponse.self, from: data)
        } catch {
            throw APIError.decodingError(error.localizedDescription)
        }
    }

    /// 刷新网关的升级自检结果（GET /gateway/status 的 compat / cloud_conversations 字段）。
    /// 返回 true 表示收到 HTTP 200 且上游已连接（可进入 30s 冷却）；失败或上游未连接时返回 false 以便尽快重试。
    @MainActor
    @discardableResult
    public func refreshGatewayCompat(baseURL: URL) async -> Bool {
        let reqEpoch = GatewayRuntimeState.shared.epoch
        var request = URLRequest(url: baseURL.appendingPathComponent("gateway/status"))
        request.httpMethod = "GET"
        request.timeoutInterval = 8
        guard let (data, response) = try? await transport.send(request: request),
              let http = response as? HTTPURLResponse, (200...299).contains(http.statusCode) else { return false }
        guard GatewayRuntimeState.shared.epoch == reqEpoch else { return false }
        GatewayCompatStore.shared.update(GatewayCompat.fromStatusData(data))
        var isConnected = false
        if let json = try? JSONSerialization.jsonObject(with: data) as? [String: Any] {
            isConnected = (json["status"] as? String)?.lowercased() == "connected"
            if let activeId = GatewayProfileStore.shared.activeProfileId {
                let gwId = json["gateway_id"] as? String
                let gwName = json["gateway_name"] as? String
                let canDelegatePair = (json["can_delegate_pair"] as? Bool) ?? false
                let plat = ConnectionRoutePolicy.resolvedGatewayPlatform(
                    os: json["os"] as? String,
                    platform: json["platform"] as? String
                )
                GatewayProfileStore.shared.backfillGatewayMetadata(
                    profileId: activeId,
                    gatewayId: gwId,
                    gatewayName: gwName,
                    platform: plat,
                    canDelegatePair: canDelegatePair
                )
                AppSettings.shared.updateGatewayPlatformIfChanged(plat)
            }
        }
        return isConnected
    }

    private struct SlashCommandsRequest: Encodable {
        let cascadeId: String?
        let workspaceUri: String?
        let projectId: String?
    }

    /// 手机端 "/" 菜单（系统命令 + 技能）；携带会话或工作区作用域以便多机 Hub 精准路由至对应节点。
    public func fetchSlashCommands(
        baseURL: URL,
        cascadeId: String? = nil,
        workspaceUri: String? = nil,
        projectId: String? = nil
    ) async throws -> [SlashCommandOption] {
        let req = SlashCommandsRequest(
            cascadeId: (cascadeId?.isEmpty == false) ? cascadeId : nil,
            workspaceUri: (workspaceUri?.isEmpty == false) ? workspaceUri : nil,
            projectId: (projectId?.isEmpty == false) ? projectId : nil
        )
        let resp: SlashCommandsResponse = try await gatewayPost(
            path: "gateway/slash-commands",
            body: req,
            baseURL: baseURL,
            failurePrefix: String(localized: "获取斜杠命令失败")
        )
        return resp.commands
    }

    public func fetchCascadeChanges(
        cascadeId: String,
        fromStepIndex: Int? = nil,
        summaryOnly: Bool? = nil,
        offset: Int? = nil,
        limit: Int? = nil,
        baseURL: URL
    ) async throws -> CascadeChangesResponse {
        try await gatewayPost(
            path: "gateway/cascade/changes",
            body: CascadeChangesRequest(
                cascadeId: cascadeId,
                fromStepIndex: fromStepIndex,
                summaryOnly: summaryOnly,
                offset: offset,
                limit: limit
            ),
            baseURL: baseURL,
            timeout: 30,
            failurePrefix: String(localized: "获取本会话改动失败")
        )
    }

    public func fetchChapterTitles(cascadeId: String, ranges: [CascadeStepRange], baseURL: URL) async throws -> [CascadeChapterTitleItem] {
        let resp: CascadeChaptersResponse = try await gatewayPost(
            path: "gateway/cascade/chapters",
            body: CascadeChaptersRequest(cascadeId: cascadeId, ranges: ranges),
            baseURL: baseURL,
            timeout: 12,
            failurePrefix: String(localized: "获取章节标题失败")
        )
        return resp.chapters
    }

    public func fetchGitStatus(cascadeId: String, baseURL: URL) async throws -> GitStatusResponse {
        try await gatewayPost(
            path: "gateway/git/status",
            body: GitCascadeRequest(cascadeId: cascadeId),
            baseURL: baseURL,
            failurePrefix: String(localized: "获取 Git 状态失败")
        )
    }

    public func fetchGitStatus(workspaceUri: String, baseURL: URL) async throws -> GitStatusResponse {
        try await gatewayPost(
            path: "gateway/git/status",
            body: GitCascadeRequest(cascadeId: "", workspaceUri: workspaceUri),
            baseURL: baseURL,
            timeout: 8,
            failurePrefix: String(localized: "获取 Git 状态失败")
        )
    }

    public func gitCommit(cascadeId: String, message: String, paths: [String], push: Bool, baseURL: URL) async throws -> GitCommitResponse {
        try await gatewayPost(
            path: "gateway/git/commit",
            body: GitCommitRequest(cascadeId: cascadeId, message: message, paths: paths, push: push),
            baseURL: baseURL,
            timeout: push ? 150 : 70,
            failurePrefix: String(localized: "提交失败")
        )
    }

    public func gitPush(cascadeId: String, baseURL: URL) async throws -> GitCommitResponse {
        try await gatewayPost(
            path: "gateway/git/push",
            body: GitCascadeRequest(cascadeId: cascadeId),
            baseURL: baseURL,
            timeout: 150,
            failurePrefix: String(localized: "推送失败")
        )
    }

    /// 会话内容全文搜索（language_server SearchConversations，经网关透传）。
    public func searchConversations(query: String, baseURL: URL) async throws -> [ConversationSearchResult] {
        let resp: ConversationSearchResponse = try await rpc(
            method: "SearchConversations",
            body: ConversationSearchRequest(query: query),
            baseURL: baseURL
        )
        return resp.results
    }

    /// 导出会话为 Markdown（language_server ConvertTrajectoryToMarkdown，经网关透传）。
    public func exportConversationMarkdown(cascadeId: String, baseURL: URL) async throws -> String {
        let resp: MarkdownExportResponse = try await rpc(
            method: "ConvertTrajectoryToMarkdown",
            body: MarkdownExportRequest(conversationId: cascadeId),
            baseURL: baseURL
        )
        return resp.markdown
    }

    /// 获取当前挂载的所有 MCP 服务状态及工具清单（language_server GetMcpServerStates，经网关透传）。
    public func fetchMcpServerStates(baseURL: URL) async throws -> [McpServerState] {
        let resp: GetMcpServerStatesResponse = try await rpc(
            method: "GetMcpServerStates",
            body: EmptyRequest(),
            baseURL: baseURL
        )
        return resp.states ?? []
    }

    /// 获取当前挂载的所有技能清单（language_server GetAllSkills，经网关透传；携带 cascadeId 时自动补全工作区局部技能）。
    public func fetchAllSkills(baseURL: URL, cascadeId: String? = nil) async throws -> [SkillInfo] {
        let cleanCid = cascadeId?.trimmingCharacters(in: .whitespacesAndNewlines)
        let headers: [String: String]? = {
            guard let cid = cleanCid, !cid.isEmpty,
                  !cid.hasPrefix("local_draft_"), !cid.hasPrefix("draft_") else {
                return nil
            }
            return ["X-Mgy-Cascade-Id": cid]
        }()
        let resp: GetAllSkillsResponse = try await rpc(
            method: "GetAllSkills",
            body: EmptyRequest(),
            baseURL: baseURL,
            additionalHeaders: headers
        )
        return resp.skills ?? []
    }

    /// 获取全局所有正在运行的后台任务（language_server ListBackgroundTasks，经网关补全会话与工作区信息）。
    public func fetchGlobalBackgroundTasks(baseURL: URL) async throws -> [GlobalBackgroundTaskItem] {
        let resp: GlobalBackgroundTasksResponse = try await gatewayPost(
            path: "gateway/tasks/background",
            body: EmptyBody(),
            baseURL: baseURL,
            timeout: 10,
            failurePrefix: String(localized: "获取后台任务失败")
        )
        return resp.tasks
    }

    /// 读取后台任务日志文件的最新尾部内容（/gateway/tasks/background/log）。
    public func fetchBackgroundTaskLog(
        conversationId: String,
        taskId: String,
        logUri: String?,
        baseURL: URL
    ) async throws -> BackgroundTaskLogResponse {
        try await gatewayPost(
            path: "gateway/tasks/background/log",
            body: BackgroundTaskLogRequest(conversationId: conversationId, taskId: taskId, logUri: logUri),
            baseURL: baseURL,
            timeout: 10,
            failurePrefix: String(localized: "读取日志失败")
        )
    }

    // MARK: - Swarm 蜂群协同接口

    /// 获取当前会话关联的 Swarm 蜂群快照（/gateway/swarm?cascadeId=...），支持尾部窗口分页与增量轮询。
    public func fetchSwarmSnapshot(
        cascadeId: String,
        afterSeq: Int? = nil,
        beforeSeq: Int? = nil,
        limit: Int? = nil,
        baseURL: URL
    ) async throws -> SwarmSnapshot {
        guard let snap = try await fetchSwarmSnapshotIfModified(
            cascadeId: cascadeId,
            afterSeq: afterSeq,
            beforeSeq: beforeSeq,
            limit: limit,
            etag: nil,
            baseURL: baseURL
        ) else {
            throw APIError.serverError(statusCode: 304, message: "Not Modified")
        }
        return snap
    }

    /// 带 ETag 协商的 Swarm 快照拉取；未变更（HTTP 304）时返回 nil 以避免大蜂群冗余传输与重绘。
    public func fetchSwarmSnapshotIfModified(
        cascadeId: String,
        afterSeq: Int? = nil,
        beforeSeq: Int? = nil,
        limit: Int? = nil,
        etag: String? = nil,
        baseURL: URL
    ) async throws -> SwarmSnapshot? {
        var components = URLComponents(url: baseURL.appendingPathComponent("gateway/swarm"), resolvingAgainstBaseURL: false)
        var queryItems = [URLQueryItem(name: "cascadeId", value: cascadeId)]
        if let afterSeq, afterSeq > 0 {
            queryItems.append(URLQueryItem(name: "afterSeq", value: String(afterSeq)))
        }
        if let beforeSeq, beforeSeq > 0 {
            queryItems.append(URLQueryItem(name: "beforeSeq", value: String(beforeSeq)))
        }
        if let limit, limit > 0 {
            queryItems.append(URLQueryItem(name: "limit", value: String(limit)))
        }
        components?.queryItems = queryItems
        guard let url = components?.url else { throw APIError.invalidURL }
        var request = URLRequest(url: url)
        request.httpMethod = "GET"
        request.timeoutInterval = 15
        if let etag, !etag.isEmpty {
            request.setValue(etag, forHTTPHeaderField: "If-None-Match")
        }
        let data: Data
        let response: URLResponse
        do {
            (data, response) = try await transport.send(request: request)
        } catch {
            throw APIError.networkError(error.localizedDescription)
        }
        if let http = response as? HTTPURLResponse, http.statusCode == 304 {
            return nil
        }
        guard let http = response as? HTTPURLResponse, (200...299).contains(http.statusCode) else {
            let code = (response as? HTTPURLResponse)?.statusCode ?? -1
            let msg = (try? JSONDecoder().decode(GatewayErrorBody.self, from: data))?.error ?? String(localized: "获取 Swarm 快照失败")
            throw APIError.serverError(statusCode: code, message: msg)
        }
        do {
            return try JSONDecoder().decode(SwarmSnapshot.self, from: data)
        } catch {
            throw APIError.decodingError(error.localizedDescription)
        }
    }

    /// 向 Swarm 协作板注入人类反馈（POST /gateway/swarm/feedback）。
    public func sendSwarmFeedback(cascadeId: String, coordinatorId: String? = nil, content: String, baseURL: URL) async throws {
        let _: EmptyResponse = try await gatewayPost(
            path: "gateway/swarm/feedback",
            body: SwarmFeedbackRequest(cascadeId: cascadeId, coordinatorId: coordinatorId, feedback: content),
            baseURL: baseURL,
            timeout: 15,
            failurePrefix: String(localized: "发送反馈失败")
        )
    }

    /// 催促/唤醒 Swarm 某个休眠或卡顿的成员（POST /gateway/swarm/nudge）。
    public func nudgeSwarmMember(cascadeId: String, coordinatorId: String? = nil, member: String, baseURL: URL) async throws {
        let _: EmptyResponse = try await gatewayPost(
            path: "gateway/swarm/nudge",
            body: SwarmNudgeRequest(cascadeId: cascadeId, coordinatorId: coordinatorId, workerName: member),
            baseURL: baseURL,
            timeout: 15,
            failurePrefix: String(localized: "催促成员失败")
        )
    }

    // MARK: - Plugins 插件市场接口

    /// 获取所有插件清单及鉴权状态（GET /gateway/plugins）。
    public func fetchPlugins(baseURL: URL) async throws -> CascadePluginsResponse {
        let url = baseURL.appendingPathComponent("gateway/plugins")
        var request = URLRequest(url: url)
        request.httpMethod = "GET"
        request.timeoutInterval = 15
        let data: Data
        let response: URLResponse
        do {
            (data, response) = try await transport.send(request: request)
        } catch {
            throw APIError.networkError(error.localizedDescription)
        }
        guard let http = response as? HTTPURLResponse, (200...299).contains(http.statusCode) else {
            let code = (response as? HTTPURLResponse)?.statusCode ?? -1
            throw APIError.serverError(statusCode: code, message: String(localized: "获取插件清单失败"))
        }
        do {
            return try JSONDecoder().decode(CascadePluginsResponse.self, from: data)
        } catch {
            throw APIError.decodingError(error.localizedDescription)
        }
    }

    /// 安装或升级指定插件并可选自动恢复会话（POST /gateway/plugins/install）。
    public func installPlugin(id: String, conversationId: String? = nil, autoResume: Bool = true, isUpgrade: Bool = false, baseURL: URL) async throws -> PluginInstallResponse {
        try await gatewayPost(
            path: "gateway/plugins/install",
            body: PluginInstallRequest(pluginId: id, cascadeId: conversationId, autoResume: autoResume, isUpgrade: isUpgrade ? true : nil),
            baseURL: baseURL,
            timeout: 60,
            failurePrefix: isUpgrade ? String(localized: "更新失败") : String(localized: "安装插件失败")
        )
    }

    /// 忽略指定的插件更新提示（Antigravity 2.41+，POST /gateway/plugins/updates/dismiss）。
    public func dismissPluginUpdates(ids: [String], baseURL: URL) async throws {
        let _: DismissPluginUpdatesResponse = try await gatewayPost(
            path: "gateway/plugins/updates/dismiss",
            body: DismissPluginUpdatesRequest(ids: ids),
            baseURL: baseURL,
            timeout: 15,
            failurePrefix: String(localized: "操作失败")
        )
    }

    /// 撤销插件权限授权（Antigravity 2.35+，POST /gateway/plugins/grants/revoke）。
    public func revokePluginPermissionGrant(_ item: PluginPermissionGrantItem, baseURL: URL) async throws {
        let _: RevokePluginPermissionGrantResponse = try await gatewayPost(
            path: "gateway/plugins/grants/revoke",
            body: RevokePluginPermissionGrantRequest(grant: item.grant, scope: item.scope, projectId: item.projectId),
            baseURL: baseURL,
            timeout: 15,
            failurePrefix: String(localized: "撤销插件授权失败")
        )
    }

    // MARK: - Automations 定时与守护任务接口

    /// 获取所有定时自动化任务状态与触发记录（GET /gateway/automations）。
    public func fetchAutomations(baseURL: URL) async throws -> AutomationsResponse {
        let url = baseURL.appendingPathComponent("gateway/automations")
        var request = URLRequest(url: url)
        request.httpMethod = "GET"
        request.timeoutInterval = 15
        let data: Data
        let response: URLResponse
        do {
            (data, response) = try await transport.send(request: request)
        } catch {
            throw APIError.networkError(error.localizedDescription)
        }
        guard let http = response as? HTTPURLResponse, (200...299).contains(http.statusCode) else {
            let code = (response as? HTTPURLResponse)?.statusCode ?? -1
            throw APIError.serverError(statusCode: code, message: String(localized: "获取自动化任务失败"))
        }
        do {
            return try JSONDecoder().decode(AutomationsResponse.self, from: data)
        } catch {
            throw APIError.decodingError(error.localizedDescription)
        }
    }

    /// 管理定时任务运行状态（POST /gateway/automations/manage）。
    public func manageAutomation(action: String, sidecarId: String, baseURL: URL) async throws {
        let _: EmptyResponse = try await gatewayPost(
            path: "gateway/automations/manage",
            body: AutomationManageRequest(sidecarId: sidecarId, action: action),
            baseURL: baseURL,
            timeout: 15,
            failurePrefix: String(localized: "操作定时任务失败")
        )
    }

    /// 获取定时任务日志（GET /gateway/automations/logs?sidecarId=...&tail=...&file=...）。
    public func fetchAutomationLogs(sidecarId: String, tail: Int = 200, file: String? = nil, baseURL: URL) async throws -> AutomationLogsResponse {
        var comps = URLComponents(url: baseURL.appendingPathComponent("gateway/automations/logs"), resolvingAgainstBaseURL: false)
        var items = [
            URLQueryItem(name: "sidecarId", value: sidecarId),
            URLQueryItem(name: "tail", value: String(tail))
        ]
        if let file, !file.isEmpty {
            items.append(URLQueryItem(name: "file", value: file))
        }
        comps?.queryItems = items
        guard let url = comps?.url else {
            throw APIError.invalidURL
        }
        var request = URLRequest(url: url)
        request.httpMethod = "GET"
        request.timeoutInterval = 15
        let data: Data
        let response: URLResponse
        do {
            (data, response) = try await transport.send(request: request)
        } catch {
            throw APIError.networkError(error.localizedDescription)
        }
        guard let http = response as? HTTPURLResponse, (200...299).contains(http.statusCode) else {
            let code = (response as? HTTPURLResponse)?.statusCode ?? -1
            let headers = (response as? HTTPURLResponse)?.allHeaderFields ?? [:]
            let msg = Self.formattedServerErrorMessage(data: data, headers: headers, statusCode: code)
            throw APIError.serverError(statusCode: code, message: msg.isEmpty ? String(localized: "获取运行日志失败") : msg)
        }
        do {
            return try JSONDecoder().decode(AutomationLogsResponse.self, from: data)
        } catch {
            throw APIError.decodingError(error.localizedDescription)
        }
    }

    // MARK: - Workflow 模板持久化同步接口

    private func gatewayJSONRequest<Resp: Decodable>(
        method: String,
        path: String,
        bodyData: Data? = nil,
        baseURL: URL,
        timeout: TimeInterval = 15,
        failurePrefix: String
    ) async throws -> Resp {
        var request = URLRequest(url: baseURL.appendingPathComponent(path))
        request.httpMethod = method
        if let bodyData {
            request.setValue("application/json", forHTTPHeaderField: "Content-Type")
            request.httpBody = bodyData
        }
        request.timeoutInterval = timeout

        let reqEpoch = GatewayRuntimeState.shared.epoch
        let data: Data
        let response: URLResponse
        do {
            (data, response) = try await transport.send(request: request)
        } catch {
            throw APIError.networkError(error.localizedDescription)
        }
        guard let http = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid response type")
        }
        guard (200...299).contains(http.statusCode) else {
            if http.statusCode == 401 {
                postTokenRevokedIfCurrentEpoch(reqEpoch, url: request.url, data: data, response: http)
            }
            if let upstreamErr = APIError.upstreamUnavailableIfMatched(statusCode: http.statusCode, headers: http.allHeaderFields, data: data) {
                throw upstreamErr
            }
            let parsed = ErrorDiagnostics.extractBodySummary(from: data, headers: http.allHeaderFields, statusCode: http.statusCode)
            let baseDetail = parsed.detail.isEmpty ? "HTTP \(http.statusCode)" : parsed.detail
            let combined: String
            if let mgy = parsed.mgyError, !mgy.isEmpty, !baseDetail.lowercased().contains(mgy) {
                combined = "[\(mgy)] \(baseDetail)"
            } else if !failurePrefix.isEmpty && !baseDetail.hasPrefix(failurePrefix) {
                combined = "\(failurePrefix): \(baseDetail)"
            } else {
                combined = baseDetail
            }
            throw APIError.serverError(statusCode: http.statusCode, message: combined)
        }
        do {
            return try JSONDecoder().decode(Resp.self, from: data)
        } catch {
            throw APIError.decodingError(error.localizedDescription)
        }
    }

    /// 获取有序 Workflow 模板列表（GET /gateway/workflow-templates）。
    public func fetchWorkflowTemplates(baseURL: URL) async throws -> WorkflowTemplatesResponse {
        try await gatewayJSONRequest(
            method: "GET",
            path: "gateway/workflow-templates",
            baseURL: baseURL,
            failurePrefix: String(localized: "获取 Workflow 模板失败")
        )
    }

    /// 保存有序 Workflow 模板列表（PUT /gateway/workflow-templates）。
    public func saveWorkflowTemplates(_ templates: [WorkflowTemplateRecord], baseURL: URL) async throws -> WorkflowTemplatesResponse {
        let body = try JSONEncoder().encode(WorkflowTemplatesUpdateRequest(templates: templates))
        return try await gatewayJSONRequest(
            method: "PUT",
            path: "gateway/workflow-templates",
            bodyData: body,
            baseURL: baseURL,
            failurePrefix: String(localized: "保存 Workflow 模板失败")
        )
    }

    /// 重置 Workflow 模板列表为系统默认（DELETE /gateway/workflow-templates）。
    public func resetWorkflowTemplates(baseURL: URL) async throws -> WorkflowTemplatesResponse {
        try await gatewayJSONRequest(
            method: "DELETE",
            path: "gateway/workflow-templates",
            baseURL: baseURL,
            failurePrefix: String(localized: "重置 Workflow 模板失败")
        )
    }

    /// 获取新建对话 2×2 快捷指令配置（GET /gateway/launchpad-shortcuts）。
    public func fetchLaunchpadShortcuts(baseURL: URL) async throws -> LaunchpadShortcutsResponse {
        try await gatewayJSONRequest(
            method: "GET",
            path: "gateway/launchpad-shortcuts",
            baseURL: baseURL,
            failurePrefix: String(localized: "获取快捷指令配置失败")
        )
    }

    /// 保存新建对话 2×2 快捷指令配置（PUT /gateway/launchpad-shortcuts）。
    public func saveLaunchpadShortcuts(_ items: [LaunchpadShortcutItem], customized: Bool, baseURL: URL) async throws -> LaunchpadShortcutsResponse {
        let body = try JSONEncoder().encode(LaunchpadShortcutsUpdateRequest(customized: customized, items: items))
        return try await gatewayJSONRequest(
            method: "PUT",
            path: "gateway/launchpad-shortcuts",
            bodyData: body,
            baseURL: baseURL,
            failurePrefix: String(localized: "保存快捷指令配置失败")
        )
    }

    /// 重置新建对话 2×2 快捷指令为智能推荐（DELETE /gateway/launchpad-shortcuts）。
    public func resetLaunchpadShortcuts(baseURL: URL) async throws -> LaunchpadShortcutsResponse {
        try await gatewayJSONRequest(
            method: "DELETE",
            path: "gateway/launchpad-shortcuts",
            baseURL: baseURL,
            failurePrefix: String(localized: "重置快捷指令配置失败")
        )
    }

    /// 获取当前账号跨端保存的首选/次选常用模型（GET /gateway/model-preferences）。
    public func fetchModelPreferences(baseURL: URL) async throws -> ModelPreferencesResponse {
        try await gatewayJSONRequest(
            method: "GET",
            path: "gateway/model-preferences",
            baseURL: baseURL,
            failurePrefix: String(localized: "获取常用模型配置失败")
        )
    }

    /// 跨端持久化保存当前账号的首选/次选常用模型（PUT /gateway/model-preferences）。
    public func saveModelPreferences(
        favoriteModel1: String,
        favoriteModel2: String,
        ifUnset: Bool = false,
        baseURL: URL
    ) async throws -> ModelPreferencesResponse {
        let body = try JSONEncoder().encode(
            ModelPreferencesUpdateRequest(
                favoriteModel1: favoriteModel1,
                favoriteModel2: favoriteModel2,
                ifUnset: ifUnset ? true : nil
            )
        )
        return try await gatewayJSONRequest(
            method: "PUT",
            path: "gateway/model-preferences",
            bodyData: body,
            baseURL: baseURL,
            failurePrefix: String(localized: "保存常用模型配置失败")
        )
    }

    public func saveOrchestratorExecutorModel(
        _ orchestratorExecutorModel: String,
        baseURL: URL
    ) async throws -> ModelPreferencesResponse {
        let body = try JSONEncoder().encode(
            ModelPreferencesUpdateRequest(
                favoriteModel1: nil,
                favoriteModel2: nil,
                orchestratorExecutorModel: orchestratorExecutorModel,
                ifUnset: nil
            )
        )
        return try await gatewayJSONRequest(
            method: "PUT",
            path: "gateway/model-preferences",
            bodyData: body,
            baseURL: baseURL,
            failurePrefix: String(localized: "保存编排执行模型失败")
        )
    }

    // MARK: - 文件传输限额 (/gateway/file-limits)

    public struct FileTransferLimits: Codable, Equatable, Sendable {
        public let maxPreviewMB: Int
        public let maxDownloadMB: Int
        public let maxUploadMB: Int
        public let updatedAtMs: Int64?

        public init(
            maxPreviewMB: Int = 20,
            maxDownloadMB: Int = 0,
            maxUploadMB: Int = ShareExtensionHandoff.defaultMaxUploadMB,
            updatedAtMs: Int64? = nil
        ) {
            self.maxPreviewMB = maxPreviewMB
            self.maxDownloadMB = maxDownloadMB
            self.maxUploadMB = ShareExtensionHandoff.normalizedMaxUploadMB(maxUploadMB)
            self.updatedAtMs = updatedAtMs
        }

        private enum CodingKeys: String, CodingKey {
            case maxPreviewMB
            case maxDownloadMB
            case maxUploadMB
            case updatedAtMs
        }

        public init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: CodingKeys.self)
            self.maxPreviewMB = try c.decodeIfPresent(Int.self, forKey: .maxPreviewMB) ?? 20
            self.maxDownloadMB = try c.decodeIfPresent(Int.self, forKey: .maxDownloadMB) ?? 0
            let rawUpload = try c.decodeIfPresent(Int.self, forKey: .maxUploadMB) ?? ShareExtensionHandoff.defaultMaxUploadMB
            self.maxUploadMB = ShareExtensionHandoff.normalizedMaxUploadMB(rawUpload)
            self.updatedAtMs = try c.decodeIfPresent(Int64.self, forKey: .updatedAtMs)
        }
    }

    private struct FileTransferLimitsPatch: Encodable {
        let maxPreviewMB: Int?
        let maxDownloadMB: Int?
        let maxUploadMB: Int?
    }

    /// 读取网关持久化的大文件在线预览/下载/上传上限（GET /gateway/file-limits）。
    public func fetchFileTransferLimits(baseURL: URL) async throws -> FileTransferLimits {
        let limits: FileTransferLimits = try await gatewayJSONRequest(
            method: "GET",
            path: "gateway/file-limits",
            baseURL: baseURL,
            failurePrefix: String(localized: "获取文件传输限额失败")
        )
        ShareExtensionHandoff.saveConfiguredMaxUploadMB(limits.maxUploadMB)
        return limits
    }

    /// 更新网关持久化的大文件在线预览/下载/上传上限（POST /gateway/file-limits）。
    public func updateFileTransferLimits(
        maxPreviewMB: Int? = nil,
        maxDownloadMB: Int? = nil,
        maxUploadMB: Int? = nil,
        baseURL: URL
    ) async throws -> FileTransferLimits {
        let body = try JSONEncoder().encode(
            FileTransferLimitsPatch(
                maxPreviewMB: maxPreviewMB,
                maxDownloadMB: maxDownloadMB,
                maxUploadMB: maxUploadMB
            )
        )
        let limits: FileTransferLimits = try await gatewayJSONRequest(
            method: "POST",
            path: "gateway/file-limits",
            bodyData: body,
            baseURL: baseURL,
            failurePrefix: String(localized: "保存文件传输限额失败")
        )
        ShareExtensionHandoff.saveConfiguredMaxUploadMB(limits.maxUploadMB)
        return limits
    }

    // MARK: - Roaming UI Preferences (/gateway/ui-preferences)

    public struct RoamingUIPreferences: Codable, Sendable, Equatable {
        public let showToolDetails: Bool
        public let showRunningTasksExpanded: Bool
        public let showAlwaysContextMeter: Bool
        public let newChatLaunchpadEnabled: Bool
        public let weeklyPaceCursor: Bool
        public let modelPickerQuotaEnabled: Bool
        public let modelPickerQuotaWindow: String
        public let showInputBarPermissionChip: Bool
        public let confirmBeforeStop: Bool?
        public let groupByWorkspace: Bool
        public let selectedQuotaBucket: String
        public let cockpitEmailMasked: Bool
        public let shareCardSkinId: String
        public let displayCurrency: String?
        public let appLanguage: String
        public let updatedAtMs: Int64
    }

    public struct RoamingUIPreferencesPatch: Encodable, Sendable {
        public var showToolDetails: Bool?
        public var showRunningTasksExpanded: Bool?
        public var showAlwaysContextMeter: Bool?
        public var newChatLaunchpadEnabled: Bool?
        public var weeklyPaceCursor: Bool?
        public var modelPickerQuotaEnabled: Bool?
        public var modelPickerQuotaWindow: String?
        public var showInputBarPermissionChip: Bool?
        public var confirmBeforeStop: Bool?
        public var groupByWorkspace: Bool?
        public var selectedQuotaBucket: String?
        public var cockpitEmailMasked: Bool?
        public var shareCardSkinId: String?
        public var displayCurrency: String?
        public var appLanguage: String?
        public var ifUnsetOnly: Bool?

        public init(
            showToolDetails: Bool? = nil,
            showRunningTasksExpanded: Bool? = nil,
            showAlwaysContextMeter: Bool? = nil,
            newChatLaunchpadEnabled: Bool? = nil,
            weeklyPaceCursor: Bool? = nil,
            modelPickerQuotaEnabled: Bool? = nil,
            modelPickerQuotaWindow: String? = nil,
            showInputBarPermissionChip: Bool? = nil,
            confirmBeforeStop: Bool? = nil,
            groupByWorkspace: Bool? = nil,
            selectedQuotaBucket: String? = nil,
            cockpitEmailMasked: Bool? = nil,
            shareCardSkinId: String? = nil,
            displayCurrency: String? = nil,
            appLanguage: String? = nil,
            ifUnsetOnly: Bool? = nil
        ) {
            self.showToolDetails = showToolDetails
            self.showRunningTasksExpanded = showRunningTasksExpanded
            self.showAlwaysContextMeter = showAlwaysContextMeter
            self.newChatLaunchpadEnabled = newChatLaunchpadEnabled
            self.weeklyPaceCursor = weeklyPaceCursor
            self.modelPickerQuotaEnabled = modelPickerQuotaEnabled
            self.modelPickerQuotaWindow = modelPickerQuotaWindow
            self.showInputBarPermissionChip = showInputBarPermissionChip
            self.confirmBeforeStop = confirmBeforeStop
            self.groupByWorkspace = groupByWorkspace
            self.selectedQuotaBucket = selectedQuotaBucket
            self.cockpitEmailMasked = cockpitEmailMasked
            self.shareCardSkinId = shareCardSkinId
            self.displayCurrency = displayCurrency
            self.appLanguage = appLanguage
            self.ifUnsetOnly = ifUnsetOnly
        }
    }

    public func fetchUIPreferences(baseURL: URL) async throws -> RoamingUIPreferences {
        try await gatewayJSONRequest(
            method: "GET",
            path: "gateway/ui-preferences",
            baseURL: baseURL,
            failurePrefix: String(localized: "读取漫游偏好失败")
        )
    }

    public func updateUIPreferences(_ patch: RoamingUIPreferencesPatch, baseURL: URL) async throws -> RoamingUIPreferences {
        let body = try JSONEncoder().encode(patch)
        return try await gatewayJSONRequest(
            method: "POST",
            path: "gateway/ui-preferences",
            bodyData: body,
            baseURL: baseURL,
            failurePrefix: String(localized: "保存漫游偏好失败")
        )
    }
}
