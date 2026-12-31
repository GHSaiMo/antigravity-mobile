import SwiftUI

/// 本地轻量斜杠调用频次记录（作为网关全端历史统计的即时叠加与离线兜底）。
public enum SlashUsageLocalStore {
    private static let key = "mgy_local_slash_usage_v1"

    public static func counts() -> [String: Int] {
        UserDefaults.standard.dictionary(forKey: key) as? [String: Int] ?? [:]
    }

    public static func record(_ name: String) {
        let clean = name.trimmingCharacters(in: .whitespacesAndNewlines)
            .replacingOccurrences(of: "^/+", with: "", options: .regularExpression)
            .lowercased()
        guard !clean.isEmpty else { return }
        var dict = counts()
        dict[clean, default: 0] += 1
        UserDefaults.standard.set(dict, forKey: key)
    }
}

/// 启动台专属 24×24 矢量 SVG 图标目录、调色板与双池常量（与 Android / Web 端对齐；严禁洋红色系）。
enum LaunchpadCatalog {
    // 严禁洋红：全系采用 Indigo / Blue / Teal / Cyan / Amber / Emerald / Coral
    static let tintIndigo = Color.indigo
    static let tintBlue = Color(red: 0.231, green: 0.510, blue: 0.965)     // #3B82F6
    static let tintTeal = Color(red: 0.078, green: 0.722, blue: 0.651)     // #14B8A6
    static let tintCyan = Color(red: 0.024, green: 0.714, blue: 0.831)     // #06B6D4
    static let tintAmber = Color(red: 0.961, green: 0.620, blue: 0.043)    // #F59E0B
    static let tintEmerald = Color(red: 0.133, green: 0.773, blue: 0.369)  // #22C55E
    static let tintCoral = Color(red: 0.937, green: 0.267, blue: 0.267)    // #EF4444

    static func tintColor(_ name: String) -> Color {
        switch name.lowercased() {
        case "indigo": return tintIndigo
        case "blue": return tintBlue
        case "teal": return tintTeal
        case "cyan": return tintCyan
        case "amber", "orange": return tintAmber
        case "emerald", "green": return tintEmerald
        case "coral", "red": return tintCoral
        default: return tintIndigo
        }
    }

    static func workflowTint(_ colorKey: String) -> Color {
        // 与 WorkflowTemplateStyle 原色对齐；严禁洋红，若旧模板保存 "purple" 则映射为靛蓝
        switch colorKey.lowercased() {
        case "green", "emerald": return .green
        case "blue": return .blue
        case "orange", "amber": return .orange
        case "red", "coral": return .red
        case "teal": return .teal
        case "cyan": return tintCyan
        case "indigo", "purple": return .indigo
        default: return .indigo
        }
    }

    static func safeTemplateTint(_ colorKey: String) -> Color {
        workflowTint(colorKey)
    }

    static func safeTintName(_ colorKey: String) -> String {
        switch colorKey.lowercased() {
        case "indigo", "purple": return "indigo"
        case "green", "emerald": return "green"
        case "blue": return "blue"
        case "teal": return "teal"
        case "cyan": return "cyan"
        case "red", "coral": return "red"
        case "orange", "amber": return "orange"
        default: return "indigo"
        }
    }

    static let midChatExcludedSlashes: Set<String> = ["compact", "btw", "schedule", "browser"]

    struct CoreSlashSpec {
        let name: String
        let svgKey: String
        let tintName: String
        let tint: Color
        let titleZh: String
        let titleZhHant: String
        let titleEn: String
        let titleJa: String
        let titleTr: String
        let titleVi: String
        let titleKo: String
        let titlePtBR: String
        let titleRu: String
        let titleEs: String
        let titleDe: String
        let titleFr: String
        let titleId: String
        let titleTh: String
        let titleIt: String
        let titlePl: String
        let titleAr: String
        let titleUk: String
        let titleHe: String
        let titleMs: String
        let subZh: String
        let subZhHant: String
        let subEn: String
        let subJa: String
        let subTr: String
        let subVi: String
        let subKo: String
        let subPtBR: String
        let subRu: String
        let subEs: String
        let subDe: String
        let subFr: String
        let subId: String
        let subTh: String
        let subIt: String
        let subPl: String
        let subAr: String
        let subUk: String
        let subHe: String
        let subMs: String
        let fallbackIcon: String

        var localizedTitle: String {
            switch AppUILanguage.current {
            case .zhHans: return titleZh
            case .zhHant: return titleZhHant
            case .ja: return titleJa
            case .tr: return titleTr
            case .vi: return titleVi
            case .ko: return titleKo
            case .ptBR: return titlePtBR
            case .ru: return titleRu
            case .es: return titleEs
            case .de: return titleDe
            case .fr: return titleFr
            case .id: return titleId
            case .th: return titleTh
            case .it: return titleIt
            case .pl: return titlePl
            case .ar: return titleAr
            case .uk: return titleUk
            case .he: return titleHe
            case .ms: return titleMs
            case .en: return titleEn
            }
        }

        var localizedSubtitle: String {
            switch AppUILanguage.current {
            case .zhHans: return subZh
            case .zhHant: return subZhHant
            case .ja: return subJa
            case .tr: return subTr
            case .vi: return subVi
            case .ko: return subKo
            case .ptBR: return subPtBR
            case .ru: return subRu
            case .es: return subEs
            case .de: return subDe
            case .fr: return subFr
            case .id: return subId
            case .th: return subTh
            case .it: return subIt
            case .pl: return subPl
            case .ar: return subAr
            case .uk: return subUk
            case .he: return subHe
            case .ms: return subMs
            case .en: return subEn
            }
        }

        func matchesSearch(_ q: String) -> Bool {
            q.isEmpty
                || name.contains(q)
                || titleZh.lowercased().contains(q)
                || titleZhHant.lowercased().contains(q)
                || titleEn.lowercased().contains(q)
                || titleJa.lowercased().contains(q)
                || titleTr.lowercased().contains(q)
                || titleVi.lowercased().contains(q)
                || titleKo.lowercased().contains(q)
                || titlePtBR.lowercased().contains(q)
                || titleRu.lowercased().contains(q)
                || titleEs.lowercased().contains(q)
                || titleDe.lowercased().contains(q)
                || titleFr.lowercased().contains(q)
                || titleId.lowercased().contains(q)
                || titleTh.lowercased().contains(q)
                || titleIt.lowercased().contains(q)
                || titlePl.lowercased().contains(q)
                || titleAr.lowercased().contains(q)
                || titleUk.lowercased().contains(q)
                || titleHe.lowercased().contains(q)
                || titleMs.lowercased().contains(q)
                || subZh.lowercased().contains(q)
                || subZhHant.lowercased().contains(q)
                || subEn.lowercased().contains(q)
                || subJa.lowercased().contains(q)
                || subTr.lowercased().contains(q)
                || subVi.lowercased().contains(q)
                || subKo.lowercased().contains(q)
                || subPtBR.lowercased().contains(q)
                || subRu.lowercased().contains(q)
                || subEs.lowercased().contains(q)
                || subDe.lowercased().contains(q)
                || subFr.lowercased().contains(q)
                || subId.lowercased().contains(q)
                || subTh.lowercased().contains(q)
                || subIt.lowercased().contains(q)
                || subPl.lowercased().contains(q)
                || subAr.lowercased().contains(q)
                || subUk.lowercased().contains(q)
                || subHe.lowercased().contains(q)
                || subMs.lowercased().contains(q)
        }
    }

    struct PromptSpec {
        let id: String
        let svgKey: String
        let tintName: String
        let tint: Color
        let titleZh: String
        let titleZhHant: String
        let titleEn: String
        let titleJa: String
        let titleTr: String
        let titleVi: String
        let titleKo: String
        let titlePtBR: String
        let titleRu: String
        let titleEs: String
        let titleDe: String
        let titleFr: String
        let titleId: String
        let titleTh: String
        let titleIt: String
        let titlePl: String
        let titleAr: String
        let titleUk: String
        let titleHe: String
        let titleMs: String
        let subZh: String
        let subZhHant: String
        let subEn: String
        let subJa: String
        let subTr: String
        let subVi: String
        let subKo: String
        let subPtBR: String
        let subRu: String
        let subEs: String
        let subDe: String
        let subFr: String
        let subId: String
        let subTh: String
        let subIt: String
        let subPl: String
        let subAr: String
        let subUk: String
        let subHe: String
        let subMs: String
        let promptZh: String
        let promptZhHant: String
        let promptEn: String
        let promptJa: String
        let promptTr: String
        let promptVi: String
        let promptKo: String
        let promptPtBR: String
        let promptRu: String
        let promptEs: String
        let promptDe: String
        let promptFr: String
        let promptId: String
        let promptTh: String
        let promptIt: String
        let promptPl: String
        let promptAr: String
        let promptUk: String
        let promptHe: String
        let promptMs: String
        let requiresDirtyFiles: Bool

        var localizedTitle: String {
            switch AppUILanguage.current {
            case .zhHans: return titleZh
            case .zhHant: return titleZhHant
            case .ja: return titleJa
            case .tr: return titleTr
            case .vi: return titleVi
            case .ko: return titleKo
            case .ptBR: return titlePtBR
            case .ru: return titleRu
            case .es: return titleEs
            case .de: return titleDe
            case .fr: return titleFr
            case .id: return titleId
            case .th: return titleTh
            case .it: return titleIt
            case .pl: return titlePl
            case .ar: return titleAr
            case .uk: return titleUk
            case .he: return titleHe
            case .ms: return titleMs
            case .en: return titleEn
            }
        }

        var localizedSubtitle: String {
            switch AppUILanguage.current {
            case .zhHans: return subZh
            case .zhHant: return subZhHant
            case .ja: return subJa
            case .tr: return subTr
            case .vi: return subVi
            case .ko: return subKo
            case .ptBR: return subPtBR
            case .ru: return subRu
            case .es: return subEs
            case .de: return subDe
            case .fr: return subFr
            case .id: return subId
            case .th: return subTh
            case .it: return subIt
            case .pl: return subPl
            case .ar: return subAr
            case .uk: return subUk
            case .he: return subHe
            case .ms: return subMs
            case .en: return subEn
            }
        }

        var localizedPrompt: String {
            switch AppUILanguage.current {
            case .zhHans: return promptZh
            case .zhHant: return promptZhHant
            case .ja: return promptJa
            case .tr: return promptTr
            case .vi: return promptVi
            case .ko: return promptKo
            case .ptBR: return promptPtBR
            case .ru: return promptRu
            case .es: return promptEs
            case .de: return promptDe
            case .fr: return promptFr
            case .id: return promptId
            case .th: return promptTh
            case .it: return promptIt
            case .pl: return promptPl
            case .ar: return promptAr
            case .uk: return promptUk
            case .he: return promptHe
            case .ms: return promptMs
            case .en: return promptEn
            }
        }

        func matchesSearch(_ q: String) -> Bool {
            q.isEmpty
                || titleZh.lowercased().contains(q)
                || titleZhHant.lowercased().contains(q)
                || titleEn.lowercased().contains(q)
                || titleJa.lowercased().contains(q)
                || titleTr.lowercased().contains(q)
                || titleVi.lowercased().contains(q)
                || titleKo.lowercased().contains(q)
                || titlePtBR.lowercased().contains(q)
                || titleRu.lowercased().contains(q)
                || titleEs.lowercased().contains(q)
                || titleDe.lowercased().contains(q)
                || titleFr.lowercased().contains(q)
                || titleId.lowercased().contains(q)
                || titleTh.lowercased().contains(q)
                || titleIt.lowercased().contains(q)
                || titlePl.lowercased().contains(q)
                || titleAr.lowercased().contains(q)
                || titleUk.lowercased().contains(q)
                || titleHe.lowercased().contains(q)
                || titleMs.lowercased().contains(q)
                || subZh.lowercased().contains(q)
                || subZhHant.lowercased().contains(q)
                || subEn.lowercased().contains(q)
                || subJa.lowercased().contains(q)
                || subTr.lowercased().contains(q)
                || subVi.lowercased().contains(q)
                || subKo.lowercased().contains(q)
                || subPtBR.lowercased().contains(q)
                || subRu.lowercased().contains(q)
                || subEs.lowercased().contains(q)
                || subDe.lowercased().contains(q)
                || subFr.lowercased().contains(q)
                || subId.lowercased().contains(q)
                || subTh.lowercased().contains(q)
                || subIt.lowercased().contains(q)
                || subPl.lowercased().contains(q)
                || subAr.lowercased().contains(q)
                || subUk.lowercased().contains(q)
                || subHe.lowercased().contains(q)
                || subMs.lowercased().contains(q)
        }
    }

    static func bidiSafeDisplayTitle(_ raw: String) -> String {
        guard AppUILanguage.current.isRTL, raw.hasPrefix("/") else { return raw }
        if let spaceIdx = raw.firstIndex(of: " ") {
            let cmd = raw[..<spaceIdx]
            let rest = raw[spaceIdx...]
            return "\u{2066}\(cmd)\u{2069}\(rest)"
        }
        return "\u{2066}\(raw)\u{2069}"
    }

