package com.antigravity.mobile.data.service

import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import java.util.Locale
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class HomeScreenQuickActionTest {

    @Test
    fun resolveVisibleShortcuts_matchesIosWhenScannerSupported_andFallsBackToQuotaWithoutGms() {
        assertEquals(
            listOf(
                HomeScreenQuickAction.NEW_CHAT,
                HomeScreenQuickAction.NEW_WORKSPACE,
                HomeScreenQuickAction.CAMERA,
                HomeScreenQuickAction.SCAN,
            ),
            HomeScreenQuickAction.resolveVisibleShortcuts(documentScannerSupported = true),
        )

        assertEquals(
            listOf(
                HomeScreenQuickAction.NEW_CHAT,
                HomeScreenQuickAction.NEW_WORKSPACE,
                HomeScreenQuickAction.CAMERA,
                HomeScreenQuickAction.QUOTA,
            ),
            HomeScreenQuickAction.resolveVisibleShortcuts(documentScannerSupported = false),
        )
    }

    @Test
    fun urlHostParsing_supportsCanonicalHostsAndAliases() {
        assertEquals(HomeScreenQuickAction.NEW_CHAT, HomeScreenQuickAction.fromUrlHost("new-chat"))
        assertEquals(HomeScreenQuickAction.NEW_CHAT, HomeScreenQuickAction.fromUrlHost("NEWCHAT"))
        assertEquals(HomeScreenQuickAction.NEW_CHAT, HomeScreenQuickAction.fromUrlHost("chat"))

        assertEquals(HomeScreenQuickAction.NEW_WORKSPACE, HomeScreenQuickAction.fromUrlHost("new-workspace"))
        assertEquals(HomeScreenQuickAction.NEW_WORKSPACE, HomeScreenQuickAction.fromUrlHost("newworkspace"))
        assertEquals(HomeScreenQuickAction.NEW_WORKSPACE, HomeScreenQuickAction.fromUrlHost("workspace"))

        assertEquals(HomeScreenQuickAction.CAMERA, HomeScreenQuickAction.fromUrlHost("camera"))
        assertEquals(HomeScreenQuickAction.CAMERA, HomeScreenQuickAction.fromUrlHost("photo"))
        assertEquals(HomeScreenQuickAction.CAMERA, HomeScreenQuickAction.fromUrlHost("take-photo"))

        assertEquals(HomeScreenQuickAction.SCAN, HomeScreenQuickAction.fromUrlHost("scan"))
        assertEquals(HomeScreenQuickAction.SCAN, HomeScreenQuickAction.fromUrlHost("scan-document"))
        assertEquals(HomeScreenQuickAction.SCAN, HomeScreenQuickAction.fromUrlHost("scanner"))

        assertEquals(HomeScreenQuickAction.QUOTA, HomeScreenQuickAction.fromUrlHost("quota"))

        assertNull(HomeScreenQuickAction.fromUrlHost(null))
        assertNull(HomeScreenQuickAction.fromUrlHost(""))
        assertNull(HomeScreenQuickAction.fromUrlHost("unknown"))
        assertNull(HomeScreenQuickAction.fromUrlHost("cascade"))
    }

    @Test
    fun shortcutMetadata_hasUniqueIdsAndRoundTripsDeepLinks() {
        val ids = HomeScreenQuickAction.entries.map { it.shortcutId }
        assertEquals(ids.size, ids.toSet().size)

        for (action in HomeScreenQuickAction.entries) {
            assertEquals(action, HomeScreenQuickAction.fromShortcutId(action.shortcutId))
            assertTrue(action.deepLinkUri.startsWith("multigravity://"))
            val host = action.deepLinkUri.removePrefix("multigravity://")
            assertEquals(action, HomeScreenQuickAction.fromUrlHost(host))
        }

        assertNull(HomeScreenQuickAction.fromShortcutId(null))
        assertNull(HomeScreenQuickAction.fromShortcutId("   "))
        assertNull(HomeScreenQuickAction.fromShortcutId("com.antigravity.mobile.shortcut.unknown"))
    }

    @Test
    fun shortcutLabelsAndUnpairedCopy_localizeAcrossAll20Languages() {
        val prevLocale = Locale.getDefault()
        val cjkRegex = Regex("""[\u3040-\u30ff\u3400-\u4dbf\u4e00-\u9fff]""")
        val allPrefs = listOf(
            "zh", "zh-Hant", "en", "ja", "ko", "de", "es", "fr", "id", "it",
            "pl", "ar", "uk", "he", "ms", "pt-BR", "ru", "th", "tr", "vi"
        )
        val alertKeys = listOf(
            "请先配对电脑网关",
            "粘贴或手动配对",
            "配对电脑网关（或进入演示模式）后，即可从桌面长按图标快速发起对话、拍照或扫描文稿。",
        )
        try {
            L10n.setLanguagePreference("zh")
            assertEquals("新建对话", HomeScreenQuickAction.NEW_CHAT.localizedLabel())
            assertEquals("新建工作区会话", HomeScreenQuickAction.NEW_WORKSPACE.localizedLabel())
            assertEquals("拍照提问", HomeScreenQuickAction.CAMERA.localizedLabel())
            assertEquals("扫描文稿", HomeScreenQuickAction.SCAN.localizedLabel())
            assertEquals("查看额度", HomeScreenQuickAction.QUOTA.localizedLabel())

            L10n.setLanguagePreference("en")
            assertEquals("New Chat", HomeScreenQuickAction.NEW_CHAT.localizedLabel())
            assertEquals("New Workspace Chat", HomeScreenQuickAction.NEW_WORKSPACE.localizedLabel())
            assertEquals("Take Photo", HomeScreenQuickAction.CAMERA.localizedLabel())
            assertEquals("Scan Document", HomeScreenQuickAction.SCAN.localizedLabel())
            assertEquals("View Quota", HomeScreenQuickAction.QUOTA.localizedLabel())

            L10n.setLanguagePreference("ja")
            assertEquals("新規チャット", HomeScreenQuickAction.NEW_CHAT.localizedLabel())
            assertEquals("ワークスペースで新規作成", HomeScreenQuickAction.NEW_WORKSPACE.localizedLabel())
            assertEquals("写真で質問", HomeScreenQuickAction.CAMERA.localizedLabel())
            assertEquals("書類スキャン", HomeScreenQuickAction.SCAN.localizedLabel())
            assertEquals("クォータを確認", HomeScreenQuickAction.QUOTA.localizedLabel())

            for (pref in allPrefs) {
                L10n.setLanguagePreference(pref)
                for (action in HomeScreenQuickAction.entries) {
                    val label = action.localizedLabel()
                    assertTrue("Blank shortcut label for $pref/$action", label.isNotBlank())
                    if (pref != "zh" && pref != "zh-Hant" && pref != "ja") {
                        assertFalse("CJK leak in shortcut label ($pref/$action): $label", cjkRegex.containsMatchIn(label))
                    }
                }
                for (key in alertKeys) {
                    val text = key.loc
                    assertTrue("Blank alert text for $pref/$key", text.isNotBlank())
                    if (pref != "zh" && pref != "zh-Hant" && pref != "ja") {
                        assertFalse("CJK leak in alert text ($pref/$key): $text", cjkRegex.containsMatchIn(text))
                    }
                }
            }
        } finally {
            Locale.setDefault(prevLocale)
            L10n.setLanguagePreference("system")
        }
    }
}
