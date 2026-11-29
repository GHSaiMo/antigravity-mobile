import Foundation
import Observation

public enum AIAssistEngineMode: String, CaseIterable, Codable, Equatable, Sendable {
    case builtin = "builtin"
    case gemini = "gemini"
    case openai = "openai"
    case anthropic = "anthropic"

    public static func from(_ raw: String?) -> AIAssistEngineMode {
        switch (raw ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
        case "gemini", "google":
            return .gemini
        case "openai", "openai-compatible", "compatible":
            return .openai
        case "anthropic", "claude":
            return .anthropic
        default:
            return .builtin
        }
    }

    public var displayTitle: String {
        switch self {
        case .builtin:
            return String(localized: "Antigravity 内置（默认）")
        case .gemini:
            return String(localized: "Gemini 官方 API")
        case .openai:
            return String(localized: "OpenAI 兼容接口")
        case .anthropic:
            return String(localized: "Anthropic Claude API")
        }
    }

    public var defaultBaseURLPlaceholder: String {
        switch self {
        case .builtin:
            return ""
        case .gemini:
            return "https://generativelanguage.googleapis.com"
        case .openai:
            return "https://api.openai.com/v1"
        case .anthropic:
            return "https://api.anthropic.com"
        }
    }

    public var defaultModelPlaceholder: String {
        switch self {
        case .builtin:
            return "gemini-3.5-flash-lite"
        case .gemini:
            return "gemini-2.5-flash-lite"
        case .openai:
            return "gpt-4o-mini"
        case .anthropic:
            return "claude-3-5-haiku-latest"
        }
    }
}

public struct AIAssistPrefsPayload: Codable, Equatable, Sendable {
    public var titleTranslateEnabled: Bool
    public var titleTranslateLang: String?
    public var titleTranslateLangName: String?
    public var stepPlanTranslateEnabled: Bool
    public var focusTranslateEnabled: Bool
    public var nextPromptEnabled: Bool
    public var postCompactRehydrateEnabled: Bool
    public var engineMode: String?
    public var customBaseUrl: String?
    public var customModel: String?

    public static let defaultValue = AIAssistPrefsPayload(
        titleTranslateEnabled: false,
        titleTranslateLang: nil,
        titleTranslateLangName: nil,
        stepPlanTranslateEnabled: false,
        focusTranslateEnabled: false,
        nextPromptEnabled: false,
        postCompactRehydrateEnabled: false,
        engineMode: nil,
        customBaseUrl: nil,
        customModel: nil
    )

    public init(
        titleTranslateEnabled: Bool = false,
        titleTranslateLang: String? = nil,
        titleTranslateLangName: String? = nil,
        stepPlanTranslateEnabled: Bool = false,
        focusTranslateEnabled: Bool = false,
        nextPromptEnabled: Bool = false,
        postCompactRehydrateEnabled: Bool = false,
        engineMode: String? = nil,
        customBaseUrl: String? = nil,
        customModel: String? = nil
    ) {
        self.titleTranslateEnabled = titleTranslateEnabled
        self.titleTranslateLang = titleTranslateLang
        self.titleTranslateLangName = titleTranslateLangName
        self.stepPlanTranslateEnabled = stepPlanTranslateEnabled
        self.focusTranslateEnabled = focusTranslateEnabled
        self.nextPromptEnabled = nextPromptEnabled
        self.postCompactRehydrateEnabled = postCompactRehydrateEnabled
        self.engineMode = engineMode
        self.customBaseUrl = customBaseUrl
        self.customModel = customModel
    }

    enum CodingKeys: String, CodingKey {
        case titleTranslateEnabled, titleTranslateLang, titleTranslateLangName
        case stepPlanTranslateEnabled, focusTranslateEnabled
        case nextPromptEnabled, postCompactRehydrateEnabled
        case engineMode, customBaseUrl, customModel
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        self.titleTranslateEnabled = try c.decodeIfPresent(Bool.self, forKey: .titleTranslateEnabled) ?? false
        self.titleTranslateLang = try c.decodeIfPresent(String.self, forKey: .titleTranslateLang)
        self.titleTranslateLangName = try c.decodeIfPresent(String.self, forKey: .titleTranslateLangName)
        self.stepPlanTranslateEnabled = try c.decodeIfPresent(Bool.self, forKey: .stepPlanTranslateEnabled) ?? false
        self.focusTranslateEnabled = try c.decodeIfPresent(Bool.self, forKey: .focusTranslateEnabled) ?? false
        self.nextPromptEnabled = try c.decodeIfPresent(Bool.self, forKey: .nextPromptEnabled) ?? false
        self.postCompactRehydrateEnabled = try c.decodeIfPresent(Bool.self, forKey: .postCompactRehydrateEnabled) ?? false
        self.engineMode = try c.decodeIfPresent(String.self, forKey: .engineMode)
        self.customBaseUrl = try c.decodeIfPresent(String.self, forKey: .customBaseUrl)
        self.customModel = try c.decodeIfPresent(String.self, forKey: .customModel)
    }

