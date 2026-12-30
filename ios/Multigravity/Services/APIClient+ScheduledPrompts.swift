import Foundation

extension APIClient {
    /// Fetch all scheduled prompts for one cascade (or all cascades when cascadeId is nil/empty).
    public func fetchScheduledPrompts(
        cascadeId: String? = nil,
        baseURL: URL
    ) async throws -> ScheduledPromptsResponse {
        var comps = URLComponents(
            url: baseURL.appendingPathComponent("gateway/scheduled-prompts"),
            resolvingAgainstBaseURL: false
        )
        if let cid = cascadeId?.trimmingCharacters(in: .whitespacesAndNewlines), !cid.isEmpty {
            comps?.queryItems = [URLQueryItem(name: "cascadeId", value: cid)]
        }
        guard let url = comps?.url else {
            throw APIError.invalidURL
        }
        var request = URLRequest(url: url)
        request.httpMethod = "GET"
        request.timeoutInterval = 12.0
        let (data, response) = try await transport.send(request: request)
        guard let http = response as? HTTPURLResponse, (200...299).contains(http.statusCode) else {
            let msg = String(data: data, encoding: .utf8) ?? "Failed to fetch scheduled prompts"
            throw APIError.serverError(statusCode: (response as? HTTPURLResponse)?.statusCode ?? 500, message: msg)
        }
        return try JSONDecoder().decode(ScheduledPromptsResponse.self, from: data)
    }

    /// Create a gateway-persisted one-shot scheduled prompt inside an existing or new/fresh conversation.
    public func createScheduledPrompt(
        cascadeId: String,
        deliverAtMs: Int64,
        triggerKind: String,
        text: String,
        model: String?,
        targetModelName: String?,
        images: [Data] = [],
        attachmentIds: [String] = [],
        mediaAttachmentIds: [String] = [],
        contextItems: [ContextMentionItem] = [],
        slashCommands: [SlashCommandOption] = [],
        draftScopeKey: String? = nil,
        createNew: Bool = false,
        workspaceUri: String? = nil,
        projectId: String? = nil,
        cloud: Bool = false,
        backend: String? = nil,
        baseURL: URL
    ) async throws -> ScheduledPromptItem {
        let endpoint = baseURL.appendingPathComponent("gateway/scheduled-prompts")
        var request = URLRequest(url: endpoint)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.setValue(AppUILanguage.current.rawValue, forHTTPHeaderField: "X-Mgy-Lang")
        request.timeoutInterval = 25.0

        var body: [String: Any] = [
            "deliverAtMs": deliverAtMs,
            "triggerKind": triggerKind
        ]
        let cleanCid = cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        if createNew || cleanCid.isEmpty {
            body["createNew"] = true
            if let ws = workspaceUri?.trimmingCharacters(in: .whitespacesAndNewlines) {
                body["workspaceUri"] = ws
            }
            if let pid = projectId?.trimmingCharacters(in: .whitespacesAndNewlines), !pid.isEmpty {
                body["projectId"] = pid
            }
            if cloud {
                body["cloud"] = true
            }
            if let bk = backend?.trimmingCharacters(in: .whitespacesAndNewlines), !bk.isEmpty {
                body["backend"] = bk
            }
        } else {
            body["cascadeId"] = cleanCid
        }

        var items: [[String: Any]] = []
        for cmd in slashCommands {
            items.append([
                "item": [
                    "slashCommand": [
                        "info": ["name": cmd.name]
                    ]
                ]
            ])
        }
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        if !trimmed.isEmpty {
            items.append(["text": trimmed])
            body["text"] = trimmed
        }
        if !items.isEmpty {
            body["items"] = items
        }

        if let m = model?.trimmingCharacters(in: .whitespacesAndNewlines), !m.isEmpty {
            body["model"] = m
        }
        if let mn = targetModelName?.trimmingCharacters(in: .whitespacesAndNewlines), !mn.isEmpty {
            body["targetModelName"] = mn
        }
        if !mediaAttachmentIds.isEmpty {
            body["mediaAttachmentIds"] = mediaAttachmentIds
        } else if !images.isEmpty {
            body["media"] = images.map { data in
                [
                    "inlineData": data.base64EncodedString(),
                    "mimeType": ImageAttachmentRecoveryPolicy.detectImageMimeAndExtension(for: data).mimeType
                ]
            }
        }
        if !attachmentIds.isEmpty {
            body["attachments"] = attachmentIds.map { ["id": $0] }
        }
        if !contextItems.isEmpty,
           let ctxData = try? JSONEncoder().encode(contextItems),
           let ctxArr = try? JSONSerialization.jsonObject(with: ctxData) as? [[String: Any]] {
            body["contextItems"] = ctxArr
        }
        if let scope = draftScopeKey?.trimmingCharacters(in: .whitespacesAndNewlines), !scope.isEmpty {
            body["draftScopeKey"] = scope
        }

        request.httpBody = try JSONSerialization.data(withJSONObject: body)
        let (data, response) = try await transport.send(request: request)
        guard let http = response as? HTTPURLResponse else {
            throw APIError.serverError(statusCode: 500, message: "Invalid HTTP response")
        }
        if !(200...299).contains(http.statusCode) {
            let decodedErr = (try? JSONDecoder().decode(ScheduledPromptMutationResponse.self, from: data))?.error
            let fallback = String(data: data, encoding: .utf8) ?? "Failed to schedule prompt"
            throw APIError.serverError(statusCode: http.statusCode, message: decodedErr ?? fallback)
        }
        let res = try JSONDecoder().decode(ScheduledPromptMutationResponse.self, from: data)
        guard let item = res.item else {
            throw APIError.serverError(statusCode: 500, message: "Gateway returned empty scheduled item")
        }
        return item
    }

