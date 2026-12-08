package com.antigravity.mobile.data.service

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ConnectionManagerFixedWebLinkTest {

    @Test
    fun officialRelayPortalUrl_extractsPermanentPortalForOfficialHosts() {
        assertEquals(
            "https://825a5a50.multigravity.app",
            ConnectionManager.officialRelayPortalUrl("https://r-825a5a50.tw2.multigravity.app")
        )
        assertEquals(
            "https://825a5a50.multigravity.app",
            ConnectionManager.officialRelayPortalUrl("https://r-825a5a50.hk1.jiuge.space/")
        )
        assertEquals(
            "https://abcd1234.multigravity.app",
            ConnectionManager.officialRelayPortalUrl("https://r-abcd1234.multigravity.app")
        )
        assertEquals(
            "https://abcd1234.multigravity.app",
            ConnectionManager.officialRelayPortalUrl("https://abcd1234.multigravity.app")
        )
    }

    @Test
    fun officialRelayPortalUrl_rejectsNonOfficialOrInvalidHosts() {
        assertNull(ConnectionManager.officialRelayPortalUrl("https://r-825a5a50.my-byo-relay.example"))
        assertNull(ConnectionManager.officialRelayPortalUrl("https://825a5a50.jiuge.space"))
        assertNull(ConnectionManager.officialRelayPortalUrl("http://192.168.50.10:58900"))
        assertNull(ConnectionManager.officialRelayPortalUrl("https://r-nothexzz.tw2.multigravity.app"))
        assertNull(ConnectionManager.officialRelayPortalUrl(""))
        assertNull(ConnectionManager.officialRelayPortalUrl(null))
    }

    @Test
    fun resolveFixedWebAccessLink_prefersOfficialPortalEvenWhenActiveOnLan() {
        val link = ConnectionManager.resolveFixedWebAccessLink(
            primaryCloudUrl = "https://r-825a5a50.tw2.multigravity.app",
            relayUrl = null,
            customUrl = null,
            lanUrl = "http://192.168.50.10:58900",
            activeUrl = "http://192.168.50.10:58900"
        )
        assertEquals("https://825a5a50.multigravity.app", link?.urlString)
        assertTrue(link?.isPermanentPortal == true)
    }

    @Test
    fun resolveFixedWebAccessLink_fallsBackToCustomByoOrLan() {
        val byo = ConnectionManager.resolveFixedWebAccessLink(
            primaryCloudUrl = "https://r-deadbeef.my-vps.example",
            relayUrl = null,
            customUrl = null,
            lanUrl = "http://192.168.1.20:58900",
            activeUrl = "http://192.168.1.20:58900"
        )
        assertEquals("https://r-deadbeef.my-vps.example", byo?.urlString)
        assertFalse(byo?.isPermanentPortal == true)

        val custom = ConnectionManager.resolveFixedWebAccessLink(
            primaryCloudUrl = null,
            relayUrl = null,
            customUrl = "https://home.example.com:58943/",
            lanUrl = "http://192.168.1.20:58900",
            activeUrl = "http://192.168.1.20:58900"
        )
        assertEquals("https://home.example.com:58943", custom?.urlString)
        assertFalse(custom?.isPermanentPortal == true)

        val lanOnly = ConnectionManager.resolveFixedWebAccessLink(
            primaryCloudUrl = null,
            relayUrl = null,
            customUrl = null,
            lanUrl = "http://192.168.1.20:58900/",
            activeUrl = "http://192.168.1.20:58900/"
        )
        assertEquals("http://192.168.1.20:58900", lanOnly?.urlString)
        assertFalse(lanOnly?.isPermanentPortal == true)
    }
}
