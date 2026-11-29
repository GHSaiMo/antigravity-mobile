import Foundation
import Observation

public struct AIAssistPrefsPayload: Codable, Equatable, Sendable {
    public var titleTranslateEnabled: Bool
    public var titleTranslateLang: String?
    public var titleTranslateLangName: String?
    public var stepPlanTranslateEnabled: Bool
    public var focusTranslateEnabled: Bool
    public var stepDetailTranslateEnabled: Bool
    public var nextPromptEnabled: Bool
    public var postCompactRehydrateEnabled: Bool

    public static let defaultValue = AIAssistPrefsPayload(
        titleTranslateEnabled: false,
        titleTranslateLang: nil,
        titleTranslateLangName: nil,
        stepPlanTranslateEnabled: false,
        focusTranslateEnabled: false,
        stepDetailTranslateEnabled: false,
        nextPromptEnabled: false,
        postCompactRehydrateEnabled: false
    )

    public init(
        titleTranslateEnabled: Bool = false,
        titleTranslateLang: String? = nil,
        titleTranslateLangName: String? = nil,
        stepPlanTranslateEnabled: Bool = false,
        focusTranslateEnabled: Bool = false,
        stepDetailTranslateEnabled: Bool = false,
        nextPromptEnabled: Bool = false,
        postCompactRehydrateEnabled: Bool = false
    ) {
        self.titleTranslateEnabled = titleTranslateEnabled
        self.titleTranslateLang = titleTranslateLang
        self.titleTranslateLangName = titleTranslateLangName
        self.stepPlanTranslateEnabled = stepPlanTranslateEnabled
        self.focusTranslateEnabled = focusTranslateEnabled
        self.stepDetailTranslateEnabled = stepDetailTranslateEnabled
        self.nextPromptEnabled = nextPromptEnabled
        self.postCompactRehydrateEnabled = postCompactRehydrateEnabled
    }

    enum CodingKeys: String, CodingKey {
        case titleTranslateEnabled, titleTranslateLang, titleTranslateLangName
        case stepPlanTranslateEnabled, focusTranslateEnabled, stepDetailTranslateEnabled
        case nextPromptEnabled, postCompactRehydrateEnabled
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        self.titleTranslateEnabled = try c.decodeIfPresent(Bool.self, forKey: .titleTranslateEnabled) ?? false
        self.titleTranslateLang = try c.decodeIfPresent(String.self, forKey: .titleTranslateLang)
        self.titleTranslateLangName = try c.decodeIfPresent(String.self, forKey: .titleTranslateLangName)
        self.stepPlanTranslateEnabled = try c.decodeIfPresent(Bool.self, forKey: .stepPlanTranslateEnabled) ?? false
        self.focusTranslateEnabled = try c.decodeIfPresent(Bool.self, forKey: .focusTranslateEnabled) ?? false
        self.stepDetailTranslateEnabled = try c.decodeIfPresent(Bool.self, forKey: .stepDetailTranslateEnabled) ?? false
        self.nextPromptEnabled = try c.decodeIfPresent(Bool.self, forKey: .nextPromptEnabled) ?? false
        self.postCompactRehydrateEnabled = try c.decodeIfPresent(Bool.self, forKey: .postCompactRehydrateEnabled) ?? false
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
    public private(set) var isLoading: Bool = false
    public private(set) var syncError: String? = nil

    private var stepDetailCache: [String: String] = [:]

