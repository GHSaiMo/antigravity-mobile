import Foundation
import Observation

// MARK: - 模型目录（网关 /gateway/models）

/// 网关返回的可选模型。provider 为 "gemini" | "claude" | "other"。
public struct ModelOption: Codable, Sendable, Identifiable, Hashable {
    public var id: String
    public var name: String
    public var provider: String
    public var `enum`: String?
    public var supportsImages: Bool?
    public var thinking: Bool?
    public var tag: String?
    public var quotaPool: String? = nil
}

public enum ModelProviderKind: String, Sendable {
    case gemini
    case claude
    case orchestrator
    case other
}

public enum ModelEffortRank: Int, Comparable, Sendable {
    case noEffort = 0
    case minimal = 1
    case low = 2
    case medium = 3
    case high = 4
    case extra = 5
    case max = 6
    case ultra = 7

    public static func < (lhs: ModelEffortRank, rhs: ModelEffortRank) -> Bool {
        lhs.rawValue < rhs.rawValue
    }

    public var englishLabel: String {
        switch self {
        case .noEffort: return "None"
        case .minimal: return "Minimal"
        case .low: return "Low"
        case .medium: return "Medium"
        case .high: return "High"
        case .extra: return "XHigh"
        case .max: return "Max"
        case .ultra: return "Ultra"
        }
    }

    public var displayLabel: String {
        let lang = AppUILanguage.current
        guard lang.usesIdeographicComma else { return englishLabel }
        switch self {
        case .noEffort:
            switch lang {
            case .zhHant: return "無"
            case .ja: return "なし"
            default: return "无"
            }
        case .minimal:
            switch lang {
            case .zhHant: return "極低"
            case .ja: return "最小"
            default: return "极低"
            }
        case .low: return "低"
        case .medium: return "中"
        case .high: return "高"
        case .extra:
            switch lang {
            case .zhHant, .ja: return "極高"
            default: return "极高"
            }
        case .max:
            return lang == .ja ? "最大" : "最高"
        case .ultra:
            switch lang {
            case .zhHant: return "極致"
            case .ja: return "極限"
            default: return "极致"
            }
        }
    }

    public var shortLabel: String {
        let lang = AppUILanguage.current
        guard lang.usesIdeographicComma else {
            switch self {
            case .noEffort: return "None"
            case .minimal: return "Min"
            case .low: return "Low"
            case .medium: return "Med"
            case .high: return "High"
            case .extra: return "XHigh"
            case .max: return "Max"
            case .ultra: return "Ultra"
            }
        }
        return displayLabel
    }

    public static func parsePure(_ raw: String) -> ModelEffortRank? {
        switch raw.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
        case "ultra": return .ultra
        case "max": return .max
        case "xhigh", "extra", "extra high", "extra-high": return .extra
        case "high": return .high
        case "medium", "med": return .medium
        case "low": return .low
        case "minimal", "min": return .minimal
        case "none": return .noEffort
        default: return nil
        }
    }

    public static func parse(_ raw: String) -> ModelEffortRank? {
        if let pure = parsePure(raw) { return pure }
        let lower = raw.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if lower.hasSuffix("-ultra") { return .ultra }
        if lower.hasSuffix("-max") { return .max }
        if lower.hasSuffix("-xhigh") || lower.hasSuffix("-extra-high") || lower.hasSuffix("-extra") {
            return .extra
        }
        if lower.hasSuffix("-high") { return .high }
        if lower.hasSuffix("-medium") { return .medium }
        if lower.hasSuffix("-low") { return .low }
        if lower.hasSuffix("-minimal") { return .minimal }
        if lower.hasSuffix("-none") { return .noEffort }
        return nil
    }

    /// Splits a trailing effort qualifier from a combined label such as `"Neon, High"`, `"Neon - Extra High"`, or `"Neon Medium"`.
    public static func extractTrailingEffort(from raw: String) -> (base: String, effort: ModelEffortRank)? {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return nil }
        if let direct = parsePure(trimmed) {
            return ("", direct)
        }
        let lower = trimmed.lowercased()
        let candidates: [(suffix: String, rank: ModelEffortRank)] = [
            ("extra high", .extra),
            ("extra-high", .extra),
            ("minimal", .minimal),
            ("medium", .medium),
            ("xhigh", .extra),
            ("extra", .extra),
            ("ultra", .ultra),
            ("high", .high),
            ("none", .noEffort),
            ("low", .low),
            ("max", .max),
            ("med", .medium),
            ("min", .minimal),
        ]
        let separators: Set<Character> = [" ", "\t", ",", "-", "·", "/", "|", ":", "–", "—"]
        for (suffix, rank) in candidates {
            guard lower.hasSuffix(suffix) else { continue }
            let splitIdx = trimmed.index(trimmed.endIndex, offsetBy: -suffix.count)
            if splitIdx == trimmed.startIndex {
                return ("", rank)
            }
            let prevChar = trimmed[trimmed.index(before: splitIdx)]
            guard separators.contains(prevChar) else { continue }
            var baseEnd = splitIdx
            while baseEnd > trimmed.startIndex {
                let c = trimmed[trimmed.index(before: baseEnd)]
                if separators.contains(c) {
                    baseEnd = trimmed.index(before: baseEnd)
                } else {
                    break
                }
            }
            let base = String(trimmed[..<baseEnd]).trimmingCharacters(in: .whitespacesAndNewlines)
            return (base, rank)
        }
        return nil
    }
}

public struct ModelVariant: Identifiable, Hashable, Sendable {
    public var id: String
    public var label: String
    public var rawName: String
    public var tag: String?
    public var quotaPool: String?

    public init(id: String, label: String, rawName: String, tag: String? = nil, quotaPool: String? = nil) {
        self.id = id
        self.label = label
        self.rawName = rawName
        self.tag = tag
        self.quotaPool = quotaPool
    }

    public var effortRank: ModelEffortRank? {
        ModelEffortRank.parse(label) ?? ModelEffortRank.parse(id)
    }

    public var effortDisplayLabel: String {
        if let rank = effortRank {
            return rank.displayLabel
        }
        let clean = label.trimmingCharacters(in: .whitespacesAndNewlines)
        if AppUILanguage.current.usesIdeographicComma && (clean.caseInsensitiveCompare("thinking") == .orderedSame || clean.caseInsensitiveCompare("think") == .orderedSame) {
            return "思考"
        }
        return label
    }
}

public struct ModelFamily: Identifiable, Hashable, Sendable {
    public var id: String
    public var name: String
    public var provider: String
    public var variants: [ModelVariant]

    public init(id: String, name: String, provider: String, variants: [ModelVariant]) {
        self.id = id
        self.name = name
        self.provider = provider
        self.variants = variants
    }

    /// True when this family has at least 2 recognized thinking-effort tiers (None .. Ultra).
    public var hasEffortVariants: Bool {
        variants.count > 1 && variants.filter { $0.effortRank != nil }.count >= 2
    }

    /// Variants ordered from top to bottom in the floating effort list:
    /// Matches desktop order: None -> Minimal -> Low -> Medium -> High -> XHigh -> Max -> Ultra (unknown suffixes stably last).
    public var variantsTopToBottom: [ModelVariant] {
        let shouldSortByEffort = hasEffortVariants || (variants.count > 1 && variants.contains(where: { $0.effortRank != nil }))
        guard shouldSortByEffort else { return variants }
        return variants.enumerated().sorted { lhs, rhs in
            let l = lhs.element.effortRank?.rawValue ?? Int.max
            let r = rhs.element.effortRank?.rawValue ?? Int.max
            if l != r { return l < r }
            return lhs.offset < rhs.offset
        }.map { $0.element }
    }

    /// Default variant when selecting the family:
    /// Orchestrator prefers High first (then Medium, Extra, Max, Ultra, else first);
    /// other families prefer Medium first, then High, else first.
    public var defaultVariant: ModelVariant? {
        let ordered = variantsTopToBottom
        if provider.lowercased() == "orchestrator" {
            if let high = ordered.first(where: { $0.effortRank == .high }) { return high }
            if let med = ordered.first(where: { $0.effortRank == .medium }) { return med }
            if let extra = ordered.first(where: { $0.effortRank == .extra }) { return extra }
            if let max = ordered.first(where: { $0.effortRank == .max }) { return max }
            if let ultra = ordered.first(where: { $0.effortRank == .ultra }) { return ultra }
            return ordered.first
        }
        if let med = ordered.first(where: { $0.effortRank == .medium }) { return med }
        if let high = ordered.first(where: { $0.effortRank == .high }) { return high }
        return ordered.first
    }

    /// Index of the anchor variant (High for Orchestrator, Medium for others when available) in `variantsTopToBottom` so it aligns horizontally with the family row.
    public var defaultVariantIndexTopToBottom: Int {
        let ordered = variantsTopToBottom
        guard let target = defaultVariant,
              let idx = ordered.firstIndex(where: { $0.id == target.id }) else {
            return 0
        }
        return idx
    }
}

public struct ModelPreferencesResponse: Codable, Sendable, Equatable {
    public var account: String?
    public var favoriteModel1: String?
    public var favoriteModel2: String?
    public var orchestratorExecutorModel: String?
    public var updatedAt: String?
    public var customized: Bool
    public var source: String?

    public init(
        account: String? = nil,
        favoriteModel1: String? = nil,
        favoriteModel2: String? = nil,
        orchestratorExecutorModel: String? = nil,
        updatedAt: String? = nil,
        customized: Bool = false,
        source: String? = nil
    ) {
        self.account = account
        self.favoriteModel1 = favoriteModel1
        self.favoriteModel2 = favoriteModel2
        self.orchestratorExecutorModel = orchestratorExecutorModel
        self.updatedAt = updatedAt
        self.customized = customized
        self.source = source
    }
}

public struct ModelPreferencesUpdateRequest: Encodable, Sendable {
    public var favoriteModel1: String?
    public var favoriteModel2: String?
    public var orchestratorExecutorModel: String?
    public var ifUnset: Bool?

