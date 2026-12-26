import CryptoKit
import Foundation
import Observation

public enum AIAssistEngineMode: String, CaseIterable, Codable, Equatable, Sendable {
    case openai = "openai"
    case gemini = "gemini"
    case anthropic = "anthropic"
    case builtin = "builtin"
    case bingTranslate = "bing_translate"
    case googleTranslate = "google_translate"
    case deepl = "deepl"
    case deeplx = "deeplx"
    case libretranslate = "libretranslate"
    case youdao = "youdao"
    case openaiMT = "openai_mt"

    /// Primary AI Assist engines (excludes translation-only machine engines).
    public static let primaryCases: [AIAssistEngineMode] = [.openai, .gemini, .anthropic, .builtin]

    public var isTranslationOnly: Bool {
        switch self {
        case .bingTranslate, .googleTranslate, .deepl, .deeplx, .libretranslate, .youdao, .openaiMT:
            return true
        case .openai, .gemini, .anthropic, .builtin:
            return false
        }
    }

    public var isFreeMachine: Bool {
        self == .bingTranslate || self == .googleTranslate
    }

    public static func from(_ raw: String?) -> AIAssistEngineMode {
        switch (raw ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
        case "builtin":
            return .builtin
        case "gemini", "google":
            return .gemini
        case "openai", "openai-compatible", "compatible":
            return .openai
        case "anthropic", "claude":
            return .anthropic
        case "bing_translate":
            return .bingTranslate
        case "google_translate":
            return .googleTranslate
        case "deepl":
            return .deepl
        case "deeplx":
            return .deeplx
        case "libretranslate":
            return .libretranslate
        case "youdao", "youdao_translate":
            return .youdao
        case "openai_mt", "openai-mt":
            return .openaiMT
        default:
            return .openai
        }
    }

    public var displayTitle: String {
        switch self {
        case .builtin:
            return String(localized: "Antigravity 内置")
        case .gemini:
            return String(localized: "Gemini 官方 API")
        case .openai:
            return String(localized: "OpenAI 兼容接口")
        case .anthropic:
            return String(localized: "Anthropic Claude API")
        case .bingTranslate:
            return "Bing Translate"
        case .googleTranslate:
            return "Google Translate"
        case .deepl:
            return "DeepL"
        case .deeplx:
            return "DeepLX"
        case .libretranslate:
            return "LibreTranslate"
        case .youdao:
            return String(localized: "有道智云")
        case .openaiMT:
            return String(localized: "OpenAI 兼容翻译模型")
        }
    }

    public var defaultBaseURLPlaceholder: String {
        switch self {
        case .builtin, .bingTranslate, .googleTranslate, .deeplx, .openaiMT:
            return ""
        case .gemini:
            return "https://generativelanguage.googleapis.com"
        case .openai:
            return "https://api.openai.com/v1"
        case .anthropic:
            return "https://api.anthropic.com"
        case .deepl:
            return "https://api.deepl.com"
        case .libretranslate:
            return "https://libretranslate.com"
        case .youdao:
            return "https://openapi.youdao.com"
        }
    }

    public var defaultModelPlaceholder: String {
        switch self {
        case .builtin:
            return "gemini-3.5-flash-lite"
        case .gemini:
            return "gemini-flash-lite-latest"
        case .openai:
            return "gpt-6-luna"
        case .anthropic:
            return "claude-haiku-5-5"
        case .bingTranslate, .googleTranslate, .deepl, .deeplx, .libretranslate, .youdao, .openaiMT:
            return ""
        }
    }
}

public enum AIAssistChannelTarget: String, CaseIterable, Equatable, Sendable {
    case assist = "assist"
    case translation = "translate"
}

public struct AIAssistPrefsPayload: Codable, Equatable, Sendable {
    public var titleTranslateEnabled: Bool
    public var titleTranslateLang: String?
    public var titleTranslateLangName: String?
    public var chapterTitleTranslateEnabled: Bool
    public var stepPlanTranslateEnabled: Bool
    public var focusTranslateEnabled: Bool
    public var stepDetailTranslateEnabled: Bool
    public var swarmTranslateEnabled: Bool
    public var voiceSummaryTranslateEnabled: Bool
    public var nextPromptEnabled: Bool
    public var postCompactRehydrateEnabled: Bool
    public var postCompactRehydrateScope: String?
    public var postCompactRehydratePaths: [String]?
    public var autoCompactMode: String?
    public var autoCompactThresholdPercent: Int?
    public var autoCompactThresholdTokens: Int64?
    public var autoCompactSettleSec: Int?
    public var autoCompactIdleEnabled: Bool?
    public var autoCompactIdleMinutes: Int?
    public var autoCompactIdleMinTokens: Int64?
    public var engineMode: String?
    public var customBaseUrl: String?
    public var customModel: String?
    public var translateEngineMode: String?
    public var translateCustomBaseUrl: String?
    public var translateCustomModel: String?
    public var translationProtocol: String?
    public var nextPromptEngineMode: String?
    public var nextPromptCustomBaseUrl: String?
    public var nextPromptCustomModel: String?
    public var dictationEngineMode: String?
    public var dictationBaseUrl: String?
    public var dictationModel: String?
    public var dictationLanguage: String?
    public var dictationPrompt: String?
    public var dictationRefineEnabled: Bool?
    public var dictationRefineEngineMode: String?
    public var dictationRefineBaseUrl: String?
    public var dictationRefineModel: String?
    public var dictationTrailingPunctuation: Bool

