import Foundation

// MARK: - 1. BrowserViewerService (Remote Live Frame & Touch Takeover)

public struct BrowserViewerTab: Codable, Hashable, Sendable, Identifiable {
    public var id: String { tabId }
    public let tabId: String
    public let title: String?
    public let url: String?
    public let active: Bool?
    public let agentOwned: Bool?
    public let loading: Bool?
    public let widthPx: Int?
    public let heightPx: Int?
    public let rootConversationId: String?

    public var displayTitle: String {
        if let t = title?.trimmingCharacters(in: .whitespacesAndNewlines), !t.isEmpty { return t }
        if let u = url?.trimmingCharacters(in: .whitespacesAndNewlines), !u.isEmpty { return u }
        return tabId
    }
}

private func decodeLosslessInt64<K: CodingKey>(from container: KeyedDecodingContainer<K>, forKey key: K) -> Int64? {
    if let intVal = try? container.decodeIfPresent(Int64.self, forKey: key) {
        return intVal
    }
    if let strVal = try? container.decodeIfPresent(String.self, forKey: key) {
        return Int64(strVal.trimmingCharacters(in: .whitespacesAndNewlines))
    }
    return nil
}

public struct BrowserTabsResponse: Codable, Sendable {
    public let ok: Bool?
    public let hasBrowserHost: Bool?
    public let needsConversation: Bool?
    public let tabs: [BrowserViewerTab]?
    public let error: String?
}

public struct BrowserOpenViewResponse: Codable, Sendable {
    public let ok: Bool?
    public let sessionId: String?
    public let streamId: String?
    public let expiresUnixMs: Int64?
    public let tab: BrowserViewerTab?
    public let error: String?

    enum CodingKeys: String, CodingKey {
        case ok, sessionId, streamId, expiresUnixMs, tab, error
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        ok = try c.decodeIfPresent(Bool.self, forKey: .ok)
        sessionId = try c.decodeIfPresent(String.self, forKey: .sessionId)
        streamId = try c.decodeIfPresent(String.self, forKey: .streamId)
        expiresUnixMs = decodeLosslessInt64(from: c, forKey: .expiresUnixMs)
        tab = try c.decodeIfPresent(BrowserViewerTab.self, forKey: .tab)
        error = try c.decodeIfPresent(String.self, forKey: .error)
    }
}

public struct BrowserFrameResponse: Codable, Sendable {
    public let ok: Bool?
    public let imageData: String?
    public let mimeType: String?
    public let widthPx: Int?
    public let heightPx: Int?
    public let tab: BrowserViewerTab?
    public let error: String?
}

public struct BrowserTakeoverResponse: Codable, Sendable {
    public let ok: Bool?
    public let controlToken: String?
    public let controlExpiresUnixMs: Int64?
    public let tab: BrowserViewerTab?
    public let error: String?

    enum CodingKeys: String, CodingKey {
        case ok, controlToken, controlExpiresUnixMs, tab, error
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        ok = try c.decodeIfPresent(Bool.self, forKey: .ok)
        controlToken = try c.decodeIfPresent(String.self, forKey: .controlToken)
        controlExpiresUnixMs = decodeLosslessInt64(from: c, forKey: .controlExpiresUnixMs)
        tab = try c.decodeIfPresent(BrowserViewerTab.self, forKey: .tab)
        error = try c.decodeIfPresent(String.self, forKey: .error)
    }
}

public struct BrowserControlResponse: Codable, Sendable {
    public let ok: Bool?
    public let tab: BrowserViewerTab?
    public let error: String?
}

// MARK: - 2. RemotingService (SSH Remote Hosts & Interactive Prompts)

public struct RemoteHostHop: Codable, Hashable, Sendable {
    public let host: String?
    public let user: String?
    public let port: Int?
    public let scheme: String?

    public init(host: String? = nil, user: String? = nil, port: Int? = nil, scheme: String? = nil) {
        self.host = host
        self.user = user
        self.port = port
        self.scheme = scheme
    }
}