    public var resolvedEngineMode: AIAssistEngineMode {
        AIAssistEngineMode.from(engineMode)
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
}

public struct AIAssistRemoteModelItem: Codable, Equatable, Identifiable, Sendable {
    public let id: String
    public let name: String?

    public var displayName: String {
        let trimmed = (name ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        return trimmed.isEmpty ? id : trimmed
    }
}

public struct AIAssistStatusPayload: Codable, Equatable, Sendable {
    public let prefs: AIAssistPrefsPayload
    public let modelId: String?
    public let modelName: String?
    public let resolvedLang: String?
    public let resolvedLangName: String?
    public let available: Bool?
    public let rehydrateHookInstalled: Bool?
    public let hasCustomApiKey: Bool?
    public let maskedApiKey: String?
    public let usingCustomEngine: Bool?
    public let providers: [AIAssistProviderSpec]?
    public let testOk: Bool?
    public let testMessage: String?
    public let testLatencyMs: Int64?
}

/// Resolves the device's true preferred OS/app language for adaptive Smart Translation UX:
/// - English (`en*`): Smart Translation module is hidden.
/// - Chinese (`zh-Hans` / `zh-Hant`) & Japanese (`ja`): native localized menu.
/// - All other non-English languages (e.g. `pt-BR`, `ko`, `es`, `fr`): English menu dynamically naming the user's language.
public struct DeviceTitleTargetLanguage: Equatable, Sendable {
    public enum Kind: Equatable, Sendable {
        case english
        case simplifiedChinese
        case traditionalChinese
        case japanese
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

        let baseCode = lower.split(separator: "-").first.map(String.init) ?? lower
        let englishLocale = Locale(identifier: "en")
        let displayName = englishLocale.localizedString(forLanguageCode: baseCode)
            ?? englishLocale.localizedString(forIdentifier: raw)
            ?? raw
        let cleaned = displayName.isEmpty ? raw : (displayName.prefix(1).uppercased() + displayName.dropFirst())
        return DeviceTitleTargetLanguage(kind: .otherNonEnglish, bcp47Tag: raw.isEmpty ? baseCode : raw, englishDisplayName: cleaned)
    }
}

/// Canonical 4-language UI locale resolver aligned with the cross-platform wire contract:
/// - `zh-Hant` / `zh-TW` / `zh-HK` / `zh-MO` -> `.zhHant`
/// - `zh-Hans` / `zh-CN` / `zh-SG` / bare `zh` -> `.zhHans`
/// - `ja*` -> `.ja`
/// - others -> `.en`
public enum AppUILanguage: String, Equatable, Sendable {
    case zhHans = "zh-Hans"
    case zhHant = "zh-Hant"
    case en = "en"
    case ja = "ja"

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
}

@Observable
@MainActor
public final class AIAssistManager {
    public static let shared = AIAssistManager()

    public private(set) var prefs: AIAssistPrefsPayload = .defaultValue
    public private(set) var modelName: String = "Gemini 3.5 Flash Lite"
    public private(set) var resolvedLangName: String = ""
    public private(set) var isAvailable: Bool = true
    public private(set) var rehydrateHookInstalled: Bool = false
    public private(set) var hasCustomApiKey: Bool = false
    public private(set) var maskedApiKey: String = ""
    public private(set) var usingCustomEngine: Bool = false
    public private(set) var providers: [AIAssistProviderSpec] = []
    public private(set) var remoteModels: [AIAssistRemoteModelItem] = []
    public private(set) var isFetchingRemoteModels: Bool = false
    public private(set) var remoteModelsError: String? = nil
    public private(set) var isLoading: Bool = false
    public private(set) var isTestingConnection: Bool = false
    public private(set) var syncError: String? = nil
    public private(set) var lastTestSucceeded: Bool? = nil
    public private(set) var lastTestMessage: String? = nil

    private init() {}

    public func providerSpec(for mode: AIAssistEngineMode) -> AIAssistProviderSpec? {
        if let hit = providers.first(where: { $0.id.lowercased() == mode.rawValue }) {
            return hit
        }
        return Self.fallbackProviderSpec(for: mode)
    }

    /// Minimal compatibility fallback when paired with an older gateway that does not yet dispatch `providers`.
    private static func fallbackProviderSpec(for mode: AIAssistEngineMode) -> AIAssistProviderSpec {
        AIAssistProviderSpec(
            id: mode.rawValue,
            name: mode.displayTitle,
            defaultBaseUrl: mode.defaultBaseURLPlaceholder,
            defaultModel: mode.defaultModelPlaceholder,
            keyPlaceholder: mode == .gemini ? "AIzaSy..." : (mode == .anthropic ? "sk-ant-..." : "sk-..."),
            recommendedModels: mode == .builtin ? [] : [mode.defaultModelPlaceholder],
            endpointPresets: nil,
            supportsModelFetch: mode != .builtin,
            requiresApiKey: mode != .builtin
        )
    }

