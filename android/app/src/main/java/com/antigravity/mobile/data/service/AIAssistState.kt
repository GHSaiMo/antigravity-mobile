package com.antigravity.mobile.data.service

import com.antigravity.mobile.ui.util.L10n
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.serialization.Serializable
import java.net.URI
import java.security.MessageDigest
import java.util.Locale

@Serializable
data class AIAssistPrefsPayload(
    val titleTranslateEnabled: Boolean = false,
    val titleTranslateLang: String = "",
    val titleTranslateLangName: String = "",
    val chapterTitleTranslateEnabled: Boolean = false,
    val stepPlanTranslateEnabled: Boolean = false,
    val focusTranslateEnabled: Boolean = false,
    val stepDetailTranslateEnabled: Boolean = false,
    val nextPromptEnabled: Boolean = false,
    val postCompactRehydrateEnabled: Boolean = false,
    val engineMode: String = "",
    val customBaseUrl: String = "",
    val customModel: String = "",
    val nextPromptEngineMode: String = "",
    val nextPromptCustomBaseUrl: String = "",
    val nextPromptCustomModel: String = ""
) {
    /** Unified "实时状态翻译" toggle combining live focus status + step plan checklist. */
    val liveStatusTranslateEnabled: Boolean
        get() = focusTranslateEnabled || stepPlanTranslateEnabled
}

@Serializable
data class AIAssistEndpointPreset(
    val id: String = "",
    val label: String = "",
    val baseUrl: String = "",
    val defaultModel: String = ""
)

@Serializable
data class AIAssistProviderSpec(
    val id: String = "",
    val name: String = "",
    val defaultBaseUrl: String = "",
    val defaultModel: String = "",
    val keyPlaceholder: String = "",
    val recommendedModels: List<String> = emptyList(),
    val endpointPresets: List<AIAssistEndpointPreset> = emptyList(),
    val supportsModelFetch: Boolean = false,
    val requiresApiKey: Boolean = true,
    val notice: String = ""
)

@Serializable
data class AIAssistRemoteModelItem(
    val id: String = "",
    val name: String = ""
)

@Serializable
data class AIAssistModelsResponse(
    val models: List<AIAssistRemoteModelItem> = emptyList(),
    val source: String = "",
    val error: String = ""
)

@Serializable
data class AIAssistEngineProfile(
    val baseUrl: String = "",
    val model: String = ""
) {
    val hasAnyValue: Boolean
        get() = baseUrl.isNotBlank() || model.isNotBlank()
}

@Serializable
data class AIAssistStatusPayload(
    val prefs: AIAssistPrefsPayload = AIAssistPrefsPayload(),
    val modelId: String = "",
    val modelName: String = "Gemini 3.8 Flash",
    val resolvedLang: String = "",
    val resolvedLangName: String = "",
    val available: Boolean = true,
    val rehydrateHookInstalled: Boolean = false,
    val hasCustomApiKey: Boolean = false,
    val maskedApiKey: String = "",
    val savedKeySlots: Map<String, String> = emptyMap(),
    val providerProfiles: Map<String, AIAssistEngineProfile> = emptyMap(),
    val nextPromptProviderProfiles: Map<String, AIAssistEngineProfile> = emptyMap(),
    val slotProfiles: Map<String, AIAssistEngineProfile> = emptyMap(),
    val usingCustomEngine: Boolean = false,
    val nextPromptModelId: String = "",
    val nextPromptModelName: String = "",
    val nextPromptAvailable: Boolean = true,
    val nextPromptHasCustomApiKey: Boolean = false,
    val nextPromptMaskedApiKey: String = "",
    val nextPromptUsingCustomEngine: Boolean = false,
    val providers: List<AIAssistProviderSpec> = emptyList(),
    val testOk: Boolean? = null,
    val testMessage: String = "",
    val testLatencyMs: Long = 0L
)

@Serializable
data class TranslationLogSample(
    val source: String = "",
    val translated: String = ""
)