public struct RemoteMultiHop: Codable, Hashable, Sendable {
    public let hops: [RemoteHostHop]?
    public let raw: String?

    enum CodingKeys: String, CodingKey {
        case hops, raw
    }

    public init(hops: [RemoteHostHop]? = nil, raw: String? = nil) {
        self.hops = hops
        self.raw = raw
    }

    public init(from decoder: Decoder) throws {
        if let single = try? decoder.singleValueContainer(),
           let rawStr = try? single.decode(String.self) {
            let trimmed = rawStr.trimmingCharacters(in: .whitespacesAndNewlines)
            self.raw = trimmed.isEmpty ? nil : trimmed
            self.hops = Self.parseHops(from: trimmed)
            return
        }
        let container = try decoder.container(keyedBy: CodingKeys.self)
        let decodedRaw = try container.decodeIfPresent(String.self, forKey: .raw)
        let decodedHops = try container.decodeIfPresent([RemoteHostHop].self, forKey: .hops)
        self.raw = decodedRaw
        if let decodedHops, !decodedHops.isEmpty {
            self.hops = decodedHops
        } else if let decodedRaw, !decodedRaw.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            self.hops = Self.parseHops(from: decodedRaw)
        } else {
            self.hops = decodedHops
        }
    }

    public static func parseHops(from raw: String) -> [RemoteHostHop] {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return [] }
        return trimmed.split(separator: "|").compactMap { part -> RemoteHostHop? in
            let seg = String(part).trimmingCharacters(in: .whitespacesAndNewlines)
            guard !seg.isEmpty else { return nil }
            if seg.contains("://"), let comps = URLComponents(string: seg) {
                let scheme = comps.scheme?.lowercased()
                let host = comps.host?.trimmingCharacters(in: .whitespacesAndNewlines)
                let user = comps.user?.trimmingCharacters(in: .whitespacesAndNewlines)
                let port = comps.port
                if let host, !host.isEmpty {
                    return RemoteHostHop(
                        host: host,
                        user: (user?.isEmpty == false ? user : nil),
                        port: port,
                        scheme: scheme
                    )
                }
            }
            var work = seg
            var user: String? = nil
            if let atIdx = work.lastIndex(of: "@") {
                let u = String(work[..<atIdx]).trimmingCharacters(in: .whitespacesAndNewlines)
                if !u.isEmpty { user = u }
                work = String(work[work.index(after: atIdx)...]).trimmingCharacters(in: .whitespacesAndNewlines)
            }
            var port: Int? = nil
            if let colonIdx = work.lastIndex(of: ":") {
                let afterBracket = work.lastIndex(of: "]").map { colonIdx > $0 } ?? true
                if afterBracket {
                    let portStr = String(work[work.index(after: colonIdx)...])
                    let candidateHost = String(work[..<colonIdx])
                    if let p = Int(portStr), p > 0, p <= 65535,
                       (!candidateHost.contains(":") || candidateHost.hasPrefix("[")) {
                        port = p
                        work = candidateHost
                    }
                }
            }
            let host = work.trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
            guard !host.isEmpty else { return nil }
            return RemoteHostHop(host: host, user: user, port: port, scheme: nil)
        }
    }
}

public struct RemoteHostDescriptor: Codable, Hashable, Sendable, Identifiable {
    public var id: String {
        if let rid = remoteId, !rid.isEmpty { return rid }
        if let n = name, !n.isEmpty { return n }
        if let raw = effectiveMultiHopRaw, !raw.isEmpty { return raw }
        if let h = remoteMultiHop?.hops?.first?.host, !h.isEmpty { return h }
        return UUID().uuidString
    }
    public let remoteId: String?
    public let name: String?
    public let description: String?
    public let type: String?
    public let remoteMultiHop: RemoteMultiHop?
    public let remoteMultiHopRaw: String?

    public var effectiveMultiHopRaw: String? {
        if let raw = remoteMultiHopRaw?.trimmingCharacters(in: .whitespacesAndNewlines), !raw.isEmpty {
            return raw
        }
        if let raw = remoteMultiHop?.raw?.trimmingCharacters(in: .whitespacesAndNewlines), !raw.isEmpty {
            return raw
        }
        return nil
    }

