package com.antigravity.mobile.data.service

import org.junit.Assert.assertEquals
import org.junit.Test

class FlavorFileOpenPolicyTest {
    @Test
    fun playFlavorNeverUsesPackageArchiveMimeForApk() {
        assertEquals(
            "application/octet-stream",
            FlavorFileOpenPolicy.externalOpenMimeType("apk", "*/*")
        )
        assertEquals(
            "application/octet-stream",
            FlavorFileOpenPolicy.mediaStoreMimeType("APK", "*/*")
        )
        assertEquals(
            "application/pdf",
            FlavorFileOpenPolicy.externalOpenMimeType("pdf", "application/pdf")
        )
        assertEquals(
            "application/octet-stream",
            FlavorFileOpenPolicy.mediaStoreMimeType("conf", "*/*")
        )
    }
}
