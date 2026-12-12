package com.antigravity.mobile.ui.util

import android.content.Context
import java.io.File
import java.util.Locale
import java.util.concurrent.ConcurrentHashMap
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonPrimitive

/**
 * 全局统一本地化引擎，支持简体中文 / 繁體中文 / 英文 / 日语 / 土耳其语 / 越南语 / 韩语 / 巴西葡萄牙语 / 俄语 / 西班牙语 / 德语 / 法语 / 印尼语 / 泰语 / 意大利语 / 波兰语 / 阿拉伯语 / 乌克兰语 / 希伯来语 / 马来语并跟随系统语言。
 * 规则：zh-Hant / zh-TW / zh-HK / zh-MO -> 繁體中文；其余 zh* -> 简体中文；ja* -> 日语；tr* -> 土耳其语；
 * vi* -> 越南语；ko* -> 韩语；pt* -> 巴西葡萄牙语；ru* -> 俄语；es* -> 西班牙语；de* -> 德语；
 * fr* -> 法语；id* / in* -> 印尼语；th* -> 泰语；it* -> 意大利语；pl* -> 波兰语；ar* -> 阿拉伯语；uk* -> 乌克兰语；he* / iw* -> 希伯来语；ms* -> 马来语；其余所有语言 -> 英文。
 *
 * 翻译字典已与 Kotlin 代码解耦，按语种存放于 `assets/i18n/<lang>.json`，运行时仅按需加载当前生效语种
 * （简体中文零 IO；其余语种懒加载单文件，并预留 `filesDir/i18n/<lang>.json` 本地覆盖层以支持未来按需热更新）。
 */
object L10n {
    enum class AppLang { ZH, ZH_HANT, EN, JA, TR, VI, KO, PT_BR, RU, ES, DE, FR, ID, TH, IT, PL, AR, UK, HE, MS }

    private val TURKISH_LOCALE: Locale = Locale.forLanguageTag("tr")
    private val VIETNAMESE_LOCALE: Locale = Locale.forLanguageTag("vi-VN")
    private val PORTUGUESE_BR_LOCALE: Locale = Locale.forLanguageTag("pt-BR")
    private val RUSSIAN_LOCALE: Locale = Locale.forLanguageTag("ru-RU")
    private val SPANISH_LOCALE: Locale = Locale.forLanguageTag("es")
    private val GERMAN_LOCALE: Locale = Locale.forLanguageTag("de-DE")
    private val FRENCH_LOCALE: Locale = Locale.FRANCE
    private val INDONESIAN_LOCALE: Locale = Locale.forLanguageTag("id-ID")
    private val THAI_LOCALE: Locale = Locale.forLanguageTag("th-TH")
    private val ITALIAN_LOCALE: Locale = Locale.ITALY
    private val POLISH_LOCALE: Locale = Locale.forLanguageTag("pl-PL")
    private val ARABIC_LOCALE: Locale = Locale.forLanguageTag("ar-u-nu-latn")
    private val UKRAINIAN_LOCALE: Locale = Locale.forLanguageTag("uk-UA")
    private val HEBREW_LOCALE: Locale = Locale.forLanguageTag("he-IL-u-nu-latn")
    private val MALAY_LOCALE: Locale = Locale.forLanguageTag("ms-MY")

    @Volatile
    private var appContext: Context? = null

    @Volatile
    private var languagePref: String = "system"

    private val _currentLangFlow = MutableStateFlow("system")
    val currentLangFlow: StateFlow<String> = _currentLangFlow.asStateFlow()

    private val loadedDicts = ConcurrentHashMap<AppLang, Map<String, String>>()
    private val langLoadLocks = ConcurrentHashMap<AppLang, Any>()
    private val patternAndMissCache = ConcurrentHashMap<AppLang, MutableMap<String, String>>()
    private val prewarmScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val prewarmStarted = java.util.concurrent.atomic.AtomicBoolean(false)
    @Volatile
    private var overrideDirScanned: Boolean = false
    @Volatile
    private var overrideCodes: Set<String> = emptySet()

    private data class ResolvedLangCache(
        val pref: String,
        val defaultLocale: Locale,
        val resolved: AppLang
    )

    @Volatile
    private var resolvedLangCache: ResolvedLangCache? = null

    private val TRADITIONAL_ZH_COUNTRIES = setOf("TW", "HK", "MO")
    private const val PATTERN_MISS_CACHE_MAX_ENTRIES = 512

    /**
     * 绑定 ApplicationContext，供运行时按需从 `assets/i18n/<lang>.json`（或 `filesDir/i18n/<lang>.json` 覆盖层）
     * 读取语言包。本方法仅保存引用并在后台 IO 线程预热当前语种，不在主线程做同步磁盘 IO。
     */
    fun init(context: Context) {
        val ctx = context.applicationContext ?: context
        appContext = ctx
        if (!prewarmStarted.compareAndSet(false, true)) return
        prewarmScope.launch {
            scanOverrideDir(ctx)
            val lang = currentLang
            val code = assetCodeFor(lang)
            if (code != null) {
                val hasOverride = code in overrideCodes
                if (hasOverride || !loadedDicts.containsKey(lang)) {
                    loadDictFor(lang, forceReload = hasOverride)
                }
            }
        }
    }

    /** 跟随系统语言切换后在后台 IO 线程预热最新生效语种，避免主线程同步读 asset。 */
    fun prewarmCurrentLangAsync() {
        resolvedLangCache = null
        val ctx = appContext ?: return
        prewarmScope.launch {
            if (!overrideDirScanned) {
                scanOverrideDir(ctx)
            }
            val lang = currentLang
            val code = assetCodeFor(lang) ?: return@launch
            val hasOverride = code in overrideCodes
            if (hasOverride || !loadedDicts.containsKey(lang)) {
                loadDictFor(lang, forceReload = hasOverride)
            }
        }
    }

    private fun scanOverrideDir(ctx: Context) {
        val found = runCatching {
            val dir = File(ctx.filesDir, "i18n")
            if (!dir.isDirectory) emptySet()
            else dir.listFiles()
                ?.asSequence()
                ?.filter { it.isFile && it.name.endsWith(".json") }
                ?.map { it.name.removeSuffix(".json") }
                ?.toSet()
                ?: emptySet()
        }.getOrDefault(emptySet())
        overrideCodes = found
        overrideDirScanned = true
    }

    private fun isOnAndroidMainThread(): Boolean = runCatching {
        android.os.Looper.myLooper() != null &&
            android.os.Looper.myLooper() == android.os.Looper.getMainLooper()
    }.getOrDefault(false)

    /** 清理已缓存的语言包（例如未来热更新写入 `filesDir/i18n/<lang>.json` 后触发重载）。 */
    fun clearPackCache(lang: AppLang? = null) {
        overrideDirScanned = false
        if (lang == null) {
            loadedDicts.clear()
            patternAndMissCache.clear()
        } else {
            loadedDicts.remove(lang)
            patternAndMissCache.remove(lang)
        }
    }

    internal fun loadedLangsForTest(): Set<AppLang> = loadedDicts.keys.toSet()

    fun assetCodeFor(lang: AppLang): String? = when (lang) {
        AppLang.EN -> "en"
        AppLang.JA -> "ja"
        AppLang.ZH_HANT -> "zh-Hant"
        AppLang.TR -> "tr"
        AppLang.VI -> "vi"
        AppLang.KO -> "ko"
        AppLang.PT_BR -> "pt-BR"
        AppLang.RU -> "ru"
        AppLang.ES -> "es"
        AppLang.DE -> "de"
        AppLang.FR -> "fr"
        AppLang.ID -> "id"
        AppLang.TH -> "th"
        AppLang.IT -> "it"
        AppLang.PL -> "pl"
        AppLang.AR -> "ar"
        AppLang.UK -> "uk"
        AppLang.HE -> "he"
        AppLang.MS -> "ms"
        AppLang.ZH -> null
    }

    private fun readLocalePackRaw(code: String): String? {
        val ctx = appContext
        if (ctx != null) {
            // 1. Optional local override cache (future dynamic CDN/hotfix pack hook).
            // Avoid synchronous ContextImpl.getFilesDir()/File.isFile() on the main thread when
            // no local override has been detected during background prewarm.
            val checkOverrideNow = !isOnAndroidMainThread() || (overrideDirScanned && code in overrideCodes)
            if (checkOverrideNow) {
                runCatching {
                    val overrideFile = File(File(ctx.filesDir, "i18n"), "$code.json")
                    if (overrideFile.isFile && overrideFile.canRead()) {
                        return overrideFile.readText(Charsets.UTF_8)
                    }
                }
            }
            // 2. Bundled APK/AAB asset
            runCatching {
                ctx.assets.open("i18n/$code.json").bufferedReader(Charsets.UTF_8).use {
                    return it.readText()
                }
            }
        }

        // 3. Pure JVM unit-test fallback (reads src/main/assets/i18n/<code>.json directly)
        val candidates = listOf(
            File("src/main/assets/i18n/$code.json"),
            File("app/src/main/assets/i18n/$code.json"),
            File("android/app/src/main/assets/i18n/$code.json")
        )
        for (file in candidates) {
            if (file.isFile && file.canRead()) {
                return file.readText(Charsets.UTF_8)
            }
        }
        val stream = L10n::class.java.classLoader?.getResourceAsStream("i18n/$code.json")
        if (stream != null) {
            return stream.bufferedReader(Charsets.UTF_8).use { it.readText() }
        }
        return null
    }

    private fun parseLocaleJson(raw: String): Map<String, String> {
        val root = Json.parseToJsonElement(raw) as? JsonObject ?: return emptyMap()
        val map = HashMap<String, String>(root.size + 16)
        for ((k, v) in root) {
            val str = runCatching { v.jsonPrimitive.contentOrNull }.getOrNull() ?: continue
            map[k] = str
        }
        return map
    }

    private fun loadDictFor(lang: AppLang, forceReload: Boolean = false): Map<String, String> {
        val code = assetCodeFor(lang) ?: return emptyMap()
        if (!forceReload) {
            loadedDicts[lang]?.let { return it }
        }
        val lock = langLoadLocks.computeIfAbsent(lang) { Any() }
        synchronized(lock) {
            if (!forceReload) {
                loadedDicts[lang]?.let { return it }
            }
            val raw = readLocalePackRaw(code) ?: return emptyMap()
            val parsed = runCatching { parseLocaleJson(raw) }.getOrNull() ?: return emptyMap()
            if (parsed.isNotEmpty()) {
                if (forceReload) {
                    loadedDicts[lang] = parsed
                    patternAndMissCache.remove(lang)
                    return parsed
                }
                loadedDicts.putIfAbsent(lang, parsed)
                return loadedDicts[lang] ?: parsed
            }
            return parsed
        }
    }

    private fun normalizePref(pref: String): String {
        val clean = pref.trim().replace('_', '-').lowercase(Locale.ROOT)
        return when {
            clean in setOf("en", "en-us", "en-gb") -> "en"
            clean in setOf("ja", "ja-jp") -> "ja"
            clean in setOf("tr", "tr-tr", "tr-cy") -> "tr"
            clean in setOf("vi", "vi-vn", "vn") -> "vi"
            clean in setOf("ko", "ko-kr", "kr") -> "ko"
            clean in setOf("pt", "pt-br", "pt-pt") -> "pt-BR"
            clean == "ru" || clean.startsWith("ru-") -> "ru"
            clean == "es" || clean.startsWith("es-") -> "es"
            clean == "de" || clean.startsWith("de-") -> "de"
            clean == "fr" || clean.startsWith("fr-") -> "fr"
            clean == "id" || clean.startsWith("id-") || clean == "in" || clean.startsWith("in-") -> "id"
            clean == "th" || clean.startsWith("th-") -> "th"
            clean == "it" || clean.startsWith("it-") || clean == "italian" || clean == "italiano" -> "it"
            clean == "pl" || clean.startsWith("pl-") || clean == "polish" || clean == "polski" -> "pl"
            clean == "ar" || clean.startsWith("ar-") || clean == "ara" || clean == "arabic" || clean == "العربية" -> "ar"
            clean == "uk" || clean.startsWith("uk-") || clean == "ukr" || clean == "ukrainian" || clean == "українська" -> "uk"
            clean == "he" || clean.startsWith("he-") || clean == "iw" || clean.startsWith("iw-") || clean == "heb" || clean == "hebrew" || clean == "עברית" -> "he"
            clean == "ms" || clean.startsWith("ms-") || clean == "msa" || clean == "may" || clean == "zsm" || clean == "malay" || clean == "bahasa melayu" -> "ms"
            clean in setOf("zh-hant", "zh-tw", "zh-hk", "zh-mo", "hant", "traditional") -> "zh-Hant"
            clean in setOf("zh", "zh-hans", "zh-cn", "zh-sg") -> "zh"
            else -> "system"
        }
    }

    fun setLanguagePreference(pref: String) {
        val normalized = normalizePref(pref)
        languagePref = normalized
        resolvedLangCache = null
        _currentLangFlow.value = normalized
    }

    fun getLanguagePreference(): String = languagePref

    private fun resolveSystemLocale(locale: Locale): AppLang {
        val lang = locale.language.lowercase(Locale.ROOT)
        val script = locale.script
        val country = locale.country.uppercase(Locale.ROOT)
        val tag = locale.toLanguageTag().replace('_', '-').lowercase(Locale.ROOT)
        return when {
            lang == "zh" -> {
                val isHant = script.equals("Hant", ignoreCase = true) ||
                    (!script.equals("Hans", ignoreCase = true) && (
                        country in TRADITIONAL_ZH_COUNTRIES ||
                            tag.startsWith("zh-hant") ||
                            tag.startsWith("zh-tw") ||
                            tag.startsWith("zh-hk") ||
                            tag.startsWith("zh-mo")
                        ))
                if (isHant) AppLang.ZH_HANT else AppLang.ZH
            }
            lang == "en" -> AppLang.EN
            lang == "ja" -> AppLang.JA
            lang == "tr" -> AppLang.TR
            lang == "vi" -> AppLang.VI
            lang == "ko" -> AppLang.KO
            lang == "pt" -> AppLang.PT_BR
            lang == "ru" -> AppLang.RU
            lang == "es" -> AppLang.ES
            lang == "de" -> AppLang.DE
            lang == "fr" -> AppLang.FR
            lang == "id" || lang == "in" -> AppLang.ID
            lang == "th" -> AppLang.TH
            lang == "it" -> AppLang.IT
            lang == "pl" -> AppLang.PL
            lang == "ar" -> AppLang.AR
            lang == "uk" -> AppLang.UK
            lang == "he" || lang == "iw" -> AppLang.HE
            lang == "ms" -> AppLang.MS
            else -> AppLang.EN
        }
    }

    val currentLang: AppLang
        get() = when (val pref = languagePref) {
            "en" -> AppLang.EN
            "ja" -> AppLang.JA
            "tr" -> AppLang.TR
            "vi" -> AppLang.VI
            "ko" -> AppLang.KO
            "pt-BR" -> AppLang.PT_BR
            "ru" -> AppLang.RU
            "es" -> AppLang.ES
            "de" -> AppLang.DE
            "fr" -> AppLang.FR
            "id" -> AppLang.ID
            "th" -> AppLang.TH
            "it" -> AppLang.IT
            "pl" -> AppLang.PL
            "ar" -> AppLang.AR
            "uk" -> AppLang.UK
            "he" -> AppLang.HE
            "ms" -> AppLang.MS
            "zh-Hant" -> AppLang.ZH_HANT
            "zh" -> AppLang.ZH
            else -> {
                val locale = Locale.getDefault()
                val cached = resolvedLangCache
                if (cached != null && cached.pref == pref && cached.defaultLocale == locale) {
                    cached.resolved
                } else {
                    resolveSystemLocale(locale).also { resolved ->
                        resolvedLangCache = ResolvedLangCache(pref, locale, resolved)
                    }
                }
            }
        }

    val isEnglish: Boolean
        get() = currentLang == AppLang.EN

    val isJapanese: Boolean
        get() = currentLang == AppLang.JA

    val isTurkish: Boolean
        get() = currentLang == AppLang.TR

    fun isTr(): Boolean = isTurkish

    val isVietnamese: Boolean
        get() = currentLang == AppLang.VI

    fun isVi(): Boolean = isVietnamese

    val isKorean: Boolean
        get() = currentLang == AppLang.KO

    fun isKo(): Boolean = isKorean

    val isPortugueseBR: Boolean
        get() = currentLang == AppLang.PT_BR

    fun isPtBR(): Boolean = isPortugueseBR

    val isRussian: Boolean
        get() = currentLang == AppLang.RU

    fun isRu(): Boolean = isRussian

    val isSpanish: Boolean
        get() = currentLang == AppLang.ES

    fun isEs(): Boolean = isSpanish

    val isGerman: Boolean
        get() = currentLang == AppLang.DE

    fun isDe(): Boolean = isGerman

    val isFrench: Boolean
        get() = currentLang == AppLang.FR

    fun isFr(): Boolean = isFrench

    val isIndonesian: Boolean
        get() = currentLang == AppLang.ID

    fun isId(): Boolean = isIndonesian

    val isThai: Boolean
        get() = currentLang == AppLang.TH

    fun isTh(): Boolean = isThai

    val isItalian: Boolean
        get() = currentLang == AppLang.IT

    fun isIt(): Boolean = isItalian

    val isPolish: Boolean
        get() = currentLang == AppLang.PL

    fun isPl(): Boolean = isPolish

    val isArabic: Boolean
        get() = currentLang == AppLang.AR

    fun isAr(): Boolean = isArabic

    val isUkrainian: Boolean
        get() = currentLang == AppLang.UK

    fun isUk(): Boolean = isUkrainian

    val isHebrew: Boolean
        get() = currentLang == AppLang.HE

    fun isHe(): Boolean = isHebrew

    val isMalay: Boolean
        get() = currentLang == AppLang.MS

    fun isMs(): Boolean = isMalay

    fun isRtl(lang: AppLang): Boolean = lang == AppLang.AR || lang == AppLang.HE

    val isRtl: Boolean
        get() = isRtl(currentLang)

    fun uppercaseUi(text: String): String =
        text.uppercase(if (isTurkish) TURKISH_LOCALE else Locale.ROOT)

    fun numberLocale(lang: AppLang = currentLang): Locale = when (lang) {
        AppLang.PT_BR -> PORTUGUESE_BR_LOCALE
        AppLang.RU -> RUSSIAN_LOCALE
        AppLang.ES -> SPANISH_LOCALE
        AppLang.DE -> GERMAN_LOCALE
        AppLang.FR -> FRENCH_LOCALE
        AppLang.ID -> INDONESIAN_LOCALE
        AppLang.IT -> ITALIAN_LOCALE
        AppLang.PL -> POLISH_LOCALE
        AppLang.AR -> ARABIC_LOCALE
        AppLang.UK -> UKRAINIAN_LOCALE
        AppLang.HE -> HEBREW_LOCALE
        AppLang.MS -> MALAY_LOCALE
        else -> Locale.US
    }

    fun formatDecimal(value: Double, decimals: Int = 1, lang: AppLang = currentLang): String =
        String.format(numberLocale(lang), "%.${decimals}f", value)

    fun formatLatencyMs(ms: Long, lang: AppLang = currentLang): String =
        if (lang == AppLang.RU || lang == AppLang.UK) "$ms мс" else "$ms ms"

    fun formatShortFileSize(bytes: Long, lang: AppLang = currentLang): String {
        val safe = bytes.coerceAtLeast(0L)
        val (b, kb, mb, gb) = when (lang) {
            AppLang.RU, AppLang.UK -> arrayOf("Б", "КБ", "МБ", "ГБ")
            AppLang.FR -> arrayOf("o", "Ko", "Mo", "Go")
            else -> arrayOf("B", "KB", "MB", "GB")
        }
        val loc = numberLocale(lang)
        return when {
            safe < 1000L -> "$safe $b"
            safe < 1_000_000L -> {
                val v = safe / 1000.0
                if (v >= 10.0 || safe % 1000L == 0L) String.format(loc, "%.0f %s", v, kb)
                else String.format(loc, "%.1f %s", v, kb)
            }
            safe < 1_000_000_000L -> {
                val v = safe / 1_000_000.0
                if (v >= 100.0) String.format(loc, "%.0f %s", v, mb)
                else String.format(loc, "%.1f %s", v, mb)
            }
            else -> String.format(loc, "%.2f %s", safe / 1_000_000_000.0, gb)
        }
    }

    fun formatPercent(value: Double, decimals: Int = 0): String {
        val num = if (decimals <= 0) {
            value.toInt().toString()
        } else {
            String.format(numberLocale(), "%.${decimals}f", value)
        }
        return if (isTurkish) "%$num" else "$num%"
    }

    fun localizeQuotaTitle(raw: String): String = when (raw) {
        "Gemini · 5h" -> when (currentLang) {
            AppLang.ZH -> "Gemini · 5小时"
            AppLang.ZH_HANT -> "Gemini · 5小時"
            AppLang.JA -> "Gemini · 5時間"
            AppLang.TR -> "Gemini · 5 sa"
            AppLang.VI -> "Gemini · 5 giờ"
            AppLang.KO -> "Gemini · 5시간"
            AppLang.RU -> "Gemini · 5 ч"
            AppLang.UK -> "Gemini · 5 год"
            AppLang.DE -> "Gemini · 5 Std."
            AppLang.ID, AppLang.MS -> "Gemini · 5 jam"
            AppLang.TH -> "Gemini · 5 ชม."
            AppLang.AR, AppLang.HE, AppLang.IT, AppLang.PL, AppLang.FR, AppLang.ES, AppLang.PT_BR, AppLang.EN -> "Gemini · 5h"
        }
        "Claude · 5h" -> when (currentLang) {
            AppLang.ZH -> "Claude · 5小时"
            AppLang.ZH_HANT -> "Claude · 5小時"
            AppLang.JA -> "Claude · 5時間"
            AppLang.TR -> "Claude · 5 sa"
            AppLang.VI -> "Claude · 5 giờ"
            AppLang.KO -> "Claude · 5시간"
            AppLang.RU -> "Claude · 5 ч"
            AppLang.UK -> "Claude · 5 год"
            AppLang.DE -> "Claude · 5 Std."
            AppLang.ID, AppLang.MS -> "Claude · 5 jam"
            AppLang.TH -> "Claude · 5 ชม."
            AppLang.AR, AppLang.HE, AppLang.IT, AppLang.PL, AppLang.FR, AppLang.ES, AppLang.PT_BR, AppLang.EN -> "Claude · 5h"
        }
        "Gemini · Weekly" -> when (currentLang) {
            AppLang.ZH -> "Gemini · 每周"
            AppLang.ZH_HANT -> "Gemini · 每週"
            AppLang.JA -> "Gemini · 週間"
            AppLang.TR -> "Gemini · Haftalık"
            AppLang.VI -> "Gemini · Hàng tuần"
            AppLang.KO -> "Gemini · 주간"
            AppLang.PT_BR, AppLang.ES -> "Gemini · Semanal"
            AppLang.RU -> "Gemini · Неделя"
            AppLang.UK -> "Gemini · Тиждень"
            AppLang.DE -> "Gemini · Woche"
            AppLang.FR -> "Gemini · Hebdo"
            AppLang.ID, AppLang.MS -> "Gemini · Mingguan"
            AppLang.TH -> "Gemini · รายสัปดาห์"
            AppLang.IT -> "Gemini · Settimana"
            AppLang.PL -> "Gemini · Tydzień"
            AppLang.AR -> "Gemini · أسبوعي"
            AppLang.HE -> "Gemini · שבועי"
            AppLang.EN -> "Gemini · Weekly"
        }
        "Claude · Weekly" -> when (currentLang) {
            AppLang.ZH -> "Claude · 每周"
            AppLang.ZH_HANT -> "Claude · 每週"
            AppLang.JA -> "Claude · 週間"
            AppLang.TR -> "Claude · Haftalık"
            AppLang.VI -> "Claude · Hàng tuần"
            AppLang.KO -> "Claude · 주간"
            AppLang.PT_BR, AppLang.ES -> "Claude · Semanal"
            AppLang.RU -> "Claude · Неделя"
            AppLang.UK -> "Claude · Тиждень"
            AppLang.DE -> "Claude · Woche"
            AppLang.FR -> "Claude · Hebdo"
            AppLang.ID, AppLang.MS -> "Claude · Mingguan"
            AppLang.TH -> "Claude · รายสัปดาห์"
            AppLang.IT -> "Claude · Settimana"
            AppLang.PL -> "Claude · Tydzień"
            AppLang.AR -> "Claude · أسبوعي"
            AppLang.HE -> "Claude · שבועי"
            AppLang.EN -> "Claude · Weekly"
        }
        "5h" -> when (currentLang) {
            AppLang.ZH -> "5小时"
            AppLang.ZH_HANT -> "5小時"
            AppLang.JA -> "5時間"
            AppLang.TR -> "5 sa"
            AppLang.VI -> "5 giờ"
            AppLang.KO -> "5시간"
            AppLang.RU -> "5 ч"
            AppLang.UK -> "5 год"
            AppLang.DE -> "5 Std."
            AppLang.ID, AppLang.MS -> "5 jam"
            AppLang.TH -> "5 ชม."
            AppLang.AR, AppLang.HE, AppLang.IT, AppLang.PL, AppLang.FR, AppLang.ES, AppLang.PT_BR, AppLang.EN -> "5h"
        }
        else -> raw
    }

