import Foundation

/// Lightweight content-addressed reference to a file or image uploaded via `POST /api/v1/attachments`.
public nonisolated struct RoamingDraftAttachment: Codable, Equatable, Hashable, Sendable, Identifiable {
    public var id: String { attachmentId }
    public let attachmentId: String
    public let kind: String // "image" | "file" | "audio" | "video" | etc.
    public let filename: String
    public let mimeType: String?
    public let sizeBytes: Int64?
    public let sha256: String?
    public let gatewayPath: String?
    public let estimatedTokens: Int?
    public let addedAtMs: Int64?
    public let addedByDeviceId: String?

    private static let rasterImageExtensions: Set<String> = [
        "jpg", "jpeg", "png", "gif", "webp", "heic", "heif", "bmp", "avif"
    ]
    private static let nonRasterImageExtensions: Set<String> = [
        "dwg", "dxf", "svg", "svgz", "psd", "ai", "eps", "tif", "tiff", "ico", "cur",
        "dng", "cr2", "cr3", "nef", "arw", "orf", "rw2", "raf"
    ]
    private static let rasterImageMimes: Set<String> = [
        "image/png", "image/jpeg", "image/jpg", "image/webp", "image/gif",
        "image/bmp", "image/x-ms-bmp", "image/heic", "image/heif", "image/avif"
    ]

    public var isImage: Bool {
        let baseMime = mimeType?
            .split(separator: ";", maxSplits: 1)
            .first?
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .lowercased() ?? ""
        let ext = (filename as NSString).pathExtension.lowercased()
        // Intentionally exclude SVG and non-raster `image/*` formats (e.g. DWG/DXF/PSD) from inline image classification.
        if Self.nonRasterImageExtensions.contains(ext) { return false }
        if baseMime.hasPrefix("image/") && !Self.rasterImageMimes.contains(baseMime) { return false }
        if kind.lowercased() == "image" { return true }
        if Self.rasterImageExtensions.contains(ext) { return true }
        return Self.rasterImageMimes.contains(baseMime)
    }

    public var dedupKey: String {
        if let sha = sha256?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased(), !sha.isEmpty {
            return "sha:\(sha)"
        }
        return "id:\(attachmentId.trimmingCharacters(in: .whitespacesAndNewlines).lowercased())"
    }

    public init(
        attachmentId: String,
        kind: String,
        filename: String,
        mimeType: String? = nil,
        sizeBytes: Int64? = nil,
        sha256: String? = nil,
        gatewayPath: String? = nil,
        estimatedTokens: Int? = nil,
        addedAtMs: Int64? = nil,
        addedByDeviceId: String? = nil
    ) {
        self.attachmentId = attachmentId
        self.kind = kind
        self.filename = filename
        self.mimeType = mimeType
        self.sizeBytes = sizeBytes
        self.sha256 = sha256
        self.gatewayPath = gatewayPath
        self.estimatedTokens = estimatedTokens
        self.addedAtMs = addedAtMs
        self.addedByDeviceId = addedByDeviceId
    }

    enum CodingKeys: String, CodingKey {
        case attachmentId
        case kind
        case filename
        case mimeType
        case sizeBytes
        case sha256
        case gatewayPath
        case estimatedTokens
        case addedAtMs
        case addedByDeviceId
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        self.attachmentId = try c.decodeIfPresent(String.self, forKey: .attachmentId) ?? ""
        self.kind = try c.decodeIfPresent(String.self, forKey: .kind) ?? "file"
        self.filename = try c.decodeIfPresent(String.self, forKey: .filename) ?? self.attachmentId
        self.mimeType = try c.decodeIfPresent(String.self, forKey: .mimeType)
        self.sizeBytes = try c.decodeIfPresent(Int64.self, forKey: .sizeBytes)
        self.sha256 = try c.decodeIfPresent(String.self, forKey: .sha256)
        self.gatewayPath = try c.decodeIfPresent(String.self, forKey: .gatewayPath)
        self.estimatedTokens = try c.decodeIfPresent(Int.self, forKey: .estimatedTokens)
        self.addedAtMs = try c.decodeIfPresent(Int64.self, forKey: .addedAtMs)
        self.addedByDeviceId = try c.decodeIfPresent(String.self, forKey: .addedByDeviceId)
    }
}

