import SwiftUI
import UIKit

struct AIAssistSettingsView: View {
    @State private var manager = AIAssistManager.shared
    @State private var settings = AppSettings.shared

    private var rehydrateScopeSummary: String {
        let count = manager.prefs.rehydrateScopePaths.count
        switch manager.prefs.normalizedRehydrateScope {
        case "include":
            return String(localized: "仅 \(count) 个项目", locale: AppUILanguage.westernDigitLocale)
        case "exclude":
            return String(localized: "排除 \(count) 个项目", locale: AppUILanguage.westernDigitLocale)
        default:
            return String(localized: "全部项目")
        }
    }

    private var autoCompactSummary: String {
        manager.prefs.autoCompactSummaryText
    }

    var body: some View {
        Form {
            // MARK: - 1. 下一步提示词建议 (全语种可见)
            Section(
                header: Text("提示词建议"),
                footer: Text("存在审批卡片、Proceed/Continue 按钮或输入框已有草稿时自动隐藏，避免打扰。")
            ) {
                Toggle(isOn: Binding(
                    get: { manager.prefs.nextPromptEnabled },
                    set: { newVal in
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        Task { await manager.setNextPromptEnabled(newVal) }
                    }
                )) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text("下一步提示词建议")
                        Text("每轮回复完成后轻量预测 1 条建议胶囊")
                            .font(.caption)
                            .foregroundColor(.secondary)
                    }
                }
                .disabled(settings.isDemoMode || !manager.isAvailable)

                if manager.prefs.nextPromptEnabled {
                    Toggle(isOn: Binding(
                        get: { settings.suggestedReplyTapToSend },
                        set: { newVal in
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            settings.suggestedReplyTapToSend = newVal
                        }
                    )) {
                        VStack(alignment: .leading, spacing: 2) {
                            Text(String(localized: "轻点提示词直接发送"))
                            Text(String(localized: "开启后轻点建议胶囊直接发送上屏；关闭时轻点填框、长按发送"))
                                .font(.caption)
                                .foregroundColor(.secondary)
                        }
                    }
                    .disabled(settings.isDemoMode || !manager.isAvailable)
                }
            }

            // MARK: - 2. 压缩后上下文回灌 (Post-Compact Rehydration)
            Section(
                header: Text("长会话防失忆"),
                footer: Text(
                    manager.rehydrateHookInstalled
                        ? String(localized: "已通过本机 PreInvocation Hook 注册。对话发生压缩后，自动回灌用户目标、近期摘要与活跃工作区文件，并自动脱敏凭据。")
                        : String(localized: "开启后由网关向本机 ~/.gemini/config/hooks.json 注册轻量级 PreInvocation Hook，零额外依赖、仅在压缩后触发。")
                )
            ) {
                NavigationLink {
                    AutoCompactSettingsView()
                } label: {
                    VStack(alignment: .leading, spacing: 3) {
                        ViewThatFits(in: .horizontal) {
                            HStack(spacing: 8) {
                                Text(String(localized: "自动压缩上下文"))
                                    .lineLimit(1)
                                    .fixedSize(horizontal: true, vertical: false)
                                Spacer(minLength: 8)
                                Text(autoCompactSummary)
                                    .font(.subheadline)
                                    .foregroundColor(.secondary)
                                    .lineLimit(1)
                                    .fixedSize(horizontal: true, vertical: false)
                            }
                            VStack(alignment: .leading, spacing: 2) {
                                Text(String(localized: "自动压缩上下文"))
                                    .fixedSize(horizontal: false, vertical: true)
                                Text(autoCompactSummary)
                                    .font(.subheadline)
                                    .foregroundColor(.secondary)
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.82)
                            }
                        }
                        Text(String(localized: "上下文达阈值或闲置缓存冷却后自动提醒或压缩，共享下方项目范围"))
                            .font(.caption)
                            .foregroundColor(.secondary)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    .padding(.vertical, 1)
                }
                .disabled(settings.isDemoMode)

                Toggle(isOn: Binding(
                    get: { manager.prefs.postCompactRehydrateEnabled },
                    set: { newVal in
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        Task { await manager.setPostCompactRehydrateEnabled(newVal) }
                    }
                )) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text("压缩后自动回灌上下文")
                        Text("长对话触发 /compact 后自动恢复工作脉络与关键文件")
                            .font(.caption)
                            .foregroundColor(.secondary)
                    }
                }
                .disabled(settings.isDemoMode)

                if manager.prefs.postCompactRehydrateEnabled || manager.prefs.isAutoCompactActive {
                    NavigationLink {
                        RehydrateScopeSettingsView()
                    } label: {
                        HStack(spacing: 8) {
                            Text(String(localized: "生效范围"))
                            Spacer(minLength: 8)
                            Text(rehydrateScopeSummary)
                                .font(.subheadline)
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                        }
                    }
                    .disabled(settings.isDemoMode)
                }

                NavigationLink {
                    LifecycleHooksViewerView()
                } label: {
                    HStack(spacing: 8) {
                        Text(String(localized: "生命周期 Hooks"))
                        Spacer(minLength: 8)
                        Text(String(localized: "查看与启停"))
                            .font(.subheadline)
                            .foregroundColor(.secondary)
                            .lineLimit(1)
                    }
                }
                .disabled(settings.isDemoMode)
            }

            // MARK: - 3. 主推理引擎（用于预测提示词，非英语客户端的智能翻译默认跟随此引擎）
            Section(
                header: Text(String(localized: "推理引擎")),
                footer: Text(mainEngineFooterText)
            ) {
                NavigationLink {
                    AIAssistEngineSettingsView(target: .assist)
                } label: {
                    HStack(spacing: 8) {
                        Text(String(localized: "推理引擎"))
                            .lineLimit(1)
                            .minimumScaleFactor(0.84)
                            .layoutPriority(1)
                        Spacer(minLength: 8)
                        Text(manager.engineSummaryLabel)
                            .font(.subheadline)
                            .foregroundColor(manager.usingCustomEngine ? .indigo : .secondary)
                            .lineLimit(1)
                            .minimumScaleFactor(0.84)
                    }
                }
            }

            // MARK: - 4. 语音识别引擎（可选自定义 OpenAI 兼容 STT，如本地 SenseVoice / Whisper）
            Section(
                header: Text(String(localized: "语音识别")),
                footer: Text(dictationEngineFooterText)
            ) {
                NavigationLink {
                    VoiceDictationEngineSettingsView()
                } label: {
                    HStack(spacing: 8) {
                        Text(String(localized: "语音识别引擎"))
                            .lineLimit(1)
                            .minimumScaleFactor(0.84)
                            .layoutPriority(1)
                        Spacer(minLength: 8)
                        Text(manager.dictationSummaryLabel)
                            .font(.subheadline)
                            .foregroundColor(manager.dictationUsingCustomEngine ? .indigo : .secondary)
                            .lineLimit(1)
                            .minimumScaleFactor(0.84)
                    }
                }
            }
        }
        .navigationTitle("智能辅助")
        .navigationBarTitleDisplayMode(.inline)
        .task {
            await manager.fetchStatus()
        }
    }

    private var mainEngineFooterText: String {
        if let err = manager.syncError {
            return err
        }
        if settings.isDemoMode {
            return String(localized: "演示模式下仅预览开关状态，配对网关后实时生效。")
        }
        if !manager.isAvailable && manager.prefs.resolvedEngineMode == .builtin {
            return String(localized: "当前 Antigravity 版本不支持原生 GetModelResponse 接口，您可点进上方配置自有 API Key 继续使用全部智能辅助能力。")
        }
        if !manager.isAvailable {
            return String(localized: "请点进上方配置自有 API Key 后使用智能辅助；除非您主动选择 Antigravity 内置通道，否则不会使用内置接口。")
        }
        return String(localized: "在二级页配置自有 API Key；除非主动选择 Antigravity 内置，否则不会默认启用内置通道。")
    }

    private var dictationEngineFooterText: String {
        if settings.isDemoMode {
            return String(localized: "演示模式下仅预览开关状态，配对网关后实时生效。")
        }
        if manager.dictationUsingCustomEngine {
            let display = manager.dictationDisplayName.isEmpty
                ? ((manager.prefs.dictationModel ?? "").isEmpty ? (manager.prefs.dictationBaseUrl ?? String(localized: "自定义 OpenAI 兼容 STT")) : (manager.prefs.dictationModel ?? ""))
                : manager.dictationDisplayName
            return String(localized: "当前语音听写已切换为自定义 STT（\(display)），音频仅发往所配地址，失败时直接报错不回退 Google。")
        }
        if manager.prefs.isCustomDictationMode {
            return String(localized: "当前已选择自定义 STT，但尚未配置 Base URL；点进上方补全接口地址后生效。")
        }
        return String(localized: "默认使用 Antigravity 原生语音听写；也可切换为本地 SenseVoice / Whisper 或任意 OpenAI 兼容 STT 接口。")
    }
}