    public init(
        favoriteModel1: String? = nil,
        favoriteModel2: String? = nil,
        orchestratorExecutorModel: String? = nil,
        ifUnset: Bool? = nil
    ) {
        self.favoriteModel1 = favoriteModel1
        self.favoriteModel2 = favoriteModel2
        self.orchestratorExecutorModel = orchestratorExecutorModel
        self.ifUnset = ifUnset
    }
}

public struct ModelsResponse: Codable, Sendable, Equatable {
    public var models: [ModelOption]
    /// 网关建议的各厂商默认模型（provider -> model id）。
    public var defaults: [String: String]
    /// false 表示网关暂时取不到实时列表，返回的是内置兜底。
    public var live: Bool?
    /// 桌面端 Antigravity 客户端当前选中的模型 id 与展示名。
    public var desktopActiveModel: String?
    public var desktopActiveModelName: String?
    /// 当前登录的 Antigravity 账号邮箱（小写归一化）。
    public var accountEmail: String?
    /// 网关按账号持久化的首选/次选常用模型配置。
    public var modelPreferences: ModelPreferencesResponse?
    /// 电脑端全局 Orchestrator 执行模型（空字符串或 nil 代表自动/默认）。
    public var orchestratorExecutorModel: String?
    /// 当前账号可用的全部 Orchestrator 执行模型及全思考档位。
    public var orchestratorExecutorOptions: [ModelOption]?

    public var isLive: Bool { live ?? false }

    public init(
        models: [ModelOption],
        defaults: [String: String],
        live: Bool? = nil,
        desktopActiveModel: String? = nil,
        desktopActiveModelName: String? = nil,
        accountEmail: String? = nil,
        modelPreferences: ModelPreferencesResponse? = nil,
        orchestratorExecutorModel: String? = nil,
        orchestratorExecutorOptions: [ModelOption]? = nil
    ) {
        self.models = models
        self.defaults = defaults
        self.live = live
        self.desktopActiveModel = desktopActiveModel
        self.desktopActiveModelName = desktopActiveModelName
        self.accountEmail = accountEmail
        self.modelPreferences = modelPreferences
        self.orchestratorExecutorModel = orchestratorExecutorModel
        self.orchestratorExecutorOptions = orchestratorExecutorOptions
    }
}

// MARK: - 默认模型与当前会话模型的解析规则（纯函数，便于单测）

public enum ModelDefaultsLogic {
    public static let fallbackGemini = "gemini-4-neon-high"
    public static let fallbackClaude = "claude-opus-4-6-thinking"
    public static let fallbackOrchestrator = "gemini-pro-orchestrator-neon"

    private static let claudeEnumTokens = ["m26", "m35", "m400", "m401", "m402", "m403", "m404", "m405"]
    private static let orchestratorEnumTokens = ["m537", "m667", "m681"]

    public static let staticEnumByID: [String: String] = [
        "gemini-4-neon-xhigh": "MODEL_PLACEHOLDER_M535",
        "gemini-4-neon-high": "MODEL_PLACEHOLDER_M532",
        "gemini-4-neon-medium": "MODEL_PLACEHOLDER_M533",
        "gemini-4-neon-low": "MODEL_PLACEHOLDER_M534",
        "gemini-4-neon": "MODEL_PLACEHOLDER_M532",
        "gemini-4-carbon-high": "MODEL_PLACEHOLDER_M427",
        "gemini-4-carbon-medium": "MODEL_PLACEHOLDER_M437",
        "gemini-4-carbon-low": "MODEL_PLACEHOLDER_M438",
        "gemini-4-carbon": "MODEL_PLACEHOLDER_M437",
        "gemini-4-argon-high": "MODEL_PLACEHOLDER_M417",
        "gemini-4-argon-medium": "MODEL_PLACEHOLDER_M418",
        "gemini-4-argon-low": "MODEL_PLACEHOLDER_M419",
        "gemini-4-hydrogen-xhigh": "MODEL_PLACEHOLDER_M528",
        "gemini-4-hydrogen-high": "MODEL_PLACEHOLDER_M525",
        "gemini-4-hydrogen-medium": "MODEL_PLACEHOLDER_M526",
        "gemini-4-hydrogen-low": "MODEL_PLACEHOLDER_M527",
        "gemini-pro-orchestrator-neon": "MODEL_PLACEHOLDER_M537",
        "gemini-pro-orchestrator": "MODEL_PLACEHOLDER_M667",
        "gemini-pro-orchestrator-argon": "MODEL_PLACEHOLDER_M681",
        "orchestrator-neon": "MODEL_PLACEHOLDER_M537",
        "orchestrator-carbon": "MODEL_PLACEHOLDER_M667",
        "orchestrator-argon": "MODEL_PLACEHOLDER_M681",
        "gemini-flash-worker-agy": "MODEL_PLACEHOLDER_M669",
        "gemini-3.8-flash-high": "MODEL_PLACEHOLDER_M318",
        "gemini-3.8-flash-medium": "MODEL_PLACEHOLDER_M319",
        "gemini-3.8-flash-low": "MODEL_PLACEHOLDER_M320",
        "gemini-3.1-pro-high": "MODEL_PLACEHOLDER_M37",
        "gemini-3.1-pro-low": "MODEL_PLACEHOLDER_M36",
        "claude-opus-5-5-high": "MODEL_PLACEHOLDER_M402",
        "claude-opus-5-5-medium": "MODEL_PLACEHOLDER_M401",
        "claude-opus-5-5-low": "MODEL_PLACEHOLDER_M400",
        "claude-sonnet-5-5-high": "MODEL_PLACEHOLDER_M405",
        "claude-sonnet-5-5-medium": "MODEL_PLACEHOLDER_M404",
        "claude-sonnet-5-5-low": "MODEL_PLACEHOLDER_M403",
        "claude-opus-4-6-thinking": "MODEL_PLACEHOLDER_M26",
        "claude-sonnet-4-6": "MODEL_PLACEHOLDER_M35",
        "gpt-oss-120b-medium": "MODEL_OPENAI_GPT_OSS_120B_MEDIUM",
    ]

    public static let staticIDByEnum: [String: String] = {
        var map = Dictionary(
            staticEnumByID.map { ($0.value, $0.key) },
            uniquingKeysWith: { current, _ in current }
        )
        // Legacy Carbon placeholders & canonical orchestrator precedence
        map["MODEL_PLACEHOLDER_M420"] = "gemini-4-carbon-high"
        map["MODEL_PLACEHOLDER_M421"] = "gemini-4-carbon-medium"
        map["MODEL_PLACEHOLDER_M422"] = "gemini-4-carbon-low"
        map["MODEL_PLACEHOLDER_M532"] = "gemini-4-neon-high"
        map["MODEL_PLACEHOLDER_M537"] = "gemini-pro-orchestrator-neon"
        map["MODEL_PLACEHOLDER_M667"] = "gemini-pro-orchestrator"
        map["MODEL_PLACEHOLDER_M681"] = "gemini-pro-orchestrator-argon"
        return map
    }()

    /// 将合成或裸锚点 Orchestrator 模型 ID 推导为其底层 planner 模型 ID（例如
    /// `gemini-pro-orchestrator-neon-xhigh` -> `gemini-4-neon-xhigh`，
    /// `gemini-pro-orchestrator-opus-5-5-high` -> `claude-opus-5-5-high`）。
    public static func resolvedPlannerModelID(forOrchestratorID id: String) -> String? {
        let lower = id.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard !lower.isEmpty else { return nil }
        switch lower {
        case "gemini-pro-orchestrator-neon", "orchestrator-neon":
            return "gemini-4-neon-high"
        case "gemini-pro-orchestrator", "gemini-pro-coordinator", "orchestrator-carbon":
            return "gemini-4-carbon-high"
        case "gemini-pro-orchestrator-argon", "orchestrator-argon":
            return "gemini-4-argon-high"
        case "gemini-pro-orchestrator-helium", "orchestrator-helium":
            return "gemini-helium-high"
        default:
            break
        }
        let prefix = "gemini-pro-orchestrator-"
        guard lower.hasPrefix(prefix) else { return nil }
        let rest = String(lower.dropFirst(prefix.count))
        let effortSuffixes: [(suffix: String, normalized: String)] = [
            ("-ultra", "ultra"),
            ("-max", "max"),
            ("-extra-high", "xhigh"),
            ("-xhigh", "xhigh"),
            ("-high", "high"),
            ("-medium", "medium"),
            ("-low", "low"),
            ("-minimal", "minimal"),
            ("-none", "none"),
        ]
        var basePart = ""
        var normEffort = ""
        for item in effortSuffixes where rest.hasSuffix(item.suffix) {
            basePart = String(rest.dropLast(item.suffix.count))
            normEffort = item.normalized
            break
        }
        guard !basePart.isEmpty, !normEffort.isEmpty else { return nil }
        switch basePart {
        case "neon", "carbon", "argon", "hydrogen":
            return "gemini-4-\(basePart)-\(normEffort)"
        case "helium":
            return "gemini-helium-\(normEffort)"
        case "opus-5-5", "sonnet-5-5":
            return "claude-\(basePart)-\(normEffort)"
        default:
            return nil
        }
    }

    /// 根据模型 ID 解析其对应的上游规划模型枚举；对合成 Orchestrator ID 自动回溯到对应 planner 枚举，
    /// 避免坍缩为裸锚点 `MODEL_PLACEHOLDER_M537`。
    public static func resolvedPlannerEnum(forID id: String) -> String? {
        let lower = id.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard !lower.isEmpty else { return nil }
        if let plannerID = resolvedPlannerModelID(forOrchestratorID: lower),
           let plannerEnum = staticEnumByID[plannerID] {
            return plannerEnum
        }
        return staticEnumByID[lower]
    }

