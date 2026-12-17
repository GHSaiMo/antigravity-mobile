package com.antigravity.mobile.ui.components

import com.antigravity.mobile.data.model.InteractionOption
import com.antigravity.mobile.data.model.InteractionQuestion
import com.antigravity.mobile.data.model.PendingInteraction
import com.antigravity.mobile.ui.util.L10n
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.Locale

class InteractionCardAccessibilityTest {

    private val adSkipperKeywords = listOf(
        "跳过",
        "略過",
        "skip",
        "スキップ",
        "건너뛰",
        "关闭",
        "close",
        "广告"
    )

    @Test
    fun skipButtonAccessibilityDescriptionNeverContainsAdSkipperKeywords() {
        for (lang in L10n.AppLang.entries) {
            val desc = resolveSkipButtonAccessibilityDescription(lang)
            assertTrue("Expected non-blank description for $lang", desc.isNotBlank())
            val lower = desc.lowercase(Locale.US)
            for (kw in adSkipperKeywords) {
                assertFalse(
                    "Skip button a11y description for $lang ('$desc') must not contain ad-skipper keyword '$kw'",
                    lower.contains(kw)
                )
            }
        }
    }

    @Test
    fun bypassStepAccessibilityDescriptionNeverContainsAdSkipperKeywords() {
        for (lang in L10n.AppLang.entries) {
            val desc = resolveBypassStepAccessibilityDescription(lang)
            assertTrue("Expected non-blank bypass description for $lang", desc.isNotBlank())
            val lower = desc.lowercase(Locale.US)
            for (kw in adSkipperKeywords) {
                assertFalse(
                    "Bypass step a11y description for $lang ('$desc') must not contain ad-skipper keyword '$kw'",
                    lower.contains(kw)
                )
            }
        }
    }

    @Test
    fun resolveSingleQuestionSpec_fallsBackToSingleEmbeddedQuestion() {
        val embedded = InteractionQuestion(
            question = "Which canary traffic ramp should we configure?",
            isMultiSelect = true,
            options = listOf(
                InteractionOption(id = "A", text = "5% -> 25% -> 100%", isDefault = true),
                InteractionOption(id = "B", text = "Blue/Green")
            ),
            defaultOptionId = "A",
            hasWriteIn = true,
            writeInLabel = "Custom",
            writeInPlaceholder = "Specify ramp..."
        )
        val interaction = PendingInteraction(
            type = "ask_question",
            title = "Confirm Rollout Strategy",
            options = emptyList(),
            questions = listOf(embedded)
        )

        val spec = resolveSingleQuestionSpec(interaction)
        assertEquals(2, spec.options.size)
        assertEquals("A", spec.defaultOptionId)
        assertTrue(spec.isMultiSelect)
        assertTrue(spec.hasWriteIn)
        assertEquals("Custom", spec.writeInLabel)
        assertEquals("Specify ramp...", spec.writeInPlaceholder)
        assertEquals("Which canary traffic ramp should we configure?", spec.questionText)
    }

    @Test
    fun resolveSingleQuestionSpec_prefersTopLevelOptionsWhenPresent() {
        val interaction = PendingInteraction(
            type = "run_command",
            title = "Run Check",
            options = listOf(
                InteractionOption(id = "1", text = "Approve"),
                InteractionOption(id = "2", text = "Reject", isDeny = true)
            ),
            defaultOptionId = "1",
            questions = listOf(
                InteractionQuestion(
                    question = "Ignored fallback",
                    options = listOf(InteractionOption(id = "X", text = "Other"))
                )
            )
        )

        val spec = resolveSingleQuestionSpec(interaction)
        assertEquals(listOf("1", "2"), spec.options.map { it.id })
        assertEquals("1", spec.defaultOptionId)
        assertFalse(spec.isMultiSelect)
    }
}
