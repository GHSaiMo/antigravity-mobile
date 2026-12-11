package com.antigravity.mobile.data.service

import okhttp3.HttpUrl.Companion.toHttpUrl
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

class DemoGatewayTest {

    @Before
    fun setUp() {
        DemoGateway.isEnabled = true
        DemoGateway.reset()
    }

    @After
    fun tearDown() {
        DemoGateway.isEnabled = false
    }

    @Test
    fun `matches demo url strictly on loopback port 9`() {
        assertTrue(DemoGateway.isDemoUrl("http://127.0.0.1:9/healthz".toHttpUrl()))
        assertFalse(DemoGateway.isDemoUrl("http://127.0.0.1:58900/healthz".toHttpUrl()))
        assertFalse(DemoGateway.isDemoUrl("https://relay.multigravity.app/healthz".toHttpUrl()))
    }

    @Test
    fun `returns seeded projects, trajectories, quotas, and rich messages offline`() {
        val projects = DemoGateway.handle("GET", "${DemoGateway.BASE_URL}/gateway/projects".toHttpUrl(), null)
        assertEquals(200, projects.statusCode)
        assertTrue(projects.body.startsWith("["))
        assertTrue(projects.body.contains("edge-auth-proxy"))

        val list = DemoGateway.handle(
            "POST",
            "${DemoGateway.BASE_URL}/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories".toHttpUrl(),
            "{}"
        )
        assertEquals(200, list.statusCode)
        assertTrue(list.body.contains("demo-approval-01"))
        assertTrue(list.body.contains("demo-ask-02"))
        assertTrue(list.body.contains("demo-rich-03"))

        val quotas = DemoGateway.handle("GET", "${DemoGateway.BASE_URL}/api/v1/cockpit/quotas".toHttpUrl(), null)
        assertEquals(200, quotas.statusCode)
        assertTrue(quotas.body.contains("alex.dev@example.com"))
        assertTrue(quotas.body.contains("ci.backup@example.com"))
    }

    @Test
    fun `approving pending command resolves interaction and appends output`() {
        val before = DemoGateway.handle(
            "GET",
            "${DemoGateway.BASE_URL}/gateway/cascade/messages?cascadeId=demo-approval-01".toHttpUrl(),
            null
        )
        assertTrue(before.body.contains("pendingInteraction"))

        val resp = DemoGateway.handle(
            "POST",
            "${DemoGateway.BASE_URL}/gateway/cascade/interaction".toHttpUrl(),
            """{"cascadeId":"demo-approval-01","allow":true,"optionId":"1"}"""
        )
        assertEquals(200, resp.statusCode)

        val after = DemoGateway.handle(
            "GET",
            "${DemoGateway.BASE_URL}/gateway/cascade/messages?cascadeId=demo-approval-01".toHttpUrl(),
            null
        )
        assertFalse(after.body.contains("pendingInteraction"))
        assertTrue(after.body.contains("1000/1000"))
    }

