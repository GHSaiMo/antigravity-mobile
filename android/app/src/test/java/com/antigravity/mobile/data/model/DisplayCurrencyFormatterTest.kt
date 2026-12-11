package com.antigravity.mobile.data.model

import com.antigravity.mobile.ui.util.L10n
import org.junit.Assert.assertEquals
import org.junit.Test

class DisplayCurrencyFormatterTest {
    private val sampleHistory = TokenHistoryResponse(
        updatedAt = 1_765_000_000_000L,
        summary = TokenHistorySummary(
            estimatedCostUsd = 100.0,
            estimatedCostCny = 720.0,
            planTier = "ULTRA",
            monthlyRoiMultiple = 8.5
        ),
        fxRates = mapOf(
            "CNY" to 7.2,
            "JPY" to 150.0,
            "EUR" to 0.9,
            "TWD" to 32.0
        )
    )

    @Test
    fun autoFollowsLanguageAsPrimaryCurrency() {
        assertEquals("CNY", DisplayCurrencyFormatter.effectivePrimaryCode("auto", L10n.AppLang.ZH))
        assertEquals("TWD", DisplayCurrencyFormatter.effectivePrimaryCode("auto", L10n.AppLang.ZH_HANT))
        assertEquals("JPY", DisplayCurrencyFormatter.effectivePrimaryCode("auto", L10n.AppLang.JA))
        assertEquals("EUR", DisplayCurrencyFormatter.effectivePrimaryCode("auto", L10n.AppLang.DE))
        assertEquals("EUR", DisplayCurrencyFormatter.effectivePrimaryCode("auto", L10n.AppLang.IT))
        assertEquals("EUR", DisplayCurrencyFormatter.effectivePrimaryCode("auto", L10n.AppLang.PL))
        assertEquals("USD", DisplayCurrencyFormatter.effectivePrimaryCode("auto", L10n.AppLang.AR))
        assertEquals("EUR", DisplayCurrencyFormatter.effectivePrimaryCode("auto", L10n.AppLang.UK))
        assertEquals("USD", DisplayCurrencyFormatter.effectivePrimaryCode("auto", L10n.AppLang.HE))
        assertEquals("USD", DisplayCurrencyFormatter.effectivePrimaryCode("auto", L10n.AppLang.MS))
        assertEquals("USD", DisplayCurrencyFormatter.effectivePrimaryCode("auto", L10n.AppLang.EN))

        val zhAuto = DisplayCurrencyFormatter.summaryDisplay(sampleHistory, "auto", L10n.AppLang.ZH)
        assertEquals("¥720.00", zhAuto.primaryText)
        assertEquals(720.0, zhAuto.primaryNum, 0.001)
        assertEquals("≈ $100.00 · ULTRA 8.5x", zhAuto.secondaryText)

        val jaAuto = DisplayCurrencyFormatter.summaryDisplay(sampleHistory, "auto", L10n.AppLang.JA)
        assertEquals("¥15,000", jaAuto.primaryText)
        assertEquals(15000.0, jaAuto.primaryNum, 0.001)
        assertEquals("≈ $100.00 · ULTRA 8.5x", jaAuto.secondaryText)

        val enAuto = DisplayCurrencyFormatter.summaryDisplay(sampleHistory, "auto", L10n.AppLang.EN)
        assertEquals("$100.00", enAuto.primaryText)
        assertEquals(100.0, enAuto.primaryNum, 0.001)
        assertEquals("ULTRA 8.5x", enAuto.secondaryText)
    }

    @Test
    fun explicitCurrencyOverridesLanguageDefault() {
        assertEquals("USD", DisplayCurrencyFormatter.effectivePrimaryCode("USD", L10n.AppLang.ZH))
        val usdInZh = DisplayCurrencyFormatter.summaryDisplay(sampleHistory, "USD", L10n.AppLang.ZH)
        assertEquals("$100.00", usdInZh.primaryText)
        assertEquals("ULTRA 8.5x", usdInZh.secondaryText)

        assertEquals("EUR", DisplayCurrencyFormatter.effectivePrimaryCode("EUR", L10n.AppLang.ZH))
        val eurInZh = DisplayCurrencyFormatter.summaryDisplay(sampleHistory, "EUR", L10n.AppLang.ZH)
        assertEquals("€90.00", eurInZh.primaryText)
        assertEquals("≈ $100.00 · ULTRA 8.5x", eurInZh.secondaryText)
    }
}
