package com.antigravity.mobile.data.model

import com.antigravity.mobile.ui.util.L10n
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.add
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import kotlinx.serialization.json.putJsonArray
import java.net.URL
import java.util.Locale

/**
 * 外部推送渠道类型枚举（与网关 internal/notifier/webhook_store.go 及 Web 端 push_channels.js 1:1 对齐）。
 */
enum class ExternalPushChannelType(
    val wire: String,
    val badgeText: String,
    val labelKey: String,
    val segmentLabelKey: String,
    val isBrandLiteral: Boolean,
    val secretLabelKey: String?,
    val urlPlaceholder: String
) {
    BARK(
        wire = "bark",
        badgeText = "B",
        labelKey = "Bark",
        segmentLabelKey = "Bark",
        isBrandLiteral = true,
        secretLabelKey = null,
        urlPlaceholder = "https://api.day.app/your_device_key"
    ),
    FEISHU(
        wire = "feishu",
        badgeText = "飞",
        labelKey = "飞书",
        segmentLabelKey = "飞书",
        isBrandLiteral = false,
        secretLabelKey = "加签密钥",
        urlPlaceholder = "https://open.feishu.cn/open-apis/bot/v2/hook/..."
    ),
    DINGTALK(
        wire = "dingtalk",
        badgeText = "钉",
        labelKey = "钉钉",
        segmentLabelKey = "钉钉",
        isBrandLiteral = false,
        secretLabelKey = "加签密钥",
        urlPlaceholder = "https://oapi.dingtalk.com/robot/send?access_token=..."
    ),
    TELEGRAM(
        wire = "telegram",
        badgeText = "TG",
        labelKey = "Telegram",
        segmentLabelKey = "Telegram",
        isBrandLiteral = true,
        secretLabelKey = null,
        urlPlaceholder = ""
    ),
    DISCORD(
        wire = "discord",
        badgeText = "DC",
        labelKey = "Discord",
        segmentLabelKey = "Discord",
        isBrandLiteral = true,
        secretLabelKey = null,
        urlPlaceholder = "https://discord.com/api/webhooks/..."
    ),
    SLACK(
        wire = "slack",
        badgeText = "SL",
        labelKey = "Slack",
        segmentLabelKey = "Slack",
        isBrandLiteral = true,
        secretLabelKey = null,
        urlPlaceholder = "https://hooks.slack.com/services/..."
    ),
    WEBHOOK(
        wire = "webhook",
        badgeText = "WH",
        labelKey = "通用 Webhook",
        segmentLabelKey = "Webhook",
        isBrandLiteral = false,
        secretLabelKey = "签名密钥",
        urlPlaceholder = "https://example.com/webhook"
    );

    val usesUrl: Boolean
        get() = this != TELEGRAM

    val usesSecret: Boolean
        get() = this == FEISHU || this == DINGTALK || this == WEBHOOK

    companion object {
        fun fromWire(raw: String?): ExternalPushChannelType {
            val clean = raw?.trim()?.lowercase(Locale.ROOT).orEmpty()
            return entries.firstOrNull { it.wire == clean } ?: BARK
        }

        fun defaultTypeFor(lang: L10n.AppLang = L10n.currentLang): ExternalPushChannelType =
            if (lang == L10n.AppLang.ZH) BARK else TELEGRAM

        /**
         * 4-vs-4 语种自适应创建页服务商列表：
         * - 简体中文：Bark / 飞书 / 钉钉 / Webhook（默认 Bark）
         * - 其余 13 语种（含繁中）：Telegram / Discord / Slack / Webhook（默认 Telegram）
         * 编辑已有跨语种旧渠道时保留其类型，确保零数据丢失。
         */
        fun selectableTypes(
            lang: L10n.AppLang = L10n.currentLang,
            editingType: ExternalPushChannelType? = null
        ): List<ExternalPushChannelType> {
            val base = if (lang == L10n.AppLang.ZH) {
                listOf(BARK, FEISHU, DINGTALK, WEBHOOK)
            } else {
                listOf(TELEGRAM, DISCORD, SLACK, WEBHOOK)
            }
            return if (editingType != null && editingType !in base) base + editingType else base
        }
    }
}