    /// 内置/预设模型 ID → 统一展示名映射，避免离线、未拉取目录或切号过渡期露出小写裸 ID。
    public static let staticDisplayNameByID: [String: String] = [
        "gemini-4-neon-xhigh": "Gemini 4 Neon (XHigh)",
        "gemini-4-neon-high": "Gemini 4 Neon (High)",
        "gemini-4-neon-medium": "Gemini 4 Neon (Medium)",
        "gemini-4-neon-low": "Gemini 4 Neon (Low)",
        "gemini-4-neon": "Gemini 4 Neon",
        "gemini-helium-xhigh": "Gemini Helium (XHigh)",
        "gemini-helium-high": "Gemini Helium (High)",
        "gemini-helium-medium": "Gemini Helium (Medium)",
        "gemini-helium-low": "Gemini Helium (Low)",
        "gemini-helium": "Gemini Helium",
        "gemini-4-carbon-high": "Gemini 4 Carbon (High)",
        "gemini-4-carbon-medium": "Gemini 4 Carbon (Medium)",
        "gemini-4-carbon-low": "Gemini 4 Carbon (Low)",
        "gemini-4-carbon": "Gemini 4 Carbon",
        "gemini-4-argon-high": "Gemini 4 Argon (High)",
        "gemini-4-argon-medium": "Gemini 4 Argon (Medium)",
        "gemini-4-argon-low": "Gemini 4 Argon (Low)",
        "gemini-4-hydrogen-xhigh": "Gemini 4 Hydrogen (XHigh)",
        "gemini-4-hydrogen-high": "Gemini 4 Hydrogen (High)",
        "gemini-4-hydrogen-medium": "Gemini 4 Hydrogen (Medium)",
        "gemini-4-hydrogen-low": "Gemini 4 Hydrogen (Low)",
        "gemini-3.8-flash-high": "Gemini 3.8 Flash (High)",
        "gemini-3.8-flash-medium": "Gemini 3.8 Flash (Medium)",
        "gemini-3.8-flash-low": "Gemini 3.8 Flash (Low)",
        "gemini-3.1-pro-high": "Gemini 3.1 Pro (High)",
        "gemini-3.1-pro-low": "Gemini 3.1 Pro (Low)",
        "claude-opus-5-5-high": "Claude Opus 5.5 (High)",
        "claude-opus-5-5-medium": "Claude Opus 5.5 (Medium)",
        "claude-opus-5-5-low": "Claude Opus 5.5 (Low)",
        "claude-sonnet-5-5-high": "Claude Sonnet 5.5 (High)",
        "claude-sonnet-5-5-medium": "Claude Sonnet 5.5 (Medium)",
        "claude-sonnet-5-5-low": "Claude Sonnet 5.5 (Low)",
        "claude-opus-4-6-thinking": "Claude Opus 4.6 (Thinking)",
        "claude-sonnet-4-6": "Claude Sonnet 4.6 (Thinking)",
        "gemini-pro-orchestrator-neon": "Orchestrator (Neon)",
        "orchestrator-neon": "Orchestrator (Neon)",
        "gemini-pro-orchestrator": "Orchestrator (Carbon)",
        "gemini-pro-coordinator": "Orchestrator",
        "gemini-pro-orchestrator-argon": "Orchestrator (Argon)",
        "gemini-pro-orchestrator-helium": "Orchestrator (Helium)",
        "orchestrator-carbon": "Orchestrator (Carbon)",
        "orchestrator-argon": "Orchestrator (Argon)",
        "orchestrator-helium": "Orchestrator (Helium)",
        "gemini-flash-worker-agy": "Gemini 4 Hydrogen (Orchestrator)",
        "gpt-oss-120b-medium": "GPT-OSS 120B (Medium)",
    ]

    /// 顶栏芯片紧凑展示名映射（如 `Gemini 4 Carbon (High)` → `Carbon · High`）。
    public static let staticCompactDisplayNameByID: [String: String] = [
        "gemini-4-neon-xhigh": "Neon · XHigh",
        "gemini-4-neon-high": "Neon · High",
        "gemini-4-neon-medium": "Neon · Med",
        "gemini-4-neon-low": "Neon · Low",
        "gemini-4-neon": "Neon",
        "gemini-helium-xhigh": "Helium · XHigh",
        "gemini-helium-high": "Helium · High",
        "gemini-helium-medium": "Helium · Med",
        "gemini-helium-low": "Helium · Low",
        "gemini-helium": "Helium",
        "gemini-4-carbon-high": "Carbon · High",
        "gemini-4-carbon-medium": "Carbon · Med",
        "gemini-4-carbon-low": "Carbon · Low",
        "gemini-4-carbon": "Carbon",
        "gemini-4-argon-high": "Argon · High",
        "gemini-4-argon-medium": "Argon · Med",
        "gemini-4-argon-low": "Argon · Low",
        "gemini-4-hydrogen-xhigh": "Hydrogen · XHigh",
        "gemini-4-hydrogen-high": "Hydrogen · High",
        "gemini-4-hydrogen-medium": "Hydrogen · Med",
        "gemini-4-hydrogen-low": "Hydrogen · Low",
        "gemini-3.8-flash-high": "Flash 3.8 · High",
        "gemini-3.8-flash-medium": "Flash 3.8 · Med",
        "gemini-3.8-flash-low": "Flash 3.8 · Low",
        "gemini-3.1-pro-high": "Pro 3.1 · High",
        "gemini-3.1-pro-low": "Pro 3.1 · Low",
        "claude-opus-5-5-high": "Opus 5.5 · High",
        "claude-opus-5-5-medium": "Opus 5.5 · Med",
        "claude-opus-5-5-low": "Opus 5.5 · Low",
        "claude-sonnet-5-5-high": "Sonnet 5.5 · High",
        "claude-sonnet-5-5-medium": "Sonnet 5.5 · Med",
        "claude-sonnet-5-5-low": "Sonnet 5.5 · Low",
        "claude-opus-4-6-thinking": "Opus 4.6 · Think",
        "claude-sonnet-4-6": "Sonnet 4.6 · Think",
        "gemini-pro-orchestrator-neon": "Orch Neon",
        "orchestrator-neon": "Orch Neon",
        "gemini-pro-orchestrator": "Orch Carbon",
        "gemini-pro-coordinator": "Orchestrator",
        "gemini-pro-orchestrator-argon": "Orch Argon",
        "gemini-pro-orchestrator-helium": "Orch Helium",
        "orchestrator-carbon": "Orch Carbon",
        "orchestrator-argon": "Orch Argon",
        "orchestrator-helium": "Orch Helium",
        "gpt-oss-120b-medium": "GPT-OSS · Med",
    ]