    public static let defaultValue = AIAssistPrefsPayload(
        titleTranslateEnabled: false,
        titleTranslateLang: nil,
        titleTranslateLangName: nil,
        chapterTitleTranslateEnabled: false,
        stepPlanTranslateEnabled: false,
        focusTranslateEnabled: false,
        stepDetailTranslateEnabled: false,
        swarmTranslateEnabled: false,
        voiceSummaryTranslateEnabled: false,
        nextPromptEnabled: false,
        postCompactRehydrateEnabled: false,
        postCompactRehydrateScope: nil,
        postCompactRehydratePaths: nil,
        autoCompactMode: "off",
        autoCompactThresholdPercent: 75,
        autoCompactThresholdTokens: 200000,
        autoCompactSettleSec: 90,
        autoCompactIdleEnabled: false,
        autoCompactIdleMinutes: 15,
        autoCompactIdleMinTokens: 120000,
        engineMode: nil,
        customBaseUrl: nil,
        customModel: nil,
        translateEngineMode: nil,
        translateCustomBaseUrl: nil,
        translateCustomModel: nil,
        translationProtocol: nil,
        nextPromptEngineMode: nil,
        nextPromptCustomBaseUrl: nil,
        nextPromptCustomModel: nil,
        dictationEngineMode: nil,
        dictationBaseUrl: nil,
        dictationModel: nil,
        dictationLanguage: nil,
        dictationPrompt: nil,
        dictationRefineEnabled: false,
        dictationRefineEngineMode: nil,
        dictationRefineBaseUrl: nil,
        dictationRefineModel: nil,
        dictationTrailingPunctuation: false
    )

    public init(
        titleTranslateEnabled: Bool = false,
        titleTranslateLang: String? = nil,
        titleTranslateLangName: String? = nil,
        chapterTitleTranslateEnabled: Bool = false,
        stepPlanTranslateEnabled: Bool = false,
        focusTranslateEnabled: Bool = false,
        stepDetailTranslateEnabled: Bool = false,
        swarmTranslateEnabled: Bool = false,
        voiceSummaryTranslateEnabled: Bool = false,
        nextPromptEnabled: Bool = false,
        postCompactRehydrateEnabled: Bool = false,
        postCompactRehydrateScope: String? = nil,
        postCompactRehydratePaths: [String]? = nil,
        autoCompactMode: String? = "off",
        autoCompactThresholdPercent: Int? = 75,
        autoCompactThresholdTokens: Int64? = 200000,
        autoCompactSettleSec: Int? = 90,
        autoCompactIdleEnabled: Bool? = false,
        autoCompactIdleMinutes: Int? = 15,
        autoCompactIdleMinTokens: Int64? = 120000,
        engineMode: String? = nil,
        customBaseUrl: String? = nil,
        customModel: String? = nil,
        translateEngineMode: String? = nil,
        translateCustomBaseUrl: String? = nil,
        translateCustomModel: String? = nil,
        translationProtocol: String? = nil,
        nextPromptEngineMode: String? = nil,
        nextPromptCustomBaseUrl: String? = nil,
        nextPromptCustomModel: String? = nil,
        dictationEngineMode: String? = nil,
        dictationBaseUrl: String? = nil,
        dictationModel: String? = nil,
        dictationLanguage: String? = nil,
        dictationPrompt: String? = nil,
        dictationRefineEnabled: Bool? = false,
        dictationRefineEngineMode: String? = nil,
        dictationRefineBaseUrl: String? = nil,
        dictationRefineModel: String? = nil,
        dictationTrailingPunctuation: Bool = false
    ) {
        self.titleTranslateEnabled = titleTranslateEnabled
        self.titleTranslateLang = titleTranslateLang
        self.titleTranslateLangName = titleTranslateLangName
        self.chapterTitleTranslateEnabled = chapterTitleTranslateEnabled
        self.stepPlanTranslateEnabled = stepPlanTranslateEnabled
        self.focusTranslateEnabled = focusTranslateEnabled
        self.stepDetailTranslateEnabled = stepDetailTranslateEnabled
        self.swarmTranslateEnabled = swarmTranslateEnabled
        self.voiceSummaryTranslateEnabled = voiceSummaryTranslateEnabled
        self.nextPromptEnabled = nextPromptEnabled
        self.postCompactRehydrateEnabled = postCompactRehydrateEnabled
        self.postCompactRehydrateScope = postCompactRehydrateScope
        self.postCompactRehydratePaths = postCompactRehydratePaths
        self.autoCompactMode = autoCompactMode
        self.autoCompactThresholdPercent = autoCompactThresholdPercent
        self.autoCompactThresholdTokens = autoCompactThresholdTokens
        self.autoCompactSettleSec = autoCompactSettleSec
        self.autoCompactIdleEnabled = autoCompactIdleEnabled
        self.autoCompactIdleMinutes = autoCompactIdleMinutes
        self.autoCompactIdleMinTokens = autoCompactIdleMinTokens
        self.engineMode = engineMode
        self.customBaseUrl = customBaseUrl
        self.customModel = customModel
        self.translateEngineMode = translateEngineMode
        self.translateCustomBaseUrl = translateCustomBaseUrl
        self.translateCustomModel = translateCustomModel
        self.translationProtocol = translationProtocol
        self.nextPromptEngineMode = nextPromptEngineMode
        self.nextPromptCustomBaseUrl = nextPromptCustomBaseUrl
        self.nextPromptCustomModel = nextPromptCustomModel
        self.dictationEngineMode = dictationEngineMode
        self.dictationBaseUrl = dictationBaseUrl
        self.dictationModel = dictationModel
        self.dictationLanguage = dictationLanguage
        self.dictationPrompt = dictationPrompt
        self.dictationRefineEnabled = dictationRefineEnabled
        self.dictationRefineEngineMode = dictationRefineEngineMode
        self.dictationRefineBaseUrl = dictationRefineBaseUrl
        self.dictationRefineModel = dictationRefineModel
        self.dictationTrailingPunctuation = dictationTrailingPunctuation
    }

