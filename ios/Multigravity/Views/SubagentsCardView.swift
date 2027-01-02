import SwiftUI

/// 当前会话派发的子代理：点一行进入子会话（只读），运行中的可单独关停。
public struct SubagentsCardView: View {
    public let items: [SubagentItem]
    public let canStop: Bool
    public let maxAvailableHeight: CGFloat?
    public let onStop: @MainActor @Sendable (SubagentItem) -> Void
    public let onToggleExpand: (@MainActor @Sendable (Bool) -> Void)?

    @State private var isExpanded: Bool
    @State private var userToggledExpand: Bool = false
    @State private var visibleLimit: Int = SubagentListPartitionPolicy.initialPageSize
    @State private var pendingStop: SubagentItem? = nil
    @State private var translatedTexts: [String: String] = [:]
    @State private var headerHeight: CGFloat = 28
    @State private var measuredListContentHeight: CGFloat = 0

    public init(
        items: [SubagentItem],
        canStop: Bool = true,
        maxAvailableHeight: CGFloat? = nil,
        onStop: @escaping @MainActor @Sendable (SubagentItem) -> Void,
        onToggleExpand: (@MainActor @Sendable (Bool) -> Void)? = nil
    ) {
        self.items = items
        self.canStop = canStop
        self.maxAvailableHeight = maxAvailableHeight
        self.onStop = onStop
        self.onToggleExpand = onToggleExpand
        self._isExpanded = State(initialValue: items.contains(where: \.isRunning))
    }

    private var runningCount: Int { items.filter(\.isRunning).count }

    private var orderedItems: [SubagentItem] {
        let entries = items.enumerated().map { idx, item in
            SubagentListPartitionPolicy.Entry(
                id: item.id,
                isRunning: item.isRunning,
                isWaiting: item.isWaiting,
                stepIndex: item.stepIndex,
                originalIndex: idx
            )
        }
        let part = SubagentListPartitionPolicy.partition(entries)
        return (part.runningIndices + part.finishedIndices).map { items[$0] }
    }

    private var visibleItems: [SubagentItem] {
        let ordered = orderedItems
        let cap = SubagentListPartitionPolicy.visibleCount(total: ordered.count, limit: visibleLimit)
        return Array(ordered.prefix(cap))
    }