    /// 将未知模型 ID 转为统一规范的展示名（如 `claude-sonnet-5-5-high` → `Claude Sonnet 5.5 (High)`，
    /// `gemini-pro-orchestrator-neon-high` → `Orchestrator (Neon) (High)`）。
    public static func formatIDAsDisplayName(_ id: String) -> String {
        let trimmed = id.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return "" }
        if let known = staticDisplayNameByID[trimmed.lowercased()] {
            return known
        }
        let tokens = trimmed.split(separator: "-").map(String.init)
        guard !tokens.isEmpty else { return trimmed }
        var qualifier: String? = nil
        var core = tokens
        if core.count >= 2,
           core[core.count - 2].lowercased() == "extra",
           core[core.count - 1].lowercased() == "high" {
            qualifier = "XHigh"
            core.removeLast(2)
        } else {
            let trailingQualifiers: Set<String> = ["ultra", "max", "xhigh", "extra", "high", "medium", "low", "minimal", "none", "thinking"]
            if let last = core.last, trailingQualifiers.contains(last.lowercased()), core.count > 1 {
                if last.lowercased() == "xhigh" || last.lowercased() == "extra" {
                    qualifier = "XHigh"
                } else {
                    qualifier = last.prefix(1).uppercased() + last.dropFirst().lowercased()
                }
                core.removeLast()
            }
        }
        let coreLower = core.map { $0.lowercased() }
        if coreLower.starts(with: ["gemini", "pro", "orchestrator"]) || coreLower.first == "orchestrator" {
            let isGeminiProOrch = coreLower.starts(with: ["gemini", "pro", "orchestrator"])
            let rest = isGeminiProOrch ? Array(core.dropFirst(3)) : Array(core.dropFirst(1))
            let modelName: String
            if rest.isEmpty {
                modelName = isGeminiProOrch ? "Carbon" : ""
            } else {
                modelName = rest.map { tok in
                    tok.first?.isLetter == true ? tok.prefix(1).uppercased() + tok.dropFirst() : tok
                }.joined(separator: " ")
            }
            let base = modelName.isEmpty ? "Orchestrator" : "Orchestrator (\(modelName))"
            if let q = qualifier {
                return "\(base) (\(q))"
            }
            return base
        }
        var parts: [String] = []
        for token in core {
            let isDigits = !token.isEmpty && token.allSatisfy(\.isNumber)
            if isDigits, let prev = parts.last, prev.allSatisfy({ $0.isNumber || $0 == "." }) {
                parts[parts.count - 1] = prev + "." + token
            } else if token.lowercased() == "gpt" || token.lowercased() == "oss" {
                parts.append(token.uppercased())
            } else if token.first?.isLetter == true {
                parts.append(token.prefix(1).uppercased() + token.dropFirst())
            } else {
                parts.append(token)
            }
        }
        let base = parts.joined(separator: " ")
        if let q = qualifier {
            return "\(base) (\(q))"
        }
        return base
    }

    private nonisolated static let xhighDisplayNameRegex = try? NSRegularExpression(
        pattern: #"(\(|[\s,\-·/|:]\s*)(xhigh|extra(?:[\s\-]+high)?)\)"#,
        options: [.caseInsensitive]
    )

    private static func normalizeDisplayName(_ name: String) -> String {
        let trimmed = name.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return name }
        if let regex = xhighDisplayNameRegex {
            let range = NSRange(trimmed.startIndex..., in: trimmed)
            return regex.stringByReplacingMatches(in: trimmed, range: range, withTemplate: "$1XHigh)")
        }
        if trimmed.hasSuffix("(Extra)") {
            return String(trimmed.dropLast("(Extra)".count)) + "(XHigh)"
        }
        return trimmed
    }

    private static func cleanOrchestratorModelPart(_ raw: String) -> String {
        var s = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        let trimChars = CharacterSet(charactersIn: " -·,/:|–—()")
        s = s.trimmingCharacters(in: trimChars)
        let lower = s.lowercased()
        if lower.hasPrefix("gemini 4 ") {
            s = String(s.dropFirst("gemini 4 ".count))
        } else if lower.hasPrefix("gemini ") {
            s = String(s.dropFirst("gemini ".count))
        } else if lower.hasPrefix("claude ") {
            s = String(s.dropFirst("claude ".count))
        }
        return s.trimmingCharacters(in: trimChars)
    }

    /// 解析任意格式的 Orchestrator 展示名与 ID，拆出底层模型名（如 `Neon` / `Carbon` / `Argon`）和可选思考强度。
    /// 支持：`Orchestrator (Neon) (High)`、`Orchestrator Neon (High)`、`Orchestrator (Neon, High)`、
    /// `Orchestrator (Neon - Extra High)`、`Orchestrator (Neon High)`、`Gemini 4 Neon Orchestrator (High)`、`Orchestrator (Neon)` 等。
    public static func parseOrchestratorName(_ fullName: String, id: String = "") -> (modelName: String, effort: ModelEffortRank?) {
        let normalized = normalizeDisplayName(fullName).trimmingCharacters(in: .whitespacesAndNewlines)
        guard !normalized.isEmpty else {
            return ("", ModelEffortRank.parse(id))
        }
        let stripOrchPrefixOrSuffix: (String) -> String = { text in
            var s = text.trimmingCharacters(in: .whitespacesAndNewlines)
            if s.lowercased().hasPrefix("orchestrator") {
                s = String(s.dropFirst("orchestrator".count)).trimmingCharacters(in: .whitespacesAndNewlines)
            }
            if s.lowercased().hasSuffix("(orchestrator)") {
                s = String(s.dropLast("(orchestrator)".count)).trimmingCharacters(in: .whitespacesAndNewlines)
            } else if s.lowercased().hasSuffix("orchestrator") {
                s = String(s.dropLast("orchestrator".count)).trimmingCharacters(in: .whitespacesAndNewlines)
            }
            return cleanOrchestratorModelPart(s)
        }

        if let openParen = normalized.lastIndex(of: "("),
           normalized.hasSuffix(")"),
           openParen > normalized.startIndex {
            let prefix = String(normalized[..<openParen]).trimmingCharacters(in: .whitespacesAndNewlines)
            let inside = String(normalized[normalized.index(after: openParen)..<normalized.index(before: normalized.endIndex)])
                .trimmingCharacters(in: .whitespacesAndNewlines)

            if let pureEffort = ModelEffortRank.parsePure(inside) {
                // e.g. "Orchestrator (Neon) (High)", "Orchestrator Neon (High)", "Orchestrator (High)", "Gemini 4 Neon Orchestrator (High)"
                if let pOpen = prefix.lastIndex(of: "("), prefix.hasSuffix(")"), pOpen > prefix.startIndex {
                    let pBefore = String(prefix[..<pOpen]).trimmingCharacters(in: .whitespacesAndNewlines)
                    let pInner = String(prefix[prefix.index(after: pOpen)..<prefix.index(before: prefix.endIndex)])
                        .trimmingCharacters(in: .whitespacesAndNewlines)
                    if pBefore.lowercased().hasPrefix("orchestrator") {
                        return (cleanOrchestratorModelPart(pInner), pureEffort)
                    }
                    if pInner.lowercased() == "orchestrator" {
                        return (cleanOrchestratorModelPart(pBefore), pureEffort)
                    }
                }
                return (stripOrchPrefixOrSuffix(prefix), pureEffort)
            }

            if let split = ModelEffortRank.extractTrailingEffort(from: inside) {
                // e.g. "Orchestrator (Neon, High)", "Orchestrator (Neon - Extra High)", "Orchestrator (Neon High)", "Gemini 4 Neon (Orchestrator, High)"
                if prefix.lowercased().hasPrefix("orchestrator") {
                    return (cleanOrchestratorModelPart(split.base), split.effort)
                }
                if split.base.lowercased() == "orchestrator" {
                    return (cleanOrchestratorModelPart(prefix), split.effort)
                }
                return (cleanOrchestratorModelPart(split.base), split.effort)
            }

            // No effort inside parentheses, e.g. "Orchestrator (Neon)" or "Gemini 4 Hydrogen (Orchestrator)"
            let idEffort = ModelEffortRank.parse(id)
            if prefix.lowercased().hasPrefix("orchestrator") {
                return (cleanOrchestratorModelPart(inside), idEffort)
            }
            if inside.lowercased() == "orchestrator" {
                return (cleanOrchestratorModelPart(prefix), idEffort)
            }
            return (stripOrchPrefixOrSuffix(normalized), idEffort)
        }

        if let split = ModelEffortRank.extractTrailingEffort(from: normalized) {
            return (stripOrchPrefixOrSuffix(split.base), split.effort)
        }
        return (stripOrchPrefixOrSuffix(normalized), ModelEffortRank.parse(id))
    }

    /// Orchestrator 一级菜单展示名：`Orch <模型名>`（无模型名时退回 `Orch`）。
    public static func formatOrchestratorSlidePickerTitle(_ rawTitle: String) -> String {
        let parsed = parseOrchestratorName(rawTitle)
        return parsed.modelName.isEmpty ? "Orch" : "Orch \(parsed.modelName)"
    }

    public static func displayName(forID id: String, options: [ModelOption] = []) -> String {
        let key = id.trimmingCharacters(in: .whitespacesAndNewlines)
        if let match = options.first(where: { $0.id.caseInsensitiveCompare(key) == .orderedSame }),
           !match.name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            return normalizeDisplayName(match.name)
        }
        return formatIDAsDisplayName(key)
    }

    public static func isClaude(_ modelId: String) -> Bool {
        let lower = modelId.lowercased()
        if lower.contains("claude") { return true }
        return claudeEnumTokens.contains(where: { lower.contains($0) })
    }

    private static let ignoredPickerTags: Set<String> = ["new", "fast", "notice", "提示"]

    /// 格式化模型选择器选项展示名：过滤掉 "New" / "Fast" / "Notice" 等冗余特性标签及前导的点符号，保持手机端菜单简洁。
    public static func formatPickerLabel(name: String, tag: String?) -> String {
        var normalizedName = normalizeDisplayName(name)
        if AppUILanguage.current.usesIdeographicComma,
           let openParen = normalizedName.lastIndex(of: "("),
           normalizedName.hasSuffix(")"),
           openParen > normalizedName.startIndex {
            let prefix = String(normalizedName[..<openParen]).trimmingCharacters(in: .whitespaces)
            let inside = String(normalizedName[normalizedName.index(after: openParen)..<normalizedName.index(before: normalizedName.endIndex)]).trimmingCharacters(in: .whitespaces)
            if let rank = ModelEffortRank.parsePure(inside) {
                normalizedName = "\(prefix) (\(rank.displayLabel))"
            } else if inside.caseInsensitiveCompare("thinking") == .orderedSame || inside.caseInsensitiveCompare("think") == .orderedSame {
                normalizedName = "\(prefix) (思考)"
            }
        }
        guard let tag = tag?.trimmingCharacters(in: .whitespacesAndNewlines),
              !tag.isEmpty,
              !ignoredPickerTags.contains(tag.lowercased()) else {
            return normalizedName
        }
        return "\(normalizedName) · \(tag)"
    }

    public static func effortRank(forID id: String, options: [ModelOption] = []) -> ModelEffortRank? {
        if let direct = ModelEffortRank.parse(id) {
            return direct
        }
        let full = displayName(forID: id, options: options)
        if let openParen = full.lastIndex(of: "("), full.hasSuffix(")"), openParen > full.startIndex {
            let inside = String(full[full.index(after: openParen)..<full.index(before: full.endIndex)])
            if let r = ModelEffortRank.parsePure(inside) { return r }
            if let split = ModelEffortRank.extractTrailingEffort(from: inside) { return split.effort }
        }
        return nil
    }

    public static func providerKind(forID id: String) -> ModelProviderKind {
        let lower = id.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if isClaude(lower) { return .claude }
        if lower == "gemini-pro-coordinator" || lower.contains("orch") || orchestratorEnumTokens.contains(where: { lower.contains($0) }) {
            return .orchestrator
        }
        if lower.contains("gpt") { return .other }
        return .gemini
    }

    /// 顶栏与输入栏芯片紧凑展示名（优先查预设表，并在中文/日文环境下将思考强度缩写为「高 / 中 / 低 / 极高 / 思考」）
    public static func compactDisplayName(forID id: String, options: [ModelOption] = []) -> String {
        let key = id.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !key.isEmpty else { return "" }
        if let known = staticCompactDisplayNameByID[key.lowercased()] {
            return localizeCompactEffortSuffix(known)
        }
        let full = displayName(forID: key, options: options)
        return localizeCompactEffortSuffix(formatFullNameToCompact(full))
    }

    private static func localizeCompactEffortSuffix(_ compact: String) -> String {
        let lang = AppUILanguage.current
        guard lang.usesIdeographicComma else { return compact }
        guard let sepRange = compact.range(of: " · ", options: .backwards) else { return compact }
        let base = String(compact[..<sepRange.lowerBound])
        let suffix = String(compact[sepRange.upperBound...]).trimmingCharacters(in: .whitespacesAndNewlines)
        if let rank = ModelEffortRank.parsePure(suffix) {
            return "\(base) · \(rank.shortLabel)"
        }
        switch suffix.lowercased() {
        case "think", "thinking":
            return "\(base) · 思考"
        default:
            return compact
        }
    }

    public static func formatFullNameToCompact(_ full: String) -> String {
        let trimmed = normalizeDisplayName(full).trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return "" }
        if trimmed.lowercased().hasPrefix("orchestrator") {
            let parsed = parseOrchestratorName(trimmed)
            let base = parsed.modelName.isEmpty ? "Orch" : "Orch \(parsed.modelName)"
            if let effort = parsed.effort {
                return "\(base) · \(effort.shortLabel)"
            }
            return base
        }
        if let openParen = trimmed.lastIndex(of: "("),
           trimmed.hasSuffix(")"),
           openParen > trimmed.startIndex {
            var base = String(trimmed[..<openParen]).trimmingCharacters(in: .whitespaces)
            let insideStartIndex = trimmed.index(after: openParen)
            let insideEndIndex = trimmed.index(before: trimmed.endIndex)
            var variant = String(trimmed[insideStartIndex..<insideEndIndex]).trimmingCharacters(in: .whitespaces)
            
            if base.lowercased().hasPrefix("gemini 4 ") {
                base = String(base.dropFirst("gemini 4 ".count))
            } else if base.lowercased().hasPrefix("gemini ") {
                base = String(base.dropFirst("gemini ".count))
            } else if base.lowercased().hasPrefix("claude ") {
                base = String(base.dropFirst("claude ".count))
            } else if base.lowercased().hasPrefix("orchestrator") {
                base = "Orch"
            }
            
            if let rank = ModelEffortRank.parsePure(variant) {
                switch rank {
                case .noEffort: variant = "None"
                case .minimal: variant = "Min"
                case .low: variant = "Low"
                case .medium: variant = "Med"
                case .high: variant = "High"
                case .extra: variant = "XHigh"
                case .max: variant = "Max"
                case .ultra: variant = "Ultra"
                }
            } else if variant.lowercased() == "thinking" {
                variant = "Think"
            }
            return "\(base) · \(variant)"
        }
        
        var base = trimmed
        if base.lowercased().hasPrefix("gemini 4 ") {
            base = String(base.dropFirst("gemini 4 ".count))
        } else if base.lowercased().hasPrefix("gemini ") {
            base = String(base.dropFirst("gemini ".count))
        } else if base.lowercased().hasPrefix("claude ") {
            base = String(base.dropFirst("claude ".count))
        } else if base.lowercased().hasPrefix("orchestrator") {
            base = "Orch"
        }
        return base
    }

    private static let fallbackFamilyOrder: [String] = [
        "gemini-4-neon-low", "gemini-4-neon-medium", "gemini-4-neon-high", "gemini-4-neon-xhigh",
        "gemini-helium-low", "gemini-helium-medium", "gemini-helium-high", "gemini-helium-xhigh",
        "gemini-4-carbon-low", "gemini-4-carbon-medium", "gemini-4-carbon-high",
        "gemini-4-argon-low", "gemini-4-argon-medium", "gemini-4-argon-high",
        "gemini-4-hydrogen-low", "gemini-4-hydrogen-medium", "gemini-4-hydrogen-high", "gemini-4-hydrogen-xhigh",
        "gemini-3.8-flash-low", "gemini-3.8-flash-medium", "gemini-3.8-flash-high",
        "claude-opus-5-5-low", "claude-opus-5-5-medium", "claude-opus-5-5-high",
        "claude-sonnet-5-5-low", "claude-sonnet-5-5-medium", "claude-sonnet-5-5-high",
        "claude-opus-4-6-thinking", "claude-sonnet-4-6",
        "gemini-pro-orchestrator-neon", "gemini-pro-orchestrator", "gemini-pro-orchestrator-argon"
    ]

    public static var fallbackOptions: [ModelOption] {
        fallbackFamilyOrder.compactMap { key in
            guard let name = staticDisplayNameByID[key] else { return nil }
            return ModelOption(
                id: key,
                name: name,
                provider: providerKind(forID: key).rawValue
            )
        }
    }

    private static func providerSortRank(_ provider: String) -> Int {
        switch provider.lowercased() {
        case "gemini": return 0
        case "claude": return 1
        case "orchestrator": return 2
        default: return 3
        }
    }

    public static func isExcludedPickerModelID(_ id: String) -> Bool {
        let lower = id.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        return lower.contains("gpt-oss") || lower.hasSuffix("-disabled")
    }

    /// 将扁平模型列表按大类/家族归类（如 Gemini 4 Carbon、Gemini 4 Argon、Claude Opus 5.5、Orchestrator 等），
    /// 并按 Gemini (蓝) -> Claude (橙) -> Orchestrator (钛灰) -> Other 的厂商顺序排列，
    /// 用于长按呼出二级选择菜单（上下选模型、右滑选强度）。
    public static func modelFamilies(from options: [ModelOption]) -> [ModelFamily] {
        let filteredOptions = options.filter { !isExcludedPickerModelID($0.id) }
        let effectiveOptions: [ModelOption] = filteredOptions.isEmpty ? fallbackOptions : filteredOptions
        
        var familyMap: [String: (name: String, provider: String, variants: [ModelVariant])] = [:]
        var familyOrder: [String] = []
        
        for opt in effectiveOptions {
            if isExcludedPickerModelID(opt.id) { continue }
            let fullName = opt.name.isEmpty ? displayName(forID: opt.id, options: options) : normalizeDisplayName(opt.name)
            let p = opt.provider.lowercased()
            let familyProvider: String
            if isClaude(opt.id) || p == "claude" {
                familyProvider = "claude"
            } else if p == "orchestrator"
                || providerKind(forID: opt.id) == .orchestrator
                || fullName.lowercased().hasPrefix("orchestrator") {
                familyProvider = "orchestrator"
            } else if p == "gemini" || opt.id.lowercased().contains("gemini") {
                familyProvider = "gemini"
            } else {
                familyProvider = "other"
            }

            var familyName = fullName
            var variantLabel = String(localized: "默认")
            if familyProvider == "orchestrator" {
                let parsed = parseOrchestratorName(fullName, id: opt.id)
                familyName = parsed.modelName.isEmpty ? "Orchestrator" : "Orchestrator (\(parsed.modelName))"
                if let effort = parsed.effort {
                    variantLabel = effort.displayLabel
                }
            } else if let openParen = fullName.lastIndex(of: "("),
                      fullName.hasSuffix(")"),
                      openParen > fullName.startIndex {
                familyName = String(fullName[..<openParen]).trimmingCharacters(in: .whitespaces)
                let insideStartIndex = fullName.index(after: openParen)
                let insideEndIndex = fullName.index(before: fullName.endIndex)
                variantLabel = String(fullName[insideStartIndex..<insideEndIndex]).trimmingCharacters(in: .whitespaces)
            }
            
            let variant = ModelVariant(
                id: opt.id,
                label: variantLabel,
                rawName: fullName,
                tag: opt.tag,
                quotaPool: opt.quotaPool
            )
            
            if familyMap[familyName] == nil {
                familyOrder.append(familyName)
                familyMap[familyName] = (name: familyName, provider: familyProvider, variants: [variant])
            } else {
                familyMap[familyName]?.variants.append(variant)
            }
        }
        
        let ordered = familyOrder.compactMap { key -> ModelFamily? in
            guard let entry = familyMap[key] else { return nil }
            return ModelFamily(
                id: key,
                name: entry.name,
                provider: entry.provider,
                variants: entry.variants
            )
        }
        // 稳定分组排序：Gemini -> Claude -> Orchestrator -> Other，同厂商内保持目录原有顺序
        return ordered.enumerated().sorted { lhs, rhs in
            let lr = providerSortRank(lhs.element.provider)
            let rr = providerSortRank(rhs.element.provider)
            if lr != rr { return lr < rr }
            return lhs.offset < rhs.offset
        }.map { $0.element }
    }

    /// 按厂商分组并严格对齐长按模型胶囊上滑菜单顺序的可选模型列表：
    /// 1. 厂商顺序：Gemini -> Claude -> Orchestrator -> Other；
    /// 2. 模型家族顺序与 `modelFamilies(from:)`（模型胶囊上拉菜单一级列表）完全一致；
    /// 3. 同一模型家族内的思考强度按 `variantsTopToBottom` 固定排布：低 (Low) 在最上，极高 (XHigh) 在最下。
    public static func groupedPickerOptions(from options: [ModelOption]) -> [(provider: String, items: [ModelOption])] {
        let filtered = options.filter { !isExcludedPickerModelID($0.id) }
        let effective = filtered.isEmpty ? fallbackOptions : filtered
        var optionByID: [String: ModelOption] = [:]
        optionByID.reserveCapacity(effective.count)
        for opt in effective where optionByID[opt.id] == nil {
            optionByID[opt.id] = opt
        }

        let families = modelFamilies(from: effective)
        var buckets: [String: [ModelOption]] = [:]
        var seenIDs = Set<String>()

        for family in families {
            let p = family.provider.lowercased()
            let key = ["gemini", "claude", "orchestrator"].contains(p) ? p : "other"
            for variant in family.variantsTopToBottom {
                guard seenIDs.insert(variant.id).inserted,
                      let opt = optionByID[variant.id] else {
                    continue
                }
                buckets[key, default: []].append(opt)
            }
        }
        for opt in effective where seenIDs.insert(opt.id).inserted {
            let kind = providerKind(forID: opt.id).rawValue
            let resolved = (kind == "orchestrator" || opt.provider.isEmpty) ? kind : opt.provider.lowercased()
            let key = ["gemini", "claude", "orchestrator"].contains(resolved) ? resolved : "other"
            buckets[key, default: []].append(opt)
        }

        return ["gemini", "claude", "orchestrator", "other"].compactMap { key in
            guard let items = buckets[key], !items.isEmpty else { return nil }
            return (provider: key, items: items)
        }
    }

    /// 扁平化的全量可选模型列表，顺序与 `groupedPickerOptions(from:)` 及模型胶囊上滑菜单完全对齐。
    public static func allSortedOptions(from options: [ModelOption]) -> [ModelOption] {
        groupedPickerOptions(from: options).flatMap(\.items)
    }

    /// 为 /btw 旁路提问筛选最多 `limit` 个轻量/快速切模型候选（优先 Flash / Carbon Low / Neon Low / Sonnet Low，
    /// 每个模型家族至多保留 1 个最轻档位，排除主会话当前模型及 Orchestrator）。
    public static func btwQuickLightModels(
        from options: [ModelOption],
        excluding activeModelID: String,
        limit: Int = 3
    ) -> [ModelOption] {
        guard limit > 0 else { return [] }
        let sorted = allSortedOptions(from: options)
        let activeKey = activeModelID.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()

        var scored: [(rank: Int, idx: Int, option: ModelOption)] = []
        for (idx, opt) in sorted.enumerated() {
            let idLower = opt.id.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            if idLower.isEmpty || idLower == activeKey { continue }
            if providerKind(forID: opt.id) == .orchestrator
                || opt.provider.lowercased() == "orchestrator"
                || idLower.contains("orchestrator")
                || idLower.contains("coordinator") {
                continue
            }
            let r = btwLightweightRank(idLower: idLower, nameLower: opt.name.lowercased())
            if r < 99 {
                scored.append((r, idx, opt))
            }
        }
        scored.sort { a, b in
            if a.rank != b.rank { return a.rank < b.rank }
            return a.idx < b.idx
        }

        var result: [ModelOption] = []
        var seenFamilies = Set<String>()
        for item in scored {
            let famKey = btwBaseFamilyKey(for: item.option, options: sorted)
            if seenFamilies.insert(famKey).inserted {
                result.append(item.option)
                if result.count >= limit { break }
            }
        }
        return result
    }

    private static func btwLightweightRank(idLower: String, nameLower: String) -> Int {
        let s = idLower + " " + nameLower
        let isLow = idLower.hasSuffix("-low") || idLower.hasSuffix("-minimal") || idLower.hasSuffix("-none")
            || nameLower.contains("(low)") || nameLower.contains("(minimal)") || nameLower.contains("(none)")
        let isMedium = idLower.hasSuffix("-medium") || nameLower.contains("(medium)")
        let isHigh = idLower.hasSuffix("-high") || idLower.hasSuffix("-xhigh")
            || idLower.hasSuffix("-max") || idLower.hasSuffix("-ultra")
            || nameLower.contains("(high)") || nameLower.contains("(extra")
            || nameLower.contains("(max)") || nameLower.contains("(ultra)")
        let isFlash = s.contains("flash")
        let isCarbon = s.contains("carbon")
        let isHelium = s.contains("helium")
        let isNeon = s.contains("neon")
        let isSonnet = s.contains("sonnet")
        let isOpus = s.contains("opus")
        let isHydrogen = s.contains("hydrogen")

        if s.contains("flash-lite") || s.contains("haiku") || (isFlash && isLow) || (isCarbon && isLow) || (isHelium && isLow) {
            return 0
        }
        if (isFlash && !isHigh) || (isNeon && isLow) || (isSonnet && isLow) {
            return 1
        }
        if (isCarbon && isMedium) || (isHelium && isMedium) || isFlash || (isLow && !isOpus && !isHydrogen) {
            return 2
        }
        if (isNeon && isMedium) || (isSonnet && isMedium) || (isOpus && isLow) || (isHydrogen && isLow) {
            return 3
        }
        return 99
    }

    private static func btwBaseFamilyKey(for option: ModelOption, options: [ModelOption]) -> String {
        let full = normalizeDisplayName(displayName(forID: option.id, options: options))
        if let openParen = full.lastIndex(of: "("), full.hasSuffix(")"), openParen > full.startIndex {
            return String(full[..<openParen]).trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        }
        var id = option.id.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        for suffix in ["-ultra", "-max", "-xhigh", "-extra-high", "-high", "-medium", "-low", "-minimal", "-none"] where id.hasSuffix(suffix) {
            id = String(id.dropLast(suffix.count))
            break
        }
        return id
    }

    /// 输入框上方胶囊的文字：只有厂商名，保持简洁。
    public static func providerLabel(_ modelId: String) -> String {
        switch providerKind(forID: modelId) {
        case .claude: return "Claude"
        case .orchestrator: return "Orchestrator"
        case .other: return "GPT"
        case .gemini: return "Gemini"
        }
    }

    /// 单击胶囊在两个常用模型之间快速切换：
    /// 当前是常用模型 1 -> 切到常用模型 2；
    /// 当前是常用模型 2 或通过长按选中的其他模型 -> 切回常用模型 1。
    public static func toggleFavoriteTarget(
        current: String,
        favorite1: String,
        favorite2: String
    ) -> String {
        let f1 = favorite1.trimmingCharacters(in: .whitespacesAndNewlines)
        let f2 = favorite2.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !f1.isEmpty else { return f2.isEmpty ? current : f2 }
        guard !f2.isEmpty else { return f1 }
        if current.caseInsensitiveCompare(f1) == .orderedSame {
            return f2
        }
        return f1
    }

    /// 校验并修正常用模型：若已保存的模型在实时目录中下线/不可用，则自动替换为可用模型（尽量避开 `avoid`）。
    public static func validatedFavorite(
        saved: String,
        fallback: String,
        avoid: String? = nil,
        catalog: ModelsResponse
    ) -> String {
        guard catalog.isLive, !catalog.models.isEmpty else { return saved }
        let selectable = catalog.models.filter { !isExcludedPickerModelID($0.id) }
        guard !selectable.isEmpty else { return saved }
        if selectable.contains(where: { $0.id == saved }) {
            return saved
        }
        let isDifferentFromAvoid: (String) -> Bool = { id in
            guard let avoid, !avoid.isEmpty else { return true }
            return id.caseInsensitiveCompare(avoid) != .orderedSame
        }
        let savedProvider = providerKind(forID: saved).rawValue
        if let def = catalog.defaults[savedProvider],
           selectable.contains(where: { $0.id == def }),
           isDifferentFromAvoid(def) {
            return def
        }
        if selectable.contains(where: { $0.id == fallback }), isDifferentFromAvoid(fallback) {
            return fallback
        }
        if let diff = selectable.first(where: { isDifferentFromAvoid($0.id) })?.id {
            return diff
        }
        return selectable.first?.id ?? saved
    }

    /// 胶囊点击后要切到的默认模型：Ultra 账号在 Gemini → Claude → Orchestrator 间循环；否则 Gemini ↔ Claude。
    public static func toggleTarget(
        current: String,
        geminiDefault: String,
        claudeDefault: String,
        orchestratorDefault: String = fallbackOrchestrator,
        hasOrchestrator: Bool = false
    ) -> String {
        switch providerKind(forID: current) {
        case .gemini:
            return claudeDefault
        case .claude:
            return hasOrchestrator ? orchestratorDefault : geminiDefault
        case .orchestrator, .other:
            return geminiDefault
        }
    }

    /// 拆出模型家族前缀与思考档位后缀（用于老会话不可用模型按同家族就近降级）。
    private static func splitModelBaseAndEffort(_ id: String) -> (base: String, effort: String) {
        let lower = id.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let suffixes: [(suffix: String, norm: String)] = [
            ("-ultra", "ultra"),
            ("-max", "max"),
            ("-extra-high", "xhigh"),
            ("-xhigh", "xhigh"),
            ("-high", "high"),
            ("-medium", "medium"),
            ("-low", "low"),
            ("-minimal", "minimal"),
            ("-none", "none"),
        ]
        for item in suffixes where lower.hasSuffix(item.suffix) && lower.count > item.suffix.count {
            return (String(lower.dropLast(item.suffix.count)), item.norm)
        }
        return (lower, "")
    }

    private static func effortFallbackOrder(for effort: String) -> [String] {
        switch effort.lowercased() {
        case "ultra": return ["max", "xhigh", "high", "medium", "low", "minimal", "none"]
        case "max": return ["xhigh", "high", "ultra", "medium", "low", "minimal", "none"]
        case "xhigh": return ["high", "max", "medium", "ultra", "low", "minimal", "none"]
        case "high": return ["medium", "xhigh", "max", "low", "ultra", "minimal", "none"]
        case "medium": return ["high", "low", "xhigh", "minimal", "max", "ultra", "none"]
        case "low": return ["medium", "minimal", "high", "none", "xhigh", "max", "ultra"]
        case "minimal": return ["low", "none", "medium", "high", "xhigh", "max", "ultra"]
        case "none": return ["minimal", "low", "medium", "high", "xhigh", "max", "ultra"]
        default: return ["high", "medium", "xhigh", "max", "ultra", "low", "minimal", "none"]
        }
    }

    /// 校验会话当前选中模型是否仍在实时可选目录中；若因账号降级（如 Pro -> Free）或切号不可用，
    /// 按「同家族就近档位 -> 同厂商实时默认 -> 首选常用模型 -> 网关全局默认」自动回落。
    /// 非实时目录（离线/冷启动）不做任何改动。
    public static func validatedActive(
        _ model: String,
        favorite1: String,
        catalog: ModelsResponse?
    ) -> String {
        let trimmed = model.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty,
              let catalog,
              catalog.isLive,
              !catalog.models.isEmpty else {
            return model
        }
        let selectable = catalog.models.filter { !isExcludedPickerModelID($0.id) }
        guard !selectable.isEmpty else { return model }

        if let exact = selectable.first(where: { $0.id.caseInsensitiveCompare(trimmed) == .orderedSame }) {
            return exact.id
        }

        // Orchestrator 不可用时，优先匹配同名底层常规模型家族（如 Orch Neon High -> Neon High -> Hydrogen）。
        let candidateHint = resolvedPlannerModelID(forOrchestratorID: trimmed) ?? trimmed
        if let exactHint = selectable.first(where: { $0.id.caseInsensitiveCompare(candidateHint) == .orderedSame }) {
            return exactHint.id
        }

        let (base, effort) = splitModelBaseAndEffort(candidateHint)
        if !base.isEmpty {
            for wantEffort in effortFallbackOrder(for: effort) {
                if let match = selectable.first(where: { opt in
                    let (oBase, oEff) = splitModelBaseAndEffort(opt.id)
                    return oBase == base && oEff == wantEffort
                }) {
                    return match.id
                }
            }
            if let sameFamily = selectable.first(where: { splitModelBaseAndEffort($0.id).base == base }) {
                return sameFamily.id
            }
        }

        let targetProvider = providerKind(forID: candidateHint).rawValue
        if targetProvider != "orchestrator" && targetProvider != "other" {
            if let def = catalog.defaults[targetProvider],
               let match = selectable.first(where: { $0.id.caseInsensitiveCompare(def) == .orderedSame }) {
                return match.id
            }
            if let sameProv = selectable.first(where: {
                let k = providerKind(forID: $0.id).rawValue
                return k != "orchestrator" && ($0.provider.lowercased() == targetProvider || k == targetProvider)
            }) {
                return sameProv.id
            }
        }

        let fav1 = favorite1.trimmingCharacters(in: .whitespacesAndNewlines)
        if !fav1.isEmpty,
           let favMatch = selectable.first(where: { $0.id.caseInsensitiveCompare(fav1) == .orderedSame }) {
            return favMatch.id
        }
        for prov in ["gemini", "claude"] {
            if let def = catalog.defaults[prov],
               let match = selectable.first(where: { $0.id.caseInsensitiveCompare(def) == .orderedSame }) {
                return match.id
            }
        }
        return selectable.first?.id ?? model
    }

    /// 网关推送的 activeModel 如何落到界面状态：
    /// 为空保持当前；拿到裸枚举（MODEL_...）时优先查实时目录与静态枚举映射；
    /// 当传入实时目录（`catalog.isLive == true`）且目标模型已不可用时自动回落至当前账号可用模型。
    public static func resolveActive(
        raw: String?,
        current: String,
        geminiDefault: String,
        claudeDefault: String,
        orchestratorDefault: String = fallbackOrchestrator,
        catalog: ModelsResponse? = nil
    ) -> String {
        let value = (raw ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        if value.isEmpty {
            return validatedActive(current, favorite1: geminiDefault, catalog: catalog)
        }
        var resolved = value
        if value.uppercased().hasPrefix("MODEL_") {
            if let liveMatch = catalog?.models.first(where: { $0.enum?.caseInsensitiveCompare(value) == .orderedSame })?.id {
                resolved = liveMatch
            } else if let known = staticIDByEnum[value] {
                resolved = known
            } else {
                switch providerKind(forID: value) {
                case .claude: resolved = claudeDefault
                case .orchestrator: resolved = orchestratorDefault
                case .gemini, .other: resolved = geminiDefault
                }
            }
        }
        return validatedActive(resolved, favorite1: geminiDefault, catalog: catalog)
    }

    /// 设置里保存的默认模型已不在实时列表时，换成网关建议的默认值。兜底（非实时）列表不触发重置。
    public static func validated(saved: String, provider: String, catalog: ModelsResponse) -> String {
        guard catalog.isLive else { return saved }
        let p = provider.lowercased()
        let matchesProvider: (ModelOption) -> Bool = { opt in
            let kind = providerKind(forID: opt.id).rawValue
            if kind == "orchestrator" { return p == "orchestrator" }
            return opt.provider.lowercased() == p || kind == p
        }
        if catalog.models.contains(where: { $0.id == saved && matchesProvider($0) }) { return saved }
        if let def = catalog.defaults[provider],
           catalog.models.contains(where: { $0.id == def && matchesProvider($0) }) {
            return def
        }
        return catalog.models.first(where: matchesProvider)?.id ?? saved
    }

    private nonisolated static let extractModelEnumRegexes: [NSRegularExpression] = [
        #""planModel"\s*:\s*"(MODEL_[A-Za-z0-9_]+)""#,
        #"(MODEL_[A-Za-z0-9_]+)"#
    ].compactMap { try? NSRegularExpression(pattern: $0) }

    /// 从缓存的 cascadeConfigRaw 里取出规划模型枚举（planModel 优先，否则第一个 MODEL_ 记号）。
    public static func extractModelEnum(fromConfig cfg: String) -> String? {
        let range = NSRange(cfg.startIndex..., in: cfg)
        for regex in extractModelEnumRegexes {
            if let m = regex.firstMatch(in: cfg, range: range), m.numberOfRanges > 1,
               let r = Range(m.range(at: 1), in: cfg) {
                return String(cfg[r])
            }
        }
        return nil
    }
}

