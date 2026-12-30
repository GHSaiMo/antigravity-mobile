import SwiftUI
import UIKit

// MARK: - 二级子页：推理通道与自有 API Key 配置

struct AIAssistEngineSettingsView: View {
    var target: AIAssistChannelTarget = .assist

    @State private var manager = AIAssistManager.shared
    @State private var settings = AppSettings.shared

    @State private var followPrimaryChannel: Bool = false
    @State private var selectedEngineMode: AIAssistEngineMode = .openai
    @State private var draftAppId: String = ""
    @State private var draftApiKey: String = ""
    @State private var draftBaseURL: String = ""
    @State private var draftModel: String = ""
    @State private var draftProtocol: String = ""
    @State private var revealApiKey: Bool = false
    @State private var showRemoteModelSheet: Bool = false

    private var isTranslationTarget: Bool {
        target == .translation
    }

    private var activeProviderSpec: AIAssistProviderSpec? {
        manager.providerSpec(for: selectedEngineMode)
    }

    private var effectiveUsesBaseURL: Bool {
        activeProviderSpec?.effectiveUsesBaseUrl ?? !selectedEngineMode.isFreeMachine
    }

    private var effectiveUsesModel: Bool {
        activeProviderSpec?.effectiveUsesModel ?? (!selectedEngineMode.isTranslationOnly || selectedEngineMode == .openaiMT)
    }

    private var effectiveAcceptsApiKey: Bool {
        activeProviderSpec?.effectiveAcceptsApiKey ?? !selectedEngineMode.isFreeMachine
    }

    private var effectiveRequiresApiKey: Bool {
        activeProviderSpec?.effectiveRequiresApiKey ?? (effectiveAcceptsApiKey && selectedEngineMode != .deeplx && selectedEngineMode != .libretranslate && selectedEngineMode != .openaiMT)
    }

    private var isTranslationOnlySpec: Bool {
        activeProviderSpec?.isTranslationOnly ?? selectedEngineMode.isTranslationOnly
    }

    private var usesKeyPairCredentials: Bool {
        activeProviderSpec?.usesKeyPairCredentials ?? (selectedEngineMode == .youdao)
    }

    private var hasFormFields: Bool {
        effectiveUsesBaseURL || effectiveUsesModel || effectiveAcceptsApiKey
    }

    private var gatewayEndpointPresets: [AIAssistEndpointPreset] {
        guard effectiveUsesBaseURL else { return [] }
        return activeProviderSpec?.endpointPresets ?? []
    }

    private var modelQuickPresets: [String] {
        guard effectiveUsesModel else { return [] }
        return activeProviderSpec?.recommendedModels ?? []
    }

    private var currentSlotKey: String {
        manager.originSlotKey(mode: selectedEngineMode, baseURL: draftBaseURL)
    }

    private var currentSlotSavedMaskedKey: String? {
        manager.savedMaskedKey(for: selectedEngineMode, baseURL: draftBaseURL, target: target)
    }

    private var hasCachedRemoteModelsForCurrentSlot: Bool {
        !manager.remoteModels.isEmpty && manager.remoteModelsSlotKey == currentSlotKey
    }