    public var body: some View {
        let effectiveMaxCardHeight: CGFloat = {
            if let maxAvailableHeight, maxAvailableHeight > 0 {
                return maxAvailableHeight
            }
            return 300
        }()
        let isCompactHeight = effectiveMaxCardHeight < 150
        let verticalPadding: CGFloat = isCompactHeight ? 9 : 12
        let headerSpacing: CGFloat = isCompactHeight ? 6 : 8
        let outerBottomPadding: CGFloat = 6
        let fixedChromeHeight = max(headerHeight, 28) + (verticalPadding * 2) + headerSpacing + outerBottomPadding
        let maxListHeight = max(44, effectiveMaxCardHeight - fixedChromeHeight)
        let estimatedTotalListHeight = CGFloat(max(1, items.count)) * 58
        let estimatedFallback = min(maxListHeight, estimatedTotalListHeight)
        let resolvedListHeight: CGFloat = measuredListContentHeight > 1
            ? min(maxListHeight, measuredListContentHeight)
            : estimatedFallback
        let needsScroll = measuredListContentHeight > maxListHeight + 1
            || (measuredListContentHeight <= 1 && estimatedTotalListHeight > maxListHeight)

        VStack(alignment: .leading, spacing: headerSpacing) {
            HStack(spacing: 8) {
                if items.count == 1, let single = items.first, !single.isGone {
                    NavigationLink(value: single.conversationItem) {
                        HStack(spacing: 8) {
                            if runningCount > 0 {
                                ProgressView().controlSize(.small).tint(.accentColor)
                            } else {
                                Image(systemName: "person.2.fill")
                                    .font(.system(size: 13))
                                    .foregroundColor(.secondary)
                            }
                            Text(resolvedDisplayName(for: single))
                                .font(.system(size: 14, weight: .semibold))
                                .foregroundColor(.primary)
                                .lineLimit(1)
                            Text("运行中 · 点按进入")
                                .font(.system(size: 11, weight: .medium))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                            Spacer()
                            Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                                .font(.system(size: 12, weight: .semibold))
                                .foregroundColor(.secondary)
                        }
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                } else {
                    if runningCount > 0 {
                        ProgressView().controlSize(.small).tint(.accentColor)
                    } else {
                        Image(systemName: "person.2.fill")
                            .font(.system(size: 13))
                            .foregroundColor(.secondary)
                    }
                    Text(runningCount > 0 ? String(localized: "\(runningCount) 个子代理运行中", locale: AppUILanguage.westernDigitLocale) : String(localized: "\(items.count) 个子代理", locale: AppUILanguage.westernDigitLocale))
                        .font(.system(size: 14, weight: .semibold))
                        .foregroundColor(.primary)
                    Text("\(items.count)")
                        .font(.system(size: 11, weight: .bold))
                        .foregroundColor(.secondary)
                        .padding(.horizontal, 7)
                        .padding(.vertical, 2.5)
                        .background(Color(uiColor: .tertiarySystemFill))
                        .clipShape(Capsule())
                    Spacer()
                }
                Button(action: {
                    userToggledExpand = true
                    withAnimation(.spring(response: 0.35, dampingFraction: 0.8)) { isExpanded.toggle() }
                    onToggleExpand?(isExpanded)
                }) {
                    Image(systemName: "chevron.down")
                        .font(.system(size: 13, weight: .bold))
                        .foregroundColor(.secondary)
                        .rotationEffect(.degrees(isExpanded ? 0 : 180))
                        .frame(width: 28, height: 28)
                }
                .buttonStyle(.plain)
            }
            .onGeometryChange(for: CGFloat.self) { proxy in
                proxy.size.height.rounded(.up)
            } action: { h in
                guard h > 1, abs(headerHeight - h) > 1 else { return }
                DispatchQueue.main.async {
                    if abs(headerHeight - h) > 1 {
                        headerHeight = h
                    }
                }
            }

            if isExpanded {
                let shown = visibleItems
                let remaining = SubagentListPartitionPolicy.remainingCount(total: items.count, limit: visibleLimit)
                ScrollView(.vertical, showsIndicators: needsScroll) {
                    LazyVStack(spacing: 6) {
                        ForEach(shown) { item in
                            row(item)
                            if item.id != shown.last?.id { Divider().opacity(0.5) }
                        }
                        if remaining > 0 {
                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                visibleLimit = SubagentListPartitionPolicy.nextLimit(current: visibleLimit, total: items.count)
                            } label: {
                                Text("\(String(localized: "加载更多")) (\(remaining))")
                                    .font(.system(size: 11.5, weight: .medium).monospacedDigit())
                                    .foregroundColor(.indigo)
                                    .padding(.horizontal, 10)
                                    .padding(.vertical, 5)
                                    .background(Color.indigo.opacity(0.11))
                                    .clipShape(Capsule())
                            }
                            .buttonStyle(.plain)
                            .padding(.top, 4)
                        }
                    }
                    .onGeometryChange(for: CGFloat.self) { proxy in
                        proxy.size.height.rounded(.up)
                    } action: { h in
                        guard h > 1, abs(measuredListContentHeight - h) > 1 else { return }
                        DispatchQueue.main.async {
                            if abs(measuredListContentHeight - h) > 1 {
                                measuredListContentHeight = h
                            }
                        }
                    }
                }
                .scrollBounceBehavior(.basedOnSize)
                .frame(height: resolvedListHeight)
                .clipped()
                .transition(.opacity)
            }
        }
        .frame(maxWidth: .infinity, alignment: .topLeading)
        .padding(.horizontal, 16)
        .padding(.vertical, verticalPadding)
        .background(Color(uiColor: .secondarySystemGroupedBackground))
        .clipShape(RoundedRectangle(cornerRadius: 18, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 18, style: .continuous)
                .stroke(Color.primary.opacity(0.08), lineWidth: 0.8)
        )
        .shadow(color: Color.black.opacity(0.12), radius: 10, x: 0, y: 4)
        .padding(.horizontal, 12)
        .padding(.bottom, outerBottomPadding)
        .onChange(of: isExpanded) { _, expanded in
            if !expanded {
                measuredListContentHeight = 0
            }
        }
        .onChange(of: runningCount > 0) { _, hasRunning in
            if !userToggledExpand {
                isExpanded = hasRunning
            }
        }
        .confirmationDialog(
            "关停子代理？",
            isPresented: Binding(get: { pendingStop != nil }, set: { if !$0 { pendingStop = nil } }),
            titleVisibility: .visible,
            presenting: pendingStop
        ) { item in
            Button("关停「\(resolvedDisplayName(for: item))」", role: .destructive) { onStop(item) }
            Button("取消", role: .cancel) {}
        } message: { _ in
            Text("它正在进行的工作会被中断，已完成的内容会保留。")
        }
        .task(id: "\(isExpanded)|\(visibleLimit)|\(visibleItems.map { "\($0.id):\($0.displayName):\($0.prompt ?? "")" }.joined(separator: "\u{1F}"))|\(AIAssistManager.shared.isSubagentTranslateActive)") {
            let assist = AIAssistManager.shared
            guard assist.isSubagentTranslateActive else { return }
            let targetItems: [SubagentItem] = isExpanded ? visibleItems : (items.count == 1 ? items : [])
            guard !targetItems.isEmpty else { return }
            var reqItems: [(id: String, kind: String, text: String)] = []
            for item in targetItems {
                if AIAssistManager.needsStepDetailTranslation(item.displayName) {
                    reqItems.append((id: "n:\(item.id)", kind: "subagent", text: item.displayName))
                }
                if let p = item.prompt, !p.isEmpty, AIAssistManager.needsStepDetailTranslation(p) {
                    reqItems.append((id: "p:\(item.id)", kind: "subagent", text: p))
                }
            }
            guard !reqItems.isEmpty else { return }
            let map = await assist.translateStepDetailsOnDemand(
                items: reqItems,
                sourceModule: "ios.subagents_card",
                allowAnyContentGate: true
            )
            for (k, v) in map {
                translatedTexts[k] = v
            }
        }
    }