    private val compactDurationRegex by lazy { Regex("""(<)?(\d+)\s*([dhm])\b""") }

    fun localizeResetFriendly(raw: String): String {
        val trimmed = raw.trim()
        if (trimmed.isEmpty()) return trimmed
        if (trimmed == "已就绪" || trimmed == "就绪" || trimmed == "已就緒" || trimmed == "就緒" || trimmed.equals("ready", ignoreCase = true)) {
            return "已就绪".loc
        }
        if (trimmed == "未知" || trimmed.equals("unknown", ignoreCase = true)) {
            return "未知".loc
        }
        val lang = currentLang
        if (lang == AppLang.EN) return trimmed
        if (!compactDurationRegex.containsMatchIn(trimmed)) return trimmed.loc
        return compactDurationRegex.replace(trimmed) { m ->
            val lt = m.groupValues[1]
            val num = m.groupValues[2]
            val unit = when (lang to m.groupValues[3]) {
                AppLang.TR to "d" -> "g"
                AppLang.TR to "h" -> "sa"
                AppLang.TR to "m" -> "dk"
                AppLang.VI to "d" -> "ng"
                AppLang.VI to "h" -> "g"
                AppLang.VI to "m" -> "p"
                AppLang.KO to "d" -> "일"
                AppLang.KO to "h" -> "시간"
                AppLang.KO to "m" -> "분"
                AppLang.PT_BR to "d" -> "d"
                AppLang.PT_BR to "h" -> "h"
                AppLang.PT_BR to "m" -> "m"
                AppLang.RU to "d" -> "д"
                AppLang.RU to "h" -> "ч"
                AppLang.RU to "m" -> "м"
                AppLang.ES to "d" -> "d"
                AppLang.ES to "h" -> "h"
                AppLang.ES to "m" -> "m"
                AppLang.DE to "d" -> " T"
                AppLang.DE to "h" -> " Std."
                AppLang.DE to "m" -> " Min."
                AppLang.FR to "d" -> "j"
                AppLang.FR to "h" -> "h"
                AppLang.FR to "m" -> "min"
                AppLang.ID to "d" -> " hr"
                AppLang.ID to "h" -> " jam"
                AppLang.ID to "m" -> " mnt"
                AppLang.TH to "d" -> " วัน"
                AppLang.TH to "h" -> " ชม."
                AppLang.TH to "m" -> " นาที"
                AppLang.IT to "d" -> "g"
                AppLang.IT to "h" -> "h"
                AppLang.IT to "m" -> "min"
                AppLang.PL to "d" -> " d"
                AppLang.PL to "h" -> " godz."
                AppLang.PL to "m" -> " min"
                AppLang.AR to "d" -> " ي"
                AppLang.AR to "h" -> " س"
                AppLang.AR to "m" -> " د"
                AppLang.UK to "d" -> " д"
                AppLang.UK to "h" -> " год"
                AppLang.UK to "m" -> " хв"
                AppLang.HE to "d" -> " י׳"
                AppLang.HE to "h" -> " ש׳"
                AppLang.HE to "m" -> " ד׳"
                AppLang.MS to "d" -> " hr"
                AppLang.MS to "h" -> " jam"
                AppLang.MS to "m" -> " min"
                AppLang.ZH to "d" -> "天"
                AppLang.ZH to "h" -> "小时"
                AppLang.ZH to "m" -> "分"
                AppLang.ZH_HANT to "d" -> "天"
                AppLang.ZH_HANT to "h" -> "小時"
                AppLang.ZH_HANT to "m" -> "分"
                AppLang.JA to "d" -> "日"
                AppLang.JA to "h" -> "時間"
                AppLang.JA to "m" -> "分"
                else -> m.groupValues[3]
            }
            "$lt$num$unit"
        }
    }

    val isTraditionalChinese: Boolean
        get() = currentLang == AppLang.ZH_HANT

    val isSimplifiedChinese: Boolean
        get() = currentLang == AppLang.ZH

    val isChinese: Boolean
        get() = currentLang == AppLang.ZH || currentLang == AppLang.ZH_HANT

    internal data class PatternRule(
        val regex: Regex,
        val transform: (MatchResult) -> String
    )

    private fun enPlural(n: String, singular: String, plural: String): String =
        if (n == "1") "$n $singular" else "$n $plural"

