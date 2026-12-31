import Foundation
import os

public enum ConversationsFetchResult: Sendable {
    case notModified(etag: String?, archivedCount: Int?)
    case loaded(items: [ConversationItem], etag: String?, partialNodes: [String], archivedCount: Int?)
}

public struct ArchivedConversationsPage: Sendable {
    public let items: [ConversationItem]
    public let total: Int
    public let offset: Int
    public let limit: Int
    public let hasMore: Bool
    public let nextOffset: Int
}

private nonisolated struct ConversationsEmptyBody: Encodable, Sendable {}

private nonisolated struct ConversationDeleteReq: Encodable, Sendable {
    let cascadeId: String
}

private nonisolated struct ConversationAnnotationUpdateReq<Payload: Encodable & Sendable>: Encodable, Sendable {
    let cascadeIds: [String]
    let annotations: Payload
    let mergeAnnotations: Bool
}

private nonisolated struct MarkReadAnnotationsPayload: Encodable, Sendable {
    let markedAsUnread: Bool
    let lastUserViewTime: String
}

private nonisolated struct MarkUnreadAnnotationsPayload: Encodable, Sendable {
    let markedAsUnread: Bool
}

private nonisolated struct RenameAnnotationsPayload: Encodable, Sendable {
    let title: String
}

private nonisolated struct PinAnnotationsPayload: Encodable, Sendable {
    let pinned: Bool
}

private nonisolated struct ArchiveAnnotationsPayload: Encodable, Sendable {
    let archived: Bool
}

private nonisolated struct MoveProjectAnnotationsPayload: Encodable, Sendable {
    let projectId: String
}

extension APIClient {
    // Conditional conversation-list fetch supporting ETag / 304 Not Modified, X-Exclude-Archived, and X-Hub-Partial-Nodes.
    public func fetchConversationsConditional(
        baseURL: URL,
        ifNoneMatch: String? = nil,
        excludeArchived: Bool = true
    ) async throws -> ConversationsFetchResult {
        let endpoint = baseURL.appendingPathComponent("api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories")
        var request = URLRequest(url: endpoint)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.setValue("1", forHTTPHeaderField: "Connect-Protocol-Version")
        if excludeArchived {
            request.setValue("1", forHTTPHeaderField: "X-Exclude-Archived")
        }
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
            if error is CancellationError || Task.isCancelled
                || (error as? URLError)?.code == .cancelled
                || ((error as NSError).domain == NSURLErrorDomain && (error as NSError).code == NSURLErrorCancelled) {
                throw CancellationError()
            }
            DiagnosticLogStore.shared.recordError(tag: "RPC", message: "GetAllCascadeTrajectories transport failed", error: error)
            throw APIError.networkError(error.localizedDescription)
        }