    public var deviceLanguage: DeviceTitleTargetLanguage {
        DeviceTitleTargetLanguage.current()
    }

    public var shouldShowSmartTranslation: Bool {
        deviceLanguage.shouldShowSmartTranslation
    }

    public var summaryText: String {
        let showTrans = shouldShowSmartTranslation
        let titleOn = showTrans && prefs.titleTranslateEnabled
        let stepOn = showTrans && prefs.stepPlanTranslateEnabled
        let focusOn = showTrans && prefs.focusTranslateEnabled
        let nextOn = prefs.nextPromptEnabled
        let rehydrateOn = prefs.postCompactRehydrateEnabled
        let count = [titleOn, stepOn, focusOn, nextOn, rehydrateOn].filter { $0 }.count
        if count >= 2 {
            return String(localized: "已开启 \(count) 项")
        }
        if titleOn {
            return String(localized: "标题翻译")
        }
        if stepOn {
            return String(localized: "步骤翻译")
        }
        if focusOn {
            return String(localized: "状态翻译")
        }
        if nextOn {
            return String(localized: "提示词建议")
        }
        if rehydrateOn {
            return String(localized: "压缩回灌")
        }
        if usingCustomEngine {
            return String(localized: "自有 Key")
        }
        return String(localized: "已关闭")
    }

    private func makeRequest(path: String, method: String, timeout: TimeInterval = 10.0) -> URLRequest? {
        let settings = AppSettings.shared
        guard settings.isPaired, !settings.isDemoMode, let baseURL = settings.serverURL else { return nil }
        var req = URLRequest(url: baseURL.appendingPathComponent(path))
        req.httpMethod = method
        req.timeoutInterval = timeout
        if let authTok = KeychainHelper.shared.read(key: .deviceToken) ?? settings.deviceToken, !authTok.isEmpty {
            req.setValue("Bearer \(authTok)", forHTTPHeaderField: "Authorization")
            req.setValue(authTok, forHTTPHeaderField: "x-device-token")
        }
        return req
    }

    private func applyStatus(_ status: AIAssistStatusPayload) {
        self.prefs = status.prefs
        if let name = status.modelName, !name.isEmpty {
            self.modelName = name
        }
        self.resolvedLangName = status.resolvedLangName ?? ""
        self.isAvailable = status.available ?? true
        self.rehydrateHookInstalled = status.rehydrateHookInstalled ?? status.prefs.postCompactRehydrateEnabled
        self.hasCustomApiKey = status.hasCustomApiKey ?? false
        self.maskedApiKey = status.maskedApiKey ?? ""
        self.usingCustomEngine = status.usingCustomEngine ?? false
        if let dispatchedProviders = status.providers, !dispatchedProviders.isEmpty {
            self.providers = dispatchedProviders
        }
        if let testOk = status.testOk {
            self.lastTestSucceeded = testOk
            if let msg = status.testMessage, !msg.isEmpty {
                if let ms = status.testLatencyMs, testOk {
                    self.lastTestMessage = "\(msg) (\(ms)ms)"
                } else {
                    self.lastTestMessage = msg
                }
            }
        }
    }

    public func clearTestFeedback() {
        lastTestSucceeded = nil
        lastTestMessage = nil
    }

    public func clearRemoteModels() {
        remoteModels = []
        remoteModelsError = nil
    }

    /// Queries available models from the selected custom API provider via the local gateway
    /// (`POST /gateway/ai-assist/models`). Empty `apiKeyInput` transparently reuses the gateway's saved key.
    @discardableResult
    public func fetchRemoteModels(
        mode: AIAssistEngineMode,
        baseURL: String,
        apiKeyInput: String
    ) async -> Bool {
        guard mode != .builtin else { return false }
        guard var req = makeRequest(path: "gateway/ai-assist/models", method: "POST", timeout: 18.0) else {
            remoteModelsError = String(localized: "未连接到网关")
            return false
        }

        isFetchingRemoteModels = true
        remoteModelsError = nil
        defer { isFetchingRemoteModels = false }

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
            if let http = resp as? HTTPURLResponse, (200...299).contains(http.statusCode),
               let decoded = try? JSONDecoder().decode(ModelsResp.self, from: data) {
                if let err = decoded.error, !err.isEmpty {
                    remoteModelsError = err
                    return false
                }
                let list = decoded.models ?? []
                remoteModels = list
                if list.isEmpty {
                    remoteModelsError = String(localized: "远端未返回可用模型列表，请手动填写模型 ID")
                    return false
                }
                return true
            }
            remoteModelsError = String(localized: "拉取模型列表失败，请检查接口地址与 API Key")
            return false
        } catch {
            remoteModelsError = String(localized: "拉取模型列表失败，请检查网络连接")
            return false
        }
    }