    static let coreSlashPool: [CoreSlashSpec] = [
        CoreSlashSpec(
            name: "plan", svgKey: "slash_plan", tintName: "blue", tint: tintBlue,
            titleZh: "/plan 方案规划", titleZhHant: "/plan 方案規劃", titleEn: "/plan Architect", titleJa: "/plan 実装計画", titleTr: "/plan Planla",
            titleVi: "/plan Lập kế hoạch", titleKo: "/plan 구현 계획", titlePtBR: "/plan Planejar",
            titleRu: "/plan План", titleEs: "/plan Planificar", titleDe: "/plan Planen",
            titleFr: "/plan Planifier", titleId: "/plan Rencana", titleTh: "/plan วางแผน",
            titleIt: "/plan Pianifica", titlePl: "/plan Planuj", titleAr: "/plan خطّط", titleUk: "/plan План", titleHe: "/plan תכנון", titleMs: "/plan Rancang",
            subZh: "先出步骤与风险，确认再动手", subZhHant: "先列步驟與風險，確認再動手", subEn: "Align steps & risks before editing", subJa: "手順とリスクを固めてから着手", subTr: "Kodlamadan önce adım ve riskleri netleştir",
            subVi: "Thống nhất bước và rủi ro trước khi sửa", subKo: "수정 전 단계와 리스크를 먼저 정리", subPtBR: "Alinhe etapas e riscos antes de editar",
            subRu: "Согласуйте шаги и риски до правки", subEs: "Alinea pasos y riesgos antes de editar", subDe: "Schritte & Risiken vorab klären",
            subFr: "Aligner étapes et risques avant d'éditer", subId: "Selaraskan langkah & risiko sebelum ubah", subTh: "วางขั้นตอนและความเสี่ยงก่อนลงมือแก้",
            subIt: "Allinea passi e rischi prima di modificare", subPl: "Uzgodnij kroki i ryzyka przed zmianami", subAr: "وافق على الخطوات والمخاطر قبل التعديل", subUk: "Узгодьте кроки й ризики перед змінами", subHe: "יישור שלבים וסיכונים לפני עריכה", subMs: "Selaraskan langkah & risiko sebelum menyunting",
            fallbackIcon: "ballot"
        ),
        CoreSlashSpec(
            name: "grill-me", svgKey: "slash_grill", tintName: "indigo", tint: tintIndigo,
            titleZh: "/grill-me 追问对齐", titleZhHant: "/grill-me 追問對齊", titleEn: "/grill-me Clarify", titleJa: "/grill-me 深掘り", titleTr: "/grill-me Netleştir",
            titleVi: "/grill-me Hỏi làm rõ", titleKo: "/grill-me 심층 질문", titlePtBR: "/grill-me Aprofundar",
            titleRu: "/grill-me Уточнить", titleEs: "/grill-me Aclarar", titleDe: "/grill-me Klären",
            titleFr: "/grill-me Clarifier", titleId: "/grill-me Klarifikasi", titleTh: "/grill-me ซักถาม",
            titleIt: "/grill-me Chiarisci", titlePl: "/grill-me Doprecyzuj", titleAr: "/grill-me توضيح", titleUk: "/grill-me Уточнити", titleHe: "/grill-me בירור", titleMs: "/grill-me Jelaskan",
            subZh: "逐轮反向提问，拆清模糊想法", subZhHant: "逐輪反向提問，釐清模糊想法", subEn: "Interactive Q&A to sharpen ideas", subJa: "逆質問で曖昧な要件を明確化", subTr: "Etkileşimli soru-cevapla fikirleri netleştir",
            subVi: "Hỏi đáp nhiều vòng để làm rõ ý tưởng", subKo: "질의응답으로 모호한 아이디어를 구체화", subPtBR: "Perguntas interativas para refinar ideias",
            subRu: "Вопросы и ответы для уточнения идеи", subEs: "Preguntas interactivas para afinar ideas", subDe: "Gezielte Rückfragen zur Schärfung",
            subFr: "Questions ciblées pour affiner vos idées", subId: "Tanya jawab interaktif untuk pertajam ide", subTh: "ถามตอบทีละขั้นให้ไอเดียชัดเจน",
            subIt: "Domande mirate per chiarire le idee", subPl: "Interaktywne pytania do dopracowania pomysłu", subAr: "أسئلة تفاعلية لتوضيح الأفكار", subUk: "Інтерактивні запитання для уточнення ідей", subHe: "שאלות ממוקדות לחידוד רעיונות", subMs: "Soal jawab interaktif untuk menajamkan idea",
            fallbackIcon: "forum"
        ),
        CoreSlashSpec(
            name: "boost", svgKey: "slash_boost", tintName: "amber", tint: tintAmber,
            titleZh: "/boost 深度攻坚", titleZhHant: "/boost 深度攻堅", titleEn: "/boost Deep", titleJa: "/boost 徹底推論", titleTr: "/boost Derin",
            titleVi: "/boost Chuyên sâu", titleKo: "/boost 심층 추론", titlePtBR: "/boost Profundo",
            titleRu: "/boost Глубоко", titleEs: "/boost Profundo", titleDe: "/boost Tief",
            titleFr: "/boost Approfondi", titleId: "/boost Mendalam", titleTh: "/boost เจาะลึก",
            titleIt: "/boost Profondo", titlePl: "/boost Głęboko", titleAr: "/boost تعمّق", titleUk: "/boost Глибоко", titleHe: "/boost עומק", titleMs: "/boost Mendalam",
            subZh: "多视角深度推理与严格验证", subZhHant: "多視角深度推理與嚴格驗證", subEn: "Deep multi-angle reasoning & checks", subJa: "多角的な深い推論と厳格検証", subTr: "Çok açılı derin akıl yürütme ve doğrulama",
            subVi: "Suy luận đa góc nhìn và kiểm chứng kỹ", subKo: "다각도 심층 추론과 엄격한 검증", subPtBR: "Raciocínio profundo e verificação rigorosa",
            subRu: "Глубокий анализ и строгая проверка", subEs: "Razonamiento profundo y validación", subDe: "Tiefes Durchdenken & strenge Prüfung",
            subFr: "Raisonnement multi-angles et vérifications", subId: "Penalaran mendalam & verifikasi ketat", subTh: "คิดวิเคราะห์หลายมุมมองและตรวจสอบเข้มงวด",
            subIt: "Ragionamento profondo e controlli rigorosi", subPl: "Głęboka analiza i rygorystyczna weryfikacja", subAr: "تفكير معمّق متعدد الزوايا وفحص صارم", subUk: "Глибокий аналіз і ретельна перевірка", subHe: "חשיבה מעמיקה רב-זוויתית ובדיקות קפדניות", subMs: "Penaakulan pelbagai sudut & semakan ketat",
            fallbackIcon: "bolt"
        ),
        CoreSlashSpec(
            name: "goal", svgKey: "slash_goal", tintName: "emerald", tint: tintEmerald,
            titleZh: "/goal 自律闭环", titleZhHant: "/goal 自律閉環", titleEn: "/goal Auto", titleJa: "/goal 自律達成", titleTr: "/goal Otonom",
            titleVi: "/goal Tự chủ", titleKo: "/goal 자율 달성", titlePtBR: "/goal Autônomo",
            titleRu: "/goal Авто", titleEs: "/goal Autónomo", titleDe: "/goal Auto",
            titleFr: "/goal Autonome", titleId: "/goal Otonom", titleTh: "/goal อัตโนมัติ",
            titleIt: "/goal Autonomo", titlePl: "/goal Auto", titleAr: "/goal ذاتي", titleUk: "/goal Авто", titleHe: "/goal אוטונומי", titleMs: "/goal Autonomi",
            subZh: "持续迭代自检，达标才收工", subZhHant: "持續迭代自檢，達標才收工", subEn: "Iterate & self-verify until done", subJa: "目標達成まで自律検証を継続", subTr: "Hedefe ulaşana dek yinele ve kendi doğrula",
            subVi: "Lặp lại và tự kiểm tra đến khi đạt mục tiêu", subKo: "목표 달성까지 반복하고 스스로 검증", subPtBR: "Itere e valide até atingir o objetivo",
            subRu: "Итерации и самопроверка до цели", subEs: "Itera y verifica hasta lograrlo", subDe: "Iterieren & selbst prüfen bis fertig",
            subFr: "Itérer et vérifier jusqu'au résultat", subId: "Iterasi & verifikasi mandiri sampai tuntas", subTh: "ทำซ้ำและตรวจเองจนบรรลุเป้าหมาย",
            subIt: "Itera e verifica finché è completo", subPl: "Iteruj i weryfikuj aż do celu", subAr: "تكرار وتحقق ذاتي حتى الإنجاز", subUk: "Ітерації та самоперевірка до мети", subHe: "איטרציות ואימות עצמי עד להשלמה", subMs: "Ulang & sahkan sendiri hingga selesai",
            fallbackIcon: "timer"
        ),
        CoreSlashSpec(
            name: "teamwork", svgKey: "slash_teamwork", tintName: "cyan", tint: tintCyan,
            titleZh: "/teamwork 团队协作", titleZhHant: "/teamwork 團隊協作", titleEn: "/teamwork Team", titleJa: "/teamwork 連携", titleTr: "/teamwork Ekip",
            titleVi: "/teamwork Phối hợp", titleKo: "/teamwork 팀 협업", titlePtBR: "/teamwork Equipe",
            titleRu: "/teamwork Команда", titleEs: "/teamwork Equipo", titleDe: "/teamwork Team",
            titleFr: "/teamwork Équipe", titleId: "/teamwork Tim", titleTh: "/teamwork ทีม",
            titleIt: "/teamwork Team", titlePl: "/teamwork Zespół", titleAr: "/teamwork فريق", titleUk: "/teamwork Команда", titleHe: "/teamwork צוות", titleMs: "/teamwork Pasukan",
            subZh: "多角色子 Agent 分工推进大任务", subZhHant: "多角色子 Agent 分工推進大任務", subEn: "Coordinate specialist subagents", subJa: "複数エージェントで分担推進", subTr: "Uzman Subagent'ları koordine et",
            subVi: "Phối hợp nhiều Subagent chuyên trách", subKo: "전문화된 서브에이전트로 분업 추진", subPtBR: "Coordene subagentes especialistas",
            subRu: "Координация профильных субагентов", subEs: "Coordina subagentes especialistas", subDe: "Spezialisierte Subagenten koordinieren",
            subFr: "Coordonner des sous-agents spécialisés", subId: "Koordinasikan subagent spesialis", subTh: "แบ่งงานให้ Subagent เฉพาะทางช่วยทำ",
            subIt: "Coordina subagent specializzati", subPl: "Koordynuj wyspecjalizowanych subagentów", subAr: "تنسيق الوكلاء الفرعيين المتخصصين", subUk: "Координація профільних субагентів", subHe: "תיאום תת-סוכנים מומחים", subMs: "Selaraskan subejen pakar",
            fallbackIcon: "graph_2"
        ),
        CoreSlashSpec(
            name: "swarm", svgKey: "slash_swarm", tintName: "amber", tint: tintAmber,
            titleZh: "/swarm 蜂群并发", titleZhHant: "/swarm 蜂群並行", titleEn: "/swarm Multi", titleJa: "/swarm 並列群", titleTr: "/swarm Çoklu",
            titleVi: "/swarm Song song", titleKo: "/swarm 병렬 협업", titlePtBR: "/swarm Enxame",
            titleRu: "/swarm Swarm", titleEs: "/swarm Enjambre", titleDe: "/swarm Schwarm",
            titleFr: "/swarm Swarm", titleId: "/swarm Swarm", titleTh: "/swarm Swarm",
            titleIt: "/swarm Swarm", titlePl: "/swarm Swarm", titleAr: "/swarm Swarm", titleUk: "/swarm Swarm", titleHe: "/swarm Swarm", titleMs: "/swarm Swarm",
            subZh: "共享消息板多 Agent 协同攻坚", subZhHant: "共享訊息板多 Agent 協同攻堅", subEn: "Shared board for parallel workers", subJa: "共有ボードで並列エージェント実行", subTr: "Ortak panoda paralel Agent iş birliği",
            subVi: "Bảng chung cho nhiều Agent làm song song", subKo: "공유 보드에서 병렬 에이전트 협업", subPtBR: "Painel compartilhado com agentes paralelos",
            subRu: "Общая доска для параллельных агентов", subEs: "Tablero compartido de agentes paralelos", subDe: "Gemeinsames Board für parallele Agenten",
            subFr: "Tableau partagé d'agents en parallèle", subId: "Papan bersama untuk agent paralel", subTh: "บอร์ดร่วมสำหรับหลายเอเจนต์ทำงานขนาน",
            subIt: "Bacheca condivisa per agenti paralleli", subPl: "Wspólna tablica dla równoległych agentów", subAr: "لوحة مشتركة لوكلاء يعملون بالتوازي", subUk: "Спільна дошка для паралельних агентів", subHe: "לוח משותף לעבודה מקבילית של סוכנים", subMs: "Papan bersama untuk ejen selari",
            fallbackIcon: "swarm_bee"
        ),
        CoreSlashSpec(
            name: "workflow", svgKey: "slash_workflow", tintName: "teal", tint: tintTeal,
            titleZh: "/workflow 编排流程", titleZhHant: "/workflow 編排流程", titleEn: "/workflow Flow", titleJa: "/workflow 編成", titleTr: "/workflow Akış",
            titleVi: "/workflow Quy trình", titleKo: "/workflow 워크플로", titlePtBR: "/workflow Fluxo",
            titleRu: "/workflow Поток", titleEs: "/workflow Flujo", titleDe: "/workflow Flow",
            titleFr: "/workflow Flux", titleId: "/workflow Alur", titleTh: "/workflow โฟลว์",
            titleIt: "/workflow Flusso", titlePl: "/workflow Przepływ", titleAr: "/workflow سير العمل", titleUk: "/workflow Потік", titleHe: "/workflow זרימה", titleMs: "/workflow Aliran",
            subZh: "并行或流水线批量执行多阶段任务", subZhHant: "並行或管線批次執行多階段任務", subEn: "Orchestrate staged agent pipelines", subJa: "多段階ワークフローを一括編成", subTr: "Aşamalı Agent akışlarını orkestre et",
            subVi: "Điều phối luồng nhiều giai đoạn song song", subKo: "다단계 에이전트 파이프라인 일괄 조율", subPtBR: "Orquestre pipelines de agentes em etapas",
            subRu: "Оркестрация поэтапных пайплайнов", subEs: "Orquesta pipelines por etapas", subDe: "Mehrstufige Agent-Pipelines steuern",
            subFr: "Orchestrer des pipelines multi-étapes", subId: "Orkestrasi pipeline agent bertahap", subTh: "จัดลำดับไปป์ไลน์หลายขั้นตอนพร้อมกัน",
            subIt: "Orchestra pipeline multi-fase di agenti", subPl: "Orkiestruj wieloetapowe potoki agentów", subAr: "تنسيق مسارات الوكلاء متعددة المراحل", subUk: "Оркестрація поетапних пайплайнів", subHe: "תזמור צינורות סוכנים רב-שלביים", subMs: "Orkestrasi talian ejen berperingkat",
            fallbackIcon: "graph_2"
        ),
        CoreSlashSpec(
            name: "learn", svgKey: "slash_learn", tintName: "amber", tint: tintAmber,
            titleZh: "/learn 沉淀经验", titleZhHant: "/learn 沉澱經驗", titleEn: "/learn Learn", titleJa: "/learn 知見定着", titleTr: "/learn Öğren",
            titleVi: "/learn Lưu kinh nghiệm", titleKo: "/learn 경험 저장", titlePtBR: "/learn Aprender",
            titleRu: "/learn Опыт", titleEs: "/learn Aprender", titleDe: "/learn Lernen",
            titleFr: "/learn Mémoriser", titleId: "/learn Pelajari", titleTh: "/learn จดจำ",
            titleIt: "/learn Impara", titlePl: "/learn Zapamiętaj", titleAr: "/learn احفظ", titleUk: "/learn Запам’ятати", titleHe: "/learn למידה", titleMs: "/learn Pelajari",
            subZh: "将踩坑与规范固化，后续自动生效", subZhHant: "將踩坑與規範固化，後續自動生效", subEn: "Save lessons & rules for future chats", subJa: "学びやルールを今後の会話に定着", subTr: "Kural ve dersleri sonraki sohbetlere kaydet",
            subVi: "Lưu quy tắc và bài học cho các phiên sau", subKo: "교훈과 규칙을 저장해 다음 대화에 반영", subPtBR: "Salve lições e regras para futuras conversas",
            subRu: "Сохранить уроки и правила на будущее", subEs: "Guarda reglas y lecciones futuras", subDe: "Erkenntnisse & Regeln dauerhaft sichern",
            subFr: "Retenir règles et leçons pour la suite", subId: "Simpan pelajaran & aturan untuk nanti", subTh: "บันทึกบทเรียนและกติกาไว้ใช้ครั้งถัดไป",
            subIt: "Salva regole e lezioni per chat future", subPl: "Zapisz wnioski i reguły na przyszłość", subAr: "حفظ الدروس والقواعد للمحادثات القادمة", subUk: "Зберегти уроки й правила на майбутнє", subHe: "שמירת לקחים וכללים לשיחות הבאות", subMs: "Simpan pengajaran & peraturan untuk masa depan",
            fallbackIcon: "lightbulb_2"
        ),
        CoreSlashSpec(
            name: "automation", svgKey: "slash_automation", tintName: "blue", tint: tintBlue,
            titleZh: "/automation 定时任务", titleZhHant: "/automation 排程任務", titleEn: "/automation", titleJa: "/automation 定期", titleTr: "/automation Otomasyon",
            titleVi: "/automation Tự động", titleKo: "/automation 자동화", titlePtBR: "/automation Automação",
            titleRu: "/automation Расписание", titleEs: "/automation Auto", titleDe: "/automation Zeitplan",
            titleFr: "/automation Auto", titleId: "/automation Jadwal", titleTh: "/automation ตั้งเวลา",
            titleIt: "/automation Auto", titlePl: "/automation Harmonogram", titleAr: "/automation أتمتة", titleUk: "/automation Розклад", titleHe: "/automation אוטומציה", titleMs: "/automation Jadual",
            subZh: "创建周期巡检或定时提醒任务", subZhHant: "建立週期巡檢或定時提醒任務", subEn: "Create recurring background schedules", subJa: "定期巡回やリマインドを自動化", subTr: "Yinelenen arka plan görevleri planla",
            subVi: "Tạo tác vụ định kỳ hoặc lời nhắc tự động", subKo: "주기적 점검 및 예약 백그라운드 작업 생성", subPtBR: "Crie agendamentos recorrentes em segundo plano",
            subRu: "Настроить регулярные фоновые задачи", subEs: "Crea tareas programadas en segundo plano", subDe: "Wiederkehrende Hintergrundjobs planen",
            subFr: "Planifier des tâches de fond récurrentes", subId: "Buat jadwal latar belakang berulang", subTh: "สร้างงานตรวจสอบหรือแจ้งเตือนตามเวลา",
            subIt: "Crea pianificazioni ricorrenti in background", subPl: "Twórz cykliczne harmonogramy w tle", subAr: "إنشاء جداول خلفية متكررة", subUk: "Створити регулярні фонові розклади", subHe: "יצירת תזמוני רקע חוזרים", subMs: "Cipta jadual latar belakang berulang",
            fallbackIcon: "schedule"
        )
    ]

