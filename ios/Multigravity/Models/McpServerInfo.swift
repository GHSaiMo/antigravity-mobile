import Foundation

// MARK: - MCP Server Models

public nonisolated struct McpServerSpec: Codable, Sendable, Hashable {
    public let serverName: String
    public let command: String?
    public let args: [String]?
    public let env: [String: String]?
    public let serverUrl: String?
    public let disabled: Bool?
    public let pluginName: String?
    public let pluginAuthProvider: String?
    public let originalServerName: String?

    enum CodingKeys: String, CodingKey {
        case serverName
        case command
        case args
        case env
        case serverUrl
        case disabled
        case pluginName
        case pluginAuthProvider
        case originalServerName
    }

    public init(
        serverName: String,
        command: String? = nil,
        args: [String]? = nil,
        env: [String: String]? = nil,
        serverUrl: String? = nil,
        disabled: Bool? = nil,
        pluginName: String? = nil,
        pluginAuthProvider: String? = nil,
        originalServerName: String? = nil
    ) {
        self.serverName = serverName
        self.command = command
        self.args = args
        self.env = env
        self.serverUrl = serverUrl
        self.disabled = disabled
        self.pluginName = pluginName
        self.pluginAuthProvider = pluginAuthProvider
        self.originalServerName = originalServerName
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        self.serverName = (try? c.decodeIfPresent(String.self, forKey: .serverName)) ?? ""
        self.command = try? c.decodeIfPresent(String.self, forKey: .command)
        self.args = try? c.decodeIfPresent([String].self, forKey: .args)
        self.env = try? c.decodeIfPresent([String: String].self, forKey: .env)
        self.serverUrl = try? c.decodeIfPresent(String.self, forKey: .serverUrl)
        self.disabled = try? c.decodeIfPresent(Bool.self, forKey: .disabled)
        self.pluginName = try? c.decodeIfPresent(String.self, forKey: .pluginName)
        self.pluginAuthProvider = try? c.decodeIfPresent(String.self, forKey: .pluginAuthProvider)
        self.originalServerName = try? c.decodeIfPresent(String.self, forKey: .originalServerName)
    }

    public var isPluginManaged: Bool {
        !(pluginName?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ?? true)
    }

    public var displayEndpoint: String? {
        if let cmd = command?.trimmingCharacters(in: .whitespacesAndNewlines), !cmd.isEmpty {
            return cmd.split(separator: "/").last.map(String.init) ?? cmd
        }
        if let rawUrl = serverUrl?.trimmingCharacters(in: .whitespacesAndNewlines), !rawUrl.isEmpty {
            if let u = URL(string: rawUrl), let host = u.host, !host.isEmpty {
                let path = u.path == "/" ? "" : u.path
                return host + path
            }
            return rawUrl
                .replacingOccurrences(of: "https://", with: "")
                .replacingOccurrences(of: "http://", with: "")
        }
        return nil
    }
}

public nonisolated struct McpServerInfoDetail: Codable, Sendable, Hashable {
    public let name: String?
    public let version: String?

    public init(name: String? = nil, version: String? = nil) {
        self.name = name
        self.version = version
    }
}

public nonisolated struct McpToolParamInfo: Sendable, Hashable {
    public let name: String
    public let type: String
    public let description: String
    public let isRequired: Bool
    public let defaultValue: String?
}

public nonisolated struct McpToolDefinition: Codable, Sendable, Identifiable, Hashable {
    public var id: String { "\(serverName ?? "")_\(name)" }
    public let name: String
    public let description: String?
    public let serverName: String?
    public let jsonSchemaString: String?

    public init(name: String, description: String? = nil, serverName: String? = nil, jsonSchemaString: String? = nil) {
        self.name = name
        self.description = description
        self.serverName = serverName
        self.jsonSchemaString = jsonSchemaString
    }

    /// 解析后的参数列表，供移动端参数卡片直接展示
    public var parsedParameters: [McpToolParamInfo] {
        guard let schemaStr = jsonSchemaString,
              let data = schemaStr.data(using: .utf8),
              let json = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else {
            return []
        }

        let requiredList = (json["required"] as? [String]) ?? []
        let properties = (json["properties"] as? [String: [String: Any]]) ?? [:]

        return properties.compactMap { key, val in
            let type = (val["type"] as? String) ?? "any"
            let desc = (val["description"] as? String) ?? ""
            let req = requiredList.contains(key)
            var defVal: String? = nil
            if let d = val["default"] {
                defVal = "\(d)"
            }
            return McpToolParamInfo(name: key, type: type, description: desc, isRequired: req, defaultValue: defVal)
        }.sorted { a, b in
            if a.isRequired != b.isRequired {
                return a.isRequired && !b.isRequired
            }
            return a.name < b.name
        }
    }
}