/**
 * 外部推送可订阅的 6 类事件（顺序严格对齐网关 canonicalPushEventOrder）。
 */
enum class ExternalPushEventKey(
    val wire: String,
    val labelKey: String
) {
    ACTION("action", "审批 / 提问"),
    PROCEED("proceed", "方案确认"),
    COMPLETE("complete", "完成 / 失败"),
    STALL("stall", "任务卡死"),
    QUOTA("quota", "低额度预警"),
    COCKPIT("cockpit", "座舱离线");

    companion object {
        fun fromWire(raw: String?): ExternalPushEventKey? {
            val clean = raw?.trim()?.lowercase(Locale.ROOT).orEmpty()
            return entries.firstOrNull { it.wire == clean }
        }
    }
}

/**
 * Bark 推送点击跳转模式。
 */
enum class ExternalPushClickMode(
    val wire: String,
    val labelKey: String
) {
    AUTO("auto", "自动适配"),
    APP("app", "原生 App (antigravity://)"),
    WEB("web", "Web 控制台"),
    NONE("none", "不跳转");

    companion object {
        fun fromWire(raw: String?): ExternalPushClickMode {
            val clean = raw?.trim()?.lowercase(Locale.ROOT).orEmpty()
            return entries.firstOrNull { it.wire == clean } ?: AUTO
        }
    }
}

/**
 * 外部推送渠道支持的 14 语种 + 跟随网关默认（code = ""）。
 */
data class ExternalPushLangOption(
    val code: String,
    val label: String,
    val isGatewayDefault: Boolean = false
)

enum class ExternalPushBadgeTone {
    ENV,
    E2EE,
    RECALL,
    SIGNED,
    WEB
}

data class ExternalPushBadge(
    val labelKey: String,
    val tone: ExternalPushBadgeTone,
    val skipI18n: Boolean = false
)

/**
 * 脱敏后的外部推送渠道模型，与网关 `MaskedPushChannel` 全部字段 1:1 对齐。
 * 网关永远不下发明文 url / secret / bot_token / encryption_key。
 */
@Serializable
data class ExternalPushChannel(
    val id: String = "",
    val type: String = "bark",
    val name: String = "",
    val enabled: Boolean = true,
    val source: String = "store",
    val lang: String = "",
    val events: List<String> = emptyList(),
    @SerialName("url_masked") val urlMasked: String = "",
    @SerialName("has_url") val hasUrl: Boolean = false,
    @SerialName("has_secret") val hasSecret: Boolean = false,
    @SerialName("has_bot_token") val hasBotToken: Boolean = false,
    @SerialName("chat_id") val chatId: String = "",
    @SerialName("has_encryption_key") val hasEncryptionKey: Boolean = false,
    val group: String = "",
    @SerialName("icon_url") val iconUrl: String = "",
    @SerialName("auto_recall") val autoRecall: Boolean = true,
    @SerialName("click_mode") val clickMode: String = "auto",
    @SerialName("web_base_url") val webBaseUrl: String = ""
) {
    val channelType: ExternalPushChannelType
        get() = ExternalPushChannelType.fromWire(type)

    val isEnv: Boolean
        get() = source.equals("env", ignoreCase = true)

    val effectiveClickMode: ExternalPushClickMode
        get() = ExternalPushClickMode.fromWire(clickMode)
}

@Serializable
data class ExternalPushChannelsResponse(
    val channels: List<ExternalPushChannel> = emptyList()
)

@Serializable
data class ExternalPushChannelSingleResponse(
    val channel: ExternalPushChannel? = null
)