    static let pureChatPromptPool: [PromptSpec] = [
        PromptSpec(
            id: "pure_fact_check", svgKey: "prompt_fact_check", tintName: "blue", tint: tintBlue,
            titleZh: "联网核查资讯", titleZhHant: "聯網查核資訊", titleEn: "Web Fact-Check", titleJa: "最新情報を検証", titleTr: "Bilgi Doğrulama",
            titleVi: "Kiểm chứng tin", titleKo: "최신 정보 검증", titlePtBR: "Checar Fatos",
            titleRu: "Проверка фактов", titleEs: "Verificar hechos", titleDe: "Faktencheck",
            titleFr: "Vérifier les faits", titleId: "Cek Fakta Web", titleTh: "ตรวจสอบข้อเท็จจริง",
            titleIt: "Verifica fatti", titlePl: "Weryfikacja faktów", titleAr: "التحقق من الأخبار", titleUk: "Перевірка фактів", titleHe: "אימות עובדות", titleMs: "Semak Fakta Web",
            subZh: "交叉验证最新进展与来源", subZhHant: "交叉驗證最新進展與來源", subEn: "Verify latest updates & sources", subJa: "信頼できる情報源で事実確認", subTr: "Güncel gelişmeleri kaynaklarla doğrula",
            subVi: "Đối chiếu diễn biến mới và nguồn uy tín", subKo: "신뢰할 수 있는 출처로 최신 사실 확인", subPtBR: "Verifique novidades e fontes confiáveis",
            subRu: "Сверить новости по надёжным источникам", subEs: "Verifica noticias y fuentes fiables", subDe: "Aktuelle Fakten & Quellen prüfen",
            subFr: "Recouper actus et sources fiables", subId: "Verifikasi kabar terbaru & sumber tepercaya", subTh: "เช็กความคืบหน้าและแหล่งอ้างอิงน่าเชื่อถือ",
            subIt: "Verifica aggiornamenti e fonti affidabili", subPl: "Sprawdź najnowsze informacje i źródła", subAr: "التحقق من آخر المستجدات والمصادر", subUk: "Звірити останні новини та надійні джерела", subHe: "אימות עדכונים אחרונים ומקורות אמינים", subMs: "Sahkan perkembangan terkini & sumber dipercayai",
            promptZh: "请帮我联网核查以下消息的最新进展，并附上权威来源交叉印证：",
            promptZhHant: "請幫我聯網查核以下消息的最新進展，並附上權威來源交叉印證：",
            promptEn: "Please verify the latest updates and cross-check reliable sources for: ",
            promptJa: "以下の件の最新状況と信頼できる情報源を突き合わせて確認してください：",
            promptTr: "Lütfen şu konuyla ilgili en güncel gelişmeleri web'den doğrula ve güvenilir kaynaklarla karşılaştır: ",
            promptVi: "Hãy giúp tôi tra cứu diễn biến mới nhất và đối chiếu với các nguồn đáng tin cậy về: ",
            promptKo: "다음 내용의 최신 동향을 검색하고 신뢰할 수 있는 출처로 교차 검증해 주세요: ",
            promptPtBR: "Por favor, verifique as últimas atualizações e cruze fontes confiáveis sobre: ",
            promptRu: "Проверь последние данные в сети и сопоставь надёжные источники по теме: ",
            promptEs: "Por favor verifica las últimas novedades y contrasta fuentes fiables sobre: ",
            promptDe: "Bitte prüfe die neuesten Entwicklungen im Web und gleiche verlässliche Quellen ab zu: ",
            promptFr: "Merci de vérifier les dernières informations en ligne et de croiser des sources fiables sur : ",
            promptId: "Tolong verifikasi perkembangan terbaru dan bandingkan dengan sumber tepercaya mengenai: ",
            promptTh: "ช่วยค้นหาและตรวจสอบความคืบหน้าล่าสุดพร้อมเทียบแหล่งข้อมูลที่น่าเชื่อถือเกี่ยวกับ: ",
            promptIt: "Verifica gli ultimi aggiornamenti online e confronta fonti affidabili su: ",
            promptPl: "Sprawdź najnowsze informacje w sieci i porównaj wiarygodne źródła na temat: ",
            promptAr: "يرجى التحقق من آخر التطورات عبر الإنترنت ومقاطعة المصادر الموثوقة حول: ",
            promptUk: "Перевір останні оновлення в мережі та зістав надійні джерела щодо: ",
            promptHe: "אנא אמת את העדכונים האחרונים והצלב מקורות אמינים עבור: ",
            promptMs: "Sila sahkan perkembangan terkini dan semak silang sumber yang dipercayai bagi: ",
            requiresDirtyFiles: false
        ),
        PromptSpec(
            id: "pure_draft", svgKey: "prompt_draft", tintName: "teal", tint: tintTeal,
            titleZh: "起草与润色", titleZhHant: "起草與潤飾", titleEn: "Draft & Polish", titleJa: "下書き・推敲", titleTr: "Taslak ve Düzenle",
            titleVi: "Soạn & trau chuốt", titleKo: "초안 작성·다듬기", titlePtBR: "Redigir e Polir",
            titleRu: "Текст и редактура", titleEs: "Redactar y pulir", titleDe: "Entwerfen & feilen",
            titleFr: "Rédiger et polir", titleId: "Tulis & Poles", titleTh: "ร่างและเกลาข้อความ",
            titleIt: "Scrivi e rifinisci", titlePl: "Napisz i dopracuj", titleAr: "صياغة وتحسين", titleUk: "Написати й відшліфувати", titleHe: "כתיבה וליטוש", titleMs: "Tulis & Gilap",
            subZh: "文章 / 公告 / 邮件 / 提纲", subZhHant: "文章 / 公告 / 郵件 / 大綱", subEn: "Articles, notes, emails & outlines", subJa: "記事・お知らせ・メール・構成案", subTr: "Yazı, duyuru, e-posta ve taslaklar",
            subVi: "Bài viết, thông báo, email & dàn ý", subKo: "글, 공지, 이메일 및 개요 작성", subPtBR: "Artigos, notas, e-mails e tópicos",
            subRu: "Статьи, письма, анонсы и планы", subEs: "Artículos, notas, correos y esquemas", subDe: "Artikel, E-Mails, Notizen & Gliederung",
            subFr: "Articles, notes, e-mails et plans", subId: "Artikel, catatan, email & kerangka", subTh: "บทความ ประกาศ อีเมล และโครงร่าง",
            subIt: "Articoli, note, email e scalette", subPl: "Artykuły, notatki, e-maile i konspekty", subAr: "مقالات وملاحظات ورسائل ومخططات", subUk: "Статті, нотатки, листи й плани", subHe: "מאמרים, הערות, אימיילים וראשי פרקים", subMs: "Artikel, nota, e-mel & rangka",
            promptZh: "帮我起草并润色一段清晰自然的内容，主题是：",
            promptZhHant: "幫我起草並潤飾一段清晰自然的內容，主題是：",
            promptEn: "Help me draft and polish a clear, natural piece about: ",
            promptJa: "次のテーマについて自然で分かりやすい文章を作成・推敲してください：",
            promptTr: "Şu konuda akıcı, net ve doğal bir metin taslağı oluşturup düzenlememe yardım et: ",
            promptVi: "Hãy giúp tôi soạn và trau chuốt một nội dung rõ ràng, tự nhiên về chủ đề: ",
            promptKo: "다음 주제로 자연스럽고 명확한 글을 초안 작성하고 다듬어 주세요: ",
            promptPtBR: "Ajude-me a redigir e polir um texto claro e natural sobre: ",
            promptRu: "Помоги написать и отредактировать ясный, естественный текст на тему: ",
            promptEs: "Ayúdame a redactar y pulir un texto claro y natural sobre: ",
            promptDe: "Hilf mir, einen klaren, natürlichen Text zu entwerfen und zu überarbeiten über: ",
            promptFr: "Aide-moi à rédiger et peaufiner un texte clair et naturel sur : ",
            promptId: "Bantu saya menyusun dan memoles tulisan yang jelas dan alami tentang: ",
            promptTh: "ช่วยร่างและเกลาข้อความให้ชัดเจนและเป็นธรรมชาติในหัวข้อ: ",
            promptIt: "Aiutami a scrivere e rifinire un testo chiaro e naturale su: ",
            promptPl: "Pomóż mi napisać i dopracować przejrzysty, naturalny tekst na temat: ",
            promptAr: "ساعدني في صياغة وتحسين نص واضح وطبيعي حول: ",
            promptUk: "Допоможи написати й відшліфувати чіткий природний текст на тему: ",
            promptHe: "עזור לי לנסח וללטש טקסט ברור וטבעי בנושא: ",
            promptMs: "Bantu saya merangka dan menggilap teks yang jelas dan semula jadi tentang: ",
            requiresDirtyFiles: false
        ),
        PromptSpec(
            id: "pure_compare", svgKey: "prompt_compare", tintName: "amber", tint: tintAmber,
            titleZh: "多维方案对比", titleZhHant: "多維方案對比", titleEn: "Compare Options", titleJa: "多角的に比較", titleTr: "Seçenek Karşılaştır",
            titleVi: "So sánh phương án", titleKo: "대안 다각도 비교", titlePtBR: "Comparar Opções",
            titleRu: "Сравнить варианты", titleEs: "Comparar opciones", titleDe: "Optionen vergleichen",
            titleFr: "Comparer options", titleId: "Bandingkan Opsi", titleTh: "เปรียบเทียบทางเลือก",
            titleIt: "Confronta opzioni", titlePl: "Porównaj opcje", titleAr: "مقارنة الخيارات", titleUk: "Порівняти варіанти", titleHe: "השוואת אפשרויות", titleMs: "Bandingkan Pilihan",
            subZh: "权衡利弊、成本与风险", subZhHant: "權衡利弊、成本與風險", subEn: "Weigh pros, cons, cost & risk", subJa: "利点・コスト・リスクを比較整理", subTr: "Artı, eksi, maliyet ve riskleri tart",
            subVi: "Cân nhắc ưu nhược điểm, chi phí và rủi ro", subKo: "장단점, 비용 및 리스크 비교 정리", subPtBR: "Avalie prós, contras, custos e riscos",
            subRu: "Плюсы, минусы, затраты и риски", subEs: "Evalúa pros, contras, costo y riesgo", subDe: "Vor-/Nachteile, Kosten & Risiko abwägen",
            subFr: "Peser pour, contre, coût et risque", subId: "Timbang pro, kontra, biaya & risiko", subTh: "เทียบข้อดี ข้อเสีย ต้นทุน และความเสี่ยง",
            subIt: "Valuta pro, contro, costi e rischi", subPl: "Porównaj zalety, wady, koszty i ryzyka", subAr: "موازنة المزايا والعيوب والتكلفة والمخاطر", subUk: "Зважити плюси, мінуси, вартість і ризики", subHe: "שקלול יתרונות, חסרונות, עלות וסיכון", subMs: "Timbang kelebihan, kekurangan, kos & risiko",
            promptZh: "请从利弊、成本与风险角度对比以下方案，并给出建议：",
            promptZhHant: "請從利弊、成本與風險角度對比以下方案，並給出建議：",
            promptEn: "Please compare these options across pros, cons, cost, and risk, then recommend one: ",
            promptJa: "以下の案をメリット・コスト・リスクの観点で比較し、推奨案を示してください：",
            promptTr: "Lütfen şu seçenekleri artı, eksi, maliyet ve risk açısından karşılaştırıp bir öneride bulun: ",
            promptVi: "Hãy so sánh các phương án sau theo ưu nhược điểm, chi phí và rủi ro rồi đề xuất lựa chọn tốt nhất: ",
            promptKo: "다음 대안들을 장단점, 비용, 리스크 관점에서 비교하고 추천안을 제시해 주세요: ",
            promptPtBR: "Compare estas opções considerando prós, contras, custo e risco, e recomende a melhor: ",
            promptRu: "Сравни эти варианты по плюсам, минусам, стоимости и рискам и порекомендуй лучший: ",
            promptEs: "Compara estas opciones en pros, contras, costo y riesgo, y recomienda la mejor: ",
            promptDe: "Vergleiche diese Optionen nach Vor-/Nachteilen, Kosten und Risiko und gib eine Empfehlung: ",
            promptFr: "Compare ces options selon leurs avantages, inconvénients, coûts et risques, puis recommande la meilleure : ",
            promptId: "Bandingkan opsi berikut dari sisi kelebihan, kekurangan, biaya, dan risiko, lalu berikan rekomendasi: ",
            promptTh: "ช่วยเปรียบเทียบทางเลือกต่อไปนี้ด้านข้อดี ข้อเสีย ต้นทุน และความเสี่ยง พร้อมแนะนำตัวเลือกที่ดีที่สุด: ",
            promptIt: "Confronta queste opzioni per pro, contro, costi e rischi, poi consiglia la migliore: ",
            promptPl: "Porównaj te opcje pod kątem zalet, wad, kosztów i ryzyka, a następnie wskaż najlepszą: ",
            promptAr: "قارن بين هذه الخيارات من حيث المزايا والعيوب والتكلفة والمخاطر، ثم رشّح الأنسب: ",
            promptUk: "Порівняй ці варіанти за перевагами, недоліками, вартістю та ризиками й порадь найкращий: ",
            promptHe: "אנא השווה בין האפשרויות האלה לפי יתרונות, חסרונות, עלות וסיכון, והמלץ על אחת: ",
            promptMs: "Sila bandingkan pilihan ini dari segi kelebihan, kekurangan, kos dan risiko, kemudian cadangkan yang terbaik: ",
            requiresDirtyFiles: false
        ),
        PromptSpec(
            id: "pure_digest", svgKey: "prompt_digest", tintName: "indigo", tint: tintIndigo,
            titleZh: "长文精读提炼", titleZhHant: "長文精讀提煉", titleEn: "Distill Text", titleJa: "長文の要点抽出", titleTr: "Metin Özeti",
            titleVi: "Tóm tắt chuyên sâu", titleKo: "긴 글 핵심 요약", titlePtBR: "Resumir Texto",
            titleRu: "Суть текста", titleEs: "Resumir texto", titleDe: "Text verdichten",
            titleFr: "Synthétiser", titleId: "Sarikan Teks", titleTh: "สรุปประเด็นสำคัญ",
            titleIt: "Sintetizza testo", titlePl: "Podsumuj tekst", titleAr: "تلخيص النص", titleUk: "Стиснути текст", titleHe: "סיכום טקסט", titleMs: "Ringkaskan Teks",
            subZh: "抓核心结论与关键数据", subZhHant: "抓核心結論與關鍵數據", subEn: "Extract key takeaways & figures", subJa: "核心結論と重要データを整理", subTr: "Ana sonuçları ve verileri çıkar",
            subVi: "Rút ra kết luận chính và số liệu quan trọng", subKo: "핵심 결론과 주요 데이터 추출", subPtBR: "Extraia conclusões e dados principais",
            subRu: "Главные выводы, цифры и пробелы", subEs: "Extrae conclusiones y datos clave", subDe: "Kernaussagen & Zahlen herausfiltern",
            subFr: "Extraire conclusions et chiffres clés", subId: "Tarik kesimpulan utama & data penting", subTh: "สกัดข้อสรุปและตัวเลขสำคัญ",
            subIt: "Estrai conclusioni e dati chiave", subPl: "Wyciągnij kluczowe wnioski i dane", subAr: "استخلاص النتائج والأرقام الرئيسية", subUk: "Витягнути ключові висновки й дані", subHe: "חילוץ מסקנות ונתוני מפתח", subMs: "Ekstrak kesimpulan utama & angka penting",
            promptZh: "请帮我精读下面内容，提炼核心结论、关键数据与潜在漏洞：",
            promptZhHant: "請幫我精讀下面內容，提煉核心結論、關鍵數據與潛在漏洞：",
            promptEn: "Please read the following closely and extract key conclusions, data, and blind spots: ",
            promptJa: "以下の内容を精読し、核心結論・主要データ・見落としを抽出してください：",
            promptTr: "Lütfen şu metni dikkatlice inceleyip ana sonuçları, kritik verileri ve olası eksikleri çıkar: ",
            promptVi: "Hãy đọc kỹ nội dung sau và rút ra kết luận chính, số liệu quan trọng cùng những điểm còn thiếu sót: ",
            promptKo: "아래 내용을 정독하고 핵심 결론, 주요 수치, 놓치기 쉬운 맹점을 정리해 주세요: ",
            promptPtBR: "Leia atentamente o texto abaixo e extraia as principais conclusões, dados e pontos cegos: ",
            promptRu: "Внимательно прочитай текст ниже и выдели ключевые выводы, цифры и слабые места: ",
            promptEs: "Lee atentamente el siguiente texto y extrae las conclusiones clave, datos y puntos ciegos: ",
            promptDe: "Lies den folgenden Text genau und fasse Kernaussagen, Daten und blinde Flecken zusammen: ",
            promptFr: "Lis attentivement le texte ci-dessous et extrais les conclusions clés, chiffres et angles morts : ",
            promptId: "Baca teks berikut dengan saksama lalu sarikan kesimpulan utama, data kunci, dan celah yang mungkin terlewat: ",
            promptTh: "ช่วยอ่านเนื้อหาต่อไปนี้อย่างละเอียด แล้วสกัดข้อสรุปหลัก ตัวเลขสำคัญ และจุดที่อาจมองข้าม: ",
            promptIt: "Leggi con attenzione il testo seguente ed estrai conclusioni chiave, dati e punti ciechi: ",
            promptPl: "Przeczytaj uważnie poniższy tekst i wyodrębnij kluczowe wnioski, dane oraz luki: ",
            promptAr: "اقرأ النص التالي بعناية واستخلص النتائج الرئيسية والأرقام ونقاط الضعف المحتملة: ",
            promptUk: "Уважно прочитай наведений текст і виокрем головні висновки, дані та потенційні прогалини: ",
            promptHe: "קרא בעיון את התוכן הבא וחלץ מסקנות מרכזיות, נתונים ונקודות עיוורות: ",
            promptMs: "Sila baca kandungan berikut dengan teliti dan ekstrak kesimpulan utama, data serta titik buta: ",
            requiresDirtyFiles: false
        ),
        PromptSpec(
            id: "pure_research", svgKey: "prompt_research", tintName: "cyan", tint: tintCyan,
            titleZh: "深度专题调研", titleZhHant: "深度專題調研", titleEn: "Topic Deep Dive", titleJa: "テーマ徹底調査", titleTr: "Derin Araştırma",
            titleVi: "Nghiên cứu sâu", titleKo: "주제 심층 리서치", titlePtBR: "Pesquisa Profunda",
            titleRu: "Глубокий разбор", titleEs: "Análisis a fondo", titleDe: "Tiefenrecherche",
            titleFr: "Étude approfondie", titleId: "Riset Mendalam", titleTh: "เจาะลึกหัวข้อ",
            titleIt: "Approfondimento", titlePl: "Dogłębna analiza", titleAr: "بحث معمّق", titleUk: "Глибоке дослідження", titleHe: "מחקר מעמיק", titleMs: "Kajian Mendalam",
            subZh: "梳理来龙去脉与现状趋势", subZhHant: "梳理來龍去脈與現況趨勢", subEn: "Map background, status & trends", subJa: "背景・現状・今後の動向を整理", subTr: "Arka plan, mevcut durum ve trendler",
            subVi: "Hệ thống bối cảnh, hiện trạng và xu hướng", subKo: "배경, 현황 및 핵심 트렌드 정리", subPtBR: "Mapeie contexto, cenário atual e tendências",
            subRu: "Контекст, текущее состояние и тренды", subEs: "Contexto, estado actual y tendencias", subDe: "Hintergrund, Stand & Trends ordnen",
            subFr: "Contexte, état actuel et tendances", subId: "Petakan latar belakang, kondisi & tren", subTh: "สรุปที่มา สถานการณ์ปัจจุบัน และแนวโน้ม",
            subIt: "Contesto, stato attuale e trend", subPl: "Tło, stan obecny i kluczowe trendy", subAr: "الخلفية والوضع الحالي والاتجاهات", subUk: "Контекст, поточний стан і ключові тренди", subHe: "מיפוי רקע, מצב נוכחי ומגמות", subMs: "Petakan latar belakang, status & trend",
            promptZh: "请帮我做一次系统的专题调研，梳理背景、现状与关键趋势：",
            promptZhHant: "請幫我做一次系統化的專題調研，梳理背景、現況與關鍵趨勢：",
            promptEn: "Please run a structured deep dive covering background, current state, and key trends on: ",
            promptJa: "次のテーマについて背景・現状・主要トレンドを体系的に調査してください：",
            promptTr: "Lütfen şu konuda arka plan, güncel durum ve temel trendleri kapsayan kapsamlı bir araştırma yap: ",
            promptVi: "Hãy thực hiện một nghiên cứu chuyên sâu có hệ thống về bối cảnh, hiện trạng và xu hướng chính của: ",
            promptKo: "다음 주제에 대해 배경, 현황, 핵심 트렌드를 체계적으로 심층 조사해 주세요: ",
            promptPtBR: "Faça uma pesquisa estruturada cobrindo contexto, estado atual e tendências principais sobre: ",
            promptRu: "Проведи системный разбор с контекстом, текущим состоянием и ключевыми трендами по теме: ",
            promptEs: "Realiza un análisis estructurado sobre contexto, estado actual y tendencias clave de: ",
            promptDe: "Erstelle eine strukturierte Tiefenanalyse zu Hintergrund, aktuellem Stand und Trends von: ",
            promptFr: "Réalise une étude structurée couvrant le contexte, l'état actuel et les grandes tendances sur : ",
            promptId: "Lakukan riset mendalam yang terstruktur mengenai latar belakang, kondisi terkini, dan tren utama tentang: ",
            promptTh: "ช่วยทำวิจัยเจาะลึกอย่างเป็นระบบ ครอบคลุมที่มา สถานการณ์ปัจจุบัน และแนวโน้มสำคัญของเรื่อง: ",
            promptIt: "Esegui un approfondimento strutturato su contesto, stato attuale e trend chiave di: ",
            promptPl: "Przeprowadź uporządkowaną analizę tła, obecnego stanu i kluczowych trendów dla: ",
            promptAr: "أجرِ دراسة معمّقة ومنظمة تغطي الخلفية والوضع الحالي والاتجاهات الرئيسية حول: ",
            promptUk: "Проведи структуроване дослідження контексту, поточного стану й ключових трендів щодо: ",
            promptHe: "בצע מחקר מעמיק ומובנה הכולל רקע, מצב נוכחי ומגמות מרכזיות בנושא: ",
            promptMs: "Sila jalankan kajian mendalam berstruktur meliputi latar belakang, status semasa dan trend utama bagi: ",
            requiresDirtyFiles: false
        ),
        PromptSpec(
            id: "pure_brainstorm", svgKey: "prompt_brainstorm", tintName: "emerald", tint: tintEmerald,
            titleZh: "拆解模糊想法", titleZhHant: "拆解模糊想法", titleEn: "Shape Ideas", titleJa: "アイデア具体化", titleTr: "Fikri Şekillendir",
            titleVi: "Cụ thể hóa ý tưởng", titleKo: "아이디어 구체화", titlePtBR: "Estruturar Ideias",
            titleRu: "Оформить идею", titleEs: "Dar forma a ideas", titleDe: "Ideen formen",
            titleFr: "Structurer l'idée", titleId: "Bentuk Ide", titleTh: "ต่อยอดไอเดีย",
            titleIt: "Struttura idea", titlePl: "Rozwiń pomysł", titleAr: "بلورة الأفكار", titleUk: "Оформити ідею", titleHe: "גיבוש רעיונות", titleMs: "Bentukkan Idea",
            subZh: "把灵感变成可执行清单", subZhHant: "把靈感變成可執行清單", subEn: "Turn sparks into action checklists", subJa: "着想を実行可能な手順へ分解", subTr: "Fikirleri uygulanabilir adımlara böl",
            subVi: "Biến ý tưởng thành danh sách việc cần làm", subKo: "아이디어를 실행 가능한 체크리스트로", subPtBR: "Transforme ideias em checklists práticas",
            subRu: "Превратить идею в план действий", subEs: "Convierte ideas en pasos concretos", subDe: "Aus Ideen konkrete Checklisten bauen",
            subFr: "Transformer une idée en plan d'action", subId: "Ubah ide jadi daftar aksi nyata", subTh: "เปลี่ยนไอเดียเป็นรายการลงมือทำ",
            subIt: "Trasforma intuizioni in checklist pratiche", subPl: "Zamień pomysł w konkretną listę zadań", subAr: "تحويل الأفكار إلى قائمة مهام عملية", subUk: "Перетворити ідеї на чіткий чекліст", subHe: "הפיכת רעיונות לרשימת משימות מעשית", subMs: "Tukar cetusan idea kepada senarai tindakan",
            promptZh: "我有一个初步想法，请帮我拆解关键问题并整理成行动清单：",
            promptZhHant: "我有一個初步想法，請幫我拆解關鍵問題並整理成行動清單：",
            promptEn: "I have a rough idea—help me break down the key questions into an actionable checklist: ",
            promptJa: "まだ曖昧なアイデアがあります。論点を分解し実行リストに整理してください：",
            promptTr: "Ham bir fikrim var; temel soruları ayrıştırıp uygulanabilir bir kontrol listesine dönüştürmeme yardım et: ",
            promptVi: "Tôi có một ý tưởng sơ bộ — hãy giúp tôi phân tích các câu hỏi chính và lập danh sách hành động cụ thể: ",
            promptKo: "초기 아이디어가 있습니다. 핵심 쟁점을 분해하고 실행 가능한 체크리스트로 정리해 주세요: ",
            promptPtBR: "Tenho uma ideia inicial — ajude-me a destrinchar os pontos-chave em uma lista prática de ações: ",
            promptRu: "У меня есть черновая идея — помоги разложить ключевые вопросы в понятный план действий: ",
            promptEs: "Tengo una idea inicial; ayúdame a desglosar las preguntas clave en una lista de acciones: ",
            promptDe: "Ich habe eine grobe Idee — hilf mir, die Kernfragen in eine umsetzbare Checkliste zu gliedern: ",
            promptFr: "J'ai une première idée — aide-moi à dégager les questions clés et à dresser une liste d'actions : ",
            promptId: "Saya punya ide awal — bantu saya mengurai pertanyaan utamanya menjadi daftar aksi konkret: ",
            promptTh: "ฉันมีไอเดียเบื้องต้น ช่วยแยกประเด็นสำคัญและจัดเป็นเช็กลิสต์ที่ทำได้จริงให้หน่อย: ",
            promptIt: "Ho un'idea iniziale: aiutami a scomporre le domande chiave in una checklist operativa: ",
            promptPl: "Mam wstępny pomysł — pomóż mi rozbić kluczowe kwestie na listę konkretnych kroków: ",
            promptAr: "لدي فكرة أولية — ساعدني في تفكيك الأسئلة المحورية وتحويلها إلى قائمة خطوات عملية: ",
            promptUk: "У мене є початкова ідея — допоможи розкласти ключові питання на практичний план дій: ",
            promptHe: "יש לי רעיון ראשוני — עזור לי לפרק את השאלות המרכזיות לרשימת משימות מעשית: ",
            promptMs: "Saya ada idea awal — bantu saya menghuraikan persoalan utama kepada senarai semak tindakan: ",
            requiresDirtyFiles: false
        ),
        PromptSpec(
            id: "pure_translate", svgKey: "prompt_translate", tintName: "blue", tint: tintBlue,
            titleZh: "地道翻译润色", titleZhHant: "道地翻譯潤飾", titleEn: "Translate Text", titleJa: "自然な翻訳推敲", titleTr: "Doğal Çeviri",
            titleVi: "Dịch tự nhiên", titleKo: "자연스러운 번역", titlePtBR: "Traduzir Texto",
            titleRu: "Перевести текст", titleEs: "Traducir texto", titleDe: "Text übersetzen",
            titleFr: "Traduire le texte", titleId: "Terjemahkan Teks", titleTh: "แปลและเกลาภาษา",
            titleIt: "Traduci testo", titlePl: "Przetłumacz tekst", titleAr: "ترجمة نص", titleUk: "Перекласти текст", titleHe: "תרגום טקסט", titleMs: "Terjemahkan Teks",
            subZh: "保留原意与语境的自然表达", subZhHant: "保留原意與語境的自然表達", subEn: "Idiomatic phrasing with exact nuance", subJa: "ニュアンスを保った自然な表現", subTr: "Anlam ve üslubu koruyan akıcı çeviri",
            subVi: "Diễn đạt tự nhiên, giữ đúng sắc thái", subKo: "뉘앙스와 어조를 살린 자연스러운 번역", subPtBR: "Tradução idiomática preservando nuances",
            subRu: "Живой перевод с сохранением нюансов", subEs: "Traducción natural cuidando el matiz", subDe: "Idiomatisch übersetzen mit feinem Ton",
            subFr: "Traduction naturelle fidèle aux nuances", subId: "Terjemahan luwes dengan nuansa tepat", subTh: "แปลสละสลวย คงความหมายและน้ำเสียง",
            subIt: "Traduzione naturale fedele alle sfumature", subPl: "Naturalne tłumaczenie z zachowaniem niuansów", subAr: "صياغة طبيعية تحفظ المعنى الدقيق", subUk: "Природна подача зі збереженням нюансів", subHe: "ניסוח טבעי תוך שמירה על הדקויות", subMs: "Terjemahan semula jadi dengan nuansa tepat",
            promptZh: "请将下面内容地道地翻译并润色，保持自然专业语气：",
            promptZhHant: "請將下面內容道地翻譯並潤飾，保持自然專業語氣：",
            promptEn: "Please translate and polish the following naturally while preserving nuance and tone: ",
            promptJa: "以下の内容を元の意図と専門的なトーンを保って自然に翻訳・推敲してください：",
            promptTr: "Lütfen şu metni anlam inceliklerini ve profesyonel üslubu koruyarak doğal bir şekilde çevirip düzenle: ",
            promptVi: "Hãy dịch tự nhiên và trau chuốt nội dung dưới đây, giữ nguyên sắc thái và văn phong chuyên nghiệp: ",
            promptKo: "아래 내용을 원래 의도와 전문적인 어조를 유지하면서 자연스럽게 번역하고 다듬어 주세요: ",
            promptPtBR: "Traduza e refine o texto abaixo de forma natural, preservando as nuances e o tom profissional: ",
            promptRu: "Переведи и естественно отредактируй текст ниже, сохранив нюансы и профессиональный тон: ",
            promptEs: "Traduce y pule de forma natural el texto siguiente manteniendo el matiz y el tono profesional: ",
            promptDe: "Übersetze und verfeinere den folgenden Text natürlich unter Wahrung von Nuancen und Ton: ",
            promptFr: "Traduis et peaufine naturellement le texte suivant en préservant ses nuances et son ton professionnel : ",
            promptId: "Terjemahkan dan poles teks berikut secara alami dengan menjaga nuansa serta nada profesionalnya: ",
            promptTh: "ช่วยแปลและเกลาข้อความต่อไปนี้ให้เป็นธรรมชาติและมืออาชีพโดยคงความหมายและน้ำเสียงเดิม: ",
            promptIt: "Traduci e rifinisci in modo naturale e professionale il testo seguente mantenendo sfumature e tono: ",
            promptPl: "Przetłumacz i wygładź naturalnie poniższy tekst, zachowując niuanse i profesjonalny ton: ",
            promptAr: "يرجى ترجمة النص التالي وتحسينه بأسلوب طبيعي واحترافي مع الحفاظ على المعنى والنبرة: ",
            promptUk: "Переклади й відшліфуй цей текст природно та професійно, зберігаючи нюанси й тон: ",
            promptHe: "אנא תרגם ולטש את הטקסט הבא באופן טבעי ומקצועי תוך שמירה על המשמעות והטון: ",
            promptMs: "Sila terjemah dan gilap teks berikut secara semula jadi dan profesional sambil mengekalkan nuansa dan nada: ",
            requiresDirtyFiles: false
        ),
        PromptSpec(
            id: "pure_notes", svgKey: "prompt_notes", tintName: "teal", tint: tintTeal,
            titleZh: "零散记录整理", titleZhHant: "零散筆記整理", titleEn: "Organize Notes", titleJa: "メモを構造化", titleTr: "Notları Düzenle",
            titleVi: "Sắp xếp ghi chú", titleKo: "메모 구조화", titlePtBR: "Organizar Notas",
            titleRu: "Разобрать заметки", titleEs: "Ordenar notas", titleDe: "Notizen ordnen",
            titleFr: "Classer les notes", titleId: "Rapikan Catatan", titleTh: "จัดระเบียบบันทึก",
            titleIt: "Ordina appunti", titlePl: "Uporządkuj notatki", titleAr: "تنظيم الملاحظات", titleUk: "Упорядкувати нотатки", titleHe: "ארגון הערות", titleMs: "Susun Nota",
            subZh: "转成结构化纪要与待办", subZhHant: "轉成結構化紀要與待辦", subEn: "Structure minutes, decisions & TODOs", subJa: "議事録・決定事項・TODO化", subTr: "Kararlar ve yapılacaklar listesine çevir",
            subVi: "Chuyển thành biên bản, quyết định & TODO", subKo: "회의록, 결정 사항 및 할 일 목록으로 정리", subPtBR: "Transforme em ata, decisões e tarefas",
            subRu: "Собрать итоги, решения и задачи", subEs: "Estructura actas, decisiones y tareas", subDe: "Protokoll, Beschlüsse & To-dos bilden",
            subFr: "Synthèse structurée, décisions et tâches", subId: "Susun notulen, keputusan & daftar tugas", subTh: "สรุปเป็นบันทึกการประชุมและรายการงาน",
            subIt: "Verbali strutturati, decisioni e TODO", subPl: "Uporządkowane podsumowanie, decyzje i TODO", subAr: "محاضر منظمة وقرارات ومهام", subUk: "Структуровані підсумки, рішення й TODO", subHe: "סיכום מובנה, החלטות ומשימות", subMs: "Susun minit, keputusan & senarai tugas",
            promptZh: "请把以下零散记录整理成结构化纪要，列出结论与下一步待办：",
            promptZhHant: "請把以下零散筆記整理成結構化紀要，列出結論與下一步待辦：",
            promptEn: "Please turn these rough notes into structured minutes with decisions and next actions: ",
            promptJa: "以下の断片メモを構造化し、結論と次のアクション一覧にまとめてください：",
            promptTr: "Lütfen şu dağınık notları kararlar ve sonraki adımlarla birlikte düzenli bir özete dönüştür: ",
            promptVi: "Hãy sắp xếp các ghi chú rời rạc sau thành biên bản có cấu trúc kèm kết luận và việc cần làm tiếp theo: ",
            promptKo: "아래 흩어진 메모를 결론과 다음 할 일이 정리된 구조화된 회의록으로 만들어 주세요: ",
            promptPtBR: "Transforme estas anotações soltas em uma ata estruturada com decisões e próximos passos: ",
            promptRu: "Приведи эти разрозненные заметки в структурированное резюме с решениями и следующими шагами: ",
            promptEs: "Convierte estas notas sueltas en un resumen estructurado con decisiones y próximos pasos: ",
            promptDe: "Verwandle diese losen Notizen in ein strukturiertes Protokoll mit Beschlüssen und nächsten Schritten: ",
            promptFr: "Transforme ces notes en vrac en un compte rendu structuré avec décisions et prochaines étapes : ",
            promptId: "Ubah catatan acak berikut menjadi notulen terstruktur lengkap dengan keputusan dan tindak lanjut: ",
            promptTh: "ช่วยจัดระเบียบบันทึกต่อไปนี้เป็นสรุปที่เป็นระบบ พร้อมข้อสรุปและรายการงานถัดไป: ",
            promptIt: "Trasforma questi appunti sparsi in un verbale strutturato con decisioni e prossime azioni: ",
            promptPl: "Zamień te luźne notatki w uporządkowane podsumowanie z decyzjami i dalszymi krokami: ",
            promptAr: "حوّل هذه الملاحظات المبعثرة إلى محضر منظم يتضمن القرارات والخطوات التالية: ",
            promptUk: "Перетвори ці розрізнені нотатки на структурований підсумок із рішеннями та наступними кроками: ",
            promptHe: "הפוך את ההערות האלו לסיכום מובנה הכולל החלטות וצעדים הבאים: ",
            promptMs: "Sila tukarkan nota kasar ini kepada minit berstruktur dengan keputusan dan tindakan seterusnya: ",
            requiresDirtyFiles: false
        )
    ]

