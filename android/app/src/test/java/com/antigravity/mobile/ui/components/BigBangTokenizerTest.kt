package com.antigravity.mobile.ui.components

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.Locale

class BigBangTokenizerTest {

    private fun rangesFromTokens(text: String, expectedWords: List<String>): List<IntRange> {
        val ranges = ArrayList<IntRange>(expectedWords.size)
        var cursor = 0
        for (w in expectedWords) {
            val idx = text.indexOf(w, cursor)
            require(idx >= 0) { "Token '$w' not found from offset $cursor in '$text'" }
            ranges.add(idx until (idx + w.length))
            cursor = idx + w.length
        }
        return ranges
    }

    private fun assertValidLosslessDocument(doc: BigBangDocument) {
        assertTrue("Document should emit at least one token", doc.allTokens.isNotEmpty())
        var prevEnd = 0
        for ((idx, tok) in doc.allTokens.withIndex()) {
            assertEquals("globalIndex should be contiguous", idx, tok.globalIndex)
            assertTrue("startOffset >= prevEnd (${tok.startOffset} vs $prevEnd)", tok.startOffset >= prevEnd)
            assertTrue("endOffset > startOffset for '${tok.displayText}'", tok.endOffset > tok.startOffset)
            assertEquals(
                "displayText must match UTF-16 slice in fullText",
                doc.fullText.substring(tok.startOffset, tok.endOffset),
                tok.displayText
            )
            prevEnd = tok.endOffset
        }
        val fullExtract = doc.extractText(0..doc.allTokens.lastIndex)
        assertEquals(doc.fullText.trim(), fullExtract)
    }

    @Test
    fun testStructuredAtomsStayIntact() {
        val text = "Run ./gradlew assembleDirectRelease --no-daemon on mac99 (192.168.50.99:22) at 2026-12-15 21:30 to build v1.3.6-beta.2 from https://github.com/GHSaiMo/Multigravity/pull/42，耗时 3.5s，配置 2C2G / 1C1G / tw2 / mgy-relay / gpt-5.4-codex / \$44.95/年 / ¥109 / +100% / 150-250+ / ~180 GB / 88.3 GB。"
        val doc = BigBangTokenizer.build(plainText = text)
        val tokens = doc.allTokens.map { it.displayText }

        val mustExist = listOf(
            "./gradlew",
            "--no-daemon",
            "mac99",
            "192.168.50.99:22",
            "2026-12-15 21:30",
            "v1.3.6-beta.2",
            "https://github.com/GHSaiMo/Multigravity/pull/42",
            "3.5s",
            "2C2G",
            "1C1G",
            "tw2",
            "mgy-relay",
            "gpt-5.4-codex",
            "\$44.95/年",
            "¥109",
            "+100%",
            "150-250+",
            "~180 GB",
            "88.3 GB"
        )
        for (expected in mustExist) {
            assertTrue("Expected atomic token '$expected' in $tokens", expected in tokens)
        }
        assertFalse("mgy-relay must not shatter into '-relay'", "-relay" in tokens)
        assertValidLosslessDocument(doc)
    }

