package com.antigravity.mobile.data.model

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class ProjectAliasKeyTest {

    @Test
    fun virtualProjectsProduceDistinctProjectAliasKeys() {
        val notes = ProjectItem(
            rawId = "proj-virtual-notes",
            name = "Personal Notes",
            uri = "",
            path = "",
            isWorkspace = false,
            isVirtual = true
        )
        val research = ProjectItem(
            rawId = "proj-virtual-research",
            name = "Research Hub",
            alias = "研究资料",
            uri = "",
            path = "",
            isWorkspace = false,
            isVirtual = true
        )

        assertTrue(notes.isVirtualProject)
        assertFalse(notes.isPureChat)
        assertEquals("project:proj-virtual-notes", notes.aliasKey)
        assertEquals("project:proj-virtual-research", research.aliasKey)
        assertNotEquals(notes.aliasKey, research.aliasKey)
    }

    @Test
    fun localAndPureChatProjectsResolveExpectedAliasKeys() {
        val local = ProjectItem(
            rawId = "proj-local",
            name = "antigravity-mobile",
            uri = "file:///Users/dev/antigravity-mobile",
            path = "/Users/dev/antigravity-mobile",
            isWorkspace = true
        )
        assertEquals("/Users/dev/antigravity-mobile", local.aliasKey)
        assertFalse(local.isVirtualProject)

        val uriOnly = ProjectItem(
            rawId = "proj-cloud",
            name = "cloud-sandbox",
            uri = "cloud://project/proj-cloud",
            path = "",
            isCloud = true
        )
        assertEquals("cloud://project/proj-cloud", uriOnly.aliasKey)
        assertFalse(uriOnly.isVirtualProject)

        val pureChat = ProjectItem(
            rawId = "outside-of-project",
            name = "Chat",
            uri = "",
            path = "",
            isWorkspace = false
        )
        assertEquals("", pureChat.aliasKey)
        assertTrue(pureChat.isPureChat)
    }
}