    public var displayName: String {
        if let n = name?.trimmingCharacters(in: .whitespacesAndNewlines), !n.isEmpty { return n }
        if let hop = remoteMultiHop?.hops?.first, let h = hop.host, !h.isEmpty {
            if let u = hop.user, !u.isEmpty { return "\(u)@\(h)" }
            return h
        }
        if let raw = effectiveMultiHopRaw, !raw.isEmpty { return raw }
        return remoteId ?? "SSH Host"
    }

    public var hostSummary: String {
        if let hops = remoteMultiHop?.hops, !hops.isEmpty {
            let formatted = hops.compactMap { hop -> String? in
                guard let h = hop.host?.trimmingCharacters(in: .whitespacesAndNewlines), !h.isEmpty else { return nil }
                let userPrefix = (hop.user?.isEmpty == false) ? "\(hop.user!)@" : ""
                let portSuffix = (hop.port != nil && hop.port != 22 && hop.port != 0) ? ":\(hop.port!)" : ""
                return "\(userPrefix)\(h)\(portSuffix)"
            }
            if !formatted.isEmpty {
                return formatted.joined(separator: " → ")
            }
        }
        if let desc = description?.trimmingCharacters(in: .whitespacesAndNewlines), !desc.isEmpty {
            return desc
        }
        return effectiveMultiHopRaw ?? ""
    }
}

public struct RemoteConnectPrompt: Codable, Hashable, Sendable {
    public let message: String
    public let isSecret: Bool?
}

public struct RemoteConnectJob: Codable, Hashable, Sendable, Identifiable {
    public var id: String { jobId }
    public let jobId: String
    public let name: String?
    public let remoteId: String?
    public let status: String // "connecting" | "prompt" | "connected" | "error"
    public let message: String?
    public let error: String?
    public let prompt: RemoteConnectPrompt?
    public let done: Bool?
    public let updatedAt: String?
}

public struct EnvironmentItem: Codable, Hashable, Sendable, Identifiable {
    public var id: String {
        if let eid = envId, !eid.isEmpty { return eid }
        if let n = name, !n.isEmpty { return n }
        return UUID().uuidString
    }
    public let envId: String?
    public let name: String?
    public let displayName: String?
    public let state: String?
    public let status: String?

    enum CodingKeys: String, CodingKey {
        case envId = "id"
        case name, displayName, state, status
    }
}

public struct RemotesListResponse: Codable, Sendable {
    public let ok: Bool?
    public let supported: Bool?
    public let unsupported: Bool?
    public let remotes: [RemoteHostDescriptor]?
    public let connected: [RemoteHostDescriptor]?
    public let environments: [EnvironmentItem]?
    public let jobs: [RemoteConnectJob]?
    public let error: String?
    public let connectedError: String?
}

public struct RemoteConnectJobResponse: Codable, Sendable {
    public let ok: Bool?
    public let job: RemoteConnectJob?
    public let error: String?
}

// MARK: - 3. Marketplace, Plugin Uninstall & Plugin/MCP OAuth

public struct MarketplaceItem: Codable, Hashable, Sendable, Identifiable {
    public let id: String
    public let name: String
    public let description: String?
    public let author: String?
    public let version: String?
    public let kind: String?
    public let installCount: Int64?
    public let userCount: Int64?
    public let homepage: String?
    public let repository: String?
    public let logo: String?
    public let marketplace: String?
    public let installed: Bool?

    public var isInstalled: Bool { installed ?? false }
}

public struct MarketplaceSearchResponse: Codable, Sendable {
    public let ok: Bool?
    public let code: String?
    public let marketplaceDisabled: Bool?
    public let items: [MarketplaceItem]?
    public let nextPageToken: String?
    public let error: String?
}

