package com.antigravity.mobile.data.service

import com.antigravity.mobile.ui.util.L10n
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withContext
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.addJsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import kotlinx.serialization.json.putJsonArray
import okhttp3.Call
import okhttp3.Callback
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import java.io.IOException
import java.net.URI
import java.security.MessageDigest
import java.util.Locale
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.TimeUnit
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException

@Serializable
data class AIAssistPrefsPayload(
    val titleTranslateEnabled: Boolean = false,
    val titleTranslateLang: String = "",
    val titleTranslateLangName: String = "",
    val chapterTitleTranslateEnabled: Boolean = false,
    val stepPlanTranslateEnabled: Boolean = false,
    val focusTranslateEnabled: Boolean = false,
    val stepDetailTranslateEnabled: Boolean = false,
    val swarmTranslateEnabled: Boolean = false,
    val voiceSummaryTranslateEnabled: Boolean = false,
    val nextPromptEnabled: Boolean = false,
    val postCompactRehydrateEnabled: Boolean = false,
    val autoCompactMode: String = "off",
    val autoCompactThresholdPercent: Int = 75,
    val autoCompactThresholdTokens: Long = 200000L,
    val autoCompactSettleSec: Int = 90,
    val autoCompactIdleEnabled: Boolean = false,
    val autoCompactIdleMinutes: Int = 15,
    val autoCompactIdleMinTokens: Long = 120000L,
    val engineMode: String = "",
    val customBaseUrl: String = "",
    val customModel: String = "",
    val translateEngineMode: String = "",
    val translateCustomBaseUrl: String = "",
    val translateCustomModel: String = "",
    val translationProtocol: String = "",
    val nextPromptEngineMode: String = "",
    val nextPromptCustomBaseUrl: String = "",
    val nextPromptCustomModel: String = "",
    val dictationEngineMode: String = "",
    val dictationBaseUrl: String = "",
    val dictationModel: String = "",
    val dictationLanguage: String = "",
    val dictationPrompt: String = "",
    val dictationRefineEnabled: Boolean = false,
    val dictationRefineEngineMode: String = "",
    val dictationRefineBaseUrl: String = "",
    val dictationRefineModel: String = "",
    val dictationTrailingPunctuation: Boolean = false
) {
    /** Unified "实时状态翻译" toggle combining live focus status + step plan checklist. */
    val liveStatusTranslateEnabled: Boolean
        get() = focusTranslateEnabled || stepPlanTranslateEnabled

    /** True when Smart Translation has not overridden the engine ("" / "inherit"), following the primary AI Assist engine. */
    val translateFollowsPrimary: Boolean
        get() {
            val raw = translateEngineMode.trim().lowercase(Locale.ROOT)
            return raw.isEmpty() || raw == "inherit"
        }

    val isCustomDictationMode: Boolean
        get() = dictationEngineMode.trim().lowercase(Locale.ROOT) == "openai_stt"

    val isCustomDictationRefineMode: Boolean
        get() = dictationRefineEngineMode.trim().lowercase(Locale.ROOT) == "custom"

    val normalizedAutoCompactMode: String
        get() = when (autoCompactMode.trim().lowercase(Locale.ROOT)) {
            "notify" -> "notify"
            "auto" -> "auto"
            else -> "off"
        }

    val isAutoCompactActive: Boolean
        get() = normalizedAutoCompactMode != "off"

    val effectiveAutoCompactThresholdPercent: Int
        get() = if (autoCompactThresholdPercent > 0) autoCompactThresholdPercent.coerceIn(50, 90) else 75

    val effectiveAutoCompactThresholdTokens: Long
        get() = if (autoCompactThresholdTokens <= 0L) 0L else autoCompactThresholdTokens.coerceIn(50000L, 1_000_000L)

    val effectiveAutoCompactSettleSec: Int
        get() = if (autoCompactSettleSec > 0) autoCompactSettleSec.coerceIn(60, 300) else 90

    val effectiveAutoCompactIdleMinutes: Int
        get() = if (autoCompactIdleMinutes > 0) autoCompactIdleMinutes.coerceIn(10, 60) else 15

    val effectiveAutoCompactIdleMinTokens: Long
        get() = if (autoCompactIdleMinTokens > 0L) autoCompactIdleMinTokens.coerceIn(50000L, 500000L) else 120000L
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
    val credentialFormat: String = "",
    val recommendedModels: List<String> = emptyList(),
    val endpointPresets: List<AIAssistEndpointPreset> = emptyList(),
    val supportsModelFetch: Boolean = false,
    val requiresApiKey: Boolean = true,
    val category: String = "",
    val translationOnly: Boolean? = null,
    val usesModel: Boolean? = null,
    val usesBaseUrl: Boolean? = null,
    val acceptsApiKey: Boolean? = null,
    val notice: String = ""
) {
    private val normalizedId: String
        get() = id.trim().lowercase(Locale.ROOT)

    val isTranslationOnly: Boolean
        get() = translationOnly ?: (normalizedId in AIAssistCache.MACHINE_PROVIDER_IDS)

    val isFreeMachine: Boolean
        get() = normalizedId == "bing_translate" || normalizedId == "google_translate"

    val effectiveCategory: String
        get() {
            val c = category.trim().lowercase(Locale.ROOT)
            if (c.isNotEmpty()) return c
            return when (normalizedId) {
                "bing_translate", "google_translate" -> "machine_free"
                "deepl", "deeplx", "libretranslate", "youdao", "youdao_translate" -> "machine_api"
                "openai_mt" -> "dedicated_mt"
                else -> if (isTranslationOnly) "machine_api" else "llm"
            }
        }

    val effectiveUsesModel: Boolean
        get() = usesModel ?: (normalizedId != "builtin" && normalizedId != "inherit" && (!isTranslationOnly || normalizedId == "openai_mt"))

    val effectiveUsesBaseUrl: Boolean
        get() = usesBaseUrl ?: (normalizedId != "builtin" && normalizedId != "inherit" && !isFreeMachine)

    val effectiveAcceptsApiKey: Boolean
        get() = acceptsApiKey ?: (normalizedId != "builtin" && normalizedId != "inherit" && !isFreeMachine)

    val effectiveRequiresApiKey: Boolean
        get() = if (!effectiveAcceptsApiKey) false else requiresApiKey

    val usesKeyPairCredentials: Boolean
        get() = credentialFormat.trim().lowercase(Locale.ROOT) == "app_key_secret" ||
            normalizedId == "youdao" || normalizedId == "youdao_translate"
}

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
    val model: String = "",
    val protocol: String = ""
) {
    val hasAnyValue: Boolean
        get() = baseUrl.isNotBlank() || model.isNotBlank() || protocol.isNotBlank()
}

@Serializable
data class AIAssistStatusPayload(
    val engineSchemaVersion: Int = 1,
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
    val translateProviderProfiles: Map<String, AIAssistEngineProfile> = emptyMap(),
    val nextPromptProviderProfiles: Map<String, AIAssistEngineProfile> = emptyMap(),
    val slotProfiles: Map<String, AIAssistEngineProfile> = emptyMap(),
    val usingCustomEngine: Boolean = false,
    val translateModelId: String = "",
    val translateModelName: String = "",
    val translateAvailable: Boolean? = null,
    val translateHasCustomApiKey: Boolean? = null,
    val translateMaskedApiKey: String = "",
    val translateUsingCustomEngine: Boolean? = null,
    val nextPromptModelId: String = "",
    val nextPromptModelName: String = "",
    val nextPromptAvailable: Boolean = true,
    val nextPromptHasCustomApiKey: Boolean = false,
    val nextPromptMaskedApiKey: String = "",
    val nextPromptUsingCustomEngine: Boolean = false,
    val dictationUsingCustomEngine: Boolean = false,
    val dictationAvailable: Boolean = true,
    val dictationHasCustomApiKey: Boolean = false,
    val dictationMaskedApiKey: String = "",
    val dictationDisplayName: String = "",
    val dictationPresets: List<AIAssistEndpointPreset> = emptyList(),
    val dictationRefineAvailable: Boolean = false,
    val dictationRefineHasCustomApiKey: Boolean = false,
    val dictationRefineMaskedApiKey: String = "",
    val dictationRefineDisplayName: String = "",
    val dictationRefinePresets: List<AIAssistEndpointPreset> = emptyList(),
    val providers: List<AIAssistProviderSpec> = emptyList(),
    val testOk: Boolean? = null,
    val testMessage: String = "",
    val testLatencyMs: Long = 0L
) {
    val effectiveTranslateAvailable: Boolean
        get() = translateAvailable ?: available

    val effectiveTranslateUsingCustomEngine: Boolean
        get() = translateUsingCustomEngine ?: usingCustomEngine

    val effectiveTranslateHasCustomApiKey: Boolean
        get() = translateHasCustomApiKey ?: hasCustomApiKey

    val effectiveTranslateMaskedApiKey: String
        get() = if (translateAvailable != null) translateMaskedApiKey else maskedApiKey

    val effectiveTranslateModelName: String
        get() = if (translateAvailable != null) translateModelName.ifBlank { translateModelId } else modelName
}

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
    val llmCalls: Int = 0,
    val promptTokens: Int = 0,
    val completionTokens: Int = 0,
    val reasoningTokens: Int = 0,
    val cachedTokens: Int = 0,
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
    val force: Boolean = false,
    val client: String = "android",
    val sourceModule: String? = null,
    val cascadeId: String? = null
)

@Serializable
data class AIAssistTranslateResponse(
    val translations: Map<String, String> = emptyMap(),
    val targetLang: String = ""
)

