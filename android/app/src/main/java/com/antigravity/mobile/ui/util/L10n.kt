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

    private fun prewarmLangAndFallbackLocked(lang: AppLang) {
        val targets = if (lang != AppLang.ZH && lang != AppLang.EN) {
            listOf(lang, AppLang.EN)
        } else {
            listOf(lang)
        }
        for (target in targets) {
            val code = assetCodeFor(target) ?: continue
            val hasOverride = code in overrideCodes
            if (hasOverride || !loadedDicts.containsKey(target)) {
                loadDictFor(target, forceReload = hasOverride)
            }
        }
    }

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
            prewarmLangAndFallbackLocked(currentLang)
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
            prewarmLangAndFallbackLocked(currentLang)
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
        return try {
            Json.decodeFromString<Map<String, String>>(raw)
        } catch (_: Exception) {
            val root = Json.parseToJsonElement(raw) as? JsonObject ?: return emptyMap()
            val map = HashMap<String, String>(root.size + 16)
            for ((k, v) in root) {
                val str = runCatching { v.jsonPrimitive.contentOrNull }.getOrNull() ?: continue
                map[k] = str
            }
            map
        }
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
            clean == "en" || clean.startsWith("en-") -> "en"
            clean == "ja" || clean.startsWith("ja-") -> "ja"
            clean == "tr" || clean.startsWith("tr-") -> "tr"
            clean == "vi" || clean.startsWith("vi-") || clean == "vn" -> "vi"
            clean == "ko" || clean.startsWith("ko-") || clean == "kr" -> "ko"
            clean == "pt" || clean.startsWith("pt-") -> "pt-BR"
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
            clean in setOf("zh-hant", "zh-tw", "zh-hk", "zh-mo", "hant", "traditional") ||
                clean.startsWith("zh-hant-") || clean.startsWith("zh-tw-") ||
                clean.startsWith("zh-hk-") || clean.startsWith("zh-mo-") -> "zh-Hant"
            clean == "zh" || clean.startsWith("zh-") -> "zh"
            else -> "system"
        }
    }

    fun setLanguagePreference(pref: String) {
        val normalized = normalizePref(pref)
        languagePref = normalized
        resolvedLangCache = null
        _currentLangFlow.value = normalized
        prewarmCurrentLangAsync()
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

    fun usesIdeographicComma(lang: AppLang = currentLang): Boolean =
        lang == AppLang.ZH || lang == AppLang.ZH_HANT || lang == AppLang.JA

    val usesIdeographicComma: Boolean
        get() = usesIdeographicComma(currentLang)

    internal data class PatternRule(
        val regex: Regex,
        val transform: (MatchResult) -> String
    )

    fun ruPlural(n: Int, one: String, few: String, many: String): String =
        L10nPatternRules.ruPlural(n, one, few, many)

    fun ruPlural(n: String, one: String, few: String, many: String): String =
        L10nPatternRules.ruPlural(n, one, few, many)

    fun esPlural(n: Int, singular: String, plural: String): String =
        L10nPatternRules.esPlural(n, singular, plural)

    fun esPlural(n: String, singular: String, plural: String): String =
        L10nPatternRules.esPlural(n, singular, plural)

    fun frPlural(n: Int, singular: String, plural: String): String =
        L10nPatternRules.frPlural(n, singular, plural)

    fun frPlural(n: String, singular: String, plural: String): String =
        L10nPatternRules.frPlural(n, singular, plural)

    fun itPlural(n: Int, singular: String, plural: String): String =
        L10nPatternRules.itPlural(n, singular, plural)

    fun itPlural(n: String, singular: String, plural: String): String =
        L10nPatternRules.itPlural(n, singular, plural)

    fun plPlural(n: Int, one: String, few: String, many: String): String =
        L10nPatternRules.plPlural(n, one, few, many)

    fun plPlural(n: String, one: String, few: String, many: String): String =
        L10nPatternRules.plPlural(n, one, few, many)

    fun arPlural(
        n: Long,
        zero: String,
        one: String,
        two: String,
        few: String,
        many: String,
        other: String
    ): String = L10nPatternRules.arPlural(n, zero, one, two, few, many, other)

    fun arPlural(
        n: Int,
        zero: String,
        one: String,
        two: String,
        few: String,
        many: String,
        other: String
    ): String = L10nPatternRules.arPlural(n, zero, one, two, few, many, other)

    fun ukPlural(n: Int, one: String, few: String, many: String): String =
        L10nPatternRules.ukPlural(n, one, few, many)

    fun ukPlural(n: String, one: String, few: String, many: String): String =
        L10nPatternRules.ukPlural(n, one, few, many)

    fun hePlural(n: Long, one: String, two: String, other: String): String =
        L10nPatternRules.hePlural(n, one, two, other)

    fun hePlural(n: Int, one: String, two: String, other: String): String =
        L10nPatternRules.hePlural(n, one, two, other)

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
        AppLang.EN -> L10nPatternRules.patternRulesEn.size
        AppLang.JA -> L10nPatternRules.patternRulesJa.size
        AppLang.TR -> L10nPatternRules.patternRulesTr.size
        AppLang.VI -> L10nPatternRules.patternRulesVi.size
        AppLang.KO -> L10nPatternRules.patternRulesKo.size
        AppLang.PT_BR -> L10nPatternRules.patternRulesPtBR.size
        AppLang.RU -> L10nPatternRules.patternRulesRu.size
        AppLang.ES -> L10nPatternRules.patternRulesEs.size
        AppLang.DE -> L10nPatternRules.patternRulesDe.size
        AppLang.FR -> L10nPatternRules.patternRulesFr.size
        AppLang.ID -> L10nPatternRules.patternRulesId.size
        AppLang.TH -> L10nPatternRules.patternRulesTh.size
        AppLang.IT -> L10nPatternRules.patternRulesIt.size
        AppLang.PL -> L10nPatternRules.patternRulesPl.size
        AppLang.AR -> L10nPatternRules.patternRulesAr.size
        AppLang.UK -> L10nPatternRules.patternRulesUk.size
        AppLang.HE -> L10nPatternRules.patternRulesHe.size
        AppLang.MS -> L10nPatternRules.patternRulesMs.size
        AppLang.ZH_HANT -> L10nPatternRules.patternRulesZhHant.size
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
                lookupIn(chinese, zhHantDict ?: loadDictFor(AppLang.ZH_HANT), zhHantRules ?: L10nPatternRules.patternRulesZhHant)?.let { return it }
                return chinese
            }
            AppLang.JA -> lookupIn(chinese, jaDict ?: loadDictFor(AppLang.JA), jaRules ?: L10nPatternRules.patternRulesJa)?.let { return it }
            AppLang.TR -> lookupIn(chinese, trDict ?: loadDictFor(AppLang.TR), trRules ?: L10nPatternRules.patternRulesTr)?.let { return it }
            AppLang.VI -> lookupIn(chinese, viDict ?: loadDictFor(AppLang.VI), viRules ?: L10nPatternRules.patternRulesVi)?.let { return it }
            AppLang.KO -> lookupIn(chinese, koDict ?: loadDictFor(AppLang.KO), koRules ?: L10nPatternRules.patternRulesKo)?.let { return it }
            AppLang.PT_BR -> lookupIn(chinese, ptBRDict ?: loadDictFor(AppLang.PT_BR), ptBRRules ?: L10nPatternRules.patternRulesPtBR)?.let { return it }
            AppLang.RU -> lookupIn(chinese, ruDict ?: loadDictFor(AppLang.RU), ruRules ?: L10nPatternRules.patternRulesRu)?.let { return it }
            AppLang.ES -> lookupIn(chinese, esDict ?: loadDictFor(AppLang.ES), esRules ?: L10nPatternRules.patternRulesEs)?.let { return it }
            AppLang.DE -> lookupIn(chinese, deDict ?: loadDictFor(AppLang.DE), deRules ?: L10nPatternRules.patternRulesDe)?.let { return it }
            AppLang.FR -> lookupIn(chinese, frDict ?: loadDictFor(AppLang.FR), frRules ?: L10nPatternRules.patternRulesFr)?.let { return it }
            AppLang.ID -> lookupIn(chinese, idDict ?: loadDictFor(AppLang.ID), idRules ?: L10nPatternRules.patternRulesId)?.let { return it }
            AppLang.TH -> lookupIn(chinese, thDict ?: loadDictFor(AppLang.TH), thRules ?: L10nPatternRules.patternRulesTh)?.let { return it }
            AppLang.IT -> lookupIn(chinese, itDict ?: loadDictFor(AppLang.IT), itRules ?: L10nPatternRules.patternRulesIt)?.let { return it }
            AppLang.PL -> lookupIn(chinese, plDict ?: loadDictFor(AppLang.PL), plRules ?: L10nPatternRules.patternRulesPl)?.let { return it }
            AppLang.AR -> lookupIn(chinese, arDict ?: loadDictFor(AppLang.AR), arRules ?: L10nPatternRules.patternRulesAr)?.let { return it }
            AppLang.UK -> lookupIn(chinese, ukDict ?: loadDictFor(AppLang.UK), ukRules ?: L10nPatternRules.patternRulesUk)?.let { return it }
            AppLang.HE -> lookupIn(chinese, heDict ?: loadDictFor(AppLang.HE), heRules ?: L10nPatternRules.patternRulesHe)?.let { return it }
            AppLang.MS -> lookupIn(chinese, msDict ?: loadDictFor(AppLang.MS), msRules ?: L10nPatternRules.patternRulesMs)?.let { return it }
            AppLang.EN, AppLang.ZH -> Unit
        }
        // English-first fallback: EN and any untranslated non-Chinese key/pattern fall back to English, never Chinese.
        lookupIn(chinese, loadDictFor(AppLang.EN), L10nPatternRules.patternRulesEn)?.let { return it }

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

    fun format(chinese: String, vararg args: Any): String {
        val primaryCount = if (args.isNotEmpty()) (args[0] as? Number)?.toLong() else null
        val isSingular = primaryCount == 1L
        val isFrSingular = primaryCount == 1L || (primaryCount == 0L && chinese != "每 %d 小时")
        val lang = currentLang
        val translated = when {
            isSingular && lang == AppLang.EN -> L10nPluralFormats.enSingularFormats[chinese] ?: t(chinese)
            isSingular && lang == AppLang.PT_BR -> L10nPluralFormats.ptBRSingularFormats[chinese] ?: t(chinese)
            isSingular && lang == AppLang.ES -> L10nPluralFormats.esSingularFormats[chinese] ?: t(chinese)
            isSingular && lang == AppLang.DE -> L10nPluralFormats.deSingularFormats[chinese] ?: t(chinese)
            isFrSingular && lang == AppLang.FR -> L10nPluralFormats.frSingularFormats[chinese] ?: t(chinese)
            isSingular && lang == AppLang.IT -> L10nPluralFormats.itSingularFormats[chinese] ?: t(chinese)
            primaryCount != null && lang == AppLang.PL -> {
                val absN = kotlin.math.abs(primaryCount)
                val mod100 = absN % 100
                val mod10 = absN % 10
                when {
                    absN == 1L -> L10nPluralFormats.plOneFormats[chinese] ?: t(chinese)
                    mod10 in 2L..4L && mod100 !in 12L..14L -> L10nPluralFormats.plFewFormats[chinese] ?: t(chinese)
                    else -> t(chinese)
                }
            }
            primaryCount != null && lang == AppLang.RU -> {
                val absN = kotlin.math.abs(primaryCount)
                val mod100 = absN % 100
                val mod10 = absN % 10
                when {
                    mod10 == 1L && mod100 != 11L -> L10nPluralFormats.ruOneFormats[chinese] ?: t(chinese)
                    mod10 in 2L..4L && mod100 !in 12L..14L -> L10nPluralFormats.ruFewFormats[chinese] ?: t(chinese)
                    else -> t(chinese)
                }
            }
            primaryCount != null && lang == AppLang.UK -> {
                val absN = kotlin.math.abs(primaryCount)
                val mod100 = absN % 100
                val mod10 = absN % 10
                when {
                    mod10 == 1L && mod100 != 11L -> L10nPluralFormats.ukOneFormats[chinese] ?: t(chinese)
                    mod10 in 2L..4L && mod100 !in 12L..14L -> L10nPluralFormats.ukFewFormats[chinese] ?: t(chinese)
                    else -> t(chinese)
                }
            }
            primaryCount != null && lang == AppLang.HE -> {
                val absN = kotlin.math.abs(primaryCount)
                when (absN) {
                    1L -> L10nPluralFormats.heOneFormats[chinese] ?: t(chinese)
                    2L -> L10nPluralFormats.heTwoFormats[chinese] ?: t(chinese)
                    else -> t(chinese)
                }
            }
            primaryCount != null && lang == AppLang.AR -> {
                val absN = kotlin.math.abs(primaryCount)
                val mod100 = absN % 100L
                when {
                    absN == 0L -> L10nPluralFormats.arZeroFormats[chinese] ?: t(chinese)
                    absN == 1L -> L10nPluralFormats.arOneFormats[chinese] ?: t(chinese)
                    absN == 2L -> L10nPluralFormats.arTwoFormats[chinese] ?: t(chinese)
                    mod100 in 3L..10L -> L10nPluralFormats.arFewFormats[chinese] ?: t(chinese)
                    mod100 in 11L..99L -> L10nPluralFormats.arManyFormats[chinese] ?: t(chinese)
                    else -> L10nPluralFormats.arOtherFormats[chinese] ?: t(chinese)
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

    /**
     * 返回与当前应用语言对应的 GitHub 部署指南 README 链接：
     * 英文指向仓库默认首页 `#readme`，其余 19 语种直达各自本地化 `README_<LOCALE>.md`。
     */
    fun githubReadmeUrl(lang: AppLang = currentLang): String = when (lang) {
        AppLang.EN -> "https://github.com/GHSaiMo/antigravity-mobile#readme"
        AppLang.ZH -> "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_ZH.md"
        AppLang.ZH_HANT -> "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_ZH_HANT.md"
        AppLang.JA -> "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_JA.md"
        AppLang.TR -> "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_TR.md"
        AppLang.VI -> "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_VI.md"
        AppLang.KO -> "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_KO.md"
        AppLang.PT_BR -> "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_PT_BR.md"
        AppLang.RU -> "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_RU.md"
        AppLang.ES -> "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_ES.md"
        AppLang.DE -> "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_DE.md"
        AppLang.FR -> "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_FR.md"
        AppLang.ID -> "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_ID.md"
        AppLang.TH -> "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_TH.md"
        AppLang.IT -> "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_IT.md"
        AppLang.PL -> "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_PL.md"
        AppLang.AR -> "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_AR.md"
        AppLang.UK -> "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_UK.md"
        AppLang.HE -> "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_HE.md"
        AppLang.MS -> "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_MS.md"
    }
}

/** 扩展属性：返回跟随系统语言的本地化文本。 */
val String.loc: String
    get() = L10n.t(this)

/** 扩展函数：带格式化参数的本地化文本。 */
fun String.loc(vararg args: Any): String = L10n.format(this, *args)
