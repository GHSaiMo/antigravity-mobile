import Foundation

public enum ConversationsFetchResult: Sendable {
    case notModified(etag: String?)
    case loaded(items: [ConversationItem], etag: String?, partialNodes: [String])
}

extension APIClient {
    // Conditional conversation-list fetch supporting ETag / 304 Not Modified and X-Hub-Partial-Nodes.
    public func fetchConversationsConditional(
        baseURL: URL,
        ifNoneMatch: String? = nil
    ) async throws -> ConversationsFetchResult {
        let endpoint = baseURL.appendingPathComponent("api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories")
        var request = URLRequest(url: endpoint)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.setValue("1", forHTTPHeaderField: "Connect-Protocol-Version")
        if let etag = ifNoneMatch?.trimmingCharacters(in: .whitespacesAndNewlines), !etag.isEmpty {
            request.setValue(etag, forHTTPHeaderField: "If-None-Match")
        }
        request.httpBody = Data("{}".utf8)
        request.timeoutInterval = 15.0

        let reqEpoch = GatewayRuntimeState.shared.epoch
        let data: Data
        let response: URLResponse
        do {
            (data, response) = try await transport.send(request: request)
        } catch {
            DiagnosticLogStore.shared.recordError(tag: "RPC", message: "GetAllCascadeTrajectories transport failed", error: error)
            throw APIError.networkError(error.localizedDescription)
        }

        guard let httpResp = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid response type")
        }

        let responseETag = httpResp.value(forHTTPHeaderField: "ETag")
        if httpResp.statusCode == 304 {
            return .notModified(etag: responseETag ?? ifNoneMatch)
        }

        guard (200...299).contains(httpResp.statusCode) else {
            if httpResp.statusCode == 401 {
                postTokenRevokedIfCurrentEpoch(reqEpoch, url: endpoint, data: data)
            }
            if let upstreamErr = APIError.upstreamUnavailableIfMatched(
                statusCode: httpResp.statusCode,
                headers: httpResp.allHeaderFields,
                data: data
            ) {
                throw upstreamErr
            }
            let combinedMsg = Self.formattedServerErrorMessage(
                data: data,
                headers: httpResp.allHeaderFields,
                statusCode: httpResp.statusCode
            )
            throw APIError.serverError(statusCode: httpResp.statusCode, message: combinedMsg)
        }

        let resp: GetAllCascadeTrajectoriesResponse
        do {
            resp = try Self.sharedDecoder.decode(GetAllCascadeTrajectoriesResponse.self, from: data)
        } catch {
            throw APIError.decodingError(error.localizedDescription)
        }

        let partialHeader = httpResp.value(forHTTPHeaderField: "X-Hub-Partial-Nodes") ?? ""
        let partialNodes = partialHeader
            .split(separator: ",")
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            .filter { !$0.isEmpty }

        guard let summaries = resp.trajectorySummaries else {
            return .loaded(items: [], etag: responseETag, partialNodes: partialNodes)
        }