    private func resolvedDisplayName(for item: SubagentItem) -> String {
        guard AIAssistManager.shared.isSubagentTranslateActive else { return item.displayName }
        return translatedTexts["n:\(item.id)"]
            ?? AIAssistManager.shared.cachedStepDetailTranslation(kind: "subagent", text: item.displayName)
            ?? item.displayName
    }

    private func resolvedPrompt(for item: SubagentItem) -> String? {
        guard let p = item.prompt, !p.isEmpty else { return nil }
        guard AIAssistManager.shared.isSubagentTranslateActive else { return p }
        return translatedTexts["p:\(item.id)"]
            ?? AIAssistManager.shared.cachedStepDetailTranslation(kind: "subagent", text: p)
            ?? p
    }

    private static func localizedTypeBadge(_ raw: String) -> String {
        guard AppUILanguage.current != .en else { return raw }
        switch raw.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
        case "browser":
            switch AppUILanguage.current {
            case .zhHans: return "浏览器"
            case .zhHant: return "瀏覽器"
            case .ja: return "ブラウザ"
            case .tr: return "Tarayıcı"
            case .vi: return "Trình duyệt"
            case .ko: return "브라우저"
            case .ptBR: return "Navegador"
            case .ru: return "Браузер"
            case .es: return "Navegador"
            case .de: return "Browser"
            case .fr: return "Navigateur"
            case .id: return "Peramban"
            case .th: return "เบราว์เซอร์"
            case .it: return "Browser"
            case .pl: return "Przeglądarka"
            case .ar: return "المتصفح"
            case .uk: return "Браузер"
            case .he: return "דפדפן"
            case .ms: return "Pelayar"
            case .en: return raw
            }
        case "research":
            switch AppUILanguage.current {
            case .zhHans: return "调研"
            case .zhHant: return "調研"
            case .ja: return "調査"
            case .tr: return "Araştırma"
            case .vi: return "Nghiên cứu"
            case .ko: return "리서치"
            case .ptBR: return "Pesquisa"
            case .ru: return "Поиск"
            case .es: return "Estudio"
            case .de: return "Recherche"
            case .fr: return "Recherche"
            case .id: return "Riset"
            case .th: return "ค้นคว้า"
            case .it: return "Ricerca"
            case .pl: return "Badania"
            case .ar: return "بحث"
            case .uk: return "Дослідження"
            case .he: return "מחקר"
            case .ms: return "Penyelidikan"
            case .en: return raw
            }
        case "self":
            switch AppUILanguage.current {
            case .zhHans: return "通用"
            case .zhHant: return "通用"
            case .ja: return "汎用"
            case .tr: return "Genel"
            case .vi: return "Chung"
            case .ko: return "일반"
            case .ptBR: return "Geral"
            case .ru: return "Общий"
            case .es: return "General"
            case .de: return "Allgemein"
            case .fr: return "Général"
            case .id: return "Umum"
            case .th: return "ทั่วไป"
            case .it: return "Generale"
            case .pl: return "Ogólny"
            case .ar: return "عام"
            case .uk: return "Загальний"
            case .he: return "כללי"
            case .ms: return "Umum"
            case .en: return raw
            }
        case "image-generator", "image_generator":
            switch AppUILanguage.current {
            case .zhHans: return "图像"
            case .zhHant: return "圖像"
            case .ja: return "画像生成"
            case .tr: return "Görsel"
            case .vi: return "Hình ảnh"
            case .ko: return "이미지"
            case .ptBR: return "Imagem"
            case .ru: return "Фото"
            case .es: return "Imagen"
            case .de: return "Bild"
            case .fr: return "Image"
            case .id: return "Gambar"
            case .th: return "รูปภาพ"
            case .it: return "Immagine"
            case .pl: return "Obraz"
            case .ar: return "صورة"
            case .uk: return "Зображення"
            case .he: return "תמונה"
            case .ms: return "Imej"
            case .en: return raw
            }
        default: return raw
        }
    }

    @ViewBuilder
    private func row(_ item: SubagentItem) -> some View {
        HStack(alignment: .center, spacing: 12) {
            if item.isGone {
                info(item)
            } else {
                NavigationLink(value: item.conversationItem) {
                    HStack(spacing: 6) {
                        info(item)
                        Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundColor(.secondary.opacity(0.6))
                    }
                }
                .buttonStyle(.plain)
            }

            if item.isRunning && canStop {
                Button(action: {
                    UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                    pendingStop = item
                }) {
                    Image(systemName: "stop.circle.fill")
                        .font(.system(size: 22))
                        .foregroundColor(.red.opacity(0.9))
                }
                .buttonStyle(.plain)
                .accessibilityLabel("关停子代理")
            }
        }
        .padding(.vertical, 4)
    }

    private func info(_ item: SubagentItem) -> some View {
        VStack(alignment: .leading, spacing: 3) {
            HStack(spacing: 6) {
                Circle()
                    .fill(item.isRunning ? Color.green : Color.secondary.opacity(0.5))
                    .frame(width: 7, height: 7)
                Text(resolvedDisplayName(for: item))
                    .font(.system(size: 13, weight: .medium))
                    .foregroundColor(item.isGone ? .secondary : .primary)
                    .lineLimit(1)
                if let t = item.typeName, !t.isEmpty, t != item.displayName {
                    Text(Self.localizedTypeBadge(t))
                        .font(.system(size: 10, weight: .medium))
                        .foregroundColor(.secondary)
                        .padding(.horizontal, 6)
                        .padding(.vertical, 2)
                        .background(Color(uiColor: .tertiarySystemFill))
                        .clipShape(Capsule())
                }
            }
            HStack(spacing: 6) {
                if let model = item.modelBadgeText, !model.isEmpty {
                    Text(model)
                        .foregroundColor(.indigo)
                        .lineLimit(1)
                }
                if !item.statusText.isEmpty {
                    if let model = item.modelBadgeText, !model.isEmpty {
                        Text("·")
                    }
                    Text(item.statusText)
                }
                if let n = item.stepCount, n > 0 {
                    Text("· \(n) 步")
                }
            }
            .font(.system(size: 11))
            .foregroundColor(.secondary)
            .lineLimit(1)
            if let p = resolvedPrompt(for: item), !p.isEmpty {
                Text(p)
                    .font(.system(size: 12))
                    .foregroundColor(.secondary)
                    .lineLimit(2)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .contentShape(Rectangle())
    }
}

/// 子代理会话顶部的只读提示条（替代输入栏）。
public struct SubagentReadOnlyBar: View {
    public let role: String?
    public let modelName: String?
    public let isRunning: Bool
    public let canStop: Bool
    public let bottomPadding: CGFloat
    public let onStop: @MainActor @Sendable () -> Void

    @State private var confirmStop = false

    public init(
        role: String?,
        modelName: String? = nil,
        isRunning: Bool,
        canStop: Bool,
        bottomPadding: CGFloat = 12,
        onStop: @escaping @MainActor @Sendable () -> Void
    ) {
        self.role = role
        self.modelName = modelName
        self.isRunning = isRunning
        self.canStop = canStop
        self.bottomPadding = bottomPadding
        self.onStop = onStop
    }

    private var compactModelBadge: String? {
        guard let raw = modelName?.trimmingCharacters(in: .whitespacesAndNewlines), !raw.isEmpty else {
            return nil
        }
        let compact = ModelDefaultsLogic.formatFullNameToCompact(raw)
            .replacingOccurrences(of: "· Orchestrator", with: "· Orch")
        return compact.isEmpty ? raw : compact
    }

    public var body: some View {
        HStack(spacing: 10) {
            Image(systemName: "person.2.fill")
                .foregroundColor(.secondary)
            VStack(alignment: .leading, spacing: 2) {
                HStack(spacing: 6) {
                    Text("子代理会话 · 只读")
                        .font(.system(size: 13, weight: .semibold))
                        .lineLimit(1)
                    if let badge = compactModelBadge {
                        Text(badge)
                            .font(.system(size: 10.5, weight: .semibold, design: .monospaced))
                            .foregroundColor(.indigo)
                            .lineLimit(1)
                            .padding(.horizontal, 6)
                            .padding(.vertical, 1.5)
                            .background(Color.indigo.opacity(0.13))
                            .clipShape(Capsule())
                    }
                }
                if let role, !role.isEmpty {
                    Text(role)
                        .font(.system(size: 12))
                        .foregroundColor(.secondary)
                        .lineLimit(1)
                }
            }
            Spacer()
            if isRunning && canStop {
                Button("关停") { confirmStop = true }
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundColor(.red)
            }
        }
        .padding(.horizontal, 16)
        .padding(.top, 12)
        .padding(.bottom, max(12, bottomPadding))
        .frame(maxWidth: .infinity)
        .background(Color(uiColor: .secondarySystemGroupedBackground))
        .confirmationDialog("关停这个子代理？", isPresented: $confirmStop, titleVisibility: .visible) {
            Button("关停", role: .destructive) { onStop() }
            Button("取消", role: .cancel) {}
        } message: {
            Text("它正在进行的工作会被中断，已完成的内容会保留。")
        }
    }
}

/// 消息流里内联的子代理卡片（对齐桌面端）：显示角色、类型、状态，点一下进入子会话（只读）。
public struct SubagentInlineCardView: View {
    public let item: SubagentItem
    @State private var translatedDisplayName: String? = nil

    public init(item: SubagentItem) {
        self.item = item
    }

    private var resolvedDisplayName: String {
        guard AIAssistManager.shared.isSubagentTranslateActive else { return item.displayName }
        if let tr = translatedDisplayName ?? AIAssistManager.shared.cachedStepDetailTranslation(kind: "subagent", text: item.displayName) {
            return tr
        }
        return item.displayName
    }

    public var body: some View {
        let card = HStack(spacing: 10) {
            statusIcon
            VStack(alignment: .leading, spacing: 2) {
                Text(resolvedDisplayName)
                    .font(.system(size: 14, weight: .medium))
                    .foregroundColor(item.isGone ? .secondary : .primary)
                    .lineLimit(1)
                HStack(spacing: 6) {
                    if let t = SubagentTypeLocalizer.badge(for: item.typeName, displayName: resolvedDisplayName) {
                        Text(t)
                    }
                    if let model = item.modelBadgeText, !model.isEmpty {
                        Text(model)
                    }
                    if !item.statusText.isEmpty, item.status != "done" {
                        Text(item.statusText)
                    }
                    if let n = item.stepCount, n > 0, item.isRunning {
                        Text("\(n) 步")
                    }
                }
                .font(.system(size: 12))
                .foregroundColor(.secondary)
                .lineLimit(1)
            }
            Spacer(minLength: 8)
            if !item.isGone {
                Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundColor(.secondary.opacity(0.6))
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 10)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color(uiColor: .secondarySystemGroupedBackground))
        .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .stroke(Color.primary.opacity(0.08), lineWidth: 0.8)
        )
        .contentShape(Rectangle())
        .task(id: "\(item.id)|\(item.displayName)|\(AIAssistManager.shared.isSubagentTranslateActive)") {
            let assist = AIAssistManager.shared
            guard assist.isSubagentTranslateActive,
                  AIAssistManager.needsStepDetailTranslation(item.displayName) else { return }
            if let hit = assist.cachedStepDetailTranslation(kind: "subagent", text: item.displayName) {
                translatedDisplayName = hit
                return
            }
            let res = await assist.translateStepDetailsOnDemand(
                items: [(id: "sa", kind: "subagent", text: item.displayName)],
                sourceModule: "ios.subagent_inline",
                allowAnyContentGate: true
            )
            if let tr = res["sa"] {
                translatedDisplayName = tr
            }
        }

        if item.isGone {
            card
        } else {
            NavigationLink(value: item.conversationItem) { card }
                .buttonStyle(.plain)
        }
    }

    @ViewBuilder
    private var statusIcon: some View {
        if item.isRunning {
            ProgressView().controlSize(.small)
        } else if item.isGone {
            Image(systemName: "questionmark.circle")
                .font(.system(size: 16))
                .foregroundColor(.secondary)
        } else {
            Image(systemName: "checkmark.circle")
                .font(.system(size: 16))
                .foregroundColor(.secondary)
        }
    }
}