// MARK: - 目录缓存

/// 缓存最近一次取到的模型目录：设置页展示、id ↔ 枚举互查都读它。离线或网关未更新时回退到内置映射。
@MainActor
@Observable
public final class ModelCatalogStore {
    public static let shared = ModelCatalogStore()
    private static let storageKey = "antigravity.model_catalog_json"

    public private(set) var catalog: ModelsResponse?
    public private(set) var isLoading = false
    public private(set) var loadFailed = false
    private var lastRefreshedAt: Date = .distantPast
    private var lastRefreshedBaseURL: String? = nil
    private var lastMutationGeneration: UInt64 = 0
    private var syncTask: Task<Void, Never>? = nil
    private var orchExecSyncTask: Task<Void, Never>? = nil

    private init() {
        if let data = UserDefaults.standard.data(forKey: Self.storageKey),
           let saved = try? JSONDecoder().decode(ModelsResponse.self, from: data) {
            catalog = saved
        }
    }

    /// 所有可用模型（实时/缓存目录优先，离线时退回内置常用列表），与模型胶囊上滑菜单顺序对齐：
    /// 按 Gemini -> Claude -> Orchestrator -> Other 分组，同家族内按 低 -> 中 -> 高 -> 极高 排序。
    public var allOptions: [ModelOption] {
        ModelDefaultsLogic.allSortedOptions(from: catalog?.models ?? [])
    }

