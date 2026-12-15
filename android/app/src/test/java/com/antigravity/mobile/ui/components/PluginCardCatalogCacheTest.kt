package com.antigravity.mobile.ui.components

import com.antigravity.mobile.data.model.CascadePluginItem
import com.antigravity.mobile.data.model.CascadePluginsResponse
import com.antigravity.mobile.data.model.PluginAuthProviderItem
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class PluginCardCatalogCacheTest {

    @Test
    fun resolvesCloudflareMcpOAuthNeedsAuth() {
        val resp = CascadePluginsResponse(
            plugins = listOf(
                CascadePluginItem(
                    id = "cloudflare",
                    catalogId = "antigravity-plugins-partners/plugin/cloudflare",
                    name = "Cloudflare",
                    enabled = true,
                    installed = true,
                    authStatus = "needs_auth",
                    authAction = "mcp_oauth",
                    authMcpServer = "cloudflare_cloudflare",
                    authReason = "OAuth authentication required"
                )
            )
        )

        val state = PluginCardCatalogCache.resolveState("antigravity-plugins-partners/plugin/cloudflare", resp)
        assertTrue(state is PluginCardResolvedState.InstalledNeedsAuth)
        val needsAuth = state as PluginCardResolvedState.InstalledNeedsAuth
        assertEquals("Cloudflare", needsAuth.displayName)
        assertEquals(
            PluginCardAuthTarget.McpOAuth("cloudflare_cloudflare", "Cloudflare"),
            needsAuth.action
        )
        assertEquals("OAuth authentication required", needsAuth.reason)
    }

    @Test
    fun fallsBackToProvidersListOnOlderGateway() {
        val resp = CascadePluginsResponse(
            plugins = listOf(
                CascadePluginItem(
                    id = "gmail",
                    name = "Gmail",
                    enabled = true,
                    installed = true
                )
            ),
            providers = listOf(
                PluginAuthProviderItem(
                    id = "gmail:google",
                    name = "Gmail (google)",
                    plugin = "gmail",
                    provider = "google",
                    signedIn = false,
                    needsAuth = true,
                    needsAuthReason = "Please sign in"
                )
            )
        )

        val state = PluginCardCatalogCache.resolveState("antigravity-plugins-official/plugin/gmail", resp)
        assertTrue(state is PluginCardResolvedState.InstalledNeedsAuth)
        val needsAuth = state as PluginCardResolvedState.InstalledNeedsAuth
        assertEquals(
            PluginCardAuthTarget.PluginAuth("gmail", "google", "Gmail (google)"),
            needsAuth.action
        )
    }

    @Test
    fun distinguishesDisabledOrgBlockedReadyAndSkillSlugCollision() {
        val resp = CascadePluginsResponse(
            plugins = listOf(
                CascadePluginItem(
                    id = "notion",
                    catalogId = "antigravity-plugins-partners/plugin/notion",
                    name = "Notion",
                    enabled = true,
                    installed = true,
                    authStatus = "signed_in"
                ),
                CascadePluginItem(
                    id = "stripe",
                    name = "Stripe",
                    enabled = false,
                    installed = true,
                    blockedByOrgPolicy = false
                ),
                CascadePluginItem(
                    id = "blocked-plug",
                    name = "Blocked",
                    enabled = false,
                    installed = true,
                    blockedByOrgPolicy = true
                )
            )
        )

        assertEquals(
            PluginCardResolvedState.InstalledReady("Notion"),
            PluginCardCatalogCache.resolveState("antigravity-plugins-partners/plugin/notion", resp)
        )
        assertEquals(
            PluginCardResolvedState.InstalledDisabled("Stripe", blockedByOrg = false),
            PluginCardCatalogCache.resolveState("antigravity-plugins-partners/plugin/stripe", resp)
        )
        assertEquals(
            PluginCardResolvedState.InstalledDisabled("Blocked", blockedByOrg = true),
            PluginCardCatalogCache.resolveState("blocked-plug", resp)
        )
        assertEquals(
            PluginCardResolvedState.NotInstalled,
            PluginCardCatalogCache.resolveState("antigravity-plugins-partners/skill/notion", resp)
        )
    }
}