/// Optional Desktop Web Lexical editor JSON sidecar bound to `baseTextHash`.
public nonisolated struct RoamingDraftRichText: Codable, Equatable, Hashable, Sendable {
    public let format: String
    public let baseTextHash: String?
    public let payloadJson: String

    public init(format: String, baseTextHash: String? = nil, payloadJson: String) {
        self.format = format
        self.baseTextHash = baseTextHash
        self.payloadJson = payloadJson
    }

    enum CodingKeys: String, CodingKey {
        case format
        case baseTextHash
        case payloadJson
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        self.format = try c.decodeIfPresent(String.self, forKey: .format) ?? "lexical-v1"
        self.baseTextHash = try c.decodeIfPresent(String.self, forKey: .baseTextHash)
        self.payloadJson = try c.decodeIfPresent(String.self, forKey: .payloadJson) ?? ""
    }
}

/// Cross-device roaming draft persisted on the Gateway/Hub (`/gateway/drafts`).
public nonisolated struct RoamingDraft: Codable, Equatable, Hashable, Sendable {
    public let scopeKey: String
    public let rev: UInt64
    public let globalRev: UInt64
    public let text: String
    public let textHash: String
    public let richText: RoamingDraftRichText?
    public let attachments: [RoamingDraftAttachment]
    public let removedAttachmentIds: [String]
    public let workspaceUri: String
    public let workspaceName: String
    public let title: String
    public let updatedAtMs: Int64
    public let updatedByDeviceId: String
    public let updatedByDeviceLabel: String
    public let deleted: Bool
    public let deletedReason: String
    public let sentTextHash: String
    public let sentAttachmentIds: [String]

    public init(
        scopeKey: String,
        rev: UInt64,
        globalRev: UInt64,
        text: String,
        textHash: String = "",
        richText: RoamingDraftRichText? = nil,
        attachments: [RoamingDraftAttachment] = [],
        removedAttachmentIds: [String] = [],
        workspaceUri: String = "",
        workspaceName: String = "",
        title: String = "",
        updatedAtMs: Int64 = 0,
        updatedByDeviceId: String = "",
        updatedByDeviceLabel: String = "",
        deleted: Bool = false,
        deletedReason: String = "",
        sentTextHash: String = "",
        sentAttachmentIds: [String] = []
    ) {
        self.scopeKey = scopeKey
        self.rev = rev
        self.globalRev = globalRev
        self.text = text
        self.textHash = textHash
        self.richText = richText
        self.attachments = attachments
        self.removedAttachmentIds = removedAttachmentIds
        self.workspaceUri = workspaceUri
        self.workspaceName = workspaceName
        self.title = title
        self.updatedAtMs = updatedAtMs
        self.updatedByDeviceId = updatedByDeviceId
        self.updatedByDeviceLabel = updatedByDeviceLabel
        self.deleted = deleted
        self.deletedReason = deletedReason
        self.sentTextHash = sentTextHash
        self.sentAttachmentIds = sentAttachmentIds
    }

    enum CodingKeys: String, CodingKey {
        case scopeKey
        case rev
        case globalRev
        case text
        case textHash
        case richText
        case attachments
        case removedAttachmentIds
        case workspaceUri
        case workspaceName
        case title
        case updatedAtMs
        case updatedByDeviceId
        case updatedByDeviceLabel
        case deleted
        case deletedReason
        case sentTextHash
        case sentAttachmentIds
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        self.scopeKey = try c.decodeIfPresent(String.self, forKey: .scopeKey) ?? ""
        self.rev = try c.decodeIfPresent(UInt64.self, forKey: .rev) ?? 0
        self.globalRev = try c.decodeIfPresent(UInt64.self, forKey: .globalRev) ?? 0
        self.text = try c.decodeIfPresent(String.self, forKey: .text) ?? ""
        self.textHash = try c.decodeIfPresent(String.self, forKey: .textHash) ?? ""
        self.richText = try c.decodeIfPresent(RoamingDraftRichText.self, forKey: .richText)
        self.attachments = try c.decodeIfPresent([RoamingDraftAttachment].self, forKey: .attachments) ?? []
        self.removedAttachmentIds = try c.decodeIfPresent([String].self, forKey: .removedAttachmentIds) ?? []
        self.workspaceUri = try c.decodeIfPresent(String.self, forKey: .workspaceUri) ?? ""
        self.workspaceName = try c.decodeIfPresent(String.self, forKey: .workspaceName) ?? ""
        self.title = try c.decodeIfPresent(String.self, forKey: .title) ?? ""
        self.updatedAtMs = try c.decodeIfPresent(Int64.self, forKey: .updatedAtMs) ?? 0
        self.updatedByDeviceId = try c.decodeIfPresent(String.self, forKey: .updatedByDeviceId) ?? ""
        self.updatedByDeviceLabel = try c.decodeIfPresent(String.self, forKey: .updatedByDeviceLabel) ?? ""
        self.deleted = try c.decodeIfPresent(Bool.self, forKey: .deleted) ?? false
        self.deletedReason = try c.decodeIfPresent(String.self, forKey: .deletedReason) ?? ""
        self.sentTextHash = try c.decodeIfPresent(String.self, forKey: .sentTextHash) ?? ""
        self.sentAttachmentIds = try c.decodeIfPresent([String].self, forKey: .sentAttachmentIds) ?? []
    }
}

