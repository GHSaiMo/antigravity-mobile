import Foundation

public nonisolated struct ProjectItem: Identifiable, Hashable, Codable, Sendable {
    public var id: String {
        if let rawId, !rawId.isEmpty { return rawId }
        return uri
    }
    public let rawId: String?
    public let name: String
    public var alias: String?
    public let uri: String
    public let path: String
    public let isWorkspace: Bool
    public let isVirtual: Bool
    public let isCloud: Bool
    public let archived: Bool
    public let backend: String?
    public let sessionCount: Int
    public let lastActive: Date?
    
    enum CodingKeys: String, CodingKey {
        case rawId = "id"
        case name, alias, uri, path, isWorkspace, isVirtual, isCloud, archived, backend, sessionCount, lastActive
    }
    
    public init(
        rawId: String? = nil,
        name: String,
        alias: String? = nil,
        uri: String,
        path: String,
        isWorkspace: Bool,
        isVirtual: Bool = false,
        isCloud: Bool = false,
        archived: Bool = false,
        backend: String? = nil,
        sessionCount: Int = 0,
        lastActive: Date? = nil
    ) {
        self.rawId = rawId
        self.name = name
        self.alias = alias
        self.uri = uri
        self.path = path
        self.isWorkspace = isWorkspace
        self.isVirtual = isVirtual
        self.isCloud = isCloud
        self.archived = archived
        self.backend = backend
        self.sessionCount = sessionCount
        self.lastActive = lastActive
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        let decodedRawId = try c.decodeIfPresent(String.self, forKey: .rawId)
        let decodedURI = try c.decodeIfPresent(String.self, forKey: .uri) ?? ""
        let decodedIsCloud = try c.decodeIfPresent(Bool.self, forKey: .isCloud) ?? false
        self.rawId = decodedRawId
        self.name = try c.decode(String.self, forKey: .name)
        self.alias = try c.decodeIfPresent(String.self, forKey: .alias)
        self.uri = decodedURI
        self.path = try c.decodeIfPresent(String.self, forKey: .path) ?? ""
        self.isWorkspace = try c.decodeIfPresent(Bool.self, forKey: .isWorkspace) ?? false
        self.isVirtual = try c.decodeIfPresent(Bool.self, forKey: .isVirtual)
            ?? (decodedURI.isEmpty && !decodedIsCloud && decodedRawId != nil && decodedRawId != "" && decodedRawId != "outside-of-project")
        self.isCloud = decodedIsCloud
        self.archived = try c.decodeIfPresent(Bool.self, forKey: .archived) ?? false
        self.backend = try c.decodeIfPresent(String.self, forKey: .backend)
        self.sessionCount = try c.decodeIfPresent(Int.self, forKey: .sessionCount) ?? 0
        self.lastActive = try c.decodeIfPresent(Date.self, forKey: .lastActive)
    }
    
    public var displayName: String {
        if let alias, !alias.trimmingCharacters(in: .whitespaces).isEmpty { return alias }
        return name
    }
    
    public var hasCustomAlias: Bool {
        guard let alias, !alias.trimmingCharacters(in: .whitespaces).isEmpty else { return false }
        return alias != name
    }
    
    public var relativeTimeString: String {
        guard let date = lastActive else { return "" }
        let diff = Date().timeIntervalSince(date)
        if diff < 60 { return String(localized: "刚刚") }
        if diff < 3600 { return String(localized: "\(Int(diff / 60))分钟前", locale: AppUILanguage.westernDigitLocale) }
        if diff < 86400 { return String(localized: "\(Int(diff / 3600))小时前", locale: AppUILanguage.westernDigitLocale) }
        return String(localized: "\(Int(diff / 86400))天前", locale: AppUILanguage.westernDigitLocale)
    }
    
    public static var pureChat: ProjectItem {
        ProjectItem(
            rawId: "outside-of-project",
            name: "Chat",
            uri: "",
            path: String(localized: "新对话 · 不关联任何工作区"),
            isWorkspace: false
        )
    }

    public static func cloudChat(backend: String? = nil) -> ProjectItem {
        ProjectItem(
            rawId: "outside-of-project",
            name: "Chat",
            uri: "",
            path: String(localized: "在云端环境运行"),
            isWorkspace: false,
            isCloud: true,
            backend: backend
        )
    }
    
    public var isPureChat: Bool {
        if let rawId, !rawId.isEmpty, rawId != "outside-of-project" {
            return false
        }
        return rawId == "outside-of-project" || name == "Chat" || (uri.isEmpty && (path.contains("不关联任何工作区") || path == String(localized: "新对话 · 不关联任何工作区")))
    }
}

public nonisolated struct CreateCascadeResponsePayload: Codable, Sendable {
    public let cascadeId: String?
    public let status: String?
    public let error: String?
}
