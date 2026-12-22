import CryptoKit
import Foundation
import Observation

@Observable
@MainActor
public final class AIAssistManager {
    public static let shared = AIAssistManager()

    public internal(set) var engineSchemaVersion: Int = 2
    public internal(set) var prefs: AIAssistPrefsPayload = .defaultValue
    public internal(set) var modelName: String = "Gemini 3.8 Flash"
    public internal(set) var translateModelName: String = "Gemini 3.8 Flash"
    public internal(set) var resolvedLangName: String = ""
    public internal(set) var isAvailable: Bool = true
    public internal(set) var isTranslationAvailable: Bool = true
    public internal(set) var rehydrateHookInstalled: Bool = false
    public internal(set) var hasCustomApiKey: Bool = false
    public internal(set) var maskedApiKey: String = ""
    public internal(set) var translateHasCustomApiKey: Bool = false
    public internal(set) var translateMaskedApiKey: String = ""
    public internal(set) var savedKeySlots: [String: String] = [:]
    public internal(set) var providerProfiles: [String: AIAssistEngineProfile] = [:]
    public internal(set) var translateProviderProfiles: [String: AIAssistEngineProfile] = [:]
    public internal(set) var slotProfiles: [String: AIAssistEngineProfile] = [:]
    public internal(set) var usingCustomEngine: Bool = false
    public internal(set) var translateUsingCustomEngine: Bool = false
    public internal(set) var dictationUsingCustomEngine: Bool = false
    public internal(set) var dictationAvailable: Bool = true
    public internal(set) var dictationHasCustomApiKey: Bool = false
    public internal(set) var dictationMaskedApiKey: String = ""
    public internal(set) var dictationDisplayName: String = ""
    public internal(set) var dictationPresets: [AIAssistEndpointPreset] = []
    public internal(set) var dictationRefineAvailable: Bool = false
    public internal(set) var dictationRefineHasCustomApiKey: Bool = false
    public internal(set) var dictationRefineMaskedApiKey: String = ""
    public internal(set) var dictationRefineDisplayName: String = ""
    public internal(set) var dictationRefinePresets: [AIAssistEndpointPreset] = []

    public var isNextPromptAvailable: Bool {
        isAvailable
    }
    public internal(set) var providers: [AIAssistProviderSpec] = []
    public internal(set) var remoteModels: [AIAssistRemoteModelItem] = []
    public internal(set) var remoteModelsSlotKey: String = ""
    public internal(set) var isFetchingRemoteModels: Bool = false
    public internal(set) var remoteModelsError: String? = nil
    public internal(set) var translationLogs: [TranslationLogEntry] = []
    public internal(set) var translationLogsTotal: Int = 0
    public internal(set) var translationLogsByModule: [String: Int] = [:]
    public internal(set) var isLoadingTranslationLogs: Bool = false
    public internal(set) var isLoading: Bool = false
    public internal(set) var isTestingConnection: Bool = false
    public internal(set) var syncError: String? = nil
    public internal(set) var lastTestSucceeded: Bool? = nil
    public internal(set) var lastTestMessage: String? = nil

    @ObservationIgnored var remoteModelsFetchTask: Task<Bool, Never>? = nil
    @ObservationIgnored var remoteModelsFetchGen: UInt64 = 0
    @ObservationIgnored var inFlightStatusFetchTask: Task<Void, Never>? = nil
    @ObservationIgnored var lastStatusFetchAt: Date = .distantPast
    static let statusFetchTTL: TimeInterval = 20.0
    @ObservationIgnored var pendingRehydrateScopeUpdate: (scope: String, paths: [String])? = nil
    @ObservationIgnored var isFlushingRehydrateScope: Bool = false
    @ObservationIgnored var rehydrateScopeCommittedPrefs: AIAssistPrefsPayload? = nil
    @ObservationIgnored var stepDetailCache: [String: String] = [:]
    @ObservationIgnored var stepDetailCacheOrder: [String] = []
    @ObservationIgnored var stepDetailFailedUntil: [String: Date] = [:]
    @ObservationIgnored var stepDetailInFlightTasks: [String: Task<Void, Never>] = [:]
    @ObservationIgnored var manualAgentReplyCache: [String: String] = [:]
    @ObservationIgnored var manualAgentReplyCacheOrder: [String] = []
    static let stepDetailCacheMaxEntries = 2500
    static let manualAgentReplyCacheMaxEntries = 120
    static let stepDetailChunkMaxItems = 12
    static let stepDetailChunkMaxChars = 4200
    static let stepDetailFailBackoffSeconds: TimeInterval = 300.0