    private func localizedProviderTitle(for spec: AIAssistProviderSpec) -> String {
        switch spec.id.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
        case "builtin":
            return AIAssistEngineMode.builtin.displayTitle
        case "gemini", "google":
            return AIAssistEngineMode.gemini.displayTitle
        case "openai", "openai-compatible", "compatible":
            return AIAssistEngineMode.openai.displayTitle
        case "anthropic", "claude":
            return AIAssistEngineMode.anthropic.displayTitle
        case "youdao", "youdao_translate":
            return AIAssistEngineMode.youdao.displayTitle
        case "openai_mt", "openai-mt":
            return AIAssistEngineMode.openaiMT.displayTitle
        default:
            return spec.name.isEmpty ? spec.id : spec.name
        }
    }

    private func categoryDisplayTitle(for category: String) -> String {
        switch category {
        case "machine_free":
            return String(localized: "免费机翻")
        case "machine_api":
            return String(localized: "机器翻译 API")
        case "dedicated_mt":
            return String(localized: "专用翻译模型")
        case "llm":
            return String(localized: "通用大模型")
        default:
            return category
        }
    }

    private var categorizedTranslationProviders: [(category: String, specs: [AIAssistProviderSpec])] {
        let all = manager.availableProviders(for: .translation)
        let order = ["machine_free", "machine_api", "dedicated_mt", "llm"]
        let grouped = Dictionary(grouping: all, by: { $0.effectiveCategory })
        let known = order.compactMap { cat -> (String, [AIAssistProviderSpec])? in
            guard let list = grouped[cat], !list.isEmpty else { return nil }
            return (cat, list)
        }
        let extra = grouped.keys.filter { !order.contains($0) }.sorted().compactMap { cat -> (String, [AIAssistProviderSpec])? in
            guard let list = grouped[cat], !list.isEmpty else { return nil }
            return (cat, list)
        }
        return known + extra
    }

    private func providerMenuTitle(for spec: AIAssistProviderSpec) -> String {
        let base = localizedProviderTitle(for: spec)
        guard spec.isTranslationOnly else { return base }
        let tag: String
        if spec.effectiveCategory == "dedicated_mt" {
            tag = String(localized: "专用翻译")
        } else if spec.effectiveAcceptsApiKey {
            tag = String(localized: "机器翻译")
        } else {
            tag = String(localized: "免费免密钥")
        }
        return "\(base) · \(tag)"
    }

    private var providerNoticeBanner: (text: String, color: Color)? {
        guard !followPrimaryChannel else { return nil }
        let serverNotice = (activeProviderSpec?.notice ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        if selectedEngineMode == .builtin {
            let text = serverNotice.isEmpty
                ? String(localized: "说明：Antigravity 内置引擎通过本地 language_server 的 GetModelResponse RPC 调用轻量模型执行翻译/推理，会消耗少量 Antigravity 订阅额度。如果您担心额度或账号风控风险，建议选择 OpenAI 兼容、Gemini 或 Anthropic 等自定义推理/翻译引擎。")
                : serverNotice
            return (text, .orange)
        }
        let deeplHint = selectedEngineMode == .deepl
            ? String(localized: "Base URL 留空时，密钥以 :fx 结尾使用 Free，否则使用 Pro。")
            : ""
        let youdaoFallbackNotice = (selectedEngineMode == .youdao && serverNotice.isEmpty)
            ? String(localized: "采用有道智云文本翻译 API v3（SHA256 签名），国内直连无需代理；需在有道智云控制台创建应用并绑定「文本翻译」服务。")
            : ""
        let combined = [serverNotice, deeplHint, youdaoFallbackNotice].filter { !$0.isEmpty }.joined(separator: " ")
        guard !combined.isEmpty else { return nil }
        let useIndigo = selectedEngineMode == .youdao || serverNotice.isEmpty
        return (combined, useIndigo ? .indigo : .orange)
    }

    private var selectedProviderTitle: String {
        if isTranslationTarget && followPrimaryChannel {
            return String(localized: "跟随智能辅助引擎")
        }
        if let spec = activeProviderSpec {
            return localizedProviderTitle(for: spec)
        }
        return selectedEngineMode.displayTitle
    }

    private var activeEffectiveModelText: String {
        isTranslationTarget ? manager.translateEngineActiveDisplayText : manager.engineSummaryLabel
    }

    var body: some View {
        Form {
            Section(
                header: Text(String(localized: "引擎来源")),
                footer: Text(engineFooterText)
            ) {
                HStack(spacing: 8) {
                    Text(String(localized: "服务商"))
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)
                        .layoutPriority(1)
                    Spacer(minLength: 8)
                    Menu {
                        if isTranslationTarget {
                            let inheritTitle = String(localized: "跟随智能辅助引擎")
                            Button {
                                selectFollowPrimary()
                            } label: {
                                if followPrimaryChannel {
                                    Label(inheritTitle, systemImage: "checkmark")
                                } else {
                                    Text(inheritTitle)
                                }
                            }
                            ForEach(categorizedTranslationProviders, id: \.category) { group in
                                Section(categoryDisplayTitle(for: group.category)) {
                                    ForEach(group.specs) { spec in
                                        let mode = AIAssistEngineMode.from(spec.id)
                                        let title = providerMenuTitle(for: spec)
                                        Button {
                                            selectEngineMode(mode)
                                        } label: {
                                            if !followPrimaryChannel && selectedEngineMode == mode {
                                                Label(title, systemImage: "checkmark")
                                            } else {
                                                Text(title)
                                            }
                                        }
                                    }
                                }
                            }
                        } else {
                            ForEach(manager.availableProviders(for: target)) { spec in
                                let mode = AIAssistEngineMode.from(spec.id)
                                let title = providerMenuTitle(for: spec)
                                Button {
                                    selectEngineMode(mode)
                                } label: {
                                    if !followPrimaryChannel && selectedEngineMode == mode {
                                        Label(title, systemImage: "checkmark")
                                    } else {
                                        Text(title)
                                    }
                                }
                            }
                        }
                    } label: {
                        HStack(spacing: 4) {
                            Text(selectedProviderTitle)
                                .font(.subheadline)
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .minimumScaleFactor(0.68)
                                .allowsTightening(true)
                            Image(systemName: "chevron.up.chevron.down")
                                .font(.system(size: 11, weight: .semibold))
                                .foregroundColor(.secondary.opacity(0.75))
                        }
                        .contentShape(Rectangle())
                    }
                    .disabled(settings.isDemoMode)
                }

                HStack(spacing: 8) {
                    Text(String(localized: "当前生效模型"))
                        .lineLimit(1)
                        .layoutPriority(1)
                    Spacer(minLength: 8)
                    Text(activeEffectiveModelText)
                        .font(.subheadline)
                        .foregroundColor(.secondary)
                        .lineLimit(2)
                        .minimumScaleFactor(0.80)
                        .allowsTightening(true)
                        .multilineTextAlignment(.trailing)
                }

                if isTranslationTarget && followPrimaryChannel {
                    let isPrimaryReady = manager.isAvailable
                    HStack(alignment: .top, spacing: 8) {
                        Image(systemName: isPrimaryReady ? "link.circle.fill" : "exclamationmark.circle.fill")
                            .font(.system(size: 14, weight: .semibold))
                            .foregroundColor(isPrimaryReady ? .indigo : .orange)
                            .padding(.top, 1)
                        Text(
                            isPrimaryReady
                                ? String(localized: "当前翻译跟随「智能辅助」主引擎运行，无需重复填写 API Key。")
                                : String(localized: "当前翻译跟随「智能辅助」主引擎，但主引擎尚未配置。您可以直接前往配置主引擎，或在上方选择独立翻译服务商。")
                        )
                        .font(.system(size: 12.5))
                        .foregroundColor(.primary)
                        .fixedSize(horizontal: false, vertical: true)
                    }
                    .padding(10)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background((isPrimaryReady ? Color.indigo : Color.orange).opacity(0.10), in: RoundedRectangle(cornerRadius: 10, style: .continuous))
                    .overlay(
                        RoundedRectangle(cornerRadius: 10, style: .continuous)
                            .stroke((isPrimaryReady ? Color.indigo : Color.orange).opacity(0.32), lineWidth: 0.7)
                    )
                    .listRowInsets(EdgeInsets(top: 6, leading: 12, bottom: 6, trailing: 12))

                    if !manager.prefs.translateFollowsPrimary {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            Task {
                                await manager.updateCustomEngine(
                                    target: .translation,
                                    followPrimary: true,
                                    mode: .builtin,
                                    baseURL: "",
                                    model: "",
                                    newApiKey: nil,
                                    testConnection: false
                                )
                            }
                        } label: {
                            Text(String(localized: "保存为跟随智能辅助引擎"))
                                .font(.system(size: 14, weight: .semibold))
                                .frame(maxWidth: .infinity)
                                .padding(.vertical, 4)
                        }
                        .buttonStyle(.borderedProminent)
                        .tint(.indigo)
                        .disabled(settings.isDemoMode)
                    }

                    if !manager.isAvailable {
                        NavigationLink {
                            AIAssistEngineSettingsView(target: .assist)
                        } label: {
                            HStack(spacing: 6) {
                                Image(systemName: "slider.horizontal.3")
                                    .font(.system(size: 13.5, weight: .semibold))
                                Text(String(localized: "前往配置智能辅助主引擎"))
                                    .font(.system(size: 14, weight: .semibold))
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.84)
                            }
                            .foregroundColor(.indigo)
                        }
                        .disabled(settings.isDemoMode)
                    }
                }

                if let notice = providerNoticeBanner {
                    HStack(alignment: .top, spacing: 8) {
                        Image(systemName: "info.circle.fill")
                            .font(.system(size: 14, weight: .semibold))
                            .foregroundColor(notice.color)
                            .padding(.top, 1)
                        Text(notice.text)
                            .font(.system(size: 12.5))
                            .foregroundColor(.primary)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    .padding(10)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(notice.color.opacity(0.11), in: RoundedRectangle(cornerRadius: 10, style: .continuous))
                    .overlay(
                        RoundedRectangle(cornerRadius: 10, style: .continuous)
                            .stroke(notice.color.opacity(0.35), lineWidth: 0.7)
                    )
                    .listRowInsets(EdgeInsets(top: 6, leading: 12, bottom: 6, trailing: 12))
                }

                if !followPrimaryChannel && selectedEngineMode == .builtin && (isTranslationTarget ? (manager.prefs.translateFollowsPrimary || manager.prefs.resolvedTranslateEngineMode != .builtin) : (manager.prefs.resolvedEngineMode != .builtin)) {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        Task {
                            await manager.updateCustomEngine(
                                target: target,
                                followPrimary: false,
                                mode: .builtin,
                                baseURL: "",
                                model: "",
                                newApiKey: nil,
                                testConnection: false
                            )
                        }
                    } label: {
                        Text(String(localized: "切换为 Antigravity 内置通道"))
                            .font(.system(size: 14, weight: .semibold))
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 4)
                    }
                    .buttonStyle(.borderedProminent)
                    .tint(.indigo)
                    .disabled(settings.isDemoMode)
                }
            }

            if !followPrimaryChannel && selectedEngineMode != .builtin {
                if !gatewayEndpointPresets.isEmpty {
                    Section(header: Text(String(localized: "网关下发的服务商预设"))) {
                        ScrollView(.horizontal, showsIndicators: false) {
                            HStack(spacing: 6) {
                                ForEach(gatewayEndpointPresets) { preset in
                                    let isSelected = draftBaseURL.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
                                        == preset.baseUrl.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
                                    Button {
                                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                        let slotSaved = manager.savedSlotProfile(
                                            for: selectedEngineMode,
                                            baseURL: preset.baseUrl,
                                            target: target
                                        )
                                        let savedURL = (slotSaved?.baseUrl ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                                        let savedModel = (slotSaved?.model ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                                        draftBaseURL = savedURL.isEmpty ? preset.baseUrl : savedURL
                                        draftModel = savedModel.isEmpty ? preset.defaultModel : savedModel
                                        if selectedEngineMode == .openaiMT {
                                            let savedProto = (slotSaved?.protocolMode ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
                                            if !savedProto.isEmpty {
                                                draftProtocol = savedProto
                                            }
                                        }
                                        draftAppId = ""
                                        draftApiKey = ""
                                        manager.clearTestFeedback()
                                        manager.clearRemoteModels()
                                    } label: {
                                        Text(preset.label)
                                            .font(.system(size: 12, weight: .semibold))
                                            .foregroundColor(isSelected ? .white : .indigo)
                                            .padding(.horizontal, 10)
                                            .padding(.vertical, 5)
                                            .background(
                                                Capsule()
                                                    .fill(isSelected ? Color.indigo : Color.indigo.opacity(0.12))
                                            )
                                    }
                                    .buttonStyle(.plain)
                                }
                            }
                            .padding(.vertical, 2)
                        }
                    }
                }

                if hasFormFields {
                    Section(header: Text(String(localized: "凭据与接口"))) {
                        if effectiveAcceptsApiKey && usesKeyPairCredentials {
                            VStack(alignment: .leading, spacing: 6) {
                                let appIdCaption = Text("\(String(localized: "应用 ID (AppKey)")) · \(String(localized: "必填"))")
                                    .font(.caption)
                                    .foregroundColor(.secondary)
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.85)
                                let appIdStatus: AnyView = {
                                    if let masked = currentSlotSavedMaskedKey, draftAppId.isEmpty && draftApiKey.isEmpty {
                                        return AnyView(
                                            HStack(spacing: 6) {
                                                Text(String(localized: "已保存 \(masked)"))
                                                    .font(.system(size: 11, weight: .medium, design: .monospaced))
                                                    .foregroundColor(.green)
                                                    .lineLimit(1)
                                                    .truncationMode(.middle)
                                                Button(String(localized: "清除")) {
                                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                                    draftAppId = ""
                                                    draftApiKey = ""
                                                    Task {
                                                        await manager.updateCustomEngine(
                                                            target: target,
                                                            followPrimary: false,
                                                            mode: selectedEngineMode,
                                                            baseURL: draftBaseURL,
                                                            model: draftModel,
                                                            newApiKey: "",
                                                            translationProtocol: nil,
                                                            testConnection: false
                                                        )
                                                    }
                                                }
                                                .font(.system(size: 11, weight: .semibold))
                                                .foregroundColor(.red)
                                                .fixedSize(horizontal: true, vertical: false)
                                                .buttonStyle(.plain)
                                            }
                                        )
                                    } else if draftAppId.isEmpty && draftApiKey.isEmpty {
                                        return AnyView(
                                            Text(String(localized: "本域未保存"))
                                                .font(.system(size: 11, weight: .medium))
                                                .foregroundColor(.secondary)
                                                .lineLimit(1)
                                                .minimumScaleFactor(0.85)
                                        )
                                    }
                                    return AnyView(EmptyView())
                                }()
                                ViewThatFits(in: .horizontal) {
                                    HStack(spacing: 6) {
                                        appIdCaption
                                            .fixedSize(horizontal: true, vertical: false)
                                        Spacer(minLength: 6)
                                        appIdStatus
                                    }
                                    VStack(alignment: .leading, spacing: 4) {
                                        appIdCaption
                                        appIdStatus
                                    }
                                }

                                HStack(spacing: 8) {
                                    TextField(
                                        currentSlotSavedMaskedKey != nil
                                            ? String(localized: "已保存在本机网关，留空仅在同域名复用")
                                            : String(localized: "例如 0a1b2c3d4e5f6789"),
                                        text: $draftAppId
                                    )
                                    .font(.system(size: 14, design: .monospaced))
                                    .textInputAutocapitalization(.never)
                                    .autocorrectionDisabled()
                                    .environment(\.layoutDirection, .leftToRight)
                                    .onChange(of: draftAppId) { _, _ in
                                        manager.clearTestFeedback()
                                    }

                                    if !draftAppId.isEmpty {
                                        Button {
                                            draftAppId = ""
                                        } label: {
                                            Image(systemName: "xmark.circle.fill")
                                                .foregroundColor(.secondary)
                                        }
                                        .buttonStyle(.plain)
                                    }
                                }
                            }
                            .padding(.vertical, 2)

                            VStack(alignment: .leading, spacing: 6) {
                                Text("\(String(localized: "应用密钥 (AppSecret)")) · \(String(localized: "必填"))")
                                    .font(.caption)
                                    .foregroundColor(.secondary)
                                    .fixedSize(horizontal: false, vertical: true)

                                HStack(spacing: 8) {
                                    Group {
                                        if revealApiKey {
                                            TextField(apiKeyPlaceholder, text: $draftApiKey)
                                        } else {
                                            SecureField(apiKeyPlaceholder, text: $draftApiKey)
                                        }
                                    }
                                    .font(.system(size: 14, design: .monospaced))
                                    .textInputAutocapitalization(.never)
                                    .autocorrectionDisabled()
                                    .environment(\.layoutDirection, .leftToRight)
                                    .onChange(of: draftApiKey) { _, _ in
                                        manager.clearTestFeedback()
                                    }

                                    if !draftApiKey.isEmpty {
                                        Button {
                                            draftApiKey = ""
                                        } label: {
                                            Image(systemName: "xmark.circle.fill")
                                                .foregroundColor(.secondary)
                                        }
                                        .buttonStyle(.plain)
                                    }

                                    Button {
                                        revealApiKey.toggle()
                                    } label: {
                                        Image(systemName: revealApiKey ? "eye.slash" : "eye")
                                            .font(.system(size: 14))
                                            .foregroundColor(.secondary)
                                    }
                                    .buttonStyle(.plain)
                                }
                            }
                            .padding(.vertical, 2)
                        } else if effectiveAcceptsApiKey {
                            VStack(alignment: .leading, spacing: 6) {
                                HStack(spacing: 6) {
                                    Text(
                                        isTranslationOnlySpec
                                            ? "API Key · \(effectiveRequiresApiKey ? String(localized: "必填") : String(localized: "选填"))"
                                            : "API Key"
                                    )
                                    .font(.caption)
                                    .foregroundColor(.secondary)
                                    .fixedSize()
                                    Spacer(minLength: 6)
                                    if let masked = currentSlotSavedMaskedKey, draftApiKey.isEmpty {
                                        HStack(spacing: 6) {
                                            Text(String(localized: "已保存 \(masked)"))
                                                .font(.system(size: 11, weight: .medium, design: .monospaced))
                                                .foregroundColor(.green)
                                                .lineLimit(1)
                                                .truncationMode(.middle)
                                            Button(String(localized: "清除")) {
                                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                                Task {
                                                    await manager.updateCustomEngine(
                                                        target: target,
                                                        followPrimary: false,
                                                        mode: selectedEngineMode,
                                                        baseURL: draftBaseURL,
                                                        model: draftModel,
                                                        newApiKey: "",
                                                        translationProtocol: selectedEngineMode == .openaiMT ? draftProtocol : nil,
                                                        testConnection: false
                                                    )
                                                }
                                            }
                                            .font(.system(size: 11, weight: .semibold))
                                            .foregroundColor(.red)
                                            .fixedSize()
                                            .buttonStyle(.plain)
                                        }
                                    } else if draftApiKey.isEmpty {
                                        Text(effectiveRequiresApiKey ? String(localized: "本域未保存") : String(localized: "选填"))
                                            .font(.system(size: 11, weight: .medium))
                                            .foregroundColor(.secondary)
                                            .lineLimit(1)
                                            .minimumScaleFactor(0.85)
                                    }
                                }

                                HStack(spacing: 8) {
                                    Group {
                                        if revealApiKey {
                                            TextField(apiKeyPlaceholder, text: $draftApiKey)
                                        } else {
                                            SecureField(apiKeyPlaceholder, text: $draftApiKey)
                                        }
                                    }
                                    .font(.system(size: 14, design: .monospaced))
                                    .textInputAutocapitalization(.never)
                                    .autocorrectionDisabled()
                                    .environment(\.layoutDirection, .leftToRight)
                                    .onChange(of: draftApiKey) { _, _ in
                                        manager.clearTestFeedback()
                                    }

                                    if !draftApiKey.isEmpty {
                                        Button {
                                            draftApiKey = ""
                                        } label: {
                                            Image(systemName: "xmark.circle.fill")
                                                .foregroundColor(.secondary)
                                        }
                                        .buttonStyle(.plain)
                                    }

                                    Button {
                                        revealApiKey.toggle()
                                    } label: {
                                        Image(systemName: revealApiKey ? "eye.slash" : "eye")
                                            .font(.system(size: 14))
                                            .foregroundColor(.secondary)
                                    }
                                    .buttonStyle(.plain)
                                }
                            }
                            .padding(.vertical, 2)
                        }

                        if effectiveUsesBaseURL {
                            VStack(alignment: .leading, spacing: 6) {
                                Text(baseURLFieldTitle)
                                    .font(.caption)
                                    .foregroundColor(.secondary)
                                TextField(baseURLPlaceholder, text: $draftBaseURL)
                                    .font(.system(size: 13.5, design: .monospaced))
                                    .keyboardType(.URL)
                                    .textInputAutocapitalization(.never)
                                    .autocorrectionDisabled()
                                    .environment(\.layoutDirection, .leftToRight)
                                    .onChange(of: draftBaseURL) { _, _ in
                                        manager.clearTestFeedback()
                                        if manager.remoteModelsSlotKey != currentSlotKey {
                                            manager.clearRemoteModels()
                                        }
                                    }
                            }
                            .padding(.vertical, 2)
                        }

                        if effectiveUsesModel {
                            VStack(alignment: .leading, spacing: 6) {
                                HStack(spacing: 6) {
                                    Text(
                                        isTranslationTarget && selectedEngineMode == .openaiMT
                                            ? "\(String(localized: "模型 ID")) · \(String(localized: "必填"))"
                                            : String(localized: "模型 ID")
                                    )
                                        .font(.caption)
                                        .foregroundColor(.secondary)
                                        .fixedSize()
                                    Spacer(minLength: 6)
                                    if activeProviderSpec?.supportsModelFetch ?? true {
                                        Button {
                                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                            if hasCachedRemoteModelsForCurrentSlot {
                                                showRemoteModelSheet = true
                                            } else {
                                                Task {
                                                    let ok = await manager.fetchRemoteModels(
                                                        mode: selectedEngineMode,
                                                        baseURL: draftBaseURL,
                                                        apiKeyInput: draftApiKey
                                                    )
                                                    if ok {
                                                        showRemoteModelSheet = true
                                                    }
                                                }
                                            }
                                        } label: {
                                            HStack(spacing: 4) {
                                                if manager.isFetchingRemoteModels {
                                                    ProgressView()
                                                        .controlSize(.mini)
                                                        .scaleEffect(0.75)
                                                } else {
                                                    Image(systemName: "arrow.triangle.2.circlepath")
                                                        .font(.system(size: 10.5, weight: .semibold))
                                                }
                                                Text(
                                                    hasCachedRemoteModelsForCurrentSlot
                                                        ? String(localized: "选择模型 (\(manager.remoteModels.count))", locale: AppUILanguage.westernDigitLocale)
                                                        : String(localized: "拉取可用模型")
                                                )
                                                .font(.system(size: 11.5, weight: .semibold))
                                                .lineLimit(1)
                                                .minimumScaleFactor(0.84)
                                            }
                                            .foregroundColor(.indigo)
                                            .padding(.horizontal, 8)
                                            .padding(.vertical, 3)
                                            .background(Color.indigo.opacity(0.12), in: Capsule())
                                        }
                                        .buttonStyle(.plain)
                                        .disabled(settings.isDemoMode || manager.isFetchingRemoteModels)
                                    }
                                }

                                TextField(activeProviderSpec?.defaultModel ?? selectedEngineMode.defaultModelPlaceholder, text: $draftModel)
                                    .font(.system(size: 14, design: .monospaced))
                                    .textInputAutocapitalization(.never)
                                    .autocorrectionDisabled()
                                    .environment(\.layoutDirection, .leftToRight)
                                    .onChange(of: draftModel) { _, _ in
                                        manager.clearTestFeedback()
                                    }

                                if let fetchErr = manager.remoteModelsError, !fetchErr.isEmpty {
                                    Text(fetchErr)
                                        .font(.system(size: 11.5))
                                        .foregroundColor(.orange)
                                        .fixedSize(horizontal: false, vertical: true)
                                }

                                if !modelQuickPresets.isEmpty {
                                    ScrollView(.horizontal, showsIndicators: false) {
                                        HStack(spacing: 6) {
                                            ForEach(modelQuickPresets, id: \.self) { m in
                                                Button {
                                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                                    draftModel = m
                                                } label: {
                                                    Text(m)
                                                        .font(.system(size: 11.5, design: .monospaced))
                                                        .foregroundColor(draftModel == m ? .indigo : .secondary)
                                                        .padding(.horizontal, 8)
                                                        .padding(.vertical, 3.5)
                                                        .background(
                                                            Capsule()
                                                                .fill(draftModel == m ? Color.indigo.opacity(0.14) : Color(uiColor: .tertiarySystemFill))
                                                        )
                                                }
                                                .buttonStyle(.plain)
                                            }
                                        }
                                    }
                                }
                            }
                            .padding(.vertical, 2)
                        }

                        if isTranslationTarget && selectedEngineMode == .openaiMT {
                            VStack(alignment: .leading, spacing: 6) {
                                Picker(String(localized: "翻译协议"), selection: $draftProtocol) {
                                    Text(String(localized: "自动（按模型智能匹配）")).tag("")
                                    Text(String(localized: "极简指令（支持多语种）")).tag("minimal_prompt")
                                    Text(String(localized: "纯裸原文（固定语向代理）")).tag("direct_mt")
                                }
                                .pickerStyle(.menu)
                                .tint(.indigo)
                                .onChange(of: draftProtocol) { _, _ in
                                    manager.clearTestFeedback()
                                }

                                Text(String(localized: "「自动」对 hy-mt2-* 中英互译使用纯裸原文，其他模型与语种使用极简指令；均在本地保护代码块与占位符。"))
                                    .font(.caption)
                                    .foregroundColor(.secondary)
                                    .fixedSize(horizontal: false, vertical: true)
                            }
                            .padding(.vertical, 2)
                        }

                        engineActionButtonsAndFeedback
                    }
                } else {
                    Section {
                        engineActionButtonsAndFeedback
                    }
                }
            }
        }
        .navigationTitle(isTranslationTarget ? String(localized: "翻译推理通道") : String(localized: "推理引擎"))
        .navigationBarTitleDisplayMode(.inline)
        .sheet(isPresented: $showRemoteModelSheet) {
            AIAssistRemoteModelPickerSheet(
                models: manager.remoteModels,
                selectedModelID: draftModel,
                isRefreshing: manager.isFetchingRemoteModels,
                onRefresh: {
                    Task {
                        _ = await manager.fetchRemoteModels(
                            mode: selectedEngineMode,
                            baseURL: draftBaseURL,
                            apiKeyInput: draftApiKey
                        )
                    }
                }
            ) { chosen in
                draftModel = chosen
                showRemoteModelSheet = false
            }
            .presentationDetents([.medium, .large])
            .presentationDragIndicator(.visible)
        }
        .task {
            await manager.fetchStatus()
            syncDraftFieldsFromManager()
        }
        .onDisappear {
            manager.clearTestFeedback()
        }
    }

    @ViewBuilder
    private var engineActionButtonsAndFeedback: some View {
        HStack(spacing: 12) {
            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                saveCustomConfig(testAfterSave: false)
            } label: {
                Text(String(localized: "仅保存"))
                    .font(.system(size: 14, weight: .semibold))
                    .lineLimit(1)
                    .minimumScaleFactor(0.75)
                    .fixedSize(horizontal: true, vertical: false)
                    .padding(.horizontal, 10)
                    .padding(.vertical, 6)
            }
            .buttonStyle(.bordered)
            .disabled(settings.isDemoMode || manager.isTestingConnection)

            Button {
                UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                saveCustomConfig(testAfterSave: true)
            } label: {
                HStack(spacing: 5) {
                    if manager.isTestingConnection {
                        ProgressView()
                            .controlSize(.small)
                    } else {
                        Image(systemName: "bolt.horizontal.circle.fill")
                    }
                    Text(String(localized: "保存并测试"))
                        .font(.system(size: 14, weight: .semibold))
                        .lineLimit(1)
                        .minimumScaleFactor(0.68)
                        .allowsTightening(true)
                }
                .frame(maxWidth: .infinity)
                .padding(.vertical, 6)
            }
            .buttonStyle(.borderedProminent)
            .tint(.indigo)
            .disabled(settings.isDemoMode || manager.isTestingConnection)
        }
        .padding(.vertical, 2)

        if let testOk = manager.lastTestSucceeded, let msg = manager.lastTestMessage {
            HStack(alignment: .top, spacing: 6) {
                Image(systemName: testOk ? "checkmark.circle.fill" : "exclamationmark.triangle.fill")
                    .foregroundColor(testOk ? .green : .red)
                    .font(.system(size: 14))
                Text(msg)
                    .font(.system(size: 12.5))
                    .foregroundColor(testOk ? .green : .red)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .padding(.vertical, 2)
        }
    }

    private var baseURLFieldTitle: String {
        if isTranslationOnlySpec && effectiveUsesBaseURL && (activeProviderSpec?.defaultBaseUrl ?? "").trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            return "Base URL · \(String(localized: "必填"))"
        }
        if selectedEngineMode == .deepl {
            return "Base URL"
        }
        return String(localized: "接口地址 Base URL（留空使用默认官方地址）")
    }

    private var baseURLPlaceholder: String {
        if selectedEngineMode == .deepl {
            return "Free / Pro"
        }
        let fallback = (activeProviderSpec?.defaultBaseUrl ?? selectedEngineMode.defaultBaseURLPlaceholder)
            .trimmingCharacters(in: .whitespacesAndNewlines)
        return fallback.isEmpty ? "https://..." : fallback
    }

    private var apiKeyPlaceholder: String {
        if currentSlotSavedMaskedKey != nil {
            return String(localized: "已保存在本机网关，留空仅在同域名复用")
        }
        if usesKeyPairCredentials {
            return String(localized: "输入应用密钥 (AppSecret)")
        }
        if let ph = activeProviderSpec?.keyPlaceholder, !ph.isEmpty {
            return ph
        }
        if !effectiveRequiresApiKey {
            return String(localized: "选填")
        }
        switch selectedEngineMode {
        case .gemini:
            return "AIzaSy..."
        case .openai, .openaiMT:
            return "sk-..."
        case .anthropic:
            return "sk-ant-..."
        case .deepl:
            return "xxxx-xxxx:fx"
        case .deeplx, .libretranslate:
            return "token / key"
        case .youdao:
            return String(localized: "输入应用密钥 (AppSecret)")
        case .builtin, .bingTranslate, .googleTranslate:
            return ""
        }
    }

    private var engineFooterText: String {
        if let err = manager.syncError {
            return err
        }
        if settings.isDemoMode {
            return String(localized: "演示模式下仅预览开关状态，配对网关后实时生效。")
        }
        if isTranslationTarget && followPrimaryChannel {
            return String(localized: "智能翻译默认跟随「智能辅助」主引擎，也可在上方选择独立服务商与更轻量的翻译模型。")
        }
        if selectedEngineMode != .builtin {
            if !effectiveAcceptsApiKey {
                return ""
            }
            return String(localized: "API Key 仅以 0600 文件权限保存在您的电脑本机网关（~/.multigravity/ai_assist_prefs.json），按服务商与域名独立隔离、不回传明文，也不会在切换域名或厂商时复用。")
        }
        let targetAvail = isTranslationTarget ? manager.isTranslationAvailable : manager.isAvailable
        if !targetAvail {
            return String(localized: "当前 Antigravity 版本不支持原生 GetModelResponse 接口，您可在上方切换为自有 API Key 继续使用全部智能辅助能力。")
        }
        return String(localized: "当前已手动选择 Antigravity 内置通道执行；建议优先配置自有 API Key 独立计费。")
    }

    private func selectFollowPrimary() {
        guard !followPrimaryChannel else { return }
        followPrimaryChannel = true
        manager.clearTestFeedback()
        manager.clearRemoteModels()
        draftAppId = ""
        draftApiKey = ""
        draftProtocol = ""
    }

    private func selectEngineMode(_ newMode: AIAssistEngineMode) {
        let wasFollowing = followPrimaryChannel
        guard wasFollowing || selectedEngineMode != newMode else { return }
        followPrimaryChannel = false
        selectedEngineMode = newMode
        // 安全红线：切换下拉框仅修改本地草稿，绝不自动 POST 网关，防止跨厂商复用/泄露 Key。
        manager.clearTestFeedback()
        manager.clearRemoteModels()
        draftAppId = ""
        draftApiKey = ""
        if newMode == .builtin {
            draftBaseURL = ""
            draftModel = ""
            draftProtocol = ""
            return
        }
        let newSpec = manager.providerSpec(for: newMode)
        let saved = manager.savedProfile(for: newMode, target: target)
        let savedURL = (saved?.baseUrl ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        let savedModel = (saved?.model ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        let savedProto = (saved?.protocolMode ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let usesBaseURL = newSpec?.effectiveUsesBaseUrl ?? !newMode.isFreeMachine
        let usesModel = newSpec?.effectiveUsesModel ?? (!newMode.isTranslationOnly || newMode == .openaiMT)
        if usesBaseURL {
            if !savedURL.isEmpty {
                draftBaseURL = savedURL
            } else if newMode == .deepl {
                draftBaseURL = ""
            } else {
                draftBaseURL = newSpec?.defaultBaseUrl ?? newMode.defaultBaseURLPlaceholder
            }
        } else {
            draftBaseURL = ""
        }
        draftModel = usesModel
            ? (savedModel.isEmpty ? (newSpec?.defaultModel ?? newMode.defaultModelPlaceholder) : savedModel)
            : ""
        draftProtocol = newMode == .openaiMT && (savedProto == "minimal_prompt" || savedProto == "direct_mt") ? savedProto : ""
    }

    private func syncDraftFieldsFromManager() {
        if isTranslationTarget {
            followPrimaryChannel = manager.prefs.translateFollowsPrimary
            selectedEngineMode = followPrimaryChannel ? .openai : manager.prefs.resolvedTranslateEngineMode
            let spec = manager.providerSpec(for: selectedEngineMode)
            let saved = manager.savedProfile(for: selectedEngineMode, target: .translation)
            let usesBaseURL = spec?.effectiveUsesBaseUrl ?? !selectedEngineMode.isFreeMachine
            let usesModel = spec?.effectiveUsesModel ?? (!selectedEngineMode.isTranslationOnly || selectedEngineMode == .openaiMT)
            draftBaseURL = usesBaseURL ? (saved?.baseUrl ?? manager.prefs.translateCustomBaseUrl ?? "").trimmingCharacters(in: .whitespacesAndNewlines) : ""
            draftModel = usesModel ? (saved?.model ?? manager.prefs.translateCustomModel ?? "").trimmingCharacters(in: .whitespacesAndNewlines) : ""
            let rawProto = (saved?.protocolMode ?? manager.prefs.translationProtocol ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            draftProtocol = (!followPrimaryChannel && selectedEngineMode == .openaiMT && (rawProto == "minimal_prompt" || rawProto == "direct_mt")) ? rawProto : ""
            if !followPrimaryChannel && selectedEngineMode != .builtin {
                if usesBaseURL && draftBaseURL.isEmpty && selectedEngineMode != .deepl {
                    draftBaseURL = spec?.defaultBaseUrl ?? selectedEngineMode.defaultBaseURLPlaceholder
                }
                if usesModel && draftModel.isEmpty {
                    draftModel = spec?.defaultModel ?? selectedEngineMode.defaultModelPlaceholder
                }
            }
        } else {
            followPrimaryChannel = false
            selectedEngineMode = manager.prefs.resolvedEngineMode
            let spec = manager.providerSpec(for: selectedEngineMode)
            let saved = manager.savedProfile(for: selectedEngineMode, target: .assist)
            draftBaseURL = (saved?.baseUrl ?? manager.prefs.customBaseUrl ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            draftModel = (saved?.model ?? manager.prefs.customModel ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            draftProtocol = ""
            if selectedEngineMode != .builtin {
                if draftBaseURL.isEmpty {
                    draftBaseURL = spec?.defaultBaseUrl ?? selectedEngineMode.defaultBaseURLPlaceholder
                }
                if draftModel.isEmpty {
                    draftModel = spec?.defaultModel ?? selectedEngineMode.defaultModelPlaceholder
                }
            }
        }
    }

    private func saveCustomConfig(testAfterSave: Bool) {
        let trimmedAppId = draftAppId.trimmingCharacters(in: .whitespacesAndNewlines)
        let trimmedNewKey = draftApiKey.trimmingCharacters(in: .whitespacesAndNewlines)
        let keyParam: String?
        if usesKeyPairCredentials {
            let hasInvalidChars = trimmedAppId.rangeOfCharacter(from: .whitespacesAndNewlines) != nil
                || trimmedAppId.contains(":")
                || trimmedAppId.contains("：")
                || trimmedNewKey.rangeOfCharacter(from: .whitespacesAndNewlines) != nil
            if (trimmedAppId.isEmpty != trimmedNewKey.isEmpty) || hasInvalidChars {
                let providerName = activeProviderSpec.map { localizedProviderTitle(for: $0) } ?? selectedEngineMode.displayTitle
                manager.lastTestSucceeded = false
                manager.lastTestMessage = "\(providerName) · \(String(localized: "需要同时填写应用 ID 和应用密钥"))"
                return
            }
            keyParam = (!trimmedAppId.isEmpty && !trimmedNewKey.isEmpty) ? "\(trimmedAppId):\(trimmedNewKey)" : nil
        } else {
            keyParam = trimmedNewKey.isEmpty ? nil : trimmedNewKey
        }
        Task {
            let saved = await manager.updateCustomEngine(
                target: target,
                followPrimary: isTranslationTarget && followPrimaryChannel,
                mode: selectedEngineMode,
                baseURL: draftBaseURL,
                model: draftModel,
                newApiKey: keyParam,
                translationProtocol: (isTranslationTarget && selectedEngineMode == .openaiMT) ? draftProtocol : nil,
                testConnection: testAfterSave
            )
            if saved && keyParam != nil {
                draftAppId = ""
                draftApiKey = ""
            }
        }
    }
}

struct AIAssistRemoteModelPickerSheet: View {
    @Environment(\.dismiss) private var dismiss
    let models: [AIAssistRemoteModelItem]
    let selectedModelID: String
    let isRefreshing: Bool
    let onRefresh: () -> Void
    let onSelect: (String) -> Void

    @State private var query: String = ""

    private var filtered: [AIAssistRemoteModelItem] {
        let q = query.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard !q.isEmpty else { return models }
        return models.filter {
            $0.id.lowercased().contains(q) || $0.displayName.lowercased().contains(q)
        }
    }

    var body: some View {
        NavigationStack {
            List(filtered) { item in
                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    onSelect(item.id)
                } label: {
                    HStack(spacing: 10) {
                        VStack(alignment: .leading, spacing: 2) {
                            Text(item.id)
                                .font(.system(size: 14, weight: .medium, design: .monospaced))
                                .foregroundColor(.primary)
                                .lineLimit(1)
                            if item.displayName != item.id {
                                Text(item.displayName)
                                    .font(.caption)
                                    .foregroundColor(.secondary)
                                    .lineLimit(1)
                            }
                        }
                        Spacer(minLength: 6)
                        if item.id == selectedModelID {
                            Image(systemName: "checkmark.circle.fill")
                                .foregroundColor(.indigo)
                        }
                    }
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
            }
            .searchable(text: $query, prompt: String(localized: "搜索模型 ID..."))
            .navigationTitle(String(localized: "选择可用模型"))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button(String(localized: "关闭")) {
                        dismiss()
                    }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button {
                        onRefresh()
                    } label: {
                        if isRefreshing {
                            ProgressView().controlSize(.small)
                        } else {
                            Image(systemName: "arrow.clockwise")
                        }
                    }
                    .disabled(isRefreshing)
                    .accessibilityLabel(String(localized: "刷新"))
                }
            }
        }
    }
}

// MARK: - 二级子页：语音识别引擎（可选自定义 OpenAI 兼容 STT）

struct VoiceDictationEngineSettingsView: View {
    @State private var manager = AIAssistManager.shared
    @State private var settings = AppSettings.shared

    @State private var selectedMode: String = "builtin" // "builtin" | "openai_stt"
    @State private var draftBaseURL: String = ""
    @State private var draftModel: String = ""
    @State private var draftLanguage: String = ""
    @State private var draftPrompt: String = ""
    @State private var draftApiKey: String = ""
    @State private var revealApiKey: Bool = false

    @State private var draftRefineEnabled: Bool = false
    @State private var draftRefineMode: String = "" // "" (inherit) | "custom"
    @State private var draftRefineBaseURL: String = "https://api.deepseek.com/v1"
    @State private var draftRefineModel: String = "deepseek-chat"
    @State private var draftRefineApiKey: String = ""
    @State private var revealRefineApiKey: Bool = false
    @State private var lastTestTarget: String = "dictation"
    @State private var hasSyncedInitialDraft: Bool = false

    private var isCustomMode: Bool {
        selectedMode == "openai_stt"
    }

    private var isCustomRefineMode: Bool {
        draftRefineMode == "custom"
    }

    private var isLanguageDirty: Bool {
        draftLanguage.trimmingCharacters(in: .whitespacesAndNewlines)
            != (manager.prefs.dictationLanguage ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
    }

    private var savedRefineMaskedKey: String? {
        manager.savedDictationRefineMaskedKey(baseURL: draftRefineBaseURL)
    }

    private var refineKeyOptional: Bool {
        manager.isKeyOptionalSTTEndpoint(baseURL: draftRefineBaseURL)
    }

    private var savedMaskedKey: String? {
        manager.savedDictationMaskedKey(baseURL: draftBaseURL)
    }

    private var keyOptional: Bool {
        manager.isKeyOptionalSTTEndpoint(baseURL: draftBaseURL)
    }

    private var selectedModeTitle: String {
        isCustomMode
            ? String(localized: "自定义 OpenAI 兼容 STT")
            : String(localized: "Antigravity 原生（默认）")
    }

    private var apiKeyPlaceholder: String {
        if savedMaskedKey != nil {
            return String(localized: "已保存在本机网关，留空仅在同域名复用")
        }
        return keyOptional ? String(localized: "选填") : "sk-..."
    }

    var body: some View {
        Form {
            Section(
                header: Text(String(localized: "识别通道")),
                footer: Text(channelFooterText)
            ) {
                HStack(spacing: 8) {
                    Text(String(localized: "服务商"))
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)
                        .layoutPriority(1)
                    Spacer(minLength: 8)
                    Menu {
                        Button {
                            selectMode("builtin")
                        } label: {
                            let label = String(localized: "Antigravity 原生（默认）")
                            if !isCustomMode {
                                Label(label, systemImage: "checkmark")
                            } else {
                                Text(label)
                            }
                        }
                        Button {
                            selectMode("openai_stt")
                        } label: {
                            let label = String(localized: "自定义 OpenAI 兼容 STT")
                            if isCustomMode {
                                Label(label, systemImage: "checkmark")
                            } else {
                                Text(label)
                            }
                        }
                    } label: {
                        HStack(spacing: 4) {
                            Text(selectedModeTitle)
                                .font(.subheadline)
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .minimumScaleFactor(0.68)
                                .allowsTightening(true)
                            Image(systemName: "chevron.up.chevron.down")
                                .font(.system(size: 11, weight: .semibold))
                                .foregroundColor(.secondary.opacity(0.75))
                        }
                        .contentShape(Rectangle())
                    }
                    .disabled(settings.isDemoMode)
                }

                HStack(spacing: 8) {
                    Text(String(localized: "当前生效通道"))
                        .lineLimit(1)
                        .minimumScaleFactor(0.84)
                    Spacer(minLength: 8)
                    Text(manager.dictationSummaryLabel)
                        .font(.subheadline)
                        .foregroundColor(manager.dictationUsingCustomEngine ? .indigo : .secondary)
                        .lineLimit(1)
                        .minimumScaleFactor(0.84)
                }

                if !isCustomMode {
                    HStack(alignment: .top, spacing: 8) {
                        Image(systemName: "waveform")
                            .font(.system(size: 13))
                            .foregroundColor(.indigo)
                            .padding(.top, 2)
                        Text(String(localized: "说明：Antigravity 原生语音听写通过本地上游语音通道实时转写，无需额外配置。若希望离线本地识别（如 SenseVoice / Whisper.cpp）或使用自有 STT 服务，可切换为自定义 OpenAI 兼容 STT。"))
                            .font(.system(size: 12))
                            .foregroundColor(.secondary)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    .padding(10)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(
                        RoundedRectangle(cornerRadius: 10, style: .continuous)
                            .fill(Color.indigo.opacity(0.08))
                    )
                    .listRowInsets(EdgeInsets(top: 6, leading: 12, bottom: 6, trailing: 12))
                }

                VStack(alignment: .leading, spacing: 6) {
                    HStack(spacing: 8) {
                        Text(String(localized: "语言提示（可选）"))
                            .font(.caption)
                            .foregroundColor(.secondary)
                        Spacer(minLength: 6)
                        if !isCustomMode && !manager.prefs.isCustomDictationMode && isLanguageDirty {
                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                saveConfig(testAfterSave: false)
                            } label: {
                                Text(String(localized: "仅保存"))
                                    .font(.system(size: 11.5, weight: .semibold))
                                    .foregroundColor(.white)
                                    .padding(.horizontal, 10)
                                    .padding(.vertical, 3.5)
                                    .background(Color.indigo, in: Capsule())
                            }
                            .buttonStyle(.plain)
                            .disabled(settings.isDemoMode || manager.isTestingConnection)
                        }
                    }
                    HStack(spacing: 8) {
                        TextField(String(localized: "留空自动检测，如 zh / en / ja"), text: $draftLanguage)
                            .font(.system(size: 13.5, design: .monospaced))
                            .textInputAutocapitalization(.never)
                            .autocorrectionDisabled()
                            .environment(\.layoutDirection, .leftToRight)
                            .submitLabel(.done)
                            .onSubmit {
                                guard !isCustomMode && !manager.prefs.isCustomDictationMode && !settings.isDemoMode && isLanguageDirty else { return }
                                saveConfig(testAfterSave: false)
                            }
                            .onChange(of: draftLanguage) { _, _ in
                                manager.clearTestFeedback()
                            }
                        if !draftLanguage.isEmpty {
                            Button {
                                draftLanguage = ""
                                manager.clearTestFeedback()
                            } label: {
                                Image(systemName: "xmark.circle.fill")
                                    .foregroundColor(.secondary)
                            }
                            .buttonStyle(.plain)
                        }
                    }
                }
                .padding(.vertical, 2)

                if !isCustomMode && manager.prefs.isCustomDictationMode {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        Task {
                            await manager.updateDictationEngine(
                                mode: "builtin",
                                baseURL: "",
                                model: "",
                                language: draftLanguage,
                                newApiKey: nil,
                                testConnection: false
                            )
                        }
                    } label: {
                        Text(String(localized: "切换为 Antigravity 原生"))
                            .font(.system(size: 14, weight: .semibold))
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 4)
                    }
                    .buttonStyle(.borderedProminent)
                    .tint(.indigo)
                    .disabled(settings.isDemoMode || manager.isTestingConnection)
                }
            }

            if isCustomMode {
                if !manager.dictationPresets.isEmpty {
                    Section(header: Text(String(localized: "网关下发的服务商预设"))) {
                        ScrollView(.horizontal, showsIndicators: false) {
                            HStack(spacing: 6) {
                                ForEach(manager.dictationPresets) { preset in
                                    let isSelected = draftBaseURL.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
                                        == preset.baseUrl.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
                                    Button {
                                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                        draftBaseURL = preset.baseUrl
                                        draftModel = preset.defaultModel
                                        draftApiKey = ""
                                        manager.clearTestFeedback()
                                    } label: {
                                        Text(preset.label)
                                            .font(.system(size: 12, weight: .semibold))
                                            .foregroundColor(isSelected ? .white : .indigo)
                                            .padding(.horizontal, 10)
                                            .padding(.vertical, 5)
                                            .background(
                                                Capsule()
                                                    .fill(isSelected ? Color.indigo : Color.indigo.opacity(0.12))
                                            )
                                    }
                                    .buttonStyle(.plain)
                                }
                            }
                            .padding(.vertical, 2)
                        }
                    }
                }

                Section(
                    header: Text(String(localized: "接口配置")),
                    footer: Text(String(localized: "自定义 STT 音频将直接以 WAV 格式发送到上方 Base URL（/v1/audio/transcriptions），失败时直接报错而不会回退到 Google 原生通道；本机或局域网服务可留空 API Key。"))
                ) {
                    VStack(alignment: .leading, spacing: 6) {
                        Text("Base URL")
                            .font(.caption)
                            .foregroundColor(.secondary)
                        TextField("http://127.0.0.1:8000/v1", text: $draftBaseURL)
                            .font(.system(size: 13.5, design: .monospaced))
                            .keyboardType(.URL)
                            .textInputAutocapitalization(.never)
                            .autocorrectionDisabled()
                            .environment(\.layoutDirection, .leftToRight)
                            .onChange(of: draftBaseURL) { _, _ in
                                manager.clearTestFeedback()
                            }
                    }
                    .padding(.vertical, 2)

                    VStack(alignment: .leading, spacing: 6) {
                        Text(String(localized: "模型 ID（可选）"))
                            .font(.caption)
                            .foregroundColor(.secondary)
                        TextField(String(localized: "单模型服务可留空"), text: $draftModel)
                            .font(.system(size: 13.5, design: .monospaced))
                            .textInputAutocapitalization(.never)
                            .autocorrectionDisabled()
                            .environment(\.layoutDirection, .leftToRight)
                            .onChange(of: draftModel) { _, _ in
                                manager.clearTestFeedback()
                            }
                    }
                    .padding(.vertical, 2)

                    VStack(alignment: .leading, spacing: 6) {
                        Text(String(localized: "热词与术语提示（Prompt，可选）"))
                            .font(.caption)
                            .foregroundColor(.secondary)
                        TextField(
                            String(localized: "例如：Multigravity, Antigravity, SwiftUI, SenseVoice, DeepSeek"),
                            text: $draftPrompt,
                            axis: .vertical
                        )
                        .lineLimit(2...4)
                        .font(.system(size: 13.5))
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                    }
                    .padding(.vertical, 2)

                    VStack(alignment: .leading, spacing: 6) {
                        HStack(spacing: 6) {
                            Text(String(localized: "API Key（可选）"))
                                .font(.caption)
                                .foregroundColor(.secondary)
                                .fixedSize()
                            Spacer(minLength: 6)
                            if let masked = savedMaskedKey, draftApiKey.isEmpty {
                                HStack(spacing: 6) {
                                    Text(String(localized: "已保存 \(masked)"))
                                        .font(.system(size: 11, weight: .medium, design: .monospaced))
                                        .foregroundColor(.green)
                                        .lineLimit(1)
                                        .truncationMode(.middle)
                                    Button(String(localized: "清除")) {
                                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                        Task {
                                            await manager.updateDictationEngine(
                                                mode: "openai_stt",
                                                baseURL: draftBaseURL,
                                                model: draftModel,
                                                language: draftLanguage,
                                                newApiKey: "",
                                                testConnection: false
                                            )
                                        }
                                    }
                                    .font(.system(size: 11, weight: .semibold))
                                    .foregroundColor(.red)
                                    .fixedSize()
                                    .buttonStyle(.plain)
                                }
                            } else if draftApiKey.isEmpty {
                                Text(keyOptional ? String(localized: "选填") : String(localized: "本域未保存"))
                                    .font(.system(size: 11, weight: .medium))
                                    .foregroundColor(.secondary)
                                    .lineLimit(1)
                            }
                        }

                        HStack(spacing: 8) {
                            Group {
                                if revealApiKey {
                                    TextField(apiKeyPlaceholder, text: $draftApiKey)
                                } else {
                                    SecureField(apiKeyPlaceholder, text: $draftApiKey)
                                }
                            }
                            .font(.system(size: 14, design: .monospaced))
                            .textInputAutocapitalization(.never)
                            .autocorrectionDisabled()
                            .environment(\.layoutDirection, .leftToRight)
                            .onChange(of: draftApiKey) { _, _ in
                                manager.clearTestFeedback()
                            }

                            if !draftApiKey.isEmpty {
                                Button {
                                    draftApiKey = ""
                                } label: {
                                    Image(systemName: "xmark.circle.fill")
                                        .foregroundColor(.secondary)
                                }
                                .buttonStyle(.plain)
                            }

                            Button {
                                revealApiKey.toggle()
                            } label: {
                                Image(systemName: revealApiKey ? "eye.slash" : "eye")
                                    .font(.system(size: 14))
                                    .foregroundColor(.secondary)
                            }
                            .buttonStyle(.plain)
                        }
                    }
                    .padding(.vertical, 2)

                    HStack(spacing: 12) {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            saveConfig(testAfterSave: false)
                        } label: {
                            Text(String(localized: "仅保存"))
                                .font(.system(size: 14, weight: .semibold))
                                .lineLimit(1)
                                .minimumScaleFactor(0.75)
                                .fixedSize(horizontal: true, vertical: false)
                                .padding(.horizontal, 10)
                                .padding(.vertical, 6)
                        }
                        .buttonStyle(.bordered)
                        .disabled(settings.isDemoMode || manager.isTestingConnection)

                        Button {
                            UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                            saveConfig(testAfterSave: true)
                        } label: {
                            HStack(spacing: 5) {
                                if manager.isTestingConnection {
                                    ProgressView()
                                        .controlSize(.small)
                                } else {
                                    Image(systemName: "waveform.badge.magnifyingglass")
                                }
                                Text(String(localized: "保存并测试 STT"))
                                    .font(.system(size: 14, weight: .semibold))
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.66)
                                    .allowsTightening(true)
                            }
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 6)
                        }
                        .buttonStyle(.borderedProminent)
                        .tint(.indigo)
                        .disabled(settings.isDemoMode || manager.isTestingConnection)
                    }
                    .padding(.vertical, 2)

                    if lastTestTarget == "dictation", let testOk = manager.lastTestSucceeded, let msg = manager.lastTestMessage {
                        HStack(alignment: .top, spacing: 6) {
                            Image(systemName: testOk ? "checkmark.circle.fill" : "exclamationmark.triangle.fill")
                                .foregroundColor(testOk ? .green : .red)
                                .font(.system(size: 14))
                            Text(msg)
                                .font(.system(size: 12.5))
                                .foregroundColor(testOk ? .green : .red)
                                .fixedSize(horizontal: false, vertical: true)
                        }
                        .padding(.vertical, 2)
                    }
                }
            }

            Section(
                header: Text(String(localized: "LLM 口语精修（可选）")),
                footer: Text(String(localized: "原生听写与自定义 STT 均可使用。开启后，松手定稿时对整段语音统一精修一次（去口癖、补标点、按热词纠偏）；关闭时零额外延迟，超时或报错会自动无损回退原转写。"))
            ) {
                Toggle(String(localized: "启用极速口语精修"), isOn: $draftRefineEnabled)
                    .tint(.indigo)
                    .disabled(settings.isDemoMode)
                    .onChange(of: draftRefineEnabled) { _, newValue in
                        guard hasSyncedInitialDraft, !settings.isDemoMode else { return }
                        if !newValue {
                            // Turning off immediately persists so collapsing the section never drops the toggle state.
                            saveConfig(testAfterSave: false, testTarget: "dictation_refine")
                        }
                    }

                if draftRefineEnabled {
                    if !isCustomMode {
                        VStack(alignment: .leading, spacing: 6) {
                            Text(String(localized: "热词与术语提示（Prompt，可选）"))
                                .font(.caption)
                                .foregroundColor(.secondary)
                            TextField(
                                String(localized: "例如：Multigravity, Antigravity, SwiftUI, SenseVoice, DeepSeek"),
                                text: $draftPrompt,
                                axis: .vertical
                            )
                            .lineLimit(2...4)
                            .font(.system(size: 13.5))
                            .textInputAutocapitalization(.never)
                            .autocorrectionDisabled()
                        }
                        .padding(.vertical, 2)
                    }

                    HStack(spacing: 8) {
                        Text(String(localized: "精修模型通道"))
                            .lineLimit(1)
                            .minimumScaleFactor(0.75)
                            .allowsTightening(true)
                            .layoutPriority(1)
                        Spacer(minLength: 8)
                        Menu {
                            Button {
                                draftRefineMode = ""
                                manager.clearTestFeedback()
                            } label: {
                                let label = String(localized: "复用 AI Assist 主引擎")
                                if !isCustomRefineMode { Label(label, systemImage: "checkmark") } else { Text(label) }
                            }
                            Button {
                                draftRefineMode = "custom"
                                if draftRefineBaseURL.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                                    draftRefineBaseURL = "https://api.deepseek.com/v1"
                                    draftRefineModel = "deepseek-chat"
                                }
                                manager.clearTestFeedback()
                            } label: {
                                let label = String(localized: "独立模型（推荐 DeepSeek）")
                                if isCustomRefineMode { Label(label, systemImage: "checkmark") } else { Text(label) }
                            }
                        } label: {
                            HStack(spacing: 4) {
                                Text(isCustomRefineMode ? String(localized: "独立模型") : String(localized: "复用 AI Assist"))
                                    .foregroundColor(.secondary)
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.75)
                                Image(systemName: "chevron.up.chevron.down")
                                    .font(.system(size: 11, weight: .semibold))
                                    .foregroundColor(.secondary.opacity(0.75))
                            }
                        }
                        .disabled(settings.isDemoMode)
                    }

                    if !isCustomRefineMode {
                        HStack(spacing: 8) {
                            Text(String(localized: "当前复用引擎"))
                                .font(.caption)
                                .foregroundColor(.secondary)
                            Spacer(minLength: 8)
                            Text(manager.dictationRefineDisplayName.isEmpty ? manager.engineSummaryLabel : manager.dictationRefineDisplayName)
                                .font(.caption.weight(.medium))
                                .foregroundColor(.indigo)
                                .lineLimit(1)
                        }
                    }

                    if isCustomRefineMode {
                        let refinePresets: [AIAssistEndpointPreset] = manager.dictationRefinePresets.isEmpty
                            ? [
                                AIAssistEndpointPreset(id: "deepseek-refine", label: "DeepSeek", baseUrl: "https://api.deepseek.com/v1", defaultModel: "deepseek-chat"),
                                AIAssistEndpointPreset(id: "siliconflow-refine", label: "SiliconFlow", baseUrl: "https://api.siliconflow.cn/v1", defaultModel: "Qwen/Qwen2.5-7B-Instruct"),
                                AIAssistEndpointPreset(id: "groq-refine", label: "Groq", baseUrl: "https://api.groq.com/openai/v1", defaultModel: "llama-3.1-8b-instant")
                            ]
                            : manager.dictationRefinePresets
                        ScrollView(.horizontal, showsIndicators: false) {
                            HStack(spacing: 6) {
                                ForEach(refinePresets) { preset in
                                    let isSelected = draftRefineBaseURL.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
                                        == preset.baseUrl.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
                                    Button {
                                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                        draftRefineBaseURL = preset.baseUrl
                                        draftRefineModel = preset.defaultModel
                                        draftRefineApiKey = ""
                                        manager.clearTestFeedback()
                                    } label: {
                                        Text(preset.label)
                                            .font(.system(size: 12, weight: .semibold))
                                            .foregroundColor(isSelected ? .white : .indigo)
                                            .padding(.horizontal, 10)
                                            .padding(.vertical, 5)
                                            .background(
                                                Capsule()
                                                    .fill(isSelected ? Color.indigo : Color.indigo.opacity(0.12))
                                            )
                                    }
                                    .buttonStyle(.plain)
                                }
                            }
                            .padding(.vertical, 2)
                        }

                        VStack(alignment: .leading, spacing: 6) {
                            Text(String(localized: "精修 Base URL"))
                                .font(.caption)
                                .foregroundColor(.secondary)
                            TextField("https://api.deepseek.com/v1", text: $draftRefineBaseURL)
                                .font(.system(size: 13.5, design: .monospaced))
                                .keyboardType(.URL)
                                .textInputAutocapitalization(.never)
                                .autocorrectionDisabled()
                                .environment(\.layoutDirection, .leftToRight)
                        }
                        .padding(.vertical, 2)

                        VStack(alignment: .leading, spacing: 6) {
                            Text(String(localized: "精修模型 ID"))
                                .font(.caption)
                                .foregroundColor(.secondary)
                            TextField("deepseek-chat", text: $draftRefineModel)
                                .font(.system(size: 13.5, design: .monospaced))
                                .textInputAutocapitalization(.never)
                                .autocorrectionDisabled()
                                .environment(\.layoutDirection, .leftToRight)
                        }
                        .padding(.vertical, 2)

                        VStack(alignment: .leading, spacing: 6) {
                            HStack(spacing: 6) {
                                Text(String(localized: "精修 API Key"))
                                    .font(.caption)
                                    .foregroundColor(.secondary)
                                    .fixedSize()
                                Spacer(minLength: 6)
                                if let masked = savedRefineMaskedKey, draftRefineApiKey.isEmpty {
                                    HStack(spacing: 6) {
                                        Text(String(localized: "已保存 \(masked)"))
                                            .font(.system(size: 11, weight: .medium, design: .monospaced))
                                            .foregroundColor(.green)
                                            .lineLimit(1)
                                        Button(String(localized: "清除")) {
                                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                            Task {
                                                await manager.updateDictationEngine(
                                                    mode: selectedMode,
                                                    baseURL: draftBaseURL,
                                                    model: draftModel,
                                                    language: draftLanguage,
                                                    prompt: draftPrompt,
                                                    newApiKey: nil,
                                                    refineEnabled: draftRefineEnabled,
                                                    refineEngineMode: draftRefineMode,
                                                    refineBaseURL: draftRefineBaseURL,
                                                    refineModel: draftRefineModel,
                                                    newRefineApiKey: "",
                                                    testConnection: false
                                                )
                                            }
                                        }
                                        .font(.system(size: 11, weight: .semibold))
                                        .foregroundColor(.red)
                                        .buttonStyle(.plain)
                                    }
                                } else if draftRefineApiKey.isEmpty {
                                    Text(refineKeyOptional ? String(localized: "选填") : String(localized: "本域未保存"))
                                        .font(.system(size: 11, weight: .medium))
                                        .foregroundColor(.secondary)
                                }
                            }

                            HStack(spacing: 8) {
                                Group {
                                    if revealRefineApiKey {
                                        TextField("sk-...", text: $draftRefineApiKey)
                                    } else {
                                        SecureField("sk-...", text: $draftRefineApiKey)
                                    }
                                }
                                .font(.system(size: 14, design: .monospaced))
                                .textInputAutocapitalization(.never)
                                .autocorrectionDisabled()
                                .environment(\.layoutDirection, .leftToRight)

                                Button {
                                    revealRefineApiKey.toggle()
                                } label: {
                                    Image(systemName: revealRefineApiKey ? "eye.slash" : "eye")
                                        .font(.system(size: 14))
                                        .foregroundColor(.secondary)
                                }
                                .buttonStyle(.plain)
                            }
                        }
                        .padding(.vertical, 2)
                    }

                    HStack(spacing: 12) {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            saveConfig(testAfterSave: false, testTarget: "dictation_refine")
                        } label: {
                            Text(String(localized: "仅保存"))
                                .font(.system(size: 14, weight: .semibold))
                                .lineLimit(1)
                                .minimumScaleFactor(0.75)
                                .fixedSize(horizontal: true, vertical: false)
                                .padding(.horizontal, 10)
                                .padding(.vertical, 6)
                        }
                        .buttonStyle(.bordered)
                        .disabled(settings.isDemoMode || manager.isTestingConnection)

                        Button {
                            UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                            saveConfig(testAfterSave: true, testTarget: "dictation_refine")
                        } label: {
                            HStack(spacing: 5) {
                                if manager.isTestingConnection && lastTestTarget == "dictation_refine" {
                                    ProgressView()
                                        .controlSize(.small)
                                } else {
                                    Image(systemName: "sparkles")
                                }
                                Text(String(localized: "保存并测试口语精修"))
                                    .font(.system(size: 14, weight: .semibold))
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.66)
                                    .allowsTightening(true)
                            }
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 6)
                        }
                        .buttonStyle(.borderedProminent)
                        .tint(.indigo)
                        .disabled(settings.isDemoMode || manager.isTestingConnection)
                    }
                    .padding(.vertical, 2)

                    if lastTestTarget == "dictation_refine", let testOk = manager.lastTestSucceeded, let msg = manager.lastTestMessage {
                        HStack(alignment: .top, spacing: 6) {
                            Image(systemName: testOk ? "checkmark.circle.fill" : "exclamationmark.triangle.fill")
                                .foregroundColor(testOk ? .green : .red)
                                .font(.system(size: 14))
                            Text(msg)
                                .font(.system(size: 12.5))
                                .foregroundColor(testOk ? .green : .red)
                                .fixedSize(horizontal: false, vertical: true)
                        }
                        .padding(.vertical, 2)
                    }
                }
            }

            Section(
                header: Text(String(localized: "末尾标点")),
                footer: Text(String(localized: "默认关闭：自动去掉识别结果末尾的标点；若继续说话接续上一句，检测到前文末尾无标点时会自动补齐。"))
            ) {
                Toggle(
                    String(localized: "保留末尾标点"),
                    isOn: Binding(
                        get: { manager.prefs.dictationTrailingPunctuation },
                        set: { newVal in
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            Task { await manager.setDictationTrailingPunctuation(newVal) }
                        }
                    )
                )
                .tint(.indigo)
                .disabled(settings.isDemoMode)
            }
        }
        .navigationTitle(String(localized: "语音识别引擎"))
        .navigationBarTitleDisplayMode(.inline)
        .task {
            await manager.fetchStatus()
            syncDraftFromManager()
        }
        .onDisappear {
            manager.clearTestFeedback()
        }
    }

    private var channelFooterText: String {
        if let err = manager.syncError {
            return err
        }
        if settings.isDemoMode {
            return String(localized: "演示模式下仅预览开关状态，配对网关后实时生效。")
        }
        return ""
    }

    private func selectMode(_ mode: String) {
        guard selectedMode != mode else { return }
        selectedMode = mode
        draftApiKey = ""
        manager.clearTestFeedback()
        if mode == "openai_stt" && draftBaseURL.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            draftBaseURL = (manager.prefs.dictationBaseUrl ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            draftModel = (manager.prefs.dictationModel ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            if draftLanguage.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                draftLanguage = (manager.prefs.dictationLanguage ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            }
        }
    }

    private func syncDraftFromManager() {
        selectedMode = manager.prefs.isCustomDictationMode ? "openai_stt" : "builtin"
        draftBaseURL = (manager.prefs.dictationBaseUrl ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        draftModel = (manager.prefs.dictationModel ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        draftLanguage = (manager.prefs.dictationLanguage ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        draftPrompt = (manager.prefs.dictationPrompt ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        draftRefineEnabled = manager.prefs.dictationRefineEnabled ?? false
        draftRefineMode = manager.prefs.isCustomDictationRefineMode ? "custom" : ""
        let savedRefineURL = (manager.prefs.dictationRefineBaseUrl ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        let savedRefineModel = (manager.prefs.dictationRefineModel ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        draftRefineBaseURL = savedRefineURL.isEmpty ? "https://api.deepseek.com/v1" : savedRefineURL
        draftRefineModel = savedRefineModel.isEmpty ? "deepseek-chat" : savedRefineModel
        hasSyncedInitialDraft = true
    }

    private func saveConfig(testAfterSave: Bool, testTarget: String = "dictation") {
        lastTestTarget = testTarget
        let trimmedKey = draftApiKey.trimmingCharacters(in: .whitespacesAndNewlines)
        let keyParam: String? = trimmedKey.isEmpty ? nil : trimmedKey
        let trimmedRefineKey = draftRefineApiKey.trimmingCharacters(in: .whitespacesAndNewlines)
        let refineKeyParam: String? = trimmedRefineKey.isEmpty ? nil : trimmedRefineKey
        Task {
            let saved = await manager.updateDictationEngine(
                mode: selectedMode,
                baseURL: draftBaseURL,
                model: draftModel,
                language: draftLanguage,
                prompt: draftPrompt,
                newApiKey: keyParam,
                refineEnabled: draftRefineEnabled,
                refineEngineMode: draftRefineMode,
                refineBaseURL: draftRefineBaseURL,
                refineModel: draftRefineModel,
                newRefineApiKey: refineKeyParam,
                testConnection: testAfterSave,
                testTarget: testTarget
            )
            if saved && !testAfterSave && !isCustomMode {
                UINotificationFeedbackGenerator().notificationOccurred(.success)
            }
            if saved && !trimmedKey.isEmpty {
                draftApiKey = ""
            }
            if saved && !trimmedRefineKey.isEmpty {
                draftRefineApiKey = ""
            }
        }
    }
}