// MARK: - 一级子页：智能翻译（仅非英语客户端可见，聚合所有翻译开关、翻译通道与日志诊断）

struct SmartTranslationSettingsView: View {
    @State private var manager = AIAssistManager.shared
    @State private var settings = AppSettings.shared
    @State private var showTranslationLogsSheet: Bool = false

    private var devLang: DeviceTitleTargetLanguage { manager.deviceLanguage }

    private var translationSectionHeader: String {
        switch devLang.kind {
        case .simplifiedChinese:
            return "智能翻译"
        case .traditionalChinese:
            return "智慧翻譯"
        case .japanese:
            return "スマート翻訳"
        case .turkish:
            return "Akıllı Çeviri"
        case .vietnamese:
            return "Dịch thông minh"
        case .korean:
            return "스마트 번역"
        case .brazilianPortuguese:
            return "Tradução Inteligente"
        case .russian:
            return "Умный перевод"
        case .spanish:
            return "Traducción inteligente"
        case .german:
            return "Intelligente Übersetzung"
        case .french:
            return "Traduction intelligente"
        case .indonesian:
            return "Terjemahan Cerdas"
        case .thai:
            return "แปลภาษาอัจฉริยะ"
        case .italian:
            return "Traduzione intelligente"
        case .polish:
            return "Inteligentne tłumaczenie"
        case .arabic:
            return "الترجمة الذكية"
        case .ukrainian:
            return "Розумний переклад"
        case .hebrew:
            return "תרגום חכם"
        case .malay:
            return "Terjemahan Pintar"
        default:
            return "Smart Translation"
        }
    }

    private var titleToggleLabel: String {
        switch devLang.kind {
        case .simplifiedChinese:
            return "会话标题翻译"
        case .traditionalChinese:
            return "對話標題翻譯"
        case .japanese:
            return "会話タイトルの翻訳"
        case .turkish:
            return "Sohbet Başlığı Çevirisi"
        case .vietnamese:
            return "Dịch tiêu đề trò chuyện"
        case .korean:
            return "대화 제목 번역"
        case .brazilianPortuguese:
            return "Tradução de Títulos"
        case .russian:
            return "Перевод заголовков"
        case .spanish:
            return "Traducción de títulos"
        case .german:
            return "Titelübersetzung"
        case .french:
            return "Traduction des titres"
        case .indonesian:
            return "Terjemahan Judul Percakapan"
        case .thai:
            return "แปลชื่อการสนทนา"
        case .italian:
            return "Traduzione titoli"
        case .polish:
            return "Tłumaczenie tytułów"
        case .arabic:
            return "ترجمة عناوين المحادثات"
        case .ukrainian:
            return "Переклад заголовків чатів"
        case .hebrew:
            return "תרגום כותרות שיחות"
        case .malay:
            return "Terjemahan Tajuk Sembang"
        default:
            return "Conversation Title Translation"
        }
    }

    private var titleToggleSubtitle: String {
        switch devLang.kind {
        case .simplifiedChinese:
            return "新会话生成英文标题后自动翻译为简体中文并覆盖"
        case .traditionalChinese:
            return "新對話產生英文標題後自動翻譯為繁體中文並覆寫"
        case .japanese:
            return "新しい会話の英語タイトルを日本語に自動翻訳して上書き"
        case .turkish:
            return "Yeni sohbetlerin İngilizce başlıklarını otomatik olarak Türkçeye çevirip günceller"
        case .vietnamese:
            return "Tự động dịch tiêu đề tiếng Anh của trò chuyện mới sang tiếng Việt và cập nhật"
        case .korean:
            return "새 대화의 영어 제목을 한국어로 자동 번역해 덮어써요"
        case .brazilianPortuguese:
            return "Traduz automaticamente títulos em inglês de novas conversas para português do Brasil"
        case .russian:
            return "Автоматически переводит английские заголовки новых чатов на русский язык"
        case .spanish:
            return "Traduce automáticamente al español los títulos en inglés de nuevas conversaciones"
        case .german:
            return "Übersetzt englische Titel neuer Chats automatisch ins Deutsche"
        case .french:
            return "Traduit automatiquement en français les titres anglais des nouveaux chats"
        case .indonesian:
            return "Terjemahkan otomatis judul bahasa Inggris percakapan baru ke bahasa Indonesia"
        case .thai:
            return "แปลชื่อการสนทนาภาษาอังกฤษของแชทใหม่เป็นภาษาไทยอัตโนมัติ"
        case .italian:
            return "Traduce automaticamente in italiano i titoli in inglese delle nuove chat"
        case .polish:
            return "Automatycznie tłumaczy angielskie tytuły nowych rozmów na język polski"
        case .arabic:
            return "ترجمة العناوين الإنجليزية للمحادثات الجديدة تلقائيًا إلى العربية"
        case .ukrainian:
            return "Автоматично перекладає англійські заголовки нових чатів українською"
        case .hebrew:
            return "תרגום אוטומטי של כותרות באנגלית בשיחות חדשות לעברית"
        case .malay:
            return "Terjemah tajuk bahasa Inggeris sembang baharu ke Bahasa Melayu secara automatik"
        default:
            return "Auto-translate new English titles into \(devLang.englishDisplayName)"
        }
    }

