package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc

internal enum class SettingsSubpage {
    MAIN,
    PAIRED_HOSTS,
    NETWORK_DIAGNOSTICS,
    FONT_SIZE,
    HOME_LIST,
    HOME_BOTTOM_BAR,
    QUICK_NEW_CHAT_TARGET,
    CHAT_INTERFACE,
    INPUT_INTERACTION,
    FILES_AND_STORAGE,
    AGENT_PERMISSIONS,
    LIVE_ACTIVITIES,
    NOTIFICATION_ALERTS,
    DESKTOP_APPROVAL_STRATEGY,
    EXTERNAL_PUSH_CHANNELS,
    EXTERNAL_PUSH_CHANNEL_EDITOR,
    NOTIFICATION_SOUNDS,
    AI_ASSIST,
    AI_ASSIST_ENGINE,
    AI_ASSIST_DICTATION,
    SMART_TRANSLATION,
    SMART_TRANSLATION_ENGINE,
    AI_ASSIST_LOGS,
    TIPS,
    HOST_UPDATES;

    val title: String
        get() = when (this) {
            MAIN -> "设置".loc
            PAIRED_HOSTS -> "已配对主机".loc
            NETWORK_DIAGNOSTICS -> "网络连接与诊断".loc
            FONT_SIZE -> "字号缩放".loc
            HOME_LIST -> "首页界面".loc
            HOME_BOTTOM_BAR -> "首页底栏".loc
            QUICK_NEW_CHAT_TARGET -> "默认新建目标".loc
            CHAT_INTERFACE -> "对话界面".loc
            INPUT_INTERACTION -> "输入与交互".loc
            FILES_AND_STORAGE -> "文件与存储".loc
            AGENT_PERMISSIONS -> "Agent 权限模式".loc
            LIVE_ACTIVITIES -> "实时活动".loc
            NOTIFICATION_ALERTS -> "提醒内容".loc
            DESKTOP_APPROVAL_STRATEGY -> when (L10n.currentLang) {
                L10n.AppLang.EN -> "Approvals While Active"
                L10n.AppLang.JA -> "在席時の承認通知"
                L10n.AppLang.TR -> "Etkin İken Onaylar"
                L10n.AppLang.VI -> "Phê duyệt khi dùng máy"
                L10n.AppLang.KO -> "자리 있을 때 승인 알림"
                L10n.AppLang.PT_BR -> "Aprovações no Computador"
                L10n.AppLang.RU -> "Одобрения за ПК"
                L10n.AppLang.ES -> "Aprobaciones al estar activo"
                L10n.AppLang.DE -> "Freigaben am Desktop"
                L10n.AppLang.FR -> "Approbations au bureau"
                L10n.AppLang.ID -> "Persetujuan Saat Aktif"
                L10n.AppLang.TH -> "การอนุมัติขณะอยู่หน้าคอม"
                L10n.AppLang.IT -> "Approvazioni al desktop"
                L10n.AppLang.PL -> "Zatwierdzenia przy komputerze"
                L10n.AppLang.AR -> "موافقات سطح المكتب"
                L10n.AppLang.UK -> "Підтвердження на ПК"
                L10n.AppLang.HE -> "אישורים במחשב"
                L10n.AppLang.MS -> "Kelulusan Desktop"
                L10n.AppLang.ZH_HANT -> "在席待審核"
                L10n.AppLang.ZH -> "在席待审批"
            }
            EXTERNAL_PUSH_CHANNELS -> "外部推送渠道".loc
            EXTERNAL_PUSH_CHANNEL_EDITOR -> "编辑推送渠道".loc
            NOTIFICATION_SOUNDS -> "通知提示音".loc
            AI_ASSIST -> when (L10n.currentLang) {
                L10n.AppLang.EN -> "AI Assist"
                L10n.AppLang.JA -> "AI アシスト"
                L10n.AppLang.TR -> "AI Yardımcı"
                L10n.AppLang.VI -> "Trợ lý AI"
                L10n.AppLang.KO -> "AI 어시스트"
                L10n.AppLang.PT_BR -> "Assistente de IA"
                L10n.AppLang.RU -> "ИИ-ассистент"
                L10n.AppLang.ES -> "Asistente IA"
                L10n.AppLang.DE -> "KI-Assistent"
                L10n.AppLang.FR -> "Assistant IA"
                L10n.AppLang.ID -> "Asisten AI"
                L10n.AppLang.TH -> "ผู้ช่วย AI"
                L10n.AppLang.IT -> "Assistente AI"
                L10n.AppLang.PL -> "Asystent AI"
                L10n.AppLang.AR -> "مساعد AI"
                L10n.AppLang.UK -> "AI-помічник"
                L10n.AppLang.HE -> "עוזר AI"
                L10n.AppLang.MS -> "Pembantu AI"
                L10n.AppLang.ZH_HANT -> "智慧輔助"
                L10n.AppLang.ZH -> "智能辅助"
            }
            AI_ASSIST_ENGINE -> when (L10n.currentLang) {
                L10n.AppLang.EN -> "Inference Engine"
                L10n.AppLang.JA -> "推論エンジン"
                L10n.AppLang.TR -> "Çıkarım Motoru"
                L10n.AppLang.VI -> "Công cụ suy luận"
                L10n.AppLang.KO -> "추론 엔진"
                L10n.AppLang.PT_BR -> "Motor de Inferência"
                L10n.AppLang.RU -> "Движок инференса"
                L10n.AppLang.ES -> "Motor de inferencia"
                L10n.AppLang.DE -> "Inferenz-Engine"
                L10n.AppLang.FR -> "Moteur d'inférence"
                L10n.AppLang.ID -> "Mesin Inferensi"
                L10n.AppLang.TH -> "เอนจินประมวลผล"
                L10n.AppLang.IT -> "Motore di inferenza"
                L10n.AppLang.PL -> "Silnik wnioskowania"
                L10n.AppLang.AR -> "محرك الاستدلال"
                L10n.AppLang.UK -> "Рушій інференсу"
                L10n.AppLang.HE -> "מנוע הסקה"
                L10n.AppLang.MS -> "Enjin Inferens"
                L10n.AppLang.ZH_HANT -> "推論引擎"
                L10n.AppLang.ZH -> "推理引擎"
            }
            AI_ASSIST_DICTATION -> "语音识别引擎".loc
            SMART_TRANSLATION -> when (L10n.currentLang) {
                L10n.AppLang.EN -> "Smart Translation"
                L10n.AppLang.JA -> "スマート翻訳"
                L10n.AppLang.TR -> "Akıllı Çeviri"
                L10n.AppLang.VI -> "Dịch thông minh"
                L10n.AppLang.KO -> "스마트 번역"
                L10n.AppLang.PT_BR -> "Tradução Inteligente"
                L10n.AppLang.RU -> "Умный перевод"
                L10n.AppLang.ES -> "Traducción inteligente"
                L10n.AppLang.DE -> "Intelligente Übersetzung"
                L10n.AppLang.FR -> "Traduction intelligente"
                L10n.AppLang.ID -> "Terjemahan Cerdas"
                L10n.AppLang.TH -> "การแปลอัจฉริยะ"
                L10n.AppLang.IT -> "Traduzione intelligente"
                L10n.AppLang.PL -> "Inteligentne tłumaczenie"
                L10n.AppLang.AR -> "الترجمة الذكية"
                L10n.AppLang.UK -> "Розумний переклад"
                L10n.AppLang.HE -> "תרגום חכם"
                L10n.AppLang.MS -> "Terjemahan Pintar"
                L10n.AppLang.ZH_HANT -> "智慧翻譯"
                L10n.AppLang.ZH -> "智能翻译"
            }
            SMART_TRANSLATION_ENGINE -> when (L10n.currentLang) {
                L10n.AppLang.EN -> "Translation Engine"
                L10n.AppLang.JA -> "翻訳推論チャネル"
                L10n.AppLang.TR -> "Çeviri Motoru"
                L10n.AppLang.VI -> "Công cụ dịch"
                L10n.AppLang.KO -> "번역 엔진"
                L10n.AppLang.PT_BR -> "Motor de Tradução"
                L10n.AppLang.RU -> "Движок перевода"
                L10n.AppLang.ES -> "Motor de traducción"
                L10n.AppLang.DE -> "Übersetzungs-Engine"
                L10n.AppLang.FR -> "Moteur de traduction"
                L10n.AppLang.ID -> "Mesin Terjemahan"
                L10n.AppLang.TH -> "เอนจินแปลภาษา"
                L10n.AppLang.IT -> "Motore di traduzione"
                L10n.AppLang.PL -> "Silnik tłumaczenia"
                L10n.AppLang.AR -> "محرك الترجمة"
                L10n.AppLang.UK -> "Рушій перекладу"
                L10n.AppLang.HE -> "מנוע תרגום"
                L10n.AppLang.MS -> "Enjin Terjemahan"
                L10n.AppLang.ZH_HANT -> "翻譯推論通道"
                L10n.AppLang.ZH -> "翻译推理通道"
            }
            AI_ASSIST_LOGS -> when (L10n.currentLang) {
                L10n.AppLang.EN -> "Translation Logs"
                L10n.AppLang.JA -> "翻訳ログ"
                L10n.AppLang.TR -> "Çeviri Günlükleri"
                L10n.AppLang.VI -> "Nhật ký dịch thuật"
                L10n.AppLang.KO -> "번역 로그"
                L10n.AppLang.PT_BR -> "Logs de Tradução"
                L10n.AppLang.RU -> "Логи перевода"
                L10n.AppLang.ES -> "Registros de traducción"
                L10n.AppLang.DE -> "Übersetzungs-Logs"
                L10n.AppLang.FR -> "Journaux de traduction"
                L10n.AppLang.ID -> "Log Terjemahan"
                L10n.AppLang.TH -> "บันทึกการแปล"
                L10n.AppLang.IT -> "Log di traduzione"
                L10n.AppLang.PL -> "Logi tłumaczenia"
                L10n.AppLang.AR -> "سجلات الترجمة"
                L10n.AppLang.UK -> "Журнали перекладу"
                L10n.AppLang.HE -> "יומני תרגום"
                L10n.AppLang.MS -> "Log Terjemahan"
                L10n.AppLang.ZH_HANT -> "翻譯診斷日誌"
                L10n.AppLang.ZH -> "翻译诊断日志"
            }
            TIPS -> "手势与使用技巧".loc
            HOST_UPDATES -> "宿主机更新".loc
        }
}

