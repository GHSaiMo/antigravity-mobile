package com.antigravity.mobile.ui.viewmodel

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class BtwInsertConclusionTest {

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