    private static func validatedScheduledPromptURL(
        baseURL: URL,
        id: String,
        trailingSegment: String? = nil,
        cascadeId: String
    ) throws -> URL {
        let cleanId = id.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cleanId.isEmpty,
              cleanId != ".",
              cleanId != "..",
              cleanId.utf8.count <= 128,
              !cleanId.contains("/"),
              !cleanId.contains("\\"),
              !cleanId.contains("?"),
              !cleanId.contains("#"),
              !cleanId.contains("%"),
              cleanId.unicodeScalars.allSatisfy({ $0.value >= 0x21 && $0.value != 0x7F }) else {
            throw APIError.invalidURL
        }
        var target = baseURL
            .appendingPathComponent("gateway/scheduled-prompts")
            .appendingPathComponent(cleanId)
        if let trailingSegment, !trailingSegment.isEmpty {
            target = target.appendingPathComponent(trailingSegment)
        }
        var comps = URLComponents(url: target, resolvingAgainstBaseURL: false)
        if !cascadeId.isEmpty {
            comps?.queryItems = [URLQueryItem(name: "cascadeId", value: cascadeId)]
        }
        guard let url = comps?.url else {
            throw APIError.invalidURL
        }
        return url
    }

    /// Edit prompt text, model, and/or reschedule deliverAtMs (also reactivates missed/failed items).
    public func updateScheduledPrompt(
        id: String,
        cascadeId: String,
        text: String? = nil,
        deliverAtMs: Int64? = nil,
        triggerKind: String? = nil,
        model: String? = nil,
        targetModelName: String? = nil,
        baseURL: URL
    ) async throws -> ScheduledPromptItem {
        let url = try Self.validatedScheduledPromptURL(
            baseURL: baseURL,
            id: id,
            cascadeId: cascadeId
        )
        var request = URLRequest(url: url)
        request.httpMethod = "PUT"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.setValue(AppUILanguage.current.rawValue, forHTTPHeaderField: "X-Mgy-Lang")
        request.timeoutInterval = 15.0

        var body: [String: Any] = [:]
        if let text { body["text"] = text }
        if let deliverAtMs { body["deliverAtMs"] = deliverAtMs }
        if let triggerKind { body["triggerKind"] = triggerKind }
        if let model { body["model"] = model }
        if let targetModelName { body["targetModelName"] = targetModelName }

        request.httpBody = try JSONSerialization.data(withJSONObject: body)
        let (data, response) = try await transport.send(request: request)
        guard let http = response as? HTTPURLResponse, (200...299).contains(http.statusCode) else {
            let decodedErr = (try? JSONDecoder().decode(ScheduledPromptMutationResponse.self, from: data))?.error
            let fallback = String(data: data, encoding: .utf8) ?? "Failed to update scheduled prompt"
            throw APIError.serverError(statusCode: (response as? HTTPURLResponse)?.statusCode ?? 500, message: decodedErr ?? fallback)
        }
        let res = try JSONDecoder().decode(ScheduledPromptMutationResponse.self, from: data)
        guard let item = res.item else {
            throw APIError.serverError(statusCode: 500, message: "Gateway returned empty scheduled item")
        }
        return item
    }

    /// Dispatch a scheduled/missed/failed prompt immediately. Returns the resolved cascadeId (may differ if a dropped 0-step shell was recreated).
    @discardableResult
    public func sendScheduledPromptNow(
        id: String,
        cascadeId: String,
        baseURL: URL
    ) async throws -> String? {
        let url = try Self.validatedScheduledPromptURL(
            baseURL: baseURL,
            id: id,
            trailingSegment: "send-now",
            cascadeId: cascadeId
        )
        var request = URLRequest(url: url)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.setValue(AppUILanguage.current.rawValue, forHTTPHeaderField: "X-Mgy-Lang")
        request.httpBody = Data("{}".utf8)
        request.timeoutInterval = 30.0
        let (data, response) = try await transport.send(request: request)
        guard let http = response as? HTTPURLResponse, (200...299).contains(http.statusCode) else {
            let decodedErr = (try? JSONDecoder().decode(ScheduledPromptMutationResponse.self, from: data))?.error
            let fallback = String(data: data, encoding: .utf8) ?? "Failed to send scheduled prompt"
            throw APIError.serverError(statusCode: (response as? HTTPURLResponse)?.statusCode ?? 500, message: decodedErr ?? fallback)
        }
        let res = try? JSONDecoder().decode(ScheduledPromptMutationResponse.self, from: data)
        return res?.cascadeId
    }

    /// Cancel and delete a scheduled prompt on the gateway.
    public func deleteScheduledPrompt(
        id: String,
        cascadeId: String,
        baseURL: URL
    ) async throws {
        let url = try Self.validatedScheduledPromptURL(
            baseURL: baseURL,
            id: id,
            cascadeId: cascadeId
        )
        var request = URLRequest(url: url)
        request.httpMethod = "DELETE"
        request.timeoutInterval = 12.0
        let (data, response) = try await transport.send(request: request)
        guard let http = response as? HTTPURLResponse, (200...299).contains(http.statusCode) || http.statusCode == 404 else {
            let msg = String(data: data, encoding: .utf8) ?? "Failed to cancel scheduled prompt"
            throw APIError.serverError(statusCode: (response as? HTTPURLResponse)?.statusCode ?? 500, message: msg)
        }
    }
}
