package com.antigravity.mobile.data.service

import com.antigravity.mobile.ui.util.loc
import java.util.Locale

enum class AlertSoundCategory(
    val wireKey: String,
    val defaultSoundId: String
) {
    COMPLETE("complete", PreferencesManager.DEFAULT_COMPLETE_SOUND),
    ACTION("action", PreferencesManager.DEFAULT_ACTION_SOUND),
    ERROR("error", PreferencesManager.DEFAULT_ERROR_SOUND);

    companion object {
        fun fromWireKey(raw: String?): AlertSoundCategory? {
            val clean = raw?.trim()?.lowercase(Locale.ROOT).orEmpty()
            return entries.firstOrNull { it.wireKey == clean }
        }
    }
}

data class NotificationSoundOption(
    val id: String,
    val nameZh: String,
    val subtitleZh: String,
    val isSilent: Boolean = false,
    val isSystemDefault: Boolean = false
) {
    val displayName: String
        get() = nameZh.loc

    val subtitle: String
        get() = subtitleZh.loc

    companion object {
        const val SOUND_DEFAULT = "default"
        const val SOUND_SILENCE = "silence"
        const val SOUND_SYSTEM_PICKED = "system_picked"

        val BUNDLED_SOUND_IDS: Set<String> = setOf(
            "alarm",
            "anticipate",
            "bell",
            "chime",
            "electronic",
            "fanfare",
            "glass",
            "horn",
            "paymentsuccess",
            "suspense"
        )

        val completeOptions: List<NotificationSoundOption> = listOf(
            NotificationSoundOption("glass", "玻璃清脆", "默认 · 清脆叮叮声"),
            NotificationSoundOption("chime", "清脆风铃", "柔和双音风铃"),
            NotificationSoundOption("bell", "经典铃铛", "明亮单音提醒"),
            NotificationSoundOption("paymentsuccess", "清脆双响", "轻快确认音效"),
            NotificationSoundOption("fanfare", "欢快号角", "阶段性里程碑"),
            NotificationSoundOption(SOUND_DEFAULT, "系统默认", "跟随系统默认提示音", isSystemDefault = true),
            NotificationSoundOption(SOUND_SILENCE, "静音", "仅横幅提醒不发声", isSilent = true)
        )

        val actionOptions: List<NotificationSoundOption> = listOf(
            NotificationSoundOption("alarm", "急促滴嘟", "默认 · 强提醒警报"),
            NotificationSoundOption("electronic", "电子警示", "科技感高频双音"),
            NotificationSoundOption("anticipate", "温和期待", "不刺耳的渐进提示"),
            NotificationSoundOption("horn", "号角提醒", "穿透力强"),
            NotificationSoundOption(SOUND_DEFAULT, "系统默认", "跟随系统默认提示音", isSystemDefault = true),
            NotificationSoundOption(SOUND_SILENCE, "静音", "仅横幅提醒不发声", isSilent = true)
        )

        val errorOptions: List<NotificationSoundOption> = listOf(
            NotificationSoundOption("suspense", "悬疑低音", "默认 · 低沉警示音效"),
            NotificationSoundOption("electronic", "电子警示", "科技感高频双音"),
            NotificationSoundOption("alarm", "急促滴嘟", "强提醒警报"),
            NotificationSoundOption("horn", "号角提醒", "穿透力强"),
            NotificationSoundOption("bell", "经典铃铛", "明亮单音提醒"),
            NotificationSoundOption(SOUND_DEFAULT, "系统默认", "跟随系统默认提示音", isSystemDefault = true),
            NotificationSoundOption(SOUND_SILENCE, "静音", "仅横幅提醒不发声", isSilent = true)
        )

        fun optionsFor(category: AlertSoundCategory): List<NotificationSoundOption> = when (category) {
            AlertSoundCategory.COMPLETE -> completeOptions
            AlertSoundCategory.ACTION -> actionOptions
            AlertSoundCategory.ERROR -> errorOptions
        }

        fun displayName(forId: String, inOptions: List<NotificationSoundOption>): String {
            val clean = forId.trim().lowercase(Locale.ROOT)
                .let { if (it == "none") SOUND_SILENCE else it }
            return inOptions.firstOrNull { it.id == clean }?.displayName ?: clean
        }

        fun displayName(
            category: AlertSoundCategory,
            rawId: String?,
            systemSoundTitle: String? = null
        ): String {
            val normalized = normalizeSoundId(category, rawId)
            if (normalized == SOUND_SYSTEM_PICKED) {
                return systemSoundTitle?.trim()?.takeIf { it.isNotEmpty() } ?: "系统提示音".loc
            }
            return displayName(normalized, optionsFor(category))
        }

        fun normalizeSoundId(category: AlertSoundCategory, rawId: String?): String {
            val clean = rawId
                ?.trim()
                ?.lowercase(Locale.ROOT)
                ?.removeSuffix(".caf")
                ?.removeSuffix(".ogg")
                ?.removeSuffix(".wav")
                ?.removeSuffix(".mp3")
                .orEmpty()
            return when {
                clean.isEmpty() -> category.defaultSoundId
                clean == "none" || clean == "silence" || clean == "silent" -> SOUND_SILENCE
                clean == SOUND_DEFAULT -> SOUND_DEFAULT
                clean == SOUND_SYSTEM_PICKED -> SOUND_SYSTEM_PICKED
                clean == "failure" -> "suspense"
                clean in BUNDLED_SOUND_IDS -> clean
                else -> category.defaultSoundId
            }
        }

        /**
         * Resolves the wire sound ID synced to the gateway.
         * System-picked Android ringtones live in local NotificationChannels and sync as "default"
         * so legacy fallback paths remain valid without leaking local content:// URIs.
         */
        fun wireSoundId(category: AlertSoundCategory, rawId: String?): String {
            val normalized = normalizeSoundId(category, rawId)
            return if (normalized == SOUND_SYSTEM_PICKED) SOUND_DEFAULT else normalized
        }

        /**
         * Classifies the URI string returned by `RingtoneManager.ACTION_RINGTONE_PICKER`.
         */
        fun classifyPickedRingtoneUri(
            pickedUri: String?,
            defaultNotificationUri: String?
        ): String {
            val cleanPicked = pickedUri?.trim().orEmpty()
            if (cleanPicked.isEmpty()) return SOUND_SILENCE
            val cleanDefault = defaultNotificationUri?.trim().orEmpty()
            if (cleanDefault.isNotEmpty() && cleanPicked == cleanDefault) return SOUND_DEFAULT
            return SOUND_SYSTEM_PICKED
        }

        fun channelIdFor(
            category: AlertSoundCategory,
            soundId: String?,
            systemSoundGen: Int = 0
        ): String {
            val normalized = normalizeSoundId(category, soundId)
            if (normalized == SOUND_SYSTEM_PICKED) {
                return if (systemSoundGen > 0) {
                    "antigravity_${category.wireKey}_sys_$systemSoundGen"
                } else {
                    "antigravity_${category.wireKey}_$SOUND_DEFAULT"
                }
            }
            return "antigravity_${category.wireKey}_$normalized"
        }

        fun isSoundChannelId(channelId: String): Boolean {
            return AlertSoundCategory.entries.any { cat ->
                channelId.startsWith("antigravity_${cat.wireKey}_")
            }
        }

        fun isSoundChannelForCategory(channelId: String, category: AlertSoundCategory): Boolean {
            return channelId.startsWith("antigravity_${category.wireKey}_")
        }

        /**
         * Classifies a notification event into COMPLETE / ACTION / ERROR matching Gateway `apns.go`.
         */
        fun classifyAlertCategory(
            category: String?,
            level: String?,
            rawTitle: String? = null
        ): AlertSoundCategory {
            val cat = category?.trim()?.lowercase(Locale.ROOT).orEmpty()
            val lvl = level?.trim()?.lowercase(Locale.ROOT).orEmpty()
            val isTimeSensitive = lvl == "timesensitive" || lvl == "time-sensitive"

            when (cat) {
                "antigravity_action", "antigravity_action_high", "antigravity_action_review", "antigravity_action_question", "antigravity_proceed" ->
                    return AlertSoundCategory.ACTION
                "antigravity_complete" ->
                    return AlertSoundCategory.COMPLETE
                "antigravity_error", "cockpit_alert", "task_stall_alert", "cache_miss_alert" ->
                    return AlertSoundCategory.ERROR
                "quota_alert" ->
                    return if (isTimeSensitive) AlertSoundCategory.ACTION else AlertSoundCategory.COMPLETE
            }

            if (cat.isNotEmpty()) {
                if (cat.contains("error") || cat.contains("fail") || cat.contains("stall") ||
                    cat.contains("cache_miss") || cat.contains("cockpit")
                ) {
                    return AlertSoundCategory.ERROR
                }
                if (cat.contains("action") || cat.contains("proceed") || cat.contains("approval")) {
                    return AlertSoundCategory.ACTION
                }
                if (cat.contains("complete") || cat.contains("done") || cat.contains("finish")) {
                    return AlertSoundCategory.COMPLETE
                }
            }

            if (isTimeSensitive) {
                return AlertSoundCategory.ACTION
            }

            val title = rawTitle?.trim()?.lowercase(Locale.ROOT).orEmpty()
            if (title.isNotEmpty()) {
                if (title.contains("失败") || title.contains("异常") || title.contains("错误") ||
                    title.contains("卡顿") || title.contains("失敗") || title.contains("異常") ||
                    title.contains("錯誤") || title.contains("卡頓") || title.contains("エラー") ||
                    title.contains("停滞") || title.contains("error") || title.contains("failed") ||
                    title.contains("stalled") || title.contains("hata") || title.contains("başarısız") ||
                    title.contains("takıldı") || title.contains("thất bại") || title.contains("lỗi") ||
                    title.contains("bất thường") || title.contains("실패") || title.contains("오류") ||
                    title.contains("이상") || title.contains("falha") || title.contains("falhou") ||
                    title.contains("erro") || title.contains("travado") ||
                    title.contains("ошибка") || title.contains("сбой") || title.contains("не удалось") ||
                    title.contains("завис") || title.contains("falló") || title.contains("fallo") ||
                    title.contains("bloqueado") || title.contains("atascado") ||
                    title.contains("fehler") || title.contains("fehlgeschlagen") ||
                    title.contains("hängt") || title.contains("stockt") ||
                    title.contains("erreur") || title.contains("échec") ||
                    title.contains("échoué") || title.contains("bloqué") ||
                    title.contains("gagal") || title.contains("kesalahan") ||
                    title.contains("macet") || title.contains("terhenti") ||
                    title.contains("ข้อผิดพลาด") || title.contains("ล้มเหลว") ||
                    title.contains("ผิดพลาด") || title.contains("ค้าง") ||
                    title.contains("errore") || title.contains("fallito") ||
                    title.contains("non riuscito") || title.contains("bloccato") ||
                    title.contains("błąd") || title.contains("niepowodzenie") ||
                    title.contains("nie udało się") || title.contains("zablokowane") ||
                    title.contains("zawieszone") ||
                    title.contains("خطأ") || title.contains("فشل") ||
                    title.contains("تعذّر") || title.contains("متوقف") ||
                    title.contains("عالق") ||
                    title.contains("помилка") || title.contains("збій") ||
                    title.contains("не вдалося") || title.contains("завис") ||
                    title.contains("שגיאה") || title.contains("שגיאת") || title.contains("נכשל") ||
                    title.contains("תקוע") ||
                    title.contains("ralat") || title.contains("tersekat") ||
                    title.contains("terhenti")
                ) {
                    return AlertSoundCategory.ERROR
                }
                if (title.contains("审批") || title.contains("确认") || title.contains("高危") ||
                    title.contains("審批") || title.contains("確認") || title.contains("承認") ||
                    title.contains("高リスク") || title.contains("approval") || title.contains("confirm") ||
                    title.contains("proceed") || title.contains("onay") || title.contains("doğrula") ||
                    title.contains("phê duyệt") || title.contains("xác nhận") || title.contains("rủi ro cao") ||
                    title.contains("승인") || title.contains("확인") || title.contains("고위험") ||
                    title.contains("aprovação") || title.contains("aprovar") || title.contains("confirmar") ||
                    title.contains("confirmação") || title.contains("alto risco") || title.contains("prosseguir") ||
                    title.contains("одобрени") || title.contains("подтверд") || title.contains("подтвержд") ||
                    title.contains("высокий риск") || title.contains("высокого риска") || title.contains("продолжить") ||
                    title.contains("aprobación") || title.contains("aprobar") || title.contains("confirmación") ||
                    title.contains("alto riesgo") || title.contains("continuar") ||
                    title.contains("genehmigung") || title.contains("genehmigen") ||
                    title.contains("bestätigung") || title.contains("bestätigen") ||
                    title.contains("hohes risiko") || title.contains("fortfahren") ||
                    title.contains("approbation") || title.contains("approuver") ||
                    title.contains("confirmation") || title.contains("confirmer") ||
                    title.contains("risque élevé") || title.contains("continuer") ||
                    title.contains("persetujuan") || title.contains("setujui") ||
                    title.contains("konfirmasi") || title.contains("risiko tinggi") ||
                    title.contains("lanjutkan") ||
                    title.contains("อนุมัติ") || title.contains("ยืนยัน") ||
                    title.contains("ความเสี่ยงสูง") || title.contains("ดำเนินการต่อ") ||
                    title.contains("approvazione") || title.contains("approva") ||
                    title.contains("conferma") || title.contains("rischio elevato") ||
                    title.contains("continua") ||
                    title.contains("zatwierdzenie") || title.contains("zatwierdź") ||
                    title.contains("potwierdzenie") || title.contains("potwierdź") ||
                    title.contains("wysokie ryzyko") || title.contains("kontynuuj") ||
                    title.contains("موافقة") || title.contains("تأكيد") ||
                    title.contains("مخاطر عالية") || title.contains("متابعة") ||
                    title.contains("схвален") || title.contains("підтверд") ||
                    title.contains("високий ризик") || title.contains("продовжити") ||
                    title.contains("אישור") || title.contains("אימות") ||
                    title.contains("סיכון גבוה") || title.contains("המשך") ||
                    title.contains("kelulusan") || title.contains("luluskan") ||
                    title.contains("pengesahan") || title.contains("sahkan") ||
                    title.contains("teruskan")
                ) {
                    return AlertSoundCategory.ACTION
                }
            }

            return AlertSoundCategory.COMPLETE
        }
    }
}
