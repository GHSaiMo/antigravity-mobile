import SwiftUI

/// 新建对话 2×2 快捷指令仓库：本地 UserDefaults 毫秒级兜底 + Go 网关 `/gateway/launchpad-shortcuts` 跨端同步。
@MainActor
@Observable
public final class LaunchpadShortcutsStore {
    public static let shared = LaunchpadShortcutsStore()
    public static let maxSlots = 4
    private static let cacheKey = "mgy_launchpad_shortcuts_v1"

    public enum PinResult: Equatable {
        case added(Int)
        case alreadyPinned
        case full
    }

    public private(set) var customized: Bool = false
    public private(set) var items: [LaunchpadShortcutItem] = []
    public private(set) var isSyncing: Bool = false
    public var syncError: String?

    private struct LocalCache: Codable {
        let customized: Bool
        let items: [LaunchpadShortcutItem]
    }

    private init() {
        if let cached = Self.loadCache() {
            self.customized = cached.customized && !cached.items.isEmpty
            self.items = Array(cached.items.prefix(Self.maxSlots))
        }
    }

    private static func loadCache() -> LocalCache? {
        guard let data = UserDefaults.standard.data(forKey: cacheKey) else { return nil }
        return try? JSONDecoder().decode(LocalCache.self, from: data)
    }

    private static func saveCache(customized: Bool, items: [LaunchpadShortcutItem]) {
        let payload = LocalCache(customized: customized && !items.isEmpty, items: Array(items.prefix(Self.maxSlots)))
        if let data = try? JSONEncoder().encode(payload) {
            UserDefaults.standard.set(data, forKey: cacheKey)
        }
    }

    public func isPinned(kind: String, ref: String) -> Bool {
        let probe = LaunchpadShortcutItem(kind: kind, ref: ref)
        return items.contains(where: { $0.id == probe.id })
    }

    public func refresh() async {
        guard let baseURL = AppSettings.shared.serverURL else { return }
        do {
            let resp = try await APIClient.shared.fetchLaunchpadShortcuts(baseURL: baseURL)
            let cleaned = Array(resp.items.prefix(Self.maxSlots))
            let nextCustom = resp.customized && !cleaned.isEmpty
            if nextCustom != customized || cleaned != items {
                customized = nextCustom
                items = cleaned
                Self.saveCache(customized: nextCustom, items: cleaned)
            }
            if syncError != nil { syncError = nil }
        } catch {
            // 离线或旧版本网关 404 时静默保留本地缓存
        }
    }

    @discardableResult
    public func pin(_ item: LaunchpadShortcutItem) -> PinResult {
        if items.contains(where: { $0.id == item.id }) {
            return .alreadyPinned
        }
        guard items.count < Self.maxSlots else {
            return .full
        }
        var next = items
        next.append(item)
        applyAndSync(next, customized: true)
        return .added(next.count)
    }

    public func unpin(kind: String, ref: String) {
        let probe = LaunchpadShortcutItem(kind: kind, ref: ref)
        let next = items.filter { $0.id != probe.id }
        applyAndSync(next, customized: !next.isEmpty)
    }

    public func remove(at index: Int) {
        guard items.indices.contains(index) else { return }
        var next = items
        next.remove(at: index)
        applyAndSync(next, customized: !next.isEmpty)
    }

    public func replace(at index: Int, with item: LaunchpadShortcutItem) {
        guard items.indices.contains(index) else { return }
        var next = items.filter { $0.id != item.id }
        let safeIdx = min(index, next.count)
        if next.count >= Self.maxSlots && safeIdx < next.count {
            next[safeIdx] = item
        } else if next.count < Self.maxSlots {
            next.insert(item, at: safeIdx)
        }
        applyAndSync(Array(next.prefix(Self.maxSlots)), customized: !next.isEmpty)
    }

    public func move(from sourceIndex: Int, to destIndex: Int) {
        guard items.indices.contains(sourceIndex),
              items.indices.contains(destIndex),
              sourceIndex != destIndex else { return }
        var next = items
        let elem = next.remove(at: sourceIndex)
        next.insert(elem, at: destIndex)
        applyAndSync(next, customized: true)
    }

    public func applyAndSync(_ raw: [LaunchpadShortcutItem], customized customFlag: Bool) {
        var dedup: [LaunchpadShortcutItem] = []
        var seen = Set<String>()
        for item in raw {
            if seen.insert(item.id).inserted {
                dedup.append(item)
                if dedup.count == Self.maxSlots { break }
            }
        }
        let effectiveCustom = customFlag && !dedup.isEmpty
        self.customized = effectiveCustom
        self.items = effectiveCustom ? dedup : []
        Self.saveCache(customized: self.customized, items: self.items)
        self.syncError = nil

        guard let baseURL = AppSettings.shared.serverURL else { return }
        isSyncing = true
        let payloadItems = self.items
        let payloadCustom = self.customized
        Task {
            defer { isSyncing = false }
            do {
                let resp: LaunchpadShortcutsResponse
                if payloadCustom {
                    resp = try await APIClient.shared.saveLaunchpadShortcuts(payloadItems, customized: true, baseURL: baseURL)
                } else {
                    resp = try await APIClient.shared.resetLaunchpadShortcuts(baseURL: baseURL)
                }
                let serverItems = Array(resp.items.prefix(Self.maxSlots))
                let serverCustom = resp.customized && !serverItems.isEmpty
                if serverCustom != self.customized || serverItems != self.items {
                    self.customized = serverCustom
                    self.items = serverItems
                    Self.saveCache(customized: serverCustom, items: serverItems)
                }
            } catch {
                // 静默兜底本地保存，兼容旧网关
            }
        }
    }

    public func resetToSmartDefaults() {
        applyAndSync([], customized: false)
    }
}

// MARK: - 2×2 快捷指令配置 Sheet

struct LaunchpadShortcutConfiguratorSheet: View {
    let slashCommands: [SlashCommandOption]
    let pendingPinItem: LaunchpadShortcutItem?
    let onOpenWorkflowManager: () -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var shortcutStore = LaunchpadShortcutsStore.shared
    @State private var workflowStore = WorkflowTemplateStore.shared
    @State private var activeTab: PickerTab = .workflow
    @State private var searchQuery: String = ""
    @State private var activePendingItem: LaunchpadShortcutItem?
    @State private var toastMessage: String?

    private enum PickerTab: Int, CaseIterable, Identifiable {
        case workflow = 0
        case slash = 1
        case skill = 2
        case prompt = 3

        var id: Int { rawValue }
    }

