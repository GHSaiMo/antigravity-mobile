import Foundation

/// Side-effect-free gateway API helpers using an explicit `GatewayRequestContext`,
/// enabling lock-screen notification actions and Live Activity intents to act on ANY paired gateway
/// (even an inactive one) without disturbing the foreground active gateway.
extension APIClient {
    private func resolveReachableBaseURL(for context: GatewayRequestContext) -> URL? {
        return context.candidateURLs(
            isCellular: !NetworkStatus.shared.isDirectWifi,
            allowVpnLan: NetworkStatus.shared.isVpnActive
        ).first
    }

    public func fetchMessages(
        cascadeId: String,
        limit: Int = 5,
        context: GatewayRequestContext
    ) async throws -> FetchMessagesResult {
        let candidates = context.candidateURLs(
            isCellular: !NetworkStatus.shared.isDirectWifi,
            allowVpnLan: NetworkStatus.shared.isVpnActive
        )
        guard !candidates.isEmpty else {
            throw APIError.networkError("No gateway endpoint available")
        }

        var lastError: Error = APIError.networkError("No gateway endpoint available")
        for baseURL in candidates {
            var comps = URLComponents(url: baseURL.appendingPathComponent("gateway/cascade/messages"), resolvingAgainstBaseURL: false)
            comps?.queryItems = [
                URLQueryItem(name: "cascadeId", value: cascadeId),
                URLQueryItem(name: "limit", value: "\(limit)")
            ]
            guard let url = comps?.url else { continue }
            var req = URLRequest(url: url)
            req.httpMethod = "GET"
            req.timeoutInterval = NetworkTransport.isLanOnlyHost(baseURL.host ?? "") ? 2.0 : 8.0

            do {
                let (data, resp) = try await transport.send(request: req, context: context)
                guard let http = resp as? HTTPURLResponse, (200...299).contains(http.statusCode) else {
                    if let http = resp as? HTTPURLResponse {
                        lastError = APIError.serverError(statusCode: http.statusCode, message: "HTTP \(http.statusCode)")
                    }
                    continue
                }
                return try self.decodeFetchMessagesResult(from: data, baseURL: baseURL, cascadeId: cascadeId)
            } catch {
                lastError = error
            }
        }
        throw lastError
    }