@Serializable
data class TranslationLogEntry(
    val id: String = "",
    val timestamp: String = "",
    val client: String = "",
    val module: String = "",
    val category: String = "",
    val kind: String = "",
    val cascadeId: String = "",
    val targetLang: String = "",
    val engineMode: String = "",
    val provider: String = "",
    val model: String = "",
    val status: String = "",
    val requested: Int = 0,
    val cacheHits: Int = 0,
    val translated: Int = 0,
    val durationMs: Long = 0L,
    val force: Boolean = false,
    val error: String = "",
    val samples: List<TranslationLogSample> = emptyList()
)

@Serializable
data class TranslationLogsResponse(
    val ok: Boolean = false,
    val count: Int = 0,
    val total: Int = 0,
    val logPath: String = "",
    val byModule: Map<String, Int> = emptyMap(),
    val byStatus: Map<String, Int> = emptyMap(),
    val entries: List<TranslationLogEntry> = emptyList()
)

@Serializable
data class AIAssistTranslateItem(
    val id: String,
    val kind: String,
    val text: String
)

@Serializable
data class AIAssistTranslateRequest(
    val items: List<AIAssistTranslateItem>,
    val targetLang: String,
    val force: Boolean = false
)

@Serializable
data class AIAssistTranslateResponse(
    val translations: Map<String, String> = emptyMap(),
    val targetLang: String = ""
)

/**
 * Resolves the user's true device/app language for adaptive Smart Translation UI:
 * - English (`en*`): Smart Translation module is hidden.
 * - Chinese (`zh-Hans` / `zh-Hant`), Japanese (`ja`), & Turkish (`tr`): native localized menu.
 * - Other non-English languages (`pt-BR`, `ko`, `es`, `fr`, ...): English UI dynamically naming the language.
 */
data class DeviceTitleTargetLanguage(
    val kind: Kind,
    val bcp47Tag: String,
    val englishDisplayName: String
) {
    enum class Kind {
        ENGLISH,
        SIMPLIFIED_CHINESE,
        TRADITIONAL_CHINESE,
        JAPANESE,
        TURKISH,
        OTHER_NON_ENGLISH
    }

    val isEnglish: Boolean get() = kind == Kind.ENGLISH
    val shouldShowSmartTranslation: Boolean get() = !isEnglish

    companion object {
        fun current(): DeviceTitleTargetLanguage {
            val appPref = L10n.getLanguagePreference().trim().replace('_', '-').lowercase(Locale.ROOT)
            when (appPref) {
                "en", "en-us", "en-gb" -> return DeviceTitleTargetLanguage(Kind.ENGLISH, "en", "English")
                "zh-hant", "zh-tw", "zh-hk", "zh-mo", "hant", "traditional" ->
                    return DeviceTitleTargetLanguage(Kind.TRADITIONAL_CHINESE, "zh-Hant", "Traditional Chinese")
                "zh", "zh-hans", "zh-cn", "zh-sg" ->
                    return DeviceTitleTargetLanguage(Kind.SIMPLIFIED_CHINESE, "zh-Hans", "Simplified Chinese")
                "ja", "ja-jp" -> return DeviceTitleTargetLanguage(Kind.JAPANESE, "ja", "Japanese")
                "tr", "tr-tr", "tr-cy" -> return DeviceTitleTargetLanguage(Kind.TURKISH, "tr", "Turkish")
            }

            val locale = Locale.getDefault()
            val rawTag = locale.toLanguageTag().replace('_', '-').trim()
            val lower = rawTag.lowercase(Locale.ROOT)
            val lang = locale.language.lowercase(Locale.ROOT)
            val script = locale.script
            val country = locale.country.uppercase(Locale.ROOT)
            if (lang == "en" || lower == "en" || lower.startsWith("en-")) {
                return DeviceTitleTargetLanguage(Kind.ENGLISH, "en", "English")
            }
            if (lang == "zh") {
                val isHant = script.equals("Hant", ignoreCase = true) ||
                    country in setOf("TW", "HK", "MO") ||
                    lower.startsWith("zh-hant") ||
                    lower.startsWith("zh-tw") ||
                    lower.startsWith("zh-hk") ||
                    lower.startsWith("zh-mo")
                return if (isHant) {
                    DeviceTitleTargetLanguage(Kind.TRADITIONAL_CHINESE, "zh-Hant", "Traditional Chinese")
                } else {
                    DeviceTitleTargetLanguage(Kind.SIMPLIFIED_CHINESE, "zh-Hans", "Simplified Chinese")
                }
            }
            if (lang == "ja" || lower == "ja" || lower.startsWith("ja-")) {
                return DeviceTitleTargetLanguage(Kind.JAPANESE, "ja", "Japanese")
            }
            if (lang == "tr" || lower == "tr" || lower.startsWith("tr-")) {
                return DeviceTitleTargetLanguage(Kind.TURKISH, "tr", "Turkish")
            }

            val display = locale.getDisplayLanguage(Locale.ENGLISH).trim().ifEmpty { rawTag }
            val capitalized = display.replaceFirstChar { if (it.isLowerCase()) it.titlecase(Locale.ENGLISH) else it.toString() }
            return DeviceTitleTargetLanguage(
                kind = Kind.OTHER_NON_ENGLISH,
                bcp47Tag = rawTag.ifEmpty { locale.language },
                englishDisplayName = capitalized
            )
        }
    }
}