    private func t20(
        _ zh: String,
        _ zhHant: String,
        _ en: String,
        _ ja: String,
        _ tr: String,
        _ vi: String,
        _ ko: String,
        _ ptBR: String,
        _ ru: String,
        _ es: String,
        _ de: String,
        _ fr: String,
        _ id: String,
        _ th: String,
        _ it: String,
        _ pl: String,
        _ ar: String,
        _ uk: String,
        _ he: String,
        _ ms: String
    ) -> String {
        switch AppUILanguage.current {
        case .zhHans: return zh
        case .zhHant: return zhHant
        case .ja: return ja
        case .tr: return tr
        case .vi: return vi
        case .ko: return ko
        case .ptBR: return ptBR
        case .ru: return ru
        case .es: return es
        case .de: return de
        case .fr: return fr
        case .id: return id
        case .th: return th
        case .it: return it
        case .pl: return pl
        case .ar: return ar
        case .uk: return uk
        case .he: return he
        case .ms: return ms
        case .en: return en
        }
    }

    private func tabTitle(_ tab: PickerTab) -> String {
        switch tab {
        case .workflow: return "Workflow"
        case .slash: return t20("斜杠", "斜線", "Slash", "スラッシュ", "Slash", "Lệnh /", "슬래시", "Slash", "Слэш", "Slash", "Slash", "Slash", "Slash", "Slash", "Slash", "Slash", "Slash", "Слэш", "Slash", "Slash")
        case .skill: return t20("技能", "技能", "Skills", "スキル", "Skill", "Kỹ năng", "스킬", "Skills", "Навыки", "Skills", "Skills", "Skills", "Skills", "Skills", "Skills", "Skills", "Skills", "Skills", "Skills", "Skills")
        case .prompt: return t20("模板", "範本", "Prompts", "テンプレート", "Şablon", "Mẫu", "템플릿", "Prompts", "Шаблоны", "Prompts", "Vorlagen", "Prompts", "Prompt", "เทมเพลต", "Prompt", "Prompty", "قوالب", "Шаблони", "תבניות", "Templat")
        }
    }

