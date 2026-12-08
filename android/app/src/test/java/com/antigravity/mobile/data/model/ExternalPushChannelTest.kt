package com.antigravity.mobile.data.model

import com.antigravity.mobile.data.service.DemoPushChannelsStore
import com.antigravity.mobile.data.service.JsonConfig
import com.antigravity.mobile.data.service.isUnsupportedPushChannelsGatewayStatus
import com.antigravity.mobile.ui.components.localizedSegmentLabel
import com.antigravity.mobile.ui.util.L10n
import kotlinx.serialization.json.boolean
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ExternalPushChannelTest {

    @Test
    fun validatesHttpUrlsAndBarkTargetsWithWebAndGatewayParity() {
        assertTrue(ExternalPushValidator.isValidHttpUrl("https://open.feishu.cn/open-apis/bot/v2/hook/abc"))
        assertTrue(ExternalPushValidator.isValidHttpUrl("http://192.168.1.20:8080/webhook"))
        assertTrue(ExternalPushValidator.isValidHttpUrl("https://[2001:db8::1]/hook"))
        assertFalse(ExternalPushValidator.isValidHttpUrl(""))
        assertFalse(ExternalPushValidator.isValidHttpUrl("   "))
        assertFalse(ExternalPushValidator.isValidHttpUrl("ftp://example.com/hook"))
        assertFalse(ExternalPushValidator.isValidHttpUrl("javascript:alert(1)"))
        assertFalse(ExternalPushValidator.isValidHttpUrl("https://"))
        assertFalse(ExternalPushValidator.isValidHttpUrl("https://example.com/has space"))
        assertFalse(ExternalPushValidator.isValidHttpUrl("http://example.com:70000/hook"))

        // Bark bare device key, comma-separated bare keys, single URL, multi-key URL, comma-separated URLs
        assertTrue(ExternalPushValidator.isValidBarkTarget("AbCdEf1234567890"))
        assertTrue(ExternalPushValidator.isValidBarkTarget("keyOne123, keyTwo456"))
        assertTrue(ExternalPushValidator.isValidBarkTarget("https://api.day.app/myDeviceKey"))
        assertTrue(ExternalPushValidator.isValidBarkTarget("https://api.day.app/key1,key2"))
        assertTrue(ExternalPushValidator.isValidBarkTarget("https://api.day.app/k1, https://bark.example.com/k2"))

        assertFalse(ExternalPushValidator.isValidBarkTarget(""))
        assertFalse(ExternalPushValidator.isValidBarkTarget("   "))
        assertFalse(ExternalPushValidator.isValidBarkTarget(",,,"))
        assertFalse(ExternalPushValidator.isValidBarkTarget("bad key with space"))
        assertFalse(ExternalPushValidator.isValidBarkTarget("bad/key"))
        assertFalse(ExternalPushValidator.isValidBarkTarget("bad?key"))
        assertFalse(ExternalPushValidator.isValidBarkTarget("bad#key"))
        assertFalse(ExternalPushValidator.isValidBarkTarget("bad:key"))
        assertFalse(ExternalPushValidator.isValidBarkTarget("https://api.day.app/k1, ftp://invalid.example.com/k2"))
    }

    @Test
    fun normalizesAndTogglesEventsWithCanonicalOrderAndMinOneGuard() {
        val allSix = ExternalPushEventKey.entries
        assertEquals(allSix, ExternalPushValidator.normalizeSelectedEvents(null))
        assertEquals(allSix, ExternalPushValidator.normalizeSelectedEvents(emptyList()))
        assertEquals(allSix, ExternalPushValidator.normalizeSelectedEventsFromWire(emptyList()))
        assertEquals(allSix, ExternalPushValidator.normalizeSelectedEventsFromWire(listOf("unknown")))

        val ordered = ExternalPushValidator.normalizeSelectedEventsFromWire(
            listOf("cockpit", "action", "action", "QUOTA")
        )
        assertEquals(
            listOf(ExternalPushEventKey.ACTION, ExternalPushEventKey.QUOTA, ExternalPushEventKey.COCKPIT),
            ordered
        )

        val reduced = ExternalPushValidator.toggleEventSelection(allSix, ExternalPushEventKey.STALL)
        assertEquals(5, reduced.size)
        assertFalse(ExternalPushEventKey.STALL in reduced)

        val restored = ExternalPushValidator.toggleEventSelection(reduced, ExternalPushEventKey.STALL)
        assertEquals(allSix, restored)

        // Cannot unselect the final remaining event
        val single = listOf(ExternalPushEventKey.ACTION)
        val afterAttempt = ExternalPushValidator.toggleEventSelection(single, ExternalPushEventKey.ACTION)
        assertEquals(single, afterAttempt)
    }

    @Test
    fun crossTypeSwitchClearsStoredUrlAndAllSecretFlagsAndInputs() {
        val storedBark = ExternalPushChannel(
            id = "ch-bark-1",
            type = "bark",
            name = "My Bark",
            enabled = true,
            source = "store",
            urlMasked = "https://api.day.app/abcd***1234",
            hasUrl = true,
            hasEncryptionKey = true,
            group = "Ops",
            autoRecall = true,
            clickMode = "web",
            webBaseUrl = "https://mgy.example.com"
        )
        val initial = ExternalPushChannelDraft.fromChannel(storedBark)
            .copy(url = "https://api.day.app/newkey")
            .withEncryptionKey("0123456789abcdef0123456789abcdef")

        assertTrue(initial.isSameTypeEdit)
        assertTrue(initial.effectiveHasStoredUrl)
        assertTrue(initial.isUrlModified)
        assertTrue(initial.willClearStoredSecretOnUrlChange)
        assertFalse(initial.hasPreservableEncryptionKey)

        // Switching to Feishu MUST clear URL, urlMasked, and all stored/draft secrets
        val switched = initial.switchType(ExternalPushChannelType.FEISHU)
        assertEquals(ExternalPushChannelType.FEISHU, switched.type)
        assertEquals("", switched.url)
        assertEquals("", switched.urlMasked)
        assertFalse(switched.hasStoredUrl)
        assertFalse(switched.effectiveHasStoredUrl)
        assertEquals("", switched.encryptionKey)
        assertFalse(switched.hasStoredEncryptionKey)
        assertFalse(switched.clearEncryptionKey)
        assertEquals("", switched.secret)
        assertFalse(switched.hasStoredSecret)
        assertFalse(switched.clearSecret)
        assertEquals("", switched.botToken)
        assertFalse(switched.hasStoredBotToken)
        assertEquals("", switched.chatId)
        assertFalse(switched.isUrlModified)

        // Switching back to Bark MUST NOT resurrect cleared stored flags
        val switchedBack = switched.switchType(ExternalPushChannelType.BARK)
        assertFalse(switchedBack.hasStoredUrl)
        assertFalse(switchedBack.effectiveHasStoredUrl)
        assertFalse(switchedBack.hasStoredEncryptionKey)
        assertFalse(switchedBack.effectiveHasStoredEncryptionKey)
        assertEquals("请填写有效的推送地址", switchedBack.validate())
    }

    @Test
    fun sameTypeUrlChangeWarnsAndStopsClaimingSecretIsPreserved() {
        val feishu = ExternalPushChannel(
            id = "ch-fs-1",
            type = "feishu",
            name = "Feishu Group",
            enabled = true,
            source = "store",
            urlMasked = "https://open.feishu.cn/open-apis/bot/v2/hook/a1b2***c3d4",
            hasUrl = true,
            hasSecret = true
        )
        val draft = ExternalPushChannelDraft.fromChannel(feishu)
        assertFalse(draft.isUrlModified)
        assertTrue(draft.hasPreservableSecret)
        assertFalse(draft.willClearStoredSecretOnUrlChange)
        assertNull(draft.validate())

        val editedUrl = draft.copy(url = "https://open.feishu.cn/open-apis/bot/v2/hook/new-hook")
        assertTrue(editedUrl.isUrlModified)
        assertFalse(editedUrl.hasPreservableSecret)
        assertTrue(editedUrl.willClearStoredSecretOnUrlChange)
        assertNull(editedUrl.validate())
    }

    @Test
    fun buildsExactRequestPayloadsForCreateUpdateDraftTestAndMinimalToggle() {
        val toggleTrue = ExternalPushValidator.buildTogglePayload(true)
        assertEquals(setOf("enabled"), toggleTrue.keys)
        assertTrue(toggleTrue["enabled"]!!.jsonPrimitive.boolean)

        val toggleFalse = ExternalPushValidator.buildTogglePayload(false)
        assertEquals(setOf("enabled"), toggleFalse.keys)
        assertFalse(toggleFalse["enabled"]!!.jsonPrimitive.boolean)

        // All 6 events selected -> sends empty array []
        val barkCreate = ExternalPushChannelDraft.forCreate(ExternalPushChannelType.BARK)
            .copy(
                name = "  Work iPhone  ",
                url = "  myBarkKey123  ",
                lang = "zh_TW",
                webBaseUrl = "https://mgy.example.com"
            )
            .withEncryptionKey("0123456789abcdef0123456789abcdef")
        assertNull(barkCreate.validate())
        val createJson = barkCreate.toRequestJson(includeId = false)
        assertEquals("bark", createJson["type"]?.jsonPrimitive?.content)
        assertEquals("Work iPhone", createJson["name"]?.jsonPrimitive?.content)
        assertEquals("zh-Hant", createJson["lang"]?.jsonPrimitive?.content)
        assertEquals(0, createJson["events"]?.jsonArray?.size)
        assertEquals("myBarkKey123", createJson["url"]?.jsonPrimitive?.content)
        assertEquals("0123456789abcdef0123456789abcdef", createJson["encryption_key"]?.jsonPrimitive?.content)
        assertFalse(createJson["clear_encryption_key"]!!.jsonPrimitive.boolean)
        assertFalse("id" in createJson)

        // Same-type edit: blank secret preserves stored (omits both secret & clear_secret); clear_secret sends true
        val storedFeishu = ExternalPushChannel(
            id = "ch-feishu-9",
            type = "feishu",
            name = "Alerts",
            enabled = true,
            hasUrl = true,
            hasSecret = true
        )
        val keepSecret = ExternalPushChannelDraft.fromChannel(storedFeishu)
            .copy(selectedEvents = listOf(ExternalPushEventKey.ACTION, ExternalPushEventKey.QUOTA))
        val keepJson = keepSecret.toRequestJson(includeId = true)
        assertEquals("ch-feishu-9", keepJson["id"]?.jsonPrimitive?.content)
        assertFalse("url" in keepJson)
        assertFalse("secret" in keepJson)
        assertFalse("clear_secret" in keepJson)
        assertEquals(
            listOf("action", "quota"),
            keepJson["events"]?.jsonArray?.map { it.jsonPrimitive.content }
        )

        val clearSecret = keepSecret.withSecret("temp").withClearSecret(true)
        assertEquals("", clearSecret.secret)
        val clearJson = clearSecret.toRequestJson(includeId = false)
        assertFalse("secret" in clearJson)
        assertTrue(clearJson["clear_secret"]!!.jsonPrimitive.boolean)

        // Typing a secret clears the clear_secret checkbox automatically
        val retyped = clearSecret.withSecret("new-hmac-secret")
        assertFalse(retyped.clearSecret)
        val retypedJson = retyped.toRequestJson(includeId = false)
        assertEquals("new-hmac-secret", retypedJson["secret"]?.jsonPrimitive?.content)
        assertFalse(retypedJson["clear_secret"]!!.jsonPrimitive.boolean)
    }

    @Test
    fun telegramValidationEnforcesTokenAndChatIdAndClearGuard() {
        val freshTg = ExternalPushChannelDraft.forCreate(ExternalPushChannelType.TELEGRAM)
            .copy(name = "TG Bot")
        assertEquals("请填写 Bot Token 与 Chat ID", freshTg.validate())

        val validTg = freshTg.copy(chatId = "-100123456").withBotToken("123456:ABC-DEF")
        assertNull(validTg.validate())

        val existingTg = ExternalPushChannel(
            id = "ch-tg-1",
            type = "telegram",
            name = "TG Bot",
            hasBotToken = true,
            chatId = "-100123456"
        )
        val editKeep = ExternalPushChannelDraft.fromChannel(existingTg)
        assertNull(editKeep.validate())

        val editClearWithoutNew = editKeep.withClearBotToken(true)
        assertEquals("请填写 Bot Token 与 Chat ID", editClearWithoutNew.validate())
    }

    @Test
    fun decodesMaskedPushChannelJsonForwardCompatiblyAndBuildsBadgesAndSummary() {
        val rawJson = """
            {
              "channels": [
                {
                  "id": "ch-1",
                  "type": "bark",
                  "name": "Bark Phone",
                  "enabled": true,
                  "source": "store",
                  "lang": "en",
                  "events": null,
                  "url_masked": "https://api.day.app/ab12***cd34",
                  "has_url": true,
                  "has_secret": false,
                  "has_bot_token": false,
                  "chat_id": "",
                  "has_encryption_key": true,
                  "group": "Antigravity",
                  "icon_url": "",
                  "auto_recall": true,
                  "click_mode": "web",
                  "web_base_url": "https://mgy.example.com",
                  "future_gateway_field": "ignored"
                }
              ]
            }
        """.trimIndent()
        val parsed = JsonConfig.instance.decodeFromString<ExternalPushChannelsResponse>(rawJson)
        assertEquals(1, parsed.channels.size)
        val ch = parsed.channels.first()
        assertEquals("ch-1", ch.id)
        assertEquals(ExternalPushChannelType.BARK, ch.channelType)
        assertTrue(ch.hasUrl)
        assertTrue(ch.hasEncryptionKey)
        assertTrue(ch.autoRecall)
        assertEquals(ExternalPushClickMode.WEB, ch.effectiveClickMode)
        assertTrue(ch.events.isEmpty())

        val badges = ExternalPushValidator.badgesFor(ch)
        assertEquals(
            listOf(ExternalPushBadgeTone.E2EE, ExternalPushBadgeTone.RECALL, ExternalPushBadgeTone.WEB),
            badges.map { it.tone }
        )
        assertEquals("api.day.app/ab12***cd34 · 全部事件", ExternalPushValidator.formatSummary(ch))

        // Demo fixtures sanity
        val fixtures = ExternalPushValidator.demoFixtureChannels()
        assertEquals(3, fixtures.size)
        assertTrue(fixtures.any { it.channelType == ExternalPushChannelType.BARK && it.hasEncryptionKey })
        assertTrue(fixtures.any { it.channelType == ExternalPushChannelType.FEISHU && it.hasSecret })
        assertTrue(fixtures.any { it.channelType == ExternalPushChannelType.DINGTALK && it.isEnv })
    }

    @Test
    fun onlyHttp404MarksGatewayUnsupportedWhile503StaysTransientError() {
        assertTrue(isUnsupportedPushChannelsGatewayStatus(404))
        assertFalse(isUnsupportedPushChannelsGatewayStatus(503))
        assertFalse(isUnsupportedPushChannelsGatewayStatus(502))
        assertFalse(isUnsupportedPushChannelsGatewayStatus(500))
        assertFalse(isUnsupportedPushChannelsGatewayStatus(200))
    }

    @Test
    fun localizedSegmentLabelsAndDemoFixturesAvoidTruncationAndChineseLeakage() {
        val prevPref = L10n.getLanguagePreference()
        try {
            L10n.setLanguagePreference("en")
            assertEquals("Feishu", ExternalPushChannelType.FEISHU.localizedSegmentLabel())
            val enDemo = DemoPushChannelsStore.list()
            assertEquals(3, enDemo.size)
            val cjkRegex = Regex("[\\u4e00-\\u9fff]")
            enDemo.forEach { ch ->
                assertFalse("English demo channel name leaked CJK: ${ch.name}", cjkRegex.containsMatchIn(ch.name))
            }

            L10n.setLanguagePreference("de")
            assertEquals("Feishu", ExternalPushChannelType.FEISHU.localizedSegmentLabel())

            L10n.setLanguagePreference("zh")
            assertEquals("飞书", ExternalPushChannelType.FEISHU.localizedSegmentLabel())
            val zhDemo = DemoPushChannelsStore.list()
            assertTrue(zhDemo.any { it.name == "Bark 备用机" })

            L10n.setLanguagePreference("zh-Hant")
            assertEquals("飛書", ExternalPushChannelType.FEISHU.localizedSegmentLabel())
        } finally {
            L10n.setLanguagePreference(prevPref)
        }
    }

    @Test
    fun demoEnvChannelSupportsTogglingWhileKeepingConfigAndDeleteReadOnly() {
        val envChannel = DemoPushChannelsStore.list().first { it.isEnv }
        val originalEnabled = envChannel.enabled
        try {
            val toggledOff = DemoPushChannelsStore.toggle(envChannel.id, !originalEnabled)
            assertTrue(toggledOff.isSuccess)
            assertEquals(!originalEnabled, toggledOff.getOrThrow().enabled)

            val toggledBack = DemoPushChannelsStore.toggle(envChannel.id, originalEnabled)
            assertTrue(toggledBack.isSuccess)
            assertEquals(originalEnabled, toggledBack.getOrThrow().enabled)

            assertTrue(DemoPushChannelsStore.delete(envChannel.id).isFailure)
            assertTrue(
                DemoPushChannelsStore.update(
                    envChannel.id,
                    ExternalPushChannelDraft.fromChannel(envChannel).copy(name = "Mutated Env")
                ).isFailure
            )
        } finally {
            DemoPushChannelsStore.toggle(envChannel.id, originalEnabled)
        }
    }
}