    enum CodingKeys: String, CodingKey {
        case titleTranslateEnabled, titleTranslateLang, titleTranslateLangName
        case chapterTitleTranslateEnabled
        case stepPlanTranslateEnabled, focusTranslateEnabled, stepDetailTranslateEnabled, swarmTranslateEnabled, voiceSummaryTranslateEnabled
        case nextPromptEnabled, postCompactRehydrateEnabled
        case postCompactRehydrateScope, postCompactRehydratePaths
        case autoCompactMode, autoCompactThresholdPercent, autoCompactThresholdTokens
        case autoCompactSettleSec, autoCompactIdleEnabled, autoCompactIdleMinutes, autoCompactIdleMinTokens
        case engineMode, customBaseUrl, customModel
        case translateEngineMode, translateCustomBaseUrl, translateCustomModel, translationProtocol
        case nextPromptEngineMode, nextPromptCustomBaseUrl, nextPromptCustomModel
        case dictationEngineMode, dictationBaseUrl, dictationModel, dictationLanguage
        case dictationPrompt, dictationRefineEnabled, dictationRefineEngineMode, dictationRefineBaseUrl, dictationRefineModel
        case dictationTrailingPunctuation
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        self.titleTranslateEnabled = try c.decodeIfPresent(Bool.self, forKey: .titleTranslateEnabled) ?? false
        self.titleTranslateLang = try c.decodeIfPresent(String.self, forKey: .titleTranslateLang)
        self.titleTranslateLangName = try c.decodeIfPresent(String.self, forKey: .titleTranslateLangName)
        self.chapterTitleTranslateEnabled = try c.decodeIfPresent(Bool.self, forKey: .chapterTitleTranslateEnabled) ?? false
        self.stepPlanTranslateEnabled = try c.decodeIfPresent(Bool.self, forKey: .stepPlanTranslateEnabled) ?? false
        self.focusTranslateEnabled = try c.decodeIfPresent(Bool.self, forKey: .focusTranslateEnabled) ?? false
        self.stepDetailTranslateEnabled = try c.decodeIfPresent(Bool.self, forKey: .stepDetailTranslateEnabled) ?? false
        self.swarmTranslateEnabled = try c.decodeIfPresent(Bool.self, forKey: .swarmTranslateEnabled) ?? false
        self.voiceSummaryTranslateEnabled = try c.decodeIfPresent(Bool.self, forKey: .voiceSummaryTranslateEnabled) ?? false
        self.nextPromptEnabled = try c.decodeIfPresent(Bool.self, forKey: .nextPromptEnabled) ?? false
        self.postCompactRehydrateEnabled = try c.decodeIfPresent(Bool.self, forKey: .postCompactRehydrateEnabled) ?? false
        self.postCompactRehydrateScope = try c.decodeIfPresent(String.self, forKey: .postCompactRehydrateScope)
        self.postCompactRehydratePaths = try c.decodeIfPresent([String].self, forKey: .postCompactRehydratePaths)
        self.autoCompactMode = try c.decodeIfPresent(String.self, forKey: .autoCompactMode)
        self.autoCompactThresholdPercent = try c.decodeIfPresent(Int.self, forKey: .autoCompactThresholdPercent)
        self.autoCompactThresholdTokens = try c.decodeIfPresent(Int64.self, forKey: .autoCompactThresholdTokens)
        self.autoCompactSettleSec = try c.decodeIfPresent(Int.self, forKey: .autoCompactSettleSec)
        self.autoCompactIdleEnabled = try c.decodeIfPresent(Bool.self, forKey: .autoCompactIdleEnabled)
        self.autoCompactIdleMinutes = try c.decodeIfPresent(Int.self, forKey: .autoCompactIdleMinutes)
        self.autoCompactIdleMinTokens = try c.decodeIfPresent(Int64.self, forKey: .autoCompactIdleMinTokens)
        self.engineMode = try c.decodeIfPresent(String.self, forKey: .engineMode)
        self.customBaseUrl = try c.decodeIfPresent(String.self, forKey: .customBaseUrl)
        self.customModel = try c.decodeIfPresent(String.self, forKey: .customModel)
        self.translateEngineMode = try c.decodeIfPresent(String.self, forKey: .translateEngineMode)
        self.translateCustomBaseUrl = try c.decodeIfPresent(String.self, forKey: .translateCustomBaseUrl)
        self.translateCustomModel = try c.decodeIfPresent(String.self, forKey: .translateCustomModel)
        self.translationProtocol = try c.decodeIfPresent(String.self, forKey: .translationProtocol)
        self.nextPromptEngineMode = try c.decodeIfPresent(String.self, forKey: .nextPromptEngineMode)
        self.nextPromptCustomBaseUrl = try c.decodeIfPresent(String.self, forKey: .nextPromptCustomBaseUrl)
        self.nextPromptCustomModel = try c.decodeIfPresent(String.self, forKey: .nextPromptCustomModel)
        self.dictationEngineMode = try c.decodeIfPresent(String.self, forKey: .dictationEngineMode)
        self.dictationBaseUrl = try c.decodeIfPresent(String.self, forKey: .dictationBaseUrl)
        self.dictationModel = try c.decodeIfPresent(String.self, forKey: .dictationModel)
        self.dictationLanguage = try c.decodeIfPresent(String.self, forKey: .dictationLanguage)
        self.dictationPrompt = try c.decodeIfPresent(String.self, forKey: .dictationPrompt)
        self.dictationRefineEnabled = try c.decodeIfPresent(Bool.self, forKey: .dictationRefineEnabled) ?? false
        self.dictationRefineEngineMode = try c.decodeIfPresent(String.self, forKey: .dictationRefineEngineMode)
        self.dictationRefineBaseUrl = try c.decodeIfPresent(String.self, forKey: .dictationRefineBaseUrl)
        self.dictationRefineModel = try c.decodeIfPresent(String.self, forKey: .dictationRefineModel)
        self.dictationTrailingPunctuation = try c.decodeIfPresent(Bool.self, forKey: .dictationTrailingPunctuation) ?? false
    }