        guard let httpResp = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid response type")
        }

        let responseETag = httpResp.value(forHTTPHeaderField: "ETag")
        let headerArchivedCount = httpResp.value(forHTTPHeaderField: "X-Archived-Count")
            .flatMap { Int($0.trimmingCharacters(in: .whitespacesAndNewlines)) }
        if httpResp.statusCode == 304 {
            return .notModified(etag: responseETag ?? ifNoneMatch, archivedCount: headerArchivedCount)
        }

        guard (200...299).contains(httpResp.statusCode) else {
            if httpResp.statusCode == 401 {
                postTokenRevokedIfCurrentEpoch(reqEpoch, url: endpoint, data: data, response: httpResp)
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
            let contentType = httpResp.value(forHTTPHeaderField: "Content-Type") ?? "-"
            DiagnosticLogStore.shared.record(
                tag: "RPC",
                message: "GetAllCascadeTrajectories decode failed (HTTP \(httpResp.statusCode), bytes=\(data.count), ct=\(contentType)) | \(error.localizedDescription)",
                level: "ERROR"
            )
            throw APIError.decodingError(error.localizedDescription)
        }

        let partialHeader = httpResp.value(forHTTPHeaderField: "X-Hub-Partial-Nodes") ?? ""
        let partialNodes = partialHeader
            .split(separator: ",")
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            .filter { !$0.isEmpty }

        let resolvedArchivedCount = resp.archivedCount ?? headerArchivedCount

        guard let summaries = resp.trajectorySummaries else {
            return .loaded(items: [], etag: responseETag, partialNodes: partialNodes, archivedCount: resolvedArchivedCount)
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
        return .loaded(items: items, etag: responseETag, partialNodes: partialNodes, archivedCount: resolvedArchivedCount)
    }

    // Paginated on-demand archived conversations endpoint (GET /gateway/conversations/archived).
    public func fetchArchivedConversations(
        limit: Int = 50,
        offset: Int = 0,
        query: String = "",
        sortOrder: AppSettings.ConversationListOrder = .recentActivity,
        baseURL: URL
    ) async throws -> ArchivedConversationsPage {
        var components = URLComponents(url: baseURL.appendingPathComponent("gateway/conversations/archived"), resolvingAgainstBaseURL: true)
        let sortParam: String = {
            switch sortOrder {
            case .creationTime: return "created"
            case .lastPrompt: return "last_prompt"
            case .recentActivity: return "activity"
            }
        }()
        var queryItems = [
            URLQueryItem(name: "limit", value: "\(max(1, min(limit, 200)))"),
            URLQueryItem(name: "offset", value: "\(max(0, offset))"),
            URLQueryItem(name: "sort", value: sortParam),
        ]
        let trimmedQuery = query.trimmingCharacters(in: .whitespacesAndNewlines)
        if !trimmedQuery.isEmpty {
            queryItems.append(URLQueryItem(name: "q", value: trimmedQuery))
        }
        components?.queryItems = queryItems
        guard let endpoint = components?.url else {
            throw APIError.invalidURL
        }

        var request = URLRequest(url: endpoint)
        request.httpMethod = "GET"
        request.timeoutInterval = 15.0

        let reqEpoch = GatewayRuntimeState.shared.epoch
        let data: Data
        let response: URLResponse
        do {
            (data, response) = try await transport.send(request: request)
        } catch {
            DiagnosticLogStore.shared.recordError(tag: "RPC", message: "archived conversations transport failed", error: error)
            throw APIError.networkError(error.localizedDescription)
        }

        guard let httpResp = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid response type")
        }
        guard (200...299).contains(httpResp.statusCode) else {
            if httpResp.statusCode == 401 {
                postTokenRevokedIfCurrentEpoch(reqEpoch, url: endpoint, data: data, response: httpResp)
            }
            let combinedMsg = Self.formattedServerErrorMessage(
                data: data,
                headers: httpResp.allHeaderFields,
                statusCode: httpResp.statusCode
            )
            throw APIError.serverError(statusCode: httpResp.statusCode, message: combinedMsg)
        }

        let pageResp: ArchivedConversationsPageResponse
        do {
            pageResp = try Self.sharedDecoder.decode(ArchivedConversationsPageResponse.self, from: data)
        } catch {
            let contentType = httpResp.value(forHTTPHeaderField: "Content-Type") ?? "-"
            DiagnosticLogStore.shared.record(
                tag: "RPC",
                message: "archived conversations decode failed (HTTP \(httpResp.statusCode), bytes=\(data.count), ct=\(contentType)) | \(error.localizedDescription)",
                level: "ERROR"
            )
            throw APIError.decodingError(error.localizedDescription)
        }

        let summaries = pageResp.trajectorySummaries ?? [:]
        let ordered = pageResp.orderedIds ?? Array(summaries.keys)
        var items: [ConversationItem] = []
        items.reserveCapacity(ordered.count)
        for id in ordered {
            guard let summary = summaries[id], !summary.isSubagent else { continue }
            var item = ConversationItem(id: id, summary: summary)
            if item.isSubagent { continue }
            if !item.isArchived {
                item = item.withArchived(true)
            }
            items.append(item)
        }
        return ArchivedConversationsPage(
            items: items,
            total: pageResp.total,
            offset: pageResp.offset,
            limit: pageResp.limit,
            hasMore: pageResp.hasMore,
            nextOffset: pageResp.nextOffset
        )
    }

    // Fetch all conversations (excluding internal subagents)
    public func fetchConversations(baseURL: URL) async throws -> [ConversationItem] {
        switch try await fetchConversationsConditional(baseURL: baseURL, ifNoneMatch: nil) {
        case .loaded(let items, _, _, _):
            return items
        case .notModified:
            return []
        }
    }
    
    // Direct title lookup from GetAllCascadeTrajectories
    public func fetchConversationTitle(cascadeId: String, baseURL: URL) async throws -> String? {
        let resp: GetAllCascadeTrajectoriesResponse = try await rpc(
            method: "GetAllCascadeTrajectories",
            body: ConversationsEmptyBody(),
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
    
    private nonisolated struct AnnotationISOFormatterBox: @unchecked Sendable {
        let withFrac: ISO8601DateFormatter
        init() {
            let f = ISO8601DateFormatter()
            f.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
            self.withFrac = f
        }
    }

    private nonisolated static let annotationISOFormatterLock = OSAllocatedUnfairLock(initialState: AnnotationISOFormatterBox())

    private nonisolated static func formatAnnotationTimestamp(_ date: Date) -> String {
        annotationISOFormatterLock.withLock { $0.withFrac.string(from: date) }
    }

    // Mark conversation as read both locally and report to upstream language_server
    public func markConversationAsRead(
        cascadeId: String,
        lastModified: Date? = nil,
        baseURL: URL
    ) async {
        guard !cascadeId.isEmpty else { return }
        if CacheManager.shared.isDeletedConversation(cascadeId: cascadeId) {
            return
        }
        var effectiveViewDate = Date()
        if let mod = lastModified {
            let floor = mod.addingTimeInterval(1.0)
            if floor.timeIntervalSinceReferenceDate > effectiveViewDate.timeIntervalSinceReferenceDate {
                effectiveViewDate = floor
            }
        }
        CacheManager.shared.markConversationAsRead(cascadeId: cascadeId, at: effectiveViewDate)
        await MainActor.run {
            ActivityManager.shared.dismissCompletedActivityIfRead(for: cascadeId)
        }
        
        let nowStr = Self.formatAnnotationTimestamp(effectiveViewDate)
        
        let body = ConversationAnnotationUpdateReq(
            cascadeIds: [cascadeId],
            annotations: MarkReadAnnotationsPayload(markedAsUnread: false, lastUserViewTime: nowStr),
            mergeAnnotations: true
        )
        
        do {
            _ = try await rpc(method: "UpdateConversationAnnotations", body: body, baseURL: baseURL) as EmptyResponse
        } catch {
            DiagnosticLogStore.shared.recordError(
                tag: "Unread",
                message: "UpdateConversationAnnotations(read) failed for \(cascadeId)",
                error: error
            )
        }
    }

    /// Batch mark multiple conversations as read locally and sync to upstream language_server.
    /// Returns the number of conversations whose upstream annotation sync failed (`0` means all succeeded).
    @discardableResult
    public func markConversationsAsRead(
        items: [(cascadeId: String, lastModified: Date?)],
        baseURL: URL
    ) async -> Int {
        let plan = ConversationBatchReadPolicy.makeBatchPlan(
            items: items,
            isDeleted: { CacheManager.shared.isDeletedConversation(cascadeId: $0) }
        )
        guard !plan.localEntries.isEmpty else { return 0 }

        CacheManager.shared.markConversationsAsRead(plan.localEntries)
        let localIds = plan.localEntries.map(\.cascadeId)
        await MainActor.run {
            for cid in localIds {
                ActivityManager.shared.dismissCompletedActivityIfRead(for: cid)
            }
        }

        var failedCount = 0
        for chunk in plan.remoteChunks {
            let viewStr = Self.formatAnnotationTimestamp(chunk.viewDate)
            let annotations = MarkReadAnnotationsPayload(markedAsUnread: false, lastUserViewTime: viewStr)
            let body = ConversationAnnotationUpdateReq(
                cascadeIds: chunk.cascadeIds,
                annotations: annotations,
                mergeAnnotations: true
            )
            do {
                _ = try await rpc(method: "UpdateConversationAnnotations", body: body, baseURL: baseURL) as EmptyResponse
            } catch {
                failedCount += chunk.cascadeIds.count
                DiagnosticLogStore.shared.recordError(
                    tag: "Unread",
                    message: "UpdateConversationAnnotations(batch read x\(chunk.cascadeIds.count)) failed",
                    error: error
                )
            }
        }
        return failedCount
    }

    /// Manually mark a conversation as unread (or read) and sync to upstream annotations.
    public func setConversationUnread(cascadeId: String, unread: Bool, baseURL: URL) async throws {
        guard !cascadeId.isEmpty else { return }
        if unread {
            CacheManager.shared.markConversationAsUnread(cascadeId: cascadeId)
            _ = try await rpc(
                method: "UpdateConversationAnnotations",
                body: ConversationAnnotationUpdateReq(
                    cascadeIds: [cascadeId],
                    annotations: MarkUnreadAnnotationsPayload(markedAsUnread: true),
                    mergeAnnotations: true
                ),
                baseURL: baseURL
            ) as EmptyResponse
        } else {
            await markConversationAsRead(cascadeId: cascadeId, baseURL: baseURL)
        }
    }
    
    // Delete conversation from upstream language_server
    public func deleteConversation(cascadeId: String, baseURL: URL) async throws {
        _ = try await rpc(method: "DeleteCascadeTrajectory", body: ConversationDeleteReq(cascadeId: cascadeId), baseURL: baseURL) as EmptyResponse
    }
    
    // Rename conversation title in upstream language_server
    public func renameConversation(cascadeId: String, newTitle: String, baseURL: URL) async throws {
        let body = ConversationAnnotationUpdateReq(
            cascadeIds: [cascadeId],
            annotations: RenameAnnotationsPayload(title: newTitle),
            mergeAnnotations: true
        )
        _ = try await rpc(method: "UpdateConversationAnnotations", body: body, baseURL: baseURL) as EmptyResponse
    }

    // Update pinned state of a conversation in upstream language_server
    public func setConversationPinned(cascadeId: String, pinned: Bool, baseURL: URL) async throws {
        let body = ConversationAnnotationUpdateReq(
            cascadeIds: [cascadeId],
            annotations: PinAnnotationsPayload(pinned: pinned),
            mergeAnnotations: true
        )
        _ = try await rpc(method: "UpdateConversationAnnotations", body: body, baseURL: baseURL) as EmptyResponse
    }

    /// Update archived state of a conversation (Antigravity 2.35+ supports archiving idle and running conversations).
    public func setConversationArchived(cascadeId: String, archived: Bool, baseURL: URL) async throws {
        let body = ConversationAnnotationUpdateReq(
            cascadeIds: [cascadeId],
            annotations: ArchiveAnnotationsPayload(archived: archived),
            mergeAnnotations: true
        )
        _ = try await rpc(method: "UpdateConversationAnnotations", body: body, baseURL: baseURL) as EmptyResponse
    }

    /// Move a top-level conversation into another project or out of its current project ("outside-of-project").
    public func moveConversationToProject(cascadeId: String, projectId: String, baseURL: URL) async throws {
        let body = ConversationAnnotationUpdateReq(
            cascadeIds: [cascadeId],
            annotations: MoveProjectAnnotationsPayload(projectId: projectId),
            mergeAnnotations: true
        )
        _ = try await rpc(method: "UpdateConversationAnnotations", body: body, baseURL: baseURL) as EmptyResponse
    }
    
    /// Unpairs this device from the gateway and cleans up server-side state.
    public func unpair(
        baseURL: URL? = nil,
        candidates: [URL] = [],
        token: String? = nil,
        deviceID: String? = nil,
        context: GatewayRequestContext? = nil
    ) async {
        let settingsSnapshot: (serverURL: URL?, deviceToken: String?, deviceID: String?, candidateURLs: [URL]) = await MainActor.run {
            (
                AppSettings.shared.serverURL,
                AppSettings.shared.deviceToken,
                AppSettings.shared.deviceID,
                AppSettings.shared.candidateEndpoints.compactMap { URL(string: $0.urlString) }
            )
        }
        let primaryURL = baseURL ?? (context == nil ? settingsSnapshot.serverURL : nil)
        let deviceToken = token ?? context?.deviceToken ?? KeychainHelper.shared.read(key: .deviceToken) ?? settingsSnapshot.deviceToken
        let targetDeviceID = deviceID ?? context?.deviceID ?? KeychainHelper.shared.read(key: .deviceID) ?? settingsSnapshot.deviceID
        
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
            targetURLs = settingsSnapshot.candidateURLs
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
        public let expandedFolderIds: [String]?
        public let collapsedFolderIds: [String]?
        public let customFolderOrder: [String]?
        public let customConversationOrder: [String: [String]]?
        public let pinnedConversationOrder: [String]?
        public let rev: Int64?
        public let updatedAtMs: Int64?
    }

    public struct ConversationOrderSyncPatch: Encodable, Sendable {
        public var orderMode: String?
        public var folderOrderAnchored: Bool?
        public var pinnedFolderIds: [String]?
        public var expandedFolderIds: [String]?
        public var collapsedFolderIds: [String]?
        public var customFolderOrder: [String]?
        public var customConversationOrder: [String: [String]]?
        public var pinnedConversationOrder: [String]?
        public var baseRev: Int64?
        public var ifUnsetOnly: Bool?

        public init(
            orderMode: String? = nil,
            folderOrderAnchored: Bool? = nil,
            pinnedFolderIds: [String]? = nil,
            expandedFolderIds: [String]? = nil,
            collapsedFolderIds: [String]? = nil,
            customFolderOrder: [String]? = nil,
            customConversationOrder: [String: [String]]? = nil,
            pinnedConversationOrder: [String]? = nil,
            baseRev: Int64? = nil,
            ifUnsetOnly: Bool? = nil
        ) {
            self.orderMode = orderMode
            self.folderOrderAnchored = folderOrderAnchored
            self.pinnedFolderIds = pinnedFolderIds
            self.expandedFolderIds = expandedFolderIds
            self.collapsedFolderIds = collapsedFolderIds
            self.customFolderOrder = customFolderOrder
            self.customConversationOrder = customConversationOrder
            self.pinnedConversationOrder = pinnedConversationOrder
            self.baseRev = baseRev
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
