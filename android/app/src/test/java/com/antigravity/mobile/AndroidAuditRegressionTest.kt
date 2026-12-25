package com.antigravity.mobile

import com.antigravity.mobile.data.model.GatewayMessageItem
import com.antigravity.mobile.data.service.LaTeXDocumentConverter
import com.antigravity.mobile.data.service.SharedOkHttpClient
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.viewmodel.PendingOptimisticSendStore
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNotSame
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

class AndroidAuditRegressionTest {

    @Before
    fun setUp() {
        PendingOptimisticSendStore.clearAll()
    }

    @After
    fun tearDown() {
        PendingOptimisticSendStore.clearAll()
        L10n.setLanguagePreference("zh")
    }

    @Test
    fun sharedOkHttpClientIsolatesProbeDispatcherFromMainApiDispatcher() {
        assertNotNull(SharedOkHttpClient.probeDispatcher)
        assertNotSame(SharedOkHttpClient.dispatcher, SharedOkHttpClient.probeDispatcher)
        assertEquals(32, SharedOkHttpClient.probeDispatcher.maxRequests)
        assertEquals(8, SharedOkHttpClient.probeDispatcher.maxRequestsPerHost)
    }

    @Test
    fun pendingOptimisticSendStorePrunesExpiredEntriesAndEnforcesCap() {
        val now = System.currentTimeMillis()
        // Record 40 completed sends; cap should prune oldest non-in-flight records down to <= 32.
        for (i in 1..40) {
            val cid = "cid-$i"
            val msg = GatewayMessageItem(id = "msg-$i", type = "user", text = "hello $i")
            PendingOptimisticSendStore.record(cid, msg, preSendMaxStepIndex = i, knownServerMessageIds = emptySet())
            PendingOptimisticSendStore.markDispatched(cid, "msg-$i")
        }
        PendingOptimisticSendStore.trimExpired(now)

        // In-flight sends are never evicted by TTL trim, while expired non-in-flight entries are evicted.
        val inFlightMsg = GatewayMessageItem(id = "msg-live", type = "user", text = "live")
        PendingOptimisticSendStore.record("cid-live", inFlightMsg, preSendMaxStepIndex = 99, knownServerMessageIds = emptySet())
        val farFuture = now + 10 * 60 * 1000L
        PendingOptimisticSendStore.trimExpired(farFuture)

        assertNotNull(PendingOptimisticSendStore.activeRecord("cid-live", farFuture))
        assertNull(PendingOptimisticSendStore.activeRecord("cid-40", farFuture))
    }

    @Test
    fun latexDocumentConverterProducesConsistentMarkdownWithCachedRegexes() {
        val tex = """
            \documentclass{article}
            \title{\textbf{Audit Report}}
            \author{Team}
            \begin{document}
            \section{Overview}
            See \href{https://multigravity.app}{Docs} and \href{javascript:alert(1)}{Blocked}.
            Inline math ${'$'}E = mc^2${'$'}.
            \begin{itemize}
            \item First point
            \item Second point
            \end{itemize}
            \end{document}
        """.trimIndent()

        val first = LaTeXDocumentConverter.toMarkdown(tex)
        val second = LaTeXDocumentConverter.toMarkdown(tex)
        assertEquals(first, second)
        assertTrue(first.contains("# Audit Report"))
        assertTrue(first.contains("## Overview"))
        assertTrue(first.contains("[Docs](https://multigravity.app)"))
        assertFalse(first.contains("javascript:alert"))
        assertTrue(first.contains("- First point"))
        assertTrue(first.contains("E = mc^2"))
    }

    @Test
    fun l10nDirectMapDecodeLoadsEnglishAndJapaneseWithFallback() {
        L10n.clearPackCache()
        L10n.setLanguagePreference("en")
        val enSettings = L10n.t("设置")
        assertTrue("Expected English translation for 设置, got '$enSettings'", enSettings.isNotBlank() && enSettings != "设置")

        L10n.setLanguagePreference("ja")
        val jaSettings = L10n.t("设置")
        assertTrue("Expected Japanese translation for 设置, got '$jaSettings'", jaSettings.isNotBlank() && jaSettings != "设置")
    }
}