    public var isCustomDictationRefineMode: Bool {
        (dictationRefineEngineMode ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased() == "custom"
    }

    public var isCustomDictationMode: Bool {
        (dictationEngineMode ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased() == "openai_stt"
    }

    /// Unified "实时状态翻译" toggle combining live focus status + step plan checklist.
    public var liveStatusTranslateEnabled: Bool {
        focusTranslateEnabled || stepPlanTranslateEnabled
    }

    public var normalizedRehydrateScope: String {
        switch (postCompactRehydrateScope ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
        case "include": return "include"
        case "exclude": return "exclude"
        default: return "all"
        }
    }

    public var rehydrateScopePaths: [String] {
        postCompactRehydratePaths ?? []
    }

    public var normalizedAutoCompactMode: String {
        switch (autoCompactMode ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
        case "notify": return "notify"
        case "auto": return "auto"
        default: return "off"
        }
    }

    public var isAutoCompactActive: Bool {
        normalizedAutoCompactMode != "off"
    }

    public var autoCompactSummaryText: String {
        let mode = normalizedAutoCompactMode
        guard mode != "off" else { return String(localized: "已关闭") }
        let modeLabel = mode == "notify" ? String(localized: "仅推送提醒") : String(localized: "自动压缩")
        let pct = effectiveAutoCompactThresholdPercent
        let tok = effectiveAutoCompactThresholdTokens
        if tok > 0 {
            return "\(modeLabel) · \(pct)% / \(tok / 1000)K"
        }
        return "\(modeLabel) · \(pct)%"
    }

    public var effectiveAutoCompactThresholdPercent: Int {
        let v = autoCompactThresholdPercent ?? 75
        return v > 0 ? min(max(v, 50), 90) : 75
    }

    public var effectiveAutoCompactThresholdTokens: Int64 {
        guard let v = autoCompactThresholdTokens else { return 200000 }
        return v <= 0 ? 0 : min(max(v, 50000), 1_000_000)
    }

    public var effectiveAutoCompactSettleSec: Int {
        let v = autoCompactSettleSec ?? 90
        return v > 0 ? min(max(v, 60), 300) : 90
    }

    public var effectiveAutoCompactIdleEnabled: Bool {
        autoCompactIdleEnabled ?? false
    }

    public var effectiveAutoCompactIdleMinutes: Int {
        let v = autoCompactIdleMinutes ?? 15
        return v > 0 ? min(max(v, 10), 60) : 15
    }

    public var effectiveAutoCompactIdleMinTokens: Int64 {
        let v = autoCompactIdleMinTokens ?? 120000
        return v > 0 ? min(max(v, 50000), 500000) : 120000
    }

    public var resolvedEngineMode: AIAssistEngineMode {
        AIAssistEngineMode.from(engineMode)
    }

    /// True when Smart Translation has not overridden the engine (`""` / `"inherit"`), following the primary AI Assist engine.
    public var translateFollowsPrimary: Bool {
        let raw = (translateEngineMode ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        return raw.isEmpty || raw == "inherit"
    }

    public var resolvedTranslateEngineMode: AIAssistEngineMode {
        if translateFollowsPrimary {
            return resolvedEngineMode
        }
        return AIAssistEngineMode.from(translateEngineMode)
    }
}

public struct AIAssistEndpointPreset: Codable, Equatable, Identifiable, Sendable {
    public let id: String
    public let label: String
    public let baseUrl: String
    public let defaultModel: String
}

public struct AIAssistProviderSpec: Codable, Equatable, Identifiable, Sendable {
    public let id: String
    public let name: String
    public let defaultBaseUrl: String?
    public let defaultModel: String?
    public let keyPlaceholder: String?
    public let credentialFormat: String?
    public let recommendedModels: [String]?
    public let endpointPresets: [AIAssistEndpointPreset]?
    public let supportsModelFetch: Bool?
    public let requiresApiKey: Bool?
    public let category: String?
    public let translationOnly: Bool?
    public let usesModel: Bool?
    public let usesBaseUrl: Bool?
    public let acceptsApiKey: Bool?
    public let notice: String?

    public init(
        id: String,
        name: String,
        defaultBaseUrl: String?,
        defaultModel: String?,
        keyPlaceholder: String?,
        credentialFormat: String? = nil,
        recommendedModels: [String]?,
        endpointPresets: [AIAssistEndpointPreset]?,
        supportsModelFetch: Bool?,
        requiresApiKey: Bool?,
        category: String? = nil,
        translationOnly: Bool? = nil,
        usesModel: Bool? = nil,
        usesBaseUrl: Bool? = nil,
        acceptsApiKey: Bool? = nil,
        notice: String? = nil
    ) {
        self.id = id
        self.name = name
        self.defaultBaseUrl = defaultBaseUrl
        self.defaultModel = defaultModel
        self.keyPlaceholder = keyPlaceholder
        self.credentialFormat = credentialFormat
        self.recommendedModels = recommendedModels
        self.endpointPresets = endpointPresets
        self.supportsModelFetch = supportsModelFetch
        self.requiresApiKey = requiresApiKey
        self.category = category
        self.translationOnly = translationOnly
        self.usesModel = usesModel
        self.usesBaseUrl = usesBaseUrl
        self.acceptsApiKey = acceptsApiKey
        self.notice = notice
    }

    private var normalizedID: String {
        id.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
    }

    public var isTranslationOnly: Bool {
        if let translationOnly { return translationOnly }
        return AIAssistEngineMode.from(normalizedID).isTranslationOnly
    }

    public var effectiveCategory: String {
        let c = (category ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if !c.isEmpty { return c }
        switch normalizedID {
        case "bing_translate", "google_translate":
            return "machine_free"
        case "deepl", "deeplx", "libretranslate", "youdao", "youdao_translate":
            return "machine_api"
        case "openai_mt", "openai-mt":
            return "dedicated_mt"
        default:
            return isTranslationOnly ? "machine_api" : "llm"
        }
    }

    public var effectiveUsesModel: Bool {
        if let usesModel { return usesModel }
        return normalizedID != "builtin" && (!isTranslationOnly || normalizedID == "openai_mt" || normalizedID == "openai-mt")
    }

    public var effectiveUsesBaseUrl: Bool {
        if let usesBaseUrl { return usesBaseUrl }
        return normalizedID != "builtin" && !AIAssistEngineMode.from(normalizedID).isFreeMachine
    }

    public var effectiveAcceptsApiKey: Bool {
        if let acceptsApiKey { return acceptsApiKey }
        return normalizedID != "builtin" && !AIAssistEngineMode.from(normalizedID).isFreeMachine
    }

    public var effectiveRequiresApiKey: Bool {
        if let requiresApiKey { return requiresApiKey }
        return effectiveAcceptsApiKey && normalizedID != "deeplx" && normalizedID != "libretranslate" && normalizedID != "openai_mt" && normalizedID != "openai-mt"
    }

    public var usesKeyPairCredentials: Bool {
        let fmt = (credentialFormat ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        return fmt == "app_key_secret" || normalizedID == "youdao" || normalizedID == "youdao_translate"
    }
}

public struct AIAssistRemoteModelItem: Codable, Equatable, Identifiable, Sendable {
    public let id: String
    public let name: String?

    public var displayName: String {
        let trimmed = (name ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        return trimmed.isEmpty ? id : trimmed
    }
}

public struct AIAssistEngineProfile: Codable, Equatable, Sendable {
    public let baseUrl: String?
    public let model: String?
    public let protocolMode: String?

    enum CodingKeys: String, CodingKey {
        case baseUrl
        case model
        case protocolMode = "protocol"
    }

    public init(baseUrl: String? = nil, model: String? = nil, protocolMode: String? = nil) {
        self.baseUrl = baseUrl
        self.model = model
        self.protocolMode = protocolMode
    }

    public var hasAnyValue: Bool {
        let u = (baseUrl ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        let m = (model ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        let p = (protocolMode ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        return !u.isEmpty || !m.isEmpty || !p.isEmpty
    }
}

public struct AIAssistStatusPayload: Codable, Equatable, Sendable {
    public let engineSchemaVersion: Int?
    public let prefs: AIAssistPrefsPayload
    public let modelId: String?
    public let modelName: String?
    public let resolvedLang: String?
    public let resolvedLangName: String?
    public let available: Bool?
    public let rehydrateHookInstalled: Bool?
    public let hasCustomApiKey: Bool?
    public let maskedApiKey: String?
    public let savedKeySlots: [String: String]?
    public let providerProfiles: [String: AIAssistEngineProfile]?
    public let translateProviderProfiles: [String: AIAssistEngineProfile]?
    public let nextPromptProviderProfiles: [String: AIAssistEngineProfile]?
    public let slotProfiles: [String: AIAssistEngineProfile]?
    public let usingCustomEngine: Bool?
    public let providers: [AIAssistProviderSpec]?
    public let translateModelId: String?
    public let translateModelName: String?
    public let translateAvailable: Bool?
    public let translateHasCustomApiKey: Bool?
    public let translateMaskedApiKey: String?
    public let translateUsingCustomEngine: Bool?
    public let nextPromptModelId: String?
    public let nextPromptModelName: String?
    public let nextPromptAvailable: Bool?
    public let nextPromptHasCustomApiKey: Bool?
    public let nextPromptMaskedApiKey: String?
    public let nextPromptUsingCustomEngine: Bool?
    public let dictationUsingCustomEngine: Bool?
    public let dictationAvailable: Bool?
    public let dictationHasCustomApiKey: Bool?
    public let dictationMaskedApiKey: String?
    public let dictationDisplayName: String?
    public let dictationPresets: [AIAssistEndpointPreset]?
    public let dictationRefineAvailable: Bool?
    public let dictationRefineHasCustomApiKey: Bool?
    public let dictationRefineMaskedApiKey: String?
    public let dictationRefineDisplayName: String?
    public let dictationRefinePresets: [AIAssistEndpointPreset]?
    public let testOk: Bool?
    public let testMessage: String?
    public let testLatencyMs: Int64?
}

/// Resolves the device's true preferred OS/app language for adaptive Smart Translation UX:
/// - English (`en*`): Smart Translation module is hidden.
/// - Chinese (`zh-Hans` / `zh-Hant`), Japanese (`ja`), Turkish (`tr`), Vietnamese (`vi`), Korean (`ko`), Brazilian Portuguese (`pt-BR`), Russian (`ru`), Spanish (`es`), German (`de`), French (`fr`), Indonesian (`id`), Thai (`th`), Italian (`it`), Polish (`pl`), Arabic (`ar`), Ukrainian (`uk`), Hebrew (`he`) & Malay (`ms`): native localized menu.
/// - All other non-English languages (e.g. `nl`, `sv`): English menu dynamically naming the user's language.
public nonisolated struct DeviceTitleTargetLanguage: Equatable, Sendable {
    public enum Kind: Equatable, Sendable {
        case english
        case simplifiedChinese
        case traditionalChinese
        case japanese
        case turkish
        case vietnamese
        case korean
        case brazilianPortuguese
        case russian
        case spanish
        case german
        case french
        case indonesian
        case thai
        case italian
        case polish
        case arabic
        case ukrainian
        case hebrew
        case malay
        case otherNonEnglish
    }

    public let kind: Kind
    public let bcp47Tag: String
    public let englishDisplayName: String

    public var isEnglish: Bool { kind == .english }
    public var shouldShowSmartTranslation: Bool { !isEnglish }

    public static func current() -> DeviceTitleTargetLanguage {
        let raw = (Locale.preferredLanguages.first ?? Locale.current.identifier)
            .replacingOccurrences(of: "_", with: "-")
            .trimmingCharacters(in: .whitespacesAndNewlines)
        let lower = raw.lowercased()

        if lower == "en" || lower.hasPrefix("en-") {
            return DeviceTitleTargetLanguage(kind: .english, bcp47Tag: "en", englishDisplayName: "English")
        }
        if lower.hasPrefix("zh-hant") || lower.contains("-hant") || lower.hasPrefix("zh-tw") || lower.hasPrefix("zh-hk") || lower.hasPrefix("zh-mo") {
            return DeviceTitleTargetLanguage(kind: .traditionalChinese, bcp47Tag: "zh-Hant", englishDisplayName: "Traditional Chinese")
        }
        if lower == "zh" || lower.hasPrefix("zh-") {
            return DeviceTitleTargetLanguage(kind: .simplifiedChinese, bcp47Tag: "zh-Hans", englishDisplayName: "Simplified Chinese")
        }
        if lower == "ja" || lower.hasPrefix("ja-") {
            return DeviceTitleTargetLanguage(kind: .japanese, bcp47Tag: "ja", englishDisplayName: "Japanese")
        }
        if lower == "tr" || lower.hasPrefix("tr-") {
            return DeviceTitleTargetLanguage(kind: .turkish, bcp47Tag: "tr", englishDisplayName: "Turkish")
        }
        if lower == "vi" || lower.hasPrefix("vi-") {
            return DeviceTitleTargetLanguage(kind: .vietnamese, bcp47Tag: "vi", englishDisplayName: "Vietnamese")
        }
        if lower == "ko" || lower.hasPrefix("ko-") {
            return DeviceTitleTargetLanguage(kind: .korean, bcp47Tag: "ko", englishDisplayName: "Korean")
        }
        if lower == "pt" || lower.hasPrefix("pt-") {
            return DeviceTitleTargetLanguage(kind: .brazilianPortuguese, bcp47Tag: "pt-BR", englishDisplayName: "Brazilian Portuguese")
        }
        if lower == "ru" || lower.hasPrefix("ru-") {
            return DeviceTitleTargetLanguage(kind: .russian, bcp47Tag: "ru", englishDisplayName: "Russian")
        }
        if lower == "es" || lower.hasPrefix("es-") {
            return DeviceTitleTargetLanguage(kind: .spanish, bcp47Tag: "es", englishDisplayName: "Spanish")
        }
        if lower == "de" || lower.hasPrefix("de-") {
            return DeviceTitleTargetLanguage(kind: .german, bcp47Tag: "de", englishDisplayName: "German")
        }
        if lower == "fr" || lower.hasPrefix("fr-") {
            return DeviceTitleTargetLanguage(kind: .french, bcp47Tag: "fr", englishDisplayName: "French")
        }
        if lower == "id" || lower.hasPrefix("id-") || lower == "in" || lower.hasPrefix("in-") {
            return DeviceTitleTargetLanguage(kind: .indonesian, bcp47Tag: "id", englishDisplayName: "Indonesian")
        }
        if lower == "th" || lower.hasPrefix("th-") {
            return DeviceTitleTargetLanguage(kind: .thai, bcp47Tag: "th", englishDisplayName: "Thai")
        }
        if lower == "it" || lower.hasPrefix("it-") {
            return DeviceTitleTargetLanguage(kind: .italian, bcp47Tag: "it", englishDisplayName: "Italian")
        }
        if lower == "pl" || lower.hasPrefix("pl-") {
            return DeviceTitleTargetLanguage(kind: .polish, bcp47Tag: "pl", englishDisplayName: "Polish")
        }
        if lower == "ar" || lower.hasPrefix("ar-") {
            return DeviceTitleTargetLanguage(kind: .arabic, bcp47Tag: "ar", englishDisplayName: "Arabic")
        }
        if lower == "uk" || lower.hasPrefix("uk-") {
            return DeviceTitleTargetLanguage(kind: .ukrainian, bcp47Tag: "uk", englishDisplayName: "Ukrainian")
        }
        if lower == "he" || lower.hasPrefix("he-") || lower == "iw" || lower.hasPrefix("iw-") {
            return DeviceTitleTargetLanguage(kind: .hebrew, bcp47Tag: "he", englishDisplayName: "Hebrew")
        }
        if lower == "ms" || lower.hasPrefix("ms-") {
            return DeviceTitleTargetLanguage(kind: .malay, bcp47Tag: "ms", englishDisplayName: "Malay")
        }

        let baseCode = lower.split(separator: "-").first.map(String.init) ?? lower
        let englishLocale = Locale(identifier: "en")
        let displayName = englishLocale.localizedString(forLanguageCode: baseCode)
            ?? englishLocale.localizedString(forIdentifier: raw)
            ?? raw
        let cleaned = displayName.isEmpty ? raw : (displayName.prefix(1).uppercased() + displayName.dropFirst())
        return DeviceTitleTargetLanguage(kind: .otherNonEnglish, bcp47Tag: raw.isEmpty ? baseCode : raw, englishDisplayName: cleaned)
    }
}

/// Canonical 20-language UI locale resolver aligned with the cross-platform wire contract:
/// - `zh-Hant` / `zh-TW` / `zh-HK` / `zh-MO` -> `.zhHant`
/// - `zh-Hans` / `zh-CN` / `zh-SG` / bare `zh` -> `.zhHans`
/// - `ja*` -> `.ja`
/// - `tr*` -> `.tr`
/// - `vi*` -> `.vi`
/// - `ko*` -> `.ko`
/// - `pt*` -> `.ptBR`
/// - `ru*` -> `.ru`
/// - `es*` -> `.es`
/// - `de*` -> `.de`
/// - `fr*` -> `.fr`
/// - `id*` / `in*` -> `.id`
/// - `th*` -> `.th`
/// - `it*` -> `.it`
/// - `pl*` -> `.pl`
/// - `ar*` -> `.ar`
/// - `uk*` -> `.uk`
/// - `he*` / `iw*` -> `.he`
/// - `ms*` -> `.ms`
/// - others -> `.en`
public enum AppUILanguage: String, Equatable, Sendable {
    case zhHans = "zh-Hans"
    case zhHant = "zh-Hant"
    case en = "en"
    case ja = "ja"
    case tr = "tr"
    case vi = "vi"
    case ko = "ko"
    case ptBR = "pt-BR"
    case ru = "ru"
    case es = "es"
    case de = "de"
    case fr = "fr"
    case id = "id"
    case th = "th"
    case it = "it"
    case pl = "pl"
    case ar = "ar"
    case uk = "uk"
    case he = "he"
    case ms = "ms"

    public static func resolve(from rawCode: String) -> AppUILanguage {
        let lower = rawCode
            .replacingOccurrences(of: "_", with: "-")
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .lowercased()
        if lower.hasPrefix("zh-hant")
            || lower.contains("-hant")
            || lower.hasPrefix("zh-tw")
            || lower.hasPrefix("zh-hk")
            || lower.hasPrefix("zh-mo") {
            return .zhHant
        }
        if lower == "zh" || lower.hasPrefix("zh-") {
            return .zhHans
        }
        if lower == "ja" || lower.hasPrefix("ja-") {
            return .ja
        }
        if lower == "tr" || lower.hasPrefix("tr-") {
            return .tr
        }
        if lower == "vi" || lower.hasPrefix("vi-") {
            return .vi
        }
        if lower == "ko" || lower.hasPrefix("ko-") {
            return .ko
        }
        if lower == "pt" || lower.hasPrefix("pt-") {
            return .ptBR
        }
        if lower == "ru" || lower.hasPrefix("ru-") {
            return .ru
        }
        if lower == "es" || lower.hasPrefix("es-") {
            return .es
        }
        if lower == "de" || lower.hasPrefix("de-") {
            return .de
        }
        if lower == "fr" || lower.hasPrefix("fr-") {
            return .fr
        }
        if lower == "id" || lower.hasPrefix("id-") || lower == "in" || lower.hasPrefix("in-") {
            return .id
        }
        if lower == "th" || lower.hasPrefix("th-") {
            return .th
        }
        if lower == "it" || lower.hasPrefix("it-") {
            return .it
        }
        if lower == "pl" || lower.hasPrefix("pl-") {
            return .pl
        }
        if lower == "ar" || lower.hasPrefix("ar-") {
            return .ar
        }
        if lower == "uk" || lower.hasPrefix("uk-") {
            return .uk
        }
        if lower == "he" || lower.hasPrefix("he-") || lower == "iw" || lower.hasPrefix("iw-") {
            return .he
        }
        if lower == "ms" || lower.hasPrefix("ms-") {
            return .ms
        }
        return .en
    }

    public static var current: AppUILanguage {
        let primary = Bundle.main.preferredLocalizations.first
            ?? Locale.preferredLanguages.first
            ?? "en"
        return resolve(from: primary)
    }

    public var isChinese: Bool {
        self == .zhHans || self == .zhHant
    }

    public var usesIdeographicComma: Bool {
        self == .zhHans || self == .zhHant || self == .ja
    }

    public var isRTL: Bool {
        self == .ar || self == .he
    }

    /// Direct URL to the localized GitHub README matching this UI language.
    /// English defaults to the repository landing README; all other locales open their dedicated `README_<LOCALE>.md`.
    public var githubReadmeURLString: String {
        switch self {
        case .en:
            return "https://github.com/GHSaiMo/antigravity-mobile#readme"
        case .zhHans:
            return "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_ZH.md"
        case .zhHant:
            return "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_ZH_HANT.md"
        case .ja:
            return "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_JA.md"
        case .tr:
            return "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_TR.md"
        case .vi:
            return "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_VI.md"
        case .ko:
            return "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_KO.md"
        case .ptBR:
            return "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_PT_BR.md"
        case .ru:
            return "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_RU.md"
        case .es:
            return "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_ES.md"
        case .de:
            return "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_DE.md"
        case .fr:
            return "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_FR.md"
        case .id:
            return "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_ID.md"
        case .th:
            return "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_TH.md"
        case .it:
            return "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_IT.md"
        case .pl:
            return "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_PL.md"
        case .ar:
            return "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_AR.md"
        case .uk:
            return "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_UK.md"
        case .he:
            return "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_HE.md"
        case .ms:
            return "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_MS.md"
        }
    }

    /// Returns a `Locale` enforcing Western Arabic numerals (`0-9`) when an RTL locale (`ar` / `he`) is active
    /// while preserving that locale's translations, leaving all 18 LTR locales completely unchanged.
    public static var westernDigitLocale: Locale {
        switch current {
        case .ar: return Locale(identifier: "ar-u-nu-latn")
        case .he: return Locale(identifier: "he-u-nu-latn")
        default: return Locale.current
        }
    }

    public static func formatPercent(_ value: Double, decimals: Int = 0) -> String {
        let num = String(format: "%.\(decimals)f", locale: Locale(identifier: "en_US_POSIX"), value)
        return current == .tr ? "%\(num)" : "\(num)%"
    }

    public static func formatByteCount(_ bytes: Int64) -> String {
        let raw = ByteCountFormatter.string(fromByteCount: bytes, countStyle: .file)
        guard current == .ar else { return raw }
        var result = ""
        result.reserveCapacity(raw.count)
        for scalar in raw.unicodeScalars {
            if scalar.value >= 0x0660 && scalar.value <= 0x0669 {
                result.unicodeScalars.append(UnicodeScalar(0x0030 + (scalar.value - 0x0660))!)
            } else if scalar.value == 0x066B {
                result.append(".")
            } else if scalar.value == 0x066C {
                result.append(",")
            } else {
                result.unicodeScalars.append(scalar)
            }
        }
        return result
    }
}

public struct TranslationLogSample: Codable, Sendable, Hashable {
    public let source: String
    public let translated: String?
}

public struct TranslationLogEntry: Codable, Sendable, Identifiable, Hashable {
    public let id: String
    public let timestamp: String
    public let client: String
    public let module: String
    public let category: String
    public let kind: String?
    public let cascadeId: String?
    public let targetLang: String?
    public let engineMode: String?
    public let provider: String?
    public let model: String?
    public let status: String
    public let requested: Int
    public let cacheHits: Int
    public let translated: Int
    public let durationMs: Int64
    public let llmCalls: Int?
    public let promptTokens: Int?
    public let completionTokens: Int?
    public let reasoningTokens: Int?
    public let cachedTokens: Int?
    public let force: Bool?
    public let error: String?
    public let samples: [TranslationLogSample]?
}

public struct TranslationLogsResponse: Codable, Sendable {
    public let ok: Bool?
    public let count: Int?
    public let total: Int?
    public let logPath: String?
    public let byModule: [String: Int]?
    public let byStatus: [String: Int]?
    public let entries: [TranslationLogEntry]?
}