    static let workspacePromptPool: [PromptSpec] = [
        PromptSpec(
            id: "ws_git_diff", svgKey: "prompt_git_diff", tintName: "amber", tint: tintAmber,
            titleZh: "审查未提交改动", titleZhHant: "審查未提交變更", titleEn: "Review Diff", titleJa: "未コミット変更確認", titleTr: "Diff İncele",
            titleVi: "Xem lại Diff", titleKo: "미커밋 변경 검토", titlePtBR: "Revisar Diff",
            titleRu: "Проверить Diff", titleEs: "Revisar Diff", titleDe: "Diff prüfen",
            titleFr: "Vérifier le Diff", titleId: "Tinjau Diff", titleTh: "ตรวจ Diff",
            titleIt: "Rivedi Diff", titlePl: "Przejrzyj Diff", titleAr: "مراجعة Diff", titleUk: "Переглянути Diff", titleHe: "בדיקת Diff", titleMs: "Semak Diff",
            subZh: "检查 git diff 风险与优化", subZhHant: "檢查 git diff 風險與最佳化", subEn: "Inspect git diff risks & fixes", subJa: "git diff のリスクと改善確認", subTr: "git diff risklerini ve iyileştirmeleri incele",
            subVi: "Kiểm tra rủi ro và tối ưu trong git diff", subKo: "git diff 리스크 및 개선점 점검", subPtBR: "Verifique riscos e melhorias no git diff",
            subRu: "Найти риски и улучшения в git diff", subEs: "Revisa riesgos y mejoras en git diff", subDe: "Risiken & Fixes im git diff finden",
            subFr: "Risques et améliorations du git diff", subId: "Cek risiko & perbaikan di git diff", subTh: "ตรวจความเสี่ยงและจุดปรับปรุงใน git diff",
            subIt: "Controlla rischi e migliorie nel git diff", subPl: "Sprawdź ryzyka i poprawki w git diff", subAr: "فحص مخاطر وتحسينات git diff", subUk: "Знайти ризики й покращення в git diff", subHe: "בדיקת סיכונים ושיפורים ב-git diff", subMs: "Semak risiko & pembaikan dalam git diff",
            promptZh: "请先检查当前未提交的改动，指出潜在风险并给出优化建议",
            promptZhHant: "請先檢查目前未提交的變更，指出潛在風險並給出最佳化建議",
            promptEn: "Please review the current uncommitted changes, highlight potential risks, and suggest improvements",
            promptJa: "現在の未コミット変更を確認し、潜在リスクと改善案を教えてください",
            promptTr: "Lütfen commit edilmemiş mevcut değişiklikleri incele, olası riskleri belirt ve iyileştirme önerileri sun",
            promptVi: "Hãy xem xét các thay đổi chưa commit hiện tại, chỉ ra rủi ro tiềm ẩn và đề xuất cải thiện",
            promptKo: "현재 커밋되지 않은 변경 사항을 검토하고 잠재적 리스크와 개선 방안을 알려주세요",
            promptPtBR: "Revise as alterações não commitadas atuais, aponte riscos potenciais e sugira melhorias",
            promptRu: "Проверь текущие незакоммиченные изменения, выдели риски и предложи улучшения",
            promptEs: "Revisa los cambios sin confirmar actuales, señala riesgos potenciales y sugiere mejoras",
            promptDe: "Prüfe die aktuellen uncommitteten Änderungen, nenne Risiken und schlage Verbesserungen vor",
            promptFr: "Examine les modifications non commitées actuelles, signale les risques potentiels et propose des améliorations",
            promptId: "Tinjau perubahan yang belum di-commit saat ini, soroti potensi risiko, dan sarankan perbaikan",
            promptTh: "ช่วยตรวจสอบการเปลี่ยนแปลงที่ยังไม่ commit ชี้จุดเสี่ยงและแนะนำแนวทางปรับปรุง",
            promptIt: "Esamina le modifiche non ancora committate, evidenzia potenziali rischi e suggerisci miglioramenti",
            promptPl: "Przejrzyj bieżące niezatwierdzone zmiany, wskaż potencjalne ryzyka i zaproponuj ulepszenia",
            promptAr: "راجع التغييرات غير المُثبَّتة حاليًا، وحدّد المخاطر المحتملة واقترح تحسينات",
            promptUk: "Перевір поточні незакомічені зміни, вкажи потенційні ризики та запропонуй покращення",
            promptHe: "סקור את השינויים שטרם בוצע להם commit, ציין סיכונים אפשריים והצע שיפורים",
            promptMs: "Sila semak perubahan belum commit semasa, serlahkan potensi risiko dan cadangkan penambahbaikan",
            requiresDirtyFiles: true
        ),
        PromptSpec(
            id: "ws_arch", svgKey: "prompt_arch", tintName: "indigo", tint: tintIndigo,
            titleZh: "梳理项目架构", titleZhHant: "梳理專案架構", titleEn: "Map Architecture", titleJa: "構成を把握", titleTr: "Mimariyi Çıkar",
            titleVi: "Phân tích kiến trúc", titleKo: "프로젝트 구조 파악", titlePtBR: "Mapear Arquitetura",
            titleRu: "Карта архитектуры", titleEs: "Mapear arquitectura", titleDe: "Architektur kartieren",
            titleFr: "Cartographier", titleId: "Peta Arsitektur", titleTh: "สรุปสถาปัตยกรรม",
            titleIt: "Mappa architettura", titlePl: "Mapa architektury", titleAr: "خريطة البنية", titleUk: "Карта архітектури", titleHe: "מיפוי ארכיטקטורה", titleMs: "Peta Seni Bina",
            subZh: "快速定位核心模块与入口", subZhHant: "快速定位核心模組與入口", subEn: "Find core modules & entry points", subJa: "主要モジュールと入口を整理", subTr: "Temel modülleri ve giriş noktalarını bul",
            subVi: "Xác định nhanh mô-đun lõi và điểm vào", subKo: "핵심 모듈과 진입점 빠르게 파악", subPtBR: "Identifique módulos centrais e entradas",
            subRu: "Ключевые модули и точки входа", subEs: "Ubica módulos clave y puntos de entrada", subDe: "Kernmodule & Einstiegspunkte finden",
            subFr: "Repérer modules clés et points d'entrée", subId: "Temukan modul inti & titik masuk utama", subTh: "ระบุโมดูลหลักและไฟล์ทางเข้าสำคัญ",
            subIt: "Individua moduli chiave e punti di ingresso", subPl: "Wskaż kluczowe moduły i punkty wejścia", subAr: "تحديد الوحدات الأساسية ونقاط الدخول", subUk: "Знайти ключові модулі та точки входу", subHe: "איתור מודולי ליבה ונקודות כניסה", subMs: "Kenal pasti modul teras & titik masuk",
            promptZh: "请先梳理这个工作区的整体架构、核心模块分工与关键入口文件",
            promptZhHant: "請先梳理這個工作區的整體架構、核心模組分工與關鍵入口檔案",
            promptEn: "Please map out the overall architecture, core modules, and key entry points of this workspace",
            promptJa: "このワークスペースの全体構造、主要モジュール、エントリポイントを整理してください",
            promptTr: "Lütfen bu çalışma alanının genel mimarisini, temel modüllerini ve ana giriş dosyalarını özetle",
            promptVi: "Hãy tóm tắt kiến trúc tổng thể, các mô-đun cốt lõi và tệp điểm vào chính của không gian làm việc này",
            promptKo: "이 워크스페이스의 전체 아키텍처, 핵심 모듈 역할 및 주요 진입점 파일을 정리해 주세요",
            promptPtBR: "Mapeie a arquitetura geral, os módulos centrais e os principais pontos de entrada deste workspace",
            promptRu: "Опиши общую архитектуру этого проекта, ключевые модули и основные точки входа",
            promptEs: "Traza la arquitectura general, los módulos centrales y los puntos de entrada clave de este espacio de trabajo",
            promptDe: "Stelle die Gesamtarchitektur, Kernmodule und wichtigsten Einstiegspunkte dieses Workspaces dar",
            promptFr: "Présente l'architecture globale, les modules clés et les principaux points d'entrée de cet espace de travail",
            promptId: "Petakan arsitektur keseluruhan, modul inti, dan file titik masuk utama di workspace ini",
            promptTh: "ช่วยสรุปสถาปัตยกรรมโดยรวม หน้าที่ของโมดูลหลัก และไฟล์ทางเข้าสำคัญใน Workspace นี้",
            promptIt: "Mappa l'architettura complessiva, i moduli principali e i file di ingresso di questo Workspace",
            promptPl: "Przedstaw ogólną architekturę, główne moduły oraz kluczowe pliki wejściowe tego Workspace",
            promptAr: "ارسم خريطة للبنية العامة والوحدات الأساسية وملفات الدخول الرئيسية في مساحة العمل هذه",
            promptUk: "Окресли загальну архітектуру, ключові модулі та головні точки входу цього робочого простору",
            promptHe: "מפה את הארכיטקטורה הכללית, מודולי הליבה וקובצי הכניסה המרכזיים בסביבת עבודה זו",
            promptMs: "Sila petakan seni bina keseluruhan, modul teras dan fail titik masuk utama ruang kerja ini",
            requiresDirtyFiles: false
        ),
        PromptSpec(
            id: "ws_bug", svgKey: "prompt_bug", tintName: "coral", tint: tintCoral,
            titleZh: "定位排查 Bug", titleZhHant: "定位排查 Bug", titleEn: "Debug Root Cause", titleJa: "バグ原因調査", titleTr: "Hata Ayıkla",
            titleVi: "Tìm nguyên nhân Bug", titleKo: "버그 원인 추적", titlePtBR: "Depurar Causa Raiz",
            titleRu: "Найти причину бага", titleEs: "Depurar causa raíz", titleDe: "Ursache debuggen",
            titleFr: "Déboguer la cause", titleId: "Debug Akar Masalah", titleTh: "ไล่หาต้นตอ Bug",
            titleIt: "Debug causa radice", titlePl: "Znajdź przyczynę błędu", titleAr: "تشخيص السبب الجذري", titleUk: "Знайти першопричину", titleHe: "איתור שורש התקלה", titleMs: "Nyahpepijat Punca Utama",
            subZh: "结合代码与日志追查根因", subZhHant: "結合程式碼與日誌追查根因", subEn: "Trace root cause from code & logs", subJa: "コードとログから根本原因特定", subTr: "Kod ve günlüklerden kök nedeni bul",
            subVi: "Truy tìm nguyên nhân gốc từ mã và nhật ký", subKo: "코드와 로그로 근본 원인 추적", subPtBR: "Rastreie a causa raiz em código e logs",
            subRu: "Поиск первопричины в коде и логах", subEs: "Rastrea la causa en código y logs", subDe: "Ursache in Code & Logs verfolgen",
            subFr: "Remonter la cause dans code et logs", subId: "Lacak akar masalah dari kode & log", subTh: "แกะรอยสาเหตุหลักจากโค้ดและล็อก",
            subIt: "Traccia la causa radice da codice e log", subPl: "Wyśledź przyczynę w kodzie i logach", subAr: "تتبّع السبب الجذري في الكود والسجلات", subUk: "Вистежити першопричину в коді й логах", subHe: "איתור שורש התקלה מהקוד והלוגים", subMs: "Jejak punca utama daripada kod & log",
            promptZh: "请帮我排查并定位以下问题的根因，先分析再给修复方案：",
            promptZhHant: "請幫我排查並定位以下問題的根因，先分析再給修復方案：",
            promptEn: "Please investigate and find the root cause of this issue before proposing a fix: ",
            promptJa: "以下の問題の根本原因を分析し、修正案を提示してください：",
            promptTr: "Lütfen çözüm önermeden önce şu sorunun kök nedenini araştırıp analiz et: ",
            promptVi: "Hãy điều tra và tìm nguyên nhân gốc của sự cố sau trước khi đề xuất bản sửa lỗi: ",
            promptKo: "수정안을 제안하기 전에 다음 문제의 근본 원인을 먼저 조사하고 분석해 주세요: ",
            promptPtBR: "Investigue e encontre a causa raiz deste problema antes de propor uma correção: ",
            promptRu: "Исследуй и найди первопричину этой проблемы, прежде чем предлагать исправление: ",
            promptEs: "Investiga y encuentra la causa raíz de este problema antes de proponer una corrección: ",
            promptDe: "Untersuche dieses Problem und ermittle die Ursache, bevor du einen Fix vorschlägst: ",
            promptFr: "Investigue et identifie la cause racine de ce problème avant de proposer un correctif : ",
            promptId: "Selidiki dan temukan akar penyebab masalah ini sebelum mengusulkan perbaikan: ",
            promptTh: "ช่วยตรวจสอบและหาสาเหตุหลักของปัญหานี้ก่อนเสนอแนวทางแก้ไข: ",
            promptIt: "Indaga e trova la causa principale di questo problema prima di proporre una correzione: ",
            promptPl: "Zbadaj i znajdź pierwotną przyczynę tego problemu, zanim zaproponujesz poprawkę: ",
            promptAr: "ابحث وحدّد السبب الجذري لهذه المشكلة قبل اقتراح الحل: ",
            promptUk: "Досліди та знайди першопричину цієї проблеми, перш ніж пропонувати виправлення: ",
            promptHe: "חקור ואתר את סיבת השורש של תקלה זו לפני הצעת תיקון: ",
            promptMs: "Sila siasat dan kenal pasti punca utama isu ini sebelum mencadangkan pembaikan: ",
            requiresDirtyFiles: false
        ),
        PromptSpec(
            id: "ws_refactor", svgKey: "prompt_refactor", tintName: "teal", tint: tintTeal,
            titleZh: "代码优化重构", titleZhHant: "程式碼最佳化重構", titleEn: "Refactor & Polish", titleJa: "最適化・改善", titleTr: "Kodu İyileştir",
            titleVi: "Tái cấu trúc mã", titleKo: "코드 리팩터링", titlePtBR: "Refatorar Código",
            titleRu: "Рефакторинг кода", titleEs: "Refactorizar código", titleDe: "Code refaktorieren",
            titleFr: "Refactoriser", titleId: "Refaktor Kode", titleTh: "รีแฟกเตอร์โค้ด",
            titleIt: "Refactoring codice", titlePl: "Refaktoryzacja kodu", titleAr: "إعادة هيكلة الكود", titleUk: "Рефакторинг коду", titleHe: "ריפקטורינג קוד", titleMs: "Refaktor Kod",
            subZh: "提升可读性、性能与稳定性", subZhHant: "提升可讀性、效能與穩定性", subEn: "Improve clarity, speed & stability", subJa: "可読性・性能・安定性を改善", subTr: "Okunabilirlik, hız ve kararlılığı artır",
            subVi: "Cải thiện độ rõ ràng, hiệu năng và ổn định", subKo: "가독성, 성능 및 안정성 개선", subPtBR: "Melhore clareza, velocidade e estabilidade",
            subRu: "Читаемость, скорость и надёжность", subEs: "Mejora claridad, velocidad y estabilidad", subDe: "Klarheit, Tempo & Stabilität steigern",
            subFr: "Clarté, performances et stabilité", subId: "Tingkatkan kejelasan, kecepatan & stabilitas", subTh: "เพิ่มความอ่านง่าย ความเร็ว และเสถียรภาพ",
            subIt: "Migliora chiarezza, velocità e stabilità", subPl: "Popraw czytelność, wydajność i stabilność", subAr: "تحسين الوضوح والسرعة والاستقرار", subUk: "Покращити читабельність, швидкість і стабільність", subHe: "שיפור בהירות, מהירות ויציבות", subMs: "Tingkatkan kejelasan, kelajuan & kestabilan",
            promptZh: "请分析当前模块可优化的设计点，给出轻量低侵入的重构方案：",
            promptZhHant: "請分析目前模組可最佳化的設計點，給出輕量低侵入的重構方案：",
            promptEn: "Please identify improvements in the current module and propose a low-impact refactor: ",
            promptJa: "現在のモジュールの改善点を分析し、低侵襲なリファクタ案を提案してください：",
            promptTr: "Lütfen mevcut modüldeki iyileştirme noktalarını belirle ve düşük riskli bir refactor planı öner: ",
            promptVi: "Hãy phân tích các điểm có thể tối ưu trong mô-đun hiện tại và đề xuất phương án tái cấu trúc ít xâm lấn: ",
            promptKo: "현재 모듈에서 개선할 설계 포인트를 분석하고 영향이 적은 리팩터링 방안을 제안해 주세요: ",
            promptPtBR: "Identifique pontos de melhoria no módulo atual e proponha uma refatoração de baixo impacto: ",
            promptRu: "Найди точки улучшения в текущем модуле и предложи аккуратный рефакторинг: ",
            promptEs: "Identifica mejoras en el módulo actual y propón una refactorización de bajo impacto: ",
            promptDe: "Identifiziere Verbesserungen im aktuellen Modul und schlage ein schonendes Refactoring vor: ",
            promptFr: "Identifie les améliorations possibles dans le module actuel et propose une refactorisation à faible impact : ",
            promptId: "Identifikasi titik perbaikan di modul saat ini dan usulkan refaktor ringan berdampak rendah: ",
            promptTh: "ช่วยวิเคราะห์จุดที่ปรับปรุงได้ในโมดูลปัจจุบันและเสนอแผนรีแฟกเตอร์ที่กระทบน้อย: ",
            promptIt: "Individua i miglioramenti possibili nel modulo corrente e proponi un refactoring a basso impatto: ",
            promptPl: "Wskaż obszary do poprawy w bieżącym module i zaproponuj lekki refaktoring o niskim wpływie: ",
            promptAr: "حدّد نقاط التحسين في الوحدة الحالية واقترح إعادة هيكلة خفيفة ومنخفضة الأثر: ",
            promptUk: "Визнач точки покращення в поточному модулі та запропонуй легкий рефакторинг із мінімальним впливом: ",
            promptHe: "זהה נקודות לשיפור במודול הנוכחי והצע ריפקטורינג קל ובעל השפעה נמוכה: ",
            promptMs: "Sila kenal pasti ruang penambahbaikan dalam modul semasa dan cadangkan refaktor berimpak rendah: ",
            requiresDirtyFiles: false
        ),
        PromptSpec(
            id: "ws_tests", svgKey: "prompt_tests", tintName: "emerald", tint: tintEmerald,
            titleZh: "补全单元测试", titleZhHant: "補齊單元測試", titleEn: "Add Unit Tests", titleJa: "単体テスト追加", titleTr: "Birim Testi Ekle",
            titleVi: "Thêm Unit Test", titleKo: "단위 테스트 추가", titlePtBR: "Adicionar Testes",
            titleRu: "Добавить тесты", titleEs: "Añadir pruebas", titleDe: "Unit-Tests ergänzen",
            titleFr: "Ajouter des tests", titleId: "Tambah Unit Test", titleTh: "เพิ่ม Unit Test",
            titleIt: "Aggiungi test", titlePl: "Dodaj testy", titleAr: "إضافة اختبارات", titleUk: "Додати тести", titleHe: "הוספת בדיקות", titleMs: "Tambah Ujian Unit",
            subZh: "覆盖核心路径与边界条件", subZhHant: "覆蓋核心路徑與邊界條件", subEn: "Cover core flows & edge cases", subJa: "主要経路と境界ケースを網羅", subTr: "Ana akışları ve uç durumları kapsa",
            subVi: "Bao phủ luồng chính và trường hợp biên", subKo: "핵심 경로와 경계 조건 커버", subPtBR: "Cubra fluxos principais e casos de borda",
            subRu: "Основные сценарии и крайние случаи", subEs: "Cubre flujos clave y casos límite", subDe: "Kernpfade & Grenzfälle abdecken",
            subFr: "Couvrir flux clés et cas limites", subId: "Cakup alur utama & kasus tepi", subTh: "ครอบคลุมเส้นทางหลักและกรณีขอบเขต",
            subIt: "Copri flussi chiave e casi limite", subPl: "Pokryj główne ścieżki i przypadki brzegowe", subAr: "تغطية المسارات الأساسية والحالات الحدية", subUk: "Покрити основні сценарії та граничні випадки", subHe: "כיסוי זרימות ליבה ומקרי קצה", subMs: "Liputi aliran teras & kes sempadan",
            promptZh: "请为以下模块补充单元测试，重点覆盖异常分支与边界情况：",
            promptZhHant: "請為以下模組補充單元測試，重點覆蓋異常分支與邊界情況：",
            promptEn: "Please add high-value unit tests focusing on edge cases and error paths for: ",
            promptJa: "以下のモジュールに異常系・境界条件を重視した単体テストを追加してください：",
            promptTr: "Lütfen şu modül için özellikle hata yolları ve uç durumları kapsayan birim testleri ekle: ",
            promptVi: "Hãy bổ sung các bài kiểm thử đơn vị tập trung vào nhánh lỗi và trường hợp biên cho: ",
            promptKo: "다음 모듈에 예외 분기와 경계 조건을 중심으로 한 단위 테스트를 추가해 주세요: ",
            promptPtBR: "Adicione testes unitários focando em caminhos de erro e casos de borda para: ",
            promptRu: "Добавь полезные модульные тесты с упором на крайние случаи и ветки ошибок для: ",
            promptEs: "Añade pruebas unitarias de alto valor enfocadas en casos límite y rutas de error para: ",
            promptDe: "Ergänze gezielte Unit-Tests mit Fokus auf Grenzfälle und Fehlerpfade für: ",
            promptFr: "Ajoute des tests unitaires pertinents ciblant les cas limites et les chemins d'erreur pour : ",
            promptId: "Tambahkan unit test bernilai tinggi yang berfokus pada kasus tepi dan jalur error untuk: ",
            promptTh: "ช่วยเพิ่ม Unit Test ที่เน้นกรณีขอบเขตและเส้นทางข้อผิดพลาดสำหรับโมดูลต่อไปนี้: ",
            promptIt: "Aggiungi test unitari mirati ai casi limite e ai percorsi di errore per: ",
            promptPl: "Dodaj wartościowe testy jednostkowe skupione na przypadkach brzegowych i ścieżkach błędów dla: ",
            promptAr: "أضف اختبارات وحدة عالية القيمة تركّز على الحالات الحدية ومسارات الأخطاء لـ: ",
            promptUk: "Додай якісні юніт-тести з акцентом на граничні випадки та шляхи помилок для: ",
            promptHe: "הוסף בדיקות יחידה בעלות ערך גבוה המתמקדות במקרי קצה ובנתיבי שגיאה עבור: ",
            promptMs: "Sila tambah ujian unit bernilai tinggi yang memfokuskan kes sempadan dan laluan ralat bagi: ",
            requiresDirtyFiles: false
        ),
        PromptSpec(
            id: "ws_git_log", svgKey: "prompt_git_log", tintName: "cyan", tint: tintCyan,
            titleZh: "速览近期提交", titleZhHant: "速覽近期提交", titleEn: "Recent Commits", titleJa: "直近コミット要約", titleTr: "Son Commit'ler",
            titleVi: "Commit gần đây", titleKo: "최근 커밋 요약", titlePtBR: "Commits Recentes",
            titleRu: "Недавние коммиты", titleEs: "Commits recientes", titleDe: "Letzte Commits",
            titleFr: "Commits récents", titleId: "Commit Terbaru", titleTh: "สรุป Commit ล่าสุด",
            titleIt: "Commit recenti", titlePl: "Ostatnie commity", titleAr: "أحدث Commits", titleUk: "Останні коміти", titleHe: "Commits אחרונים", titleMs: "Commit Terkini",
            subZh: "总结最近变更与影响范围", subZhHant: "總結最近變更與影響範圍", subEn: "Recap recent git log & blast radius", subJa: "最近の変更点と影響範囲を把握", subTr: "Son git log ve etki alanını özetle",
            subVi: "Tóm tắt git log gần đây và phạm vi ảnh hưởng", subKo: "최근 git log와 영향 범위 요약", subPtBR: "Resuma o git log recente e seu impacto",
            subRu: "Обзор git log и зоны влияния", subEs: "Resume el git log reciente y su impacto", subDe: "Aktuelles git log & Auswirkung prüfen",
            subFr: "Résumé du git log et zone d'impact", subId: "Ringkas git log terbaru & dampaknya", subTh: "สรุป git log ล่าสุดและขอบเขตผลกระทบ",
            subIt: "Riassumi git log recente e impatto", subPl: "Podsumuj ostatni git log i zakres wpływu", subAr: "ملخص git log الحديث ونطاق الأثر", subUk: "Огляд останнього git log і зони впливу", subHe: "סיכום git log אחרון וטווח ההשפעה", subMs: "Ringkasan git log terkini & skop kesan",
            promptZh: "请结合最近的 git log 梳理近期核心改动，并评估影响范围：",
            promptZhHant: "請結合最近的 git log 梳理近期核心變更，並評估影響範圍：",
            promptEn: "Please summarize recent key commits from git log and assess their impact area: ",
            promptJa: "最近の git log から主な変更点を要約し、影響範囲を評価してください：",
            promptTr: "Lütfen son git log kayıtlarındaki önemli commit'leri özetle ve etki alanlarını değerlendir: ",
            promptVi: "Hãy tóm tắt các commit quan trọng gần đây từ git log và đánh giá phạm vi ảnh hưởng: ",
            promptKo: "최근 git log를 바탕으로 주요 변경 사항을 요약하고 영향 범위를 평가해 주세요: ",
            promptPtBR: "Resuma os commits mais relevantes do git log recente e avalie a área de impacto: ",
            promptRu: "Кратко разбери ключевые недавние коммиты из git log и оцени область их влияния: ",
            promptEs: "Resume los commits recientes más relevantes de git log y evalúa su área de impacto: ",
            promptDe: "Fasse die wichtigsten aktuellen Commits aus git log zusammen und bewerte ihre Auswirkungen: ",
            promptFr: "Résume les principaux commits récents de git log et évalue leur périmètre d'impact : ",
            promptId: "Ringkas commit penting terbaru dari git log dan evaluasi area dampaknya: ",
            promptTh: "ช่วยสรุป commit สำคัญล่าสุดจาก git log และประเมินขอบเขตผลกระทบ: ",
            promptIt: "Riassumi i commit principali recenti dal git log e valuta l'area di impatto: ",
            promptPl: "Podsumuj kluczowe ostatnie commity z git log i oceń ich obszar wpływu: ",
            promptAr: "لخّص أهم التغييرات الأخيرة من git log وقيّم نطاق تأثيرها: ",
            promptUk: "Підсумуй останні ключові коміти з git log і оціни зону їхнього впливу: ",
            promptHe: "סכם את ה-commits המרכזיים האחרונים מ-git log והערך את טווח ההשפעה שלהם: ",
            promptMs: "Sila rumuskan commit utama terkini daripada git log dan nilaikan skop kesannya: ",
            requiresDirtyFiles: false
        ),
        PromptSpec(
            id: "ws_security", svgKey: "prompt_security", tintName: "amber", tint: tintAmber,
            titleZh: "安全隐患体检", titleZhHant: "安全隱患體檢", titleEn: "Security Audit", titleJa: "セキュリティ点検", titleTr: "Güvenlik Denetimi",
            titleVi: "Kiểm tra bảo mật", titleKo: "보안 취약점 점검", titlePtBR: "Auditoria de Segurança",
            titleRu: "Аудит безопасности", titleEs: "Auditoría de seguridad", titleDe: "Sicherheitsprüfung",
            titleFr: "Audit sécurité", titleId: "Audit Keamanan", titleTh: "ตรวจความปลอดภัย",
            titleIt: "Audit sicurezza", titlePl: "Audyt bezpieczeństwa", titleAr: "تدقيق الأمان", titleUk: "Аудит безпеки", titleHe: "ביקורת אבטחה", titleMs: "Audit Keselamatan",
            subZh: "排查权限、输入与异常兜底", subZhHant: "排查權限、輸入與異常兜底", subEn: "Audit auth, inputs & error handling", subJa: "権限・入力検証・例外処理を確認", subTr: "Yetki, girdi ve hata yönetimini denetle",
            subVi: "Rà soát quyền, đầu vào và xử lý ngoại lệ", subKo: "권한, 입력 검증 및 예외 처리 점검", subPtBR: "Verifique permissões, entradas e erros",
            subRu: "Права доступа, валидация и ошибки", subEs: "Revisa permisos, entradas y errores", subDe: "Auth, Eingaben & Fehlerbehandlung prüfen",
            subFr: "Droits, entrées et gestion d'erreurs", subId: "Audit autentikasi, input & error", subTh: "ตรวจสิทธิ์ อินพุต และการจัดการข้อผิดพลาด",
            subIt: "Verifica permessi, input e gestione errori", subPl: "Sprawdź uprawnienia, dane wejściowe i błędy", subAr: "فحص المصادقة والمدخلات ومعالجة الأخطاء", subUk: "Перевірити права, валідацію й обробку помилок", subHe: "ביקורת הרשאות, קלטים וטיפול בשגיאות", subMs: "Audit pengesahan, input & pengendalian ralat",
            promptZh: "请对当前工作区关键链路做一次轻量安全与健壮性检查：",
            promptZhHant: "請對目前工作區關鍵鏈路做一次輕量安全與強健性檢查：",
            promptEn: "Please perform a lightweight security and resilience audit on the critical paths here: ",
            promptJa: "このワークスペースの重要経路について軽量なセキュリティ・堅牢性チェックを行ってください：",
            promptTr: "Lütfen bu çalışma alanındaki kritik akışlar üzerinde hafif bir güvenlik ve dayanıklılık denetimi yap: ",
            promptVi: "Hãy thực hiện kiểm tra nhanh về bảo mật và độ ổn định trên các luồng quan trọng tại đây: ",
            promptKo: "이 워크스페이스의 핵심 경로에 대해 가벼운 보안 및 안정성 점검을 수행해 주세요: ",
            promptPtBR: "Faça uma auditoria leve de segurança e resiliência nos fluxos críticos deste workspace: ",
            promptRu: "Проведи лёгкий аудит безопасности и устойчивости критических путей в этом проекте: ",
            promptEs: "Realiza una auditoría ligera de seguridad y resiliencia en las rutas críticas de este espacio de trabajo: ",
            promptDe: "Führe eine schlanke Sicherheits- und Robustheitsprüfung der kritischen Pfade hier durch: ",
            promptFr: "Effectue un audit léger de sécurité et de résilience sur les chemins critiques de cet espace de travail : ",
            promptId: "Lakukan audit keamanan dan ketahanan ringan pada alur kritis di workspace ini: ",
            promptTh: "ช่วยตรวจสอบความปลอดภัยและความทนทานเบื้องต้นในเส้นทางหลักของ Workspace นี้: ",
            promptIt: "Esegui un rapido audit di sicurezza e resilienza sui percorsi critici di questo Workspace: ",
            promptPl: "Przeprowadź lekki audyt bezpieczeństwa i odporności krytycznych ścieżek w tym Workspace: ",
            promptAr: "نفّذ تدقيقًا خفيفًا للأمان والاعتمادية على المسارات الحرجة في مساحة العمل هذه: ",
            promptUk: "Проведи легкий аудит безпеки й надійності критичних шляхів у цьому робочому просторі: ",
            promptHe: "בצע ביקורת קלה של אבטחה ועמידות על הנתיבים הקריטיים בסביבת עבודה זו: ",
            promptMs: "Sila jalankan audit keselamatan dan daya tahan ringan pada laluan kritikal di ruang kerja ini: ",
            requiresDirtyFiles: false
        ),
        PromptSpec(
            id: "ws_changelog", svgKey: "prompt_changelog", tintName: "blue", tint: tintBlue,
            titleZh: "生成变更说明", titleZhHant: "產生變更說明", titleEn: "Draft Changelog", titleJa: "変更履歴を作成", titleTr: "Değişiklik Notu",
            titleVi: "Tạo Changelog", titleKo: "변경 내역 작성", titlePtBR: "Gerar Changelog",
            titleRu: "Составить Changelog", titleEs: "Redactar Changelog", titleDe: "Changelog erstellen",
            titleFr: "Rédiger Changelog", titleId: "Buat Changelog", titleTh: "ร่าง Changelog",
            titleIt: "Scrivi Changelog", titlePl: "Utwórz Changelog", titleAr: "صياغة Changelog", titleUk: "Скласти Changelog", titleHe: "יצירת Changelog", titleMs: "Jana Changelog",
            subZh: "整理发版日志或 PR 描述", subZhHant: "整理發版日誌或 PR 描述", subEn: "Write release notes or PR summary", subJa: "リリースノートや PR 概要を整形", subTr: "Sürüm notu veya PR özeti hazırla",
            subVi: "Viết ghi chú phát hành hoặc tóm tắt PR", subKo: "릴리스 노트 또는 PR 요약 작성", subPtBR: "Escreva notas de versão ou resumo de PR",
            subRu: "Заметки к релизу или описание PR", subEs: "Notas de versión o resumen de PR", subDe: "Release Notes oder PR-Text schreiben",
            subFr: "Notes de version ou résumé de PR", subId: "Susun catatan rilis atau ringkasan PR", subTh: "สรุปบันทึกเวอร์ชันหรือคำอธิบาย PR",
            subIt: "Note di rilascio o riepilogo PR", subPl: "Opis wydania lub podsumowanie PR", subAr: "ملاحظات الإصدار أو ملخص PR", subUk: "Нотатки до релізу або опис PR", subHe: "הערות גרסה או סיכום PR", subMs: "Tulis nota keluaran atau ringkasan PR",
            promptZh: "请基于当前分支近期改动，整理一份简洁清晰的变更说明：",
            promptZhHant: "請基於目前分支近期變更，整理一份簡潔清晰的變更說明：",
            promptEn: "Please draft clear, concise release notes or a PR summary from recent branch changes: ",
            promptJa: "現在のブランチの直近変更から簡潔な変更履歴・PR説明を作成してください：",
            promptTr: "Lütfen mevcut branch'teki son değişikliklere dayanarak net ve özlü bir sürüm notu veya PR özeti hazırla: ",
            promptVi: "Hãy soạn ghi chú phát hành hoặc tóm tắt PR ngắn gọn, rõ ràng từ các thay đổi gần đây trên nhánh hiện tại: ",
            promptKo: "현재 브랜치의 최근 변경 사항을 바탕으로 간결한 릴리스 노트 또는 PR 요약을 작성해 주세요: ",
            promptPtBR: "Redija notas de versão ou um resumo de PR claro e conciso a partir das alterações recentes desta branch: ",
            promptRu: "Подготовь краткие и понятные заметки к релизу или описание PR по последним изменениям ветки: ",
            promptEs: "Redacta notas de versión o un resumen de PR claro y conciso con los cambios recientes de esta rama: ",
            promptDe: "Erstelle klare, prägnante Release Notes oder eine PR-Zusammenfassung aus den letzten Branch-Änderungen: ",
            promptFr: "Rédige des notes de version ou un résumé de PR clair et concis à partir des changements récents de cette branche : ",
            promptId: "Susun catatan rilis atau ringkasan PR yang jelas dan ringkas dari perubahan terbaru di branch ini: ",
            promptTh: "ช่วยร่างบันทึกการเปลี่ยนแปลงหรือสรุป PR ที่กระชับและชัดเจนจากการแก้ไขล่าสุดใน branch นี้: ",
            promptIt: "Redigi note di rilascio o un riepilogo PR chiaro e conciso dalle modifiche recenti di questo Branch: ",
            promptPl: "Przygotuj przejrzysty opis wydania lub podsumowanie PR na podstawie ostatnich zmian w tej gałęzi: ",
            promptAr: "اكتب ملاحظات إصدار واضحة وموجزة أو ملخص PR من التغييرات الأخيرة في هذا Branch: ",
            promptUk: "Склади чіткі й лаконічні нотатки до релізу або опис PR за останніми змінами в цій гілці: ",
            promptHe: "נסח הערות גרסה ברורות ותמציתיות או סיכום PR מהשינויים האחרונים ב-Branch זה: ",
            promptMs: "Sila draf nota keluaran yang jelas dan ringkas atau ringkasan PR daripada perubahan terkini cabang ini: ",
            requiresDirtyFiles: false
        )
    ]