object AIAssistCache {
    private const val STEP_DETAIL_CACHE_MAX_ENTRIES = 400
    private const val STEP_DETAIL_CHUNK_MAX_ITEMS = 12
    private const val STEP_DETAIL_CHUNK_MAX_CHARS = 6500

    private val _statusFlow = MutableStateFlow(AIAssistStatusPayload())
    val statusFlow: StateFlow<AIAssistStatusPayload> = _statusFlow.asStateFlow()

    private val cacheLock = Any()
    private val stepDetailCache = object : LinkedHashMap<String, String>(512, 0.75f, true) {
        override fun removeEldestEntry(eldest: MutableMap.MutableEntry<String, String>?): Boolean {
            return size > STEP_DETAIL_CACHE_MAX_ENTRIES
        }
    }

    fun update(status: AIAssistStatusPayload) {
        _statusFlow.value = status
    }

    fun updatePrefs(prefs: AIAssistPrefsPayload) {
        _statusFlow.value = _statusFlow.value.copy(prefs = prefs)
    }

    fun clearStepDetailCache() {
        synchronized(cacheLock) {
            stepDetailCache.clear()
        }
    }

    suspend fun refresh(apiClient: ApiClient?): Result<AIAssistStatusPayload> {
        val client = apiClient ?: return Result.failure(IllegalStateException("ApiClient unavailable"))
        return client.fetchAIAssistStatus().onSuccess { update(it) }
    }

    fun availableProviders(status: AIAssistStatusPayload): List<AIAssistProviderSpec> {
        if (status.providers.isNotEmpty()) return status.providers
        return defaultProvidersFallback()
    }

    fun localizedProviderName(spec: AIAssistProviderSpec): String {
        val id = spec.id.trim().lowercase(Locale.ROOT)
        return when (id) {
            "builtin" -> when (L10n.currentLang) {
                L10n.AppLang.EN -> "Antigravity Built-in"
                L10n.AppLang.JA -> "Antigravity 内蔵"
                L10n.AppLang.TR -> "Antigravity Yerleşik"
                L10n.AppLang.ZH_HANT -> "Antigravity 內建"
                L10n.AppLang.ZH -> "Antigravity 内置"
            }
            "gemini" -> when (L10n.currentLang) {
                L10n.AppLang.EN, L10n.AppLang.JA, L10n.AppLang.TR -> "Google Gemini API"
                L10n.AppLang.ZH_HANT, L10n.AppLang.ZH -> "Gemini 官方 API"
            }
            "openai" -> when (L10n.currentLang) {
                L10n.AppLang.EN -> "OpenAI-Compatible API"
                L10n.AppLang.JA -> "OpenAI 互換 API"
                L10n.AppLang.TR -> "OpenAI Uyumlu API"
                L10n.AppLang.ZH_HANT -> "OpenAI 相容 API"
                L10n.AppLang.ZH -> "OpenAI 兼容接口"
            }
            "anthropic" -> "Anthropic Claude API"
            else -> spec.name.ifBlank { spec.id }
        }
    }