    @Test
    fun testChineseScreenshotCoalescing() {
        val lines = listOf(
            "只比 SoftShellWeb 这两档本身：" to listOf("只", "比", "SoftShellWeb", "这", "两", "档", "本身"),
            "是的，2C2G（\$44.95/年）性价比明显更高。" to listOf("是", "的", "2", "C", "2", "G", "44.95", "年", "性价比", "明显", "更", "高"),
            "• 账面性价比：只多花 \$15/年（约 ¥109，涨价 50%），CPU（1C → 2C）、内存（1G → 2G ECC）、月流量（500 GB → 1 TB）全部翻倍（+100%），硬盘也从 20G 提到 30G。" to listOf(
                "账面", "性价比", "只", "多", "花", "15", "年", "约", "109", "涨价", "50",
                "CPU", "1", "C", "2", "C", "内存", "1", "G", "2", "G", "ECC", "月", "流量",
                "500", "GB", "1", "TB", "全部", "翻倍", "100", "硬盘", "也", "从", "20", "G", "提到", "30", "G"
            ),
            "• 贴合 mgy-relay 生产红线：" to listOf("贴合", "mgy", "relay", "生产", "红线"),
            "• 咱们现役 1C1G 节点必须把单隧道并发压到 MAX_STREAMS_PER_TUNNEL = 32，2G 内存直接开满 64 满血并发，抗 150-250+ 隧道从容很多；" to listOf(
                "咱们", "现役", "1", "C", "1", "G", "节点", "必须", "把", "单", "隧道", "并发", "压", "到",
                "MAX", "STREAMS", "PER", "TUNNEL", "32", "2", "G", "内存", "直接", "开", "满", "64",
                "满", "血", "并发", "抗", "150", "250", "隧道", "从容", "很多"
            ),
            "• tw2 仅半个月双向流量就跑了 88.3 GB（整月 ~180 GB 且还在涨），1 TB 档的安全" to listOf(
                "tw", "2", "仅", "半", "个", "月", "双向", "流量", "就", "跑", "了", "88.3", "GB",
                "整", "月", "180", "GB", "且", "还", "在", "涨", "1", "TB", "档", "的", "安全"
            )
        )

        val expectedByLine = listOf(
            listOf("只比", "SoftShellWeb", "这两档", "本身", "："),
            listOf("是的", "，", "2C2G", "（", "\$44.95/年", "）", "性价比", "明显", "更高", "。"),
            listOf(
                "•", "账面", "性价比", "：", "只多花", "\$15/年", "（", "约", "¥109", "，", "涨价", "50%", "）", "，",
                "CPU", "（", "1C", "→", "2C", "）", "、", "内存", "（", "1G", "→", "2G", "ECC", "）", "、",
                "月流量", "（", "500 GB", "→", "1 TB", "）", "全部", "翻倍", "（", "+100%", "）", "，",
                "硬盘", "也从", "20G", "提到", "30G", "。"
            ),
            listOf("•", "贴合", "mgy-relay", "生产", "红线", "："),
            listOf(
                "•", "咱们", "现役", "1C1G", "节点", "必须", "把", "单隧道", "并发", "压到",
                "MAX_STREAMS_PER_TUNNEL", "=", "32", "，", "2G", "内存", "直接", "开满", "64",
                "满血", "并发", "，", "抗", "150-250+", "隧道", "从容", "很多", "；"
            ),
            listOf(
                "•", "tw2", "仅", "半个月", "双向", "流量", "就跑了", "88.3 GB",
                "（", "整月", "~180 GB", "且", "还在涨", "）", "，", "1 TB 档", "的", "安全"
            )
        )

        lines.forEachIndexed { idx, (lineText, rawWords) ->
            val doc = BigBangTokenizer.buildWithWordSegmenter(plainText = lineText) { text, locale ->
                assertEquals(Locale.SIMPLIFIED_CHINESE, locale)
                rangesFromTokens(text, rawWords)
            }
            assertEquals("Line $idx mismatch", expectedByLine[idx], doc.allTokens.map { it.displayText })
            assertValidLosslessDocument(doc)
        }
    }

    @Test
    fun testTechAndMacroChineseCoalescingBoundaries() {
        val techText = "我刚排查完 iOS 27.2 上 gpt-5.4-codex 的流式断连问题，原因出在 ws-bridge 把 heartbeat 超时设得太短（15s），切到 45s 后重连率从 12.5% 降到了 0.2%，而且内存占用一直稳在 48 MB 左右。"
        val techRaw = listOf(
            "我", "刚", "排查", "完", "iOS", "27.2", "上", "gpt", "5.4", "codex", "的",
            "流式", "断", "连", "问题", "原因", "出", "在", "ws", "bridge", "把", "heartbeat",
            "超时", "设", "得", "太", "短", "15", "s", "切", "到", "45s", "后", "重", "连", "率", "从",
            "12.5", "降", "到", "了", "0.2", "而且", "内存", "占用", "一直", "稳", "在", "48", "MB", "左右"
        )
        val techDoc = BigBangTokenizer.buildWithWordSegmenter(plainText = techText) { t, _ ->
            rangesFromTokens(t, techRaw)
        }
        assertEquals(
            listOf(
                "我刚", "排查完", "iOS", "27.2", "上", "gpt-5.4-codex", "的", "流式", "断连", "问题", "，",
                "原因", "出在", "ws-bridge", "把", "heartbeat", "超时", "设得", "太短", "（", "15s", "）", "，",
                "切到", "45s", "后", "重连率", "从", "12.5%", "降到了", "0.2%", "，",
                "而且", "内存", "占用", "一直", "稳在", "48 MB", "左右", "。"
            ),
            techDoc.allTokens.map { it.displayText }
        )
        assertValidLosslessDocument(techDoc)

        val macroText = "美联储这次如果不在 6 月降息，10 年期美债收益率可能还要往 4.5% 以上冲，黄金短线虽然回调了 3.2%，但中长期逻辑并没有被破坏，反而给了更好的买点。"
        val macroRaw = listOf(
            "美", "联储", "这次", "如果", "不", "在", "6", "月", "降息", "10", "年期",
            "美", "债", "收益率", "可能", "还要", "往", "4.5", "以上", "冲", "黄金", "短线",
            "虽然", "回调", "了", "3.2", "但", "中长期", "逻辑", "并", "没有", "被", "破坏",
            "反而", "给", "了", "更", "好", "的", "买点"
        )
        val macroDoc = BigBangTokenizer.buildWithWordSegmenter(plainText = macroText) { t, _ ->
            rangesFromTokens(t, macroRaw)
        }
        assertEquals(
            listOf(
                "美联储", "这次", "如果", "不在", "6 月", "降息", "，", "10 年期", "美债", "收益率",
                "可能", "还要", "往", "4.5%", "以上", "冲", "，", "黄金", "短线", "虽然", "回调了",
                "3.2%", "，", "但", "中长期", "逻辑", "并", "没有", "被破坏", "，", "反而", "给了", "更好的", "买点", "。"
            ),
            macroDoc.allTokens.map { it.displayText }
        )
        assertValidLosslessDocument(macroDoc)
    }