    static var allPromptPool: [PromptSpec] {
        pureChatPromptPool + workspacePromptPool
    }

    static let svgPaths: [String: String] = [
        // 9 大系统核心斜杠命令
        "slash_plan": "M 8 4.5 L 16 4.5 C 17.1 4.5 18 5.4 18 6.5 L 18 19 C 18 20.1 17.1 21 16 21 L 8 21 C 6.9 21 6 20.1 6 19 L 6 6.5 C 6 5.4 6.9 4.5 8 4.5 Z M 9.5 3 L 14.5 3 L 14.5 6 L 9.5 6 Z M 9 11 L 10.6 12.6 L 13.5 9.7 M 9 16 L 15 16",
        "slash_grill": "M 4 6.5 C 4 5.1 5.1 4 6.5 4 L 14.5 4 C 15.9 4 17 5.1 17 6.5 L 17 11.5 C 17 12.9 15.9 14 14.5 14 L 9 14 L 5.5 16.8 L 5.5 14 C 4.6 13.5 4 12.6 4 11.5 Z M 17 9.5 L 18 9.5 C 19.1 9.5 20 10.4 20 11.5 L 20 16 C 20 17.1 19.1 18 18 18 L 17.5 18 L 17.5 20.5 L 14.3 18 L 11 18",
        "slash_boost": "M 13.2 2.5 L 5.2 13 L 11.6 13 L 10.4 21.5 L 18.8 11 L 12.4 11 Z",
        "slash_goal": "M 12 3.5 C 16.7 3.5 20.5 7.3 20.5 12 C 20.5 16.7 16.7 20.5 12 20.5 C 7.3 20.5 3.5 16.7 3.5 12 C 3.5 7.3 7.3 3.5 12 3.5 Z M 12 7.5 C 14.5 7.5 16.5 9.5 16.5 12 C 16.5 14.5 14.5 16.5 12 16.5 C 9.5 16.5 7.5 14.5 7.5 12 C 7.5 9.5 9.5 7.5 12 7.5 Z M 12 10.8 C 12.7 10.8 13.2 11.3 13.2 12 C 13.2 12.7 12.7 13.2 12 13.2 C 11.3 13.2 10.8 12.7 10.8 12 C 10.8 11.3 11.3 10.8 12 10.8 Z",
        "slash_teamwork": "M 12 3.5 C 13.6 3.5 14.8 4.7 14.8 6.3 C 14.8 7.9 13.6 9.1 12 9.1 C 10.4 9.1 9.2 7.9 9.2 6.3 C 9.2 4.7 10.4 3.5 12 3.5 Z M 5.8 15 C 7.2 15 8.3 16.1 8.3 17.5 C 8.3 18.9 7.2 20 5.8 20 C 4.4 20 3.3 18.9 3.3 17.5 C 3.3 16.1 4.4 15 5.8 15 Z M 18.2 15 C 19.6 15 20.7 16.1 20.7 17.5 C 20.7 18.9 19.6 20 18.2 20 C 16.8 20 15.7 18.9 15.7 17.5 C 15.7 16.1 16.8 15 18.2 15 Z M 10.4 8.8 L 7.2 15.2 M 13.6 8.8 L 16.8 15.2 M 8.3 17.5 L 15.7 17.5",
        "slash_swarm": "M 12 3 L 16.2 5.4 L 16.2 10.2 L 12 12.6 L 7.8 10.2 L 7.8 5.4 Z M 7.8 10.2 L 12 12.6 L 12 17.4 L 7.8 19.8 L 3.6 17.4 L 3.6 12.6 Z M 16.2 10.2 L 20.4 12.6 L 20.4 17.4 L 16.2 19.8 L 12 17.4 L 12 12.6 Z",
        "slash_workflow": "M 4 5.5 C 4 4.7 4.7 4 5.5 4 L 9.5 4 C 10.3 4 11 4.7 11 5.5 L 11 8.5 C 11 9.3 10.3 10 9.5 10 L 5.5 10 C 4.7 10 4 9.3 4 8.5 Z M 13 15.5 C 13 14.7 13.7 14 14.5 14 L 18.5 14 C 19.3 14 20 14.7 20 15.5 L 20 18.5 C 20 19.3 19.3 20 18.5 20 L 14.5 20 C 13.7 20 13 19.3 13 18.5 Z M 11 7 L 15.5 7 C 16.3 7 16.5 7.5 16.5 8.5 L 16.5 14 M 7.5 10 L 7.5 15.5 C 7.5 16.5 8.2 17 9 17 L 13 17",
        "slash_learn": "M 9 17.5 L 15 17.5 M 9.8 20.5 L 14.2 20.5 M 9.5 14.5 C 7.2 13.2 6 11 6 8.8 C 6 5.5 8.7 3 12 3 C 15.3 3 18 5.5 18 8.8 C 18 11 16.8 13.2 14.5 14.5 L 14.5 15.5 L 9.5 15.5 Z",
        "slash_automation": "M 12 4 C 16.4 4 20 7.6 20 12 C 20 16.4 16.4 20 12 20 C 7.6 20 4 16.4 4 12 C 4 9.4 5.2 7.1 7.2 5.6 M 4.2 5.2 L 7.6 5.2 L 7.6 8.6 M 12 7.5 L 12 12 L 15.2 13.8",
        // 技能专属图标：模块化拼图徽章（替代旧 </> 代码括号）
        "slash_skill": "M 6.2 7.2 L 9.2 7.2 C 7.6 3.4 14.0 3.4 12.4 7.2 L 15.4 7.2 C 16.2 7.2 16.8 7.8 16.8 8.6 L 16.8 11.6 C 20.6 10.0 20.6 16.4 16.8 14.8 L 16.8 17.8 C 16.8 18.6 16.2 19.2 15.4 19.2 L 6.2 19.2 C 5.4 19.2 4.8 18.6 4.8 17.8 L 4.8 8.6 C 4.8 7.8 5.4 7.2 6.2 7.2 Z",
        "custom_pin": "M 9 4 L 15 4 L 14.2 10 L 17.2 12.8 L 17.2 14.5 L 6.8 14.5 L 6.8 12.8 L 9.8 10 Z M 12 14.5 L 12 20.5",
        "shuffle_refresh": "M 4 7.5 L 8.2 7.5 C 10.2 7.5 11.4 9.2 12.4 11.2 L 13.2 12.8 C 14.2 14.8 15.4 16.5 17.4 16.5 L 20 16.5 M 17.5 14 L 20 16.5 L 17.5 19 M 4 16.5 L 8.2 16.5 C 9.6 16.5 10.6 15.6 11.4 14.3 M 13.8 9.7 C 14.6 8.4 15.6 7.5 17.4 7.5 L 20 7.5 M 17.5 5 L 20 7.5 L 17.5 10",

        // 8 项纯对话场景指令
        "prompt_fact_check": "M 12 3.5 C 16.7 3.5 20.5 7.3 20.5 12 C 20.5 16.7 16.7 20.5 12 20.5 C 7.3 20.5 3.5 16.7 3.5 12 C 3.5 7.3 7.3 3.5 12 3.5 Z M 3.8 12 L 20.2 12 M 12 3.5 C 14.4 6 15.6 8.8 15.6 12 C 15.6 15.2 14.4 18 12 20.5 C 9.6 18 8.4 15.2 8.4 12 C 8.4 8.8 9.6 6 12 3.5 Z",
        "prompt_draft": "M 15.8 4.2 L 19.8 8.2 L 9.2 18.8 L 4.5 19.5 L 5.2 14.8 Z M 13.4 6.6 L 17.4 10.6 M 13.5 19.5 L 20 19.5",
        "prompt_compare": "M 12 4 L 12 19.5 M 8 19.5 L 16 19.5 M 5 7.5 L 19 7.5 M 6.2 7.5 L 3.8 13.2 C 4.5 14.4 7.9 14.4 8.6 13.2 Z M 17.8 7.5 L 15.4 13.2 C 16.1 14.4 19.5 14.4 20.2 13.2 Z",
        "prompt_digest": "M 5.5 3.5 L 14.5 3.5 L 18.5 7.5 L 18.5 20.5 L 5.5 20.5 Z M 14.5 3.5 L 14.5 7.5 L 18.5 7.5 M 8.5 11.5 L 15.5 11.5 M 8.5 15 L 15.5 15 M 8.5 18 L 12.2 18",
        "prompt_research": "M 12 3.5 C 16.7 3.5 20.5 7.3 20.5 12 C 20.5 16.7 16.7 20.5 12 20.5 C 7.3 20.5 3.5 16.7 3.5 12 C 3.5 7.3 7.3 3.5 12 3.5 Z M 15.6 8.4 L 13.6 13.6 L 8.4 15.6 L 10.4 10.4 Z",
        "prompt_brainstorm": "M 4.5 6.5 L 6.3 8.3 L 9.5 5.1 M 12 7 L 19.5 7 M 4.5 12 L 6.3 13.8 L 9.5 10.6 M 12 12.5 L 19.5 12.5 M 4.5 17.5 L 6.3 19.3 L 9.5 16.1 M 12 18 L 17 18",
        "prompt_translate": "M 4 6.5 L 11.5 6.5 M 7.8 4.2 L 7.8 6.5 M 9.8 6.5 C 9.2 9.8 7.2 12.4 4.5 14 M 6.2 9.2 C 7.5 11 9.3 12.6 11.2 13.6 M 13.2 19.5 L 16.4 11 L 19.6 19.5 M 14.3 16.8 L 18.5 16.8",
        "prompt_notes": "M 4.5 5.5 L 19.5 5.5 L 19.5 9.5 L 4.5 9.5 Z M 6.5 9.5 L 6.5 18.5 C 6.5 19.3 7.2 20 8 20 L 16 20 C 16.8 20 17.5 19.3 17.5 18.5 L 17.5 9.5 M 9.5 13.5 L 14.5 13.5 M 9.5 16.5 L 13 16.5",

        // 8 项代码工作区场景指令
        "prompt_git_diff": "M 10.5 4.2 C 14 4.2 16.8 7 16.8 10.5 C 16.8 14 14 16.8 10.5 16.8 C 7 16.8 4.2 14 4.2 10.5 C 4.2 7 7 4.2 10.5 4.2 Z M 15.2 15.2 L 20 20 M 8.3 10.5 L 12.7 10.5 M 10.5 8.3 L 10.5 12.7",
        "prompt_arch": "M 12 3.8 L 20 8 L 12 12.2 L 4 8 Z M 4 12.2 L 12 16.4 L 20 12.2 M 4 16.2 L 12 20.4 L 20 16.2",
        "prompt_bug": "M 9 7.5 L 9 6.5 C 9 4.8 10.3 3.5 12 3.5 C 13.7 3.5 15 4.8 15 6.5 L 15 7.5 M 8.5 7.5 L 15.5 7.5 C 16.9 7.5 18 8.6 18 10 L 18 14 C 18 17.3 15.3 20 12 20 C 8.7 20 6 17.3 6 14 L 6 10 C 6 8.6 7.1 7.5 8.5 7.5 Z M 12 10.8 L 12 20 M 6 10.5 L 3 9 M 6 14 L 2.8 14 M 18 10.5 L 21 9 M 18 14 L 21.2 14",
        "prompt_refactor": "M 4.5 19.5 L 15.5 8.5 M 14.2 6.8 L 17.2 9.8 M 12 3.2 L 12 5.5 M 18.5 12 L 20.8 12 M 17.5 4.5 L 19 3 M 18.5 6.5 L 19.8 5.2 M 7 5 L 7.7 7.1 L 9.8 7.8 L 7.7 8.5 L 7 10.6 L 6.3 8.5 L 4.2 7.8 L 6.3 7.1 Z",
        "prompt_tests": "M 9.2 3.5 L 14.8 3.5 M 10.2 3.5 L 10.2 9.2 L 5.4 17.8 C 4.8 18.9 5.6 20.2 6.8 20.2 L 17.2 20.2 C 18.4 20.2 19.2 18.9 18.6 17.8 L 13.8 9.2 L 13.8 3.5 M 7.6 15.2 L 16.4 15.2",
        "prompt_git_log": "M 7 4 C 8.4 4 9.5 5.1 9.5 6.5 C 9.5 7.9 8.4 9 7 9 C 5.6 9 4.5 7.9 4.5 6.5 C 4.5 5.1 5.6 4 7 4 Z M 7 15 C 8.4 15 9.5 16.1 9.5 17.5 C 9.5 18.9 8.4 20 7 20 C 5.6 20 4.5 18.9 4.5 17.5 C 4.5 16.1 5.6 15 7 15 Z M 17.5 7 C 18.9 7 20 8.1 20 9.5 C 20 10.9 18.9 12 17.5 12 C 16.1 12 15 10.9 15 9.5 C 15 8.1 16.1 7 17.5 7 Z M 7 9 L 7 15 M 17.5 12 C 17.5 15.2 14.2 17.5 9.5 17.5",
        "prompt_security": "M 12 3 L 19 6 L 19 11.8 C 19 16.4 15.9 19.7 12 21 C 8.1 19.7 5 16.4 5 11.8 L 5 6 Z M 9.2 12.2 L 11.2 14.2 L 15.2 10",
        "prompt_changelog": "M 4.5 12.4 L 12.4 4.5 L 19.5 4.5 L 19.5 11.6 L 11.6 19.5 Z M 15.2 8.2 C 15.8 8.2 16.3 8.7 16.3 9.3 C 16.3 9.9 15.8 10.4 15.2 10.4 C 14.6 10.4 14.1 9.9 14.1 9.3 C 14.1 8.7 14.6 8.2 15.2 8.2 Z"
    ]