/**
 * 外部推送渠道新建 / 编辑 / 只读查看表单草稿状态机。
 * 严格遵循 dfd4f295 安全规则：
 * - 跨渠道类型切换时立即清空 URL 与全部已存密钥标志/输入，防止跨类型错误继承；
 * - 同类型编辑时监测 URL 变更，提示用户重新填写密钥且不再宣称保留旧密钥；
 * - 留空密钥字段在同类型且未换址时保留原凭据，勾选 clear_* 时显式清除。
 */
data class ExternalPushChannelDraft(
    val editingChannelId: String? = null,
    val originalType: ExternalPushChannelType? = null,
    val isEnv: Boolean = false,
    val type: ExternalPushChannelType = ExternalPushChannelType.BARK,
    val name: String = "",
    val enabled: Boolean = true,
    val lang: String = "",
    val selectedEvents: List<ExternalPushEventKey> = ExternalPushEventKey.entries,
    val url: String = "",
    val urlMasked: String = "",
    val hasStoredUrl: Boolean = false,
    val secret: String = "",
    val hasStoredSecret: Boolean = false,
    val clearSecret: Boolean = false,
    val botToken: String = "",
    val hasStoredBotToken: Boolean = false,
    val clearBotToken: Boolean = false,
    val chatId: String = "",
    val encryptionKey: String = "",
    val hasStoredEncryptionKey: Boolean = false,
    val clearEncryptionKey: Boolean = false,
    val group: String = "Antigravity",
    val iconUrl: String = "",
    val autoRecall: Boolean = true,
    val clickMode: ExternalPushClickMode = ExternalPushClickMode.AUTO,
    val webBaseUrl: String = ""
) {
    val isEditing: Boolean
        get() = !editingChannelId.isNullOrBlank()

    val isSameTypeEdit: Boolean
        get() = isEditing && originalType == type

    val effectiveHasStoredUrl: Boolean
        get() = isSameTypeEdit && hasStoredUrl

    val effectiveHasStoredSecret: Boolean
        get() = isSameTypeEdit && hasStoredSecret

    val effectiveHasStoredBotToken: Boolean
        get() = isSameTypeEdit && hasStoredBotToken

    val effectiveHasStoredEncryptionKey: Boolean
        get() = isSameTypeEdit && hasStoredEncryptionKey

    /** 同类型编辑态下用户键入了新推送地址（后端会在换址时主动清除旧密钥）。 */
    val isUrlModified: Boolean
        get() = isSameTypeEdit && type.usesUrl && url.trim().isNotEmpty()

    /** 同类型未换址时已存密钥仍可留空保留；一旦修改地址，不再声称保留原密钥。 */
    val hasPreservableSecret: Boolean
        get() = effectiveHasStoredSecret && !isUrlModified

    val hasPreservableEncryptionKey: Boolean
        get() = effectiveHasStoredEncryptionKey && !isUrlModified

    val hasPreservableBotToken: Boolean
        get() = effectiveHasStoredBotToken

    /** 是否应显示换址清空旧密钥的橙色安全警告。 */
    val willClearStoredSecretOnUrlChange: Boolean
        get() = isUrlModified && (
            (type == ExternalPushChannelType.BARK && effectiveHasStoredEncryptionKey) ||
                (type.usesSecret && effectiveHasStoredSecret)
            )

    /**
     * 切换推送渠道类型：强制清空 URL、脱敏预览以及所有密钥输入与已存标志（对齐 dfd4f295）。
     */
    fun switchType(newType: ExternalPushChannelType): ExternalPushChannelDraft {
        if (newType == type) return this
        val nextGroup = if (newType == ExternalPushChannelType.BARK && group.isBlank() && !isEditing) {
            "Antigravity"
        } else {
            group
        }
        return copy(
            type = newType,
            url = "",
            urlMasked = "",
            hasStoredUrl = false,
            secret = "",
            hasStoredSecret = false,
            clearSecret = false,
            botToken = "",
            hasStoredBotToken = false,
            clearBotToken = false,
            chatId = "",
            encryptionKey = "",
            hasStoredEncryptionKey = false,
            clearEncryptionKey = false,
            group = nextGroup
        )
    }

    fun withSecret(value: String): ExternalPushChannelDraft = copy(
        secret = value,
        clearSecret = if (value.trim().isNotEmpty()) false else clearSecret
    )

    fun withClearSecret(clear: Boolean): ExternalPushChannelDraft = copy(
        clearSecret = clear,
        secret = if (clear) "" else secret
    )

    fun withBotToken(value: String): ExternalPushChannelDraft = copy(
        botToken = value,
        clearBotToken = if (value.trim().isNotEmpty()) false else clearBotToken
    )

    fun withClearBotToken(clear: Boolean): ExternalPushChannelDraft = copy(
        clearBotToken = clear,
        botToken = if (clear) "" else botToken
    )

    fun withEncryptionKey(value: String): ExternalPushChannelDraft = copy(
        encryptionKey = value,
        clearEncryptionKey = if (value.trim().isNotEmpty()) false else clearEncryptionKey
    )

    fun withClearEncryptionKey(clear: Boolean): ExternalPushChannelDraft = copy(
        clearEncryptionKey = clear,
        encryptionKey = if (clear) "" else encryptionKey
    )

    fun withToggledEvent(eventKey: ExternalPushEventKey): ExternalPushChannelDraft = copy(
        selectedEvents = ExternalPushValidator.toggleEventSelection(selectedEvents, eventKey)
    )

    /**
     * 校验表单草稿；返回简体中文错误 key（交由 `.loc` 本地化），null 表示通过。
     */
    fun validate(): String? {
        if (name.trim().isEmpty()) return "请填写渠道名称"

        if (type == ExternalPushChannelType.TELEGRAM) {
            val cleanChatId = chatId.trim()
            val cleanToken = botToken.trim()
            val canKeepToken = hasPreservableBotToken && !clearBotToken
            if (cleanChatId.isEmpty() || (cleanToken.isEmpty() && !canKeepToken)) {
                return "请填写 Bot Token 与 Chat ID"
            }
        } else {
            val rawUrl = url.trim()
            val urlOk = if (type == ExternalPushChannelType.BARK) {
                ExternalPushValidator.isValidBarkTarget(rawUrl)
            } else {
                ExternalPushValidator.isValidHttpUrl(rawUrl)
            }
            if ((rawUrl.isEmpty() && !effectiveHasStoredUrl) || (rawUrl.isNotEmpty() && !urlOk)) {
                return "请填写有效的推送地址"
            }
        }

        val cleanWebBase = webBaseUrl.trim()
        if (cleanWebBase.isNotEmpty() && !ExternalPushValidator.isValidHttpUrl(cleanWebBase)) {
            return "请填写有效的推送地址"
        }
        if (type == ExternalPushChannelType.BARK) {
            val cleanIcon = iconUrl.trim()
            if (cleanIcon.isNotEmpty() && !ExternalPushValidator.isValidHttpUrl(cleanIcon)) {
                return "请填写有效的推送地址"
            }
        }
        return null
    }

    /**
     * 构造与网关 `PushChannelInput` 及 Web `buildChannelPayload` 1:1 一致的请求 JSON。
     */
    fun toRequestJson(includeId: Boolean = false): JsonObject {
        val normalizedEvents = ExternalPushValidator.normalizeSelectedEvents(selectedEvents)
        val wireEvents = if (normalizedEvents.size == ExternalPushEventKey.entries.size) {
            emptyList()
        } else {
            normalizedEvents.map { it.wire }
        }
        return buildJsonObject {
            put("type", type.wire)
            put("name", name.trim())
            put("enabled", enabled)
            put("lang", ExternalPushValidator.normalizeChannelLang(lang))
            putJsonArray("events") {
                wireEvents.forEach { add(it) }
            }
            put("web_base_url", webBaseUrl.trim())
            if (includeId && !editingChannelId.isNullOrBlank()) {
                put("id", editingChannelId)
            }

            when (type) {
                ExternalPushChannelType.BARK -> {
                    val cleanUrl = url.trim()
                    if (cleanUrl.isNotEmpty()) put("url", cleanUrl)
                    val cleanEnc = encryptionKey.trim()
                    if (cleanEnc.isNotEmpty()) {
                        put("encryption_key", cleanEnc)
                        put("clear_encryption_key", false)
                    } else if (clearEncryptionKey) {
                        put("clear_encryption_key", true)
                    }
                    put("group", group.trim())
                    put("icon_url", iconUrl.trim())
                    put("auto_recall", autoRecall)
                    put("click_mode", clickMode.wire)
                }

                ExternalPushChannelType.TELEGRAM -> {
                    put("chat_id", chatId.trim())
                    val cleanToken = botToken.trim()
                    if (cleanToken.isNotEmpty()) {
                        put("bot_token", cleanToken)
                        put("clear_bot_token", false)
                    } else if (clearBotToken) {
                        put("clear_bot_token", true)
                    }
                }

                ExternalPushChannelType.DISCORD,
                ExternalPushChannelType.SLACK -> {
                    val cleanUrl = url.trim()
                    if (cleanUrl.isNotEmpty()) put("url", cleanUrl)
                }

                ExternalPushChannelType.FEISHU,
                ExternalPushChannelType.DINGTALK,
                ExternalPushChannelType.WEBHOOK -> {
                    val cleanUrl = url.trim()
                    if (cleanUrl.isNotEmpty()) put("url", cleanUrl)
                    val cleanSecret = secret.trim()
                    if (cleanSecret.isNotEmpty()) {
                        put("secret", cleanSecret)
                        put("clear_secret", false)
                    } else if (clearSecret) {
                        put("clear_secret", true)
                    }
                }
            }
        }
    }

    companion object {
        fun forCreate(
            defaultType: ExternalPushChannelType = ExternalPushChannelType.defaultTypeFor()
        ): ExternalPushChannelDraft =
            ExternalPushChannelDraft(
                type = defaultType,
                group = if (defaultType == ExternalPushChannelType.BARK) "Antigravity" else "",
                autoRecall = true,
                clickMode = ExternalPushClickMode.AUTO,
                selectedEvents = ExternalPushEventKey.entries
            )

        fun fromChannel(channel: ExternalPushChannel): ExternalPushChannelDraft {
            val resolvedType = channel.channelType
            return ExternalPushChannelDraft(
                editingChannelId = channel.id.takeIf { it.isNotBlank() },
                originalType = resolvedType,
                isEnv = channel.isEnv,
                type = resolvedType,
                name = channel.name,
                enabled = channel.enabled,
                lang = ExternalPushValidator.normalizeChannelLang(channel.lang),
                selectedEvents = ExternalPushValidator.normalizeSelectedEventsFromWire(channel.events),
                url = "",
                urlMasked = channel.urlMasked,
                hasStoredUrl = channel.hasUrl,
                secret = "",
                hasStoredSecret = channel.hasSecret,
                clearSecret = false,
                botToken = "",
                hasStoredBotToken = channel.hasBotToken,
                clearBotToken = false,
                chatId = channel.chatId,
                encryptionKey = "",
                hasStoredEncryptionKey = channel.hasEncryptionKey,
                clearEncryptionKey = false,
                group = channel.group,
                iconUrl = channel.iconUrl,
                autoRecall = channel.autoRecall,
                clickMode = channel.effectiveClickMode,
                webBaseUrl = channel.webBaseUrl
            )
        }
    }
}

