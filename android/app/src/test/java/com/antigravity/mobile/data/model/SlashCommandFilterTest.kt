package com.antigravity.mobile.data.model

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class SlashCommandFilterTest {
    private val cmds = listOf(
        SlashCommandOption(name = "plan", title = "plan", description = "Plan carefully before executing a task.", kind = "system"),
        SlashCommandOption(name = "goal", title = "goal", description = "Run until the specified goal is completely finished.", kind = "system"),
        SlashCommandOption(name = "ppt-master", title = "ppt-master", description = "AI-driven presentation workflow", kind = "skill"),
        SlashCommandOption(name = "tax-invoice-verifier", title = "tax-invoice-verifier", description = "增值税发票查验", kind = "skill")
    )

    @Test
    fun queryOnlyWhileTypingTheCommandWord() {
        assertEquals("", SlashCommandFilter.queryOf("/"))
        assertEquals("pl", SlashCommandFilter.queryOf("/pl"))
        assertEquals("", SlashCommandFilter.queryOf("所以说我也想听听你的思路。/"))
        assertEquals("gr", SlashCommandFilter.queryOf("所以说我也想听听你的思路。/gr"))
        assertEquals("plan", SlashCommandFilter.queryOf("hello /plan"))
        assertEquals("plan", SlashCommandFilter.queryOf("第一行\n/plan"))
        assertEquals("", SlashCommandFilter.queryOf("测试\n/"))
        assertEquals("", SlashCommandFilter.queryOf("测试/"))
        assertNull(SlashCommandFilter.queryOf("/plan 帮我"))
        assertNull(SlashCommandFilter.queryOf("/plan\n"))
        assertNull(SlashCommandFilter.queryOf("hello /plan 帮我"))
        assertNull(SlashCommandFilter.queryOf("https://example.com/plan"))
        assertNull(SlashCommandFilter.queryOf("/Users/hal9000/Projects"))
        assertNull(SlashCommandFilter.queryOf("Go/Rust"))
        assertNull(SlashCommandFilter.queryOf(""))
    }

    @Test
    fun stripTrailingQueryPreservesExistingText() {
        assertEquals("", SlashCommandFilter.stripTrailingQuery("/"))
        assertEquals("", SlashCommandFilter.stripTrailingQuery("/gr"))
        assertEquals("所以说我也想听听你的思路。", SlashCommandFilter.stripTrailingQuery("所以说我也想听听你的思路。/"))
        assertEquals("所以说我也想听听你的思路。", SlashCommandFilter.stripTrailingQuery("所以说我也想听听你的思路。/gr"))
        assertEquals("hello", SlashCommandFilter.stripTrailingQuery("hello /plan"))
        assertEquals("请看 /Users/hal9000/foo.txt。", SlashCommandFilter.stripTrailingQuery("请看 /Users/hal9000/foo.txt。/gr"))
    }

    @Test
    fun cursorAwareMatchSupportsPrependingAndMidTextSlash() {
        // 光标移到已有文本最前面打 "/"
        assertEquals("", SlashCommandFilter.queryOf("/帮我看看这段代码", cursorOffset = 1))
        assertEquals("go", SlashCommandFilter.queryOf("/go帮我看看这段代码", cursorOffset = 3))
        assertEquals("fix", SlashCommandFilter.queryOf("/fix this issue", cursorOffset = 4))
        // 光标在文本中间补打 "/"
        assertEquals("pl", SlashCommandFilter.queryOf("hello /pl world", cursorOffset = 9))
        assertEquals("", SlashCommandFilter.queryOf("第一行\n/第二行", cursorOffset = 5))
        // 避免把已有 Unix 路径光标处误判为斜杠命令
        assertNull(SlashCommandFilter.queryOf("/Users/hal9000/foo", cursorOffset = 1))
        assertNull(SlashCommandFilter.queryOf("/Users/hal9000/foo", cursorOffset = 3))
        // 前导 "/" 与后文路径以空格隔开时仍应正常触发
        assertEquals("", SlashCommandFilter.queryOf("/ 帮我看下 /Users/foo", cursorOffset = 1))
        assertEquals("pl", SlashCommandFilter.queryOf("/pl 帮我看下 /Users/foo", cursorOffset = 3))
        // URL 与英文斜杠词组不触发
        assertNull(SlashCommandFilter.queryOf("https://example.com/plan", cursorOffset = 20))
        assertNull(SlashCommandFilter.queryOf("Go/Rust", cursorOffset = 4))
    }

    @Test
    fun cursorAwareStripQueryPreservesSurroundingTextAndCursor() {
        assertEquals("帮我看看这段代码" to 0, SlashCommandFilter.stripQuery("/帮我看看这段代码", cursorOffset = 1))
        assertEquals("帮我看看这段代码" to 0, SlashCommandFilter.stripQuery("/go 帮我看看这段代码", cursorOffset = 3))
        assertEquals("this issue" to 0, SlashCommandFilter.stripQuery("/fix this issue", cursorOffset = 4))
        assertEquals("hello world" to 6, SlashCommandFilter.stripQuery("hello /pl world", cursorOffset = 9))
        assertEquals("你好世界" to 2, SlashCommandFilter.stripQuery("你好/pl世界", cursorOffset = 5))
        assertEquals("第一行\n第二行" to 4, SlashCommandFilter.stripQuery("第一行\n/go 第二行", cursorOffset = 7))
    }

    @Test
    fun filterPrefersNamePrefixThenAnyMatch() {
        assertEquals(cmds.map { it.name }, SlashCommandFilter.filter(cmds, "").map { it.name })
        // "p" 前缀命中 plan、ppt-master；goal 的描述里有 "specified"/"completely" 里含 p，排在后面
        val names = SlashCommandFilter.filter(cmds, "p").map { it.name }
        assertEquals(listOf("plan", "ppt-master"), names.take(2))
        assertEquals(listOf("tax-invoice-verifier"), SlashCommandFilter.filter(cmds, "发票").map { it.name })
        assertEquals(listOf("goal"), SlashCommandFilter.filter(cmds, "GOAL").map { it.name })
        assertEquals(emptyList<String>(), SlashCommandFilter.filter(cmds, "zzz").map { it.name })
    }

    @Test
    fun splitPrefixRestoresCommandAndText() {
        val (c1, t1) = SlashCommandFilter.splitPrefix("/plan 帮我规划一下", cmds)
        assertEquals("plan", c1?.name); assertEquals("帮我规划一下", t1)
        val (c2, t2) = SlashCommandFilter.splitPrefix("/goal", cmds)
        assertEquals("goal", c2?.name); assertEquals("", t2)
        val (c3, t3) = SlashCommandFilter.splitPrefix("/unknown 文本", cmds)
        assertNull(c3); assertEquals("/unknown 文本", t3)
        val (c4, t4) = SlashCommandFilter.splitPrefix("/plan 文本", emptyList())
        assertNull(c4); assertEquals("/plan 文本", t4)
        val (c5, t5) = SlashCommandFilter.splitPrefix("普通文字", cmds)
        assertNull(c5); assertEquals("普通文字", t5)
        // 不能把 "/planning" 误判成 "/plan"
        val (c6, _) = SlashCommandFilter.splitPrefix("/planning 文本", cmds)
        assertNull(c6)
    }

    @Test
    fun splitLeadingCommandsRestoresMultipleOrderedCommandsAndText() {
        val (list1, rest1) = SlashCommandFilter.splitLeadingCommands("/plan /goal 请按计划执行", cmds)
        assertEquals(listOf("plan", "goal"), list1.map { it.name })
        assertEquals("请按计划执行", rest1)

        val (list2, rest2) = SlashCommandFilter.splitLeadingCommands("/goal /ppt-master", cmds)
        assertEquals(listOf("goal", "ppt-master"), list2.map { it.name })
        assertEquals("", rest2)

        // 重复命令去重但保留首次出现顺序
        val (list3, rest3) = SlashCommandFilter.splitLeadingCommands("/plan /goal /plan 内容", cmds)
        assertEquals(listOf("plan", "goal"), list3.map { it.name })
        assertEquals("内容", rest3)

        // 遇到未知命令即停止解析，后续保留在正文中
        val (list4, rest4) = SlashCommandFilter.splitLeadingCommands("/plan /unknown 文本", cmds)
        assertEquals(listOf("plan"), list4.map { it.name })
        assertEquals("/unknown 文本", rest4)

        assertEquals("/plan /goal 开始", SlashCommandFilter.displayText(listOf("plan", "goal"), "开始"))
        assertEquals("/plan /goal", SlashCommandFilter.displayText(listOf("plan", "goal"), ""))
        assertEquals("普通文本", SlashCommandFilter.displayText(emptyList(), "普通文本"))
    }
}
