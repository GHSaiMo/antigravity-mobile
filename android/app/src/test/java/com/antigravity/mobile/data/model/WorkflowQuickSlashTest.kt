package com.antigravity.mobile.data.model

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class WorkflowQuickSlashTest {

    private val sampleCommands = listOf(
        SlashCommandOption(
            name = "plan",
            title = "制定计划",
            description = "复杂任务先规划步骤",
            kind = "system",
            usageCount = 10
        ),
        SlashCommandOption(
            name = "goal",
            title = "目标推进",
            description = "持续执行直到目标完成",
            kind = "system",
            usageCount = 4
        ),
        SlashCommandOption(
            name = "boost",
            title = "深度思考",
            description = "多视角推理与严谨校验",
            kind = "system",
            usageCount = 8
        ),
        SlashCommandOption(
            name = "workflow",
            title = "Workflow",
            description = "打开工作流模板",
            kind = "system",
            definitionPath = "",
            usageCount = 99
        ),
        SlashCommandOption(
            name = "ppt-master",
            title = "PPT Master",
            description = "生成可编辑 PPTX 演示文稿",
            kind = "skill",
            definitionPath = "/skills/ppt-master/SKILL.md",
            usageCount = 6
        ),
        SlashCommandOption(
            name = "compact",
            title = "压缩上下文",
            description = "总结对话释放上下文窗口",
            kind = "system",
            usageCount = 2
        ),
        SlashCommandOption(
            name = "learn",
            title = "沉淀规则",
            description = "把经验沉淀为长期技能",
            kind = "system",
            usageCount = 1
        )
    )

    @Test
    fun parseTypedBtwHandlesCaseNewlineWhitespaceAndNegatives() {
        assertEquals("", SlashCommandFilter.parseTypedBtw("/btw"))
        assertEquals("", SlashCommandFilter.parseTypedBtw("/BTW"))
        assertEquals("", SlashCommandFilter.parseTypedBtw("  /Btw   "))
        assertEquals("这样行吗", SlashCommandFilter.parseTypedBtw("/btw 这样行吗"))
        assertEquals("这样行吗", SlashCommandFilter.parseTypedBtw("/btw\n这样行吗"))
        assertEquals("这样行吗\n第二行", SlashCommandFilter.parseTypedBtw("  /BTW\r\n  这样行吗\n第二行  "))
        assertEquals("制表符问题", SlashCommandFilter.parseTypedBtw("/btw\t制表符问题"))

        assertNull(SlashCommandFilter.parseTypedBtw(""))
        assertNull(SlashCommandFilter.parseTypedBtw("   "))
        assertNull(SlashCommandFilter.parseTypedBtw("问题\n/btw"))
        assertNull(SlashCommandFilter.parseTypedBtw("/btw2 不是旁路"))
        assertNull(SlashCommandFilter.parseTypedBtw("/bt 差一个字"))
        assertNull(SlashCommandFilter.parseTypedBtw("普通消息"))
    }

    @Test
    fun extractLeadingSlashCommandsSupportsBtwFallbackMultiSlashAndSkipsSyntheticWorkflow() {
        // 即使命令列表尚未加载，/btw 仍能通过兜底定义被识别
        val bareBtw = WorkflowTemplateDefaults.extractLeadingSlashCommands("/btw", emptyList())
        assertNotNull(bareBtw)
        assertEquals(listOf("btw"), bareBtw!!.first.map { it.name })
        assertEquals("", bareBtw.second)

        val btwWithNewline = WorkflowTemplateDefaults.extractLeadingSlashCommands("/BTW\n顺便问一下这个逻辑", emptyList())
        assertNotNull(btwWithNewline)
        assertEquals(listOf("btw"), btwWithNewline!!.first.map { it.name })
        assertEquals("顺便问一下这个逻辑", btwWithNewline.second)

        // 多斜杠组合 + 剩余提示词保留
        val multi = WorkflowTemplateDefaults.extractLeadingSlashCommands("/plan /boost 审查 [模块]", sampleCommands)
        assertNotNull(multi)
        assertEquals(listOf("plan", "boost"), multi!!.first.map { it.name })
        assertEquals("审查 [模块]", multi.second)

        // 重复前导斜杠自动去重
        val dup = WorkflowTemplateDefaults.extractLeadingSlashCommands("/plan /plan 测试", sampleCommands)
        assertNotNull(dup)
        assertEquals(listOf("plan"), dup!!.first.map { it.name })
        assertEquals("测试", dup.second)

        // /btw 互斥：在首位停止后续提取；跟在其他命令后不提取 /btw
        val btwFirst = WorkflowTemplateDefaults.extractLeadingSlashCommands("/btw /plan 冲突测试", sampleCommands)
        assertEquals(listOf("btw"), btwFirst!!.first.map { it.name })
        assertEquals("/plan 冲突测试", btwFirst.second)

        val btwSecond = WorkflowTemplateDefaults.extractLeadingSlashCommands("/plan /btw 冲突测试", sampleCommands)
        assertEquals(listOf("plan"), btwSecond!!.first.map { it.name })
        assertEquals("/btw 冲突测试", btwSecond.second)

        // 内置合成 /workflow（空 definitionPath）不挂载为胶囊，保留 4 个默认预设的文本追加语义
        assertNull(
            WorkflowTemplateDefaults.extractLeadingSlashCommands(
                "/workflow 请使用 run_workflow 动态编排工作流 [模块]",
                sampleCommands
            )
        )

        // 真实技能若恰好名为 workflow 且具备 definitionPath，则允许挂载
        val realWorkflowSkill = SlashCommandOption(
            name = "workflow",
            title = "Real Workflow Skill",
            kind = "skill",
            definitionPath = "/skills/workflow/SKILL.md"
        )
        val matchedRealWorkflow = WorkflowTemplateDefaults.extractLeadingSlashCommands(
            "/workflow 执行部署",
            listOf(realWorkflowSkill)
        )
        assertNotNull(matchedRealWorkflow)
        assertEquals(listOf("workflow"), matchedRealWorkflow!!.first.map { it.name })
        assertEquals("执行部署", matchedRealWorkflow.second)

        // 未知斜杠、Unix 路径和普通文本均返回 null
        assertNull(WorkflowTemplateDefaults.extractLeadingSlashCommands("/unknown foo", sampleCommands))
        assertNull(WorkflowTemplateDefaults.extractLeadingSlashCommands("/Users/hal9000/test.kt", sampleCommands))
        assertNull(WorkflowTemplateDefaults.extractLeadingSlashCommands("普通提示词", sampleCommands))
    }

    @Test
    fun quickSlashCandidatesPinsBtwFirstRanksUsageAndExcludesSyntheticWorkflow() {
        val quick = WorkflowTemplateDefaults.quickSlashCandidates(
            commands = sampleCommands,
            localUsageCounts = mapOf("ppt-master" to 5), // 6 + 5*3 = 21 > plan(10)
            limit = 6
        )
        assertEquals(6, quick.size)
        assertEquals("btw", quick[0].name)
        assertEquals("ppt-master", quick[1].name)
        assertEquals("plan", quick[2].name)
        assertEquals("boost", quick[3].name)
        assertEquals("goal", quick[4].name)
        assertEquals("compact", quick[5].name)
        assertFalse(quick.any { it.name.equals("workflow", ignoreCase = true) })

        assertTrue(WorkflowTemplateDefaults.quickSlashCandidates(sampleCommands, limit = 0).isEmpty())

        // 空列表时仍保证 /btw 兜底首位
        val fallbackOnly = WorkflowTemplateDefaults.quickSlashCandidates(emptyList())
        assertEquals(listOf("btw"), fallbackOnly.map { it.name })

        // allSlashPickerCommands 去重且系统命令排在技能之前
        val dupCommands = sampleCommands + SlashCommandOption(name = "PLAN", title = "Duplicate Plan", kind = "system")
        val all = WorkflowTemplateDefaults.allSlashPickerCommands(dupCommands)
        assertEquals(1, all.count { it.name.equals("plan", ignoreCase = true) })
        assertEquals("btw", all.first().name)
        assertEquals("skill", all.last().kind)
    }

    @Test
    fun applyQuickSlashToDraftAutoFillsPristineNewFormAndPreservesExistingEdits() {
        val btwCmd = WorkflowTemplateDefaults.fallbackBtwCommand
        val validPalette = setOf("indigo", "blue", "green", "orange", "red", "teal")

        // 1. 新增空白表单点击 /btw：一键自动填充标题/副标题/正文/图标/主题色并开启长按快捷菜单
        val filledBtw = WorkflowTemplateDefaults.applyQuickSlashToDraft(
            command = btwCmd,
            isNew = true,
            id = "wf-1",
            title = "",
            subtitle = "",
            icon = "workflow",
            color = "indigo",
            templatePrompt = "",
            inQuickMenu = false
        )
        assertEquals("旁路提问", filledBtw.title)
        assertEquals("/btw", filledBtw.templatePrompt)
        assertEquals("slash:chat_add_on", filledBtw.icon)
        assertTrue(filledBtw.inQuickMenu)
        assertTrue(filledBtw.color in validPalette)

        // 1b. 新增空白表单点击 /swarm：直接采用蜜蜂图标与暖橙色主题
        val swarmCmd = SlashCommandOption(
            name = "swarm",
            title = "swarm",
            description = "Run a swarm of parallel agents",
            icon = "hub",
            kind = "system"
        )
        val filledSwarm = WorkflowTemplateDefaults.applyQuickSlashToDraft(
            command = swarmCmd,
            isNew = true,
            id = "wf-swarm",
            title = "",
            subtitle = "",
            icon = "workflow",
            color = "indigo",
            templatePrompt = "",
            inQuickMenu = false
        )
        assertEquals("swarm", filledSwarm.title)
        assertEquals("/swarm", filledSwarm.templatePrompt)
        assertEquals("slash:swarm_bee", filledSwarm.icon)
        assertEquals("orange", filledSwarm.color)
        assertTrue(filledSwarm.inQuickMenu)

        // 1c. 新增表单先填标题（正文仍空、图标仍默认 workflow）再点 /swarm：保留自定义标题并同步切到蜜蜂图标
        val filledSwarmWithTitle = WorkflowTemplateDefaults.applyQuickSlashToDraft(
            command = swarmCmd,
            isNew = true,
            id = "wf-swarm-titled",
            title = "蜂群并发",
            subtitle = "",
            icon = "workflow",
            color = "indigo",
            templatePrompt = "",
            inQuickMenu = false
        )
        assertEquals("蜂群并发", filledSwarmWithTitle.title)
        assertEquals("/swarm", filledSwarmWithTitle.templatePrompt)
        assertEquals("slash:swarm_bee", filledSwarmWithTitle.icon)
        assertEquals("orange", filledSwarmWithTitle.color)

        // 2. 新增空白表单（含旧默认占位前缀）点击其他技能也直接采用技能斜杠图标
        val skillCmd = sampleCommands.first { it.name == "ppt-master" }
        val filledSkill = WorkflowTemplateDefaults.applyQuickSlashToDraft(
            command = skillCmd,
            isNew = true,
            id = "wf-2",
            title = "   ",
            subtitle = "",
            icon = "workflow",
            color = "indigo",
            templatePrompt = "/workflow 请使用 run_workflow",
            inQuickMenu = false
        )
        assertEquals("PPT Master", filledSkill.title)
        assertEquals("生成可编辑 PPTX 演示文稿", filledSkill.subtitle)
        assertEquals("/ppt-master", filledSkill.templatePrompt)
        assertTrue(filledSkill.inQuickMenu)
        assertEquals("slash:code_blocks", filledSkill.icon)
        assertEquals("teal", filledSkill.color)

        // 3. 已有标题或正文（或编辑已有模板）：保留所有元信息，仅前置插入 `/<name> `
        val prepended = WorkflowTemplateDefaults.applyQuickSlashToDraft(
            command = sampleCommands.first { it.name == "plan" },
            isNew = false,
            id = "wf-3",
            title = "我的自定义模板",
            subtitle = "自定义说明",
            icon = "bug",
            color = "orange",
            templatePrompt = "帮我分析 [问题]",
            inQuickMenu = false
        )
        assertEquals("我的自定义模板", prepended.title)
        assertEquals("自定义说明", prepended.subtitle)
        assertEquals("bug", prepended.icon)
        assertEquals("orange", prepended.color)
        assertFalse(prepended.inQuickMenu)
        assertEquals("/plan 帮我分析 [问题]", prepended.templatePrompt)

        // 4. 开头已包含同斜杠（忽略大小写）时不重复插入
        val dedupExact = WorkflowTemplateDefaults.applyQuickSlashToDraft(
            command = btwCmd,
            isNew = false,
            id = "wf-4",
            title = "旁路",
            subtitle = "",
            icon = "sparkles",
            color = "indigo",
            templatePrompt = "/BTW 已有内容",
            inQuickMenu = true
        )
        assertEquals("/BTW 已有内容", dedupExact.templatePrompt)

        // 5. 前缀近似但非同一命令（/plan2）不应误判为已包含 /plan
        val similarPrefix = WorkflowTemplateDefaults.applyQuickSlashToDraft(
            command = sampleCommands.first { it.name == "plan" },
            isNew = false,
            id = "wf-5",
            title = "测试",
            subtitle = "",
            icon = "workflow",
            color = "indigo",
            templatePrompt = "/plan2 内容",
            inQuickMenu = true
        )
        assertEquals("/plan /plan2 内容", similarPrefix.templatePrompt)

        // 6. 所有推荐样式色值均在合法调色板内且严禁洋红/紫红，且图标直接对齐斜杠真实图标
        val expectedIcons = mapOf(
            "btw" to "slash:chat_add_on",
            "plan" to "slash:ballot",
            "grill-me" to "slash:forum",
            "goal" to "slash:timer",
            "boost" to "slash:bolt",
            "compact" to "slash:collapse_all",
            "schedule" to "slash:schedule",
            "automation" to "slash:schedule",
            "browser" to "slash:language",
            "learn" to "slash:lightbulb_2",
            "swarm" to "slash:swarm_bee",
            "teamwork" to "slash:graph_2",
            "other-sys" to "slash:code"
        )
        for ((name, wantIcon) in expectedIcons) {
            val (icon, color) = WorkflowTemplateDefaults.recommendedStyle(SlashCommandOption(name = name, kind = "system"))
            assertEquals("unexpected icon for $name", wantIcon, icon)
            assertTrue("unexpected color '$color' for $name", color in validPalette)
        }
        val (skillIcon, skillColor) = WorkflowTemplateDefaults.recommendedStyle(SlashCommandOption(name = "custom-skill", kind = "skill"))
        assertEquals("slash:code_blocks", skillIcon)
        assertTrue("unexpected skill color '$skillColor'", skillColor in validPalette)
    }

    @Test
    fun slashIconKeyNormalizationAndLeadingPromptDetectionWorkOfflineAndOnline() {
        assertEquals("swarm_bee", WorkflowTemplateDefaults.slashIconKey("slash:swarm_bee"))
        assertEquals("swarm_bee", WorkflowTemplateDefaults.slashIconKey("slash:hub"))
        assertEquals("forum", WorkflowTemplateDefaults.slashIconKey("slash:forum"))
        assertEquals("code_blocks", WorkflowTemplateDefaults.slashIconKey("slash:code_blocks"))
        assertNull(WorkflowTemplateDefaults.slashIconKey("workflow"))
        assertNull(WorkflowTemplateDefaults.slashIconKey("slash:nonexistent_icon"))

        assertEquals("slash:swarm_bee", WorkflowTemplateDefaults.normalizeIconKey("slash:hub"))
        assertEquals("slash:ballot", WorkflowTemplateDefaults.normalizeIconKey("slash:ballot"))
        assertEquals("build", WorkflowTemplateDefaults.normalizeIconKey("star"))

        // 离线（未传 availableCommands）也能识别内置系统命令的前导图标
        assertEquals("slash:swarm_bee", WorkflowTemplateDefaults.leadingSlashIconKey("/swarm 并行重构"))
        assertEquals("slash:chat_add_on", WorkflowTemplateDefaults.leadingSlashIconKey("/btw 问个细节"))
        assertEquals("slash:forum", WorkflowTemplateDefaults.leadingSlashIconKey("/grill-me"))
        assertNull(WorkflowTemplateDefaults.leadingSlashIconKey("/workflow 请使用 run_workflow"))
        assertNull(WorkflowTemplateDefaults.leadingSlashIconKey("/Users/hal9000/test.kt"))

        // 传入技能列表时识别技能图标
        assertEquals(
            "slash:code_blocks",
            WorkflowTemplateDefaults.leadingSlashIconKey("/ppt-master 做一份复盘", sampleCommands)
        )
    }
}