    fun defaultProvidersFallback(): List<AIAssistProviderSpec> {
        val openaiSpec = AIAssistProviderSpec(
            id = "openai",
            defaultBaseUrl = "https://api.openai.com/v1",
            defaultModel = "gpt-6-luna",
            keyPlaceholder = "sk-...",
            recommendedModels = listOf("gpt-6-luna", "deepseek-flash", "qwen3.8-flash", "glm-5.3-flashx"),
            supportsModelFetch = true,
            requiresApiKey = true
        )
        val geminiSpec = AIAssistProviderSpec(
            id = "gemini",
            defaultBaseUrl = "https://generativelanguage.googleapis.com",
            defaultModel = "gemini-flash-lite-latest",
            keyPlaceholder = "AIza...",
            recommendedModels = listOf("gemini-flash-lite-latest", "gemini-3.8-flash", "gemini-flash-latest"),
            supportsModelFetch = true,
            requiresApiKey = true
        )
        val anthropicSpec = AIAssistProviderSpec(
            id = "anthropic",
            defaultBaseUrl = "https://api.anthropic.com",
            defaultModel = "claude-haiku-5-5",
            keyPlaceholder = "sk-ant-...",
            recommendedModels = listOf("claude-haiku-5-5", "claude-sonnet-5-5"),
            supportsModelFetch = true,
            requiresApiKey = true
        )
        val builtinSpec = AIAssistProviderSpec(id = "builtin", requiresApiKey = false)
        return listOf(
            openaiSpec.copy(name = localizedProviderName(openaiSpec)),
            geminiSpec.copy(name = localizedProviderName(geminiSpec)),
            anthropicSpec.copy(name = localizedProviderName(anthropicSpec)),
            builtinSpec.copy(name = localizedProviderName(builtinSpec))
        )
    }

    fun originSlotKey(
        mode: String,
        baseUrl: String,
        providers: List<AIAssistProviderSpec>
    ): String {
        val m = mode.trim().lowercase(Locale.ROOT).ifEmpty { "openai" }
        if (m == "builtin") return ""
        val fallbackUrl = providers.firstOrNull { it.id == m }?.defaultBaseUrl ?: when (m) {
            "gemini" -> "https://generativelanguage.googleapis.com"
            "openai" -> "https://api.openai.com/v1"
            "anthropic" -> "https://api.anthropic.com"
            else -> ""
        }
        val effective = baseUrl.trim().ifEmpty { fallbackUrl }
        if (effective.isEmpty()) return ""
        return try {
            val uri = URI(effective)
            val scheme = uri.scheme?.lowercase(Locale.ROOT) ?: return ""
            if (scheme != "http" && scheme != "https") return ""
            val rawHost = uri.host?.lowercase(Locale.ROOT)?.trim() ?: return ""
            if (rawHost.isEmpty()) return ""
            val host = if (rawHost.contains(":") && !rawHost.startsWith("[")) "[$rawHost]" else rawHost
            val port = uri.port
            val includePort = port > 0 && !((scheme == "https" && port == 443) || (scheme == "http" && port == 80))
            val origin = if (includePort) "$scheme://$host:$port" else "$scheme://$host"
            "$m|$origin"
        } catch (_: Exception) {
            ""
        }
    }

    fun savedMaskedKey(status: AIAssistStatusPayload, mode: String, baseUrl: String): String? {
        val slot = originSlotKey(mode, baseUrl, availableProviders(status))
        if (slot.isNotEmpty()) {
            val masked = status.savedKeySlots[slot]?.trim()
            if (!masked.isNullOrEmpty()) return masked
        }
        // Backward compatibility with gateways that only return legacy hasCustomApiKey/maskedApiKey
        if (status.savedKeySlots.isEmpty() && status.hasCustomApiKey) {
            val activeMode = status.prefs.engineMode.trim().lowercase(Locale.ROOT).ifEmpty { "openai" }
            val activeSlot = originSlotKey(activeMode, status.prefs.customBaseUrl, availableProviders(status))
            if (slot.isNotEmpty() && slot == activeSlot) {
                return status.maskedApiKey.ifBlank { "••••••••" }
            }
        }
        return null
    }