/**
 * 纯函数校验、事件归一化、脱敏摘要/徽章构造与演示模式夹具。
 * 无 Android Context 依赖，便于纯 JVM JUnit 单测全覆盖。
 */
object ExternalPushValidator {
    private val BARK_KEY_INVALID_REGEX = Regex("[\\s/?#:]")

    val supportedLanguages: List<ExternalPushLangOption> = listOf(
        ExternalPushLangOption("", "跟随网关默认", isGatewayDefault = true),
        ExternalPushLangOption("zh", "简体中文"),
        ExternalPushLangOption("zh-Hant", "繁體中文"),
        ExternalPushLangOption("en", "English"),
        ExternalPushLangOption("ja", "日本語"),
        ExternalPushLangOption("ko", "한국어"),
        ExternalPushLangOption("tr", "Türkçe"),
        ExternalPushLangOption("vi", "Tiếng Việt"),
        ExternalPushLangOption("pt-BR", "Português"),
        ExternalPushLangOption("ru", "Русский"),
        ExternalPushLangOption("es", "Español"),
        ExternalPushLangOption("de", "Deutsch"),
        ExternalPushLangOption("fr", "Français"),
        ExternalPushLangOption("id", "Bahasa Indonesia"),
        ExternalPushLangOption("th", "ไทย"),
        ExternalPushLangOption("it", "Italiano"),
        ExternalPushLangOption("pl", "Polski"),
        ExternalPushLangOption("ar", "العربية"),
        ExternalPushLangOption("uk", "Українська"),
        ExternalPushLangOption("he", "עברית"),
        ExternalPushLangOption("ms", "Bahasa Melayu")
    )