    static let capabilitiesHeaderName = "X-MGY-AI-Assist-Capabilities"
    static let capabilitiesHeaderValue = "translation-providers-v1,translation-providers-v2,translation-providers-v3"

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
        let mode = AIAssistEngineMode.from(rawMode)
        let customModel = (prefs.translateCustomModel ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        if let spec = providers.first(where: { $0.id.lowercased() == rawMode }), spec.isTranslationOnly {
            let baseName: String = {
                if mode == .openaiMT || mode == .youdao {
                    return mode.displayTitle
                }
                let trimmed = spec.name.trimmingCharacters(in: .whitespacesAndNewlines)
                if !trimmed.isEmpty { return trimmed }
                if !translateModelName.isEmpty { return translateModelName }
                return spec.id
            }()
            if spec.effectiveUsesModel && !customModel.isEmpty {
                return "\(baseName) · \(customModel)"
            }
            return baseName
        }
        if mode.isTranslationOnly {
            if mode == .openaiMT && !customModel.isEmpty {
                return "\(mode.displayTitle) · \(customModel)"
            }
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
                let p = mode == .openaiMT ? (prefs.translationProtocol ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased() : ""
                if !u.isEmpty || !m.isEmpty || !p.isEmpty {
                    return AIAssistEngineProfile(baseUrl: u.isEmpty ? nil : u, model: m.isEmpty ? nil : m, protocolMode: p.isEmpty ? nil : p)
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

    public func dictationOriginSlotKey(baseURL: String) -> String {
        let trimmed = baseURL.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty,
              let comps = URLComponents(string: trimmed),
              let scheme = comps.scheme?.lowercased(),
              scheme == "http" || scheme == "https",
              let rawHost = comps.host?.lowercased(),
              !rawHost.isEmpty else {
            return ""
        }
        let host = rawHost.contains(":") ? "[\(rawHost)]" : rawHost
        var portStr = ""
        if let port = comps.port {
            if !((scheme == "https" && port == 443) || (scheme == "http" && port == 80)) {
                portStr = ":\(port)"
            }
        }
        return "openai_stt|\(scheme)://\(host)\(portStr)"
    }

    public func savedDictationMaskedKey(baseURL: String) -> String? {
        let slot = dictationOriginSlotKey(baseURL: baseURL)
        guard !slot.isEmpty else { return nil }
        if let masked = savedKeySlots[slot], !masked.isEmpty {
            return masked
        }
        if dictationHasCustomApiKey && !dictationMaskedApiKey.isEmpty {
            let activeSlot = dictationOriginSlotKey(baseURL: prefs.dictationBaseUrl ?? "")
            if slot == activeSlot {
                return dictationMaskedApiKey
            }
        }
        return nil
    }

    public func dictationRefineOriginSlotKey(baseURL: String) -> String {
        let trimmed = baseURL.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty,
              let comps = URLComponents(string: trimmed),
              let scheme = comps.scheme?.lowercased(),
              scheme == "http" || scheme == "https",
              let rawHost = comps.host?.lowercased(),
              !rawHost.isEmpty else {
            return ""
        }
        let host = rawHost.contains(":") ? "[\(rawHost)]" : rawHost
        var portStr = ""
        if let port = comps.port {
            if !((scheme == "https" && port == 443) || (scheme == "http" && port == 80)) {
                portStr = ":\(port)"
            }
        }
        return "dictation_refine|\(scheme)://\(host)\(portStr)"
    }

    public func savedDictationRefineMaskedKey(baseURL: String) -> String? {
        let slot = dictationRefineOriginSlotKey(baseURL: baseURL)
        guard !slot.isEmpty else { return nil }
        if let masked = savedKeySlots[slot], !masked.isEmpty {
            return masked
        }
        if dictationRefineHasCustomApiKey && !dictationRefineMaskedApiKey.isEmpty {
            let activeSlot = dictationRefineOriginSlotKey(baseURL: prefs.dictationRefineBaseUrl ?? "")
            if slot == activeSlot {
                return dictationRefineMaskedApiKey
            }
        }
        return nil
    }

    public func isKeyOptionalSTTEndpoint(baseURL: String) -> Bool {
        let trimmed = baseURL.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return true }
        guard let comps = URLComponents(string: trimmed),
              let rawHost = comps.host?.lowercased(),
              !rawHost.isEmpty else {
            return true
        }
        let h = rawHost.trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
        if h == "localhost" || h == "127.0.0.1" || h == "::1" || h == "0.0.0.0" { return true }
        if h.hasSuffix(".local") || h.hasSuffix(".lan") || h.hasSuffix(".ts.net") { return true }
        if h.hasPrefix("10.") || h.hasPrefix("192.168.") || h.hasPrefix("127.") { return true }
        let parts = h.split(separator: ".").compactMap { Int($0) }
        if parts.count == 4 {
            if parts[0] == 172 && parts[1] >= 16 && parts[1] <= 31 { return true }
            if parts[0] == 100 && parts[1] >= 64 && parts[1] <= 127 { return true }
        }
        return false
    }

    public var dictationSummaryLabel: String {
        if dictationUsingCustomEngine {
            let d = dictationDisplayName.trimmingCharacters(in: .whitespacesAndNewlines)
            if !d.isEmpty { return d }
            let m = (prefs.dictationModel ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            if !m.isEmpty { return m }
            return String(localized: "自定义 OpenAI 兼容 STT")
        }
        if prefs.isCustomDictationMode {
            return String(localized: "未配置 STT")
        }
        return String(localized: "Antigravity 原生")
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
    static func fallbackProviderSpec(for mode: AIAssistEngineMode) -> AIAssistProviderSpec {
        let isCustomLLM = mode != .builtin && !mode.isTranslationOnly
        let usesModel = isCustomLLM || mode == .openaiMT
        let usesBaseUrl = isCustomLLM || (mode.isTranslationOnly && !mode.isFreeMachine)
        let acceptsApiKey = usesBaseUrl
        let requiresApiKey = isCustomLLM || mode == .deepl || mode == .youdao
        let category: String = {
            switch mode {
            case .bingTranslate, .googleTranslate: return "machine_free"
            case .deepl, .deeplx, .libretranslate, .youdao: return "machine_api"
            case .openaiMT: return "dedicated_mt"
            case .openai, .gemini, .anthropic, .builtin: return "llm"
            }
        }()
        let keyPlaceholder: String = {
            switch mode {
            case .gemini: return "AIzaSy..."
            case .anthropic: return "sk-ant-..."
            case .openai, .openaiMT: return "sk-..."
            case .deepl: return "xxxx-xxxx:fx"
            case .deeplx, .libretranslate: return "token / key"
            case .youdao: return "AppKey:AppSecret"
            case .builtin, .bingTranslate, .googleTranslate: return ""
            }
        }()
        return AIAssistProviderSpec(
            id: mode.rawValue,
            name: mode.displayTitle,
            defaultBaseUrl: mode.defaultBaseURLPlaceholder,
            defaultModel: mode.defaultModelPlaceholder,
            keyPlaceholder: keyPlaceholder,
            credentialFormat: mode == .youdao ? "app_key_secret" : nil,
            recommendedModels: isCustomLLM ? [mode.defaultModelPlaceholder] : [],
            endpointPresets: nil,
            supportsModelFetch: usesModel,
            requiresApiKey: requiresApiKey,
            category: category,
            translationOnly: mode.isTranslationOnly,
            usesModel: usesModel,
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
        let autoCompactOn = prefs.isAutoCompactActive
        let rehydrateOn = prefs.postCompactRehydrateEnabled
        let count = [nextOn, autoCompactOn, rehydrateOn].filter { $0 }.count
        if count >= 2 {
            return String(localized: "已开启 \(count) 项", locale: AppUILanguage.westernDigitLocale)
        }
        if autoCompactOn {
            return String(localized: "自动压缩")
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

    func makeRequest(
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

    func applyStatus(_ status: AIAssistStatusPayload) {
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
        self.dictationUsingCustomEngine = status.dictationUsingCustomEngine ?? false
        self.dictationAvailable = status.dictationAvailable ?? true
        self.dictationHasCustomApiKey = status.dictationHasCustomApiKey ?? false
        self.dictationMaskedApiKey = status.dictationMaskedApiKey ?? ""
        self.dictationDisplayName = status.dictationDisplayName ?? ""
        if let presets = status.dictationPresets {
            self.dictationPresets = presets
        }
        self.dictationRefineAvailable = status.dictationRefineAvailable ?? false
        self.dictationRefineHasCustomApiKey = status.dictationRefineHasCustomApiKey ?? false
        self.dictationRefineMaskedApiKey = status.dictationRefineMaskedApiKey ?? ""
        self.dictationRefineDisplayName = status.dictationRefineDisplayName ?? ""
        if let refinePresets = status.dictationRefinePresets {
            self.dictationRefinePresets = refinePresets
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
        guard mode != .builtin, spec?.effectiveUsesModel ?? (!mode.isTranslationOnly || mode == .openaiMT), spec?.supportsModelFetch ?? false else {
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

}