    fun savedProfile(
        status: AIAssistStatusPayload,
        mode: String,
        isNextPromptTarget: Boolean
    ): AIAssistEngineProfile? {
        val m = mode.trim().lowercase(Locale.ROOT)
        if (m.isEmpty() || m == "builtin" || m == "inherit") return null
        if (isNextPromptTarget) {
            val activeNPMode = status.prefs.nextPromptEngineMode.trim().lowercase(Locale.ROOT)
            if (activeNPMode == m) {
                val u = status.prefs.nextPromptCustomBaseUrl.trim()
                val mod = status.prefs.nextPromptCustomModel.trim()
                if (u.isNotEmpty() || mod.isNotEmpty()) {
                    return AIAssistEngineProfile(baseUrl = u, model = mod)
                }
            }
            status.nextPromptProviderProfiles[m]?.takeIf { it.hasAnyValue }?.let { return it }
            status.providerProfiles[m]?.takeIf { it.hasAnyValue }?.let { return it }
            return null
        }
        val activeMode = status.prefs.engineMode.trim().lowercase(Locale.ROOT).ifEmpty { "openai" }
        if (activeMode == m) {
            val u = status.prefs.customBaseUrl.trim()
            val mod = status.prefs.customModel.trim()
            if (u.isNotEmpty() || mod.isNotEmpty()) {
                return AIAssistEngineProfile(baseUrl = u, model = mod)
            }
        }
        return status.providerProfiles[m]?.takeIf { it.hasAnyValue }
    }

    fun savedSlotProfile(
        status: AIAssistStatusPayload,
        mode: String,
        baseUrl: String,
        isNextPromptTarget: Boolean
    ): AIAssistEngineProfile? {
        val m = mode.trim().lowercase(Locale.ROOT)
        if (m.isEmpty() || m == "builtin" || m == "inherit") return null
        val providers = availableProviders(status)
        val slot = originSlotKey(m, baseUrl, providers)
        if (slot.isEmpty()) return null
        savedProfile(status, m, isNextPromptTarget)?.let { channelProf ->
            if (originSlotKey(m, channelProf.baseUrl, providers) == slot) {
                return channelProf
            }
        }
        return status.slotProfiles[slot]?.takeIf { it.hasAnyValue }
    }

    fun engineSummaryLabel(status: AIAssistStatusPayload): String {
        if (status.usingCustomEngine) {
            val rawModel = status.prefs.customModel.trim()
            if (rawModel.isNotEmpty()) return rawModel
            return status.modelName.ifBlank {
                when (L10n.currentLang) {
                    L10n.AppLang.EN -> "Custom API"
                    L10n.AppLang.JA -> "カスタム API"
                    L10n.AppLang.TR -> "Özel API"
                    L10n.AppLang.ZH_HANT -> "自訂 API"
                    L10n.AppLang.ZH -> "自有 API"
                }
            }
        }
        val rawMode = status.prefs.engineMode.trim().lowercase(Locale.ROOT).ifEmpty { "openai" }
        if (rawMode == "builtin") {
            return when (L10n.currentLang) {
                L10n.AppLang.EN -> "Antigravity Built-in"
                L10n.AppLang.JA -> "Antigravity 内蔵"
                L10n.AppLang.TR -> "Antigravity Yerleşik"
                L10n.AppLang.ZH_HANT -> "Antigravity 內建"
                L10n.AppLang.ZH -> "Antigravity 内置"
            }
        }
        return when (L10n.currentLang) {
            L10n.AppLang.EN -> "API Not Configured"
            L10n.AppLang.JA -> "API 未設定"
            L10n.AppLang.TR -> "API Yapılandırılmadı"
            L10n.AppLang.ZH_HANT -> "未設定 API"
            L10n.AppLang.ZH -> "未配置 API"
        }
    }