/// Antigravity 2.35 parity: collapses consecutive parallel subagent launches into a single expandable row.
public struct SubagentGroupInlineCardView: View {
    public let items: [SubagentItem]
    @State private var isExpanded: Bool = false

    public init(items: [SubagentItem]) {
        self.items = items
    }

    private var runningCount: Int {
        items.filter(\.isRunning).count
    }

    private var statusSummary: String {
        let running = runningCount
        let done = items.filter { !$0.isRunning && !$0.isGone }.count
        let base: String
        if running > 0 {
            base = done > 0
                ? String(localized: "\(running) 运行中 · \(done) 已完成", locale: AppUILanguage.westernDigitLocale)
                : String(localized: "\(running) 运行中", locale: AppUILanguage.westernDigitLocale)
        } else {
            base = String(localized: "全部已完成")
        }
        var seenModels: [String] = []
        for sub in items {
            if let m = sub.modelBadgeText, !m.isEmpty, !seenModels.contains(m) {
                seenModels.append(m)
            }
        }
        guard !seenModels.isEmpty else { return base }
        let modelPart = seenModels.count <= 2 ? seenModels.joined(separator: " / ") : "\(seenModels[0]) +\(seenModels.count - 1)"
        return "\(base) · \(modelPart)"
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Button(action: {
                withAnimation(.spring(response: 0.3, dampingFraction: 0.85)) {
                    isExpanded.toggle()
                }
            }) {
                HStack(spacing: 10) {
                    if runningCount > 0 {
                        ProgressView().controlSize(.small)
                    } else {
                        Image(systemName: "checkmark.circle")
                            .font(.system(size: 16))
                            .foregroundColor(.secondary)
                    }
                    VStack(alignment: .leading, spacing: 2) {
                        Text(String(localized: "并行启动 \(items.count) 个子代理", locale: AppUILanguage.westernDigitLocale))
                            .font(.system(size: 14, weight: .medium))
                            .foregroundColor(.primary)
                            .lineLimit(1)
                        Text(statusSummary)
                            .font(.system(size: 12))
                            .foregroundColor(.secondary)
                            .lineLimit(1)
                    }
                    Spacer(minLength: 8)
                    Image(systemName: isExpanded ? "chevron.down" : "chevron.right")
                        .flipsForRightToLeftLayoutDirection(true)
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundColor(.secondary.opacity(0.7))
                }
                .padding(.horizontal, 14)
                .padding(.vertical, 10)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(Color(uiColor: .secondarySystemGroupedBackground))
                .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: 12, style: .continuous)
                        .stroke(Color.primary.opacity(0.08), lineWidth: 0.8)
                )
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)

            if isExpanded {
                VStack(alignment: .leading, spacing: 6) {
                    ForEach(items) { sub in
                        SubagentInlineCardView(item: sub)
                    }
                }
                .padding(.leading, 10)
            }
        }
    }
}