/**
 * Resolves the user's true device/app language for adaptive Smart Translation UI:
 * - English (`en*`): Smart Translation module is hidden.
 * - Chinese (`zh-Hans` / `zh-Hant`), Japanese (`ja`), Turkish (`tr`), Vietnamese (`vi`), Korean (`ko`), Brazilian Portuguese (`pt-BR`), Russian (`ru`), Spanish (`es`), German (`de`), French (`fr`), Indonesian (`id`), Thai (`th`), Italian (`it`), Polish (`pl`), Arabic (`ar`), Ukrainian (`uk`), Hebrew (`he`), & Malay (`ms`): native localized menu.
 * - Other non-English languages (`nl`, `sv`, ...): English UI dynamically naming the language.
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
        VIETNAMESE,
        KOREAN,
        PORTUGUESE_BR,
        RUSSIAN,
        SPANISH,
        GERMAN,
        FRENCH,
        INDONESIAN,
        THAI,
        ITALIAN,
        POLISH,
        ARABIC,
        UKRAINIAN,
        HEBREW,
        MALAY,
        OTHER_NON_ENGLISH
    }

    val isEnglish: Boolean get() = kind == Kind.ENGLISH
    val shouldShowSmartTranslation: Boolean get() = !isEnglish

    companion object {
        fun current(): DeviceTitleTargetLanguage {
            val appPref = L10n.getLanguagePreference().trim().replace('_', '-').lowercase(Locale.ROOT)
            when {
                appPref in setOf("en", "en-us", "en-gb") -> return DeviceTitleTargetLanguage(Kind.ENGLISH, "en", "English")
                appPref in setOf("zh-hant", "zh-tw", "zh-hk", "zh-mo", "hant", "traditional") ->
                    return DeviceTitleTargetLanguage(Kind.TRADITIONAL_CHINESE, "zh-Hant", "Traditional Chinese")
                appPref in setOf("zh", "zh-hans", "zh-cn", "zh-sg") ->
                    return DeviceTitleTargetLanguage(Kind.SIMPLIFIED_CHINESE, "zh-Hans", "Simplified Chinese")
                appPref in setOf("ja", "ja-jp") -> return DeviceTitleTargetLanguage(Kind.JAPANESE, "ja", "Japanese")
                appPref in setOf("tr", "tr-tr", "tr-cy") -> return DeviceTitleTargetLanguage(Kind.TURKISH, "tr", "Turkish")
                appPref in setOf("vi", "vi-vn", "vn") -> return DeviceTitleTargetLanguage(Kind.VIETNAMESE, "vi", "Vietnamese")
                appPref in setOf("ko", "ko-kr", "kr") -> return DeviceTitleTargetLanguage(Kind.KOREAN, "ko", "Korean")
                appPref in setOf("pt", "pt-br", "pt-pt") -> return DeviceTitleTargetLanguage(Kind.PORTUGUESE_BR, "pt-BR", "Portuguese (Brazil)")
                appPref == "ru" || appPref.startsWith("ru-") -> return DeviceTitleTargetLanguage(Kind.RUSSIAN, "ru", "Russian")
                appPref == "es" || appPref.startsWith("es-") -> return DeviceTitleTargetLanguage(Kind.SPANISH, "es", "Spanish")
                appPref == "de" || appPref.startsWith("de-") -> return DeviceTitleTargetLanguage(Kind.GERMAN, "de", "German")
                appPref == "fr" || appPref.startsWith("fr-") -> return DeviceTitleTargetLanguage(Kind.FRENCH, "fr", "French")
                appPref == "id" || appPref.startsWith("id-") || appPref == "in" || appPref.startsWith("in-") ->
                    return DeviceTitleTargetLanguage(Kind.INDONESIAN, "id", "Indonesian")
                appPref == "th" || appPref.startsWith("th-") -> return DeviceTitleTargetLanguage(Kind.THAI, "th", "Thai")
                appPref == "it" || appPref.startsWith("it-") || appPref == "italian" || appPref == "italiano" ->
                    return DeviceTitleTargetLanguage(Kind.ITALIAN, "it", "Italian")
                appPref == "pl" || appPref.startsWith("pl-") || appPref == "polish" || appPref == "polski" ->
                    return DeviceTitleTargetLanguage(Kind.POLISH, "pl", "Polish")
                appPref == "ar" || appPref.startsWith("ar-") || appPref == "ara" || appPref == "arabic" || appPref == "العربية" ->
                    return DeviceTitleTargetLanguage(Kind.ARABIC, "ar", "Arabic")
                appPref == "uk" || appPref.startsWith("uk-") || appPref == "ukr" || appPref == "ukrainian" || appPref == "українська" ->
                    return DeviceTitleTargetLanguage(Kind.UKRAINIAN, "uk", "Ukrainian")
                appPref == "he" || appPref.startsWith("he-") || appPref == "iw" || appPref.startsWith("iw-") || appPref == "heb" || appPref == "hebrew" || appPref == "עברית" ->
                    return DeviceTitleTargetLanguage(Kind.HEBREW, "he", "Hebrew")
                appPref == "ms" || appPref.startsWith("ms-") || appPref == "msa" || appPref == "may" || appPref == "zsm" || appPref == "malay" || appPref == "bahasa melayu" ->
                    return DeviceTitleTargetLanguage(Kind.MALAY, "ms", "Malay")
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
            if (lang == "vi" || lower == "vi" || lower.startsWith("vi-")) {
                return DeviceTitleTargetLanguage(Kind.VIETNAMESE, "vi", "Vietnamese")
            }
            if (lang == "ko" || lower == "ko" || lower.startsWith("ko-")) {
                return DeviceTitleTargetLanguage(Kind.KOREAN, "ko", "Korean")
            }
            if (lang == "pt" || lower == "pt" || lower.startsWith("pt-")) {
                return DeviceTitleTargetLanguage(Kind.PORTUGUESE_BR, "pt-BR", "Portuguese (Brazil)")
            }
            if (lang == "ru" || lower == "ru" || lower.startsWith("ru-")) {
                return DeviceTitleTargetLanguage(Kind.RUSSIAN, "ru", "Russian")
            }
            if (lang == "es" || lower == "es" || lower.startsWith("es-")) {
                return DeviceTitleTargetLanguage(Kind.SPANISH, "es", "Spanish")
            }
            if (lang == "de" || lower == "de" || lower.startsWith("de-")) {
                return DeviceTitleTargetLanguage(Kind.GERMAN, "de", "German")
            }
            if (lang == "fr" || lower == "fr" || lower.startsWith("fr-")) {
                return DeviceTitleTargetLanguage(Kind.FRENCH, "fr", "French")
            }
            if (lang == "id" || lang == "in" || lower == "id" || lower.startsWith("id-") || lower == "in" || lower.startsWith("in-")) {
                return DeviceTitleTargetLanguage(Kind.INDONESIAN, "id", "Indonesian")
            }
            if (lang == "th" || lower == "th" || lower.startsWith("th-")) {
                return DeviceTitleTargetLanguage(Kind.THAI, "th", "Thai")
            }
            if (lang == "it" || lower == "it" || lower.startsWith("it-")) {
                return DeviceTitleTargetLanguage(Kind.ITALIAN, "it", "Italian")
            }
            if (lang == "pl" || lower == "pl" || lower.startsWith("pl-")) {
                return DeviceTitleTargetLanguage(Kind.POLISH, "pl", "Polish")
            }
            if (lang == "ar" || lower == "ar" || lower.startsWith("ar-")) {
                return DeviceTitleTargetLanguage(Kind.ARABIC, "ar", "Arabic")
            }
            if (lang == "uk" || lower == "uk" || lower.startsWith("uk-")) {
                return DeviceTitleTargetLanguage(Kind.UKRAINIAN, "uk", "Ukrainian")
            }
            if (lang == "he" || lang == "iw" || lower == "he" || lower.startsWith("he-") || lower == "iw" || lower.startsWith("iw-")) {
                return DeviceTitleTargetLanguage(Kind.HEBREW, "he", "Hebrew")
            }
            if (lang == "ms" || lower == "ms" || lower.startsWith("ms-")) {
                return DeviceTitleTargetLanguage(Kind.MALAY, "ms", "Malay")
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

/**
 * Pure, deterministic planner that splits Markdown into translatable prose lines vs. untouched
 * structural blocks (fenced code / Mermaid blocks, Markdown tables, display LaTeX `$$...$$` / `\[...\]`,
 * horizontal rules, standalone images, and bare URLs/paths) and reconstructs translated Markdown while
 * preserving all structural blocks and list/heading/blockquote prefixes verbatim.
 */