public struct PluginAuthAccountInfo: Codable, Hashable, Sendable, Identifiable {
    public var id: String { accountId }
    public let accountId: String
    public let alias: String?
    public let identity: String?
    public let label: String?
    public let isDefault: Bool?
    public let needsAuth: Bool?
    public let needsAuthReason: String?

    public var displayLabel: String {
        let base = [label, identity, alias].compactMap { $0?.trimmingCharacters(in: .whitespacesAndNewlines) }.first(where: { !$0.isEmpty }) ?? accountId
        return base
    }
}

public struct OAuthStartResponse: Codable, Sendable {
    public let ok: Bool?
    public let authUrl: String?
    public let accountId: String?
    public let mode: String?
    public let isLoopbackCallback: Bool?
    public let error: String?
}

public struct OAuthCallbackForwardResponse: Codable, Sendable {
    public let ok: Bool?
    public let statusCode: Int?
    public let message: String?
    public let error: String?
}

// MARK: - 4. Desktop Self-Update & Changelog

public struct DesktopUpdateStatus: Codable, Hashable, Sendable {
    public let ok: Bool?
    public let currentVersion: String?
    public let latestVersion: String?
    public let updateAvailable: Bool?
    public let runningCount: Int?
    public let error: String?

    public var hasUpdate: Bool { updateAvailable ?? false }
}

public struct DesktopChangelogResponse: Codable, Sendable {
    public let ok: Bool?
    public let version: String?
    public let path: String?
    public let markdown: String?
    public let error: String?
}

public struct DesktopApplyUpdateResponse: Codable, Sendable {
    public let ok: Bool?
    public let notifiedHost: Bool?
    public let message: String?
    public let error: String?
}

public struct GatewayVersionInfo: Codable, Hashable, Sendable {
    public let version: String?
    public let appName: String?
    public let os: String?

    enum CodingKeys: String, CodingKey {
        case version
        case appName = "app_name"
        case os
    }
}

public struct GatewaySelfUpdateStatus: Codable, Hashable, Sendable {
    public let ok: Bool?
    public let currentVersion: String?
    public let latestVersion: String?
    public let tag: String?
    public let channel: String?
    public let installMethod: String?
    public let hubHeadless: Bool?
    public let updateAvailable: Bool?
    public let canSelfUpdate: Bool?
    public let cannotUpdateReason: String?
    public let restartMode: String?
    public let os: String?
    public let arch: String?
    public let runningCount: Int?
    public let state: String?
    public let stageMessage: String?
    public let targetVersion: String?
    public let error: String?
    public let checkError: String?
    public let releaseUrl: String?

    public var hasUpdate: Bool { updateAvailable ?? false }
    public var isInProgress: Bool {
        switch state {
        case "checking", "downloading", "verifying", "replacing", "restarting":
            return true
        default:
            return false
        }
    }
}

public struct GatewaySelfUpdateApplyResponse: Codable, Sendable {
    public let ok: Bool?
    public let accepted: Bool?
    public let state: String?
    public let restartMode: String?
    public let message: String?
    public let error: String?
}

// MARK: - 5. Workspace Code & File Search

public struct CodeSearchHit: Codable, Hashable, Sendable, Identifiable {
    public var id: String { "\(path):\(lineNumber):\(matchStartCol ?? 0)" }
    public let path: String
    public let relativePath: String
    public let uri: String
    public let lineNumber: Int
    public let snippet: String
    public let matchStartCol: Int?
    public let matchEndCol: Int?
    public let contextBefore: [String]?
    public let contextAfter: [String]?
}

public struct CodeSearchResponse: Codable, Sendable {
    public let ok: Bool?
    public let workspaceUri: String?
    public let source: String?
    public let results: [CodeSearchHit]?
    public let error: String?
}

public struct FileSearchHit: Codable, Hashable, Sendable, Identifiable {
    public var id: String { path }
    public let path: String
    public let relativePath: String
    public let uri: String
    public let isDirectory: Bool?
}

public struct FileSearchResponse: Codable, Sendable {
    public let ok: Bool?
    public let workspaceUri: String?
    public let source: String?
    public let results: [FileSearchHit]?
    public let error: String?
}

