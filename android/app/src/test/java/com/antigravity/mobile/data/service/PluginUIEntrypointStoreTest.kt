package com.antigravity.mobile.data.service

import com.antigravity.mobile.data.model.CascadePluginItem
import com.antigravity.mobile.data.model.CascadePluginsResponse
import com.antigravity.mobile.data.model.MarketplaceSearchResponse
import com.antigravity.mobile.data.model.PluginUIEntrypointItem
import com.antigravity.mobile.ui.components.AgentEmbedSecurityPolicy
import com.antigravity.mobile.ui.components.GlobalMcpAppParser
import com.antigravity.mobile.ui.components.MarketplaceErrorClassifier
import com.antigravity.mobile.ui.components.MarketplaceFailureResult
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class PluginUIEntrypointStoreTest {

    // --- 1. Model JSON decoding & computed helpers ---

    @Test
    fun `PluginUIEntrypointItem decodes camelCase Go payload and computes displayTitle`() {
        val rawJson = """
            {
              "plugins": [],
              "uiEntrypoints": [
                {
                  "id": "mcp:tasks_srv:open_board",
                  "kind": "mcp_app",
                  "pluginId": "tasks",
                  "pluginName": "Tasks",
                  "serverName": "tasks_srv",
                  "toolName": "open_board",
                  "resourceUri": "ui://tasks/app.html",
                  "title": "Fallback Title",
                  "description": "Global board",
                  "hasGlobal": true,
                  "hasAuxPane": true,
                  "globalTitle": "Tasks Board",
                  "auxPaneTitle": "Tasks Pane",
                  "hideFloatingComposer": true
                },
                {
                  "id": "sidecar:dash",
                  "kind": "sidecar_web_ui",
                  "pluginId": "dash-plugin",
                  "pluginName": "Dash",
                  "sidecarId": "dash",
                  "title": "Dash UI",
                  "hasGlobal": true,
                  "hasAuxPane": true
                }
              ]
            }
        """.trimIndent()

        val parsed = JsonConfig.instance.decodeFromString<CascadePluginsResponse>(rawJson)
        assertEquals(2, parsed.uiEntrypoints.size)

        val mcpEp = parsed.uiEntrypoints[0]
        assertTrue(mcpEp.isMcpApp)
        assertFalse(mcpEp.isSidecarWebUi)
        assertEquals("Tasks Board", mcpEp.displayTitle)
        assertTrue(mcpEp.hasGlobal)
        assertTrue(mcpEp.hasAuxPane)
        assertTrue(mcpEp.hideFloatingComposer)
        assertEquals("ui://tasks/app.html", mcpEp.resourceUri)

        val sidecarEp = parsed.uiEntrypoints[1]
        assertFalse(sidecarEp.isMcpApp)
        assertTrue(sidecarEp.isSidecarWebUi)
        assertEquals("Dash UI", sidecarEp.displayTitle)
        assertEquals("dash", sidecarEp.sidecarId)
    }

    // --- 2. PluginUIEntrypointStore cold-start, lookup & gateway-switch reset ---

    @Test
    fun `isTargetAvailable returns true before first load to prevent cold-start flicker`() {
        val store = PluginUIEntrypointStore()
        assertFalse(store.hasLoaded.value)
        assertTrue(store.isTargetAvailable("mcp:tasks:open_tasks"))
        assertTrue(store.isTargetAvailable("sidecar:custom"))
        assertFalse(store.isTargetAvailable(""))
        assertFalse(store.isTargetAvailable("   "))
    }

    @Test
    fun `updateFromResponse separates global vs auxPaneOnly and resolves targets`() {
        val store = PluginUIEntrypointStore()
        val resp = CascadePluginsResponse(
            uiEntrypoints = listOf(
                PluginUIEntrypointItem(
                    id = "mcp:srv1:open_home",
                    kind = "mcp_app",
                    pluginId = "p1",
                    pluginName = "P1",
                    serverName = "srv1",
                    toolName = "open_home",
                    resourceUri = "ui://p1/home.html",
                    title = "Home Board",
                    hasGlobal = true,
                    hasAuxPane = true,
                    globalTitle = "Home Board"
                ),
                PluginUIEntrypointItem(
                    id = "mcp:srv2:open_aux",
                    kind = "mcp_app",
                    pluginId = "p2",
                    pluginName = "P2",
                    serverName = "srv2",
                    toolName = "open_aux",
                    resourceUri = "ui://p2/aux.html",
                    title = "Aux Only",
                    hasGlobal = false,
                    hasAuxPane = true,
                    auxPaneTitle = "Aux Only"
                )
            )
        )

        store.updateFromResponse(resp, scopeKey = "https://host-a.example")

        assertTrue(store.hasLoaded.value)
        assertEquals(1, store.globalEntrypoints.value.size)
        assertEquals("mcp:srv1:open_home", store.globalEntrypoints.value.first().id)
        assertEquals(1, store.auxPaneOnlyEntrypoints.value.size)
        assertEquals("mcp:srv2:open_aux", store.auxPaneOnlyEntrypoints.value.first().id)

        assertNotNull(store.findGlobalEntrypoint("mcp:srv1:open_home"))
        assertNull(store.findGlobalEntrypoint("mcp:srv2:open_aux"))
        assertTrue(store.isTargetAvailable("mcp:srv1:open_home"))
        assertFalse(store.isTargetAvailable("mcp:srv2:open_aux"))
        assertFalse(store.isTargetAvailable("mcp:missing:tool"))

        // Switching gateway clears entries and returns to cold-start optimistic availability.
        store.resetForGatewaySwitch()
        assertFalse(store.hasLoaded.value)
        assertTrue(store.globalEntrypoints.value.isEmpty())
        assertTrue(store.auxPaneOnlyEntrypoints.value.isEmpty())
        assertTrue(store.isTargetAvailable("mcp:missing:tool"))
    }

    // --- 3. Backward-compatible sidecar synthesis ---

    @Test
    fun `synthesizes sidecar_web_ui from enabled plugins without duplicating server entries`() {
        val resp = CascadePluginsResponse(
            uiEntrypoints = listOf(
                PluginUIEntrypointItem(
                    id = "sidecar:existing_panel",
                    kind = "sidecar_web_ui",
                    pluginId = "existing",
                    pluginName = "Existing",
                    sidecarId = "existing_panel",
                    title = "Server Title",
                    hasGlobal = true,
                    hasAuxPane = true,
                    globalTitle = "Server Title"
                )
            ),
            plugins = listOf(
                // Already present in uiEntrypoints -> must NOT duplicate
                CascadePluginItem(
                    id = "existing",
                    name = "Existing",
                    enabled = true,
                    installed = true,
                    webUiSidecarId = "existing_panel",
                    webUiLabel = "Legacy Label"
                ),
                // Enabled plugin with webUiSidecarId -> synthesized
                CascadePluginItem(
                    id = "legacy-board",
                    name = "Legacy Board",
                    description = "Web panel",
                    enabled = true,
                    installed = true,
                    webUiSidecarId = "legacy_panel",
                    webUiLabel = "Custom Legacy"
                ),
                // Disabled / blocked / needsReview -> must NOT synthesize
                CascadePluginItem(
                    id = "disabled-plugin",
                    name = "Disabled",
                    enabled = false,
                    installed = true,
                    webUiSidecarId = "disabled_panel"
                ),
                CascadePluginItem(
                    id = "blocked-plugin",
                    name = "Blocked",
                    enabled = true,
                    installed = true,
                    blockedByOrgPolicy = true,
                    webUiSidecarId = "blocked_panel"
                ),
                CascadePluginItem(
                    id = "review-plugin",
                    name = "Review",
                    enabled = true,
                    installed = true,
                    needsReview = true,
                    webUiSidecarId = "review_panel"
                )
            )
        )

        val store = PluginUIEntrypointStore()
        store.updateFromResponse(resp)

        assertEquals(2, store.globalEntrypoints.value.size)
        val existing = store.findGlobalEntrypoint("sidecar:existing_panel")
        assertNotNull(existing)
        assertEquals("Server Title", existing?.displayTitle)

        val synthesized = store.findGlobalEntrypoint("sidecar:legacy_panel")
        assertNotNull(synthesized)
        assertTrue(synthesized!!.isSidecarWebUi)
        assertEquals("Custom Legacy", synthesized.displayTitle)
        assertEquals("legacy_panel", synthesized.sidecarId)
        assertEquals("legacy-board", synthesized.pluginId)

        assertNull(store.findGlobalEntrypoint("sidecar:disabled_panel"))
        assertNull(store.findGlobalEntrypoint("sidecar:blocked_panel"))
        assertNull(store.findGlobalEntrypoint("sidecar:review_panel"))
    }

    // --- 4. Demo Mode entrypoints ---

    @Test
    fun `demoEntrypoints exposes 2 global and 1 auxPaneOnly matching iOS`() {
        val demo = PluginUIEntrypointStore.demoEntrypoints()
        assertEquals(3, demo.size)

        val store = PluginUIEntrypointStore()
        store.updateFromResponse(CascadePluginsResponse(uiEntrypoints = demo), scopeKey = "demo")

        assertEquals(2, store.globalEntrypoints.value.size)
        assertEquals(
            listOf("mcp:demo_tasks:open_tasks", "mcp:demo_triage:open_triage"),
            store.globalEntrypoints.value.map { it.id }
        )
        assertEquals(1, store.auxPaneOnlyEntrypoints.value.size)
        assertEquals("mcp:demo_ppt:open_confirm_ui", store.auxPaneOnlyEntrypoints.value.first().id)

        assertTrue(store.isTargetAvailable("mcp:demo_tasks:open_tasks"))
        assertTrue(store.isTargetAvailable("mcp:demo_triage:open_triage"))
        assertFalse(store.isTargetAvailable("mcp:demo_ppt:open_confirm_ui"))
    }

    // --- 5. Global surface hostCapabilities & GlobalMcpAppParser ---

    @Test
    fun `AgentEmbedSecurityPolicy omits message capability on global surface`() {
        val inlineCaps = AgentEmbedSecurityPolicy.hostCapabilityNames(isGlobalSurface = false)
        assertEquals(setOf("openLinks", "serverTools", "serverResources", "message"), inlineCaps)

        val globalCaps = AgentEmbedSecurityPolicy.hostCapabilityNames(isGlobalSurface = true)
        assertEquals(setOf("openLinks", "serverTools", "serverResources"), globalCaps)
        assertFalse(globalCaps.contains("message"))
    }

    @Test
    fun `GlobalMcpAppParser builds embed src and extracts launch result and HTML`() {
        assertEquals(
            "ui://tasks/app.html?serverName=demo_tasks",
            GlobalMcpAppParser.buildEffectiveEmbedSrc("ui://tasks/app.html", "demo_tasks")
        )
        assertEquals(
            "ui://tasks/app.html?view=all&serverName=demo_tasks",
            GlobalMcpAppParser.buildEffectiveEmbedSrc("ui://tasks/app.html?view=all", "demo_tasks")
        )
        assertEquals(
            "ui://tasks/app.html?serverName=already",
            GlobalMcpAppParser.buildEffectiveEmbedSrc("ui://tasks/app.html?serverName=already", "demo_tasks")
        )

        assertEquals(
            """{"items":[1]}""",
            GlobalMcpAppParser.extractCallToolResultJson("""{"callToolResultJson":"{\"items\":[1]}"}""")
        )
        assertEquals(
            """{"ok":true}""",
            GlobalMcpAppParser.extractCallToolResultJson("""{"call_tool_result_json":"{\"ok\":true}"}""")
        )
        assertEquals(
            "<html><body>Hi</body></html>",
            GlobalMcpAppParser.extractResourceHtml("""{"content":"<html><body>Hi</body></html>"}""")
        )
        assertEquals(
            "<div>From contents</div>",
            GlobalMcpAppParser.extractResourceHtml("""{"contents":[{"uri":"ui://a","text":"<div>From contents</div>"}]}""")
        )
        assertNull(GlobalMcpAppParser.extractResourceHtml("""{"contents":[]}"""))
    }

    // --- 6. Marketplace policy error classifier ---

    @Test
    fun `MarketplaceErrorClassifier classifies policy errors across codes and locales`() {
        val policySamples = listOf(
            "POLICY_BLOCKED: marketplace disabled",
            "ADMIN_POLICY_BLOCKED",
            "MARKETPLACE_DISABLED_BY_ADMIN",
            "Disabled by your organization administrator",
            "Blocked by enterprise policy",
            "管理員已停用外掛市場",
            "組織原則已停用外掛市集",
            "该组织管理员已禁用插件市场"
        )
        for (sample in policySamples) {
            val result = MarketplaceErrorClassifier.classify(sample)
            assertTrue("Expected PolicyDisabled for: $sample", result is MarketplaceFailureResult.PolicyDisabled)
        }

        // HTTP 403 -> PolicyDisabled
        val err403 = MarketplaceErrorClassifier.classify(
            HttpStatusException(statusCode = 403, message = "HTTP 403: Forbidden", mgyErrorCode = null)
        )
        assertTrue(err403 is MarketplaceFailureResult.PolicyDisabled)

        // Response-level policy flag / code
        assertTrue(
            MarketplaceErrorClassifier.isPolicyResponse(
                MarketplaceSearchResponse(ok = false, marketplaceDisabled = true)
            )
        )
        assertTrue(
            MarketplaceErrorClassifier.isPolicyResponse(
                MarketplaceSearchResponse(ok = false, code = "POLICY_BLOCKED")
            )
        )
        assertTrue(
            MarketplaceErrorClassifier.isPolicyResponse(
                MarketplaceSearchResponse(ok = false, error = "組織管理員已停用外掛市集")
            )
        )
        assertFalse(
            MarketplaceErrorClassifier.isPolicyResponse(
                MarketplaceSearchResponse(ok = true, items = emptyList())
            )
        )

        // Non-policy errors remain LoadError (including digits containing 403 like port 40321)
        val transient = MarketplaceErrorClassifier.classify("Connection refused on port 40321", statusCode = 502)
        assertTrue(transient is MarketplaceFailureResult.LoadError)
        assertEquals("Connection refused on port 40321", (transient as MarketplaceFailureResult.LoadError).message)

        val emptyErr = MarketplaceErrorClassifier.classify("")
        assertTrue(emptyErr is MarketplaceFailureResult.LoadError)
    }
}