    private val allowedLangCodes: Set<String> = supportedLanguages.map { it.code }.toSet()

    fun normalizeChannelLang(raw: String?): String {
        val clean = raw?.trim()?.replace('_', '-').orEmpty()
        if (clean.isEmpty()) return ""
        val lower = clean.lowercase(Locale.ROOT)
        if (lower == "zh-cn" || lower == "zh-hans" || lower == "zh") return "zh"
        if (lower == "zh-hant" || lower == "zh-tw" || lower == "zh-hk" || lower == "zh-mo") return "zh-Hant"
        if (lower == "pt-br" || lower == "pt") return "pt-BR"
        if (lower == "it" || lower.startsWith("it-")) return "it"
        if (lower == "pl" || lower.startsWith("pl-")) return "pl"
        if (lower == "ar" || lower.startsWith("ar-")) return "ar"
        if (lower == "uk" || lower.startsWith("uk-")) return "uk"
        if (lower == "he" || lower.startsWith("he-") || lower == "iw" || lower.startsWith("iw-")) return "he"
        if (lower == "ms" || lower.startsWith("ms-")) return "ms"
        if (clean in allowedLangCodes) return clean
        return if (lower in allowedLangCodes) lower else ""
    }

    fun isValidHttpUrl(raw: String?): Boolean {
        val s = raw?.trim().orEmpty()
        if (s.isEmpty() || s.any { it.isWhitespace() }) return false
        if (!s.startsWith("http://", ignoreCase = true) && !s.startsWith("https://", ignoreCase = true)) {
            return false
        }
        return runCatching {
            val u = URL(s)
            val proto = u.protocol.lowercase(Locale.ROOT)
            val host = u.host.trim()
            val portOk = u.port == -1 || u.port in 1..65535
            (proto == "http" || proto == "https") && host.isNotEmpty() && host != "." && portOk
        }.getOrDefault(false)
    }