    private var chapterToggleLabel: String {
        switch devLang.kind {
        case .simplifiedChinese:
            return "导轨标题翻译"
        case .traditionalChinese:
            return "大綱標題翻譯"
        case .japanese:
            return "アウトライン見出しの翻訳"
        case .turkish:
            return "Anahat Başlık Çevirisi"
        case .vietnamese:
            return "Dịch mục lục chương"
        case .korean:
            return "목차 제목 번역"
        case .brazilianPortuguese:
            return "Tradução do Sumário"
        case .russian:
            return "Перевод разделов"
        case .spanish:
            return "Traducción del índice"
        case .german:
            return "Gliederungsübersetzung"
        case .french:
            return "Traduction du sommaire"
        case .indonesian:
            return "Terjemahan Daftar Isi"
        case .thai:
            return "แปลหัวข้อสารบัญ"
        case .italian:
            return "Traduzione indice capitoli"
        case .polish:
            return "Tłumaczenie spisu treści"
        case .arabic:
            return "ترجمة فهرس الفصول"
        case .ukrainian:
            return "Переклад змісту розділів"
        case .hebrew:
            return "תרגום תוכן הפרקים"
        case .malay:
            return "Terjemahan Bab Rangka"
        default:
            return "Outline Chapter Translation"
        }
    }

    private var chapterToggleSubtitle: String {
        switch devLang.kind {
        case .simplifiedChinese:
            return "打开对话大纲时将英文章节标题翻译为简体中文"
        case .traditionalChinese:
            return "開啟對話大綱時將英文章節標題翻譯為繁體中文"
        case .japanese:
            return "会話アウトラインを開いた時に英語の見出しを日本語に翻訳"
        case .turkish:
            return "Sohbet anahattı açıldığında İngilizce bölüm başlıklarını Türkçeye çevirir"
        case .vietnamese:
            return "Dịch tiêu đề chương tiếng Anh sang tiếng Việt khi mở mục lục trò chuyện"
        case .korean:
            return "대화 목차를 열 때 영어 섹션 제목을 한국어로 번역해요"
        case .brazilianPortuguese:
            return "Traduz os títulos dos capítulos em inglês para português ao abrir o sumário"
        case .russian:
            return "Переводит английские названия разделов на русский при открытии оглавления"
        case .spanish:
            return "Traduce al español los títulos de capítulos en inglés al abrir el índice"
        case .german:
            return "Übersetzt englische Kapitelüberschriften beim Öffnen der Gliederung ins Deutsche"
        case .french:
            return "Traduit en français les titres de chapitres anglais à l'ouverture du sommaire"
        case .indonesian:
            return "Terjemahkan judul bab bahasa Inggris ke bahasa Indonesia saat membuka daftar isi"
        case .thai:
            return "แปลหัวข้อภาษาอังกฤษเป็นภาษาไทยเมื่อเปิดสารบัญการสนทนา"
        case .italian:
            return "Traduce in italiano i titoli dei capitoli in inglese all'apertura dell'indice"
        case .polish:
            return "Tłumaczy angielskie tytuły rozdziałów na polski przy otwarciu spisu treści"
        case .arabic:
            return "ترجمة عناوين الفصول الإنجليزية إلى العربية عند فتح الفهرس"
        case .ukrainian:
            return "Перекладає англійські заголовки розділів українською під час відкриття змісту"
        case .hebrew:
            return "תרגום כותרות פרקים באנגלית לעברית בעת פתיחת תוכן העניינים"
        case .malay:
            return "Terjemah tajuk bab bahasa Inggeris ke Bahasa Melayu semasa membuka rangka"
        default:
            return "Translate English chapter titles into \(devLang.englishDisplayName) when opening the outline"
        }
    }

    private var liveStatusToggleLabel: String {
        switch devLang.kind {
        case .simplifiedChinese:
            return "实时状态翻译"
        case .traditionalChinese:
            return "即時狀態翻譯"
        case .japanese:
            return "リアルタイム状況の翻訳"
        case .turkish:
            return "Canlı Durum Çevirisi"
        case .vietnamese:
            return "Dịch trạng thái trực tiếp"
        case .korean:
            return "실시간 상태 번역"
        case .brazilianPortuguese:
            return "Tradução de Status ao Vivo"
        case .russian:
            return "Перевод статусов"
        case .spanish:
            return "Traducción de estado en vivo"
        case .german:
            return "Live-Status-Übersetzung"
        case .french:
            return "Traduction du statut en direct"
        case .indonesian:
            return "Terjemahan Status Langsung"
        case .thai:
            return "แปลสถานะแบบเรียลไทม์"
        case .italian:
            return "Traduzione stato live"
        case .polish:
            return "Tłumaczenie statusu na żywo"
        case .arabic:
            return "ترجمة الحالة الفورية"
        case .ukrainian:
            return "Переклад живого статусу"
        case .hebrew:
            return "תרגום סטטוס חי"
        case .malay:
            return "Terjemahan Status Langsung"
        default:
            return "Live Status Translation"
        }
    }

