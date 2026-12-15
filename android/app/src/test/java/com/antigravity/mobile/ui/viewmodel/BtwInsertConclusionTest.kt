package com.antigravity.mobile.ui.viewmodel

import com.antigravity.mobile.data.model.ModelDefaults
import com.antigravity.mobile.data.model.ModelOption
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class BtwInsertConclusionTest {

    @Test
    fun btwQuickLightModelsExcludesOrchestratorAndActiveModelAndDedupsFamilies() {
        val catalog = listOf(
            ModelOption(id = "gemini-pro-orchestrator-neon", name = "Orchestrator (Neon)", provider = "orchestrator"),
            ModelOption(id = "gemini-4-hydrogen-high", name = "Gemini 4 Hydrogen (High)", provider = "gemini"),
            ModelOption(id = "gemini-4-neon-high", name = "Gemini 4 Neon (High)", provider = "gemini"),
            ModelOption(id = "gemini-4-neon-low", name = "Gemini 4 Neon (Low)", provider = "gemini"),
            ModelOption(id = "gemini-4-carbon-medium", name = "Gemini 4 Carbon (Medium)", provider = "gemini"),
            ModelOption(id = "gemini-4-carbon-low", name = "Gemini 4 Carbon (Low)", provider = "gemini"),
            ModelOption(id = "claude-opus-5-5-high", name = "Claude Opus 5.5 (High)", provider = "claude"),
            ModelOption(id = "claude-sonnet-5-5-low", name = "Claude Sonnet 5.5 (Low)", provider = "claude"),
        )

        val quick = ModelDefaults.btwQuickLightModels(
            options = catalog,
            excludingModelId = "gemini-4-neon-low",
            limit = 3
        )

        assertEquals(2, quick.size)
        assertEquals(listOf("gemini-4-carbon-low", "claude-sonnet-5-5-low"), quick.map { it.id })
        assertFalse(quick.any { it.id.contains("orchestrator") })
        assertFalse(quick.any { it.id == "gemini-4-neon-low" })
    }

    @Test
    fun preservesFullConclusionBeyond1600CharsWhenParentDraftIsEmpty() {
        val longConclusion = "旁路深度分析结论：\n" + "甲乙丙丁戊己庚辛壬癸".repeat(450) + "\n【完整结尾标记】"
        assertTrue("test input must exceed 1600 chars", longConclusion.length > 4500)

        val merged = mergeConclusionIntoParentDraft(existing = "", conclusion = "  $longConclusion  ")

        assertEquals(longConclusion, merged)
    }

    @Test
    fun appendsFullConclusionAfterExistingParentDraftWithDoubleNewline() {
        val existing = "  主会话已有草稿内容  "
        val longConclusion = "第二段旁路结论：" + "0123456789".repeat(300) + "-TAIL"
        assertTrue(longConclusion.length > 3000)

        val merged = mergeConclusionIntoParentDraft(existing = existing, conclusion = longConclusion)

        assertEquals("主会话已有草稿内容\n\n$longConclusion", merged)
    }

    @Test
    fun returnsNullForBlankConclusion() {
        assertNull(mergeConclusionIntoParentDraft(existing = "已有草稿", conclusion = "   \n\t  "))
        assertNull(mergeConclusionIntoParentDraft(existing = null, conclusion = ""))
    }
}