data class MarkdownProseTranslationPlan(
    val lines: List<LinePlan>,
    val items: List<ProseItem>
) {
    data class ProseItem(
        val id: String,
        val text: String
    )

    sealed interface LinePlan {
        data class Passthrough(val line: String) : LinePlan
        data class ProseLine(
            val prefix: String,
            val id: String,
            val core: String,
            val original: String
        ) : LinePlan
    }

    fun apply(resolved: Map<String, String>): String? {
        if (items.isEmpty() || resolved.isEmpty()) return null
        var anyApplied = false
        val out = ArrayList<String>(lines.size)
        for (plan in lines) {
            when (plan) {
                is LinePlan.Passthrough -> out.add(plan.line)
                is LinePlan.ProseLine -> {
                    val tr = resolved[plan.id]?.trim()
                    if (!tr.isNullOrEmpty()) {
                        out.add(plan.prefix + tr)
                        anyApplied = true
                    } else {
                        out.add(plan.original)
                    }
                }
            }
        }
        return if (anyApplied) out.joinToString("\n") else null
    }

    companion object {
        private val urlOnlyRegex = Regex("""^(?:<)?(?:https?|file)://\S+(?:>)?$""", RegexOption.IGNORE_CASE)
        private val mdLinkUrlOnlyRegex = Regex("""^\[(?:https?|file)://[^\]]+]\((?:https?|file)://[^)]+\)$""", RegexOption.IGNORE_CASE)
        private val windowsDrivePathRegex = Regex("""^[A-Za-z]:\\.*""")

        fun build(
            markdown: String,
            target: DeviceTitleTargetLanguage = DeviceTitleTargetLanguage.current()
        ): MarkdownProseTranslationPlan {
            if (markdown.isEmpty()) {
                return MarkdownProseTranslationPlan(emptyList(), emptyList())
            }
            val normalized = markdown.replace("\r\n", "\n")
            val rawLines = normalized.split("\n")
            val plans = ArrayList<LinePlan>(rawLines.size)
            val items = mutableListOf<ProseItem>()

            var inFence = false
            var fenceChar = '`'
            var fenceLen = 0
            var inMathBlock = false
            var mathCloseToken = ""
            var inTableBlock = false

            for (lineIdx in rawLines.indices) {
                val line = rawLines[lineIdx]
                val trimmed = line.trim()

                // 1. Fenced code / Mermaid blocks (``` or ~~~, including nested 4+ fence markers)
                val fenceOpen = detectFenceMarker(trimmed)
                if (inFence) {
                    plans.add(LinePlan.Passthrough(line))
                    if (isClosingFence(trimmed, fenceChar, fenceLen)) {
                        inFence = false
                        fenceLen = 0
                    }
                    continue
                } else if (fenceOpen != null) {
                    inTableBlock = false
                    inFence = true
                    fenceChar = fenceOpen.first
                    fenceLen = fenceOpen.second
                    plans.add(LinePlan.Passthrough(line))
                    continue
                }

                // 2. Display LaTeX blocks ($$...$$ and \[...\])
                if (inMathBlock) {
                    plans.add(LinePlan.Passthrough(line))
                    if (trimmed.endsWith(mathCloseToken)) {
                        inMathBlock = false
                        mathCloseToken = ""
                    }
                    continue
                }
                if (trimmed.startsWith("$$")) {
                    inTableBlock = false
                    plans.add(LinePlan.Passthrough(line))
                    if (!(trimmed.length >= 4 && trimmed.endsWith("$$"))) {
                        inMathBlock = true
                        mathCloseToken = "$$"
                    }
                    continue
                }
                if (trimmed.startsWith("\\[")) {
                    inTableBlock = false
                    plans.add(LinePlan.Passthrough(line))
                    if (!trimmed.endsWith("\\]")) {
                        inMathBlock = true
                        mathCloseToken = "\\]"
                    }
                    continue
                }

                if (trimmed.isEmpty()) {
                    inTableBlock = false
                    plans.add(LinePlan.Passthrough(line))
                    continue
                }

                // 3. Markdown tables (preserved verbatim: bordered `|...|` and header+separator pipe tables)
                if (inTableBlock) {
                    if (trimmed.contains('|')) {
                        plans.add(LinePlan.Passthrough(line))
                        continue
                    } else {
                        inTableBlock = false
                    }
                }
                val isBorderedTable = trimmed.startsWith("|") && trimmed.endsWith("|") && trimmed.length >= 3
                val isTableSeparator = isMarkdownTableSeparator(trimmed)
                val nextIsTableSeparator = trimmed.contains('|') &&
                    lineIdx + 1 < rawLines.size &&
                    isMarkdownTableSeparator(rawLines[lineIdx + 1].trim())
                if (isBorderedTable || isTableSeparator || nextIsTableSeparator) {
                    inTableBlock = true
                    plans.add(LinePlan.Passthrough(line))
                    continue
                }

                // 4. Horizontal rules, standalone images, standalone HTML comments
                if (isHorizontalRule(trimmed) ||
                    (trimmed.startsWith("![") && trimmed.endsWith(")")) ||
                    (trimmed.startsWith("<!--") && trimmed.endsWith("-->"))
                ) {
                    plans.add(LinePlan.Passthrough(line))
                    continue
                }

                // 5. Split structural Markdown prefix (indent, blockquote, heading, list, checkbox) from prose core
                val (prefix, core) = splitMarkdownPrefixAndCore(line)
                val cleanCore = core.trim()
                if (cleanCore.isEmpty() ||
                    isPureUrlOrPath(cleanCore) ||
                    isInlineCodeOnly(cleanCore)
                ) {
                    plans.add(LinePlan.Passthrough(line))
                    continue
                }

                if (AIAssistCache.needsStepDetailTranslation(cleanCore, target)) {
                    val id = "ln_$lineIdx"
                    plans.add(LinePlan.ProseLine(prefix = prefix, id = id, core = cleanCore, original = line))
                    items.add(ProseItem(id = id, text = cleanCore))
                } else {
                    plans.add(LinePlan.Passthrough(line))
                }
            }

            return MarkdownProseTranslationPlan(lines = plans, items = items)
        }

        private fun detectFenceMarker(trimmed: String): Pair<Char, Int>? {
            if (trimmed.length < 3) return null
            val first = trimmed[0]
            if (first != '`' && first != '~') return null
            var count = 0
            while (count < trimmed.length && trimmed[count] == first) {
                count++
            }
            if (count < 3) return null
            // Inline code span like ```foo``` on a single line is not a fenced block opener if backticks appear later.
            if (first == '`' && trimmed.substring(count).contains('`')) return null
            return first to count
        }

        private fun isClosingFence(trimmed: String, fenceChar: Char, minLen: Int): Boolean {
            if (trimmed.length < minLen || trimmed[0] != fenceChar) return false
            var count = 0
            while (count < trimmed.length && trimmed[count] == fenceChar) {
                count++
            }
            return count >= minLen && trimmed.substring(count).isBlank()
        }

        private fun isMarkdownTableSeparator(trimmed: String): Boolean {
            if (!trimmed.contains('|') || !trimmed.contains('-')) return false
            if (!trimmed.all { it == '|' || it == '-' || it == ':' || it == ' ' || it == '\t' }) return false
            val cells = trimmed.trim('|').split('|')
            return cells.isNotEmpty() && cells.all { cell ->
                val c = cell.trim()
                c.isNotEmpty() && c.contains('-') && c.all { it == '-' || it == ':' }
            }
        }

        private fun isHorizontalRule(trimmed: String): Boolean {
            if (trimmed.length < 3) return false
            return trimmed.all { it == '-' || it == '*' || it == '_' || it == ' ' } &&
                trimmed.count { it == '-' || it == '*' || it == '_' } >= 3
        }

        private fun isPureUrlOrPath(cleanCore: String): Boolean {
            if (urlOnlyRegex.matches(cleanCore) || mdLinkUrlOnlyRegex.matches(cleanCore)) return true
            if (cleanCore.none { it.isWhitespace() }) {
                if (cleanCore.startsWith("/") || cleanCore.startsWith("./") || cleanCore.startsWith("../") ||
                    cleanCore.startsWith("~/") || cleanCore.contains("/Users/") || cleanCore.contains("/home/") ||
                    windowsDrivePathRegex.matches(cleanCore)
                ) {
                    return true
                }
            }
            return false
        }

        private fun isInlineCodeOnly(cleanCore: String): Boolean {
            if (cleanCore.length < 2 || !cleanCore.startsWith("`") || !cleanCore.endsWith("`")) return false
            val inner = cleanCore.substring(1, cleanCore.length - 1)
            return !inner.contains('`')
        }

        internal fun splitMarkdownPrefixAndCore(line: String): Pair<String, String> {
            val len = line.length
            var idx = 0

            fun consumeSpaces() {
                while (idx < len && (line[idx] == ' ' || line[idx] == '\t')) {
                    idx++
                }
            }

            consumeSpaces()

            // Blockquotes (`> `)
            while (idx < len && line[idx] == '>') {
                idx++
                consumeSpaces()
            }

            // ATX Headings (`#`..`######` followed by space)
            var hashEnd = idx
            var hashCount = 0
            while (hashEnd < len && line[hashEnd] == '#' && hashCount < 6) {
                hashEnd++
                hashCount++
            }
            if (hashCount > 0 && hashEnd < len && (line[hashEnd] == ' ' || line[hashEnd] == '\t')) {
                idx = hashEnd
                consumeSpaces()
                return line.substring(0, idx) to line.substring(idx)
            }

            // Unordered list (`- `, `* `, `+ `) + optional task checkbox (`[ ] `, `[x] `)
            if (idx < len && (line[idx] == '-' || line[idx] == '*' || line[idx] == '+')) {
                val next = idx + 1
                if (next < len && (line[next] == ' ' || line[next] == '\t')) {
                    idx = next
                    consumeSpaces()
                    val rem = line.substring(idx)
                    if (rem.startsWith("[ ] ") || rem.startsWith("[x] ") || rem.startsWith("[X] ")) {
                        idx += 4
                        consumeSpaces()
                    }
                    return line.substring(0, idx) to line.substring(idx)
                }
            }

            // Ordered list (`1. ` or `1) `)
            var numEnd = idx
            var digitCount = 0
            while (numEnd < len && line[numEnd].isDigit() && digitCount < 6) {
                numEnd++
                digitCount++
            }
            if (digitCount > 0 && numEnd < len && (line[numEnd] == '.' || line[numEnd] == ')')) {
                val afterPunct = numEnd + 1
                if (afterPunct < len && (line[afterPunct] == ' ' || line[afterPunct] == '\t')) {
                    idx = afterPunct
                    consumeSpaces()
                    return line.substring(0, idx) to line.substring(idx)
                }
            }

            return line.substring(0, idx) to line.substring(idx)
        }
    }
}

private val aiAssistJsonMediaType = "application/json; charset=utf-8".toMediaType()

@OptIn(kotlinx.coroutines.ExperimentalCoroutinesApi::class)
private suspend fun Call.awaitAIAssist(): Response = suspendCancellableCoroutine { cont ->
    cont.invokeOnCancellation {
        try { cancel() } catch (_: Throwable) {}
    }
    enqueue(object : Callback {
        override fun onResponse(call: Call, response: Response) {
            if (cont.isCancelled) {
                response.close()
            } else {
                cont.resume(response) { response.close() }
            }
        }
        override fun onFailure(call: Call, e: IOException) {
            if (!cont.isCancelled) {
                cont.resumeWithException(e)
            }
        }
    })
}

private suspend fun ApiClient.postAIAssistTranslate(
    items: List<AIAssistTranslateItem>,
    targetLang: String,
    force: Boolean,
    sourceModule: String?,
    cascadeId: String?
): Result<AIAssistTranslateResponse> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("Gateway unavailable"))
    val url = "$baseUrl/gateway/ai-assist/translate"
    try {
        val payload = buildJsonObject {
            putJsonArray("items") {
                for (item in items) {
                    addJsonObject {
                        put("id", item.id)
                        put("kind", item.kind)
                        put("text", item.text)
                    }
                }
            }
            put("targetLang", targetLang)
            put("force", force)
            put("client", "android")
            sourceModule?.trim()?.takeIf { it.isNotEmpty() }?.let { put("sourceModule", it) }
            cascadeId?.trim()?.takeIf { it.isNotEmpty() }?.let { put("cascadeId", it) }
        }
        val req = buildAuthorizedRequest(url)
            .post(payload.toString().toRequestBody(aiAssistJsonMediaType))
            .build()
        val callClient = okHttpClient.newBuilder()
            .readTimeout(24, TimeUnit.SECONDS)
            .build()
        callClient.newCall(req).awaitAIAssist().use { response ->
            val bodyStr = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException("HTTP ${response.code}"))
            }
            Result.success(JsonConfig.instance.decodeFromString<AIAssistTranslateResponse>(bodyStr))
        }
    } catch (e: kotlinx.coroutines.CancellationException) {
        throw e
    } catch (e: Exception) {
        Result.failure(e)
    }
}

object AIAssistCache {
    private const val STEP_DETAIL_CACHE_MAX_ENTRIES = 2000
    private const val MARKDOWN_PROSE_CACHE_MAX_ENTRIES = 240
    private const val MANUAL_AGENT_REPLY_CACHE_MAX_ENTRIES = 120
    private const val STEP_DETAIL_CHUNK_MAX_ITEMS = 12
    private const val STEP_DETAIL_CHUNK_MAX_CHARS = 4200
    private const val STEP_DETAIL_FAIL_BACKOFF_MS = 5L * 60L * 1000L

    private val _statusFlow = MutableStateFlow(AIAssistStatusPayload())
    val statusFlow: StateFlow<AIAssistStatusPayload> = _statusFlow.asStateFlow()

    private val cacheLock = Any()
    private val stepDetailCache = object : LinkedHashMap<String, String>(512, 0.75f, true) {
        override fun removeEldestEntry(eldest: MutableMap.MutableEntry<String, String>?): Boolean {
            return size > STEP_DETAIL_CACHE_MAX_ENTRIES
        }
    }
    private val stepDetailFailedUntil = HashMap<String, Long>()
    private val inFlightDetailRequests = ConcurrentHashMap<String, CompletableDeferred<String?>>()
    private val markdownProseCache = object : LinkedHashMap<String, String>(128, 0.75f, true) {
        override fun removeEldestEntry(eldest: MutableMap.MutableEntry<String, String>?): Boolean {
            return size > MARKDOWN_PROSE_CACHE_MAX_ENTRIES
        }
    }
    private val manualAgentReplyCache = object : LinkedHashMap<String, String>(64, 0.75f, true) {
        override fun removeEldestEntry(eldest: MutableMap.MutableEntry<String, String>?): Boolean {
            return size > MANUAL_AGENT_REPLY_CACHE_MAX_ENTRIES
        }
    }
    private val inFlightProseRequests = ConcurrentHashMap<String, CompletableDeferred<String?>>()

    fun update(status: AIAssistStatusPayload) {
        _statusFlow.value = status
    }

    fun updatePrefs(prefs: AIAssistPrefsPayload) {
        _statusFlow.value = _statusFlow.value.copy(prefs = prefs)
    }

    fun clearStepDetailCache() {
        synchronized(cacheLock) {
            stepDetailCache.clear()
            stepDetailFailedUntil.clear()
            markdownProseCache.clear()
            manualAgentReplyCache.clear()
        }
    }