public nonisolated struct McpServerState: Codable, Sendable, Identifiable, Hashable {
    public nonisolated enum HealthKind: Sendable, Hashable {
        case ready
        case pending
        case needsAuth
        case disabled
        case disabledByAdmin
        case error
    }

    public var id: String { spec.serverName }
    public let spec: McpServerSpec
    public let status: String
    public let error: String?
    public let tools: [McpToolDefinition]?
    public let serverInfo: McpServerInfoDetail?
    public let instructions: String?
    public let toolErrors: [String]?
    public let authUrl: String?
    public let hasAuthToken: Bool?
    public let needsPluginSignIn: Bool?

    enum CodingKeys: String, CodingKey {
        case spec
        case status
        case error
        case tools
        case serverInfo
        case instructions
        case toolErrors
        case authUrl
        case hasAuthToken
        case needsPluginSignIn
    }

    public init(
        spec: McpServerSpec,
        status: String = "MCP_SERVER_STATUS_UNSPECIFIED",
        error: String? = nil,
        tools: [McpToolDefinition]? = nil,
        serverInfo: McpServerInfoDetail? = nil,
        instructions: String? = nil,
        toolErrors: [String]? = nil,
        authUrl: String? = nil,
        hasAuthToken: Bool? = nil,
        needsPluginSignIn: Bool? = nil
    ) {
        self.spec = spec
        self.status = status
        self.error = error
        self.tools = tools
        self.serverInfo = serverInfo
        self.instructions = instructions
        self.toolErrors = toolErrors
        self.authUrl = authUrl
        self.hasAuthToken = hasAuthToken
        self.needsPluginSignIn = needsPluginSignIn
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        self.spec = (try? c.decode(McpServerSpec.self, forKey: .spec)) ?? McpServerSpec(serverName: "")
        self.status = (try? c.decodeIfPresent(String.self, forKey: .status)) ?? "MCP_SERVER_STATUS_UNSPECIFIED"
        self.error = try? c.decodeIfPresent(String.self, forKey: .error)
        self.tools = try? c.decodeIfPresent([McpToolDefinition].self, forKey: .tools)
        self.serverInfo = try? c.decodeIfPresent(McpServerInfoDetail.self, forKey: .serverInfo)
        self.instructions = try? c.decodeIfPresent(String.self, forKey: .instructions)
        self.toolErrors = try? c.decodeIfPresent([String].self, forKey: .toolErrors)
        self.authUrl = try? c.decodeIfPresent(String.self, forKey: .authUrl)
        self.hasAuthToken = try? c.decodeIfPresent(Bool.self, forKey: .hasAuthToken)
        self.needsPluginSignIn = try? c.decodeIfPresent(Bool.self, forKey: .needsPluginSignIn)
    }

    public var isDisabledByAdmin: Bool {
        status.uppercased().contains("DISABLED_BY_ADMIN")
    }

    public var isDisabled: Bool {
        let upper = status.uppercased()
        return spec.disabled == true || upper.contains("STOPPED") || upper == "MCP_SERVER_STATUS_DISABLED"
    }

    public var isPending: Bool {
        let upper = status.uppercased()
        return upper.contains("PENDING") || upper.contains("STARTING")
    }

    public var needsAuthentication: Bool {
        needsPluginSignIn == true || !(authUrl?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ?? true)
    }

    public var canToggle: Bool {
        !spec.isPluginManaged && !isDisabledByAdmin
    }

    public var primaryErrorText: String? {
        if let err = error?.trimmingCharacters(in: .whitespacesAndNewlines), !err.isEmpty {
            return err
        }
        if let firstToolErr = toolErrors?.first(where: { !$0.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }) {
            return firstToolErr.trimmingCharacters(in: .whitespacesAndNewlines)
        }
        return nil
    }

    public var healthKind: HealthKind {
        if isDisabledByAdmin { return .disabledByAdmin }
        if isDisabled { return .disabled }
        let upper = status.uppercased()
        if upper.contains("READY") || upper.contains("CONNECTED") { return .ready }
        if isPending { return .pending }
        if needsAuthentication { return .needsAuth }
        if upper.contains("ERROR") || primaryErrorText != nil { return .error }
        return .pending
    }

    public var isReady: Bool {
        healthKind == .ready
    }

    public var statusTitle: String {
        switch healthKind {
        case .ready: return String(localized: "就绪")
        case .pending: return String(localized: "连接中")
        case .needsAuth: return String(localized: "待登录")
        case .disabled: return String(localized: "已停用")
        case .disabledByAdmin: return String(localized: "管理员已禁用")
        case .error: return String(localized: "异常")
        }
    }

    public var toolCount: Int {
        tools?.count ?? 0
    }
}

public nonisolated struct GetMcpServerStatesResponse: Codable, Sendable {
    public let states: [McpServerState]?

    public init(states: [McpServerState]? = nil) {
        self.states = states
    }
}

// MARK: - Skills Models

public nonisolated struct SkillInfo: Codable, Sendable, Identifiable, Hashable {
    public var id: String { name }
    public let name: String
    public let description: String?
    public let path: String?
    public let content: String?

    public init(name: String, description: String? = nil, path: String? = nil, content: String? = nil) {
        self.name = name
        self.description = description
        self.path = path
        self.content = content
    }

    public var isBuiltin: Bool {
        path?.contains("builtin") == true
    }

    public var locationCategory: String {
        if isBuiltin { return String(localized: "内置技能") }
        if path?.contains(".gemini/config") == true { return String(localized: "用户技能") }
        return String(localized: "工作区技能")
    }
}

public nonisolated struct GetAllSkillsResponse: Codable, Sendable {
    public let skills: [SkillInfo]?

    public init(skills: [SkillInfo]? = nil) {
        self.skills = skills
    }
}