    private static let cache = NSCache<NSString, CGPathBox>()
    private final class CGPathBox: NSObject {
        let path: CGPath
        init(path: CGPath) { self.path = path }
    }

    static func cachedPath(for key: String) -> CGPath {
        if key.hasPrefix("wf:") {
            let wfKey = String(key.dropFirst(3))
            return WorkflowTemplateStyle.cachedCGPath(for: wfKey)
        }
        if let hit = cache.object(forKey: key as NSString) { return hit.path }
        let d = svgPaths[key] ?? svgPaths["slash_skill"]!
        let parsed = parseSVGPath(d)
        cache.setObject(CGPathBox(path: parsed), forKey: key as NSString)
        return parsed
    }

    private static func parseSVGPath(_ d: String) -> CGPath {
        let path = CGMutablePath()
        let scanner = Scanner(string: d)
        scanner.charactersToBeSkipped = CharacterSet.whitespacesAndNewlines.union(CharacterSet(charactersIn: ","))
        let cmdSet = CharacterSet(charactersIn: "MLCQZmlcqz")
        var cmd = ""
        while !scanner.isAtEnd {
            if let scannedCmd = scanner.scanCharacters(from: cmdSet) {
                for ch in scannedCmd {
                    cmd = String(ch)
                    if cmd.uppercased() == "Z" { path.closeSubpath() }
                }
                continue
            }
            switch cmd.uppercased() {
            case "M":
                if let x = scanner.scanDouble(), let y = scanner.scanDouble() {
                    path.move(to: CGPoint(x: x, y: y))
                    cmd = "L"
                } else { return path }
            case "L":
                if let x = scanner.scanDouble(), let y = scanner.scanDouble() {
                    path.addLine(to: CGPoint(x: x, y: y))
                } else { return path }
            case "C":
                if let x1 = scanner.scanDouble(), let y1 = scanner.scanDouble(),
                   let x2 = scanner.scanDouble(), let y2 = scanner.scanDouble(),
                   let x = scanner.scanDouble(), let y = scanner.scanDouble() {
                    path.addCurve(
                        to: CGPoint(x: x, y: y),
                        control1: CGPoint(x: x1, y: y1),
                        control2: CGPoint(x: x2, y: y2)
                    )
                } else { return path }
            case "Q":
                if let x1 = scanner.scanDouble(), let y1 = scanner.scanDouble(),
                   let x = scanner.scanDouble(), let y = scanner.scanDouble() {
                    path.addQuadCurve(to: CGPoint(x: x, y: y), control: CGPoint(x: x1, y: y1))
                } else { return path }
            default:
                return path
            }
        }
        return path
    }
}

private struct LaunchpadSVGShape: Shape {
    let iconKey: String
    func path(in rect: CGRect) -> Path {
        let base = LaunchpadCatalog.cachedPath(for: iconKey)
        let scale = min(rect.width, rect.height) / 24.0
        var transform = CGAffineTransform(scaleX: scale, y: scale)
        let offsetX = (rect.width - 24.0 * scale) / 2.0
        let offsetY = (rect.height - 24.0 * scale) / 2.0
        transform = transform.concatenating(CGAffineTransform(translationX: offsetX, y: offsetY))
        if let transformed = base.copy(using: &transform) {
            return Path(transformed)
        }
        return Path()
    }
}

struct LaunchpadSVGIconView: View {
    let iconKey: String
    let tint: Color
    var size: CGFloat = 15

    var body: some View {
        if iconKey.hasPrefix("wf:slash:") {
            WorkflowVectorIconView(
                iconKey: String(iconKey.dropFirst(3)),
                size: size,
                color: tint
            )
        } else {
            LaunchpadSVGShape(iconKey: iconKey)
                .stroke(
                    tint,
                    style: StrokeStyle(
                        lineWidth: max(1.45, size * (1.9 / 24.0)),
                        lineCap: .round,
                        lineJoin: .round
                    )
                )
                .frame(width: size, height: size)
        }
    }
}

/// 手机版双态新建对话启动台：
/// - 状态一（默认 · 速发聚焦态，键盘展开）：单行工作区/Git 条 + 用户自选 2×2 快捷起手网格（彻底移除问候语与 7 日 Token 彩蛋）
/// - 状态二（全屏 · 探索与配置态，收起键盘）：单行工作区/Git 条 + 2×2 配置页入口 + 2×4 学习区（上 4 随机系统斜杠 + 下 4 场景提示词，长按一键固定到 2×2）
/// - 宽屏物理键盘（iPad 妙控键盘等无虚拟键盘遮挡时）：保持输入框可即打即发，并在顶部提供「快捷 2×2 / 探索 2×4」轻量切换
/// - 全程严禁使用洋红/亮紫红系配色（遵守 AGENTS.md 第 9 节红线）。
public struct NewChatLaunchpadView: View {
    public let viewModel: ChatViewModel
    public let isKeyboardFocused: Bool
    public let isAwaitingInitialAutoFocus: Bool
    public let onFillPrompt: (String) -> Void
    public let onSelectWorkflowTemplate: ((String) -> Void)?
    public let onSelectSlashCommand: (SlashCommandOption) -> Void
    public let onSwitchWorkspace: () -> Void
    public let onTapDirtyFiles: () -> Void
    public let onDismissKeyboard: () -> Void
    public let onOpenWorkflowTemplates: () -> Void

    @Environment(\.horizontalSizeClass) private var horizontalSizeClass

    @State private var workflowStore = WorkflowTemplateStore.shared
    @State private var shortcutStore = LaunchpadShortcutsStore.shared
    @State private var shuffleSeed: Int = Int.random(in: 1...999_999)
    @State private var softwareKeyboardHeight: CGFloat = 0
    @State private var wideScreenExploreMode: Bool = false
    @State private var showConfiguratorSheet: Bool = false
    @State private var pendingPinItem: LaunchpadShortcutItem?
    @State private var toastMessage: String?

    private enum CardAction {
        case fillPrompt(String)
        case applyWorkflow(String)
        case selectSlash(SlashCommandOption)
    }

    private struct LaunchCard: Identifiable {
        let id: String
        let svgKey: String
        let tint: Color
        let title: String
        let subtitle: String
        let action: CardAction
        let shortcutItem: LaunchpadShortcutItem?
    }