    private var liveStatusToggleSubtitle: String {
        switch devLang.kind {
        case .simplifiedChinese:
            return "将执行中的英文状态摘要与步骤清单翻译为简体中文（含灵动岛）"
        case .traditionalChinese:
            return "將執行中的英文狀態摘要與步驟清單翻譯為繁體中文（含動態島）"
        case .japanese:
            return "実行中の英語ステータスとステップ一覧を日本語に翻訳（Dynamic Island 含む）"
        case .turkish:
            return "Çalışan durum özetini ve adım listesini Türkçeye çevirir (Dynamic Island dahil)"
        case .vietnamese:
            return "Dịch tóm tắt trạng thái và danh sách bước đang chạy sang tiếng Việt (gồm Dynamic Island)"
        case .korean:
            return "실행 중인 상태 요약과 단계 목록을 한국어로 번역해요 (Dynamic Island 포함)"
        case .brazilianPortuguese:
            return "Traduz o status ao vivo e a lista de etapas para português (incl. Dynamic Island)"
        case .russian:
            return "Переводит текущий статус и список шагов на русский (включая Dynamic Island)"
        case .spanish:
            return "Traduce al español el estado en vivo y la lista de pasos (incl. Dynamic Island)"
        case .german:
            return "Übersetzt Live-Status und Schrittliste ins Deutsche (inkl. Dynamic Island)"
        case .french:
            return "Traduit en français le statut en direct et la liste d'étapes (Dynamic Island inclus)"
        case .indonesian:
            return "Terjemahkan status langsung dan daftar langkah ke bahasa Indonesia (termasuk Dynamic Island)"
        case .thai:
            return "แปลสรุปสถานะและรายการขั้นตอนที่กำลังทำงานเป็นภาษาไทย (รวม Dynamic Island)"
        case .italian:
            return "Traduce in italiano lo stato live e l'elenco dei passi (incl. Dynamic Island)"
        case .polish:
            return "Tłumaczy bieżący status i listę kroków na polski (w tym Dynamic Island)"
        case .arabic:
            return "ترجمة الحالة الفورية وقائمة الخطوات إلى العربية (بما في ذلك Dynamic Island)"
        case .ukrainian:
            return "Перекладає живий статус і список кроків українською (включно з Dynamic Island)"
        case .hebrew:
            return "תרגום סטטוס העבודה החי ורשימת השלבים לעברית (כולל Dynamic Island)"
        case .malay:
            return "Terjemah status kerja langsung dan senarai langkah ke Bahasa Melayu (termasuk Dynamic Island)"
        default:
            return "Translate live working status and step checklists into \(devLang.englishDisplayName) (incl. Live Activity)"
        }
    }

    private var stepDetailToggleLabel: String {
        switch devLang.kind {
        case .simplifiedChinese:
            return "执行步骤翻译"
        case .traditionalChinese:
            return "執行步驟翻譯"
        case .japanese:
            return "実行ステップの翻訳"
        case .turkish:
            return "Çalışma Adımı Çevirisi"
        case .vietnamese:
            return "Dịch chi tiết bước thực thi"
        case .korean:
            return "실행 단계 번역"
        case .brazilianPortuguese:
            return "Tradução das Etapas"
        case .russian:
            return "Перевод шагов"
        case .spanish:
            return "Traducción de pasos"
        case .german:
            return "Schrittübersetzung"
        case .french:
            return "Traduction des étapes"
        case .indonesian:
            return "Terjemahan Langkah Eksekusi"
        case .thai:
            return "แปลรายละเอียดขั้นตอน"
        case .italian:
            return "Traduzione passi"
        case .polish:
            return "Tłumaczenie kroków"
        case .arabic:
            return "ترجمة خطوات التنفيذ"
        case .ukrainian:
            return "Переклад кроків виконання"
        case .hebrew:
            return "תרגום שלבי ביצוע"
        case .malay:
            return "Terjemahan Langkah Pelaksanaan"
        default:
            return "Execution Step Translation"
        }
    }

    private var stepDetailToggleSubtitle: String {
        switch devLang.kind {
        case .simplifiedChinese:
            return "展开执行步骤与思考过程时将英文内容翻译为简体中文"
        case .traditionalChinese:
            return "展開執行步驟與思考過程時將英文內容翻譯為繁體中文"
        case .japanese:
            return "実行ステップや思考プロセスを展開した時に英語内容を日本語に翻訳"
        case .turkish:
            return "Adımları ve düşünme sürecini genişletirken İngilizce detayları Türkçeye çevirir"
        case .vietnamese:
            return "Dịch chi tiết tiếng Anh sang tiếng Việt khi mở rộng các bước và quá trình suy luận"
        case .korean:
            return "실행 단계와 사고 과정을 펼칠 때 영어 세부 내용을 한국어로 번역해요"
        case .brazilianPortuguese:
            return "Traduz os detalhes em inglês para português ao expandir etapas e pensamentos"
        case .russian:
            return "Переводит английские подробности на русский при раскрытии шагов и рассуждений"
        case .spanish:
            return "Traduce al español los detalles en inglés al expandir pasos y razonamientos"
        case .german:
            return "Übersetzt englische Details beim Aufklappen von Schritten und Gedanken ins Deutsche"
        case .french:
            return "Traduit en français les détails anglais en dépliant les étapes et le raisonnement"
        case .indonesian:
            return "Terjemahkan detail bahasa Inggris ke bahasa Indonesia saat membuka langkah dan penalaran"
        case .thai:
            return "แปลรายละเอียดภาษาอังกฤษเป็นภาษาไทยเมื่อขยายดูขั้นตอนและกระบวนการคิด"
        case .italian:
            return "Traduce in italiano i dettagli in inglese quando espandi passi e ragionamenti"
        case .polish:
            return "Tłumaczy angielskie szczegóły na polski po rozwinięciu kroków i rozumowania"
        case .arabic:
            return "ترجمة التفاصيل الإنجليزية إلى العربية عند توسيع الخطوات والتفكير"
        case .ukrainian:
            return "Перекладає англійські деталі українською під час розгортання кроків і міркувань"
        case .hebrew:
            return "תרגום פרטים באנגלית לעברית בעת הרחבת שלבים ותהליכי חשיבה"
        case .malay:
            return "Terjemah butiran bahasa Inggeris ke Bahasa Melayu apabila mengembangkan langkah dan penaakulan"
        default:
            return "Translate English details into \(devLang.englishDisplayName) when expanding steps and thoughts"
        }
    }