        let items = summaries.compactMap { id, summary -> ConversationItem? in
            if summary.isSubagent {
                return nil
            }
            let item = ConversationItem(id: id, summary: summary)
            if item.isSubagent {
                return nil
            }
            return item
        }.sorted { a, b in
            a.effectiveLastModified > b.effectiveLastModified
        }
        return .loaded(items: items, etag: responseETag, partialNodes: partialNodes)
    }

    // Fetch all conversations (excluding internal subagents)
    public func fetchConversations(baseURL: URL) async throws -> [ConversationItem] {
        switch try await fetchConversationsConditional(baseURL: baseURL, ifNoneMatch: nil) {
        case .loaded(let items, _, _):
            return items
        case .notModified:
            return []
        }
    }
    
    // Direct title lookup from GetAllCascadeTrajectories
    public func fetchConversationTitle(cascadeId: String, baseURL: URL) async throws -> String? {
        struct EmptyBody: Encodable {}
        let resp: GetAllCascadeTrajectoriesResponse = try await rpc(
            method: "GetAllCascadeTrajectories",
            body: EmptyBody(),
            baseURL: baseURL
        )
        guard let summaries = resp.trajectorySummaries, let summary = summaries[cascadeId] else {
            return nil
        }
        if let t = summary.annotations?.title?.trimmingCharacters(in: .whitespacesAndNewlines), !t.isEmpty {
            return t
        }
        if let s = summary.summary?.trimmingCharacters(in: .whitespacesAndNewlines), !s.isEmpty {
            return s
        }
        return nil
    }
    
    // Report session focus to gateway immediately on tap (0ms latency, fire-and-forget)
    public func notifySessionFocus(cascadeId: String, baseURL: URL) {
        guard !cascadeId.isEmpty else { return }
        let endpoint = baseURL.appendingPathComponent("gateway/cascade/focus")
        var req = URLRequest(url: endpoint)
        req.httpMethod = "POST"
        req.timeoutInterval = 3.0
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        
        let payload: [String: String] = [
            "cascadeId": cascadeId,
            "source": "ios"
        ]
        req.httpBody = try? JSONEncoder().encode(payload)
        
        // Conforms to Swift 6 Sendable concurrency and NetworkTransport
        // Automatically injects Bearer token and handles transport routing
        Task { [transport] in
            _ = try? await transport.send(request: req)
        }
    }
    
    // Mark conversation as read both locally and report to upstream language_server
    public func markConversationAsRead(cascadeId: String, baseURL: URL) async {
        guard !cascadeId.isEmpty else { return }
        if CacheManager.shared.isDeletedConversation(cascadeId: cascadeId) {
            return
        }
        CacheManager.shared.markConversationAsRead(cascadeId: cascadeId)
        
        struct AnnotationsPayload: Encodable {
            let markedAsUnread: Bool
            let lastUserViewTime: String
        }
        struct UpdateReq: Encodable {
            let cascadeIds: [String]
            let annotations: AnnotationsPayload
            let mergeAnnotations: Bool
        }
        
        let formatter = ISO8601DateFormatter()
        formatter.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        let nowStr = formatter.string(from: Date())
        
        let body = UpdateReq(
            cascadeIds: [cascadeId],
            annotations: AnnotationsPayload(markedAsUnread: false, lastUserViewTime: nowStr),
            mergeAnnotations: true
        )
        
        struct EmptyResp: Decodable {}
        _ = try? await rpc(method: "UpdateConversationAnnotations", body: body, baseURL: baseURL) as EmptyResp
    }
    
    // Delete conversation from upstream language_server
    public func deleteConversation(cascadeId: String, baseURL: URL) async throws {
        struct DeleteReq: Encodable {
            let cascadeId: String
        }
        struct EmptyResp: Decodable {}
        _ = try await rpc(method: "DeleteCascadeTrajectory", body: DeleteReq(cascadeId: cascadeId), baseURL: baseURL) as EmptyResp
    }
    
    // Rename conversation title in upstream language_server
    public func renameConversation(cascadeId: String, newTitle: String, baseURL: URL) async throws {
        struct AnnotationsPayload: Encodable {
            let title: String
        }
        struct UpdateReq: Encodable {
            let cascadeIds: [String]
            let annotations: AnnotationsPayload
            let mergeAnnotations: Bool
        }
        let body = UpdateReq(
            cascadeIds: [cascadeId],
            annotations: AnnotationsPayload(title: newTitle),
            mergeAnnotations: true
        )
        struct EmptyResp: Decodable {}
        _ = try await rpc(method: "UpdateConversationAnnotations", body: body, baseURL: baseURL) as EmptyResp
    }

    // Update pinned state of a conversation in upstream language_server
    public func setConversationPinned(cascadeId: String, pinned: Bool, baseURL: URL) async throws {
        struct AnnotationsPayload: Encodable {
            let pinned: Bool
        }
        struct UpdateReq: Encodable {
            let cascadeIds: [String]
            let annotations: AnnotationsPayload
            let mergeAnnotations: Bool
        }
        let body = UpdateReq(
            cascadeIds: [cascadeId],
            annotations: AnnotationsPayload(pinned: pinned),
            mergeAnnotations: true
        )
        struct EmptyResp: Decodable {}
        _ = try await rpc(method: "UpdateConversationAnnotations", body: body, baseURL: baseURL) as EmptyResp
    }

    /// Update archived state of a conversation (Antigravity 2.35+ supports archiving idle and running conversations).
    public func setConversationArchived(cascadeId: String, archived: Bool, baseURL: URL) async throws {
        struct AnnotationsPayload: Encodable {
            let archived: Bool
        }
        struct UpdateReq: Encodable {
            let cascadeIds: [String]
            let annotations: AnnotationsPayload
            let mergeAnnotations: Bool
        }
        let body = UpdateReq(
            cascadeIds: [cascadeId],
            annotations: AnnotationsPayload(archived: archived),
            mergeAnnotations: true
        )
        struct EmptyResp: Decodable {}
        _ = try await rpc(method: "UpdateConversationAnnotations", body: body, baseURL: baseURL) as EmptyResp
    }
    
    /// Unpairs this device from the gateway and cleans up server-side state.
    public func unpair(
        baseURL: URL? = nil,
        candidates: [URL] = [],
        token: String? = nil,
        deviceID: String? = nil,
        context: GatewayRequestContext? = nil
    ) async {
        let primaryURL = baseURL ?? (context == nil ? AppSettings.shared.serverURL : nil)
        let deviceToken = token ?? context?.deviceToken ?? KeychainHelper.shared.read(key: .deviceToken) ?? AppSettings.shared.deviceToken
        let targetDeviceID = deviceID ?? context?.deviceID ?? KeychainHelper.shared.read(key: .deviceID) ?? AppSettings.shared.deviceID
        
        guard let deviceToken, !deviceToken.isEmpty else { return }
        
        var targetURLs: [URL] = []
        if let primaryURL {
            targetURLs.append(primaryURL)
        }
        for cand in candidates {
            if !targetURLs.contains(cand) {
                targetURLs.append(cand)
            }
        }
        if targetURLs.isEmpty, let context {
            targetURLs = context.candidateURLs(
                isCellular: !NetworkStatus.shared.isDirectWifi,
                allowVpnLan: NetworkStatus.shared.isVpnActive
            )
        }
        if targetURLs.isEmpty && context == nil {
            targetURLs = AppSettings.shared.candidateEndpoints.compactMap { URL(string: $0.urlString) }
        }
        guard !targetURLs.isEmpty else { return }
        
        let body: [String: String] = [
            "device_id": targetDeviceID ?? ""
        ]
        let bodyData = (try? JSONEncoder().encode(body)) ?? Data("{}".utf8)
        
        for url in targetURLs {
            let endpoint = url.appendingPathComponent("api/v1/auth/unpair")
            var request = URLRequest(url: endpoint)
            request.httpMethod = "POST"
            request.setValue("application/json", forHTTPHeaderField: "Content-Type")
            request.setValue("Bearer \(deviceToken)", forHTTPHeaderField: "Authorization")
            request.timeoutInterval = 3.5
            request.httpBody = bodyData
            
            do {
                let (_, response): (Data, URLResponse)
                if let context {
                    (_, response) = try await transport.send(request: request, context: context)
                } else {
                    (_, response) = try await transport.send(request: request)
                }
                if let httpResp = response as? HTTPURLResponse, (200...299).contains(httpResp.statusCode) {
                    return
                }
            } catch {
                // Try next endpoint candidate
            }
        }
    }

    // MARK: - Cross-Device Conversation & Workspace Order Sync (/gateway/conversation-order)

    public struct ConversationOrderSyncStatus: Codable, Sendable, Equatable {
        public let orderMode: String
        public let folderOrderAnchored: Bool?
        public let pinnedFolderIds: [String]?
        public let customFolderOrder: [String]?
        public let customConversationOrder: [String: [String]]?
        public let pinnedConversationOrder: [String]?
        public let updatedAtMs: Int64?
    }

    public struct ConversationOrderSyncPatch: Encodable, Sendable {
        public var orderMode: String?
        public var folderOrderAnchored: Bool?
        public var pinnedFolderIds: [String]?
        public var customFolderOrder: [String]?
        public var customConversationOrder: [String: [String]]?
        public var pinnedConversationOrder: [String]?
        public var ifUnsetOnly: Bool?

        public init(
            orderMode: String? = nil,
            folderOrderAnchored: Bool? = nil,
            pinnedFolderIds: [String]? = nil,
            customFolderOrder: [String]? = nil,
            customConversationOrder: [String: [String]]? = nil,
            pinnedConversationOrder: [String]? = nil,
            ifUnsetOnly: Bool? = nil
        ) {
            self.orderMode = orderMode
            self.folderOrderAnchored = folderOrderAnchored
            self.pinnedFolderIds = pinnedFolderIds
            self.customFolderOrder = customFolderOrder
            self.customConversationOrder = customConversationOrder
            self.pinnedConversationOrder = pinnedConversationOrder
            self.ifUnsetOnly = ifUnsetOnly
        }
    }

    public func fetchConversationOrderPrefs(baseURL: URL) async throws -> ConversationOrderSyncStatus {
        let endpoint = baseURL.appendingPathComponent("gateway/conversation-order")
        var req = URLRequest(url: endpoint)
        req.httpMethod = "GET"
        req.timeoutInterval = 4.0
        let (data, resp) = try await transport.send(request: req)
        guard let http = resp as? HTTPURLResponse, (200...299).contains(http.statusCode) else {
            throw APIError.serverError(statusCode: (resp as? HTTPURLResponse)?.statusCode ?? 500, message: "conversation-order GET failed")
        }
        return try JSONDecoder().decode(ConversationOrderSyncStatus.self, from: data)
    }

    @discardableResult
    public func updateConversationOrderPrefs(_ patch: ConversationOrderSyncPatch, baseURL: URL) async throws -> ConversationOrderSyncStatus {
        let endpoint = baseURL.appendingPathComponent("gateway/conversation-order")
        var req = URLRequest(url: endpoint)
        req.httpMethod = "POST"
        req.timeoutInterval = 5.0
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.httpBody = try JSONEncoder().encode(patch)
        let (data, resp) = try await transport.send(request: req)
        guard let http = resp as? HTTPURLResponse, (200...299).contains(http.statusCode) else {
            throw APIError.serverError(statusCode: (resp as? HTTPURLResponse)?.statusCode ?? 500, message: "conversation-order POST failed")
        }
        return try JSONDecoder().decode(ConversationOrderSyncStatus.self, from: data)
    }
}