    /**
     * 对齐网关 `parseBarkEndpoints` 与 Web `isValidBarkTarget`：
     * 支持单个裸设备 Key、逗号分隔多裸 Key、完整 http(s) URL、逗号分隔多 URL。
     */
    fun isValidBarkTarget(raw: String?): Boolean {
        val s = raw?.trim().orEmpty()
        if (s.isEmpty()) return false
        if (!s.contains("://")) {
            val parts = s.split(",").map { it.trim() }.filter { it.isNotEmpty() }
            return parts.isNotEmpty() && parts.all { key -> !BARK_KEY_INVALID_REGEX.containsMatchIn(key) }
        }
        if (s.contains(",")) {
            val parts = s.split(",").map { it.trim() }.filter { it.isNotEmpty() }
            if (parts.size > 1 && parts[1].contains("://")) {
                return parts.all { isValidHttpUrl(it) }
            }
        }
        return isValidHttpUrl(s)
    }

    /** 空集合或未知值归一化为全部 6 类事件（保持规范顺序）。 */
    fun normalizeSelectedEvents(events: Collection<ExternalPushEventKey>?): List<ExternalPushEventKey> {
        if (events.isNullOrEmpty()) return ExternalPushEventKey.entries
        val set = events.toSet()
        return ExternalPushEventKey.entries.filter { it in set }
    }

