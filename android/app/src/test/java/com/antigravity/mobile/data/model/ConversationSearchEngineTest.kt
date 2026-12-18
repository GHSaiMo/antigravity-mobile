package com.antigravity.mobile.data.model

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ConversationSearchEngineTest {

    @Test
    fun parseTermsSplitsAndDeduplicatesCaseInsensitively() {
        assertTrue(ConversationSearchEngine.parseTerms("   \n\t ").isEmpty())
        assertEquals(listOf("HTTP", "429"), ConversationSearchEngine.parseTerms("HTTP 429 http"))
        assertEquals(listOf("foo", "bar"), ConversationSearchEngine.parseTerms("  foo   bar\nFOO "))
    }

    @Test
    fun searchesLoadedMessagesAcrossRolesToolsThinkingAndArtifacts() {
        val m1 = GatewayMessageItem(
            id = "m1",
            type = "user",
            role = "user",
            text = "Please fix the HTTP 429 rate limit error in Save & Test"
        )
        val m2 = GatewayMessageItem(
            id = "m2",
            type = "tools",
            role = "assistant",
            toolDetails = listOf(
                ToolDetailItem(
                    name = "run_command",
                    summary = "grep 429",
                    command = "rg HTTP_429 internal/proxy/ls_model_response.go"
                )
            )
        )
        val m3 = GatewayMessageItem(
            id = "m3",
            type = "agent",
            role = "assistant",
            text = "Fixed cleanly.",
            thinking = "Need to format HTTP 429 JSON cleanly for mobile users",
            artifacts = listOf(ArtifactItem(uri = "file:///tmp/walkthrough.md", title = "walkthrough.md"))
        )

        val turn1 = ConversationTurn(
            id = "turn-m1",
            turnIndex = 1,
            userMessage = m1,
            messages = listOf(m1, m2),
            firstMessageId = "m1",
            promptSummary = "Please fix the HTTP 429",
            totalTools = 1,
            toolNames = listOf("run_command"),
            artifacts = emptyList(),
            hasError = false,
            isActive = false,
            modelName = "Gemini 4 Neon",
            isLoaded = true
        )
        val turn2 = ConversationTurn(
            id = "turn-m3",
            turnIndex = 2,
            userMessage = null,
            messages = listOf(m3),
            firstMessageId = "m3",
            promptSummary = "Follow-up",
            totalTools = 0,
            toolNames = emptyList(),
            artifacts = m3.artifacts.orEmpty(),
            hasError = false,
            isActive = false,
            modelName = "Gemini 4 Neon",
            isLoaded = true
        )

        val single = ConversationSearchEngine.search("429", listOf(turn1, turn2))
        assertEquals(3, single.hits.size)
        assertEquals(2, single.matchedTurnCount)
        assertEquals(ConversationSearchSource.USER, single.hits[0].source)
        assertEquals("m1", single.hits[0].messageId)
        assertEquals(ConversationSearchSource.TOOL, single.hits[1].source)
        assertEquals("m2", single.hits[1].messageId)
        assertEquals(ConversationSearchSource.THINKING, single.hits[2].source)
        assertEquals("m3", single.hits[2].messageId)

        // Cross-field multi-term match within the same message (agent content + artifact title)
        val cross = ConversationSearchEngine.search("cleanly walkthrough.md", listOf(turn1, turn2))
        assertEquals(1, cross.hits.size)
        assertEquals("m3", cross.hits[0].messageId)
        assertEquals(ConversationSearchSource.AGENT, cross.hits[0].source)
    }

    @Test
    fun searchesUnloadedOutlineTurnsAndMarksHasUnloadedTurns() {
        val unloadedTurn = ConversationTurn(
            id = "turn-old",
            turnIndex = 1,
            userMessage = null,
            messages = emptyList(),
            firstMessageId = "step-0",
            promptSummary = "排查 Android KaTeX 公式渲染问题",
            totalTools = 2,
            toolNames = listOf("grep_search"),
            artifacts = emptyList(),
            hasError = false,
            isActive = false,
            modelName = null,
            isLoaded = false
        )

        val result = ConversationSearchEngine.search("katex", listOf(unloadedTurn))
        assertTrue(result.hasUnloadedTurns)
        assertEquals(1, result.hits.size)
        assertNull(result.hits[0].messageId)
        assertEquals(ConversationSearchSource.OUTLINE, result.hits[0].source)
        assertEquals(1, result.hits[0].highlights.size)
    }

    @Test
    fun hugeToolOutputBuildsBoundedSnippetWithValidHighlight() {
        val prefix = "log line normal output\n".repeat(4000)
        val suffix = " trailing output line\n".repeat(4000)
        val raw = "${prefix}CRITICAL_NEEDLE_TOKEN_98765 happened here$suffix"

        val snippet = ConversationSearchEngine.buildSnippet(raw, listOf("critical_needle_token_98765"), maxLength = 120)!!
        assertTrue(snippet.text.startsWith("…"))
        assertTrue(snippet.text.endsWith("…"))
        assertTrue(snippet.text.length <= 122)
        assertEquals(1, snippet.highlights.size)
        val r = snippet.highlights[0]
        assertEquals("CRITICAL_NEEDLE_TOKEN_98765", snippet.text.substring(r.start, r.end))
    }

    @Test
    fun overlappingTermsAndSurrogateEmojiStayNonOverlappingAndSafe() {
        val text = "🚀 测试报错 error_code 与 error 在同一行里的非重叠高亮 ✅"
        val ranges = ConversationSearchEngine.findHighlightRanges(text, listOf("error", "error_code"))
        assertEquals(2, ranges.size)
        assertTrue(ranges[0].end <= ranges[1].start)
        assertEquals("error_code", text.substring(ranges[0].start, ranges[0].end))
        assertEquals("error", text.substring(ranges[1].start, ranges[1].end))
    }

    @Test
    fun hitCountCountsOccurrencesAndCapsPathologicalInput() {
        val repeated = List(4) { "alpha beta" }.joinToString(" ") + " alpha"
        assertEquals(5, ConversationSearchEngine.buildSnippet(repeated, listOf("alpha"))!!.hitCount)
        assertEquals(4, ConversationSearchEngine.buildSnippet(repeated, listOf("alpha", "beta"))!!.hitCount)
        assertEquals(99, ConversationSearchEngine.buildSnippet("a ".repeat(500), listOf("a"))!!.hitCount)
    }
}
