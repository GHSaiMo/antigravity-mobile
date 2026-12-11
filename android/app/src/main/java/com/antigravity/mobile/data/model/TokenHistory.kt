package com.antigravity.mobile.data.model

import com.antigravity.mobile.ui.util.loc
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Serializable
data class ModelTokenBreakdown(
    val model: String = "",
    val total: Long = 0,
    val input: Long = 0,
    val output: Long = 0,
    @SerialName("cache_read") val cacheRead: Long = 0,
    val thinking: Long = 0,
    val steps: Int = 0,
    @SerialName("cost_usd") val costUsd: Double = 0.0,
    @SerialName("median_tps") val medianTps: Double = 0.0,
    @SerialName("median_ttft_sec") val medianTtftSec: Double = 0.0,
    @SerialName("speed_samples") val speedSamples: Int = 0
)

@Serializable
data class DailyTokenRecord(
    val date: String = "",
    val total: Long = 0,
    val input: Long = 0,
    val output: Long = 0,
    @SerialName("cache_read") val cacheRead: Long = 0,
    val thinking: Long = 0,
    val steps: Int = 0,
    @SerialName("cost_usd") val costUsd: Double = 0.0,
    val models: Map<String, Long> = emptyMap(),
    @SerialName("model_details") val modelDetails: Map<String, ModelTokenBreakdown> = emptyMap()
)

@Serializable
data class TokenHistorySummary(
    @SerialName("total_tokens") val totalTokens: Long = 0,
    @SerialName("today_tokens") val todayTokens: Long = 0,
    @SerialName("last_7d_tokens") val last7dTokens: Long = 0,
    @SerialName("this_month_tokens") val thisMonthTokens: Long = 0,
    @SerialName("this_month_cost_usd") val thisMonthCostUsd: Double = 0.0,
    @SerialName("desktop_tokens") val desktopTokens: Long = 0,
    @SerialName("cli_tokens") val cliTokens: Long = 0,
    @SerialName("estimated_cost_usd") val estimatedCostUsd: Double = 0.0,
    @SerialName("estimated_cost_cny") val estimatedCostCny: Double = 0.0,
    @SerialName("plan_tier") val planTier: String = "",
    @SerialName("plan_monthly_usd") val planMonthlyUsd: Double = 0.0,
    @SerialName("monthly_roi_multiple") val monthlyRoiMultiple: Double = 0.0,
    @SerialName("active_days") val activeDays: Int = 0,
    @SerialName("total_steps") val totalSteps: Int = 0
)

@Serializable
data class TokenHistoryResponse(
    @SerialName("updated_at") val updatedAt: Long = 0,
    val summary: TokenHistorySummary = TokenHistorySummary(),
    @SerialName("daily_matrix") val dailyMatrix: List<DailyTokenRecord> = emptyList(),
    @SerialName("model_summary") val modelSummary: List<ModelTokenBreakdown> = emptyList(),
    @SerialName("fx_rates") val fxRates: Map<String, Double> = emptyMap(),
    @SerialName("fx_updated_at") val fxUpdatedAt: Long = 0L
) {
    /** 后端下发毫秒级 Unix 时间戳；兼容秒级历史结构并转为毫秒 */
    val updatedAtEpochMs: Long
        get() = if (updatedAt in 1 until 10_000_000_000L) updatedAt * 1000L else updatedAt

    /** 返回按总 Token 降序的全量模型明细（兼容旧网关未下发 model_summary 的情况） */
    fun resolvedModelSummary(): List<ModelTokenBreakdown> {
        if (modelSummary.isNotEmpty()) {
            return modelSummary.sortedWith(
                compareByDescending<ModelTokenBreakdown> { it.total }.thenBy { it.model }
            )
        }
        val totals = LinkedHashMap<String, Long>()
        for (rec in dailyMatrix) {
            for ((m, cnt) in rec.models) {
                if (cnt > 0L) totals[m] = (totals[m] ?: 0L) + cnt
            }
        }
        return totals.entries
            .sortedWith(compareByDescending<Map.Entry<String, Long>> { it.value }.thenBy { it.key })
            .map { (m, cnt) -> ModelTokenBreakdown(model = m, total = cnt) }
    }
}