/// Real-time change notification carried inside `/gateway/events` WebSocket `type == "drafts_changed"` frames.
public nonisolated struct DraftChangeEvent: Codable, Equatable, Hashable, Sendable {
    public let scopeKey: String
    public let rev: UInt64
    public let globalRev: UInt64
    public let updatedAtMs: Int64
    public let updatedByDeviceId: String
    public let updatedByDeviceLabel: String
    public let deleted: Bool
    public let deletedReason: String
    public let sentTextHash: String
    public let sentAttachmentIds: [String]

    public init(
        scopeKey: String,
        rev: UInt64,
        globalRev: UInt64,
        updatedAtMs: Int64 = 0,
        updatedByDeviceId: String = "",
        updatedByDeviceLabel: String = "",
        deleted: Bool = false,
        deletedReason: String = "",
        sentTextHash: String = "",
        sentAttachmentIds: [String] = []
    ) {
        self.scopeKey = scopeKey
        self.rev = rev
        self.globalRev = globalRev
        self.updatedAtMs = updatedAtMs
        self.updatedByDeviceId = updatedByDeviceId
        self.updatedByDeviceLabel = updatedByDeviceLabel
        self.deleted = deleted
        self.deletedReason = deletedReason
        self.sentTextHash = sentTextHash
        self.sentAttachmentIds = sentAttachmentIds
    }

    enum CodingKeys: String, CodingKey {
        case scopeKey
        case rev
        case globalRev
        case updatedAtMs
        case updatedByDeviceId
        case updatedByDeviceLabel
        case deleted
        case deletedReason
        case sentTextHash
        case sentAttachmentIds
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        self.scopeKey = try c.decodeIfPresent(String.self, forKey: .scopeKey) ?? ""
        self.rev = try c.decodeIfPresent(UInt64.self, forKey: .rev) ?? 0
        self.globalRev = try c.decodeIfPresent(UInt64.self, forKey: .globalRev) ?? 0
        self.updatedAtMs = try c.decodeIfPresent(Int64.self, forKey: .updatedAtMs) ?? 0
        self.updatedByDeviceId = try c.decodeIfPresent(String.self, forKey: .updatedByDeviceId) ?? ""
        self.updatedByDeviceLabel = try c.decodeIfPresent(String.self, forKey: .updatedByDeviceLabel) ?? ""
        self.deleted = try c.decodeIfPresent(Bool.self, forKey: .deleted) ?? false
        self.deletedReason = try c.decodeIfPresent(String.self, forKey: .deletedReason) ?? ""
        self.sentTextHash = try c.decodeIfPresent(String.self, forKey: .sentTextHash) ?? ""
        self.sentAttachmentIds = try c.decodeIfPresent([String].self, forKey: .sentAttachmentIds) ?? []
    }
}

