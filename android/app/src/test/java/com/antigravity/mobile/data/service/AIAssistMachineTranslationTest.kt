package com.antigravity.mobile.data.service

import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AIAssistMachineTranslationTest {

    private val json = Json { ignoreUnknownKeys = true }

    private fun sampleProviders(): List<AIAssistProviderSpec> = listOf(
        AIAssistProviderSpec(
            id = "bing_translate",
            name = "Bing Translate",
            supportsModelFetch = false,
            requiresApiKey = false,
            translationOnly = true,
            usesModel = false,
            usesBaseUrl = false,
            acceptsApiKey = false,
            notice = "Free Bing endpoint"
        ),
        AIAssistProviderSpec(
            id = "google_translate",
            name = "Google Translate",
            supportsModelFetch = false,
            requiresApiKey = false,
            translationOnly = true,
            usesModel = false,
            usesBaseUrl = false,
            acceptsApiKey = false,
            notice = "Free Google endpoint"
        ),
        AIAssistProviderSpec(
            id = "deepl",
            name = "DeepL",
            defaultBaseUrl = "https://api.deepl.com",
            keyPlaceholder = "xxxx-xxxx:fx",
            supportsModelFetch = false,
            requiresApiKey = true,
            translationOnly = true,
            usesModel = false,
            usesBaseUrl = true,
            acceptsApiKey = true,
            category = "machine_api"
        ),
        AIAssistProviderSpec(
            id = "deeplx",
            name = "DeepLX",
            defaultBaseUrl = "",
            keyPlaceholder = "token / key",
            supportsModelFetch = false,
            requiresApiKey = false,
            translationOnly = true,
            usesModel = false,
            usesBaseUrl = true,
            acceptsApiKey = true,
            category = "machine_api"
        ),
        AIAssistProviderSpec(
            id = "libretranslate",
            name = "LibreTranslate",
            defaultBaseUrl = "https://libretranslate.com",
            keyPlaceholder = "api key",
            supportsModelFetch = false,
            requiresApiKey = false,
            translationOnly = true,
            usesModel = false,
            usesBaseUrl = true,
            acceptsApiKey = true,
            category = "machine_api"
        ),
        AIAssistProviderSpec(
            id = "openai_mt",
            name = "OpenAI-Compatible MT",
            defaultBaseUrl = "",
            defaultModel = "",
            keyPlaceholder = "sk-... (optional)",
            supportsModelFetch = true,
            requiresApiKey = false,
            category = "dedicated_mt",
            translationOnly = true,
            usesModel = true,
            usesBaseUrl = true,
            acceptsApiKey = true
        ),
        AIAssistProviderSpec(
            id = "openai",
            name = "OpenAI-Compatible API",
            defaultBaseUrl = "https://api.openai.com/v1",
            defaultModel = "gpt-6-luna",
            supportsModelFetch = true,
            requiresApiKey = true
        ),
        AIAssistProviderSpec(
            id = "builtin",
            name = "Antigravity Built-in",
            supportsModelFetch = false,
            requiresApiKey = false
        )
    )

    @Test
    fun primaryTargetFiltersOutTranslationOnlyProviders() {
        val status = AIAssistStatusPayload(providers = sampleProviders())
        val assistList = AIAssistCache.availableProviders(status, isTranslationTarget = false)
        val translateList = AIAssistCache.availableProviders(status, isTranslationTarget = true)

        assertEquals(listOf("openai", "builtin"), assistList.map { it.id })
        assertEquals(8, translateList.size)
        assertTrue(translateList.any { it.id == "bing_translate" })
        assertTrue(translateList.any { it.id == "deepl" })
        assertTrue(translateList.any { it.id == "openai_mt" })
        assertFalse(assistList.any { it.id == "openai_mt" })
    }

    @Test
    fun providerSpecCapabilityFlagsDecodeAndNormalize() {
        val rawJson = """
            {
              "id": "bing_translate",
              "name": "Bing Translate",
              "translationOnly": true,
              "usesModel": false,
              "usesBaseUrl": false,
              "acceptsApiKey": false,
              "requiresApiKey": false,
              "notice": "Bing notice"
            }
        """.trimIndent()
        val bing = json.decodeFromString<AIAssistProviderSpec>(rawJson)
        assertTrue(bing.isTranslationOnly)
        assertFalse(bing.effectiveUsesModel)
        assertFalse(bing.effectiveUsesBaseUrl)
        assertFalse(bing.effectiveAcceptsApiKey)
        assertFalse(bing.effectiveRequiresApiKey)

        // Legacy LLM spec without new fields defaults custom flags to true
        val legacyOpenAI = json.decodeFromString<AIAssistProviderSpec>(
            """{"id":"openai","name":"OpenAI","requiresApiKey":true,"supportsModelFetch":true}"""
        )
        assertFalse(legacyOpenAI.isTranslationOnly)
        assertTrue(legacyOpenAI.effectiveUsesModel)
        assertTrue(legacyOpenAI.effectiveUsesBaseUrl)
        assertTrue(legacyOpenAI.effectiveAcceptsApiKey)
        assertTrue(legacyOpenAI.effectiveRequiresApiKey)
    }

    @Test
    fun originSlotKeyHandlesFreeMachineAndDeepLFreeVsPro() {
        val providers = sampleProviders()

        assertEquals("", AIAssistCache.originSlotKey("bing_translate", "", providers))
        assertEquals("", AIAssistCache.originSlotKey("google_translate", "https://example.com", providers))

        // DeepL blank URL defaults to Pro unless only Free slot is saved
        assertEquals(
            "deepl|https://api.deepl.com",
            AIAssistCache.originSlotKey("deepl", "", providers, emptyMap())
        )
        assertEquals(
            "deepl|https://api-free.deepl.com",
            AIAssistCache.originSlotKey(
                "deepl",
                "",
                providers,
                mapOf("deepl|https://api-free.deepl.com" to "ab••:fx")
            )
        )
        // When both Free and Pro slots exist, Pro wins on blank URL
        assertEquals(
            "deepl|https://api.deepl.com",
            AIAssistCache.originSlotKey(
                "deepl",
                "",
                providers,
                mapOf(
                    "deepl|https://api-free.deepl.com" to "ab••:fx",
                    "deepl|https://api.deepl.com" to "cd••pro"
                )
            )
        )

        // DeepLX requires explicit URL; blank yields empty slot
        assertEquals("", AIAssistCache.originSlotKey("deeplx", "", providers))
        assertEquals(
            "deeplx|http://127.0.0.1:1188",
            AIAssistCache.originSlotKey("deeplx", "http://127.0.0.1:1188/translate", providers)
        )

        // LibreTranslate defaults to libretranslate.com
        assertEquals(
            "libretranslate|https://libretranslate.com",
            AIAssistCache.originSlotKey("libretranslate", "", providers)
        )
    }

    @Test
    fun savedMaskedKeyDistinguishesActiveClearFallbackVsStrictValidation() {
        val status = AIAssistStatusPayload(
            providers = sampleProviders(),
            prefs = AIAssistPrefsPayload(
                translateEngineMode = "deepl",
                translateCustomBaseUrl = "https://proxy.deepl.example/v2"
            ),
            savedKeySlots = mapOf("deepl|https://proxy.deepl.example" to "dl••99")
        )

        // Active fallback finds the saved active custom-host DeepL key when user clears URL input
        assertEquals(
            "dl••99",
            AIAssistCache.savedMaskedKey(status, "deepl", "", isTranslationTarget = true, useActiveFallback = true)
        )
        // Strict validation (useActiveFallback = false) checks the blank-URL Pro/Free slot, which has no key
        assertNull(
            AIAssistCache.savedMaskedKey(status, "deepl", "", isTranslationTarget = true, useActiveFallback = false)
        )
        // Primary assist target never matches translation-only saved keys
        assertNull(
            AIAssistCache.savedMaskedKey(status, "deepl", "https://proxy.deepl.example", isTranslationTarget = false)
        )
        // Free machine providers never return a masked key
        assertNull(
            AIAssistCache.savedMaskedKey(status, "bing_translate", "", isTranslationTarget = true)
        )
    }

    @Test
    fun translateEngineSummaryLabelShowsActiveMachineProvider() {
        val activeBing = AIAssistStatusPayload(
            providers = sampleProviders(),
            prefs = AIAssistPrefsPayload(translateEngineMode = "bing_translate"),
            translateAvailable = true,
            translateUsingCustomEngine = false,
            translateModelName = "Bing Translate"
        )
        assertEquals("Bing Translate", AIAssistCache.activeMachineProviderName(activeBing))
        assertEquals("Bing Translate", AIAssistCache.translateEngineSummaryLabel(activeBing))

        val unavailableDeepL = AIAssistStatusPayload(
            providers = sampleProviders(),
            prefs = AIAssistPrefsPayload(translateEngineMode = "deepl"),
            translateAvailable = false,
            translateUsingCustomEngine = false
        )
        assertNull(AIAssistCache.activeMachineProviderName(unavailableDeepL))

        val activeOpenAIMT = AIAssistStatusPayload(
            providers = sampleProviders(),
            prefs = AIAssistPrefsPayload(
                translateEngineMode = "openai_mt",
                translateCustomBaseUrl = "http://127.0.0.1:8000/v1",
                translateCustomModel = "hy-mt2-7b",
                translationProtocol = "direct_mt"
            ),
            translateAvailable = true,
            translateUsingCustomEngine = false,
            translateModelName = "hy-mt2-7b"
        )
        val activeLabel = AIAssistCache.activeMachineProviderName(activeOpenAIMT)
        assertTrue(activeLabel != null && activeLabel.contains("hy-mt2-7b"))
        val profile = AIAssistCache.savedProfile(activeOpenAIMT, "openai_mt", isTranslationTarget = true)
        assertEquals("http://127.0.0.1:8000/v1", profile?.baseUrl)
        assertEquals("hy-mt2-7b", profile?.model)
        assertEquals("direct_mt", profile?.protocol)

        val decodedOpenAIMT = json.decodeFromString<AIAssistProviderSpec>(
            """{"id":"openai_mt","name":"OpenAI MT","category":"dedicated_mt","translationOnly":true,"usesModel":true,"usesBaseUrl":true,"acceptsApiKey":true,"requiresApiKey":false,"supportsModelFetch":true}"""
        )
        assertEquals("dedicated_mt", decodedOpenAIMT.effectiveCategory)
        assertTrue(decodedOpenAIMT.isTranslationOnly)
        assertTrue(decodedOpenAIMT.effectiveUsesModel)
        assertTrue(decodedOpenAIMT.effectiveUsesBaseUrl)
        assertTrue(decodedOpenAIMT.effectiveAcceptsApiKey)
        assertFalse(decodedOpenAIMT.effectiveRequiresApiKey)

        val decodedYoudao = json.decodeFromString<AIAssistProviderSpec>(
            """{"id":"youdao","name":"有道智云","category":"machine_api","defaultBaseUrl":"https://openapi.youdao.com","credentialFormat":"app_key_secret","translationOnly":true,"usesModel":false,"usesBaseUrl":true,"acceptsApiKey":true,"requiresApiKey":true}"""
        )
        assertEquals("machine_api", decodedYoudao.effectiveCategory)
        assertTrue(decodedYoudao.isTranslationOnly)
        assertFalse(decodedYoudao.effectiveUsesModel)
        assertTrue(decodedYoudao.effectiveUsesBaseUrl)
        assertTrue(decodedYoudao.effectiveAcceptsApiKey)
        assertTrue(decodedYoudao.effectiveRequiresApiKey)
        assertTrue(decodedYoudao.usesKeyPairCredentials)
        assertEquals(
            "youdao|https://openapi.youdao.com",
            AIAssistCache.originSlotKey("youdao", "", listOf(decodedYoudao))
        )
        val activeYoudao = AIAssistStatusPayload(
            providers = listOf(decodedYoudao),
            prefs = AIAssistPrefsPayload(translateEngineMode = "youdao", translateCustomBaseUrl = "https://openapi.youdao.com"),
            translateAvailable = true,
            translateModelName = "有道智云",
            savedKeySlots = mapOf("youdao|https://openapi.youdao.com" to "4f8c••••3056")
        )
        assertTrue(AIAssistCache.activeMachineProviderName(activeYoudao) != null)
        assertEquals(
            "4f8c••••3056",
            AIAssistCache.savedMaskedKey(activeYoudao, "youdao", "", isTranslationTarget = true)
        )
    }

    @Test
    fun `detailCacheKey shares normalized text bucket between title and subagent`() {
        val sample = "R2 Verify: R2 Android Core, Backup, Security & API"
        assertEquals("text", AIAssistCache.normalizeStepDetailCacheKind("title"))
        assertEquals("text", AIAssistCache.normalizeStepDetailCacheKind("subagent"))
        assertEquals("text", AIAssistCache.normalizeStepDetailCacheKind("focus"))
        assertEquals("text", AIAssistCache.normalizeStepDetailCacheKind("task"))
        assertEquals("step_plan", AIAssistCache.normalizeStepDetailCacheKind("step_plan"))
        assertEquals("swarm_board", AIAssistCache.normalizeStepDetailCacheKind("swarm_board"))
        assertEquals(
            AIAssistCache.detailCacheKey("title", sample),
            AIAssistCache.detailCacheKey("subagent", sample)
        )
        assertEquals(
            AIAssistCache.detailCacheKey("title", "  $sample  "),
            AIAssistCache.detailCacheKey("subagent", sample)
        )
        assertFalse(
            AIAssistCache.detailCacheKey("subagent", sample) ==
                AIAssistCache.detailCacheKey("swarm_board", sample)
        )
    }
}