data class DisplayCurrencyMeta(
    val code: String,
    val symbol: String,
    val zeroDecimal: Boolean,
    val fallbackRate: Double
)

data class FormattedCurrencyAmount(
    val text: String,
    val numeric: Double
)

data class SummaryCurrencyDisplay(
    val primaryText: String,
    val primaryNum: Double,
    val secondaryText: String
)

object DisplayCurrencyFormatter {
    val supported: List<DisplayCurrencyMeta> = listOf(
        DisplayCurrencyMeta("USD", "$", false, 1.0),
        DisplayCurrencyMeta("CNY", "¥", false, 7.25),
        DisplayCurrencyMeta("JPY", "¥", true, 154.0),
        DisplayCurrencyMeta("EUR", "€", false, 0.92),
        DisplayCurrencyMeta("HKD", "HK$", false, 7.78),
        DisplayCurrencyMeta("TWD", "NT$", false, 32.5),
        DisplayCurrencyMeta("KRW", "₩", true, 1380.0),
        DisplayCurrencyMeta("GBP", "£", false, 0.79),
        DisplayCurrencyMeta("SGD", "S$", false, 1.34),
        DisplayCurrencyMeta("THB", "฿", false, 34.5),
        DisplayCurrencyMeta("VND", "₫", true, 25400.0),
        DisplayCurrencyMeta("TRY", "₺", false, 35.0),
        DisplayCurrencyMeta("BRL", "R$", false, 5.80),
        DisplayCurrencyMeta("IDR", "Rp", true, 16200.0),
        DisplayCurrencyMeta("RUB", "₽", false, 92.0),
        DisplayCurrencyMeta("CAD", "CA$", false, 1.39)
    )

    private val byCode: Map<String, DisplayCurrencyMeta> = supported.associateBy { it.code }

    fun normalize(raw: String?): String {
        val trimmed = raw?.trim().orEmpty()
        if (trimmed.isEmpty() || trimmed.equals("auto", ignoreCase = true) || trimmed.equals("system", ignoreCase = true)) {
            return "auto"
        }
        val upper = trimmed.uppercase(java.util.Locale.US)
        return if (byCode.containsKey(upper)) upper else "auto"
    }

    fun defaultCurrencyForLanguage(
        lang: com.antigravity.mobile.ui.util.L10n.AppLang = com.antigravity.mobile.ui.util.L10n.currentLang
    ): String =
        when (lang) {
            com.antigravity.mobile.ui.util.L10n.AppLang.ZH -> "CNY"
            com.antigravity.mobile.ui.util.L10n.AppLang.ZH_HANT -> "TWD"
            com.antigravity.mobile.ui.util.L10n.AppLang.JA -> "JPY"
            com.antigravity.mobile.ui.util.L10n.AppLang.KO -> "KRW"
            com.antigravity.mobile.ui.util.L10n.AppLang.DE,
            com.antigravity.mobile.ui.util.L10n.AppLang.FR,
            com.antigravity.mobile.ui.util.L10n.AppLang.ES,
            com.antigravity.mobile.ui.util.L10n.AppLang.IT,
            com.antigravity.mobile.ui.util.L10n.AppLang.PL,
            com.antigravity.mobile.ui.util.L10n.AppLang.UK -> "EUR"
            com.antigravity.mobile.ui.util.L10n.AppLang.TH -> "THB"
            com.antigravity.mobile.ui.util.L10n.AppLang.VI -> "VND"
            com.antigravity.mobile.ui.util.L10n.AppLang.TR -> "TRY"
            com.antigravity.mobile.ui.util.L10n.AppLang.PT_BR -> "BRL"
            com.antigravity.mobile.ui.util.L10n.AppLang.ID -> "IDR"
            com.antigravity.mobile.ui.util.L10n.AppLang.RU -> "RUB"
            com.antigravity.mobile.ui.util.L10n.AppLang.AR,
            com.antigravity.mobile.ui.util.L10n.AppLang.HE,
            com.antigravity.mobile.ui.util.L10n.AppLang.MS,
            com.antigravity.mobile.ui.util.L10n.AppLang.EN -> "USD"
        }