    fun normalizeSelectedEventsFromWire(events: Collection<String>?): List<ExternalPushEventKey> {
        if (events.isNullOrEmpty()) return ExternalPushEventKey.entries
        val set = events.mapNotNull { ExternalPushEventKey.fromWire(it) }.toSet()
        if (set.isEmpty()) return ExternalPushEventKey.entries
        return ExternalPushEventKey.entries.filter { it in set }
    }

    /** 切换单项事件订阅；至少保留 1 项事件处于选中状态。 */
    fun toggleEventSelection(
        currentSelected: Collection<ExternalPushEventKey>?,
        eventKey: ExternalPushEventKey
    ): List<ExternalPushEventKey> {
        val base = normalizeSelectedEvents(currentSelected).toMutableSet()
        if (eventKey in base) {
            if (base.size <= 1) return ExternalPushEventKey.entries.filter { it in base }
            base.remove(eventKey)
        } else {
            base.add(eventKey)
        }
        return ExternalPushEventKey.entries.filter { it in base }
    }

    /** 列表行 Switch 仅发送最小切换体 `{"enabled": bool}`，触发后端快速开关分支。 */
    fun buildTogglePayload(enabled: Boolean): JsonObject = buildJsonObject {
        put("enabled", enabled)
    }

    fun badgesFor(channel: ExternalPushChannel): List<ExternalPushBadge> {
        val type = channel.channelType
        return buildList {
            if (channel.isEnv) {
                add(ExternalPushBadge("环境变量", ExternalPushBadgeTone.ENV))
            }
            if (type == ExternalPushChannelType.BARK) {
                if (channel.hasEncryptionKey) {
                    add(ExternalPushBadge("E2EE", ExternalPushBadgeTone.E2EE, skipI18n = true))
                }
                if (channel.autoRecall) {
                    add(ExternalPushBadge("自动撤回", ExternalPushBadgeTone.RECALL))
                }
            } else if (type.usesSecret && channel.hasSecret) {
                add(ExternalPushBadge("已加签", ExternalPushBadgeTone.SIGNED))
            }
            if (channel.webBaseUrl.trim().isNotEmpty() ||
                (type == ExternalPushChannelType.BARK && channel.effectiveClickMode == ExternalPushClickMode.WEB)
            ) {
                add(ExternalPushBadge("Web 跳转", ExternalPushBadgeTone.WEB))
            }
        }
    }

    fun formatSummary(
        channel: ExternalPushChannel,
        translate: (String) -> String = { it }
    ): String {
        val type = channel.channelType
        val parts = mutableListOf<String>()
        if (type == ExternalPushChannelType.TELEGRAM) {
            val chat = channel.chatId.trim()
            parts.add(if (chat.isNotEmpty()) "chat: $chat" else "Telegram")
        } else if (channel.urlMasked.isNotBlank()) {
            parts.add(channel.urlMasked.replace(Regex("^https://", RegexOption.IGNORE_CASE), ""))
        }

        val validEvents = channel.events.mapNotNull { ExternalPushEventKey.fromWire(it) }.distinct()
        val ordered = ExternalPushEventKey.entries.filter { it in validEvents }
        if (ordered.isEmpty() || ordered.size == ExternalPushEventKey.entries.size) {
            parts.add(translate("全部事件"))
        } else {
            parts.add(ordered.joinToString(" · ") { translate(it.labelKey) })
        }
        return parts.filter { it.isNotBlank() }.joinToString(" · ")
    }