    private var swarmToggleLabel: String {
        switch devLang.kind {
        case .simplifiedChinese:
            return "蜂群界面翻译"
        case .traditionalChinese:
            return "蜂群介面翻譯"
        case .japanese:
            return "スウォーム画面の翻訳"
        case .turkish:
            return "Swarm Arayüzü Çevirisi"
        case .vietnamese:
            return "Dịch bảng Swarm"
        case .korean:
            return "Swarm 보드 번역"
        case .brazilianPortuguese:
            return "Tradução do Painel Swarm"
        case .russian:
            return "Перевод панели Swarm"
        case .spanish:
            return "Traducción del panel Swarm"
        case .german:
            return "Swarm-Board-Übersetzung"
        case .french:
            return "Traduction du tableau Swarm"
        case .indonesian:
            return "Terjemahan Papan Swarm"
        case .thai:
            return "แปลบอร์ด Swarm"
        case .italian:
            return "Traduzione bacheca Swarm"
        case .polish:
            return "Tłumaczenie tablicy Swarm"
        case .arabic:
            return "ترجمة لوحة Swarm"
        case .ukrainian:
            return "Переклад дошки Swarm"
        case .hebrew:
            return "תרגום לוח Swarm"
        case .malay:
            return "Terjemahan Papan Swarm"
        default:
            return "Swarm Board Translation"
        }
    }

    private var swarmToggleSubtitle: String {
        switch devLang.kind {
        case .simplifiedChinese:
            return "打开蜂群看板时将英文标题、目标、工作流主题、状态与协作板消息翻译为简体中文"
        case .traditionalChinese:
            return "開啟蜂群看板時將英文標題、目標、工作流主題、狀態與協作板訊息翻譯為繁體中文"
        case .japanese:
            return "スウォームボードの英語タイトル・目標・スレッド・状況・ボード投稿を日本語に翻訳"
        case .turkish:
            return "Swarm panosundaki İngilizce başlıkları, hedefleri, akışları, durumları ve pano mesajlarını Türkçeye çevirir"
        case .vietnamese:
            return "Dịch tiêu đề, mục tiêu, luồng công việc, trạng thái và tin nhắn bảng Swarm sang tiếng Việt"
        case .korean:
            return "Swarm 보드의 영어 제목, 목표, 스레드, 상태 및 보드 메시지를 한국어로 번역해요"
        case .brazilianPortuguese:
            return "Traduz títulos, metas, fluxos, status e mensagens do painel Swarm para português"
        case .russian:
            return "Переводит заголовки, цели, ветки, статусы и сообщения доски Swarm на русский"
        case .spanish:
            return "Traduce al español títulos, metas, hilos, estados y mensajes del panel Swarm"
        case .german:
            return "Übersetzt Titel, Ziele, Threads, Status und Beiträge des Swarm-Boards ins Deutsche"
        case .french:
            return "Traduit en français les titres, objectifs, fils, statuts et messages du tableau Swarm"
        case .indonesian:
            return "Terjemahkan judul, target, utas, status, dan pesan papan Swarm ke bahasa Indonesia"
        case .thai:
            return "แปลหัวข้อ เป้าหมาย เธรด สถานะ และข้อความในบอร์ด Swarm เป็นภาษาไทย"
        case .italian:
            return "Traduce in italiano titoli, obiettivi, thread, stati e post della bacheca Swarm"
        case .polish:
            return "Tłumaczy tytuły, cele, wątki, statusy i wpisy tablicy Swarm na język polski"
        case .arabic:
            return "ترجمة عناوين Swarm وأهدافها وسلاسلها وحالاتها ومنشورات اللوحة إلى العربية"
        case .ukrainian:
            return "Перекладає заголовки, цілі, гілки, статуси та дописи дошки Swarm українською"
        case .hebrew:
            return "תרגום כותרות, מטרות, שרשורים, סטטוסים ופוסטים בלוח Swarm לעברית"
        case .malay:
            return "Terjemah tajuk, matlamat, bebenang, status dan catatan papan Swarm ke Bahasa Melayu"
        default:
            return "Translate English swarm titles, goals, threads, statuses, and board posts into \(devLang.englishDisplayName)"
        }
    }

    private var voiceSummaryToggleLabel: String {
        switch devLang.kind {
        case .simplifiedChinese:
            return "通话摘要翻译"
        case .traditionalChinese:
            return "通話摘要翻譯"
        case .japanese:
            return "通話要約の翻訳"
        case .turkish:
            return "Arama Özeti Çevirisi"
        case .vietnamese:
            return "Dịch tóm tắt cuộc gọi"
        case .korean:
            return "통화 요약 번역"
        case .brazilianPortuguese:
            return "Tradução do Resumo da Chamada"
        case .russian:
            return "Перевод сводки звонка"
        case .spanish:
            return "Traducción del resumen de llamada"
        case .german:
            return "Anrufzusammenfassung übersetzen"
        case .french:
            return "Traduction du résumé d'appel"
        case .indonesian:
            return "Terjemahan Ringkasan Panggilan"
        case .thai:
            return "แปลสรุปการโทร"
        case .italian:
            return "Traduzione riepilogo chiamata"
        case .polish:
            return "Tłumaczenie podsumowania rozmowy"
        case .arabic:
            return "ترجمة ملخص المكالمة"
        case .ukrainian:
            return "Переклад підсумку дзвінка"
        case .hebrew:
            return "תרגום סיכום שיחה"
        case .malay:
            return "Terjemahan Ringkasan Panggilan"
        default:
            return "Call Summary Translation"
        }
    }

    private var voiceSummaryToggleSubtitle: String {
        switch devLang.kind {
        case .simplifiedChinese:
            return "展开语音通话气泡时将英文通话摘要翻译为简体中文"
        case .traditionalChinese:
            return "展開語音通話氣泡時將英文通話摘要翻譯為繁體中文"
        case .japanese:
            return "音声通話バブルを展開した時に英語の通話要約を日本語に翻訳"
        case .turkish:
            return "Sesli arama balonu genişletildiğinde İngilizce arama özetini Türkçeye çevirir"
        case .vietnamese:
            return "Dịch tóm tắt cuộc gọi thoại tiếng Anh sang tiếng Việt khi mở rộng bong bóng cuộc gọi"
        case .korean:
            return "음성 통화 말풍선을 펼칠 때 영어 통화 요약을 한국어로 번역해요"
        case .brazilianPortuguese:
            return "Traduz o resumo em inglês da chamada de voz para português ao expandir o balão"
        case .russian:
            return "Переводит английскую сводку голосового звонка на русский при раскрытии карточки"
        case .spanish:
            return "Traduce al español el resumen en inglés de la llamada de voz al expandir la burbuja"
        case .german:
            return "Übersetzt die englische Anrufzusammenfassung beim Aufklappen der Sprachblase ins Deutsche"
        case .french:
            return "Traduit en français le résumé anglais de l'appel vocal lors du dépliage de la bulle"
        case .indonesian:
            return "Terjemahkan ringkasan panggilan suara bahasa Inggris ke bahasa Indonesia saat membuka gelembung panggilan"
        case .thai:
            return "แปลสรุปการโทรด้วยเสียงภาษาอังกฤษเป็นภาษาไทยเมื่อกดขยายการ์ดการโทร"
        case .italian:
            return "Traduce in italiano il riepilogo in inglese della chiamata vocale quando espandi la bolla"
        case .polish:
            return "Tłumaczy angielskie podsumowanie rozmowy głosowej na polski po rozwinięciu dymka"
        case .arabic:
            return "ترجمة ملخص المكالمة الصوتية الإنجليزي إلى العربية عند توسيع فقاعة المكالمة"
        case .ukrainian:
            return "Перекладає англійський підсумок голосового дзвінка українською під час розгортання картки"
        case .hebrew:
            return "תרגום סיכום השיחה הקולית באנגלית לעברית בעת הרחבת בועת השיחה"
        case .malay:
            return "Terjemah ringkasan panggilan suara bahasa Inggeris ke Bahasa Melayu apabila mengembangkan gelembung panggilan"
        default:
            return "Translate English voice call summaries into \(devLang.englishDisplayName) when expanding a voice call bubble"
        }
    }

