package com.antigravity.mobile.data.model

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ModelDefaultsTest {
    private val g = "gemini-3.8-flash-medium"
    private val c = "claude-sonnet-4-6"

    @Test
    fun providerDetectionAndLabel() {
        assertTrue(ModelDefaults.isClaude("claude-opus-4-6-thinking"))
        assertTrue(ModelDefaults.isClaude("claude-opus-5-5-high"))
        assertTrue(ModelDefaults.isClaude("MODEL_PLACEHOLDER_M26"))
        assertTrue(ModelDefaults.isClaude("MODEL_PLACEHOLDER_M402"))
        assertTrue(ModelDefaults.isClaude("MODEL_PLACEHOLDER_M405"))
        assertFalse(ModelDefaults.isClaude("gemini-3.8-flash-high"))
        assertFalse(ModelDefaults.isClaude("MODEL_PLACEHOLDER_M417"))
        assertEquals("Claude", ModelDefaults.providerLabel("claude-sonnet-4-6"))
        assertEquals("Gemini", ModelDefaults.providerLabel("gemini-3.1-pro-low"))
        assertEquals("GPT", ModelDefaults.providerLabel("gpt-oss-120b-medium"))
    }

    @Test
    fun toggleUsesConfiguredDefaults() {
        assertEquals(g, ModelDefaults.toggleTarget("claude-opus-4-6-thinking", g, c))
        assertEquals(c, ModelDefaults.toggleTarget("gemini-3.7-flash-low", g, c))
        // 非 Gemini（含 Claude 与其他）在旧版双核切换规则中退回 Gemini 默认
        assertEquals(g, ModelDefaults.toggleTarget("gpt-oss-120b-medium", g, c))
    }

    @Test
    fun resolveActiveKeepsConversationModel() {
        // 会话实际在用的模型原样保留，而不是被压成两个固定值
        assertEquals("gemini-3.5-flash-lite", ModelDefaults.resolveActive("gemini-3.5-flash-lite", "x", g, c))
        assertEquals("claude-opus-4-6-thinking", ModelDefaults.resolveActive("claude-opus-4-6-thinking", "x", g, c))
    }

    @Test
    fun resolveActiveFallsBackForEmptyOrBareEnum() {
        assertEquals("current", ModelDefaults.resolveActive(null, "current", g, c))
        assertEquals("current", ModelDefaults.resolveActive("  ", "current", g, c))
        assertEquals(c, ModelDefaults.resolveActive("MODEL_PLACEHOLDER_M26", "current", g, c))
        assertEquals(g, ModelDefaults.resolveActive("MODEL_PLACEHOLDER_M99999", "current", g, c))
    }

    @Test
    fun validatedReplacesRetiredDefaults() {
        val catalog = ModelsResponse(
            models = listOf(
                ModelOption(id = "gemini-3.8-flash-high", name = "Gemini 3.8 Flash (High)", provider = "gemini"),
                ModelOption(id = "claude-sonnet-4-6", name = "Claude Sonnet 4.6", provider = "claude")
            ),
            defaults = mapOf("gemini" to "gemini-3.8-flash-high", "claude" to "claude-sonnet-4-6"),
            live = true
        )
        assertEquals("gemini-3.8-flash-high", ModelDefaults.validated("gemini-3.8-flash-high", "gemini", catalog))
        assertEquals("gemini-3.8-flash-high", ModelDefaults.validated("gemini-1.0-gone", "gemini", catalog))
        // 提供商不匹配也视为无效（防止把 Claude 存进 Gemini 槽）
        assertEquals("claude-sonnet-4-6", ModelDefaults.validated("gemini-3.8-flash-high", "claude", catalog))
        // 兜底（非实时）列表不应触发重置
        assertEquals("gemini-1.0-gone", ModelDefaults.validated("gemini-1.0-gone", "gemini", catalog.copy(live = false)))
    }

    @Test
    fun formatPickerLabelFiltersNewFastAndNoticeTags() {
        assertEquals("Claude Opus 5.5 (High)", ModelDefaults.formatPickerLabel("Claude Opus 5.5 (High)", "New"))
        assertEquals("Claude Opus 5.5 (High)", ModelDefaults.formatPickerLabel("Claude Opus 5.5 (High)", "new"))
        assertEquals("Claude Opus 5.5 (High)", ModelDefaults.formatPickerLabel("Claude Opus 5.5 (High)", " NEW "))
        assertEquals("Gemini 3.8 Flash (High)", ModelDefaults.formatPickerLabel("Gemini 3.8 Flash (High)", "Fast"))
        assertEquals("Gemini 3.8 Flash (High)", ModelDefaults.formatPickerLabel("Gemini 3.8 Flash (High)", "FAST"))
        assertEquals("Gemini 3.8 Flash (High)", ModelDefaults.formatPickerLabel("Gemini 3.8 Flash (High)", " fast "))
        assertEquals("Claude Sonnet 4.6 (Thinking)", ModelDefaults.formatPickerLabel("Claude Sonnet 4.6 (Thinking)", "Notice"))
        assertEquals("Claude Sonnet 4.6 (Thinking)", ModelDefaults.formatPickerLabel("Claude Sonnet 4.6 (Thinking)", "notice"))
        assertEquals("Claude Sonnet 4.6 (Thinking)", ModelDefaults.formatPickerLabel("Claude Sonnet 4.6 (Thinking)", " NOTICE "))
        assertEquals("Claude Opus 5.5 (High)", ModelDefaults.formatPickerLabel("Claude Opus 5.5 (High)", null))
        assertEquals("Claude Opus 5.5 (High)", ModelDefaults.formatPickerLabel("Claude Opus 5.5 (High)", "   "))
        assertEquals("GPT-OSS 120B (Medium) · Beta", ModelDefaults.formatPickerLabel("GPT-OSS 120B (Medium)", "Beta"))
    }

    @Test
    fun displayNameUnifiesPresetAndUnknownIds() {
        assertEquals("Gemini 3.8 Flash (High)", ModelDefaults.displayName("gemini-3.8-flash-high"))
        assertEquals("Claude Opus 4.6 (Thinking)", ModelDefaults.displayName("claude-opus-4-6-thinking"))
        assertEquals("Claude Sonnet 4.6 (Thinking)", ModelDefaults.displayName("claude-sonnet-4-6"))
        assertEquals("Claude Opus 6 (High)", ModelDefaults.displayName("claude-opus-6-high"))
    }

    @Test
    fun effortSubmenuTopToBottomIsLowToExtraWithMediumDefault() {
        val options = listOf(
            ModelOption(id = "gemini-4-hydrogen-xhigh", name = "Gemini 4 Hydrogen (Extra)", provider = "gemini"),
            ModelOption(id = "gemini-4-hydrogen-high", name = "Gemini 4 Hydrogen (High)", provider = "gemini"),
            ModelOption(id = "gemini-4-hydrogen-medium", name = "Gemini 4 Hydrogen (Medium)", provider = "gemini"),
            ModelOption(id = "gemini-4-hydrogen-low", name = "Gemini 4 Hydrogen (Low)", provider = "gemini")
        )
        val families = ModelDefaults.modelFamilies(options)
        assertEquals(1, families.size)
        val hydro = families.first()
        assertEquals(
            listOf("gemini-4-hydrogen-low", "gemini-4-hydrogen-medium", "gemini-4-hydrogen-high", "gemini-4-hydrogen-xhigh"),
            hydro.variantsTopToBottom.map { it.id }
        )
        assertEquals("gemini-4-hydrogen-medium", hydro.defaultVariant?.id)
        assertEquals(1, hydro.defaultVariantIndexTopToBottom)
    }

    @Test
    fun favoriteToggleAndValidationBehavior() {
        val fav1 = "gemini-4-carbon-medium"
        val fav2 = "claude-opus-5-5-high"
        // Fav1 -> Fav2 -> Fav1
        assertEquals(fav2, ModelDefaults.toggleFavoriteTarget(fav1, fav1, fav2))
        assertEquals(fav1, ModelDefaults.toggleFavoriteTarget(fav2, fav1, fav2))
        // Third/custom model -> back to Fav1
        assertEquals(fav1, ModelDefaults.toggleFavoriteTarget("gemini-pro-orchestrator", fav1, fav2))

        val catalog = ModelsResponse(
            models = listOf(
                ModelOption(id = "gemini-4-carbon-medium", name = "Gemini 4 Carbon (Medium)", provider = "gemini"),
                ModelOption(id = "claude-sonnet-4-6", name = "Claude Sonnet 4.6", provider = "claude")
            ),
            defaults = mapOf("gemini" to "gemini-4-carbon-medium", "claude" to "claude-sonnet-4-6"),
            live = true
        )
        assertEquals("claude-sonnet-4-6", ModelDefaults.validatedFavorite("gemini-pro-orchestrator", ModelDefaults.FALLBACK_CLAUDE, avoid = "gemini-4-carbon-medium", catalog = catalog))
    }

    @Test
    fun modelFamiliesGroupsGeminiClaudeOrchestratorInOrder() {
        val mixed = listOf(
            ModelOption(id = "gemini-pro-orchestrator", name = "Orchestrator (Carbon)", provider = "orchestrator"),
            ModelOption(id = "claude-opus-5-5-medium", name = "Claude Opus 5.5 (Medium)", provider = "claude"),
            ModelOption(id = "gemini-4-carbon-medium", name = "Gemini 4 Carbon (Medium)", provider = "gemini")
        )
        val families = ModelDefaults.modelFamilies(mixed)
        assertEquals(listOf("gemini", "claude", "orchestrator"), families.map { it.provider })
    }

    @Test
    fun formatSlidePickerTitleStripsProviderPrefixAndShortensOrchestrator() {
        assertEquals("4 Carbon", ModelDefaults.formatSlidePickerTitle("Gemini 4 Carbon"))
        assertEquals("3.8 Flash", ModelDefaults.formatSlidePickerTitle("Gemini 3.8 Flash"))
        assertEquals("Opus 5.5", ModelDefaults.formatSlidePickerTitle("Claude Opus 5.5"))
        assertEquals("Sonnet 4.6", ModelDefaults.formatSlidePickerTitle("Claude Sonnet 4.6"))
        assertEquals("Orch Carbon", ModelDefaults.formatSlidePickerTitle("Orchestrator (Carbon)"))
        assertEquals("Orch Argon", ModelDefaults.formatSlidePickerTitle("Orchestrator (Argon)"))
        assertEquals("Orch Neon", ModelDefaults.formatSlidePickerTitle("Orchestrator (Neon) (High)"))
        assertEquals("Orch Neon", ModelDefaults.formatSlidePickerTitle("Orchestrator (Neon, High)"))
        assertEquals("Orch", ModelDefaults.formatSlidePickerTitle("Orchestrator"))
    }

    @Test
    fun orchestratorFamiliesGroupByModelWithEffortSubmenuAndDefaultHigh() {
        val options = listOf(
            ModelOption(id = "gemini-pro-orchestrator-neon-low", name = "Orchestrator (Neon) (Low)", provider = "orchestrator"),
            ModelOption(id = "gemini-pro-orchestrator-neon-medium", name = "Orchestrator (Neon) (Medium)", provider = "orchestrator"),
            ModelOption(id = "gemini-pro-orchestrator-neon-high", name = "Orchestrator (Neon) (High)", provider = "orchestrator"),
            ModelOption(id = "gemini-pro-orchestrator-neon-xhigh", name = "Orchestrator (Neon) (XHigh)", provider = "orchestrator"),
            ModelOption(id = "gemini-pro-orchestrator-carbon-medium", name = "Orchestrator (Carbon, Medium)", provider = "orchestrator"),
            ModelOption(id = "gemini-pro-orchestrator-carbon-high", name = "Orchestrator (Carbon, High)", provider = "orchestrator"),
            ModelOption(id = "gemini-pro-orchestrator-carbon-low", name = "Orchestrator (Carbon, Low)", provider = "orchestrator"),
            ModelOption(id = "gemini-pro-orchestrator-argon-low", name = "Orchestrator Argon (Low)", provider = "orchestrator"),
            ModelOption(id = "gemini-pro-orchestrator-argon-medium", name = "Orchestrator Argon (Medium)", provider = "orchestrator"),
            ModelOption(id = "gemini-pro-orchestrator-argon-high", name = "Orchestrator Argon (High)", provider = "orchestrator"),
            ModelOption(id = "gemini-pro-orchestrator-hydrogen-xhigh", name = "Orchestrator (Gemini 4 Hydrogen - Extra High)", provider = "orchestrator")
        )
        val families = ModelDefaults.modelFamilies(options)
        assertEquals(
            listOf("Orchestrator (Neon)", "Orchestrator (Carbon)", "Orchestrator (Argon)", "Orchestrator (Hydrogen)"),
            families.map { it.name }
        )
        assertEquals(
            listOf("Orch Neon", "Orch Carbon", "Orch Argon", "Orch Hydrogen"),
            families.map { ModelDefaults.formatSlidePickerTitle(it.name) }
        )

        val neon = families[0]
        assertTrue(neon.hasEffortVariants)
        assertEquals(
            listOf(
                "gemini-pro-orchestrator-neon-low",
                "gemini-pro-orchestrator-neon-medium",
                "gemini-pro-orchestrator-neon-high",
                "gemini-pro-orchestrator-neon-xhigh"
            ),
            neon.variantsTopToBottom.map { it.id }
        )
        assertEquals("gemini-pro-orchestrator-neon-high", neon.defaultVariant?.id)
        assertEquals(2, neon.defaultVariantIndexTopToBottom)

        val carbon = families[1]
        assertEquals("gemini-pro-orchestrator-carbon-high", carbon.defaultVariant?.id)
        assertEquals(2, carbon.defaultVariantIndexTopToBottom)

        val argon = families[2]
        assertEquals("gemini-pro-orchestrator-argon-high", argon.defaultVariant?.id)
        assertEquals(2, argon.defaultVariantIndexTopToBottom)

        // Compact display names keep both Orch + model name and effort
        assertEquals("Orch Neon · High", ModelDefaults.compactDisplayName("gemini-pro-orchestrator-neon-high", options))
        assertEquals("Orch Carbon · Med", ModelDefaults.compactDisplayName("gemini-pro-orchestrator-carbon-medium", options))
        assertEquals("Orch Neon · XHigh", ModelDefaults.compactDisplayName("gemini-pro-orchestrator-neon-xhigh", options))
        assertEquals("Orch Hydrogen · XHigh", ModelDefaults.compactDisplayName("gemini-pro-orchestrator-hydrogen-xhigh", options))
    }

    @Test
    fun legacySingleEffortOrchestratorsStayDistinctLevelOneRows() {
        val options = listOf(
            ModelOption(id = "gemini-pro-orchestrator-neon", name = "Orchestrator (Neon)", provider = "orchestrator"),
            ModelOption(id = "gemini-pro-orchestrator", name = "Orchestrator (Carbon)", provider = "orchestrator"),
            ModelOption(id = "gemini-pro-orchestrator-argon", name = "Orchestrator (Argon)", provider = "orchestrator")
        )
        val families = ModelDefaults.modelFamilies(options)
        assertEquals(
            listOf("Orchestrator (Neon)", "Orchestrator (Carbon)", "Orchestrator (Argon)"),
            families.map { it.name }
        )
        assertTrue(families.all { it.variants.size == 1 && !it.hasEffortVariants })
        assertEquals(
            listOf("Orch Neon", "Orch Carbon", "Orch Argon"),
            families.map { ModelDefaults.formatSlidePickerTitle(it.name) }
        )
        assertEquals("Orch Neon", ModelDefaults.compactDisplayName("gemini-pro-orchestrator-neon", options))
    }

    @Test
    fun disabledPlanGatedModelsAreExcludedFromPickerAndFavorites() {
        val options = listOf(
            ModelOption(id = "gemini-4-hydrogen-high", name = "Gemini 4 Hydrogen (High)", provider = "gemini"),
            ModelOption(id = "gemini-3.8-flash-high", name = "Gemini 3.8 Flash (High)", provider = "gemini"),
            ModelOption(id = "gemini-4-neon-disabled", name = "Gemini 4 Neon", provider = "gemini", tag = "Paid Pro"),
            ModelOption(id = "gemini-4-carbon-disabled", name = "Gemini 4 Carbon", provider = "gemini", tag = "Paid Pro"),
            ModelOption(id = "claude-opus-4-6-thinking", name = "Claude Opus 4.6 (Thinking)", provider = "claude")
        )
        assertEquals(
            listOf("gemini-4-hydrogen-high", "gemini-3.8-flash-high", "claude-opus-4-6-thinking"),
            ModelDefaults.allSortedOptions(options).map { it.id }
        )
        assertEquals(
            listOf("Gemini 4 Hydrogen", "Gemini 3.8 Flash", "Claude Opus 4.6"),
            ModelDefaults.modelFamilies(options).map { it.name }
        )
        val catalog = ModelsResponse(
            models = options,
            defaults = mapOf("gemini" to "gemini-4-hydrogen-high", "claude" to "claude-opus-4-6-thinking"),
            live = true
        )
        assertEquals(
            "gemini-4-hydrogen-high",
            ModelDefaults.validatedFavorite("gemini-4-neon-disabled", ModelDefaults.FALLBACK_GEMINI, catalog = catalog)
        )
    }

    @Test
    fun allSortedOptionsAlignsFamilyOrderAndOrdersEffortsLowToExtra() {
        val upstreamOrder = listOf(
            ModelOption(id = "gemini-pro-orchestrator-neon-high", name = "Orchestrator (Neon) (High)", provider = "orchestrator"),
            ModelOption(id = "gemini-pro-orchestrator-neon-xhigh", name = "Orchestrator (Neon) (XHigh)", provider = "orchestrator"),
            ModelOption(id = "gemini-pro-orchestrator-neon-low", name = "Orchestrator (Neon) (Low)", provider = "orchestrator"),
            ModelOption(id = "gemini-4-neon-high", name = "Gemini 4 Neon (High)", provider = "gemini"),
            ModelOption(id = "gemini-4-neon-xhigh", name = "Gemini 4 Neon (XHigh)", provider = "gemini"),
            ModelOption(id = "gemini-4-neon-medium", name = "Gemini 4 Neon (Medium)", provider = "gemini"),
            ModelOption(id = "gemini-4-neon-low", name = "Gemini 4 Neon (Low)", provider = "gemini"),
            ModelOption(id = "claude-opus-5-5-high", name = "Claude Opus 5.5 (High)", provider = "claude"),
            ModelOption(id = "gemini-4-carbon-medium", name = "Gemini 4 Carbon (Medium)", provider = "gemini"),
            ModelOption(id = "gemini-4-carbon-high", name = "Gemini 4 Carbon (High)", provider = "gemini"),
            ModelOption(id = "gemini-4-carbon-low", name = "Gemini 4 Carbon (Low)", provider = "gemini"),
            ModelOption(id = "claude-opus-5-5-low", name = "Claude Opus 5.5 (Low)", provider = "claude"),
            ModelOption(id = "claude-opus-5-5-medium", name = "Claude Opus 5.5 (Medium)", provider = "claude"),
            ModelOption(id = "gemini-4-hydrogen-high", name = "Gemini 4 Hydrogen (High)", provider = "gemini"),
            ModelOption(id = "gemini-4-hydrogen-xhigh", name = "Gemini 4 Hydrogen (XHigh)", provider = "gemini"),
            ModelOption(id = "gemini-4-hydrogen-medium", name = "Gemini 4 Hydrogen (Medium)", provider = "gemini"),
            ModelOption(id = "gemini-4-hydrogen-low", name = "Gemini 4 Hydrogen (Low)", provider = "gemini")
        )

        val sorted = ModelDefaults.allSortedOptions(upstreamOrder)
        assertEquals(
            listOf(
                "gemini-4-neon-low",
                "gemini-4-neon-medium",
                "gemini-4-neon-high",
                "gemini-4-neon-xhigh",
                "gemini-4-carbon-low",
                "gemini-4-carbon-medium",
                "gemini-4-carbon-high",
                "gemini-4-hydrogen-low",
                "gemini-4-hydrogen-medium",
                "gemini-4-hydrogen-high",
                "gemini-4-hydrogen-xhigh",
                "claude-opus-5-5-low",
                "claude-opus-5-5-medium",
                "claude-opus-5-5-high",
                "gemini-pro-orchestrator-neon-low",
                "gemini-pro-orchestrator-neon-high",
                "gemini-pro-orchestrator-neon-xhigh"
            ),
            sorted.map { it.id }
        )

        val flattenedFamilies = ModelDefaults.modelFamilies(upstreamOrder).flatMap { fam ->
            fam.variantsTopToBottom.map { it.id }
        }
        assertEquals(flattenedFamilies, sorted.map { it.id })
    }

    @Test
    fun `validatedActive and resolveActive downgrade stale Pro and Orchestrator models on Free catalog`() {
        val freeCatalog = ModelsResponse(
            models = listOf(
                ModelOption(id = "gemini-4-hydrogen-high", name = "Gemini 4 Hydrogen (High)", provider = "gemini", enum = "MODEL_PLACEHOLDER_M525"),
                ModelOption(id = "gemini-4-hydrogen-medium", name = "Gemini 4 Hydrogen (Medium)", provider = "gemini", enum = "MODEL_PLACEHOLDER_M526"),
                ModelOption(id = "gemini-3.8-flash-high", name = "Gemini 3.8 Flash (High)", provider = "gemini", enum = "MODEL_PLACEHOLDER_M318")
            ),
            defaults = mapOf("gemini" to "gemini-4-hydrogen-high"),
            live = true
        )

        // Old Pro conversation model falls back to active Free default.
        assertEquals(
            "gemini-4-hydrogen-high",
            ModelDefaults.resolveActive(
                raw = "gemini-4-neon-high",
                current = "gemini-4-neon-high",
                geminiDefault = "gemini-4-hydrogen-high",
                claudeDefault = "gemini-3.8-flash-high",
                catalog = freeCatalog
            )
        )
        // Old Claude model falls back to favorite1 when Free account has no Claude models.
        assertEquals(
            "gemini-4-hydrogen-high",
            ModelDefaults.validatedActive("claude-opus-5-5-high", "gemini-4-hydrogen-high", freeCatalog)
        )
        // Old Orchestrator Hydrogen Medium degrades to Hydrogen Medium (preserving effort).
        assertEquals(
            "gemini-4-hydrogen-medium",
            ModelDefaults.validatedActive("gemini-pro-orchestrator-hydrogen-medium", "gemini-4-hydrogen-high", freeCatalog)
        )
        // Same-family effort downgrade: Hydrogen XHigh -> Hydrogen High.
        assertEquals(
            "gemini-4-hydrogen-high",
            ModelDefaults.validatedActive("gemini-4-hydrogen-xhigh", "gemini-3.8-flash-high", freeCatalog)
        )
        // Offline / non-live catalog must NOT alter saved model.
        val offlineCatalog = freeCatalog.copy(live = false)
        assertEquals(
            "gemini-4-neon-high",
            ModelDefaults.validatedActive("gemini-4-neon-high", "gemini-4-hydrogen-high", offlineCatalog)
        )
    }

    @Test
    fun extendedEffortTiersFoldGptMaxUltraMinimalNoneAndGuardUnknownSuffixes() {
        val options = listOf(
            // Deliberately unsorted upstream order (Medium before Low, Ultra before Max)
            ModelOption(id = "gpt-6-3-astra-medium", name = "GPT-6.3-Astra (Medium)", provider = "other"),
            ModelOption(id = "gpt-6-3-astra-ultra", name = "GPT-6.3-Astra (Ultra)", provider = "other"),
            ModelOption(id = "gpt-6-3-astra-low", name = "GPT-6.3-Astra (Low)", provider = "other"),
            ModelOption(id = "gpt-6-3-astra-xhigh", name = "GPT-6.3-Astra (XHigh)", provider = "other"),
            ModelOption(id = "gpt-6-3-astra-max", name = "GPT-6.3-Astra (Max)", provider = "other"),
            ModelOption(id = "gpt-6-3-astra-high", name = "GPT-6.3-Astra (High)", provider = "other"),
            ModelOption(id = "gpt-6-3-astra-minimal", name = "GPT-6.3-Astra (Minimal)", provider = "other"),
            ModelOption(id = "gpt-6-3-astra-none", name = "GPT-6.3-Astra (None)", provider = "other"),
            // Mixed known efforts + future unknown suffix should still fold and keep raw unknown label at bottom
            ModelOption(id = "gpt-6-1-terra-turbo", name = "GPT-6.1 Terra (Turbo)", provider = "other"),
            ModelOption(id = "gpt-6-1-terra-high", name = "GPT-6.1 Terra (High)", provider = "other"),
            ModelOption(id = "gpt-6-1-terra-low", name = "GPT-6.1 Terra (Low)", provider = "other"),
            // Non-effort multi-variant family (< 2 recognized efforts) must stay flat
            ModelOption(id = "qwen4-max", name = "Qwen4 (Max)", provider = "other"),
            ModelOption(id = "qwen4-flash", name = "Qwen4 (Flash)", provider = "other")
        )
        val families = ModelDefaults.modelFamilies(options)
        assertEquals(listOf("GPT-6.3-Astra", "GPT-6.1 Terra", "Qwen4"), families.map { it.name })

        val astra = families[0]
        assertTrue(astra.hasEffortVariants)
        assertEquals(
            listOf(
                "gpt-6-3-astra-none",
                "gpt-6-3-astra-minimal",
                "gpt-6-3-astra-low",
                "gpt-6-3-astra-medium",
                "gpt-6-3-astra-high",
                "gpt-6-3-astra-xhigh",
                "gpt-6-3-astra-max",
                "gpt-6-3-astra-ultra"
            ),
            astra.variantsTopToBottom.map { it.id }
        )
        assertEquals(
            listOf("None", "Minimal", "Low", "Medium", "High", "XHigh", "Max", "Ultra"),
            astra.variantsTopToBottom.map { it.effortDisplayLabel }
        )
        assertEquals("gpt-6-3-astra-medium", astra.defaultVariant?.id)
        assertEquals(3, astra.defaultVariantIndexTopToBottom)

        val terra = families[1]
        assertTrue(terra.hasEffortVariants)
        assertEquals(
            listOf("gpt-6-1-terra-low", "gpt-6-1-terra-high", "gpt-6-1-terra-turbo"),
            terra.variantsTopToBottom.map { it.id }
        )
        assertEquals("Turbo", terra.variantsTopToBottom.last().effortDisplayLabel)

        val qwen = families[2]
        assertFalse(qwen.hasEffortVariants)

        // Compact display names & Plan B effort rank distinction (only EXTRA triggers shimmer)
        assertEquals("GPT-6.3-Astra · None", ModelDefaults.compactDisplayName("gpt-6-3-astra-none", options))
        assertEquals("GPT-6.3-Astra · Min", ModelDefaults.compactDisplayName("gpt-6-3-astra-minimal", options))
        assertEquals("GPT-6.3-Astra · Max", ModelDefaults.compactDisplayName("gpt-6-3-astra-max", options))
        assertEquals("GPT-6.3-Astra · Ultra", ModelDefaults.compactDisplayName("gpt-6-3-astra-ultra", options))
        assertEquals(ModelEffortRank.EXTRA, ModelDefaults.effortRank("gpt-6-3-astra-xhigh", options))
        assertEquals(ModelEffortRank.MAX, ModelDefaults.effortRank("gpt-6-3-astra-max", options))
        assertEquals(ModelEffortRank.ULTRA, ModelDefaults.effortRank("gpt-6-3-astra-ultra", options))

        // Smooth downgrade: Ultra -> Max when Ultra is absent in live catalog
        val downgradeCatalog = ModelsResponse(
            models = listOf(
                ModelOption(id = "gpt-6-3-astra-max", name = "GPT-6.3-Astra (Max)", provider = "other"),
                ModelOption(id = "gpt-6-3-astra-high", name = "GPT-6.3-Astra (High)", provider = "other")
            ),
            live = true
        )
        assertEquals(
            "gpt-6-3-astra-max",
            ModelDefaults.validatedActive("gpt-6-3-astra-ultra", "gpt-6-3-astra-high", downgradeCatalog)
        )
    }

    @Test
    fun geminiHeliumDisplayCompactOrchestratorAndBtwParity() {
        assertEquals("Gemini Helium (XHigh)", ModelDefaults.displayName("gemini-helium-xhigh"))
        assertEquals("Gemini Helium (High)", ModelDefaults.displayName("gemini-helium-high"))
        assertEquals("Gemini Helium (Medium)", ModelDefaults.displayName("gemini-helium-medium"))
        assertEquals("Gemini Helium (Low)", ModelDefaults.displayName("gemini-helium-low"))
        assertEquals("Gemini Helium", ModelDefaults.displayName("gemini-helium"))
        assertEquals("Helium · XHigh", ModelDefaults.compactDisplayName("gemini-helium-xhigh"))
        assertEquals("Helium · High", ModelDefaults.compactDisplayName("gemini-helium-high"))
        assertEquals("Helium · Med", ModelDefaults.compactDisplayName("gemini-helium-medium"))
        assertEquals("Helium · Low", ModelDefaults.compactDisplayName("gemini-helium-low"))
        assertEquals("Helium", ModelDefaults.formatSlidePickerTitle("Gemini Helium"))
        assertEquals("Orch Helium", ModelDefaults.compactDisplayName("gemini-pro-orchestrator-helium"))

        val heliumCatalog = ModelsResponse(
            models = listOf(
                ModelOption(id = "gemini-helium-low", name = "Gemini Helium (Low)", provider = "gemini"),
                ModelOption(id = "gemini-helium-medium", name = "Gemini Helium (Medium)", provider = "gemini"),
                ModelOption(id = "gemini-helium-high", name = "Gemini Helium (High)", provider = "gemini")
            ),
            defaults = mapOf("gemini" to "gemini-helium-high"),
            live = true
        )
        assertEquals(
            "gemini-helium-medium",
            ModelDefaults.validatedActive("gemini-pro-orchestrator-helium-medium", "gemini-helium-high", heliumCatalog)
        )
        assertEquals(
            "gemini-helium-high",
            ModelDefaults.validatedActive("gemini-pro-orchestrator-helium", "gemini-helium-medium", heliumCatalog)
        )

        val quickFromHigh = ModelDefaults.btwQuickLightModels(
            options = heliumCatalog.models,
            excludingModelId = "gemini-helium-high",
            limit = 3
        )
        assertEquals(listOf("gemini-helium-low"), quickFromHigh.map { it.id })

        val mediumOnlyCatalog = listOf(
            ModelOption(id = "gemini-helium-medium", name = "Gemini Helium (Medium)", provider = "gemini"),
            ModelOption(id = "gemini-helium-high", name = "Gemini Helium (High)", provider = "gemini")
        )
        assertEquals(
            listOf("gemini-helium-medium"),
            ModelDefaults.btwQuickLightModels(mediumOnlyCatalog, excludingModelId = "gemini-helium-high", limit = 3).map { it.id }
        )
    }
}