    fun nextPromptEngineSummaryLabel(status: AIAssistStatusPayload): String {
        val rawMode = status.prefs.nextPromptEngineMode.trim().lowercase(Locale.ROOT)
        if (rawMode.isEmpty() || rawMode == "inherit") {
            return when (L10n.currentLang) {
                L10n.AppLang.EN -> "Follow Translation"
                L10n.AppLang.JA -> "翻訳エンジンに追従"
                L10n.AppLang.TR -> "Çeviri Kanalını İzle"
                L10n.AppLang.ZH_HANT -> "跟隨翻譯通道"
                L10n.AppLang.ZH -> "跟随翻译通道"
            }
        }
        if (rawMode == "builtin") {
            return when (L10n.currentLang) {
                L10n.AppLang.EN -> "Antigravity Built-in"
                L10n.AppLang.JA -> "Antigravity 内蔵"
                L10n.AppLang.TR -> "Antigravity Yerleşik"
                L10n.AppLang.ZH_HANT -> "Antigravity 內建"
                L10n.AppLang.ZH -> "Antigravity 内置"
            }
        }
        if (status.nextPromptUsingCustomEngine) {
            val rawModel = status.prefs.nextPromptCustomModel.trim()
            if (rawModel.isNotEmpty()) return rawModel
            if (status.nextPromptModelName.isNotBlank()) return status.nextPromptModelName
            return when (L10n.currentLang) {
                L10n.AppLang.EN -> "Custom API"
                L10n.AppLang.JA -> "カスタム API"
                L10n.AppLang.TR -> "Özel API"
                L10n.AppLang.ZH_HANT -> "自訂 API"
                L10n.AppLang.ZH -> "自有 API"
            }
        }
        return when (L10n.currentLang) {
            L10n.AppLang.EN -> "API Not Configured"
            L10n.AppLang.JA -> "API 未設定"
            L10n.AppLang.TR -> "API Yapılandırılmadı"
            L10n.AppLang.ZH_HANT -> "未設定 API"
            L10n.AppLang.ZH -> "未配置 API"
        }
    }

    /**
     * Strict single gate for both UI controls and translation requests:
     * when disabled (default OFF), unpaired, unavailable, or English device -> zero UI chrome & zero calls.
     */
    fun isStepDetailTranslateActive(status: AIAssistStatusPayload = _statusFlow.value): Boolean {
        val client = ApiClient.defaultInstance
        if (client == null || client.currentBaseUrl.isNullOrBlank()) return false
        val dev = DeviceTitleTargetLanguage.current()
        return dev.shouldShowSmartTranslation && status.available && status.prefs.stepDetailTranslateEnabled
    }

    private fun looksLikeBareCodeToken(t: String): Boolean {
        if (t.any { it.isWhitespace() }) return false
        val lower = t.lowercase(Locale.ROOT)
        if (lower.startsWith("http://") || lower.startsWith("https://") || lower.startsWith("file://")) {
            return true
        }
        if (t.startsWith("/") || t.contains("/Users/") || t.contains("/home/") || t.contains("C:\\")) {
            return true
        }
        val codePunct = "_./\\:+-=()[]{}<>@#$%^&*~"
        if (t.any { it in codePunct }) return true
        var hasLower = false
        var hasInternalUpper = false
        t.forEachIndexed { idx, ch ->
            if (ch.isLowerCase()) hasLower = true
            else if (idx > 0 && ch.isUpperCase()) hasInternalUpper = true
        }
        return hasLower && hasInternalUpper
    }

    fun needsStepDetailTranslation(raw: String): Boolean {
        val dev = DeviceTitleTargetLanguage.current()
        if (dev.isEnglish) return false
        val t = raw.trim()
        if (t.isEmpty()) return false
        if ((t.startsWith("{") && t.endsWith("}")) || (t.startsWith("[") && t.endsWith("]"))) {
            return false
        }
        if (looksLikeBareCodeToken(t)) return false

        var hanCount = 0
        var kanaCount = 0
        var hangulCount = 0
        var latinCount = 0
        var otherForeignCount = 0
        for (ch in t) {
            val v = ch.code
            when {
                v in 0x4E00..0x9FFF || v in 0x3400..0x4DBF -> hanCount++
                v in 0x3040..0x30FF || v in 0x31F0..0x31FF -> kanaCount++
                v in 0xAC00..0xD7AF || v in 0x1100..0x11FF -> hangulCount++
                v in 0x41..0x5A || v in 0x61..0x7A -> latinCount++
                v in 0x0400..0x04FF || v in 0x0600..0x06FF || v in 0x0E00..0x0E7F || v in 0x0590..0x05FF -> otherForeignCount++
            }
        }

        return when (dev.kind) {
            DeviceTitleTargetLanguage.Kind.ENGLISH -> false
            DeviceTitleTargetLanguage.Kind.SIMPLIFIED_CHINESE,
            DeviceTitleTargetLanguage.Kind.TRADITIONAL_CHINESE -> {
                if (kanaCount >= 2 || hangulCount >= 2 || otherForeignCount >= 3) return true
                if (hanCount > 0 && hanCount * 3 >= (hanCount + latinCount)) return false
                latinCount >= 4
            }
            DeviceTitleTargetLanguage.Kind.JAPANESE -> {
                if (hangulCount >= 2 || otherForeignCount >= 3) return true
                if (kanaCount >= 2 && (kanaCount + hanCount) * 3 >= (kanaCount + hanCount + latinCount)) return false
                latinCount >= 4 || hanCount >= 2
            }
            DeviceTitleTargetLanguage.Kind.TURKISH,
            DeviceTitleTargetLanguage.Kind.OTHER_NON_ENGLISH ->
                latinCount >= 4 || hanCount >= 2 || kanaCount >= 2 || hangulCount >= 2 || otherForeignCount >= 3
        }
    }