// MARK: - 6. Artifact Version Snapshots

public struct ArtifactSnapshotItem: Codable, Hashable, Sendable, Identifiable {
    public var id: String { "\(artifactUri)#\(index)" }
    public let index: Int
    public let artifactName: String
    public let artifactUri: String
    public let content: String
    public let lastEdited: String?
    public let reviewState: String?
    public let summary: String?
}

public struct ArtifactSnapshotsResponse: Codable, Sendable {
    public let ok: Bool?
    public let cascadeId: String?
    public let snapshots: [ArtifactSnapshotItem]?
    public let error: String?
}

// MARK: - 7. Worktree PR & Conversation Starring

public struct WorktreePRResponse: Codable, Sendable {
    public let ok: Bool?
    public let prUrl: String?
    public let error: String?
}

public struct StarCascadeResponse: Codable, Sendable {
    public let ok: Bool?
    public let cascadeId: String?
    public let starred: Bool?
    public let error: String?
}

public struct MuteCascadeResponse: Codable, Sendable {
    public let ok: Bool?
    public let cascadeId: String?
    public let muted: Bool?
    public let error: String?
}

// MARK: - 8. Antigravity 2.39.0 Personal Gemini API Key & Remote Tools

public struct GeminiApiKeyStatusResponse: Codable, Sendable {
    public let supported: Bool?
    public let unsupported: Bool?
    public let hasApiKey: Bool?
    public let configured: Bool?
    public let isSet: Bool?
    public let maskedKey: String?
    public let error: String?

    public var isConfigured: Bool {
        hasApiKey == true || configured == true || isSet == true || (maskedKey?.isEmpty == false)
    }
}

public struct GeminiApiKeyUpdateResponse: Codable, Sendable {
    public let ok: Bool?
    public let unsupported: Bool?
    public let restartRequired: Bool?
    public let status: GeminiApiKeyStatusResponse?
    public let error: String?
}

public struct RemoteMoveProjectResponse: Codable, Sendable {
    public let ok: Bool?
    public let unsupported: Bool?
    public let cascadeId: String?
    public let projectId: String?
    public let standalone: Bool?
    public let message: String?
    public let error: String?
}

public struct RemoteSkillCandidate: Codable, Hashable, Sendable, Identifiable {
    public var id: String { "\(scope)|\(name)|\(path)" }
    public let name: String
    public let path: String
    public let scope: String
    public let description: String?
}

public struct RemoteSkillsListResponse: Codable, Sendable {
    public let ok: Bool?
    public let supported: Bool?
    public let unsupported: Bool?
    public let localSkills: [RemoteSkillCandidate]?
    public let error: String?
}

public struct RemotePluginItem: Codable, Hashable, Sendable, Identifiable {
    public var id: String { pluginId ?? rawId ?? name ?? UUID().uuidString }
    public let rawId: String?
    public let pluginId: String?
    public let name: String?
    public let displayName: String?
    public let isDefault: Bool?

    enum CodingKeys: String, CodingKey {
        case rawId = "id"
        case pluginId, name, displayName, isDefault
    }

    public var resolvedTitle: String {
        [displayName, name, pluginId, rawId].compactMap { $0?.trimmingCharacters(in: .whitespacesAndNewlines) }.first(where: { !$0.isEmpty }) ?? "Plugin"
    }

    public var resolvedPluginId: String {
        [pluginId, rawId, name].compactMap { $0?.trimmingCharacters(in: .whitespacesAndNewlines) }.first(where: { !$0.isEmpty }) ?? ""
    }
}

public struct RemotePluginsListResponse: Codable, Sendable {
    public let ok: Bool?
    public let supported: Bool?
    public let unsupported: Bool?
    public let plugins: [RemotePluginItem]?
    public let message: String?
    public let error: String?
}

public struct RemoteActionBasicResponse: Codable, Sendable {
    public let ok: Bool?
    public let unsupported: Bool?
    public let message: String?
    public let error: String?
}