    public func fetchStatus() async {
        guard let req = makeRequest(path: "gateway/ai-assist/prefs", method: "GET", timeout: 8.0) else { return }
        isLoading = true
        syncError = nil
        defer { isLoading = false }
        do {
            let (data, resp) = try await NetworkTransport.shared.send(request: req)
            if let http = resp as? HTTPURLResponse, (200...299).contains(http.statusCode),
               let decoded = try? JSONDecoder().decode(AIAssistStatusPayload.self, from: data) {
                applyStatus(decoded)
            }
        } catch {
            // Older gateways without /gateway/ai-assist/prefs keep defaults silently.
        }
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

    public func setStepPlanTranslateEnabled(_ enabled: Bool) async {
        let prev = prefs
        let dev = deviceLanguage
        var body: [String: Any] = ["stepPlanTranslateEnabled": enabled]
        var next = prefs
        next.stepPlanTranslateEnabled = enabled
        if enabled && !dev.isEnglish {
            body["titleTranslateLang"] = dev.bcp47Tag
            body["titleTranslateLangName"] = dev.englishDisplayName
            next.titleTranslateLang = dev.bcp47Tag
            next.titleTranslateLangName = dev.englishDisplayName
        }
        await patchPrefs(optimistic: next, previous: prev, body: body)
    }

    public func setFocusTranslateEnabled(_ enabled: Bool) async {
        let prev = prefs
        let dev = deviceLanguage
        var body: [String: Any] = ["focusTranslateEnabled": enabled]
        var next = prefs
        next.focusTranslateEnabled = enabled
        if enabled && !dev.isEnglish {
            body["titleTranslateLang"] = dev.bcp47Tag
            body["titleTranslateLangName"] = dev.englishDisplayName
            next.titleTranslateLang = dev.bcp47Tag
            next.titleTranslateLangName = dev.englishDisplayName
        }
        await patchPrefs(optimistic: next, previous: prev, body: body)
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

    /// Saves custom engine mode / endpoint / model / API key, optionally running a live connectivity check.
    /// Pass `newApiKey: nil` to preserve any already-saved key on the gateway, or `""` to explicitly clear it.
    public func updateCustomEngine(
        mode: AIAssistEngineMode,
        baseURL: String,
        model: String,
        newApiKey: String?,
        testConnection: Bool = false
    ) async {
        let prev = prefs
        var next = prefs
        next.engineMode = mode == .builtin ? nil : mode.rawValue
        next.customBaseUrl = baseURL.trimmingCharacters(in: .whitespacesAndNewlines)
        next.customModel = model.trimmingCharacters(in: .whitespacesAndNewlines)

        var body: [String: Any] = [
            "engineMode": mode.rawValue,
            "customBaseUrl": baseURL.trimmingCharacters(in: .whitespacesAndNewlines),
            "customModel": model.trimmingCharacters(in: .whitespacesAndNewlines)
        ]
        if let key = newApiKey {
            body["customApiKey"] = key.trimmingCharacters(in: .whitespacesAndNewlines)
        }
        if testConnection {
            body["testConnection"] = true
            isTestingConnection = true
            lastTestSucceeded = nil
            lastTestMessage = nil
        }
        defer {
            if testConnection {
                isTestingConnection = false
            }
        }
        await patchPrefs(
            optimistic: next,
            previous: prev,
            body: body,
            timeout: testConnection ? 22.0 : 8.0
        )
    }

    private func patchPrefs(
        optimistic: AIAssistPrefsPayload,
        previous: AIAssistPrefsPayload,
        body: [String: Any],
        timeout: TimeInterval = 8.0
    ) async {
        self.prefs = optimistic
        self.syncError = nil

        guard var req = makeRequest(path: "gateway/ai-assist/prefs", method: "POST", timeout: timeout) else { return }
        guard let data = try? JSONSerialization.data(withJSONObject: body) else { return }
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.httpBody = data

        do {
            let (respData, resp) = try await NetworkTransport.shared.send(request: req)
            if let http = resp as? HTTPURLResponse, (200...299).contains(http.statusCode),
               let decoded = try? JSONDecoder().decode(AIAssistStatusPayload.self, from: respData) {
                applyStatus(decoded)
            } else {
                self.prefs = previous
                self.syncError = String(localized: "同步失败，请稍后重试")
            }
        } catch {
            self.prefs = previous
            self.syncError = String(localized: "同步失败，请检查网关连接")
        }
    }
}
