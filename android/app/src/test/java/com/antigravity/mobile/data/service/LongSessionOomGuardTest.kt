package com.antigravity.mobile.data.service

import android.content.Context
import android.content.ContextWrapper
import com.antigravity.mobile.data.model.CachedChatSession
import com.antigravity.mobile.data.model.GatewayMessageItem
import com.antigravity.mobile.data.model.ThinkingBlockItem
import com.antigravity.mobile.data.model.ToolDetailItem
import com.antigravity.mobile.ui.components.TIMELINE_INITIAL_VISIBLE_ENTRIES
import com.antigravity.mobile.ui.components.TIMELINE_VISIBLE_STEP_INCREMENT
import com.antigravity.mobile.ui.components.progressiveTimelineWindow
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.io.RandomAccessFile

class LongSessionOomGuardTest {

    @get:Rule
    val tempFolder = TemporaryFolder()

    @Test
    fun normalSessionTakesZeroCopyFastPath() {
        val session = CachedChatSession(
            cascadeId = "cid-normal",
            messages = listOf(
                GatewayMessageItem(id = "u-1", type = "user", role = "user", text = "hi", content = "hi"),
                GatewayMessageItem(
                    id = "t-2",
                    type = "tools",
                    role = "tools",
                    text = "Worked for 3s",
                    content = "Worked for 3s",
                    toolCount = 2,
                    toolNames = listOf("view_file", "run_command"),
                    toolDetails = listOf(
                        ToolDetailItem(name = "view_file", status = "done", stepIndex = 1),
                        ToolDetailItem(name = "run_command", status = "done", stepIndex = 2, output = "ok")
                    ),
                    thinking = "short thought",
                    thinkingBlocks = listOf(ThinkingBlockItem(stepIndex = 1, text = "short thought"))
                )
            )
        )
        val out = CacheManager.compactSessionForDiskPersistence(session)
        assertSame(session, out)
    }

    @Test
    fun megaTurnCompactsToolDetailsWhilePreservingToolCountAndPrioritySteps() {
        val details = (0 until 5000).map { i ->
            val st = when (i) {
                12 -> "error"
                4999 -> "running"
                else -> "done"
            }
            ToolDetailItem(
                name = "run_command",
                status = st,
                stepIndex = i + 1,
                command = "cmd-$i",
                output = "output-line-$i"
            )
        }
        val names = (0 until 5000).map { "tool_$it" }
        val blocks = (0 until 400).map { ThinkingBlockItem(stepIndex = it + 1, text = "thought $it") }
        val megaThinking = "T".repeat(120_000)

        val session = CachedChatSession(
            cascadeId = "cid-mega-turn",
            hasMore = false,
            nextOffset = 0,
            messages = listOf(
                GatewayMessageItem(id = "u-0", type = "user", role = "user", text = "/goal", content = "/goal"),
                GatewayMessageItem(
                    id = "tools-1",
                    type = "tools",
                    role = "tools",
                    text = "已思考并执行 5000 项操作",
                    content = "已思考并执行 5000 项操作",
                    toolCount = 5000,
                    toolNames = names,
                    toolDetails = details,
                    thinkingBlocks = blocks,
                    thinking = megaThinking
                )
            )
        )

        val compacted = CacheManager.compactSessionForDiskPersistence(session)
        assertEquals(2, compacted.messages.size)
        assertFalse(compacted.hasMore)

        val tools = compacted.messages[1]
        assertEquals(5000, tools.toolCount)
        assertEquals(CacheManager.MAX_DISK_TOOL_DETAILS_PER_MESSAGE, tools.toolDetails?.size)
        assertEquals(CacheManager.MAX_DISK_TOOL_NAMES_PER_MESSAGE, tools.toolNames?.size)
        assertEquals(CacheManager.MAX_DISK_THINKING_BLOCKS_PER_MESSAGE, tools.thinkingBlocks?.size)
        assertTrue((tools.thinking?.length ?: 0) <= CacheManager.MAX_DISK_THINKING_DUP_BYTES)

        val kept = tools.toolDetails.orEmpty()
        assertTrue(kept.any { it.status == "error" && it.command == "cmd-12" })
        assertTrue(kept.any { it.status == "running" && it.command == "cmd-4999" })
        for (i in 1 until kept.size) {
            assertTrue((kept[i].stepIndex ?: 0) > (kept[i - 1].stepIndex ?: 0))
        }
    }

