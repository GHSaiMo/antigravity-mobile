package com.antigravity.mobile.ui.util

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class DictationPunctuationTest {

    @Test
    fun defaultStripsTrailingPunctuationAndPreservesInternal() {
        val a = DictationTranscriptAssembler()
        a.beginSession("")
        assertEquals(
            "帮我看一下这个报错，然后修一下",
            a.applyFinal("帮我看一下这个报错，然后修一下。", keepTrailingPunctuation = false)
        )
        assertEquals(
            "帮我看一下这个报错，然后修一下",
            a.currentDisplayText(keepTrailingPunctuation = false)
        )
    }

    @Test
    fun keepModePreservesTrailingPunctuation() {
        val a = DictationTranscriptAssembler()
        a.beginSession("")
        assertEquals(
            "帮我看一下这个报错。",
            a.applyFinal("帮我看一下这个报错。", keepTrailingPunctuation = true)
        )
    }

    @Test
    fun sameSessionMultiSegmentRestoresOriginalQuestionMark() {
        val a = DictationTranscriptAssembler()
        a.beginSession("")
        assertEquals(
            "这个末尾怎么要加标点",
            a.applyFinal("这个末尾怎么要加标点？", keepTrailingPunctuation = false)
        )
        assertEquals(
            "这个末尾怎么要加标点？能不能默认关掉",
            a.applyFinal("能不能默认关掉。", keepTrailingPunctuation = false)
        )
    }

    @Test
    fun crossSessionContinuationRestoresExactStrippedMark() {
        val a = DictationTranscriptAssembler()
        a.beginSession("")
        val first = a.applyFinal("为什么这里有标点？", keepTrailingPunctuation = false)
        assertEquals("为什么这里有标点", first)

        a.beginSession(first.orEmpty())
        assertEquals("为什么这里有标点", a.currentDisplayText(keepTrailingPunctuation = false))
        assertEquals(
            "为什么这里有标点？能不能加个开关",
            a.applyInterim("能不能加个开关", keepTrailingPunctuation = false)
        )
        assertEquals(
            "为什么这里有标点？能不能加个开关",
            a.applyFinal("能不能加个开关。", keepTrailingPunctuation = false)
        )
    }

    @Test
    fun continuationOntoManualDraftInsertsAppropriatePunctuation() {
        // Chinese
        val cn = DictationTranscriptAssembler()
        cn.beginSession("帮我检查一下日志")
        assertEquals(
            "帮我检查一下日志。顺便把缓存清掉",
            cn.applyFinal("顺便把缓存清掉。", keepTrailingPunctuation = false)
        )

        // Mixed CN+EN ending in English word
        val mixed = DictationTranscriptAssembler()
        mixed.beginSession("看看 MGY")
        assertEquals(
            "看看 MGY。为什么末尾有标点",
            mixed.applyFinal("为什么末尾有标点。", keepTrailingPunctuation = false)
        )

        // Pure English
        val en = DictationTranscriptAssembler()
        en.beginSession("Check the server logs")
        assertEquals(
            "Check the server logs. and restart it",
            en.applyFinal("and restart it.", keepTrailingPunctuation = false)
        )

        // keep=true still inserts missing separator
        val keep = DictationTranscriptAssembler()
        keep.beginSession("先检查配置")
        assertEquals(
            "先检查配置。然后再重启。",
            keep.applyFinal("然后再重启。", keepTrailingPunctuation = true)
        )
    }

    @Test
    fun avoidsDoublePunctuationAndPreservesEllipsisFilenamesSlashAndNewlines() {
        val existing = DictationTranscriptAssembler()
        existing.beginSession("先检查配置。")
        assertEquals("先检查配置。然后再重启", existing.applyFinal("然后再重启。", false))

        val leadingComma = DictationTranscriptAssembler()
        leadingComma.beginSession("先检查配置")
        assertEquals("先检查配置，然后再重启", leadingComma.applyFinal("，然后再重启。", false))

        assertEquals("等等...", DictationPunctuation.stripTrailingPunctuation("等等...").body)
        assertEquals("帮我看一下 main.go", DictationPunctuation.stripTrailingPunctuation("帮我看一下 main.go.").body)
        assertEquals("/plan 帮我重构这个模块", DictationPunctuation.joinSegments("/plan", "帮我重构这个模块"))
        assertEquals("第一行\n第二行", DictationPunctuation.joinSegments("第一行\n", "第二行"))
        assertEquals("hello world", DictationPunctuation.joinSegments("hello ", "world"))
    }

    @Test
    fun cancelRestoresDraftAndPreservesCrossTurnMemory() {
        val a = DictationTranscriptAssembler()
        a.beginSession("")
        val first = a.applyFinal("这样对吗？", false)
        assertEquals("这样对吗", first)

        a.beginSession(first.orEmpty())
        a.applyInterim("误触", false)
        val restored = a.cancelSession()
        assertEquals("这样对吗", restored)

        a.beginSession(restored)
        assertEquals("这样对吗？再确认一下", a.applyFinal("再确认一下。", false))
    }

    @Test
    fun lonePunctuationNoiseIsIgnored() {
        val a = DictationTranscriptAssembler()
        a.beginSession("")
        assertNull(a.applyFinal("。", false))
        assertFalse(a.recognizedNewSpeech)
    }

    @Test
    fun livePreviewPartsDistinguishesCommittedAndInterim() {
        val a = DictationTranscriptAssembler()
        a.beginSession("")
        assertTrue(a.livePreviewParts(false).isEmpty)

        a.applyInterim("正在说第一句。", false)
        val p1 = a.livePreviewParts(false)
        assertEquals("", p1.committed)
        assertEquals("正在说第一句", p1.interim)

        a.applyFinal("说完了第一句。", false)
        val p2 = a.livePreviewParts(false)
        assertEquals("说完了第一句", p2.committed)
        assertEquals("", p2.interim)

        a.applyInterim("继续第二句。", false)
        val p3 = a.livePreviewParts(false)
        assertEquals("说完了第一句。", p3.committed)
        assertEquals("继续第二句", p3.interim)
        assertEquals(a.currentDisplayText(false), p3.fullText)
    }

    @Test
    fun applyReplacePreservesPreSessionDraftAndRestoredPunctuation() {
        val a = DictationTranscriptAssembler()
        a.beginSession("")
        val first = a.applyFinal("这样对吗？", false)
        assertEquals("这样对吗", first)

        a.beginSession(first.orEmpty())
        a.applyFinal("嗯那个帮我改一下。", false)
        assertEquals("这样对吗？帮我改一下", a.applyReplace("帮我改一下。", false))
        val p = a.livePreviewParts(false)
        assertEquals("这样对吗？帮我改一下", p.committed)
        assertEquals("", p.interim)

        assertEquals("这样对吗？帮我改一下。", a.applyReplace("帮我改一下。", true))
    }
}
