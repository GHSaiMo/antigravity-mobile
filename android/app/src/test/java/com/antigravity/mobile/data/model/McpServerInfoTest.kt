package com.antigravity.mobile.data.model

import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class McpServerInfoTest {
    private val json = Json { ignoreUnknownKeys = true }

    @Test
    fun pluginServerNeedsSignInDisablesToggleAndExtractsErrorAndEndpoint() {
        val raw = """
            {
              "states": [
                {
                  "spec": {
                    "serverName": "google-developer-knowledge",
                    "serverUrl": "https://developerknowledge.googleapis.com/mcp",
                    "pluginName": "google-developer-knowledge",
                    "pluginAuthProvider": "google-cloud"
                  },
                  "status": "MCP_SERVER_STATUS_ERROR",
                  "error": "missing ADC credentials",
                  "needsPluginSignIn": true,
                  "tools": []
                }
              ]
            }
        """.trimIndent()

        val resp = json.decodeFromString<GetMcpServerStatesResponse>(raw)
        val server = resp.states!!.single()

        assertTrue(server.spec.isPluginManaged)
        assertFalse(server.canToggle)
        assertEquals(McpServerHealthKind.NEEDS_AUTH, server.healthKind)
        assertEquals("missing ADC credentials", server.primaryErrorText)
        assertEquals("developerknowledge.googleapis.com/mcp", server.spec.displayEndpoint)
    }

    @Test
    fun disabledAndAdminDisabledAndPendingStatusesMapAccurately() {
        val disabled = McpServerState(
            spec = McpServerSpec(serverName = "github", command = "/usr/local/bin/npx", disabled = true),
            status = "MCP_SERVER_STATUS_READY"
        )
        assertEquals(McpServerHealthKind.DISABLED, disabled.healthKind)
        assertTrue(disabled.canToggle)
        assertEquals("npx", disabled.spec.displayEndpoint)

        val adminDisabled = McpServerState(
            spec = McpServerSpec(serverName = "corp-mcp"),
            status = "MCP_SERVER_STATUS_DISABLED_BY_ADMIN"
        )
        assertEquals(McpServerHealthKind.DISABLED_BY_ADMIN, adminDisabled.healthKind)
        assertFalse(adminDisabled.canToggle)

        val pending = McpServerState(
            spec = McpServerSpec(serverName = "booting"),
            status = "MCP_SERVER_STATUS_PENDING"
        )
        assertEquals(McpServerHealthKind.PENDING, pending.healthKind)

        val toolErrOnly = McpServerState(
            spec = McpServerSpec(serverName = "broken-tools"),
            status = "MCP_SERVER_STATUS_ERROR",
            toolErrors = listOf("  ", "schema invalid")
        )
        assertEquals(McpServerHealthKind.ERROR, toolErrOnly.healthKind)
        assertEquals("schema invalid", toolErrOnly.primaryErrorText)
    }
}