    suspend fun refresh(apiClient: ApiClient?): Result<AIAssistStatusPayload> {
        val client = apiClient ?: return Result.failure(IllegalStateException("ApiClient unavailable"))
        return client.fetchAIAssistStatus().onSuccess { update(it) }
    }

    val MACHINE_PROVIDER_IDS: Set<String> = setOf(
        "bing_translate",
        "google_translate",
        "deepl",
        "deeplx",
        "libretranslate",
        "youdao",
        "openai_mt"
    )

    @JvmOverloads
    fun availableProviders(
        status: AIAssistStatusPayload,
        isTranslationTarget: Boolean = true
    ): List<AIAssistProviderSpec> {
        val base = if (status.providers.isNotEmpty()) status.providers else defaultProvidersFallback()
        return if (isTranslationTarget) base else base.filter { !it.isTranslationOnly }
    }

    fun activeMachineProviderName(status: AIAssistStatusPayload): String? {
        if (!status.effectiveTranslateAvailable || status.prefs.translateFollowsPrimary) return null
        val rawMode = status.prefs.translateEngineMode.trim().lowercase(Locale.ROOT)
        if (rawMode.isEmpty()) return null
        val spec = status.providers.firstOrNull { it.id.trim().lowercase(Locale.ROOT) == rawMode }
        if (spec != null && spec.isTranslationOnly) {
            val baseName = localizedProviderName(spec).ifBlank { status.effectiveTranslateModelName.ifBlank { spec.id } }
            val mdl = status.prefs.translateCustomModel.trim()
            return if (spec.effectiveUsesModel && mdl.isNotEmpty()) "$baseName · $mdl" else baseName
        }
        if (rawMode in MACHINE_PROVIDER_IDS) {
            val fallbackName = when (rawMode) {
                "bing_translate" -> "Bing Translate"
                "google_translate" -> "Google Translate"
                "deepl" -> "DeepL"
                "deeplx" -> "DeepLX"
                "libretranslate" -> "LibreTranslate"
                "youdao" -> localizedProviderName(AIAssistProviderSpec(id = "youdao"))
                "openai_mt" -> localizedProviderName(AIAssistProviderSpec(id = "openai_mt"))
                else -> rawMode
            }
            if (rawMode == "openai_mt") {
                val mdl = status.prefs.translateCustomModel.trim()
                if (mdl.isNotEmpty()) return "$fallbackName · $mdl"
            }
            return status.effectiveTranslateModelName.ifBlank { fallbackName }
        }
        return null
    }