    private fun detailCacheKey(kind: String, text: String): String {
        val clean = text.trim()
        val digest = MessageDigest.getInstance("SHA-256").digest(clean.toByteArray(Charsets.UTF_8))
        val hex = buildString(32) {
            for (i in 0 until 16) {
                val b = digest[i].toInt() and 0xFF
                append("0123456789abcdef"[b ushr 4])
                append("0123456789abcdef"[b and 0x0F])
            }
        }
        return "$kind|${DeviceTitleTargetLanguage.current().bcp47Tag}|$hex"
    }

    fun cachedStepDetailTranslation(kind: String, text: String): String? {
        val key = detailCacheKey(kind, text)
        return synchronized(cacheLock) { stepDetailCache[key] }
    }

    suspend fun translateStepDetailsOnDemand(
        items: List<AIAssistTranslateItem>,
        force: Boolean = false
    ): Map<String, String> {
        if (!isStepDetailTranslateActive()) return emptyMap()
        val client = ApiClient.defaultInstance ?: return emptyMap()
        val targetLang = DeviceTitleTargetLanguage.current().bcp47Tag

        val resolved = LinkedHashMap<String, String>()
        data class UncachedEntry(val item: AIAssistTranslateItem, val cacheKey: String)
        val uncached = mutableListOf<UncachedEntry>()

        for (entry in items) {
            val clean = entry.text.trim()
            if (!needsStepDetailTranslation(clean)) continue
            val cKey = detailCacheKey(entry.kind, clean)
            val hit = synchronized(cacheLock) { stepDetailCache[cKey] }
            if (!hit.isNullOrBlank()) {
                resolved[entry.id] = hit
            } else {
                uncached.add(UncachedEntry(entry.copy(text = clean), cKey))
            }
        }
        if (uncached.isEmpty()) return resolved

        val chunks = mutableListOf<List<UncachedEntry>>()
        var cur = mutableListOf<UncachedEntry>()
        var curChars = 0
        for (u in uncached) {
            val len = u.item.text.length
            if (cur.isNotEmpty() && (cur.size >= STEP_DETAIL_CHUNK_MAX_ITEMS || curChars + len > STEP_DETAIL_CHUNK_MAX_CHARS)) {
                chunks.add(cur)
                cur = mutableListOf()
                curChars = 0
            }
            cur.add(u)
            curChars += len
        }
        if (cur.isNotEmpty()) chunks.add(cur)

        for (chunk in chunks) {
            currentCoroutineContext().ensureActive()
            if (!isStepDetailTranslateActive()) break
            val keyById = chunk.associate { it.item.id to it.cacheKey }
            val res = client.translateStepDetails(
                items = chunk.map { it.item },
                targetLang = targetLang,
                force = force
            )
            currentCoroutineContext().ensureActive()
            res.getOrNull()?.translations?.forEach { (id, tr) ->
                val cleanTr = tr.trim()
                if (cleanTr.isNotEmpty()) {
                    resolved[id] = cleanTr
                    keyById[id]?.let { cKey ->
                        synchronized(cacheLock) {
                            stepDetailCache[cKey] = cleanTr
                        }
                    }
                }
            }
        }
        return resolved
    }
}
