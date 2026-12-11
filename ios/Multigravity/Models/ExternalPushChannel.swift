import Foundation

// MARK: - Provider / Event / ClickMode / Language Enums

/// 外部推送渠道服务商类型，与网关 `internal/notifier/webhook_store.go` 保持 1:1 契约对齐。
public nonisolated enum ExternalPushChannelType: String, CaseIterable, Identifiable, Codable, Sendable {
    case bark, feishu, dingtalk, telegram, discord, slack, webhook

    public var id: String { rawValue }

    /// 列表圆角头像短字（简中「飞/钉」、繁中「飛/釘」、其余 12 语种「FS/DT」，新增 Discord「DC」与 Slack「SL」）。
    public var avatarText: String {
        switch self {
        case .bark: return "B"
        case .feishu:
            switch Self.currentAvatarScript {
            case .zhHans: return "飞"
            case .zhHant: return "飛"
            case .latin: return "FS"
            }
        case .dingtalk:
            switch Self.currentAvatarScript {
            case .zhHans: return "钉"
            case .zhHant: return "釘"
            case .latin: return "DT"
            }
        case .telegram: return "TG"
        case .discord: return "DC"
        case .slack: return "SL"
        case .webhook: return "WH"
        }
    }

    private enum AvatarScript { case zhHans, zhHant, latin }

    private static var currentAvatarScript: AvatarScript {
        let primary = (Bundle.main.preferredLocalizations.first ?? Locale.preferredLanguages.first ?? "en")
            .replacingOccurrences(of: "_", with: "-")
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .lowercased()
        if primary.hasPrefix("zh-hant")
            || primary.contains("-hant")
            || primary.hasPrefix("zh-tw")
            || primary.hasPrefix("zh-hk")
            || primary.hasPrefix("zh-mo") {
            return .zhHant
        }
        if primary == "zh" || primary.hasPrefix("zh-") {
            return .zhHans
        }
        return .latin
    }

    /// 当前界面是否为简体中文（Plan A 4-vs-4 渠道分区唯一判断口径：简中走国内 4 项，其余 13 语种含繁中走海外 4 项）。
    public static var isSimplifiedChineseLocale: Bool {
        currentAvatarScript == .zhHans
    }

    /// 新建渠道时的语种默认渠道类型：简体中文默认 Bark，其余 13 语种默认 Telegram。
    public static func defaultType(isSimplifiedChinese: Bool = isSimplifiedChineseLocale) -> ExternalPushChannelType {
        isSimplifiedChinese ? .bark : .telegram
    }

    /// 4-vs-4 语种自适应新建/编辑渠道列表：
    /// - 简体中文：`[bark, feishu, dingtalk, webhook]`
    /// - 其余 13 语种（含繁体中文）：`[telegram, discord, slack, webhook]`
    /// - 若编辑已有跨语种旧渠道（`current` 不在当前 4 项中），保留追加该类型以确保零数据丢失、可随时编辑查看。
    public static func selectableCases(
        including current: ExternalPushChannelType? = nil,
        isSimplifiedChinese: Bool = isSimplifiedChineseLocale
    ) -> [ExternalPushChannelType] {
        var list: [ExternalPushChannelType] = isSimplifiedChinese
            ? [.bark, .feishu, .dingtalk, .webhook]
            : [.telegram, .discord, .slack, .webhook]
        if let current, !list.contains(current) {
            list.append(current)
        }
        return list
    }

    public var displayName: String {
        switch self {
        case .bark: return "Bark"
        case .feishu: return String(localized: "飞书")
        case .dingtalk: return String(localized: "钉钉")
        case .telegram: return "Telegram"
        case .discord: return "Discord"
        case .slack: return "Slack"
        case .webhook: return String(localized: "通用 Webhook")
        }
    }

    /// 4 渠道分段选择器紧凑标签，避免窄屏截断。
    public var segmentedLabel: String {
        switch self {
        case .bark: return "Bark"
        case .feishu:
            let label = String(localized: "飞书")
            return label.contains("/") ? "Feishu" : label
        case .dingtalk: return String(localized: "钉钉")
        case .telegram: return "Telegram"
        case .discord: return "Discord"
        case .slack: return "Slack"
        case .webhook: return "Webhook"
        }
    }

    public var defaultName: String { displayName }

    public var urlPlaceholder: String {
        switch self {
        case .bark: return "https://api.day.app/your_device_key"
        case .feishu: return "https://open.feishu.cn/open-apis/bot/v2/hook/..."
        case .dingtalk: return "https://oapi.dingtalk.com/robot/send?access_token=..."
        case .telegram: return ""
        case .discord: return "https://discord.com/api/webhooks/..."
        case .slack: return "https://hooks.slack.com/services/..."
        case .webhook: return "https://example.com/webhook"
        }
    }

    public var secretFieldLabel: String {
        switch self {
        case .bark: return String(localized: "加密密钥")
        case .feishu, .dingtalk: return String(localized: "加签密钥")
        case .telegram: return "Bot Token"
        case .discord, .slack: return ""
        case .webhook: return String(localized: "签名密钥")
        }
    }

    /// 飞书 / 钉钉 / 通用 Webhook 共用 `secret` / `clear_secret` 字段（Discord / Slack 无需密钥）。
    public var usesSigningSecret: Bool {
        self == .feishu || self == .dingtalk || self == .webhook
    }

    public static func normalized(_ raw: String?) -> ExternalPushChannelType {
        let key = (raw ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        return ExternalPushChannelType(rawValue: key) ?? defaultType()
    }
}

/// 网关支持的 6 类推送事件过滤键，顺序与后端 `canonicalPushEventOrder` 一致。
public nonisolated enum ExternalPushEventKey: String, CaseIterable, Identifiable, Codable, Sendable {
    case action, proceed, complete, stall, quota, cockpit

    public var id: String { rawValue }

    public var displayName: String {
        switch self {
        case .action: return String(localized: "审批 / 提问")
        case .proceed: return String(localized: "方案确认")
        case .complete: return String(localized: "完成 / 失败")
        case .stall: return String(localized: "任务卡死")
        case .quota: return String(localized: "低额度预警")
        case .cockpit: return String(localized: "座舱离线")
        }
    }
}

/// Bark 通知点击跳转策略。
public nonisolated enum ExternalPushClickMode: String, CaseIterable, Identifiable, Codable, Sendable {
    case auto, app, web, none

    public var id: String { rawValue }

    public var displayName: String {
        switch self {
        case .auto: return String(localized: "自动适配")
        case .app: return String(localized: "原生 App (antigravity://)")
        case .web: return String(localized: "Web 控制台")
        case .none: return String(localized: "不跳转")
        }
    }

    public static func normalized(_ raw: String?) -> ExternalPushClickMode {
        let key = (raw ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        return ExternalPushClickMode(rawValue: key) ?? .auto
    }
}

/// 通知语言可选项（留空表示跟随网关默认 + 20 个原生语种）。
public nonisolated struct ExternalPushLanguageOption: Identifiable, Hashable, Sendable {
    public let code: String
    public let nativeName: String
    public var id: String { code }

    public init(code: String, nativeName: String) {
        self.code = code
        self.nativeName = nativeName
    }

    private static let rawLangPairs: [(String, String)] = [
        ("zh", "简体中文"), ("zh-Hant", "繁體中文"), ("en", "English"), ("ja", "日本語"),
        ("ko", "한국어"), ("tr", "Türkçe"), ("vi", "Tiếng Việt"), ("pt-BR", "Português"),
        ("ru", "Русский"), ("es", "Español"), ("de", "Deutsch"), ("fr", "Français"),
        ("id", "Bahasa Indonesia"), ("th", "ไทย"), ("it", "Italiano"), ("pl", "Polski"),
        ("ar", "العربية"), ("uk", "Українська"), ("he", "עברית"), ("ms", "Bahasa Melayu"),
    ]
    private static let allowedCodes: Set<String> = Set([""] + rawLangPairs.map(\.0))

    public static var allOptions: [ExternalPushLanguageOption] {
        [ExternalPushLanguageOption(code: "", nativeName: String(localized: "跟随网关默认"))]
            + rawLangPairs.map { ExternalPushLanguageOption(code: $0.0, nativeName: $0.1) }
    }

    public static func normalizeCode(_ raw: String?) -> String {
        let cleaned = (raw ?? "")
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .replacingOccurrences(of: "_", with: "-")
        if cleaned.isEmpty { return "" }
        let lower = cleaned.lowercased()
        if lower == "zh-cn" || lower == "zh-hans" || lower == "zh" { return "zh" }
        if lower == "zh-hant" || lower == "zh-tw" || lower == "zh-hk" || lower == "zh-mo" { return "zh-Hant" }
        if lower == "pt-br" || lower == "pt" { return "pt-BR" }
        if lower == "iw" || lower.hasPrefix("iw-") { return "he" }
        if allowedCodes.contains(cleaned) { return cleaned }
        return allowedCodes.contains(lower) ? lower : ""
    }
}

public nonisolated enum ExternalPushBadgeTone: String, Equatable, Hashable, Sendable {
    case env, e2ee, recall, signed, web
}

public nonisolated struct ExternalPushBadge: Identifiable, Equatable, Hashable, Sendable {
    public let id: String
    public let text: String
    public let tone: ExternalPushBadgeTone
}

// MARK: - Gateway Masked Channel Model

/// 精确映射网关 `MaskedPushChannel`（所有密钥永不下发，仅含脱敏摘要与布尔状态）。
public nonisolated struct ExternalPushChannel: Identifiable, Codable, Equatable, Sendable {
    public let id: String
    public let type: String
    public let name: String
    public var enabled: Bool
    public let source: String
    public let lang: String
    public let events: [String]
    public let urlMasked: String
    public let hasURL: Bool
    public let hasSecret: Bool
    public let hasBotToken: Bool
    public let chatID: String
    public let hasEncryptionKey: Bool
    public let group: String
    public let iconURL: String
    public let autoRecall: Bool
    public let clickMode: String
    public let webBaseURL: String

    enum CodingKeys: String, CodingKey {
        case id, type, name, enabled, source, lang, events, group
        case urlMasked = "url_masked"
        case hasURL = "has_url"
        case hasSecret = "has_secret"
        case hasBotToken = "has_bot_token"
        case chatID = "chat_id"
        case hasEncryptionKey = "has_encryption_key"
        case iconURL = "icon_url"
        case autoRecall = "auto_recall"
        case clickMode = "click_mode"
        case webBaseURL = "web_base_url"
    }

    public init(
        id: String, type: String, name: String, enabled: Bool = true, source: String = "store",
        lang: String = "", events: [String] = [], urlMasked: String = "",
        hasURL: Bool = false, hasSecret: Bool = false, hasBotToken: Bool = false,
        chatID: String = "", hasEncryptionKey: Bool = false, group: String = "",
        iconURL: String = "", autoRecall: Bool = true, clickMode: String = "auto", webBaseURL: String = ""
    ) {
        self.id = id; self.type = type; self.name = name; self.enabled = enabled; self.source = source
        self.lang = lang; self.events = events; self.urlMasked = urlMasked
        self.hasURL = hasURL; self.hasSecret = hasSecret; self.hasBotToken = hasBotToken
        self.chatID = chatID; self.hasEncryptionKey = hasEncryptionKey; self.group = group
        self.iconURL = iconURL; self.autoRecall = autoRecall; self.clickMode = clickMode; self.webBaseURL = webBaseURL
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decodeIfPresent(String.self, forKey: .id) ?? ""
        type = try c.decodeIfPresent(String.self, forKey: .type) ?? "bark"
        name = try c.decodeIfPresent(String.self, forKey: .name) ?? ""
        enabled = try c.decodeIfPresent(Bool.self, forKey: .enabled) ?? true
        source = try c.decodeIfPresent(String.self, forKey: .source) ?? "store"
        lang = try c.decodeIfPresent(String.self, forKey: .lang) ?? ""
        events = try c.decodeIfPresent([String].self, forKey: .events) ?? []
        urlMasked = try c.decodeIfPresent(String.self, forKey: .urlMasked) ?? ""
        hasURL = try c.decodeIfPresent(Bool.self, forKey: .hasURL) ?? false
        hasSecret = try c.decodeIfPresent(Bool.self, forKey: .hasSecret) ?? false
        hasBotToken = try c.decodeIfPresent(Bool.self, forKey: .hasBotToken) ?? false
        chatID = try c.decodeIfPresent(String.self, forKey: .chatID) ?? ""
        hasEncryptionKey = try c.decodeIfPresent(Bool.self, forKey: .hasEncryptionKey) ?? false
        group = try c.decodeIfPresent(String.self, forKey: .group) ?? ""
        iconURL = try c.decodeIfPresent(String.self, forKey: .iconURL) ?? ""
        autoRecall = try c.decodeIfPresent(Bool.self, forKey: .autoRecall) ?? true
        clickMode = try c.decodeIfPresent(String.self, forKey: .clickMode) ?? "auto"
        webBaseURL = try c.decodeIfPresent(String.self, forKey: .webBaseURL) ?? ""
    }

    public var channelType: ExternalPushChannelType { ExternalPushChannelType.normalized(type) }
    public var isEnvReadOnly: Bool { source.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() == "env" }
    public var resolvedClickMode: ExternalPushClickMode { ExternalPushClickMode.normalized(clickMode) }

    public var displayName: String {
        let trimmed = name.trimmingCharacters(in: .whitespacesAndNewlines)
        return trimmed.isEmpty ? channelType.displayName : trimmed
    }

    public var badges: [ExternalPushBadge] {
        var out: [ExternalPushBadge] = []
        if isEnvReadOnly {
            out.append(ExternalPushBadge(id: "env", text: String(localized: "环境变量"), tone: .env))
        }
        if channelType == .bark {
            if hasEncryptionKey { out.append(ExternalPushBadge(id: "e2ee", text: "E2EE", tone: .e2ee)) }
            if autoRecall { out.append(ExternalPushBadge(id: "recall", text: String(localized: "自动撤回"), tone: .recall)) }
        } else if channelType.usesSigningSecret && hasSecret {
            out.append(ExternalPushBadge(id: "signed", text: String(localized: "已加签"), tone: .signed))
        }
        if !webBaseURL.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || (channelType == .bark && resolvedClickMode == .web) {
            out.append(ExternalPushBadge(id: "web", text: String(localized: "Web 跳转"), tone: .web))
        }
        return out
    }

    public var summaryLine: String {
        var parts: [String] = []
        if channelType == .telegram {
            let trimmedChat = chatID.trimmingCharacters(in: .whitespacesAndNewlines)
            parts.append(trimmedChat.isEmpty ? "Telegram" : "chat: \(trimmedChat)")
        } else {
            let masked = urlMasked.trimmingCharacters(in: .whitespacesAndNewlines)
            if !masked.isEmpty {
                parts.append(masked.lowercased().hasPrefix("https://") ? String(masked.dropFirst(8)) : masked)
            }
        }
        let selected = ExternalPushValidator.normalizeSelectedEvents(events)
        if events.isEmpty || selected.count == ExternalPushEventKey.allCases.count {
            parts.append(String(localized: "全部事件"))
        } else {
            parts.append(selected.map(\.displayName).joined(separator: " · "))
        }
        return parts.filter { !$0.isEmpty }.joined(separator: " · ")
    }

    public func withEnabled(_ newEnabled: Bool) -> ExternalPushChannel {
        var copy = self
        copy.enabled = newEnabled
        return copy
    }

    /// 演示模式内置夹具（按语种分区：简体中文展示国内 3 渠道，其余 13 语种展示 Telegram / Discord / Slack 国际 3 渠道）。
    public static func demoFixtures() -> [ExternalPushChannel] {
        if ExternalPushChannelType.isSimplifiedChineseLocale {
            return [
                ExternalPushChannel(
                    id: "demo-bark-1", type: "bark", name: "Bark 备用机",
                    urlMasked: "https://api.day.app/a9k2***f1x8", hasURL: true,
                    hasEncryptionKey: true, group: "Antigravity", autoRecall: true
                ),
                ExternalPushChannel(
                    id: "demo-feishu-1", type: "feishu", name: "飞书项目群",
                    events: ["action", "proceed", "complete", "stall"],
                    urlMasked: "https://open.feishu.cn/open-apis/bot/v2/hook/8d2a***91c4",
                    hasURL: true, hasSecret: true, autoRecall: false, webBaseURL: "https://mgy.example.com"
                ),
                ExternalPushChannel(
                    id: "demo-env-dingtalk-1", type: "dingtalk", name: "运维钉钉群",
                    source: "env", urlMasked: "https://oapi.dingtalk.com/robot/send?access_token=***",
                    hasURL: true, hasSecret: true, autoRecall: false
                ),
            ]
        }
        return [
            ExternalPushChannel(
                id: "demo-telegram-1", type: "telegram", name: String(localized: "Telegram 通知"),
                hasBotToken: true, chatID: "-1001928374650", autoRecall: false
            ),
            ExternalPushChannel(
                id: "demo-discord-1", type: "discord", name: String(localized: "Discord 开发频道"),
                events: ["action", "proceed", "complete", "stall"],
                urlMasked: "https://discord.com/api/webhooks/1294***8812/***",
                hasURL: true, autoRecall: false, webBaseURL: "https://mgy.example.com"
            ),
            ExternalPushChannel(
                id: "demo-env-slack-1", type: "slack", name: String(localized: "Slack 值班频道"),
                source: "env", urlMasked: "https://hooks.slack.com/services/T04A***/B07K***/***",
                hasURL: true, autoRecall: false
            ),
        ]
    }
}

// MARK: - Validators & Payload Helpers

public nonisolated enum ExternalPushValidator {
    private static let bareBarkKeyForbidden = CharacterSet.whitespacesAndNewlines
        .union(CharacterSet(charactersIn: "/?#:"))
    private static let telegramTokenForbidden = CharacterSet.whitespacesAndNewlines
        .union(CharacterSet(charactersIn: "/?#"))

    /// 校验标准 `http://` 或 `https://` 地址（拒绝内嵌 userinfo 与非法空白）。
    public static func isValidHttpURL(_ raw: String) -> Bool {
        let s = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !s.isEmpty, s.rangeOfCharacter(from: .whitespacesAndNewlines) == nil,
              let comps = URLComponents(string: s),
              let scheme = comps.scheme?.lowercased(), (scheme == "http" || scheme == "https"),
              let host = comps.host, !host.isEmpty,
              comps.user == nil, comps.password == nil else {
            return false
        }
        return true
    }

    /// 1:1 复刻后端 `parseBarkEndpoints` 与 Web `isValidBarkTarget`：
    /// 支持裸设备 Key、逗号分隔多裸 Key、单个完整 URL、逗号分隔多完整 URL。
    public static func isValidBarkTarget(_ raw: String) -> Bool {
        let s = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !s.isEmpty else { return false }
        if !s.contains("://") {
            let parts = s.split(separator: ",").map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }.filter { !$0.isEmpty }
            return !parts.isEmpty && parts.allSatisfy { $0.rangeOfCharacter(from: bareBarkKeyForbidden) == nil }
        }
        if s.contains(",") {
            let parts = s.split(separator: ",").map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }.filter { !$0.isEmpty }
            if parts.count > 1 && parts[1].contains("://") {
                return parts.allSatisfy { isValidHttpURL($0) }
            }
        }
        return isValidHttpURL(s)
    }

    public static func isValidTelegramBotToken(_ raw: String) -> Bool {
        let s = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        return !s.isEmpty && s.rangeOfCharacter(from: telegramTokenForbidden) == nil
    }

    /// 后端空数组表示全部 6 类事件；编辑器展示时还原为全选 6 项。
    public static func normalizeSelectedEvents(_ raw: [String]) -> [ExternalPushEventKey] {
        guard !raw.isEmpty else { return ExternalPushEventKey.allCases }
        let set = Set(raw.compactMap { ExternalPushEventKey(rawValue: $0.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()) })
        return set.isEmpty ? ExternalPushEventKey.allCases : ExternalPushEventKey.allCases.filter { set.contains($0) }
    }

    /// 切换单个事件芯片，保底至少保留 1 项避免静默订阅空集。
    public static func toggleEventSelection(
        current: [ExternalPushEventKey],
        toggling key: ExternalPushEventKey
    ) -> [ExternalPushEventKey] {
        var set = Set(current.isEmpty ? ExternalPushEventKey.allCases : current)
        if set.contains(key) {
            if set.count > 1 { set.remove(key) }
        } else {
            set.insert(key)
        }
        return ExternalPushEventKey.allCases.filter { set.contains($0) }
    }

    /// 提交给网关时：全选 6 项归一化为空数组 `[]`。
    public static func eventsPayload(from selected: [ExternalPushEventKey]) -> [String] {
        let normalized = ExternalPushEventKey.allCases.filter { selected.contains($0) }
        return (normalized.isEmpty || normalized.count == ExternalPushEventKey.allCases.count) ? [] : normalized.map(\.rawValue)
    }

    /// 仅开关渠道时的最小请求体，命中后端 `isToggleOnlyInput` 快速分支。
    public static func buildTogglePayload(enabled: Bool) -> [String: Bool] {
        ["enabled": enabled]
    }

    /// 演示模式下对用户输入的 URL 生成脱敏摘要。
    public static func maskURLForDisplay(type: ExternalPushChannelType, rawURL: String) -> String {
        let trimmed = rawURL.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return "" }
        if type == .bark && !trimmed.contains("://") {
            let parts = trimmed.split(separator: ",").map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }.filter { !$0.isEmpty }
            guard let first = parts.first else { return "" }
            let base = "https://api.day.app/\(maskSegment(first))"
            return parts.count > 1 ? "\(base) (+\(parts.count - 1))" : base
        }
        guard let comps = URLComponents(string: trimmed), let host = comps.host, !host.isEmpty else {
            return maskSegment(trimmed)
        }
        var out = "\((comps.scheme ?? "https").lowercased())://\(host)"
        let pathTrimmed = comps.path.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        if !pathTrimmed.isEmpty {
            var segs = pathTrimmed.split(separator: "/").map(String.init)
            if let last = segs.last, last != "send", last != "push" {
                segs[segs.count - 1] = maskSegment(last)
            }
            out += "/" + segs.joined(separator: "/")
        }
        if let queryItems = comps.queryItems, !queryItems.isEmpty {
            out += "?" + queryItems.map { "\($0.name)=***" }.joined(separator: "&")
        }
        return out
    }

    private static func maskSegment(_ seg: String) -> String {
        let chars = Array(seg.trimmingCharacters(in: .whitespacesAndNewlines))
        return chars.count <= 12 ? "***" : String(chars.prefix(4)) + "***" + String(chars.suffix(4))
    }
}