    private init() {}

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
        let detailOn = showTrans && prefs.stepDetailTranslateEnabled
        let nextOn = prefs.nextPromptEnabled
        let rehydrateOn = prefs.postCompactRehydrateEnabled
        let count = [titleOn, stepOn, focusOn, detailOn, nextOn, rehydrateOn].filter { $0 }.count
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
        if detailOn {
            return String(localized: "展开翻译")
        }
        if nextOn {
            return String(localized: "提示词建议")
        }
        if rehydrateOn {
            return String(localized: "压缩回灌")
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

    /// Quick client-side check so already-localized Chinese/Japanese text or bare paths/JSON never trigger UI badges or requests.
    public static func needsStepDetailTranslation(_ raw: String) -> Bool {
        let dev = DeviceTitleTargetLanguage.current()
        guard !dev.isEnglish else { return false }
        let t = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !t.isEmpty else { return false }
        if (t.hasPrefix("{") && t.hasSuffix("}")) || (t.hasPrefix("[") && t.hasSuffix("]")) {
            return false
        }
        if !t.contains(" ") && (t.hasPrefix("/") || t.contains("/Users/") || t.contains("/home/")) {
            return false
        }

        var hanCount = 0
        var kanaCount = 0
        var latinCount = 0
        for scalar in t.unicodeScalars {
            let v = scalar.value
            if (0x4E00...0x9FFF).contains(v) || (0x3400...0x4DBF).contains(v) {
                hanCount += 1
            } else if (0x3040...0x30FF).contains(v) || (0x31F0...0x31FF).contains(v) {
                kanaCount += 1
            } else if (0x41...0x5A).contains(v) || (0x61...0x7A).contains(v) {
                latinCount += 1
            }
        }

        switch dev.kind {
        case .english:
            return false
        case .simplifiedChinese, .traditionalChinese:
            if hanCount > 0 && hanCount * 3 >= (hanCount + latinCount) {
                return false
            }
            return latinCount >= 4 || kanaCount >= 2
        case .japanese:
            if kanaCount >= 2 && (kanaCount + hanCount) * 3 >= (kanaCount + hanCount + latinCount) {
                return false
            }
            return latinCount >= 4 || hanCount >= 2
        case .otherNonEnglish:
            return latinCount >= 4 || hanCount >= 2 || kanaCount >= 2
        }
    }

    private func detailCacheKey(kind: String, text: String) -> String {
        "\(kind)|\(deviceLanguage.bcp47Tag)|\(text.trimmingCharacters(in: .whitespacesAndNewlines))"
    }

    public func cachedStepDetailTranslation(kind: String, text: String) -> String? {
        stepDetailCache[detailCacheKey(kind: kind, text: text)]
    }

    /// Translates an array of `(id, kind, text)` on demand when the user expands a step/thinking block.
    /// Hits local memory cache first and batches only uncached items in a single `/gateway/ai-assist/translate` call.
    public func translateStepDetailsOnDemand(
        items: [(id: String, kind: String, text: String)],
        force: Bool = false
    ) async -> [String: String] {
        guard shouldShowSmartTranslation, isAvailable else { return [:] }
        if !force && !prefs.stepDetailTranslateEnabled {
            return [:]
        }

        var resolved: [String: String] = [:]
        var reqItems: [[String: String]] = []
        var keyByItemID: [String: String] = [:]

        for entry in items {
            let clean = entry.text.trimmingCharacters(in: .whitespacesAndNewlines)
            guard Self.needsStepDetailTranslation(clean) else { continue }
            let cKey = detailCacheKey(kind: entry.kind, text: clean)
            if let hit = stepDetailCache[cKey] {
                resolved[entry.id] = hit
            } else {
                keyByItemID[entry.id] = cKey
                reqItems.append([
                    "id": entry.id,
                    "kind": entry.kind,
                    "text": clean
                ])
            }
        }

        guard !reqItems.isEmpty else { return resolved }
        guard var req = makeRequest(path: "gateway/ai-assist/translate", method: "POST", timeout: 24.0) else {
            return resolved
        }

        let payload: [String: Any] = [
            "items": reqItems,
            "targetLang": deviceLanguage.bcp47Tag,
            "force": force
        ]
        guard let bodyData = try? JSONSerialization.data(withJSONObject: payload) else {
            return resolved
        }
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.httpBody = bodyData

        struct TranslateResp: Decodable {
            let translations: [String: String]?
        }

        do {
            let (data, resp) = try await NetworkTransport.shared.send(request: req)
            if let http = resp as? HTTPURLResponse, (200...299).contains(http.statusCode),
               let decoded = try? JSONDecoder().decode(TranslateResp.self, from: data),
               let map = decoded.translations {
                for (id, tr) in map where !tr.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                    resolved[id] = tr
                    if let cKey = keyByItemID[id] {
                        if stepDetailCache.count > 600 {
                            stepDetailCache.removeAll(keepingCapacity: true)
                        }
                        stepDetailCache[cKey] = tr
                    }
                }
            }
        } catch {
            // Silently ignore transient translation errors; user still sees original text.
        }
        return resolved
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

    private func patchPrefs(optimistic: AIAssistPrefsPayload, previous: AIAssistPrefsPayload, body: [String: Any]) async {
        self.prefs = optimistic
        self.syncError = nil

        guard var req = makeRequest(path: "gateway/ai-assist/prefs", method: "POST", timeout: 8.0) else { return }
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
