package com.antigravity.mobile.ui.util

import android.content.Context
import java.io.File
import java.util.Locale
import java.util.concurrent.ConcurrentHashMap
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonPrimitive

/**
 * 全局统一本地化引擎，支持简体中文 / 繁體中文 / 英文 / 日语 / 土耳其语 / 越南语 / 韩语 / 巴西葡萄牙语并跟随系统语言。
 * 规则：zh-Hant / zh-TW / zh-HK / zh-MO -> 繁體中文；其余 zh* -> 简体中文；ja* -> 日语；tr* -> 土耳其语；
 * vi* -> 越南语；ko* -> 韩语；pt* -> 巴西葡萄牙语；其余所有语言 -> 英文。
 *
 * 翻译字典已与 Kotlin 代码解耦，按语种存放于 `assets/i18n/<lang>.json`，运行时仅按需加载当前生效语种
 * （简体中文零 IO；其余语种懒加载单文件，并预留 `filesDir/i18n/<lang>.json` 本地覆盖层以支持未来按需热更新）。
 */
object L10n {
    enum class AppLang { ZH, ZH_HANT, EN, JA, TR, VI, KO, PT_BR }

    private val TURKISH_LOCALE: Locale = Locale.forLanguageTag("tr")
    private val VIETNAMESE_LOCALE: Locale = Locale.forLanguageTag("vi-VN")
    private val PORTUGUESE_BR_LOCALE: Locale = Locale.forLanguageTag("pt-BR")

    @Volatile
    private var appContext: Context? = null

    @Volatile
    private var languagePref: String = "system"

    private val _currentLangFlow = MutableStateFlow("system")
    val currentLangFlow: StateFlow<String> = _currentLangFlow.asStateFlow()

    private val loadedDicts = ConcurrentHashMap<AppLang, Map<String, String>>()

    /**
     * 绑定 ApplicationContext，供运行时按需从 `assets/i18n/<lang>.json`（或 `filesDir/i18n/<lang>.json` 覆盖层）
     * 读取语言包。本方法仅保存引用，不做任何同步 IO。
     */
    fun init(context: Context) {
        appContext = context.applicationContext ?: context
    }

