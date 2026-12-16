package com.antigravity.mobile.data.service

import okhttp3.HttpUrl.Companion.toHttpUrl
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Test

class MediaUrlResolutionTest {

    @Test
    fun `buildMediaRawUrl forwards cascade_id for relative paths and skips synthetic draft IDs`() {
        val base = "https://r-2b6ce1ef.hk2.multigravity.app"
        val cid = "22890f55-7c40-40b3-9ea0-f8cf84fed417"

        val rel = ApiClient.buildMediaRawUrl(base, "images/Article_77_aistudio_cua_guide.png", cid).toHttpUrl()
        assertEquals("/api/v1/files/raw", rel.encodedPath)
        assertEquals("images/Article_77_aistudio_cua_guide.png", rel.queryParameter("uri"))
        assertEquals(cid, rel.queryParameter("cascade_id"))

        val draftSkipped = ApiClient.buildMediaRawUrl(base, "images/Article_77_aistudio_cua_guide.png", "local_draft_123").toHttpUrl()
        assertNull(draftSkipped.queryParameter("cascade_id"))

        val external = ApiClient.buildMediaRawUrl(base, "https://example.com/a.png", cid)
        assertEquals("https://example.com/a.png", external)

        val existingGatewayRaw = ApiClient.buildMediaRawUrl(base, "$base/api/v1/files/raw?uri=images%2Fa.png", cid).toHttpUrl()
        assertEquals("images/a.png", existingGatewayRaw.queryParameter("uri"))
        assertEquals(cid, existingGatewayRaw.queryParameter("cascade_id"))

        val relativeGatewayRaw = ApiClient.buildMediaRawUrl(base, "/api/v1/files/raw?uri=images%2Fa.png", cid).toHttpUrl()
        assertEquals("images/a.png", relativeGatewayRaw.queryParameter("uri"))
        assertEquals(cid, relativeGatewayRaw.queryParameter("cascade_id"))
    }

    @Test
    fun `mediaCacheKey isolates same relative path across different cascades`() {
        val base = "https://r-2b6ce1ef.hk2.multigravity.app"
        val urlA = ApiClient.buildMediaRawUrl(base, "images/shot.png", "cid-a")
        val urlB = ApiClient.buildMediaRawUrl(base, "images/shot.png", "cid-b")
        assertNotEquals(ApiClient.mediaCacheKey(urlA), ApiClient.mediaCacheKey(urlB))
    }

    @Test
    fun `buildMediaRawUrl encodes Windows paths containing spaces and parentheses`() {
        val base = "https://r-2b6ce1ef.hk2.multigravity.app"
        val raw = "/C:/Users/alice/AppData/Roaming/AGY Lab/brain/1/demo (1).png"
        val resolved = ApiClient.buildMediaRawUrl(base, raw, "cid-win").toHttpUrl()
        assertEquals("/api/v1/files/raw", resolved.encodedPath)
        assertEquals(raw, resolved.queryParameter("uri"))
        assertEquals("cid-win", resolved.queryParameter("cascade_id"))
    }
}