    fun defaultCurrencyForCurrentLanguage(): String =
        defaultCurrencyForLanguage(com.antigravity.mobile.ui.util.L10n.currentLang)

    fun effectivePrimaryCode(
        preference: String,
        lang: com.antigravity.mobile.ui.util.L10n.AppLang = com.antigravity.mobile.ui.util.L10n.currentLang
    ): String {
        val norm = normalize(preference)
        return if (norm == "auto") defaultCurrencyForLanguage(lang) else norm
    }

    fun rateFor(code: String, fxRates: Map<String, Double>, summary: TokenHistorySummary? = null): Double {
        val meta = byCode[code] ?: supported.first()
        if (meta.code == "USD") return 1.0
        val live = fxRates[meta.code]
        if (live != null && live.isFinite() && live > 0.0) return live
        if (meta.code == "CNY" && summary != null && summary.estimatedCostUsd > 0.0 && summary.estimatedCostCny > 0.0) {
            return summary.estimatedCostCny / summary.estimatedCostUsd
        }
        return meta.fallbackRate
    }

    fun format(
        usdAmount: Double,
        code: String,
        fxRates: Map<String, Double>,
        summary: TokenHistorySummary? = null,
        fine: Boolean = false
    ): FormattedCurrencyAmount {
        val meta = byCode[code] ?: supported.first()
        val converted = usdAmount * rateFor(meta.code, fxRates, summary)
        val absVal = kotlin.math.abs(converted)
        val decimals = when {
            meta.zeroDecimal -> if (fine && absVal > 0.0 && absVal < 1.0) 2 else 0
            fine -> if (absVal >= 10.0) 2 else 3
            else -> 2
        }
        val nf = java.text.NumberFormat.getNumberInstance(java.util.Locale.US).apply {
            isGroupingUsed = true
            minimumFractionDigits = decimals
            maximumFractionDigits = decimals
        }
        return FormattedCurrencyAmount("${meta.symbol}${nf.format(converted)}", converted)
    }

    fun summaryDisplay(
        history: TokenHistoryResponse,
        preference: String,
        lang: com.antigravity.mobile.ui.util.L10n.AppLang = com.antigravity.mobile.ui.util.L10n.currentLang
    ): SummaryCurrencyDisplay {
        val s = history.summary
        val fx = history.fxRates
        val effectiveCode = effectivePrimaryCode(preference, lang)
        val roiPart = if (s.monthlyRoiMultiple > 0.0 && s.planTier.isNotBlank()) {
            String.format(java.util.Locale.US, "%s %.1fx", s.planTier, s.monthlyRoiMultiple)
        } else {
            ""
        }

        if (effectiveCode == "USD") {
            val primary = format(s.estimatedCostUsd, "USD", fx, s)
            return SummaryCurrencyDisplay(
                primary.text,
                primary.numeric,
                if (roiPart.isNotEmpty()) roiPart else "USD"
            )
        }

        val primary = format(s.estimatedCostUsd, effectiveCode, fx, s)
        val usdRef = format(s.estimatedCostUsd, "USD", fx, s)
        val sub = if (roiPart.isNotEmpty()) "≈ ${usdRef.text} · $roiPart" else "≈ ${usdRef.text}"
        return SummaryCurrencyDisplay(primary.text, primary.numeric, sub)
    }
}