    /** 清理已缓存的语言包（例如未来热更新写入 `filesDir/i18n/<lang>.json` 后触发重载）。 */
    fun clearPackCache(lang: AppLang? = null) {
        if (lang == null) {
            loadedDicts.clear()
        } else {
            loadedDicts.remove(lang)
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
        AppLang.ZH -> null
    }

    private fun readLocalePackRaw(code: String): String? {
        val ctx = appContext
        if (ctx != null) {
            // 1. Optional local override cache (future dynamic CDN/hotfix pack hook)
            runCatching {
                val overrideFile = File(File(ctx.filesDir, "i18n"), "$code.json")
                if (overrideFile.isFile && overrideFile.canRead()) {
                    return overrideFile.readText(Charsets.UTF_8)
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

    private fun loadDictFor(lang: AppLang): Map<String, String> {
        val code = assetCodeFor(lang) ?: return emptyMap()
        loadedDicts[lang]?.let { return it }
        val raw = readLocalePackRaw(code) ?: return emptyMap()
        val parsed = runCatching { parseLocaleJson(raw) }.getOrNull() ?: return emptyMap()
        if (parsed.isNotEmpty()) {
            loadedDicts.putIfAbsent(lang, parsed)
            return loadedDicts[lang] ?: parsed
        }
        return parsed
    }

    private fun normalizePref(pref: String): String {
        val clean = pref.trim().replace('_', '-').lowercase(Locale.ROOT)
        return when (clean) {
            "en", "en-us", "en-gb" -> "en"
            "ja", "ja-jp" -> "ja"
            "tr", "tr-tr", "tr-cy" -> "tr"
            "vi", "vi-vn", "vn" -> "vi"
            "ko", "ko-kr", "kr" -> "ko"
            "pt", "pt-br", "pt-pt" -> "pt-BR"
            "zh-hant", "zh-tw", "zh-hk", "zh-mo", "hant", "traditional" -> "zh-Hant"
            "zh", "zh-hans", "zh-cn", "zh-sg" -> "zh"
            else -> "system"
        }
    }

    fun setLanguagePreference(pref: String) {
        val normalized = normalizePref(pref)
        languagePref = normalized
        _currentLangFlow.value = normalized
    }

    fun getLanguagePreference(): String = languagePref

    val currentLang: AppLang
        get() = when (languagePref) {
            "en" -> AppLang.EN
            "ja" -> AppLang.JA
            "tr" -> AppLang.TR
            "vi" -> AppLang.VI
            "ko" -> AppLang.KO
            "pt-BR" -> AppLang.PT_BR
            "zh-Hant" -> AppLang.ZH_HANT
            "zh" -> AppLang.ZH
            else -> {
                val locale = Locale.getDefault()
                val lang = locale.language.lowercase(Locale.ROOT)
                val script = locale.script
                val country = locale.country.uppercase(Locale.ROOT)
                val tag = locale.toLanguageTag().replace('_', '-').lowercase(Locale.ROOT)
                when {
                    lang == "zh" -> {
                        val isHant = script.equals("Hant", ignoreCase = true) ||
                            (!script.equals("Hans", ignoreCase = true) && (
                                country in setOf("TW", "HK", "MO") ||
                                    tag.startsWith("zh-hant") ||
                                    tag.startsWith("zh-tw") ||
                                    tag.startsWith("zh-hk") ||
                                    tag.startsWith("zh-mo")
                                ))
                        if (isHant) AppLang.ZH_HANT else AppLang.ZH
                    }
                    lang.startsWith("ja") -> AppLang.JA
                    lang.startsWith("tr") -> AppLang.TR
                    lang.startsWith("vi") -> AppLang.VI
                    lang.startsWith("ko") -> AppLang.KO
                    lang.startsWith("pt") -> AppLang.PT_BR
                    else -> AppLang.EN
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

    fun uppercaseUi(text: String): String =
        text.uppercase(if (isTurkish) TURKISH_LOCALE else Locale.ROOT)

    fun formatPercent(value: Double, decimals: Int = 0): String {
        val num = if (decimals <= 0) {
            value.toInt().toString()
        } else {
            val locale = if (currentLang == AppLang.PT_BR) PORTUGUESE_BR_LOCALE else Locale.US
            String.format(locale, "%.${decimals}f", value)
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
            AppLang.PT_BR, AppLang.EN -> "Gemini · 5h"
        }
        "Claude · 5h" -> when (currentLang) {
            AppLang.ZH -> "Claude · 5小时"
            AppLang.ZH_HANT -> "Claude · 5小時"
            AppLang.JA -> "Claude · 5時間"
            AppLang.TR -> "Claude · 5 sa"
            AppLang.VI -> "Claude · 5 giờ"
            AppLang.KO -> "Claude · 5시간"
            AppLang.PT_BR, AppLang.EN -> "Claude · 5h"
        }
        "Gemini · Weekly" -> when (currentLang) {
            AppLang.ZH -> "Gemini · 每周"
            AppLang.ZH_HANT -> "Gemini · 每週"
            AppLang.JA -> "Gemini · 週間"
            AppLang.TR -> "Gemini · Haftalık"
            AppLang.VI -> "Gemini · Hàng tuần"
            AppLang.KO -> "Gemini · 주간"
            AppLang.PT_BR -> "Gemini · Semanal"
            AppLang.EN -> "Gemini · Weekly"
        }
        "Claude · Weekly" -> when (currentLang) {
            AppLang.ZH -> "Claude · 每周"
            AppLang.ZH_HANT -> "Claude · 每週"
            AppLang.JA -> "Claude · 週間"
            AppLang.TR -> "Claude · Haftalık"
            AppLang.VI -> "Claude · Hàng tuần"
            AppLang.KO -> "Claude · 주간"
            AppLang.PT_BR -> "Claude · Semanal"
            AppLang.EN -> "Claude · Weekly"
        }
        "5h" -> when (currentLang) {
            AppLang.ZH -> "5小时"
            AppLang.ZH_HANT -> "5小時"
            AppLang.JA -> "5時間"
            AppLang.TR -> "5 sa"
            AppLang.VI -> "5 giờ"
            AppLang.KO -> "5시간"
            AppLang.PT_BR, AppLang.EN -> "5h"
        }
        else -> raw
    }

    private val compactDurationRegex = Regex("""(<)?(\d+)\s*([dhm])\b""")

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

    private val patternRulesEn: List<PatternRule> = listOf(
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

    private val patternRulesJa: List<PatternRule> = listOf(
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

    private val patternRulesZhHant: List<PatternRule> = listOf(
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

    private val patternRulesTr: List<PatternRule> = listOf(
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

    private val patternRulesVi: List<PatternRule> = listOf(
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

    private val patternRulesKo: List<PatternRule> = listOf(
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

    private fun ptPlural(n: String, singular: String, plural: String): String =
        if (n == "1") "$n $singular" else "$n $plural"

    private val patternRulesPtBR: List<PatternRule> = listOf(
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

    internal fun dictEnForTest(): Map<String, String> = loadDictFor(AppLang.EN)
    internal fun dictJaForTest(): Map<String, String> = loadDictFor(AppLang.JA)
    internal fun dictZhHantForTest(): Map<String, String> = loadDictFor(AppLang.ZH_HANT)
    internal fun dictTrForTest(): Map<String, String> = loadDictFor(AppLang.TR)
    internal fun dictViForTest(): Map<String, String> = loadDictFor(AppLang.VI)
    internal fun dictKoForTest(): Map<String, String> = loadDictFor(AppLang.KO)
    internal fun dictPtBRForTest(): Map<String, String> = loadDictFor(AppLang.PT_BR)

    private val jsonEntryKeyRegex = Regex("""^\s*("(?:[^"\\]|\\.)*")\s*:""")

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
        jaRules: List<PatternRule> = patternRulesJa,
        zhHantDict: Map<String, String>? = null,
        zhHantRules: List<PatternRule> = patternRulesZhHant,
        trDict: Map<String, String>? = null,
        trRules: List<PatternRule> = patternRulesTr,
        viDict: Map<String, String>? = null,
        viRules: List<PatternRule> = patternRulesVi,
        koDict: Map<String, String>? = null,
        koRules: List<PatternRule> = patternRulesKo,
        ptBRDict: Map<String, String>? = null,
        ptBRRules: List<PatternRule> = patternRulesPtBR
    ): String {
        if (lang == AppLang.ZH || chinese.isEmpty()) return chinese

        if (lang == AppLang.ZH_HANT) {
            lookupIn(chinese, zhHantDict ?: loadDictFor(AppLang.ZH_HANT), zhHantRules)?.let { return it }
            return chinese
        }

        if (lang == AppLang.JA) {
            lookupIn(chinese, jaDict ?: loadDictFor(AppLang.JA), jaRules)?.let { return it }
        }
        if (lang == AppLang.TR) {
            lookupIn(chinese, trDict ?: loadDictFor(AppLang.TR), trRules)?.let { return it }
        }
        if (lang == AppLang.VI) {
            lookupIn(chinese, viDict ?: loadDictFor(AppLang.VI), viRules)?.let { return it }
        }
        if (lang == AppLang.KO) {
            lookupIn(chinese, koDict ?: loadDictFor(AppLang.KO), koRules)?.let { return it }
        }
        if (lang == AppLang.PT_BR) {
            lookupIn(chinese, ptBRDict ?: loadDictFor(AppLang.PT_BR), ptBRRules)?.let { return it }
        }
        // English-first fallback: EN and any untranslated non-Chinese key/pattern fall back to English, never Chinese.
        lookupIn(chinese, loadDictFor(AppLang.EN), patternRulesEn)?.let { return it }

        return chinese
    }

    fun t(chinese: String): String = translateWithFallback(chinese, currentLang)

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
        "正在运行的后台任务 (%d)" to "Running background task (%d)"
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
        "正在运行的后台任务 (%d)" to "Tarefa em segundo plano em execução (%d)"
    )

    fun format(chinese: String, vararg args: Any): String {
        val isSingular = args.size == 1 && (args[0] as? Number)?.toLong() == 1L
        val translated = when {
            isSingular && currentLang == AppLang.EN -> enSingularFormats[chinese] ?: t(chinese)
            isSingular && currentLang == AppLang.PT_BR -> ptBRSingularFormats[chinese] ?: t(chinese)
            else -> t(chinese)
        }
        return if (args.isNotEmpty()) {
            val fmtLocale = when (currentLang) {
                AppLang.ZH -> Locale.SIMPLIFIED_CHINESE
                AppLang.ZH_HANT -> Locale.TRADITIONAL_CHINESE
                AppLang.JA -> Locale.JAPANESE
                AppLang.TR -> TURKISH_LOCALE
                AppLang.VI -> VIETNAMESE_LOCALE
                AppLang.KO -> Locale.KOREA
                AppLang.PT_BR -> PORTUGUESE_BR_LOCALE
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
