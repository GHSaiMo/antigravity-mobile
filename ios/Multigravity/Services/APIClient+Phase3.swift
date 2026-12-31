import Foundation

private struct P3GatewayErrorBody: Decodable {
    let error: String?
}

private struct P3OkResponse: Decodable {
    let ok: Bool?
    let error: String?
}

private struct P3TerminalCreateResponse: Decodable {
    let ok: Bool?
    let terminalId: String?
}

extension APIClient {
    // MARK: - Strict Query Value Encoding

    nonisolated private static let strictQueryValueAllowed: CharacterSet = {
        var set = CharacterSet.urlQueryAllowed
        set.remove(charactersIn: "&=+;#%?")
        return set
    }()

    /// Percent-encodes a single URL query parameter value safely for Go `url.ParseQuery`,
    /// escaping `&`, `=`, `+`, `;`, `#`, `%`, `?` without double-encoding.
    nonisolated public static func encodeQueryValue(_ value: String) -> String {
        value.addingPercentEncoding(withAllowedCharacters: strictQueryValueAllowed) ?? value
    }

    // MARK: - Phase 3 Gateway HTTP & WebSocket Helpers

    private func p3Get<Resp: Decodable>(pathAndQuery: String, baseURL: URL, timeout: TimeInterval = 15) async throws -> Resp {
        guard let url = URL(string: pathAndQuery, relativeTo: baseURL) ?? URL(string: baseURL.absoluteString.trimmingCharacters(in: CharacterSet(charactersIn: "/")) + "/" + pathAndQuery.trimmingCharacters(in: CharacterSet(charactersIn: "/"))) else {
            throw APIError.invalidURL
        }
        var request = URLRequest(url: url)
        request.httpMethod = "GET"
        request.timeoutInterval = timeout

        let reqEpoch = GatewayRuntimeState.shared.epoch
        let (data, response): (Data, URLResponse)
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
            let msg = Self.formattedServerErrorMessage(data: data, headers: http.allHeaderFields, statusCode: http.statusCode)
            DiagnosticLogStore.shared.record(tag: "API", message: "GET \(pathAndQuery) HTTP \(http.statusCode): \(msg)", level: "ERROR")
            throw APIError.serverError(statusCode: http.statusCode, message: msg)
        }
        return try Self.sharedDecoder.decode(Resp.self, from: data)
    }

    private func p3PostJSON<Resp: Decodable>(
        path: String,
        payload: [String: JSONValue],
        baseURL: URL,
        timeout: TimeInterval = 25
    ) async throws -> Resp {
        try await p3PostEncodable(path: path, body: payload, baseURL: baseURL, timeout: timeout)
    }

    private func p3PostEncodable<Req: Encodable, Resp: Decodable>(
        path: String,
        body: Req,
        baseURL: URL,
        timeout: TimeInterval = 25,
        extraHeaders: [String: String] = [:]
    ) async throws -> Resp {
        let endpoint = baseURL.appendingPathComponent(path.trimmingCharacters(in: CharacterSet(charactersIn: "/")))
        var request = URLRequest(url: endpoint)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        for (header, value) in extraHeaders {
            request.setValue(value, forHTTPHeaderField: header)
        }
        request.httpBody = try Self.sharedEncoder.encode(body)
        request.timeoutInterval = timeout

        let reqEpoch = GatewayRuntimeState.shared.epoch
        let (data, response): (Data, URLResponse)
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
            let msg = Self.formattedServerErrorMessage(data: data, headers: http.allHeaderFields, statusCode: http.statusCode)
            DiagnosticLogStore.shared.record(tag: "API", message: "POST \(path) HTTP \(http.statusCode): \(msg)", level: "ERROR")
            throw APIError.serverError(statusCode: http.statusCode, message: msg)
        }
        return try Self.sharedDecoder.decode(Resp.self, from: data)
    }

    @MainActor
    public func authorizedWebSocketRequest(pathAndQuery: String, baseURL: URL) -> URLRequest? {
        var components = URLComponents(url: baseURL, resolvingAgainstBaseURL: false)
        components?.scheme = (baseURL.scheme?.lowercased() == "https") ? "wss" : "ws"
        let cleanPath = pathAndQuery.split(separator: "?", maxSplits: 1, omittingEmptySubsequences: false)
        let pathPart = String(cleanPath.first ?? "")
        let existingPath = components?.path.trimmingCharacters(in: CharacterSet(charactersIn: "/")) ?? ""
        let relPath = pathPart.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        components?.path = "/" + [existingPath, relPath].filter { !$0.isEmpty }.joined(separator: "/")
        if cleanPath.count == 2 {
            let rawQuery = String(cleanPath[1])
            if HTTP11Codec.isValidPercentEncoded(rawQuery, allowed: .urlQueryAllowed) {
                components?.percentEncodedQuery = rawQuery
            } else {
                components?.query = rawQuery
            }
        }
        guard let wsURL = components?.url else { return nil }
        var req = URLRequest(url: wsURL)
        req.timeoutInterval = 15
        let hostStr = (wsURL.host ?? "").lowercased()
        if CloudflareAnycastAccelerator.isCloudflareTunnelHost(hostStr) {
            req.setValue(hostStr, forHTTPHeaderField: "Host")
        }
        let token = KeychainHelper.shared.read(key: .deviceToken) ?? AppSettings.shared.deviceToken
        if let token, !token.isEmpty {
            req.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
            req.setValue(token, forHTTPHeaderField: "x-device-token")
        }
        return req
    }

    // MARK: - @ Context Mentions

    public func fetchContextMentions(
        query: String,
        cascadeId: String,
        workspaceUri: String?,
        baseURL: URL
    ) async throws -> [ContextMentionItem] {
        var payload: [String: JSONValue] = [
            "query": .string(query),
            "cascadeId": .string(cascadeId),
            "limit": .int(25)
        ]
        if let workspaceUri, !workspaceUri.isEmpty {
            payload["workspaceUri"] = .string(workspaceUri)
        }
        let resp: ContextMentionsResponse = try await p3PostJSON(
            path: "gateway/context/mentions",
            payload: payload,
            baseURL: baseURL
        )
        return resp.items ?? []
    }

    // MARK: - Fork / Worktree / Clone

    public func forkConversation(
        cascadeId: String,
        stepIndex: Int,
        createWorktree: Bool,
        baseURL: URL
    ) async throws -> ForkConversationResponse {
        try await p3PostJSON(
            path: "gateway/cascade/fork",
            payload: [
                "cascadeId": .string(cascadeId),
                "stepIndex": .int(stepIndex),
                "createWorktree": .bool(createWorktree)
            ],
            baseURL: baseURL
        )
    }

    private struct BtwPromoteRequest: Encodable {
        let cascadeId: String
        let parentCascadeId: String?
        let createWorktree: Bool
    }

    public func promoteBtwSideQuestion(
        cascadeId: String,
        parentCascadeId: String? = nil,
        createWorktree: Bool = false,
        baseURL: URL
    ) async throws -> BtwPromoteResponse {
        let trimmedParent = parentCascadeId?.trimmingCharacters(in: .whitespacesAndNewlines)
        let req = BtwPromoteRequest(
            cascadeId: cascadeId,
            parentCascadeId: (trimmedParent?.isEmpty == false) ? trimmedParent : nil,
            createWorktree: createWorktree
        )
        return try await p3PostEncodable(
            path: "gateway/btw/promote",
            body: req,
            baseURL: baseURL,
            timeout: 45
        )
    }

    public func createWorktreeSession(
        repoUri: String,
        workspacePath: String,
        startSession: Bool = true,
        baseURL: URL
    ) async throws -> WorktreeCreateResponse {
        try await p3PostJSON(
            path: "gateway/worktree/create",
            payload: [
                "repoUri": .string(repoUri),
                "workspacePath": .string(workspacePath),
                "startSession": .bool(startSession)
            ],
            baseURL: baseURL,
            timeout: 45
        )
    }

    public func cloneGitHubRepo(
        repoSlug: String,
        parentDir: String? = nil,
        folderName: String? = nil,
        startSession: Bool = true,
        baseURL: URL
    ) async throws -> CloneRepoResponse {
        try await startCloneGitHubRepo(
            repoSlug: repoSlug,
            parentDir: parentDir,
            folderName: folderName,
            asyncMode: false,
            importExisting: false,
            startSession: startSession,
            baseURL: baseURL
        )
    }

    // MARK: - Permissions

    public func fetchPermissionSettings(cascadeId: String? = nil, baseURL: URL) async throws -> PermissionStateResponse {
        if let cid = cascadeId?.trimmingCharacters(in: .whitespacesAndNewlines),
           !cid.isEmpty,
           !cid.hasPrefix("local_draft_"),
           !cid.hasPrefix("draft_") {
            var comps = URLComponents()
            comps.queryItems = [URLQueryItem(name: "cascadeId", value: cid)]
            let query = comps.percentEncodedQuery ?? ""
            let cascadePath = query.isEmpty ? "gateway/cascade/permissions" : "gateway/cascade/permissions?\(query)"
            do {
                return try await p3Get(pathAndQuery: cascadePath, baseURL: baseURL)
            } catch {
                // Backward compatibility: older gateways without /gateway/cascade/permissions fall back to global GET.
                let desc = error.localizedDescription
                if desc.contains("404") || desc.lowercased().contains("not found") {
                    return try await p3Get(pathAndQuery: "gateway/permissions", baseURL: baseURL)
                }
                throw error
            }
        }
        return try await p3Get(pathAndQuery: "gateway/permissions", baseURL: baseURL)
    }

    public func updateCascadePermissionPreset(cascadeId: String, mode: String, baseURL: URL) async throws -> PermissionStateResponse {
        let norm = mode.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        do {
            return try await p3PostJSON(
                path: "gateway/cascade/permissions",
                payload: [
                    "cascadeId": .string(cascadeId),
                    "mode": .string(norm)
                ],
                baseURL: baseURL
            )
        } catch {
            let desc = error.localizedDescription
            if desc.contains("404") || desc.lowercased().contains("not found") {
                throw NSError(
                    domain: "Multigravity.Permissions",
                    code: 404,
                    userInfo: [NSLocalizedDescriptionKey: String(localized: "当前电脑端网关版本暂不支持单会话权限，请升级 mgy 网关")]
                )
            }
            throw error
        }
    }

    public func updatePermissionPreset(preset: String, baseURL: URL) async throws -> PermissionStateResponse {
        let norm = preset.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let mode: String
        let legacyPreset: String
        switch norm {
        case "strict", "request_review":
            mode = "strict"; legacyPreset = "strict"
        case "default", "sandbox":
            mode = "default"; legacyPreset = "sandbox"
        case "auto", "smart_auto":
            mode = "auto"; legacyPreset = "smart_auto"
        case "turbo":
            mode = "turbo"; legacyPreset = "auto"
        default:
            mode = norm; legacyPreset = norm
        }
        return try await p3PostJSON(
            path: "gateway/permissions",
            payload: ["mode": .string(mode), "preset": .string(legacyPreset)],
            baseURL: baseURL
        )
    }

    // MARK: - Agent Memories

    public func fetchMemories(workspacePath: String? = nil, baseURL: URL) async throws -> [MemoryRuleItem] {
        var path = "gateway/memories"
        if let workspacePath, !workspacePath.isEmpty {
            let encoded = Self.encodeQueryValue(workspacePath)
            path += "?workspacePath=\(encoded)"
        }
        let resp: MemoriesResponse = try await p3Get(pathAndQuery: path, baseURL: baseURL)
        return resp.items ?? []
    }

    public func upsertMemory(
        scope: String,
        title: String,
        content: String,
        path: String? = nil,
        workspacePath: String? = nil,
        existingItem: MemoryRuleItem? = nil,
        baseURL: URL
    ) async throws -> [MemoryRuleItem] {
        var payload: [String: JSONValue] = [
            "action": .string("upsert"),
            "scope": .string(scope),
            "title": .string(title),
            "content": .string(content)
        ]
        if let path, !path.isEmpty { payload["path"] = .string(path) }
        if let workspacePath, !workspacePath.isEmpty { payload["workspacePath"] = .string(workspacePath) }
        if let existingItem, existingItem.source == "native" {
            payload["id"] = .string(existingItem.id)
            payload["source"] = .string("native")
            if let ns = existingItem.nativeScope, !ns.isEmpty { payload["nativeScope"] = .string(ns) }
            if let np = existingItem.nativePath, !np.isEmpty { payload["nativePath"] = .string(np) }
            if let etag = existingItem.etag, !etag.isEmpty { payload["etag"] = .string(etag) }
            if let desc = existingItem.description, !desc.isEmpty { payload["description"] = .string(desc) }
        }
        let resp: MemoriesResponse = try await p3PostJSON(
            path: "gateway/memories",
            payload: payload,
            baseURL: baseURL
        )
        return resp.items ?? []
    }

    public func deleteMemory(path: String, item: MemoryRuleItem? = nil, baseURL: URL) async throws -> [MemoryRuleItem] {
        var payload: [String: JSONValue] = [
            "action": .string("delete"),
            "path": .string(path)
        ]
        if let item, item.source == "native" {
            payload["id"] = .string(item.id)
            payload["source"] = .string("native")
            if let ns = item.nativeScope, !ns.isEmpty { payload["nativeScope"] = .string(ns) }
            if let np = item.nativePath, !np.isEmpty { payload["nativePath"] = .string(np) }
            if let etag = item.etag, !etag.isEmpty { payload["etag"] = .string(etag) }
        }
        let resp: MemoriesResponse = try await p3PostJSON(
            path: "gateway/memories",
            payload: payload,
            baseURL: baseURL
        )
        return resp.items ?? []
    }

    // MARK: - Terminals & Background Tasks

    public func listTerminals(baseURL: URL) async throws -> [TerminalItem] {
        let resp: TerminalsResponse = try await p3Get(pathAndQuery: "gateway/terminals", baseURL: baseURL)
        return resp.terminals ?? []
    }

    public func createTerminal(baseURL: URL) async throws -> TerminalItem {
        let resp: P3TerminalCreateResponse = try await p3PostJSON(
            path: "gateway/terminal/create",
            payload: [:],
            baseURL: baseURL
        )
        let tid = resp.terminalId ?? ""
        return TerminalItem(terminalId: tid, rawId: tid, name: "Terminal", title: nil, command: nil, status: "running")
    }

    public func sendTerminalInput(terminalId: String, input: String, conversationId: String = "", baseURL: URL) async throws {
        var payload: [String: JSONValue] = [
            "terminalId": .string(terminalId),
            "input": .string(input)
        ]
        if !conversationId.isEmpty {
            payload["conversationId"] = .string(conversationId)
        }
        let _: P3OkResponse = try await p3PostJSON(
            path: "gateway/terminal/input",
            payload: payload,
            baseURL: baseURL
        )
    }

    public func closeTerminal(terminalId: String, baseURL: URL) async throws {
        let _: P3OkResponse = try await p3PostJSON(
            path: "gateway/terminal/close",
            payload: ["terminalId": .string(terminalId)],
            baseURL: baseURL
        )
    }

    public func sendStepsToBackground(cascadeId: String, stepIndices: [Int], baseURL: URL) async throws -> Bool {
        let resp: P3OkResponse = try await p3PostJSON(
            path: "gateway/cascade/task/background",
            payload: [
                "cascadeId": .string(cascadeId),
                "stepIndices": .array(stepIndices.map { .int($0) })
            ],
            baseURL: baseURL
        )
        return resp.ok ?? false
    }

    // MARK: - Subagents & Browser

    public func sendSubagentMessage(recipient: String, content: String, baseURL: URL) async throws {
        let _: P3OkResponse = try await p3PostJSON(
            path: "gateway/subagent/message",
            payload: [
                "recipient": .string(recipient),
                "content": .string(content)
            ],
            baseURL: baseURL
        )
    }

    public func fetchBrowserSubagent(cascadeId: String, baseURL: URL) async throws -> BrowserSubagentResponse {
        let encoded = Self.encodeQueryValue(cascadeId)
        return try await p3Get(pathAndQuery: "gateway/subagent/browser?cascadeId=\(encoded)", baseURL: baseURL)
    }

    public func skipBrowserSubagent(cascadeId: String, baseURL: URL) async throws {
        let _: P3OkResponse = try await p3PostJSON(
            path: "gateway/subagent/browser/skip",
            payload: ["cascadeId": .string(cascadeId)],
            baseURL: baseURL
        )
    }

    public func whitelistBrowserUrl(url: String, baseURL: URL) async throws {
        let _: P3OkResponse = try await p3PostJSON(
            path: "gateway/subagent/browser/whitelist",
            payload: ["url": .string(url)],
            baseURL: baseURL
        )
    }

    // MARK: - MCP & MCP Apps

    public func toggleMcpServer(serverName: String, enabled: Bool, baseURL: URL) async throws {
        let _: P3OkResponse = try await p3PostJSON(
            path: "gateway/mcp/toggle",
            payload: [
                "serverName": .string(serverName),
                "enabled": .bool(enabled)
            ],
            baseURL: baseURL
        )
    }

    public func refreshMcpServers(baseURL: URL) async throws {
        let _: P3OkResponse = try await p3PostJSON(
            path: "gateway/mcp/refresh",
            payload: [:],
            baseURL: baseURL,
            timeout: 30
        )
    }

    public func launchMcpApp(
        serverName: String,
        toolName: String,
        arguments: JSONValue? = nil,
        cascadeId: String = "",
        baseURL: URL
    ) async throws -> String {
        var payload: [String: JSONValue] = [
            "serverName": .string(serverName),
            "toolName": .string(toolName),
            "arguments": arguments ?? .object([:])
        ]
        if !cascadeId.isEmpty {
            payload["cascadeId"] = .string(cascadeId)
        }
        let endpoint = baseURL.appendingPathComponent("gateway/mcp/app/launch")
        var request = URLRequest(url: endpoint)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try Self.sharedEncoder.encode(payload)
        request.timeoutInterval = 20
        let (data, response) = try await transport.send(request: request)
        guard let http = response as? HTTPURLResponse, (200...299).contains(http.statusCode) else {
            let code = (response as? HTTPURLResponse)?.statusCode ?? -1
            let text = String(data: data, encoding: .utf8) ?? "HTTP \(code)"
            throw APIError.serverError(statusCode: code, message: text)
        }
        return String(data: data, encoding: .utf8) ?? "{}"
    }

    public func callMcpAppTool(
        toolName: String,
        arguments: JSONValue?,
        appUri: String = "",
        serverName: String = "",
        cascadeId: String = "",
        baseURL: URL
    ) async throws -> String {
        var payload: [String: JSONValue] = [
            "toolName": .string(toolName),
            "arguments": arguments ?? .object([:])
        ]
        if !appUri.isEmpty {
            payload["appUri"] = .string(appUri)
        }
        if !serverName.isEmpty {
            payload["serverName"] = .string(serverName)
        }
        if !cascadeId.isEmpty {
            payload["cascadeId"] = .string(cascadeId)
        }
        let endpoint = baseURL.appendingPathComponent("gateway/mcp/app/call")
        var request = URLRequest(url: endpoint)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try Self.sharedEncoder.encode(payload)
        request.timeoutInterval = 30
        let (data, response) = try await transport.send(request: request)
        guard let http = response as? HTTPURLResponse, (200...299).contains(http.statusCode) else {
            let code = (response as? HTTPURLResponse)?.statusCode ?? -1
            let text = String(data: data, encoding: .utf8) ?? "HTTP \(code)"
            throw APIError.serverError(statusCode: code, message: text)
        }
        return String(data: data, encoding: .utf8) ?? "{}"
    }

    public func getMcpAppResource(
        uri: String,
        serverName: String = "",
        baseURL: URL
    ) async throws -> String {
        var payload: [String: JSONValue] = [
            "uri": .string(uri)
        ]
        if !serverName.isEmpty {
            payload["serverName"] = .string(serverName)
        }
        let endpoint = baseURL.appendingPathComponent("gateway/mcp/app/resource")
        var request = URLRequest(url: endpoint)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try Self.sharedEncoder.encode(payload)
        request.timeoutInterval = 20
        let (data, response) = try await transport.send(request: request)
        guard let http = response as? HTTPURLResponse, (200...299).contains(http.statusCode) else {
            let code = (response as? HTTPURLResponse)?.statusCode ?? -1
            let text = String(data: data, encoding: .utf8) ?? "HTTP \(code)"
            throw APIError.serverError(statusCode: code, message: text)
        }
        return String(data: data, encoding: .utf8) ?? "{}"
    }

    // MARK: - Automations CRUD

    public func createAutomation(
        name: String,
        schedule: String,
        prompt: String,
        model: String = "",
        projectId: String = "",
        workspace: String = "",
        reuseConversation: Bool? = nil,
        baseURL: URL
    ) async throws {
        var payload: [String: JSONValue] = [
            "name": .string(name),
            "cron": .string(schedule),
            "schedule": .string(schedule),
            "prompt": .string(prompt)
        ]
        if !model.isEmpty { payload["model"] = .string(model) }
        if !projectId.isEmpty { payload["projectId"] = .string(projectId) }
        if !workspace.isEmpty { payload["workspace"] = .string(workspace) }
        if let reuseConversation { payload["reuseConversation"] = .bool(reuseConversation) }
        let _: P3OkResponse = try await p3PostJSON(path: "gateway/automations/create", payload: payload, baseURL: baseURL)
    }

    public func updateAutomation(
        sidecarId: String,
        name: String? = nil,
        description: String? = nil,
        cron: String? = nil,
        model: String? = nil,
        prompt: String? = nil,
        projectId: String? = nil,
        reuseConversation: Bool? = nil,
        baseURL: URL
    ) async throws {
        var payload: [String: JSONValue] = [
            "sidecarId": .string(sidecarId)
        ]
        if let name { payload["name"] = .string(name) }
        if let description { payload["description"] = .string(description) }
        if let cron { payload["cron"] = .string(cron) }
        if let model { payload["model"] = .string(model) }
        if let prompt { payload["prompt"] = .string(prompt) }
        if let projectId { payload["projectId"] = .string(projectId) }
        if let reuseConversation { payload["reuseConversation"] = .bool(reuseConversation) }
        let _: P3OkResponse = try await p3PostJSON(path: "gateway/automations/update", payload: payload, baseURL: baseURL)
    }

    public func deleteAutomation(sidecarId: String, baseURL: URL) async throws {
        let _: P3OkResponse = try await p3PostJSON(
            path: "gateway/automations/delete",
            payload: ["sidecarId": .string(sidecarId)],
            baseURL: baseURL
        )
    }

    // MARK: - Git Branches & Discard

    public func gitListBranches(cascadeId: String, baseURL: URL) async throws -> GitBranchesResponse {
        try await p3PostJSON(
            path: "gateway/git/branches",
            payload: ["cascadeId": .string(cascadeId)],
            baseURL: baseURL
        )
    }

    public func gitCheckoutBranch(cascadeId: String, branch: String, create: Bool = false, baseURL: URL) async throws -> GitBranchesResponse {
        try await p3PostJSON(
            path: "gateway/git/checkout",
            payload: [
                "cascadeId": .string(cascadeId),
                "branch": .string(branch),
                "create": .bool(create)
            ],
            baseURL: baseURL
        )
    }

    public func gitDiscardFile(cascadeId: String, path: String, baseURL: URL) async throws {
        let _: P3OkResponse = try await p3PostJSON(
            path: "gateway/git/discard",
            payload: [
                "cascadeId": .string(cascadeId),
                "path": .string(path)
            ],
            baseURL: baseURL
        )
    }

    // MARK: - Narration Synthesis

    public func synthesizeNarrationAudio(text: String, baseURL: URL) async throws -> Data {
        let endpoint = baseURL.appendingPathComponent("gateway/narration")
        var request = URLRequest(url: endpoint)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try Self.sharedEncoder.encode(["text": text])
        request.timeoutInterval = 30
        let (data, response) = try await transport.send(request: request)
        guard let http = response as? HTTPURLResponse, (200...299).contains(http.statusCode), !data.isEmpty else {
            let code = (response as? HTTPURLResponse)?.statusCode ?? -1
            throw APIError.serverError(statusCode: code, message: String(localized: "语音合成失败"))
        }
        return data
    }

    // MARK: - Workspace Trust (Antigravity 2.33.0)

    public func fetchProjectTrustStatus(cascadeId: String? = nil, projectId: String? = nil, baseURL: URL) async throws -> ProjectTrustStatusResponse {
        var params: [String] = []
        if let projectId, !projectId.isEmpty {
            let q = Self.encodeQueryValue(projectId)
            params.append("projectId=\(q)")
        }
        if let cascadeId, !cascadeId.isEmpty {
            let q = Self.encodeQueryValue(cascadeId)
            params.append("cascadeId=\(q)")
        }
        let path = params.isEmpty ? "gateway/projects/trust" : "gateway/projects/trust?\(params.joined(separator: "&"))"
        return try await p3Get(pathAndQuery: path, baseURL: baseURL, timeout: 10)
    }

    public func setWorkspaceTrust(cascadeId: String? = nil, projectId: String? = nil, trusted: Bool = true, baseURL: URL) async throws -> ProjectTrustStatusResponse {
        var payload: [String: JSONValue] = ["trusted": .bool(trusted)]
        if let projectId, !projectId.isEmpty { payload["projectId"] = .string(projectId) }
        if let cascadeId, !cascadeId.isEmpty { payload["cascadeId"] = .string(cascadeId) }
        return try await p3PostJSON(path: "gateway/projects/trust", payload: payload, baseURL: baseURL, timeout: 15)
    }

    // MARK: - GitHub Pull Requests Lookup

    public func fetchGitHubPullRequests(urls: [String], baseURL: URL) async throws -> [GitPullRequestItem] {
        guard !urls.isEmpty else { return [] }
        let res: GitHubPullRequestsBatchResponse = try await p3PostJSON(
            path: "gateway/github/pull-requests",
            payload: ["urls": .array(urls.map { .string($0) })],
            baseURL: baseURL,
            timeout: 10
        )
        return res.pullRequests ?? []
    }

    // MARK: - GitHub Actions CI Runs & Watch Subscription

    public func fetchGitHubActionsRuns(
        cascadeId: String,
        urls: [String] = [],
        refresh: Bool = false,
        baseURL: URL
    ) async throws -> [CIRunItem] {
        var payload: [String: JSONValue] = [
            "cascadeId": .string(cascadeId),
            "refresh": .bool(refresh)
        ]
        if !urls.isEmpty {
            payload["urls"] = .array(urls.map { .string($0) })
        }
        let res: GitHubActionsRunsResponse = try await p3PostJSON(
            path: "gateway/github/actions/runs",
            payload: payload,
            baseURL: baseURL,
            timeout: 12
        )
        return res.runs ?? []
    }

    public func toggleGitHubActionsWatch(
        run: CIRunItem,
        cascadeId: String,
        enabled: Bool? = nil,
        autoWatchRepo: Bool? = nil,
        baseURL: URL
    ) async throws -> GitHubActionsWatchResponse {
        var payload: [String: JSONValue] = [
            "host": .string(run.normalizedHost),
            "owner": .string(run.owner),
            "repo": .string(run.repo),
            "runId": .int(Int(run.runId)),
            "cascadeId": .string(cascadeId)
        ]
        if let enabled {
            payload["enabled"] = .bool(enabled)
        }
        if let autoWatchRepo {
            payload["autoWatchRepo"] = .bool(autoWatchRepo)
        }
        return try await p3PostJSON(
            path: "gateway/github/actions/watch",
            payload: payload,
            baseURL: baseURL,
            timeout: 10
        )
    }

    // MARK: - /btw Side Questions

    private struct BtwStartRequest: Encodable {
        let parentCascadeId: String
        let question: String
        let quote: String?
        let stepIndex: Int?
        let model: String?
        let media: [MediaDataPayload]?
        let attachments: [AttachmentRef]?
        let mediaAttachmentIds: [String]?
        let contextItems: [ContextMentionItem]?
    }

    private struct BtwReplyRequest: Encodable {
        let cascadeId: String
        let message: String
        let model: String?
        let media: [MediaDataPayload]?
        let attachments: [AttachmentRef]?
        let mediaAttachmentIds: [String]?
        let contextItems: [ContextMentionItem]?
    }

    public func startBtwSideQuestion(
        parentCascadeId: String,
        question: String,
        quote: String? = nil,
        stepIndex: Int? = nil,
        model: String? = nil,
        images: [Data]? = nil,
        attachmentIds: [String]? = nil,
        mediaAttachmentIds: [String]? = nil,
        contextItems: [ContextMentionItem]? = nil,
        clientMessageId: String = UUID().uuidString,
        baseURL: URL
    ) async throws -> BtwStartResponse {
        let mediaPayloads = (images?.isEmpty == false)
            ? images?.map { data in
                MediaDataPayload(
                    inlineData: data.base64EncodedString(),
                    mimeType: ImageAttachmentRecoveryPolicy.detectImageMimeAndExtension(for: data).mimeType
                )
            }
            : nil
        let attRefs = (attachmentIds?.isEmpty == false)
            ? attachmentIds?.map { AttachmentRef(id: $0) }
            : nil
        let cleanMediaIds = (mediaAttachmentIds?.isEmpty == false) ? mediaAttachmentIds : nil
        let ctxPayloads = (contextItems?.isEmpty == false) ? contextItems : nil
        let req = BtwStartRequest(
            parentCascadeId: parentCascadeId,
            question: question,
            quote: (quote?.isEmpty == false) ? quote : nil,
            stepIndex: (stepIndex ?? -1) >= 0 ? stepIndex : nil,
            model: (model?.isEmpty == false) ? model : nil,
            media: mediaPayloads,
            attachments: attRefs,
            mediaAttachmentIds: cleanMediaIds,
            contextItems: ctxPayloads
        )
        let btwTimeout: TimeInterval = (mediaPayloads != nil || attRefs != nil || cleanMediaIds != nil)
            ? Self.sendMessageMediaTimeout
            : 30
        return try await p3PostEncodable(
            path: "gateway/btw/start",
            body: req,
            baseURL: baseURL,
            timeout: btwTimeout,
            extraHeaders: ["X-Client-Message-Id": clientMessageId]
        )
    }

    public func replyBtwSideQuestion(
        cascadeId: String,
        message: String,
        model: String? = nil,
        images: [Data]? = nil,
        attachmentIds: [String]? = nil,
        mediaAttachmentIds: [String]? = nil,
        contextItems: [ContextMentionItem]? = nil,
        clientMessageId: String = UUID().uuidString,
        baseURL: URL
    ) async throws {
        let mediaPayloads = (images?.isEmpty == false)
            ? images?.map { data in
                MediaDataPayload(
                    inlineData: data.base64EncodedString(),
                    mimeType: ImageAttachmentRecoveryPolicy.detectImageMimeAndExtension(for: data).mimeType
                )
            }
            : nil
        let attRefs = (attachmentIds?.isEmpty == false)
            ? attachmentIds?.map { AttachmentRef(id: $0) }
            : nil
        let cleanMediaIds = (mediaAttachmentIds?.isEmpty == false) ? mediaAttachmentIds : nil
        let ctxPayloads = (contextItems?.isEmpty == false) ? contextItems : nil
        let req = BtwReplyRequest(
            cascadeId: cascadeId,
            message: message,
            model: (model?.isEmpty == false) ? model : nil,
            media: mediaPayloads,
            attachments: attRefs,
            mediaAttachmentIds: cleanMediaIds,
            contextItems: ctxPayloads
        )
        let btwTimeout: TimeInterval = (mediaPayloads != nil || attRefs != nil || cleanMediaIds != nil)
            ? Self.sendMessageMediaTimeout
            : 30
        let _: P3OkResponse = try await p3PostEncodable(
            path: "gateway/btw/reply",
            body: req,
            baseURL: baseURL,
            timeout: btwTimeout,
            extraHeaders: ["X-Client-Message-Id": clientMessageId]
        )
    }

    public func listBtwSideQuestions(cascadeId: String, baseURL: URL) async throws -> [BtwSideQuestionEntry] {
        let q = Self.encodeQueryValue(cascadeId)
        let res: BtwListResponse = try await p3Get(pathAndQuery: "gateway/btw/list?cascadeId=\(q)", baseURL: baseURL, timeout: 10)
        return res.items ?? []
    }

    public func fetchBtwStatus(cascadeId: String, baseURL: URL) async throws -> BtwStatusResponse {
        let q = Self.encodeQueryValue(cascadeId)
        return try await p3Get(pathAndQuery: "gateway/btw/status?cascadeId=\(q)", baseURL: baseURL, timeout: 15)
    }
}
