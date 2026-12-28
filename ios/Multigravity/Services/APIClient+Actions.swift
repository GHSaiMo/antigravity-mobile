import Foundation

private nonisolated struct JetboxWriteStateRequest: Encodable, Sendable {
    nonisolated struct AppState: Encodable, Sendable {
        let lastSelectedAgentModel: String
    }
    let appState: AppState
}

extension APIClient {
    internal static let sendMessageDefaultTimeout: TimeInterval = 30.0
    internal static let sendMessageMediaTimeout: TimeInterval = 180.0

    internal static func sendMessageRPCTimeout(
        text: String,
        images: [Data]?,
        attachmentIds: [String]?
    ) -> TimeInterval {
        let hasImages = images?.isEmpty == false
        let hasAttachments = attachmentIds?.isEmpty == false
        let hasEmbeddedAttachmentBlock = AttachmentRules.hasAttachmentBlock(in: text)
        if hasImages || hasAttachments || hasEmbeddedAttachmentBlock {
            return sendMessageMediaTimeout
        }
        return sendMessageDefaultTimeout
    }

    public nonisolated static func isMissingInboxAttachmentError(_ error: Error) -> Bool {
        if case APIError.serverError(let statusCode, let message) = error, statusCode == 400 || statusCode == 404 {
            return ImageAttachmentRecoveryPolicy.isMissingInboxAttachmentMessage(message)
        }
        return ImageAttachmentRecoveryPolicy.isMissingInboxAttachmentMessage(error.localizedDescription)
    }