    public init(
        viewModel: ChatViewModel,
        isKeyboardFocused: Bool,
        isAwaitingInitialAutoFocus: Bool = false,
        onFillPrompt: @escaping (String) -> Void,
        onSelectWorkflowTemplate: ((String) -> Void)? = nil,
        onSelectSlashCommand: @escaping (SlashCommandOption) -> Void,
        onSwitchWorkspace: @escaping () -> Void,
        onTapDirtyFiles: @escaping () -> Void,
        onDismissKeyboard: @escaping () -> Void,
        onOpenWorkflowTemplates: @escaping () -> Void
    ) {
        self.viewModel = viewModel
        self.isKeyboardFocused = isKeyboardFocused
        self.isAwaitingInitialAutoFocus = isAwaitingInitialAutoFocus
        self.onFillPrompt = onFillPrompt
        self.onSelectWorkflowTemplate = onSelectWorkflowTemplate
        self.onSelectSlashCommand = onSelectSlashCommand
        self.onSwitchWorkspace = onSwitchWorkspace
        self.onTapDirtyFiles = onTapDirtyFiles
        self.onDismissKeyboard = onDismissKeyboard
        self.onOpenWorkflowTemplates = onOpenWorkflowTemplates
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

    private var isHardwareKeyboardWideMode: Bool {
        horizontalSizeClass == .regular && softwareKeyboardHeight < 100
    }

    /// 紧凑屏幕（手机 / iPad 软键盘弹出）由焦点与首帧锁存直入速发态；宽屏无虚拟键盘时由顶部轻量开关切换。
    private var isShowingFocusState: Bool {
        if isHardwareKeyboardWideMode {
            return !wideScreenExploreMode
        }
        return isKeyboardFocused || isAwaitingInitialAutoFocus
    }

    private var workspaceDisplayName: String {
        if let project = viewModel.draftProject, !project.isPureChat {
            return project.displayName
        }
        let ws = viewModel.workspaceName.trimmingCharacters(in: .whitespacesAndNewlines)
        if !ws.isEmpty && ws != "Chat" {
            return ws
        }
        return viewModel.currentTitle
    }

    private func deterministicShuffle<T>(_ items: [T], seed: Int) -> [T] {
        guard items.count > 1 else { return items }
        var arr = items
        var state = UInt64(bitPattern: Int64(seed == 0 ? 1 : seed)) &* 6364136223846793005 &+ 1442695040888963407
        for i in stride(from: arr.count - 1, through: 1, by: -1) {
            state = state &* 6364136223846793005 &+ 1442695040888963407
            let j = Int((state >> 33) % UInt64(i + 1))
            if i != j { arr.swapAt(i, j) }
        }
        return arr
    }

    private func makeCoreSlashCard(
        _ spec: LaunchpadCatalog.CoreSlashSpec,
        gatewayByName: [String: SlashCommandOption],
        idPrefix: String
    ) -> LaunchCard {
        let option = gatewayByName[spec.name] ?? SlashCommandOption(
            name: spec.name,
            title: spec.localizedTitle,
            description: spec.localizedSubtitle,
            icon: spec.fallbackIcon,
            kind: "system"
        )
        return LaunchCard(
            id: "\(idPrefix)_\(spec.name)",
            svgKey: spec.svgKey,
            tint: spec.tint,
            title: spec.localizedTitle,
            subtitle: spec.localizedSubtitle,
            action: .selectSlash(option),
            shortcutItem: LaunchpadShortcutItem(
                kind: "slash",
                ref: spec.name,
                title: spec.localizedTitle,
                subtitle: spec.localizedSubtitle,
                svgKey: spec.svgKey,
                tint: spec.tintName
            )
        )
    }

    private func makeDynamicSlashCard(
        _ opt: SlashCommandOption,
        coreByName: [String: LaunchpadCatalog.CoreSlashSpec],
        idPrefix: String
    ) -> LaunchCard {
        let lower = opt.name.lowercased()
        if let spec = coreByName[lower] {
            return LaunchCard(
                id: "\(idPrefix)_\(opt.name)",
                svgKey: spec.svgKey,
                tint: spec.tint,
                title: spec.localizedTitle,
                subtitle: spec.localizedSubtitle,
                action: .selectSlash(opt),
                shortcutItem: LaunchpadShortcutItem(
                    kind: "slash",
                    ref: spec.name,
                    title: spec.localizedTitle,
                    subtitle: spec.localizedSubtitle,
                    svgKey: spec.svgKey,
                    tint: spec.tintName
                )
            )
        }
        let sub = opt.description.trimmingCharacters(in: .whitespacesAndNewlines)
        let kind = opt.kind.lowercased() == "system" ? "slash" : "skill"
        return LaunchCard(
            id: "\(idPrefix)_\(opt.name)",
            svgKey: "slash_skill",
            tint: LaunchpadCatalog.tintTeal,
            title: "/\(opt.name)",
            subtitle: sub.isEmpty ? t20("高频常用技能指令", "高頻常用技能指令", "Frequently used skill", "よく使うスキルコマンド", "Sık kullanılan Skill", "Kỹ năng thường dùng", "자주 쓰는 스킬 명령", "Skill usada com frequência", "Частый навык", "Skill frecuente", "Häufiger Skill", "Skill fréquent", "Skill sering dipakai", "Skill ใช้บ่อย", "Skill frequente", "Często używany Skill", "Skill شائع الاستخدام", "Популярний Skill", "Skill בשימוש תדיר", "Skill kerap digunakan") : sub,
            action: .selectSlash(opt),
            shortcutItem: LaunchpadShortcutItem(
                kind: kind,
                ref: opt.name,
                title: "/\(opt.name)",
                subtitle: sub,
                svgKey: "slash_skill",
                tint: "teal"
            )
        )
    }

    private func makePromptCard(
        _ spec: LaunchpadCatalog.PromptSpec,
        dirtyCount: Int,
        idPrefix: String
    ) -> LaunchCard {
        let title: String
        if spec.id == "ws_git_diff" && dirtyCount > 0 {
            title = t20("审查 \(dirtyCount) 个改动", "審查 \(dirtyCount) 個變更", "Review \(dirtyCount) changes", "変更 \(dirtyCount) 件を確認", "\(dirtyCount) değişikliği incele", "Xem \(dirtyCount) thay đổi", "변경 \(dirtyCount)건 검토", "Revisar \(dirtyCount) alterações", "Проверить \(dirtyCount) изм.", "Revisar \(dirtyCount) cambios", "\(dirtyCount) Änd. prüfen", "Voir \(dirtyCount) modif.", "Tinjau \(dirtyCount) ubahan", "ตรวจ \(dirtyCount) รายการ", "Rivedi \(dirtyCount) mod.", "Przejrzyj \(dirtyCount) zm.", "مراجعة \(dirtyCount) تغييرات", "Огляд \(dirtyCount) змін", "בדיקת \(dirtyCount) שינויים", "Semak \(dirtyCount) perubahan")
        } else {
            title = spec.localizedTitle
        }
        return LaunchCard(
            id: "\(idPrefix)_\(spec.id)",
            svgKey: spec.svgKey,
            tint: spec.tint,
            title: title,
            subtitle: spec.localizedSubtitle,
            action: .fillPrompt(spec.localizedPrompt),
            shortcutItem: LaunchpadShortcutItem(
                kind: "prompt",
                ref: spec.id,
                title: spec.localizedTitle,
                subtitle: spec.localizedSubtitle,
                svgKey: spec.svgKey,
                tint: spec.tintName
            )
        )
    }

    private func resolvePinnedCard(
        _ item: LaunchpadShortcutItem,
        gatewayByName: [String: SlashCommandOption],
        coreByName: [String: LaunchpadCatalog.CoreSlashSpec],
        dirtyCount: Int
    ) -> LaunchCard? {
        switch item.kind {
        case "workflow":
            guard let tpl = workflowStore.templates.first(where: { $0.id == item.ref }) else {
                return nil
            }
            let locSub = tpl.localizedSubtitle
            return LaunchCard(
                id: "pin_wf_\(tpl.id)",
                svgKey: "wf:\(WorkflowTemplateStyle.normalizedIconKey(tpl.icon))",
                tint: LaunchpadCatalog.workflowTint(tpl.color),
                title: tpl.localizedTitle,
                subtitle: locSub.isEmpty ? t20("自定义快捷模板", "自訂快捷範本", "Custom quick template", "カスタムショートカット", "Özel hızlı şablon", "Mẫu nhanh tùy chỉnh", "사용자 지정 빠른 템플릿", "Modelo rápido personalizado", "Свой быстрый шаблон", "Plantilla rápida propia", "Eigene Schnellvorlage", "Modèle rapide perso", "Templat cepat kustom", "เทมเพลตด่วนกำหนดเอง", "Modello rapido personalizzato", "Własny szybki szablon", "قالب سريع مخصص", "Власний швидкий шаблон", "תבנית מהירה מותאמת", "Templat pantas tersuai") : locSub,
                action: .applyWorkflow(tpl.localizedTemplatePrompt),
                shortcutItem: item
            )
        case "slash", "skill":
            let lower = item.ref.lowercased()
            if let spec = coreByName[lower] {
                return makeCoreSlashCard(spec, gatewayByName: gatewayByName, idPrefix: "pin_slash")
            }
            if let live = gatewayByName[lower] {
                return makeDynamicSlashCard(live, coreByName: coreByName, idPrefix: "pin_slash")
            }
            let fallbackOpt = SlashCommandOption(
                name: lower,
                title: item.title ?? "/\(lower)",
                description: item.subtitle ?? "",
                icon: "terminal",
                kind: item.kind == "slash" ? "system" : "skill"
            )
            return LaunchCard(
                id: "pin_slash_\(lower)",
                svgKey: item.svgKey ?? "slash_skill",
                tint: LaunchpadCatalog.tintColor(item.tint ?? "teal"),
                title: item.title ?? "/\(lower)",
                subtitle: (item.subtitle ?? "").isEmpty ? t20("自定义斜杠指令", "自訂斜線指令", "Custom slash command", "カスタムコマンド", "Özel eğik çizgi komutu", "Lệnh gạch chéo tùy chỉnh", "사용자 지정 슬래시 명령", "Comando slash personalizado", "Своя слэш-команда", "Comando slash propio", "Eigener Slash-Befehl", "Commande slash perso", "Perintah slash kustom", "คำสั่ง slash กำหนดเอง", "Comando slash personalizzato", "Własne polecenie slash", "أمر Slash مخصص", "Власна слэш-команда", "פקודת Slash מותאמת", "Arahan slash tersuai") : (item.subtitle ?? ""),
                action: .selectSlash(fallbackOpt),
                shortcutItem: item
            )
        case "prompt":
            if let spec = LaunchpadCatalog.allPromptPool.first(where: { $0.id == item.ref }) {
                return makePromptCard(spec, dirtyCount: dirtyCount, idPrefix: "pin_prompt")
            }
            return nil
        default:
            return nil
        }
    }

    /// 状态一：2×2 快捷起手卡片（永远饱满 4 格）：
    /// - 用户已自定义：先放用户选定项；若不足 2 格用当前模式随机模板补满前排，若不足 4 格用随机系统核心斜杠补满后排；
    /// - 用户未自定义：不自动套用自定义 Workflow，上排 2 个纯对话/代码区随机模板 + 下排 2 个随机系统核心斜杠。
    private var quickFocusCards: [LaunchCard] {
        let gatewayCommands = viewModel.slashCommands
        var gatewayByName: [String: SlashCommandOption] = [:]
        for cmd in gatewayCommands {
            gatewayByName[cmd.name.lowercased()] = cmd
        }
        var coreByName: [String: LaunchpadCatalog.CoreSlashSpec] = [:]
        for spec in LaunchpadCatalog.coreSlashPool {
            coreByName[spec.name] = spec
        }

        let isPure = viewModel.isPureChat
        let dirtyCount = viewModel.uncommittedFileCount
        var cards: [LaunchCard] = []
        var usedSlashNames = Set<String>()
        var usedPromptIds = Set<String>()

        // 1. 用户显式固定项（最多 4 个）
        if shortcutStore.customized {
            for item in shortcutStore.items.prefix(4) {
                guard let card = resolvePinnedCard(item, gatewayByName: gatewayByName, coreByName: coreByName, dirtyCount: dirtyCount) else {
                    continue
                }
                cards.append(card)
                switch item.kind {
                case "slash", "skill": usedSlashNames.insert(item.ref.lowercased())
                case "prompt": usedPromptIds.insert(item.ref)
                default: break
                }
            }
        }

        // 2. 上排补齐（最多补至 2 格）：基于纯对话或代码工作区的随机提示词模板
        if cards.count < 2 {
            let modePool: [LaunchpadCatalog.PromptSpec] = isPure
                ? LaunchpadCatalog.pureChatPromptPool
                : LaunchpadCatalog.workspacePromptPool.filter { !$0.requiresDirtyFiles || dirtyCount > 0 }
            let filteredPrompts = modePool.filter { !usedPromptIds.contains($0.id) }
            for spec in deterministicShuffle(filteredPrompts, seed: shuffleSeed ^ 0x7E4B21) where cards.count < 2 {
                guard usedPromptIds.insert(spec.id).inserted else { continue }
                cards.append(makePromptCard(spec, dirtyCount: dirtyCount, idPrefix: "auto_prompt"))
            }
        }

        // 3. 下排补齐（补满至 4 格）：先对固定 9 项系统核心斜杠池做确定性洗牌再过滤，避免网关异步回包改变数组长度引发卡片重排闪烁
        if cards.count < 4 {
            let shuffledCore = deterministicShuffle(LaunchpadCatalog.coreSlashPool, seed: shuffleSeed ^ 0x13579B)
            let unusedCore = shuffledCore.filter { !usedSlashNames.contains($0.name) }
            let supportedUnused = gatewayCommands.isEmpty
                ? unusedCore
                : unusedCore.filter { gatewayByName[$0.name] != nil }
            let slashPool = supportedUnused.count >= (4 - cards.count) ? supportedUnused : unusedCore
            for spec in slashPool where cards.count < 4 {
                guard usedSlashNames.insert(spec.name).inserted else { continue }
                cards.append(makeCoreSlashCard(spec, gatewayByName: gatewayByName, idPrefix: "auto_slash"))
            }
        }

        return Array(cards.prefix(4))
    }

    /// 状态二上半 2×2（4 张）：随机系统核心斜杠教学池。
    private var exploreSlashCards: [LaunchCard] {
        let gatewayCommands = viewModel.slashCommands
        var gatewayByName: [String: SlashCommandOption] = [:]
        for cmd in gatewayCommands {
            gatewayByName[cmd.name.lowercased()] = cmd
        }
        let shuffledCore = deterministicShuffle(LaunchpadCatalog.coreSlashPool, seed: shuffleSeed ^ 0x5A3C91)
        let supported = gatewayCommands.isEmpty
            ? shuffledCore
            : shuffledCore.filter { gatewayByName[$0.name] != nil }
        let pool = supported.count >= 4 ? supported : shuffledCore
        return pool
            .prefix(4)
            .map { makeCoreSlashCard($0, gatewayByName: gatewayByName, idPrefix: "exp_slash") }
    }

    /// 状态二下半 2×2（4 张）：按当前模式随机展示的任务表达模板池（纯对话 8 条 / 代码区 8 条）。
    private var explorePromptCards: [LaunchCard] {
        let isPure = viewModel.isPureChat
        let dirtyCount = viewModel.uncommittedFileCount
        let pool: [LaunchpadCatalog.PromptSpec] = isPure
            ? LaunchpadCatalog.pureChatPromptPool
            : LaunchpadCatalog.workspacePromptPool.filter { !$0.requiresDirtyFiles || dirtyCount > 0 }
        return deterministicShuffle(pool, seed: shuffleSeed ^ 0x2F8B4D)
            .prefix(4)
            .map { makePromptCard($0, dirtyCount: dirtyCount, idPrefix: "exp_prompt") }
    }

    public var body: some View {
        ZStack(alignment: .bottom) {
            VStack(alignment: .leading, spacing: 0) {
                // 顶部工作区选择栏：固定锚定偏上方位置与恒定高度
                workspacePulseBar

                // 下方双态内容区：直接切换，无闪烁动效
                Group {
                    if isShowingFocusState {
                        focusQuickLaunchSection
                    } else {
                        exploreAndConfigureSection
                    }
                }
                .padding(.top, 22)
            }
            .transaction { $0.animation = nil }
            .padding(.horizontal, 18)
            .padding(.top, 16)
            .padding(.bottom, 20)
            .frame(maxWidth: 540, alignment: .top)
            .frame(maxWidth: .infinity, alignment: .top)

            if let msg = toastMessage {
                Text(msg)
                    .font(.system(size: 12.5, weight: .semibold))
                    .foregroundColor(.white)
                    .padding(.horizontal, 14)
                    .padding(.vertical, 8.5)
                    .background(Color.black.opacity(0.82), in: Capsule())
                    .padding(.bottom, 12)
                    .transition(.move(edge: .bottom).combined(with: .opacity))
                    .allowsHitTesting(false)
            }
        }
        .contentShape(Rectangle())
        .onTapGesture {
            if isKeyboardFocused && !isHardwareKeyboardWideMode {
                onDismissKeyboard()
            }
        }
        .onReceive(NotificationCenter.default.publisher(for: UIResponder.keyboardWillChangeFrameNotification)) { notif in
            // 仅宽屏分栏/外接键盘模式需要监测软件键盘高度，手机端直接跳过避免键盘弹出时额外触发视图重绘
            guard horizontalSizeClass == .regular else { return }
            guard let frame = notif.userInfo?[UIResponder.keyboardFrameEndUserInfoKey] as? CGRect else { return }
            let screenH = UIScreen.main.bounds.height
            let visibleH = max(0, screenH - frame.origin.y)
            if abs(softwareKeyboardHeight - visibleH) > 1 {
                softwareKeyboardHeight = visibleH
            }
        }
        .onReceive(NotificationCenter.default.publisher(for: UIResponder.keyboardWillHideNotification)) { _ in
            guard horizontalSizeClass == .regular else { return }
            if softwareKeyboardHeight != 0 {
                softwareKeyboardHeight = 0
            }
        }
        .sheet(isPresented: $showConfiguratorSheet, onDismiss: {
            pendingPinItem = nil
        }) {
            LaunchpadShortcutConfiguratorSheet(
                slashCommands: viewModel.slashCommands,
                pendingPinItem: pendingPinItem,
                onOpenWorkflowManager: onOpenWorkflowTemplates
            )
            .presentationDetents([.large])
            .presentationDragIndicator(.visible)
        }
        .task(id: viewModel.cascadeId) {
            // 不再在 .task 里重洗 shuffleSeed（@State 初始化已给出每页独立随机种子，避免横向推入中途卡片重排闪烁）；
            // 新建草稿页让路给 350ms 横向推入动画后再静默同步网关数据。
            if viewModel.isDraftConversation {
                try? await Task.sleep(nanoseconds: 420_000_000)
                guard !Task.isCancelled else { return }
            }
            viewModel.ensureSlashCommands()
            await shortcutStore.refresh()
            await workflowStore.refresh()
        }
    }

    private func triggerCard(_ card: LaunchCard) {
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        switch card.action {
        case .fillPrompt(let prompt):
            onFillPrompt(prompt)
        case .applyWorkflow(let prompt):
            if let onSelectWorkflowTemplate {
                onSelectWorkflowTemplate(prompt)
            } else {
                onFillPrompt(prompt)
            }
        case .selectSlash(let opt):
            SlashUsageLocalStore.record(opt.name)
            onSelectSlashCommand(opt)
        }
    }

    private func handleLongPressPin(_ item: LaunchpadShortcutItem) {
        if shortcutStore.isPinned(kind: item.kind, ref: item.ref) {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            shortcutStore.unpin(kind: item.kind, ref: item.ref)
            showToast(t20("已从 2×2 移除", "已從 2×2 移除", "Removed from 2×2", "2×2 から削除しました", "2×2'den kaldırıldı", "Đã xóa khỏi 2×2", "2×2에서 제거됨", "Removido de 2×2", "Убрано из 2×2", "Quitado de 2×2", "Aus 2×2 entfernt", "Retiré de 2×2", "Dihapus dari 2×2", "ลบออกจาก 2×2 แล้ว", "Rimosso da 2×2", "Usunięto z 2×2", "تمت الإزالة من 2×2", "Вилучено з 2×2", "הוסר מ-2×2", "Dibuang daripada 2×2"))
            return
        }
        switch shortcutStore.pin(item) {
        case .added(let count):
            UIImpactFeedbackGenerator(style: .medium).impactOccurred()
            showToast(t20("已固定到新建页 2×2 (\(count)/4)", "已釘選至新增頁 2×2 (\(count)/4)", "Pinned to 2×2 (\(count)/4)", "2×2 に固定しました (\(count)/4)", "2×2'ye sabitlendi (\(count)/4)", "Đã ghim vào 2×2 (\(count)/4)", "2×2에 고정됨 (\(count)/4)", "Fixado em 2×2 (\(count)/4)", "Закреплено в 2×2 (\(count)/4)", "Fijado en 2×2 (\(count)/4)", "In 2×2 angeheftet (\(count)/4)", "Épinglé dans 2×2 (\(count)/4)", "Disematkan ke 2×2 (\(count)/4)", "ปักหมุดใน 2×2 แล้ว (\(count)/4)", "Fissato in 2×2 (\(count)/4)", "Przypięto do 2×2 (\(count)/4)", "تم التثبيت في 2×2 (\(count)/4)", "Закріплено в 2×2 (\(count)/4)", "הוצמד ל-2×2 (\(count)/4)", "Disematkan ke 2×2 (\(count)/4)"))
        case .alreadyPinned:
            break
        case .full:
            UIImpactFeedbackGenerator(style: .medium).impactOccurred()
            pendingPinItem = item
            showConfiguratorSheet = true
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

    // MARK: - 状态一：默认「速发聚焦态」（舒展间距，防误触）

    private var focusQuickLaunchSection: some View {
        VStack(alignment: .leading, spacing: 14) {
            HStack(alignment: .center) {
                Text(t20("快捷起手", "快捷起手", "Quick Start", "クイック起動", "Hızlı Başlat", "Bắt đầu nhanh", "빠른 시작", "Início Rápido", "Быстрый старт", "Inicio rápido", "Schnellstart", "Démarrage rapide", "Mulai Cepat", "เริ่มต้นด่วน", "Avvio rapido", "Szybki start", "بدء سريع", "Швидкий старт", "התחלה מהירה", "Mula Pantas"))
                    .font(.system(size: 12.5, weight: .medium))
                    .foregroundColor(.secondary)
                    .padding(.leading, 2)
                Spacer()
                if isHardwareKeyboardWideMode {
                    wideModeTogglePill
                } else {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        onDismissKeyboard()
                    } label: {
                        HStack(spacing: 4) {
                            Text(t20("探索与配置", "探索與設定", "Explore & Edit", "探索と設定", "Keşfet ve Düzenle", "Khám phá & Sửa", "탐색 및 설정", "Explorar e Editar", "Обзор и настр.", "Explorar", "Entdecken", "Explorer", "Jelajahi", "สำรวจและตั้งค่า", "Esplora", "Eksploruj", "استكشاف", "Огляд", "גילוי", "Teroka"))
                                .font(.system(size: 12.5, weight: .medium))
                            Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                                .font(.system(size: 10, weight: .semibold))
                        }
                        .foregroundColor(.secondary)
                        .padding(.horizontal, 10)
                        .padding(.vertical, 6)
                        .background(Color(uiColor: .secondarySystemBackground).opacity(0.65), in: Capsule())
                        .contentShape(Capsule())
                    }
                    .buttonStyle(.plain)
                }
            }

            LazyVGrid(
                columns: [
                    GridItem(.flexible(), spacing: 12),
                    GridItem(.flexible(), spacing: 12)
                ],
                spacing: 12
            ) {
                ForEach(quickFocusCards) { card in
                    quickCardView(card, allowLongPressPin: false)
                }
            }
        }
    }

    // MARK: - 状态二：全屏「探索与配置态」（组件展开）

    private var exploreAndConfigureSection: some View {
        VStack(alignment: .leading, spacing: 18) {
            // 1. 自定义 2×2 配置入口条
            HStack(spacing: 10) {
                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    pendingPinItem = nil
                    showConfiguratorSheet = true
                } label: {
                    HStack(spacing: 9) {
                        ZStack {
                            RoundedRectangle(cornerRadius: 7, style: .continuous)
                                .fill(Color.indigo.opacity(0.14))
                                .frame(width: 26, height: 26)
                            Image(systemName: "square.grid.2x2")
                                .font(.system(size: 12.5, weight: .semibold))
                                .foregroundColor(.indigo)
                        }
                        VStack(alignment: .leading, spacing: 1.5) {
                            Text(t20("自定义 2×2 快捷指令", "自訂 2×2 快捷指令", "Customize 2×2 Shortcuts", "2×2 ショートカット設定", "2×2 Kısayolları Özelleştir", "Tùy chỉnh lối tắt 2×2", "2×2 단축키 설정", "Personalizar Atalhos 2×2", "Настроить ярлыки 2×2", "Personalizar atajos 2×2", "2×2-Kurzbefehle anpassen", "Personnaliser les raccourcis 2×2", "Atur Pintasan 2×2", "ปรับแต่งทางลัด 2×2", "Personalizza scorciatoie 2×2", "Dostosuj skróty 2×2", "تخصيص اختصارات 2×2", "Налаштувати ярлики 2×2", "התאמת קיצורי 2×2", "Sesuaikan Pintasan 2×2"))
                                .font(.system(size: 13.5, weight: .semibold))
                                .foregroundColor(.primary)
                            Text(shortcutStore.customized
                                 ? t20("已固定 \(shortcutStore.items.count)/4 项 · 长按下方卡片亦可一键添加", "已釘選 \(shortcutStore.items.count)/4 項 · 長按下方卡片亦可一鍵加入", "\(shortcutStore.items.count)/4 pinned · Long-press cards below to pin", "\(shortcutStore.items.count)/4 固定済み · 下のカードを長押しで追加", "\(shortcutStore.items.count)/4 sabitli · Kartlara basılı tutup sabitleyin", "Đã ghim \(shortcutStore.items.count)/4 · Nhấn giữ thẻ bên dưới để ghim", "\(shortcutStore.items.count)/4 고정됨 · 아래 카드를 길게 눌러 고정", "\(shortcutStore.items.count)/4 fixados · Segure os cartões abaixo para fixar", "Закреплено \(shortcutStore.items.count)/4 · Удерживайте карточку ниже", "\(shortcutStore.items.count)/4 fijados · Mantén pulsada una tarjeta", "\(shortcutStore.items.count)/4 angeheftet · Karte unten gedrückt halten", "\(shortcutStore.items.count)/4 épinglés · Maintenez une carte ci-dessous", "\(shortcutStore.items.count)/4 disematkan · Tekan lama kartu di bawah", "ปักหมุดแล้ว \(shortcutStore.items.count)/4 · กดค้างที่การ์ดด้านล่างเพื่อปักหมุด", "\(shortcutStore.items.count)/4 fissati · Tieni premuta una scheda sotto", "Przypięto \(shortcutStore.items.count)/4 · Przytrzymaj kartę poniżej", "تم تثبيت \(shortcutStore.items.count)/4 · اضغط مطولًا على البطاقات أدناه للتثبيت", "Закріплено \(shortcutStore.items.count)/4 · Утримуйте картку нижче", "מוצמדים \(shortcutStore.items.count)/4 · לחץ ארוכות על כרטיס למטה להצמדה", "\(shortcutStore.items.count)/4 disematkan · Tekan lama kad di bawah")
                                 : t20("当前为随机推荐 · 长按下方卡片可一键固定", "目前為隨機推薦 · 長按下方卡片可一鍵釘選", "Random discovery · Long-press any card below to pin", "ランダム表示中 · カード長押しで固定可能", "Rastgele öneri · Sabitlemek için karta basılı tutun", "Gợi ý ngẫu nhiên · Nhấn giữ thẻ bên dưới để ghim", "랜덤 추천 중 · 카드를 길게 눌러 고정", "Sugestão aleatória · Segure um cartão abaixo para fixar", "Случайный подбор · Удерживайте карточку для закрепления", "Sugerencias al azar · Mantén pulsada una tarjeta para fijar", "Zufällige Auswahl · Karte unten zum Anheften halten", "Sélection aléatoire · Maintenez une carte pour épingler", "Pilihan acak · Tekan lama kartu untuk menyematkan", "สุ่มแนะนำ · กดค้างที่การ์ดด้านล่างเพื่อปักหมุด", "Scoperta casuale · Tieni premuta una scheda per fissare", "Losowy wybór · Przytrzymaj kartę, aby przypiąć", "اقتراح عشوائي · اضغط مطولًا على أي بطاقة أدناه للتثبيت", "Випадковий підбір · Утримуйте картку для закріплення", "הצעה אקראית · לחץ ארוכות על כרטיס למטה להצמדה", "Cadangan rawak · Tekan lama kad untuk semat"))
                                .font(.system(size: 11))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .minimumScaleFactor(0.82)
                                .allowsTightening(true)
                        }
                        Spacer(minLength: 4)
                        Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundColor(Color(uiColor: .tertiaryLabel))
                    }
                    .padding(.horizontal, 13)
                    .padding(.vertical, 11)
                    .background(Color(uiColor: .secondarySystemBackground))
                    .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
                    .overlay(
                        RoundedRectangle(cornerRadius: 14, style: .continuous)
                            .stroke(Color.indigo.opacity(0.18), lineWidth: 0.9)
                    )
                }
                .buttonStyle(.plain)

                if isHardwareKeyboardWideMode {
                    wideModeTogglePill
                }
            }

            // 2. 上半 2×2（4 张）：斜杠指令用法探索 + 换一批
            VStack(alignment: .leading, spacing: 10) {
                HStack(alignment: .center) {
                    Text(t20("探索斜杠指令", "探索斜線指令", "Discover Slash Commands", "スラッシュコマンド探索", "Slash Komutlarını Keşfet", "Khám phá lệnh gạch chéo", "슬래시 명령 탐색", "Explorar Comandos Slash", "Слэш-команды", "Comandos Slash", "Slash-Befehle entdecken", "Commandes Slash", "Jelajahi Perintah Slash", "สำรวจคำสั่ง Slash", "Comandi Slash", "Polecenia Slash", "أوامر Slash", "Слэш-команди", "פקודות Slash", "Arahan Slash"))
                        .font(.system(size: 12.5, weight: .medium))
                        .foregroundColor(.secondary)
                        .padding(.leading, 2)
                    Spacer()
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        withAnimation(.easeInOut(duration: 0.18)) {
                            shuffleSeed &+= 1
                        }
                    } label: {
                        HStack(spacing: 4) {
                            LaunchpadSVGIconView(iconKey: "shuffle_refresh", tint: .secondary, size: 12.5)
                            Text(t20("换一批", "換一批", "Shuffle", "入れ替え", "Karıştır", "Đổi mới", "새로 섞기", "Misturar", "Другие", "Mezclar", "Neu mischen", "Mélanger", "Acak", "สุ่มใหม่", "Mescola", "Losuj", "تبديل", "Інші", "ערבב", "Rawak"))
                                .font(.system(size: 12, weight: .medium))
                                .foregroundColor(.secondary)
                        }
                        .padding(.horizontal, 8)
                        .padding(.vertical, 4)
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                }

                LazyVGrid(
                    columns: [
                        GridItem(.flexible(), spacing: 12),
                        GridItem(.flexible(), spacing: 12)
                    ],
                    spacing: 12
                ) {
                    ForEach(exploreSlashCards) { card in
                        quickCardView(card, allowLongPressPin: true)
                    }
                }
            }

            // 3. 下半 2×2（4 张）：任务表达提示词池（纯对话 vs 代码工作区自动切换）
            VStack(alignment: .leading, spacing: 10) {
                Text(viewModel.isPureChat
                     ? t20("独立对话任务表达", "獨立對話任務表達", "Chat Prompt Ideas", "チャット向けプロンプト例", "Sohbet Prompt Fikirleri", "Gợi ý Prompt trò chuyện", "채팅 프롬프트 예시", "Ideias de Prompt para Chat", "Идеи для чата", "Ideas para chat", "Chat-Prompt-Ideen", "Idées de prompts chat", "Ide Prompt Obrolan", "ไอเดีย Prompt แชท", "Idee prompt chat", "Pomysły na prompt", "أفكار لمحادثة سريعة", "Ідеї для чату", "רעיונות לפרומפט צ'אט", "Idea Prom Sembang")
                     : t20("代码工作区任务表达", "程式碼工作區任務表達", "Workspace Prompt Ideas", "開発ワークスペース向け例", "Çalışma Alanı Prompt Fikirleri", "Gợi ý Prompt không gian mã", "워크스페이스 프롬프트 예시", "Ideias de Prompt para Workspace", "Идеи для проекта", "Ideas para el espacio", "Workspace-Prompt-Ideen", "Idées pour l'espace", "Ide Prompt Workspace", "ไอเดีย Prompt โค้ด", "Idee prompt Workspace", "Pomysły dla Workspace", "أفكار لمساحة العمل", "Ідеї для робочого простору", "רעיונות לסביבת עבודה", "Idea Prom Ruang Kerja"))
                    .font(.system(size: 12.5, weight: .medium))
                    .foregroundColor(.secondary)
                    .padding(.leading, 2)

                LazyVGrid(
                    columns: [
                        GridItem(.flexible(), spacing: 12),
                        GridItem(.flexible(), spacing: 12)
                    ],
                    spacing: 12
                ) {
                    ForEach(explorePromptCards) { card in
                        quickCardView(card, allowLongPressPin: true)
                    }
                }
            }
        }
    }

    private var wideModeTogglePill: some View {
        Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            withAnimation(.snappy(duration: 0.28, extraBounce: 0)) {
                wideScreenExploreMode.toggle()
            }
        } label: {
            HStack(spacing: 4) {
                Image(systemName: wideScreenExploreMode ? "bolt.fill" : "safari")
                    .font(.system(size: 11, weight: .semibold))
                Text(wideScreenExploreMode ? t20("快捷 2×2", "快捷 2×2", "Quick 2×2", "2×2", "Hızlı 2×2", "Nhanh 2×2", "빠른 2×2", "Rápido 2×2", "Быстр. 2×2", "Rápido 2×2", "2×2", "Rapide 2×2", "Cepat 2×2", "ด่วน 2×2", "Rapido 2×2", "Szybkie 2×2", "سريع 2×2", "Швидкі 2×2", "מהיר 2×2", "Pantas 2×2") : t20("探索与配置", "探索與設定", "Explore", "探索", "Keşfet", "Khám phá", "탐색", "Explorar", "Обзор", "Explorar", "Entdecken", "Explorer", "Jelajahi", "สำรวจ", "Esplora", "Eksploruj", "استكشاف", "Огляд", "גילוי", "Teroka"))
                    .font(.system(size: 12, weight: .semibold))
            }
            .foregroundColor(.indigo)
            .padding(.horizontal, 10)
            .padding(.vertical, 6)
            .background(Color.indigo.opacity(0.12), in: Capsule())
        }
        .buttonStyle(.plain)
    }