    @Test
    fun `sending message and switching quota account mutate in-memory state`() {
        DemoGateway.handle(
            "POST",
            "${DemoGateway.BASE_URL}/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage".toHttpUrl(),
            """{"cascadeId":"demo-rich-03","items":[{"text":"Run benchmark"}]}"""
        )
        val msgs = DemoGateway.handle(
            "GET",
            "${DemoGateway.BASE_URL}/gateway/cascade/messages?cascadeId=demo-rich-03".toHttpUrl(),
            null
        )
        assertTrue(msgs.body.contains("Run benchmark"))

        val switched = DemoGateway.handle(
            "POST",
            "${DemoGateway.BASE_URL}/api/v1/cockpit/switch".toHttpUrl(),
            """{"account_id":"demo-pro-2"}"""
        )
        assertTrue(switched.body.contains(""""id":"demo-pro-2","email":"ci.backup@example.com","name":"""))
        assertTrue(switched.body.contains(""""current_account":{"id":"demo-pro-2""""))
    }

    @Test
    fun `seeds idiomatic Turkish demo conversations and metadata when language is tr`() {
        val prevPref = com.antigravity.mobile.ui.util.L10n.getLanguagePreference()
        try {
            com.antigravity.mobile.ui.util.L10n.setLanguagePreference("tr")
            DemoGateway.reset()

            val status = DemoGateway.handle("GET", "${DemoGateway.BASE_URL}/gateway/status".toHttpUrl(), null)
            assertTrue(status.body.contains("Demo Modu (Çevrimdışı)"))

            val list = DemoGateway.handle(
                "POST",
                "${DemoGateway.BASE_URL}/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories".toHttpUrl(),
                "{}"
            )
            assertTrue(list.body.contains("JWT çift anahtar rotasyonu"))
            assertTrue(list.body.contains("Canary dağıtım stratejisi"))
            assertTrue(list.body.contains("Vektörize Hash-Join"))
            assertTrue(list.body.contains("E2EE Relay yük devretme"))

            val quotas = DemoGateway.handle("GET", "${DemoGateway.BASE_URL}/api/v1/cockpit/quotas".toHttpUrl(), null)
            assertTrue(quotas.body.contains("Ana Hesap (Demo)"))
            assertTrue(quotas.body.contains("Yedek Pro (Demo)"))
        } finally {
            com.antigravity.mobile.ui.util.L10n.setLanguagePreference(prevPref)
            DemoGateway.reset()
        }
    }

    @Test
    fun `seeds Traditional Chinese demo content without Simplified Chinese leaks when language is zh-Hant`() {
        val prevPref = com.antigravity.mobile.ui.util.L10n.getLanguagePreference()
        try {
            com.antigravity.mobile.ui.util.L10n.setLanguagePreference("zh-Hant")
            DemoGateway.reset()

            val status = DemoGateway.handle("GET", "${DemoGateway.BASE_URL}/gateway/status".toHttpUrl(), null)
            assertTrue(status.body.contains("演示模式（本機離線）"))

            val approval = DemoGateway.handle(
                "GET",
                "${DemoGateway.BASE_URL}/gateway/cascade/messages?cascadeId=demo-approval-01".toHttpUrl(),
                null
            )
            assertTrue(approval.body.contains("實作雙金鑰 JWKS 環形快取"))
            assertTrue(approval.body.contains("核准並執行"))
            assertFalse(approval.body.contains("实现双密钥"))
            assertFalse(approval.body.contains("批准并执行"))

            val quotas = DemoGateway.handle("GET", "${DemoGateway.BASE_URL}/api/v1/cockpit/quotas".toHttpUrl(), null)
            assertTrue(quotas.body.contains("主力帳號 (演示)"))
            assertTrue(quotas.body.contains("備用帳號 Pro (演示)"))
            assertTrue(quotas.body.contains("額度重設卡"))
            assertTrue(quotas.body.contains("已就緒"))
            assertFalse(quotas.body.contains("已就绪"))
        } finally {
            com.antigravity.mobile.ui.util.L10n.setLanguagePreference(prevPref)
            DemoGateway.reset()
        }
    }

    @Test
    fun `models endpoint returns live flagship defaults with Claude Opus 5_5 High`() {
        val resp = DemoGateway.handle("GET", "${DemoGateway.BASE_URL}/gateway/models".toHttpUrl(), null)
        assertEquals(200, resp.statusCode)
        assertTrue(resp.body.contains(""""live":true"""))
        assertTrue(resp.body.contains(""""claude":"claude-opus-5-5-high""""))
        assertTrue(resp.body.contains(""""gemini":"gemini-4-neon-high""""))
        assertTrue(resp.body.contains("Claude Opus 5.5 (High)"))
        assertFalse(resp.body.contains("Claude Opus 4.6"))
    }

    @Test
    fun `seeds idiomatic Russian, Spanish, German, French, Indonesian, and Thai demo metadata`() {
        val prevPref = com.antigravity.mobile.ui.util.L10n.getLanguagePreference()
        try {
            com.antigravity.mobile.ui.util.L10n.setLanguagePreference("ru")
            DemoGateway.reset()
            assertTrue(DemoGateway.handle("GET", "${DemoGateway.BASE_URL}/gateway/status".toHttpUrl(), null).body.contains("Демо-режим"))
            assertTrue(DemoGateway.handle("GET", "${DemoGateway.BASE_URL}/api/v1/cockpit/quotas".toHttpUrl(), null).body.contains("Основной (Демо)"))

            com.antigravity.mobile.ui.util.L10n.setLanguagePreference("es")
            DemoGateway.reset()
            assertTrue(DemoGateway.handle("GET", "${DemoGateway.BASE_URL}/gateway/status".toHttpUrl(), null).body.contains("Modo Demo"))
            assertTrue(DemoGateway.handle("GET", "${DemoGateway.BASE_URL}/api/v1/cockpit/quotas".toHttpUrl(), null).body.contains("Principal (Demo)"))

            com.antigravity.mobile.ui.util.L10n.setLanguagePreference("de")
            DemoGateway.reset()
            assertTrue(DemoGateway.handle("GET", "${DemoGateway.BASE_URL}/gateway/status".toHttpUrl(), null).body.contains("Demo-Modus"))
            assertTrue(DemoGateway.handle("GET", "${DemoGateway.BASE_URL}/api/v1/cockpit/quotas".toHttpUrl(), null).body.contains("Hauptkonto (Demo)"))

            com.antigravity.mobile.ui.util.L10n.setLanguagePreference("fr")
            DemoGateway.reset()
            assertTrue(DemoGateway.handle("GET", "${DemoGateway.BASE_URL}/gateway/status".toHttpUrl(), null).body.contains("Mode Démo"))
            assertTrue(DemoGateway.handle("GET", "${DemoGateway.BASE_URL}/api/v1/cockpit/quotas".toHttpUrl(), null).body.contains("Principal (Démo)"))

            com.antigravity.mobile.ui.util.L10n.setLanguagePreference("id")
            DemoGateway.reset()
            assertTrue(DemoGateway.handle("GET", "${DemoGateway.BASE_URL}/gateway/status".toHttpUrl(), null).body.contains("Mode Demo"))
            assertTrue(DemoGateway.handle("GET", "${DemoGateway.BASE_URL}/api/v1/cockpit/quotas".toHttpUrl(), null).body.contains("Utama (Demo)"))

            com.antigravity.mobile.ui.util.L10n.setLanguagePreference("th")
            DemoGateway.reset()
            assertTrue(DemoGateway.handle("GET", "${DemoGateway.BASE_URL}/gateway/status".toHttpUrl(), null).body.contains("โหมดสาธิต"))
            assertTrue(DemoGateway.handle("GET", "${DemoGateway.BASE_URL}/api/v1/cockpit/quotas".toHttpUrl(), null).body.contains("บัญชีหลัก (สาธิต)"))

            com.antigravity.mobile.ui.util.L10n.setLanguagePreference("it")
            DemoGateway.reset()
            assertTrue(DemoGateway.handle("GET", "${DemoGateway.BASE_URL}/gateway/status".toHttpUrl(), null).body.contains("Demo Mode (Offline)"))
            val itQuotas = DemoGateway.handle("GET", "${DemoGateway.BASE_URL}/api/v1/cockpit/quotas".toHttpUrl(), null).body
            assertTrue(itQuotas.contains("Principale (Demo)"))
            assertTrue(itQuotas.contains("Reset quota"))
            assertTrue(itQuotas.contains("Pronto"))

            com.antigravity.mobile.ui.util.L10n.setLanguagePreference("pl")
            DemoGateway.reset()
            assertTrue(DemoGateway.handle("GET", "${DemoGateway.BASE_URL}/gateway/status".toHttpUrl(), null).body.contains("Demo Mode (Offline)"))
            val plQuotas = DemoGateway.handle("GET", "${DemoGateway.BASE_URL}/api/v1/cockpit/quotas".toHttpUrl(), null).body
            assertTrue(plQuotas.contains("Główne (Demo)"))
            assertTrue(plQuotas.contains("Reset limitu"))
            assertTrue(plQuotas.contains("Gotowe"))

            com.antigravity.mobile.ui.util.L10n.setLanguagePreference("ar")
            DemoGateway.reset()
            assertTrue(DemoGateway.handle("GET", "${DemoGateway.BASE_URL}/gateway/status".toHttpUrl(), null).body.contains("Demo Mode (غير متصل)"))
            val arQuotas = DemoGateway.handle("GET", "${DemoGateway.BASE_URL}/api/v1/cockpit/quotas".toHttpUrl(), null).body
            assertTrue(arQuotas.contains("الرئيسي (تجريبي)"))
            assertTrue(arQuotas.contains("إعادة تعيين الحصة"))
            assertTrue(arQuotas.contains("جاهز"))
            val arList = DemoGateway.handle(
                "POST",
                "${DemoGateway.BASE_URL}/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories".toHttpUrl(),
                "{}"
            ).body
            assertTrue(arList.contains("تحديث تدوير مفاتيح JWT"))
            assertTrue(arList.contains("معمارية تفريغ Hash-Join"))
            assertTrue(arList.contains("تدقيق تجاوز أعطال مرحّل E2EE"))
            assertFalse(arList.contains("Migrate JWT key rotation"))
            val arApproval = DemoGateway.handle(
                "GET",
                "${DemoGateway.BASE_URL}/gateway/cascade/messages?cascadeId=demo-approval-01".toHttpUrl(),
                null
            ).body
            assertTrue(arApproval.contains("موافقة وتشغيل"))
            assertTrue(arApproval.contains("تنفيذ ذاكرة JWKS"))
            assertFalse(Regex("""[\u0660-\u0669\u06F0-\u06F9]""").containsMatchIn(arList + arApproval + arQuotas))
        } finally {
            com.antigravity.mobile.ui.util.L10n.setLanguagePreference(prevPref)
            DemoGateway.reset()
        }
    }
}