    public func submitInteraction(
        cascadeId: String,
        sourceCascadeId: String? = nil,
        trajectoryId: String,
        stepIndex: Int,
        expectedStepIndex: Int? = nil,
        type: String,
        optionId: String,
        scope: Int,
        allow: Bool,
        writeInResponse: String,
        skipped: Bool,
        target: String?,
        questionResponses: [QuestionResponse]?,
        source: String? = nil,
        context: GatewayRequestContext
    ) async throws {
        let candidates = context.candidateURLs(
            isCellular: !NetworkStatus.shared.isDirectWifi,
            allowVpnLan: NetworkStatus.shared.isVpnActive
        )
        guard !candidates.isEmpty else {
            throw APIError.networkError("No gateway endpoint available")
        }

        struct InteractionReq: Encodable {
            let cascadeId: String
            let sourceCascadeId: String?
            let trajectoryId: String
            let stepIndex: Int
            let expectedStepIndex: Int?
            let type: String
            let optionId: String
            let scope: Int
            let allow: Bool
            let writeInResponse: String
            let skipped: Bool
            let target: String?
            let questionResponses: [QuestionResponse]?
        }
        let body = InteractionReq(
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
        let bodyData = try Self.sharedEncoder.encode(body)

        var lastError: Error = APIError.networkError("Submit interaction failed")
        for baseURL in candidates {
            var req = URLRequest(url: baseURL.appendingPathComponent("gateway/cascade/interaction"))
            req.httpMethod = "POST"
            req.setValue("application/json", forHTTPHeaderField: "Content-Type")
            if let cleanSource = source?.trimmingCharacters(in: .whitespacesAndNewlines), !cleanSource.isEmpty {
                req.setValue(cleanSource, forHTTPHeaderField: "X-Mgy-Interaction-Source")
            }
            req.httpBody = bodyData
            req.timeoutInterval = NetworkTransport.isLanOnlyHost(baseURL.host ?? "") ? 2.5 : 10.0

            do {
                let (data, resp) = try await transport.send(request: req, context: context)
                if let http = resp as? HTTPURLResponse, (200...299).contains(http.statusCode) {
                    return
                }
                let code = (resp as? HTTPURLResponse)?.statusCode ?? 0
                lastError = APIError.serverError(statusCode: code, message: String(data: data, encoding: .utf8) ?? "HTTP \(code)")
            } catch {
                lastError = error
            }
        }
        throw lastError
    }

    public func triggerAutoCompact(
        cascadeId: String,
        source: String? = "ios_notif_compact",
        context: GatewayRequestContext
    ) async throws {
        let candidates = context.candidateURLs(
            isCellular: !NetworkStatus.shared.isDirectWifi,
            allowVpnLan: NetworkStatus.shared.isVpnActive
        )
        guard !candidates.isEmpty else {
            throw APIError.networkError("No gateway endpoint available")
        }

        struct CompactReq: Encodable {
            let cascadeId: String
            let source: String?
        }
        let bodyData = try Self.sharedEncoder.encode(CompactReq(cascadeId: cascadeId, source: source))
        var lastError: Error = APIError.networkError("Auto-compact trigger failed")
        for baseURL in candidates {
            var req = URLRequest(url: baseURL.appendingPathComponent("gateway/auto-compact/trigger"))
            req.httpMethod = "POST"
            req.setValue("application/json", forHTTPHeaderField: "Content-Type")
            req.httpBody = bodyData
            req.timeoutInterval = NetworkTransport.isLanOnlyHost(baseURL.host ?? "") ? 5.0 : 15.0

            do {
                let (data, resp) = try await transport.send(request: req, context: context)
                if let http = resp as? HTTPURLResponse, (200...299).contains(http.statusCode) {
                    return
                }
                let code = (resp as? HTTPURLResponse)?.statusCode ?? 0
                let msg = String(data: data, encoding: .utf8) ?? "HTTP \(code)"
                lastError = APIError.serverError(statusCode: code, message: msg)
                // Do not retry 4xx (e.g. 409 busy) across alternate URLs for the same gateway.
                if (400...499).contains(code) {
                    throw lastError
                }
            } catch {
                lastError = error
            }
        }
        throw lastError
    }

    public func proceedArtifact(
        cascadeId: String,
        artifactUri: String,
        model: String?,
        cascadeConfigRaw: String? = nil,
        context: GatewayRequestContext
    ) async throws {
        let candidates = context.candidateURLs(
            isCellular: !NetworkStatus.shared.isDirectWifi,
            allowVpnLan: NetworkStatus.shared.isVpnActive
        )
        guard !candidates.isEmpty else {
            throw APIError.networkError("No gateway endpoint available")
        }

        let comment = ArtifactCommentPayload(artifactUri: artifactUri, approvalStatus: 1, comment: "")
        let bodyReq = SendUserCascadeMessageRequest(
            cascadeId: cascadeId,
            items: [],
            model: model,
            cascadeConfigRaw: cascadeConfigRaw,
            artifactComments: [comment]
        )
        let bodyData = try JSONEncoder().encode(bodyReq)

        var lastError: Error = APIError.networkError("Proceed artifact failed")
        for baseURL in candidates {
            let endpoint = baseURL.appendingPathComponent("api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage")
            var req = URLRequest(url: endpoint)
            req.httpMethod = "POST"
            req.setValue("application/json", forHTTPHeaderField: "Content-Type")
            req.setValue("1", forHTTPHeaderField: "Connect-Protocol-Version")
            if let m = model, !m.isEmpty {
                req.setValue(m, forHTTPHeaderField: "X-Antigravity-Model")
            }
            req.httpBody = bodyData
            req.timeoutInterval = NetworkTransport.isLanOnlyHost(baseURL.host ?? "") ? 2.5 : 10.0

            do {
                let (data, resp) = try await transport.send(request: req, context: context)
                if let http = resp as? HTTPURLResponse, (200...299).contains(http.statusCode) {
                    return
                }
                let code = (resp as? HTTPURLResponse)?.statusCode ?? 0
                lastError = APIError.serverError(statusCode: code, message: String(data: data, encoding: .utf8) ?? "HTTP \(code)")
            } catch {
                lastError = error
            }
        }
        throw lastError
    }

    public func dismissProceed(
        cascadeId: String,
        totalSteps: Int? = nil,
        context: GatewayRequestContext
    ) async {
        let candidates = context.candidateURLs(
            isCellular: !NetworkStatus.shared.isDirectWifi,
            allowVpnLan: NetworkStatus.shared.isVpnActive
        )
        guard !candidates.isEmpty else { return }

        var payload: [String: Any] = ["cascadeId": cascadeId]
        if let steps = totalSteps, steps > 0 {
            payload["totalSteps"] = steps
        }
        guard let bodyData = try? JSONSerialization.data(withJSONObject: payload) else { return }

        for baseURL in candidates {
            var req = URLRequest(url: baseURL.appendingPathComponent("gateway/cascade/proceed/dismiss"))
            req.httpMethod = "POST"
            req.setValue("application/json", forHTTPHeaderField: "Content-Type")
            req.httpBody = bodyData
            req.timeoutInterval = NetworkTransport.isLanOnlyHost(baseURL.host ?? "") ? 2.5 : 8.0
            if let (_, resp) = try? await transport.send(request: req, context: context),
               let http = resp as? HTTPURLResponse,
               (200...299).contains(http.statusCode) {
                return
            }
        }
    }

    public func cancelTask(
        cascadeId: String,
        killBackgroundTasks: Bool = true,
        context: GatewayRequestContext
    ) async throws {
        let candidates = context.candidateURLs(
            isCellular: !NetworkStatus.shared.isDirectWifi,
            allowVpnLan: NetworkStatus.shared.isVpnActive
        )
        guard !candidates.isEmpty else { return }

        let bodyData = try JSONSerialization.data(withJSONObject: [
            "cascadeId": cascadeId,
            "killBackgroundTasks": killBackgroundTasks
        ])
        for baseURL in candidates {
            var req = URLRequest(url: baseURL.appendingPathComponent("gateway/cascade/task/stop"))
            req.httpMethod = "POST"
            req.setValue("application/json", forHTTPHeaderField: "Content-Type")
            req.httpBody = bodyData
            req.timeoutInterval = NetworkTransport.isLanOnlyHost(baseURL.host ?? "") ? 2.5 : 8.0
            if let (_, resp) = try? await transport.send(request: req, context: context),
               let http = resp as? HTTPURLResponse,
               (200...299).contains(http.statusCode) {
                return
            }
        }
    }

    /// Sends a lightweight text follow-up prompt using an explicit `GatewayRequestContext`
    /// (used by Lock Screen / Apple Watch completion notification Quick Reply without disturbing foreground host).
    public func sendQuickReplyMessage(
        cascadeId: String,
        text: String,
        model: String? = nil,
        cascadeConfigRaw: String? = nil,
        context: GatewayRequestContext
    ) async throws {
        let candidates = context.candidateURLs(
            isCellular: !NetworkStatus.shared.isDirectWifi,
            allowVpnLan: NetworkStatus.shared.isVpnActive
        )
        guard !candidates.isEmpty else {
            throw APIError.networkError("No gateway endpoint available")
        }

        let payload = SendUserCascadeMessageRequest(
            cascadeId: cascadeId,
            text: text,
            model: model,
            images: nil,
            media: nil,
            deliveryStrategy: nil,
            cascadeConfigRaw: cascadeConfigRaw,
            attachments: nil,
            mediaAttachmentIds: nil,
            slashCommands: nil,
            contextItems: nil,
            draftScopeKey: nil
        )
        let bodyData = try Self.sharedEncoder.encode(payload)
        let clientMessageId = "notif-\(UUID().uuidString.lowercased())"

        var lastError: Error = APIError.networkError("Quick reply failed")
        for baseURL in candidates {
            let endpoint = baseURL.appendingPathComponent("api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage")
            var req = URLRequest(url: endpoint)
            req.httpMethod = "POST"
            req.setValue("application/json", forHTTPHeaderField: "Content-Type")
            req.setValue("1", forHTTPHeaderField: "Connect-Protocol-Version")
            req.setValue(clientMessageId, forHTTPHeaderField: "X-Client-Message-Id")
            if let m = model?.trimmingCharacters(in: .whitespacesAndNewlines), !m.isEmpty {
                req.setValue(m, forHTTPHeaderField: "X-Antigravity-Model")
            }
            req.httpBody = bodyData
            req.timeoutInterval = NetworkTransport.isLanOnlyHost(baseURL.host ?? "") ? 4.0 : 15.0

            do {
                let (data, resp) = try await transport.send(request: req, context: context)
                if let http = resp as? HTTPURLResponse, (200...299).contains(http.statusCode) {
                    return
                }
                let code = (resp as? HTTPURLResponse)?.statusCode ?? 0
                lastError = APIError.serverError(statusCode: code, message: String(data: data, encoding: .utf8) ?? "HTTP \(code)")
            } catch {
                lastError = error
            }
        }
        throw lastError
    }
}