    private val patternRulesEn: List<PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} steps" },
        PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> "${m.groupValues[1]} failed" },
        PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> "${m.groupValues[1]} skipped" },
        // 时间相对描述
        PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "${m.groupValues[1]}s ago" },
        PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "${m.groupValues[1]}m ago" },
        PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "${m.groupValues[1]}h ago" },
        PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "${m.groupValues[1]}d ago" },

        // 数量与实体
        PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${enPlural(m.groupValues[1], "file", "files")} ready · Choose destination" },
        PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> enPlural(m.groupValues[1], "file", "files") },
        PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> enPlural(m.groupValues[1], "workspace", "workspaces") },
        PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> "${enPlural(m.groupValues[1], "sub-agent", "sub-agents")} running" },
        PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> enPlural(m.groupValues[1], "sub-agent", "sub-agents") },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${enPlural(m.groupValues[1], "background task", "background tasks")} running (${enPlural(m.groupValues[2], "daemon", "daemons")})" },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> "${enPlural(m.groupValues[1], "background task", "background tasks")} running" },
        PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> "${enPlural(m.groupValues[1], "task", "tasks")} running" },
        PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> enPlural(m.groupValues[1], "artifact", "artifacts") },
        PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> enPlural(m.groupValues[1], "tool call", "tool calls") },
        PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${enPlural(m.groupValues[1], "step", "steps")} · ${m.groupValues[2]}" },
        PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> enPlural(m.groupValues[1], "step", "steps") },
        PatternRule(Regex("""^(\d+)\s*步$""")) { m -> enPlural(m.groupValues[1], "step", "steps") },
        PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> enPlural(m.groupValues[1], "turn", "turns") },
        PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> enPlural(m.groupValues[1], "sample", "samples") },
        PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> enPlural(m.groupValues[1], "model", "models") },
        PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "Peak ${m.groupValues[1]}" },
        PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> enPlural(m.groupValues[1], "active day", "active days") },
        PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> enPlural(m.groupValues[1], "chat", "chats") },
        PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> enPlural(m.groupValues[1], "param", "params") },
        PatternRule(Regex("""^(\d+)\s*处$""")) { m -> enPlural(m.groupValues[1], "match", "matches") },
        PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} active" },
        PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "${m.groupValues[1]} attention" },

        // 前缀与后缀
        PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "#${m.groupValues[1].trim()} Board" },
        PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · Uploading" },
        PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "${m.groupValues[1].trim()} Usage Details" },
        PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "${m.groupValues[1].trim()} Pace Analysis" },
        PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (Branch)" },
        PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "Live · ${enPlural(m.groupValues[1], "message", "messages")}" },
        PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[${enPlural(m.groupValues[1], "image", "images")} included]" },
        PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "retried ${enPlural(m.groupValues[1], "time", "times")}" },
        PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(retried ${enPlural(m.groupValues[1], "time", "times")})" },
        PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "Attempt ${m.groupValues[1]}/${m.groupValues[2]}" },
        PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "Chapter ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "Part ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "Step ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "Turn ${m.groupValues[1]}" },
        PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "Running step ${m.groupValues[1]}..." },
        PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "Running background tasks (${m.groupValues[1]})..." },
        PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "Executing: ${m.groupValues[1]}" },
        PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "This Session (${m.groupValues[1]})" },
        PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "Other Sessions (${m.groupValues[1]})" },
        PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${enPlural(m.groupValues[1], "line", "lines")})" },
        PatternRule(Regex("""^(\d+) 行$""")) { m -> enPlural(m.groupValues[1], "line", "lines") },
        // 配额消耗节奏分析
        PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "Used ${m.groupValues[1]}, at or below the ${m.groupValues[2]} even-pace baseline (${m.groupValues[3]}). Healthy remaining headroom."
        },
        PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "Used ${m.groupValues[1]}, faster than the ${m.groupValues[2]} even-pace baseline (${m.groupValues[3]}). May run out before reset at current pace."
        },
        PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "${m.groupValues[1]} Even-Pace Remaining" },
        PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "${m.groupValues[1]} Even-Pace Used Baseline" },
        PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "Viewing snapshot v${m.groupValues[1]}" }
        )
    }

    private val patternRulesJa: List<PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} ステップ" },
        PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> "${m.groupValues[1]} 失敗" },
        PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> "${m.groupValues[1]} スキップ" },
        // 时间相对描述
        PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "${m.groupValues[1]}秒前" },
        PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "${m.groupValues[1]}分前" },
        PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "${m.groupValues[1]}時間前" },
        PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "${m.groupValues[1]}日前" },

        // 数量与实体
        PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${m.groupValues[1]} 件のファイルを送信準備完了 · 送信先を選択" },
        PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> "${m.groupValues[1]} ファイル" },
        PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> "${m.groupValues[1]} ワークスペース" },
        PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> "${m.groupValues[1]} 件のサブエージェント稼働中" },
        PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> "${m.groupValues[1]} サブエージェント" },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${m.groupValues[1]} 件のバックグラウンドタスク実行中 (常駐 ${m.groupValues[2]} 件)" },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> "${m.groupValues[1]} 件のバックグラウンドタスク実行中" },
        PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> "${m.groupValues[1]} 件のタスクを実行中" },
        PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> "${m.groupValues[1]} 件のアーティファクト" },
        PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> "ツール呼び出し ${m.groupValues[1]} 回" },
        PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${m.groupValues[1]} ステップ · ${m.groupValues[2]}" },
        PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> "${m.groupValues[1]} ステップ" },
        PatternRule(Regex("""^(\d+)\s*步$""")) { m -> "${m.groupValues[1]} ステップ" },
        PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> "${m.groupValues[1]} ターン" },
        PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> "${m.groupValues[1]} サンプル" },
        PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> "${m.groupValues[1]} モデル" },
        PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "ピーク ${m.groupValues[1]}" },
        PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> "${m.groupValues[1]} アクティブ日" },
        PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> "${m.groupValues[1]} 会話" },
        PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> "${m.groupValues[1]} パラメータ" },
        PatternRule(Regex("""^(\d+)\s*处$""")) { m -> "${m.groupValues[1]} 件一致" },
        PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} アクティブ" },
        PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "${m.groupValues[1]} 要確認" },

        // 前缀与后缀
        PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "#${m.groupValues[1].trim()} ボード" },
        PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · アップロード中" },
        PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "${m.groupValues[1].trim()} 使用量詳細" },
        PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "${m.groupValues[1].trim()} 消費ペース分析" },
        PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (ブランチ)" },
        PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "Live · 全 ${m.groupValues[1]} 件のメッセージ" },
        PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[画像 ${m.groupValues[1]} 枚を含む]" },
        PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "${m.groupValues[1]} 回再試行" },
        PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(${m.groupValues[1]} 回再試行)" },
        PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "試行 ${m.groupValues[1]}/${m.groupValues[2]}" },
        PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "第 ${m.groupValues[1]} 章" },
        PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "パート ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "ステップ ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "ターン ${m.groupValues[1]}" },
        PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "ステップ ${m.groupValues[1]} を実行中..." },
        PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "バックグラウンドタスクを実行中 (${m.groupValues[1]})..." },
        PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "実行中: ${m.groupValues[1]}" },
        PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "この会話のタスク (${m.groupValues[1]})" },
        PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "他の会話のタスク (${m.groupValues[1]})" },
        PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${m.groupValues[1]} 行)" },
        PatternRule(Regex("""^(\d+) 行$""")) { m -> "${m.groupValues[1]} 行" },
        // 配额消耗节奏分析
        PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "現在の消費は ${m.groupValues[1]} で、${m.groupValues[2]}の均等基準ライン (${m.groupValues[3]}) 以下です。残枠に十分な余裕があります。"
        },
        PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "現在の消費は ${m.groupValues[1]} で、${m.groupValues[2]}の均等基準ライン (${m.groupValues[3]}) より速いペースです。このままではリセット前に枠を使い切る可能性があります。"
        },
        PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "${m.groupValues[1]}均等残枠の目安" },
        PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "${m.groupValues[1]}均等消費の基準" },
        PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "スナップショット v${m.groupValues[1]} を表示中" }
        )
    }

    private val patternRulesZhHant: List<PatternRule> by lazy {
        listOf(
        // 步驟清單進度膠囊
        PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} 步" },
        PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> "${m.groupValues[1]} 失敗" },
        PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> "${m.groupValues[1]} 略過" },
        // 時間相對描述
        PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "${m.groupValues[1]} 秒前" },
        PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "${m.groupValues[1]} 分鐘前" },
        PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "${m.groupValues[1]} 小時前" },
        PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "${m.groupValues[1]} 天前" },

        // 數量與實體
        PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${m.groupValues[1]} 個檔案待投遞 · 選擇去向" },
        PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> "${m.groupValues[1]} 個檔案" },
        PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> "${m.groupValues[1]} 個工作區" },
        PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> "${m.groupValues[1]} 個子代理執行中" },
        PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> "${m.groupValues[1]} 個子代理" },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${m.groupValues[1]} 個背景任務執行中（${m.groupValues[2]} 個常駐）" },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> "${m.groupValues[1]} 個背景任務執行中" },
        PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> "${m.groupValues[1]} 個任務正在執行" },
        PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> "${m.groupValues[1]} 個產物" },
        PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> "${m.groupValues[1]} 次工具呼叫" },
        PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${m.groupValues[1]} 步驟 · ${m.groupValues[2]}" },
        PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> "${m.groupValues[1]} 步驟" },
        PatternRule(Regex("""^(\d+)\s*步$""")) { m -> "${m.groupValues[1]} 步" },
        PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> "${m.groupValues[1]} 輪" },
        PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> "${m.groupValues[1]} 輪取樣" },
        PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> "${m.groupValues[1]} 款模型" },
        PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "峰值 ${m.groupValues[1]}" },
        PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> "${m.groupValues[1]} 活躍日" },
        PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> "${m.groupValues[1]} 對話" },
        PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> "${m.groupValues[1]} 參數" },
        PatternRule(Regex("""^(\d+)\s*处$""")) { m -> "${m.groupValues[1]} 處" },
        PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} 活躍" },
        PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "${m.groupValues[1]} 待關注" },

        // 前綴與後綴
        PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "#${m.groupValues[1].trim()} 看板" },
        PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · 上傳中" },
        PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "${m.groupValues[1].trim()} 用量明細" },
        PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "${m.groupValues[1].trim()} 消耗節奏分析" },
        PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (分支)" },
        PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "Live · 共 ${m.groupValues[1]} 則訊息" },
        PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[包含 ${m.groupValues[1]} 張圖片]" },
        PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "已重試 ${m.groupValues[1]} 次" },
        PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(已重試 ${m.groupValues[1]} 次)" },
        PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "嘗試 ${m.groupValues[1]}/${m.groupValues[2]}" },
        PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "第 ${m.groupValues[1]} 章節" },
        PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "第 ${m.groupValues[1]} 段" },
        PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "第 ${m.groupValues[1]} 步" },
        PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "第 ${m.groupValues[1]} 輪" },
        PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "正在執行第 ${m.groupValues[1]} 步..." },
        PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "正在執行背景任務 (${m.groupValues[1]})..." },
        PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "正在執行: ${m.groupValues[1]}" },
        PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "目前對話任務 (${m.groupValues[1]})" },
        PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "其他對話任務 (${m.groupValues[1]})" },
        PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${m.groupValues[1]} 行)" },
        PatternRule(Regex("""^(\d+) 行$""")) { m -> "${m.groupValues[1]} 行" },
        // 額度消耗節奏分析
        PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            val win = m.groupValues[2].replace("小时", "小時")
            "目前額度已消耗 ${m.groupValues[1]}，低於或符合 ${win}時間勻速基準線 (${m.groupValues[3]})。剩餘額度充足，無需擔心耗盡。"
        },
        PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            val win = m.groupValues[2].replace("小时", "小時")
            "目前額度已消耗 ${m.groupValues[1]}，快於 ${win}時間勻速基準線 (${m.groupValues[3]})。若維持此速率可能在週期結束前提前耗盡。"
        },
        PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "${m.groupValues[1].replace("小时", "小時")}勻速應剩 (游標位)" },
        PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "${m.groupValues[1].replace("小时", "小時")}勻速應耗基準" },
        PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "正在檢視歷史快照 v${m.groupValues[1]}" }
        )
    }

    private val patternRulesTr: List<PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} adım" },
        PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> "${m.groupValues[1]} başarısız" },
        PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> "${m.groupValues[1]} atlandı" },
        // 时间相对描述
        PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "${m.groupValues[1]} sn önce" },
        PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "${m.groupValues[1]} dk önce" },
        PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "${m.groupValues[1]} sa önce" },
        PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "${m.groupValues[1]} gün önce" },

        // 数量与实体
        PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${m.groupValues[1]} dosya hazır · Hedef seçin" },
        PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> "${m.groupValues[1]} dosya" },
        PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> "${m.groupValues[1]} çalışma alanı" },
        PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> "${m.groupValues[1]} Subagent çalışıyor" },
        PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> "${m.groupValues[1]} Subagent" },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${m.groupValues[1]} arka plan görevi çalışıyor (${m.groupValues[2]} kalıcı)" },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> "${m.groupValues[1]} arka plan görevi çalışıyor" },
        PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> "${m.groupValues[1]} görev çalışıyor" },
        PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> "${m.groupValues[1]} çıktı" },
        PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> "${m.groupValues[1]} araç çağrısı" },
        PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${m.groupValues[1]} adım · ${m.groupValues[2]}" },
        PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> "${m.groupValues[1]} adım" },
        PatternRule(Regex("""^(\d+)\s*步$""")) { m -> "${m.groupValues[1]} adım" },
        PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> "${m.groupValues[1]} tur" },
        PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> "${m.groupValues[1]} örnek" },
        PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> "${m.groupValues[1]} model" },
        PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "Tepe ${m.groupValues[1]}" },
        PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> "${m.groupValues[1]} etkin gün" },
        PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> "${m.groupValues[1]} sohbet" },
        PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> "${m.groupValues[1]} parametre" },
        PatternRule(Regex("""^(\d+)\s*处$""")) { m -> "${m.groupValues[1]} eşleşme" },
        PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} etkin" },
        PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "${m.groupValues[1]} dikkat" },

        // 前缀与后缀
        PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "#${m.groupValues[1].trim()} Panosu" },
        PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · Yükleniyor" },
        PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "${m.groupValues[1].trim()} Kullanım Ayrıntıları" },
        PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "${m.groupValues[1].trim()} Tüketim Hızı Analizi" },
        PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (Branch)" },
        PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "Canlı · ${m.groupValues[1]} mesaj" },
        PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[${m.groupValues[1]} görsel içeriyor]" },
        PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "${m.groupValues[1]} kez yeniden denendi" },
        PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(${m.groupValues[1]} kez yeniden denendi)" },
        PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "Deneme ${m.groupValues[1]}/${m.groupValues[2]}" },
        PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "Bölüm ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "Kısım ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "Adım ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "Tur ${m.groupValues[1]}" },
        PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "${m.groupValues[1]}. adım çalıştırılıyor..." },
        PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "Arka plan görevleri çalıştırılıyor (${m.groupValues[1]})..." },
        PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "Çalıştırılıyor: ${m.groupValues[1]}" },
        PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "Bu Sohbet (${m.groupValues[1]})" },
        PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "Diğer Sohbetler (${m.groupValues[1]})" },
        PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${m.groupValues[1]} satır)" },
        PatternRule(Regex("""^(\d+) 行$""")) { m -> "${m.groupValues[1]} satır" },
        // 配额消耗节奏分析
        PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "Tüketim ${m.groupValues[1]}; ${m.groupValues[2]} eşit tempo referansının (${m.groupValues[3]}) altında veya uyumlu. Kalan kota oldukça rahat."
        },
        PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "Tüketim ${m.groupValues[1]}; ${m.groupValues[2]} eşit tempo referansından (${m.groupValues[3]}) hızlı. Bu hızla giderse sıfırlanmadan önce bitebilir."
        },
        PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "${m.groupValues[1]} Eşit Tempo Kalanı" },
        PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "${m.groupValues[1]} Eşit Tempo Referansı" },
        PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "Anlık görüntü v${m.groupValues[1]} görüntüleniyor" }
        )
    }

    private val patternRulesVi: List<PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} bước" },
        PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> "${m.groupValues[1]} thất bại" },
        PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> "${m.groupValues[1]} bỏ qua" },
        // 时间相对描述
        PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "${m.groupValues[1]} giây trước" },
        PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "${m.groupValues[1]} phút trước" },
        PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "${m.groupValues[1]} giờ trước" },
        PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "${m.groupValues[1]} ngày trước" },

        // 数量与实体
        PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${m.groupValues[1]} tệp sẵn sàng · Chọn đích gửi" },
        PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> "${m.groupValues[1]} tệp" },
        PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> "${m.groupValues[1]} Workspace" },
        PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> "${m.groupValues[1]} Subagent đang chạy" },
        PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> "${m.groupValues[1]} Subagent" },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${m.groupValues[1]} tác vụ nền đang chạy (${m.groupValues[2]} thường trú)" },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> "${m.groupValues[1]} tác vụ nền đang chạy" },
        PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> "${m.groupValues[1]} tác vụ đang chạy" },
        PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> "${m.groupValues[1]} Artifact" },
        PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> "${m.groupValues[1]} lệnh gọi công cụ" },
        PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${m.groupValues[1]} bước · ${m.groupValues[2]}" },
        PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> "${m.groupValues[1]} bước" },
        PatternRule(Regex("""^(\d+)\s*步$""")) { m -> "${m.groupValues[1]} bước" },
        PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> "${m.groupValues[1]} lượt" },
        PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> "${m.groupValues[1]} mẫu" },
        PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> "${m.groupValues[1]} mô hình" },
        PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "Đỉnh ${m.groupValues[1]}" },
        PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> "${m.groupValues[1]} ngày hoạt động" },
        PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> "${m.groupValues[1]} cuộc trò chuyện" },
        PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> "${m.groupValues[1]} tham số" },
        PatternRule(Regex("""^(\d+)\s*处$""")) { m -> "${m.groupValues[1]} kết quả" },
        PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} hoạt động" },
        PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "${m.groupValues[1]} cần chú ý" },

        // 前缀与后缀
        PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "Bảng #${m.groupValues[1].trim()}" },
        PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · Đang tải lên" },
        PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "Chi tiết sử dụng ${m.groupValues[1].trim()}" },
        PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "Phân tích nhịp tiêu thụ ${m.groupValues[1].trim()}" },
        PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (Nhánh)" },
        PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "Trực tiếp · ${m.groupValues[1]} tin nhắn" },
        PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[Kèm ${m.groupValues[1]} hình ảnh]" },
        PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "đã thử lại ${m.groupValues[1]} lần" },
        PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(đã thử lại ${m.groupValues[1]} lần)" },
        PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "Lần thử ${m.groupValues[1]}/${m.groupValues[2]}" },
        PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "Chương ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "Phần ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "Bước ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "Lượt ${m.groupValues[1]}" },
        PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "Đang chạy bước ${m.groupValues[1]}..." },
        PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "Đang chạy tác vụ nền (${m.groupValues[1]})..." },
        PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "Đang thực thi: ${m.groupValues[1]}" },
        PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "Phiên hiện tại (${m.groupValues[1]})" },
        PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "Các phiên khác (${m.groupValues[1]})" },
        PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${m.groupValues[1]} dòng)" },
        PatternRule(Regex("""^(\d+) 行$""")) { m -> "${m.groupValues[1]} dòng" },
        // 配额消耗节奏分析
        PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "Đã dùng ${m.groupValues[1]}, bằng hoặc thấp hơn mức đều chuẩn ${m.groupValues[2]} (${m.groupValues[3]}). Hạn mức còn lại rất dồi dào."
        },
        PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "Đã dùng ${m.groupValues[1]}, nhanh hơn mức đều chuẩn ${m.groupValues[2]} (${m.groupValues[3]}). Với tốc độ này có thể hết trước khi đặt lại."
        },
        PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "Mức còn lại chuẩn ${m.groupValues[1]}" },
        PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "Mức đã dùng chuẩn ${m.groupValues[1]}" },
        PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "Đang xem bản chụp v${m.groupValues[1]}" }
        )
    }

    private val patternRulesKo: List<PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]}단계" },
        PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> "${m.groupValues[1]} 실패" },
        PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> "${m.groupValues[1]} 건너뜀" },
        // 时间相对描述
        PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "${m.groupValues[1]}초 전" },
        PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "${m.groupValues[1]}분 전" },
        PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "${m.groupValues[1]}시간 전" },
        PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "${m.groupValues[1]}일 전" },

        // 数量与实体
        PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "파일 ${m.groupValues[1]}개 전달 준비 · 대상 선택" },
        PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> "파일 ${m.groupValues[1]}개" },
        PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> "워크스페이스 ${m.groupValues[1]}개" },
        PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> "서브에이전트 ${m.groupValues[1]}개 실행 중" },
        PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> "서브에이전트 ${m.groupValues[1]}개" },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "백그라운드 작업 ${m.groupValues[1]}개 실행 중 (상시 ${m.groupValues[2]}개)" },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> "백그라운드 작업 ${m.groupValues[1]}개 실행 중" },
        PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> "작업 ${m.groupValues[1]}개 실행 중" },
        PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> "산출물 ${m.groupValues[1]}개" },
        PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> "도구 호출 ${m.groupValues[1]}회" },
        PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${m.groupValues[1]}단계 · ${m.groupValues[2]}" },
        PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> "${m.groupValues[1]}단계" },
        PatternRule(Regex("""^(\d+)\s*步$""")) { m -> "${m.groupValues[1]}단계" },
        PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> "${m.groupValues[1]}턴" },
        PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> "샘플 ${m.groupValues[1]}건" },
        PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> "모델 ${m.groupValues[1]}개" },
        PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "최고 ${m.groupValues[1]}" },
        PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> "활성 ${m.groupValues[1]}일" },
        PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> "대화 ${m.groupValues[1]}개" },
        PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> "매개변수 ${m.groupValues[1]}개" },
        PatternRule(Regex("""^(\d+)\s*处$""")) { m -> "${m.groupValues[1]}건 일치" },
        PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} 활성" },
        PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "주의 ${m.groupValues[1]}건" },

        // 前缀与后缀
        PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "#${m.groupValues[1].trim()} 보드" },
        PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · 업로드 중" },
        PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "${m.groupValues[1].trim()} 사용량 상세" },
        PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "${m.groupValues[1].trim()} 소진 속도 분석" },
        PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (브랜치)" },
        PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "라이브 · 메시지 ${m.groupValues[1]}개" },
        PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[이미지 ${m.groupValues[1]}장 포함]" },
        PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "${m.groupValues[1]}회 재시도" },
        PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(${m.groupValues[1]}회 재시도)" },
        PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "시도 ${m.groupValues[1]}/${m.groupValues[2]}" },
        PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "제${m.groupValues[1]}장" },
        PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "파트 ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "${m.groupValues[1]}단계" },
        PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "${m.groupValues[1]}턴" },
        PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "${m.groupValues[1]}단계 실행 중..." },
        PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "백그라운드 작업 실행 중 (${m.groupValues[1]})..." },
        PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "실행 중: ${m.groupValues[1]}" },
        PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "현재 세션 (${m.groupValues[1]})" },
        PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "다른 세션 (${m.groupValues[1]})" },
        PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${m.groupValues[1]}줄)" },
        PatternRule(Regex("""^(\d+) 行$""")) { m -> "${m.groupValues[1]}줄" },
        // 配额消耗节奏分析
        PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "현재 ${m.groupValues[1]} 사용 중이며, ${m.groupValues[2]} 균등 기준선(${m.groupValues[3]}) 이하예요. 잔여 할당량이 충분해요."
        },
        PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "현재 ${m.groupValues[1]} 사용 중이며, ${m.groupValues[2]} 균등 기준선(${m.groupValues[3]})보다 빨라요. 이 속도가 유지되면 초기화 전에 소진될 수 있어요."
        },
        PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "${m.groupValues[1]} 균등 잔여 기준" },
        PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "${m.groupValues[1]} 균등 사용 기준" },
        PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "스냅샷 v${m.groupValues[1]} 보기 중" }
        )
    }

    private fun ptPlural(n: String, singular: String, plural: String): String =
        if (n == "1") "$n $singular" else "$n $plural"

    private val patternRulesPtBR: List<PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} etapas" },
        PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> "${m.groupValues[1]} falharam" },
        PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> "${m.groupValues[1]} ignoradas" },
        // 时间相对描述
        PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "há ${m.groupValues[1]}s" },
        PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "há ${m.groupValues[1]} min" },
        PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "há ${m.groupValues[1]}h" },
        PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "há ${m.groupValues[1]}d" },

        // 数量与实体
        PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${ptPlural(m.groupValues[1], "arquivo pronto", "arquivos prontos")} · Escolha o destino" },
        PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> ptPlural(m.groupValues[1], "arquivo", "arquivos") },
        PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> ptPlural(m.groupValues[1], "workspace", "workspaces") },
        PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> "${ptPlural(m.groupValues[1], "subagente", "subagentes")} em execução" },
        PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> ptPlural(m.groupValues[1], "subagente", "subagentes") },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${ptPlural(m.groupValues[1], "tarefa em segundo plano", "tarefas em segundo plano")} (${ptPlural(m.groupValues[2], "daemon", "daemons")})" },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> "${ptPlural(m.groupValues[1], "tarefa em segundo plano", "tarefas em segundo plano")} em execução" },
        PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> "${ptPlural(m.groupValues[1], "tarefa", "tarefas")} em execução" },
        PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> ptPlural(m.groupValues[1], "artefato", "artefatos") },
        PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> ptPlural(m.groupValues[1], "chamada de ferramenta", "chamadas de ferramenta") },
        PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${ptPlural(m.groupValues[1], "etapa", "etapas")} · ${m.groupValues[2]}" },
        PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> ptPlural(m.groupValues[1], "etapa", "etapas") },
        PatternRule(Regex("""^(\d+)\s*步$""")) { m -> ptPlural(m.groupValues[1], "etapa", "etapas") },
        PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> ptPlural(m.groupValues[1], "turno", "turnos") },
        PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> ptPlural(m.groupValues[1], "amostra", "amostras") },
        PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> ptPlural(m.groupValues[1], "modelo", "modelos") },
        PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "Pico ${m.groupValues[1]}" },
        PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> ptPlural(m.groupValues[1], "dia ativo", "dias ativos") },
        PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> ptPlural(m.groupValues[1], "conversa", "conversas") },
        PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> ptPlural(m.groupValues[1], "parâmetro", "parâmetros") },
        PatternRule(Regex("""^(\d+)\s*处$""")) { m -> ptPlural(m.groupValues[1], "correspondência", "correspondências") },
        PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} ativos" },
        PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "${m.groupValues[1]} atenção" },

        // 前缀与后缀
        PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "Quadro #${m.groupValues[1].trim()}" },
        PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · Enviando" },
        PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "Detalhes de Uso · ${m.groupValues[1].trim()}" },
        PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "Análise de Ritmo · ${m.groupValues[1].trim()}" },
        PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (Branch)" },
        PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "Ao vivo · ${ptPlural(m.groupValues[1], "mensagem", "mensagens")}" },
        PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[${ptPlural(m.groupValues[1], "imagem incluída", "imagens incluídas")}]" },
        PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "tentado novamente ${ptPlural(m.groupValues[1], "vez", "vezes")}" },
        PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(tentado novamente ${ptPlural(m.groupValues[1], "vez", "vezes")})" },
        PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "Tentativa ${m.groupValues[1]}/${m.groupValues[2]}" },
        PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "Capítulo ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "Parte ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "Etapa ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "Turno ${m.groupValues[1]}" },
        PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "Executando etapa ${m.groupValues[1]}..." },
        PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "Executando tarefas em segundo plano (${m.groupValues[1]})..." },
        PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "Executando: ${m.groupValues[1]}" },
        PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "Esta Sessão (${m.groupValues[1]})" },
        PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "Outras Sessões (${m.groupValues[1]})" },
        PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${ptPlural(m.groupValues[1], "linha", "linhas")})" },
        PatternRule(Regex("""^(\d+) 行$""")) { m -> ptPlural(m.groupValues[1], "linha", "linhas") },
        // 配额消耗节奏分析
        PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "Usado ${m.groupValues[1]}, no ritmo ou abaixo da linha base de ${m.groupValues[2]} (${m.groupValues[3]}). Folga restante confortável."
        },
        PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "Usado ${m.groupValues[1]}, mais rápido que a linha base de ${m.groupValues[2]} (${m.groupValues[3]}). Pode acabar antes da renovação nesse ritmo."
        },
        PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "Restante Esperado (${m.groupValues[1]})" },
        PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "Linha Base de Uso (${m.groupValues[1]})" },
        PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "Visualizando snapshot v${m.groupValues[1]}" }
        )
    }

    fun ruPlural(n: Int, one: String, few: String, many: String): String =
        ruPlural(n.toString(), one, few, many)

    fun ruPlural(n: String, one: String, few: String, many: String): String {
        val v = n.toLongOrNull()?.let { kotlin.math.abs(it) } ?: 0L
        val mod100 = v % 100
        val mod10 = v % 10
        val form = when {
            mod10 == 1L && mod100 != 11L -> one
            mod10 in 2L..4L && mod100 !in 12L..14L -> few
            else -> many
        }
        return "$n $form"
    }

    private val patternRulesRu: List<PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} шаг." },
        PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> "${m.groupValues[1]} с ошибкой" },
        PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> "${m.groupValues[1]} пропущено" },
        // 时间相对描述
        PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "${m.groupValues[1]} с назад" },
        PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "${m.groupValues[1]} мин назад" },
        PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "${m.groupValues[1]} ч назад" },
        PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "${m.groupValues[1]} д назад" },

        // 数量与实体
        PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${ruPlural(m.groupValues[1], "файл готов", "файла готовы", "файлов готовы")} · Выберите цель" },
        PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> ruPlural(m.groupValues[1], "файл", "файла", "файлов") },
        PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> ruPlural(m.groupValues[1], "рабочая область", "рабочие области", "рабочих областей") },
        PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> "${ruPlural(m.groupValues[1], "субагент", "субагента", "субагентов")} в работе" },
        PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> ruPlural(m.groupValues[1], "субагент", "субагента", "субагентов") },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${ruPlural(m.groupValues[1], "фоновая задача", "фоновые задачи", "фоновых задач")} (${ruPlural(m.groupValues[2], "демон", "демона", "демонов")})" },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> "${ruPlural(m.groupValues[1], "фоновая задача", "фоновые задачи", "фоновых задач")} в работе" },
        PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> "${ruPlural(m.groupValues[1], "задача", "задачи", "задач")} в работе" },
        PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> ruPlural(m.groupValues[1], "артефакт", "артефакта", "артефактов") },
        PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> ruPlural(m.groupValues[1], "вызов инструмента", "вызова инструментов", "вызовов инструментов") },
        PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${ruPlural(m.groupValues[1], "шаг", "шага", "шагов")} · ${m.groupValues[2]}" },
        PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> ruPlural(m.groupValues[1], "шаг", "шага", "шагов") },
        PatternRule(Regex("""^(\d+)\s*步$""")) { m -> ruPlural(m.groupValues[1], "шаг", "шага", "шагов") },
        PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> ruPlural(m.groupValues[1], "раунд", "раунда", "раундов") },
        PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> ruPlural(m.groupValues[1], "замер", "замера", "замеров") },
        PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> ruPlural(m.groupValues[1], "модель", "модели", "моделей") },
        PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "Пик ${m.groupValues[1]}" },
        PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> ruPlural(m.groupValues[1], "активный день", "активных дня", "активных дней") },
        PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> ruPlural(m.groupValues[1], "чат", "чата", "чатов") },
        PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> ruPlural(m.groupValues[1], "параметр", "параметра", "параметров") },
        PatternRule(Regex("""^(\d+)\s*处$""")) { m -> ruPlural(m.groupValues[1], "совпадение", "совпадения", "совпадений") },
        PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} актив." },
        PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> ruPlural(m.groupValues[1], "требует внимания", "требуют внимания", "требуют внимания") },

        // 前缀与后缀
        PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "Доска #${m.groupValues[1].trim()}" },
        PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · Загрузка" },
        PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "${m.groupValues[1].trim()} · Расход" },
        PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "${m.groupValues[1].trim()} · Анализ темпа" },
        PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (ветка)" },
        PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "В эфире · ${ruPlural(m.groupValues[1], "сообщение", "сообщения", "сообщений")}" },
        PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[${ruPlural(m.groupValues[1], "изображение", "изображения", "изображений")}]" },
        PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "повторено ${ruPlural(m.groupValues[1], "раз", "раза", "раз")}" },
        PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(повторено ${ruPlural(m.groupValues[1], "раз", "раза", "раз")})" },
        PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "Попытка ${m.groupValues[1]}/${m.groupValues[2]}" },
        PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "Глава ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "Часть ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "Шаг ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "Раунд ${m.groupValues[1]}" },
        PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "Выполнение шага ${m.groupValues[1]}..." },
        PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "Выполнение фоновых задач (${m.groupValues[1]})..." },
        PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "Выполнение: ${m.groupValues[1]}" },
        PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "Текущий чат (${m.groupValues[1]})" },
        PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "Другие чаты (${m.groupValues[1]})" },
        PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${ruPlural(m.groupValues[1], "строка", "строки", "строк")})" },
        PatternRule(Regex("""^(\d+) 行$""")) { m -> ruPlural(m.groupValues[1], "строка", "строки", "строк") },
        // 配额消耗节奏分析
        PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "Израсходовано ${m.groupValues[1]} — в пределах или ниже равномерного темпа за ${m.groupValues[2]} (${m.groupValues[3]}). Запас квоты комфортный."
        },
        PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "Израсходовано ${m.groupValues[1]} — быстрее равномерного темпа за ${m.groupValues[2]} (${m.groupValues[3]}). При таком темпе квота может закончиться до сброса."
        },
        PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "Ожидаемый остаток (${m.groupValues[1]})" },
        PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "Базовый темп (${m.groupValues[1]})" },
        PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "Просмотр снимка v${m.groupValues[1]}" }
        )
    }

    fun esPlural(n: Int, singular: String, plural: String): String =
        esPlural(n.toString(), singular, plural)

    fun esPlural(n: String, singular: String, plural: String): String =
        if (n == "1") "$n $singular" else "$n $plural"

    private val patternRulesEs: List<PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} pasos" },
        PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> esPlural(m.groupValues[1], "fallido", "fallidos") },
        PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> esPlural(m.groupValues[1], "omitido", "omitidos") },
        // 时间相对描述
        PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "hace ${m.groupValues[1]}s" },
        PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "hace ${m.groupValues[1]} min" },
        PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "hace ${m.groupValues[1]}h" },
        PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "hace ${m.groupValues[1]}d" },

        // 数量与实体
        PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${esPlural(m.groupValues[1], "archivo listo", "archivos listos")} · Elige destino" },
        PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> esPlural(m.groupValues[1], "archivo", "archivos") },
        PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> esPlural(m.groupValues[1], "espacio de trabajo", "espacios de trabajo") },
        PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> "${esPlural(m.groupValues[1], "subagente", "subagentes")} en ejecución" },
        PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> esPlural(m.groupValues[1], "subagente", "subagentes") },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${esPlural(m.groupValues[1], "tarea en segundo plano", "tareas en segundo plano")} (${esPlural(m.groupValues[2], "daemon", "daemons")})" },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> "${esPlural(m.groupValues[1], "tarea en segundo plano", "tareas en segundo plano")} en ejecución" },
        PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> "${esPlural(m.groupValues[1], "tarea", "tareas")} en ejecución" },
        PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> esPlural(m.groupValues[1], "artefacto", "artefactos") },
        PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> esPlural(m.groupValues[1], "llamada de herramienta", "llamadas de herramienta") },
        PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${esPlural(m.groupValues[1], "paso", "pasos")} · ${m.groupValues[2]}" },
        PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> esPlural(m.groupValues[1], "paso", "pasos") },
        PatternRule(Regex("""^(\d+)\s*步$""")) { m -> esPlural(m.groupValues[1], "paso", "pasos") },
        PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> esPlural(m.groupValues[1], "turno", "turnos") },
        PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> esPlural(m.groupValues[1], "muestra", "muestras") },
        PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> esPlural(m.groupValues[1], "modelo", "modelos") },
        PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "Pico ${m.groupValues[1]}" },
        PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> esPlural(m.groupValues[1], "día activo", "días activos") },
        PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> esPlural(m.groupValues[1], "chat", "chats") },
        PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> esPlural(m.groupValues[1], "parámetro", "parámetros") },
        PatternRule(Regex("""^(\d+)\s*处$""")) { m -> esPlural(m.groupValues[1], "coincidencia", "coincidencias") },
        PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} activos" },
        PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "${m.groupValues[1]} atención" },

        // 前缀与后缀
        PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "Tablero #${m.groupValues[1].trim()}" },
        PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · Subiendo" },
        PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "Detalles de uso · ${m.groupValues[1].trim()}" },
        PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "Análisis de ritmo · ${m.groupValues[1].trim()}" },
        PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (rama)" },
        PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "En vivo · ${esPlural(m.groupValues[1], "mensaje", "mensajes")}" },
        PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[${esPlural(m.groupValues[1], "imagen incluida", "imágenes incluidas")}]" },
        PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "reintentado ${esPlural(m.groupValues[1], "vez", "veces")}" },
        PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(reintentado ${esPlural(m.groupValues[1], "vez", "veces")})" },
        PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "Intento ${m.groupValues[1]}/${m.groupValues[2]}" },
        PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "Capítulo ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "Parte ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "Paso ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "Turno ${m.groupValues[1]}" },
        PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "Ejecutando paso ${m.groupValues[1]}..." },
        PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "Ejecutando tareas en segundo plano (${m.groupValues[1]})..." },
        PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "Ejecutando: ${m.groupValues[1]}" },
        PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "Esta sesión (${m.groupValues[1]})" },
        PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "Otras sesiones (${m.groupValues[1]})" },
        PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${esPlural(m.groupValues[1], "línea", "líneas")})" },
        PatternRule(Regex("""^(\d+) 行$""")) { m -> esPlural(m.groupValues[1], "línea", "líneas") },
        // 配额消耗节奏分析
        PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "Usado ${m.groupValues[1]}, en línea o por debajo de la base de ${m.groupValues[2]} (${m.groupValues[3]}). Margen restante holgado."
        },
        PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "Usado ${m.groupValues[1]}, más rápido que la base de ${m.groupValues[2]} (${m.groupValues[3]}). Podría agotarse antes del reinicio a este ritmo."
        },
        PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "Restante esperado (${m.groupValues[1]})" },
        PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "Referencia de uso (${m.groupValues[1]})" },
        PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "Viendo instantánea v${m.groupValues[1]}" }
        )
    }

    private fun dePlural(n: String, singular: String, plural: String): String =
        if (n == "1") "$n $singular" else "$n $plural"

    private val patternRulesDe: List<PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} Schr." },
        PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> "${m.groupValues[1]} fehlgeschl." },
        PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> "${m.groupValues[1]} überspr." },
        // 时间相对描述
        PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "vor ${m.groupValues[1]} Sek." },
        PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "vor ${m.groupValues[1]} Min." },
        PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "vor ${m.groupValues[1]} Std." },
        PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "vor ${m.groupValues[1]} T." },

        // 数量与实体
        PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${dePlural(m.groupValues[1], "Datei bereit", "Dateien bereit")} · Ziel wählen" },
        PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> dePlural(m.groupValues[1], "Datei", "Dateien") },
        PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> dePlural(m.groupValues[1], "Workspace", "Workspaces") },
        PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> "${dePlural(m.groupValues[1], "Subagent", "Subagenten")} aktiv" },
        PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> dePlural(m.groupValues[1], "Subagent", "Subagenten") },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${dePlural(m.groupValues[1], "Hintergrund-Task", "Hintergrund-Tasks")} (${dePlural(m.groupValues[2], "Daemon", "Daemons")})" },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> "${dePlural(m.groupValues[1], "Hintergrund-Task", "Hintergrund-Tasks")} aktiv" },
        PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> "${dePlural(m.groupValues[1], "Aufgabe", "Aufgaben")} aktiv" },
        PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> dePlural(m.groupValues[1], "Artefakt", "Artefakte") },
        PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> dePlural(m.groupValues[1], "Tool-Aufruf", "Tool-Aufrufe") },
        PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${dePlural(m.groupValues[1], "Schritt", "Schritte")} · ${m.groupValues[2]}" },
        PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> dePlural(m.groupValues[1], "Schritt", "Schritte") },
        PatternRule(Regex("""^(\d+)\s*步$""")) { m -> dePlural(m.groupValues[1], "Schritt", "Schritte") },
        PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> dePlural(m.groupValues[1], "Runde", "Runden") },
        PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> dePlural(m.groupValues[1], "Messwert", "Messwerte") },
        PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> dePlural(m.groupValues[1], "Modell", "Modelle") },
        PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "Spitze ${m.groupValues[1]}" },
        PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> dePlural(m.groupValues[1], "aktiver Tag", "aktive Tage") },
        PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> dePlural(m.groupValues[1], "Chat", "Chats") },
        PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> dePlural(m.groupValues[1], "Parameter", "Parameter") },
        PatternRule(Regex("""^(\d+)\s*处$""")) { m -> dePlural(m.groupValues[1], "Treffer", "Treffer") },
        PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} aktiv" },
        PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "${m.groupValues[1]} prüfen" },

        // 前缀与后缀
        PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "#${m.groupValues[1].trim()}-Board" },
        PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · Upload" },
        PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "${m.groupValues[1].trim()} · Verbrauch" },
        PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "${m.groupValues[1].trim()} · Tempoanalyse" },
        PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (Branch)" },
        PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "Live · ${dePlural(m.groupValues[1], "Nachricht", "Nachrichten")}" },
        PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[${dePlural(m.groupValues[1], "Bild", "Bilder")} enthalten]" },
        PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "${m.groupValues[1]}× wiederholt" },
        PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(${m.groupValues[1]}× wiederholt)" },
        PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "Versuch ${m.groupValues[1]}/${m.groupValues[2]}" },
        PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "Kapitel ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "Teil ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "Schritt ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "Runde ${m.groupValues[1]}" },
        PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "Schritt ${m.groupValues[1]} wird ausgeführt..." },
        PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "Hintergrund-Tasks laufen (${m.groupValues[1]})..." },
        PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "Ausführung: ${m.groupValues[1]}" },
        PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "Dieser Chat (${m.groupValues[1]})" },
        PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "Andere Chats (${m.groupValues[1]})" },
        PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${dePlural(m.groupValues[1], "Zeile", "Zeilen")})" },
        PatternRule(Regex("""^(\d+) 行$""")) { m -> dePlural(m.groupValues[1], "Zeile", "Zeilen") },
        // 配额消耗节奏分析
        PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "${m.groupValues[1]} verbraucht — im oder unter dem ${m.groupValues[2]}-Sollwert (${m.groupValues[3]}). Ausreichend Restkontingent."
        },
        PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "${m.groupValues[1]} verbraucht — schneller als der ${m.groupValues[2]}-Sollwert (${m.groupValues[3]}). Bei diesem Tempo vor Reset aufgebraucht."
        },
        PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "Soll-Rest (${m.groupValues[1]})" },
        PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "Soll-Verbrauch (${m.groupValues[1]})" },
        PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "Snapshot v${m.groupValues[1]} wird angezeigt" }
        )
    }

    fun frPlural(n: Int, singular: String, plural: String): String =
        frPlural(n.toString(), singular, plural)

    fun frPlural(n: String, singular: String, plural: String): String {
        val v = n.toLongOrNull()?.let { kotlin.math.abs(it) } ?: 2L
        return if (v <= 1L) "$n $singular" else "$n $plural"
    }

    private val patternRulesFr: List<PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} étapes" },
        PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> frPlural(m.groupValues[1], "échec", "échecs") },
        PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> frPlural(m.groupValues[1], "passé", "passés") },
        // 时间相对描述
        PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "il y a ${m.groupValues[1]}s" },
        PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "il y a ${m.groupValues[1]} min" },
        PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "il y a ${m.groupValues[1]}h" },
        PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "il y a ${m.groupValues[1]}j" },

        // 数量与实体
        PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${frPlural(m.groupValues[1], "fichier prêt", "fichiers prêts")} · Choisir la destination" },
        PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> frPlural(m.groupValues[1], "fichier", "fichiers") },
        PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> frPlural(m.groupValues[1], "espace de travail", "espaces de travail") },
        PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> "${frPlural(m.groupValues[1], "sous-agent", "sous-agents")} en cours" },
        PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> frPlural(m.groupValues[1], "sous-agent", "sous-agents") },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${frPlural(m.groupValues[1], "tâche en arrière-plan", "tâches en arrière-plan")} (${frPlural(m.groupValues[2], "daemon", "daemons")})" },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> "${frPlural(m.groupValues[1], "tâche en arrière-plan", "tâches en arrière-plan")} en cours" },
        PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> "${frPlural(m.groupValues[1], "tâche", "tâches")} en cours" },
        PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> frPlural(m.groupValues[1], "artefact", "artefacts") },
        PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> frPlural(m.groupValues[1], "appel d'outil", "appels d'outil") },
        PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${frPlural(m.groupValues[1], "étape", "étapes")} · ${m.groupValues[2]}" },
        PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> frPlural(m.groupValues[1], "étape", "étapes") },
        PatternRule(Regex("""^(\d+)\s*步$""")) { m -> frPlural(m.groupValues[1], "étape", "étapes") },
        PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> frPlural(m.groupValues[1], "tour", "tours") },
        PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> frPlural(m.groupValues[1], "échantillon", "échantillons") },
        PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> frPlural(m.groupValues[1], "modèle", "modèles") },
        PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "Pic ${m.groupValues[1]}" },
        PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> frPlural(m.groupValues[1], "jour actif", "jours actifs") },
        PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> frPlural(m.groupValues[1], "chat", "chats") },
        PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> frPlural(m.groupValues[1], "paramètre", "paramètres") },
        PatternRule(Regex("""^(\d+)\s*处$""")) { m -> frPlural(m.groupValues[1], "résultat", "résultats") },
        PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} actifs" },
        PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "${m.groupValues[1]} à traiter" },

        // 前缀与后缀
        PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "Tableau #${m.groupValues[1].trim()}" },
        PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · Envoi en cours" },
        PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "Détails d'utilisation · ${m.groupValues[1].trim()}" },
        PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "Analyse du rythme · ${m.groupValues[1].trim()}" },
        PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (branche)" },
        PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "En direct · ${frPlural(m.groupValues[1], "message", "messages")}" },
        PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[${frPlural(m.groupValues[1], "image incluse", "images incluses")}]" },
        PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "réessayé ${m.groupValues[1]} fois" },
        PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(réessayé ${m.groupValues[1]} fois)" },
        PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "Tentative ${m.groupValues[1]}/${m.groupValues[2]}" },
        PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "Chapitre ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "Partie ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "Étape ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "Tour ${m.groupValues[1]}" },
        PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "Exécution de l'étape ${m.groupValues[1]}..." },
        PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "Exécution des tâches en arrière-plan (${m.groupValues[1]})..." },
        PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "Exécution : ${m.groupValues[1]}" },
        PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "Cette session (${m.groupValues[1]})" },
        PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "Autres sessions (${m.groupValues[1]})" },
        PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${frPlural(m.groupValues[1], "ligne", "lignes")})" },
        PatternRule(Regex("""^(\d+) 行$""")) { m -> frPlural(m.groupValues[1], "ligne", "lignes") },
        // 配额消耗节奏分析
        PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "Utilisé ${m.groupValues[1]}, dans ou sous la référence de ${m.groupValues[2]} (${m.groupValues[3]}). Marge restante confortable."
        },
        PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "Utilisé ${m.groupValues[1]}, plus rapide que la référence de ${m.groupValues[2]} (${m.groupValues[3]}). Risque d'épuisement avant la réinitialisation à ce rythme."
        },
        PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "Restant attendu (${m.groupValues[1]})" },
        PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "Référence d'usage (${m.groupValues[1]})" },
        PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "Consultation de l'instantané v${m.groupValues[1]}" }
        )
    }

    private val patternRulesId: List<PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} langkah" },
        PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> "${m.groupValues[1]} gagal" },
        PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> "${m.groupValues[1]} dilewati" },
        // 时间相对描述
        PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "${m.groupValues[1]} dtk lalu" },
        PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "${m.groupValues[1]} mnt lalu" },
        PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "${m.groupValues[1]} jam lalu" },
        PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "${m.groupValues[1]} hr lalu" },

        // 数量与实体
        PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${m.groupValues[1]} file siap dikirim · Pilih tujuan" },
        PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> "${m.groupValues[1]} file" },
        PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> "${m.groupValues[1]} Workspace" },
        PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> "${m.groupValues[1]} Subagen berjalan" },
        PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> "${m.groupValues[1]} Subagen" },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${m.groupValues[1]} tugas latar berjalan (${m.groupValues[2]} permanen)" },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> "${m.groupValues[1]} tugas latar berjalan" },
        PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> "${m.groupValues[1]} tugas sedang berjalan" },
        PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> "${m.groupValues[1]} artefak" },
        PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> "${m.groupValues[1]} panggilan alat" },
        PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${m.groupValues[1]} langkah · ${m.groupValues[2]}" },
        PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> "${m.groupValues[1]} langkah" },
        PatternRule(Regex("""^(\d+)\s*步$""")) { m -> "${m.groupValues[1]} langkah" },
        PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> "${m.groupValues[1]} putaran" },
        PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> "${m.groupValues[1]} sampel" },
        PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> "${m.groupValues[1]} model" },
        PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "Puncak ${m.groupValues[1]}" },
        PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> "${m.groupValues[1]} hari aktif" },
        PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> "${m.groupValues[1]} obrolan" },
        PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> "${m.groupValues[1]} parameter" },
        PatternRule(Regex("""^(\d+)\s*处$""")) { m -> "${m.groupValues[1]} kecocokan" },
        PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} aktif" },
        PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "${m.groupValues[1]} perlu perhatian" },

        // 前缀与后缀
        PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "Papan #${m.groupValues[1].trim()}" },
        PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · Mengunggah" },
        PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "Rincian Penggunaan · ${m.groupValues[1].trim()}" },
        PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "Analisis Laju · ${m.groupValues[1].trim()}" },
        PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (cabang)" },
        PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "Live · ${m.groupValues[1]} pesan" },
        PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[Termasuk ${m.groupValues[1]} gambar]" },
        PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "dicoba ulang ${m.groupValues[1]} kali" },
        PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(dicoba ulang ${m.groupValues[1]} kali)" },
        PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "Percobaan ${m.groupValues[1]}/${m.groupValues[2]}" },
        PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "Bab ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "Bagian ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "Langkah ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "Putaran ${m.groupValues[1]}" },
        PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "Menjalankan langkah ${m.groupValues[1]}..." },
        PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "Menjalankan tugas latar (${m.groupValues[1]})..." },
        PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "Menjalankan: ${m.groupValues[1]}" },
        PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "Sesi ini (${m.groupValues[1]})" },
        PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "Sesi lain (${m.groupValues[1]})" },
        PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${m.groupValues[1]} baris)" },
        PatternRule(Regex("""^(\d+) 行$""")) { m -> "${m.groupValues[1]} baris" },
        // 配额消耗节奏分析
        PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "Terpakai ${m.groupValues[1]}, sesuai atau di bawah acuan merata ${m.groupValues[2]} (${m.groupValues[3]}). Sisa kuota masih lega."
        },
        PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "Terpakai ${m.groupValues[1]}, lebih cepat dari acuan merata ${m.groupValues[2]} (${m.groupValues[3]}). Pada laju ini kuota bisa habis sebelum reset."
        },
        PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "Sisa acuan (${m.groupValues[1]})" },
        PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "Acuan penggunaan (${m.groupValues[1]})" },
        PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "Melihat snapshot v${m.groupValues[1]}" }
        )
    }

    private val patternRulesTh: List<PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} ขั้นตอน" },
        PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> "${m.groupValues[1]} ล้มเหลว" },
        PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> "${m.groupValues[1]} ข้ามแล้ว" },
        // 时间相对描述
        PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "${m.groupValues[1]} วินาทีที่แล้ว" },
        PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "${m.groupValues[1]} นาทีที่แล้ว" },
        PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "${m.groupValues[1]} ชม. ที่แล้ว" },
        PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "${m.groupValues[1]} วันที่แล้ว" },

        // 数量与实体
        PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "พร้อมส่ง ${m.groupValues[1]} ไฟล์ · เลือกปลายทาง" },
        PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> "${m.groupValues[1]} ไฟล์" },
        PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> "${m.groupValues[1]} เวิร์กสเปซ" },
        PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> "ซับเอเจนต์ทำงานอยู่ ${m.groupValues[1]} ตัว" },
        PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> "ซับเอเจนต์ ${m.groupValues[1]} ตัว" },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "งานเบื้องหลังกำลังทำงาน ${m.groupValues[1]} งาน (ทำงานต่อเนื่อง ${m.groupValues[2]} งาน)" },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> "งานเบื้องหลังกำลังทำงาน ${m.groupValues[1]} งาน" },
        PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> "กำลังทำงาน ${m.groupValues[1]} รายการ" },
        PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> "${m.groupValues[1]} อาร์ติแฟกต์" },
        PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> "เรียกเครื่องมือ ${m.groupValues[1]} ครั้ง" },
        PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${m.groupValues[1]} ขั้นตอน · ${m.groupValues[2]}" },
        PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> "${m.groupValues[1]} ขั้นตอน" },
        PatternRule(Regex("""^(\d+)\s*步$""")) { m -> "${m.groupValues[1]} ขั้นตอน" },
        PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> "${m.groupValues[1]} รอบ" },
        PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> "${m.groupValues[1]} ตัวอย่าง" },
        PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> "${m.groupValues[1]} โมเดล" },
        PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "สูงสุด ${m.groupValues[1]}" },
        PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> "ใช้งาน ${m.groupValues[1]} วัน" },
        PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> "${m.groupValues[1]} แชท" },
        PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> "${m.groupValues[1]} พารามิเตอร์" },
        PatternRule(Regex("""^(\d+)\s*处$""")) { m -> "ตรงกัน ${m.groupValues[1]} จุด" },
        PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "ใช้งาน ${m.groupValues[1]}/${m.groupValues[2]}" },
        PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "ต้องดูแล ${m.groupValues[1]}" },

        // 前缀与后缀
        PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "บอร์ด #${m.groupValues[1].trim()}" },
        PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · กำลังอัปโหลด" },
        PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "รายละเอียดการใช้งาน · ${m.groupValues[1].trim()}" },
        PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "วิเคราะห์อัตราการใช้ · ${m.groupValues[1].trim()}" },
        PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (แบรนช์)" },
        PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "สด · ${m.groupValues[1]} ข้อความ" },
        PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[มีรูปภาพ ${m.groupValues[1]} รูป]" },
        PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "ลองใหม่ ${m.groupValues[1]} ครั้ง" },
        PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(ลองใหม่ ${m.groupValues[1]} ครั้ง)" },
        PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "ครั้งที่ ${m.groupValues[1]}/${m.groupValues[2]}" },
        PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "บทที่ ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "ส่วนที่ ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "ขั้นตอนที่ ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "รอบที่ ${m.groupValues[1]}" },
        PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "กำลังรันขั้นตอนที่ ${m.groupValues[1]}..." },
        PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "กำลังรันงานเบื้องหลัง (${m.groupValues[1]})..." },
        PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "กำลังรัน: ${m.groupValues[1]}" },
        PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "เซสชันนี้ (${m.groupValues[1]})" },
        PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "เซสชันอื่น (${m.groupValues[1]})" },
        PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${m.groupValues[1]} บรรทัด)" },
        PatternRule(Regex("""^(\d+) 行$""")) { m -> "${m.groupValues[1]} บรรทัด" },
        // 配额消耗节奏分析
        PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "ใช้ไปแล้ว ${m.groupValues[1]} อยู่ในหรือต่ำกว่าเกณฑ์เฉลี่ย ${m.groupValues[2]} (${m.groupValues[3]}) โควตาคงเหลือเพียงพอ"
        },
        PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "ใช้ไปแล้ว ${m.groupValues[1]} เร็วกว่าเกณฑ์เฉลี่ย ${m.groupValues[2]} (${m.groupValues[3]}) หากใช้ในอัตรานี้อาจหมดก่อนรีเซ็ต"
        },
        PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "คงเหลือตามเกณฑ์ (${m.groupValues[1]})" },
        PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "เกณฑ์การใช้เฉลี่ย (${m.groupValues[1]})" },
        PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "กำลังดูสแนปช็อต v${m.groupValues[1]}" }
        )
    }

    fun itPlural(n: Int, singular: String, plural: String): String =
        itPlural(n.toString(), singular, plural)

    fun itPlural(n: String, singular: String, plural: String): String =
        if (n == "1") "$n $singular" else "$n $plural"

    private val patternRulesIt: List<PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} passi" },
        PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> itPlural(m.groupValues[1], "fallito", "falliti") },
        PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> itPlural(m.groupValues[1], "saltato", "saltati") },
        // 时间相对描述
        PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "${m.groupValues[1]}s fa" },
        PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "${m.groupValues[1]} min fa" },
        PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "${m.groupValues[1]}h fa" },
        PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "${m.groupValues[1]}g fa" },

        // 数量与实体
        PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${itPlural(m.groupValues[1], "file pronto", "file pronti")} · Scegli destinazione" },
        PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> "${m.groupValues[1]} file" },
        PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> itPlural(m.groupValues[1], "spazio di lavoro", "spazi di lavoro") },
        PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> itPlural(m.groupValues[1], "sub-agente attivo", "sub-agenti attivi") },
        PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> itPlural(m.groupValues[1], "sub-agente", "sub-agenti") },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${itPlural(m.groupValues[1], "attività in background attiva", "attività in background attive")} (${m.groupValues[2]} daemon)" },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> itPlural(m.groupValues[1], "attività in background attiva", "attività in background attive") },
        PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> "${m.groupValues[1]} attività in corso" },
        PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> itPlural(m.groupValues[1], "artefatto", "artefatti") },
        PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> itPlural(m.groupValues[1], "chiamata strumento", "chiamate strumento") },
        PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${itPlural(m.groupValues[1], "passo", "passi")} · ${m.groupValues[2]}" },
        PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> itPlural(m.groupValues[1], "passo", "passi") },
        PatternRule(Regex("""^(\d+)\s*步$""")) { m -> itPlural(m.groupValues[1], "passo", "passi") },
        PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> itPlural(m.groupValues[1], "turno", "turni") },
        PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> itPlural(m.groupValues[1], "campione", "campioni") },
        PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> itPlural(m.groupValues[1], "modello", "modelli") },
        PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "Picco ${m.groupValues[1]}" },
        PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> itPlural(m.groupValues[1], "giorno attivo", "giorni attivi") },
        PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> "${m.groupValues[1]} chat" },
        PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> itPlural(m.groupValues[1], "parametro", "parametri") },
        PatternRule(Regex("""^(\d+)\s*处$""")) { m -> itPlural(m.groupValues[1], "risultato", "risultati") },
        PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} attivi" },
        PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "${m.groupValues[1]} da verificare" },

        // 前缀与后缀
        PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "Bacheca #${m.groupValues[1].trim()}" },
        PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · Caricamento" },
        PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "Dettagli utilizzo · ${m.groupValues[1].trim()}" },
        PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "Analisi ritmo · ${m.groupValues[1].trim()}" },
        PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (Branch)" },
        PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "Live · ${itPlural(m.groupValues[1], "messaggio", "messaggi")}" },
        PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[${itPlural(m.groupValues[1], "immagine inclusa", "immagini incluse")}]" },
        PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "riprovato ${itPlural(m.groupValues[1], "volta", "volte")}" },
        PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(riprovato ${itPlural(m.groupValues[1], "volta", "volte")})" },
        PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "Tentativo ${m.groupValues[1]}/${m.groupValues[2]}" },
        PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "Capitolo ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "Parte ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "Passo ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "Turno ${m.groupValues[1]}" },
        PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "Esecuzione passo ${m.groupValues[1]}..." },
        PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "Esecuzione attività in background (${m.groupValues[1]})..." },
        PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "Esecuzione: ${m.groupValues[1]}" },
        PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "Questa sessione (${m.groupValues[1]})" },
        PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "Altre sessioni (${m.groupValues[1]})" },
        PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${itPlural(m.groupValues[1], "riga", "righe")})" },
        PatternRule(Regex("""^(\d+) 行$""")) { m -> itPlural(m.groupValues[1], "riga", "righe") },
        // 配额消耗节奏分析
        PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "Utilizzato ${m.groupValues[1]}, in linea o sotto la soglia uniforme di ${m.groupValues[2]} (${m.groupValues[3]}). Margine residuo ampio."
        },
        PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "Utilizzato ${m.groupValues[1]}, più veloce della soglia uniforme di ${m.groupValues[2]} (${m.groupValues[3]}). A questo ritmo potresti esaurire la quota prima del reset."
        },
        PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "Residuo atteso (${m.groupValues[1]})" },
        PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "Soglia di utilizzo (${m.groupValues[1]})" },
        PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "Visualizzazione snapshot v${m.groupValues[1]}" }
        )
    }

    fun plPlural(n: Int, one: String, few: String, many: String): String =
        plPlural(n.toString(), one, few, many)

    fun plPlural(n: String, one: String, few: String, many: String): String {
        val v = n.toLongOrNull()?.let { kotlin.math.abs(it) } ?: 0L
        val mod100 = v % 100
        val mod10 = v % 10
        val form = when {
            v == 1L -> one
            mod10 in 2L..4L && mod100 !in 12L..14L -> few
            else -> many
        }
        return "$n $form"
    }

    private val patternRulesPl: List<PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} krok." },
        PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> plPlural(m.groupValues[1], "nieudany", "nieudane", "nieudanych") },
        PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> plPlural(m.groupValues[1], "pominięty", "pominięte", "pominiętych") },
        // 时间相对描述
        PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "${m.groupValues[1]} s temu" },
        PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "${m.groupValues[1]} min temu" },
        PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "${m.groupValues[1]} godz. temu" },
        PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "${m.groupValues[1]} d temu" },

        // 数量与实体
        PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${plPlural(m.groupValues[1], "plik gotowy", "pliki gotowe", "plików gotowych")} · Wybierz cel" },
        PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> plPlural(m.groupValues[1], "plik", "pliki", "plików") },
        PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> plPlural(m.groupValues[1], "przestrzeń robocza", "przestrzenie robocze", "przestrzeni roboczych") },
        PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> plPlural(m.groupValues[1], "aktywny subagent", "aktywni subagenci", "aktywnych subagentów") },
        PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> plPlural(m.groupValues[1], "subagent", "subagenci", "subagentów") },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${plPlural(m.groupValues[1], "zadanie w tle działa", "zadania w tle działają", "zadań w tle działa")} (${plPlural(m.groupValues[2], "daemon", "daemony", "daemonów")})" },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> plPlural(m.groupValues[1], "zadanie w tle działa", "zadania w tle działają", "zadań w tle działa") },
        PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> plPlural(m.groupValues[1], "zadanie w toku", "zadania w toku", "zadań w toku") },
        PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> plPlural(m.groupValues[1], "artefakt", "artefakty", "artefaktów") },
        PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> plPlural(m.groupValues[1], "wywołanie narzędzia", "wywołania narzędzi", "wywołań narzędzi") },
        PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${plPlural(m.groupValues[1], "krok", "kroki", "kroków")} · ${m.groupValues[2]}" },
        PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> plPlural(m.groupValues[1], "krok", "kroki", "kroków") },
        PatternRule(Regex("""^(\d+)\s*步$""")) { m -> plPlural(m.groupValues[1], "krok", "kroki", "kroków") },
        PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> plPlural(m.groupValues[1], "tura", "tury", "tur") },
        PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> plPlural(m.groupValues[1], "próbka", "próbki", "próbek") },
        PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> plPlural(m.groupValues[1], "model", "modele", "modeli") },
        PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "Szczyt ${m.groupValues[1]}" },
        PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> plPlural(m.groupValues[1], "aktywny dzień", "aktywne dni", "aktywnych dni") },
        PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> plPlural(m.groupValues[1], "czat", "czaty", "czatów") },
        PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> plPlural(m.groupValues[1], "parametr", "parametry", "parametrów") },
        PatternRule(Regex("""^(\d+)\s*处$""")) { m -> plPlural(m.groupValues[1], "trafienie", "trafienia", "trafień") },
        PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} aktywnych" },
        PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> plPlural(m.groupValues[1], "wymaga uwagi", "wymagają uwagi", "wymaga uwagi") },

        // 前缀与后缀
        PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "Tablica #${m.groupValues[1].trim()}" },
        PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · Wysyłanie" },
        PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "Szczegóły użycia · ${m.groupValues[1].trim()}" },
        PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "Analiza tempa · ${m.groupValues[1].trim()}" },
        PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (Branch)" },
        PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "Na żywo · ${plPlural(m.groupValues[1], "wiadomość", "wiadomości", "wiadomości")}" },
        PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[${plPlural(m.groupValues[1], "obraz w zestawie", "obrazy w zestawie", "obrazów w zestawie")}]" },
        PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "ponowiono ${plPlural(m.groupValues[1], "raz", "razy", "razy")}" },
        PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(ponowiono ${plPlural(m.groupValues[1], "raz", "razy", "razy")})" },
        PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "Próba ${m.groupValues[1]}/${m.groupValues[2]}" },
        PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "Rozdział ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "Część ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "Krok ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "Tura ${m.groupValues[1]}" },
        PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "Wykonywanie kroku ${m.groupValues[1]}..." },
        PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "Wykonywanie zadań w tle (${m.groupValues[1]})..." },
        PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "Wykonywanie: ${m.groupValues[1]}" },
        PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "Ta sesja (${m.groupValues[1]})" },
        PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "Inne sesje (${m.groupValues[1]})" },
        PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${plPlural(m.groupValues[1], "wiersz", "wiersze", "wierszy")})" },
        PatternRule(Regex("""^(\d+) 行$""")) { m -> plPlural(m.groupValues[1], "wiersz", "wiersze", "wierszy") },
        // 配额消耗节奏分析
        PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "Zużyto ${m.groupValues[1]}, w granicach lub poniżej równomiernego tempa dla ${m.groupValues[2]} (${m.groupValues[3]}). Zapas limitu jest bezpieczny."
        },
        PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "Zużyto ${m.groupValues[1]}, szybciej niż równomierne tempo dla ${m.groupValues[2]} (${m.groupValues[3]}). Przy tym tempie limit może skończyć się przed resetem."
        },
        PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "Oczekiwany zapas (${m.groupValues[1]})" },
        PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "Wzór zużycia (${m.groupValues[1]})" },
        PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "Podgląd migawki v${m.groupValues[1]}" }
        )
    }

    /**
     * CLDR 6-form Arabic cardinal plural selector (zero / one / two / few / many / other).
     * Always formats with Western Arabic digits (`0-9`).
     */
    fun arPlural(
        n: Long,
        zero: String,
        one: String,
        two: String,
        few: String,
        many: String,
        other: String
    ): String {
        val absN = kotlin.math.abs(n)
        val mod100 = absN % 100L
        return when {
            absN == 0L -> zero
            absN == 1L -> one
            absN == 2L -> two
            mod100 in 3L..10L -> few
            mod100 in 11L..99L -> many
            else -> other
        }
    }

    fun arPlural(
        n: Int,
        zero: String,
        one: String,
        two: String,
        few: String,
        many: String,
        other: String
    ): String = arPlural(n.toLong(), zero, one, two, few, many, other)

    private fun arPluralCount(
        n: String,
        zero: String,
        one: String,
        two: String,
        fewUnit: String,
        manyUnit: String,
        otherUnit: String
    ): String {
        val v = n.toLongOrNull() ?: 0L
        return arPlural(v, zero, one, two, "$n $fewUnit", "$n $manyUnit", "$n $otherUnit")
    }

    private val patternRulesAr: List<PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} خطوات" },
        PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> "${m.groupValues[1]} فشل" },
        PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> "${m.groupValues[1]} تخطي" },
        // 时间相对描述
        PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "منذ ${m.groupValues[1]} ث" },
        PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "منذ ${m.groupValues[1]} د" },
        PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "منذ ${m.groupValues[1]} س" },
        PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "منذ ${m.groupValues[1]} ي" },

        // 数量与实体
        PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${arPluralCount(m.groupValues[1], "0 ملفات جاهزة", "ملف واحد جاهز", "ملفان جاهزان", "ملفات جاهزة", "ملفاً جاهزاً", "ملف جاهز")} · اختر الوجهة" },
        PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> arPluralCount(m.groupValues[1], "0 ملفات", "ملف واحد", "ملفان", "ملفات", "ملفاً", "ملف") },
        PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> arPluralCount(m.groupValues[1], "0 مساحات عمل", "مساحة عمل واحدة", "مساحتا عمل", "مساحات عمل", "مساحة عمل", "مساحة عمل") },
        PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> arPluralCount(m.groupValues[1], "0 وكلاء فرعيين قيد التشغيل", "وكيل فرعي واحد قيد التشغيل", "وكيلان فرعيان قيد التشغيل", "وكلاء فرعيين قيد التشغيل", "وكيلاً فرعياً قيد التشغيل", "وكيل فرعي قيد التشغيل") },
        PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> arPluralCount(m.groupValues[1], "0 وكلاء فرعيين", "وكيل فرعي واحد", "وكيلان فرعيان", "وكلاء فرعيين", "وكيلاً فرعياً", "وكيل فرعي") },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${arPluralCount(m.groupValues[1], "0 مهام خلفية نشطة", "مهمة خلفية واحدة نشطة", "مهمتان خلفيتان نشطتان", "مهام خلفية نشطة", "مهمة خلفية نشطة", "مهمة خلفية نشطة")} (${arPluralCount(m.groupValues[2], "0 خدمات دائمة", "خدمة دائمة واحدة", "خدمتان دائمتان", "خدمات دائمة", "خدمة دائمة", "خدمة دائمة")})" },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> arPluralCount(m.groupValues[1], "0 مهام خلفية نشطة", "مهمة خلفية واحدة نشطة", "مهمتان خلفيتان نشطتان", "مهام خلفية نشطة", "مهمة خلفية نشطة", "مهمة خلفية نشطة") },
        PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> arPluralCount(m.groupValues[1], "0 مهام قيد التنفيذ", "مهمة واحدة قيد التنفيذ", "مهمتان قيد التنفيذ", "مهام قيد التنفيذ", "مهمة قيد التنفيذ", "مهمة قيد التنفيذ") },
        PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> arPluralCount(m.groupValues[1], "0 مخرجات", "ملف ناتج واحد", "ملفان ناتجان", "مخرجات", "ملفاً ناتجاً", "ملف ناتج") },
        PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> arPluralCount(m.groupValues[1], "0 استدعاءات أدوات", "استدعاء أداة واحد", "استدعاءا أداة", "استدعاءات أدوات", "استدعاء أداة", "استدعاء أداة") },
        PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${arPluralCount(m.groupValues[1], "0 خطوات", "خطوة واحدة", "خطوتان", "خطوات", "خطوة", "خطوة")} · ${m.groupValues[2]}" },
        PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> arPluralCount(m.groupValues[1], "0 خطوات", "خطوة واحدة", "خطوتان", "خطوات", "خطوة", "خطوة") },
        PatternRule(Regex("""^(\d+)\s*步$""")) { m -> arPluralCount(m.groupValues[1], "0 خطوات", "خطوة واحدة", "خطوتان", "خطوات", "خطوة", "خطوة") },
        PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> arPluralCount(m.groupValues[1], "0 جولات", "جولة واحدة", "جولتان", "جولات", "جولة", "جولة") },
        PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> arPluralCount(m.groupValues[1], "0 عينات", "عينة واحدة", "عينتان", "عينات", "عينة", "عينة") },
        PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> arPluralCount(m.groupValues[1], "0 نماذج", "نموذج واحد", "نموذجان", "نماذج", "نموذجاً", "نموذج") },
        PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "الذروة ${m.groupValues[1]}" },
        PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> arPluralCount(m.groupValues[1], "0 أيام نشطة", "يوم نشط واحد", "يومان نشطان", "أيام نشطة", "يوماً نشطاً", "يوم نشط") },
        PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> arPluralCount(m.groupValues[1], "0 محادثات", "محادثة واحدة", "محادثتان", "محادثات", "محادثة", "محادثة") },
        PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> arPluralCount(m.groupValues[1], "0 معاملات", "معامل واحد", "معاملان", "معاملات", "معاملاً", "معامل") },
        PatternRule(Regex("""^(\d+)\s*处$""")) { m -> arPluralCount(m.groupValues[1], "0 نتائج", "نتيجة واحدة", "نتيجتان", "نتائج", "نتيجة", "نتيجة") },
        PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} نشط" },
        PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "${m.groupValues[1]} للمراجعة" },

        // 前缀与后缀
        PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "لوحة \u2066#${m.groupValues[1].trim()}\u2069" },
        PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · جارٍ الرفع" },
        PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "تفاصيل الاستخدام · \u2066${m.groupValues[1].trim()}\u2069" },
        PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "تحليل وتيرة الاستهلاك · ${m.groupValues[1].trim()}" },
        PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (Branch)" },
        PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "Live · ${arPluralCount(m.groupValues[1], "0 رسائل", "رسالة واحدة", "رسالتان", "رسائل", "رسالة", "رسالة")}" },
        PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[تتضمن ${arPluralCount(m.groupValues[1], "0 صور", "صورة واحدة", "صورتين", "صور", "صورة", "صورة")}]" },
        PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "أُعيدت المحاولة ${arPluralCount(m.groupValues[1], "0 مرات", "مرة واحدة", "مرتين", "مرات", "مرة", "مرة")}" },
        PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(أُعيدت المحاولة ${arPluralCount(m.groupValues[1], "0 مرات", "مرة واحدة", "مرتين", "مرات", "مرة", "مرة")})" },
        PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "المحاولة ${m.groupValues[1]}/${m.groupValues[2]}" },
        PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "الفصل ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "الجزء ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "الخطوة ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "الجولة ${m.groupValues[1]}" },
        PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "جارٍ تنفيذ الخطوة ${m.groupValues[1]}..." },
        PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "جارٍ تنفيذ مهام الخلفية (${m.groupValues[1]})..." },
        PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "جارٍ التنفيذ: ${m.groupValues[1]}" },
        PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "هذه الجلسة (${m.groupValues[1]})" },
        PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "جلسات أخرى (${m.groupValues[1]})" },
        PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${arPluralCount(m.groupValues[1], "0 أسطر", "سطر واحد", "سطران", "أسطر", "سطراً", "سطر")})" },
        PatternRule(Regex("""^(\d+) 行$""")) { m -> arPluralCount(m.groupValues[1], "0 أسطر", "سطر واحد", "سطران", "أسطر", "سطراً", "سطر") },
        // 配额消耗节奏分析
        PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "تم استهلاك ${m.groupValues[1]}، ضمن أو أقل من وتيرة ${m.groupValues[2]} المتوازنة (${m.groupValues[3]}). الرصيد المتبقي كافٍ وآمن."
        },
        PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "تم استهلاك ${m.groupValues[1]}، أسرع من وتيرة ${m.groupValues[2]} المتوازنة (${m.groupValues[3]}). بهذا المعدل قد ينفد الرصيد قبل موعد إعادة التعيين."
        },
        PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "الرصيد المتوقع المتوازن (${m.groupValues[1]})" },
        PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "خط الاستهلاك المتوازن (${m.groupValues[1]})" },
        PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "عرض اللقطة التاريخية v${m.groupValues[1]}" }
        )
    }

    /**
     * CLDR 3-form Ukrainian cardinal plural selector (one / few / many).
     */
    fun ukPlural(n: Int, one: String, few: String, many: String): String =
        ukPlural(n.toString(), one, few, many)

    fun ukPlural(n: String, one: String, few: String, many: String): String {
        val v = n.toLongOrNull()?.let { kotlin.math.abs(it) } ?: 0L
        val mod100 = v % 100L
        val mod10 = v % 10L
        val form = when {
            mod10 == 1L && mod100 != 11L -> one
            mod10 in 2L..4L && mod100 !in 12L..14L -> few
            else -> many
        }
        return "$n $form"
    }

    private val patternRulesUk: List<PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} крок." },
        PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> ukPlural(m.groupValues[1], "помилка", "помилки", "помилок") },
        PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> "${m.groupValues[1]} пропущ." },
        // 时间相对描述
        PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "${m.groupValues[1]} с тому" },
        PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "${m.groupValues[1]} хв тому" },
        PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "${m.groupValues[1]} год тому" },
        PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "${m.groupValues[1]} д тому" },

        // 数量与实体
        PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${ukPlural(m.groupValues[1], "файл готовий", "файли готові", "файлів готово")} · Оберіть призначення" },
        PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> ukPlural(m.groupValues[1], "файл", "файли", "файлів") },
        PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> ukPlural(m.groupValues[1], "робочий простір", "робочі простори", "робочих просторів") },
        PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> ukPlural(m.groupValues[1], "субагент працює", "субагенти працюють", "субагентів працює") },
        PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> ukPlural(m.groupValues[1], "субагент", "субагенти", "субагентів") },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${ukPlural(m.groupValues[1], "фонове завдання працює", "фонові завдання працюють", "фонових завдань працює")} (${ukPlural(m.groupValues[2], "постійне", "постійні", "постійних")})" },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> ukPlural(m.groupValues[1], "фонове завдання працює", "фонові завдання працюють", "фонових завдань працює") },
        PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> ukPlural(m.groupValues[1], "завдання виконується", "завдання виконуються", "завдань виконується") },
        PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> ukPlural(m.groupValues[1], "артефакт", "артефакти", "артефактів") },
        PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> ukPlural(m.groupValues[1], "виклик інструмента", "виклики інструментів", "викликів інструментів") },
        PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${ukPlural(m.groupValues[1], "крок", "кроки", "кроків")} · ${m.groupValues[2]}" },
        PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> ukPlural(m.groupValues[1], "крок", "кроки", "кроків") },
        PatternRule(Regex("""^(\d+)\s*步$""")) { m -> ukPlural(m.groupValues[1], "крок", "кроки", "кроків") },
        PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> ukPlural(m.groupValues[1], "раунд", "раунди", "раундів") },
        PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> ukPlural(m.groupValues[1], "вибірка", "вибірки", "вибірок") },
        PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> ukPlural(m.groupValues[1], "модель", "моделі", "моделей") },
        PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "Пік ${m.groupValues[1]}" },
        PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> ukPlural(m.groupValues[1], "активний день", "активні дні", "активних днів") },
        PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> ukPlural(m.groupValues[1], "чат", "чати", "чатів") },
        PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> ukPlural(m.groupValues[1], "параметр", "параметри", "параметрів") },
        PatternRule(Regex("""^(\d+)\s*处$""")) { m -> ukPlural(m.groupValues[1], "збіг", "збіги", "збігів") },
        PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} активних" },
        PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "${m.groupValues[1]} потребують уваги" },

        // 前缀与后缀
        PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "Дошка #${m.groupValues[1].trim()}" },
        PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · Надсилання" },
        PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "Деталі використання · ${m.groupValues[1].trim()}" },
        PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "Аналіз темпу · ${m.groupValues[1].trim()}" },
        PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (гілка)" },
        PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "Наживо · ${ukPlural(m.groupValues[1], "повідомлення", "повідомлення", "повідомлень")}" },
        PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[${ukPlural(m.groupValues[1], "зображення", "зображення", "зображень")}]" },
        PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "повторено ${ukPlural(m.groupValues[1], "раз", "рази", "разів")}" },
        PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(повторено ${ukPlural(m.groupValues[1], "раз", "рази", "разів")})" },
        PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "Спроба ${m.groupValues[1]}/${m.groupValues[2]}" },
        PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "Розділ ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "Частина ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "Крок ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "Раунд ${m.groupValues[1]}" },
        PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "Виконання кроку ${m.groupValues[1]}..." },
        PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "Виконання фонових завдань (${m.groupValues[1]})..." },
        PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "Виконання: ${m.groupValues[1]}" },
        PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "Ця сесія (${m.groupValues[1]})" },
        PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "Інші сесії (${m.groupValues[1]})" },
        PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${ukPlural(m.groupValues[1], "рядок", "рядки", "рядків")})" },
        PatternRule(Regex("""^(\d+) 行$""")) { m -> ukPlural(m.groupValues[1], "рядок", "рядки", "рядків") },
        // 配额消耗节奏分析
        PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "Використано ${m.groupValues[1]}, у межах або нижче рівномірного темпу для ${m.groupValues[2]} (${m.groupValues[3]}). Запас квоти безпечний."
        },
        PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "Використано ${m.groupValues[1]}, швидше за рівномірний темп для ${m.groupValues[2]} (${m.groupValues[3]}). За такого темпу квота може вичерпатися до скидання."
        },
        PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "Очікуваний залишок (${m.groupValues[1]})" },
        PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "Орієнтир витрат (${m.groupValues[1]})" },
        PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "Перегляд знімка v${m.groupValues[1]}" }
        )
    }

    /**
     * CLDR Hebrew cardinal plural selector (one / two / other).
     * Always formats with Western digits (`0-9`).
     */
    fun hePlural(n: Long, one: String, two: String, other: String): String {
        val absN = kotlin.math.abs(n)
        return when (absN) {
            1L -> one
            2L -> two
            else -> other
        }
    }

    fun hePlural(n: Int, one: String, two: String, other: String): String =
        hePlural(n.toLong(), one, two, other)

    private fun hePluralCount(n: String, one: String, two: String, otherUnit: String): String {
        val v = n.toLongOrNull() ?: 0L
        return hePlural(v, one, two, "$n $otherUnit")
    }

    private val patternRulesHe: List<PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} שלבים" },
        PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> "${m.groupValues[1]} נכשלו" },
        PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> "${m.groupValues[1]} דולגו" },
        // 时间相对描述
        PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "לפני ${m.groupValues[1]} שנ׳" },
        PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "לפני ${m.groupValues[1]} ד׳" },
        PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "לפני ${m.groupValues[1]} ש׳" },
        PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "לפני ${m.groupValues[1]} י׳" },

        // 数量与实体
        PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${hePluralCount(m.groupValues[1], "קובץ אחד מוכן", "2 קבצים מוכנים", "קבצים מוכנים")} · בחירת יעד" },
        PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> hePluralCount(m.groupValues[1], "קובץ אחד", "2 קבצים", "קבצים") },
        PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> hePluralCount(m.groupValues[1], "סביבת עבודה אחת", "2 סביבות עבודה", "סביבות עבודה") },
        PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> hePluralCount(m.groupValues[1], "תת-סוכן אחד פועל", "2 תת-סוכנים פועלים", "תת-סוכנים פועלים") },
        PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> hePluralCount(m.groupValues[1], "תת-סוכן אחד", "2 תת-סוכנים", "תת-סוכנים") },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${hePluralCount(m.groupValues[1], "משימת רקע אחת פעילה", "2 משימות רקע פעילות", "משימות רקע פעילות")} (${hePluralCount(m.groupValues[2], "שירות קבוע אחד", "2 שירותים קבועים", "שירותים קבועים")})" },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> hePluralCount(m.groupValues[1], "משימת רקע אחת פעילה", "2 משימות רקע פעילות", "משימות רקע פעילות") },
        PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> hePluralCount(m.groupValues[1], "משימה אחת בביצוע", "2 משימות בביצוע", "משימות בביצוע") },
        PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> hePluralCount(m.groupValues[1], "תוצר אחד", "2 תוצרים", "תוצרים") },
        PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> hePluralCount(m.groupValues[1], "קריאת כלי אחת", "2 קריאות כלי", "קריאות כלי") },
        PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${hePluralCount(m.groupValues[1], "שלב אחד", "2 שלבים", "שלבים")} · ${m.groupValues[2]}" },
        PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> hePluralCount(m.groupValues[1], "שלב אחד", "2 שלבים", "שלבים") },
        PatternRule(Regex("""^(\d+)\s*步$""")) { m -> hePluralCount(m.groupValues[1], "שלב אחד", "2 שלבים", "שלבים") },
        PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> hePluralCount(m.groupValues[1], "סבב אחד", "2 סבבים", "סבבים") },
        PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> hePluralCount(m.groupValues[1], "דגימה אחת", "2 דגימות", "דגימות") },
        PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> hePluralCount(m.groupValues[1], "מודל אחד", "2 מודלים", "מודלים") },
        PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "שיא ${m.groupValues[1]}" },
        PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> hePluralCount(m.groupValues[1], "יום פעיל אחד", "יומיים פעילים", "ימים פעילים") },
        PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> hePluralCount(m.groupValues[1], "שיחה אחת", "2 שיחות", "שיחות") },
        PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> hePluralCount(m.groupValues[1], "פרמטר אחד", "2 פרמטרים", "פרמטרים") },
        PatternRule(Regex("""^(\d+)\s*处$""")) { m -> hePluralCount(m.groupValues[1], "התאמה אחת", "2 התאמות", "התאמות") },
        PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} פעילים" },
        PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "${m.groupValues[1]} דורשים תשומת לב" },

        // 前缀与后缀
        PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "לוח \u2066#${m.groupValues[1].trim()}\u2069" },
        PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · בהעלאה" },
        PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "פירוט שימוש · \u2066${m.groupValues[1].trim()}\u2069" },
        PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "ניתוח קצב שימוש · ${m.groupValues[1].trim()}" },
        PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (Branch)" },
        PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "Live · ${hePluralCount(m.groupValues[1], "הודעה אחת", "2 הודעות", "הודעות")}" },
        PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[כולל ${hePluralCount(m.groupValues[1], "תמונה אחת", "2 תמונות", "תמונות")}]" },
        PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "נוסה שוב ${hePluralCount(m.groupValues[1], "פעם אחת", "פעמיים", "פעמים")}" },
        PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(נוסה שוב ${hePluralCount(m.groupValues[1], "פעם אחת", "פעמיים", "פעמים")})" },
        PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "ניסיון ${m.groupValues[1]}/${m.groupValues[2]}" },
        PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "פרק ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "חלק ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "שלב ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "סבב ${m.groupValues[1]}" },
        PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "מבצע את שלב ${m.groupValues[1]}..." },
        PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "מריץ משימות רקע (${m.groupValues[1]})..." },
        PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "מבצע: ${m.groupValues[1]}" },
        PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "השיחה הזו (${m.groupValues[1]})" },
        PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "שיחות אחרות (${m.groupValues[1]})" },
        PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${hePluralCount(m.groupValues[1], "שורה אחת", "2 שורות", "שורות")})" },
        PatternRule(Regex("""^(\d+) 行$""")) { m -> hePluralCount(m.groupValues[1], "שורה אחת", "2 שורות", "שורות") },
        // 配额消耗节奏分析
        PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "נוצלו ${m.groupValues[1]}, בקצב אחיד או מתחת לקו הייחוס של ${m.groupValues[2]} (${m.groupValues[3]}). היתרה בטוחה ומספיקה."
        },
        PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "נוצלו ${m.groupValues[1]}, מהר מקו הייחוס האחיד של ${m.groupValues[2]} (${m.groupValues[3]}). בקצב זה המכסה עלולה להיגמר לפני האיפוס."
        },
        PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "יתרה צפויה בקצב אחיד (${m.groupValues[1]})" },
        PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "קו ייחוס לשימוש (${m.groupValues[1]})" },
        PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "צפייה בתצלום מצב v${m.groupValues[1]}" }
        )
    }

    private val patternRulesMs: List<PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} langkah" },
        PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> "${m.groupValues[1]} gagal" },
        PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> "${m.groupValues[1]} dilangkau" },
        // 时间相对描述
        PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "${m.groupValues[1]} saat lalu" },
        PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "${m.groupValues[1]} min lalu" },
        PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "${m.groupValues[1]} jam lalu" },
        PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "${m.groupValues[1]} hr lalu" },

        // 数量与实体
        PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${m.groupValues[1]} fail sedia dihantar · Pilih destinasi" },
        PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> "${m.groupValues[1]} fail" },
        PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> "${m.groupValues[1]} ruang kerja" },
        PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> "${m.groupValues[1]} subejen berjalan" },
        PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> "${m.groupValues[1]} subejen" },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${m.groupValues[1]} tugasan latar berjalan (${m.groupValues[2]} kekal)" },
        PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> "${m.groupValues[1]} tugasan latar berjalan" },
        PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> "${m.groupValues[1]} tugasan sedang dijalankan" },
        PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> "${m.groupValues[1]} artifak" },
        PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> "${m.groupValues[1]} panggilan alat" },
        PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${m.groupValues[1]} langkah · ${m.groupValues[2]}" },
        PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> "${m.groupValues[1]} langkah" },
        PatternRule(Regex("""^(\d+)\s*步$""")) { m -> "${m.groupValues[1]} langkah" },
        PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> "${m.groupValues[1]} pusingan" },
        PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> "${m.groupValues[1]} sampel" },
        PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> "${m.groupValues[1]} model" },
        PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "Puncak ${m.groupValues[1]}" },
        PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> "${m.groupValues[1]} hari aktif" },
        PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> "${m.groupValues[1]} sembang" },
        PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> "${m.groupValues[1]} parameter" },
        PatternRule(Regex("""^(\d+)\s*处$""")) { m -> "${m.groupValues[1]} padanan" },
        PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} aktif" },
        PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "${m.groupValues[1]} perlukan perhatian" },

        // 前缀与后缀
        PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "Papan #${m.groupValues[1].trim()}" },
        PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · Memuat naik" },
        PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "Butiran Penggunaan · ${m.groupValues[1].trim()}" },
        PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "Analisis Kadar · ${m.groupValues[1].trim()}" },
        PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (cabang)" },
        PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "Langsung · ${m.groupValues[1]} mesej" },
        PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[Termasuk ${m.groupValues[1]} imej]" },
        PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "dicuba semula ${m.groupValues[1]} kali" },
        PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(dicuba semula ${m.groupValues[1]} kali)" },
        PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "Cubaan ${m.groupValues[1]}/${m.groupValues[2]}" },
        PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "Bab ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "Bahagian ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "Langkah ${m.groupValues[1]}" },
        PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "Pusingan ${m.groupValues[1]}" },
        PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "Menjalankan langkah ${m.groupValues[1]}..." },
        PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "Menjalankan tugasan latar (${m.groupValues[1]})..." },
        PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "Menjalankan: ${m.groupValues[1]}" },
        PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "Sesi ini (${m.groupValues[1]})" },
        PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "Sesi lain (${m.groupValues[1]})" },
        PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${m.groupValues[1]} baris)" },
        PatternRule(Regex("""^(\d+) 行$""")) { m -> "${m.groupValues[1]} baris" },
        // 配额消耗节奏分析
        PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "Digunakan ${m.groupValues[1]}, menepati atau di bawah garis dasar sekata ${m.groupValues[2]} (${m.groupValues[3]}). Baki kuota masih mencukupi."
        },
        PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "Digunakan ${m.groupValues[1]}, lebih pantas daripada garis dasar sekata ${m.groupValues[2]} (${m.groupValues[3]}). Pada kadar ini kuota mungkin kehabisan sebelum set semula."
        },
        PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "Baki jangkaan (${m.groupValues[1]})" },
        PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "Garis dasar penggunaan (${m.groupValues[1]})" },
        PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "Melihat petikan v${m.groupValues[1]}" }
        )
    }

    internal fun dictEnForTest(): Map<String, String> = loadDictFor(AppLang.EN)
    internal fun dictJaForTest(): Map<String, String> = loadDictFor(AppLang.JA)
    internal fun dictZhHantForTest(): Map<String, String> = loadDictFor(AppLang.ZH_HANT)
    internal fun dictTrForTest(): Map<String, String> = loadDictFor(AppLang.TR)
    internal fun dictViForTest(): Map<String, String> = loadDictFor(AppLang.VI)
    internal fun dictKoForTest(): Map<String, String> = loadDictFor(AppLang.KO)
    internal fun dictPtBRForTest(): Map<String, String> = loadDictFor(AppLang.PT_BR)
    internal fun dictRuForTest(): Map<String, String> = loadDictFor(AppLang.RU)
    internal fun dictEsForTest(): Map<String, String> = loadDictFor(AppLang.ES)
    internal fun dictDeForTest(): Map<String, String> = loadDictFor(AppLang.DE)
    internal fun dictFrForTest(): Map<String, String> = loadDictFor(AppLang.FR)
    internal fun dictIdForTest(): Map<String, String> = loadDictFor(AppLang.ID)
    internal fun dictThForTest(): Map<String, String> = loadDictFor(AppLang.TH)
    internal fun dictItForTest(): Map<String, String> = loadDictFor(AppLang.IT)
    internal fun dictPlForTest(): Map<String, String> = loadDictFor(AppLang.PL)
    internal fun dictArForTest(): Map<String, String> = loadDictFor(AppLang.AR)
    internal fun dictUkForTest(): Map<String, String> = loadDictFor(AppLang.UK)
    internal fun dictHeForTest(): Map<String, String> = loadDictFor(AppLang.HE)
    internal fun dictMsForTest(): Map<String, String> = loadDictFor(AppLang.MS)

    private val jsonEntryKeyRegex by lazy { Regex("""^\s*("(?:[^"\\]|\\.)*")\s*:""") }

    internal fun duplicateKeysForTest(lang: AppLang): List<String> {
        val code = assetCodeFor(lang) ?: return emptyList()
        val raw = readLocalePackRaw(code) ?: return emptyList()
        val seen = HashSet<String>(2800)
        val dups = ArrayList<String>()
        for (line in raw.lineSequence()) {
            val match = jsonEntryKeyRegex.find(line) ?: continue
            val key = Json.parseToJsonElement(match.groupValues[1]).jsonPrimitive.content
            if (!seen.add(key)) {
                dups.add(key)
            }
        }
        return dups
    }

    internal fun patternRuleCountForTest(lang: AppLang): Int = when (lang) {
        AppLang.EN -> patternRulesEn.size
        AppLang.JA -> patternRulesJa.size
        AppLang.TR -> patternRulesTr.size
        AppLang.VI -> patternRulesVi.size
        AppLang.KO -> patternRulesKo.size
        AppLang.PT_BR -> patternRulesPtBR.size
        AppLang.RU -> patternRulesRu.size
        AppLang.ES -> patternRulesEs.size
        AppLang.DE -> patternRulesDe.size
        AppLang.FR -> patternRulesFr.size
        AppLang.ID -> patternRulesId.size
        AppLang.TH -> patternRulesTh.size
        AppLang.IT -> patternRulesIt.size
        AppLang.PL -> patternRulesPl.size
        AppLang.AR -> patternRulesAr.size
        AppLang.UK -> patternRulesUk.size
        AppLang.HE -> patternRulesHe.size
        AppLang.MS -> patternRulesMs.size
        AppLang.ZH_HANT -> patternRulesZhHant.size
        AppLang.ZH -> 0
    }

    private fun lookupIn(
        chinese: String,
        dict: Map<String, String>,
        rules: List<PatternRule>
    ): String? {
        // 1. 精确匹配
        dict[chinese]?.let { return it }

        // 2. 正则模式匹配
        for (rule in rules) {
            val m = rule.regex.matchEntire(chinese)
            if (m != null) {
                return rule.transform(m)
            }
        }
        return null
    }

    internal fun translateWithFallback(
        chinese: String,
        lang: AppLang,
        jaDict: Map<String, String>? = null,
        jaRules: List<PatternRule>? = null,
        zhHantDict: Map<String, String>? = null,
        zhHantRules: List<PatternRule>? = null,
        trDict: Map<String, String>? = null,
        trRules: List<PatternRule>? = null,
        viDict: Map<String, String>? = null,
        viRules: List<PatternRule>? = null,
        koDict: Map<String, String>? = null,
        koRules: List<PatternRule>? = null,
        ptBRDict: Map<String, String>? = null,
        ptBRRules: List<PatternRule>? = null,
        ruDict: Map<String, String>? = null,
        ruRules: List<PatternRule>? = null,
        esDict: Map<String, String>? = null,
        esRules: List<PatternRule>? = null,
        deDict: Map<String, String>? = null,
        deRules: List<PatternRule>? = null,
        frDict: Map<String, String>? = null,
        frRules: List<PatternRule>? = null,
        idDict: Map<String, String>? = null,
        idRules: List<PatternRule>? = null,
        thDict: Map<String, String>? = null,
        thRules: List<PatternRule>? = null,
        itDict: Map<String, String>? = null,
        itRules: List<PatternRule>? = null,
        plDict: Map<String, String>? = null,
        plRules: List<PatternRule>? = null,
        arDict: Map<String, String>? = null,
        arRules: List<PatternRule>? = null,
        ukDict: Map<String, String>? = null,
        ukRules: List<PatternRule>? = null,
        heDict: Map<String, String>? = null,
        heRules: List<PatternRule>? = null,
        msDict: Map<String, String>? = null,
        msRules: List<PatternRule>? = null
    ): String {
        if (lang == AppLang.ZH || chinese.isEmpty()) return chinese

        when (lang) {
            AppLang.ZH_HANT -> {
                lookupIn(chinese, zhHantDict ?: loadDictFor(AppLang.ZH_HANT), zhHantRules ?: patternRulesZhHant)?.let { return it }
                return chinese
            }
            AppLang.JA -> lookupIn(chinese, jaDict ?: loadDictFor(AppLang.JA), jaRules ?: patternRulesJa)?.let { return it }
            AppLang.TR -> lookupIn(chinese, trDict ?: loadDictFor(AppLang.TR), trRules ?: patternRulesTr)?.let { return it }
            AppLang.VI -> lookupIn(chinese, viDict ?: loadDictFor(AppLang.VI), viRules ?: patternRulesVi)?.let { return it }
            AppLang.KO -> lookupIn(chinese, koDict ?: loadDictFor(AppLang.KO), koRules ?: patternRulesKo)?.let { return it }
            AppLang.PT_BR -> lookupIn(chinese, ptBRDict ?: loadDictFor(AppLang.PT_BR), ptBRRules ?: patternRulesPtBR)?.let { return it }
            AppLang.RU -> lookupIn(chinese, ruDict ?: loadDictFor(AppLang.RU), ruRules ?: patternRulesRu)?.let { return it }
            AppLang.ES -> lookupIn(chinese, esDict ?: loadDictFor(AppLang.ES), esRules ?: patternRulesEs)?.let { return it }
            AppLang.DE -> lookupIn(chinese, deDict ?: loadDictFor(AppLang.DE), deRules ?: patternRulesDe)?.let { return it }
            AppLang.FR -> lookupIn(chinese, frDict ?: loadDictFor(AppLang.FR), frRules ?: patternRulesFr)?.let { return it }
            AppLang.ID -> lookupIn(chinese, idDict ?: loadDictFor(AppLang.ID), idRules ?: patternRulesId)?.let { return it }
            AppLang.TH -> lookupIn(chinese, thDict ?: loadDictFor(AppLang.TH), thRules ?: patternRulesTh)?.let { return it }
            AppLang.IT -> lookupIn(chinese, itDict ?: loadDictFor(AppLang.IT), itRules ?: patternRulesIt)?.let { return it }
            AppLang.PL -> lookupIn(chinese, plDict ?: loadDictFor(AppLang.PL), plRules ?: patternRulesPl)?.let { return it }
            AppLang.AR -> lookupIn(chinese, arDict ?: loadDictFor(AppLang.AR), arRules ?: patternRulesAr)?.let { return it }
            AppLang.UK -> lookupIn(chinese, ukDict ?: loadDictFor(AppLang.UK), ukRules ?: patternRulesUk)?.let { return it }
            AppLang.HE -> lookupIn(chinese, heDict ?: loadDictFor(AppLang.HE), heRules ?: patternRulesHe)?.let { return it }
            AppLang.MS -> lookupIn(chinese, msDict ?: loadDictFor(AppLang.MS), msRules ?: patternRulesMs)?.let { return it }
            AppLang.EN, AppLang.ZH -> Unit
        }
        // English-first fallback: EN and any untranslated non-Chinese key/pattern fall back to English, never Chinese.
        lookupIn(chinese, loadDictFor(AppLang.EN), patternRulesEn)?.let { return it }

        return chinese
    }

    private fun getOrCreateMissCache(lang: AppLang): MutableMap<String, String> =
        patternAndMissCache.computeIfAbsent(lang) {
            java.util.Collections.synchronizedMap(
                object : java.util.LinkedHashMap<String, String>(256, 0.75f, true) {
                    override fun removeEldestEntry(eldest: MutableMap.MutableEntry<String, String>?): Boolean =
                        size > PATTERN_MISS_CACHE_MAX_ENTRIES
                }
            )
        }

    fun t(chinese: String): String {
        val lang = currentLang
        if (lang == AppLang.ZH || chinese.isEmpty()) return chinese
        // Fast O(1) dictionary hit avoids touching the pattern/miss LRU altogether.
        val activeDict = loadDictFor(lang)
        activeDict[chinese]?.let { return it }
        val cache = getOrCreateMissCache(lang)
        cache[chinese]?.let { return it }
        val resolved = translateWithFallback(chinese, lang)
        cache[chinese] = resolved
        return resolved
    }

    private val enSingularFormats: Map<String, String> = mapOf(
        "工作区共有 %d 个后台任务运行中" to "%d background task running across workspaces",
        "共 %d 轮问答步骤" to "%d conversation turn",
        "%d 个工作区" to "%d workspace",
        "展开其余 %d 个会话" to "Show %d more chat",
        "%d 个会话" to "%d chat",
        "%d 个附件" to "%d attachment",
        "%d 个话题进行中" to "%d thread open",
        "%d 只工蜂" to "%d bee",
        "%d 条消息" to "%d post",
        "共 %d 页 · 按需懒加载" to "%d page · lazy-loaded",
        "需要确认规格 (%d 个问题)" to "Confirmation Needed (%d question)",
        "已配置 %d 个服务" to "%d server configured",
        "执行遇到错误 (已重试 %d 次)" to "Execution error (retried %d time)",
        "已完成 %d 项检索与命令操作" to "Completed %d search & command",
        "投递文本与 %d 个文件到…" to "Deliver text & %d file to…",
        "投递 %d 个文件到…" to "Deliver %d file to…",
        "文本与 %d 个文件待投递 · 选择去向" to "Text & %d file ready · Choose destination",
        "代码回退变更 (%d 个文件)" to "Code Rollback Changes (%d file)",
        "代码块（%d 行），请在 App 中查看" to "Code block (%d line) — view in app",
        "图片轮播（%d 张），请在 App 中查看" to "Image carousel (%d item) — view in app",
        "YAML 配置 / 元数据 (%d 行)" to "YAML Config / Metadata (%d line)",
        "• %d 步" to "• %d step",
        "并行启动 %d 个子代理" to "Launched %d sub-agent in parallel",
        "⚡ 已思考并执行 %d 项操作" to "⚡ Thought & ran %d action",
        "展开执行日志 (%d 行)" to "Show execution logs (%d line)",
        "每 %d 小时" to "Every %d hour",
        "%d 字" to "%d char",
        "正在运行的后台任务 (%d)" to "Running background task (%d)",
        "%d 个问题" to "%d question",
        "推送 %d 个未推送的提交" to "Push %d unpushed commit",
        "%d 项卡住" to "%d stuck",
        "%1\$d 项等待 @%2\$s" to "%1\$d waiting on @%2\$s"
    )

    private val ptBRSingularFormats: Map<String, String> = mapOf(
        "工作区共有 %d 个后台任务运行中" to "%d tarefa em 2º plano em execução nos workspaces",
        "共 %d 轮问答步骤" to "%d turno de conversa",
        "%d 个工作区" to "%d workspace",
        "展开其余 %d 个会话" to "Mostrar mais %d",
        "%d 个会话" to "%d conversa",
        "%d 个附件" to "%d anexo",
        "%d 个话题进行中" to "%d tópico aberto",
        "%d 只工蜂" to "%d abelha",
        "%d 条消息" to "%d mensagem",
        "共 %d 页 · 按需懒加载" to "%d página · carregamento sob demanda",
        "需要确认规格 (%d 个问题)" to "Confirmação necessária (%d pergunta)",
        "已配置 %d 个服务" to "%d servidor configurado",
        "执行遇到错误 (已重试 %d 次)" to "Erro de execução (repetido %d vez)",
        "已完成 %d 项检索与命令操作" to "%d busca ou comando concluído",
        "投递文本与 %d 个文件到…" to "Enviar texto e %d arquivo para…",
        "投递 %d 个文件到…" to "Enviar %d arquivo para…",
        "文本与 %d 个文件待投递 · 选择去向" to "Texto e %d arquivo pronto · Escolha o destino",
        "代码回退变更 (%d 个文件)" to "Alterações de reversão de código (%d arquivo)",
        "代码块（%d 行），请在 App 中查看" to "Bloco de código (%d linha) — ver no app",
        "图片轮播（%d 张），请在 App 中查看" to "Carrossel de imagens (%d item) — ver no app",
        "YAML 配置 / 元数据 (%d 行)" to "Config YAML / Metadados (%d linha)",
        "• %d 步" to "• %d etapa",
        "并行启动 %d 个子代理" to "%d subagente iniciado em paralelo",
        "⚡ 已思考并执行 %d 项操作" to "⚡ Pensou e executou %d ação",
        "展开执行日志 (%d 行)" to "Exibir logs de execução (%d linha)",
        "每 %d 小时" to "A cada %d hora",
        "%d 字" to "%d caractere",
        "正在运行的后台任务 (%d)" to "Tarefa em segundo plano em execução (%d)",
        "%d 个问题" to "%d pergunta",
        "推送 %d 个未推送的提交" to "Enviar %d commit pendente",
        "%d 项卡住" to "%d travada",
        "%1\$d 项等待 @%2\$s" to "%1\$d aguardando @%2\$s"
    )

    private val ruOneFormats: Map<String, String> = mapOf(
        "工作区共有 %d 个后台任务运行中" to "%d фоновая задача в рабочих областях",
        "共 %d 轮问答步骤" to "%d раунд диалога",
        "%d 个工作区" to "%d рабочая область",
        "展开其余 %d 个会话" to "Показать ещё %d",
        "%d 个会话" to "%d чат",
        "%d 个附件" to "%d вложение",
        "%d 个话题进行中" to "%d открытая тема",
        "%d 只工蜂" to "%d пчела",
        "%d 条消息" to "%d сообщение",
        "共 %d 页 · 按需懒加载" to "%d стр. · загрузка по запросу",
        "需要确认规格 (%d 个问题)" to "Требуется подтверждение (%d вопрос)",
        "已配置 %d 个服务" to "Настроен %d сервер",
        "执行遇到错误 (已重试 %d 次)" to "Ошибка выполнения (повторено %d раз)",
        "已完成 %d 项检索与命令操作" to "Выполнена %d операция",
        "投递文本与 %d 个文件到…" to "Отправить текст и %d файл в…",
        "投递 %d 个文件到…" to "Отправить %d файл в…",
        "文本与 %d 个文件待投递 · 选择去向" to "Текст и %d файл готовы · Выберите цель",
        "代码回退变更 (%d 个文件)" to "Откат изменений (%d файл)",
        "代码块（%d 行），请在 App 中查看" to "Блок кода (%d строка) — открыть в приложении",
        "图片轮播（%d 张），请在 App 中查看" to "Карусель изображений (%d шт.) — открыть в приложении",
        "YAML 配置 / 元数据 (%d 行)" to "YAML / метаданные (%d строка)",
        "• %d 步" to "• %d шаг",
        "并行启动 %d 个子代理" to "Запущен %d субагент параллельно",
        "⚡ 已思考并执行 %d 项操作" to "⚡ Обдумано и выполнено %d действие",
        "展开执行日志 (%d 行)" to "Показать журнал (%d строка)",
        "每 %d 小时" to "Каждый %d час",
        "%d 字" to "%d симв.",
        "正在运行的后台任务 (%d)" to "Фоновая задача (%d)",
        "%d 个问题" to "%d вопрос",
        "推送 %d 个未推送的提交" to "Отправить %d коммит",
        "%d 项卡住" to "%d застряла",
        "%1\$d 项等待 @%2\$s" to "%1\$d ждёт @%2\$s"
    )

    private val ruFewFormats: Map<String, String> = mapOf(
        "工作区共有 %d 个后台任务运行中" to "%d фоновые задачи в рабочих областях",
        "共 %d 轮问答步骤" to "%d раунда диалога",
        "%d 个工作区" to "%d рабочие области",
        "展开其余 %d 个会话" to "Показать ещё %d",
        "%d 个会话" to "%d чата",
        "%d 个附件" to "%d вложения",
        "%d 个话题进行中" to "%d открытые темы",
        "%d 只工蜂" to "%d пчелы",
        "%d 条消息" to "%d сообщения",
        "共 %d 页 · 按需懒加载" to "%d стр. · загрузка по запросу",
        "需要确认规格 (%d 个问题)" to "Требуется подтверждение (%d вопроса)",
        "已配置 %d 个服务" to "Настроено %d сервера",
        "执行遇到错误 (已重试 %d 次)" to "Ошибка выполнения (повторено %d раза)",
        "已完成 %d 项检索与命令操作" to "Выполнено %d операции",
        "投递文本与 %d 个文件到…" to "Отправить текст и %d файла в…",
        "投递 %d 个文件到…" to "Отправить %d файла в…",
        "文本与 %d 个文件待投递 · 选择去向" to "Текст и %d файла готовы · Выберите цель",
        "代码回退变更 (%d 个文件)" to "Откат изменений (%d файла)",
        "代码块（%d 行），请在 App 中查看" to "Блок кода (%d строки) — открыть в приложении",
        "图片轮播（%d 张），请在 App 中查看" to "Карусель изображений (%d шт.) — открыть в приложении",
        "YAML 配置 / 元数据 (%d 行)" to "YAML / метаданные (%d строки)",
        "• %d 步" to "• %d шага",
        "并行启动 %d 个子代理" to "Запущено %d субагента параллельно",
        "⚡ 已思考并执行 %d 项操作" to "⚡ Обдумано и выполнено %d действия",
        "展开执行日志 (%d 行)" to "Показать журнал (%d строки)",
        "每 %d 小时" to "Каждые %d часа",
        "%d 字" to "%d симв.",
        "正在运行的后台任务 (%d)" to "Фоновые задачи (%d)",
        "%d 个问题" to "%d вопроса",
        "推送 %d 个未推送的提交" to "Отправить %d коммита",
        "%d 项卡住" to "%d застряли",
        "%1\$d 项等待 @%2\$s" to "%1\$d ждут @%2\$s"
    )

    private val esSingularFormats: Map<String, String> = mapOf(
        "工作区共有 %d 个后台任务运行中" to "%d tarea en segundo plano en los espacios de trabajo",
        "共 %d 轮问答步骤" to "%d turno de conversación",
        "%d 个工作区" to "%d espacio de trabajo",
        "展开其余 %d 个会话" to "Mostrar %d más",
        "%d 个会话" to "%d chat",
        "%d 个附件" to "%d archivo adjunto",
        "%d 个话题进行中" to "%d hilo abierto",
        "%d 只工蜂" to "%d agente",
        "%d 条消息" to "%d mensaje",
        "共 %d 页 · 按需懒加载" to "%d página · carga diferida",
        "需要确认规格 (%d 个问题)" to "Confirmación necesaria (%d pregunta)",
        "已配置 %d 个服务" to "%d servidor configurado",
        "执行遇到错误 (已重试 %d 次)" to "Error de ejecución (reintentado %d vez)",
        "已完成 %d 项检索与命令操作" to "%d búsqueda o comando completado",
        "投递文本与 %d 个文件到…" to "Enviar texto y %d archivo a…",
        "投递 %d 个文件到…" to "Enviar %d archivo a…",
        "文本与 %d 个文件待投递 · 选择去向" to "Texto y %d archivo listos · Elige destino",
        "代码回退变更 (%d 个文件)" to "Cambios de reversión de código (%d archivo)",
        "代码块（%d 行），请在 App 中查看" to "Bloque de código (%d línea) — ver en la app",
        "图片轮播（%d 张），请在 App 中查看" to "Carrusel de imágenes (%d elemento) — ver en la app",
        "YAML 配置 / 元数据 (%d 行)" to "Config YAML / Metadatos (%d línea)",
        "• %d 步" to "• %d paso",
        "并行启动 %d 个子代理" to "%d subagente iniciado en paralelo",
        "⚡ 已思考并执行 %d 项操作" to "⚡ Pensó y ejecutó %d acción",
        "展开执行日志 (%d 行)" to "Mostrar registros de ejecución (%d línea)",
        "每 %d 小时" to "Cada %d hora",
        "%d 字" to "%d carácter",
        "正在运行的后台任务 (%d)" to "Tarea en segundo plano (%d)",
        "%d 个问题" to "%d pregunta",
        "推送 %d 个未推送的提交" to "Hacer push de %d commit pendiente",
        "%d 项卡住" to "%d atascada",
        "%1\$d 项等待 @%2\$s" to "%1\$d esperando a @%2\$s"
    )

    private val deSingularFormats: Map<String, String> = mapOf(
        "工作区共有 %d 个后台任务运行中" to "%d Hintergrund-Task läuft in Workspaces",
        "共 %d 轮问答步骤" to "%d Gesprächsrunde",
        "%d 个工作区" to "%d Workspace",
        "展开其余 %d 个会话" to "%d weiteren anzeigen",
        "%d 个会话" to "%d Chat",
        "%d 个附件" to "%d Anhang",
        "%d 个话题进行中" to "%d offenes Thema",
        "%d 只工蜂" to "%d Biene",
        "%d 条消息" to "%d Beitrag",
        "共 %d 页 · 按需懒加载" to "%d Seite · Lazy-Loading",
        "需要确认规格 (%d 个问题)" to "Bestätigung erforderlich (%d Frage)",
        "已配置 %d 个服务" to "%d Server konfiguriert",
        "执行遇到错误 (已重试 %d 次)" to "Ausführungsfehler (%d× wiederholt)",
        "已完成 %d 项检索与命令操作" to "%d Suche/Befehl abgeschlossen",
        "投递文本与 %d 个文件到…" to "Text & %d Datei senden an…",
        "投递 %d 个文件到…" to "%d Datei senden an…",
        "文本与 %d 个文件待投递 · 选择去向" to "Text & %d Datei bereit · Ziel wählen",
        "代码回退变更 (%d 个文件)" to "Rollback-Änderungen (%d Datei)",
        "代码块（%d 行），请在 App 中查看" to "Codeblock (%d Zeile) — in der App ansehen",
        "图片轮播（%d 张），请在 App 中查看" to "Bildkarussell (%d Bild) — in der App ansehen",
        "YAML 配置 / 元数据 (%d 行)" to "YAML-Konfig / Metadaten (%d Zeile)",
        "• %d 步" to "• %d Schritt",
        "并行启动 %d 个子代理" to "%d Subagent parallel gestartet",
        "⚡ 已思考并执行 %d 项操作" to "⚡ Gedacht & %d Aktion ausgeführt",
        "展开执行日志 (%d 行)" to "Protokolle anzeigen (%d Zeile)",
        "每 %d 小时" to "Jede Stunde",
        "%d 字" to "%d Zeichen",
        "正在运行的后台任务 (%d)" to "Laufender Hintergrund-Task (%d)",
        "%d 个问题" to "%d Frage",
        "推送 %d 个未推送的提交" to "%d lokalen Commit pushen",
        "%d 后台" to "%d Task",
        "%d 项卡住" to "%d blockiert",
        "%1\$d 项等待 @%2\$s" to "%1\$d wartet auf @%2\$s"
    )

    private val frSingularFormats: Map<String, String> = mapOf(
        "工作区共有 %d 个后台任务运行中" to "%d tâche en arrière-plan active dans les espaces",
        "共 %d 轮问答步骤" to "%d tour de discussion",
        "%d 个工作区" to "%d espace de travail",
        "展开其余 %d 个会话" to "Afficher %d de plus",
        "%d 个会话" to "%d discussion",
        "%d 个附件" to "%d pièce jointe",
        "%d 个话题进行中" to "%d fil ouvert",
        "%d 只工蜂" to "%d agent",
        "%d 条消息" to "%d message",
        "共 %d 页 · 按需懒加载" to "%d page · chargement à la demande",
        "需要确认规格 (%d 个问题)" to "Confirmation requise (%d question)",
        "已配置 %d 个服务" to "%d serveur configuré",
        "执行遇到错误 (已重试 %d 次)" to "Erreur d'exécution (%d tentative)",
        "已完成 %d 项检索与命令操作" to "%d recherche ou commande terminée",
        "投递文本与 %d 个文件到…" to "Envoyer texte et %d fichier vers…",
        "投递 %d 个文件到…" to "Envoyer %d fichier vers…",
        "文本与 %d 个文件待投递 · 选择去向" to "Texte et %d fichier prêts · Choisir la destination",
        "代码回退变更 (%d 个文件)" to "Modifications annulées (%d fichier)",
        "代码块（%d 行），请在 App 中查看" to "Bloc de code (%d ligne) — à voir dans l'app",
        "图片轮播（%d 张），请在 App 中查看" to "Carrousel d'images (%d élément) — à voir dans l'app",
        "YAML 配置 / 元数据 (%d 行)" to "Config / Métadonnées YAML (%d ligne)",
        "• %d 步" to "• %d étape",
        "并行启动 %d 个子代理" to "%d sous-agent lancé en parallèle",
        "⚡ 已思考并执行 %d 项操作" to "⚡ Réflexion et %d action exécutée",
        "展开执行日志 (%d 行)" to "Afficher les journaux d'exécution (%d ligne)",
        "每 %d 小时" to "Chaque heure",
        "%d 字" to "%d car.",
        "正在运行的后台任务 (%d)" to "Tâche en arrière-plan active (%d)",
        "%d 个问题" to "%d question",
        "推送 %d 个未推送的提交" to "Pousser %d commit non envoyé",
        "%d 后台" to "%d tâche",
        "%d 项卡住" to "%d bloquée",
        "%1\$d 项等待 @%2\$s" to "%1\$d en attente de @%2\$s"
    )

    private val itSingularFormats: Map<String, String> = mapOf(
        "工作区共有 %d 个后台任务运行中" to "%d attività in background attiva negli spazi di lavoro",
        "共 %d 轮问答步骤" to "%d turno di conversazione",
        "%d 个工作区" to "%d spazio di lavoro",
        "展开其余 %d 个会话" to "Mostra altro %d",
        "%d 个会话" to "%d chat",
        "%d 个附件" to "%d allegato",
        "%d 个话题进行中" to "%d discussione aperta",
        "%d 只工蜂" to "%d agente",
        "%d 条消息" to "%d messaggio",
        "共 %d 页 · 按需懒加载" to "%d pagina · caricamento su richiesta",
        "需要确认规格 (%d 个问题)" to "Conferma richiesta (%d domanda)",
        "已配置 %d 个服务" to "%d server configurato",
        "执行遇到错误 (已重试 %d 次)" to "Errore di esecuzione (riprovato %d volta)",
        "已完成 %d 项检索与命令操作" to "%d ricerca o comando completato",
        "投递文本与 %d 个文件到…" to "Invia testo e %d file a…",
        "投递 %d 个文件到…" to "Invia %d file a…",
        "文本与 %d 个文件待投递 · 选择去向" to "Testo e %d file pronti · Scegli destinazione",
        "代码回退变更 (%d 个文件)" to "Modifiche rollback codice (%d file)",
        "代码块（%d 行），请在 App 中查看" to "Blocco di codice (%d riga) — vedi nell'app",
        "图片轮播（%d 张），请在 App 中查看" to "Galleria immagini (%d elemento) — vedi nell'app",
        "YAML 配置 / 元数据 (%d 行)" to "Config / Metadati YAML (%d riga)",
        "• %d 步" to "• %d passo",
        "并行启动 %d 个子代理" to "%d sub-agente avviato in parallelo",
        "⚡ 已思考并执行 %d 项操作" to "⚡ Riflettuto ed eseguita %d azione",
        "展开执行日志 (%d 行)" to "Mostra log di esecuzione (%d riga)",
        "每 %d 小时" to "Ogni ora",
        "%d 字" to "%d car.",
        "正在运行的后台任务 (%d)" to "Attività in background attiva (%d)",
        "%d 个问题" to "%d domanda",
        "推送 %d 个未推送的提交" to "Invia %d commit locale",
        "%d 后台" to "%d in bg",
        "%d 项卡住" to "%d bloccato",
        "%1\$d 项等待 @%2\$s" to "%1\$d in attesa di @%2\$s"
    )

    private val plOneFormats: Map<String, String> = mapOf(
        "工作区共有 %d 个后台任务运行中" to "%d zadanie w tle działa w przestrzeniach roboczych",
        "共 %d 轮问答步骤" to "%d tura rozmowy",
        "%d 个工作区" to "%d przestrzeń robocza",
        "展开其余 %d 个会话" to "Pokaż jeszcze %d",
        "%d 个会话" to "%d czat",
        "%d 个附件" to "%d załącznik",
        "%d 个话题进行中" to "%d otwarty wątek",
        "%d 只工蜂" to "%d agent",
        "%d 条消息" to "%d wiadomość",
        "共 %d 页 · 按需懒加载" to "%d strona · ładowanie na żądanie",
        "需要确认规格 (%d 个问题)" to "Wymagane potwierdzenie (%d pytanie)",
        "已配置 %d 个服务" to "Skonfigurowano %d serwer",
        "执行遇到错误 (已重试 %d 次)" to "Błąd wykonania (ponowiono %d raz)",
        "已完成 %d 项检索与命令操作" to "Ukończono %d wyszukiwanie lub polecenie",
        "投递文本与 %d 个文件到…" to "Wyślij tekst i %d plik do…",
        "投递 %d 个文件到…" to "Wyślij %d plik do…",
        "文本与 %d 个文件待投递 · 选择去向" to "Tekst i %d plik gotowe · Wybierz cel",
        "代码回退变更 (%d 个文件)" to "Cofnięcie zmian w kodzie (%d plik)",
        "代码块（%d 行），请在 App 中查看" to "Blok kodu (%d wiersz) — zobacz w aplikacji",
        "图片轮播（%d 张），请在 App 中查看" to "Karuzela obrazów (%d element) — zobacz w aplikacji",
        "YAML 配置 / 元数据 (%d 行)" to "Konfiguracja YAML / Metadane (%d wiersz)",
        "• %d 步" to "• %d krok",
        "并行启动 %d 个子代理" to "Uruchomiono równolegle %d subagenta",
        "⚡ 已思考并执行 %d 项操作" to "⚡ Przemyślano i wykonano %d działanie",
        "展开执行日志 (%d 行)" to "Pokaż logi wykonania (%d wiersz)",
        "每 %d 小时" to "Co godzinę",
        "%d 字" to "%d znak",
        "正在运行的后台任务 (%d)" to "Aktywne zadanie w tle (%d)",
        "%d 个问题" to "%d pytanie",
        "推送 %d 个未推送的提交" to "Wypchnij %d niewysłany commit",
        "%d 后台" to "%d w tle",
        "%d 项卡住" to "%d zablokowany",
        "%1\$d 项等待 @%2\$s" to "%1\$d czeka na @%2\$s"
    )

    private val plFewFormats: Map<String, String> = mapOf(
        "工作区共有 %d 个后台任务运行中" to "%d zadania w tle działają w przestrzeniach roboczych",
        "共 %d 轮问答步骤" to "%d tury rozmowy",
        "%d 个工作区" to "%d przestrzenie robocze",
        "展开其余 %d 个会话" to "Pokaż jeszcze %d",
        "%d 个会话" to "%d czaty",
        "%d 个附件" to "%d załączniki",
        "%d 个话题进行中" to "%d otwarte wątki",
        "%d 只工蜂" to "%d agentów",
        "%d 条消息" to "%d wiadomości",
        "共 %d 页 · 按需懒加载" to "%d strony · ładowanie na żądanie",
        "需要确认规格 (%d 个问题)" to "Wymagane potwierdzenie (%d pytania)",
        "已配置 %d 个服务" to "Skonfigurowano %d serwery",
        "执行遇到错误 (已重试 %d 次)" to "Błąd wykonania (ponowiono %d razy)",
        "已完成 %d 项检索与命令操作" to "Ukończono %d wyszukiwania i polecenia",
        "投递文本与 %d 个文件到…" to "Wyślij tekst i %d pliki do…",
        "投递 %d 个文件到…" to "Wyślij %d pliki do…",
        "文本与 %d 个文件待投递 · 选择去向" to "Tekst i %d pliki gotowe · Wybierz cel",
        "代码回退变更 (%d 个文件)" to "Cofnięcie zmian w kodzie (%d pliki)",
        "代码块（%d 行），请在 App 中查看" to "Blok kodu (%d wiersze) — zobacz w aplikacji",
        "图片轮播（%d 张），请在 App 中查看" to "Karuzela obrazów (%d elementy) — zobacz w aplikacji",
        "YAML 配置 / 元数据 (%d 行)" to "Konfiguracja YAML / Metadane (%d wiersze)",
        "• %d 步" to "• %d kroki",
        "并行启动 %d 个子代理" to "Uruchomiono równolegle %d subagentów",
        "⚡ 已思考并执行 %d 项操作" to "⚡ Przemyślano i wykonano %d działania",
        "展开执行日志 (%d 行)" to "Pokaż logi wykonania (%d wiersze)",
        "每 %d 小时" to "Co %d godz.",
        "%d 字" to "%d znaki",
        "正在运行的后台任务 (%d)" to "Aktywne zadania w tle (%d)",
        "%d 个问题" to "%d pytania",
        "推送 %d 个未推送的提交" to "Wypchnij %d niewysłane commity",
        "%d 后台" to "%d w tle",
        "%d 项卡住" to "%d zablokowane",
        "%1\$d 项等待 @%2\$s" to "%1\$d czekają na @%2\$s"
    )

    private val arZeroFormats: Map<String, String> = mapOf(
        "工作区共有 %d 个后台任务运行中" to "0 مهام خلفية تعمل في مساحات العمل",
        "共 %d 轮问答步骤" to "0 جولات محادثة",
        "%d 个工作区" to "0 مساحات عمل",
        "展开其余 %d 个会话" to "عرض 0 محادثات أخرى",
        "%d 个会话" to "0 محادثات",
        "%d 个附件" to "0 مرفقات",
        "%d 个话题进行中" to "0 مواضيع مفتوحة",
        "%d 只工蜂" to "0 وكلاء",
        "%d 条消息" to "0 رسائل",
        "共 %d 页 · 按需懒加载" to "0 صفحات · تحميل عند الطلب",
        "需要确认规格 (%d 个问题)" to "يلزم التأكيد (0 أسئلة)",
        "已配置 %d 个服务" to "0 خوادم مهيأة",
        "执行遇到错误 (已重试 %d 次)" to "خطأ في التنفيذ (0 محاولات إعادة)",
        "已完成 %d 项检索与命令操作" to "اكتملت 0 عمليات بحث وأوامر",
        "投递文本与 %d 个文件到…" to "إرسال نص و0 ملفات إلى…",
        "投递 %d 个文件到…" to "إرسال 0 ملفات إلى…",
        "文本与 %d 个文件待投递 · 选择去向" to "نص و0 ملفات جاهزة · اختر الوجهة",
        "代码回退变更 (%d 个文件)" to "تغييرات التراجع عن الكود (0 ملفات)",
        "代码块（%d 行），请在 App 中查看" to "كتلة كود (0 أسطر) — اعرضها في التطبيق",
        "图片轮播（%d 张），请在 App 中查看" to "معرض صور (0 عناصر) — اعرضه في التطبيق",
        "YAML 配置 / 元数据 (%d 行)" to "إعدادات YAML / البيانات الوصفية (0 أسطر)",
        "• %d 步" to "• 0 خطوات",
        "并行启动 %d 个子代理" to "تم تشغيل 0 وكلاء فرعيين بالتوازي",
        "⚡ 已思考并执行 %d 项操作" to "⚡ تم التفكير وتنفيذ 0 إجراءات",
        "展开执行日志 (%d 行)" to "عرض سجلات التنفيذ (0 أسطر)",
        "每 %d 小时" to "كل 0 ساعات",
        "%d 字" to "0 أحرف",
        "正在运行的后台任务 (%d)" to "مهام الخلفية النشطة (0)",
        "%d 个问题" to "0 أسئلة",
        "推送 %d 个未推送的提交" to "Push لـ 0 Commit محلية",
        "%d 后台" to "0 في الخلفية",
        "%d 项卡住" to "0 متوقفة",
        "%1\$d 项等待 @%2\$s" to "0 بانتظار @%2\$s"
    )

    private val arOneFormats: Map<String, String> = mapOf(
        "工作区共有 %d 个后台任务运行中" to "مهمة خلفية واحدة تعمل في مساحات العمل",
        "共 %d 轮问答步骤" to "جولة محادثة واحدة",
        "%d 个工作区" to "مساحة عمل واحدة",
        "展开其余 %d 个会话" to "عرض محادثة أخرى واحدة",
        "%d 个会话" to "محادثة واحدة",
        "%d 个附件" to "مرفق واحد",
        "%d 个话题进行中" to "موضوع واحد مفتوح",
        "%d 只工蜂" to "وكيل واحد",
        "%d 条消息" to "رسالة واحدة",
        "共 %d 页 · 按需懒加载" to "صفحة واحدة · تحميل عند الطلب",
        "需要确认规格 (%d 个问题)" to "يلزم التأكيد (سؤال واحد)",
        "已配置 %d 个服务" to "خادم واحد مهيأ",
        "执行遇到错误 (已重试 %d 次)" to "خطأ في التنفيذ (أُعيدت المحاولة مرة واحدة)",
        "已完成 %d 项检索与命令操作" to "اكتملت عملية بحث أو أمر واحدة",
        "投递文本与 %d 个文件到…" to "إرسال نص وملف واحد إلى…",
        "投递 %d 个文件到…" to "إرسال ملف واحد إلى…",
        "文本与 %d 个文件待投递 · 选择去向" to "نص وملف واحد جاهزان · اختر الوجهة",
        "代码回退变更 (%d 个文件)" to "تغييرات التراجع عن الكود (ملف واحد)",
        "代码块（%d 行），请在 App 中查看" to "كتلة كود (سطر واحد) — اعرضها في التطبيق",
        "图片轮播（%d 张），请在 App 中查看" to "معرض صور (عنصر واحد) — اعرضه في التطبيق",
        "YAML 配置 / 元数据 (%d 行)" to "إعدادات YAML / البيانات الوصفية (سطر واحد)",
        "• %d 步" to "• خطوة واحدة",
        "并行启动 %d 个子代理" to "تم تشغيل وكيل فرعي واحد بالتوازي",
        "⚡ 已思考并执行 %d 项操作" to "⚡ تم التفكير وتنفيذ إجراء واحد",
        "展开执行日志 (%d 行)" to "عرض سجلات التنفيذ (سطر واحد)",
        "每 %d 小时" to "كل ساعة",
        "%d 字" to "حرف واحد",
        "正在运行的后台任务 (%d)" to "مهمة خلفية نشطة (%d)",
        "%d 个问题" to "سؤال واحد",
        "推送 %d 个未推送的提交" to "Push لـ Commit محلي واحد",
        "%d 后台" to "%d في الخلفية",
        "%d 项卡住" to "عنصر واحد متوقف",
        "%1\$d 项等待 @%2\$s" to "عنصر واحد بانتظار @%2\$s"
    )

    private val arTwoFormats: Map<String, String> = mapOf(
        "工作区共有 %d 个后台任务运行中" to "مهمتان خلفيتان تعملان في مساحات العمل",
        "共 %d 轮问答步骤" to "جولتا محادثة",
        "%d 个工作区" to "مساحتا عمل",
        "展开其余 %d 个会话" to "عرض محادثتين أخريين",
        "%d 个会话" to "محادثتان",
        "%d 个附件" to "مرفقان",
        "%d 个话题进行中" to "موضوعان مفتوحان",
        "%d 只工蜂" to "وكيلان",
        "%d 条消息" to "رسالتان",
        "共 %d 页 · 按需懒加载" to "صفحتان · تحميل عند الطلب",
        "需要确认规格 (%d 个问题)" to "يلزم التأكيد (سؤالان)",
        "已配置 %d 个服务" to "خادمان مهيآن",
        "执行遇到错误 (已重试 %d 次)" to "خطأ في التنفيذ (أُعيدت المحاولة مرتين)",
        "已完成 %d 项检索与命令操作" to "اكتملت عمليتا بحث وأوامر",
        "投递文本与 %d 个文件到…" to "إرسال نص وملفين إلى…",
        "投递 %d 个文件到…" to "إرسال ملفين إلى…",
        "文本与 %d 个文件待投递 · 选择去向" to "نص وملفان جاهزان · اختر الوجهة",
        "代码回退变更 (%d 个文件)" to "تغييرات التراجع عن الكود (ملفان)",
        "代码块（%d 行），请在 App 中查看" to "كتلة كود (سطران) — اعرضها في التطبيق",
        "图片轮播（%d 张），请在 App 中查看" to "معرض صور (عنصران) — اعرضه في التطبيق",
        "YAML 配置 / 元数据 (%d 行)" to "إعدادات YAML / البيانات الوصفية (سطران)",
        "• %d 步" to "• خطوتان",
        "并行启动 %d 个子代理" to "تم تشغيل وكيلين فرعيين بالتوازي",
        "⚡ 已思考并执行 %d 项操作" to "⚡ تم التفكير وتنفيذ إجراءين",
        "展开执行日志 (%d 行)" to "عرض سجلات التنفيذ (سطران)",
        "每 %d 小时" to "كل ساعتين",
        "%d 字" to "حرفان",
        "正在运行的后台任务 (%d)" to "مهمتان خلفيتان نشطتان (%d)",
        "%d 个问题" to "سؤالان",
        "推送 %d 个未推送的提交" to "Push لـ 2 Commit محليين",
        "%d 后台" to "%d في الخلفية",
        "%d 项卡住" to "عنصران متوقفان",
        "%1\$d 项等待 @%2\$s" to "عنصران بانتظار @%2\$s"
    )

    private val arFewFormats: Map<String, String> = mapOf(
        "工作区共有 %d 个后台任务运行中" to "%d مهام خلفية تعمل في مساحات العمل",
        "共 %d 轮问答步骤" to "%d جولات محادثة",
        "%d 个工作区" to "%d مساحات عمل",
        "展开其余 %d 个会话" to "عرض %d محادثات أخرى",
        "%d 个会话" to "%d محادثات",
        "%d 个附件" to "%d مرفقات",
        "%d 个话题进行中" to "%d مواضيع مفتوحة",
        "%d 只工蜂" to "%d وكلاء",
        "%d 条消息" to "%d رسائل",
        "共 %d 页 · 按需懒加载" to "%d صفحات · تحميل عند الطلب",
        "需要确认规格 (%d 个问题)" to "يلزم التأكيد (%d أسئلة)",
        "已配置 %d 个服务" to "%d خوادم مهيأة",
        "执行遇到错误 (已重试 %d 次)" to "خطأ في التنفيذ (أُعيدت المحاولة %d مرات)",
        "已完成 %d 项检索与命令操作" to "اكتملت %d عمليات بحث وأوامر",
        "投递文本与 %d 个文件到…" to "إرسال نص و%d ملفات إلى…",
        "投递 %d 个文件到…" to "إرسال %d ملفات إلى…",
        "文本与 %d 个文件待投递 · 选择去向" to "نص و%d ملفات جاهزة · اختر الوجهة",
        "代码回退变更 (%d 个文件)" to "تغييرات التراجع عن الكود (%d ملفات)",
        "代码块（%d 行），请在 App 中查看" to "كتلة كود (%d أسطر) — اعرضها في التطبيق",
        "图片轮播（%d 张），请在 App 中查看" to "معرض صور (%d عناصر) — اعرضه في التطبيق",
        "YAML 配置 / 元数据 (%d 行)" to "إعدادات YAML / البيانات الوصفية (%d أسطر)",
        "• %d 步" to "• %d خطوات",
        "并行启动 %d 个子代理" to "تم تشغيل %d وكلاء فرعيين بالتوازي",
        "⚡ 已思考并执行 %d 项操作" to "⚡ تم التفكير وتنفيذ %d إجراءات",
        "展开执行日志 (%d 行)" to "عرض سجلات التنفيذ (%d أسطر)",
        "每 %d 小时" to "كل %d ساعات",
        "%d 字" to "%d أحرف",
        "正在运行的后台任务 (%d)" to "مهام خلفية نشطة (%d)",
        "%d 个问题" to "%d أسئلة",
        "推送 %d 个未推送的提交" to "Push لـ %d Commit محلية",
        "%d 后台" to "%d في الخلفية",
        "%d 项卡住" to "%d عناصر متوقفة",
        "%1\$d 项等待 @%2\$s" to "%1\$d عناصر بانتظار @%2\$s"
    )

    private val arManyFormats: Map<String, String> = mapOf(
        "工作区共有 %d 个后台任务运行中" to "%d مهمة خلفية تعمل في مساحات العمل",
        "共 %d 轮问答步骤" to "%d جولة محادثة",
        "%d 个工作区" to "%d مساحة عمل",
        "展开其余 %d 个会话" to "عرض %d محادثة أخرى",
        "%d 个会话" to "%d محادثة",
        "%d 个附件" to "%d مرفقاً",
        "%d 个话题进行中" to "%d موضوعاً مفتوحاً",
        "%d 只工蜂" to "%d وكيلاً",
        "%d 条消息" to "%d رسالة",
        "共 %d 页 · 按需懒加载" to "%d صفحة · تحميل عند الطلب",
        "需要确认规格 (%d 个问题)" to "يلزم التأكيد (%d سؤالاً)",
        "已配置 %d 个服务" to "%d خادماً مهيأً",
        "执行遇到错误 (已重试 %d 次)" to "خطأ في التنفيذ (أُعيدت المحاولة %d مرة)",
        "已完成 %d 项检索与命令操作" to "اكتملت %d عملية بحث وأمر",
        "投递文本与 %d 个文件到…" to "إرسال نص و%d ملفاً إلى…",
        "投递 %d 个文件到…" to "إرسال %d ملفاً إلى…",
        "文本与 %d 个文件待投递 · 选择去向" to "نص و%d ملفاً جاهزة · اختر الوجهة",
        "代码回退变更 (%d 个文件)" to "تغييرات التراجع عن الكود (%d ملفاً)",
        "代码块（%d 行），请在 App 中查看" to "كتلة كود (%d سطراً) — اعرضها في التطبيق",
        "图片轮播（%d 张），请在 App 中查看" to "معرض صور (%d عنصراً) — اعرضه في التطبيق",
        "YAML 配置 / 元数据 (%d 行)" to "إعدادات YAML / البيانات الوصفية (%d سطراً)",
        "• %d 步" to "• %d خطوة",
        "并行启动 %d 个子代理" to "تم تشغيل %d وكيلاً فرعياً بالتوازي",
        "⚡ 已思考并执行 %d 项操作" to "⚡ تم التفكير وتنفيذ %d إجراءً",
        "展开执行日志 (%d 行)" to "عرض سجلات التنفيذ (%d سطراً)",
        "每 %d 小时" to "كل %d ساعة",
        "%d 字" to "%d حرفاً",
        "正在运行的后台任务 (%d)" to "مهام خلفية نشطة (%d)",
        "%d 个问题" to "%d سؤالاً",
        "推送 %d 个未推送的提交" to "Push لـ %d Commit محلياً",
        "%d 后台" to "%d في الخلفية",
        "%d 项卡住" to "%d عنصراً متوقفاً",
        "%1\$d 项等待 @%2\$s" to "%1\$d عنصراً بانتظار @%2\$s"
    )

    private val arOtherFormats: Map<String, String> = mapOf(
        "工作区共有 %d 个后台任务运行中" to "%d مهمة خلفية تعمل في مساحات العمل",
        "共 %d 轮问答步骤" to "%d جولة محادثة",
        "%d 个工作区" to "%d مساحة عمل",
        "展开其余 %d 个会话" to "عرض %d محادثة أخرى",
        "%d 个会话" to "%d محادثة",
        "%d 个附件" to "%d مرفق",
        "%d 个话题进行中" to "%d موضوع مفتوح",
        "%d 只工蜂" to "%d وكيل",
        "%d 条消息" to "%d رسالة",
        "共 %d 页 · 按需懒加载" to "%d صفحة · تحميل عند الطلب",
        "需要确认规格 (%d 个问题)" to "يلزم التأكيد (%d سؤال)",
        "已配置 %d 个服务" to "%d خادم مهيأ",
        "执行遇到错误 (已重试 %d 次)" to "خطأ في التنفيذ (أُعيدت المحاولة %d مرة)",
        "已完成 %d 项检索与命令操作" to "اكتملت %d عملية بحث وأمر",
        "投递文本与 %d 个文件到…" to "إرسال نص و%d ملف إلى…",
        "投递 %d 个文件到…" to "إرسال %d ملف إلى…",
        "文本与 %d 个文件待投递 · 选择去向" to "نص و%d ملف جاهزة · اختر الوجهة",
        "代码回退变更 (%d 个文件)" to "تغييرات التراجع عن الكود (%d ملف)",
        "代码块（%d 行），请在 App 中查看" to "كتلة كود (%d سطر) — اعرضها في التطبيق",
        "图片轮播（%d 张），请在 App 中查看" to "معرض صور (%d عنصر) — اعرضه في التطبيق",
        "YAML 配置 / 元数据 (%d 行)" to "إعدادات YAML / البيانات الوصفية (%d سطر)",
        "• %d 步" to "• %d خطوة",
        "并行启动 %d 个子代理" to "تم تشغيل %d وكيل فرعي بالتوازي",
        "⚡ 已思考并执行 %d 项操作" to "⚡ تم التفكير وتنفيذ %d إجراء",
        "展开执行日志 (%d 行)" to "عرض سجلات التنفيذ (%d سطر)",
        "每 %d 小时" to "كل %d ساعة",
        "%d 字" to "%d حرف",
        "正在运行的后台任务 (%d)" to "مهام خلفية نشطة (%d)",
        "%d 个问题" to "%d سؤال",
        "推送 %d 个未推送的提交" to "Push لـ %d Commit محلي",
        "%d 后台" to "%d في الخلفية",
        "%d 项卡住" to "%d عنصر متوقف",
        "%1\$d 项等待 @%2\$s" to "%1\$d عنصر بانتظار @%2\$s"
    )

    private val ukOneFormats: Map<String, String> = mapOf(
        "工作区共有 %d 个后台任务运行中" to "%d фонове завдання в робочих просторах",
        "共 %d 轮问答步骤" to "%d раунд діалогу",
        "%d 个工作区" to "%d робочий простір",
        "展开其余 %d 个会话" to "Показати ще %d",
        "%d 个会话" to "%d чат",
        "%d 个附件" to "%d вкладення",
        "%d 个话题进行中" to "%d відкрита тема",
        "%d 只工蜂" to "%d бджола",
        "%d 条消息" to "%d повідомлення",
        "共 %d 页 · 按需懒加载" to "%d стор. · завантаження за запитом",
        "需要确认规格 (%d 个问题)" to "Потрібне підтвердження (%d питання)",
        "已配置 %d 个服务" to "Налаштовано %d сервер",
        "执行遇到错误 (已重试 %d 次)" to "Помилка виконання (повторено %d раз)",
        "已完成 %d 项检索与命令操作" to "Виконано %d операцію",
        "投递文本与 %d 个文件到…" to "Надіслати текст і %d файл до…",
        "投递 %d 个文件到…" to "Надіслати %d файл до…",
        "文本与 %d 个文件待投递 · 选择去向" to "Текст і %d файл готові · Оберіть призначення",
        "代码回退变更 (%d 个文件)" to "Відкат змін коду (%d файл)",
        "代码块（%d 行），请在 App 中查看" to "Блок коду (%d рядок) — переглянути в застосунку",
        "图片轮播（%d 张），请在 App 中查看" to "Карусель зображень (%d шт.) — переглянути в застосунку",
        "YAML 配置 / 元数据 (%d 行)" to "YAML / метадані (%d рядок)",
        "• %d 步" to "• %d крок",
        "并行启动 %d 个子代理" to "Запущено %d субагента паралельно",
        "⚡ 已思考并执行 %d 项操作" to "⚡ Обмірковано та виконано %d дію",
        "展开执行日志 (%d 行)" to "Показати журнал (%d рядок)",
        "每 %d 小时" to "Кожну %d годину",
        "%d 字" to "%d симв.",
        "正在运行的后台任务 (%d)" to "Фонове завдання (%d)",
        "%d 个问题" to "%d питання",
        "推送 %d 个未推送的提交" to "Надіслати %d коміт",
        "%d 后台" to "%d у фоні",
        "%d 项卡住" to "%d зависло",
        "%1\$d 项等待 @%2\$s" to "%1\$d чекає на @%2\$s"
    )

    private val ukFewFormats: Map<String, String> = mapOf(
        "工作区共有 %d 个后台任务运行中" to "%d фонові завдання в робочих просторах",
        "共 %d 轮问答步骤" to "%d раунди діалогу",
        "%d 个工作区" to "%d робочі простори",
        "展开其余 %d 个会话" to "Показати ще %d",
        "%d 个会话" to "%d чати",
        "%d 个附件" to "%d вкладення",
        "%d 个话题进行中" to "%d відкриті теми",
        "%d 只工蜂" to "%d бджоли",
        "%d 条消息" to "%d повідомлення",
        "共 %d 页 · 按需懒加载" to "%d стор. · завантаження за запитом",
        "需要确认规格 (%d 个问题)" to "Потрібне підтвердження (%d питання)",
        "已配置 %d 个服务" to "Налаштовано %d сервери",
        "执行遇到错误 (已重试 %d 次)" to "Помилка виконання (повторено %d рази)",
        "已完成 %d 项检索与命令操作" to "Виконано %d операції",
        "投递文本与 %d 个文件到…" to "Надіслати текст і %d файли до…",
        "投递 %d 个文件到…" to "Надіслати %d файли до…",
        "文本与 %d 个文件待投递 · 选择去向" to "Текст і %d файли готові · Оберіть призначення",
        "代码回退变更 (%d 个文件)" to "Відкат змін коду (%d файли)",
        "代码块（%d 行），请在 App 中查看" to "Блок коду (%d рядки) — переглянути в застосунку",
        "图片轮播（%d 张），请在 App 中查看" to "Карусель зображень (%d шт.) — переглянути в застосунку",
        "YAML 配置 / 元数据 (%d 行)" to "YAML / метадані (%d рядки)",
        "• %d 步" to "• %d кроки",
        "并行启动 %d 个子代理" to "Запущено %d субагентів паралельно",
        "⚡ 已思考并执行 %d 项操作" to "⚡ Обмірковано та виконано %d дії",
        "展开执行日志 (%d 行)" to "Показати журнал (%d рядки)",
        "每 %d 小时" to "Кожні %d години",
        "%d 字" to "%d симв.",
        "正在运行的后台任务 (%d)" to "Фонові завдання (%d)",
        "%d 个问题" to "%d питання",
        "推送 %d 个未推送的提交" to "Надіслати %d коміти",
        "%d 后台" to "%d у фоні",
        "%d 项卡住" to "%d зависли",
        "%1\$d 项等待 @%2\$s" to "%1\$d чекають на @%2\$s"
    )

    private val heOneFormats: Map<String, String> = mapOf(
        "工作区共有 %d 个后台任务运行中" to "משימת רקע אחת פעילה בסביבות העבודה",
        "共 %d 轮问答步骤" to "סבב שיחה אחד",
        "%d 个工作区" to "סביבת עבודה אחת",
        "展开其余 %d 个会话" to "הצגת שיחה נוספת אחת",
        "%d 个会话" to "שיחה אחת",
        "%d 个附件" to "קובץ מצורף אחד",
        "%d 个话题进行中" to "נושא פתוח אחד",
        "%d 只工蜂" to "סוכן אחד",
        "%d 条消息" to "הודעה אחת",
        "共 %d 页 · 按需懒加载" to "עמוד אחד · טעינה לפי דרישה",
        "需要确认规格 (%d 个问题)" to "נדרש אישור (שאלה אחת)",
        "已配置 %d 个服务" to "שרת אחד מוגדר",
        "执行遇到错误 (已重试 %d 次)" to "שגיאת ביצוע (נוסה שוב פעם אחת)",
        "已完成 %d 项检索与命令操作" to "הושלמה פעולת חיפוש או פקודה אחת",
        "投递文本与 %d 个文件到…" to "שליחת טקסט וקובץ אחד אל…",
        "投递 %d 个文件到…" to "שליחת קובץ אחד אל…",
        "文本与 %d 个文件待投递 · 选择去向" to "טקסט וקובץ אחד מוכנים · בחירת יעד",
        "代码回退变更 (%d 个文件)" to "שינויי שחזור קוד (קובץ אחד)",
        "代码块（%d 行），请在 App 中查看" to "בלוק קוד (שורה אחת) — לצפייה באפליקציה",
        "图片轮播（%d 张），请在 App 中查看" to "קרוסלת תמונות (פריט אחד) — לצפייה באפליקציה",
        "YAML 配置 / 元数据 (%d 行)" to "הגדרות YAML / מטא-נתונים (שורה אחת)",
        "• %d 步" to "• שלב אחד",
        "并行启动 %d 个子代理" to "הופעל תת-סוכן אחד במקביל",
        "⚡ 已思考并执行 %d 项操作" to "⚡ בוצעו חשיבה ופעולה אחת",
        "展开执行日志 (%d 行)" to "הצגת יומני ביצוע (שורה אחת)",
        "每 %d 小时" to "כל שעה",
        "%d 字" to "תו אחד",
        "正在运行的后台任务 (%d)" to "משימת רקע פעילה (%d)",
        "%d 个问题" to "שאלה אחת",
        "推送 %d 个未推送的提交" to "דחיפת commit אחד מקומי",
        "%d 后台" to "%d ברקע",
        "%d 项卡住" to "פריט אחד תקוע",
        "%1\$d 项等待 @%2\$s" to "פריט אחד ממתין ל-@%2\$s"
    )

    private val heTwoFormats: Map<String, String> = mapOf(
        "执行遇到错误 (已重试 %d 次)" to "שגיאת ביצוע (נוסה שוב פעמיים)",
        "每 %d 小时" to "כל שעתיים"
    )

    fun format(chinese: String, vararg args: Any): String {
        val primaryCount = if (args.isNotEmpty()) (args[0] as? Number)?.toLong() else null
        val isSingular = primaryCount == 1L
        val isFrSingular = primaryCount == 1L || (primaryCount == 0L && chinese != "每 %d 小时")
        val lang = currentLang
        val translated = when {
            isSingular && lang == AppLang.EN -> enSingularFormats[chinese] ?: t(chinese)
            isSingular && lang == AppLang.PT_BR -> ptBRSingularFormats[chinese] ?: t(chinese)
            isSingular && lang == AppLang.ES -> esSingularFormats[chinese] ?: t(chinese)
            isSingular && lang == AppLang.DE -> deSingularFormats[chinese] ?: t(chinese)
            isFrSingular && lang == AppLang.FR -> frSingularFormats[chinese] ?: t(chinese)
            isSingular && lang == AppLang.IT -> itSingularFormats[chinese] ?: t(chinese)
            primaryCount != null && lang == AppLang.PL -> {
                val absN = kotlin.math.abs(primaryCount)
                val mod100 = absN % 100
                val mod10 = absN % 10
                when {
                    absN == 1L -> plOneFormats[chinese] ?: t(chinese)
                    mod10 in 2L..4L && mod100 !in 12L..14L -> plFewFormats[chinese] ?: t(chinese)
                    else -> t(chinese)
                }
            }
            primaryCount != null && lang == AppLang.RU -> {
                val absN = kotlin.math.abs(primaryCount)
                val mod100 = absN % 100
                val mod10 = absN % 10
                when {
                    mod10 == 1L && mod100 != 11L -> ruOneFormats[chinese] ?: t(chinese)
                    mod10 in 2L..4L && mod100 !in 12L..14L -> ruFewFormats[chinese] ?: t(chinese)
                    else -> t(chinese)
                }
            }
            primaryCount != null && lang == AppLang.UK -> {
                val absN = kotlin.math.abs(primaryCount)
                val mod100 = absN % 100
                val mod10 = absN % 10
                when {
                    mod10 == 1L && mod100 != 11L -> ukOneFormats[chinese] ?: t(chinese)
                    mod10 in 2L..4L && mod100 !in 12L..14L -> ukFewFormats[chinese] ?: t(chinese)
                    else -> t(chinese)
                }
            }
            primaryCount != null && lang == AppLang.HE -> {
                val absN = kotlin.math.abs(primaryCount)
                when (absN) {
                    1L -> heOneFormats[chinese] ?: t(chinese)
                    2L -> heTwoFormats[chinese] ?: t(chinese)
                    else -> t(chinese)
                }
            }
            primaryCount != null && lang == AppLang.AR -> {
                val absN = kotlin.math.abs(primaryCount)
                val mod100 = absN % 100L
                when {
                    absN == 0L -> arZeroFormats[chinese] ?: t(chinese)
                    absN == 1L -> arOneFormats[chinese] ?: t(chinese)
                    absN == 2L -> arTwoFormats[chinese] ?: t(chinese)
                    mod100 in 3L..10L -> arFewFormats[chinese] ?: t(chinese)
                    mod100 in 11L..99L -> arManyFormats[chinese] ?: t(chinese)
                    else -> arOtherFormats[chinese] ?: t(chinese)
                }
            }
            else -> t(chinese)
        }
        return if (args.isNotEmpty()) {
            val fmtLocale = when (lang) {
                AppLang.ZH -> Locale.SIMPLIFIED_CHINESE
                AppLang.ZH_HANT -> Locale.TRADITIONAL_CHINESE
                AppLang.JA -> Locale.JAPANESE
                AppLang.TR -> TURKISH_LOCALE
                AppLang.VI -> VIETNAMESE_LOCALE
                AppLang.KO -> Locale.KOREA
                AppLang.PT_BR -> PORTUGUESE_BR_LOCALE
                AppLang.RU -> RUSSIAN_LOCALE
                AppLang.ES -> SPANISH_LOCALE
                AppLang.DE -> GERMAN_LOCALE
                AppLang.FR -> FRENCH_LOCALE
                AppLang.ID -> INDONESIAN_LOCALE
                AppLang.TH -> THAI_LOCALE
                AppLang.IT -> ITALIAN_LOCALE
                AppLang.PL -> POLISH_LOCALE
                AppLang.AR -> ARABIC_LOCALE
                AppLang.UK -> UKRAINIAN_LOCALE
                AppLang.HE -> HEBREW_LOCALE
                AppLang.MS -> MALAY_LOCALE
                AppLang.EN -> Locale.US
            }
            try {
                String.format(fmtLocale, translated, *args)
            } catch (_: Exception) {
                translated
            }
        } else {
            translated
        }
    }
}

/** 扩展属性：返回跟随系统语言的本地化文本。 */
val String.loc: String
    get() = L10n.t(this)

/** 扩展函数：带格式化参数的本地化文本。 */
fun String.loc(vararg args: Any): String = L10n.format(this, *args)