internal data class SettingsPopResult(
    val nextStack: SettingsNavStack,
    val poppedPage: SettingsSubpage?,
    val shouldDismissSheet: Boolean
)

/**
 * Pure immutable multi-level back-stack for Settings navigation (L1 -> L2 -> L3 -> ...).
 * Guarantees:
 * - Root entry is always [SettingsSubpage.MAIN].
 * - Pushing a duplicate top is a no-op.
 * - Pushing an already-present ancestor unwinds cleanly without duplicating composition keys.
 * - Popping removes exactly one level (L3 -> L2 -> L1) and signals dismissal only when at root.
 */
internal data class SettingsNavStack(
    val entries: List<SettingsSubpage> = listOf(SettingsSubpage.MAIN)
) {
    init {
        require(entries.isNotEmpty()) { "SettingsNavStack must not be empty" }
        require(entries.first() == SettingsSubpage.MAIN) { "SettingsNavStack root must be MAIN" }
    }

    val current: SettingsSubpage get() = entries.last()
    val parent: SettingsSubpage? get() = if (entries.size > 1) entries[entries.lastIndex - 1] else null
    val depth: Int get() = entries.size
    val canPop: Boolean get() = entries.size > 1
    val isAtRoot: Boolean get() = entries.size == 1

    fun push(target: SettingsSubpage): SettingsNavStack {
        if (target == current) return this
        if (target == SettingsSubpage.MAIN) return SettingsNavStack(listOf(SettingsSubpage.MAIN))
        val existingIdx = entries.indexOf(target)
        if (existingIdx >= 0) {
            return SettingsNavStack(entries.subList(0, existingIdx + 1))
        }
        return SettingsNavStack(entries + target)
    }

    fun pop(): SettingsPopResult {
        if (entries.size <= 1) {
            return SettingsPopResult(
                nextStack = this,
                poppedPage = null,
                shouldDismissSheet = true
            )
        }
        return SettingsPopResult(
            nextStack = SettingsNavStack(entries.dropLast(1)),
            poppedPage = entries.last(),
            shouldDismissSheet = false
        )
    }

    fun parentOf(index: Int): SettingsSubpage? =
        if (index in 1 until entries.size) entries[index - 1] else null

    fun backLabelFor(index: Int): String =
        parentOf(index)?.title ?: SettingsSubpage.MAIN.title
}