    private func showToast(_ text: String) {
        withAnimation(.easeOut(duration: 0.18)) {
            toastMessage = text
        }
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.8) {
            withAnimation(.easeOut(duration: 0.2)) {
                if toastMessage == text { toastMessage = nil }
            }
        }
    }

    private func resolveDisplay(for item: LaunchpadShortcutItem) -> (svgKey: String, tint: Color, title: String, subtitle: String) {
        switch item.kind {
        case "workflow":
            if let wf = workflowStore.templates.first(where: { $0.id == item.ref }) {
                let locSub = wf.localizedSubtitle
                return (
                    "wf:\(WorkflowTemplateStyle.normalizedIconKey(wf.icon))",
                    LaunchpadCatalog.workflowTint(wf.color),
                    wf.localizedTitle,
                    locSub.isEmpty ? t20("自定义 Workflow", "自訂 Workflow", "Custom Workflow", "カスタム Workflow", "Özel İş Akışı", "Workflow tùy chỉnh", "사용자 지정 워크플로", "Workflow personalizado", "Свой Workflow", "Workflow personalizado", "Eigener Workflow", "Workflow personnalisé", "Workflow kustom", "Workflow กำหนดเอง", "Workflow personalizzato", "Własny Workflow", "Workflow مخصص", "Власний Workflow", "Workflow מותאם", "Workflow Tersuai") : locSub
                )
            }
            let fallbackKey = (item.svgKey ?? "").hasPrefix("wf:") ? (item.svgKey ?? "wf:workflow") : "wf:workflow"
            return (
                fallbackKey,
                LaunchpadCatalog.workflowTint(item.tint ?? "indigo"),
                item.title ?? item.ref,
                item.subtitle ?? t20("Workflow 模板", "Workflow 範本", "Workflow template", "Workflow テンプレート", "İş Akışı şablonu", "Mẫu Workflow", "워크플로 템플릿", "Modelo de Workflow", "Шаблон Workflow", "Plantilla de Workflow", "Workflow-Vorlage", "Modèle Workflow", "Templat Workflow", "เทมเพลต Workflow", "Modello Workflow", "Szablon Workflow", "قالب Workflow", "Шаблон Workflow", "תבנית Workflow", "Templat Workflow")
            )
        case "slash", "skill":
            if let spec = LaunchpadCatalog.coreSlashPool.first(where: { $0.name == item.ref.lowercased() }) {
                return (spec.svgKey, spec.tint, spec.localizedTitle, spec.localizedSubtitle)
            }
            if let live = slashCommands.first(where: { $0.name.lowercased() == item.ref.lowercased() }) {
                let desc = live.description.trimmingCharacters(in: .whitespacesAndNewlines)
                return (
                    "slash_skill",
                    LaunchpadCatalog.tintTeal,
                    "/\(live.name)",
                    desc.isEmpty ? t20("已安装技能指令", "已安裝技能指令", "Installed skill", "スキルコマンド", "Yüklü Skill komutu", "Lệnh kỹ năng đã cài", "설치된 스킬 명령", "Skill instalada", "Установленный навык", "Skill instalada", "Installierter Skill", "Skill installé", "Skill terpasang", "Skill ที่ติดตั้ง", "Skill installata", "Zainstalowany Skill", "Skill مثبّت", "Встановлений Skill", "Skill מותקן", "Skill Dipasang") : desc
                )
            }
            return (
                item.svgKey ?? "slash_skill",
                LaunchpadCatalog.tintColor(item.tint ?? "teal"),
                item.title ?? "/\(item.ref)",
                item.subtitle ?? t20("斜杠 / 技能指令", "斜線 / 技能指令", "Slash / Skill", "スラッシュ / スキル", "Slash / Skill", "Slash / Kỹ năng", "슬래시 / 스킬", "Slash / Skill", "Слэш / Навык", "Slash / Skill", "Slash / Skill", "Slash / Skill", "Slash / Skill", "Slash / Skill", "Slash / Skill", "Slash / Skill", "Slash / Skill", "Слэш / Skill", "Slash / Skill", "Slash / Skill")
            )
        case "prompt":
            if let spec = LaunchpadCatalog.allPromptPool.first(where: { $0.id == item.ref }) {
                return (spec.svgKey, spec.tint, spec.localizedTitle, spec.localizedSubtitle)
            }
            return (
                item.svgKey ?? "prompt_draft",
                LaunchpadCatalog.tintColor(item.tint ?? "blue"),
                item.title ?? item.ref,
                item.subtitle ?? t20("场景提示词模板", "場景提示詞範本", "Prompt template", "プロンプトテンプレート", "Prompt şablonu", "Mẫu prompt", "프롬프트 템플릿", "Modelo de prompt", "Шаблон промпта", "Plantilla de prompt", "Prompt-Vorlage", "Modèle de prompt", "Templat prompt", "เทมเพลต Prompt", "Modello prompt", "Szablon promptu", "قالب Prompt", "Шаблон промпта", "תבנית פרומפט", "Templat prom")
            )
        default:
            return ("slash_skill", LaunchpadCatalog.tintIndigo, item.title ?? item.ref, item.subtitle ?? "")
        }
    }

    private func toggleItem(_ item: LaunchpadShortcutItem) {
        if shortcutStore.isPinned(kind: item.kind, ref: item.ref) {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            shortcutStore.unpin(kind: item.kind, ref: item.ref)
            return
        }
        switch shortcutStore.pin(item) {
        case .added(let count):
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            showToast(t20("已固定到 2×2 (\(count)/4)", "已釘選至 2×2 (\(count)/4)", "Pinned to 2×2 (\(count)/4)", "2×2 に固定しました (\(count)/4)", "2×2'ye sabitlendi (\(count)/4)", "Đã ghim vào 2×2 (\(count)/4)", "2×2에 고정됨 (\(count)/4)", "Fixado em 2×2 (\(count)/4)", "Закреплено в 2×2 (\(count)/4)", "Fijado en 2×2 (\(count)/4)", "In 2×2 angeheftet (\(count)/4)", "Épinglé dans 2×2 (\(count)/4)", "Disematkan ke 2×2 (\(count)/4)", "ปักหมุดใน 2×2 แล้ว (\(count)/4)", "Fissato in 2×2 (\(count)/4)", "Przypięto do 2×2 (\(count)/4)", "تم التثبيت في 2×2 (\(count)/4)", "Закріплено в 2×2 (\(count)/4)", "הוצמד ל-2×2 (\(count)/4)", "Disematkan ke 2×2 (\(count)/4)"))
        case .alreadyPinned:
            break
        case .full:
            UINotificationFeedbackGenerator().notificationOccurred(.warning)
            showToast(t20("已选满 4 项，请先在上方移除一项", "已選滿 4 項，請先在上方移除一項", "4/4 slots full — remove one above first", "4枠が埋まっています。上から1つ削除してください", "4/4 yuva dolu — önce yukarıdan birini kaldırın", "Đã đủ 4/4 vị trí — hãy xóa bớt một mục ở trên", "4/4 슬롯이 가득 찼습니다 — 위에서 하나를 제거하세요", "4/4 espaços cheios — remova um acima primeiro", "Все 4 слота заняты — сначала уберите один выше", "4/4 espacios llenos — quita uno arriba primero", "4/4 Plätze belegt — zuerst oben einen entfernen", "4/4 emplacements pleins — retirez-en un d'abord", "Slot 4/4 penuh — hapus satu di atas dulu", "เต็ม 4/4 ช่องแล้ว — ลบออก 1 รายการด้านบนก่อน", "4/4 slot pieni — rimuovine prima uno sopra", "Wszystkie 4/4 miejsca zajęte — najpierw usuń jedno powyżej", "الخانات 4/4 ممتلئة — أزل عنصرًا من الأعلى أولًا", "Усі 4 слоти зайнято — спочатку приберіть один вище", "כל 4 המשבצות מלאות — הסר אחת למעלה קודם", "4/4 slot penuh — buang satu di atas dahulu"))
        }
    }

    var body: some View {
        NavigationStack {
            ZStack(alignment: .bottom) {
                ScrollView {
                    VStack(alignment: .leading, spacing: 16) {
                        if let pending = activePendingItem {
                            pendingSwapBanner(pending)
                        }

                        // 1. 当前 2×2 槽位预览
                        slotsPreviewSection

                        // 2. 分段分类 + 搜索
                        VStack(spacing: 10) {
                            Picker("", selection: $activeTab) {
                                ForEach(PickerTab.allCases) { tab in
                                    Text(tabTitle(tab)).tag(tab)
                                }
                            }
                            .pickerStyle(.segmented)

                            HStack(spacing: 8) {
                                Image(systemName: "magnifyingglass")
                                    .font(.system(size: 13))
                                    .foregroundColor(.secondary)
                                TextField(t20("搜索指令、技能或模板...", "搜尋指令、技能或範本...", "Search commands, skills or prompts...", "コマンド・スキル・テンプレートを検索...", "Komut, Skill veya şablon ara...", "Tìm lệnh, kỹ năng hoặc mẫu...", "명령, 스킬 또는 템플릿 검색...", "Buscar comandos, skills ou prompts...", "Поиск команд, навыков или шаблонов...", "Buscar comandos, skills o prompts...", "Befehle, Skills oder Vorlagen suchen...", "Rechercher commandes, skills ou prompts...", "Cari perintah, skills, atau prompt...", "ค้นหาคำสั่ง, Skills หรือเทมเพลต...", "Cerca comandi, skills o prompt...", "Szukaj poleceń, skills lub promptów...", "ابحث في الأوامر أو Skills أو القوالب...", "Пошук команд, Skills або шаблонів...", "חיפוש פקודות, Skills או תבניות...", "Cari arahan, Skills atau templat..."), text: $searchQuery)
                                    .font(.system(size: 14))
                                    .textInputAutocapitalization(.never)
                                    .autocorrectionDisabled()
                                if !searchQuery.isEmpty {
                                    Button {
                                        searchQuery = ""
                                    } label: {
                                        Image(systemName: "xmark.circle.fill")
                                            .font(.system(size: 14))
                                            .foregroundColor(.secondary)
                                    }
                                    .buttonStyle(.plain)
                                }
                            }
                            .padding(.horizontal, 12)
                            .padding(.vertical, 9)
                            .background(Color(uiColor: .secondarySystemBackground))
                            .clipShape(RoundedRectangle(cornerRadius: 11, style: .continuous))
                        }

                        // 3. 候选素材列表
                        candidateListSection
                    }
                    .padding(.horizontal, 16)
                    .padding(.vertical, 12)
                    .padding(.bottom, 36)
                }
                .background(Color(uiColor: .systemGroupedBackground))

                if let msg = toastMessage {
                    Text(msg)
                        .font(.system(size: 12.5, weight: .semibold))
                        .foregroundColor(.white)
                        .padding(.horizontal, 14)
                        .padding(.vertical, 9)
                        .background(Color.black.opacity(0.82), in: Capsule())
                        .padding(.bottom, 16)
                        .transition(.move(edge: .bottom).combined(with: .opacity))
                }
            }
            .navigationTitle(t20("自定义 2×2 快捷指令", "自訂 2×2 快捷指令", "Customize 2×2 Shortcuts", "2×2 ショートカット設定", "2×2 Kısayolları Özelleştir", "Tùy chỉnh lối tắt 2×2", "2×2 단축키 설정", "Personalizar Atalhos 2×2", "Настроить 2×2", "Personalizar 2×2", "2×2 anpassen", "Raccourcis 2×2", "Atur Pintasan 2×2", "ปรับแต่งทางลัด 2×2", "Scorciatoie 2×2", "Skróty 2×2", "اختصارات 2×2", "Ярлики 2×2", "קיצורי 2×2", "Pintasan 2×2"))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button(t20("完成", "完成", "Done", "完了", "Bitti", "Xong", "완료", "Concluir", "Готово", "Listo", "Fertig", "Terminé", "Selesai", "เสร็จสิ้น", "Fine", "Gotowe", "تم", "Готово", "סיום", "Selesai")) {
                        dismiss()
                    }
                    .fontWeight(.semibold)
                }
            }
        }
        .onAppear {
            activePendingItem = pendingPinItem
        }
        .task {
            await shortcutStore.refresh()
            await workflowStore.refresh()
        }
    }

    private func pendingSwapBanner(_ pending: LaunchpadShortcutItem) -> some View {
        let info = resolveDisplay(for: pending)
        return HStack(spacing: 10) {
            ZStack {
                RoundedRectangle(cornerRadius: 7, style: .continuous)
                    .fill(info.tint.opacity(0.16))
                    .frame(width: 26, height: 26)
                LaunchpadSVGIconView(iconKey: info.svgKey, tint: info.tint, size: 14)
            }
            VStack(alignment: .leading, spacing: 2) {
                Text(t20("2×2 已满，点选下方任意槽位替换为：", "2×2 已滿，點選下方任意槽位替換為：", "2×2 is full — tap any slot below to replace with:", "2×2が満枠です。下の枠をタップして置換：", "2×2 dolu — değiştirmek için bir yuvaya dokunun:", "2×2 đã đầy — chạm một vị trí bên dưới để thay bằng:", "2×2가 가득 찼습니다 — 아래 슬롯을 탭하여 교체:", "2×2 está cheio — toque em um espaço abaixo para substituir por:", "Сетка 2×2 заполнена — нажмите слот ниже для замены на:", "2×2 lleno — toca un espacio abajo para reemplazar con:", "2×2 voll — unten einen Platz zum Ersetzen tippen:", "2×2 plein — touchez un emplacement ci-dessous pour remplacer par :", "2×2 penuh — ketuk slot di bawah untuk mengganti dengan:", "2×2 เต็มแล้ว — แตะช่องด้านล่างเพื่อแทนที่ด้วย:", "2×2 pieno — tocca uno slot sotto per sostituire con:", "2×2 pełne — stuknij miejsce poniżej, aby zastąpić przez:", "شبكة 2×2 ممتلئة — اضغط على أي خانة أدناه لاستبدالها بـ:", "2×2 заповнено — торкніться слота нижче для заміни на:", "2×2 מלא — הקש על משבצת למטה להחלפה ב:", "2×2 penuh — ketik mana-mana slot di bawah untuk ganti dengan:"))
                    .font(.system(size: 11.5))
                    .foregroundColor(.secondary)
                Text(LaunchpadCatalog.bidiSafeDisplayTitle(info.title))
                    .font(.system(size: 13.5, weight: .semibold))
                    .foregroundColor(.primary)
                    .lineLimit(1)
            }
            Spacer(minLength: 4)
            Button(t20("取消", "取消", "Cancel", "キャンセル", "İptal", "Hủy", "취소", "Cancelar", "Отмена", "Cancelar", "Abbrechen", "Annuler", "Batal", "ยกเลิก", "Annulla", "Anuluj", "إلغاء", "Скасувати", "ביטול", "Batal")) {
                withAnimation(.easeOut(duration: 0.18)) {
                    activePendingItem = nil
                }
            }
            .font(.system(size: 12.5, weight: .medium))
            .foregroundColor(.secondary)
        }
        .padding(12)
        .background(LaunchpadCatalog.tintAmber.opacity(0.12))
        .clipShape(RoundedRectangle(cornerRadius: 13, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 13, style: .continuous)
                .stroke(LaunchpadCatalog.tintAmber.opacity(0.35), lineWidth: 1)
        )
    }

    private var slotsPreviewSection: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack {
                Text(t20("当前已固定 (\(shortcutStore.items.count)/4)", "目前已釘選 (\(shortcutStore.items.count)/4)", "Pinned Slots (\(shortcutStore.items.count)/4)", "固定済み (\(shortcutStore.items.count)/4)", "Sabitli Yuvalar (\(shortcutStore.items.count)/4)", "Vị trí đã ghim (\(shortcutStore.items.count)/4)", "고정된 슬롯 (\(shortcutStore.items.count)/4)", "Espaços Fixados (\(shortcutStore.items.count)/4)", "Закреплено (\(shortcutStore.items.count)/4)", "Fijados (\(shortcutStore.items.count)/4)", "Angeheftet (\(shortcutStore.items.count)/4)", "Épinglés (\(shortcutStore.items.count)/4)", "Disematkan (\(shortcutStore.items.count)/4)", "ปักหมุดแล้ว (\(shortcutStore.items.count)/4)", "Fissati (\(shortcutStore.items.count)/4)", "Przypięte (\(shortcutStore.items.count)/4)", "المثبّتة (\(shortcutStore.items.count)/4)", "Закріплено (\(shortcutStore.items.count)/4)", "מוצמדים (\(shortcutStore.items.count)/4)", "Disematkan (\(shortcutStore.items.count)/4)"))
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundColor(.primary)
                Spacer()
                if shortcutStore.customized {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        shortcutStore.resetToSmartDefaults()
                        showToast(t20("已恢复按常用智能推荐", "已恢復為常用智慧推薦", "Reset to smart recommendations", "自動おすすめに戻しました", "Akıllı önerilere sıfırlandı", "Đã khôi phục gợi ý thông minh", "스마트 추천으로 복원됨", "Restaurado para sugestões inteligentes", "Сброшено к умным рекомендациям", "Restablecido a sugerencias inteligentes", "Auf smarte Vorschläge zurückgesetzt", "Réinitialisé aux suggestions intelligentes", "Dikembalikan ke rekomendasi cerdas", "รีเซ็ตเป็นคำแนะนำอัจฉริยะแล้ว", "Ripristinati i suggerimenti intelligenti", "Przywrócono inteligentne rekomendacje", "تمت استعادة الاقتراحات الذكية", "Скинуто до розумних рекомендацій", "אופס להמלצות חכמות", "Ditetapkan semula ke cadangan pintar"))
                    } label: {
                        Text(t20("恢复智能推荐", "恢復智慧推薦", "Smart Default", "おすすめに戻す", "Akıllı Varsayılan", "Mặc định thông minh", "스마트 기본값", "Padrão Inteligente", "По умолчанию", "Predeterminado", "Standard", "Par défaut", "Default Cerdas", "ค่าเริ่มต้น", "Predefiniti", "Domyślne", "افتراضي ذكي", "Типово", "ברירת מחדל", "Lalai Pintar"))
                            .font(.system(size: 12, weight: .medium))
                            .foregroundColor(.indigo)
                    }
                    .buttonStyle(.plain)
                }
            }

            LazyVGrid(
                columns: [
                    GridItem(.flexible(), spacing: 10),
                    GridItem(.flexible(), spacing: 10)
                ],
                spacing: 10
            ) {
                ForEach(0..<LaunchpadShortcutsStore.maxSlots, id: \.self) { idx in
                    if idx < shortcutStore.items.count {
                        let item = shortcutStore.items[idx]
                        let info = resolveDisplay(for: item)
                        slotFilledCard(index: idx, item: item, info: info)
                    } else {
                        slotEmptyCard(index: idx)
                    }
                }
            }

            Text(t20(
                "未填满的空位将自动用场景模板与随机斜杠补齐，配置跨端同步。",
                "未填滿的空位將自動以場景範本與隨機斜線補齊，設定跨端同步。",
                "Unfilled slots auto-fill with prompt templates & random slash commands, synced across devices.",
                "空き枠はテンプレートとランダムなコマンドで自動補完され、全端末に同期されます。",
                "Boş yuvalar şablonlar ve rastgele slash komutlarıyla otomatik doldurulur ve cihazlar arasında eşitlenir.",
                "Các vị trí trống sẽ tự điền mẫu prompt và lệnh gạch chéo ngẫu nhiên, đồng bộ trên mọi thiết bị.",
                "비어 있는 슬롯은 프롬프트 템플릿과 랜덤 슬래시 명령으로 자동 채워지며 모든 기기에 동기화됩니다.",
                "Espaços vazios são preenchidos automaticamente com modelos e comandos slash, sincronizados entre dispositivos.",
                "Пустые слоты автоматически заполняются шаблонами и слэш-командами и синхронизируются между устройствами.",
                "Los espacios vacíos se completan automáticamente con plantillas y comandos slash, sincronizados entre dispositivos.",
                "Freie Plätze werden automatisch mit Vorlagen & Slash-Befehlen gefüllt und geräteübergreifend synchronisiert.",
                "Les emplacements vides sont remplis automatiquement par des modèles et commandes slash, synchronisés sur tous vos appareils.",
                "Slot kosong diisi otomatis dengan templat prompt & perintah slash acak, disinkronkan lintas perangkat.",
                "ช่องว่างจะเติมเทมเพลตและคำสั่ง slash ให้อัตโนมัติ และซิงก์ข้ามอุปกรณ์",
                "Gli slot vuoti si riempiono automaticamente con modelli prompt e comandi slash, sincronizzati tra dispositivi.",
                "Puste miejsca wypełniają się automatycznie szablonami promptów i poleceniami slash, synchronizowanymi między urządzeniami.",
                "تُملأ الخانات الفارغة تلقائيًا بقوالب الأوامر وأوامر Slash، وتُزامن عبر أجهزتك.",
                "Вільні слоти автоматично заповнюються шаблонами промптів і слэш-командами та синхронізуються між пристроями.",
                "משבצות פנויות מתמלאות אוטומטית בתבניות פרומפט ופקודות Slash, ומסונכרנות בין מכשירים.",
                "Slot kosong diisi secara automatik dengan templat prom & arahan slash rawak, disegerakkan merentas peranti."
            ))
            .font(.system(size: 11.5))
            .foregroundColor(.secondary)
        }
    }

    private func slotFilledCard(index: Int, item: LaunchpadShortcutItem, info: (svgKey: String, tint: Color, title: String, subtitle: String)) -> some View {
        let isSwapMode = activePendingItem != nil
        return VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 6) {
                ZStack {
                    RoundedRectangle(cornerRadius: 6, style: .continuous)
                        .fill(info.tint.opacity(0.14))
                        .frame(width: 22, height: 22)
                    LaunchpadSVGIconView(iconKey: info.svgKey, tint: info.tint, size: 13)
                }
                Text(LaunchpadCatalog.bidiSafeDisplayTitle(info.title))
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundColor(.primary)
                    .lineLimit(1)
                Spacer(minLength: 2)
                if !isSwapMode {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        shortcutStore.remove(at: index)
                    } label: {
                        Image(systemName: "xmark.circle.fill")
                            .font(.system(size: 15))
                            .foregroundColor(Color(uiColor: .tertiaryLabel))
                    }
                    .buttonStyle(.plain)
                }
            }

            HStack(spacing: 6) {
                Text(isSwapMode ? t20("点此替换", "點此替換", "Tap to replace", "タップして置換", "Değiştirmek için dokun", "Chạm để thay", "탭하여 교체", "Toque para substituir", "Нажмите для замены", "Toca para reemplazar", "Zum Ersetzen tippen", "Toucher pour remplacer", "Ketuk untuk ganti", "แตะเพื่อแทนที่", "Tocca per sostituire", "Stuknij, aby zamienić", "اضغط للاستبدال", "Торкніться для заміни", "הקש להחלפה", "Ketik untuk ganti") : info.subtitle)
                    .font(.system(size: 11))
                    .foregroundColor(isSwapMode ? LaunchpadCatalog.tintAmber : .secondary)
                    .lineLimit(1)
                Spacer(minLength: 2)
                if !isSwapMode && shortcutStore.items.count > 1 {
                    HStack(spacing: 4) {
                        if index > 0 {
                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                shortcutStore.move(from: index, to: index - 1)
                            } label: {
                                Image(systemName: "chevron.left").flipsForRightToLeftLayoutDirection(true)
                                    .font(.system(size: 10, weight: .semibold))
                                    .foregroundColor(.secondary)
                                    .frame(width: 18, height: 18)
                                    .background(Color.primary.opacity(0.06), in: Circle())
                            }
                            .buttonStyle(.plain)
                        }
                        if index < shortcutStore.items.count - 1 {
                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                shortcutStore.move(from: index, to: index + 1)
                            } label: {
                                Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                                    .font(.system(size: 10, weight: .semibold))
                                    .foregroundColor(.secondary)
                                    .frame(width: 18, height: 18)
                                    .background(Color.primary.opacity(0.06), in: Circle())
                            }
                            .buttonStyle(.plain)
                        }
                    }
                }
            }
        }
        .padding(.horizontal, 11)
        .padding(.vertical, 10)
        .background(Color(uiColor: .secondarySystemGroupedBackground))
        .clipShape(RoundedRectangle(cornerRadius: 13, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 13, style: .continuous)
                .stroke(isSwapMode ? LaunchpadCatalog.tintAmber.opacity(0.55) : Color.primary.opacity(0.08), lineWidth: isSwapMode ? 1.2 : 0.8)
        )
        .contentShape(RoundedRectangle(cornerRadius: 13, style: .continuous))
        .onTapGesture {
            if let pending = activePendingItem {
                UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                shortcutStore.replace(at: index, with: pending)
                activePendingItem = nil
                showToast(t20("已替换槽位 \(index + 1)", "已替換槽位 \(index + 1)", "Replaced slot \(index + 1)", "枠 \(index + 1) を置換しました", "Yuva \(index + 1) değiştirildi", "Đã thay vị trí \(index + 1)", "슬롯 \(index + 1) 교체됨", "Espaço \(index + 1) substituído", "Слот \(index + 1) заменён", "Espacio \(index + 1) reemplazado", "Platz \(index + 1) ersetzt", "Emplacement \(index + 1) remplacé", "Slot \(index + 1) diganti", "แทนที่ช่อง \(index + 1) แล้ว", "Slot \(index + 1) sostituito", "Zastąpiono miejsce \(index + 1)", "تم استبدال الخانة \(index + 1)", "Слот \(index + 1) замінено", "משבצת \(index + 1) הוחלפה", "Slot \(index + 1) digantikan"))
            }
        }
    }

    private func slotEmptyCard(index: Int) -> some View {
        VStack(spacing: 4) {
            Image(systemName: "plus")
                .font(.system(size: 13, weight: .medium))
                .foregroundColor(Color(uiColor: .tertiaryLabel))
            Text(t20("空位 \(index + 1) · 自动补位", "空位 \(index + 1) · 自動補位", "Slot \(index + 1) · Auto", "枠 \(index + 1) · 自動補完", "Yuva \(index + 1) · Otomatik", "Vị trí \(index + 1) · Tự động", "슬롯 \(index + 1) · 자동", "Espaço \(index + 1) · Auto", "Слот \(index + 1) · Авто", "Espacio \(index + 1) · Auto", "Platz \(index + 1) · Auto", "Place \(index + 1) · Auto", "Slot \(index + 1) · Otomatis", "ช่อง \(index + 1) · อัตโนมัติ", "Slot \(index + 1) · Auto", "Slot \(index + 1) · Auto", "خانة \(index + 1) · تلقائي", "Слот \(index + 1) · Авто", "משבצת \(index + 1) · אוטומטי", "Slot \(index + 1) · Auto"))
                .font(.system(size: 11))
                .foregroundColor(.secondary)
        }
        .frame(maxWidth: .infinity)
        .frame(height: 62)
        .background(Color(uiColor: .secondarySystemGroupedBackground).opacity(0.5))
        .clipShape(RoundedRectangle(cornerRadius: 13, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 13, style: .continuous)
                .stroke(Color.primary.opacity(0.14), style: StrokeStyle(lineWidth: 1, dash: [4, 4]))
        )
    }

    @ViewBuilder
    private var candidateListSection: some View {
        let q = searchQuery.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        switch activeTab {
        case .workflow:
            VStack(alignment: .leading, spacing: 8) {
                let list = workflowStore.templates.filter { tpl in
                    q.isEmpty
                        || tpl.title.lowercased().contains(q)
                        || tpl.subtitle.lowercased().contains(q)
                        || tpl.localizedTitle.lowercased().contains(q)
                        || tpl.localizedSubtitle.lowercased().contains(q)
                }
                ForEach(list) { tpl in
                    let wfIconKey = "wf:\(WorkflowTemplateStyle.normalizedIconKey(tpl.icon))"
                    let locTitle = tpl.localizedTitle
                    let locSub = tpl.localizedSubtitle
                    let shortcut = LaunchpadShortcutItem(
                        kind: "workflow",
                        ref: tpl.id,
                        title: tpl.title,
                        subtitle: tpl.subtitle,
                        svgKey: wfIconKey,
                        tint: LaunchpadCatalog.safeTintName(tpl.color)
                    )
                    candidateRow(
                        item: shortcut,
                        svgKey: wfIconKey,
                        tint: LaunchpadCatalog.workflowTint(tpl.color),
                        title: locTitle,
                        subtitle: locSub.isEmpty ? tpl.localizedTemplatePrompt : locSub,
                        badge: tpl.inQuickMenu ? t20("快选", "快選", "Quick", "クイック", "Hızlı", "Nhanh", "빠른", "Rápido", "Быстро", "Rápido", "Schnell", "Rapide", "Cepat", "ด่วน", "Rapido", "Szybkie", "سريع", "Швидко", "מהיר", "Pantas") : nil
                    )
                }

                Button {
                    dismiss()
                    DispatchQueue.main.asyncAfter(deadline: .now() + 0.25) {
                        onOpenWorkflowManager()
                    }
                } label: {
                    HStack(spacing: 6) {
                        Image(systemName: "slider.horizontal.3")
                            .font(.system(size: 13))
                        Text(t20("新建或编辑 Workflow 模板", "新增或編輯 Workflow 範本", "Create or edit Workflow templates", "Workflow テンプレートを管理", "İş Akışı şablonu oluştur veya düzenle", "Tạo hoặc sửa mẫu Workflow", "워크플로 템플릿 만들기·편집", "Criar ou editar modelos de Workflow", "Создать или изменить шаблоны Workflow", "Crear o editar plantillas de Workflow", "Workflow-Vorlagen erstellen / bearbeiten", "Créer ou modifier les modèles Workflow", "Buat atau edit templat Workflow", "สร้างหรือแก้ไขเทมเพลต Workflow", "Crea o modifica modelli Workflow", "Utwórz lub edytuj szablony Workflow", "إنشاء أو تعديل قوالب Workflow", "Створити або редагувати шаблони Workflow", "צור או ערוך תבניות Workflow", "Cipta atau sunting templat Workflow"))
                            .font(.system(size: 13, weight: .medium))
                    }
                    .foregroundColor(.indigo)
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 12)
                    .background(Color(uiColor: .secondarySystemGroupedBackground))
                    .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
                }
                .buttonStyle(.plain)
            }

        case .slash:
            VStack(alignment: .leading, spacing: 8) {
                let localCounts = SlashUsageLocalStore.counts()
                let gatewayByName: [String: SlashCommandOption] = Dictionary(
                    slashCommands.map { ($0.name.lowercased(), $0) },
                    uniquingKeysWith: { first, _ in first }
                )
                let coreNames = Set(LaunchpadCatalog.coreSlashPool.map(\.name))

                let coreFiltered = LaunchpadCatalog.coreSlashPool.filter { $0.matchesSearch(q) }
                ForEach(coreFiltered, id: \.name) { spec in
                    let liveCount = max(gatewayByName[spec.name]?.usageCount ?? 0, localCounts[spec.name] ?? 0)
                    let item = LaunchpadShortcutItem(
                        kind: "slash",
                        ref: spec.name,
                        title: spec.localizedTitle,
                        subtitle: spec.localizedSubtitle,
                        svgKey: spec.svgKey,
                        tint: spec.tintName
                    )
                    candidateRow(
                        item: item,
                        svgKey: spec.svgKey,
                        tint: spec.tint,
                        title: spec.localizedTitle,
                        subtitle: spec.localizedSubtitle,
                        badge: liveCount > 0 ? t20("用过 \(liveCount) 次", "用過 \(liveCount) 次", "\(liveCount)×", "\(liveCount)回", "\(liveCount)×", "\(liveCount)×", "\(liveCount)회", "\(liveCount)×", "\(liveCount)×", "\(liveCount)×", "\(liveCount)×", "\(liveCount)×", "\(liveCount)×", "\(liveCount)×", "\(liveCount)×", "\(liveCount)×", "\(liveCount)×", "\(liveCount)×", "\(liveCount)×", "\(liveCount)×") : nil
                    )
                }

                let extraSystem = slashCommands.filter { cmd in
                    let lower = cmd.name.lowercased()
                    return cmd.kind.lowercased() == "system"
                        && !coreNames.contains(lower)
                        && !LaunchpadCatalog.midChatExcludedSlashes.contains(lower)
                        && (q.isEmpty || lower.contains(q) || cmd.description.lowercased().contains(q))
                }
                ForEach(extraSystem) { cmd in
                    let liveCount = max(cmd.usageCount, localCounts[cmd.name.lowercased()] ?? 0)
                    let item = LaunchpadShortcutItem(
                        kind: "slash",
                        ref: cmd.name,
                        title: "/\(cmd.name)",
                        subtitle: cmd.description,
                        svgKey: "slash_skill",
                        tint: "blue"
                    )
                    candidateRow(
                        item: item,
                        svgKey: "slash_skill",
                        tint: LaunchpadCatalog.tintBlue,
                        title: "/\(cmd.name)",
                        subtitle: cmd.description.isEmpty ? t20("系统斜杠指令", "系統斜線指令", "System slash command", "システムコマンド", "Sistem slash komutu", "Lệnh gạch chéo hệ thống", "시스템 슬래시 명령", "Comando slash do sistema", "Системная слэш-команда", "Comando slash del sistema", "System-Slash-Befehl", "Commande slash système", "Perintah slash sistem", "คำสั่ง slash ของระบบ", "Comando slash di sistema", "Systemowe polecenie slash", "أمر Slash للنظام", "Системна слэш-команда", "פקודת Slash מערכת", "Arahan slash sistem") : cmd.description,
                        badge: liveCount > 0 ? t20("用过 \(liveCount) 次", "用過 \(liveCount) 次", "\(liveCount)×", "\(liveCount)回", "\(liveCount)×", "\(liveCount)×", "\(liveCount)회", "\(liveCount)×", "\(liveCount)×", "\(liveCount)×", "\(liveCount)×", "\(liveCount)×", "\(liveCount)×", "\(liveCount)×", "\(liveCount)×", "\(liveCount)×", "\(liveCount)×", "\(liveCount)×", "\(liveCount)×", "\(liveCount)×") : nil
                    )
                }
            }

        case .skill:
            VStack(alignment: .leading, spacing: 8) {
                let localCounts = SlashUsageLocalStore.counts()
                let slashExcludedNames = Set(LaunchpadCatalog.coreSlashPool.map(\.name))
                    .union(LaunchpadCatalog.midChatExcludedSlashes)
                let skills = slashCommands
                    .filter { cmd in
                        let lower = cmd.name.lowercased()
                        return cmd.kind.lowercased() != "system" && !slashExcludedNames.contains(lower)
                    }
                    .filter { cmd in
                        q.isEmpty
                            || cmd.name.lowercased().contains(q)
                            || cmd.title.lowercased().contains(q)
                            || cmd.description.lowercased().contains(q)
                    }
                    .sorted { lhs, rhs in
                        let lc = max(lhs.usageCount, localCounts[lhs.name.lowercased()] ?? 0)
                        let rc = max(rhs.usageCount, localCounts[rhs.name.lowercased()] ?? 0)
                        if lc != rc { return lc > rc }
                        return lhs.name.lowercased() < rhs.name.lowercased()
                    }

                if skills.isEmpty {
                    Text(t20("当前未检测到匹配的已安装技能", "目前未偵測到符合的已安裝技能", "No matching installed skills found", "一致するインストール済みスキルはありません", "Eşleşen yüklü Skill bulunamadı", "Không tìm thấy kỹ năng đã cài phù hợp", "일치하는 설치된 스킬이 없습니다", "Nenhuma skill instalada correspondente", "Подходящие установленные навыки не найдены", "No se encontraron skills instaladas coincidentes", "Keine passenden installierten Skills gefunden", "Aucun skill installé correspondant", "Tidak ada skill terpasang yang cocok", "ไม่พบ Skill ที่ติดตั้งตรงกัน", "Nessuna Skill installata corrispondente", "Nie znaleziono pasujących zainstalowanych Skills", "لم يتم العثور على Skills مطابقة مثبّتة", "Не знайдено відповідних встановлених Skills", "לא נמצאו Skills מותקנים תואמים", "Tiada Skills dipasang yang sepadan ditemui"))
                        .font(.system(size: 13))
                        .foregroundColor(.secondary)
                        .frame(maxWidth: .infinity, alignment: .center)
                        .padding(.vertical, 28)
                } else {
                    ForEach(skills) { cmd in
                        let liveCount = max(cmd.usageCount, localCounts[cmd.name.lowercased()] ?? 0)
                        let item = LaunchpadShortcutItem(
                            kind: "skill",
                            ref: cmd.name,
                            title: "/\(cmd.name)",
                            subtitle: cmd.description,
                            svgKey: "slash_skill",
                            tint: "teal"
                        )
                        candidateRow(
                            item: item,
                            svgKey: "slash_skill",
                            tint: LaunchpadCatalog.tintTeal,
                            title: "/\(cmd.name)",
                            subtitle: cmd.description.isEmpty ? t20("已安装技能", "已安裝技能", "Installed skill", "インストール済みスキル", "Yüklü Skill", "Kỹ năng đã cài", "설치된 스킬", "Skill instalada", "Установленный навык", "Skill instalada", "Installierter Skill", "Skill installé", "Skill terpasang", "Skill ที่ติดตั้ง", "Skill installata", "Zainstalowany Skill", "Skill مثبّت", "Встановлений Skill", "Skill מותקן", "Skill Dipasang") : cmd.description,
                            badge: liveCount > 0 ? t20("用过 \(liveCount) 次", "用過 \(liveCount) 次", "\(liveCount)×", "\(liveCount)回", "\(liveCount)×", "\(liveCount)×", "\(liveCount)회", "\(liveCount)×", "\(liveCount)×", "\(liveCount)×", "\(liveCount)×", "\(liveCount)×", "\(liveCount)×", "\(liveCount)×", "\(liveCount)×", "\(liveCount)×", "\(liveCount)×", "\(liveCount)×", "\(liveCount)×", "\(liveCount)×") : nil
                        )
                    }
                }
            }

        case .prompt:
            VStack(alignment: .leading, spacing: 14) {
                let pureFiltered = LaunchpadCatalog.pureChatPromptPool.filter { $0.matchesSearch(q) }
                if !pureFiltered.isEmpty {
                    VStack(alignment: .leading, spacing: 8) {
                        Text(t20("独立对话场景模板", "獨立對話場景範本", "Standalone Chat Templates", "単独チャットテンプレート", "Bağımsız Sohbet Şablonları", "Mẫu trò chuyện độc lập", "독립 대화 템플릿", "Modelos de Conversa Independente", "Шаблоны отдельных чатов", "Plantillas de chat independiente", "Einzelchat-Vorlagen", "Modèles de chat autonome", "Templat Obrolan Mandiri", "เทมเพลตแชทอิสระ", "Modelli chat autonoma", "Szablony niezależnego czatu", "قوالب المحادثة المستقلة", "Шаблони окремого чату", "תבניות שיחה עצמאית", "Templat Sembang Kendiri"))
                            .font(.system(size: 12, weight: .semibold))
                            .foregroundColor(.secondary)
                            .padding(.leading, 4)
                        ForEach(pureFiltered, id: \.id) { spec in
                            let item = LaunchpadShortcutItem(
                                kind: "prompt",
                                ref: spec.id,
                                title: spec.localizedTitle,
                                subtitle: spec.localizedSubtitle,
                                svgKey: spec.svgKey,
                                tint: spec.tintName
                            )
                            candidateRow(
                                item: item,
                                svgKey: spec.svgKey,
                                tint: spec.tint,
                                title: spec.localizedTitle,
                                subtitle: spec.localizedSubtitle,
                                badge: nil
                            )
                        }
                    }
                }

                let wsFiltered = LaunchpadCatalog.workspacePromptPool.filter { $0.matchesSearch(q) }
                if !wsFiltered.isEmpty {
                    VStack(alignment: .leading, spacing: 8) {
                        Text(t20("代码工作区模板", "程式碼工作區範本", "Workspace Templates", "ワークスペース用テンプレート", "Çalışma Alanı Şablonları", "Mẫu không gian mã", "워크스페이스 템플릿", "Modelos de Workspace", "Шаблоны проекта", "Plantillas de workspace", "Workspace-Vorlagen", "Modèles d'espace de travail", "Templat Workspace", "เทมเพลต Workspace", "Modelli Workspace", "Szablony Workspace", "قوالب مساحة العمل", "Шаблони робочого простору", "תבניות סביבת עבודה", "Templat Ruang Kerja"))
                            .font(.system(size: 12, weight: .semibold))
                            .foregroundColor(.secondary)
                            .padding(.leading, 4)
                        ForEach(wsFiltered, id: \.id) { spec in
                            let item = LaunchpadShortcutItem(
                                kind: "prompt",
                                ref: spec.id,
                                title: spec.localizedTitle,
                                subtitle: spec.localizedSubtitle,
                                svgKey: spec.svgKey,
                                tint: spec.tintName
                            )
                            candidateRow(
                                item: item,
                                svgKey: spec.svgKey,
                                tint: spec.tint,
                                title: spec.localizedTitle,
                                subtitle: spec.localizedSubtitle,
                                badge: nil
                            )
                        }
                    }
                }
            }
        }
    }

    private func candidateRow(
        item: LaunchpadShortcutItem,
        svgKey: String,
        tint: Color,
        title: String,
        subtitle: String,
        badge: String?
    ) -> some View {
        let pinned = shortcutStore.isPinned(kind: item.kind, ref: item.ref)
        return Button {
            toggleItem(item)
        } label: {
            HStack(spacing: 11) {
                ZStack {
                    RoundedRectangle(cornerRadius: 8, style: .continuous)
                        .fill(tint.opacity(0.14))
                        .frame(width: 30, height: 30)
                    LaunchpadSVGIconView(iconKey: svgKey, tint: tint, size: 15.5)
                }
                VStack(alignment: .leading, spacing: 2.5) {
                    HStack(spacing: 6) {
                        Text(LaunchpadCatalog.bidiSafeDisplayTitle(title))
                            .font(.system(size: 14, weight: .semibold))
                            .foregroundColor(.primary)
                            .lineLimit(1)
                        if let badge {
                            Text(badge)
                                .font(.system(size: 10.5, weight: .medium))
                                .foregroundColor(LaunchpadCatalog.tintTeal)
                                .padding(.horizontal, 6)
                                .padding(.vertical, 1.5)
                                .background(LaunchpadCatalog.tintTeal.opacity(0.12))
                                .clipShape(Capsule())
                        }
                    }
                    Text(subtitle)
                        .font(.system(size: 12))
                        .foregroundColor(.secondary)
                        .lineLimit(1)
                }
                Spacer(minLength: 6)
                Image(systemName: pinned ? "checkmark.circle.fill" : "plus.circle")
                    .font(.system(size: 19))
                    .foregroundColor(pinned ? .indigo : Color(uiColor: .tertiaryLabel))
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 10)
            .background(Color(uiColor: .secondarySystemGroupedBackground))
            .clipShape(RoundedRectangle(cornerRadius: 13, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 13, style: .continuous)
                    .stroke(pinned ? Color.indigo.opacity(0.35) : Color.primary.opacity(0.06), lineWidth: 0.9)
            )
        }
        .buttonStyle(.plain)
    }
}