    private var translationSectionFooter: String {
        switch devLang.kind {
        case .simplifiedChinese:
            return "会话标题翻译仅覆盖开启后的新会话，不改动已有会话；其余翻译仅在客户端与灵动岛展示译文，不修改桌面端原始记录。"
        case .traditionalChinese:
            return "對話標題翻譯僅覆寫開啟後的新對話，不改動既有對話；其餘翻譯僅在用戶端與動態島顯示譯文，不修改電腦端原始記錄。"
        case .japanese:
            return "会話タイトル翻訳はオン後の新しい会話のみ上書き同期されます（既存会話は変更しません）。その他の翻訳は表示のみで、元の記録は保持されます。"
        case .turkish:
            return "Başlık çevirisi yalnızca açıldıktan sonraki yeni sohbetleri günceller, mevcut sohbetlere dokunmaz. Diğer çeviriler yalnızca bu cihazda ve Dynamic Island'da gösterilir, masaüstü kayıtlarını değiştirmez."
        case .vietnamese:
            return "Dịch tiêu đề chỉ cập nhật các cuộc trò chuyện mới sau khi bật và không sửa cuộc trò chuyện cũ. Các bản dịch khác chỉ hiển thị trên thiết bị này và Dynamic Island, không thay đổi dữ liệu gốc trên máy tính."
        case .korean:
            return "제목 번역은 활성화 이후 새로 생성되는 대화에만 적용되며 기존 대화는 변경하지 않아요. 나머지 번역은 이 기기와 Dynamic Island 표시용이며 데스크톱 원본 기록을 수정하지 않아요."
        case .brazilianPortuguese:
            return "A tradução de títulos atualiza apenas novas conversas sem alterar as existentes. As demais traduções são apenas para exibição neste dispositivo e na Dynamic Island, preservando os registros do desktop."
        case .russian:
            return "Перевод заголовков применяется только к новым чатам и не меняет существующие. Остальные переводы отображаются только на этом устройстве и в Dynamic Island, не затрагивая записи на компьютере."
        case .spanish:
            return "La traducción de títulos solo actualiza nuevas conversaciones sin modificar las existentes. Las demás traducciones se muestran solo en este dispositivo y en Dynamic Island, sin alterar los registros del escritorio."
        case .german:
            return "Die Titelübersetzung gilt nur für neue Chats und lässt bestehende unverändert. Alle übrigen Übersetzungen erscheinen nur auf diesem Gerät und in der Dynamic Island, ohne Desktop-Daten zu verändern."
        case .french:
            return "La traduction des titres ne met à jour que les nouveaux chats sans modifier les existants. Les autres traductions s'affichent uniquement sur cet appareil et dans Dynamic Island, sans altérer les données du bureau."
        case .indonesian:
            return "Terjemahan judul hanya berlaku untuk percakapan baru tanpa mengubah percakapan lama. Terjemahan lainnya hanya tampil di perangkat ini dan Dynamic Island tanpa mengubah data asli di desktop."
        case .thai:
            return "การแปลชื่อจะใช้เฉพาะแชทใหม่หลังเปิดใช้งานโดยไม่แก้แชทเดิม ส่วนการแปลอื่นๆ ใช้แสดงผลบนอุปกรณ์นี้และ Dynamic Island เท่านั้น ไม่แก้ข้อมูลต้นฉบับบนเดสก์ท็อป"
        case .italian:
            return "La traduzione dei titoli aggiorna solo le nuove chat senza modificare quelle esistenti. Le altre traduzioni sono visibili solo su questo dispositivo e in Dynamic Island, senza alterare i dati desktop."
        case .polish:
            return "Tłumaczenie tytułów dotyczy wyłącznie nowych rozmów i nie zmienia istniejących. Pozostałe tłumaczenia są wyświetlane tylko na tym urządzeniu i w Dynamic Island, bez modyfikacji danych na komputerze."
        case .arabic:
            return "تُطبَّق ترجمة العناوين على المحادثات الجديدة فقط دون تعديل المحادثات الحالية. أما الترجمات الأخرى فتظهر على هذا الجهاز وDynamic Island فقط دون تغيير بيانات سطح المكتب."
        case .ukrainian:
            return "Переклад заголовків застосовується лише до нових чатів і не змінює наявні. Інші переклади відображаються лише на цьому пристрої та в Dynamic Island без зміни даних на комп’ютері."
        case .hebrew:
            return "תרגום הכותרות חל רק על שיחות חדשות מבלי לשנות שיחות קיימות. שאר התרגומים מוצגים רק במכשיר זה וב-Dynamic Island מבלי לשנות את נתוני המחשב."
        case .malay:
            return "Terjemahan tajuk hanya mengemas kini sembang baharu tanpa mengubah sembang sedia ada. Terjemahan lain hanya dipaparkan pada peranti ini dan Dynamic Island tanpa mengubah data desktop."
        default:
            return "Title translation overwrites new conversations going forward without modifying existing ones. Other translations are display-only."
        }
    }