/// Response of `GET /gateway/drafts` (full or incremental via `?sinceRev=`).
public nonisolated struct DraftListResponse: Codable, Equatable, Sendable {
    public let globalRev: UInt64
    public let serverTimeMs: Int64?
    public let cloudDraftSend: Bool?
    public let btwMediaAttachmentIds: Bool?
    public let drafts: [String: RoamingDraft]

    enum CodingKeys: String, CodingKey {
        case globalRev
        case serverTimeMs
        case cloudDraftSend
        case btwMediaAttachmentIds
        case drafts
    }

    public init(globalRev: UInt64 = 0, serverTimeMs: Int64? = nil, cloudDraftSend: Bool? = nil, btwMediaAttachmentIds: Bool? = nil, drafts: [String: RoamingDraft] = [:]) {
        self.globalRev = globalRev
        self.serverTimeMs = serverTimeMs
        self.cloudDraftSend = cloudDraftSend
        self.btwMediaAttachmentIds = btwMediaAttachmentIds
        self.drafts = drafts
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        self.globalRev = try c.decodeIfPresent(UInt64.self, forKey: .globalRev) ?? 0
        self.serverTimeMs = try c.decodeIfPresent(Int64.self, forKey: .serverTimeMs)
        self.cloudDraftSend = try c.decodeIfPresent(Bool.self, forKey: .cloudDraftSend)
        self.btwMediaAttachmentIds = try c.decodeIfPresent(Bool.self, forKey: .btwMediaAttachmentIds)
        self.drafts = try c.decodeIfPresent([String: RoamingDraft].self, forKey: .drafts) ?? [:]
    }
}

/// Response of `GET /gateway/drafts?scopeKey=...`.
public nonisolated struct DraftSingleResponse: Codable, Equatable, Sendable {
    public let globalRev: UInt64
    public let serverTimeMs: Int64?
    public let cloudDraftSend: Bool?
    public let btwMediaAttachmentIds: Bool?
    public let draft: RoamingDraft?

    enum CodingKeys: String, CodingKey {
        case globalRev
        case serverTimeMs
        case cloudDraftSend
        case btwMediaAttachmentIds
        case draft
    }

    public init(globalRev: UInt64 = 0, serverTimeMs: Int64? = nil, cloudDraftSend: Bool? = nil, btwMediaAttachmentIds: Bool? = nil, draft: RoamingDraft? = nil) {
        self.globalRev = globalRev
        self.serverTimeMs = serverTimeMs
        self.cloudDraftSend = cloudDraftSend
        self.btwMediaAttachmentIds = btwMediaAttachmentIds
        self.draft = draft
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        self.globalRev = try c.decodeIfPresent(UInt64.self, forKey: .globalRev) ?? 0
        self.serverTimeMs = try c.decodeIfPresent(Int64.self, forKey: .serverTimeMs)
        self.cloudDraftSend = try c.decodeIfPresent(Bool.self, forKey: .cloudDraftSend)
        self.btwMediaAttachmentIds = try c.decodeIfPresent(Bool.self, forKey: .btwMediaAttachmentIds)
        self.draft = try c.decodeIfPresent(RoamingDraft.self, forKey: .draft)
    }
}

/// Payload of `PUT /gateway/drafts`.
public nonisolated struct DraftPutRequest: Codable, Equatable, Sendable {
    public let scopeKey: String
    public let baseRev: UInt64
    public let deviceId: String?
    public let deviceLabel: String?
    public let text: String
    public let richText: RoamingDraftRichText?
    public let attachments: [RoamingDraftAttachment]?
    public let removedAttachmentIds: [String]?
    public let workspaceUri: String?
    public let workspaceName: String?
    public let title: String?
    public let force: Bool?
    public let clear: Bool?
    public let reason: String?

    public init(
        scopeKey: String,
        baseRev: UInt64,
        deviceId: String? = nil,
        deviceLabel: String? = nil,
        text: String,
        richText: RoamingDraftRichText? = nil,
        attachments: [RoamingDraftAttachment]? = nil,
        removedAttachmentIds: [String]? = nil,
        workspaceUri: String? = nil,
        workspaceName: String? = nil,
        title: String? = nil,
        force: Bool? = nil,
        clear: Bool? = nil,
        reason: String? = nil
    ) {
        self.scopeKey = scopeKey
        self.baseRev = baseRev
        self.deviceId = deviceId
        self.deviceLabel = deviceLabel
        self.text = text
        self.richText = richText
        self.attachments = attachments
        self.removedAttachmentIds = removedAttachmentIds
        self.workspaceUri = workspaceUri
        self.workspaceName = workspaceName
        self.title = title
        self.force = force
        self.clear = clear
        self.reason = reason
    }
}