// MARK: - Form Draft State Machine

public nonisolated struct ExternalPushChannelDraft: Equatable, Sendable {
    public let existingChannel: ExternalPushChannel?
    public var type: ExternalPushChannelType = ExternalPushChannelType.defaultType()
    public var name: String = ""
    public var enabled: Bool = true
    public var lang: String = ""
    public var selectedEvents: [ExternalPushEventKey] = ExternalPushEventKey.allCases
    public var url: String = ""
    public var secret: String = ""
    public var clearSecret: Bool = false
    public var botToken: String = ""
    public var clearBotToken: Bool = false
    public var chatID: String = ""
    public var encryptionKey: String = ""
    public var clearEncryptionKey: Bool = false
    public var group: String = "Antigravity"
    public var iconURL: String = ""
    public var autoRecall: Bool = true
    public var clickMode: ExternalPushClickMode = .auto
    public var webBaseURL: String = ""

    public init(
        existingChannel: ExternalPushChannel? = nil,
        defaultType: ExternalPushChannelType = ExternalPushChannelType.defaultType()
    ) {
        self.existingChannel = existingChannel
        if let ch = existingChannel {
            type = ch.channelType
            name = ch.name
            enabled = ch.enabled
            lang = ExternalPushLanguageOption.normalizeCode(ch.lang)
            selectedEvents = ExternalPushValidator.normalizeSelectedEvents(ch.events)
            chatID = ch.chatID
            group = ch.group
            iconURL = ch.iconURL
            autoRecall = ch.autoRecall
            clickMode = ch.resolvedClickMode
            webBaseURL = ch.webBaseURL
        } else {
            type = defaultType
            group = defaultType == .bark ? "Antigravity" : ""
        }
    }

    public var isEditing: Bool { existingChannel != nil }
    public var isEnvReadOnly: Bool { existingChannel?.isEnvReadOnly == true }
    public var isSameTypeEdit: Bool { existingChannel.map { !$0.id.isEmpty && $0.channelType == type } ?? false }
    public var hasStoredURL: Bool { isSameTypeEdit && existingChannel?.hasURL == true }
    public var hasStoredSecret: Bool { isSameTypeEdit && existingChannel?.hasSecret == true }
    public var hasStoredBotToken: Bool { isSameTypeEdit && existingChannel?.hasBotToken == true }
    public var hasStoredEncryptionKey: Bool { isSameTypeEdit && existingChannel?.hasEncryptionKey == true }

    /// 同类型编辑态中用户填写了新推送地址（对齐后端 `dfd4f295` 换址清密安全策略）。
    public var isURLModified: Bool {
        isSameTypeEdit && type != .telegram && !url.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    /// 换址时存在已存密钥且用户尚未重填/显式清除时弹出橙色提醒。
    public var shouldShowURLChangedSecretWarning: Bool {
        guard isURLModified else { return false }
        if type == .bark {
            return hasStoredEncryptionKey && encryptionKey.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty && !clearEncryptionKey
        }
        return type.usesSigningSecret && hasStoredSecret && secret.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty && !clearSecret
    }

    /// 跨类型切换时强制清空 URL 与所有凭据草稿，杜绝跨服务商泄漏旧凭据。
    public mutating func switchType(to newType: ExternalPushChannelType) {
        guard newType != type, !isEnvReadOnly else { return }
        type = newType
        url = ""
        secret = ""
        clearSecret = false
        botToken = ""
        clearBotToken = false
        chatID = ""
        encryptionKey = ""
        clearEncryptionKey = false
        if newType == .bark && group.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            group = "Antigravity"
        }
    }

    public mutating func toggleEvent(_ key: ExternalPushEventKey) {
        guard !isEnvReadOnly else { return }
        selectedEvents = ExternalPushValidator.toggleEventSelection(current: selectedEvents, toggling: key)
    }

    /// 客户端基础校验，通过返回 `nil`，失败返回本地化提示文案。
    public func validate() -> String? {
        if name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            return String(localized: "请填写渠道名称")
        }
        if type == .telegram {
            let trimmedChat = chatID.trimmingCharacters(in: .whitespacesAndNewlines)
            let trimmedToken = botToken.trimmingCharacters(in: .whitespacesAndNewlines)
            let hasToken = hasStoredBotToken && !clearBotToken
            if trimmedChat.isEmpty || (trimmedToken.isEmpty && !hasToken) {
                return String(localized: "请填写 Bot Token 与 Chat ID")
            }
            if !trimmedToken.isEmpty && !ExternalPushValidator.isValidTelegramBotToken(trimmedToken) {
                return String(localized: "请填写 Bot Token 与 Chat ID")
            }
        } else {
            let trimmedURL = url.trimmingCharacters(in: .whitespacesAndNewlines)
            let valid = (type == .bark) ? ExternalPushValidator.isValidBarkTarget(trimmedURL) : ExternalPushValidator.isValidHttpURL(trimmedURL)
            if (trimmedURL.isEmpty && !hasStoredURL) || (!trimmedURL.isEmpty && !valid) {
                return String(localized: "请填写有效的推送地址")
            }
        }
        let trimmedWebBase = webBaseURL.trimmingCharacters(in: .whitespacesAndNewlines)
        if !trimmedWebBase.isEmpty && !ExternalPushValidator.isValidHttpURL(trimmedWebBase) {
            return String(localized: "请填写有效的推送地址")
        }
        if type == .bark {
            let trimmedEncKey = encryptionKey.trimmingCharacters(in: .whitespacesAndNewlines)
            if !trimmedEncKey.isEmpty && trimmedEncKey.utf8.count != 32 {
                return String(localized: "Bark 加密密钥须为 32 字节（AES-256-GCM）")
            }
            let trimmedIcon = iconURL.trimmingCharacters(in: .whitespacesAndNewlines)
            if !trimmedIcon.isEmpty && !ExternalPushValidator.isValidHttpURL(trimmedIcon) {
                return String(localized: "请填写有效的推送地址")
            }
        }
        return nil
    }

    /// 构造与网关 `PushChannelInput` 1:1 对应的 JSON 字典。
    public func buildRequestDictionary(includeID: Bool) -> [String: Any] {
        var payload: [String: Any] = [
            "type": type.rawValue,
            "name": name.trimmingCharacters(in: .whitespacesAndNewlines),
            "enabled": enabled,
            "lang": ExternalPushLanguageOption.normalizeCode(lang),
            "events": ExternalPushValidator.eventsPayload(from: selectedEvents),
            "web_base_url": webBaseURL.trimmingCharacters(in: .whitespacesAndNewlines),
        ]
        if includeID, let id = existingChannel?.id, !id.isEmpty { payload["id"] = id }
        switch type {
        case .bark:
            let trimmedURL = url.trimmingCharacters(in: .whitespacesAndNewlines)
            if !trimmedURL.isEmpty { payload["url"] = trimmedURL }
            applySecret(&payload, valueKey: "encryption_key", clearKey: "clear_encryption_key", rawValue: encryptionKey, clearFlag: clearEncryptionKey)
            payload["group"] = group.trimmingCharacters(in: .whitespacesAndNewlines)
            payload["icon_url"] = iconURL.trimmingCharacters(in: .whitespacesAndNewlines)
            payload["auto_recall"] = autoRecall
            payload["click_mode"] = clickMode.rawValue
        case .telegram:
            payload["chat_id"] = chatID.trimmingCharacters(in: .whitespacesAndNewlines)
            applySecret(&payload, valueKey: "bot_token", clearKey: "clear_bot_token", rawValue: botToken, clearFlag: clearBotToken)
        case .feishu, .dingtalk, .webhook:
            let trimmedURL = url.trimmingCharacters(in: .whitespacesAndNewlines)
            if !trimmedURL.isEmpty { payload["url"] = trimmedURL }
            applySecret(&payload, valueKey: "secret", clearKey: "clear_secret", rawValue: secret, clearFlag: clearSecret)
        case .discord, .slack:
            let trimmedURL = url.trimmingCharacters(in: .whitespacesAndNewlines)
            if !trimmedURL.isEmpty { payload["url"] = trimmedURL }
        }
        return payload
    }

    private func applySecret(
        _ payload: inout [String: Any],
        valueKey: String,
        clearKey: String,
        rawValue: String,
        clearFlag: Bool
    ) {
        let trimmed = rawValue.trimmingCharacters(in: .whitespacesAndNewlines)
        if !trimmed.isEmpty {
            payload[valueKey] = trimmed
            payload[clearKey] = false
        } else if clearFlag {
            payload[clearKey] = true
        }
    }
}
