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
}
