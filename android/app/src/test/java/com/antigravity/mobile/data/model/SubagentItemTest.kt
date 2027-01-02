package com.antigravity.mobile.data.model

import com.antigravity.mobile.data.service.JsonConfig
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class SubagentItemTest {
    private val json = JsonConfig.instance

    @Test
    fun decodesSubagentsFromStreamPayload() {
        val body = """{"type":"update","cascadeId":"p1","status":"CASCADE_RUN_STATUS_IDLE",
            "subagents":[
              {"conversationId":"c295e4d0-c590","typeName":"research","role":"Embodied AI Researcher","prompt":"p","modelTier":"MODEL_TIER_FLASH","stepIndex":6,"status":"running","stepCount":12},
              {"conversationId":"97d4c3fb-6322"},
              {"conversationId":"x1","status":"gone"}
            ]}"""
        val payload = json.decodeFromString<StreamUpdatePayload>(body)
        val subs = payload.subagents!!
        assertEquals(3, subs.size)

        assertTrue(subs[0].isRunning)
        assertEquals("Embodied AI Researcher", subs[0].displayName)
        assertEquals("运行中", subs[0].statusText)
        assertEquals(12, subs[0].stepCount)

        assertFalse(subs[1].isRunning)
        assertEquals("97d4c3fb", subs[1].displayName)
        assertEquals("", subs[1].statusText)

        assertTrue(subs[2].isGone)
        assertEquals("已清理", subs[2].statusText)
        assertNull(payload.parentConversationId)
    }

    @Test
    fun missingSubagentFieldsDecodeToNull() {
        val payload = json.decodeFromString<StreamUpdatePayload>("""{"type":"update","cascadeId":"c"}""")
        assertNull(payload.subagents)
        assertNull(payload.parentConversationId)
        assertNull(payload.subagentRole)
    }

    @Test
    fun subagentSessionIdentityComesFromPayload() {
        val payload = json.decodeFromString<StreamUpdatePayload>(
            """{"type":"init","cascadeId":"c1","parentConversationId":"p1","subagentRole":"AI Hardware Analyst"}"""
        )
        assertEquals("p1", payload.parentConversationId)
        assertEquals("AI Hardware Analyst", payload.subagentRole)
    }

    @Test
    fun displayNameFallsBackToTypeThenId() {
        assertEquals("research", SubagentItem(conversationId = "abcdef123456", typeName = "research").displayName)
        assertEquals("abcdef12", SubagentItem(conversationId = "abcdef123456", role = "  ", typeName = "").displayName)
    }

    @Test
    fun inlineSubagentMessageIsNotAnAgentReply() {
        val body = """{"type":"update","cascadeId":"p1","messages":[
            {"id":"step-1","type":"agent","role":"assistant","text":"已派发"},
            {"id":"subagent-c1","type":"subagent","role":"subagent","text":"Embodied AI Researcher","stepIndex":6,
             "subagent":{"conversationId":"c1","typeName":"research","role":"Embodied AI Researcher","status":"done","stepCount":14}}
        ]}"""
        val msgs = json.decodeFromString<StreamUpdatePayload>(body).messages!!
        val card = msgs[1]
        assertTrue(card.isSubagent)
        assertFalse(card.isAgent)
        assertFalse(card.isTools)
        assertFalse(card.isUser)
        assertEquals("c1", card.subagent!!.conversationId)
        assertEquals("已结束", card.subagent!!.statusText)

        assertTrue(msgs[0].isAgent)
        assertFalse(msgs[0].isSubagent)
    }

    @Test
    fun subagentTypeWithoutPayloadFallsBackToNormalMessage() {
        val msg = json.decodeFromString<GatewayMessageItem>("""{"id":"x","type":"subagent","text":"t"}""")
        assertFalse(msg.isSubagent) // 没有卡片数据时不当作子代理卡片渲染
    }

    @Test
    fun runtimeModelOverridesModelTierInBadgeAndNormalizesRequestedTier() {
        val downgraded = SubagentItem(
            conversationId = "c1",
            modelTier = "inherit",
            runtimeModel = "Gemini 4 Hydrogen (Orchestrator)"
        )
        assertEquals("inherit", downgraded.requestedTierDisplay)
        assertEquals("Hydrogen · Orch", downgraded.modelBadgeText)

        val neon = SubagentItem(
            conversationId = "c2",
            modelTier = "MODEL_TIER_PRO",
            runtimeModel = "Gemini 4 Neon (High)"
        )
        assertEquals("pro", neon.requestedTierDisplay)
        assertEquals("Neon · High", neon.modelBadgeText)

        val fallback = SubagentItem(
            conversationId = "c3",
            modelTier = "MODEL_TIER_FLASH_LITE"
        )
        assertEquals("flash lite", fallback.requestedTierDisplay)
        assertEquals("Flash Lite", fallback.modelBadgeText)
    }

    @Test
    fun streamPayloadDecodesSubagentModelAndContextMeterFormatsRoute() {
        val payload = json.decodeFromString<StreamUpdatePayload>(
            """{"type":"init","cascadeId":"c-sub","parentConversationId":"p1","subagentRole":"Researcher","subagentModel":"Gemini 4 Hydrogen (Orchestrator)","contextMeter":{"usedTokens":40000,"maxTokens":200000,"percentage":20.0,"modelName":"Gemini 4 Hydrogen (Orchestrator)","requestedModel":"Orchestrator (Neon)","responseModel":"gemini-flash-worker-agy"}}"""
        )
        assertEquals("Gemini 4 Hydrogen (Orchestrator)", payload.subagentModel)
        val meter = payload.contextMeter!!
        assertEquals("Gemini 4 Hydrogen (Orchestrator)", meter.modelName)
        assertEquals("Orchestrator (Neon)", meter.requestedModel)
        assertEquals("gemini-flash-worker-agy", meter.responseModel)

        val routed = meter.formattedModelRoute("Orchestrator (Neon)")
        assertEquals("Orch Neon → Hydrogen · Orch" to true, routed)

        val direct = ContextMeterItem(modelName = "Gemini 4 Neon (XHigh)")
            .formattedModelRoute("Gemini 4 Neon (XHigh)")
        assertEquals("Gemini 4 Neon (XHigh)" to false, direct)
    }

    @Test
    fun partitionSubagentsSeparatesRunningAndFinishedNewestFirstAtScale() {
        val items = (0 until 220).map { i ->
            val running = i == 5 || i == 150 || i == 219
            SubagentItem(
                conversationId = "sa-$i",
                role = "Worker $i",
                stepIndex = i * 10,
                status = if (running) "running" else "done",
                waiting = (i == 5)
            )
        }
        val part = partitionSubagents(items)
        assertEquals(listOf("sa-5", "sa-219", "sa-150"), part.running.map { it.conversationId })
        assertEquals(217, part.finished.size)
        assertEquals("sa-218", part.finished.first().conversationId)
        assertEquals("sa-0", part.finished.last().conversationId)
        assertEquals(SubagentListCategory.RUNNING, part.defaultCategory)

        assertEquals(
            SubagentListCategory.FINISHED,
            resolveSubagentCategory(SubagentListCategory.RUNNING, userSelected = true, runningCount = 0, finishedCount = 217)
        )
        assertEquals(
            SubagentListCategory.FINISHED,
            resolveSubagentCategory(SubagentListCategory.FINISHED, userSelected = true, runningCount = 3, finishedCount = 217)
        )
        assertEquals(50, nextSubagentVisibleLimit(20, 217))
        assertEquals(217, nextSubagentVisibleLimit(200, 217))
    }
}
