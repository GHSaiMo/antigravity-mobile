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

    /// Primary AI Assist engines (excludes translation-only machine engines).
    public static let primaryCases: [AIAssistEngineMode] = [.openai, .gemini, .anthropic, .builtin]

    public var isTranslationOnly: Bool {
        switch self {
        case .bingTranslate, .googleTranslate, .deepl, .deeplx, .libretranslate:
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
        }
    }

    public var defaultBaseURLPlaceholder: String {
        switch self {
        case .builtin, .bingTranslate, .googleTranslate, .deeplx:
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
        case .bingTranslate, .googleTranslate, .deepl, .deeplx, .libretranslate:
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
    public var engineMode: String?
    public var customBaseUrl: String?
    public var customModel: String?
    public var translateEngineMode: String?
    public var translateCustomBaseUrl: String?
    public var translateCustomModel: String?
    public var nextPromptEngineMode: String?
    public var nextPromptCustomBaseUrl: String?
    public var nextPromptCustomModel: String?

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
        engineMode: nil,
        customBaseUrl: nil,
        customModel: nil,
        translateEngineMode: nil,
        translateCustomBaseUrl: nil,
        translateCustomModel: nil,
        nextPromptEngineMode: nil,
        nextPromptCustomBaseUrl: nil,
        nextPromptCustomModel: nil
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
        engineMode: String? = nil,
        customBaseUrl: String? = nil,
        customModel: String? = nil,
        translateEngineMode: String? = nil,
        translateCustomBaseUrl: String? = nil,
        translateCustomModel: String? = nil,
        nextPromptEngineMode: String? = nil,
        nextPromptCustomBaseUrl: String? = nil,
        nextPromptCustomModel: String? = nil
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
        self.engineMode = engineMode
        self.customBaseUrl = customBaseUrl
        self.customModel = customModel
        self.translateEngineMode = translateEngineMode
        self.translateCustomBaseUrl = translateCustomBaseUrl
        self.translateCustomModel = translateCustomModel
        self.nextPromptEngineMode = nextPromptEngineMode
        self.nextPromptCustomBaseUrl = nextPromptCustomBaseUrl
        self.nextPromptCustomModel = nextPromptCustomModel
    }

    enum CodingKeys: String, CodingKey {
        case titleTranslateEnabled, titleTranslateLang, titleTranslateLangName
        case chapterTitleTranslateEnabled
        case stepPlanTranslateEnabled, focusTranslateEnabled, stepDetailTranslateEnabled, swarmTranslateEnabled, voiceSummaryTranslateEnabled
        case nextPromptEnabled, postCompactRehydrateEnabled
        case postCompactRehydrateScope, postCompactRehydratePaths
        case engineMode, customBaseUrl, customModel
        case translateEngineMode, translateCustomBaseUrl, translateCustomModel
        case nextPromptEngineMode, nextPromptCustomBaseUrl, nextPromptCustomModel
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
        self.engineMode = try c.decodeIfPresent(String.self, forKey: .engineMode)
        self.customBaseUrl = try c.decodeIfPresent(String.self, forKey: .customBaseUrl)
        self.customModel = try c.decodeIfPresent(String.self, forKey: .customModel)
        self.translateEngineMode = try c.decodeIfPresent(String.self, forKey: .translateEngineMode)
        self.translateCustomBaseUrl = try c.decodeIfPresent(String.self, forKey: .translateCustomBaseUrl)
        self.translateCustomModel = try c.decodeIfPresent(String.self, forKey: .translateCustomModel)
        self.nextPromptEngineMode = try c.decodeIfPresent(String.self, forKey: .nextPromptEngineMode)
        self.nextPromptCustomBaseUrl = try c.decodeIfPresent(String.self, forKey: .nextPromptCustomBaseUrl)
        self.nextPromptCustomModel = try c.decodeIfPresent(String.self, forKey: .nextPromptCustomModel)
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
    public let recommendedModels: [String]?
    public let endpointPresets: [AIAssistEndpointPreset]?
    public let supportsModelFetch: Bool?
    public let requiresApiKey: Bool?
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
        recommendedModels: [String]?,
        endpointPresets: [AIAssistEndpointPreset]?,
        supportsModelFetch: Bool?,
        requiresApiKey: Bool?,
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
        self.recommendedModels = recommendedModels
        self.endpointPresets = endpointPresets
        self.supportsModelFetch = supportsModelFetch
        self.requiresApiKey = requiresApiKey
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

    public var effectiveUsesModel: Bool {
        if let usesModel { return usesModel }
        return normalizedID != "builtin" && !isTranslationOnly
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
        return effectiveAcceptsApiKey && normalizedID != "deeplx" && normalizedID != "libretranslate"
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

    public init(baseUrl: String? = nil, model: String? = nil) {
        self.baseUrl = baseUrl
        self.model = model
    }

    public var hasAnyValue: Bool {
        let u = (baseUrl ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        let m = (model ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        return !u.isEmpty || !m.isEmpty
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

@Observable
@MainActor
public final class AIAssistManager {
    public static let shared = AIAssistManager()

    public private(set) var engineSchemaVersion: Int = 2
    public private(set) var prefs: AIAssistPrefsPayload = .defaultValue
    public private(set) var modelName: String = "Gemini 3.8 Flash"
    public private(set) var translateModelName: String = "Gemini 3.8 Flash"
    public private(set) var resolvedLangName: String = ""
    public private(set) var isAvailable: Bool = true
    public private(set) var isTranslationAvailable: Bool = true
    public private(set) var rehydrateHookInstalled: Bool = false
    public private(set) var hasCustomApiKey: Bool = false
    public private(set) var maskedApiKey: String = ""
    public private(set) var translateHasCustomApiKey: Bool = false
    public private(set) var translateMaskedApiKey: String = ""
    public private(set) var savedKeySlots: [String: String] = [:]
    public private(set) var providerProfiles: [String: AIAssistEngineProfile] = [:]
    public private(set) var translateProviderProfiles: [String: AIAssistEngineProfile] = [:]
    public private(set) var slotProfiles: [String: AIAssistEngineProfile] = [:]
    public private(set) var usingCustomEngine: Bool = false
    public private(set) var translateUsingCustomEngine: Bool = false

    public var isNextPromptAvailable: Bool {
        isAvailable
    }
    public private(set) var providers: [AIAssistProviderSpec] = []
    public private(set) var remoteModels: [AIAssistRemoteModelItem] = []
    public private(set) var remoteModelsSlotKey: String = ""
    public private(set) var isFetchingRemoteModels: Bool = false
    public private(set) var remoteModelsError: String? = nil
    public private(set) var translationLogs: [TranslationLogEntry] = []
    public private(set) var translationLogsTotal: Int = 0
    public private(set) var translationLogsByModule: [String: Int] = [:]
    public private(set) var isLoadingTranslationLogs: Bool = false
    public private(set) var isLoading: Bool = false
    public private(set) var isTestingConnection: Bool = false
    public private(set) var syncError: String? = nil
    public private(set) var lastTestSucceeded: Bool? = nil
    public private(set) var lastTestMessage: String? = nil

    @ObservationIgnored private var remoteModelsFetchTask: Task<Bool, Never>? = nil
    @ObservationIgnored private var remoteModelsFetchGen: UInt64 = 0
    @ObservationIgnored private var inFlightStatusFetchTask: Task<Void, Never>? = nil
    @ObservationIgnored private var lastStatusFetchAt: Date = .distantPast
    private static let statusFetchTTL: TimeInterval = 20.0
    @ObservationIgnored private var pendingRehydrateScopeUpdate: (scope: String, paths: [String])? = nil
    @ObservationIgnored private var isFlushingRehydrateScope: Bool = false
    @ObservationIgnored private var rehydrateScopeCommittedPrefs: AIAssistPrefsPayload? = nil
    @ObservationIgnored private var stepDetailCache: [String: String] = [:]
    @ObservationIgnored private var stepDetailCacheOrder: [String] = []
    @ObservationIgnored private var stepDetailFailedUntil: [String: Date] = [:]
    @ObservationIgnored private var stepDetailInFlightTasks: [String: Task<Void, Never>] = [:]
    @ObservationIgnored private var manualAgentReplyCache: [String: String] = [:]
    @ObservationIgnored private var manualAgentReplyCacheOrder: [String] = []
    private static let stepDetailCacheMaxEntries = 2500
    private static let manualAgentReplyCacheMaxEntries = 120
    private static let stepDetailChunkMaxItems = 12
    private static let stepDetailChunkMaxChars = 4200
    private static let stepDetailFailBackoffSeconds: TimeInterval = 300.0

    private static let capabilitiesHeaderName = "X-MGY-AI-Assist-Capabilities"
    private static let capabilitiesHeaderValue = "translation-providers-v1"

    private init() {}

    public var availableProviders: [AIAssistProviderSpec] {
        if !providers.isEmpty {
            return providers
        }
        return AIAssistEngineMode.primaryCases.map { Self.fallbackProviderSpec(for: $0) }
    }

    public func availableProviders(for target: AIAssistChannelTarget) -> [AIAssistProviderSpec] {
        let all = availableProviders
        if target == .translation {
            return all
        }
        return all.filter { !$0.isTranslationOnly }
    }

    public func providerSpec(for mode: AIAssistEngineMode) -> AIAssistProviderSpec? {
        if let hit = providers.first(where: { $0.id.lowercased() == mode.rawValue }) {
            return hit
        }
        return Self.fallbackProviderSpec(for: mode)
    }

    public var activeMachineProviderName: String? {
        guard isTranslationAvailable, !prefs.translateFollowsPrimary else { return nil }
        let rawMode = (prefs.translateEngineMode ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard !rawMode.isEmpty else { return nil }
        if let spec = providers.first(where: { $0.id.lowercased() == rawMode }), spec.isTranslationOnly {
            let trimmed = spec.name.trimmingCharacters(in: .whitespacesAndNewlines)
            if !trimmed.isEmpty { return trimmed }
            if !translateModelName.isEmpty { return translateModelName }
            return spec.id
        }
        let mode = AIAssistEngineMode.from(rawMode)
        if mode.isTranslationOnly {
            return translateModelName.isEmpty ? mode.displayTitle : translateModelName
        }
        return nil
    }

    /// Mirrors gateway `normalizeAIAssistOriginKey` so UI displays exact per-(provider, origin) saved status.
    public func originSlotKey(mode: AIAssistEngineMode, baseURL: String) -> String {
        guard mode != .builtin else { return "" }
        guard providerSpec(for: mode)?.effectiveAcceptsApiKey ?? !mode.isFreeMachine else { return "" }
        let trimmed = baseURL.trimmingCharacters(in: .whitespacesAndNewlines)
        if mode == .deepl && trimmed.isEmpty {
            let free = "deepl|https://api-free.deepl.com"
            let pro = "deepl|https://api.deepl.com"
            if let f = savedKeySlots[free], !f.isEmpty, (savedKeySlots[pro] ?? "").isEmpty {
                return free
            }
            return pro
        }
        let effective = trimmed.isEmpty
            ? (providerSpec(for: mode)?.defaultBaseUrl ?? mode.defaultBaseURLPlaceholder)
            : trimmed
        guard let comps = URLComponents(string: effective),
              let scheme = comps.scheme?.lowercased(),
              let rawHost = comps.host?.lowercased(),
              !scheme.isEmpty, !rawHost.isEmpty else {
            return ""
        }
        let host = rawHost.contains(":") ? "[\(rawHost)]" : rawHost
        var portStr = ""
        if let port = comps.port {
            if !((scheme == "https" && port == 443) || (scheme == "http" && port == 80)) {
                portStr = ":\(port)"
            }
        }
        return "\(mode.rawValue)|\(scheme)://\(host)\(portStr)"
    }

    public func clearKeySlotKey(mode: AIAssistEngineMode, baseURL: String) -> String {
        var effective = baseURL
        if mode == .deepl &&
            effective.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
            !prefs.translateFollowsPrimary &&
            prefs.resolvedTranslateEngineMode == .deepl {
            let savedActive = (prefs.translateCustomBaseUrl ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            effective = savedActive.isEmpty ? "https://api.deepl.com" : savedActive
        }
        return originSlotKey(mode: mode, baseURL: effective)
    }

    public func savedMaskedKey(
        for mode: AIAssistEngineMode,
        baseURL: String,
        target: AIAssistChannelTarget = .assist,
        useActiveFallback: Bool = true
    ) -> String? {
        guard mode != .builtin else { return nil }
        if target == .assist && mode.isTranslationOnly { return nil }
        guard providerSpec(for: mode)?.effectiveAcceptsApiKey ?? !mode.isFreeMachine else { return nil }
        let slot = useActiveFallback
            ? clearKeySlotKey(mode: mode, baseURL: baseURL)
            : originSlotKey(mode: mode, baseURL: baseURL)
        guard !slot.isEmpty else { return nil }
        if let masked = savedKeySlots[slot], !masked.isEmpty {
            return masked
        }
        // Fallback for older gateways that only return `hasCustomApiKey`/`maskedApiKey` without `savedKeySlots`.
        if savedKeySlots.isEmpty {
            if target == .translation && translateHasCustomApiKey && !translateMaskedApiKey.isEmpty {
                let activeSlot = clearKeySlotKey(mode: prefs.resolvedTranslateEngineMode, baseURL: prefs.translateCustomBaseUrl ?? "")
                if slot == activeSlot {
                    return translateMaskedApiKey
                }
            }
            if hasCustomApiKey && !maskedApiKey.isEmpty {
                let activeSlot = originSlotKey(mode: prefs.resolvedEngineMode, baseURL: prefs.customBaseUrl ?? "")
                if slot == activeSlot {
                    return maskedApiKey
                }
            }
        }
        return nil
    }

    /// Returns the gateway-persisted endpoint & model profile for a given provider on the requested channel,
    /// so switching engines and switching back restores previous records without losing URL/model.
    public func savedProfile(for mode: AIAssistEngineMode, target: AIAssistChannelTarget) -> AIAssistEngineProfile? {
        guard mode != .builtin else { return nil }
        if target == .translation {
            if !prefs.translateFollowsPrimary && prefs.resolvedTranslateEngineMode == mode {
                let u = (prefs.translateCustomBaseUrl ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                let m = (prefs.translateCustomModel ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                if !u.isEmpty || !m.isEmpty {
                    return AIAssistEngineProfile(baseUrl: u.isEmpty ? nil : u, model: m.isEmpty ? nil : m)
                }
            }
            if let prof = translateProviderProfiles[mode.rawValue], prof.hasAnyValue {
                return prof
            }
            if let prof = providerProfiles[mode.rawValue], prof.hasAnyValue {
                return prof
            }
            return nil
        }
        if prefs.resolvedEngineMode == mode {
            let u = (prefs.customBaseUrl ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            let m = (prefs.customModel ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            if !u.isEmpty || !m.isEmpty {
                return AIAssistEngineProfile(baseUrl: u.isEmpty ? nil : u, model: m.isEmpty ? nil : m)
            }
        }
        if let prof = providerProfiles[mode.rawValue], prof.hasAnyValue {
            return prof
        }
        return nil
    }

    /// Returns the gateway-persisted endpoint & model profile for a specific (provider, origin) host slot.
    public func savedSlotProfile(for mode: AIAssistEngineMode, baseURL: String, target: AIAssistChannelTarget) -> AIAssistEngineProfile? {
        guard mode != .builtin else { return nil }
        let slot = originSlotKey(mode: mode, baseURL: baseURL)
        guard !slot.isEmpty else { return nil }
        if let channelProf = savedProfile(for: mode, target: target) {
            let channelSlot = originSlotKey(mode: mode, baseURL: channelProf.baseUrl ?? "")
            if channelSlot == slot {
                return channelProf
            }
        }
        if let prof = slotProfiles[slot], prof.hasAnyValue {
            return prof
        }
        return nil
    }

    public var engineSummaryLabel: String {
        if usingCustomEngine {
            return modelName
        }
        if prefs.resolvedEngineMode == .builtin {
            return String(localized: "Antigravity 内置")
        }
        return String(localized: "未配置 API")
    }

    public var translateEngineSummaryLabel: String {
        if prefs.translateFollowsPrimary {
            return String(localized: "跟随智能辅助")
        }
        if let machine = activeMachineProviderName {
            return machine
        }
        if translateUsingCustomEngine {
            return translateModelName
        }
        if prefs.resolvedTranslateEngineMode == .builtin {
            return String(localized: "Antigravity 内置")
        }
        return String(localized: "未配置 API")
    }

    public var translateEngineActiveDisplayText: String {
        if prefs.translateFollowsPrimary {
            return "\(String(localized: "跟随智能辅助")) · \(engineSummaryLabel)"
        }
        if let machine = activeMachineProviderName {
            return machine
        }
        if translateUsingCustomEngine {
            return translateModelName
        }
        if prefs.resolvedTranslateEngineMode == .builtin {
            return translateModelName.isEmpty ? String(localized: "Antigravity 内置") : translateModelName
        }
        return String(localized: "未配置 API")
    }

    /// Minimal compatibility fallback when paired with an older gateway that does not yet dispatch `providers`.
    private static func fallbackProviderSpec(for mode: AIAssistEngineMode) -> AIAssistProviderSpec {
        let isCustomLLM = mode != .builtin && !mode.isTranslationOnly
        let usesBaseUrl = isCustomLLM || (mode.isTranslationOnly && !mode.isFreeMachine)
        let acceptsApiKey = usesBaseUrl
        let requiresApiKey = isCustomLLM || mode == .deepl
        let keyPlaceholder: String = {
            switch mode {
            case .gemini: return "AIzaSy..."
            case .anthropic: return "sk-ant-..."
            case .openai: return "sk-..."
            case .deepl: return "xxxx-xxxx:fx"
            case .deeplx, .libretranslate: return "token / key"
            case .builtin, .bingTranslate, .googleTranslate: return ""
            }
        }()
        return AIAssistProviderSpec(
            id: mode.rawValue,
            name: mode.displayTitle,
            defaultBaseUrl: mode.defaultBaseURLPlaceholder,
            defaultModel: mode.defaultModelPlaceholder,
            keyPlaceholder: keyPlaceholder,
            recommendedModels: isCustomLLM ? [mode.defaultModelPlaceholder] : [],
            endpointPresets: nil,
            supportsModelFetch: isCustomLLM,
            requiresApiKey: requiresApiKey,
            translationOnly: mode.isTranslationOnly,
            usesModel: isCustomLLM,
            usesBaseUrl: usesBaseUrl,
            acceptsApiKey: acceptsApiKey
        )
    }

    public var deviceLanguage: DeviceTitleTargetLanguage {
        DeviceTitleTargetLanguage.current()
    }

    public var shouldShowSmartTranslation: Bool {
        deviceLanguage.shouldShowSmartTranslation
    }

    /// Strict single gate for both UI affordances and network requests:
    /// when disabled (default OFF), demo mode, unpaired, unavailable, or English device -> zero UI chrome & zero calls.
    public var isStepDetailTranslateActive: Bool {
        let settings = AppSettings.shared
        return !settings.isDemoMode
            && settings.isPaired
            && shouldShowSmartTranslation
            && isTranslationAvailable
            && prefs.stepDetailTranslateEnabled
    }

    /// Strict single gate for Swarm dashboard & collaboration board translation:
    /// when disabled (default OFF), demo mode, unpaired, unavailable, or English device -> zero UI chrome & zero calls.
    public var isSwarmTranslateActive: Bool {
        let settings = AppSettings.shared
        return !settings.isDemoMode
            && settings.isPaired
            && shouldShowSmartTranslation
            && isTranslationAvailable
            && prefs.swarmTranslateEnabled
    }

    /// Strict single gate for lazy Voice Call Summary translation (only invoked when user expands a voice bubble):
    /// when disabled (default OFF), demo mode, unpaired, unavailable, or English device -> zero calls.
    public var isVoiceSummaryTranslateActive: Bool {
        let settings = AppSettings.shared
        return !settings.isDemoMode
            && settings.isPaired
            && shouldShowSmartTranslation
            && isTranslationAvailable
            && prefs.voiceSummaryTranslateEnabled
    }

    /// Strict single gate for live status / step plan / running tasks / floating activity hub translation.
    public var isLiveStatusTranslateActive: Bool {
        let settings = AppSettings.shared
        return !settings.isDemoMode
            && settings.isPaired
            && shouldShowSmartTranslation
            && isTranslationAvailable
            && prefs.liveStatusTranslateEnabled
    }

    /// Strict single gate for subagent cards & inline summaries (follows live status or execution step translation).
    public var isSubagentTranslateActive: Bool {
        let settings = AppSettings.shared
        return !settings.isDemoMode
            && settings.isPaired
            && shouldShowSmartTranslation
            && isTranslationAvailable
            && (prefs.stepDetailTranslateEnabled || prefs.liveStatusTranslateEnabled)
    }

    /// Readiness gate for explicit user-triggered on-demand translation (e.g. long-pressing an agent bubble -> "翻译此条").
    /// Independent of automatic translation toggles so users can translate any foreign reply on demand without auto-translating bubbles.
    public var isManualTranslateAvailable: Bool {
        let settings = AppSettings.shared
        return !settings.isDemoMode
            && settings.isPaired
            && shouldShowSmartTranslation
            && isTranslationAvailable
    }

    /// Gate for process/metadata translation (strictly excludes `titleTranslateEnabled` and never auto-translates final agent replies).
    public var isAnyContentTranslateActive: Bool {
        isSubagentTranslateActive
    }

    public func resetForGatewaySwitch() {
        engineSchemaVersion = 2
        prefs = .defaultValue
        resolvedLangName = ""
        isAvailable = true
        isTranslationAvailable = true
        rehydrateHookInstalled = false
        hasCustomApiKey = false
        maskedApiKey = ""
        translateHasCustomApiKey = false
        translateMaskedApiKey = ""
        savedKeySlots = [:]
        providerProfiles = [:]
        translateProviderProfiles = [:]
        slotProfiles = [:]
        usingCustomEngine = false
        translateUsingCustomEngine = false
        providers = []
        clearRemoteModels()
        clearTestFeedback()
        syncError = nil
        pendingRehydrateScopeUpdate = nil
        isFlushingRehydrateScope = false
        rehydrateScopeCommittedPrefs = nil
        stepDetailCache.removeAll(keepingCapacity: false)
        stepDetailCacheOrder.removeAll(keepingCapacity: false)
        stepDetailFailedUntil.removeAll(keepingCapacity: false)
        for (_, task) in stepDetailInFlightTasks {
            task.cancel()
        }
        stepDetailInFlightTasks.removeAll(keepingCapacity: false)
        manualAgentReplyCache.removeAll(keepingCapacity: false)
        manualAgentReplyCacheOrder.removeAll(keepingCapacity: false)
        inFlightStatusFetchTask?.cancel()
        inFlightStatusFetchTask = nil
        lastStatusFetchAt = .distantPast
    }

    public var assistSummaryText: String {
        let nextOn = prefs.nextPromptEnabled
        let rehydrateOn = prefs.postCompactRehydrateEnabled
        let count = [nextOn, rehydrateOn].filter { $0 }.count
        if count >= 2 {
            return String(localized: "已开启 \(count) 项", locale: AppUILanguage.westernDigitLocale)
        }
        if nextOn {
            return String(localized: "提示词建议")
        }
        if rehydrateOn {
            return String(localized: "压缩回灌")
        }
        if usingCustomEngine {
            return String(localized: "自有 API")
        }
        return String(localized: "已关闭")
    }

    public var translationSummaryText: String {
        guard shouldShowSmartTranslation else {
            return String(localized: "已关闭")
        }
        let titleOn = prefs.titleTranslateEnabled
        let chapterOn = prefs.chapterTitleTranslateEnabled
        let liveStatusOn = prefs.liveStatusTranslateEnabled
        let detailOn = prefs.stepDetailTranslateEnabled
        let swarmOn = prefs.swarmTranslateEnabled
        let voiceSummaryOn = prefs.voiceSummaryTranslateEnabled
        let count = [titleOn, chapterOn, liveStatusOn, detailOn, swarmOn, voiceSummaryOn].filter { $0 }.count
        let baseLabel: String
        if count >= 2 {
            baseLabel = String(localized: "已开启 \(count) 项", locale: AppUILanguage.westernDigitLocale)
        } else if titleOn {
            baseLabel = String(localized: "标题翻译")
        } else if chapterOn {
            baseLabel = String(localized: "导轨翻译")
        } else if liveStatusOn {
            baseLabel = String(localized: "状态翻译")
        } else if detailOn {
            baseLabel = String(localized: "步骤翻译")
        } else if swarmOn {
            baseLabel = String(localized: "蜂群翻译")
        } else if voiceSummaryOn {
            baseLabel = String(localized: "摘要翻译")
        } else if !prefs.translateFollowsPrimary && translateUsingCustomEngine {
            baseLabel = String(localized: "自有 API")
        } else {
            baseLabel = String(localized: "已关闭")
        }
        if let machine = activeMachineProviderName {
            return count > 0 ? "\(machine) · \(baseLabel)" : machine
        }
        return baseLabel
    }

    public var summaryText: String {
        assistSummaryText
    }

    private func makeRequest(
        path: String,
        queryItems: [(String, String)] = [],
        method: String,
        timeout: TimeInterval = 10.0
    ) -> URLRequest? {
        let settings = AppSettings.shared
        guard settings.isPaired, !settings.isDemoMode, let baseURL = settings.serverURL else { return nil }
        let endpointBase = baseURL.appendingPathComponent(path)
        let finalURL: URL
        if queryItems.isEmpty {
            finalURL = endpointBase
        } else {
            guard var comps = URLComponents(url: endpointBase, resolvingAgainstBaseURL: false) else { return nil }
            comps.percentEncodedQuery = queryItems
                .map { "\(APIClient.encodeQueryValue($0.0))=\(APIClient.encodeQueryValue($0.1))" }
                .joined(separator: "&")
            guard let built = comps.url else { return nil }
            finalURL = built
        }
        var req = URLRequest(url: finalURL)
        req.httpMethod = method
        req.timeoutInterval = timeout
        if path == "gateway/ai-assist/prefs" || path == "gateway/ai-assist/models" {
            req.setValue(Self.capabilitiesHeaderValue, forHTTPHeaderField: Self.capabilitiesHeaderName)
        }
        if let authTok = KeychainHelper.shared.read(key: .deviceToken) ?? settings.deviceToken, !authTok.isEmpty {
            req.setValue("Bearer \(authTok)", forHTTPHeaderField: "Authorization")
            req.setValue(authTok, forHTTPHeaderField: "x-device-token")
        }
        return req
    }

    private func applyStatus(_ status: AIAssistStatusPayload) {
        self.engineSchemaVersion = status.engineSchemaVersion ?? 1
        if self.prefs != status.prefs {
            self.prefs = status.prefs
        }
        if let name = status.modelName, !name.isEmpty {
            self.modelName = name
        }
        self.resolvedLangName = status.resolvedLangName ?? ""
        self.isAvailable = status.available ?? true
        self.rehydrateHookInstalled = status.rehydrateHookInstalled ?? status.prefs.postCompactRehydrateEnabled
        self.hasCustomApiKey = status.hasCustomApiKey ?? false
        self.maskedApiKey = status.maskedApiKey ?? ""
        if let slots = status.savedKeySlots {
            self.savedKeySlots = slots
        } else if !self.hasCustomApiKey {
            self.savedKeySlots = [:]
        }
        self.providerProfiles = status.providerProfiles ?? [:]
        self.translateProviderProfiles = status.translateProviderProfiles ?? [:]
        self.slotProfiles = status.slotProfiles ?? [:]
        self.usingCustomEngine = status.usingCustomEngine ?? false
        // v1 gateway fallback: if translateAvailable is omitted, mirror primary engine status.
        if let trAvail = status.translateAvailable {
            self.isTranslationAvailable = trAvail
            self.translateUsingCustomEngine = status.translateUsingCustomEngine ?? (status.prefs.translateFollowsPrimary ? self.usingCustomEngine : false)
            self.translateHasCustomApiKey = status.translateHasCustomApiKey ?? (status.prefs.translateFollowsPrimary ? self.hasCustomApiKey : false)
            self.translateMaskedApiKey = status.translateMaskedApiKey ?? (status.prefs.translateFollowsPrimary ? self.maskedApiKey : "")
            if let trName = status.translateModelName, !trName.isEmpty {
                self.translateModelName = trName
            } else if status.prefs.translateFollowsPrimary {
                self.translateModelName = self.modelName
            } else {
                self.translateModelName = ""
            }
        } else {
            self.isTranslationAvailable = self.isAvailable
            self.translateUsingCustomEngine = self.usingCustomEngine
            self.translateHasCustomApiKey = self.hasCustomApiKey
            self.translateMaskedApiKey = self.maskedApiKey
            self.translateModelName = self.modelName
        }
        if let dispatchedProviders = status.providers, !dispatchedProviders.isEmpty {
            self.providers = dispatchedProviders
        }
        if let testOk = status.testOk {
            self.lastTestSucceeded = testOk
            let msg = (status.testMessage ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            let resolvedMsg = msg.isEmpty
                ? (testOk ? String(localized: "连接测试成功") : String(localized: "连接测试失败"))
                : msg
            if let ms = status.testLatencyMs, ms > 0 {
                self.lastTestMessage = "\(resolvedMsg) (\(ms)ms)"
            } else {
                self.lastTestMessage = resolvedMsg
            }
        }
    }

    public func clearTestFeedback() {
        lastTestSucceeded = nil
        lastTestMessage = nil
        syncError = nil
    }

    public func clearRemoteModels() {
        remoteModelsFetchGen &+= 1
        remoteModelsFetchTask?.cancel()
        remoteModelsFetchTask = nil
        isFetchingRemoteModels = false
        remoteModels = []
        remoteModelsSlotKey = ""
        remoteModelsError = nil
    }

    /// Queries available models from the selected custom API provider via the local gateway
    /// (`POST /gateway/ai-assist/models`). Cancels any stale in-flight fetch on provider/URL change.
    @discardableResult
    public func fetchRemoteModels(
        mode: AIAssistEngineMode,
        baseURL: String,
        apiKeyInput: String
    ) async -> Bool {
        let spec = providerSpec(for: mode)
        guard mode != .builtin, spec?.effectiveUsesModel ?? !mode.isTranslationOnly, spec?.supportsModelFetch ?? false else {
            return false
        }
        remoteModelsFetchTask?.cancel()
        remoteModelsFetchGen &+= 1
        let gen = remoteModelsFetchGen
        let slotKey = originSlotKey(mode: mode, baseURL: baseURL)

        let task = Task<Bool, Never> { @MainActor [weak self] in
            guard let self else { return false }
            guard var req = self.makeRequest(path: "gateway/ai-assist/models", method: "POST", timeout: 18.0) else {
                if self.remoteModelsFetchGen == gen {
                    self.remoteModelsError = String(localized: "未连接到网关")
                }
                return false
            }

            self.isFetchingRemoteModels = true
            self.remoteModelsError = nil
            defer {
                if self.remoteModelsFetchGen == gen {
                    self.isFetchingRemoteModels = false
                }
            }

            var payload: [String: Any] = [
                "engineMode": mode.rawValue,
                "customBaseUrl": baseURL.trimmingCharacters(in: .whitespacesAndNewlines)
            ]
            let trimmedKey = apiKeyInput.trimmingCharacters(in: .whitespacesAndNewlines)
            if !trimmedKey.isEmpty {
                payload["customApiKey"] = trimmedKey
            }
            guard let bodyData = try? JSONSerialization.data(withJSONObject: payload) else {
                return false
            }
            req.setValue("application/json", forHTTPHeaderField: "Content-Type")
            req.httpBody = bodyData

            struct ModelsResp: Decodable {
                let models: [AIAssistRemoteModelItem]?
                let error: String?
            }

            do {
                let (data, resp) = try await NetworkTransport.shared.send(request: req)
                guard !Task.isCancelled, self.remoteModelsFetchGen == gen else { return false }
                if let http = resp as? HTTPURLResponse, (200...299).contains(http.statusCode),
                   let decoded = try? JSONDecoder().decode(ModelsResp.self, from: data) {
                    if let err = decoded.error, !err.isEmpty {
                        self.remoteModelsError = err
                        return false
                    }
                    let list = decoded.models ?? []
                    self.remoteModels = list
                    self.remoteModelsSlotKey = slotKey
                    if list.isEmpty {
                        self.remoteModelsError = String(localized: "远端未返回可用模型列表，请手动填写模型 ID")
                        return false
                    }
                    return true
                }
                if let decoded = try? JSONDecoder().decode(ModelsResp.self, from: data),
                   let err = decoded.error, !err.isEmpty {
                    self.remoteModelsError = err
                } else {
                    self.remoteModelsError = String(localized: "拉取模型列表失败，请检查接口地址与 API Key")
                }
                return false
            } catch {
                guard !Task.isCancelled, self.remoteModelsFetchGen == gen else { return false }
                self.remoteModelsError = String(localized: "拉取模型列表失败，请检查网络连接")
                return false
            }
        }
        remoteModelsFetchTask = task
        return await task.value
    }

    public func fetchStatus(force: Bool = false) async {
        if !force {
            if let existing = inFlightStatusFetchTask {
                await existing.value
                return
            }
            if Date().timeIntervalSince(lastStatusFetchAt) < Self.statusFetchTTL {
                return
            }
        }
        guard let req = makeRequest(path: "gateway/ai-assist/prefs", method: "GET", timeout: 8.0) else { return }
        let startEpoch = GatewayRuntimeState.shared.epoch
        let task = Task<Void, Never> { @MainActor [weak self] in
            guard let self else { return }
            self.isLoading = true
            self.syncError = nil
            defer {
                self.isLoading = false
                self.inFlightStatusFetchTask = nil
            }
            do {
                let (data, resp) = try await NetworkTransport.shared.send(request: req)
                guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch else { return }
                if let http = resp as? HTTPURLResponse, (200...299).contains(http.statusCode),
                   let decoded = try? JSONDecoder().decode(AIAssistStatusPayload.self, from: data) {
                    self.applyStatus(decoded)
                    self.lastStatusFetchAt = Date()
                }
            } catch {
                // Older gateways without /gateway/ai-assist/prefs keep defaults silently.
            }
        }
        inFlightStatusFetchTask = task
        await task.value
    }

    public func setTitleTranslateEnabled(_ enabled: Bool) async {
        let prev = prefs
        let dev = deviceLanguage
        var body: [String: Any] = ["titleTranslateEnabled": enabled]
        var next = prefs
        next.titleTranslateEnabled = enabled
        if enabled && !dev.isEnglish {
            body["titleTranslateLang"] = dev.bcp47Tag
            body["titleTranslateLangName"] = dev.englishDisplayName
            next.titleTranslateLang = dev.bcp47Tag
            next.titleTranslateLangName = dev.englishDisplayName
        }
        await patchPrefs(optimistic: next, previous: prev, body: body)
    }

    public func setChapterTitleTranslateEnabled(_ enabled: Bool) async {
        let prev = prefs
        let dev = deviceLanguage
        var body: [String: Any] = ["chapterTitleTranslateEnabled": enabled]
        var next = prefs
        next.chapterTitleTranslateEnabled = enabled
        if enabled && !dev.isEnglish {
            body["titleTranslateLang"] = dev.bcp47Tag
            body["titleTranslateLangName"] = dev.englishDisplayName
            next.titleTranslateLang = dev.bcp47Tag
            next.titleTranslateLangName = dev.englishDisplayName
        }
        await patchPrefs(optimistic: next, previous: prev, body: body)
    }

    public func setLiveStatusTranslateEnabled(_ enabled: Bool) async {
        let prev = prefs
        let dev = deviceLanguage
        var body: [String: Any] = [
            "focusTranslateEnabled": enabled,
            "stepPlanTranslateEnabled": enabled,
        ]
        var next = prefs
        next.focusTranslateEnabled = enabled
        next.stepPlanTranslateEnabled = enabled
        if enabled && !dev.isEnglish {
            body["titleTranslateLang"] = dev.bcp47Tag
            body["titleTranslateLangName"] = dev.englishDisplayName
            next.titleTranslateLang = dev.bcp47Tag
            next.titleTranslateLangName = dev.englishDisplayName
        }
        await patchPrefs(optimistic: next, previous: prev, body: body)
    }

    public func setStepPlanTranslateEnabled(_ enabled: Bool) async {
        await setLiveStatusTranslateEnabled(enabled)
    }

    public func setFocusTranslateEnabled(_ enabled: Bool) async {
        await setLiveStatusTranslateEnabled(enabled)
    }

    public func setStepDetailTranslateEnabled(_ enabled: Bool) async {
        let prev = prefs
        let dev = deviceLanguage
        var body: [String: Any] = ["stepDetailTranslateEnabled": enabled]
        var next = prefs
        next.stepDetailTranslateEnabled = enabled
        if enabled && !dev.isEnglish {
            body["titleTranslateLang"] = dev.bcp47Tag
            body["titleTranslateLangName"] = dev.englishDisplayName
            next.titleTranslateLang = dev.bcp47Tag
            next.titleTranslateLangName = dev.englishDisplayName
        }
        await patchPrefs(optimistic: next, previous: prev, body: body)
    }

    public func setSwarmTranslateEnabled(_ enabled: Bool) async {
        let prev = prefs
        let dev = deviceLanguage
        var body: [String: Any] = ["swarmTranslateEnabled": enabled]
        var next = prefs
        next.swarmTranslateEnabled = enabled
        if enabled && !dev.isEnglish {
            body["titleTranslateLang"] = dev.bcp47Tag
            body["titleTranslateLangName"] = dev.englishDisplayName
            next.titleTranslateLang = dev.bcp47Tag
            next.titleTranslateLangName = dev.englishDisplayName
        }
        await patchPrefs(optimistic: next, previous: prev, body: body)
    }

    public func setVoiceSummaryTranslateEnabled(_ enabled: Bool) async {
        let prev = prefs
        let dev = deviceLanguage
        var body: [String: Any] = ["voiceSummaryTranslateEnabled": enabled]
        var next = prefs
        next.voiceSummaryTranslateEnabled = enabled
        if enabled && !dev.isEnglish {
            body["titleTranslateLang"] = dev.bcp47Tag
            body["titleTranslateLangName"] = dev.englishDisplayName
            next.titleTranslateLang = dev.bcp47Tag
            next.titleTranslateLangName = dev.englishDisplayName
        }
        await patchPrefs(optimistic: next, previous: prev, body: body)
    }

    private static func looksLikeBareCodeToken(_ t: String) -> Bool {
        if t.contains(where: { $0.isWhitespace }) { return false }
        let lower = t.lowercased()
        if lower.hasPrefix("http://") || lower.hasPrefix("https://") || lower.hasPrefix("file://") {
            return true
        }
        if t.hasPrefix("/") || t.contains("/Users/") || t.contains("/home/") || t.contains("C:\\") {
            return true
        }
        let codePunct = CharacterSet(charactersIn: "_./\\:+-=()[]{}<>@#$%^&*~")
        if t.unicodeScalars.contains(where: { codePunct.contains($0) }) {
            return true
        }
        var hasLower = false
        var hasInternalUpper = false
        for (idx, ch) in t.enumerated() {
            if ch.isLowercase {
                hasLower = true
            } else if idx > 0 && ch.isUppercase {
                hasInternalUpper = true
            }
        }
        return hasLower && hasInternalUpper
    }

    private static let nonProseStripPatterns: [NSRegularExpression] = [
        try? NSRegularExpression(pattern: #"`[^`\n]+`"#),
        try? NSRegularExpression(pattern: #"\[([^\]]+)\]\([^)\n]+\)"#),
        try? NSRegularExpression(pattern: #"(?:https?|file|agy|ws|wss)://[^\s)\]>"]+"#, options: [.caseInsensitive]),
        try? NSRegularExpression(pattern: #"(?:~|\.{1,2})?(?:/[\w.@+\-]+){2,}"#),
        try? NSRegularExpression(pattern: #"\b[\w.\-]+\.(?:go|swift|ts|tsx|js|jsx|mjs|cjs|py|rs|java|kt|c|cc|cpp|h|hpp|m|mm|json|jsonl|yaml|yml|toml|md|html|css|scss|sql|sh|zsh|pb|proto|plist|xcstrings|xcodeproj)\b"#, options: [.caseInsensitive]),
        try? NSRegularExpression(pattern: #"@[a-zA-Z0-9_\-]+"#),
        try? NSRegularExpression(pattern: #"\b(?:[a-z]+(?:[A-Z][a-z0-9]+)+|[A-Z][a-z0-9]+(?:[A-Z][a-z0-9]+)+|[a-zA-Z0-9]+_[a-zA-Z0-9_]+)\b"#)
    ].compactMap { $0 }

    private static let englishGlueRegex = try? NSRegularExpression(
        pattern: #"\b(?:the|and|for|with|from|into|without|while|when|where|after|before|should|would|could|must|will|can|is|are|was|were|be|been|being|have|has|had|this|that|these|those|not|all|any|each|every|both|between|across|through|during|under|over|about|against|update|updating|fix|fixing|check|checking|run|running|read|reading|write|writing|search|searching|build|building|test|testing|verify|verifying|add|adding|remove|removing|refactor|refactoring|inspect|inspecting|wait|waiting)\b"#,
        options: [.caseInsensitive]
    )

    private static func stripNonProseTokens(_ text: String) -> String {
        var s = text
        for (idx, re) in nonProseStripPatterns.enumerated() {
            let range = NSRange(s.startIndex..<s.endIndex, in: s)
            s = re.stringByReplacingMatches(in: s, range: range, withTemplate: idx == 1 ? "$1" : " ")
        }
        return s
    }

    private static func hasEnglishGlueWords(_ text: String) -> Bool {
        guard let re = englishGlueRegex else { return false }
        let range = NSRange(text.startIndex..<text.endIndex, in: text)
        return re.firstMatch(in: text, range: range) != nil
    }

    /// Quick client-side check so already-localized Chinese/Japanese text or bare paths/JSON/code tokens never trigger requests.
    public static func needsStepDetailTranslation(_ raw: String) -> Bool {
        let dev = DeviceTitleTargetLanguage.current()
        guard !dev.isEnglish else { return false }
        let t = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !t.isEmpty else { return false }
        if (t.hasPrefix("{") && t.hasSuffix("}")) || (t.hasPrefix("[") && t.hasSuffix("]")) {
            return false
        }
        if looksLikeBareCodeToken(t) {
            return false
        }

        let proseOnly = stripNonProseTokens(t)
        var hanCount = 0
        var kanaCount = 0
        var hangulCount = 0
        var cyrillicCount = 0
        var thaiCount = 0
        var arabicCount = 0
        var hebrewCount = 0
        var latinCount = 0
        var otherForeignCount = 0
        for scalar in proseOnly.unicodeScalars {
            let v = scalar.value
            if (0x4E00...0x9FFF).contains(v) || (0x3400...0x4DBF).contains(v) {
                hanCount += 1
            } else if (0x3040...0x30FF).contains(v) || (0x31F0...0x31FF).contains(v) {
                kanaCount += 1
            } else if (0xAC00...0xD7AF).contains(v) || (0x1100...0x11FF).contains(v) {
                hangulCount += 1
            } else if (0x0400...0x04FF).contains(v) {
                cyrillicCount += 1
            } else if (0x0E00...0x0E7F).contains(v) {
                thaiCount += 1
            } else if (0x0600...0x06FF).contains(v) || (0x0750...0x077F).contains(v) || (0x08A0...0x08FF).contains(v) {
                arabicCount += 1
            } else if (0x0590...0x05FF).contains(v) {
                hebrewCount += 1
            } else if (0x41...0x5A).contains(v) || (0x61...0x7A).contains(v) {
                latinCount += 1
            }
        }

        switch dev.kind {
        case .english:
            return false
        case .simplifiedChinese, .traditionalChinese:
            // Check Kana and other foreign scripts BEFORE Han ratio so Japanese with Kanji is translated.
            if kanaCount >= 2 || hangulCount >= 2 || cyrillicCount >= 3 || thaiCount >= 3 || arabicCount >= 3 || hebrewCount >= 3 || otherForeignCount >= 3 {
                return true
            }
            if hanCount > 0 && hanCount * 3 >= (hanCount + latinCount) {
                return false
            }
            if hanCount >= 2 && !hasEnglishGlueWords(proseOnly) {
                return false
            }
            return latinCount >= 4
        case .japanese:
            if hangulCount >= 2 || cyrillicCount >= 3 || thaiCount >= 3 || arabicCount >= 3 || hebrewCount >= 3 || otherForeignCount >= 3 {
                return true
            }
            if kanaCount >= 2 && ((kanaCount + hanCount) * 3 >= (kanaCount + hanCount + latinCount) || !hasEnglishGlueWords(proseOnly)) {
                return false
            }
            return latinCount >= 4 || hanCount >= 2
        case .korean:
            if kanaCount >= 2 || hanCount >= 2 || cyrillicCount >= 3 || thaiCount >= 3 || arabicCount >= 3 || hebrewCount >= 3 || otherForeignCount >= 3 {
                return true
            }
            if hangulCount >= 2 && (hangulCount * 3 >= (hangulCount + latinCount) || !hasEnglishGlueWords(proseOnly)) {
                return false
            }
            return latinCount >= 4
        case .russian, .ukrainian:
            if kanaCount >= 2 || hanCount >= 2 || hangulCount >= 2 || thaiCount >= 3 || arabicCount >= 3 || hebrewCount >= 3 || otherForeignCount >= 3 {
                return true
            }
            if cyrillicCount >= 2 && (cyrillicCount * 3 >= (cyrillicCount + latinCount) || !hasEnglishGlueWords(proseOnly)) {
                return false
            }
            return latinCount >= 4
        case .thai:
            if kanaCount >= 2 || hanCount >= 2 || hangulCount >= 2 || cyrillicCount >= 3 || arabicCount >= 3 || hebrewCount >= 3 || otherForeignCount >= 3 {
                return true
            }
            if thaiCount >= 2 && (thaiCount * 3 >= (thaiCount + latinCount) || !hasEnglishGlueWords(proseOnly)) {
                return false
            }
            return latinCount >= 4
        case .arabic:
            if kanaCount >= 2 || hanCount >= 2 || hangulCount >= 2 || cyrillicCount >= 3 || thaiCount >= 3 || hebrewCount >= 3 || otherForeignCount >= 3 {
                return true
            }
            if arabicCount >= 2 && (arabicCount * 3 >= (arabicCount + latinCount) || !hasEnglishGlueWords(proseOnly)) {
                return false
            }
            return latinCount >= 4
        case .hebrew:
            if kanaCount >= 2 || hanCount >= 2 || hangulCount >= 2 || cyrillicCount >= 3 || thaiCount >= 3 || arabicCount >= 3 || otherForeignCount >= 3 {
                return true
            }
            if hebrewCount >= 2 && (hebrewCount * 3 >= (hebrewCount + latinCount) || !hasEnglishGlueWords(proseOnly)) {
                return false
            }
            return latinCount >= 4
        case .turkish, .vietnamese, .brazilianPortuguese, .spanish, .german, .french, .indonesian, .italian, .polish, .malay, .otherNonEnglish:
            return latinCount >= 4 || hanCount >= 2 || kanaCount >= 2 || hangulCount >= 2 || cyrillicCount >= 3 || thaiCount >= 3 || arabicCount >= 3 || hebrewCount >= 3 || otherForeignCount >= 3
        }
    }

    private func detailCacheKey(kind: String, text: String) -> String {
        let clean = text.trimmingCharacters(in: .whitespacesAndNewlines)
        let digest = SHA256.hash(data: Data(clean.utf8))
        let hex = digest.prefix(16).map { String(format: "%02x", $0) }.joined()
        return "\(kind)|\(deviceLanguage.bcp47Tag)|\(hex)"
    }

    private func storeStepDetailCache(key: String, value: String) {
        if stepDetailCache[key] == nil {
            stepDetailCacheOrder.append(key)
        }
        stepDetailCache[key] = value
        if stepDetailCache.count > Self.stepDetailCacheMaxEntries {
            let dropCount = min(100, stepDetailCacheOrder.count)
            for k in stepDetailCacheOrder.prefix(dropCount) {
                stepDetailCache.removeValue(forKey: k)
            }
            stepDetailCacheOrder.removeFirst(dropCount)
        }
    }

    public func fetchTranslationLogs(
        limit: Int = 80,
        category: String = "",
        module: String = "",
        status: String = ""
    ) async {
        guard !AppSettings.shared.isDemoMode else { return }
        var queryItems: [(String, String)] = [("limit", "\(limit)")]
        if !category.isEmpty {
            queryItems.append(("category", category))
        }
        if !module.isEmpty {
            queryItems.append(("module", module))
        }
        if !status.isEmpty {
            queryItems.append(("status", status))
        }
        guard let req = makeRequest(path: "gateway/ai-assist/logs", queryItems: queryItems, method: "GET", timeout: 10.0) else { return }
        isLoadingTranslationLogs = true
        defer { isLoadingTranslationLogs = false }
        do {
            let (data, resp) = try await NetworkTransport.shared.send(request: req)
            if let http = resp as? HTTPURLResponse, (200...299).contains(http.statusCode),
               let decoded = try? JSONDecoder().decode(TranslationLogsResponse.self, from: data) {
                translationLogs = decoded.entries ?? []
                translationLogsTotal = decoded.total ?? translationLogs.count
                translationLogsByModule = decoded.byModule ?? [:]
            }
        } catch {}
    }

    public func clearTranslationLogs() async {
        guard !AppSettings.shared.isDemoMode else { return }
        guard let req = makeRequest(path: "gateway/ai-assist/logs", method: "DELETE", timeout: 10.0) else { return }
        do {
            let (_, resp) = try await NetworkTransport.shared.send(request: req)
            if let http = resp as? HTTPURLResponse, (200...299).contains(http.statusCode) {
                translationLogs = []
                translationLogsTotal = 0
                translationLogsByModule = [:]
            }
        } catch {}
    }

    private func manualReplyCacheKey(messageId: String, content: String) -> String {
        let clean = content.trimmingCharacters(in: .whitespacesAndNewlines)
        let digest = SHA256.hash(data: Data(clean.utf8))
        let hex = digest.prefix(16).map { String(format: "%02x", $0) }.joined()
        return "\(messageId)|\(deviceLanguage.bcp47Tag)|\(hex)"
    }

    private func storeManualAgentReplyCache(key: String, value: String) {
        if manualAgentReplyCache[key] == nil {
            manualAgentReplyCacheOrder.append(key)
        }
        manualAgentReplyCache[key] = value
        if manualAgentReplyCache.count > Self.manualAgentReplyCacheMaxEntries {
            let dropCount = min(20, manualAgentReplyCacheOrder.count)
            for k in manualAgentReplyCacheOrder.prefix(dropCount) {
                manualAgentReplyCache.removeValue(forKey: k)
            }
            manualAgentReplyCacheOrder.removeFirst(dropCount)
        }
    }

    /// Returns a previously user-triggered manual translation for a specific agent reply message.
    /// Untouched bubbles never consult shared step-detail caches automatically.
    public func cachedManualAgentReplyTranslation(messageId: String, content: String) -> String? {
        guard isManualTranslateAvailable else { return nil }
        return manualAgentReplyCache[manualReplyCacheKey(messageId: messageId, content: content)]
    }

    public func cachedStepDetailTranslation(kind: String, text: String) -> String? {
        stepDetailCache[detailCacheKey(kind: kind, text: text)]
    }

    /// Translates an array of `(id, kind, text)` on demand when the user expands a step/thinking block or explicitly triggers manual translation.
    /// Hits local SHA-256 memory cache first and chunks uncached items safely within gateway payload caps.
    public func translateStepDetailsOnDemand(
        items: [(id: String, kind: String, text: String)],
        force: Bool = false,
        sourceModule: String? = nil,
        cascadeId: String? = nil,
        allowAnyContentGate: Bool = false,
        allowLiveStatusGate: Bool = false,
        allowSwarmGate: Bool = false,
        allowVoiceSummaryGate: Bool = false,
        allowManualGate: Bool = false
    ) async -> [String: String] {
        let gateOpen: Bool = {
            if allowManualGate { return isManualTranslateAvailable }
            if allowVoiceSummaryGate { return isVoiceSummaryTranslateActive }
            if allowSwarmGate { return isSwarmTranslateActive }
            if allowLiveStatusGate { return isLiveStatusTranslateActive }
            return allowAnyContentGate ? isAnyContentTranslateActive : isStepDetailTranslateActive
        }()
        guard gateOpen else { return [:] }

        let now = Date()
        var resolved: [String: String] = [:]
        var uncachedEntries: [(id: String, extraIds: [String], kind: String, text: String, cacheKey: String)] = []
        var uncachedIndexByKey: [String: Int] = [:]
        var awaitingEntries: [(id: String, cacheKey: String, task: Task<Void, Never>)] = []

        for entry in items {
            let clean = entry.text.trimmingCharacters(in: .whitespacesAndNewlines)
            guard Self.needsStepDetailTranslation(clean) else { continue }
            let cKey = detailCacheKey(kind: entry.kind, text: clean)
            if !force, let hit = stepDetailCache[cKey] {
                resolved[entry.id] = hit
                continue
            }
            if !force {
                if let failUntil = stepDetailFailedUntil[cKey], now < failUntil {
                    continue
                }
                if let inflight = stepDetailInFlightTasks[cKey] {
                    awaitingEntries.append((id: entry.id, cacheKey: cKey, task: inflight))
                    continue
                }
            }
            if let idx = uncachedIndexByKey[cKey] {
                uncachedEntries[idx].extraIds.append(entry.id)
            } else {
                uncachedIndexByKey[cKey] = uncachedEntries.count
                uncachedEntries.append((id: entry.id, extraIds: [], kind: entry.kind, text: clean, cacheKey: cKey))
            }
        }

        if !uncachedEntries.isEmpty {
            // Pack up to 12 items / 4200 chars per request to minimize prompt-header & RPC overhead.
            var chunks: [[(id: String, extraIds: [String], kind: String, text: String, cacheKey: String)]] = []
            var curChunk: [(id: String, extraIds: [String], kind: String, text: String, cacheKey: String)] = []
            var curChars = 0
            for item in uncachedEntries {
                let len = item.text.count
                if !curChunk.isEmpty && (curChunk.count >= Self.stepDetailChunkMaxItems || curChars + len > Self.stepDetailChunkMaxChars) {
                    chunks.append(curChunk)
                    curChunk = []
                    curChars = 0
                }
                curChunk.append(item)
                curChars += len
            }
            if !curChunk.isEmpty {
                chunks.append(curChunk)
            }

            struct TranslateResp: Decodable {
                let translations: [String: String]?
            }

            let targetLangTag = deviceLanguage.bcp47Tag
            let keysOwned = uncachedEntries.map(\.cacheKey)
            let batchTask = Task { @MainActor in
                defer {
                    for k in keysOwned {
                        self.stepDetailInFlightTasks.removeValue(forKey: k)
                    }
                    if self.stepDetailFailedUntil.count > 800 {
                        let pruneNow = Date()
                        self.stepDetailFailedUntil = self.stepDetailFailedUntil.filter { $0.value > pruneNow }
                    }
                }
                for chunk in chunks {
                    let stillOpen: Bool = {
                        if allowManualGate { return self.isManualTranslateAvailable }
                        if allowVoiceSummaryGate { return self.isVoiceSummaryTranslateActive }
                        if allowSwarmGate { return self.isSwarmTranslateActive }
                        if allowLiveStatusGate { return self.isLiveStatusTranslateActive }
                        return allowAnyContentGate ? self.isAnyContentTranslateActive : self.isStepDetailTranslateActive
                    }()
                    guard !Task.isCancelled, stillOpen else { break }
                    guard var req = self.makeRequest(path: "gateway/ai-assist/translate", method: "POST", timeout: 24.0) else {
                        break
                    }
                    let reqItems: [[String: String]] = chunk.map { entry in
                        ["id": entry.id, "kind": entry.kind, "text": entry.text]
                    }
                    var payload: [String: Any] = [
                        "items": reqItems,
                        "targetLang": targetLangTag,
                        "force": force,
                        "client": "ios"
                    ]
                    if let sourceModule, !sourceModule.isEmpty {
                        payload["sourceModule"] = sourceModule
                    }
                    if let cascadeId, !cascadeId.isEmpty {
                        payload["cascadeId"] = cascadeId
                    }
                    guard let bodyData = try? JSONSerialization.data(withJSONObject: payload) else { continue }
                    req.setValue("application/json", forHTTPHeaderField: "Content-Type")
                    req.httpBody = bodyData

                    var decodedMap: [String: String]? = nil
                    do {
                        let (data, resp) = try await NetworkTransport.shared.send(request: req)
                        guard !Task.isCancelled else { break }
                        if let http = resp as? HTTPURLResponse, (200...299).contains(http.statusCode),
                           let decoded = try? JSONDecoder().decode(TranslateResp.self, from: data) {
                            decodedMap = decoded.translations ?? [:]
                        }
                    } catch {
                        // Transient translation error; record short client-side negative backoff below.
                    }

                    guard !Task.isCancelled else { break }
                    let failExp = Date().addingTimeInterval(Self.stepDetailFailBackoffSeconds)
                    for entry in chunk {
                        if let rawTr = decodedMap?[entry.id] {
                            let cleanTr = rawTr.trimmingCharacters(in: .whitespacesAndNewlines)
                            if !cleanTr.isEmpty {
                                self.storeStepDetailCache(key: entry.cacheKey, value: cleanTr)
                                self.stepDetailFailedUntil.removeValue(forKey: entry.cacheKey)
                                continue
                            }
                        }
                        self.stepDetailFailedUntil[entry.cacheKey] = failExp
                    }
                }
            }

            for k in keysOwned {
                stepDetailInFlightTasks[k] = batchTask
            }
            await batchTask.value
            for entry in uncachedEntries {
                if let hit = stepDetailCache[entry.cacheKey] {
                    resolved[entry.id] = hit
                    for extraId in entry.extraIds {
                        resolved[extraId] = hit
                    }
                }
            }
        }

        if !awaitingEntries.isEmpty {
            for a in awaitingEntries {
                await a.task.value
            }
            for a in awaitingEntries {
                if let hit = stepDetailCache[a.cacheKey] {
                    resolved[a.id] = hit
                }
            }
        }
        return resolved
    }

    private enum MarkdownLinePlan {
        case passthrough(String)
        case proseLine(prefix: String, id: String, core: String, original: String)
        case tableRow(indent: String, cells: [(id: String?, raw: String)], original: String)
    }

    private static func splitMarkdownPrefixAndCore(_ line: String) -> (prefix: String, core: String) {
        var idx = line.startIndex
        let end = line.endIndex

        func consumeSpaces() {
            while idx < end && (line[idx] == " " || line[idx] == "\t") {
                idx = line.index(after: idx)
            }
        }

        consumeSpaces()

        // Blockquotes: one or more leading `>` markers
        while idx < end && line[idx] == ">" {
            idx = line.index(after: idx)
            consumeSpaces()
        }

        // ATX Heading: `#`..`######` followed by space
        var hashEnd = idx
        var hashCount = 0
        while hashEnd < end && line[hashEnd] == "#" && hashCount < 6 {
            hashEnd = line.index(after: hashEnd)
            hashCount += 1
        }
        if hashCount > 0 && hashEnd < end && (line[hashEnd] == " " || line[hashEnd] == "\t") {
            idx = hashEnd
            consumeSpaces()
            return (String(line[..<idx]), String(line[idx...]))
        }

        // Unordered list (`- `, `* `, `+ `) + optional task checkbox (`[ ] `, `[x] `)
        if idx < end && (line[idx] == "-" || line[idx] == "*" || line[idx] == "+") {
            let next = line.index(after: idx)
            if next < end && (line[next] == " " || line[next] == "\t") {
                idx = next
                consumeSpaces()
                let rem = line[idx...]
                if rem.hasPrefix("[ ] ") || rem.hasPrefix("[x] ") || rem.hasPrefix("[X] ") {
                    idx = line.index(idx, offsetBy: 4)
                    consumeSpaces()
                }
                return (String(line[..<idx]), String(line[idx...]))
            }
        }

        // Ordered list (`1. ` or `1) `)
        var numEnd = idx
        var digitCount = 0
        while numEnd < end && line[numEnd].isNumber && digitCount < 6 {
            numEnd = line.index(after: numEnd)
            digitCount += 1
        }
        if digitCount > 0 && numEnd < end && (line[numEnd] == "." || line[numEnd] == ")") {
            let afterPunct = line.index(after: numEnd)
            if afterPunct < end && (line[afterPunct] == " " || line[afterPunct] == "\t") {
                idx = afterPunct
                consumeSpaces()
                return (String(line[..<idx]), String(line[idx...]))
            }
        }

        return (String(line[..<idx]), String(line[idx...]))
    }

    private static func buildMarkdownLinePlans(_ markdown: String) -> (plans: [MarkdownLinePlan], items: [(id: String, text: String)]) {
        let rawLines = markdown.components(separatedBy: "\n")
        var plans: [MarkdownLinePlan] = []
        plans.reserveCapacity(rawLines.count)
        var items: [(id: String, text: String)] = []

        var inFence = false
        var activeFence = ""
        var pendingPlainLines: [String] = []
        var pendingPlainOriginals: [String] = []
        var pendingPlainStartIdx = 0
        var pendingPlainChars = 0

        func flushPendingPlainParagraph() {
            guard !pendingPlainLines.isEmpty else { return }
            let joinedCore = pendingPlainLines.joined(separator: "\n")
            let joinedOrig = pendingPlainOriginals.joined(separator: "\n")
            let lid = "ln_\(pendingPlainStartIdx)"
            plans.append(.proseLine(prefix: "", id: lid, core: joinedCore, original: joinedOrig))
            items.append((id: lid, text: joinedCore))
            pendingPlainLines.removeAll(keepingCapacity: true)
            pendingPlainOriginals.removeAll(keepingCapacity: true)
            pendingPlainChars = 0
        }

        for (lineIdx, line) in rawLines.enumerated() {
            let trimmed = line.trimmingCharacters(in: .whitespaces)
            if trimmed.hasPrefix("```") || trimmed.hasPrefix("~~~") {
                flushPendingPlainParagraph()
                let marker = trimmed.hasPrefix("```") ? "```" : "~~~"
                if !inFence {
                    inFence = true
                    activeFence = marker
                } else if trimmed.hasPrefix(activeFence) {
                    inFence = false
                    activeFence = ""
                }
                plans.append(.passthrough(line))
                continue
            }
            if inFence || trimmed.isEmpty {
                flushPendingPlainParagraph()
                plans.append(.passthrough(line))
                continue
            }
            // Horizontal rules (`---`, `***`, `___`) or standalone Markdown images
            if trimmed.count >= 3
                && trimmed.allSatisfy({ $0 == "-" || $0 == "*" || $0 == "_" || $0 == " " })
                && !trimmed.contains(where: { $0.isLetter || $0.isNumber }) {
                flushPendingPlainParagraph()
                plans.append(.passthrough(line))
                continue
            }
            if trimmed.hasPrefix("![") && trimmed.hasSuffix(")") {
                flushPendingPlainParagraph()
                plans.append(.passthrough(line))
                continue
            }

            // Markdown table rows (`| col1 | col2 |`)
            if trimmed.hasPrefix("|") && trimmed.hasSuffix("|") && trimmed.count >= 3 {
                flushPendingPlainParagraph()
                let escaped = trimmed.replacingOccurrences(of: "\\|", with: "\u{E000}")
                var rawParts = escaped.split(separator: "|", omittingEmptySubsequences: false).map(String.init)
                if !rawParts.isEmpty { rawParts.removeFirst() }
                if !rawParts.isEmpty { rawParts.removeLast() }
                let isSeparator = !rawParts.isEmpty && rawParts.allSatisfy { part in
                    let s = part.trimmingCharacters(in: .whitespaces)
                    return !s.isEmpty && s.allSatisfy({ $0 == "-" || $0 == ":" || $0 == " " })
                }
                if isSeparator {
                    plans.append(.passthrough(line))
                    continue
                }
                let leadingIndent = String(line.prefix(while: { $0 == " " || $0 == "\t" }))
                var cellEntries: [(id: String?, raw: String)] = []
                var rowHasTranslatable = false
                for (colIdx, rawPart) in rawParts.enumerated() {
                    let restored = rawPart.replacingOccurrences(of: "\u{E000}", with: "\\|")
                    let cleanCell = restored.trimmingCharacters(in: .whitespaces)
                    if needsStepDetailTranslation(cleanCell) {
                        let cid = "tc_\(lineIdx)_\(colIdx)"
                        cellEntries.append((id: cid, raw: cleanCell))
                        items.append((id: cid, text: cleanCell))
                        rowHasTranslatable = true
                    } else {
                        cellEntries.append((id: nil, raw: cleanCell))
                    }
                }
                if rowHasTranslatable {
                    plans.append(.tableRow(indent: leadingIndent, cells: cellEntries, original: line))
                } else {
                    plans.append(.passthrough(line))
                }
                continue
            }

            let (prefix, core) = splitMarkdownPrefixAndCore(line)
            let cleanCore = core.trimmingCharacters(in: .whitespacesAndNewlines)
            if needsStepDetailTranslation(cleanCore) {
                // Coalesce consecutive plain prose lines (empty prefix) into a single paragraph item
                // so wrapped prose doesn't multiply JSON/token overhead line by line.
                if prefix.isEmpty {
                    if !pendingPlainLines.isEmpty && pendingPlainChars + cleanCore.count + 1 > 1200 {
                        flushPendingPlainParagraph()
                    }
                    if pendingPlainLines.isEmpty {
                        pendingPlainStartIdx = lineIdx
                    }
                    pendingPlainLines.append(cleanCore)
                    pendingPlainOriginals.append(line)
                    pendingPlainChars += cleanCore.count + 1
                } else {
                    flushPendingPlainParagraph()
                    let lid = "ln_\(lineIdx)"
                    plans.append(.proseLine(prefix: prefix, id: lid, core: cleanCore, original: line))
                    items.append((id: lid, text: cleanCore))
                }
            } else {
                flushPendingPlainParagraph()
                plans.append(.passthrough(line))
            }
        }
        flushPendingPlainParagraph()
        return (plans, items)
    }

    private static func assembleMarkdownPlans(_ plans: [MarkdownLinePlan], resolved: [String: String]) -> String? {
        var anyApplied = false
        var outLines: [String] = []
        outLines.reserveCapacity(plans.count)
        for plan in plans {
            switch plan {
            case .passthrough(let line):
                outLines.append(line)
            case .proseLine(let prefix, let id, _, let original):
                if let tr = resolved[id]?.trimmingCharacters(in: .whitespacesAndNewlines), !tr.isEmpty {
                    outLines.append(prefix + tr)
                    anyApplied = true
                } else {
                    outLines.append(original)
                }
            case .tableRow(let indent, let cells, let original):
                var rowApplied = false
                let rendered = cells.map { cell -> String in
                    if let cid = cell.id, let tr = resolved[cid]?.trimmingCharacters(in: .whitespacesAndNewlines), !tr.isEmpty {
                        rowApplied = true
                        return tr.replacingOccurrences(of: "|", with: "\\|")
                    }
                    return cell.raw
                }
                if rowApplied {
                    anyApplied = true
                    outLines.append("\(indent)| " + rendered.joined(separator: " | ") + " |")
                } else {
                    outLines.append(original)
                }
            }
        }
        return anyApplied ? outLines.joined(separator: "\n") : nil
    }

    /// Synchronous 0ms cache lookup for Markdown prose in execution steps (inline thoughts & Markdown artifacts),
    /// gated strictly by `stepDetailTranslateEnabled`.
    public func cachedMarkdownProseTranslation(_ markdown: String, kind: String = "artifact") -> String? {
        guard isStepDetailTranslateActive else { return nil }
        let (plans, items) = Self.buildMarkdownLinePlans(markdown)
        guard !items.isEmpty else { return nil }
        var resolved: [String: String] = [:]
        for item in items {
            if let hit = cachedStepDetailTranslation(kind: kind, text: item.text) {
                resolved[item.id] = hit
            }
        }
        guard !resolved.isEmpty else { return nil }
        return Self.assembleMarkdownPlans(plans, resolved: resolved)
    }

    /// Translates Markdown prose line-by-line / cell-by-cell for inline thoughts & Markdown artifacts
    /// while preserving fenced code blocks, headings, lists, and table layout. Gated strictly by `stepDetailTranslateEnabled`.
    public func translateMarkdownProseOnDemand(
        _ markdown: String,
        kind: String = "artifact",
        sourceModule: String,
        cascadeId: String? = nil,
        force: Bool = false
    ) async -> String? {
        guard isStepDetailTranslateActive else { return nil }
        let (plans, items) = Self.buildMarkdownLinePlans(markdown)
        guard !items.isEmpty else { return nil }
        let reqItems = items.map { (id: $0.id, kind: kind, text: $0.text) }
        let resolved = await translateStepDetailsOnDemand(
            items: reqItems,
            force: force,
            sourceModule: sourceModule,
            cascadeId: cascadeId
        )
        guard !resolved.isEmpty else { return nil }
        return Self.assembleMarkdownPlans(plans, resolved: resolved)
    }

    /// Explicit user-triggered translation for a single agent reply bubble ("翻译此条").
    /// Never runs automatically; persists per-(messageId, content) in memory so scroll recycling preserves the user's choice.
    public func translateAgentReplyManually(
        _ markdown: String,
        messageId: String,
        cascadeId: String? = nil
    ) async -> String? {
        guard isManualTranslateAvailable else { return nil }
        let key = manualReplyCacheKey(messageId: messageId, content: markdown)
        if let hit = manualAgentReplyCache[key], !hit.isEmpty {
            return hit
        }
        let (plans, items) = Self.buildMarkdownLinePlans(markdown)
        guard !items.isEmpty else { return nil }
        let reqItems = items.map { (id: $0.id, kind: "manual_reply", text: $0.text) }
        let resolved = await translateStepDetailsOnDemand(
            items: reqItems,
            force: false,
            sourceModule: "ios.agent_reply_manual",
            cascadeId: cascadeId,
            allowManualGate: true
        )
        guard !resolved.isEmpty,
              let assembled = Self.assembleMarkdownPlans(plans, resolved: resolved),
              !assembled.isEmpty else {
            return nil
        }
        storeManualAgentReplyCache(key: key, value: assembled)
        return assembled
    }

    /// Synchronous 0ms cache lookup for Swarm board Markdown posts gated strictly by `swarmTranslateEnabled`.
    public func cachedSwarmMarkdownTranslation(_ markdown: String, kind: String = "swarm_board") -> String? {
        guard isSwarmTranslateActive else { return nil }
        let (plans, items) = Self.buildMarkdownLinePlans(markdown)
        guard !items.isEmpty else { return nil }
        var resolved: [String: String] = [:]
        for item in items {
            if let hit = cachedStepDetailTranslation(kind: kind, text: item.text) {
                resolved[item.id] = hit
            }
        }
        guard !resolved.isEmpty else { return nil }
        return Self.assembleMarkdownPlans(plans, resolved: resolved)
    }

    /// Translates Swarm board Markdown posts on demand while preserving fenced code blocks, tables, lists, and @mentions.
    public func translateSwarmMarkdownOnDemand(
        _ markdown: String,
        kind: String = "swarm_board",
        sourceModule: String = "ios.swarm_board",
        cascadeId: String? = nil,
        force: Bool = false
    ) async -> String? {
        guard isSwarmTranslateActive else { return nil }
        let (plans, items) = Self.buildMarkdownLinePlans(markdown)
        guard !items.isEmpty else { return nil }
        let reqItems = items.map { (id: $0.id, kind: kind, text: $0.text) }
        let resolved = await translateStepDetailsOnDemand(
            items: reqItems,
            force: force,
            sourceModule: sourceModule,
            cascadeId: cascadeId,
            allowSwarmGate: true
        )
        guard !resolved.isEmpty else { return nil }
        return Self.assembleMarkdownPlans(plans, resolved: resolved)
    }

    /// Translates a short single Swarm text snippet (e.g. fallback member preview or stall banner) on demand.
    public func translateSwarmTextOnDemand(
        _ text: String,
        kind: String = "swarm",
        sourceModule: String = "ios.swarm_member",
        cascadeId: String? = nil,
        force: Bool = false
    ) async -> String? {
        guard isSwarmTranslateActive else { return nil }
        let clean = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard Self.needsStepDetailTranslation(clean) else { return nil }
        let resolved = await translateStepDetailsOnDemand(
            items: [(id: "s0", kind: kind, text: clean)],
            force: force,
            sourceModule: sourceModule,
            cascadeId: cascadeId,
            allowSwarmGate: true
        )
        return resolved["s0"]
    }

    /// Synchronous 0ms cache lookup for a voice call summary sentence/bullet gated strictly by `voiceSummaryTranslateEnabled`.
    public func cachedVoiceSummaryTranslation(_ text: String) -> String? {
        guard isVoiceSummaryTranslateActive else { return nil }
        let clean = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !clean.isEmpty else { return nil }
        return cachedStepDetailTranslation(kind: "voice_summary", text: clean)
    }

    /// Lazily translates voice call summary lead + bullet points in a single batch call when the user expands a voice call bubble.
    public func translateVoiceSummaryOnDemand(
        lead: String?,
        points: [String],
        sourceModule: String = "ios.voice_summary_expand",
        cascadeId: String? = nil,
        force: Bool = false
    ) async -> (lead: String?, points: [String: String]) {
        guard isVoiceSummaryTranslateActive else { return (nil, [:]) }
        var reqItems: [(id: String, kind: String, text: String)] = []
        if let rawLead = lead?.trimmingCharacters(in: .whitespacesAndNewlines),
           !rawLead.isEmpty,
           Self.needsStepDetailTranslation(rawLead) {
            reqItems.append((id: "lead", kind: "voice_summary", text: rawLead))
        }
        var pointById: [(id: String, orig: String)] = []
        for (idx, pt) in points.enumerated() {
            let clean = pt.trimmingCharacters(in: .whitespacesAndNewlines)
            if !clean.isEmpty && Self.needsStepDetailTranslation(clean) {
                let id = "pt_\(idx)"
                reqItems.append((id: id, kind: "voice_summary", text: clean))
                pointById.append((id: id, orig: clean))
            }
        }
        guard !reqItems.isEmpty else { return (nil, [:]) }
        let resolved = await translateStepDetailsOnDemand(
            items: reqItems,
            force: force,
            sourceModule: sourceModule,
            cascadeId: cascadeId,
            allowVoiceSummaryGate: true
        )
        var translatedPoints: [String: String] = [:]
        for entry in pointById {
            if let tr = resolved[entry.id], !tr.isEmpty {
                translatedPoints[entry.orig] = tr
            }
        }
        return (resolved["lead"], translatedPoints)
    }

    public func setNextPromptEnabled(_ enabled: Bool) async {
        let prev = prefs
        var next = prefs
        next.nextPromptEnabled = enabled
        await patchPrefs(optimistic: next, previous: prev, body: ["nextPromptEnabled": enabled])
    }

    public func setPostCompactRehydrateEnabled(_ enabled: Bool) async {
        let prev = prefs
        var next = prefs
        next.postCompactRehydrateEnabled = enabled
        await patchPrefs(optimistic: next, previous: prev, body: ["postCompactRehydrateEnabled": enabled])
    }

    public func setPostCompactRehydrateScope(_ scope: String, paths: [String]) async {
        let normalized = (scope == "include" || scope == "exclude") ? scope : "all"
        if !isFlushingRehydrateScope {
            rehydrateScopeCommittedPrefs = prefs
        }
        var optimistic = prefs
        optimistic.postCompactRehydrateScope = normalized == "all" ? nil : normalized
        optimistic.postCompactRehydratePaths = paths.isEmpty ? nil : paths
        self.prefs = optimistic
        self.syncError = nil
        pendingRehydrateScopeUpdate = (scope: normalized, paths: paths)

        guard !isFlushingRehydrateScope else { return }
        isFlushingRehydrateScope = true
        defer {
            isFlushingRehydrateScope = false
            rehydrateScopeCommittedPrefs = nil
        }

        while let queued = pendingRehydrateScopeUpdate {
            pendingRehydrateScopeUpdate = nil
            let body: [String: Any] = [
                "postCompactRehydrateScope": queued.scope,
                "postCompactRehydratePaths": queued.paths,
            ]
            guard var req = makeRequest(path: "gateway/ai-assist/prefs", method: "POST", timeout: 8.0),
                  let data = try? JSONSerialization.data(withJSONObject: body) else {
                break
            }
            req.setValue("application/json", forHTTPHeaderField: "Content-Type")
            req.httpBody = data

            do {
                let (respData, resp) = try await NetworkTransport.shared.send(request: req)
                if let http = resp as? HTTPURLResponse, (200...299).contains(http.statusCode),
                   let decoded = try? JSONDecoder().decode(AIAssistStatusPayload.self, from: respData) {
                    applyStatus(decoded)
                    rehydrateScopeCommittedPrefs = self.prefs
                    if let nextQueued = pendingRehydrateScopeUpdate {
                        var nextOptimistic = self.prefs
                        nextOptimistic.postCompactRehydrateScope = nextQueued.scope == "all" ? nil : nextQueued.scope
                        nextOptimistic.postCompactRehydratePaths = nextQueued.paths.isEmpty ? nil : nextQueued.paths
                        self.prefs = nextOptimistic
                    }
                } else {
                    struct ErrorBody: Decodable { let error: String? }
                    let errMsg: String
                    if let parsed = try? JSONDecoder().decode(ErrorBody.self, from: respData),
                       let msg = parsed.error, !msg.isEmpty {
                        errMsg = msg
                    } else {
                        errMsg = String(localized: "同步失败，请稍后重试")
                    }
                    if pendingRehydrateScopeUpdate == nil {
                        if let committed = rehydrateScopeCommittedPrefs {
                            self.prefs = committed
                        }
                        self.syncError = errMsg
                        break
                    }
                }
            } catch {
                if pendingRehydrateScopeUpdate == nil {
                    if let committed = rehydrateScopeCommittedPrefs {
                        self.prefs = committed
                    }
                    self.syncError = String(localized: "同步失败，请检查网关连接")
                    break
                }
            }
        }
    }

    /// Saves custom engine mode / endpoint / model / API key, optionally running a live connectivity check.
    /// Pass `newApiKey: nil` to preserve any already-saved key on the gateway, or `""` to explicitly clear it.
    @discardableResult
    public func updateCustomEngine(
        target: AIAssistChannelTarget = .assist,
        followPrimary: Bool = false,
        mode: AIAssistEngineMode,
        baseURL: String,
        model: String,
        newApiKey: String?,
        testConnection: Bool = false
    ) async -> Bool {
        if target == .translation && engineSchemaVersion < 2 && !followPrimary {
            self.syncError = String(localized: "当前宿主机网关版本较旧，暂不支持独立配置翻译通道；请先升级宿主机网关，或在「智能辅助」中配置主引擎。")
            return false
        }
        let prev = prefs
        var next = prefs
        var body: [String: Any] = [:]

        if target == .translation {
            if followPrimary {
                next.translateEngineMode = nil
                body["translateEngineMode"] = "inherit"
            } else if mode == .builtin {
                next.translateEngineMode = mode.rawValue
                body["translateEngineMode"] = mode.rawValue
            } else {
                let spec = providerSpec(for: mode)
                let usesBaseUrl = spec?.effectiveUsesBaseUrl ?? !mode.isFreeMachine
                let usesModel = spec?.effectiveUsesModel ?? !mode.isTranslationOnly
                let acceptsApiKey = spec?.effectiveAcceptsApiKey ?? !mode.isFreeMachine
                let requiresApiKey = spec?.effectiveRequiresApiKey ?? (acceptsApiKey && mode != .deeplx && mode != .libretranslate)
                let isTranslationOnly = spec?.isTranslationOnly ?? mode.isTranslationOnly

                var effectiveBaseURL = baseURL.trimmingCharacters(in: .whitespacesAndNewlines)
                let isClearingKey = (newApiKey != nil && newApiKey!.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                if mode == .deepl && isClearingKey && effectiveBaseURL.isEmpty {
                    let activeURL = (!prefs.translateFollowsPrimary && prefs.resolvedTranslateEngineMode == .deepl)
                        ? (prefs.translateCustomBaseUrl ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                        : ""
                    if !activeURL.isEmpty {
                        effectiveBaseURL = activeURL
                    } else {
                        let slot = clearKeySlotKey(mode: .deepl, baseURL: "")
                        let parts = slot.split(separator: "|", maxSplits: 1)
                        effectiveBaseURL = parts.count == 2 ? String(parts[1]) : "https://api.deepl.com"
                    }
                }

                if isTranslationOnly {
                    let missingURL = usesBaseUrl && (spec?.defaultBaseUrl ?? "").trimmingCharacters(in: .whitespacesAndNewlines).isEmpty && effectiveBaseURL.isEmpty
                    let missingKey = requiresApiKey && newApiKey == nil && savedMaskedKey(for: mode, baseURL: effectiveBaseURL, target: .translation, useActiveFallback: false) == nil
                    if missingURL || missingKey {
                        let providerName = spec?.name ?? mode.displayTitle
                        let fieldLabel = missingURL ? "Base URL" : "API Key"
                        self.lastTestSucceeded = false
                        self.lastTestMessage = "\(providerName) · \(fieldLabel) · \(String(localized: "必填"))"
                        return false
                    }
                }

                next.translateEngineMode = mode.rawValue
                body["translateEngineMode"] = mode.rawValue
                if usesBaseUrl {
                    next.translateCustomBaseUrl = effectiveBaseURL
                    body["translateCustomBaseUrl"] = effectiveBaseURL
                } else {
                    next.translateCustomBaseUrl = ""
                }
                if usesModel {
                    let trimmedModel = model.trimmingCharacters(in: .whitespacesAndNewlines)
                    next.translateCustomModel = trimmedModel
                    body["translateCustomModel"] = trimmedModel
                } else {
                    next.translateCustomModel = ""
                }
                if acceptsApiKey, let key = newApiKey {
                    body["translateCustomApiKey"] = key.trimmingCharacters(in: .whitespacesAndNewlines)
                }
            }
            if testConnection {
                body["testTarget"] = "translate"
            }
        } else {
            if mode == .builtin {
                next.engineMode = mode.rawValue
                body["engineMode"] = mode.rawValue
            } else {
                next.engineMode = mode.rawValue
                next.customBaseUrl = baseURL.trimmingCharacters(in: .whitespacesAndNewlines)
                next.customModel = model.trimmingCharacters(in: .whitespacesAndNewlines)
                body["engineMode"] = mode.rawValue
                body["customBaseUrl"] = next.customBaseUrl ?? ""
                body["customModel"] = next.customModel ?? ""
                if let key = newApiKey {
                    body["customApiKey"] = key.trimmingCharacters(in: .whitespacesAndNewlines)
                }
            }
            if testConnection {
                body["testTarget"] = "assist"
            }
        }

        if testConnection {
            body["testConnection"] = true
            isTestingConnection = true
        }
        lastTestSucceeded = nil
        lastTestMessage = nil
        defer {
            if testConnection {
                isTestingConnection = false
            }
        }
        return await patchPrefs(
            optimistic: next,
            previous: prev,
            body: body,
            timeout: testConnection ? 22.0 : 8.0
        )
    }

    @discardableResult
    private func patchPrefs(
        optimistic: AIAssistPrefsPayload,
        previous: AIAssistPrefsPayload,
        body: [String: Any],
        timeout: TimeInterval = 8.0
    ) async -> Bool {
        self.prefs = optimistic
        self.syncError = nil

        guard var req = makeRequest(path: "gateway/ai-assist/prefs", method: "POST", timeout: timeout) else { return false }
        guard let data = try? JSONSerialization.data(withJSONObject: body) else { return false }
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.httpBody = data

        do {
            let (respData, resp) = try await NetworkTransport.shared.send(request: req)
            if let http = resp as? HTTPURLResponse, (200...299).contains(http.statusCode),
               let decoded = try? JSONDecoder().decode(AIAssistStatusPayload.self, from: respData) {
                applyStatus(decoded)
                return true
            } else {
                self.prefs = previous
                struct ErrorBody: Decodable { let error: String? }
                if let parsed = try? JSONDecoder().decode(ErrorBody.self, from: respData),
                   let msg = parsed.error, !msg.isEmpty {
                    self.syncError = msg
                } else {
                    self.syncError = String(localized: "同步失败，请稍后重试")
                }
                return false
            }
        } catch {
            self.prefs = previous
            self.syncError = String(localized: "同步失败，请检查网关连接")
            return false
        }
    }
}