    // Send a message to cascade
    public func sendMessage(
        cascadeId: String,
        text: String,
        model: String? = nil,
        images: [Data]? = nil,
        deliveryStrategy: Int? = nil,
        cascadeConfigRaw: String? = nil,
        clientMessageId: String? = nil,
        supersedesClientMessageId: String? = nil,
        supersedesMessageId: String? = nil,
        attachmentIds: [String]? = nil,
        mediaAttachmentIds: [String]? = nil,
        slashCommands: [String]? = nil,
        contextItems: [ContextMentionItem]? = nil,
        draftScopeKey: String? = nil,
        useCloudDraft: Bool = false,
        draftRev: UInt64? = nil,
        baseURL: URL
    ) async throws {
        var headers: [String: String] = [:]
        if let cmid = clientMessageId, !cmid.isEmpty {
            headers["X-Client-Message-Id"] = cmid
        }
        if let scid = supersedesClientMessageId?.trimmingCharacters(in: .whitespacesAndNewlines), !scid.isEmpty {
            headers["X-Supersedes-Client-Message-Id"] = scid
        }
        if let smid = supersedesMessageId?.trimmingCharacters(in: .whitespacesAndNewlines), !smid.isEmpty, !smid.hasPrefix("queue-") {
            headers["X-Supersedes-Message-Id"] = smid
        }
        if let m = model, !m.isEmpty {
            headers["X-Antigravity-Model"] = m
        }
        if deliveryStrategy == 2, await MainActor.run(body: { AppSettings.shared.managedQueueMergeEnabled }) {
            headers["X-Mgy-Queue-Aware"] = "1"
        }
        let rpcTimeout = Self.sendMessageRPCTimeout(
            text: text,
            images: images,
            attachmentIds: (attachmentIds?.isEmpty == false) ? attachmentIds : mediaAttachmentIds
        )

        // Cloud-draft direct send fast path: when the draft text + attachments are already synced on
        // the gateway, send a ~200-byte trigger (`useCloudDraft: true` + `draftScopeKey` + `draftRev`)
        // and let the gateway hydrate text & attachments directly from host SSD. On 409 draft_stale
        // (e.g. concurrent edit), transparently fall back once to the standard full payload.
        if useCloudDraft,
           let scope = draftScopeKey?.trimmingCharacters(in: .whitespacesAndNewlines),
           !scope.isEmpty,
           (slashCommands?.isEmpty ?? true) {
            let cloudReq = SendUserCascadeMessageRequest(
                cascadeId: cascadeId,
                text: "",
                model: model,
                images: nil,
                media: nil,
                deliveryStrategy: deliveryStrategy,
                cascadeConfigRaw: cascadeConfigRaw,
                attachments: nil,
                mediaAttachmentIds: nil,
                slashCommands: nil,
                contextItems: contextItems,
                draftScopeKey: scope,
                useCloudDraft: true,
                draftRev: draftRev
            )
            do {
                let _: EmptyResponse = try await rpc(
                    method: "SendUserCascadeMessage",
                    body: cloudReq,
                    baseURL: baseURL,
                    additionalHeaders: headers.isEmpty ? nil : headers,
                    timeoutInterval: rpcTimeout
                )
                return
            } catch APIError.serverError(let statusCode, let body) where (statusCode == 409 && !body.localizedCaseInsensitiveContains("draft_in_flight"))
                || (statusCode == 400 && ImageAttachmentRecoveryPolicy.isMissingInboxAttachmentMessage(body)) {
                // Cloud draft rev changed, cleared (409 draft_stale), or referenced an expired Inbox file:
                // fall through to standard payload seamlessly. Never bypass 409 draft_in_flight.
            }
        }

        // Only media[] is stored by language_server (and read by the model); sending the legacy
        // images[] copy as well would double the upload. Already-uploaded draft photos travel as
        // lightweight mediaAttachmentIds[] and are hydrated on the gateway host from Inbox SSD.
        let mediaPayloads = images?.isEmpty == false ? images?.map { data in
            MediaDataPayload(
                inlineData: data.base64EncodedString(),
                mimeType: ImageAttachmentRecoveryPolicy.detectImageMimeAndExtension(for: data).mimeType
            )
        } : nil
        let req = SendUserCascadeMessageRequest(
            cascadeId: cascadeId,
            text: text,
            model: model,
            images: nil,
            media: mediaPayloads,
            deliveryStrategy: deliveryStrategy,
            cascadeConfigRaw: cascadeConfigRaw,
            attachments: attachmentIds?.isEmpty == false ? attachmentIds?.map { AttachmentRef(id: $0) } : nil,
            mediaAttachmentIds: mediaAttachmentIds?.isEmpty == false ? mediaAttachmentIds : nil,
            slashCommands: slashCommands,
            contextItems: contextItems,
            draftScopeKey: draftScopeKey
        )
        let _: EmptyResponse = try await rpc(
            method: "SendUserCascadeMessage",
            body: req,
            baseURL: baseURL,
            additionalHeaders: headers.isEmpty ? nil : headers,
            timeoutInterval: rpcTimeout
        )
    }

    public nonisolated struct QueueModeState: Sendable, Equatable {
        public let deliveryStrategy: String
        public let enabled: Bool
        public let supportsDeliveryStrategy: Bool

        public init(deliveryStrategy: String, enabled: Bool, supportsDeliveryStrategy: Bool = true) {
            self.deliveryStrategy = deliveryStrategy
            self.enabled = enabled
            self.supportsDeliveryStrategy = supportsDeliveryStrategy
        }
    }

    public nonisolated struct VoiceSettingsState: Sendable, Equatable {
        public let voiceName: String
        public let availableVoices: [String]
        public let supported: Bool
        public let explicit: Bool

        public init(voiceName: String, availableVoices: [String], supported: Bool = true, explicit: Bool = false) {
            self.voiceName = voiceName
            self.availableVoices = availableVoices
            self.supported = supported
            self.explicit = explicit
        }
    }

    public nonisolated static func isLegacyDeliveryStrategyUnsupportedError(statusCode: Int, responseBody: String) -> Bool {
        if statusCode == 404 || statusCode == 405 || statusCode == 501 {
            return true
        }
        if statusCode == 400 {
            let lower = responseBody.lowercased()
            if lower.contains("cascadeid") || lower.contains("invalid mode") || lower.contains("invalid queue mode") {
                return true
            }
        }
        return false
    }

