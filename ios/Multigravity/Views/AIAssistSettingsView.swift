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

                if manager.prefs.postCompactRehydrateEnabled {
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

// MARK: - 二级子页：推理通道与自有 API Key 配置

struct AIAssistEngineSettingsView: View {
    var target: AIAssistChannelTarget = .assist

    @State private var manager = AIAssistManager.shared
    @State private var settings = AppSettings.shared

    @State private var followPrimaryChannel: Bool = false
    @State private var selectedEngineMode: AIAssistEngineMode = .openai
    @State private var draftApiKey: String = ""
    @State private var draftBaseURL: String = ""
    @State private var draftModel: String = ""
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
        activeProviderSpec?.effectiveUsesModel ?? !selectedEngineMode.isTranslationOnly
    }

    private var effectiveAcceptsApiKey: Bool {
        activeProviderSpec?.effectiveAcceptsApiKey ?? !selectedEngineMode.isFreeMachine
    }

    private var effectiveRequiresApiKey: Bool {
        activeProviderSpec?.effectiveRequiresApiKey ?? (effectiveAcceptsApiKey && selectedEngineMode != .deeplx && selectedEngineMode != .libretranslate)
    }

    private var isTranslationOnlySpec: Bool {
        activeProviderSpec?.isTranslationOnly ?? selectedEngineMode.isTranslationOnly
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
        default:
            return spec.name.isEmpty ? spec.id : spec.name
        }
    }

    private func providerMenuTitle(for spec: AIAssistProviderSpec) -> String {
        let base = localizedProviderTitle(for: spec)
        guard spec.isTranslationOnly else { return base }
        let tag = spec.effectiveAcceptsApiKey
            ? String(localized: "机器翻译")
            : String(localized: "免费免密钥")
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
        let combined = [serverNotice, deeplHint].filter { !$0.isEmpty }.joined(separator: " ")
        guard !combined.isEmpty else { return nil }
        return (combined, serverNotice.isEmpty ? .indigo : .orange)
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
                        }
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
                    } label: {
                        HStack(spacing: 4) {
                            Text(selectedProviderTitle)
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .minimumScaleFactor(0.82)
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
                        .lineLimit(1)
                        .minimumScaleFactor(0.82)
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
                        if effectiveAcceptsApiKey {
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
                                    Text(String(localized: "模型 ID"))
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
                    .minimumScaleFactor(0.82)
                    .frame(maxWidth: .infinity)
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
                        .minimumScaleFactor(0.82)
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
        if selectedEngineMode == .deeplx {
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
        if let ph = activeProviderSpec?.keyPlaceholder, !ph.isEmpty {
            return ph
        }
        if !effectiveRequiresApiKey {
            return String(localized: "选填")
        }
        switch selectedEngineMode {
        case .gemini:
            return "AIzaSy..."
        case .openai:
            return "sk-..."
        case .anthropic:
            return "sk-ant-..."
        case .deepl:
            return "xxxx-xxxx:fx"
        case .deeplx, .libretranslate:
            return "token / key"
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
        draftApiKey = ""
    }

    private func selectEngineMode(_ newMode: AIAssistEngineMode) {
        let wasFollowing = followPrimaryChannel
        guard wasFollowing || selectedEngineMode != newMode else { return }
        followPrimaryChannel = false
        selectedEngineMode = newMode
        // 安全红线：切换下拉框仅修改本地草稿，绝不自动 POST 网关，防止跨厂商复用/泄露 Key。
        manager.clearTestFeedback()
        manager.clearRemoteModels()
        draftApiKey = ""
        if newMode == .builtin {
            draftBaseURL = ""
            draftModel = ""
            return
        }
        let newSpec = manager.providerSpec(for: newMode)
        let saved = manager.savedProfile(for: newMode, target: target)
        let savedURL = (saved?.baseUrl ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        let savedModel = (saved?.model ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        let usesBaseURL = newSpec?.effectiveUsesBaseUrl ?? !newMode.isFreeMachine
        let usesModel = newSpec?.effectiveUsesModel ?? !newMode.isTranslationOnly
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
    }

    private func syncDraftFieldsFromManager() {
        if isTranslationTarget {
            followPrimaryChannel = manager.prefs.translateFollowsPrimary
            selectedEngineMode = followPrimaryChannel ? .openai : manager.prefs.resolvedTranslateEngineMode
            let spec = manager.providerSpec(for: selectedEngineMode)
            let saved = manager.savedProfile(for: selectedEngineMode, target: .translation)
            let usesBaseURL = spec?.effectiveUsesBaseUrl ?? !selectedEngineMode.isFreeMachine
            let usesModel = spec?.effectiveUsesModel ?? !selectedEngineMode.isTranslationOnly
            draftBaseURL = usesBaseURL ? (saved?.baseUrl ?? manager.prefs.translateCustomBaseUrl ?? "").trimmingCharacters(in: .whitespacesAndNewlines) : ""
            draftModel = usesModel ? (saved?.model ?? manager.prefs.translateCustomModel ?? "").trimmingCharacters(in: .whitespacesAndNewlines) : ""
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
        let trimmedNewKey = draftApiKey.trimmingCharacters(in: .whitespacesAndNewlines)
        let keyParam: String? = trimmedNewKey.isEmpty ? nil : trimmedNewKey
        Task {
            let saved = await manager.updateCustomEngine(
                target: target,
                followPrimary: isTranslationTarget && followPrimaryChannel,
                mode: selectedEngineMode,
                baseURL: draftBaseURL,
                model: draftModel,
                newApiKey: keyParam,
                testConnection: testAfterSave
            )
            if saved && !trimmedNewKey.isEmpty {
                draftApiKey = ""
            }
        }
    }
}

private struct AIAssistRemoteModelPickerSheet: View {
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

private struct AIAssistTranslationLogsSheet: View {
    @Environment(\.dismiss) private var dismiss
    @State private var manager = AIAssistManager.shared
    @State private var selectedModule: String = ""
    @State private var onlyErrors: Bool = false

    private var sortedModules: [(String, Int)] {
        manager.translationLogsByModule.sorted { lhs, rhs in
            if lhs.value != rhs.value { return lhs.value > rhs.value }
            return lhs.key < rhs.key
        }
    }

    var body: some View {
        NavigationStack {
            List {
                if !sortedModules.isEmpty {
                    Section(header: Text(String(localized: "按触发模块筛选"))) {
                        ScrollView(.horizontal, showsIndicators: false) {
                            HStack(spacing: 6) {
                                moduleChip(label: String(localized: "全部 (\(manager.translationLogsTotal))", locale: AppUILanguage.westernDigitLocale), module: "")
                                ForEach(sortedModules, id: \.0) { mod, cnt in
                                    moduleChip(label: "\(mod) (\(cnt))", module: mod)
                                }
                            }
                            .padding(.vertical, 2)
                        }
                        Toggle(String(localized: "仅看失败记录"), isOn: $onlyErrors)
                            .onChange(of: onlyErrors) { _, _ in
                                reload()
                            }
                    }
                }

                Section(header: Text(String(localized: "最近记录 (\(manager.translationLogs.count))", locale: AppUILanguage.westernDigitLocale))) {
                    if manager.isLoadingTranslationLogs && manager.translationLogs.isEmpty {
                        HStack {
                            Spacer()
                            ProgressView()
                            Spacer()
                        }
                    } else if manager.translationLogs.isEmpty {
                        Text(String(localized: "暂无翻译日志记录"))
                            .foregroundColor(.secondary)
                            .font(.footnote)
                    } else {
                        ForEach(manager.translationLogs) { entry in
                            VStack(alignment: .leading, spacing: 5) {
                                HStack(spacing: 6) {
                                    Text(entry.module)
                                        .font(.system(size: 11, weight: .semibold, design: .monospaced))
                                        .foregroundColor(.indigo)
                                        .padding(.horizontal, 6)
                                        .padding(.vertical, 2)
                                        .background(Color.indigo.opacity(0.14), in: RoundedRectangle(cornerRadius: 5))

                                    Text(entry.client)
                                        .font(.system(size: 10.5, weight: .medium))
                                        .foregroundColor(.secondary)
                                        .padding(.horizontal, 5)
                                        .padding(.vertical, 1.5)
                                        .background(Color(uiColor: .tertiarySystemFill), in: RoundedRectangle(cornerRadius: 4))

                                    if let kind = entry.kind, !kind.isEmpty {
                                        Text(kind)
                                            .font(.system(size: 10.5))
                                            .foregroundColor(.secondary)
                                    }

                                    Spacer()

                                    Text(statusText(entry.status))
                                        .font(.system(size: 10.5, weight: .semibold))
                                        .foregroundColor(statusColor(entry.status))
                                        .padding(.horizontal, 6)
                                        .padding(.vertical, 1.5)
                                        .background(statusColor(entry.status).opacity(0.14), in: RoundedRectangle(cornerRadius: 5))
                                }

                                let providerPart = (entry.provider ?? entry.engineMode ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                                let rawModelPart = (entry.model ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                                let modelPart = providerPart.lowercased() == rawModelPart.lowercased() ? "" : rawModelPart
                                let meta = [
                                    providerPart,
                                    modelPart,
                                    entry.targetLang ?? "",
                                    "\(entry.durationMs)ms",
                                    "\(entry.translated)/\(entry.requested)" + (entry.cacheHits > 0 ? " (\(String(localized: "缓存")) \(entry.cacheHits))" : ""),
                                    shortTime(entry.timestamp)
                                ].filter { !$0.isEmpty }.joined(separator: " · ")

                                Text(meta)
                                    .font(.system(size: 11))
                                    .foregroundColor(.secondary)

                                if let err = entry.error, !err.isEmpty {
                                    Text(err)
                                        .font(.system(size: 11))
                                        .foregroundColor(.red)
                                        .fixedSize(horizontal: false, vertical: true)
                                }

                                if let samples = entry.samples, !samples.isEmpty {
                                    VStack(alignment: .leading, spacing: 3) {
                                        ForEach(Array(samples.enumerated()), id: \.offset) { _, s in
                                            Group {
                                                if let tr = s.translated, !tr.isEmpty {
                                                    Text("\(s.source) → \(tr)")
                                                } else {
                                                    Text(s.source)
                                                }
                                            }
                                            .font(.system(size: 11))
                                            .foregroundColor(.primary.opacity(0.85))
                                            .lineLimit(3)
                                        }
                                    }
                                    .padding(.top, 2)
                                }
                            }
                            .padding(.vertical, 3)
                        }
                    }
                }
            }
            .navigationTitle(String(localized: "翻译日志"))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button(String(localized: "关闭")) { dismiss() }
                }
                ToolbarItemGroup(placement: .topBarTrailing) {
                    Button {
                        reload()
                    } label: {
                        Image(systemName: "arrow.clockwise")
                    }
                    Button(role: .destructive) {
                        Task {
                            await manager.clearTranslationLogs()
                        }
                    } label: {
                        Image(systemName: "trash")
                    }
                }
            }
            .task {
                reload()
            }
        }
    }

    private func moduleChip(label: String, module: String) -> some View {
        Button {
            selectedModule = module
            reload()
        } label: {
            Text(label)
                .font(.system(size: 11.5, weight: selectedModule == module ? .semibold : .regular, design: .monospaced))
                .foregroundColor(selectedModule == module ? .indigo : .secondary)
                .padding(.horizontal, 8)
                .padding(.vertical, 4)
                .background(
                    Capsule().fill(selectedModule == module ? Color.indigo.opacity(0.15) : Color(uiColor: .tertiarySystemFill))
                )
        }
        .buttonStyle(.plain)
    }

    private func reload() {
        Task {
            await manager.fetchTranslationLogs(
                limit: 80,
                module: selectedModule,
                status: onlyErrors ? "error" : ""
            )
        }
    }

    private func statusText(_ st: String) -> String {
        switch st {
        case "ok": return String(localized: "成功")
        case "fallback_ok": return String(localized: "兜底成功")
        case "cache_hit": return String(localized: "命中缓存")
        case "skipped": return String(localized: "已跳过")
        case "error": return String(localized: "失败")
        default: return st
        }
    }

    private func statusColor(_ st: String) -> Color {
        switch st {
        case "ok", "fallback_ok": return .green
        case "cache_hit": return .blue
        case "skipped": return .orange
        case "error": return .red
        default: return .secondary
        }
    }

    private func shortTime(_ iso: String) -> String {
        let fmt = ISO8601DateFormatter()
        if let d = fmt.date(from: iso) {
            let out = DateFormatter()
            out.locale = Locale(identifier: "en_US_POSIX")
            out.dateFormat = "HH:mm:ss"
            return out.string(from: d)
        }
        return iso
    }
}

private struct RehydrateScopeSettingsView: View {
    @State private var manager = AIAssistManager.shared
    @State private var settings = AppSettings.shared
    @State private var projects: [ProjectItem] = []
    @State private var isLoading: Bool = false
    @State private var loadError: String?

    private var currentScope: String { manager.prefs.normalizedRehydrateScope }
    private var selectedPaths: [String] { manager.prefs.rehydrateScopePaths }

    private var orphanSelectedPaths: [String] {
        let known = Set(projects.map(\.path))
        return selectedPaths.filter { !known.contains($0) }
    }

    var body: some View {
        Form {
            Section(
                header: Text(String(localized: "生效范围")),
                footer: Text(String(localized: "过滤规则仅保存在当前主机网关配置中，不会向代码仓库写入 .agents/hooks.json，也不会跨主机广播；Git Worktree 会自动归并匹配其主仓库。"))
            ) {
                Picker(String(localized: "过滤模式"), selection: Binding(
                    get: { currentScope },
                    set: { newScope in
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        Task { await manager.setPostCompactRehydrateScope(newScope, paths: selectedPaths) }
                    }
                )) {
                    Text(String(localized: "全部项目")).tag("all")
                    Text(String(localized: "仅选中项目")).tag("include")
                    Text(String(localized: "排除选中项目")).tag("exclude")
                }
                .pickerStyle(.inline)
                .labelsHidden()
            }

            if let syncErr = manager.syncError, !syncErr.isEmpty {
                Section {
                    Label(syncErr, systemImage: "exclamationmark.triangle")
                        .font(.caption)
                        .foregroundColor(.red)
                }
            }

            if currentScope != "all" {
                Section(
                    header: Text(currentScope == "include" ? String(localized: "允许自动回灌的项目") : String(localized: "跳过自动回灌的项目")),
                    footer: Text(currentScope == "include"
                        ? String(localized: "未勾选任何项目时将暂停所有会话的压缩回灌。")
                        : String(localized: "未勾选任何项目时对所有本地项目生效。"))
                ) {
                    if isLoading && projects.isEmpty {
                        HStack(spacing: 8) {
                            ProgressView()
                            Text(String(localized: "正在加载项目列表…"))
                                .font(.subheadline)
                                .foregroundColor(.secondary)
                        }
                    }

                    if let loadError, !isLoading {
                        VStack(alignment: .leading, spacing: 6) {
                            Text(String(localized: "加载项目列表失败"))
                                .font(.subheadline.weight(.medium))
                                .foregroundColor(.primary)
                            Text(loadError)
                                .font(.caption)
                                .foregroundColor(.secondary)
                            Button(String(localized: "重试加载")) {
                                Task { await loadProjects() }
                            }
                            .font(.caption.weight(.medium))
                        }
                    }

                    if !isLoading && loadError == nil && projects.isEmpty && orphanSelectedPaths.isEmpty {
                        Text(String(localized: "暂无本地工作区项目"))
                            .font(.subheadline)
                            .foregroundColor(.secondary)
                    } else {
                        ForEach(projects) { item in
                            projectToggleRow(title: item.displayName, path: item.path)
                        }
                        ForEach(orphanSelectedPaths, id: \.self) { path in
                            projectToggleRow(title: Self.orphanDisplayTitle(for: path), path: path)
                        }
                    }
                }
            }
        }
        .navigationTitle(String(localized: "回灌生效范围"))
        .navigationBarTitleDisplayMode(.inline)
        .task { await loadProjects() }
    }

    private static func isRemoteHubProject(_ item: ProjectItem) -> Bool {
        if let rawId = item.rawId, rawId.hasPrefix("mgy-node:") {
            return true
        }
        if !item.uri.isEmpty,
           let comps = URLComponents(string: item.uri),
           comps.queryItems?.contains(where: { $0.name == "mgy_node" && !($0.value ?? "").isEmpty }) == true {
            return true
        }
        return item.uri.contains("?mgy_node=") || item.uri.contains("&mgy_node=")
    }

    private static func orphanDisplayTitle(for path: String) -> String {
        let trimmed = path.trimmingCharacters(in: CharacterSet(charactersIn: "/\\"))
        if let last = trimmed.split(whereSeparator: { $0 == "/" || $0 == "\\" }).last, !last.isEmpty {
            return String(last)
        }
        return path
    }

    @ViewBuilder
    private func projectToggleRow(title: String, path: String) -> some View {
        let isSelected = selectedPaths.contains(path)
        Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            var next = selectedPaths
            if let idx = next.firstIndex(of: path) {
                next.remove(at: idx)
            } else {
                next.append(path)
            }
            Task { await manager.setPostCompactRehydrateScope(currentScope, paths: next) }
        } label: {
            HStack(spacing: 10) {
                VStack(alignment: .leading, spacing: 2) {
                    Text(title)
                        .foregroundColor(.primary)
                        .lineLimit(1)
                    Text(path)
                        .font(.caption2.monospaced())
                        .foregroundColor(.secondary)
                        .lineLimit(1)
                        .truncationMode(.middle)
                }
                Spacer(minLength: 8)
                Image(systemName: isSelected ? "checkmark.circle.fill" : "circle")
                    .foregroundColor(isSelected ? .accentColor : .secondary.opacity(0.5))
                    .imageScale(.medium)
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }

    private func loadProjects() async {
        guard let baseURL = settings.serverURL, !settings.isDemoMode else { return }
        isLoading = true
        loadError = nil
        defer { isLoading = false }
        do {
            let fetched = try await APIClient.shared.fetchProjects(baseURL: baseURL)
            var seen = Set<String>()
            projects = fetched.filter { item in
                !item.isCloud
                    && !item.isVirtual
                    && !item.isPureChat
                    && !Self.isRemoteHubProject(item)
                    && !item.path.isEmpty
                    && seen.insert(item.path).inserted
            }
        } catch {
            loadError = error.localizedDescription
        }
    }
}

private struct HookHandlerSummaryDTO: Codable, Hashable {
    let event: String
    let matcher: String?
    let type: String
    let commandPreview: String
    let timeoutSec: Int?
}

private struct HooksGatewayErrorDTO: Decodable {
    let error: String?
}

private struct HookEntrySummaryDTO: Codable, Identifiable, Hashable {
    var id: String { "\(scope)|\(sourceDir ?? "")|\(name)" }
    let name: String
    let scope: String
    let sourceDir: String?
    let pluginName: String?
    let filePath: String
    let enabled: Bool
    let managed: Bool?
    let readOnly: Bool?
    let failMode: String?
    let events: [String]
    let handlers: [HookHandlerSummaryDTO]

    enum CodingKeys: String, CodingKey {
        case name, scope, sourceDir, pluginName, filePath, enabled, managed, readOnly, failMode, events, handlers
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        name = try c.decode(String.self, forKey: .name)
        scope = try c.decode(String.self, forKey: .scope)
        sourceDir = try c.decodeIfPresent(String.self, forKey: .sourceDir)
        pluginName = try c.decodeIfPresent(String.self, forKey: .pluginName)
        filePath = try c.decodeIfPresent(String.self, forKey: .filePath) ?? ""
        enabled = try c.decodeIfPresent(Bool.self, forKey: .enabled) ?? true
        managed = try c.decodeIfPresent(Bool.self, forKey: .managed)
        readOnly = try c.decodeIfPresent(Bool.self, forKey: .readOnly)
        failMode = try c.decodeIfPresent(String.self, forKey: .failMode)
        events = try c.decodeIfPresent([String].self, forKey: .events) ?? []
        handlers = try c.decodeIfPresent([HookHandlerSummaryDTO].self, forKey: .handlers) ?? []
    }
}

private struct HookWarningDTO: Codable, Identifiable, Hashable {
    var id: String { "\(scope)|\(sourceDir ?? "")|\(code)|\(filePath)" }
    let scope: String
    let sourceDir: String?
    let filePath: String
    let code: String
    let message: String
}

private struct HooksListResponseDTO: Codable {
    let globalPath: String?
    let workspacePath: String?
    let hooks: [HookEntrySummaryDTO]
    let warnings: [HookWarningDTO]?

    enum CodingKeys: String, CodingKey {
        case globalPath, workspacePath, hooks, warnings
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        globalPath = try c.decodeIfPresent(String.self, forKey: .globalPath)
        workspacePath = try c.decodeIfPresent(String.self, forKey: .workspacePath)
        hooks = try c.decodeIfPresent([HookEntrySummaryDTO].self, forKey: .hooks) ?? []
        warnings = try c.decodeIfPresent([HookWarningDTO].self, forKey: .warnings)
    }
}

private struct LifecycleHooksViewerView: View {
    @State private var settings = AppSettings.shared
    @State private var projects: [ProjectItem] = []
    @State private var selectedProjectId: String = ""
    @State private var hooks: [HookEntrySummaryDTO] = []
    @State private var warnings: [HookWarningDTO] = []
    @State private var globalPath: String = "~/.gemini/config/hooks.json"
    @State private var expandedIds: Set<String> = []
    @State private var togglingIds: Set<String> = []
    @State private var isLoading: Bool = false
    @State private var errorMessage: String?
    @State private var fetchSeq: Int = 0

    private var selectedProject: ProjectItem? {
        guard !selectedProjectId.isEmpty else { return nil }
        return projects.first(where: { $0.id == selectedProjectId })
    }

    private var globalHooks: [HookEntrySummaryDTO] { hooks.filter { $0.scope == "global" } }
    private var workspaceHooks: [HookEntrySummaryDTO] { hooks.filter { $0.scope == "workspace" } }
    private var pluginHooks: [HookEntrySummaryDTO] { hooks.filter { $0.scope == "plugin" } }

    var body: some View {
        Form {
            Section(
                footer: Text(String(localized: "检查全局、工作区及 Agent Plugins 1.1.0 插件内置 hooks.json（插件钩子仅只读）。自 Antigravity 2.39 起，用户与工作区 PreToolUse 钩子异常默认放行（Fail-Open），凭据参数已自动脱敏。"))
            ) {
                Picker(String(localized: "工作区筛选"), selection: $selectedProjectId) {
                    Text(String(localized: "仅全局")).tag("")
                    ForEach(projects) { item in
                        Text(item.displayName).tag(item.id)
                    }
                }
                .onChange(of: selectedProjectId) { _, _ in
                    Task { await fetchHooks() }
                }
            }

            if let errorMessage {
                Section {
                    Text(errorMessage)
                        .font(.caption)
                        .foregroundColor(.orange)
                }
            }

            if !warnings.isEmpty {
                Section(header: Text(String(localized: "扫描告警"))) {
                    ForEach(warnings) { warn in
                        VStack(alignment: .leading, spacing: 2) {
                            HStack(spacing: 6) {
                                Image(systemName: "exclamationmark.triangle.fill")
                                    .font(.caption2)
                                    .foregroundColor(.orange)
                                Text(warn.sourceDir?.isEmpty == false ? "\(warn.scope) (\(warn.sourceDir!))" : warn.scope)
                                    .font(.caption.weight(.semibold))
                                Text(warn.code)
                                    .font(.caption2.monospaced())
                                    .foregroundColor(.secondary)
                            }
                            Text(warn.message)
                                .font(.caption2)
                                .foregroundColor(.secondary)
                        }
                        .padding(.vertical, 2)
                    }
                }
            }

            Section(
                header: Text(String(localized: "全局 Hooks")),
                footer: Text(globalPath).font(.caption2.monospaced())
            ) {
                if isLoading && hooks.isEmpty {
                    HStack(spacing: 8) {
                        ProgressView()
                        Text(String(localized: "正在加载 Hooks…"))
                            .font(.subheadline)
                            .foregroundColor(.secondary)
                    }
                } else if globalHooks.isEmpty {
                    Text(String(localized: "未配置全局 Hook"))
                        .font(.subheadline)
                        .foregroundColor(.secondary)
                } else {
                    ForEach(globalHooks) { hook in
                        hookRow(hook)
                    }
                }
            }

            if selectedProject != nil {
                Section(header: Text(String(localized: "项目 Hooks"))) {
                    if workspaceHooks.isEmpty {
                        Text(String(localized: "当前项目未发现 .agents/hooks.json"))
                            .font(.subheadline)
                            .foregroundColor(.secondary)
                    } else {
                        ForEach(workspaceHooks) { hook in
                            hookRow(hook)
                        }
                    }
                }
            }

            if !pluginHooks.isEmpty {
                Section(header: Text(String(localized: "插件 Hooks (只读)"))) {
                    ForEach(pluginHooks) { hook in
                        hookRow(hook)
                    }
                }
            }
        }
        .navigationTitle(String(localized: "生命周期 Hooks"))
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                Button {
                    Task {
                        if projects.isEmpty {
                            await loadProjects()
                        }
                        await fetchHooks()
                    }
                } label: {
                    Image(systemName: "arrow.clockwise")
                }
                .disabled(isLoading)
            }
        }
        .task {
            await loadProjects()
            await fetchHooks()
        }
    }

    @ViewBuilder
    private func hookRow(_ hook: HookEntrySummaryDTO) -> some View {
        let isExpanded = expandedIds.contains(hook.id)
        let isBusy = togglingIds.contains(hook.id)
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 8) {
                Button {
                    withAnimation(.easeInOut(duration: 0.16)) {
                        if isExpanded { expandedIds.remove(hook.id) } else { expandedIds.insert(hook.id) }
                    }
                } label: {
                    VStack(alignment: .leading, spacing: 4) {
                        HStack(spacing: 6) {
                            Text(hook.name)
                                .font(.subheadline.weight(.semibold))
                                .foregroundColor(.primary)
                                .lineLimit(1)
                            if hook.managed == true {
                                Text("MGY")
                                    .font(.caption2.weight(.semibold))
                                    .foregroundColor(.indigo)
                                    .padding(.horizontal, 5)
                                    .padding(.vertical, 1)
                                    .background(Capsule().fill(Color.indigo.opacity(0.14)))
                            }
                            if hook.readOnly == true || hook.scope == "plugin" {
                                Text(hook.pluginName?.isEmpty == false ? "\(String(localized: "插件")): \(hook.pluginName!)" : String(localized: "只读"))
                                    .font(.caption2.weight(.semibold))
                                    .foregroundColor(.indigo)
                                    .padding(.horizontal, 5)
                                    .padding(.vertical, 1)
                                    .background(Capsule().fill(Color.indigo.opacity(0.14)))
                            }
                            if hook.failMode == "fail_open" {
                                Text("Fail-Open")
                                    .font(.caption2.weight(.semibold))
                                    .foregroundColor(.teal)
                                    .padding(.horizontal, 5)
                                    .padding(.vertical, 1)
                                    .background(Capsule().fill(Color.teal.opacity(0.14)))
                            }
                            if let src = hook.sourceDir, !src.isEmpty, hook.scope != "plugin" {
                                Text(src)
                                    .font(.caption2.monospaced())
                                    .foregroundColor(.secondary)
                            }
                        }
                        if !hook.events.isEmpty {
                            Text(hook.events.joined(separator: " · "))
                                .font(.caption2)
                                .foregroundColor(.teal)
                                .lineLimit(2)
                        }
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)

                if hook.readOnly == true || hook.scope == "plugin" {
                    Text(hook.enabled ? String(localized: "已启用") : String(localized: "已停用"))
                        .font(.caption)
                        .foregroundColor(.secondary)
                } else {
                    Toggle("", isOn: Binding(
                        get: { hook.enabled },
                        set: { newVal in
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            Task { await toggleHook(hook, enabled: newVal) }
                        }
                    ))
                    .labelsHidden()
                    .disabled(isBusy)
                }
            }

            if isExpanded {
                VStack(alignment: .leading, spacing: 6) {
                    ForEach(Array(hook.handlers.enumerated()), id: \.offset) { _, h in
                        VStack(alignment: .leading, spacing: 2) {
                            HStack(spacing: 6) {
                                Text(h.event)
                                    .font(.caption2.weight(.semibold))
                                    .foregroundColor(.blue)
                                if let matcher = h.matcher, !matcher.isEmpty {
                                    Text("matcher: \(matcher)")
                                        .font(.caption2.monospaced())
                                        .foregroundColor(.secondary)
                                }
                                if let timeout = h.timeoutSec, timeout > 0 {
                                    Text("\(timeout)s")
                                        .font(.caption2.monospaced())
                                        .foregroundColor(.secondary)
                                }
                            }
                            Text(h.commandPreview.isEmpty ? "—" : h.commandPreview)
                                .font(.caption2.monospaced())
                                .foregroundColor(.secondary)
                                .textSelection(.enabled)
                        }
                        .padding(8)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(RoundedRectangle(cornerRadius: 8).fill(Color.secondary.opacity(0.08)))
                    }
                }
            }
        }
        .padding(.vertical, 2)
    }

    private static func serverErrorMessage(from data: Data, statusCode: Int, unsupportedFallback: String?, genericFallback: String?) -> String {
        if let unsupportedFallback, statusCode == 404 || statusCode == 405 || statusCode == 501 {
            return unsupportedFallback
        }
        if let decoded = try? JSONDecoder().decode(HooksGatewayErrorDTO.self, from: data),
           let msg = decoded.error?.trimmingCharacters(in: .whitespacesAndNewlines),
           !msg.isEmpty {
            return msg
        }
        return genericFallback ?? "HTTP \(statusCode)"
    }

    private func loadProjects() async {
        guard let baseURL = settings.serverURL, !settings.isDemoMode else { return }
        if let fetched = try? await APIClient.shared.fetchProjects(baseURL: baseURL) {
            var seen = Set<String>()
            projects = fetched.filter { !$0.isCloud && !$0.isVirtual && !$0.isPureChat && !$0.path.isEmpty && seen.insert($0.id).inserted }
        }
    }

    private func fetchHooks() async {
        guard let baseURL = settings.serverURL, !settings.isDemoMode else { return }
        fetchSeq += 1
        let seq = fetchSeq
        isLoading = true
        errorMessage = nil
        defer {
            if seq == fetchSeq {
                isLoading = false
            }
        }
        var comps = URLComponents(url: baseURL.appendingPathComponent("gateway/hooks"), resolvingAgainstBaseURL: false)
        if let proj = selectedProject {
            var items = [URLQueryItem(name: "workspacePath", value: proj.path)]
            if !proj.uri.isEmpty {
                items.append(URLQueryItem(name: "workspaceUri", value: proj.uri))
            }
            if let rawId = proj.rawId, !rawId.isEmpty {
                items.append(URLQueryItem(name: "projectId", value: rawId))
            }
            comps?.queryItems = items
        }
        guard let url = comps?.url else { return }
        var req = URLRequest(url: url)
        req.httpMethod = "GET"
        req.timeoutInterval = 10
        do {
            let (data, resp) = try await NetworkTransport.shared.send(request: req)
            guard seq == fetchSeq else { return }
            guard let http = resp as? HTTPURLResponse else {
                errorMessage = String(localized: "网关暂不支持 Hooks 查看接口")
                return
            }
            guard (200...299).contains(http.statusCode) else {
                errorMessage = Self.serverErrorMessage(
                    from: data,
                    statusCode: http.statusCode,
                    unsupportedFallback: String(localized: "网关暂不支持 Hooks 查看接口"),
                    genericFallback: nil
                )
                return
            }
            let decoded = try JSONDecoder().decode(HooksListResponseDTO.self, from: data)
            if let gp = decoded.globalPath, !gp.isEmpty { globalPath = gp }
            hooks = decoded.hooks
            warnings = decoded.warnings ?? []
        } catch {
            guard seq == fetchSeq else { return }
            errorMessage = error.localizedDescription
        }
    }

    private func toggleHook(_ hook: HookEntrySummaryDTO, enabled: Bool) async {
        guard let baseURL = settings.serverURL, !settings.isDemoMode else { return }
        togglingIds.insert(hook.id)
        errorMessage = nil
        defer { togglingIds.remove(hook.id) }
        let reqProjectId = selectedProjectId
        let reqSeq = fetchSeq
        var req = URLRequest(url: baseURL.appendingPathComponent("gateway/hooks/toggle"))
        req.httpMethod = "POST"
        req.timeoutInterval = 10
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        var payload: [String: Any] = [
            "scope": hook.scope,
            "name": hook.name,
            "enabled": enabled,
        ]
        if let proj = selectedProject {
            payload["workspacePath"] = proj.path
            if !proj.uri.isEmpty { payload["workspaceUri"] = proj.uri }
            if let rawId = proj.rawId, !rawId.isEmpty { payload["projectId"] = rawId }
        }
        if let src = hook.sourceDir, !src.isEmpty { payload["sourceDir"] = src }
        req.httpBody = try? JSONSerialization.data(withJSONObject: payload)
        do {
            let (data, resp) = try await NetworkTransport.shared.send(request: req)
            guard let http = resp as? HTTPURLResponse else {
                if selectedProjectId == reqProjectId && fetchSeq == reqSeq {
                    errorMessage = String(localized: "切换 Hook 状态失败")
                }
                return
            }
            guard (200...299).contains(http.statusCode) else {
                if selectedProjectId == reqProjectId && fetchSeq == reqSeq {
                    errorMessage = Self.serverErrorMessage(
                        from: data,
                        statusCode: http.statusCode,
                        unsupportedFallback: nil,
                        genericFallback: String(localized: "切换 Hook 状态失败")
                    )
                }
                return
            }
            let decoded = try JSONDecoder().decode(HooksListResponseDTO.self, from: data)
            if selectedProjectId == reqProjectId && fetchSeq == reqSeq {
                if let gp = decoded.globalPath, !gp.isEmpty { globalPath = gp }
                hooks = decoded.hooks
                warnings = decoded.warnings ?? []
            }
            if hook.scope == "global" && hook.name == "mgy-post-compact-rehydrate" {
                await AIAssistManager.shared.fetchStatus()
            }
        } catch {
            if selectedProjectId == reqProjectId && fetchSeq == reqSeq {
                errorMessage = error.localizedDescription
            }
        }
    }
}