    /// 按厂商分组的全量可选模型，顺序与模型胶囊上滑菜单及 `allOptions` 严格一致。
    public var groupedPickerOptions: [(provider: String, items: [ModelOption])] {
        ModelDefaultsLogic.groupedPickerOptions(from: catalog?.models ?? [])
    }

    /// 当前账号可用的 Orchestrator 执行模型列表（全思考档位）；无 Orchestrator 权限时为空。
    public var orchestratorExecutorOptions: [ModelOption] {
        catalog?.orchestratorExecutorOptions ?? []
    }

    /// 电脑端全局 Orchestrator 执行模型 ID（空字符串表示「自动（默认）」）。
    public var orchestratorExecutorModel: String {
        let raw = catalog?.orchestratorExecutorModel
            ?? catalog?.modelPreferences?.orchestratorExecutorModel
            ?? ""
        return raw.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    public func options(for provider: String) -> [ModelOption] {
        let p = provider.lowercased()
        return (catalog?.models ?? []).filter { opt in
            let kind = ModelDefaultsLogic.providerKind(forID: opt.id).rawValue
            if kind == "orchestrator" { return p == "orchestrator" }
            return opt.provider.lowercased() == p || kind == p
        }
    }

    /// 当前账号实时模型目录中是否包含 Orchestrator（Ultra 账号专属）。
    public var hasOrchestratorModels: Bool {
        !options(for: "orchestrator").isEmpty
    }

    public func modelFamilies(for provider: String? = nil) -> [ModelFamily] {
        let all = ModelDefaultsLogic.modelFamilies(from: catalog?.models ?? [])
        guard let provider = provider?.lowercased(), !provider.isEmpty else { return all }
        let filtered = all.filter { $0.provider.lowercased() == provider }
        return filtered.isEmpty ? all : filtered
    }

    public var modelFamilies: [ModelFamily] {
        modelFamilies(for: nil)
    }

    public func compactDisplayName(forID id: String) -> String {
        ModelDefaultsLogic.compactDisplayName(forID: id, options: catalog?.models ?? [])
    }

    public func displayName(forID id: String) -> String? {
        catalog?.models.first(where: { $0.id.caseInsensitiveCompare(id) == .orderedSame })?.name
    }

    /// 始终返回人类可读的统一展示名（实时目录 → 静态映射 → 规范格式化），不暴露小写裸 ID。
    public func resolvedDisplayName(forID id: String) -> String {
        ModelDefaultsLogic.displayName(forID: id, options: catalog?.models ?? [])
    }

    /// 枚举：目录里有就用目录的，没有就回退到内置静态映射表。
    public func modelEnum(forID id: String) -> String? {
        if let found = catalog?.models.first(where: { $0.id == id })?.enum, !found.isEmpty {
            return found
        }
        return ModelDefaultsLogic.staticEnumByID[id.lowercased()]
    }

    public func id(forEnum modelEnum: String) -> String? {
        if let found = catalog?.models.first(where: { $0.enum == modelEnum })?.id, !found.isEmpty {
            return found
        }
        return ModelDefaultsLogic.staticIDByEnum[modelEnum]
    }

    /// 用来自会话接口/流推送的最新桌面端选中模型同步本地目录缓存，避免跨会话切换读到旧缓存。
    public func updateDesktopActiveModel(_ model: String?, name: String? = nil) {
        guard let model, !model.isEmpty else { return }
        let normalizedName = (name?.isEmpty == false) ? name : nil
        if var existing = catalog {
            if existing.desktopActiveModel == model &&
                (normalizedName == nil || existing.desktopActiveModelName == normalizedName) {
                return
            }
            existing.desktopActiveModel = model
            if let normalizedName {
                existing.desktopActiveModelName = normalizedName
            }
            catalog = existing
            if let data = try? JSONEncoder().encode(existing) {
                UserDefaults.standard.set(data, forKey: Self.storageKey)
            }
        } else {
            let seeded = ModelsResponse(
                models: ModelDefaultsLogic.fallbackOptions,
                defaults: [:],
                live: false,
                desktopActiveModel: model,
                desktopActiveModelName: normalizedName
            )
            catalog = seeded
            if let data = try? JSONEncoder().encode(seeded) {
                UserDefaults.standard.set(data, forKey: Self.storageKey)
            }
        }
    }

    /// 切换多主机网关时重置目录刷新状态，避免沿用上一台电脑的模型与账号偏好缓存。
    public func resetForGatewaySwitch() {
        syncTask?.cancel()
        syncTask = nil
        orchExecSyncTask?.cancel()
        orchExecSyncTask = nil
        lastRefreshedAt = .distantPast
        lastRefreshedBaseURL = nil
        catalog = nil
    }

    private static let isoTimestampFormatter = ISO8601DateFormatter()

    /// 用户在设置页主动修改首选/次选模型：立即更新本地配置，并按 Last-Write-Wins 通过网关按当前账号持久化保存。
    public func saveFavoriteModels(
        favorite1: String,
        favorite2: String,
        settings: AppSettings,
        baseURL: URL?,
        apiClient: APIClient = .shared
    ) {
        let fav1 = favorite1.trimmingCharacters(in: .whitespacesAndNewlines)
        let fav2 = favorite2.trimmingCharacters(in: .whitespacesAndNewlines)
        let oldFav1 = settings.favoriteModel1
        if !fav1.isEmpty {
            settings.favoriteModel1 = fav1
            if settings.activeModel == oldFav1 {
                settings.activeModel = fav1
            }
        }
        if !fav2.isEmpty {
            settings.favoriteModel2 = fav2
        }
        DiscoveryTooltipStore.shared.markFavoriteModelsSettingUsed()

        lastMutationGeneration &+= 1
        let gen = lastMutationGeneration
        let startEpoch = GatewayRuntimeState.shared.epoch

        if var existing = catalog {
            existing.modelPreferences = ModelPreferencesResponse(
                account: existing.accountEmail ?? existing.modelPreferences?.account,
                favoriteModel1: settings.favoriteModel1,
                favoriteModel2: settings.favoriteModel2,
                orchestratorExecutorModel: existing.orchestratorExecutorModel ?? existing.modelPreferences?.orchestratorExecutorModel,
                updatedAt: Self.isoTimestampFormatter.string(from: Date()),
                customized: true,
                source: (existing.accountEmail?.isEmpty == false) ? "account" : "default"
            )
            catalog = existing
            if let data = try? JSONEncoder().encode(existing) {
                UserDefaults.standard.set(data, forKey: Self.storageKey)
            }
        }

        guard let baseURL else { return }
        let targetFav1 = settings.favoriteModel1
        let targetFav2 = settings.favoriteModel2
        syncTask?.cancel()
        syncTask = Task { @MainActor [weak self] in
            do {
                let saved = try await apiClient.saveModelPreferences(
                    favoriteModel1: targetFav1,
                    favoriteModel2: targetFav2,
                    ifUnset: false,
                    baseURL: baseURL
                )
                guard let self,
                      self.lastMutationGeneration == gen,
                      GatewayRuntimeState.shared.epoch == startEpoch else { return }
                if var existing = self.catalog {
                    existing.modelPreferences = saved
                    if let acc = saved.account, !acc.isEmpty {
                        existing.accountEmail = acc
                    }
                    self.catalog = existing
                    if let data = try? JSONEncoder().encode(existing) {
                        UserDefaults.standard.set(data, forKey: Self.storageKey)
                    }
                }
            } catch {
                // 离线或旧版本网关 404 时静默保留本地配置
            }
        }
    }

    /// 用户在设置页主动修改 Orchestrator 全局执行模型（空字符串 = 自动/默认）：
    /// 立即乐观更新本地缓存，并通过网关原子写回 ~/.gemini/config/config.json 与刷新 orchSpecs。
    public func saveOrchestratorExecutorModel(
        _ modelID: String,
        baseURL: URL?,
        apiClient: APIClient = .shared
    ) {
        let trimmed = modelID.trimmingCharacters(in: .whitespacesAndNewlines)
        let normalizedOpt: String? = trimmed.isEmpty ? nil : trimmed

        lastMutationGeneration &+= 1
        let gen = lastMutationGeneration
        let startEpoch = GatewayRuntimeState.shared.epoch

        if var existing = catalog {
            existing.orchestratorExecutorModel = normalizedOpt
            if var prefs = existing.modelPreferences {
                prefs.orchestratorExecutorModel = normalizedOpt
                existing.modelPreferences = prefs
            }
            catalog = existing
            if let data = try? JSONEncoder().encode(existing) {
                UserDefaults.standard.set(data, forKey: Self.storageKey)
            }
        }

        guard let baseURL else { return }
        orchExecSyncTask?.cancel()
        orchExecSyncTask = Task { @MainActor [weak self] in
            do {
                let saved = try await apiClient.saveOrchestratorExecutorModel(trimmed, baseURL: baseURL)
                guard let self,
                      self.lastMutationGeneration == gen,
                      GatewayRuntimeState.shared.epoch == startEpoch else { return }
                let resolved = saved.orchestratorExecutorModel?.trimmingCharacters(in: .whitespacesAndNewlines)
                let resolvedOpt = (resolved?.isEmpty == false) ? resolved : nil
                if var existing = self.catalog {
                    existing.orchestratorExecutorModel = resolvedOpt
                    if var prefs = existing.modelPreferences {
                        prefs.orchestratorExecutorModel = resolvedOpt
                        existing.modelPreferences = prefs
                    }
                    self.catalog = existing
                    if let data = try? JSONEncoder().encode(existing) {
                        UserDefaults.standard.set(data, forKey: Self.storageKey)
                    }
                }
            } catch {
                // 离线或旧版本网关不支持时静默保留，下次 refresh 自动对齐
            }
        }
    }

    private func shouldSeedLegacyPreferences(
        fav1: String,
        fav2: String,
        catalog: ModelsResponse
    ) -> Bool {
        guard catalog.isLive,
              let remote = catalog.modelPreferences,
              !remote.customized else {
            return false
        }
        let default1 = catalog.defaults["gemini"] ?? ModelDefaultsLogic.fallbackGemini
        let default2 = catalog.defaults["claude"] ?? ModelDefaultsLogic.fallbackClaude
        let isCustom1 = fav1.caseInsensitiveCompare(ModelDefaultsLogic.fallbackGemini) != .orderedSame
            && fav1.caseInsensitiveCompare(default1) != .orderedSame
        let isCustom2 = fav2.caseInsensitiveCompare(ModelDefaultsLogic.fallbackClaude) != .orderedSame
            && fav2.caseInsensitiveCompare(default2) != .orderedSame
        return isCustom1 || isCustom2
    }

    /// 仅在目录缺失、宿主机地址变更或超过 maxAge 时刷新，避免页面切换重复打网关。
    /// 非强制刷新命中网关 5 分钟内存缓存（零上游 RPC），20 秒窗口可让跨设备模型设置近实时同步。
    public func refreshIfNeeded(settings: AppSettings, baseURL: URL, maxAge: TimeInterval = 20) async {
        if isLoading { return }
        let sameHost = lastRefreshedBaseURL == baseURL.absoluteString
        if sameHost, let cat = catalog, cat.isLive, Date().timeIntervalSince(lastRefreshedAt) < maxAge {
            return
        }
        await refresh(settings: settings, baseURL: baseURL, force: false)
    }

    /// 从网关刷新目录；成功后同步当前账号的跨端首选/次选模型并校验可用性。
    public func refresh(apiClient: APIClient = .shared, settings: AppSettings, baseURL: URL, force: Bool = false) async {
        if !isLoading { isLoading = true }
        if loadFailed { loadFailed = false }
        let startGen = lastMutationGeneration
        let startEpoch = GatewayRuntimeState.shared.epoch
        defer {
            if isLoading { isLoading = false }
        }
        do {
            let fresh = try await apiClient.fetchModels(baseURL: baseURL, refresh: force)
            guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
            lastRefreshedAt = Date()
            lastRefreshedBaseURL = baseURL.absoluteString
            if catalog != fresh {
                catalog = fresh
                if let data = try? JSONEncoder().encode(fresh) {
                    UserDefaults.standard.set(data, forKey: Self.storageKey)
                }
            }
            guard startGen == lastMutationGeneration else { return }

            let oldFav1 = settings.favoriteModel1
            let candidateFav1: String
            let candidateFav2: String
            if let remote = fresh.modelPreferences, remote.customized {
                DiscoveryTooltipStore.shared.markFavoriteModelsSettingUsed()
                let r1 = remote.favoriteModel1?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
                let r2 = remote.favoriteModel2?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
                candidateFav1 = r1.isEmpty ? settings.favoriteModel1 : r1
                candidateFav2 = r2.isEmpty ? settings.favoriteModel2 : r2
            } else {
                candidateFav1 = settings.favoriteModel1
                candidateFav2 = settings.favoriteModel2
            }

            let validatedFav1 = ModelDefaultsLogic.validatedFavorite(
                saved: candidateFav1,
                fallback: ModelDefaultsLogic.fallbackGemini,
                avoid: nil,
                catalog: fresh
            )
            let validatedFav2 = ModelDefaultsLogic.validatedFavorite(
                saved: candidateFav2,
                fallback: ModelDefaultsLogic.fallbackClaude,
                avoid: validatedFav1,
                catalog: fresh
            )
            if settings.favoriteModel1 != validatedFav1 {
                settings.favoriteModel1 = validatedFav1
            }
            if settings.favoriteModel2 != validatedFav2 {
                settings.favoriteModel2 = validatedFav2
            }
            if fresh.isLive && (!fresh.models.contains(where: { $0.id == settings.activeModel }) || settings.activeModel == oldFav1) {
                if settings.activeModel != validatedFav1 {
                    settings.activeModel = validatedFav1
                }
            }

            // 升级过渡：网关尚无任何已保存配置，但本机已有用户自定义的首选/次选模型时，一次性静默迁移到网关（ifUnset 不覆盖）。
            if shouldSeedLegacyPreferences(fav1: validatedFav1, fav2: validatedFav2, catalog: fresh) {
                DiscoveryTooltipStore.shared.markFavoriteModelsSettingUsed()
                Task { @MainActor [weak self] in
                    guard let self,
                          self.lastMutationGeneration == startGen,
                          GatewayRuntimeState.shared.epoch == startEpoch else { return }
                    if let saved = try? await apiClient.saveModelPreferences(
                        favoriteModel1: validatedFav1,
                        favoriteModel2: validatedFav2,
                        ifUnset: true,
                        baseURL: baseURL
                    ),
                       self.lastMutationGeneration == startGen,
                       GatewayRuntimeState.shared.epoch == startEpoch,
                       var existing = self.catalog {
                        existing.modelPreferences = saved
                        if self.catalog != existing {
                            self.catalog = existing
                            if let data = try? JSONEncoder().encode(existing) {
                                UserDefaults.standard.set(data, forKey: Self.storageKey)
                            }
                        }
                    }
                }
            }
        } catch {
            if !loadFailed { loadFailed = true }
        }
    }
}