    @Test
    fun testJapaneseDoesNotApplyChineseCoalescing() {
        val jaText = "日本語の自然言語処理をテストします。2C2G構成で \$44.95、mgy-relay が高速です。"
        val jaRaw = listOf(
            "日本", "語", "の", "自然", "言語", "処理", "を", "テスト", "し", "ます",
            "2", "C", "2", "G", "構成", "で", "44.95", "mgy", "relay", "が", "高速", "です"
        )
        val doc = BigBangTokenizer.buildWithWordSegmenter(plainText = jaText) { t, locale ->
            assertEquals(Locale.JAPANESE, locale)
            rangesFromTokens(t, jaRaw)
        }
        val tokens = doc.allTokens.map { it.displayText }
        // Structured atoms still protected in Japanese
        assertTrue("2C2G" in tokens)
        assertTrue("\$44.95" in tokens)
        assertTrue("mgy-relay" in tokens)
        // Kanji sequence stays as segmented by Japanese tokenizer (not fused by Chinese rules)
        assertTrue("日本" in tokens)
        assertTrue("語" in tokens)
        assertValidLosslessDocument(doc)
    }

    @Test
    fun testTraditionalChineseAndEmojiSurrogateSafety() {
        val tradText = "🚀 這兩檔方案僅半個月就跑了 88.3 GB，單隧道併發壓到 32，1 TB 檔更穩！"
        val tradRaw = listOf(
            "這", "兩", "檔", "方案", "僅", "半", "個", "月", "就", "跑", "了", "88.3", "GB",
            "單", "隧道", "併發", "壓", "到", "32", "1", "TB", "檔", "更", "穩"
        )
        val doc = BigBangTokenizer.buildWithWordSegmenter(plainText = tradText) { t, _ ->
            rangesFromTokens(t, tradRaw)
        }
        val tokens = doc.allTokens.map { it.displayText }
        assertEquals("🚀", tokens.first())
        assertTrue("這兩檔" in tokens)
        assertTrue("半個月" in tokens)
        assertTrue("就跑了" in tokens)
        assertTrue("88.3 GB" in tokens)
        assertTrue("單隧道" in tokens)
        assertTrue("壓到" in tokens)
        assertTrue("1 TB 檔" in tokens)
        assertTrue("更穩" in tokens)
        assertValidLosslessDocument(doc)

        // Trailing forward-binding adverb before a 2-char word peels cleanly ("这两档更划算" -> "这两档" + "更划算")
        val peelText = "这两档更划算"
        val peelDoc = BigBangTokenizer.buildWithWordSegmenter(plainText = peelText) { t, _ ->
            rangesFromTokens(t, listOf("这", "两", "档", "更", "划算"))
        }
        assertEquals(listOf("这两档", "更划算"), peelDoc.allTokens.map { it.displayText })
        assertValidLosslessDocument(peelDoc)
    }
}