/// Response of `PUT /gateway/drafts` and `DELETE /gateway/drafts`.
/// Handles both `200 OK` (`"ok"`, `"merged"`, `"superseded_by_sent"`) and `409 Conflict` (`"conflict"` with `serverDraft` + `mergedAttachments`).
public nonisolated struct DraftPutResponse: Codable, Equatable, Sendable {
    public let status: String
    public let error: String?
    public let globalRev: UInt64
    public let cloudDraftSend: Bool?
    public let btwMediaAttachmentIds: Bool?
    public let draft: RoamingDraft?
    public let serverDraft: RoamingDraft?
    public let mergedAttachments: [RoamingDraftAttachment]?
    public var httpStatusCode: Int

    public var isConflict: Bool {
        httpStatusCode == 409 || status == "conflict"
    }

    public var isSupersededBySent: Bool {
        status == "superseded_by_sent"
    }

    public var isMerged: Bool {
        status == "merged"
    }

    enum CodingKeys: String, CodingKey {
        case status
        case error
        case globalRev
        case cloudDraftSend
        case btwMediaAttachmentIds
        case draft
        case serverDraft
        case mergedAttachments
    }

    public init(
        status: String,
        error: String? = nil,
        globalRev: UInt64 = 0,
        cloudDraftSend: Bool? = nil,
        btwMediaAttachmentIds: Bool? = nil,
        draft: RoamingDraft? = nil,
        serverDraft: RoamingDraft? = nil,
        mergedAttachments: [RoamingDraftAttachment]? = nil,
        httpStatusCode: Int = 200
    ) {
        self.status = status
        self.error = error
        self.globalRev = globalRev
        self.cloudDraftSend = cloudDraftSend
        self.btwMediaAttachmentIds = btwMediaAttachmentIds
        self.draft = draft
        self.serverDraft = serverDraft
        self.mergedAttachments = mergedAttachments
        self.httpStatusCode = httpStatusCode
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        self.status = try c.decodeIfPresent(String.self, forKey: .status) ?? "ok"
        self.error = try c.decodeIfPresent(String.self, forKey: .error)
        self.globalRev = try c.decodeIfPresent(UInt64.self, forKey: .globalRev) ?? 0
        self.cloudDraftSend = try c.decodeIfPresent(Bool.self, forKey: .cloudDraftSend)
        self.btwMediaAttachmentIds = try c.decodeIfPresent(Bool.self, forKey: .btwMediaAttachmentIds)
        self.draft = try c.decodeIfPresent(RoamingDraft.self, forKey: .draft)
        self.serverDraft = try c.decodeIfPresent(RoamingDraft.self, forKey: .serverDraft)
        self.mergedAttachments = try c.decodeIfPresent([RoamingDraftAttachment].self, forKey: .mergedAttachments)
        self.httpStatusCode = (self.status == "conflict") ? 409 : 200
    }
}

/// Non-blocking conflict state published per scope when a concurrent cross-device edit collides with an active composer or returns 409 Conflict.
public nonisolated struct DraftConflictState: Equatable, Identifiable, Sendable {
    public var id: String { "\(scopeKey)#\(remoteDraft.rev)#\(remoteDraft.deleted ? "d" : "u")" }
    public let scopeKey: String
    public let localText: String
    public let localAttachments: [RoamingDraftAttachment]
    public let remoteDraft: RoamingDraft
    public let mergedAttachments: [RoamingDraftAttachment]
    public let detectedAt: Date

    public var remoteDeviceLabel: String {
        let label = remoteDraft.updatedByDeviceLabel.trimmingCharacters(in: .whitespacesAndNewlines)
        return label.isEmpty ? String(localized: "其他设备") : label
    }

    public init(
        scopeKey: String,
        localText: String,
        localAttachments: [RoamingDraftAttachment],
        remoteDraft: RoamingDraft,
        mergedAttachments: [RoamingDraftAttachment],
        detectedAt: Date = Date()
    ) {
        self.scopeKey = scopeKey
        self.localText = localText
        self.localAttachments = localAttachments
        self.remoteDraft = remoteDraft
        self.mergedAttachments = mergedAttachments
        self.detectedAt = detectedAt
    }
}

/// Links local draft image bytes (identified by SHA-256 of local JPEG data) to its uploaded Gateway attachment record.
public nonisolated struct DraftImageAttachmentRecord: Codable, Equatable, Sendable {
    public let localHash: String
    public let attachment: RoamingDraftAttachment
    /// True when the local bytes are a `?preview=thumb` downloaded from a remote device's draft
    /// (sending should reference `attachment.attachmentId` rather than inline thumbnail bytes).
    public let isThumbnailOnly: Bool

    public init(localHash: String, attachment: RoamingDraftAttachment, isThumbnailOnly: Bool) {
        self.localHash = localHash
        self.attachment = attachment
        self.isThumbnailOnly = isThumbnailOnly
    }
}