    fun localizedProviderName(spec: AIAssistProviderSpec): String {
        val id = spec.id.trim().lowercase(Locale.ROOT)
        return when (id) {
            "builtin" -> when (L10n.currentLang) {
                L10n.AppLang.EN -> "Antigravity Built-in"
                L10n.AppLang.JA -> "Antigravity 内蔵"
                L10n.AppLang.TR -> "Antigravity Yerleşik"
                L10n.AppLang.VI -> "Tích hợp Antigravity"
                L10n.AppLang.KO -> "Antigravity 내장"
                L10n.AppLang.PT_BR -> "Integrado Antigravity"
                L10n.AppLang.RU -> "Встроенный Antigravity"
                L10n.AppLang.ES -> "Integrado de Antigravity"
                L10n.AppLang.DE -> "Antigravity integriert"
                L10n.AppLang.FR -> "Intégré Antigravity"
                L10n.AppLang.ID -> "Bawaan Antigravity"
                L10n.AppLang.TH -> "ในตัว Antigravity"
                L10n.AppLang.IT -> "Integrato Antigravity"
                L10n.AppLang.PL -> "Wbudowany Antigravity"
                L10n.AppLang.AR -> "مدمج في Antigravity"
                L10n.AppLang.UK -> "Вбудований Antigravity"
                L10n.AppLang.HE -> "מובנה ב-Antigravity"
                L10n.AppLang.MS -> "Terbina dalam Antigravity"
                L10n.AppLang.ZH_HANT -> "Antigravity 內建"
                L10n.AppLang.ZH -> "Antigravity 内置"
            }
            "gemini" -> when (L10n.currentLang) {
                L10n.AppLang.ZH_HANT, L10n.AppLang.ZH -> "Gemini 官方 API"
                else -> "Google Gemini API"
            }
            "openai" -> when (L10n.currentLang) {
                L10n.AppLang.EN -> "OpenAI-Compatible API"
                L10n.AppLang.JA -> "OpenAI 互換 API"
                L10n.AppLang.TR -> "OpenAI Uyumlu API"
                L10n.AppLang.VI -> "API tương thích OpenAI"
                L10n.AppLang.KO -> "OpenAI 호환 API"
                L10n.AppLang.PT_BR -> "API compatível com OpenAI"
                L10n.AppLang.RU -> "OpenAI-совместимый API"
                L10n.AppLang.ES -> "API compatible con OpenAI"
                L10n.AppLang.DE -> "OpenAI-kompatible API"
                L10n.AppLang.FR -> "API compatible OpenAI"
                L10n.AppLang.ID -> "API Kompatibel OpenAI"
                L10n.AppLang.TH -> "API เข้ากันได้กับ OpenAI"
                L10n.AppLang.IT -> "API compatibile con OpenAI"
                L10n.AppLang.PL -> "API zgodne z OpenAI"
                L10n.AppLang.AR -> "واجهة API متوافقة مع OpenAI"
                L10n.AppLang.UK -> "OpenAI-сумісний API"
                L10n.AppLang.HE -> "API תואם OpenAI"
                L10n.AppLang.MS -> "API Serasi OpenAI"
                L10n.AppLang.ZH_HANT -> "OpenAI 相容 API"
                L10n.AppLang.ZH -> "OpenAI 兼容接口"
            }
            "anthropic" -> "Anthropic Claude API"
            "youdao", "youdao_translate" -> when (L10n.currentLang) {
                L10n.AppLang.ZH -> "有道智云"
                L10n.AppLang.ZH_HANT -> "有道智雲"
                L10n.AppLang.JA -> "Youdao 翻訳"
                L10n.AppLang.TR -> "Youdao Çeviri"
                L10n.AppLang.VI -> "Youdao Dịch"
                L10n.AppLang.KO -> "Youdao 번역"
                L10n.AppLang.PT_BR -> "Youdao Tradutor"
                L10n.AppLang.RU -> "Youdao Переводчик"
                L10n.AppLang.ES -> "Traductor Youdao"
                L10n.AppLang.DE -> "Youdao Übersetzer"
                L10n.AppLang.FR -> "Youdao Traduction"
                L10n.AppLang.ID -> "Youdao Terjemahan"
                L10n.AppLang.TH -> "Youdao แปลภาษา"
                L10n.AppLang.IT -> "Youdao Traduttore"
                L10n.AppLang.PL -> "Tłumacz Youdao"
                L10n.AppLang.AR -> "ترجمة Youdao"
                L10n.AppLang.UK -> "Перекладач Youdao"
                L10n.AppLang.HE -> "תרגום Youdao"
                L10n.AppLang.MS -> "Terjemahan Youdao"
                L10n.AppLang.EN -> "Youdao Translate"
            }
            "openai_mt" -> when (L10n.currentLang) {
                L10n.AppLang.EN -> "OpenAI-Compatible MT"
                L10n.AppLang.JA -> "OpenAI 互換翻訳モデル"
                L10n.AppLang.TR -> "OpenAI Uyumlu Çeviri Modeli"
                L10n.AppLang.VI -> "Mô hình dịch tương thích OpenAI"
                L10n.AppLang.KO -> "OpenAI 호환 번역 모델"
                L10n.AppLang.PT_BR -> "MT compatível com OpenAI"
                L10n.AppLang.RU -> "OpenAI-совместимый переводчик"
                L10n.AppLang.ES -> "MT compatible con OpenAI"
                L10n.AppLang.DE -> "OpenAI-kompatibles Übersetzungsmodell"
                L10n.AppLang.FR -> "MT compatible OpenAI"
                L10n.AppLang.ID -> "MT Kompatibel OpenAI"
                L10n.AppLang.TH -> "โมเดลแปลภาษาเข้ากันได้กับ OpenAI"
                L10n.AppLang.IT -> "MT compatibile OpenAI"
                L10n.AppLang.PL -> "MT zgodny z OpenAI"
                L10n.AppLang.AR -> "نموذج ترجمة متوافق مع OpenAI"
                L10n.AppLang.UK -> "OpenAI-сумісний перекладач"
                L10n.AppLang.HE -> "מודל תרגום תואם OpenAI"
                L10n.AppLang.MS -> "Model Terjemahan Serasi OpenAI"
                L10n.AppLang.ZH_HANT -> "OpenAI 相容翻譯模型"
                L10n.AppLang.ZH -> "OpenAI 兼容翻译模型"
            }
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

    @JvmOverloads
    fun originSlotKey(
        mode: String,
        baseUrl: String,
        providers: List<AIAssistProviderSpec>,
        savedKeySlots: Map<String, String> = emptyMap()
    ): String {
        val m = mode.trim().lowercase(Locale.ROOT).ifEmpty { "openai" }
        if (m == "builtin" || m == "inherit") return ""
        val spec = providers.firstOrNull { it.id.trim().lowercase(Locale.ROOT) == m }
        if (spec != null && !spec.effectiveAcceptsApiKey) return ""
        if (spec == null && (m == "bing_translate" || m == "google_translate")) return ""
        val trimmed = baseUrl.trim()
        if (m == "deepl" && trimmed.isEmpty()) {
            val free = "deepl|https://api-free.deepl.com"
            val pro = "deepl|https://api.deepl.com"
            return if (!savedKeySlots[free].isNullOrBlank() && savedKeySlots[pro].isNullOrBlank()) free else pro
        }
        val fallbackUrl = spec?.defaultBaseUrl?.takeIf { it.isNotBlank() } ?: when (m) {
            "gemini" -> "https://generativelanguage.googleapis.com"
            "openai" -> "https://api.openai.com/v1"
            "anthropic" -> "https://api.anthropic.com"
            "deepl" -> "https://api.deepl.com"
            "libretranslate" -> "https://libretranslate.com"
            "youdao" -> "https://openapi.youdao.com"
            else -> ""
        }
        val effective = trimmed.ifEmpty { fallbackUrl }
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

    fun clearKeySlotKey(
        status: AIAssistStatusPayload,
        mode: String,
        baseUrl: String
    ): String {
        val m = mode.trim().lowercase(Locale.ROOT)
        var effective = baseUrl
        if (m == "deepl" &&
            effective.trim().isEmpty() &&
            !status.prefs.translateFollowsPrimary &&
            status.prefs.translateEngineMode.trim().lowercase(Locale.ROOT) == "deepl"
        ) {
            effective = status.prefs.translateCustomBaseUrl.trim().ifEmpty { "https://api.deepl.com" }
        }
        return originSlotKey(m, effective, availableProviders(status, isTranslationTarget = true), status.savedKeySlots)
    }

    @JvmOverloads
    fun savedMaskedKey(
        status: AIAssistStatusPayload,
        mode: String,
        baseUrl: String,
        isTranslationTarget: Boolean = false,
        useActiveFallback: Boolean = true
    ): String? {
        val m = mode.trim().lowercase(Locale.ROOT)
        if (m.isEmpty() || m == "builtin" || m == "inherit") return null
        val providers = availableProviders(status, isTranslationTarget = isTranslationTarget)
        val spec = providers.firstOrNull { it.id.trim().lowercase(Locale.ROOT) == m }
        if (!isTranslationTarget && (spec?.isTranslationOnly == true || m in MACHINE_PROVIDER_IDS)) return null
        if (spec != null && !spec.effectiveAcceptsApiKey) return null
        if (spec == null && (m == "bing_translate" || m == "google_translate")) return null
        val slot = if (useActiveFallback) {
            clearKeySlotKey(status, m, baseUrl)
        } else {
            originSlotKey(m, baseUrl, availableProviders(status, isTranslationTarget = true), status.savedKeySlots)
        }
        if (slot.isNotEmpty()) {
            val masked = status.savedKeySlots[slot]?.trim()
            if (!masked.isNullOrEmpty()) return masked
        }
        // Backward compatibility with gateways that only return legacy hasCustomApiKey/maskedApiKey
        if (status.savedKeySlots.isEmpty()) {
            if (isTranslationTarget && status.effectiveTranslateHasCustomApiKey) {
                val activeMode = status.prefs.translateEngineMode.trim().lowercase(Locale.ROOT)
                val activeSlot = clearKeySlotKey(status, activeMode, status.prefs.translateCustomBaseUrl)
                if (slot.isNotEmpty() && slot == activeSlot) {
                    return status.effectiveTranslateMaskedApiKey.ifBlank { "••••••••" }
                }
            }
            if (status.hasCustomApiKey) {
                val activeMode = status.prefs.engineMode.trim().lowercase(Locale.ROOT).ifEmpty { "openai" }
                val activeSlot = originSlotKey(activeMode, status.prefs.customBaseUrl, availableProviders(status, isTranslationTarget = true), status.savedKeySlots)
                if (slot.isNotEmpty() && slot == activeSlot) {
                    return status.maskedApiKey.ifBlank { "••••••••" }
                }
            }
        }
        return null
    }

    fun savedProfile(
        status: AIAssistStatusPayload,
        mode: String,
        isTranslationTarget: Boolean
    ): AIAssistEngineProfile? {
        val m = mode.trim().lowercase(Locale.ROOT)
        if (m.isEmpty() || m == "builtin" || m == "inherit") return null
        if (isTranslationTarget) {
            val activeTrMode = status.prefs.translateEngineMode.trim().lowercase(Locale.ROOT)
            if (activeTrMode == m) {
                val u = status.prefs.translateCustomBaseUrl.trim()
                val mod = status.prefs.translateCustomModel.trim()
                val proto = if (m == "openai_mt") status.prefs.translationProtocol.trim().lowercase(Locale.ROOT) else ""
                if (u.isNotEmpty() || mod.isNotEmpty() || proto.isNotEmpty()) {
                    return AIAssistEngineProfile(baseUrl = u, model = mod, protocol = proto)
                }
            }
            status.translateProviderProfiles[m]?.takeIf { it.hasAnyValue }?.let { return it }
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
        isTranslationTarget: Boolean
    ): AIAssistEngineProfile? {
        val m = mode.trim().lowercase(Locale.ROOT)
        if (m.isEmpty() || m == "builtin" || m == "inherit") return null
        val providers = availableProviders(status, isTranslationTarget = true)
        val slot = originSlotKey(m, baseUrl, providers, status.savedKeySlots)
        if (slot.isEmpty()) return null
        savedProfile(status, m, isTranslationTarget)?.let { channelProf ->
            if (originSlotKey(m, channelProf.baseUrl, providers, status.savedKeySlots) == slot) {
                return channelProf
            }
        }
        return status.slotProfiles[slot]?.takeIf { it.hasAnyValue }
    }

    fun dictationOriginSlotKey(baseUrl: String): String {
        val trimmed = baseUrl.trim()
        if (trimmed.isEmpty()) return ""
        return try {
            val uri = URI(trimmed)
            val scheme = uri.scheme?.lowercase(Locale.ROOT) ?: return ""
            if (scheme != "http" && scheme != "https") return ""
            val rawHost = uri.host?.lowercase(Locale.ROOT)?.trim() ?: return ""
            if (rawHost.isEmpty()) return ""
            val host = if (rawHost.contains(":") && !rawHost.startsWith("[")) "[$rawHost]" else rawHost
            val port = uri.port
            val includePort = port > 0 && !((scheme == "https" && port == 443) || (scheme == "http" && port == 80))
            val origin = if (includePort) "$scheme://$host:$port" else "$scheme://$host"
            "openai_stt|$origin"
        } catch (_: Exception) {
            ""
        }
    }

    fun savedDictationMaskedKey(status: AIAssistStatusPayload, baseUrl: String): String? {
        val slot = dictationOriginSlotKey(baseUrl)
        if (slot.isEmpty()) return null
        status.savedKeySlots[slot]?.trim()?.takeIf { it.isNotEmpty() }?.let { return it }
        if (status.dictationHasCustomApiKey && status.dictationMaskedApiKey.isNotBlank()) {
            val activeSlot = dictationOriginSlotKey(status.prefs.dictationBaseUrl)
            if (slot == activeSlot) return status.dictationMaskedApiKey.trim()
        }
        return null
    }

    fun dictationRefineOriginSlotKey(baseUrl: String): String {
        val trimmed = baseUrl.trim()
        if (trimmed.isEmpty()) return ""
        return try {
            val uri = URI(trimmed)
            val scheme = uri.scheme?.lowercase(Locale.ROOT) ?: return ""
            if (scheme != "http" && scheme != "https") return ""
            val rawHost = uri.host?.lowercase(Locale.ROOT)?.trim() ?: return ""
            if (rawHost.isEmpty()) return ""
            val host = if (rawHost.contains(":") && !rawHost.startsWith("[")) "[$rawHost]" else rawHost
            val port = uri.port
            val includePort = port > 0 && !((scheme == "https" && port == 443) || (scheme == "http" && port == 80))
            val origin = if (includePort) "$scheme://$host:$port" else "$scheme://$host"
            "dictation_refine|$origin"
        } catch (_: Exception) {
            ""
        }
    }

    fun savedDictationRefineMaskedKey(status: AIAssistStatusPayload, baseUrl: String): String? {
        val slot = dictationRefineOriginSlotKey(baseUrl)
        if (slot.isEmpty()) return null
        status.savedKeySlots[slot]?.trim()?.takeIf { it.isNotEmpty() }?.let { return it }
        if (status.dictationRefineHasCustomApiKey && status.dictationRefineMaskedApiKey.isNotBlank()) {
            val activeSlot = dictationRefineOriginSlotKey(status.prefs.dictationRefineBaseUrl)
            if (slot == activeSlot) return status.dictationRefineMaskedApiKey.trim()
        }
        return null
    }

    fun isKeyOptionalSTTEndpoint(baseUrl: String): Boolean {
        val trimmed = baseUrl.trim()
        if (trimmed.isEmpty()) return true
        return try {
            val uri = URI(trimmed)
            val rawHost = uri.host?.lowercase(Locale.ROOT)?.trim()?.trim('[', ']') ?: return true
            if (rawHost.isEmpty()) return true
            if (rawHost == "localhost" || rawHost == "127.0.0.1" || rawHost == "::1" || rawHost == "0.0.0.0") return true
            if (rawHost.endsWith(".local") || rawHost.endsWith(".lan") || rawHost.endsWith(".ts.net")) return true
            if (rawHost.startsWith("10.") || rawHost.startsWith("192.168.") || rawHost.startsWith("127.")) return true
            val parts = rawHost.split('.').mapNotNull { it.toIntOrNull() }
            if (parts.size == 4) {
                if (parts[0] == 172 && parts[1] in 16..31) return true
                if (parts[0] == 100 && parts[1] in 64..127) return true
            }
            false
        } catch (_: Exception) {
            true
        }
    }

    fun dictationSummaryLabel(status: AIAssistStatusPayload): String {
        if (status.dictationUsingCustomEngine) {
            val d = status.dictationDisplayName.trim()
            if (d.isNotEmpty()) return d
            val m = status.prefs.dictationModel.trim()
            if (m.isNotEmpty()) return m
            return L10n.t("自定义 OpenAI 兼容 STT")
        }
        if (status.prefs.isCustomDictationMode) {
            return L10n.t("未配置 STT")
        }
        return L10n.t("Antigravity 原生")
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
                    L10n.AppLang.VI -> "API tùy chỉnh"
                    L10n.AppLang.KO -> "사용자 지정 API"
                    L10n.AppLang.PT_BR -> "API personalizada"
                    L10n.AppLang.RU -> "Свой API"
                    L10n.AppLang.ES -> "API personalizada"
                    L10n.AppLang.DE -> "Eigene API"
                    L10n.AppLang.FR -> "API personnalisée"
                    L10n.AppLang.ID -> "API Kustom"
                    L10n.AppLang.TH -> "API กำหนดเอง"
                    L10n.AppLang.IT -> "API personalizzata"
                    L10n.AppLang.PL -> "Własne API"
                    L10n.AppLang.AR -> "API مخصصة"
                    L10n.AppLang.UK -> "Власний API"
                    L10n.AppLang.HE -> "API מותאם אישית"
                    L10n.AppLang.MS -> "API Tersuai"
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
                L10n.AppLang.VI -> "Tích hợp Antigravity"
                L10n.AppLang.KO -> "Antigravity 내장"
                L10n.AppLang.PT_BR -> "Integrado Antigravity"
                L10n.AppLang.RU -> "Встроенный Antigravity"
                L10n.AppLang.ES -> "Integrado de Antigravity"
                L10n.AppLang.DE -> "Antigravity integriert"
                L10n.AppLang.FR -> "Intégré Antigravity"
                L10n.AppLang.ID -> "Bawaan Antigravity"
                L10n.AppLang.TH -> "ในตัว Antigravity"
                L10n.AppLang.IT -> "Integrato Antigravity"
                L10n.AppLang.PL -> "Wbudowany Antigravity"
                L10n.AppLang.AR -> "مدمج في Antigravity"
                L10n.AppLang.UK -> "Вбудований Antigravity"
                L10n.AppLang.HE -> "מובנה ב-Antigravity"
                L10n.AppLang.MS -> "Terbina dalam Antigravity"
                L10n.AppLang.ZH_HANT -> "Antigravity 內建"
                L10n.AppLang.ZH -> "Antigravity 内置"
            }
        }
        return when (L10n.currentLang) {
            L10n.AppLang.EN -> "API Not Configured"
            L10n.AppLang.JA -> "API 未設定"
            L10n.AppLang.TR -> "API Yapılandırılmadı"
            L10n.AppLang.VI -> "Chưa cấu hình API"
            L10n.AppLang.KO -> "API 미설정"
            L10n.AppLang.PT_BR -> "API não configurada"
            L10n.AppLang.RU -> "API не настроен"
            L10n.AppLang.ES -> "API sin configurar"
            L10n.AppLang.DE -> "API nicht konfiguriert"
            L10n.AppLang.FR -> "API non configurée"
            L10n.AppLang.ID -> "API belum diatur"
            L10n.AppLang.TH -> "ยังไม่ได้ตั้งค่า API"
            L10n.AppLang.IT -> "API non configurata"
            L10n.AppLang.PL -> "API nieskonfigurowane"
            L10n.AppLang.AR -> "API غير مهيأة"
            L10n.AppLang.UK -> "API не налаштовано"
            L10n.AppLang.HE -> "ה-API לא הוגדר"
            L10n.AppLang.MS -> "API Belum Dikonfigurasikan"
            L10n.AppLang.ZH_HANT -> "未設定 API"
            L10n.AppLang.ZH -> "未配置 API"
        }
    }

    fun translateEngineSummaryLabel(
        status: AIAssistStatusPayload,
        includeResolved: Boolean = false
    ): String {
        val rawMode = status.prefs.translateEngineMode.trim().lowercase(Locale.ROOT)
        if (rawMode.isEmpty() || rawMode == "inherit") {
            val followShort = when (L10n.currentLang) {
                L10n.AppLang.EN -> "Follow AI Assist"
                L10n.AppLang.JA -> "AI アシストに追従"
                L10n.AppLang.TR -> "AI Yardımı İzle"
                L10n.AppLang.VI -> "Theo Trợ lý AI"
                L10n.AppLang.KO -> "AI 어시스트 따름"
                L10n.AppLang.PT_BR -> "Seguir IA"
                L10n.AppLang.RU -> "Как у ИИ"
                L10n.AppLang.ES -> "Seguir a IA"
                L10n.AppLang.DE -> "Wie KI-Assistent"
                L10n.AppLang.FR -> "Suit Assistant IA"
                L10n.AppLang.ID -> "Ikuti Asisten AI"
                L10n.AppLang.TH -> "ตามผู้ช่วย AI"
                L10n.AppLang.IT -> "Segue AI"
                L10n.AppLang.PL -> "Jak Asystent AI"
                L10n.AppLang.AR -> "يتبع مساعد AI"
                L10n.AppLang.UK -> "Як у ШІ"
                L10n.AppLang.HE -> "עוקב אחר AI"
                L10n.AppLang.MS -> "Ikut Pembantu AI"
                L10n.AppLang.ZH_HANT -> "跟隨智慧輔助"
                L10n.AppLang.ZH -> "跟随智能辅助"
            }
            return if (includeResolved) "$followShort · ${engineSummaryLabel(status)}" else followShort
        }
        activeMachineProviderName(status)?.let { return it }
        if (rawMode == "builtin") {
            return when (L10n.currentLang) {
                L10n.AppLang.EN -> "Antigravity Built-in"
                L10n.AppLang.JA -> "Antigravity 内蔵"
                L10n.AppLang.TR -> "Antigravity Yerleşik"
                L10n.AppLang.VI -> "Tích hợp Antigravity"
                L10n.AppLang.KO -> "Antigravity 내장"
                L10n.AppLang.PT_BR -> "Integrado Antigravity"
                L10n.AppLang.RU -> "Встроенный Antigravity"
                L10n.AppLang.ES -> "Integrado de Antigravity"
                L10n.AppLang.DE -> "Antigravity integriert"
                L10n.AppLang.FR -> "Intégré Antigravity"
                L10n.AppLang.ID -> "Bawaan Antigravity"
                L10n.AppLang.TH -> "ในตัว Antigravity"
                L10n.AppLang.IT -> "Integrato Antigravity"
                L10n.AppLang.PL -> "Wbudowany Antigravity"
                L10n.AppLang.AR -> "مدمج في Antigravity"
                L10n.AppLang.UK -> "Вбудований Antigravity"
                L10n.AppLang.HE -> "מובנה ב-Antigravity"
                L10n.AppLang.MS -> "Terbina dalam Antigravity"
                L10n.AppLang.ZH_HANT -> "Antigravity 內建"
                L10n.AppLang.ZH -> "Antigravity 内置"
            }
        }
        if (status.effectiveTranslateUsingCustomEngine) {
            val rawModel = status.prefs.translateCustomModel.trim()
            if (rawModel.isNotEmpty()) return rawModel
            if (status.effectiveTranslateModelName.isNotBlank()) return status.effectiveTranslateModelName
            return when (L10n.currentLang) {
                L10n.AppLang.EN -> "Custom API"
                L10n.AppLang.JA -> "カスタム API"
                L10n.AppLang.TR -> "Özel API"
                L10n.AppLang.VI -> "API tùy chỉnh"
                L10n.AppLang.KO -> "사용자 지정 API"
                L10n.AppLang.PT_BR -> "API personalizada"
                L10n.AppLang.RU -> "Свой API"
                L10n.AppLang.ES -> "API personalizada"
                L10n.AppLang.DE -> "Eigene API"
                L10n.AppLang.FR -> "API personnalisée"
                L10n.AppLang.ID -> "API Kustom"
                L10n.AppLang.TH -> "API กำหนดเอง"
                L10n.AppLang.IT -> "API personalizzata"
                L10n.AppLang.PL -> "Własne API"
                L10n.AppLang.AR -> "API مخصصة"
                L10n.AppLang.UK -> "Власний API"
                L10n.AppLang.HE -> "API מותאם"
                L10n.AppLang.MS -> "API Tersuai"
                L10n.AppLang.ZH_HANT -> "自訂 API"
                L10n.AppLang.ZH -> "自有 API"
            }
        }
        return when (L10n.currentLang) {
            L10n.AppLang.EN -> "API Not Configured"
            L10n.AppLang.JA -> "API 未設定"
            L10n.AppLang.TR -> "API Yapılandırılmadı"
            L10n.AppLang.VI -> "Chưa cấu hình API"
            L10n.AppLang.KO -> "API 미설정"
            L10n.AppLang.PT_BR -> "API não configurada"
            L10n.AppLang.RU -> "API не настроен"
            L10n.AppLang.ES -> "API sin configurar"
            L10n.AppLang.DE -> "API nicht konfiguriert"
            L10n.AppLang.FR -> "API non configurée"
            L10n.AppLang.ID -> "API belum diatur"
            L10n.AppLang.TH -> "ยังไม่ได้ตั้งค่า API"
            L10n.AppLang.IT -> "API non configurata"
            L10n.AppLang.PL -> "API nieskonfigurowane"
            L10n.AppLang.AR -> "API غير مهيأة"
            L10n.AppLang.UK -> "API не налаштовано"
            L10n.AppLang.HE -> "ה-API לא הוגדר"
            L10n.AppLang.MS -> "API Belum Dikonfigurasikan"
            L10n.AppLang.ZH_HANT -> "未設定 API"
            L10n.AppLang.ZH -> "未配置 API"
        }
    }

    /**
     * Strict single gate for both UI controls and translation requests:
     * when disabled (default OFF), demo mode, unpaired, unavailable, or English device -> zero UI chrome & zero calls.
     */
    fun isStepDetailTranslateActive(status: AIAssistStatusPayload = _statusFlow.value): Boolean {
        if (DemoGateway.isEnabled) return false
        val client = ApiClient.defaultInstance
        if (client == null || client.currentBaseUrl.isNullOrBlank()) return false
        val dev = DeviceTitleTargetLanguage.current()
        return dev.shouldShowSmartTranslation && status.effectiveTranslateAvailable && status.prefs.stepDetailTranslateEnabled
    }

    /**
     * Strict single gate for Swarm dashboard & board translation:
     * when disabled (default OFF), demo mode, unpaired, unavailable, or English device -> zero calls.
     */
    fun isSwarmTranslateActive(status: AIAssistStatusPayload = _statusFlow.value): Boolean {
        if (DemoGateway.isEnabled) return false
        val client = ApiClient.defaultInstance
        if (client == null || client.currentBaseUrl.isNullOrBlank()) return false
        val dev = DeviceTitleTargetLanguage.current()
        return dev.shouldShowSmartTranslation && status.effectiveTranslateAvailable && status.prefs.swarmTranslateEnabled
    }

    /**
     * Strict single gate for lazy Voice Call Summary translation (only triggered when user expands a voice call bubble):
     * when disabled (default OFF), demo mode, unpaired, unavailable, or English device -> zero calls.
     */
    fun isVoiceSummaryTranslateActive(status: AIAssistStatusPayload = _statusFlow.value): Boolean {
        if (DemoGateway.isEnabled) return false
        val client = ApiClient.defaultInstance
        if (client == null || client.currentBaseUrl.isNullOrBlank()) return false
        val dev = DeviceTitleTargetLanguage.current()
        return dev.shouldShowSmartTranslation && status.effectiveTranslateAvailable && status.prefs.voiceSummaryTranslateEnabled
    }

    /**
     * Strict single gate for live status / step plan / running tasks / floating activity hub translation.
     */
    fun isLiveStatusTranslateActive(status: AIAssistStatusPayload = _statusFlow.value): Boolean {
        if (DemoGateway.isEnabled) return false
        val client = ApiClient.defaultInstance
        if (client == null || client.currentBaseUrl.isNullOrBlank()) return false
        val dev = DeviceTitleTargetLanguage.current()
        return dev.shouldShowSmartTranslation && status.effectiveTranslateAvailable && status.prefs.liveStatusTranslateEnabled
    }

    /**
     * Strict single gate for subagent cards & inline summaries (follows live status or execution step translation).
     */
    fun isSubagentTranslateActive(status: AIAssistStatusPayload = _statusFlow.value): Boolean {
        if (DemoGateway.isEnabled) return false
        val client = ApiClient.defaultInstance
        if (client == null || client.currentBaseUrl.isNullOrBlank()) return false
        val dev = DeviceTitleTargetLanguage.current()
        return dev.shouldShowSmartTranslation &&
            status.effectiveTranslateAvailable &&
            (status.prefs.stepDetailTranslateEnabled || status.prefs.liveStatusTranslateEnabled)
    }

    /**
     * Readiness gate for explicit user-triggered on-demand translation (e.g. long-pressing an agent bubble -> "翻译此条").
     */
    fun isManualTranslateAvailable(status: AIAssistStatusPayload = _statusFlow.value): Boolean {
        if (DemoGateway.isEnabled) return false
        val client = ApiClient.defaultInstance
        if (client == null || client.currentBaseUrl.isNullOrBlank()) return false
        val dev = DeviceTitleTargetLanguage.current()
        return dev.shouldShowSmartTranslation && status.effectiveTranslateAvailable
    }

    /**
     * Gate for process/metadata translation (strictly excludes `titleTranslateEnabled` and never auto-translates final agent replies).
     */
    fun isAnyContentTranslateActive(status: AIAssistStatusPayload = _statusFlow.value): Boolean {
        return isSubagentTranslateActive(status)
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

    fun needsStepDetailTranslation(
        raw: String,
        target: DeviceTitleTargetLanguage = DeviceTitleTargetLanguage.current()
    ): Boolean {
        if (target.isEnglish) return false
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
        var cyrillicCount = 0
        var thaiCount = 0
        var arabicCount = 0
        var hebrewCount = 0
        for (ch in t) {
            val v = ch.code
            when {
                v in 0x4E00..0x9FFF || v in 0x3400..0x4DBF -> hanCount++
                v in 0x3040..0x30FF || v in 0x31F0..0x31FF -> kanaCount++
                v in 0xAC00..0xD7AF || v in 0x1100..0x11FF -> hangulCount++
                v in 0x41..0x5A || v in 0x61..0x7A -> latinCount++
                v in 0x0400..0x04FF -> cyrillicCount++
                v in 0x0E00..0x0E7F -> thaiCount++
                v in 0x0600..0x06FF || v in 0x0750..0x077F || v in 0x08A0..0x08FF -> arabicCount++
                v in 0x0590..0x05FF -> hebrewCount++
            }
        }

        return when (target.kind) {
            DeviceTitleTargetLanguage.Kind.ENGLISH -> false
            DeviceTitleTargetLanguage.Kind.SIMPLIFIED_CHINESE,
            DeviceTitleTargetLanguage.Kind.TRADITIONAL_CHINESE -> {
                if (kanaCount >= 2 || hangulCount >= 2 || cyrillicCount >= 3 || thaiCount >= 3 || arabicCount >= 3 || hebrewCount >= 3 || otherForeignCount >= 3) return true
                if (hanCount > 0 && hanCount * 3 >= (hanCount + latinCount)) return false
                latinCount >= 4
            }
            DeviceTitleTargetLanguage.Kind.JAPANESE -> {
                if (hangulCount >= 2 || cyrillicCount >= 3 || thaiCount >= 3 || arabicCount >= 3 || hebrewCount >= 3 || otherForeignCount >= 3) return true
                if (kanaCount >= 2 && (kanaCount + hanCount) * 3 >= (kanaCount + hanCount + latinCount)) return false
                latinCount >= 4 || hanCount >= 2
            }
            DeviceTitleTargetLanguage.Kind.KOREAN -> {
                if (hanCount >= 2 || kanaCount >= 2 || cyrillicCount >= 3 || thaiCount >= 3 || arabicCount >= 3 || hebrewCount >= 3 || otherForeignCount >= 3) return true
                if (hangulCount > 0 && hangulCount * 3 >= (hangulCount + latinCount)) return false
                latinCount >= 4
            }
            DeviceTitleTargetLanguage.Kind.RUSSIAN,
            DeviceTitleTargetLanguage.Kind.UKRAINIAN -> {
                if (hanCount >= 2 || kanaCount >= 2 || hangulCount >= 2 || thaiCount >= 3 || arabicCount >= 3 || hebrewCount >= 3 || otherForeignCount >= 3) return true
                if (cyrillicCount > 0 && cyrillicCount * 3 >= (cyrillicCount + latinCount)) return false
                latinCount >= 4
            }
            DeviceTitleTargetLanguage.Kind.THAI -> {
                if (hanCount >= 2 || kanaCount >= 2 || hangulCount >= 2 || cyrillicCount >= 3 || arabicCount >= 3 || hebrewCount >= 3 || otherForeignCount >= 3) return true
                if (thaiCount > 0 && thaiCount * 3 >= (thaiCount + latinCount)) return false
                latinCount >= 4
            }
            DeviceTitleTargetLanguage.Kind.ARABIC -> {
                if (hanCount >= 2 || kanaCount >= 2 || hangulCount >= 2 || cyrillicCount >= 3 || thaiCount >= 3 || hebrewCount >= 3 || otherForeignCount >= 3) return true
                if (arabicCount > 0 && arabicCount * 3 >= (arabicCount + latinCount)) return false
                latinCount >= 4
            }
            DeviceTitleTargetLanguage.Kind.HEBREW -> {
                if (hanCount >= 2 || kanaCount >= 2 || hangulCount >= 2 || cyrillicCount >= 3 || thaiCount >= 3 || arabicCount >= 3 || otherForeignCount >= 3) return true
                if (hebrewCount > 0 && hebrewCount * 3 >= (hebrewCount + latinCount)) return false
                latinCount >= 4
            }
            DeviceTitleTargetLanguage.Kind.TURKISH,
            DeviceTitleTargetLanguage.Kind.VIETNAMESE,
            DeviceTitleTargetLanguage.Kind.PORTUGUESE_BR,
            DeviceTitleTargetLanguage.Kind.SPANISH,
            DeviceTitleTargetLanguage.Kind.GERMAN,
            DeviceTitleTargetLanguage.Kind.FRENCH,
            DeviceTitleTargetLanguage.Kind.INDONESIAN,
            DeviceTitleTargetLanguage.Kind.ITALIAN,
            DeviceTitleTargetLanguage.Kind.POLISH,
            DeviceTitleTargetLanguage.Kind.MALAY,
            DeviceTitleTargetLanguage.Kind.OTHER_NON_ENGLISH ->
                latinCount >= 4 || hanCount >= 2 || kanaCount >= 2 || hangulCount >= 2 || cyrillicCount >= 3 || thaiCount >= 3 || arabicCount >= 3 || hebrewCount >= 3 || otherForeignCount >= 3
        }
    }

    internal fun normalizeStepDetailCacheKind(kind: String): String {
        return when (kind.trim().lowercase(Locale.ROOT)) {
            "", "detail", "prose", "manual_reply", "tool_title", "thought", "artifact",
            "focus", "subagent", "task", "title", "side_question_title" -> "text"
            else -> kind.trim().lowercase(Locale.ROOT)
        }
    }

    internal fun detailCacheKey(kind: String, text: String): String {
        val clean = text.trim()
        val digest = MessageDigest.getInstance("SHA-256").digest(clean.toByteArray(Charsets.UTF_8))
        val hex = buildString(32) {
            for (i in 0 until 16) {
                val b = digest[i].toInt() and 0xFF
                append("0123456789abcdef"[b ushr 4])
                append("0123456789abcdef"[b and 0x0F])
            }
        }
        return "${normalizeStepDetailCacheKind(kind)}|${DeviceTitleTargetLanguage.current().bcp47Tag}|$hex"
    }

    private fun manualReplyCacheKey(messageId: String, raw: String): String {
        val clean = raw.trim()
        val digest = MessageDigest.getInstance("SHA-256").digest(clean.toByteArray(Charsets.UTF_8))
        val hex = buildString(32) {
            for (i in 0 until 16) {
                val b = digest[i].toInt() and 0xFF
                append("0123456789abcdef"[b ushr 4])
                append("0123456789abcdef"[b and 0x0F])
            }
        }
        return "$messageId|${DeviceTitleTargetLanguage.current().bcp47Tag}|$hex"
    }

    /**
     * Returns a previously user-triggered manual translation for a specific agent reply message.
     * Untouched bubbles never consult shared step-detail caches automatically.
     */
    fun cachedManualAgentReplyTranslation(messageId: String, raw: String): String? {
        if (raw.isBlank() || !isManualTranslateAvailable()) return null
        val key = manualReplyCacheKey(messageId, raw)
        return synchronized(cacheLock) { manualAgentReplyCache[key] }
    }

    fun cachedStepDetailTranslation(kind: String, text: String): String? {
        val key = detailCacheKey(kind, text)
        return synchronized(cacheLock) { stepDetailCache[key] }
    }

    suspend fun translateStepDetailsOnDemand(
        items: List<AIAssistTranslateItem>,
        force: Boolean = false,
        sourceModule: String? = null,
        cascadeId: String? = null,
        allowAnyContentGate: Boolean = false,
        allowLiveStatusGate: Boolean = false,
        allowSwarmGate: Boolean = false,
        allowVoiceSummaryGate: Boolean = false,
        allowManualGate: Boolean = false
    ): Map<String, String> {
        val gateOpen = when {
            allowManualGate -> isManualTranslateAvailable()
            allowVoiceSummaryGate -> isVoiceSummaryTranslateActive()
            allowSwarmGate -> isSwarmTranslateActive()
            allowLiveStatusGate -> isLiveStatusTranslateActive()
            allowAnyContentGate -> isAnyContentTranslateActive()
            else -> isStepDetailTranslateActive()
        }
        if (!gateOpen) return emptyMap()
        val client = ApiClient.defaultInstance ?: return emptyMap()
        val targetLang = DeviceTitleTargetLanguage.current().bcp47Tag

        val now = System.currentTimeMillis()
        val resolved = LinkedHashMap<String, String>()
        data class UncachedEntry(
            val item: AIAssistTranslateItem,
            val extraIds: MutableList<String>,
            val cacheKey: String
        )
        data class AwaitingEntry(
            val id: String,
            val cacheKey: String,
            val deferred: CompletableDeferred<String?>
        )
        val uncached = mutableListOf<UncachedEntry>()
        val uncachedByKey = HashMap<String, UncachedEntry>()
        val ownedDeferreds = LinkedHashMap<String, CompletableDeferred<String?>>()
        val awaiting = mutableListOf<AwaitingEntry>()

        for (entry in items) {
            val clean = entry.text.trim()
            if (!needsStepDetailTranslation(clean)) continue
            val cKey = detailCacheKey(entry.kind, clean)
            val cachedHit: String?
            val backedOff: Boolean
            synchronized(cacheLock) {
                cachedHit = if (!force) stepDetailCache[cKey] else null
                val exp = stepDetailFailedUntil[cKey] ?: 0L
                backedOff = !force && now < exp
            }
            if (!cachedHit.isNullOrBlank()) {
                resolved[entry.id] = cachedHit
                continue
            }
            if (backedOff) continue

            uncachedByKey[cKey]?.let { existing ->
                existing.extraIds.add(entry.id)
                continue
            }
            if (!force) {
                val created = CompletableDeferred<String?>()
                val existing = inFlightDetailRequests.putIfAbsent(cKey, created)
                if (existing != null) {
                    awaiting.add(AwaitingEntry(entry.id, cKey, existing))
                    continue
                }
                ownedDeferreds[cKey] = created
            }
            val rec = UncachedEntry(entry.copy(text = clean), mutableListOf(), cKey)
            uncachedByKey[cKey] = rec
            uncached.add(rec)
        }

        if (uncached.isNotEmpty()) {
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

            val translatedByKey = HashMap<String, String>()
            var wasCanceled = false
            try {
                for (chunk in chunks) {
                    currentCoroutineContext().ensureActive()
                    val stillOpen = when {
                        allowManualGate -> isManualTranslateAvailable()
                        allowVoiceSummaryGate -> isVoiceSummaryTranslateActive()
                        allowSwarmGate -> isSwarmTranslateActive()
                        allowLiveStatusGate -> isLiveStatusTranslateActive()
                        allowAnyContentGate -> isAnyContentTranslateActive()
                        else -> isStepDetailTranslateActive()
                    }
                    if (!stillOpen) break
                    val res = if (!sourceModule.isNullOrBlank() || !cascadeId.isNullOrBlank()) {
                        client.postAIAssistTranslate(
                            items = chunk.map { it.item },
                            targetLang = targetLang,
                            force = force,
                            sourceModule = sourceModule,
                            cascadeId = cascadeId
                        )
                    } else {
                        client.translateStepDetails(
                            items = chunk.map { it.item },
                            targetLang = targetLang,
                            force = force
                        )
                    }
                    currentCoroutineContext().ensureActive()
                    val map = res.getOrNull()?.translations
                    val failExp = System.currentTimeMillis() + STEP_DETAIL_FAIL_BACKOFF_MS
                    synchronized(cacheLock) {
                        for (u in chunk) {
                            val cleanTr = map?.get(u.item.id)?.trim().orEmpty()
                            if (cleanTr.isNotEmpty()) {
                                resolved[u.item.id] = cleanTr
                                for (eid in u.extraIds) resolved[eid] = cleanTr
                                stepDetailCache[u.cacheKey] = cleanTr
                                stepDetailFailedUntil.remove(u.cacheKey)
                                translatedByKey[u.cacheKey] = cleanTr
                            } else {
                                stepDetailFailedUntil[u.cacheKey] = failExp
                            }
                        }
                        if (stepDetailFailedUntil.size > 800) {
                            val ts = System.currentTimeMillis()
                            stepDetailFailedUntil.entries.removeAll { it.value <= ts }
                        }
                    }
                }
            } catch (ce: CancellationException) {
                wasCanceled = true
                throw ce
            } finally {
                for ((cKey, def) in ownedDeferreds) {
                    inFlightDetailRequests.remove(cKey, def)
                    def.complete(if (wasCanceled) null else translatedByKey[cKey])
                }
            }
        }

        if (awaiting.isNotEmpty()) {
            for (a in awaiting) {
                currentCoroutineContext().ensureActive()
                val tr = runCatching { a.deferred.await() }.getOrNull()
                    ?: synchronized(cacheLock) { stepDetailCache[a.cacheKey] }
                if (!tr.isNullOrBlank()) {
                    resolved[a.id] = tr
                }
            }
        }
        return resolved
    }

    /**
     * Synchronous 0ms cache lookup for Markdown prose in execution steps (inline thoughts & Markdown artifacts),
     * gated strictly by `stepDetailTranslateEnabled`.
     */
    fun cachedMarkdownProseTranslation(
        raw: String,
        sourceModule: String? = null,
        cascadeId: String? = null,
        kind: String = "artifact"
    ): String? {
        if (raw.isBlank() || !isStepDetailTranslateActive()) return null
        val wholeKey = detailCacheKey("md_$kind", raw)
        synchronized(cacheLock) { markdownProseCache[wholeKey] }?.let { return it }

        val plan = MarkdownProseTranslationPlan.build(raw)
        if (plan.items.isEmpty()) return null
        val resolved = HashMap<String, String>(plan.items.size)
        for (item in plan.items) {
            cachedStepDetailTranslation(kind, item.text)?.let { hit ->
                resolved[item.id] = hit
            }
        }
        if (resolved.isEmpty()) return null
        val assembled = plan.apply(resolved) ?: return null
        if (resolved.size == plan.items.size) {
            synchronized(cacheLock) {
                markdownProseCache[wholeKey] = assembled
            }
        }
        return assembled
    }

    /**
     * Translates Markdown prose on demand for inline thoughts & Markdown artifacts while preserving
     * fenced code blocks, Mermaid blocks, Markdown tables, display LaTeX blocks, URLs/paths, and
     * headings/list prefixes verbatim. Gated strictly by `stepDetailTranslateEnabled`.
     */
    suspend fun translateMarkdownProseOnDemand(
        raw: String,
        sourceModule: String,
        cascadeId: String? = null,
        kind: String = "artifact",
        force: Boolean = false
    ): String? {
        if (raw.isBlank() || !isStepDetailTranslateActive()) return null
        val wholeKey = detailCacheKey("md_$kind", raw)
        if (!force) {
            synchronized(cacheLock) { markdownProseCache[wholeKey] }?.let { return it }
        }

        if (!force) {
            val existing = inFlightProseRequests[wholeKey]
            if (existing != null) {
                return existing.await()
            }
        }

        val deferred = CompletableDeferred<String?>()
        val registered = if (!force) inFlightProseRequests.putIfAbsent(wholeKey, deferred) else null
        if (registered != null) {
            return registered.await()
        }

        return try {
            val plan = MarkdownProseTranslationPlan.build(raw)
            if (plan.items.isEmpty()) {
                deferred.complete(null)
                return null
            }
            val reqItems = plan.items.map { AIAssistTranslateItem(id = it.id, kind = kind, text = it.text) }
            val resolved = translateStepDetailsOnDemand(
                items = reqItems,
                force = force,
                sourceModule = sourceModule,
                cascadeId = cascadeId
            )
            val assembled = plan.apply(resolved)
            if (!assembled.isNullOrBlank()) {
                synchronized(cacheLock) {
                    markdownProseCache[wholeKey] = assembled
                }
            }
            deferred.complete(assembled)
            assembled
        } catch (t: Throwable) {
            if (!deferred.isCompleted) {
                deferred.complete(null)
            }
            throw t
        } finally {
            if (!force) {
                inFlightProseRequests.remove(wholeKey, deferred)
            }
            if (!deferred.isCompleted) {
                deferred.complete(null)
            }
        }
    }

    /**
     * Explicit user-triggered translation for a single agent reply bubble ("翻译此条").
     * Never runs automatically; persists per-(messageId, content) in memory so scroll recycling preserves the user's choice.
     */
    suspend fun translateAgentReplyManually(
        raw: String,
        messageId: String,
        cascadeId: String? = null
    ): String? {
        if (raw.isBlank() || !isManualTranslateAvailable()) return null
        val key = manualReplyCacheKey(messageId, raw)
        synchronized(cacheLock) { manualAgentReplyCache[key] }?.let { return it }

        val plan = MarkdownProseTranslationPlan.build(raw)
        if (plan.items.isEmpty()) return null
        val reqItems = plan.items.map { AIAssistTranslateItem(id = it.id, kind = "manual_reply", text = it.text) }
        val resolved = translateStepDetailsOnDemand(
            items = reqItems,
            force = false,
            sourceModule = "android.agent_reply_manual",
            cascadeId = cascadeId,
            allowManualGate = true
        )
        val assembled = plan.apply(resolved) ?: return null
        if (assembled.isNotBlank()) {
            synchronized(cacheLock) {
                manualAgentReplyCache[key] = assembled
            }
        }
        return assembled
    }

    /**
     * Synchronous 0ms cache lookup for Swarm board Markdown posts gated strictly by `swarmTranslateEnabled`.
     */
    fun cachedSwarmMarkdownTranslation(
        raw: String,
        kind: String = "swarm_board"
    ): String? {
        if (raw.isBlank() || !isSwarmTranslateActive()) return null
        val wholeKey = detailCacheKey("md_$kind", raw)
        synchronized(cacheLock) { markdownProseCache[wholeKey] }?.let { return it }

        val plan = MarkdownProseTranslationPlan.build(raw)
        if (plan.items.isEmpty()) return null
        val resolved = HashMap<String, String>(plan.items.size)
        for (item in plan.items) {
            cachedStepDetailTranslation(kind, item.text)?.let { hit ->
                resolved[item.id] = hit
            }
        }
        if (resolved.isEmpty()) return null
        val assembled = plan.apply(resolved) ?: return null
        if (resolved.size == plan.items.size) {
            synchronized(cacheLock) {
                markdownProseCache[wholeKey] = assembled
            }
        }
        return assembled
    }

    /**
     * Translates Swarm board Markdown posts on demand while preserving fenced code blocks, tables, and @mentions.
     */
    suspend fun translateSwarmMarkdownOnDemand(
        raw: String,
        sourceModule: String = "android.swarm_board",
        cascadeId: String? = null,
        kind: String = "swarm_board",
        force: Boolean = false
    ): String? {
        if (raw.isBlank() || !isSwarmTranslateActive()) return null
        val wholeKey = detailCacheKey("md_$kind", raw)
        if (!force) {
            synchronized(cacheLock) { markdownProseCache[wholeKey] }?.let { return it }
            inFlightProseRequests[wholeKey]?.let { return it.await() }
        }

        val deferred = CompletableDeferred<String?>()
        val registered = if (!force) inFlightProseRequests.putIfAbsent(wholeKey, deferred) else null
        if (registered != null) return registered.await()

        return try {
            val plan = MarkdownProseTranslationPlan.build(raw)
            if (plan.items.isEmpty()) {
                deferred.complete(null)
                return null
            }
            val reqItems = plan.items.map { AIAssistTranslateItem(id = it.id, kind = kind, text = it.text) }
            val resolved = translateStepDetailsOnDemand(
                items = reqItems,
                force = force,
                sourceModule = sourceModule,
                cascadeId = cascadeId,
                allowSwarmGate = true
            )
            val assembled = plan.apply(resolved)
            if (!assembled.isNullOrBlank()) {
                synchronized(cacheLock) {
                    markdownProseCache[wholeKey] = assembled
                }
            }
            deferred.complete(assembled)
            assembled
        } catch (t: Throwable) {
            if (!deferred.isCompleted) deferred.complete(null)
            throw t
        } finally {
            if (!force) inFlightProseRequests.remove(wholeKey, deferred)
            if (!deferred.isCompleted) deferred.complete(null)
        }
    }

    /**
     * Synchronous 0ms cache lookup for a voice call summary sentence/bullet gated strictly by `voiceSummaryTranslateEnabled`.
     */
    fun cachedVoiceSummaryTranslation(
        text: String,
        status: AIAssistStatusPayload = _statusFlow.value
    ): String? {
        if (!isVoiceSummaryTranslateActive(status)) return null
        val clean = text.trim()
        if (clean.isEmpty()) return null
        return cachedStepDetailTranslation("voice_summary", clean)
    }

    /**
     * Lazily translates a voice call's summary lead and bullet points in a single batch when expanded by the user.
     */
    suspend fun translateVoiceSummaryOnDemand(
        lead: String?,
        points: List<String>,
        sourceModule: String = "android.voice_summary_expand",
        cascadeId: String? = null,
        force: Boolean = false
    ): Pair<String?, Map<String, String>> {
        if (!isVoiceSummaryTranslateActive()) return null to emptyMap()
        val reqItems = mutableListOf<AIAssistTranslateItem>()
        val cleanLead = lead?.trim().orEmpty()
        if (cleanLead.isNotEmpty() && needsStepDetailTranslation(cleanLead)) {
            reqItems.add(AIAssistTranslateItem(id = "lead", kind = "voice_summary", text = cleanLead))
        }
        val pointById = mutableListOf<Pair<String, String>>()
        points.forEachIndexed { idx, pt ->
            val clean = pt.trim()
            if (clean.isNotEmpty() && needsStepDetailTranslation(clean)) {
                val id = "pt_$idx"
                reqItems.add(AIAssistTranslateItem(id = id, kind = "voice_summary", text = clean))
                pointById.add(id to clean)
            }
        }
        if (reqItems.isEmpty()) return null to emptyMap()
        val resolved = translateStepDetailsOnDemand(
            items = reqItems,
            force = force,
            sourceModule = sourceModule,
            cascadeId = cascadeId,
            allowVoiceSummaryGate = true
        )
        val translatedPoints = LinkedHashMap<String, String>()
        for ((id, orig) in pointById) {
            resolved[id]?.takeIf { it.isNotBlank() }?.let { translatedPoints[orig] = it }
        }
        return resolved["lead"]?.takeIf { it.isNotBlank() } to translatedPoints
    }
}