    var body: some View {
        Form {
            // MARK: - 1. 智能翻译开关（统一收拢 6 项翻译开关）
            Section(
                header: Text(translationSectionHeader),
                footer: Text(translationSectionFooter)
            ) {
                Toggle(isOn: Binding(
                    get: { manager.prefs.titleTranslateEnabled },
                    set: { newVal in
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        Task { await manager.setTitleTranslateEnabled(newVal) }
                    }
                )) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(titleToggleLabel)
                        Text(titleToggleSubtitle)
                            .font(.caption)
                            .foregroundColor(.secondary)
                    }
                }
                .disabled(settings.isDemoMode || !manager.isTranslationAvailable)

                Toggle(isOn: Binding(
                    get: { manager.prefs.chapterTitleTranslateEnabled },
                    set: { newVal in
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        Task { await manager.setChapterTitleTranslateEnabled(newVal) }
                    }
                )) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(chapterToggleLabel)
                        Text(chapterToggleSubtitle)
                            .font(.caption)
                            .foregroundColor(.secondary)
                    }
                }
                .disabled(settings.isDemoMode || !manager.isTranslationAvailable)

                Toggle(isOn: Binding(
                    get: { manager.prefs.liveStatusTranslateEnabled },
                    set: { newVal in
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        Task { await manager.setLiveStatusTranslateEnabled(newVal) }
                    }
                )) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(liveStatusToggleLabel)
                        Text(liveStatusToggleSubtitle)
                            .font(.caption)
                            .foregroundColor(.secondary)
                    }
                }
                .disabled(settings.isDemoMode || !manager.isTranslationAvailable)

                Toggle(isOn: Binding(
                    get: { manager.prefs.stepDetailTranslateEnabled },
                    set: { newVal in
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        Task { await manager.setStepDetailTranslateEnabled(newVal) }
                    }
                )) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(stepDetailToggleLabel)
                        Text(stepDetailToggleSubtitle)
                            .font(.caption)
                            .foregroundColor(.secondary)
                    }
                }
                .disabled(settings.isDemoMode || !manager.isTranslationAvailable)

                Toggle(isOn: Binding(
                    get: { manager.prefs.swarmTranslateEnabled },
                    set: { newVal in
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        Task { await manager.setSwarmTranslateEnabled(newVal) }
                    }
                )) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(swarmToggleLabel)
                        Text(swarmToggleSubtitle)
                            .font(.caption)
                            .foregroundColor(.secondary)
                    }
                }
                .disabled(settings.isDemoMode || !manager.isTranslationAvailable)

                Toggle(isOn: Binding(
                    get: { manager.prefs.voiceSummaryTranslateEnabled },
                    set: { newVal in
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        Task { await manager.setVoiceSummaryTranslateEnabled(newVal) }
                    }
                )) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(voiceSummaryToggleLabel)
                        Text(voiceSummaryToggleSubtitle)
                            .font(.caption)
                            .foregroundColor(.secondary)
                    }
                }
                .disabled(settings.isDemoMode || !manager.isTranslationAvailable)
            }

            // MARK: - 2. 翻译推理通道（默认跟随智能辅助主引擎，也可单独覆盖）
            Section(
                header: Text(String(localized: "推理通道")),
                footer: Text(translateEngineFooterText)
            ) {
                NavigationLink {
                    AIAssistEngineSettingsView(target: .translation)
                } label: {
                    HStack(spacing: 8) {
                        Text(String(localized: "翻译推理通道"))
                            .lineLimit(1)
                            .minimumScaleFactor(0.84)
                            .layoutPriority(1)
                        Spacer(minLength: 8)
                        Text(manager.translateEngineSummaryLabel)
                            .font(.subheadline)
                            .foregroundColor((!manager.prefs.translateFollowsPrimary && (manager.translateUsingCustomEngine || manager.activeMachineProviderName != nil)) ? .indigo : .secondary)
                            .lineLimit(1)
                            .minimumScaleFactor(0.84)
                    }
                }
            }

            // MARK: - 3. 翻译日志与触发模块诊断
            Section {
                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    showTranslationLogsSheet = true
                } label: {
                    HStack {
                        Label(String(localized: "翻译日志与触发模块诊断"), systemImage: "doc.text.magnifyingglass")
                            .foregroundColor(.primary)
                        Spacer()
                        if manager.translationLogsTotal > 0 {
                            Text("\(manager.translationLogsTotal)")
                                .font(.caption.monospacedDigit())
                                .foregroundColor(.secondary)
                        }
                        Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                            .font(.caption.weight(.semibold))
                            .foregroundColor(.secondary.opacity(0.6))
                    }
                }
                .disabled(settings.isDemoMode)
            } footer: {
                Text(String(localized: "查看每次翻译的来源端、触发模块、模型通道、耗时、缓存命中与原文译文样本（不含 API Key）。"))
            }
        }
        .navigationTitle(translationSectionHeader)
        .navigationBarTitleDisplayMode(.inline)
        .sheet(isPresented: $showTranslationLogsSheet) {
            AIAssistTranslationLogsSheet()
                .presentationDetents([.medium, .large])
                .presentationDragIndicator(.visible)
        }
        .task {
            await manager.fetchStatus()
            await manager.fetchTranslationLogs(limit: 40)
        }
    }

    private var translateEngineFooterText: String {
        if let err = manager.syncError {
            return err
        }
        if settings.isDemoMode {
            return String(localized: "演示模式下仅预览开关状态，配对网关后实时生效。")
        }
        if manager.prefs.translateFollowsPrimary {
            if manager.isAvailable {
                return String(localized: "当前跟随「智能辅助」主引擎运行，无需重复填写 API Key；也可点进上方单独指定翻译模型。")
            }
            return String(localized: "当前跟随「智能辅助」主引擎，但主引擎尚未配置；请点进上方前往配置主引擎，或直接选择独立翻译通道。")
        }
        if let machineName = manager.activeMachineProviderName {
            let notice = (manager.providerSpec(for: manager.prefs.resolvedTranslateEngineMode)?.notice ?? "")
                .trimmingCharacters(in: .whitespacesAndNewlines)
            return notice.isEmpty ? machineName : "\(machineName) · \(notice)"
        }
        if !manager.isTranslationAvailable && manager.prefs.resolvedTranslateEngineMode == .builtin {
            return String(localized: "当前 Antigravity 版本不支持原生 GetModelResponse 接口，您可点进上方配置自有 API Key 或切回跟随主引擎。")
        }
        if !manager.isTranslationAvailable {
            return String(localized: "当前独立翻译通道尚未配置有效 API Key，请点进上方补全凭据或切换为跟随智能辅助引擎。")
        }
        return String(localized: "当前智能翻译已独立指定推理通道，与「智能辅助」主引擎互不影响。")
    }
}