    public func fetchQueueModeState(baseURL: URL) async throws -> QueueModeState {
        struct QueueModeStatusResponse: Decodable {
            let deliveryStrategy: String?
            let enabled: Bool?
        }
        let endpoint = baseURL.appendingPathComponent("gateway/queue-mode")
        var request = URLRequest(url: endpoint)
        request.httpMethod = "GET"
        request.timeoutInterval = 10.0
        let (data, response) = try await transport.send(request: request)
        guard let http = response as? HTTPURLResponse, (200...299).contains(http.statusCode) else {
            throw APIError.serverError(statusCode: (response as? HTTPURLResponse)?.statusCode ?? 500, message: "Failed to fetch queue mode state")
        }
        if let decoded = try? JSONDecoder().decode(QueueModeStatusResponse.self, from: data) {
            let raw = (decoded.deliveryStrategy ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            let supported = !raw.isEmpty
            let strategy = (raw == "immediate") ? "immediate" : "queue"
            return QueueModeState(deliveryStrategy: strategy, enabled: decoded.enabled ?? false, supportsDeliveryStrategy: supported)
        }
        return QueueModeState(deliveryStrategy: "queue", enabled: false, supportsDeliveryStrategy: false)
    }

    public func setMessageDeliveryStrategy(_ strategy: String, baseURL: URL) async throws -> QueueModeState {
        let normalized = (strategy == "immediate") ? "immediate" : "queue"
        struct DeliveryStrategyRequest: Encodable {
            let deliveryStrategy: String
        }
        struct DeliveryStrategyResponse: Decodable {
            let deliveryStrategy: String?
            let enabled: Bool?
        }
        let endpoint = baseURL.appendingPathComponent("gateway/queue-mode")
        var request = URLRequest(url: endpoint)
        request.httpMethod = "PUT"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try Self.sharedEncoder.encode(DeliveryStrategyRequest(deliveryStrategy: normalized))
        request.timeoutInterval = 12.0
        let (data, response) = try await transport.send(request: request)
        guard let http = response as? HTTPURLResponse else {
            throw APIError.serverError(statusCode: 500, message: "Failed to update message delivery strategy")
        }
        guard (200...299).contains(http.statusCode) else {
            let bodyText = String(data: data, encoding: .utf8) ?? ""
            if Self.isLegacyDeliveryStrategyUnsupportedError(statusCode: http.statusCode, responseBody: bodyText) {
                throw APIError.serverError(statusCode: 501, message: "deliveryStrategy_unsupported")
            }
            let detail = bodyText.trimmingCharacters(in: .whitespacesAndNewlines)
            throw APIError.serverError(
                statusCode: http.statusCode,
                message: detail.isEmpty ? "Failed to update message delivery strategy" : detail
            )
        }
        if let decoded = try? JSONDecoder().decode(DeliveryStrategyResponse.self, from: data) {
            let raw = (decoded.deliveryStrategy ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            if raw.isEmpty {
                throw APIError.serverError(statusCode: 501, message: "deliveryStrategy_unsupported")
            }
            let confirmedStrategy = (raw == "immediate") ? "immediate" : (raw == "queue" ? "queue" : normalized)
            return QueueModeState(deliveryStrategy: confirmedStrategy, enabled: decoded.enabled ?? false, supportsDeliveryStrategy: true)
        }
        throw APIError.serverError(statusCode: 501, message: "deliveryStrategy_unsupported")
    }

    private nonisolated static func decodeVoiceSettingsResponse(_ data: Data, fallbackVoice: String = "Fola") -> VoiceSettingsState {
        struct RawVoiceSettingsResponse: Decodable {
            let voiceName: String?
            let availableVoices: [String]?
            let supported: Bool?
            let explicit: Bool?
        }
        let defaultVoices = ["Arlo", "Cleo", "Finn", "Fola", "Gero", "Lora", "Neno", "Olin", "Tari"]
        if let decoded = try? JSONDecoder().decode(RawVoiceSettingsResponse.self, from: data) {
            let rawVoice = (decoded.voiceName ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            let voice = rawVoice.isEmpty ? fallbackVoice : rawVoice
            var voices = (decoded.availableVoices ?? [])
                .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
                .filter { !$0.isEmpty }
            if voices.isEmpty {
                voices = defaultVoices
            }
            if !voices.contains(where: { $0.caseInsensitiveCompare(voice) == .orderedSame }) {
                voices.append(voice)
            }
            return VoiceSettingsState(
                voiceName: voice,
                availableVoices: voices,
                supported: decoded.supported ?? true,
                explicit: decoded.explicit ?? false
            )
        }
        return VoiceSettingsState(voiceName: fallbackVoice, availableVoices: defaultVoices, supported: true, explicit: false)
    }

    public func fetchVoiceSettings(baseURL: URL) async throws -> VoiceSettingsState {
        let endpoint = baseURL.appendingPathComponent("gateway/voice/settings")
        var request = URLRequest(url: endpoint)
        request.httpMethod = "GET"
        request.timeoutInterval = 10.0
        let (data, response) = try await transport.send(request: request)
        guard let http = response as? HTTPURLResponse else {
            throw APIError.serverError(statusCode: 500, message: "Failed to fetch voice settings")
        }
        if http.statusCode == 404 || http.statusCode == 405 || http.statusCode == 501 {
            throw APIError.serverError(statusCode: 501, message: "voiceSettings_unsupported")
        }
        guard (200...299).contains(http.statusCode) else {
            throw APIError.serverError(statusCode: http.statusCode, message: "Failed to fetch voice settings")
        }
        return Self.decodeVoiceSettingsResponse(data)
    }

    public func setVoiceName(_ voiceName: String, baseURL: URL) async throws -> VoiceSettingsState {
        let clean = voiceName.trimmingCharacters(in: .whitespacesAndNewlines)
        struct VoiceNameRequest: Encodable {
            let voiceName: String
        }
        let endpoint = baseURL.appendingPathComponent("gateway/voice/settings")
        var request = URLRequest(url: endpoint)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try Self.sharedEncoder.encode(VoiceNameRequest(voiceName: clean))
        request.timeoutInterval = 12.0
        let (data, response) = try await transport.send(request: request)
        guard let http = response as? HTTPURLResponse else {
            throw APIError.serverError(statusCode: 500, message: "Failed to update voice settings")
        }
        if http.statusCode == 404 || http.statusCode == 405 || http.statusCode == 501 {
            throw APIError.serverError(statusCode: 501, message: "voiceSettings_unsupported")
        }
        guard (200...299).contains(http.statusCode) else {
            let detail = (String(data: data, encoding: .utf8) ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            throw APIError.serverError(statusCode: http.statusCode, message: detail.isEmpty ? "Failed to update voice settings" : detail)
        }
        return Self.decodeVoiceSettingsResponse(data, fallbackVoice: clean)
    }

    public func fetchManagedQueueEnabled(baseURL: URL) async throws -> Bool {
        try await fetchQueueModeState(baseURL: baseURL).enabled
    }

    public func setManagedQueueEnabled(_ enabled: Bool, baseURL: URL) async throws -> Bool {
        struct ManagedQueueEnableRequest: Encodable {
            let enabled: Bool
        }
        struct ManagedQueueEnableResponse: Decodable {
            let enabled: Bool?
        }
        let endpoint = baseURL.appendingPathComponent("gateway/queue-mode")
        var request = URLRequest(url: endpoint)
        request.httpMethod = "PUT"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try Self.sharedEncoder.encode(ManagedQueueEnableRequest(enabled: enabled))
        request.timeoutInterval = 12.0
        let (data, response) = try await transport.send(request: request)
        guard let http = response as? HTTPURLResponse, (200...299).contains(http.statusCode) else {
            throw APIError.serverError(statusCode: (response as? HTTPURLResponse)?.statusCode ?? 500, message: "Failed to update managed queue enabled state")
        }
        if let decoded = try? JSONDecoder().decode(ManagedQueueEnableResponse.self, from: data), let confirmed = decoded.enabled {
            return confirmed
        }
        return enabled
    }

    public func setQueueMode(cascadeId: String, mode: String, baseURL: URL) async throws -> String {
        struct QueueModeRequest: Encodable {
            let cascadeId: String
            let mode: String
        }
        struct QueueModeResponse: Decodable {
            let mode: String?
        }
        let endpoint = baseURL.appendingPathComponent("gateway/queue-mode")
        var request = URLRequest(url: endpoint)
        request.httpMethod = "PUT"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try Self.sharedEncoder.encode(QueueModeRequest(cascadeId: cascadeId, mode: mode))
        request.timeoutInterval = 12.0
        let (data, response) = try await transport.send(request: request)
        guard let http = response as? HTTPURLResponse, (200...299).contains(http.statusCode) else {
            throw APIError.serverError(statusCode: (response as? HTTPURLResponse)?.statusCode ?? 500, message: "Failed to update queue mode")
        }
        if let decoded = try? JSONDecoder().decode(QueueModeResponse.self, from: data), let m = decoded.mode, !m.isEmpty {
            return m
        }
        return mode
    }

    public struct ManagedQueueDispatchResult: Decodable, Sendable {
        public let ok: Bool?
        public let found: Bool?
        public let dispatchedCount: Int?
        public let mergedText: String?
        public let clientMessageId: String?
    }

    /// Instant non-blocking dispatch of managed queued messages ("all" merged or a single "item").
    /// Returns nil when HTTP 404 (no managed entries found on gateway, e.g. upstream-native queue item).
    public func dispatchManagedQueue(
        cascadeId: String,
        scope: String,
        itemId: String? = nil,
        clientMessageId: String? = nil,
        dispatchClientMessageId: String? = nil,
        baseURL: URL
    ) async throws -> ManagedQueueDispatchResult? {
        struct DispatchRequest: Encodable {
            let cascadeId: String
            let scope: String
            let itemId: String?
            let clientMessageId: String?
            let dispatchClientMessageId: String?
        }
        let endpoint = baseURL.appendingPathComponent("gateway/queue-mode/dispatch")
        var request = URLRequest(url: endpoint)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try Self.sharedEncoder.encode(DispatchRequest(
            cascadeId: cascadeId,
            scope: scope,
            itemId: itemId,
            clientMessageId: clientMessageId,
            dispatchClientMessageId: dispatchClientMessageId
        ))
        request.timeoutInterval = 15.0
        let (data, response) = try await transport.send(request: request)
        guard let http = response as? HTTPURLResponse else {
            throw APIError.serverError(statusCode: 500, message: "Invalid HTTP response")
        }
        if http.statusCode == 404 {
            return nil
        }
        guard (200...299).contains(http.statusCode) else {
            throw APIError.serverError(statusCode: http.statusCode, message: "Failed to dispatch queued messages")
        }
        return try JSONDecoder().decode(ManagedQueueDispatchResult.self, from: data)
    }
    
    // Switch active model in upstream Language Server via JetboxWriteState
    public func switchModel(to modelEnum: String, cascadeId: String? = nil, baseURL: URL) async throws {
        var headers: [String: String] = [:]
        if let cid = cascadeId, !cid.isEmpty {
            headers["X-Cascade-Id"] = cid
        }
        let req = JetboxWriteStateRequest(appState: .init(lastSelectedAgentModel: modelEnum))
        let _: EmptyResponse = try await rpc(
            method: "JetboxWriteState",
            body: req,
            baseURL: baseURL,
            additionalHeaders: headers.isEmpty ? nil : headers
        )
    }
    
    // Proceed with an artifact review/plan
    public func proceedArtifact(cascadeId: String, artifactUri: String, model: String? = nil, cascadeConfigRaw: String? = nil, baseURL: URL) async throws {
        let comment = ArtifactCommentPayload(artifactUri: artifactUri, approvalStatus: 1, comment: "")
        let req = SendUserCascadeMessageRequest(
            cascadeId: cascadeId,
            items: [],
            model: model,
            cascadeConfigRaw: cascadeConfigRaw,
            artifactComments: [comment]
        )
        var headers: [String: String]? = nil
        if let m = model, !m.isEmpty {
            headers = ["X-Antigravity-Model": m]
        }
        let _: EmptyResponse = try await rpc(
            method: "SendUserCascadeMessage",
            body: req,
            baseURL: baseURL,
            additionalHeaders: headers,
            timeoutInterval: Self.sendMessageDefaultTimeout
        )
    }

    // Dismiss recurring Lock Screen / Dynamic Island "Action Needed" reminders for a plan awaiting Proceed
    public func dismissProceed(cascadeId: String, totalSteps: Int? = nil, baseURL: URL) async {
        let endpoint = baseURL.appendingPathComponent("gateway/cascade/proceed/dismiss")
        var request = URLRequest(url: endpoint)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.timeoutInterval = 8
        var payload: [String: Any] = ["cascadeId": cascadeId]
        if let steps = totalSteps, steps > 0 {
            payload["totalSteps"] = steps
        }
        request.httpBody = try? JSONSerialization.data(withJSONObject: payload)
        _ = try? await transport.send(request: request)
    }

    // Dismiss (ignore) or restore error, waiting/asking interaction, or plan-proceed attention reminders across devices
    public func dismissAttention(
        cascadeId: String,
        kind: String = "all",
        totalSteps: Int? = nil,
        restore: Bool = false,
        baseURL: URL
    ) async -> Bool {
        await dismissAttentionWithRev(
            cascadeId: cascadeId,
            kind: kind,
            totalSteps: totalSteps,
            restore: restore,
            baseURL: baseURL
        ) != nil
    }

    public func dismissAttentionWithRev(
        cascadeId: String,
        kind: String = "all",
        totalSteps: Int? = nil,
        restore: Bool = false,
        baseURL: URL
    ) async -> Int64? {
        let endpoint = baseURL.appendingPathComponent("gateway/cascade/attention/dismiss")
        var request = URLRequest(url: endpoint)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.timeoutInterval = 8
        var payload: [String: Any] = [
            "cascadeId": cascadeId,
            "kind": kind,
            "restore": restore
        ]
        if let steps = totalSteps, steps > 0 {
            payload["totalSteps"] = steps
        }
        request.httpBody = try? JSONSerialization.data(withJSONObject: payload)
        guard let (data, resp) = try? await transport.send(request: request),
              let http = resp as? HTTPURLResponse,
              (200...299).contains(http.statusCode) else {
            return nil
        }
        if let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
           let rev = (obj["attentionRev"] as? NSNumber)?.int64Value {
            return rev
        }
        return 0
    }
    
    // Submit user decision on a pending interaction
    public func submitInteraction(
        cascadeId: String,
        sourceCascadeId: String? = nil,
        trajectoryId: String,
        stepIndex: Int,
        expectedStepIndex: Int? = nil,
        type: String,
        optionId: String,
        scope: Int = 1,
        allow: Bool = true,
        writeInResponse: String = "",
        skipped: Bool = false,
        target: String? = nil,
        questionResponses: [QuestionResponse]? = nil,
        source: String? = nil,
        baseURL: URL
    ) async throws {
        let endpoint = baseURL.appendingPathComponent("gateway/cascade/interaction")
        var request = URLRequest(url: endpoint)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        if let cleanSource = source?.trimmingCharacters(in: .whitespacesAndNewlines), !cleanSource.isEmpty {
            request.setValue(cleanSource, forHTTPHeaderField: "X-Mgy-Interaction-Source")
        }
        request.timeoutInterval = 10
        
        let payload = InteractionSubmitRequest(
            cascadeId: cascadeId,
            sourceCascadeId: sourceCascadeId,
            trajectoryId: trajectoryId,
            stepIndex: stepIndex,
            expectedStepIndex: expectedStepIndex,
            type: type,
            optionId: optionId,
            scope: scope,
            allow: allow,
            writeInResponse: writeInResponse,
            skipped: skipped,
            target: target,
            questionResponses: questionResponses
        )
        
        request.httpBody = try JSONEncoder().encode(payload)
        
        let (data, response) = try await transport.send(request: request)
        guard let httpResp = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid HTTP response")
        }
        guard httpResp.statusCode == 200 else {
            let msg = String(data: data, encoding: .utf8) ?? "HTTP \(httpResp.statusCode)"
            throw APIError.networkError(String(localized: "提交选项失败: \(msg)"))
        }
    }
    
    // Cancel task execution
    public func cancelTask(cascadeId: String, killBackgroundTasks: Bool? = nil, baseURL: URL) async throws {
        let req = CancelCascadeInvocationRequest(cascadeId: cascadeId, killBackgroundTasks: killBackgroundTasks)
        let _: EmptyResponse = try await rpc(
            method: "CancelCascadeInvocation",
            body: req,
            baseURL: baseURL
        )
    }
    
    // Delete a queued agent message
    public func deleteAgentMessage(
        messageId: String,
        cascadeId: String,
        supersedesClientMessageId: String? = nil,
        baseURL: URL
    ) async throws {
        let req = DeleteAgentMessageRequest(messageId: messageId, recipient: cascadeId)
        var headers: [String: String]? = nil
        if let scid = supersedesClientMessageId?.trimmingCharacters(in: .whitespacesAndNewlines), !scid.isEmpty {
            headers = ["X-Supersedes-Client-Message-Id": scid]
        }
        let _: EmptyResponse = try await rpc(
            method: "DeleteAgentMessage",
            body: req,
            baseURL: baseURL,
            additionalHeaders: headers
        )
    }
    

    // Stop a running subagent (POST /gateway/subagent/stop). Only subagents are accepted by the gateway.
    public func stopSubagent(conversationId: String, baseURL: URL) async throws {
        let endpoint = baseURL.appendingPathComponent("gateway/subagent/stop")
        var request = URLRequest(url: endpoint)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try JSONSerialization.data(withJSONObject: ["conversationId": conversationId])
        request.timeoutInterval = 15

        let (data, response) = try await transport.send(request: request)
        guard let httpResp = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid response type")
        }
        guard (200...299).contains(httpResp.statusCode) else {
            let msg = String(data: data, encoding: .utf8) ?? "HTTP \(httpResp.statusCode)"
            throw APIError.serverError(statusCode: httpResp.statusCode, message: msg)
        }
    }

    // Stop / cancel a running background task step
    public func stopTask(cascadeId: String, stepIndex: Int, taskId: String, baseURL: URL) async throws {
        let endpoint = baseURL.appendingPathComponent("gateway/cascade/task/stop")
        var request = URLRequest(url: endpoint)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        
        let body: [String: Any] = [
            "cascadeId": cascadeId,
            "stepIndex": stepIndex,
            "taskId": taskId
        ]
        request.httpBody = try JSONSerialization.data(withJSONObject: body)
        request.timeoutInterval = 10
        
        let (data, response) = try await transport.send(request: request)
        guard let httpResp = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid response type")
        }
        guard (200...299).contains(httpResp.statusCode) else {
            let msg = String(data: data, encoding: .utf8) ?? "HTTP \(httpResp.statusCode)"
            throw APIError.serverError(statusCode: httpResp.statusCode, message: msg)
        }
    }
    
}