    /// 恒定高度、恒定文案的工作区选择条（键盘展开与收起时完全静止不动）
    private var workspacePulseBar: some View {
        HStack(spacing: 8) {
            if viewModel.isPureChat {
                Image(systemName: "bubble.left.and.bubble.right.fill")
                    .font(.system(size: 13))
                    .foregroundColor(.indigo)
                Text(t20("独立对话 · 不关联代码工作区", "獨立對話 · 不關聯程式碼工作區", "Standalone chat · No workspace linked", "単独チャット · ワークスペース未連携", "Bağımsız sohbet · Çalışma alanı bağlı değil", "Trò chuyện độc lập · Không gắn dự án", "독립 대화 · 워크스페이스 미연결", "Conversa independente · Sem workspace vinculado", "Отдельный чат · Без рабочей области", "Chat independiente · Sin espacio vinculado", "Einzelchat · Kein Workspace verknüpft", "Chat autonome · Aucun workspace lié", "Obrolan mandiri · Tanpa workspace", "แชทอิสระ · ไม่ผูก Workspace", "Chat autonoma · Nessun workspace collegato", "Niezależny czat · Bez powiązanego obszaru", "محادثة مستقلة · بدون مساحة عمل مرتبطة", "Окремий чат · Без робочого простору", "שיחה עצמאית · ללא סביבת עבודה מקושרת", "Sembang kendiri · Tiada ruang kerja dipautkan"))
                    .font(.system(size: 13))
                    .foregroundColor(.secondary)
                    .lineLimit(1)
                    .minimumScaleFactor(0.85)
                Spacer(minLength: 6)
                if viewModel.isDraftConversation {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        onSwitchWorkspace()
                    } label: {
                        Text(t20("选工作区", "選工作區", "Workspace", "選択", "Alan Seç", "Chọn dự án", "워크스페이스", "Workspace", "Проект", "Espacio", "Workspace", "Espace", "Workspace", "เลือกงาน", "Workspace", "Workspace", "مساحة العمل", "Простір", "סביבת עבודה", "Ruang Kerja"))
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundColor(.indigo)
                            .padding(.horizontal, 6)
                            .padding(.vertical, 4)
                            .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                }
            } else {
                Image(systemName: "folder.fill")
                    .font(.system(size: 13))
                    .foregroundColor(.indigo)
                Text(workspaceDisplayName)
                    .font(.system(size: 13.5, weight: .semibold))
                    .foregroundColor(.primary)
                    .lineLimit(1)
                    .truncationMode(.tail)

                if let branch = viewModel.gitBranch, !branch.isEmpty {
                    Text(branch)
                        .font(.system(size: 11, weight: .medium, design: .monospaced))
                        .foregroundColor(.secondary)
                        .padding(.horizontal, 6)
                        .padding(.vertical, 2)
                        .background(Color.primary.opacity(0.06))
                        .clipShape(RoundedRectangle(cornerRadius: 5, style: .continuous))
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)
                }

                if viewModel.uncommittedFileCount > 0 {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        onTapDirtyFiles()
                    } label: {
                        Text(t20("\(viewModel.uncommittedFileCount) 改动", "\(viewModel.uncommittedFileCount) 變更", "\(viewModel.uncommittedFileCount) dirty", "\(viewModel.uncommittedFileCount) 変更", "\(viewModel.uncommittedFileCount) değişiklik", "\(viewModel.uncommittedFileCount) thay đổi", "\(viewModel.uncommittedFileCount) 변경", "\(viewModel.uncommittedFileCount) alter.", "\(viewModel.uncommittedFileCount) изм.", "\(viewModel.uncommittedFileCount) camb.", "\(viewModel.uncommittedFileCount) Änd.", "\(viewModel.uncommittedFileCount) mod.", "\(viewModel.uncommittedFileCount) ubah", "\(viewModel.uncommittedFileCount) แก้ไข", "\(viewModel.uncommittedFileCount) mod.", "\(viewModel.uncommittedFileCount) zm.", "\(viewModel.uncommittedFileCount) معدّل", "\(viewModel.uncommittedFileCount) змін", "\(viewModel.uncommittedFileCount) שינויים", "\(viewModel.uncommittedFileCount) ubahan"))
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundColor(LaunchpadCatalog.tintAmber)
                            .padding(.horizontal, 6)
                            .padding(.vertical, 2)
                            .background(LaunchpadCatalog.tintAmber.opacity(0.14))
                            .clipShape(RoundedRectangle(cornerRadius: 5, style: .continuous))
                            .fixedSize(horizontal: true, vertical: false)
                    }
                    .buttonStyle(.plain)
                } else if viewModel.gitBranch != nil {
                    Text(t20("干净", "乾淨", "Clean", "クリーン", "Temiz", "Sạch", "깨끗함", "Limpo", "Чисто", "Limpio", "Sauber", "Propre", "Bersih", "เรียบร้อย", "Pulito", "Czysto", "نظيف", "Чисто", "נקי", "Bersih"))
                        .font(.system(size: 11))
                        .foregroundColor(.secondary)
                        .fixedSize(horizontal: true, vertical: false)
                }

                Spacer(minLength: 4)

                if viewModel.isDraftConversation {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        onSwitchWorkspace()
                    } label: {
                        Text(t20("切换", "切換", "Switch", "切替", "Değiştir", "Đổi", "전환", "Trocar", "Сменить", "Cambiar", "Wechseln", "Changer", "Ganti", "สลับ", "Cambia", "Zmień", "تبديل", "Змінити", "החלפה", "Tukar"))
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundColor(.indigo)
                            .padding(.horizontal, 6)
                            .padding(.vertical, 4)
                            .contentShape(Rectangle())
                            .fixedSize(horizontal: true, vertical: false)
                    }
                    .buttonStyle(.plain)
                }
            }
        }
        .padding(.horizontal, 14)
        .frame(height: 46)
        .background(Color(uiColor: .secondarySystemBackground))
        .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 14, style: .continuous)
                .stroke(Color.primary.opacity(0.07), lineWidth: 0.8)
        )
    }

    @ViewBuilder
    private func quickCardView(_ card: LaunchCard, allowLongPressPin: Bool) -> some View {
        let isPinnedInCustom = allowLongPressPin && (card.shortcutItem.map { shortcutStore.isPinned(kind: $0.kind, ref: $0.ref) } ?? false)
        let cardContent = Button {
            triggerCard(card)
        } label: {
            VStack(alignment: .leading, spacing: 6.5) {
                HStack(spacing: 6.5) {
                    ZStack {
                        RoundedRectangle(cornerRadius: 6.5, style: .continuous)
                            .fill(card.tint.opacity(0.13))
                            .frame(width: 22, height: 22)
                        LaunchpadSVGIconView(iconKey: card.svgKey, tint: card.tint, size: 13.5)
                    }
                    Text(LaunchpadCatalog.bidiSafeDisplayTitle(card.title))
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundColor(.primary)
                        .lineLimit(1)
                        .minimumScaleFactor(0.75)
                        .allowsTightening(true)
                    if isPinnedInCustom {
                        Spacer(minLength: 2)
                        Image(systemName: "pin.fill")
                            .font(.system(size: 9.5))
                            .foregroundColor(.indigo.opacity(0.85))
                    }
                }
                Text(card.subtitle)
                    .font(.system(size: 11.5))
                    .foregroundColor(.secondary)
                    .lineLimit(2)
                    .minimumScaleFactor(0.86)
                    .allowsTightening(true)
                    .multilineTextAlignment(.leading)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
            .padding(.horizontal, 11.5)
            .padding(.vertical, 12.5)
            .background(Color(uiColor: .secondarySystemBackground))
            .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 14, style: .continuous)
                    .stroke(isPinnedInCustom ? Color.indigo.opacity(0.28) : Color.primary.opacity(0.07), lineWidth: 0.8)
            )
        }
        .buttonStyle(.plain)

        if allowLongPressPin, let shortcutItem = card.shortcutItem {
            cardContent.contextMenu {
                Button {
                    handleLongPressPin(shortcutItem)
                } label: {
                    Label(
                        isPinnedInCustom
                            ? t20("从 2×2 快捷指令移除", "從 2×2 快捷指令移除", "Remove from 2×2 Shortcuts", "2×2 から削除", "2×2 Kısayollarından Kaldır", "Xóa khỏi lối tắt 2×2", "2×2 단축키에서 제거", "Remover dos Atalhos 2×2", "Убрать из ярлыков 2×2", "Quitar de atajos 2×2", "Aus 2×2 entfernen", "Retirer des raccourcis 2×2", "Hapus dari Pintasan 2×2", "ลบออกจากทางลัด 2×2", "Rimuovi da scorciatoie 2×2", "Usuń ze skrótów 2×2", "إزالة من اختصارات 2×2", "Прибрати з ярликів 2×2", "הסר מקיצורי 2×2", "Buang daripada Pintasan 2×2")
                            : t20("固定到新建页 2×2 快捷指令", "釘選至新增頁 2×2 快捷指令", "Pin to 2×2 Quick Launch", "2×2 ショートカットに固定", "2×2 Hızlı Başlat'a Sabitle", "Ghim vào Khởi chạy nhanh 2×2", "2×2 빠른 실행에 고정", "Fixar no Início Rápido 2×2", "Закрепить в 2×2", "Fijar en inicio rápido 2×2", "In 2×2 anheften", "Épingler dans l'accès rapide 2×2", "Sematkan ke Mulai Cepat 2×2", "ปักหมุดในทางลัด 2×2", "Fissa in avvio rapido 2×2", "Przypnij do szybkiego startu 2×2", "تثبيت في اختصارات 2×2", "Закріпити в 2×2", "הצמד להפעלה מהירה 2×2", "Semat ke Mula Pantas 2×2"),
                        systemImage: isPinnedInCustom ? "pin.slash" : "pin"
                    )
                }
                Button {
                    triggerCard(card)
                } label: {
                    Label(t20("立即试用", "立即試用", "Try Now", "今すぐ試す", "Şimdi Dene", "Thử ngay", "지금 사용해 보기", "Testar Agora", "Попробовать", "Probar ahora", "Ausprobieren", "Essayer", "Coba Sekarang", "ลองเลย", "Prova ora", "Wypróbuj", "جرّب الآن", "Спробувати", "נסה עכשיו", "Cuba Sekarang"), systemImage: "arrow.up.right.circle")
                }
            }
        } else {
            cardContent
        }
    }
}