    @Test
    fun oversizedMultiTurnSessionTrimsOldestMessagesAndAdvancesOffset() {
        val bigText = "X".repeat(60_000) // ~120 KiB per msg (text + content) -> 100 msgs = ~12 MiB > 6 MiB budget
        val msgs = (0 until 100).map { i ->
            GatewayMessageItem(
                id = "msg-$i",
                type = "agent",
                role = "assistant",
                text = bigText,
                content = bigText
            )
        }
        val session = CachedChatSession(
            cascadeId = "cid-multi-turn-12mb",
            hasMore = false,
            nextOffset = 10,
            messages = msgs
        )

        val trimmed = CacheManager.compactSessionForDiskPersistence(session)
        assertTrue(trimmed.messages.size < msgs.size)
        assertTrue(trimmed.messages.isNotEmpty())
        assertEquals("msg-99", trimmed.messages.last().id)
        assertTrue(trimmed.hasMore)
        assertEquals(10 + (msgs.size - trimmed.messages.size), trimmed.nextOffset)
    }

    @Test
    fun loadSessionSkipsAndDeletesOversizedLegacyFileWithoutReadingIntoHeap() {
        val root = tempFolder.newFolder("oversized-cache")
        val ctx = object : ContextWrapper(null) {
            override fun getApplicationContext(): Context = this
            override fun getCacheDir(): File = File(root, "cache").apply { mkdirs() }
            override fun getFilesDir(): File = File(root, "files").apply { mkdirs() }
        }
        val mgr = CacheManager(ctx)
        val sessionsDir = File(File(ctx.cacheDir, "AntigravityCache"), "sessions").apply { mkdirs() }
        val hugeFile = File(sessionsDir, "cid_legacy_huge.json")
        // Create a sparse 25 MiB file (> MAX_LOADABLE_DISK_SESSION_BYTES = 24 MiB)
        RandomAccessFile(hugeFile, "rw").use { raf ->
            raf.setLength(CacheManager.MAX_LOADABLE_DISK_SESSION_BYTES + 1024L * 1024L)
        }
        assertTrue(hugeFile.exists())

        val loaded = mgr.loadSession("cid_legacy_huge")
        assertNull(loaded)
        assertFalse("Oversized legacy cache file should be evicted", hugeFile.exists())
    }

    @Test
    fun progressiveTimelineWindowCapsInitialRowsAndExpandsIncrementally() {
        val normal = (1..40).toList()
        val (normalVis, normalHidden) = progressiveTimelineWindow(normal, TIMELINE_INITIAL_VISIBLE_ENTRIES)
        assertEquals(40, normalVis.size)
        assertEquals(0, normalHidden)

        val huge = (1..1500).toList()
        val (vis1, hidden1) = progressiveTimelineWindow(huge, TIMELINE_INITIAL_VISIBLE_ENTRIES)
        assertEquals(TIMELINE_INITIAL_VISIBLE_ENTRIES, vis1.size)
        assertEquals(1500 - TIMELINE_INITIAL_VISIBLE_ENTRIES, hidden1)
        assertEquals(1500, vis1.last())
        assertEquals(1500 - TIMELINE_INITIAL_VISIBLE_ENTRIES + 1, vis1.first())

        val (vis2, hidden2) = progressiveTimelineWindow(
            huge,
            TIMELINE_INITIAL_VISIBLE_ENTRIES + TIMELINE_VISIBLE_STEP_INCREMENT
        )
        assertEquals(TIMELINE_INITIAL_VISIBLE_ENTRIES + TIMELINE_VISIBLE_STEP_INCREMENT, vis2.size)
        assertEquals(1500 - vis2.size, hidden2)
        assertEquals(1500, vis2.last())
    }
}