    /** 演示模式脱敏 URL 辅助函数，确保演示数据中同样不回显完整凭据路径。 */
    fun maskUrlForDemo(type: ExternalPushChannelType, rawUrl: String): String {
        val s = rawUrl.trim()
        if (s.isEmpty()) return ""
        val normalized = if (type == ExternalPushChannelType.BARK && !s.contains("://")) {
            val firstKey = s.split(",").firstOrNull { it.trim().isNotEmpty() }?.trim().orEmpty()
            "https://api.day.app/$firstKey"
        } else {
            s.split(",").firstOrNull { it.trim().isNotEmpty() }?.trim() ?: s
        }
        return runCatching {
            val u = URL(normalized)
            val hostPart = if (u.port > 0) "${u.host}:${u.port}" else u.host
            val tail = (u.path.orEmpty().trim('/')).substringAfterLast('/')
            val maskedTail = when {
                tail.length > 8 -> "${tail.take(4)}***${tail.takeLast(4)}"
                tail.isNotEmpty() -> "***"
                else -> "***"
            }
            "${u.protocol}://$hostPart/.../$maskedTail"
        }.getOrElse { "***" }
    }

    /**
     * 演示模式预置示例渠道（按语种分轨）：
     * - 简体中文：Bark E2EE + 飞书加签 + 环境变量钉钉
     * - 其余 13 语种：Telegram + Discord + 环境变量 Slack
     */
    fun demoFixtureChannels(lang: L10n.AppLang = L10n.AppLang.ZH): List<ExternalPushChannel> =
        if (lang == L10n.AppLang.ZH) {
            listOf(
                ExternalPushChannel(
                    id = "demo-bark-1",
                    type = "bark",
                    name = "Bark 备用机",
                    enabled = true,
                    source = "store",
                    lang = "",
                    events = emptyList(),
                    urlMasked = "https://api.day.app/k8m1***p3q9",
                    hasUrl = true,
                    hasEncryptionKey = true,
                    group = "Antigravity",
                    autoRecall = true,
                    clickMode = "auto"
                ),
                ExternalPushChannel(
                    id = "demo-feishu-1",
                    type = "feishu",
                    name = "飞书项目群",
                    enabled = true,
                    source = "store",
                    lang = "",
                    events = listOf("action", "proceed", "complete"),
                    urlMasked = "https://open.feishu.cn/open-apis/bot/v2/hook/a31f***7b0e",
                    hasUrl = true,
                    hasSecret = true,
                    webBaseUrl = "https://mgy.example.com"
                ),
                ExternalPushChannel(
                    id = "env-dingtalk-1",
                    type = "dingtalk",
                    name = "运维钉钉群",
                    enabled = true,
                    source = "env",
                    lang = "",
                    events = emptyList(),
                    urlMasked = "https://oapi.dingtalk.com/robot/send?access_token=9c2a***4f1d",
                    hasUrl = true,
                    hasSecret = true
                )
            )
        } else {
            listOf(
                ExternalPushChannel(
                    id = "demo-telegram-1",
                    type = "telegram",
                    name = "Telegram Bot",
                    enabled = true,
                    source = "store",
                    lang = "",
                    events = emptyList(),
                    hasBotToken = true,
                    chatId = "-1001928374650"
                ),
                ExternalPushChannel(
                    id = "demo-discord-1",
                    type = "discord",
                    name = "Discord Alerts",
                    enabled = true,
                    source = "store",
                    lang = "",
                    events = listOf("action", "proceed", "complete"),
                    urlMasked = "https://discord.com/api/webhooks/1209***8f3a",
                    hasUrl = true,
                    webBaseUrl = "https://mgy.example.com"
                ),
                ExternalPushChannel(
                    id = "env-slack-1",
                    type = "slack",
                    name = "Ops Slack",
                    enabled = true,
                    source = "env",
                    lang = "",
                    events = emptyList(),
                    urlMasked = "https://hooks.slack.com/services/T04A***9x2q",
                    hasUrl = true
                )
            )
        }
}