struct AutoCompactSettingsView: View {
    @State private var manager = AIAssistManager.shared
    @State private var settings = AppSettings.shared
    @State private var forceCustomPreset = false

    private var currentMode: String {
        manager.prefs.normalizedAutoCompactMode
    }

    private var currentPreset: String {
        if forceCustomPreset { return "custom" }
        let pct = manager.prefs.effectiveAutoCompactThresholdPercent
        let tok = manager.prefs.effectiveAutoCompactThresholdTokens
        if pct == 60 && tok == 150000 { return "saver" }
        if pct == 75 && tok == 200000 { return "balanced" }
        if pct == 85 && tok == 350000 { return "long" }
        return "custom"
    }

    var body: some View {
        Form {
            Section(
                header: Text(String(localized: "运行模式")),
                footer: Text(String(localized: "开启后仅对新活跃会话生效；运行中、待审批或有排队消息时自动跳过，并共享「压缩后回灌」的生效范围。"))
            ) {
                Picker(String(localized: "自动压缩上下文"), selection: Binding(
                    get: { currentMode },
                    set: { newVal in
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        Task { await manager.updateAutoCompactPrefs(mode: newVal) }
                    }
                )) {
                    Text(String(localized: "已关闭")).tag("off")
                    Text(String(localized: "仅推送提醒")).tag("notify")
                    Text(String(localized: "自动压缩")).tag("auto")
                }
                .disabled(settings.isDemoMode)
            }

            if currentMode != "off" {
                Section(header: Text(String(localized: "高水位触发"))) {
                    Picker(String(localized: "触发预设"), selection: Binding(
                        get: { currentPreset },
                        set: { newPreset in
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            switch newPreset {
                            case "saver":
                                forceCustomPreset = false
                                Task { await manager.updateAutoCompactPrefs(thresholdPercent: 60, thresholdTokens: 150000) }
                            case "balanced":
                                forceCustomPreset = false
                                Task { await manager.updateAutoCompactPrefs(thresholdPercent: 75, thresholdTokens: 200000) }
                            case "long":
                                forceCustomPreset = false
                                Task { await manager.updateAutoCompactPrefs(thresholdPercent: 85, thresholdTokens: 350000) }
                            default:
                                forceCustomPreset = true
                            }
                        }
                    )) {
                        Text(String(localized: "省额度 (60% / 150K)")).tag("saver")
                        Text(String(localized: "均衡推荐 (75% / 200K)")).tag("balanced")
                        Text(String(localized: "长上下文 (85% / 350K)")).tag("long")
                        Text(String(localized: "自定义")).tag("custom")
                    }
                    .disabled(settings.isDemoMode)

                    if currentPreset == "custom" {
                        Picker(String(localized: "占比上限"), selection: Binding(
                            get: { manager.prefs.effectiveAutoCompactThresholdPercent },
                            set: { newVal in
                                Task { await manager.updateAutoCompactPrefs(thresholdPercent: newVal) }
                            }
                        )) {
                            ForEach([50, 55, 60, 65, 70, 75, 80, 85, 90], id: \.self) { pct in
                                Text("\(pct)%").tag(pct)
                            }
                        }
                        .disabled(settings.isDemoMode)

                        Picker(String(localized: "Token 封顶"), selection: Binding(
                            get: { manager.prefs.effectiveAutoCompactThresholdTokens },
                            set: { newVal in
                                Task { await manager.updateAutoCompactPrefs(thresholdTokens: newVal) }
                            }
                        )) {
                            Text(String(localized: "不限")).tag(Int64(0))
                            ForEach([Int64(120000), 150000, 200000, 300000, 350000, 400000, 500000], id: \.self) { tok in
                                Text("\(tok / 1000)K").tag(tok)
                            }
                        }
                        .disabled(settings.isDemoMode)
                    }

                    Picker(String(localized: "回合后静置等待"), selection: Binding(
                        get: { manager.prefs.effectiveAutoCompactSettleSec },
                        set: { newVal in
                            Task { await manager.updateAutoCompactPrefs(settleSec: newVal) }
                        }
                    )) {
                        Text(String(localized: "60 秒")).tag(60)
                        Text(String(localized: "90 秒（推荐）")).tag(90)
                        Text(String(localized: "180 秒")).tag(180)
                    }
                    .disabled(settings.isDemoMode)
                }

                Section(
                    header: Text(String(localized: "闲置冷缓存预压缩")),
                    footer: Group {
                        if !manager.prefs.postCompactRehydrateEnabled {
                            Text(String(localized: "建议同时开启下方「压缩后自动回灌上下文」，压缩后自动保留目标与关键文件脉络。"))
                        }
                    }
                ) {
                    Toggle(isOn: Binding(
                        get: { manager.prefs.effectiveAutoCompactIdleEnabled },
                        set: { newVal in
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            Task { await manager.updateAutoCompactPrefs(idleEnabled: newVal) }
                        }
                    )) {
                        VStack(alignment: .leading, spacing: 2) {
                            Text(String(localized: "闲置冷缓存预压缩"))
                            Text(String(localized: "高上下文离开超过热缓存窗时预先压缩，省冷缓存重算"))
                                .font(.caption)
                                .foregroundColor(.secondary)
                        }
                    }
                    .disabled(settings.isDemoMode)

                    if manager.prefs.effectiveAutoCompactIdleEnabled {
                        Picker(String(localized: "闲置时长"), selection: Binding(
                            get: { manager.prefs.effectiveAutoCompactIdleMinutes },
                            set: { newVal in
                                Task { await manager.updateAutoCompactPrefs(idleMinutes: newVal) }
                            }
                        )) {
                            Text(String(localized: "10 分钟")).tag(10)
                            Text(String(localized: "15 分钟")).tag(15)
                            Text(String(localized: "30 分钟")).tag(30)
                        }
                        .disabled(settings.isDemoMode)

                        Picker(String(localized: "最低上下文"), selection: Binding(
                            get: { manager.prefs.effectiveAutoCompactIdleMinTokens },
                            set: { newVal in
                                Task { await manager.updateAutoCompactPrefs(idleMinTokens: newVal) }
                            }
                        )) {
                            Text("100K").tag(Int64(100000))
                            Text("120K").tag(Int64(120000))
                            Text("150K").tag(Int64(150000))
                        }
                        .disabled(settings.isDemoMode)
                    }
                }
            }
        }
        .navigationTitle(String(localized: "自动压缩上下文"))
        .navigationBarTitleDisplayMode(.inline)
    }
}

